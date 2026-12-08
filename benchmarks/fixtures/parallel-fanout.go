package fixtures

import (
	"sync"

	"github.com/siyul-park/minivm/benchmarks/registry"
	"github.com/siyul-park/minivm/types"
)

func init() {
	run := func() int32 { return parallelFanout(8, 1<<15) }
	registry.Register(registry.Spec{
		Name:   "parallel-fanout",
		Result: func() types.Value { return types.I32(run()) },
		Native: registry.Native{I32: run},
	})
}

func parallelFanout(jobs, rounds int32) int32 {
	results := make([]int32, jobs)
	var group sync.WaitGroup
	for seed := int32(0); seed < jobs; seed++ {
		group.Add(1)
		go fanoutJob(&group, results, seed, rounds)
	}
	group.Wait()

	var sum int32
	for _, value := range results {
		sum = (sum + value) % 65521
	}
	return sum
}

// fanoutJob is one fanned-out job: a loop of arithmetic over its seed.
func fanoutJob(group *sync.WaitGroup, results []int32, seed, rounds int32) {
	defer group.Done()
	acc := seed
	for index := int32(0); index < rounds; index++ {
		acc = (acc*31 + index + seed) % 65521
	}
	results[seed] = acc
}
