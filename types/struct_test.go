package types_test

import (
	"testing"

	types "github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

func TestStructLiteral(t *testing.T) {
	value := &types.StructLiteral{Typ: types.NewStructType(types.NewStructField(types.TypeI32())), Fields: []types.Value{types.I32(1)}}
	require.Len(t, value.Fields, 1)
}

func TestFieldWithName(t *testing.T) {
	field := types.NewStructField(types.TypeI32(), types.FieldWithName("value"))
	require.Equal(t, "value", field.Name)
}

func TestNewStruct(t *testing.T) {
	t.Run("initial fields", func(t *testing.T) {
		typ := types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeAny()))
		s := types.NewStruct(nil, typ, types.BoxI32(1), types.BoxRef(2))
		require.Same(t, typ, s.Typ)
		require.Equal(t, types.BoxI32(1), s.Field(0))
		require.Equal(t, types.BoxRef(2), s.Field(1))
	})

	t.Run("reuses a struct the heap kept", func(t *testing.T) {
		typ := types.NewStructType(types.NewStructField(types.TypeI32()))
		h := types.NewHeap(2, 0, types.Hooks{})
		kept := types.NewStruct(nil, typ, types.BoxI32(1))
		h.Dec(h.Add(kept))

		s := types.NewStruct(h, typ, types.BoxI32(2))
		require.Same(t, kept, s)
		require.Equal(t, types.BoxI32(2), s.Field(0))
	})

	t.Run("clears every field of a struct the heap kept", func(t *testing.T) {
		typ := types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeF64()))
		h := types.NewHeap(2, 0, types.Hooks{})
		kept := types.NewStruct(nil, typ, types.BoxI32(1), types.BoxF64(2))
		h.Dec(h.Add(kept))

		s := types.NewStruct(h, typ)
		require.Same(t, kept, s)
		require.Zero(t, s.Raw(0))
		require.Zero(t, s.Raw(1))
	})

	t.Run("starts reference fields null", func(t *testing.T) {
		inner := types.NewStructType(types.NewStructField(types.TypeI32()))
		typ := types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeAny()), types.NewStructField(inner))
		h := types.NewHeap(2, 0, types.Hooks{})
		kept := types.NewStruct(nil, typ, types.BoxI32(1), types.BoxF64(2), types.BoxF64(3))
		h.Dec(h.Add(kept))

		for _, s := range []*types.Struct{types.NewStruct(nil, typ), types.NewStruct(h, typ)} {
			require.Zero(t, s.Raw(0))
			require.Equal(t, types.BoxedNull, s.Field(1))
			require.Equal(t, types.BoxedNull, s.Field(2))
		}
	})

	t.Run("holds more than four fields", func(t *testing.T) {
		fields := make([]types.StructField, 5)
		for i := range fields {
			fields[i] = types.NewStructField(types.TypeI32())
		}
		s := types.NewStruct(nil, types.NewStructType(fields...), types.BoxI32(1), types.BoxI32(2), types.BoxI32(3), types.BoxI32(4), types.BoxI32(5))
		for i := range fields {
			require.Equal(t, types.BoxI32(int32(i+1)), s.Field(i))
		}
	})

	t.Run("builds a new struct without a heap", func(t *testing.T) {
		typ := types.NewStructType(types.NewStructField(types.TypeI32()))
		h := types.NewHeap(2, 0, types.Hooks{})
		kept := types.NewStruct(nil, typ)
		h.Dec(h.Add(kept))

		require.NotSame(t, kept, types.NewStruct(nil, typ))
	})
}

func TestNewStructType(t *testing.T) {
	fields := []types.StructField{types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeAny())}
	typ := types.NewStructType(fields...)
	require.Equal(t, fields, typ.Fields)
}

func TestNewStructField(t *testing.T) {
	field := types.NewStructField(types.TypeI8(), types.FieldWithName("small"))
	require.Equal(t, types.StructField{Name: "small", Type: types.TypeI8(), Kind: types.KindI8}, field)
}

func TestStruct_FieldByName(t *testing.T) {
	s := types.NewStruct(nil, types.NewStructType(types.NewStructField(types.TypeI32(), types.FieldWithName("foo"))))

	require.Equal(t, int32(0), s.FieldByName("foo").I32())
	require.Zero(t, s.FieldByName("missing"))
}

