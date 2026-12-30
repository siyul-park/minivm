package codegen

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/dave/jennifer/jen"
	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/transform"
)

// The register handler of a declared opcode reads its operands from the
// registers its node names, calls the operation and writes the results; what the
// node took is released after it. A register holds the boxed word of every value
// but an i64, which is raw; so a form differs from another only in where i64
// words are. An operand or a kind the form does not take leaves to stack code.

// form is one handler of a declared opcode: the kind the node works on, where
// its operands are, and whether it branches on its result.
type form struct {
	op     instr.Opcode
	kind   instr.Kind
	mode   string
	branch bool
}

// kinds are the representations a container operation is singled out for; any
// reads the operands as stack code does.
var kinds = []instr.Kind{instr.KindAny, instr.KindI1, instr.KindI8, instr.KindI32, instr.KindI64, instr.KindF32, instr.KindF64, instr.KindRef}

var kindNames = map[instr.Kind]string{
	instr.KindI1: "I1", instr.KindI8: "I8", instr.KindI32: "I32", instr.KindI64: "I64", instr.KindF32: "F32", instr.KindF64: "F64", instr.KindRef: "Ref",
}

// registerFile renders the register handlers of decls and the table of their
// forms.
func registerFile(decls declarations) []byte {
	file := newFile()

	table := jen.Dict{}
	var funcs []jen.Code
	for _, op := range slices.Sorted(maps.Keys(decls.values)) {
		for _, f := range forms(op, decls.values[op]) {
			name := f.name()
			funcs = append(funcs, f.handler(name, decls.values[op]))
			table[f.key()] = jen.Id(name)
		}
	}
	for op, name := range decls.register {
		table[form{op: op, kind: instr.KindAny, mode: "modeReg"}.key()] = jen.Id(name)
	}

	file.Comment("variant names a form of a value node: its opcode, where its operands are, the")
	file.Comment("kind it works on, and whether it branches on its result.")
	file.Type().Id("variant").Struct(
		jen.Id("code").Qual(instrPkg, "Opcode"),
		jen.Id("mode").Id("mode"),
		jen.Id("kind").Qual(typesPkg, "Kind"),
		jen.Id("branch").Bool(),
	)
	file.Comment("registerHandlers holds the handler of every form of the declared opcodes. init")
	file.Comment("fills it, as a handler that leaves register code reaches the compiler.")
	file.Var().Id("registerHandlers").Map(jen.Id("variant")).Id("handler")
	file.Func().Id("init").Params().Block(jen.Id("registerHandlers").Op("=").Map(jen.Id("variant")).Id("handler").Values(table))
	for _, fn := range funcs {
		file.Line()
		file.Add(fn)
	}
	return []byte(file.GoString())
}

func forms(op instr.Opcode, operations []operation) []form {
	row := instr.TypeOf(op)
	var out []form
	switch o := operations[0]; {
	case scalarOnly(operations) && !slices.Contains(row.Pop, instr.KindAny):
		modes := []string{"modeReg"}
		if len(row.Pop) == 2 && row.Pop[0].IsNumeric() && row.Pop[1].IsNumeric() {
			modes = append(modes, "modeRK")
			if _, ok := transform.Mirror(op); !ok {
				modes = append(modes, "modeKR")
			}
		}
		branches := []bool{false}
		// The pass branches on a numeric operation that yields an i1: a
		// comparison, or a bitwise operation on i1 operands.
		if !o.fails && len(o.results) == 1 && (o.results[0] == (goType{name: "bool"}) || bitwise(op)) && !slices.ContainsFunc(row.Pop, func(k instr.Kind) bool { return !k.IsNumeric() }) {
			branches = append(branches, true)
		}
		for _, mode := range modes {
			for _, branch := range branches {
				out = append(out, form{op: op, kind: instr.KindAny, mode: mode, branch: branch})
			}
		}
	case op == instr.STRUCT_GET || op == instr.STRUCT_SET:
		// The kind of a field is known by its index, which is a constant.
		out = append(out, form{op: op, kind: instr.KindAny, mode: "modeReg"})
		for _, k := range kinds[1:] {
			out = append(out, form{op: op, kind: k, mode: "modeRK"})
		}
	default:
		ks := kinds[:1]
		if slices.Contains(row.Push, instr.KindAny) || writes(op) {
			ks = kinds
		}
		for _, k := range ks {
			out = append(out, form{op: op, kind: k, mode: "modeReg"})
		}
	}
	return out
}

