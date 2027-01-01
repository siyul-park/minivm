package amd64

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/siyul-park/minivm/internal/asm"
)

// code is an instruction's opcode: its mandatory prefix, or zero, and its
// bytes, the 0F escape in the high one.
type code struct {
	prefix byte
	op     uint16
}

// place is what the ModRM r/m field names: a register, or memory at base plus
// index*scale plus offset when memory is set, without an index when scale is
// zero.
type place struct {
	base   asm.PReg
	memory bool
	index  asm.PReg
	scale  int64
	offset int32
}

// ErrUnsupportedOpcode is the error of an opcode without an encoding.
var ErrUnsupportedOpcode = errors.New("unsupported opcode")

// arithmetic maps each ALU opcode to its number, which places it in the
// opcode map and in the ModRM reg field of its immediate form.
var arithmetic = map[Op]uint8{OpADD: 0, OpOR: 1, OpAND: 4, OpSUB: 5, OpXOR: 6, OpCMP: 7}

// shifts maps each shift and rotation to its ModRM reg field.
var shifts = map[Op]uint8{OpROL: 0, OpROR: 1, OpSHL: 4, OpSHR: 5, OpSAR: 7}

// unaries maps each one-operand opcode of F7 to its ModRM reg field.
var unaries = map[Op]uint8{OpNEG: 3, OpMUL: 4, OpMULH: 4, OpDIV: 6, OpREM: 6, OpIDIV: 7, OpIREM: 7}

// reads maps each opcode that reads a place into an integer register to its
// opcode bytes.
var reads = map[Op]uint16{
	OpMOVZXB: 0x0FB6,
	OpMOVZXW: 0x0FB7,
	OpMOVSXB: 0x0FBE,
	OpMOVSXW: 0x0FBF,
	OpMOVSXD: 0x63,
	OpLEA:    0x8D,
	OpIMUL:   0x0FAF,
	OpBSF:    0x0FBC,
	OpBSR:    0x0FBD,
}

// scalars maps each float opcode whose prefix picks its width to its opcode
// bytes.
var scalars = map[Op]uint16{
	OpSQRTF:  0x0F51,
	OpADDF:   0x0F58,
	OpMULF:   0x0F59,
	OpCVTF2F: 0x0F5A,
	OpSUBF:   0x0F5C,
	OpMINF:   0x0F5D,
	OpDIVF:   0x0F5E,
	OpMAXF:   0x0F5F,
}

// packed maps each bitwise float opcode, which is one for both widths, to its
// opcode bytes.
var packed = map[Op]uint16{OpANDPS: 0x0F54, OpANDNPS: 0x0F55, OpORPS: 0x0F56, OpXORPS: 0x0F57}

// scales maps an index scale to its SIB field.
var scales = map[int64]byte{1: 0, 2: 1, 4: 2, 8: 3}

