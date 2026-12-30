package arm64

import "github.com/siyul-park/minivm/internal/asm"

// Op identifies an ARM64 instruction opcode.
type Op uint16

// ARM64 instruction opcodes.
const (
	// Arithmetic
	OpADD Op = iota
	OpADDI
	OpADDS
	OpSUB
	OpSUBI
	OpSUBS
	OpSUBSI
	OpNEG
	OpMUL
	OpMADD
	OpMSUB
	OpSMULH
	OpSMULL
	OpUMULH
	OpUMULL
	OpSDIV
	OpUDIV

	// Bitwise / Shift
	OpAND
	OpANDI
	OpORR
	OpORRI
	OpEOR
	OpEORI
	OpTSTI
	OpLSL
	OpLSR
	OpASR
	OpROR
	OpLSLI
	OpLSRI
	OpASRI
	OpSBFX
	OpCLZ
	OpRBIT
	OpREV

	// Sign/Zero extend
	OpSXTB
	OpSXTH
	OpSXTW
	OpUXTB
	OpUXTW

	// Move
	OpMOV
	OpMOVW
	OpMOVZ
	OpMOVK
	OpMOVN

	// Compare
	OpCMP
	OpCMPI
	OpCMNI

	// Load / Store (64-bit)
	OpLDR
	OpSTR

	// Load / Store (8-bit)
	OpLDRB
	OpLDRSB
	OpSTRB

	// Load / Store (16-bit)
	OpLDRH

	// Load / Store (32-bit)
	OpSTRW

	// Load / Store register-offset
	OpLDRR
	OpLDRBR
	OpLDRSBR
	OpSTRR
	OpSTRBR
	OpSTRWR

	// Load / Store pair
	OpSTP

	// Float convert
	OpSCVTF
	OpUCVTF
	OpFCVTZS
	OpFCVTZU
	OpFCVT

	// Float arithmetic
	OpFADD
	OpFSUB
	OpFMUL
	OpFDIV
	OpFMIN
	OpFMAX

	// Float unary
	OpFABS
	OpFNEG
	OpFSQRT
	OpFRINTN
	OpFRINTM
	OpFRINTP
	OpFRINTZ

	// SIMD (fixed 8B arrangement)
	OpCNT
	OpADDV

	// Float move / compare
	OpFMOV
	OpFCMP

	// Conditional select
	OpCSEL
	OpCSINC
	OpCSET
	OpFCSEL

	// Branch (unconditional / register)
	OpB
	OpBL
	OpBR
	OpBLR
	OpEXIT
	OpRET

	// Branch (compare-and-branch)
	OpCBZ
	OpCBNZ

	// Branch (test-and-branch)

	// Branch (conditional)
	OpBEQ
	OpBNE
	OpBLT
	OpBGT
	OpBLE
	OpBGE
	OpBMI
	OpBPL
	OpBVS
	OpBVC
	OpBHI
	OpBLS
	OpBCS
	OpBCC

	// System
	OpNOP
	OpUSE
	OpDEF
	OpBRK

	// PC-relative address and call-site marker
	OpADR
	OpMARK
)

// ARM64 condition codes.
const (
	CondEQ uint8 = 0x0
	CondNE uint8 = 0x1
	CondCS uint8 = 0x2
	CondCC uint8 = 0x3
	CondMI uint8 = 0x4
	CondPL uint8 = 0x5
	CondVS uint8 = 0x6
	CondVC uint8 = 0x7
	CondHI uint8 = 0x8
	CondLS uint8 = 0x9
	CondGE uint8 = 0xA
	CondLT uint8 = 0xB
	CondGT uint8 = 0xC
	CondLE uint8 = 0xD
)

// MarkMask and MarkBits identify a MARK's encoding: MOVK of a 64-bit
// register at shift 0 into XZR, whatever its immediate.
const (
	MarkMask = 0xFFE0001F
	MarkBits = 0xF280001F
)

// ADD returns an ARM64 instruction.
func ADD(dst, src1, src2 asm.Reg) asm.Instruction {
	return newReg3(OpADD, dst, src1, src2)
}

// ADDI returns an ARM64 instruction.
func ADDI(dst, src asm.Reg, i uint16) asm.Instruction {
	return newRegImm(OpADDI, dst, src, int64(i))
}

// ADDS returns an ARM64 instruction.
func ADDS(dst, src1, src2 asm.Reg) asm.Instruction {
	return newReg3(OpADDS, dst, src1, src2)
}

