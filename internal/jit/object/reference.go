package object

import (
	"unsafe"

	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

// refCmp lowers ref.cmp as types.Heap.Equal decides it. Two value references
// compare field by field when the operation names their struct type, and any
// other two value references bridge. Two other references are equal as one word,
// which a pointer and a value reference of one object are not, or as a String or
// an I64 cell of what the other holds. A scalar compares by its folded word, and
// a reference equals it only as an I64 cell of its value.
func (l *Lowering) refCmp(op ssa.Operation) {
	yes, no, done := l.Label(), l.Label(), l.Label()
	x, y, dst := l.Reg(op.Args[0]), l.Reg(op.Args[1]), l.Reg(op.Results[0])
	resume := done
	if s, ok := l.text(op.Args); ok {
		l.equalText(l.Reg(op.Args[s]), l.Reg(op.Args[1-s]), yes, no)
	} else {
		var exit asm.Label
		exit, resume = l.Bridge()
		l.equal(op.Shape, x, y, exit, yes, no)
	}

	l.Bind(yes)
	l.Const(dst, truth(op.Cond == ssa.CondEQ))
	l.Jump(done)
	l.Bind(no)
	l.Const(dst, truth(op.Cond != ssa.CondEQ))
	l.Bind(done)
	if resume != done {
		l.Bind(resume)
	}
}

// refToValue lowers ref.to_value: a scalar and null pass, a struct and an array
// take V, and any other object bridges, a String or an I64 cell to pass and the
// rest to trap or take V as the interpreter does.
func (l *Lowering) refToValue(op ssa.Operation) {
	src, dst := l.Reg(op.Args[0]), l.Reg(op.Results[0])
	exit, resume := l.Bridge()
	pass, aggregate, done := l.Label(), l.Label(), l.Label()
	l.ExpectRef(src, pass)
	l.JumpIf(ssa.CondEQ, l.address(src), asm.Imm(0), pass)
	l.aggregate(src, aggregate)
	l.Jump(exit)
	l.Bind(aggregate)
	l.Or(dst, src, asm.Imm(types.ValueBit))
	l.Jump(done)
	l.Bind(pass)
	l.Move(dst, src)
	l.Bind(done)
	l.Bind(resume)
}

// refToPointer lowers ref.to_pointer: null passes, and so do a struct or array
// pointer. A V is cleared from any object but a String or an I64 cell. A scalar
// and every other object bridge, to trap or pass as the interpreter does.
func (l *Lowering) refToPointer(op ssa.Operation) {
	src, dst := l.Reg(op.Args[0]), l.Reg(op.Results[0])
	exit, resume := l.Bridge()
	pass, byValue, done := l.Label(), l.Label(), l.Label()
	l.ExpectRef(src, exit)
	l.JumpIf(ssa.CondEQ, l.address(src), asm.Imm(0), pass)
	l.JumpBits(ssa.CondNE, src, types.ValueBit, byValue)
	l.aggregate(src, pass)
	l.Jump(exit)
	l.Bind(byValue)
	itab := l.load(l.Heap(src), 0)
	for _, v := range []types.Value{types.String(""), types.I64(0)} {
		l.JumpIf(ssa.CondEQ, itab, asm.Imm(int64(jit.Itab(v))), exit)
	}
	l.Xor(dst, src, asm.Imm(types.ValueBit))
	l.Jump(done)
	l.Bind(pass)
	l.Move(dst, src)
	l.Bind(done)
	l.Bind(resume)
}

// text is the index of the operand in args that is a constant String.
func (l *Lowering) text(args []ssa.Value) (int, bool) {
	for i, v := range args {
		if o, ok := l.Object(v); ok && o.String != nil {
			return i, true
		}
	}
	return 0, false
}

// equalText branches to yes when other is s, the word of a String, or a String
// of its bytes, and to no otherwise.
func (l *Lowering) equalText(s, other asm.VReg, yes, no asm.Label) {
	l.JumpIf(ssa.CondEQ, s, other, yes)
	ptr, size := l.view(l.Heap(s))
	l.ExpectRef(other, no)
	otherPtr, otherSize := l.Text(other, no)
	l.ExpectBytes([2]asm.VReg{size, otherSize}, [2]asm.VReg{ptr, otherPtr}, no)
	l.Jump(yes)
}

// equal branches to yes when the boxed words x and y are equal, to no when they
// are not, and to exit for two value references shape does not decide.
func (l *Lowering) equal(shape ssa.Shape, x, y asm.VReg, exit, yes, no asm.Label) {
	xScalar, yScalar, notText, scalars, record := l.Label(), l.Label(), l.Label(), l.Label(), exit
	l.ExpectRef(x, xScalar)
	l.ExpectRef(y, yScalar)
	typ, composite := l.Declared(shape.Index).(*types.StructType)
	composite = composite && shape.Form == ssa.FormStruct
	if composite {
		record = l.Label()
	}
	both := l.word()
	l.And(both, x, y)
	l.JumpBits(ssa.CondNE, both, types.ValueBit, record)
	l.JumpIf(ssa.CondEQ, x, y, yes)
	ptr, size := l.Text(x, notText)
	yPtr, ySize := l.Text(y, no)
	l.ExpectBytes([2]asm.VReg{size, ySize}, [2]asm.VReg{ptr, yPtr}, no)
	l.Jump(yes)

	l.Bind(notText)
	n, m := l.word(), l.word()
	l.LoadI64(x, n, no)
	l.LoadI64(y, m, no)
	l.either(n, m, yes, no)

	if composite {
		l.Bind(record)
		l.equalFields(typ, l.instance(x, typ, exit, exit), l.instance(y, typ, exit, exit), no)
		l.Jump(yes)
	}

	// y may still be an I64 cell of the scalar x.
	l.Bind(xScalar)
	l.ExpectRef(y, scalars)
	l.equalCell(y, x, yes, no)

	l.Bind(yScalar)
	l.equalCell(x, y, yes, no)

	l.Bind(scalars)
	left, right := l.word(), l.word()
	l.fold(x, left, no, no)
	l.fold(y, right, no, no)
	l.either(left, right, yes, no)
}

// equalCell branches to yes when ref names an I64 cell of the inline i64 the
// scalar word holds, and to no otherwise.
func (l *Lowering) equalCell(ref, word asm.VReg, yes, no asm.Label) {
	n, boxed := l.word(), l.word()
	l.LoadI64(ref, n, no)
	l.SignExtend(boxed, n, types.VBits)
	l.JumpIf(ssa.CondNE, boxed, n, no)
	l.And(boxed, n, asm.Imm(types.VMask))
	l.Tag(boxed, types.KindI64)
	l.either(boxed, word, yes, no)
}

// either branches to yes when x and y are equal, else to no.
func (l *Lowering) either(x, y asm.VReg, yes, no asm.Label) {
	l.JumpIf(ssa.CondEQ, x, y, yes)
	l.Jump(no)
}

// aggregate branches to hit when the reference ref names a struct or an array,
// and falls through otherwise.
func (l *Lowering) aggregate(ref asm.VReg, hit asm.Label) {
	itab := l.load(l.Heap(ref), 0)
	for _, shape := range []ssa.Shape{
		{Form: ssa.FormStruct}, {Elem: types.KindRef}, {Elem: types.KindI1}, {Elem: types.KindI8},
		{Elem: types.KindI32}, {Elem: types.KindI64}, {Elem: types.KindF32}, {Elem: types.KindF64},
	} {
		l.JumpIf(ssa.CondEQ, itab, asm.Imm(int64(compile.Itab(shape))), hit)
	}
}

// address is the heap address of ref, zero for null.
func (l *Lowering) address(ref asm.VReg) asm.VReg {
	v := l.word()
	l.SignExtend(v, ref, 32)
	return v
}

// instance is the field data of the struct of type record that reference ref
// names. It branches to miss when ref names no struct, and to other when it
// names one of another type, which may yet equal record.
func (l *Lowering) instance(ref asm.VReg, record *types.StructType, miss, other asm.Label) asm.VReg {
	addr := l.Heap(ref)
	l.Expect(addr, jit.Itab((*types.Struct)(nil)), miss)
	data := l.Data(addr)
	l.expect(l.load(data, jit.OffsetStructTyp), uint64(uintptr(unsafe.Pointer(record))), other)
	return l.load(data, jit.OffsetStructData)
}

// equalFields branches to miss unless the fields at x and y of two structs of
// type record are equal, as Heap.Equal compares them.
func (l *Lowering) equalFields(record *types.StructType, x, y asm.VReg, miss asm.Label) {
	for i, f := range record.Fields {
		l.JumpIf(ssa.CondNE, l.comparand(x, i, f.Kind, miss), l.comparand(y, i, f.Kind, miss), miss)
	}
}

// comparand is the word field i of kind k at base compares and hashes by, as
// types.Heap folds it. A NaN branches to nan.
func (l *Lowering) comparand(base asm.VReg, i int, k types.Kind, nan asm.Label) asm.VReg {
	v := l.word()
	switch k {
	case types.KindF32:
		v = l.Temp(asm.RegTypeFloat, asm.Width32)
	case types.KindF64:
		v = l.Temp(asm.RegTypeFloat, asm.Width64)
	case types.KindI64:
	default:
		v = l.Temp(asm.RegTypeInt, asm.Width32)
	}
	l.Load(v, At(base, uintptr(8*i)))
	if k == types.KindI64 {
		return v
	}
	return l.scalar(v, k, nan)
}

// scalar derives the word a scalar operand word of kind compares by, which a map
// keyed by that kind stores: an i32 zero-extends, an i8 keeps its low byte, and
// an i1 is 0 or 1 (a Boxed.Bool is any nonzero payload). A float is its bits,
// with -0 folded into the word of +0; a NaN equals nothing, so it branches to
// nan. An i64 is derived by wide.
func (l *Lowering) scalar(word asm.VReg, kind types.Kind, nan asm.Label) asm.VReg {
	k := l.word()
	switch kind {
	case types.KindI32:
		l.ZeroExtend(k, word, 32)
	case types.KindI8:
		l.ZeroExtend(k, word, 8)
	case types.KindF32, types.KindF64:
		l.JumpNaN(word, nan)
		l.Move(k, word)
		nonzero := l.Label()
		l.JumpBits(ssa.CondNE, k, 1<<(word.Width()-1)-1, nonzero)
		l.Const(k, 0)
		l.Bind(nonzero)
	default:
		l.Truth(k, word)
	}
	return k
}

// fold writes into dst the word a boxed scalar of unknown kind compares by, as
// types.Heap folds it: an i32, i8, or i1 is an i32, an inline i64 is itself,
// and an f32 or f64 is its bits with -0 folded into +0. Its tag, less that of
// an i32, is 0 or 1 for an i32 or i8, 2 for an i1, -1 for a reference, -2 for an
// inline i64, and -3 for an f32; every other word is an f64, which includes
// +Inf, BoxedNaN at -4, and the reserved tag 111, which is never produced. It
// branches to ref on a reference and to nan on a NaN. A float is tested on its
// bits shifted left past the sign.
func (l *Lowering) fold(word, dst asm.VReg, ref, nan asm.Label) {
	f32, small, same, flag, done := l.Label(), l.Label(), l.Label(), l.Label(), l.Label()
	t := l.word()
	l.Shr(t, word, asm.Imm(types.VBits))
	l.Sub(t, t, asm.Imm(types.Mark(types.KindI32)>>types.VBits))
	l.JumpIf(ssa.CondULE, t, asm.Imm(1), small)
	l.JumpIf(ssa.CondEQ, t, asm.Imm(-1), ref)
	l.JumpIf(ssa.CondEQ, t, asm.Imm(-2), same)
	l.JumpIf(ssa.CondEQ, t, asm.Imm(-3), f32)
	l.JumpIf(ssa.CondEQ, t, asm.Imm(2), flag)
	l.Shl(t, word, asm.Imm(1))
	l.JumpIf(ssa.CondUGT, t, l.literal(0xFFE0<<48), nan)
	l.JumpIf(ssa.CondNE, t, asm.Imm(0), same)
	l.Const(dst, 0)
	l.Jump(done)

	l.Bind(small)
	l.ZeroExtend(dst, word, 32)
	l.Tag(dst, types.KindI32)
	l.Jump(done)

	l.Bind(flag)
	l.And(t, word, asm.Imm(types.VMask))
	l.Truth(dst, t)
	l.Tag(dst, types.KindI32)
	l.Jump(done)

	l.Bind(f32)
	l.Shl(t, word, asm.Imm(33))
	l.JumpIf(ssa.CondUGT, t, l.literal(0xFF<<56), nan)
	l.JumpIf(ssa.CondNE, t, asm.Imm(0), same)
	l.Const(dst, types.Mark(types.KindF32))
	l.Jump(done)

	l.Bind(same)
	l.Move(dst, word)
	l.Bind(done)
}

// truth is the word of an i1.
func truth(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}
