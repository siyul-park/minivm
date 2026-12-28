package arm64

import (
	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

// address is a memory operand: base plus offset bytes, or, when index is
// set, base plus index scaled by the access size.
type address struct {
	base, index asm.Reg
	offset      int16
}

// admit is a representation a reference type admits: the itab of its Go type,
// and the offset in the object of the declared type it carries, -1 when the
// itab alone fixes it.
type admit struct {
	itab uintptr
	typ  int16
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

// row is the access at p: imm's form for an offset, reg's for an index.
func (p address) row(imm func(r, base asm.Reg, offset int16) asm.Instruction, reg func(r, base, index asm.Reg) asm.Instruction, r asm.Reg) asm.Instruction {
	if p.index == nil {
		return imm(r, p.base, p.offset)
	}
	return reg(r, p.base, p.index)
}

// refIsNull compares the whole boxed word with the null word, so a scalar
// word is never null; no container guard applies since it never dereferences
// the heap.
func refIsNull(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	src, dst := s.Reg(op.Args[0]), s.Reg(op.Results[0])
	if src.Type() != asm.RegTypeInt || src.Width() != asm.Width64 || dst.Type() != asm.RegTypeInt || dst.Width() != asm.Width32 {
		return false
	}
	a.Emit(target.LDI(target.X16, uint64(types.BoxedNull))...)
	a.Emit(target.CMP(src, target.X16), target.CSET(dst, target.CondEQ))
	return true
}

// refType lowers ref.test and ref.cast. Of a scalar type, ref.test yields
// whether the boxed word casts to it, which is whether it
// is of the type's kind, as stack code does; ref.cast traps when it is not, and otherwise keeps the word
// of a reference result or unboxes the scalar of a scalar one. A reference type
// is cast. Any type it does not recognize, or an operand that is no boxed
// word, is served. A scalar result must always lower here: the serve's toWord
// cannot unbox a cell that is no i64, and the cast adopts nothing.
func (m *Machine) refType(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	if s.Type(op.Args[0]) != ssa.TypeRef {
		return false
	}
	if op.Shape.Form != ssa.FormNone {
		return m.cast(a, op, s)
	}
	k := op.Shape.Elem
	if _, ok := cells[k]; !ok {
		return false
	}
	src, dst := s.Reg(op.Args[0]), s.Reg(op.Results[0])
	if op.Op == ssa.OpRefCast {
		m.kind(a, src, k, s.Trap())
		switch {
		case s.Type(op.Results[0]) == ssa.TypeRef:
			m.Move(a, dst, src)
		case k == types.KindI64:
			m.i64(a, src, dst, s.Trap())
		default:
			m.unbox(a, src, dst, k)
		}
		return true
	}
	if dst.Type() != asm.RegTypeInt || dst.Width() != asm.Width32 {
		return false
	}
	miss, done := a.Label(), a.Label()
	m.kind(a, src, k, miss)
	a.Emit(target.LDI(dst, 1)...)
	a.Emit(target.BLabel(done))
	a.Bind(miss)
	a.Emit(target.LDI(dst, 0)...)
	a.Bind(done)
	return true
}

// cast lowers a type test or cast to a reference type. A word that is no
// reference misses, since no scalar casts to a reference type but any, which
// every word does; a reference whose itab and declared type are the type's own
// hits; a String or Error of the other kind misses; every other reference the
// interpreter serves, which computes the cast as stack code does. A test yields
// 1 or 0; a cast keeps the word and traps on a miss. Every word casts to any.
func (m *Machine) cast(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	src, dst := s.Reg(op.Args[0]), s.Reg(op.Results[0])
	test := op.Op != ssa.OpRefCast
	if test && (dst.Type() != asm.RegTypeInt || dst.Width() != asm.Width32) || !test && s.Type(op.Results[0]) != ssa.TypeRef {
		return false
	}
	if op.Shape.Form == ssa.FormAny {
		if op.Op == ssa.OpRefCast {
			m.Move(a, dst, src)
		} else {
			a.Emit(target.LDI(dst, 1)...)
		}
		return true
	}
	list, decisive, ok := admits(op.Shape)
	if !ok {
		return false
	}
	hit, miss, slow, done := a.Label(), a.Label(), a.Label(), a.Label()
	if !decisive {
		slow, done = s.Bridge()
	}
	expectRef(a, src, miss)
	addr := m.heap(a, src)
	a.Emit(target.LDR(target.X16, addr, 0))
	for _, kind := range list {
		next := a.Label()
		expect(a, uint64(kind.itab), next)
		if kind.typ < 0 {
			a.Emit(target.BLabel(hit))
		} else {
			a.Emit(target.LDR(target.X16, addr, int16(jit.OffsetData)))
			a.Emit(target.LDR(target.X16, target.X16, kind.typ))
			a.Emit(target.LDI(target.X17, uint64(op.Shape.Type))...)
			a.Emit(target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBEQ, hit))
			a.Emit(target.BLabel(slow))
		}
		a.Bind(next)
	}
	if decisive {
		a.Emit(target.BLabel(miss))
	} else {
		a.Emit(target.BLabel(slow))
	}
	a.Bind(hit)
	if test {
		a.Emit(target.LDI(dst, 1)...)
		a.Emit(target.BLabel(done))
		a.Bind(miss)
		a.Emit(target.LDI(dst, 0)...)
	} else {
		m.Move(a, dst, src)
		a.Emit(target.BLabel(done))
		a.Bind(miss)
		a.Emit(target.BLabel(s.Trap()))
	}
	a.Bind(done)
	return true
}

// admits lists the representations the reference type of shape admits, and
// whether the itab and declared type of a heap object decide the type
// completely: a String and an Error are the only objects of their type, while
// a host view of a struct, array, map, or function carries a declared type of
// its own, so a miss of those is the interpreter's to decide.
func admits(shape ssa.Shape) (list []admit, decisive, ok bool) {
	switch shape.Form {
	case ssa.FormStruct:
		return []admit{{itab(shape), int16(jit.OffsetStructTyp)}}, false, true
	case ssa.FormMap:
		return []admit{{itab(shape), int16(jit.OffsetMapTyp)}}, false, true
	case ssa.FormSignature:
		return []admit{
			{jit.Itab((*types.Function)(nil)), int16(jit.OffsetFunctionTyp)},
			{jit.Itab((*types.Closure)(nil)), int16(jit.OffsetClosureTyp)},
		}, false, true
	case ssa.FormArray:
		list = []admit{{jit.Itab((*types.Array)(nil)), int16(jit.OffsetArrayTyp)}}
		if shape.Elem != types.KindRef && shape.Elem != types.KindAny {
			list = append([]admit{{itab(shape), -1}}, list...)
		}
		return list, false, true
	case ssa.FormString:
		return []admit{{jit.Itab(types.String("")), -1}}, true, true
	case ssa.FormError:
		return []admit{{jit.Itab((*types.Error)(nil)), -1}}, true, true
	default:
		return nil, false, false
	}
}

// itab is the itab of the concrete representation shape admits: TypedArray[T]
// for a scalar Kind, *types.Array for KindRef, *types.Struct when Struct,
// *types.Closure when Function, *types.Map when Map.
func itab(shape ssa.Shape) uintptr {
	if shape.Form == ssa.FormClosure {
		return jit.Itab((*types.Closure)(nil))
	}
	if shape.Form == ssa.FormStruct {
		return jit.Itab((*types.Struct)(nil))
	}
	if shape.Form == ssa.FormMap {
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
	default:
		return 0
	}
}

// unbox unboxes into dst the i1, i8, i32, f32, or f64 of kind k that kind
// admitted in src: an inline payload is the low 32 bits of a narrow or f32
// word and the whole word of an f64, as types.Boxed.Word reads it; a heap
// cell's data word points at the Go value, loaded at its own width. X16 is
// scratch.
func (m *Machine) unbox(a *asm.Assembler, src, dst asm.Reg, k types.Kind) {
	inline, done := a.Label(), a.Label()
	a.Emit(target.LSRI(target.X16, src, types.VBits))
	a.Emit(target.LDI(target.X17, types.Mark(types.KindRef)>>types.VBits)...)
	a.Emit(target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBNE, inline))
	heap := m.heap(a, src)
	a.Emit(target.LDR(target.X16, heap, int16(jit.OffsetData)))
	switch k {
	case types.KindI1:
		a.Emit(target.LDRB(dst, target.X16, 0))
	case types.KindI8:
		a.Emit(target.LDRSB(dst, target.X16, 0))
	default:
		a.Emit(target.LDR(dst, target.X16, 0))
	}
	a.Emit(target.BLabel(done))

	a.Bind(inline)
	switch k {
	case types.KindF64:
		a.Emit(target.FMOV(dst, src))
	case types.KindF32:
		a.Emit(target.UXTW(target.W16, src), target.FMOV(dst, target.W16))
	default:
		a.Emit(target.UXTW(dst, src))
	}
	a.Bind(done)
}

