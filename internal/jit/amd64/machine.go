// Package amd64 lowers SSA to x86-64 rows.
package amd64

import (
	"slices"

	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/amd64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

// Machine emits x86-64 rows for compile.Lower. RBX holds the context and R13
// the frame base, the address of the activation's VM slot 0. The next record
// and the budget stay in the Context, where one row counts each.
type Machine struct {
	*asm.Assembler
	compile.Driver
	fn   compile.Layout
	temp int32
	// entry is the function's own first row, what Context.Natives would
	// hold for it: a self call branches here directly. end is its epilogue.
	entry, end asm.Label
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
	// under test, for the TermBrIf right after it.
	flag ssa.Value
	test test
}

// test is a condition of the flags. An equality of floats also reads the
// parity flag, which an unordered pair sets: CondE then needs it clear, and
// CondNE holds with it set too.
type test struct {
	cond  uint8
	float bool
}

// bound is a 64-bit index register proven within the view an OpArrayBound
// names.
type bound struct {
	view  ssa.Value
	index asm.VReg
}

// address is a memory operand, plus index scaled by scale when index is set.
type address struct {
	asm.Mem
	index asm.Reg
	scale int
}

// Ctx holds the *jit.Context for as long as native code runs: the trampoline
// (internal/jit/enter_amd64.s) hands it over in RBX and reads it back on every
// exit, so native code never writes it.
const Ctx = target.RBX

// base is the frame base.
const base = target.R13

// New returns an x86-64 machine.
func New() *Machine {
	return &Machine{}
}

// Restore is not reached: no function has a rewind entry, as enter gives none.
func (m *Machine) Restore() asm.Label {
	return m.Label()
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
	words := make([]asm.Reg, len(t.Args))
	for i, v := range t.Args {
		words[i] = m.Reg(v)
		if !registers || m.fn.Registers[i] == types.KindRef {
			words[i] = m.box(v)
		}
	}
	first := len(m.fn.Kinds)
	if t.Term == ssa.TermReturn {
		first = 0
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
			m.str(word, slot(first+i))
		}
	}
	// A return spends one unit.
	m.Emit(target.SUB(context(jit.OffsetBudget), asm.Imm(1)))
	m.b(m.end)
}

// Budget counts units off Context.Budget and branches to safepoint when it is
// spent.
func (m *Machine) Budget(safepoint asm.Label, units int64) {
	m.Emit(target.SUB(context(jit.OffsetBudget), m.word(uint64(units))), target.JCC(target.CondLE, safepoint))
}

func (m *Machine) Prologue(a *asm.Assembler, s compile.Driver, l compile.Layout, args []asm.VReg) {
	*m = Machine{
		Assembler: a, Driver: s, fn: l, temp: -1, end: a.Label(), entry: a.Label(),
		guards: map[ssa.Value]ssa.Shape{}, views: map[ssa.Value]array{}, bounds: map[ssa.Value]bound{},
	}
	m.Bind(m.entry)
	for i := range args {
		m.Emit(target.DEF(register(i)))
	}
	m.activate()
	m.zeroLocals()
	for i, dst := range args {
		m.take(dst, i)
	}
	if l.Upvals {
		m.upvals = m.vreg()
		m.ldr(m.upvals, context(jit.OffsetUpvals))
	}
}

// Epilogue ends a function: every return branches here to pop the record
// and the frame.
func (m *Machine) Epilogue() {
	m.Bind(m.end)
	m.Emit(
		target.SUB(context(jit.OffsetNext), asm.Imm(jit.SizeofRecord)),
		target.ADD(target.RSP, asm.Slots{}),
		target.RET(),
	)
}

// Enter emits the Go entry stub after the epilogue so native-to-native calls
// still enter at offset 0. The stub loads the frame base and the register
// arguments, calls the body through the Entry of its record, a rewind entry Go
// wrote there to resume a suspended continuation, or the body's own entry when
// Go wrote zero, then stages its register results raw in Context.Results,
// which Go boxes: no slot is written, so a body that returned by suspending
// leaves the image and params it wrote at the frame base as they are.
func (m *Machine) Enter() asm.Label {
	label, call := m.Label(), m.Label()
	m.Bind(label)
	m.ldr(base, context(jit.OffsetFB))
	m.loadArguments()
	code := m.vreg()
	m.ldr(code, context(jit.OffsetNext))
	m.ldr(code, at(code, jit.RecordEntry))
	m.bnz(code, call)
	m.Emit(target.LEA(code, m.entry))
	m.Bind(call)
	m.Emit(target.CALL(code))
	for i := range m.fn.Arguments {
		m.use(register(i))
	}
	for i := range m.fn.Registers {
		m.Emit(target.DEF(register(i)))
	}
	for i := range m.fn.Registers {
		m.str(register(i), context(jit.OffsetResults+uintptr(8*i)))
	}
	m.Emit(target.RET())
	return label
}

