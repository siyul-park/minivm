package interp

import (
	"slices"

	compiled "github.com/siyul-park/minivm/internal/threaded"
	"github.com/siyul-park/minivm/types"
)

// The handlers of the nodes that move operands, transfer control, or work on
// frames. Those of value operations are generated from ops.go.

func moveHandler(form compiled.Form) handler {
	if form.Kind == types.KindRef && !form.Borrowed {
		return regMoveRef
	}
	return regMove
}

func constHandler(form compiled.Form) handler {
	if form.Kind == types.KindRef && !form.Borrowed {
		return regConstRef
	}
	return regConst
}

func regMove(n *node, i *Interpreter) *node {
	r := i.regs
	r.set(n.dst, r.get(n.a))
	return n.next
}

func regMoveRef(n *node, i *Interpreter) *node {
	r := i.regs
	w := r.get(n.a)
	i.heap.Retain(w)
	r.set(n.dst, w)
	return n.next
}

func regConst(n *node, i *Interpreter) *node {
	i.regs.set(n.dst, types.Boxed(n.k))
	return n.next
}

func regConstRef(n *node, i *Interpreter) *node {
	i.heap.Retain(types.Boxed(n.k))
	i.regs.set(n.dst, types.Boxed(n.k))
	return n.next
}

func regStore(n *node, i *Interpreter) *node {
	r := i.regs
	w := r.get(n.a)
	switch {
	case n.kind == types.KindI64:
		i.record(n)
		w = i.boxI64(int64(w))
	case n.src.Form.Borrowed:
		i.heap.Retain(w)
	}
	old := r.get(n.dst)
	r.set(n.dst, w)
	i.release(n, old)
	return n.next
}

func regUnbox(n *node, i *Interpreter) *node {
	r := i.regs
	w, ok := i.raw(r.get(n.a), n.kind)
	if !ok {
		return i.depart(n)
	}
	r.set(n.dst, w)
	return n.next
}

func regBox(n *node, i *Interpreter) *node {
	i.record(n)
	i.regs.set(n.dst, i.boxI64(int64(i.regs.get(n.a))))
	return n.next
}

func regSwap(n *node, i *Interpreter) *node {
	r := i.regs
	a, b := r.get(n.a), r.get(n.b)
	r.set(n.a, b)
	r.set(n.b, a)
	return n.next
}

func regDrop(n *node, i *Interpreter) *node {
	i.release(n, i.regs.get(n.a))
	return n.next
}

// regRelease runs the node first of n and then releases the operand it took,
// read before the result may take its register. A node that left register code
// left its operands to exact code.
func regRelease(n *node, i *Interpreter) *node {
	w := i.regs.get(n.a)
	next := n.x.first.run(n.x.first, i)
	if next != nil {
		i.release(n, w)
	}
	return next
}

// regReleaseAll is regRelease for several operands, released top first as
// exact code does, also past a Close that panics.
func regReleaseAll(n *node, i *Interpreter) *node {
	var held [3]types.Boxed
	for k, at := range n.src.Release {
		held[k] = i.regs.get(at)
	}
	next := n.x.first.run(n.x.first, i)
	if next != nil {
		f := i.record(n)
		f.phase = releasing
		i.releaseThree(held[2], held[1], held[0])
		f.phase = standing
	}
	return next
}

func regJump(n *node, _ *Interpreter) *node {
	return n.next
}

func regJumpBack(n *node, i *Interpreter) *node {
	return i.charge(int(n.k), n.next)
}

// regPolled runs the node first of n and charges its back edge when it took it.
func regPolled(n *node, i *Interpreter) *node {
	next := n.x.first.run(n.x.first, i)
	if next == nil || next.index > n.index {
		return next
	}
	return i.charge(n.x.weight, next)
}

func regBrIf(n *node, i *Interpreter) *node {
	if i.regs.get(n.a).I32() != 0 {
		return n.alt
	}
	return n.next
}

func regBrTable(n *node, i *Interpreter) *node {
	table := n.x.table
	at := int(i.regs.get(n.a).I32())
	if uint(at) >= uint(len(table)-1) {
		at = len(table) - 1
	}
	return table[at]
}

func regGlobalGet(n *node, i *Interpreter) *node {
	idx := int(n.k)
	if idx >= len(i.globals) {
		return i.depart(n)
	}
	w := i.globals[idx]
	if n.kind == types.KindI64 {
		i.record(n)
		w = types.Boxed(i.borrowI64(w))
	} else {
		i.heap.Retain(w)
	}
	i.regs.set(n.dst, w)
	return n.next
}

