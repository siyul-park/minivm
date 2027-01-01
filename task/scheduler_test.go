package task_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/task"
	"github.com/siyul-park/minivm/types"
)

// closer is a host value whose Close calls before, if set, and panics with
// errClose.
type closer struct {
	types.Value
	before func()
}

// Constant and tag slots of the programs play builds.
const (
	cRoot = iota
	cMark
	cSpawn
	cCancel
	cChannel
	cClose
	cSubmit
	cChild // the first function after the root
)

const (
	tAwait = iota
	tSleep
	tScope
	tSend
	tRecv
)

var errClose = errors.New("close")

// closing makes a closer.
var closing = interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeAny()}},
	func(i *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
		addr, err := i.Alloc(&closer{Value: types.Null})
		results[0] = types.BoxRef(addr)
		return 1, nil, err
	})

func (c *closer) Close() error {
	if c.before != nil {
		c.before()
	}
	panic(errClose)
}

// mark emits a call that records id.
func mark(b *instr.Builder, id int32) {
	b.Emit(instr.I32_CONST, uint64(id)).Emit(instr.CONST_GET, cMark).Emit(instr.CALL)
}

// spawn emits a spawn of constant child, leaving its future.
func spawn(b *instr.Builder, child int) {
	b.Emit(instr.CONST_GET, uint64(child)).Emit(instr.CONT_NEW).Emit(instr.CONST_GET, cSpawn).Emit(instr.CALL)
}

// scoped emits a scope over constant child with a deadline of ns, leaving its result.
func scoped(b *instr.Builder, child int, ns int64) {
	b.Emit(instr.CONST_GET, uint64(child)).Emit(instr.CONT_NEW).Emit(instr.I64_CONST, uint64(ns)).Emit(instr.SUSPEND, tScope)
}

// boxed emits the i32 v as an any.
func boxed(b *instr.Builder, v int32) {
	b.Emit(instr.I32_CONST, uint64(uint32(v))).Emit(instr.GLOBAL_SET, 3).Emit(instr.GLOBAL_GET, 3)
}

// recvMark emits a receive from the channel in global g that records the value
// it gets, or -1 when the channel is closed and empty.
func recvMark(b *instr.Builder, g uint64) {
	got, end := b.Label(), b.Label()
	b.Emit(instr.GLOBAL_GET, g).Emit(instr.SUSPEND, tRecv).BrIf(got)
	b.Emit(instr.DROP)
	mark(b, -1)
	b.Br(end)
	b.Bind(got).Emit(instr.CONST_GET, cMark).Emit(instr.CALL)
	b.Bind(end)
}

// sleep emits a sleep of ns.
func sleep(b *instr.Builder, ns int64) {
	b.Emit(instr.I64_CONST, uint64(ns)).Emit(instr.SUSPEND, tSleep)
}

// guard emits body under a handler that records id and rethrows; body leaves
// the stack as it found it, empty.
func guard(b *instr.Builder, id int32, body func()) {
	from, to, catch, end := b.Label(), b.Label(), b.Label(), b.Label()
	b.Bind(from)
	body()
	b.Bind(to).Br(end)
	b.Bind(catch)
	mark(b, id)
	b.Emit(instr.THROW)
	b.Bind(end)
	b.Try(from, to, catch, 0)
}

// swallow emits body under a handler that records id and continues.
func swallow(b *instr.Builder, id int32, body func()) {
	from, to, catch, end := b.Label(), b.Label(), b.Label(), b.Label()
	b.Bind(from)
	body()
	b.Bind(to).Br(end)
	b.Bind(catch).Emit(instr.DROP)
	mark(b, id)
	b.Bind(end)
	b.Try(from, to, catch, 0)
}

// catchCode emits body under a handler that records the code of the exception
// and continues.
func catchCode(b *instr.Builder, body func()) {
	from, to, catch, end := b.Label(), b.Label(), b.Label(), b.Label()
	b.Bind(from)
	body()
	b.Bind(to).Br(end)
	b.Bind(catch).Emit(instr.ERROR_CODE).Emit(instr.CONST_GET, cMark).Emit(instr.CALL)
	b.Bind(end)
	b.Try(from, to, catch, 0)
}

