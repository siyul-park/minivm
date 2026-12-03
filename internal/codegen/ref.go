package codegen

import (
	"fmt"
	"slices"

	"github.com/dave/jennifer/jen"
	"github.com/siyul-park/minivm/instr"
)

func refOp(state *state, current step) (value, error) {
	switch current.op {
	case instr.REF_NULL, instr.DUP:
		return produce(state, current)
	case instr.DROP, instr.REF_IS_NULL:
		return consume(state, current)
	default:
		return value{}, fmt.Errorf("unsupported ref opcode %s", instr.TypeOf(current.op).Mnemonic)
	}
}

func produce(state *state, current step) (value, error) {
	result := value{at: -1, op: current.op, head: current.op}
	if !state.standalone {
		result.at = state.offset
	}
	switch current.op {
	case instr.REF_NULL:
		result.boxed = jen.Qual(typesPkg, "BoxedNull")
		result.check = append(result.check, overflowAt(result.at))
		result.push = append(result.push, result.check...)
		result.push = append(result.push,
			jen.Id("i").Dot("heap").Dot("Inc").Call(jen.Lit(0), jen.Lit(1)),
			jen.Id("i").Dot("stack").Index(jen.Id("i").Dot("sp")).Op("=").Add(result.boxed),
			jen.Id("i").Dot("sp").Op("++"),
			next(),
		)
	case instr.DUP:
		result.boxed = jen.Id("value")
		result.check = append(result.check,
			jen.If(jen.Id("i").Dot("sp").Op("==").Lit(0)).Block(fail("ErrStackUnderflow", result.at)),
			overflowAt(result.at),
		)
		result.body = append(result.body,
			jen.Id("value").Op(":=").Id("i").Dot("stack").Index(jen.Id("i").Dot("sp").Op("-").Lit(1)),
		)
		result.push = append(result.push, result.check...)
		result.push = append(result.push, result.body...)
		result.push = append(result.push,
			jen.Id("i").Dot("heap").Dot("Retain").Call(jen.Id("value")),
			jen.Id("i").Dot("stack").Index(jen.Id("i").Dot("sp")).Op("=").Id("value"),
			jen.Id("i").Dot("sp").Op("++"),
			next(),
		)
	}
	if state.standalone {
		result.handler = standalone(current.op, result.compile, result.push)
		return result, nil
	}
	state.stack = append(state.stack, result)
	return result, nil
}

func consume(state *state, current step) (value, error) {
	input, err := operand(state, current)
	if err != nil {
		return value{}, err
	}
	compile, body := append([]jen.Code(nil), input.compile...), append([]jen.Code(nil), input.check...)

	switch current.op {
	case instr.DROP:
		if input.resident {
			body = append(body, input.body...)
			body = append(body, input.drop...)
			body = append(body, jen.Id("i").Dot("sp").Op("--"))
		}
		body = append(body, jen.Id("i").Dot("fr").Dot("ip").Op("+=").Lit(state.width))
	case instr.REF_IS_NULL:
		if !input.resident && input.room {
			body = append(body, overflowAt(input.at))
		}
		body = append(body, input.body...)
		condition := jen.Add(input.boxed).Op("==").Qual(typesPkg, "BoxedNull")
		if feedsBranch(state, current) {
			result := value{op: current.op, head: input.head, compile: compile, check: input.check, body: input.body, raw: condition}
			state.stack = []value{result}
			return result, nil
		}
		body = append(body, settle(state, input, jen.Qual(typesPkg, "BoxI1").Call(condition))...)
	}
	return conclude(state, current, input, compile, body), nil
}

func refNew() jen.Code {
	return handler(underflow(1),
		jen.Id("v").Op(":=").Add(top(1)),
		jen.If(jen.Id("v").Dot("Kind").Call().Op("==").Qual(typesPkg, "KindRef")).Block(jen.Panic(jen.Id("ErrTypeMismatch"))),
		top(1).Op("=").Qual(typesPkg, "BoxRef").Call(jen.Id("i").Dot("heap").Dot("Add").Call(jen.Qual(typesPkg, "Unbox").Call(jen.Id("v")))),
		next())
}

