package arm64

import (
	"math"
	"math/bits"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/jit/object"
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
// and the offset in the object of the declared type it carries, -1 when the
// itab alone fixes it.
type repr struct {
	itab uintptr
	typ  int16
}

// bin is a type's bin of default objects (Context.Bins): at offset at of entry,
// n boxed refs at refs, each with count 1 and native code's alone to take, so
// neither a count nor a Go pointer is written. The interpreter makes the object
// of an empty bin, and fills it.
type bin struct {
	entry, n, refs asm.VReg
	at             int
	empty, resume  asm.Label
}

// integer and float map a condition to the flags test that decides it. A float
// condition absent from float has no lowering: the unordered ones exist so
// every condition has an inverse, and no opcode compares by them.
var (
	integer = map[ssa.Cond]uint8{
		ssa.CondEQ: target.CondEQ, ssa.CondNE: target.CondNE,
		ssa.CondSLT: target.CondLT, ssa.CondSLE: target.CondLE, ssa.CondSGT: target.CondGT, ssa.CondSGE: target.CondGE,
		ssa.CondULT: target.CondCC, ssa.CondULE: target.CondLS, ssa.CondUGT: target.CondHI, ssa.CondUGE: target.CondCS,
	}
	float = map[ssa.Cond]uint8{
		ssa.CondOEQ: target.CondEQ, ssa.CondUNE: target.CondNE,
		ssa.CondOLT: target.CondMI, ssa.CondOLE: target.CondLS, ssa.CondOGT: target.CondGT, ssa.CondOGE: target.CondGE,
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

		ssa.OpIntAdd:     (*Machine).intAdd,
		ssa.OpIntSub:     (*Machine).intSub,
		ssa.OpIntMul:     binary(target.MUL),
		ssa.OpIntSDiv:    quotient(target.SDIV),
		ssa.OpIntUDiv:    quotient(target.UDIV),
		ssa.OpIntSRem:    remainder(target.SDIV),
		ssa.OpIntURem:    remainder(target.UDIV),
		ssa.OpIntAnd:     binary(target.AND),
		ssa.OpIntOr:      binary(target.ORR),
		ssa.OpIntXor:     binary(target.EOR),
		ssa.OpIntShl:     binary(target.LSL),
		ssa.OpIntAShr:    binary(target.ASR),
		ssa.OpIntLShr:    binary(target.LSR),
		ssa.OpIntRotl:    (*Machine).intRotl,
		ssa.OpIntRotr:    binary(target.ROR),
		ssa.OpIntClz:     unary(target.CLZ),
		ssa.OpIntCtz:     (*Machine).intCtz,
		ssa.OpIntPopcnt:  (*Machine).intPopcnt,
		ssa.OpIntSExt8:   unary(target.SXTB),
		ssa.OpIntSExt16:  unary(target.SXTH),
		ssa.OpIntSExt32:  unary(target.SXTW),
		ssa.OpIntCmp:     (*Machine).intCmp,
		ssa.OpIntSExt:    unary(target.SXTW),
		ssa.OpIntZExt:    unary(target.UXTW),
		ssa.OpIntWrap:    unary(target.MOVW),
		ssa.OpIntSIToFP:  unary(target.SCVTF),
		ssa.OpIntUIToFP:  unary(target.UCVTF),
		ssa.OpIntBitcast: (*Machine).intBitcast,
		ssa.OpIntSAddOvf: overflow(target.ADDS, target.CondVS),
		ssa.OpIntSSubOvf: overflow(target.SUBS, target.CondVS),
		ssa.OpIntSMulOvf: (*Machine).intSMulOvf,
		ssa.OpIntUAddOvf: overflow(target.ADDS, target.CondCS),
		ssa.OpIntUSubOvf: overflow(target.SUBS, target.CondCC),
		ssa.OpIntUMulOvf: (*Machine).intUMulOvf,

		ssa.OpFloatAdd:       binary(target.FADD),
		ssa.OpFloatSub:       binary(target.FSUB),
		ssa.OpFloatMul:       binary(target.FMUL),
		ssa.OpFloatDiv:       (*Machine).floatDiv,
		ssa.OpFloatMin:       (*Machine).floatMin,
		ssa.OpFloatMax:       (*Machine).floatMax,
		ssa.OpFloatCopysign:  (*Machine).floatCopysign,
		ssa.OpFloatNeg:       (*Machine).floatNeg,
		ssa.OpFloatAbs:       unary(target.FABS),
		ssa.OpFloatSqrt:      unary(target.FSQRT),
		ssa.OpFloatCeil:      unary(target.FRINTP),
		ssa.OpFloatFloor:     unary(target.FRINTM),
		ssa.OpFloatTrunc:     unary(target.FRINTZ),
		ssa.OpFloatNearest:   unary(target.FRINTN),
		ssa.OpFloatCmp:       (*Machine).floatCmp,
		ssa.OpFloatFPExt:     unary(target.FCVT),
		ssa.OpFloatFPTrunc:   (*Machine).floatFPTrunc,
		ssa.OpFloatFPToSISat: unary(target.FCVTZS),
		ssa.OpFloatFPToUISat: unary(target.FCVTZU),
		ssa.OpFloatBitcast:   unary(target.FMOV),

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

// Move copies the bits of src into dst, zero-extending those of a float
// narrower than the integer register dst.
func (m *Machine) Move(dst, src asm.VReg) {
	switch {
	case dst.Type() == asm.RegTypeInt && src.Type() == asm.RegTypeFloat && dst.Width() != src.Width():
		m.fmov(target.W16, src)
		m.mov(dst, target.X16)
	case dst.Type() == asm.RegTypeFloat || src.Type() == asm.RegTypeFloat:
		m.fmov(dst, src)
	default:
		m.mov(dst, src)
	}
}

// Const loads word into dst, by dst's register bank.
func (m *Machine) Const(dst asm.VReg, word uint64) {
	if dst.Type() != asm.RegTypeFloat {
		m.ldi(dst, word)
		return
	}
	if dst.Width() == asm.Width32 {
		m.ldi(target.X16, uint64(uint32(word)))
		m.fmov(dst, target.W16)
		return
	}
	m.ldi(target.X16, word)
	m.fmov(dst, target.X16)
}

// Fits reports whether the callee frame of c is within an immediate offset of
// this one's, and has the interpreter perform the call when it is not.
func (m *Machine) Fits(c compile.Call) bool {
	if 8*c.End > imm12 {
		m.Serve()
		return false
	}
	return true
}

// Pass writes the arguments of c, boxed, to the slots of the callee frame.
func (m *Machine) Pass(c compile.Call) {
	var made []int
	for i, v := range c.Args {
		m.str(m.box(v, made...), target.X25, uintptr((c.Base+i)*8))
		if m.Type(v) == ssa.TypeI64 {
			made = append(made, c.Base+i)
		}
	}
}

// Room leaves c to the interpreter unless the callee's frame and record fit
// below Context.Top and Context.Edge, and spends one unit of the budget.
func (m *Machine) Room(c compile.Call, safepoint, resume asm.Label) {
	m.Emit(
		target.ADDI(target.X16, target.X25, uint16(8*c.End)),
		target.LDR(target.X17, Ctx, int16(jit.OffsetTop)),
		target.CMP(target.X16, target.X17),
		target.BCondLabel(target.CondHI, c.Stub),
		target.LDR(target.X17, Ctx, int16(jit.OffsetEdge)),
		target.CMP(target.X27, target.X17),
		target.BCondLabel(target.CondCS, c.Stub),
	)
	m.Budget(safepoint, 1)
	m.Bind(resume)
}

// Transfer calls the native code of c, this function's own when code is zero, at
// the callee's frame.
func (m *Machine) Transfer(c compile.Call, code asm.VReg) {
	m.Shift(c.Base)
	m.arguments(c)
	if code == (asm.VReg{}) {
		m.Emit(target.BLLabel(m.entry))
	} else {
		m.Emit(target.BLR(code))
	}
	m.Bind(c.Return)
	// A suspension that may unwind through the call finds its pad at the
	// return address.
	if c.Point != nil {
		m.Emit(target.MARK(c.Point.Pad))
	}
	m.liveThrough(c)
	m.Shift(-c.Base)
}

// Native loads the callee's entry from Context.Natives, and leaves c to the
// interpreter when it has none.
func (m *Machine) Native(c compile.Call) asm.VReg {
	code := m.vreg()
	m.ldr(code, Ctx, jit.OffsetNatives)
	m.ldi(target.X16, uint64(c.Callee))
	m.Emit(target.LDRR(code, code, target.X16), target.CBZLabel(code, c.Stub))
	return code
}

// Take moves register-convention register i to v, by v's type and width.
func (m *Machine) Take(v asm.Reg, i int) {
	reg := register(i)
	switch {
	case v.Type() == asm.RegTypeFloat:
		m.fmov(v, reg)
	case v.Width() == asm.Width32:
		m.Emit(target.MOVW(v, reg))
	default:
		m.mov(v, reg)
	}
}

// Element loads the element of kind elem at at.
func (m *Machine) Element(at object.Address, elem types.Kind, dst asm.Reg) {
	switch {
	case elem == types.KindI8:
		m.Emit(row(at, target.LDRSB, target.LDRSBR, dst))
	case jit.Stride(elem) == 1:
		m.Emit(row(at, target.LDRB, target.LDRBR, dst))
	default:
		m.Load(dst, at)
	}
}

// quotient is the unit of a division by div, which traps on zero.
func quotient(div func(dst, x, y asm.Reg) asm.Instruction) unit {
	return func(m *Machine, op ssa.Operation) {
		x, y := m.Reg(op.Args[0]), m.Reg(op.Args[1])
		m.cbz(y, m.Deopt(jit.ClassTrap))
		m.Emit(div(m.Reg(op.Results[0]), x, y))
	}
}

// remainder is the unit of the remainder of a division by div, which traps on
// zero: x - x/y*y.
func remainder(div func(dst, x, y asm.Reg) asm.Instruction) unit {
	return func(m *Machine, op ssa.Operation) {
		x, y, dst := m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Reg(op.Results[0])
		m.cbz(y, m.Deopt(jit.ClassTrap))
		q := scratch(dst.Width())
		m.Emit(div(q, x, y), target.MSUB(dst, q, y, x))
	}
}

// unary is the unit of an operation one instruction performs.
func unary(row func(dst, x asm.Reg) asm.Instruction) unit {
	return func(m *Machine, op ssa.Operation) {
		m.Emit(row(m.Reg(op.Results[0]), m.Reg(op.Args[0])))
	}
}

// overflow is the unit of an addition or subtraction by row whose exact result
// does not fit the lane when cond holds: the wrapped result, and an i1.
func overflow(row func(dst, x, y asm.Reg) asm.Instruction, cond uint8) unit {
	return func(m *Machine, op ssa.Operation) {
		x, y := m.Reg(op.Args[0]), m.Reg(op.Args[1])
		m.Emit(row(m.Reg(op.Results[0]), x, y), target.CSET(m.Reg(op.Results[1]), cond))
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
	base := m.fields(m.objects.Container(m.Reg(op.Results[0])))
	for i, f := range record.Fields {
		m.initField(base, i, f.Kind, op.Args[i])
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
	if len(values) > imm12 {
		m.Serve()
		return
	}
	for _, v := range values {
		kind := m.Type(v).Kind()
		if shape.Elem == types.KindRef && kind == types.KindI64 || shape.Elem != types.KindRef && !converts(kind, shape.Elem) {
			m.Serve()
			return
		}
	}

	full, resume := m.Bridge()
	ref := m.Reg(op.Args[0])
	header := m.objects.Container(ref)
	m.objects.Elems(header, shape.Elem)
	grown, ln := m.grow(header, len(values), full)
	shift := uint8(bits.TrailingZeros(uint(jit.Stride(shape.Elem))))
	ptr := m.vreg()
	m.ldr(ptr, header, 0)
	next := m.offset(ptr, ln, shift)
	for i, v := range values {
		m.append(object.Address{Base: next, Offset: uintptr(i << shift)}, shape.Elem, v)
	}
	m.str(grown, header, jit.OffsetSliceLen)
	m.Retain(ref)
	m.Move(m.Reg(op.Results[0]), ref)
	m.Bind(resume)
}

// load unboxes a slot: a narrow or f32 payload is the slot's low 32 bits,
// f64 and ref are the whole word. An i64 slot holds the word unchecked; its
// kind guard unboxes it.
func (m *Machine) load(op ssa.Operation) {
	base, at, ok := m.base(op.Slot)
	if !ok {
		m.Serve()
		return
	}
	m.ldr(m.Reg(op.Results[0]), base, at)
}

// store overwrites a slot, releasing its old reference when its declared
// representation is boxed.
func (m *Machine) store(op ssa.Operation) {
	base, at, ok := m.base(op.Slot)
	if !ok {
		m.Serve()
		return
	}

	word := m.box(op.Args[0])
	if k := m.Slot(op.Slot); k == ssa.TypeRef || k == ssa.TypeI64 {
		word = m.hold(word)
		m.objects.DropAt(object.At(base, at))
	}
	m.str(word, base, at)
}

// guardKind lowers guard.kind: a raw i64 slot word unboxes as stack-code borrowI64
// does, deopting a ref to any other object; a boxed ref word must hold the
// result's scalar kind inline, and deopts otherwise. A heap cell has an
// identity a value read once would lose. X16 and X17 are scratch.
func (m *Machine) guardKind(op ssa.Operation) {
	src, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	if m.Type(op.Args[0]) != ssa.TypeRef {
		m.BorrowI64(src, dst, m.Deopt(jit.ClassDeopt))
		return
	}
	k := m.Type(op.Results[0]).Kind()
	if _, ok := jit.Cells[k]; !ok {
		m.Serve()
		return
	}
	hit := m.Label()
	m.inline(src, k, hit)
	m.Jump(m.Deopt(jit.ClassDeopt))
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
		m.ExpectRef(ref, m.Deopt(jit.ClassDeopt))
	}
	addr := m.Heap(ref)
	m.Expect(addr, expected, m.Deopt(jit.ClassDeopt))
	switch {
	case op.Shape.Form == ssa.FormStruct && op.Shape.Type != 0:
		m.guardStruct(addr, op.Shape)
	case op.Shape.Form == ssa.FormMap:
		m.objects.GuardMap(addr, op.Shape)
	case op.Shape.Form == ssa.FormClosure:
		m.guardClosure(addr, op.Shape)
	}
	m.Move(m.Reg(op.Results[0]), ref)
	m.guards[op.Results[0]] = op.Shape
}

// guardBounds lowers guard.bounds: it deopts unless the limit is at most the
// length, signed.
func (m *Machine) guardBounds(op ssa.Operation) {
	m.bcmp(target.CondGT, m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Deopt(jit.ClassDeopt))
}

// guardValue lowers guard.value: Args[0] must equal the admitted word Args[1],
// or the guard deopts. Result is Args[0]'s own word.
func (m *Machine) guardValue(op ssa.Operation) {
	got, want := m.Reg(op.Args[0]), m.Reg(op.Args[1])
	m.bcmp(target.CondNE, got, want, m.Deopt(jit.ClassDeopt))
	m.Move(m.Reg(op.Results[0]), got)
}

func (m *Machine) refRetain(op ssa.Operation) {
	m.Retain(m.Reg(op.Args[0]))
}

func (m *Machine) refRelease(op ssa.Operation) {
	m.Drop(m.Reg(op.Args[0]))
}

// arrayView loads a guarded array's element pointer and length for the array
// ops naming op's result, which is the same reference.
func (m *Machine) arrayView(op ssa.Operation) {
	if a, ok := m.elements(op); ok {
		m.Move(m.Reg(op.Results[0]), m.Reg(op.Args[0]))
		m.views[op.Results[0]] = a
	}
}

// arrayBound records op's index as proven within the view op names, for the
// array ops indexed by op's result: it emits no rows, and nothing else reads
// the result's register.
func (m *Machine) arrayBound(op ssa.Operation) {
	if _, ok := m.views[op.Args[1]]; !ok {
		m.Serve()
		return
	}
	m.bounds[op.Results[0]] = bound{view: op.Args[1], index: m.Reg(op.Args[0])}
}

// refBox boxes a scalar into an owned reference.
func (m *Machine) refBox(op ssa.Operation) {
	m.mov(m.Reg(op.Results[0]), m.box(op.Args[0]))
}

// choose is the select operation: the first operand when the third is not zero,
// else the second.
func (m *Machine) choose(op ssa.Operation) {
	yes, no, dst := m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Reg(op.Results[0])
	m.Emit(target.CMPI(m.Reg(op.Args[2]), 0))
	if dst.Type() == asm.RegTypeFloat {
		m.Emit(target.FCSEL(dst, yes, no, target.CondNE))
		return
	}
	m.Emit(target.CSEL(dst, yes, no, target.CondNE))
}

// callKnown calls a callee whose function is known: a constant one, or one a
// guard proved. A closure reads its upvals through Context.Upvals.
func (m *Machine) callKnown(op ssa.Operation) {
	c, ok := m.Call(op)
	if !ok || !m.Fits(c) {
		return
	}
	safepoint, resume := m.Safepoint()
	m.Pass(c)
	// This function's own entry is a label: the register stays zero.
	var code asm.VReg
	if c.Callee != m.fn.Address || m.fn.OSR {
		code = m.Native(c)
	}
	m.Room(c, safepoint, resume)
	if op.Shape.Captures > 0 {
		upvals := m.objects.Container(m.Reg(c.Target))
		m.ldr(upvals, upvals, jit.OffsetClosureUpvals)
		m.str(upvals, Ctx, jit.OffsetUpvals)
	}
	m.Transfer(c, code)
	m.returned(c)
	m.objects.Unwinding(c)
}

// callAny has the interpreter call a callee known by its signature alone.
func (m *Machine) callAny(op ssa.Operation) {
	c, ok := m.Call(op)
	if !ok || !m.Fits(c) {
		return
	}
	m.Pass(c)
	m.Jump(c.Stub)
	m.join(c)
}

// intAdd adds; a small constant, which either operand may be, is an immediate.
func (m *Machine) intAdd(op ssa.Operation) {
	x, y := op.Args[0], op.Args[1]
	if _, ok := m.immediate(y); !ok {
		if _, ok := m.immediate(x); ok {
			x, y = y, x
		}
	}
	if n, ok := m.immediate(y); ok {
		m.Add(m.Reg(op.Results[0]), m.Reg(x), asm.Imm(n))
		return
	}
	binary(target.ADD)(m, op)
}

// intSub subtracts; a small constant subtrahend is an immediate.
func (m *Machine) intSub(op ssa.Operation) {
	if n, ok := m.immediate(op.Args[1]); ok {
		m.Add(m.Reg(op.Results[0]), m.Reg(op.Args[0]), asm.Imm(-n))
		return
	}
	binary(target.SUB)(m, op)
}

// binary is unary for two operands.
func binary(row func(dst, x, y asm.Reg) asm.Instruction) unit {
	return func(m *Machine, op ssa.Operation) {
		x, y := m.Reg(op.Args[0]), m.Reg(op.Args[1])
		m.Emit(row(m.Reg(op.Results[0]), x, y))
	}
}

// intRotl rotates left by negating the count and reusing RORV: ARM64 has no
// left-rotate register form, and RORV's right rotate by -k is a left
// rotate by k mod width, matching bits.RotateLeft's own negation rule.
func (m *Machine) intRotl(op ssa.Operation) {
	x, y, dst := m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Reg(op.Results[0])
	t := m.Temp(asm.RegTypeInt, dst.Width())
	m.Emit(target.NEG(t, y), target.ROR(dst, x, t))
}

// intCtz counts trailing zeros as RBIT then CLZ: bit-reversal turns the
// trailing run into a leading one, matching bits.TrailingZeros for every
// input including zero (RBIT(0)=0, CLZ(0)=width).
func (m *Machine) intCtz(op ssa.Operation) {
	x, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	t := m.Temp(asm.RegTypeInt, dst.Width())
	m.Emit(target.RBIT(t, x), target.CLZ(dst, t))
}

// intPopcnt counts set bits via the SIMD byte-wise CNT, summed by ADDV and
// moved back through the general registers: ARM64 has no scalar popcount.
func (m *Machine) intPopcnt(op ssa.Operation) {
	x, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	v, c, sum := m.Temp(asm.RegTypeFloat, dst.Width()), m.Temp(asm.RegTypeFloat, dst.Width()), m.Temp(asm.RegTypeFloat, dst.Width())
	m.Emit(target.FMOV(v, x), target.CNT(c, v), target.ADDV(sum, c), target.FMOV(dst, sum))
}

func (m *Machine) intCmp(op ssa.Operation) {
	m.compare(op.Args[0], op.Args[1], integer[op.Cond])
	m.set(op.Results[0], integer[op.Cond])
}

// intBitcast reads the bits of a float, those of types.BoxedNaN for a positive
// f64 NaN.
func (m *Machine) intBitcast(op ssa.Operation) {
	x, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	m.fmov(dst, x)
	if x.Width() == asm.Width64 {
		m.canonical(dst)
	}
}

// intSMulOvf compares the high half of the full product with the sign of the
// low half, in X16 and X17 so the operands survive a result that shares their
// register.
func (m *Machine) intSMulOvf(op ssa.Operation) {
	x, y, dst := m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Reg(op.Results[0])
	if x.Width() == asm.Width64 {
		m.Emit(target.SMULH(target.X16, x, y), target.MUL(dst, x, y), target.ASRI(target.X17, dst, 63), target.CMP(target.X16, target.X17))
	} else {
		m.Emit(target.SMULL(target.X16, x, y), target.SXTW(target.X17, target.W16), target.CMP(target.X16, target.X17), target.MOVW(dst, target.X16))
	}
	m.Emit(target.CSET(m.Reg(op.Results[1]), target.CondNE))
}

// intUMulOvf compares the high half of the full product with zero.
func (m *Machine) intUMulOvf(op ssa.Operation) {
	x, y, dst := m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Reg(op.Results[0])
	if x.Width() == asm.Width64 {
		m.Emit(target.UMULH(target.X16, x, y), target.MUL(dst, x, y), target.CMPI(target.X16, 0))
	} else {
		m.Emit(target.UMULL(target.X16, x, y), target.UXTW(target.X17, target.W16), target.CMP(target.X16, target.X17), target.MOVW(dst, target.X16))
	}
	m.Emit(target.CSET(m.Reg(op.Results[1]), target.CondNE))
}

// floatDiv traps on a zero divisor of either sign, as integer division does.
// NaN is no zero, and a constant divisor other than zero needs no test.
func (m *Machine) floatDiv(op ssa.Operation) {
	divisor := op.Args[1]
	if word, ok := m.Word(divisor); !ok || m.Type(divisor).Zero(word) {
		y := m.Reg(divisor)
		bits := scratch(y.Width())
		// Shifting the sign out leaves zero for 0 and -0 alone.
		m.Emit(target.FMOV(bits, y), target.LSLI(bits, bits, 1), target.CBZLabel(bits, m.Deopt(jit.ClassTrap)))
	}
	x, y := m.Reg(op.Args[0]), m.Reg(divisor)
	m.Emit(target.FDIV(m.Reg(op.Results[0]), x, y))
}

// scratch is X16 by width.
func scratch(width asm.RegWidth) asm.PReg {
	if width == asm.Width32 {
		return target.W16
	}
	return target.X16
}

func (m *Machine) floatMin(op ssa.Operation) {
	m.extreme(op, target.FMIN, math.Inf(-1))
}

func (m *Machine) floatMax(op ssa.Operation) {
	m.extreme(op, target.FMAX, math.Inf(1))
}

// floatCopysign combines x's magnitude with y's sign through the integer
// registers, the same bit trick math.Copysign uses, so it is exact for
// every input including NaN payloads.
func (m *Machine) floatCopysign(op ssa.Operation) {
	x, y, dst := m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Reg(op.Results[0])
	mag, sign := m.Temp(asm.RegTypeInt, dst.Width()), m.Temp(asm.RegTypeInt, dst.Width())
	low := uint64(math.MaxInt32)
	m.fmov(mag, x)
	if dst.Width() == asm.Width64 {
		low = math.MaxInt64
		m.canonical(mag)
	}
	m.withSign(dst, mag, sign, y, low)
}

// floatNeg flips the sign of an f32, or of an f64 whose positive NaN it first
// makes types.BoxedNaN, the NaN stack code negates.
func (m *Machine) floatNeg(op ssa.Operation) {
	x, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	if x.Width() != asm.Width64 {
		m.Emit(target.FNEG(dst, x))
		return
	}
	m.fmov(target.X16, x)
	m.canonical(target.X16)
	m.Emit(target.EORI(target.X16, target.X16, 1<<63), target.FMOV(dst, target.X16))
}

func (m *Machine) floatCmp(op ssa.Operation) {
	cond, ok := float[op.Cond]
	if !ok {
		m.Serve()
		return
	}
	x, y := m.Reg(op.Args[0]), m.Reg(op.Args[1])
	m.Emit(target.FCMP(x, y))
	m.set(op.Results[0], cond)
}

// floatFPTrunc narrows an f64 to an f32, the f32 of types.BoxedNaN for a
// positive NaN, whose payload FCVT would otherwise keep.
func (m *Machine) floatFPTrunc(op ssa.Operation) {
	x, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	m.Emit(target.FCVT(dst, x), target.FMOV(target.X16, x))
	m.ldi(target.X17, uint64(types.BoxedNaN)-1)
	m.Emit(target.CMP(target.X16, target.X17), target.FMOV(target.W16, dst))
	// 0x7FC00000 is FCVT of BoxedNaN: the quiet f32 NaN, none of its payload.
	m.ldi(target.X17, 0x7FC00000)
	m.Emit(target.CSEL(target.W16, target.W17, target.W16, target.CondGT), target.FMOV(dst, target.W16))
}

// refCmp compares a constant null by word, so that a branch may read the flags.
func (m *Machine) refCmp(op ssa.Operation) {
	for _, v := range op.Args {
		if word, ok := m.Word(v); ok && types.Boxed(word) == types.BoxedNull {
			cond := integer[op.Cond]
			m.compare(op.Args[0], op.Args[1], cond)
			m.set(op.Results[0], cond)
			return
		}
	}
	m.objects.Lower(op)
}

// refIsNull compares the whole boxed word with the null word, so a scalar
// word is never null; no container guard applies since it never dereferences
// the heap.
func (m *Machine) refIsNull(op ssa.Operation) {
	src, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	m.ldi(target.X16, uint64(types.BoxedNull))
	m.Emit(target.CMP(src, target.X16), target.CSET(dst, target.CondEQ))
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
		m.ldi(dst, 1)
		return
	case ssa.FormNone:
		m.castKind(src, op.Shape.Elem, miss)
	default:
		var ok bool
		if done, ok = m.cast(op, src, miss); !ok {
			return
		}
	}
	m.ldi(dst, 1)
	m.Jump(done)
	m.Bind(miss)
	m.ldi(dst, 0)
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
			m.BorrowI64(src, dst, m.Deopt(jit.ClassTrap))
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
		m.Jump(done)
		m.Bind(miss)
		m.Jump(m.Deopt(jit.ClassTrap))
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
		ptr[i], size[i] = m.objects.Text(m.Reg(op.Args[i]), m.Deopt(jit.ClassTrap))
	}
	m.strcmp(size, ptr, cond)
	m.set(op.Results[0], cond)
}

// stringLen loads a string's length, as stack-code STRING_LEN does: a slot
// holding anything else, null included, is the operation's own type
// mismatch, a trap. The W load of the length word is int32(len).
func (m *Machine) stringLen(op ssa.Operation) {
	addr := m.Heap(m.Reg(op.Args[0]))
	m.Expect(addr, jit.Itab(types.String("")), m.Deopt(jit.ClassTrap))
	data := m.objects.Data(addr)
	m.ldr(m.Reg(op.Results[0]), data, jit.OffsetStringLen)
}

// arrayNewDefault takes an array of the length operand from the bin of its
// size: the length itself below the last size, and the last size from there
// up. A bin holds arrays of one length, so any other length, a negative one
// included, which compares as huge, is the interpreter's.
func (m *Machine) arrayNewDefault(op ssa.Operation) {
	b := m.bin(op)
	length, held := m.sizeBin(b, op.Args[0])
	m.stock(b)
	m.ldr(held, b.entry, uintptr(b.at)+jit.OffsetBinLen)
	m.bcmp(target.CondNE, length, held, b.empty)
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
	m.Element(m.element(op, a), a.elem, dst)
	if a.elem == types.KindRef {
		m.Retain(dst)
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
	val := m.Reg(op.Args[2])
	at := m.element(op, a)
	switch {
	case a.elem == types.KindRef:
		m.objects.Replace(at, m.box(op.Args[2]))
	case a.elem == types.KindI1 && m.Type(op.Args[2]).Kind() != types.KindI1:
		bit := m.vreg()
		m.Truth(bit, val)
		m.put(at, a.elem, bit)
	default:
		m.put(at, a.elem, val)
	}
}

// arrayLen loads the element count of a guarded array.
func (m *Machine) arrayLen(op ssa.Operation) {
	a, ok := m.elements(op)
	if !ok {
		return
	}
	m.Emit(target.MOVW(m.Reg(op.Results[0]), a.ln))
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
	m.Element(m.fieldAt(op, jit.Stride(kind)), kind, dst)
	if kind == types.KindRef {
		m.Retain(dst)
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
	if op.Shape.Type != 0 && op.Shape.Type == m.guards[op.Args[0]].Type {
		m.fieldSet(op, op.Shape.Elem)
		return
	}
	m.setField(m.declaredAt(op, kind), op.Args[2], kind)
}

// grow is the length of the slice header at header with n more elements, and
// the length it has, branching to full when they pass its capacity.
func (m *Machine) grow(header asm.Reg, n int, full asm.Label) (grown, ln asm.VReg) {
	ln, capacity, grown := m.vreg(), m.vreg(), m.vreg()
	m.ldr(ln, header, jit.OffsetSliceLen)
	m.ldr(capacity, header, jit.OffsetSliceCap)
	m.Add(grown, ln, asm.Imm(n))
	m.bcmp(target.CondHI, grown, capacity, full)
	return grown, ln
}

// append stores v at at, an element of kind elem past the array's length.
func (m *Machine) append(at object.Address, elem types.Kind, v ssa.Value) {
	if elem == types.KindRef {
		word := m.dup(m.box(v))
		m.Retain(word)
		m.Store(at, word)
		return
	}
	m.put(at, elem, m.field(v, elem))
}

// put stores val at an element of kind elem, of its storage width.
func (m *Machine) put(at object.Address, elem types.Kind, val asm.Reg) {
	switch {
	case jit.Stride(elem) == 1:
		m.Emit(row(at, target.STRB, target.STRBR, val))
	// An integer register stores 8 bytes under STR, so a four-byte element
	// held in one takes STRW; a float register names its own width.
	case jit.Stride(elem) == 4 && val.Type() == asm.RegTypeInt:
		m.Emit(row(at, target.STRW, target.STRWR, val))
	default:
		m.Store(at, val)
	}
}

// elements is the guarded array op names: what its view loaded, or the span of
// its heap data word.
func (m *Machine) elements(op ssa.Operation) (array, bool) {
	if a, ok := m.views[op.Args[0]]; ok {
		return a, true
	}
	shape, ok := m.guards[op.Args[0]]
	if !ok || shape.Form != ssa.FormArray {
		m.Serve()
		return array{}, false
	}
	return m.span(m.objects.Container(m.Reg(op.Args[0])), shape.Elem), true
}

// element traps unless op's index is within a, and addresses its element:
// through the index's own 32-bit register, sign-extended, with no check for an
// index a bound proves within op's view; at an immediate offset for a constant
// index the 12-bit compare and scaled load fields both hold; else through the
// checked index register the access scales.
func (m *Machine) element(op ssa.Operation, a array) object.Address {
	v := op.Args[1]
	if b, ok := m.bounds[v]; ok && b.view == op.Args[0] {
		return object.Address{Base: a.ptr, Index: b.index}
	}
	if c, ok := m.Word(v); ok && int32(c) >= 0 && int32(c) <= imm12 {
		m.bcmpi(target.CondLS, a.ln, uint16(c), m.Deopt(jit.ClassTrap))
		return object.Address{Base: a.ptr, Offset: uintptr(int(c) * jit.Stride(a.elem))}
	}
	return object.Address{Base: a.ptr, Index: m.index(m.Reg(v), a.ln)}
}

// arguments moves each register-convention argument of c to its register, a
// scalar for a ref parameter as its boxed slot word.
func (m *Machine) arguments(c compile.Call) {
	for i, k := range c.Arguments {
		if k == types.KindRef && m.Type(c.Args[i]) != ssa.TypeRef {
			m.ldr(register(i), target.X25, uintptr(8*i))
			continue
		}
		m.give(i, m.Reg(c.Args[i]))
	}
}

// liveThrough keeps live what the call of c reads and writes: its argument
// registers, which stay live past a reload of its target, its result
// registers, and the registers of the state at its return address.
func (m *Machine) liveThrough(c compile.Call) {
	for i := range c.Arguments {
		m.use(register(i))
	}
	for i := range c.Registers {
		m.Emit(target.DEF(register(i)))
	}
	for _, u := range c.Live {
		m.use(u)
	}
}

// returned ends c once the callee returned: it releases an owned target and
// takes the results.
func (m *Machine) returned(c compile.Call) {
	if c.Owned {
		m.Drop(m.Reg(c.Target))
	}
	if len(c.Registers) == 0 {
		m.join(c)
		return
	}
	for i, v := range c.Results {
		m.Take(m.Reg(v), i)
	}
	m.Bind(c.Join)
}

// give moves v to register-convention register i, by v's type and width.
func (m *Machine) give(i int, v asm.Reg) {
	reg := register(i)
	switch {
	case v.Type() == asm.RegTypeFloat:
		m.fmov(reg, v)
	case v.Width() == asm.Width32:
		m.mov(asm.NewPReg(reg.ID(), asm.RegTypeInt, asm.Width32), v)
	default:
		m.mov(reg, v)
	}
}

// register is register-convention register i, 0 or 1.
func register(i int) asm.PReg {
	if i == 1 {
		return target.X1
	}
	return target.X0
}

// join is where the interpreter resumes a call whose results are in the slots
// of the callee frame, and loads them.
func (m *Machine) join(c compile.Call) {
	m.Bind(c.Join)
	for i, v := range c.Results {
		m.ldr(m.Reg(v), target.X25, uintptr(8*(c.Base+i)))
	}
}

// guardStruct deopts unless the struct at heap slot addr is of shape.Type.
func (m *Machine) guardStruct(addr asm.VReg, shape ssa.Shape) {
	m.ldr(target.X16, addr, jit.OffsetData)
	m.ldr(target.X16, target.X16, jit.OffsetStructTyp)
	m.bnei(uint64(shape.Type), m.Deopt(jit.ClassDeopt))
}

// guardClosure deopts unless the *types.Closure at heap slot addr calls
// shape.Function, has type shape.Type, and holds at least shape.Captures
// upvals.
func (m *Machine) guardClosure(addr asm.VReg, shape ssa.Shape) {
	data := m.objects.Data(addr)
	m.Emit(target.LDR(target.W16, data, int16(jit.OffsetClosureFn)))
	m.bnei(uint64(shape.Function), m.Deopt(jit.ClassDeopt))
	m.ldr(target.X16, data, jit.OffsetClosureTyp)
	m.bnei(uint64(shape.Type), m.Deopt(jit.ClassDeopt))
	if shape.Captures == 0 {
		return
	}
	m.ldr(target.X16, data, jit.OffsetClosureUpvals+jit.OffsetSliceLen)
	if shape.Captures <= imm12 {
		m.Emit(target.CMPI(target.X16, uint16(shape.Captures)))
	} else {
		m.ldi(target.X17, uint64(shape.Captures))
		m.Emit(target.CMP(target.X16, target.X17))
	}
	m.bc(target.CondCC, m.Deopt(jit.ClassDeopt))
}

// span is the array whose heap data word is header: a boxed slice header for a
// scalar Kind's TypedArray[T], or the Elems header embedded in *types.Array for
// KindRef, which it moves header to.
func (m *Machine) span(header asm.VReg, elem types.Kind) array {
	m.objects.Elems(header, elem)
	a := array{ptr: m.vreg(), ln: m.vreg(), elem: elem}
	m.ldr(a.ptr, header, 0)
	m.ldr(a.ln, header, jit.OffsetSliceLen)
	return a
}

// compare sets the flags for integers or words x and y, which cond will read;
// a small constant y is an immediate.
func (m *Machine) compare(x, y ssa.Value, cond uint8) {
	if n, ok := m.immediate(y); ok && (n >= 0 || signed(cond)) {
		m.cmp(m.Reg(x), asm.Imm(n), cond)
		return
	}
	m.cmp(m.Reg(x), m.Reg(y), cond)
}

// cmp sets the flags for x and y, which cond will read. X16 is scratch.
func (m *Machine) cmp(x asm.Reg, y asm.Operand, cond uint8) {
	n, ok := y.(asm.Imm)
	switch {
	case !ok:
		m.Emit(target.CMP(x, y.(asm.Reg)))
	case n >= 0 && n <= imm12:
		m.Emit(target.CMPI(x, uint16(n)))
	case n < 0 && n >= -imm12 && signed(cond):
		// CMN x, c leaves the flags of x - (-c) but its carry, which only an
		// unsigned condition reads.
		m.Emit(target.CMNI(x, uint16(-n)))
	default:
		m.ldi(target.X16, uint64(n))
		m.Emit(target.CMP(x, target.X16))
	}
}

// signed reports whether cond reads no carry flag, so CMN stands for CMP.
func signed(cond uint8) bool {
	switch cond {
	case target.CondEQ, target.CondNE, target.CondLT, target.CondGT, target.CondLE, target.CondGE:
		return true
	}
	return false
}

// set materializes cond into v's register, unless v is fused into the
// branch right after it: then the flags carry cond to Branch.
func (m *Machine) set(v ssa.Value, cond uint8) {
	if m.Fuse(v) {
		m.flag, m.cond = v, cond
		return
	}
	m.Emit(target.CSET(m.Reg(v), cond))
}

// withSign is the bits of mag under low with the sign of y above them, in dst.
func (m *Machine) withSign(dst, mag, sign, y asm.Reg, low uint64) {
	m.Emit(
		target.FMOV(sign, y),
		target.ANDI(mag, mag, low), target.ANDI(sign, sign, low+1), target.ORR(mag, mag, sign),
		target.FMOV(dst, mag),
	)
}

// immediate reports the integer constant v as a signed number when its
// magnitude fits one imm12 field.
func (m *Machine) immediate(v ssa.Value) (int64, bool) {
	word, ok := m.Word(v)
	n := int64(word)
	if m.Type(v).Lane() == ssa.TypeI32 {
		n = int64(int32(word))
	}
	return n, ok && n >= -imm12 && n <= imm12
}

// castable reports whether op tests a boxed word against a type native code knows,
// and has the interpreter perform it when not.
func (m *Machine) castable(op ssa.Operation) bool {
	if m.Type(op.Args[0]) != ssa.TypeRef || op.Shape.Form == ssa.FormNone && jit.Cells[op.Shape.Elem] == 0 {
		m.Serve()
		return false
	}
	return true
}

// cast falls through when src, the operand of op, casts to its reference type. A word
// that is no reference misses, since no scalar casts to a reference type but
// any; a reference whose itab and declared type are the type's own hits; a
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
	m.ExpectRef(src, miss)
	addr := m.Heap(src)
	m.ldr(target.X16, addr, 0)
	for _, kind := range list {
		next := m.Label()
		m.bnei(uint64(kind.itab), next)
		if kind.typ < 0 {
			m.Jump(hit)
		} else {
			m.Emit(target.LDR(target.X16, addr, int16(jit.OffsetData)), target.LDR(target.X16, target.X16, kind.typ))
			m.ldi(target.X17, uint64(op.Shape.Type))
			m.Emit(target.CMP(target.X16, target.X17), target.BCondLabel(target.CondEQ, hit), target.BLabel(slow))
		}
		m.Bind(next)
	}
	m.Jump(slow)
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
		return []repr{{compile.Itab(shape), int16(jit.OffsetStructTyp)}}, false
	case ssa.FormMap:
		return []repr{{compile.Itab(shape), int16(jit.OffsetMapTyp)}}, false
	case ssa.FormSignature:
		return []repr{
			{jit.Itab((*types.Function)(nil)), int16(jit.OffsetFunctionTyp)},
			{jit.Itab((*types.Closure)(nil)), int16(jit.OffsetClosureTyp)},
		}, false
	case ssa.FormArray:
		if shape.Elem != types.KindRef && shape.Elem != types.KindAny {
			return []repr{{compile.Itab(shape), -1}}, false
		}
		return []repr{{jit.Itab((*types.Array)(nil)), int16(jit.OffsetArrayTyp)}}, false
	case ssa.FormString:
		return []repr{{jit.Itab(types.String("")), -1}}, true
	case ssa.FormError:
		return []repr{{jit.Itab((*types.Error)(nil)), -1}}, true
	}
	return nil, false
}

// unbox unboxes into dst the i1, i8, i32, f32, or f64 of kind k that kind
// admitted in src: an inline payload is the low 32 bits of a narrow or f32
// word and the whole word of an f64, as types.Boxed.Word reads it; a heap
// cell's data word points at the Go value, loaded at its own width. X16 is
// scratch.
func (m *Machine) unbox(src, dst asm.Reg, k types.Kind) {
	inline, done := m.Label(), m.Label()
	m.ExpectRef(src, inline)
	heap := m.Heap(src)
	m.ldr(target.X16, heap, jit.OffsetData)
	switch k {
	case types.KindI1:
		m.Emit(target.LDRB(dst, target.X16, 0))
	case types.KindI8:
		m.Emit(target.LDRSB(dst, target.X16, 0))
	default:
		m.ldr(dst, target.X16, 0)
	}
	m.Jump(done)

	m.Bind(inline)
	m.unboxInline(dst, src, k)
	m.Bind(done)
}

// unboxInline unboxes into dst the scalar of kind k the boxed word src holds
// inline.
func (m *Machine) unboxInline(dst, src asm.Reg, k types.Kind) {
	switch k {
	case types.KindI64:
		m.Emit(target.SBFX(dst, src, 0, types.VBits))
	case types.KindF64:
		m.fmov(dst, src)
	case types.KindF32:
		m.Emit(target.UXTW(target.W16, src), target.FMOV(dst, target.W16))
	default:
		m.Emit(target.UXTW(dst, src))
	}
}

// castKind falls through when the boxed word src is of scalar kind k as stack-code
// ref.test decides it, and branches to miss otherwise: the word holds k
// inline, as types.Boxed.Kind reads it, or refers to a heap cell of k. X16
// and X17 are scratch.
func (m *Machine) castKind(src asm.Reg, k types.Kind, miss asm.Label) {
	hit := m.Label()
	m.inline(src, k, hit)
	m.bnei(types.Mark(types.KindRef)>>types.VBits, miss)
	heap := m.Heap(src)
	m.Expect(heap, jit.Cells[k], miss)
	m.Bind(hit)
}

// inline branches to hit when the boxed word src holds scalar kind k inline, as
// types.Boxed.Kind reads it, and falls through with the word's tag in X16
// otherwise. X16 and X17 are scratch.
func (m *Machine) inline(src asm.Reg, k types.Kind, hit asm.Label) {
	m.Emit(target.LSRI(target.X16, src, types.VBits))
	if k == types.KindF64 {
		// Tops 0x3FF9..0x3FFF are the seven tagged positive NaNs; every
		// other word, BoxedNaN and the infinities included, is an f64.
		m.ldi(target.X17, types.Mark(types.KindF32)>>types.VBits)
		m.Emit(target.SUB(target.X16, target.X16, target.X17), target.CMPI(target.X16, 6), target.BCondLabel(target.CondHI, hit))
		m.Emit(target.ADD(target.X16, target.X16, target.X17))
		return
	}
	m.ldi(target.X17, types.Mark(k)>>types.VBits)
	m.bcmp(target.CondEQ, target.X16, target.X17, hit)
}

// extreme sets the result of op by row, which yields NaN when either operand is
// one, as stack code does by the Go builtin for a single. For a double it is
// package math's: the infinity limit wins over a NaN.
func (m *Machine) extreme(op ssa.Operation, row func(dst, x, y asm.Reg) asm.Instruction, limit float64) {
	x, y, dst := m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Reg(op.Results[0])
	m.Emit(row(dst, x, y))
	if dst.Width() != asm.Width64 {
		return
	}
	done := m.Label()
	m.Emit(target.FCMP(dst, dst))
	m.bc(target.CondVC, done)
	m.ldi(target.X16, math.Float64bits(limit))
	for _, v := range []asm.VReg{x, y} {
		m.fmov(target.X17, v)
		m.Emit(target.CMP(target.X17, target.X16), target.FCSEL(dst, v, dst, target.CondEQ))
	}
	m.Bind(done)
}

// strcmp compares the strings of data pointers ptr and sizes size, which it
// advances ptr through: it leaves the flags of the first differing word or
// byte, else of the sizes, for cond to read unsigned. A shared data pointer skips
// the bytes, and an equality relation leaves early on unequal sizes. Otherwise
// a word loop compares 8 bytes while that many of the shorter size remain, and
// a byte loop the tail. It only loads.
func (m *Machine) strcmp(size, ptr [2]asm.VReg, cond uint8) {
	out, tail, step, words, bytes := m.Label(), m.Label(), m.Label(), m.Label(), m.Label()
	rest := m.vreg()
	m.Emit(target.CMP(size[0], size[1]))
	if cond == target.CondEQ || cond == target.CondNE {
		m.Emit(target.BCondLabel(target.CondNE, out))
	}
	m.Emit(
		target.CSEL(rest, size[0], size[1], target.CondCC),
		target.CMP(ptr[0], ptr[1]), target.BCondLabel(target.CondEQ, tail),
	)
	m.Bind(words)
	m.Emit(
		target.CMPI(rest, 8), target.BCondLabel(target.CondCC, bytes),
		target.LDR(target.X16, ptr[0], 0), target.LDR(target.X17, ptr[1], 0),
		target.CMP(target.X16, target.X17), target.BCondLabel(target.CondEQ, step),
		target.REV(target.X16, target.X16), target.REV(target.X17, target.X17),
		target.CMP(target.X16, target.X17), target.BLabel(out),
	)
	m.Bind(step)
	m.Emit(
		target.ADDI(ptr[0], ptr[0], 8), target.ADDI(ptr[1], ptr[1], 8),
		target.SUBI(rest, rest, 8), target.BLabel(words),
	)
	m.Bind(bytes)
	m.Emit(
		target.CBZLabel(rest, tail),
		target.LDRB(target.X16, ptr[0], 0), target.LDRB(target.X17, ptr[1], 0),
		target.CMP(target.X16, target.X17), target.BCondLabel(target.CondNE, out),
		target.ADDI(ptr[0], ptr[0], 1), target.ADDI(ptr[1], ptr[1], 1),
		target.SUBI(rest, rest, 1), target.BLabel(bytes),
	)
	m.Bind(tail)
	m.Emit(target.CMP(size[0], size[1]))
	m.Bind(out)
}

// initField writes v to field i of kind k of a struct just taken, whose data
// is at base. A ref field holds its own reference.
func (m *Machine) initField(base asm.VReg, i int, k types.Kind, v ssa.Value) {
	at := object.Address{Base: base, Offset: uintptr(i * 8)}
	if i > imm12 {
		index := m.vreg()
		m.ldi(index, uint64(i))
		at = object.Address{Base: m.offset(base, index, 3)}
	}
	if k == types.KindRef {
		m.Retain(m.Reg(v))
	}
	m.Store(at, m.field(v, k))
}

// declaredAt addresses the field op names by the runtime field table of its
// struct: it traps on an index past it, and deopts a field of another declared
// kind than kind.
func (m *Machine) declaredAt(op ssa.Operation, kind types.Kind) object.Address {
	data := m.objects.Container(m.Reg(op.Args[0]))
	typ := m.vreg()
	m.ldr(typ, data, jit.OffsetStructTyp)
	length := m.vreg()
	m.ldr(length, typ, jit.OffsetStructTypeFields+jit.OffsetSliceLen)
	idx := m.index(m.Reg(op.Args[1]), length)
	m.bnkind(typ, idx, kind)
	return object.Address{Base: m.offset(m.fields(data), idx, 3)}
}

// index sign-extends a native i32 index and traps unless it is within
// [0, length), matching an array or struct bounds guard: one unsigned
// compare, since a negative index extends to above any length.
func (m *Machine) index(at, length asm.Reg) asm.VReg {
	idx := m.vreg()
	m.Emit(target.SXTW(idx, at))
	m.bcmp(target.CondCS, idx, length, m.Deopt(jit.ClassTrap))
	return idx
}

// bnkind deopts unless field idx of the struct type typ is declared of kind.
func (m *Machine) bnkind(typ, idx asm.VReg, kind types.Kind) {
	fields, row := m.vreg(), m.vreg()
	m.ldr(fields, typ, jit.OffsetStructTypeFields)
	m.ldi(target.X16, uint64(jit.SizeofStructField))
	m.Emit(target.MUL(row, idx, target.X16), target.ADD(row, fields, row))
	m.Emit(target.LDRB(target.X16, row, int16(jit.OffsetStructFieldKind)))
	m.bcmpi(target.CondNE, target.X16, uint16(kind), m.Deopt(jit.ClassDeopt))
}

// fieldSet writes the constant field op names of a struct whose type the guard
// pinned, of declared kind k.
func (m *Machine) fieldSet(op ssa.Operation, k types.Kind) {
	c, ok := m.Word(op.Args[1])
	if !ok || int32(c) < 0 || !converts(m.Type(op.Args[2]).Kind(), k) {
		m.Serve()
		return
	}
	m.setField(m.fieldAt(op, 8), op.Args[2], k)
}

// converts reports whether field converts a value of kind from into a field of
// kind to: the same kind, or one narrow kind into another.
func converts(from, to types.Kind) bool {
	narrow := func(k types.Kind) bool { return k == types.KindI1 || k == types.KindI8 || k == types.KindI32 }
	return from == to || narrow(from) && narrow(to)
}

// setField writes v to the field of kind k at at, which adopts a reference and
// releases the one it held.
func (m *Machine) setField(at object.Address, v ssa.Value, k types.Kind) {
	val := m.field(v, k)
	if k == types.KindRef {
		m.objects.Replace(at, val)
		return
	}
	m.Store(at, val)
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

// fieldAt addresses the field op names, of size bytes: at an immediate offset
// when the index is a constant whose offset fits the access.
func (m *Machine) fieldAt(op ssa.Operation, size int) object.Address {
	at := object.Address{Base: m.fields(m.objects.Container(m.Reg(op.Args[0])))}
	if c, ok := m.Word(op.Args[1]); ok && int32(c) >= 0 && int(int32(c))*8/size <= imm12 {
		at.Offset = uintptr(c * 8)
		return at
	}
	idx := m.vreg()
	m.Emit(target.SXTW(idx, m.Reg(op.Args[1])))
	at.Base = m.offset(at.Base, idx, 3)
	return at
}

// fields loads the data of the struct data.
func (m *Machine) fields(data asm.VReg) asm.VReg {
	base := m.vreg()
	m.ldr(base, data, jit.OffsetStructData)
	return base
}

// field returns v widened to a struct.Data slot's 64 bits for a field of kind
// k, converting a narrow v as Struct.SetField does. Unlike box, an i64 or f64
// stores its raw bits, since struct.Data is not NaN-boxed.
func (m *Machine) field(v ssa.Value, k types.Kind) asm.Reg {
	src, from := m.Reg(v), m.Type(v).Kind()
	if k == types.KindI1 && from != types.KindI1 {
		if from == types.KindI8 {
			m.Emit(target.SBFX(target.W16, src, 0, 8))
			m.Truth(target.X16, target.W16)
		} else {
			m.Truth(target.X16, src)
		}
		return target.X16
	}
	if k == types.KindI8 || from == types.KindI8 {
		k = types.KindI8
	}
	switch k {
	case types.KindI64, types.KindF64, types.KindRef:
		return src
	case types.KindF32:
		m.fmov(target.W16, src)
	case types.KindI8:
		// SetField stores uint64(uint32(int32(val.I8()))): SBFX into W16
		// sign-extends to 32 bits and zeroes the upper 32.
		m.Emit(target.SBFX(target.W16, src, 0, 8))
	default: // KindI1, KindI32
		m.Emit(target.UXTW(target.X16, src))
	}
	return target.X16
}

// sizeBin moves b.entry to the bin of the size of the array length v, and
// returns that length and a register for the length the bin's arrays have.
func (m *Machine) sizeBin(b bin, v ssa.Value) (length, held asm.VReg) {
	length, held, size := m.vreg(), m.vreg(), m.vreg()
	m.Emit(target.SXTW(length, m.Reg(v)))
	m.ldi(target.X17, jit.Sizes-1)
	m.Emit(target.CMPI(length, jit.Sizes-1), target.CSEL(size, length, target.X17, target.CondCC))
	m.ldi(target.X16, uint64(jit.SizeofBin))
	m.Emit(target.MADD(b.entry, size, target.X16, b.entry))
	return length, held
}

// bin finds the first bin of the type op names: the bytecode operand, which
// verification bounds by the program's types.
func (m *Machine) bin(op ssa.Operation) bin {
	b := bin{at: op.Shape.Index * jit.Sizes * int(jit.SizeofBin)}
	b.empty, b.resume = m.Bridge()
	b.entry, b.n, b.refs = m.vreg(), m.vreg(), m.vreg()
	m.ldr(b.entry, Ctx, jit.OffsetBins)
	if b.at+int(jit.OffsetBinLen) > 8*imm12 {
		m.ldi(target.X16, uint64(b.at))
		m.Emit(target.ADD(b.entry, b.entry, target.X16))
		b.at = 0
	}
	return b
}

// stock loads how many objects b holds, and leaves for the interpreter when it
// holds none.
func (m *Machine) stock(b bin) {
	m.ldr(b.n, b.entry, uintptr(b.at)+jit.OffsetBinN)
	m.cbz(b.n, b.empty)
}

// pick takes the last object of b, op's result.
func (m *Machine) pick(op ssa.Operation, b bin) {
	m.Emit(target.SUBI(b.n, b.n, 1))
	m.str(b.n, b.entry, uintptr(b.at)+jit.OffsetBinN)
	m.ldr(b.refs, b.entry, uintptr(b.at))
	m.ldr(m.Reg(op.Results[0]), m.offset(b.refs, b.n, 3), 0)
}

// base is the register a slot is addressed from and its offset past it: X25 for
// a local of this activation, the globals base for a global, the upvals base for
// an upval. X16 is scratch.
func (m *Machine) base(slot ssa.Slot) (asm.Reg, uintptr, bool) {
	at := uintptr(slot.Index * 8)
	switch {
	case slot.Space == ssa.SpaceGlobal:
		base := m.vreg()
		m.ldr(base, Ctx, jit.OffsetGlobals)
		if slot.Index > imm12 {
			m.ldi(target.X16, uint64(at))
			m.Emit(target.ADD(base, base, target.X16))
			at = 0
		}
		return base, at, true
	case slot.Index > imm12:
		return nil, 0, false
	case slot.Space == ssa.SpaceLocal && slot.Base == 0:
		return target.X25, at, true
	case slot.Space == ssa.SpaceUpval && m.upvals != asm.VReg{}:
		return m.upvals, at, true
	default:
		return nil, 0, false
	}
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
