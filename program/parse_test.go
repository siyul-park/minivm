package program_test

import (
	"strings"
	"testing"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

const parseLineLimit = 1 << 20

func TestParse(t *testing.T) {
	t.Run("round trip preserves code", func(t *testing.T) {
		p0 := program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1),
			instr.MustNew(instr.I32_CONST, 2),
			instr.MustNew(instr.I32_ADD),
		})
		p1, err := program.Parse(strings.NewReader(p0.String()))
		require.NoError(t, err)
		require.Equal(t, p0.Code, p1.Code)
	})

	t.Run("round trip preserves tags", func(t *testing.T) {
		fn := &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI64()}}
		p0 := program.New(nil, program.WithTags(
			&types.Tag{Name: "yield", Type: fn},
			&types.Tag{Name: "yield", Type: fn},
			&types.Tag{Type: &types.FunctionType{}},
		))
		p1, err := program.Parse(strings.NewReader(p0.String()))
		require.NoError(t, err)
		require.Equal(t, p0.Tags, p1.Tags)
		require.Equal(t, p0.String(), p1.String())
		require.NotSame(t, p0.Tags[0], p1.Tags[0])
		require.NotSame(t, p1.Tags[0], p1.Tags[1])
		p2, err := program.Parse(strings.NewReader(p1.String()))
		require.NoError(t, err)
		require.Equal(t, p1.Tags, p2.Tags)
	})

	t.Run("round trip preserves resume clauses", func(t *testing.T) {
		b := program.NewBuilder()
		loop, yield := b.Label(), b.Label()
		tag := b.Tag(&types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI64()}}})
		p0 := b.Bind(loop).Resume([]uint64{uint64(tag)}, yield).Bind(yield).Emit(instr.SWAP).Emit(instr.DROP).Br(loop).MustBuild()
		p1, err := program.Parse(strings.NewReader(p0.String()))
		require.NoError(t, err)
		require.Equal(t, p0.Code, p1.Code)
		require.Equal(t, p0.String(), p1.String())
	})

	t.Run("round trip preserves struct flags", func(t *testing.T) {
		typ := &types.StructType{Fields: []types.StructField{
			types.NewStructField(types.TypeI64(), types.WithName("a")),
			types.NewStructField(types.NewArrayType(types.TypeI32())),
		}, Flags: types.FlagValue}
		p0 := program.New(nil, program.WithTypes(typ, types.NewMapType(typ, types.TypeI32())), program.WithLocals(typ))
		p1, err := program.Parse(strings.NewReader(p0.String()))
		require.NoError(t, err)
		require.Equal(t, p0.String(), p1.String())
		require.Equal(t, types.FlagValue, p1.Types[0].(*types.StructType).Flags)
		require.Equal(t, types.FlagValue, p1.Locals[0].(*types.StructType).Flags)
		require.Same(t, p1.Types[0], p1.Locals[0])
	})

	t.Run("round trip preserves value struct constants", func(t *testing.T) {
		typ := &types.StructType{Fields: []types.StructField{types.NewStructField(types.TypeI64(), types.WithName("a"))}, Flags: types.FlagValue}
		lit := &types.StructLiteral{Typ: typ, Fields: []types.Value{types.I64(1)}}
		p0 := program.New(nil, program.WithConstants(lit, &types.MapLiteral{
			Typ: types.NewMapType(typ, types.TypeI32()), Keys: []types.Value{lit}, Values: []types.Value{types.I32(2)},
		}))
		p1, err := program.Parse(strings.NewReader(p0.String()))
		require.NoError(t, err)
		require.Equal(t, p0.String(), p1.String())
		require.Equal(t, types.FlagValue, p1.Constants[0].(*types.StructLiteral).Typ.Flags)
	})

	t.Run("invalid tag", func(t *testing.T) {
		_, err := program.Parse(strings.NewReader(".code\n.tags\n0000:\tyield i32\n"))
		require.Error(t, err)
	})

	t.Run("round trip preserves constants", func(t *testing.T) {
		p0 := program.New(
			[]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
			program.WithConstants(
				types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
					Append(instr.MustNew(instr.I32_CONST, 42), instr.MustNew(instr.RETURN)).
					MustBuild(),
			),
		)
		p1, err := program.Parse(strings.NewReader(p0.String()))
		require.NoError(t, err)
		require.Equal(t, p0.Constants, p1.Constants)
	})

	t.Run("round trip preserves typed array constants", func(t *testing.T) {
		p0 := program.New(
			nil,
			program.WithConstants(
				types.TypedArray[bool]{true, false},
				types.TypedArray[int8]{-1, 2},
				types.TypedArray[int32]{-3, 4},
				types.TypedArray[int64]{-5, 6},
				types.TypedArray[float32]{1.25, -2.5},
				types.TypedArray[float64]{3.75, -4.5},
			),
		)
		p1, err := program.Parse(strings.NewReader(p0.String()))
		require.NoError(t, err)
		require.Equal(t, p0.Constants, p1.Constants)
	})

	t.Run("rejects an invalid typed array element", func(t *testing.T) {
		_, err := program.Parse(strings.NewReader(".code\nnop\n.constants\n0000:\t[]i32 []i32{1, x}\n"))
		require.ErrorContains(t, err, `element 1: invalid i32 literal "x"`)
	})

	t.Run("round trip preserves nested array constants", func(t *testing.T) {
		input := ".code\nnop\n.constants\n0000:\t[][][]i32 [][][]i32{[][]i32{[]i32{1, 2}, []i32{3, 4}}, [][]i32{[]i32{5, 6}, []i32{7, 8}}}\n"
		prog, err := program.Parse(strings.NewReader(input))
		require.NoError(t, err)
		require.Len(t, prog.Constants, 1)
		require.Equal(t, "[][][]i32", prog.Constants[0].Type().String())
		require.Equal(t, "[][][]i32{[][]i32{[]i32{1, 2}, []i32{3, 4}}, [][]i32{[]i32{5, 6}, []i32{7, 8}}}", prog.Constants[0].String())

		roundTrip, err := program.Parse(strings.NewReader(prog.String()))
		require.NoError(t, err)
		require.Equal(t, prog.Constants, roundTrip.Constants)
	})

	t.Run("round trip preserves struct and map constants", func(t *testing.T) {
		structType := types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeString()))
		first := &types.StructLiteral{Typ: structType, Fields: []types.Value{types.I32(1), types.String("one")}}
		second := &types.StructLiteral{Typ: structType, Fields: []types.Value{types.I32(2), types.String("two")}}
		mapType := types.NewMapType(types.TypeI32(), structType)
		p0 := program.New(nil, program.WithConstants(
			first,
			&types.MapLiteral{Typ: mapType, Keys: []types.Value{types.I32(1), types.I32(2)}, Values: []types.Value{first, second}},
		))
		p1, err := program.Parse(strings.NewReader(p0.String()))
		require.NoError(t, err)
		require.Equal(t, p0.Constants, p1.Constants)
	})

	t.Run("round trip preserves types", func(t *testing.T) {
		p0 := program.New(
			nil,
			program.WithTypes(types.NewArrayType(types.TypeI32()), types.NewStructType(
				types.NewStructField(types.TypeI32()),
				types.NewStructField(types.TypeF64()),
			)),
		)
		p1, err := program.Parse(strings.NewReader(p0.String()))
		require.NoError(t, err)
		require.Equal(t, p0.Types, p1.Types)
	})

	t.Run("round trip preserves string constants", func(t *testing.T) {
		p0 := program.New(
			nil,
			program.WithConstants(types.String("has  spaces, \"quotes\", a tab\t, a newline\n, and 한글")),
		)
		p1, err := program.Parse(strings.NewReader(p0.String()))
		require.NoError(t, err)
		require.Equal(t, p0.Constants, p1.Constants)
	})

	t.Run("named struct field colon is not an index prefix", func(t *testing.T) {
		// parseIndexed strips the "NNNN:" index Format writes. A struct field
		// name also carries a colon, so a hand-written line without an index
		// must not lose everything up to it.
		src := "\n.types\nstruct {value: i64; left: any}\n.code\n\tnop\n"
		prog, err := program.Parse(strings.NewReader(src))
		require.NoError(t, err)
		require.Len(t, prog.Types, 1)
		require.Equal(t, "struct {value: i64; left: any}", prog.Types[0].String())
	})

	t.Run("round trip preserves named struct fields", func(t *testing.T) {
		p0 := program.New(
			nil,
			program.WithTypes(types.NewStructType(
				types.NewStructField(types.TypeI64(), types.WithName("value")),
				types.NewStructField(types.TypeAny(), types.WithName("left")),
				types.NewStructField(types.TypeAny()),
			)),
		)
		p1, err := program.Parse(strings.NewReader(p0.String()))
		require.NoError(t, err)
		require.Equal(t, p0.Types, p1.Types)

		st := p1.Types[0].(*types.StructType)
		require.Equal(t, "value", st.Fields[0].Name)
		require.Equal(t, "left", st.Fields[1].Name)
		require.Empty(t, st.Fields[2].Name)
	})

	t.Run("round trip preserves handlers", func(t *testing.T) {
		p0 := program.New(
			[]instr.Instruction{instr.MustNew(instr.NOP)},
			program.WithHandlers(instr.Handler{Start: 0, End: 5, Catch: 10, Depth: 0}),
		)
		p1, err := program.Parse(strings.NewReader(p0.String()))
		require.NoError(t, err)
		require.Equal(t, p0.Handlers, p1.Handlers)
	})

	t.Run("round trip preserves positions and names", func(t *testing.T) {
		fn := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
			Append(instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN)).
			MustBuild()
		fn.Name = "f"
		fn.Positions = []instr.Position{{IP: 0, Source: 3}, {IP: 5, Source: 0}}
		p0 := program.New(
			[]instr.Instruction{instr.MustNew(instr.NOP), instr.MustNew(instr.NOP)},
			program.WithConstants(fn),
			program.WithPositions(instr.Position{IP: 0, Source: 7}, instr.Position{IP: 1, Source: 8}),
		)
		p1, err := program.Parse(strings.NewReader(p0.String()))
		require.NoError(t, err)
		require.Equal(t, p0.Positions, p1.Positions)
		require.Equal(t, p0.Constants, p1.Constants)
		require.Equal(t, "f", p1.Constants[0].(*types.Function).Name)
	})

	t.Run("round trip preserves all sections", func(t *testing.T) {
		p0 := program.New(
			[]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
			program.WithLocals(types.TypeI32()),
			program.WithGlobals(types.TypeAny()),
			program.WithConstants(
				types.NewFunctionBuilder(&types.FunctionType{
					Params:  []types.Type{types.TypeI32()},
					Returns: []types.Type{types.TypeI64()},
				}).
					Locals(types.TypeI32()).
					Append(instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN)).
					MustBuild(),
			),
			program.WithTypes(types.NewArrayType(types.TypeI32())),
			program.WithHandlers(instr.Handler{Start: 0, End: 10, Catch: 20, Depth: 1}),
		)
		p1, err := program.Parse(strings.NewReader(p0.String()))
		require.NoError(t, err)
		require.Equal(t, p0.Code, p1.Code)
		require.Equal(t, p0.Locals, p1.Locals)
		require.Equal(t, p0.Globals, p1.Globals)
		require.Equal(t, p0.Constants, p1.Constants)
		require.Equal(t, p0.Types, p1.Types)
		require.Equal(t, p0.Handlers, p1.Handlers)
	})

	t.Run("canonical section order", func(t *testing.T) {
		p0 := program.New(
			[]instr.Instruction{instr.MustNew(instr.NOP)},
			program.WithLocals(types.TypeI32()),
			program.WithGlobals(types.TypeAny()),
			program.WithConstants(types.I32(42)),
			program.WithTypes(types.TypeI64()),
			program.WithHandlers(instr.Handler{Start: 0, End: 5, Catch: 10, Depth: 0}),
		)
		output := p0.String()
		require.Contains(t, output, ".code\n")
		require.Contains(t, output, ".locals\n")
		require.Contains(t, output, ".globals\n")
		require.Contains(t, output, ".constants\n")
		require.Contains(t, output, ".types\n")
		require.Contains(t, output, ".handlers\n")

		codeIdx := strings.Index(output, ".code")
		localsIdx := strings.Index(output, ".locals")
		globalsIdx := strings.Index(output, ".globals")
		constantsIdx := strings.Index(output, ".constants")
		typesIdx := strings.Index(output, ".types")
		handlersIdx := strings.Index(output, ".handlers")
		require.Less(t, codeIdx, localsIdx)
		require.Less(t, localsIdx, globalsIdx)
		require.Less(t, globalsIdx, constantsIdx)
		require.Less(t, constantsIdx, typesIdx)
		require.Less(t, typesIdx, handlersIdx)
	})

	t.Run("rejects unknown section", func(t *testing.T) {
		_, err := program.Parse(strings.NewReader(".code\n.unknown\n0000:\tnop\n"))
		require.Error(t, err)
		require.Contains(t, err.Error(), "unknown section")
	})

	t.Run("rejects malformed position", func(t *testing.T) {
		_, err := program.Parse(strings.NewReader(".code\n0000:\tnop\n.positions\n0000:\tip=x source=1\n"))
		require.Error(t, err)
		require.Contains(t, err.Error(), ".positions")
	})

	t.Run("rejects duplicate section", func(t *testing.T) {
		_, err := program.Parse(strings.NewReader(".code\n.code\n0000:\tnop\n"))
		require.Error(t, err)
		require.Contains(t, err.Error(), "duplicate section")
	})

	t.Run("parse error includes section and line", func(t *testing.T) {
		_, err := program.Parse(strings.NewReader(".code\n0000:\tbad_opcode\n"))
		require.Error(t, err)
		require.Contains(t, err.Error(), ".code")
	})

	t.Run("accepts legacy format (code only)", func(t *testing.T) {
		p1, err := program.Parse(strings.NewReader("0000:\ti32.const 0x00000001\n0005:\ti32.const 0x00000002\n0010:\ti32.add\n"))
		require.NoError(t, err)
		require.Len(t, instr.Unmarshal(p1.Code), 3)
	})

	t.Run("ignores comments on every line", func(t *testing.T) {
		fn := types.NewFunctionBuilder(&types.FunctionType{
			Params:  []types.Type{types.TypeI32()},
			Returns: []types.Type{types.TypeI64()},
		}).
			Locals(types.TypeI32()).
			Append(instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN)).
			MustBuild()
		fn.Name = "f;g"
		fn.Positions = []instr.Position{{IP: 0, Source: 3}}
		p0 := program.New(
			[]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.BR_IF, 0), instr.MustNew(instr.NOP)},
			program.WithLocals(types.TypeI32()),
			program.WithGlobals(types.TypeAny()),
			program.WithConstants(fn, types.String("a;b\";c")),
			program.WithTypes(types.NewStructType(
				types.NewStructField(types.TypeI64(), types.WithName("value")),
				types.NewStructField(types.TypeAny(), types.WithName("left")),
			)),
			program.WithHandlers(instr.Handler{Start: 0, End: 5, Catch: 6, Depth: 0}),
			program.WithPositions(instr.Position{IP: 0, Source: 7}),
		)
		plain := p0.String()

		var commented strings.Builder
		commented.WriteString("; header \"quoted\" {brace\n")
		for _, line := range strings.Split(plain, "\n") {
			indent := line[:len(line)-len(strings.TrimLeft(line, "\t"))]
			commented.WriteString(indent + "; own line\n")
			commented.WriteString(line + " ; note \"x\" {\n")
		}

		want, err := program.Parse(strings.NewReader(plain))
		require.NoError(t, err)
		got, err := program.Parse(strings.NewReader(commented.String()))
		require.NoError(t, err)
		require.Equal(t, want, got)
		require.Equal(t, plain, got.String())
		require.Equal(t, "f;g", got.Constants[0].(*types.Function).Name)
		require.Equal(t, types.String("a;b\";c"), got.Constants[1])
	})

	t.Run("keeps the handlers of a function", func(t *testing.T) {
		b := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32())
		fn := b.Emit(instr.I32_CONST, 1).Emit(instr.RETURN).MustBuild()
		fn.Handlers = []instr.Handler{{Start: 0, End: 5, Catch: 5, Depth: 1}, {Start: 0, End: 6, Catch: 5, Depth: 0}}

		got, err := program.Parse(strings.NewReader(program.New(nil, program.WithConstants(fn)).String()))
		require.NoError(t, err)
		require.Equal(t, fn.Handlers, got.Constants[0].(*types.Function).Handlers)
		require.Equal(t, fn.Locals, got.Constants[0].(*types.Function).Locals)
	})

	t.Run("takes the lines ahead of the first header as code", func(t *testing.T) {
		got, err := program.Parse(strings.NewReader("nop\n.locals\ni32\n"))
		require.NoError(t, err)
		require.Len(t, instr.Unmarshal(got.Code), 1)
		require.Equal(t, []types.Type{types.TypeI32()}, got.Locals)

		got, err = program.Parse(strings.NewReader("; c\n\n.code\nnop\n"))
		require.NoError(t, err)
		require.Len(t, instr.Unmarshal(got.Code), 1)

		_, err = program.Parse(strings.NewReader("; c\n\nnop\n.code\nnop\n"))
		require.ErrorContains(t, err, "line 4: duplicate section .code (first at line 3)")

		_, err = program.Parse(strings.NewReader("\n\nbogus\n"))
		require.ErrorContains(t, err, "line 3: unknown mnemonic")
	})

	t.Run("keeps struct field names that are not identifiers", func(t *testing.T) {
		typ := types.NewStructType(
			types.NewStructField(types.TypeI32(), types.WithName("a b; c}")),
			types.NewStructField(types.TypeString(), types.WithName("d\"e")),
		)
		value := &types.StructLiteral{Typ: typ, Fields: []types.Value{types.I32(1), types.String("x")}}
		prog := program.New(nil, program.WithTypes(typ), program.WithConstants(value))

		got, err := program.Parse(strings.NewReader(prog.String()))
		require.NoError(t, err)
		require.Equal(t, prog.String(), got.String())
		require.Equal(t, typ.String(), got.Types[0].String())
	})

	t.Run("comment-only text is an empty program", func(t *testing.T) {
		got, err := program.Parse(strings.NewReader("; nothing\n\t; here\n"))
		require.NoError(t, err)
		require.Equal(t, program.New(nil), got)
	})

	t.Run("comment lines keep error line numbers", func(t *testing.T) {
		_, err := program.Parse(strings.NewReader(".code ; first\n; comment\n.code\n"))
		require.ErrorContains(t, err, "line 3: duplicate section .code (first at line 1)")

		_, err = program.Parse(strings.NewReader("; c\n\n.code\nnop\n; d\n\nbogus\n"))
		require.ErrorContains(t, err, ".code (line 3): line 4: unknown mnemonic")
	})

	t.Run("long code line", func(t *testing.T) {
		parsed, err := program.Parse(strings.NewReader("i32.const" + strings.Repeat(" ", 70_000) + "1\n"))
		require.NoError(t, err)
		require.Equal(t, program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1)}).String(), parsed.String())
	})

	t.Run("code line limit", func(t *testing.T) {
		prefix, suffix := "i32.const ", "1"
		line := prefix + strings.Repeat(" ", parseLineLimit-len(prefix)-len(suffix)-1) + suffix
		parsed, err := program.Parse(strings.NewReader(line))
		require.NoError(t, err)
		require.Equal(t, program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1)}).String(), parsed.String())
	})

	t.Run("canonicalizes structurally equal struct types", func(t *testing.T) {
		fnType := &types.FunctionType{
			Params:  []types.Type{types.NewStructType(types.NewStructField(types.TypeI64()))},
			Returns: []types.Type{types.NewStructType(types.NewStructField(types.TypeI64()))},
		}
		p0 := program.New(
			nil,
			program.WithTypes(
				types.NewStructType(types.NewStructField(types.TypeI64())),
				types.NewArrayType(types.NewStructType(types.NewStructField(types.TypeI64()))),
			),
			program.WithConstants(
				types.NewFunctionBuilder(fnType).Append(instr.MustNew(instr.NOP)).MustBuild(),
			),
		)
		p1, err := program.Parse(strings.NewReader(p0.String()))
		require.NoError(t, err)

		structType := p1.Types[0].(*types.StructType)
		arrType := p1.Types[1].(*types.ArrayType)
		require.Same(t, structType, arrType.Elem)

		fn := p1.Constants[0].(*types.Function)
		require.Same(t, structType, fn.Typ.Params[0])
		require.Same(t, structType, fn.Typ.Returns[0])
	})

	t.Run("keeps struct types that differ only in field names distinct", func(t *testing.T) {
		src := "\n.types\nstruct {x: i64}\nstruct {y: i64}\nstruct {x: i64}\n.code\n\tnop\n"
		prog, err := program.Parse(strings.NewReader(src))
		require.NoError(t, err)
		require.NotSame(t, prog.Types[0], prog.Types[1])
		require.Same(t, prog.Types[0], prog.Types[2])
		require.Equal(t, "struct {y: i64}", prog.Types[1].String())
	})

	t.Run("round trip preserves symbols and a body-less constant", func(t *testing.T) {
		decl := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeAny()}}, Name: "task.spawn"}
		impl := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).
			Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.RETURN)).
			MustBuild()
		p0 := program.New(nil,
			program.WithConstants(decl, impl),
			program.WithGlobals(types.TypeI32()),
			program.WithTags(&types.Tag{Name: "await", Type: &types.FunctionType{}}),
		)
		p0.Imports = []program.Symbol{{Name: "task.spawn", Space: instr.SpaceConst, Index: 0}, {Name: "task.await", Space: instr.SpaceTag, Index: 0}}
		p0.Exports = []program.Symbol{{Name: "main run", Space: instr.SpaceConst, Index: 1}, {Name: "main.state", Space: instr.SpaceGlobal, Index: 0}}

		p1, err := program.Parse(strings.NewReader(p0.String()))
		require.NoError(t, err)
		require.Equal(t, p0.Imports, p1.Imports)
		require.Equal(t, p0.Exports, p1.Exports)
		require.Equal(t, p0.String(), p1.String())
		require.Empty(t, p1.Constants[0].(*types.Function).Code)
	})

	t.Run("round trip preserves origins", func(t *testing.T) {
		p0 := program.New(nil)
		p0.Origins = []program.Origin{{}, {Constants: 2, Globals: 1, Tags: 3}}
		p1, err := program.Parse(strings.NewReader(p0.String()))
		require.NoError(t, err)
		require.Equal(t, p0.Origins, p1.Origins)
		require.Equal(t, p0.String(), p1.String())
	})

	t.Run("rejects a malformed origin", func(t *testing.T) {
		for _, src := range []string{
			".origins\n0000:\tconstants\n",
			".origins\n0000:\tconstants=x\n",
			".origins\n0000:\tconstants=-1\n",
			".origins\n0000:\tbogus=1\n",
		} {
			_, err := program.Parse(strings.NewReader(src))
			require.Error(t, err, src)
		}
	})

	t.Run("rejects a malformed symbol", func(t *testing.T) {
		for _, src := range []string{
			".imports\n0000:\tconst 0\n",
			".exports\n0000:\tbogus 0 name\n",
			".exports\n0000:\tconst x name\n",
			".imports\n0000:\tconst -1 name\n",
		} {
			_, err := program.Parse(strings.NewReader(src))
			require.Error(t, err, src)
		}
	})

	t.Run("oversized code line", func(t *testing.T) {
		prefix, suffix := "i32.const ", "1"
		line := prefix + strings.Repeat(" ", parseLineLimit+1-len(prefix)-len(suffix)) + suffix
		_, err := program.Parse(strings.NewReader(line))
		require.Error(t, err)
		require.Contains(t, err.Error(), "exceeds maximum allowed size")
	})
}

