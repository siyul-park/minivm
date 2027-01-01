package interp_test

import (
	"context"
	"errors"
	"iter"
	"math"
	"math/big"
	"math/rand/v2"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/testenv"
	interp "github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

type marshalCustom int32

// codecKeyed converts itself to a Keyer.
type codecKeyed struct{ name string }

func (k codecKeyed) MarshalVM(*interp.Encoder) (types.Value, error) {
	return &keyed{name: k.name}, nil
}

type marshalContextKey byte

type marshalHostFields struct {
	Count  int32
	hidden int32
}

type codecAlias struct{ Target types.Ref }

type codecStrings struct{ A, B, C string }

type codecNode struct {
	Value int32
	Next  *codecNode
}

type codecMillis time.Duration

type codecPair struct {
	Delay codecMillis
	Count int32
}

type codecWide int32

type codecShared struct{ A, B int32 }

// codecHeld holds a VM value next to an exported field, so a host layout has to
// leave the VM-valued field out rather than own the reference it names.
type codecHeld struct {
	Count int32
	Held  types.Value
	tag   int32
}

// codecCounted is fully exported and still carries a pointer method, the case
// that separates "has methods" from "a copy would lose something".
type codecCounted struct{ Count int32 }

type codecFirst struct{ Shared codecShared }

type codecSecond struct{ Shared codecShared }

type (
	marshalInt  int32
	marshalU8   uint8
	marshalF32  float32
	marshalBool bool
	marshalTag  int32
)

// marshalNesting is a result whose conversion re-enters a marshaled func and
// then fails after allocating a value the embedder owns.
type marshalNesting struct{}

// marshalHook is a param whose conversion runs a VM function, which calls a
// scalar host func.
type marshalHook int32

// marshalWide is a field whose conversion runs a scalar host func that returns
// a wide i64, then fails.
type marshalWide struct{}

type marshalPair struct {
	Name string
	Wide marshalWide
}

type marshalHostPair struct {
	Pair   marshalPair
	hidden int32
}

var errCodecPanic = errors.New("codec panic")

var (
	nested     func() (string, error)
	nestedHeap *interp.Interpreter
	nestedAddr int
	hooked     func(int32) (int32, error)
	widened    func() (int64, error)
)

func (marshalNesting) MarshalVM(*interp.Encoder) (types.Value, error) {
	if _, err := nested(); err != nil {
		return nil, err
	}
	addr, err := nestedHeap.Alloc(types.String("embedder-owned"))
	if err != nil {
		return nil, err
	}
	nestedAddr = addr
	return nil, errors.New("bad")
}

func (h *marshalHook) UnmarshalVM(_ *interp.Decoder, val types.Value) error {
	n, ok := val.(types.I32)
	if !ok {
		return errors.New("hook: want i32")
	}
	got, err := hooked(int32(n))
	*h = marshalHook(got)
	return err
}

func (marshalWide) MarshalVM(*interp.Encoder) (types.Value, error) {
	if _, err := widened(); err != nil {
		return nil, err
	}
	return nil, errors.New("bad")
}

func liveRefs(i *interp.Interpreter) int {
	n := 0
	for addr := 1; addr < i.HeapLen(); addr++ {
		if count, err := i.RefCount(addr); err == nil && count > 0 {
			n++
		}
	}
	return n
}

// bitsOf is v, a float as its bits so that a comparison sees -0, and every NaN
// as one value.
func bitsOf(v types.Value) any {
	switch f := v.(type) {
	case types.F32:
		if math.IsNaN(float64(f)) {
			return "f32 NaN"
		}
		return math.Float32bits(float32(f))
	case types.F64:
		if math.IsNaN(float64(f)) {
			return "f64 NaN"
		}
		return math.Float64bits(float64(f))
	}
	return v
}

// counting returns the I32 values 1 to n.
func counting(n int) []types.Value {
	values := make([]types.Value, n)
	for i := range values {
		values[i] = types.I32(i + 1)
	}
	return values
}

// generator returns a function that suspends 1, 2 and 3 to the item tag, and
// one that returns a continuation of the function at constant 0.
func generator() (item *types.Tag, gen, maker *types.Function) {
	item = &types.Tag{Name: "item", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
	gen = types.NewFunctionBuilder(&types.FunctionType{}).Append(
		instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.SUSPEND, 0),
		instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.SUSPEND, 0),
		instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.SUSPEND, 0),
		instr.MustNew(instr.RETURN)).MustBuild()
	maker = types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeAny()}}).Append(
		instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW), instr.MustNew(instr.RETURN)).MustBuild()
	return item, gen, maker
}

// generatorVM holds generator's functions at constants 0 and 1.
func generatorVM() *interp.Interpreter {
	item, gen, maker := generator()
	return interp.MustNew(program.New(nil, program.WithTags(item), program.WithConstants(gen, maker)))
}

// dividingByZero returns a VM function that divides 1 by its param, and a host
// function that calls the function it is given, keeping the error in got.
func dividingByZero(got *error) (*types.Function, *interp.HostFunction) {
	div := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).Append(
		instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_DIV_S), instr.MustNew(instr.RETURN)).MustBuild()
	r := interp.NewRegistry()
	host := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeAny(), types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
		func(vm *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
			var call func(int32) (int32, error)
			if err := r.Unmarshal(vm, params[0], &call); err != nil {
				return 0, nil, err
			}
			value, err := call(params[1].I32())
			*got = err
			results[0] = types.BoxI32(value)
			return 1, nil, err
		})
	return div, host
}

func TestWithMarshaler(t *testing.T) {
	millis := interp.WithMarshaler(
		reflect.TypeFor[codecMillis](), types.TypeI64(),
		interp.MarshalerFunc(func(e *interp.Encoder, p unsafe.Pointer) (types.Value, error) {
			ms := int64(*(*codecMillis)(p)) / int64(time.Millisecond)
			return e.Encode(reflect.TypeFor[int64](), unsafe.Pointer(&ms))
		}))

	t.Run("registered type", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry(millis)
		defer i.Close()

		value, err := r.Marshal(i, codecMillis(2*time.Second))
		require.NoError(t, err)
		require.Equal(t, types.I64(2000), value)
	})

	t.Run("declared type drives the enclosing layout", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry(millis)
		defer i.Close()

		value, err := r.Marshal(i, codecPair{Delay: codecMillis(3 * time.Second), Count: 4})
		require.NoError(t, err)
		st, ok := value.(*types.Struct)
		require.True(t, ok)
		require.Equal(t, types.TypeI64(), st.Typ.Fields[st.Typ.FieldIndex("Delay")].Type)
		require.Equal(t, types.I64(3000), types.Unbox(st.Field(st.Typ.FieldIndex("Delay"))))
	})

}

func TestWithUnmarshaler(t *testing.T) {
	millis := interp.WithUnmarshaler(
		reflect.TypeFor[codecMillis](),
		interp.UnmarshalerFunc(func(d *interp.Decoder, val types.Value, p unsafe.Pointer) error {
			var ms int64
			if err := d.Decode(val, reflect.TypeFor[int64](), unsafe.Pointer(&ms)); err != nil {
				return err
			}
			*(*codecMillis)(p) = codecMillis(ms) * codecMillis(time.Millisecond)
			return nil
		}))

	t.Run("registered type", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry(millis)
		defer i.Close()

		var dst codecMillis
		require.NoError(t, r.Unmarshal(i, types.I64(2000), &dst))
		require.Equal(t, codecMillis(2*time.Second), dst)
	})

	t.Run("nested in a struct", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry(millis)
		defer i.Close()
		src := types.NewStruct(i.Heap(), types.NewStructType(
			types.NewStructField(types.TypeI64(), types.WithName("Delay")),
			types.NewStructField(types.TypeI32(), types.WithName("Count"))),
			types.BoxI64(3000), types.BoxI32(4))

		var dst codecPair
		require.NoError(t, r.Unmarshal(i, src, &dst))
		require.Equal(t, codecPair{Delay: codecMillis(3 * time.Second), Count: 4}, dst)
	})

	t.Run("unregistered direction is unsupported", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry(interp.WithMarshaler(
			reflect.TypeFor[codecMillis](), types.TypeI64(),
			interp.MarshalerFunc(func(_ *interp.Encoder, p unsafe.Pointer) (types.Value, error) {
				return types.I64(*(*codecMillis)(p)), nil
			})))
		defer i.Close()

		var dst codecMillis
		require.ErrorIs(t, r.Unmarshal(i, types.I64(1), &dst), interp.ErrUnsupportedMarshalType)
	})
}

func TestNewRegistry(t *testing.T) {
	t.Run("standard library defaults", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()

		value, err := r.Marshal(i, time.Unix(1, 2))
		require.NoError(t, err)
		require.Equal(t, types.I64(time.Unix(1, 2).UnixNano()), value)
	})

	t.Run("registration replaces a default", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry(interp.WithMarshaler(
			reflect.TypeFor[time.Time](), types.TypeI64(),
			interp.MarshalerFunc(func(_ *interp.Encoder, p unsafe.Pointer) (types.Value, error) {
				return types.I64((*(*time.Time)(p)).Unix()), nil
			})))
		defer i.Close()

		value, err := r.Marshal(i, time.Unix(1, 2))
		require.NoError(t, err)
		require.Equal(t, types.I64(1), value)
	})
}

