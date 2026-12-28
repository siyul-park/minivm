package interp

import (
	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/register"
	"github.com/siyul-park/minivm/types"
)

// phase is where a register frame stands about its node at.
type phase uint8

const (
	// standing is before the node: nothing of it has happened.
	standing phase = iota
	// releasing is after the node: its result stands, and it releases what it
	// took.
	releasing
	// waiting is at the node, for stack code, which owns the stack from the
	// node's operands up. A frame below another waits whatever its phase says.
	waiting
)

// charge takes the work w from the budget on the way to next, and runs a
// safepoint when it runs out.
func (i *Interpreter) charge(w int, next *node) *node {
	if i.left -= w; i.left > 0 {
		return next
	}
	return i.poll(next)
}

// poll runs a safepoint with the running frame standing before next, which a
// hook reads as stack code leaves it. It returns next, or nil when the frame is
// no longer one of register code.
func (i *Interpreter) poll(next *node) *node {
	f := i.record(next)
	f.phase, f.ip = standing, next.src.IP
	if err := i.refill(); err != nil {
		return i.stop(err)
	}
	if f.routine == nil {
		return nil
	}
	return next
}

// fail raises err at n, as the stack handler of its instruction would.
func (i *Interpreter) fail(n *node, err error) {
	i.record(n)
	panic(err)
}

// depart leaves register code at n: the frame becomes stack code, and the stack
// handler of n's instruction runs it, raising what n could not do.
func (i *Interpreter) depart(n *node) *node {
	f := i.fr
	f.at, f.phase = n, standing
	i.restoreFrame(i.fp - 1)
	if stack := i.registers.stackCode[f.addr]; f.ip < len(stack) {
		stack[f.ip](i)
	}
	return nil
}

// stray leaves register code past n, whose operation gave a result of another
// kind than its form states: results replace the operands of the instruction
// on the stack, as stack code leaves them.
func (i *Interpreter) stray(n *node, results ...types.Boxed) *node {
	f := i.fr
	var held []types.Boxed
	for _, at := range n.src.Release {
		held = append(held, i.regs.get(at))
	}
	f.at, f.phase = n, waiting
	base := f.bp + f.routine.slots + n.src.Low
	i.restoreFrame(i.fp - 1)
	f.ip = n.src.IP + int(n.width)
	copy(i.stack[base:], results)
	i.sp = base + len(results)
	for _, w := range held {
		i.heap.Release(w)
	}
	return nil
}

// vacate releases what the frame running n holds beyond its results: the
// references of its slots and operands but the register keep, and its
// function. Each word is cleared before its release, so that a Close that
// panics leaves no count to drop twice.
func (i *Interpreter) vacate(f *frame, n *node, keep int) {
	i.record(n)
	r := i.regs
	drop := func(at uint16) {
		if w := r.get(at); w.IsRef() && w != types.BoxedNull {
			r.set(at, types.BoxedNull)
			i.heap.Dec(w.Ref())
		}
	}
	for _, s := range f.routine.refs {
		if s >= maxParams || f.kept&(1<<s) == 0 {
			drop(s)
		}
	}
	for _, at := range n.src.Release {
		if int(at) != keep {
			drop(at)
		}
	}
	if f.release {
		f.release = false
		i.heap.Dec(f.ref)
	}
}

// release drops the count of w, which n took or replaced, once its result
// stands: a Close that panics finds the frame after n.
func (i *Interpreter) release(n *node, w types.Boxed) {
	if !w.IsRef() || w == types.BoxedNull {
		return
	}
	// A count that stays above zero runs no host code.
	if i.heap.Count(w.Ref()) > 1 {
		i.heap.Dec(w.Ref())
		return
	}
	f := i.record(n)
	f.phase = releasing
	i.heap.Dec(w.Ref())
	f.phase = standing
}

// expose states the running register frame for host code: its offset, and the
// stack above it free. Stack code that runs for the frame has stated both.
func (i *Interpreter) expose() {
	if f := i.fr; f.routine != nil && f.phase != waiting {
		f.ip, i.sp = f.at.src.IP, f.bp+f.routine.size
	}
}

// boxTakes boxes the raw i64 words of the operands from base that stack code
// reads.
func (i *Interpreter) boxTakes(base int, takes []types.Kind) {
	for j, k := range takes {
		if k == types.KindI64 {
			i.stack[base+j] = i.boxRaw(i.stack[base+j])
		}
	}
}

