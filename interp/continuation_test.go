package interp_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/testenv"
	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"
)

// idle is a continuation body that returns nothing.
func idle(*interp.Interpreter, []types.Boxed, []types.Boxed) ([]types.Boxed, *types.Tag, error) {
	return nil, nil, nil
}

func TestNewContinuation(t *testing.T) {
	answer := &types.Tag{Name: "answer", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
	typ := &types.FunctionType{Returns: []types.Type{types.TypeI32()}}
	// resumeOnce is the module that resumes body once and leaves the value it
	// returns or suspends with.
	resumeOnce := func(t *testing.T, body *interp.Continuation) *interp.Interpreter {
		t.Helper()
		b := instr.NewBuilder()
		next, end := b.Label(), b.Label()
		b.Emit(instr.GLOBAL_GET, 0).Resume([]uint64{0}, next).Br(end)
		b.Bind(next).Emit(instr.DROP)
		b.Bind(end)
		code, err := b.Assemble()
		require.NoError(t, err)
		vm := interp.MustNew(program.New(code, program.WithTags(answer), program.WithGlobals(body.Type())), interp.WithThreshold(-1))
		t.Cleanup(func() { require.NoError(t, vm.Close()) })
		addr, err := vm.Alloc(body)
		require.NoError(t, err)
		require.NoError(t, vm.SetGlobal(0, types.BoxRef(addr)))
		return vm
	}

	t.Run("panics for a body that is nil, which would run the module", func(t *testing.T) {
		require.Panics(t, func() { interp.NewContinuation(typ, nil) })
	})

	t.Run("returns the body's results to a guest resume", func(t *testing.T) {
		vm := resumeOnce(t, interp.NewContinuation(typ, func(_ *interp.Interpreter, _, results []types.Boxed) ([]types.Boxed, *types.Tag, error) {
			return append(results, types.BoxI32(42)), nil, nil
		}))

		require.NoError(t, vm.Run(context.Background()))
		got, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(42), got)
	})

	t.Run("suspends the body's tag to the clause that takes it", func(t *testing.T) {
		vm := resumeOnce(t, interp.NewContinuation(typ, func(_ *interp.Interpreter, _, results []types.Boxed) ([]types.Boxed, *types.Tag, error) {
			return append(results, types.BoxI32(7)), answer, nil
		}))

		require.NoError(t, vm.Run(context.Background()))
		got, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(7), got)
	})

	t.Run("raises the body's error in the resumer", func(t *testing.T) {
		boom := errors.New("boom")
		vm := resumeOnce(t, interp.NewContinuation(typ, func(_ *interp.Interpreter, _, _ []types.Boxed) ([]types.Boxed, *types.Tag, error) {
			return nil, nil, boom
		}))

		require.ErrorIs(t, vm.Run(context.Background()), boom)
	})

	t.Run("traps a body whose values its type or tag does not take", func(t *testing.T) {
		for _, tt := range []struct {
			name   string
			values []types.Boxed
			tag    *types.Tag
		}{
			{name: "two returns for one", values: []types.Boxed{types.BoxI32(1), types.BoxI32(2)}},
			{name: "no params for one", tag: answer},
		} {
			t.Run(tt.name, func(t *testing.T) {
				vm := resumeOnce(t, interp.NewContinuation(typ, func(_ *interp.Interpreter, _, results []types.Boxed) ([]types.Boxed, *types.Tag, error) {
					return append(results, tt.values...), tt.tag, nil
				}))

				require.ErrorIs(t, vm.Run(context.Background()), interp.ErrTypeMismatch)
			})
		}
	})

	t.Run("consumes a body that panics", func(t *testing.T) {
		boom := errors.New("boom")
		body := interp.NewContinuation(typ, func(_ *interp.Interpreter, _, _ []types.Boxed) ([]types.Boxed, *types.Tag, error) {
			panic(boom)
		})
		b := instr.NewBuilder()
		from, to, catch, never, end := b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
		b.Bind(from).Emit(instr.GLOBAL_GET, 0).Resume([]uint64{0}, never).Emit(instr.UNREACHABLE).Bind(to)
		b.Bind(catch).Emit(instr.DROP).Emit(instr.GLOBAL_GET, 0).Resume([]uint64{0}, never).Br(end)
		b.Bind(never).Emit(instr.UNREACHABLE)
		b.Bind(end)
		b.Try(from, to, catch, 0)
		code, err := b.Assemble()
		require.NoError(t, err)
		vm := interp.MustNew(program.New(code, program.WithTags(answer), program.WithGlobals(body.Type()), program.WithHandlers(b.Handlers()...)), interp.WithThreshold(-1))
		defer vm.Close()
		addr, err := vm.Alloc(body)
		require.NoError(t, err)
		require.NoError(t, vm.SetGlobal(0, types.BoxRef(addr)))

		require.ErrorIs(t, vm.Run(context.Background()), interp.ErrContinuationConsumed)
	})

	// nested is the module that resumes a continuation over gen, which resumes
	// body from global 0 under no clause, under a clause for ask; at the clause it
	// resumes the rest by resume, or by resume_throw of 9 when throw.
	ask := &types.Tag{Name: "ask", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}}
	nested := func(t *testing.T, body *interp.Continuation, gen *types.Function, throw bool) *interp.Interpreter {
		t.Helper()
		b := instr.NewBuilder()
		asked, never, end := b.Label(), b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Resume([]uint64{0}, asked).Emit(instr.UNREACHABLE)
		if throw {
			b.Bind(asked).Emit(instr.SWAP).Emit(instr.DROP).Emit(instr.I32_CONST, 9).Emit(instr.SWAP).ResumeThrow([]uint64{0}, never).Br(end)
		} else {
			b.Bind(asked).Emit(instr.SWAP).Emit(instr.I32_CONST, 10).Emit(instr.I32_ADD).Emit(instr.SWAP).Resume([]uint64{0}, never).Br(end)
		}
		b.Bind(never).Emit(instr.DROP).Emit(instr.DROP).Emit(instr.UNREACHABLE)
		b.Bind(end)
		code, err := b.Assemble()
		require.NoError(t, err)
		vm := interp.MustNew(program.New(code, program.WithTags(ask), program.WithGlobals(body.Type()), program.WithConstants(gen)), interp.WithThreshold(-1))
		t.Cleanup(func() { require.NoError(t, vm.Close()) })
		addr, err := vm.Alloc(body)
		require.NoError(t, err)
		require.NoError(t, vm.SetGlobal(0, types.BoxRef(addr)))
		return vm
	}

	t.Run("propagates a suspension its resume does not take to an outer handler", func(t *testing.T) {
		var got []int32
		body := interp.NewContinuation(typ, func(_ *interp.Interpreter, params, results []types.Boxed) ([]types.Boxed, *types.Tag, error) {
			if len(got) == 0 {
				got = append(got, 0)
				return append(results, types.BoxI32(7)), ask, nil
			}
			got = append(got, params[0].I32())
			return append(results, types.BoxI32(params[0].I32()*2)), nil, nil
		})
		gb := instr.NewBuilder()
		gb.Emit(instr.GLOBAL_GET, 0).Resume(nil).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.RETURN)
		code, err := gb.Assemble()
		require.NoError(t, err)
		vm := nested(t, body, types.NewFunctionBuilder(typ).Append(code...).MustBuild(), false)
		base := liveOf(vm)

		require.NoError(t, vm.Run(context.Background()))
		value, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(35), value, "the inner resume falls through with (7+10)*2, and gen adds one")
		require.Equal(t, []int32{0, 17}, got)
		require.Equal(t, base, liveOf(vm))
	})

	t.Run("throws resume_throw at the inner resume of a body suspended to an outer handler", func(t *testing.T) {
		calls := 0
		body := interp.NewContinuation(typ, func(_ *interp.Interpreter, _, results []types.Boxed) ([]types.Boxed, *types.Tag, error) {
			calls++
			return append(results, types.BoxI32(7)), ask, nil
		})
		gb := instr.NewBuilder()
		from, to, catch := gb.Label(), gb.Label(), gb.Label()
		gb.Bind(from).Emit(instr.GLOBAL_GET, 0).Resume(nil).Bind(to).Emit(instr.RETURN)
		gb.Bind(catch).Emit(instr.I32_CONST, 1000).Emit(instr.I32_ADD).Emit(instr.RETURN)
		gb.Try(from, to, catch, 0)
		code, err := gb.Assemble()
		require.NoError(t, err)
		gen := &types.Function{Typ: typ, Code: instr.Marshal(code), Handlers: gb.Handlers()}
		vm := nested(t, body, gen, true)
		base := liveOf(vm)

		require.NoError(t, vm.Run(context.Background()))
		value, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(1009), value)
		require.Equal(t, 1, calls, "the thrown body is not called again")
		require.Equal(t, base, liveOf(vm))
	})

	t.Run("keeps a continuation's state in the representation native code reads", func(t *testing.T) {
		testenv.MustHaveArch(t, "arm64")
		// Native code takes a continuation's offsets and state bytes from the
		// interpreter (transform.Continuation) but assumes their representation:
		// it loads the host body, nil as a zero word, the held reference, the
		// pointer to the cursor, the cursor's container reference and
		// position, and the words of a map walk's types.MapIterator with
		// 64-bit LDRs, stores the held reference with STR, and loads and
		// stores the state, and loads the cursor's family and the iterator's
		// flags, with LDRB and STRB, all at unsigned immediate offsets. An
		// LDR's offset is a multiple of 8 below 8*4096, an LDRB's below 4096.
		typ := reflect.TypeFor[interp.Continuation]()
		for name, kind := range map[string]reflect.Kind{"Fn": reflect.Func, "held": reflect.Int} {
			field, ok := typ.FieldByName(name)
			require.True(t, ok, name)
			require.Equal(t, kind, field.Type.Kind(), name)
			require.Equal(t, uintptr(8), field.Type.Size(), "the %s is one word", name)
			require.Zero(t, field.Offset%8, "the %s is 8-aligned", name)
			require.Less(t, field.Offset, uintptr(8*4096), "the %s is within an LDR's range", name)
		}
		cursor, ok := typ.FieldByName("cursor")
		require.True(t, ok)
		require.Equal(t, reflect.Pointer, cursor.Type.Kind())
		require.Zero(t, cursor.Offset%8, "the pointer to the cursor is 8-aligned")
		require.Less(t, cursor.Offset, uintptr(8*4096), "the pointer to the cursor is within an LDR's range")
		state, ok := typ.FieldByName("state")
		require.True(t, ok)
		require.Equal(t, reflect.Uint8, state.Type.Kind())
		require.Less(t, state.Offset, uintptr(4096), "the state is within an LDRB's range")
		cur := cursor.Type.Elem()
		for name, want := range map[string]reflect.Type{"addr": reflect.TypeFor[int](), "pos": reflect.TypeFor[int](), "m": reflect.TypeFor[types.MapIterator]()} {
			field, ok := cur.FieldByName(name)
			require.True(t, ok, name)
			require.Equal(t, want, field.Type, name)
			require.Zero(t, field.Offset%8, "the cursor's %s is 8-aligned", name)
		}
		family, ok := cur.FieldByName("family")
		require.True(t, ok)
		require.Equal(t, reflect.Uint8, family.Type.Kind())
		require.LessOrEqual(t, cur.Size(), uintptr(4096), "every byte of the cursor is within an LDRB's range, and so every word within an LDR's")

		// A native SUSPEND writes, and a native RESUME rewinds, a one-frame
		// image in the slices Interpreter.suspend fills: it loads the tag as
		// a word, the words of the frames, stack, and prompts slice headers,
		// and stores a frame's addr, returns, ref, ip, and bp words and its
		// release byte.
		latest, ok := typ.FieldByName("tag")
		require.True(t, ok)
		require.Equal(t, reflect.Pointer, latest.Type.Kind())
		require.Zero(t, latest.Offset%8, "the tag is 8-aligned")
		for _, name := range []string{"frames", "stack", "prompts"} {
			field, ok := typ.FieldByName(name)
			require.True(t, ok, name)
			require.Equal(t, reflect.Slice, field.Type.Kind(), name)
			require.Zero(t, field.Offset%8, "the %s header is 8-aligned", name)
			require.Less(t, field.Offset+field.Type.Size(), uintptr(8*4096), "the %s header is within an LDR's range", name)
		}
		frames, _ := typ.FieldByName("frames")
		fr := frames.Type.Elem()
		for _, name := range []string{"addr", "returns", "ref", "ip", "bp"} {
			field, ok := fr.FieldByName(name)
			require.True(t, ok, name)
			require.Equal(t, reflect.Int, field.Type.Kind(), name)
			require.Zero(t, field.Offset%8, "the frame's %s is 8-aligned", name)
		}
		release, ok := fr.FieldByName("release")
		require.True(t, ok)
		require.Equal(t, reflect.Bool, release.Type.Kind())
		require.LessOrEqual(t, fr.Size(), uintptr(4096), "every field of a frame is within an LDRB's range")

		// A native RESUME pops the prompt it pushed into an inner prompt of
		// the image, and rewinds it back, with 64-bit LDRs and STRs of its
		// fp, sp, and cont words, once an LDR of its clause pointer and of
		// that clause's site word names the RESUME.
		prompts, _ := typ.FieldByName("prompts")
		pr := prompts.Type.Elem()
		for _, name := range []string{"fp", "sp", "cont"} {
			field, ok := pr.FieldByName(name)
			require.True(t, ok, name)
			require.Equal(t, reflect.Int, field.Type.Kind(), name)
			require.Zero(t, field.Offset%8, "the prompt's %s is 8-aligned", name)
		}
		require.LessOrEqual(t, pr.Size(), uintptr(8*4096), "every word of a prompt is within an LDR's range")
		cl, ok := pr.FieldByName("clause")
		require.True(t, ok)
		require.Equal(t, reflect.Pointer, cl.Type.Kind())
		require.Zero(t, cl.Offset%8, "the prompt's clause is 8-aligned")
		site, ok := cl.Type.Elem().FieldByName("site")
		require.True(t, ok)
		require.Equal(t, reflect.Int, site.Type.Kind())
		require.Zero(t, site.Offset%8, "the clause's site is 8-aligned")
		require.Less(t, site.Offset, uintptr(8*4096), "the clause's site is within an LDR's range")

		// A step starts from the state of a fresh walker, 0, or of a
		// suspended one, 1, and leaves the latter. A map walk's family is 0,
		// an array walk's 1.
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		vm := interp.MustNew(program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.ARRAY_ITER, 0),
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_NEW, 0), instr.MustNew(instr.MAP_ITER, 0),
		}, program.WithConstants(types.TypedArray[int32]{1, 2}), program.WithTypes(types.NewMapType(types.TypeI32(), types.TypeI32())), program.WithTags(yield)), interp.WithThreshold(-1))
		defer vm.Close()
		require.NoError(t, vm.Run(context.Background()))
		load := func(handle types.Boxed) reflect.Value {
			value, err := vm.Load(handle.Ref())
			require.NoError(t, err)
			return reflect.ValueOf(value).Elem()
		}
		stateOf := func(handle types.Boxed) uint64 { return load(handle).FieldByName("state").Uint() }
		familyOf := func(handle types.Boxed) uint64 {
			return load(handle).FieldByName("cursor").Elem().FieldByName("family").Uint()
		}
		walker, err := vm.PopBoxed()
		require.NoError(t, err)
		require.Equal(t, uint64(0), familyOf(walker), "a map walk")
		walker, err = vm.PopBoxed()
		require.NoError(t, err)
		require.Equal(t, uint64(1), familyOf(walker), "an array walk")
		require.Equal(t, uint64(0), stateOf(walker), "a fresh walker")
		values, tag, err := vm.Resume(context.Background(), walker)
		require.NoError(t, err)
		require.Equal(t, yield, tag)
		require.Equal(t, uint64(1), stateOf(values[len(values)-1]), "a suspended walker")
	})
}

