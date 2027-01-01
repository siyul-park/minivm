package types_test

import (
	"math"
	"strconv"
	"testing"

	types "github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

type closer struct{ types.I32 }

// tracer is a host value of the refs it returns.
type tracer struct {
	types.I32
	refs func() []types.Ref
}

func (c *closer) Close() error { return nil }

func (v *owning) Refs(dst []types.Ref) []types.Ref { return append(dst, v.refs...) }

func (v *tracer) Refs(dst []types.Ref) []types.Ref { return append(dst, v.refs()...) }

// owning is a closer of refs.
type owning struct {
	closer
	refs []types.Ref
}

// filledHeap returns a heap holding null and 15 different strings.
func filledHeap() *types.Heap {
	h := types.NewHeap(16, 0, types.Hooks{})
	h.Add(types.Null)
	for i := range 15 {
		h.Add(types.String(strconv.Itoa(i)))
	}
	return h
}

func TestHeap(t *testing.T) {
	t.Run("collects an unreachable cycle", func(t *testing.T) {
		typ := types.NewArrayType(types.TypeAny())
		h := types.NewHeap(8, 8, types.Hooks{})
		h.Add(types.Null)
		h.Recount(nil)
		a, b := types.NewArray(filledHeap(), typ, 0), types.NewArray(filledHeap(), typ, 0)
		ra, rb := h.Add(a), h.Add(b)
		a.Append(types.BoxRef(rb))
		b.Append(types.BoxRef(ra))
		for range 5 {
			h.Add(types.I32(1))
		}

		h.Add(types.I32(2))
		require.Equal(t, 7, h.Live())
		require.NotEqual(t, types.Value(a), h.At(ra))
		require.NotEqual(t, types.Value(b), h.At(rb))
	})

	t.Run("keeps a cycle a root holds until the root lets go", func(t *testing.T) {
		typ := types.NewArrayType(types.TypeAny())
		h := types.NewHeap(8, 0, types.Hooks{})
		h.Add(types.Null)
		h.Recount(nil)
		a, b := types.NewArray(filledHeap(), typ, 0), types.NewArray(filledHeap(), typ, 0)
		ra, rb := h.Add(a), h.Add(b)
		a.Append(types.BoxRef(rb))
		b.Append(types.BoxRef(ra))
		h.Inc(ra, 1)

		for h.Room() > 0 {
			h.Add(types.I32(1))
		}
		h.Add(types.I32(2))
		require.True(t, h.Alive(ra))
		require.True(t, h.Alive(rb))

		h.Dec(ra)
		for h.Room() > 0 {
			h.Add(types.I32(1))
		}
		h.Add(types.I32(2))
		require.NotEqual(t, types.Value(a), h.At(ra))
		require.NotEqual(t, types.Value(b), h.At(rb))
	})

	t.Run("counts null like any slot", func(t *testing.T) {
		h := types.NewHeap(2, 0, types.Hooks{})
		h.Add(types.Null)
		h.Inc(0, 1)
		require.Equal(t, 2, h.Count(0))
	})
}

func TestHooks(t *testing.T) {
	t.Run("exhaust frees space and the heap retries", func(t *testing.T) {
		var h *types.Heap
		calls := 0
		h = types.NewHeap(2, 2, types.Hooks{Exhaust: func() {
			calls++
			h.Dec(1)
		}})
		h.Add(types.Null)
		h.Add(types.I32(1))

		addr := h.Add(types.I32(2))
		require.Equal(t, 1, calls)
		require.Equal(t, 1, addr)
		require.Equal(t, types.I32(2), h.At(addr))
	})

	t.Run("nil exhaust panics at the limit", func(t *testing.T) {
		h := types.NewHeap(2, 2, types.Hooks{})
		h.Add(types.Null)
		h.Add(types.I32(1))
		require.Panics(t, func() { h.Add(types.I32(2)) })
	})

	t.Run("fault panics from a collection that finds corruption", func(t *testing.T) {
		h := types.NewHeap(2, 2, types.Hooks{Fault: func() { panic("fault") }})
		h.Add(types.Null)
		h.Add(newArray(filledHeap(), types.NewArrayType(types.TypeAny()), types.BoxRef(9)))
		require.PanicsWithValue(t, "fault", func() { h.Add(types.I32(1)) })
	})

	t.Run("nil fault panics from a collection that finds corruption", func(t *testing.T) {
		h := types.NewHeap(2, 2, types.Hooks{})
		h.Add(types.Null)
		h.Add(newArray(filledHeap(), types.NewArrayType(types.TypeAny()), types.BoxRef(9)))
		require.Panics(t, func() { h.Add(types.I32(1)) })
	})

	t.Run("reject sees a host value whose refs fail and the release goes on", func(t *testing.T) {
		for _, tt := range []struct {
			refs    func(child types.Ref) []types.Ref
			failure any
			child   int
		}{
			{func(child types.Ref) []types.Ref { return []types.Ref{-1, child, 1 << 20} }, nil, 1},
			{func(types.Ref) []types.Ref { panic("refs") }, "refs", 2},
		} {
			type rejection struct {
				value   types.Value
				failure any
			}
			var got []rejection
			h := types.NewHeap(4, 0, types.Hooks{Reject: func(v types.Value, failure any) { got = append(got, rejection{v, failure}) }})
			h.Add(types.Null)
			child := h.Add(types.String("child"))
			h.Inc(child, 1)
			v := &tracer{refs: func() []types.Ref { return tt.refs(types.Ref(child)) }}
			addr := h.Add(v)

			h.Dec(addr)

			require.Equal(t, []rejection{{v, tt.failure}}, got)
			require.Equal(t, []any{false, tt.child}, []any{h.Alive(addr), h.Count(child)})
		}
	})

	t.Run("reject sees a host value once while it has its slot", func(t *testing.T) {
		rejected := 0
		h := types.NewHeap(4, 4, types.Hooks{Reject: func(types.Value, any) { rejected++ }})
		load := func() int {
			h.Add(types.Null)
			h.Recount(nil)
			return h.Add(&tracer{refs: func() []types.Ref { panic("refs") }})
		}
		cycle := func() {
			for range 2 {
				array := types.NewArray(filledHeap(), types.NewArrayType(types.TypeAny()), 0)
				array.Append(types.BoxRef(h.Add(array)))
			}
			h.Dec(h.Add(types.I32(1)))
		}
		var got []int
		addr := load()
		for _, do := range []func(){
			cycle,
			cycle,
			func() { h.Dec(addr) },
			func() { h.Dec(h.Add(&tracer{refs: func() []types.Ref { panic("refs") }})) },
			func() { h.Reset(); load(); cycle() },
		} {
			do()
			got = append(got, rejected)
		}

		require.Equal(t, []int{1, 1, 1, 2, 3}, got)
	})

	t.Run("reject sees a value once though it takes a slot whose old value is disposed of", func(t *testing.T) {
		var h *types.Heap
		bad := &tracer{refs: func() []types.Ref { panic("refs") }}
		rejected, slot := 0, 0
		collect := func() {
			for range 8 {
				array := types.NewArray(filledHeap(), types.NewArrayType(types.TypeAny()), 0)
				array.Append(types.BoxRef(h.Add(array)))
			}
		}
		h = types.NewHeap(8, 8, types.Hooks{
			Reject:   func(types.Value, any) { rejected++ },
			Finalize: func(int, types.Value) { collect() },
		})
		h.Add(types.Null)
		h.Recount(nil)
		child := h.Add(types.NewFunction(&types.FunctionType{}, nil, nil))
		old := &tracer{refs: func() []types.Ref { return []types.Ref{types.Ref(child)} }}
		slot = h.Add(old)
		h.Set(slot, bad)

		h.Dispose(slot, old)
		during := rejected
		h.Dec(slot)

		require.Equal(t, []int{1, 1}, []int{during, rejected})
	})

	t.Run("a collection traces the refs it counted though a later Refs fails", func(t *testing.T) {
		rejected, calls := 0, 0
		h := types.NewHeap(4, 4, types.Hooks{Reject: func(types.Value, any) { rejected++ }})
		h.Add(types.Null)
		h.Recount(nil)
		child := h.Add(types.String("child"))
		parent := h.Add(&tracer{refs: func() []types.Ref {
			if calls++; calls > 1 {
				panic("refs")
			}
			return []types.Ref{types.Ref(child)}
		}})
		cycle := types.NewArray(filledHeap(), types.NewArrayType(types.TypeAny()), 0)
		cycle.Append(types.BoxRef(h.Add(cycle)))

		h.Add(types.I32(1))

		require.Equal(t, []any{true, true, 1, 0}, []any{h.Alive(parent), h.Alive(child), calls, rejected})
	})

	t.Run("a collection frees a cycle a host value let go of since the last one", func(t *testing.T) {
		h := types.NewHeap(8, 4, types.Hooks{})
		h.Add(types.Null)
		h.Recount(nil)
		typ := types.NewArrayType(types.TypeAny())
		cycle := func() int {
			a := types.NewArray(filledHeap(), typ, 0)
			addr := h.Add(a)
			a.Append(types.BoxRef(addr))
			return addr
		}
		held := cycle()
		h.Inc(held, 1)
		refs := []types.Ref{types.Ref(held)}
		h.Add(&tracer{refs: func() []types.Ref { return refs }})
		cycle()
		h.Add(types.I32(1))
		require.True(t, h.Alive(held))

		refs = nil
		h.Dec(held)
		last := h.Add(types.I32(2))

		require.Equal(t, held, last)
	})

	t.Run("a reference a Close takes from a dying host value is released once", func(t *testing.T) {
		var h *types.Heap
		var shared int
		var queue *tracer
		held := []types.Ref{}
		h = types.NewHeap(8, 5, types.Hooks{Finalize: func(_ int, v types.Value) {
			if len(held) == 2 {
				held = held[:1]
				h.Dec(shared)
			}
		}})
		h.Add(types.Null)
		h.Recount(nil)
		shared = h.Add(types.String("shared"))
		owner := h.Add(&owning{})
		queue = &tracer{refs: func() []types.Ref { return held }}
		at := h.Add(queue)
		h.At(owner).(*owning).refs = []types.Ref{types.Ref(at)}
		h.Inc(shared, 1)
		held = append(held, types.Ref(owner), types.Ref(shared))
		h.Add(types.I32(1))

		h.Add(types.I32(2))

		require.Equal(t, []any{false, true, 1}, []any{h.Alive(owner), h.Alive(shared), h.Count(shared)})
	})

	t.Run("finalize sees only functions and closers leaving their slot", func(t *testing.T) {
		var got []int
		h := types.NewHeap(4, 0, types.Hooks{Finalize: func(addr int, _ types.Value) { got = append(got, addr) }})
		fn := h.Add(&types.Function{Typ: &types.FunctionType{}})
		cl := h.Add(&closer{})
		plain := h.Add(types.I32(1))

		h.Dec(plain)
		require.Empty(t, got)
		h.Dec(fn)
		h.Dec(cl)
		require.Equal(t, []int{fn, cl}, got)
	})

	t.Run("nil finalize does nothing", func(t *testing.T) {
		h := types.NewHeap(2, 0, types.Hooks{})
		addr := h.Add(&closer{})
		require.NotPanics(t, func() { h.Dec(addr) })
	})

	t.Run("collect reports the slots walked and freed", func(t *testing.T) {
		var slots, freed, calls int
		h := types.NewHeap(8, 8, types.Hooks{Collect: func(s, f int) { slots, freed, calls = s, f, calls+1 }})
		typ := types.NewArrayType(types.TypeAny())
		h.Add(types.Null)
		h.Recount(nil)
		for range 3 {
			a, b := types.NewArray(filledHeap(), typ, 0), types.NewArray(filledHeap(), typ, 0)
			ra, rb := h.Add(a), h.Add(b)
			a.Append(types.BoxRef(rb))
			b.Append(types.BoxRef(ra))
		}
		h.Add(types.I32(1))
		require.Zero(t, calls)

		h.Add(types.I32(2))
		require.Equal(t, 1, calls)
		require.Equal(t, 8, slots)
		require.Equal(t, 6, freed)
	})

	t.Run("nil collect does nothing", func(t *testing.T) {
		h := types.NewHeap(2, 2, types.Hooks{})
		h.Add(types.Null)
		h.Add(types.I32(1))
		h.Dec(1)
		require.NotPanics(t, func() { h.Add(types.I32(2)) })
	})
}

func TestNewHeap(t *testing.T) {
	t.Run("starts empty", func(t *testing.T) {
		h := types.NewHeap(4, 0, types.Hooks{})
		require.Equal(t, 0, h.Len())
		require.Equal(t, 0, h.Live())
		require.Equal(t, 0, h.Limit())
	})

	t.Run("keeps the limit", func(t *testing.T) {
		h := types.NewHeap(4, 7, types.Hooks{})
		require.Equal(t, 7, h.Limit())
	})
}

func TestHeap_At(t *testing.T) {
	h := types.NewHeap(2, 0, types.Hooks{})
	addr := h.Add(types.I32(7))
	require.Equal(t, types.I32(7), h.At(addr))
}

func TestHeap_Set(t *testing.T) {
	h := types.NewHeap(2, 0, types.Hooks{})
	addr := h.Add(types.I32(7))
	h.Set(addr, types.I32(8))
	require.Equal(t, types.I32(8), h.At(addr))
	require.Equal(t, 1, h.Count(addr))
}

func TestHeap_Add(t *testing.T) {
	t.Run("returns a new address with one reference", func(t *testing.T) {
		h := types.NewHeap(2, 0, types.Hooks{})
		first, second := h.Add(types.I32(1)), h.Add(types.I32(2))
		require.Equal(t, 0, first)
		require.Equal(t, 1, second)
		require.Equal(t, 1, h.Count(second))
	})

	t.Run("reuses the last freed slot", func(t *testing.T) {
		h := types.NewHeap(4, 0, types.Hooks{})
		a, b := h.Add(types.I32(1)), h.Add(types.I32(2))
		h.Dec(a)
		h.Dec(b)
		require.Equal(t, b, h.Add(types.I32(3)))
		require.Equal(t, a, h.Add(types.I32(4)))
	})

	t.Run("paces the next collection from the live set's growth", func(t *testing.T) {
		h := types.NewHeap(256, 0, types.Hooks{})
		h.Add(types.Null)
		h.Recount(nil)
		h.Reset()
		h.Add(types.Null)
		h.Recount(nil)
		for n := range 150 {
			h.Add(types.I32(n))
		}
		// Collections at 65 and 129 live slots set the target to 129 + 128.
		require.Equal(t, 257-h.Live(), h.Room())
	})

	t.Run("never rebinds a container of another heap", func(t *testing.T) {
		h, other := types.NewHeap(8, 0, types.Hooks{}), types.NewHeap(8, 0, types.Hooks{})
		other.Add(types.Null)
		old := other.Add(types.I32(1))
		array := newArray(other, types.NewArrayType(types.TypeAny()), types.BoxRef(old))

		h.Add(array)
		array.SetIndex(0, types.BoxedNull)
		require.False(t, other.Alive(old))
	})

	t.Run("reads the limit again after a collection changes it", func(t *testing.T) {
		var h *types.Heap
		exhausted := 0
		h = types.NewHeap(2, 3, types.Hooks{
			Collect: func(int, int) {
				if exhausted == 0 {
					h.SetLimit(2)
				}
			},
			Exhaust: func() { exhausted++; h.SetLimit(0) },
		})
		h.Add(types.I32(1))
		h.Add(types.I32(2))
		h.Add(types.I32(3))
		require.Equal(t, 1, exhausted)
	})

	t.Run("bounds the values in use after the limit was lifted", func(t *testing.T) {
		h := types.NewHeap(2, 2, types.Hooks{})
		first := h.Add(types.I32(0))
		h.Add(types.I32(1))
		h.SetLimit(0)
		h.Add(types.I32(2))
		h.SetLimit(2)

		h.Dec(first)

		require.Panics(t, func() { h.Add(types.I32(3)) })
	})

	t.Run("grows past its capacity", func(t *testing.T) {
		h := types.NewHeap(0, 0, types.Hooks{})
		for n := range 9 {
			require.Equal(t, n, h.Add(types.I32(n)))
		}
		require.Equal(t, 9, h.Len())
		require.Equal(t, types.I32(8), h.At(8))
	})

	t.Run("releases what a refused value holds", func(t *testing.T) {
		h := types.NewHeap(3, 3, types.Hooks{Exhaust: func() { panic("full") }})
		h.Add(types.Null)
		h.Add(types.String("a"))
		h.Add(types.String("b"))
		s := types.NewStruct(h, types.NewStructType(types.NewStructField(types.TypeAny())), types.BoxRef(1))
		require.Equal(t, 2, h.Count(1))
		require.Panics(t, func() { h.Add(s) })
		require.Equal(t, 1, h.Count(1))
	})
}

func TestHeap_Inc(t *testing.T) {
	h := types.NewHeap(2, 0, types.Hooks{})
	addr := h.Add(types.I32(1))
	h.Inc(addr, 3)
	require.Equal(t, 4, h.Count(addr))
}

func TestHeap_Dec(t *testing.T) {
	t.Run("keeps a value another reference holds", func(t *testing.T) {
		h := types.NewHeap(2, 0, types.Hooks{})
		addr := h.Add(types.I32(1))
		h.Inc(addr, 1)
		h.Dec(addr)
		require.True(t, h.Alive(addr))
		require.Equal(t, 1, h.Count(addr))
	})

	t.Run("releases what the last reference held", func(t *testing.T) {
		h := types.NewHeap(4, 0, types.Hooks{})
		h.Add(types.Null)
		child := h.Add(types.I32(1))
		grandchild := h.Add(types.NewArray(filledHeap(), types.NewArrayType(types.TypeAny()), 0))
		parent := h.Add(newArray(filledHeap(), types.NewArrayType(types.TypeAny()), types.BoxRef(child), types.BoxRef(grandchild)))

		h.Dec(parent)
		require.False(t, h.Alive(parent))
		require.False(t, h.Alive(child))
		require.False(t, h.Alive(grandchild))
	})

	t.Run("never releases null through a container", func(t *testing.T) {
		h := types.NewHeap(4, 0, types.Hooks{})
		h.Add(types.Null)
		h.Dec(h.Add(types.NewArray(h, types.NewArrayType(types.TypeAny()), 2)))
		require.Equal(t, 1, h.Count(0))
		require.True(t, h.Alive(0))
	})

	t.Run("does not reuse an array someone may still hold", func(t *testing.T) {
		typ := types.NewArrayType(types.TypeAny())
		h := types.NewHeap(4, 0, types.Hooks{})
		array := types.NewArray(filledHeap(), typ, 0)
		h.Dec(h.Add(array))
		require.NotSame(t, array, types.NewArray(h, typ, 0))
	})
}

func TestHeap_Detach(t *testing.T) {
	typ := types.NewStructType(types.NewStructField(types.TypeI32()))

	t.Run("returns the value and removes one reference", func(t *testing.T) {
		h := types.NewHeap(4, 0, types.Hooks{})
		addr := h.Add(types.String("a"))
		h.Inc(addr, 1)
		require.Equal(t, types.String("a"), h.Detach(addr))
		require.Equal(t, 1, h.Count(addr))
		h.Detach(addr)
		require.False(t, h.Alive(addr))
	})

	t.Run("does not keep a struct it hands to the caller for reuse", func(t *testing.T) {
		h := types.NewHeap(4, 0, types.Hooks{})
		first := types.NewStruct(h, typ, types.BoxI32(7))
		held := h.Detach(h.Add(first))
		second := types.NewStruct(h, typ, types.BoxI32(9))
		require.NotSame(t, held, second)
		require.Equal(t, types.BoxI32(7), held.(*types.Struct).Field(0))
	})
}

func TestHeap_Retain(t *testing.T) {
	t.Run("counts a reference", func(t *testing.T) {
		h := types.NewHeap(2, 0, types.Hooks{})
		h.Add(types.Null)
		addr := h.Add(types.I32(1))
		h.Retain(types.BoxRef(addr))
		require.Equal(t, 2, h.Count(addr))
	})

	t.Run("ignores null", func(t *testing.T) {
		h := types.NewHeap(2, 0, types.Hooks{})
		h.Add(types.Null)
		h.Retain(types.BoxedNull)
		require.Equal(t, 1, h.Count(0))
	})

	t.Run("ignores a value that is not a reference", func(t *testing.T) {
		h := types.NewHeap(2, 0, types.Hooks{})
		addr := h.Add(types.I32(1))
		h.Retain(types.BoxI32(7))
		require.Equal(t, 1, h.Count(addr))
	})
}

func TestHeap_Release(t *testing.T) {
	t.Run("removes a reference", func(t *testing.T) {
		h := types.NewHeap(3, 0, types.Hooks{})
		h.Add(types.I32(0))
		addr := h.Add(types.I32(1))
		h.Inc(addr, 1)
		h.Release(types.BoxRef(addr))
		require.Equal(t, 1, h.Count(addr))
	})

	t.Run("reclaims on the last reference", func(t *testing.T) {
		h := types.NewHeap(4, 0, types.Hooks{})
		h.Add(types.I32(0))
		child := h.Add(types.I32(1))
		parent := h.Add(newArray(filledHeap(), types.NewArrayType(types.TypeAny()), types.BoxRef(child)))
		h.Release(types.BoxRef(parent))
		require.False(t, h.Alive(parent))
		require.False(t, h.Alive(child))
	})

	t.Run("skips null", func(t *testing.T) {
		h := types.NewHeap(2, 0, types.Hooks{})
		null := h.Add(types.I32(0))
		h.Release(types.BoxRef(null))
		require.Equal(t, 1, h.Count(null))
	})

	t.Run("ignores a value that is not a reference", func(t *testing.T) {
		h := types.NewHeap(3, 0, types.Hooks{})
		h.Add(types.I32(0))
		addr := h.Add(types.I32(1))
		h.Release(types.BoxI32(7))
		require.Equal(t, 1, h.Count(addr))
	})
}

func TestHeap_Count(t *testing.T) {
	h := types.NewHeap(2, 0, types.Hooks{})
	addr := h.Add(types.I32(1))
	require.Equal(t, 1, h.Count(addr))
	h.Inc(addr, 2)
	require.Equal(t, 3, h.Count(addr))
}

func TestHeap_Alive(t *testing.T) {
	h := types.NewHeap(2, 0, types.Hooks{})
	addr := h.Add(types.I32(1))
	freed := h.Add(types.I32(2))
	h.Dec(freed)

	for _, tt := range []struct {
		name string
		addr int
		want bool
	}{
		{name: "allocated", addr: addr, want: true},
		{name: "freed", addr: freed, want: false},
		{name: "negative", addr: -1, want: false},
		{name: "past the heap", addr: 2, want: false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, h.Alive(tt.addr))
		})
	}
}

