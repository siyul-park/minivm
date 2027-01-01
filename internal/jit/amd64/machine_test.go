package amd64_test

import (
	"fmt"
	"math"
	"math/big"
	"math/bits"
	"reflect"
	"runtime"
	"testing"
	"unsafe"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/amd64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/amd64"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/testenv"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/types"
)

// native is a function in executable memory: where Go enters it, the addresses
// it spans, and its exits.
type native struct {
	entry, start, end uintptr
	exits             []jit.Exit
}

// form is a guest function that performs an opcode on operands it pushes: word
// for the operand at constant, -1 for none, and its parameters for the others.
type form struct {
	name     string
	constant int
	word     any
	emit     func(b *instr.Builder, operands func())
}

// live is how many values the pressure form holds across its opcode, more than
// there are integer registers, and pad what each adds to its index.
const (
	live = 16
	pad  = 5
)

// edges are the operands of each Go type: zeros, the ends of the ranges, counts
// around a width, numbers that round or do not fit, NaNs as the VM holds them,
// and strings that differ in size, in a word, and in a tail.
var edges = map[reflect.Kind][]any{
	reflect.Int32:  {int32(0), int32(1), int32(-1), int32(2), int32(-7), int32(31), int32(32), int32(200), int32(math.MaxInt32), int32(math.MinInt32), int32(math.MinInt32 + 1)},
	reflect.Uint32: {uint32(0), uint32(1), uint32(3), uint32(31), uint32(33), uint32(0x55555555), uint32(1 << 24), uint32(1<<24 + 1), uint32(1 << 31), uint32(math.MaxUint32)},
	reflect.Int64: {
		int64(0), int64(1), int64(-1), int64(2), int64(-7), int64(63), int64(64), int64(math.MaxInt32), int64(math.MinInt32), int64(math.MaxUint32),
		int64(1<<48 - 1), int64(1 << 48), int64(-1 << 48), int64(1<<53 + 1), int64(math.MaxInt64), int64(math.MinInt64), int64(math.MinInt64 + 1),
	},
	reflect.Uint64: {
		uint64(0), uint64(1), uint64(3), uint64(63), uint64(65), uint64(math.MaxUint32), uint64(1 << 32), uint64(1<<53 + 1),
		uint64(0x5555555555555555), uint64(1 << 63), uint64(1<<63 + 1<<10), uint64(1<<63 + 1<<10 + 1), uint64(1<<63 + 1<<39 + 1), uint64(math.MaxUint64),
	},
	reflect.Float32: singles(
		0, math.Copysign(0, -1), 1, -1, 0.3, -0.3, 0.5, -0.5, 0.7, -0.7, 1.5, 2.5, -2.5, 1<<23-0.5, 1<<23+1, -1<<23, 1<<31, -1<<31, 1<<32, 1<<63, -1<<63, 1<<64,
		math.MaxFloat32, math.SmallestNonzeroFloat32, math.Inf(1), math.Inf(-1), math.NaN(), math.Copysign(math.NaN(), -1),
	),
	reflect.Float64: {
		0.0, math.Copysign(0, -1), 1.0, -1.0, 0.3, -0.3, 0.5, -0.5, 0.7, -0.7, 1.5, 2.5, -2.5, 1<<31 - 0.5, -1<<31 - 0.5, -1<<31 - 1.0, 1<<32 - 0.5, 1<<32 + 0.0,
		1<<52 - 0.5, 1<<52 + 1.0, -1<<53 - 2.0, 1<<63 + 0.0, 1<<63 - 1024.0, -1<<63 + 0.0, 1<<64 - 2048.0, 1<<64 + 0.0,
		math.MaxFloat32, math.MaxFloat64, math.SmallestNonzeroFloat64, math.Inf(1), math.Inf(-1), types.BoxedNaN.F64(), math.Copysign(math.NaN(), -1),
	},
	reflect.String: {"", "a", "b", "ab", "abcdefgh", "abcdefgi", "bbcdefga", "abcdefgh\xff", "abcdefgh\x01", "abcdefghabcdefgha"},
}

// forms are the forms of op, a function of signature sig.
func forms(op instr.Opcode, sig reflect.Type) []form {
	plain := func(b *instr.Builder, operands func()) {
		operands()
		b.Emit(op).Emit(instr.RETURN)
	}
	list := []form{{"registers", -1, nil, plain}}
	for i := range sig.NumIn() {
		if sig.In(i).Kind() == reflect.String {
			continue
		}
		for _, word := range edges[sig.In(i).Kind()] {
			list = append(list, form{"constant", i, word, plain})
		}
	}
	list = append(list, form{"pressure", -1, nil, func(b *instr.Builder, operands func()) {
		broken := b.Label()
		for i := range live {
			b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, uint64(i)).Emit(instr.I32_ADD)
		}
		operands()
		b.Emit(op)
		if sig.NumOut() == 2 {
			b.Emit(instr.LOCAL_SET, 4)
		}
		for range live {
			b.Emit(instr.SWAP).Emit(instr.LOCAL_GET, 3).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 3)
		}
		b.Emit(instr.LOCAL_GET, 3).Emit(instr.I32_CONST, live*pad+live*(live-1)/2).Emit(instr.I32_NE).BrIf(broken)
		if sig.NumOut() == 2 {
			b.Emit(instr.LOCAL_GET, 4)
		}
		b.Emit(instr.RETURN)
		b.Bind(broken).Emit(instr.UNREACHABLE)
	}})
	if sig.NumOut() == 1 && sig.Out(0).Kind() == reflect.Bool {
		// A branch falls through to the side a false condition takes, unless
		// the other one alone stays in a loop, here for a second pass.
		list = append(list, form{"branch", -1, nil, func(b *instr.Builder, operands func()) {
			taken := b.Label()
			operands()
			b.Emit(op).BrIf(taken).Emit(instr.I32_CONST, 1).Emit(instr.I32_EQZ).Emit(instr.RETURN)
			b.Bind(taken).Emit(instr.I32_CONST, 0).Emit(instr.I32_EQZ).Emit(instr.RETURN)
		}}, form{"loop", -1, nil, func(b *instr.Builder, operands func()) {
			loop, stay, done := b.Label(), b.Label(), b.Label()
			b.Bind(loop)
			operands()
			b.Emit(op).BrIf(stay).Emit(instr.I32_CONST, 1).Emit(instr.I32_EQZ).Emit(instr.RETURN)
			b.Bind(stay).Emit(instr.LOCAL_GET, 3).BrIf(done)
			b.Emit(instr.I32_CONST, 1).Emit(instr.LOCAL_SET, 3).Br(loop)
			b.Bind(done).Emit(instr.I32_CONST, 0).Emit(instr.I32_EQZ).Emit(instr.RETURN)
		}})
	}
	return list
}

