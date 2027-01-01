package types

import (
	"errors"
	"io"
	"math"
	"slices"
	"unsafe"
)

// Heap holds the values a runtime references by address, counting each slot's
// references and collecting unreachable cycles. It is not safe for concurrent
// use, and it MUST NOT be copied after first use.
//
// Address 0 is the runtime's null slot, which is never counted: Retain and
// Release skip it, and it MUST NOT be passed to Inc or Dec. The methods that
// name an address take it unchecked and are for the runtime that owns the
// heap: a caller that cannot trust an address checks it with Alive first.
type Heap struct {
	objects []Value
	rc      []int
	free    []int
	base    int
	target  int
	limit   int
	trial   []int
	work    []int
	refbuf  []Ref
	// edges are the refs scan read of each value of another package, whose
	// place in them spans holds by address: trace MUST follow the ones scan
	// counted, and a second Refs could answer otherwise.
	edges   []Ref
	spans   map[int]span
	arrays  freelist[*Array]
	structs freelist[*Struct]
	hooks   Hooks
	// reloaded reports a Reset since NewHeap, after which Recount paces from
	// the live set alone.
	reloaded bool
	// closes reports that the heap has taken a value with a Close.
	closes bool
	// detached is the value Detach hands to its caller, which recycle must not
	// keep.
	detached Value
	// rejected are the slots whose value Reject was called for.
	rejected map[int]struct{}
}

// Hooks are the runtime a heap serves, fixed at NewHeap. A nil Exhaust or
// Fault panics where it would be called; a nil Reject, Finalize, or Collect
// does nothing.
type Hooks struct {
	// Exhaust is called when the limit is reached after a collection. It
	// returns only after freeing space, which the heap then retries, or panics.
	Exhaust func()
	// Fault is called when a collection finds corruption. It panics.
	Fault func()
	// Reject is called when v, a value of another package, panics in Refs with
	// failure, or, with nil, names no slot there. Each collection reads a live
	// value again, so only the first time counts while v has its slot. The heap
	// goes on without the references it could not take, so a release always
	// completes.
	Reject func(v Value, failure any)
	// Finalize is called when a *Function or an io.Closer leaves its slot.
	Finalize func(addr int, v Value)
	// Collect is called after each collection with the slots it walked and the
	// slots it freed.
	Collect func(slots, freed int)
}

// span is a range of Heap.edges.
type span struct{ from, to int }

const (
	heapRunway = 64
	// compareLimit bounds one comparison or hash of value references: each
	// struct, array of references, field and element it visits costs one, and
	// each compareBytes of a String or of a scalar array's elements another.
	// Only visiting a field or element past the limit exceeds it, so a String or
	// scalar array is always compared and hashed whole.
	compareLimit = 1 << 16
	compareBytes = 64
	// truncated is the budget of a hash that stopped at the limit.
	truncated = math.MinInt
)

// How a key matches a stored word, as hash decides.
const (
	matchWord    byte = iota // words only
	matchContent             // the same word, or as Heap.Equal does
	matchRule                // only as Heap.Equal does, the same word included
	matchNone                // never: it holds a NaN
)

var (
	// ErrCompareLimit is the panic of a comparison or hash of value references
	// that reaches too much, as one that holds itself does.
	ErrCompareLimit = errors.New("comparison limit exceeded")

	errHook = errors.New("types: heap hook is not set")
)

// NewHeap returns an empty heap with room for capacity values that holds at
// most limit slots, or any number when limit is 0.
func NewHeap(capacity, limit int, hooks Hooks) *Heap {
	return &Heap{
		objects: make([]Value, 0, capacity),
		rc:      make([]int, 0, capacity),
		free:    make([]int, 0, capacity),
		limit:   limit,
		hooks:   hooks,
	}
}

// At returns the value at addr.
func (h *Heap) At(addr int) Value {
	return h.objects[addr]
}

// Set replaces the value at addr without changing its count.
func (h *Heap) Set(addr int, v Value) {
	h.objects[addr] = v
}