func TestHeap_Len(t *testing.T) {
	h := types.NewHeap(2, 0, types.Hooks{})
	h.Add(types.I32(1))
	h.Add(types.I32(2))
	h.Dec(0)
	require.Equal(t, 2, h.Len())
}

func TestHeap_Live(t *testing.T) {
	h := types.NewHeap(2, 0, types.Hooks{})
	h.Add(types.I32(1))
	h.Add(types.I32(2))
	h.Dec(0)
	require.Equal(t, 1, h.Live())
}

func TestHeap_Dispose(t *testing.T) {
	var finalized []int
	h := types.NewHeap(4, 0, types.Hooks{Finalize: func(addr int, _ types.Value) { finalized = append(finalized, addr) }})
	h.Add(types.Null)
	child := h.Add(types.I32(1))
	holder := h.Add(newArray(filledHeap(), types.NewArrayType(types.TypeAny()), types.BoxRef(child)))
	old := h.At(holder)
	h.Set(holder, &closer{})

	h.Dispose(holder, old)
	require.False(t, h.Alive(child))
	require.True(t, h.Alive(holder))
	require.Equal(t, 1, h.Count(holder))
	require.Empty(t, finalized)

	h.Dispose(holder, h.At(holder))
	require.Equal(t, []int{holder}, finalized)

	nulls := types.NewArray(h, types.NewArrayType(types.TypeAny()), 2)
	holder = h.Add(nulls)
	h.Dispose(holder, nulls)
	require.Equal(t, 1, h.Count(0))
}

