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
		m := pass.NewAnalysisManager()
		fn := types.NewFunctionBuilder(nil).Append(instr.MustNew(instr.RETURN)).MustBuild()

		got := analysis.CFG.Get(m, fn)
		require.NoError(t, got.Err)
		require.Equal(t, &analysis.Graph{Blocks: []analysis.Block{{End: 1}}, Exit: -1}, got.Graph)
		require.Same(t, got.Graph, analysis.CFG.Get(m, fn).Graph)
	})

	t.Run("reports an invalid jump", func(t *testing.T) {
		fn := types.NewFunctionBuilder(nil).Append(instr.MustNew(instr.BR, 10)).MustBuild()

		var jump *analysis.JumpError
		require.ErrorAs(t, analysis.CFG.Get(pass.NewAnalysisManager(), fn).Err, &jump)
	})
}
