package threaded

import (
	"slices"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/types"
)

// pass is one walk over the bytecode of a unit.
type pass struct {
	unit  Unit
	mem   *memory
	body  []byte
	nodes []Node
	stack []operand
	// known is as block.known, at ip.
	known []types.Type
	// ip is the offset of the instruction being lowered, live that code
	// reaches it.
	ip   int
	live bool
	// starts is, per offset, the first node of the block there, none for an
	// offset that starts no block.
	starts []int
	// edges are the successors to resolve once every block has its node.
	edges   []edge
	loops   []loop
	changed bool
	deepest int
	// watch is the node whose frame found is, none for a compile.
	watch int
	found Frame
}

// memory is what the passes over a unit learn: what each block takes. It only
// widens, so passes repeat until it holds still.
type memory struct {
	slots []types.Type
	// borrows are the params the function never writes (transform.Borrows),
	// lends the same for each constant callee asked about.
	borrows []bool
	lends   map[*types.Function][]bool
	// blocks, leaders and headers are indexed by offset: a block starts at a
	// leader, a loop's header is one a branch reaches from behind.
	blocks           []*block
	leaders, headers []bool
}

// block is what the code at a leader is entered with.
type block struct {
	stack []operand
	// known is, per slot declared any, the type of what the slot holds, nil
	// when unknown.
	known []types.Type
	// leaves reports a block reached at two depths: threaded code leaves there.
	leaves bool
}

// operand is an entry of the abstract operand stack.
type operand struct {
	loc  Location
	slot uint16
	imm  uint64
	kind types.Kind
	// typ is the declared type of the value, nil when unknown.
	typ types.Type
	// ref is the constant cell the value is, 0 when unknown.
	ref int
	// known reports an i32 whose value is n.
	known bool
	n     int32
}

// edge is a successor of a node: the block at ip, entered with stack.
type edge struct {
	node  int
	alt   bool
	table int
	ip    int
	// from is the offset of the instruction that branches.
	from  int
	stack []operand
}

// loop is a back edge: the node that takes it and the offsets it spans.
type loop struct{ from, to, node int }

// Depth implements transform.Stack.
func (p *pass) Depth() int {
	return len(p.stack)
}

// Operand implements transform.Stack.
func (p *pass) Operand(i int) transform.Static {
	o := p.stack[len(p.stack)-1-i]
	return transform.Static{Kind: o.kind, Type: o.typ, Ref: o.ref, Int: o.n, Const: o.known}
}

// newMemory reads the blocks of the unit's function.
func newMemory(unit Unit) *memory {
	fn := unit.Function
	size := len(fn.Code) + 1
	m := &memory{slots: fn.Declared(), borrows: transform.Borrows(fn), blocks: make([]*block, size), leaders: make([]bool, size), headers: make([]bool, size)}
	for ip := 0; ip < len(fn.Code); {
		inst := instr.Instruction(fn.Code[ip:])
		op := inst.Opcode()
		switch op {
		case instr.BR, instr.BR_IF, instr.BR_TABLE, instr.RESUME, instr.RESUME_THROW:
			for _, target := range instr.Targets(fn.Code, ip) {
				if target < 0 || target >= size {
					continue
				}
				m.leaders[target] = true
				m.headers[target] = m.headers[target] || target <= ip
			}
			if op == instr.RESUME || op == instr.RESUME_THROW {
				m.leaders[ip+inst.Width()] = true
			}
		}
		ip += inst.Width()
	}
	for _, h := range fn.Handlers {
		if h.Catch >= 0 && h.Catch < size {
			m.leaders[h.Catch] = true
		}
	}
	return m
}

func newPass(unit Unit, mem *memory, watch int) *pass {
	body := unit.Function.Code
	p := &pass{
		unit: unit, mem: mem, body: body, watch: watch,
		known:  make([]types.Type, len(mem.slots)),
		starts: make([]int, len(body)+1),
		nodes:  make([]Node, 0, len(body)/4+2),
		stack:  make([]operand, 0, 8),
	}
	p.reset()
	return p
}

// reset returns p to the start of the unit, keeping its buffers.
func (p *pass) reset() {
	p.nodes, p.stack, p.edges, p.loops = p.nodes[:0], p.stack[:0], p.edges[:0], p.loops[:0]
	p.changed, p.deepest, p.live, p.ip = false, 0, true, 0
	clear(p.known)
	for ip := range p.starts {
		p.starts[ip] = none
	}
}