// Add stores v in a new slot with one reference and returns its address. It
// takes v with the references v holds, which MUST be of h. It collects when the
// heap reaches its pace, and calls Hooks.Exhaust when the limit is reached: when
// that panics, Add has released what v references.
func (h *Heap) Add(v Value) int {
	collected := h.target > 0 && h.Live() >= h.target
	if collected {
		h.gc()
	}
	// The limit bounds the values in use: a slot freed past it is not reused
	// while the heap is at it.
	limited := h.exhausted()
	if !limited {
		if addr, ok := h.reuse(v); ok {
			h.track(v)
			return addr
		}
	}

	full := len(h.objects) == cap(h.objects)
	if !collected && (full || limited) {
		h.gc()
		// Collect may change the limit, so both tests are read again before
		// either decides to refuse the value or to grow.
		limited = h.exhausted()
		if !limited {
			if addr, ok := h.reuse(v); ok {
				h.track(v)
				return addr
			}
		}
		full = len(h.objects) == cap(h.objects)
	}
	if limited {
		h.exhaust(v)
		return h.Add(v)
	}

	if full {
		c := 2 * cap(h.objects)
		if c == 0 {
			c = 1
		}
		objects := make([]Value, len(h.objects), c)
		copy(objects, h.objects)
		h.objects = objects

		rc := make([]int, len(h.rc), c)
		copy(rc, h.rc)
		h.rc = rc
	}

	h.objects = append(h.objects, v)
	h.rc = append(h.rc, 1)
	h.track(v)
	return len(h.objects) - 1
}

// Inc adds n references to addr.
func (h *Heap) Inc(addr, n int) {
	h.rc[addr] += n
}

// Dec removes one reference from addr and reclaims the value with its last,
// releasing what it references except null.
func (h *Heap) Dec(addr int) {
	if h.rc[addr] > 1 {
		h.rc[addr]--
		return
	}

	base := len(h.work)
	h.work = append(h.work, addr)
	for len(h.work) > base {
		next := h.work[len(h.work)-1]
		h.work = h.work[:len(h.work)-1]

		h.rc[next]--
		if h.rc[next] == 0 {
			v := h.objects[next]
			for _, r := range h.refs(next, v) {
				if r != 0 {
					h.work = append(h.work, int(r))
				}
			}
			h.reclaim(next, v)
		}
	}
}

// Detach removes one reference from addr as Dec does and returns its value,
// which the caller holds from then on: a struct the last reference frees is
// not kept for reuse.
func (h *Heap) Detach(addr int) Value {
	v := h.objects[addr]
	h.detached = v
	h.Dec(addr)
	h.detached = nil
	return v
}

// Retain adds one reference to the value v refers to, and ignores null and a v
// that is not a reference.
//
//gcassert:inline
func (h *Heap) Retain(v Boxed) {
	// int32(v) is v.Ref() without the payload mask, as in Release.
	if addr := int(int32(v)); v.IsRef() && addr != 0 {
		h.rc[addr]++
	}
}

// Release removes one reference from the value v refers to, as Dec, and
// ignores null and a v that is not a reference.
//
//gcassert:inline
func (h *Heap) Release(v Boxed) {
	// int32(v) is v.Ref() without the payload mask, which keeps Release inlinable.
	if addr := int(int32(v)); v.IsRef() && addr != 0 {
		h.Dec(addr)
	}
}

// Count returns the reference count of addr.
func (h *Heap) Count(addr int) int {
	return h.rc[addr]
}

// Alive reports whether addr names a value with a reference.
func (h *Heap) Alive(addr int) bool {
	return addr >= 0 && addr < len(h.objects) && h.rc[addr] > 0
}

// Len returns one past the highest address the heap has allocated.
func (h *Heap) Len() int {
	return len(h.objects)
}

// Live returns the number of slots in use.
func (h *Heap) Live() int {
	return len(h.objects) - len(h.free)
}

// Dispose releases what old references except null and finalizes it, leaving
// the slot at addr allocated, so a replaced value keeps its address and count.
func (h *Heap) Dispose(addr int, old Value) {
	h.drop(addr, old)
	h.finalize(addr, old)
}

