package transform_test

import (
	"testing"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

// stack is a transform.Stack, listed bottom first.
type stack []transform.Static

func (s stack) Depth() int                     { return len(s) }
func (s stack) Operand(i int) transform.Static { return s[len(s)-1-i] }

func TestJoin(t *testing.T) {
	require.Equal(t, types.KindI64, transform.Join(types.KindI64, types.KindI64))
	require.Equal(t, types.KindRef, transform.Join(types.KindI32, types.KindF64))
}

func TestDelivered(t *testing.T) {
	cont := &types.FunctionType{Returns: []types.Type{types.TypeI32()}}
	tag := &types.Tag{Type: &types.FunctionType{Params: []types.Type{types.TypeI64()}, Returns: []types.Type{types.TypeF64()}}}

	got := transform.Delivered(cont, tag)

	require.Equal(t, &types.FunctionType{Params: []types.Type{types.TypeF64()}, Returns: []types.Type{types.TypeI32()}}, got)
}

func TestModule_Constant(t *testing.T) {
	wide := types.I64(1 << 60)
	record := types.NewStructType()
	module := transform.Module{
		Constants: []types.Boxed{types.BoxI32(7), types.BoxRef(1), types.BoxRef(2)},
		Objects:   transform.Objects{1: {I64: &wide}, 2: {Type: record}},
	}
	for _, tt := range []struct {
		name  string
		index int
		want  transform.Static
		word  uint64
	}{
		{"an i32 is known", 0, transform.Static{Kind: types.KindI32, Int: 7, Const: true}, 7},
		{"a wide i64 is its value", 1, transform.Static{Kind: types.KindI64}, 1 << 60},
		{"a cell is its reference and type", 2, transform.Static{Kind: types.KindRef, Ref: 2, Type: record}, uint64(types.BoxRef(2))},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, word, ok := module.Constant(tt.index)
			require.True(t, ok)
			require.Equal(t, tt.want, got)
			require.Equal(t, tt.word, word)
		})
	}
	t.Run("fails past the pool", func(t *testing.T) {
		_, _, ok := module.Constant(3)
		require.False(t, ok)
	})
}

