package program

import (
	"bufio"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

// canon maps a type's String, which names its whole structure and every field
// name, to the one object that stands for it. Parse gives every type it reads a
// distinct pointer; the JIT guards struct.get on pointer identity against the
// declared type, so duplicate pointers defeat that guard even though the types
// are equal. canon never writes a type object it did not create: a type whose
// child changes is copied.
type canon map[string]types.Type

const maxParseLineBytes = 1 << 20 // 1 MiB

// Parse reads either supported program encoding from r and returns its Program.
func Parse(r io.Reader) (*Program, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}

	text := strings.TrimSpace(string(data))
	var parse func(string) (*Program, error)
	for line := range strings.Lines(text) {
		if line = strings.TrimSpace(uncomment(line)); line != "" {
			parse = legacy
			if strings.HasPrefix(line, ".") {
				parse = sections
			}
			break
		}
	}
	if parse == nil {
		return New(nil), nil
	}
	prog, err := parse(text)
	if err != nil {
		return nil, err
	}
	c := canon{}
	c.program(prog)
	for _, tag := range prog.Tags {
		tag.Type, _ = c.typ(tag.Type).(*types.FunctionType)
	}
	return prog, nil
}

// program canonicalizes the types of prog's pools and values, replacing
// pointers in prog and its values but never mutating a type. Tags are identity
// and are left to the caller.
func (c canon) program(prog *Program) {
	for i, t := range prog.Types {
		prog.Types[i] = c.typ(t)
	}
	for i, t := range prog.Locals {
		prog.Locals[i] = c.typ(t)
	}
	for i, t := range prog.Globals {
		prog.Globals[i] = c.typ(t)
	}
	for _, v := range prog.Values() {
		c.value(v)
	}
}

// value retypes v in place; Values reaches every nested value, so it does not
// descend.
func (c canon) value(v types.Value) {
	switch v := v.(type) {
	case *types.Function:
		v.Typ, _ = c.typ(v.Typ).(*types.FunctionType)
		for i, t := range v.Locals {
			v.Locals[i] = c.typ(t)
		}
		for i, t := range v.Captures {
			v.Captures[i] = c.typ(t)
		}
	case *types.ArrayLiteral:
		v.Typ, _ = c.typ(v.Typ).(*types.ArrayType)
	case *types.MapLiteral:
		v.Typ, _ = c.typ(v.Typ).(*types.MapType)
	case *types.StructLiteral:
		v.Typ, _ = c.typ(v.Typ).(*types.StructType)
	case *types.Struct:
		v.Typ, _ = c.typ(v.Typ).(*types.StructType)
	}
}

// typ returns the canonical object for t, canonicalizing its children first.
func (c canon) typ(t types.Type) types.Type {
	if t == nil {
		return nil
	}
	key := t.String()
	if canonical, ok := c[key]; ok {
		return canonical
	}
	switch v := t.(type) {
	case *types.StructType:
		fields, changed := slices.Clone(v.Fields), false
		for i, f := range fields {
			if typ := c.typ(f.Type); typ != f.Type {
				fields[i].Type, changed = typ, true
			}
		}
		if changed {
			t = &types.StructType{Fields: fields}
		}
	case *types.ArrayType:
		if elem := c.typ(v.Elem); elem != v.Elem {
			copied := *v
			copied.Elem = elem
			t = &copied
		}
	case *types.MapType:
		if key, elem := c.typ(v.Key), c.typ(v.Elem); key != v.Key || elem != v.Elem {
			copied := *v
			copied.Key, copied.Elem = key, elem
			t = &copied
		}
	case *types.ContinuationType:
		if fn := c.typ(v.Func).(*types.FunctionType); fn != v.Func {
			t = &types.ContinuationType{Func: fn}
		}
	case *types.FunctionType:
		params, paramsChanged := c.list(v.Params)
		returns, returnsChanged := c.list(v.Returns)
		if paramsChanged || returnsChanged {
			t = &types.FunctionType{Params: params, Returns: returns}
		}
	}
	c[key] = t
	return t
}

