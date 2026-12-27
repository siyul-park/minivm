package types_test

import (
	"testing"

	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

func TestBinding_Heap(t *testing.T) {
	heap := types.NewHeap(1, 0, types.Hooks{})
	for name, container := range map[string]interface{ Heap() *types.Heap }{
		"array":  types.NewArray(heap, types.NewArrayType(types.TypeAny()), 0),
		"struct": types.NewStruct(heap, types.NewStructType(types.NewStructField(types.TypeAny()))),
		"map":    types.NewMap(heap, types.NewMapType(types.TypeI32(), types.TypeI32()), 0),
	} {
		t.Run(name, func(t *testing.T) { require.Same(t, heap, container.Heap()) })
	}
}
