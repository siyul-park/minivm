// Package arm64 lowers SSA to ARM64 rows.
package arm64

import (
	"math/bits"
	"slices"

	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

// Machine emits ARM64 rows for compile.Lower. X25 holds the frame base,
// the address of the activation's VM slot 0; X16 and X17 are scratch inside
// one lowered row sequence.
type Machine struct {
	*asm.Assembler
	compile.Site
	fn     compile.Layout
	layout jit.ContinuationLayout
	temp   int32
	// entry is the function's own first row, what Context.Natives would
	// hold for it: a self call branches here directly. end is its epilogue,
	// and call where the Go entry stub, past its loads, calls the body
	// through its record's Entry: Restore branches to it once it rewound.
	entry, end, call asm.Label
	// unwind and completion are the blocks Epilogue emits once a suspension
	// branched to them (leaves, completes), zero until then, as label 0 is a
	// block's: the activation's epilogue without its return, leaving for its
	// caller's pad, and the image's completion at the body's root.
	unwind, completion asm.Label
	// guards is the shape every OpGuardShape result admits, so a container
	// operation can assert its own container argument is one.
	guards map[ssa.Value]ssa.Shape
	// views is where the elements of each OpArrayView result's array were when
	// the view ran; array ops naming the result read these.
	views map[ssa.Value]array
	// bounds is the index register and view each OpArrayBound result names.
	bounds map[ssa.Value]bound
	// upvals holds the activation's upvals base once Prologue loads it
	// (Layout.Upvals); upval slots address it.
	upvals asm.VReg
	// flag is the compare Site.Fuse left in the condition flags, true
	// under cond, for the TermBrIf right after it.
	flag ssa.Value
	cond uint8
}

// bound is an index register proven within the view an OpArrayBound names.
type bound struct {
	view  ssa.Value
	index asm.VReg
}

// address is a memory operand: base plus offset bytes, or, when index is
// set, base plus index scaled by the access size.
type address struct {
	base, index asm.Reg
	offset      int16
}

// unwound is a pad's way to the image: the record end of the body's root, the
// continuation, and this activation's index and frame in its image. The
// interpreter readies the image by prepare, and check starts over at resume.
type unwound struct {
	next, cont, depth, frame asm.VReg
	prepare, resume, check   asm.Label
}

// Ctx holds the *jit.Context for as long as native code runs: the trampoline
// (internal/jit/enter_arm64.s) hands it over in R26 and reads it back on every
// exit, so native code never writes it.
const Ctx = target.X26

// imm12 is the largest immediate the lowerings place in one 12-bit field.
const imm12 = 0xFFF

// jumps is the conditional branch taken under each condition code.
var jumps = [...]target.Op{
	target.CondEQ: target.OpBEQ, target.CondNE: target.OpBNE,
	target.CondCS: target.OpBCS, target.CondCC: target.OpBCC,
	target.CondMI: target.OpBMI, target.CondPL: target.OpBPL,
	target.CondVS: target.OpBVS, target.CondVC: target.OpBVC,
	target.CondHI: target.OpBHI, target.CondLS: target.OpBLS,
	target.CondGE: target.OpBGE, target.CondLT: target.OpBLT,
	target.CondGT: target.OpBGT, target.CondLE: target.OpBLE,
}

// cells are the itabs of the heap cells of each scalar kind: the value a
// host allocation or a wide i64 promotion stores.
var cells = map[types.Kind]uintptr{
	types.KindI1:  jit.Itab(types.I1(false)),
	types.KindI8:  jit.Itab(types.I8(0)),
	types.KindI32: jit.Itab(types.I32(0)),
	types.KindI64: jit.Itab(types.I64(0)),
	types.KindF32: jit.Itab(types.F32(0)),
	types.KindF64: jit.Itab(types.F64(0)),
}

// New returns an ARM64 machine.
func New() *Machine {
	return &Machine{}
}

// Restore emits the stub through which Go resumes a suspended body: with the
// Go entry stub's loads, it restores the continuation the innermost jit.Prompt
// holds under the Context.Rewind values Go delivered at the frame base, as
// resume does, and calls the body through the rewind entry in the first record,
// past Enter's loads. It zeroes Context.Rewind first; an image it declines
// it leaves set and returns to Go before any write a reader sees.
func (m *Machine) Restore() asm.Label {
	label, decline := m.Label(), m.Label()
	m.Bind(label)
	count, handle := m.vreg(), m.vreg()
	m.pin()
	m.takeRewind(count, handle)
	i := m.guardImage(m.container(handle), m.fn.Address, decline)
	m.addSlots(target.X16, target.X16, count)
	m.shift(i)
	m.lift(count)
	m.splice(i, 0)
	end := m.Label()
	m.b(end)
	n := m.innermost(i)
	// Go pushed its prompt already.
	m.add(n.slot, n.slot, -int64(jit.SizeofPrompt))
	m.inner(i, n)
	m.Bind(end)
	m.b(m.call)
	m.Bind(decline)
	m.declined()
	return label
}

func (m *Machine) Branch(t ssa.Terminator, labels []asm.Label, next asm.Label) {
	switch t.Term {
	case ssa.TermJump:
	case ssa.TermBrIf:
		labels = []asm.Label{m.brIf(t.Args[0], labels[0], labels[1], next)}
	case ssa.TermBrTable:
		m.switchOn(m.Reg(t.Args[0]), labels[:len(labels)-1])
	}
	if last := labels[len(labels)-1]; last != next {
		m.b(last)
	}
}

// Return boxes the results into the interpreter's return slots: register
// results of a TermReturn go raw. A TermReturn then drops the frame, matching
// stack-code RETURN; every result is boxed before that. A raw i64 reaches a slot
// already boxed by compile's box pass, so only a narrow scalar boxes here, and
// that never exits.
func (m *Machine) Return(t ssa.Terminator) {
	registers := t.Term == ssa.TermReturn && len(m.fn.Registers) > 0
	words := m.words(t.Args, registers)
	base := len(m.fn.Kinds)
	if t.Term == ssa.TermReturn {
		base = 0
		m.sweep()
	}
	if registers {
		m.giveAll(words)
	} else {
		m.storeAll(words, base)
	}
	m.toEnd()
}

// Budget counts units off X24, the pinned budget, and branches to safepoint
// when it is spent.
func (m *Machine) Budget(safepoint asm.Label, units int64) {
	if units < 1<<12 {
		m.Emit(target.SUBSI(target.X24, target.X24, uint16(units)))
	} else {
		m.ldi(target.X16, uint64(units))
		m.Emit(target.SUBS(target.X24, target.X24, target.X16))
	}
	m.Emit(target.BCondLabel(target.OpBLE, safepoint))
}

func (m *Machine) Prologue(a *asm.Assembler, s compile.Site, l compile.Layout, args []asm.VReg) {
	*m = Machine{
		Assembler: a, Site: s, fn: l, layout: l.Continuation, temp: -1, end: a.Label(), entry: a.Label(),
		guards: map[ssa.Value]ssa.Shape{}, views: map[ssa.Value]array{}, bounds: map[ssa.Value]bound{},
	}
	m.Bind(m.entry)
	m.activate()
	m.zeroLocals()
	m.takeArguments(args)
	if l.Upvals {
		m.loadUpvals()
	}
}

// Epilogue ends a function: every return branches here to pop the record
// and the frame. Before it go the unwind and completion blocks a native
// suspension branched to.
func (m *Machine) Epilogue() {
	if m.unwind != 0 {
		m.leaveToPad()
	}
	if m.completion != 0 {
		m.complete()
	}
	m.Bind(m.end)
	m.leave()
	m.ret()
}

// Enter emits the Go entry stub after the epilogue so native-to-native calls
// still enter at offset 0. The stub loads pinned state and register arguments,
// calls the body through the Entry of its record, a rewind entry Go wrote
// there to resume a suspended continuation, or the body's own entry when Go
// wrote zero, then stages its register results raw in Context.Results,
// which Go boxes: no slot is written, so a body that returned by suspending
// leaves the image and params it wrote at the frame base as they are.
func (m *Machine) Enter() asm.Label {
	label := m.Label()
	m.Bind(label)
	m.pin()
	m.loadArguments()
	m.callBody()
	m.stageResults()
	m.popLink()
	return label
}

// Exit stores words to Context.Results, X27 to Context.Next and X24 to
// Context.Budget (their only writer, so both are exact at every exit), writes
// the exit id, then calls the preserving stub through EXIT; a resumed exit
// reloads X24, which Go may have refilled. EXIT has BLR encoding with FlowNext,
// so uses stay live across the stub.
func (m *Machine) Exit(id int, k jit.Kind, words, uses []asm.VReg) {
	if k == jit.ExitRelease {
		done := m.Label()
		m.postpone(words[0], done)
		defer m.Bind(done)
	}
	m.stage(words)
	m.unpin()
	m.stri(Ctx, jit.OffsetExit, uint64(id))
	m.exit()
	for _, u := range uses {
		m.use(u)
	}
	if !k.Resumes() {
		m.Emit(target.BRK(0))
		return
	}
	m.resumed(k)
}

// Spill saves a value in a fixed spill slot.
func (m *Machine) Spill(reg asm.VReg, slot int) {
	m.Emit(target.New().Spill(reg, slot))
}

// Results loads each exit result from Context.Results.
func (m *Machine) Results(regs []asm.VReg) {
	for i, r := range regs {
		m.ldr(r, Ctx, jit.OffsetResults+uintptr(8*i))
	}
}

// Arch returns the ARM64 assembler target.
func (m *Machine) Arch() asm.Arch {
	return target.New()
}

// Reserve returns the scratch, budget, frame-base, context, and record-pointer
// registers, and Go's goroutine register X28, which the trampoline does not
// restore on its way back to Go.
func (m *Machine) Reserve() []asm.PReg {
	return []asm.PReg{target.X16, target.X17, target.X24, target.X25, Ctx, target.X27, target.X28}
}

// Lower emits op. The function op belongs to has passed [ssa.Verify], which
// fixes op's operand and result counts and types.
func (m *Machine) Lower(op ssa.Operation) {
	if u := lookup(op); u != nil {
		u(m, op)
		return
	}
	m.Serve()
}

// takeRewind loads the number of values Go delivered, zeroing Context.Rewind,
// and the handle of the innermost jit.Prompt.
func (m *Machine) takeRewind(count, handle asm.VReg) {
	m.ldr(count, Ctx, jit.OffsetRewind)
	m.str(target.XZR, Ctx, jit.OffsetRewind)
	m.add(count, count, -1)
	m.topPrompt(target.X16)
	m.ldr(handle, target.X16, jit.PromptCont)
}

// lift moves the count values Go delivered up to the base in X16, past
// themselves when the image is smaller: the last first.
func (m *Machine) lift(count asm.VReg) {
	value := m.vreg()
	move, moved := m.Label(), m.Label()
	m.Bind(move)
	m.cbz(count, moved)
	m.Emit(
		target.SUBI(count, count, 1),
		target.LSLI(target.X17, count, 3),
		target.ADD(value, target.X25, target.X17),
	)
	m.ldr(value, value, 0)
	m.Emit(target.ADD(target.X17, target.X16, target.X17))
	m.str(value, target.X17, 0)
	m.b(move)
	m.Bind(moved)
}

// declined returns to Go with Context.Rewind set.
func (m *Machine) declined() {
	m.stri(Ctx, jit.OffsetRewind, 1)
	m.ret()
}

// brIf branches to yes on a nonzero v, or to no on a zero one when yes is next,
// and returns the label of the other edge.
func (m *Machine) brIf(v ssa.Value, yes, no, next asm.Label) asm.Label {
	invert := yes == next
	if invert {
		yes, no = no, yes
	}
	switch {
	case v == m.flag && invert:
		m.bc(jumps[m.cond^1], yes)
	case v == m.flag:
		m.bc(jumps[m.cond], yes)
	case invert:
		m.cbz(m.Reg(v), yes)
	default:
		m.cbnz(m.Reg(v), yes)
	}
	return no
}

// words boxes each of vs that leaves as a word, and returns the registers.
func (m *Machine) words(vs []ssa.Value, registers bool) []asm.Reg {
	words := make([]asm.Reg, len(vs))
	for i, v := range vs {
		words[i] = m.Reg(v)
		if m.Type(v) != ssa.TypeRef && (!registers || m.fn.Registers[i] == types.KindRef) {
			words[i] = m.dup(m.box(v))
		}
	}
	return words
}

// giveAll moves words to the result registers, which stay live to the end.
func (m *Machine) giveAll(words []asm.Reg) {
	for i, word := range words {
		m.give(i, word)
	}
	for i := range words {
		m.use(register(i))
	}
}

// storeAll stores words to the slots at base.
func (m *Machine) storeAll(words []asm.Reg, base int) {
	for i, word := range words {
		m.str(word, target.X25, uintptr((base+i)*8))
	}
}

// sweep releases every slot of the frame that may hold a reference and clears
// it, as Interpreter.retire sweeps. A borrowed parameter is the caller's to
// release, but the frame Go enters owns it, whose record is the first.
func (m *Machine) sweep() {
	m.releaseBorrows()
	for i, k := range m.fn.Kinds {
		switch k.Repr() {
		case types.KindI32, types.KindF32, types.KindF64:
			continue
		}
		if i >= len(m.fn.Borrows) || !m.fn.Borrows[i] {
			m.releaseAt(target.X25, uintptr(i*8))
		}
		m.str(target.XZR, target.X25, uintptr(i*8))
	}
}

// releaseBorrows releases the borrowed parameters in the frame Go entered.
func (m *Machine) releaseBorrows() {
	if !slices.Contains(m.fn.Borrows, true) {
		return
	}
	skip := m.Label()
	m.Emit(target.ADDI(target.X16, Ctx, uint16(jit.OffsetRecords+jit.SizeofRecord)))
	m.bcmp(target.OpBNE, target.X27, target.X16, skip)
	for i, borrowed := range m.fn.Borrows {
		if borrowed {
			m.releaseAt(target.X25, uintptr(i*8))
		}
	}
	m.Bind(skip)
}

// switchOn branches to labels[i] when index is i.
func (m *Machine) switchOn(index asm.VReg, labels []asm.Label) {
	scratch := scratch(index.Width())
	for i, label := range labels {
		if i <= imm12 {
			m.Emit(target.CMPI(index, uint16(i)))
		} else {
			m.ldi(scratch, uint64(i))
			m.Emit(target.CMP(index, scratch))
		}
		m.Emit(target.BCondLabel(target.OpBEQ, label))
	}
}

// zeroLocals starts the non-parameter locals at their zeros, loading each
// distinct zero once.
func (m *Machine) zeroLocals() {
	zeros := m.fn.Zeros
	base := len(m.fn.Kinds) - len(zeros)
	for i, word := range zeros {
		if slices.Contains(zeros[:i], word) {
			continue
		}
		src := target.XZR
		if word != 0 {
			m.ldi(target.X16, uint64(word))
			src = target.X16
		}
		for j := i; j < len(zeros); j++ {
			if zeros[j] == word {
				m.str(src, target.X25, uintptr((base+j)*8))
			}
		}
	}
}

// takeArguments moves the register-convention arguments into args.
func (m *Machine) takeArguments(args []asm.VReg) {
	for i := range args {
		m.Emit(target.DEF(register(i)))
	}
	for i, dst := range args {
		m.take(dst, i)
	}
}

// loadUpvals loads the upvals base of the activation.
func (m *Machine) loadUpvals() {
	m.upvals = m.vreg()
	m.ldr(m.upvals, Ctx, jit.OffsetUpvals)
}

// leaveToPad is the block that leaves the activation for its caller's pad,
// which the marker at its return address names.
func (m *Machine) leaveToPad() {
	m.Bind(m.unwind)
	m.leave()
	m.Emit(
		target.LDR(target.W16, target.LR, 0),
		target.LSRI(target.X16, target.X16, 5),
		target.ANDI(target.X16, target.X16, 0xFFFF),
		target.LSLI(target.X16, target.X16, 2),
		target.ADD(target.X16, target.LR, target.X16),
		target.BR(target.X16),
	)
}

// loadArguments loads the register-convention arguments from their slots.
func (m *Machine) loadArguments() {
	for i, k := range m.fn.Arguments {
		dst := register(i)
		switch k.Repr() {
		case types.KindRef, types.KindF64:
			m.ldr(dst, target.X25, uintptr(8*i))
		case types.KindI64:
			m.ldr(dst, target.X25, uintptr(8*i))
			m.Emit(target.SBFX(dst, dst, 0, types.VBits))
		default:
			m.ldr(asm.NewPReg(dst.ID(), asm.RegTypeInt, asm.Width32), target.X25, uintptr(8*i))
		}
	}
}

// callBody calls the body through the Entry of its record, else its own, and
// keeps the budget it left.
func (m *Machine) callBody() {
	call := m.Label()
	m.call = m.Label()
	m.Bind(m.call)
	m.Emit(
		target.SUBI(target.SP, target.SP, 16),
		target.STR(target.LR, target.SP, 8),
		target.LDR(target.X16, target.X27, int16(jit.RecordEntry)),
		target.CBNZLabel(target.X16, call),
		target.ADRLabel(target.X16, m.entry),
	)
	m.Bind(call)
	m.Emit(target.BLR(target.X16))
	m.str(target.X24, Ctx, jit.OffsetBudget)
}

// stageResults stores the register results to Context.Results.
func (m *Machine) stageResults() {
	switch len(m.fn.Registers) {
	case 0:
	case 1:
		m.str(register(0), Ctx, jit.OffsetResults)
	default:
		m.Emit(target.STP(register(0), register(1), Ctx, int16(jit.OffsetResults)))
	}
}

// popLink returns through the link callBody saved.
func (m *Machine) popLink() {
	m.ldr(target.LR, target.SP, 8)
	m.Emit(target.ADDI(target.SP, target.SP, 16))
	m.ret()
}

// ret returns from the native function.
func (m *Machine) ret() {
	m.Emit(target.RET())
}

// stage stores words to Context.Results, in order.
func (m *Machine) stage(words []asm.VReg) {
	for i, w := range words {
		m.str(w, Ctx, jit.OffsetResults+uintptr(8*i))
	}
}

// unpin stores the pinned registers an exit reports.
func (m *Machine) unpin() {
	m.str(target.X27, Ctx, jit.OffsetNext)
	m.str(target.X24, Ctx, jit.OffsetBudget)
}

// exit calls the preserving stub.
func (m *Machine) exit() {
	stub := jit.OffsetStub
	if m.fn.Ints {
		stub = jit.OffsetInts
	}
	m.ldr(target.X16, Ctx, stub)
	m.Emit(target.EXIT(target.X16))
}

// resumed reloads what an exit of kind k resumes with.
func (m *Machine) resumed(k jit.Kind) {
	m.ldr(target.X24, Ctx, jit.OffsetBudget)
	if k == jit.ExitBox {
		m.ldr(target.X16, Ctx, jit.OffsetResults)
	}
}

// leave drops the activation's record and frame and reloads its return
// address. Unlike Interpreter.leave it releases no callee reference: the
// caller does.
func (m *Machine) leave() {
	m.Emit(
		target.SUBI(target.X27, target.X27, uint16(jit.SizeofRecord)),
		asm.Instruction{Op: uint16(target.OpADDI), Dst: asm.Physical(target.SP), Src1: asm.Physical(target.SP), Src2: asm.Slots()},
		target.LDR(target.LR, target.SP, 8),
		target.ADDI(target.SP, target.SP, 16),
	)
}

// postpone hands ref, whose last reference is dropped, to Context.Released
// while it has room, for the interpreter to release at its next exit, and goes
// on at done.
func (m *Machine) postpone(ref asm.VReg, done asm.Label) {
	full := m.Label()
	m.Emit(
		target.LDR(target.X17, Ctx, int16(jit.OffsetFree)),
		target.CBZLabel(target.X17, full),
		target.SUBI(target.X17, target.X17, 1),
		target.STR(target.X17, Ctx, int16(jit.OffsetFree)),
		target.LSLI(target.X17, target.X17, 3),
		target.ADD(target.X16, Ctx, target.X17),
		target.STR(ref, target.X16, int16(jit.OffsetReleased)),
		target.BLabel(done),
	)
	m.Bind(full)
}

// pin loads the pinned registers.
func (m *Machine) pin() {
	m.Emit(
		target.LDR(target.X25, Ctx, int16(jit.OffsetFB)),
		target.LDR(target.X27, Ctx, int16(jit.OffsetNext)),
		target.LDR(target.X24, Ctx, int16(jit.OffsetBudget)),
	)
}

// offset is ptr advanced by idx elements of 1<<shift bytes.
func (m *Machine) offset(ptr, idx asm.Reg, shift uint8) asm.VReg {
	off := m.vreg()
	m.Emit(target.LSLI(off, idx, shift), target.ADD(off, ptr, off))
	return off
}

// hold moves a boxed word out of X16, where box leaves it, so it outlives the
// next step.
func (m *Machine) hold(word asm.Reg) asm.VReg {
	if v, ok := word.(asm.VReg); ok {
		return v
	}
	v := m.vreg()
	m.mov(v, word)
	return v
}

// fvreg returns a fresh float scratch register at width.
func (m *Machine) fvreg(width asm.RegWidth) asm.VReg {
	m.temp--
	return asm.NewVReg(m.temp, asm.RegTypeFloat, width)
}

// movw copies the low 32 bits of src into dst.
func (m *Machine) movw(dst, src asm.Reg) {
	m.Emit(target.MOVW(dst, src))
}

// use keeps r live up to here.
func (m *Machine) use(r asm.Reg) {
	m.Emit(target.USE(r))
}

// bc branches to l when cond holds of the flags.
func (m *Machine) bc(cond target.Op, l asm.Label) {
	m.Emit(target.BCondLabel(cond, l))
}

// cbnz branches to l when r is not zero.
func (m *Machine) cbnz(r asm.Reg, l asm.Label) {
	m.Emit(target.CBNZLabel(r, l))
}

// dup is a copy of src in a register of its own.
func (m *Machine) dup(src asm.Reg) asm.VReg {
	v := m.vreg()
	m.mov(v, src)
	return v
}

// replace stores ref word at p, then releases the word it overwrote.
func (m *Machine) replace(p address, word asm.Reg) {
	old := m.vreg()
	m.ldx(old, p)
	m.stx(word, p)
	m.release(old)
}

// ldx loads the 8 bytes at p into dst.
func (m *Machine) ldx(dst asm.Reg, p address) {
	m.Emit(p.row(target.LDR, target.LDRR, dst))
}

// stx stores the 8 bytes of src at p.
func (m *Machine) stx(src asm.Reg, p address) {
	m.Emit(p.row(target.STR, target.STRR, src))
}

// row is the access at p: imm's form for an offset, reg's for an index.
func (p address) row(imm func(r, base asm.Reg, offset int16) asm.Instruction, reg func(r, base, index asm.Reg) asm.Instruction, r asm.Reg) asm.Instruction {
	if p.index == nil {
		return imm(r, p.base, p.offset)
	}
	return reg(r, p.base, p.index)
}

// borrowI64 reads into dst the i64 in word, as interp.(*Interpreter).borrowI64
// does: a word tagged Ref reads the heap-promoted I64 through its itab (any
// other object branches to miss) and data word, and keeps its count; every
// other word sign-extends its 49-bit payload. I64 and Ref tags differ only in
// bit 49, so the inline path tests that bit and branches past the ref path.
func (m *Machine) borrowI64(word, dst asm.Reg, miss asm.Label) {
	inline, done := m.Label(), m.Label()
	m.Emit(target.LSRI(target.X16, word, types.VBits), target.TSTI(target.X16, 1), target.BCondLabel(target.OpBEQ, inline))
	m.bnei(types.Mark(types.KindRef)>>types.VBits, inline)
	m.loadI64(word, dst, miss)
	m.b(done)

	m.Bind(inline)
	m.Emit(target.SBFX(dst, word, 0, types.VBits))
	m.Bind(done)
}

// loadI64 loads into dst the integer of the I64 cell the ref word ref names,
// branching to miss when it names any other object.
func (m *Machine) loadI64(ref, dst asm.Reg, miss asm.Label) {
	heap := m.heap(ref)
	m.bnitab(heap, jit.Itab(types.I64(0)), miss)
	m.ldr(dst, heap, jit.OffsetData)
	m.ldr(dst, dst, 0)
}

// bnitab branches to miss unless the heap slot at addr holds a value of itab,
// with the slot's itab in X16.
func (m *Machine) bnitab(addr asm.Reg, itab uintptr, miss asm.Label) {
	m.ldr(target.X16, addr, 0)
	m.bnei(uint64(itab), miss)
}

// btop branches to miss when X16 lies above Context.Top; X17 is scratch.
func (m *Machine) btop(miss asm.Label) {
	m.ldr(target.X17, Ctx, jit.OffsetTop)
	m.bcmp(target.OpBHI, target.X16, target.X17, miss)
}

// elems moves header, the heap data word of an array of elem, to its slice
// header: the Elems embedded in *types.Array for KindRef, else itself.
func (m *Machine) elems(header asm.Reg, elem types.Kind) {
	if elem == types.KindRef {
		m.add(header, header, int64(jit.OffsetArrayElems))
	}
}

// ldState loads the state of the continuation cont into X16.
func (m *Machine) ldState(cont asm.Reg) {
	m.Emit(target.LDRB(target.X16, cont, int16(m.layout.State)))
}

// nonzero sets dst to whether x is not zero.
func (m *Machine) nonzero(dst, x asm.Reg) {
	m.Emit(target.CMPI(x, 0), target.CSET(dst, target.CondNE))
}

// unwinding emits the out-of-line code of a call a suspension may unwind
// through: the pad it enters the activation by, and the entry a resumption does.
func (m *Machine) unwinding(c compile.Call) {
	if c.Point == nil {
		return
	}
	m.Later(func() {
		u := m.pad(c)
		root := m.bodyBase(u.next)
		m.place(u.frame, root, c.Point)
		m.unwindOn(c, u)
		if c.Point.Rewinds {
			m.reload(c.Point)
			m.unlend(c)
			m.reenter(c)
		}
	})
}

// unwindingBody is unwinding for a RESUME, whose prompt becomes the image's
// innermost and is pushed again.
func (m *Machine) unwindingBody(c compile.Resume) {
	if c.Point == nil {
		return
	}
	m.Later(func() {
		u := m.pad(c.Call)
		prompt, slot := m.popPrompt(c.Point, u)
		root := m.bodyBase(u.next)
		m.place(u.frame, root, c.Point)
		m.savePrompt(c, u, prompt, slot, root)
		m.unwindOn(c.Call, u)
		if c.Point.Rewinds {
			m.reload(c.Point)
			m.unlend(c.Call)
			m.repush(c)
			m.reenter(c.Call)
		}
	})
}

// savePrompt writes the popped prompt into the image's inner prompt at slot:
// the frame and base of its body's root and its handle.
func (m *Machine) savePrompt(c compile.Resume, u unwound, prompt, slot, root asm.VReg) {
	pl := m.layout.Prompt
	m.Emit(target.ADDI(target.X16, u.depth, 1))
	m.str(target.X16, slot, pl.FP)
	m.ldi(target.X16, uint64(8*c.Base))
	m.Emit(target.ADD(target.X16, target.X25, target.X16))
	m.slotsBetween(target.X16, root)
	m.str(target.X16, slot, pl.SP)
	m.ldr(target.X16, prompt, jit.PromptCont)
	m.Emit(target.SBFX(target.X16, target.X16, 0, 32))
	m.str(target.X16, slot, pl.Cont)
	m.str(prompt, Ctx, jit.OffsetPrompt)
}

// pad enters the activation from the callee's unwind, with X25 at the callee
// frame. It flushes the values of c's Point to their slots, retains each
// argument the callee borrowed of a lent value, and finds this activation's
// frame of the image.
func (m *Machine) pad(c compile.Call) unwound {
	m.Bind(c.Point.Pad)
	m.frameDown(c.Base)
	m.flush(c.Point)
	m.retainLent(c)
	next, handle := m.prompted()
	u := unwound{next: next, check: m.Label()}
	m.Bind(u.check)
	u.cont = m.container(handle)
	u.prepare, u.resume = m.Prepare(handle)
	u.depth = m.depth(next)
	u.frame = m.frameAt(u.cont, u.depth)
	m.owned(u.frame, u.prepare)
	return u
}

// container is the heap slot's data word for a guarded ref: *types.Array or
// *types.Struct, the heap's own pointer-shaped representation.
func (m *Machine) container(ref asm.Reg) asm.VReg {
	return m.data(m.heap(ref))
}

// data loads the data word of the heap slot at addr.
func (m *Machine) data(addr asm.Reg) asm.VReg {
	data := m.vreg()
	m.ldr(data, addr, jit.OffsetData)
	return data
}

// heap is the address of ref's own heap slot: Context.Heap plus its index
// scaled by the 16 bytes of a slot's interface word pair.
func (m *Machine) heap(ref asm.Reg) asm.VReg {
	addr := m.vreg()
	m.Emit(
		target.SBFX(addr, ref, 0, 32), target.LSLI(addr, addr, 4),
		target.LDR(target.X16, Ctx, int16(jit.OffsetHeap)), target.ADD(addr, target.X16, addr),
	)
	return addr
}

// retainLent gives each lent argument of c the reference the image's callee
// frame owns.
func (m *Machine) retainLent(c compile.Call) {
	for _, i := range c.Lent {
		lent := m.vreg()
		m.ldr(lent, target.X25, uintptr(8*(c.Base+i)))
		m.retain(lent)
	}
}

// retain counts one more reference to ref, as Heap.Retain:
// never the null one.
func (m *Machine) retain(ref asm.VReg) {
	skip := m.Label()
	m.count(ref, skip)
	m.Emit(target.ADDI(target.X17, target.X17, 1), target.STR(target.X17, target.X16, 0))
	m.Bind(skip)
}

// prompted loads, from the prompt an unwind leaves to, the record end of the
// body's root and the handle.
func (m *Machine) prompted() (next, handle asm.VReg) {
	prompt, next, handle := m.vreg(), m.vreg(), m.vreg()
	m.ldr(prompt, Ctx, jit.OffsetUnwind+jit.UnwindPrompt)
	m.ldr(next, prompt, jit.PromptNext)
	m.ldr(handle, prompt, jit.PromptCont)
	return next, handle
}

// popPrompt returns the innermost prompt, the one a RESUME pushed, and its slot
// of the image's inner prompts, past those of the prompts below it the
// suspension skipped. A slot whose clause is another RESUME's is not ready.
func (m *Machine) popPrompt(p *compile.Point, u unwound) (prompt, slot asm.VReg) {
	pl := m.layout.Prompt
	prompt, slot = m.vreg(), m.vreg()
	m.topPrompt(prompt)
	m.ldr(target.X16, Ctx, jit.OffsetUnwind+jit.UnwindPrompt)
	m.promptsAbove(prompt, target.X16)
	m.ldi(target.X17, uint64(pl.Size))
	m.Emit(target.MUL(target.X16, target.X16, target.X17))
	m.ldr(slot, u.cont, m.layout.Prompts)
	m.Emit(target.ADD(slot, slot, target.X16))
	m.ldr(target.X16, slot, pl.Clause)
	m.cbz(target.X16, u.prepare)
	m.ldr(target.X16, target.X16, pl.Site)
	m.bnei(uint64(m.fn.Address)<<32|uint64(p.IP), u.prepare)
	return prompt, slot
}

// unwindOn ends a pad: it writes the callee frame's release, and completes the
// image at the body's root, else leaves for the caller's pad.
func (m *Machine) unwindOn(c compile.Call, u unwound) {
	m.releaseBit(c.Owned)
	unwind := m.leaves()
	m.Emit(target.STRB(target.X16, u.frame, int16(m.layout.Frame.Size+m.layout.Frame.Release)))
	m.bcmp(target.OpBEQ, target.X27, u.next, m.completes())
	m.b(unwind)
	m.Bind(u.resume)
	m.b(u.check)
}

// releaseBit sets X16 to whether a frame owns its callee.
func (m *Machine) releaseBit(owned bool) {
	if owned {
		m.Emit(target.MOVZ(target.X16, 1, 0))
		return
	}
	m.mov(target.X16, target.XZR)
}

// completes is the block that completes an image at the body's root.
func (m *Machine) completes() asm.Label {
	if m.completion == 0 {
		m.completion = m.Label()
	}
	return m.completion
}

// reload emits the rewind entry of p: the activation's prologue, without
// zeroing its locals, then the reload of every value the code past p reads.
// The entry names its mark, which admit reads before it enters.
func (m *Machine) reload(p *compile.Point) {
	m.Bind(p.Entry)
	m.Emit(target.MARKImm(uint16(p.Mark)), target.MARKImm(uint16(p.Mark>>16)))
	m.activate()
	m.reloadValues(p)
}

// activate records an activation and builds its frame, as a prologue does: the
// caller's spill base, stack pointer, and return address.
func (m *Machine) activate() {
	m.Emit(
		target.ADDI(target.X16, target.SP, 0),
		target.SUBI(target.SP, target.SP, 16),
		target.STR(target.LR, target.SP, 8),
		asm.Instruction{Op: uint16(target.OpSUBI), Dst: asm.Physical(target.SP), Src1: asm.Physical(target.SP), Src2: asm.Slots()},
		target.STP(target.X25, target.X16, target.X27, int16(jit.RecordFB)),
		target.STR(target.LR, target.X27, int16(jit.RecordPC)),
		target.ADDI(target.X27, target.X27, uint16(jit.SizeofRecord)),
	)
}

// reloadValues loads the values of p back from their slots and constants.
func (m *Machine) reloadValues(p *compile.Point) {
	for i, o := range p.Stack {
		m.ldr(m.Reg(o.Value), target.X25, uintptr(8*(len(m.fn.Kinds)+i)))
	}
	for _, local := range p.Locals {
		m.ldr(m.Reg(local.Value), target.X25, uintptr(8*local.Index))
	}
	for _, v := range p.Consts {
		word, _ := m.Word(v)
		m.Const(m.Reg(v), word)
	}
	for i, r := range p.Params {
		if r != (asm.VReg{}) {
			m.ldr(r, target.X25, uintptr(8*i))
		}
	}
}

// unlend releases the lent arguments of c, which its pad retained.
func (m *Machine) unlend(c compile.Call) {
	for _, i := range c.Lent {
		m.releaseAt(target.X25, uintptr(8*(c.Base+i)))
	}
}

// repush pushes the prompt of c again: the resumer left its handle in the slot.
func (m *Machine) repush(c compile.Resume) {
	prompt := m.vreg()
	m.ldr(prompt, Ctx, jit.OffsetPrompt)
	m.Emit(target.ADDI(target.X16, target.X27, uint16(jit.SizeofRecord)))
	m.str(target.X16, prompt, jit.PromptNext)
	m.ldr(m.Reg(c.Target), prompt, jit.PromptCont)
	m.tags(prompt, c)
	m.add(prompt, prompt, int64(jit.SizeofPrompt))
	m.str(prompt, Ctx, jit.OffsetPrompt)
}

// reenter enters the callee frame of c by the next record's Entry, with the
// call's return address as its link.
func (m *Machine) reenter(c compile.Call) {
	m.frameUp(c.Base)
	m.ldr(target.X16, target.X27, jit.RecordEntry)
	m.Emit(target.ADRLabel(target.LR, c.Return), target.BR(target.X16))
}

// complete emits the completion block: at the body root, X25 its frame base, it
// copies the image's slots up to Context.Unwind.End, sets the image's
// lengths, its inner prompts' included, the root frame's release, and the
// suspended state, delivers the tag's params and the handle at the frame base,
// zeroing the slots above them up to the params' old end, and returns to the
// resumer.
func (m *Machine) complete() {
	m.Bind(m.completion)
	handle, cont, data, at, end := m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg()
	m.anchorRoot(handle, cont)
	m.ldr(end, Ctx, jit.OffsetUnwind+jit.UnwindEnd)
	m.ldr(data, cont, m.layout.Stack)
	m.mov(at, target.X25)
	m.copyTo(at, end, data)
	m.imageLengths(cont, end)
	m.setState(cont, m.layout.Suspended)
	params := m.vreg()
	m.ldr(params, Ctx, jit.OffsetUnwind+jit.UnwindParams)
	m.mov(at, target.X25)
	m.moveDown(params, end, at)
	m.str(handle, at, 0)
	m.add(at, at, 8)
	m.clearTo(at, end)
	m.toEnd()
}

// toEnd spends the budget unit of a return and branches to the epilogue: the
// last step of what Interpreter.retire does, after sweep and the stores.
func (m *Machine) toEnd() {
	m.Emit(target.SUBI(target.X24, target.X24, 1))
	m.b(m.end)
}

// setState writes state to the continuation cont.
func (m *Machine) setState(cont asm.Reg, state uint8) {
	m.ldi(target.X16, uint64(state))
	m.Emit(target.STRB(target.X16, cont, int16(m.layout.State)))
}

// anchorRoot loads into handle and cont the continuation of the prompt an
// unwind left to, and has the root frame of its image own its callee.
func (m *Machine) anchorRoot(handle, cont asm.VReg) {
	m.ldr(target.X16, Ctx, jit.OffsetUnwind+jit.UnwindPrompt)
	m.ldr(handle, target.X16, jit.PromptCont)
	m.Emit(target.SBFX(cont, handle, 0, 32), target.LSLI(cont, cont, 4))
	m.ldr(target.X16, Ctx, jit.OffsetHeap)
	m.Emit(target.ADD(cont, target.X16, cont))
	m.ldr(cont, cont, jit.OffsetData)
	m.ldr(target.X16, cont, m.layout.Frames)
	m.anchor(target.X17, target.X16)
}

// anchor has frame, a frame of an image, own its callee, through scratch, as
// Interpreter.anchor does, but adds no reference: the body holds it already.
func (m *Machine) anchor(scratch, frame asm.Reg) {
	m.Emit(target.MOVZ(scratch, 1, 0), target.STRB(scratch, frame, int16(m.layout.Frame.Release)))
}

// copyTo copies the words from at up to end to data.
func (m *Machine) copyTo(at, end, data asm.VReg) {
	copied, copying := m.Label(), m.Label()
	m.Bind(copying)
	m.bcmp(target.OpBEQ, at, end, copied)
	m.ldr(target.X16, at, 0)
	m.str(target.X16, data, 0)
	m.Emit(target.ADDI(at, at, 8), target.ADDI(data, data, 8))
	m.b(copying)
	m.Bind(copied)
}

// imageLengths sets the lengths of the image of cont, whose slots end at end.
func (m *Machine) imageLengths(cont, end asm.VReg) {
	m.slotsBetween(end, target.X25)
	m.str(target.X16, cont, m.layout.Stack+jit.OffsetSliceLen)
	m.ldr(target.X16, Ctx, jit.OffsetUnwind+jit.UnwindFrames)
	m.str(target.X16, cont, m.layout.Frames+jit.OffsetSliceLen)
	m.ldr(target.X16, Ctx, jit.OffsetUnwind+jit.UnwindPrompts)
	m.str(target.X16, cont, m.layout.Prompts+jit.OffsetSliceLen)
}

// moveDown moves n words from from to to, advancing both.
func (m *Machine) moveDown(n, from, to asm.VReg) {
	moved, moving := m.Label(), m.Label()
	m.Bind(moving)
	m.cbz(n, moved)
	m.ldr(target.X16, from, 0)
	m.str(target.X16, to, 0)
	m.Emit(target.ADDI(from, from, 8), target.ADDI(to, to, 8), target.SUBI(n, n, 1))
	m.b(moving)
	m.Bind(moved)
}

// clearTo zeroes the words from at up to end.
func (m *Machine) clearTo(at, end asm.VReg) {
	cleared, clearing := m.Label(), m.Label()
	m.Bind(clearing)
	m.bcmp(target.OpBCS, at, end, cleared)
	m.str(target.XZR, at, 0)
	m.add(at, at, 8)
	m.b(clearing)
	m.Bind(cleared)
}

// unwindTo writes this activation's frame of the image and leaves for its
// caller's pad, up to the root of the body s.prompt runs. Every activation up to
// it must have a pad, else the suspension falls back.
func (m *Machine) unwindTo(c compile.Suspend, s suspension) {
	m.skippedPrompts(c, s)
	m.pads(s.next, c.Fallback)
	j := m.depth(s.next)
	m.unwindFrames(j)
	m.limit(c.Point.Base)
	m.count(s.handle, c.Fallback)
	m.roomInImage(s, j)
	frame := m.frameAt(s.cont, j)
	m.owned(frame, s.prepare)
	root := m.bodyBase(s.next)
	m.roomInStack(s, root)
	m.tagMark(s.cont, c.Bit)
	m.flush(c.Point)
	m.spillParams(c)
	m.place(frame, root, c.Point)
	m.stri(Ctx, jit.OffsetUnwind+jit.UnwindParams, uint64(len(c.Params)))
	m.b(m.leaves())
}

// leaves is the block that leaves the activation for its caller's pad.
func (m *Machine) leaves() asm.Label {
	if m.unwind == 0 {
		m.unwind = m.Label()
	}
	return m.unwind
}

// skippedPrompts falls back unless the body's root lies below this
// activation, and records the prompt and the number above it, the image's
// inner prompts.
func (m *Machine) skippedPrompts(c compile.Suspend, s suspension) {
	m.bcmp(target.OpBHI, s.next, target.X27, c.Fallback)
	m.str(s.prompt, Ctx, jit.OffsetUnwind+jit.UnwindPrompt)
	m.ldr(target.X16, Ctx, jit.OffsetPrompt)
	m.promptsAbove(target.X16, s.prompt)
	m.str(target.X16, Ctx, jit.OffsetUnwind+jit.UnwindPrompts)
}

// promptsAbove sets X16 to the number of prompts above lo up to hi.
func (m *Machine) promptsAbove(hi, lo asm.Reg) {
	m.Emit(
		target.SUB(target.X16, hi, lo),
		target.LSRI(target.X16, target.X16, log2(jit.SizeofPrompt)),
		target.SUBI(target.X16, target.X16, 1),
	)
}

// unwindFrames records the image's frames, one past this activation's j.
func (m *Machine) unwindFrames(j asm.VReg) {
	m.Emit(target.ADDI(target.X16, j, 1))
	m.str(target.X16, Ctx, jit.OffsetUnwind+jit.UnwindFrames)
}

// roomInImage leaves for the interpreter unless the handle of s, whose count is
// in X17, has one reference and its image room for the frames and prompts.
func (m *Machine) roomInImage(s suspension, j asm.VReg) {
	m.sole(s.prepare)
	m.ldr(target.X16, s.cont, m.layout.Frames+jit.OffsetSliceCap)
	m.bcmp(target.OpBLS, target.X16, j, s.prepare)
	m.ldr(target.X16, s.cont, m.layout.Prompts+jit.OffsetSliceCap)
	m.ldr(target.X17, Ctx, jit.OffsetUnwind+jit.UnwindPrompts)
	m.bcmp(target.OpBCC, target.X16, target.X17, s.prepare)
}

// sole branches to miss unless the reference count just loaded into X17 is one.
func (m *Machine) sole(miss asm.Label) {
	m.bcmpi(target.OpBNE, target.X17, 1, miss)
}

// roomInStack leaves for the interpreter unless the image of s has room for the
// slots from root to Context.Unwind.End.
func (m *Machine) roomInStack(s suspension, root asm.VReg) {
	m.ldr(target.X16, Ctx, jit.OffsetUnwind+jit.UnwindEnd)
	m.slotsBetween(target.X16, root)
	m.ldr(target.X17, s.cont, m.layout.Stack+jit.OffsetSliceCap)
	m.bcmp(target.OpBCC, target.X17, target.X16, s.prepare)
}

// spillParams boxes each param of c into its operand slot, the wide ones being
// there already.
func (m *Machine) spillParams(c compile.Suspend) {
	for j, v := range c.Params {
		if m.Type(v) != ssa.TypeI64 {
			m.str(m.box(v), target.X25, uintptr(8*(c.Point.Base+j)))
		}
	}
}

// pads falls back unless the return address of every record from this
// activation's caller up to next names a pad.
func (m *Machine) pads(next asm.VReg, fallback asm.Label) {
	walk, walked := m.Label(), m.Label()
	at := m.vreg()
	m.mov(at, next)
	m.Bind(walk)
	m.bcmp(target.OpBEQ, at, target.X27, walked)
	m.ldr(target.X16, at, jit.RecordPC)
	m.ldr(target.W16, target.X16, 0)
	m.ldi(target.X17, target.MarkMask)
	m.Emit(target.AND(target.X16, target.X16, target.X17))
	m.bnei(target.MarkBits, fallback)
	m.add(at, at, int64(jit.SizeofRecord))
	m.b(walk)
	m.Bind(walked)
}

// mov copies src into the integer register dst.
func (m *Machine) mov(dst, src asm.Reg) {
	m.Emit(target.MOV(dst, src))
}

// b branches to l.
func (m *Machine) b(l asm.Label) {
	m.Emit(target.BLabel(l))
}

// limit stores the address past the activation's slots below base,
// Context.Unwind.End: where the image's slots end at a SUSPEND.
func (m *Machine) limit(base int) {
	m.ldi(target.X16, uint64(8*base))
	m.Emit(target.ADD(target.X16, target.X25, target.X16))
	m.str(target.X16, Ctx, jit.OffsetUnwind+jit.UnwindEnd)
}

// flush writes the values p holds, every reference among them owned, to their
// slots, boxed: what engine.frame does with an exit map. A promoted any
// local's slot still holds its entry word, whose reference it releases, as
// engine.writeback does.
func (m *Machine) flush(p *compile.Point) {
	for i, o := range p.Stack {
		m.str(m.box(o.Value), target.X25, uintptr(8*(len(m.fn.Kinds)+i)))
	}
	for _, local := range p.Locals {
		slot := ssa.Slot{Space: ssa.SpaceLocal, Index: local.Index}
		if m.Slot(slot) == ssa.TypeRef && m.Type(local.Value) != ssa.TypeRef {
			m.releaseAt(target.X25, uintptr(8*local.Index))
		}
		m.str(m.box(local.Value), target.X25, uintptr(8*local.Index))
	}
}

// box returns the register holding v as a boxed word. An i64 outside the
// inline range exits through Box, which takes made, and resumes with its heap
// ref in X16.
func (m *Machine) box(v ssa.Value, made ...int) asm.Reg {
	src, k := m.Reg(v), m.Type(v).Kind()
	switch k {
	case types.KindRef:
		return src
	case types.KindF64:
		m.fmov(target.X16, src)
		m.canonical(target.X16)
		return target.X16
	case types.KindI64:
		m.ldi(target.X16, 1<<(types.VBits-1))
		m.Emit(target.ADD(target.X17, src, target.X16), target.LSRI(target.X17, target.X17, types.VBits))
		exit, resume := m.Box(src, made...)
		m.Emit(
			target.CBNZLabel(target.X17, exit),
			target.ANDI(target.X16, src, types.VMask),
		)
		m.orTag(target.X16, k)
		m.Bind(resume)
		return target.X16
	case types.KindF32:
		m.fmov(target.W16, src)
	default:
		m.Emit(target.UXTW(target.X16, src))
	}
	m.orTag(target.X16, k)
	return target.X16
}

// canonical replaces the f64 bits in reg with types.BoxedNaN when they are a
// positive NaN, as BoxF64 does after every stack-code f64 op: one signed compare
// against +Inf, whose successor is BoxedNaN. X17 is scratch.
func (m *Machine) canonical(reg asm.Reg) {
	m.ldi(target.X17, uint64(types.BoxedNaN)-1)
	m.Emit(target.CMP(reg, target.X17), target.CSINC(reg, reg, target.X17, target.CondLE))
}

// fmov moves the bits of src into dst, either of them a float register.
func (m *Machine) fmov(dst, src asm.Reg) {
	m.Emit(target.FMOV(dst, src))
}

// releaseAt releases the reference at offset past base.
func (m *Machine) releaseAt(base asm.Reg, offset uintptr) {
	word := m.vreg()
	m.ldr(word, base, offset)
	m.release(word)
}

// release counts one reference to ref less, as Heap.Release:
// never the null one. The last reference leaves through the release stub.
func (m *Machine) release(ref asm.VReg) {
	last, resume := m.Release(ref)
	m.count(ref, resume)
	m.bcmpi(target.OpBLE, target.X17, 1, last)
	m.Emit(target.SUBI(target.X17, target.X17, 1), target.STR(target.X17, target.X16, 0))
	m.Bind(resume)
}

// count points X16 at the reference count of ref and loads it into X17. A
// value that is no reference skips, and so does the null one, a zero index. The
// count stays in X17 past rows that write only X16, as container's do: suspend
// tests it after them.
func (m *Machine) count(ref asm.VReg, skip asm.Label) {
	m.bnref(ref, skip)
	m.Emit(target.SBFX(target.X17, ref, 0, 32))
	m.cbz(target.X17, skip)
	m.ldr(target.X16, Ctx, jit.OffsetRC)
	m.Emit(target.LSLI(target.X17, target.X17, 3), target.ADD(target.X16, target.X16, target.X17))
	m.ldr(target.X17, target.X16, 0)
}

// cbz branches to l when r is zero.
func (m *Machine) cbz(r asm.Reg, l asm.Label) {
	m.Emit(target.CBZLabel(r, l))
}

// bcmpi is bcmp of x with the immediate n.
func (m *Machine) bcmpi(cond target.Op, x asm.Reg, n uint16, l asm.Label) {
	m.Emit(target.CMPI(x, n), target.BCondLabel(cond, l))
}

// orTag sets the tag of a boxed word of kind k in r.
func (m *Machine) orTag(r asm.Reg, k types.Kind) {
	m.ldi(target.X17, types.Mark(k))
	m.Emit(target.ORR(r, r, target.X17))
}

// bnref branches to miss unless ref is tagged Ref, leaving its tag in X16.
func (m *Machine) bnref(ref asm.Reg, miss asm.Label) {
	m.Emit(target.LSRI(target.X16, ref, types.VBits))
	m.bnei(types.Mark(types.KindRef)>>types.VBits, miss)
}

// depth is the image index of the running activation's frame: its records past
// next, where the record of the body's root ends.
func (m *Machine) depth(next asm.VReg) asm.VReg {
	j := m.vreg()
	m.Emit(target.SUB(j, target.X27, next), target.LSRI(j, j, log2(jit.SizeofRecord)))
	return j
}

// log2 is the shift that divides by the power of two n.
func log2(n uintptr) uint8 {
	return uint8(bits.TrailingZeros64(uint64(n)))
}

// bodyBase is the frame base of the body's root, whose record ends at next.
func (m *Machine) bodyBase(next asm.VReg) asm.VReg {
	fb := m.vreg()
	m.add(fb, next, -int64(jit.SizeofRecord))
	m.ldr(fb, fb, jit.RecordFB)
	return fb
}

// add is dst = x + n for an immediate n.
func (m *Machine) add(dst, x asm.Reg, n int64) {
	if n < 0 {
		m.Emit(target.SUBI(dst, x, uint16(-n)))
		return
	}
	m.Emit(target.ADDI(dst, x, uint16(n)))
}

// frameAt is the address of frame j of cont's image.
func (m *Machine) frameAt(cont, j asm.VReg) asm.VReg {
	f := m.vreg()
	m.ldi(target.X16, uint64(m.layout.Frame.Size))
	m.Emit(target.MUL(target.X16, j, target.X16))
	m.ldr(f, cont, m.layout.Frames)
	m.Emit(target.ADD(f, f, target.X16))
	return f
}

// vreg is a fresh 64-bit register no SSA value names.
func (m *Machine) vreg() asm.VReg {
	return m.ivreg(asm.Width64)
}

// ivreg returns a fresh integer scratch register at width, tracked by the
// allocator like any SSA temp.
func (m *Machine) ivreg(width asm.RegWidth) asm.VReg {
	m.temp--
	return asm.NewVReg(m.temp, asm.RegTypeInt, width)
}

// owned branches to miss unless frame, a frame of an image, runs this function
// through its own reference, so its stack code and upvals are already the
// function's.
func (m *Machine) owned(frame asm.VReg, miss asm.Label) {
	for _, at := range []uintptr{m.layout.Frame.Addr, m.layout.Frame.Ref} {
		m.ldr(target.X16, frame, at)
		m.bnei(uint64(m.fn.Address), miss)
	}
}

// bnei branches to miss unless X16 holds word; X17 is scratch.
func (m *Machine) bnei(word uint64, miss asm.Label) {
	m.ldi(target.X17, word)
	m.bcmp(target.OpBNE, target.X16, target.X17, miss)
}

// ldr loads dst from offset past base.
func (m *Machine) ldr(dst, base asm.Reg, offset uintptr) {
	m.Emit(target.LDR(dst, base, int16(offset)))
}

// bcmp branches to l when cond holds of x compared with y.
func (m *Machine) bcmp(cond target.Op, x, y asm.Reg, l asm.Label) {
	m.Emit(target.CMP(x, y), target.BCondLabel(cond, l))
}

// place writes frame's mark, its resume ip, and its base relative to root, the
// frame base of the body's root.
func (m *Machine) place(frame, root asm.VReg, p *compile.Point) {
	m.mark(frame, p)
	m.stri(frame, m.layout.Frame.IP, uint64(p.IP))
	m.rebase(frame, root)
}

// stri stores the constant w at offset past base, through X16.
func (m *Machine) stri(base asm.Reg, offset uintptr, w uint64) {
	m.ldi(target.X16, w)
	m.str(target.X16, base, offset)
}

// rebase writes to frame its base relative to root.
func (m *Machine) rebase(frame, root asm.VReg) {
	m.slotsBetween(target.X25, root)
	m.str(target.X16, frame, m.layout.Frame.BP)
}

// str stores src at offset past base.
func (m *Machine) str(src, base asm.Reg, offset uintptr) {
	m.Emit(target.STR(src, base, int16(offset)))
}

// slotsBetween sets X16 to the number of slots from lo up to hi.
func (m *Machine) slotsBetween(hi, lo asm.Reg) {
	m.Emit(target.SUB(target.X16, hi, lo), target.LSRI(target.X16, target.X16, 3))
}

// mark writes p's mark to frame.
func (m *Machine) mark(frame asm.VReg, p *compile.Point) {
	m.ldi(target.X16, uint64(p.Mark))
	m.Emit(target.STRW(target.W16, frame, int16(m.layout.Frame.Mark)))
}

// ldi loads the constant w into dst.
func (m *Machine) ldi(dst asm.Reg, w uint64) {
	m.Emit(target.LDI(dst, w)...)
}
