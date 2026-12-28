package interp

import (
	"unsafe"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

//op:string.len
func stringLen(s types.String) int32 {
	return int32(len(s))
}

// stringConcat is left's text followed by right's. It reuses i.tail when left's
// text ends it: published prefixes are immutable, so any other left is copied to
// a new buffer.
//
//op:string.concat
func stringConcat(i *Interpreter, left, right types.String) types.Value {
	if len(i.tail) != len(left) || unsafe.SliceData(i.tail) != unsafe.StringData(string(left)) {
		i.tail = append(make([]byte, 0, len(left)+len(right)), left...)
	}
	i.tail = append(i.tail, right...)
	return types.String(unsafe.String(unsafe.SliceData(i.tail), len(i.tail)))
}

//op:string.eq
func stringEq(x, y types.String) bool {
	return x == y
}

//op:string.ne
func stringNe(x, y types.String) bool {
	return x != y
}

//op:string.lt
func stringLt(x, y types.String) bool {
	return x < y
}

//op:string.gt
func stringGt(x, y types.String) bool {
	return x > y
}

//op:string.le
func stringLe(x, y types.String) bool {
	return x <= y
}

//op:string.ge
func stringGe(x, y types.String) bool {
	return x >= y
}

//op:string.new_utf32
func stringNewUTF32(a types.TypedArray[int32]) types.Value {
	return types.String(string(a))
}

//op:string.encode_utf32
func stringEncodeUTF32(s types.String) types.Value {
	return types.TypedArray[int32](s)
}

//op:string.iter
func stackStringIter(c *stackCompiler) func(*Interpreter) {
	return c.iter()
}

// iter pushes the continuation that walks the container on top.
func (c *stackCompiler) iter() func(*Interpreter) {
	op := instr.Opcode(c.code[c.ip])
	idx := instr.ParseU16(c.code, c.ip+1)
	c.ip += 3
	return func(i *Interpreter) {
		i.iter(op, idx)
		i.fr.ip += 3
	}
}
