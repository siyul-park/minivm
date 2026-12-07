package arm64_test

import (
	"encoding/binary"
	"testing"

	"github.com/siyul-park/minivm/internal/asm"
	arm64 "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/stretchr/testify/require"
)

func TestEncoder_Encode(t *testing.T) {
	encoder := arm64.Encoder{}

	// A non-constant expression so int16(...) truncates at runtime instead
	// of failing to compile, matching what a caller could pass at runtime.
	outOfRangeScaledOffset := 4096
	outOfRangeOffset := int16(8 * outOfRangeScaledOffset)

	tests := []struct {
		name string
		inst asm.Instruction
		want any
	}{
		{"ADD X1,X2,X3", arm64.ADD(arm64.X1, arm64.X2, arm64.X3), 0x8B030041},
		{"ADD W1,W2,W3", arm64.ADD(arm64.W1, arm64.W2, arm64.W3), 0x0B030041},
		{"ADDS X1,X2,X3", arm64.ADDS(arm64.X1, arm64.X2, arm64.X3), 0xAB030041},
		{"SUB X1,X2,X3", arm64.SUB(arm64.X1, arm64.X2, arm64.X3), 0xCB030041},
		{"SUBS X1,X2,X3", arm64.SUBS(arm64.X1, arm64.X2, arm64.X3), 0xEB030041},
		{"MUL X1,X2,X3", arm64.MUL(arm64.X1, arm64.X2, arm64.X3), 0x9B037C41},
		{"MNEG X1,X2,X3", arm64.MNEG(arm64.X1, arm64.X2, arm64.X3), 0x9B03FC41},
		{"SMULH X0,X1,X2", arm64.SMULH(arm64.X0, arm64.X1, arm64.X2), 0x9B427C20},
		{"SMULH X29,X30,X15", arm64.SMULH(arm64.X29, arm64.X30, arm64.X15), 0x9B4F7FDD},
		{"SMULL X0,W1,W2", arm64.SMULL(arm64.X0, arm64.W1, arm64.W2), 0x9B227C20},
		{"SMULL X29,W30,W15", arm64.SMULL(arm64.X29, arm64.W30, arm64.W15), 0x9B2F7FDD},
		{"UMULH X0,X1,X2", arm64.UMULH(arm64.X0, arm64.X1, arm64.X2), 0x9BC27C20},
		{"UMULH X29,X30,X15", arm64.UMULH(arm64.X29, arm64.X30, arm64.X15), 0x9BCF7FDD},
		{"UMULL X0,W1,W2", arm64.UMULL(arm64.X0, arm64.W1, arm64.W2), 0x9BA27C20},
		{"UMULL X29,W30,W15", arm64.UMULL(arm64.X29, arm64.W30, arm64.W15), 0x9BAF7FDD},
		{"SDIV X1,X2,X3", arm64.SDIV(arm64.X1, arm64.X2, arm64.X3), 0x9AC30C41},
		{"UDIV X1,X2,X3", arm64.UDIV(arm64.X1, arm64.X2, arm64.X3), 0x9AC30841},
		{"ADC X1,X2,X3", arm64.ADC(arm64.X1, arm64.X2, arm64.X3), 0x9A030041},
		{"ADCS X1,X2,X3", arm64.ADCS(arm64.X1, arm64.X2, arm64.X3), 0xBA030041},
		{"SBC X1,X2,X3", arm64.SBC(arm64.X1, arm64.X2, arm64.X3), 0xDA030041},
		{"SBCS X1,X2,X3", arm64.SBCS(arm64.X1, arm64.X2, arm64.X3), 0xFA030041},
		{"AND X1,X2,X3", arm64.AND(arm64.X1, arm64.X2, arm64.X3), 0x8A030041},
		{"ANDS X1,X2,X3", arm64.ANDS(arm64.X1, arm64.X2, arm64.X3), 0xEA030041},
		{"ORR X1,X2,X3", arm64.ORR(arm64.X1, arm64.X2, arm64.X3), 0xAA030041},
		{"EOR X1,X2,X3", arm64.EOR(arm64.X1, arm64.X2, arm64.X3), 0xCA030041},
		{"BIC X1,X2,X3", arm64.BIC(arm64.X1, arm64.X2, arm64.X3), 0x8A230041},
		{"BICS X1,X2,X3", arm64.BICS(arm64.X1, arm64.X2, arm64.X3), 0xEA230041},
		{"EON X1,X2,X3", arm64.EON(arm64.X1, arm64.X2, arm64.X3), 0xCA230041},
		{"ORN X1,X2,X3", arm64.ORN(arm64.X1, arm64.X2, arm64.X3), 0xAA230041},
		{"LSL X1,X2,X3", arm64.LSL(arm64.X1, arm64.X2, arm64.X3), 0x9AC32041},
		{"LSR X1,X2,X3", arm64.LSR(arm64.X1, arm64.X2, arm64.X3), 0x9AC32441},
		{"ASR X1,X2,X3", arm64.ASR(arm64.X1, arm64.X2, arm64.X3), 0x9AC32841},
		{"ROR X1,X2,X3", arm64.ROR(arm64.X1, arm64.X2, arm64.X3), 0x9AC32C41},
		{"MADD X0,X1,X2,X3", arm64.MADD(arm64.X0, arm64.X1, arm64.X2, arm64.X3), 0x9B020C20},
		{"MSUB X0,X1,X2,X3", arm64.MSUB(arm64.X0, arm64.X1, arm64.X2, arm64.X3), 0x9B028C20},
		{"ADDI X1,X2,#42", arm64.ADDI(arm64.X1, arm64.X2, 42), 0x9100A841},
		{"ADDI W1,W2,#42", arm64.ADDI(arm64.W1, arm64.W2, 42), 0x1100A841},
		{"ADDSI X1,X2,#42", arm64.ADDSI(arm64.X1, arm64.X2, 42), 0xB100A841},
		{"SUBI X1,X2,#42", arm64.SUBI(arm64.X1, arm64.X2, 42), 0xD100A841},
		{"SUBSI X1,X2,#42", arm64.SUBSI(arm64.X1, arm64.X2, 42), 0xF100A841},
		{"ANDI X1,X2,#0xFF", arm64.ANDI(arm64.X1, arm64.X2, 0xFF), 0x92401C41},
		{"ANDI repeated 16-bit element", arm64.ANDI(arm64.X1, arm64.X2, 0x00FF00FF00FF00FF), 0x92409C41},
		// A single high bit needs a nonzero rotation (immr): the pattern
		// regression-tests rotateMask's ROR direction (DecodeBitMasks
		// rotates the lsb-aligned ones run right, not left).
		{"ANDI W1,W2,#0x80000000", arm64.ANDI(arm64.W1, arm64.W2, 0x80000000), 0x12010041},
		{"ANDI X1,X2,#0x8000000000000000", arm64.ANDI(arm64.X1, arm64.X2, 0x8000000000000000), 0x92410041},
		{"ANDI W1,W2,#0x7FFFFFFF", arm64.ANDI(arm64.W1, arm64.W2, 0x7FFFFFFF), 0x12007841},
		{"ANDSI X1,X2,#0xFF", arm64.ANDSI(arm64.X1, arm64.X2, 0xFF), 0xF2401C41},
		{"ORRI X1,X2,#0xFF", arm64.ORRI(arm64.X1, arm64.X2, 0xFF), 0xB2401C41},
		{"EORI X1,X2,#0xFF", arm64.EORI(arm64.X1, arm64.X2, 0xFF), 0xD2401C41},
		{"SBFX X1,X2,#0,#49", arm64.SBFX(arm64.X1, arm64.X2, 0, 49), 0x9340C041},
		{"SBFX X1,X2,#4,#10", arm64.SBFX(arm64.X1, arm64.X2, 4, 10), 0x93443441},
		{"SBFX W3,W4,#2,#8", arm64.SBFX(arm64.W3, arm64.W4, 2, 8), 0x13022483},
		{"CLZ X1,X2", arm64.CLZ(arm64.X1, arm64.X2), 0xDAC01041},
		{"CLZ W1,W2", arm64.CLZ(arm64.W1, arm64.W2), 0x5AC01041},
		{"RBIT X1,X2", arm64.RBIT(arm64.X1, arm64.X2), 0xDAC00041},
		{"REV16 X1,X2", arm64.REV16(arm64.X1, arm64.X2), 0xDAC00441},
		{"REV32 X1,X2", arm64.REV32(arm64.X1, arm64.X2), 0xDAC00841},
		{"SXTB X1,X2", arm64.SXTB(arm64.X1, arm64.X2), 0x93401C41},
		{"SXTB W1,W2", arm64.SXTB(arm64.W1, arm64.W2), 0x13001C41},
		{"SXTH X1,X2", arm64.SXTH(arm64.X1, arm64.X2), 0x93403C41},
		{"SXTH W1,W2", arm64.SXTH(arm64.W1, arm64.W2), 0x13003C41},
		{"SXTW X1,X2", arm64.SXTW(arm64.X1, arm64.X2), 0x93407C41},
		{"UXTB X1,X2", arm64.UXTB(arm64.X1, arm64.X2), 0xD3401C41},
		{"UXTB W1,W2", arm64.UXTB(arm64.W1, arm64.W2), 0x53001C41},
		{"UXTH X1,X2", arm64.UXTH(arm64.X1, arm64.X2), 0xD3403C41},
		{"UXTH W1,W2", arm64.UXTH(arm64.W1, arm64.W2), 0x53003C41},
		{"UXTW X1,X2", arm64.UXTW(arm64.X1, arm64.X2), 0xD3407C41},
		{"CSEL X1,X2,X3,EQ", arm64.CSEL(arm64.X1, arm64.X2, arm64.X3, 0), 0x9A830041},
		{"CSINC X1,X2,X3,EQ", arm64.CSINC(arm64.X1, arm64.X2, arm64.X3, 0), 0x9A830441},
		{"CSINV X1,X2,X3,EQ", arm64.CSINV(arm64.X1, arm64.X2, arm64.X3, 0), 0xDA830041},
		{"CSNEG X1,X2,X3,EQ", arm64.CSNEG(arm64.X1, arm64.X2, arm64.X3, 0), 0xDA830441},
		{"CSET X1,EQ", arm64.CSET(arm64.X1, 0), 0x9A9F17E1},
		{"CSETM X1,EQ", arm64.CSETM(arm64.X1, 0), 0xDA9F13E1},
		{"MOVW W1,X2", arm64.MOVW(arm64.W1, arm64.X2), 0x2A0203E1},
		{"FCSEL D1,D2,D3,EQ", arm64.FCSEL(arm64.D1, arm64.D2, arm64.D3, 0), 0x1E630C41},
		{"FCSEL S1,S2,S3,EQ", arm64.FCSEL(arm64.S1, arm64.S2, arm64.S3, 0), 0x1E230C41},
		{"MOVZ X1,#0x1234,LSL16", arm64.MOVZ(arm64.X1, 0x1234, 16), 0xD2A24681},
		{"MOVZ W1,#0x1234,LSL16", arm64.MOVZ(arm64.W1, 0x1234, 16), 0x52A24681},
		{"MOVK X1,#0x1234,LSL16", arm64.MOVK(arm64.X1, 0x1234, 16), 0xF2A24681},
		{"MOVN X1,#0x1234,LSL16", arm64.MOVN(arm64.X1, 0x1234, 16), 0x92A24681},
		{"LDR X1,[X2,#8]", arm64.LDR(arm64.X1, arm64.X2, 8), 0xF9400441},
		{"LDR D0,[X1,#8]", arm64.LDR(arm64.D0, arm64.X1, 8), 0xFD400420},
		{"LDR S0,[X1,#4]", arm64.LDR(arm64.S0, arm64.X1, 4), 0xBD400420},
		{"STR D0,[X1,#8]", arm64.STR(arm64.D0, arm64.X1, 8), 0xFD000420},
		{"STR S0,[X1,#4]", arm64.STR(arm64.S0, arm64.X1, 4), 0xBD000420},
		{"LDR W1,[X2,#8]", arm64.LDR(arm64.W1, arm64.X2, 8), 0xB9400841},
		{"LDRB X1,[X2,#1]", arm64.LDRB(arm64.X1, arm64.X2, 1), 0x39400441},
		{"LDRSB X1,[X2,#1]", arm64.LDRSB(arm64.X1, arm64.X2, 1), 0x39800441},
		{"LDRSB W1,[X2,#1]", arm64.LDRSB(arm64.W1, arm64.X2, 1), 0x39C00441},
		{"LDRH X1,[X2,#2]", arm64.LDRH(arm64.X1, arm64.X2, 2), 0x79400441},
		{"LDRSH X1,[X2,#2]", arm64.LDRSH(arm64.X1, arm64.X2, 2), 0x79800441},
		{"LDRSH W1,[X2,#2]", arm64.LDRSH(arm64.W1, arm64.X2, 2), 0x79C00441},
		{"LDRSW X1,[X2,#4]", arm64.LDRSW(arm64.X1, arm64.X2, 4), 0xB9800441},
		{"STR X1,[X2,#8]", arm64.STR(arm64.X1, arm64.X2, 8), 0xF9000441},
		{"STRB X1,[X2,#1]", arm64.STRB(arm64.X1, arm64.X2, 1), 0x39000441},
		{"STRH X1,[X2,#2]", arm64.STRH(arm64.X1, arm64.X2, 2), 0x79000441},
		{"STRW X1,[X2,#4]", arm64.STRW(arm64.X1, arm64.X2, 4), 0xB9000441},
		{"FADD D1,D2,D3", arm64.FADD(arm64.D1, arm64.D2, arm64.D3), 0x1E632841},
		{"FADD S1,S2,S3", arm64.FADD(arm64.S1, arm64.S2, arm64.S3), 0x1E232841},
		{"FSUB D1,D2,D3", arm64.FSUB(arm64.D1, arm64.D2, arm64.D3), 0x1E633841},
		{"FMUL D1,D2,D3", arm64.FMUL(arm64.D1, arm64.D2, arm64.D3), 0x1E630841},
		{"FDIV D1,D2,D3", arm64.FDIV(arm64.D1, arm64.D2, arm64.D3), 0x1E631841},
		{"FMIN D1,D2,D3", arm64.FMIN(arm64.D1, arm64.D2, arm64.D3), 0x1E635841},
		{"FMIN S1,S2,S3", arm64.FMIN(arm64.S1, arm64.S2, arm64.S3), 0x1E235841},
		{"FMAX D1,D2,D3", arm64.FMAX(arm64.D1, arm64.D2, arm64.D3), 0x1E634841},
		{"FMAX S1,S2,S3", arm64.FMAX(arm64.S1, arm64.S2, arm64.S3), 0x1E234841},
		{"CNT D1,D2", arm64.CNT(arm64.D1, arm64.D2), 0x0E205841},
		{"ADDV D1,D2", arm64.ADDV(arm64.D1, arm64.D2), 0x0E31B841},
		{"FMADD D0,D1,D2,D3", arm64.FMADD(arm64.D0, arm64.D1, arm64.D2, arm64.D3), 0x1F420C20},
		{"FMSUB D0,D1,D2,D3", arm64.FMSUB(arm64.D0, arm64.D1, arm64.D2, arm64.D3), 0x1F428C20},
		{"FNMADD D0,D1,D2,D3", arm64.FNMADD(arm64.D0, arm64.D1, arm64.D2, arm64.D3), 0x1F620C20},
		{"FNMSUB D0,D1,D2,D3", arm64.FNMSUB(arm64.D0, arm64.D1, arm64.D2, arm64.D3), 0x1F628C20},
		{"SCVTF S1,W2", arm64.SCVTF(arm64.S1, arm64.W2), 0x1E220041},
		{"SCVTF S1,X2", arm64.SCVTF(arm64.S1, arm64.X2), 0x9E220041},
		{"SCVTF D1,W2", arm64.SCVTF(arm64.D1, arm64.W2), 0x1E620041},
		{"SCVTF D1,X2", arm64.SCVTF(arm64.D1, arm64.X2), 0x9E620041},
		{"UCVTF S1,W2", arm64.UCVTF(arm64.S1, arm64.W2), 0x1E230041},
		{"UCVTF S1,X2", arm64.UCVTF(arm64.S1, arm64.X2), 0x9E230041},
		{"UCVTF D1,W2", arm64.UCVTF(arm64.D1, arm64.W2), 0x1E630041},
		{"UCVTF D1,X2", arm64.UCVTF(arm64.D1, arm64.X2), 0x9E630041},
		{"FCVTZS W1,S2", arm64.FCVTZS(arm64.W1, arm64.S2), 0x1E380041},
		{"FCVTZS W1,D2", arm64.FCVTZS(arm64.W1, arm64.D2), 0x1E780041},
		{"FCVTZS X1,S2", arm64.FCVTZS(arm64.X1, arm64.S2), 0x9E380041},
		{"FCVTZS X1,D2", arm64.FCVTZS(arm64.X1, arm64.D2), 0x9E780041},
		{"FCVTZU W1,S2", arm64.FCVTZU(arm64.W1, arm64.S2), 0x1E390041},
		{"FCVTZU W1,D2", arm64.FCVTZU(arm64.W1, arm64.D2), 0x1E790041},
		{"FCVTZU X1,S2", arm64.FCVTZU(arm64.X1, arm64.S2), 0x9E390041},
		{"FCVTZU X1,D2", arm64.FCVTZU(arm64.X1, arm64.D2), 0x9E790041},
		{name: "register offset load", inst: arm64.LDRR(arm64.X3, arm64.X4, arm64.X5), want: []byte{0x83, 0x78, 0x65, 0xF8}},
		{name: "register offset store", inst: arm64.STRR(arm64.X3, arm64.X4, arm64.X5), want: []byte{0x83, 0x78, 0x25, 0xF8}},
		{"LDR W3,[X4,X5,LSL #2]", arm64.LDRR(arm64.W3, arm64.X4, arm64.X5), 0xB8657883},
		{"LDR S3,[X4,X5,LSL #2]", arm64.LDRR(arm64.S3, arm64.X4, arm64.X5), 0xBC657883},
		{"LDR D3,[X4,X5,LSL #3]", arm64.LDRR(arm64.D3, arm64.X4, arm64.X5), 0xFC657883},
		{"LDRB W3,[X4,X5]", arm64.LDRBR(arm64.W3, arm64.X4, arm64.X5), 0x38657883},
		{"LDRSB W3,[X4,X5]", arm64.LDRSBR(arm64.W3, arm64.X4, arm64.X5), 0x38E57883},
		{"LDRSB X3,[X4,X5]", arm64.LDRSBR(arm64.X3, arm64.X4, arm64.X5), 0x38A57883},
		{"STR S3,[X4,X5,LSL #2]", arm64.STRR(arm64.S3, arm64.X4, arm64.X5), 0xBC257883},
		{"STR D3,[X4,X5,LSL #3]", arm64.STRR(arm64.D3, arm64.X4, arm64.X5), 0xFC257883},
		{"STR W3,[X4,X5,LSL #2]", arm64.STRWR(arm64.W3, arm64.X4, arm64.X5), 0xB8257883},
		{"STRB W3,[X4,X5]", arm64.STRBR(arm64.W3, arm64.X4, arm64.X5), 0x38257883},
		{"LDR W3,[X4,W5,SXTW #2]", arm64.LDRR(arm64.W3, arm64.X4, arm64.W5), 0xB865D883},
		{"LDR D3,[X4,W5,SXTW #3]", arm64.LDRR(arm64.D3, arm64.X4, arm64.W5), 0xFC65D883},
		{"LDRSB W3,[X4,W5,SXTW]", arm64.LDRSBR(arm64.W3, arm64.X4, arm64.W5), 0x38E5D883},
		{"STR X3,[X4,W5,SXTW #3]", arm64.STRR(arm64.X3, arm64.X4, arm64.W5), 0xF825D883},
		{"STR W3,[X4,W5,SXTW #2]", arm64.STRWR(arm64.W3, arm64.X4, arm64.W5), 0xB825D883},
		{"STRB W3,[X4,W5,SXTW]", arm64.STRBR(arm64.W3, arm64.X4, arm64.W5), 0x3825D883},
		{"ADR X30,#8", asm.Instruction{Op: uint16(arm64.OpADR), Dst: asm.Physical(arm64.X30), Src2: asm.Imm(8)}, 0x1000005E},
		{"ADR X1,#-4", asm.Instruction{Op: uint16(arm64.OpADR), Dst: asm.Physical(arm64.X1), Src2: asm.Imm(-4)}, 0x10FFFFE1},
		{"ADR X0,#1", asm.Instruction{Op: uint16(arm64.OpADR), Dst: asm.Physical(arm64.X0), Src2: asm.Imm(1)}, 0x30000000},
		{"MARK #8", asm.Instruction{Op: uint16(arm64.OpMARK), Src2: asm.Imm(8)}, 0xF280005F},
		{name: "USE", inst: arm64.USE(arm64.X3), want: []byte(nil)},
		{
			name: "unsupported opcode",
			inst: asm.Instruction{Op: 0xFFFF, Dst: asm.Physical(arm64.X1), Src1: asm.Physical(arm64.X2), Src2: asm.Physical(arm64.X3)},
			want: arm64.ErrUnsupportedOpcode,
		},
		{name: "mixed widths", inst: arm64.ADD(arm64.X1, arm64.X2, arm64.W3), want: asm.ErrInvalidOperand},
		{name: "SMULH 32-bit", inst: arm64.SMULH(arm64.W1, arm64.W2, arm64.W3), want: asm.ErrInvalidOperand},
		{name: "SMULH mixed widths", inst: arm64.SMULH(arm64.X1, arm64.X2, arm64.W3), want: asm.ErrInvalidOperand},
		{name: "SMULL 64-bit sources", inst: arm64.SMULL(arm64.X1, arm64.X2, arm64.X3), want: asm.ErrInvalidOperand},
		{name: "SMULL 32-bit destination", inst: arm64.SMULL(arm64.W1, arm64.W2, arm64.W3), want: asm.ErrInvalidOperand},
		{name: "SMULL mixed sources", inst: arm64.SMULL(arm64.X1, arm64.W2, arm64.X3), want: asm.ErrInvalidOperand},
		{name: "SMULH float source", inst: arm64.SMULH(arm64.X1, arm64.D2, arm64.X3), want: asm.ErrInvalidOperand},
		{name: "UMULH 32-bit", inst: arm64.UMULH(arm64.W1, arm64.W2, arm64.W3), want: asm.ErrInvalidOperand},
		{name: "UMULH mixed widths", inst: arm64.UMULH(arm64.X1, arm64.X2, arm64.W3), want: asm.ErrInvalidOperand},
		{name: "UMULL 64-bit sources", inst: arm64.UMULL(arm64.X1, arm64.X2, arm64.X3), want: asm.ErrInvalidOperand},
		{name: "UMULL 32-bit destination", inst: arm64.UMULL(arm64.W1, arm64.W2, arm64.W3), want: asm.ErrInvalidOperand},
		{name: "UMULL mixed sources", inst: arm64.UMULL(arm64.X1, arm64.W2, arm64.X3), want: asm.ErrInvalidOperand},
		{name: "UMULH float source", inst: arm64.UMULH(arm64.X1, arm64.D2, arm64.X3), want: asm.ErrInvalidOperand},
		{
			name: "missing immediate",
			inst: asm.Instruction{Op: uint16(arm64.OpADDI), Dst: asm.Physical(arm64.X1), Src1: asm.Physical(arm64.X2)},
			want: arm64.ErrMissingImmediate,
		},
		{name: "unencodable logical immediate", inst: arm64.ANDI(arm64.X1, arm64.X2, 0), want: arm64.ErrMissingImmediate},
		{name: "int destination for SCVTF", inst: arm64.SCVTF(arm64.X1, arm64.X2), want: asm.ErrInvalidOperand},
		{name: "float source for CLZ", inst: arm64.CLZ(arm64.X1, arm64.D2), want: asm.ErrInvalidOperand},
		{name: "ADDI imm12 out of range", inst: arm64.ADDI(arm64.X1, arm64.X2, 4096), want: asm.ErrInvalidOperand},
		{name: "CMPI imm12 out of range", inst: arm64.CMPI(arm64.X0, 4096), want: asm.ErrInvalidOperand},
		{name: "CMNI imm12 out of range", inst: arm64.CMNI(arm64.X0, 4096), want: asm.ErrInvalidOperand},
		{name: "LDR offset out of range", inst: arm64.LDR(arm64.X17, arm64.X16, outOfRangeOffset), want: asm.ErrInvalidOperand},
		{name: "LDR offset misaligned", inst: arm64.LDR(arm64.X1, arm64.X2, 3), want: asm.ErrInvalidOperand},
		{name: "LDR negative offset", inst: arm64.LDR(arm64.X1, arm64.X2, -8), want: asm.ErrInvalidOperand},
		{name: "STR offset out of range", inst: arm64.STR(arm64.X1, arm64.X2, outOfRangeOffset), want: asm.ErrInvalidOperand},
		{name: "B offset unaligned", inst: arm64.B(2), want: asm.ErrBranchOutOfRange},
		{name: "B offset exceeds imm26", inst: arm64.B(1 << 27), want: asm.ErrBranchOutOfRange},
		{name: "BEQ offset exceeds imm19", inst: arm64.BEQ(1 << 21), want: asm.ErrBranchOutOfRange},
		{name: "CBZ offset exceeds imm19", inst: arm64.CBZ(arm64.X1, 1<<21), want: asm.ErrBranchOutOfRange},
		{name: "TBZ offset exceeds imm14", inst: arm64.TBZ(arm64.X1, 3, 1<<17), want: asm.ErrBranchOutOfRange},
		{name: "ADR offset exceeds 1MiB", inst: asm.Instruction{Op: uint16(arm64.OpADR), Dst: asm.Physical(arm64.X1), Src2: asm.Imm(1 << 20)}, want: asm.ErrBranchOutOfRange},
		{name: "ADR 32-bit destination", inst: asm.Instruction{Op: uint16(arm64.OpADR), Dst: asm.Physical(arm64.W1), Src2: asm.Imm(8)}, want: asm.ErrInvalidOperand},
		{name: "MARK backward offset", inst: asm.Instruction{Op: uint16(arm64.OpMARK), Src2: asm.Imm(-4)}, want: asm.ErrBranchOutOfRange},
		{name: "MARK unaligned offset", inst: asm.Instruction{Op: uint16(arm64.OpMARK), Src2: asm.Imm(6)}, want: asm.ErrBranchOutOfRange},
		{name: "MARK offset exceeds imm16", inst: asm.Instruction{Op: uint16(arm64.OpMARK), Src2: asm.Imm(4 << 16)}, want: asm.ErrBranchOutOfRange},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := encoder.Encode(tt.inst)
			switch want := tt.want.(type) {
			case error:
				require.ErrorIs(t, err, want)
			case []byte:
				require.NoError(t, err)
				if want == nil {
					require.Empty(t, got)
					return
				}
				require.Equal(t, want, got)
			case int:
				require.NoError(t, err)
				require.Equal(t, uint32(want), binary.LittleEndian.Uint32(got))
			default:
				require.Fail(t, "invalid encoder test case")
			}
		})
	}
}