// runExact runs the stack handler of n's instruction on the stack up to sp,
// the operands below it staying in registers, and resumes register code when
// the instruction returns to the frame.
func (i *Interpreter) runStack(n *node, sp int) *node {
	f, r := i.fr, i.registers
	f.phase, f.ip = waiting, n.src.IP
	i.sp = sp
	depth, lent := i.fp, len(r.lent)
	r.stackCode[f.addr][f.ip](i)
	i.reclaim(lent)
	// The handler may have run host code, also one that left the frame.
	if i.done != nil {
		select {
		case <-i.done:
			return i.stop(i.ctx.Err())
		default:
		}
	}
	switch {
	case i.fp > depth:
		// A callee runs above; its return resumes the frame.
		if f.routine != nil {
			f.code = f.routine.resume
		}
		return nil
	case i.fr != f || f.routine == nil:
		return nil
	}
	return i.resumeAt(n)
}

// afterHost continues at next once host code ran, unless the run was cancelled
// meanwhile: no further host call may follow.
func (i *Interpreter) afterHost(next *node) *node {
	if next == nil || i.done == nil {
		return next
	}
	select {
	case <-i.done:
		i.record(next).ip = next.src.IP
		return i.stop(i.ctx.Err())
	default:
		return next
	}
}

// stop ends the run at a safepoint without a panic, which no handler of the
// program may catch: dispatch returns err once the stack frame waits at park.
func (i *Interpreter) stop(err error) *node {
	i.restoreFrames()
	i.stopped, i.parked, i.fr.ip = err, i.fr.ip, park
	return nil
}

// record states that node n may fail or run host code now.
func (i *Interpreter) record(n *node) *frame {
	f := i.fr
	f.at = n
	return f
}

// restoreFrames makes every register frame from floor up a stack one, so that
// handler search, unwinding and suspension read them.
func (i *Interpreter) restoreFrames() {
	if i.registers == nil {
		return
	}
	for k := i.fp - 1; k >= i.floor; k-- {
		if i.frames[k].routine != nil {
			i.restoreFrame(k)
		}
	}
	i.reclaim(i.registers.base)
}

// resumeAt continues register code after n, whose results stack code left above
// the operands it kept.
func (i *Interpreter) resumeAt(n *node) *node {
	f := i.fr
	i.regs = i.frameWindow(f.bp)
	base := f.bp + f.routine.slots + n.src.Low
	gives, next := n.src.Gives, n.next
	if f.clause > 0 && n.src.Form.Op == register.OpResume {
		gives, next = n.x.gives[f.clause-1], n.x.table[f.clause-1]
		f.clause = 0
	}
	for j, k := range gives {
		if w := i.stack[base+j]; k != types.KindRef && w.Kind() != k && !i.holdsKind(w, k) {
			f.phase = waiting
			i.restoreFrame(i.fp - 1)
			return nil
		}
	}
	for j, k := range gives {
		if k == types.KindI64 {
			i.unboxSlot(base + j)
		}
	}
	f.phase = standing
	return next
}

