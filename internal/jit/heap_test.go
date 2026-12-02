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
		require.Equal(t, int64(1<<50), *(*int64)(f.data))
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

func TestHeap_Layout(t *testing.T) {
	t.Run("returns an immutable copy", func(t *testing.T) {
		got := jit.HeapLayout()
		got.ArrayElems = 0
		require.Equal(t, uintptr(8), jit.HeapLayout().ArrayElems)
	})

	t.Run("pins object headers", func(t *testing.T) {
		require.Equal(t, uintptr(8), jit.HeapLayout().ArrayElems)
		require.Equal(t, unsafe.Offsetof(types.Struct{}.Typ), jit.OffsetStructTyp)
		require.Equal(t, unsafe.Offsetof(types.Array{}.Typ), jit.OffsetArrayTyp)
		require.Equal(t, unsafe.Offsetof(types.Function{}.Typ), jit.OffsetFunctionTyp)
		require.Equal(t, uintptr(8), jit.HeapLayout().StructData)
		require.LessOrEqual(t, unsafe.Sizeof(types.Struct{}), uintptr(64))
		require.Equal(t, unsafe.Offsetof(types.StructType{}.Fields), jit.OffsetStructTypeFields)
		require.Equal(t, unsafe.Sizeof(struct{ a, b uintptr }{}), jit.SizeofValue)
		text := "hello"
		require.Equal(t, len(text), *(*int)(unsafe.Add(unsafe.Pointer(&text), jit.OffsetStringLen)))
	})

	t.Run("pins a map", func(t *testing.T) {
		t.Run("pins every table field to its offset", func(t *testing.T) {
			require.Equal(t, uintptr(0), jit.OffsetMapTyp)
			require.Equal(t, unsafe.Offsetof(types.MapType{}.KeyKind), jit.OffsetMapTypeKinds)
			require.Equal(t, jit.OffsetMapTypeKinds+1, unsafe.Offsetof(types.MapType{}.ElemKind))
			require.Equal(t, uintptr(8), jit.OffsetMapZero)
			require.Equal(t, uintptr(16), jit.HeapLayout().MapCtrl)
			require.Equal(t, uintptr(40), jit.HeapLayout().MapSlots)
			require.Equal(t, uintptr(64), jit.HeapLayout().MapOrder)
			require.Equal(t, uintptr(88), jit.HeapLayout().MapPos)
			require.Equal(t, uintptr(112), jit.HeapLayout().MapMask)
			require.Equal(t, uintptr(120), jit.HeapLayout().MapShift)
			require.Equal(t, uintptr(128), jit.HeapLayout().MapSeed)
			require.Equal(t, uintptr(136), jit.HeapLayout().MapCount)
			require.Equal(t, uintptr(144), jit.HeapLayout().MapUsed)
		})

		t.Run("reads the fields of every key kind's table", func(t *testing.T) {
			var keys []*types.Map
			for _, key := range []types.Type{types.TypeI1(), types.TypeI8(), types.TypeI32(), types.TypeI64(), types.TypeF64(), types.TypeString(), types.TypeAny()} {
				keys = append(keys, types.NewMap(nil, types.NewMapType(key, types.TypeI32()), 0))
			}
			for _, m := range keys {
				v := reflect.ValueOf(m).Elem()
				table := v.FieldByName("table")
				base := unsafe.Pointer(reflect.ValueOf(m).Pointer())
				word := func(offset uintptr) uint64 { return *(*uint64)(unsafe.Add(base, offset)) }

				require.Equal(t, uint64(v.FieldByName("Zero").Uint()), word(jit.OffsetMapZero))
				require.Equal(t, uint64(table.FieldByName("mask").Uint()), word(jit.HeapLayout().MapMask))
				require.Equal(t, uint64(table.FieldByName("shift").Uint()), word(jit.HeapLayout().MapShift))
				require.Equal(t, uint64(table.FieldByName("seed").Uint()), word(jit.HeapLayout().MapSeed))
				require.Equal(t, uint64(table.FieldByName("count").Int()), word(jit.HeapLayout().MapCount))
				require.Equal(t, uint64(table.FieldByName("used").Int()), word(jit.HeapLayout().MapUsed))
				require.Equal(t, uint64(table.FieldByName("ctrl").Pointer()), word(jit.HeapLayout().MapCtrl))
				require.Equal(t, uint64(table.FieldByName("slots").Pointer()), word(jit.HeapLayout().MapSlots))
				require.Equal(t, uint64(table.FieldByName("order").Pointer()), word(jit.HeapLayout().MapOrder))
				require.Equal(t, uint64(table.FieldByName("pos").Pointer()), word(jit.HeapLayout().MapPos))
			}
		})

		t.Run("states and hashes as the table does", func(t *testing.T) {
			m := types.NewMap(nil, types.NewMapType(types.TypeI64(), types.TypeI32()), 0)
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

	})
}