func TestHeap_Recount(t *testing.T) {
	t.Run("counts roots and edges", func(t *testing.T) {
		h := types.NewHeap(4, 0, types.Hooks{})
		h.Add(types.Null)
		leaf := h.Add(types.I32(1))
		root := h.Add(newArray(filledHeap(), types.NewArrayType(types.TypeAny()), types.BoxRef(leaf)))
		h.Inc(leaf, 5)

		h.Recount([]types.Boxed{types.BoxRef(root), types.BoxI32(1)})
		require.Equal(t, 1, h.Count(0))
		require.Equal(t, 1, h.Count(leaf))
		require.Equal(t, 1, h.Count(root))
	})

	t.Run("paces from the baseline", func(t *testing.T) {
		h := types.NewHeap(4, 0, types.Hooks{})
		h.Add(types.Null)
		h.Recount(nil)
		require.Equal(t, 64, h.Room())
	})

	t.Run("waits for a fresh heap's capacity, then paces a reloaded one from the live set", func(t *testing.T) {
		h := types.NewHeap(256, 0, types.Hooks{})
		h.Add(types.Null)
		h.Recount(nil)
		require.Equal(t, 255, h.Room())

		h.Reset()
		h.Add(types.Null)
		h.Recount(nil)
		require.Equal(t, 64, h.Room())
	})

	t.Run("paces within the limit", func(t *testing.T) {
		h := types.NewHeap(4, 10, types.Hooks{})
		h.Add(types.Null)
		h.Recount(nil)
		require.Equal(t, 9, h.Room())
	})
}

