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
// inverted is set, and whose pass block casts both references. The fail edge
// carries an arg when carries is set, and a store of the first reference sits
// between the tests and the branch when stores is set.
type conjoined struct {
	shape    ssa.Shape
	inverted bool
	carries  bool
	stores   bool
}

func (c conjoined) build() *ssa.Function {
	b := ssa.New("f")
	entry, pass, fail := b.Block(), b.Block(), b.Block()
	left, right := b.Param(entry, ssa.TypeRef), b.Param(entry, ssa.TypeRef)

	first, second, both := b.Value(ssa.TypeI1), b.Value(ssa.TypeI1), b.Value(ssa.TypeI32)
	b.Add(entry, ssa.Operation{Op: ssa.OpRefTest, Shape: c.shape, Args: []ssa.Value{left}, Results: []ssa.Value{first}})
	b.Add(entry, ssa.Operation{Op: ssa.OpRefTest, Shape: c.shape, Args: []ssa.Value{right}, Results: []ssa.Value{second}})
	if c.stores {
		b.Add(entry, ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Space: ssa.SpaceLocal}, Args: []ssa.Value{left}})
	}
	b.Add(entry, ssa.Operation{Op: ssa.OpIntAnd, Args: []ssa.Value{first, second}, Results: []ssa.Value{both}})
	hit, miss := ssa.Edge{Block: pass}, ssa.Edge{Block: fail}
	if c.carries {
		sentinel := b.Value(ssa.TypeI64)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 7, Results: []ssa.Value{sentinel}})
		miss.Args = []ssa.Value{sentinel}
	}
	flag := both
	if c.inverted {
		zero := b.Value(ssa.TypeI32)
		flag = b.Value(ssa.TypeI1)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Results: []ssa.Value{zero}})
		b.Add(entry, ssa.Operation{Op: ssa.OpIntCmp, Cond: ssa.CondEQ, Args: []ssa.Value{both, zero}, Results: []ssa.Value{flag}})
		hit, miss = miss, hit
	}
	b.Term(entry, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{flag}, Edges: []ssa.Edge{hit, miss}})

	x, y, sum := b.Value(ssa.TypeI64), b.Value(ssa.TypeI64), b.Value(ssa.TypeI64)
	b.Add(pass, ssa.Operation{Op: ssa.OpRefCast, Shape: c.shape, Args: []ssa.Value{left}, Results: []ssa.Value{x}})
	b.Add(pass, ssa.Operation{Op: ssa.OpRefCast, Shape: c.shape, Args: []ssa.Value{right}, Results: []ssa.Value{y}})
	b.Add(pass, ssa.Operation{Op: ssa.OpIntAdd, Args: []ssa.Value{x, y}, Results: []ssa.Value{sum}})
	b.Term(pass, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{sum}})

	failure := b.Value(ssa.TypeI64)
	if c.carries {
		failure = b.Param(fail, ssa.TypeI64)
	} else {
		b.Add(fail, ssa.Operation{Op: ssa.OpConst, Const: ^uint64(0), Results: []ssa.Value{failure}})
	}
	b.Term(fail, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{failure}})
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
	for _, tt := range []struct {
		name  string
		input conjoined
		split bool
	}{
		{"a conjunction inverted by a comparison with zero", conjoined{shape: i64, inverted: true}, true},
		{"a conjunction", conjoined{shape: i64}, true},
		{"a conjunction of struct tests, which the cast rule widens", conjoined{shape: ssa.Shape{Form: ssa.FormStruct, Index: 1}}, false},
		{"a conjunction whose fail edge carries an arg", conjoined{shape: i64, carries: true}, false},
		{"a conjunction with a store between the tests and the branch", conjoined{shape: i64, stores: true}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fn := tt.input.build()
			before := ssa.Format(fn)

			preserved, err := transform.NewSplitPass().Run(pass.NewManager(), fn)

			require.NoError(t, err)
			require.Equal(t, !tt.split, preserved)
			if !tt.split {
				require.Equal(t, before, ssa.Format(fn))
				return
			}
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
}
