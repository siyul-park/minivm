package fixtures

import (
	"github.com/siyul-park/minivm/benchmarks/registry"
	"github.com/siyul-park/minivm/types"
)

func init() {
	run := func() int32 { return fasta(600, 1200) }
	registry.Register(registry.Spec{
		Name:   "fasta",
		Result: func() types.Value { return types.I32(run()) },
		Native: registry.Native{I32: run},
	})
}

// fasta is the Computer Language Benchmarks Game's fasta, shortened: a repeated
// and a random DNA sequence appended to a growing buffer, then checksummed.
func fasta(repeats, draws int) int32 {
	const (
		repeated = "GGCCGGGCGCGGTGGCTCACGCCTGTAATCCCAGCACTTTGG"
		drawn    = "acgt"
		width    = 60
	)
	cumulative := []float64{0.3029549426680, 0.1979883004921, 0.1975473066391, 0.3015094502008}
	for i := 1; i < len(cumulative); i++ {
		cumulative[i] += cumulative[i-1]
	}

	var out []int32
	for i := 0; i < repeats; i++ {
		out = append(out, int32(repeated[i%len(repeated)]))
		if i%width == width-1 {
			out = append(out, '\n')
		}
	}
	seed := int32(42)
	for i := 0; i < draws; i++ {
		seed = (seed*3877 + 29573) % 139968
		r := float64(seed) / 139968.0
		k := 0
		for k < len(cumulative)-1 && r >= cumulative[k] {
			k++
		}
		out = append(out, int32(drawn[k]))
		if i%width == width-1 {
			out = append(out, '\n')
		}
	}

	a, b := int32(1), int32(0)
	for _, c := range out {
		a = (a + c) % 65521
		b = (b + a) % 65521
	}
	return b*7 + a
}