// lend is transform.Borrows of a constant callee.
func (m *memory) lend(fn *types.Function) []bool {
	if fn == nil {
		return nil
	}
	b, ok := m.lends[fn]
	if !ok {
		if m.lends == nil {
			m.lends = map[*types.Function][]bool{}
		}
		b = transform.Borrows(fn)
		m.lends[fn] = b
	}
	return b
}

func (p *pass) run() {
	p.starts[0] = 0
	for p.ip = 0; p.ip < len(p.body); {
		if p.mem.leaders[p.ip] {
			p.arrive()
		}
		next := p.ip + instr.Instruction(p.body[p.ip:]).Width()
		if p.live {
			p.protect()
			next = p.lower(next)
			if len(p.mem.slots)+len(p.stack) >= limit {
				p.leave()
			}
		}
		p.ip = next
	}
	if p.mem.leaders[len(p.body)] {
		p.arrive()
	}
	if p.live {
		p.finish()
	}
	p.resolve()
}

// arrive ends the block that falls into the leader at p.ip and starts the next
// one with what that leader takes.
func (p *pass) arrive() {
	fell := p.live
	if fell {
		p.flush(len(p.stack))
		p.join(p.ip, p.stack)
	}
	b := p.mem.blocks[p.ip]
	if b == nil || b.leaves {
		if fell {
			p.leave()
		}
		p.live = false
		return
	}
	if fell {
		p.convert(b)
	}
	p.live = true
	p.stack = append(p.stack[:0], b.stack...)
	p.known = append(p.known[:0], b.known...)
	p.deepest = max(p.deepest, len(p.stack))
	p.starts[p.ip] = len(p.nodes)
}

func (p *pass) finish() {
	if p.unit.Address != 0 {
		p.leave()
		return
	}
	p.emit(Node{Form: Form{Op: OpDone, Kind: types.KindAny}})
}

// protect records the state a handler whose region starts at p.ip catches in:
// the stack below its depth and the exception.
func (p *pass) protect() {
	for _, h := range p.unit.Function.Handlers {
		if h.Start != p.ip {
			continue
		}
		depth := h.Depth - len(p.mem.slots)
		if depth < 0 || depth > len(p.stack) {
			continue
		}
		stack := append(slices.Clone(p.stack[:depth]), operand{kind: types.KindRef, typ: types.TypeAny()})
		p.join(h.Catch, stack)
	}
}

// branch records that node goes to the block at ip with the stack as it is.
func (p *pass) branch(node int, alt bool, table int, ip int) {
	p.join(ip, p.stack)
	p.edges = append(p.edges, edge{node: node, alt: alt, table: table, ip: ip, from: p.ip, stack: slices.Clone(p.stack)})
}

// join records that the block at ip is entered with stack, every operand in its
// stack position, widening what it takes.
func (p *pass) join(ip int, stack []operand) {
	b := p.mem.blocks[ip]
	if b == nil {
		b = &block{stack: make([]operand, len(stack)), known: slices.Clone(p.known)}
		for j, o := range stack {
			b.stack[j] = operand{kind: o.kind, typ: o.typ}
		}
		p.mem.blocks[ip] = b
		p.changed = p.changed || ip <= p.ip
		return
	}
	if b.leaves {
		return
	}
	if len(b.stack) != len(stack) {
		b.leaves, p.changed = true, true
		return
	}
	for s, t := range b.known {
		if t != nil && !same(t, p.known[s]) {
			b.known[s], p.changed = nil, true
		}
	}
	for j, o := range stack {
		was := b.stack[j]
		now := operand{kind: transform.Join(was.kind, o.kind), typ: was.typ}
		if was.kind != o.kind || !same(was.typ, o.typ) {
			now.typ = nil
			if now.kind == types.KindRef {
				now.typ = types.TypeAny()
			}
		}
		if now != was {
			b.stack[j], p.changed = now, true
		}
	}
}

// same reports that a and b are one type, or both unknown.
func same(a, b types.Type) bool {
	return a == b || a != nil && b != nil && a.Equals(b)
}

