package object_test

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unsafe"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/jit/host"
	"github.com/siyul-park/minivm/internal/jit/object"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/internal/testenv"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

// table is the state of a types.Map's table, read through reflection (snapshot).
type table struct {
	ctrl, slots, order     []uint64
	pos                    []uint64
	mask, shift, seed, gen uint64
	count, used            int
	capacity               int
}

// probe is the host's machine with a Lowering of its own, by which emit lowers
// a ref.to_pointer.
type probe struct {
	compile.Machine
	objects *object.Lowering
	emit    func(l *object.Lowering, dst, src asm.VReg)
}

// The objects of the heap objects makes.
const (
	ints = iota + 1
	cell
	text
	refs
)

func (p *probe) Prologue(a *asm.Assembler, d compile.Driver, l compile.Layout, args []asm.VReg) {
	p.Machine.Prologue(a, d, l, args)
	p.objects = object.New(p.Machine.(object.Target), l, nil)
}

func (p *probe) Lower(op ssa.Operation) {
	if op.Op == ssa.OpRefToPointer {
		p.emit(p.objects, p.objects.Reg(op.Results[0]), p.objects.Reg(op.Args[0]))
		return
	}
	p.Machine.Lower(op)
}

// objects is a heap of the objects ints, cell, text, and refs, which hold more
// references than a test drops.
func objects() *types.Heap {
	heap := types.NewHeap(16, 0, types.Hooks{})
	heap.Add(nil)
	heap.Add(types.TypedArray[int32]{1, 2, 3})
	heap.Add(types.I64(1 << 60))
	heap.Add(types.String("key"))
	boxes := types.NewArray(heap, types.NewArrayType(types.TypeAny()), 2)
	boxes.SetIndex(0, types.BoxRef(text))
	heap.Add(boxes)
	for ref := ints; ref <= refs; ref++ {
		heap.Inc(ref, 1<<20)
	}
	return heap
}

// arrays is the identity of m's backing arrays: a rehash changes it.
func arrays(m any) [2]uintptr {
	v := reflect.ValueOf(m).Elem().FieldByName("table")
	return [2]uintptr{v.FieldByName("ctrl").Pointer(), v.FieldByName("slots").Pointer()}
}

func snapshot(m any) table {
	v := reflect.ValueOf(m).Elem().FieldByName("table")
	t := table{
		mask: v.FieldByName("mask").Uint(), shift: v.FieldByName("shift").Uint(), seed: v.FieldByName("seed").Uint(), gen: v.FieldByName("gen").Uint(),
		count: int(v.FieldByName("count").Int()), used: int(v.FieldByName("used").Int()),
	}
	ctrl, slots, order, pos := v.FieldByName("ctrl"), v.FieldByName("slots"), v.FieldByName("order"), v.FieldByName("pos")
	for i := range ctrl.Len() {
		t.ctrl = append(t.ctrl, ctrl.Index(i).Uint())
	}
	for i := range slots.Len() {
		t.slots = append(t.slots, slots.Index(i).Uint())
	}
	for i := range order.Len() {
		t.order = append(t.order, order.Index(i).Uint())
	}
	for i := range pos.Len() {
		t.pos = append(t.pos, pos.Index(i).Uint())
	}
	t.capacity = ctrl.Len()
	return t
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// scalars is the keys of mirror for a scalar key kind: one word per key.
func scalars[K types.Scalar](box func(K) types.Boxed, keyOf func(int) K) func(*types.Heap, int) []types.Boxed {
	return func(_ *types.Heap, n int) []types.Boxed { return []types.Boxed{box(keyOf(n))} }
}

// found is the (i32, i1) results of a map lookup that Go boxes from
// Context.Results; a function of one i32 result reads the first alone.
func found(ctx *jit.Context) []types.Boxed {
	return []types.Boxed{types.BoxWord(types.KindI32, ctx.Results[0]), types.BoxWord(types.KindI1, ctx.Results[1])}
}

func TestLowering_Container(t *testing.T) {
	heap := objects()
	word, exited := run(t, heap, types.BoxRef(ints), func(l *object.Lowering, dst, src asm.VReg) {
		l.Load(dst, object.At(l.Container(src), jit.OffsetSliceLen))
	})
	require.False(t, exited)
	require.Equal(t, uint64(3), word)
}

func TestLowering_Data(t *testing.T) {
	heap := objects()
	word, exited := run(t, heap, types.BoxRef(ints), func(l *object.Lowering, dst, src asm.VReg) {
		l.Load(dst, object.At(l.Data(l.Heap(src)), jit.OffsetSliceLen))
	})
	require.False(t, exited)
	require.Equal(t, uint64(3), word)
}

func TestLowering_Elems(t *testing.T) {
	tests := []struct {
		name string
		ref  int
		elem types.Kind
		want uint64
	}{
		{"a typed array is its own header", ints, types.KindI32, 3},
		{"a boxed array embeds its header", refs, types.KindRef, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			word, exited := run(t, objects(), types.BoxRef(tt.ref), func(l *object.Lowering, dst, src asm.VReg) {
				header := l.Container(src)
				l.Elems(header, tt.elem)
				l.Load(dst, object.At(header, jit.OffsetSliceLen))
			})
			require.False(t, exited)
			require.Equal(t, tt.want, word)
		})
	}
}

