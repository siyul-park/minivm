package arm64

import (
	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/ssa"
)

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

// load unboxes a slot: a narrow or f32 payload is the slot's low 32 bits,
// f64 and ref are the whole word. An i64 slot holds the word unchecked; its
// kind guard unboxes it.
func (m *Machine) load(op ssa.Operation) {
	base, ok := m.base(op.Slot)
	if !ok {
		m.Serve()
		return
	}
	m.ldr(m.Reg(op.Results[0]), base, uintptr(op.Slot.Index*8))
}

// store overwrites a slot, releasing its old reference when its declared
// representation is boxed.
func (m *Machine) store(op ssa.Operation) {
	base, ok := m.base(op.Slot)
	if !ok {
		m.Serve()
		return
	}

	word := m.box(op.Args[0])
	if k := m.Slot(op.Slot); k == ssa.TypeRef || k == ssa.TypeI64 {
		word = m.hold(word)
		m.releaseAt(base, uintptr(op.Slot.Index*8))
	}
	m.str(word, base, uintptr(op.Slot.Index*8))
}

func (m *Machine) constant(op ssa.Operation) {
	m.Const(m.Reg(op.Results[0]), op.Const)
}

// base is the register a slot is addressed from: X25 for a local of this
// activation, the globals base for a global, the upvals base for an upval.
func (m *Machine) base(slot ssa.Slot) (asm.Reg, bool) {
	if slot.Index < 0 || slot.Index > imm12 {
		return nil, false
	}
	switch {
	case slot.Space == ssa.SpaceLocal && slot.Base == 0:
		return target.X25, true
	case slot.Space == ssa.SpaceGlobal:
		base := m.vreg()
		m.ldr(base, Ctx, jit.OffsetGlobals)
		return base, true
	case slot.Space == ssa.SpaceUpval && m.upvals != asm.VReg{}:
		return m.upvals, true
	default:
		return nil, false
	}
}