// operands are the operands f runs over: every combination of the edges of the
// parameters of sig, with its own word for a constant one.
func operands(sig reflect.Type, f form) [][]reflect.Value {
	list := [][]reflect.Value{nil}
	for i := range sig.NumIn() {
		values := edges[sig.In(i).Kind()]
		if i == f.constant {
			values = []any{f.word}
		}
		var next [][]reflect.Value
		for _, args := range list {
			for _, v := range values {
				next = append(next, append(args[:i:i], reflect.ValueOf(v)))
			}
		}
		list = next
	}
	return list
}

// try calls want, and reports whether it panicked.
func try(want reflect.Value, args []reflect.Value) (results []reflect.Value, panicked bool) {
	defer func() { panicked = recover() != nil }()
	return want.Call(args), false
}

// identical reports whether x and y are one value, which two zeros of unlike
// signs are not. Two NaNs are of one sign: no contract fixes their payload.
func identical(x, y any) bool {
	switch x := x.(type) {
	case float32:
		y := y.(float32)
		return x != x && y != y && math.Signbit(float64(x)) == math.Signbit(float64(y)) || math.Float32bits(x) == math.Float32bits(y)
	case float64:
		y := y.(float64)
		return x != x && y != y && math.Signbit(x) == math.Signbit(y) || math.Float64bits(x) == math.Float64bits(y)
	}
	return x == y
}

// saturate truncates x to an integer within low and high, NaN to zero.
func saturate(x float64, low int64, high uint64) *big.Int {
	switch {
	case x != x:
		return new(big.Int)
	case x <= float64(low):
		return big.NewInt(low)
	case x >= float64(high):
		return new(big.Int).SetUint64(high)
	}
	n, _ := big.NewFloat(x).Int(nil)
	return n
}

func singles(list ...float64) []any {
	var values []any
	for _, v := range list {
		values = append(values, float32(v))
	}
	return values
}

// kindOf is the guest kind of the Go type typ.
func kindOf(typ reflect.Type) types.Kind {
	switch typ.Kind() {
	case reflect.Bool:
		return types.KindI1
	case reflect.Int32, reflect.Uint32:
		return types.KindI32
	case reflect.Int64, reflect.Uint64:
		return types.KindI64
	case reflect.Float32:
		return types.KindF32
	case reflect.Float64:
		return types.KindF64
	}
	return types.KindRef
}

func typeOf(kind types.Kind) types.Type {
	return map[types.Kind]types.Type{
		types.KindI1: types.TypeI1(), types.KindI32: types.TypeI32(), types.KindI64: types.TypeI64(),
		types.KindF32: types.TypeF32(), types.KindF64: types.TypeF64(), types.KindRef: types.TypeString(),
	}[kind]
}

// wordOf is the raw word of the scalar v, zero for a string.
func wordOf(v reflect.Value) uint64 {
	switch v.Kind() {
	case reflect.Int32:
		return uint64(uint32(v.Int()))
	case reflect.Int64:
		return uint64(v.Int())
	case reflect.Uint32, reflect.Uint64:
		return v.Uint()
	case reflect.Float32:
		return uint64(math.Float32bits(float32(v.Float())))
	case reflect.Float64:
		return math.Float64bits(v.Float())
	}
	return 0
}

// valueOf is the value of the Go type typ whose raw word is word.
func valueOf(typ reflect.Type, word uint64) reflect.Value {
	switch typ.Kind() {
	case reflect.Bool:
		return reflect.ValueOf(word != 0)
	case reflect.Float32:
		return reflect.ValueOf(math.Float32frombits(uint32(word)))
	case reflect.Float64:
		return reflect.ValueOf(types.BoxF64(math.Float64frombits(word)).F64())
	}
	return reflect.ValueOf(word).Convert(typ)
}

func TestNew(t *testing.T) {
	testenv.MustHaveArch(t, "amd64")
	// The second function keeps nothing of the first, which trapped, divided
	// in fixed registers and named labels of its own.
	m := amd64.New()
	first := function(t, []types.Type{types.TypeI32(), types.TypeI32()}, types.TypeI32(), nil, func(b *instr.Builder) {
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_DIV_S).Emit(instr.RETURN)
	})
	lower(t, m, transform.Module{}, 1, first)
	second := function(t, []types.Type{types.TypeI32()}, types.TypeI32(), nil, func(b *instr.Builder) {
		other := b.Label()
		b.Emit(instr.LOCAL_GET, 0).BrIf(other)
		b.Emit(instr.I32_CONST, 1).Emit(instr.RETURN)
		b.Bind(other).Emit(instr.I32_CONST, 2).Emit(instr.RETURN)
	})
	code := lower(t, m, transform.Module{}, 1, second)
	ctx := enter(t, []types.Boxed{types.BoxI32(0)})

	require.False(t, jit.Enter(code.entry, ctx))
	require.Equal(t, types.BoxI32(1), types.BoxWord(types.KindI32, ctx.Results[0]))
}

