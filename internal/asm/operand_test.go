package asm_test

import (
	"testing"

	"github.com/siyul-park/minivm/internal/asm"
	"github.com/stretchr/testify/require"
)

func TestOperand_String(t *testing.T) {
	base := asm.NewPReg(1, asm.RegTypeInt, asm.Width64)
	for _, tt := range []struct {
		op   asm.Operand
		want string
	}{
		{asm.NewVReg(1, asm.RegTypeInt, asm.Width64), "vr1"},
		{base, "x1"},
		{asm.Imm(-1), "#-1"},
		{asm.Label(1), "label1"},
		{asm.Mem{Base: base}, "[x1]"},
		{asm.Mem{Base: base, Offset: 8}, "[x1, #8]"},
		{asm.Slots{}, "#slots"},
	} {
		require.Equal(t, tt.want, tt.op.String())
	}
}
