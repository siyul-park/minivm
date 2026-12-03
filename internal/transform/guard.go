package transform

import (
	"fmt"

	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/types"
)

// GuardPass removes dominated duplicate guards, and a ref.cast to a
// reference type that a dominating ref.test of the same value and type already
// decided: the cast then leaves its operand as it is and cannot trap. A cast
// to a scalar type still unboxes, so it stays.
type GuardPass struct{}

var _ pass.Pass[*ssa.Function] = (*GuardPass)(nil)

// NewGuardPass returns the pass.
func NewGuardPass() *GuardPass {
	return &GuardPass{}
}

// Run applies the pass to one SSA function.
func (p *GuardPass) Run(_ *pass.Manager, function *ssa.Function) (bool, error) {
	next, changed := deduplicate(function, guardKey, proofs(function))
	if !changed {
		return true, nil
	}
	*function = *next
	return false, nil
}

func guardKey(function *ssa.Function, operation ssa.Operation) (string, bool) {
	switch operation.Op {
	case ssa.OpGuardKind:
		return fmt.Sprintf("kind %d %s", operation.Args[0], function.Type(operation.Results[0])), true
	case ssa.OpGuardShape:
		return fmt.Sprintf("shape %d %+v", operation.Args[0], operation.Shape), true
	case ssa.OpGuardBounds:
		return fmt.Sprintf("bounds %d %d", operation.Args[0], operation.Args[1]), true
	case ssa.OpRefCast:
		return castKey(operation.Args[0], operation.Shape), !unboxes(operation.Shape)
	case ssa.OpGuardValue:
		return fmt.Sprintf("value %d %d", operation.Args[0], operation.Args[1]), true
	default:
		return "", false
	}
}

// proofs returns the facts a branch on a ref.test proves along its hit edge
// to a block that edge alone enters: a ref.cast of the tested value to the
// tested reference type equals the value. The branch is on the test itself,
// hit when it is true, or on its comparison with zero, hit when that is false.
func proofs(function *ssa.Function) func(*rebuilder, int, int) (string, ssa.Value, bool) {
	defs := map[ssa.Value]ssa.Operation{}
	entries := make([]int, function.Len())
	for id := 0; id < function.Len(); id++ {
		b := function.Block(id)
		for _, operation := range b.Operations {
			for _, result := range operation.Results {
				defs[result] = operation
			}
		}
		for _, edge := range b.Terminator.Edges {
			entries[edge.Block]++
		}
	}
	return func(r *rebuilder, block, child int) (string, ssa.Value, bool) {
		t := function.Block(block).Terminator
		if t.Term != ssa.TermBrIf || len(t.Edges) != 2 || entries[child] != 1 {
			return "", ssa.NoValue, false
		}
		hit, test := 0, defs[t.Args[0]]
		if test.Op == ssa.OpIntCmp && test.Cond == ssa.CondEQ && defs[test.Args[1]].Op == ssa.OpConst && defs[test.Args[1]].Const == 0 {
			hit, test = 1, defs[test.Args[0]]
		}
		if test.Op != ssa.OpRefTest || t.Edges[hit].Block != child {
			return "", ssa.NoValue, false
		}
		value := r.value(test.Args[0])
		return castKey(value, test.Shape), value, !unboxes(test.Shape)
	}
}

// unboxes reports whether a ref.cast to shape yields the scalar it names
// instead of its operand.
func unboxes(shape ssa.Shape) bool {
	return shape.Form == ssa.FormNone && shape.Elem != types.KindRef
}

func castKey(value ssa.Value, shape ssa.Shape) string {
	return fmt.Sprintf("cast %d %+v", value, shape)
}
