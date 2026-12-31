package types_test

import (
	"strings"
	"testing"

	"github.com/siyul-park/minivm/instr"
	types "github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

func TestParseFunction(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  *types.Function
	}{
		{
			name: "no locals",
			want: types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
				Append(instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.RETURN)).
				MustBuild(),
		},
		{
			name: "with locals",
			want: types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).
				Locals(types.TypeI32(), types.TypeI64()).
				Append(instr.MustNew(instr.I32_CONST, 42), instr.MustNew(instr.RETURN)).
				MustBuild(),
		},
		{
			name: "with captures and locals",
			want: types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
				Captures(types.TypeI32(), types.TypeAny()).
				Locals(types.TypeI64()).
				Append(instr.MustNew(instr.I32_CONST, 42), instr.MustNew(instr.RETURN)).
				MustBuild(),
		},
		{
			name:  "no offset prefix",
			lines: []string{"func() i32", "i32.const 42", "return"},
			want: types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
				Append(instr.MustNew(instr.I32_CONST, 42), instr.MustNew(instr.RETURN)).
				MustBuild(),
		},
		{
			name:  "no offset prefix with locals",
			lines: []string{"func(i32) i32", "i32", "i64", "i32.const 42", "return"},
			want: types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).
				Locals(types.TypeI32(), types.TypeI64()).
				Append(instr.MustNew(instr.I32_CONST, 42), instr.MustNew(instr.RETURN)).
				MustBuild(),
		},
		{
			name:  "captures before locals",
			lines: []string{"func() i32", "capture i32", "capture any", "i64", "i32.const 42", "return"},
			want: types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
				Captures(types.TypeI32(), types.TypeAny()).
				Locals(types.TypeI64()).
				Append(instr.MustNew(instr.I32_CONST, 42), instr.MustNew(instr.RETURN)).
				MustBuild(),
		},
		{
			name:  "name and positions before locals",
			lines: []string{"func() i32", "name \"a b\"", "capture i32", "position ip=0 source=7", "position ip=5 source=0", "i64", "i32.const 42", "return"},
			want: func() *types.Function {
				fn := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
					Captures(types.TypeI32()).
					Locals(types.TypeI64()).
					Append(instr.MustNew(instr.I32_CONST, 42), instr.MustNew(instr.RETURN)).
					MustBuild()
				fn.Name = "a b"
				fn.Positions = []instr.Position{{IP: 0, Source: 7}, {IP: 5, Source: 0}}
				return fn
			}(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines := tt.lines
			if lines == nil {
				lines = strings.Split(strings.TrimRight(tt.want.String(), "\n"), "\n")
			}
			fn, err := types.ParseFunction(lines)
			require.NoError(t, err, lines[0])
			require.NotNil(t, fn, lines[0])
			require.Equal(t, tt.want.String(), fn.String(), lines[0])
			require.Equal(t, tt.want.Name, fn.Name)
			require.Equal(t, tt.want.Positions, fn.Positions)
		})
	}

	for name, lines := range map[string][]string{
		"bad name":     {"func()", "name unquoted", "return"},
		"bad position": {"func()", "position ip=0", "return"},
	} {
		t.Run("rejects "+name, func(t *testing.T) {
			_, err := types.ParseFunction(lines)
			require.Error(t, err)
		})
	}
}

