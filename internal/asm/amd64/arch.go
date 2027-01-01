package amd64

import (
	"slices"

	"github.com/siyul-park/minivm/internal/asm"
)

// Arch is the x86-64 assembler architecture. Its instructions name two
// operands: a destination an instruction also reads stands in both Dst and
// Src1, so a three-operand operation is a MOV and then the instruction.
type Arch struct{}

// ints are the allocatable general registers: all but the stack pointer. RAX,
// RDX and RCX, which division, widening multiplication and shifts name, come
// last. A caller reserves whatever its own runtime pins.
var ints = []asm.PReg{RSI, RDI, R8, R9, R10, R11, R12, R14, R15, RBP, RBX, R13, RAX, RDX, RCX}

// floats are all scalar floating-point registers.
var floats = []asm.PReg{X0, X1, X2, X3, X4, X5, X6, X7, X8, X9, X10, X11, X12, X13, X14, X15}

var _ asm.Arch = Arch{}

// New returns the x86-64 assembler architecture.
func New() Arch {
	return Arch{}
}

// Flush has nothing to do: x86-64 keeps instruction fetch coherent with
// writes.
func (a Arch) Flush([]byte) {}

// Writes reports whether an instruction writes its destination register; a
// destination in memory is an address it reads.
func (a Arch) Writes(inst asm.Instruction) bool {
	_, ok := inst.Dst.(asm.Reg)
	return ok
}

// Copy reports the registers of a MOV or MOVF between registers of one bank.
// A MOV into a 32-bit register from a 64-bit one takes the low word; a move
// that widens or changes bank converts, and is not a copy.
func (a Arch) Copy(inst asm.Instruction) (dst, src asm.Reg, ok bool) {
	if op := Op(inst.Op); op != OpMOV && op != OpMOVF {
		return nil, nil, false
	}
	dst, isDst := inst.Dst.(asm.Reg)
	src, isSrc := inst.Src1.(asm.Reg)
	if !isDst || !isSrc || dst.Type() != src.Type() || dst.Width() > src.Width() {
		return nil, nil, false
	}
	return dst, src, true
}

// Flow reports how control leaves an instruction.
func (a Arch) Flow(inst asm.Instruction) asm.Flow {
	_, label := inst.Src2.(asm.Label)
	switch Op(inst.Op) {
	case OpJMP:
		if label {
			return asm.FlowJump
		}
		return asm.FlowEnd
	case OpJCC:
		return asm.FlowBranch
	case OpCALL:
		return asm.FlowCall
	case OpRET, OpUD2:
		return asm.FlowEnd
	default:
		return asm.FlowNext
	}
}

// Registers lists the allocatable registers in preference order.
func (a Arch) Registers(typ asm.RegType) []asm.PReg {
	if typ == asm.RegTypeFloat {
		return slices.Clone(floats)
	}
	return slices.Clone(ints)
}

// Spill stores r into spill slot n.
func (a Arch) Spill(r asm.Reg, slot int) asm.Instruction {
	return move(r)(asm.Mem{Base: RSP, Offset: int64(8 * slot)}, r)
}

// Reload loads r from spill slot n. A 32-bit register reads back the low word
// Spill stored, never the stale high half of the 8-byte slot.
func (a Arch) Reload(r asm.Reg, slot int) asm.Instruction {
	return move(r)(r, asm.Mem{Base: RSP, Offset: int64(8 * slot)})
}

// Relax reports false: every label branch carries a 32-bit displacement.
func (a Arch) Relax(asm.Instruction, int64) ([]asm.Instruction, bool) {
	return nil, false
}

// move is the move of r's bank.
func move(r asm.Reg) func(dst, src asm.Operand) asm.Instruction {
	if r.Type() == asm.RegTypeFloat {
		return MOVF
	}
	return MOV
}
