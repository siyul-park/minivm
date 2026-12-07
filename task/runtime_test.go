package task_test

import (
	"context"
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

func TestWithWorkers(t *testing.T) {
	root := &types.FunctionType{Returns: []types.Type{types.TypeAny()}}
	// run runs a program whose top level records a call before it leaves the
	// root, on a pool of the given size, and returns the calls and the error.
	run := func(t *testing.T, size int, opts ...task.Option) (int, error) {
		t.Helper()
		calls := 0
		record := interp.NewHostFunction(&types.FunctionType{}, func(*interp.Interpreter, []types.Boxed, []types.Boxed) error {
			calls++
			return nil
		})
		fn := types.NewFunctionBuilder(root).Emit(instr.I32_CONST, 1).Emit(instr.RETURN).MustBuild()
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW),
		}, program.WithConstants(fn, record))
		pool, err := interp.NewPool(prog, size)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, pool.Close()) })
		_, err = task.New(pool, opts...).Run(context.Background())
		return calls, err
	}

	t.Run("rejects workers the pool cannot lend before the top level runs", func(t *testing.T) {
		for _, size := range []int{1, 2} {
			calls, err := run(t, size, task.WithWorkers(2))
			require.ErrorIs(t, err, task.ErrWorkers)
			require.Zero(t, calls)
		}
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

func TestNew(t *testing.T) {
	pool, err := interp.NewPool(program.New(nil), 1)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, pool.Close()) })

	require.NotNil(t, task.New(pool))
}