func TestModule_Step(t *testing.T) {
	i32, i64, str := types.TypeI32(), types.TypeI64(), types.TypeString()
	floats := types.NewArrayType(types.TypeF64())
	record := types.NewStructType(types.NewStructField(i32), types.NewStructField(str))
	counts := types.NewMapType(str, i64)
	fn := &types.FunctionType{Params: []types.Type{i32}, Returns: []types.Type{str}}
	body := &types.Function{Typ: fn, Captures: []types.Type{i32}}
	tag := &types.Tag{Type: &types.FunctionType{Params: []types.Type{i32}, Returns: []types.Type{str}}}
	module := transform.Module{
		Types:   []types.Type{floats, record, counts},
		Tags:    []*types.Tag{tag},
		Objects: transform.Objects{3: {Type: floats}, 4: {Function: body}},
	}

	n := transform.Static{Kind: types.KindI32}
	k := transform.Static{Kind: types.KindI32, Int: 1, Const: true}
	ref := func(typ types.Type) transform.Static { return transform.Static{Kind: types.KindRef, Type: typ} }
	of := func(kind types.Kind) transform.Static { return transform.Static{Kind: kind} }

	for _, tt := range []struct {
		name  string
		inst  instr.Instruction
		stack stack
		pops  int
		out   []types.Type
	}{
		{"arithmetic takes and yields the declared kinds", instr.MustNew(instr.I32_ADD), stack{n, n}, 2, []types.Type{i32}},
		{"a comparison yields an i1", instr.MustNew(instr.I32_LT_S), stack{n, n}, 2, []types.Type{types.TypeI1()}},
		{"an overflow check yields the value and the flag", instr.MustNew(instr.I32_ADD_OVF_S), stack{n, n}, 2, []types.Type{i32, types.TypeI1()}},
		{"a bitwise operation keeps the kind tag its exact operands share", instr.MustNew(instr.I32_AND), stack{of(types.KindI1), of(types.KindI1)}, 2, []types.Type{types.TypeI1()}},
		{"a bitwise operation of an inexact operand yields an i32", instr.MustNew(instr.I32_AND), stack{of(types.KindI1), {Kind: types.KindI1, Inexact: true}}, 2, []types.Type{i32}},
		{"select keeps the type its arms share", instr.MustNew(instr.SELECT), stack{ref(str), ref(str), n}, 3, []types.Type{str}},
		{"select of arms of two kinds yields a result known only at run time", instr.MustNew(instr.SELECT), stack{of(types.KindF64), of(types.KindI64), n}, 3, []types.Type{nil}},
		{"an array read yields the element of its declared type", instr.MustNew(instr.ARRAY_GET), stack{ref(floats), n}, 2, []types.Type{types.TypeF64()}},
		{"an array read of a constant yields the element of its cell", instr.MustNew(instr.ARRAY_GET), stack{{Kind: types.KindRef, Ref: 3}, n}, 2, []types.Type{types.TypeF64()}},
		{"an array read of an unknown array yields a result known only at run time", instr.MustNew(instr.ARRAY_GET), stack{ref(nil), n}, 2, []types.Type{nil}},
		{"a field read of a constant index yields the field", instr.MustNew(instr.STRUCT_GET), stack{ref(record), k}, 2, []types.Type{str}},
		{"a field read of a computed index yields a result known only at run time", instr.MustNew(instr.STRUCT_GET), stack{ref(record), n}, 2, []types.Type{nil}},
		{"a map lookup yields the element and whether it was there", instr.MustNew(instr.MAP_LOOKUP), stack{ref(counts), ref(str)}, 2, []types.Type{i64, types.TypeI1()}},
		{"a change to a value reference keeps the operand's type", instr.MustNew(instr.REF_TO_VALUE), stack{ref(record)}, 1, []types.Type{record}},
		{"a change to a pointer of an unknown reference yields any", instr.MustNew(instr.REF_TO_POINTER), stack{ref(nil)}, 1, []types.Type{types.TypeAny()}},
		{"a cast of a reference yields the type it names", instr.MustNew(instr.REF_CAST, 1), stack{ref(nil)}, 1, []types.Type{record}},
		{"an array of a constant count takes its elements", instr.MustNew(instr.ARRAY_NEW, 0), stack{of(types.KindF64), k}, 2, []types.Type{floats}},
		{"an array of a constant count of zero takes its count alone", instr.MustNew(instr.ARRAY_NEW, 0), stack{{Kind: types.KindI32, Const: true}}, 1, []types.Type{floats}},
		{"a struct takes a value per field", instr.MustNew(instr.STRUCT_NEW, 1), stack{n, ref(str)}, 2, []types.Type{record}},
		{"a default map takes a capacity", instr.MustNew(instr.MAP_NEW_DEFAULT, 2), stack{n}, 1, []types.Type{counts}},
		{"an error payload is known only at run time", instr.MustNew(instr.ERROR_GET), stack{ref(nil)}, 1, []types.Type{nil}},
		{"a call takes the callee and its params and yields its returns", instr.MustNew(instr.CALL), stack{n, ref(fn)}, 2, []types.Type{str}},
		{"a closure takes the captures of its function", instr.MustNew(instr.CLOSURE_NEW), stack{n, {Kind: types.KindRef, Ref: 4}}, 2, []types.Type{fn}},
		{"a suspension takes the params of its tag and yields its returns", instr.MustNew(instr.SUSPEND, 0), stack{n}, 1, []types.Type{str}},
		{"a resumption takes the params of the continuation", instr.MustNew(instr.RESUME, 0, 0), stack{n, ref(types.NewContinuationType(fn))}, 2, []types.Type{str}},
		{"a thrown resumption takes the exception", instr.MustNew(instr.RESUME_THROW, 0, 0), stack{ref(nil), ref(types.NewContinuationType(fn))}, 2, []types.Type{str}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			eff, ok := module.Step(tt.inst, tt.stack)
			require.True(t, ok)
			require.Equal(t, tt.pops, eff.Pops)
			require.Equal(t, tt.out, eff.Yields)
		})
	}

	for _, tt := range []struct {
		name  string
		inst  instr.Instruction
		stack stack
	}{
		{"too few operands", instr.MustNew(instr.I32_ADD), stack{n}},
		{"an operand of another kind", instr.MustNew(instr.I32_ADD), stack{ref(nil), n}},
		{"a callee of an unknown type", instr.MustNew(instr.CALL), stack{ref(nil)}},
		{"an array of a count known only at run time", instr.MustNew(instr.ARRAY_NEW, 0), stack{n}},
		{"a closure over an unknown function", instr.MustNew(instr.CLOSURE_NEW), stack{ref(nil)}},
		{"a resumption of an unknown continuation", instr.MustNew(instr.RESUME, 0, 0), stack{ref(nil)}},
		{"an instruction that only moves operands", instr.MustNew(instr.DUP), stack{n}},
	} {
		t.Run("cannot type "+tt.name, func(t *testing.T) {
			_, ok := module.Step(tt.inst, tt.stack)
			require.False(t, ok)
		})
	}
}
