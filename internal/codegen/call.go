package codegen

import (
	"fmt"

	"github.com/dave/jennifer/jen"
	"github.com/siyul-park/minivm/instr"
)

func call(state *state, current step) (value, error) {
	if state.standalone {
		body, err := dynamicCall(current.op)
		if err != nil {
			return value{}, err
		}
		return value{op: current.op, head: current.op, handler: standalone(current.op, nil, body)}, nil
	}
	if len(state.stack) != 1 || state.stack[0].op != instr.CONST_GET {
		return value{}, fmt.Errorf("%s needs one constant target", instr.TypeOf(current.op).Mnemonic)
	}
	callee := state.stack[0]
	compile := append([]jen.Code(nil), callee.compile...)
	compile = append(compile,
		jen.Id("addr").Op(":=").Add(callee.boxed).Dot("Ref").Call(),
		jen.If(jen.Id("addr").Op("<").Lit(0).Op("||").Id("addr").Op(">=").Id("c").Dot("heap").Dot("Len").Call()).Block(reject()),
	)
	switch current.op {
	case instr.CALL:
		compile = append(compile, dispatch(false, state.width))
	case instr.RETURN_CALL:
		compile = append(compile, dispatch(true, state.width))
	case instr.CLOSURE_NEW:
		compile = append(compile, closureNew(state.width))
	default:
		return value{}, fmt.Errorf("unsupported call opcode %s", instr.TypeOf(current.op).Mnemonic)
	}
	state.stack = nil
	return value{op: current.op, head: callee.head, compile: compile}, nil
}

