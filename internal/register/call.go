package register

import (
	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

// call translates CALL and RETURN_CALL. A call lends the arguments of params
// the callee never writes; an unknown callee is lent every reference it can be,
// and keeps what it does not borrow.
func (p *pass) call(inst instr.Instruction) {
	eff, ok := p.unit.Module.Step(inst, p)
	if !ok {
		p.leave()
		return
	}
	top, low := len(p.stack)-1, len(p.stack)-eff.Pops
	callee := p.stack[top]
	fn := callee.typ.(*types.FunctionType)
	if !p.passes(low, fn.Params) {
		p.leave()
		return
	}
	tail := inst.Opcode() == instr.RETURN_CALL
	var target *types.Function
	if callee.ref > 0 {
		target = p.unit.Module.Objects[callee.ref].Function
	}
	borrows := p.mem.lend(target)

	n := Node{Form: Form{Op: OpCall, Kind: types.KindAny}, Dst: p.reg(low), Low: low, Type: fn}
	p.refer(low, fn.Params)
	for j := range fn.Params {
		at := low + j
		borrowed := target != nil && borrows[j]
		lendable := p.stack[at].kind == types.KindRef && p.stack[at].loc != InReg
		switch {
		case !tail && lendable && (borrowed || target == nil):
			p.lend(at)
			n.Lent = append(n.Lent, p.reg(at))
		default:
			p.settle(at)
			if !tail && borrowed && p.stack[at].kind == types.KindRef {
				n.Release = append(n.Release, p.reg(at))
			}
		}
	}
	n.Takes, n.Gives = p.words(low)[:top-low], kindsOf(fn.Returns)
	if callee.loc == InConst && callee.ref > 0 {
		n.Imm = uint64(callee.ref)
	} else {
		n.A = p.read(top)
		n.Release = append(n.Release, p.owned(top, top+1)...)
	}
	if tail {
		n.Form.Op = OpTail
		n.Release = append(p.owned(0, low), n.Release...)
		p.emit(n)
		p.live = false
		return
	}
	p.emit(n)
	p.stack = p.stack[:low]
	p.yields(fn.Returns)
}

// ret returns the results on top, each in its position, and releases the
// references below them.
func (p *pass) ret() {
	var returns []types.Type
	if typ := p.unit.Function.Typ; typ != nil {
		returns = typ.Returns
	}
	low := len(p.stack) - len(returns)
	if p.unit.Address == 0 || low < 0 || !p.passes(low, returns) {
		p.leave()
		return
	}
	p.refer(low, returns)
	for j := range returns {
		p.settle(low + j)
	}
	p.emit(Node{Form: Form{Op: OpReturn, Kind: types.KindAny}, A: p.reg(low), Takes: p.words(low), Release: p.owned(0, low)})
	p.live = false
}

// passes reports that the operands from low up may be handed to params.
func (p *pass) passes(low int, params []types.Type) bool {
	for j, t := range params {
		o := p.stack[low+j]
		if !fits(o, t) || t.Kind() != types.KindRef && o.kind == types.KindRef {
			return false
		}
	}
	return true
}

// refer boxes the operands from low up that params take as references.
func (p *pass) refer(low int, params []types.Type) {
	for j, t := range params {
		if t.Kind() == types.KindRef && p.stack[low+j].kind != types.KindRef {
			p.box(low + j)
		}
	}
}