func TestHeap_Reset(t *testing.T) {
	t.Run("finalizes live dynamic values and empties the heap", func(t *testing.T) {
		var finalized []int
		h := types.NewHeap(8, 0, types.Hooks{Finalize: func(addr int, _ types.Value) { finalized = append(finalized, addr) }})
		h.Add(&closer{})
		h.Recount(nil)
		live := h.Add(&closer{})
		freed := h.Add(&closer{})
		h.Dec(freed)
		finalized = nil

		h.Reset()
		require.Equal(t, []int{live}, finalized)
		require.Equal(t, 0, h.Len())
		require.Equal(t, 0, h.Live())
		require.Equal(t, math.MaxInt, h.Room())
	})

	t.Run("keeps freed structs for reuse", func(t *testing.T) {
		typ := types.NewStructType(types.NewStructField(types.TypeI32()))
		h := types.NewHeap(4, 0, types.Hooks{})
		h.Add(types.Null)
		h.Recount(nil)
		s := types.NewStruct(filledHeap(), typ)
		h.Add(s)

		h.Reset()
		require.Same(t, s, types.NewStruct(h, typ))
	})

	t.Run("keeps freed arrays with their cleared storage", func(t *testing.T) {
		typ := types.NewArrayType(types.TypeAny())
		h := types.NewHeap(4, 0, types.Hooks{})
		h.Add(types.Null)
		h.Recount(nil)
		array := newArray(filledHeap(), typ, types.BoxI32(1), types.BoxI32(2))
		h.Add(array)

		h.Reset()
		require.Same(t, array, types.NewArray(h, typ, 2))
		require.Equal(t, []types.Boxed{types.BoxedNull, types.BoxedNull}, words(array))
	})
}

