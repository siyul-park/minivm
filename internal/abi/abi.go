// Package abi calls Go functions through Go's register calling convention
// (ABIInternal) without reflection. It owns which signatures fit in registers
// and where each value lives; callers never name a register.
package abi

import (
	"reflect"
	"unsafe"
)

// Regs is one call's register file: parameters on entry, results on return.
// Nothing may write it between filling the parameters and Call, and the
// results must be read before the next Call on it. The upper bits of a value
// narrower than its register are unspecified in both directions: write and read
// each value at its own width.
type Regs struct {
	ints   [ints]uint64   // integer registers, R0.. on arm64
	floats [floats]uint64 // float registers, F0.. on arm64
}

// Assign reports where Go's register ABI places t's parameters and results:
// each one's byte offset in Regs, where its value is stored and read at its
// own width. Results are assigned from the first register of each bank again.
// ok is false unless t is a func type whose parameters and results are all
// bool, int*, uint*, uintptr, float32 or float64 and fit the register banks,
// and on hosts whose ABI this package does not call.
func Assign(t reflect.Type) (params, results []uintptr, ok bool) {
	if ints == 0 || t.Kind() != reflect.Func || t.IsVariadic() {
		return nil, nil, false
	}
	params, ok = assign(t.NumIn(), t.In)
	if !ok {
		return nil, nil, false
	}
	results, ok = assign(t.NumOut(), t.Out)
	if !ok {
		return nil, nil, false
	}
	return params, results, true
}

// assign places n values of types at(0)..at(n-1), each in the next register of
// its bank.
func assign(n int, at func(int) reflect.Type) ([]uintptr, bool) {
	offsets := make([]uintptr, n)
	var nint, nfloat uintptr
	for idx := range offsets {
		switch at(idx).Kind() {
		case reflect.Bool,
			reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
			reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
			if nint == ints {
				return nil, false
			}
			offsets[idx] = nint * unsafe.Sizeof(uint64(0))
			nint++
		case reflect.Float32, reflect.Float64:
			if nfloat == floats {
				return nil, false
			}
			offsets[idx] = unsafe.Offsetof(Regs{}.floats) + nfloat*unsafe.Sizeof(uint64(0))
			nfloat++
		default:
			return nil, false
		}
	}
	return offsets, true
}
