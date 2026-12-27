package interp

import (
	"github.com/siyul-park/minivm/instr"
	compiled "github.com/siyul-park/minivm/internal/threaded"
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
	// waiting is at the node, for exact code, which owns the stack from the
	// node's operands up. A frame below another waits whatever its phase says.
	waiting
)

// restoreFrames makes every register frame from floor up an exact one, so that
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
	i.reclaim(0)
}

// fail raises err at n, as the exact handler of its instruction would.
func (i *Interpreter) fail(n *node, err error) {
	i.record(n)
	panic(err)
}

// depart leaves register code at n: the frame becomes exact, and the exact
// handler of n's instruction runs it, raising what n could not do.
func (i *Interpreter) depart(n *node) *node {
	f := i.fr
	f.at, f.phase = n, standing
	i.restoreFrame(i.fp - 1)
	if exact := i.registers.exact[f.addr]; f.ip < len(exact) {
		exact[f.ip](i)
	}
	return nil
}

// stray leaves register code past n, whose operation gave a result of another
// kind than its form states: results replace the operands of the instruction
// on the exact stack.
func (i *Interpreter) stray(n *node, results ...types.Boxed) *node {
	f := i.fr
	var held []types.Boxed
	for _, at := range n.src.Release {
		held = append(held, i.regs.get(at))
	}
	f.at, f.phase = n, waiting
	base := f.bp + f.routine.slots + n.src.Low
	i.restoreFrame(i.fp - 1)
	f.ip = n.src.IP + instr.Instruction(i.function(f.addr).Code[n.src.IP:]).Width()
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

// record states that node n may fail or run host code now.
func (i *Interpreter) record(n *node) *frame {
	f := i.fr
	f.at = n
	return f
}

// expose states the running register frame for host code: its offset, and the
// stack above it free. Exact code that runs for the frame has stated both.
func (i *Interpreter) expose() {
	if f := i.fr; f.routine != nil && f.phase != waiting {
		f.ip, i.sp = f.at.src.IP, f.bp+f.routine.size
	}
}

// boxTakes boxes the raw i64 words of the operands from base that exact code
// reads.
func (i *Interpreter) boxTakes(base int, takes []types.Kind) {
	for j, k := range takes {
		if k == types.KindI64 {
			i.stack[base+j] = i.settle(i.stack[base+j])
		}
	}
}

// runExact runs the exact handler of n's instruction on the stack up to sp,
// the operands below it staying in registers, and resumes register code when
// the instruction returns to the frame.
func (i *Interpreter) runExact(n *node, sp int) *node {
	f, r := i.fr, i.registers
	f.phase, f.ip = waiting, n.src.IP
	i.sp = sp
	depth, lent := i.fp, len(r.lent)
	r.exact[f.addr][f.ip](i)
	i.reclaim(lent)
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

// resumeAt continues register code after n, whose results exact code left above
// the operands it kept.
func (i *Interpreter) resumeAt(n *node) *node {
	f := i.fr
	i.regs = i.frameWindow(f.bp)
	base := f.bp + f.routine.slots + n.src.Low
	for j, k := range n.src.Gives {
		if k != types.KindRef && !i.holdsKind(i.stack[base+j], k) {
			f.phase = waiting
			i.restoreFrame(i.fp - 1)
			return nil
		}
	}
	for j, k := range n.src.Gives {
		if k == types.KindI64 {
			i.unboxSlot(base + j)
		}
	}
	f.phase = standing
	return n.next
}

// restoreFrame makes the register frame in slot k an exact one, and the frame
// below, when it runs register code, wait for it. It does not fail: register
// code already paid for these values, so their boxes may pass the heap limit.
func (i *Interpreter) restoreFrame(k int) {
	f := &i.frames[k]
	u, n := f.routine, f.at
	if k > 0 && i.frames[k-1].routine != nil {
		p := &i.frames[k-1]
		p.phase, p.code = waiting, p.routine.resume
	}
	limit := i.heap.Limit()
	i.heap.SetLimit(0)
	defer i.heap.SetLimit(limit)

	waits := f.phase == waiting || k < i.fp-1
	index := int(n.index)
	if !waits && f.phase == releasing {
		index = int(n.next.index)
	}
	state := u.code.Frame(index)
	stack := state.Stack
	if waits {
		stack = stack[:n.src.Low]
	}
	r := i.frameWindow(f.bp)
	base := f.bp + u.slots
	// Operands first: one may still be in a slot, which holds a raw word.
	for j, v := range stack {
		var w types.Boxed
		if v.Location == compiled.InConst {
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

	// A register frame may hold no count of its callee; an exact one does.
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
	ip := f.at.src.IP
	return ip + instr.Instruction(f.routine.fn.Code[ip:]).Width()
}

// operand is the boxed word of a value of kind held as word, whose i64 is raw
// and whose reference the frame holds only when owned. Register frames and
// native ones turn into exact ones through it. It may pass the heap limit:
// the caller lifts it.
func (i *Interpreter) operand(kind types.Kind, word uint64, owned bool) types.Boxed {
	v := fromWord(i, kind, word)
	if !owned && kind == types.KindRef {
		i.heap.Retain(v)
	}
	return v
}

// lend boxes the raw i64 word of a slot for a host call, which borrows the cell
// until it returns.
func (i *Interpreter) lend(word types.Boxed) types.Boxed {
	v := i.settle(word)
	if v.IsRef() {
		i.registers.lent = append(i.registers.lent, v)
	}
	return v
}

// settle boxes the raw i64 word w for exact code. Register code already paid
// for the value, so its cell may pass the heap limit.
func (i *Interpreter) settle(w types.Boxed) types.Boxed {
	if v := int64(w); types.IsBoxable(v) {
		return types.BoxI64(v)
	}
	limit := i.heap.Limit()
	i.heap.SetLimit(0)
	defer i.heap.SetLimit(limit)
	return i.boxI64(int64(w))
}

// reclaim releases the cells lent since mark.
func (i *Interpreter) reclaim(mark int) {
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