// Encode converts one architecture-neutral instruction to x86-64 machine code.
func (a Arch) Encode(inst asm.Instruction) ([]byte, error) {
	op := Op(inst.Op)
	switch op {
	case OpMOV, OpMOVL:
		return encodeMove(inst)

	case OpMOVB:
		to, err := target(inst.Dst, inst)
		if err != nil || !to.memory {
			return nil, asm.ErrInvalidOperand
		}
		if imm, ok := inst.Src1.(asm.Imm); ok {
			if imm < math.MinInt8 || imm > math.MaxUint8 {
				return nil, asm.ErrInvalidOperand
			}
			return layout(code{op: 0xC6}, asm.Width32, 0, to, byte(imm)), nil
		}
		src, ok := integer(inst.Src1)
		if !ok {
			return nil, asm.ErrInvalidOperand
		}
		return lowByte(code{op: 0x88}, asm.Width32, src, src.ID(), to), nil

	case OpMOVI:
		dst, ok := integer(inst.Dst)
		imm, isImm := inst.Src1.(asm.Imm)
		if !ok || !isImm {
			return nil, asm.ErrInvalidOperand
		}
		return encodeImmediate(dst, int64(imm))

	case OpMOVZXB, OpMOVZXW, OpMOVSXB, OpMOVSXW, OpMOVSXD, OpLEA, OpBSF, OpBSR:
		dst, ok := integer(inst.Dst)
		if !ok {
			return nil, asm.ErrInvalidOperand
		}
		if disp, ok := inst.Src2.(asm.Imm); ok && op == OpLEA && inst.Src1 == nil {
			if dst.Width() != asm.Width64 {
				return nil, asm.ErrInvalidOperand
			}
			// Mode 0 with base bits 5 is a displacement from the next row.
			return relative([]byte{rex(asm.Width64, dst.ID(), place{}), 0x8D, dst.ID()&7<<3 | 5, 0, 0, 0, 0}, int64(disp))
		}
		src, err := source(inst)
		if err != nil || op == OpLEA && !src.memory || op == OpMOVSXD && dst.Width() != asm.Width64 {
			return nil, asm.ErrInvalidOperand
		}
		if (op == OpBSF || op == OpBSR) && src.base.Width() != dst.Width() {
			return nil, asm.ErrInvalidOperand
		}
		if !src.memory && (op == OpMOVZXB || op == OpMOVSXB) {
			return lowByte(code{op: reads[op]}, dst.Width(), src.base, dst.ID(), src), nil
		}
		return layout(code{op: reads[op]}, dst.Width(), dst.ID(), src), nil

	case OpMOVF:
		return encodeFloatMove(inst)

	case OpADD, OpSUB, OpAND, OpOR, OpXOR:
		if !isTied(inst) {
			return nil, asm.ErrInvalidOperand
		}
		return encodeArithmetic(arithmetic[op], inst.Dst, inst.Src2)

	case OpCMP:
		return encodeArithmetic(arithmetic[op], inst.Src1, inst.Src2)

	case OpTEST:
		x, err := operand(inst.Src1)
		if err != nil {
			return nil, err
		}
		if imm, ok := inst.Src2.(asm.Imm); ok {
			word, err := imm32(x.width(), int64(imm))
			if err != nil {
				return nil, err
			}
			return layout(code{op: 0xF7}, x.width(), 0, x, word...), nil
		}
		y, ok := integer(inst.Src2)
		if !ok || !x.memory && x.width() != y.Width() {
			return nil, asm.ErrInvalidOperand
		}
		return layout(code{op: 0x85}, y.Width(), y.ID(), x), nil

	case OpIMUL:
		dst, ok := integer(inst.Dst)
		src, err := operand(inst.Src2)
		if !ok || err != nil || !isTied(inst) || !src.memory && src.width() != dst.Width() {
			return nil, asm.ErrInvalidOperand
		}
		return layout(code{op: reads[op]}, dst.Width(), dst.ID(), src), nil

	case OpNEG:
		dst, ok := integer(inst.Dst)
		if !ok || !isTied(inst) {
			return nil, asm.ErrInvalidOperand
		}
		return layout(code{op: 0xF7}, dst.Width(), unaries[op], place{base: dst}), nil

	case OpMUL, OpMULH, OpDIV, OpREM, OpIDIV, OpIREM:
		dst, src, result := inst.Dst, inst.Src2, RAX
		if op == OpMULH || op == OpREM || op == OpIREM {
			result = RDX
		}
		by, ok := integer(src)
		to, isReg := integer(dst)
		if !ok || !isReg || to.ID() != result.ID() || to.Width() != by.Width() || inst.Src1 != RAX || inst.Src3 != RDX {
			return nil, asm.ErrInvalidOperand
		}
		return layout(code{op: 0xF7}, by.Width(), unaries[op], place{base: by}), nil

	case OpCQO:
		switch {
		case inst.Dst == RDX && inst.Src1 == RAX:
			return []byte{0x48, 0x99}, nil
		case inst.Dst == EDX && inst.Src1 == EAX:
			return []byte{0x99}, nil
		default:
			return nil, asm.ErrInvalidOperand
		}

	case OpSHL, OpSHR, OpSAR, OpROL, OpROR:
		dst, ok := integer(inst.Dst)
		if !ok || !isTied(inst) {
			return nil, asm.ErrInvalidOperand
		}
		if count, ok := inst.Src2.(asm.Imm); ok {
			if count < 0 || count >= asm.Imm(dst.Width()) {
				return nil, asm.ErrInvalidOperand
			}
			return layout(code{op: 0xC1}, dst.Width(), shifts[op], place{base: dst}, byte(count)), nil
		}
		if count, ok := integer(inst.Src2); !ok || count.ID() != RCX.ID() {
			return nil, asm.ErrInvalidOperand
		}
		return layout(code{op: 0xD3}, dst.Width(), shifts[op], place{base: dst}), nil

	case OpBSWAP:
		dst, ok := integer(inst.Dst)
		if !ok || !isTied(inst) {
			return nil, asm.ErrInvalidOperand
		}
		return inOpcode(0x0FC8, dst.Width() == asm.Width64, dst.ID()), nil

	case OpSETCC:
		dst, ok := integer(inst.Dst)
		cond, err := condition(inst.Src1)
		if !ok || err != nil {
			return nil, asm.ErrInvalidOperand
		}
		return lowByte(code{op: 0x0F90 + cond}, asm.Width32, dst, 0, place{base: dst}), nil

	case OpCMOVCC:
		dst, ok := integer(inst.Dst)
		src, err := operand(inst.Src2)
		cond, condErr := condition(inst.Src3)
		if !ok || err != nil || condErr != nil || !isTied(inst) || !src.memory && src.width() != dst.Width() {
			return nil, asm.ErrInvalidOperand
		}
		return layout(code{op: 0x0F40 + cond}, dst.Width(), dst.ID(), src), nil

	case OpADDF, OpSUBF, OpMULF, OpDIVF, OpMINF, OpMAXF:
		dst, src, ok := floatPair(inst.Dst, inst.Src2)
		if !ok || !isTied(inst) || dst.Width() != src.Width() {
			return nil, asm.ErrInvalidOperand
		}
		return layout(code{scalar(src), scalars[op]}, asm.Width32, dst.ID(), place{base: src}), nil

	case OpSQRTF, OpCVTF2F:
		dst, src, ok := floatPair(inst.Dst, inst.Src1)
		if !ok || (dst.Width() == src.Width()) != (op == OpSQRTF) {
			return nil, asm.ErrInvalidOperand
		}
		return layout(code{scalar(src), scalars[op]}, asm.Width32, dst.ID(), place{base: src}), nil

	case OpANDPS, OpANDNPS, OpORPS, OpXORPS:
		dst, src, ok := floatPair(inst.Dst, inst.Src2)
		if !ok || !isTied(inst) || dst.Width() != src.Width() {
			return nil, asm.ErrInvalidOperand
		}
		return layout(code{op: packed[op]}, asm.Width32, dst.ID(), place{base: src}), nil

	case OpUCOMIF:
		x, y, ok := floatPair(inst.Src1, inst.Src2)
		if !ok || x.Width() != y.Width() {
			return nil, asm.ErrInvalidOperand
		}
		c := code{op: 0x0F2E}
		if x.Width() == asm.Width64 {
			c.prefix = 0x66
		}
		return layout(c, asm.Width32, x.ID(), place{base: y}), nil

	case OpCVTSI2F:
		dst, ok := float(inst.Dst)
		src, isInt := integer(inst.Src1)
		if !ok || !isInt {
			return nil, asm.ErrInvalidOperand
		}
		return layout(code{scalar(dst), 0x0F2A}, src.Width(), dst.ID(), place{base: src}), nil

	case OpCVTTF2SI:
		dst, ok := integer(inst.Dst)
		src, isFloat := float(inst.Src1)
		if !ok || !isFloat {
			return nil, asm.ErrInvalidOperand
		}
		return layout(code{scalar(src), 0x0F2C}, dst.Width(), dst.ID(), place{base: src}), nil

	case OpJMP, OpCALL, OpEXIT:
		if disp, ok := inst.Src2.(asm.Imm); ok {
			near := byte(0xE8)
			if op == OpJMP {
				near = 0xE9
			}
			return relative([]byte{near, 0, 0, 0, 0}, int64(disp))
		}
		to, err := operand(inst.Src1)
		if err != nil || to.width() != asm.Width64 {
			return nil, asm.ErrInvalidOperand
		}
		field := uint8(2)
		if op == OpJMP {
			field = 4
		}
		return layout(code{op: 0xFF}, asm.Width32, field, to), nil

	case OpJCC:
		cond, err := condition(inst.Src1)
		disp, ok := inst.Src2.(asm.Imm)
		if err != nil || !ok {
			return nil, asm.ErrInvalidOperand
		}
		return relative([]byte{0x0F, 0x80 + byte(cond), 0, 0, 0, 0}, int64(disp))

	case OpRET:
		return []byte{0xC3}, nil

	case OpUD2:
		return []byte{0x0F, 0x0B}, nil

	case OpUSE, OpDEF:
		return nil, nil

	case OpMARK:
		n, ok := inst.Src2.(asm.Imm)
		if !ok || n < math.MinInt32 || n > math.MaxUint32 {
			return nil, asm.ErrInvalidOperand
		}
		mark := binary.LittleEndian.AppendUint32(nil, MarkBits)[:3]
		return binary.LittleEndian.AppendUint32(mark, uint32(n)), nil

	default:
		return nil, ErrUnsupportedOpcode
	}
}

