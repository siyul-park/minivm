package transform_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/types"
)

// conjoined is a function of two references whose entry block branches on the
// conjunction of their type tests, inverted by a comparison with zero when
// inverted is set, and whose hit block casts both references. The miss edge
// carries an arg when carries is set, a store of the first reference sits
// between the tests and the branch when stores is set, both tests read the
// first reference when twice is set, the miss block also jumps to the hit block
// when joined is set, and the branch sits in a loop header the miss block
// jumps back to when looped is set. The function is typed as ssa.Verify
// checks it but holds no deopt state, which Verify requires of every data
// operation: the pass splits a cast that holds none.
type conjoined struct {
	shape    ssa.Shape
	inverted bool
	carries  bool
	stores   bool
	twice    bool
	joined   bool
	looped   bool
}

func (c conjoined) build() *ssa.Function {
	b := ssa.New("f")
	entry := b.Block()
	head, hit, miss := entry, b.Block(), b.Block()
	left, right := b.Param(entry, ssa.TypeRef), b.Param(entry, ssa.TypeRef)
	if c.looped {
		head = b.Block()
		b.Term(entry, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: head, Args: []ssa.Value{left, right}}}})
		left, right = b.Param(head, ssa.TypeRef), b.Param(head, ssa.TypeRef)
	}
	operand := right
	if c.twice {
		operand = left
	}

	first, second, both := b.Value(ssa.TypeI1), b.Value(ssa.TypeI1), b.Value(ssa.TypeI32)
	b.Add(head, ssa.Operation{Op: ssa.OpRefTest, Shape: c.shape, Args: []ssa.Value{left}, Results: []ssa.Value{first}})
	b.Add(head, ssa.Operation{Op: ssa.OpRefTest, Shape: c.shape, Args: []ssa.Value{operand}, Results: []ssa.Value{second}})
	if c.stores {
		b.Add(head, ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Space: ssa.SpaceLocal}, Args: []ssa.Value{left}})
	}
	b.Add(head, ssa.Operation{Op: ssa.OpIntAnd, Args: []ssa.Value{first, second}, Results: []ssa.Value{both}})
	passing, failing := ssa.Edge{Block: hit}, ssa.Edge{Block: miss}
	if c.carries {
		sentinel := b.Value(ssa.TypeI64)
		b.Add(head, ssa.Operation{Op: ssa.OpConst, Const: 7, Results: []ssa.Value{sentinel}})
		failing.Args = []ssa.Value{sentinel}
	}
	flag := both
	if c.inverted {
		zero := b.Value(ssa.TypeI32)
		flag = b.Value(ssa.TypeI1)
		b.Add(head, ssa.Operation{Op: ssa.OpConst, Results: []ssa.Value{zero}})
		b.Add(head, ssa.Operation{Op: ssa.OpIntCmp, Cond: ssa.CondEQ, Args: []ssa.Value{both, zero}, Results: []ssa.Value{flag}})
		passing, failing = failing, passing
	}
	b.Term(head, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{flag}, Edges: []ssa.Edge{passing, failing}})

	// A scalar shape casts to its element and sums the two; a struct casts to
	// a reference and compares the two, so the function returns an i1.
	cast, result := ssa.TypeOf(c.shape.Elem), ssa.TypeI64
	if c.shape.Form == ssa.FormStruct {
		cast, result = ssa.TypeRef, ssa.TypeI1
	}
	x, y, sum := b.Value(cast), b.Value(cast), b.Value(result)
	b.Add(hit, ssa.Operation{Op: ssa.OpRefCast, Shape: c.shape, Args: []ssa.Value{left}, Results: []ssa.Value{x}})
	b.Add(hit, ssa.Operation{Op: ssa.OpRefCast, Shape: c.shape, Args: []ssa.Value{operand}, Results: []ssa.Value{y}})
	if c.shape.Form == ssa.FormStruct {
		b.Add(hit, ssa.Operation{Op: ssa.OpRefCmp, Cond: ssa.CondEQ, Args: []ssa.Value{x, y}, Results: []ssa.Value{sum}})
	} else {
		b.Add(hit, ssa.Operation{Op: ssa.OpIntAdd, Args: []ssa.Value{x, y}, Results: []ssa.Value{sum}})
	}
	b.Term(hit, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{sum}})

	switch {
	case c.looped:
		b.Term(miss, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: head, Args: []ssa.Value{left, right}}}})
	case c.joined:
		b.Term(miss, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: hit}}})
	default:
		var failure ssa.Value
		if c.carries {
			failure = b.Param(miss, ssa.TypeI64)
		} else {
			failure = b.Value(result)
			b.Add(miss, ssa.Operation{Op: ssa.OpConst, Const: ^uint64(0), Results: []ssa.Value{failure}})
		}
		b.Term(miss, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{failure}})
	}
	return b.Build()
}

