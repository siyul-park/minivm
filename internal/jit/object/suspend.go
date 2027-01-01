package object

import (
	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/ssa"
)

// suspension is a suspension on its way to a prompt.
type suspension struct {
	// prompt is the jit.Prompt, next where the record of its body's root ends,
	// and handle the handle it holds.
	prompt, next, handle asm.VReg
	// loop looks at the next prompt out, and skip passes over the one that does
	// not deliver the tag. prepare has the interpreter ready the image, and
	// resume is where native code goes on: it starts over.
	loop, skip, prepare, resume asm.Label
}

// unwound is a pad's way to the image: the record end of the body's root, the
// continuation, and this activation's index and frame in its image. The
// interpreter readies the image by prepare, and check starts over at resume.
type unwound struct {
	next, cont, depth, frame asm.VReg
	prepare, resume, check   asm.Label
}

// Unwinding emits the out-of-line code of a call a suspension may unwind
// through: the pad it enters the activation by, and the entry a resumption does.
func (l *Lowering) Unwinding(c compile.Call) {
	if c.Point == nil {
		return
	}
	l.Later(func() {
		u := l.pad(c)
		l.place(u.frame, l.bodyBase(u.next), c.Point)
		l.unwindOn(c, u)
		if c.Point.Rewinds {
			l.reload(c.Point)
			l.unlend(c)
			l.Reenter(c)
		}
	})
}

// Epilogue emits the blocks a suspension branched to, which precede the
// function's own epilogue.
func (l *Lowering) Epilogue() {
	if l.unwind != 0 {
		l.Bind(l.unwind)
		l.Unwind()
	}
	if l.completion != 0 {
		l.complete()
	}
}

// suspend hands the operands to the innermost prompt that delivers the tag,
// writing the image Interpreter.suspend writes, scalar by scalar. At the body's
// root, the common case, the image's sizes are static; deeper, the activations
// between unwind through their callers' pads, and the prompts the search
// skipped become the image's inner prompts. A suspension native code does not
// write falls back before it changes anything a deopt reads.
func (l *Lowering) suspend(op ssa.Operation) {
	c, ok := l.Suspend(op)
	if !ok {
		return
	}
	if c.Point == nil {
		l.Jump(c.Overflow)
		return
	}
	l.params(c)
	retry, deep, ready := l.Label(), l.Label(), l.Label()
	l.Bind(retry)
	s := l.search(c)
	l.JumpIf(ssa.CondNE, s.next, l.Next(), deep)
	l.Sole(s.handle, c.Fallback, ready)
	l.captureRoot(c, s, ready)

	l.Bind(ready)
	l.unready(c, s)

	l.Bind(deep)
	l.unwindTo(c, s)

	// A prompt that does not deliver the tag is passed over, and one that takes
	// it falls back.
	l.Bind(s.skip)
	l.JumpBits(ssa.CondNE, l.load(s.prompt, jit.PromptTakes), 1<<c.Bit, c.Fallback)
	l.Jump(s.loop)
	l.Bind(s.resume)
	l.Jump(retry)
	l.Bind(c.Return)
	l.rewindSuspend(c)
}

// params falls back unless the values and the handle c delivers, which reach
// past the operands below the SUSPEND, fit below Context.Top: a call checks
// that only for the function's own slots. Then it boxes each wide param into
// its operand slot, before the suspension changes anything a refused box's
// deopt reads. A box of another kind is never refused, so it is made where it
// is stored.
func (l *Lowering) params(c compile.Suspend) {
	base, n, end := c.Point.Base, len(c.Params), l.word()
	l.Locate(end, l.Frame(max(base+n, n+1)))
	l.below(end, c.Overflow)
	var made []int
	for j, v := range c.Params {
		if l.Type(v) == ssa.TypeI64 {
			l.Store(l.Frame(base+j), l.Boxed(v, made...))
			made = append(made, base+j)
		}
	}
}

// search finds the innermost prompt that delivers the tag of c.
func (l *Lowering) search(c compile.Suspend) suspension {
	s := suspension{prompt: l.context(jit.OffsetPrompt), loop: l.Label(), skip: l.Label()}
	l.Bind(s.loop)
	l.Sub(s.prompt, s.prompt, asm.Imm(jit.SizeofPrompt))
	l.JumpBits(ssa.CondEQ, l.load(s.prompt, jit.PromptTags), 1<<c.Bit, s.skip)
	s.next, s.handle = l.load(s.prompt, jit.PromptNext), l.load(s.prompt, jit.PromptCont)
	s.prepare, s.resume = l.Prepare(s.handle)
	return s
}

