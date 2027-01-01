package jit_test

import (
	"reflect"
	"testing"
	"unsafe"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/types"
)

func TestItab(t *testing.T) {
	t.Run("equals the first word of the interface", func(t *testing.T) {
		var v types.Value = (*types.Struct)(nil)
		word := *(*uintptr)(unsafe.Pointer(&v))

		require.Equal(t, word, jit.Itab(v))
	})

	t.Run("boxes I64 with a data word that is itself a pointer to the value", func(t *testing.T) {
		var v types.Value = types.I64(1 << 50)
		type face struct {
			tab  uintptr
			data unsafe.Pointer
		}
		f := (*face)(unsafe.Pointer(&v))

		require.Equal(t, f.tab, jit.Itab(v))
		got := *(*int64)(f.data)
		require.Equal(t, int64(1<<50), got)
	})

	t.Run("distinguishes concrete types sharing the same interface", func(t *testing.T) {
		array := jit.Itab(types.TypedArray[int32](nil))
		other := jit.Itab(types.TypedArray[int64](nil))
		structItab := jit.Itab((*types.Struct)(nil))

		require.NotZero(t, array)
		require.NotZero(t, other)
		require.NotZero(t, structItab)
		require.NotEqual(t, array, other)
		require.NotEqual(t, array, structItab)
	})
}

func TestTypeItab(t *testing.T) {
	t.Run("equals the first word of a map type's key", func(t *testing.T) {
		typ := types.NewMapType(types.NewStructType(types.NewStructField(types.TypeI32())), types.TypeI32())
		word := *(*uintptr)(unsafe.Add(unsafe.Pointer(typ), jit.OffsetMapTypeKey))

		require.Equal(t, word, jit.TypeItab((*types.StructType)(nil)))
		require.NotEqual(t, word, jit.TypeItab(types.TypeString()))
	})
}

func TestStride(t *testing.T) {
	tests := []struct {
		kind types.Kind
		want uintptr
	}{
		{kind: types.KindI1, want: unsafe.Sizeof(types.TypedArray[bool]{}[0])},
		{kind: types.KindI8, want: unsafe.Sizeof(types.TypedArray[int8]{}[0])},
		{kind: types.KindI32, want: unsafe.Sizeof(types.TypedArray[int32]{}[0])},
		{kind: types.KindI64, want: unsafe.Sizeof(types.TypedArray[int64]{}[0])},
		{kind: types.KindF32, want: unsafe.Sizeof(types.TypedArray[float32]{}[0])},
		{kind: types.KindF64, want: unsafe.Sizeof(types.TypedArray[float64]{}[0])},
		{kind: types.KindRef, want: unsafe.Sizeof(types.Boxed(0))},
		{kind: types.KindAny, want: unsafe.Sizeof(types.Boxed(0))},
	}
	for _, tt := range tests {
		t.Run(tt.kind.String(), func(t *testing.T) {
			require.Equal(t, int(tt.want), jit.Stride(tt.kind))
		})
	}
}

func TestOwns(t *testing.T) {
	tests := []struct {
		kind types.Kind
		want bool
	}{
		{kind: types.KindI1, want: false},
		{kind: types.KindI8, want: false},
		{kind: types.KindI32, want: false},
		{kind: types.KindI64, want: true},
		{kind: types.KindF32, want: false},
		{kind: types.KindF64, want: false},
		{kind: types.KindRef, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.kind.String(), func(t *testing.T) {
			require.Equal(t, tt.want, jit.Owns(tt.kind))
		})
	}
}

