package interp_test

import (
	"context"
	"errors"
	"testing"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

// hostCounter carries unexported state next to an exported field, so a copy of
// it cannot reproduce the whole value and the codec exposes a live view.
type hostCounter struct {
	Count  int32
	offset int32
}

func TestNewHostFunction(t *testing.T) {
	ask := &types.Tag{Name: "ask", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}}
	// asking suspends its call with ask over 5.
	asking := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeI32()}},
		func(_ *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
			results[0] = types.BoxI32(5)
			return 1, ask, nil
		})
	// caller adds one to what asking's call returns.
	caller := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(
		instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)).MustBuild()

	t.Run("suspends the call with the tag it returns and returns what the resume delivers", func(t *testing.T) {
		for _, threshold := range []int{-1, 1} {
			vm := interp.MustNew(program.New(nil, program.WithTags(ask), program.WithConstants(asking, caller)), interp.WithThreshold(threshold))
			for _, tt := range []struct {
				slot int
				want int32
			}{{slot: 0, want: 41}, {slot: 1, want: 42}} {
				for range 3 {
					fn, err := vm.Const(tt.slot)
					require.NoError(t, err)
					results := make([]types.Boxed, 2)
					n, tag, err := vm.Invoke(context.Background(), fn, nil, results)
					require.NoError(t, err)
					require.Same(t, ask, tag)
					require.Equal(t, types.BoxI32(5), results[0])
					require.Equal(t, 2, n)

					n, tag, err = vm.Resume(context.Background(), results[1], []types.Boxed{types.BoxI32(41)}, results)
					require.NoError(t, err)
					require.Nil(t, tag)
					require.Equal(t, []types.Boxed{types.BoxI32(tt.want)}, results[:n])
				}
			}
			require.NoError(t, vm.Close())
		}
	})

	t.Run("suspends a tail call as its frame's caller would", func(t *testing.T) {
		tail := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.RETURN_CALL)).MustBuild()
		// outer calls tail and adds 100.
		outer := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL), instr.MustNew(instr.I32_CONST, 100), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)).MustBuild()
		vm := interp.MustNew(program.New(nil, program.WithTags(ask), program.WithConstants(asking, tail, outer)), interp.WithThreshold(-1))
		live := liveOf(vm)
		for _, tt := range []struct {
			slot int
			want int32
		}{{slot: 2, want: 141}, {slot: 1, want: 41}} {
			fn, err := vm.Const(tt.slot)
			require.NoError(t, err)
			results := make([]types.Boxed, 2)
			n, tag, err := vm.Invoke(context.Background(), fn, nil, results)
			require.NoError(t, err)
			require.Same(t, ask, tag)
			require.Equal(t, 2, n)

			n, tag, err = vm.Resume(context.Background(), results[1], []types.Boxed{types.BoxI32(41)}, results)
			require.NoError(t, err)
			require.Nil(t, tag)
			require.Equal(t, []types.Boxed{types.BoxI32(tt.want)}, results[:n], "from slot %d", tt.slot)
		}
		require.Equal(t, live, liveOf(vm))
		require.NoError(t, vm.Close())

	})

	t.Run("suspends a continuation's tail call past a RESUME without a clause, whose resume delivers the continuation's returns", func(t *testing.T) {
		tail := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.RETURN_CALL)).MustBuild()
		b := instr.NewBuilder()
		b.Emit(instr.CONST_GET, 1).Emit(instr.CONT_NEW).Resume(nil).Emit(instr.I32_CONST, 100).Emit(instr.I32_ADD).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		// outer resumes a continuation over tail without a clause and adds 100.
		outer := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(code...).MustBuild()
		for _, threshold := range []int{-1, 1} {
			vm := interp.MustNew(program.New(nil, program.WithTags(ask), program.WithConstants(asking, tail, outer)), interp.WithThreshold(threshold))
			live := liveOf(vm)
			fn, err := vm.Const(2)
			require.NoError(t, err)
			for range 3 {
				results := make([]types.Boxed, 2)
				n, tag, err := vm.Invoke(context.Background(), fn, nil, results)
				require.NoError(t, err, "threshold %d", threshold)
				require.Same(t, ask, tag)
				require.Equal(t, 2, n)

				n, tag, err = vm.Resume(context.Background(), results[1], []types.Boxed{types.BoxI32(41)}, results)
				require.NoError(t, err, "threshold %d", threshold)
				require.Nil(t, tag)
				require.Equal(t, []types.Boxed{types.BoxI32(141)}, results[:n], "threshold %d", threshold)
			}
			require.Equal(t, live, liveOf(vm), "threshold %d", threshold)
			require.NoError(t, vm.Close())
		}
	})

	t.Run("lets a tail caller catch a suspension of its tail call that does not fit the results", func(t *testing.T) {
		b := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}})
		begin, end, catch := b.Label(), b.Label(), b.Label()
		b.Bind(begin).Emit(instr.CONST_GET, 0).Emit(instr.RETURN_CALL)
		b.Bind(end).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		b.Bind(catch).Emit(instr.DROP).Emit(instr.I32_CONST, 9).Emit(instr.RETURN)
		b.Try(begin, end, catch, 0)
		vm := interp.MustNew(program.New(nil, program.WithTags(ask), program.WithConstants(asking, b.MustBuild())), interp.WithThreshold(-1))
		defer vm.Close()
		fn, err := vm.Const(1)
		require.NoError(t, err)

		results := make([]types.Boxed, 1)
		n, tag, err := vm.Invoke(context.Background(), fn, nil, results)
		require.NoError(t, err)
		require.Nil(t, tag)
		require.Equal(t, []types.Boxed{types.BoxI32(9)}, results[:n])
	})

	t.Run("runs once under CONT_NEW, a resume returning what it delivers", func(t *testing.T) {
		b := instr.NewBuilder()
		on, done := b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Resume([]uint64{0}, on).Br(done)
		b.Bind(on).Emit(instr.SWAP).Emit(instr.I32_CONST, 10).Emit(instr.I32_ADD).Emit(instr.SWAP).Resume([]uint64{0}, on).Br(done)
		b.Bind(done)
		code, err := b.Assemble()
		require.NoError(t, err)
		for _, threshold := range []int{-1, 1} {
			vm := interp.MustNew(program.New(code, program.WithTags(ask), program.WithConstants(asking)), interp.WithThreshold(threshold))
			live := liveOf(vm)
			for range 10 {
				require.NoError(t, vm.Run(context.Background()))
				v, err := vm.Pop()
				require.NoError(t, err)
				require.Equal(t, types.I32(15), v)
				vm.Reset()
			}
			require.Equal(t, live, liveOf(vm))
			require.NoError(t, vm.Close())
		}
	})

	t.Run("raises a suspension whose tag does not return the call's returns", func(t *testing.T) {
		other := &types.Tag{Name: "other", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		fn := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			func(_ *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				results[0] = types.BoxI32(5)
				return 1, other, nil
			})
		vm := interp.MustNew(program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
			program.WithTags(other), program.WithConstants(fn)))
		defer vm.Close()

		require.ErrorIs(t, vm.Run(context.Background()), interp.ErrTypeMismatch)
	})

	t.Run("raises a return count other than the returns and releases what it wrote", func(t *testing.T) {
		fn := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			func(vm *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				addr, err := vm.Alloc(types.I64(1 << 60))
				results[0] = types.BoxRef(addr)
				return 2, nil, err
			})
		vm := interp.MustNew(program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
			program.WithConstants(fn)))
		defer vm.Close()
		live := liveOf(vm)

		require.ErrorIs(t, vm.Run(context.Background()), interp.ErrTypeMismatch)
		require.Equal(t, live, liveOf(vm))
	})

	t.Run("releases each value of a wrong return count once when releasing one panics into a guest try", func(t *testing.T) {
		errClose := errors.New("close")
		var owned, closer int
		fn := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeAny(), types.TypeAny()}},
			func(vm *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				var err error
				if owned, err = vm.Alloc(types.String("owned")); err != nil {
					return 0, nil, err
				}
				if closer, err = vm.Alloc(&observerCloser{observe: func() { panic(errClose) }}); err != nil {
					return 0, nil, err
				}
				results[0], results[1] = types.BoxRef(owned), types.BoxRef(closer)
				return 3, nil, nil
			})
		b := instr.NewBuilder()
		start, end, catch, done := b.Label(), b.Label(), b.Label(), b.Label()
		b.Bind(start).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		b.Bind(end).Br(done)
		b.Bind(catch).Emit(instr.DROP)
		b.Bind(done)
		b.Try(start, end, catch, 0)
		code, err := b.Assemble()
		require.NoError(t, err)
		vm := interp.MustNew(program.New(code, program.WithConstants(fn), program.WithHandlers(b.Handlers()...)), interp.WithThreshold(-1))
		defer vm.Close()

		require.NoError(t, vm.Run(context.Background()))
		require.Zero(t, vm.Heap().Count(owned), "released once")
		require.Zero(t, vm.Heap().Count(closer), "released once")
	})

	t.Run("wraps the signature and callback", func(t *testing.T) {
		typ := &types.FunctionType{
			Params:  []types.Type{types.TypeI32()},
			Returns: []types.Type{types.TypeI32()}}
		fn := interp.NewHostFunction(typ, func(_ *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
			results[0] = types.BoxI32(params[0].I32() * 2)
			return 1, nil, nil
		})

		require.Same(t, typ, fn.Typ)
		got := make([]types.Boxed, 1)
		_, _, err := fn.Fn(nil, []types.Boxed{types.BoxI32(4)}, got)
		require.NoError(t, err)
		require.Equal(t, []types.Boxed{types.BoxI32(8)}, got)
	})

	t.Run("an error is caught by a guest try region or wrapped by Run", func(t *testing.T) {
		errHost := errors.New("host failure")
		fn := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			func(_ *interp.Interpreter, _, _ []types.Boxed) (int, *types.Tag, error) { return 0, nil, errHost })

		b := instr.NewBuilder()
		start, end, catch, done := b.Label(), b.Label(), b.Label(), b.Label()
		b.Bind(start).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		b.Bind(end).Br(done)
		b.Bind(catch).Emit(instr.ERROR_CODE)
		b.Bind(done)
		b.Try(start, end, catch, 0)
		code, err := b.Assemble()
		require.NoError(t, err)
		caught, err := interp.New(program.New(code, program.WithConstants(fn), program.WithHandlers(b.Handlers()...)))
		require.NoError(t, err)
		defer caught.Close()
		require.NoError(t, caught.Run(context.Background()))
		code32, err := caught.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(interp.TrapCodeHostError), code32)

		uncaught, err := interp.New(program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
			program.WithConstants(fn)))
		require.NoError(t, err)
		defer uncaught.Close()
		err = uncaught.Run(context.Background())
		var runtimeErr *interp.RuntimeError
		require.ErrorAs(t, err, &runtimeErr)
		require.ErrorIs(t, err, errHost)
	})

	t.Run("a result written before a param is read does not change the param", func(t *testing.T) {
		typ := &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32(), types.TypeI32()}}
		fn := interp.NewHostFunction(typ, func(_ *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
			results[0], results[1] = types.BoxI32(-1), types.BoxI32(-2)
			results[1] = types.BoxI32(params[0].I32() + 10)
			return 2, nil, nil
		})
		hostGet := instr.MustNew(instr.CONST_GET, 0)
		for _, tt := range []struct {
			name string
			code []instr.Instruction
		}{
			{"constant CALL", []instr.Instruction{instr.MustNew(instr.I32_CONST, 5), hostGet, instr.MustNew(instr.CALL)}},
			{"dynamic CALL", []instr.Instruction{
				hostGet, instr.MustNew(instr.LOCAL_SET, 0),
				instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CALL),
			}},
			{"RETURN_CALL", []instr.Instruction{instr.MustNew(instr.I32_CONST, 5), hostGet, instr.MustNew(instr.RETURN_CALL)}},
		} {
			for _, threshold := range []int{-1, 1} {
				i := interp.MustNew(program.New(tt.code, program.WithConstants(fn), program.WithLocals(types.TypeAny())), interp.WithThreshold(threshold))
				require.NoError(t, i.Run(context.Background()), tt.name)
				second, err := i.PopBoxed()
				require.NoError(t, err, tt.name)
				first, err := i.PopBoxed()
				require.NoError(t, err, tt.name)
				require.Equal(t, types.BoxI32(-1), first, tt.name)
				require.Equal(t, types.BoxI32(15), second, tt.name)
				require.NoError(t, i.Close(), tt.name)
			}
		}
	})

	t.Run("a result survives a nested VM call that calls the same host function", func(t *testing.T) {
		r := interp.NewRegistry()
		typ := &types.FunctionType{Params: []types.Type{types.TypeAny(), types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}
		host := interp.NewHostFunction(typ, func(vm *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
			results[0] = types.BoxI32(1000)
			var nested int32
			if depth := params[1].I32(); depth > 0 {
				var call func(int32) (int32, error)
				if err := r.Unmarshal(vm, params[0], &call); err != nil {
					return 0, nil, err
				}
				got, err := call(depth - 1)
				if err != nil {
					return 0, nil, err
				}
				nested = got
			}
			if results[0] != types.BoxI32(1000) {
				return 0, nil, errors.New("result overwritten by the nested call")
			}
			results[0] = types.BoxI32(1000 + nested)
			return 1, nil, nil
		})
		guest := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
			instr.MustNew(instr.RETURN)).MustBuild()
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
		}, program.WithConstants(guest, host))

		for _, threshold := range []int{-1, 1} {
			i := interp.MustNew(prog, interp.WithThreshold(threshold))
			require.NoError(t, i.Run(context.Background()))
			got, err := i.PopBoxed()
			require.NoError(t, err)
			require.Equal(t, types.BoxI32(3000), got)
			require.NoError(t, i.Close())
		}
	})

	t.Run("a result survives a value's Close that calls another host function", func(t *testing.T) {
		other := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			func(_ *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				results[0] = types.BoxI32(-9)
				return 1, nil, nil
			})
		host := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI32()}},
			func(_ *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				results[0] = types.BoxI32(55)
				return 1, nil, nil
			})
		var closer *sinkCloser
		produce := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeAny()}},
			func(vm *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				addr, err := vm.Alloc(closer)
				results[0] = types.BoxRef(addr)
				return 1, nil, err
			})
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
		}, program.WithConstants(produce, host))

		i := interp.MustNew(prog, interp.WithThreshold(-1))
		defer i.Close()
		closer = &sinkCloser{sink: func(string) error {
			_, _, err := other.Fn(i, nil, make([]types.Boxed, 1))
			return err
		}}

		require.NoError(t, i.Run(context.Background()))
		got, err := i.PopBoxed()
		require.NoError(t, err)
		require.Equal(t, types.BoxI32(55), got)
		require.Equal(t, 1, closer.calls)
		require.NoError(t, closer.err)
	})

	t.Run("a failed call leaves no reference behind", func(t *testing.T) {
		errHost := errors.New("host failure")
		var addr int
		fn := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeAny()}},
			func(vm *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				var err error
				if addr, err = vm.Alloc(types.String("owned")); err != nil {
					return 0, nil, err
				}
				results[0] = types.BoxRef(addr)
				if err := vm.Release(addr); err != nil {
					return 0, nil, err
				}
				return 0, nil, errHost
			})
		b := instr.NewBuilder()
		start, end, catch, done := b.Label(), b.Label(), b.Label(), b.Label()
		b.Bind(start).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		b.Bind(end).Br(done)
		b.Bind(catch).Emit(instr.ERROR_CODE)
		b.Bind(done)
		b.Try(start, end, catch, 0)
		code, err := b.Assemble()
		require.NoError(t, err)

		i := interp.MustNew(program.New(code, program.WithConstants(fn), program.WithHandlers(b.Handlers()...)), interp.WithThreshold(-1))
		defer i.Close()
		before := liveRefs(i)
		require.NoError(t, i.Run(context.Background()))
		got, err := i.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(interp.TrapCodeHostError), got)
		require.Equal(t, before, liveRefs(i))
		_, err = i.RefCount(addr)
		require.ErrorIs(t, err, interp.ErrSegmentationFault)
	})

	t.Run("a param returned as a result and then a panic caught by a guest try releases each reference once", func(t *testing.T) {
		var addr int
		produce := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeAny()}},
			func(vm *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				var err error
				addr, err = vm.Alloc(types.String("owned"))
				results[0] = types.BoxRef(addr)
				return 1, nil, err
			})
		pass := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeAny()}},
			func(vm *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
				if _, err := vm.Retain(params[0].Ref()); err != nil {
					return 0, nil, err
				}
				results[0] = params[0]
				panic(errors.New("boom"))
			})
		b := instr.NewBuilder()
		start, end, catch, done := b.Label(), b.Label(), b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.LOCAL_SET, 0)
		b.Bind(start).Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 1).Emit(instr.CALL)
		b.Bind(end).Br(done)
		b.Bind(catch).Emit(instr.ERROR_CODE)
		b.Bind(done)
		b.Try(start, end, catch, 1)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithConstants(produce, pass), program.WithLocals(types.TypeAny()), program.WithHandlers(b.Handlers()...))

		for _, threshold := range []int{-1, 1} {
			i := interp.MustNew(prog, interp.WithThreshold(threshold))
			require.NoError(t, i.Run(context.Background()))
			got, err := i.Pop()
			require.NoError(t, err)
			require.Equal(t, types.I32(interp.TrapCodeHostError), got)
			count, err := i.RefCount(addr)
			require.NoError(t, err)
			require.Equal(t, 1, count)
			require.NoError(t, i.Close())
		}
	})

	t.Run("the same reference passed twice and returned once is released once per argument", func(t *testing.T) {
		var addr int
		produce := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeAny()}},
			func(vm *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				var err error
				addr, err = vm.Alloc(types.String("owned"))
				results[0] = types.BoxRef(addr)
				return 1, nil, err
			})
		pass := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeAny(), types.TypeAny()}, Returns: []types.Type{types.TypeAny()}},
			func(vm *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
				if _, err := vm.Retain(params[0].Ref()); err != nil {
					return 0, nil, err
				}
				results[0] = params[0]
				return 1, nil, nil
			})
		code := []instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
			instr.MustNew(instr.DROP),
		}
		prog := program.New(code, program.WithConstants(produce, pass), program.WithLocals(types.TypeAny()))

		for _, threshold := range []int{-1, 1} {
			i := interp.MustNew(prog, interp.WithThreshold(threshold))
			require.NoError(t, i.Run(context.Background()))
			count, err := i.RefCount(addr)
			require.NoError(t, err)
			require.Equal(t, 1, count)
			require.NoError(t, i.Close())
		}
	})

	t.Run("a call whose results do not fit above the arguments overflows the stack", func(t *testing.T) {
		fn := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32(), types.TypeI32()}},
			func(_ *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				results[0], results[1] = types.BoxI32(1), types.BoxI32(2)
				return 2, nil, nil
			})
		prog := program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
			program.WithConstants(fn))

		i := interp.MustNew(prog, interp.WithThreshold(-1), interp.WithStack(2))
		defer i.Close()
		require.ErrorIs(t, i.Run(context.Background()), interp.ErrStackOverflow)
	})

	t.Run("a loop of host calls allocates independently of its length", func(t *testing.T) {
		if testing.CoverMode() != "" {
			t.Skip("instrumentation changes allocation counts")
		}
		fn := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			func(_ *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				results[0] = types.BoxI32(1)
				return 1, nil, nil
			})
		allocs := func(n int) float64 {
			i := interp.MustNew(hostLoop(t, n, func(*instr.Builder) {}, fn), interp.WithThreshold(-1))
			defer i.Close()
			return testing.AllocsPerRun(10, func() {
				i.Reset()
				require.NoError(t, i.Run(context.Background()))
			})
		}
		require.Equal(t, allocs(8), allocs(512))
	})
}

