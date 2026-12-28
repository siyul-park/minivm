package interp

import (
	"slices"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/register"
	"github.com/siyul-park/minivm/types"
)

// A continuation whose frames all run register code is resumed and suspended
// without stack code: its image keeps the registers, and the values that cross
// move from register to register. What these handlers do not take leaves every
// word as it is to regExec, which runs the stack handler.

// crossing bounds the values a register handler carries over a switch.
const crossing = 4

// regResume resumes the continuation on top of the node's operands, or else
// runs the stack RESUME, which delivers to the frame past it or at the clause
// it takes.
func regResume(n *node, i *Interpreter) *node {
	i.fr.clause = 0
	if n.src.Form.Code == instr.RESUME {
		if next, ok := i.resumeRegisters(n); ok {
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
			return i.deopt(n)
		}
	}
	return regExec(n, i)
}

// regSuspend suspends to the innermost prompt, or else runs the stack SUSPEND.
func regSuspend(n *node, i *Interpreter) *node {
	if next, ok := i.suspendRegisters(n); ok {
		return next
	}
	return regExec(n, i)
}

// resumeRegisters resumes a suspended continuation whose frames are all in
// registers, and reports whether it did; next is where register code goes on.
func (i *Interpreter) resumeRegisters(n *node) (next *node, ok bool) {
	f := i.fr
	takes := n.src.Takes
	count := len(takes) - 1
	ref := i.regs.get(n.a + uint16(count))
	if count > crossing || !ref.IsRef() {
		return nil, false
	}
	addr := ref.Ref()
	c, ok := i.heap.At(addr).(*Continuation)
	if !ok || c.state != suspended || c.Fn != nil || c.cursor != nil || len(c.frames) == 0 || len(c.prompts) != 0 || i.fp+len(c.frames) > len(i.frames) {
		return nil, false
	}
	for k := range c.frames {
		if c.frames[k].phase == stacked {
			return nil, false
		}
	}
	// The top frame stands at the SUSPEND whose values these are.
	top := &c.frames[len(c.frames)-1]
	base := f.bp + f.fn.slots + n.src.Low
	at := top.at
	if at.src.Form.Op != register.OpSuspend || !slices.Equal(at.src.Gives, takes[:count]) ||
		base+len(c.stack)+count > len(i.stack) || base+top.bp+top.fn.size > len(i.stack) {
		return nil, false
	}

	var words [crossing]types.Boxed
	for k := range count {
		words[k] = i.regs.get(n.a + uint16(k))
	}
	f.at, f.phase, f.ip = n, waiting, n.src.IP+int(n.width)
	size := len(c.stack)
	i.splice(c, n.x.clause, addr, base)
	copy(i.stack[base+size:], words[:count])
	i.sp = base + size + count
	c.frames, c.stack, c.prompts = c.frames[:0], c.stack[:0], c.prompts[:0]
	c.state = running

	h := &i.frames[i.fp-1]
	h.phase = standing
	i.fr, i.regs = h, i.frameWindow(h.bp)
	return i.arrive(h.at.next), true
}

// suspendRegisters suspends to a resumer in registers, and reports whether it
// did; next is where register code goes on.
func (i *Interpreter) suspendRegisters(n *node) (next *node, ok bool) {
	k := len(i.prompts) - 1
	if k < 0 {
		return nil, false
	}
	p := i.prompts[k]
	takes := n.src.Takes
	if p.clause == nil || p.fp < i.floor || p.fp < 1 || p.cont == 0 || len(takes) > crossing {
		return nil, false
	}
	resumer := &i.frames[p.fp-1]
	if resumer.phase == stacked || resumer.at.src.Form.Op != register.OpResume {
		return nil, false
	}
	clause := p.clause.find(i, i.tags[n.src.Imm])
	if clause < 0 || i.heap.Count(p.cont) != 1 {
		return nil, false
	}
	m := resumer.at
	// The clause takes the params and the handle.
	gives := m.x.gives[clause]
	if len(gives) != len(takes)+1 || !slices.Equal(gives[:len(takes)], takes) {
		return nil, false
	}
	for at := p.fp; at < i.fp; at++ {
		if i.frames[at].phase == stacked {
			return nil, false
		}
	}
	c, ok := i.heap.At(p.cont).(*Continuation)
	if !ok || c.Fn != nil {
		return nil, false
	}

	f := i.fr
	var words [crossing]types.Boxed
	for j := range takes {
		words[j] = i.regs.get(n.a + uint16(j))
	}
	f.at, f.phase = n, waiting
	f.ip = n.src.IP + int(n.width)
	i.capture(c, p, k, f.bp+f.fn.slots+n.src.Low)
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
	return i.arrive(m.x.table[clause]), true
}
