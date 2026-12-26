package interp_test

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/testenv"
	interp "github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/prof"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

func TestNewPool(t *testing.T) {
	t.Run("normalizes non-positive size", func(t *testing.T) {
		p, err := interp.NewPool(program.New([]instr.Instruction{instr.MustNew(instr.NOP)}), 0)
		require.NoError(t, err)
		defer p.Close()
		first, err := p.Get(context.Background())
		require.NoError(t, err)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err = p.Get(ctx)
		require.ErrorIs(t, err, context.Canceled)
		p.Put(first)
	})

	t.Run("rejects a malformed program", func(t *testing.T) {
		p, err := interp.NewPool(program.New([]instr.Instruction{instr.MustNew(instr.I32_ADD)}), 1)
		require.Nil(t, p)
		var ve *program.VerifyError
		require.ErrorAs(t, err, &ve)
	})

	t.Run("rejects a program with unresolved imports", func(t *testing.T) {
		prog := program.New(nil, program.WithConstants(&types.Function{Typ: &types.FunctionType{}}))
		prog.Imports = []program.Symbol{{Name: "task.spawn", Space: instr.SpaceConst, Index: 0}}
		p, err := interp.NewPool(prog, 1)
		require.Nil(t, p)
		require.ErrorIs(t, err, program.ErrUnresolved)
	})

	t.Run("rejects a nil program", func(t *testing.T) {
		p, err := interp.NewPool(nil, 1)
		require.Nil(t, p)
		require.ErrorIs(t, err, program.ErrNil)
	})

	t.Run("ignores later mutation of the program", func(t *testing.T) {
		fn := &types.Function{
			Typ:  &types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			Code: instr.Marshal([]instr.Instruction{instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN)}),
		}
		prog := program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(fn))
		p, err := interp.NewPool(prog, 2)
		require.NoError(t, err)
		defer p.Close()
		clear(prog.Code)
		clear(fn.Code)

		i, err := p.Get(context.Background())
		require.NoError(t, err)
		defer p.Put(i)
		require.NoError(t, i.Run(context.Background()))
		v, err := i.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(7), v)
	})
}

