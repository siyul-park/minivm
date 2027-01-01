// Package arm64 lowers SSA to ARM64 rows.
package arm64

import (
	"slices"

	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/jit/object"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

// Machine emits ARM64 rows for compile.Lower. X25 holds the frame base,
// the address of the activation's VM slot 0; X16 and X17 are scratch inside
// one lowered row sequence.
type Machine struct {
	*asm.Assembler
	compile.Driver
	fn   compile.Layout
	temp int32
	// entry is the function's own first row, what Context.Natives would
	// hold for it: a self call branches here directly. end is its epilogue,
	// and call where the Go entry stub, past its loads, calls the body
	// through its record's Entry: Restore branches to it once it rewound.
	entry, end, call asm.Label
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
	// flag is the compare Driver.Fuse left in the condition flags, true
	// under cond, for the TermBrIf right after it.
	flag ssa.Value
	cond uint8
	// objects lowers what no target changes.
	objects *object.Lowering
}

// bound is an index register proven within the view an OpArrayBound names.
type bound struct {
	view  ssa.Value
	index asm.VReg
}

// Ctx holds the *jit.Context for as long as native code runs: the trampoline
// (internal/jit/enter_arm64.s) hands it over in R26 and reads it back on every
// exit, so native code never writes it.
const Ctx = target.X26

// imm12 is the largest immediate the lowerings place in one 12-bit field.
const imm12 = 0xFFF

// New returns an ARM64 machine.
func New() *Machine {
	return &Machine{}
}

// Restore emits the stub through which Go resumes a suspended body: with the
// Go entry stub's loads, it restores the continuation the innermost jit.Prompt
// holds, and calls the body through the rewind entry in the first record, past
// Enter's loads. It returns to Go at once when it declines the image.
func (m *Machine) Restore() asm.Label {
	label, declined := m.Label(), m.Label()
	m.Bind(label)
	m.pin()
	m.objects.Rewind(declined)
	m.Jump(m.call)
	m.Bind(declined)
	m.ret()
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
		m.Jump(last)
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
		for i, word := range words {
			m.give(i, word)
		}
		// The result registers stay live to the end.
		for i := range words {
			m.use(register(i))
		}
	} else {
		for i, word := range words {
			m.str(word, target.X25, uintptr((base+i)*8))
		}
	}
	m.Finish()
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
	m.Emit(target.BCondLabel(target.CondLE, safepoint))
}

func (m *Machine) Prologue(a *asm.Assembler, s compile.Driver, l compile.Layout, args []asm.VReg) {
	*m = Machine{
		Assembler: a, Driver: s, fn: l, temp: -1, end: a.Label(), entry: a.Label(),
		guards: map[ssa.Value]ssa.Shape{}, views: map[ssa.Value]array{}, bounds: map[ssa.Value]bound{},
	}
	m.objects = object.New(m, l, m.guards)
	m.Bind(m.entry)
	m.Activate()
	m.zeroLocals()
	m.takeArguments(args)
	if l.Upvals {
		m.upvals = m.vreg()
		m.ldr(m.upvals, Ctx, jit.OffsetUpvals)
	}
}

// Epilogue ends a function: every return branches here to pop the record
// and the frame. Before it go the blocks a native suspension branched to.
func (m *Machine) Epilogue() {
	m.objects.Epilogue()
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
	m.ldr(target.LR, target.SP, 8)
	m.Emit(target.ADDI(target.SP, target.SP, 16))
	m.ret()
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
	for i, w := range words {
		m.str(w, Ctx, jit.OffsetResults+uintptr(8*i))
	}
	m.str(target.X27, Ctx, jit.OffsetNext)
	m.str(target.X24, Ctx, jit.OffsetBudget)
	m.stri(Ctx, jit.OffsetExit, uint64(id))
	stub := jit.OffsetStub
	if m.fn.Ints {
		stub = jit.OffsetInts
	}
	m.ldr(target.X16, Ctx, stub)
	m.Emit(target.EXIT(target.X16))
	for _, u := range uses {
		m.use(u)
	}
	if !k.Resumes() {
		m.Emit(target.BRK(0))
		return
	}
	m.ldr(target.X24, Ctx, jit.OffsetBudget)
	if k == jit.ExitBox {
		m.ldr(target.X16, Ctx, jit.OffsetResults)
	}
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
	if !m.objects.Lower(op) {
		m.Serve()
	}
}

