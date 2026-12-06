package fixtures

import (
	"strconv"

	"github.com/siyul-park/minivm/benchmarks/registry"
	"github.com/siyul-park/minivm/types"
)

func init() {
	run := func() int64 { return mapItems(1024, 32) }
	registry.Register(registry.Spec{
		Name:   "map-items",
		Result: func() types.Value { return types.I64(run()) },
		Native: registry.Native{I64: run},
	})
}

func mapItems(count int32, passes int32) int64 {
	entries := make(map[string]int64, count)
	for index := int32(0); index < count; index++ {
		entries[strconv.Itoa(int(index))] = int64(index)
	}

	var sum int64
	for pass := int32(0); pass < passes; pass++ {
		for _, value := range entries {
			sum += value
		}
	}
	return sum
}
