package types

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/siyul-park/minivm/instr"
)

// ParseFunction parses lines from Function.String() output:
//
//	line 0:       FunctionType string ("func(params) returns")
//	lines 1..j:   optional `name "<quoted>"`, `capture <type>`, and `position ip=N source=M` lines
//	lines j+1..k-1: local type strings (one per line)
//	lines k..:    disassembly lines ("0000:\t…")
func ParseFunction(lines []string) (*Function, error) {
	if len(lines) == 0 {
		return nil, fmt.Errorf("empty function definition")
	}

	typ, err := Parse(lines[0])
	if err != nil {
		return nil, fmt.Errorf("function type: %w", err)
	}
	ft, ok := typ.(*FunctionType)
	if !ok {
		return nil, fmt.Errorf("expected func type, got %q", lines[0])
	}

	headEnd := 1
	var name string
	var captures []Type
	var positions []instr.Position
	for headEnd < len(lines) {
		line := strings.TrimSpace(lines[headEnd])
		if rest, ok := strings.CutPrefix(line, "name "); ok {
			name, err = strconv.Unquote(strings.TrimSpace(rest))
			if err != nil {
				return nil, fmt.Errorf("function name: %w", err)
			}
		} else if rest, ok := strings.CutPrefix(line, "capture "); ok {
			t, err := Parse(strings.TrimSpace(rest))
			if err != nil {
				return nil, fmt.Errorf("capture type: %w", err)
			}
			captures = append(captures, t)
		} else if rest, ok := strings.CutPrefix(line, "position "); ok {
			p, err := instr.ParsePosition(rest)
			if err != nil {
				return nil, fmt.Errorf("function position: %w", err)
			}
			positions = append(positions, p)
		} else {
			break
		}
		headEnd++
	}

	localsEnd := headEnd
	for localsEnd < len(lines) {
		line := strings.TrimSpace(lines[localsEnd])
		if isFormatLine(line) || isInstrLine(line) {
			break
		}
		localsEnd++
	}

	var locals []Type
	for _, l := range lines[headEnd:localsEnd] {
		t, err := Parse(strings.TrimSpace(l))
		if err != nil {
			return nil, fmt.Errorf("local type: %w", err)
		}
		locals = append(locals, t)
	}

	codeInstrs, err := instr.ParseAll(strings.NewReader(strings.Join(lines[localsEnd:], "\n")))
	if err != nil {
		return nil, fmt.Errorf("function code: %w", err)
	}

	fn := NewFunction(ft, locals, codeInstrs)
	fn.Captures = captures
	fn.Positions = positions
	fn.Name = name
	return fn, nil
}

// Parse parses a type string produced by Type.String().
// Supported: "i32", "i64", "f32", "f64", "any", "[]<elem>",
// "iterator[elem]", "cont[func]", "map[key]elem", "func(params) returns", "struct {fields}".
func Parse(s string) (Type, error) {
	s = strings.TrimSpace(s)
	switch s {
	case "i1":
		return TypeI1(), nil
	case "i8":
		return TypeI8(), nil
	case "i32":
		return TypeI32(), nil
	case "i64":
		return TypeI64(), nil
	case "f32":
		return TypeF32(), nil
	case "f64":
		return TypeF64(), nil
	case "any":
		return TypeAny(), nil
	case "string":
		return TypeString(), nil
	case "error":
		return TypeError(), nil
	}
	if strings.HasPrefix(s, "[]") {
		elem, err := Parse(s[2:])
		if err != nil {
			return nil, err
		}
		return NewArrayType(elem), nil
	}
	if strings.HasPrefix(s, "iterator[") {
		return parseIteratorType(s)
	}
	if strings.HasPrefix(s, "cont[") {
		return parseContinuationType(s)
	}
	if strings.HasPrefix(s, "map[") {
		return parseMapType(s)
	}
	if strings.HasPrefix(s, "func(") {
		return parseFunctionType(s)
	}
	if strings.HasPrefix(s, "struct {") {
		return parseStructType(s)
	}
	return nil, fmt.Errorf("unknown type: %q", s)
}

func parseIteratorType(s string) (*IteratorType, error) {
	if !strings.HasSuffix(s, "]") || len(s) == len("iterator[]") {
		return nil, fmt.Errorf("invalid iterator type: %q", s)
	}
	elem, err := Parse(s[len("iterator[") : len(s)-1])
	if err != nil {
		return nil, fmt.Errorf("iterator elem type: %w", err)
	}
	return NewIteratorType(elem), nil
}

func parseContinuationType(s string) (*ContinuationType, error) {
	if !strings.HasSuffix(s, "]") || len(s) == len("cont[]") {
		return nil, fmt.Errorf("invalid continuation type: %q", s)
	}
	fn, err := Parse(s[len("cont[") : len(s)-1])
	if err != nil {
		return nil, fmt.Errorf("continuation func type: %w", err)
	}
	ft, ok := fn.(*FunctionType)
	if !ok {
		return nil, fmt.Errorf("continuation requires a func type: %q", s)
	}
	return NewContinuationType(ft), nil
}