func (f form) key() jen.Code {
	values := jen.Dict{jen.Id("code"): jen.Qual(instrPkg, symbol(f.op))}
	if f.mode != "modeReg" {
		values[jen.Id("mode")] = jen.Id(f.mode)
	}
	kind := "KindAny"
	if f.kind != instr.KindAny {
		kind = "Kind" + kindNames[f.kind]
	}
	values[jen.Id("kind")] = jen.Qual(typesPkg, kind)
	if f.branch {
		values[jen.Id("branch")] = jen.True()
	}
	return jen.Values(values)
}

// handler renders the handler of f over the operations of its opcode.
func (f form) handler(name string, operations []operation) jen.Code {
	info := instr.TypeOf(f.op)
	pops := len(info.Pop)
	at := -1
	if len(operations) > 1 {
		at = switched(operations)
	}

	var body []jen.Code
	if pops > 0 || len(info.Push) > 0 {
		body = append(body, jen.Id("r").Op(":=").Id("i").Dot("regs"))
	}
	words := make([]jen.Code, pops)
	for j := range pops {
		words[j] = jen.Id(word(j))
		body = append(body, jen.Id(word(j)).Op(":=").Add(f.operand(j, pops)))
	}

	o := operations[0]
	if at >= 0 {
		body = append(body, jen.If(jen.Op("!").Id(word(at)).Dot("IsRef").Call()).Block(deopt()))
	}
	if o.immediate != nil {
		body = append(body, f.immediate(o)...)
	}
	if f.branch {
		taken := jen.Add(f.call(o, words, -1))
		if bitwise(f.op) {
			taken = taken.Dot("I32").Call().Op("!=").Lit(0)
		}
		return handlerFunc(name, append(body,
			jen.If(taken).Block(jen.Return(jen.Id("n").Dot("alt"))),
			jen.Return(jen.Id("n").Dot("next")),
		))
	}
	results := []string{"result", "flag"}[:len(info.Push)]
	if at < 0 {
		body = append(body, f.apply(o, words, -1, results, ":=")...)
	} else {
		for _, v := range results {
			body = append(body, jen.Var().Id(v).Qual(typesPkg, "Boxed"))
		}
		var cases []jen.Code
		for _, o := range operations {
			if !f.takes(o) {
				continue
			}
			cases = append(cases, jen.Case(o.operands[at].typ.code()).Block(f.apply(o, words, at, results, "=")...))
		}
		cases = append(cases, jen.Default().Block(deopt()))
		subject := jen.Id("obj").Op(":=").Id("i").Dot("heap").Dot("At").Call(jen.Id(word(at)).Dot("Ref").Call()).Assert(jen.Type())
		body = append(body, jen.Switch(subject).Block(cases...))
	}
	return handlerFunc(name, append(body, f.finish(results)...))
}