func dynamicCall(op instr.Opcode) ([]jen.Code, error) {
	prefix := []jen.Code{
		underflow(1),
		jen.Id("addr").Op(":=").Id("i").Dot("stack").Index(jen.Id("i").Dot("sp").Op("-").Lit(1)).Dot("Ref").Call(),
	}
	if op == instr.CLOSURE_NEW {
		body := append(prefix,
			jen.List(jen.Id("fn"), jen.Id("ok")).Op(":=").Id("i").Dot("heap").Dot("At").Call(jen.Id("addr")).Assert(jen.Op("*").Qual(typesPkg, "Function")),
			jen.If(jen.Op("!").Id("ok")).Block(jen.Panic(jen.Id("ErrTypeMismatch"))),
			jen.Id("captures").Op(":=").Len(jen.Id("fn").Dot("Captures")),
		)
		body = append(body, allocClosure(1, false, 1)...)
		return body, nil
	}
	if op != instr.CALL && op != instr.RETURN_CALL {
		return nil, fmt.Errorf("unsupported call opcode %s", instr.TypeOf(op).Mnemonic)
	}

	tail := op == instr.RETURN_CALL
	functionTarget := target{code: jen.Id("addr"), addr: jen.Id("addr"), upvals: jen.Nil(), ref: jen.Id("addr")}
	closureTarget := target{code: jen.Id("fn").Dot("Fn"), addr: jen.Int().Parens(jen.Id("fn").Dot("Fn")), upvals: jen.Id("fn").Dot("Upvals"), ref: jen.Id("addr")}
	var function, closure []jen.Code
	if tail {
		functionBody := []jen.Code{
			jen.Id("code").Op(":=").Id("addr"),
			jen.Id("ref").Op(":=").Id("addr"),
			jen.Var().Id("upvals").Index().Qual(typesPkg, "Boxed"),
			jen.Id("params").Op(":=").Len(jen.Id("fn").Dot("Typ").Dot("Params")),
			jen.Id("returns").Op(":=").Len(jen.Id("fn").Dot("Typ").Dot("Returns")),
			jen.Id("locals").Op(":=").Len(jen.Id("fn").Dot("Locals")),
		}
		functionBody = append(functionBody, replaceFrame(
			target{code: jen.Id("code"), addr: jen.Id("code"), upvals: jen.Id("upvals"), ref: jen.Id("ref")},
			1, true, 1,
		)...)
		function = []jen.Code{jen.Block(functionBody...)}

		closureBody := []jen.Code{
			jen.Id("code").Op(":=").Int().Call(jen.Id("fn").Dot("Fn")),
			jen.Id("ref").Op(":=").Id("addr"),
			jen.Id("upvals").Op(":=").Id("fn").Dot("Upvals"),
			jen.Id("params").Op(":=").Len(jen.Id("fn").Dot("Typ").Dot("Params")),
			jen.Id("returns").Op(":=").Len(jen.Id("fn").Dot("Typ").Dot("Returns")),
			jen.Id("locals").Op(":=").Len(jen.Id("tmpl").Dot("Locals")),
		}
		closureBody = append(closureBody, replaceFrame(
			target{code: jen.Id("code"), addr: jen.Id("code"), upvals: jen.Id("upvals"), ref: jen.Id("ref")},
			1, true, 1,
		)...)
		closure = []jen.Code{
			jen.List(jen.Id("tmpl"), jen.Id("ok")).Op(":=").Id("i").Dot("heap").Dot("At").Call(jen.Id("int").Call(jen.Id("fn").Dot("Fn"))).Assert(jen.Op("*").Qual(typesPkg, "Function")),
			jen.If(jen.Op("!").Id("ok")).Block(jen.Panic(jen.Id("ErrTypeMismatch"))),
			jen.Block(closureBody...),
		}
	} else {
		function = []jen.Code{
			frameOverflow(),
			jen.Id("params").Op(":=").Len(jen.Id("fn").Dot("Typ").Dot("Params")),
			jen.Id("returns").Op(":=").Len(jen.Id("fn").Dot("Typ").Dot("Returns")),
			jen.Id("locals").Op(":=").Len(jen.Id("fn").Dot("Locals")),
		}
		function = append(function, pushFrame(functionTarget, 1, true, true, 1)...)
		closure = []jen.Code{
			frameOverflow(),
			jen.List(jen.Id("tmpl"), jen.Id("ok")).Op(":=").Id("i").Dot("heap").Dot("At").Call(jen.Id("int").Call(jen.Id("fn").Dot("Fn"))).Assert(jen.Op("*").Qual(typesPkg, "Function")),
			jen.If(jen.Op("!").Id("ok")).Block(jen.Panic(jen.Id("ErrTypeMismatch"))),
			jen.Id("params").Op(":=").Len(jen.Id("fn").Dot("Typ").Dot("Params")),
			jen.Id("returns").Op(":=").Len(jen.Id("fn").Dot("Typ").Dot("Returns")),
			jen.Id("locals").Op(":=").Len(jen.Id("tmpl").Dot("Locals")),
		}
		closure = append(closure, pushFrame(closureTarget, 1, true, false, 1)...)
	}

	hostCore := []jen.Code{
		jen.Id("fn").Op(":=").Id("fn"),
		jen.Id("params").Op(":=").Len(jen.Id("fn").Dot("Typ").Dot("Params")),
		jen.Id("returns").Op(":=").Len(jen.Id("fn").Dot("Typ").Dot("Returns")),
	}
	hostCore = append(hostCore, invoke(1, 1, tail)...)
	host := []jen.Code{jen.Block(hostCore...)}
	if tail {
		host = append(host, jen.If(jen.Id("i").Dot("fp").Op(">").Lit(1)).Block(retire(nil)...))
	}
	body := append(prefix, jen.Switch(jen.Id("fn").Op(":=").Id("i").Dot("heap").Dot("At").Call(jen.Id("addr")).Assert(jen.Type())).Block(
		jen.Case(jen.Op("*").Qual(typesPkg, "Function")).Block(function...),
		jen.Case(jen.Op("*").Qual(typesPkg, "Closure")).Block(closure...),
		jen.Case(jen.Op("*").Id("HostFunction")).Block(host...),
		jen.Default().Block(jen.Panic(jen.Id("ErrTypeMismatch"))),
	))
	return body, nil
}

func dispatch(tail bool, advance int) jen.Code {
	return jen.Switch(jen.Id("fn").Op(":=").Id("c").Dot("heap").Dot("At").Call(jen.Id("addr")).Assert(jen.Type())).Block(
		jen.Case(jen.Op("*").Qual(typesPkg, "Function")).Block(callDirect(tail, advance)...),
		jen.Case(jen.Op("*").Qual(typesPkg, "Closure")).Block(callClosure(tail, advance)...),
		jen.Case(jen.Op("*").Id("HostFunction")).Block(callHost(tail, advance)...),
		jen.Default().Block(reject()),
	)
}

func callDirect(tail bool, advance int) []jen.Code {
	callee := target{code: jen.Id("addr"), addr: jen.Id("addr"), upvals: jen.Nil(), ref: jen.Id("addr")}
	if tail {
		return reuseFrame(callee, jen.Id("fn").Dot("Typ"), jen.Len(jen.Id("fn").Dot("Locals")), advance)
	}
	return enterFrame(callee, jen.Id("fn").Dot("Typ"), jen.Len(jen.Id("fn").Dot("Locals")), advance, true)
}

