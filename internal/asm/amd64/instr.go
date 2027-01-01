package amd64

import "github.com/siyul-park/minivm/internal/asm"

// Op identifies an x86-64 instruction. An instruction whose operand size or
// bank follows from its registers is one Op: ADDF is ADDSS or ADDSD.
type Op uint16

// x86-64 instruction opcodes.
const (
	// Move
	OpMOV Op = iota
	OpMOVL
	OpMOVB
	OpMOVI
	OpMOVZXB
	OpMOVZXW
	OpMOVSXB
	OpMOVSXW
	OpMOVSXD
	OpMOVF
	OpLEA

	// Arithmetic
	OpADD
	OpSUB
	OpIMUL
	OpNEG
	OpCQO
	OpMUL
	OpMULH
	OpDIV
	OpREM
	OpIDIV
	OpIREM

	// Bitwise / Shift
	OpAND
	OpOR
	OpXOR
	OpSHL
	OpSHR
	OpSAR
	OpROL
	OpROR
	OpBSF
	OpBSR
	OpBSWAP

	// Compare / Select
	OpCMP
	OpTEST
	OpSETCC
	OpCMOVCC

	// Float
	OpADDF
	OpSUBF
	OpMULF
	OpDIVF
	OpMINF
	OpMAXF
	OpSQRTF
	OpUCOMIF
	OpANDPS
	OpANDNPS
	OpORPS
	OpXORPS
	OpCVTSI2F
	OpCVTTF2SI
	OpCVTF2F

	// Control
	OpJMP
	OpJCC
	OpCALL
	OpEXIT
	OpRET
	OpUD2

	// Allocation and code markers
	OpUSE
	OpDEF
	OpMARK
)

// x86-64 condition codes. The lowest bit of one inverts it.
const (
	CondO  uint8 = 0x0
	CondNO uint8 = 0x1
	CondB  uint8 = 0x2
	CondAE uint8 = 0x3
	CondE  uint8 = 0x4
	CondNE uint8 = 0x5
	CondBE uint8 = 0x6
	CondA  uint8 = 0x7
	CondS  uint8 = 0x8
	CondNS uint8 = 0x9
	CondP  uint8 = 0xA
	CondNP uint8 = 0xB
	CondL  uint8 = 0xC
	CondGE uint8 = 0xD
	CondLE uint8 = 0xE
	CondG  uint8 = 0xF
)

// MarkBits are the first three bytes of a MARK, little-endian, which its 32
// bits follow: NOP of a memory operand at RAX plus them.
const MarkBits = 0x801F0F

// MOV copies between integer registers, or between one and memory, at the
// register's width. A 64-bit immediate move to memory sign-extends 32 bits.
func MOV(dst, src asm.Operand) asm.Instruction {
	return asm.Instruction{Op: uint16(OpMOV), Dst: dst, Src1: src}
}

// MOVL copies the low 32 bits whatever width its registers have; a 64-bit
// destination register is zero-extended.
func MOVL(dst, src asm.Operand) asm.Instruction {
	return asm.Instruction{Op: uint16(OpMOVL), Dst: dst, Src1: src}
}

// MOVB stores the low byte of a register, or an immediate one.
func MOVB(dst asm.Mem, src asm.Operand) asm.Instruction {
	return asm.Instruction{Op: uint16(OpMOVB), Dst: dst, Src1: src}
}

// MOVI loads an immediate in the shortest form that leaves the flags alone.
func MOVI(dst asm.Reg, imm int64) asm.Instruction {
	return asm.Instruction{Op: uint16(OpMOVI), Dst: dst, Src1: asm.Imm(imm)}
}

// MOVZXB zero-extends a byte of a register or memory.
func MOVZXB(dst asm.Reg, src asm.Operand) asm.Instruction {
	return asm.Instruction{Op: uint16(OpMOVZXB), Dst: dst, Src1: src}
}

// MOVZXW zero-extends 16 bits of a register or memory.
func MOVZXW(dst asm.Reg, src asm.Operand) asm.Instruction {
	return asm.Instruction{Op: uint16(OpMOVZXW), Dst: dst, Src1: src}
}