func TestParse(t *testing.T) {
	nested := types.NewStructType(
		types.NewStructField(types.NewStructType(
			types.NewStructField(types.TypeI32(), types.WithName("x")),
			types.NewStructField(types.TypeI32(), types.WithName("y")),
		), types.WithName("a")),
		types.NewStructField(types.TypeI32(), types.WithName("b")),
	)
	named := types.NewStructType(
		types.NewStructField(types.TypeI64(), types.WithName("value")),
		types.NewStructField(types.TypeAny(), types.WithName("left")),
		types.NewStructField(types.TypeAny()),
	)

	i32 := types.TypeI32()
	pair := &types.FunctionType{Params: []types.Type{i32, i32}, Returns: []types.Type{i32}}
	folds := &types.FunctionType{Params: []types.Type{pair, i32}, Returns: []types.Type{i32}}
	deep := &types.FunctionType{Params: []types.Type{folds, i32}, Returns: []types.Type{pair, i32}}
	fields := types.NewStructType(types.NewStructField(deep, types.WithName("f")), types.NewStructField(pair, types.WithName("g")))
	containers := &types.FunctionType{Params: []types.Type{types.NewArrayType(pair), types.NewMapType(types.TypeString(), folds), fields}}

	// Names that are not identifiers carry every delimiter of a type string.
	var odd []types.StructField
	for _, name := range []string{"a b", "a: b", "a;b", "a}b", "a)b", "a]b", "a,b", "a(b", "a{b", `a"b`, "a\nb", "1x"} {
		odd = append(odd, types.NewStructField(types.TypeI32(), types.WithName(name)))
	}
	quoted := types.NewStructType(odd...)
	params := &types.FunctionType{Params: []types.Type{quoted, types.TypeI32()}, Returns: []types.Type{quoted, types.TypeAny()}}
	keyed := types.NewMapType(quoted, types.NewContinuationType(params))

	tests := []struct {
		input   string
		want    types.Type
		wantErr bool
	}{
		{"i1", types.TypeI1(), false},
		{"i8", types.TypeI8(), false},
		{"i32", types.TypeI32(), false},
		{"i64", types.TypeI64(), false},
		{"f32", types.TypeF32(), false},
		{"f64", types.TypeF64(), false},
		{"any", types.TypeAny(), false},
		{"string", types.TypeString(), false},
		{"[]i8", types.NewArrayType(types.TypeI8()), false},
		{"[]i32", types.NewArrayType(types.TypeI32()), false},
		{"[]f64", types.NewArrayType(types.TypeF64()), false},
		{"map[i32]string", types.NewMapType(types.TypeI32(), types.TypeString()), false},
		{"map[string][]i32", types.NewMapType(types.TypeString(), types.NewArrayType(types.TypeI32())), false},
		{"map[[]i32]f64", types.NewMapType(types.NewArrayType(types.TypeI32()), types.TypeF64()), false},
		{"cont[func()]", types.NewContinuationType(&types.FunctionType{}), false},
		{"cont[func(i32) i64]", types.NewContinuationType(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI64()}}), false},
		{"cont[]", nil, true},
		{"cont[i32]", nil, true},
		{"cont[func()", nil, true},
		{"func()", &types.FunctionType{}, false},
		{"func(i32) i64", &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI64()}}, false},
		{"func(i32, f64) i32", &types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeF64()}, Returns: []types.Type{types.TypeI32()}}, false},
		{"func(i32) (i32, i64)", &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32(), types.TypeI64()}}, false},
		{"struct {i32; f64}", types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeF64())), false},
		{"struct {value: i64; any}", types.NewStructType(types.NewStructField(types.TypeI64(), types.WithName("value")), types.NewStructField(types.TypeAny())), false},
		{"struct[value] {i64; i64}", &types.StructType{Fields: []types.StructField{types.NewStructField(types.TypeI64()), types.NewStructField(types.TypeI64())}, Flags: types.FlagValue}, false},
		{"struct[value] {}", &types.StructType{Flags: types.FlagValue}, false},
		{"map[struct[value] {a: struct[value] {i32}}]i32", types.NewMapType(&types.StructType{Fields: []types.StructField{types.NewStructField(&types.StructType{Fields: []types.StructField{types.NewStructField(types.TypeI32())}, Flags: types.FlagValue}, types.WithName("a"))}, Flags: types.FlagValue}, types.TypeI32()), false},
		{"struct[] {i32}", nil, true},
		{"struct[other] {i32}", nil, true},
		{"struct[value,other] {i32}", nil, true},
		{"struct[value,value] {i32}", nil, true},
		{"struct[value]", nil, true},
		{"struct[value {i32}", nil, true},
		{"ref", nil, true},
		{"map[]i32", nil, true},
		{"map[i32]", nil, true},
		{"iterator[]", nil, true},
		{"iterator[i32", nil, true},
		{"bad", nil, true},
		// A nested struct carries its own ";" separators, so the field split must track brace depth.
		{nested.String(), nested, false},
		// StructType.Equals ignores field names; String equality below pins them.
		{named.String(), named, false},
		// A comma inside a nested type separates nothing of the outer one.
		{deep.String(), deep, false},
		{containers.String(), containers, false},
		{quoted.String(), quoted, false},
		{params.String(), params, false},
		{keyed.String(), keyed, false},
		{`struct {"a b" i32}`, nil, true},
		// "notaname" is not followed by ": ", so it must not be read as a field name.
		{"struct {notaname i32}", nil, true},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := types.Parse(tt.input)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.True(t, tt.want.Equals(got))
			require.Equal(t, tt.want.String(), got.String())
		})
	}
}

func FuzzParseType(f *testing.F) {
	for _, value := range []string{
		"i32",
		"[]ref",
		"map[string][]i32",
		"iterator[map[i64]f32]",
		"func(i32, ref) (i64, f32)",
		"struct {i32; []ref}",
		"struct {value: i64; left: any; right: any}",
		"struct[value] {i64; i64}",
		"invalid",
	} {
		f.Add(value)
	}

	f.Fuzz(func(t *testing.T, value string) {
		if len(value) > 4096 {
			t.Skip()
		}
		typ, err := types.Parse(value)
		if err != nil {
			return
		}
		roundTrip, err := types.Parse(typ.String())
		require.NoError(t, err)
		require.True(t, typ.Equals(roundTrip))
	})
}

func FuzzParseFunction(f *testing.F) {
	f.Add("func()\n")
	f.Add("func() i32\n0000:\ti32.const 0x0000002A\n0005:\treturn\n")
	f.Add("func(i32) i32\ni64\ni32.const 42\nreturn")
	f.Add("invalid")

	f.Fuzz(func(t *testing.T, value string) {
		if len(value) > 4096 {
			t.Skip()
		}
		lines := strings.Split(strings.TrimSuffix(value, "\n"), "\n")
		fn, err := types.ParseFunction(lines)
		if err != nil {
			return
		}
		roundTrip, err := types.ParseFunction(strings.Split(strings.TrimSuffix(fn.String(), "\n"), "\n"))
		require.NoError(t, err)
		require.Equal(t, fn.String(), roundTrip.String())
	})
}