// BorrowI64 reads into dst the i64 in word, as interp.(*Interpreter).borrowI64
// does: a word tagged Ref reads the heap-promoted I64 through its itab (any
// other object branches to miss) and data word, and keeps its count; every
// other word sign-extends its 49-bit payload. I64 and Ref tags differ only in
// bit 49, so the inline path tests that bit and branches past the ref path.
func (m *Machine) BorrowI64(word, dst asm.Reg, miss asm.Label) {
	inline, done := m.Label(), m.Label()
	m.Emit(target.LSRI(target.X16, word, types.VBits), target.TSTI(target.X16, 1), target.BCondLabel(target.CondEQ, inline))
	m.bnei(types.Mark(types.KindRef)>>types.VBits, inline)
	m.objects.LoadI64(word, dst, miss)
	m.Jump(done)

	m.Bind(inline)
	m.Emit(target.SBFX(dst, word, 0, types.VBits))
	m.Bind(done)
}

// Expect branches to miss unless the heap slot at addr holds a value of itab,
// with the slot's itab in X16.
func (m *Machine) Expect(addr asm.Reg, itab uintptr, miss asm.Label) {
	m.ldr(target.X16, addr, 0)
	m.bnei(uint64(itab), miss)
}

// Retain counts one more reference to ref, as Heap.Retain does:
// never the null one.
func (m *Machine) Retain(ref asm.VReg) {
	skip := m.Label()
	m.count(ref, skip)
	m.Emit(target.ADDI(target.X17, target.X17, 1), target.STR(target.X17, target.X16, 0))
	m.Bind(skip)
}

// Activate records an activation and builds its frame, as a prologue does: the
// caller's spill base, stack pointer, and return address.
func (m *Machine) Activate() {
	m.Emit(
		target.ADDI(target.X16, target.SP, 0),
		target.SUBI(target.SP, target.SP, 16),
		target.STR(target.LR, target.SP, 8),
		asm.Instruction{Op: uint16(target.OpSUBI), Dst: target.SP, Src1: target.SP, Src2: asm.Slots{}},
		target.STP(target.X25, target.X16, target.X27, int16(jit.RecordFB)),
		target.STR(target.LR, target.X27, int16(jit.RecordPC)),
		target.ADDI(target.X27, target.X27, uint16(jit.SizeofRecord)),
	)
}

// Heap is the address of ref's own heap slot: Context.Heap plus its index
// scaled by the 16 bytes of a slot's interface word pair.
func (m *Machine) Heap(ref asm.Reg) asm.VReg {
	addr := m.vreg()
	m.Emit(
		target.SBFX(addr, ref, 0, 32), target.LSLI(addr, addr, 4),
		target.LDR(target.X16, Ctx, int16(jit.OffsetHeap)), target.ADD(addr, target.X16, addr),
	)
	return addr
}

// Finish spends the budget unit of a return and branches to the epilogue: the
// last step of what Interpreter.retire does, after sweep and the stores.
func (m *Machine) Finish() {
	m.Emit(target.SUBI(target.X24, target.X24, 1))
	m.Jump(m.end)
}

// Drop counts one reference to ref less, as Heap.Release does:
// never the null one. The last reference leaves through the release stub.
func (m *Machine) Drop(ref asm.VReg) {
	last, resume := m.Release(ref)
	m.count(ref, resume)
	m.bcmpi(target.CondLE, target.X17, 1, last)
	m.Emit(target.SUBI(target.X17, target.X17, 1), target.STR(target.X17, target.X16, 0))
	m.Bind(resume)
}

// Tag sets the tag of a boxed word of kind k in r.
func (m *Machine) Tag(r asm.Reg, k types.Kind) {
	m.ldi(target.X17, types.Mark(k))
	m.Emit(target.ORR(r, r, target.X17))
}

