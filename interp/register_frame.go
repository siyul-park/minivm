package interp

import (
	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/register"
	"github.com/siyul-park/minivm/types"
)

// phase is the form of a frame: on the stack, or in registers and where it
// stands about its node at.
type phase uint8

const (
	// stacked is a frame of stack code: every word boxed and counted.
	stacked phase = iota
	// standing is before the node: nothing of it has happened.
	standing
	// releasing is after the node: its result stands, and it releases what it
	// took.
	releasing
	// waiting is at the node, for stack code, which owns the stack from the
	// node's operands up. A frame below another waits whatever its phase says.
	waiting
)

// charge takes the work w from the budget on the way to next. Once none is left
// the frame yields at next, if next starts a block, and dispatch refills it
// through the slot of that entry; the block leaves register code at once
// otherwise, and the next one that starts an entry yields.
func (i *Interpreter) charge(w int, next *node) *node {
	if i.left -= w; i.left > 0 {
		return next
	}
	// The block starts at or before the instruction of its first node.
	ip := next.ip
	for i.fr.fn.entries[ip] == nil {
		ip--
	}
	if e := i.fr.fn.entries[ip]; e.node == next {
		return i.reach(e, next)
	}
	return next
}

// trap raises err at n, as the stack handler of its instruction would.
func (i *Interpreter) trap(n *node, err error) {
	i.record(n)
	panic(err)
}

// deopt leaves register code at n: the frame becomes a stack one, and the stack
// handler of n's instruction runs it, raising what n could not do.
func (i *Interpreter) deopt(n *node) *node {
	f := i.fr
	f.at, f.phase = n, standing
	i.materialize(i.fp - 1)
	if f.ip < len(f.fn.code) {
		f.fn.handlers[tierStack][f.ip](i)
	}
	return nil
}

// skip leaves register code past n, whose operation gave a result of another
// kind than its form states: results replace the operands of the instruction
// on the stack, as stack code leaves them.
func (i *Interpreter) skip(n *node, results ...types.Boxed) *node {
	f := i.fr
	var held []types.Boxed
	for _, at := range n.src.Release {
		held = append(held, i.regs.get(at))
	}
	f.at, f.phase = n, waiting
	base := f.bp + f.fn.slots + n.src.Low
	i.materialize(i.fp - 1)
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
	for _, s := range f.fn.refs {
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
	if f := i.fr; f.phase != stacked && f.phase != waiting {
		f.ip, i.sp = f.at.src.IP, f.bp+f.fn.size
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

// bridge runs the stack handler of n's instruction on the stack up to sp, the
// operands below it staying in registers, and goes on in register code when the
// instruction returns to the frame.
func (i *Interpreter) bridge(n *node, sp int) *node {
	f, r := i.fr, i.registers
	f.phase, f.ip = waiting, n.src.IP
	i.sp = sp
	depth, lent := i.fp, len(r.lent)
	f.fn.handlers[tierStack][f.ip](i)
	i.reclaim(lent)
	// A callee may run above, whose return resumes the frame by its slot. A
	// handler that spent the share leaves the frame to dispatch.
	if i.fp > depth || i.fr != f || f.phase == stacked || f.ip&idle != 0 {
		return nil
	}
	return i.rejoin(n)
}

// record states that node n may fail or run host code now.
func (i *Interpreter) record(n *node) *frame {
	f := i.fr
	f.at = n
	return f
}

// materializeFrames makes every register frame from floor up a stack one, so
// that handler search, unwinding and suspension read them.
func (i *Interpreter) materializeFrames() {
	if i.registers == nil {
		return
	}
	for k := i.fp - 1; k >= i.floor; k-- {
		if i.frames[k].phase != stacked {
			i.materialize(k)
		}
	}
	i.reclaim(i.registers.base)
}

// rejoin goes on in register code after n, whose results stack code left above
// the operands it kept.
func (i *Interpreter) rejoin(n *node) *node {
	f := i.fr
	i.regs = i.frameWindow(f.bp)
	base := f.bp + f.fn.slots + n.src.Low
	gives, next := n.src.Gives, n.next
	if f.clause > 0 && n.src.Form.Op == register.OpResume {
		gives, next = n.x.gives[f.clause-1], n.x.table[f.clause-1]
		f.clause = 0
	}
	for j, k := range gives {
		if w := i.stack[base+j]; k != types.KindRef && w.Kind() != k && !i.holdsKind(w, k) {
			f.phase = waiting
			i.materialize(i.fp - 1)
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

// materialize makes the register frame in slot k a stack one, and the frame
// below, when it runs register code, wait for it. It does not fail: register
// code already paid for these values, so their boxes may pass the heap limit.
func (i *Interpreter) materialize(k int) {
	f := &i.frames[k]
	u, n := f.fn, f.at
	if k > 0 && i.frames[k-1].phase != stacked {
		i.frames[k-1].phase = waiting
	}
	limit := i.heap.Limit()
	i.heap.SetLimit(0)
	defer i.heap.SetLimit(limit)

	waits := f.phase == waiting || k < i.fp-1
	state := u.plan.Frame(n.src)
	stack := state.Stack
	switch {
	case waits:
		stack = stack[:n.src.Low]
	case f.phase == releasing:
		// The next node also has the operands pushed without a node, which
		// stack code has not reached: it holds as many as n leaves.
		row := instr.TypeOf(instr.Opcode(u.Code[n.src.IP]))
		after := u.plan.Frame(n.next.src).Stack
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
	if k == i.fp-1 && !waits {
		f.ip, i.sp = n.src.IP, base+len(stack)
		if f.phase == standing {
			f.ip = state.IP
		}
	}
	i.claim(f)
}

// give makes the running frame, yielded at the start of a block whose operands
// are of stack, a stack one that goes on at that start: every operand is in its
// position there, while materialize goes on at the node the block starts with.
func (i *Interpreter) give(stack []types.Kind) {
	if i.fp > 1 && i.frames[i.fp-2].phase != stacked {
		i.frames[i.fp-2].phase = waiting
	}
	limit := i.heap.Limit()
	i.heap.SetLimit(0)
	defer i.heap.SetLimit(limit)

	f := i.fr
	base := f.bp + f.fn.slots
	for j, k := range stack {
		if k == types.KindI64 {
			i.stack[base+j] = i.operand(k, uint64(i.stack[base+j]), true)
		}
	}
	i.sp = base + len(stack)
	i.claim(f)
}

// claim gives the register frame f what a stack one holds: its i64 slots boxed,
// and a count of each param it borrowed and of its callee.
func (i *Interpreter) claim(f *frame) {
	for _, s := range f.fn.wide {
		i.stack[f.bp+int(s)] = i.operand(types.KindI64, uint64(i.stack[f.bp+int(s)]), true)
	}
	for kept, s := f.kept, 0; kept != 0; kept, s = kept>>1, s+1 {
		if kept&1 != 0 {
			i.heap.Retain(i.stack[f.bp+s])
		}
	}
	if !f.release && f.ref > 0 {
		i.heap.Inc(f.ref, 1)
		f.release = true
	}
	f.kept, f.phase = 0, stacked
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
