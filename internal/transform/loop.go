package transform

import (
	"github.com/siyul-park/minivm/internal/graph"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/pass"
)

// nest is one function's natural loops with the definitions its loop passes
// read.
type nest struct {
	function    *ssa.Function
	dominance   *graph.Dominance
	loops       []graph.Loop
	definitions []ssa.Definition
}

// site is a position in a block: the operation, or the param, at index.
type site struct {
	block int
	index int
}

func newNest(m *pass.AnalysisManager, function *ssa.Function) *nest {
	return &nest{function: function, dominance: ssa.Dominance.Get(m, function), loops: ssa.Loops.Get(m, function), definitions: ssa.Definitions.Get(m, function)}
}

// op is the operation that defines v.
func (n *nest) op(v ssa.Value) (ssa.Operation, bool) {
	at := n.definitions[v]
	if at.Block < 0 || at.Index < 0 {
		return ssa.Operation{}, false
	}
	return n.function.Block(at.Block).Operations[at.Index], true
}

// inlet is the deopt state at loop header's entry, as seen from preheader:
// the state of header's first operation that has one, with header's params
// replaced by preheader's edge arguments. It fails when an effect precedes
// that operation in header or the state names a value invariant rejects.
func inlet(function *ssa.Function, definitions []ssa.Definition, header, preheader int, invariant func(ssa.Value) bool) ([]ssa.Frame, bool) {
	block := function.Block(header)
	args := map[ssa.Value]ssa.Value{}
	for i, param := range block.Params {
		args[param] = function.Block(preheader).Terminator.Edges[0].Args[i]
	}
	at := ssa.NoValue
	for _, operation := range block.Operations {
		if operation.State != ssa.NoValue {
			at = operation.State
			break
		}
		if operation.Op != ssa.OpConst && operation.Op != ssa.OpLoad && operation.Op != ssa.OpState {
			return nil, false
		}
	}
	if at == ssa.NoValue {
		return nil, false
	}
	s := definitions[at]
	state := function.Block(s.Block).Operations[s.Index]
	var ok bool
	substitute := func(v ssa.Value) (ssa.Value, bool) {
		if arg, ok := args[v]; ok {
			return arg, true
		}
		return v, invariant(v)
	}
	frames := make([]ssa.Frame, len(state.Frames))
	for i, frame := range state.Frames {
		stack := make([]ssa.Operand, len(frame.Stack))
		for j, operand := range frame.Stack {
			if stack[j].Value, ok = substitute(operand.Value); !ok {
				return nil, false
			}
			stack[j].Owned = operand.Owned
		}
		locals := make([]ssa.Local, len(frame.Locals))
		for j, local := range frame.Locals {
			if locals[j].Value, ok = substitute(local.Value); !ok {
				return nil, false
			}
			locals[j].Index = local.Index
		}
		frame.Stack, frame.Locals = stack, locals
		frames[i] = frame
	}
	return frames, true
}