// ExpectRef branches to miss unless ref is tagged Ref, leaving its tag in X16.
func (m *Machine) ExpectRef(ref asm.Reg, miss asm.Label) {
	m.Emit(target.LSRI(target.X16, ref, types.VBits))
	m.bnei(types.Mark(types.KindRef)>>types.VBits, miss)
}

// Temp returns a fresh register no SSA value names, tracked by the allocator
// like any SSA temp.
func (m *Machine) Temp(typ asm.RegType, width asm.RegWidth) asm.VReg {
	m.temp--
	return asm.NewVReg(m.temp, typ, width)
}

func (m *Machine) Load(dst asm.Reg, p object.Address) {
	switch {
	case p.Size == 1:
		m.Emit(row(p, target.LDRB, target.LDRBR, dst))
	case p.Size == 2:
		m.Emit(target.LDRH(dst, p.Base, int16(p.Offset)))
	case p.Size == 4 && dst.Width() == asm.Width64:
		m.Emit(row(p, target.LDR, target.LDRR, target.W16))
		m.mov(dst, target.X16)
	default:
		m.Emit(row(p, target.LDR, target.LDRR, dst))
	}
}

func (m *Machine) Store(p object.Address, src asm.Operand) {
	r, ok := src.(asm.Reg)
	if !ok {
		r = target.XZR
		if src != asm.Imm(0) {
			m.ldi(target.X16, uint64(src.(asm.Imm)))
			r = target.X16
		}
	}
	switch p.Size {
	case 1:
		m.Emit(row(p, target.STRB, target.STRBR, r))
	case 4:
		m.Emit(row(p, target.STRW, target.STRWR, r))
	default:
		m.Emit(row(p, target.STR, target.STRR, r))
	}
}

func (m *Machine) Locate(dst asm.Reg, p object.Address) {
	m.Add(dst, p.Base, asm.Imm(p.Offset))
}

func (m *Machine) Add(dst, x asm.Reg, y asm.Operand) {
	if n, ok := y.(asm.Imm); ok && n < 0 && n >= -imm12 {
		m.Emit(target.SUBI(dst, x, uint16(-n)))
		return
	}
	m.operate(target.ADDI, target.ADD, dst, x, m.small(y))
}

func (m *Machine) Sub(dst, x asm.Reg, y asm.Operand) {
	m.operate(target.SUBI, target.SUB, dst, x, m.small(y))
}

func (m *Machine) And(dst, x asm.Reg, y asm.Operand) {
	m.operate(target.ANDI, target.AND, dst, x, y)
}

func (m *Machine) Or(dst, x asm.Reg, y asm.Operand) {
	m.operate(target.ORRI, target.ORR, dst, x, y)
}

func (m *Machine) Xor(dst, x asm.Reg, y asm.Operand) {
	m.operate(target.EORI, target.EOR, dst, x, y)
}

func (m *Machine) Shl(dst, x asm.Reg, y asm.Operand) {
	m.operate(target.LSLI, target.LSL, dst, x, y)
}

func (m *Machine) Shr(dst, x asm.Reg, y asm.Operand) {
	m.operate(target.LSRI, target.LSR, dst, x, y)
}

func (m *Machine) Mul(dst, x, y asm.Reg) {
	m.Emit(target.MUL(dst, x, y))
}

func (m *Machine) Mix(dst, x, y asm.Reg) {
	m.Emit(target.MUL(target.X16, x, y), target.UMULH(target.X17, x, y), target.EOR(dst, target.X16, target.X17))
}

func (m *Machine) SignExtend(dst, x asm.Reg, bits int) {
	m.Emit(target.SBFX(dst, x, 0, uint8(bits)))
}

func (m *Machine) ZeroExtend(dst, x asm.Reg, bits int) {
	if bits == 8 {
		m.Emit(target.UXTB(dst, x))
		return
	}
	m.Emit(target.UXTW(dst, x))
}