// Recount takes the heap as the baseline every Reset returns to and rebuilds
// its counts from roots, one reference each, and from the edges between
// values. The heap MUST already hold the null slot at address 0, and every
// other slot MUST be reachable from roots or from another slot's edge: Recount
// frees nothing, so a slot it leaves at zero stays allocated and uncounted. It sets the collection pace: a
// fresh heap first collects once its capacity is in use, a reloaded one once
// the live set has grown by the pace's runway.
func (h *Heap) Recount(roots []Boxed) {
	h.base = len(h.objects)
	clear(h.rc)
	h.rc[0] = 1
	for _, val := range roots {
		if val.Kind() != KindRef {
			continue
		}
		addr := val.Ref()
		if addr > 0 && addr < len(h.rc) {
			h.rc[addr]++
		}
	}
	for addr := 1; addr < len(h.objects); addr++ {
		for _, ref := range h.refs(addr, h.objects[addr]) {
			child := int(ref)
			if child > 0 && child < len(h.rc) {
				h.rc[child]++
			}
		}
	}
	h.pace()
	if !h.reloaded {
		// A fresh heap's first collection waits for the capacity it holds.
		target := max(h.target, cap(h.objects))
		if h.limit > 0 {
			target = min(target, h.limit)
		}
		h.target = max(target, h.base)
	}
}

// Reset finalizes every value above the baseline and empties the heap, so the
// runtime can reload it. It keeps the freed structs and arrays for reuse and
// stops collecting until the next Recount.
func (h *Heap) Reset() {
	// Keep what the ending run peaked at.
	dynamic := len(h.objects) - h.base
	h.structs.trim(dynamic)
	h.arrays.trim(dynamic)
	for addr := h.base; addr < len(h.objects); addr++ {
		value := h.objects[addr]
		if h.rc[addr] <= 0 {
			continue
		}
		h.finalize(addr, value)
		h.recycle(value, false)
	}
	h.structs.reset()
	h.arrays.reset()

	clear(h.rejected)
	clear(h.objects[:cap(h.objects)])
	h.objects = h.objects[:0]
	clear(h.rc[:cap(h.rc)])
	h.rc = h.rc[:0]
	h.free = h.free[:0]
	h.target = 0
	h.reloaded = true
}

// Drain drops the structs and arrays the heap kept for reuse.
func (h *Heap) Drain() {
	h.arrays.clear()
	h.structs.clear()
}

// Undo frees the value at addr that no one ever published, which holds the
// only reference, without finalizing it or walking its references. It keeps
// the value for reuse.
func (h *Heap) Undo(addr int) {
	v := h.objects[addr]
	h.recycle(v, false)
	h.objects[addr] = nil
	h.rc[addr] = 0
	h.free = append(h.free, addr)
}

// Mark returns a position for Shrink.
func (h *Heap) Mark() int {
	return len(h.free)
}

// Shrink drops from the end of the heap the slots freed since mark that
// end it, which only grew to hold them.
func (h *Heap) Shrink(mark int) {
	tail := h.free[mark:]
	slices.Sort(tail)
	for len(tail) > 0 && tail[len(tail)-1] == len(h.objects)-1 {
		h.objects, h.rc = h.objects[:len(h.objects)-1], h.rc[:len(h.rc)-1]
		tail = tail[:len(tail)-1]
	}
	h.free = h.free[:mark+len(tail)]
}

// Room returns how many more slots the heap takes before it collects, or
// math.MaxInt when it does not.
func (h *Heap) Room() int {
	if h.target == 0 {
		return math.MaxInt
	}
	return h.target - h.Live()
}

// Closes reports whether the heap has taken a value with a Close, whose
// release MUST run at once.
func (h *Heap) Closes() bool {
	return h.closes
}

// Limit returns the most slots the heap holds, or 0 for any number.
func (h *Heap) Limit() int {
	return h.limit
}

// SetLimit sets the most slots the heap holds, 0 lifting the limit, and
// returns the one it replaces.
func (h *Heap) SetLimit(n int) int {
	old := h.limit
	h.limit = n
	return old
}