func TestLowering_Text(t *testing.T) {
	tests := []struct {
		name   string
		ref    int
		want   uint64
		exited bool
	}{
		{"loads the bytes and the size of a String", text, 'k'<<8 | 3, false},
		{"misses an object that is no String", ints, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			word, exited := run(t, objects(), types.BoxRef(tt.ref), func(l *object.Lowering, dst, src asm.VReg) {
				ptr, size := l.Text(src, l.Deopt(jit.ClassDeopt))
				l.Load(dst, object.Address{Base: ptr, Size: 1})
				l.Shl(dst, dst, asm.Imm(8))
				l.Or(dst, dst, size)
			})
			require.Equal(t, tt.exited, exited)
			require.Equal(t, tt.want, word)
		})
	}
}

func TestLowering_LoadI64(t *testing.T) {
	tests := []struct {
		name   string
		ref    int
		want   uint64
		exited bool
	}{
		{"loads the integer of an I64 cell", cell, 1 << 60, false},
		{"misses an object that is no I64 cell", text, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			word, exited := run(t, objects(), types.BoxRef(tt.ref), func(l *object.Lowering, dst, src asm.VReg) {
				l.LoadI64(src, dst, l.Deopt(jit.ClassDeopt))
			})
			require.Equal(t, tt.exited, exited)
			require.Equal(t, tt.want, word)
		})
	}
}

func TestLowering_DropAt(t *testing.T) {
	heap := objects()
	before := heap.Count(text)
	_, exited := run(t, heap, types.BoxRef(refs), func(l *object.Lowering, dst, src asm.VReg) {
		header := l.Container(src)
		l.Elems(header, types.KindRef)
		l.Load(dst, object.At(header, 0))
		l.DropAt(object.At(dst, 0))
	})
	require.False(t, exited)
	require.Equal(t, before-1, heap.Count(text))
}

func TestLowering_Replace(t *testing.T) {
	heap := objects()
	before := heap.Count(text)
	_, exited := run(t, heap, types.BoxRef(refs), func(l *object.Lowering, dst, src asm.VReg) {
		header := l.Container(src)
		l.Elems(header, types.KindRef)
		l.Load(dst, object.At(header, 0))
		l.Replace(object.At(dst, 0), src)
	})
	require.False(t, exited)
	require.Equal(t, before-1, heap.Count(text))
	require.Equal(t, types.BoxRef(refs), heap.At(refs).(*types.Array).Index(0))
}

func TestLowering_GuardMap(t *testing.T) {
	record := types.NewStructType(types.NewStructField(types.TypeI32()))
	mapOf := func(key, elem types.Type) *types.MapType { return types.NewMapType(key, elem) }
	tests := []struct {
		name      string
		key, elem types.Kind
		typ       uintptr // the key's struct type, zero for another key
		held      *types.MapType
		exited    bool
	}{
		{"admits an i32 map", types.KindI32, types.KindI32, 0, mapOf(types.TypeI32(), types.TypeI32()), false},
		{"deopts on an f64 key for an i32 key", types.KindI32, types.KindI32, 0, mapOf(types.TypeF64(), types.TypeI32()), true},
		{"deopts on a string key for an i32 key", types.KindI32, types.KindI32, 0, mapOf(types.TypeString(), types.TypeI32()), true},
		{"deopts on an any key for an i32 key", types.KindI32, types.KindI32, 0, mapOf(types.TypeAny(), types.TypeI32()), true},
		{"deopts on an i8 key for an i32 key", types.KindI32, types.KindI32, 0, mapOf(types.TypeI8(), types.TypeI32()), true},
		{"deopts on another element kind", types.KindI32, types.KindI32, 0, mapOf(types.TypeI32(), types.TypeF64()), true},
		{"admits a string map", types.KindRef, types.KindI32, 0, mapOf(types.TypeString(), types.TypeI32()), false},
		{"admits a map of array keys for a reference key of no type", types.KindRef, types.KindI32, 0, mapOf(types.NewArrayType(types.TypeI32()), types.TypeI32()), false},
		{"deopts on an any key for a reference key", types.KindRef, types.KindI32, 0, mapOf(types.TypeAny(), types.TypeI32()), true},
		{"admits an any map", types.KindAny, types.KindI32, 0, mapOf(types.TypeAny(), types.TypeI32()), false},
		{"deopts on a string key for an any key", types.KindAny, types.KindI32, 0, mapOf(types.TypeString(), types.TypeI32()), true},
		{"admits a map of struct keys for a struct key", types.KindRef, types.KindI32, uintptr(unsafe.Pointer(record)), mapOf(record, types.TypeI32()), false},
		{"deopts on a string key for a struct key", types.KindRef, types.KindI32, uintptr(unsafe.Pointer(record)), mapOf(types.TypeString(), types.TypeI32()), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			heap := objects()
			ref := heap.Add(types.NewMap(heap, tt.held, 0))
			heap.Inc(ref, 1<<20)
			_, exited := run(t, heap, types.BoxRef(ref), func(l *object.Lowering, dst, src asm.VReg) {
				l.GuardMap(l.Heap(src), ssa.Shape{Form: ssa.FormMap, Key: tt.key, Elem: tt.elem, Type: tt.typ})
				l.Move(dst, src)
			})
			require.Equal(t, tt.exited, exited)
		})
	}
}

