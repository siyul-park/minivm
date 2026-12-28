package interp

import (
	"github.com/siyul-park/minivm/types"
)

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
// left its operands to stack code.
func regRelease(n *node, i *Interpreter) *node {
	w := i.regs.get(n.a)
	next := n.x.first.run(n.x.first, i)
	if next != nil {
		i.release(n, w)
	}
	return next
}

// regReleaseAll is regRelease for several operands, released top first as
// stack code does, also past a Close that panics.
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
