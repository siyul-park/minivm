package interp

import (
	"github.com/siyul-park/minivm/types"
)

//op:error.new
func errorNew(i *Interpreter, payload, code types.Boxed) (types.Boxed, error) {
	if code.Kind() != types.KindI32 {
		return 0, ErrTypeMismatch
	}
	e := types.NewError(&i.heap, types.ErrorCode(code.I32()), i.errorMessage(payload), payload)
	return types.BoxRef(i.heap.Add(e)), nil
}

//op:error.get
func errorGet(i *Interpreter, e *types.Error) types.Boxed {
	val := e.Value()
	i.heap.Retain(val)
	return val
}

//op:error.code
func errorCode(e *types.Error) int32 {
	return int32(e.Code())
}

//op:throw
func stackThrow(c *stackCompiler) func(*Interpreter) {
	c.ip++
	return func(i *Interpreter) {
		if i.sp == 0 {
			panic(ErrStackUnderflow)
		}
		i.sp--
		i.raise(i.stack[i.sp])
	}
}