func callClosure(tail bool, advance int) []jen.Code {
	preflight := []jen.Code{
		jen.Id("tmpl").Op(",").Id("ok").Op(":=").Id("c").Dot("heap").Dot("At").Call(jen.Id("int").Call(jen.Id("fn").Dot("Fn"))).Assert(jen.Op("*").Qual(typesPkg, "Function")),
		jen.If(jen.Op("!").Id("ok")).Block(reject()),
	}
	callee := target{code: jen.Id("fn").Dot("Fn"), addr: jen.Int().Parens(jen.Id("fn").Dot("Fn")), upvals: jen.Id("fn").Dot("Upvals"), ref: jen.Id("addr")}
	if tail {
		return append(preflight, reuseFrame(callee, jen.Id("fn").Dot("Typ"), jen.Len(jen.Id("tmpl").Dot("Locals")), advance)...)
	}
	return append(preflight, enterFrame(callee, jen.Id("fn").Dot("Typ"), jen.Len(jen.Id("tmpl").Dot("Locals")), advance, false)...)
}

func enterFrame(callee target, typ, locals jen.Code, advance int, native bool) []jen.Code {
	return []jen.Code{
		jen.Id("params").Op(":=").Len(jen.Add(typ).Dot("Params")),
		jen.Id("returns").Op(":=").Len(jen.Add(typ).Dot("Returns")),
		jen.Id("locals").Op(":=").Add(locals),
		jen.Id("c").Dot("ip").Op("+=").Lit(3),
		jen.Return(closure(pushFrame(callee, 0, false, native, advance)...)),
	}
}

// pushFrame builds a CALL's frame-entry body for callee. native is true only
// for a direct *types.Function target, never a closure: there alone, before
// the frame is filled, a jit-enabled interpreter may run the call to
// completion in native code instead.
func pushFrame(callee target, targetSlots int, releaseTarget, native bool, advance int) []jen.Code {
	body := []jen.Code{}
	if targetSlots == 0 {
		body = append(body, overflowAt(0))
	}
	if targetSlots == 0 {
		body = append(body, frameOverflow())
	}
	if targetSlots == 1 {
		body = append(body,
			jen.If(jen.Id("i").Dot("sp").Op("<=").Id("params")).Block(jen.Panic(jen.Id("ErrStackUnderflow"))),
			jen.If(jen.Id("i").Dot("sp").Op("+").Id("locals").Op("-").Lit(1).Op(">").Len(jen.Id("i").Dot("stack"))).Block(jen.Panic(jen.Id("ErrStackOverflow"))),
			jen.If(jen.Id("locals").Op(">").Lit(0)).Block(zeroLocals(callee.addr, jen.Id("i").Dot("sp").Op("-").Lit(1), jen.Id("i").Dot("sp").Op("+").Id("locals").Op("-").Lit(1))),
		)
	} else {
		body = append(body,
			jen.If(jen.Id("i").Dot("sp").Op("<").Id("params")).Block(jen.Panic(jen.Id("ErrStackUnderflow"))),
			jen.If(jen.Id("i").Dot("sp").Op("+").Id("locals").Op(">").Len(jen.Id("i").Dot("stack"))).Block(jen.Panic(jen.Id("ErrStackOverflow"))),
			jen.If(jen.Id("locals").Op(">").Lit(0)).Block(zeroLocals(callee.addr, jen.Id("i").Dot("sp"), jen.Id("i").Dot("sp").Op("+").Id("locals"))),
		)
	}
	if native {
		body = append(body, jen.If(
			jen.Id("i").Dot("jit").Op("!=").Nil().Op("&&").Id("i").Dot("jit").Dot("call").Call(
				jen.Id("i"), jen.Add(callee.addr), jen.Id("fn"), jen.Lit(releaseTarget), jen.Lit(advance),
			),
		).Block(jen.Return()))
	}
	body = append(body,
		jen.Id("f").Op(":=").Op("&").Id("i").Dot("frames").Index(jen.Id("i").Dot("fp")),
		jen.Id("f").Dot("code").Op("=").Id("i").Dot("code").Index(jen.Add(callee.code)),
		jen.Id("f").Dot("upvals").Op("=").Add(callee.upvals),
		jen.Id("f").Dot("addr").Op("=").Add(callee.addr),
		jen.Id("f").Dot("ref").Op("=").Add(callee.ref),
		jen.Id("f").Dot("ip").Op("=").Lit(0),
		jen.Id("f").Dot("bp").Op("=").Add(adjust(jen.Id("i").Dot("sp").Op("-").Id("params"), -targetSlots)),
		jen.Id("f").Dot("returns").Op("=").Id("returns"),
		jen.Id("f").Dot("release").Op("=").Lit(releaseTarget),
	)
	body = append(body,
		jen.Id("i").Dot("sp").Op("=").Id("f").Dot("bp").Op("+").Id("params").Op("+").Id("locals"),
		jen.Id("i").Dot("fr").Dot("ip").Op("+=").Lit(advance),
		jen.Id("i").Dot("fp").Op("++"),
		jen.Id("i").Dot("fr").Op("=").Id("f"),
		spend(nil),
	)
	return body
}