func TestHostStruct_Field(t *testing.T) {
	t.Run("reads through to the Go value", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		src := &hostCounter{Count: 7}

		value, err := r.Marshal(i, src)
		require.NoError(t, err)
		host := value.(*interp.HostStruct)

		got, err := host.Field(i, 0)
		require.NoError(t, err)
		require.Equal(t, types.BoxI32(7), got)

		// A copy would have frozen the 7. A view reports what the Go value
		// holds now, which is the whole point of holding one.
		src.Count = 9
		got, err = host.Field(i, 0)
		require.NoError(t, err)
		require.Equal(t, types.BoxI32(9), got)
	})

	t.Run("reading an index outside the layout faults", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()

		value, err := r.Marshal(i, &hostCounter{})
		require.NoError(t, err)
		host := value.(*interp.HostStruct)

		_, err = host.Field(i, 1)
		require.ErrorIs(t, err, interp.ErrSegmentationFault)
		_, err = host.Field(i, -1)
		require.ErrorIs(t, err, interp.ErrSegmentationFault)
	})

	t.Run("reads a field in the form its Go type says", func(t *testing.T) {
		type pair struct{ A int32 }
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		r := interp.NewRegistry()
		before := counts(i)
		var got []bool

		for _, src := range []any{&struct{ X pair }{pair{1}}, &struct{ X [1]int32 }{[1]int32{1}}, &struct{ X any }{pair{1}}, &struct{ X *pair }{&pair{1}}} {
			value, err := r.Marshal(i, src)
			require.NoError(t, err)
			word, err := value.(*interp.HostStruct).Field(i, 0)
			require.NoError(t, err)
			got = append(got, word.ByValue())
			i.Heap().Release(word)
		}

		require.Equal(t, []bool{true, true, true, false}, got)
		require.Equal(t, before, counts(i))
	})
}

