package arm64

import (
	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/ssa"
)

// Move copies src into dst of the same bank.
func (m *Machine) Move(dst, src asm.VReg) {
	if dst.Type() == asm.RegTypeFloat {
		m.fmov(dst, src)
		return
	}
	m.mov(dst, src)
}

// choose is the select operation: the first operand when the third is not zero,
// else the second.
func (m *Machine) choose(op ssa.Operation) {
	yes, no, dst := m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Reg(op.Results[0])
	m.Emit(target.CMPI(m.Reg(op.Args[2]), 0))
	if dst.Type() == asm.RegTypeFloat {
		m.Emit(target.FCSEL(dst, yes, no, target.CondNE))
		return
	}
	m.Emit(target.CSEL(dst, yes, no, target.CondNE))
}
