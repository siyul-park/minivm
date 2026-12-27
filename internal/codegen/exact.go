package codegen

import (
	"slices"

	"github.com/dave/jennifer/jen"
	"github.com/siyul-park/minivm/instr"
)

// The exact handler of a declared opcode reads its operands from the stack,
// calls the operation, and only then changes the machine: it writes the results,
// releases the operands it still owns, and moves past the instruction. So a trap
// leaves every operand, and a Close that panics finds the results in place.

// exact writes the handler table entry of op from its operations.
func exact(op instr.Opcode, operations []operation) jen.Code {
	body := closure(handle(op, operations)...)
	switch immediate := operations[0].immediate; {
	case immediate == nil:
		return threaderFunc(jen.Id("c").Dot("ip").Op("++"), jen.Return(body))
	case immediate.name == "Type":
		return typeAt(jen.Id("typ").Op(":=").Id("c").Dot("types").Index(jen.Id("idx")), jen.Return(body))
	default:
		return assertType(immediate.name, jen.Return(body))
	}
}

func handle(op instr.Opcode, operations []operation) []jen.Code {
	info := instr.TypeOf(op)
	pops, pushes := len(info.Pop), len(info.Push)
	word := func(n int) jen.Code { return top(pops - n) }

	var body []jen.Code
	if pops > 0 {
		body = append(body, underflow(pops))
	}
	if pushes > pops {
		body = append(body, jen.If(jen.Id("i").Dot("sp").Op("+").Lit(pushes-pops).Op(">").Len(jen.Id("i").Dot("stack"))).Block(jen.Panic(jen.Id("ErrStackOverflow"))))
	}

	releases := make([][]jen.Code, len(operations))
	for n, o := range operations {
		releases[n] = o.releases(info.Pop)
	}
	shared := !slices.ContainsFunc(releases, func(r []jen.Code) bool { return len(r) != len(releases[0]) })

	at := -1
	if len(operations) > 1 {
		at = switched(operations)
	}
	// An operand the handler releases or switches on is read once, into a
	// variable; any other is read where the operation takes it.
	args := make([]jen.Code, pops)
	for n, a := range operations[0].operands {
		args[n] = word(n)
		if n != at && !slices.ContainsFunc(operations, func(o operation) bool { return o.owns(n, info.Pop) }) {
			continue
		}
		body = append(body, jen.Id(a.name).Op(":=").Add(word(n)))
		args[n] = jen.Id(a.name)
	}

	results := []string{"result", "flag"}[:pushes]
	if at < 0 {
		body = append(body, operations[0].call(args, -1, results, ":=")...)
	} else {
		for n := range operations[0].results {
			body = append(body, jen.Var().Id(results[n]).Qual(typesPkg, "Boxed"))
		}
		cases := make([]jen.Code, 0, len(operations)+1)
		for n, o := range operations {
			stmts := o.call(args, at, results, "=")
			if !shared {
				stmts = append(stmts, releases[n]...)
			}
			cases = append(cases, jen.Case(o.operands[at].typ.code()).Block(stmts...))
		}
		cases = append(cases, jen.Default().Block(jen.Panic(jen.Id("ErrTypeMismatch"))))
		name := operations[0].operands[at].name
		body = append(body,
			reference(jen.Id(name)),
			jen.Switch(jen.Id("obj").Op(":=").Id("i").Dot("heap").Dot("At").Call(jen.Id(name).Dot("Ref").Call()).Assert(jen.Type())).Block(cases...),
		)
	}

	switch drop := pops - pushes; {
	case drop == 1:
		body = append(body, jen.Id("i").Dot("sp").Op("--"))
	case drop > 0:
		body = append(body, jen.Id("i").Dot("sp").Op("-=").Lit(drop))
	case drop < 0:
		body = append(body, jen.Id("i").Dot("sp").Op("+=").Lit(-drop))
	}
	for n, result := range results {
		body = append(body, top(pushes-n).Op("=").Id(result))
	}
	if shared {
		body = append(body, releases[0]...)
	}
	return append(body, jen.Id("i").Dot("fr").Dot("ip").Op("+=").Lit(width(op)))
}

// releases releases the operands the handler owns, the top one first.
func (o operation) releases(pop []instr.Kind) []jen.Code {
	var body []jen.Code
	for n := len(o.operands) - 1; n >= 0; n-- {
		if o.owns(n, pop) {
			body = append(body, jen.Id("i").Dot("heap").Dot("Release").Call(jen.Id(o.operands[n].name)))
		}
	}
	return body
}

