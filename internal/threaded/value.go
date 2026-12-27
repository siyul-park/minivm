package threaded

import (
	"slices"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/types"
)

// branching is a br_if a comparison takes over.
type branching struct {
	negate       bool
	target, next int
}

// operate translates an instruction Step types.
func (p *pass) operate(inst instr.Instruction, next int) int {
	eff, ok := p.unit.Module.Step(inst, p)
	if !ok {
		p.leave()
		return next
	}
	code := inst.Opcode()
	row := instr.TypeOf(code)
	switch {
	case row.Pop == nil && row.Push == nil, code == instr.CONT_NEW, code == instr.MAP_ITER, code == instr.ARRAY_ITER, code == instr.STRING_ITER:
		// An object takes its words in place, and a walker its container.
		p.exec(code, eff.Pops, eff.Yields)
	case code == instr.REF_CAST:
		return p.cast(inst, eff, next)
	case p.tags(code):
		// The tag of the result follows from those of the words: the exact
		// handler reads them.
		p.exec(code, eff.Pops, eff.Yields)
		p.stack[len(p.stack)-1].boxed = true
	default:
		return p.value(code, eff, next)
	}
	return next
}

// cast checks a reference in place, or unboxes the scalar it holds.
func (p *pass) cast(inst instr.Instruction, eff transform.Effect, next int) int {
	top := len(p.stack) - 1
	switch t := eff.Yields[0]; {
	case p.stack[top].kind != types.KindRef:
		p.exec(instr.REF_CAST, eff.Pops, eff.Yields)
	case t.Kind() != types.KindRef:
		return p.value(instr.REF_CAST, eff, next)
	default:
		p.emit(Node{Form: Form{Op: OpValue, Code: instr.REF_CAST, Kind: types.KindRef}, A: p.read(top), Low: top, Imm: inst.Operand(0)})
		p.stack[top].typ = t
	}
	return next
}

// tags reports a bitwise operation of a word whose tag only it knows.
func (p *pass) tags(code instr.Opcode) bool {
	switch code {
	case instr.I32_AND, instr.I32_OR, instr.I32_XOR:
		top := len(p.stack) - 1
		return p.stack[top].boxed || p.stack[top-1].boxed
	default:
		return false
	}
}

// exec runs the exact handler of code on its operands in their stack
// positions.
func (p *pass) exec(code instr.Opcode, pops int, yields []types.Type) {
	low := len(p.stack) - pops
	for j := low; j < len(p.stack); j++ {
		p.settle(j)
	}
	n := Node{Form: Form{Op: OpExec, Code: code, Kind: types.KindAny}, A: p.reg(low), Dst: p.reg(low), Low: low, Takes: p.words(low), Gives: kindsOf(yields)}
	p.emit(n)
	p.stack = p.stack[:low]
	p.yields(yields)
}

// value translates an operation on values, which borrows its operands. A
// comparison a br_if follows branches itself.
func (p *pass) value(code instr.Opcode, eff transform.Effect, next int) int {
	row := instr.TypeOf(code)
	low := len(p.stack) - eff.Pops
	yields, boxed := p.fit(code, row, low, eff.Yields)

	n := Node{Form: Form{Op: OpValue, Code: code, Kind: p.representation(code, low, yields)}, Low: low}
	if boxed {
		n.Form.Kind = types.KindAny
	}
	if code == instr.GLOBAL_GET || code == instr.REF_TEST {
		n.Imm = uint64(instr.Instruction(p.body[p.ip:]).Operand(0))
	}
	p.operands(&n, row, low)
	n.Release = p.owned(low, len(p.stack))

	if at, ok := p.decides(row, yields, next); ok {
		p.flush(low)
		n.Form.Op, n.Form.Negate = OpBranch, at.negate
		node := p.emit(n)
		p.stack = p.stack[:low]
		p.branch(node, true, none, at.target)
		return at.next
	}
	return p.yield(n, low, yields, next)
}

// fit boxes the operands of any kind that the representation of code cannot
// take raw, and reports it when a scalar that a container takes raw was boxed.
func (p *pass) fit(code instr.Opcode, row instr.Type, low int, yields []types.Type) ([]types.Type, bool) {
	raw := types.KindRef
	switch code {
	case instr.SELECT:
		a, b := p.stack[low], p.stack[low+1]
		if a.kind == b.kind && !a.boxed && !b.boxed {
			raw = a.kind
		} else {
			yields = []types.Type{types.TypeAny()}
		}
	case instr.ARRAY_SET, instr.ARRAY_FILL, instr.STRUCT_SET:
		raw = p.representation(code, low, nil)
	}
	boxed := false
	for i, want := range row.Pop {
		j := len(p.stack) - 1 - i
		o := p.stack[j]
		if want != instr.KindAny || o.kind == types.KindRef {
			continue
		}
		if raw != types.KindRef && raw != types.KindAny && !o.boxed && o.kind.Repr() == raw.Repr() {
			continue
		}
		boxed = boxed || raw != types.KindRef && code != instr.SELECT
		p.box(j)
	}
	return yields, boxed
}

