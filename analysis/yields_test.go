package analysis_test

import (
	"testing"

	"github.com/siyul-park/minivm/analysis"
	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

func TestHasYield(t *testing.T) {
	tests := []struct {
		name string
		code []instr.Instruction
		want bool
	}{
		{"a body that yields", []instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.YIELD), instr.MustNew(instr.RETURN)}, true},
		{"a body that resumes another", []instr.Instruction{instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.RESUME), instr.MustNew(instr.RETURN)}, false},
		{"a body with no code", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, analysis.HasYield(&types.Function{Code: instr.Marshal(tt.code)}))
		})
	}
}
