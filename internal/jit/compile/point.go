package compile

import (
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/types"
)

// Suspend is a SUSPEND of a plain function with the tag of bit Bit
// (transform.Deliverable), which hands Params, the topmost operands, to its
// resumer and takes Results from the resumption, which continues at Return.
type Suspend struct {
	Bit             int
	Params, Results []ssa.Value
	Return          asm.Label
	// Overflow falls back before any param is boxed, and Fallback once every
	// one stands boxed in its operand slot.
	Overflow, Fallback asm.Label
	// Point is nil when native code cannot write the frame's image: the
	// suspension then always falls back.
	Point *Point
}

// Point is where an activation leaves for a native suspension and is
// re-entered by a resumption: a call that may suspend, or a SUSPEND.
type Point struct {
	// Mark names the point among all points compiled for a Cache
	// (Unit.Marks): the frame of an image written at it bears Mark, and only
	// this point's rewind entry resumes it.
	Mark uint32
	// IP is the bytecode offset the image's frame resumes at, past the
	// instruction.
	IP int
	// Base is the slot its callee's frame starts at, or, at a SUSPEND, the
	// values a resumption delivers.
	Base int
	// Stack are the operands below the instruction's own, every reference
	// among them owned, and Locals the locals native code holds: an unwind
	// writes both to their slots, boxed, and a rewind loads them back.
	Stack  []ssa.Operand
	Locals []ssa.Local
	// Consts are the other constants the code past the point reads, and Params
	// the function's register-convention parameters still equal to their slots,
	// a zero register when stale: a rewind reloads both.
	Consts []ssa.Value
	Params []asm.VReg
	// Pad is where an unwind through a call enters the activation, and Entry
	// the rewind entry, which the point has when it Rewinds: when every value
	// the code past it reads is one the entry reloads.
	Pad, Entry asm.Label
	Rewinds    bool
}

// point is a Point with what resolves its rewind entry: where the activation
// continues past it, and the values the entry reloads.
type point struct {
	*Point
	back    asm.Label
	reloads []ssa.Value
}

// live are the values live out of each block, by the backward dataflow to a
// fixed point.
var live = &pass.Analysis[*ssa.Function, []map[ssa.Value]bool]{Run: func(m *pass.Manager, f *ssa.Function) []map[ssa.Value]bool {
	out, in := make([]map[ssa.Value]bool, f.Len()), make([]map[ssa.Value]bool, f.Len())
	for b := range out {
		out[b] = map[ssa.Value]bool{}
	}
	defs := facts{f: f, defs: m.Get(ssa.Definitions, f)}
	order := m.Get(ssa.Order, f)
	for changed := true; changed; {
		changed = false
		for _, id := range slices.Backward(order) {
			for _, succ := range f.Succ(id) {
				maps.Copy(out[id], in[succ])
			}
			before := defs.before(out[id], id, 0)
			for _, p := range f.Block(id).Params {
				delete(before, p)
			}
			if len(before) != len(in[id]) {
				in[id], changed = before, true
			}
		}
	}
	return out
}}

// point records the Point of the current operation, a call or a SUSPEND that
// continues at back with the values delivered; nil when native code cannot
// write it: in a unit that reads upvals, with a raw i64 among its values, which
// an unwind would have to box on the heap, or a borrowed reference among them,
// which the image would not own. It has no rewind entry while an i64 parameter
// is still current in its register, since the parameter's slot may hold a heap
// cell its raw reload would misread.
func (l *lowering) point(back asm.Label, delivered []ssa.Value) *Point {
	frame, _ := l.frame(l.op.State)
	if l.layout.Upvals || frame.Address != l.unit.Address {
		return nil
	}
	below := frame.Stack[:len(frame.Stack)-len(l.op.Args)]
	reloads := slices.Clone(delivered)
	for _, o := range below {
		if l.Type(o.Value) == ssa.TypeI64 || !o.Owned && l.Type(o.Value) == ssa.TypeRef {
			return nil
		}
		reloads = append(reloads, o.Value)
	}
	for _, local := range frame.Locals {
		if l.Type(local.Value) == ssa.TypeI64 {
			return nil
		}
		reloads = append(reloads, local.Value)
	}
	p := &Point{
		IP: frame.IP + l.inst(frame).Width(), Base: l.base(frame, len(l.op.Args)),
		Stack: below, Locals: frame.Locals, Params: slices.Clone(l.args), Entry: l.a.Label(), Pad: l.a.Label(), Rewinds: true,
	}
	for i, r := range l.args {
		if r != (asm.VReg{}) && l.layout.Arguments[i].Repr() == types.KindI64 {
			p.Rewinds = false
		}
	}
	known := slices.Concat(reloads, l.op.Results)
	for v := range l.before(l.manager.Get(live, l.f)[l.block], l.block, l.at+1) {
		switch {
		case slices.Contains(known, v) || l.Type(v) == ssa.TypeState || l.uses[v].remat:
		case l.known(v):
			p.Consts = append(p.Consts, v)
		default:
			p.Rewinds = false
		}
	}
	slices.Sort(p.Consts)
	// A mark is never reused: past the last one, a point has none.
	if n := l.marks.Add(1); n <= math.MaxUint32 {
		p.Mark = uint32(n)
	}
	p.Rewinds = p.Rewinds && p.Mark != 0
	l.points = append(l.points, &point{Point: p, back: back, reloads: append(reloads, p.Consts...)})
	return p
}

// before returns the values live before operation at of block, given those live
// out of the block: an operation reads its arguments and, through its deopt
// state, every value the state's frames name.
func (f *facts) before(out map[ssa.Value]bool, block, at int) map[ssa.Value]bool {
	b, live := f.f.Block(block), maps.Clone(out)
	read := func(values []ssa.Value) {
		for _, v := range values {
			live[v] = true
			if f.f.Type(v) == ssa.TypeState {
				for _, held := range f.def(v).Uses() {
					live[held] = true
				}
			}
		}
	}
	read(b.Terminator.Uses())
	for _, op := range slices.Backward(b.Operations[at:]) {
		for _, v := range op.Results {
			delete(live, v)
		}
		read(op.Uses())
	}
	return live
}

// entries resolves the rewind entries of points a resumption can enter: one
// whose return reads only values its entry reloads, by the rows' own
// liveness, which also sees the registers the machine holds outside SSA.
func (l *lowering) entries() ([]jit.Entry, error) {
	points := slices.DeleteFunc(l.points, func(p *point) bool { return !p.Rewinds })
	labels := make([]asm.Label, len(points))
	for i, p := range points {
		labels[i] = p.back
	}
	var entries []jit.Entry
	for i, read := range l.a.Live(labels...) {
		p := points[i]
		reloads := slices.Clone(p.Params)
		for _, v := range p.reloads {
			reloads = append(reloads, l.Reg(v))
		}
		if slices.ContainsFunc(read, func(r asm.VReg) bool { return !slices.Contains(reloads, r) }) {
			continue
		}
		offset, ok := l.a.Offset(p.Entry)
		if !ok {
			return nil, fmt.Errorf("%w: unresolved rewind entry at ip %d", ErrUnsupported, p.IP)
		}
		entries = append(entries, jit.Entry{Mark: p.Mark, IP: p.IP, Offset: offset})
	}
	return entries, nil
}
