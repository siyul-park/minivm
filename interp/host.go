package interp

import (
	"fmt"
	"reflect"
	"unsafe"

	"github.com/siyul-park/minivm/types"
)

// HostFunction exposes a Go function to the VM. The codec produces one for a
// marshaled Go function, and host code may build one directly with
// NewHostFunction.
//
// Fn returns as an io.Reader reads: it writes results[:n] and returns n with a
// nil tag, its n == len(Typ.Returns) returns, or with tag, its n ==
// len(tag.Type.Params) params, to suspend the call as SUSPEND does: a resume
// delivers tag's returns, which MUST be Typ's returns, as the call's own. Any
// other n, or tag's returns other than Typ's, raises ErrTypeMismatch at the
// call. A caller sizes params to len(Typ.Params) and results to at least
// len(Typ.Returns); the VM's results hold max(len(Typ.Returns), the most
// params a tag of the program carries), so a tag of the program fits. The
// built-in wrappers report ErrTypeMismatch for params of another length or
// results too short.
//
// Fn MUST NOT keep either slice after it returns. The slices never overlap, so
// Fn may write a result before it reads a param. Params are borrowed and
// results are owned: on success Fn sets every results[k] for k < n, and each
// KindRef word it writes carries one owned reference of its own. To return a
// param, Fn retains it first. The caller releases every argument. On error
// results hold no reference Fn owns, since Fn releases what it wrote, and the
// caller ignores them. On a panic the arguments and the results are the VM's,
// each KindRef word once; they are released when a guest handler catches the
// panic, or by Reset or Close.
//
// Fn may call a VM function through a func Unmarshal bound: the call runs
// nested on i and returns the callee's failure as an error. Fn MUST NOT call
// Run. A VM call from inside Fn runs above both slices, and Fn MUST NOT use
// Push, Pop, or Peek, which see the stack with results reserved above the
// arguments.
type HostFunction struct {
	Typ *types.FunctionType
	Fn  func(i *Interpreter, params, results []types.Boxed) (n int, tag *types.Tag, err error)
}

// HostStruct is a live Go-struct view, HostArray one of a Go slice or array, and
// HostMap one of a Go map. A view keeps the ownership rule of types.Array: it
// borrows every word it is given, and retains none, since Go memory takes a copy
// of what the word holds. It holds no reference either, so a word it returns
// comes with its own.
//
// The traced pointer keeps the source alive, and the Go type fixes the view's
// field layout for its lifetime.
type HostStruct struct {
	typ      *types.StructType
	fields   []field
	registry *Registry
	rtyp     reflect.Type
	ptr      unsafe.Pointer
}

// HostArray is a live view of a Go slice, or of a Go array reached through a
// pointer. It addresses the Go variable rather than its elements, so it reports
// the length the Go side has now.
type HostArray struct {
	typ      *types.ArrayType
	elem     *conversion
	copy     MarshalerFunc
	registry *Registry
	bounds   extent
	stride   uintptr
	rtyp     reflect.Type
	ptr      unsafe.Pointer
}

// HostMap is a live view of a Go map. Go map memory is not addressable, so
// entries convert on the way through rather than being read in place.
type HostMap struct {
	typ      *types.MapType
	index    UnmarshalerFunc
	elem     *conversion
	copy     MarshalerFunc
	registry *Registry
	rtyp     reflect.Type
	ptr      unsafe.Pointer
}

var (
	_ types.Value = (*HostFunction)(nil)
	_ types.Value = (*HostStruct)(nil)
	_ types.Value = (*HostArray)(nil)
	_ types.Value = (*HostMap)(nil)
)

// NewHostFunction exposes fn to the VM as a function of type typ. fn follows
// the HostFunction.Fn contract.
func NewHostFunction(typ *types.FunctionType, fn func(i *Interpreter, params, results []types.Boxed) (n int, tag *types.Tag, err error)) *HostFunction {
	return &HostFunction{Typ: typ, Fn: fn}
}