func TestHeap_Drain(t *testing.T) {
	typ := types.NewStructType(types.NewStructField(types.TypeI32()))
	h := types.NewHeap(4, 0, types.Hooks{})
	s := types.NewStruct(filledHeap(), typ)
	h.Dec(h.Add(s))

	h.Drain()
	require.NotSame(t, s, types.NewStruct(h, typ))
}

func TestHeap_Undo(t *testing.T) {
	t.Run("frees an unpublished value without finalizing it", func(t *testing.T) {
		finalized := 0
		h := types.NewHeap(4, 0, types.Hooks{Finalize: func(int, types.Value) { finalized++ }})
		addr := h.Add(&closer{})

		h.Undo(addr)
		require.False(t, h.Alive(addr))
		require.Equal(t, 0, h.Live())
		require.Zero(t, finalized)
	})

	t.Run("keeps the storage of a generic array without releasing its nulls", func(t *testing.T) {
		typ := types.NewArrayType(types.TypeAny())
		// undo adds an array of two nulls to a fresh heap and undoes it, and
		// returns the heap and the array.
		undo := func() (*types.Heap, *types.Array) {
			h := types.NewHeap(4, 0, types.Hooks{})
			h.Add(types.Null)
			array := newArray(filledHeap(), typ, types.BoxedNull, types.BoxedNull)
			h.Undo(h.Add(array))
			return h, array
		}
		h, array := undo()
		require.Equal(t, 1, h.Count(0))
		reused := types.NewArray(h, typ, 0)
		require.Same(t, array, reused)
		require.Zero(t, reused.Len())
		// Each run reuses a fresh array, so every run measures a first
		// append; the reuse alone is the baseline.
		alone := testing.AllocsPerRun(100, func() {
			h, _ := undo()
			types.NewArray(h, typ, 0)
		})
		appended := testing.AllocsPerRun(100, func() {
			h, _ := undo()
			types.NewArray(h, typ, 0).Append(types.BoxedNull, types.BoxedNull)
		})
		require.Equal(t, alone, appended)
	})
}

func TestHeap_Mark(t *testing.T) {
	h := types.NewHeap(4, 0, types.Hooks{})
	require.Equal(t, 0, h.Mark())
	h.Dec(h.Add(types.I32(1)))
	require.Equal(t, 1, h.Mark())
}

func TestHeap_Shrink(t *testing.T) {
	t.Run("drops the freed slots that end the heap", func(t *testing.T) {
		h := types.NewHeap(4, 0, types.Hooks{})
		h.Add(types.I32(0))
		mark := h.Mark()
		a, b := h.Add(types.I32(1)), h.Add(types.I32(2))
		h.Dec(a)
		h.Dec(b)

		h.Shrink(mark)
		require.Equal(t, 1, h.Len())
		require.Equal(t, 1, h.Live())
	})

	t.Run("keeps the freed slots inside the heap", func(t *testing.T) {
		h := types.NewHeap(4, 0, types.Hooks{})
		h.Add(types.I32(0))
		mark := h.Mark()
		a := h.Add(types.I32(1))
		h.Add(types.I32(2))
		h.Dec(a)

		h.Shrink(mark)
		require.Equal(t, 3, h.Len())
		require.Equal(t, 2, h.Live())
		require.Equal(t, a, h.Add(types.I32(3)))
	})
}

func TestHeap_Room(t *testing.T) {
	t.Run("is unbounded before a baseline", func(t *testing.T) {
		h := types.NewHeap(2, 0, types.Hooks{})
		require.Equal(t, math.MaxInt, h.Room())
	})

	t.Run("shrinks as the heap fills", func(t *testing.T) {
		h := types.NewHeap(4, 0, types.Hooks{})
		h.Add(types.Null)
		h.Recount(nil)
		before := h.Room()
		h.Add(types.I32(1))
		require.Equal(t, before-1, h.Room())
	})
}

func TestHeap_Closes(t *testing.T) {
	t.Run("reports a heap that has taken a value with a Close", func(t *testing.T) {
		h := types.NewHeap(4, 0, types.Hooks{})
		h.Add(types.String("x"))
		require.False(t, h.Closes())

		addr := h.Add(&closer{})
		h.Dec(addr)

		require.True(t, h.Closes())
	})
}

func TestHeap_Limit(t *testing.T) {
	h := types.NewHeap(2, 5, types.Hooks{})
	require.Equal(t, 5, h.Limit())
}

func TestHeap_SetLimit(t *testing.T) {
	h := types.NewHeap(2, 2, types.Hooks{})
	h.Add(types.I32(0))
	h.Add(types.I32(1))
	require.Panics(t, func() { h.Add(types.I32(2)) })

	require.Equal(t, 2, h.SetLimit(0))
	require.Equal(t, 0, h.Limit())
	require.NotPanics(t, func() { h.Add(types.I32(2)) })
}

func TestHeap_Bases(t *testing.T) {
	h := types.NewHeap(1, 0, types.Hooks{})
	h.Add(types.I32(0))
	objects, rc := h.Bases()
	require.NotZero(t, objects)
	require.NotZero(t, rc)

	h.Add(types.I32(1))
	grown, _ := h.Bases()
	require.NotEqual(t, objects, grown)
}

