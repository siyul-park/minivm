package program_test

import (
	"testing"

	"github.com/siyul-park/minivm/instr"
	program "github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

func TestWithConstants(t *testing.T) {
	prog := program.New(nil, program.WithConstants(types.I32(1), types.I64(2)))
	require.Len(t, prog.Constants, 2)
	require.Equal(t, types.I32(1), prog.Constants[0])
	require.Equal(t, types.I64(2), prog.Constants[1])
}

func TestWithTypes(t *testing.T) {
	prog := program.New(nil, program.WithTypes(types.TypeI32(), types.TypeI64()))
	require.Len(t, prog.Types, 2)
	require.Equal(t, types.TypeI32(), prog.Types[0])
	require.Equal(t, types.TypeI64(), prog.Types[1])
}

func TestWithTags(t *testing.T) {
	a := &types.Tag{Name: "a", Type: &types.FunctionType{}}
	b := &types.Tag{Type: &types.FunctionType{}}
	prog := program.New(nil, program.WithTags(a, b))
	require.Len(t, prog.Tags, 2)
	require.Same(t, a, prog.Tags[0])
	require.Same(t, b, prog.Tags[1])
}

func TestWithLocals(t *testing.T) {
	prog := program.New(nil, program.WithLocals(types.TypeI32(), types.TypeI64()))
	require.Len(t, prog.Locals, 2)
	require.Equal(t, types.TypeI32(), prog.Locals[0])
	require.Equal(t, types.TypeI64(), prog.Locals[1])
}

func TestWithGlobals(t *testing.T) {
	prog := program.New(nil, program.WithGlobals(types.TypeI32(), types.TypeAny()))
	require.Equal(t, []types.Type{types.TypeI32(), types.TypeAny()}, prog.Globals)
}

func TestWithHandlers(t *testing.T) {
	h := instr.Handler{Start: 0, End: 10, Catch: 20, Depth: 1}
	prog := program.New(nil, program.WithHandlers(h))
	require.Len(t, prog.Handlers, 1)
	require.Equal(t, h, prog.Handlers[0])
}

func TestWithPositions(t *testing.T) {
	p := instr.Position{IP: 0, Source: 7}
	prog := program.New(nil, program.WithPositions(p))
	require.Equal(t, []instr.Position{p}, prog.Positions)
}

func TestNew(t *testing.T) {
	body := []instr.Instruction{instr.MustNew(instr.I32_CONST, 42), instr.MustNew(instr.DROP)}
	prog := program.New(body, program.WithLocals(types.TypeI32()), program.WithGlobals(types.TypeAny()))
	require.Equal(t, body, instr.Unmarshal(prog.Code))
	require.Equal(t, []types.Type{types.TypeI32()}, prog.Locals)
	require.Equal(t, []types.Type{types.TypeAny()}, prog.Globals)
}

func TestProgram_Lookup(t *testing.T) {
	prog := program.New(nil)
	prog.Exports = []program.Symbol{{Name: "a", Space: instr.SpaceConst, Index: 2}, {Name: "b", Space: instr.SpaceGlobal, Index: 1}}

	sym, ok := prog.Lookup("b")
	require.True(t, ok)
	require.Equal(t, program.Symbol{Name: "b", Space: instr.SpaceGlobal, Index: 1}, sym)

	_, ok = prog.Lookup("c")
	require.False(t, ok)
}

func TestProgram_Module(t *testing.T) {
	prog := program.New([]instr.Instruction{instr.MustNew(instr.NOP)},
		program.WithLocals(types.TypeI32()),
		program.WithHandlers(instr.Handler{Start: 0, End: 1, Catch: 0}),
		program.WithPositions(instr.Position{IP: 0, Source: 7}))
	fn := prog.Module()
	require.Equal(t, &types.FunctionType{}, fn.Typ)
	require.Equal(t, prog.Code, fn.Code)
	require.Equal(t, prog.Locals, fn.Locals)
	require.Equal(t, prog.Handlers, fn.Handlers)
	require.Equal(t, prog.Positions, fn.Positions)
}

func TestProgram_Values(t *testing.T) {
	collect := func(prog *program.Program) (slots []int, values []types.Value) {
		for slot, v := range prog.Values() {
			slots = append(slots, slot)
			values = append(values, v)
		}
		return slots, values
	}

	t.Run("yields constants in slot order", func(t *testing.T) {
		slots, values := collect(program.New(nil, program.WithConstants(types.I32(1), types.String("a"))))
		require.Equal(t, []int{0, 1}, slots)
		require.Equal(t, []types.Value{types.I32(1), types.String("a")}, values)
	})

	t.Run("descends literals depth-first with the top-level slot", func(t *testing.T) {
		fn := types.NewFunction(nil, nil, []instr.Instruction{instr.MustNew(instr.NOP)})
		arr := &types.ArrayLiteral{Typ: types.NewArrayType(types.TypeAny()), Elems: []types.Value{fn, types.I32(1)}}
		mapLit := &types.MapLiteral{Typ: types.NewMapType(types.TypeI32(), types.TypeAny()), Keys: []types.Value{types.I32(2)}, Values: []types.Value{arr}}
		slots, values := collect(program.New(nil, program.WithConstants(types.I32(0), mapLit)))
		require.Equal(t, []int{0, 1, 1, 1, 1, 1}, slots)
		require.Equal(t, []types.Value{types.I32(0), mapLit, types.I32(2), arr, fn, types.I32(1)}, values)
	})

	t.Run("yields a shared value once at its first position", func(t *testing.T) {
		fn := types.NewFunction(nil, nil, []instr.Instruction{instr.MustNew(instr.NOP)})
		lit := &types.ArrayLiteral{Typ: types.NewArrayType(types.TypeAny()), Elems: []types.Value{fn, fn}}
		slots, _ := collect(program.New(nil, program.WithConstants(fn, lit)))
		require.Equal(t, []int{0, 1}, slots)
	})

	t.Run("terminates on a literal that contains itself", func(t *testing.T) {
		lit := &types.ArrayLiteral{Typ: types.NewArrayType(types.TypeAny())}
		lit.Elems = []types.Value{lit}
		slots, _ := collect(program.New(nil, program.WithConstants(lit)))
		require.Equal(t, []int{0}, slots)
	})

	t.Run("stops when the consumer stops", func(t *testing.T) {
		n := 0
		for range program.New(nil, program.WithConstants(types.I32(1), types.I32(2))).Values() {
			n++
			break
		}
		require.Equal(t, 1, n)
	})
}

func TestProgram_Clone(t *testing.T) {
	t.Run("nil receiver", func(t *testing.T) {
		var prog *program.Program
		require.Nil(t, prog.Clone())
	})

	t.Run("leaves a container bound to a heap uncounted and uncopied", func(t *testing.T) {
		heap := types.NewHeap(4, 0, types.Hooks{})
		heap.Add(types.Null)
		key := heap.Add(types.String("k"))
		m := types.NewMap(heap, types.NewMapType(types.TypeString(), types.TypeI32()), 0)
		m.Store(types.BoxRef(key), types.BoxI32(1))

		clone := program.New(nil, program.WithConstants(m)).Clone()
		require.Same(t, m, clone.Constants[0])
		require.Equal(t, 1, heap.Count(key))
	})

	t.Run("shares tag pointers", func(t *testing.T) {
		tag := &types.Tag{Name: "yield", Type: &types.FunctionType{}}
		prog := program.New(nil, program.WithTags(tag))
		clone := prog.Clone()
		require.Same(t, tag, clone.Tags[0])

		clone.Tags[0] = nil
		require.Same(t, tag, prog.Tags[0])
	})

	t.Run("copies program slices", func(t *testing.T) {
		h := instr.Handler{Start: 0, End: 1, Catch: 2}
		prog := program.New([]instr.Instruction{instr.MustNew(instr.NOP)},
			program.WithLocals(types.TypeI32()),
			program.WithGlobals(types.TypeI64()),
			program.WithConstants(types.I32(1)),
			program.WithTypes(types.TypeF32()),
			program.WithHandlers(h),
			program.WithPositions(instr.Position{IP: 0, Source: 7}),
		)
		clone := prog.Clone()
		require.Equal(t, prog, clone)

		clone.Code[0] = byte(instr.DROP)
		clone.Locals[0] = types.TypeI64()
		clone.Globals[0] = types.TypeI32()
		clone.Constants[0] = types.I32(2)
		clone.Types[0] = types.TypeF64()
		clone.Handlers[0].Catch = 9
		clone.Positions[0].Source = 8
		require.Equal(t, byte(instr.NOP), prog.Code[0])
		require.Equal(t, types.TypeI32(), prog.Locals[0])
		require.Equal(t, types.TypeI64(), prog.Globals[0])
		require.Equal(t, types.I32(1), prog.Constants[0])
		require.Equal(t, types.TypeF32(), prog.Types[0])
		require.Equal(t, 2, prog.Handlers[0].Catch)
		require.Equal(t, uint32(7), prog.Positions[0].Source)
	})

	t.Run("copies function constants", func(t *testing.T) {
		typ := &types.FunctionType{Returns: []types.Type{types.TypeI32()}}
		fn := &types.Function{
			Typ:      typ,
			Locals:   []types.Type{types.TypeI32()},
			Captures: []types.Type{types.TypeI64()},
			Code:     instr.Marshal([]instr.Instruction{instr.MustNew(instr.NOP)}),
			Handlers: []instr.Handler{{Start: 0, End: 1, Catch: 2}},
		}
		prog := program.New(nil, program.WithConstants(fn))
		clone := prog.Clone()

		got, ok := clone.Constants[0].(*types.Function)
		require.True(t, ok)
		require.NotSame(t, fn, got)
		require.Same(t, typ, got.Typ)
		require.Equal(t, fn, got)

		got.Code[0] = byte(instr.DROP)
		got.Locals[0] = types.TypeI64()
		got.Captures[0] = types.TypeI32()
		got.Handlers[0].Catch = 9
		require.Equal(t, byte(instr.NOP), fn.Code[0])
		require.Equal(t, types.TypeI32(), fn.Locals[0])
		require.Equal(t, types.TypeI64(), fn.Captures[0])
		require.Equal(t, 2, fn.Handlers[0].Catch)

		fn.Code[0] = byte(instr.RETURN)
		require.Equal(t, byte(instr.DROP), got.Code[0])
	})

	t.Run("copies symbols and origins", func(t *testing.T) {
		prog := program.New(nil)
		prog.Imports = []program.Symbol{{Name: "i", Space: instr.SpaceConst, Index: 0}}
		prog.Exports = []program.Symbol{{Name: "e", Space: instr.SpaceTag, Index: 1}}
		prog.Origins = []program.Origin{{Constants: 1}}
		clone := prog.Clone()
		require.Equal(t, prog, clone)

		clone.Imports[0].Name = "x"
		clone.Exports[0].Name = "x"
		clone.Origins[0].Constants = 9
		require.Equal(t, "i", prog.Imports[0].Name)
		require.Equal(t, "e", prog.Exports[0].Name)
		require.Equal(t, 1, prog.Origins[0].Constants)
	})

	t.Run("copies functions nested in literals", func(t *testing.T) {
		fn := types.NewFunction(nil, nil, []instr.Instruction{instr.MustNew(instr.NOP)})
		lit := &types.ArrayLiteral{Typ: types.NewArrayType(types.TypeAny()), Elems: []types.Value{fn}}
		prog := program.New(nil, program.WithConstants(lit))
		clone := prog.Clone()

		got, ok := clone.Constants[0].(*types.ArrayLiteral)
		require.True(t, ok)
		require.NotSame(t, lit, got)
		nested := got.Elems[0].(*types.Function)
		require.NotSame(t, fn, nested)
		require.Equal(t, fn, nested)

		nested.Code[0] = byte(instr.DROP)
		got.Elems[0] = types.I32(1)
		require.Equal(t, byte(instr.NOP), fn.Code[0])
		require.Same(t, fn, lit.Elems[0])
	})

	t.Run("copies raw mutable constants in literals", func(t *testing.T) {
		raw := types.NewArray(nil, types.NewArrayType(types.TypeI32()), 1)
		raw.SwapIndex(0, types.BoxI32(1))
		lit := &types.StructLiteral{
			Typ:    types.NewStructType(types.NewStructField(raw.Type())),
			Fields: []types.Value{raw},
		}
		clone := program.New(nil, program.WithConstants(lit)).Clone()

		got := clone.Constants[0].(*types.StructLiteral).Fields[0].(*types.Array)
		require.NotSame(t, raw, got)
		got.SwapIndex(0, types.BoxI32(9))
		require.Equal(t, types.BoxI32(1), raw.Index(0))
	})

	t.Run("keeps aliasing", func(t *testing.T) {
		fn := types.NewFunction(nil, nil, []instr.Instruction{instr.MustNew(instr.NOP)})
		raw := types.NewArray(nil, types.NewArrayType(types.TypeI32()), 1)
		raw.SwapIndex(0, types.BoxI32(1))
		typed := types.TypedArray[int32]{1}
		lit := &types.ArrayLiteral{Typ: types.NewArrayType(types.TypeAny()), Elems: []types.Value{fn, raw, typed}}
		prog := program.New(nil, program.WithConstants(fn, raw, typed, lit, lit))
		clone := prog.Clone()

		top := clone.Constants
		require.Same(t, top[3], top[4])
		elems := top[3].(*types.ArrayLiteral).Elems
		require.Same(t, top[0], elems[0])
		require.Same(t, top[1], elems[1])
		require.NotSame(t, fn, top[0])
		top[2].(types.TypedArray[int32])[0] = 7
		require.Equal(t, int32(7), elems[2].(types.TypedArray[int32])[0])
		require.Equal(t, int32(1), typed[0])
	})

	t.Run("keeps a cycle", func(t *testing.T) {
		lit := &types.ArrayLiteral{Typ: types.NewArrayType(types.TypeAny())}
		lit.Elems = []types.Value{lit}
		clone := program.New(nil, program.WithConstants(lit)).Clone()

		got := clone.Constants[0].(*types.ArrayLiteral)
		require.NotSame(t, lit, got)
		require.Same(t, got, got.Elems[0])
	})
}

func TestProgram_String(t *testing.T) {
	t.Run("with code", func(t *testing.T) {
		prog := program.New([]instr.Instruction{instr.MustNew(instr.NOP)})
		require.Equal(t, ".code\n0000:\tnop\n", prog.String())
	})
	t.Run("empty", func(t *testing.T) {
		prog := program.New(nil)
		require.Equal(t, ".code\n", prog.String())
	})
	t.Run("with handlers", func(t *testing.T) {
		prog := program.New(nil, program.WithHandlers(instr.Handler{Start: 0, End: 10, Catch: 20, Depth: 1}))
		require.Contains(t, prog.String(), ".handlers")
		require.Contains(t, prog.String(), "start=0")
		require.Contains(t, prog.String(), "end=10")
		require.Contains(t, prog.String(), "catch=20")
		require.Contains(t, prog.String(), "depth=1")
	})
	t.Run("with tags", func(t *testing.T) {
		fn := &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI64()}}
		prog := program.New(nil, program.WithTags(&types.Tag{Name: "yield", Type: fn}, &types.Tag{Type: fn}))
		require.Equal(t, ".code\n.tags\n0000:\tyield func(i32) i64\n0001:\tfunc(i32) i64\n", prog.String())
	})
	t.Run("with positions", func(t *testing.T) {
		prog := program.New(nil, program.WithPositions(instr.Position{IP: 0, Source: 7}, instr.Position{IP: 3, Source: 0}))
		require.Equal(t, ".code\n.positions\n0000:\tip=0 source=7\n0001:\tip=3 source=0\n", prog.String())
	})
}

func TestOrigin_String(t *testing.T) {
	require.Equal(t, "constants=1 globals=2 tags=3", program.Origin{Constants: 1, Globals: 2, Tags: 3}.String())
}

func TestSymbol_String(t *testing.T) {
	require.Equal(t, "const 0 task.spawn", program.Symbol{Name: "task.spawn", Space: instr.SpaceConst}.String())
	require.Equal(t, "tag 3 a b", program.Symbol{Name: "a b", Space: instr.SpaceTag, Index: 3}.String())
}