// list returns a copy of ts holding canonical elements and whether any changed.
func (c canon) list(ts []types.Type) ([]types.Type, bool) {
	out, changed := slices.Clone(ts), false
	for i, t := range ts {
		if typ := c.typ(t); typ != t {
			out[i], changed = typ, true
		}
	}
	return out, changed
}

func sections(text string) (*Program, error) {
	lines := strings.Split(text, "\n")
	prog := &Program{}
	seen := map[string]int{}

	var section string
	var sectionLineStart int
	var sectionLines []string

	for i, rawLine := range lines {
		lineNum := i + 1
		rawLine = uncomment(rawLine)
		line := strings.TrimSpace(rawLine)

		if strings.HasPrefix(line, ".") {
			if section != "" {
				if err := parseSection(prog, section, sectionLineStart, sectionLines); err != nil {
					return nil, err
				}
			}
			// Blank and comment-only lines stay in sectionLines, so a section
			// parser numbers lines from its header.
			sectionLines = nil
			fields := strings.Fields(line)
			section = fields[0]
			sectionLineStart = lineNum

			if prev := seen[section]; prev > 0 {
				return nil, fmt.Errorf("line %d: duplicate section %s (first at line %d)", lineNum, section, prev)
			}
			seen[section] = lineNum
			continue
		}

		sectionLines = append(sectionLines, rawLine)
	}

	if section != "" {
		if err := parseSection(prog, section, sectionLineStart, sectionLines); err != nil {
			return nil, err
		}
	}

	return prog, nil
}

func parseSection(prog *Program, section string, lineStart int, lines []string) error {
	var err error
	switch section {
	case ".code":
		code, err := instr.ParseAll(strings.NewReader(strings.Join(lines, "\n")))
		if err != nil {
			return fmt.Errorf("%s (line %d): %w", section, lineStart, err)
		}
		prog.Code = instr.Marshal(code)
	case ".locals":
		prog.Locals, err = parseTypes(lines)
	case ".globals":
		prog.Globals, err = parseTypes(lines)
	case ".constants":
		prog.Constants, err = parseConstants(lines)
	case ".types":
		prog.Types, err = parseTypes(lines)
	case ".tags":
		prog.Tags, err = parseTags(lines)
	case ".handlers":
		prog.Handlers, err = parseHandlers(lines)
	case ".positions":
		prog.Positions, err = parsePositions(lines)
	case ".imports":
		prog.Imports, err = parseSymbols(lines)
	case ".exports":
		prog.Exports, err = parseSymbols(lines)
	case ".origins":
		prog.Origins, err = parseOrigins(lines)
	default:
		return fmt.Errorf("line %d: unknown section %s", lineStart, section)
	}
	if err != nil {
		return fmt.Errorf("%s (line %d): %w", section, lineStart, err)
	}
	return nil
}

