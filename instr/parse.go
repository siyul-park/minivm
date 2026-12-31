package instr

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// labelTable maps label identifiers to Builder labels for ParseAll, and
// remembers where each name was defined and first referenced so a
// resolution failure can name the label and the line instead of the opaque
// handle Builder's own errors carry.
type labelTable struct {
	b       *Builder
	byName  map[string]Label
	names   []string
	defLine map[string]int
	refLine map[string]int
}

const maxParseLineBytes = 1 << 20 // 1 MiB

// ErrDuplicateLabel reports a label identifier bound by more than one
// definition line in the same ParseAll input.
var ErrDuplicateLabel = errors.New("duplicate label")

var mnemonicMap map[string]Opcode

func init() {
	mnemonicMap = make(map[string]Opcode)
	for i := 0; i <= 0xFF; i++ {
		op := Opcode(i)
		t := TypeOf(op)
		if t.Mnemonic != "" {
			mnemonicMap[t.Mnemonic] = op
		}
	}
}

// ParseAll parses instructions and labels, then resolves symbolic branches with
// Builder. Forward references are allowed; the first error includes its line.
func ParseAll(r io.Reader) ([]Instruction, error) {
	b := NewBuilder()
	lt := &labelTable{
		b:       b,
		byName:  map[string]Label{},
		defLine: map[string]int{},
		refLine: map[string]int{},
	}
	var lines []int

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), maxParseLineBytes)
	line := 1
	for ; scanner.Scan(); line++ {
		text := strings.TrimSpace(stripOffsetPrefix(scanner.Text()))
		if text == "" {
			continue
		}

		if name, ok := parseLabelLine(text); ok {
			if err := lt.define(name, line); err != nil {
				return nil, err
			}
			continue
		}

		inst, err := parse(text, -1, func(operand int, name string) {
			b.fixups = append(b.fixups, fixup{branch: len(b.instrs), operand: operand, label: lt.reference(name, line)})
			lines = append(lines, line)
		})
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		b.Append(inst)
	}
	if err := scanner.Err(); err != nil {
		if strings.Contains(err.Error(), "token too long") {
			return nil, fmt.Errorf("line %d exceeds maximum allowed size of %d bytes", line, maxParseLineBytes)
		}
		return nil, fmt.Errorf("line %d: %w", line, err)
	}

	instrs, err := b.Assemble()
	if err != nil {
		return nil, lt.describe(lines, err)
	}
	return instrs, nil
}

// Parse parses a single assembly instruction line.
// Accepts both plain format ("i32.const 42") and the offset-prefixed format
// produced by Format ("0000:  i32.const 0x2a"). Returns nil, nil for
// blank lines. Branch operands must be numeric; symbolic labels are resolved
// only by ParseAll, which sees the whole program and can back-patch a
// forward reference. An absolute target needs the line's offset; see ParseAt.
func Parse(line string) (Instruction, error) {
	return ParseAt(line, -1)
}

// ParseAt parses line as Parse does, for an instruction placed at byte
// offset ip. A branch target may also be written "@N", the absolute offset N;
// it is encoded relative to the end of the instruction, the inverse of
// Targets. A negative ip rejects "@N".
func ParseAt(line string, ip int) (Instruction, error) {
	line = strings.TrimSpace(stripOffsetPrefix(line))
	if line == "" {
		return nil, nil
	}
	return parse(line, ip, nil)
}

// parse parses a line without an offset prefix as ParseAt does. A branch
// target may also be a label identifier, which refer is told of and which
// parses as 0; a nil refer rejects one.
func parse(line string, ip int, refer func(operand int, name string)) (Instruction, error) {
	fields := strings.Fields(line)
	mnemonic := fields[0]

	op, ok := mnemonicMap[mnemonic]
	if !ok {
		return nil, fmt.Errorf("unknown mnemonic: %q", mnemonic)
	}

	type absolute struct {
		operand int
		target  int64
	}
	args := fields[1:]
	first := -1
	if len(args) > 0 {
		lead, _ := parseOperand(args[0], 1)
		first = branchStart(op, lead)
	}
	var targets []absolute
	for i, f := range args {
		if first >= 0 && i >= first && refer != nil && isLabelIdent(f) {
			refer(i, f)
			args[i] = "0"
			continue
		}
		if !strings.HasPrefix(f, "@") {
			continue
		}
		if ip < 0 || first < 0 || i < first {
			return nil, fmt.Errorf("%s: absolute target %q needs a branch operand at a known offset", mnemonic, f)
		}
		target, err := strconv.ParseInt(f[1:], 0, 64)
		if err != nil {
			return nil, fmt.Errorf("%s: invalid absolute target %q", mnemonic, f)
		}
		targets = append(targets, absolute{operand: i, target: target})
		args[i] = "0"
	}

	operands, err := parseOperands(args, TypeOf(op).Widths)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", mnemonic, err)
	}
	inst, err := New(op, operands...)
	if err != nil || len(targets) == 0 {
		return inst, err
	}

	next := ip + len(inst)
	for _, t := range targets {
		rel := t.target - int64(next)
		if rel < math.MinInt16 || rel > math.MaxInt16 {
			return nil, fmt.Errorf("%s: target @%d out of range from offset %d", mnemonic, t.target, ip)
		}
		operands[t.operand] = uint64(uint16(int16(rel)))
	}
	return New(op, operands...)
}