// captureRoot writes the whole image at the body's root, whose frame is its
// only one, and returns to the resumer with the params and the handle at the
// frame base, zeroing the slots above them up to the params' old end. An image
// without that frame, running this function, or without room is not ready.
func (l *Lowering) captureRoot(c compile.Suspend, s suspension, ready asm.Label) {
	layout, size := l.fn.Continuation, c.Point.Base
	cont := l.Container(s.handle)
	l.JumpIf(ssa.CondEQ, l.load(cont, layout.Frames+jit.OffsetSliceCap), asm.Imm(0), ready)
	frame := l.load(cont, layout.Frames)
	l.owned(frame, ready)
	l.JumpIf(ssa.CondULT, l.load(cont, layout.Stack+jit.OffsetSliceCap), asm.Imm(size), ready)

	l.flush(c.Point)
	data := l.load(cont, layout.Stack)
	for j := range size {
		word := l.word()
		l.Load(word, l.Frame(j))
		l.Store(At(data, uintptr(8*j)), word)
	}
	l.Store(At(cont, layout.Stack+jit.OffsetSliceLen), asm.Imm(size))
	l.placeRoot(c, cont, frame)
	l.handOver(c, s)
	l.Finish()
}

// placeRoot writes the image's one frame, and marks the continuation cont
// suspended with the tag of c.
func (l *Lowering) placeRoot(c compile.Suspend, cont, frame asm.VReg) {
	layout := l.fn.Continuation
	l.Store(At(frame, layout.Frame.IP), asm.Imm(c.Point.IP))
	l.Store(At(frame, layout.Frame.BP), asm.Imm(0))
	l.Store(At(cont, layout.Frames+jit.OffsetSliceLen), asm.Imm(1))
	l.tagMark(cont, c.Bit)
	l.mark(frame, c.Point)
	l.setRelease(frame, 0, true)
	l.setState(cont, layout.Suspended)
}

// handOver stores the params and the handle at the frame base, where the
// resumer's clause reads them.
func (l *Lowering) handOver(c compile.Suspend, s suspension) {
	size, n := c.Point.Base, len(c.Params)
	for j, v := range c.Params {
		word := l.word()
		if l.Type(v) == ssa.TypeI64 {
			l.Load(word, l.Frame(size+j))
		} else {
			word = l.Boxed(v)
		}
		l.Store(l.Frame(j), word)
	}
	l.Store(l.Frame(n), s.handle)
	for j := n + 1; j < size+n; j++ {
		l.Store(l.Frame(j), asm.Imm(0))
	}
}

// unready records that only this activation unwinds, and leaves for the
// interpreter to ready the image.
func (l *Lowering) unready(c compile.Suspend, s suspension) {
	l.Store(l.unwinds(jit.UnwindPrompt), s.prompt)
	l.Store(l.unwinds(jit.UnwindFrames), asm.Imm(1))
	l.Store(l.unwinds(jit.UnwindPrompts), asm.Imm(0))
	l.limit(c.Point.Base)
	l.Jump(s.prepare)
}

// unwindTo writes this activation's frame of the image and leaves for its
// caller's pad, up to the root of the body s.prompt runs. Every activation up to
// it must have a pad, else the suspension falls back.
func (l *Lowering) unwindTo(c compile.Suspend, s suspension) {
	l.skippedPrompts(c, s)
	l.pads(s.next, c.Fallback)
	j, frames := l.depth(s.next), l.word()
	// The image's frames are one past this activation's j.
	l.Add(frames, j, asm.Imm(1))
	l.Store(l.unwinds(jit.UnwindFrames), frames)
	l.limit(c.Point.Base)
	l.Sole(s.handle, c.Fallback, s.prepare)
	cont, root := l.Container(s.handle), l.bodyBase(s.next)
	l.room(cont, j, root, s.prepare)
	frame := l.frameAt(cont, j)
	l.owned(frame, s.prepare)

	l.tagMark(cont, c.Bit)
	l.flush(c.Point)
	// The wide params are in their operand slots already.
	for j, v := range c.Params {
		if l.Type(v) != ssa.TypeI64 {
			l.Store(l.Frame(c.Point.Base+j), l.Boxed(v))
		}
	}
	l.place(frame, root, c.Point)
	l.Store(l.unwinds(jit.UnwindParams), asm.Imm(len(c.Params)))
	l.Jump(l.leaves())
}

