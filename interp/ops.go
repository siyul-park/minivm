package interp

import (
	"fmt"
	"math"
	"math/bits"
	"slices"
	"unsafe"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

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
			if i.depth() < 1 {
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
		if i.depth() < 1 {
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
		if i.depth() < 1 {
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

// regJumpBack takes a back edge, whose work is k. Once none is left the frame
// yields at the next node, if that starts a block, and dispatch refills it
// through the slot of that entry; the block leaves register code at once
// otherwise, and the next one that starts an entry yields.
func regJumpBack(n *node, i *Interpreter) *node {
	if i.left -= int(n.k); i.left > 0 {
		return n.next
	}
	// The block starts at or before the instruction of its first node.
	ip := n.next.ip
	for i.fr.fn.regEntries[ip] == nil {
		ip--
	}
	if e := i.fr.fn.regEntries[ip]; e.node == n.next {
		return e.reach(i, n.next)
	}
	return n.next
}

// regEnter enters a loop from outside: through its slot, whose code may have been
// replaced since.
func regEnter(n *node, i *Interpreter) *node {
	return n.link.entry.reach(i, n.next)
}

func regBrIf(n *node, i *Interpreter) *node {
	if i.regs.get(n.a).I32() != 0 {
		return n.alt
	}
	return n.next
}

func regBrTable(n *node, i *Interpreter) *node {
	table := n.link.table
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
		if i.depth() < 1 {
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
		if i.depth() < 1 {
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
		if i.depth() < 2 {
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
		if i.depth() < 3 {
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
	// owned says in its first bit whether from holds a count, in its second
	// whether other does.
	from, other, owned := n.a, n.b, n.k
	if r.get(n.c).I32() == 0 {
		from, other, owned = other, from, owned<<1|owned>>1
	}
	w, lost := r.get(from), types.BoxedNull
	if n.kind != types.KindI64 && owned&1 == 0 {
		i.heap.Retain(w)
	}
	if owned&2 != 0 {
		lost = r.get(other)
	}
	r.set(n.dst, w)
	n.release(i, lost)
	return n.next
}

func regMove(n *node, i *Interpreter) *node {
	r := i.regs
	r.set(n.dst, r.get(n.a))
	return n.next
}

// regFit moves a narrow integer to a place of another narrow kind.
func regFit(n *node, i *Interpreter) *node {
	r := i.regs
	r.set(n.dst, types.BoxWord(n.kind, uint64(r.get(n.a))))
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

// regStore repeats put, because calling it cost a kernel 2 %.
func regStore(n *node, i *Interpreter) *node {
	r := i.regs
	w := r.get(n.a)
	switch {
	case n.kind == types.KindI64:
		n.record(i)
		w = i.boxI64(int64(w))
	case n.borrowed:
		i.heap.Retain(w)
	}
	old := r.get(n.dst)
	r.set(n.dst, w)
	n.release(i, old)
	return n.next
}

func regUnbox(n *node, i *Interpreter) *node {
	r := i.regs
	w, ok := i.raw(r.get(n.a), n.kind)
	if !ok {
		return n.deopt(i)
	}
	r.set(n.dst, w)
	return n.next
}

func regBox(n *node, i *Interpreter) *node {
	n.record(i)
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
	n.release(i, i.regs.get(n.a))
	return n.next
}

// regRelease runs the operation n.next and then releases the operand a it took,
// read before the result may take its register. A node that left register code
// left its operands to stack code.
func regRelease(n *node, i *Interpreter) *node {
	w := i.regs.get(n.a)
	next := n.next.run(n.next, i)
	if next != nil {
		n.next.release(i, w)
	}
	return next
}

// regReleaseAll is regRelease for two operands, or three with c, released top
// first as stack code does.
func regReleaseAll(n *node, i *Interpreter) *node {
	x, y, z := i.regs.get(n.a), i.regs.get(n.b), types.BoxedNull
	if n.c != 0 {
		z = i.regs.get(n.c)
	}
	next := n.next.run(n.next, i)
	if next != nil {
		n.next.release(i, z)
		n.next.release(i, y)
		n.next.release(i, x)
	}
	return next
}

//op:call
func stackCall(c *stackCompiler) func(*Interpreter) {
	c.ip++
	return func(i *Interpreter) {
		ref := i.target()
		switch fn := i.heap.At(ref).(type) {
		case *types.Function:
			i.enter(i.function(ref), ref, nil)
		case *types.Closure:
			i.enter(i.function(int(fn.Fn)), ref, fn.Upvals)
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
		ref := i.target()
		switch fn := i.heap.At(ref).(type) {
		case *types.Function:
			i.tailCall(i.function(ref), ref, nil)
		case *types.Closure:
			i.tailCall(i.function(int(fn.Fn)), ref, fn.Upvals)
		case *HostFunction:
			i.invoke(fn, true)
		default:
			panic(ErrTypeMismatch)
		}
	}
}

//op:return
func stackReturn(c *stackCompiler) func(*Interpreter) {
	c.ip++
	return func(i *Interpreter) {
		if i.fr.fn.addr == 0 {
			panic(ErrFrameUnderflow)
		}
		i.retire(i.fr.fn.returns)
	}
}

// regCall enters the frame of the constant callee n is linked to.
func regCall(n *node, i *Interpreter) *node {
	x := n.link
	u := x.callee
	if u == nil {
		if u, _, _ = n.callee(i); u == nil {
			return n.bridgeCall(i)
		}
	}
	f := i.fr
	base := f.bp + int(n.dst)
	if i.fp == len(i.frames) || base+u.size > len(i.stack) {
		return n.bridgeCall(i)
	}
	n.enter(i, u, base, x.lent)
	i.left -= u.weight
	return u.start.reach(i, u.start.node)
}

// regCallRef enters the frame of the function or closure in a register. The
// frame takes the count the caller holds in an operand; a slot of the caller
// keeps its own while the frame runs. The params the callee writes hold a count.
func regCallRef(n *node, i *Interpreter) *node {
	f := i.fr
	base := f.bp + int(n.dst)
	u, ref, upvals := n.callee(i)
	if u == nil || i.fp == len(i.frames) || base+u.size > len(i.stack) {
		return n.bridgeCall(i)
	}
	r := i.regs
	kept := n.link.lent & u.borrows
	for m := n.link.lent &^ kept; m != 0; m &= m - 1 {
		i.heap.Retain(r.get(n.dst + uint16(bits.TrailingZeros64(m))))
	}
	g := &i.frames[i.fp]
	n.enter(i, u, base, kept)
	g.ref, g.release, g.upvals = ref, n.link.owned, upvals
	i.left -= u.weight
	return u.start.reach(i, u.start.node)
}

// regTail replaces the frame by one of the callee.
func regTail(n *node, i *Interpreter) *node {
	f := i.fr
	u, ref, upvals := n.link.callee, int(n.k), []types.Boxed(nil)
	if ref == 0 || u == nil {
		u, ref, upvals = n.callee(i)
	}
	if i.fp == 1 || u == nil || f.bp+u.size > len(i.stack) {
		return n.deopt(i)
	}
	// The new frame holds a count of a callee that is no constant.
	if n.k == 0 && !n.link.owned {
		i.heap.Retain(types.BoxRef(ref))
	}
	n.vacate(i)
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
	return u.start.reach(i, u.start.node)
}

// regReturn moves the results to where the caller takes them and goes on there:
// in register code when that called, else in stack code.
func regReturn(n *node, i *Interpreter) *node {
	f, r := i.fr, i.regs
	if n.k&^f.kept != 0 || f.release {
		n.vacate(i)
	}
	var p *frame
	if i.fp > 1 {
		p = &i.frames[i.fp-2]
	}
	if p == nil || p.phase != standing {
		// Stack code called it.
		for j, t := range f.fn.Typ.Returns {
			i.stack[f.bp+j] = i.operand(t.Kind(), uint64(r.get(n.a+uint16(j))), true)
		}
		i.leave(f, f.bp+f.fn.returns)
		return nil
	}
	r.set(0, r.get(n.a))
	for j := uint16(1); j < n.b; j++ {
		r.set(j, r.get(n.a+j))
	}
	i.fp--
	i.fr, i.regs = p, newWindow(i.stack, p.bp)
	return p.at.next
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
		if i.depth() < 1 {
			panic(ErrStackUnderflow)
		}
		// A host callee becomes a body that runs it once.
		ref := i.stack[i.sp-1]
		if ref.Kind() != types.KindRef {
			panic(ErrTypeMismatch)
		}
		i.stack[i.sp-1] = types.BoxRef(i.heap.Add(over(i, ref)))
		i.heap.Release(ref)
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
		i.spend(grain)
	}
}

// regResume resumes the continuation on top of the node's operands, or else
// runs the stack RESUME, which delivers to the frame past it or at the clause
// it takes.
func regResume(n *node, i *Interpreter) *node {
	i.fr.clause = 0
	throw := instr.Opcode(i.fr.fn.Code[n.ip]) == instr.RESUME_THROW
	if !throw {
		if next, ok := n.resume(i); ok {
			return next
		}
	}
	// The node counts the values by the handle's static type, which a verified
	// program need not keep: a continuation of other counts leaves register
	// code.
	takes := n.link.takes
	if ref := i.regs.get(n.a + uint16(len(takes)-1)); ref.IsRef() {
		c, ok := i.heap.At(ref.Ref()).(*Continuation)
		if ok && c.cursor != nil && len(takes) == 1 {
			// A built-in walker steps in place.
			f, lent := n.record(i), len(i.registers.lent)
			f.phase, f.ip = waiting, int(n.ip)
			i.sp = n.base(i) + 1
			if i.step(c, n.link.clause, ref.Ref()) {
				i.registers.reclaim(&i.heap, lent)
				// A step that spent the share leaves the frame to dispatch.
				if i.spend(grain); f.ip&idle != 0 {
					return nil
				}
				return n.rejoin(i)
			}
		}
		if ok && (c.state == fresh || c.state == suspended) && !c.fits(i.tags, throw, len(takes)-1, len(n.link.gives)) {
			return n.deopt(i)
		}
	}
	return regExec(n, i)
}

// regSuspend suspends to the innermost prompt when its resumer is in registers,
// or else runs the stack SUSPEND.
func regSuspend(n *node, i *Interpreter) *node {
	k := len(i.prompts) - 1
	if k < 0 {
		return regExec(n, i)
	}
	p := i.prompts[k]
	takes := n.link.takes
	if p.clause == nil || p.fp < i.floor || p.fp < 1 || p.cont == 0 || len(takes) > crossing {
		return regExec(n, i)
	}
	resumer := &i.frames[p.fp-1]
	if resumer.phase == stacked || resumer.at.link == nil || resumer.at.link.clause == nil {
		return regExec(n, i)
	}
	clause := p.clause.find(i, i.tags[n.k])
	if clause < 0 || i.heap.Count(p.cont) != 1 {
		return regExec(n, i)
	}
	m := resumer.at
	// The clause takes the params and the handle.
	gives := m.link.clauses[clause]
	if len(gives) != len(takes)+1 || !slices.Equal(gives[:len(takes)], takes) {
		return regExec(n, i)
	}
	for at := p.fp; at < i.fp; at++ {
		if i.frames[at].phase == stacked {
			return regExec(n, i)
		}
	}
	c, ok := i.heap.At(p.cont).(*Continuation)
	if !ok || c.Fn != nil {
		return regExec(n, i)
	}

	f := i.fr
	var words [crossing]types.Boxed
	for j := range takes {
		words[j] = i.regs.get(n.a + uint16(j))
	}
	f.at, f.phase = n, waiting
	f.ip = int(n.ip) + int(n.width)
	i.capture(c, i.tags[n.k], k, n.base(i))

	window := newWindow(i.stack, resumer.bp)
	for j := range takes {
		window.set(m.dst+uint16(j), words[j])
	}
	window.set(m.dst+uint16(len(takes)), types.BoxRef(p.cont))
	resumer.phase = standing
	i.fr, i.regs = resumer, window
	i.sp = p.sp + len(takes) + 1
	return m.link.table[clause].arrive(i)
}

func regExec(n *node, i *Interpreter) *node {
	n.record(i)
	n.box(i)
	return n.bridge(i, n.base(i)+len(n.link.takes))
}

//op:local.get
func stackLocalGet(c *stackCompiler) func(*Interpreter) {
	idx := int(c.code[c.ip+1])
	c.ip += 2
	if idx >= len(c.locals) {
		return trapSegfault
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
	kind := kindOf(c.locals, idx)
	c.ip += 2
	return func(i *Interpreter) {
		if i.depth() < 1 {
			panic(ErrStackUnderflow)
		}
		addr := i.fr.bp + idx
		if addr >= i.sp {
			panic(ErrSegmentationFault)
		}
		val := narrow(kind, i.stack[i.sp-1])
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
	kind := kindOf(c.locals, idx)
	c.ip += 2
	return func(i *Interpreter) {
		if i.depth() < 1 {
			panic(ErrStackUnderflow)
		}
		addr := i.fr.bp + idx
		if addr >= i.sp {
			panic(ErrSegmentationFault)
		}
		val := narrow(kind, i.stack[i.sp-1])
		i.stack[i.sp-1] = val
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
	kind := kindOf(c.globals, idx)
	c.ip += 3
	return func(i *Interpreter) {
		if i.depth() < 1 {
			panic(ErrStackUnderflow)
		}
		if idx >= len(i.globals) {
			panic(ErrSegmentationFault)
		}
		val := narrow(kind, i.stack[i.sp-1])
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
	kind := kindOf(c.globals, idx)
	c.ip += 3
	return func(i *Interpreter) {
		if i.depth() < 1 {
			panic(ErrStackUnderflow)
		}
		if idx >= len(i.globals) {
			panic(ErrSegmentationFault)
		}
		val := narrow(kind, i.stack[i.sp-1])
		i.stack[i.sp-1] = val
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
	kind := kindOf(c.captures, idx)
	c.ip += 2
	return func(i *Interpreter) {
		if i.depth() < 1 {
			panic(ErrStackUnderflow)
		}
		if idx >= len(i.fr.upvals) {
			panic(ErrSegmentationFault)
		}
		val := narrow(kind, i.stack[i.sp-1])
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

//op:global.get
func regGlobalGet(n *node, i *Interpreter) *node {
	idx := int(n.k)
	if idx >= len(i.globals) {
		return n.deopt(i)
	}
	w := i.globals[idx]
	if n.kind == types.KindI64 {
		n.record(i)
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
		return n.deopt(i)
	}
	w := n.put(i)
	old := i.globals[idx]
	i.globals[idx] = w
	n.release(i, old)
	return n.next
}

//op:upval.get
func regUpvalGet(n *node, i *Interpreter) *node {
	idx := int(n.k)
	if idx >= len(i.fr.upvals) {
		return n.deopt(i)
	}
	w := i.fr.upvals[idx]
	if n.kind == types.KindI64 {
		n.record(i)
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
		return n.deopt(i)
	}
	w := n.put(i)
	upvals := i.fr.upvals
	old := upvals[idx]
	upvals[idx] = w
	n.release(i, old)
	return n.next
}

//op:ref.ne
func refNe(i *Interpreter, x, y types.Boxed) bool {
	return !refEq(i, x, y)
}

//op:ref.eq
func refEq(i *Interpreter, x, y types.Boxed) bool {
	return i.heap.Equal(x, y)
}

//op:ref.to_value
func refToValue(i *Interpreter, x types.Boxed) types.Boxed {
	out := reform(i, x, true)
	i.heap.Retain(out)
	return out
}

//op:ref.to_pointer
func refToPointer(i *Interpreter, x types.Boxed) types.Boxed {
	out := reform(i, x, false)
	i.heap.Retain(out)
	return out
}

// reform is x as a value reference, or else as a pointer, and traps when its
// object has no such form. A value only, such as a String, stays as it is. It
// moves no count.
func reform(i *Interpreter, x types.Boxed, byValue bool) types.Boxed {
	pointer, value := i.heap.Forms(x)
	switch {
	case byValue && !value, !byValue && !pointer:
		panic(ErrTypeMismatch)
	case !byValue:
		return x.ToPointer()
	case pointer:
		return x.ToValue()
	default:
		return x
	}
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
		if i.depth() < 1 {
			panic(ErrStackUnderflow)
		}
		val := i.stack[i.sp-1]
		if out := refCast(i, typ, val); out != val {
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
		if i.depth() < 1 {
			panic(ErrStackUnderflow)
		}
		addr := i.stack[i.sp-1].Ref()
		fn, ok := i.heap.At(addr).(*types.Function)
		if !ok {
			panic(ErrTypeMismatch)
		}
		captures := len(fn.Captures)
		if i.depth() < captures+1 {
			panic(ErrStackUnderflow)
		}
		base := i.sp - captures - 1
		for j, t := range fn.Captures {
			i.stack[base+j] = narrow(t.Kind(), i.stack[base+j])
		}
		closure := types.NewClosure(&i.heap, fn.Typ, types.Ref(addr), i.stack[base:base+captures]...)
		ref := i.heap.Add(closure)
		i.yield(i.sp-base, ref)
		i.fr.ip++
	}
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

// refCast is val as a value of typ, and traps when it is not one. A scalar type
// unboxes the cell of a reference; the word's count stays with the caller.
func refCast(i *Interpreter, typ types.Type, val types.Boxed) types.Boxed {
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
	// A cast to a type of another kind than the node's is stack code's.
	if n.link.kind != n.kind && n.link.typ != types.TypeAny() {
		return n.deopt(i)
	}
	r := i.regs
	w := r.get(n.a)
	if w.IsRef() {
		if w == types.BoxedNull || !n.link.typ.Cast(i.heap.At(w.Ref()).Type()) {
			return n.deopt(i)
		}
		if n.kind == types.KindRef {
			return n.next
		}
	}
	v, ok := i.raw(w, n.kind)
	if !ok {
		return n.deopt(i)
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

// scalarArray is a new typed array of typ's scalar element kind holding elems,
// in which a null is zero. An element computed as another kind is
// ErrTypeMismatch; an i32 element narrows to i8 or i1 as array.new narrows it.
func scalarArray(i *Interpreter, typ *types.ArrayType, elems []types.Value) (types.Value, error) {
	out, err := arrayNewDefault(i, typ, int32(len(elems)))
	if err != nil {
		return nil, err
	}
	for k, elem := range elems {
		if elem == nil {
			return nil, fmt.Errorf("%w: element=nil array=%s", ErrTypeMismatch, typ)
		}
		if types.IsNull(elem) {
			continue
		}
		if elem.Kind().Repr() != typ.ElemKind.Repr() {
			return nil, fmt.Errorf("%w: element=%s array=%s", ErrTypeMismatch, elem.Type(), typ)
		}
		// The lanes match, so the read of the other one is never used.
		n, _ := asInt(elem)
		f, _ := asFloat(elem)
		switch a := out.(type) {
		case types.TypedArray[bool]:
			a[k] = n != 0
		case types.TypedArray[int8]:
			a[k] = int8(n)
		case types.TypedArray[int32]:
			a[k] = int32(n)
		case types.TypedArray[int64]:
			a[k] = n
		case types.TypedArray[float32]:
			a[k] = float32(f)
		case types.TypedArray[float64]:
			a[k] = f
		}
	}
	return out, nil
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
	return lend(i, src.Ref(), int(from), int(n), func(vals []types.Boxed) error {
		return dst.write(i, int(at), vals)
	})
}

//op:array.delete
func arrayDelete(i *Interpreter, a types.Boxed, at int32) (types.Boxed, error) {
	if a.Kind() != types.KindRef {
		return 0, ErrTypeMismatch
	}
	addr, n := a.Ref(), int(at)
	array := i.heap.At(addr)
	// The element is boxed before anything changes.
	v, err := element(i, array, n)
	if err != nil {
		return 0, err
	}
	switch array := array.(type) {
	case types.TypedArray[bool]:
		i.heap.Set(addr, slices.Delete(array, n, n+1))
	case types.TypedArray[int8]:
		i.heap.Set(addr, slices.Delete(array, n, n+1))
	case types.TypedArray[int32]:
		i.heap.Set(addr, slices.Delete(array, n, n+1))
	case types.TypedArray[int64]:
		i.heap.Set(addr, slices.Delete(array, n, n+1))
	case types.TypedArray[float32]:
		i.heap.Set(addr, slices.Delete(array, n, n+1))
	case types.TypedArray[float64]:
		i.heap.Set(addr, slices.Delete(array, n, n+1))
	case *types.Array:
		array.Delete(n)
	case *HostArray:
		if err := array.Delete(n); err != nil {
			i.heap.Release(v)
			return 0, err
		}
	}
	return v, nil
}

//op:array.slice
func arraySlice(i *Interpreter, a types.Boxed, start, end int32) (types.Value, error) {
	if a.Kind() != types.KindRef {
		return nil, ErrTypeMismatch
	}
	from, n := int(start), int(end)-int(start)
	source := i.heap.At(a.Ref())
	if view, ok := source.(*HostArray); ok {
		if view.typ.ElemKind == types.KindRef {
			if from < 0 || n < 0 || int(end) > view.Len() {
				return nil, ErrIndexOutOfRange
			}
			out := types.NewArray(&i.heap, view.typ, 0)
			err := lend(i, a.Ref(), from, n, func(vals []types.Boxed) error {
				out.Append(vals...)
				return nil
			})
			return out, err
		}
		var err error
		if source, err = view.Clone(i); err != nil {
			return nil, err
		}
	}
	switch source := source.(type) {
	case types.TypedArray[bool]:
		return cut(source, start, end)
	case types.TypedArray[int8]:
		return cut(source, start, end)
	case types.TypedArray[int32]:
		return cut(source, start, end)
	case types.TypedArray[int64]:
		return cut(source, start, end)
	case types.TypedArray[float32]:
		return cut(source, start, end)
	case types.TypedArray[float64]:
		return cut(source, start, end)
	case *types.Array:
		if from < 0 || n < 0 || int(end) > source.Len() {
			return nil, ErrIndexOutOfRange
		}
		out := types.NewArray(&i.heap, source.Typ, n)
		out.Copy(0, source, from, n)
		return out, nil
	default:
		return nil, ErrTypeMismatch
	}
}

// cut is a copy of the elements start through end of a.
func cut[T types.Scalar](a types.TypedArray[T], start, end int32) (types.Value, error) {
	if start < 0 || start > end || int(end) > len(a) {
		return nil, ErrIndexOutOfRange
	}
	return append(make(types.TypedArray[T], 0, end-start), a[start:end]...), nil
}

// lend calls use with the n elements from from of the array at addr, each
// lent until use returns.
func lend(i *Interpreter, addr, from, n int, use func(vals []types.Boxed) error) error {
	array := i.heap.At(addr)
	vals := make([]types.Boxed, 0, min(n, length(array)))
	defer func() {
		for _, v := range vals {
			i.heap.Release(v)
		}
	}()
	for k := range n {
		v, err := element(i, array, from+k)
		if err != nil {
			return err
		}
		vals = append(vals, v)
	}
	return use(vals)
}

// element is element at of the array v, with a reference of its own.
func element(i *Interpreter, v types.Value, at int) (types.Boxed, error) {
	n := int32(at)
	switch a := v.(type) {
	case types.TypedArray[bool]:
		x, err := arrayGet(a, n)
		return types.BoxI1(x), err
	case types.TypedArray[int8]:
		x, err := arrayGet(a, n)
		return types.BoxI8(x), err
	case types.TypedArray[int32]:
		x, err := arrayGet(a, n)
		return types.BoxI32(x), err
	case types.TypedArray[int64]:
		x, err := arrayGet(a, n)
		if err != nil {
			return 0, err
		}
		return i.boxI64(x), nil
	case types.TypedArray[float32]:
		x, err := arrayGet(a, n)
		return types.BoxF32(x), err
	case types.TypedArray[float64]:
		x, err := arrayGet(a, n)
		return types.BoxF64(x), err
	case *types.Array:
		return arrayGetRef(i, a, n)
	case *HostArray:
		return arrayGetHost(i, a, n)
	default:
		return 0, ErrTypeMismatch
	}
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

// length is the number of elements of the array v.
func length(v types.Value) int {
	a, ok := v.(interface{ Len() int })
	if !ok {
		panic(ErrTypeMismatch)
	}
	return a.Len()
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
		size := count(i, 1)
		val := types.NewArray(&i.heap, typ, 0)
		val.Append(i.stack[i.sp-size-1 : i.sp-1]...)
		i.yield(size+1, i.heap.Add(val))
		i.fr.ip += 3
	}
}

// newTyped is array.new of a typed array, whose elements get reads.
func newTyped[T types.Scalar](get func(*Interpreter, types.Boxed) T) func(*Interpreter) {
	return func(i *Interpreter) {
		size := count(i, 1)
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
		n := count(i, 1)
		if i.depth() < n+2 {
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
		i.drop(args)
		i.fr.ip++
	}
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
		if i.depth() < size {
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
		size := count(i, 2)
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

// count is the number of elements on top, over which width words each lie.
func count(i *Interpreter, width int) int {
	if i.depth() < 1 {
		panic(ErrStackUnderflow)
	}
	size := int(i.stack[i.sp-1].I32())
	if size < 0 {
		panic(ErrIndexOutOfRange)
	}
	if i.depth() < size*width+1 {
		panic(ErrStackUnderflow)
	}
	return size
}

// stackIter replaces the container on top of the stack with a walker over it, a
// continuation that retains the container and suspends with the tag once per
// element: a map's entries in insertion order, a host map's from a snapshot
// copy; an array's elements, reading the length at every step so an element
// appended during the walk is walked too; a string's runes.
//
//op:string.iter
//op:array.iter
//op:map.iter
func stackIter(c *stackCompiler) func(*Interpreter) {
	op := instr.Opcode(c.code[c.ip])
	idx := instr.ParseU16(c.code, c.ip+1)
	c.ip += 3
	return func(i *Interpreter) {
		if i.depth() < 1 {
			panic(ErrStackUnderflow)
		}
		ref, tag := i.stack[i.sp-1], i.tags[idx]
		if ref.Kind() != types.KindRef || i.heap.At(ref.Ref()) == nil || len(tag.Type.Returns) != 0 {
			panic(ErrTypeMismatch)
		}
		addr, pair := ref.Ref(), len(tag.Type.Params) == 2
		cur := &cursor{pair: pair}
		switch v := i.heap.At(addr); op {
		case instr.MAP_ITER:
			typ, ok := v.Type().(*types.MapType)
			if !ok || !accepts(tag, []types.Type{typ.Key}, []types.Type{typ.Key, typ.Elem}) {
				panic(ErrTypeMismatch)
			}
			m, ok := v.(*types.Map)
			if !ok {
				host, ok := v.(*HostMap)
				if !ok {
					panic(ErrTypeMismatch)
				}
				// The walk is over a VM copy, which the walker alone holds.
				copied, err := host.Clone(i)
				if err != nil {
					panic(err)
				}
				addr, m = i.heap.Add(copied), copied
			}
			cur.family, cur.m = walkMap, *types.NewMapIterator(m)
		case instr.ARRAY_ITER:
			typ, ok := v.Type().(*types.ArrayType)
			if !ok || !accepts(tag, []types.Type{typ.Elem}, []types.Type{types.TypeI32(), typ.Elem}) {
				panic(ErrTypeMismatch)
			}
			_, cur.host = v.(*HostArray)
			cur.family = walkArray
		default:
			text, ok := v.(types.String)
			if !ok || !accepts(tag, []types.Type{types.TypeI32()}, []types.Type{types.TypeString()}) {
				panic(ErrTypeMismatch)
			}
			cur.family, cur.s = walkString, *types.NewStringIterator(text)
			if tag.Type.Params[0].Kind() == types.KindI32 {
				cur.family = walkRune
			}
		}
		cur.addr = addr
		fn := func(i *Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
			values, ok := cur.next(i, results[:0])
			if !ok {
				return len(values), nil, nil
			}
			return len(values), tag, nil
		}
		if addr == ref.Ref() {
			i.heap.Retain(ref)
		}
		i.stack[i.sp-1] = types.BoxRef(i.heap.Add(&Continuation{Typ: walked, Fn: fn, held: addr, tag: tag, cursor: cur}))
		i.heap.Release(ref)
		i.fr.ip += 3
	}
}

// accepts reports whether the params of tag match one of the shapes.
func accepts(tag *types.Tag, shapes ...[]types.Type) bool {
	for _, shape := range shapes {
		if len(shape) != len(tag.Type.Params) {
			continue
		}
		match := true
		for idx, want := range tag.Type.Params {
			match = match && want.Cast(shape[idx])
		}
		if match {
			return true
		}
	}
	return false
}

//op:error.new
func errorNew(i *Interpreter, payload, code types.Boxed) (types.Boxed, error) {
	if code.Kind() != types.KindI32 {
		return 0, ErrTypeMismatch
	}
	// The text of a string is not quoted.
	v := i.value(payload)
	message := v.String()
	if s, ok := v.(types.String); ok {
		message = string(s)
	}
	e := types.NewError(&i.heap, types.ErrorCode(code.I32()), message, payload)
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
		if i.depth() < 1 {
			panic(ErrStackUnderflow)
		}
		i.sp--
		i.raise(i.stack[i.sp])
	}
}
