package compile_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/cfg"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/arm64"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/testenv"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

// held is a Machine whose first Arch call, at the start of a compile, waits
// for gate after it closes entered.
type held struct {
	compile.Machine
	calls         *atomic.Int64
	entered, gate chan struct{}
}

// stub is a Machine whose methods must never run: every case in TestCompile
// is refused before Compile reaches the backend.
type stub struct{ compile.Machine }

// recorder is a Machine that keeps the code its Arch publishes.
type recorder struct {
	compile.Machine
	code []byte
}

type flushed struct {
	asm.Arch
	code *[]byte
}

// repeats is how often a unit is compiled to compare its code.
const repeats = 3

// totalTest is total's offset of its loop test, where its header's entry
// state resumes.
var totalTest = 2*(instr.MustNew(instr.I32_CONST, 0).Width()+instr.MustNew(instr.LOCAL_SET, 1).Width()) +
	instr.MustNew(instr.LOCAL_GET, 1).Width() + instr.MustNew(instr.I32_CONST, 4).Width()

// newStub is a Machine factory for a Queue whose units never reach the
// backend: every unit here fails translation before Lower runs.
func newStub() compile.Machine { return stub{} }

func (h held) Arch() asm.Arch {
	if h.calls.Add(1) == 1 {
		close(h.entered)
		<-h.gate
	}
	return arm64.New().Arch()
}

// unlowerable is a Unit that fails Compile at translation, fast and without
// touching its Machine.
func unlowerable(address int) compile.Unit {
	return compile.Unit{Address: address, Function: &types.Function{}}
}

// loaded returns prog's module and its functions by address, the module code
// at 0, with each constant at the address after its index.
func loaded(prog *program.Program) (transform.Module, map[int]*types.Function) {
	module := transform.Module{Globals: prog.Globals, Objects: transform.Objects{}, Types: prog.Types, Tags: prog.Tags}
	functions := map[int]*types.Function{0: prog.Module()}
	for i, v := range prog.Constants {
		module.Constants = append(module.Constants, types.BoxRef(i+1))
		if fn, ok := v.(*types.Function); ok {
			module.Objects[i+1] = transform.Object{Function: fn}
			functions[i+1] = fn
		}
	}
	transform.MarkSuspends(module)
	return module, functions
}