// encodeMove emits a MOV or MOVL: of a register to a place, of memory to a
// register, or of an immediate to memory.
func encodeMove(inst asm.Instruction) ([]byte, error) {
	at := func(r asm.PReg) asm.RegWidth {
		if Op(inst.Op) == OpMOVL {
			return asm.Width32
		}
		return r.Width()
	}
	if src, ok := integer(inst.Src1); ok {
		to, err := target(inst.Dst, inst)
		if err != nil {
			return nil, err
		}
		width := at(src)
		if !to.memory {
			width = at(to.base)
			if at(src) < width {
				return nil, asm.ErrInvalidOperand
			}
		}
		return layout(code{op: 0x89}, width, src.ID(), to), nil
	}
	if imm, ok := inst.Src1.(asm.Imm); ok {
		to, err := target(inst.Dst, inst)
		width := at(RAX)
		word, immErr := imm32(width, int64(imm))
		if err != nil || immErr != nil || !to.memory {
			return nil, asm.ErrInvalidOperand
		}
		return layout(code{op: 0xC7}, width, 0, to, word...), nil
	}
	dst, ok := integer(inst.Dst)
	src, err := source(inst)
	if !ok || err != nil {
		return nil, asm.ErrInvalidOperand
	}
	return layout(code{op: 0x8B}, at(dst), dst.ID(), src), nil
}

