package instr

import (
	"encoding/binary"
	"fmt"
	"strings"
)

// Marshal concatenates instrs into one code stream.
func Marshal(instrs []Instruction) []byte {
	var code []byte
	for _, instr := range instrs {
		code = append(code, instr...)
	}
	return code
}

// Targets returns the absolute byte offsets branchable from the instruction at
// ip: one target for BR/BR_IF, one target per case plus the default for
// BR_TABLE, one target per clause for RESUME/RESUME_THROW, or nil for any
// non-branching opcode. Offsets are not bounds-checked against len(code);
// callers validate them.
func Targets(code []byte, ip int) []int {
	inst := Instruction(code[ip:])
	operands := inst.Operands()
	if len(operands) == 0 {
		return nil
	}
	first := branchStart(inst.Opcode(), operands[0])
	if first < 0 {
		return nil
	}
	next := ip + inst.Width()
	targets := make([]int, 0, len(operands)-first)
	for _, offset := range operands[first:] {
		targets = append(targets, next+relative(offset))
	}
	return targets
}

// Format disassembles code with byte offsets and stable labels for branch
// targets on instruction boundaries. ParseAll(Format(code)) round-trips valid
// code; invalid targets remain numeric.
func Format(code []byte) string {
	labelAt := branchLabelNames(code)

	var sb strings.Builder
	ForEach(code, func(ip int, inst Instruction) bool {
		if name, ok := labelAt[ip]; ok {
			sb.WriteString(name)
			sb.WriteString(":\n")
		}
		line := fmt.Sprintf("%04d:\t", ip)
		if branchStart(inst.Opcode(), 0) >= 0 {
			line += formatBranch(inst, ip, labelAt) + "\n"
		} else {
			line += inst.String() + "\n"
		}
		sb.WriteString(line)
		return true
	})
	if name, ok := labelAt[len(code)]; ok {
		sb.WriteString(name)
		sb.WriteString(":\n")
	}
	return sb.String()
}

// Unmarshal splits code into instructions; the results alias code.
func Unmarshal(code []byte) []Instruction {
	var instrs []Instruction
	ForEach(code, func(_ int, inst Instruction) bool {
		instrs = append(instrs, inst)
		return true
	})
	return instrs
}

// ForEach visits each instruction in code, passing its byte offset and an
// instruction slice that aliases only that instruction's bytes. It stops when
// f returns false. Code must contain complete instructions.
func ForEach(code []byte, f func(ip int, inst Instruction) bool) {
	for ip := 0; ip < len(code); {
		inst := Instruction(code[ip:])
		width := inst.Width()
		if !f(ip, inst[:width]) {
			return
		}
		ip += width
	}
}

// ParseI16 reads a little-endian signed 16-bit value from code[offset:].
func ParseI16(code []byte, offset int) int {
	return int(int16(ParseU16(code, offset)))
}

// ParseU16 reads a little-endian unsigned 16-bit value from code[offset:].
func ParseU16(code []byte, offset int) int {
	return int(binary.LittleEndian.Uint16(code[offset:]))
}

// branchStart returns the index of the first branch operand of op, the rest
// being branch operands too, or -1 when op has none. lead is the first
// operand, which fixes where RESUME's offset group begins after its tag group.
func branchStart(op Opcode, lead uint64) int {
	switch op {
	case BR, BR_IF:
		return 0
	case BR_TABLE:
		return 1
	case RESUME, RESUME_THROW:
		return 2 + int(lead)
	default:
		return -1
	}
}

// branchLabelNames computes a deterministic "L%04d" name for every branch
// target that lands exactly on an instruction boundary in code. The offset
// one past the last instruction is a boundary too: a loop exit branches there
// to leave the code, and program/verify.go accepts it. A target that lands
// anywhere else is left unnamed; Format renders it numerically instead.
func branchLabelNames(code []byte) map[int]string {
	starts := make(map[int]bool)
	var targets []int
	ForEach(code, func(ip int, _ Instruction) bool {
		starts[ip] = true
		targets = append(targets, Targets(code, ip)...)
		return true
	})
	starts[len(code)] = true

	names := make(map[int]string, len(targets))
	for _, t := range targets {
		if starts[t] {
			names[t] = fmt.Sprintf("L%04d", t)
		}
	}
	return names
}

// formatBranch renders a branch instruction at ip as Instruction.String()
// does, substituting labelAt's name for each target operand whose absolute
// target has one: the operands Targets reads, the last ones of every branch.
func formatBranch(inst Instruction, ip int, labelAt map[int]string) string {
	fields, operands := strings.Fields(inst.String()), inst.Operands()
	for i := len(operands) - len(Targets(inst, 0)); i < len(operands); i++ {
		if name, ok := labelAt[ip+inst.Width()+relative(operands[i])]; ok {
			fields[1+i] = name
		}
	}
	return strings.Join(fields, " ")
}

// relative returns a branch operand as its signed offset.
func relative(v uint64) int {
	return int(int16(uint16(v)))
}
