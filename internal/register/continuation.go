package register

import (
	"slices"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/types"
)

// resume runs the continuation on top. Every operand is in its position: the
// next instruction and each clause are blocks.
func (p *pass) resume(inst instr.Instruction) {
	eff, ok := p.unit.Module.Step(inst, p)
	if !ok {
		p.leave()
		return
	}
	top, low := len(p.stack)-1, len(p.stack)-eff.Pops
	cont := p.stack[top].typ.(*types.ContinuationType).Func
	params := cont.Params
	if inst.Opcode() == instr.RESUME_THROW {
		params = []types.Type{types.TypeAny()}
	}
	operands := inst.Operands()
	clauses := operands[1 : 1+operands[0]]
	if !p.passes(low, params) || slices.ContainsFunc(clauses, func(tag uint64) bool {
		return int(tag) >= len(p.unit.Module.Tags) || p.unit.Module.Tags[tag].Type == nil
	}) {
		p.leave()
		return
	}
	p.refer(low, params)
	p.flush(len(p.stack))

	n := Node{Form: Form{Op: OpResume, Code: inst.Opcode(), Kind: types.KindAny}, A: p.reg(low), Dst: p.reg(low), Low: low, Takes: p.words(low), Gives: kindsOf(eff.Yields), Table: make([]int, len(clauses)), Clauses: make([][]types.Kind, len(clauses))}
	node := p.emit(n)
	p.stack = p.stack[:low]
	below := slices.Clone(p.stack)
	targets := instr.Targets(p.body, p.ip)
	for i, index := range clauses {
		tag := p.unit.Module.Tags[index]
		for _, t := range tag.Type.Params {
			p.push(result(t))
		}
		p.push(result(types.NewContinuationType(transform.Delivered(cont, tag))))
		p.nodes[node].Clauses[i] = kinds(p.stack[low:])
		p.branch(node, false, i, targets[i])
		p.stack = append(p.stack[:0], below...)
	}
	p.yields(eff.Yields)
}

// suspend hands the params on top to the resumer; its values take their place.
func (p *pass) suspend(inst instr.Instruction) {
	eff, ok := p.unit.Module.Step(inst, p)
	if !ok {
		p.leave()
		return
	}
	index := int(inst.Operand(0))
	params := p.unit.Module.Tags[index].Type.Params
	low := len(p.stack) - eff.Pops
	if !p.passes(low, params) {
		p.leave()
		return
	}
	p.refer(low, params)
	for j := range params {
		p.settle(low + j)
	}
	n := Node{Form: Form{Op: OpSuspend, Kind: types.KindAny}, A: p.reg(low), Dst: p.reg(low), Low: low, Imm: uint64(index), Takes: p.words(low), Gives: kindsOf(eff.Yields)}
	p.emit(n)
	p.stack = p.stack[:low]
	p.yields(eff.Yields)
}