func regGlobalSet(n *node, i *Interpreter) *node {
	idx := int(n.k)
	if idx >= len(i.globals) {
		return i.depart(n)
	}
	w := i.put(n)
	old := i.globals[idx]
	i.globals[idx] = w
	i.release(n, old)
	return n.next
}

func regUpvalGet(n *node, i *Interpreter) *node {
	idx := int(n.k)
	if idx >= len(i.fr.upvals) {
		return i.depart(n)
	}
	w := i.fr.upvals[idx]
	if n.kind == types.KindI64 {
		i.record(n)
		w = types.Boxed(i.borrowI64(w))
	} else {
		i.heap.Retain(w)
	}
	i.regs.set(n.dst, w)
	return n.next
}

func regUpvalSet(n *node, i *Interpreter) *node {
	idx := int(n.k)
	if idx >= len(i.fr.upvals) {
		return i.depart(n)
	}
	w := i.put(n)
	upvals := i.fr.upvals
	old := upvals[idx]
	upvals[idx] = w
	i.release(n, old)
	return n.next
}

// put is the boxed word node n stores, counted for its new holder.
func (i *Interpreter) put(n *node) types.Boxed {
	w := i.regs.get(n.a)
	switch {
	case n.kind == types.KindI64:
		i.record(n)
		w = i.boxI64(int64(w))
	case n.src.Form.Borrowed:
		i.heap.Retain(w)
	}
	return w
}

func regSelect(n *node, i *Interpreter) *node {
	r := i.regs
	from, cond := n.a, r.get(n.c).I32()
	if cond == 0 {
		from = n.b
	}
	w := r.get(from)
	if n.kind != types.KindI64 && !slices.Contains(n.src.Release, from) {
		i.heap.Retain(w)
	}
	lost := types.BoxedNull
	if other := n.a + n.b - from; other != from && slices.Contains(n.src.Release, other) {
		lost = r.get(other)
	}
	r.set(n.dst, w)
	i.release(n, lost)
	return n.next
}

// regCast checks a reference in place, or unboxes the scalar it holds; what it
// cannot take, exact code raises or keeps as it is.
func regCast(n *node, i *Interpreter) *node {
	r := i.regs
	w := r.get(n.a)
	if w.IsRef() {
		if w == types.BoxedNull || !n.x.typ.Cast(i.heap.At(w.Ref()).Type()) {
			return i.depart(n)
		}
		if n.kind == types.KindRef {
			return n.next
		}
	}
	v, ok := i.raw(w, n.kind)
	if !ok {
		return i.depart(n)
	}
	r.set(n.dst, v)
	return n.next
}

// regCall enters the frame of the constant callee n is linked to.
func regCall(n *node, i *Interpreter) *node {
	x := n.x
	u := x.callee
	if u == nil {
		if u, _, _ = i.callee(n, i.fr.bp+int(n.dst)); u == nil {
			return i.bridge(n)
		}
	}
	f := i.fr
	base := f.bp + int(n.dst)
	if i.fp == len(i.frames) || base+u.size > len(i.stack) {
		return i.bridge(n)
	}
	return i.charge(u.weight, i.push(n, u, f, base, x.kept))
}

