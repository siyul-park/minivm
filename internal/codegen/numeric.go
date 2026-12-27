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
	if pending(state, current) {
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
	if consumer.Traps() && local == nil {
		return trapping(state.decls, consumer, inputs, kind)
	}
	if consumer.Traps() {
		return nil, fmt.Errorf("%s cannot fuse with %s", instr.TypeOf(consumer).Mnemonic, instr.TypeOf(local.op).Mnemonic)
	}

	var compile, body []jen.Code

	delta := len(inputs) - arity + 1
	missing := arity - len(inputs)
	// A box the heap refuses leaves the operands, so those on the stack are
	// borrowed while computing and released after.
	held := kind.Repr() == instr.KindI64 && instr.TypeOf(consumer).Push[0].Repr() == instr.KindI64
	if !conditional && !local.stores() && delta > 0 {
		body = append(body, overflowAt(0))
	}
	for _, source := range inputs {
		compile = append(compile, source.compile...)
		body = append(body, source.check...)
		body = append(body, source.body...)
	}

	operands := make([]jen.Code, 0, arity)
	if missing > 0 {
		var trap jen.Code = jen.Panic(jen.Id("ErrStackUnderflow"))
		if local != nil && !local.stores() {
			// The tail's own trap offset is the trailer's; underflow belongs to this operation.
			trap = fail("ErrStackUnderflow", local.at)
		}
		body = append(body, jen.If(jen.Id("i").Dot("sp").Op("<").Lit(missing)).Block(trap))
		for index := missing; index > 0; index-- {
			at := jen.Id("i").Dot("sp").Op("-").Lit(index)
			if held {
				operands = append(operands, borrowI64(jen.Id("i").Dot("stack").Index(at)))
				continue
			}
			operands = append(operands, unbox(kind, at))
		}
	}
	boxed := state.decls.bitwise(consumer)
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
	body = append(body, state.decls.compute(consumer, result, operands...)...)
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
		if held {
			body = append(body, release(missing)...)
		}
		body = append(body,
			jen.Id("i").Dot("stack").Index(jen.Id("addr")).Op("=").Id(result),
			jen.Id("i").Dot("sp").Op("-=").Lit(missing),
			jen.Id("i").Dot("fr").Dot("ip").Op("+=").Lit(state.width),
		)
	} else {
		if held {
			body = append(body, release(missing)...)
		}
		if delta > 0 {
			body = append(body, push(jen.Id(result)))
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

	return fused(first, compile, body...), nil
}

// stores reports whether the sink writes a local slot rather than ending a handler.
func (s *sink) stores() bool {
	return s != nil && s.slot != nil
}

// trapping emits a numeric operation that traps, on operands pushed to the
// stack. It borrows them, so a trap leaves them there.
func trapping(decls declarations, consumer instr.Opcode, inputs []value, kind instr.Kind) ([]jen.Code, error) {
	var compile, body []jen.Code
	for _, source := range inputs {
		compile = append(compile, source.compile...)
		body = append(body, source.push...)
	}
	wide := kind.Repr() == instr.KindI64
	read := func(name string, back int) []jen.Code {
		at := jen.Id("i").Dot("sp").Op("-").Lit(back)
		if wide {
			return []jen.Code{jen.Id(name).Op(":=").Add(borrowI64(jen.Id("i").Dot("stack").Index(at)))}
		}
		return []jen.Code{jen.Id(name).Op(":=").Add(unbox(kind, at))}
	}
	body = append(body, underflow(2))
	body = append(body, read("rhs", 1)...)
	body = append(body, read("lhs", 2)...)
	body = append(body, decls.compute(consumer, "result", jen.Id("lhs"), jen.Id("rhs"))...)
	if wide {
		body = append(body, release(2)...)
	}
	body = append(body,
		jen.Id("i").Dot("sp").Op("--"),
		top(1).Op("=").Id("result"),
		next(),
	)
	first := consumer
	if len(inputs) > 0 {
		first = inputs[0].op
	}
	return fused(first, compile, body...), nil
}

// release releases the i64 words in the n top stack slots, the top one first.
func release(n int) []jen.Code {
	var body []jen.Code
	for back := 1; back <= n; back++ {
		body = append(body, jen.Id("i").Dot("heap").Dot("Release").Call(top(back)))
	}
	return body
}

func borrowI64(word jen.Code) jen.Code {
	return jen.Id("i").Dot("borrowI64").Call(word)
}

// bitwise reports whether op takes its operands as boxed words.
func (d declarations) bitwise(op instr.Opcode) bool {
	return d[op] != nil && d[op][0].operands[0].typ.word()
}

// compute declares result as what the operation declared for op computes from
// operands.
func (d declarations) compute(op instr.Opcode, result string, operands ...jen.Code) []jen.Code {
	o := d[op][0]
	args := make([]jen.Code, len(operands))
	for n, a := range o.operands {
		switch a.typ.name {
		case "uint32", "uint64":
			args[n] = jen.Id(a.typ.name).Call(operands[n])
		default:
			args[n] = operands[n]
		}
	}
	call := jen.Id(o.name).Call(args...)
	if !o.fails {
		return []jen.Code{jen.Id(result).Op(":=").Add(box(o.results[0], call))}
	}
	return []jen.Code{
		jen.List(jen.Id("out"), jen.Id("err")).Op(":=").Add(call),
		jen.If(jen.Id("err").Op("!=").Nil()).Block(jen.Panic(jen.Id("err"))),
		jen.Id(result).Op(":=").Add(box(o.results[0], jen.Id("out"))),
	}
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

func unbox(kind instr.Kind, index jen.Code) jen.Code {
	value := jen.Id("i").Dot("stack").Index(index)
	if kind.Repr() == instr.KindI64 {
		return unboxI64(value)
	}
	name, ok := kindName(kind)
	if !ok {
		panic(fmt.Sprintf("unsupported consumed kind %s", kind))
	}
	return value.Dot(name).Call()
}

// unboxI64 consumes the i64 in slot, an operand stack slot.
func unboxI64(slot jen.Code) jen.Code {
	return jen.Id("i").Dot("unboxI64").Call(jen.Op("&").Add(slot))
}