func reuseFrame(callee target, typ, locals jen.Code, advance int) []jen.Code {
	return []jen.Code{
		jen.Id("params").Op(":=").Len(jen.Add(typ).Dot("Params")),
		jen.Id("returns").Op(":=").Len(jen.Add(typ).Dot("Returns")),
		jen.Id("locals").Op(":=").Add(locals),
		jen.Id("c").Dot("ip").Op("+=").Lit(3),
		jen.Return(closure(replaceFrame(callee, 0, false, advance)...)),
	}
}

func replaceFrame(callee target, targetSlots int, releaseTarget bool, advance int) []jen.Code {
	if targetSlots == 1 {
		body := []jen.Code{
			jen.If(jen.Id("i").Dot("sp").Op("<=").Id("params")).Block(jen.Panic(jen.Id("ErrStackUnderflow"))),
			jen.Var().Id("f").Op("*").Id("frame"),
			jen.Var().Id("base").Int(),
			jen.If(jen.Id("i").Dot("fp").Op("==").Lit(1)).Block(
				frameOverflow(),
				jen.If(jen.Id("i").Dot("sp").Op("+").Id("locals").Op("-").Lit(1).Op(">").Len(jen.Id("i").Dot("stack"))).Block(jen.Panic(jen.Id("ErrStackOverflow"))),
				jen.If(jen.Id("locals").Op(">").Lit(0)).Block(zeroLocals(callee.addr, jen.Id("i").Dot("sp").Op("-").Lit(1), jen.Id("i").Dot("sp").Op("+").Id("locals").Op("-").Lit(1))),
				jen.Id("f").Op(":=").Op("&").Id("i").Dot("frames").Index(jen.Id("i").Dot("fp")),
				jen.Id("f").Dot("code").Op("=").Id("i").Dot("code").Index(jen.Add(callee.code)),
				jen.Id("f").Dot("upvals").Op("=").Add(callee.upvals),
				jen.Id("f").Dot("addr").Op("=").Add(callee.addr),
				jen.Id("f").Dot("ref").Op("=").Add(callee.ref),
				jen.Id("f").Dot("ip").Op("=").Lit(0),
				jen.Id("f").Dot("bp").Op("=").Id("i").Dot("sp").Op("-").Id("params").Op("-").Lit(1),
				jen.Id("f").Dot("returns").Op("=").Id("returns"),
				jen.Id("f").Dot("release").Op("=").Lit(releaseTarget),
				jen.Id("i").Dot("sp").Op("=").Id("f").Dot("bp").Op("+").Id("params").Op("+").Id("locals"),
				jen.Id("i").Dot("fr").Dot("ip").Op("+=").Lit(advance),
				jen.Id("i").Dot("fp").Op("++"),
				jen.Id("i").Dot("fr").Op("=").Id("f"),
				spend(nil),
				jen.Return(),
			),
			jen.Id("f").Op("=").Id("i").Dot("fr"),
			jen.Id("base").Op("=").Id("f").Dot("bp"),
			jen.If(jen.Id("base").Op("+").Id("params").Op("+").Id("locals").Op(">").Len(jen.Id("i").Dot("stack"))).Block(jen.Panic(jen.Id("ErrStackOverflow"))),
			jen.For(jen.List(jen.Id("_"), jen.Id("value")).Op(":=").Range().Id("i").Dot("stack").Index(
				jen.Id("f").Dot("bp").Op(":").Id("i").Dot("sp").Op("-").Id("params").Op("-").Lit(1),
			)).Block(
				jen.If(jen.Id("value").Dot("Kind").Call().Op("!=").Qual(typesPkg, "KindRef")).Block(jen.Continue()),
				jen.Id("i").Dot("heap").Dot("Release").Call(jen.Id("value")),
			),
			jen.Copy(jen.Id("i").Dot("stack").Index(jen.Id("base").Op(":").Id("base").Op("+").Id("params")), jen.Id("i").Dot("stack").Index(jen.Id("i").Dot("sp").Op("-").Id("params").Op("-").Lit(1).Op(":").Id("i").Dot("sp").Op("-").Lit(1))),
			jen.If(jen.Id("f").Dot("release")).Block(jen.Id("i").Dot("heap").Dot("Dec").Call(jen.Id("f").Dot("ref"))),
			jen.If(jen.Id("locals").Op(">").Lit(0)).Block(zeroLocals(callee.addr, jen.Id("base").Op("+").Id("params"), jen.Id("base").Op("+").Id("params").Op("+").Id("locals"))),
			jen.Id("f").Dot("code").Op("=").Id("i").Dot("code").Index(jen.Add(callee.code)),
			jen.Id("f").Dot("upvals").Op("=").Add(callee.upvals),
			jen.Id("f").Dot("addr").Op("=").Add(callee.addr),
			jen.Id("f").Dot("ref").Op("=").Add(callee.ref),
			jen.Id("f").Dot("ip").Op("=").Lit(0),
			jen.Id("f").Dot("bp").Op("=").Id("base"),
			jen.Id("f").Dot("returns").Op("=").Id("returns"),
			jen.Id("f").Dot("release").Op("=").Lit(releaseTarget),
			jen.Id("i").Dot("sp").Op("=").Id("base").Op("+").Id("params").Op("+").Id("locals"),
			spend(nil),
		}
		return body
	}

	body := []jen.Code{overflowAt(0)}
	body = append(body,
		jen.If(jen.Id("i").Dot("sp").Op("<").Id("params")).Block(jen.Panic(jen.Id("ErrStackUnderflow"))),
		jen.If(jen.Id("i").Dot("fp").Op("==").Lit(1)).Block(
			frameOverflow(),
			jen.If(jen.Id("i").Dot("sp").Op("+").Id("locals").Op(">").Len(jen.Id("i").Dot("stack"))).Block(jen.Panic(jen.Id("ErrStackOverflow"))),
			jen.If(jen.Id("locals").Op(">").Lit(0)).Block(zeroLocals(callee.addr, jen.Id("i").Dot("sp"), jen.Id("i").Dot("sp").Op("+").Id("locals"))),
			jen.Id("f").Op(":=").Op("&").Id("i").Dot("frames").Index(jen.Id("i").Dot("fp")),
			jen.Id("f").Dot("code").Op("=").Id("i").Dot("code").Index(jen.Add(callee.code)),
			jen.Id("f").Dot("upvals").Op("=").Add(callee.upvals),
			jen.Id("f").Dot("addr").Op("=").Add(callee.addr),
			jen.Id("f").Dot("ref").Op("=").Add(callee.ref),
			jen.Id("f").Dot("ip").Op("=").Lit(0),
			jen.Id("f").Dot("bp").Op("=").Id("i").Dot("sp").Op("-").Id("params"),
			jen.Id("f").Dot("returns").Op("=").Id("returns"),
			jen.Id("f").Dot("release").Op("=").False(),
			jen.Id("i").Dot("sp").Op("=").Id("f").Dot("bp").Op("+").Id("params").Op("+").Id("locals"),
			jen.Id("i").Dot("fr").Dot("ip").Op("+=").Lit(advance),
			jen.Id("i").Dot("fp").Op("++"),
			jen.Id("i").Dot("fr").Op("=").Id("f"),
			spend(nil),
			jen.Return(),
		),
		jen.Id("f").Op(":=").Id("i").Dot("fr"),
		jen.Id("base").Op(":=").Id("f").Dot("bp"),
		jen.If(jen.Id("base").Op("+").Id("params").Op("+").Id("locals").Op(">").Len(jen.Id("i").Dot("stack"))).Block(jen.Panic(jen.Id("ErrStackOverflow"))),
		jen.For(jen.List(jen.Id("_"), jen.Id("value")).Op(":=").Range().Id("i").Dot("stack").Index(
			jen.Id("f").Dot("bp").Op(":").Id("i").Dot("sp").Op("-").Id("params"),
		)).Block(
			jen.If(jen.Id("value").Dot("Kind").Call().Op("!=").Qual(typesPkg, "KindRef")).Block(jen.Continue()),
			jen.Id("i").Dot("heap").Dot("Release").Call(jen.Id("value")),
		),
		jen.Copy(jen.Id("i").Dot("stack").Index(jen.Id("base").Op(":").Id("base").Op("+").Id("params")), jen.Id("i").Dot("stack").Index(jen.Id("i").Dot("sp").Op("-").Id("params").Op(":").Id("i").Dot("sp"))),
		jen.If(jen.Id("f").Dot("release")).Block(jen.Id("i").Dot("heap").Dot("Dec").Call(jen.Id("f").Dot("ref"))),
		jen.If(jen.Id("locals").Op(">").Lit(0)).Block(zeroLocals(callee.addr, jen.Id("base").Op("+").Id("params"), jen.Id("base").Op("+").Id("params").Op("+").Id("locals"))),
		jen.Id("f").Dot("code").Op("=").Id("i").Dot("code").Index(jen.Add(callee.code)),
		jen.Id("f").Dot("upvals").Op("=").Add(callee.upvals),
		jen.Id("f").Dot("addr").Op("=").Add(callee.addr),
		jen.Id("f").Dot("ref").Op("=").Add(callee.ref),
		jen.Id("f").Dot("ip").Op("=").Lit(0),
		jen.Id("f").Dot("returns").Op("=").Id("returns"),
		jen.Id("f").Dot("release").Op("=").False(),
		jen.Id("i").Dot("sp").Op("=").Id("base").Op("+").Id("params").Op("+").Id("locals"),
		spend(nil),
	)
	return body
}

