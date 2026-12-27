package ssa_test

import (
	"math"
	"testing"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

func TestTypeOf(t *testing.T) {
	t.Run("mirrors every value kind", func(t *testing.T) {
		require.Equal(t, ssa.TypeI1, ssa.TypeOf(types.KindI1))
		require.Equal(t, ssa.TypeI8, ssa.TypeOf(types.KindI8))
		require.Equal(t, ssa.TypeI32, ssa.TypeOf(types.KindI32))
		require.Equal(t, ssa.TypeI64, ssa.TypeOf(types.KindI64))
		require.Equal(t, ssa.TypeF32, ssa.TypeOf(types.KindF32))
		require.Equal(t, ssa.TypeF64, ssa.TypeOf(types.KindF64))
		require.Equal(t, ssa.TypeRef, ssa.TypeOf(types.KindRef))
	})

	t.Run("rejects a kind with no representation", func(t *testing.T) {
		require.Equal(t, "invalid", ssa.TypeOf(instr.KindAny).String())
	})
}

func TestType_Lane(t *testing.T) {
	for _, tt := range []struct {
		typ  ssa.Type
		want ssa.Type
	}{
		{ssa.TypeI1, ssa.TypeI32}, {ssa.TypeI8, ssa.TypeI32}, {ssa.TypeI32, ssa.TypeI32},
		{ssa.TypeI64, ssa.TypeI64}, {ssa.TypeF32, ssa.TypeF32}, {ssa.TypeF64, ssa.TypeF64},
		{ssa.TypeRef, ssa.TypeRef}, {ssa.TypeState, ssa.TypeState},
	} {
		t.Run("maps "+tt.typ.String(), func(t *testing.T) {
			require.Equal(t, tt.want, tt.typ.Lane())
		})
	}
}

func TestType_Zero(t *testing.T) {
	require.True(t, ssa.TypeI32.Zero(1<<32), "an i32 is its low word")
	require.False(t, ssa.TypeI64.Zero(1<<32))
	require.True(t, ssa.TypeF32.Zero(1<<31), "negative zero")
	require.True(t, ssa.TypeF64.Zero(1<<63), "negative zero")
	require.False(t, ssa.TypeF64.Zero(math.Float64bits(2)), "a float with a zero low word")
}

func TestType_Kind(t *testing.T) {
	t.Run("inverts TypeOf", func(t *testing.T) {
		for _, kind := range []types.Kind{
			types.KindI1, types.KindI8, types.KindI32, types.KindI64, types.KindF32, types.KindF64, types.KindRef,
		} {
			require.Equal(t, kind, ssa.TypeOf(kind).Kind())
		}
	})

	t.Run("gives a type with no value kind any kind", func(t *testing.T) {
		require.Equal(t, instr.KindAny, ssa.TypeState.Kind())
	})
}

func TestType_String(t *testing.T) {
	t.Run("names every type", func(t *testing.T) {
		require.Equal(t, "i1", ssa.TypeI1.String())
		require.Equal(t, "i8", ssa.TypeI8.String())
		require.Equal(t, "i32", ssa.TypeI32.String())
		require.Equal(t, "i64", ssa.TypeI64.String())
		require.Equal(t, "f32", ssa.TypeF32.String())
		require.Equal(t, "f64", ssa.TypeF64.String())
		require.Equal(t, "ref", ssa.TypeRef.String())
		require.Equal(t, "state", ssa.TypeState.String())
	})

	t.Run("names the zero type invalid", func(t *testing.T) {
		var zero ssa.Type
		require.Equal(t, "invalid", zero.String())
	})
}
