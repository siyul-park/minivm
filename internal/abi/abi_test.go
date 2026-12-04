package abi_test

import (
	"math"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"github.com/siyul-park/minivm/internal/abi"
	"github.com/stretchr/testify/require"
)

type celsius float64

type adder struct{ base int64 }

// stackBytes is the stack a deep callee uses, past what a goroutine starts with
// and past one growth step.
const stackBytes = 1 << 20

func repeat(typ reflect.Type, n int) []reflect.Type {
	out := make([]reflect.Type, n)
	for idx := range out {
		out[idx] = typ
	}
	return out
}

// word returns the funcval word of a func value.
func word(fn any) unsafe.Pointer {
	return (*[2]unsafe.Pointer)(unsafe.Pointer(&fn))[1]
}

func put[T any](r *abi.Regs, off uintptr, v T) {
	*(*T)(unsafe.Add(unsafe.Pointer(r), off)) = v
}

func get[T any](r *abi.Regs, off uintptr) T {
	return *(*T)(unsafe.Add(unsafe.Pointer(r), off))
}

func same[T comparable](a, b T) bool { return a == b }

func (a adder) Add(x int64) int64 { return a.base + x }

//go:noinline
func deep(n int) int {
	if n == 0 {
		return 0
	}
	var pad [256]byte
	pad[n%256] = 1
	return deep(n-1) + int(pad[n%256])
}

func boom() int { panic("boom") }

func TestAssign(t *testing.T) {
	cases := []struct {
		name    string
		typ     reflect.Type
		params  []uintptr
		results []uintptr
		ok      bool
	}{
		{"ints and floats", reflect.TypeFor[func(int32, float64, int64)](), []uintptr{0, 128, 8}, []uintptr{}, true},
		{"results restart each bank", reflect.TypeFor[func(int32, float64) (float64, int64)](), []uintptr{0, 128}, []uintptr{128, 0}, true},
		{"no values", reflect.TypeFor[func()](), []uintptr{}, []uintptr{}, true},
		{"named kind", reflect.TypeFor[func(celsius) celsius](), []uintptr{128}, []uintptr{128}, true},
		{"every scalar kind", reflect.TypeFor[func(bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, uintptr, float32, float64)](),
			[]uintptr{0, 8, 16, 24, 32, 40, 48, 56, 64, 72, 80, 88, 128, 136}, []uintptr{}, true},
		{"full banks", reflect.FuncOf(slices.Concat(repeat(reflect.TypeFor[int](), 16), repeat(reflect.TypeFor[float64](), 16)), nil, false),
			slices.Concat(
				[]uintptr{0, 8, 16, 24, 32, 40, 48, 56, 64, 72, 80, 88, 96, 104, 112, 120},
				[]uintptr{128, 136, 144, 152, 160, 168, 176, 184, 192, 200, 208, 216, 224, 232, 240, 248}), []uintptr{}, true},
		{"full float results", reflect.FuncOf([]reflect.Type{reflect.TypeFor[float64]()},
			repeat(reflect.TypeFor[float64](), 16), false), []uintptr{128},
			[]uintptr{128, 136, 144, 152, 160, 168, 176, 184, 192, 200, 208, 216, 224, 232, 240, 248}, true},
		{"17 int params", reflect.FuncOf(repeat(reflect.TypeFor[int](), 17), nil, false), nil, nil, false},
		{"17 float params", reflect.FuncOf(repeat(reflect.TypeFor[float64](), 17), nil, false), nil, nil, false},
		{"17 int results", reflect.FuncOf(nil, repeat(reflect.TypeFor[int](), 17), false), nil, nil, false},
		{"17 float results", reflect.FuncOf([]reflect.Type{reflect.TypeFor[int]()},
			repeat(reflect.TypeFor[float64](), 17), false), nil, nil, false},
		{"string", reflect.TypeFor[func(string)](), nil, nil, false},
		{"slice", reflect.TypeFor[func([]int)](), nil, nil, false},
		{"pointer", reflect.TypeFor[func(*int)](), nil, nil, false},
		{"struct", reflect.TypeFor[func(struct{ a int })](), nil, nil, false},
		{"complex", reflect.TypeFor[func(complex128)](), nil, nil, false},
		{"interface", reflect.TypeFor[func(any)](), nil, nil, false},
		{"unsafe pointer", reflect.TypeFor[func(unsafe.Pointer)](), nil, nil, false},
		{"string result", reflect.TypeFor[func() string](), nil, nil, false},
		{"variadic", reflect.TypeFor[func(...int)](), nil, nil, false},
		{"non-func", reflect.TypeFor[int](), nil, nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ok := tc.ok && runtime.GOARCH == "arm64"
			params, results, got := abi.Assign(tc.typ)
			require.Equal(t, ok, got)
			if ok {
				require.Equal(t, tc.params, params)
				require.Equal(t, tc.results, results)
			} else {
				require.Nil(t, params)
				require.Nil(t, results)
			}
		})
	}
}

