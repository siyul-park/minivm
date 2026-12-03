package transform

import (
	"github.com/siyul-park/minivm/internal/graph"
	"github.com/siyul-park/minivm/internal/ssa"
)

// deduplicate replaces an operation by the value of an equal one that
// dominates it. proofs, when set, names a fact the edge from block to its
// dominator-tree child proves: the key an operation of the child's subtree
// matches and the rebuilt value it then equals.
func deduplicate(function *ssa.Function, key func(*ssa.Function, ssa.Operation) (string, bool), proofs func(r *rebuilder, block, child int) (string, ssa.Value, bool)) (*ssa.Function, bool) {
	children := graph.NewDominance(function).Children()

	r := newRebuilder(function)
	table := map[string][]ssa.Value{}
	changed := false

	var walk func(block int)
	walk = func(block int) {
		id := r.open(block)
		b := function.Block(block)

		var pushed []string
		for _, operation := range b.Operations {
			operation = r.operation(operation)
			k, keyed := key(function, operation)
			if rep, seen := table[k]; keyed && seen {
				for i, old := range operation.Results {
					r.alias(old, rep[i])
				}
				changed = true
				continue
			}
			operation = r.define(operation)
			r.builder.Add(id, operation)
			if keyed {
				table[k] = operation.Results
				pushed = append(pushed, k)
			}
		}
		r.builder.Term(id, r.terminator(b.Terminator))

		for _, c := range children[block] {
			k, rep, proven := "", ssa.NoValue, false
			if proofs != nil {
				k, rep, proven = proofs(r, block, c)
				_, seen := table[k]
				proven = proven && !seen
			}
			if proven {
				table[k] = []ssa.Value{rep}
			}
			walk(c)
			if proven {
				delete(table, k)
			}
		}
		for _, k := range pushed {
			delete(table, k)
		}
	}
	walk(0)

	return r.builder.Build(), changed
}
