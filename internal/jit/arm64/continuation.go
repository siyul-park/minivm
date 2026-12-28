package arm64

import (
	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

// suspension is a suspension on its way to a prompt.
type suspension struct {
	// prompt is the jit.Prompt, next where the record of its body's root ends,
	// handle the handle it holds, and cont that handle's continuation.
	prompt, next, handle, cont asm.VReg
	// loop looks at the next prompt out, and skip passes over the one that does
	// not deliver the tag. prepare has the interpreter ready the image of cont,
	// and resume is where native code goes on: it starts over.
	loop, skip, prepare, resume asm.Label
}

// image is a suspended continuation's image on its way back into frames.
type image struct {
	// cont is the continuation, size the slots of its image, depth its frames,
	// and code the rewind entry of the first.
	cont, size, depth, code asm.VReg
	// miss is taken, before any write a reader sees, for an image native code
	// does not rewind. nested checks the inner prompts of one that has any,
	// out of line, and goes on at checked.
	miss, nested, checked asm.Label
}

// nested walks the inner prompts of an image.
type nested struct {
	at, slot, left, frame asm.VReg
}

// Restore emits the stub through which Go resumes a suspended body: with the
// Go entry stub's loads, it restores the continuation the innermost jit.Prompt
// holds under the Context.Rewind values Go delivered at the frame base, as
// resume does, and calls the body through the rewind entry in the first record,
// past Enter's loads. It zeroes Context.Rewind first; an image it declines
// it leaves set and returns to Go before any write a reader sees.
func (m *Machine) Restore() asm.Label {
	label, decline := m.Label(), m.Label()
	m.Bind(label)
	count, handle := m.vreg(), m.vreg()
	m.pin()
	m.takeRewind(count, handle)
	i := m.guardImage(m.container(handle), m.fn.Address, decline)
	m.addSlots(target.X16, target.X16, count)
	m.shift(i)
	m.lift(count)
	m.splice(i, 0)
	end := m.Label()
	m.b(end)
	n := m.innermost(i)
	// Go pushed its prompt already.
	m.add(n.slot, n.slot, -int64(jit.SizeofPrompt))
	m.inner(i, n)
	m.Bind(end)
	m.b(m.call)
	m.Bind(decline)
	m.declined()
	return label
}

// suspend hands the operands to the innermost prompt that delivers the tag,
// writing the image Interpreter.suspend writes, scalar by scalar. At the body's
// root, the common case, the image's sizes are static; deeper, the activations
// between unwind through their callers' pads, and the prompts the search
// skipped become the image's inner prompts. A suspension native code does not
// write falls back before it changes anything a deopt reads.
func (m *Machine) suspend(op ssa.Operation) {
	c, ok := m.Suspend(op)
	if !ok {
		return
	}
	if c.Point == nil {
		m.b(c.Overflow)
		return
	}
	m.params(c)
	retry, deep, ready := m.Label(), m.Label(), m.Label()
	m.Bind(retry)
	s := m.search(c)
	m.bcmp(target.OpBNE, s.next, target.X27, deep)
	m.sole(ready)
	m.captureRoot(c, s, ready)

	m.Bind(ready)
	m.unready(c, s)

	m.Bind(deep)
	m.unwindTo(c, s)

	m.skip(c, s)
	m.Bind(s.resume)
	m.b(retry)
	m.Bind(c.Return)
	m.rewindSuspend(c)
}

// unready records that only this activation unwinds, and leaves for the
// interpreter to ready the image.
func (m *Machine) unready(c compile.Suspend, s suspension) {
	m.str(s.prompt, Ctx, jit.OffsetUnwind+jit.UnwindPrompt)
	m.stri(Ctx, jit.OffsetUnwind+jit.UnwindFrames, 1)
	m.str(target.XZR, Ctx, jit.OffsetUnwind+jit.UnwindPrompts)
	m.limit(c.Point.Base)
	m.b(s.prepare)
}

// skip passes over a prompt that does not deliver the tag, and falls back at
// one that takes it.
func (m *Machine) skip(c compile.Suspend, s suspension) {
	m.Bind(s.skip)
	m.testPrompt(s.prompt, jit.PromptTakes, c.Bit)
	m.bc(target.OpBNE, c.Fallback)
	m.b(s.loop)
}

// rewindSuspend emits, past the body, the rewind entry of the suspension when
// it has one: every value the code past Return reads.
func (m *Machine) rewindSuspend(c compile.Suspend) {
	if !c.Point.Rewinds {
		return
	}
	m.Later(func() {
		m.reload(c.Point)
		m.loads(c.Results, c.Point.Base)
		m.b(c.Return)
	})
}

// params falls back unless the values and the handle c delivers, which reach
// past the operands below the SUSPEND, fit below Context.Top: a call checks
// that only for the function's own slots. Then it boxes each wide param into
// its operand slot, before the suspension changes anything a refused box's
// deopt reads. A box of another kind is never refused, so it is made where it
// is stored.
func (m *Machine) params(c compile.Suspend) {
	base, n := c.Point.Base, len(c.Params)
	m.roomFor(max(base+n, n+1), c.Overflow)
	m.boxWide(c)
}

// roomFor branches to miss unless n slots fit below Context.Top.
func (m *Machine) roomFor(n int, miss asm.Label) {
	m.ldi(target.X16, uint64(8*n))
	m.Emit(target.ADD(target.X16, target.X25, target.X16))
	m.btop(miss)
}

// boxWide boxes each i64 param of c into its operand slot.
func (m *Machine) boxWide(c compile.Suspend) {
	var made []int
	for j, v := range c.Params {
		if m.Type(v) == ssa.TypeI64 {
			m.str(m.box(v, made...), target.X25, uintptr(8*(c.Point.Base+j)))
			made = append(made, c.Point.Base+j)
		}
	}
}

// search finds the innermost prompt that delivers the tag of c, and leaves the
// reference count of its handle in X17.
func (m *Machine) search(c compile.Suspend) suspension {
	s := suspension{prompt: m.vreg(), next: m.vreg(), handle: m.vreg(), loop: m.Label(), skip: m.Label()}
	m.ldr(s.prompt, Ctx, jit.OffsetPrompt)
	m.Bind(s.loop)
	m.add(s.prompt, s.prompt, -int64(jit.SizeofPrompt))
	m.testPrompt(s.prompt, jit.PromptTags, c.Bit)
	m.bc(target.OpBEQ, s.skip)
	m.ldr(s.next, s.prompt, jit.PromptNext)
	m.ldr(s.handle, s.prompt, jit.PromptCont)
	m.count(s.handle, c.Fallback)
	s.cont = m.container(s.handle)
	s.prepare, s.resume = m.Prepare(s.handle)
	return s
}

// testPrompt sets the flags for bit in the tag set at field of prompt.
func (m *Machine) testPrompt(prompt asm.VReg, field uintptr, bit int) {
	m.ldr(target.X16, prompt, field)
	m.Emit(target.TSTI(target.X16, 1<<bit))
}

// captureRoot writes the whole image at the body's root, whose frame is its
// only one, and returns to the resumer with the params and the handle at the
// frame base, zeroing the slots above them up to the params' old end. An image
// without room for it is not ready.
func (m *Machine) captureRoot(c compile.Suspend, s suspension, ready asm.Label) {
	size := c.Point.Base
	frame := m.roomAtRoot(s, size, ready)
	m.flush(c.Point)
	m.copyStack(s.cont, size)
	m.placeRoot(c, s.cont, frame)
	m.handOver(c, s)
	m.toEnd()
}

// roomAtRoot is the root frame of the image of s, not ready unless the image
// has that frame, running this function, and room for size slots.
func (m *Machine) roomAtRoot(s suspension, size int, ready asm.Label) asm.VReg {
	m.ldr(target.X16, s.cont, m.layout.Frames+jit.OffsetSliceCap)
	m.cbz(target.X16, ready)
	frame := m.vreg()
	m.ldr(frame, s.cont, m.layout.Frames)
	m.owned(frame, ready)
	m.ldr(target.X16, s.cont, m.layout.Stack+jit.OffsetSliceCap)
	m.ldi(target.X17, uint64(size))
	m.bcmp(target.OpBCC, target.X16, target.X17, ready)
	return frame
}

// copyStack copies the size slots at the frame base into the image of cont.
func (m *Machine) copyStack(cont asm.VReg, size int) {
	data := m.vreg()
	m.ldr(data, cont, m.layout.Stack)
	for j := range size {
		m.ldr(target.X16, target.X25, uintptr(8*j))
		m.str(target.X16, data, uintptr(8*j))
	}
	m.stri(cont, m.layout.Stack+jit.OffsetSliceLen, uint64(size))
}

// placeRoot writes the image's one frame, and marks the continuation cont
// suspended with the tag of c.
func (m *Machine) placeRoot(c compile.Suspend, cont, frame asm.VReg) {
	m.stri(frame, m.layout.Frame.IP, uint64(c.Point.IP))
	m.stri(frame, m.layout.Frame.BP, 0)
	m.stri(cont, m.layout.Frames+jit.OffsetSliceLen, 1)
	m.tagMark(cont, c.Bit)
	m.mark(frame, c.Point)
	m.anchor(target.X16, frame)
	m.setState(cont, m.layout.Suspended)
}

// tagMark records in cont the tag of bit bit it suspends with.
func (m *Machine) tagMark(cont asm.VReg, bit int) {
	m.stri(cont, m.layout.Mark, uint64(bit)+1)
}

// handOver stores the params and the handle at the frame base, where the
// resumer's clause reads them.
func (m *Machine) handOver(c compile.Suspend, s suspension) {
	size, n := c.Point.Base, len(c.Params)
	for j, v := range c.Params {
		word := asm.Reg(target.X16)
		if m.Type(v) == ssa.TypeI64 {
			m.ldr(target.X16, target.X25, uintptr(8*(size+j)))
		} else {
			word = m.box(v)
		}
		m.str(word, target.X25, uintptr(8*j))
	}
	m.str(s.handle, target.X25, uintptr(8*n))
	m.clearSlots(n+1, size+n)
}

// clearSlots zeroes the slots from from to to of this activation.
func (m *Machine) clearSlots(from, to int) {
	for j := from; j < to; j++ {
		m.str(target.XZR, target.X25, uintptr(8*j))
	}
}

// takeRewind loads the number of values Go delivered, zeroing Context.Rewind,
// and the handle of the innermost jit.Prompt.
func (m *Machine) takeRewind(count, handle asm.VReg) {
	m.ldr(count, Ctx, jit.OffsetRewind)
	m.str(target.XZR, Ctx, jit.OffsetRewind)
	m.add(count, count, -1)
	m.topPrompt(target.X16)
	m.ldr(handle, target.X16, jit.PromptCont)
}

// lift moves the count values Go delivered up to the base in X16, past
// themselves when the image is smaller: the last first.
func (m *Machine) lift(count asm.VReg) {
	value := m.vreg()
	move, moved := m.Label(), m.Label()
	m.Bind(move)
	m.cbz(count, moved)
	m.Emit(
		target.SUBI(count, count, 1),
		target.LSLI(target.X17, count, 3),
		target.ADD(value, target.X25, target.X17),
	)
	m.ldr(value, value, 0)
	m.Emit(target.ADD(target.X17, target.X16, target.X17))
	m.str(value, target.X17, 0)
	m.b(move)
	m.Bind(moved)
}

// declined returns to Go with Context.Rewind set.
func (m *Machine) declined() {
	m.stri(Ctx, jit.OffsetRewind, 1)
	m.ret()
}

// resume resumes a continuation. Native code does it when it knows the function
// of the continuation's body: the callee frame then starts with the arguments
// of a fresh one, or with the image of a suspended one under the values it is
// resumed with.
func (m *Machine) resume(op ssa.Operation) {
	c, ok := m.Resume(op)
	if !ok || !m.fits(c.Call) {
		return
	}
	if op.Shape.Function == 0 {
		m.pass(c.Call)
		m.b(c.Stub)
		m.joinAll(c)
		return
	}
	safepoint, resume := m.Safepoint()
	m.pass(c.Call)
	m.room(c.Call, safepoint, resume)
	code := m.start(c)
	if prompts(c) {
		m.pushPrompt(c)
	}
	m.enter(c.Call, code)
	m.finish(c)
	m.unwindingBody(c)
}

// start deopts unless the target of c is a guest continuation over c.Callee,
// fresh or, when c delivers tags, suspended, and returns the code the call
// enters. A fresh one is marked running, and its reference to the callee moves
// to the callee frame, as Interpreter.start does; a suspended one is restored.
func (m *Machine) start(c compile.Resume) asm.VReg {
	deopt := m.Deopt(jit.ClassDeopt)
	slot := m.heap(m.Reg(c.Target))
	m.bnitab(slot, m.layout.Itab, deopt)
	cont := m.data(slot)
	m.guest(cont, deopt)
	if c.Tags == 0 {
		m.bc(target.OpBNE, deopt)
		code := m.body(c, cont, deopt)
		m.run(cont)
		return code
	}
	fresh, run := m.Label(), m.Label()
	m.bc(target.OpBEQ, fresh)
	m.bcmpi(target.OpBNE, target.X16, uint16(m.layout.Suspended), deopt)
	code := m.restore(c, cont)
	m.b(run)
	m.Bind(fresh)
	m.mov(code, m.body(c, cont, deopt))
	m.run(cont)
	m.Bind(run)
	return code
}

// guest deopts a continuation over a host body, and sets the flags for its
// state compared with fresh.
func (m *Machine) guest(cont asm.VReg, deopt asm.Label) {
	m.ldr(target.X16, cont, m.layout.Fn)
	m.cbnz(target.X16, deopt)
	m.ldState(cont)
	m.Emit(target.CMPI(target.X16, uint16(m.layout.Fresh)))
}

// body returns the entry of c.Callee, which the fresh continuation cont must
// hold.
func (m *Machine) body(c compile.Resume, cont asm.VReg, deopt asm.Label) asm.VReg {
	m.ldr(target.X16, cont, m.layout.Held)
	m.bnei(uint64(c.Callee), deopt)
	return m.native(c.Call)
}

// run marks the fresh continuation cont running: the callee frame takes the
// reference it held.
func (m *Machine) run(cont asm.VReg) {
	m.setState(cont, m.layout.Running)
	m.str(target.XZR, cont, m.layout.Held)
}

// pushPrompt pushes the jit.Prompt of c over the callee's record-to-be.
func (m *Machine) pushPrompt(c compile.Resume) {
	m.ldr(target.X16, Ctx, jit.OffsetPrompt)
	m.Emit(target.ADDI(target.X17, target.X27, uint16(jit.SizeofRecord)))
	m.str(target.X17, target.X16, jit.PromptNext)
	m.str(m.Reg(c.Target), target.X16, jit.PromptCont)
	m.tags(target.X16, c)
	m.add(target.X16, target.X16, int64(jit.SizeofPrompt))
	m.str(target.X16, Ctx, jit.OffsetPrompt)
}

// tags writes the tags c delivers and takes to the jit.Prompt at prompt.
func (m *Machine) tags(prompt asm.Reg, c compile.Resume) {
	m.ldi(target.X17, c.Tags)
	takes := asm.Reg(target.X17)
	if c.Takes != c.Tags {
		takes = m.vreg()
		m.ldi(takes, c.Takes)
	}
	m.Emit(target.STP(target.X17, takes, prompt, int16(jit.PromptTags)))
}

// finish ends c once the callee returned or, when c delivers tags, suspended to
// its prompt, which it pops. Unlike Interpreter.finish it also takes a
// suspension. The interpreter resumes at Join, with every result
// in the slots of the callee frame.
func (m *Machine) finish(c compile.Resume) {
	if prompts(c) {
		m.dropPrompt()
	}
	if c.Tags != 0 {
		m.deliver(c)
		return
	}
	m.consume(c)
	if len(c.Registers) == 0 {
		m.join(c.Call)
		return
	}
	merge := m.Label()
	m.takes(c.Call)
	m.b(merge)
	m.join(c.Call)
	m.Bind(merge)
}

// dropPrompt pops the innermost jit.Prompt, leaving its address in X16.
func (m *Machine) dropPrompt() {
	m.topPrompt(target.X16)
	m.str(target.X16, Ctx, jit.OffsetPrompt)
}

// topPrompt loads into dst the address of the innermost jit.Prompt.
func (m *Machine) topPrompt(dst asm.Reg) {
	m.ldr(dst, Ctx, jit.OffsetPrompt)
	m.add(dst, dst, -int64(jit.SizeofPrompt))
}

// deliver sets the results and the selector of c, whose popped prompt is at
// X16, where Interpreter.deliver moves the resumer to a clause and takes no
// return: a return consumes the continuation, a suspension hands over the values
// of one clause, and either leaves the values of every path not taken zero. A
// suspension of a shared handle left a new one in the prompt (engine.prepare),
// so the target is what the prompt holds.
func (m *Machine) deliver(c compile.Resume) {
	suspended, merge := m.Label(), m.Label()
	m.ldr(m.Reg(c.Target), target.X16, jit.PromptCont)
	cont := m.container(m.Reg(c.Target))
	m.ldState(cont)
	m.bcmpi(target.OpBEQ, target.X16, uint16(m.layout.Suspended), suspended)
	m.deliverReturn(c)
	m.b(merge)

	m.joinAll(c)
	m.b(merge)

	m.Bind(suspended)
	m.deliverClauses(c, cont, merge)
	m.Bind(merge)
}

// deliverReturn consumes the continuation of c and sets its results, the
// clauses' values zero.
func (m *Machine) deliverReturn(c compile.Resume) {
	m.consume(c)
	if len(c.Registers) == 0 {
		m.loads(c.Results, c.Base)
	} else {
		m.takes(c.Call)
	}
	for _, cl := range c.Clauses {
		m.zero(cl.Values)
	}
	m.Const(m.Reg(c.Selector), uint64(len(c.Clauses)))
}

// deliverClauses sets the values of the clause of the tag cont suspended with,
// the results and every other clause's zero, and branches to merge.
func (m *Machine) deliverClauses(c compile.Resume, cont asm.VReg, merge asm.Label) {
	for i, cl := range c.Clauses {
		next := m.Label()
		if i < len(c.Clauses)-1 {
			m.ldr(target.X16, cont, m.layout.Mark)
			m.bnei(uint64(cl.Bit)+1, next)
		}
		m.zero(c.Results)
		for j, other := range c.Clauses {
			if j != i {
				m.zero(other.Values)
			}
		}
		m.loads(cl.Values, c.Base)
		m.Const(m.Reg(c.Selector), uint64(i))
		m.b(merge)
		m.Bind(next)
	}
}

// consume ends the continuation of c, whose body returned: it releases the
// callee frame's reference to the callee, as Interpreter.leave does, and an
// owned handle, as Interpreter.finish does.
func (m *Machine) consume(c compile.Resume) {
	callee := m.vreg()
	m.Const(callee, uint64(types.BoxRef(c.Callee)))
	m.release(callee)
	m.setState(m.container(m.Reg(c.Target)), m.layout.Consumed)
	if c.Owned {
		m.release(m.Reg(c.Target))
	}
}

// joinAll is join for a RESUME, whose clauses' values the interpreter leaves
// where the results are.
func (m *Machine) joinAll(c compile.Resume) {
	m.join(c.Call)
	for _, cl := range c.Clauses {
		m.loads(cl.Values, c.Base)
	}
}

func (m *Machine) zero(vs []ssa.Value) {
	for _, v := range vs {
		m.Const(m.Reg(v), 0)
	}
}

// restore copies the image of the suspended continuation cont in under the
// values c resumes it with, marks it running, and returns the rewind entry of
// its first frame.
func (m *Machine) restore(c compile.Resume, cont asm.VReg) asm.VReg {
	i := m.guardImage(cont, c.Callee, c.Stub)
	m.add(target.X16, target.X16, int64(8*(c.Base+len(c.Args))))
	m.shift(i)
	m.moveUp(c.Base, len(c.Args))
	m.splice(i, c.Base)
	end := m.Label()
	m.b(end)
	m.inner(i, m.innermost(i))
	m.Bind(end)
	return i.code
}

// guardImage checks the image of cont and leaves the end of its slots, copied to
// this frame's base, in X16. It has frames, the first of which runs callee
// through callee's own reference, which every image's root frame owns and
// consume releases (a frame whose reference is a function runs that function).
// Each frame's resume point has a rewind entry (Context.Resumes), which guardImage
// writes to the frame's record-to-be, past the one Context.Next names. And the
// records fit below Context.Edge; the call checked room for one already.
func (m *Machine) guardImage(cont asm.VReg, callee int, miss asm.Label) image {
	i := image{cont: cont, miss: miss, nested: m.Label(), checked: m.Label()}
	frames, depth, record, table, code, size := m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg()
	i.depth, i.code, i.size = depth, code, size
	m.fitRecords(i)
	m.checkInner(i)
	m.ldr(frames, cont, m.layout.Frames)
	m.ldr(target.X16, frames, m.layout.Frame.Ref)
	m.bnei(uint64(callee), miss)
	m.entries(i, frames, record, table)
	m.ldr(code, target.X27, jit.RecordEntry)
	m.cbz(code, miss)
	m.ldr(size, cont, m.layout.Stack+jit.OffsetSliceLen)
	m.addSlots(target.X16, target.X25, size)
	return i
}

// fitRecords misses unless image i has frames and its records fit below
// Context.Edge.
func (m *Machine) fitRecords(i image) {
	roomy := m.Label()
	m.ldr(i.depth, i.cont, m.layout.Frames+jit.OffsetSliceLen)
	m.cbz(i.depth, i.miss)
	m.bcmpi(target.OpBEQ, i.depth, 1, roomy)
	m.Emit(target.LSLI(target.X16, i.depth, log2(jit.SizeofRecord)), target.ADD(target.X16, target.X27, target.X16))
	m.ldr(target.X17, Ctx, jit.OffsetEdge)
	m.bcmp(target.OpBHI, target.X16, target.X17, i.miss)
	m.Bind(roomy)
}

// checkInner goes to the check of image i's inner prompts when it has any,
// out of line.
func (m *Machine) checkInner(i image) {
	m.ldr(target.X16, i.cont, m.layout.Prompts+jit.OffsetSliceLen)
	m.cbnz(target.X16, i.nested)
	m.Bind(i.checked)
}

// entries writes the rewind entry of each frame of image i to its record at
// record, and misses a frame that has none or bears another mark.
func (m *Machine) entries(i image, frames, record, table asm.VReg) {
	depth, code := i.depth, i.code
	frame := m.Label()
	m.mov(record, target.X27)
	m.ldr(table, Ctx, jit.OffsetResumes)
	m.Bind(frame)
	m.lookupEntry(frames, table, code, i.miss)
	m.named(code)
	m.ldr(target.W17, frames, m.layout.Frame.Mark)
	m.bcmp(target.OpBNE, target.W16, target.W17, i.miss)
	m.str(code, record, jit.RecordEntry)
	m.Emit(
		target.ADDI(record, record, uint16(jit.SizeofRecord)),
		target.ADDI(frames, frames, uint16(m.layout.Frame.Size)),
		target.SUBSI(depth, depth, 1),
	)
	m.bc(target.OpBNE, frame)
}

// lookupEntry loads into code the rewind entry in the slot of the mark of
// frames, and misses when the slot holds none.
func (m *Machine) lookupEntry(frames, table, code asm.VReg, miss asm.Label) {
	m.ldr(target.W17, frames, m.layout.Frame.Mark)
	m.Emit(
		target.ANDI(target.X16, target.X17, jit.Rewinds-1),
		target.LSLI(target.X16, target.X16, 3),
		target.ADD(target.X16, table, target.X16),
	)
	m.ldr(code, target.X16, 0)
	m.cbz(code, miss)
}

// named loads into W16 the mark the rewind entry at code names, whose two
// MARKs carry its halves, the low one first.
func (m *Machine) named(code asm.VReg) {
	m.ldr(target.X16, code, 0)
	m.Emit(
		target.LSRI(target.X17, target.X16, 37), target.ANDI(target.X17, target.X17, 0xFFFF),
		target.LSRI(target.X16, target.X16, 5), target.ANDI(target.X16, target.X16, 0xFFFF),
		target.LSLI(target.X17, target.X17, 16), target.ORR(target.X16, target.X16, target.X17),
	)
}

// shift misses unless X16, where the slots of image i and the values under it
// end, is below Context.Top. It leaves in X16 this frame's base moved up by the
// image's size: a value moves from its offset from X25 to the same one from X16.
func (m *Machine) shift(i image) {
	m.btop(i.miss)
	m.addSlots(target.X16, target.X25, i.size)
}

// addSlots sets dst to the address n slots past base, leaving their size in X17.
func (m *Machine) addSlots(dst, base asm.Reg, n asm.VReg) {
	m.Emit(target.LSLI(target.X17, n, 3), target.ADD(dst, base, target.X17))
}

// splice copies the slots of image i to base and marks its continuation
// running, with no image. Unlike Interpreter.splice it moves no frame or
// prompt: the rewind entries build those.
func (m *Machine) splice(i image, base int) {
	data := m.vreg()
	m.ldr(data, i.cont, m.layout.Stack)
	m.add(target.X16, target.X25, int64(8*base))
	m.copySlots(data, i.size)
	m.str(target.XZR, i.cont, m.layout.Stack+jit.OffsetSliceLen)
	m.str(target.XZR, i.cont, m.layout.Frames+jit.OffsetSliceLen)
	m.str(target.XZR, i.cont, m.layout.Prompts+jit.OffsetSliceLen)
	m.setState(i.cont, m.layout.Running)
}

// copySlots copies n words from data to X16.
func (m *Machine) copySlots(data, n asm.VReg) {
	loop, done := m.Label(), m.Label()
	m.Bind(loop)
	m.cbz(n, done)
	m.ldr(target.X17, data, 0)
	m.str(target.X17, target.X16, 0)
	m.Emit(target.ADDI(data, data, 8), target.ADDI(target.X16, target.X16, 8), target.SUBI(n, n, 1))
	m.b(loop)
	m.Bind(done)
}

// moveUp moves the n values at slot base from their offsets from X25 to the
// same ones from X16, the last first.
func (m *Machine) moveUp(base, n int) {
	for j := n - 1; j >= 0; j-- {
		at := uintptr(8 * (base + j))
		m.ldr(target.X17, target.X25, at)
		m.str(target.X17, target.X16, at)
	}
}

// innermost starts the check of image i's inner prompts, X16 of them: fewer
// than its frames, as a live prompt's body holds a record, which keeps every
// jit.Prompt they become inside Context.Prompts. slot is where a resumer that
// has not pushed its own prompt pushes it.
func (m *Machine) innermost(i image) nested {
	m.Bind(i.nested)
	n := nested{at: m.vreg(), slot: m.vreg(), left: m.vreg(), frame: m.vreg()}
	m.bcmp(target.OpBCS, target.X16, i.depth, i.miss)
	m.mov(n.left, target.X16)
	m.ldr(n.at, i.cont, m.layout.Prompts)
	m.ldr(n.slot, Ctx, jit.OffsetPrompt)
	return n
}

// inner checks each inner prompt n walks: its frame, the root of its body, lies
// above the first and runs the function it owns a reference to, the Callee of
// the first rewind entry (Context.Resumes) keyed by its resumer's ip. It leaves
// each prompt's handle in the jit.Prompt past slot it becomes, which the
// resumer's rewind entry pushes.
func (m *Machine) inner(i image, n nested) {
	loop := m.Label()
	m.Bind(loop)
	m.add(n.slot, n.slot, int64(jit.SizeofPrompt))
	m.rootedFrame(i, n)
	m.ldr(target.X16, n.at, m.layout.Prompt.Cont)
	m.orTag(target.X16, types.KindRef)
	m.str(target.X16, n.slot, jit.PromptCont)
	m.Emit(target.ADDI(n.at, n.at, uint16(m.layout.Prompt.Size)), target.SUBSI(n.left, n.left, 1))
	m.bc(target.OpBNE, loop)
	m.b(i.checked)
}

// rootedFrame misses unless the frame of the inner prompt at n.at lies above
// the first frame of image i and runs through the reference it owns.
func (m *Machine) rootedFrame(i image, n nested) {
	m.ldr(n.frame, n.at, m.layout.Prompt.FP)
	m.cbz(n.frame, i.miss)
	m.bcmp(target.OpBCS, n.frame, i.depth, i.miss)
	m.ldi(target.X16, uint64(m.layout.Frame.Size))
	m.Emit(target.MUL(n.frame, n.frame, target.X16))
	m.ldr(target.X16, i.cont, m.layout.Frames)
	m.Emit(target.ADD(n.frame, n.frame, target.X16))
	m.ldr(target.X16, n.frame, m.layout.Frame.Addr)
	m.ldr(target.X17, n.frame, m.layout.Frame.Ref)
	m.bcmp(target.OpBNE, target.X16, target.X17, i.miss)
	m.Emit(target.LDRB(target.X17, n.frame, int16(m.layout.Frame.Release)))
	m.cbz(target.X17, i.miss)
}

// prompts reports whether c runs under a prompt native code pushes: its body
// may suspend to it.
func prompts(c compile.Resume) bool {
	return c.Tags != 0 || c.Point != nil
}
