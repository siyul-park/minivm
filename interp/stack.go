package interp

import (
	"slices"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

// stackCompiler binds the handlers of stack code. stackHandlers, the table it reads, is
// generated from the declarations.
type stackCompiler struct {
	types     []types.Type
	constants []types.Boxed
	// locals, captures and globals are the declared kinds of what code stores to.
	locals, captures, globals []types.Kind
	code                      []byte
	ip                        int
	// edges is the work of each back edge, by the offset of its branch.
	edges map[int]int
}

// compile gives u its stack code: the handler of each offset. An offset no
// instruction starts at has the invalid one.
func (c *stackCompiler) compile(u *function) {
	code := u.Code
	c.code, c.locals, c.captures = code, u.Slots(), types.Kinds(u.Captures)
	u.weight, u.edges = weigh(code)
	c.edges = u.edges
	compiled := make([]func(*Interpreter), len(code))
	for c.ip < len(code) {
		ip := c.ip
		if handler := stackHandlers[code[ip]]; handler != nil {
			compiled[ip] = handler(c)
			continue
		}
		c.ip += instr.Instruction(code[ip:]).Width()
	}
	for ip := range compiled {
		if compiled[ip] == nil {
			compiled[ip] = trapInvalid
		}
	}
	u.handlers[tierStack], u.code = compiled, compiled
}

func trapInvalid(*Interpreter) {
	panic(ErrUnknownOpcode)
}

func trapSegfault(*Interpreter) {
	panic(ErrSegmentationFault)
}

func trapMismatch(*Interpreter) {
	panic(ErrTypeMismatch)
}

// weigh is the work of code in sixteenths of a unit: of entering it, and of each
// branch back, by offset. A loop is the offsets from the block a back edge goes to
// up to the edge; an instruction counts for the innermost loop holding it, or for
// the function outside them.
func weigh(code []byte) (start int, edges map[int]int) {
	type loop struct{ from, to, size int }
	var loops []loop
	var ips []int
	start = grain
	instr.ForEach(code, func(ip int, inst instr.Instruction) bool {
		start++
		ips = append(ips, ip)
		switch inst.Opcode() {
		case instr.BR, instr.BR_IF, instr.BR_TABLE, instr.RESUME, instr.RESUME_THROW:
			for _, target := range instr.Targets(code, ip) {
				if target <= ip {
					loops = append(loops, loop{from: target, to: ip})
				}
			}
		}
		return true
	})
	if len(loops) == 0 {
		return start, nil
	}
	// The smaller loops take their instructions first; free[k] leads to the first
	// instruction from k on that no loop has taken.
	slices.SortStableFunc(loops, func(a, b loop) int { return (a.to - a.from) - (b.to - b.from) })
	free := make([]int, len(ips)+1)
	for k := range free {
		free[k] = k
	}
	first := func(k int) int {
		for free[k] != k {
			free[k] = free[free[k]]
			k = free[k]
		}
		return k
	}
	for k := range loops {
		l := &loops[k]
		at, _ := slices.BinarySearch(ips, l.from)
		for at = first(at); at < len(ips) && ips[at] <= l.to; at = first(at) {
			free[at] = at + 1
			l.size++
			start--
		}
	}
	edges = make(map[int]int, len(loops))
	for _, l := range loops {
		edges[l.to] = max(edges[l.to], grain+l.size)
	}
	return start, edges
}

// kindOf is the kind of the place at idx, KindAny for none: storing to it traps.
func kindOf(kinds []types.Kind, idx int) types.Kind {
	if idx >= len(kinds) {
		return instr.KindAny
	}
	return kinds[idx]
}