func legacy(text string) (*Program, error) {
	scanner := bufio.NewScanner(strings.NewReader(text))
	scanner.Buffer(make([]byte, 0, 64*1024), maxParseLineBytes)

	// A comment-only line, and a blank line before the first code line, stay as
	// "" so instr.ParseAll reports physical line numbers.
	var codeLines []string
	started := false
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := uncomment(scanner.Text())
		if started && scanner.Text() == "" {
			break
		}
		started = started || strings.TrimSpace(line) != ""
		codeLines = append(codeLines, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, scanError(err, lineNum+1)
	}

	code, err := instr.ParseAll(strings.NewReader(strings.Join(codeLines, "\n")))
	if err != nil {
		return nil, fmt.Errorf("code: %w", err)
	}

	var entries [][]string
	var block []string

	flushBlock := func() {
		if len(block) > 0 {
			entries = append(entries, block)
			block = nil
		}
	}

	for scanner.Scan() {
		lineNum++
		line := uncomment(scanner.Text())
		if line == "" && scanner.Text() != "" {
			continue
		}
		if line == "" {
			flushBlock()
			continue
		}
		if strings.HasPrefix(line, "\t") {
			block = append(block, strings.TrimPrefix(line, "\t"))
		} else {
			flushBlock()
			if idx := strings.Index(line, ":\t"); idx >= 0 {
				line = line[idx+2:]
			}
			block = []string{line}
		}
	}
	flushBlock()
	if err := scanner.Err(); err != nil {
		return nil, scanError(err, lineNum+1)
	}

	var constants []types.Value
	var typs []types.Type
	for _, entry := range entries {
		if len(entry) == 0 {
			continue
		}
		if strings.HasPrefix(entry[0], "func(") {
			v, err := types.ParseFunction(entry)
			if err != nil {
				return nil, fmt.Errorf("constant: %w", err)
			}
			constants = append(constants, v)
		} else {
			t, err := types.Parse(entry[0])
			if err != nil {
				return nil, fmt.Errorf("type: %w", err)
			}
			typs = append(typs, t)
		}
	}

	var opts []func(*Program)
	if len(constants) > 0 {
		opts = append(opts, WithConstants(constants...))
	}
	if len(typs) > 0 {
		opts = append(opts, WithTypes(typs...))
	}
	return New(code, opts...), nil
}

// scanError reports a scanner failure at line.
func scanError(err error, line int) error {
	if strings.Contains(err.Error(), "token too long") {
		return fmt.Errorf("line %d exceeds maximum allowed size of %d bytes", line, maxParseLineBytes)
	}
	return fmt.Errorf("line %d: %w", line, err)
}

func parseTypes(lines []string) ([]types.Type, error) {
	var result []types.Type
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		trimmed = stripIndexPrefix(trimmed)
		if trimmed == "" {
			continue
		}
		t, err := types.Parse(trimmed)
		if err != nil {
			return nil, err
		}
		result = append(result, t)
	}
	return result, nil
}

// parseTags reads "<name> <functype>" entries; the name is optional.
func parseTags(lines []string) ([]*types.Tag, error) {
	var tags []*types.Tag
	for _, line := range lines {
		trimmed := stripIndexPrefix(strings.TrimSpace(line))
		if trimmed == "" {
			continue
		}
		name := ""
		if !strings.HasPrefix(trimmed, "func(") {
			name, trimmed, _ = strings.Cut(trimmed, " ")
		}
		t, err := types.Parse(trimmed)
		if err != nil {
			return nil, err
		}
		fn, ok := t.(*types.FunctionType)
		if !ok {
			return nil, fmt.Errorf("tag type must be a func type: %q", trimmed)
		}
		tags = append(tags, &types.Tag{Name: name, Type: fn})
	}
	return tags, nil
}

func parseConstants(lines []string) ([]types.Value, error) {
	var entries [][]string
	var current []string
	hasCurrent := false

	for _, rawLine := range lines {
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" {
			continue
		}

		if len(rawLine) > 0 && (rawLine[0] == '\t' || rawLine[0] == ' ') {
			if !hasCurrent {
				return nil, fmt.Errorf("continuation without entry start")
			}
			current = append(current, strings.TrimSpace(rawLine))
		} else {
			if hasCurrent {
				entries = append(entries, current)
			}
			content := stripIndexPrefix(trimmed)
			current = []string{content}
			hasCurrent = true
		}
	}
	if hasCurrent {
		entries = append(entries, current)
	}

	var result []types.Value
	for _, entry := range entries {
		if len(entry) == 0 {
			continue
		}
		if strings.HasPrefix(entry[0], "func(") {
			v, err := types.ParseFunction(entry)
			if err != nil {
				return nil, err
			}
			result = append(result, v)
		} else {
			v, err := parseLiteral(entry[0])
			if err != nil {
				return nil, err
			}
			result = append(result, v)
		}
	}
	return result, nil
}

