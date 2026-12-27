package interp

import (
	"github.com/siyul-park/minivm/instr"
	compiled "github.com/siyul-park/minivm/internal/threaded"
	"github.com/siyul-park/minivm/types"
)

// Where a register frame stands, as frame.low: below lowNone it is releasing
// what an instruction whose result stands took, at lowNone it runs its nodes,
// and from 0 up it waits for exact code, which owns the stack from that depth.
const (
	lowAfter = -2
	lowNone  = -1
)

// restoreFrames makes every register frame from floor up an exact one, so that
// handler search, unwinding and suspension read them.
func (i *Interpreter) restoreFrames() {
	if i.registers == nil {
		return
	}
	for k := i.fp - 1; k >= i.floor; k-- {
		if f := &i.frames[k]; f.unit != nil {
			i.restoreFrame(f)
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
	f.at, f.low = n, lowNone
	i.park(f)
	i.restoreFrame(f)
	if exact := i.registers.exact[f.addr]; f.ip < len(exact) {
		exact[f.ip](i)
	}
	return nil
}

// stray leaves register code past n, whose operation gave a result of another
// kind than its form states: results replace the operands of the instruction
// on the exact stack.
func (i *Interpreter) stray(n *node, results ...types.Boxed) *node {
	f := i.record(n)
	var buf [4]types.Boxed
	held := i.hold(n, buf[:0])
	f.low = n.src.Low
	base := f.bp + f.unit.slots + n.src.Low
	code := i.function(f.addr).Code
	i.park(f)
	i.restoreFrame(f)
	f.ip = n.src.IP + instr.Instruction(code[n.src.IP:]).Width()
	copy(i.stack[base:], results)
	i.sp = base + len(results)
	for _, w := range held {
		i.heap.Release(w)
	}
	return nil
}

// park lets exact code return into the caller of f, when register code called
// it: the caller stays in register code and resumes there.
func (i *Interpreter) park(f *frame) {
	if f.direct {
		p := &i.frames[i.fp-2]
		p.code = p.unit.resume
	}
}

// hold appends the words n releases to buf. A result may take the register of
// one, so they are read first.
func (i *Interpreter) hold(n *node, buf []types.Boxed) []types.Boxed {
	for _, r := range n.free {
		buf = append(buf, i.regs.get(r))
	}
	return buf
}

// vacate releases what the frame running n holds beyond its results: the
// references of its slots and operands but the register keep, and its
// function. Each word is cleared before its release, so that a Close that
// panics leaves no count to drop twice.
func (i *Interpreter) vacate(f *frame, n *node, keep int) {
	i.record(n)
	r := i.regs
	for _, s := range f.unit.refs {
		if s < maxParams && f.kept&(1<<s) != 0 {
			continue
		}
		w := r.get(s)
		r.set(s, types.BoxedNull)
		i.heap.Release(w)
	}
	for _, at := range n.free {
		if int(at) == keep {
			continue
		}
		w := r.get(at)
		r.set(at, types.BoxedNull)
		i.heap.Release(w)
	}
	if f.release {
		f.release = false
		i.heap.Dec(f.ref)
	}
}

// free releases held, what n took, once its result stands: a Close that panics
// finds the frame after n.
func (i *Interpreter) free(n *node, held []types.Boxed) {
	// A count that stays above zero runs no host code: there is nothing to
	// record.
	if len(held) == 1 {
		if w := held[0]; w.Kind() != types.KindRef || i.heap.Count(w.Ref()) > 1 {
			i.heap.Release(w)
			return
		}
	}
	f := i.record(n)
	f.low = lowAfter
	for _, w := range held {
		i.heap.Release(w)
	}
	f.low = lowNone
}

// record states that node n may fail or run host code now: the frame is then
// the one before n, with the stack above it free.
func (i *Interpreter) record(n *node) *frame {
	f := i.fr
	f.at, f.low, f.ip = n, lowNone, n.src.IP
	i.sp = f.bp + f.unit.size
	return f
}

// boxTakes boxes the raw i64 words of the operands from base that exact code
// reads.
func (i *Interpreter) boxTakes(base int, takes []types.Kind) {
	limit := i.heap.Limit()
	i.heap.SetLimit(0)
	defer i.heap.SetLimit(limit)
	for j, k := range takes {
		if k == types.KindI64 {
			i.stack[base+j] = i.boxI64(int64(i.stack[base+j]))
		}
	}
}

// runExact runs the exact handler of n's instruction on the stack up to sp,
// the operands below it staying in registers, and resumes register code when
// the instruction returns to the frame.
func (i *Interpreter) runExact(n *node, sp int) *node {
	f, r := i.fr, i.registers
	f.low, f.ip = n.src.Low, n.src.IP
	i.sp = sp
	depth, lent := i.fp, len(r.lent)
	r.exact[f.addr][f.ip](i)
	i.reclaim(lent)
	switch {
	case i.fp > depth:
		// A callee runs above; its return resumes the frame.
		if f.unit != nil {
			f.code = f.unit.resume
		}
		return nil
	case i.fr != f || f.unit == nil:
		return nil
	}
	return i.resumeAt(n)
}

// resumeRegisters is the code of a register frame exact code returns to.
func (i *Interpreter) resumeRegisters() {
	i.execute(i.resumeAt(i.fr.at))
}

// resumeAt continues register code after n, whose results exact code left above
// the operands it kept.
func (i *Interpreter) resumeAt(n *node) *node {
	f := i.fr
	i.regs = i.frameWindow(f.bp)
	base := f.bp + f.unit.slots + n.src.Low
	for j, k := range n.src.Gives {
		if k != types.KindRef && !i.holdsKind(i.stack[base+j], k) {
			f.low = n.src.Low
			i.restoreFrame(f)
			return nil
		}
	}
	for j, k := range n.src.Gives {
		if k == types.KindI64 {
			i.unboxSlot(base + j)
		}
	}
	f.low = lowNone
	return n.next
}

// restoreFrame makes register frame f an exact one standing where f.at and f.low
// say: before the instruction, after it when its result stands, or below the
// operands exact code holds. It does not fail: register code already paid for
// these values, so their boxes may pass the heap limit.
func (i *Interpreter) restoreFrame(f *frame) {
	u, n, low := f.unit, f.at, f.low
	limit := i.heap.Limit()
	i.heap.SetLimit(0)
	defer i.heap.SetLimit(limit)

	index := n.index
	if low == lowAfter {
		index = n.next.index
	}
	state := u.code.Frame(index)
	stack := state.Stack
	if low >= 0 {
		stack = stack[:low]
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
		if v.Kind == types.KindI64 && !v.Boxed {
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

	if f.pinned {
		i.heap.Inc(f.ref, 1)
		f.release, f.pinned = true, false
	}
	f.unit, f.kept, f.direct, f.code = nil, 0, false, i.code[f.addr]
	if low < 0 {
		f.ip = state.IP
		if low == lowAfter {
			f.ip = n.src.IP
		}
		i.sp = base + len(stack)
	}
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
	limit := i.heap.Limit()
	i.heap.SetLimit(0)
	defer i.heap.SetLimit(limit)
	v := i.boxI64(int64(word))
	if v.Kind() == types.KindRef {
		i.registers.lent = append(i.registers.lent, v)
	}
	return v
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
	case w.Kind() == types.KindRef:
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
