package codegen

import (
	"github.com/dave/jennifer/jen"
)

func contNew() jen.Code {
	return handler(underflow(1),
		jen.Id("i").Dot("contNew").Call(),
		next(),
	)
}

// suspend lowers SUSPEND over the tag index its operand names.
func suspend() jen.Code {
	return threaderFunc(
		u16("idx", jen.Id("c").Dot("ip")),
		jen.Id("c").Dot("ip").Op("+=").Lit(3),
		jen.Return(closure(jen.Id("i").Dot("suspend").Call(jen.Id("i").Dot("tags").Index(jen.Id("idx")), jen.Lit(3), jen.False()))),
	)
}

// resume lowers RESUME and RESUME_THROW: the tag and offset lists become one
// clause at threading time, which the running continuation's prompt keeps.
func resume(throw bool) jen.Code {
	return threaderFunc(
		jen.Id("cl").Op(":=").Id("newClause").Call(jen.Id("c").Dot("code"), jen.Id("c").Dot("ip")),
		jen.Id("c").Dot("ip").Op("+=").Id("cl").Dot("width"),
		jen.Return(closure(jen.Id("i").Dot("resume").Call(jen.Id("cl"), jen.Lit(throw)))),
	)
}

// iter lowers MAP_ITER, ARRAY_ITER, and STRING_ITER to the walker of the
// family the opcode names over the tag index its operand names.
func iter() jen.Code {
	return threaderFunc(
		jen.Id("op").Op(":=").Qual(instrPkg, "Opcode").Call(jen.Id("c").Dot("code").Index(jen.Id("c").Dot("ip"))),
		u16("idx", jen.Id("c").Dot("ip")),
		jen.Id("c").Dot("ip").Op("+=").Lit(3),
		jen.Return(closure(
			jen.Id("i").Dot("iter").Call(jen.Id("op"), jen.Id("idx")),
			jen.Id("i").Dot("fr").Dot("ip").Op("+=").Lit(3),
		)),
	)
}
