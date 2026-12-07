package fixtures

import (
	"github.com/siyul-park/minivm/benchmarks/registry"
	"github.com/siyul-park/minivm/types"
)

func init() {
	run := func() int32 { return channelPingpong(512) }
	registry.Register(registry.Spec{
		Name:   "channel-pingpong",
		Result: func() types.Value { return types.I32(run()) },
		Native: registry.Native{I32: run},
	})
}

func channelPingpong(count int32) int32 {
	ping, pong := make(chan int32), make(chan int32)
	go func() {
		for round := int32(0); round < count; round++ {
			pong <- (<-ping*3 + 1) % 65521
		}
	}()

	value := int32(1)
	for round := int32(0); round < count; round++ {
		ping <- value
		value = <-pong
	}
	return value
}
