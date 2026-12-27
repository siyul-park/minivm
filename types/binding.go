package types

// binding ties a container to the heap its words refer to.
type binding struct {
	heap *Heap
}

// Heap returns the heap the container is bound to.
func (b *binding) Heap() *Heap {
	return b.heap
}
