package pass_test

import (
	"testing"

	"github.com/siyul-park/minivm/pass"
	"github.com/stretchr/testify/require"
)

type runner[U, R any] func(*pass.Manager, U) (R, error)

func (r runner[U, R]) Run(m *pass.Manager, unit U) (R, error) {
	return r(m, unit)
}

func TestAnalysis_Get(t *testing.T) {
	t.Run("computes each unit once", func(t *testing.T) {
		calls := 0
		double := &pass.Analysis[int, int]{Run: func(_ *pass.Manager, n int) int { calls++; return 2 * n }}
		m := pass.NewManager()

		require.Equal(t, 2, double.Get(m, 1))
		require.Equal(t, 2, double.Get(m, 1))
		require.Equal(t, 4, double.Get(m, 2))
		require.Equal(t, 2, calls)
	})

	t.Run("caches a nil interface result", func(t *testing.T) {
		calls := 0
		failure := &pass.Analysis[int, error]{Run: func(*pass.Manager, int) error { calls++; return nil }}
		m := pass.NewManager()

		require.NoError(t, failure.Get(m, 1))
		require.NoError(t, failure.Get(m, 1))
		require.Equal(t, 1, calls)
	})

	t.Run("tells analyses of one result type apart", func(t *testing.T) {
		next := &pass.Analysis[int, int]{Run: func(_ *pass.Manager, n int) int { return n + 1 }}
		after := &pass.Analysis[int, int]{Run: func(m *pass.Manager, n int) int { return next.Get(m, n) + 1 }}
		m := pass.NewManager()

		require.Equal(t, 3, after.Get(m, 1))
		require.Equal(t, 2, next.Get(m, 1))
	})
}

func TestManager_Invalidate(t *testing.T) {
	calls := 0
	double := &pass.Analysis[int, int]{Run: func(_ *pass.Manager, n int) int { calls++; return 2 * n }}
	m := pass.NewManager()
	double.Get(m, 1)

	m.Invalidate(true)
	double.Get(m, 1)
	require.Equal(t, 1, calls)

	m.Invalidate(false)
	double.Get(m, 1)
	require.Equal(t, 2, calls)
}