// apply evaluates o and boxes its results into the variables results.
func (f form) apply(o operation, words []jen.Code, dispatch int, results []string, assign string) []jen.Code {
	if f.field(o) {
		return f.access(words, results)
	}
	info := instr.TypeOf(f.op)
	var stmts, after []jen.Code
	if o.machine || f.allocates(o) || f.unboxes(o) || o.mutates() || dispatch < 0 && slices.ContainsFunc(o.operands, func(a input) bool { return a.typ.object() }) {
		stmts = append(stmts, jen.Id("i").Dot("record").Call(jen.Id("n")))
	}
	for j, a := range o.operands {
		if a.typ.word() && f.raw(j) {
			stmts = append(stmts, jen.Id("tmp").Op(":=").Id("i").Dot("boxI64").Call(jen.Int64().Call(words[j])))
			after = append(after, jen.Id("i").Dot("heap").Dot("Release").Call(jen.Id("tmp")))
		}
	}

	var names []jen.Code
	for n := range o.results {
		names = append(names, jen.Id([]string{"out", "ok"}[n]))
	}
	if o.fails {
		names = append(names, jen.Id("err"))
	}
	if len(names) == 0 {
		return append(stmts, append([]jen.Code{f.call(o, words, dispatch)}, after...)...)
	}
	stmts = append(stmts, jen.List(names...).Op(":=").Add(f.call(o, words, dispatch)))
	stmts = append(stmts, after...)
	if o.fails {
		stmts = append(stmts, jen.If(jen.Id("err").Op("!=").Nil()).Block(jen.Id("i").Dot("trap").Call(jen.Id("n"), jen.Id("err"))))
	}

	for n, t := range o.results {
		x := jen.Id([]string{"out", "ok"}[n])
		want := info.Push[n]
		if want == instr.KindAny {
			want = f.kind
		}
		target := jen.Id(results[n]).Op(assign)
		switch {
		case t.word() && want != instr.KindAny && want != instr.KindRef && info.Push[n] == instr.KindAny:
			skip := []jen.Code{jen.Id("n")}
			for m := range o.results {
				skip = append(skip, resultWord(o, m))
			}
			stmts = append(stmts,
				jen.List(jen.Id("v"), jen.Id("fits")).Op(":=").Id("i").Dot("raw").Call(x, jen.Qual(typesPkg, "Kind"+kindNames[want])),
				jen.If(jen.Op("!").Id("fits")).Block(jen.Return(jen.Id("i").Dot("skip").Call(skip...))),
			)
			if want == instr.KindI64 {
				stmts = append(stmts, jen.Id("i").Dot("heap").Dot("Release").Call(x))
			}
			stmts = append(stmts, target.Id("v"))
		case t.word() && want == instr.KindI64:
			stmts = append(stmts,
				jen.List(jen.Id("v"), jen.Id("_")).Op(":=").Id("i").Dot("raw").Call(x, jen.Qual(typesPkg, "KindI64")),
				jen.Id("i").Dot("heap").Dot("Release").Call(x),
				target.Id("v"),
			)
		case t.scalar() && want == instr.KindI64:
			stmts = append(stmts, target.Qual(typesPkg, "Boxed").Call(x))
		default:
			stmts = append(stmts, target.Add(box(t, x)))
		}
	}
	return stmts
}

// operand reads the register word of operand j.
func (f form) operand(j, pops int) jen.Code {
	switch {
	case f.mode == "modeRK" && j == 1, f.mode == "modeKR" && j == 0:
		return jen.Qual(typesPkg, "Boxed").Call(jen.Id("n").Dot("k"))
	case pops > 3:
		return jen.Id("r").Dot("get").Call(jen.Id("n").Dot("a").Op("+").Lit(j))
	default:
		return jen.Id("r").Dot("get").Call(jen.Id("n").Dot([]string{"a", "b", "c"}[j]))
	}
}

// takes reports that o reads the value operand of f in its representation,
// and yields what f's kind states.
func (f form) takes(o operation) bool {
	if f.kind == instr.KindAny {
		return true
	}
	// Boxed elements are of the kind any or a reference.
	if o.operands[0].typ.name == "Array" && f.kind != instr.KindRef {
		return false
	}
	for j, a := range o.operands {
		if f.pop(j) == instr.KindAny && writes(f.op) && a.typ.scalar() && scalarKinds[a.typ.name] != f.kind {
			return false
		}
	}
	info := instr.TypeOf(f.op)
	for n, t := range o.results {
		if info.Push[n] == instr.KindAny && !t.word() && (!t.scalar() || scalarKinds[t.name] != f.kind) {
			return false
		}
	}
	return true
}

// allocates reports that a result or an operand of o is boxed in a heap cell.
func (f form) allocates(o operation) bool {
	info := instr.TypeOf(f.op)
	for n, t := range o.results {
		switch {
		case t.object():
			return true
		case t.scalar() && info.Push[n] == instr.KindAny && f.kind == instr.KindAny && scalarKinds[t.name] == instr.KindI64:
			return true
		}
	}
	for j, a := range o.operands {
		if a.typ.word() && f.raw(j) {
			return true
		}
	}
	return false
}

// unboxes reports that an operand of o is an i64 read out of a boxed word, which
// traps on a reference to anything but a cell.
func (f form) unboxes(o operation) bool {
	for j, a := range o.operands {
		if a.typ.scalar() && scalarKinds[a.typ.name] == instr.KindI64 && !f.raw(j) {
			return true
		}
	}
	return false
}

