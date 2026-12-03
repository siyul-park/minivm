package codegen

import (
	"fmt"
	"slices"

	"github.com/dave/jennifer/jen"
	"github.com/siyul-park/minivm/instr"
)

func brIf(state *state, current step) (value, error) {
	if state.standalone {
		compile := []jen.Code{
			jen.Id("offset").Op(":=").Qual(instrPkg, "ParseI16").Call(jen.Id("c").Dot("code"), jen.Id("c").Dot("ip").Op("+").Lit(1)),
		}
		body := []jen.Code{
			underflow(1),
		}
		cond := jen.Id("i").Dot("stack").Index(jen.Id("i").Dot("sp")).Dot("I32").Call().Op("!=").Lit(0)
		compile = append(compile, jen.Id("c").Dot("ip").Op("+=").Lit(width(current.op)))
		compile = append(compile, branchTail(state, cond, 1, body)...)
		return value{op: current.op, head: current.op, handler: threaderFunc(compile...)}, nil
	}
	if len(state.stack) == 0 {
		return value{}, fmt.Errorf("%s needs one pending condition", instr.TypeOf(current.op).Mnemonic)
	}
	consumer := state.stack[len(state.stack)-1]
	if _, ok := arity(consumer.op); ok {
		body, err := numeric(consumer.op, state.stack[:len(state.stack)-1], state, true, nil)
		if err != nil {
			return value{}, err
		}
		state.stack = nil
		return value{op: current.op, head: consumer.head, compile: body}, nil
	}
	if consumer.raw == nil {
		return value{}, fmt.Errorf("%s has no branch condition", instr.TypeOf(consumer.op).Mnemonic)
	}
	cond := consumer.raw
	if consumer.op == instr.I32_CONST {
		cond = jen.Add(cond).Op("!=").Lit(0)
	}
	compile := append([]jen.Code(nil), consumer.compile...)
	body := append([]jen.Code(nil), consumer.check...)
	body = append(body, consumer.body...)
	compile = append(compile, jen.Id("c").Dot("ip").Op("+=").Lit(width(consumer.head)))
	compile = append(compile, branchTail(state, cond, 0, body)...)
	state.stack = nil
	return value{op: current.op, head: consumer.head, compile: compile}, nil
}

// branchTail ends a handler with its br_if. Each edge runs the steps it absorbed, then moves the
// frame: the fall-through past the pattern, the taken edge to its target and past what the target
// absorbed. A taken edge that does not move forward spends heat; when that parks the frame it
// parks at the target and skips the absorbed steps, which the target runs when the frame resumes.
func branchTail(state *state, cond jen.Code, pops int, body []jen.Code) []jen.Code {
	base := state.offset + width(instr.BR_IF)
	code := slices.Clone(body)
	if pops > 0 {
		code = append(code, jen.Id("i").Dot("sp").Op("-=").Lit(pops))
	}
	ip := func(delta int) []jen.Code {
		return []jen.Code{
			jen.Id("f").Op(":=").Id("i").Dot("fr"),
			jen.Id("f").Dot("ip").Op("+=").Id("offset").Op("+").Lit(delta),
		}
	}
	branch := func(path []jen.Code) []jen.Code {
		taken := jen.If(cond).Block(append(slices.Clone(path), jen.Return())...)
		return slices.Concat(code, []jen.Code{taken}, state.fall.body, []jen.Code{jen.Id("i").Dot("fr").Dot("ip").Op("+=").Lit(state.width)})
	}
	forward := slices.Concat(state.take.body, ip(base+state.take.width))
	back := slices.Concat(ip(base), []jen.Code{spend(nil)})
	if state.take.width > 0 {
		back = append(back, jen.If(jen.Id("f").Dot("ip").Op("!=").Id("park")).Block(append(slices.Clone(state.take.body),
			jen.Id("f").Dot("ip").Op("+=").Lit(state.take.width))...))
	}
	return slices.Concat(state.fall.compile, state.take.compile, []jen.Code{
		jen.If(jen.Id("offset").Op("+").Lit(base).Op("<=").Lit(0)).Block(jen.Return(closure(branch(back)...))),
		jen.Return(closure(branch(forward)...)),
	})
}

// absorb lowers the steps after the br_if being lowered onto its edges.
func (s *state) absorb(tail pattern) error {
	offset, base := s.offset, s.offset+width(instr.BR_IF)
	for _, current := range tail {
		absorbed, at := &s.fall, base+s.fall.width
		if current.taken {
			absorbed, at = &s.take, s.take.width
		}
		s.offset = at
		result, err := s.lower(step{match: current, kind: instr.KindAny})
		if err != nil {
			return err
		}
		absorbed.compile = append(absorbed.compile, result.compile...)
		absorbed.body = append(absorbed.body, result.body...)
		absorbed.width += width(current.op)
	}
	s.offset = offset
	return nil
}