func TestMachine_Branch(t *testing.T) {
	testenv.MustHaveArch(t, "amd64")
	fn := function(t, []types.Type{types.TypeI32()}, types.TypeI32(), nil, func(b *instr.Builder) {
		zero, one, other := b.Label(), b.Label(), b.Label()
		b.Emit(instr.LOCAL_GET, 0).BrTable(other, zero, one)
		b.Bind(zero).Emit(instr.I32_CONST, 10).Emit(instr.RETURN)
		b.Bind(one).Emit(instr.I32_CONST, 11).Emit(instr.RETURN)
		b.Bind(other).Emit(instr.I32_CONST, 12).Emit(instr.RETURN)
	})
	code := lower(t, amd64.New(), transform.Module{}, 1, fn)

	for _, tt := range []struct{ index, want int32 }{{0, 10}, {1, 11}, {2, 12}, {-1, 12}, {math.MinInt32, 12}} {
		t.Run(fmt.Sprint(tt.index), func(t *testing.T) {
			ctx := enter(t, []types.Boxed{types.BoxI32(tt.index)})
			require.False(t, jit.Enter(code.entry, ctx))
			require.Equal(t, types.BoxI32(tt.want), types.BoxWord(types.KindI32, ctx.Results[0]))
		})
	}
}

func TestMachine_Return(t *testing.T) {
	testenv.MustHaveArch(t, "amd64")

	t.Run("boxes more results than registers carry into the frame's first slots", func(t *testing.T) {
		fn := function(t, nil, types.TypeI32(), nil, func(b *instr.Builder) {
			b.Emit(instr.I64_CONST, 7).Emit(instr.F32_CONST, uint64(math.Float32bits(-2))).Emit(instr.F64_CONST, uint64(types.BoxedNaN)).Emit(instr.RETURN)
		})
		fn.Typ.Returns = []types.Type{types.TypeI64(), types.TypeF32(), types.TypeF64()}
		code := lower(t, amd64.New(), transform.Module{}, 1, fn)
		stack := make([]types.Boxed, 8)

		require.False(t, jit.Enter(code.entry, enter(t, stack)))
		require.Equal(t, []types.Boxed{types.BoxI64(7), types.BoxF32(-2), types.BoxedNaN}, stack[:3])
	})

	t.Run("releases and clears the references its slots hold", func(t *testing.T) {
		fn := function(t, []types.Type{types.TypeString()}, types.TypeI32(), nil, func(b *instr.Builder) {
			b.Emit(instr.I32_CONST, 1).Emit(instr.RETURN)
		})
		code := lower(t, amd64.New(), transform.Module{}, 1, fn)
		rc, stack := []int{0, 2}, []types.Boxed{types.BoxRef(1)}
		ctx := enter(t, stack)
		ctx.RC = address(t, rc)

		require.False(t, jit.Enter(code.entry, ctx))
		require.Equal(t, []int{0, 1}, rc)
		require.Zero(t, stack[0])
	})
}

func TestMachine_Budget(t *testing.T) {
	testenv.MustHaveArch(t, "amd64")
	// The sum of 0 to n-1 leaves at the loop's safepoint each time the budget
	// is spent, and goes on once it is refilled.
	fn := function(t, []types.Type{types.TypeI32()}, types.TypeI32(), []types.Type{types.TypeI32(), types.TypeI32()}, func(b *instr.Builder) {
		loop, done := b.Label(), b.Label()
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		b.Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 2).Emit(instr.RETURN)
	})
	code := lower(t, amd64.New(), transform.Module{}, 1, fn)
	ctx := enter(t, []types.Boxed{types.BoxI32(10), 0, 0})
	ctx.Budget = 3

	safepoints := 0
	for exited := jit.Enter(code.entry, ctx); exited; exited = jit.Resume(ctx) {
		require.Equal(t, jit.ExitSafepoint, code.exits[ctx.Exit()].Kind)
		safepoints++
		ctx.Budget = 3
	}
	require.Equal(t, types.BoxI32(45), types.BoxWord(types.KindI32, ctx.Results[0]))
	require.Equal(t, 3, safepoints)
}

func TestMachine_Prologue(t *testing.T) {
	testenv.MustHaveArch(t, "amd64")
	// Every local starts at the zero of its type, whatever its slot held.
	locals := []types.Type{types.TypeI32(), types.TypeF64(), types.TypeString(), types.TypeI64(), types.TypeF32()}
	fn := function(t, nil, types.TypeI32(), locals, func(b *instr.Builder) {
		for i := range locals {
			b.Emit(instr.LOCAL_GET, uint64(i))
		}
		b.Emit(instr.RETURN)
	})
	fn.Typ.Returns = locals
	code := lower(t, amd64.New(), transform.Module{}, 1, fn)
	stack := make([]types.Boxed, 16)
	for i := range stack {
		stack[i] = types.BoxI32(-1)
	}

	require.False(t, jit.Enter(code.entry, enter(t, stack)))
	require.Equal(t, []types.Boxed{types.BoxI32(0), types.BoxF64(0), types.BoxedNull, types.BoxI64(0), types.BoxF32(0)}, stack[:len(locals)])
}

