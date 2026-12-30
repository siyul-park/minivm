package interp

import (
	"math"
	"math/bits"
	"slices"
	"unsafe"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/register"
	"github.com/siyul-park/minivm/types"
)

// A continuation whose frames all run register code is resumed and suspended
// without stack code: its image keeps the registers, and the values that cross
// move from register to register. What these handlers do not take leaves every
// word as it is to regExec, which runs the stack handler.

// crossing bounds the values a register handler carries over a switch.
const crossing = 4

//op:br
func stackBr(c *stackCompiler) func(*Interpreter) {
	offset := instr.ParseI16(c.code, c.ip+1)
	w := c.edges[c.ip]
	c.ip += 3
	if offset+3 <= 0 {
		return func(i *Interpreter) {
			i.fr.ip += offset + 3
			i.spend(w)
		}
	}
	return func(i *Interpreter) {
		i.fr.ip += offset + 3
	}
}

//op:br_if
func stackBrIf(c *stackCompiler) func(*Interpreter) {
	offset := instr.ParseI16(c.code, c.ip+1)
	w := c.edges[c.ip]
	c.ip += 3
	if offset+3 <= 0 {
		return func(i *Interpreter) {
			if i.sp == 0 {
				panic(ErrStackUnderflow)
			}
			i.sp--
			if i.stack[i.sp].I32() != 0 {
				i.fr.ip += offset + 3
				i.spend(w)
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
func stackBrTable(c *stackCompiler) func(*Interpreter) {
	count := int(c.code[c.ip+1])
	advance := count*2 + 4
	offsets := make([]int, count+1)
	for k := range offsets {
		offsets[k] = instr.ParseI16(c.code, c.ip+k*2+2)
	}
	w := c.edges[c.ip]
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
			i.spend(w)
		}
	}
}

func regJump(n *node, _ *Interpreter) *node {
	return n.next
}

func regJumpBack(n *node, i *Interpreter) *node {
	return i.charge(int(n.k), n.next)
}

// regPolled runs the node first of n and charges its back edge when it took it.
func regPolled(n *node, i *Interpreter) *node {
	f := i.fr
	next := n.x.first.run(n.x.first, i)
	// A node that switched frames took no back edge of this one.
	if next == nil || i.fr != f || next.ip > n.ip {
		return next
	}
	return i.charge(n.x.weight, next)
}

// regEnter enters a loop from outside: through its slot, whose code may have
// been replaced since.
func regEnter(n *node, i *Interpreter) *node {
	return i.reach(n.x.into, n.next)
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
		return i.deopt(n)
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

//op:call
func stackCall(c *stackCompiler) func(*Interpreter) {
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
			i.enter(addr, addr, nil, params, locals)
		case *types.Closure:
			code, tmpl := i.template(fn)
			params, locals := len(fn.Typ.Params), len(tmpl.Locals)
			i.reserve(code, params, locals)
			i.enter(code, addr, fn.Upvals, params, locals)
		case *HostFunction:
			i.invoke(fn, false)
		default:
			panic(ErrTypeMismatch)
		}
	}
}

//op:return_call
func stackReturnCall(c *stackCompiler) func(*Interpreter) {
	c.ip++
	return func(i *Interpreter) {
		if i.sp == 0 {
			panic(ErrStackUnderflow)
		}
		addr := i.stack[i.sp-1].Ref()
		switch fn := i.heap.At(addr).(type) {
		case *types.Function:
			i.tailCall(addr, addr, nil, len(fn.Typ.Params), len(fn.Locals))
		case *types.Closure:
			code, tmpl := i.template(fn)
			i.tailCall(code, addr, fn.Upvals, len(fn.Typ.Params), len(tmpl.Locals))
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
func (i *Interpreter) tailCall(addr, ref int, upvals []types.Boxed, params, locals int) {
	if i.fp == 1 {
		i.reserve(addr, params, locals)
		i.enter(addr, ref, upvals, params, locals)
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
		copy(i.stack[base+params:base+params+locals], i.functions[addr].zeros)
	}
	f.fn = i.functions[addr]
	f.upvals = upvals
	f.ref = ref
	f.ip = 0
	f.bp = base
	f.release = true
	i.sp = base + params + locals
	i.spend(f.fn.weight)
}

//op:return
func stackReturn(c *stackCompiler) func(*Interpreter) {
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
		if i.fr.fn.addr == 0 {
			panic(ErrFrameUnderflow)
		}
		f := i.fr
		i.retire(f.fn.returns, owned || i.sp != f.bp+slots+f.fn.returns)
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
		copy(i.stack[i.sp-1:i.sp+locals-1], i.functions[addr].zeros)
	}
}

// enter pushes the frame reserve made room for.
func (i *Interpreter) enter(addr, ref int, upvals []types.Boxed, params, locals int) {
	f := &i.frames[i.fp]
	f.fn = i.functions[addr]
	f.upvals = upvals
	f.ref = ref
	f.ip = 0
	f.bp = i.sp - params - 1
	f.release = true
	f.phase = stacked
	i.sp = f.bp + params + locals
	i.fr.ip++
	i.fp++
	i.fr = f
	i.spend(f.fn.weight)
}

// invoke calls the host function fn on the params below the callee on top. A
// tail call then retires the frame.
func (i *Interpreter) invoke(fn *HostFunction, tail bool) {
	if i.ended() {
		i.spend(0)
		return
	}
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
	i.hosted()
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
		i.retire(i.fr.fn.returns, true)
	}
}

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

//op:cont.new
func stackContNew(c *stackCompiler) func(*Interpreter) {
	c.ip++
	return func(i *Interpreter) {
		if i.sp == 0 {
			panic(ErrStackUnderflow)
		}
		i.contNew()
		i.fr.ip++
	}
}

//op:suspend
func stackSuspend(c *stackCompiler) func(*Interpreter) {
	idx := instr.ParseU16(c.code, c.ip+1)
	c.ip += 3
	return func(i *Interpreter) {
		i.suspend(i.tags[idx], 3, false)
	}
}

//op:resume
//op:resume_throw
func stackResume(c *stackCompiler) func(*Interpreter) {
	throw := instr.Opcode(c.code[c.ip]) == instr.RESUME_THROW
	cl := newClause(c.code, c.ip)
	c.ip += cl.width
	return func(i *Interpreter) {
		i.resume(cl, throw)
		i.spend(register.Grain)
	}
}

// regResume resumes the continuation on top of the node's operands, or else
// runs the stack RESUME, which delivers to the frame past it or at the clause
// it takes.
func regResume(n *node, i *Interpreter) *node {
	i.fr.clause = 0
	if n.src.Form.Code == instr.RESUME {
		if next, ok := i.resumeRegisters(n); ok {
			return next
		}
	}
	// The plan counts the values by the handle's static type, which a verified
	// program need not keep: a continuation of other counts leaves register
	// code.
	takes := n.src.Takes
	if ref := i.regs.get(n.a + uint16(len(takes)-1)); ref.IsRef() {
		c, ok := i.heap.At(ref.Ref()).(*Continuation)
		if ok && (c.state == fresh || c.state == suspended) && !c.fits(i.tags, n.src.Form.Code == instr.RESUME_THROW, len(takes)-1, len(n.src.Gives)) {
			return i.deopt(n)
		}
	}
	return regExec(n, i)
}

// regSuspend suspends to the innermost prompt, or else runs the stack SUSPEND.
func regSuspend(n *node, i *Interpreter) *node {
	if next, ok := i.suspendRegisters(n); ok {
		return next
	}
	return regExec(n, i)
}

// resumeRegisters resumes a suspended continuation whose frames are all in
// registers, and reports whether it did; next is where register code goes on.
func (i *Interpreter) resumeRegisters(n *node) (next *node, ok bool) {
	f := i.fr
	takes := n.src.Takes
	count := len(takes) - 1
	ref := i.regs.get(n.a + uint16(count))
	if count > crossing || !ref.IsRef() {
		return nil, false
	}
	addr := ref.Ref()
	c, ok := i.heap.At(addr).(*Continuation)
	if !ok || c.state != suspended || c.Fn != nil || c.cursor != nil || len(c.frames) == 0 || len(c.prompts) != 0 || i.fp+len(c.frames) > len(i.frames) {
		return nil, false
	}
	for k := range c.frames {
		if c.frames[k].phase == stacked {
			return nil, false
		}
	}
	// The top frame stands at the SUSPEND whose values these are.
	top := &c.frames[len(c.frames)-1]
	base := f.bp + f.fn.slots + n.src.Low
	at := top.at
	if at.src.Form.Op != register.OpSuspend || !slices.Equal(at.src.Gives, takes[:count]) ||
		base+len(c.stack)+count > len(i.stack) || base+top.bp+top.fn.size > len(i.stack) {
		return nil, false
	}

	var words [crossing]types.Boxed
	for k := range count {
		words[k] = i.regs.get(n.a + uint16(k))
	}
	f.at, f.phase, f.ip = n, waiting, n.src.IP+int(n.width)
	size := len(c.stack)
	i.splice(c, n.x.clause, addr, base)
	copy(i.stack[base+size:], words[:count])
	i.sp = base + size + count
	c.frames, c.stack, c.prompts = c.frames[:0], c.stack[:0], c.prompts[:0]
	c.state = running

	h := &i.frames[i.fp-1]
	h.phase = standing
	i.fr, i.regs = h, i.frameWindow(h.bp)
	return i.arrive(h.at.next), true
}

// suspendRegisters suspends to a resumer in registers, and reports whether it
// did; next is where register code goes on.
func (i *Interpreter) suspendRegisters(n *node) (next *node, ok bool) {
	k := len(i.prompts) - 1
	if k < 0 {
		return nil, false
	}
	p := i.prompts[k]
	takes := n.src.Takes
	if p.clause == nil || p.fp < i.floor || p.fp < 1 || p.cont == 0 || len(takes) > crossing {
		return nil, false
	}
	resumer := &i.frames[p.fp-1]
	if resumer.phase == stacked || resumer.at.src.Form.Op != register.OpResume {
		return nil, false
	}
	clause := p.clause.find(i, i.tags[n.src.Imm])
	if clause < 0 || i.heap.Count(p.cont) != 1 {
		return nil, false
	}
	m := resumer.at
	// The clause takes the params and the handle.
	gives := m.x.gives[clause]
	if len(gives) != len(takes)+1 || !slices.Equal(gives[:len(takes)], takes) {
		return nil, false
	}
	for at := p.fp; at < i.fp; at++ {
		if i.frames[at].phase == stacked {
			return nil, false
		}
	}
	c, ok := i.heap.At(p.cont).(*Continuation)
	if !ok || c.Fn != nil {
		return nil, false
	}

	f := i.fr
	var words [crossing]types.Boxed
	for j := range takes {
		words[j] = i.regs.get(n.a + uint16(j))
	}
	f.at, f.phase = n, waiting
	f.ip = n.src.IP + int(n.width)
	i.capture(c, p, k, f.bp+f.fn.slots+n.src.Low)
	i.prompts = i.prompts[:k]
	i.fp = p.fp
	c.state, c.tag, c.mark = suspended, i.tags[n.src.Imm], 0

	window := i.frameWindow(resumer.bp)
	for j := range takes {
		window.set(m.dst+uint16(j), words[j])
	}
	window.set(m.dst+uint16(len(takes)), types.BoxRef(p.cont))
	resumer.phase = standing
	i.fr, i.regs = resumer, window
	i.sp = p.sp + len(takes) + 1
	return i.arrive(m.x.table[clause]), true
}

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
		return i.deopt(n)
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
		return i.deopt(n)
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
		return i.deopt(n)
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
		return i.deopt(n)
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

//op:ref.ne
func refNe(i *Interpreter, x, y types.Boxed) bool {
	return !refEq(i, x, y)
}

//op:ref.eq
func refEq(i *Interpreter, x, y types.Boxed) bool {
	// Two I64 cells of one integer are one value: which wide i64 share a cell is
	// not the program's to choose.
	if x == y {
		return true
	}
	if x.Kind() != types.KindRef || y.Kind() != types.KindRef {
		return false
	}
	a, ok := i.heap.At(x.Ref()).(types.I64)
	if !ok {
		return false
	}
	b, ok := i.heap.At(y.Ref()).(types.I64)
	return ok && a == b
}

//op:ref.is_null
func refIsNull(x types.Boxed) bool {
	return x == types.BoxedNull
}

//op:ref.null
func stackRefNull(c *stackCompiler) func(*Interpreter) {
	c.ip += 1
	return func(i *Interpreter) {
		if i.sp == len(i.stack) {
			panic(ErrStackOverflow)
		}
		i.stack[i.sp] = types.BoxedNull
		i.sp++
		i.fr.ip += 1
	}
}

//op:ref.cast
func stackRefCast(c *stackCompiler) func(*Interpreter) {
	idx := instr.ParseU16(c.code, c.ip+1)
	c.ip += 3
	if idx >= len(c.types) {
		return trapSegfault
	}
	typ := c.types[idx]
	return func(i *Interpreter) {
		if i.sp == 0 {
			panic(ErrStackUnderflow)
		}
		val := i.stack[i.sp-1]
		if out := i.cast(typ, val); out != val {
			i.stack[i.sp-1] = out
			i.heap.Dec(val.Ref())
		}
		i.fr.ip += 3
	}
}

//op:closure.new
func stackClosureNew(c *stackCompiler) func(*Interpreter) {
	c.ip++
	return func(i *Interpreter) {
		if i.sp == 0 {
			panic(ErrStackUnderflow)
		}
		addr := i.stack[i.sp-1].Ref()
		fn, ok := i.heap.At(addr).(*types.Function)
		if !ok {
			panic(ErrTypeMismatch)
		}
		captures := len(fn.Captures)
		if i.sp < captures+1 {
			panic(ErrStackUnderflow)
		}
		base := i.sp - captures - 1
		closure := types.NewClosure(&i.heap, fn.Typ, types.Ref(addr), i.stack[base:base+captures]...)
		ref := i.heap.Add(closure)
		i.yield(i.sp-base, ref)
		i.fr.ip++
	}
}

// testCallout and castCallout are what native code calls for ref.test and
// ref.cast of the type index at code[1]. They leave the operand's count alone.
func testCallout(i *Interpreter, code []byte, args [3]types.Boxed) types.Boxed {
	return types.BoxI1(refTest(i, i.types[index(code)], args[0]))
}

// refTest reports whether v casts to typ. A word that is no reference casts to
// its own scalar type and to any. ref.cast inlines the same rule: a call costs
// it 5% on any-add.
//
//op:ref.test
func refTest(i *Interpreter, typ types.Type, v types.Boxed) bool {
	if v.IsRef() {
		return typ.Cast(i.heap.At(v.Ref()).Type())
	}
	return typ.Kind() == v.Kind() || typ == types.TypeAny()
}

func castCallout(i *Interpreter, code []byte, args [3]types.Boxed) types.Boxed {
	return i.cast(i.types[index(code)], args[0])
}

// cast is val as a value of typ, and traps when it is not one. A scalar type
// unboxes the cell of a reference; the word's count stays with the caller.
func (i *Interpreter) cast(typ types.Type, val types.Boxed) types.Boxed {
	switch kind := val.Kind(); kind {
	case types.KindRef:
		ref := i.heap.At(val.Ref())
		if !typ.Cast(ref.Type()) {
			panic(ErrTypeMismatch)
		}
		if typ.Kind() != types.KindRef {
			if wide, ok := ref.(types.I64); !ok || types.IsBoxable(int64(wide)) {
				return i.box(ref)
			}
		}
	default:
		if typ.Kind() != kind && typ != types.TypeAny() {
			panic(ErrTypeMismatch)
		}
	}
	return val
}

// regCast checks a reference in place, or unboxes the scalar it holds; what it
// cannot take, stack code raises or keeps as it is.
//
//op:ref.cast
func regCast(n *node, i *Interpreter) *node {
	// A cast to a type of another kind than the plan's is stack code's.
	if n.x.kind != n.kind && n.x.typ != types.TypeAny() {
		return i.deopt(n)
	}
	r := i.regs
	w := r.get(n.a)
	if w.IsRef() {
		if w == types.BoxedNull || !n.x.typ.Cast(i.heap.At(w.Ref()).Type()) {
			return i.deopt(n)
		}
		if n.kind == types.KindRef {
			return n.next
		}
	}
	v, ok := i.raw(w, n.kind)
	if !ok {
		return i.deopt(n)
	}
	r.set(n.dst, v)
	return n.next
}

//op:i32.add
func i32Add(x, y int32) int32 {
	return x + y
}

//op:i32.sub
func i32Sub(x, y int32) int32 {
	return x - y
}

//op:i32.mul
func i32Mul(x, y int32) int32 {
	return x * y
}

//op:i32.div_s
func i32DivS(x, y int32) (int32, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	return x / y, nil
}

//op:i32.div_u
func i32DivU(x, y uint32) (uint32, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	return x / y, nil
}

//op:i32.rem_s
func i32RemS(x, y int32) (int32, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	return x % y, nil
}

//op:i32.rem_u
func i32RemU(x, y uint32) (uint32, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	return x % y, nil
}

//op:i32.shl
func i32Shl(x, y int32) int32 {
	return x << (y & 0x1f)
}

//op:i32.shr_s
func i32ShrS(x, y int32) int32 {
	return x >> (y & 0x1f)
}

//op:i32.shr_u
func i32ShrU(x, y uint32) uint32 {
	return x >> (y & 0x1f)
}

//op:i32.xor
func i32Xor(x, y types.Boxed) types.Boxed {
	return types.Bitwise(x, y, uint64(x)^uint64(y))
}

//op:i32.and
func i32And(x, y types.Boxed) types.Boxed {
	return types.Bitwise(x, y, uint64(x)&uint64(y))
}

//op:i32.or
func i32Or(x, y types.Boxed) types.Boxed {
	return types.Bitwise(x, y, uint64(x)|uint64(y))
}

//op:i32.rotl
func i32Rotl(x uint32, y int32) uint32 {
	return bits.RotateLeft32(x, int(y))
}

//op:i32.rotr
func i32Rotr(x uint32, y int32) uint32 {
	return bits.RotateLeft32(x, -int(y))
}

//op:i32.clz
func i32Clz(x uint32) int32 {
	return int32(bits.LeadingZeros32(x))
}

//op:i32.ctz
func i32Ctz(x uint32) int32 {
	return int32(bits.TrailingZeros32(x))
}

//op:i32.popcnt
func i32Popcnt(x uint32) int32 {
	return int32(bits.OnesCount32(x))
}

//op:i32.extend8_s
func i32Extend8S(x int32) int32 {
	return int32(int8(x))
}

//op:i32.extend16_s
func i32Extend16S(x int32) int32 {
	return int32(int16(x))
}

//op:i32.add_ovf_s
func i32AddOvfS(x, y int32) (int32, bool) {
	r := x + y
	return r, (x^r)&(y^r) < 0
}

//op:i32.add_ovf_u
func i32AddOvfU(x, y uint32) (uint32, bool) {
	r := x + y
	return r, r < x
}

//op:i32.sub_ovf_s
func i32SubOvfS(x, y int32) (int32, bool) {
	r := x - y
	return r, (x^y)&(x^r) < 0
}

//op:i32.sub_ovf_u
func i32SubOvfU(x, y uint32) (uint32, bool) {
	r := x - y
	return r, x < y
}

//op:i32.mul_ovf_s
func i32MulOvfS(x, y int32) (int32, bool) {
	wide := int64(x) * int64(y)
	r := int32(wide)
	return r, wide != int64(r)
}

//op:i32.mul_ovf_u
func i32MulOvfU(x, y uint32) (uint32, bool) {
	wide := uint64(x) * uint64(y)
	r := uint32(wide)
	return r, wide>>32 != 0
}

//op:i32.eqz
func i32Eqz(x int32) bool {
	return x == 0
}

//op:i32.eq
func i32Eq(x, y int32) bool {
	return x == y
}

//op:i32.ne
func i32Ne(x, y int32) bool {
	return x != y
}

//op:i32.lt_s
func i32LtS(x, y int32) bool {
	return x < y
}

//op:i32.gt_s
func i32GtS(x, y int32) bool {
	return x > y
}

//op:i32.le_s
func i32LeS(x, y int32) bool {
	return x <= y
}

//op:i32.ge_s
func i32GeS(x, y int32) bool {
	return x >= y
}

//op:i32.lt_u
func i32LtU(x, y uint32) bool {
	return x < y
}

//op:i32.gt_u
func i32GtU(x, y uint32) bool {
	return x > y
}

//op:i32.le_u
func i32LeU(x, y uint32) bool {
	return x <= y
}

//op:i32.ge_u
func i32GeU(x, y uint32) bool {
	return x >= y
}

//op:i32.to_i64_s
func i32ToI64S(x int32) int64 {
	return int64(x)
}

//op:i32.to_i64_u
func i32ToI64U(x uint32) int64 {
	return int64(x)
}

//op:i32.to_f32_s
func i32ToF32S(x int32) float32 {
	return float32(x)
}

//op:i32.to_f32_u
func i32ToF32U(x uint32) float32 {
	return float32(x)
}

//op:i32.to_f64_s
func i32ToF64S(x int32) float64 {
	return float64(x)
}

//op:i32.to_f64_u
func i32ToF64U(x uint32) float64 {
	return float64(x)
}

//op:i32.reinterpret_f32
func i32ReinterpretF32(x float32) int32 {
	return int32(math.Float32bits(x))
}

//op:f32.add
func f32Add(x, y float32) float32 {
	return x + y
}

//op:f32.sub
func f32Sub(x, y float32) float32 {
	return x - y
}

//op:f32.mul
func f32Mul(x, y float32) float32 {
	return x * y
}

//op:f32.div
func f32Div(x, y float32) (float32, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	return x / y, nil
}

//op:f32.rem
func f32Rem(x, y float32) (float32, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	return float32(math.Mod(float64(x), float64(y))), nil
}

//op:f32.mod
func f32Mod(x, y float32) (float32, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	m := math.Mod(float64(x), float64(y))
	if m != 0 && (m < 0) != (y < 0) {
		m += float64(y)
	}
	return float32(m), nil
}

//op:f32.abs
func f32Abs(x float32) float32 {
	return float32(math.Abs(float64(x)))
}

//op:f32.sqrt
func f32Sqrt(x float32) float32 {
	return float32(math.Sqrt(float64(x)))
}

//op:f32.ceil
func f32Ceil(x float32) float32 {
	return float32(math.Ceil(float64(x)))
}

//op:f32.floor
func f32Floor(x float32) float32 {
	return float32(math.Floor(float64(x)))
}

//op:f32.trunc
func f32Trunc(x float32) float32 {
	return float32(math.Trunc(float64(x)))
}

//op:f32.nearest
func f32Nearest(x float32) float32 {
	return float32(math.RoundToEven(float64(x)))
}

//op:f32.neg
func f32Neg(x float32) float32 {
	return -x
}

//op:f32.min
func f32Min(x, y float32) float32 {
	return min(x, y)
}

//op:f32.max
func f32Max(x, y float32) float32 {
	return max(x, y)
}

//op:f32.copysign
func f32Copysign(x, y float32) float32 {
	return float32(math.Copysign(float64(x), float64(y)))
}

//op:f32.eq
func f32Eq(x, y float32) bool {
	return x == y
}

//op:f32.ne
func f32Ne(x, y float32) bool {
	return x != y
}

//op:f32.lt
func f32Lt(x, y float32) bool {
	return x < y
}

//op:f32.gt
func f32Gt(x, y float32) bool {
	return x > y
}

//op:f32.le
func f32Le(x, y float32) bool {
	return x <= y
}

//op:f32.ge
func f32Ge(x, y float32) bool {
	return x >= y
}

//op:f32.to_i32_s
func f32ToI32S(x float32) int32 {
	return signed(float64(x), int32(math.MinInt32), math.MaxInt32)
}

//op:f32.to_i32_u
func f32ToI32U(x float32) uint32 {
	return unsigned[uint32](float64(x), math.MaxUint32)
}

//op:f32.to_i64_s
func f32ToI64S(x float32) int64 {
	return signed(float64(x), int64(math.MinInt64), math.MaxInt64)
}

//op:f32.to_i64_u
func f32ToI64U(x float32) uint64 {
	return unsigned[uint64](float64(x), math.MaxUint64)
}

//op:f64.add
func f64Add(x, y float64) float64 {
	return x + y
}

//op:f64.sub
func f64Sub(x, y float64) float64 {
	return x - y
}

//op:f64.mul
func f64Mul(x, y float64) float64 {
	return x * y
}

//op:f64.div
func f64Div(x, y float64) (float64, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	return x / y, nil
}

//op:f64.rem
func f64Rem(x, y float64) (float64, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	return math.Mod(x, y), nil
}

//op:f64.mod
func f64Mod(x, y float64) (float64, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	m := math.Mod(x, y)
	if m != 0 && (m < 0) != (y < 0) {
		m += y
	}
	return m, nil
}

//op:f64.abs
func f64Abs(x float64) float64 {
	return math.Abs(x)
}

//op:f64.sqrt
func f64Sqrt(x float64) float64 {
	return math.Sqrt(x)
}

//op:f64.ceil
func f64Ceil(x float64) float64 {
	return math.Ceil(x)
}

//op:f64.floor
func f64Floor(x float64) float64 {
	return math.Floor(x)
}

//op:f64.trunc
func f64Trunc(x float64) float64 {
	return math.Trunc(x)
}

//op:f64.nearest
func f64Nearest(x float64) float64 {
	return math.RoundToEven(x)
}

//op:f64.neg
func f64Neg(x float64) float64 {
	return -x
}

//op:f64.min
func f64Min(x, y float64) float64 {
	return math.Min(x, y)
}

//op:f64.max
func f64Max(x, y float64) float64 {
	return math.Max(x, y)
}

//op:f64.copysign
func f64Copysign(x, y float64) float64 {
	return math.Copysign(x, y)
}

//op:f64.eq
func f64Eq(x, y float64) bool {
	return x == y
}

//op:f64.ne
func f64Ne(x, y float64) bool {
	return x != y
}

//op:f64.lt
func f64Lt(x, y float64) bool {
	return x < y
}

//op:f64.gt
func f64Gt(x, y float64) bool {
	return x > y
}

//op:f64.le
func f64Le(x, y float64) bool {
	return x <= y
}

//op:f64.ge
func f64Ge(x, y float64) bool {
	return x >= y
}

//op:f64.to_i32_s
func f64ToI32S(x float64) int32 {
	return signed(x, int32(math.MinInt32), math.MaxInt32)
}

//op:f64.to_i32_u
func f64ToI32U(x float64) uint32 {
	return unsigned[uint32](x, math.MaxUint32)
}

//op:f64.to_i64_s
func f64ToI64S(x float64) int64 {
	return signed(x, int64(math.MinInt64), math.MaxInt64)
}

//op:f64.to_i64_u
func f64ToI64U(x float64) uint64 {
	return unsigned[uint64](x, math.MaxUint64)
}

//op:f32.to_f64
func f32ToF64(x float32) float64 {
	return float64(x)
}

//op:f64.to_f32
func f64ToF32(x float64) float32 {
	return float32(x)
}

//op:f32.reinterpret_i32
func f32ReinterpretI32(x int32) float32 {
	return math.Float32frombits(uint32(x))
}

//op:i64.eqz
func i64Eqz(x int64) bool {
	return x == 0
}

//op:i64.eq
func i64Eq(x, y int64) bool {
	return x == y
}

//op:i64.ne
func i64Ne(x, y int64) bool {
	return x != y
}

//op:i64.lt_s
func i64LtS(x, y int64) bool {
	return x < y
}

//op:i64.gt_s
func i64GtS(x, y int64) bool {
	return x > y
}

//op:i64.le_s
func i64LeS(x, y int64) bool {
	return x <= y
}

//op:i64.ge_s
func i64GeS(x, y int64) bool {
	return x >= y
}

//op:i64.lt_u
func i64LtU(x, y uint64) bool {
	return x < y
}

//op:i64.gt_u
func i64GtU(x, y uint64) bool {
	return x > y
}

//op:i64.le_u
func i64LeU(x, y uint64) bool {
	return x <= y
}

//op:i64.ge_u
func i64GeU(x, y uint64) bool {
	return x >= y
}

//op:i64.add
func i64Add(x, y int64) int64 {
	return x + y
}

//op:i64.sub
func i64Sub(x, y int64) int64 {
	return x - y
}

//op:i64.mul
func i64Mul(x, y int64) int64 {
	return x * y
}

//op:i64.div_s
func i64DivS(x, y int64) (int64, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	return x / y, nil
}

//op:i64.div_u
func i64DivU(x, y uint64) (uint64, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	return x / y, nil
}

//op:i64.rem_s
func i64RemS(x, y int64) (int64, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	return x % y, nil
}

//op:i64.rem_u
func i64RemU(x, y uint64) (uint64, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	return x % y, nil
}

//op:i64.shl
func i64Shl(x, y int64) int64 {
	return x << (y & 0x3f)
}

//op:i64.shr_s
func i64ShrS(x, y int64) int64 {
	return x >> (y & 0x3f)
}

//op:i64.shr_u
func i64ShrU(x, y uint64) uint64 {
	return x >> (y & 0x3f)
}

//op:i64.xor
func i64Xor(x, y int64) int64 {
	return x ^ y
}

//op:i64.and
func i64And(x, y int64) int64 {
	return x & y
}

//op:i64.or
func i64Or(x, y int64) int64 {
	return x | y
}

//op:i64.rotl
func i64Rotl(x uint64, y int64) uint64 {
	return bits.RotateLeft64(x, int(y))
}

//op:i64.rotr
func i64Rotr(x uint64, y int64) uint64 {
	return bits.RotateLeft64(x, -int(y))
}

//op:i64.add_ovf_s
func i64AddOvfS(x, y int64) (int64, bool) {
	r := x + y
	return r, (x^r)&(y^r) < 0
}

//op:i64.add_ovf_u
func i64AddOvfU(x, y uint64) (uint64, bool) {
	r := x + y
	return r, r < x
}

//op:i64.sub_ovf_s
func i64SubOvfS(x, y int64) (int64, bool) {
	r := x - y
	return r, (x^y)&(x^r) < 0
}

//op:i64.sub_ovf_u
func i64SubOvfU(x, y uint64) (uint64, bool) {
	r := x - y
	return r, x < y
}

//op:i64.mul_ovf_s
func i64MulOvfS(x, y int64) (int64, bool) {
	high, low := bits.Mul64(uint64(x), uint64(y))
	// Mul64 is unsigned: the high word of the signed product is less by
	// each operand whose other one is negative.
	high -= uint64(x>>63)&uint64(y) + uint64(y>>63)&uint64(x)
	return int64(low), int64(high) != int64(low)>>63
}

//op:i64.mul_ovf_u
func i64MulOvfU(x, y uint64) (uint64, bool) {
	high, low := bits.Mul64(x, y)
	return low, high != 0
}

//op:i64.to_i32
func i64ToI32(x int64) int32 {
	return int32(x)
}

//op:i64.to_f32_s
func i64ToF32S(x int64) float32 {
	return float32(x)
}

//op:i64.to_f32_u
func i64ToF32U(x uint64) float32 {
	return float32(x)
}

//op:i64.to_f64_s
func i64ToF64S(x int64) float64 {
	return float64(x)
}

//op:i64.to_f64_u
func i64ToF64U(x uint64) float64 {
	return float64(x)
}

//op:i64.clz
func i64Clz(x uint64) int64 {
	return int64(bits.LeadingZeros64(x))
}

//op:i64.ctz
func i64Ctz(x uint64) int64 {
	return int64(bits.TrailingZeros64(x))
}

//op:i64.popcnt
func i64Popcnt(x uint64) int64 {
	return int64(bits.OnesCount64(x))
}

//op:i64.extend8_s
func i64Extend8S(x int64) int64 {
	return int64(int8(x))
}

//op:i64.extend16_s
func i64Extend16S(x int64) int64 {
	return int64(int16(x))
}

//op:i64.extend32_s
func i64Extend32S(x int64) int64 {
	return int64(int32(x))
}

//op:i64.reinterpret_f64
func i64ReinterpretF64(x float64) int64 {
	return int64(math.Float64bits(x))
}

//op:f64.reinterpret_i64
func f64ReinterpretI64(x uint64) float64 {
	return math.Float64frombits(x)
}

// signed is v saturated to the range of low and high: NaN is zero.
func signed[T int32 | int64](v float64, low, high T) T {
	switch {
	case math.IsNaN(v):
		return 0
	case v >= -float64(low):
		return high
	case v < float64(low):
		return low
	}
	return T(v)
}

// unsigned is v saturated to the range zero through high: NaN is zero.
func unsigned[T uint32 | uint64](v float64, high T) T {
	switch {
	case math.IsNaN(v) || v < 0:
		return 0
	case v >= float64(high)+1:
		return high
	}
	return T(v)
}

//op:i32.const
func stackI32Const(c *stackCompiler) func(*Interpreter) {
	val := types.BoxI32(int32(instr.Instruction(c.code[c.ip:]).Operand(0)))
	c.ip += 5
	return func(i *Interpreter) {
		if i.sp == len(i.stack) {
			panic(ErrStackOverflow)
		}
		i.stack[i.sp] = val
		i.sp++
		i.fr.ip += 5
	}
}

//op:f32.const
func stackF32Const(c *stackCompiler) func(*Interpreter) {
	val := types.Box(uint64(uint32(instr.Instruction(c.code[c.ip:]).Operand(0))), types.KindF32)
	c.ip += 5
	return func(i *Interpreter) {
		if i.sp == len(i.stack) {
			panic(ErrStackOverflow)
		}
		i.stack[i.sp] = val
		i.sp++
		i.fr.ip += 5
	}
}

//op:f64.const
func stackF64Const(c *stackCompiler) func(*Interpreter) {
	val := types.BoxF64(types.Boxed(instr.Instruction(c.code[c.ip:]).Operand(0)).F64())
	c.ip += 9
	return func(i *Interpreter) {
		if i.sp == len(i.stack) {
			panic(ErrStackOverflow)
		}
		i.stack[i.sp] = val
		i.sp++
		i.fr.ip += 9
	}
}

//op:i64.const
func stackI64Const(c *stackCompiler) func(*Interpreter) {
	val := int64(instr.Instruction(c.code[c.ip:]).Operand(0))
	c.ip += 9
	return func(i *Interpreter) {
		if i.sp == len(i.stack) {
			panic(ErrStackOverflow)
		}
		i.stack[i.sp] = i.boxI64(val)
		i.sp++
		i.fr.ip += 9
	}
}

//op:string.len
func stringLen(s types.String) int32 {
	return int32(len(s))
}

// stringConcat is left's text followed by right's. It reuses i.tail when left's
// text ends it: published prefixes are immutable, so any other left is copied to
// a new buffer.
//
//op:string.concat
func stringConcat(i *Interpreter, left, right types.String) types.Value {
	if len(i.tail) != len(left) || unsafe.SliceData(i.tail) != unsafe.StringData(string(left)) {
		i.tail = append(make([]byte, 0, len(left)+len(right)), left...)
	}
	i.tail = append(i.tail, right...)
	return types.String(unsafe.String(unsafe.SliceData(i.tail), len(i.tail)))
}

//op:string.eq
func stringEq(x, y types.String) bool {
	return x == y
}

//op:string.ne
func stringNe(x, y types.String) bool {
	return x != y
}

//op:string.lt
func stringLt(x, y types.String) bool {
	return x < y
}

//op:string.gt
func stringGt(x, y types.String) bool {
	return x > y
}

//op:string.le
func stringLe(x, y types.String) bool {
	return x <= y
}

//op:string.ge
func stringGe(x, y types.String) bool {
	return x >= y
}

//op:string.new_utf32
func stringNewUTF32(a types.TypedArray[int32]) types.Value {
	return types.String(string(a))
}

//op:string.encode_utf32
func stringEncodeUTF32(s types.String) types.Value {
	return types.TypedArray[int32](s)
}

//op:string.iter
func stackStringIter(c *stackCompiler) func(*Interpreter) {
	return c.iter()
}

// arrayNewDefault is a new array of typ's element kind holding size zero
// elements; a []any's are null.
//
//op:array.new_default
func arrayNewDefault(i *Interpreter, typ *types.ArrayType, n int32) (types.Value, error) {
	if n < 0 {
		return nil, ErrIndexOutOfRange
	}
	switch typ.ElemKind {
	case types.KindI1:
		return make(types.TypedArray[bool], n), nil
	case types.KindI8:
		return make(types.TypedArray[int8], n), nil
	case types.KindI32:
		return make(types.TypedArray[int32], n), nil
	case types.KindI64:
		return make(types.TypedArray[int64], n), nil
	case types.KindF32:
		return make(types.TypedArray[float32], n), nil
	case types.KindF64:
		return make(types.TypedArray[float64], n), nil
	default:
		return types.NewArray(&i.heap, typ, int(n)), nil
	}
}

//op:array.len
func arrayLen[T types.Scalar](a types.TypedArray[T]) int32 {
	return int32(len(a))
}

//op:array.len
func arrayLenRef(a *types.Array) int32 {
	return int32(a.Len())
}

//op:array.len
func arrayLenHost(a *HostArray) int32 {
	return int32(a.Len())
}

//op:array.get
func arrayGet[T types.Scalar](a types.TypedArray[T], at int32) (v T, err error) {
	if n := int(at); uint(n) < uint(len(a)) {
		return a[n], nil
	}
	return v, ErrIndexOutOfRange
}

//op:array.get
func arrayGetRef(i *Interpreter, a *types.Array, at int32) (types.Boxed, error) {
	if n := int(at); uint(n) < uint(a.Len()) {
		v := a.Index(n)
		i.heap.Retain(v)
		return v, nil
	}
	return 0, ErrIndexOutOfRange
}

//op:array.get
func arrayGetHost(i *Interpreter, a *HostArray, at int32) (types.Boxed, error) {
	return a.Index(i, int(at))
}

//op:array.set
func arraySet[T types.Scalar](a types.TypedArray[T], at int32, v T) error {
	if n := int(at); uint(n) < uint(len(a)) {
		a[n] = v
		return nil
	}
	return ErrIndexOutOfRange
}

//op:array.set
func arraySetRef(a *types.Array, at int32, v types.Boxed) error {
	if err := within(a.Len(), at, 1); err != nil {
		return err
	}
	a.SetIndex(int(at), v)
	return nil
}

//op:array.set
func arraySetHost(i *Interpreter, a *HostArray, at int32, v types.Boxed) error {
	return a.SetIndex(i, int(at), v)
}

//op:array.fill
func arrayFill[T types.Scalar](a types.TypedArray[T], at int32, v T, n int32) error {
	if err := within(len(a), at, n); err != nil {
		return err
	}
	window := a[at : at+n]
	for k := range window {
		window[k] = v
	}
	return nil
}

//op:array.fill
func arrayFillRef(a *types.Array, at int32, v types.Boxed, n int32) error {
	if err := within(a.Len(), at, n); err != nil {
		return err
	}
	a.Fill(v, int(at), int(n))
	return nil
}

//op:array.fill
func arrayFillHost(i *Interpreter, a *HostArray, at int32, v types.Boxed, n int32) error {
	return a.Fill(i, v, int(at), int(n))
}

//op:array.copy
func arrayCopy[T types.Scalar](dst types.TypedArray[T], at int32, src types.TypedArray[T], from, n int32) error {
	if err := within(len(src), from, n); err != nil {
		return err
	}
	if err := within(len(dst), at, n); err != nil {
		return err
	}
	copy(dst[at:at+n], src[from:from+n])
	return nil
}

//op:array.copy
func arrayCopyRef(dst *types.Array, at int32, src *types.Array, from, n int32) error {
	if err := within(src.Len(), from, n); err != nil {
		return err
	}
	if err := within(dst.Len(), at, n); err != nil {
		return err
	}
	dst.Copy(int(at), src, int(from), int(n))
	return nil
}

// arrayCopyHost converts every element before it writes, so a failure writes
// nothing.
//
//op:array.copy
func arrayCopyHost(i *Interpreter, dst *HostArray, at int32, src types.Boxed, from, n int32) error {
	if n < 0 {
		return ErrIndexOutOfRange
	}
	if src.Kind() != types.KindRef {
		return ErrTypeMismatch
	}
	return i.lend(src.Ref(), int(from), int(n), func(vals []types.Boxed) error {
		return dst.write(i, int(at), vals)
	})
}

//op:array.delete
func arrayDelete(i *Interpreter, a types.Boxed, at int32) (types.Boxed, error) {
	if a.Kind() != types.KindRef {
		return 0, ErrTypeMismatch
	}
	addr := a.Ref()
	switch arr := i.heap.At(addr).(type) {
	case types.TypedArray[bool]:
		return remove(i, addr, arr, at, types.BoxI1)
	case types.TypedArray[int8]:
		return remove(i, addr, arr, at, types.BoxI8)
	case types.TypedArray[int32]:
		return remove(i, addr, arr, at, types.BoxI32)
	case types.TypedArray[int64]:
		return remove(i, addr, arr, at, i.boxI64)
	case types.TypedArray[float32]:
		return remove(i, addr, arr, at, types.BoxF32)
	case types.TypedArray[float64]:
		return remove(i, addr, arr, at, types.BoxF64)
	case *types.Array:
		if err := within(arr.Len(), at, 1); err != nil {
			return 0, err
		}
		v := arr.Index(int(at))
		i.heap.Retain(v)
		arr.Delete(int(at))
		return v, nil
	case *HostArray:
		v, err := arr.Index(i, int(at))
		if err != nil {
			return 0, err
		}
		if err := arr.Delete(int(at)); err != nil {
			i.heap.Release(v)
			return 0, err
		}
		return v, nil
	default:
		return 0, ErrTypeMismatch
	}
}

// remove takes the element at at out of the typed array at addr and returns it
// boxed, before anything changes.
func remove[T types.Scalar](i *Interpreter, addr int, a types.TypedArray[T], at int32, box func(T) types.Boxed) (types.Boxed, error) {
	if err := within(len(a), at, 1); err != nil {
		return 0, err
	}
	out := box(a[at])
	copy(a[at:], a[at+1:])
	i.heap.Set(addr, a[:len(a)-1])
	return out, nil
}

//op:array.slice
func arraySlice(i *Interpreter, a types.Boxed, start, end int32) types.Value {
	return i.slice(a, int(start), int(end))
}

//op:array.new
func stackArrayNew(c *stackCompiler) func(*Interpreter) {
	idx := instr.ParseU16(c.code, c.ip+1)
	c.ip += 3
	if idx >= len(c.types) {
		return trapSegfault
	}
	typ, ok := c.types[idx].(*types.ArrayType)
	if !ok {
		return trapMismatch
	}
	switch typ.ElemKind {
	case types.KindI1:
		return newTyped(func(_ *Interpreter, v types.Boxed) bool { return v.Bool() })
	case types.KindI8:
		return newTyped(func(_ *Interpreter, v types.Boxed) int8 { return int8(v.I32()) })
	case types.KindI32:
		return newTyped(func(_ *Interpreter, v types.Boxed) int32 { return v.I32() })
	case types.KindI64:
		return newTyped((*Interpreter).borrowI64)
	case types.KindF32:
		return newTyped(func(_ *Interpreter, v types.Boxed) float32 { return v.F32() })
	case types.KindF64:
		return newTyped(func(_ *Interpreter, v types.Boxed) float64 { return v.F64() })
	}
	return func(i *Interpreter) {
		size := i.length(1)
		val := types.NewArray(&i.heap, typ, 0)
		val.Append(i.stack[i.sp-size-1 : i.sp-1]...)
		i.yield(size+1, i.heap.Add(val))
		i.fr.ip += 3
	}
}

// newTyped is array.new of a typed array, whose elements get reads.
func newTyped[T types.Scalar](get func(*Interpreter, types.Boxed) T) func(*Interpreter) {
	return func(i *Interpreter) {
		size := i.length(1)
		val := make(types.TypedArray[T], size)
		for j := range val {
			val[j] = get(i, i.stack[i.sp-size-1+j])
		}
		i.yield(size+1, i.heap.Add(val))
		i.fr.ip += 3
	}
}

//op:array.append
func stackArrayAppend(c *stackCompiler) func(*Interpreter) {
	c.ip++
	return func(i *Interpreter) {
		n := i.length(1)
		if i.sp < n+2 {
			panic(ErrStackUnderflow)
		}
		ref := i.stack[i.sp-n-2]
		if ref.Kind() != types.KindRef {
			panic(ErrTypeMismatch)
		}
		addr := ref.Ref()
		args := i.stack[i.sp-n-1 : i.sp-1]
		switch arr := i.heap.At(addr).(type) {
		case types.TypedArray[bool]:
			for _, arg := range args {
				arr = append(arr, arg.Bool())
			}
			i.heap.Set(addr, arr)
		case types.TypedArray[int8]:
			for _, arg := range args {
				arr = append(arr, int8(arg.I32()))
			}
			i.heap.Set(addr, arr)
		case types.TypedArray[int32]:
			for _, arg := range args {
				arr = append(arr, arg.I32())
			}
			i.heap.Set(addr, arr)
		case types.TypedArray[int64]:
			for _, arg := range args {
				arr = append(arr, i.borrowI64(arg))
			}
			i.heap.Set(addr, arr)
		case types.TypedArray[float32]:
			for _, arg := range args {
				arr = append(arr, arg.F32())
			}
			i.heap.Set(addr, arr)
		case types.TypedArray[float64]:
			for _, arg := range args {
				arr = append(arr, arg.F64())
			}
			i.heap.Set(addr, arr)
		case *types.Array:
			arr.Append(args...)
		case *HostArray:
			if err := arr.Append(i, args...); err != nil {
				panic(err)
			}
		default:
			panic(ErrTypeMismatch)
		}
		i.sp -= n + 1
		for k, value := range args {
			if value.Kind() == types.KindRef {
				args[k] = types.BoxedNull
				i.heap.Release(value)
			}
		}
		i.fr.ip++
	}
}

//op:array.iter
func stackArrayIter(c *stackCompiler) func(*Interpreter) {
	return c.iter()
}

//op:struct.new_default
func structNewDefault(i *Interpreter, typ *types.StructType) types.Value {
	return types.NewStruct(&i.heap, typ)
}

//op:struct.get
func structGet(i *Interpreter, s *types.Struct, at int32) (types.Boxed, error) {
	if err := within(len(s.Typ.Fields), at, 1); err != nil {
		return 0, ErrSegmentationFault
	}
	n := int(at)
	data := s.Raw(n)
	switch kind := s.Typ.Fields[n].Kind; kind {
	case types.KindI1, types.KindI8, types.KindI32, types.KindF32, types.KindF64:
		return types.BoxWord(kind, data), nil
	case types.KindI64:
		return i.boxI64(int64(data)), nil
	case types.KindRef:
		v := types.Boxed(data)
		i.heap.Retain(v)
		return v, nil
	default:
		return 0, ErrTypeMismatch
	}
}

//op:struct.get
func structGetHost(i *Interpreter, s *HostStruct, at int32) (types.Boxed, error) {
	return s.Field(i, int(at))
}

//op:struct.set
func structSet(i *Interpreter, s *types.Struct, at int32, v types.Boxed) error {
	if err := within(len(s.Typ.Fields), at, 1); err != nil {
		return ErrSegmentationFault
	}
	n := int(at)
	switch s.Typ.Fields[n].Kind {
	case types.KindI1:
		var bit uint64
		if v.Bool() {
			bit = 1
		}
		s.SetRaw(n, bit)
	case types.KindI8:
		s.SetRaw(n, uint64(uint32(int32(v.I8()))))
	case types.KindI32:
		s.SetRaw(n, uint64(uint32(v.I32())))
	case types.KindI64:
		s.SetRaw(n, uint64(i.borrowI64(v)))
	case types.KindF32:
		s.SetRaw(n, uint64(math.Float32bits(v.F32())))
	case types.KindF64:
		s.SetRaw(n, math.Float64bits(v.F64()))
	case types.KindRef:
		s.SetField(n, v)
	default:
		return ErrTypeMismatch
	}
	return nil
}

// within traps unless the n elements from from lie within length.
func within(length int, from, n int32) error {
	if n < 0 || from < 0 || int(from)+int(n) > length {
		return ErrIndexOutOfRange
	}
	return nil
}

//op:struct.set
func structSetHost(i *Interpreter, s *HostStruct, at int32, v types.Boxed) error {
	return s.SetField(i, int(at), v)
}

//op:struct.new
func stackStructNew(c *stackCompiler) func(*Interpreter) {
	idx := instr.ParseU16(c.code, c.ip+1)
	c.ip += 3
	if idx >= len(c.types) {
		return trapSegfault
	}
	typ, ok := c.types[idx].(*types.StructType)
	if !ok {
		return trapMismatch
	}
	size := len(typ.Fields)
	var wide []int
	for j, f := range typ.Fields {
		switch f.Kind {
		case types.KindI32, types.KindI8, types.KindI1, types.KindF32, types.KindF64, types.KindRef:
		case types.KindI64:
			wide = append(wide, j)
		default:
			return trapMismatch
		}
	}
	return func(i *Interpreter) {
		if i.sp < size {
			panic(ErrStackUnderflow)
		}
		for _, j := range wide {
			i.borrowI64(i.stack[i.sp-size+j])
		}
		args := i.stack[i.sp-size : i.sp]
		i.yield(size, i.heap.Add(types.NewStruct(&i.heap, typ, args...)))
		i.fr.ip += 3
	}
}

// mapNewDefault is a new empty map of typ sized for capacity entries.
//
//op:map.new_default
func mapNewDefault(i *Interpreter, typ *types.MapType, n int32) (types.Value, error) {
	if n < 0 {
		return nil, ErrIndexOutOfRange
	}
	return types.NewMap(&i.heap, typ, int(n)), nil
}

//op:map.len
func mapLen(m *types.Map) int32 {
	return int32(m.Len())
}

//op:map.len
func mapLenHost(m *HostMap) int32 {
	return int32(m.Len())
}

//op:map.get
func mapGet(i *Interpreter, m *types.Map, key types.Boxed) (types.Boxed, error) {
	val, _, err := mapLookup(i, m, key)
	return val, err
}

//op:map.get
func mapGetHost(i *Interpreter, m *HostMap, key types.Boxed) (types.Boxed, error) {
	val, _, err := mapLookupHost(i, m, key)
	return val, err
}

//op:map.lookup
func mapLookup(i *Interpreter, m *types.Map, key types.Boxed) (types.Boxed, bool, error) {
	if !m.Accepts(key) {
		return 0, false, ErrTypeMismatch
	}
	val, ok := m.Load(key)
	if !ok {
		val = m.Zero
	}
	i.heap.Retain(val)
	return val, ok, nil
}

//op:map.lookup
func mapLookupHost(i *Interpreter, m *HostMap, key types.Boxed) (types.Boxed, bool, error) {
	val, ok, err := m.Load(i, key)
	if err == nil && !ok {
		val = types.Zero(m.typ.ElemKind)
	}
	return val, ok, err
}

//op:map.set
func mapSet(m *types.Map, key, val types.Boxed) error {
	if !m.Accepts(key) {
		return ErrTypeMismatch
	}
	m.Store(key, val)
	return nil
}

//op:map.set
func mapSetHost(i *Interpreter, m *HostMap, key, val types.Boxed) error {
	return m.Store(i, key, val)
}

//op:map.delete
func mapDelete(m *types.Map, key types.Boxed) error {
	if !m.Accepts(key) {
		return ErrTypeMismatch
	}
	m.Delete(key)
	return nil
}

//op:map.delete
func mapDeleteHost(i *Interpreter, m *HostMap, key types.Boxed) error {
	return m.Delete(i, key)
}

//op:map.clear
func mapClear(m *types.Map) {
	m.Clear()
}

//op:map.clear
func mapClearHost(m *HostMap) {
	m.Clear()
}

//op:map.new
func stackMapNew(c *stackCompiler) func(*Interpreter) {
	idx := instr.ParseU16(c.code, c.ip+1)
	c.ip += 3
	if idx >= len(c.types) {
		return trapSegfault
	}
	typ, ok := c.types[idx].(*types.MapType)
	if !ok {
		return trapMismatch
	}
	return func(i *Interpreter) {
		size := i.length(2)
		m := types.NewMap(&i.heap, typ, size)
		args := i.stack[i.sp-1-size*2 : i.sp-1]
		for j := 0; j < size; j++ {
			if !m.Accepts(args[j*2]) {
				panic(ErrTypeMismatch)
			}
		}
		for j := 0; j < size; j++ {
			m.Store(args[j*2], args[j*2+1])
		}
		i.yield(size*2+1, i.heap.Add(m))
		i.fr.ip += 3
	}
}

// length is the element count on top, over which count words each lie.
func (i *Interpreter) length(count int) int {
	if i.sp == 0 {
		panic(ErrStackUnderflow)
	}
	size := int(i.stack[i.sp-1].I32())
	if size < 0 {
		panic(ErrIndexOutOfRange)
	}
	if i.sp < size*count+1 {
		panic(ErrStackUnderflow)
	}
	return size
}

//op:map.iter
func stackMapIter(c *stackCompiler) func(*Interpreter) {
	return c.iter()
}

// iter pushes the continuation that walks the container on top.
func (c *stackCompiler) iter() func(*Interpreter) {
	op := instr.Opcode(c.code[c.ip])
	idx := instr.ParseU16(c.code, c.ip+1)
	c.ip += 3
	return func(i *Interpreter) {
		i.iter(op, idx)
		i.fr.ip += 3
	}
}

//op:error.new
func errorNew(i *Interpreter, payload, code types.Boxed) (types.Boxed, error) {
	if code.Kind() != types.KindI32 {
		return 0, ErrTypeMismatch
	}
	e := types.NewError(&i.heap, types.ErrorCode(code.I32()), i.errorMessage(payload), payload)
	return types.BoxRef(i.heap.Add(e)), nil
}

//op:error.get
func errorGet(i *Interpreter, e *types.Error) types.Boxed {
	val := e.Value()
	i.heap.Retain(val)
	return val
}

//op:error.code
func errorCode(e *types.Error) int32 {
	return int32(e.Code())
}

//op:throw
func stackThrow(c *stackCompiler) func(*Interpreter) {
	c.ip++
	return func(i *Interpreter) {
		if i.sp == 0 {
			panic(ErrStackUnderflow)
		}
		i.sp--
		i.raise(i.stack[i.sp])
	}
}
