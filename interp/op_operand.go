package interp

import (
	"slices"

	"github.com/siyul-park/minivm/types"
)

//op:nop
func stackNop(c *stackCompiler) func(*Interpreter) {
	c.ip++
	return func(i *Interpreter) {
		i.fr.ip++
	}
}

//op:unreachable
func stackUnreachable(c *stackCompiler) func(*Interpreter) {
	c.ip++
	return func(i *Interpreter) {
		i.fr.ip++
		panic(ErrUnreachableExecuted)
	}
}

//op:drop
func stackDrop(c *stackCompiler) func(*Interpreter) {
	c.ip++
	return func(i *Interpreter) {
		if i.sp == 0 {
			panic(ErrStackUnderflow)
		}
		value := i.stack[i.sp-1]
		i.sp--
		i.heap.Release(value)
		i.fr.ip++
	}
}

//op:dup
func stackDup(c *stackCompiler) func(*Interpreter) {
	c.ip++
	return func(i *Interpreter) {
		if i.sp == 0 {
			panic(ErrStackUnderflow)
		}
		if i.sp == len(i.stack) {
			panic(ErrStackOverflow)
		}
		value := i.stack[i.sp-1]
		i.heap.Retain(value)
		i.stack[i.sp] = value
		i.sp++
		i.fr.ip++
	}
}

//op:swap
func stackSwap(c *stackCompiler) func(*Interpreter) {
	c.ip++
	return func(i *Interpreter) {
		if i.sp < 2 {
			panic(ErrStackUnderflow)
		}
		i.stack[i.sp-1], i.stack[i.sp-2] = i.stack[i.sp-2], i.stack[i.sp-1]
		i.fr.ip++
	}
}

//op:select
func stackSelect(c *stackCompiler) func(*Interpreter) {
	c.ip++
	return func(i *Interpreter) {
		if i.sp < 3 {
			panic(ErrStackUnderflow)
		}
		var selected, discarded types.Boxed = i.stack[i.sp-3], i.stack[i.sp-2]
		if i.stack[i.sp-1].I32() == 0 {
			selected, discarded = discarded, selected
		}
		i.stack[i.sp-3] = selected
		i.sp -= 2
		i.heap.Release(discarded)
		i.fr.ip++
	}
}

//op:select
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