func TestRegistry_Marshal(t *testing.T) {
	t.Run("a slice of a converted scalar element is a typed array", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		r := interp.NewRegistry(interp.WithMarshaler(reflect.TypeFor[marshalTag](), types.TypeI64(), interp.MarshalerFunc(
			func(_ *interp.Encoder, p unsafe.Pointer) (types.Value, error) {
				return types.I64(int64(*(*int32)(p)) << 60), nil
			})))
		seven := int32(7)
		tests := []struct {
			value any
			want  types.Value
		}{
			{[2]marshalTag{0, 1}, types.TypedArray[int64]{0, 1 << 60}},
			{[2]types.I32{1, -1}, types.TypedArray[int32]{1, -1}},
			{[1]types.F64{1.5}, types.TypedArray[float64]{1.5}},
			{[1]types.F32{2}, types.TypedArray[float32]{2}},
			{[2]*int32{&seven, nil}, types.TypedArray[int32]{7, 0}},
			{[1]*float64{nil}, types.TypedArray[float64]{0}},
			{[1]*bool{nil}, types.TypedArray[bool]{false}},
		}
		for _, tt := range tests {
			got, err := r.Marshal(i, tt.value)
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		}
	})

	t.Run("converts Go values", func(t *testing.T) {
		type count int32
		n := count(7)
		var nilCount *count

		for _, tt := range []struct {
			name  string
			value any
			want  types.Value
		}{
			{name: "scalar", value: int32(7), want: types.I32(7)},
			{name: "pointer to a named scalar", value: &n, want: types.I32(7)},
			{name: "nil pointer", value: nilCount, want: types.Ref(0)},
			{name: "value marshaler", value: marshalCustom(9), want: types.I32(9)},
		} {
			i := interp.MustNew(program.New(nil))
			r := interp.NewRegistry()

			value, err := r.Marshal(i, tt.value)
			require.NoError(t, err, tt.name)
			require.Equal(t, tt.want, value, tt.name)
			require.NoError(t, i.Close())
		}
	})

	t.Run("an owned VM value marshals as an alias that takes a reference", func(t *testing.T) {
		fn := types.NewFunctionBuilder(&types.FunctionType{}).Append(instr.MustNew(instr.RETURN)).MustBuild()
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		r := interp.NewRegistry()
		addr, err := i.Alloc(fn)
		require.NoError(t, err)
		owned, err := i.Load(addr)
		require.NoError(t, err)

		value, err := r.Marshal(i, struct{ V any }{V: owned})
		require.NoError(t, err)
		count, err := i.RefCount(addr)
		require.NoError(t, err)
		require.Equal(t, 2, count, "the caller's reference and the field's")

		holder, err := i.Alloc(value)
		require.NoError(t, err)
		require.NoError(t, i.Release(holder))
		count, err = i.RefCount(addr)
		require.NoError(t, err)
		require.Equal(t, 1, count, "freeing the value releases the field's reference")

		_, err = r.Marshal(i, struct {
			V any
			C chan int
		}{V: owned, C: make(chan int)})
		require.Error(t, err)
		count, err = i.RefCount(addr)
		require.NoError(t, err)
		require.Equal(t, 1, count, "a failed encode releases the reference it took")
	})

	t.Run("a panicking marshaler returns an error", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		r := interp.NewRegistry(interp.WithMarshaler(
			reflect.TypeFor[codecMillis](), types.TypeI64(),
			interp.MarshalerFunc(func(*interp.Encoder, unsafe.Pointer) (types.Value, error) {
				panic(errCodecPanic)
			})))

		_, err := r.Marshal(i, codecMillis(1))
		require.ErrorIs(t, err, errCodecPanic)
	})

	t.Run("fields transfer to the caller with the value", func(t *testing.T) {
		live := func(i *interp.Interpreter) (refs, counts int) {
			for addr := 1; addr < i.HeapLen(); addr++ {
				if n, err := i.RefCount(addr); err == nil && n > 0 {
					refs++
					counts += n
				}
			}
			return refs, counts
		}
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		r := interp.NewRegistry()
		baseRefs, baseCounts := live(i)

		value, err := r.Marshal(i, codecStrings{A: "a", B: "b", C: "c"})
		require.NoError(t, err)
		refs, counts := live(i)
		require.Greater(t, refs, baseRefs, "the value already owns the refs of its fields")
		require.Equal(t, refs-baseRefs, counts-baseCounts)

		owned := refs
		require.NoError(t, i.Push(value))
		require.NoError(t, i.Run(context.Background()))
		refs, _ = live(i)
		require.Equal(t, owned+1, refs, "the pushed struct adds one ref and keeps its fields")
		_, err = i.Pop()
		require.NoError(t, err)
		refs, counts = live(i)
		require.Equal(t, baseRefs, refs, "popping it frees every ref")
		require.Equal(t, baseCounts, counts)

		value, err = r.Marshal(i, codecStrings{A: "a", B: "b", C: "c"})
		require.NoError(t, err)
		addr, err := i.Alloc(value)
		require.NoError(t, err)
		require.NoError(t, i.Release(addr))
		refs, counts = live(i)
		require.Equal(t, baseRefs, refs, "Alloc then Release drops an unused value")
		require.Equal(t, baseCounts, counts)
	})

	t.Run("a failed map conversion releases a duplicate key once", func(t *testing.T) {
		type name string
		type broken struct{ fail bool }
		errBroken := errors.New("broken")
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		r := interp.NewRegistry(interp.WithMarshaler(
			reflect.TypeFor[broken](), types.TypeString(),
			interp.MarshalerFunc(func(_ *interp.Encoder, p unsafe.Pointer) (types.Value, error) {
				if (*broken)(p).fail {
					return nil, errBroken
				}
				return types.String("ok"), nil
			})))
		base := i.HeapLen()

		for range 50 {
			view, err := r.Marshal(i, map[any]broken{"a": {}, name("a"): {}, "z": {fail: true}})
			require.NoError(t, err)
			_, err = view.(*interp.HostMap).Clone(i)
			require.ErrorIs(t, err, errBroken)
			for addr := 1; addr < i.HeapLen(); addr++ {
				require.GreaterOrEqual(t, i.Heap().Count(addr), 0, "slot %d", addr)
				if addr >= base {
					require.False(t, i.Heap().Alive(addr), "slot %d leaked", addr)
				}
			}
		}
	})

	t.Run("containers end bound to the VM heap", func(t *testing.T) {
		live := func(i *interp.Interpreter) (refs int) {
			for addr := 1; addr < i.HeapLen(); addr++ {
				if n, err := i.RefCount(addr); err == nil && n > 0 {
					refs++
				}
			}
			return refs
		}
		r := interp.NewRegistry()
		for _, tt := range []struct {
			name  string
			value any
			drop  func(types.Value)
		}{
			{name: "array", value: [2]string{"a", "b"}, drop: func(v types.Value) {
				v.(*types.Array).SetIndex(0, types.BoxedNull)
				v.(*types.Array).SetIndex(1, types.BoxedNull)
			}},
			{name: "struct", value: codecStrings{A: "a", B: "b", C: "c"}, drop: func(v types.Value) {
				for idx := range 3 {
					v.(*types.Struct).SetField(idx, types.BoxedNull)
				}
			}},
			{name: "complex", value: complex(1, 2)},
		} {
			i, other := interp.MustNew(program.New(nil)), interp.MustNew(program.New(nil))
			base := live(i)

			value, err := r.Marshal(i, tt.value)
			require.NoError(t, err, tt.name)
			require.NotSame(t, other.Heap(), value.(interface{ Heap() *types.Heap }).Heap(), tt.name)
			require.Same(t, i.Heap(), value.(interface{ Heap() *types.Heap }).Heap(), tt.name)
			if tt.drop != nil {
				require.Greater(t, live(i), base, tt.name)
				tt.drop(value)
				require.Equal(t, base, live(i), tt.name)
			}
			require.NoError(t, i.Close(), tt.name)
			require.NoError(t, other.Close(), tt.name)
		}
	})

	t.Run("function receives active context", func(t *testing.T) {
		var got context.Context
		setup := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		fn, err := r.Marshal(setup, func(ctx context.Context) int32 {
			got = ctx
			return 7
		})
		require.NoError(t, err)
		require.NoError(t, setup.Close())

		prog := program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(fn))
		i := interp.MustNew(prog)
		defer i.Close()
		ctx := context.WithValue(context.Background(), marshalContextKey(0), "value")
		require.NoError(t, i.Run(ctx))
		value, err := i.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(7), value)
		require.Equal(t, ctx, got)
	})

	t.Run("a method receives the active context", func(t *testing.T) {
		setup := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer setup.Close()
		obj, err := r.Marshal(setup, marshalHostFields{})
		require.NoError(t, err)
		fn, err := r.Marshal(setup, (*marshalHostFields).Context)
		require.NoError(t, err)

		// The receiver is the first parameter, so guest code pushes the host
		// value ahead of the function it calls.
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 1),
			instr.MustNew(instr.CONST_GET, 0),
			instr.MustNew(instr.CALL)}, program.WithConstants(fn, obj))
		i := interp.MustNew(prog)
		defer i.Close()
		ctx := context.WithValue(context.Background(), marshalContextKey(0), "value")
		require.NoError(t, i.Run(ctx))
		got, err := i.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(7), got)
	})

	t.Run("marshaled function is shared and race-safe across interpreters", func(t *testing.T) {
		setup := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		v, err := r.Marshal(setup, func(a, b int32) int32 { return a + b })
		require.NoError(t, err)
		require.NoError(t, setup.Close())

		// program.New's default constant path keeps the *HostFunction Go
		// value itself (not a copy) in each Interpreter's heap, so two
		// Interpreters built from programs referencing the same fn share one
		// *HostFunction and race on any call-scoped state it caches.
		fn := v.(*interp.HostFunction)

		prog1 := program.New(
			[]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 1),
				instr.MustNew(instr.I32_CONST, 2),
				instr.MustNew(instr.CONST_GET, 0),
				instr.MustNew(instr.CALL)},
			program.WithConstants(fn))
		prog2 := program.New(
			[]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 10),
				instr.MustNew(instr.I32_CONST, 20),
				instr.MustNew(instr.CONST_GET, 0),
				instr.MustNew(instr.CALL)},
			program.WithConstants(fn))

		i1 := interp.MustNew(prog1)
		defer i1.Close()
		i2 := interp.MustNew(prog2)
		defer i2.Close()

		var wg sync.WaitGroup
		var err1, err2 error
		var v1, v2 types.Value
		wg.Add(2)
		go func() {
			defer wg.Done()
			if err1 = i1.Run(context.Background()); err1 == nil {
				v1, err1 = i1.Pop()
			}
		}()
		go func() {
			defer wg.Done()
			if err2 = i2.Run(context.Background()); err2 == nil {
				v2, err2 = i2.Pop()
			}
		}()
		wg.Wait()

		require.NoError(t, err1)
		require.NoError(t, err2)
		require.Equal(t, types.I32(3), v1)
		require.Equal(t, types.I32(30), v2)
	})

	t.Run("nested collections", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		src := struct {
			Name   string
			Values []int32
			Fixed  [2]uint16
			Lookup map[string]int64
		}{
			Name:   "vm",
			Values: []int32{1, 2, 3},
			Fixed:  [2]uint16{4, 5},
			Lookup: map[string]int64{"x": 6}}

		value, err := r.Marshal(i, src)
		require.NoError(t, err)
		var dst struct {
			Name   string
			Values []int32
			Fixed  [2]uint16
			Lookup map[string]int64
		}
		require.NoError(t, r.Unmarshal(i, value, &dst))
		require.Equal(t, src, dst)
	})

	t.Run("struct form", func(t *testing.T) {
		// The form a struct takes follows one rule: use the VM type system
		// whenever a copy reproduces the whole value, and a live view only
		// when it cannot.
		for _, tc := range []struct {
			name  string
			value any
			want  types.Value
		}{
			{name: "a value copies", value: codecShared{}, want: &types.Struct{}},
			{name: "a value with methods still copies", value: codecCounted{}, want: &types.Struct{}},
			{name: "a pointer is a view", value: &codecShared{}, want: &interp.HostStruct{}},
			{name: "a pointer with methods is a view", value: &codecCounted{}, want: &interp.HostStruct{}},
			{name: "an unexported field forces a view", value: marshalHostFields{}, want: &interp.HostStruct{}},
		} {
			i := interp.MustNew(program.New(nil))
			r := interp.NewRegistry()
			defer i.Close()

			value, err := r.Marshal(i, tc.value)
			require.NoError(t, err, tc.name)
			require.IsType(t, tc.want, value, tc.name)
		}
	})

	t.Run("a struct with unexported state becomes a live view", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()

		value, err := r.Marshal(i, marshalHostFields{Count: 7})
		require.NoError(t, err)
		host, ok := value.(*interp.HostStruct)
		require.True(t, ok)

		// The VM type is the one a copy would have had, methods included in
		// neither: a method is a function of its own, not a field.
		typ, ok := host.Type().(*types.StructType)
		require.True(t, ok)
		require.Len(t, typ.Fields, 1)
		require.Equal(t, "Count", typ.Fields[0].Name)
		require.Equal(t, types.KindRef, host.Kind())
	})

	t.Run("a method reached through a host value mutates the caller", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		src := &marshalHostFields{}

		obj, err := r.Marshal(i, src)
		require.NoError(t, err)
		recv, err := i.Alloc(obj)
		require.NoError(t, err)

		_, err = call(t, i, r, (*marshalHostFields).Bump, types.BoxRef(recv), types.BoxI32(2))
		require.NoError(t, err)
		require.Equal(t, int32(2), src.Count)
	})

	t.Run("a marshaled value views the conversion's copy", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		src := marshalHostFields{}

		obj, err := r.Marshal(i, src)
		require.NoError(t, err)
		recv, err := i.Alloc(obj)
		require.NoError(t, err)

		_, err = call(t, i, r, (*marshalHostFields).Bump, types.BoxRef(recv), types.BoxI32(2))
		require.NoError(t, err)
		require.Zero(t, src.Count)
	})

	t.Run("a scalar func call allocates a bounded number of times", func(t *testing.T) {
		if testing.CoverMode() != "" {
			t.Skip("coverage instrumentation changes allocation counts")
		}
		i := interp.MustNew(program.New(nil), interp.WithThreshold(-1))
		r := interp.NewRegistry()
		defer i.Close()

		fn, err := r.Marshal(i, func(a, b int32) int32 { return a*31 + b })
		require.NoError(t, err)
		host := fn.(*interp.HostFunction)
		params := []types.Boxed{types.BoxI32(100000), types.BoxI32(70000)}

		got := make([]types.Boxed, 1)
		_, _, err = host.Fn(i, params, got)
		require.NoError(t, err)
		require.Equal(t, []types.Boxed{types.BoxI32(3170000)}, got)
		results := make([]types.Boxed, 1)

		// The floor is what reflect.Value.Call costs; the per-call codec state
		// must not add to it. The bound leaves room for
		// sync.Pool dropping items under the race detector.
		const limit = 6
		allocs := testing.AllocsPerRun(100, func() {
			_, _, _ = host.Fn(i, params, results)
		})
		require.LessOrEqual(t, allocs, float64(limit))
	})

	t.Run("a reflected func call allocates no result slice", func(t *testing.T) {
		if testing.CoverMode() != "" {
			t.Skip("coverage instrumentation changes allocation counts")
		}
		i := interp.MustNew(program.New(nil), interp.WithThreshold(-1))
		r := interp.NewRegistry()
		defer i.Close()

		fn, err := r.Marshal(i, func(a int32, s string) int32 { return a + int32(len(s)) })
		require.NoError(t, err)
		host := fn.(*interp.HostFunction)
		ref, err := i.Alloc(types.String("abc"))
		require.NoError(t, err)
		params, results := []types.Boxed{types.BoxI32(1), types.BoxRef(ref)}, make([]types.Boxed, 1)

		n, tag, err := host.Fn(i, params, results)
		require.NoError(t, err)
		require.Equal(t, 1, n)
		require.Nil(t, tag)
		require.Equal(t, types.BoxI32(4), results[0])
		// reflect.Value.Call and the string conversion cost what they did; the
		// result slice the call used to return is no longer among them. The race
		// detector makes sync.Pool drop items at random, so the best of a few
		// runs is the floor: three here, one more under race instrumentation.
		const limit = 4
		best := math.MaxFloat64
		for range 5 {
			best = min(best, testing.AllocsPerRun(100, func() {
				_, _, _ = host.Fn(i, params, results)
			}))
		}
		require.LessOrEqual(t, best, float64(limit))
	})

	t.Run("a func rejects params or results of the wrong length", func(t *testing.T) {
		i := interp.MustNew(program.New(nil), interp.WithThreshold(-1))
		r := interp.NewRegistry()
		defer i.Close()

		for name, tc := range map[string]any{
			"scalar":  func(a int32) int32 { return a },
			"general": func(a string) string { return a },
		} {
			fn, err := r.Marshal(i, tc)
			require.NoError(t, err, name)
			host := fn.(*interp.HostFunction)
			arg := []types.Boxed{types.BoxI32(1)}
			if name == "general" {
				ref, err := i.Alloc(types.String("x"))
				require.NoError(t, err, name)
				arg = []types.Boxed{types.BoxRef(ref)}
			}

			_, _, err = host.Fn(i, nil, make([]types.Boxed, 1))
			require.ErrorIs(t, err, interp.ErrTypeMismatch, name)
			_, _, err = host.Fn(i, arg, nil)
			require.ErrorIs(t, err, interp.ErrTypeMismatch, name)
			_, _, err = host.Fn(i, arg, make([]types.Boxed, 2))
			require.NoError(t, err, name, "a longer results slice has room to spare")
		}
	})

	t.Run("a scalar func releases its wide result when the call fails under a guest try", func(t *testing.T) {
		r := interp.NewRegistry()
		setup := interp.MustNew(program.New(nil))
		fn, err := r.Marshal(setup, func() (int64, int64) { return 1 << 60, 1 << 61 })
		require.NoError(t, err)
		require.NoError(t, setup.Close())

		b := instr.NewBuilder()
		start, end, catch, done := b.Label(), b.Label(), b.Label(), b.Label()
		b.Bind(start).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		b.Bind(end).Br(done)
		b.Bind(catch).Emit(instr.ERROR_CODE)
		b.Bind(done)
		b.Try(start, end, catch, 0)
		code, err := b.Assemble()
		require.NoError(t, err)

		i := interp.MustNew(program.New(code, program.WithConstants(fn), program.WithHandlers(b.Handlers()...)),
			interp.WithThreshold(-1), interp.WithHeapLimit(3))
		defer i.Close()
		before := liveRefs(i)
		require.NoError(t, i.Run(context.Background()))
		got, err := i.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(interp.TrapCodeHeapExhausted), got)
		require.Equal(t, before, liveRefs(i))
	})

	t.Run("concurrent calls on one func do not share state", func(t *testing.T) {
		r := interp.NewRegistry()
		prog := program.New(nil)
		seed := interp.MustNew(prog)
		defer seed.Close()
		fn, err := r.Marshal(seed, func(a, b int32) int32 { return a - b })
		require.NoError(t, err)
		host := fn.(*interp.HostFunction)

		type failure struct {
			got, want []types.Boxed
			err       error
		}
		failures := make(chan failure, 4)
		var wg sync.WaitGroup
		for worker := range 4 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				i := interp.MustNew(prog, interp.WithThreshold(-1))
				defer i.Close()
				for n := range 500 {
					got := make([]types.Boxed, 1)
					_, _, err := host.Fn(i, []types.Boxed{types.BoxI32(int32(n + worker)), types.BoxI32(int32(worker))}, got)
					want := []types.Boxed{types.BoxI32(int32(n))}
					if err != nil || !reflect.DeepEqual(got, want) {
						failures <- failure{got: got, want: want, err: err}
						return
					}
				}
			}()
		}
		wg.Wait()
		close(failures)
		for failure := range failures {
			require.NoError(t, failure.err)
			require.Equal(t, failure.want, failure.got)
		}
	})

	t.Run("a result conversion that re-enters a marshaled func keeps its own results", func(t *testing.T) {
		i := interp.MustNew(program.New(nil), interp.WithThreshold(-1))
		r := interp.NewRegistry()
		defer i.Close()

		nested = nil
		nestedHeap = i
		inner, err := r.Marshal(i, func() string { return "inner-result" })
		require.NoError(t, err)
		require.NoError(t, r.Unmarshal(i, inner, &nested))
		outer, err := r.Marshal(i, func() (string, marshalNesting) { return "outer-result", marshalNesting{} })
		require.NoError(t, err)
		host := outer.(*interp.HostFunction)

		before := liveRefs(i)
		for range 3 {
			_, _, err = host.Fn(i, nil, make([]types.Boxed, 2))
			require.ErrorContains(t, err, "function return 1")
		}
		// The failed results are released, and the nested call neither frees a
		// value the embedder allocated meanwhile nor leaks the outer result:
		// only the three embedder-owned strings remain.
		require.Equal(t, before+3, liveRefs(i))
		count, err := i.RefCount(nestedAddr)
		require.NoError(t, err)
		require.Equal(t, 1, count)
		val, err := i.Load(nestedAddr)
		require.NoError(t, err)
		require.Equal(t, types.String("embedder-owned"), val)
	})

	t.Run("a callback keeps the registry that decoded it", func(t *testing.T) {
		i := interp.MustNew(program.New(nil), interp.WithThreshold(-1))
		defer i.Close()
		scaled := interp.NewRegistry(interp.WithMarshaler(reflect.TypeFor[marshalTag](), types.TypeI32(), interp.MarshalerFunc(
			func(_ *interp.Encoder, p unsafe.Pointer) (types.Value, error) {
				return types.I32(*(*int32)(p) * 1000), nil
			})))
		plain := interp.NewRegistry()
		echo := interp.NewHostFunction(
			&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
			func(_ *interp.Interpreter, p, results []types.Boxed) (int, *types.Tag, error) {
				results[0] = p[0]
				return 1, nil, nil
			})

		addr, err := i.Alloc(echo)
		require.NoError(t, err)

		got, err := call(t, i, scaled, func(cb func(marshalTag) (int32, error)) (int32, error) {
			var other int32
			if err := plain.Unmarshal(i, types.I32(1), &other); err != nil {
				return 0, err
			}
			return cb(7)
		}, types.BoxRef(addr))
		require.NoError(t, err)
		require.Equal(t, []types.Value{types.I32(7000)}, got)
	})

	t.Run("a func converts its params and results", func(t *testing.T) {
		i := interp.MustNew(program.New(nil), interp.WithThreshold(-1))
		r := interp.NewRegistry()
		defer i.Close()
		cell, err := i.Alloc(types.I64(5 << 50))
		require.NoError(t, err)
		add := func(a int8, b uint8) int { return int(a) + int(b) }

		for _, tc := range []struct {
			name   string
			fn     any
			params []types.Boxed
			want   []types.Value
			err    string
			is     error
		}{
			{"bool result", func() bool { return true }, nil, []types.Value{types.I1(true)}, "", nil},
			{"named bool result", func() marshalBool { return true }, nil, []types.Value{types.I1(true)}, "", nil},
			{"int8 result", func() int8 { return -7 }, nil, []types.Value{types.I8(-7)}, "", nil},
			{"int16 result", func() int16 { return -300 }, nil, []types.Value{types.I32(-300)}, "", nil},
			{"named i32 result", func() marshalInt { return -9 }, nil, []types.Value{types.I32(-9)}, "", nil},
			{"uint8 result", func() uint8 { return 255 }, nil, []types.Value{types.I32(255)}, "", nil},
			{"named u8 result", func() marshalU8 { return 200 }, nil, []types.Value{types.I32(200)}, "", nil},
			{"uint32 result", func() uint32 { return math.MaxUint32 }, nil, []types.Value{types.I32(-1)}, "", nil},
			{"int result", func() int { return math.MaxInt64 }, nil, []types.Value{types.I64(math.MaxInt64)}, "", nil},
			{"min int64 result", func() int64 { return math.MinInt64 }, nil, []types.Value{types.I64(math.MinInt64)}, "", nil},
			{"small i64 result", func() int64 { return -2 }, nil, []types.Value{types.I64(-2)}, "", nil},
			{"max uint result", func() uint { return math.MaxUint64 }, nil, []types.Value{types.I64(-1)}, "", nil},
			{"high bit result", func() uint64 { return 1 << 63 }, nil, []types.Value{types.I64(math.MinInt64)}, "", nil},
			{"f32 inf result", func() float32 { return float32(math.Inf(1)) }, nil, []types.Value{types.F32(float32(math.Inf(1)))}, "", nil},
			{"f32 -inf result", func() float32 { return float32(math.Inf(-1)) }, nil, []types.Value{types.F32(float32(math.Inf(-1)))}, "", nil},
			{"named f32 result", func() marshalF32 { return 2.5 }, nil, []types.Value{types.F32(2.5)}, "", nil},
			{"f32 nan result", func() float32 { return float32(math.NaN()) }, nil, []types.Value{types.F32(float32(math.NaN()))}, "", nil},
			{"f64 -inf result", func() float64 { return math.Inf(-1) }, nil, []types.Value{types.F64(math.Inf(-1))}, "", nil},
			{"string result", func() string { return "s" }, nil, []types.Value{types.String("s")}, "", nil},
			{"wide i64 param", func(x int64) int64 { return x + 1 }, []types.Boxed{types.BoxRef(cell)}, []types.Value{types.I64(5<<50 + 1)}, "", nil},
			{"bool normalizes", func(x bool) bool { return x }, []types.Boxed{types.BoxI32(5)}, []types.Value{types.I1(true)}, "", nil},
			{"int8 overflow from i32", func(x int8) int8 { return x }, []types.Boxed{types.BoxI32(300)}, nil, "function param 0: value overflow: 300 overflows int8", interp.ErrValueOverflow},
			{"int16 overflow from i32", func(x int16) int16 { return x }, []types.Boxed{types.BoxI32(70000)}, nil, "function param 0: value overflow: 70000 overflows int16", interp.ErrValueOverflow},
			{"uint32 wraps", func(x uint32) uint32 { return x + 1 }, []types.Boxed{types.BoxI32(-1)}, []types.Value{types.I32(0)}, "", nil},
			{"uint64 above int64", func(x uint64) uint64 { return x }, []types.Boxed{types.BoxI64(-1)}, []types.Value{types.I64(-1)}, "", nil},
			{"uint64 result above int64", func(x int32) uint64 { return uint64(x) << 63 }, []types.Boxed{types.BoxI32(1)}, []types.Value{types.I64(math.MinInt64)}, "", nil},
			{"uintptr", func(x uintptr) uintptr { return x }, []types.Boxed{types.BoxI64(7)}, []types.Value{types.I64(7)}, "", nil},
			{"wide i64 result", func(x int32) int64 { return int64(x) << 50 }, []types.Boxed{types.BoxI32(3)}, []types.Value{types.I64(3 << 50)}, "", nil},
			{"int32 narrowed to a uint8 result", func(x int32) uint8 { return uint8(x) }, []types.Boxed{types.BoxI32(0x1ff)}, []types.Value{types.I32(0xff)}, "", nil},
			{"f32 rounds", func(x float32) float32 { return x }, []types.Boxed{types.BoxF64(1.1)}, []types.Value{types.F32(float32(1.1))}, "", nil},
			{"mixed banks", func(a int32, b float64, c int64) (float64, int64) { return b * 2, c + int64(a) },
				[]types.Boxed{types.BoxI32(1), types.BoxF64(1.5), types.BoxI64(10)}, []types.Value{types.F64(3), types.I64(11)}, "", nil},
			{"no results", func(int32) {}, []types.Boxed{types.BoxI32(1)}, []types.Value{}, "", nil},
			{"sin +inf", math.Sin, []types.Boxed{types.BoxF64(math.Inf(1))}, []types.Value{types.F64(math.NaN())}, "", nil},
			{"sin -0", math.Sin, []types.Boxed{types.BoxF64(math.Copysign(0, -1))}, []types.Value{types.F64(math.Copysign(0, -1))}, "", nil},
			{"sin subnormal", math.Sin, []types.Boxed{types.BoxF64(math.Float64frombits(1))}, []types.Value{types.F64(math.Float64frombits(1))}, "", nil},
			{"int8 and uint8 params widen", add, []types.Boxed{types.BoxI8(-3), types.BoxI32(200)}, []types.Value{types.I64(197)}, "", nil},
			{"int8 param overflows", add, []types.Boxed{types.BoxI32(300), types.BoxI32(1)}, nil, "function param 0: value overflow: 300 overflows int8", interp.ErrValueOverflow},
			{"uint8 param overflows", add, []types.Boxed{types.BoxI32(1), types.BoxI32(-1)}, nil, "function param 1: value overflow: 4294967295 overflows uint8", interp.ErrValueOverflow},
			{"float for an int8 param", add, []types.Boxed{types.BoxF64(1), types.BoxI32(1)}, nil, "function param 0: type mismatch: source=types.F64 target=int8", interp.ErrTypeMismatch},
			{"16 integer results keep their order", func() (int32, int32, int32, int32, int32, int32, int32, int32,
				int32, int32, int32, int32, int32, int32, int32, int32) {
				return 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16
			}, nil, counting(16), "", nil},
			{"17 integer results keep their order", func() (int32, int32, int32, int32, int32, int32, int32, int32,
				int32, int32, int32, int32, int32, int32, int32, int32, int32) {
				return 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17
			}, nil, counting(17), "", nil},
			{"int for a string param", func(x string) string { return x }, []types.Boxed{types.BoxI32(1)}, nil, "function param 0: type mismatch: source=types.I32 target=string", interp.ErrTypeMismatch},
		} {
			before := liveRefs(i)

			got, err := call(t, i, r, tc.fn, tc.params...)
			if tc.err != "" {
				require.EqualError(t, err, tc.err, tc.name)
				require.ErrorIs(t, err, tc.is, tc.name)
				require.Equal(t, before, liveRefs(i), tc.name)
				continue
			}
			require.NoError(t, err, tc.name)
			require.Len(t, got, len(tc.want), tc.name)
			for idx, want := range tc.want {
				require.Equal(t, bitsOf(want), bitsOf(got[idx]), "%s at result %d", tc.name, idx)
			}
		}
	})

	t.Run("a scalar func runs only after every argument converts", func(t *testing.T) {
		i := interp.MustNew(program.New(nil), interp.WithThreshold(-1))
		defer i.Close()
		calls := 0
		fn, err := interp.NewRegistry().Marshal(i, func(a int32, b int8) int32 {
			calls++
			return a + int32(b)
		})
		require.NoError(t, err)
		host := fn.(*interp.HostFunction)

		got := make([]types.Boxed, 1)
		_, _, err = host.Fn(i, []types.Boxed{types.BoxI32(9)}, got)
		require.ErrorIs(t, err, interp.ErrTypeMismatch)
		require.Equal(t, make([]types.Boxed, 1), got)
		_, _, err = host.Fn(i, []types.Boxed{types.BoxI32(9), types.BoxI32(128)}, got)
		require.EqualError(t, err, "function param 1: value overflow: 128 overflows int8")
		require.Equal(t, make([]types.Boxed, 1), got)
		require.Zero(t, calls)

		got = make([]types.Boxed, 1)
		_, _, err = host.Fn(i, []types.Boxed{types.BoxI32(10), types.BoxI32(-128)}, got)
		require.NoError(t, err)
		require.Equal(t, []types.Boxed{types.BoxI32(-118)}, got)
		require.Equal(t, 1, calls)
	})

	t.Run("a scalar func call allocates nothing", func(t *testing.T) {
		testenv.MustHaveArch(t, "arm64")
		i := interp.MustNew(program.New(nil), interp.WithThreshold(-1))
		r := interp.NewRegistry()
		defer i.Close()

		fn, err := r.Marshal(i, func(x float64) float64 { return x * 2 })
		require.NoError(t, err)
		host := fn.(*interp.HostFunction)
		params, results := []types.Boxed{types.BoxF64(1.5)}, make([]types.Boxed, 1)

		allocs := testing.AllocsPerRun(100, func() {
			_, _, err := host.Fn(i, params, results)
			require.NoError(t, err)
		})
		require.Zero(t, allocs)

		wide, err := r.Marshal(i, func(x int64) int32 { return int32(x >> 50) })
		require.NoError(t, err)
		addr, err := i.Alloc(types.I64(5 << 50))
		require.NoError(t, err)
		params = []types.Boxed{types.BoxRef(addr)}
		allocs = testing.AllocsPerRun(100, func() {
			_, _, err := wide.(*interp.HostFunction).Fn(i, params, results)
			require.NoError(t, err)
		})
		require.Zero(t, allocs)
		require.Equal(t, types.BoxI32(5), results[0])
	})

	t.Run("a func that returns its reference param hands back a reference of its own", func(t *testing.T) {
		i := interp.MustNew(program.New(nil), interp.WithThreshold(-1))
		r := interp.NewRegistry()
		defer i.Close()

		fn, err := r.Marshal(i, func(v types.Value) types.Value { return v })
		require.NoError(t, err)
		addr, err := i.Alloc(types.String("kept"))
		require.NoError(t, err)
		results := make([]types.Boxed, 1)

		_, _, err = fn.(*interp.HostFunction).Fn(i, []types.Boxed{types.BoxRef(addr)}, results)
		require.NoError(t, err)
		require.Equal(t, types.KindRef, results[0].Kind())
		count, err := i.RefCount(addr)
		require.NoError(t, err)
		require.Equal(t, 1, count)
		count, err = i.RefCount(results[0].Ref())
		require.NoError(t, err)
		require.Equal(t, 1, count)
		require.NoError(t, i.Release(results[0].Ref()))
	})

	t.Run("a scalar func called from a Close leaves its caller's results alone", func(t *testing.T) {
		i := interp.MustNew(program.New(nil), interp.WithThreshold(-1))
		r := interp.NewRegistry()
		defer i.Close()

		fn, err := r.Marshal(i, func(x int32) int32 { return x * 2 })
		require.NoError(t, err)
		host := fn.(*interp.HostFunction)
		closer := &sinkCloser{sink: func(string) error {
			_, _, err := host.Fn(i, []types.Boxed{types.BoxI32(5)}, make([]types.Boxed, 1))
			return err
		}}
		addr, err := i.Alloc(closer)
		require.NoError(t, err)

		got := make([]types.Boxed, 1)
		_, _, err = host.Fn(i, []types.Boxed{types.BoxI32(1)}, got)
		require.NoError(t, err)
		require.NoError(t, i.Release(addr))
		require.Equal(t, 1, closer.calls)
		require.NoError(t, closer.err)
		require.Equal(t, []types.Boxed{types.BoxI32(2)}, got)
	})

	t.Run("a scalar func whose param conversion runs the VM keeps its params", func(t *testing.T) {
		setup := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		inner, err := r.Marshal(setup, func(x int32) int32 { return x + 2 })
		require.NoError(t, err)
		require.NoError(t, setup.Close())

		g := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL), instr.MustNew(instr.RETURN)).MustBuild()
		i := interp.MustNew(program.New(nil, program.WithConstants(g, inner)), interp.WithThreshold(-1))
		defer i.Close()
		callee, err := i.Const(0)
		require.NoError(t, err)
		require.NoError(t, r.Unmarshal(i, callee, &hooked))
		got, err := call(t, i, r, func(a int32, h marshalHook) int32 { return a*1000 + int32(h) }, types.BoxI32(7), types.BoxI32(40))
		require.NoError(t, err)
		require.Equal(t, []types.Value{types.I32(7042)}, got)
	})

	t.Run("a scalar func leaves a conversion in flight alone", func(t *testing.T) {
		i := interp.MustNew(program.New(nil), interp.WithThreshold(-1))
		r := interp.NewRegistry()
		defer i.Close()

		inner, err := r.Marshal(i, func() int64 { return 1 << 60 })
		require.NoError(t, err)
		require.NoError(t, r.Unmarshal(i, inner, &widened))
		view, err := r.Marshal(i, &marshalHostPair{Pair: marshalPair{Name: "held"}})
		require.NoError(t, err)

		before := liveRefs(i)
		_, err = view.(*interp.HostStruct).Field(i, 0)
		require.Error(t, err)
		require.Equal(t, before, liveRefs(i))
	})

	t.Run("a scalar func releases its first result when a later one fails", func(t *testing.T) {
		i := interp.MustNew(program.New(nil), interp.WithThreshold(-1), interp.WithHeapLimit(2))
		r := interp.NewRegistry()
		defer i.Close()

		fn, err := r.Marshal(i, func() (int64, int64) { return 1 << 60, 1 << 61 })
		require.NoError(t, err)
		before := liveRefs(i)

		_, _, err = fn.(*interp.HostFunction).Fn(i, nil, make([]types.Boxed, 2))
		require.ErrorContains(t, err, "function return 1")
		require.Equal(t, before, liveRefs(i))
	})

	t.Run("a scalar func recursing through a VM function keeps its own results", func(t *testing.T) {
		var down func(int32) int32
		setup := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		fn, err := r.Marshal(setup, func(n int32) int32 {
			if n == 0 {
				return 0
			}
			return n + down(n-1)
		})
		require.NoError(t, err)
		require.NoError(t, setup.Close())

		g := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL), instr.MustNew(instr.RETURN)).MustBuild()
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
		}, program.WithConstants(g, fn))
		for _, opts := range [][]interp.Option{{interp.WithThreshold(-1)}, {interp.WithThreshold(1)}} {
			i := interp.MustNew(prog, opts...)
			callee, err := i.Const(0)
			require.NoError(t, err)
			require.NoError(t, r.Unmarshal(i, callee, &down))

			require.NoError(t, i.Run(context.Background()))
			got, err := i.Pop()
			require.NoError(t, err)
			require.Equal(t, types.I32(15), got)
			require.NoError(t, i.Close())
		}
	})

	t.Run("map key reachable from a guest lookup", func(t *testing.T) {
		// A marshaled entry must be indexed the way MAP_GET indexes the same
		// key, or guest code cannot reach it.
		for _, tc := range []struct {
			name  string
			value any
			key   instr.Instruction
			want  types.Value
		}{
			{
				name:  "concrete primitive key",
				value: map[int32]int32{1: 7},
				key:   instr.MustNew(instr.I32_CONST, 1),
				want:  types.I32(7),
			},
			{
				name:  "primitive key in a dynamic map",
				value: map[any]int32{int32(1): 7},
				key:   instr.MustNew(instr.I32_CONST, 1),
				want:  types.I32(7),
			},
			{
				name:  "string key",
				value: map[string]int32{"a": 7},
				key:   instr.MustNew(instr.CONST_GET, 0),
				want:  types.I32(7),
			},
			{
				name:  "string key in a dynamic map",
				value: map[any]int32{"a": 7},
				key:   instr.MustNew(instr.CONST_GET, 0),
				want:  types.I32(7),
			},
			{
				name:  "dynamic key outside the canonical Go type",
				value: map[any]int32{true: 7},
				key:   instr.MustNew(instr.I32_CONST, 1),
				want:  types.I32(0),
			},
			{
				name:  "i64 key past the boxed payload",
				value: map[int64]int32{1 << 50: 7},
				key:   instr.MustNew(instr.I64_CONST, 1<<50),
				want:  types.I32(7),
			},
		} {
			prog := program.New(
				[]instr.Instruction{instr.MustNew(instr.GLOBAL_GET, 0), tc.key, instr.MustNew(instr.MAP_GET)},
				program.WithGlobals(types.TypeAny()),
				program.WithConstants(types.String("a")))
			i := interp.MustNew(prog)
			r := interp.NewRegistry()
			defer i.Close()

			value, err := r.Marshal(i, tc.value)
			require.NoError(t, err, tc.name)
			require.NoError(t, i.Push(value), tc.name)
			boxed, err := i.PopBoxed()
			require.NoError(t, err, tc.name)
			require.NoError(t, i.SetGlobal(0, boxed), tc.name)
			require.NoError(t, i.Run(context.Background()), tc.name)

			got, err := i.Pop()
			require.NoError(t, err, tc.name)
			require.Equal(t, tc.want, got, tc.name)
		}
	})

	t.Run("a scalar key is stored without a heap reference", func(t *testing.T) {
		// One heap slot is the permanent null, so this interpreter can allocate
		// nothing: a key routed through a slot would exhaust the heap here.
		i := interp.MustNew(program.New(nil), interp.WithHeapLimit(1))
		r := interp.NewRegistry()
		defer i.Close()

		// A view keys straight into the Go map, so no key is ever routed
		// through a slot; the guest lookup itself is covered by the table above.
		value, err := r.Marshal(i, map[int64]int32{1 << 50: 7})
		require.NoError(t, err)
		require.IsType(t, &interp.HostMap{}, value)
	})

	t.Run("every scalar key kind reaches its entry", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		text, err := i.Alloc(types.String("a"))
		require.NoError(t, err)

		for _, tt := range []struct {
			name  string
			value any
			key   types.Boxed
		}{
			{name: "bool", value: map[bool]int32{true: 7}, key: types.BoxI1(true)},
			{name: "int8", value: map[int8]int32{-3: 7}, key: types.BoxI8(-3)},
			{name: "int32", value: map[int32]int32{math.MinInt32: 7}, key: types.BoxI32(math.MinInt32)},
			{name: "int64", value: map[int64]int32{-9: 7}, key: types.BoxI64(-9)},
			{name: "float32", value: map[float32]int32{-1.5: 7}, key: types.BoxF32(-1.5)},
			{name: "float64", value: map[float64]int32{-1.5: 7}, key: types.BoxF64(-1.5)},
			{name: "string", value: map[string]int32{"a": 7}, key: types.BoxRef(text)}} {
			value, err := r.Marshal(i, tt.value)
			require.NoError(t, err)

			got, ok, err := value.(*interp.HostMap).Load(i, tt.key)
			require.NoError(t, err)
			require.True(t, ok)
			require.Equal(t, types.BoxI32(7), got)
		}
	})

	t.Run("a map key that converts one way only cannot be looked up", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry(interp.WithMarshaler(
			reflect.TypeFor[codecWide](), types.TypeI32(),
			interp.MarshalerFunc(func(*interp.Encoder, unsafe.Pointer) (types.Value, error) {
				return types.I64(math.MaxInt32 + 1), nil
			})))
		defer i.Close()

		value, err := r.Marshal(i, map[codecWide]int32{0: 7})
		require.NoError(t, err)

		// A view converts a key on the way in rather than at marshal time, so a
		// key type that converts in one direction only cannot be looked up.
		_, _, err = value.(*interp.HostMap).Load(i, types.BoxI32(0))
		require.ErrorIs(t, err, interp.ErrUnsupportedMarshalType)
	})

	t.Run("a nil pointer key is a key like any other", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()

		value, err := r.Marshal(i, map[*int32]int32{nil: 7})
		require.NoError(t, err)

		// A view keys by the Go pointer itself, so a nil key is a key like any
		// other rather than one that collides with a zero-valued pointee.
		got, ok, err := value.(*interp.HostMap).Load(i, types.BoxedNull)
		require.NoError(t, err)
		require.True(t, ok)
		require.Equal(t, types.BoxI32(7), got)
	})

	t.Run("a host view reads a field holding a VM value", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()

		value, err := r.Marshal(i, &codecHeld{Count: 7, Held: types.I32(1)})
		require.NoError(t, err)
		host := value.(*interp.HostStruct)

		// One layout serves the value and the pointer, so a VM-valued field
		// keeps its slot.
		typ, ok := host.Type().(*types.StructType)
		require.True(t, ok)
		require.Len(t, typ.Fields, 2)
		require.Equal(t, "Held", typ.Fields[1].Name)

		got, err := host.Field(i, 1)
		require.NoError(t, err)
		require.Equal(t, types.BoxI32(1), got)
	})

	t.Run("a registered marshaler wins over the host rule", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry(interp.WithMarshaler(
			reflect.TypeFor[codecHeld](), types.TypeI32(),
			interp.MarshalerFunc(func(_ *interp.Encoder, p unsafe.Pointer) (types.Value, error) {
				return types.I32((*codecHeld)(p).Count), nil
			})))
		defer i.Close()

		value, err := r.Marshal(i, codecHeld{Count: 7})
		require.NoError(t, err)
		require.Equal(t, types.I32(7), value)
	})

	t.Run("a method runs against a struct guest code built", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		fn, err := r.Marshal(i, (*marshalHostFields).Bump)
		require.NoError(t, err)

		// Not a host value: the receiver decodes into a fresh Go struct, so the
		// call still runs and the mutation stays on that copy.
		typ := types.NewStructType(types.NewStructField(types.TypeI32(), types.WithName("Count")))
		recv, err := i.Alloc(types.NewStruct(i.Heap(), typ, types.BoxI32(5)))
		require.NoError(t, err)

		got := make([]types.Boxed, 1)
		_, _, err = fn.(*interp.HostFunction).Fn(i, []types.Boxed{types.BoxRef(recv), types.BoxI32(2)}, got)
		require.NoError(t, err)
		require.Equal(t, []types.Boxed{types.BoxI32(7)}, got)
	})

	t.Run("a marshaled alias keeps its target alive", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		addr, err := i.Alloc(types.String("payload"))
		require.NoError(t, err)

		value, err := r.Marshal(i, codecAlias{Target: types.Ref(addr)})
		require.NoError(t, err)
		require.NoError(t, i.Release(addr))

		got, err := i.Load(value.(*types.Struct).Field(0).Ref())
		require.NoError(t, err)
		require.Equal(t, types.String("payload"), got)
	})

	t.Run("a failed conversion releases what it published", func(t *testing.T) {
		for _, tt := range []struct {
			name  string
			value any
		}{
			// A slice and a map are views now: they publish nothing while
			// converting, so only a copying conversion can strand a reference.
			{name: "struct", value: codecStrings{A: "aaa", B: "bbb", C: "ccc"}},
			{name: "array", value: [3]string{"aaa", "bbb", "ccc"}}} {
			i := interp.MustNew(program.New(nil), interp.WithHeapLimit(3))
			r := interp.NewRegistry()

			_, err := r.Marshal(i, tt.value)
			require.ErrorIs(t, err, interp.ErrHeapExhausted)

			addr, err := i.Alloc(types.String("x"))
			require.NoError(t, err)
			require.NoError(t, i.Release(addr))
			require.NoError(t, i.Close())
		}
	})

	t.Run("a failed conversion releases what it published around a nested one", func(t *testing.T) {
		i := interp.MustNew(program.New(nil), interp.WithThreshold(-1))
		defer i.Close()
		var r *interp.Registry
		r = interp.NewRegistry(interp.WithMarshaler(reflect.TypeFor[marshalTag](), types.TypeAny(), interp.MarshalerFunc(
			func(e *interp.Encoder, _ unsafe.Pointer) (types.Value, error) {
				if _, err := r.Marshal(e.Interp(), "inner"); err != nil {
					return nil, err
				}
				return nil, errors.New("inner fails after a nested marshal")
			})))
		before := liveRefs(i)

		_, err := r.Marshal(i, struct {
			S string
			X marshalTag
		}{S: "outer"})

		require.ErrorContains(t, err, "inner fails")
		require.Equal(t, before, liveRefs(i))
	})

	t.Run("recursive type", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		src := &codecNode{Value: 1, Next: &codecNode{Value: 2}}

		value, err := r.Marshal(i, src)
		require.NoError(t, err)
		var dst codecNode
		require.NoError(t, r.Unmarshal(i, value, &dst))
		require.Equal(t, int32(1), dst.Value)
		require.Equal(t, int32(2), dst.Next.Value)
		require.Nil(t, dst.Next.Next)
	})

	t.Run("cycle", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()

		// A struct behind a pointer is a view, and a view is shallow, so a
		// self-referential one converts instead of recursing: the guest walks
		// it a field at a time, and each step produces the next view.
		node := &struct{ Next any }{}
		node.Next = node
		value, err := r.Marshal(i, node)
		require.NoError(t, err)
		require.IsType(t, &interp.HostStruct{}, value)

		// Every container is a view, so the copying walk that can still reach
		// itself is a pointer to something no view stands for. That one has to
		// refuse.
		var self any
		self = &self
		_, err = r.Marshal(i, &self)
		require.ErrorIs(t, err, interp.ErrMarshalCycle)
	})

	t.Run("copies values that share an address but not a type", func(t *testing.T) {
		for _, tt := range []struct {
			name  string
			value any
		}{
			{name: "slice of arrays", value: [][2]any{{1, "a"}}},
			{name: "struct whose first field is an array", value: []struct{ A [2]any }{{}}},
		} {
			i := interp.MustNew(program.New(nil))
			r := interp.NewRegistry()
			view, err := r.Marshal(i, tt.value)
			require.NoError(t, err, tt.name)

			_, err = view.(*interp.HostArray).Clone(i)

			require.NoError(t, err, tt.name)
			require.NoError(t, i.Close(), tt.name)
		}
	})

	t.Run("unsupported type", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()

		_, err := r.Marshal(i, make(chan int))
		require.ErrorIs(t, err, interp.ErrUnsupportedMarshalType)
		_, err = r.Marshal(i, func(chan int) {})
		require.ErrorIs(t, err, interp.ErrUnsupportedMarshalType)
	})

	t.Run("shared nested type", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()

		first, err := r.Marshal(i, codecFirst{})
		require.NoError(t, err)
		second, err := r.Marshal(i, codecSecond{})
		require.NoError(t, err)

		// A struct type is built once per compile, so the two outer types hold
		// the same one only when the nested type was compiled once.
		lhs := first.Type().(*types.StructType)
		rhs := second.Type().(*types.StructType)
		require.Same(t, lhs.Fields[0].Type, rhs.Fields[0].Type)
	})

	t.Run("shared nested type across interpreters", func(t *testing.T) {
		r := interp.NewRegistry()
		i1 := interp.MustNew(program.New(nil))
		defer i1.Close()
		i2 := interp.MustNew(program.New(nil))
		defer i2.Close()

		var wg sync.WaitGroup
		var err1, err2 error
		var v1, v2 types.Value
		wg.Add(2)
		go func() {
			defer wg.Done()
			v1, err1 = r.Marshal(i1, codecFirst{})
		}()
		go func() {
			defer wg.Done()
			v2, err2 = r.Marshal(i2, codecSecond{})
		}()
		wg.Wait()

		require.NoError(t, err1)
		require.NoError(t, err2)
		require.IsType(t, &types.Struct{}, v1)
		require.IsType(t, &types.Struct{}, v2)
	})

	t.Run("leaves every count as it was under every heap limit", func(t *testing.T) {
		type leaf struct {
			Name string
			Wide int64
			Any  any
		}
		type pair struct{ A, B any }
		value := pair{leaf{"a", 1 << 60, "b"}, pair{pair{"c", leaf{"d", 1 << 61, nil}}, "tail"}}
		list := []any{value, "x", value, int64(1 << 60)}
		dict := map[string]any{"x": value, "y": "z"}
		convert := map[string]func(vm *interp.Interpreter) (types.Value, error){
			"struct": func(vm *interp.Interpreter) (types.Value, error) { return interp.NewRegistry().Marshal(vm, value) },
			"array": func(vm *interp.Interpreter) (types.Value, error) {
				view, err := interp.NewRegistry().Marshal(vm, &list)
				if err != nil {
					return nil, err
				}
				return view.(*interp.HostArray).Clone(vm)
			},
			"map": func(vm *interp.Interpreter) (types.Value, error) {
				view, err := interp.NewRegistry().Marshal(vm, &dict)
				if err != nil {
					return nil, err
				}
				return view.(*interp.HostMap).Clone(vm)
			},
		}
		for name, run := range convert {
			limits(t, name, run)
		}
	})

	t.Run("a slot says by its Go type whether it compares by value", func(t *testing.T) {
		type pair struct{ A, B int32 }
		type opaque struct {
			A    int32
			note int32
		}
		r := interp.NewRegistry(interp.WithMarshaler(reflect.TypeFor[big.Int](), types.TypeAny(), interp.MarshalerFunc(
			func(_ *interp.Encoder, p unsafe.Pointer) (types.Value, error) {
				return &keyed{name: (*big.Int)(p).String()}, nil
			})))
		plain := func(v any) func(*interp.Interpreter) any {
			return func(*interp.Interpreter) any { return v }
		}
		held := func(form func(types.Boxed) any) func(*interp.Interpreter) any {
			return func(vm *interp.Interpreter) any {
				addr, err := vm.Alloc(&keyed{name: "h"})
				require.NoError(t, err)
				return form(types.BoxRef(addr))
			}
		}
		got, want := map[string][]bool{}, map[string][]bool{}

		for _, tt := range []struct {
			name  string
			value func(*interp.Interpreter) any
			want  bool
		}{
			{name: "struct", value: plain(pair{A: 1, B: 2}), want: true},
			{name: "scalar array", value: plain([2]int32{1, 2}), want: true},
			{name: "reference array", value: plain([2]string{"a", "b"}), want: true},
			{name: "complex", value: plain(complex(1, 2)), want: true},
			{name: "keyer", value: plain(&keyed{name: "k"}), want: true},
			{name: "registered keyer", value: plain(*big.NewInt(7)), want: true},
			{name: "pointer to a registered keyer", value: plain(big.NewInt(7)), want: true},
			{name: "converting keyer", value: plain(codecKeyed{name: "k"}), want: true},
			{name: "pointer to a struct", value: plain(&pair{A: 1})},
			{name: "pointer to an array", value: plain(&[2]int32{1, 2})},
			{name: "slice", value: plain([]int32{1})},
			{name: "map", value: plain(map[int32]int32{1: 2})},
			{name: "func", value: plain(func() {})},
			{name: "struct exposed as a view", value: plain(opaque{A: 1})},
			{name: "value Boxed", value: held(func(w types.Boxed) any { return w.ToValue() }), want: true},
			{name: "pointer Boxed", value: held(func(w types.Boxed) any { return w })},
			{name: "Ref", value: held(func(w types.Boxed) any { return types.Ref(w.Ref()) })},
		} {
			i := interp.MustNew(program.New(nil))
			v := reflect.ValueOf(tt.value(i))
			typ := v.Type()
			before := counts(i)
			var forms []bool

			// marshal converts src and holds the result until the returned func.
			marshal := func(src any) (types.Value, func()) {
				value, err := r.Marshal(i, src)
				require.NoError(t, err)
				addr, err := i.Alloc(value)
				require.NoError(t, err)
				return value, func() { require.NoError(t, i.Release(addr)) }
			}
			read := func(word types.Boxed, err error) {
				require.NoError(t, err)
				forms = append(forms, word.ByValue())
				i.Heap().Release(word)
			}

			fields := reflect.New(reflect.StructOf([]reflect.StructField{
				{Name: "Typed", Type: typ}, {Name: "Any", Type: reflect.TypeFor[any]()},
			}))
			fields.Elem().Field(0).Set(v)
			fields.Elem().Field(1).Set(v)
			object, release := marshal(fields.Elem().Interface())
			st := object.(*types.Struct)
			forms = append(forms, types.Boxed(st.Raw(0)).ByValue(), types.Boxed(st.Raw(1)).ByValue())
			release()

			for _, elem := range []reflect.Type{typ, reflect.TypeFor[any]()} {
				array := reflect.New(reflect.ArrayOf(1, elem)).Elem()
				array.Index(0).Set(v)
				object, release = marshal(array.Interface())
				require.IsType(t, (*types.Array)(nil), object)
				forms = append(forms, object.(*types.Array).Index(0).ByValue())
				release()
			}

			object, release = marshal(fields.Interface())
			read(object.(*interp.HostStruct).Field(i, 0))
			release()

			slice := reflect.MakeSlice(reflect.SliceOf(typ), 1, 1)
			slice.Index(0).Set(v)
			object, release = marshal(slice.Interface())
			read(object.(*interp.HostArray).Index(i, 0))
			release()

			values := reflect.MakeMap(reflect.MapOf(reflect.TypeFor[int32](), typ))
			values.SetMapIndex(reflect.ValueOf(int32(1)), v)
			object, release = marshal(values.Interface())
			word, ok, err := object.(*interp.HostMap).Load(i, types.BoxI32(1))
			require.True(t, ok)
			read(word, err)
			copied, err := object.(*interp.HostMap).Clone(i)
			require.NoError(t, err)
			addr, err := i.Alloc(copied)
			require.NoError(t, err)
			copied.Range(func(_, value types.Boxed) bool {
				forms = append(forms, value.ByValue())
				return true
			})
			require.NoError(t, i.Release(addr))
			release()

			if typ.Comparable() {
				keys := reflect.MakeMap(reflect.MapOf(typ, reflect.TypeFor[int32]()))
				keys.SetMapIndex(v, reflect.ValueOf(int32(1)))
				object, release = marshal(keys.Interface())
				copied, err = object.(*interp.HostMap).Clone(i)
				require.NoError(t, err)
				addr, err = i.Alloc(copied)
				require.NoError(t, err)
				copied.Range(func(key, _ types.Boxed) bool {
					forms = append(forms, key.ByValue())
					return true
				})
				require.NoError(t, i.Release(addr))
				release()
			}

			result := reflect.MakeFunc(reflect.FuncOf(nil, []reflect.Type{typ}, false), func([]reflect.Value) []reflect.Value {
				return []reflect.Value{v}
			})
			fn, err := r.Marshal(i, result.Interface())
			require.NoError(t, err)
			addr, err = i.Alloc(fn)
			require.NoError(t, err)
			results := make([]types.Boxed, 1)
			_, _, err = i.Invoke(context.Background(), types.BoxRef(addr), nil, results)
			read(results[0], err)
			require.NoError(t, i.Release(addr))
			require.Equal(t, before, counts(i))

			bound, err := r.Marshal(i, reflect.MakeFunc(reflect.FuncOf([]reflect.Type{typ}, nil, false),
				func([]reflect.Value) []reflect.Value { return nil }).Interface())
			require.NoError(t, err)
			store := types.NewFunction(bound.Type().(*types.FunctionType), nil, []instr.Instruction{
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.GLOBAL_SET, 0), instr.MustNew(instr.RETURN),
			})
			callee := interp.MustNew(program.New(nil, program.WithConstants(store), program.WithGlobals(types.TypeAny())))
			fnWord, err := callee.Const(0)
			require.NoError(t, err)
			call := reflect.New(reflect.FuncOf([]reflect.Type{typ}, []reflect.Type{reflect.TypeFor[error]()}, false))
			require.NoError(t, r.Unmarshal(callee, fnWord, call.Interface()))
			require.Nil(t, call.Elem().Call([]reflect.Value{reflect.ValueOf(tt.value(callee))})[0].Interface())
			param, err := callee.Global(0)
			require.NoError(t, err)
			forms = append(forms, param.ByValue())

			got[tt.name] = forms
			routes := len(forms)
			want[tt.name] = slices.Repeat([]bool{tt.want}, routes)
			require.NoError(t, callee.Close())
			require.NoError(t, i.Close())
		}

		require.Equal(t, want, got)
	})

	t.Run("a Boxed keeps its form and a Ref is a pointer", func(t *testing.T) {
		type held struct {
			Value   types.Boxed
			Pointer types.Boxed
			Ref     types.Ref
			Any     any
		}
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		r := interp.NewRegistry()
		addr, err := i.Alloc(&keyed{name: "k"})
		require.NoError(t, err)
		pointer := types.BoxRef(addr)
		value := pointer.ToValue()

		object, err := r.Marshal(i, held{Value: value, Pointer: pointer, Ref: types.Ref(addr), Any: value})
		require.NoError(t, err)
		st := object.(*types.Struct)
		got := make([]types.Boxed, len(st.Typ.Fields))
		for k := range got {
			got[k] = types.Boxed(st.Raw(k))
		}
		require.Equal(t, []types.Boxed{value, pointer, pointer, value}, got)

		keys, err := r.Marshal(i, map[types.Boxed]int32{value: 1})
		require.NoError(t, err)
		copied, err := keys.(*interp.HostMap).Clone(i)
		require.NoError(t, err)
		var kept []types.Boxed
		copied.Range(func(k, _ types.Boxed) bool {
			kept = append(kept, k)
			return true
		})
		require.Equal(t, []types.Boxed{value}, kept)

		before := counts(i)
		_, err = r.Marshal(i, held{Value: value, Any: types.BoxRef(99)})
		require.ErrorIs(t, err, interp.ErrSegmentationFault)
		require.Equal(t, before, counts(i))

		owned, err := i.Load(addr)
		require.NoError(t, err)
		object, err = r.Marshal(i, struct{ V any }{V: owned})
		require.NoError(t, err)
		require.Equal(t, value, types.Boxed(object.(*types.Struct).Raw(0)))
	})

	t.Run("a scalar in an any slot is inline", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		object, err := interp.NewRegistry().Marshal(i, struct{ A, B, C, D, E any }{
			A: int32(1), B: int8(2), C: true, D: 1.5, E: int64(3),
		})
		require.NoError(t, err)
		st := object.(*types.Struct)
		got := make([]types.Boxed, len(st.Typ.Fields))
		for k := range got {
			got[k] = types.Boxed(st.Raw(k))
		}
		require.Equal(t, []types.Boxed{types.BoxI32(1), types.BoxI8(2), types.BoxI1(true), types.BoxF64(1.5), types.BoxI64(3)}, got)
	})

	t.Run("value references unmarshal as they did", func(t *testing.T) {
		type pair struct{ A, B int32 }
		type held struct {
			S pair
			A [2]string
			P *pair
			K *keyed
		}
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		r := interp.NewRegistry()
		before := counts(i)
		in := held{S: pair{A: 1}, A: [2]string{"a", "b"}, P: &pair{B: 2}, K: &keyed{name: "k"}}

		object, err := r.Marshal(i, in)
		require.NoError(t, err)
		addr, err := i.Alloc(object)
		require.NoError(t, err)
		var out held
		require.NoError(t, r.Unmarshal(i, types.BoxRef(addr).ToValue(), &out))
		require.NoError(t, i.Release(addr))

		require.Equal(t, in, out)
		require.Equal(t, before, counts(i))
	})

	t.Run("a pointer to a recursive struct is a pointer", func(t *testing.T) {
		type node struct {
			V    int32
			Next *node
		}
		for _, first := range []any{node{}, &node{}} {
			i := interp.MustNew(program.New(nil))
			r := interp.NewRegistry()
			_, err := r.Marshal(i, first)
			require.NoError(t, err)

			object, err := r.Marshal(i, struct {
				P *node
				V node
			}{P: &node{Next: &node{}}, V: node{Next: &node{}}})
			require.NoError(t, err)
			outer := object.(*types.Struct)
			inner, err := i.Load(types.Boxed(outer.Raw(1)).Ref())
			require.NoError(t, err)
			require.Equal(t, []bool{false, true, false}, []bool{
				types.Boxed(outer.Raw(0)).ByValue(),
				types.Boxed(outer.Raw(1)).ByValue(),
				types.Boxed(inner.(*types.Struct).Raw(1)).ByValue(),
			})
			require.NoError(t, i.Close())
		}
	})

	t.Run("map keys are found by a key bytecode builds", func(t *testing.T) {
		type named struct {
			A int32
			B string
		}
		r := interp.NewRegistry()
		got := map[string][]bool{}

		for _, tt := range []struct {
			name  string
			value any
			build func(b *instr.Builder)
		}{
			{name: "array", value: map[[2]int64]int32{{1, 2}: 7}, build: func(b *instr.Builder) {
				b.Emit(instr.I64_CONST, 1).Emit(instr.I64_CONST, 2).Emit(instr.I32_CONST, 2).Emit(instr.ARRAY_NEW, 0)
			}},
			{name: "struct", value: map[named]int32{{A: 1, B: "x"}: 7}, build: func(b *instr.Builder) {
				b.Emit(instr.I32_CONST, 1).Emit(instr.CONST_GET, 0).Emit(instr.STRUCT_NEW, 0)
			}},
			{name: "complex", value: map[complex128]int32{complex(1, 2): 7}, build: func(b *instr.Builder) {
				b.Emit(instr.F64_CONST, math.Float64bits(1)).Emit(instr.F64_CONST, math.Float64bits(2)).Emit(instr.STRUCT_NEW, 0)
			}},
			{name: "keyer", value: map[*keyed]int32{{name: "9"}: 7}, build: func(b *instr.Builder) {
				b.Emit(instr.CONST_GET, 1)
			}},
		} {
			probe := interp.MustNew(program.New(nil))
			shape, err := r.Marshal(probe, tt.value)
			require.NoError(t, err)
			key := shape.Type().(*types.MapType).Key
			require.NoError(t, probe.Close())

			// Found by a value key and a pointer, in a copy and then in the view.
			for _, view := range []bool{false, true} {
				for _, op := range []instr.Opcode{instr.REF_TO_VALUE, instr.REF_TO_POINTER} {
					b := instr.NewBuilder()
					b.Emit(instr.GLOBAL_GET, 0)
					tt.build(b)
					b.Emit(op).Emit(instr.MAP_LOOKUP)
					code, err := b.Assemble()
					require.NoError(t, err)
					i := interp.MustNew(program.New(code,
						program.WithGlobals(types.TypeAny()),
						program.WithTypes(key),
						program.WithConstants(types.String("x"), &keyed{name: "9"})))
					value, err := r.Marshal(i, tt.value)
					require.NoError(t, err)
					if !view {
						value, err = value.(*interp.HostMap).Clone(i)
						require.NoError(t, err)
					}
					addr, err := i.Alloc(value)
					require.NoError(t, err)
					require.NoError(t, i.SetGlobal(0, types.BoxRef(addr)))
					require.NoError(t, i.Run(context.Background()))
					found, err := i.Pop()
					require.NoError(t, err)
					got[tt.name] = append(got[tt.name], found == types.I1(true))
					require.NoError(t, i.Close())
				}
			}
		}

		// A view decodes a key into its Go type, so it ignores the form and
		// compares a Keyer pointer as Go does.
		require.Equal(t, map[string][]bool{
			"array":   {true, false, true, true},
			"struct":  {true, false, true, true},
			"complex": {true, false, true, true},
			"keyer":   {true, false, false, false},
		}, got)
	})

	t.Run("a bigint a func takes and returns equals and keys like one bytecode has", func(t *testing.T) {
		r := interp.NewRegistry(
			interp.WithMarshaler(reflect.TypeFor[big.Int](), types.TypeAny(), interp.MarshalerFunc(
				func(_ *interp.Encoder, p unsafe.Pointer) (types.Value, error) {
					return &keyed{name: (*big.Int)(p).String()}, nil
				})),
			interp.WithUnmarshaler(reflect.TypeFor[big.Int](), interp.UnmarshalerFunc(
				func(d *interp.Decoder, val types.Value, p unsafe.Pointer) error {
					(*big.Int)(p).SetString(val.(*keyed).name, 10)
					return nil
				})))
		probe := interp.MustNew(program.New(nil))
		bound, err := r.Marshal(probe, func(n *big.Int) *big.Int { return n })
		require.NoError(t, err)
		require.NoError(t, probe.Close())

		// global 0 = fn(9); global 1 = map{global 0: 5}
		code, err := instr.NewBuilder().
			Emit(instr.CONST_GET, 1).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.GLOBAL_SET, 0).
			Emit(instr.I32_CONST, 1).Emit(instr.MAP_NEW_DEFAULT, 0).Emit(instr.GLOBAL_SET, 1).
			Emit(instr.GLOBAL_GET, 1).Emit(instr.GLOBAL_GET, 0).Emit(instr.I32_CONST, 5).Emit(instr.MAP_SET).
			Emit(instr.GLOBAL_GET, 0).Emit(instr.CONST_GET, 1).Emit(instr.REF_EQ).
			Emit(instr.GLOBAL_GET, 1).Emit(instr.CONST_GET, 1).Emit(instr.MAP_GET).
			Assemble()
		require.NoError(t, err)
		i := interp.MustNew(program.New(code,
			program.WithGlobals(types.TypeAny(), types.TypeAny()),
			program.WithTypes(types.NewMapType(types.TypeAny(), types.TypeI32())),
			program.WithConstants(bound, &keyed{name: "9"})))
		defer i.Close()

		require.NoError(t, i.Run(context.Background()))
		found, err := i.Pop()
		require.NoError(t, err)
		equal, err := i.Pop()
		require.NoError(t, err)
		require.Equal(t, []types.Value{types.I1(true), types.I32(5)}, []types.Value{equal, found})
	})

	t.Run("equality agrees with Go", func(t *testing.T) {
		type inner struct {
			A int8
			S string
		}
		type probe struct {
			I inner
			R [2]string
			N [2]int32
			F float64
			G float32
			P *inner
			D any
			Z complex128
			B bool
			W int64
		}
		rng := rand.New(rand.NewPCG(1, 2))
		text := func() string { return []string{"", "a"}[rng.IntN(2)] }
		float := func() float64 { return []float64{0, math.Copysign(0, -1), 1, math.NaN()}[rng.IntN(4)] }
		gen := func() probe {
			p := probe{
				I: inner{A: int8(rng.IntN(2)), S: text()},
				R: [2]string{text(), "z"},
				N: [2]int32{int32(rng.IntN(2)), 0},
				F: float(), G: float32(float()), Z: complex(float(), 0),
				B: rng.IntN(2) == 0, W: int64(rng.IntN(2)) << 60,
			}
			if rng.IntN(4) == 0 {
				p.P = &inner{}
			}
			switch rng.IntN(6) {
			case 0:
				p.D = int32(rng.IntN(2))
			case 1:
				p.D = float()
			case 2:
				p.D = text()
			case 3:
				p.D = inner{S: text()}
			case 4:
				p.D = [1]string{text()}
			}
			return p
		}
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		r := interp.NewRegistry()
		before := counts(i)
		var outcomes [2]bool

		for range 3000 {
			// Keep most pairs one field apart, so equal values occur.
			left, right := gen(), gen()
			if rng.IntN(4) != 0 {
				other := right
				right = left
				switch rng.IntN(4) {
				case 0:
					right.F = other.F
				case 1:
					right.D = other.D
				case 2:
					right.I = other.I
				}
			}
			if left.P != nil && right.P == left.P {
				// One pointer marshaled twice makes two views.
				right.P = &inner{}
			}
			object, err := r.Marshal(i, struct{ L, R probe }{left, right})
			require.NoError(t, err)
			holder, err := i.Alloc(object)
			require.NoError(t, err)
			st := object.(*types.Struct)
			got := i.Heap().Equal(types.Boxed(st.Raw(0)), types.Boxed(st.Raw(1)))
			require.Equal(t, left == right, got)
			if got {
				outcomes[1] = true
			} else {
				outcomes[0] = true
			}
			require.NoError(t, i.Release(holder))
		}
		require.Equal(t, [2]bool{true, true}, outcomes)
		require.Equal(t, before, counts(i))
	})

	t.Run("a view a func returns outlives the call", func(t *testing.T) {
		type opaque struct {
			A    int32
			note int32
		}
		type held struct{ List []int32 }
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		r := interp.NewRegistry()
		fn, err := r.Marshal(i, func() ([]int32, map[int32]int32, opaque, held) {
			return []int32{1, 2}, map[int32]int32{3: 4}, opaque{A: 5}, held{List: []int32{6}}
		})
		require.NoError(t, err)
		addr, err := i.Alloc(fn)
		require.NoError(t, err)
		results := make([]types.Boxed, 4)
		_, _, err = i.Invoke(context.Background(), types.BoxRef(addr), nil, results)
		require.NoError(t, err)

		var list []int32
		var table map[int32]int32
		var view opaque
		var nested held
		for k, dst := range []any{&list, &table, &view, &nested} {
			require.NoError(t, r.Unmarshal(i, results[k], dst))
			i.Heap().Release(results[k])
		}

		require.Equal(t, []any{[]int32{1, 2}, map[int32]int32{3: 4}, opaque{A: 5}, held{List: []int32{6}}}, []any{list, table, view, nested})
	})

	t.Run("a conversion that panics releases what it took and no more", func(t *testing.T) {
		r := interp.NewRegistry(interp.WithMarshaler(reflect.TypeFor[marshalCustom](), types.TypeI32(), interp.MarshalerFunc(
			func(*interp.Encoder, unsafe.Pointer) (types.Value, error) { panic(errPause) })))
		i := interp.MustNew(program.New(nil, program.WithConstants(
			types.NewFunction(&types.FunctionType{Params: []types.Type{types.TypeString(), types.TypeI32()}}, nil, []instr.Instruction{instr.MustNew(instr.RETURN)}))))
		defer i.Close()
		lent, err := i.Alloc(&keyed{name: "k"})
		require.NoError(t, err)
		bound, err := r.Marshal(i, func() (types.Boxed, [1]string, marshalCustom) { return types.BoxRef(lent), [1]string{"a"}, 1 })
		require.NoError(t, err)
		fn, err := i.Alloc(bound)
		require.NoError(t, err)
		callee, err := i.Const(0)
		require.NoError(t, err)
		var call func(string, marshalCustom) error
		require.NoError(t, r.Unmarshal(i, callee, &call))
		before := counts(i)

		_, err = r.Marshal(i, struct {
			A [1]string
			B marshalCustom
		}{A: [1]string{"a"}})
		require.ErrorIs(t, err, errPause)
		require.Equal(t, before, counts(i))

		_, _, err = i.Invoke(context.Background(), types.BoxRef(fn), nil, make([]types.Boxed, 3))
		require.ErrorIs(t, err, errPause)
		require.Equal(t, before, counts(i))

		require.PanicsWithValue(t, errPause, func() { _ = call("a", 1) })
		require.Equal(t, before, counts(i))
	})

	t.Run("a nil pointer to a VM value is null", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		object, err := interp.NewRegistry().Marshal(i, struct {
			Typed *keyed
			Any   any
			Value types.Value
		}{Any: (*keyed)(nil), Value: (*keyed)(nil)})
		require.NoError(t, err)
		st := object.(*types.Struct)

		require.Equal(t, []types.Boxed{types.BoxedNull, types.BoxedNull, types.BoxedNull},
			[]types.Boxed{types.Boxed(st.Raw(0)), types.Boxed(st.Raw(1)), types.Boxed(st.Raw(2))})
	})

	t.Run("a typed slot takes the reference a Marshaler returns, or null", func(t *testing.T) {
		typ := types.NewStructType(types.NewStructField(types.TypeString()))
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		object := types.NewStruct(i.Heap(), typ)
		addr, err := i.Alloc(object)
		require.NoError(t, err)
		returned := types.Value(types.BoxRef(addr).ToValue())
		r := interp.NewRegistry(interp.WithMarshaler(reflect.TypeFor[marshalCustom](), typ, interp.MarshalerFunc(
			func(*interp.Encoder, unsafe.Pointer) (types.Value, error) { return returned, nil })))

		value, err := r.Marshal(i, struct {
			V marshalCustom
			F func()
		}{})
		require.NoError(t, err)
		st := value.(*types.Struct)
		require.Equal(t, []types.Boxed{types.BoxRef(addr).ToValue(), types.BoxedNull},
			[]types.Boxed{types.Boxed(st.Raw(0)), types.Boxed(st.Raw(1))})

		held, err := i.Alloc(types.String("a"))
		require.NoError(t, err)
		before := counts(i)
		returned = types.NewStruct(i.Heap(), types.NewStructType(types.NewStructField(types.TypeAny())), types.BoxRef(held))
		_, err = r.Marshal(i, struct{ V marshalCustom }{})
		require.ErrorIs(t, err, interp.ErrTypeMismatch)
		require.Equal(t, before, counts(i))
	})

	t.Run("a uint8 array is an i32 array wherever it converts", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		r := interp.NewRegistry()

		array, err := r.Marshal(i, [2]uint8{1, 200})
		require.NoError(t, err)
		require.Equal(t, types.TypedArray[int32]{1, 200}, array)
		_, err = r.Marshal(i, struct{ Sum [2]uint8 }{})
		require.NoError(t, err)
		keys, err := r.Marshal(i, map[[2]uint8]int32{{1, 200}: 3})
		require.NoError(t, err)
		_, err = keys.(*interp.HostMap).Clone(i)
		require.NoError(t, err)
	})

	t.Run("a map whose keys cannot be compared leaves the heap as it was", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		name := "fails"
		view, err := interp.NewRegistry().Marshal(i, map[*keyed]string{{name: name}: "a", {name: name}: "b"})
		require.NoError(t, err)
		before := counts(i)

		_, err = func() (m *types.Map, err error) {
			defer func() { err, _ = recover().(error) }()
			return view.(*interp.HostMap).Clone(i)
		}()

		require.ErrorIs(t, err, errPause)
		require.Equal(t, before, counts(i))
	})
}