// resolve points every edge at its block, through nodes that box operands or
// leave where the block takes them otherwise.
func (p *pass) resolve() {
	for _, e := range p.edges {
		p.ip, p.stack = e.ip, append(p.stack[:0], e.stack...)
		// charge is the node that takes the back edge, if e is one.
		charge := e.node
		b := p.mem.blocks[e.ip]
		target := p.starts[e.ip]
		switch {
		case b.leaves || target == none:
			target = len(p.nodes)
			p.leave()
		case p.converts(b):
			target = len(p.nodes)
			p.convert(b)
			jump := p.emit(Node{Form: Form{Op: OpJump, Kind: types.KindAny}})
			p.nodes[jump].Next = p.starts[e.ip]
			charge = jump
		}
		if e.ip <= e.from {
			p.loops = append(p.loops, loop{from: e.ip, to: e.from, node: charge})
		}
		n := &p.nodes[e.node]
		switch {
		case e.table >= 0:
			n.Table[e.table] = target
		case e.alt:
			n.Alt = target
		default:
			n.Next = target
		}
	}
}

// converts reports that entering b boxes an operand.
func (p *pass) converts(b *block) bool {
	for j, t := range b.stack {
		if boxes(p.stack[j], t) {
			return true
		}
	}
	return false
}

// convert boxes the operands b takes boxed.
func (p *pass) convert(b *block) {
	for j, t := range b.stack {
		if boxes(p.stack[j], t) {
			p.box(j)
		}
	}
}

// boxes reports that entering a block that takes t boxes o: only an i64 is not
// held boxed.
func boxes(o, t operand) bool {
	return o.kind == types.KindI64 && t.kind == types.KindRef
}

// leave hands the rest of the block to exact code.
func (p *pass) leave() {
	p.emit(Node{Form: Form{Op: OpLeave, Kind: types.KindAny}})
	p.live = false
}

// emit appends n at the current offset, in the frame the stack is now.
func (p *pass) emit(n Node) int {
	n.IP = p.ip
	n.Next, n.Alt = len(p.nodes)+1, none
	switch n.Form.Op {
	case OpBrTable, OpReturn, OpTail, OpDone, OpLeave:
		n.Next = none
	}
	if len(p.nodes) == p.watch {
		p.found = p.frame()
	}
	p.nodes = append(p.nodes, n)
	return len(p.nodes) - 1
}

func (p *pass) frame() Frame {
	f := Frame{IP: p.ip, Stack: make([]Value, len(p.stack))}
	for j, o := range p.stack {
		v := Value{Location: o.loc, Kind: o.kind}
		switch o.loc {
		case InReg:
			v.Reg = p.reg(j)
			v.Owned = o.kind == types.KindRef
		case InSlot:
			v.Reg = o.slot
		case InConst:
			v.Imm = o.imm
		}
		f.Stack[j] = v
	}
	return f
}

// reg is the register of stack position j.
func (p *pass) reg(j int) uint16 {
	return uint16(len(p.mem.slots) + j)
}

func (p *pass) push(o operand) {
	p.stack = append(p.stack, o)
	p.deepest = max(p.deepest, len(p.stack))
}

// result is the code of the last pass.
func (p *pass) result() *Code {
	c := &Code{Nodes: p.nodes, Size: len(p.mem.slots) + p.deepest}
	p.weigh(c)
	for ip, start := range p.starts {
		if start == none || ip != 0 && !p.mem.headers[ip] {
			continue
		}
		var stack []types.Kind
		if b := p.mem.blocks[ip]; b != nil {
			stack = kinds(b.stack)
		}
		c.Entries = append(c.Entries, Entry{IP: ip, Node: start, Stack: stack})
	}
	return c
}

func kinds(stack []operand) []types.Kind {
	out := make([]types.Kind, len(stack))
	for j, o := range stack {
		out[j] = o.kind
	}
	return out
}

// weigh states the work of the function and of each back edge of c. A loop is
// the offsets from the block a back edge goes to up to the edge; an instruction
// counts for the innermost loop holding it, or for the function outside them,
// so that exact code, one handler per instruction, counts the same.
func (p *pass) weigh(c *Code) {
	sizes := make([]int, len(p.loops))
	outside := 0
	for ip := 0; ip < len(p.body); ip += instr.Instruction(p.body[ip:]).Width() {
		inner := -1
		for k, l := range p.loops {
			if l.from <= ip && ip <= l.to && (inner < 0 || l.to-l.from < p.loops[inner].to-p.loops[inner].from) {
				inner = k
			}
		}
		if inner < 0 {
			outside++
			continue
		}
		sizes[inner]++
	}
	c.Weight = Grain + outside
	for k, l := range p.loops {
		c.Nodes[l.node].Weight = max(c.Nodes[l.node].Weight, Grain+sizes[k])
	}
}
