package arm64

import (
	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/ssa"
)

// unwound is a pad's way to the image: the record end of the body's root, the
// continuation, and this activation's index and frame in its image. The
// interpreter readies the image by prepare, and check starts over at resume.
type unwound struct {
	next, cont, depth, frame asm.VReg
	prepare, resume, check   asm.Label
}

// unwinding emits the out-of-line code of a call a suspension may unwind
// through: the pad it enters the activation by, and the entry a resumption does.
func (m *Machine) unwinding(c compile.Call) {
	if c.Point == nil {
		return
	}
	m.Later(func() {
		u := m.pad(c)
		root := m.bodyBase(u.next)
		m.place(u.frame, root, c.Point)
		m.unwindOn(c, u)
		if c.Point.Rewinds {
			m.reload(c.Point)
			m.unlend(c)
			m.reenter(c)
		}
	})
}

// unwindingBody is unwinding for a RESUME, whose prompt becomes the image's
// innermost and is pushed again.
func (m *Machine) unwindingBody(c compile.Resume) {
	if c.Point == nil {
		return
	}
	m.Later(func() {
		u := m.pad(c.Call)
		prompt, slot := m.popPrompt(c.Point, u)
		root := m.bodyBase(u.next)
		m.place(u.frame, root, c.Point)
		m.savePrompt(c, u, prompt, slot, root)
		m.unwindOn(c.Call, u)
		if c.Point.Rewinds {
			m.reload(c.Point)
			m.unlend(c.Call)
			m.repush(c)
			m.reenter(c.Call)
		}
	})
}

// savePrompt writes the popped prompt into the image's inner prompt at slot:
// the frame and base of its body's root and its handle.
func (m *Machine) savePrompt(c compile.Resume, u unwound, prompt, slot, root asm.VReg) {
	pl := m.layout.Prompt
	m.Emit(target.ADDI(target.X16, u.depth, 1))
	m.str(target.X16, slot, pl.FP)
	m.ldi(target.X16, uint64(8*c.Base))
	m.Emit(target.ADD(target.X16, target.X25, target.X16))
	m.slotsBetween(target.X16, root)
	m.str(target.X16, slot, pl.SP)
	m.ldr(target.X16, prompt, jit.PromptCont)
	m.Emit(target.SBFX(target.X16, target.X16, 0, 32))
	m.str(target.X16, slot, pl.Cont)
	m.str(prompt, Ctx, jit.OffsetPrompt)
}

// pad enters the activation from the callee's unwind, with X25 at the callee
// frame. It flushes the values of c's Point to their slots, retains each
// argument the callee borrowed of a lent value, and finds this activation's
// frame of the image.
func (m *Machine) pad(c compile.Call) unwound {
	m.Bind(c.Point.Pad)
	m.frameDown(c.Base)
	m.flush(c.Point)
	m.retainLent(c)
	next, handle := m.prompted()
	u := unwound{next: next, check: m.Label()}
	m.Bind(u.check)
	u.cont = m.container(handle)
	u.prepare, u.resume = m.Prepare(handle)
	u.depth = m.depth(next)
	u.frame = m.frameAt(u.cont, u.depth)
	m.owned(u.frame, u.prepare)
	return u
}

// retainLent gives each lent argument of c the reference the image's callee
// frame owns.
func (m *Machine) retainLent(c compile.Call) {
	for _, i := range c.Lent {
		lent := m.vreg()
		m.ldr(lent, target.X25, uintptr(8*(c.Base+i)))
		m.retain(lent)
	}
}

// prompted loads, from the prompt an unwind leaves to, the record end of the
// body's root and the handle.
func (m *Machine) prompted() (next, handle asm.VReg) {
	prompt, next, handle := m.vreg(), m.vreg(), m.vreg()
	m.ldr(prompt, Ctx, jit.OffsetUnwind+jit.UnwindPrompt)
	m.ldr(next, prompt, jit.PromptNext)
	m.ldr(handle, prompt, jit.PromptCont)
	return next, handle
}

