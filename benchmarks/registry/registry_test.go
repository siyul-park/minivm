package registry_test

import (
	"testing"

	"github.com/siyul-park/minivm/benchmarks/registry"
	"github.com/stretchr/testify/require"
)

func TestAll(t *testing.T) {
	registry.Register(registry.Spec{Name: "all-z-test"})
	registry.Register(registry.Spec{Name: "all-a-test"})
	registry.SetSources(map[string]registry.Source{"all-a-test": {Go: "package fixtures"}})

	got := registry.All()
	first := -1
	last := -1
	for index, spec := range got {
		switch spec.Name {
		case "all-a-test":
			first = index
		case "all-z-test":
			last = index
		}
	}

	require.NotEqual(t, -1, first)
	require.NotEqual(t, -1, last)
	require.Less(t, first, last)
	require.Equal(t, "package fixtures", got[first].Source.Go)
}