func TestCompile(t *testing.T) {
	t.Run("compiles a unit to the same code every time", func(t *testing.T) {
		testenv.MustHaveArch(t, "arm64")
		files, err := filepath.Glob("../../../benchmarks/fixtures/*.mvm")
		require.NoError(t, err)
		require.NotEmpty(t, files)
		for _, file := range files {
			source, err := os.ReadFile(file)
			require.NoError(t, err)
			prog, err := program.Parse(bytes.NewReader(source))
			require.NoError(t, err)
			module, functions := loaded(prog)
			for address, fn := range functions {
				graph, err := cfg.New(fn.Code, fn.Handlers)
				require.NoError(t, err)
				// The passes that can lose an order work on loops, so only
				// the units that start at a loop header are compiled.
				for _, ip := range graph.Headers() {
					u := compile.Unit{Address: address, Function: fn, Module: module, IP: ip, OSR: true}
					var first []byte
					for n := range repeats {
						m := &recorder{Machine: arm64.New()}
						c, err := compile.Compile(u, m)
						if errors.Is(err, compile.ErrUnsupported) {
							break
						}
						require.NoError(t, err)
						require.NoError(t, c.Free())
						if n == 0 {
							first = m.code
						}
						require.Equal(t, first, m.code, "%s function %d at %d", file, address, ip)
					}
				}
			}
		}
	})

	t.Run("sets Registers from the function's register-convention results", func(t *testing.T) {
		m := new(machine)
		b := instr.NewBuilder()
		b.Emit(instr.I64_CONST, 5).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		wide := &types.Function{Typ: &types.FunctionType{Returns: []types.Type{types.TypeI64()}}, Code: instr.Marshal(code)}
		c, err := compile.Compile(compile.Unit{Address: 1, Function: wide}, m)
		require.NoError(t, err)
		require.NoError(t, c.Free())
		require.Equal(t, []types.Kind{types.KindI64}, c.Registers)
	})

	t.Run("leaves Registers nil for a function outside the register shape", func(t *testing.T) {
		m := new(machine)
		c, err := compile.Compile(compile.Unit{Address: 1, Function: noop(t)}, m)
		require.NoError(t, err)
		require.NoError(t, c.Free())
		require.Nil(t, c.Registers)
	})

	t.Run("rejects a function translation cannot express", func(t *testing.T) {
		u := compile.Unit{Function: &types.Function{}}
		_, err := compile.Compile(u, stub{})
		require.ErrorIs(t, err, compile.ErrUnsupported)
	})

	t.Run("inlines a leaf callee", func(t *testing.T) {
		testenv.MustHaveArch(t, "arm64")
		caller, module := leafCall(t, instr.F64_ADD)
		code, err := compile.Compile(compile.Unit{Address: 1, Function: caller, Module: module}, arm64.New())
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, code.Free()) })
		require.False(t, slices.ContainsFunc(code.Exits, func(e jit.Exit) bool { return e.Kind == jit.ExitCall }))
	})

	t.Run("compiles again without inlining when an inlined operation would bridge", func(t *testing.T) {
		testenv.MustHaveArch(t, "arm64")
		caller, module := leafCall(t, instr.F64_REM)
		code, err := compile.Compile(compile.Unit{Address: 1, Function: caller, Module: module}, arm64.New())
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, code.Free()) })
		require.True(t, slices.ContainsFunc(code.Exits, func(e jit.Exit) bool { return e.Kind == jit.ExitCall }))
	})

	t.Run("runs the sum loop natively", func(t *testing.T) {
		testenv.MustHaveArch(t, "arm64")
		stack := []types.Boxed{types.BoxI32(10), 0, 0}
		ctx, exited := run(t, compile.Unit{Address: 1, Function: sum(t)}, stack)
		require.False(t, exited)
		require.Equal(t, types.BoxI32(45), stack[0])
		require.Zero(t, ctx.Level())
	})

	t.Run("bounds a counted array loop behind a guard that deopts at its header for a shorter array", func(t *testing.T) {
		testenv.MustHaveArch(t, "arm64")
		code, err := compile.Compile(compile.Unit{Address: 1, Function: total(t)}, arm64.New())
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, code.Free()) })
		require.False(t, slices.ContainsFunc(code.Exits, func(e jit.Exit) bool { return e.Class == jit.ClassTrap }))

		for _, tt := range []struct {
			array  types.TypedArray[int32]
			exited bool
		}{
			{types.TypedArray[int32]{1, 2, 3, 4, 5}, false},
			{types.TypedArray[int32]{1, 2, 3}, true},
		} {
			stack := []types.Boxed{types.BoxRef(1), 0, 0}
			ctx := context(t, stack, []types.Value{nil, tt.array})
			require.Equal(t, tt.exited, jit.Enter(code.Entry(), ctx))
			if !tt.exited {
				require.Equal(t, types.BoxI32(10), types.BoxWord(types.KindI32, ctx.Results[0]))
				continue
			}
			exit := code.Exits[ctx.Exit()]
			require.Equal(t, jit.ExitDeopt, exit.Kind)
			require.Equal(t, jit.ClassDeopt, exit.Class)
			require.Equal(t, totalTest, exit.Frame.IP)
		}
	})

	t.Run("keeps the bounds checks of a loop whose header entry a guard refuted", func(t *testing.T) {
		u := compile.Unit{Address: 1, Function: total(t), Profiles: transform.Profiles{1: {Refuted: map[int]bool{totalTest: true}}}}
		code, err := compile.Compile(u, arm64.New())
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, code.Free()) })
		require.True(t, slices.ContainsFunc(code.Exits, func(e jit.Exit) bool { return e.Class == jit.ClassTrap }))
	})

	t.Run("records the profile generation of the root and every member it compiled from", func(t *testing.T) {
		// ping and pong count their argument down through each other.
		build := func(other uint64) *types.Function {
			b := instr.NewBuilder()
			done := b.Label()
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_EQZ).BrIf(done)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB).Emit(instr.CONST_GET, other).Emit(instr.RETURN_CALL)
			b.Bind(done).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
			code, err := b.Assemble()
			require.NoError(t, err)
			return &types.Function{
				Typ:  &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
				Code: instr.Marshal(code),
			}
		}
		ping, pong := build(1), build(0)
		module := transform.Module{
			Constants: []types.Boxed{types.BoxRef(1), types.BoxRef(2)},
			Objects:   transform.Objects{1: {Function: ping}, 2: {Function: pong}},
		}
		profiles := transform.Profiles{1: {Generation: 3}, 2: {Generation: 5}, 3: {Generation: 9}}

		code, err := compile.Compile(compile.Unit{Address: 1, Function: ping, Module: module, Profiles: profiles}, arm64.New())
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, code.Free()) })
		require.Equal(t, []jit.Dep{{Address: 1, Generation: 3}, {Address: 2, Generation: 5}}, code.Deps)
	})

	t.Run("compiles and runs an OSR unit natively", func(t *testing.T) {
		testenv.MustHaveArch(t, "arm64")

		b := instr.NewBuilder()
		header, done := b.Label(), b.Label()
		b.Emit(instr.I32_CONST, 0)
		b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1)
		b.Bind(header)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		b.Br(header)
		b.Bind(done).Emit(instr.LOCAL_GET, 2).Emit(instr.I32_ADD).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		fn := &types.Function{
			Typ:    &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
			Locals: []types.Type{types.TypeI32(), types.TypeI32()},
			Code:   instr.Marshal(code),
		}
		entry := instr.MustNew(instr.I32_CONST, 0).Width()*2 + instr.MustNew(instr.LOCAL_SET, 1).Width()

		stack := []types.Boxed{types.BoxI32(5), types.BoxI32(3), types.BoxI32(100), types.BoxI32(3)}
		u := compile.Unit{Address: 1, Function: fn, IP: entry, OSR: true}
		ctx, exited := run(t, u, stack)
		require.False(t, exited)
		require.Equal(t, types.BoxI32(105), stack[0])
		require.Zero(t, ctx.Level())
	})

	t.Run("compiles and runs an OSR unit whose loop carries an i64 local", func(t *testing.T) {
		testenv.MustHaveArch(t, "arm64")

		b := instr.NewBuilder()
		header, done := b.Label(), b.Label()
		b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1)
		b.Emit(instr.I64_CONST, 0).Emit(instr.LOCAL_SET, 2)
		b.Bind(header)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_TO_I64_S).Emit(instr.I64_XOR).Emit(instr.LOCAL_SET, 2)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		b.Br(header)
		b.Bind(done).Emit(instr.LOCAL_GET, 2).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		fn := &types.Function{
			Typ:    &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI64()}},
			Locals: []types.Type{types.TypeI32(), types.TypeI64()},
			Code:   instr.Marshal(code),
		}
		entry := instr.MustNew(instr.I32_CONST, 0).Width() + instr.MustNew(instr.LOCAL_SET, 1).Width() +
			instr.MustNew(instr.I64_CONST, 0).Width() + instr.MustNew(instr.LOCAL_SET, 2).Width()

		stack := []types.Boxed{types.BoxI32(5), types.BoxI32(0), types.BoxI64(0)}
		u := compile.Unit{Address: 1, Function: fn, IP: entry, OSR: true}
		ctx, exited := run(t, u, stack)
		require.False(t, exited)

		want := int64(0 ^ 0 ^ 1 ^ 2 ^ 3 ^ 4)
		require.Equal(t, types.BoxI64(want), stack[0])
		require.Zero(t, ctx.Level())
	})

	t.Run("keeps module code's own completion value count", func(t *testing.T) {
		b := instr.NewBuilder()
		b.Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 2)
		code, err := b.Assemble()
		require.NoError(t, err)
		fn := &types.Function{Code: instr.Marshal(code)}

		c, err := compile.Compile(compile.Unit{Function: fn}, arm64.New())
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, c.Free()) })
		require.Equal(t, 2, c.Results)
	})

	t.Run("leaves an ordinary function's completion value count at zero", func(t *testing.T) {
		c, err := compile.Compile(compile.Unit{Address: 1, Function: noop(t)}, arm64.New())
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, c.Free()) })
		require.Zero(t, c.Results)
	})

	t.Run("compiles a speculated indirect self call", func(t *testing.T) {

		b := instr.NewBuilder()
		small := b.Label()
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 2).Emit(instr.I32_LT_S).BrIf(small)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 1).Emit(instr.CALL)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 2).Emit(instr.I32_SUB)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 1).Emit(instr.CALL)
		b.Emit(instr.I32_ADD).Emit(instr.RETURN)
		b.Bind(small).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		fib := &types.Function{
			Typ:  &types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeAny()}, Returns: []types.Type{types.TypeI32()}},
			Code: instr.Marshal(code),
		}
		var ips []int
		instr.ForEach(fib.Code, func(ip int, inst instr.Instruction) bool {
			if inst.Opcode() == instr.CALL {
				ips = append(ips, ip)
			}
			return true
		})
		module := transform.Module{
			Constants: []types.Boxed{types.BoxRef(1)},
			Objects:   transform.Objects{1: {Function: fib}},
		}
		profiles := transform.Profiles{1: {Callees: map[int]transform.Callee{ips[0]: {Function: 1}, ips[1]: {Function: 1}}}}
		c, err := compile.Compile(compile.Unit{Address: 1, Function: fib, Module: module, Profiles: profiles}, arm64.New())
		require.NoError(t, err)
		require.NoError(t, c.Free())
	})

	t.Run("runs fib through its own native code natively", func(t *testing.T) {
		testenv.MustHaveArch(t, "arm64")

		b := instr.NewBuilder()
		small := b.Label()
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 2).Emit(instr.I32_LT_S).BrIf(small)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 2).Emit(instr.I32_SUB).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		b.Emit(instr.I32_ADD).Emit(instr.RETURN)
		b.Bind(small).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		fib := &types.Function{
			Typ:  &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
			Code: instr.Marshal(code),
		}
		module := transform.Module{Constants: []types.Boxed{types.BoxRef(2)}, Objects: transform.Objects{2: {Function: fib}}}
		stack := make([]types.Boxed, 64)
		stack[0] = types.BoxI32(15)
		ctx, exited := run(t, compile.Unit{Address: 2, Function: fib, Module: module}, stack)
		require.False(t, exited)
		require.Equal(t, types.BoxI32(610), stack[0])
		require.Zero(t, ctx.Level())
	})

	t.Run("rereads a register-passed parameter after a call spills it", func(t *testing.T) {
		testenv.MustHaveArch(t, "arm64")

		b := instr.NewBuilder()
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		ident := compile.Unit{Address: 2, Function: &types.Function{
			Typ:  &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
			Code: instr.Marshal(code),
		}}
		b = instr.NewBuilder()
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.RETURN)
		code, err = b.Assemble()
		require.NoError(t, err)
		fn := &types.Function{
			Typ:  &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
			Code: instr.Marshal(code),
		}
		module := transform.Module{Constants: []types.Boxed{types.BoxRef(2)}, Objects: transform.Objects{2: {Function: ident.Function}}}
		stack := make([]types.Boxed, 64)
		stack[0] = types.BoxI32(21)
		ctx, exited := run(t, compile.Unit{Address: 1, Function: fn, Module: module}, stack, ident)
		require.False(t, exited)
		require.Equal(t, types.BoxI32(42), stack[0])
		require.Zero(t, ctx.Level())
	})

	t.Run("rereads a register-passed parameter a loop stores to", func(t *testing.T) {
		testenv.MustHaveArch(t, "arm64")

		b := instr.NewBuilder()
		loop, done := b.Label(), b.Label()
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.I32_LE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB).Emit(instr.LOCAL_SET, 0)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		b.Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		fn := &types.Function{
			Typ:    &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
			Locals: []types.Type{types.TypeI32()},
			Code:   instr.Marshal(code),
		}
		stack := []types.Boxed{types.BoxI32(5), 0}
		ctx, exited := run(t, compile.Unit{Address: 1, Function: fn}, stack)
		require.False(t, exited)
		require.Equal(t, types.BoxI32(5), stack[0])
		require.Zero(t, ctx.Level())
	})

	t.Run("passes each scalar parameter kind in registers through the Go entry and a native call", func(t *testing.T) {
		testenv.MustHaveArch(t, "arm64")
		for _, c := range []struct {
			typ  types.Type
			x, y types.Boxed
		}{
			{types.TypeI1(), types.BoxI1(false), types.BoxI1(true)},
			{types.TypeI8(), types.BoxI8(3), types.BoxI8(-5)},
			{types.TypeI32(), types.BoxI32(3), types.BoxI32(-7)},
			{types.TypeF32(), types.BoxF32(1.5), types.BoxF32(-2.25)},
			{types.TypeF64(), types.BoxF64(1.5), types.BoxF64(-2.25)},
		} {
			typ := &types.FunctionType{Params: []types.Type{c.typ, c.typ}, Returns: []types.Type{c.typ}}

			b := instr.NewBuilder()
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
			code, err := b.Assemble()
			require.NoError(t, err)
			g := compile.Unit{Address: 2, Function: &types.Function{Typ: typ, Code: instr.Marshal(code)}}
			b = instr.NewBuilder()
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.RETURN)
			code, err = b.Assemble()
			require.NoError(t, err)
			f := &types.Function{Typ: typ, Code: instr.Marshal(code)}
			module := transform.Module{Constants: []types.Boxed{types.BoxRef(2)}, Objects: transform.Objects{2: {Function: g.Function}}}
			stack := make([]types.Boxed, 64)
			stack[0], stack[1] = c.x, c.y
			_, exited := run(t, compile.Unit{Address: 1, Function: f, Module: module}, stack, g)
			require.False(t, exited, c.typ.String())
			require.Equal(t, c.y, stack[0], c.typ.String())
		}
	})

	t.Run("compiles an i64 stored to a global and read back", func(t *testing.T) {
		b := instr.NewBuilder()
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.I64_ADD).Emit(instr.GLOBAL_SET, 0)
		b.Emit(instr.GLOBAL_GET, 0).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		fn := &types.Function{
			Typ:  &types.FunctionType{Params: []types.Type{types.TypeI64()}, Returns: []types.Type{types.TypeI64()}},
			Code: instr.Marshal(code),
		}
		module := transform.Module{Globals: []types.Type{types.TypeI64()}}
		c, err := compile.Compile(compile.Unit{Address: 1, Function: fn, Module: module}, arm64.New())
		require.NoError(t, err)
		require.NoError(t, c.Free())
	})

	t.Run("rereads a register-passed parameter stored before the read", func(t *testing.T) {
		testenv.MustHaveArch(t, "arm64")
		b := instr.NewBuilder()
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		fn := &types.Function{
			Typ:  &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
			Code: instr.Marshal(code),
		}
		stack := []types.Boxed{types.BoxI32(7)}
		ctx, exited := run(t, compile.Unit{Address: 1, Function: fn}, stack)
		require.False(t, exited)
		require.Equal(t, types.BoxI32(8), stack[0])
		require.Zero(t, ctx.Level())
	})
}

