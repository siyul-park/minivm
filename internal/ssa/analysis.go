package ssa

import (
	"github.com/siyul-park/minivm/internal/graph"
	"github.com/siyul-park/minivm/pass"
)

// The analyses of a function. A result is read-only.
var (
	// Order is the reachable blocks in reverse postorder.
	Order = &pass.Analysis[*Function, []int]{Run: func(_ *pass.Manager, f *Function) []int { return graph.Order(f) }}
	// Dominance is the dominator tree.
	Dominance = &pass.Analysis[*Function, *graph.Dominance]{Run: func(m *pass.Manager, f *Function) *graph.Dominance {
		return graph.NewDominance(f, Order.Get(m, f))
	}}
	// Loops are the natural loops.
	Loops = &pass.Analysis[*Function, []graph.Loop]{Run: func(m *pass.Manager, f *Function) []graph.Loop {
		return graph.Loops(f, Dominance.Get(m, f))
	}}
)
