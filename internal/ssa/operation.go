package ssa

import (
	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

// Operation is one SSA instruction.
type Operation struct {
	// Op identifies the IR operation.
	Op Op
	// Cond is the condition of a compare operation.
	Cond Cond
	// Code identifies the guest opcode for OpExec.
	Code instr.Opcode
	// Slot identifies storage for OpLoad/OpStore.
	Slot Slot
	// Const is the value for OpConst: the result type's native word (i1 0/1,
	// i8/i32/f32 a zero-extended 32-bit lane, i64/f64 the full 64 bits, ref a
	// types.Boxed word). An OpExec of an Immediate opcode holds that operand,
	// an OpNext the index of the walker's tag in the program's tag table, an
	// OpCall of FormResume the tags its prompt delivers, bit t for the tag at
	// index t, and an OpCall of FormSuspend the index of its tag.
	Const uint64
	// Shape is the admitted specialization.
	Shape Shape
	// Frames is the deoptimization frame chain.
	Frames []Frame

	// Args are operation inputs.
	Args []Value
	// State identifies the resume state.
	State Value
	// Source is the opaque front-end source id of the bytecode instruction the
	// operation came from, 0 for none (see instr.Position).
	Source uint32
	// Results are operation outputs.
	Results []Value
}

// Terminator ends a block and selects successors.
type Terminator struct {
	// Term identifies the terminator.
	Term Term
	// Args are values passed to the successor.
	Args []Value
	// State identifies the resume state.
	State Value
	// Source is the opaque front-end source id of the bytecode instruction the
	// terminator came from, 0 for none (see instr.Position).
	Source uint32
	// Edges identify successor blocks and arguments.
	Edges []Edge
	// Fallback marks a TermExit taken where no speculation failed: the code
	// the exit leaves for is simply not native, so no feedback can change it.
	// The interpreter accounts it as jit.ClassFallback, which this package,
	// below jit, cannot name.
	Fallback bool
}

// Edge names a successor and its block arguments.
type Edge struct {
	// Block is the successor id.
	Block int
	// Args are the values bound to the successor's params.
	Args []Value
}

// Op identifies an SSA operation.
type Op uint8

// Term identifies a block terminator.
type Term uint8

// Cond identifies the relation a compare operation tests; the zero Cond is
// none.
type Cond uint8

// Slot identifies one interpreter storage location.
type Slot struct {
	// Space identifies the storage class.
	Space Space
	// Base identifies the frame base.
	Base int
	// Index identifies the slot.
	Index int
}

// Shape describes the specialization a guard admits, a call carries, or a
// container allocation names. Form selects which fields apply: FormArray an
// array whose elements are of Elem in its canonical representation
// (types.TypedArray[T] for a scalar kind, *types.Array for KindRef);
// FormMap a *types.Map of key kind Key and element kind Elem, and, with Type
// and Index, the struct type of the reference key an operation on it takes;
// FormStruct a *types.Struct of struct type Type; FormClosure a
// *types.Closure over Function of function type Type holding at least
// Captures upvals. An array.new_default or struct.new_default names the
// declared type it allocates by a FormArray or FormStruct, and a struct.key
// the one it refers to by a FormStruct. A ref.cmp of two
// references to a struct type names it by a FormStruct. A call whose
// callee is unknown carries FormSignature: Type alone, the function type
// every callee shares. A call that is a RESUME or RESUME_THROW of a
// continuation carries FormResume: its callee argument is the
// continuation's handle, and Function the plain function the continuation's
// body runs natively, 0 when the interpreter serves the instruction; its
// Results are the body's returns, then, for each tag Const delivers in bit
// order, the tag's params and the handle its clause takes, and, with Const
// nonzero, last the selector: the index of the delivered tag taken, or the
// delivered tag count on a return. A call that is a
// SUSPEND carries FormSuspend and has no callee argument: its Args are the
// tag's params, its Results the tag's returns, which a resumption delivers,
// and Const the tag's index in the program's tag table; the frame leaves for
// its resumer's clause there and continues past it once resumed. A ref.test or ref.cast names the type it
// checks by Index, and a scalar type by its kind in Elem; a reference type is
// its Form: FormArray (Elem the element kind, Type the *types.ArrayType),
// FormMap (Key, Elem, and Type the *types.MapType), FormStruct, FormSignature
// (the function type, which a *types.Function or *types.Closure admits),
// FormString a types.String, FormError a *types.Error, and FormAny any; any
// other reference type has FormNone. The zero Shape is none.
type Shape struct {
	// Form identifies the admitted representation.
	Form Form
	// Key is the key kind of a FormMap.
	Key types.Kind
	// Elem is the element kind of a FormArray or FormMap, or the declared kind
	// of the field a specialized struct.set writes.
	Elem types.Kind
	// Type identifies the struct type of a FormStruct, the function type of
	// a FormClosure or FormSignature, or that of a FormResume's
	// continuation: its body's own while the continuation is fresh, its
	// arguments the body's params.
	Type uintptr
	// Function is the address of the function a FormClosure or FormResume
	// calls, 0 for a FormResume the interpreter serves.
	Function int
	// Captures is the upvals count a FormClosure holds at least.
	Captures int
	// Index is the index of the declared type in the program's type table,
	// for the FormArray or FormStruct an allocation, struct key, type test,
	// cast, or comparison names, and the key's struct type of a FormMap.
	Index int
}

// Form identifies the representation a Shape admits.
type Form uint8

// Frame materializes one interpreter frame for deoptimization.
type Frame struct {
	// Address identifies the function slot.
	Address int
	// Base is the frame base offset.
	Base int
	// IP is the resume offset.
	IP int
	// Returns is the result count.
	Returns int
	// Stack is the frame operand stack.
	Stack []Operand
	// Locals are promoted slot values, saved only for deoptimization.
	Locals []Local
}

// Local is a promoted frame slot value.
type Local struct {
	// Index identifies the slot.
	Index int
	// Value is written back to the slot on deoptimization.
	Value Value
}

// Operand is one deoptimization stack entry.
type Operand struct {
	// Value is the stack value.
	Value Value
	// Owned reports whether the entry carries its reference count.
	Owned bool
}

// Space identifies interpreter storage.
type Space uint8

// effect is what a modelled operation touches; OpExec answers from its opcode.
type effect struct {
	reads, writes instr.Effect
	traps         bool
}

const (
	// OpConst yields its Const word.
	OpConst Op = iota
	// OpExec performs the guest opcode Code, which no other operation models.
	OpExec
	OpLoad
	OpStore
	// OpGuardKind unboxes its argument as its result's scalar kind: a boxed
	// ref word falls through only when it is an inline word of exactly that
	// kind, else it deopts; a Ref-tagged word is never admitted, since a heap
	// cell has an identity a raw value would lose. An i64 argument is a raw
	// slot word, which unboxes to i64.
	OpGuardKind
	OpGuardShape
	// OpGuardBounds deopts unless its first argument is at most its second,
	// signed: the bound a loop keeps its indexes below fits an array length.
	OpGuardBounds
	OpGuardValue
	OpRefRetain
	OpRefRelease
	OpState
	// OpArrayView is its argument, a guarded array, whose element pointer and
	// length array ops naming the result read as of the view: nothing
	// between them may resize or replace the array.
	OpArrayView
	// OpArrayBound is its first argument, an index proven within [0, length) of
	// the view its second argument names; array ops indexed by the result
	// check no bounds.
	OpArrayBound
	// OpStructKey is a value reference to a struct of its Shape's type holding
	// its arguments, one per field, that no object stands behind: only an
	// OpMapGet or OpMapLookup takes it, as the key, and no state names it.
	OpStructKey
	// OpBox is its one scalar argument as an owned boxed reference: an i64
	// outside the inline range becomes a fresh heap cell with count 1, as
	// stack-code boxing makes it. It writes the heap, so no two boxes merge or
	// hoist: the owner of each result releases it once.
	OpBox

	OpSelect
	OpCall

	OpIntAdd
	OpIntSub
	OpIntMul
	OpIntSDiv
	OpIntUDiv
	OpIntSRem
	OpIntURem
	OpIntAnd
	OpIntOr
	OpIntXor
	OpIntShl
	OpIntAShr
	OpIntLShr
	OpIntRotl
	OpIntRotr
	OpIntClz
	OpIntCtz
	OpIntPopcnt
	OpIntSExt8
	OpIntSExt16
	OpIntSExt32
	OpIntCmp
	OpIntSExt
	OpIntZExt
	OpIntWrap
	// OpIntNarrow is its argument, an i1, i8 or i32, as a place declared another
	// of the three holds it: wrapped to an i8, or an i1 that it is not zero.
	OpIntNarrow
	OpIntSIToFP
	OpIntUIToFP
	OpIntBitcast
	// OpIntSAddOvf, OpIntSSubOvf, and OpIntSMulOvf yield the wrapped result of
	// their two lanes and an i1 set when the exact signed result does not fit;
	// OpIntUAddOvf, OpIntUSubOvf, and OpIntUMulOvf the same for the unsigned.
	OpIntSAddOvf
	OpIntSSubOvf
	OpIntSMulOvf
	OpIntUAddOvf
	OpIntUSubOvf
	OpIntUMulOvf

	OpFloatAdd
	OpFloatSub
	OpFloatMul
	OpFloatDiv
	OpFloatMin
	OpFloatMax
	OpFloatCopysign
	OpFloatNeg
	OpFloatAbs
	OpFloatSqrt
	OpFloatCeil
	OpFloatFloor
	OpFloatTrunc
	OpFloatNearest
	OpFloatCmp
	OpFloatFPExt
	OpFloatFPTrunc
	OpFloatFPToSISat
	OpFloatFPToUISat
	OpFloatBitcast

	OpRefCmp
	OpRefIsNull
	OpRefTest
	OpRefCast
	OpRefToValue
	OpRefToPointer

	OpStringCmp
	OpStringLen

	OpArrayNewDefault
	OpArrayGet
	OpArraySet
	OpArrayLen

	OpStructNewDefault
	OpStructGet
	OpStructSet

	OpMapLen
	OpMapGet
	OpMapLookup
	OpMapSet
	OpMapDelete
	// OpNext steps the built-in walker its argument holds, as a RESUME whose
	// clause takes the walker's tag: its first result is i1 1 with the
	// element's values in the rest, or 0 at the end of the walk, which consumes
	// the walker and the argument's reference. Shape is the container's
	// declared type when the translator knows it.
	OpNext
)

const (
	TermJump Term = iota
	TermBrIf
	TermBrTable
	TermReturn
	TermComplete
	TermExit
	// TermUnreachable ends a block whose last operation never returns (a
	// THROW or UNREACHABLE trap): no path reaches it, so it passes, returns,
	// and releases nothing.
	TermUnreachable
)

const (
	// CondEQ and the following integer conditions compare lanes; the S
	// conditions read them signed and the U conditions unsigned.
	CondEQ Cond = iota + 1
	CondNE
	CondSLT
	CondSLE
	CondSGT
	CondSGE
	CondULT
	CondULE
	CondUGT
	CondUGE

	// CondOEQ and the following float conditions are ordered: false when
	// either operand is NaN.
	CondOEQ
	CondONE
	CondOLT
	CondOLE
	CondOGT
	CondOGE
	// CondUEQ and the following float conditions are unordered: true when
	// either operand is NaN. They exist so every condition has an inverse.
	CondUEQ
	CondUNE
	CondUNLT
	CondUNLE
	CondUNGT
	CondUNGE
)

const (
	FormNone Form = iota
	FormArray
	FormMap
	FormStruct
	FormClosure
	FormSignature
	FormString
	FormError
	FormAny
	FormResume
	FormSuspend
)

const (
	SpaceLocal Space = iota
	SpaceGlobal
	SpaceUpval
)

var opNames = [...]string{
	OpConst: "const", OpExec: "exec", OpLoad: "load", OpStore: "store",
	OpGuardKind: "guard.kind", OpGuardShape: "guard.shape", OpGuardBounds: "guard.bounds", OpGuardValue: "guard.value",
	OpRefRetain: "ref.retain", OpRefRelease: "ref.release", OpState: "state",
	OpArrayView: "array.view", OpArrayBound: "array.bound", OpStructKey: "struct.key", OpBox: "box",
	OpSelect: "select", OpCall: "call",
	OpIntAdd: "int.add", OpIntSub: "int.sub", OpIntMul: "int.mul", OpIntSDiv: "int.sdiv", OpIntUDiv: "int.udiv",
	OpIntSRem: "int.srem", OpIntURem: "int.urem", OpIntAnd: "int.and", OpIntOr: "int.or", OpIntXor: "int.xor",
	OpIntShl: "int.shl", OpIntAShr: "int.ashr", OpIntLShr: "int.lshr", OpIntRotl: "int.rotl", OpIntRotr: "int.rotr",
	OpIntClz: "int.clz", OpIntCtz: "int.ctz", OpIntPopcnt: "int.popcnt",
	OpIntSExt8: "int.sext8", OpIntSExt16: "int.sext16", OpIntSExt32: "int.sext32",
	OpIntCmp: "int.cmp", OpIntSExt: "int.sext", OpIntZExt: "int.zext", OpIntWrap: "int.wrap", OpIntNarrow: "int.narrow",
	OpIntSIToFP: "int.sitofp", OpIntUIToFP: "int.uitofp", OpIntBitcast: "int.bitcast",
	OpIntSAddOvf: "int.sadd_ovf", OpIntSSubOvf: "int.ssub_ovf", OpIntSMulOvf: "int.smul_ovf",
	OpIntUAddOvf: "int.uadd_ovf", OpIntUSubOvf: "int.usub_ovf", OpIntUMulOvf: "int.umul_ovf",
	OpFloatAdd: "float.add", OpFloatSub: "float.sub", OpFloatMul: "float.mul", OpFloatDiv: "float.div",
	OpFloatMin: "float.min", OpFloatMax: "float.max", OpFloatCopysign: "float.copysign",
	OpFloatNeg: "float.neg", OpFloatAbs: "float.abs", OpFloatSqrt: "float.sqrt",
	OpFloatCeil: "float.ceil", OpFloatFloor: "float.floor", OpFloatTrunc: "float.trunc", OpFloatNearest: "float.nearest",
	OpFloatCmp: "float.cmp", OpFloatFPExt: "float.fpext", OpFloatFPTrunc: "float.fptrunc",
	OpFloatFPToSISat: "float.fptosi.sat", OpFloatFPToUISat: "float.fptoui.sat", OpFloatBitcast: "float.bitcast",
	OpRefCmp: "ref.cmp", OpRefIsNull: "ref.is_null", OpRefTest: "ref.test", OpRefCast: "ref.cast",
	OpRefToValue: "ref.to_value", OpRefToPointer: "ref.to_pointer",
	OpStringCmp: "string.cmp", OpStringLen: "string.len",
	OpArrayNewDefault: "array.new_default", OpArrayGet: "array.get", OpArraySet: "array.set", OpArrayLen: "array.len",
	OpStructNewDefault: "struct.new_default", OpStructGet: "struct.get", OpStructSet: "struct.set",
	OpMapLen: "map.len", OpMapGet: "map.get", OpMapLookup: "map.lookup", OpMapSet: "map.set", OpMapDelete: "map.delete",
	OpNext: "next",
}

var termNames = [...]string{
	TermJump: "jump", TermBrIf: "brif", TermBrTable: "br_table",
	TermReturn: "return", TermComplete: "complete", TermExit: "exit",
	TermUnreachable: "unreachable",
}

var condNames = [...]string{
	CondEQ: "eq", CondNE: "ne", CondSLT: "slt", CondSLE: "sle", CondSGT: "sgt", CondSGE: "sge",
	CondULT: "ult", CondULE: "ule", CondUGT: "ugt", CondUGE: "uge",
	CondOEQ: "oeq", CondONE: "one", CondOLT: "olt", CondOLE: "ole", CondOGT: "ogt", CondOGE: "oge",
	CondUEQ: "ueq", CondUNE: "une", CondUNLT: "ult", CondUNLE: "ule", CondUNGT: "ugt", CondUNGE: "uge",
}

// inverses maps each condition to the one true exactly when it is false,
// NaN operands included.
var inverses = [...]Cond{
	CondEQ: CondNE, CondNE: CondEQ,
	CondSLT: CondSGE, CondSGE: CondSLT, CondSLE: CondSGT, CondSGT: CondSLE,
	CondULT: CondUGE, CondUGE: CondULT, CondULE: CondUGT, CondUGT: CondULE,
	CondOEQ: CondUNE, CondUNE: CondOEQ, CondONE: CondUEQ, CondUEQ: CondONE,
	CondOLT: CondUNGE, CondUNGE: CondOLT, CondOLE: CondUNGT, CondUNGT: CondOLE,
	CondOGT: CondUNLE, CondUNLE: CondOGT, CondOGE: CondUNLT, CondUNLT: CondOGE,
}

// mirrors maps each condition to the one that holds of the swapped operands.
var mirrors = [...]Cond{
	CondSLT: CondSGT, CondSGT: CondSLT, CondSLE: CondSGE, CondSGE: CondSLE,
	CondULT: CondUGT, CondUGT: CondULT, CondULE: CondUGE, CondUGE: CondULE,
	CondOLT: CondOGT, CondOGT: CondOLT, CondOLE: CondOGE, CondOGE: CondOLE,
	CondUNLT: CondUNGT, CondUNGT: CondUNLT, CondUNLE: CondUNGE, CondUNGE: CondUNLE,
}

var effects = [OpNext + 1]effect{
	OpIntSDiv: {traps: true}, OpIntUDiv: {traps: true}, OpIntSRem: {traps: true}, OpIntURem: {traps: true},
	OpFloatDiv:         {traps: true},
	OpBox:              {writes: instr.Heap},
	OpCall:             {reads: instr.Global | instr.Upval | instr.Heap, writes: instr.Global | instr.Upval | instr.Heap | instr.Frame | instr.Branch},
	OpRefTest:          {reads: instr.Heap},
	OpRefCast:          {reads: instr.Heap, traps: true},
	OpRefCmp:           {reads: instr.Heap, traps: true},
	OpRefToValue:       {reads: instr.Heap, traps: true},
	OpRefToPointer:     {reads: instr.Heap, traps: true},
	OpStringCmp:        {reads: instr.Heap},
	OpStringLen:        {reads: instr.Heap},
	OpArrayNewDefault:  {writes: instr.Heap},
	OpArrayGet:         {reads: instr.Heap},
	OpArraySet:         {reads: instr.Heap, writes: instr.Heap},
	OpArrayLen:         {reads: instr.Heap},
	OpStructNewDefault: {writes: instr.Heap},
	OpStructGet:        {reads: instr.Heap},
	OpStructSet:        {reads: instr.Heap, writes: instr.Heap},
	OpMapLen:           {reads: instr.Heap},
	OpMapGet:           {reads: instr.Heap},
	OpMapLookup:        {reads: instr.Heap},
	OpMapSet:           {reads: instr.Heap, writes: instr.Heap},
	OpMapDelete:        {reads: instr.Heap, writes: instr.Heap},
	OpNext:             {reads: instr.Heap, writes: instr.Heap, traps: true},
}

// Immediate reports whether an OpExec of code holds code's one immediate
// operand in Const: the tag of a *.iter, or the constant of a closure.new.
func Immediate(code instr.Opcode) bool {
	switch code {
	case instr.CLOSURE_NEW, instr.MAP_ITER, instr.ARRAY_ITER, instr.STRING_ITER:
		return true
	default:
		return false
	}
}

// Reads returns the machine parts o reads. OpLoad and OpStore touch the
// storage their Slot names, which Reads and Writes leave out.
func (o Operation) Reads() instr.Effect {
	switch o.Op {
	case OpExec:
		return instr.TypeOf(o.Code).Reads
	default:
		return effects[o.Op].reads
	}
}

// Writes returns the machine parts o writes.
func (o Operation) Writes() instr.Effect {
	switch o.Op {
	case OpExec:
		return instr.TypeOf(o.Code).Writes
	default:
		return effects[o.Op].writes
	}
}

// Traps reports whether o raises a trap for some operand values.
func (o Operation) Traps() bool {
	if o.Op == OpExec {
		return o.Code.Traps()
	}
	return effects[o.Op].traps
}

// Pure reports whether o computes its results from its operands alone: it
// touches no other part of the machine, yields a value, and observes no
// position, so two occurrences with equal operands compute equal results. A
// trapping operation can be pure; Traps tells whether it may be removed.
func (o Operation) Pure() bool {
	switch o.Op {
	case OpExec:
		return o.Code.IsPure()
	case OpGuardKind, OpGuardShape, OpGuardBounds, OpGuardValue, OpRefRetain, OpRefRelease, OpState, OpLoad, OpStore, OpArrayView, OpArrayBound, OpStructKey:
		return false
	default:
		return len(o.Results) > 0 && o.Reads() == 0 && o.Writes() == 0
	}
}

// Uses returns every value o reads: its Args, the values its Frames keep, and
// its State.
func (o Operation) Uses() []Value {
	values := append([]Value(nil), o.Args...)
	for _, frame := range o.Frames {
		for _, operand := range frame.Stack {
			values = append(values, operand.Value)
		}
		for _, local := range frame.Locals {
			values = append(values, local.Value)
		}
	}
	if o.State != NoValue {
		values = append(values, o.State)
	}
	return values
}

// Uses returns every value t reads: its Args, the Args of its Edges, and its
// State.
func (t Terminator) Uses() []Value {
	values := append([]Value(nil), t.Args...)
	for _, edge := range t.Edges {
		values = append(values, edge.Args...)
	}
	if t.State != NoValue {
		values = append(values, t.State)
	}
	return values
}

// Data reports whether o is a data operation: OpSelect, OpCall, OpNext, or one
// of the int, float, ref, string, array, struct, or map operations that mirror
// a guest opcode. OpExec performs the opcodes none of them models.
func (o Op) Data() bool {
	return o >= OpSelect && o <= OpNext
}

// Invert returns the condition true exactly when c is false.
func (c Cond) Invert() Cond {
	if int(c) >= len(inverses) || inverses[c] == 0 {
		return c
	}
	return inverses[c]
}

// Swap returns the condition that holds of b and a exactly when c holds of a
// and b.
func (c Cond) Swap() Cond {
	if int(c) >= len(mirrors) || mirrors[c] == 0 {
		return c
	}
	return mirrors[c]
}

// Serves reports whether native code lowers op on a map this shape admits,
// given the kinds of its key and value operands (ignored by an operation without
// them): the key kind is an integer, f32, f64, or reference held in its key
// kind's register class (a reference key is a string's), or any, which takes an
// operand of every kind, and an element or value fits one register, which
// excludes an i64, whose boxed word may be a reference to a heap-promoted value.
// Translation guards a map only for an operation Serves accepts, and the
// lowering lowers exactly those.
func (s Shape) Serves(op Op, key, value types.Kind) bool {
	if s.Form != FormMap {
		return false
	}
	switch s.Key {
	case types.KindI1, types.KindI8, types.KindI32, types.KindI64, types.KindF32, types.KindF64, types.KindRef, types.KindAny:
	default:
		return false
	}
	if op == OpMapLen {
		return true
	}
	switch s.Key {
	case types.KindAny:
	case types.KindI1, types.KindI8, types.KindI32:
		if key != types.KindI1 && key != types.KindI8 && key != types.KindI32 {
			return false
		}
	default:
		if key != s.Key {
			return false
		}
	}
	var held types.Kind
	switch op {
	case OpMapGet, OpMapLookup:
		held = s.Elem
	case OpMapSet:
		held = value
	default:
		return true
	}
	switch held {
	case types.KindI1, types.KindI8, types.KindI32, types.KindF32, types.KindF64, types.KindRef:
		return true
	}
	return false
}

// String returns the operation name.
func (o Op) String() string {
	if int(o) >= len(opNames) || opNames[o] == "" {
		return "invalid"
	}
	return opNames[o]
}

// String returns the terminator name.
func (t Term) String() string {
	if int(t) >= len(termNames) {
		return "invalid"
	}
	return termNames[t]
}

// String returns the condition name.
func (c Cond) String() string {
	if int(c) >= len(condNames) || condNames[c] == "" {
		return "invalid"
	}
	return condNames[c]
}

// String returns the form name.
func (f Form) String() string {
	switch f {
	case FormNone:
		return "none"
	case FormArray:
		return "array"
	case FormMap:
		return "map"
	case FormStruct:
		return "struct"
	case FormClosure:
		return "closure"
	case FormSignature:
		return "signature"
	case FormString:
		return "string"
	case FormError:
		return "error"
	case FormAny:
		return "any"
	case FormResume:
		return "resume"
	case FormSuspend:
		return "suspend"
	default:
		return "invalid"
	}
}

// String returns the storage name.
func (s Space) String() string {
	switch s {
	case SpaceLocal:
		return "local"
	case SpaceGlobal:
		return "global"
	case SpaceUpval:
		return "upval"
	default:
		return "invalid"
	}
}

// float reports whether c compares floats.
func (c Cond) float() bool {
	return c >= CondOEQ && c <= CondUNGE
}

func (o Operation) name() string {
	switch o.Op {
	case OpExec:
		return "exec " + instr.TypeOf(o.Code).Mnemonic
	case OpIntCmp, OpFloatCmp, OpRefCmp, OpStringCmp:
		return o.Op.String() + " " + o.Cond.String()
	default:
		return o.Op.String()
	}
}