// SUB returns an ARM64 instruction.
func SUB(dst, src1, src2 asm.Reg) asm.Instruction {
	return newReg3(OpSUB, dst, src1, src2)
}

// SUBI returns an ARM64 instruction.
func SUBI(dst, src asm.Reg, i uint16) asm.Instruction {
	return newRegImm(OpSUBI, dst, src, int64(i))
}

// SUBS returns an ARM64 instruction.
func SUBS(dst, src1, src2 asm.Reg) asm.Instruction {
	return newReg3(OpSUBS, dst, src1, src2)
}

// SUBSI returns an ARM64 instruction.
func SUBSI(dst, src asm.Reg, i uint16) asm.Instruction {
	return newRegImm(OpSUBSI, dst, src, int64(i))
}

// NEG Xd, Xm  →  SUB Xd, XZR, Xm
func NEG(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpNEG, dst, src)
}

// MUL returns an ARM64 instruction.
func MUL(dst, src1, src2 asm.Reg) asm.Instruction {
	return newReg3(OpMUL, dst, src1, src2)
}

// SDIV returns an ARM64 instruction.
func SDIV(dst, src1, src2 asm.Reg) asm.Instruction {
	return newReg3(OpSDIV, dst, src1, src2)
}

// UDIV returns an ARM64 instruction.
func UDIV(dst, src1, src2 asm.Reg) asm.Instruction {
	return newReg3(OpUDIV, dst, src1, src2)
}

// MADD returns an ARM64 instruction.
func MADD(dst, src1, src2, acc asm.Reg) asm.Instruction {
	return newInst(OpMADD, regOperand(dst), regOperand(src1), regOperand(src2), regOperand(acc))
}

// MSUB returns an ARM64 instruction.
func MSUB(dst, src1, src2, acc asm.Reg) asm.Instruction {
	return newInst(OpMSUB, regOperand(dst), regOperand(src1), regOperand(src2), regOperand(acc))
}

// SMULH Xd, Xn, Xm  →  Xd = high 64 bits of the signed 128-bit product Xn*Xm
func SMULH(dst, src1, src2 asm.Reg) asm.Instruction {
	return newReg3(OpSMULH, dst, src1, src2)
}

// SMULL Xd, Wn, Wm  →  Xd = signed 64-bit product Wn*Wm
func SMULL(dst, src1, src2 asm.Reg) asm.Instruction {
	return newReg3(OpSMULL, dst, src1, src2)
}

// UMULH Xd, Xn, Xm  →  Xd = high 64 bits of the unsigned 128-bit product Xn*Xm
func UMULH(dst, src1, src2 asm.Reg) asm.Instruction {
	return newReg3(OpUMULH, dst, src1, src2)
}

// UMULL Xd, Wn, Wm  →  Xd = unsigned 64-bit product Wn*Wm
func UMULL(dst, src1, src2 asm.Reg) asm.Instruction {
	return newReg3(OpUMULL, dst, src1, src2)
}

// AND returns an ARM64 instruction.
func AND(dst, src1, src2 asm.Reg) asm.Instruction {
	return newReg3(OpAND, dst, src1, src2)
}

// ANDI returns an ARM64 instruction.
func ANDI(dst, src asm.Reg, mask uint64) asm.Instruction {
	return newRegImm(OpANDI, dst, src, int64(mask))
}

// ORR returns an ARM64 instruction.
func ORR(dst, src1, src2 asm.Reg) asm.Instruction {
	return newReg3(OpORR, dst, src1, src2)
}

// ORRI returns an ARM64 instruction.
func ORRI(dst, src asm.Reg, mask uint64) asm.Instruction {
	return newRegImm(OpORRI, dst, src, int64(mask))
}

// EOR returns an ARM64 instruction.
func EOR(dst, src1, src2 asm.Reg) asm.Instruction {
	return newReg3(OpEOR, dst, src1, src2)
}

// EORI returns an ARM64 instruction.
func EORI(dst, src asm.Reg, mask uint64) asm.Instruction {
	return newRegImm(OpEORI, dst, src, int64(mask))
}

// TSTI returns an ARM64 instruction.
func TSTI(src asm.Reg, mask uint64) asm.Instruction {
	return newCmpImm(OpTSTI, src, int64(mask))
}

// LSL returns an ARM64 instruction.
func LSL(dst, src1, src2 asm.Reg) asm.Instruction {
	return newReg3(OpLSL, dst, src1, src2)
}