// MOVSXB sign-extends a byte of a register or memory.
func MOVSXB(dst asm.Reg, src asm.Operand) asm.Instruction {
	return asm.Instruction{Op: uint16(OpMOVSXB), Dst: dst, Src1: src}
}

// MOVSXW sign-extends 16 bits of a register or memory.
func MOVSXW(dst asm.Reg, src asm.Operand) asm.Instruction {
	return asm.Instruction{Op: uint16(OpMOVSXW), Dst: dst, Src1: src}
}

// MOVSXD sign-extends 32 bits of a register or memory to 64.
func MOVSXD(dst asm.Reg, src asm.Operand) asm.Instruction {
	return asm.Instruction{Op: uint16(OpMOVSXD), Dst: dst, Src1: src}
}

// MOVF copies between float registers, between one and memory, or the bits of
// a value between the banks: those of a single go to and from the low half of a
// 64-bit integer register, whose high half they clear.
func MOVF(dst, src asm.Operand) asm.Instruction {
	return asm.Instruction{Op: uint16(OpMOVF), Dst: dst, Src1: src}
}

// LEA computes the address of src, a memory operand or a label.
func LEA(dst asm.Reg, src asm.Operand) asm.Instruction {
	if _, ok := src.(asm.Label); ok {
		return asm.Instruction{Op: uint16(OpLEA), Dst: dst, Src2: src}
	}
	return asm.Instruction{Op: uint16(OpLEA), Dst: dst, Src1: src}
}

// Index adds index*scale to the address of inst, a move or LEA of one memory
// operand; scale is 1, 2, 4 or 8.
func Index(inst asm.Instruction, index asm.Reg, scale int) asm.Instruction {
	inst.Src2, inst.Src3 = index, asm.Imm(scale)
	return inst
}

// ADD adds src, a register, memory or immediate, to dst.
func ADD(dst, src asm.Operand) asm.Instruction {
	return tied(OpADD, dst, src)
}

// SUB subtracts src from dst.
func SUB(dst, src asm.Operand) asm.Instruction {
	return tied(OpSUB, dst, src)
}

// IMUL multiplies dst by src, a register or memory; the overflow flag reports
// a signed product that does not fit dst.
func IMUL(dst asm.Reg, src asm.Operand) asm.Instruction {
	return tied(OpIMUL, dst, src)
}

// NEG negates dst.
func NEG(dst asm.Reg) asm.Instruction {
	return tied(OpNEG, dst, nil)
}

// CQO fills RDX with the sign of RAX, or EDX with the sign of EAX, by the
// width of its registers: the dividend IDIV and IREM read.
func CQO(high, low asm.PReg) asm.Instruction {
	return asm.Instruction{Op: uint16(OpCQO), Dst: high, Src1: low}
}

// MUL leaves in RAX the low half of RAX*src, unsigned, and the overflow flag
// set when the high half, which it leaves in RDX, is not zero. RDX must be
// defined before it, as for every row that clobbers one.
func MUL(src asm.Reg) asm.Instruction {
	return accumulator(OpMUL, RAX, src)
}

// MULH is MUL with the high half, in RDX, as its result.
func MULH(src asm.Reg) asm.Instruction {
	return accumulator(OpMULH, RDX, src)
}

// DIV leaves in RAX the quotient of RDX:RAX by src, unsigned, and clobbers
// RDX. It faults when src is zero or the quotient does not fit.
func DIV(src asm.Reg) asm.Instruction {
	return accumulator(OpDIV, RAX, src)
}

// REM is DIV with the remainder, in RDX, as its result.
func REM(src asm.Reg) asm.Instruction {
	return accumulator(OpREM, RDX, src)
}

// IDIV is DIV of signed numbers, which also faults on the least one over -1.
func IDIV(src asm.Reg) asm.Instruction {
	return accumulator(OpIDIV, RAX, src)
}

// IREM is IDIV with the remainder, in RDX, as its result.
func IREM(src asm.Reg) asm.Instruction {
	return accumulator(OpIREM, RDX, src)
}

// AND sets dst to the bits it shares with src.
func AND(dst, src asm.Operand) asm.Instruction {
	return tied(OpAND, dst, src)
}

