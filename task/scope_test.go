package task_test

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/task"
	"github.com/siyul-park/minivm/types"
)

func TestScope(t *testing.T) {
	// returns7 returns 7 after recording 3 and starting constant cChild+1.
	returns7 := func(t *testing.T, spawned int) *types.Function {
		return fn(t, func(b *instr.Builder) {
			if spawned != 0 {
				spawn(b, spawned)
				b.Emit(instr.DROP)
			}
			mark(b, 3)
			b.Emit(instr.I32_CONST, 7).Emit(instr.RETURN)
		})
	}
	// stuck sleeps for an hour under a record of id when it is cancelled.
	stuck := func(t *testing.T, id int32) *types.Function {
		return fn(t, func(b *instr.Builder) {
			guard(b, id, func() { sleep(b, hour) })
			b.Emit(instr.I32_CONST, 1).Emit(instr.RETURN)
		})
	}
	// thrower raises an error of code 7.
	thrower := fn(t, func(b *instr.Builder) {
		b.Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, 7).Emit(instr.ERROR_NEW).Emit(instr.THROW)
	})
	// opener returns the result of a scope over constant cChild with a deadline of ns.
	opener := func(t *testing.T, ns int64) *types.Function {
		return fn(t, func(b *instr.Builder) {
			scoped(b, cChild, ns)
			mark(b, 4)
			b.Emit(instr.RETURN)
		})
	}
	// catching opens the same scope under catchCode.
	catching := func(t *testing.T, ns int64) *types.Function {
		return fn(t, func(b *instr.Builder) {
			catchCode(b, func() { scoped(b, cChild, ns); b.Emit(instr.DROP) })
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
	}

	t.Run("refuses a continuation that does not return one value", func(t *testing.T) {
		none := bare(t, func(b *instr.Builder) { b.Emit(instr.RETURN) })

		// The continuation passes through an any global, so the scope's guard
		// refuses it, not Verify.
		root := fn(t, func(b *instr.Builder) {
			catchCode(b, func() {
				b.Emit(instr.CONST_GET, cChild).Emit(instr.CONT_NEW).Emit(instr.GLOBAL_SET, 3).Emit(instr.GLOBAL_GET, 3)
				b.Emit(instr.I64_CONST, 0).Emit(instr.SUSPEND, tScope).Emit(instr.DROP)
			})
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		_, marks, err := play(t, context.Background(), nil, root, none)
		require.NoError(t, err)
		require.Equal(t, []int32{int32(interp.ErrorCode(interp.ErrTypeMismatch))}, marks)
	})

	t.Run("returns the first task's result after every task of the scope ends", func(t *testing.T) {
		slow := fn(t, func(b *instr.Builder) {
			sleep(b, 5e6)
			mark(b, 1)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		got, marks, err := play(t, context.Background(), nil, opener(t, 0), returns7(t, cChild+1), slow)
		require.NoError(t, err)
		require.Equal(t, types.I32(7), got)
		require.Equal(t, []int32{3, 1, 4}, marks)
	})

	t.Run("raises a task's failure at the opener after cancelling the rest of the scope", func(t *testing.T) {
		first := fn(t, func(b *instr.Builder) {
			spawn(b, cChild+1)
			b.Emit(instr.DROP)
			spawn(b, cChild+2)
			b.Emit(instr.DROP)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		_, marks, err := play(t, context.Background(), nil, catching(t, 0), first, thrower, stuck(t, 5))
		require.NoError(t, err)
		require.Equal(t, []int32{5, 7}, marks, "the sibling's finally ran before the opener saw the code")
	})

	t.Run("raises Timeout at the opener when the deadline ends a task that has not returned", func(t *testing.T) {
		first := fn(t, func(b *instr.Builder) {
			spawn(b, cChild+1)
			b.Emit(instr.DROP)
			guard(b, 6, func() { sleep(b, hour) })
			b.Emit(instr.I32_CONST, 1).Emit(instr.RETURN)
		})

		_, marks, err := play(t, context.Background(), nil, catching(t, 1e6), first, stuck(t, 5))
		require.NoError(t, err)
		require.Equal(t, []int32{6, 5, int32(task.Timeout)}, marks)
	})

	t.Run("cancels a submitted task in its worker when the deadline passes", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			first := fn(t, func(b *instr.Builder) {
				b.Emit(instr.CONST_GET, cChild+1).Emit(instr.CLOSURE_NEW).Emit(instr.CONT_NEW).Emit(instr.CONST_GET, cSubmit).Emit(instr.CALL)
				b.Emit(instr.SUSPEND, tAwait).Emit(instr.RETURN)
			})

			_, marks, err := work(t, context.Background(), 1, nil, catching(t, 1e6), first, stuck(t, 5))
			require.NoError(t, err)
			require.Equal(t, []int32{5, int32(task.Timeout)}, marks, "the worker's finally ran before the opener saw Timeout")
		})
	})

	t.Run("returns the first task's value even when the deadline expired", func(t *testing.T) {
		got, marks, err := play(t, context.Background(), nil, opener(t, 1e6), returns7(t, cChild+1), stuck(t, 5))
		require.NoError(t, err)
		require.Equal(t, types.I32(7), got)
		require.Equal(t, []int32{3, 5, 4}, marks)
	})

	t.Run("treats zero as no deadline and a negative duration as a past one", func(t *testing.T) {
		got, _, err := play(t, context.Background(), nil, opener(t, 0), fn(t, func(b *instr.Builder) {
			sleep(b, 1e6)
			b.Emit(instr.I32_CONST, 7).Emit(instr.RETURN)
		}))
		require.NoError(t, err)
		require.Equal(t, types.I32(7), got)

		_, marks, err := play(t, context.Background(), nil, catching(t, -1), returns7(t, 0))
		require.NoError(t, err)
		require.Equal(t, []int32{int32(task.Timeout)}, marks, "the first task never ran")
	})

	t.Run("cancels the scope with its opener and keeps the opener parked until it joins", func(t *testing.T) {
		parent := fn(t, func(b *instr.Builder) {
			guard(b, 7, func() { scoped(b, cChild+1, 0); b.Emit(instr.DROP) })
			b.Emit(instr.I32_CONST, 1).Emit(instr.RETURN)
		})
		root := fn(t, func(b *instr.Builder) {
			spawn(b, cChild)
			b.Emit(instr.GLOBAL_SET, 0)
			sleep(b, 0)
			b.Emit(instr.GLOBAL_GET, 0).Emit(instr.CONST_GET, cCancel).Emit(instr.CALL)
			catchCode(b, func() { b.Emit(instr.GLOBAL_GET, 0).Emit(instr.SUSPEND, tAwait).Emit(instr.DROP) })
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		_, marks, err := play(t, context.Background(), nil, root, parent, stuck(t, 5))
		require.NoError(t, err)
		require.Equal(t, []int32{5, 7, int32(task.Cancelled)}, marks)
	})

	t.Run("raises the failure of a scope over its first task's value", func(t *testing.T) {
		first := fn(t, func(b *instr.Builder) {
			spawn(b, cChild+1)
			b.Emit(instr.DROP)
			b.Emit(instr.I32_CONST, 7).Emit(instr.RETURN)
		})

		_, _, err := play(t, context.Background(), nil, opener(t, 0), first, thrower)
		require.Equal(t, types.ErrorCode(7), interp.ErrorCode(err))
	})

	t.Run("releases what a scope holds", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			loop, done := b.Label(), b.Label()
			b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 10000).Emit(instr.I32_GE_S).BrIf(done)
			scoped(b, cChild, 1e9)
			b.Emit(instr.DROP)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
			b.Bind(done).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		}, types.TypeI32())

		_, _, err := play(t, context.Background(), []interp.Option{interp.WithHeapLimit(256)}, root, fn(t, func(b *instr.Builder) {
			b.Emit(instr.I32_CONST, 1).Emit(instr.RETURN)
		}))
		require.NoError(t, err)
	})
}