// LSR returns an ARM64 instruction.
func LSR(dst, src1, src2 asm.Reg) asm.Instruction {
	return newReg3(OpLSR, dst, src1, src2)
}

// ASR returns an ARM64 instruction.
func ASR(dst, src1, src2 asm.Reg) asm.Instruction {
	return newReg3(OpASR, dst, src1, src2)
}

// ROR returns an ARM64 instruction.
func ROR(dst, src1, src2 asm.Reg) asm.Instruction {
	return newReg3(OpROR, dst, src1, src2)
}

// LSLI returns an ARM64 instruction.
func LSLI(dst, src asm.Reg, shift uint8) asm.Instruction {
	return newRegImm(OpLSLI, dst, src, int64(shift))
}

// LSRI returns an ARM64 instruction.
func LSRI(dst, src asm.Reg, shift uint8) asm.Instruction {
	return newRegImm(OpLSRI, dst, src, int64(shift))
}

// ASRI returns an ARM64 instruction.
func ASRI(dst, src asm.Reg, shift uint8) asm.Instruction {
	return newRegImm(OpASRI, dst, src, int64(shift))
}

// SBFX extracts a bitfield and sign-extends it.
func SBFX(dst, src asm.Reg, lsb, width uint8) asm.Instruction {
	return newInst(OpSBFX, regOperand(dst), regOperand(src), imm(int64(lsb)), imm(int64(width)))
}

// CLZ returns an ARM64 instruction.
func CLZ(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpCLZ, dst, src)
}

// RBIT returns an ARM64 instruction.
func RBIT(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpRBIT, dst, src)
}

// REV returns an ARM64 instruction.
func REV(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpREV, dst, src)
}

// SXTB returns an ARM64 instruction.
func SXTB(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpSXTB, dst, src)
}

// SXTH returns an ARM64 instruction.
func SXTH(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpSXTH, dst, src)
}

// SXTW returns an ARM64 instruction.
func SXTW(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpSXTW, dst, src)
}

// UXTB returns an ARM64 instruction.
func UXTB(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpUXTB, dst, src)
}

// UXTW returns an ARM64 instruction.
func UXTW(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpUXTW, dst, src)
}

// MOV returns an ARM64 instruction.
func MOV(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpMOV, dst, src)
}

// MOVW returns an ARM64 instruction.
func MOVW(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpMOVW, dst, src)
}

// LDI returns the MOVZ and MOVK rows that load val.
func LDI(dst asm.Reg, val uint64) []asm.Instruction {
	if val == 0 {
		return []asm.Instruction{MOVZ(dst, 0, 0)}
	}

	insts := make([]asm.Instruction, 0, 4)
	for shift := uint8(0); shift <= 48; shift += 16 {
		part := uint16(val >> shift)
		if part == 0 {
			continue
		}
		if len(insts) == 0 {
			insts = append(insts, MOVZ(dst, part, shift))
			continue
		}
		insts = append(insts, MOVK(dst, part, shift))
	}
	return insts
}

// MOVZ dst, #imm, LSL #shift  — zero other bits
func MOVZ(dst asm.Reg, val uint16, shift uint8) asm.Instruction {
	return newInst(OpMOVZ, regOperand(dst), imm(int64(val)), imm(int64(shift)))
}

// MOVK dst, #imm, LSL #shift  — keep other bits
func MOVK(dst asm.Reg, val uint16, shift uint8) asm.Instruction {
	return newInst(OpMOVK, regOperand(dst), imm(int64(val)), imm(int64(shift)), regOperand(dst))
}

// MOVN dst, #imm, LSL #shift  — invert bits after shift
func MOVN(dst asm.Reg, val uint16, shift uint8) asm.Instruction {
	return newInst(OpMOVN, regOperand(dst), imm(int64(val)), imm(int64(shift)))
}

// CMP returns an ARM64 instruction.
func CMP(src1, src2 asm.Reg) asm.Instruction {
	return newCmp(OpCMP, src1, src2)
}

// CMPI returns an ARM64 instruction.
func CMPI(src asm.Reg, i uint16) asm.Instruction {
	return newCmpImm(OpCMPI, src, int64(i))
}

// CMNI returns an ARM64 instruction.
func CMNI(src asm.Reg, i uint16) asm.Instruction {
	return newCmpImm(OpCMNI, src, int64(i))
}

// LDR returns an ARM64 instruction.
func LDR(dst, base asm.Reg, offset int16) asm.Instruction {
	return newRegMem(OpLDR, dst, base, int64(offset))
}

