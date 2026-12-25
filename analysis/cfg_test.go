package analysis_test

import (
	"testing"

	"github.com/siyul-park/minivm/analysis"
	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

func TestCFG(t *testing.T) {
	t.Run("returns the graph the manager cached", func(t *testing.T) {
		m := pass.NewManager()
		fn := types.NewFunctionBuilder(nil).Append(instr.MustNew(instr.RETURN)).MustBuild()

		got, err := analysis.CFG(m, fn)
		require.NoError(t, err)
		require.Equal(t, &analysis.Graph{Blocks: []analysis.Block{{End: 1}}, Exit: -1}, got)

		again, err := analysis.CFG(m, fn)
		require.NoError(t, err)
		require.Same(t, got, again)
	})

	t.Run("reports an invalid jump", func(t *testing.T) {
		fn := types.NewFunctionBuilder(nil).Append(instr.MustNew(instr.BR, 10)).MustBuild()

		_, err := analysis.CFG(pass.NewManager(), fn)

		var jump *analysis.JumpError
		require.ErrorAs(t, err, &jump)
	})
}
