package fixtures

import (
	"iter"

	"github.com/siyul-park/minivm/benchmarks/registry"
	"github.com/siyul-park/minivm/types"
)

func init() {
	run := func() int32 { return coroutinePingpong(512) }
	registry.Register(registry.Spec{
		Name:   "coroutine-pingpong",
		Result: func() types.Value { return types.I32(run()) },
		Native: registry.Native{I32: run},
	})
}

func coroutinePingpong(count int32) int32 {
	task := func(yield func(int32) bool) {
		await := func(value int32) bool { return yield(value) }
		for index := int32(0); index < count; index++ {
			if !await((index*index + 7*index) % 1009) {
				return
			}
		}
	}
	first, stopFirst := iter.Pull(iter.Seq[int32](task))
	defer stopFirst()
	second, stopSecond := iter.Pull(iter.Seq[int32](task))
	defer stopSecond()

	var sum int32
	for {
		value, ok := first()
		if !ok {
			return sum
		}
		sum = (sum + value) % 65521
		value, ok = second()
		if !ok {
			return sum
		}
		sum = (sum + value) % 65521
	}
}