func TestPool_Get(t *testing.T) {
	t.Run("reports constants past the heap limit and keeps its slot", func(t *testing.T) {
		pb := program.NewBuilder()
		pb.Const(types.String("constant"))
		p, err := interp.NewPool(pb.MustBuild(), 1, interp.WithHeapLimit(1))
		require.NoError(t, err)
		defer p.Close()

		for range 2 {
			i, err := p.Get(context.Background())
			require.ErrorIs(t, err, interp.ErrHeapExhausted)
			require.Nil(t, i)
		}
	})

	t.Run("reuses an idle interpreter", func(t *testing.T) {
		prog := program.New([]instr.Instruction{instr.MustNew(instr.NOP)})
		p, err := interp.NewPool(prog, 1)
		require.NoError(t, err)
		defer p.Close()

		i1, err := p.Get(context.Background())
		require.NoError(t, err)
		p.Put(i1)

		i2, err := p.Get(context.Background())
		require.NoError(t, err)
		require.Same(t, i1, i2)
	})

	t.Run("returns context error while waiting", func(t *testing.T) {
		prog := program.New([]instr.Instruction{instr.MustNew(instr.NOP)})
		p, err := interp.NewPool(prog, 1)
		require.NoError(t, err)
		defer p.Close()

		i, err := p.Get(context.Background())
		require.NoError(t, err)

		ctx, cancel := context.WithCancel(context.Background())
		started := make(chan struct{})
		result := make(chan error, 1)
		go func() {
			close(started)
			_, err := p.Get(ctx)
			result <- err
		}()
		<-started
		cancel()
		require.ErrorIs(t, <-result, context.Canceled)

		p.Put(i)
	})

	t.Run("returns ErrPoolClosed once closed", func(t *testing.T) {
		prog := program.New([]instr.Instruction{instr.MustNew(instr.NOP)})
		p, err := interp.NewPool(prog, 1)
		require.NoError(t, err)
		require.NoError(t, p.Close())

		_, err = p.Get(context.Background())
		require.ErrorIs(t, err, interp.ErrPoolClosed)
	})

	t.Run("shares one native JIT runtime across pooled interpreters, compiling once", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		prog := fibFlatCallsProgram(t, 1000)
		profiler := prof.New()
		p, err := interp.NewPool(prog, 2, interp.WithThreshold(1), interp.WithProfiler(profiler))
		require.NoError(t, err)
		defer p.Close()

		first, err := p.Get(context.Background())
		require.NoError(t, err)
		second, err := p.Get(context.Background())
		require.NoError(t, err)

		require.NoError(t, first.Run(context.Background()))
		_, err = first.Pop()
		require.NoError(t, err)
		first.Flush()

		var compiles float64
		poll(t, func() bool {
			first.Flush()
			compiles, _ = profiler.Metric("vm_jit_compiles_total", prof.Label{Key: "tier", Value: "baseline"}, prof.Label{Key: "outcome", Value: "ok"})
			return compiles == 1
		})

		require.NoError(t, second.Run(context.Background()))
		_, err = second.Pop()
		require.NoError(t, err)
		second.Flush()

		compiles, _ = profiler.Metric("vm_jit_compiles_total", prof.Label{Key: "tier", Value: "baseline"}, prof.Label{Key: "outcome", Value: "ok"})
		require.Equal(t, float64(1), compiles)

		p.Put(first)
		p.Put(second)
	})

	t.Run("pooled interpreters observing different callees match threaded with bounded deopts", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		const calls = 5
		const rounds = 600
		prog := applyGlobalProgram(t, calls)

		var wantInc, wantDec int32
		for i := int32(0); i < calls; i++ {
			wantInc += i + 1
			wantDec += i - 1
		}

		profiler := prof.New()
		p, err := interp.NewPool(prog, 2, interp.WithThreshold(1), interp.WithProfiler(profiler))
		require.NoError(t, err)
		defer p.Close()

		// a always calls inc and b always dec, through one dynamic CALL site.
		a, err := p.Get(context.Background())
		require.NoError(t, err)
		b, err := p.Get(context.Background())
		require.NoError(t, err)

		deopts := func() float64 {
			v, _ := profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "deopt"})
			return v
		}
		var errs []error
		var values []types.Value
		round := 0
		step := func() bool {
			round++
			for selector, vm := range []*interp.Interpreter{a, b} {
				errs = append(errs, vm.SetGlobal(1, types.BoxI32(int32(selector))), vm.Run(context.Background()))
				v, err := vm.Pop()
				errs = append(errs, err)
				values = append(values, v)
				vm.Flush()
			}
			a.Reset()
			b.Reset()
			return deopts() > 0
		}
		for round < rounds {
			step()
		}
		// Compiles are async: run on until native code has deopted.
		poll(t, step)
		p.Put(a)
		p.Put(b)

		for _, err := range errs {
			require.NoError(t, err)
		}
		for r := range round {
			require.Equal(t, types.I32(wantInc), values[2*r], "round %d", r+1)
			require.Equal(t, types.I32(wantDec), values[2*r+1], "round %d", r+1)
		}

		// Invalidated sites stop deopting long before every round does.
		require.Less(t, deopts(), float64(2*round))
	})

	t.Run("refutes code another member compiled at its first deopt", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		i32 := types.TypeI32()
		unary := &types.FunctionType{Params: []types.Type{i32}, Returns: []types.Type{i32}}
		inc := types.NewFunctionBuilder(unary).Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)).MustBuild()
		apply := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{i32, unary}, Returns: []types.Type{i32}}).Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.CALL), instr.MustNew(instr.RETURN)).MustBuild()
		// The module calls apply over the callee global 0 selects: a function,
		// or a host function of its signature, which never compiles.
		sub := interp.NewHostFunction(unary, func(_ *interp.Interpreter, args, results []types.Boxed) (int, *types.Tag, error) {
			results[0] = types.BoxI32(args[0].I32() - 1)
			return 1, nil, nil
		})
		b := instr.NewBuilder()
		second, call2 := b.Label(), b.Label()
		b.Emit(instr.I32_CONST, 1).Emit(instr.GLOBAL_GET, 0).BrIf(second)
		b.Emit(instr.CONST_GET, 0).Br(call2)
		b.Bind(second).Emit(instr.CONST_GET, 1)
		b.Bind(call2).Emit(instr.CONST_GET, 2).Emit(instr.CALL)
		code, err := b.Assemble()
		require.NoError(t, err)
		profiler := prof.New()
		p, err := interp.NewPool(program.New(code, program.WithConstants(inc, sub, apply), program.WithGlobals(i32)), 2, interp.WithThreshold(1), interp.WithProfiler(profiler))
		require.NoError(t, err)
		defer p.Close()
		first, err := p.Get(context.Background())
		require.NoError(t, err)
		defer p.Put(first)
		other, err := p.Get(context.Background())
		require.NoError(t, err)
		defer p.Put(other)

		var errs []error
		var got types.Value
		call := func(vm *interp.Interpreter, selector int32) {
			errs = append(errs, vm.SetGlobal(0, types.BoxI32(selector)), vm.Run(context.Background()))
			got, err = vm.Pop()
			errs = append(errs, err)
			vm.Reset()
			vm.Flush()
		}
		deopts := func() float64 {
			v, _ := profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "deopt"})
			return v
		}
		// first compiles apply speculating on the function.
		poll(t, func() bool {
			call(first, 0)
			v, _ := profiler.Metric("vm_jit_compiles_total", prof.Label{Key: "tier", Value: "optimized"}, prof.Label{Key: "outcome", Value: "ok"})
			return v > 0
		})

		// other, which saw none of first's feedback, finds the speculation
		// refuted: feedback moved since the compile, so the code goes at once
		// rather than after a count of refutations.
		before := deopts()
		poll(t, func() bool {
			call(other, 1)
			return deopts() > before
		})
		for range 16 {
			call(other, 1)
		}

		require.LessOrEqual(t, deopts()-before, float64(2))
		require.NoError(t, errors.Join(errs...))
		require.Equal(t, types.I32(0), got)
	})

	t.Run("pooled interpreters entering and invalidating shared code concurrently match threaded", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		const calls = 200
		const rounds = 300
		prog := applyGlobalProgram(t, calls)

		var wantInc, wantDec int32
		for i := int32(0); i < calls; i++ {
			wantInc += i + 1
			wantDec += i - 1
		}

		p, err := interp.NewPool(prog, 2, interp.WithThreshold(1))
		require.NoError(t, err)
		defer p.Close()

		// a always calls inc and b always dec, through one dynamic CALL site:
		// each refutes and invalidates code the other may be running.
		a, err := p.Get(context.Background())
		require.NoError(t, err)
		b, err := p.Get(context.Background())
		require.NoError(t, err)

		var got [2][]types.Value
		var errs [2]error
		var wg sync.WaitGroup
		for k, vm := range []*interp.Interpreter{a, b} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for range rounds {
					if errs[k] = vm.SetGlobal(1, types.BoxI32(int32(k))); errs[k] != nil {
						return
					}
					if errs[k] = vm.Run(context.Background()); errs[k] != nil {
						return
					}
					var v types.Value
					if v, errs[k] = vm.Pop(); errs[k] != nil {
						return
					}
					got[k] = append(got[k], v)
					vm.Reset()
				}
			}()
		}
		wg.Wait()

		require.NoError(t, errs[0])
		require.NoError(t, errs[1])
		for round := range rounds {
			require.Equal(t, types.I32(wantInc), got[0][round], "round %d", round)
			require.Equal(t, types.I32(wantDec), got[1][round], "round %d", round)
		}

		p.Put(a)
		p.Put(b)
	})

	t.Run("a pooled interpreter promotes code another interpreter drained", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		b := instr.NewBuilder()
		b.Emit(instr.I32_CONST, 1).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithConstants(sumFunction(t)))

		profiler := prof.New()
		p, err := interp.NewPool(prog, 2, interp.WithThreshold(1), interp.WithProfiler(profiler))
		require.NoError(t, err)
		defer p.Close()
		compiles := func(tier string) float64 {
			v, _ := profiler.Metric("vm_jit_compiles_total", prof.Label{Key: "tier", Value: tier}, prof.Label{Key: "outcome", Value: "ok"})
			return v
		}
		call := func(vm *interp.Interpreter) error {
			defer vm.Reset()
			if err := vm.Run(context.Background()); err != nil {
				return err
			}
			_, err := vm.Pop()
			vm.Flush()
			return err
		}

		// first alone drains the Baseline compile, calling too rarely to promote it.
		first, err := p.Get(context.Background())
		require.NoError(t, err)
		poll(t, func() bool {
			err = call(first)
			return err != nil || compiles("baseline") == 1
		})
		require.NoError(t, err)

		// second never drains a Baseline job; its own calls must promote it.
		second, err := p.Get(context.Background())
		require.NoError(t, err)
		poll(t, func() bool {
			err = call(second)
			return err != nil || compiles("optimized") >= 1
		})
		require.NoError(t, err)

		p.Put(first)
		p.Put(second)
	})

	t.Run("pooled interpreters alternating Runs publish code after about threshold total entries", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		// Loop-free module code: its only OSR header is ip 0, entry header
		// threshold max(n, 2), cadence 1 (Entries table).
		b := instr.NewBuilder()
		big, done := b.Label(), b.Label()
		b.Emit(instr.I32_CONST, 7).Emit(instr.LOCAL_SET, 0)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 5).Emit(instr.I32_GT_S).BrIf(big)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 2).Emit(instr.I32_MUL).Br(done)
		b.Bind(big).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 3).Emit(instr.I32_MUL)
		b.Bind(done)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.TypeI32()))

		const threshold = 64
		profiler := prof.New()
		p, err := interp.NewPool(prog, 2, interp.WithThreshold(threshold), interp.WithQueue(0), interp.WithProfiler(profiler))
		require.NoError(t, err)
		defer p.Close()

		a, err := p.Get(context.Background())
		require.NoError(t, err)
		b2, err := p.Get(context.Background())
		require.NoError(t, err)

		run := func(vm *interp.Interpreter) error {
			if err := vm.Run(context.Background()); err != nil {
				return err
			}
			_, err := vm.Pop()
			vm.Reset()
			vm.Flush()
			return err
		}

		var runs int
		var runErr error
		var entries float64
		poll(t, func() bool {
			vm := a
			if runs%2 == 1 {
				vm = b2
			}
			runErr = run(vm)
			runs++
			if runErr != nil {
				return true
			}
			entries, _ = profiler.Metric("vm_jit_entries_total", prof.Label{Key: "tier", Value: "optimized"})
			return entries > 0
		})
		require.NoError(t, runErr)
		require.Greater(t, entries, float64(0))
		// A single, unshared interpreter would need threshold Runs of its
		// own; two alternating interpreters would need about 2x threshold
		// total without pool-wide aggregation. Pool-wide aggregation submits
		// at about threshold total; the rest is strict alternation (only the
		// interpreter whose turn crosses the total submits, then drains and
		// enters on its later turns); the compile adds no Run, running where
		// it is requested (WithQueue(0)). Half a threshold of slack still
		// separates the two well short of 2x.
		require.LessOrEqual(t, runs, threshold+threshold/2)

		p.Put(a)
		p.Put(b2)
	})

	t.Run("a pooled interpreter does not compile again what failed for another", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		// The loop header holds a wide i64 operand, which no OSR compile takes.
		b := instr.NewBuilder()
		header := b.Label()
		b.Emit(instr.I64_CONST, 1<<60)
		b.Emit(instr.I32_CONST, 1000).Emit(instr.LOCAL_SET, 0)
		b.Bind(header)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB).Emit(instr.LOCAL_TEE, 0).BrIf(header)
		code, err := b.Assemble()
		require.NoError(t, err)
		profiler := prof.New()
		p, err := interp.NewPool(program.New(code, program.WithLocals(types.TypeI32())), 2,
			interp.WithThreshold(1), interp.WithQueue(0), interp.WithProfiler(profiler))
		require.NoError(t, err)
		defer p.Close()
		unsupported := func(vm *interp.Interpreter) float64 {
			for range 2 {
				require.NoError(t, vm.Run(context.Background()))
				vm.Reset()
				vm.Flush()
			}
			v, _ := profiler.Metric("vm_jit_compiles_total", prof.Label{Key: "tier", Value: "optimized"}, prof.Label{Key: "outcome", Value: "unsupported"})
			return v
		}
		first, err := p.Get(context.Background())
		require.NoError(t, err)
		second, err := p.Get(context.Background())
		require.NoError(t, err)

		failed := unsupported(first)

		require.Positive(t, failed)
		require.Equal(t, failed, unsupported(second))
		p.Put(first)
		p.Put(second)
	})
	t.Run("a pooled interpreter does not compile again what another invalidated for good", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		// ARRAY_NEW is never served natively, so f's Baseline code exits on
		// every iteration until its ledger refuses it, with no profile moved.
		b := instr.NewBuilder()
		header, done := b.Label(), b.Label()
		b.Bind(header)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 100).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 2).Emit(instr.I32_CONST, 2).Emit(instr.ARRAY_NEW, 0).Emit(instr.DROP)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(header)
		b.Bind(done).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
		body, err := b.Assemble()
		require.NoError(t, err)
		f := &types.Function{
			Typ:    &types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			Locals: []types.Type{types.TypeI32()},
			Code:   instr.Marshal(body),
		}
		prog := program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
			program.WithTypes(types.TypeI32Array()), program.WithConstants(f))
		profiler := prof.New()
		p, err := interp.NewPool(prog, 2, interp.WithThreshold(1), interp.WithQueue(0), interp.WithProfiler(profiler))
		require.NoError(t, err)
		defer p.Close()
		first, err := p.Get(context.Background())
		require.NoError(t, err)
		defer p.Put(first)
		second, err := p.Get(context.Background())
		require.NoError(t, err)
		defer p.Put(second)
		// settle runs vm until 200 runs in a row take no bridge and compile
		// nothing.
		settle := func(vm *interp.Interpreter) {
			var bridges, compiled float64
			streak(t, 200, func() bool {
				_, err := cycle(vm)
				require.NoError(t, err)
				vm.Flush()
				settled := exitsOf(profiler)["bridge"] == bridges && compiles(profiler) == compiled
				bridges, compiled = exitsOf(profiler)["bridge"], compiles(profiler)
				return settled
			})
		}
		baseline := func() float64 {
			v, _ := profiler.Metric("vm_jit_compiles_total", prof.Label{Key: "tier", Value: "baseline"}, prof.Label{Key: "outcome", Value: "ok"})
			return v
		}
		settle(first)
		compiled := baseline()
		require.Positive(t, compiled)
		require.Positive(t, exitsOf(profiler)["bridge"])

		settle(second)

		require.Equal(t, compiled, baseline())
	})

}