// Exit stores words to Context.Results, writes the exit id, then calls the
// preserving stub through EXIT, whose FlowNext keeps uses live across it. A
// resumed exit of a box loads the word's own register with the ref Go made.
func (m *Machine) Exit(id int, k jit.Kind, words, uses []asm.VReg) {
	if k == jit.ExitRelease {
		done := m.Label()
		m.postpone(words[0], done)
		defer m.Bind(done)
	}
	for i, w := range words {
		m.str(w, context(jit.OffsetResults+uintptr(8*i)))
	}
	m.Emit(target.MOV(context(jit.OffsetExit), asm.Imm(id)))
	stub := jit.OffsetStub
	if m.fn.Ints {
		stub = jit.OffsetInts
	}
	m.Emit(target.EXIT(context(stub)))
	for _, u := range uses {
		m.use(u)
	}
	if !k.Resumes() {
		m.Emit(target.UD2())
		return
	}
	if k == jit.ExitBox {
		m.ldr(words[0], context(jit.OffsetResults))
	}
}

// Spill saves a value in a fixed spill slot.
func (m *Machine) Spill(reg asm.VReg, slot int) {
	m.Emit(target.New().Spill(reg, slot))
}

// Results loads each exit result from Context.Results.
func (m *Machine) Results(regs []asm.VReg) {
	for i, r := range regs {
		m.ldr(r, context(jit.OffsetResults+uintptr(8*i)))
	}
}

// Arch returns the x86-64 assembler target.
func (m *Machine) Arch() asm.Arch {
	return target.New()
}

// Reserve returns the context and frame-base registers: the trampoline saves
// and restores every other one.
func (m *Machine) Reserve() []asm.PReg {
	return []asm.PReg{Ctx, base}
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

// brIf branches to yes on a nonzero v, or to no on a zero one when yes is next,
// and returns the label of the other edge.
func (m *Machine) brIf(v ssa.Value, yes, no, next asm.Label) asm.Label {
	t := m.test
	if v != m.flag {
		r := m.Reg(v)
		m.Emit(target.TEST(r, r))
		t = test{cond: target.CondNE}
	}
	if yes == next {
		yes, no, t.cond = no, yes, t.cond^1
	}
	switch {
	case !t.float:
	case t.cond == target.CondE:
		m.bc(target.CondP, no)
	default:
		m.bc(target.CondP, yes)
	}
	m.bc(t.cond, yes)
	return no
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
			m.releaseAt(slot(i))
		}
		m.Emit(target.MOV(slot(i), asm.Imm(0)))
	}
}

// releaseBorrows releases the borrowed parameters in the frame Go entered.
func (m *Machine) releaseBorrows() {
	if !slices.Contains(m.fn.Borrows, true) {
		return
	}
	skip, first := m.Label(), m.vreg()
	m.Emit(target.LEA(first, context(jit.OffsetRecords+jit.SizeofRecord)))
	m.bcmp(target.CondNE, first, context(jit.OffsetNext), skip)
	for i, borrowed := range m.fn.Borrows {
		if borrowed {
			m.releaseAt(slot(i))
		}
	}
	m.Bind(skip)
}

// switchOn branches to labels[i] when index is i.
func (m *Machine) switchOn(index asm.VReg, labels []asm.Label) {
	for i, label := range labels {
		m.bcmp(target.CondE, index, asm.Imm(i), label)
	}
}

// activate records an activation and builds its frame, as a prologue does: the
// caller's spill base, stack pointer, and return address, which the call
// pushed.
func (m *Machine) activate() {
	record, word := m.vreg(), m.vreg()
	m.ldr(record, context(jit.OffsetNext))
	m.str(base, at(record, jit.RecordFB))
	m.Emit(target.LEA(word, at(target.RSP, 8)))
	m.str(word, at(record, jit.RecordSP))
	m.ldr(word, at(target.RSP, 0))
	m.str(word, at(record, jit.RecordPC))
	m.Emit(
		target.ADD(context(jit.OffsetNext), asm.Imm(jit.SizeofRecord)),
		target.SUB(target.RSP, asm.Slots{}),
	)
}