// stripOffsetPrefix removes a leading "NNNN:" or "NNNN:\t" byte-offset
// prefix of the kind Format emits ahead of each instruction, if present.
func stripOffsetPrefix(line string) string {
	idx := strings.IndexByte(line, ':')
	if idx < 0 {
		return line
	}
	prefix := strings.TrimSpace(line[:idx])
	if prefix == "" {
		return line
	}
	for _, c := range prefix {
		if c < '0' || c > '9' {
			return line
		}
	}
	return line[idx+1:]
}

// parseLabelLine reports whether line declares a label: a bare identifier
// followed by a colon and nothing else (e.g. "loop:"). It is distinguished
// from the offset-prefixed instruction lines produced by Format ("0005:\tbr
// loop") because stripOffsetPrefix has already removed any leading numeric
// offset, and a label identifier can never be all digits.
func parseLabelLine(line string) (name string, ok bool) {
	if !strings.HasSuffix(line, ":") {
		return "", false
	}
	name = line[:len(line)-1]
	if !isLabelIdent(name) {
		return "", false
	}
	return name, true
}

// define binds name to the next instruction Builder emits, failing if an
// earlier line already defined it.
func (lt *labelTable) define(name string, line int) error {
	if def, ok := lt.defLine[name]; ok {
		return fmt.Errorf("line %d: %w: %q (first defined at line %d)", line, ErrDuplicateLabel, name, def)
	}
	lt.b.Bind(lt.get(name))
	lt.defLine[name] = line
	return nil
}

func (lt *labelTable) describe(lines []int, err error) error {
	b := lt.b
	switch {
	case errors.Is(err, ErrUnboundLabel):
		for _, name := range lt.names {
			if b.labels[lt.byName[name].n] < 0 {
				return fmt.Errorf("line %d: %w: %q", lt.refLine[name], ErrUnboundLabel, name)
			}
		}
	case errors.Is(err, ErrOffsetRange):
		pos := make([]int, len(b.instrs)+1)
		for i, inst := range b.instrs {
			pos[i+1] = pos[i] + inst.Width()
		}
		for i, fx := range b.fixups {
			target := b.labels[fx.label.n]
			if target < 0 {
				continue
			}
			offset := pos[target] - pos[fx.branch+1]
			if offset < math.MinInt16 || offset > math.MaxInt16 {
				return fmt.Errorf("line %d: %w: %q", lines[i], ErrOffsetRange, lt.names[fx.label.n])
			}
		}
	}
	return err
}

// reference records line as a use site of name, the first if there are
// several, and returns its label handle.
func (lt *labelTable) reference(name string, line int) Label {
	if _, ok := lt.refLine[name]; !ok {
		lt.refLine[name] = line
	}
	return lt.get(name)
}

// get returns name's label handle, allocating one on first mention.
func (lt *labelTable) get(name string) Label {
	if l, ok := lt.byName[name]; ok {
		return l
	}
	l := lt.b.Label()
	lt.byName[name] = l
	lt.names = append(lt.names, name)
	return l
}

// isLabelIdent reports whether s is a valid label identifier: a letter or
// underscore followed by letters, digits, or underscores.
func isLabelIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, c := range s {
		switch {
		case c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z'):
		case i > 0 && c >= '0' && c <= '9':
		default:
			return false
		}
	}
	return true
}

func parseOperands(fields []string, widths []int) ([]uint64, error) {
	var operands []uint64
	fi := 0
	for _, w := range widths {
		if w > 0 {
			if fi >= len(fields) {
				return nil, fmt.Errorf("expected operand, got end of input")
			}
			v, err := parseOperand(fields[fi], w)
			if err != nil {
				return nil, fmt.Errorf("operand %d: %w", fi, err)
			}
			operands = append(operands, v)
			fi++
		} else {

			if fi >= len(fields) {
				return nil, fmt.Errorf("expected count, got end of input")
			}
			count, err := parseOperand(fields[fi], 1)
			if err != nil {
				return nil, fmt.Errorf("count: %w", err)
			}
			operands = append(operands, count)
			fi++
			elemWidth := -w
			for j := uint64(0); j < count; j++ {
				if fi >= len(fields) {
					return nil, fmt.Errorf("expected element %d of %d, got end of input", j, count)
				}
				v, err := parseOperand(fields[fi], elemWidth)
				if err != nil {
					return nil, fmt.Errorf("element %d: %w", j, err)
				}
				operands = append(operands, v)
				fi++
			}
		}
	}
	if fi != len(fields) {
		return nil, fmt.Errorf("unexpected operand %q", fields[fi])
	}
	return operands, nil
}

// parseOperand parses a single token as a uint64.
// Supported formats:
//   - hex: 0x2a or 0X2a
//   - decimal float (for 4- or 8-byte widths): 1.0, -3.14
//   - signed decimal: -1, 42
func parseOperand(s string, width int) (uint64, error) {

	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		v, err := strconv.ParseUint(s[2:], 16, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid hex %q: %w", s, err)
		}
		return v, nil
	}

	if strings.ContainsAny(s, ".eE") {
		switch width {
		case 4:
			f, err := strconv.ParseFloat(s, 32)
			if err != nil {
				return 0, fmt.Errorf("invalid float32 %q: %w", s, err)
			}
			return uint64(math.Float32bits(float32(f))), nil
		case 8:
			f, err := strconv.ParseFloat(s, 64)
			if err != nil {
				return 0, fmt.Errorf("invalid float64 %q: %w", s, err)
			}
			return math.Float64bits(f), nil
		}
	}

	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid integer %q: %w", s, err)
	}
	return uint64(v), nil
}
