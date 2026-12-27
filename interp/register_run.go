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
	if old.Kind() == types.KindRef {
		i.free(n, []types.Boxed{old})
	}
	return n.next
}

func regUnbox(n *node, i *Interpreter) *node {
	r := i.regs
	w, ok := i.raw(r.get(n.a), n.kind)
	if !ok {
		return i.depart(n)
	}
	if n.free == nil {
		r.set(n.dst, w)
		return n.next
	}
	var buf [1]types.Boxed
	held := i.hold(n, buf[:0])
	r.set(n.dst, w)
	i.free(n, held)
	return n.next
}

func regBox(n *node, i *Interpreter) *node {
	r := i.regs
	w := r.get(n.a)
	if n.kind == types.KindI64 {
		i.record(n)
		w = i.boxI64(int64(w))
	}
	r.set(n.dst, w)
	return n.next
}

func regSwap(n *node, i *Interpreter) *node {
	r := i.regs
	a, b := r.get(n.a), r.get(n.b)
	r.set(n.a, b)
	r.set(n.b, a)
	return n.next
}

func regRelease(n *node, i *Interpreter) *node {
	i.free(n, []types.Boxed{i.regs.get(n.a)})
	return n.next
}

func regJump(n *node, _ *Interpreter) *node {
	return n.next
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
	if old.Kind() == types.KindRef {
		i.free(n, []types.Boxed{old})
	}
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
	if old.Kind() == types.KindRef {
		i.free(n, []types.Boxed{old})
	}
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
	if n.kind != types.KindI64 && !slices.Contains(n.free, from) {
		i.heap.Retain(w)
	}
	var buf [2]types.Boxed
	held := buf[:0]
	for _, at := range n.free {
		if at != from {
			held = append(held, r.get(at))
		}
	}
	r.set(n.dst, w)
	if len(held) > 0 {
		i.free(n, held)
	}
	return n.next
}

// regCast checks a reference in place, or unboxes the scalar it holds; what it
// cannot take, exact code raises or keeps as it is.
func regCast(n *node, i *Interpreter) *node {
	r := i.regs
	w, typ := r.get(n.a), n.x.typ
	if n.kind == types.KindRef {
		if w.Kind() != types.KindRef || w == types.BoxedNull || !typ.Cast(i.heap.At(w.Ref()).Type()) {
			return i.depart(n)
		}
		return n.next
	}
	if w.Kind() == types.KindRef {
		if w == types.BoxedNull || n.kind != types.KindI64 || !typ.Cast(i.heap.At(w.Ref()).Type()) {
			return i.depart(n)
		}
	} else if w.Kind() != n.kind || typ.Kind() != n.kind && typ != types.TypeAny() {
		return i.depart(n)
	}
	v, ok := i.raw(w, n.kind)
	if !ok {
		return i.depart(n)
	}
	var buf [1]types.Boxed
	held := i.hold(n, buf[:0])
	r.set(n.dst, v)
	if len(held) > 0 {
		i.free(n, held)
	}
	return n.next
}

// regCall enters the frame of a callee in register code, else has the exact
// CALL handler run the instruction.
func regCall(n *node, i *Interpreter) *node {
	f := i.fr
	base := f.bp + int(n.dst)
	// A constant callee linked once carries no captures.
	u, ref, upvals := n.x.callee, int(n.k), []types.Boxed(nil)
	if u == nil {
		u, ref, upvals = i.callee(n, base)
	}
	if u == nil || i.fp == len(i.frames) || base+u.size > len(i.stack) {
		return i.bridge(n)
	}
	r := i.regs
	kept := n.x.kept
	if n.k == 0 {
		// The frame holds a count of its callee, the one the caller held when
		// it did, and the params its callee writes hold their own.
		if !slices.Contains(n.free, n.a) {
			i.heap.Retain(types.BoxRef(ref))
		}
		for _, at := range n.src.Lent {
			if j := at - n.dst; u.borrows&(1<<j) != 0 {
				kept |= 1 << j
			} else {
				i.heap.Retain(r.get(at))
			}
		}
	}
	w := i.frameWindow(base)
	for j, z := range u.zeros {
		w.set(uint16(u.params+j), z)
	}
	g := &i.frames[i.fp]
	g.addr, g.returns, g.ref, g.release, g.upvals, g.bp = u.addr, u.returns, ref, n.k == 0, upvals, base
	g.unit, g.at, g.low, g.kept, g.direct, g.pinned = u, u.start, lowNone, kept, true, n.k != 0
	f.at, f.ip, f.low = n, n.src.IP+1, n.src.Low
	i.fp++
	i.fr, i.regs = g, w
	return u.start
}

