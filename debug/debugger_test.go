package debug_test

import (
	"context"
	"testing"

	debug "github.com/siyul-park/minivm/debug"
	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

func TestNew(t *testing.T) {
	require.NotNil(t, debug.New())
}

func TestDebugger_Hook(t *testing.T) {
	dbg := debug.New()
	id := dbg.Break(0, 0)
	vm := interp.MustNew(program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 7)}),
		interp.WithHook(dbg.Hook), interp.WithTick(1))
	defer vm.Close()

	require.ErrorIs(t, vm.Run(context.Background()), debug.ErrStopped)
	require.Equal(t, debug.Stop{Func: 0, IP: 0, Breakpoint: id}, dbg.Stop())
	require.Zero(t, vm.Len())
}

func TestDebugger_Stop(t *testing.T) {
	dbg := debug.New()
	require.Zero(t, dbg.Stop())
	id := dbg.Break(0, 0)
	vm := interp.MustNew(program.New([]instr.Instruction{instr.MustNew(instr.NOP)}),
		interp.WithHook(dbg.Hook), interp.WithTick(1))
	defer vm.Close()

	require.ErrorIs(t, vm.Run(context.Background()), debug.ErrStopped)
	require.Equal(t, debug.Stop{Func: 0, IP: 0, Breakpoint: id}, dbg.Stop())
}

func TestDebugger_Reset(t *testing.T) {
	dbg := debug.New()
	id := dbg.Break(0, 1)
	prog := program.New([]instr.Instruction{instr.MustNew(instr.NOP), instr.MustNew(instr.NOP)})
	vm := interp.MustNew(prog, interp.WithHook(dbg.Hook), interp.WithTick(1))
	defer vm.Close()

	dbg.Step()
	require.ErrorIs(t, vm.Run(context.Background()), debug.ErrStopped)
	dbg.Next()
	dbg.Reset()
	vm.Reset()
	dbg.Step()
	require.ErrorIs(t, vm.Run(context.Background()), debug.ErrStopped)
	require.Equal(t, debug.Stop{Func: 0, IP: 0}, dbg.Stop())
	dbg.Continue()
	require.ErrorIs(t, vm.Run(context.Background()), debug.ErrStopped)
	require.Equal(t, debug.Stop{Func: 0, IP: 1, Breakpoint: id}, dbg.Stop())

	dbg.Reset()
	require.Zero(t, dbg.Stop())
	require.Equal(t, []debug.Breakpoint{{ID: id, Func: 0, IP: 1, Enabled: true, Hits: 1}}, dbg.Breakpoints())
	require.True(t, dbg.Clear(id))
	require.NoError(t, vm.Run(context.Background()))
	require.Greater(t, dbg.Break(0, 0), id)
}

func TestDebugger_Continue(t *testing.T) {
	dbg := debug.New()
	dbg.Continue()
	dbg.Break(0, 0)
	vm := interp.MustNew(program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 7)}),
		interp.WithHook(dbg.Hook), interp.WithTick(1))
	defer vm.Close()

	require.ErrorIs(t, vm.Run(context.Background()), debug.ErrStopped)
	dbg.Continue()
	require.NoError(t, vm.Run(context.Background()))
	value, err := vm.Pop()
	require.NoError(t, err)
	require.Equal(t, types.I32(7), value)
}

func TestDebugger_Step(t *testing.T) {
	callee := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(
		instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN)).MustBuild()
	prog := program.New([]instr.Instruction{
		instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL), instr.MustNew(instr.DROP)}, program.WithConstants(callee))
	dbg := debug.New()
	dbg.Break(0, 3)
	vm := interp.MustNew(prog, interp.WithHook(dbg.Hook), interp.WithTick(1))
	defer vm.Close()

	require.ErrorIs(t, vm.Run(context.Background()), debug.ErrStopped)
	dbg.Step()
	require.ErrorIs(t, vm.Run(context.Background()), debug.ErrStopped)
	require.Equal(t, 1, vm.Func())
	require.Equal(t, 0, vm.IP())
	require.Equal(t, 2, vm.FP())
}

func TestDebugger_Next(t *testing.T) {
	debug.New().Next()
	callee := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(
		instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN)).MustBuild()
	prog := program.New([]instr.Instruction{
		instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL), instr.MustNew(instr.DROP)}, program.WithConstants(callee))
	dbg := debug.New()
	dbg.Break(0, 3)
	vm := interp.MustNew(prog, interp.WithHook(dbg.Hook), interp.WithTick(1))
	defer vm.Close()

	require.ErrorIs(t, vm.Run(context.Background()), debug.ErrStopped)
	dbg.Next()
	require.ErrorIs(t, vm.Run(context.Background()), debug.ErrStopped)
	require.Equal(t, 0, vm.Func())
	require.Equal(t, 4, vm.IP())
	require.Equal(t, 1, vm.FP())
	require.Equal(t, 1, vm.Len())
}

