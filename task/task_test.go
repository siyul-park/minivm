package task_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/task"
	"github.com/siyul-park/minivm/types"
)

const hour = int64(3600e9)

func TestSpawn(t *testing.T) {
	// thrower raises an error of code 7.
	thrower := func(t *testing.T) *types.Function {
		return fn(t, func(b *instr.Builder) {
			b.Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, 7).Emit(instr.ERROR_NEW).Emit(instr.THROW)
		})
	}
	marker := func(t *testing.T, id int32) *types.Function {
		return fn(t, func(b *instr.Builder) {
			mark(b, id)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
	}

	t.Run("starts tasks in spawn order", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			for child := cChild; child < cChild+3; child++ {
				spawn(b, child)
				b.Emit(instr.DROP)
			}
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		got, marks, err := play(t, context.Background(), nil, root, marker(t, 1), marker(t, 2), marker(t, 3))
		require.NoError(t, err)
		require.Equal(t, types.I32(0), got)
		require.Equal(t, []int32{1, 2, 3}, marks, "the root's scope waits for every task")
	})

	t.Run("fails a spawn into a cancelled scope without running it", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			spawn(b, cChild)
			b.Emit(instr.DROP)
			sleep(b, 0)
			spawn(b, cChild+1)
			b.Emit(instr.GLOBAL_SET, 0)
			catchCode(b, func() { b.Emit(instr.GLOBAL_GET, 0).Emit(instr.SUSPEND, tAwait).Emit(instr.DROP) })
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		_, marks, err := play(t, context.Background(), nil, root, thrower(t), marker(t, 9))
		require.Equal(t, types.ErrorCode(7), interp.ErrorCode(err), "the first failure is the result")
		require.Equal(t, []int32{int32(task.Cancelled)}, marks, "the future failed as cancelled and the task never ran")
	})

	t.Run("refuses a continuation that does not return one value", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			// The continuation passes through an any global, so Spawn's guard
			// refuses it, not Verify.
			catchCode(b, func() {
				b.Emit(instr.CONST_GET, cChild).Emit(instr.CONT_NEW).Emit(instr.GLOBAL_SET, 3).Emit(instr.GLOBAL_GET, 3)
				b.Emit(instr.CONST_GET, cSpawn).Emit(instr.CALL).Emit(instr.DROP)
			})
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		none := bare(t, func(b *instr.Builder) { b.Emit(instr.RETURN) })

		_, marks, err := play(t, context.Background(), nil, root, none)
		require.NoError(t, err)
		require.Equal(t, []int32{int32(interp.ErrorCode(interp.ErrTypeMismatch))}, marks)
	})

	t.Run("needs a runtime", func(t *testing.T) {
		child := fn(t, func(b *instr.Builder) { b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN) })
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
		}, program.WithConstants(child, task.Spawn))
		vm := interp.MustNew(prog)
		t.Cleanup(func() { require.NoError(t, vm.Close()) })

		require.ErrorIs(t, vm.Run(context.Background()), interp.ErrUnhandledTag)
	})

	t.Run("releases what a spawn holds", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			loop, done := b.Label(), b.Label()
			b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 10000).Emit(instr.I32_GE_S).BrIf(done)
			spawn(b, cChild)
			b.Emit(instr.SUSPEND, tAwait).Emit(instr.DROP)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
			b.Bind(done).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		}, types.TypeI32())

		_, _, err := play(t, context.Background(), []interp.Option{interp.WithHeapLimit(256)}, root, marker(t, 1))
		require.NoError(t, err)
	})
}