func parseMapType(s string) (*MapType, error) {
	end := -1
	depth := 0
	for i := len("map["); i < len(s); i++ {
		switch s[i] {
		case '[':
			depth++
		case ']':
			if depth == 0 {
				end = i
				i = len(s)
			} else {
				depth--
			}
		}
	}
	if end < 0 || end == len("map[") || end == len(s)-1 {
		return nil, fmt.Errorf("invalid map type: %q", s)
	}
	key, err := Parse(s[len("map["):end])
	if err != nil {
		return nil, fmt.Errorf("map key type: %w", err)
	}
	elem, err := Parse(s[end+1:])
	if err != nil {
		return nil, fmt.Errorf("map elem type: %w", err)
	}
	return NewMapType(key, elem), nil
}

func parseFunctionType(s string) (*FunctionType, error) {

	rest := s[5:]

	depth := 1
	end := -1
	for i, c := range rest {
		switch c {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				end = i
			}
		}
		if end >= 0 {
			break
		}
	}
	if end < 0 {
		return nil, fmt.Errorf("missing ) in func type: %q", s)
	}
	paramStr := rest[:end]
	suffix := strings.TrimSpace(rest[end+1:])

	var params, returns []Type
	var err error
	if paramStr != "" {
		if params, err = parseTypeList(paramStr, "param"); err != nil {
			return nil, err
		}
	}

	switch {
	case suffix == "":
	case strings.HasPrefix(suffix, "("):
		inner := suffix[1:]
		if idx := strings.LastIndex(inner, ")"); idx >= 0 {
			inner = inner[:idx]
		}
		if returns, err = parseTypeList(inner, "return"); err != nil {
			return nil, err
		}
	default:
		t, err := Parse(suffix)
		if err != nil {
			return nil, fmt.Errorf("return type: %w", err)
		}
		returns = []Type{t}
	}

	return &FunctionType{Params: params, Returns: returns}, nil
}

// parseTypeList parses comma-separated types; role names them in errors.
func parseTypeList(list, role string) ([]Type, error) {
	var out []Type
	for _, item := range strings.Split(list, ",") {
		t, err := Parse(strings.TrimSpace(item))
		if err != nil {
			return nil, fmt.Errorf("%s type: %w", role, err)
		}
		out = append(out, t)
	}
	return out, nil
}

func parseStructType(s string) (*StructType, error) {

	inner := strings.TrimPrefix(s, "struct {")
	inner = strings.TrimSuffix(inner, "}")
	if strings.TrimSpace(inner) == "" {
		return NewStructType(), nil
	}
	var fields []StructField
	for _, f := range splitStructFields(inner) {
		name, typeStr := splitStructFieldName(strings.TrimSpace(f))
		t, err := Parse(typeStr)
		if err != nil {
			return nil, fmt.Errorf("struct field type: %w", err)
		}
		var opts []func(*StructField)
		if name != "" {
			opts = append(opts, FieldWithName(name))
		}
		fields = append(fields, NewStructField(t, opts...))
	}
	return NewStructType(fields...), nil
}

// splitStructFieldName splits a struct field entry produced by
// StructType.String() into its optional name and type string. A named field
// is rendered as "name: type"; ":" never otherwise appears in a type string,
// so its presence after a leading identifier unambiguously marks a name.
func splitStructFieldName(f string) (name, typeStr string) {
	idx := strings.Index(f, ": ")
	if idx < 0 || !isStructFieldName(f[:idx]) {
		return "", f
	}
	return f[:idx], f[idx+2:]
}

// isStructFieldName reports whether s is a valid identifier: a non-empty
// run of letters, digits, or underscores that does not start with a digit.
func isStructFieldName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		switch {
		case r == '_' || unicode.IsLetter(r):
		case unicode.IsDigit(r) && i > 0:
		default:
			return false
		}
	}
	return true
}

// isInstrLine reports whether s looks like a plain instruction line without an
// offset prefix. A non-empty line that cannot be parsed as a type declaration
// is treated as an instruction.
func isInstrLine(s string) bool {
	if s == "" {
		return false
	}
	_, err := Parse(s)
	return err != nil
}

// isFormatLine reports whether s looks like a Format output line ("NNNx:\t…").
func isFormatLine(s string) bool {
	if len(s) < 5 || s[4] != ':' {
		return false
	}
	for _, c := range s[:4] {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// splitStructFields splits a struct body on its top-level ";" separators. A
// nested struct type carries its own separators, so a plain strings.Split
// would cut "struct {a: struct {x: i32; y: i32}; b: i32}" in the middle of the
// inner type.
func splitStructFields(inner string) []string {
	var fields []string
	depth, start := 0, 0
	for i, r := range inner {
		switch r {
		case '{':
			depth++
		case '}':
			depth--
		case ';':
			if depth == 0 {
				fields = append(fields, inner[start:i])
				start = i + 1
			}
		}
	}
	return append(fields, inner[start:])
}