func callHost(tail bool, advance int) []jen.Code {
	return []jen.Code{
		jen.Id("params").Op(":=").Len(jen.Id("fn").Dot("Typ").Dot("Params")),
		jen.Id("returns").Op(":=").Len(jen.Id("fn").Dot("Typ").Dot("Returns")),
		jen.Id("room").Op(":=").Id("max").Call(jen.Id("returns"), jen.Id("c").Dot("breadth")),
		jen.Id("c").Dot("ip").Op("+=").Lit(3),
		jen.Return(closure(invoke(0, advance, tail)...)),
	}
}

func invoke(targetSlots, advance int, tail bool) []jen.Code {
	body := []jen.Code{}
	if targetSlots == 0 {
		body = append(body, overflowAt(0))
	}
	if targetSlots == 1 {
		body = append(body, jen.If(jen.Id("i").Dot("sp").Op("<=").Id("params")).Block(jen.Panic(jen.Id("ErrStackUnderflow"))))
	} else {
		body = append(body, jen.If(jen.Id("i").Dot("sp").Op("<").Id("params")).Block(jen.Panic(jen.Id("ErrStackUnderflow"))))
	}
	// The results sit above the arguments and the callee slot, inside sp, so
	// the host function sees them reserved and a VM call it makes runs above
	// both slices. They hold room for either outcome: the returns, or the
	// params of the widest tag of the program. A call site whose callee the
	// threader knows fixes room there.
	if targetSlots > 0 {
		body = append(body, jen.Id("room").Op(":=").Id("max").Call(jen.Id("returns"), jen.Id("i").Dot("breadth")))
	}
	body = append(body,
		jen.Id("top").Op(":=").Id("i").Dot("sp"),
		jen.If(jen.Id("top").Op("+").Id("room").Op(">").Len(jen.Id("i").Dot("stack"))).Block(jen.Panic(jen.Id("ErrStackOverflow"))),
		jen.Id("args").Op(":=").Id("i").Dot("stack").Index(adjust(jen.Id("top").Op("-").Id("params"), -targetSlots).Op(":").Add(adjust(jen.Id("top"), -targetSlots))),
		jen.Id("results").Op(":=").Id("i").Dot("stack").Index(jen.Id("top").Op(":").Id("top").Op("+").Id("room")),
		jen.Clear(jen.Id("results")),
		jen.Id("i").Dot("sp").Op("=").Id("top").Op("+").Id("room"),
	)
	// While the host function runs, its caller's ip names the CALL, as in
	// unfused code, whatever handler the CALL was fused into.
	if advance > 1 {
		body = append(body, jen.Id("i").Dot("fr").Dot("ip").Op("+=").Lit(advance-1))
	}
	// An error, a suspension, or a count other than the returns leaves through
	// pause, one cold call, which suspends at the CALL or raises there: a
	// handler with one cold exit costs the common return less. base is
	// computed after the call, so it is not live across it.
	body = append(body,
		jen.Id("i").Dot("hosts").Op("++"),
		jen.List(jen.Id("n"), jen.Id("tag"), jen.Id("err")).Op(":=").Id("fn").Dot("Fn").Call(jen.Id("i"), jen.Id("args"), jen.Id("results")),
		jen.Id("i").Dot("hosts").Op("--"),
		jen.Id("base").Op(":=").Add(adjust(jen.Id("top").Op("-").Id("params"), -targetSlots)),
		jen.If(jen.Id("n").Op("!=").Id("returns").Op("||").Id("tag").Op("!=").Nil().Op("||").Id("err").Op("!=").Nil()).Block(
			jen.Id("i").Dot("pause").Call(jen.Id("fn"), jen.Id("tag"), jen.Id("n"), jen.Id("err"), jen.Id("base"), jen.Id("top"), jen.Lit(tail)),
			jen.Return(),
		),
		releaseArgs(jen.Id("args")),
	)
	if targetSlots > 0 {
		body = append(body, releaseArgs(jen.Id("i").Dot("stack").Index(jen.Id("top").Op("-").Lit(targetSlots).Op(":").Id("top"))))
	}
	// The words past the returns are above sp once it drops, so the whole
	// window copies without a bound on the returns.
	body = append(body,
		jen.Copy(jen.Id("i").Dot("stack").Index(jen.Id("base").Op(":")), jen.Id("results")),
		jen.Id("i").Dot("sp").Op("=").Id("base").Op("+").Id("returns"),
	)
	body = append(body, jen.Id("i").Dot("fr").Dot("ip").Op("+=").Lit(1))
	// A fused tail CALL retires here, an unfused one in its handler's host
	// case. The module frame never retires: it runs on past the CALL.
	if tail && targetSlots != 1 {
		body = append(body, jen.If(jen.Id("i").Dot("fp").Op(">").Lit(1)).Block(retire(nil)...))
	}
	return body
}

