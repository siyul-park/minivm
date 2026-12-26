package ssa

import (
	"github.com/siyul-park/minivm/internal/graph"
	"github.com/siyul-park/minivm/pass"
)

// Definition is where a value is defined: the operation at Index of Block, or
// the param at ^Index, which is negative. Block is -1 for no definition.
type Definition struct {
	Block, Index int
}

// The analyses of a function. A result is read-only.
var (
	// Order is the reachable blocks in reverse postorder.
	Order = &pass.Analysis[*Function, []int]{CFG: true, Run: func(_ *pass.AnalysisManager, f *Function) []int { return graph.Order(f) }}
	// Dominance is the dominator tree.
	Dominance = &pass.Analysis[*Function, *graph.Dominance]{CFG: true, Run: func(m *pass.AnalysisManager, f *Function) *graph.Dominance {
		return graph.NewDominance(f, Order.Get(m, f))
	}}
	// Loops are the natural loops.
	Loops = &pass.Analysis[*Function, []graph.Loop]{CFG: true, Run: func(m *pass.AnalysisManager, f *Function) []graph.Loop {
		return graph.Loops(f, Dominance.Get(m, f))
	}}
	// Definitions are the definitions of the values, by value.
	Definitions = &pass.Analysis[*Function, []Definition]{Run: func(_ *pass.AnalysisManager, f *Function) []Definition { return newDefinitions(f) }}
	// Incoming are the edges into each block, by block.
	Incoming = &pass.Analysis[*Function, [][]Edge]{Run: func(_ *pass.AnalysisManager, f *Function) [][]Edge { return newIncoming(f) }}
)

func newDefinitions(f *Function) []Definition {
	out := make([]Definition, f.Values())
	for v := range out {
		out[v].Block, out[v].Index = -1, -1
	}
	for id, block := range f.blocks {
		for i, v := range block.Params {
			out[v] = Definition{id, ^i}
		}
		for i, operation := range block.Operations {
			for _, v := range operation.Results {
				out[v] = Definition{id, i}
			}
		}
	}
	return out
}

func newIncoming(f *Function) [][]Edge {
	out := make([][]Edge, f.Len())
	for _, block := range f.blocks {
		for _, edge := range block.Terminator.Edges {
			out[edge.Block] = append(out[edge.Block], edge)
		}
	}
	return out
}
