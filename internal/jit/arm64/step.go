package arm64

import (
	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

// address is a memory operand: base plus offset bytes, or, when index is
// set, base plus index scaled by the access size.
type address struct {
	base, index asm.Reg
	offset      int16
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

// offset is ptr advanced by idx elements of 1<<shift bytes.
func (m *Machine) offset(ptr, idx asm.Reg, shift uint8) asm.VReg {
	off := m.vreg()
	m.Emit(target.LSLI(off, idx, shift), target.ADD(off, ptr, off))
	return off
}

// replace stores ref word at p, then releases the word it overwrote.
func (m *Machine) replace(p address, word asm.Reg) {
	old := m.vreg()
	m.Emit(p.row(target.LDR, target.LDRR, old), p.row(target.STR, target.STRR, word))
	m.release(old)
}

// row is the access at p: imm's form for an offset, reg's for an index.
func (p address) row(imm func(r, base asm.Reg, offset int16) asm.Instruction, reg func(r, base, index asm.Reg) asm.Instruction, r asm.Reg) asm.Instruction {
	if p.index == nil {
		return imm(r, p.base, p.offset)
	}
	return reg(r, p.base, p.index)
}

// container is the heap slot's data word for a guarded ref: *types.Array or
// *types.Struct, the heap's own pointer-shaped representation.
func (m *Machine) container(ref asm.Reg) asm.VReg {
	addr := m.heap(ref)
	data := m.vreg()
	m.Emit(target.LDR(data, addr, int16(jit.OffsetData)))
	return data
}

// i64 unboxes the i64 in word into dst as threaded borrowI64 does: a word
// tagged Ref reads the heap-promoted I64 through its itab (any other object
// branches to miss) and data word, a borrow; every other word sign-extends
// its 49-bit payload. I64 and Ref tags differ only in bit 49, so the inline
// path tests that bit and branches past the ref path.
func (m *Machine) i64(word, dst asm.Reg, miss asm.Label) {
	inline, done := m.Label(), m.Label()
	m.Emit(target.LSRI(target.X16, word, types.VBits), target.TSTI(target.X16, 1), target.BCondLabel(target.OpBEQ, inline))
	m.expect(types.Mark(types.KindRef)>>types.VBits, inline)
	m.cell(word, dst, miss)
	m.Emit(target.BLabel(done))

	m.Bind(inline)
	m.Emit(target.SBFX(dst, word, 0, types.VBits))
	m.Bind(done)
}

// cell loads into dst the integer of the I64 cell the ref word ref names,
// branching to miss when it names any other object.
func (m *Machine) cell(ref, dst asm.Reg, miss asm.Label) {
	heap := m.heap(ref)
	m.Emit(target.LDR(target.X16, heap, 0))
	m.expect(uint64(jit.Itab(types.I64(0))), miss)
	m.Emit(target.LDR(dst, heap, int16(jit.OffsetData)), target.LDR(dst, dst, 0))
}

// heap is the address of ref's own heap slot: Context.Heap plus its index
// scaled by the 16 bytes of a slot's interface word pair.
func (m *Machine) heap(ref asm.Reg) asm.VReg {
	addr := m.vreg()
	m.Emit(
		target.SBFX(addr, ref, 0, 32), target.LSLI(addr, addr, 4),
		target.LDR(target.X16, Ctx, int16(jit.OffsetHeap)), target.ADD(addr, target.X16, addr),
	)
	return addr
}

// retain counts one more reference to ref, as Heap.Retain:
// never the null one.
func (m *Machine) retain(ref asm.VReg) {
	skip := m.Label()
	m.count(ref, skip)
	m.Emit(target.ADDI(target.X17, target.X17, 1), target.STR(target.X17, target.X16, 0))
	m.Bind(skip)
}

// releaseAt releases the reference at offset from base.
func (m *Machine) releaseAt(base asm.Reg, offset int) {
	word := m.vreg()
	m.Emit(target.LDR(word, base, int16(offset)))
	m.release(word)
}

// release counts one reference to ref less, as Heap.Release:
// never the null one. The last reference leaves through the release stub.
func (m *Machine) release(ref asm.VReg) {
	last, resume := m.Release(ref)
	m.count(ref, resume)
	m.Emit(
		target.CMPI(target.X17, 1),
		target.BCondLabel(target.OpBLE, last),
		target.SUBI(target.X17, target.X17, 1),
		target.STR(target.X17, target.X16, 0),
	)
	m.Bind(resume)
}

// count points X16 at the reference count of ref and loads it into X17. A
// value that is no reference skips, and so does the null one, a zero index. The
// count stays in X17 past rows that write only X16, as container's do: Suspend
// tests it after them.
func (m *Machine) count(ref asm.VReg, skip asm.Label) {
	m.expectRef(ref, skip)
	m.Emit(
		target.SBFX(target.X17, ref, 0, 32),
		target.CBZLabel(target.X17, skip),
		target.LDR(target.X16, Ctx, int16(jit.OffsetRC)),
		target.LSLI(target.X17, target.X17, 3),
		target.ADD(target.X16, target.X16, target.X17),
		target.LDR(target.X17, target.X16, 0),
	)
}

// expectRef branches to miss unless ref is tagged Ref, leaving its tag in X16.
func (m *Machine) expectRef(ref asm.Reg, miss asm.Label) {
	m.Emit(target.LSRI(target.X16, ref, types.VBits))
	m.expect(types.Mark(types.KindRef)>>types.VBits, miss)
}

// box returns the register holding v as a boxed word. An i64 outside the
// inline range exits through Box, which takes made, and resumes with its heap
// ref in X16.
func (m *Machine) box(v ssa.Value, made ...int) asm.Reg {
	src, k := m.Reg(v), m.Type(v).Kind()
	switch k {
	case types.KindRef:
		return src
	case types.KindF64:
		m.Emit(target.FMOV(target.X16, src))
		m.canonical(target.X16)
		return target.X16
	case types.KindI64:
		m.Emit(target.LDI(target.X16, 1<<(types.VBits-1))...)
		m.Emit(target.ADD(target.X17, src, target.X16), target.LSRI(target.X17, target.X17, types.VBits))
		exit, resume := m.Box(src, made...)
		m.Emit(
			target.CBNZLabel(target.X17, exit),
			target.ANDI(target.X16, src, types.VMask),
		)
		m.Emit(target.LDI(target.X17, types.Mark(k))...)
		m.Emit(target.ORR(target.X16, target.X16, target.X17))
		m.Bind(resume)
		return target.X16
	case types.KindF32:
		m.Emit(target.FMOV(target.W16, src))
	default:
		m.Emit(target.UXTW(target.X16, src))
	}
	m.Emit(target.LDI(target.X17, types.Mark(k))...)
	m.Emit(target.ORR(target.X16, target.X16, target.X17))
	return target.X16
}

// hold moves a boxed word out of X16, where box leaves it, so it outlives the
// next step.
func (m *Machine) hold(word asm.Reg) asm.VReg {
	if v, ok := word.(asm.VReg); ok {
		return v
	}
	v := m.vreg()
	m.Emit(target.MOV(v, word))
	return v
}

// vreg is a fresh 64-bit register no SSA value names.
func (m *Machine) vreg() asm.VReg {
	return m.ivreg(asm.Width64)
}

// ivreg returns a fresh integer scratch register at width, tracked by the
// allocator like any SSA temp.
func (m *Machine) ivreg(width asm.RegWidth) asm.VReg {
	m.temp--
	return asm.NewVReg(m.temp, asm.RegTypeInt, width)
}

// fvreg returns a fresh float scratch register at width.
func (m *Machine) fvreg(width asm.RegWidth) asm.VReg {
	m.temp--
	return asm.NewVReg(m.temp, asm.RegTypeFloat, width)
}

// canonical replaces the f64 bits in reg with types.BoxedNaN when they are a
// positive NaN, as BoxF64 does after every threaded f64 op: one signed compare
// against +Inf, whose successor is BoxedNaN. X17 is scratch.
func (m *Machine) canonical(reg asm.Reg) {
	m.Emit(target.LDI(target.X17, uint64(types.BoxedNaN)-1)...)
	m.Emit(target.CMP(reg, target.X17), target.CSINC(reg, reg, target.X17, target.CondLE))
}

// expect branches to miss unless X16 holds word; X17 is scratch.
func (m *Machine) expect(word uint64, miss asm.Label) {
	m.Emit(target.LDI(target.X17, word)...)
	m.Emit(target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBNE, miss))
}