func TestHeap_Equal(t *testing.T) {
	record := func(h *types.Heap, typ *types.StructType, fields ...types.Boxed) types.Boxed {
		return types.BoxRef(h.Add(types.NewStruct(h, typ, fields...))).ToValue()
	}
	shape := func(fields ...types.Type) *types.StructType {
		typ := types.NewStructType()
		for _, field := range fields {
			typ.Fields = append(typ.Fields, types.NewStructField(field))
		}
		return typ
	}
	value := func(h *types.Heap, v types.Value) types.Boxed {
		return types.BoxRef(h.Add(v)).ToValue()
	}

	t.Run("scalars compare as their values", func(t *testing.T) {
		h := newHeap()
		require.True(t, h.Equal(types.BoxI1(true), types.BoxI32(1)))
		require.True(t, h.Equal(types.BoxI8(-1), types.BoxI32(-1)))
		require.True(t, h.Equal(cell(h, 5), types.BoxI64(5)))
		require.True(t, h.Equal(cell(h, 5).ToValue(), types.BoxI64(5)))
		require.True(t, h.Equal(cell(h, 1<<50), cell(h, 1<<50)))
		require.True(t, h.Equal(cell(h, 1<<50).ToValue(), cell(h, 1<<50)))
		require.False(t, h.Equal(cell(h, 1<<50), cell(h, 1<<51)))
		require.True(t, h.Equal(types.BoxF64(math.Copysign(0, -1)), types.BoxF64(0)))
		require.True(t, h.Equal(types.BoxF32(float32(math.Copysign(0, -1))), types.BoxF32(0)))
		require.False(t, h.Equal(types.BoxF64(math.NaN()), types.BoxF64(math.NaN())))
		require.False(t, h.Equal(types.BoxF32(float32(math.NaN())), types.BoxF32(float32(math.NaN()))))
		require.False(t, h.Equal(types.BoxI32(1), types.BoxI64(1)))
		require.False(t, h.Equal(types.BoxI32(0), types.BoxedNull))
		require.True(t, h.Equal(types.BoxedNull, types.BoxedNull))
	})

	t.Run("strings compare by content whatever the value bit is", func(t *testing.T) {
		h := newHeap()
		require.True(t, h.Equal(text(h, "a"), text(h, "a")))
		require.True(t, h.Equal(text(h, "a"), text(h, "a").ToValue()))
		require.False(t, h.Equal(text(h, "a"), text(h, "b")))
	})

	t.Run("pointers compare by identity and never equal a value reference", func(t *testing.T) {
		h := newHeap()
		typ := shape(types.TypeI32())
		a, b := record(h, typ, types.BoxI32(1)), record(h, typ, types.BoxI32(1))
		require.True(t, h.Equal(a.ToPointer(), a.ToPointer()))
		require.False(t, h.Equal(a.ToPointer(), b.ToPointer()))
		require.False(t, h.Equal(a, a.ToPointer()))
		require.False(t, h.Equal(a.ToPointer(), a))
		require.False(t, h.Equal(a.ToPointer(), b))
		require.True(t, h.Equal(a, b))
	})

	t.Run("a value reference to another kind compares as its word", func(t *testing.T) {
		h := newHeap()
		typ := types.NewMapType(types.TypeI32(), types.TypeI32())
		a := value(h, types.NewMap(h, typ, 0))
		require.True(t, h.Equal(a, a))
		require.False(t, h.Equal(a, value(h, types.NewMap(h, typ, 0))))
	})

	t.Run("value structs compare every field", func(t *testing.T) {
		h := newHeap()
		typ := shape(types.TypeI1(), types.TypeI8(), types.TypeI32(), types.TypeI64(), types.TypeF32(), types.TypeF64(), types.TypeString())
		build := func(i64 int64, f64 float64, s string) types.Boxed {
			v := types.NewStruct(h, typ, types.BoxI1(true), types.BoxI8(-1), types.BoxI32(2))
			v.SetRaw(3, uint64(i64))
			v.SetRaw(4, uint64(math.Float32bits(1)))
			v.SetRaw(5, math.Float64bits(f64))
			v.SetField(6, text(h, s))
			return value(h, v)
		}

		require.True(t, h.Equal(build(1<<62, 0, "a"), build(1<<62, math.Copysign(0, -1), "a")))
		require.False(t, h.Equal(build(1<<62, 0, "a"), build(1<<61, 0, "a")))
		require.False(t, h.Equal(build(1, 1, "a"), build(1, 2, "a")))
		require.False(t, h.Equal(build(1, 1, "a"), build(1, 1, "b")))
	})

	t.Run("a NaN makes a value reference unequal to itself", func(t *testing.T) {
		h := newHeap()
		typed := types.NewStruct(h, shape(types.TypeF64()))
		// Raw bits of a NaN that carry the reference tag.
		typed.SetRaw(0, uint64(types.BoxRef(1)))
		a := value(h, typed)
		require.False(t, h.Equal(a, a))

		boxed := record(h, shape(types.TypeAny()), types.BoxF64(math.NaN()))
		require.False(t, h.Equal(boxed, boxed))

		floats := value(h, types.TypedArray[float32]{float32(math.NaN())})
		require.False(t, h.Equal(floats, floats))
		require.True(t, h.Equal(floats.ToPointer(), floats.ToPointer()))
	})

	t.Run("a field follows its own word", func(t *testing.T) {
		h := newHeap()
		inner, outer := shape(types.TypeI32()), shape(types.TypeAny())
		build := func(v int32) types.Boxed {
			return record(h, inner, types.BoxI32(v))
		}
		require.True(t, h.Equal(record(h, outer, build(1)), record(h, outer, build(1))))
		require.False(t, h.Equal(record(h, outer, build(1)), record(h, outer, build(2))))
		require.False(t, h.Equal(record(h, outer, build(1).ToPointer()), record(h, outer, build(1).ToPointer())))
		shared := build(1).ToPointer()
		h.Retain(shared)
		require.True(t, h.Equal(record(h, outer, shared), record(h, outer, shared)))

		elems := types.NewArrayType(types.TypeAny())
		require.True(t, h.Equal(array(h, elems, build(1)), array(h, elems, build(1))))
		require.False(t, h.Equal(array(h, elems, build(1).ToPointer()), array(h, elems, build(1).ToPointer())))
	})

	t.Run("any fields follow the scalar rule", func(t *testing.T) {
		h := newHeap()
		typ := shape(types.TypeAny())
		require.True(t, h.Equal(record(h, typ, types.BoxI8(1)), record(h, typ, types.BoxI32(1))))
		require.True(t, h.Equal(record(h, typ, cell(h, 1<<50)), record(h, typ, cell(h, 1<<50))))
		require.True(t, h.Equal(record(h, typ, types.BoxF64(math.Copysign(0, -1))), record(h, typ, types.BoxF64(0))))
		require.False(t, h.Equal(record(h, typ, types.BoxI32(1)), record(h, typ, types.BoxI64(1))))
	})

	t.Run("equal struct types compare whatever their names and others never", func(t *testing.T) {
		h := newHeap()
		named := types.NewStructType(types.NewStructField(types.TypeI32(), types.WithName("x")))
		a := record(h, shape(types.TypeI32()), types.BoxI32(1))
		require.True(t, h.Equal(a, record(h, named, types.BoxI32(1))))
		require.False(t, h.Equal(a, record(h, shape(types.TypeI8()), types.BoxI8(1))))
		require.False(t, h.Equal(a, value(h, types.TypedArray[int32]{1})))
		require.False(t, h.Equal(value(h, types.TypedArray[int32]{1}), a))
	})

	t.Run("typed arrays compare element by element", func(t *testing.T) {
		h := newHeap()
		pairs := []struct{ a, same, other types.Value }{
			{types.TypedArray[bool]{true, false}, types.TypedArray[bool]{true, false}, types.TypedArray[bool]{true, true}},
			{types.TypedArray[int8]{-1, 2}, types.TypedArray[int8]{-1, 2}, types.TypedArray[int8]{1, 2}},
			{types.TypedArray[int32]{-1, 2}, types.TypedArray[int32]{-1, 2}, types.TypedArray[int32]{-1}},
			{types.TypedArray[int64]{-1, 1 << 62}, types.TypedArray[int64]{-1, 1 << 62}, types.TypedArray[int64]{-1, 1 << 61}},
			{types.TypedArray[float32]{float32(math.Copysign(0, -1))}, types.TypedArray[float32]{0}, types.TypedArray[float32]{1}},
			{types.TypedArray[float64]{math.Copysign(0, -1)}, types.TypedArray[float64]{0}, types.TypedArray[float64]{1}},
		}
		for _, p := range pairs {
			a, same, other := value(h, p.a), value(h, p.same), value(h, p.other)
			require.True(t, h.Equal(a, same))
			require.False(t, h.Equal(a, other))
			require.False(t, h.Equal(a, a.ToPointer()))
		}
	})

	t.Run("arrays differ by element type", func(t *testing.T) {
		h := newHeap()
		require.False(t, h.Equal(value(h, types.TypedArray[int32]{1}), value(h, types.TypedArray[int64]{1})))
		wide, narrow := value(h, make(types.TypedArray[int64], 1<<20)), value(h, make(types.TypedArray[int32], 1<<20))
		require.False(t, h.Equal(wide, narrow))
		require.False(t, h.Equal(narrow, wide))
		require.False(t, h.Equal(value(h, types.TypedArray[int32]{}), value(h, types.TypedArray[int8]{})))
		anys, texts := types.NewArrayType(types.TypeAny()), types.NewArrayType(types.TypeString())
		require.True(t, h.Equal(array(h, anys), array(h, anys)))
		require.False(t, h.Equal(array(h, anys), array(h, texts)))
		require.False(t, h.Equal(array(h, anys), value(h, types.TypedArray[int32]{})))
		require.False(t, h.Equal(value(h, types.TypedArray[int32]{}), array(h, anys)))
	})

	t.Run("arrays of references compare by length and element", func(t *testing.T) {
		h := newHeap()
		anys := types.NewArrayType(types.TypeAny())
		require.True(t, h.Equal(array(h, anys, types.BoxI8(1), text(h, "a")), array(h, anys, types.BoxI32(1), text(h, "a"))))
		require.False(t, h.Equal(array(h, anys, types.BoxI32(1)), array(h, anys, types.BoxI32(1), types.BoxI32(1))))
		require.False(t, h.Equal(array(h, anys, types.BoxI32(1)), array(h, anys, types.BoxI32(2))))
		nan := array(h, anys, types.BoxF64(math.NaN()))
		require.False(t, h.Equal(nan, nan))
	})

	t.Run("a scalar array of any length is within the comparison limit", func(t *testing.T) {
		h := newHeap()
		typ := shape(types.TypeAny())
		build := func(wrap bool) types.Boxed {
			v := value(h, make(types.TypedArray[int64], 1<<20))
			if wrap {
				v = record(h, typ, v)
			}
			return v
		}
		for _, wrap := range []bool{false, true} {
			require.True(t, h.Equal(build(wrap), build(wrap)))
			m := types.NewMap(h, types.NewMapType(types.TypeAny(), types.TypeI32()), 0)
			m.Store(build(wrap), types.BoxI32(1))
			_, ok := m.Load(build(wrap))
			require.True(t, ok)
		}
	})

	t.Run("a field past a large scalar array panics", func(t *testing.T) {
		h := newHeap()
		a := record(h, shape(types.TypeAny(), types.TypeI32()), value(h, make(types.TypedArray[int64], 1<<20)))
		require.PanicsWithValue(t, types.ErrCompareLimit, func() { h.Equal(a, a) })
		m := types.NewMap(h, types.NewMapType(types.TypeAny(), types.TypeI32()), 0)
		require.PanicsWithValue(t, types.ErrCompareLimit, func() { m.Store(a, types.BoxI32(1)) })
		require.Zero(t, m.Len())
	})

	t.Run("a cycle panics with the comparison limit", func(t *testing.T) {
		h := newHeap()
		a, b := cyclic(h), cyclic(h)
		require.PanicsWithValue(t, types.ErrCompareLimit, func() { h.Equal(a, b) })
		require.PanicsWithValue(t, types.ErrCompareLimit, func() { h.Equal(a, a) })

		elems := types.NewArrayType(types.TypeAny())
		loop := array(h, elems, types.BoxedNull)
		h.At(loop.Ref()).(*types.Array).SetIndex(0, loop)
		require.PanicsWithValue(t, types.ErrCompareLimit, func() { h.Equal(loop, loop) })
	})

	t.Run("an exponential graph stops at the comparison limit", func(t *testing.T) {
		h := newHeap()
		typ := shape(types.TypeAny(), types.TypeAny())
		node := record(h, typ)
		for range 40 {
			node = record(h, typ, node, node)
		}
		require.PanicsWithValue(t, types.ErrCompareLimit, func() { h.Equal(node, node) })
		m := types.NewMap(h, types.NewMapType(typ, types.TypeI32()), 0)
		require.PanicsWithValue(t, types.ErrCompareLimit, func() { m.Store(node, types.BoxI32(1)) })
	})
}

