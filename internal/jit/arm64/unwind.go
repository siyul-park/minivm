package arm64

import (
	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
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
		root := m.root(u.next)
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
		root := m.root(u.next)
		m.place(u.frame, root, c.Point)
		pl := m.layout.Prompt
		m.Emit(target.ADDI(target.X16, u.depth, 1), target.STR(target.X16, slot, int16(pl.FP)))
		m.Emit(target.LDI(target.X16, uint64(8*c.Base))...)
		m.Emit(
			target.ADD(target.X16, target.X25, target.X16),
			target.SUB(target.X16, target.X16, root),
			target.LSRI(target.X16, target.X16, 3),
			target.STR(target.X16, slot, int16(pl.SP)),
			target.LDR(target.X16, prompt, int16(jit.PromptCont)),
			target.SBFX(target.X16, target.X16, 0, 32),
			target.STR(target.X16, slot, int16(pl.Cont)),
			target.STR(prompt, Ctx, int16(jit.OffsetPrompt)),
		)
		m.unwindOn(c.Call, u)
		if c.Point.Rewinds {
			m.reload(c.Point)
			m.unlend(c.Call)
			m.repush(c)
			m.reenter(c.Call)
		}
	})
}

// pad enters the activation from the callee's unwind, with X25 at the callee
// frame. It flushes the values of c's Point to their slots, retains each
// argument the callee borrowed of a lent value, and finds this activation's
// frame of the image.
func (m *Machine) pad(c compile.Call) unwound {
	m.Bind(c.Point.Pad)
	m.Emit(target.SUBI(target.X25, target.X25, uint16(8*c.Base)))
	m.flush(c.Point)
	for _, i := range c.Lent {
		lent := m.vreg()
		m.Emit(target.LDR(lent, target.X25, int16(8*(c.Base+i))))
		m.retain(lent)
	}
	prompt, next, handle := m.vreg(), m.vreg(), m.vreg()
	m.Emit(
		target.LDR(prompt, Ctx, int16(jit.OffsetUnwind+jit.UnwindPrompt)),
		target.LDR(next, prompt, int16(jit.PromptNext)),
		target.LDR(handle, prompt, int16(jit.PromptCont)),
	)
	u := unwound{next: next, check: m.Label()}
	m.Bind(u.check)
	u.cont = m.container(handle)
	u.prepare, u.resume = m.Prepare(handle)
	u.depth = m.depth(next)
	u.frame = m.frame(u.cont, u.depth)
	m.owned(u.frame, u.prepare)
	return u
}

// popPrompt returns the innermost prompt, the one a RESUME pushed, and its slot
// of the image's inner prompts, past those of the prompts below it the
// suspension skipped. A slot whose clause is another RESUME's is not ready.
func (m *Machine) popPrompt(p *compile.Point, u unwound) (prompt, slot asm.VReg) {
	pl := m.layout.Prompt
	prompt, slot = m.vreg(), m.vreg()
	m.Emit(
		target.LDR(prompt, Ctx, int16(jit.OffsetPrompt)),
		target.SUBI(prompt, prompt, uint16(jit.SizeofPrompt)),
		target.LDR(target.X16, Ctx, int16(jit.OffsetUnwind+jit.UnwindPrompt)),
		target.SUB(target.X16, prompt, target.X16),
		target.LSRI(target.X16, target.X16, log2(jit.SizeofPrompt)),
		target.SUBI(target.X16, target.X16, 1),
	)
	m.Emit(target.LDI(target.X17, uint64(pl.Size))...)
	m.Emit(
		target.MUL(target.X16, target.X16, target.X17),
		target.LDR(slot, u.cont, int16(m.layout.Prompts)),
		target.ADD(slot, slot, target.X16),
		target.LDR(target.X16, slot, int16(pl.Clause)),
		target.CBZLabel(target.X16, u.prepare),
		target.LDR(target.X16, target.X16, int16(pl.Site)),
	)
	m.expect(uint64(m.fn.Address)<<32|uint64(p.IP), u.prepare)
	return prompt, slot
}

// unwindOn ends a pad: it writes the callee frame's release, and completes the
// image at the body's root, else leaves for the caller's pad.
func (m *Machine) unwindOn(c compile.Call, u unwound) {
	if c.Owned {
		m.Emit(target.MOVZ(target.X16, 1, 0))
	} else {
		m.Emit(target.MOV(target.X16, target.XZR))
	}
	unwind := m.leaves()
	m.Emit(
		target.STRB(target.X16, u.frame, int16(m.layout.Frame.Size+m.layout.Frame.Release)),
		target.CMP(target.X27, u.next), target.BCondLabel(target.OpBEQ, m.completes()),
		target.BLabel(unwind),
	)
	m.Bind(u.resume)
	m.Emit(target.BLabel(u.check))
}

