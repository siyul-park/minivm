package codegen

import (
	"github.com/dave/jennifer/jen"
)

func mapNew() jen.Code {
	return assertType("MapType",
		jen.Return(closure(underflow(1),
			jen.Id("size").Op(":=").Id("int").Call(top(1).Dot("I32").Call()),
			negative(jen.Id("size")),
			jen.If(jen.Id("i").Dot("sp").Op("<").Id("size").Op("*").Lit(2).Op("+").Lit(1)).Block(jen.Panic(jen.Id("ErrStackUnderflow"))),
			jen.Id("m").Op(":=").Qual(typesPkg, "NewMap").Call(jen.Op("&").Id("i").Dot("heap"), jen.Id("typ"), jen.Id("size")),
			jen.Id("args").Op(":=").Id("i").Dot("stack").Index(jen.Id("i").Dot("sp").Op("-").Lit(1).Op("-").Id("size").Op("*").Lit(2).Op(":").Id("i").Dot("sp").Op("-").Lit(1)),
			jen.For(jen.Id("j").Op(":=").Lit(0), jen.Id("j").Op("<").Id("size"), jen.Id("j").Op("++")).Block(
				jen.If(jen.Op("!").Id("m").Dot("Accepts").Call(jen.Id("args").Index(jen.Id("j").Op("*").Lit(2)))).Block(jen.Panic(jen.Id("ErrTypeMismatch"))),
			),
			jen.For(jen.Id("j").Op(":=").Lit(0), jen.Id("j").Op("<").Id("size"), jen.Id("j").Op("++")).Block(
				jen.Id("m").Dot("Store").Call(jen.Id("args").Index(jen.Id("j").Op("*").Lit(2)), jen.Id("args").Index(jen.Id("j").Op("*").Lit(2).Op("+").Lit(1))),
			),
			jen.Id("addr").Op(":=").Id("i").Dot("heap").Dot("Add").Call(jen.Id("m")),
			jen.Id("i").Dot("yield").Call(jen.Id("size").Op("*").Lit(2).Op("+").Lit(1), jen.Id("addr")),
			jen.Id("i").Dot("fr").Dot("ip").Op("+=").Lit(3),
		)),
	)
}
