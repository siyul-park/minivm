package types_test

import (
	"testing"

	types "github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

func TestNewContinuationType(t *testing.T) {
	fn := &types.FunctionType{Params: []types.Type{types.TypeI32()}}
	require.Same(t, fn, types.NewContinuationType(fn).Func)
}

func TestContinuationType_Kind(t *testing.T) {
	require.Equal(t, types.KindRef, types.NewContinuationType(&types.FunctionType{}).Kind())
}

func TestContinuationType_Cast(t *testing.T) {
	typ := types.NewContinuationType(&types.FunctionType{Params: []types.Type{types.TypeI32()}})

	require.True(t, typ.Cast(typ))
	require.True(t, typ.Cast(types.NewContinuationType(&types.FunctionType{Params: []types.Type{types.TypeI32()}})))
	require.False(t, typ.Cast(types.NewContinuationType(&types.FunctionType{Params: []types.Type{types.TypeI64()}})))
	require.False(t, typ.Cast(&types.FunctionType{Params: []types.Type{types.TypeI32()}}))
	require.False(t, typ.Cast(types.TypeAny()))
}

func TestContinuationType_Equals(t *testing.T) {
	typ := types.NewContinuationType(&types.FunctionType{Returns: []types.Type{types.TypeI32()}})

	require.True(t, typ.Equals(typ))
	require.True(t, typ.Equals(types.NewContinuationType(&types.FunctionType{Returns: []types.Type{types.TypeI32()}})))
	require.False(t, typ.Equals(types.NewContinuationType(&types.FunctionType{})))
	require.False(t, typ.Equals(types.NewIteratorType(types.TypeI32())))
}

func TestContinuationType_String(t *testing.T) {
	typ := types.NewContinuationType(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI64()}})
	require.Equal(t, "cont[func(i32) i64]", typ.String())
}