func TestMachine_Epilogue(t *testing.T) {
	testenv.MustHaveArch(t, "amd64")
	// fib calls itself twice with a value live across the second call.
	fib := function(t, []types.Type{types.TypeI32()}, types.TypeI32(), nil, func(b *instr.Builder) {
		small := b.Label()
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 2).Emit(instr.I32_LT_S).BrIf(small)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 2).Emit(instr.I32_SUB).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		b.Emit(instr.I32_ADD).Emit(instr.RETURN)
		b.Bind(small).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
	})
	module := transform.Module{Constants: []types.Boxed{types.BoxRef(2)}, Objects: transform.Objects{2: {Function: fib}}}

	t.Run("pops the record and the frame of every activation", func(t *testing.T) {
		code := lower(t, amd64.New(), module, 2, fib)
		rc := []int{0, 0, 1}
		stack := make([]types.Boxed, 64)
		stack[0] = types.BoxI32(20)
		ctx := enter(t, stack)
		ctx.RC, ctx.Budget = address(t, rc), 1<<20

		require.False(t, jit.Enter(code.entry, ctx))
		require.Equal(t, types.BoxI32(6765), types.BoxWord(types.KindI32, ctx.Results[0]))
		require.Zero(t, ctx.Level())
		require.Equal(t, []int{0, 0, 1}, rc)
	})

	t.Run("returns to the address its record names, above its caller's spill base", func(t *testing.T) {
		// Compiled at another address, fib calls itself through the natives
		// table, until a third record does not fit.
		code := lower(t, amd64.New(), module, 0, fib)
		stack := make([]types.Boxed, 64)
		stack[0] = types.BoxI32(10)
		ctx := enter(t, stack)
		ctx.Natives = address(t, []uintptr{0, 0, code.start})
		ctx.RC = address(t, []int{0, 0, 1})
		ctx.SetEdge(2)

		require.True(t, jit.Enter(code.entry, ctx))
		require.Equal(t, jit.ExitCall, code.exits[ctx.Exit()].Kind)
		require.Equal(t, 2, ctx.Level())
		outer, inner := ctx.Records[0], ctx.Records[1]
		require.Greater(t, inner.PC, code.start)
		require.Less(t, inner.PC, code.end)
		require.Less(t, inner.SP, outer.SP)
		require.Equal(t, uint64(inner.PC), ctx.Word(inner.SP-8))
		require.Equal(t, outer.FB+unsafe.Sizeof(stack[0]), inner.FB)
	})
}

func TestMachine_Enter(t *testing.T) {
	testenv.MustHaveArch(t, "amd64")
	for _, tt := range []struct {
		name string
		typ  types.Type
		word types.Boxed
	}{
		{"i1", types.TypeI1(), types.BoxI1(true)},
		{"i8", types.TypeI8(), types.BoxI8(-1)},
		{"i32", types.TypeI32(), types.BoxI32(math.MinInt32)},
		{"i64", types.TypeI64(), types.BoxI64(-1 << 48)},
		{"f32", types.TypeF32(), types.BoxF32(-1.5)},
		{"f64", types.TypeF64(), types.BoxF64(math.Inf(-1))},
		{"ref", types.TypeString(), types.BoxRef(1)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// Both arguments travel in registers, and both results, swapped.
			fn := function(t, []types.Type{tt.typ, types.TypeI32()}, tt.typ, nil, func(b *instr.Builder) {
				b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
			})
			fn.Typ.Returns = []types.Type{types.TypeI32(), tt.typ}
			code := lower(t, amd64.New(), transform.Module{}, 1, fn)
			ctx := enter(t, []types.Boxed{tt.word, types.BoxI32(9)})
			ctx.RC = address(t, []int{0, 2})

			require.False(t, jit.Enter(code.entry, ctx))
			require.Equal(t, types.BoxI32(9), types.BoxWord(types.KindI32, ctx.Results[0]))
			require.Equal(t, tt.word, types.BoxWord(tt.word.Kind(), ctx.Results[1]))
		})
	}
}

func TestMachine_Exit(t *testing.T) {
	testenv.MustHaveArch(t, "amd64")

	t.Run("goes on with the reference Go makes of a wide i64", func(t *testing.T) {
		fn := function(t, nil, types.TypeI32(), []types.Type{types.TypeI64()}, func(b *instr.Builder) {
			b.Emit(instr.I64_CONST, 1<<50).Emit(instr.LOCAL_SET, 0)
			b.Emit(instr.I32_CONST, 1).Emit(instr.RETURN)
		})
		code := lower(t, amd64.New(), transform.Module{}, 1, fn)
		rc, stack := []int{0, 3}, make([]types.Boxed, 4)
		ctx := enter(t, stack)
		ctx.RC = address(t, rc)

		require.True(t, jit.Enter(code.entry, ctx))
		require.Equal(t, jit.ExitBox, code.exits[ctx.Exit()].Kind)
		require.Equal(t, uint64(1<<50), ctx.Results[0])
		ctx.Results[0] = uint64(types.BoxRef(1))
		require.False(t, jit.Resume(ctx))
		require.Equal(t, []int{0, 2}, rc)
	})

	t.Run("buffers the last release while there is room, else hands the reference over", func(t *testing.T) {
		fn := function(t, []types.Type{types.TypeString()}, types.TypeI32(), nil, func(b *instr.Builder) {
			b.Emit(instr.I32_CONST, 1).Emit(instr.RETURN)
		})
		code := lower(t, amd64.New(), transform.Module{}, 1, fn)
		stack := []types.Boxed{types.BoxRef(1)}
		ctx := enter(t, stack)
		ctx.RC = address(t, []int{0, 1})
		ctx.Free = 1

		require.False(t, jit.Enter(code.entry, ctx))
		require.Zero(t, ctx.Free)
		require.Equal(t, uint64(types.BoxRef(1)), ctx.Released[0])

		stack[0] = types.BoxRef(1)
		require.True(t, jit.Enter(code.entry, ctx))
		require.Equal(t, jit.ExitRelease, code.exits[ctx.Exit()].Kind)
		require.Equal(t, uint64(types.BoxRef(1)), ctx.Results[0])
		require.False(t, jit.Resume(ctx))
	})
}

