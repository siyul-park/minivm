package interp

import (
	"github.com/siyul-park/minivm/instr"
)

//op:br
func stackBr(c *stackCompiler) func(*Interpreter) {
	offset := instr.ParseI16(c.code, c.ip+1)
	w := c.edges[c.ip]
	c.ip += 3
	if offset+3 <= 0 {
		return func(i *Interpreter) {
			i.fr.ip += offset + 3
			i.spend(w)
		}
	}
	return func(i *Interpreter) {
		i.fr.ip += offset + 3
	}
}

//op:br_if
func stackBrIf(c *stackCompiler) func(*Interpreter) {
	offset := instr.ParseI16(c.code, c.ip+1)
	w := c.edges[c.ip]
	c.ip += 3
	if offset+3 <= 0 {
		return func(i *Interpreter) {
			if i.sp == 0 {
				panic(ErrStackUnderflow)
			}
			i.sp--
			if i.stack[i.sp].I32() != 0 {
				i.fr.ip += offset + 3
				i.spend(w)
				return
			}
			i.fr.ip += 3
		}
	}
	return func(i *Interpreter) {
		if i.sp == 0 {
			panic(ErrStackUnderflow)
		}
		i.sp--
		if i.stack[i.sp].I32() != 0 {
			i.fr.ip += offset + 3
			return
		}
		i.fr.ip += 3
	}
}

//op:br_table
func stackBrTable(c *stackCompiler) func(*Interpreter) {
	count := int(c.code[c.ip+1])
	advance := count*2 + 4
	offsets := make([]int, count+1)
	for k := range offsets {
		offsets[k] = instr.ParseI16(c.code, c.ip+k*2+2)
	}
	w := c.edges[c.ip]
	c.ip += advance
	return func(i *Interpreter) {
		if i.sp == 0 {
			panic(ErrStackUnderflow)
		}
		i.sp--
		cond := int(i.stack[i.sp].I32())
		if cond < 0 || cond >= count {
			cond = count
		}
		jump := offsets[cond] + advance
		i.fr.ip += jump
		if jump <= 0 {
			i.spend(w)
		}
	}
}