func TestLowering_Lower(t *testing.T) {
	mapOf := func(key, elem types.Type) *types.MapType { return types.NewMapType(key, elem) }
	anys, texts := mapOf(types.TypeAny(), types.TypeI32()), mapOf(types.TypeString(), types.TypeI32())
	wides, floats, singles := mapOf(types.TypeI64(), types.TypeI32()), mapOf(types.TypeF64(), types.TypeI32()), mapOf(types.TypeF32(), types.TypeI32())

	every := []instr.Opcode{instr.MAP_DELETE, instr.MAP_LOOKUP, instr.MAP_SET}
	bridges := func(ops ...instr.Opcode) map[instr.Opcode]jit.Kind {
		exits := map[instr.Opcode]jit.Kind{}
		for _, op := range ops {
			exits[op] = jit.ExitBridge
		}
		return exits
	}
	// An any map bridges a key native code does not lower; a wide I64 cell is
	// matched natively, but a set of it needs a cell of its own, and a cell of
	// an inline value has no table word. No string map accepts another kind.
	// A NaN never hits, so only its set bridges, and an i64 outside the inline
	// range misses natively and needs a cell to be inserted. The heap holds
	// null, an array, a wide I64 cell, "key", the seed, the map, and a cell of
	// an inline i64.
	const top, bottom = 1<<48 - 1, -(1 << 48)
	accesses := []struct {
		name  string
		typ   *types.MapType
		param types.Type
		key   []types.Boxed // the operand; two words are added natively
		exits map[instr.Opcode]jit.Kind
	}{
		{"bridges null in an any map", anys, types.TypeAny(), []types.Boxed{types.BoxedNull}, bridges(every...)},
		{"matches a wide I64 cell in an any map", anys, types.TypeAny(), []types.Boxed{types.BoxRef(2)}, bridges(instr.MAP_SET)},
		{"bridges an I64 cell of an inline value in an any map", anys, types.TypeAny(), []types.Boxed{types.BoxRef(6)}, bridges(every...)},
		{"serves an f32 in an any map", anys, types.TypeAny(), []types.Boxed{types.BoxF32(1.5)}, nil},
		{"bridges the set of a boxed f32 NaN in an any map", anys, types.TypeAny(), []types.Boxed{types.BoxF32(float32(math.NaN()))}, bridges(instr.MAP_SET)},
		{"bridges a value reference in an any map", anys, types.TypeAny(), []types.Boxed{types.BoxRef(1).ToValue()}, bridges(every...)},
		{"serves a value string in an any map", anys, types.TypeAny(), []types.Boxed{types.BoxRef(3).ToValue()}, nil},
		{"serves an i32 in an any map", anys, types.TypeAny(), []types.Boxed{types.BoxI32(1)}, nil},
		{"serves an inline i64 in an any map", anys, types.TypeAny(), []types.Boxed{types.BoxI64(1 << 40)}, nil},
		{"serves an f64 in an any map", anys, types.TypeAny(), []types.Boxed{types.BoxF64(1.5)}, nil},
		{"serves an array in an any map", anys, types.TypeAny(), []types.Boxed{types.BoxRef(1)}, nil},
		{"serves a string in an any map", anys, types.TypeAny(), []types.Boxed{types.BoxRef(3)}, nil},
		{"bridges the set of a boxed NaN in an any map", anys, types.TypeAny(), []types.Boxed{types.BoxedNaN}, bridges(instr.MAP_SET)},
		{"bridges the set of a typed f32 NaN in an any map", anys, types.TypeF32(), []types.Boxed{types.BoxF32(float32(math.NaN()))}, bridges(instr.MAP_SET)},
		{"bridges the set of a typed f64 NaN in an any map", anys, types.TypeF64(), []types.Boxed{types.BoxF64(math.NaN())}, bridges(instr.MAP_SET)},
		{"bridges the set of a NaN in an f64 map", floats, types.TypeF64(), []types.Boxed{types.BoxF64(math.NaN())}, bridges(instr.MAP_SET)},
		{"bridges the set of a NaN in an f32 map", singles, types.TypeF32(), []types.Boxed{types.BoxF32(float32(math.NaN()))}, bridges(instr.MAP_SET)},
		{"bridges an i32 in a string map", texts, types.TypeAny(), []types.Boxed{types.BoxI32(1)}, bridges(every...)},
		{"bridges an f64 in a string map", texts, types.TypeAny(), []types.Boxed{types.BoxF64(1.5)}, bridges(every...)},
		{"bridges null in a string map", texts, types.TypeAny(), []types.Boxed{types.BoxedNull}, bridges(every...)},
		{"bridges an array in a string map", texts, types.TypeAny(), []types.Boxed{types.BoxRef(1)}, bridges(every...)},
		{"serves a string in a string map", texts, types.TypeAny(), []types.Boxed{types.BoxRef(3)}, nil},
		{"serves the largest inline i64", wides, types.TypeI64(), []types.Boxed{types.BoxI64(top), types.BoxI64(0)}, nil},
		{"serves the smallest inline i64", wides, types.TypeI64(), []types.Boxed{types.BoxI64(bottom), types.BoxI64(0)}, nil},
		{"bridges the set of an i64 above the inline range", wides, types.TypeI64(), []types.Boxed{types.BoxI64(top), types.BoxI64(1)}, bridges(instr.MAP_SET)},
		{"bridges the set of an i64 below the inline range", wides, types.TypeI64(), []types.Boxed{types.BoxI64(bottom), types.BoxI64(-1)}, bridges(instr.MAP_SET)},
	}

	for _, tt := range accesses {
		t.Run(tt.name, func(t *testing.T) {
			heap := types.NewHeap(16, 0, types.Hooks{})
			heap.Add(nil)
			heap.Add(types.TypedArray[int32]{1})
			heap.Add(types.I64(1 << 60))
			heap.Add(types.String("key"))
			m := types.NewMap(heap, tt.typ, 0)
			switch tt.typ.KeyKind {
			case types.KindI64:
				m.Store(types.BoxI64(1), types.BoxI32(7))
			case types.KindF64:
				m.Store(types.BoxF64(1), types.BoxI32(7))
			case types.KindF32:
				m.Store(types.BoxF32(1), types.BoxI32(7))
			case types.KindRef, types.KindAny:
				m.Store(types.BoxRef(heap.Add(types.String("seed"))), types.BoxI32(7))
			}
			addr := heap.Add(m)
			cell := heap.Add(types.I64(5))
			for _, ref := range []int{1, 2, 3, addr, cell} {
				heap.Inc(ref, 1<<20)
			}
			before := snapshot(m)

			for _, op := range every {
				params := []types.Type{tt.typ}
				for range tt.key {
					params = append(params, tt.param)
				}
				// The i32, which only a set reads, keeps the key out of the
				// register convention, so the body unboxes it as stack code passes it.
				params = append(params, types.TypeI32())
				fn := function(t, params, nil, func(b *instr.Builder) {
					b.Emit(instr.LOCAL_GET, 0)
					for i := range tt.key {
						b.Emit(instr.LOCAL_GET, uint64(i+1))
					}
					if len(tt.key) == 2 {
						b.Emit(instr.I64_ADD)
					}
					if op == instr.MAP_SET {
						b.Emit(instr.LOCAL_GET, uint64(len(tt.key)+1))
					}
					b.Emit(op)
					if op == instr.MAP_DELETE || op == instr.MAP_SET {
						b.Emit(instr.I32_CONST, 0)
					}
					b.Emit(instr.RETURN)
				})
				fn.Typ.Returns = []types.Type{types.TypeI32()}
				if op == instr.MAP_LOOKUP {
					fn.Typ.Returns = []types.Type{types.TypeI32(), types.TypeI1()}
				}
				code, exits := lower(t, backend(t), transform.Module{}, fn)

				stack := append([]types.Boxed{types.BoxRef(addr)}, tt.key...)
				stack = append(stack, types.BoxI32(9), 0, 0)
				ctx := enter(t, stack)
				ctx.Heap, ctx.RC = heap.Bases()
				want, exiting := tt.exits[op]
				taken := 0
				for exited := jit.Enter(code, ctx); exited; exited = jit.Resume(ctx) {
					exit := exits[ctx.Exit()]
					require.True(t, exiting, "%v exited: %v", op, exit.Kind)
					require.Equal(t, want, exit.Kind, "%v", op)
					taken++
					if want == jit.ExitDeopt {
						break
					}
					require.Equal(t, op, exit.Code)
					require.Equal(t, before, snapshot(m), "%v wrote the table before it bridged", op)
				}
				require.Equal(t, exiting, taken == 1, "%v", op)

				switch {
				case exiting:
				case op == instr.MAP_LOOKUP:
					require.Equal(t, []types.Boxed{m.Zero, types.BoxI1(false)}, found(ctx)[:2])
					require.Equal(t, before, snapshot(m))
				case op == instr.MAP_SET:
					k := tt.key[0]
					if len(tt.key) == 2 {
						k = types.BoxI64(tt.key[0].I64() + tt.key[1].I64())
					}
					value, ok := m.Load(k)
					require.True(t, ok)
					require.Equal(t, types.BoxI32(9), value)
					require.Equal(t, 2, m.Len())
				}
			}
		})
	}

	// Each key is the value of one I64 cell that the map holds a reference to:
	// the first wide values on either side of the inline range, the
	// reserved-tag words, and the word of the first key's cell. The operand is
	// another cell of the same value, which native code unboxes.
	type hit struct {
		name string
		typ  *types.MapType
		key  int64
	}
	var hits []hit
	for _, typ := range []*types.MapType{wides, anys} {
		for _, k := range []int64{
			1 << 50, -(1 << 50), 0x7FFC000000000001, -0x7FFC000000000001,
			1 << 48, -(1 << 48) - 1, 0x7FFE000000000000, int64(types.BoxRef(2)),
		} {
			hits = append(hits, hit{fmt.Sprintf("hits a cell of %#x in a %s", k, typ), typ, k})
		}
	}
	for _, tt := range hits {
		t.Run(tt.name, func(t *testing.T) {
			heap := types.NewHeap(16, 0, types.Hooks{})
			heap.Add(nil)
			m := types.NewMap(heap, tt.typ, 0)
			addr := heap.Add(m)
			stored := heap.Add(types.I64(tt.key))
			m.Store(types.BoxRef(stored), types.BoxI32(1))
			operand := heap.Add(types.I64(tt.key))
			for _, ref := range []int{addr, stored, operand} {
				heap.Inc(ref, 1<<20)
			}
			held := heap.Count(stored)

			for _, step := range []struct {
				op    instr.Opcode
				found []types.Boxed
			}{
				{instr.MAP_LOOKUP, []types.Boxed{types.BoxI32(1), types.BoxI1(true)}},
				{instr.MAP_SET, nil},
				{instr.MAP_DELETE, nil},
				{instr.MAP_LOOKUP, []types.Boxed{m.Zero, types.BoxI1(false)}},
			} {
				// The third param keeps the key out of the register convention.
				params := []types.Type{tt.typ, types.TypeI64(), types.TypeI32()}
				fn := function(t, params, nil, func(b *instr.Builder) {
					b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1)
					if step.op == instr.MAP_SET {
						b.Emit(instr.LOCAL_GET, 2)
					}
					b.Emit(step.op)
					if step.found == nil {
						b.Emit(instr.I32_CONST, 0)
					}
					b.Emit(instr.RETURN)
				})
				fn.Typ.Returns = []types.Type{types.TypeI32()}
				if step.found != nil {
					fn.Typ.Returns = []types.Type{types.TypeI32(), types.TypeI1()}
				}
				code, _ := lower(t, backend(t), transform.Module{}, fn)

				ctx := enter(t, []types.Boxed{types.BoxRef(addr), types.BoxRef(operand), types.BoxI32(9), 0, 0})
				ctx.Heap, ctx.RC = heap.Bases()
				require.False(t, jit.Enter(code, ctx), "%v bridged", step.op)
				switch step.op {
				case instr.MAP_LOOKUP:
					require.Equal(t, step.found, found(ctx)[:2])
				case instr.MAP_SET:
					value, ok := m.Load(types.BoxRef(operand))
					require.True(t, ok)
					require.Equal(t, types.BoxI32(9), value)
					require.Equal(t, 1, m.Len())
				case instr.MAP_DELETE:
					require.Zero(t, m.Len())
					require.Equal(t, held-1, heap.Count(stored), "a delete releases the stored cell")
				}
			}
		})
	}
}

