package instr

import (
	"encoding/binary"
	"errors"
	"fmt"
	"iter"
	"math"
	"strings"
)

// Instruction is one encoded instruction: the opcode byte followed by its operands.
type Instruction []byte

var (
	// ErrUnknownOpcode reports an opcode with no encoding.
	ErrUnknownOpcode = errors.New("unknown opcode")
	// ErrOperandCount reports an operand list that does not match the opcode's shape.
	ErrOperandCount = errors.New("operand count mismatch")
	// ErrOperandRange reports an operand that does not fit its encoded width.
	ErrOperandRange = errors.New("operand out of range")
)

// MustNew is like New but panics on failure. Use it only for statically
// known-good instructions, such as in tests and fixtures.
func MustNew(op Opcode, operands ...uint64) Instruction {
	inst, err := New(op, operands...)
	if err != nil {
		panic(err)
	}
	return inst
}

// New encodes op with operands. It fails when op is unknown, the operand count
// does not match the opcode exactly, or an operand does not fit its width. An
// operand fits when it is unsigned within the width or a sign-extended negative
// within the signed width. A variable-length operand list is led by a one-byte
// count of the operands that follow it.
func New(op Opcode, operands ...uint64) (Instruction, error) {
	typ := types[op]
	if !Valid(op) {
		return nil, fmt.Errorf("%w: %d", ErrUnknownOpcode, op)
	}

	// An operand takes at most 8 bytes, so the appends below do not grow code.
	code := make(Instruction, 1, 1+8*len(operands))
	code[0] = byte(op)
	idx := 0
	for _, w := range typ.Widths {
		n := 1
		if w < 0 {
			if idx >= len(operands) {
				return nil, fmt.Errorf("%w: %s needs a count operand, got %d operands", ErrOperandCount, typ.Mnemonic, len(operands))
			}
			if operands[idx] > math.MaxUint8 {
				return nil, fmt.Errorf("%w: %s operand %d: count %d exceeds %d", ErrOperandRange, typ.Mnemonic, idx, operands[idx], math.MaxUint8)
			}
			n, w = int(operands[idx]), -w
			code = append(code, byte(n))
			idx++
		}
		if idx+n > len(operands) {
			return nil, fmt.Errorf("%w: %s needs %d operands, got %d", ErrOperandCount, typ.Mnemonic, idx+n, len(operands))
		}
		for ; n > 0; n-- {
			operand := operands[idx]
			if !fits(operand, w) {
				return nil, fmt.Errorf("%w: %s operand %d: %d does not fit %d bytes", ErrOperandRange, typ.Mnemonic, idx, int64(operand), w)
			}
			switch w {
			case 1:
				code = append(code, byte(operand))
			case 2:
				code = binary.LittleEndian.AppendUint16(code, uint16(operand))
			case 4:
				code = binary.LittleEndian.AppendUint32(code, uint32(operand))
			case 8:
				code = binary.LittleEndian.AppendUint64(code, operand)
			}
			idx++
		}
	}
	if idx != len(operands) {
		return nil, fmt.Errorf("%w: %s takes %d operands, got %d", ErrOperandCount, typ.Mnemonic, idx, len(operands))
	}
	return code, nil
}

// SetOperand writes value into the operand at index, ignoring an index out of range.
func (i Instruction) SetOperand(index int, value uint64) {
	switch offset, w := i.locate(index); w {
	case 1:
		i[offset] = byte(value)
	case 2:
		binary.LittleEndian.PutUint16(i[offset:], uint16(value))
	case 4:
		binary.LittleEndian.PutUint32(i[offset:], uint32(value))
	case 8:
		binary.LittleEndian.PutUint64(i[offset:], value)
	}
}

// Operand returns the operand at index, or 0 when out of range.
func (i Instruction) Operand(index int) uint64 {
	return i.decode(i.locate(index))
}

