package arm64

import (
	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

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
// Go entry stub's loads, it rewinds the continuation the innermost jit.Prompt
// holds under the Context.Rewind values Go delivered at the frame base, as
// resume does, and calls the body through the rewind entry in the first record,
// past Enter's loads. It zeroes Context.Rewind first; an image rewind declines
// it leaves set and returns to Go before any write a reader sees.
func (m *Machine) Restore() asm.Label {
	label, decline := m.Label(), m.Label()
	m.Bind(label)
	count, handle := m.vreg(), m.vreg()
	m.pin()
	m.Emit(
		target.LDR(count, Ctx, int16(jit.OffsetRewind)),
		target.STR(target.XZR, Ctx, int16(jit.OffsetRewind)),
		target.SUBI(count, count, 1),
		target.LDR(target.X16, Ctx, int16(jit.OffsetPrompt)),
		target.SUBI(target.X16, target.X16, uint16(jit.SizeofPrompt)),
		target.LDR(handle, target.X16, int16(jit.PromptCont)),
	)
	i := m.admit(m.container(handle), m.fn.Address, decline)
	m.Emit(target.LSLI(target.X17, count, 3), target.ADD(target.X16, target.X16, target.X17))
	m.shift(i)
	m.raise(count)
	m.restore(i, 0)
	end := m.Label()
	m.Emit(target.BLabel(end))
	n := m.innermost(i)
	// Go pushed its prompt already.
	m.Emit(target.SUBI(n.slot, n.slot, uint16(jit.SizeofPrompt)))
	m.inner(i, n)
	m.Bind(end)
	m.Emit(target.BLabel(m.call))
	m.Bind(decline)
	m.Emit(target.MOVZ(target.X16, 1, 0), target.STR(target.X16, Ctx, int16(jit.OffsetRewind)), target.RET())
	return label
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
		m.Emit(target.BLabel(c.Stub))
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
// to the callee frame, as Interpreter.start does; a suspended one is rewound.
func (m *Machine) start(c compile.Resume) asm.VReg {
	deopt := m.Deopt(jit.ClassDeopt)
	slot := m.heap(m.Reg(c.Target))
	m.Emit(target.LDR(target.X16, slot, 0))
	m.expect(uint64(m.layout.Itab), deopt)
	cont := m.vreg()
	m.Emit(
		target.LDR(cont, slot, int16(jit.OffsetData)),
		target.LDR(target.X16, cont, int16(m.layout.Fn)), target.CBNZLabel(target.X16, deopt),
		target.LDRB(target.X16, cont, int16(m.layout.State)), target.CMPI(target.X16, uint16(m.layout.Fresh)),
	)
	if c.Tags == 0 {
		m.Emit(target.BCondLabel(target.OpBNE, deopt))
		code := m.body(c, cont, deopt)
		m.run(cont)
		return code
	}
	fresh, run := m.Label(), m.Label()
	m.Emit(
		target.BCondLabel(target.OpBEQ, fresh),
		target.CMPI(target.X16, uint16(m.layout.Suspended)), target.BCondLabel(target.OpBNE, deopt),
	)
	code := m.rewind(c, cont)
	m.Emit(target.BLabel(run))
	m.Bind(fresh)
	m.Emit(target.MOV(code, m.body(c, cont, deopt)))
	m.run(cont)
	m.Bind(run)
	return code
}

// body returns the entry of c.Callee, which the fresh continuation cont must
// hold.
func (m *Machine) body(c compile.Resume, cont asm.VReg, deopt asm.Label) asm.VReg {
	m.Emit(target.LDR(target.X16, cont, int16(m.layout.Held)))
	m.expect(uint64(c.Callee), deopt)
	return m.native(c.Call)
}

// run marks the fresh continuation cont running: the callee frame takes the
// reference it held.
func (m *Machine) run(cont asm.VReg) {
	m.Emit(target.LDI(target.X16, uint64(m.layout.Running))...)
	m.Emit(target.STRB(target.X16, cont, int16(m.layout.State)), target.STR(target.XZR, cont, int16(m.layout.Held)))
}

// pushPrompt pushes the jit.Prompt of c over the callee's record-to-be.
func (m *Machine) pushPrompt(c compile.Resume) {
	m.Emit(
		target.LDR(target.X16, Ctx, int16(jit.OffsetPrompt)),
		target.ADDI(target.X17, target.X27, uint16(jit.SizeofRecord)),
		target.STR(target.X17, target.X16, int16(jit.PromptNext)),
		target.STR(m.Reg(c.Target), target.X16, int16(jit.PromptCont)),
	)
	m.tags(target.X16, c)
	m.Emit(
		target.ADDI(target.X16, target.X16, uint16(jit.SizeofPrompt)),
		target.STR(target.X16, Ctx, int16(jit.OffsetPrompt)),
	)
}

// tags writes the tags c delivers and takes to the jit.Prompt at prompt.
func (m *Machine) tags(prompt asm.Reg, c compile.Resume) {
	m.Emit(target.LDI(target.X17, c.Tags)...)
	takes := asm.Reg(target.X17)
	if c.Takes != c.Tags {
		takes = m.vreg()
		m.Emit(target.LDI(takes, c.Takes)...)
	}
	m.Emit(target.STP(target.X17, takes, prompt, int16(jit.PromptTags)))
}

// finish ends c once the callee returned or, when c delivers tags, suspended to
// its prompt, which it pops. The interpreter resumes at Join, with every result
// in the slots of the callee frame.
func (m *Machine) finish(c compile.Resume) {
	if prompts(c) {
		m.Emit(
			target.LDR(target.X16, Ctx, int16(jit.OffsetPrompt)),
			target.SUBI(target.X16, target.X16, uint16(jit.SizeofPrompt)),
			target.STR(target.X16, Ctx, int16(jit.OffsetPrompt)),
		)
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
	m.Emit(target.BLabel(merge))
	m.join(c.Call)
	m.Bind(merge)
}

// prompts reports whether c runs under a prompt native code pushes: its body
// may suspend to it.
func prompts(c compile.Resume) bool {
	return c.Tags != 0 || c.Point != nil
}

// deliver sets the results and the selector of c, whose popped prompt is at
// X16: a return consumes the continuation, a suspension hands over the values
// of one clause, and either leaves the values of every path not taken zero. A
// suspension of a shared handle left a new one in the prompt (engine.prepare),
// so the target is what the prompt holds.
func (m *Machine) deliver(c compile.Resume) {
	suspended, merge := m.Label(), m.Label()
	m.Emit(target.LDR(m.Reg(c.Target), target.X16, int16(jit.PromptCont)))
	cont := m.container(m.Reg(c.Target))
	m.Emit(
		target.LDRB(target.X16, cont, int16(m.layout.State)), target.CMPI(target.X16, uint16(m.layout.Suspended)),
		target.BCondLabel(target.OpBEQ, suspended),
	)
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
	m.Emit(target.BLabel(merge))

	m.joinAll(c)
	m.Emit(target.BLabel(merge))

	m.Bind(suspended)
	for i, cl := range c.Clauses {
		next := m.Label()
		if i < len(c.Clauses)-1 {
			m.Emit(target.LDR(target.X16, cont, int16(m.layout.Mark)))
			m.expect(uint64(cl.Bit)+1, next)
		}
		m.zero(c.Results)
		for j, other := range c.Clauses {
			if j != i {
				m.zero(other.Values)
			}
		}
		m.loads(cl.Values, c.Base)
		m.Const(m.Reg(c.Selector), uint64(i))
		m.Emit(target.BLabel(merge))
		m.Bind(next)
	}
	m.Bind(merge)
}

// consume ends the continuation of c, whose body returned: it releases the
// callee frame's reference to the callee, as Interpreter.leave does, and an
// owned handle, as Interpreter.finish does.
func (m *Machine) consume(c compile.Resume) {
	callee := m.vreg()
	m.Const(callee, uint64(types.BoxRef(c.Callee)))
	m.release(callee)
	cont := m.container(m.Reg(c.Target))
	m.Emit(target.LDI(target.X16, uint64(m.layout.Consumed))...)
	m.Emit(target.STRB(target.X16, cont, int16(m.layout.State)))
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

// rewind copies the image of the suspended continuation cont in under the
// values c resumes it with, marks it running, and returns the rewind entry of
// its first frame.
func (m *Machine) rewind(c compile.Resume, cont asm.VReg) asm.VReg {
	i := m.admit(cont, c.Callee, c.Stub)
	m.Emit(target.ADDI(target.X16, target.X16, uint16(8*(c.Base+len(c.Args)))))
	m.shift(i)
	for j := len(c.Args) - 1; j >= 0; j-- {
		at := int16(8 * (c.Base + j))
		m.Emit(target.LDR(target.X17, target.X25, at), target.STR(target.X17, target.X16, at))
	}
	m.restore(i, c.Base)
	end := m.Label()
	m.Emit(target.BLabel(end))
	m.inner(i, m.innermost(i))
	m.Bind(end)
	return i.code
}

// admit checks the image of cont and leaves the end of its slots, copied to
// this frame's base, in X16. It has frames, the first of which runs callee
// through callee's own reference, which every image's root frame owns and
// consume releases (a frame whose reference is a function runs that function).
// Each frame's resume point has a rewind entry (Context.Resumes), which admit
// writes to the frame's record-to-be, past the one Context.Next names. And the
// records fit below Context.Edge; the call checked room for one already.
func (m *Machine) admit(cont asm.VReg, callee int, miss asm.Label) image {
	i := image{cont: cont, miss: miss, nested: m.Label(), checked: m.Label()}
	frames, depth, record, table, code, size := m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg()
	i.depth, i.code, i.size = depth, code, size
	roomy, frame := m.Label(), m.Label()
	m.Emit(
		target.LDR(depth, cont, int16(m.layout.Frames+jit.OffsetSliceLen)), target.CBZLabel(depth, miss),
		target.CMPI(depth, 1), target.BCondLabel(target.OpBEQ, roomy),
		target.LSLI(target.X16, depth, log2(jit.SizeofRecord)),
		target.ADD(target.X16, target.X27, target.X16),
		target.LDR(target.X17, Ctx, int16(jit.OffsetEdge)),
		target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBHI, miss),
	)
	m.Bind(roomy)
	m.Emit(target.LDR(target.X16, cont, int16(m.layout.Prompts+jit.OffsetSliceLen)), target.CBNZLabel(target.X16, i.nested))
	m.Bind(i.checked)
	m.Emit(
		target.LDR(frames, cont, int16(m.layout.Frames)),
		target.LDR(target.X16, frames, int16(m.layout.Frame.Ref)),
	)
	m.expect(uint64(callee), miss)
	m.Emit(target.MOV(record, target.X27), target.LDR(table, Ctx, int16(jit.OffsetResumes)))
	m.Bind(frame)
	m.Emit(
		target.LDR(target.W17, frames, int16(m.layout.Frame.Mark)),
		target.ANDI(target.X16, target.X17, jit.Rewinds-1),
		target.LSLI(target.X16, target.X16, 3),
		target.ADD(target.X16, table, target.X16),
		target.LDR(code, target.X16, 0),
		target.CBZLabel(code, miss),
	)
	m.named(code)
	m.Emit(
		target.LDR(target.W17, frames, int16(m.layout.Frame.Mark)),
		target.CMP(target.W16, target.W17), target.BCondLabel(target.OpBNE, miss),
		target.STR(code, record, int16(jit.RecordEntry)),
		target.ADDI(record, record, uint16(jit.SizeofRecord)),
		target.ADDI(frames, frames, uint16(m.layout.Frame.Size)),
		target.SUBSI(depth, depth, 1), target.BCondLabel(target.OpBNE, frame),
		target.LDR(code, target.X27, int16(jit.RecordEntry)),
		target.CBZLabel(code, miss),
		target.LDR(size, cont, int16(m.layout.Stack+jit.OffsetSliceLen)),
		target.LSLI(target.X17, size, 3),
		target.ADD(target.X16, target.X25, target.X17),
	)
	return i
}

// named loads into W16 the mark the rewind entry at code names, whose two
// MARKs carry its halves, the low one first.
func (m *Machine) named(code asm.VReg) {
	m.Emit(
		target.LDR(target.X16, code, 0),
		target.LSRI(target.X17, target.X16, 37), target.ANDI(target.X17, target.X17, 0xFFFF),
		target.LSRI(target.X16, target.X16, 5), target.ANDI(target.X16, target.X16, 0xFFFF),
		target.LSLI(target.X17, target.X17, 16), target.ORR(target.X16, target.X16, target.X17),
	)
}

// shift misses unless X16, where the slots of image i and the values under it
// end, is below Context.Top. It leaves in X16 this frame's base moved up by the
// image's size: a value moves from its offset from X25 to the same one from X16.
func (m *Machine) shift(i image) {
	m.Emit(
		target.LDR(target.X17, Ctx, int16(jit.OffsetTop)),
		target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBHI, i.miss),
		target.LSLI(target.X17, i.size, 3),
		target.ADD(target.X16, target.X25, target.X17),
	)
}

// restore copies the slots of image i to base and marks its continuation
// running, with no image.
func (m *Machine) restore(i image, base int) {
	data := m.vreg()
	loop, done := m.Label(), m.Label()
	m.Emit(target.LDR(data, i.cont, int16(m.layout.Stack)), target.ADDI(target.X16, target.X25, uint16(8*base)))
	m.Bind(loop)
	m.Emit(
		target.CBZLabel(i.size, done),
		target.LDR(target.X17, data, 0), target.STR(target.X17, target.X16, 0),
		target.ADDI(data, data, 8), target.ADDI(target.X16, target.X16, 8), target.SUBI(i.size, i.size, 1),
		target.BLabel(loop),
	)
	m.Bind(done)
	m.Emit(
		target.STR(target.XZR, i.cont, int16(m.layout.Stack+jit.OffsetSliceLen)),
		target.STR(target.XZR, i.cont, int16(m.layout.Frames+jit.OffsetSliceLen)),
		target.STR(target.XZR, i.cont, int16(m.layout.Prompts+jit.OffsetSliceLen)),
	)
	m.Emit(target.LDI(target.X16, uint64(m.layout.Running))...)
	m.Emit(target.STRB(target.X16, i.cont, int16(m.layout.State)))
}

// innermost starts the check of image i's inner prompts, X16 of them: fewer
// than its frames, as a live prompt's body holds a record, which keeps every
// jit.Prompt they become inside Context.Prompts. slot is where a resumer that
// has not pushed its own prompt pushes it.
func (m *Machine) innermost(i image) nested {
	m.Bind(i.nested)
	n := nested{at: m.vreg(), slot: m.vreg(), left: m.vreg(), frame: m.vreg()}
	m.Emit(
		target.CMP(target.X16, i.depth), target.BCondLabel(target.OpBCS, i.miss),
		target.MOV(n.left, target.X16),
		target.LDR(n.at, i.cont, int16(m.layout.Prompts)),
		target.LDR(n.slot, Ctx, int16(jit.OffsetPrompt)),
	)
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
	m.Emit(
		target.ADDI(n.slot, n.slot, uint16(jit.SizeofPrompt)),
		target.LDR(n.frame, n.at, int16(m.layout.Prompt.FP)),
		target.CBZLabel(n.frame, i.miss),
		target.CMP(n.frame, i.depth), target.BCondLabel(target.OpBCS, i.miss),
	)
	m.Emit(target.LDI(target.X16, uint64(m.layout.Frame.Size))...)
	m.Emit(
		target.MUL(n.frame, n.frame, target.X16),
		target.LDR(target.X16, i.cont, int16(m.layout.Frames)),
		target.ADD(n.frame, n.frame, target.X16),
		target.LDR(target.X16, n.frame, int16(m.layout.Frame.Addr)),
		target.LDR(target.X17, n.frame, int16(m.layout.Frame.Ref)),
		target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBNE, i.miss),
		target.LDRB(target.X17, n.frame, int16(m.layout.Frame.Release)), target.CBZLabel(target.X17, i.miss),
		target.LDR(target.X16, n.at, int16(m.layout.Prompt.Cont)),
	)
	m.Emit(target.LDI(target.X17, types.Mark(types.KindRef))...)
	m.Emit(
		target.ORR(target.X16, target.X16, target.X17),
		target.STR(target.X16, n.slot, int16(jit.PromptCont)),
		target.ADDI(n.at, n.at, uint16(m.layout.Prompt.Size)),
		target.SUBSI(n.left, n.left, 1), target.BCondLabel(target.OpBNE, loop),
		target.BLabel(i.checked),
	)
}

// raise moves the count values Go delivered up to the base in X16, past themselves when
// the image is smaller: the last first.
func (m *Machine) raise(count asm.VReg) {
	value := m.vreg()
	move, moved := m.Label(), m.Label()
	m.Bind(move)
	m.Emit(
		target.CBZLabel(count, moved),
		target.SUBI(count, count, 1),
		target.LSLI(target.X17, count, 3),
		target.ADD(value, target.X25, target.X17),
		target.LDR(value, value, 0),
		target.ADD(target.X17, target.X16, target.X17),
		target.STR(value, target.X17, 0),
		target.BLabel(move),
	)
	m.Bind(moved)
}
