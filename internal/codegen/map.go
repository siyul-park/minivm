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
			jen.Id("base").Op(":=").Id("i").Dot("sp").Op("-").Lit(1).Op("-").Id("size").Op("*").Lit(2),
			jen.For(jen.Id("j").Op(":=").Lit(0), jen.Id("j").Op("<").Id("size"), jen.Id("j").Op("++")).Block(
				jen.If(jen.Op("!").Id("m").Dot("Accepts").Call(jen.Id("i").Dot("stack").Index(jen.Id("base").Op("+").Id("j").Op("*").Lit(2)))).Block(jen.Panic(jen.Id("ErrTypeMismatch"))),
			),
			// The map takes its place on the stack first, in the size slot, and each Store
			// overwrites the two slots it consumed, so a trap unwinds every reference once.
			jen.Id("addr").Op(":=").Id("i").Dot("heap").Dot("Add").Call(jen.Id("m")),
			top(1).Op("=").Qual(typesPkg, "BoxRef").Call(jen.Id("addr")),
			jen.For(jen.Id("j").Op(":=").Lit(0), jen.Id("j").Op("<").Id("size"), jen.Id("j").Op("++")).Block(
				jen.Id("m").Dot("Store").Call(
					jen.Id("i").Dot("stack").Index(jen.Id("base").Op("+").Id("j").Op("*").Lit(2)),
					jen.Id("i").Dot("stack").Index(jen.Id("base").Op("+").Id("j").Op("*").Lit(2).Op("+").Lit(1)),
				),
				jen.Id("i").Dot("stack").Index(jen.Id("base").Op("+").Id("j").Op("*").Lit(2)).Op("=").Qual(typesPkg, "BoxI32").Call(jen.Lit(0)),
				jen.Id("i").Dot("stack").Index(jen.Id("base").Op("+").Id("j").Op("*").Lit(2).Op("+").Lit(1)).Op("=").Qual(typesPkg, "BoxI32").Call(jen.Lit(0)),
			),
			jen.Id("i").Dot("sp").Op("=").Id("base").Op("+").Lit(1),
			jen.Id("i").Dot("stack").Index(jen.Id("base")).Op("=").Qual(typesPkg, "BoxRef").Call(jen.Id("addr")),
			jen.Id("i").Dot("fr").Dot("ip").Op("+=").Lit(3),
		)),
	)
}