// encodeImmediate emits the shortest load of imm into dst: a 32-bit move
// zero-extends, one of a 32-bit immediate to 64 bits sign-extends, and the
// rest carry all 64.
func encodeImmediate(dst asm.PReg, imm int64) ([]byte, error) {
	if dst.Width() == asm.Width32 {
		word, err := imm32(asm.Width32, imm)
		if err != nil {
			return nil, err
		}
		return append(inOpcode(0xB8, false, dst.ID()), word...), nil
	}
	switch {
	case imm >= 0 && imm <= math.MaxUint32:
		return binary.LittleEndian.AppendUint32(inOpcode(0xB8, false, dst.ID()), uint32(imm)), nil
	case imm >= math.MinInt32 && imm < 0:
		return layout(code{op: 0xC7}, asm.Width64, 0, place{base: dst}, binary.LittleEndian.AppendUint32(nil, uint32(imm))...), nil
	default:
		return binary.LittleEndian.AppendUint64(inOpcode(0xB8, true, dst.ID()), uint64(imm)), nil
	}
}

// encodeFloatMove emits a MOVF by the banks of its operands.
func encodeFloatMove(inst asm.Instruction) ([]byte, error) {
	dst, toFloat := float(inst.Dst)
	src, fromFloat := float(inst.Src1)
	if toFloat && fromFloat {
		if dst.Width() != src.Width() {
			return nil, asm.ErrInvalidOperand
		}
		return layout(code{op: 0x0F28}, asm.Width32, dst.ID(), place{base: src}), nil
	}

	r, other, op, bits := dst, inst.Src1, uint16(0x0F10), uint16(0x0F6E)
	if fromFloat {
		r, other, op, bits = src, inst.Dst, 0x0F11, 0x0F7E
	} else if !toFloat {
		return nil, asm.ErrInvalidOperand
	}
	at, err := target(other, inst)
	if err != nil {
		return nil, err
	}
	if at.memory {
		return layout(code{scalar(r), op}, asm.Width32, r.ID(), at), nil
	}
	if at.width() < r.Width() {
		return nil, asm.ErrInvalidOperand
	}
	return layout(code{0x66, bits}, r.Width(), r.ID(), at), nil
}