// parseSymbols reads "<space> <index> <name>" entries; the name is the rest of
// the line and may hold spaces.
func parseSymbols(lines []string) ([]Symbol, error) {
	var symbols []Symbol
	for _, line := range lines {
		trimmed := stripIndexPrefix(strings.TrimSpace(line))
		if trimmed == "" {
			continue
		}
		fields := strings.SplitN(trimmed, " ", 3)
		if len(fields) < 3 {
			return nil, fmt.Errorf("invalid symbol %q (expected <space> <index> <name>)", trimmed)
		}
		var sym Symbol
		for space := instr.SpaceConst; space <= instr.SpaceUpval; space++ {
			if space.String() == fields[0] {
				sym.Space = space
			}
		}
		if sym.Space == 0 {
			return nil, fmt.Errorf("unknown symbol space %q", fields[0])
		}
		index, err := strconv.Atoi(fields[1])
		if err != nil || index < 0 {
			return nil, fmt.Errorf("invalid symbol index %q", fields[1])
		}
		sym.Index, sym.Name = index, fields[2]
		symbols = append(symbols, sym)
	}
	return symbols, nil
}

func parseOrigins(lines []string) ([]Origin, error) {
	var origins []Origin
	for _, line := range lines {
		trimmed := stripIndexPrefix(strings.TrimSpace(line))
		if trimmed == "" {
			continue
		}
		var o Origin
		for _, f := range strings.Fields(trimmed) {
			key, val, ok := strings.Cut(f, "=")
			if !ok {
				return nil, fmt.Errorf("invalid origin field %q (expected key=value)", f)
			}
			v, err := strconv.Atoi(val)
			if err != nil || v < 0 {
				return nil, fmt.Errorf("invalid origin value %q", val)
			}
			switch key {
			case "constants":
				o.Constants = v
			case "globals":
				o.Globals = v
			case "tags":
				o.Tags = v
			default:
				return nil, fmt.Errorf("unknown origin field %q", key)
			}
		}
		origins = append(origins, o)
	}
	return origins, nil
}

func parseHandlers(lines []string) ([]instr.Handler, error) {
	var handlers []instr.Handler
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		trimmed = stripIndexPrefix(trimmed)
		if trimmed == "" {
			continue
		}

		var h instr.Handler
		for _, f := range strings.Fields(trimmed) {
			key, val, ok := strings.Cut(f, "=")
			if !ok {
				return nil, fmt.Errorf("invalid handler field %q (expected key=value)", f)
			}
			v, err := strconv.Atoi(val)
			if err != nil {
				return nil, fmt.Errorf("invalid handler value %q: %w", val, err)
			}
			switch key {
			case "start":
				h.Start = v
			case "end":
				h.End = v
			case "catch":
				h.Catch = v
			case "depth":
				h.Depth = v
			default:
				return nil, fmt.Errorf("unknown handler field %q", key)
			}
		}
		handlers = append(handlers, h)
	}
	return handlers, nil
}

func parsePositions(lines []string) ([]instr.Position, error) {
	var positions []instr.Position
	for _, line := range lines {
		trimmed := stripIndexPrefix(strings.TrimSpace(line))
		if trimmed == "" {
			continue
		}
		p, err := instr.ParsePosition(trimmed)
		if err != nil {
			return nil, err
		}
		positions = append(positions, p)
	}
	return positions, nil
}

func parseLiteral(s string) (types.Value, error) {
	for index, r := range s {
		if r != ' ' && r != '\t' {
			continue
		}
		typ, err := types.Parse(s[:index])
		if err != nil {
			continue
		}
		value := strings.TrimSpace(s[index:])
		if value == "" {
			return nil, fmt.Errorf("expected literal value, got %q", s)
		}
		return parseValue(typ, value)
	}
	return nil, fmt.Errorf("expected typed literal (e.g., \"i32 42\"), got %q", s)
}

func parseValue(typ types.Type, literal string) (types.Value, error) {
	switch typ := typ.(type) {
	case *types.ArrayType:
		return parseArrayLiteral(typ, literal)
	case *types.StructType:
		return parseStructLiteral(typ, literal)
	case *types.MapType:
		return parseMapLiteral(typ, literal)
	default:
		return parseScalar(typ, literal)
	}
}

