package codegen

import (
	"fmt"
	"strings"

	"github.com/dave/jennifer/jen"
	"github.com/siyul-park/minivm/instr"
)

func threaderType(file *jen.File) {
	file.Type().Id("threader").Struct(
		jen.Id("types").Index().Qual(typesPkg, "Type"),
		jen.Id("constants").Index().Qual(typesPkg, "Boxed"),
		jen.Id("heap").Op("*").Qual(typesPkg, "Heap"),
		jen.Id("locals").Index().Qual(typesPkg, "Kind"),
		jen.Id("localTypes").Index().Qual(typesPkg, "Type"),
		jen.Id("globals").Index().Qual(typesPkg, "Kind"),
		jen.Id("globalTypes").Index().Qual(typesPkg, "Type"),
		jen.Id("captures").Index().Qual(typesPkg, "Kind"),
		jen.Id("captureTypes").Index().Qual(typesPkg, "Type"),
		jen.Id("code").Index().Byte(),
		jen.Id("ip").Int(),
		jen.Id("exact").Bool(),
		jen.Id("traps").Index().Uint8(),
		// breadth is the most params a tag of the program carries, which a
		// host call's results make room for.
		jen.Id("breadth").Int(),
	)
}

// fusionTable is the table of fusion matchers by first opcode. Each matcher is
// a named function the table's entry calls, marked go:noinline: a matcher only
// runs while threading, and inlining it would put the handler closure it
// returns into a clone the compiler builds without inlining.
func fusionTable(file *jen.File, patterns []pattern, decls declarations) (jen.Code, error) {
	var groups [256][]pattern
	for _, pattern := range patterns {
		groups[pattern[0].op] = append(groups[pattern[0].op], pattern)
	}

	var entries []jen.Code
	for opcode, patterns := range groups {
		if len(patterns) == 0 {
			continue
		}
		body := []jen.Code{jen.Id("start").Op(":=").Id("c").Dot("ip")}
		var name strings.Builder
		for _, part := range strings.FieldsFunc(instr.TypeOf(instr.Opcode(opcode)).Mnemonic, func(r rune) bool { return r == '.' || r == '_' }) {
			name.WriteString(strings.ToUpper(part[:1]) + part[1:])
		}
		for n, pattern := range patterns {
			statements, trap, err := compose(pattern, decls)
			if err != nil {
				return nil, err
			}
			guards := []jen.Code{jen.If(jen.Op("!").Parens(guard(pattern, false))).Block(jen.Return(jen.Nil()))}
			if branch := pattern.branch(); branch >= 0 {
				guards = append(guards, jen.Id("offset").Op(":=").Qual(instrPkg, "ParseI16").Call(jen.Id("c").Dot("code"), jen.Id("start").Op("+").Lit(pattern[:branch].width()+1)))
				if taken := guard(pattern, true); taken != nil {
					guards = append(guards, jen.If(jen.Op("!").Parens(taken)).Block(jen.Return(jen.Nil())))
				}
			}
			statements = append(guards, statements...)
			matcher := fmt.Sprintf("fuse%s%d", name.String(), n)
			file.Comment("//go:noinline")
			file.Func().Id(matcher).Params(jen.Id("c").Op("*").Id("threader"), jen.Id("start").Int()).Func().Params(jen.Op("*").Id("Interpreter")).Block(
				jen.For(jen.Range().Lit(1)).Block(statements...),
				jen.Return(jen.Nil()),
			)
			file.Line()
			attempt := jen.Id(matcher).Call(jen.Id("c"), jen.Id("start"))
			body = append(body, jen.If(jen.Id("fn").Op(":=").Add(attempt), jen.Id("fn").Op("!=").Nil()).Block(
				jen.Return(jen.Id("fn"), jen.Lit(trap)),
			))
		}
		body = append(body, jen.Return(jen.Nil(), jen.Lit(0)))
		entries = append(entries, jen.Qual(instrPkg, symbol(instr.Opcode(opcode))).Op(":").Func().Params(jen.Id("c").Op("*").Id("threader")).Params(jen.Func().Params(jen.Op("*").Id("Interpreter")), jen.Uint8()).Block(body...))
	}

	table := jen.Index(jen.Lit(256)).Func().Params(jen.Id("c").Op("*").Id("threader")).Params(jen.Func().Params(jen.Op("*").Id("Interpreter")), jen.Uint8())
	return table.ValuesFunc(func(group *jen.Group) {
		for _, entry := range entries {
			group.Line().Add(entry)
		}
	}), nil
}

