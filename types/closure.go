package types

import "slices"

// Closure is a function reference bound to its captured upvalues.
type Closure struct {
	Typ    *FunctionType
	Fn     Ref
	Upvals []Boxed
}

var _ Traceable = (*Closure)(nil)

// NewClosure returns a closure in heap over the function at ref fn that stores
// upvals, borrowing each as a container does. A nil typ becomes the empty
// function type.
func NewClosure(heap *Heap, typ *FunctionType, fn Ref, upvals ...Boxed) *Closure {
	if typ == nil {
		typ = &FunctionType{}
	}
	heap.Retain(BoxRef(int(fn)))
	for _, u := range upvals {
		heap.Retain(u)
	}
	return &Closure{Typ: typ, Fn: fn, Upvals: slices.Clone(upvals)}
}

func (c *Closure) Kind() Kind {
	return KindRef
}

func (c *Closure) Type() Type {
	return c.Typ
}

func (c *Closure) Refs(dst []Ref) []Ref {
	dst = append(dst, c.Fn)
	for _, u := range c.Upvals {
		if u.Kind() == KindRef {
			dst = append(dst, Ref(u.Ref()))
		}
	}
	return dst
}

func (c *Closure) String() string {
	return c.Typ.String()
}
