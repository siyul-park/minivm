package transform

import (
	"slices"

	"github.com/siyul-park/minivm/internal/graph"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/pass"
)

// SplitPass splits a branch on the conjunction of two type tests into one
// branch per test, so each ends in a single test that bytecode emission fuses
// with the cast on its hit edge (BR_ON_CAST_FAIL). Both failures reach the one
// failing block, which takes no args. A test only reads the heap and never
// traps, so testing the second operand after the first hits changes no result.
// Each test's hit block takes the tested value as a param and casts it, and the
// first cast moves from the block both tests reach into the block the first
// test reaches. The pass applies only to a test `tests` fuses.
type SplitPass struct{}

// plan is one branch the pass rewrites, by the head block that ends in it.
// first and second index the tests of the head block in evaluation order,
// conjunct their int.and, and zero the comparison with zero that inverts it, or
// -1; hoist and cast index the casts of the first and second tested value in
// the block of the pass edge, which is taken when both tests hit.
type plan struct {
	head       int
	pass, fail ssa.Edge
	first      int
	second     int
	conjunct   int
	zero       int
	hoist      int
	cast       int
}

var _ pass.Pass[*ssa.Function] = (*SplitPass)(nil)

// NewSplitPass returns the pass.
func NewSplitPass() *SplitPass {
	return &SplitPass{}
}

// Run applies the pass to one SSA function.
func (p *SplitPass) Run(_ *pass.Manager, function *ssa.Function) (bool, error) {
	nest, read := newNest(function), readers(function)
	blocks := graph.Order(function)
	heads, passes, taken := map[int]plan{}, map[int]plan{}, map[int]bool{}
	for _, b := range blocks {
		s, ok := splits(nest, read, b)
		if !ok || taken[b] || taken[s.pass.Block] {
			continue
		}
		heads[b], passes[s.pass.Block], taken[b], taken[s.pass.Block] = s, s, true, true
	}
	if len(heads) == 0 {
		return true, nil
	}

	r := newRebuilder(function)
	for _, b := range blocks {
		id, block := r.open(b), function.Block(b)
		s, passing := passes[b]
		param := ssa.NoValue
		if passing {
			carried := function.Block(s.pass.Block).Operations[s.hoist].Results[0]
			r.alias(carried, r.builder.Param(id, function.Type(carried)))
			param = r.builder.Param(id, ssa.TypeRef)
		}
		if head, ok := heads[b]; ok {
			head.emit(r, id, function)
			continue
		}
		for i, operation := range block.Operations {
			switch {
			case passing && i == s.hoist:
				continue
			case passing && i == s.cast:
				operation = r.operation(operation)
				operation.Args[0] = param
			default:
				operation = r.operation(operation)
			}
			r.builder.Add(id, r.define(operation))
		}
		r.builder.Term(id, r.terminator(block.Terminator))
	}
	*function = *r.builder.Build()
	return false, nil
}

// emit writes the head block as r's block id: its operations but the tests and
// what combined them, then the first test and a branch to a block that casts
// the first tested value, tests the second, and branches to the pass block.
func (s plan) emit(r *rebuilder, id int, function *ssa.Function) {
	block := function.Block(s.head)
	for i, operation := range block.Operations {
		if i != s.first && i != s.second && i != s.conjunct && i != s.zero {
			r.builder.Add(id, r.define(r.operation(operation)))
		}
	}
	first, second := block.Operations[s.first], block.Operations[s.second]
	r.builder.Add(id, r.define(r.operation(first)))

	mid := r.builder.Block()
	param := r.builder.Param(mid, ssa.TypeRef)
	fail := ssa.Edge{Block: r.block(s.fail.Block)}
	branch := func(test ssa.Operation, hit ssa.Edge) ssa.Terminator {
		return ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{r.value(test.Results[0])}, Edges: []ssa.Edge{hit, fail}, Source: block.Terminator.Source}
	}
	r.builder.Term(id, branch(first, ssa.Edge{Block: mid, Args: []ssa.Value{r.value(first.Args[0])}}))

	hoisted := function.Block(s.pass.Block).Operations[s.hoist]
	moved := r.operation(hoisted)
	moved.Args[0] = param
	r.builder.Add(mid, r.define(moved))
	r.builder.Add(mid, r.define(r.operation(second)))
	args := append(r.list(s.pass.Args), r.value(hoisted.Results[0]), r.value(second.Args[0]))
	r.builder.Term(mid, branch(second, ssa.Edge{Block: r.block(s.pass.Block), Args: args}))
}