// Width returns the encoded size in bytes, which exceeds len(i) when i is
// truncated.
func (i Instruction) Width() int {
	offset := 1
	// The table is indexed rather than copied out of Type: decoding and
	// verification call this once per instruction.
	for _, w := range types[i.Opcode()].Widths {
		if w > 0 {
			offset += w
			continue
		}
		if offset >= len(i) {
			return offset + 1
		}
		offset += 1 + int(i[offset])*-w
	}
	return offset
}

// Operands decodes all operands, with a variable-width operand list flattened after its count.
func (i Instruction) Operands() []uint64 {
	typ := i.Type()

	var operands []uint64
	offset := 1
	idx := 0
	for _, w := range typ.Widths {
		count := idx + 1
		if w < 0 {
			operands = append(operands, uint64(i[offset]))
			count += int(i[offset])
			w *= -1
			offset++
			idx++
		}
		for ; idx < count; idx++ {
			operands = append(operands, i.decode(offset, w))
			offset += w
		}
	}
	return operands
}

// Spaces yields the operand index and space of every operand that indexes a
// pool or frame slot; the indices are those Operand and SetOperand take.
func (i Instruction) Spaces() iter.Seq2[int, Space] {
	return func(yield func(int, Space) bool) {
		typ := i.Type()
		offset, idx := 1, 0
		for group, w := range typ.Widths {
			n := 1
			if w < 0 {
				n, w = int(i[offset]), -w
				offset++
				idx++
			}
			var space Space
			if group < len(typ.Spaces) {
				space = typ.Spaces[group]
			}
			for ; n > 0; n-- {
				if space != 0 && !yield(idx, space) {
					return
				}
				idx++
				offset += w
			}
		}
	}
}

// Opcode returns the leading opcode.
func (i Instruction) Opcode() Opcode {
	return Opcode(i[0])
}

// Type returns the value type.
func (i Instruction) Type() Type {
	return TypeOf(i.Opcode())
}

// String returns the textual representation.
func (i Instruction) String() string {
	typ := i.Type()

	var sb strings.Builder
	sb.WriteString(typ.Mnemonic)

	operands := i.Operands()
	offset := 0
	for _, w := range typ.Widths {
		count := offset + 1
		if w < 0 {
			sb.WriteByte(' ')
			sb.WriteString(fmt.Sprintf("0x%02x", operands[offset]))
			count += int(operands[offset])
			w *= -1
			offset++
		}
		for ; offset < count; offset++ {
			sb.WriteByte(' ')
			sb.WriteString(fmt.Sprintf("0x%0*X", w*2, operands[offset]))
		}
	}
	return sb.String()
}

// locate returns the byte offset and width of the operand at index, or a zero
// width when index is out of range.
func (i Instruction) locate(index int) (offset, width int) {
	if index < 0 {
		return 0, 0
	}
	offset = 1
	for _, w := range types[i.Opcode()].Widths {
		n := 1
		if w < 0 {
			if index == 0 {
				return offset, 1
			}
			n, w = int(i[offset]), -w
			offset++
			index--
		}
		if index < n {
			return offset + index*w, w
		}
		offset += w * n
		index -= n
	}
	return 0, 0
}

// decode reads the operand of w bytes at offset; one of no width is 0.
func (i Instruction) decode(offset, w int) uint64 {
	switch w {
	case 1:
		return uint64(i[offset])
	case 2:
		return uint64(binary.LittleEndian.Uint16(i[offset:]))
	case 4:
		return uint64(binary.LittleEndian.Uint32(i[offset:]))
	case 8:
		return binary.LittleEndian.Uint64(i[offset:])
	default:
		return 0
	}
}

// fits reports whether v is an unsigned value within w bytes or a sign-extended
// negative within the signed w-byte range.
func fits(v uint64, w int) bool {
	if w >= 8 {
		return true
	}
	bits := uint(w) * 8
	return v>>bits == 0 || (int64(v) < 0 && int64(v) >= -(int64(1)<<(bits-1)))
}