// Bases returns the addresses of the arrays holding the values and their
// counts, for native code that reads them in place. They move when the heap
// grows.
func (h *Heap) Bases() (objects, rc uintptr) {
	return uintptr(unsafe.Pointer(unsafe.SliceData(h.objects))), uintptr(unsafe.Pointer(unsafe.SliceData(h.rc)))
}

// Equal reports whether x and y are equal, as map keys are, by the rule of
// Go's ==. i1, i8, and i32 are one integer kind, in which a nonzero i1 is 1,
// and an I64 cell equals its integer; other scalars of different kinds differ.
// -0 equals +0, and a NaN equals nothing.
//
// A String and an I64 cell compare by content. Any other reference is a pointer
// or a value reference (Boxed.ByValue), and one of each is unequal. Two pointers
// are equal when they are the same word. Two value references to structs or
// arrays of equal types compare fields and elements by their own words under
// this rule, and two to Keyers by Equal. So a value reference holding a NaN
// equals nothing, itself included. A value reference to anything else compares
// as its word.
//
// It panics with ErrCompareLimit when the comparison takes too long.
func (h *Heap) Equal(x, y Boxed) bool {
	budget := compareLimit
	return h.equal(x, y, &budget)
}

// Forms reports whether v can be a pointer and whether it can be a value
// reference. A scalar, a String, and an I64 cell are values only; a struct, an
// array, and a Keyer can be either; anything else is a pointer only; null is
// both.
func (h *Heap) Forms(v Boxed) (pointer, value bool) {
	switch {
	case v.Kind() != KindRef:
		return false, true
	case v.Ref() == 0:
		return true, true
	}
	return forms(h.At(v.Ref()))
}

// exhaust calls Hooks.Exhaust for Add of v, and releases what v references
// when it panics.
func (h *Heap) exhaust(v Value) {
	freed := false
	defer func() {
		if !freed {
			h.drop(0, v)
		}
	}()
	if h.hooks.Exhaust == nil {
		panic(errHook)
	}
	h.hooks.Exhaust()
	freed = true
}

// drop releases what v references, which leaves the slot at addr, 0 if it got
// none.
func (h *Heap) drop(addr int, v Value) {
	var local [8]int
	children := local[:0]
	for _, ref := range h.refs(addr, v) {
		if ref != 0 {
			children = append(children, int(ref))
		}
	}
	delete(h.rejected, addr)
	for _, child := range children {
		h.Dec(child)
	}
}

func (h *Heap) reuse(v Value) (int, bool) {
	if len(h.free) == 0 {
		return 0, false
	}
	addr := h.free[len(h.free)-1]
	h.free = h.free[:len(h.free)-1]
	h.objects[addr] = v
	h.rc[addr] = 1
	return addr, true
}

// exhausted reports whether the values in use have reached the limit.
func (h *Heap) exhausted() bool {
	return h.limit > 0 && h.Live() >= h.limit
}

// track counts a newly allocated value the free lists may later keep, and
// notes a value with a Close.
//
//gcassert:inline
func (h *Heap) track(v Value) {
	switch v := v.(type) {
	case *Struct:
		if len(v.Typ.Fields) <= len(v.inline) {
			h.structs.add()
		}
	case *Array:
		h.arrays.add()
	case io.Closer:
		h.closes = true
	}
}

// gc collects one cycle. Every pass walks the whole heap.
func (h *Heap) gc() {
	slots := len(h.objects)
	h.scan()
	h.trace()
	freed := h.sweep()
	h.pace()
	if h.hooks.Collect != nil {
		h.hooks.Collect(slots, freed)
	}
}

