package codegen

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"

	"github.com/dave/jennifer/jen"
	"github.com/siyul-park/minivm/instr"
	"golang.org/x/tools/imports"
)

// File is one generated source file. Path is relative to the repository root,
// and Data is the caller's to write or compare; Generate retains neither.
type File struct {
	Path string
	Data []byte
}

// Every opcode is declared once: a handwritten function of interp marked
// //op:<mnemonic>. Its signature says what is generated from it:
//
//   - value: a function over the operands, lowest on the stack first, such as
//     func i32Add(x, y int32) int32. It takes the Interpreter and the type its
//     operand names first where it needs them, and may return an error last.
//     Both tiers get a handler, one per representation of the operands.
//   - stack: func(c *stackCompiler) func(*Interpreter), which decodes the immediates
//     of the instruction and returns its handler in stack code. It is put into
//     the table as it is.
//   - register: func(n *node, i *Interpreter) *node, the handler of the opcode
//     in register code, for one declared as a stack handler too. It is put into
//     the table as it is.
//
// An opcode has a stack declaration or value ones, never both.

// scalar is how a Go scalar maps to a stack word.
type scalar struct {
	kind instr.Kind
	// load reads the value from a word and store boxes one: a method of
	// types.Boxed and a constructor of types, or for an i64, whose word may
	// name a heap cell, methods of the Interpreter.
	load, store string
	// signed is the type an unsigned scalar is boxed as, empty otherwise.
	signed string
}

// declarations are the declarations of each opcode: the value operations in
// source order, the stack handler and the register handler.
type declarations struct {
	values   map[instr.Opcode][]operation
	stack    map[instr.Opcode]string
	register map[instr.Opcode]string
}

// operation is a value declaration: what an opcode computes for one
// representation of its operands. Its operands are listed lowest on the stack
// first. Nothing in it says where the operands are.
type operation struct {
	name      string
	machine   bool // takes the Interpreter first
	immediate *goType
	operands  []input
	results   []goType // without the trailing error
	fails     bool
	// replaces says that the one result, of an opcode that pushes none, is the
	// object its first operand refers to from then on.
	replaces bool
}

type input struct {
	name string
	typ  goType
}

// goType is a parameter or result type of an operation: a scalar such as int32,
// the word types.Boxed, or a heap object.
type goType struct {
	name    string
	elem    string // the element of a types.TypedArray
	typed   bool   // qualified by package types
	pointer bool
}

// directive marks an operation's opcode. It has no space, so gofmt keeps it.
const directive = "//op:"

// typesPkg and instrPkg are the import paths generated code qualifies with.
const (
	typesPkg = "github.com/siyul-park/minivm/types"
	instrPkg = "github.com/siyul-park/minivm/instr"
)

// typedElems are the element types of types.TypedArray, in dispatch order.
var typedElems = []string{"bool", "int8", "int32", "int64", "float32", "float64"}

// scalars are the Go scalars a handler reads from a stack word and boxes back.
var scalars = map[string]scalar{
	"bool":    {kind: instr.KindI1, load: "Bool", store: "BoxI1"},
	"int8":    {kind: instr.KindI8, load: "I8", store: "BoxI8"},
	"int32":   {kind: instr.KindI32, load: "I32", store: "BoxI32"},
	"uint32":  {kind: instr.KindI32, load: "I32", store: "BoxI32", signed: "int32"},
	"int64":   {kind: instr.KindI64, load: "borrowI64", store: "boxI64"},
	"uint64":  {kind: instr.KindI64, load: "borrowI64", store: "boxI64", signed: "int64"},
	"float32": {kind: instr.KindF32, load: "F32", store: "BoxF32"},
	"float64": {kind: instr.KindF64, load: "F64", store: "BoxF64"},
}

// reserved are the names a handler declares beside an operation's operands.
var reserved = []string{"c", "i", "typ", "err", "out", "result", "flag", "obj", "ok"}

// Generate reads the declarations of source, the text of interp/ops.go, and
// renders every generated file.
func Generate(source []byte) ([]File, error) {
	decls, err := declare(source)
	if err != nil {
		return nil, err
	}
	stack, err := imports.Process("", stackFile(decls), nil)
	if err != nil {
		return nil, err
	}
	registers, err := imports.Process("", registerFile(decls), nil)
	if err != nil {
		return nil, err
	}
	return []File{{Path: "interp/stack_ops.go", Data: stack}, {Path: "interp/register_ops.go", Data: registers}}, nil
}

func (t goType) String() string {
	name := t.name
	if t.typed {
		name = "types." + name
	}
	if t.elem != "" {
		name += "[" + t.elem + "]"
	}
	if t.pointer {
		return "*" + name
	}
	return name
}

