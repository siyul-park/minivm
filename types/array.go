package types

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

// TypedArray is a dense array of a primitive element type.
type TypedArray[T Scalar] []T

// Array is a heap array of boxed elements of a reference element type. An array
// of a scalar element type is a TypedArray.
//
// An Array, a Struct, and a Map own the references their words hold and count
// them themselves. A method borrows every word it is given: it retains what it
// stores and, once the change is complete, releases what the change removed. A
// word a method returns is lent while the container still holds it; a word it
// holds no longer comes with its reference. Null is not counted.
type Array struct {
	Typ   *ArrayType
	elems []Boxed
	binding
}

// ArrayLiteral is an unmaterialized recursive array constant.
type ArrayLiteral struct {
	Typ   *ArrayType
	Elems []Value
}

// ArrayType is the type of arrays with elements of type Elem.
type ArrayType struct {
	Elem     Type
	ElemKind Kind
}

var errScalarArray = errors.New("types: an array of a scalar element type is a TypedArray")

var (
	typeI1Array  = NewArrayType(TypeI1())
	typeI8Array  = NewArrayType(TypeI8())
	typeI32Array = NewArrayType(TypeI32())
	typeI64Array = NewArrayType(TypeI64())
	typeF32Array = NewArrayType(TypeF32())
	typeF64Array = NewArrayType(TypeF64())
)

var _ Value = TypedArray[bool](nil)

var _ Value = TypedArray[int8](nil)

var _ Value = TypedArray[int32](nil)

var _ Value = TypedArray[int64](nil)

var _ Value = TypedArray[float32](nil)

var _ Value = TypedArray[float64](nil)

var _ Value = (*ArrayLiteral)(nil)

var _ Traceable = (*Array)(nil)

var _ Type = (*ArrayType)(nil)

// TypeI1Array returns the array type with i1 elements.
func TypeI1Array() *ArrayType {
	return typeI1Array
}

// TypeI8Array returns the array type with i8 elements.
func TypeI8Array() *ArrayType {
	return typeI8Array
}

// TypeI32Array returns the array type with i32 elements.
func TypeI32Array() *ArrayType {
	return typeI32Array
}

// TypeI64Array returns the array type with i64 elements.
func TypeI64Array() *ArrayType {
	return typeI64Array
}

// TypeF32Array returns the array type with f32 elements.
func TypeF32Array() *ArrayType {
	return typeF32Array
}

// TypeF64Array returns the array type with f64 elements.
func TypeF64Array() *ArrayType {
	return typeF64Array
}

// NewArray returns an array of type typ in heap holding size null elements. The
// element type of typ MUST be a reference type: NewArray panics for a scalar one,
// whose arrays are TypedArrays. It takes a header and storage heap kept for reuse.
func NewArray(heap *Heap, typ *ArrayType, size int) *Array {
	if typ.ElemKind != KindRef {
		panic(errScalarArray)
	}
	a, ok := heap.arrays.get()
	if !ok {
		a = &Array{binding: binding{heap}}
	}
	a.Typ = typ
	if cap(a.elems) < size {
		a.elems = make([]Boxed, size)
	} else {
		a.elems = a.elems[:size]
	}
	for i := range a.elems {
		a.elems[i] = BoxedNull
	}
	return a
}

// NewArrayType returns the array type with element type elem.
func NewArrayType(elem Type) *ArrayType {
	return &ArrayType{Elem: elem, ElemKind: elem.Kind()}
}

// Len returns the number of elements.
func (a TypedArray[T]) Len() int {
	return len(a)
}

// Len returns the number of elements.
//
//gcassert:inline
func (a *Array) Len() int {
	return len(a.elems)
}

// Index returns element i, lent.
//
//gcassert:inline
func (a *Array) Index(i int) Boxed {
	return a.elems[i]
}

// SetIndex stores v as element i.
func (a *Array) SetIndex(i int, v Boxed) {
	a.heap.Release(a.SwapIndex(i, v))
}

// SwapIndex stores v as element i and returns the word it replaced, with its
// reference.
//
//gcassert:inline
func (a *Array) SwapIndex(i int, v Boxed) Boxed {
	old := a.elems[i]
	a.heap.Retain(v)
	a.elems[i] = v
	return old
}

// Fill stores v in the n elements from index from. It does nothing when n is
// not positive.
func (a *Array) Fill(v Boxed, from, n int) {
	if n <= 0 {
		return
	}
	window := a.window(from, n)
	var local [8]Boxed
	old := replaced(local[:0], window)
	if owns(v) {
		a.heap.Inc(v.Ref(), n)
	}
	for i := range window {
		window[i] = v
	}
	for _, w := range old {
		a.heap.Release(w)
	}
}