func TestMachine_Spill(t *testing.T) {
	a := asm.New(target.New())
	w := asm.NewVReg(1, asm.RegTypeInt, asm.Width32)
	(&amd64.Machine{Assembler: a}).Spill(w, 2)
	require.Equal(t, []asm.Instruction{target.New().Spill(w, 2)}, a.Rows())
}

func TestMachine_Results(t *testing.T) {
	a := asm.New(target.New())
	w, d := asm.NewVReg(1, asm.RegTypeInt, asm.Width32), asm.NewVReg(2, asm.RegTypeFloat, asm.Width64)
	(&amd64.Machine{Assembler: a}).Results([]asm.VReg{w, d})
	require.Equal(t, []asm.Instruction{
		target.MOV(w, asm.Mem{Base: amd64.Ctx, Offset: int64(jit.OffsetResults)}),
		target.MOVF(d, asm.Mem{Base: amd64.Ctx, Offset: int64(jit.OffsetResults) + 8}),
	}, a.Rows())
}

func TestMachine_Arch(t *testing.T) {
	require.Equal(t, target.New(), amd64.New().Arch())
}

func TestMachine_Reserve(t *testing.T) {
	require.Equal(t, []asm.PReg{amd64.Ctx, target.R13}, amd64.New().Reserve())
}

func TestMachine_Move(t *testing.T) {
	a := asm.New(target.New())
	m := &amd64.Machine{Assembler: a}
	w1, w2 := asm.NewVReg(1, asm.RegTypeInt, asm.Width32), asm.NewVReg(2, asm.RegTypeInt, asm.Width32)
	d1, d2 := asm.NewVReg(3, asm.RegTypeFloat, asm.Width64), asm.NewVReg(4, asm.RegTypeFloat, asm.Width64)
	m.Move(w1, w2)
	m.Move(d1, d2)
	require.Equal(t, []asm.Instruction{target.MOV(w1, w2), target.MOVF(d1, d2)}, a.Rows())
}

func TestMachine_Const(t *testing.T) {
	testenv.MustHaveArch(t, "amd64")
	for _, tt := range []struct {
		name string
		op   instr.Opcode
		kind types.Kind
		word uint64
	}{
		{"i32 of a set sign", instr.I32_CONST, types.KindI32, math.MaxUint32},
		{"i64 of 32 bits", instr.I64_CONST, types.KindI64, math.MaxUint32},
		{"i64 a sign extends", instr.I64_CONST, types.KindI64, math.MaxUint64},
		{"i64 of 64 bits", instr.I64_CONST, types.KindI64, 0xCBF29CE484222325},
		{"f32", instr.F32_CONST, types.KindF32, uint64(math.Float32bits(1.5))},
		{"f64", instr.F64_CONST, types.KindF64, math.Float64bits(-math.Pi)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fn := function(t, nil, typeOf(tt.kind), nil, func(b *instr.Builder) {
				b.Emit(tt.op, tt.word).Emit(instr.RETURN)
			})
			code := lower(t, amd64.New(), transform.Module{}, 1, fn)
			ctx := enter(t, make([]types.Boxed, 2))
			require.False(t, jit.Enter(code.entry, ctx))
			require.Equal(t, tt.word, ctx.Results[0])
		})
	}
}

