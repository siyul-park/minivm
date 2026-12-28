package arm64

import (
	"math/bits"

	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/ssa"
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
		m.Emit(target.BLabel(c.Overflow))
		return
	}
	m.params(c)
	retry, deep, ready := m.Label(), m.Label(), m.Label()
	m.Bind(retry)
	s := m.search(c)
	m.Emit(
		target.CMP(s.next, target.X27), target.BCondLabel(target.OpBNE, deep),
		target.CMPI(target.X17, 1), target.BCondLabel(target.OpBNE, ready),
	)
	m.write(c, s, ready)

	m.Bind(ready)
	m.Emit(
		target.STR(s.prompt, Ctx, int16(jit.OffsetUnwind+jit.UnwindPrompt)),
		target.MOVZ(target.X16, 1, 0), target.STR(target.X16, Ctx, int16(jit.OffsetUnwind+jit.UnwindFrames)),
		target.STR(target.XZR, Ctx, int16(jit.OffsetUnwind+jit.UnwindPrompts)),
	)
	m.limit(c.Point.Base)
	m.Emit(target.BLabel(s.prepare))

	m.Bind(deep)
	m.unwindTo(c, s)

	m.Bind(s.skip)
	m.Emit(
		target.LDR(target.X16, s.prompt, int16(jit.PromptTakes)),
		target.TSTI(target.X16, 1<<c.Bit),
		target.BCondLabel(target.OpBNE, c.Fallback),
		target.BLabel(s.loop),
	)
	m.Bind(s.resume)
	m.Emit(target.BLabel(retry))
	m.Bind(c.Return)
	if c.Point.Rewinds {
		m.Later(func() {
			m.reload(c.Point)
			m.loads(c.Results, c.Point.Base)
			m.Emit(target.BLabel(c.Return))
		})
	}
}

// params falls back unless the values and the handle c delivers, which reach
// past the operands below the SUSPEND, fit below Context.Top: a call checks
// that only for the function's own slots. Then it boxes each wide param into
// its operand slot, before the suspension changes anything a refused box's
// deopt reads. A box of another kind is never refused, so it is made where it
// is stored.
func (m *Machine) params(c compile.Suspend) {
	base, n := c.Point.Base, len(c.Params)
	m.Emit(target.LDI(target.X16, uint64(8*max(base+n, n+1)))...)
	m.Emit(
		target.ADD(target.X16, target.X25, target.X16),
		target.LDR(target.X17, Ctx, int16(jit.OffsetTop)),
		target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBHI, c.Overflow),
	)
	var made []int
	for j, v := range c.Params {
		if m.Type(v) == ssa.TypeI64 {
			m.Emit(target.STR(m.box(v, made...), target.X25, int16(8*(base+j))))
			made = append(made, base+j)
		}
	}
}

// search finds the innermost prompt that delivers the tag of c, and leaves the
// reference count of its handle in X17.
func (m *Machine) search(c compile.Suspend) suspension {
	s := suspension{prompt: m.vreg(), next: m.vreg(), handle: m.vreg(), loop: m.Label(), skip: m.Label()}
	m.Emit(target.LDR(s.prompt, Ctx, int16(jit.OffsetPrompt)))
	m.Bind(s.loop)
	m.Emit(
		target.SUBI(s.prompt, s.prompt, uint16(jit.SizeofPrompt)),
		target.LDR(target.X16, s.prompt, int16(jit.PromptTags)),
		target.TSTI(target.X16, 1<<c.Bit),
		target.BCondLabel(target.OpBEQ, s.skip),
		target.LDR(s.next, s.prompt, int16(jit.PromptNext)),
		target.LDR(s.handle, s.prompt, int16(jit.PromptCont)),
	)
	m.count(s.handle, c.Fallback)
	s.cont = m.container(s.handle)
	s.prepare, s.resume = m.Prepare(s.handle)
	return s
}

