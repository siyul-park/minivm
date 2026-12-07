package task_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/instr"
)

func TestSleep(t *testing.T) {
	// napper sleeps for ns between records of before and after.
	napper := func(t *testing.T, before, after int32, ns int64) func(b *instr.Builder) {
		return func(b *instr.Builder) {
			mark(b, before)
			sleep(b, ns)
			mark(b, after)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		}
	}
	root := func(t *testing.T, children int) func(b *instr.Builder) {
		return func(b *instr.Builder) {
			for child := cChild; child < cChild+children; child++ {
				spawn(b, child)
				b.Emit(instr.DROP)
			}
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		}
	}

	t.Run("wakes the earlier deadline first", func(t *testing.T) {
		slow := fn(t, func(b *instr.Builder) { sleep(b, 100e6); mark(b, 1); b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN) })
		fast := fn(t, func(b *instr.Builder) { sleep(b, 1e6); mark(b, 2); b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN) })

		_, marks, err := play(t, context.Background(), nil, fn(t, root(t, 2)), slow, fast)
		require.NoError(t, err)
		require.Equal(t, []int32{2, 1}, marks)
	})

	t.Run("yields to the other ready tasks for zero and a negative duration", func(t *testing.T) {
		_, marks, err := play(t, context.Background(), nil, fn(t, root(t, 2)),
			fn(t, napper(t, 1, 3, 0)), fn(t, napper(t, 2, 4, -5)))
		require.NoError(t, err)
		require.Equal(t, []int32{1, 2, 3, 4}, marks)
	})
}
