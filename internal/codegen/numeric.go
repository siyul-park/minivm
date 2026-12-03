package codegen

import (
	"fmt"
	"slices"

	"github.com/dave/jennifer/jen"
	"github.com/siyul-park/minivm/instr"
)

// sink is where a fused numeric operation puts its result instead of the stack: a local.set's
// slot, or, with no slot, a trailing opcode that runs compile at threading time and tail at run
// time once the result is pushed. at is the offset from the handler's first instruction of the
// local.set, or of the operation whose own traps the tail must not claim. op names the trailer.
type sink struct {
	op      instr.Opcode
	slot    jen.Code
	at      int
	compile []jen.Code
	tail    []jen.Code
}

func arithmetic(state *state, current step) (value, error) {
	if last := len(state.stack) - 1; last >= 0 && current.op == instr.I32_EQZ && condition(state.stack[last].op) {
		state.stack[last].raw = jen.Op("!").Parens(state.stack[last].raw)
		return state.stack[last], nil
	}
	head := current.op
	if len(state.stack) > 0 {
		head = state.stack[0].head
	}
	if !state.standalone && state.offset+width(current.op) < state.width {
		result := value{op: current.op, head: head}
		state.stack = append(state.stack, result)
		return result, nil
	}
	body, err := numeric(current.op, state.stack, state, false, nil)
	if err != nil {
		return value{}, err
	}
	state.stack = nil
	return value{op: current.op, head: head, compile: body}, nil
}

// numeric emits one numeric operation from virtual and resident operands.
func numeric(consumer instr.Opcode, inputs []value, state *state, conditional bool, local *sink) ([]jen.Code, error) {
	arity, ok := arity(consumer)
	if !ok {
		return nil, fmt.Errorf("unsupported numeric consumer %s", instr.TypeOf(consumer).Mnemonic)
	}
	if len(inputs) > arity {
		return nil, fmt.Errorf("numeric pattern has %d sources", len(inputs))
	}
	kind, ok := numericKind(consumer)
	if !ok {
		return nil, fmt.Errorf("unsupported numeric kind for %s", instr.TypeOf(consumer).Mnemonic)
	}
	if traps(consumer) && local == nil {
		return trapping(consumer, inputs, kind)
	}
	if traps(consumer) {
		return nil, fmt.Errorf("%s cannot fuse with %s", instr.TypeOf(consumer).Mnemonic, instr.TypeOf(local.op).Mnemonic)
	}

	var compile, body []jen.Code

	delta := len(inputs) - arity + 1
	if !conditional && !local.stores() && delta > 0 {
		body = append(body, overflowAt(0))
	}
	for _, source := range inputs {
		compile = append(compile, source.compile...)
		body = append(body, source.check...)
		body = append(body, source.body...)
	}

	operands := make([]jen.Code, 0, arity)
	missing := arity - len(inputs)
	if missing > 0 {
		var trap jen.Code = jen.Panic(jen.Id("ErrStackUnderflow"))
		if local != nil && !local.stores() {
			// The tail's own trap offset is the trailer's; underflow belongs to this operation.
			trap = fail("ErrStackUnderflow", local.at)
		}
		body = append(body, jen.If(jen.Id("i").Dot("sp").Op("<").Lit(missing)).Block(trap))
		for index := missing; index > 0; index-- {
			operands = append(operands, unbox(kind, jen.Id("i").Dot("sp").Op("-").Lit(index)))
		}
	}
	boxed := consumer == instr.I32_XOR || consumer == instr.I32_AND || consumer == instr.I32_OR
	for _, source := range inputs {
		if boxed {
			operands = append(operands, source.boxed)
		} else {
			operands = append(operands, source.raw)
		}
	}
	if boxed && missing > 0 {
		for index := range missing {
			operands[index] = jen.Id("i").Dot("stack").Index(jen.Id("i").Dot("sp").Op("-").Lit(missing - index))
		}
	}

	first := consumer
	if len(inputs) > 0 {
		first = inputs[0].op
	}

	result := temp(len(inputs))
	body = append(body, jen.Id(result).Op(":=").Add(compute(consumer, operands...)))
	if conditional {
		compile = append(compile, jen.Id("c").Dot("ip").Op("+=").Lit(width(first)))
		return append(compile, branchTail(state, jen.Id(result).Dot("Bool").Call(), missing, body)...), nil
	}
	if local.stores() {
		body = append(body,
			jen.Id("addr").Op(":=").Id("i").Dot("fr").Dot("bp").Op("+").Add(local.slot),
			jen.If(jen.Id("addr").Op(">=").Id("i").Dot("sp")).Block(fail("ErrSegmentationFault", local.at)),
		)
		if instr.TypeOf(consumer).Push[0].Repr() == instr.KindI64 {
			body = append(body,
				jen.Id("old").Op(":=").Id("i").Dot("stack").Index(jen.Id("addr")),
				jen.If(jen.Id("old").Op("!=").Id(result)).Block(jen.Id("i").Dot("heap").Dot("Release").Call(jen.Id("old"))),
			)
		}
		body = append(body,
			jen.Id("i").Dot("stack").Index(jen.Id("addr")).Op("=").Id(result),
			jen.Id("i").Dot("sp").Op("-=").Lit(missing),
			jen.Id("i").Dot("fr").Dot("ip").Op("+=").Lit(state.width),
		)
	} else {
		if delta > 0 {
			body = append(body, jen.Id("i").Dot("stack").Index(jen.Id("i").Dot("sp")).Op("=").Id(result), jen.Id("i").Dot("sp").Op("++"))
		} else {
			if delta < 0 {
				body = append(body, jen.Id("i").Dot("sp").Op("-=").Lit(-delta))
			}
			body = append(body, top(1).Op("=").Id(result))
		}
		if local != nil {
			compile = append(compile, local.compile...)
			body = append(body, local.tail...)
		} else {
			body = append(body, jen.Id("i").Dot("fr").Dot("ip").Op("+=").Lit(state.width))
		}
	}

	compile = append(compile,
		jen.Id("c").Dot("ip").Op("+=").Lit(width(first)),
		jen.Return(closure(body...)),
	)
	return compile, nil
}