// write writes the whole image at the body's root, whose frame is its only one,
// and returns to the resumer with the params and the handle at the frame base,
// zeroing the slots above them up to the params' old end. An image without
// room for it is not ready.
func (m *Machine) write(c compile.Suspend, s suspension, ready asm.Label) {
	p, size, n := c.Point, c.Point.Base, len(c.Params)
	m.Emit(
		target.LDR(target.X16, s.cont, int16(m.layout.Frames+jit.OffsetSliceCap)),
		target.CBZLabel(target.X16, ready),
	)
	frame := m.vreg()
	m.Emit(target.LDR(frame, s.cont, int16(m.layout.Frames)))
	m.owned(frame, ready)
	m.Emit(target.LDR(target.X16, s.cont, int16(m.layout.Stack+jit.OffsetSliceCap)))
	m.Emit(target.LDI(target.X17, uint64(size))...)
	m.Emit(target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBCC, ready))
	m.flush(p)
	data := m.vreg()
	m.Emit(target.LDR(data, s.cont, int16(m.layout.Stack)))
	for j := range size {
		m.Emit(target.LDR(target.X16, target.X25, int16(8*j)), target.STR(target.X16, data, int16(8*j)))
	}
	m.word(s.cont, m.layout.Stack+jit.OffsetSliceLen, uint64(size))
	m.word(frame, m.layout.Frame.IP, uint64(p.IP))
	m.word(frame, m.layout.Frame.BP, 0)
	m.word(s.cont, m.layout.Frames+jit.OffsetSliceLen, 1)
	m.word(s.cont, m.layout.Mark, uint64(c.Bit)+1)
	m.mark(frame, p)
	m.Emit(target.MOVZ(target.X16, 1, 0), target.STRB(target.X16, frame, int16(m.layout.Frame.Release)))
	m.Emit(target.LDI(target.X16, uint64(m.layout.Suspended))...)
	m.Emit(target.STRB(target.X16, s.cont, int16(m.layout.State)))
	for j, v := range c.Params {
		word := asm.Reg(target.X16)
		if m.Type(v) == ssa.TypeI64 {
			m.Emit(target.LDR(target.X16, target.X25, int16(8*(size+j))))
		} else {
			word = m.box(v)
		}
		m.Emit(target.STR(word, target.X25, int16(8*j)))
	}
	m.Emit(target.STR(s.handle, target.X25, int16(8*n)))
	for j := n + 1; j < size+n; j++ {
		m.Emit(target.STR(target.XZR, target.X25, int16(8*j)))
	}
	m.Emit(target.SUBI(target.X24, target.X24, 1), target.BLabel(m.end))
}

// unwindTo writes this activation's frame of the image and leaves for its
// caller's pad, up to the root of the body s.prompt runs. Every activation up to
// it must have a pad, else the suspension falls back.
func (m *Machine) unwindTo(c compile.Suspend, s suspension) {
	m.Emit(
		target.CMP(s.next, target.X27), target.BCondLabel(target.OpBHI, c.Fallback),
		target.STR(s.prompt, Ctx, int16(jit.OffsetUnwind+jit.UnwindPrompt)),
		target.LDR(target.X16, Ctx, int16(jit.OffsetPrompt)),
		target.SUB(target.X16, target.X16, s.prompt),
		target.LSRI(target.X16, target.X16, log2(jit.SizeofPrompt)),
		target.SUBI(target.X16, target.X16, 1),
		target.STR(target.X16, Ctx, int16(jit.OffsetUnwind+jit.UnwindPrompts)),
	)
	m.pads(s.next, c.Fallback)
	j := m.depth(s.next)
	m.Emit(
		target.ADDI(target.X16, j, 1),
		target.STR(target.X16, Ctx, int16(jit.OffsetUnwind+jit.UnwindFrames)),
	)
	m.limit(c.Point.Base)
	m.count(s.handle, c.Fallback)
	m.Emit(
		target.CMPI(target.X17, 1), target.BCondLabel(target.OpBNE, s.prepare),
		target.LDR(target.X16, s.cont, int16(m.layout.Frames+jit.OffsetSliceCap)),
		target.CMP(target.X16, j), target.BCondLabel(target.OpBLS, s.prepare),
		target.LDR(target.X16, s.cont, int16(m.layout.Prompts+jit.OffsetSliceCap)),
		target.LDR(target.X17, Ctx, int16(jit.OffsetUnwind+jit.UnwindPrompts)),
		target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBCC, s.prepare),
	)
	frame := m.frame(s.cont, j)
	m.owned(frame, s.prepare)
	root := m.root(s.next)
	m.Emit(
		target.LDR(target.X16, Ctx, int16(jit.OffsetUnwind+jit.UnwindEnd)),
		target.SUB(target.X16, target.X16, root),
		target.LSRI(target.X16, target.X16, 3),
		target.LDR(target.X17, s.cont, int16(m.layout.Stack+jit.OffsetSliceCap)),
		target.CMP(target.X17, target.X16), target.BCondLabel(target.OpBCC, s.prepare),
	)
	m.word(s.cont, m.layout.Mark, uint64(c.Bit)+1)
	m.flush(c.Point)
	for j, v := range c.Params {
		if m.Type(v) != ssa.TypeI64 {
			m.Emit(target.STR(m.box(v), target.X25, int16(8*(c.Point.Base+j))))
		}
	}
	m.place(frame, root, c.Point)
	m.word(Ctx, jit.OffsetUnwind+jit.UnwindParams, uint64(len(c.Params)))
	m.Emit(target.BLabel(m.leaves()))
}

