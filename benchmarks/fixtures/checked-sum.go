package fixtures

import (
	"github.com/siyul-park/minivm/benchmarks/registry"
	"github.com/siyul-park/minivm/types"
)

func init() {
	run := func() int64 { return checkedSum(100000) }
	registry.Register(registry.Spec{
		Name:   "checked-sum",
		Result: func() types.Value { return types.I64(run()) },
		Native: registry.Native{I64: run},
	})
}

// checkedSum adds i*3 + i/7 for each i below n into an i64 accumulator;
// the guest checks every addition for overflow, which never happens here.
func checkedSum(n int32) int64 {
	var sum int64
	for i := int32(0); i < n; i++ {
		sum += int64(i*3 + i/7)
	}
	return sum
}