// skippedPrompts falls back unless the body's root lies below this
// activation, and records the prompt and the number above it, the image's
// inner prompts.
func (l *Lowering) skippedPrompts(c compile.Suspend, s suspension) {
	l.JumpIf(ssa.CondUGT, s.next, l.Next(), c.Fallback)
	l.Store(l.unwinds(jit.UnwindPrompt), s.prompt)
	l.Store(l.unwinds(jit.UnwindPrompts), l.promptsAbove(l.context(jit.OffsetPrompt), s.prompt))
}

// pads falls back unless the return address of every record from this
// activation's caller up to next names a pad.
func (l *Lowering) pads(next asm.VReg, fallback asm.Label) {
	walk, walked, at, own := l.Label(), l.Label(), l.word(), l.Next()
	l.Move(at, next)
	l.Bind(walk)
	l.JumpIf(ssa.CondEQ, at, own, walked)
	l.ExpectPad(l.load(at, jit.RecordPC), fallback)
	l.Add(at, at, asm.Imm(jit.SizeofRecord))
	l.Jump(walk)
	l.Bind(walked)
}

// room leaves for the interpreter unless the image of cont has room for the
// frame j, the prompts of Context.Unwind, and the slots from root to its end.
func (l *Lowering) room(cont, j, root asm.VReg, prepare asm.Label) {
	layout := l.fn.Continuation
	l.JumpIf(ssa.CondULE, l.load(cont, layout.Frames+jit.OffsetSliceCap), j, prepare)
	l.JumpIf(ssa.CondULT, l.load(cont, layout.Prompts+jit.OffsetSliceCap), l.context(jit.OffsetUnwind+jit.UnwindPrompts), prepare)
	size := l.slots(l.context(jit.OffsetUnwind+jit.UnwindEnd), root)
	l.JumpIf(ssa.CondULT, l.load(cont, layout.Stack+jit.OffsetSliceCap), size, prepare)
}

// rewindSuspend emits, past the body, the rewind entry of the suspension when
// it has one: every value the code past Return reads.
func (l *Lowering) rewindSuspend(c compile.Suspend) {
	if !c.Point.Rewinds {
		return
	}
	l.Later(func() {
		l.reload(c.Point)
		l.loads(c.Results, c.Point.Base)
		l.Jump(c.Return)
	})
}

// unwindingBody is Unwinding for a RESUME, whose prompt becomes the image's
// innermost and is pushed again.
func (l *Lowering) unwindingBody(c compile.Resume) {
	if c.Point == nil {
		return
	}
	l.Later(func() {
		u := l.pad(c.Call)
		prompt, slot := l.popPrompt(c.Point, u)
		root := l.bodyBase(u.next)
		l.place(u.frame, root, c.Point)
		l.savePrompt(c, u, prompt, slot, root)
		l.unwindOn(c.Call, u)
		if c.Point.Rewinds {
			l.reload(c.Point)
			l.unlend(c.Call)
			// The resumer left its handle in the slot pushPrompt fills again.
			l.Load(l.Reg(c.Target), At(l.context(jit.OffsetPrompt), jit.PromptCont))
			l.pushPrompt(c)
			l.Reenter(c.Call)
		}
	})
}

// popPrompt returns the innermost prompt, the one a RESUME pushed, and its slot
// of the image's inner prompts, past those of the prompts below it the
// suspension skipped. A slot whose clause is another RESUME's is not ready.
func (l *Lowering) popPrompt(p *compile.Point, u unwound) (prompt, slot asm.VReg) {
	layout := l.fn.Continuation
	prompt, slot = l.topPrompt(), l.word()
	above := l.promptsAbove(prompt, l.context(jit.OffsetUnwind+jit.UnwindPrompt))
	l.Mul(slot, above, l.literal(uint64(layout.Prompt.Size)))
	l.Add(slot, slot, l.load(u.cont, layout.Prompts))
	clause := l.load(slot, layout.Prompt.Clause)
	l.JumpIf(ssa.CondEQ, clause, asm.Imm(0), u.prepare)
	l.expect(l.load(clause, layout.Prompt.Site), uint64(l.fn.Address)<<32|uint64(p.IP), u.prepare)
	return prompt, slot
}

// promptsAbove is the number of prompts above lo up to hi.
func (l *Lowering) promptsAbove(hi, lo asm.VReg) asm.VReg {
	n := l.word()
	l.Sub(n, hi, lo)
	l.Shr(n, n, asm.Imm(log2(jit.SizeofPrompt)))
	l.Sub(n, n, asm.Imm(1))
	return n
}