// popPrompt returns the innermost prompt, the one a RESUME pushed, and its slot
// of the image's inner prompts, past those of the prompts below it the
// suspension skipped. A slot whose clause is another RESUME's is not ready.
func (m *Machine) popPrompt(p *compile.Point, u unwound) (prompt, slot asm.VReg) {
	pl := m.layout.Prompt
	prompt, slot = m.vreg(), m.vreg()
	m.topPrompt(prompt)
	m.ldr(target.X16, Ctx, jit.OffsetUnwind+jit.UnwindPrompt)
	m.promptsAbove(prompt, target.X16)
	m.ldi(target.X17, uint64(pl.Size))
	m.Emit(target.MUL(target.X16, target.X16, target.X17))
	m.ldr(slot, u.cont, m.layout.Prompts)
	m.Emit(target.ADD(slot, slot, target.X16))
	m.ldr(target.X16, slot, pl.Clause)
	m.cbz(target.X16, u.prepare)
	m.ldr(target.X16, target.X16, pl.Site)
	m.bnei(uint64(m.fn.Address)<<32|uint64(p.IP), u.prepare)
	return prompt, slot
}

// unwindOn ends a pad: it writes the callee frame's release, and completes the
// image at the body's root, else leaves for the caller's pad.
func (m *Machine) unwindOn(c compile.Call, u unwound) {
	m.releaseBit(c.Owned)
	unwind := m.leaves()
	m.Emit(target.STRB(target.X16, u.frame, int16(m.layout.Frame.Size+m.layout.Frame.Release)))
	m.bcmp(target.OpBEQ, target.X27, u.next, m.completes())
	m.b(unwind)
	m.Bind(u.resume)
	m.b(u.check)
}

// releaseBit sets X16 to whether a frame owns its callee.
func (m *Machine) releaseBit(owned bool) {
	if owned {
		m.Emit(target.MOVZ(target.X16, 1, 0))
		return
	}
	m.mov(target.X16, target.XZR)
}

// completes is the block that completes an image at the body's root.
func (m *Machine) completes() asm.Label {
	if m.completion == 0 {
		m.completion = m.Label()
	}
	return m.completion
}

// reload emits the rewind entry of p: the activation's prologue, without
// zeroing its locals, then the reload of every value the code past p reads.
// The entry names its mark, which admit reads before it enters.
func (m *Machine) reload(p *compile.Point) {
	m.Bind(p.Entry)
	m.Emit(target.MARKImm(uint16(p.Mark)), target.MARKImm(uint16(p.Mark>>16)))
	m.activate()
	m.reloadValues(p)
}

// reloadValues loads the values of p back from their slots and constants.
func (m *Machine) reloadValues(p *compile.Point) {
	for i, o := range p.Stack {
		m.ldr(m.Reg(o.Value), target.X25, uintptr(8*(len(m.fn.Kinds)+i)))
	}
	for _, local := range p.Locals {
		m.ldr(m.Reg(local.Value), target.X25, uintptr(8*local.Index))
	}
	for _, v := range p.Consts {
		word, _ := m.Word(v)
		m.Const(m.Reg(v), word)
	}
	for i, r := range p.Params {
		if r != (asm.VReg{}) {
			m.ldr(r, target.X25, uintptr(8*i))
		}
	}
}

// unlend releases the lent arguments of c, which its pad retained.
func (m *Machine) unlend(c compile.Call) {
	for _, i := range c.Lent {
		m.releaseAt(target.X25, uintptr(8*(c.Base+i)))
	}
}

// repush pushes the prompt of c again: the resumer left its handle in the slot.
func (m *Machine) repush(c compile.Resume) {
	prompt := m.vreg()
	m.ldr(prompt, Ctx, jit.OffsetPrompt)
	m.Emit(target.ADDI(target.X16, target.X27, uint16(jit.SizeofRecord)))
	m.str(target.X16, prompt, jit.PromptNext)
	m.ldr(m.Reg(c.Target), prompt, jit.PromptCont)
	m.tags(prompt, c)
	m.add(prompt, prompt, int64(jit.SizeofPrompt))
	m.str(prompt, Ctx, jit.OffsetPrompt)
}

// reenter enters the callee frame of c by the next record's Entry, with the
// call's return address as its link.
func (m *Machine) reenter(c compile.Call) {
	m.frameUp(c.Base)
	m.ldr(target.X16, target.X27, jit.RecordEntry)
	m.Emit(target.ADRLabel(target.LR, c.Return), target.BR(target.X16))
}