// zeroLocals starts the non-parameter locals at their zeros, loading each
// distinct zero once.
func (m *Machine) zeroLocals() {
	zeros := m.fn.Zeros
	first := len(m.fn.Kinds) - len(zeros)
	for i, word := range zeros {
		if slices.Contains(zeros[:i], word) {
			continue
		}
		src := m.word(uint64(word))
		for j := i; j < len(zeros); j++ {
			if zeros[j] == word {
				m.Emit(target.MOV(slot(first+j), src))
			}
		}
	}
}

// loadArguments loads the register-convention arguments from their slots.
func (m *Machine) loadArguments() {
	for i, k := range m.fn.Arguments {
		dst := register(i)
		switch k.Repr() {
		case types.KindRef, types.KindF64:
			m.ldr(dst, slot(i))
		case types.KindI64:
			m.ldr(dst, slot(i))
			m.payload(dst)
		default:
			m.Emit(target.MOVL(dst, slot(i)))
		}
	}
}

// postpone hands ref, whose last reference is dropped, to Context.Released
// while it has room, for the interpreter to release at its next exit, and goes
// on at done.
func (m *Machine) postpone(ref asm.VReg, done asm.Label) {
	full, n := m.Label(), m.vreg()
	m.ldr(n, context(jit.OffsetFree))
	m.bz(n, full)
	m.Emit(target.SUB(n, asm.Imm(1)))
	m.str(n, context(jit.OffsetFree))
	m.Emit(target.Index(target.MOV(context(jit.OffsetReleased), ref), n, 8))
	m.b(done)
	m.Bind(full)
}

// replace stores ref word at p, then releases the word it overwrote.
func (m *Machine) replace(p address, word asm.Reg) {
	old := m.vreg()
	m.ldx(old, p)
	m.stx(word, p)
	m.release(old)
}

// ldx loads the register dst at p.
func (m *Machine) ldx(dst asm.Reg, p address) {
	m.Emit(p.row(move(dst)(dst, p.Mem)))
}

// stx stores the register src at p.
func (m *Machine) stx(src asm.Reg, p address) {
	m.Emit(p.row(move(src)(p.Mem, src)))
}

// row is inst, a move of p's memory operand, with p's index.
func (p address) row(inst asm.Instruction) asm.Instruction {
	if p.index == nil {
		return inst
	}
	return target.Index(inst, p.index, p.scale)
}

// borrowI64 reads into dst the i64 in word, as interp.(*Interpreter).borrowI64
// does: a word tagged Ref reads the heap-promoted I64 through its itab (any
// other object branches to miss) and data word, and keeps its count; every
// other word sign-extends its 49-bit payload.
func (m *Machine) borrowI64(word, dst asm.Reg, miss asm.Label) {
	inline, done := m.Label(), m.Label()
	m.bnref(word, inline)
	m.loadI64(word, dst, miss)
	m.b(done)

	m.Bind(inline)
	m.mov(dst, word)
	m.payload(dst)
	m.Bind(done)
}

// payload sign-extends the inline i64 payload of the boxed word in r.
func (m *Machine) payload(r asm.Reg) {
	m.Emit(target.SHL(r, asm.Imm(64-types.VBits)), target.SAR(r, asm.Imm(64-types.VBits)))
}

// loadI64 loads into dst the integer of the I64 cell the ref word ref names,
// branching to miss when it names any other object.
func (m *Machine) loadI64(ref, dst asm.Reg, miss asm.Label) {
	heap := m.heap(ref)
	m.bnitab(heap, jit.Itab(types.I64(0)), miss)
	m.ldr(dst, at(m.data(heap), 0))
}

// bnitab branches to miss unless the heap slot at addr holds a value of itab.
func (m *Machine) bnitab(addr asm.Reg, itab uintptr, miss asm.Label) {
	m.bne(at(addr, 0), uint64(itab), miss)
}

// elems moves header, the heap data word of an array of elem, to its slice
// header: the Elems embedded in *types.Array for KindRef, else itself.
func (m *Machine) elems(header asm.Reg, elem types.Kind) {
	if elem == types.KindRef {
		m.Emit(target.ADD(header, asm.Imm(jit.OffsetArrayElems)))
	}
}

