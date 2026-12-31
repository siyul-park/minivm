package transform

import (
	"slices"

	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

// facts is what a span's entry knows: its operand stack, and, per
// slot, the function of the closure this unit stored there, 0 when unknown.
type facts struct {
	stack    []fact
	closures []int
}

// fact is what the unit knows of one operand: its Static, whose Type is only
// of a struct, an array, a map, or a continuation, where its reference is
// counted, and what this unit made it from. The params of a continuation's type
// are the body's own while it is fresh and the tag's returns once a clause
// delivered it.
type fact struct {
	Static
	backing backing
	offset  int
	// closure is the function of the closure this unit built with
	// CLOSURE_NEW that the value holds, 0 when unknown.
	closure int
	// walk is the built-in walker this unit made that the value holds, zero
	// when unknown.
	walk walk
	// body is the plain function the continuation this unit made with
	// CONT_NEW runs, 0 when unknown; Type is known whenever body is.
	body int
}

// walk is a built-in walker a *.iter of this unit made: the tag it suspends
// with, and the declared type of its container, nil when unknown. A RESUME's
// clause stack carries the walker's handle with the same walk, since a step
// re-arms the handle or moves the walker to a new one.
type walk struct {
	tag       *types.Tag
	container types.Type
}

type backing uint8

type operand struct {
	value ssa.Value
	fact
}

const (
	backingStack  backing = iota // retain lives on the operand stack copy
	backingConst                 // compile-time constant, never retained
	backingLocal                 // deferred to a VM stack local slot
	backingGlobal                // deferred to a global slot
	backingUpval                 // deferred to a closure upval slot
)

// merge joins src into f and reports whether f changed; a stack shape
// mismatch cannot join.
func (f *facts) merge(src facts) (bool, bool) {
	if len(f.stack) != len(src.stack) {
		return false, false
	}
	changed := false
	for i := range src.stack {
		moved := f.stack[i].merge(src.stack[i])
		changed = changed || moved
	}
	for i, c := range src.closures {
		if f.closures[i] != c && f.closures[i] != 0 {
			f.closures[i] = 0
			changed = true
		}
	}
	return changed, true
}

// owning is the state an OSR unit enters at a loop header: every reference
// owned, and no closure it built itself.
func (f facts) owning() facts {
	out := slices.Clone(f.stack)
	for i := range out {
		if out[i].Kind == types.KindRef {
			out[i].backing, out[i].offset = backingStack, 0
		}
		out[i].closure = 0
	}
	return facts{stack: out, closures: make([]int, len(f.closures))}
}

// merge joins src into f and reports whether f changed. Facts of differing
// kinds join as an owned reference with nothing else known, as the verifier
// widens them to any; the predecessor holding a scalar boxes it on its edge.
func (f *fact) merge(src fact) bool {
	was := *f
	if f.Kind != src.Kind {
		*f = fact{Static: Static{Kind: Join(f.Kind, src.Kind)}, backing: backingStack}
		return *f != was
	}
	if f.backing != src.backing || f.offset != src.offset {
		f.backing, f.offset = backingStack, 0
	}
	if f.Ref != src.Ref {
		f.Ref = 0
	}
	if f.Type != src.Type && !same(f.Type, src.Type) {
		f.Type, f.body = nil, 0
	}
	if !src.Const || f.Int != src.Int {
		f.Int, f.Const = 0, false
	}
	if f.closure != src.closure {
		f.closure = 0
	}
	if f.walk != src.walk {
		f.walk = walk{}
	}
	if f.body != src.body {
		f.body = 0
	}
	f.Inexact = f.Inexact || src.Inexact
	return *f != was
}

// same reports whether a and b are the type of the same continuations. Guards
// compare the type of any other object by its pointer.
func same(a, b types.Type) bool {
	cont, ok := a.(*types.ContinuationType)
	return ok && b != nil && cont.Equals(b)
}

// holds is the fact of a value of type t.
func holds(t types.Type) fact {
	if t == nil {
		return fact{}
	}
	f := fact{Static: Static{Kind: t.Kind()}}
	switch t.(type) {
	case *types.StructType, *types.ArrayType, *types.MapType, *types.ContinuationType:
		f.Type = t
	}
	return f
}