func TestHostStruct_SetField(t *testing.T) {
	t.Run("writes through to the Go value", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		src := &hostCounter{}

		value, err := r.Marshal(i, src)
		require.NoError(t, err)
		host := value.(*interp.HostStruct)

		require.NoError(t, host.SetField(i, 0, types.BoxI32(5)))
		require.Equal(t, int32(5), src.Count)

		// The write reached the Go value, so a method reading private state
		// alongside it agrees with what the guest just wrote.
		require.Equal(t, int32(5), src.Bump(0))
	})

	t.Run("writing an index outside the layout faults", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()

		value, err := r.Marshal(i, &hostCounter{})
		require.NoError(t, err)

		require.ErrorIs(t, value.(*interp.HostStruct).SetField(i, 1, types.BoxI32(5)), interp.ErrSegmentationFault)
	})

	t.Run("leaves what it is passed to the caller", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()

		value, err := r.Marshal(i, &struct{ Name string }{})
		require.NoError(t, err)
		word := hold(t, i, "x")

		require.NoError(t, value.(*interp.HostStruct).SetField(i, 0, word))
		requireHeld(t, i, word)
	})
}

func TestHostArray_Len(t *testing.T) {
	i := interp.MustNew(program.New(nil))
	r := interp.NewRegistry()
	defer i.Close()
	src := []int32{1, 2}

	value, err := r.Marshal(i, &src)
	require.NoError(t, err)
	host := value.(*interp.HostArray)
	require.Equal(t, 2, host.Len())

	// A copy would have frozen the length the slice had at marshal time.
	src = append(src, 3)
	require.Equal(t, 3, host.Len())
}

