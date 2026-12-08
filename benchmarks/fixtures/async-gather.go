package fixtures

import (
	"runtime"
	"sync"

	"github.com/siyul-park/minivm/benchmarks/registry"
	"github.com/siyul-park/minivm/types"
)

func init() {
	run := func() int32 { return asyncGather(64, 8) }
	registry.Register(registry.Spec{
		Name:   "async-gather",
		Result: func() types.Value { return types.I32(run()) },
		Native: registry.Native{I32: run},
	})
}

func asyncGather(count, rounds int32) int32 {
	results := make([]int32, count)
	var group sync.WaitGroup
	for index := int32(0); index < count; index++ {
		group.Add(1)
		go asyncTask(&group, results, index, rounds)
	}
	group.Wait()

	var sum int32
	for _, value := range results {
		sum = (sum + value) % 65521
	}
	return sum
}

// asyncTask is one gathered task: a small computation that yields every round.
func asyncTask(group *sync.WaitGroup, results []int32, index, rounds int32) {
	defer group.Done()
	acc := (index*index + 7*index) % 1009
	for round := int32(0); round < rounds; round++ {
		acc = (acc*3 + index) % 65521
		runtime.Gosched()
	}
	results[index] = acc
}