// encodeArithmetic emits the ALU instruction number of x and y, at the width
// of the register among them, or of 64 bits for memory and an immediate.
func encodeArithmetic(number uint8, x, y asm.Operand) ([]byte, error) {
	to, err := operand(x)
	if err != nil {
		return nil, err
	}
	if imm, ok := y.(asm.Imm); ok {
		if to.width() == asm.Width32 && imm > math.MaxInt32 && imm <= math.MaxUint32 {
			imm = asm.Imm(int32(imm))
		}
		if imm >= math.MinInt8 && imm <= math.MaxInt8 {
			return layout(code{op: 0x83}, to.width(), number, to, byte(imm)), nil
		}
		word, err := imm32(to.width(), int64(imm))
		if err != nil {
			return nil, err
		}
		return layout(code{op: 0x81}, to.width(), number, to, word...), nil
	}
	if src, ok := integer(y); ok {
		if !to.memory && to.width() != src.Width() {
			return nil, asm.ErrInvalidOperand
		}
		return layout(code{op: uint16(number)<<3 | 1}, src.Width(), src.ID(), to), nil
	}
	from, err := operand(y)
	if err != nil || to.memory {
		return nil, asm.ErrInvalidOperand
	}
	return layout(code{op: uint16(number)<<3 | 3}, to.width(), to.base.ID(), from), nil
}

// layout lays out an instruction of c at width, whose ModRM byte names reg
// and rm, followed by imm. The rules of the REX, ModRM, SIB and displacement
// bytes are here alone.
func layout(c code, width asm.RegWidth, reg uint8, rm place, imm ...byte) []byte {
	return assemble(c, rex(width, reg, rm), reg, rm, imm)
}

// lowByte is layout of an instruction that names the low byte of r: without a
// REX prefix, ids 4 to 7 name the second byte of the first four registers.
func lowByte(c code, width asm.RegWidth, r asm.PReg, reg uint8, rm place) []byte {
	prefix := rex(width, reg, rm)
	if r.ID() >= 4 {
		prefix |= 0x40
	}
	return assemble(c, prefix, reg, rm, nil)
}

// rex is the REX prefix of an instruction, zero when it needs none: bit 3
// widens it to 64 bits, and bits 2 to 0 are the high bits of reg, the index
// and the register or base of rm.
func rex(width asm.RegWidth, reg uint8, rm place) byte {
	prefix := reg>>3<<2 | rm.index.ID()>>3<<1 | rm.base.ID()>>3
	if width == asm.Width64 {
		prefix |= 8
	}
	if prefix != 0 {
		prefix |= 0x40
	}
	return prefix
}

func assemble(c code, rex byte, reg uint8, rm place, imm []byte) []byte {
	out := make([]byte, 0, 16)
	if c.prefix != 0 {
		out = append(out, c.prefix)
	}
	if rex != 0 {
		out = append(out, rex)
	}
	if c.op > 0xFF {
		out = append(out, byte(c.op>>8))
	}
	out = append(out, byte(c.op))

	field, base := reg&7<<3, rm.base.ID()&7
	if !rm.memory {
		return append(append(out, 0xC0|field|base), imm...)
	}
	// Mode 0 has no displacement, but for a base whose low bits are 5 it
	// means another form; modes 1 and 2 add 8 and 32 bits.
	mode := byte(2)
	switch {
	case rm.offset == 0 && base != 5:
		mode = 0
	case rm.offset >= math.MinInt8 && rm.offset <= math.MaxInt8:
		mode = 1
	}
	// An index, and a base whose low bits are 4, take a SIB byte.
	switch {
	case rm.scale != 0:
		out = append(out, mode<<6|field|4, scales[rm.scale]<<6|rm.index.ID()&7<<3|base)
	case base == 4:
		out = append(out, mode<<6|field|4, 0x24)
	default:
		out = append(out, mode<<6|field|base)
	}
	switch mode {
	case 1:
		out = append(out, byte(rm.offset))
	case 2:
		out = binary.LittleEndian.AppendUint32(out, uint32(rm.offset))
	}
	return append(out, imm...)
}

