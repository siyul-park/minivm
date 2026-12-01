package transform

import (
	"slices"

	"github.com/siyul-park/minivm/internal/graph"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/pass"
)

// SplitPass splits a branch on the conjunction of two type tests into one
// branch per test, so each ends in a single test that bytecode emission fuses
// with the cast on its hit edge (BR_ON_CAST_FAIL). Both misses reach the one
// miss block, which takes no args. A test only reads the heap and never traps,
// so testing the second operand after the first hits changes no result. Each
// test's hit block takes the tested value as a param and casts it, and the
// first cast moves from the block both tests reach into the block the first
// test reaches. The pass splits only tests `tests` accepts; whether emission
// then fuses each branch is up to its blocks (`emitter.fuses`).
type SplitPass struct{}

// conjunction is one branch the pass rewrites, by the head block that ends in
// it. first and second index the tests of the head block in evaluation order,
// conjunct their int.and, and zero the comparison with zero that inverts it, or
// -1; hoist and cast index the casts of the first and second tested value in
// the block of the hit edge, which is taken when both tests hit.
type conjunction struct {
	head      int
	hit, miss ssa.Edge
	first     int
	second    int
	conjunct  int
	zero      int
	hoist     int
	cast      int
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
	heads, hits, taken := map[int]conjunction{}, map[int]conjunction{}, map[int]bool{}
	for _, b := range blocks {
		c, ok := splits(nest, read, b)
		if !ok || taken[b] || taken[c.hit.Block] {
			continue
		}
		heads[b], hits[c.hit.Block], taken[b], taken[c.hit.Block] = c, c, true, true
	}
	if len(heads) == 0 {
		return true, nil
	}

	r := newRebuilder(function)
	for _, b := range blocks {
		id := r.open(b)
		if c, ok := heads[b]; ok {
			c.rewrite(r, id)
		} else if c, ok := hits[b]; ok {
			c.carry(r, id)
		} else {
			block := function.Block(b)
			for _, operation := range block.Operations {
				r.builder.Add(id, r.define(r.operation(operation)))
			}
			r.builder.Term(id, r.terminator(block.Terminator))
		}
	}
	*function = *r.builder.Build()
	return false, nil
}

// rewrite writes the head block as r's block id: its operations but the tests
// and what combined them, then the first test and a branch to a block that
// casts the first tested value, tests the second, and branches to the hit
// block.
func (c conjunction) rewrite(r *rebuilder, id int) {
	block := r.from.Block(c.head)
	for i, operation := range block.Operations {
		if i != c.first && i != c.second && i != c.conjunct && i != c.zero {
			r.builder.Add(id, r.define(r.operation(operation)))
		}
	}
	first, second := block.Operations[c.first], block.Operations[c.second]
	r.builder.Add(id, r.define(r.operation(first)))

	mid := r.builder.Block()
	param := r.builder.Param(mid, ssa.TypeRef)
	miss := ssa.Edge{Block: r.block(c.miss.Block)}
	branch := func(test ssa.Operation, hit ssa.Edge) ssa.Terminator {
		return ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{r.value(test.Results[0])}, Edges: []ssa.Edge{hit, miss}, Source: block.Terminator.Source}
	}
	r.builder.Term(id, branch(first, ssa.Edge{Block: mid, Args: []ssa.Value{r.value(first.Args[0])}}))

	hoisted := r.from.Block(c.hit.Block).Operations[c.hoist]
	moved := r.operation(hoisted)
	moved.Args[0] = param
	r.builder.Add(mid, r.define(moved))
	r.builder.Add(mid, r.define(r.operation(second)))
	args := append(r.list(c.hit.Args), r.value(hoisted.Results[0]), r.value(second.Args[0]))
	r.builder.Term(mid, branch(second, ssa.Edge{Block: r.block(c.hit.Block), Args: args}))
}

