package interp

import (
	"slices"

	"github.com/siyul-park/minivm/types"
)

// regCall enters the frame of the constant callee n is linked to.
func regCall(n *node, i *Interpreter) *node {
	x := n.x
	u := x.callee
	if u == nil {
		if u, _, _ = i.callee(n); u == nil {
			return i.bridgeCall(n)
		}
	}
	f := i.fr
	base := f.bp + int(n.dst)
	if i.fp == len(i.frames) || base+u.size > len(i.stack) {
		return i.bridgeCall(n)
	}
	i.enterRegisters(n, u, f, base, x.kept)
	i.left -= u.weight
	return i.reach(u.start, u.start.node)
}

// regCallRef enters the frame of the function or closure in a register. The
// frame takes the count the caller holds in an operand; a slot of the caller
// keeps its own while the frame runs. The params the callee writes hold a count.
func regCallRef(n *node, i *Interpreter) *node {
	f := i.fr
	base := f.bp + int(n.dst)
	u, ref, upvals := i.callee(n)
	if u == nil || i.fp == len(i.frames) || base+u.size > len(i.stack) {
		return i.bridgeCall(n)
	}
	r := i.regs
	kept := uint64(0)
	for _, at := range n.src.Lent {
		if j := at - n.dst; u.borrows&(1<<j) != 0 {
			kept |= 1 << j
		} else {
			i.heap.Retain(r.get(at))
		}
	}
	g := &i.frames[i.fp]
	i.enterRegisters(n, u, f, base, kept)
	g.ref, g.release, g.upvals = ref, len(n.src.Release) > 0, upvals
	i.left -= u.weight
	return i.reach(u.start, u.start.node)
}

// enterRegisters enters a frame of u, called by n of frame f, on the arguments
// at base.
func (i *Interpreter) enterRegisters(n *node, u *function, f *frame, base int, kept uint64) {
	w := i.frameWindow(base)
	for j, z := range u.blank {
		w.set(uint16(u.params+j), z)
	}
	g := &i.frames[i.fp]
	i.fp++
	g.ref, g.bp, g.release, g.kept = u.addr, base, false, kept
	g.mark, g.phase = 0, standing
	f.at, f.ip = n, int(n.ip)+int(n.width)
	g.fn, i.fr, i.regs = u, g, w
}

// host runs the host function of the call n on the arguments and callee the
// stack of stack code holds from base, as the stack CALL does, without its dispatch.
func (i *Interpreter) host(n *node, fn *HostFunction, base, top int) *node {
	f := i.fr
	f.phase, f.ip = waiting, n.src.IP
	returns := len(n.src.Gives)
	room := max(returns, i.breadth)
	args := i.stack[base : top-1]
	results := i.stack[top : top+room]
	clear(results)
	i.sp = top + room
	lent := len(i.registers.lent)
	i.hosts++
	k, tag, err := fn.Fn(i, args, results)
	i.hosts--
	i.hosted()
	i.reclaim(lent)
	if k != returns || tag != nil || err != nil {
		i.pause(fn, tag, k, err, base, top, false)
		return nil
	}
	i.consume(i.stack[base:top])
	copy(i.stack[base:base+returns], results)
	i.sp = base + returns
	if i.fr != f {
		return nil
	}
	// The frame goes on past the CALL, through its slot once the budget is
	// spent.
	if f.ip += int(n.width); i.left <= 0 {
		return nil
	}
	// Results that are already the words registers hold need no more than the
	// frame; an i64, or a result of another kind, takes the general way.
	for j, k := range n.src.Gives {
		if k == types.KindI64 || k != types.KindRef && i.stack[base+j].Kind() != k {
			return i.rejoin(n)
		}
	}
	i.regs = i.frameWindow(f.bp)
	f.phase = standing
	return n.next
}

