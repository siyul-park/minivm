package threaded

import (
	"math"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

// lower translates the instruction at p.ip and returns the offset of the next
// one to translate: next, or past an instruction it fused.
func (p *pass) lower(next int) int {
	inst := instr.Instruction(p.body[p.ip:])
	switch code := inst.Opcode(); code {
	case instr.NOP:
	case instr.I32_CONST:
		v := int32(inst.Operand(0))
		p.push(operand{loc: InConst, kind: types.KindI32, imm: uint64(uint32(v)), known: true, n: v})
	case instr.I64_CONST:
		p.push(operand{loc: InConst, kind: types.KindI64, imm: inst.Operand(0)})
	case instr.F32_CONST:
		p.push(operand{loc: InConst, kind: types.KindF32, imm: uint64(uint32(inst.Operand(0)))})
	case instr.F64_CONST:
		p.push(operand{loc: InConst, kind: types.KindF64, imm: uint64(types.BoxF64(math.Float64frombits(inst.Operand(0))))})
	case instr.REF_NULL:
		p.push(operand{loc: InConst, kind: types.KindRef, imm: uint64(types.BoxedNull), typ: types.TypeAny()})
	case instr.CONST_GET:
		p.fetch(int(inst.Operand(0)))
	case instr.LOCAL_GET:
		p.load(int(inst.Operand(0)))
	case instr.LOCAL_SET:
		p.store(int(inst.Operand(0)))
	case instr.LOCAL_TEE:
		if p.store(int(inst.Operand(0))); p.live {
			p.load(int(inst.Operand(0)))
		}
	case instr.GLOBAL_GET, instr.UPVAL_GET:
		return p.global(inst, next)
	case instr.GLOBAL_SET, instr.GLOBAL_TEE, instr.UPVAL_SET:
		p.assign(inst)
	case instr.DROP, instr.DUP, instr.SWAP:
		p.shuffle(code)
	case instr.BR:
		p.flush(len(p.stack))
		p.branch(p.emit(Node{Form: Form{Op: OpJump, Kind: types.KindAny}}), false, none, instr.Targets(p.body, p.ip)[0])
		p.live = false
	case instr.BR_IF, instr.BR_TABLE:
		p.choose(inst)
	case instr.CALL, instr.RETURN_CALL:
		p.call(inst)
	case instr.RETURN:
		p.ret()
	case instr.RESUME, instr.RESUME_THROW:
		p.resume(inst)
	case instr.SUSPEND:
		p.suspend(inst)
	case instr.THROW, instr.UNREACHABLE:
		p.raise(inst)
	default:
		return p.operate(inst, next)
	}
	return next
}

// fetch pushes the constant at index.
func (p *pass) fetch(index int) {
	v, word, ok := p.unit.Module.Constant(index)
	if !ok {
		p.leave()
		return
	}
	o := operand{loc: InConst, kind: v.Kind, imm: word, ref: v.Ref, typ: v.Type, n: v.Int, known: v.Const}
	p.push(o)
}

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
	p.push(operand{loc: InSlot, slot: uint16(s), kind: t.Kind(), typ: t, boxed: p.mem.tagged[s]})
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
		p.emit(Node{Form: Form{Op: OpStore, Kind: o.word(), Borrowed: o.kind == types.KindRef && o.loc != InReg}, A: p.read(top), Dst: uint16(s)})
	case o.kind == types.KindRef:
		p.emit(Node{Form: Form{Op: OpUnbox, Kind: declared.Kind()}, A: p.read(top), Dst: uint16(s), Release: p.owned(top, top+1)})
	default:
		if !p.mem.tagged[s] && (o.boxed || o.kind != declared.Kind()) {
			p.mem.tagged[s], p.changed = true, true
		}
		switch {
		case p.mem.tagged[s] && !o.boxed:
			p.emit(Node{Form: Form{Op: OpBox, Kind: o.kind}, A: p.read(top), Dst: uint16(s)})
		case o.loc == InConst:
			p.emit(Node{Form: Form{Op: OpConst, Kind: o.kind}, Imm: o.imm, Dst: uint16(s)})
		default:
			p.emit(Node{Form: Form{Op: OpMove, Kind: o.kind}, A: p.read(top), Dst: uint16(s)})
		}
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
	p.emit(Node{Form: Form{Op: OpValue, Code: inst.Opcode(), Kind: o.word(), Borrowed: borrowed}, Low: top, Imm: inst.Operand(0), A: p.read(top)})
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

// shuffle moves operands without reading them.
func (p *pass) shuffle(code instr.Opcode) {
	top := len(p.stack) - 1
	if top < 0 || code == instr.SWAP && top < 1 {
		p.leave()
		return
	}
	o := p.stack[top]
	switch code {
	case instr.DROP:
		if o.loc == InReg && o.kind == types.KindRef {
			p.emit(Node{Form: Form{Op: OpRelease, Kind: types.KindRef}, A: p.reg(top)})
		}
		p.stack = p.stack[:top]
	case instr.DUP:
		if o.loc == InReg {
			p.emit(Node{Form: Form{Op: OpMove, Kind: o.word()}, A: p.reg(top), Dst: p.reg(top + 1)})
		}
		p.push(o)
	default:
		if p.stack[top].loc == InReg || p.stack[top-1].loc == InReg {
			p.settle(top - 1)
			p.settle(top)
			p.emit(Node{Form: Form{Op: OpSwap, Kind: types.KindAny}, A: p.reg(top - 1), B: p.reg(top)})
		}
		p.stack[top-1], p.stack[top] = p.stack[top], p.stack[top-1]
	}
}

// choose branches on the i32 on top.
func (p *pass) choose(inst instr.Instruction) {
	top := len(p.stack) - 1
	if top < 0 || p.stack[top].kind.Repr() != types.KindI32 {
		p.leave()
		return
	}
	a := p.read(top)
	p.flush(top)
	targets := instr.Targets(p.body, p.ip)
	if inst.Opcode() == instr.BR_IF {
		node := p.emit(Node{Form: Form{Op: OpBrIf, Kind: types.KindAny}, A: a})
		p.stack = p.stack[:top]
		p.branch(node, true, none, targets[0])
		return
	}
	node := p.emit(Node{Form: Form{Op: OpBrTable, Kind: types.KindAny}, A: a, Table: make([]int, len(targets))})
	p.stack = p.stack[:top]
	for i, target := range targets {
		p.branch(node, false, i, target)
	}
	p.live = false
}

// raise runs THROW or UNREACHABLE in its exact handler; neither goes on.
func (p *pass) raise(inst instr.Instruction) {
	pops := len(instr.TypeOf(inst.Opcode()).Pop)
	if len(p.stack) < pops {
		p.leave()
		return
	}
	p.exec(inst.Opcode(), pops, nil)
	p.nodes[len(p.nodes)-1].Next = none
	p.live = false
}

// fits reports that o may be written to a place declared t: a scalar never
// goes where a typed reference is declared, and a boxed word of any kind goes
// into a scalar place, which checks it.
func fits(o operand, t types.Type) bool {
	switch {
	case t.Kind() == types.KindRef:
		return o.kind == types.KindRef || t == types.TypeAny()
	default:
		return o.kind == types.KindRef || o.kind.Repr() == t.Kind().Repr()
	}
}
