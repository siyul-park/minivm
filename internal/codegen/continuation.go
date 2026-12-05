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
		jen.Return(closure(jen.Id("i").Dot("suspend").Call(jen.Id("i").Dot("tags").Index(jen.Id("idx")), jen.Lit(3)))),
	)
}

// resume lowers RESUME and RESUME_THROW: the tag and offset lists become one
// clause at threading time, which the running continuation's prompt keeps.
func resume(throw bool) jen.Code {
	tagsAt := jen.Id("c").Dot("ip").Op("+").Lit(2)
	offsetsAt := jen.Id("c").Dot("ip").Op("+").Lit(3).Op("+").Id("tags").Op("*").Lit(2)
	return threaderFunc(
		jen.Id("tags").Op(":=").Int().Call(jen.Id("c").Dot("code").Index(jen.Id("c").Dot("ip").Op("+").Lit(1))),
		jen.Id("offsets").Op(":=").Int().Call(jen.Id("c").Dot("code").Index(jen.Id("c").Dot("ip").Op("+").Lit(2).Op("+").Id("tags").Op("*").Lit(2))),
		jen.Id("cl").Op(":=").Op("&").Id("clause").Values(jen.Dict{
			jen.Id("tags"):    jen.Make(jen.Index().Int(), jen.Id("tags")),
			jen.Id("offsets"): jen.Make(jen.Index().Int(), jen.Id("offsets")),
			jen.Id("width"):   jen.Lit(3).Op("+").Id("tags").Op("*").Lit(2).Op("+").Id("offsets").Op("*").Lit(2),
		}),
		jen.For(jen.Id("n").Op(":=").Range().Id("cl").Dot("tags")).Block(
			jen.Id("cl").Dot("tags").Index(jen.Id("n")).Op("=").Int().Call(jen.Qual(instrPkg, "ParseU16").Call(jen.Id("c").Dot("code"), tagsAt.Clone().Op("+").Id("n").Op("*").Lit(2))),
		),
		jen.For(jen.Id("n").Op(":=").Range().Id("cl").Dot("offsets")).Block(
			jen.Id("cl").Dot("offsets").Index(jen.Id("n")).Op("=").Qual(instrPkg, "ParseI16").Call(jen.Id("c").Dot("code"), offsetsAt.Clone().Op("+").Id("n").Op("*").Lit(2)),
		),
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
