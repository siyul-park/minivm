package asm

// Arch bundles everything an Assembler needs to target a specific
// architecture: how to encode its rows, how they move control, which
// registers a bank offers, how a register is parked in and recovered from the
// frame's spill area, and how a branch out of range is rewritten.
type Arch interface {
	Encoder() Encoder
	// Flush makes newly written code visible to instruction fetch.
	Flush(code []byte)
	// Flow reports how control leaves inst.
	Flow(inst Instruction) Flow
	// Writes reports whether inst writes its Dst rather than reads it; every
	// other operand is read. A row encodes at most one instruction, so it
	// reads before it writes and its result may take an operand's register. A
	// MemOperand is always read, whatever slot it sits in: its base register
	// is a use.
	Writes(inst Instruction) bool
	// Copy reports the destination and source of inst when it is a plain
	// register-to-register copy within one bank: dst takes src's value,
	// narrowed to dst's width, and bits of dst above its width are
	// unspecified, so dropping the copy when both land in one register
	// changes nothing.
	Copy(inst Instruction) (dst, src Reg, ok bool)
	// Registers lists the allocatable registers of one bank in preference
	// order, each at Width64; Build narrows the width to the value's own.
	Registers(typ RegType) []PReg
	// Spill stores r into spill slot and Reload loads it back, choosing the
	// access by r's bank and width. Slot n lives at byte offset 8n above SP:
	// the spill area is the lowest part of the frame, and SP does not move
	// between prologue and epilogue.
	Spill(r Reg, slot int) Instruction
	Reload(r Reg, slot int) Instruction
	// Relax inspects a PC-relative label-branch instruction and its
	// resolved byte displacement (target - instruction address). It
	// returns a replacement instruction sequence when disp does not fit
	// the immediate field encoded by inst, and false when inst is not a
	// label branch or the displacement already fits.
	Relax(inst Instruction, disp int64) ([]Instruction, bool)
}

// Encoder turns one architecture-neutral Instruction into its machine
// encoding. Implementations are pure.
type Encoder interface {
	Encode(inst Instruction) ([]byte, error)
}

// Flow is how control leaves a row.
type Flow uint8

const (
	// FlowNext falls through to the next row.
	FlowNext Flow = iota
	// FlowJump goes unconditionally to the Src2 label.
	FlowJump
	// FlowBranch goes to the Src2 label or falls through.
	FlowBranch
	// FlowCall falls through after clobbering every allocatable register.
	FlowCall
	// FlowEnd leaves the rows the allocator can see: a return, an indirect
	// jump, a trap.
	FlowEnd
)
