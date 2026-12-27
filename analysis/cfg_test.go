package analysis_test

import (
	"slices"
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

		got := m.Get(analysis.CFG, fn)
		require.NoError(t, got.Err)
		require.Equal(t, &analysis.Graph{Blocks: []analysis.Block{{End: 1}}, Exit: -1}, got.Graph)
		require.Same(t, got.Graph, m.Get(analysis.CFG, fn).Graph)
	})

	t.Run("starts a block at a handler's catch", func(t *testing.T) {
		fn := types.NewFunctionBuilder(nil).Append(instr.MustNew(instr.NOP), instr.MustNew(instr.NOP), instr.MustNew(instr.RETURN)).MustBuild()
		fn.Handlers = []instr.Handler{{Start: 0, End: 1, Catch: 2}}

		got := pass.NewManager().Get(analysis.CFG, fn)
		require.NoError(t, got.Err)
		require.True(t, slices.ContainsFunc(got.Graph.Blocks, func(b analysis.Block) bool { return b.Start == 2 }))
	})

	t.Run("reports an invalid jump", func(t *testing.T) {
		fn := types.NewFunctionBuilder(nil).Append(instr.MustNew(instr.BR, 10)).MustBuild()

		var jump *analysis.JumpError
		require.ErrorAs(t, pass.NewManager().Get(analysis.CFG, fn).Err, &jump)
	})
}