func TestHostArray_Delete(t *testing.T) {
	t.Run("removes the element and shortens the Go slice", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		src := []int32{1, 2, 3}

		value, err := r.Marshal(i, &src)
		require.NoError(t, err)

		require.NoError(t, value.(*interp.HostArray).Delete(1))
		require.Equal(t, []int32{1, 3}, src)
	})

	t.Run("an index outside the length faults", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		src := []int32{1}

		value, err := r.Marshal(i, &src)
		require.NoError(t, err)

		err = value.(*interp.HostArray).Delete(1)
		require.ErrorIs(t, err, interp.ErrIndexOutOfRange)
	})

	t.Run("a Go array cannot shrink", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		src := [1]int32{1}

		value, err := r.Marshal(i, &src)
		require.NoError(t, err)

		err = value.(*interp.HostArray).Delete(0)
		require.ErrorIs(t, err, interp.ErrUnsupportedMarshalType)
	})
}

func TestHostArray_Index(t *testing.T) {
	t.Run("reads through to the Go value", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		src := []int32{7}

		value, err := r.Marshal(i, src)
		require.NoError(t, err)
		host := value.(*interp.HostArray)

		got, err := host.Index(i, 0)
		require.NoError(t, err)
		require.Equal(t, types.BoxI32(7), got)

		src[0] = 9
		got, err = host.Index(i, 0)
		require.NoError(t, err)
		require.Equal(t, types.BoxI32(9), got)
	})

	t.Run("array.iter walks the view as the Go slice stands", func(t *testing.T) {
		tag := &types.Tag{Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		b := instr.NewBuilder()
		loop, next, done := b.Label(), b.Label(), b.Label()
		b.Emit(instr.GLOBAL_GET, 0).Emit(instr.ARRAY_ITER, 0).Emit(instr.LOCAL_SET, 0)
		b.Bind(loop).Emit(instr.LOCAL_GET, 0).Resume([]uint64{0}, next).Br(done)
		b.Bind(next).Emit(instr.LOCAL_SET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 1)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithTags(tag), program.WithGlobals(types.NewArrayType(types.TypeI32())),
			program.WithLocals(types.NewContinuationType(&types.FunctionType{}), types.TypeI32()))
		i := interp.MustNew(prog, interp.WithThreshold(-1))
		defer i.Close()

		value, err := interp.NewRegistry().Marshal(i, []int32{1, 2, 3})
		require.NoError(t, err)
		addr, err := i.Alloc(value)
		require.NoError(t, err)
		require.NoError(t, i.SetGlobal(0, types.BoxRef(addr)))
		require.NoError(t, i.Run(context.Background()))
		got, err := i.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(6), got)
		i.Reset()
		require.Zero(t, liveOf(i), "the view and the walker are released")
	})

	t.Run("reading an index outside the length faults", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()

		value, err := r.Marshal(i, []int32{7})
		require.NoError(t, err)
		host := value.(*interp.HostArray)

		_, err = host.Index(i, 1)
		require.ErrorIs(t, err, interp.ErrIndexOutOfRange)
		_, err = host.Index(i, -1)
		require.ErrorIs(t, err, interp.ErrIndexOutOfRange)
	})

	t.Run("reads an element in the form its Go type says", func(t *testing.T) {
		type pair struct{ A int32 }
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		r := interp.NewRegistry()
		before := counts(i)
		var got []bool

		for _, src := range []any{[]pair{{A: 1}}, [][1]int32{{1}}, []any{pair{A: 1}}, []*pair{{A: 1}}} {
			value, err := r.Marshal(i, src)
			require.NoError(t, err)
			word, err := value.(*interp.HostArray).Index(i, 0)
			require.NoError(t, err)
			got = append(got, word.ByValue())
			i.Heap().Release(word)
		}

		require.Equal(t, []bool{true, true, true, false}, got)
		require.Equal(t, before, counts(i))
	})
}