func closureNew(advance int) jen.Code {
	return jen.Switch(jen.Id("fn").Op(":=").Id("c").Dot("heap").Dot("At").Call(jen.Id("addr")).Assert(jen.Type())).Block(
		jen.Case(jen.Op("*").Qual(typesPkg, "Function")).Block(
			jen.Id("captures").Op(":=").Len(jen.Id("fn").Dot("Captures")),
			jen.Id("c").Dot("ip").Op("+=").Lit(3),
			jen.Return(closure(allocClosure(0, true, advance)...)),
		),
		jen.Default().Block(reject()),
	)
}

func allocClosure(targetSlots int, borrowed bool, advance int) []jen.Code {
	body := []jen.Code{}
	if targetSlots == 0 {
		body = append(body, overflowAt(0))
	}
	body = append(body,
		jen.If(jen.Id("i").Dot("sp").Op("<").Add(adjust(jen.Id("captures"), targetSlots))).Block(jen.Panic(jen.Id("ErrStackUnderflow"))),
		jen.Id("base").Op(":=").Add(adjust(jen.Id("i").Dot("sp").Op("-").Id("captures"), -targetSlots)),
		jen.Id("upvals").Op(":=").Append(jen.Index().Qual(typesPkg, "Boxed").Values(), jen.Id("i").Dot("stack").Index(jen.Id("base").Op(":").Id("base").Op("+").Id("captures")).Op("...")),
	)
	// The closure is in the heap before its captures leave the stack, so a trap
	// while allocating leaves every reference where it was.
	body = append(body,
		jen.Id("closure").Op(":=").Qual(typesPkg, "NewClosure").Call(jen.Id("fn").Dot("Typ"), jen.Qual(typesPkg, "Ref").Parens(jen.Id("addr")), jen.Id("upvals")),
		jen.Id("ref").Op(":=").Id("i").Dot("heap").Dot("Add").Call(jen.Id("closure")),
	)
	if borrowed {
		body = append(body, jen.Id("i").Dot("heap").Dot("Inc").Call(jen.Id("addr"), jen.Lit(1)))
	}
	body = append(body,
		jen.Id("i").Dot("sp").Op("=").Id("base"),
		jen.Id("i").Dot("stack").Index(jen.Id("i").Dot("sp")).Op("=").Qual(typesPkg, "BoxRef").Call(jen.Id("ref")),
		jen.Id("i").Dot("sp").Op("++"),
		jen.Id("i").Dot("fr").Dot("ip").Op("+=").Lit(advance),
	)
	return body
}