func TestNew(t *testing.T) {
	any := types.TypeAny()
	root := &types.FunctionType{Returns: []types.Type{any}}
	// scheduled is an interpreter of a program with the given top level and
	// constants that runs it under the task scheduler.
	scheduled := func(t *testing.T, code []instr.Instruction, opts ...func(*program.Program)) *interp.Interpreter {
		t.Helper()
		vm := interp.MustNew(program.New(code, append([]func(*program.Program){program.WithTags(task.Await, task.Sleep, task.Scope, task.Send, task.Recv)}, opts...)...), interp.WithScheduler(task.New()))
		t.Cleanup(func() { require.NoError(t, vm.Close()) })
		return vm
	}
	call := []instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}

	t.Run("returns the scheduler that runs the top level", func(t *testing.T) {
		require.NotNil(t, task.New())
	})

	t.Run("leaves the value the root returns", func(t *testing.T) {
		fn := types.NewFunctionBuilder(root).Emit(instr.I32_CONST, 42).Emit(instr.RETURN).MustBuild()
		vm := scheduled(t, call, program.WithConstants(fn))

		require.NoError(t, vm.Run(context.Background()))
		got, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(42), got)
	})

	t.Run("leaves the values of the top level up to the room of a step", func(t *testing.T) {
		code := make([]instr.Instruction, 64)
		for idx := range code {
			code[idx] = instr.MustNew(instr.I32_CONST, uint64(idx))
		}
		vm := scheduled(t, code)
		require.NoError(t, vm.Run(context.Background()))
		require.Equal(t, 64, vm.Len())

		vm = scheduled(t, append(code, instr.MustNew(instr.I32_CONST, 64)))
		require.ErrorIs(t, vm.Run(context.Background()), interp.ErrStackOverflow)
	})

	t.Run("lets the top level spawn and await a task", func(t *testing.T) {
		child := types.NewFunctionBuilder(root).Emit(instr.I32_CONST, 7).Emit(instr.RETURN).MustBuild()
		vm := scheduled(t, []instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
			instr.MustNew(instr.SUSPEND, 0),
		}, program.WithConstants(child, task.Spawn))

		require.NoError(t, vm.Run(context.Background()))
		got, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(7), got)
	})

	t.Run("ends with the panic of a Close in a task, whatever awaits it", func(t *testing.T) {
		root := fn(t, func(b *instr.Builder) {
			swallow(b, 1, func() {
				spawn(b, cChild)
				b.Emit(instr.SUSPEND, tAwait).Emit(instr.DROP)
			})
			mark(b, 2)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		child := fn(t, func(b *instr.Builder) {
			b.Emit(instr.CONST_GET, cChild+1).Emit(instr.CALL).Emit(instr.DROP)
			mark(b, 3)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		_, marks, err := play(t, context.Background(), nil, root, child, closing)
		require.ErrorIs(t, err, errClose)
		require.Empty(t, marks)
	})

	t.Run("leaves as many values as the top level does, in order", func(t *testing.T) {
		for _, code := range [][]instr.Instruction{
			nil,
			{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2)},
		} {
			plain := interp.MustNew(program.New(code))
			t.Cleanup(func() { require.NoError(t, plain.Close()) })
			require.NoError(t, plain.Run(context.Background()))
			vm := scheduled(t, code)
			require.NoError(t, vm.Run(context.Background()))

			require.Equal(t, plain.Len(), vm.Len())
			for range plain.Len() {
				want, err := plain.Pop()
				require.NoError(t, err)
				got, err := vm.Pop()
				require.NoError(t, err)
				require.Equal(t, want, got)
			}
		}
	})

	t.Run("returns the exception the root throws", func(t *testing.T) {
		const code = types.ErrorCode(7)
		fn := types.NewFunctionBuilder(root).
			Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, uint64(code)).Emit(instr.ERROR_NEW).Emit(instr.THROW).MustBuild()
		vm := scheduled(t, call, program.WithConstants(fn))

		require.Equal(t, code, interp.ErrorCode(vm.Run(context.Background())))
	})

	t.Run("throws a tag no task owns at the root and runs its finally", func(t *testing.T) {
		var marks []int32
		mark := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeI32()}},
			func(_ *interp.Interpreter, params, _ []types.Boxed) (int, *types.Tag, error) {
				marks = append(marks, params[0].I32())
				return 0, nil, nil
			})
		tag := &types.Tag{Name: "own", Type: &types.FunctionType{}}
		b := instr.NewBuilder()
		from, to, catch := b.Label(), b.Label(), b.Label()
		b.Bind(from).Emit(instr.SUSPEND, 5).Bind(to).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		b.Bind(catch).Emit(instr.I32_CONST, 1).Emit(instr.CONST_GET, 1).Emit(instr.CALL).Emit(instr.THROW)
		b.Try(from, to, catch, 0)
		code, err := b.Assemble()
		require.NoError(t, err)
		fn := &types.Function{Typ: root, Code: instr.Marshal(code), Handlers: b.Handlers()}
		vm := scheduled(t, call, program.WithTags(task.Await, task.Sleep, task.Scope, task.Send, task.Recv, tag), program.WithConstants(fn, mark))

		require.ErrorIs(t, vm.Run(context.Background()), interp.ErrUnhandledTag)
		require.Equal(t, []int32{1}, marks)
	})

	t.Run("aborts a running root when the context ends", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		stop := interp.NewHostFunction(&types.FunctionType{}, func(*interp.Interpreter, []types.Boxed, []types.Boxed) (int, *types.Tag, error) {
			cancel()
			return 0, nil, nil
		})
		b := instr.NewBuilder()
		loop := b.Label()
		b.Bind(loop).Emit(instr.CONST_GET, 1).Emit(instr.CALL).Br(loop)
		code, err := b.Assemble()
		require.NoError(t, err)
		fn := &types.Function{Typ: root, Code: instr.Marshal(code)}
		vm := scheduled(t, call, program.WithConstants(fn, stop))

		require.ErrorIs(t, vm.Run(ctx), context.Canceled)
	})

	t.Run("stops tasks that keep yielding when the context ends", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		t.Cleanup(cancel)
		spin := fn(t, func(b *instr.Builder) {
			loop := b.Label()
			b.Bind(loop)
			sleep(b, 0)
			b.Br(loop)
		})

		_, _, err := play(t, ctx, nil, spin)
		require.ErrorIs(t, err, context.DeadlineExceeded)
	})

	t.Run("leaves a struct that a later Run does not reuse", func(t *testing.T) {
		record := types.NewStructType(types.NewStructField(types.TypeI32()))
		count := int32(0)
		next := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			func(_ *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				count++
				results[0] = types.BoxI32(count)
				return 1, nil, nil
			})
		fn := types.NewFunctionBuilder(root).Append(
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL), instr.MustNew(instr.STRUCT_NEW, 0), instr.MustNew(instr.RETURN)).MustBuild()
		vm := scheduled(t, call, program.WithTypes(record), program.WithConstants(fn, next))

		require.NoError(t, vm.Run(context.Background()))
		first, err := vm.Pop()
		require.NoError(t, err)
		vm.Reset()
		require.NoError(t, vm.Run(context.Background()))
		require.Equal(t, types.BoxI32(1), first.(*types.Struct).Field(0))
	})

	t.Run("gives the top level a scheduler for spawn and a blocking function", func(t *testing.T) {
		child := types.NewFunctionBuilder(root).Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.RETURN)).MustBuild()
		called := false
		blocked, err := task.Blocking(&types.FunctionType{}, func(context.Context, []types.Value) ([]types.Value, error) {
			called = true
			return nil, nil
		})
		require.NoError(t, err)
		b := instr.NewBuilder()
		b.Emit(instr.CONST_GET, 2).Emit(instr.CALL).Resume(nil)
		code, err := b.Assemble()
		require.NoError(t, err)
		vm := scheduled(t, code, program.WithConstants(child, task.Spawn, blocked))

		require.NoError(t, vm.Run(context.Background()))
		require.True(t, called)
	})

	t.Run("refuses a task call outside a scheduler", func(t *testing.T) {
		child := types.NewFunctionBuilder(root).Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.RETURN)).MustBuild()
		vm := interp.MustNew(program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
		}, program.WithConstants(child, task.Spawn)))
		t.Cleanup(func() { require.NoError(t, vm.Close()) })

		require.ErrorIs(t, vm.Run(context.Background()), interp.ErrUnhandledTag)
	})
}