// Copy stores the n elements of src from index from in a from index at. src
// may be a itself, and MUST be of a's heap. Both windows MUST lie inside their
// array's length. It does nothing when n is not positive.
func (a *Array) Copy(at int, src *Array, from, n int) {
	if n <= 0 {
		return
	}
	words, dst := src.window(from, n), a.window(at, n)
	var local [8]Boxed
	old := replaced(local[:0], dst)
	for _, w := range words {
		a.heap.Retain(w)
	}
	copy(dst, words)
	for _, w := range old {
		a.heap.Release(w)
	}
}

// Append stores vs after the last element.
func (a *Array) Append(vs ...Boxed) {
	for _, v := range vs {
		a.heap.Retain(v)
	}
	a.elems = append(a.elems, vs...)
}

// Delete removes element i and shifts the later elements left. The vacated
// word becomes null.
func (a *Array) Delete(i int) {
	old := a.elems[i]
	n := len(a.elems) - 1
	copy(a.elems[i:], a.elems[i+1:])
	a.elems[n] = BoxedNull
	a.elems = a.elems[:n]
	a.heap.Release(old)
}

// Kind returns KindRef.
func (a TypedArray[T]) Kind() Kind {
	return KindRef
}

// Type returns the array type matching the element type.
func (a TypedArray[T]) Type() Type {
	var zero T
	switch any(zero).(type) {
	case bool:
		return TypeI1Array()
	case int8:
		return TypeI8Array()
	case int32:
		return TypeI32Array()
	case int64:
		return TypeI64Array()
	case float32:
		return TypeF32Array()
	default:
		return TypeF64Array()
	}
}

// Clone returns a copy of a with its own backing storage.
func (a TypedArray[T]) Clone() TypedArray[T] {
	return slices.Clone(a)
}

func (a TypedArray[T]) String() string {
	return formatSlice(a.Type(), len(a), func(i int) string { return fmt.Sprint(a[i]) })
}

func (a *Array) Kind() Kind {
	return KindRef
}

func (a *Array) Type() Type {
	return a.Typ
}

func (a *Array) Refs(dst []Ref) []Ref {
	for _, e := range a.elems {
		if e.Kind() == KindRef {
			dst = append(dst, Ref(e.Ref()))
		}
	}
	return dst
}

// Clone returns a copy of a in the same heap with its own element slice.
func (a *Array) Clone() *Array {
	c := &Array{Typ: a.Typ, binding: a.binding}
	c.Append(a.elems...)
	return c
}

func (a *Array) String() string {
	return formatSlice(a.Type(), len(a.elems), func(i int) string { return a.elems[i].String() })
}

// Kind reports the reference kind.
func (a *ArrayLiteral) Kind() Kind {
	return KindRef
}

// Type returns the array literal type.
func (a *ArrayLiteral) Type() Type {
	return a.Typ
}

// String returns the canonical array literal.
func (a *ArrayLiteral) String() string {
	return formatSlice(a.Type(), len(a.Elems), func(i int) string { return a.Elems[i].String() })
}

func (t *ArrayType) Kind() Kind {
	return KindRef
}

func (t *ArrayType) Cast(other Type) bool {
	return t.Equals(other)
}

func (t *ArrayType) Equals(other Type) bool {
	if t == other {
		return true
	}
	if o, ok := other.(*ArrayType); ok {
		return t.Elem.Equals(o.Elem)
	}
	return false
}

func (t *ArrayType) String() string {
	return "[]" + t.Elem.String()
}

func (a *Array) clone() Value {
	return a.Clone()
}

// window returns the elements [from, from+n), panicking like Go when the range
// leaves the array's length. Clamping the capacity first makes the slice bounds
// the array's length rather than its backing storage.
func (a *Array) window(from, n int) []Boxed {
	return a.elems[:a.Len():a.Len()][from : from+n]
}

func formatSlice(typ Type, n int, elem func(int) string) string {
	var sb strings.Builder
	sb.WriteString(typ.String())
	sb.WriteByte('{')
	for i := range n {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(elem(i))
	}
	sb.WriteByte('}')
	return sb.String()
}

// word returns element i as a scalar struct field stores it.
func (a TypedArray[T]) word(i int) uint64 {
	switch v := any(a[i]).(type) {
	case bool:
		if v {
			return 1
		}
		return 0
	case int8:
		return uint64(uint8(v))
	case int32:
		return uint64(uint32(v))
	case int64:
		return uint64(v)
	case float32:
		return uint64(math.Float32bits(v))
	default:
		return math.Float64bits(v.(float64))
	}
}

func (a TypedArray[T]) clone() Value {
	return a.Clone()
}

// replaced appends the words of window that a owns a reference in to dst.
func replaced(dst []Boxed, window []Boxed) []Boxed {
	for _, w := range window {
		if owns(w) {
			dst = append(dst, w)
		}
	}
	return dst
}

// owns reports whether releasing w changes a count: w is a reference but not
// null.
func owns(w Boxed) bool {
	return w.Kind() == KindRef && w.Ref() != 0
}
