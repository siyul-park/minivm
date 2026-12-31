package task_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/task"
	"github.com/siyul-park/minivm/types"
)

func TestAwait(t *testing.T) {
	// thrower raises an error of code 7.
	thrower := fn(t, func(b *instr.Builder) {
		b.Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, 7).Emit(instr.ERROR_NEW).Emit(instr.THROW)
	})

	t.Run("returns a result to every awaiter, parked or not", func(t *testing.T) {
		producer := fn(t, func(b *instr.Builder) {
			sleep(b, 0)
			b.Emit(instr.I32_CONST, 7).Emit(instr.RETURN)
		})
		relay := fn(t, func(b *instr.Builder) {
			b.Emit(instr.GLOBAL_GET, 0).Emit(instr.SUSPEND, tAwait).Emit(instr.RETURN)
		})
		root := fn(t, func(b *instr.Builder) {
			spawn(b, cChild)
			b.Emit(instr.GLOBAL_SET, 0)
			spawn(b, cChild+1)
			b.Emit(instr.GLOBAL_SET, 1)
			b.Emit(instr.GLOBAL_GET, 0).Emit(instr.SUSPEND, tAwait).Emit(instr.DROP)
			b.Emit(instr.GLOBAL_GET, 0).Emit(instr.SUSPEND, tAwait).Emit(instr.DROP)
			b.Emit(instr.GLOBAL_GET, 1).Emit(instr.SUSPEND, tAwait).Emit(instr.RETURN)
		})

		got, _, err := play(t, context.Background(), nil, root, producer, relay)
		require.NoError(t, err)
		require.Equal(t, types.I32(7), got)
	})

	t.Run("keeps the value of a done future whose awaiter held the last reference", func(t *testing.T) {
		producer := fn(t, func(b *instr.Builder) {
			b.Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, 7).Emit(instr.ERROR_NEW).Emit(instr.RETURN)
		})
		root := fn(t, func(b *instr.Builder) {
			spawn(b, cChild)
			sleep(b, 0)
			b.Emit(instr.SUSPEND, tAwait)
			// A new error would take a cell the await had freed.
			b.Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, 9).Emit(instr.ERROR_NEW).Emit(instr.DROP)
			b.Emit(instr.ERROR_CODE).Emit(instr.RETURN)
		})

		got, _, err := play(t, context.Background(), nil, root, producer)
		require.NoError(t, err)
		require.Equal(t, types.I32(7), got)
	})

	t.Run("rethrows a failed task's error", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			spawn(b, cChild)
			b.Emit(instr.SUSPEND, tAwait).Emit(instr.RETURN)
		})

		_, _, err := play(t, context.Background(), nil, root, thrower)
		require.Equal(t, types.ErrorCode(7), interp.ErrorCode(err))
	})

	t.Run("cancels the siblings of the first failure and returns it", func(t *testing.T) {
		stuck := fn(t, func(b *instr.Builder) {
			guard(b, 5, func() { sleep(b, hour) })
			b.Emit(instr.I32_CONST, 1).Emit(instr.RETURN)
		})
		root := fn(t, func(b *instr.Builder) {
			spawn(b, cChild)
			b.Emit(instr.GLOBAL_SET, 0)
			spawn(b, cChild+1)
			b.Emit(instr.DROP)
			b.Emit(instr.GLOBAL_GET, 0).Emit(instr.SUSPEND, tAwait).Emit(instr.RETURN)
		})

		_, marks, err := play(t, context.Background(), nil, root, stuck, thrower)
		require.Equal(t, types.ErrorCode(7), interp.ErrorCode(err))
		require.Equal(t, []int32{5}, marks)
	})

	t.Run("throws a type mismatch for a null that is not a future", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			b.Emit(instr.GLOBAL_GET, 0).Emit(instr.SUSPEND, tAwait).Emit(instr.RETURN)
		})

		_, _, err := play(t, context.Background(), nil, root)
		require.Equal(t, interp.TrapCodeTypeMismatch, interp.ErrorCode(err))
	})

	t.Run("reports a deadlock after cancelling every waiter", func(t *testing.T) {
		waiting := func(id int32, global uint64) *types.Function {
			return fn(t, func(b *instr.Builder) {
				guard(b, id, func() { b.Emit(instr.GLOBAL_GET, global).Emit(instr.SUSPEND, tAwait).Emit(instr.DROP) })
				b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
			})
		}
		root := fn(t, func(b *instr.Builder) {
			spawn(b, cChild)
			b.Emit(instr.GLOBAL_SET, 0)
			spawn(b, cChild+1)
			b.Emit(instr.GLOBAL_SET, 1)
			guard(b, 3, func() { b.Emit(instr.GLOBAL_GET, 0).Emit(instr.SUSPEND, tAwait).Emit(instr.DROP) })
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		_, marks, err := play(t, context.Background(), nil, root, waiting(1, 1), waiting(2, 0))
		require.ErrorIs(t, err, task.ErrDeadlock)
		require.Equal(t, []int32{3, 1, 2}, marks, "each waiter's finally ran, in task order")
	})
}
