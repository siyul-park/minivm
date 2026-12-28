package interp

import (
	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

// stackCompiler binds the handlers of stack code. stackHandlers, the table it reads, is
// generated from the declarations.
type stackCompiler struct {
	types     []types.Type
	constants []types.Boxed
	locals    []types.Kind
	globals   []types.Kind
	captures  []types.Kind
	code      []byte
	ip        int
	// edges is the work of each back edge, by the offset of its branch.
	edges map[int]int
}

// Compile returns the handler of each offset of code. An offset no instruction
// starts at has the invalid one.
func (c *stackCompiler) Compile(code []byte, locals, captures []types.Kind) []func(*Interpreter) {
	c.code = code
	c.locals = locals
	c.captures = captures
	c.ip = 0
	compiled := make([]func(*Interpreter), len(code))
	for c.ip < len(code) {
		ip := c.ip
		if handler := stackHandlers[code[ip]]; handler != nil {
			compiled[ip] = handler(c)
			continue
		}
		c.ip += instr.Instruction(code[ip:]).Width()
		compiled[ip] = trapInvalid
	}
	for ip := range compiled {
		if compiled[ip] == nil {
			compiled[ip] = trapInvalid
		}
	}
	return compiled
}

func trapInvalid(*Interpreter) {
	panic(ErrUnknownOpcode)
}

func trapSegfault(*Interpreter) {
	panic(ErrSegmentationFault)
}

func trapMismatch(*Interpreter) {
	panic(ErrTypeMismatch)
}
