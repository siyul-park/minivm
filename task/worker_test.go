package task_test

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/task"
	"github.com/siyul-park/minivm/types"
)

// submit emits a submit of constant child as a closure over the values the
// stack holds, leaving its future.
func submit(b *instr.Builder, child int) {
	b.Emit(instr.CONST_GET, uint64(child)).Emit(instr.CLOSURE_NEW).Emit(instr.CONT_NEW).Emit(instr.CONST_GET, cSubmit).Emit(instr.CALL)
}

func TestSubmit(t *testing.T) {
	i32Array := types.TypeI32Array()
	// numbers makes the array [3, 4].
	numbers := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{i32Array}},
		func(i *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
			addr, err := i.Alloc(types.TypedArray[int32]{3, 4})
			results[0] = types.BoxRef(addr)
			return 1, nil, err
		})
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
	// stuck sleeps for an hour under a record of 5 when it is cancelled.
	stuck := func(t *testing.T) *types.Function {
		return fn(t, func(b *instr.Builder) {
			guard(b, 5, func() { sleep(b, hour) })
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
	}
	code := func(err error) int32 { return int32(interp.ErrorCode(err)) }

	t.Run("runs a closure over an i32 and an array in a worker", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			b.Emit(instr.I32_CONST, 40).Emit(instr.CONST_GET, cChild+1).Emit(instr.CALL)
			submit(b, cChild)
			b.Emit(instr.SUSPEND, tAwait).Emit(instr.RETURN)
		})
		sum := capturing(t, []types.Type{types.TypeI32(), i32Array}, func(b *instr.Builder) {
			b.Emit(instr.UPVAL_GET, 0)
			b.Emit(instr.UPVAL_GET, 1).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET).Emit(instr.I32_ADD)
			b.Emit(instr.UPVAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_GET).Emit(instr.I32_ADD)
			b.Emit(instr.RETURN)
		})

		got, _, err := work(t, context.Background(), 1, nil, root, sum, numbers)
		require.NoError(t, err)
		require.Equal(t, types.I32(47), got)
	})

	t.Run("returns a string result", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			submit(b, cChild)
			b.Emit(instr.SUSPEND, tAwait).Emit(instr.RETURN)
		})
		text := fn(t, func(b *instr.Builder) { b.Emit(instr.CONST_GET, cChild+1).Emit(instr.RETURN) })

		got, _, err := work(t, context.Background(), 2, nil, root, text, types.String("done"))
		require.NoError(t, err)
		require.Equal(t, types.String("done"), got)
	})

	t.Run("isolates the worker from the owner's arrays and globals", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			b.Emit(instr.CONST_GET, cChild+2).Emit(instr.CALL).Emit(instr.LOCAL_SET, 0)
			boxed(b, 5)
			b.Emit(instr.GLOBAL_SET, 1)
			b.Emit(instr.LOCAL_GET, 0)
			submit(b, cChild)
			b.Emit(instr.SUSPEND, tAwait).Emit(instr.DROP)
			submit(b, cChild+1)
			b.Emit(instr.SUSPEND, tAwait).Emit(instr.DROP)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET).Emit(instr.RETURN)
		}, i32Array)
		writer := capturing(t, []types.Type{i32Array}, func(b *instr.Builder) {
			b.Emit(instr.UPVAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, 99).Emit(instr.ARRAY_SET)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		reader := fn(t, func(b *instr.Builder) {
			zero, end := b.Label(), b.Label()
			b.Emit(instr.GLOBAL_GET, 1).Emit(instr.REF_IS_NULL).BrIf(zero)
			mark(b, 2)
			b.Br(end)
			b.Bind(zero)
			mark(b, 1)
			b.Bind(end)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		got, marks, err := work(t, context.Background(), 1, nil, root, writer, reader, numbers)
		require.NoError(t, err)
		require.Equal(t, types.I32(3), got, "the owner's array is as it was")
		require.Equal(t, []int32{1}, marks, "the worker's globals are zero")
	})

	t.Run("copies at submit, so a later change does not reach a queued task", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			b.Emit(instr.CONST_GET, cChild+2).Emit(instr.CALL).Emit(instr.LOCAL_SET, 0)
			submit(b, cChild)
			b.Emit(instr.LOCAL_SET, 1)
			b.Emit(instr.LOCAL_GET, 0)
			submit(b, cChild+1)
			b.Emit(instr.LOCAL_SET, 2)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, 77).Emit(instr.ARRAY_SET)
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.SUSPEND, tAwait).Emit(instr.DROP)
			b.Emit(instr.LOCAL_GET, 2).Emit(instr.SUSPEND, tAwait).Emit(instr.RETURN)
		}, i32Array, types.TypeAny(), types.TypeAny())
		slow := fn(t, func(b *instr.Builder) {
			sleep(b, int64(20*time.Millisecond))
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		reader := capturing(t, []types.Type{i32Array}, func(b *instr.Builder) {
			b.Emit(instr.UPVAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET).Emit(instr.RETURN)
		})

		got, _, err := work(t, context.Background(), 1, nil, root, slow, reader, numbers)
		require.NoError(t, err)
		require.Equal(t, types.I32(3), got)
	})

	t.Run("raises a worker's exception at an awaiter outside its scope and cancels the siblings", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			catchCode(b, func() { scoped(b, cChild, 0); b.Emit(instr.DROP) })
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		inner := fn(t, func(b *instr.Builder) {
			spawn(b, cChild+1)
			b.Emit(instr.DROP)
			submit(b, cChild+2)
			b.Emit(instr.SUSPEND, tAwait).Emit(instr.RETURN)
		})

		_, marks, err := work(t, context.Background(), 1, nil, root, inner, stuck(t), thrower(t))
		require.NoError(t, err)
		require.ElementsMatch(t, []int32{5, 7}, marks, "the opener got the code and the sibling was cancelled")
	})

	t.Run("fails with the panic of a Close the worker runs, at the end of its task too", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			submit(b, cChild)
			b.Emit(instr.SUSPEND, tAwait).Emit(instr.RETURN)
		})
		drops := fn(t, func(b *instr.Builder) {
			b.Emit(instr.CONST_GET, cChild+1).Emit(instr.CALL).Emit(instr.DROP).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		keeps := fn(t, func(b *instr.Builder) {
			b.Emit(instr.CONST_GET, cChild+1).Emit(instr.CALL).Emit(instr.GLOBAL_SET, 0).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		for _, child := range []*types.Function{drops, keeps} {
			_, _, err := work(t, context.Background(), 1, nil, root, child, closing)
			require.ErrorIs(t, err, errClose)
		}
	})

	t.Run("fails with the panic of a Close in a cancelled task, though the awaiter catches the cancellation", func(t *testing.T) {
		call := func(do func()) *interp.HostFunction {
			return interp.NewHostFunction(&types.FunctionType{}, func(*interp.Interpreter, []types.Boxed, []types.Boxed) (int, *types.Tag, error) {
				do()
				return 0, nil, nil
			})
		}
		cancels := fn(t, func(b *instr.Builder) {
			submit(b, cChild)
			b.Emit(instr.GLOBAL_SET, 0).Emit(instr.CONST_GET, cChild+2).Emit(instr.CALL)
			b.Emit(instr.GLOBAL_GET, 0).Emit(instr.CONST_GET, cCancel).Emit(instr.CALL)
			catchCode(b, func() { b.Emit(instr.GLOBAL_GET, 0).Emit(instr.SUSPEND, tAwait).Emit(instr.DROP) })
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		// nests runs cancels in a scope of a task nothing awaits.
		nests := fn(t, func(b *instr.Builder) {
			spawn(b, cChild+5)
			b.Emit(instr.DROP).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		opens := fn(t, func(b *instr.Builder) {
			scoped(b, cChild+4, 0)
			b.Emit(instr.RETURN)
		})
		for _, root := range []*types.Function{cancels, nests} {
			// The worker's Reset releases a global, its unwinding a local.
			for _, keep := range []instr.Opcode{instr.GLOBAL_SET, instr.LOCAL_SET} {
				keeps := fn(t, func(b *instr.Builder) {
					b.Emit(instr.CONST_GET, cChild+1).Emit(instr.CALL).Emit(keep, 0).Emit(instr.CONST_GET, cChild+3).Emit(instr.CALL)
					sleep(b, hour)
					b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
				}, types.TypeAny())
				kept := make(chan struct{})

				_, _, err := work(t, context.Background(), 1, nil, root, keeps, closing, call(func() { <-kept }), call(func() { close(kept) }), cancels, opens)
				require.ErrorIs(t, err, errClose)
			}
		}
	})

	t.Run("fails with the panic of a Close beside the error of a context that is done", func(t *testing.T) {
		awaits := fn(t, func(b *instr.Builder) {
			submit(b, cChild)
			b.Emit(instr.SUSPEND, tAwait).Emit(instr.RETURN)
		})
		// yields is ready when the worker's completion arrives.
		yields := fn(t, func(b *instr.Builder) {
			submit(b, cChild)
			loop := b.Label()
			b.Emit(instr.DROP).Bind(loop)
			sleep(b, 0)
			b.Br(loop)
		})
		// The worker's Reset releases the global.
		keeps := fn(t, func(b *instr.Builder) {
			b.Emit(instr.CONST_GET, cChild+1).Emit(instr.CALL).Emit(instr.GLOBAL_SET, 0).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		// The cancellation unwinds the local of a running task; only the worker's
		// Reset releases a global, or what a parked task holds.
		held := func(keep instr.Opcode, wait func(b *instr.Builder)) *types.Function {
			return fn(t, func(b *instr.Builder) {
				b.Emit(instr.CONST_GET, cChild+1).Emit(instr.CALL).Emit(keep, 0).Emit(instr.CONST_GET, cChild+2).Emit(instr.CALL)
				wait(b)
			}, types.TypeAny())
		}
		spin := func(b *instr.Builder) {
			loop := b.Label()
			b.Bind(loop).Br(loop)
		}
		park := func(b *instr.Builder) {
			sleep(b, hour)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		}
		for name, tt := range map[string]struct{ root, child *types.Function }{
			"a Close that cancels it":                         {awaits, keeps},
			"a Close that cancels it while a task runs":       {yields, keeps},
			"a Close the cancellation runs":                   {awaits, held(instr.LOCAL_SET, spin)},
			"a Close the cancellation runs while a task runs": {yields, held(instr.LOCAL_SET, spin)},
			"a Close of a parked task":                        {awaits, held(instr.LOCAL_SET, park)},
			"a Close of a running task's global":              {awaits, held(instr.GLOBAL_SET, spin)},
			"a Close of a parked task's global":               {awaits, held(instr.GLOBAL_SET, park)},
		} {
			t.Run(name, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				closes := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeAny()}},
					func(i *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
						addr, err := i.Alloc(&closer{types.Null, cancel})
						results[0] = types.BoxRef(addr)
						return 1, nil, err
					})
				stops := interp.NewHostFunction(&types.FunctionType{}, func(*interp.Interpreter, []types.Boxed, []types.Boxed) (int, *types.Tag, error) {
					cancel()
					return 0, nil, nil
				})

				_, _, err := work(t, ctx, 1, nil, tt.root, tt.child, closes, stops)

				require.ErrorIs(t, err, context.Canceled)
				require.ErrorIs(t, err, errClose)
			})
		}
	})

	t.Run("fails with the panic of a Close of each worker, though one ends the Run for the others, and no handler sees it", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			submit(b, cChild)
			b.Emit(instr.DROP)
			submit(b, cChild+2)
			b.Emit(instr.GLOBAL_SET, 0)
			catchCode(b, func() { b.Emit(instr.GLOBAL_GET, 0).Emit(instr.SUSPEND, tAwait).Emit(instr.DROP) })
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		holding := make(chan struct{})
		signal := func(do func()) *interp.HostFunction {
			return interp.NewHostFunction(&types.FunctionType{}, func(*interp.Interpreter, []types.Boxed, []types.Boxed) (int, *types.Tag, error) {
				do()
				return 0, nil, nil
			})
		}
		spins := fn(t, func(b *instr.Builder) {
			loop := b.Label()
			b.Emit(instr.CONST_GET, cChild+1).Emit(instr.CALL).Emit(instr.LOCAL_SET, 0).Emit(instr.CONST_GET, cChild+3).Emit(instr.CALL)
			b.Bind(loop).Br(loop)
		}, types.TypeAny())
		drops := fn(t, func(b *instr.Builder) {
			b.Emit(instr.CONST_GET, cChild+4).Emit(instr.CALL).Emit(instr.CONST_GET, cChild+1).Emit(instr.CALL).Emit(instr.GLOBAL_SET, 0)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		_, marks, err := work(t, context.Background(), 2, nil, root, spins, closing, drops, signal(func() { close(holding) }), signal(func() { <-holding }))

		require.EqualError(t, err, "close of *task_test.closer: close\nclose of *task_test.closer: close")
		require.Empty(t, marks)
	})

	t.Run("returns the error of the context itself when a scope failed with it first", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		host := func(do func() error) *interp.HostFunction {
			return interp.NewHostFunction(&types.FunctionType{}, func(*interp.Interpreter, []types.Boxed, []types.Boxed) (int, *types.Tag, error) {
				return 0, nil, do()
			})
		}
		root := fn(t, func(b *instr.Builder) {
			spawn(b, cChild)
			b.Emit(instr.DROP)
			catchCode(b, func() { sleep(b, hour) })
			b.Emit(instr.CONST_GET, cChild+2).Emit(instr.CALL)
			sleep(b, hour)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		child := fn(t, func(b *instr.Builder) {
			b.Emit(instr.CONST_GET, cChild+1).Emit(instr.CALL).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		_, _, err := play(t, ctx, nil, root, child, host(func() error { return context.Canceled }), host(func() error {
			cancel()
			return nil
		}))

		require.Equal(t, context.Canceled, err)
	})

	t.Run("starts no queued task once a release failed", func(t *testing.T) {
		landed := make(chan struct{}, 2)
		signal := func(do func()) *interp.HostFunction {
			return interp.NewHostFunction(&types.FunctionType{}, func(*interp.Interpreter, []types.Boxed, []types.Boxed) (int, *types.Tag, error) {
				do()
				return 0, nil, nil
			})
		}
		root := fn(t, func(b *instr.Builder) {
			for _, child := range []int{cChild, cChild, cChild + 2} {
				submit(b, child)
				b.Emit(instr.DROP)
			}
			// Both workers are ending when the root parks.
			b.Emit(instr.CONST_GET, cChild+3).Emit(instr.CALL)
			sleep(b, hour)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		drops := fn(t, func(b *instr.Builder) {
			b.Emit(instr.CONST_GET, cChild+1).Emit(instr.CALL).Emit(instr.DROP).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		queued := fn(t, func(b *instr.Builder) {
			mark(b, 1)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		closes := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeAny()}},
			func(i *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				addr, err := i.Alloc(&closer{types.Null, func() { landed <- struct{}{} }})
				results[0] = types.BoxRef(addr)
				return 1, nil, err
			})
		busy := signal(func() {
			<-landed
			<-landed
		})

		_, marks, err := work(t, context.Background(), 2, nil, root, drops, closes, queued, busy)

		require.ErrorIs(t, err, errClose)
		require.Empty(t, marks)
	})

	t.Run("raises a release failure of another interpreter as the task's error", func(t *testing.T) {
		foreign := interp.NewHostFunction(&types.FunctionType{}, func(*interp.Interpreter, []types.Boxed, []types.Boxed) (int, *types.Tag, error) {
			vm, err := interp.New(program.New(nil))
			require.NoError(t, err)
			addr, err := vm.Alloc(&closer{Value: types.Null})
			require.NoError(t, err)
			return 0, nil, errors.Join(vm.Release(addr), vm.Close())
		})
		child := fn(t, func(b *instr.Builder) {
			b.Emit(instr.CONST_GET, cChild+1).Emit(instr.CALL).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		opens := fn(t, func(b *instr.Builder) {
			catchCode(b, func() {
				scoped(b, cChild, 0)
				b.Emit(instr.DROP)
			})
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		_, marks, err := work(t, context.Background(), 1, nil, opens, child, foreign)

		require.NoError(t, err)
		require.Equal(t, []int32{int32(interp.TrapCodeHostError)}, marks)
	})

	t.Run("keeps a task's own error beside a Close that panics with a cancellation", func(t *testing.T) {
		boom := errors.New("boom")
		root := fn(t, func(b *instr.Builder) {
			submit(b, cChild)
			b.Emit(instr.SUSPEND, tAwait).Emit(instr.RETURN)
		})
		child := fn(t, func(b *instr.Builder) {
			b.Emit(instr.CONST_GET, cChild+1).Emit(instr.CALL).Emit(instr.GLOBAL_SET, 0).Emit(instr.CONST_GET, cChild+2).Emit(instr.CALL)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		closes := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeAny()}},
			func(i *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				addr, err := i.Alloc(&closer{types.Null, func() { panic(types.WrapError(task.Cancelled, errClose)) }})
				results[0] = types.BoxRef(addr)
				return 1, nil, err
			})
		fails := interp.NewHostFunction(&types.FunctionType{}, func(*interp.Interpreter, []types.Boxed, []types.Boxed) (int, *types.Tag, error) {
			return 0, nil, boom
		})

		_, _, err := work(t, context.Background(), 1, nil, root, child, closes, fails)

		require.ErrorIs(t, err, boom)
		require.ErrorIs(t, err, errClose)
	})

	t.Run("keeps what else went wrong beside a release failure", func(t *testing.T) {
		boom := errors.New("boom")
		t.Run("the end of the context a last Close cancels", func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			holding := make(chan struct{})
			closes := func(before func()) *interp.HostFunction {
				return interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeAny()}},
					func(i *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
						addr, err := i.Alloc(&closer{types.Null, before})
						results[0] = types.BoxRef(addr)
						return 1, nil, err
					})
			}
			host := func(do func(ctx context.Context)) *interp.HostFunction {
				return interp.NewHostFunction(&types.FunctionType{}, func(i *interp.Interpreter, _, _ []types.Boxed) (int, *types.Tag, error) {
					do(i.Context())
					return 0, nil, nil
				})
			}
			child := func(closes, then uint64) *types.Function {
				return fn(t, func(b *instr.Builder) {
					b.Emit(instr.CONST_GET, closes).Emit(instr.CALL).Emit(instr.GLOBAL_SET, 0).Emit(instr.CONST_GET, then).Emit(instr.CALL)
					b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
				})
			}
			root := fn(t, func(b *instr.Builder) {
				submit(b, cChild)
				b.Emit(instr.DROP)
				submit(b, cChild+1)
				b.Emit(instr.SUSPEND, tAwait).Emit(instr.RETURN)
			})

			_, _, err := work(t, ctx, 2, nil, root, child(cChild+2, cChild+3), child(cChild+4, cChild+5),
				closes(cancel), host(func(ctx context.Context) {
					close(holding)
					<-ctx.Done()
				}), closes(nil), host(func(context.Context) { <-holding }))

			require.EqualError(t, err, "context canceled\nclose of *task_test.closer: close\nclose of *task_test.closer: close")
		})

		t.Run("the error of a scope the Run ended", func(t *testing.T) {
			holding := make(chan struct{})
			host := func(do func(ctx context.Context) error) *interp.HostFunction {
				return interp.NewHostFunction(&types.FunctionType{}, func(i *interp.Interpreter, _, _ []types.Boxed) (int, *types.Tag, error) {
					return 0, nil, do(i.Context())
				})
			}
			root := fn(t, func(b *instr.Builder) {
				submit(b, cChild)
				b.Emit(instr.DROP)
				submit(b, cChild+1)
				b.Emit(instr.SUSPEND, tAwait).Emit(instr.RETURN)
			})
			// fails has a scope whose first error cancels its root, which then
			// runs on until the other worker has ended the Run.
			fails := fn(t, func(b *instr.Builder) {
				b.Emit(instr.CONST_GET, cChild+2).Emit(instr.CALL).Emit(instr.GLOBAL_SET, 0)
				spawn(b, cChild+3)
				b.Emit(instr.DROP)
				catchCode(b, func() { sleep(b, hour) })
				b.Emit(instr.CONST_GET, cChild+4).Emit(instr.CALL).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
			})
			ends := fn(t, func(b *instr.Builder) {
				b.Emit(instr.CONST_GET, cChild+2).Emit(instr.CALL).Emit(instr.GLOBAL_SET, 0).Emit(instr.CONST_GET, cChild+6).Emit(instr.CALL)
				b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
			})
			raises := fn(t, func(b *instr.Builder) {
				b.Emit(instr.CONST_GET, cChild+5).Emit(instr.CALL).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
			})

			_, _, err := work(t, context.Background(), 2, nil, root, fails, ends, closing, raises,
				host(func(ctx context.Context) error {
					close(holding)
					<-ctx.Done()
					return nil
				}),
				host(func(context.Context) error { return boom }),
				host(func(context.Context) error {
					<-holding
					return nil
				}))

			require.ErrorIs(t, err, boom)
			require.NotErrorIs(t, err, context.Canceled)
			var failure *interp.ReleaseError
			require.ErrorAs(t, err, &failure)
		})

		t.Run("the end of the context the release of the last task cancels", func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			root := fn(t, func(b *instr.Builder) {
				spawn(b, cChild)
				b.Emit(instr.DROP).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
			})
			returns := fn(t, func(b *instr.Builder) {
				b.Emit(instr.CONST_GET, cChild+1).Emit(instr.CALL).Emit(instr.RETURN)
			})
			closes := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeAny()}},
				func(i *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
					addr, err := i.Alloc(&closer{types.Null, cancel})
					results[0] = types.BoxRef(addr)
					return 1, nil, err
				})

			_, _, err := play(t, ctx, nil, root, returns, closes)

			require.EqualError(t, err, "context canceled\nclose of *task_test.closer: close")
		})

		t.Run("the whole error of a host function", func(t *testing.T) {
			failed := fmt.Errorf("host: %w", errors.Join(boom, errors.New("bang")))
			cancelled := fmt.Errorf("host: %w", errors.Join(types.WrapError(task.Cancelled, errors.New("stop")), boom))
			for _, tt := range []struct {
				err   error
				whole bool
			}{{failed, true}, {cancelled, false}} {
				root := fn(t, func(b *instr.Builder) {
					b.Emit(instr.CONST_GET, cChild).Emit(instr.CALL).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
				})
				fails := interp.NewHostFunction(&types.FunctionType{}, func(i *interp.Interpreter, _, _ []types.Boxed) (int, *types.Tag, error) {
					addr, err := i.Alloc(&closer{Value: types.Null})
					require.NoError(t, err)
					i.Heap().Release(types.BoxRef(addr))
					return 0, nil, tt.err
				})

				_, _, err := play(t, context.Background(), nil, root, fails)

				require.ErrorIs(t, err, errClose)
				require.ErrorIs(t, err, boom)
				require.Equal(t, tt.whole, errors.Is(err, tt.err))
			}
		})

		t.Run("the first error of the scope", func(t *testing.T) {
			child := fn(t, func(b *instr.Builder) {
				b.Emit(instr.CONST_GET, cChild+1).Emit(instr.CALL).Emit(instr.LOCAL_SET, 0)
				sleep(b, hour)
				b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
			}, types.TypeAny())
			root := fn(t, func(b *instr.Builder) {
				spawn(b, cChild)
				b.Emit(instr.DROP)
				sleep(b, 0)
				b.Emit(instr.CONST_GET, cChild+2).Emit(instr.CALL).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
			})
			fails := interp.NewHostFunction(&types.FunctionType{}, func(*interp.Interpreter, []types.Boxed, []types.Boxed) (int, *types.Tag, error) {
				return 0, nil, boom
			})

			_, _, err := play(t, context.Background(), nil, root, child, closing, fails)

			require.ErrorIs(t, err, boom)
			require.ErrorIs(t, err, errClose)
		})
	})

	t.Run("ends the Run with a release between two steps of its tasks", func(t *testing.T) {
		submits := fn(t, func(b *instr.Builder) {
			submit(b, cChild)
			b.Emit(instr.SUSPEND, tAwait).Emit(instr.RETURN)
		})
		// drops lets go of the future of a task that returns a closer, and parks.
		drops := fn(t, func(b *instr.Builder) {
			spawn(b, cChild+1)
			b.Emit(instr.DROP)
			sleep(b, hour)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		returns := fn(t, func(b *instr.Builder) {
			b.Emit(instr.CONST_GET, cChild+2).Emit(instr.CALL).Emit(instr.RETURN)
		})
		for _, root := range []*types.Function{drops, submits} {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()

			_, _, err := work(t, ctx, 1, nil, root, drops, returns, closing)

			require.EqualError(t, err, "close of *task_test.closer: close")
		}
	})

	t.Run("returns the error of the context itself when a host function returned it", func(t *testing.T) {
		awaits := fn(t, func(b *instr.Builder) {
			submit(b, cChild)
			b.Emit(instr.SUSPEND, tAwait).Emit(instr.RETURN)
		})
		child := fn(t, func(b *instr.Builder) {
			b.Emit(instr.CONST_GET, cChild+1).Emit(instr.CALL).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		for _, root := range []*types.Function{awaits, child} {
			ctx, cancel := context.WithCancel(context.Background())
			waits := interp.NewHostFunction(&types.FunctionType{}, func(i *interp.Interpreter, _, _ []types.Boxed) (int, *types.Tag, error) {
				cancel()
				<-i.Context().Done()
				return 0, nil, i.Context().Err()
			})

			_, _, err := work(t, ctx, 1, nil, root, child, waits)

			require.Equal(t, context.Canceled, err)
		}
	})

	t.Run("refuses a channel or future in a capture or a result", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			b.Emit(instr.I32_CONST, 0).Emit(instr.CONST_GET, cChannel).Emit(instr.CALL)
			catchCode(b, func() { submit(b, cChild); b.Emit(instr.DROP) })
			submit(b, cChild+1)
			b.Emit(instr.GLOBAL_SET, 0)
			catchCode(b, func() { b.Emit(instr.GLOBAL_GET, 0).Emit(instr.SUSPEND, tAwait).Emit(instr.DROP) })
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		holder := capturing(t, []types.Type{types.TypeAny()}, func(b *instr.Builder) { b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN) })
		maker := fn(t, func(b *instr.Builder) {
			b.Emit(instr.I32_CONST, 0).Emit(instr.CONST_GET, cChannel).Emit(instr.CALL).Emit(instr.RETURN)
		})

		_, marks, err := work(t, context.Background(), 1, nil, root, holder, maker)
		require.Equal(t, code(interp.ErrTypeMismatch), code(err))
		require.Equal(t, []int32{code(interp.ErrTypeMismatch), int32(task.Cancelled)}, marks, "the failed task cancelled its scope, awaiter included")
	})

	t.Run("runs spawn, await, sleep, and a blocking function in a worker, but not a submit", func(t *testing.T) {
		var called atomic.Bool
		hang, err := task.Blocking(&types.FunctionType{}, func(context.Context, []types.Value) ([]types.Value, error) {
			called.Store(true)
			return nil, nil
		})
		require.NoError(t, err)
		root := fn(t, func(b *instr.Builder) {
			submit(b, cChild)
			b.Emit(instr.SUSPEND, tAwait).Emit(instr.RETURN)
		})
		inner := capturing(t, nil, func(b *instr.Builder) {
			spawn(b, cChild+1)
			b.Emit(instr.SUSPEND, tAwait).Emit(instr.DROP)
			sleep(b, 0)
			mark(b, 2)
			call(b, cChild+2)
			catchCode(b, func() { submit(b, cChild+1); b.Emit(instr.DROP) })
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		_, marks, err := work(t, context.Background(), 1, nil, root, inner, marker(t, 1), hang)
		require.NoError(t, err)
		require.Equal(t, []int32{1, 2, code(interp.ErrUnhandledTag)}, marks)
		require.True(t, called.Load())
	})

	t.Run("raises a tag the worker does not serve as unhandled, however many params it carries", func(t *testing.T) {
		wide := &types.Tag{Name: "wide", Type: &types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeI32(), types.TypeI32()}}}
		root := fn(t, func(b *instr.Builder) {
			submit(b, cChild)
			b.Emit(instr.SUSPEND, tAwait).Emit(instr.RETURN)
		})
		child := capturing(t, nil, func(b *instr.Builder) {
			b.Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 2).Emit(instr.I32_CONST, 3).Emit(instr.SUSPEND, tRecv+1)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		prog := program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, cRoot), instr.MustNew(instr.CALL)},
			program.WithTags(task.Await, task.Sleep, task.Scope, task.Send, task.Recv, wide),
			program.WithConstants(root, marker(t, 0), task.Spawn, task.Cancel, task.Channel, task.Close, task.Submit, child))
		pool, err := interp.NewPool(prog, 2, interp.WithScheduler(task.New(task.WithWorkers(1))))
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, pool.Close()) })
		vm, err := pool.Get(context.Background())
		require.NoError(t, err)
		defer pool.Put(vm)

		require.Equal(t, code(interp.ErrUnhandledTag), code(vm.Run(context.Background())))
	})

	t.Run("runs a returning blocking function in a worker of a program whose tags carry no param", func(t *testing.T) {
		var called atomic.Bool
		blocking, err := task.Blocking(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}, func(context.Context, []types.Value) ([]types.Value, error) {
			called.Store(true)
			return []types.Value{types.I32(1)}, nil
		})
		require.NoError(t, err)
		root := fn(t, func(b *instr.Builder) {
			submit(b, cChild)
			b.Emit(instr.RETURN)
		})
		child := capturing(t, nil, func(b *instr.Builder) {
			call(b, cChild+1)
			b.Emit(instr.RETURN)
		})
		prog := program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, cRoot), instr.MustNew(instr.CALL)},
			program.WithConstants(root, marker(t, 0), task.Spawn, task.Cancel, task.Channel, task.Close, task.Submit, child, blocking))
		pool, err := interp.NewPool(prog, 2, interp.WithScheduler(task.New(task.WithWorkers(1))))
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, pool.Close()) })
		vm, err := pool.Get(context.Background())
		require.NoError(t, err)
		defer pool.Put(vm)

		require.NoError(t, vm.Run(context.Background()))
		require.True(t, called.Load())
	})

	t.Run("refuses a continuation that does not return one value", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			// The continuation passes through an any global, so Submit's guard
			// refuses it, not Verify.
			catchCode(b, func() {
				b.Emit(instr.CONST_GET, cChild).Emit(instr.CLOSURE_NEW).Emit(instr.CONT_NEW).Emit(instr.GLOBAL_SET, 3).Emit(instr.GLOBAL_GET, 3)
				b.Emit(instr.CONST_GET, cSubmit).Emit(instr.CALL).Emit(instr.DROP)
			})
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		none := bare(t, func(b *instr.Builder) { b.Emit(instr.RETURN) })

		_, marks, err := work(t, context.Background(), 1, nil, root, none)
		require.NoError(t, err)
		require.Equal(t, []int32{code(interp.ErrTypeMismatch)}, marks)
	})

	t.Run("needs workers", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			catchCode(b, func() { submit(b, cChild); b.Emit(instr.DROP) })
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		_, marks, err := play(t, context.Background(), nil, root, marker(t, 9))
		require.NoError(t, err)
		require.Equal(t, []int32{code(interp.ErrUnhandledTag)}, marks)
	})

	t.Run("treats a negative worker count as none", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			catchCode(b, func() { submit(b, cChild); b.Emit(instr.DROP) })
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		t.Cleanup(cancel)

		_, marks, err := work(t, ctx, -1, nil, root, marker(t, 9))
		require.NoError(t, err)
		require.Equal(t, []int32{code(interp.ErrUnhandledTag)}, marks)
	})

	t.Run("fails a submit into a cancelled scope without running it", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			spawn(b, cChild)
			b.Emit(instr.DROP)
			sleep(b, 0)
			submit(b, cChild+1)
			b.Emit(instr.GLOBAL_SET, 0)
			catchCode(b, func() { b.Emit(instr.GLOBAL_GET, 0).Emit(instr.SUSPEND, tAwait).Emit(instr.DROP) })
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		_, marks, err := work(t, context.Background(), 1, nil, root, thrower(t), marker(t, 9))
		require.Equal(t, types.ErrorCode(7), interp.ErrorCode(err))
		require.Equal(t, []int32{int32(task.Cancelled)}, marks)
	})

	t.Run("starts queued tasks in submit order", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			for id := range 3 {
				submit(b, cChild+id)
				b.Emit(instr.DROP)
			}
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		_, marks, err := work(t, context.Background(), 1, nil, root, marker(t, 1), marker(t, 2), marker(t, 3))
		require.NoError(t, err)
		require.Equal(t, []int32{1, 2, 3}, marks)
	})

	t.Run("ends the run when the last task finishes in its worker while the root still runs", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			// settle returns once the worker has finished and waits to report it.
			settle := interp.NewHostFunction(&types.FunctionType{}, func(*interp.Interpreter, []types.Boxed, []types.Boxed) (int, *types.Tag, error) {
				synctest.Wait()
				return 0, nil, nil
			})
			root := fn(t, func(b *instr.Builder) {
				submit(b, cChild)
				b.Emit(instr.DROP).Emit(instr.CONST_GET, cChild+1).Emit(instr.CALL)
				b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
			})

			_, marks, err := work(t, context.Background(), 1, nil, root, marker(t, 1), settle)
			require.NoError(t, err)
			require.Equal(t, []int32{1}, marks)
		})
	})

	t.Run("gives one worker and four workers the same result", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			for k := range 3 {
				b.Emit(instr.I32_CONST, uint64(k+1))
				submit(b, cChild)
				b.Emit(instr.GLOBAL_SET, uint64(k))
			}
			for k := range 3 {
				b.Emit(instr.GLOBAL_GET, uint64(k)).Emit(instr.SUSPEND, tAwait).Emit(instr.DROP)
			}
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		square := capturing(t, []types.Type{types.TypeI32()}, func(b *instr.Builder) {
			b.Emit(instr.UPVAL_GET, 0).Emit(instr.UPVAL_GET, 0).Emit(instr.I32_MUL).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD)
			b.Emit(instr.GLOBAL_SET, 3).Emit(instr.GLOBAL_GET, 3).Emit(instr.CONST_GET, cMark).Emit(instr.CALL)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		var one []int32
		for _, n := range []int{1, 4} {
			_, marks, err := work(t, context.Background(), n, nil, root, square)
			require.NoError(t, err)
			require.ElementsMatch(t, []int32{2, 5, 10}, marks)
			if n == 1 {
				one = marks
			} else {
				require.ElementsMatch(t, one, marks)
			}
		}
	})

	t.Run("stops and joins a worker's blocking function when the run's context ends", func(t *testing.T) {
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
			submit(b, cChild)
			b.Emit(instr.SUSPEND, tAwait).Emit(instr.RETURN)
		})
		inner := fn(t, func(b *instr.Builder) {
			call(b, cChild+1)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		_, _, err = work(t, ctx, 1, nil, root, inner, hang)
		require.ErrorIs(t, err, context.Canceled)
		select {
		case <-stopped:
		default:
			require.Fail(t, "the function was not joined")
		}
	})

	t.Run("releases what a submit holds in the owner and the worker", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			loop, done := b.Label(), b.Label()
			b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1000).Emit(instr.I32_GE_S).BrIf(done)
			b.Emit(instr.CONST_GET, cChild+1).Emit(instr.CALL)
			submit(b, cChild)
			b.Emit(instr.SUSPEND, tAwait).Emit(instr.DROP)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
			b.Bind(done).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		}, types.TypeI32())
		echo := capturing(t, []types.Type{i32Array}, func(b *instr.Builder) {
			b.Emit(instr.UPVAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_GET).Emit(instr.RETURN)
		})

		_, _, err := work(t, context.Background(), 1, []interp.Option{interp.WithHeapLimit(256)}, root, echo, numbers)
		require.NoError(t, err)
	})
}

// capturing returns the function fn builds, closed over captures.
func capturing(t *testing.T, captures []types.Type, emit func(b *instr.Builder), locals ...types.Type) *types.Function {
	t.Helper()
	f := fn(t, emit, locals...)
	f.Captures = captures
	return f
}
