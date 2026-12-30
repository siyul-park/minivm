package jit

import (
	"errors"
	"fmt"
	"slices"
	"sync/atomic"

	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/types"
)

// Code is the native code of one function, in executable memory of its own.
type Code struct {
	Address int
	// IP is the bytecode offset this code is rooted at.
	IP int
	// OSR reports whether c is rooted at a loop header instead of Address's
	// own entry: never a call target, so Cache keys it by (Address, IP)
	// instead of installing it into Context.Natives.
	OSR bool
	// Deps are the profiles c was compiled from: its root's and each
	// member's. c is stale once any of them moved.
	Deps []Dep
	// Assembly is what the compiler made c from, its Bytes dropped once
	// linked.
	Assembly

	// native is the body's own address: offset 0, what natives[Address]
	// holds for a native-to-native call. entry is the Go entry stub's
	// address, native plus stub's byte offset: what Go crosses into native
	// code through (jit.Enter/interp's fresh calls and OSR entries).
	native uintptr
	entry  uintptr
	size   int
	buffer *asm.Buffer
	// invalidated is the cache epoch of c's invalidation, zero while published; set by
	// Cache under its lock before c joins the invalidated list.
	invalidated atomic.Uint64
}

// Assembly is one unit's machine code before NewCode links it: the bytes,
// the exit maps their exits index, the Go entry stub's byte offset, and the
// signature kinds Prologue was laid out with.
type Assembly struct {
	Bytes []byte
	Exits []Exit
	// CallSites are the native call sites by ascending Offset.
	CallSites []CallSite
	// Rewinds are the rewind entries a resumption enters a suspended frame
	// of the function through, one per IP, the frame's resume point: a
	// native call's or a SUSPEND's. An OSR unit has none.
	Rewinds []Rewind
	// Start is the Go entry stub's byte offset, where Code.Entry points.
	Start int
	// Restore is the Go entry's rewind stub's byte offset, where
	// Code.Restore points, zero for a function with no rewind entry.
	Restore int
	// Results is the value count a return leaves: module code's own
	// TermComplete carries it on the operand stack past the locals, since it
	// has no Typ.Returns to read it from otherwise.
	Results int
	// Registers is the function's register-convention result kinds, nil
	// when Return boxes to the frame. The Go entry stub stages them raw in
	// Context.Results for its caller to box.
	Registers []types.Kind
	// Arguments is the function's register-convention parameter kinds, nil
	// when Prologue reads only slots. A caller whose i64 argument slot holds
	// a heap ref (KindRef) must decline the code: the Go entry stub unboxes
	// an i64 parameter inline (SBFX), never through the heap.
	Arguments []types.Kind
	// Borrows reports, per parameter, whether the function borrows it
	// (transform.Borrows); nil for an OSR unit, whose stack-code-entered frame
	// owns every slot.
	Borrows []bool
	// Worth is the most work, in units, between two exits that native code of
	// its loops and callees would not do for one entry each when this code
	// rests: a pass over each loop, a return, and PriceCall for each loop and
	// each native call.
	Worth int64
}

// CallSite is one native call: Offset is its return address as a byte offset
// into the code, and Exit the id of the exit map of the caller's state after
// the call.
type CallSite struct {
	Offset int
	Exit   int
}

// Rewind is one rewind entry, which resumes a frame that bears Mark, its
// point's (compile.Point.Mark): IP is the bytecode offset such a frame
// resumes at, and Offset the entry's byte offset into the code, whose words
// there name Mark, for native code to check.
type Rewind struct {
	Mark   uint32
	IP     int
	Offset int
}

// Dep names the generation of one function's profile compiled code read.
type Dep struct {
	Address    int
	Generation uint64
}

// NewCode links code into a new Buffer for arch and returns one native code
// value with its identity, signature metadata, exits, and Go entry stub. The
// code takes a's slices; the caller must not change them.
func NewCode(arch asm.Arch, address, ip int, osr bool, a Assembly) (*Code, error) {
	if a.Start < 0 || a.Start > len(a.Bytes) || a.Restore < 0 || a.Restore > len(a.Bytes) {
		return nil, fmt.Errorf("%w: entry stub offset %d or restore stub offset %d", asm.ErrInvalidArgs, a.Start, a.Restore)
	}
	buffer, err := asm.NewBuffer(arch, len(a.Bytes))
	if err != nil {
		return nil, err
	}
	native, err := buffer.Link(a.Bytes)
	if err != nil {
		return nil, errors.Join(err, buffer.Free())
	}
	size := len(a.Bytes)
	a.Bytes = nil
	return &Code{
		Address: address, IP: ip, OSR: osr, Assembly: a,
		native: native, entry: native + uintptr(a.Start), size: size, buffer: buffer,
	}, nil
}

// Native returns c's body address, offset 0: the address a native-to-native
// call dispatches to.
func (c *Code) Native() uintptr {
	return c.native
}

// Entry returns c's Go entry stub address: where a fresh call from Go, or an
// OSR entry, crosses into native code.
func (c *Code) Entry() uintptr {
	return c.entry
}

// Restore returns c's restore stub address, where Go resumes a suspended
// body of c's function, and zero when c has none.
func (c *Code) Restore() uintptr {
	if c.Assembly.Restore == 0 {
		return 0
	}
	return c.native + uintptr(c.Assembly.Restore)
}

// CallSite returns the exit id of the native call that returns to pc, and false
// when no call of c does.
func (c *Code) CallSite(pc uintptr) (int, bool) {
	if !c.holds(pc) {
		return 0, false
	}
	offset := int(pc - c.native)
	i, ok := slices.BinarySearchFunc(c.CallSites, offset, func(s CallSite, offset int) int { return s.Offset - offset })
	if !ok {
		return 0, false
	}
	return c.CallSites[i].Exit, true
}

// Invalidated reports whether Cache has invalidated c: an interpreter that cached c
// may run it without a lookup until then.
func (c *Code) Invalidated() bool {
	return c.invalidated.Load() != 0
}

// Free unmaps c's executable memory; a second call is a no-op. Nothing may
// run c's code after either call.
func (c *Code) Free() error {
	return c.buffer.Free()
}

// holds reports whether pc lies inside c's native code.
func (c *Code) holds(pc uintptr) bool {
	return pc >= c.native && pc < c.native+uintptr(c.size)
}

func (c *Code) invalidate(epoch uint64) {
	c.invalidated.Store(epoch)
}

func (c *Code) invalidatedAt() uint64 {
	return c.invalidated.Load()
}
