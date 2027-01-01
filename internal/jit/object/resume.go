package object

import (
	"math/bits"

	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

// image is a suspended continuation's image on its way back into frames.
type image struct {
	// cont is the continuation, size the slots of its image, depth its frames,
	// prompts its inner prompts, and code the rewind entry of its first frame.
	// up is this frame's base moved up by size: a value under the image moves
	// from its offset from the base to the same one from up.
	cont, size, depth, prompts, code, up asm.VReg
	// miss is taken, before any write a reader sees, for an image native code
	// does not rewind. nested checks the inner prompts of one that has any,
	// out of line, and goes on at checked.
	miss, nested, checked asm.Label
}

// Rewind restores the continuation the innermost jit.Prompt holds under the
// Context.Rewind values Go delivered at the frame base, as resume does, for the
// caller to enter by the Entry of the first record. It zeroes Context.Rewind
// first; an image it declines it sets it for again, before any write a reader
// sees, and branches to declined.
func (l *Lowering) Rewind(declined asm.Label) {
	miss, end := l.Label(), l.Label()
	count := l.context(jit.OffsetRewind)
	l.Store(l.Context(jit.OffsetRewind), asm.Imm(0))
	l.Sub(count, count, asm.Imm(1))
	i := l.guardImage(l.Container(l.load(l.topPrompt(), jit.PromptCont)), l.fn.Address, miss)
	top := l.word()
	l.Shl(top, count, asm.Imm(3))
	l.Add(top, top, i.up)
	l.below(top, miss)
	l.lift(i.up, count)
	l.copyImage(i, 0)
	l.Jump(end)
	l.Bind(i.nested)
	// Go pushed its prompt already.
	prompt := l.context(jit.OffsetPrompt)
	l.Sub(prompt, prompt, asm.Imm(jit.SizeofPrompt))
	l.inner(i, prompt)

	l.Bind(miss)
	l.Store(l.Context(jit.OffsetRewind), asm.Imm(1))
	l.Jump(declined)
	l.Bind(end)
}

// resume resumes a continuation. Native code does it when it knows the function
// of the continuation's body: the callee frame then starts with the arguments
// of a fresh one, or with the image of a suspended one under the values it is
// resumed with.
func (l *Lowering) resume(op ssa.Operation) {
	c, ok := l.Resume(op)
	if !ok || !l.Fits(c.Call) {
		return
	}
	if op.Shape.Function == 0 {
		l.Pass(c.Call)
		l.Jump(c.Stub)
		l.joinAll(c)
		return
	}
	safepoint, resume := l.Safepoint()
	l.Pass(c.Call)
	l.Room(c.Call, safepoint, resume)
	code := l.resumeTarget(c)
	if prompts(c) {
		l.pushPrompt(c)
	}
	l.Transfer(c.Call, code)
	l.endResume(c)
	l.unwindingBody(c)
}

// resumeTarget deopts unless the target of c is a guest continuation over c.Callee,
// fresh or, when c delivers tags, suspended, and returns the code the call
// enters. A fresh one is marked running, and its reference to the callee moves
// to the callee frame, as Interpreter.start does; a suspended one is restored.
func (l *Lowering) resumeTarget(c compile.Resume) asm.VReg {
	layout, deopt := l.fn.Continuation, l.Deopt(jit.ClassDeopt)
	slot := l.Heap(l.Reg(c.Target))
	l.Expect(slot, layout.Itab, deopt)
	cont := l.Data(slot)
	// A continuation over a host body deopts.
	l.JumpIf(ssa.CondNE, l.load(cont, layout.Fn), asm.Imm(0), deopt)
	state := l.state(cont)
	if c.Tags == 0 {
		l.JumpIf(ssa.CondNE, state, asm.Imm(layout.Fresh), deopt)
		return l.start(c, cont, deopt)
	}
	fresh, run := l.Label(), l.Label()
	l.JumpIf(ssa.CondEQ, state, asm.Imm(layout.Fresh), fresh)
	l.JumpIf(ssa.CondNE, state, asm.Imm(layout.Suspended), deopt)
	code := l.restore(c, cont)
	l.Jump(run)
	l.Bind(fresh)
	l.Move(code, l.start(c, cont, deopt))
	l.Bind(run)
	return code
}

// start returns the entry of c.Callee, which the fresh continuation cont must
// hold, and marks cont running: the callee frame takes the reference it held.
func (l *Lowering) start(c compile.Resume, cont asm.VReg, deopt asm.Label) asm.VReg {
	layout := l.fn.Continuation
	l.expect(l.load(cont, layout.Held), uint64(c.Callee), deopt)
	code := l.Native(c.Call)
	l.setState(cont, layout.Running)
	l.Store(At(cont, layout.Held), asm.Imm(0))
	return code
}

// pushPrompt pushes the jit.Prompt of c over the callee's record-to-be.
func (l *Lowering) pushPrompt(c compile.Resume) {
	prompt, next := l.context(jit.OffsetPrompt), l.word()
	l.Add(next, l.Next(), asm.Imm(jit.SizeofRecord))
	l.Store(At(prompt, jit.PromptNext), next)
	l.Store(At(prompt, jit.PromptCont), l.Reg(c.Target))
	l.Store(At(prompt, jit.PromptTags), asm.Imm(c.Tags))
	l.Store(At(prompt, jit.PromptTakes), asm.Imm(c.Takes))
	l.Add(prompt, prompt, asm.Imm(jit.SizeofPrompt))
	l.Store(l.Context(jit.OffsetPrompt), prompt)
}

// endResume ends c once the callee returned or, when c delivers tags, suspended
// to its prompt, which it pops. The interpreter resumes at Join, with every
// result in the slots of the callee frame.
func (l *Lowering) endResume(c compile.Resume) {
	var prompt asm.VReg
	if prompts(c) {
		prompt = l.topPrompt()
		l.Store(l.Context(jit.OffsetPrompt), prompt)
	}
	if c.Tags != 0 {
		l.receive(c, prompt)
		return
	}
	l.consume(c)
	if len(c.Registers) == 0 {
		l.joinAll(c)
		return
	}
	merge := l.Label()
	l.take(c)
	l.Jump(merge)
	l.joinAll(c)
	l.Bind(merge)
}

// prompts reports whether c runs under a prompt native code pushes: its body
// may suspend to it.
func prompts(c compile.Resume) bool {
	return c.Tags != 0 || c.Point != nil
}

// receive sets the results and the selector of c, which popped prompt: a return
// consumes the continuation, a suspension hands over the values of one clause,
// and either leaves the values of every path not taken zero. A suspension of a
// shared handle left a new one in the prompt (engine.prepare), so the target is
// what the prompt holds.
func (l *Lowering) receive(c compile.Resume, prompt asm.VReg) {
	suspended, merge, target := l.Label(), l.Label(), l.Reg(c.Target)
	l.Load(target, At(prompt, jit.PromptCont))
	cont := l.Container(target)
	l.JumpIf(ssa.CondEQ, l.state(cont), asm.Imm(l.fn.Continuation.Suspended), suspended)
	l.deliverReturn(c)
	l.Jump(merge)

	l.joinAll(c)
	l.Jump(merge)

	l.Bind(suspended)
	l.deliverClauses(c, cont, merge)
	l.Bind(merge)
}

// deliverReturn consumes the continuation of c and sets its results, the
// clauses' values zero.
func (l *Lowering) deliverReturn(c compile.Resume) {
	l.consume(c)
	if len(c.Registers) == 0 {
		l.loads(c.Results, c.Base)
	} else {
		l.take(c)
	}
	for _, cl := range c.Clauses {
		l.zero(cl.Values)
	}
	l.Const(l.Reg(c.Selector), uint64(len(c.Clauses)))
}

// deliverClauses sets the values of the clause of the tag cont suspended with,
// the results and every other clause's zero, and branches to merge.
func (l *Lowering) deliverClauses(c compile.Resume, cont asm.VReg, merge asm.Label) {
	for i, cl := range c.Clauses {
		next := l.Label()
		if i < len(c.Clauses)-1 {
			l.expect(l.load(cont, l.fn.Continuation.Mark), uint64(cl.Bit)+1, next)
		}
		l.zero(c.Results)
		for j, other := range c.Clauses {
			if j != i {
				l.zero(other.Values)
			}
		}
		l.loads(cl.Values, c.Base)
		l.Const(l.Reg(c.Selector), uint64(i))
		l.Jump(merge)
		l.Bind(next)
	}
}

// consume ends the continuation of c, whose body returned: it releases the
// callee frame's reference to the callee, as Interpreter.leave does, and an
// owned handle, as Interpreter.finish does.
func (l *Lowering) consume(c compile.Resume) {
	l.Drop(l.literal(uint64(types.BoxRef(c.Callee))))
	l.setState(l.Container(l.Reg(c.Target)), l.fn.Continuation.Consumed)
	if c.Owned {
		l.Drop(l.Reg(c.Target))
	}
}

// joinAll is where the interpreter resumes c, whose results and clauses' values
// it leaves in the slots of the callee frame, and loads them.
func (l *Lowering) joinAll(c compile.Resume) {
	l.Bind(c.Join)
	l.loads(c.Results, c.Base)
	for _, cl := range c.Clauses {
		l.loads(cl.Values, c.Base)
	}
}

// take moves the register results of c into its values.
func (l *Lowering) take(c compile.Resume) {
	for i, v := range c.Results {
		l.Take(l.Reg(v), i)
	}
}

// loads loads vs from the slots at base.
func (l *Lowering) loads(vs []ssa.Value, base int) {
	for i, v := range vs {
		l.Load(l.Reg(v), l.Frame(base+i))
	}
}

func (l *Lowering) zero(vs []ssa.Value) {
	for _, v := range vs {
		l.Const(l.Reg(v), 0)
	}
}

// restore copies the image of the suspended continuation cont in under the
// values c resumes it with, marks it running, and returns the rewind entry of
// its first frame.
func (l *Lowering) restore(c compile.Resume, cont asm.VReg) asm.VReg {
	end, top := l.Label(), l.word()
	i := l.guardImage(cont, c.Callee, c.Stub)
	l.Locate(top, At(i.up, uintptr(8*(c.Base+len(c.Args)))))
	l.below(top, i.miss)
	// The last value first.
	for j := len(c.Args) - 1; j >= 0; j-- {
		value := l.word()
		l.Load(value, l.Frame(c.Base+j))
		l.Store(At(i.up, uintptr(8*(c.Base+j))), value)
	}
	l.copyImage(i, c.Base)
	l.Jump(end)
	l.Bind(i.nested)
	l.inner(i, l.context(jit.OffsetPrompt))
	l.Bind(end)
	return i.code
}

// guardImage checks the image of cont. It has frames, the first of which runs
// callee through callee's own reference, which every image's root frame owns and
// consume releases (a frame whose reference is a function runs that function).
// Each frame's resume point has a rewind entry (Context.Resumes), which guardImage
// writes to the frame's record-to-be, past the one Context.Next names. And the
// records fit below Context.Edge; the call checked room for one already.
func (l *Lowering) guardImage(cont asm.VReg, callee int, miss asm.Label) image {
	layout := l.fn.Continuation
	i := image{cont: cont, miss: miss, nested: l.Label(), checked: l.Label()}
	i.depth = l.load(cont, layout.Frames+jit.OffsetSliceLen)
	l.fitRecords(i)
	// An image with inner prompts is checked out of line.
	i.prompts = l.load(cont, layout.Prompts+jit.OffsetSliceLen)
	l.JumpIf(ssa.CondNE, i.prompts, asm.Imm(0), i.nested)
	l.Bind(i.checked)
	frames := l.load(cont, layout.Frames)
	l.expect(l.load(frames, layout.Frame.Ref), uint64(callee), miss)
	i.code = l.entries(i, frames)
	i.size, i.up = l.load(cont, layout.Stack+jit.OffsetSliceLen), l.word()
	l.Shl(i.up, i.size, asm.Imm(3))
	l.Add(i.up, i.up, l.Frame(0).Base)
	return i
}

// fitRecords misses unless image i has frames and its records fit below
// Context.Edge.
func (l *Lowering) fitRecords(i image) {
	roomy, end := l.Label(), l.word()
	l.JumpIf(ssa.CondEQ, i.depth, asm.Imm(0), i.miss)
	l.JumpIf(ssa.CondEQ, i.depth, asm.Imm(1), roomy)
	l.Shl(end, i.depth, asm.Imm(log2(jit.SizeofRecord)))
	l.Add(end, end, l.Next())
	l.JumpIf(ssa.CondUGT, end, l.context(jit.OffsetEdge), i.miss)
	l.Bind(roomy)
}

// entries writes the rewind entry of each frame of image i to its record, and
// returns the first's. It misses a frame that has none or bears another mark
// than the entry its mark leads to. It counts i.depth down.
func (l *Lowering) entries(i image, frames asm.VReg) asm.VReg {
	layout, loop := l.fn.Continuation.Frame, l.Label()
	first, record, table := l.Next(), l.word(), l.context(jit.OffsetResumes)
	l.Locate(record, At(first, 0))
	l.Bind(loop)
	mark, slot, code, named := l.loadN(At(frames, layout.Mark), 4), l.word(), l.word(), l.word()
	l.And(slot, mark, asm.Imm(jit.Rewinds-1))
	l.Load(code, Address{Base: table, Index: slot})
	l.JumpIf(ssa.CondEQ, code, asm.Imm(0), i.miss)
	l.ReadMark(named, code)
	l.JumpIf(ssa.CondNE, named, mark, i.miss)
	l.Store(At(record, jit.RecordEntry), code)
	l.Add(record, record, asm.Imm(jit.SizeofRecord))
	l.Add(frames, frames, asm.Imm(layout.Size))
	l.Sub(i.depth, i.depth, asm.Imm(1))
	l.JumpIf(ssa.CondNE, i.depth, asm.Imm(0), loop)
	return l.load(first, jit.RecordEntry)
}

// below branches to miss when end lies above Context.Top.
func (l *Lowering) below(end asm.VReg, miss asm.Label) {
	l.JumpIf(ssa.CondUGT, end, l.context(jit.OffsetTop), miss)
}

// lift moves the count values at the frame base to up, past themselves when the
// image is smaller: the last first.
func (l *Lowering) lift(up, count asm.VReg) {
	move, moved, value := l.Label(), l.Label(), l.word()
	from := l.Frame(0)
	from.Index = count
	l.Bind(move)
	l.JumpIf(ssa.CondEQ, count, asm.Imm(0), moved)
	l.Sub(count, count, asm.Imm(1))
	l.Load(value, from)
	l.Store(Address{Base: up, Index: count}, value)
	l.Jump(move)
	l.Bind(moved)
}

// copyImage copies the slots of image i to base and marks its continuation
// running, with no image. The rewind entries build its frames and prompts.
func (l *Lowering) copyImage(i image, base int) {
	layout, to := l.fn.Continuation, l.word()
	l.Locate(to, l.Frame(base))
	l.copy(i.size, l.load(i.cont, layout.Stack), to)
	for _, slice := range []uintptr{layout.Stack, layout.Frames, layout.Prompts} {
		l.Store(At(i.cont, slice+jit.OffsetSliceLen), asm.Imm(0))
	}
	l.setState(i.cont, layout.Running)
}

// copy moves n words from from to to, counting n down and advancing both.
func (l *Lowering) copy(n, from, to asm.VReg) {
	copying, copied, word := l.Label(), l.Label(), l.word()
	l.Bind(copying)
	l.JumpIf(ssa.CondEQ, n, asm.Imm(0), copied)
	l.Load(word, At(from, 0))
	l.Store(At(to, 0), word)
	l.Add(from, from, asm.Imm(8))
	l.Add(to, to, asm.Imm(8))
	l.Sub(n, n, asm.Imm(1))
	l.Jump(copying)
	l.Bind(copied)
}

// inner checks the inner prompts of image i: fewer than its frames, as a live
// prompt's body holds a record, which keeps every jit.Prompt they become inside
// Context.Prompts. The frame of each, the root of its body, lies above the first
// and owns a reference to its function, the Callee of the first rewind entry
// (Context.Resumes) keyed by its resumer's ip. inner leaves each prompt's handle
// in the jit.Prompt past slot it becomes, which the resumer's rewind entry
// pushes: slot is where a resumer that has not pushed its own prompt pushes it.
func (l *Lowering) inner(i image, slot asm.VReg) {
	layout, loop := l.fn.Continuation, l.Label()
	l.JumpIf(ssa.CondUGE, i.prompts, i.depth, i.miss)
	at := l.load(i.cont, layout.Prompts)
	l.Bind(loop)
	l.Add(slot, slot, asm.Imm(jit.SizeofPrompt))
	index := l.load(at, layout.Prompt.FP)
	l.JumpIf(ssa.CondEQ, index, asm.Imm(0), i.miss)
	l.JumpIf(ssa.CondUGE, index, i.depth, i.miss)
	l.JumpIf(ssa.CondEQ, l.loadN(At(l.frameAt(i.cont, index), layout.Frame.Release), 1), asm.Imm(0), i.miss)
	handle := l.load(at, layout.Prompt.Cont)
	l.Tag(handle, types.KindRef)
	l.Store(At(slot, jit.PromptCont), handle)
	l.Add(at, at, asm.Imm(layout.Prompt.Size))
	l.Sub(i.prompts, i.prompts, asm.Imm(1))
	l.JumpIf(ssa.CondNE, i.prompts, asm.Imm(0), loop)
	l.Jump(i.checked)
}

// frameAt is the address of frame j of cont's image.
func (l *Lowering) frameAt(cont, j asm.VReg) asm.VReg {
	layout, f := l.fn.Continuation, l.word()
	l.Mul(f, j, l.literal(uint64(layout.Frame.Size)))
	l.Add(f, f, l.load(cont, layout.Frames))
	return f
}

// topPrompt is the address of the innermost jit.Prompt.
func (l *Lowering) topPrompt() asm.VReg {
	prompt := l.context(jit.OffsetPrompt)
	l.Sub(prompt, prompt, asm.Imm(jit.SizeofPrompt))
	return prompt
}

// context is the word of the Context at offset.
func (l *Lowering) context(offset uintptr) asm.VReg {
	v := l.word()
	l.Load(v, l.Context(offset))
	return v
}

// log2 is the shift that divides by the power of two n.
func log2(n uintptr) int {
	return bits.TrailingZeros64(uint64(n))
}