// bridge hands the call n to the exact CALL handler, which runs a host
// function, a closure or a function not in register code, and raises what a
// frame cannot take. Every argument and the callee hold a count there.
func (i *Interpreter) bridge(n *node) *node {
	f := i.record(n)
	base := f.bp + f.unit.slots + n.src.Low
	takes := n.src.Takes
	i.boxTakes(base, takes)
	r := i.regs
	for _, at := range n.src.Lent {
		i.heap.Retain(r.get(at))
	}
	var callee types.Boxed
	if n.k != 0 {
		callee = types.BoxRef(int(n.k))
	} else {
		callee = r.get(n.a)
	}
	if n.k != 0 || !slices.Contains(n.free, n.a) {
		i.heap.Retain(callee)
	}
	i.stack[base+len(takes)] = callee
	return i.runExact(n, base+len(takes)+1)
}

// regTail replaces the frame by one of the callee.
func regTail(n *node, i *Interpreter) *node {
	f := i.fr
	u, ref, upvals := n.x.callee, int(n.k), []types.Boxed(nil)
	if u == nil {
		u, ref, upvals = i.callee(n, f.bp+int(n.dst))
	}
	if i.fp == 1 || u == nil || f.bp+u.size > len(i.stack) {
		return i.depart(n)
	}
	keep := -1
	if n.k == 0 {
		if slices.Contains(n.free, n.a) {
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
	f.unit, f.at, f.low, f.kept, f.pinned = u, u.start, lowNone, 0, n.k != 0
	return u.start
}

// callee is the routine the call n enters directly, with the reference and the
// captures of the function it calls: nil when the call goes through exact code.
// It links a constant callee, which a caller reads from the link.
func (i *Interpreter) callee(n *node, args int) (u *routine, ref int, upvals []types.Boxed) {
	if n.k != 0 {
		if u = i.routineFor(int(n.k), args); u == nil || !n.x.matches(u, n.src.Type) {
			return nil, 0, nil
		}
		n.x.callee = u
		return u, int(n.k), nil
	}
	w := i.regs.get(n.a)
	if w.Kind() != types.KindRef {
		return nil, 0, nil
	}
	ref = w.Ref()
	addr := ref
	switch v := i.heap.At(ref).(type) {
	case *types.Function:
	case *types.Closure:
		addr, upvals = int(v.Fn), v.Upvals
	default:
		return nil, 0, nil
	}
	if u = i.routineFor(addr, args); u == nil || !n.x.matches(u, n.src.Type) {
		return nil, 0, nil
	}
	return u, ref, upvals
}

// matches reports that u takes and returns what a call of type t passes.
func (x *link) matches(u *routine, t types.Type) bool {
	if x.seen != u.fn {
		x.seen, x.fits = u.fn, sameShape(u.fn.Typ, t)
	}
	return x.fits
}

// sameShape reports that a function typed a has the words of a call typed b.
func sameShape(a *types.FunctionType, b types.Type) bool {
	t, ok := b.(*types.FunctionType)
	kinds := func(a, b types.Type) bool { return a.Kind() == b.Kind() }
	return ok && a != nil && slices.EqualFunc(a.Params, t.Params, kinds) && slices.EqualFunc(a.Returns, t.Returns, kinds)
}

func regReturn(n *node, i *Interpreter) *node {
	f := i.fr
	u := f.unit
	if len(u.refs) > 0 || len(n.free) > 0 || f.release {
		i.vacate(f, n, -1)
	}
	if !f.direct {
		return i.retireRegisters(n)
	}
	r := i.regs
	for j := range u.returns {
		r.set(uint16(j), r.get(n.a+uint16(j)))
	}
	f.unit = nil
	i.fp--
	p := &i.frames[i.fp-1]
	p.low = lowNone
	i.fr, i.regs = p, i.frameWindow(p.bp)
	return p.at.next
}

// retireRegisters returns from a register frame to the exact code that called
// it.
func (i *Interpreter) retireRegisters(n *node) *node {
	f := i.fr
	limit := i.heap.Limit()
	i.heap.SetLimit(0)
	for j, k := range n.src.Takes {
		w := i.regs.get(n.a + uint16(j))
		if k == types.KindI64 {
			w = i.boxI64(int64(w))
		}
		i.stack[f.bp+j] = w
	}
	i.heap.SetLimit(limit)
	f.unit = nil
	i.leave(f, f.bp+f.returns)
	return nil
}

// regDone ends the module: its operands stay on the exact stack.
func regDone(n *node, i *Interpreter) *node {
	f := i.fr
	f.at, f.low = n, lowNone
	i.restoreFrame(f)
	return nil
}

func regDepart(n *node, i *Interpreter) *node {
	return i.depart(n)
}

func regExec(n *node, i *Interpreter) *node {
	f := i.record(n)
	base := f.bp + f.unit.slots + n.src.Low
	i.boxTakes(base, n.src.Takes)
	return i.runExact(n, base+len(n.src.Takes))
}
