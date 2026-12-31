package transform

import (
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/pass"
)

// DCEPass removes unreachable blocks, dead pure operations and block params
// nothing reads.
type DCEPass struct{}

var _ pass.Pass[*ssa.Function] = (*DCEPass)(nil)

// NewDCEPass returns the pass.
func NewDCEPass() *DCEPass {
	return &DCEPass{}
}

// Run applies the pass to one SSA function.
func (p *DCEPass) Run(m *pass.Manager, function *ssa.Function) (pass.Preserved, error) {
	blocks := m.Get(ssa.Order, function)
	live, params := marked(m, function, blocks)

	r := newRebuilder(function)
	changed := len(blocks) != function.Len()
	for _, block := range blocks {
		id := r.block(block)
		for _, param := range function.Block(block).Params {
			if !params[param] {
				changed = true
				continue
			}
			r.alias(param, r.builder.Param(id, function.Type(param)))
		}
		b := function.Block(block)
		for i, operation := range b.Operations {
			if !live[ssa.Definition{Block: block, Index: i}] {
				changed = true
				continue
			}
			r.builder.Add(id, r.define(r.operation(operation)))
		}
		r.builder.Term(id, r.prune(b.Terminator, func(param ssa.Value) bool { return !params[param] }))
	}

	if !changed {
		return pass.All, nil
	}
	return replace(function, r.builder.Build()), nil
}

// marked returns the live operations and the live block params. An entry
// param is always live; any other is live when an operation, a terminator or a
// live param's incoming edge reads it.
func marked(m *pass.Manager, function *ssa.Function, blocks []int) (map[ssa.Definition]bool, map[ssa.Value]bool) {
	definitions, incoming := m.Get(ssa.Definitions, function), m.Get(ssa.Incoming, function)
	params := map[ssa.Value]bool{}
	for _, param := range function.Block(0).Params {
		params[param] = true
	}
	live := map[ssa.Definition]bool{}
	var queue []ssa.Value
	push := func(v ssa.Value) {
		if v != ssa.NoValue {
			queue = append(queue, v)
		}
	}
	mark := func(s ssa.Definition, operation ssa.Operation) {
		if live[s] {
			return
		}
		live[s] = true
		for _, v := range operation.Uses() {
			push(v)
		}
	}

	for _, b := range blocks {
		block := function.Block(b)
		for i, operation := range block.Operations {
			effectful := false
			switch operation.Op {
			case ssa.OpConst, ssa.OpLoad, ssa.OpState, ssa.OpArrayView, ssa.OpArrayBound:
			default:
				effectful = !operation.Pure() || operation.Traps()
			}
			if effectful {
				mark(ssa.Definition{Block: b, Index: i}, operation)
			}
		}
		for _, a := range block.Terminator.Args {
			push(a)
		}
		push(block.Terminator.State)
	}
	for i := range function.Block(0).Params {
		for _, e := range incoming[0] {
			push(e.Args[i])
		}
	}

	for len(queue) > 0 {
		v := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		at := definitions[v]
		if at.Index >= 0 {
			mark(at, function.Block(at.Block).Operations[at.Index])
			continue
		}
		if !params[v] {
			params[v] = true
			for _, e := range incoming[at.Block] {
				push(e.Args[^at.Index])
			}
		}
	}
	return live, params
}