// OR adds the bits of src to dst.
func OR(dst, src asm.Operand) asm.Instruction {
	return tied(OpOR, dst, src)
}

// XOR flips the bits of src in dst.
func XOR(dst, src asm.Operand) asm.Instruction {
	return tied(OpXOR, dst, src)
}

// SHL shifts dst left by count: an immediate, or RCX modulo dst's width.
func SHL(dst asm.Reg, count asm.Operand) asm.Instruction {
	return tied(OpSHL, dst, count)
}

// SHR shifts dst right by count, filling with zeros.
func SHR(dst asm.Reg, count asm.Operand) asm.Instruction {
	return tied(OpSHR, dst, count)
}

// SAR shifts dst right by count, filling with the sign.
func SAR(dst asm.Reg, count asm.Operand) asm.Instruction {
	return tied(OpSAR, dst, count)
}

// ROL rotates dst left by count.
func ROL(dst asm.Reg, count asm.Operand) asm.Instruction {
	return tied(OpROL, dst, count)
}

// ROR rotates dst right by count.
func ROR(dst asm.Reg, count asm.Operand) asm.Instruction {
	return tied(OpROR, dst, count)
}

// BSF finds the lowest set bit of src. A zero src sets the zero flag and
// leaves dst undefined.
func BSF(dst, src asm.Reg) asm.Instruction {
	return asm.Instruction{Op: uint16(OpBSF), Dst: dst, Src1: src}
}

// BSR finds the highest set bit of src, as BSF the lowest.
func BSR(dst, src asm.Reg) asm.Instruction {
	return asm.Instruction{Op: uint16(OpBSR), Dst: dst, Src1: src}
}

// BSWAP reverses the bytes of dst.
func BSWAP(dst asm.Reg) asm.Instruction {
	return tied(OpBSWAP, dst, nil)
}

// CMP sets the flags of x-y.
func CMP(x, y asm.Operand) asm.Instruction {
	return asm.Instruction{Op: uint16(OpCMP), Src1: x, Src2: y}
}

// TEST sets the flags of the bits x and y share.
func TEST(x, y asm.Operand) asm.Instruction {
	return asm.Instruction{Op: uint16(OpTEST), Src1: x, Src2: y}
}

// SETCC sets the low byte of dst to whether cond holds and leaves the rest of
// it undefined.
func SETCC(dst asm.Reg, cond uint8) asm.Instruction {
	return asm.Instruction{Op: uint16(OpSETCC), Dst: dst, Src1: asm.Imm(cond)}
}

// CMOVCC replaces dst by src when cond holds.
func CMOVCC(dst asm.Reg, src asm.Operand, cond uint8) asm.Instruction {
	inst := tied(OpCMOVCC, dst, src)
	inst.Src3 = asm.Imm(cond)
	return inst
}

// ADDF adds src, a float register, to dst.
func ADDF(dst, src asm.Reg) asm.Instruction {
	return tied(OpADDF, dst, src)
}

// SUBF subtracts src from dst.
func SUBF(dst, src asm.Reg) asm.Instruction {
	return tied(OpSUBF, dst, src)
}

// MULF multiplies dst by src.
func MULF(dst, src asm.Reg) asm.Instruction {
	return tied(OpMULF, dst, src)
}

// DIVF divides dst by src.
func DIVF(dst, src asm.Reg) asm.Instruction {
	return tied(OpDIVF, dst, src)
}

// MINF keeps dst when it is less than src and takes src otherwise, so when
// either is NaN or both are zero.
func MINF(dst, src asm.Reg) asm.Instruction {
	return tied(OpMINF, dst, src)
}

// MAXF keeps dst when it is greater than src and takes src otherwise, so when
// either is NaN or both are zero.
func MAXF(dst, src asm.Reg) asm.Instruction {
	return tied(OpMAXF, dst, src)
}

// SQRTF sets dst to the square root of src.
func SQRTF(dst, src asm.Reg) asm.Instruction {
	return asm.Instruction{Op: uint16(OpSQRTF), Dst: dst, Src1: src}
}

// UCOMIF compares x with y as unsigned numbers compare: CondA, CondB and
// CondE. An unordered pair sets CondB, CondE and CondP.
func UCOMIF(x, y asm.Reg) asm.Instruction {
	return asm.Instruction{Op: uint16(OpUCOMIF), Src1: x, Src2: y}
}