// TestMachine_Lower runs each opcode over every pair of the edge values of its
// operands, held in registers, as an immediate of either side, and among more
// live values than there are registers, and a condition as a branch too. want
// is the operation in Go; it panics where the operation traps. Native code takes
// no other exit: an operation the interpreter performs fails its case.
func TestMachine_Lower(t *testing.T) {
	testenv.MustHaveArch(t, "amd64")
	zero := func(trap bool) {
		if trap {
			panic("divide by zero")
		}
	}
	for _, tt := range []struct {
		op   instr.Opcode
		want any
	}{
		{instr.I32_ADD, func(x, y int32) int32 { return x + y }},
		{instr.I32_SUB, func(x, y int32) int32 { return x - y }},
		{instr.I32_MUL, func(x, y int32) int32 { return x * y }},
		{instr.I32_DIV_S, func(x, y int32) int32 { return x / y }},
		{instr.I32_DIV_U, func(x, y uint32) uint32 { return x / y }},
		{instr.I32_REM_S, func(x, y int32) int32 { return x % y }},
		{instr.I32_REM_U, func(x, y uint32) uint32 { return x % y }},
		{instr.I32_AND, func(x, y int32) int32 { return x & y }},
		{instr.I32_OR, func(x, y int32) int32 { return x | y }},
		{instr.I32_XOR, func(x, y int32) int32 { return x ^ y }},
		{instr.I32_SHL, func(x, y int32) int32 { return x << (y & 31) }},
		{instr.I32_SHR_S, func(x, y int32) int32 { return x >> (y & 31) }},
		{instr.I32_SHR_U, func(x, y uint32) uint32 { return x >> (y & 31) }},
		{instr.I32_ROTL, func(x, y uint32) uint32 { return bits.RotateLeft32(x, int(y&31)) }},
		{instr.I32_ROTR, func(x, y uint32) uint32 { return bits.RotateLeft32(x, -int(y&31)) }},
		{instr.I32_CLZ, func(x uint32) int32 { return int32(bits.LeadingZeros32(x)) }},
		{instr.I32_CTZ, func(x uint32) int32 { return int32(bits.TrailingZeros32(x)) }},
		{instr.I32_POPCNT, func(x uint32) int32 { return int32(bits.OnesCount32(x)) }},
		{instr.I32_EXTEND8_S, func(x int32) int32 { return int32(int8(x)) }},
		{instr.I32_EXTEND16_S, func(x int32) int32 { return int32(int16(x)) }},
		{instr.I32_ADD_OVF_S, func(x, y int32) (int32, bool) { return x + y, int64(x)+int64(y) != int64(x+y) }},
		{instr.I32_ADD_OVF_U, func(x, y uint32) (uint32, bool) { return x + y, uint64(x)+uint64(y) != uint64(x+y) }},
		{instr.I32_SUB_OVF_S, func(x, y int32) (int32, bool) { return x - y, int64(x)-int64(y) != int64(x-y) }},
		{instr.I32_SUB_OVF_U, func(x, y uint32) (uint32, bool) { return x - y, x < y }},
		{instr.I32_MUL_OVF_S, func(x, y int32) (int32, bool) { return x * y, int64(x)*int64(y) != int64(x*y) }},
		{instr.I32_MUL_OVF_U, func(x, y uint32) (uint32, bool) { return x * y, uint64(x)*uint64(y) != uint64(x*y) }},
		{instr.I32_EQZ, func(x int32) bool { return x == 0 }},
		{instr.I32_EQ, func(x, y int32) bool { return x == y }},
		{instr.I32_NE, func(x, y int32) bool { return x != y }},
		{instr.I32_LT_S, func(x, y int32) bool { return x < y }},
		{instr.I32_LT_U, func(x, y uint32) bool { return x < y }},
		{instr.I32_GT_S, func(x, y int32) bool { return x > y }},
		{instr.I32_GT_U, func(x, y uint32) bool { return x > y }},
		{instr.I32_LE_S, func(x, y int32) bool { return x <= y }},
		{instr.I32_LE_U, func(x, y uint32) bool { return x <= y }},
		{instr.I32_GE_S, func(x, y int32) bool { return x >= y }},
		{instr.I32_GE_U, func(x, y uint32) bool { return x >= y }},
		{instr.I32_TO_I64_S, func(x int32) int64 { return int64(x) }},
		{instr.I32_TO_I64_U, func(x uint32) uint64 { return uint64(x) }},
		{instr.I32_TO_F32_S, func(x int32) float32 { return float32(x) }},
		{instr.I32_TO_F32_U, func(x uint32) float32 { return float32(x) }},
		{instr.I32_TO_F64_S, func(x int32) float64 { return float64(x) }},
		{instr.I32_TO_F64_U, func(x uint32) float64 { return float64(x) }},
		{instr.I32_REINTERPRET_F32, math.Float32bits},

		{instr.I64_ADD, func(x, y int64) int64 { return x + y }},
		{instr.I64_SUB, func(x, y int64) int64 { return x - y }},
		{instr.I64_MUL, func(x, y int64) int64 { return x * y }},
		{instr.I64_DIV_S, func(x, y int64) int64 { return x / y }},
		{instr.I64_DIV_U, func(x, y uint64) uint64 { return x / y }},
		{instr.I64_REM_S, func(x, y int64) int64 { return x % y }},
		{instr.I64_REM_U, func(x, y uint64) uint64 { return x % y }},
		{instr.I64_AND, func(x, y int64) int64 { return x & y }},
		{instr.I64_OR, func(x, y int64) int64 { return x | y }},
		{instr.I64_XOR, func(x, y int64) int64 { return x ^ y }},
		{instr.I64_SHL, func(x, y int64) int64 { return x << (y & 63) }},
		{instr.I64_SHR_S, func(x, y int64) int64 { return x >> (y & 63) }},
		{instr.I64_SHR_U, func(x, y uint64) uint64 { return x >> (y & 63) }},
		{instr.I64_ROTL, func(x, y uint64) uint64 { return bits.RotateLeft64(x, int(y&63)) }},
		{instr.I64_ROTR, func(x, y uint64) uint64 { return bits.RotateLeft64(x, -int(y&63)) }},
		{instr.I64_CLZ, func(x uint64) int64 { return int64(bits.LeadingZeros64(x)) }},
		{instr.I64_CTZ, func(x uint64) int64 { return int64(bits.TrailingZeros64(x)) }},
		{instr.I64_POPCNT, func(x uint64) int64 { return int64(bits.OnesCount64(x)) }},
		{instr.I64_EXTEND8_S, func(x int64) int64 { return int64(int8(x)) }},
		{instr.I64_EXTEND16_S, func(x int64) int64 { return int64(int16(x)) }},
		{instr.I64_EXTEND32_S, func(x int64) int64 { return int64(int32(x)) }},
		{instr.I64_ADD_OVF_S, func(x, y int64) (int64, bool) { return x + y, (x^(x+y))&(y^(x+y)) < 0 }},
		{instr.I64_ADD_OVF_U, func(x, y uint64) (uint64, bool) { return x + y, x+y < x }},
		{instr.I64_SUB_OVF_S, func(x, y int64) (int64, bool) { return x - y, (x^y)&(x^(x-y)) < 0 }},
		{instr.I64_SUB_OVF_U, func(x, y uint64) (uint64, bool) { return x - y, x < y }},
		{instr.I64_MUL_OVF_S, func(x, y int64) (int64, bool) {
			return x * y, x != 0 && (x*y/x != y || x == -1 && y == math.MinInt64)
		}},
		{instr.I64_MUL_OVF_U, func(x, y uint64) (uint64, bool) {
			high, low := bits.Mul64(x, y)
			return low, high != 0
		}},
		{instr.I64_EQZ, func(x int64) bool { return x == 0 }},
		{instr.I64_EQ, func(x, y int64) bool { return x == y }},
		{instr.I64_NE, func(x, y int64) bool { return x != y }},
		{instr.I64_LT_S, func(x, y int64) bool { return x < y }},
		{instr.I64_LT_U, func(x, y uint64) bool { return x < y }},
		{instr.I64_GT_S, func(x, y int64) bool { return x > y }},
		{instr.I64_GT_U, func(x, y uint64) bool { return x > y }},
		{instr.I64_LE_S, func(x, y int64) bool { return x <= y }},
		{instr.I64_LE_U, func(x, y uint64) bool { return x <= y }},
		{instr.I64_GE_S, func(x, y int64) bool { return x >= y }},
		{instr.I64_GE_U, func(x, y uint64) bool { return x >= y }},
		{instr.I64_TO_I32, func(x int64) int32 { return int32(x) }},
		{instr.I64_TO_F32_S, func(x int64) float32 { return float32(x) }},
		{instr.I64_TO_F32_U, func(x uint64) float32 { return float32(x) }},
		{instr.I64_TO_F64_S, func(x int64) float64 { return float64(x) }},
		{instr.I64_TO_F64_U, func(x uint64) float64 { return float64(x) }},
		{instr.I64_REINTERPRET_F64, math.Float64bits},

		{instr.F32_ADD, func(x, y float32) float32 { return x + y }},
		{instr.F32_SUB, func(x, y float32) float32 { return x - y }},
		{instr.F32_MUL, func(x, y float32) float32 { return x * y }},
		{instr.F32_DIV, func(x, y float32) float32 { zero(y == 0); return x / y }},
		{instr.F32_ABS, func(x float32) float32 { return float32(math.Abs(float64(x))) }},
		{instr.F32_NEG, func(x float32) float32 { return -x }},
		{instr.F32_SQRT, func(x float32) float32 { return float32(math.Sqrt(float64(x))) }},
		{instr.F32_CEIL, func(x float32) float32 { return float32(math.Ceil(float64(x))) }},
		{instr.F32_FLOOR, func(x float32) float32 { return float32(math.Floor(float64(x))) }},
		{instr.F32_TRUNC, func(x float32) float32 { return float32(math.Trunc(float64(x))) }},
		{instr.F32_NEAREST, func(x float32) float32 { return float32(math.RoundToEven(float64(x))) }},
		{instr.F32_MIN, func(x, y float32) float32 { return min(x, y) }},
		{instr.F32_MAX, func(x, y float32) float32 { return max(x, y) }},
		{instr.F32_COPYSIGN, func(x, y float32) float32 { return float32(math.Copysign(float64(x), float64(y))) }},
		{instr.F32_EQ, func(x, y float32) bool { return x == y }},
		{instr.F32_NE, func(x, y float32) bool { return x != y }},
		{instr.F32_LT, func(x, y float32) bool { return x < y }},
		{instr.F32_GT, func(x, y float32) bool { return x > y }},
		{instr.F32_LE, func(x, y float32) bool { return x <= y }},
		{instr.F32_GE, func(x, y float32) bool { return x >= y }},
		{instr.F32_TO_I32_S, func(x float32) int32 { return int32(saturate(float64(x), math.MinInt32, math.MaxInt32).Int64()) }},
		{instr.F32_TO_I32_U, func(x float32) uint32 { return uint32(saturate(float64(x), 0, math.MaxUint32).Uint64()) }},
		{instr.F32_TO_I64_S, func(x float32) int64 { return saturate(float64(x), math.MinInt64, math.MaxInt64).Int64() }},
		{instr.F32_TO_I64_U, func(x float32) uint64 { return saturate(float64(x), 0, math.MaxUint64).Uint64() }},
		{instr.F32_TO_F64, func(x float32) float64 { return float64(x) }},
		{instr.F32_REINTERPRET_I32, math.Float32frombits},

		{instr.F64_ADD, func(x, y float64) float64 { return x + y }},
		{instr.F64_SUB, func(x, y float64) float64 { return x - y }},
		{instr.F64_MUL, func(x, y float64) float64 { return x * y }},
		{instr.F64_DIV, func(x, y float64) float64 { zero(y == 0); return x / y }},
		{instr.F64_ABS, math.Abs},
		{instr.F64_NEG, func(x float64) float64 { return -x }},
		{instr.F64_SQRT, math.Sqrt},
		{instr.F64_CEIL, math.Ceil},
		{instr.F64_FLOOR, math.Floor},
		{instr.F64_TRUNC, math.Trunc},
		{instr.F64_NEAREST, math.RoundToEven},
		{instr.F64_MIN, math.Min},
		{instr.F64_MAX, math.Max},
		{instr.F64_COPYSIGN, math.Copysign},
		{instr.F64_EQ, func(x, y float64) bool { return x == y }},
		{instr.F64_NE, func(x, y float64) bool { return x != y }},
		{instr.F64_LT, func(x, y float64) bool { return x < y }},
		{instr.F64_GT, func(x, y float64) bool { return x > y }},
		{instr.F64_LE, func(x, y float64) bool { return x <= y }},
		{instr.F64_GE, func(x, y float64) bool { return x >= y }},
		{instr.F64_TO_I32_S, func(x float64) int32 { return int32(saturate(x, math.MinInt32, math.MaxInt32).Int64()) }},
		{instr.F64_TO_I32_U, func(x float64) uint32 { return uint32(saturate(x, 0, math.MaxUint32).Uint64()) }},
		{instr.F64_TO_I64_S, func(x float64) int64 { return saturate(x, math.MinInt64, math.MaxInt64).Int64() }},
		{instr.F64_TO_I64_U, func(x float64) uint64 { return saturate(x, 0, math.MaxUint64).Uint64() }},
		{instr.F64_TO_F32, func(x float64) float32 { return float32(x) }},
		{instr.F64_REINTERPRET_I64, func(x uint64) float64 { return types.BoxF64(math.Float64frombits(x)).F64() }},

		{instr.STRING_LEN, func(x string) int32 { return int32(len(x)) }},
		{instr.STRING_EQ, func(x, y string) bool { return x == y }},
		{instr.STRING_NE, func(x, y string) bool { return x != y }},
		{instr.STRING_LT, func(x, y string) bool { return x < y }},
		{instr.STRING_GT, func(x, y string) bool { return x > y }},
		{instr.STRING_LE, func(x, y string) bool { return x <= y }},
		{instr.STRING_GE, func(x, y string) bool { return x >= y }},
	} {
		t.Run(instr.TypeOf(tt.op).Mnemonic, func(t *testing.T) {
			requireOpcode(t, tt.op, reflect.ValueOf(tt.want))
		})
	}
}