// guard checks the steps on one edge of the pattern: the opcode of each, and the immediate each
// repeats. The sequential edge is read from start; the taken edge from the br_if's target, which
// is the bytes after it plus its offset. It is nil when the taken edge has no step.
func guard(pattern pattern, taken bool) jen.Code {
	at := func(delta int) *jen.Statement { return adjust(jen.Id("start"), delta) }
	size := pattern.width()
	if taken {
		base := pattern[:pattern.branch()+1].width()
		at = func(delta int) *jen.Statement { return adjust(jen.Id("start"), base+delta).Op("+").Id("offset") }
		size = 0
		for _, current := range pattern {
			if current.taken {
				size += width(current.op)
			}
		}
		if size == 0 {
			return nil
		}
	}
	cond := at(size).Op("<=").Len(jen.Id("c").Dot("code"))
	if taken {
		cond = at(0).Op(">=").Lit(0).Op("&&").Add(cond)
	}
	run := 0
	for index, current := range pattern {
		if current.taken != taken {
			continue
		}
		if index > 0 {
			cond = cond.Op("&&").Add(jen.Qual(instrPkg, "Opcode").Call(jen.Id("c").Dot("code").Index(at(run))).Op("==").Qual(instrPkg, symbol(current.op)))
		}
		if current.same > 0 {
			repeated := adjust(jen.Id("start"), pattern[:index-current.same].width()+1)
			cond = cond.Op("&&").Add(jen.Qual(instrPkg, "ParseU16").Call(jen.Id("c").Dot("code"), at(run+1)).Op("==").Qual(instrPkg, "ParseU16").Call(jen.Id("c").Dot("code"), repeated))
		}
		run += width(current.op)
	}
	return cond
}

// handlerTable is the table of exact handlers by opcode: of a declared opcode
// from its operations, of any other from its lowerer.
func handlerTable(decls declarations) jen.Code {
	table := jen.Index(jen.Lit(256)).Func().Params(jen.Id("c").Op("*").Id("threader")).Func().Params(jen.Id("i").Op("*").Id("Interpreter"))
	return table.ValuesFunc(func(group *jen.Group) {
		for n := range 256 {
			op := instr.Opcode(n)
			var entry jen.Code
			switch {
			case decls[op] != nil:
				entry = exact(op, decls[op])
			case lowerers[op] != nil:
				entry = lower(op)
			default:
				continue
			}
			group.Line().Qual(instrPkg, symbol(op)).Op(":").Add(entry)
		}
	})
}

func fallbackInit(file *jen.File) {
	file.Func().Id("init").Params().Block(
		jen.For(jen.List(jen.Id("i"), jen.Id("fn")).Op(":=").Range().Id("threaded")).Block(
			jen.If(jen.Id("fn").Op("==").Nil()).Block(
				jen.Id("threaded").Index(jen.Id("i")).Op("=").Func().Params(jen.Id("c").Op("*").Id("threader")).Func().Params(jen.Op("*").Id("Interpreter")).Block(
					jen.Id("inst").Op(":=").Qual(instrPkg, "Instruction").Call(jen.Id("c").Dot("code").Index(jen.Id("c").Dot("ip").Op(":"))),
					jen.Id("c").Dot("ip").Op("+=").Id("inst").Dot("Width").Call(),
					jen.Return(jen.Id("invalid")),
				),
			),
		),
	)
	file.Line()
}

func compileMethod(file *jen.File) {
	file.Func().Params(jen.Id("c").Op("*").Id("threader")).Id("Compile").Params(
		jen.Id("code").Index().Byte(),
		jen.Id("locals").Index().Qual(typesPkg, "Kind"),
		jen.Id("localTypes").Index().Qual(typesPkg, "Type"),
		jen.Id("captures").Index().Qual(typesPkg, "Kind"),
		jen.Id("captureTypes").Index().Qual(typesPkg, "Type"),
	).Index().Func().Params(jen.Op("*").Id("Interpreter")).Block(
		jen.Id("c").Dot("code").Op("=").Id("code"),
		jen.Id("c").Dot("locals").Op("=").Id("locals"),
		jen.Id("c").Dot("localTypes").Op("=").Id("localTypes"),
		jen.Id("c").Dot("captures").Op("=").Id("captures"),
		jen.Id("c").Dot("captureTypes").Op("=").Id("captureTypes"),
		jen.Id("c").Dot("ip").Op("=").Lit(0),
		jen.Id("c").Dot("traps").Op("=").Nil(),
		jen.Id("compiled").Op(":=").Make(jen.Index().Func().Params(jen.Op("*").Id("Interpreter")), jen.Len(jen.Id("code"))),
		jen.For(jen.Id("c").Dot("ip").Op("<").Len(jen.Id("code"))).Block(
			jen.Id("ip").Op(":=").Id("c").Dot("ip"),
			jen.If(jen.Op("!").Id("c").Dot("exact")).Block(
				jen.If(jen.Id("compile").Op(":=").Id("fusions").Index(jen.Id("code").Index(jen.Id("ip"))), jen.Id("compile").Op("!=").Nil()).Block(
					jen.If(jen.List(jen.Id("fn"), jen.Id("trap")).Op(":=").Id("compile").Call(jen.Id("c")), jen.Id("fn").Op("!=").Nil()).Block(
						jen.Id("compiled").Index(jen.Id("ip")).Op("=").Id("fn"),
						jen.If(jen.Id("trap").Op(">").Lit(0)).Block(
							jen.If(jen.Id("c").Dot("traps").Op("==").Nil()).Block(
								jen.Id("c").Dot("traps").Op("=").Make(jen.Index().Uint8(), jen.Len(jen.Id("code"))),
							),
							jen.Id("c").Dot("traps").Index(jen.Id("ip")).Op("=").Id("trap"),
						),
						jen.Continue(),
					),
				),
			),
			jen.Id("compiled").Index(jen.Id("ip")).Op("=").Id("threaded").Index(jen.Id("code").Index(jen.Id("ip"))).Call(jen.Id("c")),
		),
		jen.For(jen.Id("ip").Op(":=").Lit(0), jen.Id("ip").Op("<").Len(jen.Id("code")), jen.Id("ip").Op("++")).Block(
			jen.If(jen.Id("compiled").Index(jen.Id("ip")).Op("==").Nil()).Block(
				jen.Id("compiled").Index(jen.Id("ip")).Op("=").Id("invalid"),
			),
		),
		jen.Return(jen.Id("compiled")),
	)
}

