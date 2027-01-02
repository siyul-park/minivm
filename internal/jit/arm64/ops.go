package arm64

import (
	"math"
	"math/bits"
	"unsafe"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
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

// suspension is a suspension on its way to a prompt.
type suspension struct {
	// prompt is the jit.Prompt, next where the record of its body's root ends,
	// handle the handle it holds, and cont that handle's continuation.
	prompt, next, handle, cont asm.VReg
	// loop looks at the next prompt out, and skip passes over the one that does
	// not deliver the tag. prepare has the interpreter ready the image of cont,
	// and resume is where native code goes on: it starts over.
	loop, skip, prepare, resume asm.Label
}

// image is a suspended continuation's image on its way back into frames.
type image struct {
	// cont is the continuation, size the slots of its image, depth its frames,
	// and code the rewind entry of the first.
	cont, size, depth, code asm.VReg
	// miss is taken, before any write a reader sees, for an image native code
	// does not rewind. nested checks the inner prompts of one that has any,
	// out of line, and goes on at checked.
	miss, nested, checked asm.Label
}

// nested walks the inner prompts of an image.
type nested struct {
	at, slot, left, frame asm.VReg
}

// step is a step of a walker: the continuation c of handle, its cursor, the
// kinds of the values it delivers, and the exits. deopt is for a handle that
// holds no walker of the shape's family, exit for a step the Go step serves;
// both leave with nothing written.
type step struct {
	c, cursor    asm.VReg
	kinds        []types.Kind
	exit, resume asm.Label
}

// entry is where a probe of a guarded map ends: at hit, the full slot that
// holds the key, whose index in the table is index, or at miss. A key only the
// interpreter resolves leaves for it and resumes at resume.
type entry struct {
	shape             ssa.Shape
	data, slot, index asm.VReg
	table             table
	hit, miss, resume asm.Label
	bridges           bool
}

// table is the words of a guarded map's table that a probe reads: the map's
// own data word, the control bytes, the key and value words, and the mask.
type table struct {
	data, ctrl, slots, mask asm.VReg
}

// key is what a map operation derives from its key operand: the table word,
// the base hash home mixes, and, for a String, the data pointer and size the
// probe compares by content (zero registers otherwise). A mixed key may be no
// String: its size is -1 when the probe compares by word alone, and -2 when
// the key is an i64 beyond the inline range, which the table holds as an I64
// cell, so ptr is its value and the probe compares by the cell's value. A wide
// operand's word is never a table word (see wide), so only that comparison can
// hit. The key of an i64 operand is no String (scalar), so the probe has no
// content comparison of bytes for it. A key of a struct type, record, compares
// its fields at ptr when it is a value reference; exit then takes a stored
// struct of another type, which may be equal to it. One no object stands behind
// (OpStructKey) has no word or ptr: fields are its comparands.
type key struct {
	word, base, ptr, size asm.VReg
	mixed, scalar         bool
	record                *types.StructType
	fields                []asm.VReg
	exit                  asm.Label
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
		ssa.OpStructKey:   (*Machine).structKey,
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
		ssa.OpIntNarrow:  (*Machine).intNarrow,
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
		ssa.OpFloatMin:       binary(target.FMIN),
		ssa.OpFloatMax:       binary(target.FMAX),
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
		ssa.OpRefToValue:       (*Machine).refToValue,
		ssa.OpRefToPointer:     (*Machine).refToPointer,
		ssa.OpStringCmp:        (*Machine).stringCmp,
		ssa.OpStringLen:        (*Machine).stringLen,
		ssa.OpArrayNewDefault:  (*Machine).arrayNewDefault,
		ssa.OpArrayGet:         (*Machine).arrayGet,
		ssa.OpArraySet:         (*Machine).arraySet,
		ssa.OpArrayLen:         (*Machine).arrayLen,
		ssa.OpStructNewDefault: (*Machine).structNewDefault,
		ssa.OpStructGet:        (*Machine).structGet,
		ssa.OpStructSet:        (*Machine).structSet,
		ssa.OpMapLen:           (*Machine).mapLen,
		ssa.OpMapGet:           (*Machine).mapGet,
		ssa.OpMapLookup:        (*Machine).mapLookup,
		ssa.OpMapSet:           (*Machine).mapSet,
		ssa.OpMapDelete:        (*Machine).mapDelete,
		ssa.OpNext:             (*Machine).next,
	}
	execs = map[instr.Opcode]unit{
		instr.STRUCT_NEW:   (*Machine).structNew,
		instr.ARRAY_APPEND: (*Machine).arrayAppend,
		instr.ARRAY_SLICE:  (*Machine).arraySlice,
	}
	calls = map[ssa.Form]unit{
		ssa.FormNone:      (*Machine).callKnown,
		ssa.FormClosure:   (*Machine).callKnown,
		ssa.FormSignature: (*Machine).callAny,
		ssa.FormResume:    (*Machine).resume,
		ssa.FormSuspend:   (*Machine).suspend,
	}
)

