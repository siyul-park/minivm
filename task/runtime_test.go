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

			_, err = task.New(pool).Run(context.Background())
			require.ErrorIs(t, err, interp.ErrTypeMismatch, name)
			require.NoError(t, pool.Close())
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
}
