package types_test

import (
	"fmt"
	"math"
	"testing"

	types "github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

func TestMark(t *testing.T) {
	require.Equal(t, uint64(types.Box(0, types.KindI32)), types.Mark(types.KindI32))
}

func TestIsBoxable(t *testing.T) {
	tests := []struct {
		val      int64
		expected bool
	}{
		{
			val:      -1,
			expected: true,
		},
		{
			val:      0,
			expected: true,
		},
		{
			val:      math.MinInt32,
			expected: true,
		},
		{
			val:      math.MaxInt32,
			expected: true,
		},
		{
			val:      -(1 << 48),
			expected: true,
		},
		{
			val:      (1 << 48) - 1,
			expected: true,
		},
		{
			val:      -(1 << 48) - 1,
			expected: false,
		},
		{
			val:      1 << 48,
			expected: false,
		},
		{
			val:      math.MinInt64,
			expected: false,
		},
		{
			val:      math.MaxInt64,
			expected: false,
		},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.val), func(t *testing.T) {
			require.Equal(t, tt.expected, types.IsBoxable(tt.val))
		})
	}
}
func TestBoxF64(t *testing.T) {
	tests := []struct {
		val float64
	}{
		{
			val: -1,
		},
		{
			val: 0,
		},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.val), func(t *testing.T) {
			val := types.BoxF64(tt.val)
			require.Equal(t, tt.val, val.F64())
		})
	}
	for _, c := range []struct {
		bits uint64
		want types.Boxed
	}{
		{0x7FF8000000000000, types.BoxedNaN},
		{0x7FF8000000000001, types.BoxedNaN},
		{0x7FFFFFFFFFFFFFFF, types.BoxedNaN},
		{0x7FF0000000000002, types.BoxedNaN},
		{0xFFF8000000000007, 0xFFF8000000000007},
		{0x7FF0000000000000, 0x7FF0000000000000},
	} {
		t.Run(fmt.Sprintf("%#x", c.bits), func(t *testing.T) {
			val := types.BoxF64(math.Float64frombits(c.bits))
			require.Equal(t, c.want, val)
			require.Equal(t, types.KindF64, val.Kind())
		})
	}
}
func TestBoxRef(t *testing.T) {
	tests := []struct {
		val int
	}{
		{
			val: -1,
		},
		{
			val: 0,
		},
		{
			val: math.MinInt32,
		},
		{
			val: math.MaxInt32,
		},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.val), func(t *testing.T) {
			val := types.BoxRef(tt.val)
			require.Equal(t, tt.val, val.Ref())
		})
	}
}
func TestBoxWord(t *testing.T) {
	for _, c := range []struct {
		name string
		kind types.Kind
		word uint64
		want types.Boxed
	}{
		{"i1", types.KindI1, 1, types.BoxI1(true)},
		{"i1 zero", types.KindI1, 0, types.BoxI1(false)},
		{"i8", types.KindI8, 0xFFFFFFFE, types.BoxI8(-2)},
		{"i32", types.KindI32, 0xFFFFFFF9, types.BoxI32(-7)},
		{"i64", types.KindI64, 0xFFFFFFFFFFFFFFFD, types.BoxI64(-3)},
		{"f32", types.KindF32, uint64(math.Float32bits(1.5)), types.BoxF32(1.5)},
		{"f64", types.KindF64, math.Float64bits(2.5), types.BoxF64(2.5)},
		{"f64 NaN", types.KindF64, 0x7FF8000000000001, types.BoxedNaN},
		{"ref", types.KindRef, uint64(types.BoxRef(9)), types.BoxRef(9)},
		{"unknown kind", types.Kind(7), 5, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, types.BoxWord(c.kind, c.word))
		})
	}
}
func TestBoxI32(t *testing.T) {
	tests := []struct {
		val int32
	}{
		{
			val: -1,
		},
		{
			val: 0,
		},
		{
			val: int32(math.MinInt32),
		},
		{
			val: int32(math.MaxInt32),
		},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.val), func(t *testing.T) {
			val := types.BoxI32(tt.val)
			require.Equal(t, types.KindI32, val.Kind())
			require.Equal(t, tt.val, val.I32())
			require.Equal(t, types.I32(tt.val), types.Unbox(val))
		})
	}
}
func TestBoxI8(t *testing.T) {
	tests := []struct {
		val int8
	}{
		{val: -1},
		{val: 0},
		{val: int8(math.MinInt8)},
		{val: int8(math.MaxInt8)},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.val), func(t *testing.T) {
			val := types.BoxI8(tt.val)
			require.Equal(t, types.KindI8, val.Kind())
			require.Equal(t, types.TypeI8(), val.Type())
			require.Equal(t, tt.val, val.I8())
			require.Equal(t, types.I8(tt.val), types.Unbox(val))
		})
	}
}
func TestBoxI1(t *testing.T) {
	require.Equal(t, types.KindI1, types.BoxI1(true).Kind())
	require.Equal(t, types.TypeI1(), types.BoxI1(true).Type())
	require.True(t, types.BoxI1(true).Bool())
	require.False(t, types.BoxI1(false).Bool())
	require.Equal(t, "true", types.BoxI1(true).String())
	require.Equal(t, "false", types.BoxI1(false).String())
	require.Equal(t, types.I1(true), types.Unbox(types.BoxI1(true)))
	require.Equal(t, types.I1(false), types.Unbox(types.BoxI1(false)))
	require.Equal(t, types.BoxedTrue, types.BoxI1(true))
	require.Equal(t, types.BoxedFalse, types.BoxI1(false))
}
func TestBoxI64(t *testing.T) {
	tests := []struct {
		val int64
	}{
		{
			val: -1,
		},
		{
			val: 0,
		},
		{
			val: int64(math.MinInt32),
		},
		{
			val: int64(math.MaxInt32),
		},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.val), func(t *testing.T) {
			val := types.BoxI64(tt.val)
			require.Equal(t, tt.val, val.I64())
		})
	}
}
func TestBoxF32(t *testing.T) {
	tests := []struct {
		val float32
	}{
		{
			val: -1,
		},
		{
			val: 0,
		},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.val), func(t *testing.T) {
			val := types.BoxF32(tt.val)
			require.Equal(t, tt.val, val.F32())
		})
	}
}
func TestBox(t *testing.T) {
	tests := []struct {
		val  uint64
		kind types.Kind
	}{
		{val: 0, kind: types.KindI32},
		{val: 1, kind: types.KindI32},
		{val: 0, kind: types.KindRef},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%d/%d", tt.val, tt.kind), func(t *testing.T) {
			b := types.Box(tt.val, tt.kind)
			require.Equal(t, tt.kind, b.Kind())
		})
	}
}