func FuzzParseProgram(f *testing.F) {
	f.Add(program.New([]instr.Instruction{instr.MustNew(instr.NOP)}).String())
	f.Add(program.New(
		[]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.DROP)}, program.WithConstants(types.String("value")), program.WithLocals(types.TypeI32()), program.WithGlobals(types.TypeAny()), program.WithTypes(types.NewArrayType(types.TypeI32())),
	).String())
	f.Add(program.New(
		[]instr.Instruction{instr.MustNew(instr.NOP)},
		program.WithConstants(types.String("has  spaces, \"quotes\", and a \t tab")),
		program.WithTypes(types.NewStructType(
			types.NewStructField(types.TypeI64(), types.WithName("value")),
			types.NewStructField(types.TypeAny(), types.WithName("left")),
		)),
	).String())
	f.Add(func() string {
		prog := program.New(nil, program.WithConstants(&types.Function{Typ: &types.FunctionType{}}))
		prog.Imports = []program.Symbol{{Name: "a b", Space: instr.SpaceConst, Index: 0}}
		prog.Exports = []program.Symbol{{Name: "main", Space: instr.SpaceConst, Index: 0}}
		prog.Origins = []program.Origin{{}, {Constants: 1}}
		return prog.String()
	}())
	f.Add("invalid")

	f.Fuzz(func(t *testing.T, text string) {
		if len(text) > 64<<10 {
			t.Skip()
		}
		prog, err := program.Parse(strings.NewReader(text))
		if err != nil {
			return
		}
		roundTrip, err := program.Parse(strings.NewReader(prog.String()))
		require.NoError(t, err)
		require.Equal(t, prog.String(), roundTrip.String())
	})
}