// FuzzMapParity runs the same random operations on a Go table and on its
// clone, the clone through native code that serves a bridge with the Go
// method, and requires the two tables to agree word for word after each: ctrl,
// slots, order, pos, count, used, and the arrays' identity, so a native rehash
// would show. It also requires native code to bridge exactly the sets the Go
// table rehashes on, and an insert to reuse a dead slot, so no more slots are
// taken than there are distinct keys. Both maps live in one heap, where keyOf
// makes every word that names the n-th key (a String has two refs of equal
// content, one of which each step picks at random), and the reference count of
// each such ref must be its own plus one for each table that holds it. A typed
// param of an any map must derive the word Map.Store keys by.
func FuzzMapParity(f *testing.F) {
	text := func(h *types.Heap, n int) []types.Boxed {
		s := strings.Repeat("k", n%19) + strconv.Itoa(n)
		return []types.Boxed{types.BoxRef(h.Add(types.String(s))), types.BoxRef(h.Add(types.String(strings.Clone(s))))}
	}
	typed := func(words ...types.Boxed) func(*types.Heap, int) []types.Boxed {
		return func(_ *types.Heap, n int) []types.Boxed { return []types.Boxed{words[n%len(words)]} }
	}
	cases := []struct {
		key, param types.Type
		keyOf      func(h *types.Heap, n int) []types.Boxed
	}{
		{types.TypeI32(), types.TypeI32(), scalars(types.BoxI32, func(n int) int32 { return int32(n*7919 - 20000) })},
		{types.TypeI8(), types.TypeI8(), scalars(types.BoxI8, func(n int) int8 { return int8(n*37 - 90) })},
		{types.TypeI1(), types.TypeI1(), scalars(types.BoxI1, func(n int) bool { return n%2 == 0 })},
		{types.TypeI64(), types.TypeI64(), scalars(types.BoxI64, func(n int) int64 { return int64(n) << 33 })},
		{types.TypeF64(), types.TypeF64(), scalars(types.BoxF64, func(n int) float64 {
			if n%4 < 2 {
				return math.Copysign(0, float64(1-n%4*2))
			}
			return float64(n)*1.5 - 20
		})},
		{types.TypeF32(), types.TypeF32(), scalars(types.BoxF32, func(n int) float32 {
			if n%4 < 2 {
				return float32(math.Copysign(0, float64(1-n%4*2)))
			}
			return float32(n)*1.5 - 20
		})},
		{types.TypeString(), types.TypeString(), text},
		{types.TypeAny(), types.TypeAny(), func(h *types.Heap, n int) []types.Boxed {
			switch n % 7 {
			case 0:
				return []types.Boxed{types.BoxI32(int32(n/6 - 3))}
			case 1:
				return []types.Boxed{types.BoxI8(int8(n/6 - 3))}
			case 2:
				return []types.Boxed{types.BoxF64(math.Copysign(float64(n/6%2), float64(n/6%3-1)))}
			case 3:
				return text(h, n)
			case 4:
				return []types.Boxed{types.BoxRef(h.Add(types.TypedArray[int32]{int32(n)}))}
			case 5:
				return []types.Boxed{types.BoxI64(int64(n) << 33)}
			default:
				if n/7%2 == 0 {
					return []types.Boxed{types.BoxI1(true), types.Box(2, types.KindI1)}
				}
				return []types.Boxed{types.BoxI1(false), types.Box(0, types.KindI1)}
			}
		}},
		{types.TypeAny(), types.TypeI8(), typed(types.BoxI8(-128), types.BoxI8(-3), types.BoxI8(0), types.BoxI8(127))},
		{types.TypeAny(), types.TypeI1(), typed(types.BoxI1(true), types.BoxI1(false))},
		{types.TypeAny(), types.TypeI32(), typed(types.BoxI32(-1), types.BoxI32(math.MinInt32))},
		{types.TypeAny(), types.TypeI64(), typed(types.BoxI64(-5), types.BoxI64(1<<40), types.BoxI64(-(1 << 47)))},
		{types.TypeAny(), types.TypeF32(), typed(types.BoxF32(0), types.BoxF32(math.Float32frombits(1<<31)), types.BoxF32(-1.5), types.BoxF32(float32(math.Inf(-1))), types.BoxF32(math.Float32frombits(1)))},
		{types.TypeAny(), types.TypeF64(), typed(types.BoxF64(0), types.BoxF64(math.Copysign(0, -1)), types.BoxF64(math.Inf(1)), types.BoxF64(5e-324))},
	}
	for i := range cases {
		for _, initial := range []int{0, 5, 40} {
			for _, space := range []int{3, 12, 50} {
				f.Add(uint8(i), uint8(initial), uint8(space))
			}
		}
	}

	f.Fuzz(func(t *testing.T, kind, size, keyCount uint8) {
		c := cases[int(kind)%len(cases)]
		initial, space := int(size)%64, 1+int(keyCount)%64
		key, param, keyOf := c.key, c.param, c.keyOf
		typ := types.NewMapType(key, types.TypeI32())
		run := func(emit func(*instr.Builder), returns ...types.Type) (uintptr, []jit.Exit) {
			fn := function(t, []types.Type{typ, param, types.TypeI32()}, nil, emit)
			fn.Typ.Returns = returns
			return lower(t, backend(t), transform.Module{}, fn)
		}
		set, setExits := run(func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 2).Emit(instr.MAP_SET).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		}, types.TypeI32())
		del, delExits := run(func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.MAP_DELETE).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		}, types.TypeI32())
		lookup, lookupExits := run(func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.MAP_LOOKUP).Emit(instr.RETURN)
		}, types.TypeI32(), types.TypeI1())
		length, lengthExits := run(func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_LEN).Emit(instr.RETURN)
		}, types.TypeI32())

		heap := types.NewHeap(1024, 0, types.Hooks{})
		heap.Add(nil)
		want := types.NewMap(heap, typ, initial)
		got := want.Clone()
		wantRef, gotRef := heap.Add(want), heap.Add(got)
		heap.Inc(wantRef, 1<<20)
		heap.Inc(gotRef, 1<<20)
		keys := make([][]types.Boxed, space)
		distinct := types.NewMap(heap, typ, 0)
		for n := range space {
			keys[n] = keyOf(heap, n)
			distinct.Store(keys[n][0], 0)
		}
		rng := rand.New(rand.NewPCG(uint64(initial), uint64(space)))

		// call runs code on got with key k and value v, serving each bridge it
		// takes with serve, and returns its found results and the bridges served.
		call := func(code uintptr, exits []jit.Exit, k types.Boxed, v int32, serve func(jit.Exit)) ([]types.Boxed, int) {
			// The function owns its reference params and releases them as it returns.
			heap.Retain(k)
			stack := []types.Boxed{types.BoxRef(gotRef), k, types.BoxI32(v), 0}
			ctx := enter(t, stack)
			objects, rc := heap.Bases()
			ctx.Heap, ctx.RC = objects, rc
			bridges := 0
			for exited := jit.Enter(code, ctx); exited; exited = jit.Resume(ctx) {
				require.True(t, exits[ctx.Exit()].Kind.Resumes())
				exit := exits[ctx.Exit()]
				require.Equal(t, jit.ExitBridge, exit.Kind)
				serve(exit)
				bridges++
			}
			return found(ctx), bridges
		}
		never := func(jit.Exit) { require.Fail(t, "bridged an operation native code serves") }
		bridged := 0

		for step := range 1500 {
			same := keys[rng.IntN(space)]
			k, v := same[rng.IntN(len(same))], int32(rng.IntN(1000))
			switch n := rng.IntN(10); {
			case n < 5:
				before := arrays(want)
				want.Store(k, types.BoxI32(v))
				rehashed := arrays(want) != before
				before = arrays(got)
				_, bridges := call(set, setExits, k, v, func(exit jit.Exit) {
					require.Equal(t, instr.MAP_SET, exit.Code)
					require.Equal(t, before, arrays(got), "native code must not touch the arrays before it bridges")
					got.Store(k, types.BoxI32(v))
				})
				require.Equal(t, rehashed, arrays(got) != before)
				require.Equal(t, btoi(rehashed), bridges, "step %d: native set and Go set disagree on rehashing", step)
				bridged += bridges
			case n < 8:
				want.Delete(k)
				_, bridges := call(del, delExits, k, v, never)
				require.Zero(t, bridges)
			case n < 9:
				value, ok := want.Load(k)
				if !ok {
					value = want.Zero
				}
				out, bridges := call(lookup, lookupExits, k, v, never)
				require.Zero(t, bridges)
				require.Equal(t, []types.Boxed{value, types.BoxI1(ok)}, out[:2], "step %d", step)
			default:
				out, bridges := call(length, lengthExits, k, v, never)
				require.Zero(t, bridges)
				require.Equal(t, types.BoxI32(int32(want.Len())), out[0], "step %d", step)
			}
			snap := snapshot(got)
			require.Equal(t, snapshot(want), snap, "step %d", step)
			taken := 0
			held := map[uint64]int{}
			for i, state := range snap.ctrl {
				taken += btoi(state != 0)
				if state&0x80 != 0 {
					held[snap.slots[2*i]]++
				}
			}
			require.LessOrEqual(t, taken, distinct.Len(), "step %d: an insert passed over a dead slot", step)
			for _, same := range keys {
				for _, k := range same {
					if k.Kind() == types.KindRef {
						require.Equal(t, 1+2*held[uint64(k)]+btoi(k == same[0]), heap.Count(k.Ref()), "step %d: reference count of key %v", step, k)
					}
				}
			}
		}
		if distinct.Len() > 6 && initial <= 5 {
			require.Positive(t, bridged, "the sequence never reached the load factor")
		}
	})
}

