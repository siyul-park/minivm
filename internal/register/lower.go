package register

import (
	"math"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

// lower translates the instruction at p.ip and returns the offset of the next
// one to translate: next, or past an instruction it took with it.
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

// raise runs THROW or UNREACHABLE in its stack handler; neither goes on.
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
