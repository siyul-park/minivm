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
)

// operation is one function of interp/ops.go: what an opcode computes for one
// representation of its operands. Its operands are listed lowest on the stack
// first. Nothing in it says where the operands are.
type operation struct {
	name      string
	machine   bool // takes the Interpreter first
	immediate *goType
	operands  []input
	results   []goType // without the trailing error
	fails     bool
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

// declarations maps an opcode to the operations declared for it, in source order.
type declarations map[instr.Opcode][]operation

// directive marks an operation's opcode. It has no space, so gofmt keeps it.
const directive = "//op:"

// scalarKinds are the stack kinds a Go scalar reads or writes.
var scalarKinds = map[string]instr.Kind{
	"bool": instr.KindI1, "int8": instr.KindI8, "int32": instr.KindI32, "uint32": instr.KindI32,
	"int64": instr.KindI64, "uint64": instr.KindI64, "float32": instr.KindF32, "float64": instr.KindF64,
}

// reserved are the names a handler declares beside an operation's operands.
var reserved = []string{"c", "i", "typ", "err", "out", "result", "flag", "obj", "ok"}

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

// declare reads the operations of src and checks each against the metadata of
// its opcode.
func declare(src []byte) (declarations, error) {
	file, err := parser.ParseFile(token.NewFileSet(), "ops.go", src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse operations: %w", err)
	}
	opcodes := map[string]instr.Opcode{}
	for n := range 256 {
		if op := instr.Opcode(n); instr.Valid(op) {
			opcodes[instr.TypeOf(op).Mnemonic] = op
		}
	}

	decls := declarations{}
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
				return nil, fmt.Errorf("%s: unknown opcode %s", fn.Name.Name, mnemonic)
			}
			operations, err := instantiate(fn, op)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", fn.Name.Name, err)
			}
			for _, o := range operations {
				if err := o.check(op); err != nil {
					return nil, fmt.Errorf("%s: %w", fn.Name.Name, err)
				}
				decls[op] = append(decls[op], o)
			}
		}
	}
	for op, operations := range decls {
		if err := distinct(operations); err != nil {
			return nil, fmt.Errorf("%s: %w", instr.TypeOf(op).Mnemonic, err)
		}
	}
	return decls, nil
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
	for _, e := range typedElems {
		o, err := signature(fn, op, name, e.typ.Elem().Name())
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
		return kind == instr.KindAny || scalarKinds[t.name].Repr() == kind.Repr()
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
	_, ok := scalarKinds[t.name]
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
