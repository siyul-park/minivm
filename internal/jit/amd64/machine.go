// Package amd64 lowers SSA to x86-64 rows.
package amd64

import (
	"slices"

	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/amd64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/jit/object"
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
	// under test, for the TermBrIf right after it.
	flag ssa.Value
	test test
	// objects lowers what no target changes.
	objects *object.Lowering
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

// Ctx holds the *jit.Context for as long as native code runs: the trampoline
// (internal/jit/enter_amd64.s) hands it over in RBX and reads it back on every
// exit, so native code never writes it.
const Ctx = target.RBX

// base is the frame base.
const base = target.R13

// carried is where the 32 bits a MARK carries start.
const carried = 3

// New returns an x86-64 machine.
func New() *Machine {
	return &Machine{}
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
	m.objects = object.New(m, l, m.guards)
	m.Bind(m.entry)
	for i := range args {
		m.Emit(target.DEF(register(i)))
	}
	m.Activate()
	m.zeroLocals()
	for i, dst := range args {
		m.Take(dst, i)
	}
	if l.Upvals {
		m.upvals = m.vreg()
		m.ldr(m.upvals, context(jit.OffsetUpvals))
	}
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
	m.call = m.Label()
	m.Bind(label)
	m.ldr(base, context(jit.OffsetFB))
	m.loadArguments()
	m.Bind(m.call)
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

// Activate records an activation and builds its frame, as a prologue does: the
// caller's spill base, stack pointer, and return address, which the call
// pushed.
func (m *Machine) Activate() {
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

// BorrowI64 reads into dst the i64 in word, as interp.(*Interpreter).borrowI64
// does: a word tagged Ref reads the heap-promoted I64 through its itab (any
// other object branches to miss) and data word, and keeps its count; every
// other word sign-extends its 49-bit payload.
func (m *Machine) BorrowI64(word, dst asm.Reg, miss asm.Label) {
	inline, done := m.Label(), m.Label()
	m.ExpectRef(word, inline)
	m.objects.LoadI64(word, dst, miss)
	m.Jump(done)

	m.Bind(inline)
	m.SignExtend(dst, word, types.VBits)
	m.Bind(done)
}

// Expect branches to miss unless the heap slot at addr holds a value of itab.
func (m *Machine) Expect(addr asm.Reg, itab uintptr, miss asm.Label) {
	m.bne(at(addr, 0), uint64(itab), miss)
}

// Retain counts one more reference to ref, as Heap.Retain does:
// never the null one.
func (m *Machine) Retain(ref asm.VReg) {
	skip := m.Label()
	m.Emit(target.ADD(m.count(ref, skip), asm.Imm(1)))
	m.Bind(skip)
}

// Drop counts one reference to ref less, as Heap.Release does:
// never the null one. The last reference leaves through the release stub.
func (m *Machine) Drop(ref asm.VReg) {
	last, resume := m.Release(ref)
	count := m.count(ref, resume)
	m.bcmp(target.CondLE, count, asm.Imm(1), last)
	m.Emit(target.SUB(count, asm.Imm(1)))
	m.Bind(resume)
}

// Heap is the address of ref's own heap slot: Context.Heap plus its index
// scaled by the 16 bytes of a slot's interface word pair.
func (m *Machine) Heap(ref asm.Reg) asm.VReg {
	addr := m.vreg()
	m.Emit(
		target.MOVSXD(addr, ref), target.SHL(addr, asm.Imm(4)),
		target.ADD(addr, context(jit.OffsetHeap)),
	)
	return addr
}

// Boxed returns the register holding v as a boxed word, a fresh one unless v is
// a reference. An i64 outside the inline range exits through Box, which takes
// made, and resumes with its heap ref there.
func (m *Machine) Boxed(v ssa.Value, made ...int) asm.VReg {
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
		m.Tag(word, k)
		m.Bind(resume)
		return word
	case types.KindF32:
		m.Emit(target.MOVF(word, src))
	default:
		m.Emit(target.MOVL(word, src))
	}
	m.Tag(word, k)
	return word
}

// Tag sets the tag of a boxed word of kind k in r.
func (m *Machine) Tag(r asm.Reg, k types.Kind) {
	m.Emit(target.OR(r, m.word(types.Mark(k))))
}

// ExpectRef branches to miss unless ref is tagged Ref.
func (m *Machine) ExpectRef(ref asm.Reg, miss asm.Label) {
	m.bne(m.tag(ref), types.Mark(types.KindRef)>>types.VBits, miss)
}

// Restore emits the stub through which Go resumes a suspended body: with the
// Go entry stub's loads, it restores the continuation the innermost jit.Prompt
// holds, and calls the body through the rewind entry in the first record, past
// Enter's loads. It returns to Go at once when it declines the image.
func (m *Machine) Restore() asm.Label {
	label, declined := m.Label(), m.Label()
	m.Bind(label)
	m.Emit(target.SUB(target.RSP, asm.Slots{}))
	m.ldr(base, context(jit.OffsetFB))
	m.objects.Rewind(declined)
	m.Emit(target.ADD(target.RSP, asm.Slots{}))
	m.Jump(m.call)
	m.Bind(declined)
	m.Emit(target.ADD(target.RSP, asm.Slots{}), target.RET())
	return label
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
			words[i] = m.Boxed(v)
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
	m.Finish()
}

// Epilogue ends a function: every return branches here to pop the record
// and the frame. Before it go the blocks a native suspension branched to.
func (m *Machine) Epilogue() {
	m.objects.Epilogue()
	m.Bind(m.end)
	m.leave()
	m.Emit(target.RET())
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

// Temp returns a fresh register no SSA value names, tracked by the allocator
// like any SSA temp.
func (m *Machine) Temp(typ asm.RegType, width asm.RegWidth) asm.VReg {
	m.temp--
	return asm.NewVReg(m.temp, typ, width)
}

func (m *Machine) Load(dst asm.Reg, p object.Address) {
	from, size := mem(p), p.Size
	inst := move(dst)(dst, from)
	switch p.Size {
	case 1:
		inst = target.MOVZXB(dst, from)
	case 2:
		inst = target.MOVZXW(dst, from)
	case 4:
		inst = target.MOVL(dst, from)
	default:
		size = int(dst.Width()) / 8
	}
	m.Emit(indexed(inst, p, size))
}

func (m *Machine) Store(p object.Address, src asm.Operand) {
	to, size := mem(p), p.Size
	n, constant := src.(asm.Imm)
	var inst asm.Instruction
	switch {
	case p.Size == 1:
		inst = target.MOVB(to, src)
	case p.Size == 4 && constant:
		inst = target.MOVL(to, asm.Imm(int32(n)))
	case p.Size == 4:
		inst = target.MOVL(to, src)
	case constant:
		inst, size = target.MOV(to, m.word(uint64(n))), 8
	default:
		r := src.(asm.Reg)
		inst, size = move(r)(to, r), int(r.Width())/8
	}
	m.Emit(indexed(inst, p, size))
}

func (m *Machine) Locate(dst asm.Reg, p object.Address) {
	m.Emit(target.LEA(dst, mem(p)))
}

func (m *Machine) Add(dst, x asm.Reg, y asm.Operand) {
	m.operate(target.ADD, dst, x, y)
}

func (m *Machine) Sub(dst, x asm.Reg, y asm.Operand) {
	m.operate(target.SUB, dst, x, y)
}

func (m *Machine) And(dst, x asm.Reg, y asm.Operand) {
	m.operate(target.AND, dst, x, y)
}

func (m *Machine) Or(dst, x asm.Reg, y asm.Operand) {
	m.operate(target.OR, dst, x, y)
}

func (m *Machine) Xor(dst, x asm.Reg, y asm.Operand) {
	m.operate(target.XOR, dst, x, y)
}

func (m *Machine) Shl(dst, x asm.Reg, y asm.Operand) {
	m.shift(target.SHL, dst, x, y)
}

func (m *Machine) Shr(dst, x asm.Reg, y asm.Operand) {
	m.shift(target.SHR, dst, x, y)
}

func (m *Machine) Mul(dst, x, y asm.Reg) {
	m.mov(dst, x)
	m.Emit(target.IMUL(dst, y))
}

// Mix reads the low half of the product in RAX, which MULH clobbers with it.
func (m *Machine) Mix(dst, x, y asm.Reg) {
	m.mov(target.RAX, x)
	m.Emit(target.DEF(target.RDX), target.MULH(y), target.XOR(target.RDX, target.RAX))
	m.mov(dst, target.RDX)
}

func (m *Machine) SignExtend(dst, x asm.Reg, bits int) {
	switch bits {
	case 8:
		m.Emit(target.MOVSXB(dst, x))
	case 32:
		m.Emit(target.MOVSXD(dst, x))
	default:
		m.mov(dst, x)
		left := asm.Imm(int(dst.Width()) - bits)
		m.Emit(target.SHL(dst, left), target.SAR(dst, left))
	}
}

func (m *Machine) ZeroExtend(dst, x asm.Reg, bits int) {
	if bits == 8 {
		m.Emit(target.MOVZXB(dst, x))
		return
	}
	m.Emit(target.MOVL(dst, x))
}

func (m *Machine) Truth(dst, x asm.Reg) {
	m.Emit(target.TEST(x, x))
	m.holds(dst, test{cond: target.CondNE})
}

func (m *Machine) Jump(l asm.Label) {
	m.Emit(target.JMP(l))
}

func (m *Machine) JumpIf(cond ssa.Cond, x asm.Reg, y asm.Operand, l asm.Label) {
	n, constant := y.(asm.Imm)
	switch {
	case constant && n == 0 && (cond == ssa.CondEQ || cond == ssa.CondNE):
		m.Emit(target.TEST(x, x))
	case constant:
		m.Emit(target.CMP(x, m.word(uint64(n))))
	default:
		m.Emit(target.CMP(x, y))
	}
	m.bc(integer[cond], l)
}

func (m *Machine) JumpBits(cond ssa.Cond, x asm.Reg, mask uint64, l asm.Label) {
	m.Emit(target.TEST(x, m.word(mask)))
	m.bc(integer[cond], l)
}

func (m *Machine) JumpNaN(x asm.Reg, l asm.Label) {
	m.Emit(target.UCOMIF(x, x))
	m.bc(target.CondP, l)
}

func (m *Machine) Context(offset uintptr) object.Address {
	return object.At(Ctx, offset)
}

func (m *Machine) Frame(n int) object.Address {
	return object.At(base, uintptr(8*n))
}

func (m *Machine) Next() asm.Reg {
	next := m.vreg()
	m.ldr(next, context(jit.OffsetNext))
	return next
}

func (m *Machine) Sole(ref asm.VReg, none, shared asm.Label) {
	m.bcmp(target.CondNE, m.count(ref, none), asm.Imm(1), shared)
}

func (m *Machine) ExpectBytes(size, ptr [2]asm.VReg, miss asm.Label) {
	m.strcmp(size, ptr, target.CondE)
	m.bc(target.CondNE, miss)
}

// Fits reports true: a displacement reaches every frame.
func (m *Machine) Fits(compile.Call) bool {
	return true
}

func (m *Machine) Shift(slots int) {
	m.Emit(target.ADD(base, asm.Imm(8*slots)))
}

func (m *Machine) Finish() {
	m.Emit(target.SUB(context(jit.OffsetBudget), asm.Imm(1)))
	m.Jump(m.end)
}

// Unwind leaves by the pad the MARK at the return address names. Past the frame
// no register may spill, so it names its own.
func (m *Machine) Unwind() {
	to, distance := target.RAX, target.RCX
	m.leave()
	m.ldr(to, at(target.RSP, 0))
	m.Emit(
		target.ADD(target.RSP, asm.Imm(8)),
		target.MOVSXD(distance, at(to, carried)), target.ADD(to, distance),
		target.JMP(to),
	)
}

// Reenter pushes the return address of c as its CALL did. Past the frame no
// register may spill, so it names its own.
func (m *Machine) Reenter(c compile.Call) {
	code, back := target.RAX, target.RCX
	m.Shift(c.Base)
	m.ldr(code, context(jit.OffsetNext))
	m.ldr(code, at(code, jit.RecordEntry))
	m.Emit(target.LEA(back, c.Return), target.SUB(target.RSP, asm.Imm(8)))
	m.str(back, at(target.RSP, 0))
	m.Emit(target.JMP(code))
}

func (m *Machine) Mark(mark uint32) {
	m.Emit(target.MARK(asm.Imm(mark)))
}

func (m *Machine) ReadMark(dst, code asm.VReg) {
	m.Emit(target.MOVL(dst, at(code, carried)))
}

func (m *Machine) ExpectPad(pc asm.VReg, miss asm.Label) {
	mark := m.vreg()
	m.Emit(target.MOVL(mark, at(pc, 0)), target.AND(mark, asm.Imm(1<<(8*carried)-1)))
	m.bcmp(target.CondNE, mark, asm.Imm(target.MarkBits), miss)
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
			m.objects.DropAt(m.Frame(i))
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
			m.objects.DropAt(m.Frame(i))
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
			m.SignExtend(dst, dst, types.VBits)
		default:
			m.Emit(target.MOVL(dst, slot(i)))
		}
	}
}

// slot is slot n of the activation.
func slot(n int) asm.Mem {
	return at(base, uintptr(8*n))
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
	m.Jump(done)
	m.Bind(full)
}

// holds sets dst to whether the flags hold t.
func (m *Machine) holds(dst asm.Reg, t test) {
	m.Emit(target.SETCC(dst, t.cond))
	if t.float {
		parity := m.Temp(asm.RegTypeInt, dst.Width())
		if t.cond == target.CondE {
			m.Emit(target.SETCC(parity, target.CondNP), target.AND(dst, parity))
		} else {
			m.Emit(target.SETCC(parity, target.CondP), target.OR(dst, parity))
		}
	}
	m.Emit(target.MOVZXB(dst, dst))
}

// count is the reference count of ref. A value that is no reference skips, and
// so does the null one, a zero index.
func (m *Machine) count(ref asm.VReg, skip asm.Label) asm.Mem {
	m.ExpectRef(ref, skip)
	count := m.vreg()
	m.Emit(target.MOVSXD(count, ref))
	m.bz(count, skip)
	m.Emit(target.SHL(count, asm.Imm(3)), target.ADD(count, context(jit.OffsetRC)))
	return at(count, 0)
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

// use keeps r live up to here.
func (m *Machine) use(r asm.Reg) {
	m.Emit(target.USE(r))
}

// ldr loads dst at p.
func (m *Machine) ldr(dst asm.Reg, p asm.Mem) {
	m.Emit(move(dst)(dst, p))
}

// str stores src at p.
func (m *Machine) str(src asm.Reg, p asm.Mem) {
	m.Emit(move(src)(p, src))
}

// operate emits dst = x op y by row, for a y other than dst.
func (m *Machine) operate(row func(dst, src asm.Operand) asm.Instruction, dst, x asm.Reg, y asm.Operand) {
	if n, ok := y.(asm.Imm); ok {
		y = m.word(uint64(n))
	}
	if dst != x {
		m.mov(dst, x)
	}
	m.Emit(row(dst, y))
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
	return m.Temp(asm.RegTypeInt, asm.Width64)
}

// shift emits dst = x shifted by y, whose count is an immediate or in RCX.
func (m *Machine) shift(row func(dst asm.Reg, count asm.Operand) asm.Instruction, dst, x asm.Reg, y asm.Operand) {
	if count, ok := y.(asm.Reg); ok {
		m.mov(narrow(target.RCX, count.Width()), count)
		y = target.RCX
	}
	if dst != x {
		m.mov(dst, x)
	}
	m.Emit(row(dst, y))
}

// mov copies src into dst, a register of the same bank.
func (m *Machine) mov(dst, src asm.Reg) {
	m.Emit(move(dst)(dst, src))
}

// move is the move of r's bank.
func move(r asm.Reg) func(dst, src asm.Operand) asm.Instruction {
	if r.Type() == asm.RegTypeFloat {
		return target.MOVF
	}
	return target.MOV
}

// leave drops the activation's record and frame.
func (m *Machine) leave() {
	m.Emit(
		target.SUB(context(jit.OffsetNext), asm.Imm(jit.SizeofRecord)),
		target.ADD(target.RSP, asm.Slots{}),
	)
}

// context is the Context's field at offset.
func context(offset uintptr) asm.Mem {
	return at(Ctx, offset)
}

// mem is the memory operand of p, without its index.
func mem(p object.Address) asm.Mem {
	return at(p.Base, p.Offset)
}

// at is the memory offset bytes past r.
func at(r asm.Reg, offset uintptr) asm.Mem {
	return asm.Mem{Base: r, Offset: int64(offset)}
}

// indexed is inst, an access of size bytes at mem(p), with the index of p.
func indexed(inst asm.Instruction, p object.Address, size int) asm.Instruction {
	if p.Index == nil {
		return inst
	}
	return target.Index(inst, p.Index, size)
}