// complete emits the completion block: at the body root, X25 its frame base, it
// copies the image's slots up to Context.Unwind.End, sets the image's
// lengths, its inner prompts' included, the root frame's release, and the
// suspended state, delivers the tag's params and the handle at the frame base,
// zeroing the slots above them up to the params' old end, and returns to the
// resumer.
func (m *Machine) complete() {
	m.Bind(m.completion)
	handle, cont, data, at, end := m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg()
	m.anchorRoot(handle, cont)
	m.ldr(end, Ctx, jit.OffsetUnwind+jit.UnwindEnd)
	m.ldr(data, cont, m.layout.Stack)
	m.mov(at, target.X25)
	m.copyTo(at, end, data)
	m.imageLengths(cont, end)
	m.setState(cont, m.layout.Suspended)
	params := m.vreg()
	m.ldr(params, Ctx, jit.OffsetUnwind+jit.UnwindParams)
	m.mov(at, target.X25)
	m.moveDown(params, end, at)
	m.str(handle, at, 0)
	m.add(at, at, 8)
	m.clearTo(at, end)
	m.toEnd()
}

// anchorRoot loads into handle and cont the continuation of the prompt an
// unwind left to, and has the root frame of its image own its callee.
func (m *Machine) anchorRoot(handle, cont asm.VReg) {
	m.ldr(target.X16, Ctx, jit.OffsetUnwind+jit.UnwindPrompt)
	m.ldr(handle, target.X16, jit.PromptCont)
	m.Emit(target.SBFX(cont, handle, 0, 32), target.LSLI(cont, cont, 4))
	m.ldr(target.X16, Ctx, jit.OffsetHeap)
	m.Emit(target.ADD(cont, target.X16, cont))
	m.ldr(cont, cont, jit.OffsetData)
	m.ldr(target.X16, cont, m.layout.Frames)
	m.anchor(target.X17, target.X16)
}

// anchor has frame, a frame of an image, own its callee, through scratch, as
// Interpreter.anchor does, but adds no reference: the body holds it already.
func (m *Machine) anchor(scratch, frame asm.Reg) {
	m.Emit(target.MOVZ(scratch, 1, 0), target.STRB(scratch, frame, int16(m.layout.Frame.Release)))
}

// copyTo copies the words from at up to end to data.
func (m *Machine) copyTo(at, end, data asm.VReg) {
	copied, copying := m.Label(), m.Label()
	m.Bind(copying)
	m.bcmp(target.OpBEQ, at, end, copied)
	m.ldr(target.X16, at, 0)
	m.str(target.X16, data, 0)
	m.Emit(target.ADDI(at, at, 8), target.ADDI(data, data, 8))
	m.b(copying)
	m.Bind(copied)
}

// imageLengths sets the lengths of the image of cont, whose slots end at end.
func (m *Machine) imageLengths(cont, end asm.VReg) {
	m.slotsBetween(end, target.X25)
	m.str(target.X16, cont, m.layout.Stack+jit.OffsetSliceLen)
	m.ldr(target.X16, Ctx, jit.OffsetUnwind+jit.UnwindFrames)
	m.str(target.X16, cont, m.layout.Frames+jit.OffsetSliceLen)
	m.ldr(target.X16, Ctx, jit.OffsetUnwind+jit.UnwindPrompts)
	m.str(target.X16, cont, m.layout.Prompts+jit.OffsetSliceLen)
}

// moveDown moves n words from from to to, advancing both.
func (m *Machine) moveDown(n, from, to asm.VReg) {
	moved, moving := m.Label(), m.Label()
	m.Bind(moving)
	m.cbz(n, moved)
	m.ldr(target.X16, from, 0)
	m.str(target.X16, to, 0)
	m.Emit(target.ADDI(from, from, 8), target.ADDI(to, to, 8), target.SUBI(n, n, 1))
	m.b(moving)
	m.Bind(moved)
}

// clearTo zeroes the words from at up to end.
func (m *Machine) clearTo(at, end asm.VReg) {
	cleared, clearing := m.Label(), m.Label()
	m.Bind(clearing)
	m.bcmp(target.OpBCS, at, end, cleared)
	m.str(target.XZR, at, 0)
	m.add(at, at, 8)
	m.b(clearing)
	m.Bind(cleared)
}