func TestHostArray_SetIndex(t *testing.T) {
	t.Run("writes through to the Go value", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		src := []int32{0}

		value, err := r.Marshal(i, src)
		require.NoError(t, err)

		require.NoError(t, value.(*interp.HostArray).SetIndex(i, 0, types.BoxI32(5)))
		require.Equal(t, []int32{5}, src)
	})

	t.Run("writing an index outside the length faults", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()

		value, err := r.Marshal(i, []int32{0})
		require.NoError(t, err)

		require.ErrorIs(t, value.(*interp.HostArray).SetIndex(i, 1, types.BoxI32(5)), interp.ErrIndexOutOfRange)
	})

	t.Run("leaves what it is passed to the caller", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()

		value, err := r.Marshal(i, []string{""})
		require.NoError(t, err)
		word := hold(t, i, "x")

		require.NoError(t, value.(*interp.HostArray).SetIndex(i, 0, word))
		requireHeld(t, i, word)
	})
}

func TestHostArray_Fill(t *testing.T) {
	t.Run("writes every slot of the range", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		src := []int32{0, 0, 0}

		value, err := r.Marshal(i, src)
		require.NoError(t, err)

		require.NoError(t, value.(*interp.HostArray).Fill(i, types.BoxI32(5), 1, 2))
		require.Equal(t, []int32{0, 5, 5}, src)
	})

	t.Run("a range outside the length faults", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()

		value, err := r.Marshal(i, []int32{0})
		require.NoError(t, err)

		require.ErrorIs(t, value.(*interp.HostArray).Fill(i, types.BoxI32(5), 0, 2), interp.ErrIndexOutOfRange)
	})

	t.Run("leaves what it is passed to the caller", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()

		value, err := r.Marshal(i, []string{"", ""})
		require.NoError(t, err)
		word := hold(t, i, "x")

		require.NoError(t, value.(*interp.HostArray).Fill(i, word, 0, 2))
		requireHeld(t, i, word)
	})
}

func TestHostArray_Append(t *testing.T) {
	t.Run("growth reaches the Go slice", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		src := []int32{1}

		value, err := r.Marshal(i, &src)
		require.NoError(t, err)

		// The view addresses the slice variable, so the Go side sees the growth
		// even though append moved the elements somewhere else.
		require.NoError(t, value.(*interp.HostArray).Append(i, types.BoxI32(2), types.BoxI32(3)))
		require.Equal(t, []int32{1, 2, 3}, src)
	})

	t.Run("a Go array cannot grow", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		src := [1]int32{1}

		value, err := r.Marshal(i, &src)
		require.NoError(t, err)

		err = value.(*interp.HostArray).Append(i, types.BoxI32(2))
		require.ErrorIs(t, err, interp.ErrUnsupportedMarshalType)
	})

	t.Run("leaves what it is passed to the caller", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()

		value, err := r.Marshal(i, &[]string{})
		require.NoError(t, err)
		word := hold(t, i, "x")

		require.NoError(t, value.(*interp.HostArray).Append(i, word, word))
		requireHeld(t, i, word)
	})
}

func TestHostMap_Len(t *testing.T) {
	i := interp.MustNew(program.New(nil))
	r := interp.NewRegistry()
	defer i.Close()
	src := map[int32]int32{1: 7}

	value, err := r.Marshal(i, src)
	require.NoError(t, err)
	host := value.(*interp.HostMap)
	require.Equal(t, 1, host.Len())

	src[2] = 8
	require.Equal(t, 2, host.Len())
}