// leaves is the block that leaves the activation for its caller's pad.
func (m *Machine) leaves() asm.Label {
	if m.unwind == 0 {
		m.unwind = m.Label()
	}
	return m.unwind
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
	m.push()
	for i, o := range p.Stack {
		m.Emit(target.LDR(m.Reg(o.Value), target.X25, int16(8*(len(m.fn.Kinds)+i))))
	}
	for _, local := range p.Locals {
		m.Emit(target.LDR(m.Reg(local.Value), target.X25, int16(8*local.Index)))
	}
	for _, v := range p.Consts {
		word, _ := m.Word(v)
		m.Const(m.Reg(v), word)
	}
	for i, r := range p.Params {
		if r != (asm.VReg{}) {
			m.Emit(target.LDR(r, target.X25, int16(8*i)))
		}
	}
}

// unlend releases the lent arguments of c, which its pad retained.
func (m *Machine) unlend(c compile.Call) {
	for _, i := range c.Lent {
		m.releaseAt(target.X25, 8*(c.Base+i))
	}
}

// repush pushes the prompt of c again: the resumer left its handle in the slot.
func (m *Machine) repush(c compile.Resume) {
	prompt := m.vreg()
	m.Emit(
		target.LDR(prompt, Ctx, int16(jit.OffsetPrompt)),
		target.ADDI(target.X16, target.X27, uint16(jit.SizeofRecord)),
		target.STR(target.X16, prompt, int16(jit.PromptNext)),
		target.LDR(m.Reg(c.Target), prompt, int16(jit.PromptCont)),
	)
	m.tags(prompt, c)
	m.Emit(
		target.ADDI(prompt, prompt, uint16(jit.SizeofPrompt)),
		target.STR(prompt, Ctx, int16(jit.OffsetPrompt)),
	)
}

// reenter enters the callee frame of c by the next record's Entry, with the
// call's return address as its link.
func (m *Machine) reenter(c compile.Call) {
	m.Emit(
		target.ADDI(target.X25, target.X25, uint16(8*c.Base)),
		target.LDR(target.X16, target.X27, int16(jit.RecordEntry)),
		target.ADRLabel(target.LR, c.Return),
		target.BR(target.X16),
	)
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
	m.Emit(
		target.LDR(target.X16, Ctx, int16(jit.OffsetUnwind+jit.UnwindPrompt)),
		target.LDR(handle, target.X16, int16(jit.PromptCont)),
	)
	m.Emit(target.SBFX(cont, handle, 0, 32), target.LSLI(cont, cont, 4))
	m.Emit(
		target.LDR(target.X16, Ctx, int16(jit.OffsetHeap)),
		target.ADD(cont, target.X16, cont),
		target.LDR(cont, cont, int16(jit.OffsetData)),
		target.LDR(target.X16, cont, int16(m.layout.Frames)),
		target.MOVZ(target.X17, 1, 0),
		target.STRB(target.X17, target.X16, int16(m.layout.Frame.Release)),
		target.LDR(end, Ctx, int16(jit.OffsetUnwind+jit.UnwindEnd)),
		target.LDR(data, cont, int16(m.layout.Stack)),
		target.MOV(at, target.X25),
	)
	copied, moved, cleared := m.Label(), m.Label(), m.Label()
	copying, moving, clearing := m.Label(), m.Label(), m.Label()
	m.Bind(copying)
	m.Emit(
		target.CMP(at, end), target.BCondLabel(target.OpBEQ, copied),
		target.LDR(target.X16, at, 0), target.STR(target.X16, data, 0),
		target.ADDI(at, at, 8), target.ADDI(data, data, 8), target.BLabel(copying),
	)
	m.Bind(copied)
	m.Emit(
		target.SUB(target.X16, end, target.X25), target.LSRI(target.X16, target.X16, 3),
		target.STR(target.X16, cont, int16(m.layout.Stack+jit.OffsetSliceLen)),
		target.LDR(target.X16, Ctx, int16(jit.OffsetUnwind+jit.UnwindFrames)),
		target.STR(target.X16, cont, int16(m.layout.Frames+jit.OffsetSliceLen)),
		target.LDR(target.X16, Ctx, int16(jit.OffsetUnwind+jit.UnwindPrompts)),
		target.STR(target.X16, cont, int16(m.layout.Prompts+jit.OffsetSliceLen)),
	)
	m.Emit(target.LDI(target.X16, uint64(m.layout.Suspended))...)
	params := m.vreg()
	m.Emit(
		target.STRB(target.X16, cont, int16(m.layout.State)),
		target.LDR(params, Ctx, int16(jit.OffsetUnwind+jit.UnwindParams)),
		target.MOV(at, target.X25),
	)
	m.Bind(moving)
	m.Emit(
		target.CBZLabel(params, moved),
		target.LDR(target.X16, end, 0), target.STR(target.X16, at, 0),
		target.ADDI(end, end, 8), target.ADDI(at, at, 8), target.SUBI(params, params, 1), target.BLabel(moving),
	)
	m.Bind(moved)
	m.Emit(target.STR(handle, at, 0), target.ADDI(at, at, 8))
	m.Bind(clearing)
	m.Emit(
		target.CMP(at, end), target.BCondLabel(target.OpBCS, cleared),
		target.STR(target.XZR, at, 0), target.ADDI(at, at, 8), target.BLabel(clearing),
	)
	m.Bind(cleared)
	m.Emit(target.SUBI(target.X24, target.X24, 1), target.BLabel(m.end))
}