func TestNewQueue(t *testing.T) {
	t.Run("panics on a nil machine factory", func(t *testing.T) {
		require.Panics(t, func() { compile.NewQueue(nil, 1, -1) })
	})

	t.Run("panics on fewer than one worker", func(t *testing.T) {
		require.Panics(t, func() { compile.NewQueue(newStub, 0, -1) })
	})

	t.Run("builds no machine until a unit is submitted", func(t *testing.T) {
		var built atomic.Int64
		q := compile.NewQueue(func() compile.Machine { built.Add(1); return stub{} }, 2, -1)
		require.Empty(t, q.Close())

		require.Zero(t, built.Load())
	})
}

func TestQueue_Submit(t *testing.T) {
	t.Run("refuses a second submit of the same address until drained", func(t *testing.T) {
		q := compile.NewQueue(newStub, 1, -1)
		defer q.Close()

		accepted, _ := q.Submit(unlowerable(1))
		require.True(t, accepted)
		accepted, _ = q.Submit(unlowerable(1))
		require.False(t, accepted)

		require.Eventually(t, func() bool { return len(q.Drain()) == 1 }, 60*time.Second, time.Millisecond)
		accepted, _ = q.Submit(unlowerable(1))
		require.True(t, accepted)
	})

	t.Run("compiles in the caller when the waiting units fill the limit", func(t *testing.T) {
		tests := []struct {
			name           string
			limit, waiting int
			caller         bool
		}{
			{name: "no limit queues behind any number", limit: -1, waiting: 3},
			{name: "a limit of 0 has no place", limit: 0, caller: true},
			{name: "a limit of 1 has a place while nothing waits", limit: 1},
			{name: "a limit of 1 is full with one waiting", limit: 1, waiting: 1, caller: true},
			{name: "a limit of 2 has a place with one waiting", limit: 2, waiting: 1},
		}
		for _, tt := range tests {
			var built atomic.Int64
			gate := make(chan struct{})
			// The first machine is the worker's, which takes no unit before
			// gate opens; a limit of 0 starts no worker.
			q := compile.NewQueue(func() compile.Machine {
				if built.Add(1) == 1 && tt.limit != 0 {
					<-gate
				}
				return stub{}
			}, 1, tt.limit)
			for n := range tt.waiting {
				accepted, compiled := q.Submit(unlowerable(n + 1))
				require.True(t, accepted && !compiled, tt.name)
			}
			if tt.waiting > 0 {
				require.Eventually(t, func() bool { return built.Load() == 1 }, 60*time.Second, time.Millisecond)
			}

			accepted, compiled := q.Submit(unlowerable(tt.waiting + 1))

			require.True(t, accepted, tt.name)
			require.Equal(t, tt.caller, compiled, tt.name)
			jobs := q.Drain()
			if tt.caller {
				require.Len(t, jobs, 1, tt.name)
				require.Equal(t, tt.waiting+1, jobs[0].Unit.Address, tt.name)
			} else {
				require.Empty(t, jobs, tt.name)
			}
			close(gate)
			q.Close()
		}
	})

	t.Run("does not count the unit being compiled as waiting", func(t *testing.T) {
		h := held{Machine: new(machine), calls: new(atomic.Int64), entered: make(chan struct{}), gate: make(chan struct{})}
		defer close(h.gate)
		q := compile.NewQueue(func() compile.Machine { return h }, 1, 1)
		defer q.Close()
		accepted, _ := q.Submit(compile.Unit{Address: 1, Function: noop(t)})
		require.True(t, accepted)
		<-h.entered

		accepted, compiled := q.Submit(unlowerable(2))

		require.True(t, accepted)
		require.False(t, compiled)
	})

	t.Run("refuses once the queue is closed", func(t *testing.T) {
		q := compile.NewQueue(newStub, 1, -1)
		q.Close()

		accepted, _ := q.Submit(unlowerable(1))
		require.False(t, accepted)
	})
}