// limits runs convert under every heap limit up to one it fits.
func limits(t *testing.T, name string, convert func(vm *interp.Interpreter) (types.Value, error)) {
	t.Helper()
	failed, passed := 0, 0
	for limit := 2; limit < 48; limit++ {
		vm, err := interp.New(program.New([]instr.Instruction{instr.MustNew(instr.NOP)}), interp.WithHeapLimit(limit))
		require.NoError(t, err, name)
		before := counts(vm)
		out, err := convert(vm)
		if err == nil {
			var addr int
			if addr, err = vm.Alloc(out); err == nil {
				passed++
				require.NoError(t, vm.Release(addr))
			}
		}
		if err != nil {
			require.ErrorIs(t, err, interp.ErrHeapExhausted)
			failed++
		}
		require.Equal(t, before, counts(vm), "%s: limit %d", name, limit)
		require.NoError(t, vm.Close())
	}
	require.Positive(t, failed, name)
	require.Positive(t, passed, name)
}

func TestRegistry_Unmarshal(t *testing.T) {
	t.Run("a nested Unmarshal leaves the outer conversion its registry", func(t *testing.T) {
		i := interp.MustNew(program.New(nil), interp.WithThreshold(-1))
		defer i.Close()
		other := interp.NewRegistry()
		r := interp.NewRegistry(
			interp.WithUnmarshaler(reflect.TypeFor[marshalTag](), interp.UnmarshalerFunc(
				func(_ *interp.Decoder, val types.Value, p unsafe.Pointer) error {
					*(*marshalTag)(p) = marshalTag(val.(types.I32) * 1000)
					return nil
				})),
			interp.WithUnmarshaler(reflect.TypeFor[marshalCustom](), interp.UnmarshalerFunc(
				func(d *interp.Decoder, val types.Value, p unsafe.Pointer) error {
					var n int32
					if err := other.Unmarshal(d.Interp(), types.I32(1), &n); err != nil {
						return err
					}
					return d.Decode(val, reflect.TypeFor[marshalTag](), p)
				})))
		var got marshalCustom

		require.NoError(t, r.Unmarshal(i, types.I32(7), &got))
		require.Equal(t, marshalCustom(7000), got)
	})

	t.Run("converts VM values to Go values", func(t *testing.T) {
		var i32 int32
		var custom marshalCustom
		var stamp time.Time
		var values []types.Value
		var pair struct{ A, B int32 }

		for _, tt := range []struct {
			name  string
			value types.Value
			dst   any
			want  any
		}{
			{name: "scalar", value: types.I32(7), dst: &i32, want: int32(7)},
			{name: "value unmarshaler", value: types.I32(11), dst: &custom, want: marshalCustom(11)},
			{name: "standard library default", value: types.I64(123), dst: &stamp, want: time.Unix(0, 123)},
			{name: "i8 array element", value: types.TypedArray[int8]{-1}, dst: &values, want: []types.Value{types.I8(-1)}},
			{name: "named field is not taken by position", value: types.NewStruct(types.NewHeap(0, 0, types.Hooks{}), types.NewStructType(
				types.NewStructField(types.TypeI32(), types.WithName("B")),
				types.NewStructField(types.TypeI32(), types.WithName("X"))),
				types.BoxI32(1), types.BoxI32(2)), dst: &pair, want: struct{ A, B int32 }{A: 2, B: 1}},
		} {
			i := interp.MustNew(program.New(nil))
			r := interp.NewRegistry()

			require.NoError(t, r.Unmarshal(i, tt.value, tt.dst), tt.name)
			require.Equal(t, tt.want, reflect.ValueOf(tt.dst).Elem().Interface(), tt.name)
			require.NoError(t, i.Close())
		}
	})

	t.Run("a panicking unmarshaler returns an error", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		r := interp.NewRegistry(interp.WithUnmarshaler(
			reflect.TypeFor[codecMillis](),
			interp.UnmarshalerFunc(func(*interp.Decoder, types.Value, unsafe.Pointer) error {
				panic(errCodecPanic)
			})))

		var dst codecMillis
		require.ErrorIs(t, r.Unmarshal(i, types.I64(1), &dst), errCodecPanic)
	})

	t.Run("a boxed ref decodes as the value it names", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()

		text, err := i.Alloc(types.String("hello"))
		require.NoError(t, err)
		var s string
		require.NoError(t, r.Unmarshal(i, types.BoxRef(text), &s))
		require.Equal(t, "hello", s)
		require.NoError(t, i.Release(text))

		// An i64 past the boxed payload lives on the heap, so a slot naming it
		// is the only form a guest can hand over.
		big := int64(1) << 60
		spilled, err := i.Alloc(types.I64(big))
		require.NoError(t, err)
		var n int64
		require.NoError(t, r.Unmarshal(i, types.BoxRef(spilled), &n))
		require.Equal(t, big, n)
		require.NoError(t, i.Release(spilled))
	})

	t.Run("a function the heap already holds keeps its slot", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		fn := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN)).MustBuild()
		addr, err := i.Alloc(fn)
		require.NoError(t, err)

		var call func() int32
		require.NoError(t, r.Unmarshal(i, fn, &call))
		require.Equal(t, int32(7), call())
		require.NoError(t, i.Release(addr))
	})

	t.Run("VM function", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		fn := types.NewFunctionBuilder(&types.FunctionType{
			Params: []types.Type{types.TypeI32(), types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)).MustBuild()

		var add func(int32, int32) (int32, error)
		require.NoError(t, r.Unmarshal(i, fn, &add))
		got, err := add(2, 3)
		require.NoError(t, err)
		require.Equal(t, int32(5), got)

		var addWithContext func(context.Context, int32, int32) (int32, error)
		require.NoError(t, r.Unmarshal(i, fn, &addWithContext))
		got, err = addWithContext(context.Background(), 2, 3)
		require.NoError(t, err)
		require.Equal(t, int32(5), got)

		echo := types.NewFunctionBuilder(&types.FunctionType{
			Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeAny()}}).Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.RETURN)).MustBuild()
		var call func(any) (any, error)
		require.NoError(t, r.Unmarshal(i, echo, &call))
		_, err = call(make(chan int))
		require.ErrorIs(t, err, interp.ErrUnsupportedMarshalType)
	})

	t.Run("VM function binds an any parameter to a continuation handle", func(t *testing.T) {
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}}
		gen := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.SUSPEND, 0), instr.MustNew(instr.DROP),
			instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.SUSPEND, 0), instr.MustNew(instr.DROP),
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.RETURN)).MustBuild()
		maker := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeAny()}}).Append(
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW), instr.MustNew(instr.RETURN)).MustBuild()
		nb := instr.NewBuilder()
		first, second := nb.Label(), nb.Label()
		nb.Emit(instr.LOCAL_GET, 0).Resume([]uint64{0}, first).Emit(instr.UNREACHABLE)
		nb.Bind(first).Emit(instr.I32_CONST, 0).Emit(instr.SWAP).Resume([]uint64{0}, second).Emit(instr.UNREACHABLE)
		nb.Bind(second).Emit(instr.DROP).Emit(instr.SWAP).Emit(instr.DROP).Emit(instr.RETURN)
		ncode, err := nb.Assemble()
		require.NoError(t, err)
		next := &types.Function{
			Typ:  &types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeAny()}},
			Code: instr.Marshal(ncode),
		}

		for _, tt := range []struct {
			name string
			call func(t *testing.T, i *interp.Interpreter, r *interp.Registry, handle types.Boxed)
		}{
			{"any", func(t *testing.T, i *interp.Interpreter, r *interp.Registry, handle types.Boxed) {
				var call func(any) (any, error)
				require.NoError(t, r.Unmarshal(i, next, &call))
				got, err := call(handle)
				require.NoError(t, err)
				require.EqualValues(t, 2, got)
			}},
			{"types.Value", func(t *testing.T, i *interp.Interpreter, r *interp.Registry, handle types.Boxed) {
				var call func(types.Value) (types.Value, error)
				require.NoError(t, r.Unmarshal(i, next, &call))
				cont, err := i.Load(handle.Ref())
				require.NoError(t, err)
				got, err := call(cont)
				require.NoError(t, err)
				require.Equal(t, types.I32(2), got)
			}},
			{"types.Boxed", func(t *testing.T, i *interp.Interpreter, r *interp.Registry, handle types.Boxed) {
				var call func(types.Boxed) (types.Value, error)
				require.NoError(t, r.Unmarshal(i, next, &call))
				got, err := call(handle)
				require.NoError(t, err)
				require.Equal(t, types.I32(2), got)
			}},
		} {
			i := interp.MustNew(program.New(nil, program.WithTags(yield), program.WithConstants(gen, maker)))
			fn, err := i.Const(1)
			require.NoError(t, err, tt.name)
			returns := make([]types.Boxed, 1)
			_, _, err = i.Invoke(context.Background(), fn, nil, returns)
			require.NoError(t, err, tt.name)
			handle := returns[0]

			tt.call(t, i, interp.NewRegistry(), handle)
			count, err := i.RefCount(handle.Ref())
			require.NoError(t, err, tt.name)
			require.Equal(t, 1, count, "the binding leaves the caller's reference alone", tt.name)
			require.NoError(t, i.Close(), tt.name)
		}
	})

	t.Run("a func throws ErrUnhandledTag at a suspension of its callee, whose handlers run", func(t *testing.T) {
		for _, params := range [][]types.Type{nil, {types.TypeI32()}, {types.TypeI32(), types.TypeI32()}} {
			tag := &types.Tag{Name: "t", Type: &types.FunctionType{Params: params, Returns: []types.Type{types.TypeI32()}}}
			// guarded suspends with tag inside a try whose catch calls mark and
			// returns -1; bare suspends with no handler.
			gb := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}})
			from, to, catch := gb.Label(), gb.Label(), gb.Label()
			gb.Bind(from)
			for range params {
				gb.Emit(instr.I32_CONST, 5)
			}
			gb.Emit(instr.SUSPEND, 0).Bind(to).Emit(instr.RETURN)
			gb.Bind(catch).Emit(instr.DROP).Emit(instr.CONST_GET, 2).Emit(instr.CALL).Emit(instr.I32_CONST, 0xffffffff).Emit(instr.RETURN)
			gb.Try(from, to, catch, 0)
			bb := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}})
			for range params {
				bb.Emit(instr.I32_CONST, 5)
			}
			bb.Emit(instr.SUSPEND, 0).Emit(instr.RETURN)
			marked := 0
			mark := interp.NewHostFunction(&types.FunctionType{}, func(*interp.Interpreter, []types.Boxed, []types.Boxed) (int, *types.Tag, error) {
				marked++
				return 0, nil, nil
			})
			vm := interp.MustNew(program.New(nil, program.WithTags(tag), program.WithConstants(gb.MustBuild(), bb.MustBuild(), mark)), interp.WithThreshold(-1))
			live := liveOf(vm)

			var guarded, unguarded func() (int32, error)
			fn, err := vm.Const(0)
			require.NoError(t, err)
			require.NoError(t, interp.NewRegistry().Unmarshal(vm, fn, &guarded))
			fn, err = vm.Const(1)
			require.NoError(t, err)
			require.NoError(t, interp.NewRegistry().Unmarshal(vm, fn, &unguarded))

			got, err := guarded()
			require.NoError(t, err, "%d params", len(params))
			require.Equal(t, int32(-1), got)
			require.Equal(t, 1, marked, "the catch ran")
			_, err = unguarded()
			require.ErrorIs(t, err, interp.ErrUnhandledTag)
			require.Equal(t, live, liveOf(vm))
			require.NoError(t, vm.Close())
		}
	})

	t.Run("iter.Seq yields what a continuation or a walker produces", func(t *testing.T) {
		item, gen, maker := generator()
		for _, tc := range []struct {
			name string
			prog *program.Program // leaves the handle on the stack
			want []int32
		}{
			{"the values of a continuation", program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL)},
				program.WithTags(item), program.WithConstants(gen, maker)), []int32{1, 2, 3}},
			{"the runes of a string walker", program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.STRING_ITER, 0)},
				program.WithTags(item), program.WithConstants(types.String("Hi"))), []int32{72, 105}},
			{"the keys of a map walker", program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_CONST, 20),
				instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.MAP_NEW, 0), instr.MustNew(instr.MAP_ITER, 0),
			}, program.WithTags(item), program.WithTypes(types.NewMapType(types.TypeI32(), types.TypeI32()))), []int32{1, 2}},
		} {
			i := interp.MustNew(tc.prog)
			defer i.Close()
			before := liveRefs(i)
			require.NoError(t, i.Run(context.Background()), tc.name)
			handle, err := i.PopBoxed()
			require.NoError(t, err, tc.name)

			var seq iter.Seq[int32]
			require.NoError(t, interp.NewRegistry().Unmarshal(i, handle, &seq), tc.name)
			require.Equal(t, tc.want, slices.Collect(seq), tc.name)
			require.NoError(t, i.Release(handle.Ref()), tc.name)
			require.Equal(t, before, liveRefs(i), tc.name)
		}
	})

	t.Run("iter.Seq takes the first resume from the handle and the rest from the latest continuation", func(t *testing.T) {
		i := generatorVM()
		defer i.Close()
		handle := startContinuation(t, i)

		var seq iter.Seq[int32]
		require.NoError(t, interp.NewRegistry().Unmarshal(i, handle, &seq))
		for v := range seq {
			require.Equal(t, int32(1), v)
			break
		}
		i.Heap().Retain(handle)
		_, _, err := i.Resume(context.Background(), handle, nil, make([]types.Boxed, 2))
		require.ErrorIs(t, err, interp.ErrContinuationConsumed)
		require.Panics(t, func() {
			for range seq {
			}
		}, "a second range finds the continuation consumed")
	})

	t.Run("iter.Seq panics with the decode error", func(t *testing.T) {
		i := generatorVM()
		defer i.Close()
		handle := startContinuation(t, i)

		var seq iter.Seq[string]
		require.NoError(t, interp.NewRegistry().Unmarshal(i, handle, &seq))
		require.Panics(t, func() {
			for range seq {
			}
		})
	})

	t.Run("iter.Seq panics at a suspension it cannot yield and releases the continuation", func(t *testing.T) {
		item, _, maker := generator()
		other := &types.Tag{Name: "other", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		pair := &types.Tag{Name: "pair", Type: &types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeI32()}}}
		mixed := types.NewFunctionBuilder(&types.FunctionType{}).Append(
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.SUSPEND, 0),
			instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.SUSPEND, 1),
			instr.MustNew(instr.RETURN)).MustBuild()
		wide := types.NewFunctionBuilder(&types.FunctionType{}).Append(
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.SUSPEND, 2),
			instr.MustNew(instr.RETURN)).MustBuild()
		for _, tc := range []struct {
			name string
			body *types.Function
			want []int32 // yielded before the panic
			err  string
		}{
			{"a later suspension carrying another tag", mixed, []int32{1}, "iter: type mismatch: tag other func(i32)"},
			{"a tag of more than one value", wide, nil, "iter: type mismatch: tag pair func(i32, i32)"},
		} {
			i := interp.MustNew(program.New(nil, program.WithTags(item, other, pair), program.WithConstants(tc.body, maker)))
			defer i.Close()
			before := liveRefs(i)
			handle := startContinuation(t, i)

			var seq iter.Seq[int32]
			require.NoError(t, interp.NewRegistry().Unmarshal(i, handle, &seq), tc.name)
			var got []int32
			require.PanicsWithError(t, tc.err, func() {
				for v := range seq {
					got = append(got, v)
				}
			}, tc.name)
			require.Equal(t, tc.want, got, tc.name)
			i.Heap().Release(handle)
			require.Equal(t, before, liveRefs(i), tc.name)
		}
	})

	t.Run("iter.Seq refuses a value that is not a continuation", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		text, err := i.Alloc(types.String("hi"))
		require.NoError(t, err)

		var seq iter.Seq[int32]
		r := interp.NewRegistry()
		require.ErrorIs(t, r.Unmarshal(i, types.BoxRef(text), &seq), interp.ErrTypeMismatch)
		require.ErrorIs(t, r.Unmarshal(i, types.BoxI32(1), &seq), interp.ErrTypeMismatch)
		require.ErrorIs(t, r.Unmarshal(i, types.String("hi"), &seq), interp.ErrTypeMismatch)
	})

	t.Run("iter.Seq runs nested inside a host function", func(t *testing.T) {
		item, gen, maker := generator()
		r := interp.NewRegistry()
		host := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI32()}},
			func(vm *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
				var seq iter.Seq[int32]
				if err := r.Unmarshal(vm, params[0], &seq); err != nil {
					return 0, nil, err
				}
				sum := int32(0)
				for v := range seq {
					sum += v
				}
				results[0] = types.BoxI32(sum)
				return 1, nil, nil
			})
		i := interp.MustNew(program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL), instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.CALL),
		}, program.WithTags(item), program.WithConstants(gen, maker, host)))
		defer i.Close()

		require.NoError(t, i.Run(context.Background()))
		got, err := i.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(6), got)
	})

	t.Run("iter.Seq stops when the context of its Run is canceled", func(t *testing.T) {
		item, _, maker := generator()
		fb := types.NewFunctionBuilder(&types.FunctionType{})
		loop := fb.Label()
		fb.Bind(loop).Append(instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.SUSPEND, 0)).Br(loop)
		forever := fb.MustBuild()

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		r := interp.NewRegistry()
		steps := 0
		host := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeAny()}},
			func(vm *interp.Interpreter, params, _ []types.Boxed) (int, *types.Tag, error) {
				var seq iter.Seq[int32]
				if err := r.Unmarshal(vm, params[0], &seq); err != nil {
					return 0, nil, err
				}
				for range seq {
					steps++
					if steps == 1 {
						cancel()
					}
					if steps == 1000 {
						break
					}
				}
				return 0, nil, nil
			})
		i := interp.MustNew(program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL), instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.CALL),
		}, program.WithTags(item), program.WithConstants(forever, maker, host)), interp.WithTick(1))
		defer i.Close()

		require.ErrorIs(t, i.Run(ctx), context.Canceled)
		require.Less(t, steps, 1000)
	})

	t.Run("iter.Seq refuses a continuation that is running", func(t *testing.T) {
		_, _, maker := generator()
		r := interp.NewRegistry()
		steps := 0
		var refused error
		host := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeAny()}},
			func(vm *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
				var seq iter.Seq[int32]
				if err := r.Unmarshal(vm, params[0], &seq); err != nil {
					return 0, nil, err
				}
				func() {
					defer func() { refused, _ = recover().(error) }()
					for range seq {
						steps++
					}
				}()
				return 0, nil, nil
			})
		// The body reads its own handle from the global the module stored it in.
		body := types.NewFunctionBuilder(&types.FunctionType{}).Append(
			instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.CALL), instr.MustNew(instr.RETURN)).MustBuild()
		i := interp.MustNew(program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW), instr.MustNew(instr.GLOBAL_TEE, 0),
			instr.MustNew(instr.RESUME, 0, 0),
		}, program.WithGlobals(types.TypeAny()), program.WithConstants(body, maker, host)))
		defer i.Close()

		require.NoError(t, i.Run(context.Background()))
		require.ErrorIs(t, refused, interp.ErrContinuationRunning)
		require.Zero(t, steps)
	})

	t.Run("iter.Seq leaves a user-defined func type a function binding", func(t *testing.T) {
		type mySeq func(func(int32) bool)
		i := generatorVM()
		defer i.Close()
		handle := startContinuation(t, i)

		var seq mySeq
		require.ErrorIs(t, interp.NewRegistry().Unmarshal(i, handle, &seq), interp.ErrTypeMismatch)
	})

	t.Run("VM function context", func(t *testing.T) {
		var got context.Context
		i := interp.MustNew(program.New(nil), interp.WithTick(1), interp.WithHook(func(i *interp.Interpreter) error {
			got = i.Context()
			return nil
		}))
		defer i.Close()
		r := interp.NewRegistry()
		fn := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.NOP), instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN)).MustBuild()
		addr, err := i.Alloc(fn)
		require.NoError(t, err)
		defer func() { require.NoError(t, i.Release(addr)) }()

		var call func(context.Context) (int32, error)
		require.NoError(t, r.Unmarshal(i, types.BoxRef(addr), &call))
		ctx := context.WithValue(context.Background(), marshalContextKey(0), "value")
		value, err := call(ctx)
		require.NoError(t, err)
		require.Equal(t, int32(7), value)
		require.Equal(t, ctx, got)

		got = nil
		value, err = call(nil)
		require.NoError(t, err)
		require.Equal(t, int32(7), value)
		require.Equal(t, context.Background(), got)

		got = nil
		var callWithout func() (int32, error)
		require.NoError(t, r.Unmarshal(i, types.BoxRef(addr), &callWithout))
		value, err = callWithout()
		require.NoError(t, err)
		require.Equal(t, int32(7), value)
		require.Equal(t, context.Background(), got)
	})

	t.Run("VM function runs the hook once per instruction of the call under WithTick(1)", func(t *testing.T) {
		calls := 0
		i := interp.MustNew(program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1)}), interp.WithTick(1), interp.WithHook(func(*interp.Interpreter) error {
			calls++
			return nil
		}))
		defer i.Close()
		r := interp.NewRegistry()
		body := []instr.Instruction{instr.MustNew(instr.NOP), instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN)}
		fn := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(body...).MustBuild()

		var call func() (int32, error)
		require.NoError(t, r.Unmarshal(i, fn, &call))
		value, err := call()
		require.NoError(t, err)
		require.Equal(t, int32(7), value)
		require.Equal(t, len(body), calls, "none for the CALL that enters the function")
		require.Zero(t, i.Len())
	})

	t.Run("host Resume consumes a continuation an exception escapes", func(t *testing.T) {
		item := &types.Tag{Name: "item", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		gen := types.NewFunctionBuilder(&types.FunctionType{}).Append(
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.SUSPEND, 0),
			instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.THROW)).MustBuild()
		i := interp.MustNew(program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW), instr.MustNew(instr.GLOBAL_SET, 0),
		}, program.WithTags(item), program.WithConstants(gen), program.WithGlobals(types.TypeAny())))
		defer i.Close()
		require.NoError(t, i.Run(context.Background()))

		handle, err := i.Global(0)
		require.NoError(t, err)
		i.Heap().Retain(handle)
		values := make([]types.Boxed, 2)
		n, tag, err := i.Resume(context.Background(), handle, nil, values)
		require.NoError(t, err)
		require.NotNil(t, tag)
		values = values[:n]
		require.Len(t, values, 2)
		i.Heap().Retain(values[1])
		_, _, err = i.Resume(context.Background(), values[1], nil, make([]types.Boxed, 2))
		require.ErrorIs(t, err, interp.ErrUncaughtException)
		_, _, err = i.Resume(context.Background(), values[1], nil, make([]types.Boxed, 2))
		require.ErrorIs(t, err, interp.ErrContinuationConsumed)
	})

	t.Run("VM function canceled context", func(t *testing.T) {
		i := interp.MustNew(program.New(nil), interp.WithTick(1))
		r := interp.NewRegistry()
		defer i.Close()
		fn := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.NOP), instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN)).MustBuild()

		var call func(context.Context) (int32, error)
		require.NoError(t, r.Unmarshal(i, fn, &call))
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := call(ctx)
		require.ErrorIs(t, err, context.Canceled)
	})

	t.Run("VM function context in any position is host-only", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		// The VM signature carries the i32 alone: a context.Context stays on
		// the host side wherever it sits, so a method expression whose receiver
		// comes first is no different from a plain leading context.
		fn := types.NewFunctionBuilder(&types.FunctionType{
			Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.RETURN)).MustBuild()

		var call func(int32, context.Context) (int32, error)
		require.NoError(t, r.Unmarshal(i, fn, &call))
		got, err := call(7, nil)
		require.NoError(t, err)
		require.Equal(t, int32(7), got)
	})

	t.Run("VM closure with context", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		fn := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN)).MustBuild()
		fnAddr, err := i.Alloc(fn)
		require.NoError(t, err)
		closureAddr, err := i.Alloc(types.NewClosure(i.Heap(), fn.Typ, types.Ref(fnAddr)))
		require.NoError(t, err)
		defer func() { require.NoError(t, i.Release(closureAddr)) }()

		var call func(context.Context) (int32, error)
		require.NoError(t, r.Unmarshal(i, types.BoxRef(closureAddr), &call))
		got, err := call(context.Background())
		require.NoError(t, err)
		require.Equal(t, int32(7), got)
	})

	t.Run("function ref", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		fn := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN)).MustBuild()
		addr, err := i.Alloc(fn)
		require.NoError(t, err)

		var call func() int32
		require.NoError(t, r.Unmarshal(i, types.BoxRef(addr), &call))
		require.Equal(t, int32(7), call())
		require.NoError(t, i.Release(addr))
	})

	t.Run("runtime error", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		fn := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_DIV_S), instr.MustNew(instr.RETURN)).MustBuild()

		var call func() (int32, error)
		require.NoError(t, r.Unmarshal(i, fn, &call))
		got, err := call()
		require.Zero(t, got)
		require.ErrorIs(t, err, interp.ErrDivideByZero)

		got, err = call()
		require.Zero(t, got)
		require.ErrorIs(t, err, interp.ErrDivideByZero)
	})

	t.Run("VM function called from a host function runs nested", func(t *testing.T) {
		add := types.NewFunctionBuilder(&types.FunctionType{
			Params: []types.Type{types.TypeI32(), types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)).MustBuild()
		for _, tt := range []struct {
			name string
			opts []interp.Option
		}{
			{name: "stack", opts: []interp.Option{interp.WithThreshold(-1)}},
			{name: "jit", opts: []interp.Option{interp.WithThreshold(1)}},
		} {
			r := interp.NewRegistry()
			host := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeAny(), types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
				func(vm *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
					var call func(int32, int32) (int32, error)
					if err := r.Unmarshal(vm, params[0], &call); err != nil {
						return 0, nil, err
					}
					sum := int32(0)
					for n := int32(0); n < 100; n++ {
						got, err := call(n, params[1].I32())
						if err != nil {
							return 0, nil, err
						}
						sum += got
					}
					results[0] = types.BoxI32(sum)
					return 1, nil, nil
				})
			prog := program.New([]instr.Instruction{
				instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.I32_CONST, 5),
				instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
			}, program.WithConstants(add, host))
			i := interp.MustNew(prog, tt.opts...)
			live := func() (n int) {
				for addr := 0; addr < i.HeapLen(); addr++ {
					if count, err := i.RefCount(addr); err == nil {
						n += count
					}
				}
				return n
			}
			before := live()

			require.NoError(t, i.Run(context.Background()), tt.name)
			got, err := i.Pop()
			require.NoError(t, err, tt.name)
			require.Equal(t, types.I32(5450), got, tt.name)
			require.Equal(t, before, live(), tt.name)
			require.NoError(t, i.Close(), tt.name)
		}
	})

	t.Run("host Resume inside a host function consumes a continuation an exception escapes", func(t *testing.T) {
		item := &types.Tag{Name: "item", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		gen := types.NewFunctionBuilder(&types.FunctionType{}).Append(
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.SUSPEND, 0),
			instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.THROW)).MustBuild()
		var stepErr, againErr error
		host := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeAny()}},
			func(vm *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
				vm.Heap().Retain(params[0])
				values := make([]types.Boxed, 2)
				if _, _, err := vm.Resume(context.Background(), params[0], nil, values); err != nil {
					return 0, nil, err
				}
				vm.Heap().Retain(values[1])
				_, _, stepErr = vm.Resume(context.Background(), values[1], nil, make([]types.Boxed, 2))
				_, _, againErr = vm.Resume(context.Background(), values[1], nil, make([]types.Boxed, 2))
				return 0, nil, nil
			})
		i := interp.MustNew(program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
		}, program.WithTags(item), program.WithConstants(gen, host)))
		defer i.Close()

		require.NoError(t, i.Run(context.Background()))
		require.ErrorIs(t, stepErr, interp.ErrUncaughtException)
		require.ErrorIs(t, againErr, interp.ErrContinuationConsumed)
	})

	t.Run("an uncaught VM function trap inside a host function reaches the host and fails the Run", func(t *testing.T) {
		var hostErr error
		div, host := dividingByZero(&hostErr)
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.I32_CONST, 0),
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
		}, program.WithConstants(div, host))
		i := interp.MustNew(prog)
		i.Reset()
		before := liveRefs(i)

		err := i.Run(context.Background())
		require.ErrorIs(t, err, interp.ErrDivideByZero)
		require.ErrorIs(t, hostErr, interp.ErrDivideByZero)
		i.Reset()
		require.Equal(t, before, liveRefs(i))
		require.NoError(t, i.Close())
	})

	t.Run("a guest try catches the trap of a VM function a host function calls", func(t *testing.T) {
		div, host := dividingByZero(new(error))
		b := instr.NewBuilder()
		start, end, catch := b.Label(), b.Label(), b.Label()
		b.Bind(start).Emit(instr.CONST_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.CONST_GET, 1).Emit(instr.CALL)
		b.Bind(end)
		b.Bind(catch).Emit(instr.ERROR_CODE)
		b.Try(start, end, catch, 0)
		code, err := b.Assemble()
		require.NoError(t, err)
		i := interp.MustNew(program.New(code, program.WithConstants(div, host), program.WithHandlers(b.Handlers()...)))
		defer i.Close()

		require.NoError(t, i.Run(context.Background()))
		got, err := i.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(int32(interp.TrapCodeDivideByZero)), got)
	})

	t.Run("VM function in a host function honors its context", func(t *testing.T) {
		spin := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.NOP), instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN)).MustBuild()
		r := interp.NewRegistry()
		host := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI32()}},
			func(vm *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
				var call func(context.Context) (int32, error)
				if err := r.Unmarshal(vm, params[0], &call); err != nil {
					return 0, nil, err
				}
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				got, err := call(ctx)
				results[0] = types.BoxI32(got)
				return 1, nil, err
			})
		prog := program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL)},
			program.WithConstants(spin, host))
		i := interp.MustNew(prog, interp.WithTick(1))
		defer i.Close()

		require.ErrorIs(t, i.Run(context.Background()), context.Canceled)
	})

	t.Run("VM function while Run is active outside a host function is busy", func(t *testing.T) {
		fn := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN)).MustBuild()
		r := interp.NewRegistry()
		var call func() (int32, error)
		var busy error
		i := interp.MustNew(program.New([]instr.Instruction{instr.MustNew(instr.NOP)}), interp.WithTick(1), interp.WithHook(func(*interp.Interpreter) error {
			_, busy = call()
			return nil
		}))
		defer i.Close()
		require.NoError(t, r.Unmarshal(i, fn, &call))

		require.NoError(t, i.Run(context.Background()))
		require.ErrorIs(t, busy, interp.ErrInterpreterBusy)
	})

	t.Run("signature mismatch", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		fn := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).MustBuild()

		var call func() int64
		require.ErrorIs(t, r.Unmarshal(i, fn, &call), interp.ErrTypeMismatch)
	})
	t.Run("a host value round-trips unexported state", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		r := interp.NewRegistry()
		defer i.Close()
		src := marshalHostFields{Count: 7}
		src.mark(3)
		value, err := r.Marshal(i, src)
		require.NoError(t, err)
		var dst marshalHostFields

		require.NoError(t, r.Unmarshal(i, value, &dst))
		require.Equal(t, src, dst)
		require.Equal(t, int32(3), dst.marked())
	})

	t.Run("rejects invalid targets and values", func(t *testing.T) {
		var i32 int32
		var i8 int8
		var nilPtr *int32

		for _, tt := range []struct {
			name  string
			value types.Value
			dst   any
			err   error
		}{
			{name: "nil target", value: types.I32(1), dst: nil, err: interp.ErrInvalidUnmarshalTarget},
			{name: "non-pointer target", value: types.I32(1), dst: int32(0), err: interp.ErrInvalidUnmarshalTarget},
			{name: "nil pointer target", value: types.I32(1), dst: nilPtr, err: interp.ErrInvalidUnmarshalTarget},
			{name: "overflow", value: types.I64(256), dst: &i8, err: interp.ErrValueOverflow},
			{name: "type mismatch", value: types.String("x"), dst: &i32, err: interp.ErrTypeMismatch},
		} {
			i := interp.MustNew(program.New(nil))
			r := interp.NewRegistry()

			require.ErrorIs(t, r.Unmarshal(i, tt.value, tt.dst), tt.err, tt.name)
			require.NoError(t, i.Close())
		}
	})
}