// scan derives each object's external incoming count. Exact rc includes both
// heap edges and owners outside the heap; subtracting every heap-to-heap edge
// leaves a positive value only for objects owned by the stack, constants,
// globals, frames, temporary construction state, or the host.
func (h *Heap) scan() {
	n := len(h.rc)
	if cap(h.trial) < n {
		h.trial = make([]int, n)
	} else {
		h.trial = h.trial[:n]
	}
	copy(h.trial, h.rc)
	h.edges = h.edges[:0]
	clear(h.spans)

	for addr := 1; addr < n; addr++ {
		if h.rc[addr] <= 0 {
			continue
		}
		refs := h.refs(addr, h.objects[addr])
		if len(refs) > 0 && !builtin(h.objects[addr]) {
			if h.spans == nil {
				h.spans = map[int]span{}
			}
			from := len(h.edges)
			h.edges = append(h.edges, refs...)
			h.spans[addr] = span{from, len(h.edges)}
		}
		for _, ref := range refs {
			child := int(ref)
			if child == 0 {
				continue
			}
			if child < 0 || child >= n || h.rc[child] <= 0 {
				h.fault()
			}
			h.trial[child]--
		}
	}
	for addr := 1; addr < n; addr++ {
		if h.rc[addr] > 0 && h.trial[addr] < 0 {
			h.fault()
		}
	}
}

// trace marks what is reachable from a positive external count. A negative
// trial value marks a survivor; zero remains an unreachable cycle candidate.
func (h *Heap) trace() {
	var work []int
	push := func(addr int) {
		if addr <= 0 || addr >= len(h.rc) || h.rc[addr] <= 0 || h.trial[addr] < 0 {
			return
		}
		h.trial[addr] = -h.trial[addr] - 1
		work = append(work, addr)
	}

	for addr := 1; addr < len(h.rc); addr++ {
		if h.rc[addr] > 0 && h.trial[addr] > 0 {
			push(addr)
		}
	}
	for len(work) > 0 {
		addr := work[len(work)-1]
		work = work[:len(work)-1]
		for _, ref := range h.scanned(addr) {
			push(int(ref))
		}
	}
}

// sweep reclaims every allocated unmarked slot and returns how many. It reads the
// refs anew, since a Close it ran may have taken one from a value not reached yet.
// Edges
// from dead objects to survivors are removed from exact rc; dead-to-dead edges
// need no adjustment because both slots are discarded by this pass.
func (h *Heap) sweep() int {
	freed := 0
	for addr := 1; addr < len(h.objects); addr++ {
		if h.rc[addr] <= 0 || h.trial[addr] < 0 {
			continue
		}
		v := h.objects[addr]
		for _, ref := range h.refs(addr, v) {
			child := int(ref)
			if child > 0 && child < len(h.rc) && h.rc[child] > 0 && h.trial[child] < 0 {
				h.rc[child]--
			}
		}
		h.rc[addr] = 0
		h.reclaim(addr, v)
		freed++
	}
	return freed
}

// scanned returns the refs scan read of the object at addr.
func (h *Heap) scanned(addr int) []Ref {
	if v := h.objects[addr]; builtin(v) {
		return h.refs(addr, v)
	}
	at := h.spans[addr]
	return h.edges[at.from:at.to]
}

func (h *Heap) pace() {
	live := h.Live()
	target := live + max(live-h.base, heapRunway)
	if h.limit > 0 {
		target = min(target, h.limit)
	}
	h.target = max(target, live)
}

func (h *Heap) fault() {
	if h.hooks.Fault != nil {
		h.hooks.Fault()
	}
	panic(errHook)
}

// reclaim finalizes slot addr holding v, clears it, and returns the stable
// address to the free list. The caller has already settled its referents.
func (h *Heap) reclaim(addr int, v Value) {
	if len(h.rejected) > 0 {
		delete(h.rejected, addr)
	}
	h.finalize(addr, v)
	h.recycle(v, true)
	h.objects[addr] = nil
	h.free = append(h.free, addr)
}

// recycle keeps a freed value for reuse. A struct of up to four fields is
// kept whenever it is freed; an array only once no one can hold it, because a
// host may hold an *Array it loaded. escaped reports that someone may still
// hold v, which Reset and an allocation that was never published know not.
func (h *Heap) recycle(v Value, escaped bool) {
	switch v := v.(type) {
	case *Struct:
		if len(v.Typ.Fields) > len(v.inline) {
			return
		}
		h.structs.remove()
		if v == h.detached {
			return
		}
		if escaped {
			h.structs.put(v)
		} else if h.structs.room() {
			*v = Struct{binding: v.binding}
			h.structs.put(v)
		}
	case *Array:
		h.arrays.remove()
		if !escaped && h.arrays.room() {
			clear(v.elems[:cap(v.elems)])
			v.Typ = nil
			v.elems = v.elems[:0]
			h.arrays.put(v)
		}
	}
}