// kind falls through when the boxed word src is of scalar kind k as stack-code
// ref.test decides it, and branches to miss otherwise: the word holds k
// inline, as types.Boxed.Kind reads it, or refers to a heap cell of k. X16
// and X17 are scratch.
func (m *Machine) kind(a *asm.Assembler, src asm.Reg, k types.Kind, miss asm.Label) {
	hit := a.Label()
	m.tag(a, src, k, hit)
	expect(a, types.Mark(types.KindRef)>>types.VBits, miss)
	heap := m.heap(a, src)
	a.Emit(target.LDR(target.X16, heap, 0))
	expect(a, uint64(cells[k]), miss)
	a.Bind(hit)
}

// tag branches to hit when the boxed word src holds scalar kind k inline, as
// types.Boxed.Kind reads it, and falls through with the word's tag in X16
// otherwise. X16 and X17 are scratch.
func (m *Machine) tag(a *asm.Assembler, src asm.Reg, k types.Kind, hit asm.Label) {
	a.Emit(target.LSRI(target.X16, src, types.VBits))
	if k == types.KindF64 {
		// Tops 0x3FF9..0x3FFF are the seven tagged positive NaNs; every
		// other word, BoxedNaN and the infinities included, is an f64.
		a.Emit(target.LDI(target.X17, types.Mark(types.KindF32)>>types.VBits)...)
		a.Emit(target.SUB(target.X16, target.X16, target.X17), target.CMPI(target.X16, 6), target.BCondLabel(target.OpBHI, hit))
		a.Emit(target.ADD(target.X16, target.X16, target.X17))
		return
	}
	a.Emit(target.LDI(target.X17, types.Mark(k)>>types.VBits)...)
	a.Emit(target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBEQ, hit))
}

