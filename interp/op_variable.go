package interp

import (
	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

//op:local.get
func stackLocalGet(c *stackCompiler) func(*Interpreter) {
	idx := int(c.code[c.ip+1])
	c.ip += 2
	if idx >= len(c.locals) {
		return trapSegfault
	}
	if scalarSlot(c.locals[idx]) {
		return func(i *Interpreter) {
			if i.sp == len(i.stack) {
				panic(ErrStackOverflow)
			}
			addr := i.fr.bp + idx
			if addr >= i.sp {
				panic(ErrSegmentationFault)
			}
			i.stack[i.sp] = i.stack[addr]
			i.sp++
			i.fr.ip += 2
		}
	}
	return func(i *Interpreter) {
		if i.sp == len(i.stack) {
			panic(ErrStackOverflow)
		}
		addr := i.fr.bp + idx
		if addr >= i.sp {
			panic(ErrSegmentationFault)
		}
		val := i.stack[addr]
		i.heap.Retain(val)
		i.stack[i.sp] = val
		i.sp++
		i.fr.ip += 2
	}
}

//op:local.set
func stackLocalSet(c *stackCompiler) func(*Interpreter) {
	idx := int(c.code[c.ip+1])
	c.ip += 2
	if idx < len(c.locals) && scalarSlot(c.locals[idx]) {
		return func(i *Interpreter) {
			if i.sp == 0 {
				panic(ErrStackUnderflow)
			}
			addr := i.fr.bp + idx
			if addr >= i.sp {
				panic(ErrSegmentationFault)
			}
			i.stack[addr] = i.stack[i.sp-1]
			i.sp--
			i.fr.ip += 2
		}
	}
	return func(i *Interpreter) {
		if i.sp == 0 {
			panic(ErrStackUnderflow)
		}
		addr := i.fr.bp + idx
		if addr >= i.sp {
			panic(ErrSegmentationFault)
		}
		val := i.stack[i.sp-1]
		old := i.stack[addr]
		i.stack[addr] = val
		i.sp--
		i.heap.Release(old)
		i.fr.ip += 2
	}
}

//op:local.tee
func stackLocalTee(c *stackCompiler) func(*Interpreter) {
	idx := int(c.code[c.ip+1])
	c.ip += 2
	if idx < len(c.locals) && scalarSlot(c.locals[idx]) {
		return func(i *Interpreter) {
			if i.sp == 0 {
				panic(ErrStackUnderflow)
			}
			addr := i.fr.bp + idx
			if addr >= i.sp {
				panic(ErrSegmentationFault)
			}
			i.stack[addr] = i.stack[i.sp-1]
			i.fr.ip += 2
		}
	}
	return func(i *Interpreter) {
		if i.sp == 0 {
			panic(ErrStackUnderflow)
		}
		addr := i.fr.bp + idx
		if addr >= i.sp {
			panic(ErrSegmentationFault)
		}
		val := i.stack[i.sp-1]
		old := i.stack[addr]
		if old != val {
			i.heap.Retain(val)
			i.stack[addr] = val
			i.heap.Release(old)
		}
		i.fr.ip += 2
	}
}

//op:global.get
func stackGlobalGet(c *stackCompiler) func(*Interpreter) {
	idx := instr.ParseU16(c.code, c.ip+1)
	c.ip += 3
	if idx < len(c.globals) && scalarSlot(c.globals[idx]) {
		return func(i *Interpreter) {
			if i.sp == len(i.stack) {
				panic(ErrStackOverflow)
			}
			if idx >= len(i.globals) {
				panic(ErrSegmentationFault)
			}
			i.stack[i.sp] = i.globals[idx]
			i.sp++
			i.fr.ip += 3
		}
	}
	return func(i *Interpreter) {
		if i.sp == len(i.stack) {
			panic(ErrStackOverflow)
		}
		if idx >= len(i.globals) {
			panic(ErrSegmentationFault)
		}
		val := i.globals[idx]
		i.heap.Retain(val)
		i.stack[i.sp] = val
		i.sp++
		i.fr.ip += 3
	}
}

//op:global.set
func stackGlobalSet(c *stackCompiler) func(*Interpreter) {
	idx := instr.ParseU16(c.code, c.ip+1)
	c.ip += 3
	if idx < len(c.globals) && scalarSlot(c.globals[idx]) {
		return func(i *Interpreter) {
			if i.sp == 0 {
				panic(ErrStackUnderflow)
			}
			if idx >= len(i.globals) {
				panic(ErrSegmentationFault)
			}
			i.globals[idx] = i.stack[i.sp-1]
			i.sp--
			i.fr.ip += 3
		}
	}
	return func(i *Interpreter) {
		if i.sp == 0 {
			panic(ErrStackUnderflow)
		}
		if idx >= len(i.globals) {
			panic(ErrSegmentationFault)
		}
		val := i.stack[i.sp-1]
		old := i.globals[idx]
		i.globals[idx] = val
		i.sp--
		i.heap.Release(old)
		i.fr.ip += 3
	}
}

//op:global.tee
func stackGlobalTee(c *stackCompiler) func(*Interpreter) {
	idx := instr.ParseU16(c.code, c.ip+1)
	c.ip += 3
	if idx < len(c.globals) && scalarSlot(c.globals[idx]) {
		return func(i *Interpreter) {
			if i.sp == 0 {
				panic(ErrStackUnderflow)
			}
			if idx >= len(i.globals) {
				panic(ErrSegmentationFault)
			}
			i.globals[idx] = i.stack[i.sp-1]
			i.fr.ip += 3
		}
	}
	return func(i *Interpreter) {
		if i.sp == 0 {
			panic(ErrStackUnderflow)
		}
		if idx >= len(i.globals) {
			panic(ErrSegmentationFault)
		}
		val := i.stack[i.sp-1]
		old := i.globals[idx]
		if old != val {
			i.heap.Retain(val)
			i.globals[idx] = val
			i.heap.Release(old)
		}
		i.fr.ip += 3
	}
}

//op:upval.get
func stackUpvalGet(c *stackCompiler) func(*Interpreter) {
	idx := int(c.code[c.ip+1])
	c.ip += 2
	if idx < len(c.captures) && scalarSlot(c.captures[idx]) {
		return func(i *Interpreter) {
			if i.sp == len(i.stack) {
				panic(ErrStackOverflow)
			}
			if idx >= len(i.fr.upvals) {
				panic(ErrSegmentationFault)
			}
			i.stack[i.sp] = i.fr.upvals[idx]
			i.sp++
			i.fr.ip += 2
		}
	}
	return func(i *Interpreter) {
		if i.sp == len(i.stack) {
			panic(ErrStackOverflow)
		}
		if idx >= len(i.fr.upvals) {
			panic(ErrSegmentationFault)
		}
		val := i.fr.upvals[idx]
		i.heap.Retain(val)
		i.stack[i.sp] = val
		i.sp++
		i.fr.ip += 2
	}
}

//op:upval.set
func stackUpvalSet(c *stackCompiler) func(*Interpreter) {
	idx := int(c.code[c.ip+1])
	c.ip += 2
	if idx < len(c.captures) && scalarSlot(c.captures[idx]) {
		return func(i *Interpreter) {
			if i.sp == 0 {
				panic(ErrStackUnderflow)
			}
			if idx >= len(i.fr.upvals) {
				panic(ErrSegmentationFault)
			}
			i.fr.upvals[idx] = i.stack[i.sp-1]
			i.sp--
			i.fr.ip += 2
		}
	}
	return func(i *Interpreter) {
		if i.sp == 0 {
			panic(ErrStackUnderflow)
		}
		if idx >= len(i.fr.upvals) {
			panic(ErrSegmentationFault)
		}
		val := i.stack[i.sp-1]
		old := i.fr.upvals[idx]
		i.fr.upvals[idx] = val
		i.sp--
		i.heap.Release(old)
		i.fr.ip += 2
	}
}

//op:const.get
func stackConstGet(c *stackCompiler) func(*Interpreter) {
	idx := instr.ParseU16(c.code, c.ip+1)
	c.ip += 3
	if idx >= len(c.constants) {
		return trapSegfault
	}
	val := c.constants[idx]
	if val.Kind() == types.KindRef {
		return func(i *Interpreter) {
			if i.sp == len(i.stack) {
				panic(ErrStackOverflow)
			}
			i.heap.Retain(val)
			i.stack[i.sp] = val
			i.sp++
			i.fr.ip += 3
		}
	}
	return func(i *Interpreter) {
		if i.sp == len(i.stack) {
			panic(ErrStackOverflow)
		}
		i.stack[i.sp] = val
		i.sp++
		i.fr.ip += 3
	}
}

// scalarSlot reports that a slot of kind holds no reference count.
func scalarSlot(kind types.Kind) bool {
	switch kind.Repr() {
	case types.KindI32, types.KindF32, types.KindF64:
		return true
	}
	return false
}

//op:global.get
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

//op:global.set
//op:global.tee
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

//op:upval.get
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

//op:upval.set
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