func (h *Heap) finalize(addr int, v Value) {
	if h.hooks.Finalize == nil {
		return
	}
	switch v.(type) {
	case *Function, io.Closer:
		h.hooks.Finalize(addr, v)
	}
}

// refs returns the nested refs of v, the value of the slot at addr, using the
// heap's reused scratch buffer, or nil if v is not Traceable. The result is
// only valid until the next call.
func (h *Heap) refs(addr int, v Value) []Ref {
	// Each release comes here: naming the containers spares them the lookup of
	// an interface.
	switch v := v.(type) {
	case *Struct:
		h.refbuf = v.Refs(h.refbuf[:0])
	case *Array:
		h.refbuf = v.Refs(h.refbuf[:0])
	case *Map:
		h.refbuf = v.Refs(h.refbuf[:0])
	case *Closure:
		h.refbuf = v.Refs(h.refbuf[:0])
	case *Error:
		h.refbuf = v.Refs(h.refbuf[:0])
	case Traceable:
		h.refbuf = h.foreign(addr, v, h.refbuf[:0])
	default:
		return nil
	}
	return h.refbuf
}

// foreign appends to dst the nested refs of a value of another package that
// name a slot, and rejects it when one does not or its Refs panics.
func (h *Heap) foreign(addr int, v Traceable, dst []Ref) (refs []Ref) {
	defer func() {
		if failure := recover(); failure != nil {
			refs = dst
			h.reject(addr, v, failure)
		}
	}()
	refs = v.Refs(dst)
	if kept := slices.DeleteFunc(refs, func(r Ref) bool { return r < 0 || int(r) >= len(h.rc) }); len(kept) < len(refs) {
		refs = kept
		h.reject(addr, v, nil)
	}
	return refs
}

// reject reports that the refs of v, the value of the slot at addr, failed,
// unless it did since v took the slot.
func (h *Heap) reject(addr int, v Value, failure any) {
	if _, ok := h.rejected[addr]; ok || h.hooks.Reject == nil {
		return
	}
	if h.rejected == nil {
		h.rejected = map[int]struct{}{}
	}
	h.rejected[addr] = struct{}{}
	h.hooks.Reject(v, failure)
}

// content returns the value the reference v names and whether it compares by
// content.
func (h *Heap) content(v Boxed) (Value, bool) {
	x := h.At(v.Ref())
	pointer, value := forms(x)
	return x, value && (!pointer || v.ByValue())
}

// builtin reports that v is a container of this package, whose Refs does not
// fail.
func builtin(v Value) bool {
	switch v.(type) {
	case *Struct, *Array, *Map, *Closure, *Error:
		return true
	default:
		return false
	}
}

// forms is Forms of the object x.
func forms(x Value) (pointer, value bool) {
	switch x.(type) {
	case String, I64:
		return false, true
	case *Struct, *Array, TypedArray[bool], TypedArray[int8], TypedArray[int32], TypedArray[int64], TypedArray[float32], TypedArray[float64], Keyer:
		return true, true
	default:
		return true, false
	}
}