// Field reads the field at at out of the Go struct, in the form a VM slot of
// that field's type holds. i is the interpreter executing the read, not the one
// that marshaled the value, so a pooled interpreter reads through a shared view
// safely.
func (h *HostStruct) Field(i *Interpreter, at int) (types.Boxed, error) {
	if at < 0 || at >= len(h.fields) {
		return 0, ErrSegmentationFault
	}
	f := &h.fields[at]
	return convert(i, h.registry, f.conversion.box, unsafe.Add(h.ptr, f.offset))
}

// SetField stores val in the field at at of the Go struct.
func (h *HostStruct) SetField(i *Interpreter, at int, val types.Boxed) error {
	if at < 0 || at >= len(h.fields) {
		return ErrSegmentationFault
	}
	f := &h.fields[at]
	return assign(i, h.registry, f.conversion.set, val, unsafe.Add(h.ptr, f.offset))
}

// Len reports the length the Go slice or array has now.
func (h *HostArray) Len() int {
	_, n := h.bounds(h.ptr)
	return n
}

// Delete removes the element at at from the Go slice and writes the shortened
// slice back through the view. A Go array has a fixed length and cannot shrink.
func (h *HostArray) Delete(at int) error {
	dst, ok := h.slice()
	if !ok {
		return fmt.Errorf("%w: cannot delete from %s", ErrUnsupportedMarshalType, h.rtyp)
	}
	n := dst.Len()
	if at < 0 || at >= n {
		return ErrIndexOutOfRange
	}
	reflect.Copy(dst.Slice(at, n-1), dst.Slice(at+1, n))
	dst.Set(dst.Slice(0, n-1))
	return nil
}

// Index reads the element at at, in the form a VM slot of the element type
// holds.
func (h *HostArray) Index(i *Interpreter, at int) (types.Boxed, error) {
	base, n := h.bounds(h.ptr)
	if at < 0 || at >= n {
		return 0, ErrIndexOutOfRange
	}
	return convert(i, h.registry, h.elem.box, unsafe.Add(base, uintptr(at)*h.stride))
}

// SetIndex stores val in the element at at.
func (h *HostArray) SetIndex(i *Interpreter, at int, val types.Boxed) error {
	base, n := h.bounds(h.ptr)
	if at < 0 || at >= n {
		return ErrIndexOutOfRange
	}
	return assign(i, h.registry, h.elem.set, val, unsafe.Add(base, uintptr(at)*h.stride))
}

// Fill stores val in the n elements from index from. The value converts once.
func (h *HostArray) Fill(i *Interpreter, val types.Boxed, from, n int) error {
	base, size := h.bounds(h.ptr)
	if from < 0 || n < 0 || from+n > size {
		return ErrIndexOutOfRange
	}
	elem := h.rtyp.Elem()
	entry, err := decode(i, h.registry, h.elem.set, elem, val)
	if err != nil {
		return err
	}
	for k := range n {
		reflect.NewAt(elem, unsafe.Add(base, uintptr(from+k)*h.stride)).Elem().Set(entry)
	}
	return nil
}

// Append adds vals to the Go slice and writes the result back through the view,
// so the Go side sees the growth even when append reallocates. A Go array has a
// fixed length and cannot grow.
func (h *HostArray) Append(i *Interpreter, vals ...types.Boxed) error {
	dst, ok := h.slice()
	if !ok {
		return fmt.Errorf("%w: cannot append to %s", ErrUnsupportedMarshalType, h.rtyp)
	}
	entries, err := h.entries(i, vals)
	if err != nil {
		return err
	}
	dst.Set(reflect.Append(dst, entries...))
	return nil
}

// Len reports the number of entries the Go map holds now.
func (h *HostMap) Len() int {
	return h.value().Len()
}