// stores reports whether the sink writes a local slot rather than ending a handler.
func (s *sink) stores() bool {
	return s != nil && s.slot != nil
}

func trapping(consumer instr.Opcode, inputs []value, kind instr.Kind) ([]jen.Code, error) {
	var compile, body []jen.Code
	for _, source := range inputs {
		compile = append(compile, source.compile...)
		body = append(body, source.push...)
	}
	body = append(body,
		underflow(2),
		jen.Id("rhs").Op(":=").Add(unbox(kind, jen.Id("i").Dot("sp").Op("-").Lit(1))),
		jen.Id("lhs").Op(":=").Add(unbox(kind, jen.Id("i").Dot("sp").Op("-").Lit(2))),
		jen.If(jen.Id("rhs").Op("==").Lit(0)).Block(jen.Panic(jen.Id("ErrDivideByZero"))),
		jen.Id("result").Op(":=").Add(compute(consumer, jen.Id("lhs"), jen.Id("rhs"))),
		jen.Id("i").Dot("sp").Op("--"),
		top(1).Op("=").Id("result"),
		next(),
	)
	first := consumer
	if len(inputs) > 0 {
		first = inputs[0].op
	}
	compile = append(compile,
		jen.Id("c").Dot("ip").Op("+=").Lit(width(first)),
		jen.Return(closure(body...)),
	)
	return compile, nil
}

