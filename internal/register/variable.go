package register

import (
	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

// load pushes slot s, which stays there until something reads or keeps it.
func (p *pass) load(s int) {
	if s >= len(p.mem.slots) {
		p.leave()
		return
	}
	t := p.mem.slots[s]
	if t == types.TypeAny() {
		switch {
		case p.known[s] != nil:
			t = p.known[s]
		case s < len(p.unit.Hints) && p.unit.Hints[s] != nil && s < len(p.mem.borrows) && p.mem.borrows[s]:
			t = p.unit.Hints[s]
		}
	}
	p.push(operand{loc: InSlot, slot: uint16(s), kind: t.Kind(), typ: t})
}

// store pops the top into slot s, after the operands that still borrow s take
// their own copy of it.
func (p *pass) store(s int) {
	top := len(p.stack) - 1
	if top < 0 || s >= len(p.mem.slots) {
		p.leave()
		return
	}
	declared := p.mem.slots[s]
	if o := p.stack[top]; o.loc == InSlot && int(o.slot) == s {
		p.stack = p.stack[:top]
		return
	} else if !fits(o, declared) {
		p.leave()
		return
	}
	for j := range top {
		if o := p.stack[j]; o.loc == InSlot && int(o.slot) == s {
			p.settle(j)
		}
	}

	o := p.stack[top]
	p.known[s] = nil
	if declared == types.TypeAny() && o.kind == types.KindRef && o.typ != types.TypeAny() {
		p.known[s] = o.typ
	}
	switch {
	case declared.Kind() == types.KindRef:
		p.emit(Node{Form: Form{Op: OpStore, Kind: o.kind, Borrowed: o.kind == types.KindRef && o.loc != InReg}, A: p.read(top), Dst: uint16(s)})
	case o.kind == types.KindRef:
		p.emit(Node{Form: Form{Op: OpUnbox, Kind: declared.Kind()}, A: p.read(top), Dst: uint16(s), Release: p.owned(top, top+1)})
	case o.loc == InConst:
		p.emit(Node{Form: Form{Op: OpConst, Kind: o.kind}, Imm: o.imm, Dst: uint16(s)})
	default:
		p.emit(Node{Form: Form{Op: OpMove, Kind: o.kind}, A: p.read(top), Dst: uint16(s)})
	}
	p.stack = p.stack[:top]
}

// global pushes a global or upvalue.
func (p *pass) global(inst instr.Instruction, next int) int {
	declared, ok := p.declared(inst)
	if !ok {
		p.leave()
		return next
	}
	n := Node{Form: Form{Op: OpValue, Code: inst.Opcode(), Kind: declared.Kind()}, Low: len(p.stack), Imm: inst.Operand(0)}
	return p.yield(n, len(p.stack), []types.Type{declared}, next)
}

// assign stores the top to a global or upvalue, which a tee also keeps.
func (p *pass) assign(inst instr.Instruction) {
	top := len(p.stack) - 1
	declared, ok := p.declared(inst)
	if !ok || top < 0 || !fits(p.stack[top], declared) {
		p.leave()
		return
	}
	o := p.stack[top]
	tee := inst.Opcode() == instr.GLOBAL_TEE
	borrowed := o.kind == types.KindRef && (tee || o.loc != InReg)
	p.emit(Node{Form: Form{Op: OpValue, Code: inst.Opcode(), Kind: o.kind, Borrowed: borrowed}, Low: top, Imm: inst.Operand(0), A: p.read(top)})
	if !tee {
		p.stack = p.stack[:top]
	}
}

// declared is the type of the global or upvalue inst names.
func (p *pass) declared(inst instr.Instruction) (types.Type, bool) {
	from := p.unit.Module.Globals
	if code := inst.Opcode(); code == instr.UPVAL_GET || code == instr.UPVAL_SET {
		from = p.unit.Function.Captures
	}
	i := int(inst.Operand(0))
	if i >= len(from) {
		return nil, false
	}
	return from[i], true
}