// STR returns an ARM64 instruction.
func STR(src, base asm.Reg, offset int16) asm.Instruction {
	return newMemReg(OpSTR, src, base, int64(offset))
}

// LDRB returns an ARM64 instruction.
func LDRB(dst, base asm.Reg, offset int16) asm.Instruction {
	return newRegMem(OpLDRB, dst, base, int64(offset))
}

// LDRSB returns an ARM64 instruction.
func LDRSB(dst, base asm.Reg, offset int16) asm.Instruction {
	return newRegMem(OpLDRSB, dst, base, int64(offset))
}

// STRB returns an ARM64 instruction.
func STRB(src, base asm.Reg, offset int16) asm.Instruction {
	return newMemReg(OpSTRB, src, base, int64(offset))
}

// LDRH returns an ARM64 instruction.
func LDRH(dst, base asm.Reg, offset int16) asm.Instruction {
	return newRegMem(OpLDRH, dst, base, int64(offset))
}

// STRW returns an ARM64 instruction.
func STRW(src, base asm.Reg, offset int16) asm.Instruction {
	return newMemReg(OpSTRW, src, base, int64(offset))
}

// LDRR loads dst from base plus index scaled by the access size, chosen by
// dst as LDR chooses it: W and S load 4 bytes, X and D 8.
func LDRR(dst, base, index asm.Reg) asm.Instruction {
	return newInst(OpLDRR, regOperand(dst), regOperand(base), regOperand(index))
}

// LDRBR zero-extends the byte at base plus index.
func LDRBR(dst, base, index asm.Reg) asm.Instruction {
	return newInst(OpLDRBR, regOperand(dst), regOperand(base), regOperand(index))
}

// LDRSBR sign-extends the byte at base plus index to dst's width.
func LDRSBR(dst, base, index asm.Reg) asm.Instruction {
	return newInst(OpLDRSBR, regOperand(dst), regOperand(base), regOperand(index))
}

// STRR stores src at base plus index scaled by the access size, chosen by
// src as STR chooses it: an integer stores 8 bytes, S 4, D 8.
func STRR(src, base, index asm.Reg) asm.Instruction {
	return newInst(OpSTRR, regOperand(base), regOperand(src), regOperand(index))
}

// STRBR stores src's low byte at base plus index.
func STRBR(src, base, index asm.Reg) asm.Instruction {
	return newInst(OpSTRBR, regOperand(base), regOperand(src), regOperand(index))
}

// STRWR stores src's low 4 bytes at base plus index scaled by 4.
func STRWR(src, base, index asm.Reg) asm.Instruction {
	return newInst(OpSTRWR, regOperand(base), regOperand(src), regOperand(index))
}

// STP stores a 64-bit register pair; offset is in bytes and encodes as offset/8.
func STP(src1, src2, base asm.Reg, offset int16) asm.Instruction {
	return newInst(OpSTP,
		asm.Mem(regOperand(base), int64(offset)),
		regOperand(src1),
		regOperand(src2),
	)
}

// SCVTF returns an ARM64 instruction.
func SCVTF(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpSCVTF, dst, src)
}

// UCVTF returns an ARM64 instruction.
func UCVTF(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpUCVTF, dst, src)
}

// FCVTZS returns an ARM64 instruction.
func FCVTZS(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpFCVTZS, dst, src)
}

// FCVTZU returns an ARM64 instruction.
func FCVTZU(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpFCVTZU, dst, src)
}

// FCVT — convert between float precisions (single↔double)
func FCVT(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpFCVT, dst, src)
}

// FADD returns an ARM64 instruction.
func FADD(dst, src1, src2 asm.Reg) asm.Instruction {
	return newReg3(OpFADD, dst, src1, src2)
}

// FSUB returns an ARM64 instruction.
func FSUB(dst, src1, src2 asm.Reg) asm.Instruction {
	return newReg3(OpFSUB, dst, src1, src2)
}

// FMUL returns an ARM64 instruction.
func FMUL(dst, src1, src2 asm.Reg) asm.Instruction {
	return newReg3(OpFMUL, dst, src1, src2)
}

// FDIV returns an ARM64 instruction.
func FDIV(dst, src1, src2 asm.Reg) asm.Instruction {
	return newReg3(OpFDIV, dst, src1, src2)
}

// FMIN returns an ARM64 instruction.
func FMIN(dst, src1, src2 asm.Reg) asm.Instruction {
	return newReg3(OpFMIN, dst, src1, src2)
}

