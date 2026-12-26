package pass_test

import (
	"testing"

	"github.com/siyul-park/minivm/pass"
	"github.com/stretchr/testify/require"
)

type runner[U, R any] func(*pass.AnalysisManager, U) (R, error)

func (r runner[U, R]) Run(m *pass.AnalysisManager, unit U) (R, error) {
	return r(m, unit)
}

func TestAnalysis_Get(t *testing.T) {
	t.Run("computes each unit once", func(t *testing.T) {
		calls := 0
		double := &pass.Analysis[int, int]{Run: func(_ *pass.AnalysisManager, n int) int { calls++; return 2 * n }}
		m := pass.NewAnalysisManager()

		require.Equal(t, 2, double.Get(m, 1))
		require.Equal(t, 2, double.Get(m, 1))
		require.Equal(t, 4, double.Get(m, 2))
		require.Equal(t, 2, calls)
	})

	t.Run("caches a nil interface result", func(t *testing.T) {
		calls := 0
		failure := &pass.Analysis[int, error]{Run: func(*pass.AnalysisManager, int) error { calls++; return nil }}
		m := pass.NewAnalysisManager()

		require.NoError(t, failure.Get(m, 1))
		require.NoError(t, failure.Get(m, 1))
		require.Equal(t, 1, calls)
	})

	t.Run("tells analyses of one result type apart", func(t *testing.T) {
		next := &pass.Analysis[int, int]{Run: func(_ *pass.AnalysisManager, n int) int { return n + 1 }}
		after := &pass.Analysis[int, int]{Run: func(m *pass.AnalysisManager, n int) int { return next.Get(m, n) + 1 }}
		m := pass.NewAnalysisManager()

		require.Equal(t, 3, after.Get(m, 1))
		require.Equal(t, 2, next.Get(m, 1))
	})
}

func TestAnalysisManager_Invalidate(t *testing.T) {
	for _, tt := range []struct {
		name      string
		preserved pass.Preserved
		calls     [2]int
	}{
		{name: "none", preserved: pass.None, calls: [2]int{2, 2}},
		{name: "cfg", preserved: pass.CFG, calls: [2]int{1, 2}},
		{name: "all", preserved: pass.All, calls: [2]int{1, 1}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var calls [2]int
			shape := &pass.Analysis[int, int]{CFG: true, Run: func(*pass.AnalysisManager, int) int { calls[0]++; return 0 }}
			content := &pass.Analysis[int, int]{Run: func(*pass.AnalysisManager, int) int { calls[1]++; return 0 }}
			m := pass.NewAnalysisManager()
			shape.Get(m, 1)
			content.Get(m, 1)

			m.Invalidate(tt.preserved)

			shape.Get(m, 1)
			content.Get(m, 1)
			require.Equal(t, tt.calls, calls)
		})
	}
}
