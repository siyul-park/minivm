package register

import (
	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/types"
)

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