func TestQueue_Close(t *testing.T) {
	t.Run("refuses submits once closed", func(t *testing.T) {
		q := compile.NewQueue(newStub, 1, -1)
		require.Empty(t, q.Close())

		accepted, _ := q.Submit(unlowerable(2))
		require.False(t, accepted)
		require.Empty(t, q.Close())
	})

	t.Run("returns without waiting for a unit not yet compiled", func(t *testing.T) {
		gate := make(chan struct{})
		defer close(gate)
		q := compile.NewQueue(func() compile.Machine { <-gate; return stub{} }, 1, -1)
		accepted, _ := q.Submit(unlowerable(1))
		require.True(t, accepted)

		closed := make(chan []compile.Job, 1)
		go func() { closed <- q.Close() }()
		var jobs []compile.Job
		require.Eventually(t, func() bool {
			select {
			case jobs = <-closed:
				return true
			default:
				return false
			}
		}, 60*time.Second, time.Millisecond)

		require.Empty(t, jobs)
		accepted, _ = q.Submit(unlowerable(1))
		require.False(t, accepted)
	})

	t.Run("drops the job of a caller still compiling", func(t *testing.T) {
		h := held{Machine: new(machine), calls: new(atomic.Int64), entered: make(chan struct{}), gate: make(chan struct{})}
		q := compile.NewQueue(func() compile.Machine { return h }, 1, 0)
		u := compile.Unit{Address: 1, Function: noop(t)}
		done := make(chan bool, 1)
		go func() {
			_, compiled := q.Submit(u)
			done <- compiled
		}()
		<-h.entered

		require.Empty(t, q.Close())
		close(h.gate)

		require.False(t, <-done)
		require.Empty(t, q.Drain())
	})
}