func frameOverflow() jen.Code {
	return jen.If(jen.Id("i").Dot("fp").Op("==").Len(jen.Id("i").Dot("frames"))).Block(jen.Panic(jen.Id("ErrFrameOverflow")))
}

// zero starts the locals in stack[start:end] at the declared zeros of the
// function at addr.
func zeroLocals(addr, start, end jen.Code) jen.Code {
	return jen.Copy(jen.Id("i").Dot("stack").Index(jen.Add(start).Op(":").Add(end)), jen.Id("i").Dot("zeros").Index(jen.Add(addr)))
}

func adjust(expr jen.Code, delta int) *jen.Statement {
	if delta < 0 {
		return jen.Add(expr).Op("-").Lit(-delta)
	}
	if delta > 0 {
		return jen.Add(expr).Op("+").Lit(delta)
	}
	return jen.Add(expr)
}

func releaseArgs(args jen.Code) jen.Code {
	return jen.For(jen.List(jen.Id("_"), jen.Id("value")).Op(":=").Range().Add(args)).Block(
		jen.If(jen.Id("value").Dot("Kind").Call().Op("==").Qual(typesPkg, "KindRef")).Block(
			jen.Id("i").Dot("heap").Dot("Dec").Call(jen.Id("value").Dot("Ref").Call()),
		),
	)
}