func (m *Machine) Truth(dst, x asm.Reg) {
	m.Emit(target.CMPI(x, 0), target.CSET(dst, target.CondNE))
}

func (m *Machine) Jump(l asm.Label) {
	m.Emit(target.BLabel(l))
}

func (m *Machine) JumpIf(cond ssa.Cond, x asm.Reg, y asm.Operand, l asm.Label) {
	switch {
	case y == asm.Imm(0) && cond == ssa.CondEQ:
		m.cbz(x, l)
	case y == asm.Imm(0) && cond == ssa.CondNE:
		m.cbnz(x, l)
	default:
		m.cmp(x, y, integer[cond])
		m.bc(integer[cond], l)
	}
}

func (m *Machine) JumpBits(cond ssa.Cond, x asm.Reg, mask uint64, l asm.Label) {
	m.Emit(target.TSTI(x, mask))
	m.bc(integer[cond], l)
}

func (m *Machine) JumpNaN(x asm.Reg, l asm.Label) {
	m.Emit(target.FCMP(x, x))
	m.bc(target.CondVS, l)
}

func (m *Machine) Context(offset uintptr) object.Address {
	return object.At(Ctx, offset)
}

func (m *Machine) Frame(n int) object.Address {
	return object.At(target.X25, uintptr(8*n))
}

func (m *Machine) Next() asm.Reg {
	return target.X27
}

func (m *Machine) Sole(ref asm.VReg, none, shared asm.Label) {
	m.count(ref, none)
	m.bcmpi(target.CondNE, target.X17, 1, shared)
}

func (m *Machine) Boxed(v ssa.Value, made ...int) asm.VReg {
	return m.hold(m.box(v, made...))
}

func (m *Machine) ExpectBytes(size, ptr [2]asm.VReg, miss asm.Label) {
	m.strcmp(size, ptr, target.CondEQ)
	m.bc(target.CondNE, miss)
}

func (m *Machine) Shift(slots int) {
	m.Add(target.X25, target.X25, asm.Imm(8*slots))
}

