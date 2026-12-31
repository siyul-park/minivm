package arm64

import (
	"slices"

	"github.com/siyul-park/minivm/internal/asm"
)

// Arch is the ARM64 assembler architecture.
type Arch struct{}

// skipDisp skips the single 4-byte B after the inverted conditional branch.
const skipDisp = 8

// ints are the allocatable general registers: all but the intra-procedure
// scratch registers X16 and X17, the platform register X18, FP, and LR. A
// caller reserves whatever its own runtime pins.
var ints = []asm.PReg{
	X0, X1, X2, X3, X4, X5, X6, X7, X8, X9, X10, X11, X12, X13, X14, X15,
	X19, X20, X21, X22, X23, X24, X25, X26, X27, X28,
}

// floats are all scalar floating-point registers.
var floats = []asm.PReg{
	D0, D1, D2, D3, D4, D5, D6, D7, D8, D9, D10, D11, D12, D13, D14, D15,
	D16, D17, D18, D19, D20, D21, D22, D23, D24, D25, D26, D27, D28, D29, D30, D31,
}

var _ asm.Arch = Arch{}

// New returns the ARM64 assembler architecture.
func New() Arch {
	return Arch{}
}

// Writes reports whether an instruction writes its destination.
func (a Arch) Writes(inst asm.Instruction) bool {
	switch Op(inst.Op) {
	case OpSTR, OpSTRB, OpSTRW, OpSTRR, OpSTRBR, OpSTRWR, OpSTP,
		OpCMP, OpCMPI, OpCMNI, OpTSTI, OpFCMP:
		return false
	default:
		return inst.Dst != nil && a.Flow(inst) == asm.FlowNext
	}
}

// Copy reports the registers of a MOV or FMOV between registers of one bank
// and width, or of a MOVW, which narrows an X register into a W register: the
// W register takes the low word and its high half is unspecified. A move that
// widens or changes bank converts, and is not a copy.
func (a Arch) Copy(inst asm.Instruction) (dst, src asm.Reg, ok bool) {
	op := Op(inst.Op)
	if op != OpMOV && op != OpMOVW && op != OpFMOV {
		return nil, nil, false
	}
	dst, isDst := inst.Dst.(asm.Reg)
	src, isSrc := inst.Src1.(asm.Reg)
	if !isDst || !isSrc || dst.Type() != src.Type() {
		return nil, nil, false
	}
	if op == OpMOVW {
		ok = dst.Width() == asm.Width32 && src.Width() == asm.Width64
	} else {
		ok = dst.Width() == src.Width()
	}
	if !ok {
		return nil, nil, false
	}
	return dst, src, true
}

// Flow reports how control leaves an instruction.
func (a Arch) Flow(inst asm.Instruction) asm.Flow {
	switch Op(inst.Op) {
	case OpB:
		return asm.FlowJump
	case OpBL, OpBLR:
		return asm.FlowCall
	case OpBR, OpRET, OpBRK:
		return asm.FlowEnd
	case OpCBZ, OpCBNZ, OpBCOND:
		return asm.FlowBranch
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
	if r.Type() == asm.RegTypeInt && r.Width() == asm.Width32 {
		return STRW(r, SP, int16(8*slot))
	}
	return STR(r, SP, int16(8*slot))
}

// Reload loads r from spill slot n. A 32-bit spill still reloads through
// the register's own width: a W load zero-extends the stored low word, so
// the stale high half of the 8-byte slot is never read.
func (a Arch) Reload(r asm.Reg, slot int) asm.Instruction {
	return LDR(r, SP, int16(8*slot))
}

// Relax rewrites an ARM64 conditional label branch that is out of range.
// Out-of-range branches become an inverted skip plus an unconditional B.
func (a Arch) Relax(inst asm.Instruction, disp int64) ([]asm.Instruction, bool) {
	skip := asm.Instruction{Op: inst.Op, Src1: inst.Src1, Src2: asm.Imm(skipDisp)}
	switch Op(inst.Op) {
	case OpCBZ:
		skip.Op = uint16(OpCBNZ)
	case OpCBNZ:
		skip.Op = uint16(OpCBZ)
	case OpBCOND:
		// The lowest bit of a condition code inverts it.
		cond, _ := inst.Src1.(asm.Imm)
		skip.Src1 = cond ^ 1
	default:
		return nil, false
	}
	lbl, ok := inst.Src2.(asm.Label)
	if !ok || checkBranchOffset(Op(inst.Op), disp, 19) == nil {
		return nil, false
	}

	bDisp := disp
	if disp < 0 {
		bDisp -= 4
	}
	if checkBranchOffset(OpB, bDisp, 26) != nil {
		return nil, false
	}
	return []asm.Instruction{skip, BLabel(lbl)}, true
}