// inOpcode is an instruction that names its register in the low bits of its
// opcode.
func inOpcode(op uint16, wide bool, reg uint8) []byte {
	var out []byte
	prefix := reg >> 3
	if wide {
		prefix |= 8
	}
	if prefix != 0 {
		out = append(out, 0x40|prefix)
	}
	if op > 0xFF {
		out = append(out, byte(op>>8))
	}
	return append(out, byte(op)|reg&7)
}

// relative ends inst, whose last four bytes are a displacement, with disp: a
// distance from the start of inst, where the processor counts from its end.
func relative(inst []byte, disp int64) ([]byte, error) {
	disp -= int64(len(inst))
	if disp < math.MinInt32 || disp > math.MaxInt32 {
		return nil, fmt.Errorf("%w: displacement=%d", asm.ErrBranchOutOfRange, disp)
	}
	binary.LittleEndian.PutUint32(inst[len(inst)-4:], uint32(disp))
	return inst, nil
}

// source is the place inst reads in Src1, with its index.
func source(inst asm.Instruction) (place, error) {
	return target(inst.Src1, inst)
}

// target is the place op names, with the index of inst when it is memory.
func target(op asm.Operand, inst asm.Instruction) (place, error) {
	p, err := operand(op)
	if err != nil || inst.Src2 == nil {
		return p, err
	}
	index, ok := integer(inst.Src2)
	scale, isScale := inst.Src3.(asm.Imm)
	if _, valid := scales[int64(scale)]; !p.memory || !ok || !isScale || !valid || index.Width() != asm.Width64 || index.ID() == RSP.ID() {
		return place{}, asm.ErrInvalidOperand
	}
	p.index, p.scale = index, int64(scale)
	return p, nil
}

// operand is the place op names: an integer register or memory.
func operand(op asm.Operand) (place, error) {
	if r, ok := integer(op); ok {
		return place{base: r}, nil
	}
	m, ok := op.(asm.Mem)
	if !ok {
		return place{}, asm.ErrInvalidOperand
	}
	base, ok := integer(m.Base)
	if !ok || base.Width() != asm.Width64 || m.Offset < math.MinInt32 || m.Offset > math.MaxInt32 {
		return place{}, asm.ErrInvalidOperand
	}
	return place{base: base, memory: true, offset: int32(m.Offset)}, nil
}

// width is the width of the register p names, or of a word in memory.
func (p place) width() asm.RegWidth {
	if p.memory {
		return asm.Width64
	}
	return p.base.Width()
}

// isTied reports whether inst names the destination register it reads in Src1
// too, or a destination in memory alone.
func isTied(inst asm.Instruction) bool {
	if _, ok := inst.Dst.(asm.PReg); ok {
		return inst.Src1 == inst.Dst
	}
	return inst.Src1 == nil
}

func integer(op asm.Operand) (asm.PReg, bool) {
	return bank(op, asm.RegTypeInt)
}

func floatPair(x, y asm.Operand) (asm.PReg, asm.PReg, bool) {
	a, okA := float(x)
	b, okB := float(y)
	return a, b, okA && okB
}

func float(op asm.Operand) (asm.PReg, bool) {
	return bank(op, asm.RegTypeFloat)
}

// bank is the register op names, and whether it is one of typ.
func bank(op asm.Operand, typ asm.RegType) (asm.PReg, bool) {
	r, ok := op.(asm.PReg)
	return r, ok && r.Type() == typ && r.ID() < 16 && (r.Width() == asm.Width32 || r.Width() == asm.Width64)
}

// scalar is the prefix of a scalar float instruction at r's width.
func scalar(r asm.PReg) byte {
	if r.Width() == asm.Width32 {
		return 0xF3
	}
	return 0xF2
}

// condition is the condition code op holds.
func condition(op asm.Operand) (uint16, error) {
	cond, ok := op.(asm.Imm)
	if !ok || cond < 0 || cond > 0xF {
		return 0, asm.ErrInvalidOperand
	}
	return uint16(cond), nil
}

// imm32 is the four bytes of imm at width: a 64-bit instruction sign-extends
// them, and a 32-bit one takes a signed or unsigned number.
func imm32(width asm.RegWidth, imm int64) ([]byte, error) {
	if imm < math.MinInt32 || imm > math.MaxUint32 || width == asm.Width64 && imm > math.MaxInt32 {
		return nil, asm.ErrInvalidOperand
	}
	return binary.LittleEndian.AppendUint32(nil, uint32(imm)), nil
}
