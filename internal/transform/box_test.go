package transform_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/types"
)

func TestNewBoxPass(t *testing.T) {
	t.Run("returns a pass over ssa.Function", func(t *testing.T) {
		var p pass.Pass[*ssa.Function] = transform.NewBoxPass(nil)
		require.NotNil(t, p)
	})
}

func TestBoxPass_Run(t *testing.T) {
	// terminate returns n raw i64 constants under term, with a state naming
	// them as the top of its frame's stack.
	terminate := func(term ssa.Term, n int) *ssa.Function {
		b := ssa.New("f")
		entry := b.Block()
		args := make([]ssa.Value, n)
		stack := make([]ssa.Operand, n)
		for i := range args {
			args[i] = b.Value(ssa.TypeI64)
			b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 1 << 60, Results: []ssa.Value{args[i]}})
			stack[i] = ssa.Operand{Value: args[i]}
		}
		state := b.Value(ssa.TypeState)
		b.Add(entry, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1, Returns: n, Stack: stack}}, Results: []ssa.Value{state}})
		b.Term(entry, ssa.Terminator{Term: term, Args: args, State: state})
		return b.Build()
	}
	// stacks returns the top frame's stack of every state operation, in order.
	stacks := func(fn *ssa.Function) [][]ssa.Operand {
		var out [][]ssa.Operand
		for _, operation := range fn.Block(0).Operations {
			if operation.Op == ssa.OpState {
				out = append(out, operation.Frames[0].Stack)
			}
		}
		return out
	}

	t.Run("boxes every i64 result of a return at a state owning the earlier boxes", func(t *testing.T) {
		fn := terminate(ssa.TermReturn, 2)

		preserved, err := transform.NewBoxPass(nil).Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.False(t, preserved)
		require.NoError(t, ssa.Verify(fn))
		require.Equal(t, 2, countOperations(fn, ssa.OpBox))
		term := fn.Block(0).Terminator
		for _, arg := range term.Args {
			require.Equal(t, ssa.TypeRef, fn.Type(arg))
		}
		// original, first box, second box, terminator.
		got := stacks(fn)
		require.Len(t, got, 4)
		require.False(t, got[1][0].Owned)
		require.False(t, got[1][1].Owned)
		require.True(t, got[2][0].Owned)
		require.False(t, got[2][1].Owned)
		require.Equal(t, []ssa.Operand{{Value: term.Args[0], Owned: true}, {Value: term.Args[1], Owned: true}}, got[3])
	})

	t.Run("keeps raw the results a register convention keeps raw", func(t *testing.T) {
		fn := terminate(ssa.TermReturn, 2)

		_, err := transform.NewBoxPass([]types.Kind{types.KindI64, types.KindRef}).Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.Equal(t, 1, countOperations(fn, ssa.OpBox))
		term := fn.Block(0).Terminator
		require.Equal(t, ssa.TypeI64, fn.Type(term.Args[0]))
		require.Equal(t, ssa.TypeRef, fn.Type(term.Args[1]))
	})

	t.Run("boxes every i64 of a complete whatever the register convention", func(t *testing.T) {
		fn := terminate(ssa.TermComplete, 2)

		_, err := transform.NewBoxPass([]types.Kind{types.KindI64, types.KindI64}).Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.Equal(t, 2, countOperations(fn, ssa.OpBox))
	})

	t.Run("reports a function with nothing to box as preserved", func(t *testing.T) {
		fn := terminate(ssa.TermReturn, 2)

		preserved, err := transform.NewBoxPass([]types.Kind{types.KindI64, types.KindI64}).Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.True(t, preserved)
		require.Zero(t, countOperations(fn, ssa.OpBox))
	})

	t.Run("fails when the terminator state does not name its results", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		x, state := b.Value(ssa.TypeI64), b.Value(ssa.TypeState)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 1 << 60, Results: []ssa.Value{x}})
		b.Add(entry, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1}}, Results: []ssa.Value{state}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{x}, State: state})
		fn := b.Build()

		_, err := transform.NewBoxPass(nil).Run(pass.NewManager(), fn)

		require.ErrorIs(t, err, transform.ErrUnsupported)
	})
}