// unwindTo writes this activation's frame of the image and leaves for its
// caller's pad, up to the root of the body s.prompt runs. Every activation up to
// it must have a pad, else the suspension falls back.
func (m *Machine) unwindTo(c compile.Suspend, s suspension) {
	m.skippedPrompts(c, s)
	m.pads(s.next, c.Fallback)
	j := m.depth(s.next)
	m.unwindFrames(j)
	m.limit(c.Point.Base)
	m.count(s.handle, c.Fallback)
	m.roomInImage(s, j)
	frame := m.frameAt(s.cont, j)
	m.owned(frame, s.prepare)
	root := m.bodyBase(s.next)
	m.roomInStack(s, root)
	m.tagMark(s.cont, c.Bit)
	m.flush(c.Point)
	m.spillParams(c)
	m.place(frame, root, c.Point)
	m.stri(Ctx, jit.OffsetUnwind+jit.UnwindParams, uint64(len(c.Params)))
	m.b(m.leaves())
}

// leaves is the block that leaves the activation for its caller's pad.
func (m *Machine) leaves() asm.Label {
	if m.unwind == 0 {
		m.unwind = m.Label()
	}
	return m.unwind
}

// skippedPrompts falls back unless the body's root lies below this
// activation, and records the prompt and the number above it, the image's
// inner prompts.
func (m *Machine) skippedPrompts(c compile.Suspend, s suspension) {
	m.bcmp(target.OpBHI, s.next, target.X27, c.Fallback)
	m.str(s.prompt, Ctx, jit.OffsetUnwind+jit.UnwindPrompt)
	m.ldr(target.X16, Ctx, jit.OffsetPrompt)
	m.promptsAbove(target.X16, s.prompt)
	m.str(target.X16, Ctx, jit.OffsetUnwind+jit.UnwindPrompts)
}

// promptsAbove sets X16 to the number of prompts above lo up to hi.
func (m *Machine) promptsAbove(hi, lo asm.Reg) {
	m.Emit(
		target.SUB(target.X16, hi, lo),
		target.LSRI(target.X16, target.X16, log2(jit.SizeofPrompt)),
		target.SUBI(target.X16, target.X16, 1),
	)
}

// unwindFrames records the image's frames, one past this activation's j.
func (m *Machine) unwindFrames(j asm.VReg) {
	m.Emit(target.ADDI(target.X16, j, 1))
	m.str(target.X16, Ctx, jit.OffsetUnwind+jit.UnwindFrames)
}

// roomInImage leaves for the interpreter unless the handle of s, whose count is
// in X17, has one reference and its image room for the frames and prompts.
func (m *Machine) roomInImage(s suspension, j asm.VReg) {
	m.sole(s.prepare)
	m.ldr(target.X16, s.cont, m.layout.Frames+jit.OffsetSliceCap)
	m.bcmp(target.OpBLS, target.X16, j, s.prepare)
	m.ldr(target.X16, s.cont, m.layout.Prompts+jit.OffsetSliceCap)
	m.ldr(target.X17, Ctx, jit.OffsetUnwind+jit.UnwindPrompts)
	m.bcmp(target.OpBCC, target.X16, target.X17, s.prepare)
}

// roomInStack leaves for the interpreter unless the image of s has room for the
// slots from root to Context.Unwind.End.
func (m *Machine) roomInStack(s suspension, root asm.VReg) {
	m.ldr(target.X16, Ctx, jit.OffsetUnwind+jit.UnwindEnd)
	m.slotsBetween(target.X16, root)
	m.ldr(target.X17, s.cont, m.layout.Stack+jit.OffsetSliceCap)
	m.bcmp(target.OpBCC, target.X17, target.X16, s.prepare)
}

// spillParams boxes each param of c into its operand slot, the wide ones being
// there already.
func (m *Machine) spillParams(c compile.Suspend) {
	for j, v := range c.Params {
		if m.Type(v) != ssa.TypeI64 {
			m.str(m.box(v), target.X25, uintptr(8*(c.Point.Base+j)))
		}
	}
}

