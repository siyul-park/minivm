package analysis

import (
	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

// Yields reports whether function is a coroutine body: its code holds a
// YIELD, so a CALL of it yields a coroutine handle instead of its results.
func Yields(function *types.Function) bool {
	code := function.Code
	for ip := 0; ip < len(code); {
		if instr.Opcode(code[ip]) == instr.YIELD {
			return true
		}
		w := instr.Instruction(code[ip:]).Width()
		if w <= 0 {
			break
		}
		ip += w
	}
	return false
}