func TestStruct_Field(t *testing.T) {
	typ := types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeI64()), types.NewStructField(types.TypeF32()), types.NewStructField(types.TypeF64()), types.NewStructField(types.TypeAny()), types.NewStructField(types.TypeI1()))
	h, ref := arrayFixture(types.Hooks{})
	r := ref()
	s := types.NewStruct(h, typ, types.BoxI32(1), types.BoxI64(2), types.BoxF32(3), types.BoxF64(4), r, types.BoxI1(true))

	require.Equal(t, int32(1), s.Field(0).I32())
	require.Equal(t, int64(2), s.Field(1).I64())
	require.Equal(t, float32(3), s.Field(2).F32())
	require.Equal(t, float64(4), s.Field(3).F64())
	require.Equal(t, r, s.Field(4))
	require.True(t, s.Field(5).Bool())
	require.Equal(t, 1, h.Count(r.Ref()))
	require.Panics(t, func() { s.Field(6) })
}

func TestStruct_SetField(t *testing.T) {
	refTyp := types.NewStructType(types.NewStructField(types.TypeAny()), types.NewStructField(types.TypeAny()))

	t.Run("encodes each kind", func(t *testing.T) {
		s := types.NewStruct(nil, types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeI64()), types.NewStructField(types.TypeF32()), types.NewStructField(types.TypeF64()), types.NewStructField(types.TypeI8()), types.NewStructField(types.TypeI1())))
		s.SetField(0, types.BoxI32(1))
		s.SetField(1, types.BoxI64(2))
		s.SetField(2, types.BoxF32(3))
		s.SetField(3, types.BoxF64(4))
		s.SetField(4, types.BoxI8(5))
		s.SetField(5, types.BoxI1(true))

		require.Equal(t, int32(1), s.Field(0).I32())
		require.Equal(t, int64(2), s.Field(1).I64())
		require.Equal(t, float32(3), s.Field(2).F32())
		require.Equal(t, float64(4), s.Field(3).F64())
		require.Equal(t, int8(5), s.Field(4).I8())
		require.True(t, s.Field(5).Bool())
	})

	t.Run("takes the new reference and releases the replaced one", func(t *testing.T) {
		h, ref := arrayFixture(types.Hooks{})
		old, v := ref(), ref()
		s := types.NewStruct(h, refTyp, old)

		s.SetField(0, v)
		require.Equal(t, v, s.Field(0))
		require.False(t, h.Alive(old.Ref()))
		require.Equal(t, 1, h.Count(v.Ref()))
	})

	t.Run("null is never released", func(t *testing.T) {
		h, ref := arrayFixture(types.Hooks{})
		old := ref()
		s := types.NewStruct(h, refTyp, old, types.BoxedNull)
		h.Retain(types.BoxedNull)

		s.SetField(0, types.BoxedNull)
		require.Equal(t, 2, h.Count(0))
		s.SetField(1, ref())
		require.Equal(t, 2, h.Count(0))
	})

	t.Run("a finalizer sees the new word", func(t *testing.T) {
		var s *types.Struct
		var seen []types.Boxed
		h, ref := arrayFixture(types.Hooks{Finalize: func(int, types.Value) {
			seen = append(seen, s.Field(0))
			s.SetField(1, types.BoxedNull)
		}})
		other, v := ref(), ref()
		s = types.NewStruct(h, refTyp, types.BoxRef(h.Add(&closer{})), other)

		s.SetField(0, v)
		require.Equal(t, []types.Boxed{v}, seen)
		require.False(t, h.Alive(other.Ref()))
		require.Equal(t, 1, h.Count(v.Ref()))
	})

	t.Run("an unbound struct panics only over a reference", func(t *testing.T) {
		s := types.NewStruct(nil, types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeAny()), types.NewStructField(types.TypeAny())), types.BoxI32(1), types.BoxRef(5), types.BoxedNull)

		require.NotPanics(t, func() { s.SetField(0, types.BoxI32(2)) })
		require.NotPanics(t, func() { s.SetField(2, types.BoxRef(6)) })
		require.PanicsWithValue(t, types.ErrDetached, func() { s.SetField(1, types.BoxedNull) })
		require.Equal(t, types.BoxRef(5), s.Field(1))
	})
}

