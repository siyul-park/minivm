//go:build !arm64

package abi

import "unsafe"

// This host's ABI is not called, so no register is assigned.
const (
	ints   = 0
	floats = 0
)

// Call panics: this host's register ABI is not called.
func Call(fn unsafe.Pointer, r *Regs) {
	panic("abi: no register ABI on this architecture")
}