func TestBitwise(t *testing.T) {
	kinds := []types.Boxed{types.BoxI1(true), types.BoxI8(-5), types.BoxI32(3)}
	for a, lhs := range kinds {
		for b, rhs := range kinds {
			t.Run(fmt.Sprintf("%s and %s", lhs.Kind(), rhs.Kind()), func(t *testing.T) {
				want := types.KindI32
				if a == b {
					want = lhs.Kind()
				}
				got := types.Bitwise(lhs, rhs, uint64(lhs)^uint64(rhs))
				require.Equal(t, want, got.Kind())
				require.Equal(t, int32(uint32(uint64(lhs)^uint64(rhs))), got.I32())
			})
		}
	}

	t.Run("two references make no reference", func(t *testing.T) {
		got := types.Bitwise(types.BoxRef(1), types.BoxRef(2), 3)

		require.Equal(t, types.KindI32, got.Kind())
	})
}

func TestUnbox(t *testing.T) {
	tests := []struct {
		val   types.Boxed
		unbox types.Value
	}{
		{
			val:   types.BoxI32(0),
			unbox: types.I32(0),
		},
		{
			val:   types.BoxI64(0),
			unbox: types.I64(0),
		},
		{
			val:   types.BoxF32(0),
			unbox: types.F32(0),
		},
		{
			val:   types.BoxF64(0),
			unbox: types.F64(0),
		},
		{
			val:   types.BoxRef(3),
			unbox: types.Ref(3),
		},
		{
			val:   types.Box(0, types.Kind(255)),
			unbox: nil,
		},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.val), func(t *testing.T) {
			require.Equal(t, tt.unbox, types.Unbox(tt.val))
		})
	}
}