// Unwind leaves by the pad the marker at the return address names.
func (m *Machine) Unwind() {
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

func (m *Machine) Reenter(c compile.Call) {
	m.Shift(c.Base)
	m.ldr(target.X16, target.X27, jit.RecordEntry)
	m.Emit(target.ADRLabel(target.LR, c.Return), target.BR(target.X16))
}

func (m *Machine) Mark(mark uint32) {
	m.Emit(target.MARKImm(uint16(mark)), target.MARKImm(uint16(mark>>16)))
}

// ReadMark joins the halves the two MARKs at code carry, the low one first.
func (m *Machine) ReadMark(dst, code asm.VReg) {
	m.ldr(target.X16, code, 0)
	m.Emit(
		target.LSRI(target.X17, target.X16, 37), target.LSLI(target.X17, target.X17, 16),
		target.LSRI(target.X16, target.X16, 5), target.ANDI(target.X16, target.X16, 0xFFFF),
		target.ORR(target.X16, target.X16, target.X17), target.UXTW(dst, target.X16),
	)
}

func (m *Machine) ExpectPad(pc asm.VReg, miss asm.Label) {
	m.ldr(target.W16, pc, 0)
	m.ldi(target.X17, target.MarkMask)
	m.Emit(target.AND(target.X16, target.X16, target.X17))
	m.bnei(target.MarkBits, miss)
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
		m.bc(m.cond^1, yes)
	case v == m.flag:
		m.bc(m.cond, yes)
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
			m.objects.DropAt(object.At(target.X25, uintptr(i*8)))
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
	m.bcmp(target.CondNE, target.X27, target.X16, skip)
	for i, borrowed := range m.fn.Borrows {
		if borrowed {
			m.objects.DropAt(object.At(target.X25, uintptr(i*8)))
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
		m.Emit(target.BCondLabel(target.CondEQ, label))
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
		m.Take(dst, i)
	}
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

// ret returns from the native function.
func (m *Machine) ret() {
	m.Emit(target.RET())
}

// leave drops the activation's record and frame and reloads its return
// address. Unlike Interpreter.leave it releases no callee reference: the
// caller does.
func (m *Machine) leave() {
	m.Emit(
		target.SUBI(target.X27, target.X27, uint16(jit.SizeofRecord)),
		asm.Instruction{Op: uint16(target.OpADDI), Dst: target.SP, Src1: target.SP, Src2: asm.Slots{}},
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

// use keeps r live up to here.
func (m *Machine) use(r asm.Reg) {
	m.Emit(target.USE(r))
}

// bc branches to l when cond holds of the flags.
func (m *Machine) bc(cond uint8, l asm.Label) {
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

// mov copies src into the integer register dst.
func (m *Machine) mov(dst, src asm.Reg) {
	m.Emit(target.MOV(dst, src))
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
		m.Tag(target.X16, k)
		m.Bind(resume)
		return target.X16
	case types.KindF32:
		m.fmov(target.W16, src)
	default:
		m.Emit(target.UXTW(target.X16, src))
	}
	m.Tag(target.X16, k)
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

// count points X16 at the reference count of ref and loads it into X17. A
// value that is no reference skips, and so does the null one, a zero index.
func (m *Machine) count(ref asm.VReg, skip asm.Label) {
	m.ExpectRef(ref, skip)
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
func (m *Machine) bcmpi(cond uint8, x asm.Reg, n uint16, l asm.Label) {
	m.Emit(target.CMPI(x, n), target.BCondLabel(cond, l))
}

// vreg is a fresh 64-bit register no SSA value names.
func (m *Machine) vreg() asm.VReg {
	return m.Temp(asm.RegTypeInt, asm.Width64)
}

// bnei branches to miss unless X16 holds word; X17 is scratch.
func (m *Machine) bnei(word uint64, miss asm.Label) {
	m.ldi(target.X17, word)
	m.bcmp(target.CondNE, target.X16, target.X17, miss)
}

// ldr loads dst from offset past base.
func (m *Machine) ldr(dst, base asm.Reg, offset uintptr) {
	m.Emit(target.LDR(dst, base, int16(offset)))
}

// bcmp branches to l when cond holds of x compared with y.
func (m *Machine) bcmp(cond uint8, x, y asm.Reg, l asm.Label) {
	m.Emit(target.CMP(x, y), target.BCondLabel(cond, l))
}

// stri stores the constant w at offset past base, through X16.
func (m *Machine) stri(base asm.Reg, offset uintptr, w uint64) {
	m.ldi(target.X16, w)
	m.str(target.X16, base, offset)
}

// str stores src at offset past base.
func (m *Machine) str(src, base asm.Reg, offset uintptr) {
	m.Emit(target.STR(src, base, int16(offset)))
}

// small is the operand y of an addition, through X16 when 12 bits do not hold
// it.
func (m *Machine) small(y asm.Operand) asm.Operand {
	if n, ok := y.(asm.Imm); ok && (n < 0 || n > imm12) {
		m.ldi(target.X16, uint64(n))
		return target.X16
	}
	return y
}

// ldi loads the constant w into dst.
func (m *Machine) ldi(dst asm.Reg, w uint64) {
	m.Emit(target.LDI(dst, w)...)
}

// operate emits dst = x op y: imm's row for an immediate, reg's for a register.
func (m *Machine) operate[N uint8 | uint16 | uint64](imm func(dst, x asm.Reg, n N) asm.Instruction, reg func(dst, x, y asm.Reg) asm.Instruction, dst, x asm.Reg, y asm.Operand) {
	if n, ok := y.(asm.Imm); ok {
		m.Emit(imm(dst, x, N(n)))
		return
	}
	m.Emit(reg(dst, x, y.(asm.Reg)))
}

// row is the access of r at p: imm's form for an offset, reg's for an index.
func row(p object.Address, imm func(r, base asm.Reg, offset int16) asm.Instruction, reg func(r, base, index asm.Reg) asm.Instruction, r asm.Reg) asm.Instruction {
	if p.Index == nil {
		return imm(r, p.Base, int16(p.Offset))
	}
	return reg(r, p.Base, p.Index)
}