// Load returns the value for key and whether it exists.
func (h *HostMap) Load(i *Interpreter, key types.Boxed) (types.Boxed, bool, error) {
	if !h.accepts(i, key) {
		return 0, false, nil
	}
	k, err := h.key(i, key)
	if err != nil {
		return 0, false, err
	}
	entry := h.value().MapIndex(k)
	if !entry.IsValid() {
		return 0, false, nil
	}
	holder := reflect.New(h.rtyp.Elem())
	holder.Elem().Set(entry)
	result, err := convert(i, h.registry, h.elem.box, holder.UnsafePointer())
	if err != nil {
		return 0, false, err
	}
	return result, true, nil
}

// Store stores val for key. A pointer, which no key the Go map copies equals, is
// ErrTypeMismatch.
func (h *HostMap) Store(i *Interpreter, key, val types.Boxed) error {
	if !h.accepts(i, key) {
		return ErrTypeMismatch
	}
	k, err := h.key(i, key)
	if err != nil {
		return err
	}
	entry, err := decode(i, h.registry, h.elem.set, h.rtyp.Elem(), val)
	if err != nil {
		return err
	}
	m := h.value()
	if m.IsNil() {
		return ErrTypeMismatch
	}
	m.SetMapIndex(k, entry)
	return nil
}

// Delete removes the entry of key.
func (h *HostMap) Delete(i *Interpreter, key types.Boxed) error {
	if !h.accepts(i, key) {
		return nil
	}
	k, err := h.key(i, key)
	if err != nil {
		return err
	}
	h.value().SetMapIndex(k, reflect.Value{})
	return nil
}

// Clear removes every entry of the Go map.
func (h *HostMap) Clear() {
	h.value().Clear()
}

// Kind returns the value kind.
func (f *HostFunction) Kind() types.Kind {
	return types.KindRef
}

// Type returns the value type.
func (f *HostFunction) Type() types.Type {
	return f.Typ
}

// String returns the textual representation.
func (f *HostFunction) String() string {
	return fmt.Sprintf("%s\n<native>", f.Typ)
}

// Kind returns the value kind.
func (h *HostStruct) Kind() types.Kind {
	return types.KindRef
}

// Type returns the value type.
func (h *HostStruct) Type() types.Type {
	return h.typ
}

// String returns the textual representation.
func (h *HostStruct) String() string {
	return fmt.Sprintf("%s\n<native>", h.typ)
}

// Kind returns the value kind.
func (h *HostArray) Kind() types.Kind {
	return types.KindRef
}

// Type returns the value type.
func (h *HostArray) Type() types.Type {
	return h.typ
}

// Clone returns the VM array a copy of the Go value converts to: a
// *types.Array, or a types.TypedArray of a scalar element kind.
func (h *HostArray) Clone(i *Interpreter) (types.Value, error) {
	return convert(i, h.registry, h.copy, h.ptr)
}

// String returns the textual representation.
func (h *HostArray) String() string {
	return fmt.Sprintf("%s\n<native>", h.typ)
}

// Kind returns the value kind.
func (h *HostMap) Kind() types.Kind {
	return types.KindRef
}

// Type returns the value type.
func (h *HostMap) Type() types.Type {
	return h.typ
}

// Clone returns the VM map a copy of the Go value converts to.
func (h *HostMap) Clone(i *Interpreter) (*types.Map, error) {
	out, err := convert(i, h.registry, h.copy, h.ptr)
	if err != nil {
		return nil, err
	}
	m, ok := out.(*types.Map)
	if !ok {
		return nil, ErrTypeMismatch
	}
	return m, nil
}

// String returns the textual representation.
func (h *HostMap) String() string {
	return fmt.Sprintf("%s\n<native>", h.typ)
}

// write puts vals into the elements starting at at, converting every one before
// it writes any, so a failure writes nothing.
func (h *HostArray) write(i *Interpreter, at int, vals []types.Boxed) error {
	base, size := h.bounds(h.ptr)
	if at < 0 || at+len(vals) > size {
		return ErrIndexOutOfRange
	}
	entries, err := h.entries(i, vals)
	if err != nil {
		return err
	}
	for k, entry := range entries {
		reflect.NewAt(entry.Type(), unsafe.Add(base, uintptr(at+k)*h.stride)).Elem().Set(entry)
	}
	return nil
}

