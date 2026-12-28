package arm64

import (
	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

// repr is a representation a reference type admits: the itab of its Go type,
// and the offset in the object of the declared type it carries, -1 when the
// itab alone fixes it.
type repr struct {
	itab uintptr
	typ  int16
}

// refCmp lowers ref.cmp as stack-code same decides it: equal words are one
// value, and so are two I64 cells of one integer. A word that is no such cell
// branches to done with the flags of its failed check, which read unequal. An
// operand that is no cell by construction leaves the words to decide.
func (m *Machine) refCmp(op ssa.Operation) {
	cond := integer[op.Cond]
	if m.cellless(op.Args[0]) || m.cellless(op.Args[1]) {
		m.compare(op.Args[0], op.Args[1], cond)
		m.set(op.Results[0], cond)
		return
	}
	x, y := m.Reg(op.Args[0]), m.Reg(op.Args[1])
	done := m.Label()
	m.bcmp(target.OpBEQ, x, y, done)
	m.cmpCells(x, y, done)
	m.Bind(done)
	m.set(op.Results[0], cond)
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
			m.Emit(target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBEQ, hit), target.BLabel(slow))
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
		list = []repr{{jit.Itab((*types.Array)(nil)), int16(jit.OffsetArrayTyp)}}
		if shape.Elem != types.KindRef && shape.Elem != types.KindAny {
			list = append([]repr{{itab(shape), -1}}, list...)
		}
		return list, false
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
	m.Emit(target.LSRI(target.X16, src, types.VBits))
	m.ldi(target.X17, types.Mark(types.KindRef)>>types.VBits)
	m.Emit(target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBNE, inline))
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
	m.ldr(target.X16, heap, 0)
	m.bnei(uint64(cells[k]), miss)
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
		m.Emit(target.SUB(target.X16, target.X16, target.X17), target.CMPI(target.X16, 6), target.BCondLabel(target.OpBHI, hit))
		m.Emit(target.ADD(target.X16, target.X16, target.X17))
		return
	}
	m.ldi(target.X17, types.Mark(k)>>types.VBits)
	m.Emit(target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBEQ, hit))
}

// refBox boxes a scalar into an owned reference.
func (m *Machine) refBox(op ssa.Operation) {
	m.mov(m.Reg(op.Results[0]), m.box(op.Args[0]))
}

func (m *Machine) refRetain(op ssa.Operation) {
	m.retain(m.Reg(op.Args[0]))
}

func (m *Machine) refRelease(op ssa.Operation) {
	m.release(m.Reg(op.Args[0]))
}