// representation is the kind the handler of code works on: the element of the
// array or the field of the struct it takes, else its first result.
func (p *pass) representation(code instr.Opcode, low int, yields []types.Type) types.Kind {
	if len(p.stack) > low {
		switch t := p.stack[low].typ.(type) {
		case *types.ArrayType:
			return t.ElemKind
		case *types.StructType:
			if code != instr.STRUCT_GET && code != instr.STRUCT_SET {
				break
			}
			if index := p.stack[low+1]; index.known && index.n >= 0 && int(index.n) < len(t.Fields) {
				return t.Fields[index.n].Kind
			}
			return types.KindAny
		}
	}
	if len(yields) > 0 && yields[0] != nil && code != instr.ARRAY_GET && code != instr.STRUCT_GET {
		return yields[0].Kind()
	}
	return types.KindAny
}

// operands gives n the places of its operands: a constant of a binary numeric
// operation is immediate, and more than three operands are contiguous.
func (p *pass) operands(n *Node, row instr.Type, low int) {
	switch pops := len(p.stack) - low; {
	case pops > 3:
		for j := low; j < len(p.stack); j++ {
			p.settle(j)
		}
		n.A = p.reg(low)
	case pops == 2 && row.Pop[0].IsNumeric() && row.Pop[1].IsNumeric():
		p.binary(n, low)
	default:
		regs := []*uint16{&n.A, &n.B, &n.C}
		for j := range pops {
			*regs[j] = p.read(low + j)
		}
	}
}

func (p *pass) binary(n *Node, low int) {
	left, right := p.stack[low], p.stack[low+1]
	// The word of an immediate takes the kind the operation pops, which a
	// bitwise operation would read in an i1 or i8 constant as well.
	bitwise := n.Form.Code == instr.I32_AND || n.Form.Code == instr.I32_OR || n.Form.Code == instr.I32_XOR
	immediate := func(o operand) bool { return o.loc == InConst && (!bitwise || o.kind == types.KindI32) }
	switch {
	case immediate(right):
		n.Form.Mode, n.A, n.Imm = ModeRK, p.read(low), right.imm
	case !immediate(left):
		n.A, n.B = p.read(low), p.read(low+1)
	default:
		if mirror, ok := transform.Mirror(n.Form.Code); ok {
			n.Form.Code, n.Form.Mode, n.A, n.Imm = mirror, ModeRK, p.read(low+1), left.imm
			return
		}
		n.Form.Mode, n.B, n.Imm = ModeKR, p.read(low+1), left.imm
	}
}

// decides finds the br_if at next, past an eqz that may come between, when the
// operation is a comparison.
func (p *pass) decides(row instr.Type, yields []types.Type, next int) (branching, bool) {
	if row.Traps || len(yields) != 1 || yields[0] != types.TypeI1() || slices.ContainsFunc(row.Pop, func(k instr.Kind) bool { return !k.IsNumeric() }) {
		return branching{}, false
	}
	at, negate := next, false
	if p.follows(at, instr.I32_EQZ) {
		at, negate = at+1, true
	}
	if !p.follows(at, instr.BR_IF) {
		return branching{}, false
	}
	return branching{negate: negate, target: instr.Targets(p.body, at)[0], next: at + instr.Instruction(p.body[at:]).Width()}, true
}

// yield emits n, which pops the operands from low up and pushes yields. A
// scalar the next instruction stores is written to its slot.
func (p *pass) yield(n Node, low int, yields []types.Type, next int) int {
	if len(yields) == 1 {
		if s, ok := p.target(low, yields[0], next); ok {
			n.Dst = uint16(s)
			p.emit(n)
			p.stack = p.stack[:low]
			return next + instr.Instruction(p.body[next:]).Width()
		}
	}
	if len(yields) > 0 {
		n.Dst = p.reg(low)
	}
	p.emit(n)
	p.stack = p.stack[:low]
	for _, t := range yields {
		p.push(result(t))
	}
	return next
}

// target is the slot the local.set at next stores a scalar result of type t
// in, when nothing below low borrows it.
func (p *pass) target(low int, t types.Type, next int) (int, bool) {
	if t == nil || t.Kind() == types.KindRef || !p.follows(next, instr.LOCAL_SET) {
		return 0, false
	}
	s := int(instr.Instruction(p.body[next:]).Operand(0))
	if s >= len(p.mem.slots) || p.mem.slots[s].Kind() != t.Kind() || p.mem.tagged[s] ||
		slices.ContainsFunc(p.stack[:low], func(o operand) bool { return o.loc == InSlot && int(o.slot) == s }) {
		return 0, false
	}
	return s, true
}

// follows reports the instruction at is code and only falls in from the one
// before it.
func (p *pass) follows(at int, code instr.Opcode) bool {
	return at < len(p.body) && instr.Opcode(p.body[at]) == code && !p.mem.leaders[at] &&
		!slices.ContainsFunc(p.unit.Function.Handlers, func(h instr.Handler) bool { return h.Start == at })
}