// carry writes the hit block as r's block id: it takes the first cast result
// and the second tested value as params, drops the first cast, which moved
// into the block of the first test, and casts the second value from its param.
func (c conjunction) carry(r *rebuilder, id int) {
	block := r.from.Block(c.hit.Block)
	carried := block.Operations[c.hoist].Results[0]
	r.alias(carried, r.builder.Param(id, r.from.Type(carried)))
	param := r.builder.Param(id, ssa.TypeRef)
	for i, operation := range block.Operations {
		switch i {
		case c.hoist:
			continue
		case c.cast:
			operation = r.operation(operation)
			operation.Args[0] = param
		default:
			operation = r.operation(operation)
		}
		r.builder.Add(id, r.define(operation))
	}
	r.builder.Term(id, r.terminator(block.Terminator))
}

// splits returns the split of block b's branch, when b ends in a branch on the
// conjunction of two single-read tests of distinct references, possibly
// inverted by a comparison with zero.
func splits(nest *nest, read map[ssa.Value]int, b int) (conjunction, bool) {
	function := nest.function
	block := function.Block(b)
	term := block.Terminator
	if term.Term != ssa.TermBrIf || term.State != ssa.NoValue || len(term.Edges) != 2 {
		return conjunction{}, false
	}
	c := conjunction{head: b, hit: term.Edges[0], miss: term.Edges[1], zero: -1}
	at, operation, ok := owned(nest, read, b, term.Args[0])
	if ok && operation.Op == ssa.OpIntCmp && operation.Cond == ssa.CondEQ {
		zero, constant := nest.op(operation.Args[1])
		if !constant || zero.Op != ssa.OpConst || zero.Const != 0 {
			return conjunction{}, false
		}
		c.zero, c.hit, c.miss = at, c.miss, c.hit
		at, operation, ok = owned(nest, read, b, operation.Args[0])
	}
	if !ok || operation.Op != ssa.OpIntAnd {
		return conjunction{}, false
	}
	c.conjunct = at
	left, a, okLeft := owned(nest, read, b, operation.Args[0])
	right, d, okRight := owned(nest, read, b, operation.Args[1])
	if !okLeft || !okRight || !tests(a) || !tests(d) || a.Args[0] == d.Args[0] ||
		function.Type(a.Args[0]) != ssa.TypeRef || function.Type(d.Args[0]) != ssa.TypeRef {
		return conjunction{}, false
	}
	c.first, c.second = left, right
	if right < left {
		c.first, c.second, a, d = right, left, d, a
	}

	if len(c.miss.Args) > 0 || c.hit.Block == b || c.miss.Block == b || c.hit.Block == c.miss.Block ||
		!slices.Equal(function.Pred(c.hit.Block), []int{b}) ||
		!inert(block.Operations, c.first+1, len(block.Operations), c.second, c.conjunct, c.zero) {
		return conjunction{}, false
	}
	ops := function.Block(c.hit.Block).Operations
	c.hoist, c.cast = cast(ops, a), cast(ops, d)
	if c.hoist < 0 || c.cast < 0 || !inert(ops, 0, max(c.hoist, c.cast), c.hoist, c.cast) {
		return conjunction{}, false
	}
	return c, true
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
// the skipped indexes computes its results from its operands, or reads a slot
// or the resume state, and never traps, so a test may move past it. The effect
// contract alone is too wide: a store or a release writes no machine part it
// names, yet can drop the last reference to the tested object.
func inert(ops []ssa.Operation, from, to int, skip ...int) bool {
	for i := from; i < to; i++ {
		operation := ops[i]
		if (operation.Pure() && !operation.Traps()) || operation.Op == ssa.OpLoad || operation.Op == ssa.OpState {
			continue
		}
		if !slices.Contains(skip, i) {
			return false
		}
	}
	return true
}

// readers counts how many times each value is read.
func readers(function *ssa.Function) map[ssa.Value]int {
	read := map[ssa.Value]int{}
	for b := range function.Len() {
		block := function.Block(b)
		for _, operation := range block.Operations {
			for _, v := range operation.Uses() {
				read[v]++
			}
		}
		for _, v := range block.Terminator.Uses() {
			read[v]++
		}
	}
	return read
}
