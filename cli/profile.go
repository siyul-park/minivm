package cli

import (
	"cmp"
	"slices"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/prof"
)

// report is the ranked view of a profile the REPL prints.
type report struct {
	total     uint64
	functions []row
	opcodes   []row
}

// row is the samples of a function, of an instruction pointer of one, or of an
// opcode: id is the function or the offset, name the opcode.
type row struct {
	id      int
	name    string
	samples uint64
	ips     []row
}

const profileLimit = 10

// rank orders c's functions, their instruction pointers, and opcodes by
// samples, ties by index or name, keeping the top profileLimit of each.
func rank(c *prof.Collector) report {
	r := report{total: c.Total()}
	for _, fn := range c.Functions() {
		function := row{id: fn, samples: c.Samples(fn)}
		for _, ip := range c.IPs(fn) {
			function.ips = append(function.ips, row{id: ip, samples: c.IP(fn, ip)})
		}
		function.ips = top(function.ips)
		r.functions = append(r.functions, function)
	}
	r.functions = top(r.functions)

	for code := range 256 {
		op := instr.Opcode(code)
		if n := c.Opcode(op); n > 0 {
			r.opcodes = append(r.opcodes, row{name: instr.TypeOf(op).Mnemonic, samples: n})
		}
	}
	r.opcodes = top(r.opcodes)
	return r
}

func top(rows []row) []row {
	slices.SortFunc(rows, func(a, b row) int {
		return cmp.Or(cmp.Compare(b.samples, a.samples), cmp.Compare(a.id, b.id), cmp.Compare(a.name, b.name))
	})
	return rows[:min(len(rows), profileLimit)]
}
