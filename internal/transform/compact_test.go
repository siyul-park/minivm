package transform_test

import (
	"context"
	"testing"

	"github.com/siyul-park/minivm/instr"
	transform "github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

// inert takes and returns nothing.
var inert = types.NewFunction(&types.FunctionType{}, nil, []instr.Instruction{instr.MustNew(instr.RETURN)})

func TestNewCompactPass(t *testing.T) {
	require.NotNil(t, transform.NewCompactPass())
}

func TestCompactPass_Run(t *testing.T) {
	tests := []struct {
		name      string
		program   *program.Program
		expected  *program.Program
		preserved pass.Preserved
		run       bool
		want      types.Value
	}{
		{
			name: "a function only closure.new names",
			program: program.New(
				[]instr.Instruction{instr.MustNew(instr.CLOSURE_NEW, 1)},
				program.WithConstants(types.String("unused"), inert)),
			expected: program.New(
				[]instr.Instruction{instr.MustNew(instr.CLOSURE_NEW, 0)},
				program.WithConstants(inert))},
		{
			name:      "already compact",
			program:   program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1)}),
			preserved: pass.All,
		},
		{
			name: "comparable constants",
			program: program.New(
				[]instr.Instruction{
					instr.MustNew(instr.CONST_GET, 1),
					instr.MustNew(instr.CONST_GET, 2)},
				program.WithConstants(types.String("foo"), types.String("bar"), types.String("bar"))),
			expected: program.New(
				[]instr.Instruction{
					instr.Marshal([]instr.Instruction{
						instr.MustNew(instr.CONST_GET, 0),
						instr.MustNew(instr.CONST_GET, 0)})},
				program.WithConstants(types.String("bar")))},
		{
			name: "equivalent types",
			program: program.New(
				[]instr.Instruction{
					instr.MustNew(instr.STRUCT_NEW_DEFAULT, 0),
					instr.MustNew(instr.STRUCT_NEW_DEFAULT, 1)},
				program.WithTypes(
					types.NewStructType(types.NewStructField(types.TypeF64())),
					types.NewStructType(types.NewStructField(types.TypeF64())))),
			expected: program.New(
				[]instr.Instruction{
					instr.Marshal([]instr.Instruction{
						instr.MustNew(instr.STRUCT_NEW_DEFAULT, 0),
						instr.MustNew(instr.STRUCT_NEW_DEFAULT, 0)})},
				program.WithTypes(types.NewStructType(types.NewStructField(types.TypeF64()))))},
		{
			name: "struct types differing only in field names",
			program: program.New(
				[]instr.Instruction{
					instr.MustNew(instr.STRUCT_NEW_DEFAULT, 0),
					instr.MustNew(instr.STRUCT_NEW_DEFAULT, 1)},
				program.WithTypes(
					types.NewStructType(types.StructField{Name: "x", Type: types.TypeF64()}),
					types.NewStructType(types.StructField{Name: "y", Type: types.TypeF64()}))),
			preserved: pass.All,
		},
		{
			name: "exported constant no code reads survives and its symbol follows",
			program: func() *program.Program {
				prog := program.New(nil, program.WithConstants(types.String("unused"), types.String("kept")))
				prog.Exports = []program.Symbol{{Name: "kept", Space: instr.SpaceConst, Index: 1}}
				return prog
			}(),
			expected: func() *program.Program {
				prog := program.New(nil, program.WithConstants(types.String("unused"), types.String("kept")))
				prog.Constants = prog.Constants[1:]
				prog.Exports = []program.Symbol{{Name: "kept", Space: instr.SpaceConst, Index: 0}}
				return prog
			}(),
		},
		{
			name: "imported declaration survives and its symbol follows",
			program: func() *program.Program {
				prog := program.New(nil, program.WithConstants(types.String("unused"), &types.Function{Typ: &types.FunctionType{}}))
				prog.Imports = []program.Symbol{{Name: "f", Space: instr.SpaceConst, Index: 1}}
				return prog
			}(),
			expected: func() *program.Program {
				prog := program.New(nil, program.WithConstants(&types.Function{Typ: &types.FunctionType{}}))
				prog.Imports = []program.Symbol{{Name: "f", Space: instr.SpaceConst, Index: 0}}
				return prog
			}(),
		},
		{
			name: "origins boundary moves with compaction",
			program: func() *program.Program {
				prog := program.New(
					[]instr.Instruction{instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CONST_GET, 2)},
					program.WithConstants(types.String("a"), types.String("b"), types.String("c")))
				prog.Origins = []program.Origin{{}, {Constants: 2, Globals: 1, Tags: 1}}
				return prog
			}(),
			expected: func() *program.Program {
				prog := program.New(
					[]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1)},
					program.WithConstants(types.String("b"), types.String("c")))
				prog.Origins = []program.Origin{{}, {Constants: 1, Globals: 1, Tags: 1}}
				return prog
			}(),
		},
		{
			name: "all type operands",
			program: program.New(
				[]instr.Instruction{
					instr.MustNew(instr.REF_TEST, 0),
					instr.MustNew(instr.REF_CAST, 1),
					instr.MustNew(instr.MAP_NEW_DEFAULT, 2)},
				program.WithTypes(types.TypeString(), types.TypeError(), types.NewMapType(types.TypeI32(), types.TypeI32()))),
			expected: program.New(
				[]instr.Instruction{
					instr.MustNew(instr.REF_TEST, 0),
					instr.MustNew(instr.REF_CAST, 1),
					instr.MustNew(instr.MAP_NEW_DEFAULT, 2)},
				program.WithTypes(types.TypeString(), types.TypeError(), types.NewMapType(types.TypeI32(), types.TypeI32()))),
			preserved: pass.All,
		},
		{
			name: "uncomparable constants",
			program: program.New(
				[]instr.Instruction{
					instr.MustNew(instr.CONST_GET, 0),
					instr.MustNew(instr.CONST_GET, 1)},
				program.WithConstants(
					types.TypedArray[float64]{1},
					types.TypedArray[float64]{1})),
			expected: program.New(
				[]instr.Instruction{
					instr.MustNew(instr.CONST_GET, 0),
					instr.MustNew(instr.CONST_GET, 1)},
				program.WithConstants(
					types.TypedArray[float64]{1},
					types.TypedArray[float64]{1})),
			preserved: pass.All,
		},
		{
			name: "nil constants",
			program: program.New(
				[]instr.Instruction{
					instr.MustNew(instr.CONST_GET, 0),
					instr.MustNew(instr.CONST_GET, 1)},
				program.WithConstants([]types.Value{nil, nil}...)),
			expected: program.New(
				[]instr.Instruction{
					instr.MustNew(instr.CONST_GET, 0),
					instr.MustNew(instr.CONST_GET, 0)},
				program.WithConstants([]types.Value{nil}...))},
		{
			name: "preserves execution",
			program: program.New(
				[]instr.Instruction{
					instr.MustNew(instr.CONST_GET, 0),
					instr.MustNew(instr.CONST_GET, 1),
					instr.MustNew(instr.I32_ADD)},
				program.WithConstants(types.I32(21), types.I32(21))),
			preserved: pass.None,
			run:       true,
		},
		{
			name: "function nested in a literal",
			program: func() *program.Program {
				fnType := &types.FunctionType{Returns: []types.Type{types.TypeI32()}}
				nested := types.NewFunctionBuilder(fnType).
					Append(instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.RETURN)).
					MustBuild()
				lit := &types.ArrayLiteral{Typ: types.NewArrayType(fnType), Elems: []types.Value{nested}}
				return program.New([]instr.Instruction{
					instr.MustNew(instr.CONST_GET, 1),
					instr.MustNew(instr.I32_CONST, 0),
					instr.MustNew(instr.ARRAY_GET),
					instr.MustNew(instr.CALL),
				}, program.WithConstants(types.String("unused"), lit, types.I32(7)))
			}(),
			preserved: pass.None,
			run:       true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actual := tt.program
			var want types.Value
			if tt.run {
				before := interp.MustNew(actual, interp.WithTick(1))
				defer before.Close()
				require.NoError(t, before.Run(context.Background()))
				var err error
				want, err = before.Pop()
				require.NoError(t, err)
			}

			preserved, err := transform.NewCompactPass().Run(pass.NewManager(), actual)
			require.NoError(t, err)
			require.Equal(t, tt.preserved, preserved)
			if tt.expected != nil {
				require.Equal(t, tt.expected, actual)
			}
			if !tt.run {
				return
			}

			after := interp.MustNew(actual, interp.WithTick(1))
			defer after.Close()
			require.NoError(t, after.Run(context.Background()))
			got, err := after.Pop()
			require.NoError(t, err)
			require.Equal(t, want, got)
		})
	}
}