func TestPool_Put(t *testing.T) {
	t.Run("returns interpreter to idle after resetting state", func(t *testing.T) {
		prog := program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1)})
		p, err := interp.NewPool(prog, 1)
		require.NoError(t, err)
		defer p.Close()

		i, err := p.Get(context.Background())
		require.NoError(t, err)
		require.NoError(t, i.Run(context.Background()))
		require.Equal(t, 1, i.Len())

		p.Put(i)

		i2, err := p.Get(context.Background())
		require.NoError(t, err)
		require.Same(t, i, i2)
		require.Equal(t, 0, i2.Len())
	})

	t.Run("nil is a no-op", func(t *testing.T) {
		p, err := interp.NewPool(program.New([]instr.Instruction{instr.MustNew(instr.NOP)}), 1)
		require.NoError(t, err)
		defer p.Close()
		p.Put(nil)
	})
}

func TestPool_Close(t *testing.T) {
	t.Run("releases idle interpreters and is idempotent", func(t *testing.T) {
		prog := program.New([]instr.Instruction{instr.MustNew(instr.NOP)})
		p, err := interp.NewPool(prog, 1)
		require.NoError(t, err)

		i, err := p.Get(context.Background())
		require.NoError(t, err)
		p.Put(i)

		require.NoError(t, p.Close())
		require.NoError(t, p.Close())
	})

	t.Run("closes an outstanding interpreter when returned", func(t *testing.T) {
		p, err := interp.NewPool(program.New(nil), 1)
		require.NoError(t, err)
		vm, err := p.Get(context.Background())
		require.NoError(t, err)
		resource := &trackedValue{}
		_, err = vm.Alloc(resource)
		require.NoError(t, err)

		require.NoError(t, p.Close())
		require.Zero(t, resource.closed)

		p.Put(vm)
		require.Equal(t, 1, resource.closed)
	})
}