func TestWithWorkers(t *testing.T) {
	root := &types.FunctionType{Returns: []types.Type{types.TypeAny()}}
	// program records a call before it runs the root, which returns 1.
	prog := func(calls *int) *program.Program {
		record := interp.NewHostFunction(&types.FunctionType{}, func(*interp.Interpreter, []types.Boxed, []types.Boxed) (int, *types.Tag, error) {
			*calls++
			return 0, nil, nil
		})
		fn := types.NewFunctionBuilder(root).Emit(instr.I32_CONST, 1).Emit(instr.RETURN).MustBuild()
		return program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
		}, program.WithConstants(fn, record))
	}
	// run runs the program on an interpreter of a pool of the given size.
	run := func(t *testing.T, size int, opts ...task.Option) (int, error) {
		t.Helper()
		calls := 0
		pool, err := interp.NewPool(prog(&calls), size, interp.WithScheduler(task.New(opts...)))
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, pool.Close()) })
		vm, err := pool.Get(context.Background())
		require.NoError(t, err)
		defer pool.Put(vm)
		return calls, vm.Run(context.Background())
	}

	t.Run("rejects workers the pool cannot lend before the top level runs", func(t *testing.T) {
		for _, size := range []int{1, 2} {
			calls, err := run(t, size, task.WithWorkers(2))
			require.ErrorIs(t, err, task.ErrWorkers)
			require.Zero(t, calls)
		}
	})

	t.Run("rejects workers for an interpreter no pool lent", func(t *testing.T) {
		calls := 0
		vm := interp.MustNew(prog(&calls), interp.WithScheduler(task.New(task.WithWorkers(1))))
		t.Cleanup(func() { require.NoError(t, vm.Close()) })

		require.ErrorIs(t, vm.Run(context.Background()), task.ErrWorkers)
		require.Zero(t, calls)
	})

	t.Run("accepts workers and a root that fit the pool", func(t *testing.T) {
		calls, err := run(t, 3, task.WithWorkers(2))
		require.NoError(t, err)
		require.Equal(t, 1, calls)
	})

	t.Run("ignores a count that is not positive", func(t *testing.T) {
		for _, n := range []int{0, -1} {
			_, err := run(t, 1, task.WithWorkers(n))
			require.NoError(t, err)
		}
	})
}

