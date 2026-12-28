package arm64

import (
	"math/bits"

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

// box returns the register holding v as a boxed word. An i64 outside the
// inline range exits through Box, which takes made, and resumes with its heap
// ref in X16.
func (m *Machine) box(v ssa.Value, made ...int) asm.Reg {
	src, k := m.Reg(v), m.Type(v).Kind()
	switch k {
	case types.KindRef:
		return src
	case types.KindF64:
		m.fmov(target.X16, src)
		m.canonical(target.X16)
		return target.X16
	case types.KindI64:
		m.ldi(target.X16, 1<<(types.VBits-1))
		m.Emit(target.ADD(target.X17, src, target.X16), target.LSRI(target.X17, target.X17, types.VBits))
		exit, resume := m.Box(src, made...)
		m.Emit(
			target.CBNZLabel(target.X17, exit),
			target.ANDI(target.X16, src, types.VMask),
		)
		m.orTag(target.X16, k)
		m.Bind(resume)
		return target.X16
	case types.KindF32:
		m.fmov(target.W16, src)
	default:
		m.Emit(target.UXTW(target.X16, src))
	}
	m.orTag(target.X16, k)
	return target.X16
}

// hold moves a boxed word out of X16, where box leaves it, so it outlives the
// next step.
func (m *Machine) hold(word asm.Reg) asm.VReg {
	if v, ok := word.(asm.VReg); ok {
		return v
	}
	v := m.vreg()
	m.mov(v, word)
	return v
}

// fvreg returns a fresh float scratch register at width.
func (m *Machine) fvreg(width asm.RegWidth) asm.VReg {
	m.temp--
	return asm.NewVReg(m.temp, asm.RegTypeFloat, width)
}

// canonical replaces the f64 bits in reg with types.BoxedNaN when they are a
// positive NaN, as BoxF64 does after every stack-code f64 op: one signed compare
// against +Inf, whose successor is BoxedNaN. X17 is scratch.
func (m *Machine) canonical(reg asm.Reg) {
	m.ldi(target.X17, uint64(types.BoxedNaN)-1)
	m.Emit(target.CMP(reg, target.X17), target.CSINC(reg, reg, target.X17, target.CondLE))
}

// stri stores the constant w at offset past base, through X16.
func (m *Machine) stri(base asm.Reg, offset uintptr, w uint64) {
	m.ldi(target.X16, w)
	m.str(target.X16, base, offset)
}

// str stores src at offset past base.
func (m *Machine) str(src, base asm.Reg, offset uintptr) {
	m.Emit(target.STR(src, base, int16(offset)))
}

// movw copies the low 32 bits of src into dst.
func (m *Machine) movw(dst, src asm.Reg) {
	m.Emit(target.MOVW(dst, src))
}

// fmov moves the bits of src into dst, either of them a float register.
func (m *Machine) fmov(dst, src asm.Reg) {
	m.Emit(target.FMOV(dst, src))
}

// use keeps r live up to here.
func (m *Machine) use(r asm.Reg) {
	m.Emit(target.USE(r))
}

// bc branches to l when cond holds of the flags.
func (m *Machine) bc(cond target.Op, l asm.Label) {
	m.Emit(target.BCondLabel(cond, l))
}

// cbnz branches to l when r is not zero.
func (m *Machine) cbnz(r asm.Reg, l asm.Label) {
	m.Emit(target.CBNZLabel(r, l))
}

// dup is a copy of src in a register of its own.
func (m *Machine) dup(src asm.Reg) asm.VReg {
	v := m.vreg()
	m.mov(v, src)
	return v
}

// mov copies src into the integer register dst.
func (m *Machine) mov(dst, src asm.Reg) {
	m.Emit(target.MOV(dst, src))
}

// container is the heap slot's data word for a guarded ref: *types.Array or
// *types.Struct, the heap's own pointer-shaped representation.
func (m *Machine) container(ref asm.Reg) asm.VReg {
	return m.data(m.heap(ref))
}

// data loads the data word of the heap slot at addr.
func (m *Machine) data(addr asm.Reg) asm.VReg {
	data := m.vreg()
	m.ldr(data, addr, jit.OffsetData)
	return data
}

// replace stores ref word at p, then releases the word it overwrote.
func (m *Machine) replace(p address, word asm.Reg) {
	old := m.vreg()
	m.ldx(old, p)
	m.stx(word, p)
	m.release(old)
}

// ldx loads the 8 bytes at p into dst.
func (m *Machine) ldx(dst asm.Reg, p address) {
	m.Emit(p.row(target.LDR, target.LDRR, dst))
}

// stx stores the 8 bytes of src at p.
func (m *Machine) stx(src asm.Reg, p address) {
	m.Emit(p.row(target.STR, target.STRR, src))
}

// row is the access at p: imm's form for an offset, reg's for an index.
func (p address) row(imm func(r, base asm.Reg, offset int16) asm.Instruction, reg func(r, base, index asm.Reg) asm.Instruction, r asm.Reg) asm.Instruction {
	if p.index == nil {
		return imm(r, p.base, p.offset)
	}
	return reg(r, p.base, p.index)
}

// borrowI64 reads into dst the i64 in word, as interp.(*Interpreter).borrowI64
// does: a word tagged Ref reads the heap-promoted I64 through its itab (any
// other object branches to miss) and data word, and keeps its count; every
// other word sign-extends its 49-bit payload. I64 and Ref tags differ only in
// bit 49, so the inline path tests that bit and branches past the ref path.
func (m *Machine) borrowI64(word, dst asm.Reg, miss asm.Label) {
	inline, done := m.Label(), m.Label()
	m.Emit(target.LSRI(target.X16, word, types.VBits), target.TSTI(target.X16, 1), target.BCondLabel(target.OpBEQ, inline))
	m.bnei(types.Mark(types.KindRef)>>types.VBits, inline)
	m.loadI64(word, dst, miss)
	m.b(done)

	m.Bind(inline)
	m.Emit(target.SBFX(dst, word, 0, types.VBits))
	m.Bind(done)
}

// b branches to l.
func (m *Machine) b(l asm.Label) {
	m.Emit(target.BLabel(l))
}

// loadI64 loads into dst the integer of the I64 cell the ref word ref names,
// branching to miss when it names any other object.
func (m *Machine) loadI64(ref, dst asm.Reg, miss asm.Label) {
	heap := m.heap(ref)
	m.bnitab(heap, jit.Itab(types.I64(0)), miss)
	m.ldr(dst, heap, jit.OffsetData)
	m.ldr(dst, dst, 0)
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

// bnitab branches to miss unless the heap slot at addr holds a value of itab,
// with the slot's itab in X16.
func (m *Machine) bnitab(addr asm.Reg, itab uintptr, miss asm.Label) {
	m.ldr(target.X16, addr, 0)
	m.bnei(uint64(itab), miss)
}

// retain counts one more reference to ref, as Heap.Retain:
// never the null one.
func (m *Machine) retain(ref asm.VReg) {
	skip := m.Label()
	m.count(ref, skip)
	m.Emit(target.ADDI(target.X17, target.X17, 1), target.STR(target.X17, target.X16, 0))
	m.Bind(skip)
}

// releaseAt releases the reference at offset past base.
func (m *Machine) releaseAt(base asm.Reg, offset uintptr) {
	word := m.vreg()
	m.ldr(word, base, offset)
	m.release(word)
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

// release counts one reference to ref less, as Heap.Release:
// never the null one. The last reference leaves through the release stub.
func (m *Machine) release(ref asm.VReg) {
	last, resume := m.Release(ref)
	m.count(ref, resume)
	m.bcmpi(target.OpBLE, target.X17, 1, last)
	m.Emit(target.SUBI(target.X17, target.X17, 1), target.STR(target.X17, target.X16, 0))
	m.Bind(resume)
}

// count points X16 at the reference count of ref and loads it into X17. A
// value that is no reference skips, and so does the null one, a zero index. The
// count stays in X17 past rows that write only X16, as container's do: suspend
// tests it after them.
func (m *Machine) count(ref asm.VReg, skip asm.Label) {
	m.bnref(ref, skip)
	m.Emit(target.SBFX(target.X17, ref, 0, 32))
	m.cbz(target.X17, skip)
	m.ldr(target.X16, Ctx, jit.OffsetRC)
	m.Emit(target.LSLI(target.X17, target.X17, 3), target.ADD(target.X16, target.X16, target.X17))
	m.ldr(target.X17, target.X16, 0)
}

// cbz branches to l when r is zero.
func (m *Machine) cbz(r asm.Reg, l asm.Label) {
	m.Emit(target.CBZLabel(r, l))
}

// sole branches to miss unless the reference count just loaded into X17 is one.
func (m *Machine) sole(miss asm.Label) {
	m.bcmpi(target.OpBNE, target.X17, 1, miss)
}

// bcmpi is bcmp of x with the immediate n.
func (m *Machine) bcmpi(cond target.Op, x asm.Reg, n uint16, l asm.Label) {
	m.Emit(target.CMPI(x, n), target.BCondLabel(cond, l))
}

// orTag sets the tag of a boxed word of kind k in r.
func (m *Machine) orTag(r asm.Reg, k types.Kind) {
	m.ldi(target.X17, types.Mark(k))
	m.Emit(target.ORR(r, r, target.X17))
}

// bnref branches to miss unless ref is tagged Ref, leaving its tag in X16.
func (m *Machine) bnref(ref asm.Reg, miss asm.Label) {
	m.Emit(target.LSRI(target.X16, ref, types.VBits))
	m.bnei(types.Mark(types.KindRef)>>types.VBits, miss)
}

// bnei branches to miss unless X16 holds word; X17 is scratch.
func (m *Machine) bnei(word uint64, miss asm.Label) {
	m.ldi(target.X17, word)
	m.bcmp(target.OpBNE, target.X16, target.X17, miss)
}

// btop branches to miss when X16 lies above Context.Top; X17 is scratch.
func (m *Machine) btop(miss asm.Label) {
	m.ldr(target.X17, Ctx, jit.OffsetTop)
	m.bcmp(target.OpBHI, target.X16, target.X17, miss)
}

// ldr loads dst from offset past base.
func (m *Machine) ldr(dst, base asm.Reg, offset uintptr) {
	m.Emit(target.LDR(dst, base, int16(offset)))
}

// bcmp branches to l when cond holds of x compared with y.
func (m *Machine) bcmp(cond target.Op, x, y asm.Reg, l asm.Label) {
	m.Emit(target.CMP(x, y), target.BCondLabel(cond, l))
}

// elems moves header, the heap data word of an array of elem, to its slice
// header: the Elems embedded in *types.Array for KindRef, else itself.
func (m *Machine) elems(header asm.Reg, elem types.Kind) {
	if elem == types.KindRef {
		m.add(header, header, int64(jit.OffsetArrayElems))
	}
}

// add is dst = x + n for an immediate n.
func (m *Machine) add(dst, x asm.Reg, n int64) {
	if n < 0 {
		m.Emit(target.SUBI(dst, x, uint16(-n)))
		return
	}
	m.Emit(target.ADDI(dst, x, uint16(n)))
}

// setState writes state to the continuation cont.
func (m *Machine) setState(cont asm.Reg, state uint8) {
	m.ldi(target.X16, uint64(state))
	m.Emit(target.STRB(target.X16, cont, int16(m.layout.State)))
}

// ldi loads the constant w into dst.
func (m *Machine) ldi(dst asm.Reg, w uint64) {
	m.Emit(target.LDI(dst, w)...)
}

// ldState loads the state of the continuation cont into X16.
func (m *Machine) ldState(cont asm.Reg) {
	m.Emit(target.LDRB(target.X16, cont, int16(m.layout.State)))
}

// nonzero sets dst to whether x is not zero.
func (m *Machine) nonzero(dst, x asm.Reg) {
	m.Emit(target.CMPI(x, 0), target.CSET(dst, target.CondNE))
}

// log2 is the shift that divides by the power of two n.
func log2(n uintptr) uint8 {
	return uint8(bits.TrailingZeros64(uint64(n)))
}
