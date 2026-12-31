//go:build !darwin && !linux && !windows

package asm

import (
	"fmt"
	"runtime"
)

func mmap(int) (Buffer, error) {
	return nil, fmt.Errorf("%w: unsupported platform %s/%s", ErrMmapFailed, runtime.GOOS, runtime.GOARCH)
}

// seal and munmap never run: mmap returns no Buffer.
func (Buffer) seal() error { return nil }

func (Buffer) munmap() error { return nil }