// splits returns the split of block b's branch, when b ends in a branch on the
// conjunction of two single-read tests of distinct references, possibly
// inverted by a comparison with zero.
func splits(nest *nest, read map[ssa.Value]int, b int) (plan, bool) {
	function := nest.function
	block := function.Block(b)
	term := block.Terminator
	if term.Term != ssa.TermBrIf || term.State != ssa.NoValue || len(term.Edges) != 2 {
		return plan{}, false
	}
	s := plan{head: b, pass: term.Edges[0], fail: term.Edges[1], zero: -1}
	at, operation, ok := owned(nest, read, b, term.Args[0])
	if ok && operation.Op == ssa.OpIntCmp && operation.Cond == ssa.CondEQ {
		zero, constant := nest.op(operation.Args[1])
		if !constant || zero.Op != ssa.OpConst || zero.Const != 0 {
			return plan{}, false
		}
		s.zero, s.pass, s.fail = at, s.fail, s.pass
		at, operation, ok = owned(nest, read, b, operation.Args[0])
	}
	if !ok || operation.Op != ssa.OpIntAnd {
		return plan{}, false
	}
	s.conjunct = at
	left, a, okLeft := owned(nest, read, b, operation.Args[0])
	right, c, okRight := owned(nest, read, b, operation.Args[1])
	if !okLeft || !okRight || !tests(a) || !tests(c) || a.Args[0] == c.Args[0] ||
		function.Type(a.Args[0]) != ssa.TypeRef || function.Type(c.Args[0]) != ssa.TypeRef {
		return plan{}, false
	}
	s.first, s.second = left, right
	if right < left {
		s.first, s.second, a, c = right, left, c, a
	}

	if len(s.fail.Args) > 0 || s.pass.Block == b || s.fail.Block == b || s.pass.Block == s.fail.Block ||
		!slices.Equal(function.Pred(s.pass.Block), []int{b}) ||
		!inert(block.Operations, s.first+1, len(block.Operations), s.second, s.conjunct, s.zero) {
		return plan{}, false
	}
	hit := function.Block(s.pass.Block).Operations
	s.hoist, s.cast = cast(hit, a), cast(hit, c)
	if s.hoist < 0 || s.cast < 0 || !inert(hit, 0, max(s.hoist, s.cast), s.hoist, s.cast) {
		return plan{}, false
	}
	return s, true
}

// owned returns the operation of block b that defines v, with its index, when
// nothing but one read uses v.
func owned(nest *nest, read map[ssa.Value]int, b int, v ssa.Value) (int, ssa.Operation, bool) {
	at, ok := nest.sites[v]
	if !ok || at.block != b || read[v] != 1 {
		return 0, ssa.Operation{}, false
	}
	return at.index, nest.function.Block(b).Operations[at.index], true
}

// cast returns the index in ops of the cast of the value test checks to the
// type it checks, which holds no state, or -1.
func cast(ops []ssa.Operation, test ssa.Operation) int {
	return slices.IndexFunc(ops, func(operation ssa.Operation) bool {
		return operation.Op == ssa.OpRefCast && operation.State == ssa.NoValue &&
			operation.Args[0] == test.Args[0] && operation.Shape.Index == test.Shape.Index
	})
}

// inert reports whether every operation of ops in [from, to) but the ones at
// the skipped indexes yields a value without touching the heap, so a test may
// move past it.
func inert(ops []ssa.Operation, from, to int, skip ...int) bool {
	for i := from; i < to; i++ {
		switch ops[i].Op {
		case ssa.OpConst, ssa.OpLoad, ssa.OpState:
		default:
			if !slices.Contains(skip, i) {
				return false
			}
		}
	}
	return true
}

// readers counts how many times each value is read.
func readers(function *ssa.Function) map[ssa.Value]int {
	read := map[ssa.Value]int{}
	count := func(values ...ssa.Value) {
		for _, v := range values {
			if v != ssa.NoValue {
				read[v]++
			}
		}
	}
	for b := range function.Len() {
		block := function.Block(b)
		for _, operation := range block.Operations {
			count(operation.Args...)
			count(operation.State)
			for _, frame := range operation.Frames {
				for _, o := range frame.Stack {
					count(o.Value)
				}
				for _, l := range frame.Locals {
					count(l.Value)
				}
			}
		}
		count(block.Terminator.Args...)
		count(block.Terminator.State)
		for _, e := range block.Terminator.Edges {
			count(e.Args...)
		}
	}
	return read
}
