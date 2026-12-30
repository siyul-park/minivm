package transform

import (
	"fmt"

	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/pass"
)

// CSEPass removes each pure computation and guard that a dominating equal one
// makes redundant: one walk over the dominator tree with a scoped table, as
// LLVM's EarlyCSE does.
type CSEPass struct{}

var _ pass.Pass[*ssa.Function] = (*CSEPass)(nil)

// NewCSEPass returns the pass.
func NewCSEPass() *CSEPass {
	return &CSEPass{}
}

// Run applies the pass to one SSA function.
func (p *CSEPass) Run(m *pass.Manager, function *ssa.Function) (pass.Preserved, error) {
	children := m.Get(ssa.Dominance, function).Children()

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
			k, keyed := cseKey(function, operation)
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
			walk(c)
		}
		for _, k := range pushed {
			delete(table, k)
		}
	}
	walk(0)

	if !changed {
		return pass.All, nil
	}
	return replace(function, r.builder.Build()), nil
}

// cseKey identifies what operation computes, or what it proves when it is a
// guard, so an equal one a block dominates is redundant.
func cseKey(function *ssa.Function, operation ssa.Operation) (string, bool) {
	switch operation.Op {
	case ssa.OpConst:
		return fmt.Sprintf("const %s %d", function.Type(operation.Results[0]), operation.Const), true
	case ssa.OpGuardKind:
		return fmt.Sprintf("kind %d %s", operation.Args[0], function.Type(operation.Results[0])), true
	case ssa.OpGuardShape:
		return fmt.Sprintf("shape %d %+v", operation.Args[0], operation.Shape), true
	case ssa.OpGuardBounds:
		return fmt.Sprintf("bounds %d %d", operation.Args[0], operation.Args[1]), true
	case ssa.OpGuardValue:
		return fmt.Sprintf("value %d %d", operation.Args[0], operation.Args[1]), true
	default:
		if operation.Op == ssa.OpExec || operation.Op.Data() {
			return pure(function, operation)
		}
		return "", false
	}
}

// pure keys a pure computation by what decides its results: its operation,
// condition, operands, and the types it yields, since a conversion differs from
// another by its result type alone.
func pure(function *ssa.Function, operation ssa.Operation) (string, bool) {
	if !operation.Pure() {
		return "", false
	}
	args := operation.Args
	if commutative(operation) && len(args) == 2 && args[0] > args[1] {
		args = []ssa.Value{args[1], args[0]}
	}
	results := make([]ssa.Type, len(operation.Results))
	for i, v := range operation.Results {
		results[i] = function.Type(v)
	}
	return fmt.Sprintf("%s %d %s %v %v", operation.Op, operation.Code, operation.Cond, args, results), true
}
