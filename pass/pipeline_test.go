package pass_test

import (
	"errors"
	"testing"

	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/program"
	"github.com/stretchr/testify/require"
)

func TestNewPipeline(t *testing.T) {
	require.NotNil(t, pass.NewPipeline[*program.Program]())
}

func TestPipeline_Add(t *testing.T) {
	var log []string
	add := func(name string) pass.Pass[*program.Program] {
		return runner[*program.Program, bool](func(*pass.Manager, *program.Program) (bool, error) {
			log = append(log, name)
			return true, nil
		})
	}
	pipeline := pass.NewPipeline[*program.Program]()
	pipeline.Add(add("a"), add("b"))
	pipeline.Add(add("c"))

	_, err := pipeline.Run(pass.NewManager(), program.New(nil))

	require.NoError(t, err)
	require.Equal(t, []string{"a", "b", "c"}, log)
}

func TestPipeline_Run(t *testing.T) {
	t.Run("runs passes in order", func(t *testing.T) {
		var log []string
		pl := pass.NewPipeline[*program.Program]()
		pl.Add(runner[*program.Program, bool](func(*pass.Manager, *program.Program) (bool, error) {
			log = append(log, "a")
			return true, nil
		}))
		pl.Add(runner[*program.Program, bool](func(*pass.Manager, *program.Program) (bool, error) {
			log = append(log, "b")
			return true, nil
		}))

		prog := program.New(nil)
		got, err := pl.Run(pass.NewManager(), prog)
		require.NoError(t, err)
		require.Same(t, prog, got)
		require.Equal(t, []string{"a", "b"}, log)
	})

	t.Run("invalidates analyses when a pass does not preserve them", func(t *testing.T) {
		calls := 0
		m := pass.NewManager()
		size := &pass.Analysis[*program.Program, int]{Run: func(_ *pass.Manager, prog *program.Program) int {
			calls++
			return len(prog.Code)
		}}
		prog := program.New(nil)
		size.Get(m, prog)

		pl := pass.NewPipeline[*program.Program]()
		pl.Add(runner[*program.Program, bool](func(*pass.Manager, *program.Program) (bool, error) {
			return false, nil
		}))

		_, err := pl.Run(m, prog)
		require.NoError(t, err)
		size.Get(m, prog)
		require.Equal(t, 2, calls)
	})

	t.Run("keeps analyses when a pass preserves them", func(t *testing.T) {
		calls := 0
		m := pass.NewManager()
		size := &pass.Analysis[*program.Program, int]{Run: func(_ *pass.Manager, prog *program.Program) int {
			calls++
			return len(prog.Code)
		}}
		prog := program.New(nil)
		size.Get(m, prog)

		pl := pass.NewPipeline[*program.Program]()
		pl.Add(runner[*program.Program, bool](func(*pass.Manager, *program.Program) (bool, error) {
			return true, nil
		}))

		_, err := pl.Run(m, prog)
		require.NoError(t, err)
		size.Get(m, prog)
		require.Equal(t, 1, calls)
	})

	t.Run("invalidates analyses on error", func(t *testing.T) {
		calls := 0
		m := pass.NewManager()
		size := &pass.Analysis[*program.Program, int]{Run: func(_ *pass.Manager, prog *program.Program) int {
			calls++
			return len(prog.Code)
		}}
		prog := program.New(nil)
		size.Get(m, prog)

		pl := pass.NewPipeline[*program.Program]()
		pl.Add(runner[*program.Program, bool](func(*pass.Manager, *program.Program) (bool, error) {
			return true, errors.New("fail")
		}))

		_, err := pl.Run(m, prog)
		require.EqualError(t, err, "fail")
		size.Get(m, prog)
		require.Equal(t, 2, calls)
	})

	t.Run("stops on error", func(t *testing.T) {
		want := errors.New("fail")
		var log []string
		pl := pass.NewPipeline[*program.Program]()
		pl.Add(runner[*program.Program, bool](func(*pass.Manager, *program.Program) (bool, error) {
			log = append(log, "a")
			return true, want
		}))
		pl.Add(runner[*program.Program, bool](func(*pass.Manager, *program.Program) (bool, error) {
			log = append(log, "b")
			return true, nil
		}))

		_, err := pl.Run(pass.NewManager(), program.New(nil))
		require.ErrorIs(t, err, want)
		require.Equal(t, []string{"a"}, log)
	})
}
