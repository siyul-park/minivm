package interp

import (
	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

// arrayNewDefault is a new array of typ's element kind holding size zero
// elements; a []any's are null.
//
//op:array.new_default
func arrayNewDefault(i *Interpreter, typ *types.ArrayType, n int32) (types.Value, error) {
	if n < 0 {
		return nil, ErrIndexOutOfRange
	}
	switch typ.ElemKind {
	case types.KindI1:
		return make(types.TypedArray[bool], n), nil
	case types.KindI8:
		return make(types.TypedArray[int8], n), nil
	case types.KindI32:
		return make(types.TypedArray[int32], n), nil
	case types.KindI64:
		return make(types.TypedArray[int64], n), nil
	case types.KindF32:
		return make(types.TypedArray[float32], n), nil
	case types.KindF64:
		return make(types.TypedArray[float64], n), nil
	default:
		return types.NewArray(&i.heap, typ, int(n)), nil
	}
}

//op:array.len
func arrayLen[T types.Scalar](a types.TypedArray[T]) int32 {
	return int32(len(a))
}

//op:array.len
func arrayLenRef(a *types.Array) int32 {
	return int32(a.Len())
}

//op:array.len
func arrayLenHost(a *HostArray) int32 {
	return int32(a.Len())
}

//op:array.get
func arrayGet[T types.Scalar](a types.TypedArray[T], at int32) (v T, err error) {
	if n := int(at); uint(n) < uint(len(a)) {
		return a[n], nil
	}
	return v, ErrIndexOutOfRange
}

//op:array.get
func arrayGetRef(i *Interpreter, a *types.Array, at int32) (types.Boxed, error) {
	if n := int(at); uint(n) < uint(a.Len()) {
		v := a.Index(n)
		i.heap.Retain(v)
		return v, nil
	}
	return 0, ErrIndexOutOfRange
}

//op:array.get
func arrayGetHost(i *Interpreter, a *HostArray, at int32) (types.Boxed, error) {
	return a.Index(i, int(at))
}

//op:array.set
func arraySet[T types.Scalar](a types.TypedArray[T], at int32, v T) error {
	if n := int(at); uint(n) < uint(len(a)) {
		a[n] = v
		return nil
	}
	return ErrIndexOutOfRange
}

//op:array.set
func arraySetRef(a *types.Array, at int32, v types.Boxed) error {
	if err := within(a.Len(), at, 1); err != nil {
		return err
	}
	a.SetIndex(int(at), v)
	return nil
}

//op:array.set
func arraySetHost(i *Interpreter, a *HostArray, at int32, v types.Boxed) error {
	return a.SetIndex(i, int(at), v)
}

//op:array.fill
func arrayFill[T types.Scalar](a types.TypedArray[T], at int32, v T, n int32) error {
	if err := within(len(a), at, n); err != nil {
		return err
	}
	window := a[at : at+n]
	for k := range window {
		window[k] = v
	}
	return nil
}

//op:array.fill
func arrayFillRef(a *types.Array, at int32, v types.Boxed, n int32) error {
	if err := within(a.Len(), at, n); err != nil {
		return err
	}
	a.Fill(v, int(at), int(n))
	return nil
}

//op:array.fill
func arrayFillHost(i *Interpreter, a *HostArray, at int32, v types.Boxed, n int32) error {
	return a.Fill(i, v, int(at), int(n))
}

//op:array.copy
func arrayCopy[T types.Scalar](dst types.TypedArray[T], at int32, src types.TypedArray[T], from, n int32) error {
	if err := within(len(src), from, n); err != nil {
		return err
	}
	if err := within(len(dst), at, n); err != nil {
		return err
	}
	copy(dst[at:at+n], src[from:from+n])
	return nil
}

//op:array.copy
func arrayCopyRef(dst *types.Array, at int32, src *types.Array, from, n int32) error {
	if err := within(src.Len(), from, n); err != nil {
		return err
	}
	if err := within(dst.Len(), at, n); err != nil {
		return err
	}
	dst.Copy(int(at), src, int(from), int(n))
	return nil
}

// arrayCopyHost converts every element before it writes, so a failure writes
// nothing.
//
//op:array.copy
func arrayCopyHost(i *Interpreter, dst *HostArray, at int32, src types.Boxed, from, n int32) error {
	if n < 0 {
		return ErrIndexOutOfRange
	}
	if src.Kind() != types.KindRef {
		return ErrTypeMismatch
	}
	return i.lend(src.Ref(), int(from), int(n), func(vals []types.Boxed) error {
		return dst.write(i, int(at), vals)
	})
}

//op:array.delete
func arrayDelete(i *Interpreter, a types.Boxed, at int32) (types.Boxed, error) {
	if a.Kind() != types.KindRef {
		return 0, ErrTypeMismatch
	}
	addr := a.Ref()
	switch arr := i.heap.At(addr).(type) {
	case types.TypedArray[bool]:
		return remove(i, addr, arr, at, types.BoxI1)
	case types.TypedArray[int8]:
		return remove(i, addr, arr, at, types.BoxI8)
	case types.TypedArray[int32]:
		return remove(i, addr, arr, at, types.BoxI32)
	case types.TypedArray[int64]:
		return remove(i, addr, arr, at, i.boxI64)
	case types.TypedArray[float32]:
		return remove(i, addr, arr, at, types.BoxF32)
	case types.TypedArray[float64]:
		return remove(i, addr, arr, at, types.BoxF64)
	case *types.Array:
		if err := within(arr.Len(), at, 1); err != nil {
			return 0, err
		}
		v := arr.Index(int(at))
		i.heap.Retain(v)
		arr.Delete(int(at))
		return v, nil
	case *HostArray:
		v, err := arr.Index(i, int(at))
		if err != nil {
			return 0, err
		}
		if err := arr.Delete(int(at)); err != nil {
			i.heap.Release(v)
			return 0, err
		}
		return v, nil
	default:
		return 0, ErrTypeMismatch
	}
}

// remove takes the element at at out of the typed array at addr and returns it
// boxed, before anything changes.
func remove[T types.Scalar](i *Interpreter, addr int, a types.TypedArray[T], at int32, box func(T) types.Boxed) (types.Boxed, error) {
	if err := within(len(a), at, 1); err != nil {
		return 0, err
	}
	out := box(a[at])
	copy(a[at:], a[at+1:])
	i.heap.Set(addr, a[:len(a)-1])
	return out, nil
}

//op:array.slice
func arraySlice(i *Interpreter, a types.Boxed, start, end int32) types.Value {
	return i.slice(a, int(start), int(end))
}

// within traps unless the n elements from from lie within length.
func within(length int, from, n int32) error {
	if n < 0 || from < 0 || int(from)+int(n) > length {
		return ErrIndexOutOfRange
	}
	return nil
}

//op:array.new
func stackArrayNew(c *stackCompiler) func(*Interpreter) {
	idx := instr.ParseU16(c.code, c.ip+1)
	c.ip += 3
	if idx >= len(c.types) {
		return trapSegfault
	}
	typ, ok := c.types[idx].(*types.ArrayType)
	if !ok {
		return trapMismatch
	}
	switch typ.ElemKind {
	case types.KindI1:
		return newTyped(func(_ *Interpreter, v types.Boxed) bool { return v.Bool() })
	case types.KindI8:
		return newTyped(func(_ *Interpreter, v types.Boxed) int8 { return int8(v.I32()) })
	case types.KindI32:
		return newTyped(func(_ *Interpreter, v types.Boxed) int32 { return v.I32() })
	case types.KindI64:
		return newTyped((*Interpreter).borrowI64)
	case types.KindF32:
		return newTyped(func(_ *Interpreter, v types.Boxed) float32 { return v.F32() })
	case types.KindF64:
		return newTyped(func(_ *Interpreter, v types.Boxed) float64 { return v.F64() })
	}
	return func(i *Interpreter) {
		size := i.length(1)
		val := types.NewArray(&i.heap, typ, 0)
		val.Append(i.stack[i.sp-size-1 : i.sp-1]...)
		i.yield(size+1, i.heap.Add(val))
		i.fr.ip += 3
	}
}

// newTyped is array.new of a typed array, whose elements get reads.
func newTyped[T types.Scalar](get func(*Interpreter, types.Boxed) T) func(*Interpreter) {
	return func(i *Interpreter) {
		size := i.length(1)
		val := make(types.TypedArray[T], size)
		for j := range val {
			val[j] = get(i, i.stack[i.sp-size-1+j])
		}
		i.yield(size+1, i.heap.Add(val))
		i.fr.ip += 3
	}
}

//op:array.append
func stackArrayAppend(c *stackCompiler) func(*Interpreter) {
	c.ip++
	return func(i *Interpreter) {
		n := i.length(1)
		if i.sp < n+2 {
			panic(ErrStackUnderflow)
		}
		ref := i.stack[i.sp-n-2]
		if ref.Kind() != types.KindRef {
			panic(ErrTypeMismatch)
		}
		addr := ref.Ref()
		args := i.stack[i.sp-n-1 : i.sp-1]
		switch arr := i.heap.At(addr).(type) {
		case types.TypedArray[bool]:
			for _, arg := range args {
				arr = append(arr, arg.Bool())
			}
			i.heap.Set(addr, arr)
		case types.TypedArray[int8]:
			for _, arg := range args {
				arr = append(arr, int8(arg.I32()))
			}
			i.heap.Set(addr, arr)
		case types.TypedArray[int32]:
			for _, arg := range args {
				arr = append(arr, arg.I32())
			}
			i.heap.Set(addr, arr)
		case types.TypedArray[int64]:
			for _, arg := range args {
				arr = append(arr, i.borrowI64(arg))
			}
			i.heap.Set(addr, arr)
		case types.TypedArray[float32]:
			for _, arg := range args {
				arr = append(arr, arg.F32())
			}
			i.heap.Set(addr, arr)
		case types.TypedArray[float64]:
			for _, arg := range args {
				arr = append(arr, arg.F64())
			}
			i.heap.Set(addr, arr)
		case *types.Array:
			arr.Append(args...)
		case *HostArray:
			if err := arr.Append(i, args...); err != nil {
				panic(err)
			}
		default:
			panic(ErrTypeMismatch)
		}
		i.sp -= n + 1
		for k, value := range args {
			if value.Kind() == types.KindRef {
				args[k] = types.BoxedNull
				i.heap.Release(value)
			}
		}
		i.fr.ip++
	}
}

// length is the element count on top, over which count words each lie.
func (i *Interpreter) length(count int) int {
	if i.sp == 0 {
		panic(ErrStackUnderflow)
	}
	size := int(i.stack[i.sp-1].I32())
	if size < 0 {
		panic(ErrIndexOutOfRange)
	}
	if i.sp < size*count+1 {
		panic(ErrStackUnderflow)
	}
	return size
}

//op:array.iter
func stackArrayIter(c *stackCompiler) func(*Interpreter) {
	return c.iter()
}
