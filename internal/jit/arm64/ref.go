package arm64

import (
	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

// admit is a representation a reference type admits: the itab of its Go type,
// and the offset in the object of the declared type it carries, -1 when the
// itab alone fixes it.
type admit struct {
	itab uintptr
	typ  int16
}

// refCmp lowers ref.cmp as threaded same decides it: equal words are one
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
	m.Emit(target.CMP(x, y), target.BCondLabel(target.OpBEQ, done))
	var n [2]asm.VReg
	for i, ref := range []asm.Reg{x, y} {
		m.expectRef(ref, done)
		n[i] = m.vreg()
		m.cell(ref, n[i], done)
	}
	m.Emit(target.CMP(n[0], n[1]))
	m.Bind(done)
	m.set(op.Results[0], cond)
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
	m.Emit(target.LDI(target.X16, uint64(types.BoxedNull))...)
	m.Emit(target.CMP(src, target.X16), target.CSET(dst, target.CondEQ))
}

// refTest yields whether the boxed word of the operand casts to the type: to a
// scalar one when it is of the type's kind, as threaded does; to any always; to
// another reference type as cast decides.
func (m *Machine) refTest(op ssa.Operation) {
	if !m.testable(op) {
		return
	}
	src, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	miss, done := m.Label(), m.Label()
	switch op.Shape.Form {
	case ssa.FormAny:
		m.Emit(target.LDI(dst, 1)...)
		return
	case ssa.FormNone:
		m.kind(src, op.Shape.Elem, miss)
	default:
		var ok bool
		if done, ok = m.cast(op, src, miss); !ok {
			return
		}
	}
	m.Emit(target.LDI(dst, 1)...)
	m.Emit(target.BLabel(done))
	m.Bind(miss)
	m.Emit(target.LDI(dst, 0)...)
	m.Bind(done)
}

// refCast traps when refTest would yield zero, and otherwise keeps the word of
// a reference result or unboxes the scalar of a scalar one. A scalar result
// must always lower here: the serve's toWord cannot unbox a cell that is no
// i64, and the cast adopts nothing.
func (m *Machine) refCast(op ssa.Operation) {
	if !m.testable(op) {
		return
	}
	src, dst, k := m.Reg(op.Args[0]), m.Reg(op.Results[0]), op.Shape.Elem
	switch op.Shape.Form {
	case ssa.FormAny:
		m.Move(dst, src)
	case ssa.FormNone:
		m.kind(src, k, m.Deopt(jit.ClassTrap))
		switch {
		case m.Type(op.Results[0]) == ssa.TypeRef:
			m.Move(dst, src)
		case k == types.KindI64:
			m.i64(src, dst, m.Deopt(jit.ClassTrap))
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
		m.Emit(target.BLabel(done))
		m.Bind(miss)
		m.Emit(target.BLabel(m.Deopt(jit.ClassTrap)))
		m.Bind(done)
	}
}

// testable reports whether op tests a boxed word against a type native code knows,
// and has the interpreter perform it when not.
func (m *Machine) testable(op ssa.Operation) bool {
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
// interpreter serves, which computes the cast as threaded does and resumes at
// done. It has the interpreter perform an operation of a type it does not know.
func (m *Machine) cast(op ssa.Operation, src asm.VReg, miss asm.Label) (done asm.Label, ok bool) {
	list, decisive := admits(op.Shape)
	if len(list) == 0 {
		m.Serve()
		return done, false
	}
	hit, slow, done := m.Label(), miss, m.Label()
	if !decisive {
		slow, done = m.Bridge()
	}
	m.expectRef(src, miss)
	addr := m.heap(src)
	m.Emit(target.LDR(target.X16, addr, 0))
	for _, kind := range list {
		next := m.Label()
		m.expect(uint64(kind.itab), next)
		if kind.typ < 0 {
			m.Emit(target.BLabel(hit))
		} else {
			m.Emit(target.LDR(target.X16, addr, int16(jit.OffsetData)), target.LDR(target.X16, target.X16, kind.typ))
			m.Emit(target.LDI(target.X17, uint64(op.Shape.Type))...)
			m.Emit(target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBEQ, hit), target.BLabel(slow))
		}
		m.Bind(next)
	}
	m.Emit(target.BLabel(slow))
	m.Bind(hit)
	return done, true
}

// admits lists the representations the reference type of shape admits, and
// whether the itab and declared type of a heap object decide the type
// completely: a String and an Error are the only objects of their type, while
// a host view of a struct, array, map, or function carries a declared type of
// its own, so a miss of those is the interpreter's to decide.
func admits(shape ssa.Shape) (list []admit, decisive bool) {
	switch shape.Form {
	case ssa.FormStruct:
		return []admit{{itab(shape), int16(jit.OffsetStructTyp)}}, false
	case ssa.FormMap:
		return []admit{{itab(shape), int16(jit.OffsetMapTyp)}}, false
	case ssa.FormSignature:
		return []admit{
			{jit.Itab((*types.Function)(nil)), int16(jit.OffsetFunctionTyp)},
			{jit.Itab((*types.Closure)(nil)), int16(jit.OffsetClosureTyp)},
		}, false
	case ssa.FormArray:
		list = []admit{{jit.Itab((*types.Array)(nil)), int16(jit.OffsetArrayTyp)}}
		if shape.Elem != types.KindRef && shape.Elem != types.KindAny {
			list = append([]admit{{itab(shape), -1}}, list...)
		}
		return list, false
	case ssa.FormString:
		return []admit{{jit.Itab(types.String("")), -1}}, true
	case ssa.FormError:
		return []admit{{jit.Itab((*types.Error)(nil)), -1}}, true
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
	m.Emit(target.LDI(target.X17, types.Mark(types.KindRef)>>types.VBits)...)
	m.Emit(target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBNE, inline))
	heap := m.heap(src)
	m.Emit(target.LDR(target.X16, heap, int16(jit.OffsetData)))
	switch k {
	case types.KindI1:
		m.Emit(target.LDRB(dst, target.X16, 0))
	case types.KindI8:
		m.Emit(target.LDRSB(dst, target.X16, 0))
	default:
		m.Emit(target.LDR(dst, target.X16, 0))
	}
	m.Emit(target.BLabel(done))

	m.Bind(inline)
	m.payload(dst, src, k)
	m.Bind(done)
}

// payload unboxes into dst the scalar of kind k the boxed word src holds
// inline.
func (m *Machine) payload(dst, src asm.Reg, k types.Kind) {
	switch k {
	case types.KindI64:
		m.Emit(target.SBFX(dst, src, 0, types.VBits))
	case types.KindF64:
		m.Emit(target.FMOV(dst, src))
	case types.KindF32:
		m.Emit(target.UXTW(target.W16, src), target.FMOV(dst, target.W16))
	default:
		m.Emit(target.UXTW(dst, src))
	}
}

// kind falls through when the boxed word src is of scalar kind k as threaded
// ref.test decides it, and branches to miss otherwise: the word holds k
// inline, as types.Boxed.Kind reads it, or refers to a heap cell of k. X16
// and X17 are scratch.
func (m *Machine) kind(src asm.Reg, k types.Kind, miss asm.Label) {
	hit := m.Label()
	m.tag(src, k, hit)
	m.expect(types.Mark(types.KindRef)>>types.VBits, miss)
	heap := m.heap(src)
	m.Emit(target.LDR(target.X16, heap, 0))
	m.expect(uint64(cells[k]), miss)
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
		m.Emit(target.LDI(target.X17, types.Mark(types.KindF32)>>types.VBits)...)
		m.Emit(target.SUB(target.X16, target.X16, target.X17), target.CMPI(target.X16, 6), target.BCondLabel(target.OpBHI, hit))
		m.Emit(target.ADD(target.X16, target.X16, target.X17))
		return
	}
	m.Emit(target.LDI(target.X17, types.Mark(k)>>types.VBits)...)
	m.Emit(target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBEQ, hit))
}