// FuzzStringHashParity requires the hash native code emits to be String.Hash:
// native code stores a key in four tables of different seeds, each beside its
// clone in which Go stores the same key, and their words must agree. A table
// places a key by its home slot and tag, about 19 bits each, so four seeds
// compare about 76 bits of the hash. The key sits at the end of a page, so no
// load may pass its last byte.
func FuzzStringHashParity(f *testing.F) {
	for _, n := range []int{0, 1, 2, 3, 4, 5, 7, 8, 9, 15, 16, 17, 24, 25, 31, 32, 33, 64} {
		for _, fill := range []byte{0x00, 0xFF, 0x5A} {
			f.Add(slices.Repeat([]byte{fill}, n))
		}
		pattern := make([]byte, n)
		for i := range pattern {
			pattern[i] = byte(i*37 + 11)
		}
		f.Add(pattern)
	}

	typ := types.NewMapType(types.TypeString(), types.TypeI32())
	fn := function(f, []types.Type{typ, types.TypeString(), types.TypeI32()}, nil, func(b *instr.Builder) {
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 2).Emit(instr.MAP_SET).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
	})
	set, exits := lower(f, backend(f), transform.Module{}, fn)

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 512 {
			t.Skip()
		}
		heap := types.NewHeap(32, 0, types.Hooks{})
		heap.Add(nil)
		key := heap.Add(edge(t, string(data)))
		for range 4 {
			native := types.NewMap(heap, typ, 1<<12)
			twin := native.Clone()
			addr := heap.Add(native)
			heap.Inc(addr, 1<<20)
			twin.Store(types.BoxRef(key), types.BoxI32(1))

			stack := []types.Boxed{types.BoxRef(addr), types.BoxRef(key), types.BoxI32(1), 0}
			ctx := enter(t, stack)
			ctx.Heap, ctx.RC = heap.Bases()
			for exited := jit.Enter(set, ctx); exited; exited = jit.Resume(ctx) {
				require.Fail(t, "native set bridged", "%v", exits[ctx.Exit()].Kind)
			}
			require.Equal(t, snapshot(twin), snapshot(native), "the hash of %q differs from String.Hash", data)
		}

		// A constant String's hash is an immediate in the code.
		text := edge(t, string(data))
		m := transform.Module{Constants: []types.Boxed{types.BoxRef(key)}, Objects: transform.Objects{key: {String: &text}}}
		for _, typ := range []*types.MapType{typ, types.NewMapType(types.TypeAny(), types.TypeI32())} {
			fn := function(t, []types.Type{typ, types.TypeI32()}, nil, func(b *instr.Builder) {
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.MAP_SET).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
			})
			set, exits := lower(t, backend(t), m, fn)
			native := types.NewMap(heap, typ, 1<<12)
			twin := native.Clone()
			addr := heap.Add(native)
			heap.Inc(addr, 1<<20)
			twin.Store(types.BoxRef(key), types.BoxI32(1))

			ctx := enter(t, []types.Boxed{types.BoxRef(addr), types.BoxI32(1), 0})
			ctx.Heap, ctx.RC = heap.Bases()
			for exited := jit.Enter(set, ctx); exited; exited = jit.Resume(ctx) {
				require.Fail(t, "native set bridged", "%v", exits[ctx.Exit()].Kind)
			}
			require.Equal(t, snapshot(twin), snapshot(native), "the constant hash of %q differs from String.Hash", data)
		}
	})
}

