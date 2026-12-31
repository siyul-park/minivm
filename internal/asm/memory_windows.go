package asm

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

const (
	memCommit  = 0x1000
	memReserve = 0x2000
	memRelease = 0x8000

	pageReadWrite   = 0x04
	pageExecuteRead = 0x20

	// currentProcess is the pseudo handle GetCurrentProcess returns.
	currentProcess = ^uintptr(0)
)

var (
	kernel32              = syscall.NewLazyDLL("kernel32.dll")
	virtualAlloc          = kernel32.NewProc("VirtualAlloc")
	virtualProtect        = kernel32.NewProc("VirtualProtect")
	virtualFree           = kernel32.NewProc("VirtualFree")
	flushInstructionCache = kernel32.NewProc("FlushInstructionCache")
)

func mmap(size int) (Buffer, error) {
	page := os.Getpagesize()
	size = (size + page - 1) &^ (page - 1)
	addr, _, err := virtualAlloc.Call(0, uintptr(size), memReserve|memCommit, pageReadWrite)
	if addr == 0 {
		return nil, fmt.Errorf("%w: %w", ErrMmapFailed, err)
	}
	// The mapping lies outside the Go heap, so addr stays valid as an integer;
	// go vet accepts the conversion only through a pointer to it.
	return unsafe.Slice((*byte)(*(*unsafe.Pointer)(unsafe.Pointer(&addr))), size), nil
}

func (b Buffer) seal() error {
	var old uint32
	if ok, _, err := virtualProtect.Call(b.Address(), uintptr(len(b)), pageExecuteRead, uintptr(unsafe.Pointer(&old))); ok == 0 {
		return fmt.Errorf("%w: %w", ErrMprotectFailed, err)
	}
	if ok, _, err := flushInstructionCache.Call(currentProcess, b.Address(), uintptr(len(b))); ok == 0 {
		return fmt.Errorf("%w: flush instruction cache: %w", ErrMprotectFailed, err)
	}
	return nil
}

func (b Buffer) munmap() error {
	// MEM_RELEASE takes size 0 and releases the whole reservation.
	if ok, _, err := virtualFree.Call(b.Address(), 0, memRelease); ok == 0 {
		return fmt.Errorf("%w: %w", ErrMunmapFailed, err)
	}
	return nil
}