// savePrompt writes the popped prompt into the image's inner prompt at slot:
// the frame and base of its body's root and its handle.
func (l *Lowering) savePrompt(c compile.Resume, u unwound, prompt, slot, root asm.VReg) {
	layout := l.fn.Continuation.Prompt
	index, base := l.word(), l.word()
	l.Add(index, u.depth, asm.Imm(1))
	l.Store(At(slot, layout.FP), index)
	l.Locate(base, l.Frame(c.Base))
	l.Store(At(slot, layout.SP), l.slots(base, root))
	l.Store(At(slot, layout.Cont), l.address(l.load(prompt, jit.PromptCont)))
	l.Store(l.Context(jit.OffsetPrompt), prompt)
}

// pad enters the activation from the callee's unwind, with the frame base at
// the callee's. It flushes the values of c's Point to their slots, retains each
// argument the callee borrowed of a lent value, as the image's callee frame owns
// it, and finds this activation's frame of the image.
func (l *Lowering) pad(c compile.Call) unwound {
	l.Bind(c.Point.Pad)
	l.Shift(-c.Base)
	l.flush(c.Point)
	for _, i := range c.Lent {
		lent := l.word()
		l.Load(lent, l.Frame(c.Base+i))
		l.Retain(lent)
	}
	prompt := l.context(jit.OffsetUnwind + jit.UnwindPrompt)
	u := unwound{next: l.load(prompt, jit.PromptNext), check: l.Label()}
	handle := l.load(prompt, jit.PromptCont)
	l.Bind(u.check)
	u.cont = l.Container(handle)
	u.prepare, u.resume = l.Prepare(handle)
	u.depth = l.depth(u.next)
	u.frame = l.frameAt(u.cont, u.depth)
	l.owned(u.frame, u.prepare)
	return u
}

// unwindOn ends a pad: it writes the callee frame's release, and completes the
// image at the body's root, else leaves for the caller's pad.
func (l *Lowering) unwindOn(c compile.Call, u unwound) {
	l.setRelease(u.frame, 1, c.Owned)
	if l.completion == 0 {
		l.completion = l.Label()
	}
	l.JumpIf(ssa.CondEQ, l.Next(), u.next, l.completion)
	l.Jump(l.leaves())
	l.Bind(u.resume)
	l.Jump(u.check)
}

// leaves is the block that leaves the activation for its caller's pad.
func (l *Lowering) leaves() asm.Label {
	if l.unwind == 0 {
		l.unwind = l.Label()
	}
	return l.unwind
}

// reload emits the rewind entry of p: the activation's prologue, without
// zeroing its locals, then the reload of every value the code past p reads.
// The entry names its mark, which entries reads before it enters.
func (l *Lowering) reload(p *compile.Point) {
	l.Bind(p.Entry)
	l.Mark(p.Mark)
	l.Activate()
	for i, o := range p.Stack {
		l.Load(l.Reg(o.Value), l.Frame(len(l.fn.Kinds)+i))
	}
	for _, local := range p.Locals {
		l.Load(l.Reg(local.Value), l.Frame(local.Index))
	}
	for _, v := range p.Consts {
		word, _ := l.Word(v)
		l.Const(l.Reg(v), word)
	}
	for i, r := range p.Params {
		if r != (asm.VReg{}) {
			l.Load(r, l.Frame(i))
		}
	}
}

// unlend releases the lent arguments of c, which its pad retained.
func (l *Lowering) unlend(c compile.Call) {
	for _, i := range c.Lent {
		l.DropAt(l.Frame(c.Base + i))
	}
}

// complete emits the completion block: at the body root, its frame base in
// place, it copies the image's slots up to Context.Unwind.End, sets the image's
// lengths, its inner prompts' included, the root frame's release, and the
// suspended state, delivers the tag's params and the handle at the frame base,
// zeroing the slots above them up to the params' old end, and returns to the
// resumer.
func (l *Lowering) complete() {
	layout, base := l.fn.Continuation, l.Frame(0)
	l.Bind(l.completion)
	// The continuation of the prompt the unwind left to: the root frame of its
	// image owns its callee.
	handle := l.load(l.context(jit.OffsetUnwind+jit.UnwindPrompt), jit.PromptCont)
	cont := l.Container(handle)
	l.setRelease(l.load(cont, layout.Frames), 0, true)
	end, at := l.context(jit.OffsetUnwind+jit.UnwindEnd), l.word()
	size := l.slots(end, base.Base)
	l.Store(At(cont, layout.Stack+jit.OffsetSliceLen), size)
	l.Locate(at, base)
	l.copy(size, at, l.load(cont, layout.Stack))
	l.Store(At(cont, layout.Frames+jit.OffsetSliceLen), l.context(jit.OffsetUnwind+jit.UnwindFrames))
	l.Store(At(cont, layout.Prompts+jit.OffsetSliceLen), l.context(jit.OffsetUnwind+jit.UnwindPrompts))
	l.setState(cont, layout.Suspended)

	l.Locate(at, base)
	l.copy(l.context(jit.OffsetUnwind+jit.UnwindParams), end, at)
	l.Store(At(at, 0), handle)
	clearing, cleared := l.Label(), l.Label()
	l.Bind(clearing)
	l.Add(at, at, asm.Imm(8))
	l.JumpIf(ssa.CondUGE, at, end, cleared)
	l.Store(At(at, 0), asm.Imm(0))
	l.Jump(clearing)
	l.Bind(cleared)
	l.Finish()
}