func (v marshalCustom) MarshalVM(*interp.Encoder) (types.Value, error) {
	return types.I32(v), nil
}

func (v *marshalCustom) UnmarshalVM(_ *interp.Decoder, value types.Value) error {
	n, ok := value.(types.I32)
	if !ok {
		return interp.ErrTypeMismatch
	}
	*v = marshalCustom(n)
	return nil
}

func (v *marshalHostFields) Bump(n int32) int32 {
	v.Count += n
	return v.Count
}

func (*marshalHostFields) Context(ctx context.Context) int32 {
	if ctx.Value(marshalContextKey(0)) == "value" {
		return 7
	}
	return 0
}

func (h *codecHeld) Tag() int32 { return h.tag }

func (c *codecCounted) Bump() int32 { c.Count++; return c.Count }

func (v *marshalHostFields) mark(n int32) { v.hidden = n }

func (v marshalHostFields) marked() int32 { return v.hidden }

// startContinuation calls the function at constant 1 and returns the
// continuation it returns.
func startContinuation(t *testing.T, i *interp.Interpreter) types.Boxed {
	t.Helper()
	fn, err := i.Const(1)
	require.NoError(t, err)
	returns := make([]types.Boxed, 1)
	_, _, err = i.Invoke(context.Background(), fn, nil, returns)
	require.NoError(t, err)
	return returns[0]
}

// call marshals fn with r and calls it once, returning its results, those on
// the heap loaded.
func call(t *testing.T, vm *interp.Interpreter, r *interp.Registry, fn any, params ...types.Boxed) ([]types.Value, error) {
	t.Helper()
	value, err := r.Marshal(vm, fn)
	require.NoError(t, err)
	host := value.(*interp.HostFunction)
	results := make([]types.Boxed, len(host.Typ.Returns))
	if _, _, err := host.Fn(vm, params, results); err != nil {
		return nil, err
	}
	values := make([]types.Value, len(results))
	for i, result := range results {
		values[i] = types.Unbox(result)
		if result.Kind() == types.KindRef {
			values[i], err = vm.Load(result.Ref())
			require.NoError(t, err)
		}
	}
	return values, nil
}
