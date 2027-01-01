package types_test

import (
	"fmt"
	"testing"

	types "github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

// keyer is a host value compared by its name; one named nan equals nothing.
type keyer struct {
	name string
	hash uint64
	fail *bool
}

func (k *keyer) Kind() types.Kind { return types.KindRef }

func (k *keyer) Type() types.Type { return types.TypeAny() }

func (k *keyer) String() string { return "keyer(" + k.name + ")" }

func (k *keyer) Hash() uint64 {
	if k.fail != nil && *k.fail {
		panic("hash")
	}
	return k.hash
}

func (k *keyer) Equal(other types.Value) bool {
	o, ok := other.(*keyer)
	return ok && o.name == k.name && k.name != "nan"
}

func TestKeyer(t *testing.T) {
	h := newHeap()
	box := func(name string) types.Boxed { return types.BoxRef(h.Add(&keyer{name: name})) }
	a, same, other := box("a"), box("a"), box("b")

	t.Run("compares by content through a value reference", func(t *testing.T) {
		require.True(t, h.Equal(a.ToValue(), same.ToValue()))
		require.False(t, h.Equal(a.ToValue(), other.ToValue()))
	})

	t.Run("compares by identity through a pointer", func(t *testing.T) {
		require.True(t, h.Equal(a, a))
		require.False(t, h.Equal(a, same))
		require.False(t, h.Equal(a, a.ToValue()))
	})
}

func TestIsNull(t *testing.T) {
	tests := []struct {
		val  types.Value
		want bool
	}{
		{types.Null, true},
		{types.BoxedNull, true},
		{types.Ref(1), false},
		{types.BoxRef(1), false},
		{types.I32(0), false},
		{types.TypedArray[int32]{0}, false},
		{nil, false},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.val), func(t *testing.T) {
			require.Equal(t, tt.want, types.IsNull(tt.val))
		})
	}
}

func TestClone(t *testing.T) {
	t.Run("immutable", func(t *testing.T) {
		for _, v := range []types.Value{types.I32(1), types.String("a")} {
			require.Equal(t, v, types.Clone(v))
		}
	})

	t.Run("mutable", func(t *testing.T) {
		mapTyp := types.NewMapType(types.TypeI32(), types.TypeAny())
		array := types.NewArray(filledHeap(), types.NewArrayType(types.TypeAny()), 0)
		array.Append(types.BoxRef(1))
		values := []types.Value{
			array,
			types.NewStruct(filledHeap(), types.NewStructType(types.NewStructField(types.TypeI32())), types.BoxI32(1)),
			types.NewMap(filledHeap(), mapTyp, 0),
			types.TypedArray[int32]{1},
			types.TypedArray[float64]{1},
		}
		for _, v := range values {
			c := types.Clone(v)
			require.IsType(t, v, c)
			require.Equal(t, v.String(), c.String())
		}
	})

	t.Run("independent", func(t *testing.T) {
		src := types.TypedArray[int8]{1, 2}
		c := types.Clone(src).(types.TypedArray[int8])
		c[0] = 9
		require.Equal(t, int8(1), src[0])
	})

	t.Run("error", func(t *testing.T) {
		src := types.NewError(filledHeap(), types.ErrorCodeUserBase, "boom", types.BoxI32(1))
		c := types.Clone(src).(*types.Error)
		require.NotSame(t, src, c)
		require.Equal(t, src.Error(), c.Error())
		c.SetFrames([]types.Frame{{Func: 1, IP: 2}})
		require.Nil(t, src.Frames())
	})
}

func TestIdentity(t *testing.T) {
	arr := types.NewArray(filledHeap(), types.NewArrayType(types.TypeAny()), 0)
	typed := types.TypedArray[int32]{1, 2}

	t.Run("pointer", func(t *testing.T) {
		a, ok := types.Identity(arr)
		require.True(t, ok)
		b, _ := types.Identity(arr)
		same := a == b
		require.True(t, same)
		c, _ := types.Identity(types.NewArray(filledHeap(), types.NewArrayType(types.TypeAny()), 0))
		sameOther := a == c
		require.False(t, sameOther)
	})

	t.Run("slice backing array", func(t *testing.T) {
		a, ok := types.Identity(typed)
		require.True(t, ok)
		b, _ := types.Identity(typed[:2])
		same := a == b
		require.True(t, same)
		c, _ := types.Identity(types.TypedArray[int32]{1, 2})
		sameOther := a == c
		require.False(t, sameOther)
	})

	t.Run("not aliasable", func(t *testing.T) {
		for _, v := range []types.Value{types.I32(1), types.String("a"), types.TypedArray[int32]{}} {
			_, ok := types.Identity(v)
			require.False(t, ok)
		}
	})
}

func TestKinds(t *testing.T) {
	require.Nil(t, types.Kinds(nil))
	require.Equal(t, []types.Kind{types.KindI32, types.KindRef, types.KindF64}, types.Kinds([]types.Type{types.TypeI32(), types.TypeAny(), types.TypeF64()}))
}

func TestZeros(t *testing.T) {
	require.Nil(t, types.Zeros(nil))
	require.Equal(t, []types.Boxed{types.BoxI8(0), types.BoxI64(0), types.BoxedNull, types.BoxedNull}, types.Zeros([]types.Type{types.TypeI8(), types.TypeI64(), types.TypeString(), types.TypeAny()}))
}

func TestZero(t *testing.T) {
	tests := []struct {
		kind types.Kind
		want types.Boxed
	}{
		{kind: types.KindI32, want: types.BoxI32(0)},
		{kind: types.KindI64, want: types.BoxI64(0)},
		{kind: types.KindF32, want: types.BoxF32(0)},
		{kind: types.KindF64, want: types.BoxF64(0)},
		{kind: types.KindRef, want: types.BoxedNull},
		{kind: types.Kind(255), want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.kind.String(), func(t *testing.T) {
			require.Equal(t, tt.want, types.Zero(tt.kind))
		})
	}
}