// equal is Equal within budget. The bytes of a String are charged when they
// are compared, so no comparison costs more than the hash of either side.
func (h *Heap) equal(x, y Boxed, budget *int) bool {
	if x.Kind() == KindRef && y.Kind() == KindRef {
		switch a := h.At(x.Ref()).(type) {
		case String:
			b, ok := h.At(y.Ref()).(String)
			if !ok || len(a) != len(b) {
				return false
			}
			*budget -= len(a) / compareBytes
			return a == b
		case I64:
			b, ok := h.At(y.Ref()).(I64)
			return ok && a == b
		}
		if x.ByValue() != y.ByValue() {
			return false
		}
		if x.ByValue() {
			switch a := h.At(x.Ref()).(type) {
			case *Struct:
				b, ok := h.At(y.Ref()).(*Struct)
				return ok && a.Typ.Equals(b.Typ) && h.equalFields(a, b, budget)
			case *Array:
				b, ok := h.At(y.Ref()).(*Array)
				return ok && h.equalElements(a, b, budget)
			case TypedArray[bool]:
				return equalTyped(a, h.At(y.Ref()), budget)
			case TypedArray[int8]:
				return equalTyped(a, h.At(y.Ref()), budget)
			case TypedArray[int32]:
				return equalTyped(a, h.At(y.Ref()), budget)
			case TypedArray[int64]:
				return equalTyped(a, h.At(y.Ref()), budget)
			case TypedArray[float32]:
				return equalTyped(a, h.At(y.Ref()), budget)
			case TypedArray[float64]:
				return equalTyped(a, h.At(y.Ref()), budget)
			case Keyer:
				b, ok := h.At(y.Ref()).(Keyer)
				return ok && a.Equal(b)
			}
		}
		return x == y
	}
	x, nan := h.fold(x)
	y, _ = h.fold(y)
	return !nan && x == y
}

// equalFields compares the fields of two structs of equal types.
func (h *Heap) equalFields(a, b *Struct, budget *int) bool {
	*budget -= 1 + len(a.Typ.Fields)
	for i, f := range a.Typ.Fields {
		if *budget < 0 {
			panic(ErrCompareLimit)
		}
		if f.Kind == KindRef {
			if !h.equal(Boxed(a.Raw(i)), Boxed(b.Raw(i)), budget) {
				return false
			}
			continue
		}
		x, nan := scalarWord(f.Kind, a.Raw(i))
		if y, _ := scalarWord(f.Kind, b.Raw(i)); nan || x != y {
			return false
		}
	}
	return true
}

// equalElements compares the elements of two arrays of references.
func (h *Heap) equalElements(a, b *Array, budget *int) bool {
	if len(a.elems) != len(b.elems) || !a.Typ.Equals(b.Typ) {
		return false
	}
	*budget -= 1 + len(a.elems)
	for i := range a.elems {
		if *budget < 0 {
			panic(ErrCompareLimit)
		}
		if !h.equal(a.elems[i], b.elems[i], budget) {
			return false
		}
	}
	return true
}

// hash returns the folded word of v, its base hash, consistent with Equal, and
// how it matches a stored word. The hash of a scalar is its word, of a String
// its content hash, of an I64 cell its value: native code computes the same.
// The budget is truncated when the hash stopped at the limit.
func (h *Heap) hash(v Boxed, budget *int) (Boxed, uint64, byte) {
	if v.Kind() != KindRef {
		v, nan := h.fold(v)
		if nan {
			return v, uint64(v), matchNone
		}
		return v, uint64(v), matchWord
	}
	object := h.At(v.Ref())
	switch x := object.(type) {
	case String:
		*budget -= len(x) / compareBytes
		return v, x.Hash(), matchContent
	case I64:
		if IsBoxable(int64(x)) {
			v = BoxI64(int64(x))
			return v, uint64(v), matchWord
		}
		return v, uint64(x), matchContent
	}
	if !v.ByValue() {
		return v, uint64(v), matchWord
	}
	var sum uint64
	var nan bool
	switch x := object.(type) {
	case *Struct:
		sum, nan = h.hashFields(x, budget)
	case *Array:
		sum, nan = h.hashElements(x, budget)
	case TypedArray[bool]:
		sum, nan = hashTyped(x, budget)
	case TypedArray[int8]:
		sum, nan = hashTyped(x, budget)
	case TypedArray[int32]:
		sum, nan = hashTyped(x, budget)
	case TypedArray[int64]:
		sum, nan = hashTyped(x, budget)
	case TypedArray[float32]:
		sum, nan = hashTyped(x, budget)
	case TypedArray[float64]:
		sum, nan = hashTyped(x, budget)
	case Keyer:
		return v, x.Hash(), matchRule
	default:
		return v, uint64(v), matchWord
	}
	if nan {
		return v, sum, matchNone
	}
	return v, sum, matchRule
}

