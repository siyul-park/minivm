package interp

import (
	"slices"

	"github.com/siyul-park/minivm/instr"
	compiled "github.com/siyul-park/minivm/internal/threaded"
	"github.com/siyul-park/minivm/types"
)

// A continuation whose frames all run register code is resumed and suspended
// without exact code: its image keeps the registers, and the values that cross
// move from register to register. What these handlers do not take leaves every
// word as it is to regExec, which runs the exact handler.

// crossing bounds the values a register handler carries over a switch.
const crossing = 4

// regResume resumes the continuation on top of the node's operands, or else
// runs the exact RESUME, which delivers to the frame past it or at the clause
// it takes.
func regResume(n *node, i *Interpreter) *node {
	i.fr.clause = 0
	if n.src.Form.Code == instr.RESUME {
		if next := i.enterContinuation(n); next != nil {
			return next
		}
	}
	// The plan counts the values by the handle's static type, which a verified
	// program need not keep: a continuation of other counts leaves register
	// code.
	takes := n.src.Takes
	if ref := i.regs.get(n.a + uint16(len(takes)-1)); ref.IsRef() {
		c, ok := i.heap.At(ref.Ref()).(*Continuation)
		if ok && (c.state == fresh || c.state == suspended) && !c.fits(i.tags, n.src.Form.Code == instr.RESUME_THROW, len(takes)-1, len(n.src.Gives)) {
			return i.depart(n)
		}
	}
	return regExec(n, i)
}

// regSuspend suspends to the innermost prompt, or else runs the exact SUSPEND.
func regSuspend(n *node, i *Interpreter) *node {
	if next := i.leaveContinuation(n); next != nil {
		return next
	}
	return regExec(n, i)
}

// enterContinuation is the node the suspended continuation runs on at, and nil
// when exact code has to resume it.
func (i *Interpreter) enterContinuation(n *node) *node {
	f := i.fr
	takes := n.src.Takes
	count := len(takes) - 1
	ref := i.regs.get(n.a + uint16(count))
	if count > crossing || !ref.IsRef() {
		return nil
	}
	addr := ref.Ref()
	c, ok := i.heap.At(addr).(*Continuation)
	if !ok || c.state != suspended || c.Fn != nil || c.cursor != nil || len(c.frames) == 0 || len(c.prompts) != 0 || i.fp+len(c.frames) > len(i.frames) {
		return nil
	}
	for k := range c.frames {
		if c.frames[k].routine == nil {
			return nil
		}
	}
	// The top frame stands at the SUSPEND whose values these are.
	top := &c.frames[len(c.frames)-1]
	base := f.bp + f.routine.slots + n.src.Low
	at := top.at
	if at.src.Form.Op != compiled.OpSuspend || !slices.Equal(at.src.Gives, takes[:count]) ||
		base+len(c.stack)+count > len(i.stack) || base+top.bp+top.routine.size > len(i.stack) {
		return nil
	}

	var words [crossing]types.Boxed
	for k := range count {
		words[k] = i.regs.get(n.a + uint16(k))
	}
	f.at, f.phase, f.ip, f.code = n, waiting, n.src.IP+int(n.width), f.routine.resume
	size := len(c.stack)
	i.splice(c, n.x.clause, addr, base)
	copy(i.stack[base+size:], words[:count])
	i.sp = base + size + count
	c.frames, c.stack, c.prompts = c.frames[:0], c.stack[:0], c.prompts[:0]
	c.state = running

	h := &i.frames[i.fp-1]
	h.phase = standing
	i.fr, i.regs = h, i.frameWindow(h.bp)
	return h.at.next
}

// leaveContinuation is the node the resumer runs on at after the suspension,
// and nil when exact code has to suspend.
func (i *Interpreter) leaveContinuation(n *node) *node {
	k := len(i.prompts) - 1
	if k < 0 {
		return nil
	}
	p := i.prompts[k]
	takes := n.src.Takes
	if p.clause == nil || p.fp < i.floor || p.fp < 1 || p.cont == 0 || len(takes) > crossing {
		return nil
	}
	resumer := &i.frames[p.fp-1]
	if resumer.routine == nil || resumer.at.src.Form.Op != compiled.OpResume {
		return nil
	}
	clause := p.clause.find(i, i.tags[n.src.Imm])
	if clause < 0 || i.heap.Count(p.cont) != 1 {
		return nil
	}
	m := resumer.at
	// The clause takes the params and the handle.
	gives := m.x.gives[clause]
	if len(gives) != len(takes)+1 || !slices.Equal(gives[:len(takes)], takes) {
		return nil
	}
	for at := p.fp; at < i.fp; at++ {
		if i.frames[at].routine == nil {
			return nil
		}
	}
	c, ok := i.heap.At(p.cont).(*Continuation)
	if !ok || c.Fn != nil {
		return nil
	}

	f := i.fr
	var words [crossing]types.Boxed
	for j := range takes {
		words[j] = i.regs.get(n.a + uint16(j))
	}
	f.at, f.phase, f.code = n, waiting, f.routine.resume
	f.ip = n.src.IP + int(n.width)
	i.capture(c, p, k, f.bp+f.routine.slots+n.src.Low)
	i.prompts = i.prompts[:k]
	i.fp = p.fp
	c.state, c.tag, c.mark = suspended, i.tags[n.src.Imm], 0

	window := i.frameWindow(resumer.bp)
	for j := range takes {
		window.set(m.dst+uint16(j), words[j])
	}
	window.set(m.dst+uint16(len(takes)), types.BoxRef(p.cont))
	resumer.phase = standing
	i.fr, i.regs = resumer, window
	i.sp = p.sp + len(takes) + 1
	return m.x.table[clause]
}
