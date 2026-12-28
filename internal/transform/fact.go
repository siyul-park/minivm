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

type fact struct {
	kind    types.Kind
	backing backing
	offset  int
	// closure is the function of the closure this unit built with
	// CLOSURE_NEW that the value holds, 0 when unknown.
	closure int

	reference      int
	referenceKnown bool
	structType     *types.StructType
	arrayType      *types.ArrayType
	mapType        *types.MapType
	value          int32
	valueKnown     bool
	// inexact marks a narrow value read from a slot: i1, i8, and i32 share a
	// representation, so a slot declared one may hold the boxed tag of
	// another, and the kind alone does not say which tag stack code holds.
	inexact bool
	// walk is the built-in walker this unit made that the value holds, zero
	// when unknown.
	walk walk
	// body is the plain function the continuation this unit made with
	// CONT_NEW runs, 0 when unknown; cont, set whenever body is, is the
	// function type of the continuation the value holds, nil when unknown:
	// a RESUME of it passes cont's params, the body's own while it is fresh
	// and the tag's returns once a clause delivered it, and falls through
	// with cont's returns.
	body int
	cont *types.FunctionType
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
		moved, ok := f.stack[i].merge(src.stack[i])
		if !ok {
			return false, false
		}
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
		if out[i].kind == types.KindRef {
			out[i].backing, out[i].offset = backingStack, 0
		}
		out[i].closure = 0
	}
	return facts{stack: out, closures: make([]int, len(f.closures))}
}

// merge joins src into f and reports whether f changed. Facts of differing
// kinds join as an owned reference with nothing else known, as the verifier
// widens them to any; the predecessor holding a scalar boxes it on its edge.
func (f *fact) merge(src fact) (bool, bool) {
	if f.kind != src.kind {
		widened := fact{kind: Join(f.kind, src.kind), backing: backingStack}
		changed := *f != widened
		*f = widened
		return changed, true
	}
	changed := false
	if (f.backing != src.backing || f.offset != src.offset) && (f.backing != backingStack || f.offset != 0) {
		f.backing, f.offset = backingStack, 0
		changed = true
	}
	if f.referenceKnown && (!src.referenceKnown || f.reference != src.reference) {
		f.reference, f.referenceKnown = 0, false
		changed = true
	}
	if f.structType != nil && f.structType != src.structType {
		f.structType = nil
		changed = true
	}
	if f.arrayType != nil && f.arrayType != src.arrayType {
		f.arrayType = nil
		changed = true
	}
	if f.mapType != nil && f.mapType != src.mapType {
		f.mapType = nil
		changed = true
	}
	if f.valueKnown && (!src.valueKnown || f.value != src.value) {
		f.value, f.valueKnown = 0, false
		changed = true
	}
	if f.closure != src.closure && f.closure != 0 {
		f.closure = 0
		changed = true
	}
	if f.walk != src.walk && f.walk.tag != nil {
		f.walk = walk{}
		changed = true
	}
	if f.body != src.body && f.body != 0 {
		f.body = 0
		changed = true
	}
	if f.cont != nil && (src.cont == nil || !f.cont.Equals(src.cont)) {
		f.cont, f.body = nil, 0
		changed = true
	}
	if src.inexact && !f.inexact {
		f.inexact = true
		changed = true
	}
	return changed, true
}

func holds(t types.Type) fact {
	if t == nil {
		return fact{}
	}
	f := fact{kind: t.Kind()}
	f.structType, _ = t.(*types.StructType)
	f.arrayType, _ = t.(*types.ArrayType)
	f.mapType, _ = t.(*types.MapType)
	if c, ok := t.(*types.ContinuationType); ok {
		f.cont = c.Func
	}
	return f
}