func TestHeap_Forms(t *testing.T) {
	h := newHeap()
	add := func(v types.Value) types.Boxed { return types.BoxRef(h.Add(v)) }
	structs := types.NewStructType(types.NewStructField(types.TypeI32()))
	maps := types.NewMapType(types.TypeI32(), types.TypeI32())

	for _, tt := range []struct {
		name           string
		word           types.Boxed
		pointer, value bool
	}{
		{"null", types.BoxedNull, true, true},
		{"scalar", types.BoxI32(1), false, true},
		{"float", types.BoxF64(1), false, true},
		{"string", add(types.String("a")), false, true},
		{"i64 cell", add(types.I64(1 << 50)), false, true},
		{"struct", add(types.NewStruct(h, structs)), true, true},
		{"array", add(types.NewArray(h, types.NewArrayType(types.TypeAny()), 0)), true, true},
		{"typed array of i1", add(types.TypedArray[bool]{}), true, true},
		{"typed array of i8", add(types.TypedArray[int8]{}), true, true},
		{"typed array of i32", add(types.TypedArray[int32]{}), true, true},
		{"typed array of i64", add(types.TypedArray[int64]{}), true, true},
		{"typed array of f32", add(types.TypedArray[float32]{}), true, true},
		{"typed array of f64", add(types.TypedArray[float64]{}), true, true},
		{"keyer", add(&keyer{name: "a"}), true, true},
		{"map", add(types.NewMap(h, maps, 0)), true, false},
		{"error", add(types.NewError(h, types.ErrorCodeNone, "x", types.BoxedNull)), true, false},
		{"function", add(types.NewFunction(&types.FunctionType{}, nil, nil)), true, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pointer, value := h.Forms(tt.word)
			require.Equal(t, [2]bool{tt.pointer, tt.value}, [2]bool{pointer, value})
		})
	}
}