// edge is s placed so that its last byte ends a page whose next page is
// unreadable, so a load past the string faults.
func edge(t testing.TB, s string) types.String {
	t.Helper()
	data := testenv.Guarded(t, len(s))
	copy(data, s)
	return types.String(unsafe.String(unsafe.SliceData(data), len(s)))
}

// run calls a function whose only operation emit lowers, from src, which holds
// word, to dst, and returns dst. It reports whether native code took an exit.
func run(t *testing.T, heap *types.Heap, word types.Boxed, emit func(l *object.Lowering, dst, src asm.VReg)) (uint64, bool) {
	t.Helper()
	fn := function(t, []types.Type{types.TypeAny()}, nil, func(b *instr.Builder) {
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_TO_POINTER).Emit(instr.RETURN)
	})
	fn.Typ.Returns = []types.Type{types.TypeAny()}
	code, _ := lower(t, &probe{Machine: backend(t), emit: emit}, transform.Module{}, fn)
	ctx := enter(t, []types.Boxed{word, 0})
	ctx.Heap, ctx.RC = heap.Bases()
	if jit.Enter(code, ctx) {
		return 0, true
	}
	return ctx.Results[0], false
}

func function(t testing.TB, params, locals []types.Type, emit func(*instr.Builder)) *types.Function {
	t.Helper()
	b := instr.NewBuilder()
	emit(b)
	code, err := b.Assemble()
	require.NoError(t, err)
	return &types.Function{
		Typ:    &types.FunctionType{Params: params, Returns: []types.Type{types.TypeI32()}},
		Locals: locals,
		Code:   instr.Marshal(code),
	}
}