func parseArrayLiteral(typ *types.ArrayType, literal string) (types.Value, error) {
	parts, err := literalBody(typ, literal)
	if err != nil {
		return nil, err
	}
	switch typ.Elem.String() {
	case "i1":
		return parseTypedArray(typ.Elem, parts, func(v types.I1) bool { return bool(v) })
	case "i8":
		return parseTypedArray(typ.Elem, parts, func(v types.I8) int8 { return int8(v) })
	case "i32":
		return parseTypedArray(typ.Elem, parts, func(v types.I32) int32 { return int32(v) })
	case "i64":
		return parseTypedArray(typ.Elem, parts, func(v types.I64) int64 { return int64(v) })
	case "f32":
		return parseTypedArray(typ.Elem, parts, func(v types.F32) float32 { return float32(v) })
	case "f64":
		return parseTypedArray(typ.Elem, parts, func(v types.F64) float64 { return float64(v) })
	}

	elems := make([]types.Value, len(parts))
	for index, part := range parts {
		value, err := parseValue(typ.Elem, strings.TrimSpace(part))
		if err != nil {
			return nil, fmt.Errorf("element %d: %w", index, err)
		}
		elems[index] = value
	}
	return &types.ArrayLiteral{Typ: typ, Elems: elems}, nil
}

func parseStructLiteral(typ *types.StructType, literal string) (types.Value, error) {
	parts, err := literalBody(typ, literal)
	if err != nil {
		return nil, err
	}
	if len(parts) != len(typ.Fields) {
		return nil, fmt.Errorf("expected %d struct fields, got %d", len(typ.Fields), len(parts))
	}
	fields := make([]types.Value, len(parts))
	for index, part := range parts {
		value, err := parseValue(typ.Fields[index].Type, strings.TrimSpace(part))
		if err != nil {
			return nil, fmt.Errorf("field %d: %w", index, err)
		}
		fields[index] = value
	}
	return &types.StructLiteral{Typ: typ, Fields: fields}, nil
}

func parseMapLiteral(typ *types.MapType, literal string) (types.Value, error) {
	parts, err := literalBody(typ, literal)
	if err != nil {
		return nil, err
	}
	keys := make([]types.Value, len(parts))
	values := make([]types.Value, len(parts))
	for index, part := range parts {
		entry, err := splitLiteral(strings.TrimSpace(part), ':')
		if err != nil {
			return nil, fmt.Errorf("entry %d: %w", index, err)
		}
		if len(entry) != 2 {
			return nil, fmt.Errorf("entry %d is missing ':'", index)
		}
		keys[index], err = parseValue(typ.Key, strings.TrimSpace(entry[0]))
		if err != nil {
			return nil, fmt.Errorf("key %d: %w", index, err)
		}
		values[index], err = parseValue(typ.Elem, strings.TrimSpace(entry[1]))
		if err != nil {
			return nil, fmt.Errorf("value %d: %w", index, err)
		}
	}
	return &types.MapLiteral{Typ: typ, Keys: keys, Values: values}, nil
}

func literalBody(typ types.Type, literal string) ([]string, error) {
	prefix := typ.String() + "{"
	if !strings.HasPrefix(literal, prefix) || !strings.HasSuffix(literal, "}") {
		return nil, fmt.Errorf("invalid %s literal %q", typ, literal)
	}
	return splitLiteral(strings.TrimSuffix(strings.TrimPrefix(literal, prefix), "}"), ',')
}

// parseTypedArray parses each part as a scalar of elem, the type of the boxed
// V, and unboxes it with unbox.
func parseTypedArray[T types.Scalar, V types.Value](elem types.Type, parts []string, unbox func(V) T) (types.TypedArray[T], error) {
	out := make(types.TypedArray[T], len(parts))
	for index, part := range parts {
		value, err := parseScalar(elem, strings.TrimSpace(part))
		if err != nil {
			return nil, fmt.Errorf("element %d: %w", index, err)
		}
		out[index] = unbox(value.(V))
	}
	return out, nil
}