// declare reads the declarations of source and checks each against the
// metadata of its opcode, then that every opcode has one.
func declare(source []byte) (declarations, error) {
	opcodes := map[string]instr.Opcode{}
	for n := range 256 {
		if op := instr.Opcode(n); instr.Valid(op) {
			opcodes[instr.TypeOf(op).Mnemonic] = op
		}
	}

	decls := declarations{values: map[instr.Opcode][]operation{}, stack: map[instr.Opcode]string{}, register: map[instr.Opcode]string{}}
	file, err := parser.ParseFile(token.NewFileSet(), "interp/ops.go", source, parser.ParseComments)
	if err != nil {
		return declarations{}, fmt.Errorf("parse declarations: %w", err)
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Doc == nil {
			continue
		}
		for _, comment := range fn.Doc.List {
			mnemonic, ok := strings.CutPrefix(comment.Text, directive)
			if !ok {
				continue
			}
			op, ok := opcodes[mnemonic]
			if !ok {
				return declarations{}, fmt.Errorf("%s: unknown opcode %s", fn.Name.Name, mnemonic)
			}
			if err := decls.add(fn, op); err != nil {
				return declarations{}, fmt.Errorf("%s: %w", fn.Name.Name, err)
			}
		}
	}
	return decls, decls.complete()
}

// add records fn as a declaration of op.
func (d declarations) add(fn *ast.FuncDecl, op instr.Opcode) error {
	handlers := map[string]map[instr.Opcode]string{"func(*stackCompiler)": d.stack, "func(*node, *Interpreter)": d.register}
	if table, ok := handlers[parameters(fn)]; ok {
		if other, ok := table[op]; ok {
			return fmt.Errorf("%s is declared by %s already", instr.TypeOf(op).Mnemonic, other)
		}
		table[op] = fn.Name.Name
		return nil
	}
	operations, err := instantiate(fn, op)
	if err != nil {
		return err
	}
	for _, o := range operations {
		if err := o.check(op); err != nil {
			return err
		}
		d.values[op] = append(d.values[op], o)
	}
	return nil
}

// complete checks that each opcode has one declaration, and that its value
// operations can be told apart.
func (d declarations) complete() error {
	for n := range 256 {
		if op := instr.Opcode(n); d.values[op] != nil {
			switch {
			case d.stack[op] != "":
				return fmt.Errorf("%s: declared over values and as a stack handler", instr.TypeOf(op).Mnemonic)
			case d.register[op] != "":
				return fmt.Errorf("%s: declared over values and as a register handler", instr.TypeOf(op).Mnemonic)
			}
			if err := distinct(d.values[op]); err != nil {
				return fmt.Errorf("%s: %w", instr.TypeOf(op).Mnemonic, err)
			}
		}
	}
	for n := range 256 {
		if op := instr.Opcode(n); instr.Valid(op) && d.values[op] == nil && d.stack[op] == "" {
			return fmt.Errorf("%s: no declaration", instr.TypeOf(op).Mnemonic)
		}
	}
	return nil
}

// parameters spells the parameter types of fn that name a handler's kind.
func parameters(fn *ast.FuncDecl) string {
	var names []string
	for _, field := range fn.Type.Params.List {
		if star, ok := field.Type.(*ast.StarExpr); ok {
			if ident, ok := star.X.(*ast.Ident); ok {
				for range max(1, len(field.Names)) {
					names = append(names, "*"+ident.Name)
				}
				continue
			}
		}
		return ""
	}
	return "func(" + strings.Join(names, ", ") + ")"
}

// instantiate reads the signature of fn. A function generic over types.Scalar
// is one operation per typed array element.
func instantiate(fn *ast.FuncDecl, op instr.Opcode) ([]operation, error) {
	if fn.Type.TypeParams == nil {
		o, err := signature(fn, op, "", "")
		return []operation{o}, err
	}
	params := fn.Type.TypeParams.List
	if len(params) != 1 || len(params[0].Names) != 1 {
		return nil, fmt.Errorf("takes one type parameter")
	}
	if constraint, err := parseType(params[0].Type, "", ""); err != nil || constraint != (goType{name: "Scalar", typed: true}) {
		return nil, fmt.Errorf("only types.Scalar can constrain an operation")
	}
	name := params[0].Names[0].Name
	var operations []operation
	for _, elem := range typedElems {
		o, err := signature(fn, op, name, elem)
		if err != nil {
			return nil, err
		}
		operations = append(operations, o)
	}
	return operations, nil
}

