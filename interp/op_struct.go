package interp

import (
	"math"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

//op:struct.new_default
func structNewDefault(i *Interpreter, typ *types.StructType) types.Value {
	return types.NewStruct(&i.heap, typ)
}

//op:struct.get
func structGet(i *Interpreter, s *types.Struct, at int32) (types.Boxed, error) {
	if err := within(len(s.Typ.Fields), at, 1); err != nil {
		return 0, ErrSegmentationFault
	}
	n := int(at)
	data := s.Raw(n)
	switch kind := s.Typ.Fields[n].Kind; kind {
	case types.KindI1, types.KindI8, types.KindI32, types.KindF32, types.KindF64:
		return types.BoxWord(kind, data), nil
	case types.KindI64:
		return i.boxI64(int64(data)), nil
	case types.KindRef:
		v := types.Boxed(data)
		i.heap.Retain(v)
		return v, nil
	default:
		return 0, ErrTypeMismatch
	}
}

//op:struct.get
func structGetHost(i *Interpreter, s *HostStruct, at int32) (types.Boxed, error) {
	return s.Field(i, int(at))
}

//op:struct.set
func structSet(i *Interpreter, s *types.Struct, at int32, v types.Boxed) error {
	if err := within(len(s.Typ.Fields), at, 1); err != nil {
		return ErrSegmentationFault
	}
	n := int(at)
	switch s.Typ.Fields[n].Kind {
	case types.KindI1:
		var bit uint64
		if v.Bool() {
			bit = 1
		}
		s.SetRaw(n, bit)
	case types.KindI8:
		s.SetRaw(n, uint64(uint32(int32(v.I8()))))
	case types.KindI32:
		s.SetRaw(n, uint64(uint32(v.I32())))
	case types.KindI64:
		s.SetRaw(n, uint64(i.borrowI64(v)))
	case types.KindF32:
		s.SetRaw(n, uint64(math.Float32bits(v.F32())))
	case types.KindF64:
		s.SetRaw(n, math.Float64bits(v.F64()))
	case types.KindRef:
		s.SetField(n, v)
	default:
		return ErrTypeMismatch
	}
	return nil
}

//op:struct.set
func structSetHost(i *Interpreter, s *HostStruct, at int32, v types.Boxed) error {
	return s.SetField(i, int(at), v)
}

//op:struct.new
func stackStructNew(c *stackCompiler) func(*Interpreter) {
	idx := instr.ParseU16(c.code, c.ip+1)
	c.ip += 3
	if idx >= len(c.types) {
		return trapSegfault
	}
	typ, ok := c.types[idx].(*types.StructType)
	if !ok {
		return trapMismatch
	}
	size := len(typ.Fields)
	var wide []int
	for j, f := range typ.Fields {
		switch f.Kind {
		case types.KindI32, types.KindI8, types.KindI1, types.KindF32, types.KindF64, types.KindRef:
		case types.KindI64:
			wide = append(wide, j)
		default:
			return trapMismatch
		}
	}
	return func(i *Interpreter) {
		if i.sp < size {
			panic(ErrStackUnderflow)
		}
		for _, j := range wide {
			i.borrowI64(i.stack[i.sp-size+j])
		}
		args := i.stack[i.sp-size : i.sp]
		i.yield(size, i.heap.Add(types.NewStruct(&i.heap, typ, args...)))
		i.fr.ip += 3
	}
}