func TestCancel(t *testing.T) {
	// stuck sleeps for an hour under a record of id when it is cancelled.
	stuck := func(t *testing.T, id int32) *types.Function {
		return fn(t, func(b *instr.Builder) {
			guard(b, id, func() { sleep(b, hour) })
			b.Emit(instr.I32_CONST, 1).Emit(instr.RETURN)
		})
	}
	// cancelled emits a root that starts constant cChild, lets it run to its first wait, cancels it, and awaits it under catchCode.
	cancelled := func(t *testing.T) *types.Function {
		return fn(t, func(b *instr.Builder) {
			spawn(b, cChild)
			b.Emit(instr.GLOBAL_SET, 0)
			sleep(b, 0)
			b.Emit(instr.GLOBAL_GET, 0).Emit(instr.CONST_GET, cCancel).Emit(instr.CALL)
			catchCode(b, func() { b.Emit(instr.GLOBAL_GET, 0).Emit(instr.SUSPEND, tAwait).Emit(instr.DROP) })
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
	}

	t.Run("wakes a sleeping task with Cancelled, runs its finally, and is no failure", func(t *testing.T) {
		got, marks, err := play(t, context.Background(), nil, cancelled(t), stuck(t, 7))
		require.NoError(t, err)
		require.Equal(t, types.I32(0), got)
		require.Equal(t, []int32{7, int32(task.Cancelled)}, marks, "the finally ran, then the awaiter saw Cancelled")
	})

	t.Run("cancels a submitted task in its worker and runs its finally there", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			b.Emit(instr.CONST_GET, cChild).Emit(instr.CLOSURE_NEW).Emit(instr.CONT_NEW).Emit(instr.CONST_GET, cSubmit).Emit(instr.CALL)
			b.Emit(instr.GLOBAL_SET, 0)
			sleep(b, 0)
			b.Emit(instr.GLOBAL_GET, 0).Emit(instr.CONST_GET, cCancel).Emit(instr.CALL)
			catchCode(b, func() { b.Emit(instr.GLOBAL_GET, 0).Emit(instr.SUSPEND, tAwait).Emit(instr.DROP) })
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		got, marks, err := work(t, context.Background(), 1, nil, root, stuck(t, 7))
		require.NoError(t, err)
		require.Equal(t, types.I32(0), got)
		require.Equal(t, []int32{7, int32(task.Cancelled)}, marks, "the worker's finally ran, then the awaiter saw Cancelled")
	})

	t.Run("does not start a submitted task that is still queued", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			for child := cChild; child < cChild+2; child++ {
				b.Emit(instr.CONST_GET, uint64(child)).Emit(instr.CLOSURE_NEW).Emit(instr.CONT_NEW).Emit(instr.CONST_GET, cSubmit).Emit(instr.CALL)
				b.Emit(instr.GLOBAL_SET, uint64(child-cChild))
			}
			for _, g := range []uint64{1, 0} {
				b.Emit(instr.GLOBAL_GET, g).Emit(instr.CONST_GET, cCancel).Emit(instr.CALL)
			}
			for _, g := range []uint64{0, 1} {
				catchCode(b, func() { b.Emit(instr.GLOBAL_GET, g).Emit(instr.SUSPEND, tAwait).Emit(instr.DROP) })
			}
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		queued := fn(t, func(b *instr.Builder) {
			mark(b, 9)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		_, marks, err := work(t, context.Background(), 1, nil, root, stuck(t, 7), queued)
		require.NoError(t, err)
		require.ElementsMatch(t, []int32{7, int32(task.Cancelled), int32(task.Cancelled)}, marks, "the queued task never ran")
	})

	t.Run("cancels again at every wait after a catch", func(t *testing.T) {
		twice := fn(t, func(b *instr.Builder) {
			swallow(b, 1, func() { sleep(b, hour) })
			swallow(b, 2, func() { sleep(b, hour) })
			b.Emit(instr.I32_CONST, 1).Emit(instr.RETURN)
		})

		_, marks, err := play(t, context.Background(), nil, cancelled(t), twice)
		require.NoError(t, err)
		require.Equal(t, []int32{1, 2}, marks)
	})

	t.Run("is idempotent and a no-op on a finished task", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			spawn(b, cChild)
			b.Emit(instr.GLOBAL_SET, 0)
			sleep(b, 0)
			for range 2 {
				b.Emit(instr.GLOBAL_GET, 0).Emit(instr.CONST_GET, cCancel).Emit(instr.CALL)
			}
			catchCode(b, func() { b.Emit(instr.GLOBAL_GET, 0).Emit(instr.SUSPEND, tAwait).Emit(instr.DROP) })
			b.Emit(instr.GLOBAL_GET, 0).Emit(instr.CONST_GET, cCancel).Emit(instr.CALL)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		_, marks, err := play(t, context.Background(), nil, root, stuck(t, 7))
		require.NoError(t, err)
		require.Equal(t, []int32{7, int32(task.Cancelled)}, marks)
	})

	t.Run("lets an operation that does not wait complete", func(t *testing.T) {
		done := fn(t, func(b *instr.Builder) { b.Emit(instr.I32_CONST, 5).Emit(instr.RETURN) })
		awaiting := fn(t, func(b *instr.Builder) {
			swallow(b, 1, func() { sleep(b, hour) })
			b.Emit(instr.GLOBAL_GET, 0).Emit(instr.SUSPEND, tAwait).Emit(instr.DROP)
			mark(b, 2)
			b.Emit(instr.I32_CONST, 1).Emit(instr.RETURN)
		})
		root := fn(t, func(b *instr.Builder) {
			spawn(b, cChild)
			b.Emit(instr.GLOBAL_SET, 0)
			spawn(b, cChild+1)
			b.Emit(instr.GLOBAL_SET, 1)
			sleep(b, 0)
			b.Emit(instr.GLOBAL_GET, 1).Emit(instr.CONST_GET, cCancel).Emit(instr.CALL)
			b.Emit(instr.GLOBAL_GET, 1).Emit(instr.SUSPEND, tAwait).Emit(instr.DROP)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		_, marks, err := play(t, context.Background(), nil, root, done, awaiting)
		require.NoError(t, err)
		require.Equal(t, []int32{1, 2}, marks, "a finished future is awaited even when cancelled")
	})

	t.Run("does nothing to the future of a blocking call", func(t *testing.T) {
		quick, err := task.Blocking(&types.FunctionType{}, func(context.Context, []types.Value) ([]types.Value, error) { return nil, nil })
		require.NoError(t, err)
		root := fn(t, func(b *instr.Builder) {
			got, end := b.Label(), b.Label()
			b.Emit(instr.CONST_GET, cChild).Emit(instr.CALL).Resume([]uint64{tAwait}, got).Br(end)
			b.Bind(got).Emit(instr.SWAP).Emit(instr.CONST_GET, cCancel).Emit(instr.CALL).Emit(instr.DROP)
			b.Bind(end)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		_, _, err = play(t, context.Background(), nil, root, quick)
		require.NoError(t, err)
	})

	t.Run("releases the exception of a cancelled task", func(t *testing.T) {
		sleeper := fn(t, func(b *instr.Builder) {
			sleep(b, hour)
			b.Emit(instr.I32_CONST, 1).Emit(instr.RETURN)
		})
		root := fn(t, func(b *instr.Builder) {
			loop, done := b.Label(), b.Label()
			b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 10000).Emit(instr.I32_GE_S).BrIf(done)
			spawn(b, cChild)
			b.Emit(instr.GLOBAL_SET, 0)
			sleep(b, 0)
			b.Emit(instr.GLOBAL_GET, 0).Emit(instr.CONST_GET, cCancel).Emit(instr.CALL)
			sleep(b, 0)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
			b.Bind(done).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		}, types.TypeI32())

		_, _, err := play(t, context.Background(), []interp.Option{interp.WithHeapLimit(256)}, root, sleeper)
		require.NoError(t, err)
	})
}

func TestProgram(t *testing.T) {
	child := &types.Function{
		Typ:  &types.FunctionType{Returns: []types.Type{types.TypeAny()}},
		Code: instr.Marshal([]instr.Instruction{instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN)}),
	}

	t.Run("links the library and matches the direct path", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			spawn(b, cChild)
			b.Emit(instr.SUSPEND, tAwait).Emit(instr.RETURN)
		})
		direct, _, err := play(t, context.Background(), nil, root, child)
		require.NoError(t, err)

		// app declares what it imports: constant 1 is task.spawn, tag 0 is task.await.
		app := program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
			program.WithTags(&types.Tag{Name: "await", Type: task.Await.Type}),
			program.WithConstants(
				types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeAny()}}).Append(
					instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.CONT_NEW), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
					instr.MustNew(instr.SUSPEND, 0), instr.MustNew(instr.RETURN)).MustBuild(),
				&types.Function{Typ: task.Spawn.Typ},
				child,
			))
		app.Imports = []program.Symbol{
			{Name: "task.spawn", Space: instr.SpaceConst, Index: 1},
			{Name: "task.await", Space: instr.SpaceTag, Index: 0},
		}
		linked, err := program.Link(task.Program(), app)
		require.NoError(t, err)
		vm := interp.MustNew(linked, interp.WithScheduler(task.New()))
		t.Cleanup(func() { require.NoError(t, vm.Close()) })

		require.NoError(t, vm.Run(context.Background()))
		got, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, direct, got)
		require.Equal(t, types.I32(7), got)
	})

	t.Run("exports every library symbol", func(t *testing.T) {
		names := make([]string, 0)
		for _, sym := range task.Program().Exports {
			names = append(names, sym.Name)
		}
		require.ElementsMatch(t, []string{"task.spawn", "task.cancel", "task.submit", "task.channel", "task.close", "task.await", "task.sleep", "task.scope", "task.send", "task.recv"}, names)
	})
}