func (r *recorder) Arch() asm.Arch { return flushed{Arch: r.Machine.Arch(), code: &r.code} }

func (f flushed) Flush(code []byte) {
	*f.code = slices.Clone(code)
	f.Arch.Flush(code)
}

func TestQueue_Drain(t *testing.T) {
	q := compile.NewQueue(newStub, 2, -1)
	defer q.Close()

	accepted, _ := q.Submit(unlowerable(1))
	require.True(t, accepted)
	accepted, _ = q.Submit(unlowerable(2))
	require.True(t, accepted)

	var jobs []compile.Job
	require.Eventually(t, func() bool {
		jobs = append(jobs, q.Drain()...)
		return len(jobs) == 2
	}, 60*time.Second, time.Millisecond)

	addresses := map[int]bool{}
	for _, j := range jobs {
		require.ErrorIs(t, j.Err, compile.ErrUnsupported)
		require.Nil(t, j.Code)
		addresses[j.Unit.Address] = true
	}
	require.Equal(t, map[int]bool{1: true, 2: true}, addresses)

	accepted, _ = q.Submit(unlowerable(1))
	require.True(t, accepted)
}

func BenchmarkCompile(b *testing.B) {
	testenv.MustHaveArch(b, "arm64")
	caller, module := leafCall(b, instr.F64_ADD)
	units := []struct {
		name string
		unit compile.Unit
	}{
		{name: "sum", unit: compile.Unit{Address: 1, Function: sum(b)}},
		{name: "total", unit: compile.Unit{Address: 1, Function: total(b)}},
		{name: "leaf call", unit: compile.Unit{Address: 1, Function: caller, Module: module}},
	}
	for _, tt := range units {
		b.Run(tt.name, func(b *testing.B) {
			m := arm64.New()
			b.ReportAllocs()
			for b.Loop() {
				code, err := compile.Compile(tt.unit, m)
				require.NoError(b, err)
				require.NoError(b, code.Free())
			}
		})
	}
}