func TestContinuation_Kind(t *testing.T) {
	require.Equal(t, types.KindRef, interp.NewContinuation(&types.FunctionType{}, idle).Kind())
}

func TestContinuation_Type(t *testing.T) {
	typ := &types.FunctionType{Returns: []types.Type{types.TypeI32()}}
	require.Equal(t, types.NewContinuationType(typ), interp.NewContinuation(typ, idle).Type())
	require.Equal(t, types.NewContinuationType(&types.FunctionType{}), (&interp.Continuation{}).Type())
}

func TestContinuation_Refs(t *testing.T) {
	yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
	// run runs code over constants and returns the interpreter, which it
	// closes with the test.
	run := func(t *testing.T, code []instr.Instruction, opts ...func(*program.Program)) *interp.Interpreter {
		t.Helper()
		vm := interp.MustNew(program.New(code, append(opts, program.WithTags(yield))...), interp.WithThreshold(-1))
		t.Cleanup(func() { require.NoError(t, vm.Close()) })
		require.NoError(t, vm.Run(context.Background()))
		return vm
	}

	t.Run("reports nothing for a host body", func(t *testing.T) {
		require.Empty(t, interp.NewContinuation(&types.FunctionType{}, idle).Refs(nil))
	})

	t.Run("reports the container a walker reads", func(t *testing.T) {
		vm := run(t, []instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.ARRAY_ITER, 0)},
			program.WithConstants(types.TypedArray[int32]{1, 2}))
		walker, err := vm.Peek(0)
		require.NoError(t, err)
		value, err := vm.Load(walker.Ref())
		require.NoError(t, err)
		array, err := vm.Const(0)
		require.NoError(t, err)

		require.Equal(t, []types.Ref{types.Ref(array.Ref())}, value.(*interp.Continuation).Refs(nil))
	})

	t.Run("reports a suspended image's stack, frame callees, and inner continuations", func(t *testing.T) {
		inner := types.NewFunctionBuilder(&types.FunctionType{}).Append(
			instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.SUSPEND, 0), instr.MustNew(instr.RETURN)).MustBuild()
		b := instr.NewBuilder()
		b.Emit(instr.CONST_GET, 2).Emit(instr.LOCAL_SET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Resume(nil).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		outer := types.NewFunctionBuilder(&types.FunctionType{}).Locals(types.TypeString()).Append(code...).MustBuild()
		mb := instr.NewBuilder()
		next, end := mb.Label(), mb.Label()
		mb.Emit(instr.CONST_GET, 1).Emit(instr.CONT_NEW).Resume([]uint64{0}, next).Br(end)
		mb.Bind(next).Emit(instr.GLOBAL_SET, 0).Emit(instr.DROP)
		mb.Bind(end)
		module, err := mb.Assemble()
		require.NoError(t, err)
		vm := run(t, module, program.WithConstants(inner, outer, types.String("s")),
			program.WithGlobals(types.NewContinuationType(&types.FunctionType{})))

		handle, err := vm.Global(0)
		require.NoError(t, err)
		value, err := vm.Load(handle.Ref())
		require.NoError(t, err)
		var want []types.Ref
		for idx := range 3 {
			constant, err := vm.Const(idx)
			require.NoError(t, err)
			want = append(want, types.Ref(constant.Ref()))
		}
		for addr := 1; addr < vm.HeapLen(); addr++ {
			if v, err := vm.Load(addr); err == nil && addr != handle.Ref() {
				if _, ok := v.(*interp.Continuation); ok {
					want = append(want, types.Ref(addr))
				}
			}
		}
		require.Len(t, want, 4, "the inner continuation is the only other one")
		require.ElementsMatch(t, want, value.(*interp.Continuation).Refs(nil))
	})
}

func TestContinuation_String(t *testing.T) {
	require.Equal(t, "continuation", interp.NewContinuation(&types.FunctionType{}, idle).String())
}
