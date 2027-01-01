package task_test

import (
	"context"
	"errors"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/task"
	"github.com/siyul-park/minivm/types"
)

// call emits the call of the blocking host function constant h and the resume
// that lets it suspend through to the scheduler.
func call(b *instr.Builder, h int) {
	b.Emit(instr.CONST_GET, uint64(h)).Emit(instr.CALL).Resume(nil)
}

func TestBlocking(t *testing.T) {
	wide := int64(1) << 60
	signature := func(typ types.Type) *types.FunctionType {
		return &types.FunctionType{Params: []types.Type{typ}, Returns: []types.Type{typ}}
	}

	t.Run("passes scalars and strings in and out", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			typ  types.Type
			push func(b *instr.Builder)
			fn   func(ctx context.Context, params []types.Value) ([]types.Value, error)
			want types.Value
		}{
			{
				name: "i32",
				typ:  types.TypeI32(),
				push: func(b *instr.Builder) { b.Emit(instr.I32_CONST, 41) },
				fn: func(_ context.Context, params []types.Value) ([]types.Value, error) {
					return []types.Value{params[0].(types.I32) + 1}, nil
				},
				want: types.I32(42),
			},
			{
				name: "wide i64",
				typ:  types.TypeI64(),
				push: func(b *instr.Builder) { b.Emit(instr.I64_CONST, uint64(wide)) },
				fn: func(_ context.Context, params []types.Value) ([]types.Value, error) {
					return []types.Value{params[0].(types.I64) + 1}, nil
				},
				want: types.I64(wide + 1),
			},
			{
				name: "string",
				typ:  types.TypeString(),
				push: func(b *instr.Builder) { b.Emit(instr.CONST_GET, cChild+1) },
				fn: func(_ context.Context, params []types.Value) ([]types.Value, error) {
					return []types.Value{params[0].(types.String) + "!"}, nil
				},
				want: types.String("hi!"),
			},
		} {
			host, err := task.Blocking(signature(tc.typ), tc.fn)
			require.NoError(t, err, tc.name)
			root := fn(t, func(b *instr.Builder) {
				tc.push(b)
				call(b, cChild)
				b.Emit(instr.RETURN)
			})

			got, _, err := play(t, context.Background(), nil, root, host, types.String("hi"))
			require.NoError(t, err, tc.name)
			require.Equal(t, tc.want, got, tc.name)
		}
	})

	t.Run("takes a boxed result only when it is inline and of the declared kind", func(t *testing.T) {
		for name, tc := range map[string]struct {
			result types.Value
			fails  bool
		}{
			"same kind":  {result: types.BoxI32(42)},
			"other kind": {result: types.BoxF32(1), fails: true},
			"reference":  {result: types.BoxRef(1), fails: true},
		} {
			host, err := task.Blocking(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}, func(context.Context, []types.Value) ([]types.Value, error) {
				return []types.Value{tc.result}, nil
			})
			require.NoError(t, err, name)
			root := fn(t, func(b *instr.Builder) {
				call(b, cChild)
				b.Emit(instr.RETURN)
			})

			got, _, err := play(t, context.Background(), nil, root, host)
			if tc.fails {
				require.Equal(t, interp.TrapCodeTypeMismatch, interp.ErrorCode(err), name)
				continue
			}
			require.NoError(t, err, name)
			require.Equal(t, types.I32(42), got, name)
		}
	})

	t.Run("lets other tasks run while the function blocks", func(t *testing.T) {
		gate := make(chan struct{})
		wait, err := task.Blocking(&types.FunctionType{}, func(ctx context.Context, _ []types.Value) ([]types.Value, error) {
			select {
			case <-gate:
			case <-ctx.Done():
			}
			return nil, nil
		})
		require.NoError(t, err)
		open := interp.NewHostFunction(&types.FunctionType{}, func(*interp.Interpreter, []types.Boxed, []types.Boxed) (int, *types.Tag, error) {
			close(gate)
			return 0, nil, nil
		})
		blocked := fn(t, func(b *instr.Builder) {
			call(b, cChild)
			mark(b, 1)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		opener := fn(t, func(b *instr.Builder) {
			b.Emit(instr.CONST_GET, cChild+1).Emit(instr.CALL)
			mark(b, 2)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		root := fn(t, func(b *instr.Builder) {
			spawn(b, cChild+2)
			b.Emit(instr.DROP)
			spawn(b, cChild+3)
			b.Emit(instr.DROP)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		_, marks, err := play(t, context.Background(), nil, root, wait, open, blocked, opener)
		require.NoError(t, err)
		require.Equal(t, []int32{2, 1}, marks)
	})

	t.Run("raises the function's error in the guest", func(t *testing.T) {
		boom, err := task.Blocking(&types.FunctionType{}, func(context.Context, []types.Value) ([]types.Value, error) {
			return nil, errors.New("boom")
		})
		require.NoError(t, err)
		root := fn(t, func(b *instr.Builder) {
			catchCode(b, func() { call(b, cChild) })
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		_, marks, err := play(t, context.Background(), nil, root, boom)
		require.NoError(t, err)
		require.Equal(t, []int32{int32(interp.TrapCodeHostError)}, marks)
	})

	t.Run("raises an error when the function ends its goroutine", func(t *testing.T) {
		exits, err := task.Blocking(&types.FunctionType{}, func(context.Context, []types.Value) ([]types.Value, error) {
			runtime.Goexit()
			return nil, nil
		})
		require.NoError(t, err)
		root := fn(t, func(b *instr.Builder) {
			catchCode(b, func() { call(b, cChild) })
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		_, marks, err := play(t, context.Background(), nil, root, exits)
		require.NoError(t, err)
		require.Equal(t, []int32{int32(interp.TrapCodeHostError)}, marks)
	})

	t.Run("cancels the function's context with its parked task and joins it", func(t *testing.T) {
		stopped := make(chan struct{})
		hang, err := task.Blocking(&types.FunctionType{}, func(ctx context.Context, _ []types.Value) ([]types.Value, error) {
			<-ctx.Done()
			close(stopped)
			return nil, ctx.Err()
		})
		require.NoError(t, err)
		child := fn(t, func(b *instr.Builder) {
			call(b, cChild)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		root := fn(t, func(b *instr.Builder) {
			spawn(b, cChild+1)
			b.Emit(instr.GLOBAL_SET, 0)
			sleep(b, 0)
			b.Emit(instr.GLOBAL_GET, 0).Emit(instr.CONST_GET, cCancel).Emit(instr.CALL)
			catchCode(b, func() { b.Emit(instr.GLOBAL_GET, 0).Emit(instr.SUSPEND, tAwait).Emit(instr.DROP) })
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		_, marks, err := play(t, context.Background(), nil, root, hang, child)
		require.NoError(t, err)
		require.Equal(t, []int32{int32(task.Cancelled)}, marks)
		select {
		case <-stopped:
		default:
			require.Fail(t, "the function's context was not done when Run returned")
		}
	})

	t.Run("cancels a function that a cancelled task starts", func(t *testing.T) {
		stopped := make(chan struct{})
		hang, err := task.Blocking(&types.FunctionType{}, func(ctx context.Context, _ []types.Value) ([]types.Value, error) {
			<-ctx.Done()
			close(stopped)
			return nil, nil
		})
		require.NoError(t, err)
		child := fn(t, func(b *instr.Builder) {
			call(b, cChild)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		root := fn(t, func(b *instr.Builder) {
			channel(b, 0, 1)
			spawn(b, cChild+1)
			b.Emit(instr.GLOBAL_SET, 0)
			b.Emit(instr.GLOBAL_GET, 0).Emit(instr.CONST_GET, cCancel).Emit(instr.CALL)
			recvMark(b, 1)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		t.Cleanup(cancel)

		_, _, err = play(t, ctx, nil, root, hang, child)
		require.ErrorIs(t, err, task.ErrDeadlock, "the function ended with its task, so nothing is left to wait for")
		select {
		case <-stopped:
		default:
			require.Fail(t, "the function was not stopped")
		}
	})

	t.Run("stops and joins the function when the run's context ends", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		stopped := make(chan struct{})
		hang, err := task.Blocking(&types.FunctionType{}, func(fctx context.Context, _ []types.Value) ([]types.Value, error) {
			cancel()
			<-fctx.Done()
			close(stopped)
			return nil, nil
		})
		require.NoError(t, err)
		root := fn(t, func(b *instr.Builder) {
			call(b, cChild)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		_, _, err = play(t, ctx, nil, root, hang)
		require.ErrorIs(t, err, context.Canceled)
		select {
		case <-stopped:
		default:
			require.Fail(t, "the function was not joined")
		}
	})

	t.Run("rejects a type the guest cannot pass by value", func(t *testing.T) {
		_, err := task.Blocking(&types.FunctionType{Params: []types.Type{types.NewArrayType(types.TypeI32())}},
			func(context.Context, []types.Value) ([]types.Value, error) { return nil, nil })
		require.ErrorIs(t, err, interp.ErrTypeMismatch)
	})

	t.Run("refuses a call without room for the await before starting the function", func(t *testing.T) {
		var called atomic.Bool
		hang, err := task.Blocking(&types.FunctionType{}, func(context.Context, []types.Value) ([]types.Value, error) {
			called.Store(true)
			return nil, nil
		})
		require.NoError(t, err)
		b := instr.NewBuilder()
		call(b, 0)
		code, err := b.Assemble()
		require.NoError(t, err)
		vm := interp.MustNew(program.New(code, program.WithConstants(hang)), interp.WithScheduler(task.New()))
		defer vm.Close()

		require.ErrorIs(t, vm.Run(context.Background()), interp.ErrStackOverflow, "a program without task.Await has no room for its param")
		require.False(t, called.Load())
	})

	t.Run("releases what a call holds", func(t *testing.T) {
		echo, err := task.Blocking(signature(types.TypeString()), func(_ context.Context, params []types.Value) ([]types.Value, error) {
			return params, nil
		})
		require.NoError(t, err)
		root := fn(t, func(b *instr.Builder) {
			loop, done := b.Label(), b.Label()
			b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 10000).Emit(instr.I32_GE_S).BrIf(done)
			b.Emit(instr.CONST_GET, cChild+1)
			call(b, cChild)
			b.Emit(instr.DROP)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
			b.Bind(done).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		}, types.TypeI32())

		_, _, err = play(t, context.Background(), []interp.Option{interp.WithHeapLimit(256)}, root, echo, types.String("s"))
		require.NoError(t, err)
	})
}
