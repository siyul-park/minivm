package fixtures

import (
	"math"
	"math/bits"

	"github.com/siyul-park/minivm/benchmarks/registry"
	"github.com/siyul-park/minivm/types"
)

func init() {
	run := func() int32 { return md5Blocks(16) }
	registry.Register(registry.Spec{
		Name:   "md5",
		Result: func() types.Value { return types.I32(run()) },
		Native: registry.Native{I32: run},
	})
}

// md5Blocks runs the block function of RFC 1321 over generated words, without
// padding, and folds the state into one word. md5.mvm unrolls the 64 steps into
// one function, as Octane's Crypto unrolls its hot loop.
func md5Blocks(count int) int32 {
	var sines [64]uint32
	for i := 0; i < len(sines); i++ {
		sines[i] = uint32(math.Abs(math.Sin(float64(i+1))) * (1 << 32))
	}
	shifts := [16]int{7, 12, 17, 22, 5, 9, 14, 20, 4, 11, 16, 23, 6, 10, 15, 21}

	words := make([]uint32, count*16)
	x := uint32(1)
	for i := 0; i < len(words); i++ {
		x = x*1103515245 + 12345
		words[i] = x
	}

	h := [4]uint32{0x67452301, 0xefcdab89, 0x98badcfe, 0x10325476}
	for block := 0; block < count; block++ {
		a, b, c, d := h[0], h[1], h[2], h[3]
		for i := 0; i < 64; i++ {
			var f uint32
			var g int
			switch i / 16 {
			case 0:
				f, g = b&c|^b&d, i
			case 1:
				f, g = d&b|^d&c, (5*i+1)%16
			case 2:
				f, g = b^c^d, (3*i+5)%16
			default:
				f, g = c^(b|^d), 7*i%16
			}
			sum := a + f + words[block*16+g] + sines[i]
			a, d, c, b = d, c, b, b+bits.RotateLeft32(sum, shifts[i/16*4+i%4])
		}
		h[0], h[1], h[2], h[3] = h[0]+a, h[1]+b, h[2]+c, h[3]+d
	}
	return int32(h[0] ^ h[1] ^ h[2] ^ h[3])
}
