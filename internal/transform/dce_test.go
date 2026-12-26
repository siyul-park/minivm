package transform_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/types"
)

func TestNewDCEPass(t *testing.T) {
	t.Run("returns a pass over ssa.Function", func(t *testing.T) {
		var p pass.Pass[*ssa.Function] = transform.NewDCEPass()
		require.NotNil(t, p)
	})
}

func TestDCEPass_Run(t *testing.T) {
	t.Run("removes a pure operation whose result nothing reads", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		x, unused := b.Value(ssa.TypeI32), b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 1, Results: []ssa.Value{x}})
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 2, Results: []ssa.Value{unused}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{x}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewAnalysisManager(), fn))

		preserved, err := transform.NewDCEPass().Run(pass.NewAnalysisManager(), fn)

		require.NoError(t, err)
		require.NotEqual(t, pass.All, preserved)
		require.NoError(t, ssa.Verify(pass.NewAnalysisManager(), fn))
		require.Equal(t, "func f\nblk0: ()\n\tv1:i32 = const 1\n\treturn v1\n", ssa.Format(fn))
	})

	t.Run("keeps an operation with an effect even when its result is unused", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		array := b.Param(entry, ssa.TypeRef)
		length := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpArrayLen, Args: []ssa.Value{array}, State: deoptState(b, entry), Results: []ssa.Value{length}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermComplete})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewAnalysisManager(), fn))

		preserved, err := transform.NewDCEPass().Run(pass.NewAnalysisManager(), fn)

		require.NoError(t, err)
		require.Equal(t, pass.All, preserved)
		require.NoError(t, ssa.Verify(pass.NewAnalysisManager(), fn))
		require.Contains(t, ssa.Format(fn), "array.len")
	})

	t.Run("keeps a division whose quotient is unused, since it may trap", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		x, y := b.Param(entry, ssa.TypeI32), b.Param(entry, ssa.TypeI32)
		quotient := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpIntSDiv, Args: []ssa.Value{x, y}, State: deoptState(b, entry), Results: []ssa.Value{quotient}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermComplete})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewAnalysisManager(), fn))

		preserved, err := transform.NewDCEPass().Run(pass.NewAnalysisManager(), fn)

		require.NoError(t, err)
		require.Equal(t, pass.All, preserved)
		require.Contains(t, ssa.Format(fn), "int.sdiv")
	})

	t.Run("removes a block unreachable from the entry", func(t *testing.T) {
		b := ssa.New("f")
		entry, live := b.Block(), b.Block()
		orphan := b.Block()
		b.Term(entry, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: live}}})
		b.Term(live, ssa.Terminator{Term: ssa.TermComplete})
		b.Term(orphan, ssa.Terminator{Term: ssa.TermComplete})
		fn := b.Build()
		require.Equal(t, 3, fn.Len())

		preserved, err := transform.NewDCEPass().Run(pass.NewAnalysisManager(), fn)

		require.NoError(t, err)
		require.NotEqual(t, pass.All, preserved)
		require.NoError(t, ssa.Verify(pass.NewAnalysisManager(), fn))
		require.Equal(t, 2, fn.Len())
	})

	t.Run("keeps a pure operation a deopt frame alone still references", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		x, y, sum, state := b.Value(ssa.TypeI32), b.Value(ssa.TypeI32), b.Value(ssa.TypeI32), b.Value(ssa.TypeState)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 2, Results: []ssa.Value{x}})
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 3, Results: []ssa.Value{y}})
		b.Add(entry, ssa.Operation{Op: ssa.OpIntAdd, Args: []ssa.Value{x, y}, State: deoptState(b, entry), Results: []ssa.Value{sum}})
		b.Add(entry, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1, Stack: []ssa.Operand{{Value: sum}}}}, Results: []ssa.Value{state}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermExit, State: state})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewAnalysisManager(), fn))

		preserved, err := transform.NewDCEPass().Run(pass.NewAnalysisManager(), fn)

		require.NoError(t, err)
		require.Equal(t, pass.All, preserved)
		require.NoError(t, ssa.Verify(pass.NewAnalysisManager(), fn))
		out := ssa.Format(fn)
		require.Contains(t, out, "int.add")
		require.Contains(t, out, "stack=[v3]")
	})

	t.Run("keeps a value only a frame local reads", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		x, y, sum, state := b.Value(ssa.TypeI32), b.Value(ssa.TypeI32), b.Value(ssa.TypeI32), b.Value(ssa.TypeState)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 2, Results: []ssa.Value{x}})
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 3, Results: []ssa.Value{y}})
		b.Add(entry, ssa.Operation{Op: ssa.OpIntAdd, Args: []ssa.Value{x, y}, State: deoptState(b, entry), Results: []ssa.Value{sum}})
		b.Add(entry, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1, Locals: []ssa.Local{{Index: 0, Value: sum}}}}, Results: []ssa.Value{state}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermExit, State: state})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewAnalysisManager(), fn))

		preserved, err := transform.NewDCEPass().Run(pass.NewAnalysisManager(), fn)

		require.NoError(t, err)
		require.Equal(t, pass.All, preserved)
		require.NoError(t, ssa.Verify(pass.NewAnalysisManager(), fn))
		out := ssa.Format(fn)
		require.Contains(t, out, "int.add")
		require.Contains(t, out, "locals=[0=v3]")
	})

	t.Run("keeps a reference only a frame's owned entry names, still owned once renumbered", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		array, dead, state := b.Value(ssa.TypeRef), b.Value(ssa.TypeI32), b.Value(ssa.TypeState)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: uint64(types.BoxRef(3)), Results: []ssa.Value{array}})
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 9, Results: []ssa.Value{dead}})
		b.Add(entry, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1, Stack: []ssa.Operand{{Value: array, Owned: true}}}}, Results: []ssa.Value{state}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermExit, State: state})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewAnalysisManager(), fn))

		preserved, err := transform.NewDCEPass().Run(pass.NewAnalysisManager(), fn)

		require.NoError(t, err)
		require.NotEqual(t, pass.All, preserved)
		require.NoError(t, ssa.Verify(pass.NewAnalysisManager(), fn))
		require.Equal(t, "func f\nblk0: ()\n\tv1:ref = const 3\n\tv2:state = state {addr=1 base=0 ip=0 returns=0 stack=[v1 owned]}\n\texit state v2\n", ssa.Format(fn))
	})

	t.Run("removes an OpState nothing still resumes into, once the guard that alone used it is gone", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		state := b.Value(ssa.TypeState)
		b.Add(entry, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1}}, Results: []ssa.Value{state}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermComplete})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewAnalysisManager(), fn))

		preserved, err := transform.NewDCEPass().Run(pass.NewAnalysisManager(), fn)

		require.NoError(t, err)
		require.NotEqual(t, pass.All, preserved)
		require.NoError(t, ssa.Verify(pass.NewAnalysisManager(), fn))
		require.NotContains(t, ssa.Format(fn), "state")
	})

	t.Run("keeps a pure operation that feeds a live guard even though nothing else reads it", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		array := b.Param(entry, ssa.TypeRef)
		zero := b.Value(ssa.TypeI32)
		state := b.Value(ssa.TypeState)
		length := b.Value(ssa.TypeI32)
		refined := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 0, Results: []ssa.Value{zero}})
		b.Add(entry, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1}}, Results: []ssa.Value{state}})
		b.Add(entry, ssa.Operation{Op: ssa.OpArrayLen, Args: []ssa.Value{array}, State: deoptState(b, entry), Results: []ssa.Value{length}})
		b.Add(entry, ssa.Operation{Op: ssa.OpGuardValue, Args: []ssa.Value{length, zero}, State: state, Results: []ssa.Value{refined}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermComplete})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewAnalysisManager(), fn))

		preserved, err := transform.NewDCEPass().Run(pass.NewAnalysisManager(), fn)

		require.NoError(t, err)
		require.Equal(t, pass.All, preserved)
		require.NoError(t, ssa.Verify(pass.NewAnalysisManager(), fn))
		require.Contains(t, ssa.Format(fn), "const 0")
	})

	t.Run("removes a loop param nothing reads and the edge arguments that feed it", func(t *testing.T) {
		b := ssa.New("f")
		entry, head, body, exit := b.Block(), b.Block(), b.Block(), b.Block()
		b.Param(entry, ssa.TypeI32)
		zero, stale := b.Value(ssa.TypeI32), b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 0, Results: []ssa.Value{zero}})
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 9, Results: []ssa.Value{stale}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: head, Args: []ssa.Value{zero, stale}}}})

		i, carried := b.Param(head, ssa.TypeI32), b.Param(head, ssa.TypeI32)
		limit, below := b.Value(ssa.TypeI32), b.Value(ssa.TypeI1)
		b.Add(head, ssa.Operation{Op: ssa.OpConst, Const: 3, Results: []ssa.Value{limit}})
		b.Add(head, ssa.Operation{Op: ssa.OpIntCmp, Cond: ssa.CondSLT, Args: []ssa.Value{i, limit}, State: deoptState(b, head), Results: []ssa.Value{below}})
		b.Term(head, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{below}, Edges: []ssa.Edge{{Block: body}, {Block: exit}}})

		one, next := b.Value(ssa.TypeI32), b.Value(ssa.TypeI32)
		b.Add(body, ssa.Operation{Op: ssa.OpConst, Const: 1, Results: []ssa.Value{one}})
		b.Add(body, ssa.Operation{Op: ssa.OpIntAdd, Args: []ssa.Value{i, one}, State: deoptState(b, body), Results: []ssa.Value{next}})
		b.Term(body, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: head, Args: []ssa.Value{next, carried}}}})
		b.Term(exit, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{i}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewAnalysisManager(), fn))

		preserved, err := transform.NewDCEPass().Run(pass.NewAnalysisManager(), fn)

		require.NoError(t, err)
		require.NotEqual(t, pass.All, preserved)
		require.NoError(t, ssa.Verify(pass.NewAnalysisManager(), fn))
		require.Len(t, fn.Block(0).Params, 1)
		require.Len(t, fn.Block(1).Params, 1)
		require.Len(t, fn.Block(0).Terminator.Edges[0].Args, 1)
		require.Len(t, fn.Block(2).Terminator.Edges[0].Args, 1)
		require.NotContains(t, ssa.Format(fn), "const 9")
	})

	t.Run("keeps a loop param only a frame local reads", func(t *testing.T) {
		b := ssa.New("f")
		entry, head := b.Block(), b.Block()
		zero := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 0, Results: []ssa.Value{zero}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: head, Args: []ssa.Value{zero}}}})
		kept, state := b.Param(head, ssa.TypeI32), b.Value(ssa.TypeState)
		b.Add(head, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1, Locals: []ssa.Local{{Index: 0, Value: kept}}}}, Results: []ssa.Value{state}})
		b.Term(head, ssa.Terminator{Term: ssa.TermExit, State: state})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewAnalysisManager(), fn))

		preserved, err := transform.NewDCEPass().Run(pass.NewAnalysisManager(), fn)

		require.NoError(t, err)
		require.Equal(t, pass.All, preserved)
		require.Len(t, fn.Block(1).Params, 1)
	})

	t.Run("keeps the edge argument of an entry param a back edge feeds", func(t *testing.T) {
		b := ssa.New("f")
		entry, body, exit := b.Block(), b.Block(), b.Block()
		i := b.Param(entry, ssa.TypeI32)
		limit, below := b.Value(ssa.TypeI32), b.Value(ssa.TypeI1)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 3, Results: []ssa.Value{limit}})
		b.Add(entry, ssa.Operation{Op: ssa.OpIntCmp, Cond: ssa.CondSLT, Args: []ssa.Value{i, limit}, State: deoptState(b, entry), Results: []ssa.Value{below}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{below}, Edges: []ssa.Edge{{Block: body}, {Block: exit}}})
		one, next := b.Value(ssa.TypeI32), b.Value(ssa.TypeI32)
		b.Add(body, ssa.Operation{Op: ssa.OpConst, Const: 1, Results: []ssa.Value{one}})
		b.Add(body, ssa.Operation{Op: ssa.OpIntAdd, Args: []ssa.Value{i, one}, State: deoptState(b, body), Results: []ssa.Value{next}})
		b.Term(body, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: entry, Args: []ssa.Value{next}}}})
		b.Term(exit, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{i}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewAnalysisManager(), fn))

		_, err := transform.NewDCEPass().Run(pass.NewAnalysisManager(), fn)

		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewAnalysisManager(), fn))
		require.Contains(t, ssa.Format(fn), "int.add")
	})
}