// mutates reports an operation that writes a container, which releases what it
// replaces or removes and so may run a Close.
func (o operation) mutates() bool {
	return len(o.results) == 0 && slices.ContainsFunc(o.operands, func(a input) bool {
		return a.typ.pointer && (a.typ.name == "Array" || a.typ.name == "Struct" || a.typ.name == "Map")
	})
}

// field reports that o reads or writes a field of a struct whose kind f states:
// the word of the field and of the register then differ only in the tag.
func (f form) field(o operation) bool {
	return f.mode == "modeRK" && !scalarOnly([]operation{o}) && o.operands[0].typ.name == "Struct" && (f.kind != instr.KindRef || f.op == instr.STRUCT_GET)
}

// scalarOnly reports an operation on scalar words alone: it takes no
// Interpreter, no type and no object, so it has a form per place of its
// operands.
func scalarOnly(operations []operation) bool {
	o := operations[0]
	if len(operations) != 1 || o.machine || o.immediate != nil {
		return false
	}
	for _, a := range o.operands {
		if !a.typ.word() && !a.typ.scalar() {
			return false
		}
	}
	for _, t := range o.results {
		if !t.scalar() && !t.word() {
			return false
		}
	}
	return true
}

// access moves a word between a register and a field; a struct without such a
// field leaves to stack code.
func (f form) access(words []jen.Code, results []string) []jen.Code {
	kind := jen.Qual(typesPkg, "Kind"+kindNames[f.kind])
	at := jen.Int().Call(jen.Add(words[1]).Dot("I32").Call())
	if f.op == instr.STRUCT_SET {
		x := jen.Add(words[2])
		w := map[instr.Kind]jen.Code{
			instr.KindI1:  jen.Uint64().Call(jen.Qual(typesPkg, "BoxI1").Call(x.Clone().Dot("Bool").Call())).Op("&").Lit(1),
			instr.KindI8:  jen.Uint32().Call(jen.Int32().Call(x.Clone().Dot("I8").Call())),
			instr.KindI32: jen.Uint32().Call(x.Clone()),
			instr.KindI64: x.Clone(),
			instr.KindF32: jen.Uint32().Call(x.Clone()),
			instr.KindF64: x.Clone(),
		}[f.kind]
		return []jen.Code{jen.If(jen.Op("!").Id("obj").Dot("SetWord").Call(at, kind, jen.Uint64().Call(w))).Block(deopt())}
	}
	out := []jen.Code{
		jen.List(jen.Id("w"), jen.Id("ok")).Op(":=").Id("obj").Dot("Word").Call(at, kind),
		jen.If(jen.Op("!").Id("ok")).Block(deopt()),
	}
	switch f.kind {
	case instr.KindI64:
		return append(out, jen.Id(results[0]).Op("=").Qual(typesPkg, "Boxed").Call(jen.Id("w")))
	case instr.KindRef:
		return append(out, jen.Id(results[0]).Op("=").Qual(typesPkg, "Boxed").Call(jen.Id("w")), jen.Id("i").Dot("heap").Dot("Retain").Call(jen.Id(results[0])))
	default:
		return append(out, jen.Id(results[0]).Op("=").Add(boxField(f.kind, jen.Id("w"))))
	}
}

// call is the call of o over words, the operand at dispatch being the switched
// object.
func (f form) call(o operation, words []jen.Code, dispatch int) *jen.Statement {
	var params []jen.Code
	if o.machine {
		params = append(params, jen.Id("i"))
	}
	if o.immediate != nil {
		params = append(params, jen.Id("typ"))
	}
	for j, a := range o.operands {
		switch {
		case j == dispatch:
			params = append(params, jen.Id("obj"))
		case a.typ.word() && f.raw(j):
			params = append(params, jen.Id("tmp"))
		case a.typ.scalar() && f.raw(j) && a.typ.name == "int64":
			params = append(params, jen.Int64().Call(words[j]))
		case a.typ.scalar() && f.raw(j):
			params = append(params, jen.Uint64().Call(words[j]))
		default:
			params = append(params, read(a.typ, words[j]))
		}
	}
	return jen.Id(o.name).Call(params...)
}