// branchTail ends a handler with its br_if. Each edge runs the steps it absorbed, then moves the
// frame: the fall-through past the pattern, the taken edge to its target and past what the target
// absorbed. A taken edge that does not move forward spends heat; when that parks the frame it
// parks at the target and skips the absorbed steps, which the target runs when the frame resumes.
func branchTail(state *state, condition jen.Code, pops int, body []jen.Code) []jen.Code {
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
		taken := jen.If(condition).Block(append(slices.Clone(path), jen.Return())...)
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

func arity(op instr.Opcode) (int, bool) {
	if op == instr.I32_EQZ || op == instr.I64_EQZ {
		return 1, true
	}
	for _, family := range families {
		if slices.Contains(family.binary, op) || slices.Contains(family.compare, op) {
			return 2, true
		}
	}
	return 0, false
}

func compute(op instr.Opcode, operands ...jen.Code) jen.Code {
	lhs := operands[0]
	if len(operands) == 1 {
		switch op {
		case instr.I32_EQZ, instr.I64_EQZ:
			return jen.Qual(typesPkg, "BoxI1").Call(jen.Add(lhs).Op("==").Lit(0))
		}
	}
	rhs := operands[1]
	binary := func(name string, value jen.Code) jen.Code {
		return jen.Qual(typesPkg, name).Call(value)
	}
	compare := func(value jen.Code) jen.Code {
		return binary("BoxI1", value)
	}
	switch op {
	case instr.I32_ADD:
		return binary("BoxI32", jen.Add(lhs).Op("+").Add(rhs))
	case instr.I32_SUB:
		return binary("BoxI32", jen.Add(lhs).Op("-").Add(rhs))
	case instr.I32_MUL:
		return binary("BoxI32", jen.Add(lhs).Op("*").Add(rhs))
	case instr.I32_DIV_S:
		return binary("BoxI32", jen.Add(lhs).Op("/").Add(rhs))
	case instr.I32_DIV_U:
		return binary("BoxI32", jen.Int32().Call(jen.Uint32().Call(lhs).Op("/").Uint32().Call(rhs)))
	case instr.I32_REM_S:
		return binary("BoxI32", jen.Add(lhs).Op("%").Add(rhs))
	case instr.I32_REM_U:
		return binary("BoxI32", jen.Int32().Call(jen.Uint32().Call(lhs).Op("%").Uint32().Call(rhs)))
	case instr.I32_SHL:
		return binary("BoxI32", jen.Add(lhs).Op("<<").Parens(jen.Add(rhs).Op("&").Lit(0x1f)))
	case instr.I32_SHR_S:
		return binary("BoxI32", jen.Add(lhs).Op(">>").Parens(jen.Add(rhs).Op("&").Lit(0x1f)))
	case instr.I32_SHR_U:
		return binary("BoxI32", jen.Int32().Call(jen.Uint32().Call(lhs).Op(">>").Parens(jen.Add(rhs).Op("&").Lit(0x1f))))
	case instr.I32_XOR:
		payload := jen.Uint64().Call(lhs).Op("^").Uint64().Call(rhs)
		tag := jen.Uint64().Call(lhs).Op("&").Uint64().Call(rhs).Op("&").Op("^").Uint64().Call(jen.Qual(typesPkg, "VMask"))
		return jen.Qual(typesPkg, "Boxed").Call(tag.Op("|").Parens(payload.Op("&").Qual(typesPkg, "VMask")))
	case instr.I32_OR:
		return jen.Qual(typesPkg, "Boxed").Call(jen.Uint64().Call(lhs).Op("|").Uint64().Call(rhs))
	case instr.I32_AND:
		return jen.Qual(typesPkg, "Boxed").Call(jen.Uint64().Call(lhs).Op("&").Uint64().Call(rhs))
	case instr.I32_ROTL:
		return binary("BoxI32", jen.Int32().Call(jen.Qual("math/bits", "RotateLeft32").Call(jen.Uint32().Call(lhs), jen.Int().Call(rhs))))
	case instr.I32_ROTR:
		return binary("BoxI32", jen.Int32().Call(jen.Qual("math/bits", "RotateLeft32").Call(jen.Uint32().Call(lhs), jen.Op("-").Int().Call(rhs))))
	case instr.I32_EQ:
		return compare(jen.Add(lhs).Op("==").Add(rhs))
	case instr.I32_NE:
		return compare(jen.Add(lhs).Op("!=").Add(rhs))
	case instr.I32_LT_S:
		return compare(jen.Add(lhs).Op("<").Add(rhs))
	case instr.I32_LT_U:
		return compare(jen.Uint32().Call(lhs).Op("<").Uint32().Call(rhs))
	case instr.I32_GT_S:
		return compare(jen.Add(lhs).Op(">").Add(rhs))
	case instr.I32_GT_U:
		return compare(jen.Uint32().Call(lhs).Op(">").Uint32().Call(rhs))
	case instr.I32_LE_S:
		return compare(jen.Add(lhs).Op("<=").Add(rhs))
	case instr.I32_LE_U:
		return compare(jen.Uint32().Call(lhs).Op("<=").Uint32().Call(rhs))
	case instr.I32_GE_S:
		return compare(jen.Add(lhs).Op(">=").Add(rhs))
	case instr.I32_GE_U:
		return compare(jen.Uint32().Call(lhs).Op(">=").Uint32().Call(rhs))
	case instr.I64_ADD, instr.I64_SUB, instr.I64_MUL, instr.I64_DIV_S, instr.I64_REM_S,
		instr.I64_SHL, instr.I64_SHR_S, instr.I64_XOR, instr.I64_AND, instr.I64_OR:
		token := "+"
		switch op {
		case instr.I64_SUB:
			token = "-"
		case instr.I64_MUL:
			token = "*"
		case instr.I64_DIV_S:
			token = "/"
		case instr.I64_REM_S:
			token = "%"
		case instr.I64_SHL:
			token = "<<"
		case instr.I64_SHR_S:
			token = ">>"
		case instr.I64_XOR:
			token = "^"
		case instr.I64_AND:
			token = "&"
		case instr.I64_OR:
			token = "|"
		}
		value := jen.Add(lhs).Op(token).Add(rhs)
		if op == instr.I64_SHL || op == instr.I64_SHR_S {
			value = jen.Add(lhs).Op(token).Parens(jen.Add(rhs).Op("&").Lit(0x3f))
		}
		return jen.Id("i").Dot("boxI64").Call(value)
	case instr.I64_DIV_U, instr.I64_REM_U:
		token := "/"
		if op == instr.I64_REM_U {
			token = "%"
		}
		return jen.Id("i").Dot("boxI64").Call(jen.Int64().Call(jen.Uint64().Call(lhs).Op(token).Uint64().Call(rhs)))
	case instr.I64_SHR_U:
		return jen.Id("i").Dot("boxI64").Call(jen.Int64().Call(jen.Uint64().Call(lhs).Op(">>").Parens(jen.Add(rhs).Op("&").Lit(0x3f))))
	case instr.I64_ROTL, instr.I64_ROTR:
		count := jen.Int().Call(rhs)
		if op == instr.I64_ROTR {
			count = jen.Op("-").Int().Call(rhs)
		}
		return jen.Id("i").Dot("boxI64").Call(jen.Int64().Call(jen.Qual("math/bits", "RotateLeft64").Call(jen.Uint64().Call(lhs), count)))
	case instr.I64_EQ, instr.I64_NE, instr.I64_LT_S, instr.I64_GT_S, instr.I64_LE_S, instr.I64_GE_S:
		token := "=="
		switch op {
		case instr.I64_NE:
			token = "!="
		case instr.I64_LT_S:
			token = "<"
		case instr.I64_GT_S:
			token = ">"
		case instr.I64_LE_S:
			token = "<="
		case instr.I64_GE_S:
			token = ">="
		}
		return compare(jen.Add(lhs).Op(token).Add(rhs))
	case instr.I64_LT_U, instr.I64_GT_U, instr.I64_LE_U, instr.I64_GE_U:
		token := "<"
		switch op {
		case instr.I64_GT_U:
			token = ">"
		case instr.I64_LE_U:
			token = "<="
		case instr.I64_GE_U:
			token = ">="
		}
		return compare(jen.Uint64().Call(lhs).Op(token).Uint64().Call(rhs))
	case instr.F32_ADD, instr.F32_SUB, instr.F32_MUL, instr.F32_DIV:
		token := "+"
		switch op {
		case instr.F32_SUB:
			token = "-"
		case instr.F32_MUL:
			token = "*"
		case instr.F32_DIV:
			token = "/"
		}
		return binary("BoxF32", jen.Add(lhs).Op(token).Add(rhs))
	case instr.F32_REM:
		return binary("BoxF32", jen.Float32().Call(jen.Qual("math", "Mod").Call(jen.Float64().Call(lhs), jen.Float64().Call(rhs))))
	case instr.F32_MOD:
		return jen.Func().Params(jen.Id("lhs"), jen.Id("rhs").Float32()).Qual(typesPkg, "Boxed").Block(
			jen.Id("m").Op(":=").Qual("math", "Mod").Call(jen.Float64().Call(jen.Id("lhs")), jen.Float64().Call(jen.Id("rhs"))),
			jen.If(jen.Id("m").Op("!=").Lit(0).Op("&&").Parens(jen.Id("m").Op("<").Lit(0)).Op("!=").Parens(jen.Id("rhs").Op("<").Lit(0))).Block(jen.Id("m").Op("+=").Float64().Call(jen.Id("rhs"))),
			jen.Return(jen.Qual(typesPkg, "BoxF32").Call(jen.Float32().Call(jen.Id("m")))),
		).Call(lhs, rhs)
	case instr.F32_MIN:
		return binary("BoxF32", jen.Min(lhs, rhs))
	case instr.F32_MAX:
		return binary("BoxF32", jen.Max(lhs, rhs))
	case instr.F32_COPYSIGN:
		return binary("BoxF32", jen.Float32().Call(jen.Qual("math", "Copysign").Call(jen.Float64().Call(lhs), jen.Float64().Call(rhs))))
	case instr.F64_ADD, instr.F64_SUB, instr.F64_MUL, instr.F64_DIV:
		token := "+"
		switch op {
		case instr.F64_SUB:
			token = "-"
		case instr.F64_MUL:
			token = "*"
		case instr.F64_DIV:
			token = "/"
		}
		return binary("BoxF64", jen.Add(lhs).Op(token).Add(rhs))
	case instr.F64_REM:
		return binary("BoxF64", jen.Qual("math", "Mod").Call(lhs, rhs))
	case instr.F64_MOD:
		return jen.Func().Params(jen.Id("lhs"), jen.Id("rhs").Float64()).Qual(typesPkg, "Boxed").Block(
			jen.Id("m").Op(":=").Qual("math", "Mod").Call(jen.Id("lhs"), jen.Id("rhs")),
			jen.If(jen.Id("m").Op("!=").Lit(0).Op("&&").Parens(jen.Id("m").Op("<").Lit(0)).Op("!=").Parens(jen.Id("rhs").Op("<").Lit(0))).Block(jen.Id("m").Op("+=").Id("rhs")),
			jen.Return(jen.Qual(typesPkg, "BoxF64").Call(jen.Id("m"))),
		).Call(lhs, rhs)
	case instr.F64_MIN:
		return binary("BoxF64", jen.Qual("math", "Min").Call(lhs, rhs))
	case instr.F64_MAX:
		return binary("BoxF64", jen.Qual("math", "Max").Call(lhs, rhs))
	case instr.F64_COPYSIGN:
		return binary("BoxF64", jen.Qual("math", "Copysign").Call(lhs, rhs))
	case instr.F32_EQ, instr.F32_NE, instr.F32_LT, instr.F32_GT, instr.F32_LE, instr.F32_GE,
		instr.F64_EQ, instr.F64_NE, instr.F64_LT, instr.F64_GT, instr.F64_LE, instr.F64_GE:
		token := "=="
		switch op {
		case instr.F32_NE, instr.F64_NE:
			token = "!="
		case instr.F32_LT, instr.F64_LT:
			token = "<"
		case instr.F32_GT, instr.F64_GT:
			token = ">"
		case instr.F32_LE, instr.F64_LE:
			token = "<="
		case instr.F32_GE, instr.F64_GE:
			token = ">="
		}
		return compare(jen.Add(lhs).Op(token).Add(rhs))
	default:
		panic(fmt.Sprintf("unsupported numeric opcode %s", instr.TypeOf(op).Mnemonic))
	}
}

// checked lowers a signed or unsigned overflow-checked add, sub, or mul: it
// replaces the operands with the wrapped result and an i1 that is set when the
// exact result does not fit the lane, read signed or unsigned.
func checked(op instr.Opcode) jen.Code {
	lhs, rhs, result := jen.Id("lhs"), jen.Id("rhs"), jen.Id("result")
	exclusive := func(x, y jen.Code) *jen.Statement { return jen.Parens(jen.Add(x).Op("^").Add(y)) }
	sign := func(x *jen.Statement) jen.Code { return x.Op("<").Lit(0) }

	k := instr.TypeOf(op).Pop[0]
	kind, lane := "I32", jen.Uint32
	if k == instr.KindI64 {
		kind, lane = "I64", jen.Uint64
	}
	unsigned := func(x jen.Code) jen.Code { return lane().Call(x) }

	var body []jen.Code
	var overflow jen.Code
	switch op {
	case instr.I32_ADD_OVF_U, instr.I64_ADD_OVF_U:
		body = []jen.Code{result.Clone().Op(":=").Add(lhs).Op("+").Add(rhs)}
		overflow = jen.Add(unsigned(result)).Op("<").Add(unsigned(lhs))
	case instr.I32_SUB_OVF_U, instr.I64_SUB_OVF_U:
		body = []jen.Code{result.Clone().Op(":=").Add(lhs).Op("-").Add(rhs)}
		overflow = jen.Add(unsigned(lhs)).Op("<").Add(unsigned(rhs))
	case instr.I32_MUL_OVF_U:
		body = []jen.Code{
			jen.Id("wide").Op(":=").Uint64().Call(unsigned(lhs)).Op("*").Uint64().Call(unsigned(rhs)),
			result.Clone().Op(":=").Int32().Call(jen.Id("wide")),
		}
		overflow = jen.Id("wide").Op(">>").Lit(32).Op("!=").Lit(0)
	case instr.I64_MUL_OVF_U:
		body = []jen.Code{
			jen.List(jen.Id("high"), jen.Id("low")).Op(":=").Qual("math/bits", "Mul64").Call(unsigned(lhs), unsigned(rhs)),
			result.Clone().Op(":=").Int64().Call(jen.Id("low")),
		}
		overflow = jen.Id("high").Op("!=").Lit(0)
	case instr.I32_ADD_OVF_S, instr.I64_ADD_OVF_S:
		body = []jen.Code{result.Clone().Op(":=").Add(lhs).Op("+").Add(rhs)}
		overflow = sign(exclusive(lhs, result).Op("&").Add(exclusive(rhs, result)))
	case instr.I32_SUB_OVF_S, instr.I64_SUB_OVF_S:
		body = []jen.Code{result.Clone().Op(":=").Add(lhs).Op("-").Add(rhs)}
		overflow = sign(exclusive(lhs, rhs).Op("&").Add(exclusive(lhs, result)))
	case instr.I32_MUL_OVF_S:
		body = []jen.Code{
			jen.Id("wide").Op(":=").Int64().Call(lhs).Op("*").Int64().Call(rhs),
			result.Clone().Op(":=").Int32().Call(jen.Id("wide")),
		}
		overflow = jen.Id("wide").Op("!=").Int64().Call(result)
	case instr.I64_MUL_OVF_S:
		high := jen.Uint64().Call(jen.Add(lhs).Op(">>").Lit(63)).Op("&").Uint64().Call(rhs).
			Op("+").Uint64().Call(jen.Add(rhs).Op(">>").Lit(63)).Op("&").Uint64().Call(lhs)
		body = []jen.Code{
			jen.List(jen.Id("high"), jen.Id("low")).Op(":=").Qual("math/bits", "Mul64").Call(jen.Uint64().Call(lhs), jen.Uint64().Call(rhs)),
			jen.Id("high").Op("-=").Add(high),
			result.Clone().Op(":=").Int64().Call(jen.Id("low")),
		}
		overflow = jen.Int64().Call(jen.Id("high")).Op("!=").Add(result).Op(">>").Lit(63)
	default:
		panic(fmt.Sprintf("unsupported checked opcode %s", instr.TypeOf(op).Mnemonic))
	}

	code := []jen.Code{
		underflow(2),
		lhs.Clone().Op(":=").Add(unbox(k, jen.Id("i").Dot("sp").Op("-").Lit(2))),
		rhs.Clone().Op(":=").Add(unbox(k, jen.Id("i").Dot("sp").Op("-").Lit(1))),
	}
	code = append(code, body...)
	code = append(code,
		jen.Id("flag").Op(":=").Add(overflow),
		top(2).Op("=").Add(boxed(kind, result)),
		top(1).Op("=").Qual(typesPkg, "BoxI1").Call(jen.Id("flag")),
		next(),
	)
	return handler(code...)
}

func unbox(kind instr.Kind, index jen.Code) jen.Code {
	value := jen.Id("i").Dot("stack").Index(index)
	if kind.Repr() == instr.KindI64 {
		return jen.Id("i").Dot("unboxI64").Call(value)
	}
	name, ok := kindName(kind)
	if !ok {
		panic(fmt.Sprintf("unsupported consumed kind %s", kind))
	}
	return value.Dot(name).Call()
}