// TestOwnership states the one rule of everything that holds references: a
// method borrows what it is given, counts what the container keeps, releases
// what the change removed, and returns a removed word with its reference.
func TestOwnership(t *testing.T) {
	const a, b, c, d = 1, 2, 3, 4
	r := types.BoxRef
	arr := types.NewArrayType(types.TypeAny())
	st := types.NewStructType(types.NewStructField(types.TypeAny()), types.NewStructField(types.TypeAny()))
	mp := types.NewMapType(types.TypeAny(), types.TypeAny())
	array := func(h *types.Heap) *types.Array {
		v := types.NewArray(h, arr, 0)
		v.Append(r(a), r(b), types.BoxedNull)
		return v
	}
	object := func(h *types.Heap) *types.Struct { return types.NewStruct(h, st, r(a), r(b)) }
	dict := func(h *types.Heap) *types.Map {
		v := types.NewMap(h, mp, 0)
		v.Store(r(a), r(b))
		return v
	}
	tests := []struct {
		name string
		run  func(h *types.Heap)
		want [4]int // references added to a, b, c, d
	}{
		{"Array.Append", func(h *types.Heap) { array(h) }, [4]int{1, 1, 0, 0}},
		{"Array.Append itself", func(h *types.Heap) { v := array(h); v.Append(v.Index(0), v.Index(0)) }, [4]int{3, 1, 0, 0}},
		{"Array.Index", func(h *types.Heap) { array(h).Index(0) }, [4]int{1, 1, 0, 0}},
		{"Array.SetIndex", func(h *types.Heap) { array(h).SetIndex(0, r(c)) }, [4]int{0, 1, 1, 0}},
		{"Array.SetIndex itself", func(h *types.Heap) { v := array(h); v.SetIndex(0, v.Index(0)) }, [4]int{1, 1, 0, 0}},
		{"Array.SwapIndex", func(h *types.Heap) { h.Release(array(h).SwapIndex(0, r(c))) }, [4]int{0, 1, 1, 0}},
		{"Array.SwapIndex itself", func(h *types.Heap) { v := array(h); h.Release(v.SwapIndex(0, v.Index(0))) }, [4]int{1, 1, 0, 0}},
		{"Array.SetIndex null", func(h *types.Heap) { array(h).SetIndex(0, types.BoxedNull) }, [4]int{0, 1, 0, 0}},
		{"Array.Fill", func(h *types.Heap) { array(h).Fill(r(c), 0, 3) }, [4]int{0, 0, 3, 0}},
		{"Array.Fill nothing", func(h *types.Heap) { array(h).Fill(r(c), 0, 0) }, [4]int{1, 1, 0, 0}},
		{"Array.Copy overlapping", func(h *types.Heap) { v := array(h); v.Copy(1, v, 0, 2) }, [4]int{2, 1, 0, 0}},
		{"Array.Delete", func(h *types.Heap) { array(h).Delete(0) }, [4]int{0, 1, 0, 0}},
		{"Array.Clone", func(h *types.Heap) { array(h).Clone() }, [4]int{2, 2, 0, 0}},
		{"NewStruct", func(h *types.Heap) { object(h) }, [4]int{1, 1, 0, 0}},
		{"Struct.SetField", func(h *types.Heap) { object(h).SetField(0, r(c)) }, [4]int{0, 1, 1, 0}},
		{"Struct.SetField itself", func(h *types.Heap) { v := object(h); v.SetField(0, v.Field(0)) }, [4]int{1, 1, 0, 0}},
		{"Struct.SwapField", func(h *types.Heap) { h.Release(object(h).SwapField(0, r(c))) }, [4]int{0, 1, 1, 0}},
		{"Struct.Clone", func(h *types.Heap) { object(h).Clone() }, [4]int{2, 2, 0, 0}},
		{"Map.Store new", func(h *types.Heap) { dict(h).Store(r(c), r(d)) }, [4]int{1, 1, 1, 1}},
		{"Map.Store over", func(h *types.Heap) { dict(h).Store(r(a), r(c)) }, [4]int{1, 0, 1, 0}},
		{"Map.Store itself", func(h *types.Heap) { v := dict(h); w, _ := v.Load(r(a)); v.Store(r(a), w) }, [4]int{1, 1, 0, 0}},
		{"Map.Swap", func(h *types.Heap) { w, _ := dict(h).Swap(r(a), r(c)); h.Release(w) }, [4]int{1, 0, 1, 0}},
		{"Map.LoadAndDelete", func(h *types.Heap) { w, _ := dict(h).LoadAndDelete(r(a)); h.Release(w) }, [4]int{}},
		{"Map.Delete", func(h *types.Heap) { dict(h).Delete(r(a)) }, [4]int{}},
		{"Map.Delete missing", func(h *types.Heap) { dict(h).Delete(r(c)) }, [4]int{1, 1, 0, 0}},
		{"Map.Clear", func(h *types.Heap) { dict(h).Clear() }, [4]int{}},
		{"Map.Clone", func(h *types.Heap) { dict(h).Clone() }, [4]int{2, 2, 0, 0}},
		{"NewClosure", func(h *types.Heap) { types.NewClosure(h, &types.FunctionType{}, a, r(b), r(b)) }, [4]int{1, 2, 0, 0}},
		{"NewError", func(h *types.Heap) { types.NewError(h, 1, "x", r(a)) }, [4]int{1, 0, 0, 0}},
		{"Heap.Add then Dec", func(h *types.Heap) { h.Dec(h.Add(object(h))) }, [4]int{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := filledHeap()
			tt.run(h)
			require.Equal(t, 1, h.Count(0))
			for k, n := range tt.want {
				require.Equal(t, 1+n, h.Count(k+1), "slot %d", k+1)
			}
		})
	}
}

func TestReplace_ClosePanics(t *testing.T) {
	arr := types.NewArrayType(types.TypeAny())
	st := types.NewStructType(types.NewStructField(types.TypeAny()))
	mp := types.NewMapType(types.TypeI32(), types.TypeAny())
	tests := []struct {
		name string
		new  func(h *types.Heap, old types.Boxed) (store func(types.Boxed), load func() types.Boxed)
	}{
		{"Array", func(h *types.Heap, old types.Boxed) (func(types.Boxed), func() types.Boxed) {
			v := types.NewArray(h, arr, 0)
			v.Append(old)
			return func(w types.Boxed) { v.SetIndex(0, w) }, func() types.Boxed { return v.Index(0) }
		}},
		{"Struct", func(h *types.Heap, old types.Boxed) (func(types.Boxed), func() types.Boxed) {
			v := types.NewStruct(h, st, old)
			return func(w types.Boxed) { v.SetField(0, w) }, func() types.Boxed { return v.Field(0) }
		}},
		{"Map", func(h *types.Heap, old types.Boxed) (func(types.Boxed), func() types.Boxed) {
			v := types.NewMap(h, mp, 0)
			v.Store(types.BoxI32(1), old)
			return func(w types.Boxed) { v.Store(types.BoxI32(1), w) }, func() types.Boxed { w, _ := v.Load(types.BoxI32(1)); return w }
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := types.NewHeap(4, 0, types.Hooks{Finalize: func(int, types.Value) { panic("close") }})
			h.Add(types.Null)
			val := types.BoxRef(h.Add(types.String("new")))
			old := types.BoxRef(h.Add(&closer{}))
			store, load := tt.new(h, old)
			h.Release(old)
			require.Panics(t, func() { store(val) })
			require.Equal(t, val, load())
			require.Equal(t, 2, h.Count(val.Ref()))
		})
	}
}
