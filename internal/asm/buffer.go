package asm

import (
	"errors"
	"fmt"
	"unsafe"
)

// Buffer is one block of machine code in an executable mapping of its own.
type Buffer []byte

// Stable buffer errors.
var (
	ErrMmapFailed     = errors.New("mmap failed")
	ErrMprotectFailed = errors.New("mprotect failed")
	ErrMunmapFailed   = errors.New("munmap failed")
)

// NewBuffer installs code for arch in a mapping that is then sealed
// executable.
func NewBuffer(arch Arch, code []byte) (Buffer, error) {
	if len(code) == 0 {
		return nil, fmt.Errorf("%w: empty code", ErrInvalidArgs)
	}
	b, err := mmap(len(code))
	if err != nil {
		return nil, err
	}
	copy(b, code)
	arch.Flush(b)
	if err := b.seal(); err != nil {
		return nil, errors.Join(err, b.Free())
	}
	return b, nil
}

// Address is the entry address of the code.
func (b Buffer) Address() uintptr {
	return uintptr(unsafe.Pointer(&b[0]))
}

// Free unmaps the code, which must not run any more; a second call is a no-op.
func (b *Buffer) Free() error {
	if len(*b) == 0 {
		return nil
	}
	if err := b.munmap(); err != nil {
		return err
	}
	*b = nil
	return nil
}
