package arm64

import (
	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

// stringLen loads a string's length, as stack-code STRING_LEN does: a slot
// holding anything else, null included, is the operation's own type
// mismatch, a trap. The W load of the length word is int32(len).
func (m *Machine) stringLen(op ssa.Operation) {
	addr := m.heap(m.Reg(op.Args[0]))
	m.bnitab(addr, jit.Itab(types.String("")), m.Deopt(jit.ClassTrap))
	data := m.data(addr)
	m.ldr(m.Reg(op.Results[0]), data, jit.OffsetStringLen)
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

// text loads the bytes of the String ref refers to: its data pointer and its
// size. It branches to miss when ref refers to anything else, null included,
// with the heap slot's itab in X16.
func (m *Machine) text(ref asm.Reg, miss asm.Label) (ptr, size asm.VReg) {
	addr := m.heap(ref)
	m.ldr(target.X16, addr, 0)
	m.bnei(uint64(jit.Itab(types.String(""))), miss)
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