// bare assembles a func() with no result from emit.
func bare(t *testing.T, emit func(b *instr.Builder)) *types.Function {
	t.Helper()
	f := fn(t, emit)
	f.Typ = &types.FunctionType{}
	return f
}

// fn assembles a func() -> any from emit; locals are its local slots.
func fn(t *testing.T, emit func(b *instr.Builder), locals ...types.Type) *types.Function {
	t.Helper()
	b := instr.NewBuilder()
	emit(b)
	code, err := b.Assemble()
	require.NoError(t, err)
	return &types.Function{Typ: &types.FunctionType{Returns: []types.Type{types.TypeAny()}}, Locals: locals, Code: instr.Marshal(code), Handlers: b.Handlers()}
}

// play runs fns[0] as the root task of a program whose constants are the root,
// a host function recording its i32 argument, task.Spawn, task.Cancel,
// task.Channel, task.Close, task.Submit, and the rest of fns, which may be host
// functions; whose tags are task.Await, task.Sleep, task.Scope, task.Send, and
// task.Recv; and whose globals are four any slots, the last a scratch slot for
// boxed. It returns the root's result and the recorded values.
func play(t *testing.T, ctx context.Context, opts []interp.Option, fns ...types.Value) (types.Value, []int32, error) {
	t.Helper()
	return work(t, ctx, 0, opts, fns...)
}

// work is play on a pool that lends the root and the given number of workers,
// which a scheduler of that many may run at once. The recorder is safe for the
// workers' goroutines.
func work(t *testing.T, ctx context.Context, workers int, opts []interp.Option, fns ...types.Value) (types.Value, []int32, error) {
	t.Helper()
	var mu sync.Mutex
	var marks []int32
	record := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeI32()}},
		func(_ *interp.Interpreter, params, _ []types.Boxed) (int, *types.Tag, error) {
			mu.Lock()
			defer mu.Unlock()
			marks = append(marks, params[0].I32())
			return 0, nil, nil
		})
	consts := []types.Value{fns[0], record, task.Spawn, task.Cancel, task.Channel, task.Close, task.Submit}
	for _, f := range fns[1:] {
		consts = append(consts, f)
	}
	prog := program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, cRoot), instr.MustNew(instr.CALL)},
		program.WithTags(task.Await, task.Sleep, task.Scope, task.Send, task.Recv), program.WithConstants(consts...), program.WithGlobals(types.TypeAny(), types.TypeAny(), types.TypeAny(), types.TypeAny()))
	pool, err := interp.NewPool(prog, workers+1, append(opts, interp.WithScheduler(task.New(task.WithWorkers(workers))))...)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, pool.Close()) })
	vm, err := pool.Get(ctx)
	require.NoError(t, err)
	defer pool.Put(vm)
	var value types.Value
	if err = vm.Run(ctx); err == nil {
		value, err = vm.Pop()
	}
	mu.Lock()
	defer mu.Unlock()
	return value, marks, err
}
