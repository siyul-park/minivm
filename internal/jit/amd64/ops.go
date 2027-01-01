package amd64

import (
	"math"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/amd64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

// unit lowers one operation: the steps of it in order. One that cannot lower
// the operation as it stands calls Driver.Serve before it emits a row.
type unit func(*Machine, ssa.Operation)

// array is where the elements of an array are: ln of kind elem at ptr.
type array struct {
	ptr, ln asm.VReg
	elem    types.Kind
}

// repr is a representation a reference type admits: the itab of its Go type,
// and the offset in the object of the declared type it carries, zero with
// exact set when the itab alone fixes it.
type repr struct {
	itab, typ uintptr
	exact     bool
}

// bin is a type's bin of default objects (Context.Bins): at entry, n boxed refs
// at refs, each with count 1 and native code's alone to take, so neither a
// count nor a Go pointer is written. The interpreter makes the object of an
// empty bin, and fills it.
type bin struct {
	entry         asm.Mem
	n, refs       asm.VReg
	empty, resume asm.Label
}

// rounding is a float rounded to the nearest integer, ties to even, in dst: x
// split into its sign bit and its magnitude, with mask the sign bit alone. A
// number with no fraction, and NaN, are at done with dst set.
type rounding struct {
	x, dst, sign, mag, mask asm.VReg
	done                    asm.Label
}

// ordering is how a float condition reads the flags of UCOMIF, which orders
// its operands as unsigned numbers and an unordered pair below: the less
// conditions compare the operands swapped, so that such a pair fails them.
type ordering struct {
	test
	swap bool
}

// integer and float map a condition to the flags test that decides it. A float
// condition absent from float has no lowering: the unordered ones exist so
// every condition has an inverse, and no opcode compares by them.
var (
	integer = map[ssa.Cond]uint8{
		ssa.CondEQ: target.CondE, ssa.CondNE: target.CondNE,
		ssa.CondSLT: target.CondL, ssa.CondSLE: target.CondLE, ssa.CondSGT: target.CondG, ssa.CondSGE: target.CondGE,
		ssa.CondULT: target.CondB, ssa.CondULE: target.CondBE, ssa.CondUGT: target.CondA, ssa.CondUGE: target.CondAE,
	}
	float = map[ssa.Cond]ordering{
		ssa.CondOEQ: {test: test{cond: target.CondE, float: true}}, ssa.CondUNE: {test: test{cond: target.CondNE, float: true}},
		ssa.CondOGT: {test: test{cond: target.CondA}}, ssa.CondOGE: {test: test{cond: target.CondAE}},
		ssa.CondOLT: {test: test{cond: target.CondA}, swap: true}, ssa.CondOLE: {test: test{cond: target.CondAE}, swap: true},
	}
)

// units are the units by operation, execs those of the guest opcodes an OpExec
// performs, and calls those of an OpCall by the form of its callee. The
// interpreter performs an operation without one.
var (
	units = [...]unit{
		ssa.OpConst:       (*Machine).constant,
		ssa.OpLoad:        (*Machine).load,
		ssa.OpStore:       (*Machine).store,
		ssa.OpGuardKind:   (*Machine).guardKind,
		ssa.OpGuardShape:  (*Machine).guardShape,
		ssa.OpGuardBounds: (*Machine).guardBounds,
		ssa.OpGuardValue:  (*Machine).guardValue,
		ssa.OpRefRetain:   (*Machine).refRetain,
		ssa.OpRefRelease:  (*Machine).refRelease,
		ssa.OpArrayView:   (*Machine).arrayView,
		ssa.OpArrayBound:  (*Machine).arrayBound,
		ssa.OpBox:         (*Machine).refBox,
		ssa.OpSelect:      (*Machine).choose,

		ssa.OpIntAdd:     binary(target.ADD),
		ssa.OpIntSub:     binary(target.SUB),
		ssa.OpIntMul:     (*Machine).intMul,
		ssa.OpIntSDiv:    signedDivision(target.IDIV, target.RAX),
		ssa.OpIntUDiv:    unsignedDivision(target.DIV, target.RAX),
		ssa.OpIntSRem:    signedDivision(target.IREM, target.RDX),
		ssa.OpIntURem:    unsignedDivision(target.REM, target.RDX),
		ssa.OpIntAnd:     binary(target.AND),
		ssa.OpIntOr:      binary(target.OR),
		ssa.OpIntXor:     binary(target.XOR),
		ssa.OpIntShl:     shift(target.SHL),
		ssa.OpIntAShr:    shift(target.SAR),
		ssa.OpIntLShr:    shift(target.SHR),
		ssa.OpIntRotl:    shift(target.ROL),
		ssa.OpIntRotr:    shift(target.ROR),
		ssa.OpIntClz:     (*Machine).intClz,
		ssa.OpIntCtz:     (*Machine).intCtz,
		ssa.OpIntPopcnt:  (*Machine).intPopcnt,
		ssa.OpIntSExt8:   unary(target.MOVSXB),
		ssa.OpIntSExt16:  unary(target.MOVSXW),
		ssa.OpIntSExt32:  unary(target.MOVSXD),
		ssa.OpIntCmp:     (*Machine).intCmp,
		ssa.OpIntSExt:    unary(target.MOVSXD),
		ssa.OpIntZExt:    (*Machine).intZExt,
		ssa.OpIntWrap:    (*Machine).intWrap,
		ssa.OpIntSIToFP:  unary(target.CVTSI2F),
		ssa.OpIntUIToFP:  (*Machine).intUIToFP,
		ssa.OpIntBitcast: (*Machine).intBitcast,
		ssa.OpIntSAddOvf: overflow(target.ADD, target.CondO),
		ssa.OpIntSSubOvf: overflow(target.SUB, target.CondO),
		ssa.OpIntSMulOvf: (*Machine).intSMulOvf,
		ssa.OpIntUAddOvf: overflow(target.ADD, target.CondB),
		ssa.OpIntUSubOvf: overflow(target.SUB, target.CondB),
		ssa.OpIntUMulOvf: (*Machine).intUMulOvf,

		ssa.OpFloatAdd:       float2(target.ADDF),
		ssa.OpFloatSub:       float2(target.SUBF),
		ssa.OpFloatMul:       float2(target.MULF),
		ssa.OpFloatDiv:       (*Machine).floatDiv,
		ssa.OpFloatMin:       (*Machine).floatMin,
		ssa.OpFloatMax:       (*Machine).floatMax,
		ssa.OpFloatCopysign:  (*Machine).floatCopysign,
		ssa.OpFloatNeg:       (*Machine).floatNeg,
		ssa.OpFloatAbs:       (*Machine).floatAbs,
		ssa.OpFloatSqrt:      unary(target.SQRTF),
		ssa.OpFloatCeil:      (*Machine).floatCeil,
		ssa.OpFloatFloor:     (*Machine).floatFloor,
		ssa.OpFloatTrunc:     (*Machine).floatTrunc,
		ssa.OpFloatNearest:   (*Machine).floatNearest,
		ssa.OpFloatCmp:       (*Machine).floatCmp,
		ssa.OpFloatFPExt:     unary(target.CVTF2F),
		ssa.OpFloatFPTrunc:   (*Machine).floatFPTrunc,
		ssa.OpFloatFPToSISat: (*Machine).floatFPToSISat,
		ssa.OpFloatFPToUISat: (*Machine).floatFPToUISat,
		ssa.OpFloatBitcast:   (*Machine).floatBitcast,

		ssa.OpRefCmp:           (*Machine).refCmp,
		ssa.OpRefIsNull:        (*Machine).refIsNull,
		ssa.OpRefTest:          (*Machine).refTest,
		ssa.OpRefCast:          (*Machine).refCast,
		ssa.OpStringCmp:        (*Machine).stringCmp,
		ssa.OpStringLen:        (*Machine).stringLen,
		ssa.OpArrayNewDefault:  (*Machine).arrayNewDefault,
		ssa.OpArrayGet:         (*Machine).arrayGet,
		ssa.OpArraySet:         (*Machine).arraySet,
		ssa.OpArrayLen:         (*Machine).arrayLen,
		ssa.OpStructNewDefault: (*Machine).structNewDefault,
		ssa.OpStructGet:        (*Machine).structGet,
		ssa.OpStructSet:        (*Machine).structSet,
	}
	execs = map[instr.Opcode]unit{
		instr.STRUCT_NEW:   (*Machine).structNew,
		instr.ARRAY_APPEND: (*Machine).arrayAppend,
	}
	calls = map[ssa.Form]unit{
		ssa.FormNone:      (*Machine).callKnown,
		ssa.FormClosure:   (*Machine).callKnown,
		ssa.FormSignature: (*Machine).callAny,
	}
)

// Move copies src into dst of the same bank.
func (m *Machine) Move(dst, src asm.VReg) {
	m.mov(dst, src)
}

// Const loads word into dst, by dst's register bank.
func (m *Machine) Const(dst asm.VReg, word uint64) {
	to := dst
	if dst.Type() == asm.RegTypeFloat {
		to = m.ivreg(dst.Width())
	}
	if dst.Width() == asm.Width32 {
		word = uint64(uint32(word))
	}
	m.Emit(target.MOVI(to, int64(word)))
	if to != dst {
		m.Emit(target.MOVF(dst, to))
	}
}

// unary is the unit of an operation one instruction performs.
func unary[T asm.Operand](row func(dst asm.Reg, x T) asm.Instruction) unit {
	return func(m *Machine, op ssa.Operation) {
		m.Emit(row(m.Reg(op.Results[0]), asm.Operand(m.Reg(op.Args[0])).(T)))
	}
}

// overflow is the unit of an addition or subtraction by row whose exact result
// does not fit the lane when cond holds: the wrapped result, and an i1.
func overflow(row func(dst, src asm.Operand) asm.Instruction, cond uint8) unit {
	return func(m *Machine, op ssa.Operation) {
		binary(row)(m, op)
		m.holds(m.Reg(op.Results[1]), test{cond: cond})
	}
}

// binary is the unit of an operation one two-operand instruction performs on a
// copy of its first argument.
func binary(row func(dst, src asm.Operand) asm.Instruction) unit {
	return func(m *Machine, op ssa.Operation) {
		x, y, dst := m.Reg(op.Args[0]), m.operand(op.Args[1]), m.Reg(op.Results[0])
		m.mov(dst, x)
		m.Emit(row(dst, y))
	}
}

// shift is the unit of a shift or rotation by row, whose count an instruction
// takes as an immediate or in RCX, modulo the width.
func shift(row func(dst asm.Reg, count asm.Operand) asm.Instruction) unit {
	return func(m *Machine, op ssa.Operation) {
		x, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
		if n, ok := m.Word(op.Args[1]); ok {
			m.mov(dst, x)
			m.Emit(row(dst, asm.Imm(n&uint64(dst.Width()-1))))
			return
		}
		m.mov(narrow(target.RCX, dst.Width()), m.Reg(op.Args[1]))
		m.mov(dst, x)
		m.Emit(row(dst, target.RCX))
	}
}

// signedDivision is the unit of a division of RDX:RAX by row, whose result is
// in result: RAX for the quotient, RDX for the remainder. The instruction
// faults on a zero divisor, which traps first, and on the least integer over
// -1, whose wrapped quotient is the negated dividend and whose remainder is
// zero, as for every dividend.
func signedDivision(row func(src asm.Reg) asm.Instruction, result asm.PReg) unit {
	return func(m *Machine, op ssa.Operation) {
		x, y, dst := m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Reg(op.Results[0])
		width := dst.Width()
		low, high := narrow(target.RAX, width), narrow(target.RDX, width)
		divide := func() {
			m.mov(low, x)
			m.Emit(target.CQO(high, low), row(y))
			m.mov(dst, narrow(result, width))
		}
		if m.divisor(op.Args[1], func(n int64) bool { return n != 0 && n != -1 }) {
			divide()
			return
		}

		negate, done := m.Label(), m.Label()
		m.bz(y, m.Deopt(jit.ClassTrap))
		m.bcmp(target.CondE, y, asm.Imm(-1), negate)
		divide()
		m.b(done)
		m.Bind(negate)
		if result == target.RAX {
			m.mov(dst, x)
			m.Emit(target.NEG(dst))
		} else {
			m.Emit(target.MOVI(dst, 0))
		}
		m.Bind(done)
	}
}

// unsignedDivision is signedDivision of unsigned numbers, which fault on a
// zero divisor alone.
func unsignedDivision(row func(src asm.Reg) asm.Instruction, result asm.PReg) unit {
	return func(m *Machine, op ssa.Operation) {
		x, y, dst := m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Reg(op.Results[0])
		if !m.divisor(op.Args[1], func(n int64) bool { return n != 0 }) {
			m.bz(y, m.Deopt(jit.ClassTrap))
		}
		width := dst.Width()
		m.mov(narrow(target.RAX, width), x)
		m.Emit(target.MOVI(narrow(target.RDX, width), 0), row(y))
		m.mov(dst, narrow(result, width))
	}
}

func (m *Machine) constant(op ssa.Operation) {
	m.Const(m.Reg(op.Results[0]), op.Const)
}

// structNew takes a struct.new's object from its type's bin and writes its
// fields, converting each operand as SetField does. A ref field holds its own
// reference. An empty bin bridges before any field is written, so the
// stack handler sees the operands untouched.
func (m *Machine) structNew(op ssa.Operation) {
	record, ok := m.Declared(op.Shape.Index).(*types.StructType)
	if op.Shape.Form != ssa.FormStruct || !ok || len(record.Fields) != len(op.Args) {
		m.Serve()
		return
	}
	for i, field := range record.Fields {
		if !converts(m.Type(op.Args[i]).Kind(), field.Kind) {
			m.Serve()
			return
		}
	}

	b := m.bin(op)
	m.stock(b)
	m.pick(op, b)
	fields := m.fields(m.container(m.Reg(op.Results[0])))
	for i, f := range record.Fields {
		if f.Kind == types.KindRef {
			m.retain(m.Reg(op.Args[i]))
		}
		m.str(m.field(op.Args[i], f.Kind), at(fields, uintptr(8*i)))
	}
	m.Bind(b.resume)
}

// arrayAppend stores the values of an array.append into the spare capacity of
// its guarded array, converting each as stack-code ARRAY_APPEND does, and grows
// the slice header in place; a ref element holds its own reference, and the
// result holds one more to the array. An array without room bridges before
// anything is written, so stack code grows it.
func (m *Machine) arrayAppend(op ssa.Operation) {
	shape, ok := m.guards[op.Args[0]]
	if !ok || shape != op.Shape {
		m.Serve()
		return
	}
	values := op.Args[1 : len(op.Args)-1]
	for _, v := range values {
		kind := m.Type(v).Kind()
		if shape.Elem == types.KindRef && kind == types.KindI64 || shape.Elem != types.KindRef && !converts(kind, shape.Elem) {
			m.Serve()
			return
		}
	}

	full, resume := m.Bridge()
	ref := m.Reg(op.Args[0])
	header := m.container(ref)
	m.elems(header, shape.Elem)
	ln, grown, next := m.vreg(), m.vreg(), m.vreg()
	m.ldr(ln, at(header, jit.OffsetSliceLen))
	m.mov(grown, ln)
	m.Emit(target.ADD(grown, asm.Imm(len(values))))
	m.bcmp(target.CondA, grown, at(header, jit.OffsetSliceCap), full)
	m.ldr(next, at(header, 0))
	stride := jit.Stride(shape.Elem)
	m.Emit(target.Index(target.LEA(next, at(next, 0)), ln, stride))
	for i, v := range values {
		m.append(address{Mem: at(next, uintptr(i*stride))}, shape.Elem, v)
	}
	m.str(grown, at(header, jit.OffsetSliceLen))
	m.retain(ref)
	m.Move(m.Reg(op.Results[0]), ref)
	m.Bind(resume)
}

// load unboxes a slot: a narrow or f32 payload is the slot's low 32 bits,
// f64 and ref are the whole word. An i64 slot holds the word unchecked; its
// kind guard unboxes it.
func (m *Machine) load(op ssa.Operation) {
	p, ok := m.place(op.Slot)
	if !ok {
		m.Serve()
		return
	}
	m.ldr(m.Reg(op.Results[0]), p)
}

// store overwrites a slot, releasing its old reference when its declared
// representation is boxed.
func (m *Machine) store(op ssa.Operation) {
	p, ok := m.place(op.Slot)
	if !ok {
		m.Serve()
		return
	}
	word := m.box(op.Args[0])
	if k := m.Slot(op.Slot); k == ssa.TypeRef || k == ssa.TypeI64 {
		m.releaseAt(p)
	}
	m.str(word, p)
}

// guardKind lowers guard.kind: a raw i64 slot word unboxes as stack-code borrowI64
// does, deopting a ref to any other object; a boxed ref word must hold the
// result's scalar kind inline, and deopts otherwise. A heap cell has an
// identity a value read once would lose.
func (m *Machine) guardKind(op ssa.Operation) {
	src, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	if m.Type(op.Args[0]) != ssa.TypeRef {
		m.borrowI64(src, dst, m.Deopt(jit.ClassDeopt))
		return
	}
	k := m.Type(op.Results[0]).Kind()
	if _, ok := jit.Cells[k]; !ok {
		m.Serve()
		return
	}
	hit := m.Label()
	m.inline(src, k, hit)
	m.b(m.Deopt(jit.ClassDeopt))
	m.Bind(hit)
	m.unboxInline(dst, src, k)
}

// guardShape lowers guard.shape. It admits only the representation and optional
// concrete type encoded by Shape; null, host, or mismatched containers deopt.
// A closure guard first deopts a word that is no reference at all, since a
// dynamic callee may hold any value.
func (m *Machine) guardShape(op ssa.Operation) {
	expected := compile.Itab(op.Shape)
	if expected == 0 {
		m.Serve()
		return
	}
	ref := m.Reg(op.Args[0])
	if op.Shape.Form == ssa.FormClosure {
		m.bnref(ref, m.Deopt(jit.ClassDeopt))
	}
	addr := m.heap(ref)
	m.bnitab(addr, expected, m.Deopt(jit.ClassDeopt))
	switch {
	case op.Shape.Form == ssa.FormStruct && op.Shape.Type != 0:
		m.bne(at(m.data(addr), jit.OffsetStructTyp), uint64(op.Shape.Type), m.Deopt(jit.ClassDeopt))
	case op.Shape.Form == ssa.FormMap:
		m.guardMap(addr, op.Shape)
	case op.Shape.Form == ssa.FormClosure:
		m.guardClosure(addr, op.Shape)
	}
	m.Move(m.Reg(op.Results[0]), ref)
	m.guards[op.Results[0]] = op.Shape
}

// guardBounds lowers guard.bounds: it deopts unless the limit is at most the
// length, signed.
func (m *Machine) guardBounds(op ssa.Operation) {
	m.bcmp(target.CondG, m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Deopt(jit.ClassDeopt))
}

// guardValue lowers guard.value: Args[0] must equal the admitted word Args[1],
// or the guard deopts. Result is Args[0]'s own word.
func (m *Machine) guardValue(op ssa.Operation) {
	got := m.Reg(op.Args[0])
	m.bcmp(target.CondNE, got, m.operand(op.Args[1]), m.Deopt(jit.ClassDeopt))
	m.Move(m.Reg(op.Results[0]), got)
}

func (m *Machine) refRetain(op ssa.Operation) {
	m.retain(m.Reg(op.Args[0]))
}

func (m *Machine) refRelease(op ssa.Operation) {
	m.release(m.Reg(op.Args[0]))
}

// arrayView loads a guarded array's element pointer and length for the array
// ops naming op's result, which is the same reference.
func (m *Machine) arrayView(op ssa.Operation) {
	if a, ok := m.elements(op); ok {
		m.Move(m.Reg(op.Results[0]), m.Reg(op.Args[0]))
		m.views[op.Results[0]] = a
	}
}

// arrayBound widens op's index, proven within the view op names, for the array
// ops indexed by op's result; nothing else reads the result's register.
func (m *Machine) arrayBound(op ssa.Operation) {
	if _, ok := m.views[op.Args[1]]; !ok {
		m.Serve()
		return
	}
	index := m.vreg()
	m.Emit(target.MOVSXD(index, m.Reg(op.Args[0])))
	m.bounds[op.Results[0]] = bound{view: op.Args[1], index: index}
}

// refBox boxes a scalar into an owned reference.
func (m *Machine) refBox(op ssa.Operation) {
	m.mov(m.Reg(op.Results[0]), m.box(op.Args[0]))
}

// choose is the select operation: the first operand when the third is not zero,
// else the second. No float register has a conditional move.
func (m *Machine) choose(op ssa.Operation) {
	yes, no, cond, dst := m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Reg(op.Args[2]), m.Reg(op.Results[0])
	if dst.Type() == asm.RegTypeFloat {
		done := m.Label()
		m.mov(dst, yes)
		m.bnz(cond, done)
		m.mov(dst, no)
		m.Bind(done)
		return
	}
	m.mov(dst, no)
	m.Emit(target.TEST(cond, cond), target.CMOVCC(dst, yes, target.CondNE))
}

// callKnown calls a callee whose function is known: a constant one, or one a
// guard proved. A closure reads its upvals through Context.Upvals.
func (m *Machine) callKnown(op ssa.Operation) {
	c, ok := m.Call(op)
	if !ok {
		return
	}
	safepoint, resume := m.Safepoint()
	m.pass(c)
	// This function's own entry is a label.
	code := asm.Operand(m.entry)
	if c.Callee != m.fn.Address || m.fn.OSR {
		code = m.native(c)
	}
	m.room(c, safepoint, resume)
	if op.Shape.Captures > 0 {
		upvals := m.container(m.Reg(c.Target))
		m.ldr(upvals, at(upvals, jit.OffsetClosureUpvals))
		m.str(upvals, context(jit.OffsetUpvals))
	}
	m.enter(c, code)
	m.returned(c)
}

// callAny has the interpreter call a callee known by its signature alone.
func (m *Machine) callAny(op ssa.Operation) {
	c, ok := m.Call(op)
	if !ok {
		return
	}
	m.pass(c)
	m.b(c.Stub)
	m.join(c)
}

// intClz counts leading zeros: the highest set bit, which BSR finds, counted
// from the top. A zero operand sets the zero flag, and takes the number whose
// count is the width.
func (m *Machine) intClz(op ssa.Operation) {
	x, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	width := int64(dst.Width())
	none := m.ivreg(dst.Width())
	m.Emit(
		target.MOVI(none, 2*width-1), target.BSR(dst, x), target.CMOVCC(dst, none, target.CondE),
		target.XOR(dst, asm.Imm(width-1)),
	)
}

// intCtz counts trailing zeros: the lowest set bit, or the width of a zero
// operand.
func (m *Machine) intCtz(op ssa.Operation) {
	x, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	none := m.ivreg(dst.Width())
	m.Emit(target.MOVI(none, int64(dst.Width())), target.BSF(dst, x), target.CMOVCC(dst, none, target.CondE))
}

// intPopcnt counts set bits by adding neighbours, in pairs, in fours, in bytes,
// and the bytes by a multiplication: POPCNT is no baseline instruction.
func (m *Machine) intPopcnt(op ssa.Operation) {
	x, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	width := dst.Width()
	each := func(b uint64) asm.Operand { return m.lane(width, b*0x0101010101010101) }
	half, pairs := m.ivreg(width), each(0x33)
	m.mov(dst, x)
	m.mov(half, x)
	m.Emit(target.SHR(half, asm.Imm(1)), target.AND(half, each(0x55)), target.SUB(dst, half))
	m.mov(half, dst)
	m.Emit(target.SHR(half, asm.Imm(2)), target.AND(half, pairs), target.AND(dst, pairs), target.ADD(dst, half))
	m.mov(half, dst)
	m.Emit(target.SHR(half, asm.Imm(4)), target.ADD(dst, half), target.AND(dst, each(0x0F)))
	ones := m.ivreg(width)
	m.Const(ones, 0x0101010101010101)
	m.Emit(target.IMUL(dst, ones), target.SHR(dst, asm.Imm(width-8)))
}

func (m *Machine) intCmp(op ssa.Operation) {
	m.compare(op.Args[0], op.Args[1])
	m.set(op.Results[0], test{cond: integer[op.Cond]})
}

func (m *Machine) intZExt(op ssa.Operation) {
	m.Emit(target.MOVL(m.Reg(op.Results[0]), m.Reg(op.Args[0])))
}

func (m *Machine) intWrap(op ssa.Operation) {
	m.mov(m.Reg(op.Results[0]), m.Reg(op.Args[0]))
}

// intUIToFP converts an unsigned integer, where the instruction takes a signed
// one: an i32 widens first, and an i64 past the signed range converts as half
// of it, whose lowest bit keeps the rounding of the bit it drops, doubled.
func (m *Machine) intUIToFP(op ssa.Operation) {
	x, dst, wide := m.Reg(op.Args[0]), m.Reg(op.Results[0]), m.vreg()
	if x.Width() == asm.Width32 {
		m.Emit(target.MOVL(wide, x), target.CVTSI2F(dst, wide))
		return
	}
	big, done, odd := m.Label(), m.Label(), m.vreg()
	m.Emit(target.TEST(x, x))
	m.bc(target.CondS, big)
	m.Emit(target.CVTSI2F(dst, x))
	m.b(done)
	m.Bind(big)
	m.mov(wide, x)
	m.mov(odd, x)
	m.Emit(
		target.SHR(wide, asm.Imm(1)), target.AND(odd, asm.Imm(1)), target.OR(wide, odd),
		target.CVTSI2F(dst, wide), target.ADDF(dst, dst),
	)
	m.Bind(done)
}

// intBitcast reads the bits of a float, those of types.BoxedNaN for a positive
// f64 NaN.
func (m *Machine) intBitcast(op ssa.Operation) {
	x, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	m.Emit(target.MOVF(dst, x))
	if x.Width() == asm.Width64 {
		m.canonical(dst)
	}
}

func (m *Machine) intSMulOvf(op ssa.Operation) {
	m.intMul(op)
	m.holds(m.Reg(op.Results[1]), test{cond: target.CondO})
}

// intMul multiplies; a constant goes through a register.
func (m *Machine) intMul(op ssa.Operation) {
	x, y, dst := m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Reg(op.Results[0])
	m.mov(dst, x)
	m.Emit(target.IMUL(dst, y))
}

// intUMulOvf multiplies in RDX:RAX, which sets the overflow flag when the high
// half is not zero.
func (m *Machine) intUMulOvf(op ssa.Operation) {
	x, y, dst := m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Reg(op.Results[0])
	low := narrow(target.RAX, dst.Width())
	m.mov(low, x)
	m.Emit(target.DEF(target.RDX), target.MUL(y))
	m.mov(dst, low)
	m.holds(m.Reg(op.Results[1]), test{cond: target.CondO})
}

// floatDiv traps on a zero divisor of either sign, as integer division does.
// NaN is no zero, and a constant divisor other than zero needs no test.
func (m *Machine) floatDiv(op ssa.Operation) {
	divisor := op.Args[1]
	if word, ok := m.Word(divisor); !ok || m.Type(divisor).Zero(word) {
		y := m.Reg(divisor)
		bits := m.ivreg(y.Width())
		// Adding the bits to themselves drops the sign, which leaves zero for
		// 0 and -0 alone.
		m.Emit(target.MOVF(bits, y), target.ADD(bits, bits))
		m.bc(target.CondE, m.Deopt(jit.ClassTrap))
	}
	float2(target.DIVF)(m, op)
}

// float2 is binary of two float registers.
func float2(row func(dst, src asm.Reg) asm.Instruction) unit {
	return func(m *Machine, op ssa.Operation) {
		x, y, dst := m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Reg(op.Results[0])
		m.mov(dst, x)
		m.Emit(row(dst, y))
	}
}

// floatMin and floatMax follow the Go builtin for a single and package math for
// a double, as stack code does.
func (m *Machine) floatMin(op ssa.Operation) {
	if dst := m.Reg(op.Results[0]); dst.Width() == asm.Width32 {
		m.lesser(dst, m.Reg(op.Args[0]), m.Reg(op.Args[1]))
		return
	}
	m.extreme(op, target.MINF, target.ORPS, math.Inf(-1))
}

// floatMax of two singles is the lesser of the two negated, negated.
func (m *Machine) floatMax(op ssa.Operation) {
	if dst := m.Reg(op.Results[0]); dst.Width() == asm.Width32 {
		x, y, mask := m.fvreg(asm.Width32), m.fvreg(asm.Width32), m.fvreg(asm.Width32)
		m.Const(mask, signBit(asm.Width32))
		m.mov(x, m.Reg(op.Args[0]))
		m.mov(y, m.Reg(op.Args[1]))
		m.Emit(target.XORPS(x, mask), target.XORPS(y, mask))
		m.lesser(dst, x, y)
		m.Emit(target.XORPS(dst, mask))
		return
	}
	m.extreme(op, target.MAXF, target.ANDPS, math.Inf(1))
}

// floatCopysign combines x's magnitude with y's sign through the integer
// registers, the same bit trick math.Copysign uses, so it is exact for
// every input including NaN payloads.
func (m *Machine) floatCopysign(op ssa.Operation) {
	x, y, dst := m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Reg(op.Results[0])
	top := asm.Imm(dst.Width() - 1)
	mag, sign := m.ivreg(dst.Width()), m.ivreg(dst.Width())
	m.Emit(target.MOVF(mag, x))
	if dst.Width() == asm.Width64 {
		m.canonical(mag)
	}
	m.Emit(
		target.MOVF(sign, y), target.SHR(sign, top), target.SHL(sign, top),
		target.ADD(mag, mag), target.SHR(mag, asm.Imm(1)),
		target.OR(mag, sign), target.MOVF(dst, mag),
	)
}

// floatNeg flips the sign of an f32, or of an f64 whose positive NaN it first
// makes types.BoxedNaN, the NaN stack code negates.
func (m *Machine) floatNeg(op ssa.Operation) {
	x, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	bits := m.ivreg(dst.Width())
	m.Emit(target.MOVF(bits, x))
	if x.Width() == asm.Width64 {
		m.canonical(bits)
	}
	m.Emit(target.XOR(bits, m.lane(x.Width(), signBit(x.Width()))), target.MOVF(dst, bits))
}

// floatAbs clears the sign.
func (m *Machine) floatAbs(op ssa.Operation) {
	x, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	bits := m.ivreg(dst.Width())
	m.Emit(target.MOVF(bits, x), target.ADD(bits, bits), target.SHR(bits, asm.Imm(1)), target.MOVF(dst, bits))
}

func (m *Machine) floatCeil(op ssa.Operation) {
	r := m.round(op)
	less := m.Label()
	m.Emit(target.UCOMIF(r.x, r.dst))
	m.bc(target.CondBE, less)
	m.Emit(target.ADDF(r.dst, m.float(r.dst.Width(), 1)))
	// A negative fraction rounds up to -0.
	m.Emit(target.ORPS(r.dst, r.sign))
	m.Bind(less)
	m.Bind(r.done)
}

func (m *Machine) floatFloor(op ssa.Operation) {
	r := m.round(op)
	m.stepDown(r.dst, r.x)
	m.Bind(r.done)
}

func (m *Machine) floatTrunc(op ssa.Operation) {
	r := m.round(op)
	// The magnitudes compare as truncation does, toward zero.
	m.Emit(target.ANDNPS(r.mask, r.dst))
	m.stepDown(r.mask, r.mag)
	m.mov(r.dst, r.mask)
	m.Emit(target.ORPS(r.dst, r.sign))
	m.Bind(r.done)
}

func (m *Machine) floatNearest(op ssa.Operation) {
	m.Bind(m.round(op).done)
}

func (m *Machine) floatCmp(op ssa.Operation) {
	o, ok := float[op.Cond]
	if !ok {
		m.Serve()
		return
	}
	x, y := m.Reg(op.Args[0]), m.Reg(op.Args[1])
	if o.swap {
		x, y = y, x
	}
	m.Emit(target.UCOMIF(x, y))
	m.set(op.Results[0], o.test)
}

// floatFPTrunc narrows an f64 to an f32, the f32 of types.BoxedNaN for a
// positive NaN, whose payload the conversion would otherwise keep.
func (m *Machine) floatFPTrunc(op ssa.Operation) {
	x, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	bits, exact := m.vreg(), m.fvreg(asm.Width64)
	m.Emit(target.MOVF(bits, x))
	m.canonical(bits)
	m.Emit(target.MOVF(exact, bits), target.CVTF2F(dst, exact))
}

// floatFPToSISat truncates to a signed integer. The instruction gives the least
// one for a number out of range and for NaN, which alone overflows less one:
// the sign of x then tells the greatest from it, and NaN is zero.
func (m *Machine) floatFPToSISat(op ssa.Operation) {
	x, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	nan, done := m.Label(), m.Label()
	m.Emit(target.CVTTF2SI(dst, x))
	m.bcmp(target.CondNO, dst, asm.Imm(1), done)
	m.Emit(target.UCOMIF(x, m.float(x.Width(), 0)))
	m.bc(target.CondP, nan)
	m.bc(target.CondB, done)
	m.Const(dst, signBit(dst.Width())-1)
	m.b(done)
	m.Bind(nan)
	m.Const(dst, 0)
	m.Bind(done)
}

// floatFPToUISat truncates to an unsigned integer through the signed
// instruction: an i32 through 64 bits, and an i64 past the signed range less
// that range. A negative number and NaN are zero.
func (m *Machine) floatFPToUISat(op ssa.Operation) {
	x, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	done, high := m.Label(), m.Label()
	if dst.Width() == asm.Width32 {
		wide := m.vreg()
		m.Emit(target.CVTTF2SI(wide, x))
		m.mov(dst, wide)
		m.Emit(target.SHR(wide, asm.Imm(32)))
		m.bc(target.CondE, done)
	} else {
		m.Emit(target.CVTTF2SI(dst, x), target.TEST(dst, dst))
		m.bc(target.CondNS, done)
	}
	zero := m.float(x.Width(), 0)
	m.Const(dst, 0)
	m.Emit(target.UCOMIF(x, zero))
	m.bc(target.CondBE, done)
	if dst.Width() == asm.Width64 {
		rest := m.fvreg(x.Width())
		m.mov(rest, x)
		m.Emit(target.SUBF(rest, m.float(x.Width(), 1<<63)), target.CVTTF2SI(dst, rest), target.TEST(dst, dst))
		m.bc(target.CondS, high)
		m.Emit(target.OR(dst, m.word(signBit(asm.Width64))))
		m.b(done)
	}
	m.Bind(high)
	m.Const(dst, math.MaxUint64)
	m.Bind(done)
}

func (m *Machine) floatBitcast(op ssa.Operation) {
	m.Emit(target.MOVF(m.Reg(op.Results[0]), m.Reg(op.Args[0])))
}

// refCmp lowers ref.cmp as stack-code same decides it: equal words are one
// value, and so are two I64 cells of one integer. A word that is no such cell
// branches to done with the flags of its failed check, which read unequal. An
// operand that is no cell by construction leaves the words to decide.
func (m *Machine) refCmp(op ssa.Operation) {
	t := test{cond: integer[op.Cond]}
	if m.cellless(op.Args[0]) || m.cellless(op.Args[1]) {
		m.compare(op.Args[0], op.Args[1])
		m.set(op.Results[0], t)
		return
	}
	x, y := m.Reg(op.Args[0]), m.Reg(op.Args[1])
	done := m.Label()
	m.bcmp(target.CondE, x, y, done)
	m.cmpCells(x, y, done)
	m.Bind(done)
	m.set(op.Results[0], t)
}

// refIsNull compares the whole boxed word with the null word, so a scalar
// word is never null; no container guard applies since it never dereferences
// the heap.
func (m *Machine) refIsNull(op ssa.Operation) {
	m.Emit(target.CMP(m.Reg(op.Args[0]), m.word(uint64(types.BoxedNull))))
	m.holds(m.Reg(op.Results[0]), test{cond: target.CondE})
}

// refTest yields whether the boxed word of the operand casts to the type: to a
// scalar one when it is of the type's kind, as stack code does; to any always; to
// another reference type as cast decides.
func (m *Machine) refTest(op ssa.Operation) {
	if !m.castable(op) {
		return
	}
	src, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	miss, done := m.Label(), m.Label()
	switch op.Shape.Form {
	case ssa.FormAny:
		m.Const(dst, 1)
		return
	case ssa.FormNone:
		m.castKind(src, op.Shape.Elem, miss)
	default:
		var ok bool
		if done, ok = m.cast(op, src, miss); !ok {
			return
		}
	}
	m.Const(dst, 1)
	m.b(done)
	m.Bind(miss)
	m.Const(dst, 0)
	m.Bind(done)
}

// refCast traps when refTest would yield zero, and otherwise keeps the word of
// a reference result or unboxes the scalar of a scalar one. A scalar result
// must always lower here: the serve's toWord cannot unbox a cell that is no
// i64, and the cast adopts nothing.
func (m *Machine) refCast(op ssa.Operation) {
	if !m.castable(op) {
		return
	}
	src, dst, k := m.Reg(op.Args[0]), m.Reg(op.Results[0]), op.Shape.Elem
	switch op.Shape.Form {
	case ssa.FormAny:
		m.Move(dst, src)
	case ssa.FormNone:
		m.castKind(src, k, m.Deopt(jit.ClassTrap))
		switch {
		case m.Type(op.Results[0]) == ssa.TypeRef:
			m.Move(dst, src)
		case k == types.KindI64:
			m.borrowI64(src, dst, m.Deopt(jit.ClassTrap))
		default:
			m.unbox(src, dst, k)
		}
	default:
		miss := m.Label()
		done, ok := m.cast(op, src, miss)
		if !ok {
			return
		}
		m.Move(dst, src)
		m.b(done)
		m.Bind(miss)
		m.b(m.Deopt(jit.ClassTrap))
		m.Bind(done)
	}
}

// stringCmp orders two strings' bytes, as stack-code STRING_EQ through
// STRING_GE do: a slot holding anything else, null included, is the
// operation's own type mismatch, a trap. Interning is gone, so equal contents
// may sit behind different refs, so strcmp compares the bytes. It only loads,
// so no Go pointer is written.
func (m *Machine) stringCmp(op ssa.Operation) {
	cond := integer[op.Cond]
	var size, ptr [2]asm.VReg
	for i := range size {
		ptr[i], size[i] = m.text(m.Reg(op.Args[i]), m.Deopt(jit.ClassTrap))
	}
	m.strcmp(size, ptr, cond)
	m.set(op.Results[0], test{cond: cond})
}

// stringLen loads a string's length, as stack-code STRING_LEN does: a slot
// holding anything else, null included, is the operation's own type
// mismatch, a trap. The 32-bit load of the length word is int32(len).
func (m *Machine) stringLen(op ssa.Operation) {
	addr := m.heap(m.Reg(op.Args[0]))
	m.bnitab(addr, jit.Itab(types.String("")), m.Deopt(jit.ClassTrap))
	m.ldr(m.Reg(op.Results[0]), at(m.data(addr), jit.OffsetStringLen))
}

// arrayNewDefault takes an array of the length operand from the bin of its
// size: the length itself below the last size, and the last size from there
// up. A bin holds arrays of one length, so any other length, a negative one
// included, which compares as huge, is the interpreter's.
func (m *Machine) arrayNewDefault(op ssa.Operation) {
	b := m.bin(op)
	length, size, last := m.vreg(), m.vreg(), m.vreg()
	m.Emit(target.MOVSXD(length, m.Reg(op.Args[0])), target.MOVI(last, jit.Sizes-1))
	m.mov(size, length)
	m.Emit(target.CMP(size, last), target.CMOVCC(size, last, target.CondA))
	m.Const(last, uint64(jit.SizeofBin))
	m.Emit(target.IMUL(size, last), target.ADD(b.entry.Base, size))
	m.stock(b)
	m.bcmp(target.CondNE, length, past(b.entry, jit.OffsetBinLen), b.empty)
	m.pick(op, b)
	m.Bind(b.resume)
}

// arrayGet loads the element at a bounds-checked index off a guarded array.
// A ref element is retained, matching interp.(*Interpreter).arrayGet.
func (m *Machine) arrayGet(op ssa.Operation) {
	a, ok := m.elements(op)
	if !ok {
		return
	}
	dst := m.Reg(op.Results[0])
	m.get(m.element(op, a), a.elem, dst)
	if a.elem == types.KindRef {
		m.retain(dst)
	}
}

// arraySet writes a value at a bounds-checked index into a guarded array. A ref
// element releases the old one and adopts the value, matching
// interp.(*Interpreter).arraySet; a bool one holds whether it is not zero.
func (m *Machine) arraySet(op ssa.Operation) {
	a, ok := m.elements(op)
	if !ok {
		return
	}
	p := m.element(op, a)
	if a.elem == types.KindRef {
		m.replace(p, m.box(op.Args[2]))
		return
	}
	val := m.Reg(op.Args[2])
	if a.elem == types.KindI1 && m.Type(op.Args[2]).Kind() != types.KindI1 {
		bit := m.ivreg(asm.Width32)
		m.nonzero(bit, val)
		val = bit
	}
	m.put(p, a.elem, val)
}

// arrayLen loads the element count of a guarded array.
func (m *Machine) arrayLen(op ssa.Operation) {
	if a, ok := m.elements(op); ok {
		m.mov(m.Reg(op.Results[0]), a.ln)
	}
}

// structNewDefault takes the struct the first bin of the type holds.
func (m *Machine) structNewDefault(op ssa.Operation) {
	b := m.bin(op)
	m.stock(b)
	m.pick(op, b)
	m.Bind(b.resume)
}

// structGet loads the field at an index off a guarded struct. The shape guard
// pinned the struct type, so the field kind is the result's own static type and
// no bounds check applies. A ref field is retained, matching stack-code
// STRUCT_GET.
func (m *Machine) structGet(op ssa.Operation) {
	if !m.record(op) {
		return
	}
	dst, kind := m.Reg(op.Results[0]), m.Type(op.Results[0]).Kind()
	m.get(m.fieldAt(op), kind, dst)
	if kind == types.KindRef {
		m.retain(dst)
	}
}

// structSet writes a statically typed value to a guarded struct. A struct.set
// specialized (op.Shape) to the struct type the guard pins names the kind of
// its constant field, and the value converts to it. Else bounds use the
// runtime field count, and a field whose declared kind differs from the
// value's deopts, since stack-code SetField converts by the declared kind. A ref
// field releases the old value and adopts the new one.
func (m *Machine) structSet(op ssa.Operation) {
	if !m.record(op) {
		return
	}
	kind := m.Type(op.Args[2]).Kind()
	if op.Shape.Type == 0 || op.Shape.Type != m.guards[op.Args[0]].Type {
		m.setField(m.declaredAt(op, kind), op.Args[2], kind)
		return
	}
	if c, ok := m.Word(op.Args[1]); !ok || int32(c) < 0 || !converts(kind, op.Shape.Elem) {
		m.Serve()
		return
	}
	m.setField(m.fieldAt(op), op.Args[2], op.Shape.Elem)
}

// pass writes the arguments of c, boxed, to the slots of the callee frame.
func (m *Machine) pass(c compile.Call) {
	var made []int
	for i, v := range c.Args {
		m.str(m.box(v, made...), slot(c.Base+i))
		if m.Type(v) == ssa.TypeI64 {
			made = append(made, c.Base+i)
		}
	}
}

// native loads the callee's entry from Context.Natives, and leaves c to the
// interpreter when it has none.
func (m *Machine) native(c compile.Call) asm.VReg {
	code := m.vreg()
	m.ldr(code, context(jit.OffsetNatives))
	m.ldr(code, at(code, uintptr(8*c.Callee)))
	m.bz(code, c.Stub)
	return code
}

// room leaves c to the interpreter unless the callee's frame and record fit
// below Context.Top and Context.Edge, and spends one unit of the budget.
func (m *Machine) room(c compile.Call, safepoint, resume asm.Label) {
	end, next := m.vreg(), m.vreg()
	m.Emit(target.LEA(end, slot(c.End)))
	m.bcmp(target.CondA, end, context(jit.OffsetTop), c.Stub)
	m.ldr(next, context(jit.OffsetNext))
	m.bcmp(target.CondAE, next, context(jit.OffsetEdge), c.Stub)
	m.Budget(safepoint, 1)
	m.Bind(resume)
}

// enter calls the native code of c at the callee's frame. Its argument
// registers stay live past a reload of its target. No suspension unwinds
// through the call, as the interpreter performs each one.
func (m *Machine) enter(c compile.Call, code asm.Operand) {
	size := asm.Imm(8 * c.Base)
	m.Emit(target.ADD(base, size))
	m.arguments(c)
	m.Emit(target.CALL(code))
	m.Bind(c.Return)
	if c.Point != nil {
		c.Point.Rewinds = false
	}
	for i := range c.Arguments {
		m.use(register(i))
	}
	for i := range c.Registers {
		m.Emit(target.DEF(register(i)))
	}
	for _, u := range c.Live {
		m.use(u)
	}
	m.Emit(target.SUB(base, size))
}

// arguments moves each register-convention argument of c to its register, a
// scalar for a ref parameter as its boxed slot word.
func (m *Machine) arguments(c compile.Call) {
	for i, k := range c.Arguments {
		if k == types.KindRef && m.Type(c.Args[i]) != ssa.TypeRef {
			m.ldr(register(i), slot(i))
			continue
		}
		m.give(i, m.Reg(c.Args[i]))
	}
}

// returned ends c once the callee returned: it releases an owned target and
// takes the results.
func (m *Machine) returned(c compile.Call) {
	if c.Owned {
		m.release(m.Reg(c.Target))
	}
	if len(c.Registers) == 0 {
		m.join(c)
		return
	}
	for i, v := range c.Results {
		m.take(m.Reg(v), i)
	}
	m.Bind(c.Join)
}

// join is where the interpreter resumes a call whose results are in the slots
// of the callee frame, and loads them.
func (m *Machine) join(c compile.Call) {
	m.Bind(c.Join)
	for i, v := range c.Results {
		m.ldr(m.Reg(v), slot(c.Base+i))
	}
}

// give moves v to register-convention register i, by v's type and width.
func (m *Machine) give(i int, v asm.Reg) {
	reg := register(i)
	if v.Type() == asm.RegTypeFloat {
		m.Emit(target.MOVF(reg, v))
		return
	}
	m.mov(narrow(reg, v.Width()), v)
}

// take moves register-convention register i to v, by v's type and width.
func (m *Machine) take(v asm.Reg, i int) {
	if v.Type() == asm.RegTypeFloat {
		m.Emit(target.MOVF(v, register(i)))
		return
	}
	m.mov(v, register(i))
}

// place is where slot is in memory: in this activation, the globals, or the
// upvals.
func (m *Machine) place(slot ssa.Slot) (asm.Mem, bool) {
	offset := uintptr(8 * slot.Index)
	switch {
	case slot.Space == ssa.SpaceGlobal:
		globals := m.vreg()
		m.ldr(globals, context(jit.OffsetGlobals))
		return at(globals, offset), true
	case slot.Space == ssa.SpaceLocal && slot.Base == 0:
		return at(base, offset), true
	case slot.Space == ssa.SpaceUpval && m.upvals != asm.VReg{}:
		return at(m.upvals, offset), true
	}
	return asm.Mem{}, false
}

// guardMap deopts unless the map at heap slot addr has shape's key and element
// kinds.
func (m *Machine) guardMap(addr asm.VReg, shape ssa.Shape) {
	typ, kinds := m.vreg(), m.ivreg(asm.Width32)
	m.ldr(typ, at(m.data(addr), jit.OffsetMapTyp))
	m.Emit(target.MOVZXW(kinds, at(typ, jit.OffsetMapTypeKinds)))
	m.bcmp(target.CondNE, kinds, asm.Imm(int(shape.Key)|int(shape.Elem)<<8), m.Deopt(jit.ClassDeopt))
}

// guardClosure deopts unless the *types.Closure at heap slot addr calls
// shape.Function, has type shape.Type, and holds at least shape.Captures
// upvals.
func (m *Machine) guardClosure(addr asm.VReg, shape ssa.Shape) {
	data, fn := m.data(addr), m.ivreg(asm.Width32)
	m.ldr(fn, at(data, jit.OffsetClosureFn))
	m.bcmp(target.CondNE, fn, asm.Imm(shape.Function), m.Deopt(jit.ClassDeopt))
	m.bne(at(data, jit.OffsetClosureTyp), uint64(shape.Type), m.Deopt(jit.ClassDeopt))
	if shape.Captures > 0 {
		held := at(data, jit.OffsetClosureUpvals+jit.OffsetSliceLen)
		m.bcmp(target.CondB, held, asm.Imm(shape.Captures), m.Deopt(jit.ClassDeopt))
	}
}

// elements is the guarded array op names: what its view loaded, or the slice
// its heap data word leads to.
func (m *Machine) elements(op ssa.Operation) (array, bool) {
	if a, ok := m.views[op.Args[0]]; ok {
		return a, true
	}
	shape, ok := m.guards[op.Args[0]]
	if !ok || shape.Form != ssa.FormArray {
		m.Serve()
		return array{}, false
	}
	header := m.container(m.Reg(op.Args[0]))
	m.elems(header, shape.Elem)
	a := array{ptr: m.vreg(), ln: m.vreg(), elem: shape.Elem}
	m.ldr(a.ptr, at(header, 0))
	m.ldr(a.ln, at(header, jit.OffsetSliceLen))
	return a, true
}

// element traps unless op's index is within a, and addresses its element. An
// index a bound proves within op's view takes no check.
func (m *Machine) element(op ssa.Operation, a array) address {
	v, stride := op.Args[1], jit.Stride(a.elem)
	if b, ok := m.bounds[v]; ok && b.view == op.Args[0] {
		return address{Mem: at(a.ptr, 0), index: b.index, scale: stride}
	}
	if offset, ok := m.offset(v, stride); ok {
		m.bcmp(target.CondBE, a.ln, m.operand(v), m.Deopt(jit.ClassTrap))
		return address{Mem: at(a.ptr, offset)}
	}
	return address{Mem: at(a.ptr, 0), index: m.index(v, a.ln), scale: stride}
}

// append stores v at p, an element of kind elem past the array's length.
func (m *Machine) append(p address, elem types.Kind, v ssa.Value) {
	if elem == types.KindRef {
		word := m.box(v)
		m.retain(word)
		m.stx(word, p)
		return
	}
	m.put(p, elem, m.field(v, elem))
}

// put stores val at an element of kind elem, of its storage width.
func (m *Machine) put(p address, elem types.Kind, val asm.Reg) {
	switch {
	case jit.Stride(elem) == 1:
		m.Emit(p.row(target.MOVB(p.Mem, val)))
	// A float register names its own width.
	case jit.Stride(elem) == 4 && val.Type() == asm.RegTypeInt:
		m.Emit(p.row(target.MOVL(p.Mem, val)))
	default:
		m.stx(val, p)
	}
}

// record reports whether a guard proved the operand of op a struct, and has the
// interpreter perform op when none did.
func (m *Machine) record(op ssa.Operation) bool {
	if m.guards[op.Args[0]].Form != ssa.FormStruct {
		m.Serve()
		return false
	}
	return true
}

// fieldAt addresses the field op names.
func (m *Machine) fieldAt(op ssa.Operation) address {
	fields := m.fields(m.container(m.Reg(op.Args[0])))
	if offset, ok := m.offset(op.Args[1], 8); ok {
		return address{Mem: at(fields, offset)}
	}
	index := m.vreg()
	m.Emit(target.MOVSXD(index, m.Reg(op.Args[1])))
	return address{Mem: at(fields, 0), index: index, scale: 8}
}

// offset is the constant index v scaled by size, when an address holds it.
func (m *Machine) offset(v ssa.Value, size int) (uintptr, bool) {
	word, ok := m.Word(v)
	n := int64(int32(word)) * int64(size)
	return uintptr(n), ok && n >= 0 && n <= math.MaxInt32
}

// declaredAt addresses the field op names by the runtime field table of its
// struct: it traps on an index past it, and deopts a field of another declared
// kind than kind.
func (m *Machine) declaredAt(op ssa.Operation, kind types.Kind) address {
	data, typ := m.container(m.Reg(op.Args[0])), m.vreg()
	m.ldr(typ, at(data, jit.OffsetStructTyp))
	index := m.index(op.Args[1], at(typ, jit.OffsetStructTypeFields+jit.OffsetSliceLen))
	row, declared := m.vreg(), m.ivreg(asm.Width32)
	m.Const(row, uint64(jit.SizeofStructField))
	m.Emit(
		target.IMUL(row, index), target.ADD(row, at(typ, jit.OffsetStructTypeFields)),
		target.MOVZXB(declared, at(row, jit.OffsetStructFieldKind)),
	)
	m.bcmp(target.CondNE, declared, asm.Imm(kind), m.Deopt(jit.ClassDeopt))
	return address{Mem: at(m.fields(data), 0), index: index, scale: 8}
}

// index sign-extends the i32 index v and traps unless it is within
// [0, length): one unsigned compare, since a negative index extends to above
// any length.
func (m *Machine) index(v ssa.Value, length asm.Operand) asm.VReg {
	index := m.vreg()
	m.Emit(target.MOVSXD(index, m.Reg(v)))
	m.bcmp(target.CondAE, index, length, m.Deopt(jit.ClassTrap))
	return index
}

// fields loads the data of the struct data.
func (m *Machine) fields(data asm.VReg) asm.VReg {
	fields := m.vreg()
	m.ldr(fields, at(data, jit.OffsetStructData))
	return fields
}

// setField writes v to the field of kind k at p, which adopts a reference and
// releases the one it held.
func (m *Machine) setField(p address, v ssa.Value, k types.Kind) {
	val := m.field(v, k)
	if k == types.KindRef {
		m.replace(p, val)
		return
	}
	m.stx(val, p)
}

// field returns v widened to a struct.Data slot's 64 bits for a field of kind
// k, converting a narrow v as Struct.SetField does. Unlike box, an i64 or f64
// stores its raw bits, since struct.Data is not NaN-boxed.
func (m *Machine) field(v ssa.Value, k types.Kind) asm.Reg {
	src, from := m.Reg(v), m.Type(v).Kind()
	switch k {
	case types.KindI64, types.KindF64, types.KindRef:
		return src
	}
	word := m.vreg()
	if k == types.KindF32 {
		m.Emit(target.MOVF(word, src))
		return word
	}
	if k == types.KindI8 || from == types.KindI8 {
		low := m.ivreg(asm.Width32)
		m.Emit(target.MOVSXB(low, src))
		src = low
	}
	if k == types.KindI1 && from != types.KindI1 {
		m.nonzero(word, src)
	} else {
		m.Emit(target.MOVL(word, src))
	}
	return word
}

// bin finds the first bin of the type op names: the bytecode operand, which
// verification bounds by the program's types.
func (m *Machine) bin(op ssa.Operation) bin {
	entry := m.vreg()
	m.ldr(entry, context(jit.OffsetBins))
	b := bin{entry: at(entry, uintptr(op.Shape.Index*jit.Sizes)*jit.SizeofBin), n: m.vreg(), refs: m.vreg()}
	b.empty, b.resume = m.Bridge()
	return b
}

// stock loads how many objects b holds, and leaves for the interpreter when it
// holds none.
func (m *Machine) stock(b bin) {
	m.ldr(b.n, past(b.entry, jit.OffsetBinN))
	m.bz(b.n, b.empty)
}

// pick takes the last object of b, op's result.
func (m *Machine) pick(op ssa.Operation, b bin) {
	m.Emit(target.SUB(b.n, asm.Imm(1)))
	m.str(b.n, past(b.entry, jit.OffsetBinN))
	m.ldr(b.refs, b.entry)
	m.ldx(m.Reg(op.Results[0]), address{Mem: at(b.refs, 0), index: b.n, scale: 8})
}

// castable reports whether op tests a boxed word against a type native code
// knows, and has the interpreter perform it when not.
func (m *Machine) castable(op ssa.Operation) bool {
	if m.Type(op.Args[0]) != ssa.TypeRef || op.Shape.Form == ssa.FormNone && jit.Cells[op.Shape.Elem] == 0 {
		m.Serve()
		return false
	}
	return true
}

// cast falls through when src, the operand of op, casts to its reference type.
// A word that is no reference misses, since no scalar casts to a reference type
// but any; a reference whose itab and declared type are the type's own hits; a
// String or Error of the other kind misses; every other reference the
// interpreter serves, which computes the cast as stack code does and resumes at
// done. It has the interpreter perform an operation of a type it does not know.
func (m *Machine) cast(op ssa.Operation, src asm.VReg, miss asm.Label) (done asm.Label, ok bool) {
	list, decisive := reprs(op.Shape)
	if len(list) == 0 {
		m.Serve()
		return done, false
	}
	hit, slow, done := m.Label(), miss, m.Label()
	if !decisive {
		slow, done = m.Bridge()
	}
	m.bnref(src, miss)
	addr := m.heap(src)
	for _, r := range list {
		next := m.Label()
		m.bnitab(addr, r.itab, next)
		if !r.exact {
			m.bne(at(m.data(addr), r.typ), uint64(op.Shape.Type), slow)
		}
		m.b(hit)
		m.Bind(next)
	}
	m.b(slow)
	m.Bind(hit)
	return done, true
}

// reprs lists the representations the reference type of shape admits, and
// whether the itab and declared type of a heap object decide the type
// completely: a String and an Error are the only objects of their type, while
// a host view of a struct, array, map, or function carries a declared type of
// its own, so a miss of those is the interpreter's to decide.
func reprs(shape ssa.Shape) (list []repr, decisive bool) {
	switch shape.Form {
	case ssa.FormStruct:
		return []repr{{itab: compile.Itab(shape), typ: jit.OffsetStructTyp}}, false
	case ssa.FormMap:
		return []repr{{itab: compile.Itab(shape), typ: jit.OffsetMapTyp}}, false
	case ssa.FormSignature:
		return []repr{
			{itab: jit.Itab((*types.Function)(nil)), typ: jit.OffsetFunctionTyp},
			{itab: jit.Itab((*types.Closure)(nil)), typ: jit.OffsetClosureTyp},
		}, false
	case ssa.FormArray:
		if shape.Elem != types.KindRef && shape.Elem != types.KindAny {
			list = append(list, repr{itab: compile.Itab(shape), exact: true})
		}
		return append(list, repr{itab: jit.Itab((*types.Array)(nil)), typ: jit.OffsetArrayTyp}), false
	case ssa.FormString:
		return []repr{{itab: jit.Itab(types.String("")), exact: true}}, true
	case ssa.FormError:
		return []repr{{itab: jit.Itab((*types.Error)(nil)), exact: true}}, true
	}
	return nil, false
}

// castKind falls through when the boxed word src is of scalar kind k as
// stack-code ref.test decides it, and branches to miss otherwise: the word
// holds k inline, as types.Boxed.Kind reads it, or refers to a heap cell of k.
func (m *Machine) castKind(src asm.Reg, k types.Kind, miss asm.Label) {
	hit := m.Label()
	m.inline(src, k, hit)
	m.bnref(src, miss)
	m.bnitab(m.heap(src), jit.Cells[k], miss)
	m.Bind(hit)
}

// inline branches to hit when the boxed word src holds scalar kind k inline, as
// types.Boxed.Kind reads it.
func (m *Machine) inline(src asm.Reg, k types.Kind, hit asm.Label) {
	tag := m.tag(src)
	if k != types.KindF64 {
		m.bcmp(target.CondE, tag, asm.Imm(types.Mark(k)>>types.VBits), hit)
		return
	}
	// Tops 0x3FF9..0x3FFF are the seven tagged positive NaNs; every other
	// word, BoxedNaN and the infinities included, is an f64.
	m.Emit(target.SUB(tag, asm.Imm(types.Mark(types.KindF32)>>types.VBits)))
	m.bcmp(target.CondA, tag, asm.Imm(6), hit)
}

// unbox unboxes into dst the i1, i8, i32, f32, or f64 of kind k that castKind
// admitted in src: an inline payload, or the Go value a heap cell's data word
// points at, loaded at its own width.
func (m *Machine) unbox(src, dst asm.Reg, k types.Kind) {
	inline, done := m.Label(), m.Label()
	m.bnref(src, inline)
	m.get(address{Mem: at(m.container(src), 0)}, k, dst)
	m.b(done)

	m.Bind(inline)
	m.unboxInline(dst, src, k)
	m.Bind(done)
}

// get loads the element of kind elem at p.
func (m *Machine) get(p address, elem types.Kind, dst asm.Reg) {
	switch {
	case elem == types.KindI8:
		m.Emit(p.row(target.MOVSXB(dst, p.Mem)))
	case jit.Stride(elem) == 1:
		m.Emit(p.row(target.MOVZXB(dst, p.Mem)))
	default:
		m.ldx(dst, p)
	}
}

// unboxInline unboxes into dst the scalar of kind k the boxed word src holds
// inline: the low 32 bits of a narrow or f32 word and the whole word of an f64,
// as types.Boxed.Word reads it.
func (m *Machine) unboxInline(dst, src asm.Reg, k types.Kind) {
	switch k {
	case types.KindF32, types.KindF64:
		m.Emit(target.MOVF(dst, src))
	case types.KindI64:
		m.mov(dst, src)
		m.payload(dst)
	default:
		m.mov(dst, src)
	}
}

// cmpCells compares the integers of the I64 cells x and y name, branching to
// done, the flags of the failed check, when either names none.
func (m *Machine) cmpCells(x, y asm.VReg, done asm.Label) {
	var n [2]asm.VReg
	for i, ref := range []asm.Reg{x, y} {
		m.bnref(ref, done)
		n[i] = m.vreg()
		m.loadI64(ref, n[i], done)
	}
	m.Emit(target.CMP(n[0], n[1]))
}

// cellless reports whether v is a constant that names no I64 cell: null, a
// scalar word, or a String.
func (m *Machine) cellless(v ssa.Value) bool {
	word, ok := m.Word(v)
	if !ok {
		return false
	}
	if o, ok := m.Object(v); ok && o.String != nil {
		return true
	}
	return types.Boxed(word) == types.BoxedNull || types.Boxed(word).Kind() != types.KindRef
}

// text loads the bytes of the String ref refers to: its data pointer and its
// size. It branches to miss when ref refers to anything else, null included.
func (m *Machine) text(ref asm.Reg, miss asm.Label) (ptr, size asm.VReg) {
	addr := m.heap(ref)
	m.bnitab(addr, jit.Itab(types.String("")), miss)
	data := m.data(addr)
	size, ptr = m.vreg(), m.vreg()
	m.ldr(size, at(data, jit.OffsetStringLen))
	m.ldr(ptr, at(data, 0))
	return ptr, size
}

// strcmp compares the strings of data pointers ptr and sizes size, which it
// advances ptr through: it leaves the flags of the first differing word or
// byte, else of the sizes, for cond to read unsigned. A shared data pointer
// skips the bytes, and an equality relation leaves early on unequal sizes.
// Otherwise a word loop compares 8 bytes while that many of the shorter size
// remain, and a byte loop the tail. It only loads.
func (m *Machine) strcmp(size, ptr [2]asm.VReg, cond uint8) {
	out, tail, step, words, bytes := m.Label(), m.Label(), m.Label(), m.Label(), m.Label()
	rest, x, y := m.vreg(), m.vreg(), m.vreg()
	m.Emit(target.CMP(size[0], size[1]))
	if cond == target.CondE || cond == target.CondNE {
		m.bc(target.CondNE, out)
	}
	m.mov(rest, size[0])
	m.Emit(target.CMOVCC(rest, size[1], target.CondA))
	m.bcmp(target.CondE, ptr[0], ptr[1], tail)

	m.Bind(words)
	m.bcmp(target.CondB, rest, asm.Imm(8), bytes)
	m.ldr(x, at(ptr[0], 0))
	m.ldr(y, at(ptr[1], 0))
	m.bcmp(target.CondE, x, y, step)
	m.Emit(target.BSWAP(x), target.BSWAP(y), target.CMP(x, y))
	m.b(out)

	m.Bind(step)
	m.Emit(target.ADD(ptr[0], asm.Imm(8)), target.ADD(ptr[1], asm.Imm(8)), target.SUB(rest, asm.Imm(8)))
	m.b(words)

	m.Bind(bytes)
	m.bz(rest, tail)
	m.Emit(target.MOVZXB(x, at(ptr[0], 0)), target.MOVZXB(y, at(ptr[1], 0)))
	m.bcmp(target.CondNE, x, y, out)
	m.Emit(target.ADD(ptr[0], asm.Imm(1)), target.ADD(ptr[1], asm.Imm(1)), target.SUB(rest, asm.Imm(1)))
	m.b(bytes)

	m.Bind(tail)
	m.Emit(target.CMP(size[0], size[1]))
	m.Bind(out)
}

// compare sets the flags for integers or words x and y.
func (m *Machine) compare(x, y ssa.Value) {
	m.Emit(target.CMP(m.Reg(x), m.operand(y)))
}

// set materializes t into v's register, unless v is fused into the branch right
// after it: then the flags carry t to Branch.
func (m *Machine) set(v ssa.Value, t test) {
	if m.Fuse(v) {
		m.flag, m.test = v, t
		return
	}
	m.holds(m.Reg(v), t)
}

// operand is the integer v as an operand: an immediate when it is a constant
// whose sign extends it from 32 bits, else its register.
func (m *Machine) operand(v ssa.Value) asm.Operand {
	word, ok := m.Word(v)
	n := int64(word)
	if m.Type(v).Lane() == ssa.TypeI32 {
		n = int64(int32(word))
	}
	if ok && n == int64(int32(n)) {
		return asm.Imm(n)
	}
	return m.Reg(v)
}

// divisor reports whether v is a constant divisor safe admits.
func (m *Machine) divisor(v ssa.Value, safe func(n int64) bool) bool {
	word, ok := m.Word(v)
	if m.Type(v).Lane() == ssa.TypeI32 {
		return ok && safe(int64(int32(word)))
	}
	return ok && safe(int64(word))
}

// lesser sets dst to the lesser of the singles x and y as the Go builtin min
// does: NaN when either is, and -0 before 0. MINF takes its second operand when
// they are unordered or equal, so the two orders differ only there, and the
// bits of both make a NaN or a -0.
func (m *Machine) lesser(dst, x, y asm.VReg) {
	least := m.fvreg(dst.Width())
	m.mov(least, x)
	m.Emit(target.MINF(least, y))
	m.mov(dst, least)
	m.Emit(target.MINF(dst, x), target.ORPS(dst, least))
}

// extreme sets the double of op by row, as math.Min and math.Max do: the
// infinity limit wins over every number and NaN, NaN over every other number,
// and combine makes the zero of two equal operands.
func (m *Machine) extreme(op ssa.Operation, row, combine func(dst, src asm.Reg) asm.Instruction, limit float64) {
	x, y, dst := m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Reg(op.Results[0])
	nan, equal, done := m.Label(), m.Label(), m.Label()
	m.Emit(target.UCOMIF(x, y))
	m.bc(target.CondP, nan)
	m.mov(dst, x)
	m.bc(target.CondE, equal)
	m.Emit(row(dst, y))
	m.b(done)
	m.Bind(equal)
	m.Emit(combine(dst, y))
	m.b(done)

	m.Bind(nan)
	bits, infinity := m.vreg(), m.vreg()
	m.Const(infinity, math.Float64bits(limit))
	m.Emit(target.MOVF(dst, infinity))
	for _, v := range []asm.VReg{x, y} {
		m.Emit(target.MOVF(bits, v))
		m.bcmp(target.CondE, bits, infinity, done)
	}
	m.Const(dst, uint64(types.BoxedNaN))
	m.Bind(done)
}

// round rounds the operand of op to the nearest integer, ties to even: adding
// to a magnitude the least number without a fraction bit drops its fraction,
// and subtracting it again leaves the rest. The magnitudes from there up, which
// have no fraction, and NaN, whose payload an addition makes quiet, stay.
func (m *Machine) round(op ssa.Operation) rounding {
	x, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	width, whole := x.Width(), 0x1p52
	if width == asm.Width32 {
		whole = 0x1p23
	}
	r := rounding{x: x, dst: dst, sign: m.fvreg(width), mag: m.fvreg(width), mask: m.fvreg(width), done: m.Label()}
	fraction, limit := m.Label(), m.float(width, whole)
	m.Const(r.mask, signBit(width))
	m.mov(r.sign, r.mask)
	m.mov(r.mag, r.mask)
	m.Emit(target.ANDPS(r.sign, x), target.ANDNPS(r.mag, x), target.UCOMIF(limit, r.mag))
	m.bc(target.CondA, fraction)
	m.mov(dst, x)
	m.Emit(target.ADDF(dst, m.float(width, 0)))
	m.b(r.done)

	m.Bind(fraction)
	m.mov(dst, r.mag)
	m.Emit(target.ADDF(dst, limit), target.SUBF(dst, limit), target.ORPS(dst, r.sign))
	return r
}

// stepDown subtracts one from the integer r when it is greater than x.
func (m *Machine) stepDown(r, x asm.VReg) {
	done := m.Label()
	m.Emit(target.UCOMIF(r, x))
	m.bc(target.CondBE, done)
	m.Emit(target.SUBF(r, m.float(r.Width(), 1)))
	m.Bind(done)
}

// float is a fresh float register that holds f.
func (m *Machine) float(width asm.RegWidth, f float64) asm.VReg {
	r, bits := m.fvreg(width), math.Float64bits(f)
	if width == asm.Width32 {
		bits = uint64(math.Float32bits(float32(f)))
	}
	m.Const(r, bits)
	return r
}

// lane is the constant bits as an operand of an integer instruction of width.
func (m *Machine) lane(width asm.RegWidth, bits uint64) asm.Operand {
	if width == asm.Width32 {
		return asm.Imm(uint32(bits))
	}
	return m.word(bits)
}

// converts reports whether field converts a value of kind from into a field of
// kind to: the same kind, or one narrow kind into another.
func converts(from, to types.Kind) bool {
	narrow := func(k types.Kind) bool { return k == types.KindI1 || k == types.KindI8 || k == types.KindI32 }
	return from == to || narrow(from) && narrow(to)
}

// signBit is the sign bit of a number of width.
func signBit(width asm.RegWidth) uint64 {
	return 1 << (width - 1)
}

// register is register-convention register i, 0 or 1.
func register(i int) asm.PReg {
	if i == 1 {
		return target.RDI
	}
	return target.RSI
}

// narrow is the integer register reg at width.
func narrow(reg asm.PReg, width asm.RegWidth) asm.PReg {
	return asm.NewPReg(reg.ID(), asm.RegTypeInt, width)
}

// past is the memory offset bytes past p.
func past(p asm.Mem, offset uintptr) asm.Mem {
	p.Offset += int64(offset)
	return p
}

// lookup returns the unit of op, nil when it has none.
func lookup(op ssa.Operation) unit {
	switch op.Op {
	case ssa.OpExec:
		return execs[op.Code]
	case ssa.OpCall:
		return calls[op.Shape.Form]
	}
	if int(op.Op) < len(units) {
		return units[op.Op]
	}
	return nil
}