// noop is a function of one RETURN and no parameters: valid enough for
// translation and verification to succeed.
func noop(t testing.TB) *types.Function {
	t.Helper()
	b := instr.NewBuilder()
	b.Emit(instr.RETURN)
	code, err := b.Assemble()
	require.NoError(t, err)
	return &types.Function{Typ: &types.FunctionType{}, Code: instr.Marshal(code)}
}

// sum is sum(n) = 0 + 1 + ... + n-1 over one parameter and two locals.
func sum(t testing.TB) *types.Function {
	t.Helper()
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 2).Emit(instr.RETURN)
	code, err := b.Assemble()
	require.NoError(t, err)
	return &types.Function{
		Typ:    &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
		Locals: []types.Type{types.TypeI32(), types.TypeI32()},
		Code:   instr.Marshal(code),
	}
}

// total sums the first four elements of its i32 array parameter.
func total(t testing.TB) *types.Function {
	t.Helper()
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 2)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 4).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.ARRAY_GET).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 2).Emit(instr.RETURN)
	code, err := b.Assemble()
	require.NoError(t, err)
	return &types.Function{
		Typ:    &types.FunctionType{Params: []types.Type{types.NewArrayType(types.TypeI32())}, Returns: []types.Type{types.TypeI32()}},
		Locals: []types.Type{types.TypeI32(), types.TypeI32()},
		Code:   instr.Marshal(code),
	}
}

