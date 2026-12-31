package asm

import "fmt"

// Operand is a parameter slot on an Instruction: a PReg, a VReg, an Imm, a
// Mem, a Label, or Slots.
type Operand interface {
	operand()
	String() string
}

// Imm is a signed 64-bit immediate.
type Imm int64

// Mem is a base register plus signed byte displacement.
type Mem struct {
	Base   Reg
	Offset int64
}

// Slots is the byte size of the spill area, known only once Build
// has allocated. A prologue subtracts it from SP where an immediate would
// go, and Build substitutes the value - a multiple of 16, possibly zero -
// before encoding. It stands only where an immediate stands, never as a
// memory base.
type Slots struct{}

// String returns the operand's assembly form.
func (i Imm) String() string {
	return fmt.Sprintf("#%d", int64(i))
}

// String returns the operand's assembly form.
func (m Mem) String() string {
	if m.Offset != 0 {
		return fmt.Sprintf("[%s, #%d]", m.Base, m.Offset)
	}
	return fmt.Sprintf("[%s]", m.Base)
}

// String returns the operand's assembly form.
func (Slots) String() string {
	return "#slots"
}

// String returns the operand's assembly form.
func (l Label) String() string {
	return fmt.Sprintf("label%d", int(l))
}

func (PReg) operand() {}

func (VReg) operand() {}

func (Imm) operand() {}

func (Mem) operand() {}

func (Label) operand() {}

func (Slots) operand() {}