// retire emits a frame teardown. guard, when non-nil, is a condition the
// caller computed while threading: the slot release only runs when it holds.
func retire(guard jen.Code) []jen.Code {
	sweep := jen.For(jen.List(jen.Id("_"), jen.Id("value")).Op(":=").Range().Id("i").Dot("stack").Index(
		jen.Id("f").Dot("bp").Op(":").Id("i").Dot("sp").Op("-").Id("f").Dot("returns"),
	)).Block(jen.Id("i").Dot("heap").Dot("Release").Call(jen.Id("value")))
	var discard jen.Code = sweep
	if guard != nil {
		discard = jen.If(guard).Block(sweep)
	}
	return []jen.Code{
		jen.Id("f").Op(":=").Id("i").Dot("fr"),
		jen.If(jen.Id("i").Dot("sp").Op("<").Id("f").Dot("returns")).Block(jen.Panic(jen.Id("ErrStackUnderflow"))),
		jen.Comment("A frame owns its params, locals, and any operands left below the"),
		jen.Comment("returned values; only the returns pass to the caller, so everything"),
		jen.Comment("under them is released here. land does the same when an exception"),
		jen.Comment("unwinds the frame, and the cycle collector needs counts to be exact."),
		discard,
		jen.Switch(jen.Id("f").Dot("returns")).Block(
			jen.Case(jen.Lit(0)).Block(),
			jen.Case(jen.Lit(1)).Block(jen.Id("i").Dot("stack").Index(jen.Id("f").Dot("bp")).Op("=").Id("i").Dot("stack").Index(jen.Id("i").Dot("sp").Op("-").Lit(1))),
			jen.Default().Block(jen.Copy(
				jen.Id("i").Dot("stack").Index(jen.Id("f").Dot("bp").Op(":").Id("f").Dot("bp").Op("+").Id("f").Dot("returns")),
				jen.Id("i").Dot("stack").Index(jen.Id("i").Dot("sp").Op("-").Id("f").Dot("returns").Op(":").Id("i").Dot("sp")),
			)),
		),
		jen.Id("i").Dot("sp").Op("=").Id("f").Dot("bp").Op("+").Id("f").Dot("returns"),
		jen.If(jen.Id("f").Dot("release")).Block(jen.Id("i").Dot("heap").Dot("Dec").Call(jen.Id("f").Dot("ref"))),
		jen.Id("f").Dot("code").Op("=").Nil(),
		jen.Id("i").Dot("fp").Op("--"),
		jen.Id("i").Dot("fr").Op("=").Op("&").Id("i").Dot("frames").Index(jen.Id("i").Dot("fp").Op("-").Lit(1)),
		jen.If(
			jen.Id("n").Op(":=").Len(jen.Id("i").Dot("prompts")),
			jen.Id("n").Op(">").Lit(0).Op("&&").Id("i").Dot("prompts").Index(jen.Id("n").Op("-").Lit(1)).Dot("fp").Op(">=").Id("i").Dot("fp"),
		).Block(jen.Id("i").Dot("finish").Call()),
	}
}