func refGet() jen.Code {
	return handler(jen.Var().Id("val").Qual(typesPkg, "Boxed"),
		jen.Block(underflow(1),
			container(1),
			jen.Switch(jen.Id("i").Dot("heap").Dot("At").Call(jen.Id("addr")).Assert(jen.Type())).Block(jen.Case(
				jen.Qual(typesPkg, "I1"), jen.Qual(typesPkg, "I8"),
				jen.Qual(typesPkg, "I32"), jen.Qual(typesPkg, "I64"),
				jen.Qual(typesPkg, "F32"), jen.Qual(typesPkg, "F64"),
			).Block(),
				jen.Default().Block(jen.Panic(jen.Id("ErrTypeMismatch")))),
			jen.Id("result").Op(":=").Id("i").Dot("box").Call(jen.Id("i").Dot("heap").Dot("At").Call(jen.Id("addr"))),
			jen.Id("i").Dot("heap").Dot("Dec").Call(jen.Id("addr")),
			jen.Id("i").Dot("sp").Op("--"),
			jen.Id("val").Op("=").Id("result")),
		jen.Id("i").Dot("stack").Index(jen.Id("i").Dot("sp")).Op("=").Id("val"),
		jen.Id("i").Dot("sp").Op("++"),
		next())
}

func refSet() jen.Code {
	return handler(underflow(2),
		jen.Id("value").Op(":=").Add(top(1)),
		jen.Id("ref").Op(":=").Add(top(2)),
		jen.If(jen.Id("value").Dot("Kind").Call().Op("==").Qual(typesPkg, "KindRef")).Block(jen.Panic(jen.Id("ErrTypeMismatch"))),
		reference(jen.Id("ref")),
		jen.Id("addr").Op(":=").Id("ref").Dot("Ref").Call(),
		jen.If(jen.Op("!").Id("scalar").Call(jen.Id("i").Dot("heap").Dot("At").Call(jen.Id("addr")))).Block(jen.Panic(jen.Id("ErrTypeMismatch"))),
		jen.Id("i").Dot("heap").Dot("Set").Call(jen.Id("addr"), jen.Qual(typesPkg, "Unbox").Call(jen.Id("value"))),
		jen.Id("i").Dot("sp").Op("-=").Lit(2),
		jen.Id("i").Dot("heap").Dot("Dec").Call(jen.Id("addr")),
		next())
}

// refTest lowers ref.test: whether ref.cast of the type would not trap. Fused behind a dup it
// hands its branch a raw condition, which the dup's retain and the test's release would leave
// untouched. It binds typ for the steps its br_if absorbs.
func refTest(state *state, current step) (value, error) {
	if state.standalone {
		body := append([]jen.Code{underflow(1), jen.Id("val").Op(":=").Add(top(1))}, test()...)
		return value{op: current.op, head: current.op, handler: typeAt(
			jen.Id("typ").Op(":=").Id("c").Dot("types").Index(jen.Id("idx")),
			jen.Return(closure(append(body,
				jen.Id("i").Dot("heap").Dot("Release").Call(jen.Id("val")),
				top(1).Op("=").Id("cond"),
				jen.Id("i").Dot("fr").Dot("ip").Op("+=").Lit(3))...)))}, nil
	}
	input, err := operand(state, current)
	if err != nil {
		return value{}, err
	}
	if !feedsBranch(state, current) {
		return value{}, fmt.Errorf("%s fuses only into a branch", instr.TypeOf(current.op).Mnemonic)
	}
	state.typ = jen.Id("typ")
	compile := slices.Concat(input.compile, []jen.Code{
		u16("idx", adjust(jen.Id("start"), state.offset)),
		jen.If(jen.Id("idx").Op(">=").Id("len").Call(jen.Id("c").Dot("types"))).Block(reject(state.label)),
		jen.Id("typ").Op(":=").Id("c").Dot("types").Index(jen.Id("idx")),
	})
	body := slices.Concat(input.body, []jen.Code{jen.Id("val").Op(":=").Add(input.boxed)}, test())
	result := value{op: current.op, head: input.head, compile: compile, check: input.check, body: body, raw: jen.Id("cond").Dot("Bool").Call()}
	state.stack = []value{result}
	return result, nil
}