func TestStruct_SwapField(t *testing.T) {
	h, ref := arrayFixture(types.Hooks{})
	old, v := ref(), ref()
	s := types.NewStruct(h, types.NewStructType(types.NewStructField(types.TypeAny())), old)

	require.Equal(t, old, s.SwapField(0, v))
	require.Equal(t, v, s.Field(0))
	require.Equal(t, 1, h.Count(old.Ref()))
}

func TestStruct_Raw(t *testing.T) {
	s := types.NewStruct(nil, types.NewStructType(types.NewStructField(types.TypeI64())))
	s.SetRaw(0, 42)
	require.Equal(t, uint64(42), s.Raw(0))
}

func TestStruct_SetRaw(t *testing.T) {
	t.Run("reading a written slot", func(t *testing.T) {
		s := types.NewStruct(nil, types.NewStructType(types.NewStructField(types.TypeI64())))
		s.SetRaw(0, 42)

		require.Equal(t, uint64(42), s.Raw(0))
	})

	t.Run("indexes like a slice", func(t *testing.T) {
		s := types.NewStruct(nil, types.NewStructType(types.NewStructField(types.TypeI64())))

		require.Panics(t, func() { s.SetRaw(1, 99) })
		require.Panics(t, func() { s.Raw(1) })
	})
}

func TestStructType_FieldByName(t *testing.T) {
	typ := types.NewStructType(types.NewStructField(types.TypeI32(), types.FieldWithName("foo")))

	field, ok := typ.FieldByName("foo")
	require.True(t, ok)
	require.Equal(t, types.TypeI32(), field.Type)

	_, ok = typ.FieldByName("missing")
	require.False(t, ok)
}

func TestStructType_FieldIndex(t *testing.T) {
	typ := types.NewStructType(types.NewStructField(types.TypeI32(), types.FieldWithName("foo")))

	require.Equal(t, 0, typ.FieldIndex("foo"))
	require.Equal(t, -1, typ.FieldIndex("missing"))
}

func TestStruct_Kind(t *testing.T) {
	s := types.NewStruct(nil, types.NewStructType())
	require.Equal(t, types.KindRef, s.Kind())
}

func TestStruct_Type(t *testing.T) {
	s := types.NewStruct(nil, types.NewStructType())
	require.Equal(t, types.NewStructType(), s.Type())
}

func TestStruct_Refs(t *testing.T) {
	t.Run("primitive fields", func(t *testing.T) {
		s := types.NewStruct(nil, types.NewStructType(types.NewStructField(types.TypeI32())), types.BoxI32(1))

		require.Equal(t, []types.Ref{9}, s.Refs([]types.Ref{9}))
		var refs []types.Ref
		allocs := testing.AllocsPerRun(100, func() {
			refs = s.Refs(nil)
		})
		require.Empty(t, refs)
		require.Zero(t, allocs)
	})

	t.Run("reference fields", func(t *testing.T) {
		s := types.NewStruct(nil, types.NewStructType(types.NewStructField(types.TypeAny()), types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeAny())), types.BoxRef(1), types.BoxI32(2), types.BoxRef(3))

		require.Equal(t, []types.Ref{9, 1, 3}, s.Refs([]types.Ref{9}))
	})
}

func TestStruct_Clone(t *testing.T) {
	typ := types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeAny()))
	src := types.NewStruct(nil, typ, types.BoxI32(1), types.BoxRef(2))
	c := src.Clone()

	require.Same(t, typ, c.Typ)
	require.Equal(t, src.Field(0), c.Field(0))
	require.Equal(t, src.Field(1), c.Field(1))

	c.SetField(0, types.BoxI32(9))
	require.Equal(t, types.BoxI32(1), src.Field(0))

	t.Run("a bound copy retains every reference field", func(t *testing.T) {
		h, ref := arrayFixture(types.Hooks{})
		r := ref()
		bound := types.NewStruct(h, typ, types.BoxI32(1), r)

		c := bound.Clone()
		require.Equal(t, 2, h.Count(r.Ref()))
		c.SetField(1, types.BoxedNull)
		require.Equal(t, 1, h.Count(r.Ref()))
	})

	t.Run("a bound copy counts a null reference field", func(t *testing.T) {
		h, _ := arrayFixture(types.Hooks{})
		bound := types.NewStruct(h, typ, types.BoxI32(1), types.BoxedNull)
		nulls := h.Count(0)

		bound.Clone()
		require.Equal(t, nulls+1, h.Count(0))
	})

	t.Run("an unbound copy shares its words", func(t *testing.T) {
		h, ref := arrayFixture(types.Hooks{})
		r := ref()

		types.NewStruct(nil, typ, types.BoxI32(1), r).Clone()
		require.Equal(t, 1, h.Count(r.Ref()))
	})
}