func nop() jen.Code {
	return jen.Func().Params(jen.Id("c").Op("*").Id("threader")).Params(jen.Func().Params(jen.Id("i").Op("*").Id("Interpreter"))).Block(jen.Id("skip").Op(":=").Lit(0),
		jen.For(jen.Op("!").Id("c").Dot("exact").Op("&&").Id("c").Dot("ip").Op("+").Id("skip").Op("<").Id("len").Call(jen.Id("c").Dot("code")).Op("&&").Id("instr").Dot("Opcode").Call(jen.Id("c").Dot("code").Index(jen.Id("c").Dot("ip").Op("+").Id("skip"))).Op("==").Id("instr").Dot("NOP")).Block(jen.Id("skip").Op("++")),
		jen.If(jen.Id("c").Dot("exact")).Block(jen.Id("skip").Op("=").Lit(1)),
		jen.Id("c").Dot("ip").Op("++"),
		jen.Return(closure(jen.Id("i").Dot("fr").Dot("ip").Op("+=").Id("skip"))))
}

func unreachable() jen.Code {
	return handler(next(),
		jen.Panic(jen.Id("ErrUnreachableExecuted")))
}

func swap() jen.Code {
	return handler(underflow(2),
		jen.List(top(1), top(2)).Op("=").List(top(2), top(1)),
		next())
}

func br() jen.Code {
	return threaderFunc(
		jen.Id("offset").Op(":=").Id("instr").Dot("ParseI16").Call(jen.Id("c").Dot("code"), jen.Id("c").Dot("ip").Op("+").Lit(1)),
		jen.Id("c").Dot("ip").Op("+=").Lit(3),
		jen.If(jen.Id("offset").Op("+").Lit(3).Op("<=").Lit(0)).Block(jen.Return(closure(
			jen.Id("i").Dot("fr").Dot("ip").Op("+=").Id("offset").Op("+").Lit(3),
			spend(nil),
		))),
		jen.Return(closure(
			jen.Id("i").Dot("fr").Dot("ip").Op("+=").Id("offset").Op("+").Lit(3),
		)),
	)
}

func brTable() jen.Code {
	body := []jen.Code{
		underflow(1),
		jen.Id("i").Dot("sp").Op("--"),
		jen.Id("cond").Op(":=").Int().Call(jen.Id("i").Dot("stack").Index(jen.Id("i").Dot("sp")).Dot("I32").Call()),
		jen.If(jen.Id("cond").Op("<").Lit(0).Op("||").Id("cond").Op(">=").Id("count")).Block(jen.Id("cond").Op("=").Id("count")),
		jen.Id("jump").Op(":=").Id("offsets").Index(jen.Id("cond")).Op("+").Id("advance"),
		jen.Id("i").Dot("fr").Dot("ip").Op("+=").Id("jump"),
		spend(jen.Id("jump").Op("<=").Lit(0)),
		jen.Return(),
	}
	return jen.Func().Params(jen.Id("c").Op("*").Id("threader")).Params(jen.Func().Params(jen.Id("i").Op("*").Id("Interpreter"))).Block(
		jen.Id("count").Op(":=").Int().Call(jen.Id("c").Dot("code").Index(jen.Id("c").Dot("ip").Op("+").Lit(1))),
		jen.Id("advance").Op(":=").Id("count").Op("*").Lit(2).Op("+").Lit(4),
		jen.Id("offsets").Op(":=").Make(jen.Index().Int(), jen.Id("count").Op("+").Lit(1)),
		jen.For(jen.Id("i").Op(":=").Range().Id("offsets")).Block(
			jen.Id("offsets").Index(jen.Id("i")).Op("=").Id("instr").Dot("ParseI16").Call(jen.Id("c").Dot("code"), jen.Id("c").Dot("ip").Op("+").Id("i").Op("*").Lit(2).Op("+").Lit(2)),
		),
		jen.Id("c").Dot("ip").Op("+=").Id("advance"),
		jen.Return(closure(body...)),
	)
}