func TestHostMap_Load(t *testing.T) {
	t.Run("reads through to the Go value", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		src := map[int32]int32{1: 7}

		value, err := r.Marshal(i, src)
		require.NoError(t, err)
		host := value.(*interp.HostMap)

		got, ok, err := host.Load(i, types.BoxI32(1))
		require.NoError(t, err)
		require.True(t, ok)
		require.Equal(t, types.BoxI32(7), got)

		src[1] = 9
		got, ok, err = host.Load(i, types.BoxI32(1))
		require.NoError(t, err)
		require.True(t, ok)
		require.Equal(t, types.BoxI32(9), got)
	})

	t.Run("a missing key is not loaded", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()

		value, err := r.Marshal(i, map[int32]int32{})
		require.NoError(t, err)

		got, ok, err := value.(*interp.HostMap).Load(i, types.BoxI32(1))
		require.NoError(t, err)
		require.False(t, ok)
		require.Zero(t, got)
	})

	t.Run("a dynamic key finds what the Go side stored", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()

		// A dynamic key has no Go type of its own, so it decodes to the one the
		// VM's own key normalization names for its kind.
		value, err := r.Marshal(i, map[any]int32{int32(1): 7})
		require.NoError(t, err)

		got, ok, err := value.(*interp.HostMap).Load(i, types.BoxI32(1))
		require.NoError(t, err)
		require.True(t, ok)
		require.Equal(t, types.BoxI32(7), got)
	})

	t.Run("leaves what it is passed to the caller", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()

		value, err := r.Marshal(i, map[string]string{"k": "v"})
		require.NoError(t, err)
		key, missing := hold(t, i, "k"), hold(t, i, "absent")

		_, _, err = value.(*interp.HostMap).Load(i, key)
		require.NoError(t, err)
		requireHeld(t, i, key)
		_, _, err = value.(*interp.HostMap).Load(i, missing)
		require.NoError(t, err)
		requireHeld(t, i, missing)
	})

	t.Run("reads an element in the form its Go type says", func(t *testing.T) {
		type pair struct{ A int32 }
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		r := interp.NewRegistry()
		before := counts(i)
		var got []bool

		for _, src := range []any{map[int32]pair{1: {A: 1}}, map[int32][1]int32{1: {1}}, map[int32]any{1: pair{A: 1}}, map[int32]*pair{1: {A: 1}}} {
			value, err := r.Marshal(i, src)
			require.NoError(t, err)
			word, ok, err := value.(*interp.HostMap).Load(i, types.BoxI32(1))
			require.True(t, ok)
			require.NoError(t, err)
			got = append(got, word.ByValue())
			i.Heap().Release(word)
		}

		require.Equal(t, []bool{true, true, true, false}, got)
		require.Equal(t, before, counts(i))
	})
}

func TestHostMap_Store(t *testing.T) {
	t.Run("a pointer is no key of a map whose keys are copied", func(t *testing.T) {
		type pair struct{ A int32 }
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		src := map[pair]int32{{A: 1}: 7}
		view, err := interp.NewRegistry().Marshal(i, src)
		require.NoError(t, err)
		host := view.(*interp.HostMap)
		addr, err := i.Alloc(types.NewStruct(i.Heap(), host.Type().(*types.MapType).Key.(*types.StructType), types.BoxI32(1)))
		require.NoError(t, err)
		pointer := types.BoxRef(addr)

		require.ErrorIs(t, host.Store(i, pointer, types.BoxI32(8)), interp.ErrTypeMismatch)
		require.NoError(t, host.Delete(i, pointer))
		_, found, err := host.Load(i, pointer)
		require.NoError(t, err)
		require.False(t, found)
		require.Equal(t, map[pair]int32{{A: 1}: 7}, src)
		_, _, err = host.Load(i, types.BoxRef(99))
		require.ErrorIs(t, err, interp.ErrSegmentationFault)

		require.NoError(t, host.Store(i, pointer.ToValue(), types.BoxI32(8)))
		require.Equal(t, map[pair]int32{{A: 1}: 8}, src)
		require.NoError(t, host.Delete(i, pointer.ToValue()))
		require.Empty(t, src)
	})

	t.Run("writes through to the Go value", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		src := map[int32]int32{}

		value, err := r.Marshal(i, src)
		require.NoError(t, err)

		require.NoError(t, value.(*interp.HostMap).Store(i, types.BoxI32(1), types.BoxI32(7)))
		require.Equal(t, map[int32]int32{1: 7}, src)
	})

	t.Run("a dynamic key is stored where a lookup finds it", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		src := map[any]int32{}

		value, err := r.Marshal(i, src)
		require.NoError(t, err)
		host := value.(*interp.HostMap)

		require.NoError(t, host.Store(i, types.BoxI32(1), types.BoxI32(7)))
		require.Equal(t, map[any]int32{int32(1): 7}, src)

		_, ok, err := host.Load(i, types.BoxI32(1))
		require.NoError(t, err)
		require.True(t, ok)
	})

	t.Run("a nil Go map has nowhere to write", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		var src map[int32]int32

		value, err := r.Marshal(i, &src)
		require.NoError(t, err)

		err = value.(*interp.HostMap).Store(i, types.BoxI32(1), types.BoxI32(7))
		require.ErrorIs(t, err, interp.ErrTypeMismatch)
	})

	t.Run("leaves what it is passed to the caller", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()

		value, err := r.Marshal(i, map[string]string{})
		require.NoError(t, err)
		key, val := hold(t, i, "k"), hold(t, i, "v")

		require.NoError(t, value.(*interp.HostMap).Store(i, key, val))
		requireHeld(t, i, key)
		requireHeld(t, i, val)
	})
}

func TestHostMap_Delete(t *testing.T) {
	i := interp.MustNew(program.New(nil))
	r := interp.NewRegistry()
	defer i.Close()
	src := map[int32]int32{1: 7}

	value, err := r.Marshal(i, src)
	require.NoError(t, err)

	require.NoError(t, value.(*interp.HostMap).Delete(i, types.BoxI32(1)))
	require.Empty(t, src)

	t.Run("leaves what it is passed to the caller", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()

		value, err := r.Marshal(i, map[string]string{"k": "v"})
		require.NoError(t, err)
		key := hold(t, i, "k")

		require.NoError(t, value.(*interp.HostMap).Delete(i, key))
		requireHeld(t, i, key)
	})
}

func TestHostMap_Clear(t *testing.T) {
	i := interp.MustNew(program.New(nil))
	r := interp.NewRegistry()
	defer i.Close()
	src := map[int32]int32{1: 7, 2: 8}

	value, err := r.Marshal(i, src)
	require.NoError(t, err)

	value.(*interp.HostMap).Clear()
	require.Empty(t, src)
}

func TestHostFunction_Kind(t *testing.T) {
	fn := interp.NewHostFunction(&types.FunctionType{}, nil)
	require.Equal(t, types.KindRef, fn.Kind())
}

func TestHostFunction_Type(t *testing.T) {
	typ := &types.FunctionType{Returns: []types.Type{types.TypeI32()}}
	fn := interp.NewHostFunction(typ, nil)
	require.Same(t, typ, fn.Type())
}

func TestHostFunction_String(t *testing.T) {
	typ := &types.FunctionType{Returns: []types.Type{types.TypeI32()}}
	fn := interp.NewHostFunction(typ, nil)
	require.Equal(t, "func() i32\n<native>", fn.String())
}

func TestHostStruct_Kind(t *testing.T) {
	i := interp.MustNew(program.New(nil))
	r := interp.NewRegistry()
	defer i.Close()

	value, err := r.Marshal(i, &hostCounter{})
	require.NoError(t, err)
	require.Equal(t, types.KindRef, value.(*interp.HostStruct).Kind())
}

