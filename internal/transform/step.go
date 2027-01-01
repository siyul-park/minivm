package transform

import (
	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

// Static is what is known of one stack operand before the code runs.
type Static struct {
	Kind types.Kind
	// Type is the declared type of the value, nil when unknown. Only a hint:
	// nothing enforces it at run time.
	Type types.Type
	// Ref is the constant cell the value is, 0 when unknown.
	Ref int
	// Int is the value of a constant i32, which Const reports.
	Int   int32
	Const bool
}

// Stack is the operand stack Step reads.
type Stack interface {
	Depth() int
	// Operand is the operand i below the top, 0 the top.
	Operand(i int) Static
}

// Effect is what an instruction does to the operand stack: it takes Pops
// operands and yields Yields, lowest first. A nil type is a result whose kind
// is known only at run time.
type Effect struct {
	Pops   int
	Yields []types.Type
}

// walked is the function type of a built-in walker (map.iter, array.iter,
// string.iter): it takes and returns nothing.
var walked = &types.FunctionType{}

// yields is, per opcode, the results instr declares, nil entries for those of
// any kind.
var yields = func() (out [256][]types.Type) {
	for n := range out {
		for _, kind := range instr.TypeOf(instr.Opcode(n)).Push {
			var t types.Type
			if kind != instr.KindAny {
				t = basic(types.Kind(kind))
			}
			out[n] = append(out[n], t)
		}
	}
	return out
}()

// Join is the kind a value has where paths bring a and b: their shared kind,
// else a reference, the boxed word of either.
func Join(a, b types.Kind) types.Kind {
	if a == b {
		return a
	}
	return types.KindRef
}

// ScalarArrays are the types of the arrays array.slice makes of scalars. Native
// code takes one from the bins past those of the program's types, in this order.
func ScalarArrays() []types.Type {
	return []types.Type{
		types.TypeI1Array(), types.TypeI8Array(), types.TypeI32Array(),
		types.TypeI64Array(), types.TypeF32Array(), types.TypeF64Array(),
	}
}

// Delivered is the type of the continuation a clause of tag receives when the
// body of a continuation of type cont suspends with it.
func Delivered(cont *types.FunctionType, tag *types.Tag) *types.FunctionType {
	return &types.FunctionType{Params: tag.Type.Returns, Returns: cont.Returns}
}

// Constant is what constant index pushes and its word: a wide i64 held in a
// cell is its value.
func (m *Module) Constant(index int) (Static, uint64, bool) {
	if index >= len(m.Constants) {
		return Static{}, 0, false
	}
	boxed := m.Constants[index]
	v, word := Static{Kind: boxed.Kind()}, boxed.Word()
	switch v.Kind {
	case types.KindRef:
		object := m.Objects[boxed.Ref()]
		if object.I64 != nil {
			return Static{Kind: types.KindI64}, uint64(*object.I64), true
		}
		v.Ref, v.Type = boxed.Ref(), object.Type
	case types.KindI32:
		v.Int, v.Const = boxed.I32(), true
	}
	return v, word, true
}

// Step returns the effect of inst on stack. It fails for an instruction whose
// operands cannot be typed: too few, of another kind than it takes, or of a
// type that leaves its arity or results open. The instructions that only move
// operands, and the loads and constants, are not Step's.
func (m *Module) Step(inst instr.Instruction, stack Stack) (Effect, bool) {
	code := inst.Opcode()
	row := instr.TypeOf(code)
	depth := stack.Depth()
	for i, want := range row.Pop {
		if i >= depth || want != instr.KindAny && instr.Kind(stack.Operand(i).Kind).Repr() != want.Repr() {
			return Effect{}, false
		}
	}

	var effect Effect
	var ok bool
	switch code {
	case instr.SELECT, instr.ARRAY_GET, instr.ARRAY_DELETE, instr.STRUCT_GET, instr.MAP_GET, instr.MAP_LOOKUP, instr.REF_CAST, instr.REF_TO_VALUE, instr.REF_TO_POINTER, instr.I32_AND, instr.I32_OR, instr.I32_XOR:
		effect, ok = m.read(inst, stack), true
	case instr.MAP_NEW_DEFAULT, instr.ARRAY_NEW_DEFAULT, instr.STRUCT_NEW_DEFAULT, instr.STRUCT_NEW, instr.ARRAY_NEW, instr.MAP_NEW, instr.ARRAY_APPEND,
		instr.CLOSURE_NEW, instr.CONT_NEW, instr.MAP_ITER, instr.ARRAY_ITER, instr.STRING_ITER:
		effect, ok = m.build(inst, stack)
	case instr.CALL, instr.RETURN_CALL, instr.RESUME, instr.RESUME_THROW, instr.SUSPEND:
		effect, ok = m.transfer(inst, stack)
	default:
		effect, ok = declared(code)
	}
	if !ok || depth < effect.Pops {
		return Effect{}, false
	}
	return effect, true
}

// read types the instructions whose results depend on what their operands hold.
func (m *Module) read(inst instr.Instruction, stack Stack) Effect {
	switch code := inst.Opcode(); code {
	case instr.SELECT:
		a, b := peek(stack, 2), peek(stack, 1)
		if a.Kind != b.Kind {
			return Effect{Pops: 3, Yields: []types.Type{nil}}
		}
		t := a.Type
		if t == nil || t != b.Type {
			t = basic(a.Kind)
		}
		return Effect{Pops: 3, Yields: []types.Type{t}}

	case instr.ARRAY_GET, instr.ARRAY_DELETE:
		var elem types.Type
		if a := m.array(peek(stack, 1)); a != nil {
			elem = a.Elem
		}
		return Effect{Pops: 2, Yields: []types.Type{elem}}

	case instr.STRUCT_GET:
		var field types.Type
		record, index := m.record(peek(stack, 1)), peek(stack, 0)
		if record != nil && index.Const && index.Int >= 0 && int(index.Int) < len(record.Fields) {
			field = record.Fields[index.Int].Type
		}
		return Effect{Pops: 2, Yields: []types.Type{field}}

	case instr.MAP_GET, instr.MAP_LOOKUP:
		var elem types.Type
		if t, ok := peek(stack, 1).Type.(*types.MapType); ok {
			elem = t.Elem
		}
		if code == instr.MAP_LOOKUP {
			return Effect{Pops: 2, Yields: []types.Type{elem, types.TypeI1()}}
		}
		return Effect{Pops: 2, Yields: []types.Type{elem}}

	case instr.REF_TO_VALUE, instr.REF_TO_POINTER:
		t := peek(stack, 0).Type
		if t == nil {
			t = types.TypeAny()
		}
		return Effect{Pops: 1, Yields: []types.Type{t}}

	case instr.REF_CAST:
		t, kind := m.named(inst), peek(stack, 0).Kind
		if t == nil || kind != types.KindRef && t.Kind() != kind {
			t = basic(kind)
		}
		return Effect{Pops: 1, Yields: []types.Type{t}}

	default:
		// A bitwise operation keeps the kind its operands share, as the
		// interpreter computes it on the boxed words: two i1 or two i8 give one.
		a, b := peek(stack, 1), peek(stack, 0)
		kind := types.KindI32
		if a.Kind == b.Kind && a.Kind != types.KindRef {
			kind = a.Kind
		}
		return Effect{Pops: 2, Yields: []types.Type{basic(kind)}}
	}
}

// build types the instructions that make a heap object, which take as many
// operands as their type, function or count operand says.
func (m *Module) build(inst instr.Instruction, stack Stack) (Effect, bool) {
	one := func(pops int, t types.Type) (Effect, bool) {
		return Effect{Pops: pops, Yields: []types.Type{t}}, true
	}
	switch code := inst.Opcode(); code {
	case instr.MAP_NEW_DEFAULT:
		t, _ := m.named(inst).(*types.MapType)
		return one(1, refOr(t))

	case instr.ARRAY_NEW_DEFAULT:
		array, ok := m.named(inst).(*types.ArrayType)
		if !ok {
			return Effect{}, false
		}
		return one(1, array)

	case instr.STRUCT_NEW_DEFAULT, instr.STRUCT_NEW:
		record, ok := m.named(inst).(*types.StructType)
		if !ok {
			return Effect{}, false
		}
		if code == instr.STRUCT_NEW_DEFAULT {
			return one(0, record)
		}
		return one(len(record.Fields), record)

	case instr.MAP_ITER, instr.ARRAY_ITER, instr.STRING_ITER:
		if int(inst.Operand(0)) >= len(m.Tags) {
			return Effect{}, false
		}
		return one(1, types.NewContinuationType(walked))

	case instr.CONT_NEW:
		t := types.TypeAny()
		if fn, ok := peek(stack, 0).Type.(*types.FunctionType); ok {
			t = types.NewContinuationType(fn)
		}
		return one(1, t)

	case instr.CLOSURE_NEW:
		ref := peek(stack, 0).Ref
		if ref <= 0 || m.Objects[ref].Function == nil {
			return Effect{}, false
		}
		fn := m.Objects[ref].Function
		return one(1+len(fn.Captures), refOr(fn.Typ))

	default:
		top := peek(stack, 0)
		if top.Kind != types.KindI32 || !top.Const || top.Int < 0 {
			return Effect{}, false
		}
		count := int(top.Int)
		switch code {
		case instr.MAP_NEW:
			t, _ := m.named(inst).(*types.MapType)
			return one(1+count*2, refOr(t))
		case instr.ARRAY_APPEND:
			return one(2+count, asRef(peek(stack, count+1).Type))
		default:
			return one(1+count, asRef(m.named(inst)))
		}
	}
}

// transfer types the instructions that hand operands to another frame.
func (m *Module) transfer(inst instr.Instruction, stack Stack) (Effect, bool) {
	switch code := inst.Opcode(); code {
	case instr.CALL, instr.RETURN_CALL:
		fn, ok := peek(stack, 0).Type.(*types.FunctionType)
		if !ok {
			return Effect{}, false
		}
		return Effect{Pops: 1 + len(fn.Params), Yields: fn.Returns}, true

	case instr.SUSPEND:
		idx := int(inst.Operand(0))
		if idx >= len(m.Tags) || m.Tags[idx].Type == nil {
			return Effect{}, false
		}
		return Effect{Pops: len(m.Tags[idx].Type.Params), Yields: m.Tags[idx].Type.Returns}, true

	default:
		cont, ok := peek(stack, 0).Type.(*types.ContinuationType)
		if !ok {
			return Effect{}, false
		}
		passes := len(cont.Func.Params)
		if code == instr.RESUME_THROW {
			passes = 1
		}
		return Effect{Pops: 1 + passes, Yields: cont.Func.Returns}, true
	}
}

// named is the type inst's type operand names, nil when it names none.
func (m *Module) named(inst instr.Instruction) types.Type {
	idx := int(inst.Operand(0))
	if idx >= len(m.Types) {
		return nil
	}
	return m.Types[idx]
}

// array is the declared type of the array v holds, nil when unknown.
func (m *Module) array(v Static) *types.ArrayType {
	t, _ := m.typ(v).(*types.ArrayType)
	return t
}

// record is array for a struct.
func (m *Module) record(v Static) *types.StructType {
	t, _ := m.typ(v).(*types.StructType)
	return t
}

// typ is the static type of v, else the type of the constant cell it is.
func (m *Module) typ(v Static) types.Type {
	if v.Type != nil || v.Ref == 0 {
		return v.Type
	}
	return m.Objects[v.Ref].Type
}

// declared is the effect instr states for code, which fails when it states
// none. A result of any kind is known only at run time.
func declared(code instr.Opcode) (Effect, bool) {
	row := instr.TypeOf(code)
	if row.Pop == nil && row.Push == nil {
		return Effect{}, false
	}
	return Effect{Pops: len(row.Pop), Yields: yields[code]}, true
}

// peek is the operand i below the top of stack, one of no kind past its
// bottom, which Step refuses the effect of anyway.
func peek(stack Stack, i int) Static {
	if i >= stack.Depth() {
		return Static{Kind: types.KindAny}
	}
	return stack.Operand(i)
}

// basic is the basic type of kind, TypeAny for a reference.
func basic(kind types.Kind) types.Type {
	switch kind {
	case types.KindI1:
		return types.TypeI1()
	case types.KindI8:
		return types.TypeI8()
	case types.KindI32:
		return types.TypeI32()
	case types.KindI64:
		return types.TypeI64()
	case types.KindF32:
		return types.TypeF32()
	case types.KindF64:
		return types.TypeF64()
	case types.KindRef:
		return types.TypeAny()
	default:
		return nil
	}
}

// asRef is t when it is the type of a reference, else any.
func asRef(t types.Type) types.Type {
	if t == nil || t.Kind() != types.KindRef {
		return types.TypeAny()
	}
	return t
}

// refOr is t, the static type of a reference, or any when t is nil.
func refOr[T interface {
	comparable
	types.Type
}](t T) types.Type {
	var none T
	if t == none {
		return types.TypeAny()
	}
	return t
}