// refCast lowers ref.cast: it traps unless the operand is of the type, and
// leaves the operand a reference. A cast to a scalar type yields the value
// instead: a heap cell is unboxed and released, except a wide i64, which is a
// heap cell as a value. Absorbed by a br_if edge it follows the ref.test of the same type, which
// decided the cast already: it only unboxes, using the type that test bound, and leaves the frame
// to its edge.
func refCast(state *state, current step) (value, error) {
	unboxed := func(typ jen.Code) jen.Code {
		return jen.Id("unboxed").Op(":=").Add(typ).Dot("Kind").Call().Op("!=").Qual(typesPkg, "KindRef")
	}
	run := []jen.Code{
		jen.Id("val").Op(":=").Add(top(1)),
		cast(replace, jen.Panic(jen.Id("ErrTypeMismatch"))),
	}
	if !state.standalone {
		if state.typ == nil {
			return value{}, fmt.Errorf("%s needs the type an earlier ref.test bound", instr.TypeOf(current.op).Mnemonic)
		}
		body := jen.If(jen.Id("unboxed").Op("&&").Add(top(1)).Dot("Kind").Call().Op("==").Qual(typesPkg, "KindRef")).Block(
			jen.Id("addr").Op(":=").Add(top(1)).Dot("Ref").Call(),
			jen.Id("ref").Op(":=").Id("i").Dot("heap").Dot("At").Call(jen.Id("addr")),
			cell(replace),
		)
		return value{op: current.op, head: current.op, compile: []jen.Code{unboxed(state.typ)}, body: []jen.Code{body}}, nil
	}
	return value{op: current.op, head: current.op, handler: typeAt(
		jen.Id("typ").Op(":=").Id("c").Dot("types").Index(jen.Id("idx")),
		unboxed(jen.Id("typ")),
		jen.Return(closure(slices.Concat([]jen.Code{underflow(1)}, run, []jen.Code{jen.Id("i").Dot("fr").Dot("ip").Op("+=").Lit(3)})...)))}, nil
}

// brOnCastFail lowers br_on_cast_fail: it casts the operand as ref.cast does
// and falls through on a hit; on a miss it leaves the operand untouched and
// branches.
func brOnCastFail() jen.Code {
	advance := width(instr.BR_ON_CAST_FAIL)
	edge := func(spent ...jen.Code) jen.Code {
		miss := append([]jen.Code{
			jen.Id("f").Op(":=").Id("i").Dot("fr"),
			jen.Id("f").Dot("ip").Op("+=").Id("offset").Op("+").Lit(advance),
		}, spent...)
		return jen.Return(closure(underflow(1),
			jen.Id("val").Op(":=").Add(top(1)),
			cast(replace, append(miss, jen.Return())...),
			jen.Id("i").Dot("fr").Dot("ip").Op("+=").Lit(advance)))
	}
	return threaderFunc(
		u16("idx", jen.Id("c").Dot("ip")),
		jen.Id("offset").Op(":=").Qual(instrPkg, "ParseI16").Call(jen.Id("c").Dot("code"), jen.Id("c").Dot("ip").Op("+").Lit(3)),
		jen.Id("c").Dot("ip").Op("+=").Lit(advance),
		jen.If(jen.Id("idx").Op(">=").Id("len").Call(jen.Id("c").Dot("types"))).Block(jen.Return(closure(jen.Panic(jen.Id("ErrSegmentationFault"))))),
		jen.Id("typ").Op(":=").Id("c").Dot("types").Index(jen.Id("idx")),
		jen.Id("unboxed").Op(":=").Id("typ").Dot("Kind").Call().Op("!=").Qual(typesPkg, "KindRef"),
		jen.If(jen.Id("offset").Op("+").Lit(advance).Op("<=").Lit(0)).Block(edge(spend(nil))),
		edge(),
	)
}