func BenchmarkPool_Get(b *testing.B) {
	b.Run("Uncontended", func(b *testing.B) {
		pool, err := interp.NewPool(program.New(nil), 1)
		require.NoError(b, err)
		defer pool.Close()
		vm, err := pool.Get(context.Background())
		require.NoError(b, err)
		pool.Put(vm)

		var elapsed time.Duration
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			start := time.Now()
			vm, err = pool.Get(context.Background())
			elapsed += time.Since(start)
			require.NoError(b, err)
			pool.Put(vm)
		}
		b.ReportMetric(float64(elapsed.Nanoseconds())/float64(b.N), "ns/op")
	})

	b.Run("Miss", func(b *testing.B) {
		var vm *interp.Interpreter
		var elapsed time.Duration
		var bytes, allocs uint64
		var sampled bool
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			pool, err := interp.NewPool(program.New(nil), 1)
			require.NoError(b, err)
			var before runtime.MemStats
			if !sampled {
				runtime.ReadMemStats(&before)
			}
			start := time.Now()
			vm, err = pool.Get(context.Background())
			elapsed += time.Since(start)
			if !sampled {
				var after runtime.MemStats
				runtime.ReadMemStats(&after)
				bytes = after.TotalAlloc - before.TotalAlloc
				allocs = after.Mallocs - before.Mallocs
				sampled = true
			}
			require.NoError(b, err)
			pool.Put(vm)
			require.NoError(b, pool.Close())
		}
		b.ReportMetric(float64(elapsed.Nanoseconds())/float64(b.N), "ns/op")
		b.ReportMetric(float64(bytes), "B/op")
		b.ReportMetric(float64(allocs), "allocs/op")
	})

	b.Run("ParallelRoundTrip", func(b *testing.B) {
		pool, err := interp.NewPool(program.New(nil), runtime.GOMAXPROCS(0))
		require.NoError(b, err)
		defer pool.Close()
		var failed atomic.Bool
		b.ReportAllocs()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				vm, err := pool.Get(context.Background())
				if err != nil {
					failed.Store(true)
					continue
				}
				pool.Put(vm)
			}
		})
		require.False(b, failed.Load())
	})
}

