package abi

import "unsafe"

// Register counts of Go's arm64 ABIInternal: R0-R15 and F0-F15.
const (
	ints   = 16
	floats = 16
)

// Call calls the Go func value whose word is fn with r's parameters and leaves
// its results in r. The func's type must be one Assign accepts. A panic in the
// func propagates to Call's caller. Call is never deferred.
//
//go:noescape
func Call(fn unsafe.Pointer, r *Regs)