func parseScalar(typ types.Type, value string) (types.Value, error) {
	switch typ.String() {
	case "i32":
		v, err := integer("i32", value, 32)
		return types.I32(v), err
	case "i64":
		v, err := integer("i64", value, 64)
		return types.I64(v), err
	case "f32":
		v, err := float("f32", value, 32)
		return types.F32(v), err
	case "f64":
		v, err := float("f64", value, 64)
		return types.F64(v), err
	case "i1":
		switch value {
		case "true":
			return types.I1(true), nil
		case "false":
			return types.I1(false), nil
		default:
			return nil, fmt.Errorf("invalid i1 literal %q (expected true/false)", value)
		}
	case "i8":
		v, err := integer("i8", value, 8)
		return types.I8(v), err
	case "any":
		v, err := integer("any", value, 32)
		return types.Ref(v), err
	case "string":
		v, err := strconv.Unquote(value)
		if err != nil {
			return nil, fmt.Errorf("invalid string literal %q: %w", value, err)
		}
		return types.String(v), nil
	default:
		return nil, fmt.Errorf("unknown constant type %q", typ.String())
	}
}

// integer parses a signed decimal literal of the named kind that fits bits.
func integer(kind, value string, bits int) (int64, error) {
	v, err := strconv.ParseInt(value, 10, bits)
	if err != nil {
		return 0, fmt.Errorf("invalid %s literal %q", kind, value)
	}
	return v, nil
}

// float parses a decimal literal of the named kind that fits bits.
func float(kind, value string, bits int) (float64, error) {
	v, err := strconv.ParseFloat(value, bits)
	if err != nil {
		return 0, fmt.Errorf("invalid %s literal %q", kind, value)
	}
	return v, nil
}

func splitLiteral(body string, separator rune) ([]string, error) {
	if strings.TrimSpace(body) == "" {
		return nil, nil
	}
	var parts []string
	start, depth := 0, 0
	quoted := false
	escaped := false
	for index, r := range body {
		if escaped {
			escaped = false
			continue
		}
		if quoted && r == '\\' {
			escaped = true
			continue
		}
		if r == '"' {
			quoted = !quoted
			continue
		}
		if quoted {
			continue
		}
		switch r {
		case '{':
			depth++
		case '}':
			depth--
			if depth < 0 {
				return nil, fmt.Errorf("unexpected } in literal")
			}
		default:
			if r == separator && depth == 0 {
				parts = append(parts, strings.TrimSpace(body[start:index]))
				start = index + 1
			}
		}
	}
	if quoted {
		return nil, fmt.Errorf("unterminated string in literal")
	}
	if depth != 0 {
		return nil, fmt.Errorf("unbalanced literal")
	}
	return append(parts, strings.TrimSpace(body[start:])), nil
}

// uncomment removes a line comment and the whitespace before it. A comment runs
// from a ";" outside quoted strings and braces to the end of the line, so the
// ";" separating a struct type's fields and one inside a string stay.
func uncomment(line string) string {
	depth := 0
	quoted, escaped := false, false
	for i, r := range line {
		switch {
		case escaped:
			escaped = false
		case quoted && r == '\\':
			escaped = true
		case r == '"':
			quoted = !quoted
		case quoted:
		case r == '{':
			depth++
		case r == '}':
			depth--
		case r == ';' && depth <= 0:
			return strings.TrimRight(line[:i], " \t")
		}
	}
	return line
}

// stripIndexPrefix removes the "NNNN:" listing index Format writes ahead of an
// entry. Only a run of digits followed by a colon counts, so a struct type's
// field-name colon in "struct {value: i64}" is left alone.
func stripIndexPrefix(s string) string {
	for i, r := range s {
		if r >= '0' && r <= '9' {
			continue
		}
		if r == ':' && i > 0 {
			return strings.TrimSpace(s[i+1:])
		}
		return s
	}
	return s
}