func BenchmarkPool_Put(b *testing.B) {
	b.Run("Uncontended", func(b *testing.B) {
		pool, err := interp.NewPool(program.New(nil), 1)
		require.NoError(b, err)
		defer pool.Close()
		vm, err := pool.Get(context.Background())
		require.NoError(b, err)

		var elapsed time.Duration
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			start := time.Now()
			pool.Put(vm)
			elapsed += time.Since(start)
			vm, err = pool.Get(context.Background())
			require.NoError(b, err)
		}
		b.ReportMetric(float64(elapsed.Nanoseconds())/float64(b.N), "ns/op")
		pool.Put(vm)
	})
}

// applyGlobalProgram reads global 1 (the caller's selector: 0 for inc, 1 for
// dec) once, stores the matching constant-pool address into global 0, then
// calls apply(i, global 0) calls times through the same dynamic CALL site,
// the callee read fresh from global 0 on every call. Constants are [apply,
// inc, dec]. Module locals [0] the counter and [1] the running sum, left on
// the stack. The constant-pool address survives Reset, unlike a heap Alloc,
// so repeated rounds observe the same callee address for the same selector.
func applyGlobalProgram(t *testing.T, calls int) *program.Program {
	t.Helper()
	b := instr.NewBuilder()
	useDec, selected := b.Label(), b.Label()
	b.Emit(instr.GLOBAL_GET, 1).BrIf(useDec)
	b.Emit(instr.CONST_GET, 1)
	b.Br(selected)
	b.Bind(useDec).Emit(instr.CONST_GET, 2)
	b.Bind(selected).Emit(instr.GLOBAL_SET, 0)

	loop, done := b.Label(), b.Label()
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(calls)).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.GLOBAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32()), program.WithGlobals(types.TypeAny(), types.TypeI32()),
		program.WithConstants(applyFunction(), incFunction(), decFunction()))
}

func TestPool_Size(t *testing.T) {
	for _, tc := range []struct {
		name       string
		size, want int
	}{
		{"reports the size", 3, 3},
		{"normalizes a non-positive size", 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := interp.NewPool(program.New(nil), tc.size)
			require.NoError(t, err)
			defer p.Close()

			require.Equal(t, tc.want, p.Size())
		})
	}
}
