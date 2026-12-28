package interp

import (
	"github.com/siyul-park/minivm/internal/register"
	"github.com/siyul-park/minivm/types"
)

// The handlers of the nodes that move operands, transfer control, or work on
// frames. Those of value operations are generated from ops.go.

func moveHandler(form register.Form) handler {
	if form.Kind == types.KindRef && !form.Borrowed {
		return regMoveRef
	}
	return regMove
}

func constHandler(form register.Form) handler {
	if form.Kind == types.KindRef && !form.Borrowed {
		return regConstRef
	}
	return regConst
}

// bridge hands the call n to the stack CALL handler, which runs a closure or a
// function not in register code and raises what a frame cannot take. Every
// argument and the callee hold a count there. A host function of the call's
// shape runs here instead.
func (i *Interpreter) bridge(n *node) *node {
	f := i.record(n)
	base := f.bp + f.routine.slots + n.src.Low
	takes := n.src.Takes
	if n.x.boxes {
		i.boxTakes(base, takes)
	}
	for _, at := range n.src.Lent {
		i.heap.Retain(i.regs.get(at))
	}
	var callee types.Boxed
	if n.k != 0 {
		callee = types.BoxRef(int(n.k))
	} else {
		callee = i.regs.get(n.a)
	}
	if n.k != 0 || !n.x.owned {
		i.heap.Retain(callee)
	}
	top := base + len(takes) + 1
	i.stack[top-1] = callee
	if callee.IsRef() {
		if fn, ok := i.heap.At(callee.Ref()).(*HostFunction); ok && n.x.shaped(fn, n.src.Type) &&
			top+max(len(n.src.Gives), i.breadth) <= len(i.stack) {
			return i.host(n, fn, base, top)
		}
	}
	return i.runStack(n, top)
}

func regDepart(n *node, i *Interpreter) *node {
	return i.depart(n)
}

func regExec(n *node, i *Interpreter) *node {
	f := i.record(n)
	base := f.bp + f.routine.slots + n.src.Low
	i.boxTakes(base, n.src.Takes)
	return i.runStack(n, base+len(n.src.Takes))
}