func threaderMethods(file *jen.File) {
	for _, op := range []instr.Opcode{instr.LOCAL_GET, instr.GLOBAL_GET, instr.UPVAL_GET} {
		slotMethod(file, op)
		file.Line()
	}
	constantMethod(file)
	file.Line()
}

func slotMethod(file *jen.File, op instr.Opcode) {
	info, _ := slotInfo(op)
	at := jen.Int().Call(jen.Id("c").Dot("code").Index(jen.Id("at")))
	if op == instr.GLOBAL_GET {
		at = jen.Qual(instrPkg, "ParseU16").Call(jen.Id("c").Dot("code"), jen.Id("at"))
	}
	file.Func().Params(jen.Id("c").Op("*").Id("threader")).Id(info.method).Params(
		jen.Id("at").Int(),
		jen.Id("kind").Qual(typesPkg, "Kind"),
	).Params(jen.Int(), jen.Bool()).Block(
		jen.Id("idx").Op(":=").Add(at),
		jen.If(
			jen.Id("idx").Op(">=").Len(jen.Id("c").Dot(info.kinds)).Op("||").
				Id("c").Dot(info.kinds).Index(jen.Id("idx")).Dot("Repr").Call().Op("!=").Id("kind"),
		).Block(jen.Return(jen.Lit(0), jen.False())),
		jen.Return(jen.Id("idx"), jen.True()),
	)
}

func constantMethod(file *jen.File) {
	file.Func().Params(jen.Id("c").Op("*").Id("threader")).Id("constant").Params(
		jen.Id("at").Int(),
		jen.Id("kind").Qual(typesPkg, "Kind"),
	).Params(
		jen.Qual(typesPkg, "Boxed"),
		jen.Bool(),
	).Block(
		jen.Id("idx").Op(":=").Qual(instrPkg, "ParseU16").Call(jen.Id("c").Dot("code"), jen.Id("at")),
		jen.If(jen.Id("idx").Op(">=").Len(jen.Id("c").Dot("constants"))).Block(
			jen.Return(jen.Qual(typesPkg, "Boxed").Call(jen.Lit(0)), jen.False()),
		),
		jen.Id("boxed").Op(":=").Id("c").Dot("constants").Index(jen.Id("idx")),
		jen.If(jen.Id("kind").Op("==").Qual(typesPkg, "KindI64")).Block(
			jen.Switch(jen.Id("boxed").Dot("Kind").Call()).Block(
				jen.Case(jen.Qual(typesPkg, "KindI64")),
				jen.Case(jen.Qual(typesPkg, "KindRef")).Block(
					jen.Id("ref").Op(":=").Id("boxed").Dot("Ref").Call(),
					jen.If(jen.Id("ref").Op("<").Lit(0).Op("||").Id("ref").Op(">=").Id("c").Dot("heap").Dot("Len").Call()).Block(
						jen.Return(jen.Qual(typesPkg, "Boxed").Call(jen.Lit(0)), jen.False()),
					),
					jen.If(jen.List(jen.Id("_"), jen.Id("ok")).Op(":=").Id("c").Dot("heap").Dot("At").Call(jen.Id("ref")).Assert(jen.Qual(typesPkg, "I64")), jen.Op("!").Id("ok")).Block(
						jen.Return(jen.Qual(typesPkg, "Boxed").Call(jen.Lit(0)), jen.False()),
					),
				),
				jen.Default().Block(
					jen.Return(jen.Qual(typesPkg, "Boxed").Call(jen.Lit(0)), jen.False()),
				),
			),
		).Else().If(jen.Id("boxed").Dot("Kind").Call().Op("!=").Id("kind")).Block(
			jen.Return(jen.Qual(typesPkg, "Boxed").Call(jen.Lit(0)), jen.False()),
		),
		jen.Return(jen.Id("boxed"), jen.True()),
	)
}

func symbol(op instr.Opcode) string {
	return strings.ToUpper(strings.ReplaceAll(instr.TypeOf(op).Mnemonic, ".", "_"))
}