func TestHostStruct_Type(t *testing.T) {
	i := interp.MustNew(program.New(nil))
	r := interp.NewRegistry()
	defer i.Close()

	value, err := r.Marshal(i, &hostCounter{})
	require.NoError(t, err)

	// The view reports the type a copy of the same struct would have reported,
	// so guest code that reads it needs to know nothing about the Go side.
	typ, ok := value.(*interp.HostStruct).Type().(*types.StructType)
	require.True(t, ok)
	require.Len(t, typ.Fields, 1)
	require.Equal(t, "Count", typ.Fields[0].Name)
	require.Equal(t, types.TypeI32(), typ.Fields[0].Type)
}

func TestHostStruct_String(t *testing.T) {
	i := interp.MustNew(program.New(nil))
	r := interp.NewRegistry()
	defer i.Close()

	value, err := r.Marshal(i, &hostCounter{})
	require.NoError(t, err)
	require.Equal(t, "struct {Count: i32}\n<native>", value.(*interp.HostStruct).String())
}

func TestHostArray_Kind(t *testing.T) {
	i := interp.MustNew(program.New(nil))
	r := interp.NewRegistry()
	defer i.Close()

	value, err := r.Marshal(i, []int32{1})
	require.NoError(t, err)
	require.Equal(t, types.KindRef, value.(*interp.HostArray).Kind())
}

func TestHostArray_Type(t *testing.T) {
	i := interp.MustNew(program.New(nil))
	r := interp.NewRegistry()
	defer i.Close()

	value, err := r.Marshal(i, []int32{1})
	require.NoError(t, err)
	require.True(t, value.(*interp.HostArray).Type().Equals(types.NewArrayType(types.TypeI32())))
}

func TestHostArray_Clone(t *testing.T) {
	i := interp.MustNew(program.New(nil))
	r := interp.NewRegistry()
	defer i.Close()
	src := []int32{1, 2}

	value, err := r.Marshal(i, &src)
	require.NoError(t, err)

	// The copy is VM-owned, so a later write to the Go slice leaves it alone.
	out, err := value.(*interp.HostArray).Clone(i)
	require.NoError(t, err)
	require.Equal(t, types.TypedArray[int32]{1, 2}, out)

	src[0] = 9
	require.Equal(t, types.TypedArray[int32]{1, 2}, out)
}

func TestHostArray_String(t *testing.T) {
	i := interp.MustNew(program.New(nil))
	r := interp.NewRegistry()
	defer i.Close()

	value, err := r.Marshal(i, []int32{1})
	require.NoError(t, err)
	require.Equal(t, "[]i32\n<native>", value.(*interp.HostArray).String())
}

func TestHostMap_Kind(t *testing.T) {
	i := interp.MustNew(program.New(nil))
	r := interp.NewRegistry()
	defer i.Close()

	value, err := r.Marshal(i, map[int32]int32{})
	require.NoError(t, err)
	require.Equal(t, types.KindRef, value.(*interp.HostMap).Kind())
}

func TestHostMap_Type(t *testing.T) {
	i := interp.MustNew(program.New(nil))
	r := interp.NewRegistry()
	defer i.Close()

	value, err := r.Marshal(i, map[int32]int32{})
	require.NoError(t, err)
	require.True(t, value.(*interp.HostMap).Type().Equals(types.NewMapType(types.TypeI32(), types.TypeI32())))
}

func TestHostMap_Clone(t *testing.T) {
	t.Run("copies the Go map into the VM", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		src := map[int32]int32{1: 7}

		value, err := r.Marshal(i, src)
		require.NoError(t, err)

		// The copy is VM-owned, so a later write to the Go map leaves it alone.
		out, err := value.(*interp.HostMap).Clone(i)
		require.NoError(t, err)
		require.Equal(t, 1, out.Len())

		src[2] = 8
		require.Equal(t, 1, out.Len())
	})

	t.Run("each entry keeps the nested view of its own value", func(t *testing.T) {
		type held struct{ List []int32 }
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		value, err := interp.NewRegistry().Marshal(i, map[int32]held{1: {List: make([]int32, 1)}, 2: {List: make([]int32, 2)}, 3: {List: make([]int32, 3)}})
		require.NoError(t, err)

		out, err := value.(*interp.HostMap).Clone(i)
		require.NoError(t, err)
		got := map[int32]int{}
		out.Range(func(key, value types.Boxed) bool {
			entry, err := i.Load(value.Ref())
			require.NoError(t, err)
			list, err := i.Load(types.Boxed(entry.(*types.Struct).Raw(0)).Ref())
			require.NoError(t, err)
			got[key.I32()] = list.(*interp.HostArray).Len()
			return true
		})

		require.Equal(t, map[int32]int{1: 1, 2: 2, 3: 3}, got)
	})

	t.Run("map.iter over a view leaves the heap as it found it", func(t *testing.T) {
		typ := types.NewMapType(types.TypeString(), types.TypeString())
		for _, rounds := range []int{1, 8} {
			b := program.NewBuilder()
			b.Globals(typ)
			tag := b.Tag(&types.Tag{Type: &types.FunctionType{Params: []types.Type{types.TypeString()}}})
			for range rounds {
				b.Emit(instr.GLOBAL_GET, 0).Emit(instr.MAP_ITER, uint64(tag)).Emit(instr.DROP)
			}
			i := interp.MustNew(b.MustBuild(), interp.WithThreshold(-1))
			value, err := interp.NewRegistry().Marshal(i, map[string]string{"a": "x", "b": "y"})
			require.NoError(t, err)
			addr, err := i.Alloc(value)
			require.NoError(t, err)
			require.NoError(t, i.SetGlobal(0, types.BoxRef(addr)))
			before := liveOf(i)
			require.NoError(t, i.Run(context.Background()))
			require.Equal(t, before, liveOf(i), "rounds %d", rounds)
			require.NoError(t, i.Close())
		}
	})
}

func TestHostMap_String(t *testing.T) {
	i := interp.MustNew(program.New(nil))
	r := interp.NewRegistry()
	defer i.Close()

	value, err := r.Marshal(i, map[int32]int32{})
	require.NoError(t, err)
	require.Equal(t, "map[i32]i32\n<native>", value.(*interp.HostMap).String())
}
func (c *hostCounter) Bump(n int32) int32 {
	c.Count += n + c.offset
	return c.Count
}