// stringLen loads a string's length, as threaded STRING_LEN does: a slot
// holding anything else, null included, is the operation's own type
// mismatch, a trap. The W load of the length word is int32(len).
func (m *Machine) stringLen(op ssa.Operation) {
	addr := m.heap(m.Reg(op.Args[0]))
	m.Emit(target.LDR(target.X16, addr, 0))
	m.expect(uint64(jit.Itab(types.String(""))), m.Deopt(jit.ClassTrap))
	data := m.vreg()
	m.Emit(target.LDR(data, addr, int16(jit.OffsetData)))
	m.Emit(target.LDR(m.Reg(op.Results[0]), data, int16(jit.OffsetStringLen)))
}

// stringCmp orders two strings' bytes, as threaded STRING_EQ through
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

// text loads the bytes of the String ref refers to: its data pointer and its
// size. It branches to miss when ref refers to anything else, null included,
// with the heap slot's itab in X16.
func (m *Machine) text(ref asm.Reg, miss asm.Label) (ptr, size asm.VReg) {
	addr := m.heap(ref)
	m.Emit(target.LDR(target.X16, addr, 0))
	m.expect(uint64(jit.Itab(types.String(""))), miss)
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
		m.Emit(target.BCondLabel(target.OpBNE, out))
	}
	m.Emit(
		target.CSEL(rest, size[0], size[1], target.CondCC),
		target.CMP(ptr[0], ptr[1]), target.BCondLabel(target.OpBEQ, tail),
	)
	m.Bind(words)
	m.Emit(
		target.CMPI(rest, 8), target.BCondLabel(target.OpBCC, bytes),
		target.LDR(target.X16, ptr[0], 0), target.LDR(target.X17, ptr[1], 0),
		target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBEQ, step),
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
		target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBNE, out),
		target.ADDI(ptr[0], ptr[0], 1), target.ADDI(ptr[1], ptr[1], 1),
		target.SUBI(rest, rest, 1), target.BLabel(bytes),
	)
	m.Bind(tail)
	m.Emit(target.CMP(size[0], size[1]))
	m.Bind(out)
}