// nonzero sets dst to whether x is not zero.
func (m *Machine) nonzero(dst, x asm.Reg) {
	m.Emit(target.TEST(x, x))
	m.holds(dst, test{cond: target.CondNE})
}

// holds sets dst to whether the flags hold t.
func (m *Machine) holds(dst asm.Reg, t test) {
	m.Emit(target.SETCC(dst, t.cond))
	if t.float {
		parity := m.ivreg(dst.Width())
		if t.cond == target.CondE {
			m.Emit(target.SETCC(parity, target.CondNP), target.AND(dst, parity))
		} else {
			m.Emit(target.SETCC(parity, target.CondP), target.OR(dst, parity))
		}
	}
	m.Emit(target.MOVZXB(dst, dst))
}

// retain counts one more reference to ref, as Heap.Retain:
// never the null one.
func (m *Machine) retain(ref asm.VReg) {
	skip := m.Label()
	m.Emit(target.ADD(m.count(ref, skip), asm.Imm(1)))
	m.Bind(skip)
}

// releaseAt releases the reference at p.
func (m *Machine) releaseAt(p asm.Mem) {
	word := m.vreg()
	m.ldr(word, p)
	m.release(word)
}

// release counts one reference to ref less, as Heap.Release:
// never the null one. The last reference leaves through the release stub.
func (m *Machine) release(ref asm.VReg) {
	last, resume := m.Release(ref)
	count := m.count(ref, resume)
	m.bcmp(target.CondLE, count, asm.Imm(1), last)
	m.Emit(target.SUB(count, asm.Imm(1)))
	m.Bind(resume)
}

// count is the reference count of ref. A value that is no reference skips, and
// so does the null one, a zero index.
func (m *Machine) count(ref asm.VReg, skip asm.Label) asm.Mem {
	m.bnref(ref, skip)
	count := m.vreg()
	m.Emit(target.MOVSXD(count, ref))
	m.bz(count, skip)
	m.Emit(target.SHL(count, asm.Imm(3)), target.ADD(count, context(jit.OffsetRC)))
	return at(count, 0)
}

// container is the heap slot's data word for a guarded ref: *types.Array or
// *types.Struct, the heap's own pointer-shaped representation.
func (m *Machine) container(ref asm.Reg) asm.VReg {
	return m.data(m.heap(ref))
}

// data loads the data word of the heap slot at addr.
func (m *Machine) data(addr asm.Reg) asm.VReg {
	data := m.vreg()
	m.ldr(data, at(addr, jit.OffsetData))
	return data
}

// heap is the address of ref's own heap slot: Context.Heap plus its index
// scaled by the 16 bytes of a slot's interface word pair.
func (m *Machine) heap(ref asm.Reg) asm.VReg {
	addr := m.vreg()
	m.Emit(
		target.MOVSXD(addr, ref), target.SHL(addr, asm.Imm(4)),
		target.ADD(addr, context(jit.OffsetHeap)),
	)
	return addr
}

// box returns the register holding v as a boxed word, a fresh one unless v is
// a reference. An i64 outside the inline range exits through Box, which takes
// made, and resumes with its heap ref there.
func (m *Machine) box(v ssa.Value, made ...int) asm.VReg {
	src, k := m.Reg(v), m.Type(v).Kind()
	if k == types.KindRef {
		return src
	}
	word := m.vreg()
	switch k {
	case types.KindF64:
		m.Emit(target.MOVF(word, src))
		m.canonical(word)
		return word
	case types.KindI64:
		// The inline range is one whose word plus half of it is below it.
		top := m.vreg()
		m.mov(word, src)
		exit, resume := m.Box(word, made...)
		m.Emit(
			target.MOVI(top, 1<<(types.VBits-1)), target.ADD(top, src),
			target.SHR(top, asm.Imm(types.VBits)), target.JCC(target.CondNE, exit),
			target.SHL(word, asm.Imm(64-types.VBits)), target.SHR(word, asm.Imm(64-types.VBits)),
		)
		m.orTag(word, k)
		m.Bind(resume)
		return word
	case types.KindF32:
		m.Emit(target.MOVF(word, src))
	default:
		m.Emit(target.MOVL(word, src))
	}
	m.orTag(word, k)
	return word
}