// regCallRef enters the frame of the function or closure in a register. The
// frame takes the count the caller holds in an operand; a slot of the caller
// keeps its own while the frame runs. The params the callee writes hold a count.
func regCallRef(n *node, i *Interpreter) *node {
	f := i.fr
	base := f.bp + int(n.dst)
	u, ref, upvals := i.callee(n, base)
	if u == nil || i.fp == len(i.frames) || base+u.size > len(i.stack) {
		return i.bridge(n)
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
	start := i.push(n, u, f, base, kept)
	g.ref, g.release, g.upvals = ref, len(n.src.Release) > 0, upvals
	return i.charge(u.weight, start)
}

// push enters a frame of u, called by n of frame f, on the arguments at base.
func (i *Interpreter) push(n *node, u *routine, f *frame, base int, kept uint64) *node {
	w := i.frameWindow(base)
	for j, z := range u.zeros {
		w.set(uint16(u.params+j), z)
	}
	g := &i.frames[i.fp]
	i.fp++
	g.addr, g.ref, g.bp, g.release, g.kept = u.addr, u.addr, base, false, kept
	g.mark, g.phase = 0, standing
	f.at, g.routine, i.fr, i.regs = n, u, g, w
	return u.start
}

// bridge hands the call n to the exact CALL handler, which runs a closure or a
// function not in register code and raises what a frame cannot take. Every
// argument and the callee hold a count there. A host function of the call's
// shape runs here instead.
func (i *Interpreter) bridge(n *node) *node {
	f := i.record(n)
	base := f.bp + f.routine.slots + n.src.Low
	takes := n.src.Takes
	if n.x.boxes {
		i.boxTakes(base, takes)
	}
	for _, at := range n.src.Lent {
		i.heap.Retain(i.regs.get(at))
	}
	var callee types.Boxed
	if n.k != 0 {
		callee = types.BoxRef(int(n.k))
	} else {
		callee = i.regs.get(n.a)
	}
	if n.k != 0 || !n.x.owned {
		i.heap.Retain(callee)
	}
	top := base + len(takes) + 1
	i.stack[top-1] = callee
	if callee.IsRef() {
		if fn, ok := i.heap.At(callee.Ref()).(*HostFunction); ok && n.x.shaped(fn, n.src.Type) &&
			top+max(len(n.src.Gives), i.breadth) <= len(i.stack) {
			return i.host(n, fn, base, top)
		}
	}
	return i.runExact(n, top)
}

// host runs the host function of the call n on the arguments and callee the
// exact stack holds from base, as the exact CALL does, without its dispatch.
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
	// Results that are already the words registers hold need no more than the
	// frame; an i64, or a result of another kind, takes the general way.
	for j, k := range n.src.Gives {
		if k == types.KindI64 || k != types.KindRef && i.stack[base+j].Kind() != k {
			return i.afterHost(i.resumeAt(n))
		}
	}
	i.regs = i.frameWindow(f.bp)
	f.phase = standing
	return i.afterHost(n.next)
}

// regTail replaces the frame by one of the callee.
func regTail(n *node, i *Interpreter) *node {
	f := i.fr
	u, ref, upvals := n.x.callee, int(n.k), []types.Boxed(nil)
	if ref == 0 || u == nil {
		u, ref, upvals = i.callee(n, f.bp+int(n.dst))
	}
	if i.fp == 1 || u == nil || f.bp+u.size > len(i.stack) {
		return i.depart(n)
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
	for j, z := range u.zeros {
		r.set(uint16(u.params+j), z)
	}
	f.addr, f.ref, f.release, f.upvals = u.addr, ref, n.k == 0, upvals
	f.routine, f.at, f.kept, f.mark = u, u.start, 0, 0
	return i.charge(u.weight, u.start)
}

// callee is the routine the call n enters directly, with the reference and the
// captures of the function it calls: nil when the call goes through exact code.
// It links the site to the routine, which a constant call then takes from it
// and any other takes as checked.
func (i *Interpreter) callee(n *node, args int) (u *routine, ref int, upvals []types.Boxed) {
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
	if addr < len(i.registers.routines) {
		u = i.registers.routines[addr]
	}
	if u == nil || u != n.x.callee {
		if u = i.routineFor(addr, args); u == nil || !sameShape(u.fn.Typ, n.src.Type) || n.k != 0 && len(u.fn.Captures) > 0 {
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
// in register code when that called, else in exact code.
func regReturn(n *node, i *Interpreter) *node {
	f, r := i.fr, i.regs
	if n.k&^f.kept != 0 || f.release {
		i.vacate(f, n, -1)
	}
	var p *frame
	if i.fp > 1 {
		p = &i.frames[i.fp-2]
	}
	if p == nil || p.routine == nil || p.phase != standing {
		return i.retireRegisters(n)
	}
	r.set(0, r.get(n.a))
	for j := uint16(1); j < n.b; j++ {
		r.set(j, r.get(n.a+j))
	}
	i.fp--
	f.routine, i.fr, i.regs = nil, p, i.frameWindow(p.bp)
	return p.at.next
}

// retireRegisters returns from a register frame to the exact code that called
// it.
func (i *Interpreter) retireRegisters(n *node) *node {
	f := i.fr
	for j, k := range n.src.Takes {
		w := i.regs.get(n.a + uint16(j))
		if k == types.KindI64 {
			w = i.settle(w)
		}
		i.stack[f.bp+j] = w
	}
	sp := f.bp + f.routine.returns
	f.routine = nil
	i.leave(f, sp)
	return nil
}

// regDone ends the module: its operands stay on the exact stack.
func regDone(n *node, i *Interpreter) *node {
	i.fr.at = n
	i.restoreFrame(i.fp - 1)
	return nil
}

func regDepart(n *node, i *Interpreter) *node {
	return i.depart(n)
}

func regExec(n *node, i *Interpreter) *node {
	f := i.record(n)
	base := f.bp + f.routine.slots + n.src.Low
	i.boxTakes(base, n.src.Takes)
	return i.runExact(n, base+len(n.src.Takes))
}