// signature reads fn with elem in place of the type parameter param.
func signature(fn *ast.FuncDecl, op instr.Opcode, param, elem string) (operation, error) {
	o := operation{name: fn.Name.Name}
	var operands []input
	for _, field := range fn.Type.Params.List {
		typ, err := parseType(field.Type, param, elem)
		if err != nil {
			return operation{}, err
		}
		for _, name := range field.Names {
			operands = append(operands, input{name: name.Name, typ: typ})
		}
	}
	if len(operands) > 0 && operands[0].typ == (goType{name: "Interpreter", pointer: true}) {
		o.machine, operands = true, operands[1:]
	}
	if slices.Contains(instr.TypeOf(op).Spaces, instr.SpaceType) {
		if len(operands) == 0 || !operands[0].typ.typed || !strings.HasSuffix(operands[0].typ.name, "Type") {
			return operation{}, fmt.Errorf("%s reads a type index and the function takes no type", instr.TypeOf(op).Mnemonic)
		}
		o.immediate, operands = &operands[0].typ, operands[1:]
	}
	for _, a := range operands {
		if slices.Contains(reserved, a.name) {
			return operation{}, fmt.Errorf("name %s is taken by the handler", a.name)
		}
	}
	o.operands = operands

	var results []goType
	if fn.Type.Results != nil {
		for _, field := range fn.Type.Results.List {
			typ, err := parseType(field.Type, param, elem)
			if err != nil {
				return operation{}, err
			}
			for range max(1, len(field.Names)) {
				results = append(results, typ)
			}
		}
	}
	if n := len(results); n > 0 && results[n-1] == (goType{name: "error"}) {
		o.fails, results = true, results[:n-1]
	}
	if len(instr.TypeOf(op).Push) == 0 && len(results) == 1 && len(operands) > 0 && results[0].object() && results[0] == operands[0].typ {
		if o.fails {
			return operation{}, fmt.Errorf("an operation that replaces its operand cannot fail")
		}
		o.replaces, results = true, nil
	}
	o.results = results
	return o, nil
}

func parseType(expr ast.Expr, param, elem string) (goType, error) {
	switch x := expr.(type) {
	case *ast.Ident:
		if x.Name == param {
			return goType{name: elem}, nil
		}
		return goType{name: x.Name}, nil
	case *ast.StarExpr:
		typ, err := parseType(x.X, param, elem)
		typ.pointer = true
		return typ, err
	case *ast.SelectorExpr:
		if pkg, ok := x.X.(*ast.Ident); ok && pkg.Name == "types" {
			return goType{name: x.Sel.Name, typed: true}, nil
		}
	case *ast.IndexExpr:
		typ, err := parseType(x.X, param, elem)
		if err != nil {
			return goType{}, err
		}
		index, err := parseType(x.Index, param, elem)
		typ.elem = index.name
		return typ, err
	}
	return goType{}, fmt.Errorf("unsupported type")
}

// check compares the signature with the stack effect of op.
func (o operation) check(op instr.Opcode) error {
	info := instr.TypeOf(op)
	if len(o.operands) != len(info.Pop) {
		return fmt.Errorf("takes %d operands, %s pops %d", len(o.operands), info.Mnemonic, len(info.Pop))
	}
	for n, a := range o.operands {
		if want := info.Pop[len(info.Pop)-1-n]; !a.typ.accepts(want) {
			return fmt.Errorf("operand %s is %s, %s pops %s", a.name, a.typ, info.Mnemonic, want)
		}
	}
	if len(o.results) != len(info.Push) {
		return fmt.Errorf("returns %d values, %s pushes %d", len(o.results), info.Mnemonic, len(info.Push))
	}
	for n, typ := range o.results {
		if want := info.Push[n]; !typ.accepts(want) {
			return fmt.Errorf("result is %s, %s pushes %s", typ, info.Mnemonic, want)
		}
	}
	return nil
}

// accepts reports whether a value of t reads or writes a stack word of kind.
func (t goType) accepts(kind instr.Kind) bool {
	switch {
	case t.word():
		return true
	case t.scalar():
		return kind == instr.KindAny || scalars[t.name].kind.Repr() == kind.Repr()
	default:
		return t != (goType{name: "string"}) && (kind == instr.KindAny || kind == instr.KindRef)
	}
}

// distinct reports whether an object operand tells the operations of one opcode
// apart, which the handler switches on.
func distinct(operations []operation) error {
	for n, o := range operations {
		for _, other := range operations[:n] {
			at := switched(operations)
			if at < 0 || o.operands[at].typ == other.operands[at].typ {
				return fmt.Errorf("no operand tells %s from %s", other.name, o.name)
			}
		}
	}
	return nil
}

// switched is the lowest operand whose object type differs between operations,
// or -1.
func switched(operations []operation) int {
	first := operations[0]
	for at, a := range first.operands {
		for _, o := range operations[1:] {
			if at < len(o.operands) && a.typ.object() && o.operands[at].typ.object() && o.operands[at].typ != a.typ {
				return at
			}
		}
	}
	return -1
}

// object reports whether t names a heap value an operand refers to.
func (t goType) object() bool {
	return !t.word() && !t.scalar() && (t.typed || t.pointer)
}

func (t goType) word() bool {
	return t == goType{name: "Boxed", typed: true}
}

func (t goType) scalar() bool {
	_, ok := scalars[t.name]
	return ok && !t.typed && !t.pointer
}

func (t goType) code() jen.Code {
	var code *jen.Statement
	if t.typed {
		code = jen.Qual(typesPkg, t.name)
	} else {
		code = jen.Id(t.name)
	}
	if t.elem != "" {
		code = code.Index(jen.Id(t.elem))
	}
	if t.pointer {
		return jen.Op("*").Add(code)
	}
	return code
}

// newFile is an empty generated file of interp.
func newFile() *jen.File {
	file := jen.NewFile("interp")
	file.HeaderComment("Code generated by internal/cmd/codegen; DO NOT EDIT.")
	file.ImportName(instrPkg, "instr")
	file.ImportName(typesPkg, "types")
	return file
}