// requireOpcode requires op, in each form its operands and its result can take,
// to yield what want does, and to trap where want panics.
func requireOpcode(t *testing.T, op instr.Opcode, want reflect.Value) {
	t.Helper()
	sig := want.Type()
	for _, f := range forms(op, sig) {
		code := lower(t, amd64.New(), transform.Module{}, 1, perform(t, sig, f))
		stack := make([]types.Boxed, 64)
		ctx := enter(t, stack)
		for _, args := range operands(sig, f) {
			results, trapped := call(t, code, ctx, stack, sig, args)
			expected, panicked := try(want, args)

			require.Equal(t, panicked, trapped, "%s of %v", f.name, args)
			for i := range expected {
				require.True(t, identical(expected[i].Interface(), results[i].Interface()), "%s of %v: want %v, got %v", f.name, args, expected[i], results[i])
			}
		}
	}
}

// perform is the guest function of f. It has at most two operands in its first
// parameters, pad in the third, and a sum and a flag for locals: three
// parameters travel through the frame, where an i64 may be a heap cell.
func perform(t *testing.T, sig reflect.Type, f form) *types.Function {
	t.Helper()
	params := []types.Type{types.TypeI32(), types.TypeI32(), types.TypeI32()}
	for i := range sig.NumIn() {
		params[i] = typeOf(kindOf(sig.In(i)))
	}
	fn := function(t, params, types.TypeI32(), []types.Type{types.TypeI32(), types.TypeI1()}, func(b *instr.Builder) {
		f.emit(b, func() {
			for i := range sig.NumIn() {
				if i != f.constant {
					b.Emit(instr.LOCAL_GET, uint64(i))
					continue
				}
				op := map[types.Kind]instr.Opcode{types.KindI32: instr.I32_CONST, types.KindI64: instr.I64_CONST, types.KindF32: instr.F32_CONST, types.KindF64: instr.F64_CONST}
				b.Emit(op[kindOf(sig.In(i))], wordOf(reflect.ValueOf(f.word)))
			}
		})
	})
	fn.Typ.Returns = nil
	for i := range sig.NumOut() {
		fn.Typ.Returns = append(fn.Typ.Returns, typeOf(kindOf(sig.Out(i))))
	}
	return fn
}