// pads falls back unless the return address of every record from this
// activation's caller up to next names a pad.
func (m *Machine) pads(next asm.VReg, fallback asm.Label) {
	walk, walked := m.Label(), m.Label()
	at := m.vreg()
	m.mov(at, next)
	m.Bind(walk)
	m.bcmp(target.OpBEQ, at, target.X27, walked)
	m.ldr(target.X16, at, jit.RecordPC)
	m.ldr(target.W16, target.X16, 0)
	m.ldi(target.X17, target.MarkMask)
	m.Emit(target.AND(target.X16, target.X16, target.X17))
	m.bnei(target.MarkBits, fallback)
	m.add(at, at, int64(jit.SizeofRecord))
	m.b(walk)
	m.Bind(walked)
}

// limit stores the address past the activation's slots below base,
// Context.Unwind.End: where the image's slots end at a SUSPEND.
func (m *Machine) limit(base int) {
	m.ldi(target.X16, uint64(8*base))
	m.Emit(target.ADD(target.X16, target.X25, target.X16))
	m.str(target.X16, Ctx, jit.OffsetUnwind+jit.UnwindEnd)
}

// flush writes the values p holds, every reference among them owned, to their
// slots, boxed: what engine.frame does with an exit map. A promoted any
// local's slot still holds its entry word, whose reference it releases, as
// engine.writeback does.
func (m *Machine) flush(p *compile.Point) {
	for i, o := range p.Stack {
		m.str(m.box(o.Value), target.X25, uintptr(8*(len(m.fn.Kinds)+i)))
	}
	for _, local := range p.Locals {
		slot := ssa.Slot{Space: ssa.SpaceLocal, Index: local.Index}
		if m.Slot(slot) == ssa.TypeRef && m.Type(local.Value) != ssa.TypeRef {
			m.releaseAt(target.X25, uintptr(8*local.Index))
		}
		m.str(m.box(local.Value), target.X25, uintptr(8*local.Index))
	}
}

// depth is the image index of the running activation's frame: its records past
// next, where the record of the body's root ends.
func (m *Machine) depth(next asm.VReg) asm.VReg {
	j := m.vreg()
	m.Emit(target.SUB(j, target.X27, next), target.LSRI(j, j, log2(jit.SizeofRecord)))
	return j
}

// bodyBase is the frame base of the body's root, whose record ends at next.
func (m *Machine) bodyBase(next asm.VReg) asm.VReg {
	fb := m.vreg()
	m.add(fb, next, -int64(jit.SizeofRecord))
	m.ldr(fb, fb, jit.RecordFB)
	return fb
}

// frameAt is the address of frame j of cont's image.
func (m *Machine) frameAt(cont, j asm.VReg) asm.VReg {
	f := m.vreg()
	m.ldi(target.X16, uint64(m.layout.Frame.Size))
	m.Emit(target.MUL(target.X16, j, target.X16))
	m.ldr(f, cont, m.layout.Frames)
	m.Emit(target.ADD(f, f, target.X16))
	return f
}

// owned branches to miss unless frame, a frame of an image, runs this function
// through its own reference, so its stack code and upvals are already the
// function's.
func (m *Machine) owned(frame asm.VReg, miss asm.Label) {
	for _, at := range []uintptr{m.layout.Frame.Addr, m.layout.Frame.Ref} {
		m.ldr(target.X16, frame, at)
		m.bnei(uint64(m.fn.Address), miss)
	}
}

// place writes frame's mark, its resume ip, and its base relative to root, the
// frame base of the body's root.
func (m *Machine) place(frame, root asm.VReg, p *compile.Point) {
	m.mark(frame, p)
	m.stri(frame, m.layout.Frame.IP, uint64(p.IP))
	m.rebase(frame, root)
}

// rebase writes to frame its base relative to root.
func (m *Machine) rebase(frame, root asm.VReg) {
	m.slotsBetween(target.X25, root)
	m.str(target.X16, frame, m.layout.Frame.BP)
}

// slotsBetween sets X16 to the number of slots from lo up to hi.
func (m *Machine) slotsBetween(hi, lo asm.Reg) {
	m.Emit(target.SUB(target.X16, hi, lo), target.LSRI(target.X16, target.X16, 3))
}

// mark writes p's mark to frame.
func (m *Machine) mark(frame asm.VReg, p *compile.Point) {
	m.ldi(target.X16, uint64(p.Mark))
	m.Emit(target.STRW(target.W16, frame, int16(m.layout.Frame.Mark)))
}