// FMAX returns an ARM64 instruction.
func FMAX(dst, src1, src2 asm.Reg) asm.Instruction {
	return newReg3(OpFMAX, dst, src1, src2)
}

// FABS returns an ARM64 instruction.
func FABS(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpFABS, dst, src)
}

// FNEG returns an ARM64 instruction.
func FNEG(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpFNEG, dst, src)
}

// FSQRT returns an ARM64 instruction.
func FSQRT(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpFSQRT, dst, src)
}

// FRINTN returns an ARM64 instruction.
func FRINTN(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpFRINTN, dst, src)
}

// FRINTM returns an ARM64 instruction.
func FRINTM(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpFRINTM, dst, src)
}

// FRINTP returns an ARM64 instruction.
func FRINTP(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpFRINTP, dst, src)
}

// FRINTZ returns an ARM64 instruction.
func FRINTZ(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpFRINTZ, dst, src)
}

// CNT is the ARM64 count instruction.
func CNT(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpCNT, dst, src)
}

// ADDV Bd, Vn.8B sums the 8 byte lanes into the low byte of dst.
func ADDV(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpADDV, dst, src)
}

// FMOV returns an ARM64 instruction.
func FMOV(dst, src asm.Reg) asm.Instruction {
	return newReg2(OpFMOV, dst, src)
}

// FCMP Dn, Dm — sets FP flags, no destination
func FCMP(src1, src2 asm.Reg) asm.Instruction {
	return newCmp(OpFCMP, src1, src2)
}

// CSEL Xd, Xn, Xm, cond  — Xd = cond ? Xn : Xm  (cond encoded in Src2 upper bits)
func CSEL(dst, trueReg, falseReg asm.Reg, cond uint8) asm.Instruction {
	return newInst(OpCSEL, regOperand(dst), regOperand(trueReg), asm.ImmOperand{Value: int64(cond)}, regOperand(falseReg))
}

// CSINC returns an ARM64 instruction.
func CSINC(dst, trueReg, falseReg asm.Reg, cond uint8) asm.Instruction {
	return newInst(OpCSINC, regOperand(dst), regOperand(trueReg), imm(int64(cond)), regOperand(falseReg))
}

// CSET Xd, cond  — Xd = cond ? 1 : 0
func CSET(dst asm.Reg, cond uint8) asm.Instruction {
	return newInst(OpCSET, regOperand(dst), imm(int64(cond)))
}

// FCSEL selects between floating-point registers using the condition flags.
func FCSEL(dst, trueReg, falseReg asm.Reg, cond uint8) asm.Instruction {
	return newInst(OpFCSEL, regOperand(dst), regOperand(trueReg), imm(int64(cond)), regOperand(falseReg))
}

// B returns an ARM64 instruction.
func B(offset int32) asm.Instruction {
	return newBranch(OpB, int64(offset))
}

// BR returns an ARM64 instruction.
func BR(reg asm.Reg) asm.Instruction {
	return newReg1(OpBR, reg)
}

// BLR returns an ARM64 instruction.
func BLR(reg asm.Reg) asm.Instruction {
	return newReg1(OpBLR, reg)
}

// EXIT calls a stub that preserves every register the allocator assigns; it
// encodes exactly as BLR but never clobbers or forces a spill.
func EXIT(reg asm.Reg) asm.Instruction {
	return newReg1(OpEXIT, reg)
}

// RET returns an ARM64 instruction.
func RET() asm.Instruction {
	return newInst(OpRET, nil)
}

// BLabel branches to id; Build resolves the displacement.
func BLabel(id asm.Label) asm.Instruction {
	return asm.Instruction{Op: uint16(OpB), Src2: asm.LabelOperand{ID: id}}
}

// BLLabel calls id; Build resolves the displacement.
func BLLabel(id asm.Label) asm.Instruction {
	return asm.Instruction{Op: uint16(OpBL), Src2: asm.LabelOperand{ID: id}}
}

// BCondLabel branches to id when condOp, one of the conditional branch
// opcodes, holds; Build resolves the displacement.
func BCondLabel(condOp Op, id asm.Label) asm.Instruction {
	return asm.Instruction{Op: uint16(condOp), Src2: asm.LabelOperand{ID: id}}
}

// CBZLabel is CBZ to id; Build resolves the displacement.
func CBZLabel(reg asm.Reg, id asm.Label) asm.Instruction {
	return branchLabel(OpCBZ, reg, id)
}

