//go:build darwin || linux

package asm

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

func mmap(size int) (Buffer, error) {
	page := os.Getpagesize()
	size = (size + page - 1) &^ (page - 1)
	data, err := syscall.Mmap(
		-1, 0, size,
		syscall.PROT_READ|syscall.PROT_WRITE,
		syscall.MAP_ANON|syscall.MAP_PRIVATE,
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrMmapFailed, err)
	}
	return data, nil
}

func (b Buffer) seal() error {
	_, _, errno := syscall.Syscall(
		syscall.SYS_MPROTECT,
		uintptr(unsafe.Pointer(&b[0])),
		uintptr(len(b)),
		uintptr(syscall.PROT_READ|syscall.PROT_EXEC),
	)
	if errno != 0 {
		return fmt.Errorf("%w: %w", ErrMprotectFailed, errno)
	}
	return nil
}

func (b Buffer) munmap() error {
	if err := syscall.Munmap(b); err != nil {
		return fmt.Errorf("%w: %w", ErrMunmapFailed, err)
	}
	return nil
}