// restoreFrame makes the register frame in slot k a stack one, and the frame
// below, when it runs register code, wait for it. It does not fail: register
// code already paid for these values, so their boxes may pass the heap limit.
func (i *Interpreter) restoreFrame(k int) {
	f := &i.frames[k]
	u, n := f.routine, f.at
	if k > 0 && i.frames[k-1].routine != nil {
		p := &i.frames[k-1]
		if p.phase == standing {
			p.ip = p.next()
		}
		p.phase, p.code = waiting, p.routine.resume
	}
	limit := i.heap.Limit()
	i.heap.SetLimit(0)
	defer i.heap.SetLimit(limit)

	waits := f.phase == waiting || k < i.fp-1
	state := u.code.Frame(int(n.index))
	stack := state.Stack
	switch {
	case waits:
		stack = stack[:n.src.Low]
	case f.phase == releasing:
		// The next node also has the operands pushed without a node, which
		// stack code has not reached: it holds as many as n leaves.
		row := instr.TypeOf(instr.Opcode(u.fn.Code[n.src.IP]))
		after := u.code.Frame(int(n.next.index)).Stack
		stack = after[:min(len(after), len(stack)-len(row.Pop)+len(row.Push))]
	}
	r := i.frameWindow(f.bp)
	base := f.bp + u.slots
	// Operands first: one may still be in a slot, which holds a raw word.
	for j, v := range stack {
		var w types.Boxed
		if v.Location == register.InConst {
			w = constant(v.Kind, v.Imm)
		} else {
			w = r.get(v.Reg)
		}
		kind, owned := types.KindRef, v.Owned
		if v.Kind == types.KindI64 {
			kind, owned = types.KindI64, true
		}
		i.stack[base+j] = i.operand(kind, uint64(w), owned)
	}
	for _, s := range u.raw {
		i.stack[f.bp+int(s)] = i.operand(types.KindI64, uint64(i.stack[f.bp+int(s)]), true)
	}
	for kept, s := f.kept, 0; kept != 0; kept, s = kept>>1, s+1 {
		if kept&1 != 0 {
			i.heap.Retain(i.stack[f.bp+s])
		}
	}

	// A register frame may hold no count of its callee; a stack one does.
	if !f.release && f.ref > 0 {
		i.heap.Inc(f.ref, 1)
		f.release = true
	}
	switch {
	case k < i.fp-1:
		f.ip = f.next()
	case !waits:
		f.ip, i.sp = n.src.IP, base+len(stack)
		if f.phase == standing {
			f.ip = state.IP
		}
	}
	f.routine, f.kept, f.phase, f.returns, f.code = nil, 0, standing, u.returns, i.code[f.addr]
}

// next is the offset past the instruction a register frame stands at.
func (f *frame) next() int {
	return f.at.src.IP + int(f.at.width)
}

// operand is the boxed word of a value of kind held as word, whose i64 is raw
// and whose reference the frame holds only when owned. Register frames and
// native ones turn into stack ones through it. It may pass the heap limit:
// the caller lifts it.
func (i *Interpreter) operand(kind types.Kind, word uint64, owned bool) types.Boxed {
	v := fromWord(i, kind, word)
	if !owned && kind == types.KindRef {
		i.heap.Retain(v)
	}
	return v
}

// lendRaw boxes the raw i64 word of a slot for a host call, which borrows the cell
// until it returns.
func (i *Interpreter) lendRaw(word types.Boxed) types.Boxed {
	v := i.boxRaw(word)
	if v.IsRef() {
		i.registers.lent = append(i.registers.lent, v)
	}
	return v
}

// boxRaw boxes the raw i64 word w for stack code. Register code already paid
// for the value, so its cell may pass the heap limit.
func (i *Interpreter) boxRaw(w types.Boxed) types.Boxed {
	if v := int64(w); types.IsBoxable(v) {
		return types.BoxI64(v)
	}
	limit := i.heap.Limit()
	i.heap.SetLimit(0)
	defer i.heap.SetLimit(limit)
	return i.boxI64(int64(w))
}

// reclaim releases the cells lent since mark. It is small enough to inline, as
// most calls lend none.
func (i *Interpreter) reclaim(mark int) {
	if len(i.registers.lent) > mark {
		i.repay(mark)
	}
}

func (i *Interpreter) repay(mark int) {
	r := i.registers
	for len(r.lent) > mark {
		v := r.lent[len(r.lent)-1]
		r.lent = r.lent[:len(r.lent)-1]
		i.heap.Release(v)
	}
}

// raw is the register word of w, a boxed word of kind, and whether w is one.
func (i *Interpreter) raw(w types.Boxed, kind types.Kind) (types.Boxed, bool) {
	switch {
	case kind != types.KindI64:
		return w, w.Kind() == kind
	case w.Kind() == types.KindI64:
		return types.Boxed(w.I64()), true
	case w.IsRef():
		v, ok := i.heap.At(w.Ref()).(types.I64)
		return types.Boxed(v), ok
	default:
		return 0, false
	}
}

// slotCount is the number of declared slots of the frame f: its params and
// locals.
func (i *Interpreter) slotCount(f *frame) int {
	if f.addr < 0 || f.addr >= len(i.zeros) {
		return 0
	}
	count := len(i.zeros[f.addr])
	if f.addr > 0 {
		if fn := i.function(f.addr); fn.Typ != nil {
			count += len(fn.Typ.Params)
		}
	}
	return count
}