// limit lowers guard.bounds: it deopts unless the limit is at most the
// length, signed.
func limit(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	a.Emit(target.CMP(s.Reg(op.Args[0]), s.Reg(op.Args[1])), target.BCondLabel(target.OpBGT, s.Deopt()))
	return true
}

// field returns v widened to a struct.Data slot's 64 bits for a field of kind
// k, converting a narrow v as Struct.SetField does. Unlike box, an i64 or f64
// stores its raw bits, since struct.Data is not NaN-boxed.
func field(a *asm.Assembler, s compile.Site, v ssa.Value, k types.Kind) asm.Reg {
	src, from := s.Reg(v), s.Type(v).Kind()
	if k == types.KindI1 && from != types.KindI1 {
		if from == types.KindI8 {
			a.Emit(target.SBFX(target.W16, src, 0, 8), target.CMPI(target.W16, 0))
		} else {
			a.Emit(target.CMPI(src, 0))
		}
		a.Emit(target.CSET(target.X16, target.CondNE))
		return target.X16
	}
	if k == types.KindI8 || from == types.KindI8 {
		k = types.KindI8
	}
	switch k {
	case types.KindI64, types.KindF64, types.KindRef:
		return src
	case types.KindF32:
		a.Emit(target.FMOV(target.W16, src))
	case types.KindI8:
		// SetField stores uint64(uint32(int32(val.I8()))): SBFX into W16
		// sign-extends to 32 bits and zeroes the upper 32.
		a.Emit(target.SBFX(target.W16, src, 0, 8))
	default: // KindI1, KindI32
		a.Emit(target.UXTW(target.X16, src))
	}
	return target.X16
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
