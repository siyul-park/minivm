package arm64

import (
	"math/bits"

	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

// array is where the elements of an array are: ln of kind elem at ptr.
type array struct {
	ptr, ln asm.VReg
	elem    types.Kind
}

// arrayLen loads the element count of a guarded array.
func (m *Machine) arrayLen(op ssa.Operation) {
	a, ok := m.elements(op)
	if !ok {
		return
	}
	m.Emit(target.MOVW(m.Reg(op.Results[0]), a.ln))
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
		m.Emit(target.CMPI(val, 0), target.CSET(bit, target.CondNE))
		m.put(at, a.elem, bit)
	default:
		m.put(at, a.elem, val)
	}
}

// arrayAppend stores the values of an array.append into the spare capacity of
// its guarded array, converting each as threaded ARRAY_APPEND does, and grows
// the slice header in place; a ref element holds its own reference, and the
// result holds one more to the array. An array without room bridges before
// anything is written, so threaded code grows it.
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
	header := m.container(ref)
	if shape.Elem == types.KindRef {
		m.Emit(target.ADDI(header, header, uint16(jit.OffsetArrayElems)))
	}
	ln, capacity, grown := m.vreg(), m.vreg(), m.vreg()
	m.Emit(
		target.LDR(ln, header, int16(jit.OffsetSliceLen)),
		target.LDR(capacity, header, int16(jit.OffsetSliceCap)),
		target.ADDI(grown, ln, uint16(len(values))),
		target.CMP(grown, capacity),
		target.BCondLabel(target.OpBHI, full),
	)
	shift := uint8(bits.TrailingZeros(uint(stride(shape.Elem))))
	ptr := m.vreg()
	m.Emit(target.LDR(ptr, header, 0))
	next := m.offset(ptr, ln, shift)
	for i, v := range values {
		at := address{base: next, offset: int16(i << shift)}
		if shape.Elem == types.KindRef {
			word := m.vreg()
			m.Emit(target.MOV(word, m.box(v)))
			m.retain(word)
			m.Emit(at.row(target.STR, target.STRR, word))
			continue
		}
		m.put(at, shape.Elem, m.field(v, shape.Elem))
	}
	m.Emit(target.STR(grown, header, int16(jit.OffsetSliceLen)))
	m.retain(ref)
	m.Move(m.Reg(op.Results[0]), ref)
	m.Bind(resume)
}

// get loads the element of kind elem at at.
func (m *Machine) get(at address, elem types.Kind, dst asm.Reg) {
	switch {
	case elem == types.KindI8:
		m.Emit(at.row(target.LDRSB, target.LDRSBR, dst))
	case stride(elem) == 1:
		m.Emit(at.row(target.LDRB, target.LDRBR, dst))
	default:
		m.Emit(at.row(target.LDR, target.LDRR, dst))
	}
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
		m.Emit(at.row(target.STR, target.STRR, val))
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

// span is the array whose heap data word is header: a boxed slice header for a
// scalar Kind's TypedArray[T], or the Elems header embedded in *types.Array for
// KindRef, which it moves header to.
func (m *Machine) span(header asm.VReg, elem types.Kind) array {
	if elem == types.KindRef {
		m.Emit(target.ADDI(header, header, uint16(jit.OffsetArrayElems)))
	}
	a := array{ptr: m.vreg(), ln: m.vreg(), elem: elem}
	m.Emit(target.LDR(a.ptr, header, 0), target.LDR(a.ln, header, int16(jit.OffsetSliceLen)))
	return a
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
		m.Emit(target.CMPI(a.ln, uint16(c)), target.BCondLabel(target.OpBLS, m.Deopt(jit.ClassTrap)))
		return address{base: a.ptr, offset: int16(int(c) * stride(a.elem))}
	}
	return address{base: a.ptr, index: m.index(m.Reg(v), a.ln)}
}

// index sign-extends a native i32 index and traps unless it is within
// [0, length), matching an array or struct bounds guard: one unsigned
// compare, since a negative index extends to above any length.
func (m *Machine) index(at, length asm.Reg) asm.VReg {
	idx := m.vreg()
	m.Emit(target.SXTW(idx, at))
	m.Emit(target.CMP(idx, length), target.BCondLabel(target.OpBCS, m.Deopt(jit.ClassTrap)))
	return idx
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