// flush writes the values p holds, every reference among them owned, to their
// slots, boxed: what engine.frame does with an exit map. A promoted any
// local's slot still holds its entry word, whose reference it releases, as
// engine.writeback does.
func (l *Lowering) flush(p *compile.Point) {
	for i, o := range p.Stack {
		l.Store(l.Frame(len(l.fn.Kinds)+i), l.Boxed(o.Value))
	}
	for _, local := range p.Locals {
		slot := ssa.Slot{Space: ssa.SpaceLocal, Index: local.Index}
		if l.Slot(slot) == ssa.TypeRef && l.Type(local.Value) != ssa.TypeRef {
			l.DropAt(l.Frame(local.Index))
		}
		l.Store(l.Frame(local.Index), l.Boxed(local.Value))
	}
}

// place writes frame's mark, its resume ip, and its base relative to root, the
// frame base of the body's root.
func (l *Lowering) place(frame, root asm.VReg, p *compile.Point) {
	layout := l.fn.Continuation.Frame
	l.mark(frame, p)
	l.Store(At(frame, layout.IP), asm.Imm(p.IP))
	l.Store(At(frame, layout.BP), l.slots(l.Frame(0).Base, root))
}

// mark writes p's mark to frame.
func (l *Lowering) mark(frame asm.VReg, p *compile.Point) {
	l.Store(Address{Base: frame, Offset: l.fn.Continuation.Frame.Mark, Size: 4}, asm.Imm(p.Mark))
}

// tagMark records in cont the tag of bit bit it suspends with.
func (l *Lowering) tagMark(cont asm.VReg, bit int) {
	l.Store(At(cont, l.fn.Continuation.Mark), asm.Imm(bit+1))
}

// setRelease writes whether the frame n past frame, one of an image, owns its
// callee.
func (l *Lowering) setRelease(frame asm.VReg, n int, owned bool) {
	layout := l.fn.Continuation.Frame
	l.Store(Address{Base: frame, Offset: uintptr(n)*layout.Size + layout.Release, Size: 1}, asm.Imm(truth(owned)))
}

// owned branches to miss unless frame, a frame of an image, runs this function
// through its own reference, so its stack code and upvals are already the
// function's.
func (l *Lowering) owned(frame asm.VReg, miss asm.Label) {
	l.expect(l.load(frame, l.fn.Continuation.Frame.Ref), uint64(l.fn.Address), miss)
}

// depth is the image index of the running activation's frame: its records past
// next, where the record of the body's root ends.
func (l *Lowering) depth(next asm.VReg) asm.VReg {
	j := l.word()
	l.Sub(j, l.Next(), next)
	l.Shr(j, j, asm.Imm(log2(jit.SizeofRecord)))
	return j
}

// bodyBase is the frame base of the body's root, whose record ends at next.
func (l *Lowering) bodyBase(next asm.VReg) asm.VReg {
	record := l.word()
	l.Sub(record, next, asm.Imm(jit.SizeofRecord))
	return l.load(record, jit.RecordFB)
}

// limit stores the address past the activation's slots below base,
// Context.Unwind.End: where the image's slots end at a SUSPEND.
func (l *Lowering) limit(base int) {
	end := l.word()
	l.Locate(end, l.Frame(base))
	l.Store(l.unwinds(jit.UnwindEnd), end)
}

// slots is the number of slots from lo up to hi.
func (l *Lowering) slots(hi, lo asm.Reg) asm.VReg {
	n := l.word()
	l.Sub(n, hi, lo)
	l.Shr(n, n, asm.Imm(3))
	return n
}

// unwinds is the field of Context.Unwind at offset.
func (l *Lowering) unwinds(offset uintptr) Address {
	return l.Context(jit.OffsetUnwind + offset)
}
