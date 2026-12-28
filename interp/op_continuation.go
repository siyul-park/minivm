package interp

import (
	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/register"
)

//op:cont.new
func stackContNew(c *stackCompiler) func(*Interpreter) {
	c.ip++
	return func(i *Interpreter) {
		if i.sp == 0 {
			panic(ErrStackUnderflow)
		}
		i.contNew()
		i.fr.ip++
	}
}

//op:suspend
func stackSuspend(c *stackCompiler) func(*Interpreter) {
	idx := instr.ParseU16(c.code, c.ip+1)
	c.ip += 3
	return func(i *Interpreter) {
		i.suspend(i.tags[idx], 3, false)
	}
}

//op:resume
//op:resume_throw
func stackResume(c *stackCompiler) func(*Interpreter) {
	throw := instr.Opcode(c.code[c.ip]) == instr.RESUME_THROW
	cl := newClause(c.code, c.ip)
	c.ip += cl.width
	return func(i *Interpreter) {
		i.resume(cl, throw)
		i.spend(register.Grain)
	}
}