// hold allocates a string the test holds the only reference to.
func hold(t *testing.T, i *interp.Interpreter, text string) types.Boxed {
	t.Helper()
	addr, err := i.Alloc(types.String(text))
	require.NoError(t, err)
	return types.BoxRef(addr)
}

// requireHeld asserts that the test still holds the only reference to word.
func requireHeld(t *testing.T, i *interp.Interpreter, word types.Boxed) {
	t.Helper()
	count, err := i.RefCount(word.Ref())
	require.NoError(t, err)
	require.Equal(t, 1, count)
}

// TestViews states the ownership rule of the host views: a method borrows what
// it is given and retains none, and a word it returns comes with a reference.
func TestViews(t *testing.T) {
	type record struct{ Name string }
	tests := []struct {
		name string
		run  func(t *testing.T, vm *interp.Interpreter, object *interp.HostStruct, array *interp.HostArray, dict *interp.HostMap, arg types.Boxed) []types.Boxed
	}{
		{"HostStruct.Field", func(t *testing.T, vm *interp.Interpreter, object *interp.HostStruct, _ *interp.HostArray, _ *interp.HostMap, _ types.Boxed) []types.Boxed {
			got, err := object.Field(vm, 0)
			require.NoError(t, err)
			return []types.Boxed{got}
		}},
		{"HostStruct.SetField", func(t *testing.T, vm *interp.Interpreter, object *interp.HostStruct, _ *interp.HostArray, _ *interp.HostMap, arg types.Boxed) []types.Boxed {
			require.NoError(t, object.SetField(vm, 0, arg))
			return nil
		}},
		{"HostArray.Index", func(t *testing.T, vm *interp.Interpreter, _ *interp.HostStruct, array *interp.HostArray, _ *interp.HostMap, _ types.Boxed) []types.Boxed {
			got, err := array.Index(vm, 0)
			require.NoError(t, err)
			return []types.Boxed{got}
		}},
		{"HostArray.SetIndex", func(t *testing.T, vm *interp.Interpreter, _ *interp.HostStruct, array *interp.HostArray, _ *interp.HostMap, arg types.Boxed) []types.Boxed {
			require.NoError(t, array.SetIndex(vm, 0, arg))
			return nil
		}},
		{"HostArray.Fill", func(t *testing.T, vm *interp.Interpreter, _ *interp.HostStruct, array *interp.HostArray, _ *interp.HostMap, arg types.Boxed) []types.Boxed {
			require.NoError(t, array.Fill(vm, arg, 0, 2))
			return nil
		}},
		{"HostArray.Append", func(t *testing.T, vm *interp.Interpreter, _ *interp.HostStruct, array *interp.HostArray, _ *interp.HostMap, arg types.Boxed) []types.Boxed {
			require.NoError(t, array.Append(vm, arg, arg))
			return nil
		}},
		{"HostArray.Delete", func(t *testing.T, _ *interp.Interpreter, _ *interp.HostStruct, array *interp.HostArray, _ *interp.HostMap, _ types.Boxed) []types.Boxed {
			require.NoError(t, array.Delete(0))
			return nil
		}},
		{"HostArray.Clone", func(t *testing.T, vm *interp.Interpreter, _ *interp.HostStruct, array *interp.HostArray, _ *interp.HostMap, _ types.Boxed) []types.Boxed {
			got, err := array.Clone(vm)
			require.NoError(t, err)
			addr, err := vm.Alloc(got)
			require.NoError(t, err)
			return []types.Boxed{types.BoxRef(addr)}
		}},
		{"HostMap.Load", func(t *testing.T, vm *interp.Interpreter, _ *interp.HostStruct, _ *interp.HostArray, dict *interp.HostMap, _ types.Boxed) []types.Boxed {
			key, err := vm.Alloc(types.String("a"))
			require.NoError(t, err)
			got, ok, err := dict.Load(vm, types.BoxRef(key))
			require.NoError(t, err)
			require.True(t, ok)
			require.NoError(t, vm.Release(key))
			return []types.Boxed{got}
		}},
		{"HostMap.Load missing", func(t *testing.T, vm *interp.Interpreter, _ *interp.HostStruct, _ *interp.HostArray, dict *interp.HostMap, arg types.Boxed) []types.Boxed {
			got, ok, err := dict.Load(vm, arg)
			require.NoError(t, err)
			require.False(t, ok)
			require.Zero(t, got)
			return nil
		}},
		{"HostMap.Store", func(t *testing.T, vm *interp.Interpreter, _ *interp.HostStruct, _ *interp.HostArray, dict *interp.HostMap, arg types.Boxed) []types.Boxed {
			require.NoError(t, dict.Store(vm, arg, arg))
			return nil
		}},
		{"HostMap.Delete", func(t *testing.T, vm *interp.Interpreter, _ *interp.HostStruct, _ *interp.HostArray, dict *interp.HostMap, arg types.Boxed) []types.Boxed {
			require.NoError(t, dict.Delete(vm, arg))
			return nil
		}},
		{"HostMap.Clear", func(_ *testing.T, _ *interp.Interpreter, _ *interp.HostStruct, _ *interp.HostArray, dict *interp.HostMap, _ types.Boxed) []types.Boxed {
			dict.Clear()
			return nil
		}},
		{"HostMap.Clone", func(t *testing.T, vm *interp.Interpreter, _ *interp.HostStruct, _ *interp.HostArray, dict *interp.HostMap, _ types.Boxed) []types.Boxed {
			got, err := dict.Clone(vm)
			require.NoError(t, err)
			addr, err := vm.Alloc(got)
			require.NoError(t, err)
			return []types.Boxed{types.BoxRef(addr)}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vm := interp.MustNew(program.New(nil))
			defer vm.Close()
			registry := interp.NewRegistry()
			view := func(v any) types.Value {
				got, err := registry.Marshal(vm, v)
				require.NoError(t, err)
				return got
			}
			object := view(&record{"a"}).(*interp.HostStruct)
			array := view(&[]string{"a", "b"}).(*interp.HostArray)
			dict := view(&map[string]string{"a": "b"}).(*interp.HostMap)
			addr, err := vm.Alloc(types.String("z"))
			require.NoError(t, err)
			before := counts(vm)

			for _, got := range tt.run(t, vm, object, array, dict, types.BoxRef(addr)) {
				n, err := vm.RefCount(got.Ref())
				require.NoError(t, err)
				require.Equal(t, 1, n)
				require.NoError(t, vm.Release(got.Ref()))
			}
			require.Equal(t, before, counts(vm))
		})
	}
}