func TestStruct_String(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		s := types.NewStruct(nil, types.NewStructType())
		require.Equal(t, "struct {}{}", s.String())
	})

	t.Run("fields", func(t *testing.T) {
		s := types.NewStruct(nil, types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeAny())), types.BoxI32(1), types.BoxRef(2))
		require.Equal(t, "struct {i32; any}{1, 2}", s.String())
	})
}

func TestStructLiteral_Kind(t *testing.T) {
	value := &types.StructLiteral{Typ: types.NewStructType(types.NewStructField(types.TypeI32()))}
	require.Equal(t, types.KindRef, value.Kind())
}

func TestStructLiteral_Type(t *testing.T) {
	typ := types.NewStructType(types.NewStructField(types.TypeI32()))
	require.Same(t, typ, (&types.StructLiteral{Typ: typ}).Type())
}

func TestStructLiteral_String(t *testing.T) {
	typ := types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeString()))
	value := &types.StructLiteral{Typ: typ, Fields: []types.Value{types.I32(1), types.String("x")}}
	require.Equal(t, `struct {i32; string}{1, "x"}`, value.String())
}

func TestStructType_Kind(t *testing.T) {
	require.Equal(t, types.KindRef, types.NewStructType().Kind())
}

func TestStructType_Cast(t *testing.T) {
	typ := types.NewStructType(types.NewStructField(types.TypeI32()))

	require.True(t, typ.Cast(typ))
	require.True(t, typ.Cast(types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeI64()))))
	require.False(t, typ.Cast(types.NewStructType(types.NewStructField(types.TypeI64()))))
	require.False(t, typ.Cast(types.TypeI32()))
}

func TestStructType_Equals(t *testing.T) {
	typ := types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeAny()))

	require.True(t, typ.Equals(typ))
	require.True(t, typ.Equals(types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeAny()))))
	require.False(t, typ.Equals(types.NewStructType(types.NewStructField(types.TypeI32()))))
	require.False(t, typ.Equals(types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeI64()))))
	require.False(t, typ.Equals(types.TypeI32()))
}

func TestStructType_String(t *testing.T) {
	t.Run("unnamed fields render without names", func(t *testing.T) {
		require.Equal(t, "struct {i32; any}", types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeAny())).String())
	})

	t.Run("named fields render with their names", func(t *testing.T) {
		typ := types.NewStructType(
			types.NewStructField(types.TypeI64(), types.FieldWithName("value")),
			types.NewStructField(types.TypeAny(), types.FieldWithName("left")),
		)
		require.Equal(t, "struct {value: i64; left: any}", typ.String())
	})

	t.Run("named and unnamed fields mix", func(t *testing.T) {
		typ := types.NewStructType(
			types.NewStructField(types.TypeI64(), types.FieldWithName("value")),
			types.NewStructField(types.TypeAny()),
		)
		require.Equal(t, "struct {value: i64; any}", typ.String())
	})
}

func BenchmarkStruct_Refs(b *testing.B) {
	b.Run("no refs", func(b *testing.B) {
		s := types.NewStruct(nil, types.NewStructType(types.NewStructField(types.TypeI32())), types.BoxI32(1))
		require.Empty(b, s.Refs(nil))

		var refs []types.Ref
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			refs = s.Refs(nil)
		}
		b.StopTimer()
		require.Empty(b, refs)
	})

	b.Run("child refs", func(b *testing.B) {
		s := types.NewStruct(nil, types.NewStructType(types.NewStructField(types.TypeAny())), types.BoxRef(1))
		require.Equal(b, []types.Ref{1}, s.Refs(nil))

		refs := make([]types.Ref, 0, 1)
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			refs = s.Refs(refs[:0])
		}
		b.StopTimer()
		require.Equal(b, []types.Ref{1}, refs)
	})
}
