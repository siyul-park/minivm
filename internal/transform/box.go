package transform

import (
	"fmt"
	"slices"

	"github.com/siyul-park/minivm/internal/graph"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/types"
)

// BoxPass boxes the raw i64 results a return or complete terminator hands
// its caller, and the raw i64 operands a suspension hands its continuation's
// image, as references. A wide i64's box can be refused, which deopts at
// the state it was taken in: each box gets a state of its own naming the
// earlier boxes as owned operands, so the interpreter finishes the return
// holding, and releasing, every cell already made.
//
// It runs after every pass that can leave a raw i64 at a terminator (a
// promoted any local reaches a return raw).
type BoxPass struct {
	kinds []types.Kind
}

var _ pass.Pass[*ssa.Function] = (*BoxPass)(nil)

// NewBoxPass returns the pass for a function whose results travel as kinds
// when it has any: a return keeps result i raw unless kinds[i] is a
// reference. A function with no such kinds has every result boxed, as a
// complete terminator always does.
func NewBoxPass(kinds []types.Kind) *BoxPass {
	return &BoxPass{kinds: kinds}
}

// Run applies the pass to one SSA function.
func (p *BoxPass) Run(_ *pass.Manager, function *ssa.Function) (bool, error) {
	changed := false
	r := newRebuilder(function)
	states := map[ssa.Value]ssa.Operation{}
	for _, block := range graph.Order(function) {
		id := r.open(block)
		b := function.Block(block)
		for _, operation := range b.Operations {
			operation = r.operation(operation)
			operation = r.define(operation)
			if operation.Op == ssa.OpState {
				states[operation.Results[0]] = operation
			}
			r.builder.Add(id, operation)
		}
		term := r.terminator(b.Terminator)
		if term.Term == ssa.TermReturn || term.Term == ssa.TermComplete || term.Term == ssa.TermSuspend {
			boxed, err := p.box(r, id, function, states, &term)
			if err != nil {
				return false, err
			}
			changed = changed || boxed
		}
		r.builder.Term(id, term)
	}
	if !changed {
		return true, nil
	}
	*function = *r.builder.Build()
	return false, nil
}

// box replaces each i64 argument of term the terminator boxes by an owned box
// taken at its own state, and reports whether it boxed any.
func (p *BoxPass) box(r *rebuilder, id int, function *ssa.Function, states map[ssa.Value]ssa.Operation, term *ssa.Terminator) (bool, error) {
	var at []int
	for i, arg := range term.Args {
		stays := term.Term == ssa.TermReturn && len(p.kinds) > 0 && p.kinds[i] != types.KindRef
		if r.builder.Type(arg) == ssa.TypeI64 && !stays {
			at = append(at, i)
		}
	}
	if len(at) == 0 {
		return false, nil
	}
	state, ok := states[term.State]
	if !ok || len(state.Frames) == 0 {
		return false, fmt.Errorf("%w: terminator state of %s", ErrUnsupported, function.Name())
	}
	state.Frames = slices.Clone(state.Frames)
	top := &state.Frames[len(state.Frames)-1]
	top.Stack, top.Locals = slices.Clone(top.Stack), slices.Clone(top.Locals)
	first := len(top.Stack) - len(term.Args)
	if first < 0 {
		return false, fmt.Errorf("%w: terminator state of %s", ErrUnsupported, function.Name())
	}
	for i, arg := range term.Args {
		if top.Stack[first+i].Value != arg {
			return false, fmt.Errorf("%w: terminator state of %s", ErrUnsupported, function.Name())
		}
	}
	args := slices.Clone(term.Args)
	for _, i := range at {
		before := state
		before.Frames = slices.Clone(state.Frames)
		before.Frames[len(before.Frames)-1].Stack = slices.Clone(top.Stack)
		before.Frames[len(before.Frames)-1].Locals = slices.Clone(top.Locals)
		before.Results = []ssa.Value{r.builder.Value(ssa.TypeState)}
		r.builder.Add(id, before)
		box := r.builder.Value(ssa.TypeRef)
		r.builder.Add(id, ssa.Operation{Op: ssa.OpBox, Args: []ssa.Value{args[i]}, State: before.Results[0], Results: []ssa.Value{box}})
		top.Stack[first+i] = ssa.Operand{Value: box, Owned: true}
		args[i] = box
	}
	state.Results = []ssa.Value{r.builder.Value(ssa.TypeState)}
	r.builder.Add(id, state)
	term.Args, term.State = args, state.Results[0]
	return true, nil
}
