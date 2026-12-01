package fixtures

import (
	"github.com/siyul-park/minivm/benchmarks/registry"
	"github.com/siyul-park/minivm/types"
)

func init() {
	run := func() int64 { return anyAddSplit(100000) }
	registry.Register(registry.Spec{
		Name:   "any-add-split",
		Result: func() types.Value { return types.I64(run()) },
		Native: registry.Native{I64: run},
	})
}

// anyAddSplit sums the previous index into an accumulator for each index below n;
// the guest keeps both operands in any slots and tests and casts each operand with ref.test, br_if, and ref.cast.
func anyAddSplit(n int32) int64 {
	var sum, operand int64
	for i := int32(0); i < n; i++ {
		sum += operand
		operand = int64(i)
	}
	return sum
}
