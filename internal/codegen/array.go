package codegen

import (
	"fmt"
	"reflect"
	"slices"

	"github.com/dave/jennifer/jen"
	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

// typedElem is one types.TypedArray instantiation: its Go type, the instr.Kind
// it stores, and how a boxed operand reads as an element.
type typedElem struct {
	typ  reflect.Type
	kind instr.Kind
	read func(word jen.Code) jen.Code
}

// typedElems lists the instantiations in dispatch order.
var typedElems = []typedElem{
	{reflect.TypeFor[types.TypedArray[bool]](), instr.KindI1, func(word jen.Code) jen.Code { return jen.Add(word).Dot("Bool").Call() }},
	{reflect.TypeFor[types.TypedArray[int8]](), instr.KindI8, func(word jen.Code) jen.Code { return jen.Id("int8").Call(jen.Add(word).Dot("I32").Call()) }},
	{reflect.TypeFor[types.TypedArray[int32]](), instr.KindI32, func(word jen.Code) jen.Code { return jen.Add(word).Dot("I32").Call() }},
	{reflect.TypeFor[types.TypedArray[int64]](), instr.KindI64, func(word jen.Code) jen.Code { return borrowI64(word) }},
	{reflect.TypeFor[types.TypedArray[float32]](), instr.KindF32, func(word jen.Code) jen.Code { return jen.Add(word).Dot("F32").Call() }},
	{reflect.TypeFor[types.TypedArray[float64]](), instr.KindF64, func(word jen.Code) jen.Code { return jen.Add(word).Dot("F64").Call() }},
}

func containerGet(state *state, current step) (value, error) {
	if len(state.stack) == 2 && current.op == instr.ARRAY_GET && typed(state.stack[0]) {
		container, index := state.stack[0], state.stack[1]
		box := boxElem(current.kind, jen.Id("array"), jen.Id("at"))
		hit := push(box)
		if container.object != nil {
			// The constant form names the element it boxes.
			hit = jen.Id("result").Op(":=").Add(box).Line().Add(push(jen.Id("result")))
		}
		read := append([]jen.Code{overflowAt(0)}, element(state, container, index, slices.Concat(index.check, index.body),
			hit,
			push(jen.Id("i").Dot("arrayGet").Call(container.raw, jen.Id("at"))),
		)...)
		state.stack = nil
		return value{op: current.op, head: container.head, compile: fused(container.head, slices.Concat(container.compile, index.compile), read...)}, nil
	}
	if len(state.stack) == 2 && current.op == instr.STRUCT_GET && isContainerSource(state.stack[0].op) && state.stack[0].declared != nil {
		return structGet(state, current)
	}
	if len(state.stack) != 1 {
		return value{}, fmt.Errorf("%s needs one constant index", instr.TypeOf(current.op).Mnemonic)
	}
	index := state.stack[0]
	compile := append([]jen.Code(nil), index.compile...)
	body := append([]jen.Code(nil), index.check...)
	body = append(body, index.body...)
	body = append(body, containerFallback(current.op, jen.Int().Call(index.raw), state.width)...)
	state.stack = nil
	return value{op: current.op, head: index.head, compile: fused(index.head, compile, body...)}, nil
}

// containerFallback emits ARRAY_GET and STRUCT_GET from a resolved index expression,
// delegating the per-representation read to (*Interpreter).arrayGet or
// (*Interpreter).structGet so this generated handler and every fused
// fallback that reaches the same generic case share one runtime copy of the
// dispatch instead of duplicating it in generated code.
func containerFallback(op instr.Opcode, index jen.Code, advance int) []jen.Code {
	method := "arrayGet"
	if op != instr.ARRAY_GET {
		method = "structGet"
	}
	return []jen.Code{
		underflow(1),
		jen.Id("ref").Op(":=").Id("i").Dot("stack").Index(jen.Id("i").Dot("sp").Op("-").Lit(1)),
		reference(jen.Id("ref")),
		jen.Id("addr").Op(":=").Id("ref").Dot("Ref").Call(),
		jen.Id("result").Op(":=").Id("i").Dot(method).Call(jen.Id("addr"), index),
		jen.Id("i").Dot("heap").Dot("Dec").Call(jen.Id("addr")),
		jen.Id("i").Dot("sp").Op("--"),
		push(jen.Id("result")),
		jen.Id("i").Dot("fr").Dot("ip").Op("+=").Lit(advance),
	}
}

func arrayStore(state *state, current step) (value, error) {
	if len(state.stack) != 3 {
		return value{}, fmt.Errorf("array.set needs three pending values")
	}

	container, index, val := state.stack[0], state.stack[1], state.stack[2]
	kind, ok := arrayKind(container.typ)
	if !ok {
		return value{}, fmt.Errorf("no fusion lowering for %s", instr.TypeOf(current.op).Mnemonic)
	}
	raw := val.raw
	if raw == nil {
		raw = val.boxed
	}

	if !typed(container) {
		return value{}, fmt.Errorf("no fusion lowering for %s", instr.TypeOf(current.op).Mnemonic)
	}

	compile := slices.Concat(container.compile, index.compile, val.compile)
	body := append([]jen.Code{overflowAt(0)}, element(state, container, index, slices.Concat(index.check, index.body, val.check, val.body),
		storeElem(kind, jen.Id("array"), jen.Id("at"), raw),
		jen.Id("i").Dot("arraySet").Call(container.raw, jen.Id("at"), val.boxed),
		jen.Return(),
	)...)
	state.stack = nil
	return value{op: current.op, head: container.head, compile: fused(container.head, compile, body...)}, nil
}

// typed reports whether container names the typed array it holds: a constant,
// or a slot of a declared type.
func typed(container value) bool {
	return container.object != nil || isContainerSource(container.op) && container.typ != nil
}

// element evaluates the container and operands, runs hit on the element at
// index of array, the typed array container holds, and moves past the
// instruction. A constant container of another type traps, and done ends its
// hit; a slot's container of another type takes miss.
func element(state *state, container, index value, operands []jen.Code, hit, miss jen.Code, done ...jen.Code) []jen.Code {
	advance := jen.Id("i").Dot("fr").Dot("ip").Op("+=").Lit(state.width)
	array := jen.List(jen.Id("array"), jen.Id("ok")).Op(":=").Id("i").Dot("heap").Dot("At")
	at := jen.Id("at").Op(":=").Int().Call(index.raw)
	guard := indexGuard(jen.Id("at"), jen.Lit(1), jen.Len(jen.Id("array")))
	if container.object != nil {
		return append(append(operands,
			array.Call(container.object).Assert(typeName(container.typ)),
			jen.If(jen.Op("!").Id("ok")).Block(jen.Panic(jen.Id("ErrTypeMismatch"))),
			at, guard, hit, advance,
		), done...)
	}
	return slices.Concat(container.check, container.body, operands, []jen.Code{
		reference(container.boxed), at,
		jen.If(array.Call(container.raw).Assert(typeName(container.typ)), jen.Id("ok")).Block(guard, hit, advance, jen.Return()),
		miss, advance, jen.Return(),
	})
}

func arrayNew() jen.Code {
	return assertType("ArrayType", arrayKindCases(
		func(e typedElem) jen.Code {
			return closure(underflow(1),
				jen.Id("size").Op(":=").Id("int").Call(top(1).Dot("I32").Call()),
				negative(jen.Id("size")),
				jen.If(jen.Id("i").Dot("sp").Op("<").Id("size").Op("+").Lit(1)).Block(jen.Panic(jen.Id("ErrStackUnderflow"))),
				jen.Id("val").Op(":=").Id("make").Call(e.array(), jen.Id("size")),
				jen.For(jen.Id("j").Op(":=").Lit(0), jen.Id("j").Op("<").Id("size"), jen.Id("j").Op("++")).Block(
					jen.Id("val").Index(jen.Id("j")).Op("=").Add(e.read(jen.Id("i").Dot("stack").Index(jen.Id("i").Dot("sp").Op("-").Id("size").Op("-").Lit(1).Op("+").Id("j")))),
				),
				// A wide element is released only once the array exists, so a
				// refused allocation leaves every operand.
				jen.Id("addr").Op(":=").Id("i").Dot("heap").Dot("Add").Call(jen.Id("val")),
				releaseElems(e, jen.Id("i").Dot("sp").Op("-").Id("size").Op("-").Lit(1), jen.Id("size")),
				jen.Id("i").Dot("sp").Op("-=").Id("size"),
				top(1).Op("=").Qual(typesPkg, "BoxRef").Call(jen.Id("addr")),
				jen.Id("i").Dot("fr").Dot("ip").Op("+=").Lit(3),
			)
		},
		closure(underflow(1),
			jen.Id("size").Op(":=").Id("int").Call(top(1).Dot("I32").Call()),
			negative(jen.Id("size")),
			jen.If(jen.Id("i").Dot("sp").Op("<").Id("size").Op("+").Lit(1)).Block(jen.Panic(jen.Id("ErrStackUnderflow"))),
			// The array is in the heap before it takes the operands, so a trap while
			// allocating leaves them with the stack.
			jen.Id("val").Op(":=").Qual(typesPkg, "NewArray").Call(jen.Op("&").Id("i").Dot("heap"), jen.Id("typ"), jen.Lit(0)),
			jen.Id("addr").Op(":=").Id("i").Dot("heap").Dot("Add").Call(jen.Id("val")),
			jen.Id("val").Dot("Append").Call(jen.Id("i").Dot("stack").Index(jen.Id("i").Dot("sp").Op("-").Id("size").Op("-").Lit(1).Op(":").Id("i").Dot("sp").Op("-").Lit(1)).Op("...")),
			jen.Id("i").Dot("sp").Op("-=").Id("size"),
			top(1).Op("=").Qual(typesPkg, "BoxRef").Call(jen.Id("addr")),
			jen.Id("i").Dot("fr").Dot("ip").Op("+=").Lit(3),
		),
	))
}

func arrayAppend() jen.Code {
	return handler(underflow(1),
		jen.Id("n").Op(":=").Id("int").Call(top(1).Dot("I32").Call()),
		negative(jen.Id("n")),
		jen.If(jen.Id("i").Dot("sp").Op("<").Id("n").Op("+").Lit(2)).Block(jen.Panic(jen.Id("ErrStackUnderflow"))),
		jen.Id("ref").Op(":=").Id("i").Dot("stack").Index(jen.Id("i").Dot("sp").Op("-").Id("n").Op("-").Lit(2)),
		reference(jen.Id("ref")),
		jen.Id("addr").Op(":=").Id("ref").Dot("Ref").Call(),
		jen.Id("base").Op(":=").Id("i").Dot("sp").Op("-").Id("n").Op("-").Lit(1),
		arrayHeap(func(e typedElem) []jen.Code {
			return []jen.Code{
				jen.For(jen.Id("k").Op(":=").Lit(0), jen.Id("k").Op("<").Id("n"), jen.Id("k").Op("++")).Block(
					jen.Id("arr").Op("=").Id("append").Call(jen.Id("arr"), e.read(jen.Id("i").Dot("stack").Index(jen.Id("base").Op("+").Id("k")))),
				),
				jen.Id("i").Dot("heap").Dot("Set").Call(jen.Id("addr"), jen.Id("arr")),
				releaseElems(e, jen.Id("base"), jen.Id("n")),
			}
		},
			genericArrayCase(jen.Id("arr").Dot("Append").Call(jen.Id("i").Dot("stack").Index(jen.Id("base"), jen.Id("base").Op("+").Id("n")).Op("..."))),
			hostArrayCase(
				check(jen.Id("arr").Dot("Append").Call(jen.Id("i"), jen.Id("i").Dot("stack").Index(jen.Id("base"), jen.Id("base").Op("+").Id("n")))),
				// The operands leave the stack before they are released, so a Close
				// that panics finds none of them there.
				jen.Id("i").Dot("sp").Op("-=").Id("n").Op("+").Lit(1),
				jen.For(jen.List(jen.Id("_"), jen.Id("val")).Op(":=").Range().Id("i").Dot("stack").Index(jen.Id("base"), jen.Id("base").Op("+").Id("n"))).Block(
					jen.Id("i").Dot("heap").Dot("Release").Call(jen.Id("val")),
				),
				next(),
				jen.Return(),
			),
		),
		jen.Id("i").Dot("sp").Op("-=").Id("n").Op("+").Lit(1),
		next(),
	)
}

// releaseElems releases the n operands from base that were read into elements
// of e; only an i64 can hold a heap cell.
func releaseElems(e typedElem, base, n jen.Code) jen.Code {
	if e.kind != instr.KindI64 {
		return jen.Null()
	}
	return jen.For(jen.List(jen.Id("_"), jen.Id("v")).Op(":=").Range().Id("i").Dot("stack").Index(base, jen.Add(base).Op("+").Add(n))).Block(
		jen.Id("i").Dot("heap").Dot("Release").Call(jen.Id("v")),
	)
}

func storeElem(kind instr.Kind, array, index, raw jen.Code) jen.Code {
	elem := jen.Add(array).Index(index)
	switch kind {
	case instr.KindI1:
		return elem.Op("=").Add(jen.Add(raw).Op("!=").Lit(0))
	case instr.KindI8:
		return elem.Op("=").Add(jen.Int8().Call(raw))
	case instr.KindI32:
		return elem.Op("=").Add(jen.Int32().Call(raw))
	case instr.KindI64:
		return elem.Op("=").Add(raw)
	case instr.KindF32:
		return elem.Op("=").Add(jen.Float32().Call(raw))
	case instr.KindF64:
		return elem.Op("=").Add(jen.Float64().Call(raw))
	default:
		panic(fmt.Sprintf("unsupported array element kind %s", kind))
	}
}

func boxElem(kind instr.Kind, array, index jen.Code) jen.Code {
	elem := jen.Add(array).Index(index)
	switch kind {
	case instr.KindI1:
		return jen.Qual(typesPkg, "BoxI1").Call(elem)
	case instr.KindI8:
		return jen.Qual(typesPkg, "BoxI8").Call(elem)
	case instr.KindI32:
		return jen.Qual(typesPkg, "BoxI32").Call(elem)
	case instr.KindI64:
		return jen.Id("i").Dot("boxI64").Call(elem)
	case instr.KindF32:
		return jen.Qual(typesPkg, "BoxF32").Call(elem)
	case instr.KindF64:
		return jen.Qual(typesPkg, "BoxF64").Call(elem)
	default:
		panic(fmt.Sprintf("unsupported array element kind %s", kind))
	}
}

func typeName(typ reflect.Type) jen.Code {
	return jen.Qual(typ.PkgPath(), typ.Name())
}

// arrayHeap dispatches on the array at heap address addr.
func arrayHeap(body func(typedElem) []jen.Code, rest ...jen.Code) jen.Code {
	return arraySwitch(jen.Id("arr").Op(":=").Id("i").Dot("heap").Dot("At").Call(jen.Id("addr")).Assert(jen.Type()), body, rest...)
}

// arraySwitch dispatches on the array behind subject: each typed instantiation
// lowers through body, rest handles the others, and any other type traps.
func arraySwitch(subject jen.Code, body func(typedElem) []jen.Code, rest ...jen.Code) jen.Code {
	cases := make([]jen.Code, 0, len(typedElems)+len(rest)+1)
	for _, e := range typedElems {
		cases = append(cases, jen.Case(e.array()).Block(body(e)...))
	}
	cases = append(cases, rest...)
	cases = append(cases, jen.Default().Block(jen.Panic(jen.Id("ErrTypeMismatch"))))
	return jen.Switch(subject).Block(cases...)
}

// hostArrayCase is the type-switch case of a host array view.
func hostArrayCase(body ...jen.Code) jen.Code {
	return jen.Case(jen.Op("*").Id("HostArray")).Block(body...)
}

// genericArrayCase is the type-switch case of a boxed array.
func genericArrayCase(body ...jen.Code) jen.Code {
	return jen.Case(jen.Op("*").Qual(typesPkg, "Array")).Block(body...)
}

// array is the type of a typed array of e.
func (e typedElem) array() jen.Code {
	return jen.Qual(typesPkg, "TypedArray").Index(jen.Id(e.typ.Elem().Name()))
}

// arrayKindCases dispatches on the element kind of typ: each typed kind lowers
// through typed, and generic handles every other.
func arrayKindCases(body func(typedElem) jen.Code, generic jen.Code) jen.Code {
	cases := make([]jen.Code, 0, len(typedElems)+1)
	for _, e := range typedElems {
		cases = append(cases, jen.Case(jen.Qual(typesPkg, e.kindConst())).Block(jen.Return(body(e))))
	}
	cases = append(cases, jen.Default().Block(jen.Return(generic)))
	return jen.Switch(jen.Id("typ").Dot("ElemKind")).Block(cases...)
}

// kindConst is the types.Kind constant name of e.
func (e typedElem) kindConst() string {
	return "Kind" + must(fieldKindName(e.kind))
}

// negative traps on a size below zero.
func negative(size jen.Code) jen.Code {
	return jen.If(jen.Add(size).Op("<").Lit(0)).Block(jen.Panic(jen.Id("ErrIndexOutOfRange")))
}

func indexGuard(offset, size, length jen.Code) jen.Code {
	return jen.If(jen.Add(offset).Op("<").Lit(0).Op("||").Add(offset).Op("+").Add(size).Op(">").Add(length)).Block(
		jen.Panic(jen.Id("ErrIndexOutOfRange")),
	)
}