// pads falls back unless the return address of every record from this
// activation's caller up to next names a pad.
func (m *Machine) pads(next asm.VReg, fallback asm.Label) {
	walk, walked := m.Label(), m.Label()
	at := m.vreg()
	m.Emit(target.MOV(at, next))
	m.Bind(walk)
	m.Emit(
		target.CMP(at, target.X27), target.BCondLabel(target.OpBEQ, walked),
		target.LDR(target.X16, at, int16(jit.RecordPC)),
		target.LDR(target.W16, target.X16, 0),
	)
	m.Emit(target.LDI(target.X17, target.MarkMask)...)
	m.Emit(target.AND(target.X16, target.X16, target.X17))
	m.expect(target.MarkBits, fallback)
	m.Emit(target.ADDI(at, at, uint16(jit.SizeofRecord)), target.BLabel(walk))
	m.Bind(walked)
}

// limit stores the address past the activation's slots below base,
// Context.Unwind.End: where the image's slots end at a SUSPEND.
func (m *Machine) limit(base int) {
	m.Emit(target.LDI(target.X16, uint64(8*base))...)
	m.Emit(
		target.ADD(target.X16, target.X25, target.X16),
		target.STR(target.X16, Ctx, int16(jit.OffsetUnwind+jit.UnwindEnd)),
	)
}

// flush writes the values p holds, every reference among them owned, to their
// slots, boxed: what engine.frame does with an exit map. A promoted any
// local's slot still holds its entry word, whose reference it releases, as
// engine.writeback does.
func (m *Machine) flush(p *compile.Point) {
	for i, o := range p.Stack {
		m.Emit(target.STR(m.box(o.Value), target.X25, int16(8*(len(m.fn.Kinds)+i))))
	}
	for _, local := range p.Locals {
		slot := ssa.Slot{Space: ssa.SpaceLocal, Index: local.Index}
		if m.Slot(slot) == ssa.TypeRef && m.Type(local.Value) != ssa.TypeRef {
			m.releaseAt(target.X25, 8*local.Index)
		}
		m.Emit(target.STR(m.box(local.Value), target.X25, int16(8*local.Index)))
	}
}

// depth is the image index of the running activation's frame: its records past
// next, where the record of the body's root ends.
func (m *Machine) depth(next asm.VReg) asm.VReg {
	j := m.vreg()
	m.Emit(target.SUB(j, target.X27, next), target.LSRI(j, j, log2(jit.SizeofRecord)))
	return j
}

// root is the frame base of the body's root, whose record ends at next.
func (m *Machine) root(next asm.VReg) asm.VReg {
	fb := m.vreg()
	m.Emit(
		target.SUBI(fb, next, uint16(jit.SizeofRecord)),
		target.LDR(fb, fb, int16(jit.RecordFB)),
	)
	return fb
}

// frame is the address of frame j of cont's image.
func (m *Machine) frame(cont, j asm.VReg) asm.VReg {
	f := m.vreg()
	m.Emit(target.LDI(target.X16, uint64(m.layout.Frame.Size))...)
	m.Emit(
		target.MUL(target.X16, j, target.X16),
		target.LDR(f, cont, int16(m.layout.Frames)),
		target.ADD(f, f, target.X16),
	)
	return f
}

// owned branches to miss unless frame, a frame of an image, runs this function
// through its own reference, so its threaded code and upvals are already the
// function's.
func (m *Machine) owned(frame asm.VReg, miss asm.Label) {
	for _, at := range []uintptr{m.layout.Frame.Addr, m.layout.Frame.Ref} {
		m.Emit(target.LDR(target.X16, frame, int16(at)))
		m.expect(uint64(m.fn.Address), miss)
	}
}

// place writes frame's mark, its resume ip, and its base relative to root, the
// frame base of the body's root.
func (m *Machine) place(frame, root asm.VReg, p *compile.Point) {
	m.mark(frame, p)
	m.word(frame, m.layout.Frame.IP, uint64(p.IP))
	m.Emit(
		target.SUB(target.X16, target.X25, root),
		target.LSRI(target.X16, target.X16, 3),
		target.STR(target.X16, frame, int16(m.layout.Frame.BP)),
	)
}

// word stores the constant w at offset from base.
func (m *Machine) word(base asm.Reg, offset uintptr, w uint64) {
	m.Emit(target.LDI(target.X16, w)...)
	m.Emit(target.STR(target.X16, base, int16(offset)))
}

// mark writes p's mark to frame.
func (m *Machine) mark(frame asm.VReg, p *compile.Point) {
	m.Emit(target.LDI(target.X16, uint64(p.Mark))...)
	m.Emit(target.STRW(target.W16, frame, int16(m.layout.Frame.Mark)))
}

// log2 is the shift that divides by the power of two n.
func log2(n uintptr) uint8 {
	return uint8(bits.TrailingZeros64(uint64(n)))
}