// castCallouts lowers the callouts of ref.test, ref.cast, and
// br_on_cast_fail.
func castCallouts() []jen.Code {
	hit := func(box jen.Code) []jen.Code { return []jen.Code{jen.Return(box)} }
	return []jen.Code{
		callout("testCallout", append(test(), jen.Return(jen.Id("cond")))...),
		callout("castCallout",
			jen.Id("unboxed").Op(":=").Id("typ").Dot("Kind").Call().Op("!=").Qual(typesPkg, "KindRef"),
			cast(hit, jen.Panic(jen.Id("ErrTypeMismatch"))),
			jen.Return(jen.Id("val"))),
		callout("failCallout",
			cast(nil, jen.Return(jen.Qual(typesPkg, "BoxI1").Call(jen.Lit(false)))),
			jen.Return(jen.Qual(typesPkg, "BoxI1").Call(jen.Lit(true)))),
	}
}

// callout lowers the JIT's serve of a cast operation as a function of the
// operand words: the same test and cast rules as the handlers, with the
// result word returned and no stack or count touched.
func callout(name string, body ...jen.Code) jen.Code {
	return jen.Func().Id(name).Params(
		jen.Id("i").Op("*").Id("Interpreter"),
		jen.Id("code").Index().Byte(),
		jen.Id("args").Index(jen.Lit(3)).Qual(typesPkg, "Boxed"),
	).Qual(typesPkg, "Boxed").Block(append([]jen.Code{
		jen.Id("typ").Op(":=").Id("i").Dot("types").Index(jen.Id("index").Call(jen.Id("code"))),
		jen.Id("val").Op(":=").Id("args").Index(jen.Lit(0)),
	}, body...)...)
}

// test declares cond as whether the operand val casts to typ: whether cast would not miss.
func test() []jen.Code {
	return []jen.Code{
		jen.Id("cond").Op(":=").Qual(typesPkg, "BoxI1").Call(jen.Lit(true)),
		cast(nil, jen.Id("cond").Op("=").Qual(typesPkg, "BoxI1").Call(jen.Lit(false))),
	}
}

// cast checks the operand val against typ and runs miss when it is not of the
// type. For a scalar target a heap cell is unboxed by into, which takes the
// box of the cell; a nil into leaves the operand alone.
func cast(into func(box jen.Code) []jen.Code, miss ...jen.Code) jen.Code {
	hit := []jen.Code{
		jen.Id("addr").Op(":=").Id("val").Dot("Ref").Call(),
		jen.Id("ref").Op(":=").Id("i").Dot("heap").Dot("At").Call(jen.Id("addr")),
		jen.If(jen.Op("!").Id("typ").Dot("Cast").Call(jen.Id("ref").Dot("Type").Call())).Block(miss...),
	}
	if into != nil {
		hit = append(hit, jen.If(jen.Id("unboxed")).Block(cell(into)))
	}
	return jen.Switch(jen.Id("kind").Op(":=").Id("val").Dot("Kind").Call(), jen.Id("kind")).Block(jen.Case(jen.Qual(typesPkg, "KindRef")).Block(hit...),
		jen.Default().Block(jen.If(jen.Op("!").Id("typ").Dot("Cast").Call(jen.Id("val").Dot("Type").Call())).Block(miss...)))
}