func TestBoxValue(t *testing.T) {
	for name, tt := range map[string]struct {
		val   types.Value
		boxed types.Boxed
		ok    bool
	}{
		"i1":         {types.I1(true), types.BoxI1(true), true},
		"i8":         {types.I8(-1), types.BoxI8(-1), true},
		"i32":        {types.I32(7), types.BoxI32(7), true},
		"i64":        {types.I64(7), types.BoxI64(7), true},
		"f32":        {types.F32(1), types.BoxF32(1), true},
		"f64":        {types.F64(1), types.BoxF64(1), true},
		"boxed":      {types.BoxI32(7), types.BoxI32(7), true},
		"wide i64":   {val: types.I64(1 << 60)},
		"reference":  {val: types.Ref(1)},
		"boxed ref":  {val: types.BoxRef(1)},
		"heap value": {val: types.String("a")},
		"nil":        {},
	} {
		t.Run(name, func(t *testing.T) {
			boxed, ok := types.BoxValue(tt.val)
			require.Equal(t, tt.ok, ok)
			if tt.ok {
				require.Equal(t, tt.boxed, boxed)
			}
		})
	}
}

func TestBoxed_I8(t *testing.T) {
	require.Equal(t, int8(-8), types.BoxI8(-8).I8())
}

func TestBoxed_F64(t *testing.T) {
	require.Equal(t, 6.25, types.BoxF64(6.25).F64())
}

func TestBoxed_Ref(t *testing.T) {
	require.Equal(t, 42, types.BoxRef(42).Ref())
}

func TestBoxed_ToValue(t *testing.T) {
	t.Run("sets the value bit and keeps the address", func(t *testing.T) {
		got := types.BoxRef(42).ToValue()
		require.NotEqual(t, types.BoxRef(42), got)
		require.Equal(t, 42, got.Ref())
		require.Equal(t, types.KindRef, got.Kind())
		require.True(t, got.IsRef())
		require.Equal(t, got, got.ToValue())
	})

	t.Run("leaves null and scalars unchanged", func(t *testing.T) {
		for _, v := range []types.Boxed{
			types.BoxedNull, types.BoxI1(true), types.BoxI8(-1), types.BoxI32(-1),
			types.BoxI64(1), types.BoxI64(1 << 32), types.BoxF32(1.5), types.BoxF64(1.5), types.BoxF64(math.NaN()), types.BoxF64(math.Float64frombits(1 << 32)),
		} {
			require.Equal(t, v, v.ToValue())
		}
	})
}

func TestBoxed_ToPointer(t *testing.T) {
	t.Run("clears the value bit", func(t *testing.T) {
		require.Equal(t, types.BoxRef(42), types.BoxRef(42).ToValue().ToPointer())
		require.Equal(t, types.BoxRef(42), types.BoxRef(42).ToPointer())
	})

	t.Run("leaves null and scalars unchanged", func(t *testing.T) {
		for _, v := range []types.Boxed{
			types.BoxedNull, types.BoxI1(true), types.BoxI8(-1), types.BoxI32(-1),
			types.BoxI64(-1), types.BoxI64(1 << 32), types.BoxF32(1.5), types.BoxF64(-1.5), types.BoxF64(math.Float64frombits(1 << 32)),
		} {
			require.Equal(t, v, v.ToPointer())
		}
	})
}

func TestBoxed_ByValue(t *testing.T) {
	require.True(t, types.BoxRef(42).ToValue().ByValue())
	require.False(t, types.BoxRef(42).ByValue())
	require.False(t, types.BoxedNull.ByValue())
	require.False(t, types.BoxI64(1<<32).ByValue())
	require.False(t, types.BoxI64(-1).ByValue())
	require.False(t, types.BoxF64(math.Float64frombits(1<<32)).ByValue())
}

