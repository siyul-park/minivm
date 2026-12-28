package interp

func regJump(n *node, _ *Interpreter) *node {
	return n.next
}

func regJumpBack(n *node, i *Interpreter) *node {
	return i.charge(int(n.k), n.next)
}

// regPolled runs the node first of n and charges its back edge when it took it.
func regPolled(n *node, i *Interpreter) *node {
	next := n.x.first.run(n.x.first, i)
	if next == nil || next.index > n.index {
		return next
	}
	return i.charge(n.x.weight, next)
}

func regBrIf(n *node, i *Interpreter) *node {
	if i.regs.get(n.a).I32() != 0 {
		return n.alt
	}
	return n.next
}

func regBrTable(n *node, i *Interpreter) *node {
	table := n.x.table
	at := int(i.regs.get(n.a).I32())
	if uint(at) >= uint(len(table)-1) {
		at = len(table) - 1
	}
	return table[at]
}
