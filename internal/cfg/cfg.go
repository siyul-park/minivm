// Package cfg builds the control-flow graph of bytecode.
package cfg

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/graph"
)

// Graph is the blocks of one code, in offset order.
type Graph struct {
	Blocks []Block
	// Exit is the empty block at the end of the code when a branch or a
	// fall-through of a conditional one reaches it, else -1.
	Exit int
}

// Block is one straight-line region [Start, End) of the code.
type Block struct {
	Start, End int
	// Last is the offset of the last instruction; Start for an empty block.
	Last int
	// Succs are in branch order: the targets as the instruction names them,
	// then the fall-through. A target named twice is there twice.
	// Preds are ascending, each once.
	Succs, Preds []int
}

// JumpError reports a branch at IP whose Target starts no instruction.
type JumpError struct{ IP, Target int }

var _ graph.Graph = (*Graph)(nil)

// Ends reports whether op ends its block, and whether control can continue at
// the next instruction.
func Ends(op instr.Opcode) (ends, falls bool) {
	switch op {
	case instr.UNREACHABLE, instr.RETURN, instr.RETURN_CALL, instr.THROW, instr.BR, instr.BR_TABLE:
		return true, false
	case instr.BR_IF, instr.RESUME, instr.RESUME_THROW:
		return true, true
	default:
		return false, true
	}
}

// New builds the graph of code. A boundary of a handler starts a block; a
// throw transfers out of band, so no edge leads to a catch.
func New(code []byte, handlers []instr.Handler) (*Graph, error) {
	leaders, err := leaders(code, handlers)
	if err != nil {
		return nil, err
	}

	blocks := make([]Block, len(leaders), len(leaders)+1)
	for i, start := range leaders {
		b := &blocks[i]
		b.Start, b.End, b.Last = start, len(code), start
		if i+1 < len(leaders) {
			b.End = leaders[i+1]
		}
		instr.ForEach(code[b.Start:], func(offset int, inst instr.Instruction) bool {
			b.Last = b.Start + offset
			return b.Last+inst.Width() < b.End
		})
	}

	// The exit is added first and dropped when nothing reaches it.
	exit := len(blocks)
	blocks = append(blocks, Block{Start: len(code), End: len(code), Last: len(code)})
	g := &Graph{Blocks: blocks, Exit: -1}
	for i := range exit {
		b := &g.Blocks[i]
		if b.Start == b.End {
			continue
		}
		ends, falls := Ends(instr.Opcode(code[b.Last]))
		var targets []int
		if ends {
			targets = instr.Targets(code, b.Last)
		}
		if falls && (ends || b.End < len(code)) {
			targets = append(targets, b.End)
		}
		for _, target := range targets {
			succ := exit
			if target < len(code) {
				succ, _ = g.At(target)
			}
			b.Succs = append(b.Succs, succ)
			if preds := g.Blocks[succ].Preds; len(preds) == 0 || preds[len(preds)-1] != i {
				g.Blocks[succ].Preds = append(preds, i)
			}
		}
	}
	if len(g.Blocks[exit].Preds) > 0 {
		g.Exit = exit
	} else {
		g.Blocks = g.Blocks[:exit]
	}
	return g, nil
}

// Len returns the number of blocks.
func (g *Graph) Len() int {
	return len(g.Blocks)
}

// Succ returns the successors of block.
func (g *Graph) Succ(block int) []int {
	return g.Blocks[block].Succs
}

// Pred returns the predecessors of block.
func (g *Graph) Pred(block int) []int {
	return g.Blocks[block].Preds
}

// At returns the block that starts at ip.
func (g *Graph) At(ip int) (int, bool) {
	return slices.BinarySearchFunc(g.Blocks, ip, func(b Block, ip int) int {
		return cmp.Compare(b.Start, ip)
	})
}

// Headers returns the offset of every loop header: a block some back edge
// targets, in the sense of graph.Loops.
func (g *Graph) Headers() []int {
	loops := graph.Loops(g, graph.NewDominance(g, graph.Order(g)))
	out := make([]int, len(loops))
	for i, loop := range loops {
		out[i] = g.Blocks[loop.Header].Start
	}
	return out
}

func (e *JumpError) Error() string {
	return fmt.Sprintf("invalid jump: at=%d target=%d", e.IP, e.Target)
}

// leaders returns the offsets where blocks start, ascending.
func leaders(code []byte, handlers []instr.Handler) ([]int, error) {
	starts := make([]bool, len(code)+1)
	starts[len(code)] = true
	instr.ForEach(code, func(ip int, _ instr.Instruction) bool {
		starts[ip] = true
		return true
	})

	out := []int{0}
	add := func(offset int) {
		if offset > 0 && offset < len(code) {
			out = append(out, offset)
		}
	}
	var failure error
	instr.ForEach(code, func(ip int, inst instr.Instruction) bool {
		if ends, _ := Ends(inst.Opcode()); !ends {
			return true
		}
		for _, target := range instr.Targets(code, ip) {
			if target < 0 || target > len(code) || !starts[target] {
				failure = &JumpError{IP: ip, Target: target}
				return false
			}
			add(target)
		}
		add(ip + inst.Width())
		return true
	})
	if failure != nil {
		return nil, failure
	}
	for _, h := range handlers {
		add(h.Start)
		add(h.End)
		add(h.Catch)
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}
