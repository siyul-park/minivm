package compile_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

func TestItab(t *testing.T) {
	tests := []struct {
		name  string
		shape ssa.Shape
		want  uintptr
	}{
		{name: "closure", shape: ssa.Shape{Form: ssa.FormClosure}, want: jit.Itab(&types.Closure{})},
		{name: "struct", shape: ssa.Shape{Form: ssa.FormStruct}, want: jit.Itab(&types.Struct{})},
		{name: "map", shape: ssa.Shape{Form: ssa.FormMap, Key: types.KindI32, Elem: types.KindI32}, want: jit.Itab(&types.Map{})},
		{name: "array of i1", shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindI1}, want: jit.Itab(types.TypedArray[bool]{})},
		{name: "array of i8", shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindI8}, want: jit.Itab(types.TypedArray[int8]{})},
		{name: "array of i32", shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindI32}, want: jit.Itab(types.TypedArray[int32]{})},
		{name: "array of i64", shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindI64}, want: jit.Itab(types.TypedArray[int64]{})},
		{name: "array of f32", shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindF32}, want: jit.Itab(types.TypedArray[float32]{})},
		{name: "array of f64", shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindF64}, want: jit.Itab(types.TypedArray[float64]{})},
		{name: "array of references", shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindRef}, want: jit.Itab(&types.Array{})},
		{name: "array of any has none", shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindAny}, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, compile.Itab(tt.shape))
		})
	}
}
