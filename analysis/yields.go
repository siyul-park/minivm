package analysis

import (
	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

// HasYield reports whether function is a coroutine body: its code holds a
// YIELD, so a CALL of it yields a coroutine handle instead of its results.
func HasYield(function *types.Function) bool {
	code := function.Code
	for ip := 0; ip < len(code); {
		if instr.Opcode(code[ip]) == instr.YIELD {
			return true
		}
		ip += instr.Instruction(code[ip:]).Width()
	}
	return false
}