func TestBoxed_Word(t *testing.T) {
	for _, c := range []struct {
		name string
		box  types.Boxed
		want uint64
	}{
		{"i1", types.BoxI1(true), 1},
		{"i1 zero", types.BoxI1(false), 0},
		{"i8", types.BoxI8(-2), 0xFFFFFFFE},
		{"i32", types.BoxI32(-7), 0xFFFFFFF9},
		{"i64", types.BoxI64(-3), 0xFFFFFFFFFFFFFFFD},
		{"f32", types.BoxF32(1.5), uint64(math.Float32bits(1.5))},
		{"f64", types.BoxF64(2.5), math.Float64bits(2.5)},
		{"ref", types.BoxRef(9), uint64(types.BoxRef(9))},
	} {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, c.box.Word())
		})
	}
}

func TestBoxed_IsRef(t *testing.T) {
	for _, v := range []types.Boxed{types.BoxedNull, types.BoxRef(42)} {
		require.True(t, v.IsRef(), v)
	}
	for _, v := range []types.Boxed{types.BoxI1(true), types.BoxI8(1), types.BoxI32(1), types.BoxI64(1), types.BoxF32(1), types.BoxF64(1), types.BoxedNaN} {
		require.False(t, v.IsRef(), v)
	}
}

func TestBoxed_I32(t *testing.T) {
	require.Equal(t, int32(-42), types.BoxI32(-42).I32())
}

func TestBoxed_I64(t *testing.T) {
	require.Equal(t, int64(-64), types.BoxI64(-64).I64())
}

func TestBoxed_F32(t *testing.T) {
	require.Equal(t, float32(3.5), types.BoxF32(3.5).F32())
}

func TestBoxed_Bool(t *testing.T) {
	require.True(t, types.BoxI32(1).Bool())
	require.False(t, types.BoxI32(0).Bool())
}

func TestBoxed_Type(t *testing.T) {
	tests := []struct {
		val types.Boxed
		typ types.Type
	}{
		{
			val: types.BoxI32(0),
			typ: types.TypeI32(),
		},
		{
			val: types.BoxI64(0),
			typ: types.TypeI64(),
		},
		{
			val: types.BoxF32(0),
			typ: types.TypeF32(),
		},
		{
			val: types.BoxF64(0),
			typ: types.TypeF64(),
		},
		{
			val: types.BoxRef(0),
			typ: types.TypeAny(),
		},
		{
			val: types.Box(0, types.Kind(255)),
			typ: nil,
		},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.val), func(t *testing.T) {
			require.Equal(t, tt.typ, tt.val.Type())
		})
	}
}

func TestBoxed_Kind(t *testing.T) {
	tests := []struct {
		val  types.Boxed
		kind types.Kind
	}{
		{
			val:  types.BoxI32(0),
			kind: types.KindI32,
		},
		{
			val:  types.BoxI64(0),
			kind: types.KindI64,
		},
		{
			val:  types.BoxF32(0),
			kind: types.KindF32,
		},
		{
			val:  types.BoxF64(0),
			kind: types.KindF64,
		},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.val), func(t *testing.T) {
			require.Equal(t, tt.kind, tt.val.Kind())
		})
	}
}

func TestBoxed_String(t *testing.T) {
	tests := []struct {
		val types.Boxed
		str string
	}{
		{
			val: types.BoxI32(0),
			str: "0",
		},
		{
			val: types.BoxI64(0),
			str: "0",
		},
		{
			val: types.BoxF32(0),
			str: "0",
		},
		{
			val: types.BoxF64(0),
			str: "0",
		},
		{
			val: types.BoxRef(3),
			str: "3",
		},
		{
			val: types.Box(0, types.Kind(255)),
			str: "<invalid>",
		},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.val), func(t *testing.T) {
			require.Equal(t, tt.str, tt.val.String())
		})
	}
}
