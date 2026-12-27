package arm64_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/internal/asm"
	arm64 "github.com/siyul-park/minivm/internal/asm/arm64"
)

func TestLDI(t *testing.T) {
	tests := []struct {
		val  uint64
		want []asm.Instruction
	}{
		{
			val:  0,
			want: []asm.Instruction{arm64.MOVZ(arm64.X0, 0, 0)},
		},
		{
			val:  0x1234,
			want: []asm.Instruction{arm64.MOVZ(arm64.X0, 0x1234, 0)},
		},
		{
			val:  0x7FF6000000000000,
			want: []asm.Instruction{arm64.MOVZ(arm64.X0, 0x7FF6, 48)},
		},
		{
			val:  0x1234000056780000,
			want: []asm.Instruction{arm64.MOVZ(arm64.X0, 0x5678, 16), arm64.MOVK(arm64.X0, 0x1234, 48)},
		},
		{
			val:  0x12345678,
			want: []asm.Instruction{arm64.MOVZ(arm64.X0, 0x5678, 0), arm64.MOVK(arm64.X0, 0x1234, 16)},
		},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%#x", tt.val), func(t *testing.T) {
			require.Equal(t, tt.want, arm64.LDI(arm64.X0, tt.val))
		})
	}
}