// canonical replaces the f64 bits in reg with types.BoxedNaN when they are a
// positive NaN, as BoxF64 does after every stack-code f64 op: those alone are
// at least BoxedNaN, signed.
func (m *Machine) canonical(reg asm.Reg) {
	nan := m.vreg()
	m.Emit(
		target.MOVI(nan, int64(types.BoxedNaN)),
		target.CMP(reg, nan), target.CMOVCC(reg, nan, target.CondG),
	)
}

// orTag sets the tag of a boxed word of kind k in r.
func (m *Machine) orTag(r asm.Reg, k types.Kind) {
	m.Emit(target.OR(r, m.word(types.Mark(k))))
}

// bnref branches to miss unless ref is tagged Ref.
func (m *Machine) bnref(ref asm.Reg, miss asm.Label) {
	m.bne(m.tag(ref), types.Mark(types.KindRef)>>types.VBits, miss)
}

// tag is the bits of the boxed word above its payload.
func (m *Machine) tag(word asm.Reg) asm.VReg {
	tag := m.vreg()
	m.mov(tag, word)
	m.Emit(target.SHR(tag, asm.Imm(types.VBits)))
	return tag
}

// bne branches to miss unless x, a register or a word in memory, holds word.
func (m *Machine) bne(x asm.Operand, word uint64, miss asm.Label) {
	m.bcmp(target.CondNE, x, m.word(word), miss)
}

// bcmp branches to l when cond holds of x compared with y.
func (m *Machine) bcmp(cond uint8, x, y asm.Operand, l asm.Label) {
	m.Emit(target.CMP(x, y))
	m.bc(cond, l)
}

// bz branches to l when r is zero.
func (m *Machine) bz(r asm.Reg, l asm.Label) {
	m.Emit(target.TEST(r, r))
	m.bc(target.CondE, l)
}

// bnz branches to l when r is not zero.
func (m *Machine) bnz(r asm.Reg, l asm.Label) {
	m.Emit(target.TEST(r, r))
	m.bc(target.CondNE, l)
}

// bc branches to l when cond holds of the flags.
func (m *Machine) bc(cond uint8, l asm.Label) {
	m.Emit(target.JCC(cond, l))
}

// b branches to l.
func (m *Machine) b(l asm.Label) {
	m.Emit(target.JMP(l))
}

// use keeps r live up to here.
func (m *Machine) use(r asm.Reg) {
	m.Emit(target.USE(r))
}

// mov copies src into dst, a register of the same bank.
func (m *Machine) mov(dst, src asm.Reg) {
	m.Emit(move(dst)(dst, src))
}

// ldr loads dst at p.
func (m *Machine) ldr(dst asm.Reg, p asm.Mem) {
	m.Emit(move(dst)(dst, p))
}

// str stores src at p.
func (m *Machine) str(src asm.Reg, p asm.Mem) {
	m.Emit(move(src)(p, src))
}

// word is the constant w as an operand of a 64-bit instruction: an immediate
// when its sign extends it from 32 bits, else a register that holds it.
func (m *Machine) word(w uint64) asm.Operand {
	if n := int64(w); n == int64(int32(n)) {
		return asm.Imm(n)
	}
	r := m.vreg()
	m.Emit(target.MOVI(r, int64(w)))
	return r
}

// vreg is a fresh 64-bit register no SSA value names.
func (m *Machine) vreg() asm.VReg {
	return m.ivreg(asm.Width64)
}

// ivreg returns a fresh integer register at width, tracked by the allocator
// like any SSA temp.
func (m *Machine) ivreg(width asm.RegWidth) asm.VReg {
	m.temp--
	return asm.NewVReg(m.temp, asm.RegTypeInt, width)
}

// fvreg returns a fresh float register at width.
func (m *Machine) fvreg(width asm.RegWidth) asm.VReg {
	m.temp--
	return asm.NewVReg(m.temp, asm.RegTypeFloat, width)
}

// context is the Context's field at offset.
func context(offset uintptr) asm.Mem {
	return at(Ctx, offset)
}

// slot is slot n of the activation.
func slot(n int) asm.Mem {
	return at(base, uintptr(8*n))
}

// at is the memory offset bytes past r.
func at(r asm.Reg, offset uintptr) asm.Mem {
	return asm.Mem{Base: r, Offset: int64(offset)}
}

// move is the move of r's bank.
func move(r asm.Reg) func(dst, src asm.Operand) asm.Instruction {
	if r.Type() == asm.RegTypeFloat {
		return target.MOVF
	}
	return target.MOV
}