// Move copies src into dst of the same bank.
func (m *Machine) Move(dst, src asm.VReg) {
	if dst.Type() == asm.RegTypeFloat {
		m.fmov(dst, src)
		return
	}
	m.mov(dst, src)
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

// intNarrow lowers int.narrow. A narrow integer is held sign-extended to 32
// bits, so only a narrower result changes its bits.
func (m *Machine) intNarrow(op ssa.Operation) {
	dst, src := m.Reg(op.Results[0]), m.Reg(op.Args[0])
	switch {
	case m.Type(op.Results[0]) == ssa.TypeI1:
		m.nonzero(dst, src)
	case m.Type(op.Results[0]) == ssa.TypeI8 && m.Type(op.Args[0]) == ssa.TypeI32:
		m.Emit(target.SXTB(dst, src))
	default:
		m.Move(dst, src)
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
	base := m.fields(m.container(m.Reg(op.Results[0])))
	for i, f := range record.Fields {
		m.initField(base, i, f.Kind, op.Args[i])
	}
	m.Bind(b.resume)
}

// arrayAppend stores the value of an array.append into the spare capacity of
// its guarded array, converting it as stack-code ARRAY_APPEND does, and grows
// the slice header in place; a ref element adopts the value. An array without
// room bridges before anything is written, so stack code grows it.
func (m *Machine) arrayAppend(op ssa.Operation) {
	shape, ok := m.guards[op.Args[0]]
	if !ok || shape != op.Shape {
		m.Serve()
		return
	}
	v := op.Args[1]
	if shape.Elem != types.KindRef && !converts(m.Type(v).Kind(), shape.Elem) {
		m.Serve()
		return
	}

	full, resume := m.Bridge()
	header := m.container(m.Reg(op.Args[0]))
	m.elems(header, shape.Elem)
	grown, ln := m.grow(header, full)
	ptr := m.vreg()
	m.ldr(ptr, header, 0)
	at := address{base: m.offset(ptr, ln, uint8(bits.TrailingZeros(uint(stride(shape.Elem)))))}
	if shape.Elem == types.KindRef {
		m.stx(m.box(v), at)
	} else {
		m.put(at, shape.Elem, m.field(v, shape.Elem))
	}
	m.str(grown, header, jit.OffsetSliceLen)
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
		m.releaseAt(base, at)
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
		m.borrowI64(src, dst, m.Deopt(jit.ClassDeopt))
		return
	}
	k := m.Type(op.Results[0]).Kind()
	if _, ok := cells[k]; !ok {
		m.Serve()
		return
	}
	hit := m.Label()
	m.tag(src, k, hit)
	m.b(m.Deopt(jit.ClassDeopt))
	m.Bind(hit)
	m.unboxInline(dst, src, k)
}

// guardShape lowers guard.shape. It admits only the representation and optional
// concrete type encoded by Shape; null, host, or mismatched containers deopt.
// A closure guard first deopts a word that is no reference at all, since a
// dynamic callee may hold any value.
func (m *Machine) guardShape(op ssa.Operation) {
	expected := itab(op.Shape)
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
		m.guardStruct(addr, op.Shape)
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

// structKey emits nothing: the lookup naming the key reads its fields.
func (m *Machine) structKey(op ssa.Operation) {
	m.keys[op.Results[0]] = op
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
	if !ok || !m.fits(c) {
		return
	}
	safepoint, resume := m.Safepoint()
	m.pass(c)
	// This function's own entry is a label: the register stays zero.
	var code asm.VReg
	if c.Callee != m.fn.Address || m.fn.OSR {
		code = m.native(c)
	}
	m.room(c, safepoint, resume)
	if op.Shape.Captures > 0 {
		upvals := m.container(m.Reg(c.Target))
		m.ldr(upvals, upvals, jit.OffsetClosureUpvals)
		m.str(upvals, Ctx, jit.OffsetUpvals)
	}
	m.enter(c, code)
	m.returned(c)
	m.unwinding(c)
}

// callAny has the interpreter call a callee known by its signature alone.
func (m *Machine) callAny(op ssa.Operation) {
	c, ok := m.Call(op)
	if !ok || !m.fits(c) {
		return
	}
	m.pass(c)
	m.b(c.Stub)
	m.join(c)
}

// resume resumes a continuation. Native code does it when it knows the function
// of the continuation's body: the callee frame then starts with the arguments
// of a fresh one, or with the image of a suspended one under the values it is
// resumed with.
func (m *Machine) resume(op ssa.Operation) {
	c, ok := m.Resume(op)
	if !ok || !m.fits(c.Call) {
		return
	}
	if op.Shape.Function == 0 {
		m.pass(c.Call)
		m.b(c.Stub)
		m.joinAll(c)
		return
	}
	safepoint, resume := m.Safepoint()
	m.pass(c.Call)
	m.room(c.Call, safepoint, resume)
	code := m.resumeTarget(c)
	if prompts(c) {
		m.pushPrompt(c)
	}
	m.enter(c.Call, code)
	m.endResume(c)
	m.unwindingBody(c)
}

// suspend hands the operands to the innermost prompt that delivers the tag,
// writing the image Interpreter.suspend writes, scalar by scalar. At the body's
// root, the common case, the image's sizes are static; deeper, the activations
// between unwind through their callers' pads, and the prompts the search
// skipped become the image's inner prompts. A suspension native code does not
// write falls back before it changes anything a deopt reads.
func (m *Machine) suspend(op ssa.Operation) {
	c, ok := m.Suspend(op)
	if !ok {
		return
	}
	if c.Point == nil {
		m.b(c.Overflow)
		return
	}
	m.params(c)
	retry, deep, ready := m.Label(), m.Label(), m.Label()
	m.Bind(retry)
	s := m.search(c)
	m.bcmp(target.CondNE, s.next, target.X27, deep)
	m.sole(ready)
	m.captureRoot(c, s, ready)

	m.Bind(ready)
	m.unready(c, s)

	m.Bind(deep)
	m.unwindTo(c, s)

	m.skip(c, s)
	m.Bind(s.resume)
	m.b(retry)
	m.Bind(c.Return)
	m.rewindSuspend(c)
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
		m.add(m.Reg(op.Results[0]), m.Reg(x), n)
		return
	}
	binary(target.ADD)(m, op)
}

// intSub subtracts; a small constant subtrahend is an immediate.
func (m *Machine) intSub(op ssa.Operation) {
	if n, ok := m.immediate(op.Args[1]); ok {
		m.add(m.Reg(op.Results[0]), m.Reg(op.Args[0]), -n)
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
	t := m.ivreg(dst.Width())
	m.Emit(target.NEG(t, y), target.ROR(dst, x, t))
}

// intCtz counts trailing zeros as RBIT then CLZ: bit-reversal turns the
// trailing run into a leading one, matching bits.TrailingZeros for every
// input including zero (RBIT(0)=0, CLZ(0)=width).
func (m *Machine) intCtz(op ssa.Operation) {
	x, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	t := m.ivreg(dst.Width())
	m.Emit(target.RBIT(t, x), target.CLZ(dst, t))
}

// intPopcnt counts set bits via the SIMD byte-wise CNT, summed by ADDV and
// moved back through the general registers: ARM64 has no scalar popcount.
func (m *Machine) intPopcnt(op ssa.Operation) {
	x, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	v, c, sum := m.fvreg(dst.Width()), m.fvreg(dst.Width()), m.fvreg(dst.Width())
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

// floatCopysign combines x's magnitude with y's sign through the integer
// registers, the same bit trick math.Copysign uses, so it is exact for
// every input including NaN payloads.
func (m *Machine) floatCopysign(op ssa.Operation) {
	x, y, dst := m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Reg(op.Results[0])
	mag, sign := m.ivreg(dst.Width()), m.ivreg(dst.Width())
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

// refCmp lowers ref.cmp as types.Heap.Equal decides it. A constant null
// compares by word, and a constant String by the other operand's content. Else
// two value references bridge. Two other references are equal as one word, which
// a pointer and a value reference of one object are not, or as a String or an
// I64 cell of what the other holds. A scalar compares by its folded
// word, and a reference equals it only as an I64 cell of its value. Every
// native path ends with the flags of EQ for equal. The bridge's result comes
// back in the register, so the result is never left to the flags.
func (m *Machine) refCmp(op ssa.Operation) {
	cond := integer[op.Cond]
	for _, v := range op.Args {
		if word, ok := m.Word(v); ok && types.Boxed(word) == types.BoxedNull {
			m.compare(op.Args[0], op.Args[1], cond)
			m.set(op.Results[0], cond)
			return
		}
	}
	for i, v := range op.Args {
		if o, ok := m.Object(v); ok && o.String != nil {
			m.equalString(v, op.Args[1-i])
			m.set(op.Results[0], cond)
			return
		}
	}
	x, y, dst := m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Reg(op.Results[0])
	exit, resume := m.Bridge()
	xScalar, yScalar, notString, scalars, done := m.Label(), m.Label(), m.Label(), m.Label(), m.Label()

	m.bnref(x, xScalar)
	m.bnref(y, yScalar)
	both, record := m.vreg(), exit
	typ, composite := m.Declared(op.Shape.Index).(*types.StructType)
	composite = composite && op.Shape.Form == ssa.FormStruct
	if composite {
		record = m.Label()
	}
	m.Emit(target.AND(both, x, y), target.TSTI(both, uint64(types.ValueBit)), target.BCondLabel(target.CondNE, record))
	m.bcmp(target.CondEQ, x, y, done)
	ptr, size := m.text(x, notString)
	yptr, ysize := m.text(y, done)
	m.strcmp([2]asm.VReg{size, ysize}, [2]asm.VReg{ptr, yptr}, target.CondEQ)
	m.b(done)

	m.Bind(notString)
	m.bnei(uint64(jit.Itab(types.I64(0))), done)
	n, k := m.vreg(), m.vreg()
	m.ldr(n, m.data(m.heap(x)), 0)
	m.loadI64(y, k, done)
	m.Emit(target.CMP(n, k))
	m.b(done)

	if composite {
		m.Bind(record)
		left, right := m.instance(x, typ, exit, exit), m.instance(y, typ, exit, exit)
		m.equalFields(typ, m.comparands(typ, left, done), right, done)
		m.Emit(target.CMP(target.XZR, target.XZR))
		m.b(done)
	}

	// x is a scalar: y may still be an I64 cell of its value.
	m.Bind(xScalar)
	m.bnref(y, scalars)
	m.equalCell(y, x, done)

	// y is a scalar and x a reference.
	m.Bind(yScalar)
	m.equalCell(x, y, done)

	m.Bind(scalars)
	left, right := m.vreg(), m.vreg()
	m.fold(x, left, done, done)
	m.fold(y, right, done, done)
	m.Emit(target.CMP(left, right))

	m.Bind(done)
	m.Emit(target.CSET(dst, cond))
	m.Bind(resume)
}

// equalString leaves the flags of EQ when other is the word of the constant
// String s or a String of its bytes.
func (m *Machine) equalString(s, other ssa.Value) {
	done := m.Label()
	word, ref := m.Reg(s), m.Reg(other)
	m.bcmp(target.CondEQ, word, ref, done)
	ptr, size := m.view(m.heap(word))
	m.bnref(ref, done)
	yptr, ysize := m.text(ref, done)
	m.strcmp([2]asm.VReg{size, ysize}, [2]asm.VReg{ptr, yptr}, target.CondEQ)
	m.Bind(done)
}

// equalCell branches to done with the flags of EQ when ref names an I64 cell of
// the inline i64 the scalar word holds.
func (m *Machine) equalCell(ref, word asm.Reg, done asm.Label) {
	n, boxed := m.vreg(), m.vreg()
	m.loadI64(ref, n, done)
	m.Emit(target.SBFX(target.X16, n, 0, types.VBits), target.CMP(target.X16, n), target.BCondLabel(target.CondNE, done))
	m.Emit(target.ANDI(boxed, n, types.VMask))
	m.orTag(boxed, types.KindI64)
	m.Emit(target.CMP(boxed, word))
	m.b(done)
}

// refToValue lowers ref.to_value: a scalar and null pass, a struct and an array
// take V, and any other object bridges, a String or an I64 cell to pass and the
// rest to trap or take V as the interpreter does.
func (m *Machine) refToValue(op ssa.Operation) {
	src, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	exit, resume := m.Bridge()
	pass, object, done := m.Label(), m.Label(), m.Label()
	m.bnref(src, pass)
	m.Emit(target.SBFX(target.X16, src, 0, 32), target.CBZLabel(target.X16, pass))
	m.aggregate(src, object)
	m.b(exit)
	m.Bind(object)
	m.Emit(target.ORRI(dst, src, uint64(types.ValueBit)))
	m.b(done)
	m.Bind(pass)
	m.mov(dst, src)
	m.Bind(done)
	m.Bind(resume)
}

// refToPointer lowers ref.to_pointer: null passes, and so do a struct or array
// pointer. A V is cleared from any object but a String or an I64 cell. A scalar
// and every other object bridge, to trap or pass as the interpreter does.
func (m *Machine) refToPointer(op ssa.Operation) {
	src, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	exit, resume := m.Bridge()
	pass, byValue, done := m.Label(), m.Label(), m.Label()
	m.bnref(src, exit)
	m.Emit(target.SBFX(target.X16, src, 0, 32), target.CBZLabel(target.X16, pass))
	m.Emit(target.TSTI(src, uint64(types.ValueBit)), target.BCondLabel(target.CondNE, byValue))
	m.aggregate(src, pass)
	m.b(exit)
	m.Bind(byValue)
	addr := m.heap(src)
	m.ldr(target.X16, addr, 0)
	for _, v := range []types.Value{types.String(""), types.I64(0)} {
		m.ldi(target.X17, uint64(jit.Itab(v)))
		m.bcmp(target.CondEQ, target.X16, target.X17, exit)
	}
	m.Emit(target.EORI(dst, src, uint64(types.ValueBit)))
	m.b(done)
	m.Bind(pass)
	m.mov(dst, src)
	m.Bind(done)
	m.Bind(resume)
}

// aggregate branches to hit when the reference word ref names a struct or an
// array, and falls through otherwise.
func (m *Machine) aggregate(ref asm.Reg, hit asm.Label) {
	addr := m.heap(ref)
	m.ldr(target.X16, addr, 0)
	for _, shape := range []ssa.Shape{
		{Form: ssa.FormStruct}, {Elem: types.KindRef}, {Elem: types.KindI1}, {Elem: types.KindI8},
		{Elem: types.KindI32}, {Elem: types.KindI64}, {Elem: types.KindF32}, {Elem: types.KindF64},
	} {
		m.ldi(target.X17, uint64(itab(shape)))
		m.bcmp(target.CondEQ, target.X16, target.X17, hit)
	}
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
	m.b(done)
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
	m.set(op.Results[0], cond)
}

// stringLen loads a string's length, as stack-code STRING_LEN does: a slot
// holding anything else, null included, is the operation's own type
// mismatch, a trap. The W load of the length word is int32(len).
func (m *Machine) stringLen(op ssa.Operation) {
	addr := m.heap(m.Reg(op.Args[0]))
	m.bnitab(addr, jit.Itab(types.String("")), m.Deopt(jit.ClassTrap))
	data := m.data(addr)
	m.ldr(m.Reg(op.Results[0]), data, jit.OffsetStringLen)
}

// arrayNewDefault takes an array of the length operand from the bin of its
// size: the length itself below the last size, and the last size from there
// up. A bin holds arrays of one length, so any other length, a negative one
// included, which compares as huge, is the interpreter's.
func (m *Machine) arrayNewDefault(op ssa.Operation) {
	b := m.bin(op)
	length := m.vreg()
	m.Emit(target.SXTW(length, m.Reg(op.Args[0])))
	m.draw(op, b, length)
	m.Bind(b.resume)
}

// arraySlice copies the elements of a guarded array of scalars from a start
// through an end into an array of the slice's length taken from its bin. A
// range out of bounds is the interpreter's, which traps.
func (m *Machine) arraySlice(op ssa.Operation) {
	if op.Shape.Form != ssa.FormArray {
		m.Serve()
		return
	}
	a, ok := m.elements(op)
	if !ok {
		return
	}
	b := m.bin(op)
	start, end, left, words := m.vreg(), m.vreg(), m.vreg(), m.vreg()
	m.Emit(target.SXTW(start, m.Reg(op.Args[1])), target.SXTW(end, m.Reg(op.Args[2])))
	// Unsigned, a negative end passes any length and a negative start any end.
	m.bcmp(target.CondHI, end, a.ln, b.empty)
	m.bcmp(target.CondHI, start, end, b.empty)
	m.Emit(target.SUB(left, end, start))
	m.draw(op, b, left)

	width := stride(a.elem)
	shift := uint8(bits.TrailingZeros(uint(width)))
	src := m.offset(a.ptr, start, shift)
	dst := m.span(m.container(m.Reg(op.Results[0])), a.elem).ptr
	m.Emit(target.LSLI(left, left, shift), target.LSRI(words, left, 3))
	m.copy(words, src, dst)
	if width < 8 {
		// What is left of the last word, element by element.
		loop, done := m.Label(), m.Label()
		v := m.ivreg(asm.Width32)
		m.Emit(target.ANDI(left, left, 7))
		m.Bind(loop)
		m.cbz(left, done)
		m.get(address{base: src}, a.elem, v)
		m.put(address{base: dst}, a.elem, v)
		m.Emit(
			target.ADDI(src, src, uint16(width)), target.ADDI(dst, dst, uint16(width)),
			target.SUBI(left, left, uint16(width)), target.BLabel(loop),
		)
		m.Bind(done)
	}
	m.Bind(b.resume)
}

// draw moves b.entry to the bin of arrays of length and takes op's result from
// it. Any other length, a negative one included, which compares as huge, is the
// interpreter's.
func (m *Machine) draw(op ssa.Operation, b bin, length asm.VReg) {
	held, size := m.vreg(), m.vreg()
	m.ldi(target.X17, jit.Sizes-1)
	m.Emit(target.CMPI(length, jit.Sizes-1), target.CSEL(size, length, target.X17, target.CondCC))
	m.ldi(target.X16, uint64(jit.SizeofBin))
	m.Emit(target.MADD(b.entry, size, target.X16, b.entry))
	m.stock(b)
	m.ldr(held, b.entry, uintptr(b.at)+jit.OffsetBinLen)
	m.bcmp(target.CondNE, length, held, b.empty)
	m.pick(op, b)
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
	val := m.Reg(op.Args[2])
	at := m.element(op, a)
	switch {
	case a.elem == types.KindRef:
		m.replace(at, m.box(op.Args[2]))
	case a.elem == types.KindI1 && m.Type(op.Args[2]).Kind() != types.KindI1:
		bit := m.vreg()
		m.nonzero(bit, val)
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
	m.get(m.fieldAt(op, stride(kind)), kind, dst)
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
	if op.Shape.Type != 0 && op.Shape.Type == m.guards[op.Args[0]].Type {
		m.fieldSet(op, op.Shape.Elem)
		return
	}
	m.setField(m.declaredAt(op, kind), op.Args[2], kind)
}

// mapLen loads the entry count of a guarded map.
func (m *Machine) mapLen(op ssa.Operation) {
	if _, ok := m.guarded(op); !ok {
		return
	}
	data := m.container(m.Reg(op.Args[0]))
	m.ldr(m.Reg(op.Results[0]), data, jit.OffsetMapCount)
}

// mapGet loads the element of a key, else the map's zero, retained when it is a
// reference. It mirrors interp.mapGet over Map.Load.
func (m *Machine) mapGet(op ssa.Operation) {
	e, ok := m.find(op)
	if !ok {
		return
	}
	done, dst := m.Label(), m.Reg(op.Results[0])
	m.hit(e, dst)
	m.b(done)
	m.miss(e, dst)
	m.Bind(done)
	m.keep(e, dst)
}

// mapLookup is mapGet that also yields whether the map holds the key.
func (m *Machine) mapLookup(op ssa.Operation) {
	e, ok := m.find(op)
	if !ok {
		return
	}
	done, dst, held := m.Label(), m.Reg(op.Results[0]), m.Reg(op.Results[1])
	m.hit(e, dst)
	m.Const(held, 1)
	m.b(done)
	m.miss(e, dst)
	m.Const(held, 0)
	m.Bind(done)
	m.keep(e, dst)
}

// mapSet stores a value under a key of a guarded map, as Map.Swap does: it
// replaces the value of a full slot holding the key, else fills the first
// tombstone on the probe, or the empty slot that ended it, and appends that
// slot to the insertion order. An insert that would rehash changes nothing and
// bridges, so the Go set owns growth, and so does an insert of a wide i64 key,
// which needs a cell; a hit of one replaces the value natively. A map of
// references (or wide i64s) adopts the value and releases the one it replaced.
// A reference key borrowed from the caller (a String in a string map, any
// reference in an any map; retain skips a scalar word at run time) is retained
// when it is stored, and only then: a hit leaves the stored key and the caller
// releases the incoming one, as Store does.
func (m *Machine) mapSet(op ssa.Operation) {
	shape, ok := m.guarded(op)
	if !ok {
		return
	}
	exit, resume := m.Bridge()
	hit, empty := m.Label(), m.Label()
	word := m.hold(m.box(op.Args[2]))
	data := m.container(m.Reg(op.Args[0]))
	k := m.key(shape, op.Args[1], exit, exit)
	t := m.table(data)
	index, tag := m.home(t, k)
	// free is -1, no slot.
	free := m.vreg()
	m.Emit(target.MOVN(free, 0, 0))
	slot := m.probe(t, k, index, tag, free, hit, empty)

	m.Bind(empty)
	// An insert of a wide i64 key needs a cell.
	if k.mixed {
		m.Emit(target.CMNI(k.size, 2), target.BCondLabel(target.CondEQ, exit))
	}
	m.insert(t, k, index, tag, free, slot, word, exit)
	if m.Type(op.Args[1]).Kind() == types.KindRef {
		m.retain(k.word)
	}
	m.b(resume)
	m.Bind(hit)
	m.overwrite(shape.Elem, slot, word)
	m.Bind(resume)
}

// mapDelete removes a key from a guarded map, as Map.Delete does: the slot
// becomes a tombstone the order passes over and the count drops, leaving the key
// and value words in place. A map of references releases the removed value, and
// a map of string, i64, or any keys the stored key before it, which release
// skips when it is no reference. The operation adopts a reference operand, so a
// hit or a miss ends releasing the incoming one.
func (m *Machine) mapDelete(op ssa.Operation) {
	e, ok := m.find(op)
	if !ok {
		return
	}
	kind := m.Type(op.Args[1]).Kind()
	m.Bind(e.hit)
	m.bury(e)
	if owns(e.shape.Key) || e.shape.Key == types.KindAny && owns(kind) {
		m.releaseAt(e.slot, 0)
	}
	if owns(e.shape.Elem) {
		m.releaseAt(e.slot, 8)
	}
	m.Bind(e.miss)
	if kind == types.KindRef {
		m.release(m.Reg(op.Args[1]))
	}
	if e.bridges {
		m.Bind(e.resume)
	}
}

// next steps a built-in map or array walker in place, as cursor.next steps it
// when the walk goes on. The shape's kinds are the tag's, which the translator
// checked.
func (m *Machine) next(op ssa.Operation) {
	values := op.Results[1:]
	switch shape := op.Shape; shape.Form {
	case ssa.FormMap:
		if s, ok := m.walker(op, m.layout.Map, []types.Kind{shape.Key, shape.Elem}[:len(values)]); ok {
			m.nextEntry(op, s)
			m.stepped(op, s)
		}
	case ssa.FormArray:
		if s, ok := m.walker(op, m.layout.Array, []types.Kind{types.KindI32, shape.Elem}[2-len(values):]); ok {
			m.nextElement(op, s)
			m.stepped(op, s)
		}
	default:
		m.Serve()
	}
}

// grow is the length of the slice header at header with one more element, and
// the length it has, branching to full when it passes its capacity.
func (m *Machine) grow(header asm.Reg, full asm.Label) (grown, ln asm.VReg) {
	ln, capacity, grown := m.vreg(), m.vreg(), m.vreg()
	m.ldr(ln, header, jit.OffsetSliceLen)
	m.ldr(capacity, header, jit.OffsetSliceCap)
	m.add(grown, ln, 1)
	m.bcmp(target.CondHI, grown, capacity, full)
	return grown, ln
}

// put stores val at an element of kind elem, of its storage width.
func (m *Machine) put(at address, elem types.Kind, val asm.Reg) {
	switch {
	case stride(elem) == 1:
		m.Emit(at.row(target.STRB, target.STRBR, val))
	// An integer register stores 8 bytes under STR, so a four-byte element
	// held in one takes STRW; a float register names its own width.
	case stride(elem) == 4 && val.Type() == asm.RegTypeInt:
		m.Emit(at.row(target.STRW, target.STRWR, val))
	default:
		m.stx(val, at)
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
	return m.span(m.container(m.Reg(op.Args[0])), shape.Elem), true
}

// element traps unless op's index is within a, and addresses its element:
// through the index's own 32-bit register, sign-extended, with no check for an
// index a bound proves within op's view; at an immediate offset for a constant
// index the 12-bit compare and scaled load fields both hold; else through the
// checked index register the access scales.
func (m *Machine) element(op ssa.Operation, a array) address {
	v := op.Args[1]
	if b, ok := m.bounds[v]; ok && b.view == op.Args[0] {
		return address{base: a.ptr, index: b.index}
	}
	if c, ok := m.Word(v); ok && int32(c) >= 0 && int32(c) <= imm12 {
		m.bcmpi(target.CondLS, a.ln, uint16(c), m.Deopt(jit.ClassTrap))
		return address{base: a.ptr, offset: int16(int(c) * stride(a.elem))}
	}
	return address{base: a.ptr, index: m.index(m.Reg(v), a.ln)}
}

// fits reports whether the callee frame of c is within an immediate offset of
// this one's, and has the interpreter perform the call when it is not.
func (m *Machine) fits(c compile.Call) bool {
	if 8*c.End > imm12 {
		m.Serve()
		return false
	}
	return true
}

// pass writes the arguments of c, boxed, to the slots of the callee frame.
func (m *Machine) pass(c compile.Call) {
	var made []int
	for i, v := range c.Args {
		m.str(m.box(v, made...), target.X25, uintptr((c.Base+i)*8))
		if m.Type(v) == ssa.TypeI64 {
			made = append(made, c.Base+i)
		}
	}
}

// room leaves c to the interpreter unless the callee's frame and record fit
// below Context.Top and Context.Edge, and spends one unit of the budget.
func (m *Machine) room(c compile.Call, safepoint, resume asm.Label) {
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

// enter calls the native code of c, this function's own when code is zero, at
// the callee's frame.
func (m *Machine) enter(c compile.Call, code asm.VReg) {
	m.frameUp(c.Base)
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
	m.frameDown(c.Base)
}

// frameUp moves the frame base slots up, to a callee's frame.
func (m *Machine) frameUp(slots int) {
	m.Emit(target.ADDI(target.X25, target.X25, uint16(8*slots)))
}

// frameDown moves the frame base slots back down.
func (m *Machine) frameDown(slots int) {
	m.Emit(target.SUBI(target.X25, target.X25, uint16(8*slots)))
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
		m.release(m.Reg(c.Target))
	}
	if len(c.Registers) == 0 {
		m.join(c)
		return
	}
	m.takes(c)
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

// unready records that only this activation unwinds, and leaves for the
// interpreter to ready the image.
func (m *Machine) unready(c compile.Suspend, s suspension) {
	m.str(s.prompt, Ctx, jit.OffsetUnwind+jit.UnwindPrompt)
	m.stri(Ctx, jit.OffsetUnwind+jit.UnwindFrames, 1)
	m.str(target.XZR, Ctx, jit.OffsetUnwind+jit.UnwindPrompts)
	m.limit(c.Point.Base)
	m.b(s.prepare)
}

// skip passes over a prompt that does not deliver the tag, and falls back at
// one that takes it.
func (m *Machine) skip(c compile.Suspend, s suspension) {
	m.Bind(s.skip)
	m.testPrompt(s.prompt, jit.PromptTakes, c.Bit)
	m.bc(target.CondNE, c.Fallback)
	m.b(s.loop)
}

// rewindSuspend emits, past the body, the rewind entry of the suspension when
// it has one: every value the code past Return reads.
func (m *Machine) rewindSuspend(c compile.Suspend) {
	if !c.Point.Rewinds {
		return
	}
	m.Later(func() {
		m.reload(c.Point)
		m.loads(c.Results, c.Point.Base)
		m.b(c.Return)
	})
}

// params falls back unless the values and the handle c delivers, which reach
// past the operands below the SUSPEND, fit below Context.Top: a call checks
// that only for the function's own slots. Then it boxes each wide param into
// its operand slot, before the suspension changes anything a refused box's
// deopt reads. A box of another kind is never refused, so it is made where it
// is stored.
func (m *Machine) params(c compile.Suspend) {
	base, n := c.Point.Base, len(c.Params)
	m.slotAddr(max(base+n, n+1))
	m.btop(c.Overflow)
	m.boxWide(c)
}

// boxWide boxes each i64 param of c into its operand slot.
func (m *Machine) boxWide(c compile.Suspend) {
	var made []int
	for j, v := range c.Params {
		if m.Type(v) == ssa.TypeI64 {
			m.str(m.box(v, made...), target.X25, uintptr(8*(c.Point.Base+j)))
			made = append(made, c.Point.Base+j)
		}
	}
}

// search finds the innermost prompt that delivers the tag of c, and leaves the
// reference count of its handle in X17.
func (m *Machine) search(c compile.Suspend) suspension {
	s := suspension{prompt: m.vreg(), next: m.vreg(), handle: m.vreg(), loop: m.Label(), skip: m.Label()}
	m.ldr(s.prompt, Ctx, jit.OffsetPrompt)
	m.Bind(s.loop)
	m.add(s.prompt, s.prompt, -int64(jit.SizeofPrompt))
	m.testPrompt(s.prompt, jit.PromptTags, c.Bit)
	m.bc(target.CondEQ, s.skip)
	m.ldr(s.next, s.prompt, jit.PromptNext)
	m.ldr(s.handle, s.prompt, jit.PromptCont)
	m.count(s.handle, c.Fallback)
	s.cont = m.container(s.handle)
	s.prepare, s.resume = m.Prepare(s.handle)
	return s
}

// testPrompt sets the flags for bit in the tag set at field of prompt.
func (m *Machine) testPrompt(prompt asm.VReg, field uintptr, bit int) {
	m.ldr(target.X16, prompt, field)
	m.Emit(target.TSTI(target.X16, 1<<bit))
}

// captureRoot writes the whole image at the body's root, whose frame is its
// only one, and returns to the resumer with the params and the handle at the
// frame base, zeroing the slots above them up to the params' old end. An image
// without room for it is not ready.
func (m *Machine) captureRoot(c compile.Suspend, s suspension, ready asm.Label) {
	size := c.Point.Base
	frame := m.roomAtRoot(s, size, ready)
	m.flush(c.Point)
	m.copyStack(s.cont, size)
	m.placeRoot(c, s.cont, frame)
	m.handOver(c, s)
	m.toEnd()
}

// roomAtRoot is the root frame of the image of s, not ready unless the image
// has that frame, running this function, and room for size slots.
func (m *Machine) roomAtRoot(s suspension, size int, ready asm.Label) asm.VReg {
	m.ldr(target.X16, s.cont, m.layout.Frames+jit.OffsetSliceCap)
	m.cbz(target.X16, ready)
	frame := m.vreg()
	m.ldr(frame, s.cont, m.layout.Frames)
	m.owned(frame, ready)
	m.ldr(target.X16, s.cont, m.layout.Stack+jit.OffsetSliceCap)
	m.ldi(target.X17, uint64(size))
	m.bcmp(target.CondCC, target.X16, target.X17, ready)
	return frame
}

// copyStack copies the size slots at the frame base into the image of cont.
func (m *Machine) copyStack(cont asm.VReg, size int) {
	data := m.vreg()
	m.ldr(data, cont, m.layout.Stack)
	for j := range size {
		m.ldr(target.X16, target.X25, uintptr(8*j))
		m.str(target.X16, data, uintptr(8*j))
	}
	m.stri(cont, m.layout.Stack+jit.OffsetSliceLen, uint64(size))
}

// placeRoot writes the image's one frame, and marks the continuation cont
// suspended with the tag of c.
func (m *Machine) placeRoot(c compile.Suspend, cont, frame asm.VReg) {
	m.stri(frame, m.layout.Frame.IP, uint64(c.Point.IP))
	m.stri(frame, m.layout.Frame.BP, 0)
	m.stri(cont, m.layout.Frames+jit.OffsetSliceLen, 1)
	m.tagMark(cont, c.Bit)
	m.mark(frame, c.Point)
	m.ownCallee(target.X16, frame)
	m.setState(cont, m.layout.Suspended)
}

// tagMark records in cont the tag of bit bit it suspends with.
func (m *Machine) tagMark(cont asm.VReg, bit int) {
	m.stri(cont, m.layout.Mark, uint64(bit)+1)
}

// handOver stores the params and the handle at the frame base, where the
// resumer's clause reads them.
func (m *Machine) handOver(c compile.Suspend, s suspension) {
	size, n := c.Point.Base, len(c.Params)
	for j, v := range c.Params {
		word := asm.Reg(target.X16)
		if m.Type(v) == ssa.TypeI64 {
			m.ldr(target.X16, target.X25, uintptr(8*(size+j)))
		} else {
			word = m.box(v)
		}
		m.str(word, target.X25, uintptr(8*j))
	}
	m.str(s.handle, target.X25, uintptr(8*n))
	for j := n + 1; j < size+n; j++ {
		m.str(target.XZR, target.X25, uintptr(8*j))
	}
}

// resumeTarget deopts unless the target of c is a guest continuation over c.Callee,
// fresh or, when c delivers tags, suspended, and returns the code the call
// enters. A fresh one is marked running, and its reference to the callee moves
// to the callee frame, as Interpreter.start does; a suspended one is restored.
func (m *Machine) resumeTarget(c compile.Resume) asm.VReg {
	deopt := m.Deopt(jit.ClassDeopt)
	slot := m.heap(m.Reg(c.Target))
	m.bnitab(slot, m.layout.Itab, deopt)
	cont := m.data(slot)
	// A continuation over a host body deopts; the flags compare its state
	// with fresh.
	m.ldr(target.X16, cont, m.layout.Fn)
	m.cbnz(target.X16, deopt)
	m.ldState(cont)
	m.Emit(target.CMPI(target.X16, uint16(m.layout.Fresh)))
	if c.Tags == 0 {
		m.bc(target.CondNE, deopt)
		code := m.body(c, cont, deopt)
		m.run(cont)
		return code
	}
	fresh, run := m.Label(), m.Label()
	m.bc(target.CondEQ, fresh)
	m.bcmpi(target.CondNE, target.X16, uint16(m.layout.Suspended), deopt)
	code := m.restore(c, cont)
	m.b(run)
	m.Bind(fresh)
	m.mov(code, m.body(c, cont, deopt))
	m.run(cont)
	m.Bind(run)
	return code
}

// body returns the entry of c.Callee, which the fresh continuation cont must
// hold.
func (m *Machine) body(c compile.Resume, cont asm.VReg, deopt asm.Label) asm.VReg {
	m.ldr(target.X16, cont, m.layout.Held)
	m.bnei(uint64(c.Callee), deopt)
	return m.native(c.Call)
}

// native loads the callee's entry from Context.Natives, and leaves c to the
// interpreter when it has none.
func (m *Machine) native(c compile.Call) asm.VReg {
	code := m.vreg()
	m.ldr(code, Ctx, jit.OffsetNatives)
	m.ldi(target.X16, uint64(c.Callee))
	m.Emit(target.LDRR(code, code, target.X16), target.CBZLabel(code, c.Stub))
	return code
}

// run marks the fresh continuation cont running: the callee frame takes the
// reference it held.
func (m *Machine) run(cont asm.VReg) {
	m.setState(cont, m.layout.Running)
	m.str(target.XZR, cont, m.layout.Held)
}

// pushPrompt pushes the jit.Prompt of c over the callee's record-to-be.
func (m *Machine) pushPrompt(c compile.Resume) {
	m.ldr(target.X16, Ctx, jit.OffsetPrompt)
	m.Emit(target.ADDI(target.X17, target.X27, uint16(jit.SizeofRecord)))
	m.str(target.X17, target.X16, jit.PromptNext)
	m.str(m.Reg(c.Target), target.X16, jit.PromptCont)
	m.tags(target.X16, c)
	m.add(target.X16, target.X16, int64(jit.SizeofPrompt))
	m.str(target.X16, Ctx, jit.OffsetPrompt)
}

// tags writes the tags c delivers and takes to the jit.Prompt at prompt.
func (m *Machine) tags(prompt asm.Reg, c compile.Resume) {
	m.ldi(target.X17, c.Tags)
	takes := asm.Reg(target.X17)
	if c.Takes != c.Tags {
		takes = m.vreg()
		m.ldi(takes, c.Takes)
	}
	m.Emit(target.STP(target.X17, takes, prompt, int16(jit.PromptTags)))
}

// endResume ends c once the callee returned or, when c delivers tags, suspended
// to its prompt, which it pops. The interpreter resumes at Join, with every
// result in the slots of the callee frame.
func (m *Machine) endResume(c compile.Resume) {
	if prompts(c) {
		m.topPrompt(target.X16)
		m.str(target.X16, Ctx, jit.OffsetPrompt)
	}
	if c.Tags != 0 {
		m.receive(c)
		return
	}
	m.consume(c)
	if len(c.Registers) == 0 {
		m.join(c.Call)
		return
	}
	merge := m.Label()
	m.takes(c.Call)
	m.b(merge)
	m.join(c.Call)
	m.Bind(merge)
}

// prompts reports whether c runs under a prompt native code pushes: its body
// may suspend to it.
func prompts(c compile.Resume) bool {
	return c.Tags != 0 || c.Point != nil
}

// topPrompt loads into dst the address of the innermost jit.Prompt.
func (m *Machine) topPrompt(dst asm.Reg) {
	m.ldr(dst, Ctx, jit.OffsetPrompt)
	m.add(dst, dst, -int64(jit.SizeofPrompt))
}

// receive sets the results and the selector of c, whose popped prompt is at
// X16: a return consumes the continuation, a suspension hands over the values
// of one clause, and either leaves the values of every path not taken zero. A
// suspension of a shared handle left a new one in the prompt (engine.prepare),
// so the target is what the prompt holds.
func (m *Machine) receive(c compile.Resume) {
	suspended, merge := m.Label(), m.Label()
	m.ldr(m.Reg(c.Target), target.X16, jit.PromptCont)
	cont := m.container(m.Reg(c.Target))
	m.ldState(cont)
	m.bcmpi(target.CondEQ, target.X16, uint16(m.layout.Suspended), suspended)
	m.deliverReturn(c)
	m.b(merge)

	m.joinAll(c)
	m.b(merge)

	m.Bind(suspended)
	m.deliverClauses(c, cont, merge)
	m.Bind(merge)
}

// deliverReturn consumes the continuation of c and sets its results, the
// clauses' values zero.
func (m *Machine) deliverReturn(c compile.Resume) {
	m.consume(c)
	if len(c.Registers) == 0 {
		m.loads(c.Results, c.Base)
	} else {
		m.takes(c.Call)
	}
	for _, cl := range c.Clauses {
		m.zero(cl.Values)
	}
	m.Const(m.Reg(c.Selector), uint64(len(c.Clauses)))
}

// takes moves the register results of c into its values.
func (m *Machine) takes(c compile.Call) {
	for i, v := range c.Results {
		m.take(m.Reg(v), i)
	}
}

// take moves register-convention register i to v, by v's type and width.
func (m *Machine) take(v asm.Reg, i int) {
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

// register is register-convention register i, 0 or 1.
func register(i int) asm.PReg {
	if i == 1 {
		return target.X1
	}
	return target.X0
}

// deliverClauses sets the values of the clause of the tag cont suspended with,
// the results and every other clause's zero, and branches to merge.
func (m *Machine) deliverClauses(c compile.Resume, cont asm.VReg, merge asm.Label) {
	for i, cl := range c.Clauses {
		next := m.Label()
		if i < len(c.Clauses)-1 {
			m.ldr(target.X16, cont, m.layout.Mark)
			m.bnei(uint64(cl.Bit)+1, next)
		}
		m.zero(c.Results)
		for j, other := range c.Clauses {
			if j != i {
				m.zero(other.Values)
			}
		}
		m.loads(cl.Values, c.Base)
		m.Const(m.Reg(c.Selector), uint64(i))
		m.b(merge)
		m.Bind(next)
	}
}

// consume ends the continuation of c, whose body returned: it releases the
// callee frame's reference to the callee, as Interpreter.leave does, and an
// owned handle, as Interpreter.finish does.
func (m *Machine) consume(c compile.Resume) {
	callee := m.vreg()
	m.Const(callee, uint64(types.BoxRef(c.Callee)))
	m.release(callee)
	m.setState(m.container(m.Reg(c.Target)), m.layout.Consumed)
	if c.Owned {
		m.release(m.Reg(c.Target))
	}
}

// joinAll is join for a RESUME, whose clauses' values the interpreter leaves
// where the results are.
func (m *Machine) joinAll(c compile.Resume) {
	m.join(c.Call)
	for _, cl := range c.Clauses {
		m.loads(cl.Values, c.Base)
	}
}

// join is where the interpreter resumes a call whose results are in the slots
// of the callee frame, and loads them.
func (m *Machine) join(c compile.Call) {
	m.Bind(c.Join)
	m.loads(c.Results, c.Base)
}

// loads loads vs from the slots at base.
func (m *Machine) loads(vs []ssa.Value, base int) {
	for i, v := range vs {
		m.ldr(m.Reg(v), target.X25, uintptr(8*(base+i)))
	}
}

func (m *Machine) zero(vs []ssa.Value) {
	for _, v := range vs {
		m.Const(m.Reg(v), 0)
	}
}

// restore copies the image of the suspended continuation cont in under the
// values c resumes it with, marks it running, and returns the rewind entry of
// its first frame.
func (m *Machine) restore(c compile.Resume, cont asm.VReg) asm.VReg {
	i := m.guardImage(cont, c.Callee, c.Stub)
	m.add(target.X16, target.X16, int64(8*(c.Base+len(c.Args))))
	m.shift(i)
	m.moveUp(c.Base, len(c.Args))
	m.copyImage(i, c.Base)
	end := m.Label()
	m.b(end)
	m.inner(i, m.innermost(i))
	m.Bind(end)
	return i.code
}

// guardImage checks the image of cont and leaves the end of its slots, copied to
// this frame's base, in X16. It has frames, the first of which runs callee
// through callee's own reference, which every image's root frame owns and
// consume releases (a frame whose reference is a function runs that function).
// Each frame's resume point has a rewind entry (Context.Resumes), which guardImage
// writes to the frame's record-to-be, past the one Context.Next names. And the
// records fit below Context.Edge; the call checked room for one already.
func (m *Machine) guardImage(cont asm.VReg, callee int, miss asm.Label) image {
	i := image{cont: cont, miss: miss, nested: m.Label(), checked: m.Label()}
	frames, depth, record, table, code, size := m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg()
	i.depth, i.code, i.size = depth, code, size
	m.fitRecords(i)
	// An image with inner prompts is checked out of line.
	m.ldr(target.X16, i.cont, m.layout.Prompts+jit.OffsetSliceLen)
	m.cbnz(target.X16, i.nested)
	m.Bind(i.checked)
	m.ldr(frames, cont, m.layout.Frames)
	m.ldr(target.X16, frames, m.layout.Frame.Ref)
	m.bnei(uint64(callee), miss)
	m.entries(i, frames, record, table)
	m.ldr(code, target.X27, jit.RecordEntry)
	m.cbz(code, miss)
	m.ldr(size, cont, m.layout.Stack+jit.OffsetSliceLen)
	m.addSlots(target.X16, target.X25, size)
	return i
}

// fitRecords misses unless image i has frames and its records fit below
// Context.Edge.
func (m *Machine) fitRecords(i image) {
	roomy := m.Label()
	m.ldr(i.depth, i.cont, m.layout.Frames+jit.OffsetSliceLen)
	m.cbz(i.depth, i.miss)
	m.bcmpi(target.CondEQ, i.depth, 1, roomy)
	m.Emit(target.LSLI(target.X16, i.depth, log2(jit.SizeofRecord)), target.ADD(target.X16, target.X27, target.X16))
	m.ldr(target.X17, Ctx, jit.OffsetEdge)
	m.bcmp(target.CondHI, target.X16, target.X17, i.miss)
	m.Bind(roomy)
}

// entries writes the rewind entry of each frame of image i to its record at
// record, and misses a frame that has none or bears another mark.
func (m *Machine) entries(i image, frames, record, table asm.VReg) {
	depth, code := i.depth, i.code
	frame := m.Label()
	m.mov(record, target.X27)
	m.ldr(table, Ctx, jit.OffsetResumes)
	m.Bind(frame)
	m.lookupEntry(frames, table, code, i.miss)
	m.named(code)
	m.ldr(target.W17, frames, m.layout.Frame.Mark)
	m.bcmp(target.CondNE, target.W16, target.W17, i.miss)
	m.str(code, record, jit.RecordEntry)
	m.Emit(
		target.ADDI(record, record, uint16(jit.SizeofRecord)),
		target.ADDI(frames, frames, uint16(m.layout.Frame.Size)),
		target.SUBSI(depth, depth, 1),
	)
	m.bc(target.CondNE, frame)
}

// lookupEntry loads into code the rewind entry in the slot of the mark of
// frames, and misses when the slot holds none.
func (m *Machine) lookupEntry(frames, table, code asm.VReg, miss asm.Label) {
	m.ldr(target.W17, frames, m.layout.Frame.Mark)
	m.Emit(target.ANDI(target.X16, target.X17, jit.Rewinds-1), target.LDRR(code, table, target.X16))
	m.cbz(code, miss)
}

// named loads into W16 the mark the rewind entry at code names, whose two
// MARKs carry its halves, the low one first. Opcode bits stay above W16.
func (m *Machine) named(code asm.VReg) {
	m.ldr(target.X16, code, 0)
	m.Emit(
		target.LSRI(target.X17, target.X16, 37), target.LSLI(target.X17, target.X17, 16),
		target.LSRI(target.X16, target.X16, 5), target.ANDI(target.X16, target.X16, 0xFFFF),
		target.ORR(target.X16, target.X16, target.X17),
	)
}

// shift misses unless X16, where the slots of image i and the values under it
// end, is below Context.Top. It leaves in X16 this frame's base moved up by the
// image's size: a value moves from its offset from X25 to the same one from X16.
func (m *Machine) shift(i image) {
	m.btop(i.miss)
	m.addSlots(target.X16, target.X25, i.size)
}

// addSlots sets dst to the address n slots past base, leaving their size in X17.
func (m *Machine) addSlots(dst, base asm.Reg, n asm.VReg) {
	m.Emit(target.LSLI(target.X17, n, 3), target.ADD(dst, base, target.X17))
}

// copyImage copies the slots of image i to base and marks its continuation
// running, with no image. The rewind entries build its frames and prompts.
func (m *Machine) copyImage(i image, base int) {
	data := m.vreg()
	m.ldr(data, i.cont, m.layout.Stack)
	m.add(target.X16, target.X25, int64(8*base))
	m.copy(i.size, data, target.X16)
	m.str(target.XZR, i.cont, m.layout.Stack+jit.OffsetSliceLen)
	m.str(target.XZR, i.cont, m.layout.Frames+jit.OffsetSliceLen)
	m.str(target.XZR, i.cont, m.layout.Prompts+jit.OffsetSliceLen)
	m.setState(i.cont, m.layout.Running)
}

// moveUp moves the n values at slot base from their offsets from X25 to the
// same ones from X16, the last first.
func (m *Machine) moveUp(base, n int) {
	for j := n - 1; j >= 0; j-- {
		at := uintptr(8 * (base + j))
		m.ldr(target.X17, target.X25, at)
		m.str(target.X17, target.X16, at)
	}
}

// innermost starts the check of image i's inner prompts, X16 of them: fewer
// than its frames, as a live prompt's body holds a record, which keeps every
// jit.Prompt they become inside Context.Prompts. slot is where a resumer that
// has not pushed its own prompt pushes it.
func (m *Machine) innermost(i image) nested {
	m.Bind(i.nested)
	n := nested{at: m.vreg(), slot: m.vreg(), left: m.vreg(), frame: m.vreg()}
	m.bcmp(target.CondCS, target.X16, i.depth, i.miss)
	m.mov(n.left, target.X16)
	m.ldr(n.at, i.cont, m.layout.Prompts)
	m.ldr(n.slot, Ctx, jit.OffsetPrompt)
	return n
}

// inner checks each inner prompt n walks: its frame, the root of its body, lies
// above the first and owns a reference to its function, the Callee of
// the first rewind entry (Context.Resumes) keyed by its resumer's ip. It leaves
// each prompt's handle in the jit.Prompt past slot it becomes, which the
// resumer's rewind entry pushes.
func (m *Machine) inner(i image, n nested) {
	loop := m.Label()
	m.Bind(loop)
	m.add(n.slot, n.slot, int64(jit.SizeofPrompt))
	m.rootedFrame(i, n)
	m.ldr(target.X16, n.at, m.layout.Prompt.Cont)
	m.orTag(target.X16, types.KindRef)
	m.str(target.X16, n.slot, jit.PromptCont)
	m.Emit(target.ADDI(n.at, n.at, uint16(m.layout.Prompt.Size)), target.SUBSI(n.left, n.left, 1))
	m.bc(target.CondNE, loop)
	m.b(i.checked)
}

// rootedFrame misses unless the frame of the inner prompt at n.at lies above
// the first frame of image i and owns its reference.
func (m *Machine) rootedFrame(i image, n nested) {
	m.ldr(n.frame, n.at, m.layout.Prompt.FP)
	m.cbz(n.frame, i.miss)
	m.bcmp(target.CondCS, n.frame, i.depth, i.miss)
	frame := m.frameAt(i.cont, n.frame)
	m.Emit(target.LDRB(target.X17, frame, int16(m.layout.Frame.Release)))
	m.cbz(target.X17, i.miss)
}

// guardStruct deopts unless the struct at heap slot addr is of shape.Type.
func (m *Machine) guardStruct(addr asm.VReg, shape ssa.Shape) {
	m.ldr(target.X16, addr, jit.OffsetData)
	m.ldr(target.X16, target.X16, jit.OffsetStructTyp)
	m.bnei(uint64(shape.Type), m.Deopt(jit.ClassDeopt))
}

// guardMap deopts unless the map at heap slot addr has shape's key and element
// kinds and, when shape names the struct type of a reference key, is keyed by a
// struct type: a string map has the same kinds.
func (m *Machine) guardMap(addr asm.VReg, shape ssa.Shape) {
	m.ldr(target.X16, addr, jit.OffsetData)
	m.ldr(target.X16, target.X16, jit.OffsetMapTyp)
	m.Emit(target.LDRH(target.W16, target.X16, int16(jit.OffsetMapTypeKinds)))
	deopt := m.Deopt(jit.ClassDeopt)
	m.bnei(uint64(shape.Key)|uint64(shape.Elem)<<8, deopt)
	if shape.Key != types.KindRef || shape.Type == 0 {
		return
	}
	m.ldr(target.X16, m.data(addr), jit.OffsetMapTyp)
	m.ldr(target.X16, target.X16, jit.OffsetMapTypeKey)
	m.bnei(uint64(jit.TypeItab((*types.StructType)(nil))), deopt)
}

// guardClosure deopts unless the *types.Closure at heap slot addr calls
// shape.Function, has type shape.Type, and holds at least shape.Captures
// upvals.
func (m *Machine) guardClosure(addr asm.VReg, shape ssa.Shape) {
	data := m.data(addr)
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

// walker deopts unless the operand is the only reference to a continuation of
// the module's walker layout, fresh or suspended, with a cursor of family.
func (m *Machine) walker(op ssa.Operation, family uint8, kinds []types.Kind) (step, bool) {
	for i, k := range kinds {
		if m.layout.Itab == 0 || k == types.KindAny || m.Type(op.Results[1+i]) != ssa.TypeOf(k) {
			m.Serve()
			return step{}, false
		}
	}
	handle, deopt := m.Reg(op.Args[0]), m.Deopt(jit.ClassDeopt)
	s := step{kinds: kinds}
	s.exit, s.resume = m.Bridge()
	m.count(handle, deopt)
	m.sole(deopt)
	slot := m.heap(handle)
	m.bnitab(slot, m.layout.Itab, deopt)
	s.c, s.cursor = m.vreg(), m.vreg()
	m.resumable(s, slot, family, deopt)
	return s, true
}

// resumable loads the continuation at slot and its cursor, which deopts unless
// the continuation is fresh or suspended and the cursor of family.
func (m *Machine) resumable(s step, slot asm.VReg, family uint8, deopt asm.Label) {
	steps := m.Label()
	m.ldr(s.c, slot, jit.OffsetData)
	m.ldState(s.c)
	m.bcmpi(target.CondEQ, target.X16, uint16(m.layout.Fresh), steps)
	m.bcmpi(target.CondNE, target.X16, uint16(m.layout.Suspended), deopt)
	m.Bind(steps)
	m.ldr(s.cursor, s.c, m.layout.Cursor)
	m.cbz(s.cursor, deopt)
	m.Emit(target.LDRB(target.X16, s.cursor, int16(m.layout.Family)))
	m.bcmpi(target.CondNE, target.X16, uint16(family), deopt)
}

// nextEntry delivers the next live entry of a map, at the kinds cursor.next
// delivers: an i8 key from its table byte, an i64 raw from its I64 cell. The
// Go step serves a walk that ended, or is at its end, or is of another
// generation (map.clear), or was moved by a rehash since its last step (its
// epoch has a next one), or is over a map of other kinds. The position and the
// started and done flags are written back, never a pointer.
func (m *Machine) nextEntry(op ssa.Operation, s step) {
	table := m.walking(s, op.Shape)
	p, entry := m.scan(s.cursor, table, s.exit)
	m.entryValues(op, s, entry)
	m.walked(s.cursor, p)
}

// walking is the table of the map s walks, once the walk can go on natively:
// not ended, of the same generation and epoch, and of the shape's kinds.
func (m *Machine) walking(s step, shape ssa.Shape) asm.VReg {
	cur, it, table := s.cursor, m.layout.Iterator, m.vreg()
	m.Emit(
		target.LDRB(target.X16, cur, int16(it+jit.OffsetIteratorStarted)), target.LDRB(target.X17, cur, int16(it+jit.OffsetIteratorDone)),
		target.AND(target.X16, target.X16, target.X17),
	)
	m.cbnz(target.X16, s.exit)
	m.ldr(table, cur, it+jit.OffsetIteratorMap)
	m.ldr(target.X16, cur, it+jit.OffsetIteratorGen)
	m.ldr(target.X17, table, jit.OffsetMapGen)
	m.bcmp(target.CondNE, target.X16, target.X17, s.exit)
	m.ldr(target.X16, cur, it+jit.OffsetIteratorEpoch)
	m.ldr(target.X16, target.X16, jit.OffsetEpochNext)
	m.cbnz(target.X16, s.exit)
	m.ldr(target.X16, table, jit.OffsetMapTyp)
	m.Emit(target.LDRH(target.X16, target.X16, int16(jit.OffsetMapTypeKinds)))
	m.bnei(uint64(shape.Key)|uint64(shape.Elem)<<8, s.exit)
	return table
}

// entryValues loads the key and value of the entry at entry into op's results.
func (m *Machine) entryValues(op ssa.Operation, s step, entry asm.VReg) {
	for j, k := range s.kinds {
		dst, at := m.Reg(op.Results[1+j]), uintptr(8*j)
		switch {
		case k == types.KindI64:
			word := m.vreg()
			m.ldr(word, entry, at)
			m.borrowI64(word, dst, s.exit)
		case k == types.KindI8 && j == 0:
			// A table holds an i8 key as its byte, a Boxed value its lane.
			m.Emit(target.LDRSB(dst, entry, int16(at)))
		default:
			m.ldr(dst, entry, at)
		}
	}
}

// walked writes the position p back to the cursor cur, started and not done.
func (m *Machine) walked(cur, p asm.VReg) {
	it := m.layout.Iterator
	m.str(p, cur, it+jit.OffsetIteratorPos)
	m.ldi(target.X16, 1)
	m.Emit(target.STRB(target.X16, cur, int16(it+jit.OffsetIteratorStarted)), target.STRB(target.XZR, cur, int16(it+jit.OffsetIteratorDone)))
}

// scan walks the insertion order of table from cur's position to a live entry,
// and returns the position past it and its slot: order[p] is live while its
// slot is full and points back at p.
func (m *Machine) scan(cur, table asm.VReg, end asm.Label) (p, entry asm.VReg) {
	it := int16(m.layout.Iterator)
	p, used, order, ctrl, pos := m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg()
	loop := m.Label()
	m.Emit(
		target.LDR(p, cur, it+int16(jit.OffsetIteratorPos)), target.LDR(used, table, int16(jit.OffsetMapUsed)),
		target.LDR(order, table, int16(jit.OffsetMapOrder)), target.LDR(ctrl, table, int16(jit.OffsetMapCtrl)),
		target.LDR(pos, table, int16(jit.OffsetMapPos)),
		target.SUBI(p, p, 1),
	)
	m.Bind(loop)
	m.Emit(
		target.ADDI(p, p, 1),
		target.CMP(p, used), target.BCondLabel(target.CondGE, end),
		target.LDRR(target.W16, order, p), target.LDRBR(target.X17, ctrl, target.X16),
		target.TSTI(target.X17, jit.SlotFull), target.BCondLabel(target.CondEQ, loop),
		target.LDRR(target.W17, pos, target.X16), target.CMP(target.X17, p), target.BCondLabel(target.CondNE, loop),
	)
	entry = m.vreg()
	m.Emit(
		target.LDR(entry, table, int16(jit.OffsetMapSlots)), target.LSLI(target.X16, target.X16, 4), target.ADD(entry, entry, target.X16),
		target.ADDI(p, p, 1),
	)
	return p, entry
}

// nextElement delivers the element at the walker's position, after the position
// itself as its index for a pair, and advances the position. The Go step serves
// an array of another representation than the shape's, a HostArray included,
// and a position at the length read at this step, so an append or a removal
// during the walk is seen as Interpreter.arrayGet sees it.
func (m *Machine) nextElement(op ssa.Operation, s step) {
	a := m.walkedArray(op.Shape, s)
	p, dst := m.vreg(), m.Reg(op.Results[len(op.Results)-1])
	m.ldr(p, s.cursor, m.layout.Pos)
	m.bcmp(target.CondGE, p, a.ln, s.exit)
	m.get(address{base: a.ptr, index: p}, a.elem, dst)
	if len(s.kinds) == 2 {
		m.Emit(target.UXTW(m.Reg(op.Results[1]), p))
	}
	m.add(p, p, 1)
	m.str(p, s.cursor, m.layout.Pos)
}

// get loads the element of kind elem at at.
func (m *Machine) get(at address, elem types.Kind, dst asm.Reg) {
	switch {
	case elem == types.KindI8:
		m.Emit(at.row(target.LDRSB, target.LDRSBR, dst))
	case stride(elem) == 1:
		m.Emit(at.row(target.LDRB, target.LDRBR, dst))
	default:
		m.ldx(dst, at)
	}
}

// stride is the element storage width of an array admitting Kind: bool and
// int8 one byte, int32 and float32 four, int64, float64, and a ref's own
// Boxed word eight.
func stride(kind types.Kind) int {
	switch kind {
	case types.KindI1, types.KindI8:
		return 1
	case types.KindI32, types.KindF32:
		return 4
	default:
		return 8
	}
}

// walkedArray is the array s walks, which must be of shape's representation.
func (m *Machine) walkedArray(shape ssa.Shape, s step) array {
	held := m.vreg()
	m.ldr(held, s.cursor, m.layout.Container)
	slot := m.heap(held)
	m.bnitab(slot, itab(shape), s.exit)
	return m.span(m.data(slot), shape.Elem)
}

// span is the array whose heap data word is header: a boxed slice header for a
// scalar Kind's TypedArray[T], or the Elems header embedded in *types.Array for
// KindRef, which it moves header to.
func (m *Machine) span(header asm.VReg, elem types.Kind) array {
	m.elems(header, elem)
	a := array{ptr: m.vreg(), ln: m.vreg(), elem: elem}
	m.ldr(a.ptr, header, 0)
	m.ldr(a.ln, header, jit.OffsetSliceLen)
	return a
}

// stepped ends a step native code took: the walker is suspended, and the
// references it delivered are the results' own.
func (m *Machine) stepped(op ssa.Operation, s step) {
	m.setState(s.c, m.layout.Suspended)
	for j, k := range s.kinds {
		if k == types.KindRef {
			m.retain(m.Reg(op.Results[1+j]))
		}
	}
	m.Const(m.Reg(op.Results[0]), 1)
	m.Bind(s.resume)
}

// hit loads into dst the value of the slot where e's probe found the key.
func (m *Machine) hit(e entry, dst asm.VReg) {
	m.Bind(e.hit)
	m.ldr(dst, e.slot, 8)
}

// miss loads into dst the zero of e's map, where its probe found no key.
func (m *Machine) miss(e entry, dst asm.VReg) {
	m.Bind(e.miss)
	m.ldr(dst, e.data, jit.OffsetMapZero)
}

// keep retains the element dst that native code loaded from e's map.
func (m *Machine) keep(e entry, dst asm.VReg) {
	if e.shape.Elem == types.KindRef {
		m.retain(dst)
	}
	if e.bridges {
		m.Bind(e.resume)
	}
}

// insert fills the slot of t at free, else at index, with k and word, and
// appends it to the order. A full order leaves at exit, for the rehash.
func (m *Machine) insert(t table, k key, index, tag, free, slot, word asm.VReg, exit asm.Label) {
	used, want, limit, order, pos, count := m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg()
	data := t.data
	m.Emit(
		// (used+1)*4 > (mask+1)*3 is the order's capacity, at which Map.insert rehashes.
		target.LDR(used, data, int16(jit.OffsetMapUsed)), target.ADDI(want, used, 1), target.LSLI(want, want, 2),
		target.ADDI(limit, t.mask, 1), target.LSLI(target.X16, limit, 1), target.ADD(limit, limit, target.X16),
		target.CMP(want, limit), target.BCondLabel(target.CondGT, exit),
		target.CMPI(free, 0), target.CSEL(index, free, index, target.CondGE),
		target.STRBR(tag, t.ctrl, index),
		target.LSLI(slot, index, 4), target.ADD(slot, t.slots, slot),
		target.STR(k.word, slot, 0), target.STR(word, slot, 8),
		target.LDR(order, data, int16(jit.OffsetMapOrder)), target.STRWR(index, order, used),
		target.LDR(pos, data, int16(jit.OffsetMapPos)), target.STRWR(used, pos, index),
		target.ADDI(used, used, 1), target.STR(used, data, int16(jit.OffsetMapUsed)),
		target.LDR(count, data, int16(jit.OffsetMapCount)), target.ADDI(count, count, 1), target.STR(count, data, int16(jit.OffsetMapCount)),
	)
}

// overwrite stores word as the value of the full slot at slot, releasing the
// one a map of references replaced.
func (m *Machine) overwrite(elem types.Kind, slot, word asm.VReg) {
	if owns(elem) {
		m.replace(address{base: slot, offset: 8}, word)
		return
	}
	m.str(word, slot, 8)
}

// owns reports whether a map of elements of kind owns references through them:
// a ref, or an i64 that is a reference to a heap-promoted value when it is wide.
func owns(kind types.Kind) bool {
	return kind == types.KindRef || kind == types.KindI64
}

// bury makes the slot e's probe found a tombstone and drops the count.
func (m *Machine) bury(e entry) {
	state, count := m.vreg(), m.vreg()
	m.ldi(state, jit.SlotDead)
	m.Emit(target.STRBR(state, e.table.ctrl, e.index))
	m.ldr(count, e.data, jit.OffsetMapCount)
	m.add(count, count, -1)
	m.str(count, e.data, jit.OffsetMapCount)
}

// find looks the key of op up in its guarded map, as Map.find does, and ends at
// one of the entry's labels.
func (m *Machine) find(op ssa.Operation) (entry, bool) {
	shape, ok := m.guarded(op)
	if !ok {
		return entry{}, false
	}
	if len(op.Results) > 0 && m.Type(op.Results[0]).Kind() != shape.Elem {
		m.Serve()
		return entry{}, false
	}
	e := entry{shape: shape, bridges: m.keyExits(shape, op.Args[1])}
	var exit asm.Label
	if e.bridges {
		exit, e.resume = m.Bridge()
	}
	e.hit, e.miss = m.Label(), m.Label()
	e.data = m.container(m.Reg(op.Args[0]))
	k := m.key(shape, op.Args[1], exit, e.miss)
	e.table = m.table(e.data)
	index, tag := m.home(e.table, k)
	e.index, e.slot = index, m.probe(e.table, k, index, tag, asm.VReg{}, e.hit, e.miss)
	return e, true
}

// guarded is the shape of the map op names, which a guard admitted. It has the
// interpreter perform an operation native code does not serve for its kinds.
func (m *Machine) guarded(op ssa.Operation) (ssa.Shape, bool) {
	shape, ok := m.guards[op.Args[0]]
	var kinds [2]types.Kind
	for i, v := range op.Args[1:] {
		kinds[i] = m.Type(v).Kind()
	}
	if !ok || shape.Form != ssa.FormMap || !shape.Serves(op.Op, kinds[0], kinds[1]) {
		m.Serve()
		return shape, false
	}
	return shape, true
}

// table loads the words of the map table whose data word is data.
func (m *Machine) table(data asm.VReg) table {
	t := table{data: data, ctrl: m.vreg(), slots: m.vreg(), mask: m.vreg()}
	m.Emit(
		target.LDR(t.ctrl, data, int16(jit.OffsetMapCtrl)),
		target.LDR(t.slots, data, int16(jit.OffsetMapSlots)),
		target.LDR(t.mask, data, int16(jit.OffsetMapMask)),
	)
	return t
}

// home is the home slot and control byte of k, as Map.find computes them
// from the hash (base ^ seed) * MapHash: the slot is hash >> shift & mask, and
// the control byte SlotFull with the seven hash bits below the slot's.
func (m *Machine) home(t table, k key) (index, tag asm.VReg) {
	index, tag = m.vreg(), m.vreg()
	m.Emit(target.LDR(target.X16, t.data, int16(jit.OffsetMapSeed)), target.EOR(tag, k.base, target.X16))
	m.ldi(target.X17, jit.MapHash)
	m.Emit(
		target.MUL(tag, tag, target.X17),
		target.LDR(target.X16, t.data, int16(jit.OffsetMapShift)),
		target.LSR(index, tag, target.X16),
		target.AND(index, index, t.mask),
		target.SUBI(target.X16, target.X16, 7),
		target.LSR(tag, tag, target.X16),
		target.ANDI(tag, tag, 0x7F),
		target.ORRI(tag, tag, jit.SlotFull),
	)
	return index, tag
}

// probe walks the table linearly from index, as Map.find does. It branches
// to miss at an empty slot and to hit at a full slot holding k's word, or, for a
// String key, a String of equal content, for a wide i64 key, an I64 cell of
// equal value, or, for a value reference to a struct, one to a struct of equal
// fields: that check runs only on a tag hit of another word. It leaves the
// slot's index in index and its address in the returned register. A slot whose
// control byte is not tag, a dead one included, is passed over. A set passes
// free, holding -1, and probe leaves in it the first dead slot it passed.
func (m *Machine) probe(t table, k key, index, tag, free asm.VReg, hit, miss asm.Label) asm.VReg {
	loop, next := m.Label(), m.Label()
	state, slot, word := m.vreg(), m.vreg(), m.vreg()
	m.Bind(loop)
	m.Emit(
		target.LDRBR(state, t.ctrl, index), target.CBZLabel(state, miss),
		target.CMP(state, tag), target.BCondLabel(target.CondNE, next),
		target.LSLI(slot, index, 4), target.ADD(slot, t.slots, slot),
		target.LDR(word, slot, 0),
	)
	if k.fields == nil {
		m.Emit(target.CMP(word, k.word), target.BCondLabel(target.CondEQ, hit))
	}
	switch {
	case k.record != nil:
		if k.fields == nil {
			m.Emit(target.TSTI(k.word, uint64(types.ValueBit)), target.BCondLabel(target.CondEQ, next))
		}
		m.bnref(word, next)
		m.Emit(target.TSTI(word, uint64(types.ValueBit)), target.BCondLabel(target.CondEQ, next))
		at, fields := m.instance(word, k.record, next, k.exit), k.fields
		if fields == nil {
			fields = m.comparands(k.record, k.ptr, next)
		}
		m.equalFields(k.record, fields, at, next)
		m.b(hit)
	case k.size != (asm.VReg{}):
		m.content(word, k, hit, next)
	}
	m.Bind(next)
	if free != (asm.VReg{}) {
		step := m.Label()
		m.Emit(
			target.CMPI(state, jit.SlotDead), target.BCondLabel(target.CondNE, step),
			target.CMPI(free, 0), target.BCondLabel(target.CondGE, step),
			target.MOV(free, index),
		)
		m.Bind(step)
	}
	m.Emit(target.ADDI(index, index, 1), target.AND(index, index, t.mask), target.BLabel(loop))
	return slot
}

// content branches to hit when the table word word refers to a String of the
// key's bytes, or, for a wide key (size -2), to an I64 cell of its value, and to
// next when it refers to anything else or to other bytes. A map of another
// reference type may hold any reference, so the word is checked, and a key that
// is neither (a mixed key of size -1) matches by word alone; the key's pointer
// is copied since strcmp advances what it is given.
func (m *Machine) content(word asm.VReg, k key, hit, next asm.Label) {
	if k.mixed {
		var text asm.Label
		if !k.scalar {
			text = m.Label()
			m.Emit(target.CMPI(k.size, 0), target.BCondLabel(target.CondGE, text))
		}
		m.Emit(target.CMNI(k.size, 2), target.BCondLabel(target.CondNE, next))
		m.bnref(word, next)
		got := m.vreg()
		m.loadI64(word, got, next)
		m.Emit(target.CMP(got, k.ptr), target.BCondLabel(target.CondEQ, hit), target.BLabel(next))
		if k.scalar {
			return
		}
		m.Bind(text)
	}
	m.bnref(word, next)
	ptr, size := m.text(word, next)
	own := m.vreg()
	m.mov(own, k.ptr)
	m.strcmp([2]asm.VReg{size, k.size}, [2]asm.VReg{ptr, own}, target.CondEQ)
	m.Emit(target.BCondLabel(target.CondEQ, hit))
}

// keyExits reports whether deriving the key of operand v can branch to the
// bridge: a string map's non-constant reference and an any map's reference key.
// Every other key path, a wide i64 included, only branches to nan, and a struct
// key may deopt.
func (m *Machine) keyExits(shape ssa.Shape, v ssa.Value) bool {
	if _, ok := m.keys[v]; ok {
		return false
	}
	kind := m.Type(v).Kind()
	if kind == types.KindRef {
		if o, ok := m.Object(v); ok && o.String != nil {
			return false
		}
	}
	switch shape.Key {
	case types.KindRef:
		return true
	case types.KindAny:
		return kind == types.KindRef
	}
	return false
}

// key derives the table word of operand v, as Map.resolve makes it. A scalar
// is its word in the typed map of its kind (see scalar), and in an any map it
// is the retagged word boxed derives. A constant String operand takes its hash
// from the module (see literal). A NaN never hits, so it branches to nan,
// which a lookup or delete ends and a set bridges through before the table is
// touched. An i64 beyond the inline range is matched by value (see wide). In a
// string map, a reference key is a String's own word hashed by its bytes, and
// anything else, a scalar word, null, or another reference, bridges through
// exit, so the interpreter raises the type mismatch Map.Accepts does before the
// table is touched; an any map takes other references as dispatch does (see
// boxed).
func (m *Machine) key(shape ssa.Shape, v ssa.Value, exit, nan asm.Label) key {
	if op, ok := m.keys[v]; ok {
		return m.virtual(op, nan)
	}
	word := m.Reg(v)
	if record, ok := m.Declared(shape.Index).(*types.StructType); ok && shape.Type != 0 {
		return m.composite(word, record, exit, nan)
	}
	switch shape.Key {
	case types.KindAny:
		if m.Type(v).Kind() == types.KindRef {
			if k, ok := m.literal(v); ok {
				return k
			}
		}
		return m.boxed(word, m.Type(v).Kind(), exit, nan)
	case types.KindRef:
		if k, ok := m.literal(v); ok {
			return k
		}
		m.bnref(word, exit)
		ptr, size := m.text(word, exit)
		return key{word: word, base: m.hash(ptr, size), ptr: ptr, size: size}
	}
	if shape.Key == types.KindI64 {
		return m.wide(word, false)
	}
	k := m.scalar(word, shape.Key, nan)
	return key{word: k, base: k}
}

// composite derives the key of reference operand word to a struct of type
// record, as Heap.hash does: a pointer is its word by identity, and a value
// reference its word hashed by its fields, with a NaN field branching to nan. A
// word that refers to anything else bridges through exit.
func (m *Machine) composite(word asm.VReg, record *types.StructType, exit, nan asm.Label) key {
	m.bnref(word, exit)
	k := key{word: word, base: m.vreg(), ptr: m.instance(word, record, exit, exit), record: record, exit: exit}
	done := m.Label()
	m.mov(k.base, word)
	m.Emit(target.TSTI(word, uint64(types.ValueBit)), target.BCondLabel(target.CondEQ, done))
	m.mov(k.base, m.digest(m.comparands(record, k.ptr, nan)))
	m.Bind(done)
	return k
}

// virtual derives the key op, an OpStructKey, stands for: composite's of a value
// reference to a struct holding op's arguments, each converted as initField does.
// Its state is that of the allocation it replaced, where the interpreter cannot
// serve the lookup alone, so a stored struct of another type deopts.
func (m *Machine) virtual(op ssa.Operation, nan asm.Label) key {
	record := m.Declared(op.Shape.Index).(*types.StructType)
	k := key{record: record, fields: make([]asm.VReg, len(op.Args)), exit: m.Deopt(jit.ClassDeopt)}
	for i, f := range record.Fields {
		switch f.Kind {
		case types.KindI64:
			k.fields[i] = m.Reg(op.Args[i])
		case types.KindF32, types.KindF64:
			k.fields[i] = m.scalar(m.Reg(op.Args[i]), f.Kind, nan)
		default:
			narrow := m.ivreg(asm.Width32)
			m.Emit(target.MOVW(narrow, m.field(op.Args[i], f.Kind)))
			k.fields[i] = m.scalar(narrow, f.Kind, nan)
		}
	}
	k.base = m.digest(k.fields)
	return k
}

// digest mixes the comparands of a struct's fields as Heap.hash does.
func (m *Machine) digest(fields []asm.VReg) asm.VReg {
	k0, k1, lo, sum := m.vreg(), m.vreg(), m.vreg(), m.vreg()
	m.ldi(k0, types.HashMix0)
	m.ldi(k1, types.HashMix1)
	m.ldi(sum, types.Hashkey()^uint64(len(fields)))
	for _, v := range fields {
		m.Emit(
			target.EOR(target.X16, v, k1), target.EOR(target.X17, sum, k0),
			target.MUL(lo, target.X16, target.X17), target.UMULH(sum, target.X16, target.X17), target.EOR(sum, sum, lo),
		)
	}
	return sum
}

// instance is the field data of the struct of type record that reference ref
// names. It branches to miss when ref names no struct, and to other when it
// names one of another type, which may yet equal record.
func (m *Machine) instance(ref asm.Reg, record *types.StructType, miss, other asm.Label) asm.VReg {
	addr := m.heap(ref)
	m.bnitab(addr, jit.Itab((*types.Struct)(nil)), miss)
	data := m.data(addr)
	m.ldr(target.X16, data, jit.OffsetStructTyp)
	m.bnei(uint64(uintptr(unsafe.Pointer(record))), other)
	return m.fields(data)
}

// equalFields branches to miss, with the flags of NE, unless the
// comparands x equal those of the fields at y of a struct of type record, as
// Heap.Equal compares two structs.
func (m *Machine) equalFields(record *types.StructType, x []asm.VReg, y asm.VReg, miss asm.Label) {
	for i, f := range record.Fields {
		m.bcmp(target.CondNE, x[i], m.comparand(y, i, f.Kind, miss), miss)
	}
}

// comparands are the comparands of the fields at base of a struct of type record.
func (m *Machine) comparands(record *types.StructType, base asm.Reg, nan asm.Label) []asm.VReg {
	out := make([]asm.VReg, len(record.Fields))
	for i, f := range record.Fields {
		out[i] = m.comparand(base, i, f.Kind, nan)
	}
	return out
}

// comparand is the word field i of kind k at base compares and hashes by, as
// types.Heap folds it. A NaN branches to nan, with the flags of NE.
func (m *Machine) comparand(base asm.Reg, i int, k types.Kind, nan asm.Label) asm.VReg {
	at := address{base: base, offset: int16(i * 8)}
	var v asm.VReg
	switch k {
	case types.KindF32:
		v = m.fvreg(asm.Width32)
	case types.KindF64:
		v = m.fvreg(asm.Width64)
	case types.KindI64:
		v = m.vreg()
		m.ldx(v, at)
		return v
	default:
		v = m.ivreg(asm.Width32)
	}
	m.ldx(v, at)
	return m.scalar(v, k, nan)
}

// literal derives the key of operand v when it is a constant String, in a map
// of String or any keys: the word and bytes are the dynamic path's, and the hash
// is an immediate, since the operand is known to be that String and no table
// seed is part of the base.
func (m *Machine) literal(v ssa.Value) (key, bool) {
	o, ok := m.Object(v)
	if !ok || o.String == nil {
		return key{}, false
	}
	word := m.Reg(v)
	ptr, size := m.view(m.heap(word))
	base := m.vreg()
	m.ldi(base, o.String.Hash())
	return key{word: word, base: base, ptr: ptr, size: size}, true
}

// boxed derives the table word of operand word of kind in an any map, as
// Map.resolve does for the boxed value: an i1, i8, or i32 retags to an i32
// carrying its payload, so equal integers of any width are one key; a float is
// its boxed bits, an f32 with its tag and -0 folded into +0; an inline i64 is
// its boxed word, and a wide one is matched by value (see wide), since the table
// holds such a key as a heap cell. A reference operand is a boxed value of unknown
// kind, which dispatch derives at run time.
func (m *Machine) boxed(word asm.VReg, kind types.Kind, exit, nan asm.Label) key {
	if kind == types.KindRef {
		return m.dispatch(word, exit, nan)
	}
	tag := func(k asm.VReg, kind types.Kind) key {
		m.orTag(k, kind)
		return key{word: k, base: k}
	}
	switch kind {
	case types.KindI1, types.KindI32:
		return tag(m.scalar(word, kind, nan), types.KindI32)
	case types.KindI8:
		k, low := m.vreg(), m.ivreg(asm.Width32)
		m.Emit(target.SXTB(low, word), target.UXTW(k, low))
		return tag(k, types.KindI32)
	case types.KindI64:
		return m.wide(word, true)
	case types.KindF32:
		return tag(m.scalar(word, kind, nan), types.KindF32)
	}
	k := m.scalar(word, kind, nan)
	return key{word: k, base: k}
}

// scalar derives the table word of scalar operand word of kind, as the typed map
// of that kind stores it: an i32 zero-extends, an i8 keeps its low byte, and an
// i1 is 0 or 1 (a Boxed.Bool is any nonzero payload). A float is its bits, with
// -0 folded into the word of +0 by zeroing a word whose bits below the sign are
// clear; a NaN never hits, so it branches to nan. An i64 is derived by wide.
func (m *Machine) scalar(word asm.VReg, kind types.Kind, nan asm.Label) asm.VReg {
	k := m.vreg()
	switch kind {
	case types.KindI32:
		m.Emit(target.UXTW(k, word))
	case types.KindI8:
		m.Emit(target.UXTB(k, word))
	case types.KindF32:
		m.Emit(target.FCMP(word, word), target.BCondLabel(target.CondVS, nan), target.FMOV(target.W16, word))
		m.Emit(target.TSTI(target.X16, 1<<31-1), target.CSEL(k, target.XZR, target.X16, target.CondEQ))
	case types.KindF64:
		m.Emit(target.FCMP(word, word), target.BCondLabel(target.CondVS, nan), target.FMOV(target.X16, word))
		m.Emit(target.TSTI(target.X16, 1<<63-1), target.CSEL(k, target.XZR, target.X16, target.CondEQ))
	default:
		m.Emit(target.CMPI(word, 0), target.CSET(k, target.CondNE))
	}
	return k
}

// wide derives the key of i64 operand word: inside the inline range it is the
// word a typed i64 map stores, or, tagged, the boxed word an any map does; beyond
// it the table holds the key as an I64 cell, so the key is matched by value: the
// base hash and ptr are the value, the size is -2, and the word is the reserved
// tag 111, which no table holds, so only the probe's content check can hit it.
func (m *Machine) wide(word asm.VReg, tagged bool) key {
	k := key{word: m.vreg(), base: m.vreg(), ptr: word, size: m.vreg(), mixed: true, scalar: true}
	big, done := m.Label(), m.Label()
	m.Emit(target.SBFX(target.X16, word, 0, types.VBits), target.CMP(target.X16, word), target.BCondLabel(target.CondNE, big))
	if tagged {
		m.Emit(target.ANDI(k.word, word, types.VMask))
		m.orTag(k.word, types.KindI64)
	} else {
		m.mov(k.word, word)
	}
	m.Emit(target.MOV(k.base, k.word), target.MOVN(k.size, 0, 0), target.BLabel(done))
	m.Bind(big)
	m.ldi(k.word, types.Mark(types.TMask))
	m.Emit(target.MOV(k.base, word), target.MOVN(k.size, 1, 0))
	m.Bind(done)
	return k
}

// dispatch derives the key of a boxed word of unknown kind (see boxed): a
// scalar is its folded word, a String its word hashed by its bytes, a wide I64
// cell its word by value, and any other pointer its word by identity. A null
// reference, an I64 cell of an inline value, or another value reference bridges
// through exit; a NaN branches to nan. The size starts at -1; a String gives it
// a length and a wide I64 cell -2.
func (m *Machine) dispatch(word asm.Reg, exit, nan asm.Label) key {
	ref, other, ident, done := m.Label(), m.Label(), m.Label(), m.Label()
	k := key{word: m.vreg(), base: m.vreg(), ptr: m.vreg(), size: m.vreg(), mixed: true}
	m.Emit(target.MOVN(k.size, 0, 0), target.MOVZ(k.ptr, 0, 0))
	m.fold(word, k.word, ref, nan)
	m.Emit(target.MOV(k.base, k.word), target.BLabel(done))
	m.Bind(ref)
	m.Emit(target.SBFX(target.X16, word, 0, 32), target.CBZLabel(target.X16, exit))
	ptr, size := m.text(word, other)
	m.Emit(target.MOV(k.ptr, ptr), target.MOV(k.size, size), target.MOV(k.word, word))
	m.Emit(target.MOV(k.base, m.hash(ptr, size)), target.BLabel(done))
	m.Bind(other)
	m.bnei(uint64(jit.Itab(types.I64(0))), ident)
	cell := m.heap(word)
	m.Emit(target.LDR(cell, cell, int16(jit.OffsetData)), target.LDR(cell, cell, 0))
	m.Emit(target.SBFX(target.X16, cell, 0, types.VBits), target.CMP(target.X16, cell), target.BCondLabel(target.CondEQ, exit))
	m.Emit(target.MOV(k.word, word), target.MOV(k.base, cell), target.MOV(k.ptr, cell), target.MOVN(k.size, 1, 0), target.BLabel(done))
	m.Bind(ident)
	m.Emit(target.TSTI(word, uint64(types.ValueBit)), target.BCondLabel(target.CondNE, exit))
	m.Emit(target.MOV(k.word, word), target.MOV(k.base, word))
	m.Bind(done)
	return k
}

// fold writes into dst the word a boxed scalar of unknown kind compares by, as
// types.Heap folds it: an i32, i8, or i1 is an i32, an inline i64 is itself,
// and an f32 or f64 is its bits with -0 folded into +0. Its tag, less that of
// an i32, is 0 or 1 for an i32 or i8, 2 for an i1, -1 for a reference, -2 for an
// inline i64, and -3 for an f32; every other word is an f64, which includes
// +Inf, BoxedNaN at -4, and the reserved tag 111, which is never produced. It
// branches to ref on a reference and to nan, with the flags of NE, on a NaN. A
// float is tested on its bits shifted left past the sign.
func (m *Machine) fold(word asm.Reg, dst asm.VReg, ref, nan asm.Label) {
	f32, small, same, flag, done := m.Label(), m.Label(), m.Label(), m.Label(), m.Label()
	m.Emit(target.LSRI(target.X16, word, types.VBits))
	m.ldi(target.X17, types.Mark(types.KindI32)>>types.VBits)
	m.Emit(
		target.SUB(target.X16, target.X16, target.X17),
		target.CMPI(target.X16, 1), target.BCondLabel(target.CondLS, small),
		target.CMNI(target.X16, 1), target.BCondLabel(target.CondEQ, ref),
		target.CMNI(target.X16, 2), target.BCondLabel(target.CondEQ, same),
		target.CMNI(target.X16, 3), target.BCondLabel(target.CondEQ, f32),
		target.CMPI(target.X16, 2), target.BCondLabel(target.CondEQ, flag),
		target.LSLI(target.X16, word, 1),
	)
	m.ldi(target.X17, 0xFFE0<<48)
	m.Emit(
		target.CMP(target.X16, target.X17), target.BCondLabel(target.CondHI, nan),
		target.CMPI(target.X16, 0), target.CSEL(dst, target.XZR, word, target.CondEQ),
		target.BLabel(done),
	)
	m.Bind(small)
	m.Emit(target.UXTW(dst, word))
	m.orTag(dst, types.KindI32)
	m.b(done)
	m.Bind(flag)
	m.Emit(target.TSTI(word, types.VMask), target.CSET(dst, target.CondNE))
	m.orTag(dst, types.KindI32)
	m.b(done)
	m.Bind(f32)
	m.Emit(target.LSLI(target.X16, word, 33))
	m.ldi(target.X17, 0xFF<<56)
	m.bcmp(target.CondHI, target.X16, target.X17, nan)
	m.ldi(target.X17, types.Mark(types.KindF32))
	m.Emit(target.CMPI(target.X16, 0), target.CSEL(dst, target.X17, word, target.CondEQ))
	m.b(done)
	m.Bind(same)
	m.mov(dst, word)
	m.Bind(done)
}

// hash is String.Hash of the size bytes at ptr, emitted bit for bit: a string of
// 8 or more bytes folds all but its last 8 in 8-byte mixes of the running hash
// and takes its last 8 as a; one of 4 to 7 takes its first and last 4 as a and
// b; one of 1 to 3 packs its first, middle, and last byte into a; and a final
// mix of a and b with the hash yields the result. Every load stays inside the
// string, the tails by backing up from its end.
func (m *Machine) hash(ptr, size asm.VReg) asm.VReg {
	loop, last, short, tiny, fold := m.Label(), m.Label(), m.Label(), m.Label(), m.Label()
	k0, k1, h, lo, hi, end, at, t, u, v, base := m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg()
	m.ldi(k0, types.HashMix0)
	m.ldi(k1, types.HashMix1)
	m.ldi(target.X17, types.Hashkey())
	m.Emit(
		target.EOR(h, target.X17, size), target.MOVZ(lo, 0, 0), target.MOVZ(hi, 0, 0),
		target.CMPI(size, 8), target.BCondLabel(target.CondCC, short),
		// at < end is i+8 < size.
		target.ADD(end, ptr, size), target.SUBI(end, end, 8), target.MOV(at, ptr),
	)
	m.Bind(loop)
	m.Emit(
		target.CMP(at, end), target.BCondLabel(target.CondCS, last),
		target.LDR(t, at, 0), target.EOR(t, t, k1), target.EOR(u, h, k0),
		target.MUL(v, t, u), target.UMULH(h, t, u), target.EOR(h, h, v),
		target.ADDI(at, at, 8), target.BLabel(loop),
	)
	m.Bind(last)
	m.Emit(target.LDR(lo, end, 0), target.BLabel(fold))
	m.Bind(short)
	m.Emit(
		target.CMPI(size, 4), target.BCondLabel(target.CondCC, tiny),
		target.LDR(target.W16, ptr, 0), target.MOV(lo, target.X16),
		target.ADD(t, ptr, size), target.SUBI(t, t, 4), target.LDR(target.W16, t, 0), target.MOV(hi, target.X16),
		target.BLabel(fold),
	)
	m.Bind(tiny)
	m.Emit(
		target.CBZLabel(size, fold),
		target.LDRB(lo, ptr, 0), target.LSLI(lo, lo, 16),
		target.LSRI(t, size, 1), target.LDRBR(t, ptr, t), target.LSLI(t, t, 8), target.ORR(lo, lo, t),
		target.SUBI(t, size, 1), target.LDRBR(t, ptr, t), target.ORR(lo, lo, t),
	)
	m.Bind(fold)
	m.Emit(
		target.EOR(lo, lo, k1), target.EOR(hi, hi, h), target.EOR(hi, hi, k0),
		target.MUL(v, lo, hi), target.UMULH(t, lo, hi), target.EOR(base, v, t),
	)
	return base
}

// compare sets the flags for integers or words x and y, which cond will read;
// a small constant y is an immediate.
func (m *Machine) compare(x, y ssa.Value, cond uint8) {
	a := m.Reg(x)
	switch n, ok := m.immediate(y); {
	case ok && n >= 0:
		m.Emit(target.CMPI(a, uint16(n)))
	case ok && signed(cond):
		// CMN x, c leaves the flags of x - (-c) but its carry, which only an
		// unsigned condition reads.
		m.Emit(target.CMNI(a, uint16(-n)))
	default:
		m.Emit(target.CMP(a, m.Reg(y)))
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
	if m.Type(op.Args[0]) != ssa.TypeRef || op.Shape.Form == ssa.FormNone && cells[op.Shape.Elem] == 0 {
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
	m.bnref(src, miss)
	addr := m.heap(src)
	m.ldr(target.X16, addr, 0)
	for _, kind := range list {
		next := m.Label()
		m.bnei(uint64(kind.itab), next)
		if kind.typ < 0 {
			m.b(hit)
		} else {
			m.Emit(target.LDR(target.X16, addr, int16(jit.OffsetData)), target.LDR(target.X16, target.X16, kind.typ))
			m.ldi(target.X17, uint64(op.Shape.Type))
			m.Emit(target.CMP(target.X16, target.X17), target.BCondLabel(target.CondEQ, hit), target.BLabel(slow))
		}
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
		return []repr{{itab(shape), int16(jit.OffsetStructTyp)}}, false
	case ssa.FormMap:
		return []repr{{itab(shape), int16(jit.OffsetMapTyp)}}, false
	case ssa.FormSignature:
		return []repr{
			{jit.Itab((*types.Function)(nil)), int16(jit.OffsetFunctionTyp)},
			{jit.Itab((*types.Closure)(nil)), int16(jit.OffsetClosureTyp)},
		}, false
	case ssa.FormArray:
		if shape.Elem != types.KindRef && shape.Elem != types.KindAny {
			return []repr{{itab(shape), -1}}, false
		}
		return []repr{{jit.Itab((*types.Array)(nil)), int16(jit.OffsetArrayTyp)}}, false
	case ssa.FormString:
		return []repr{{jit.Itab(types.String("")), -1}}, true
	case ssa.FormError:
		return []repr{{jit.Itab((*types.Error)(nil)), -1}}, true
	}
	return nil, false
}

// itab is the itab of the concrete representation shape admits: TypedArray[T]
// for a scalar Kind, *types.Array for KindRef, *types.Struct when Struct,
// *types.Closure when Function, *types.Map when Map.
func itab(shape ssa.Shape) uintptr {
	switch shape.Form {
	case ssa.FormClosure:
		return jit.Itab((*types.Closure)(nil))
	case ssa.FormStruct:
		return jit.Itab((*types.Struct)(nil))
	case ssa.FormMap:
		return jit.Itab((*types.Map)(nil))
	}
	switch shape.Elem {
	case types.KindI1:
		return jit.Itab(types.TypedArray[bool](nil))
	case types.KindI8:
		return jit.Itab(types.TypedArray[int8](nil))
	case types.KindI32:
		return jit.Itab(types.TypedArray[int32](nil))
	case types.KindI64:
		return jit.Itab(types.TypedArray[int64](nil))
	case types.KindF32:
		return jit.Itab(types.TypedArray[float32](nil))
	case types.KindF64:
		return jit.Itab(types.TypedArray[float64](nil))
	case types.KindRef:
		return jit.Itab((*types.Array)(nil))
	}
	return 0
}

// unbox unboxes into dst the i1, i8, i32, f32, or f64 of kind k that kind
// admitted in src: an inline payload is the low 32 bits of a narrow or f32
// word and the whole word of an f64, as types.Boxed.Word reads it; a heap
// cell's data word points at the Go value, loaded at its own width. X16 is
// scratch.
func (m *Machine) unbox(src, dst asm.Reg, k types.Kind) {
	inline, done := m.Label(), m.Label()
	m.bnref(src, inline)
	heap := m.heap(src)
	m.ldr(target.X16, heap, jit.OffsetData)
	switch k {
	case types.KindI1:
		m.Emit(target.LDRB(dst, target.X16, 0))
	case types.KindI8:
		m.Emit(target.LDRSB(dst, target.X16, 0))
	default:
		m.ldr(dst, target.X16, 0)
	}
	m.b(done)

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
	m.tag(src, k, hit)
	m.bnei(types.Mark(types.KindRef)>>types.VBits, miss)
	heap := m.heap(src)
	m.bnitab(heap, cells[k], miss)
	m.Bind(hit)
}

// tag branches to hit when the boxed word src holds scalar kind k inline, as
// types.Boxed.Kind reads it, and falls through with the word's tag in X16
// otherwise. X16 and X17 are scratch.
func (m *Machine) tag(src asm.Reg, k types.Kind, hit asm.Label) {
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

// text loads the bytes of the String ref refers to: its data pointer and its
// size. It branches to miss when ref refers to anything else, null included,
// with the heap slot's itab in X16.
func (m *Machine) text(ref asm.Reg, miss asm.Label) (ptr, size asm.VReg) {
	addr := m.heap(ref)
	m.bnitab(addr, jit.Itab(types.String("")), miss)
	return m.view(addr)
}

// view loads the bytes of the String in the heap slot at addr: its data pointer
// and its size.
func (m *Machine) view(addr asm.VReg) (ptr, size asm.VReg) {
	data := m.vreg()
	size, ptr = m.vreg(), m.vreg()
	m.Emit(
		target.LDR(data, addr, int16(jit.OffsetData)),
		target.LDR(size, data, int16(jit.OffsetStringLen)),
		target.LDR(ptr, data, 0),
	)
	return ptr, size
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
	at := address{base: base, offset: int16(i * 8)}
	if i > imm12 {
		index := m.vreg()
		m.ldi(index, uint64(i))
		at = address{base: m.offset(base, index, 3)}
	}
	if k == types.KindRef {
		m.retain(m.Reg(v))
	}
	m.stx(m.field(v, k), at)
}

// declaredAt addresses the field op names by the runtime field table of its
// struct: it traps on an index past it, and deopts a field of another declared
// kind than kind.
func (m *Machine) declaredAt(op ssa.Operation, kind types.Kind) address {
	data := m.container(m.Reg(op.Args[0]))
	typ := m.vreg()
	m.ldr(typ, data, jit.OffsetStructTyp)
	length := m.vreg()
	m.ldr(length, typ, jit.OffsetStructTypeFields+jit.OffsetSliceLen)
	idx := m.index(m.Reg(op.Args[1]), length)
	m.bnkind(typ, idx, kind)
	return address{base: m.offset(m.fields(data), idx, 3)}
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
func (m *Machine) setField(at address, v ssa.Value, k types.Kind) {
	val := m.field(v, k)
	if k == types.KindRef {
		m.replace(at, val)
		return
	}
	m.stx(val, at)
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
func (m *Machine) fieldAt(op ssa.Operation, size int) address {
	at := address{base: m.fields(m.container(m.Reg(op.Args[0])))}
	if c, ok := m.Word(op.Args[1]); ok && int32(c) >= 0 && int(int32(c))*8/size <= imm12 {
		at.offset = int16(c * 8)
		return at
	}
	idx := m.vreg()
	m.Emit(target.SXTW(idx, m.Reg(op.Args[1])))
	at.base = m.offset(at.base, idx, 3)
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
			m.nonzero(target.X16, target.W16)
		} else {
			m.nonzero(target.X16, src)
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
	return units[op.Op]
}