// call enters code over args, and returns its results, or that it trapped. It
// fails the test at any other exit.
func call(t *testing.T, code native, ctx *jit.Context, stack []types.Boxed, sig reflect.Type, args []reflect.Value) (results []reflect.Value, trapped bool) {
	t.Helper()
	heap, rc := make([]types.Value, 1+len(args)), make([]int, 1+len(args))
	stack[1], stack[2], stack[3], stack[4] = 0, types.BoxI32(pad), 0, 0
	for i, arg := range args {
		kind := kindOf(arg.Type())
		stack[i], rc[1+i] = types.BoxRef(1+i), 2
		switch n := wordOf(arg); {
		case arg.Kind() == reflect.String:
			heap[1+i] = types.String(arg.String())
		case kind == types.KindI64 && types.BoxI64(int64(n)).I64() != int64(n):
			heap[1+i] = types.I64(n)
		default:
			stack[i] = types.BoxWord(kind, n)
		}
	}
	ctx.Heap, ctx.RC, ctx.Budget = uintptr(unsafe.Pointer(&heap[0])), uintptr(unsafe.Pointer(&rc[0])), 1000
	exited := jit.Enter(code.entry, ctx)
	runtime.KeepAlive(heap)
	runtime.KeepAlive(rc)
	if exited {
		exit := code.exits[ctx.Exit()]
		require.Equal(t, jit.ExitDeopt, exit.Kind, "%v", args)
		require.Equal(t, jit.ClassTrap, exit.Class, "%v", args)
		ctx.Abandon()
		ctx.SetLevel(0)
		return nil, true
	}
	for i := range sig.NumOut() {
		results = append(results, valueOf(sig.Out(i), ctx.Results[i]))
	}
	return results, false
}

func function(t *testing.T, params []types.Type, result types.Type, locals []types.Type, emit func(*instr.Builder)) *types.Function {
	t.Helper()
	b := instr.NewBuilder()
	emit(b)
	code, err := b.Assemble()
	require.NoError(t, err)
	return &types.Function{Typ: &types.FunctionType{Params: params, Returns: []types.Type{result}}, Locals: locals, Code: instr.Marshal(code)}
}

// lower builds fn, the function of module at address, with m and publishes it.
func lower(t *testing.T, m compile.Machine, module transform.Module, address int, fn *types.Function) native {
	t.Helper()
	f, _, err := transform.Translate(module, nil, max(address, 1), fn, 0)
	require.NoError(t, err)
	assembly, err := compile.Lower(pass.NewManager(), f, compile.Unit{Function: fn, Module: module, Address: address}, m)
	require.NoError(t, err)
	buffer, err := asm.NewBuffer(target.New(), assembly.Bytes)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, buffer.Free()) })
	start := buffer.Address()
	return native{entry: start + uintptr(assembly.Start), start: start, end: start + uintptr(len(assembly.Bytes)), exits: assembly.Exits}
}

// enter is a context whose next activation has its frame at stack[0].
func enter(t *testing.T, stack []types.Boxed) *jit.Context {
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
func address[T any](t *testing.T, s []T) uintptr {
	t.Cleanup(func() { runtime.KeepAlive(s) })
	return uintptr(unsafe.Pointer(&s[0]))
}