// word is the variable of the register word of operand j.
func word(j int) string {
	return []string{"x0", "x1", "x2", "x3", "x4"}[j]
}

// immediate resolves the type operand of o, which a wrong kind of type leaves
// to stack code.
func (f form) immediate(o operation) []jen.Code {
	if o.immediate.name == "Type" {
		return []jen.Code{jen.Id("typ").Op(":=").Id("n").Dot("link").Dot("typ")}
	}
	return []jen.Code{
		jen.List(jen.Id("typ"), jen.Id("ok")).Op(":=").Id("n").Dot("link").Dot("typ").Assert(o.immediate.code()),
		jen.If(jen.Op("!").Id("ok")).Block(deopt()),
	}
}

// raw reports that operand j is a raw i64 word.
func (f form) raw(j int) bool {
	return f.pop(j) == instr.KindI64 || f.pop(j) == instr.KindAny && f.kind == instr.KindI64 && writes(f.op)
}

// writes reports an operation whose value operand is in the representation of
// its form, as the stack-code compiler places it.
func writes(op instr.Opcode) bool {
	return op == instr.ARRAY_SET || op == instr.ARRAY_FILL || op == instr.STRUCT_SET
}

// resultWord is the boxed word of result n of o as the operation gave it.
func resultWord(o operation, n int) jen.Code {
	x := jen.Id([]string{"out", "ok"}[n])
	return box(o.results[n], x)
}

// finish writes the results and goes on.
func (f form) finish(results []string) []jen.Code {
	var out []jen.Code
	for n, v := range results {
		dst := jen.Id("n").Dot("dst")
		if n > 0 {
			dst.Op("+").Lit(n)
		}
		out = append(out, jen.Id("r").Dot("set").Call(dst, jen.Id(v)))
	}
	return append(out, jen.Return(jen.Id("n").Dot("next")))
}

// pop is the stack kind of operand j.
func (f form) pop(j int) instr.Kind {
	pop := instr.TypeOf(f.op).Pop
	return pop[len(pop)-1-j]
}

func deopt() jen.Code {
	return jen.Return(jen.Id("i").Dot("deopt").Call(jen.Id("n")))
}

func handlerFunc(name string, body []jen.Code) jen.Code {
	return jen.Func().Id(name).Params(
		jen.Id("n").Op("*").Id("node"),
		jen.Id("i").Op("*").Id("Interpreter"),
	).Op("*").Id("node").Block(body...)
}

func (f form) name() string {
	var b strings.Builder
	b.WriteString("reg")
	for _, part := range strings.FieldsFunc(instr.TypeOf(f.op).Mnemonic, func(r rune) bool { return r == '.' || r == '_' }) {
		b.WriteString(strings.ToUpper(part[:1]) + part[1:])
	}
	b.WriteString(kindNames[f.kind])
	if f.mode != "modeReg" {
		b.WriteString(strings.TrimPrefix(f.mode, "mode"))
	}
	if f.branch {
		b.WriteString("Br")
	}
	return b.String()
}

// bitwise reports an i32 operation that yields an i1 on i1 operands.
func bitwise(op instr.Opcode) bool {
	return op == instr.I32_AND || op == instr.I32_OR || op == instr.I32_XOR
}

// boxField is the boxed word of the field data of a struct.
func boxField(kind instr.Kind, data jen.Code) jen.Code {
	switch kind {
	case instr.KindI1:
		return jen.Qual(typesPkg, "BoxI1").Call(jen.Add(data).Op("!=").Lit(0))
	case instr.KindI8:
		return jen.Qual(typesPkg, "BoxI8").Call(jen.Int8().Call(jen.Uint32().Call(data)))
	case instr.KindI32:
		return jen.Qual(typesPkg, "BoxI32").Call(jen.Int32().Call(jen.Uint32().Call(data)))
	case instr.KindF32:
		return jen.Qual(typesPkg, "BoxF32").Call(jen.Qual("math", "Float32frombits").Call(jen.Uint32().Call(data)))
	case instr.KindF64:
		return jen.Qual(typesPkg, "BoxF64").Call(jen.Qual("math", "Float64frombits").Call(data))
	default:
		panic(fmt.Sprintf("unsupported struct field kind %s", kind))
	}
}