// tested returns the terminators of function that branch on a type test.
func tested(function *ssa.Function) []ssa.Terminator {
	tests := map[ssa.Value]bool{}
	for b := range function.Len() {
		for _, operation := range function.Block(b).Operations {
			if operation.Op == ssa.OpRefTest {
				tests[operation.Results[0]] = true
			}
		}
	}
	var branches []ssa.Terminator
	for b := range function.Len() {
		if term := function.Block(b).Terminator; term.Term == ssa.TermBrIf && tests[term.Args[0]] {
			branches = append(branches, term)
		}
	}
	return branches
}

func TestNewSplitPass(t *testing.T) {
	t.Run("returns a pass over ssa.Function", func(t *testing.T) {
		var p pass.Pass[*ssa.Function] = transform.NewSplitPass()
		require.NotNil(t, p)
	})
}

func TestSplitPass_Run(t *testing.T) {
	i64 := ssa.Shape{Index: 1, Elem: types.KindI64}
	structure := ssa.Shape{Form: ssa.FormStruct, Index: 1}

	for _, tt := range []struct {
		name  string
		input conjoined
	}{
		{"splits a conjunction inverted by a comparison with zero", conjoined{shape: i64, inverted: true}},
		{"splits a conjunction", conjoined{shape: i64}},
		{"splits a conjunction of struct tests, which the cast rule decides", conjoined{shape: structure}},
		{"splits a conjunction in a loop header", conjoined{shape: i64, looped: true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fn := tt.input.build()

			preserved, err := transform.NewSplitPass().Run(pass.NewAnalysisManager(), fn)

			require.NoError(t, err)
			require.Equal(t, pass.None, preserved)
			branches := tested(fn)
			require.Len(t, branches, 2)
			for _, branch := range branches {
				require.Empty(t, branch.Edges[1].Args)
			}
			require.Equal(t, branches[0].Edges[1].Block, branches[1].Edges[1].Block)
			for b := range fn.Len() {
				for _, operation := range fn.Block(b).Operations {
					require.NotEqual(t, ssa.OpIntAnd, operation.Op)
				}
			}
			// Each hit block takes the tested value as its last param and casts it.
			for _, branch := range branches {
				hit := branch.Edges[0]
				block := fn.Block(hit.Block)
				require.Len(t, block.Params, len(hit.Args))
				var cast []ssa.Operation
				for _, operation := range block.Operations {
					if operation.Op == ssa.OpRefCast && operation.Args[0] == block.Params[len(block.Params)-1] {
						cast = append(cast, operation)
					}
				}
				require.Len(t, cast, 1)
			}
		})
	}

	for _, tt := range []struct {
		name  string
		input conjoined
	}{
		{"keeps a conjunction whose miss edge carries an arg", conjoined{shape: i64, carries: true}},
		{"keeps a conjunction with a store between the tests and the branch", conjoined{shape: i64, stores: true}},
		{"keeps a conjunction of two tests of one reference", conjoined{shape: i64, twice: true}},
		{"keeps a conjunction whose hit block has a second entry", conjoined{shape: i64, joined: true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fn := tt.input.build()
			before := ssa.Format(fn)

			preserved, err := transform.NewSplitPass().Run(pass.NewAnalysisManager(), fn)

			require.NoError(t, err)
			require.Equal(t, pass.All, preserved)
			require.Equal(t, before, ssa.Format(fn))
		})
	}
}
