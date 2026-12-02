package transform

import (
	"slices"

	"github.com/siyul-park/minivm/analysis"
	"github.com/siyul-park/minivm/instr"
)

type span struct {
	// act indexes the translation member whose code the span covers.
	act   int
	start int
	end   int
	flow  []int
	succs []int
	// tail marks a span that ends in RETURN_CALL: it continues into the
	// first span of the member it loops to, which only translation knows.
	tail    bool
	suspend bool
	// cast marks the span a BR_ON_CAST_FAIL branches into on a hit: it holds
	// only that instruction, which it performs as the REF_CAST it continues
	// with. The branch's own span ends in the type test.
	cast bool
}

func split(code []byte, blocks []*analysis.BasicBlock) ([]span, map[int]int) {
	var spans []span
	first := make([]int, len(blocks))
	last := make([]int, len(blocks))
	for i, block := range blocks {
		first[i] = len(spans)
		start := block.Start
		instr.ForEach(code[block.Start:], func(offset int, inst instr.Instruction) bool {
			ip := block.Start + offset + inst.Width()
			if inst.Opcode() == instr.YIELD || inst.Opcode() == instr.RESUME {
				spans = append(spans, span{start: start, end: ip, suspend: true})
				start = ip
			}
			return ip < block.End
		})
		last[i] = len(spans)
		spans = append(spans, span{start: start, end: block.End})
	}
	at := make(map[int]int, len(spans))
	for i, s := range spans {
		at[s.start] = i
	}
	exit := -1
	if _, ok := at[len(code)]; !ok && past(code) {
		spans = append(spans, span{start: len(code), end: len(code)})
		exit = len(spans) - 1
		at[len(code)] = exit
	}

	for i, block := range blocks {
		for id := first[i]; id < last[i]; id++ {
			spans[id].flow = []int{id + 1}
			if !spans[id].suspend {
				spans[id].succs = []int{id + 1}
			}
		}
		for _, succ := range block.Succs {
			spans[last[i]].flow = append(spans[last[i]].flow, first[succ])
		}
		inst, ip := final(code, block)
		spans[last[i]].succs = successors(code, block, inst, ip, at)
		spans[last[i]].tail = ip >= 0 && inst.Opcode() == instr.RETURN_CALL
		for _, succ := range spans[last[i]].succs {
			if succ == exit {
				spans[last[i]].flow = append(spans[last[i]].flow, succ)
			}
		}
		if ip >= 0 && inst.Opcode() == instr.BR_ON_CAST_FAIL {
			next := targets([]int{block.End}, at)
			spans = append(spans, span{start: ip, end: ip + inst.Width(), cast: true, flow: next, succs: slices.Clone(next)})
			out := append([]int{len(spans) - 1}, targets(instr.Targets(code, ip), at)...)
			spans[last[i]].flow, spans[last[i]].succs = out, slices.Clone(out)
		}
	}
	return spans, at
}

// past reports whether control can continue from inside code to its end as a
// successor edge: a branch targets it, or a final BR_IF or BR_ON_CAST_FAIL falls through to it.
func past(code []byte) bool {
	found := false
	instr.ForEach(code, func(ip int, inst instr.Instruction) bool {
		for _, target := range instr.Targets(code, ip) {
			if target == len(code) {
				found = true
				return false
			}
		}
		next := ip + inst.Width()
		if next == len(code) && (inst.Opcode() == instr.BR_IF || inst.Opcode() == instr.BR_ON_CAST_FAIL) {
			found = true
			return false
		}
		return true
	})
	return found
}

// successors lists the spans block's last instruction, inst at offset last
// (-1 for an empty block), can continue into. A RETURN_CALL has none here: the
// tail call the walker lowers as a loop continues into the first span of the
// function it names.
func successors(code []byte, block *analysis.BasicBlock, inst instr.Instruction, last int, at map[int]int) []int {
	if last >= 0 {
		switch inst.Opcode() {
		case instr.UNREACHABLE, instr.RETURN, instr.RETURN_CALL, instr.THROW:
			return nil
		case instr.BR, instr.BR_TABLE:
			return targets(instr.Targets(code, last), at)
		case instr.BR_IF:
			return targets(append(instr.Targets(code, last), last+inst.Width()), at)
		}
	}
	if block.End >= len(code) {
		return nil
	}
	return targets([]int{block.End}, at)
}

// final is block's last instruction and its offset, -1 for an empty block.
func final(code []byte, block *analysis.BasicBlock) (instr.Instruction, int) {
	var inst instr.Instruction
	last := -1
	if block.Start == block.End {
		return inst, last
	}
	instr.ForEach(code[block.Start:], func(offset int, current instr.Instruction) bool {
		inst, last = current, block.Start+offset
		return last+current.Width() < block.End
	})
	return inst, last
}

func targets(offsets []int, at map[int]int) []int {
	out := make([]int, 0, len(offsets))
	for _, ip := range offsets {
		if id, ok := at[ip]; ok {
			out = append(out, id)
		}
	}
	return out
}
