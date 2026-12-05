package types_test

import (
	"testing"

	types "github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

func TestTag_String(t *testing.T) {
	fn := &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI64()}}

	require.Equal(t, "yield func(i32) i64", (&types.Tag{Name: "yield", Type: fn}).String())
	require.Equal(t, "func(i32) i64", (&types.Tag{Type: fn}).String())
}