func TestDebugger_Finish(t *testing.T) {
	debug.New().Finish()
	callee := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(
		instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN)).MustBuild()
	prog := program.New([]instr.Instruction{
		instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL), instr.MustNew(instr.DROP)}, program.WithConstants(callee))
	dbg := debug.New()
	dbg.Break(0, 3)
	vm := interp.MustNew(prog, interp.WithHook(dbg.Hook), interp.WithTick(1))
	defer vm.Close()

	require.ErrorIs(t, vm.Run(context.Background()), debug.ErrStopped)
	dbg.Step()
	require.ErrorIs(t, vm.Run(context.Background()), debug.ErrStopped)
	dbg.Finish()
	require.ErrorIs(t, vm.Run(context.Background()), debug.ErrStopped)
	require.Equal(t, 0, vm.Func())
	require.Equal(t, 4, vm.IP())
	require.Equal(t, 1, vm.FP())
}

func TestDebugger_Break(t *testing.T) {
	dbg := debug.New()
	first := dbg.Break(0, 1)
	second := dbg.Break(2, 3)
	require.NotEqual(t, first, second)
	require.Equal(t, []debug.Breakpoint{
		{ID: first, Func: 0, IP: 1, Enabled: true},
		{ID: second, Func: 2, IP: 3, Enabled: true}}, dbg.Breakpoints())
}

func TestDebugger_BreakIf(t *testing.T) {
	t.Run("stops when condition matches", func(t *testing.T) {
		dbg := debug.New()
		id := dbg.BreakIf(0, 5, func(vm *interp.Interpreter) bool { return vm.Len() == 1 })
		vm := interp.MustNew(program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.DROP)}), interp.WithHook(dbg.Hook), interp.WithTick(1))
		defer vm.Close()

		require.ErrorIs(t, vm.Run(context.Background()), debug.ErrStopped)
		require.Equal(t, id, dbg.Stop().Breakpoint)
		require.Equal(t, 1, vm.Len())
	})

	t.Run("lets a condition clear its breakpoint", func(t *testing.T) {
		dbg := debug.New()
		first, second := 0, 0
		first = dbg.BreakIf(0, 0, func(*interp.Interpreter) bool { return !dbg.Clear(first) })
		second = dbg.Break(0, 0)
		vm := interp.MustNew(program.New([]instr.Instruction{instr.MustNew(instr.NOP)}), interp.WithHook(dbg.Hook), interp.WithTick(1))
		defer vm.Close()

		require.ErrorIs(t, vm.Run(context.Background()), debug.ErrStopped)
		require.Equal(t, second, dbg.Stop().Breakpoint)
		require.Len(t, dbg.Breakpoints(), 1)
	})

	t.Run("continues when condition does not match", func(t *testing.T) {
		dbg := debug.New()
		dbg.BreakIf(0, 5, func(*interp.Interpreter) bool { return false })
		vm := interp.MustNew(program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.DROP)}), interp.WithHook(dbg.Hook), interp.WithTick(1))
		defer vm.Close()

		require.NoError(t, vm.Run(context.Background()))
	})
}

func TestDebugger_Clear(t *testing.T) {
	dbg := debug.New()
	id := dbg.Break(0, 0)
	require.True(t, dbg.Clear(id))
	require.False(t, dbg.Clear(id))
	require.Empty(t, dbg.Breakpoints())
}

func TestDebugger_Enable(t *testing.T) {
	dbg := debug.New()
	id := dbg.Break(0, 0)
	require.True(t, dbg.Enable(id, false))
	require.False(t, dbg.Breakpoints()[0].Enabled)
	require.False(t, dbg.Enable(99, false))
	require.True(t, dbg.Enable(id, true))
	require.True(t, dbg.Breakpoints()[0].Enabled)
}

func TestDebugger_Breakpoints(t *testing.T) {
	var dbg debug.Debugger
	first := dbg.Break(0, 0)
	second := dbg.Break(0, 1)
	breakpoints := dbg.Breakpoints()
	require.Equal(t, []debug.Breakpoint{
		{ID: first, Func: 0, IP: 0, Enabled: true},
		{ID: second, Func: 0, IP: 1, Enabled: true}}, breakpoints)

	breakpoints[0].Enabled = false
	require.True(t, dbg.Breakpoints()[0].Enabled)
}
