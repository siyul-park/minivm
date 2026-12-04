package jit

import (
	"fmt"
	"unsafe"

	"github.com/siyul-park/minivm/internal/asm"
)

// State is the native machine state shared with Go. Native code reaches it
// through the pinned register and exits through OffsetStub, or OffsetInts
// when it holds no float value. It must lead the
// Context. Its native stack is noscan; native code stores no Go pointers
// there. The trampoline keeps what it needs of Go's stack in link. The exit
// stub saves the exiting activation's registers on its native stack, below its
// stack pointer; nsp addresses them while the activation is suspended.
type State struct {
	stub, ints uintptr
	stack      []uint64

	link     [3]uintptr
	nsp, top unsafe.Pointer
	// base is the native stack pointer the latest Enter started from: below
	// any activation still suspended when it ran.
	base   unsafe.Pointer
	exited uint64
}

// regfile is the bytes the exit stub saves below an exiting activation's stack
// pointer: X*n* at 8·*n*, D*n* at 256 + 8·*n*, the resume address in X30's
// slot. The trampoline reads it as $const_regfile. The ints stub leaves the
// D*n* cells unwritten: the code that takes it holds no float value, and
// resuming loads them back into registers it never reads.
const regfile = 512

// PC reports where the last exit left: the exit stub's return address, which
// lies in the exiting activation's code. It panics when no activation is
// suspended.
func (s *State) PC() uintptr {
	return uintptr(*s.cell(asm.NewPReg(30, asm.RegTypeInt, asm.Width64)))
}

// Exited reports whether native code left the state suspended.
func (s *State) Exited() bool {
	return s.exited != 0
}

// Abandon discards the activations the latest Enter started, so the next
// Enter runs from where that one did: the stack's top, or below an
// activation suspended before it, which stays intact.
func (s *State) Abandon() {
	s.nsp = s.base
	s.exited = 0
}

// Reg reports the saved value of r. r must be saved by the exit protocol and
// an activation suspended.
func (s *State) Reg(r asm.PReg) uint64 {
	return *s.cell(r)
}

// SetReg stores v in the saved register file for r. r must be saved by the
// exit protocol and an activation suspended.
func (s *State) SetReg(r asm.PReg, v uint64) {
	*s.cell(r) = v
}

// Slot reads spill slot n of the suspended native activation.
func (s *State) Slot(n int) uint64 {
	if n < 0 {
		panic("jit: invalid spill slot")
	}
	return *(*uint64)(unsafe.Add(s.nsp, regfile+n*8))
}

// Word reads the native stack word at addr, an address a native activation
// recorded, such as its stack pointer plus a spill slot's offset.
func (s *State) Word(addr uintptr) uint64 {
	offset := addr - uintptr(unsafe.Pointer(&s.stack[0]))
	if addr < uintptr(unsafe.Pointer(&s.stack[0])) || offset%8 != 0 || offset/8 >= uintptr(len(s.stack)) {
		panic("jit: address outside the native stack")
	}
	return s.stack[offset/8]
}

// newState returns a state exiting through the trampoline's stub, with a
// 16-byte-aligned native stack top.
func newState(size int) (State, error) {
	if size <= 0 {
		return State{}, fmt.Errorf("%w: stack size %d", asm.ErrInvalidArgs, size)
	}
	stack := make([]uint64, size/8+4)
	base := unsafe.Pointer(&stack[0])
	index := len(stack) - 1
	if (uintptr(base)+uintptr(index*8))&15 != 0 {
		index--
	}
	top := unsafe.Add(base, index*8)
	exit, ints := stubs()
	return State{stub: exit, ints: ints, nsp: top, top: top, base: top, stack: stack}, nil
}

func (s *State) cell(r asm.PReg) *uint64 {
	if s.exited == 0 {
		panic("jit: no activation is suspended")
	}
	if r.ID() >= 32 {
		panic("jit: invalid register")
	}
	switch r.Type() {
	case asm.RegTypeInt:
		return (*uint64)(unsafe.Add(s.nsp, 8*int(r.ID())))
	case asm.RegTypeFloat:
		return (*uint64)(unsafe.Add(s.nsp, 256+8*int(r.ID())))
	default:
		panic("jit: invalid register type")
	}
}
