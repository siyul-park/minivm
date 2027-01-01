package fixtures

import (
	"github.com/siyul-park/minivm/benchmarks/registry"
	"github.com/siyul-park/minivm/types"
)

func init() {
	run := func() int32 { return mapTuple(4) }
	registry.Register(registry.Spec{
		Name:   "map-tuple",
		Result: func() types.Value { return types.I32(run()) },
		Native: registry.Native{I32: run},
	})
}

func mapTuple(passes int32) int32 {
	type pair struct{ x, y int64 }
	entries := make(map[pair]int32, 256)
	for x := int64(0); x < 16; x++ {
		for y := int64(0); y < 16; y++ {
			entries[pair{x, y}] = int32(x*16 + y)
		}
	}

	var sum int32
	for pass := int32(0); pass < passes; pass++ {
		for x := int64(0); x < 32; x++ {
			for y := int64(0); y < 16; y++ {
				sum += entries[pair{x, y}]
			}
		}
	}
	return sum
}