// regTail replaces the frame by one of the callee.
func regTail(n *node, i *Interpreter) *node {
	f := i.fr
	u, ref, upvals := n.x.callee, int(n.k), []types.Boxed(nil)
	if ref == 0 || u == nil {
		u, ref, upvals = i.callee(n)
	}
	if i.fp == 1 || u == nil || f.bp+u.size > len(i.stack) {
		return i.deopt(n)
	}
	keep := -1
	if n.k == 0 {
		if slices.Contains(n.src.Release, n.a) {
			keep = int(n.a)
		} else {
			i.heap.Retain(types.BoxRef(ref))
		}
	}
	i.vacate(f, n, keep)
	r := i.regs
	for j := range u.params {
		r.set(uint16(j), r.get(n.dst+uint16(j)))
	}
	for j, z := range u.blank {
		r.set(uint16(u.params+j), z)
	}
	f.fn, f.ref, f.release, f.upvals = u, ref, n.k == 0, upvals
	f.kept, f.mark = 0, 0
	i.left -= u.weight
	return i.reach(u.start, u.start.node)
}

// callee is the function the call n enters directly, with the reference and the
// captures of the function it calls: nil when the call goes through stack code.
// It links the site to the function, which a constant call then takes from it
// and any other takes as checked.
func (i *Interpreter) callee(n *node) (u *function, ref int, upvals []types.Boxed) {
	ref = int(n.k)
	addr := ref
	if ref == 0 {
		w := i.regs.get(n.a)
		if !w.IsRef() {
			return nil, 0, nil
		}
		ref = w.Ref()
		addr = ref
		switch v := i.heap.At(ref).(type) {
		case *types.Function:
		case *types.Closure:
			addr, upvals = int(v.Fn), v.Upvals
		default:
			return nil, 0, nil
		}
	}
	if addr < len(i.functions) {
		u = i.functions[addr]
	}
	if u == nil || u != n.x.callee {
		// A callee without register code yet gets it through its slot.
		if u == nil || u.start == nil || !sameShape(u.Typ, n.src.Type) || n.k != 0 && len(u.Captures) > 0 {
			return nil, 0, nil
		}
		n.x.callee = u
	}
	return u, ref, upvals
}

// shaped reports that fn has the words of the call typed t, remembering the last
// host function that did.
func (x *link) shaped(fn *HostFunction, t types.Type) bool {
	if fn != x.host && sameShape(fn.Typ, t) {
		x.host = fn
	}
	return fn == x.host
}

// sameShape reports that a function typed a has the words of a call typed b.
func sameShape(a *types.FunctionType, b types.Type) bool {
	t, ok := b.(*types.FunctionType)
	kinds := func(a, b types.Type) bool { return a.Kind() == b.Kind() }
	return ok && a != nil && slices.EqualFunc(a.Params, t.Params, kinds) && slices.EqualFunc(a.Returns, t.Returns, kinds)
}

// regReturn moves the results to where the caller takes them and goes on there:
// in register code when that called, else in stack code.
func regReturn(n *node, i *Interpreter) *node {
	f, r := i.fr, i.regs
	if n.k&^f.kept != 0 || f.release {
		i.vacate(f, n, -1)
	}
	var p *frame
	if i.fp > 1 {
		p = &i.frames[i.fp-2]
	}
	if p == nil || p.phase != standing {
		return i.retireRegisters(n)
	}
	r.set(0, r.get(n.a))
	for j := uint16(1); j < n.b; j++ {
		r.set(j, r.get(n.a+j))
	}
	i.fp--
	i.fr, i.regs = p, i.frameWindow(p.bp)
	return p.at.next
}

// retireRegisters returns from a register frame to the stack code that called
// it.
func (i *Interpreter) retireRegisters(n *node) *node {
	f := i.fr
	for j, k := range n.src.Takes {
		w := i.regs.get(n.a + uint16(j))
		if k == types.KindI64 {
			w = i.boxRaw(w)
		}
		i.stack[f.bp+j] = w
	}
	i.leave(f, f.bp+f.fn.returns)
	return nil
}

// regDone ends the module: its operands stay on the stack, as stack code leaves them.
func regDone(n *node, i *Interpreter) *node {
	i.fr.at = n
	i.materialize(i.fp - 1)
	return nil
}