// cell runs into with the box of the scalar heap cell ref, which a cast to a scalar type yields
// as the value, unless it is a wide i64: that is a heap cell as a value.
func cell(into func(box jen.Code) []jen.Code) jen.Code {
	return jen.If(jen.List(jen.Id("wide"), jen.Id("ok")).Op(":=").Id("ref").Assert(jen.Qual(typesPkg, "I64")), jen.Op("!").Id("ok").Op("||").Qual(typesPkg, "IsBoxable").Call(jen.Int64().Call(jen.Id("wide")))).Block(
		into(jen.Id("i").Dot("box").Call(jen.Id("ref")))...)
}

// replace replaces the operand with the scalar box of the heap cell ref it
// names and releases the cell.
func replace(box jen.Code) []jen.Code {
	return []jen.Code{
		top(1).Op("=").Add(box),
		jen.Id("i").Dot("heap").Dot("Dec").Call(jen.Id("addr")),
	}
}

// refCompare lowers the identity comparison rel of two references, which it
// releases.
func refCompare(rel string) jen.Code {
	return handler(underflow(2),
		jen.Id("v1").Op(":=").Add(top(1)),
		jen.Id("v2").Op(":=").Add(top(2)),
		jen.Id("i").Dot("sp").Op("--"),
		top(1).Op("=").Qual(typesPkg, "BoxI1").Call(jen.Id("v2").Op(rel).Id("v1")),
		jen.Id("i").Dot("heap").Dot("Release").Call(jen.Id("v1")),
		jen.Id("i").Dot("heap").Dot("Release").Call(jen.Id("v2")),
		next())
}

func errorNew() jen.Code {
	return handler(underflow(2),
		jen.Id("code").Op(":=").Add(top(1)),
		jen.If(jen.Id("code").Dot("Kind").Call().Op("!=").Qual(typesPkg, "KindI32")).Block(jen.Panic(jen.Id("ErrTypeMismatch"))),
		jen.Id("payload").Op(":=").Add(top(2)),
		jen.Id("addr").Op(":=").Id("i").Dot("heap").Dot("Add").Call(jen.Qual(typesPkg, "NewError").Call(jen.Qual(typesPkg, "ErrorCode").Call(jen.Id("code").Dot("I32").Call()), jen.Id("i").Dot("errorMessage").Call(jen.Id("payload")), jen.Id("payload"))),
		jen.Id("i").Dot("sp").Op("--"),
		top(1).Op("=").Qual(typesPkg, "BoxRef").Call(jen.Id("addr")),
		next())
}

func errorGet() jen.Code {
	return handler(underflow(1),
		jen.Id("box").Op(":=").Add(top(1)),
		reference(jen.Id("box")),
		jen.List(jen.Id("e"), jen.Id("ok")).Op(":=").Id("i").Dot("heap").Dot("At").Call(jen.Id("box").Dot("Ref").Call()).Assert(jen.Op("*").Qual(typesPkg, "Error")),
		jen.If(jen.Op("!").Id("ok")).Block(jen.Panic(jen.Id("ErrTypeMismatch"))),
		jen.Id("val").Op(":=").Id("e").Dot("Value").Call(),
		jen.Id("i").Dot("heap").Dot("Retain").Call(jen.Id("val")),
		jen.Id("i").Dot("heap").Dot("Release").Call(jen.Id("box")),
		top(1).Op("=").Id("val"),
		next())
}

func errorCode() jen.Code {
	return handler(underflow(1),
		jen.Id("box").Op(":=").Add(top(1)),
		reference(jen.Id("box")),
		jen.List(jen.Id("e"), jen.Id("ok")).Op(":=").Id("i").Dot("heap").Dot("At").Call(jen.Id("box").Dot("Ref").Call()).Assert(jen.Op("*").Qual(typesPkg, "Error")),
		jen.If(jen.Op("!").Id("ok")).Block(jen.Panic(jen.Id("ErrTypeMismatch"))),
		jen.Id("code").Op(":=").Id("e").Dot("Code").Call(),
		jen.Id("i").Dot("heap").Dot("Release").Call(jen.Id("box")),
		top(1).Op("=").Qual(typesPkg, "BoxI32").Call(jen.Id("int32").Call(jen.Id("code"))),
		next())
}
