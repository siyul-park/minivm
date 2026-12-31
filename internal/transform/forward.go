package transform

import (
	"maps"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/pass"
)

// ForwardPass replaces a load of a slot by the value an earlier load read from
// it, or an earlier store wrote to it, when the slot is unchanged and the types
// agree. A stored i64 is not forwarded, because its load is guarded. A stored
// reference is forwarded only when refs is set: the slot owns it and a later
// load borrows it under the same rules, but bytecode would home the value in a
// second local beside the slot, where native code holds it in a register. A
// held local is dropped at a CALL.
type ForwardPass struct {
	refs bool
}

var _ pass.Pass[*ssa.Function] = (*ForwardPass)(nil)

var effects = [...]instr.Effect{
	ssa.SpaceLocal:  instr.Local,
	ssa.SpaceGlobal: instr.Global,
	ssa.SpaceUpval:  instr.Upval,
}

// NewForwardPass returns the pass, which forwards stored references when refs
// is set.
func NewForwardPass(refs bool) *ForwardPass {
	return &ForwardPass{refs: refs}
}

// Run applies the pass to one SSA function.
func (p *ForwardPass) Run(m *pass.Manager, function *ssa.Function) (pass.Preserved, error) {
	children := m.Get(ssa.Dominance, function).Children()

	r := newRebuilder(function)
	changed := false

	var walk func(block int, held map[ssa.Slot]ssa.Value)
	walk = func(block int, held map[ssa.Slot]ssa.Value) {
		id := r.open(block)
		b := function.Block(block)
		if len(function.Pred(block)) != 1 {
			clear(held)
		}

		for _, operation := range b.Operations {
			operation = r.operation(operation)
			switch operation.Op {
			case ssa.OpLoad:
				if at, ok := held[operation.Slot]; ok && r.builder.Type(at) == function.Type(operation.Results[0]) {
					r.alias(operation.Results[0], at)
					changed = true
					continue
				}
			case ssa.OpStore:
				delete(held, operation.Slot)
				// An i64 load carries a kind guard that the stored raw value
				// cannot satisfy, so only a scalar of another type is held.
				if at := operation.Args[0]; r.builder.Type(at) != ssa.TypeI64 && (p.refs || r.builder.Type(at) != ssa.TypeRef) {
					held[operation.Slot] = at
				}
			default:
				// Drop the held values the operation may overwrite. A local is
				// reloaded after a call: a load is cheaper than a value kept
				// live, and so spilled, across the call.
				maps.DeleteFunc(held, func(slot ssa.Slot, _ ssa.Value) bool {
					return operation.Writes()&effects[slot.Space] != 0 || slot.Space == ssa.SpaceLocal && operation.Op == ssa.OpCall
				})
			}
			operation = r.define(operation)
			if operation.Op == ssa.OpLoad {
				held[operation.Slot] = operation.Results[0]
			}
			r.builder.Add(id, operation)
		}
		r.builder.Term(id, r.terminator(b.Terminator))

		for _, child := range children[block] {
			walk(child, maps.Clone(held))
		}
	}
	walk(0, map[ssa.Slot]ssa.Value{})

	if !changed {
		return pass.All, nil
	}
	return replace(function, r.builder.Build()), nil
}
