package compile

import (
	"slices"

	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/ssa"
)

type edge struct {
	label asm.Label
	block int
	moves []move
}

type move struct {
	dst, src asm.VReg
}

// branch lowers t, a terminator with edges, and reports whether it falls
// through to next. An edge that moves values gets a stub of its own when t has
// several, so the branch itself never moves anything.
func (l *lowering) branch(t ssa.Terminator, next asm.Label) bool {
	edges, targets := make([]edge, len(t.Edges)), make([]asm.Label, len(t.Edges))
	moved := false
	for i, e := range t.Edges {
		l.guarded(e.Args...)
		edges[i] = edge{label: l.labels[e.Block], block: e.Block, moves: l.pair(e.Args, l.f.Block(e.Block).Params)}
		moved = moved || len(edges[i].moves) > 0
	}
	switch {
	case len(edges) == 1:
		l.shuffle(edges[0].moves)
	case moved:
		for i := range edges {
			edges[i].label = l.a.Label()
		}
		l.edges = append(l.edges, edges...)
	}
	for i, e := range edges {
		targets[i] = e.label
	}
	l.m.Branch(t, targets, next)
	return slices.Contains(targets, next)
}

// jump branches to label from stub code, whose next row is never label.
func (l *lowering) jump(label asm.Label) {
	next := l.a.Label()
	l.m.Branch(ssa.Terminator{Term: ssa.TermJump}, []asm.Label{label}, next)
	l.a.Bind(next)
}

func (l *lowering) pair(args, params []ssa.Value) []move {
	var moves []move
	for i, arg := range args {
		if dst, src := l.Reg(params[i]), l.Reg(arg); dst != src {
			moves = append(moves, move{dst: dst, src: src})
		}
	}
	return moves
}

// shuffle emits moves as one parallel move: a destination is written only
// once no pending move reads it, and a cycle is broken through a scratch
// register of the bank and width it passes through. It consumes moves.
func (l *lowering) shuffle(pending []move) {
	for len(pending) > 0 {
		i := slices.IndexFunc(pending, func(p move) bool {
			return !slices.ContainsFunc(pending, func(q move) bool { return q.src == p.dst })
		})
		if i < 0 {
			src := pending[0].src
			tmp := l.scratch(src)
			l.m.Move(tmp, src)
			for j := range pending {
				if pending[j].src == src {
					pending[j].src = tmp
				}
			}
			continue
		}
		l.m.Move(pending[i].dst, pending[i].src)
		pending = slices.Delete(pending, i, i+1)
	}
}

// scratch is a register no SSA value names, one per bank and width.
func (l *lowering) scratch(like asm.VReg) asm.VReg {
	id := int32(l.f.Values())
	if like.Type() == asm.RegTypeFloat {
		id += 2
	}
	if like.Width() == asm.Width64 {
		id++
	}
	return asm.NewVReg(id, like.Type(), like.Width())
}