// entries converts vals to Go elements.
func (h *HostArray) entries(i *Interpreter, vals []types.Boxed) ([]reflect.Value, error) {
	entries := make([]reflect.Value, len(vals))
	for k, val := range vals {
		entry, err := decode(i, h.registry, h.elem.set, h.rtyp.Elem(), val)
		if err != nil {
			return nil, err
		}
		entries[k] = entry
	}
	return entries, nil
}

// slice addresses the Go slice through the variable the view holds, so a slice
// that append reallocated is the one the next access reaches. A Go array has no
// header to rewrite and reports false.
func (h *HostArray) slice() (reflect.Value, bool) {
	if h.rtyp.Kind() != reflect.Slice {
		return reflect.Value{}, false
	}
	return reflect.NewAt(h.rtyp, h.ptr).Elem(), true
}

// value addresses the Go map through the variable the view holds, so a map the
// Go side replaced is the one every access reaches.
func (h *HostMap) value() reflect.Value {
	return reflect.NewAt(h.rtyp, h.ptr).Elem()
}

// accepts reports whether the Go map can hold key: one it copies is a value, and
// a pointer to an object with both forms equals none.
func (h *HostMap) accepts(i *Interpreter, key types.Boxed) bool {
	if key.ByValue() || !copied(h.rtyp.Key()) || key.IsRef() && !i.heap.Alive(key.Ref()) {
		return true
	}
	pointer, value := i.heap.Forms(key)
	return !pointer || !value
}

// key decodes a VM key into the Go key type, which is what makes a key the
// guest computed find the entry the Go side stored.
func (h *HostMap) key(i *Interpreter, key types.Boxed) (reflect.Value, error) {
	return decode(i, h.registry, h.index, h.rtyp.Key(), key)
}

// convert reads the Go value at p through one compiled conversion. A word it
// returns comes with a reference; one that failed leaves the heap as it found it.
func convert[T types.Value](i *Interpreter, r *Registry, run func(*Encoder, unsafe.Pointer) (T, error), p unsafe.Pointer) (T, error) {
	e := r.encoder(i)
	// Deferred, so that a copy whose key comparison panics releases what it took.
	defer func() {
		e.release()
		i.enc = e
	}()
	out, err := run(e, p)
	if err != nil {
		var zero T
		out = zero
	} else if word, ok := any(out).(types.Boxed); ok {
		i.heap.Retain(word)
	}
	return out, err
}

// decode writes a VM value into a fresh Go value of type t, for a destination
// the view has no address for: a Go map entry, or an element append has yet to
// make room for.
func decode(i *Interpreter, r *Registry, set UnmarshalerFunc, t reflect.Type, val types.Boxed) (reflect.Value, error) {
	out := reflect.New(t)
	if err := assign(i, r, set, val, out.UnsafePointer()); err != nil {
		return reflect.Value{}, err
	}
	return out.Elem(), nil
}

// assign writes a VM value into the live Go value at p.
func assign(i *Interpreter, r *Registry, set UnmarshalerFunc, val types.Boxed, p unsafe.Pointer) error {
	value, err := standalone(i, val)
	if err != nil {
		return err
	}
	d := r.decoder(i)
	err = set(d, value, p)
	i.dec = d
	return err
}

// hosting reports the Go value val stands for, when val is a host value over
// rtyp. It is how a conversion recovers the value it handed the VM, including
// the unexported state no VM representation carries.
func hosting(val types.Value, rtyp reflect.Type) (unsafe.Pointer, bool) {
	switch h := val.(type) {
	case *HostStruct:
		if h.rtyp == rtyp {
			return h.ptr, true
		}
	case *HostArray:
		if h.rtyp == rtyp {
			return h.ptr, true
		}
	case *HostMap:
		if h.rtyp == rtyp {
			return h.ptr, true
		}
	}
	return nil, false
}