// ANDPS sets dst to the bits it shares with src.
func ANDPS(dst, src asm.Reg) asm.Instruction {
	return tied(OpANDPS, dst, src)
}

// ANDNPS sets dst to the bits of src that dst lacks.
func ANDNPS(dst, src asm.Reg) asm.Instruction {
	return tied(OpANDNPS, dst, src)
}

// ORPS adds the bits of src to dst.
func ORPS(dst, src asm.Reg) asm.Instruction {
	return tied(OpORPS, dst, src)
}

// XORPS flips the bits of src in dst.
func XORPS(dst, src asm.Reg) asm.Instruction {
	return tied(OpXORPS, dst, src)
}

// CVTSI2F converts the signed integer src to dst's width.
func CVTSI2F(dst, src asm.Reg) asm.Instruction {
	return asm.Instruction{Op: uint16(OpCVTSI2F), Dst: dst, Src1: src}
}

// CVTTF2SI truncates src to a signed integer, the least one when src is NaN or
// outside dst's range.
func CVTTF2SI(dst, src asm.Reg) asm.Instruction {
	return asm.Instruction{Op: uint16(OpCVTTF2SI), Dst: dst, Src1: src}
}

// CVTF2F converts src to dst's other width.
func CVTF2F(dst, src asm.Reg) asm.Instruction {
	return asm.Instruction{Op: uint16(OpCVTF2F), Dst: dst, Src1: src}
}

// JMP goes to target: a label, a register or a word in memory.
func JMP(target asm.Operand) asm.Instruction {
	return transfer(OpJMP, target)
}

// JCC goes to target when cond holds.
func JCC(cond uint8, target asm.Label) asm.Instruction {
	return asm.Instruction{Op: uint16(OpJCC), Src1: asm.Imm(cond), Src2: target}
}

// CALL pushes its return address and goes to target, which keeps no register.
func CALL(target asm.Operand) asm.Instruction {
	return transfer(OpCALL, target)
}

// EXIT is CALL of a word in memory that names a routine which keeps every
// register.
func EXIT(target asm.Mem) asm.Instruction {
	return transfer(OpEXIT, target)
}

// RET returns to the address on top of the stack.
func RET() asm.Instruction {
	return asm.Instruction{Op: uint16(OpRET)}
}

// UD2 faults.
func UD2() asm.Instruction {
	return asm.Instruction{Op: uint16(OpUD2)}
}

// USE keeps r live up to here and encodes nothing.
func USE(r asm.Reg) asm.Instruction {
	return asm.Instruction{Op: uint16(OpUSE), Src1: r}
}

// DEF starts r's life here with no particular value and encodes nothing.
func DEF(r asm.Reg) asm.Instruction {
	return asm.Instruction{Op: uint16(OpDEF), Dst: r}
}

// MARK is a no-op that carries 32 bits: n, or a label's distance from the
// start of the MARK. Nothing but MARK emits the three bytes MarkBits.
func MARK(n asm.Operand) asm.Instruction {
	return asm.Instruction{Op: uint16(OpMARK), Src2: n}
}

// tied is an instruction that reads the destination it writes.
func tied(op Op, dst, src asm.Operand) asm.Instruction {
	inst := asm.Instruction{Op: uint16(op), Dst: dst, Src2: src}
	if _, ok := dst.(asm.Reg); ok {
		inst.Src1 = dst
	}
	return inst
}

// accumulator is a widening multiplication or a division of RDX:RAX by src,
// whose result is the half in dst.
func accumulator(op Op, dst asm.PReg, src asm.Reg) asm.Instruction {
	return asm.Instruction{Op: uint16(op), Dst: asm.NewPReg(dst.ID(), asm.RegTypeInt, src.Width()), Src1: RAX, Src2: src, Src3: RDX}
}

func transfer(op Op, target asm.Operand) asm.Instruction {
	if _, ok := target.(asm.Label); ok {
		return asm.Instruction{Op: uint16(op), Src2: target}
	}
	return asm.Instruction{Op: uint16(op), Src1: target}
}