func TestCall(t *testing.T) {
	if runtime.GOARCH != "arm64" {
		t.Skip("register ABI is arm64 only")
	}

	t.Run("identity per kind", func(t *testing.T) {
		identity(t, int8(-1), same)
		identity(t, uint8(255), same)
		identity(t, int32(math.MinInt32), same)
		identity(t, uint64(math.MaxUint64), same)
		identity(t, true, same)
		identity(t, math.Float32frombits(0x7fc00001), func(a, b float32) bool { return math.Float32bits(a) == math.Float32bits(b) })
		identity(t, math.Copysign(0, -1), func(a, b float64) bool { return math.Float64bits(a) == math.Float64bits(b) })
		identity(t, math.Float64frombits(1), func(a, b float64) bool { return math.Float64bits(a) == math.Float64bits(b) })
	})

	t.Run("sums every register", func(t *testing.T) {
		fn := func(a0, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12, a13, a14, a15 int,
			f0, f1, f2, f3, f4, f5, f6, f7, f8, f9, f10, f11, f12, f13, f14, f15 float64) (int, float64) {
			i := a0 + a1 + a2 + a3 + a4 + a5 + a6 + a7 + a8 + a9 + a10 + a11 + a12 + a13 + a14 + a15
			f := f0 + f1 + f2 + f3 + f4 + f5 + f6 + f7 + f8 + f9 + f10 + f11 + f12 + f13 + f14 + f15
			return i, f
		}
		params, results, ok := abi.Assign(reflect.TypeOf(fn))
		require.True(t, ok)
		var r abi.Regs
		for idx := range 16 {
			put(&r, params[idx], idx+1)
			put(&r, params[16+idx], float64(idx+1)*0.5)
		}

		abi.Call(word(fn), &r)

		require.Equal(t, 136, get[int](&r, results[0]))
		require.Equal(t, 68.0, get[float64](&r, results[1]))
	})

	t.Run("closure captures a variable", func(t *testing.T) {
		captured := 40
		fn := func(x int) int { captured++; return captured + x }
		params, results, ok := abi.Assign(reflect.TypeOf(fn))
		require.True(t, ok)
		var r abi.Regs
		put(&r, params[0], 1)

		abi.Call(word(fn), &r)

		require.Equal(t, 42, get[int](&r, results[0]))
		require.Equal(t, 41, captured)
	})

	t.Run("method value", func(t *testing.T) {
		fn := adder{base: 100}.Add
		params, results, ok := abi.Assign(reflect.TypeOf(fn))
		require.True(t, ok)
		var r abi.Regs
		put(&r, params[0], int64(5))

		abi.Call(word(fn), &r)

		require.Equal(t, int64(105), get[int64](&r, results[0]))
	})

	t.Run("method from reflect", func(t *testing.T) {
		fn := reflect.ValueOf(adder{base: 100}).Method(0).Interface()
		params, results, ok := abi.Assign(reflect.TypeOf(fn))
		require.True(t, ok)
		var r abi.Regs
		put(&r, params[0], int64(5))

		abi.Call(word(fn), &r)

		require.Equal(t, int64(105), get[int64](&r, results[0]))
	})

	t.Run("reflect.MakeFunc callee", func(t *testing.T) {
		typ := reflect.TypeFor[func(int64, float64) (float64, int64)]()
		fn := reflect.MakeFunc(typ, func(args []reflect.Value) []reflect.Value {
			return []reflect.Value{reflect.ValueOf(args[1].Float() * 2), reflect.ValueOf(args[0].Int() + 1)}
		}).Interface()
		params, results, ok := abi.Assign(typ)
		require.True(t, ok)
		var r abi.Regs
		put(&r, params[0], int64(41))
		put(&r, params[1], 1.5)

		abi.Call(word(fn), &r)

		require.Equal(t, 3.0, get[float64](&r, results[0]))
		require.Equal(t, int64(42), get[int64](&r, results[1]))
	})

	t.Run("callee recovers its own panic", func(t *testing.T) {
		fn := func(x int) (out int) {
			defer func() { recover(); out = x + 1 }()
			panic("inner")
		}
		params, results, ok := abi.Assign(reflect.TypeOf(fn))
		require.True(t, ok)
		var r abi.Regs
		put(&r, params[0], 6)

		abi.Call(word(fn), &r)

		require.Equal(t, 7, get[int](&r, results[0]))
	})

	t.Run("panic propagates through the frame", func(t *testing.T) {
		var recovered any
		var names []string
		func() {
			defer func() {
				recovered = recover()
				pcs := make([]uintptr, 32)
				frames := runtime.CallersFrames(pcs[:runtime.Callers(0, pcs)])
				for {
					f, more := frames.Next()
					names = append(names, f.Function)
					if !more {
						break
					}
				}
			}()
			var r abi.Regs
			abi.Call(word(boom), &r)
		}()

		require.Equal(t, "boom", recovered)
		at := 0
		for _, want := range []string{"abi_test.boom", "abi.Call", "abi_test.TestCall"} {
			found := slices.IndexFunc(names[at:], func(name string) bool { return strings.Contains(name, want) })
			require.GreaterOrEqual(t, found, 0, "%q missing in order from %v", want, names)
			at += found + 1
		}
	})

	t.Run("stack growth in the callee", func(t *testing.T) {
		fn := func(n int) int { return deep(n) }
		params, results, ok := abi.Assign(reflect.TypeOf(fn))
		require.True(t, ok)
		var r abi.Regs
		put(&r, params[0], stackBytes/256)

		abi.Call(word(fn), &r)

		require.Equal(t, stackBytes/256, get[int](&r, results[0]))
	})

	t.Run("garbage collection in the callee", func(t *testing.T) {
		fn := func(x int) int {
			junk := make([][]byte, 0, 64)
			for range 64 {
				junk = append(junk, make([]byte, 1<<10))
			}
			runtime.GC()
			return x + len(junk)
		}
		params, results, ok := abi.Assign(reflect.TypeOf(fn))
		require.True(t, ok)
		var r abi.Regs
		put(&r, params[0], 1)

		abi.Call(word(fn), &r)

		require.Equal(t, 65, get[int](&r, results[0]))
	})

	t.Run("allocates nothing", func(t *testing.T) {
		fn := func(x int64) int64 { return x + 1 }
		w := word(fn)
		var r abi.Regs
		allocs := testing.AllocsPerRun(100, func() {
			r = abi.Regs{}
			abi.Call(w, &r)
		})
		require.Zero(t, allocs)
		runtime.KeepAlive(fn)
	})
}

func identity[T any](t *testing.T, v T, eq func(a, b T) bool) {
	t.Helper()
	fn := func(x T) T { return x }
	params, results, ok := abi.Assign(reflect.TypeOf(fn))
	require.True(t, ok)
	var r abi.Regs
	put(&r, params[0], v)

	abi.Call(word(fn), &r)

	require.True(t, eq(get[T](&r, results[0]), v), "got %v, want %v", get[T](&r, results[0]), v)
}
