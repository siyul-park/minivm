// Package graph computes architecture- and IR-neutral flow-graph facts
// over caller-supplied directed graphs.
package graph

import "slices"

// Graph is a directed graph whose nodes are the dense integers
// [0, Len()), node 0 being the entry every query is computed from. A caller
// adapts its own node type by implementing these three methods directly on it,
// so no per-query adapter allocates.
type Graph interface {
	// Len returns the number of nodes.
	Len() int
	// Succ returns node's successors.
	Succ(node int) []int
	// Pred returns node's predecessors.
	Pred(node int) []int
}

// Equal reports whether a and b have the same nodes and edges.
func Equal(a, b Graph) bool {
	if a.Len() != b.Len() {
		return false
	}
	for node := range a.Len() {
		if !slices.Equal(a.Succ(node), b.Succ(node)) {
			return false
		}
	}
	return true
}