// owns reports whether the stack's reference to operand n is still the
// handler's once the operation has run. A word that can name a heap cell, a
// reference or a wide i64, is, unless the operation takes it as a narrower
// scalar, which proves it holds none.
func (o operation) owns(n int, pop []instr.Kind) bool {
	switch pop[len(pop)-1-n].Repr() {
	case instr.KindRef, instr.KindI64, instr.KindAny:
	default:
		return false
	}
	typ := o.operands[n].typ
	return !typ.scalar() || scalarKinds[typ.name] == instr.KindI64
}

// call evaluates the operation over args, the operand at dispatch being the
// switched object, into the boxed variables results.
func (o operation) call(args []jen.Code, dispatch int, results []string, assign string) []jen.Code {
	var params []jen.Code
	if o.machine {
		params = append(params, jen.Id("i"))
	}
	if o.immediate != nil {
		params = append(params, jen.Id("typ"))
	}
	for n, a := range o.operands {
		if n == dispatch {
			params = append(params, jen.Id("obj"))
			continue
		}
		params = append(params, read(a.typ, args[n]))
	}
	call := jen.Id(o.name).Call(params...)

	switch {
	case len(o.results) == 0 && !o.fails:
		return []jen.Code{call}
	case len(o.results) == 1 && !o.fails:
		return []jen.Code{jen.Id(results[0]).Op(assign).Add(box(o.results[0], call))}
	}
	var names, boxing []jen.Code
	for n, typ := range o.results {
		// A word needs no boxing, so it takes its variable at once.
		if typ.word() && assign == ":=" {
			names = append(names, jen.Id(results[n]))
			continue
		}
		temp := []string{"out", "ok"}[n]
		names = append(names, jen.Id(temp))
		boxing = append(boxing, jen.Id(results[n]).Op(assign).Add(box(typ, jen.Id(temp))))
	}
	if o.fails {
		names = append(names, jen.Id("err"))
	}
	stmts := []jen.Code{jen.List(names...).Op(":=").Add(call)}
	if o.fails {
		stmts = append(stmts, jen.If(jen.Id("err").Op("!=").Nil()).Block(jen.Panic(jen.Id("err"))))
	}
	return append(stmts, boxing...)
}

// read is the value of typ the word holds, borrowed: nothing is released.
func read(typ goType, word jen.Code) jen.Code {
	if typ.word() {
		return word
	}
	if typ.object() {
		return jen.Id("deref").Index(typ.code()).Call(jen.Id("i"), word)
	}
	switch typ.name {
	case "bool":
		return jen.Add(word).Dot("Bool").Call()
	case "int8":
		return jen.Add(word).Dot("I8").Call()
	case "int32":
		return jen.Add(word).Dot("I32").Call()
	case "uint32":
		return jen.Uint32().Call(jen.Add(word).Dot("I32").Call())
	case "int64":
		return jen.Id("i").Dot("borrowI64").Call(word)
	case "uint64":
		return jen.Uint64().Call(jen.Id("i").Dot("borrowI64").Call(word))
	case "float32":
		return jen.Add(word).Dot("F32").Call()
	default:
		return jen.Add(word).Dot("F64").Call()
	}
}

// box is the stack word of x, a result of typ.
func box(typ goType, x jen.Code) jen.Code {
	switch {
	case typ.word():
		return x
	case typ.object():
		return jen.Qual(typesPkg, "BoxRef").Call(jen.Id("i").Dot("heap").Dot("Add").Call(x))
	}
	switch typ.name {
	case "bool":
		return jen.Qual(typesPkg, "BoxI1").Call(x)
	case "int8":
		return jen.Qual(typesPkg, "BoxI8").Call(x)
	case "int32":
		return jen.Qual(typesPkg, "BoxI32").Call(x)
	case "uint32":
		return jen.Qual(typesPkg, "BoxI32").Call(jen.Int32().Call(x))
	case "int64":
		return jen.Id("i").Dot("boxI64").Call(x)
	case "uint64":
		return jen.Id("i").Dot("boxI64").Call(jen.Int64().Call(x))
	case "float32":
		return jen.Qual(typesPkg, "BoxF32").Call(x)
	default:
		return jen.Qual(typesPkg, "BoxF64").Call(x)
	}
}