// CBNZLabel is CBNZ to id; Build resolves the displacement.
func CBNZLabel(reg asm.Reg, id asm.Label) asm.Instruction {
	return branchLabel(OpCBNZ, reg, id)
}

// NOP returns an ARM64 instruction.
func NOP() asm.Instruction {
	return newInst(OpNOP, nil)
}

// USE reads src and encodes nothing: it keeps a value live up to its row.
func USE(src asm.Reg) asm.Instruction {
	return newReg1(OpUSE, src)
}

// DEF marks reg written here and encodes nothing: the dual of USE, for a
// physical result register (X0/X1) a call convention defines rather than an
// instruction operand, such as BL/BLR's register-convention result.
func DEF(reg asm.Reg) asm.Instruction {
	return newInst(OpDEF, regOperand(reg))
}

// BRK #imm — software breakpoint
func BRK(imm16 uint16) asm.Instruction {
	return newInst(OpBRK, nil, nil, imm(int64(imm16)))
}

// ADRLabel loads the address of id into dst; Build resolves the
// displacement, within ±1 MiB.
func ADRLabel(dst asm.Reg, id asm.Label) asm.Instruction {
	return asm.Instruction{Op: uint16(OpADR), Dst: regOperand(dst), Src2: asm.LabelOperand{ID: id}}
}

// MARK is MOVK XZR, #n, a no-op whose immediate n is id's word offset from
// the instruction: a call site's marker, which names its unwind pad at id,
// later in the code by less than 256 KiB. Nothing but MARK and MARKImm emits
// MOVK XZR, so a word whose bits under MarkMask are MarkBits is a MARK.
func MARK(id asm.Label) asm.Instruction {
	return asm.Instruction{Op: uint16(OpMARK), Src2: asm.LabelOperand{ID: id}}
}

// MARKImm is a MARK that carries n, naming no label.
func MARKImm(n uint16) asm.Instruction {
	return asm.Instruction{Op: uint16(OpMARK), Src2: asm.Imm(4 * int64(n))}
}

func branchLabel(op Op, reg asm.Reg, id asm.Label) asm.Instruction {
	return asm.Instruction{Op: uint16(op), Src1: regOperand(reg), Src2: asm.LabelOperand{ID: id}}
}

func newReg3(op Op, dst, src1, src2 asm.Reg) asm.Instruction {
	return newInst(op, regOperand(dst), regOperand(src1), regOperand(src2))
}

func newReg2(op Op, dst, src asm.Reg) asm.Instruction {
	return newInst(op, regOperand(dst), regOperand(src))
}

func newReg1(op Op, reg asm.Reg) asm.Instruction {
	return newInst(op, nil, regOperand(reg))
}

func newRegImm(op Op, dst, src asm.Reg, v int64) asm.Instruction {
	return newInst(op, regOperand(dst), regOperand(src), imm(v))
}

func newRegMem(op Op, dst, base asm.Reg, offset int64) asm.Instruction {
	return newInst(op, regOperand(dst), asm.Mem(regOperand(base), offset))
}

func newMemReg(op Op, src, base asm.Reg, offset int64) asm.Instruction {
	return newInst(op, asm.Mem(regOperand(base), offset), regOperand(src))
}

func newCmp(op Op, src1, src2 asm.Reg) asm.Instruction {
	return newInst(op, nil, regOperand(src1), regOperand(src2))
}

func newCmpImm(op Op, src asm.Reg, v int64) asm.Instruction {
	return newInst(op, nil, regOperand(src), imm(v))
}

func newBranch(op Op, offset int64) asm.Instruction {
	return newInst(op, nil, nil, imm(offset))
}

func newInst(op Op, dst asm.Operand, srcs ...asm.Operand) asm.Instruction {
	var src1, src2, src3 asm.Operand
	if len(srcs) > 0 {
		src1 = srcs[0]
	}
	if len(srcs) > 1 {
		src2 = srcs[1]
	}
	if len(srcs) > 2 {
		src3 = srcs[2]
	}
	return asm.Instruction{Op: uint16(op), Dst: dst, Src1: src1, Src2: src2, Src3: src3}
}

func regOperand(reg asm.Reg) asm.Operand {
	switch r := reg.(type) {
	case asm.PReg:
		return asm.Physical(r)
	case asm.VReg:
		return asm.Virtual(r)
	default:
		panic("unsupported register type")
	}
}

func imm(v int64) asm.Operand {
	return asm.ImmOperand{Value: v}
}
