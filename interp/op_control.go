package interp

import (
	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

//op:br
func stackBr(c *threader) func(*Interpreter) {
	offset := instr.ParseI16(c.code, c.ip+1)
	c.ip += 3
	if offset+3 <= 0 {
		return func(i *Interpreter) {
			i.fr.ip += offset + 3
			i.warm()
		}
	}
	return func(i *Interpreter) {
		i.fr.ip += offset + 3
	}
}

//op:br_if
func stackBrIf(c *threader) func(*Interpreter) {
	offset := instr.ParseI16(c.code, c.ip+1)
	c.ip += 3
	if offset+3 <= 0 {
		return func(i *Interpreter) {
			if i.sp == 0 {
				panic(ErrStackUnderflow)
			}
			i.sp--
			if i.stack[i.sp].I32() != 0 {
				i.fr.ip += offset + 3
				i.warm()
				return
			}
			i.fr.ip += 3
		}
	}
	return func(i *Interpreter) {
		if i.sp == 0 {
			panic(ErrStackUnderflow)
		}
		i.sp--
		if i.stack[i.sp].I32() != 0 {
			i.fr.ip += offset + 3
			return
		}
		i.fr.ip += 3
	}
}

//op:br_table
func stackBrTable(c *threader) func(*Interpreter) {
	count := int(c.code[c.ip+1])
	advance := count*2 + 4
	offsets := make([]int, count+1)
	for k := range offsets {
		offsets[k] = instr.ParseI16(c.code, c.ip+k*2+2)
	}
	c.ip += advance
	return func(i *Interpreter) {
		if i.sp == 0 {
			panic(ErrStackUnderflow)
		}
		i.sp--
		cond := int(i.stack[i.sp].I32())
		if cond < 0 || cond >= count {
			cond = count
		}
		jump := offsets[cond] + advance
		i.fr.ip += jump
		if jump <= 0 {
			i.warm()
		}
	}
}

//op:call
func stackCall(c *threader) func(*Interpreter) {
	c.ip++
	return func(i *Interpreter) {
		if i.sp == 0 {
			panic(ErrStackUnderflow)
		}
		addr := i.stack[i.sp-1].Ref()
		switch fn := i.heap.At(addr).(type) {
		case *types.Function:
			params, locals := len(fn.Typ.Params), len(fn.Locals)
			i.reserve(addr, params, locals)
			if i.jit != nil && i.jit.call(i, addr, fn, true, 1) {
				return
			}
			i.activate(addr, addr, nil, params, len(fn.Typ.Returns), locals)
		case *types.Closure:
			code, tmpl := i.template(fn)
			params, locals := len(fn.Typ.Params), len(tmpl.Locals)
			i.reserve(code, params, locals)
			i.activate(code, addr, fn.Upvals, params, len(fn.Typ.Returns), locals)
		case *HostFunction:
			i.invoke(fn, false)
		default:
			panic(ErrTypeMismatch)
		}
	}
}

//op:return_call
func stackReturnCall(c *threader) func(*Interpreter) {
	c.ip++
	return func(i *Interpreter) {
		if i.sp == 0 {
			panic(ErrStackUnderflow)
		}
		addr := i.stack[i.sp-1].Ref()
		switch fn := i.heap.At(addr).(type) {
		case *types.Function:
			i.tailCall(addr, addr, nil, len(fn.Typ.Params), len(fn.Typ.Returns), len(fn.Locals))
		case *types.Closure:
			code, tmpl := i.template(fn)
			i.tailCall(code, addr, fn.Upvals, len(fn.Typ.Params), len(fn.Typ.Returns), len(tmpl.Locals))
		case *HostFunction:
			i.invoke(fn, true)
		default:
			panic(ErrTypeMismatch)
		}
	}
}

// tail replaces the running frame by one of the function at addr, over the
// params below the callee on top. The module's frame stays: a tail call from it
// pushes one.
func (i *Interpreter) tailCall(addr, ref int, upvals []types.Boxed, params, returns, locals int) {
	if i.fp == 1 {
		i.reserve(addr, params, locals)
		i.activate(addr, ref, upvals, params, returns, locals)
		return
	}
	if i.sp < params+1 {
		panic(ErrStackUnderflow)
	}
	f := i.fr
	base := f.bp
	if base+params+locals > len(i.stack) {
		panic(ErrStackOverflow)
	}
	for _, value := range i.stack[base : i.sp-params-1] {
		if value.Kind() == types.KindRef {
			i.heap.Release(value)
		}
	}
	copy(i.stack[base:base+params], i.stack[i.sp-params-1:i.sp-1])
	if f.release {
		i.heap.Dec(f.ref)
	}
	if locals > 0 {
		copy(i.stack[base+params:base+params+locals], i.zeros[addr])
	}
	f.code = i.code[addr]
	f.upvals = upvals
	f.addr = addr
	f.ref = ref
	f.ip = 0
	f.bp = base
	f.returns = returns
	f.release = true
	i.sp = base + params + locals
	i.warm()
}

//op:return
func stackReturn(c *threader) func(*Interpreter) {
	c.ip++
	// A frame whose every slot is a plain scalar can only be holding scalars
	// when its operand stack is balanced, so the release sweep is skipped for
	// it. The kinds that can carry a ref are those local.get retains.
	slots := len(c.locals)
	owned := false
	for _, kind := range c.locals {
		owned = owned || !scalarSlot(kind)
	}
	return func(i *Interpreter) {
		if i.fr.addr == 0 {
			panic(ErrFrameUnderflow)
		}
		f := i.fr
		i.retire(owned || i.sp != f.bp+slots+f.returns)
	}
}

// template is the function a closure runs and its address.
func (i *Interpreter) template(fn *types.Closure) (int, *types.Function) {
	addr := int(fn.Fn)
	tmpl, ok := i.heap.At(addr).(*types.Function)
	if !ok {
		panic(ErrTypeMismatch)
	}
	return addr, tmpl
}

// reserve makes room for a frame of the function at addr over the params below
// the callee on top, and starts its locals at their zeros.
func (i *Interpreter) reserve(addr, params, locals int) {
	if i.fp == len(i.frames) {
		panic(ErrFrameOverflow)
	}
	if i.sp < params+1 {
		panic(ErrStackUnderflow)
	}
	if i.sp+locals-1 > len(i.stack) {
		panic(ErrStackOverflow)
	}
	if locals > 0 {
		copy(i.stack[i.sp-1:i.sp+locals-1], i.zeros[addr])
	}
}

// activate pushes the frame reserve made room for.
func (i *Interpreter) activate(addr, ref int, upvals []types.Boxed, params, returns, locals int) {
	f := &i.frames[i.fp]
	f.code = i.code[addr]
	f.upvals = upvals
	f.addr = addr
	f.ref = ref
	f.ip = 0
	f.bp = i.sp - params - 1
	f.returns = returns
	f.release = true
	i.sp = f.bp + params + locals
	i.fr.ip++
	i.fp++
	i.fr = f
	i.warm()
}

// invoke calls the host function fn on the params below the callee on top. A
// tail call then retires the frame.
func (i *Interpreter) invoke(fn *HostFunction, tail bool) {
	params, returns := len(fn.Typ.Params), len(fn.Typ.Returns)
	if i.sp <= params {
		panic(ErrStackUnderflow)
	}
	room := max(returns, i.breadth)
	top := i.sp
	if top+room > len(i.stack) {
		panic(ErrStackOverflow)
	}
	args := i.stack[top-params-1 : top-1]
	results := i.stack[top : top+room]
	clear(results)
	i.sp = top + room
	i.hosts++
	n, tag, err := fn.Fn(i, args, results)
	i.hosts--
	base := top - params - 1
	if n != returns || tag != nil || err != nil {
		i.pause(fn, tag, n, err, base, top, tail)
		return
	}
	for k, value := range args {
		if value.Kind() == types.KindRef {
			args[k] = types.BoxedNull
			i.heap.Release(value)
		}
	}
	callee := i.stack[top-1]
	i.stack[top-1] = types.BoxedNull
	i.heap.Release(callee)
	copy(i.stack[base:], results)
	i.sp = base + returns
	i.fr.ip++
	if tail && i.fp > 1 {
		i.retire(true)
	}
}

// warm spends one unit of a dormant JIT's heat. Frame entries and taken back
// edges end with it. The unit that runs heat out parks the current frame at ip
// park (Interpreter.parked keeps its ip), so dispatch leaves its loop and wakes
// the JIT.
func (i *Interpreter) warm() {
	if i.heat > 0 {
		i.heat--
		if i.heat == 0 {
			i.parked, i.fr.ip = i.fr.ip, park
		}
	}
}