// hashFields mixes the fields of a struct in order and reports whether
// one holds a NaN.
func (h *Heap) hashFields(s *Struct, budget *int) (sum uint64, nan bool) {
	*budget -= 1 + len(s.Typ.Fields)
	sum = hashkey ^ uint64(len(s.Typ.Fields))
	for i, f := range s.Typ.Fields {
		if *budget < 0 {
			*budget = truncated
			break
		}
		var word uint64
		var none bool
		if f.Kind == KindRef {
			var match byte
			_, word, match = h.hash(Boxed(s.Raw(i)), budget)
			none = match == matchNone
		} else {
			word, none = scalarWord(f.Kind, s.Raw(i))
		}
		sum, nan = mix(word^HashMix1, sum^HashMix0), nan || none
	}
	return sum, nan
}

// hashElements mixes the elements of an array of references in order and reports
// whether one holds a NaN.
func (h *Heap) hashElements(a *Array, budget *int) (sum uint64, nan bool) {
	*budget -= 1 + len(a.elems)
	sum = hashkey ^ uint64(len(a.elems))
	for _, e := range a.elems {
		if *budget < 0 {
			*budget = truncated
			break
		}
		_, word, match := h.hash(e, budget)
		sum, nan = mix(word^HashMix1, sum^HashMix0), nan || match == matchNone
	}
	return sum, nan
}

// fold returns the one word v shares with the scalars equal to it: i1 and i8
// retag to i32, -0 is +0, and an I64 cell that fits inline is its integer. It
// also reports whether v is a NaN.
func (h *Heap) fold(v Boxed) (Boxed, bool) {
	switch v.Kind() {
	case KindI1:
		return BoxI32(int32(min(uint64(v)&VMask, 1))), false
	case KindI8, KindI32:
		return BoxI32(v.I32()), false
	case KindF32:
		if f := v.F32(); f == 0 {
			return BoxF32(0), false
		} else if f != f {
			return v, true
		}
	case KindF64:
		if f := v.F64(); f == 0 {
			return BoxF64(0), false
		} else if f != f {
			return v, true
		}
	case KindRef:
		if i, ok := h.At(v.Ref()).(I64); ok && IsBoxable(int64(i)) {
			return BoxI64(int64(i)), false
		}
	}
	return v, false
}

// equalTyped compares a with other by Go's ==, charging its bytes once other is
// an array of the same type and length.
func equalTyped[T Scalar](a TypedArray[T], other Value, budget *int) bool {
	b, ok := other.(TypedArray[T])
	if !ok || len(a) != len(b) {
		return false
	}
	var zero T
	*budget -= len(a) * int(unsafe.Sizeof(zero)) / compareBytes
	return slices.Equal(a, b)
}

// hashTyped mixes the elements of a in order and reports whether one is a NaN.
func hashTyped[T Scalar](a TypedArray[T], budget *int) (sum uint64, nan bool) {
	var zero T
	*budget -= len(a) * int(unsafe.Sizeof(zero)) / compareBytes
	sum = hashkey ^ uint64(len(a))
	kind := a.Type().(*ArrayType).ElemKind
	for i := range a {
		word, none := scalarWord(kind, a.word(i))
		sum, nan = mix(word^HashMix1, sum^HashMix0), nan || none
	}
	return sum, nan
}

// scalarWord returns the word a scalar field or element of kind compares by,
// from its stored word, and whether it is a NaN.
func scalarWord(kind Kind, word uint64) (uint64, bool) {
	switch kind {
	case KindI1:
		return uint64(min(uint32(word), 1)), false
	case KindI8:
		return uint64(uint8(word)), false
	case KindI32:
		return uint64(uint32(word)), false
	case KindF32:
		f := math.Float32frombits(uint32(word))
		if f == 0 {
			return 0, false
		}
		return uint64(uint32(word)), f != f
	case KindF64:
		f := math.Float64frombits(word)
		if f == 0 {
			return 0, false
		}
		return word, f != f
	}
	return word, false
}
