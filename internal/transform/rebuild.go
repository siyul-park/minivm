package transform

import (
	"github.com/siyul-park/minivm/internal/graph"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/pass"
)

type rebuilder struct {
	from    *ssa.Function
	builder *ssa.Builder
	blocks  map[int]int
	values  map[ssa.Value]ssa.Value
}

func newRebuilder(function *ssa.Function) *rebuilder {
	builder := ssa.New(function.Name())
	builder.Entry(function.Entry())
	return &rebuilder{
		from:    function,
		builder: builder,
		blocks:  map[int]int{},
		values:  map[ssa.Value]ssa.Value{},
	}
}

// splice emits the CALL operation as body in the rebuilt function: id jumps
// to the body's entry, every return jumps to a join whose params are the
// CALL's results, and the join is the block the caller's code continues in.
// Each body operation that has a state takes the CALL's, and each jump
// splice makes takes its source; the rest keep the body's.
func (r *rebuilder) splice(id int, call ssa.Operation, body *ssa.Function) int {
	args, state := r.list(call.Args), r.value(call.State)
	r.builder.At(call.Source)
	join := r.builder.Block()
	for _, result := range call.Results {
		r.alias(result, r.builder.Param(join, r.from.Type(result)))
	}

	inner := &rebuilder{from: body, builder: r.builder, blocks: map[int]int{}, values: map[ssa.Value]ssa.Value{}}
	r.builder.Term(id, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: inner.block(0)}}})
	for _, block := range graph.Order(body) {
		at := inner.open(block)
		b := body.Block(block)
		for _, operation := range b.Operations {
			switch {
			case operation.Op == ssa.OpState:
				continue
			case operation.Op == ssa.OpLoad:
				if operation.Slot.Index < len(args)-1 {
					inner.alias(operation.Results[0], args[operation.Slot.Index])
					continue
				}
				operation = ssa.Operation{Op: ssa.OpConst, Results: operation.Results, Source: operation.Source}
			}
			held := operation.State != ssa.NoValue
			operation = inner.operation(operation)
			if held {
				operation.State = state
			}
			r.builder.Add(at, inner.define(operation))
		}
		term := inner.terminator(b.Terminator)
		term.State = ssa.NoValue
		if term.Term == ssa.TermReturn {
			term = ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: join, Args: term.Args}}, Source: call.Source}
		}
		r.builder.Term(at, term)
	}
	return join
}

// open returns block's id in the rebuilt function, declaring its params.
func (r *rebuilder) open(block int) int {
	id := r.block(block)
	for _, param := range r.from.Block(block).Params {
		r.alias(param, r.builder.Param(id, r.from.Type(param)))
	}
	return id
}

func (r *rebuilder) operation(operation ssa.Operation) ssa.Operation {
	if operation.Source != 0 {
		r.builder.At(operation.Source)
	}
	operation.Args = r.list(operation.Args)
	if len(operation.Frames) > 0 {
		frames := make([]ssa.Frame, len(operation.Frames))
		for i, frame := range operation.Frames {
			frame.Stack, frame.Locals = r.stack(frame.Stack), r.locals(frame.Locals)
			frames[i] = frame
		}
		operation.Frames = frames
	}
	operation.State = r.value(operation.State)
	return operation
}

func (r *rebuilder) stack(operands []ssa.Operand) []ssa.Operand {
	if len(operands) == 0 {
		return nil
	}
	out := make([]ssa.Operand, len(operands))
	for i, o := range operands {
		out[i] = ssa.Operand{Value: r.value(o.Value), Owned: o.Owned}
	}
	return out
}

func (r *rebuilder) locals(locals []ssa.Local) []ssa.Local {
	if len(locals) == 0 {
		return nil
	}
	out := make([]ssa.Local, len(locals))
	for i, l := range locals {
		out[i] = ssa.Local{Index: l.Index, Value: r.value(l.Value)}
	}
	return out
}

// prune is terminator without the edge args that feed a param dead reports.
func (r *rebuilder) prune(t ssa.Terminator, dead func(ssa.Value) bool) ssa.Terminator {
	term := r.terminator(t)
	for i, e := range t.Edges {
		var kept []ssa.Value
		for j, param := range r.from.Block(e.Block).Params {
			if !dead(param) {
				kept = append(kept, term.Edges[i].Args[j])
			}
		}
		term.Edges[i].Args = kept
	}
	return term
}

func (r *rebuilder) terminator(t ssa.Terminator) ssa.Terminator {
	if t.Source != 0 {
		r.builder.At(t.Source)
	}
	t.Args = r.list(t.Args)
	if len(t.Edges) > 0 {
		edges := make([]ssa.Edge, len(t.Edges))
		for i, e := range t.Edges {
			e.Block = r.block(e.Block)
			e.Args = r.list(e.Args)
			edges[i] = e
		}
		t.Edges = edges
	}
	t.State = r.value(t.State)
	return t
}

func (r *rebuilder) block(block int) int {
	if id, ok := r.blocks[block]; ok {
		return id
	}
	id := r.builder.Block()
	r.blocks[block] = id
	return id
}

func (r *rebuilder) list(values []ssa.Value) []ssa.Value {
	if len(values) == 0 {
		return nil
	}
	out := make([]ssa.Value, len(values))
	for i, value := range values {
		out[i] = r.value(value)
	}
	return out
}

func (r *rebuilder) value(value ssa.Value) ssa.Value {
	if value == ssa.NoValue {
		return ssa.NoValue
	}
	return r.values[value]
}

func (r *rebuilder) define(operation ssa.Operation) ssa.Operation {
	if len(operation.Results) == 0 {
		return operation
	}
	results := make([]ssa.Value, len(operation.Results))
	for i, old := range operation.Results {
		nv := r.builder.Value(r.from.Type(old))
		r.alias(old, nv)
		results[i] = nv
	}
	operation.Results = results
	return operation
}

func (r *rebuilder) alias(old, at ssa.Value) {
	r.values[old] = at
}

// replace puts next in function's place and reports what that preserves.
func replace(function, next *ssa.Function) pass.Preserved {
	preserved := pass.None
	if graph.Equal(function, next) {
		preserved = pass.CFG
	}
	*function = *next
	return preserved
}