// context is a Context for one Go entry whose frame is stack, over heap;
// every heap reference counts 2, so a return's release never drops the last.
func context(t *testing.T, stack []types.Boxed, heap []types.Value) *jit.Context {
	t.Helper()
	ctx, err := jit.NewContext(4096)
	require.NoError(t, err)
	rc := make([]int, len(heap))
	for i := range rc {
		rc[i] = 2
	}
	ctx.FB = address(t, stack)
	ctx.Top = ctx.FB + uintptr(len(stack))*unsafe.Sizeof(stack[0])
	ctx.SetEdge(len(ctx.Records))
	ctx.Budget = 1 << 20
	ctx.Heap = address(t, heap)
	ctx.RC = address(t, rc)
	return ctx
}

// run compiles u and every callee with m, publishes them in a Cache of
// their own natives table, and runs u over stack. A return boxes the
// register results the Go entry stub staged in Context.Results into stack, as
// the interpreter does.
func run(t *testing.T, u compile.Unit, stack []types.Boxed, callees ...compile.Unit) (*jit.Context, bool) {
	t.Helper()
	size := u.Address + 1
	for _, callee := range callees {
		size = max(size, callee.Address+1)
	}
	cache := jit.NewCache(size)
	t.Cleanup(func() { require.NoError(t, cache.Close()) })
	var c *jit.Code
	for _, unit := range append([]compile.Unit{u}, callees...) {
		code, err := compile.Compile(unit, arm64.New())
		require.NoError(t, err)
		require.True(t, cache.Publish(code))
		if c == nil {
			c = code
		}
	}

	rc := make([]int, size)
	for i := range rc {
		rc[i] = 1
	}

	ctx, err := jit.NewContext(4096)
	require.NoError(t, err)
	ctx.FB = address(t, stack)
	ctx.Top = ctx.FB + uintptr(len(stack))*unsafe.Sizeof(stack[0])
	ctx.SetEdge(len(ctx.Records))
	ctx.Budget = 1 << 20
	ctx.Natives = uintptr(cache.Natives())
	ctx.RC = address(t, rc)

	if jit.Enter(c.Entry(), ctx) {
		return ctx, true
	}
	for i, k := range c.Registers {
		stack[i] = types.BoxWord(k, ctx.Results[i])
	}
	return ctx, false
}