func TestRuntime_Run(t *testing.T) {
	any := types.TypeAny()
	root := &types.FunctionType{Returns: []types.Type{any}}
	// runtime is a runtime over a program whose top level leaves the cont of constant 0.
	runtime := func(t *testing.T, opts ...func(*program.Program)) *task.Runtime {
		t.Helper()
		prog := program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW)}, opts...)
		pool, err := interp.NewPool(prog, 1)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, pool.Close()) })
		return task.New(pool)
	}

	t.Run("returns the result of the root continuation", func(t *testing.T) {
		fn := types.NewFunctionBuilder(root).Emit(instr.I32_CONST, 42).Emit(instr.RETURN).MustBuild()

		got, err := runtime(t, program.WithConstants(fn)).Run(context.Background())
		require.NoError(t, err)
		require.Equal(t, types.I32(42), got)
	})

	t.Run("rejects a top level that leaves no continuation", func(t *testing.T) {
		for name, prog := range map[string]*program.Program{
			"nothing": program.New(nil),
			"a value": program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1)}),
		} {
			pool, err := interp.NewPool(prog, 1)
			require.NoError(t, err, name)
			t.Cleanup(func() { require.NoError(t, pool.Close()) })

			_, err = task.New(pool).Run(context.Background())
			require.ErrorIs(t, err, interp.ErrTypeMismatch, name)
		}
	})

	t.Run("returns the exception the root throws", func(t *testing.T) {
		const code = types.ErrorCode(7)
		fn := types.NewFunctionBuilder(root).
			Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, uint64(code)).Emit(instr.ERROR_NEW).Emit(instr.THROW).MustBuild()

		_, err := runtime(t, program.WithConstants(fn)).Run(context.Background())
		require.Equal(t, code, interp.ErrorCode(err))
	})

	t.Run("throws a tag no task owns at the root and runs its finally", func(t *testing.T) {
		var marks []int32
		mark := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeI32()}},
			func(_ *interp.Interpreter, params, _ []types.Boxed) error {
				marks = append(marks, params[0].I32())
				return nil
			})
		tag := &types.Tag{Name: "own", Type: &types.FunctionType{}}
		b := instr.NewBuilder()
		from, to, catch := b.Label(), b.Label(), b.Label()
		b.Bind(from).Emit(instr.SUSPEND, 0).Bind(to).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		b.Bind(catch).Emit(instr.I32_CONST, 1).Emit(instr.CONST_GET, 1).Emit(instr.CALL).Emit(instr.THROW)
		b.Try(from, to, catch, 0)
		code, err := b.Assemble()
		require.NoError(t, err)
		fn := &types.Function{Typ: root, Code: instr.Marshal(code), Handlers: b.Handlers()}

		_, err = runtime(t, program.WithTags(tag), program.WithConstants(fn, mark)).Run(context.Background())
		require.ErrorIs(t, err, interp.ErrUnhandledTag)
		require.Equal(t, []int32{1}, marks)
	})

	t.Run("aborts a running root when the context ends", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		stop := interp.NewHostFunction(&types.FunctionType{}, func(*interp.Interpreter, []types.Boxed, []types.Boxed) error {
			cancel()
			return nil
		})
		b := instr.NewBuilder()
		loop := b.Label()
		b.Bind(loop).Emit(instr.CONST_GET, 1).Emit(instr.CALL).Br(loop)
		code, err := b.Assemble()
		require.NoError(t, err)
		fn := &types.Function{Typ: root, Code: instr.Marshal(code)}

		_, err = runtime(t, program.WithConstants(fn, stop)).Run(ctx)
		require.ErrorIs(t, err, context.Canceled)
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

	t.Run("returns a struct that a later Run does not reuse", func(t *testing.T) {
		record := types.NewStructType(types.NewStructField(types.TypeI32()))
		count := int32(0)
		next := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			func(_ *interp.Interpreter, _, results []types.Boxed) error {
				count++
				results[0] = types.BoxI32(count)
				return nil
			})
		fn := types.NewFunctionBuilder(root).Append(
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL), instr.MustNew(instr.STRUCT_NEW, 0), instr.MustNew(instr.RETURN)).MustBuild()
		rt := runtime(t, program.WithTypes(record), program.WithConstants(fn, next))

		first, err := rt.Run(context.Background())
		require.NoError(t, err)
		_, err = rt.Run(context.Background())
		require.NoError(t, err)
		require.Equal(t, types.BoxI32(1), first.(*types.Struct).Field(0))
	})

	t.Run("gives the top level no scheduler", func(t *testing.T) {
		child := types.NewFunctionBuilder(root).Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.RETURN)).MustBuild()
		called := false
		blocked, err := task.Blocking(&types.FunctionType{}, func(context.Context, []types.Value) ([]types.Value, error) {
			called = true
			return nil, nil
		})
		require.NoError(t, err)
		b := instr.NewBuilder()
		b.Emit(instr.CONST_GET, 2).Emit(instr.CALL).Resume(nil).Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW)
		code, err := b.Assemble()
		require.NoError(t, err)
		for name, prog := range map[string]*program.Program{
			"spawn": program.New([]instr.Instruction{
				instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
				instr.MustNew(instr.DROP), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW),
			}, program.WithConstants(child, task.Spawn, blocked)),
			"blocking": program.New(code, program.WithConstants(child, task.Spawn, blocked)),
		} {
			pool, err := interp.NewPool(prog, 1)
			require.NoError(t, err, name)
			t.Cleanup(func() { require.NoError(t, pool.Close()) })

			_, err = task.New(pool).Run(context.Background())
			require.ErrorIs(t, err, interp.ErrUnhandledTag, name)
			require.False(t, called, name)
		}
	})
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
// which a runtime of that many may run at once. The recorder is safe for the
// workers' goroutines.
func work(t *testing.T, ctx context.Context, workers int, opts []interp.Option, fns ...types.Value) (types.Value, []int32, error) {
	t.Helper()
	var mu sync.Mutex
	var marks []int32
	record := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeI32()}},
		func(_ *interp.Interpreter, params, _ []types.Boxed) error {
			mu.Lock()
			defer mu.Unlock()
			marks = append(marks, params[0].I32())
			return nil
		})
	consts := []types.Value{fns[0], record, task.Spawn, task.Cancel, task.Channel, task.Close, task.Submit}
	for _, f := range fns[1:] {
		consts = append(consts, f)
	}
	prog := program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, cRoot), instr.MustNew(instr.CONT_NEW)},
		program.WithTags(task.Await, task.Sleep, task.Scope, task.Send, task.Recv), program.WithConstants(consts...), program.WithGlobals(types.TypeAny(), types.TypeAny(), types.TypeAny(), types.TypeAny()))
	pool, err := interp.NewPool(prog, workers+1, opts...)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, pool.Close()) })
	value, err := task.New(pool, task.WithWorkers(workers)).Run(ctx)
	mu.Lock()
	defer mu.Unlock()
	return value, marks, err
}