func selectOp() jen.Code {
	return handler(underflow(3),
		jen.Id("cond").Op(":=").Add(top(1).Dot("I32").Call()),
		jen.Id("v2").Op(":=").Add(top(2)),
		jen.Id("v1").Op(":=").Add(top(3)),
		jen.Id("selected").Op(":=").Id("v1"),
		jen.Id("discarded").Op(":=").Id("v2"),
		jen.If(jen.Id("cond").Op("==").Lit(0)).Block(jen.Id("selected").Op("=").Id("v2"),
			jen.Id("discarded").Op("=").Id("v1")),
		jen.Id("i").Dot("heap").Dot("Release").Call(jen.Id("discarded")),
		top(3).Op("=").Id("selected"),
		jen.Id("i").Dot("sp").Op("-=").Lit(2),
		next())
}

// returnOp lowers RETURN. Standalone it is the handler that retires the frame. As the tail of a
// fused pattern it first leaves the pending value on the stack exactly as unfused code does, then
// retires; a trap in either step is reported at the RETURN.
func returnOp(state *state, current step) (value, error) {
	if state.standalone {
		compile := []jen.Code{
			jen.Id("c").Dot("ip").Op("++"),
			jen.Comment("A frame whose every slot is a plain scalar can only be holding"),
			jen.Comment("scalars when its operand stack is balanced, so the release sweep"),
			jen.Comment("is skipped for it. The kinds that can carry a ref are the same ones"),
			jen.Comment("LOCAL_GET retains for."),
		}
		compile = append(compile, returnCompile()...)
		compile = append(compile, jen.Return(closure(returnRun()...)))
		return value{op: current.op, head: current.op, handler: threaderFunc(compile...)}, nil
	}
	if len(state.stack) == 0 {
		return value{}, fmt.Errorf("%s needs one pending value", instr.TypeOf(current.op).Mnemonic)
	}
	input := state.stack[len(state.stack)-1]
	state.stack = state.stack[:len(state.stack)-1]
	if _, ok := arity(input.op); ok {
		exit := &sink{op: current.op, at: state.offset - width(input.op), compile: returnCompile(), tail: returnRun()}
		compile, err := numeric(input.op, state.stack, state, false, exit)
		if err != nil {
			return value{}, err
		}
		state.stack = nil
		return value{op: current.op, head: input.head, compile: compile}, nil
	}
	body := stage(input, input.retain)
	body = append(body, returnRun()...)
	compile := append(append([]jen.Code(nil), input.compile...), returnCompile()...)
	compile = append(compile,
		jen.Id("c").Dot("ip").Op("+=").Lit(width(input.head)),
		jen.Return(closure(body...)),
	)
	state.stack = nil
	return value{op: current.op, head: input.head, compile: compile}, nil
}

// returnCompile is the threading-time half of RETURN: whether the frame can hold refs, which
// decides if retire sweeps its operand stack.
func returnCompile() []jen.Code {
	return []jen.Code{
		jen.Id("slots").Op(":=").Len(jen.Id("c").Dot("locals")),
		jen.Id("owned").Op(":=").False(),
		jen.For(jen.List(jen.Id("_"), jen.Id("kind")).Op(":=").Range().Id("c").Dot("locals")).Block(
			jen.Switch(jen.Id("kind").Dot("Repr").Call()).Block(
				jen.Case(
					jen.Qual(typesPkg, "KindI32"),
					jen.Qual(typesPkg, "KindF32"),
					jen.Qual(typesPkg, "KindF64"),
				).Block(),
				jen.Default().Block(jen.Id("owned").Op("=").True()),
			),
		),
	}
}

// returnRun is the run-time half of RETURN: it traps at the root frame, then retires the frame.
func returnRun() []jen.Code {
	return []jen.Code{
		jen.If(jen.Id("i").Dot("fp").Op("==").Lit(1)).Block(jen.Panic(jen.Id("ErrFrameUnderflow"))),
		jen.Id("f").Op(":=").Id("i").Dot("fr"),
		jen.Id("i").Dot("retire").Call(jen.Id("owned").Op("||").Id("i").Dot("sp").Op("!=").Id("f").Dot("bp").Op("+").Id("slots").Op("+").Id("f").Dot("returns")),
	}
}

func throw() jen.Code {
	return handler(underflow(1),
		jen.Id("i").Dot("sp").Op("--"),
		jen.Id("exc").Op(":=").Id("i").Dot("stack").Index(jen.Id("i").Dot("sp")),
		jen.If(jen.List(jen.Id("fp"), jen.Id("h"), jen.Id("ok")).Op(":=").Id("i").Dot("handler").Call(), jen.Id("ok")).Block(jen.Id("i").Dot("land").Call(jen.Id("fp"), jen.Id("h"), jen.Id("exc")),
			jen.Return()),
		jen.Panic(jen.Id("escape").Values(jen.Id("i").Dot("uncaught").Call(jen.Id("exc")))))
}