// address is the base of s kept on the heap for the test's life: native code
// holds it as a uintptr, which a copied goroutine stack would leave dangling.
func address[T any](t *testing.T, s []T) uintptr {
	t.Cleanup(func() { runtime.KeepAlive(s) })
	return uintptr(unsafe.Pointer(&s[0]))
}

// leafCall is a caller of one f64 parameter whose only work is a call of a
// leaf computing op over two f64 values, and the module resolving the leaf.
func leafCall(t testing.TB, op instr.Opcode) (*types.Function, transform.Module) {
	t.Helper()
	f64 := &types.FunctionType{Params: []types.Type{types.TypeF64()}, Returns: []types.Type{types.TypeF64()}}
	b := instr.NewBuilder()
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 0).Emit(op).Emit(instr.RETURN)
	code, err := b.Assemble()
	require.NoError(t, err)
	leaf := &types.Function{Typ: f64, Code: instr.Marshal(code)}

	b = instr.NewBuilder()
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.RETURN)
	code, err = b.Assemble()
	require.NoError(t, err)
	caller := &types.Function{Typ: f64, Code: instr.Marshal(code)}
	return caller, transform.Module{Constants: []types.Boxed{types.BoxRef(2)}, Objects: transform.Objects{2: {Function: leaf}}}
}