// backend is the machine of the host, without which it skips the test.
func backend(t testing.TB) compile.Machine {
	t.Helper()
	testenv.MustHaveJIT(t)
	m, _ := host.New()
	return m
}

// lower compiles fn, a function of m, with machine and publishes it. It returns
// the address jit.Enter crosses into native code through.
func lower(t testing.TB, machine compile.Machine, m transform.Module, fn *types.Function) (uintptr, []jit.Exit) {
	t.Helper()
	f, _, err := transform.Translate(m, nil, 1, fn, 0)
	require.NoError(t, err)
	assembly, err := compile.Lower(pass.NewManager(), f, compile.Unit{Function: fn, Module: transform.Module{Objects: m.Objects}}, machine)
	require.NoError(t, err)
	buffer, err := asm.NewBuffer(machine.Arch(), assembly.Bytes)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, buffer.Free()) })
	return buffer.Address() + uintptr(assembly.Start), assembly.Exits
}

// enter is a context whose next activation has its frame at stack[0].
func enter(t testing.TB, stack []types.Boxed) *jit.Context {
	t.Helper()
	ctx, err := jit.NewContext(4096)
	require.NoError(t, err)
	ctx.FB = address(t, stack)
	ctx.Top = ctx.FB + uintptr(len(stack))*unsafe.Sizeof(stack[0])
	ctx.SetEdge(len(ctx.Records))
	ctx.Budget = 1000
	return ctx
}

// address is the base of s kept on the heap for the test's life: native code
// holds it as a uintptr, which a copied goroutine stack would leave dangling.
func address[T any](t testing.TB, s []T) uintptr {
	t.Cleanup(func() { runtime.KeepAlive(s) })
	return uintptr(unsafe.Pointer(&s[0]))
}