func TestHeap_Layout(t *testing.T) {
	t.Run("pins object headers", func(t *testing.T) {
		require.Equal(t, uintptr(8), jit.OffsetArrayElems)
		require.Equal(t, jit.OffsetStructTyp, unsafe.Offsetof(types.Struct{}.Typ))
		require.Equal(t, jit.OffsetArrayTyp, unsafe.Offsetof(types.Array{}.Typ))
		require.Equal(t, jit.OffsetFunctionTyp, unsafe.Offsetof(types.Function{}.Typ))
		require.Equal(t, uintptr(8), jit.OffsetStructData)
		require.LessOrEqual(t, unsafe.Sizeof(types.Struct{}), uintptr(64))
		require.Equal(t, jit.OffsetStructTypeFields, unsafe.Offsetof(types.StructType{}.Fields))
		require.Equal(t, uintptr(16), unsafe.Sizeof(types.Value(nil)))
		slice := make([]byte, 1, 3)
		capacity := *(*int)(unsafe.Add(unsafe.Pointer(&slice), jit.OffsetSliceCap))
		require.Equal(t, cap(slice), capacity)
		text := "hello"
		length := *(*int)(unsafe.Add(unsafe.Pointer(&text), jit.OffsetStringLen))
		require.Equal(t, len(text), length)
	})

	t.Run("names the cell of every scalar kind and of no other", func(t *testing.T) {
		require.Equal(t, map[types.Kind]uintptr{
			types.KindI1:  jit.Itab(types.I1(true)),
			types.KindI8:  jit.Itab(types.I8(1)),
			types.KindI32: jit.Itab(types.I32(1)),
			types.KindI64: jit.Itab(types.I64(1)),
			types.KindF32: jit.Itab(types.F32(1)),
			types.KindF64: jit.Itab(types.F64(1)),
		}, jit.Cells)
	})

	t.Run("pins every map table field to its offset", func(t *testing.T) {
		require.Equal(t, jit.OffsetMapTyp, uintptr(0))
		require.Equal(t, jit.OffsetMapTypeKinds, unsafe.Offsetof(types.MapType{}.KeyKind))
		require.Equal(t, jit.OffsetMapTypeKinds+1, unsafe.Offsetof(types.MapType{}.ElemKind))
		require.Equal(t, jit.OffsetMapZero, uintptr(8))
		require.Equal(t, uintptr(16), jit.OffsetMapCtrl)
		require.Equal(t, uintptr(40), jit.OffsetMapSlots)
		require.Equal(t, uintptr(64), jit.OffsetMapOrder)
		require.Equal(t, uintptr(88), jit.OffsetMapPos)
		require.Equal(t, uintptr(112), jit.OffsetMapMask)
		require.Equal(t, uintptr(120), jit.OffsetMapShift)
		require.Equal(t, uintptr(128), jit.OffsetMapSeed)
		require.Equal(t, uintptr(136), jit.OffsetMapCount)
		require.Equal(t, uintptr(144), jit.OffsetMapUsed)
		require.Equal(t, uintptr(152), jit.OffsetMapGen)
	})

	t.Run("reads the fields of every key kind's map table", func(t *testing.T) {
		var keys []*types.Map
		for _, key := range []types.Type{types.TypeI1(), types.TypeI8(), types.TypeI32(), types.TypeI64(), types.TypeF64(), types.TypeString(), types.TypeAny()} {
			keys = append(keys, types.NewMap(types.NewHeap(0, 0, types.Hooks{}), types.NewMapType(key, types.TypeI32()), 0))
		}
		for _, m := range keys {
			v := reflect.ValueOf(m).Elem()
			table := v.FieldByName("table")
			base := unsafe.Pointer(reflect.ValueOf(m).Pointer())
			word := func(offset uintptr) uint64 { return *(*uint64)(unsafe.Add(base, offset)) }

			require.Equal(t, uint64(v.FieldByName("Zero").Uint()), word(jit.OffsetMapZero))
			require.Equal(t, uint64(table.FieldByName("mask").Uint()), word(jit.OffsetMapMask))
			require.Equal(t, uint64(table.FieldByName("shift").Uint()), word(jit.OffsetMapShift))
			require.Equal(t, uint64(table.FieldByName("seed").Uint()), word(jit.OffsetMapSeed))
			require.Equal(t, uint64(table.FieldByName("count").Int()), word(jit.OffsetMapCount))
			require.Equal(t, uint64(table.FieldByName("used").Int()), word(jit.OffsetMapUsed))
			require.Equal(t, uint64(table.FieldByName("ctrl").Pointer()), word(jit.OffsetMapCtrl))
			require.Equal(t, uint64(table.FieldByName("slots").Pointer()), word(jit.OffsetMapSlots))
			require.Equal(t, uint64(table.FieldByName("order").Pointer()), word(jit.OffsetMapOrder))
			require.Equal(t, uint64(table.FieldByName("pos").Pointer()), word(jit.OffsetMapPos))
			require.Equal(t, table.FieldByName("gen").Uint(), word(jit.OffsetMapGen))
		}
	})

	t.Run("states and hashes a map slot as the table does", func(t *testing.T) {
		m := types.NewMap(types.NewHeap(0, 0, types.Hooks{}), types.NewMapType(types.TypeI64(), types.TypeI32()), 0)
		const key = 12345
		m.Store(types.BoxI64(key), types.BoxI32(7))
		table := reflect.ValueOf(m).Elem().FieldByName("table")
		seed, shift := table.FieldByName("seed").Uint(), table.FieldByName("shift").Uint()
		hash := (uint64(key) ^ seed) * jit.MapHash
		home := (hash >> shift) & table.FieldByName("mask").Uint()

		ctrl := table.FieldByName("ctrl")
		slots := table.FieldByName("slots")
		require.Equal(t, uint64(jit.SlotFull|(hash>>(shift-7))&0x7F), ctrl.Index(int(home)).Uint())
		require.Equal(t, home, table.FieldByName("order").Index(0).Uint())
		require.Equal(t, uint64(key), slots.Index(int(2*home)).Uint())
		require.Equal(t, uint64(types.BoxI32(7)), slots.Index(int(2*home+1)).Uint())

		m.Delete(types.BoxI64(key))
		require.Equal(t, uint64(jit.SlotDead), table.FieldByName("ctrl").Index(int(home)).Uint())
	})

	t.Run("pins the words of a map walk", func(t *testing.T) {
		require.Equal(t, uintptr(0), jit.OffsetIteratorMap)
		require.Equal(t, uintptr(8), jit.OffsetIteratorEpoch)
		require.Equal(t, uintptr(16), jit.OffsetIteratorPos)
		require.Equal(t, uintptr(24), jit.OffsetIteratorGen)
		require.Equal(t, uintptr(49), jit.OffsetIteratorStarted)
		require.Equal(t, uintptr(50), jit.OffsetIteratorDone)
		require.Equal(t, uintptr(0), jit.OffsetEpochNext)

		m := types.NewMap(types.NewHeap(0, 0, types.Hooks{}), types.NewMapType(types.TypeI32(), types.TypeI32()), 0)
		m.Store(types.BoxI32(1), types.BoxI32(2))
		it := types.NewMapIterator(m)
		require.True(t, it.Next())
		base := unsafe.Pointer(it)
		word := func(offset uintptr) uint64 { return *(*uint64)(unsafe.Add(base, offset)) }
		flag := func(offset uintptr) bool { return *(*bool)(unsafe.Add(base, offset)) }
		require.Equal(t, uint64(uintptr(unsafe.Pointer(m))), word(jit.OffsetIteratorMap))
		require.Equal(t, uint64(1), word(jit.OffsetIteratorPos))
		require.Equal(t, reflect.ValueOf(m).Elem().FieldByName("table").FieldByName("gen").Uint(), word(jit.OffsetIteratorGen))
		require.True(t, flag(jit.OffsetIteratorStarted))
		require.False(t, flag(jit.OffsetIteratorDone))
		epoch := reflect.ValueOf(it).Elem().FieldByName("epoch")
		require.Equal(t, uint64(epoch.Pointer()), word(jit.OffsetIteratorEpoch))
		require.Zero(t, *(*uint64)(unsafe.Add(epoch.UnsafePointer(), jit.OffsetEpochNext)), "a walk no rehash moved is on the last epoch")
	})
}
