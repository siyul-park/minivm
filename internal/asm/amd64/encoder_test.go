package amd64_test

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/arch/x86/x86asm"

	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/asm/amd64"
)

// conditions are the instructions of each condition code.
var conditions = [16]struct{ jump, set, move x86asm.Op }{
	amd64.CondO:  {x86asm.JO, x86asm.SETO, x86asm.CMOVO},
	amd64.CondNO: {x86asm.JNO, x86asm.SETNO, x86asm.CMOVNO},
	amd64.CondB:  {x86asm.JB, x86asm.SETB, x86asm.CMOVB},
	amd64.CondAE: {x86asm.JAE, x86asm.SETAE, x86asm.CMOVAE},
	amd64.CondE:  {x86asm.JE, x86asm.SETE, x86asm.CMOVE},
	amd64.CondNE: {x86asm.JNE, x86asm.SETNE, x86asm.CMOVNE},
	amd64.CondBE: {x86asm.JBE, x86asm.SETBE, x86asm.CMOVBE},
	amd64.CondA:  {x86asm.JA, x86asm.SETA, x86asm.CMOVA},
	amd64.CondS:  {x86asm.JS, x86asm.SETS, x86asm.CMOVS},
	amd64.CondNS: {x86asm.JNS, x86asm.SETNS, x86asm.CMOVNS},
	amd64.CondP:  {x86asm.JP, x86asm.SETP, x86asm.CMOVP},
	amd64.CondNP: {x86asm.JNP, x86asm.SETNP, x86asm.CMOVNP},
	amd64.CondL:  {x86asm.JL, x86asm.SETL, x86asm.CMOVL},
	amd64.CondGE: {x86asm.JGE, x86asm.SETGE, x86asm.CMOVGE},
	amd64.CondLE: {x86asm.JLE, x86asm.SETLE, x86asm.CMOVLE},
	amd64.CondG:  {x86asm.JG, x86asm.SETG, x86asm.CMOVG},
}

func TestArch_Encode(t *testing.T) {
	mem := func(base asm.PReg, offset int64) asm.Mem { return asm.Mem{Base: base, Offset: offset} }

	t.Run("emits the bytes LLVM assembles", func(t *testing.T) {
		tests := []struct {
			name string
			inst asm.Instruction
			want []byte
		}{
			{"ADD RAX, R12", amd64.ADD(amd64.RAX, amd64.R12), []byte{0x4C, 0x01, 0xE0}},
			{"ADD R9L, ECX", amd64.ADD(amd64.R9L, amd64.ECX), []byte{0x41, 0x01, 0xC9}},
			{"SUB RSP, 32", amd64.SUB(amd64.RSP, asm.Imm(32)), []byte{0x48, 0x83, 0xEC, 0x20}},
			{"AND RDI, -256", amd64.AND(amd64.RDI, asm.Imm(-256)), []byte{0x48, 0x81, 0xE7, 0x00, 0xFF, 0xFF, 0xFF}},
			{"OR R8, [RBP]", amd64.OR(amd64.R8, mem(amd64.RBP, 0)), []byte{0x4C, 0x0B, 0x45, 0x00}},
			{"XOR [R12+8], RSI", amd64.XOR(mem(amd64.R12, 8), amd64.RSI), []byte{0x49, 0x31, 0x74, 0x24, 0x08}},
			{"CMP [RBX+4096], -1", amd64.CMP(mem(amd64.RBX, 4096), asm.Imm(-1)), []byte{0x48, 0x83, 0xBB, 0x00, 0x10, 0x00, 0x00, 0xFF}},
			{"CMP EDX, 4294967295", amd64.CMP(amd64.EDX, asm.Imm(math.MaxUint32)), []byte{0x83, 0xFA, 0xFF}},
			{"TEST R10, R10", amd64.TEST(amd64.R10, amd64.R10), []byte{0x4D, 0x85, 0xD2}},
			{"TEST [RSI], 1024", amd64.TEST(mem(amd64.RSI, 0), asm.Imm(1024)), []byte{0x48, 0xF7, 0x06, 0x00, 0x04, 0x00, 0x00}},
			{"MOV R12, RAX", amd64.MOV(amd64.R12, amd64.RAX), []byte{0x49, 0x89, 0xC4}},
			{"MOV ECX, RDX", amd64.MOV(amd64.ECX, amd64.RDX), []byte{0x89, 0xD1}},
			{"MOV RAX, [RSP+8]", amd64.MOV(amd64.RAX, mem(amd64.RSP, 8)), []byte{0x48, 0x8B, 0x44, 0x24, 0x08}},
			{"MOV [R13], R15L", amd64.MOV(mem(amd64.R13, 0), amd64.R15L), []byte{0x45, 0x89, 0x7D, 0x00}},
			{"MOV [RAX-128], -1", amd64.MOV(mem(amd64.RAX, -128), asm.Imm(-1)), []byte{0x48, 0xC7, 0x40, 0x80, 0xFF, 0xFF, 0xFF, 0xFF}},
			{"MOVL RAX, RCX", amd64.MOVL(amd64.RAX, amd64.RCX), []byte{0x89, 0xC8}},
			{"MOVL [RDI+4], RSI", amd64.MOVL(mem(amd64.RDI, 4), amd64.RSI), []byte{0x89, 0x77, 0x04}},
			{"MOVB [RAX], SI", amd64.MOVB(mem(amd64.RAX, 0), amd64.RSI), []byte{0x40, 0x88, 0x30}},
			{"MOVB [RAX], BX", amd64.MOVB(mem(amd64.RAX, 0), amd64.RBX), []byte{0x88, 0x18}},
			{"MOVB [R9+1], 2", amd64.MOVB(mem(amd64.R9, 1), asm.Imm(2)), []byte{0x41, 0xC6, 0x41, 0x01, 0x02}},
			{"MOV RAX, [R14+R12*8+16]", amd64.Index(amd64.MOV(amd64.RAX, mem(amd64.R14, 16)), amd64.R12, 8), []byte{0x4B, 0x8B, 0x44, 0xE6, 0x10}},
			{"MOVB [RBP+RCX*1], DI", amd64.Index(amd64.MOVB(mem(amd64.RBP, 0), amd64.RDI), amd64.RCX, 1), []byte{0x40, 0x88, 0x7C, 0x0D, 0x00}},
			{"MOVSD [RSP+R9*4], X9", amd64.Index(amd64.MOVF(mem(amd64.RSP, 0), amd64.X9), amd64.R9, 4), []byte{0xF2, 0x46, 0x0F, 0x11, 0x0C, 0x8C}},
			{"MOVI RAX, 0", amd64.MOVI(amd64.RAX, 0), []byte{0xB8, 0x00, 0x00, 0x00, 0x00}},
			{"MOVI R11, 4294967295", amd64.MOVI(amd64.R11, math.MaxUint32), []byte{0x41, 0xBB, 0xFF, 0xFF, 0xFF, 0xFF}},
			{"MOVI R11, -1", amd64.MOVI(amd64.R11, -1), []byte{0x49, 0xC7, 0xC3, 0xFF, 0xFF, 0xFF, 0xFF}},
			{"MOVI RDI, 1<<40", amd64.MOVI(amd64.RDI, 1<<40), []byte{0x48, 0xBF, 0x00, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00}},
			{"MOVI ESI, -2", amd64.MOVI(amd64.ESI, -2), []byte{0xBE, 0xFE, 0xFF, 0xFF, 0xFF}},
			{"MOVZX EAX, SI", amd64.MOVZXB(amd64.EAX, amd64.ESI), []byte{0x40, 0x0F, 0xB6, 0xC6}},
			{"MOVZX R9, word [RCX]", amd64.MOVZXW(amd64.R9, mem(amd64.RCX, 0)), []byte{0x4C, 0x0F, 0xB7, 0x09}},
			{"MOVSX RAX, CL", amd64.MOVSXB(amd64.RAX, amd64.RCX), []byte{0x48, 0x0F, 0xBE, 0xC1}},
			{"MOVSX EAX, R8W", amd64.MOVSXW(amd64.EAX, amd64.R8), []byte{0x41, 0x0F, 0xBF, 0xC0}},
			{"MOVSXD R8, EAX", amd64.MOVSXD(amd64.R8, amd64.EAX), []byte{0x4C, 0x63, 0xC0}},
			{"LEA RAX, [RBX+R8*2-4]", amd64.Index(amd64.LEA(amd64.RAX, mem(amd64.RBX, -4)), amd64.R8, 2), []byte{0x4A, 0x8D, 0x44, 0x43, 0xFC}},
			{"IMUL RCX, R8", amd64.IMUL(amd64.RCX, amd64.R8), []byte{0x49, 0x0F, 0xAF, 0xC8}},
			{"NEG R8L", amd64.NEG(amd64.R8L), []byte{0x41, 0xF7, 0xD8}},
			{"CQO", amd64.CQO(amd64.RDX, amd64.RAX), []byte{0x48, 0x99}},
			{"CDQ", amd64.CQO(amd64.EDX, amd64.EAX), []byte{0x99}},
			{"MUL R9", amd64.MUL(amd64.R9), []byte{0x49, 0xF7, 0xE1}},
			{"DIV ESI", amd64.DIV(amd64.ESI), []byte{0xF7, 0xF6}},
			{"IDIV RBX", amd64.IDIV(amd64.RBX), []byte{0x48, 0xF7, 0xFB}},
			{"SHL R9, 48", amd64.SHL(amd64.R9, asm.Imm(48)), []byte{0x49, 0xC1, 0xE1, 0x30}},
			{"SAR EAX, CL", amd64.SAR(amd64.EAX, amd64.ECX), []byte{0xD3, 0xF8}},
			{"ROR RDX, CL", amd64.ROR(amd64.RDX, amd64.RCX), []byte{0x48, 0xD3, 0xCA}},
			{"BSF RAX, R9", amd64.BSF(amd64.RAX, amd64.R9), []byte{0x49, 0x0F, 0xBC, 0xC1}},
			{"BSR R9L, EAX", amd64.BSR(amd64.R9L, amd64.EAX), []byte{0x44, 0x0F, 0xBD, 0xC8}},
			{"BSWAP R10", amd64.BSWAP(amd64.R10), []byte{0x49, 0x0F, 0xCA}},
			{"SETE SI", amd64.SETCC(amd64.ESI, amd64.CondE), []byte{0x40, 0x0F, 0x94, 0xC6}},
			{"CMOVG RAX, R8", amd64.CMOVCC(amd64.RAX, amd64.R8, amd64.CondG), []byte{0x49, 0x0F, 0x4F, 0xC0}},
			{"ADDSD X1, X9", amd64.ADDF(amd64.X1, amd64.X9), []byte{0xF2, 0x41, 0x0F, 0x58, 0xC9}},
			{"DIVSS S8, S0", amd64.DIVF(amd64.S8, amd64.S0), []byte{0xF3, 0x44, 0x0F, 0x5E, 0xC0}},
			{"SQRTSD X2, X3", amd64.SQRTF(amd64.X2, amd64.X3), []byte{0xF2, 0x0F, 0x51, 0xD3}},
			{"UCOMISD X0, X8", amd64.UCOMIF(amd64.X0, amd64.X8), []byte{0x66, 0x41, 0x0F, 0x2E, 0xC0}},
			{"UCOMISS S1, S2", amd64.UCOMIF(amd64.S1, amd64.S2), []byte{0x0F, 0x2E, 0xCA}},
			{"ANDNPS X1, X2", amd64.ANDNPS(amd64.X1, amd64.X2), []byte{0x0F, 0x55, 0xCA}},
			{"MOVAPS X9, X1", amd64.MOVF(amd64.X9, amd64.X1), []byte{0x44, 0x0F, 0x28, 0xC9}},
			{"MOVSS S3, [RAX]", amd64.MOVF(amd64.S3, mem(amd64.RAX, 0)), []byte{0xF3, 0x0F, 0x10, 0x18}},
			{"MOVQ X1, R9", amd64.MOVF(amd64.X1, amd64.R9), []byte{0x66, 0x49, 0x0F, 0x6E, 0xC9}},
			{"MOVD EAX, S9", amd64.MOVF(amd64.EAX, amd64.S9), []byte{0x66, 0x44, 0x0F, 0x7E, 0xC8}},
			{"CVTSI2SD X1, R8", amd64.CVTSI2F(amd64.X1, amd64.R8), []byte{0xF2, 0x49, 0x0F, 0x2A, 0xC8}},
			{"CVTTSS2SI RAX, S1", amd64.CVTTF2SI(amd64.RAX, amd64.S1), []byte{0xF3, 0x48, 0x0F, 0x2C, 0xC1}},
			{"CVTSS2SD X1, S2", amd64.CVTF2F(amd64.X1, amd64.S2), []byte{0xF3, 0x0F, 0x5A, 0xCA}},
			{"CVTSD2SS S1, X2", amd64.CVTF2F(amd64.S1, amd64.X2), []byte{0xF2, 0x0F, 0x5A, 0xCA}},
			{"JMP RAX", amd64.JMP(amd64.RAX), []byte{0xFF, 0xE0}},
			{"CALL [RBX+96]", amd64.CALL(mem(amd64.RBX, 96)), []byte{0xFF, 0x53, 0x60}},
			{"EXIT [RBX+8]", amd64.EXIT(mem(amd64.RBX, 8)), []byte{0xFF, 0x53, 0x08}},
			{"RET", amd64.RET(), []byte{0xC3}},
			{"UD2", amd64.UD2(), []byte{0x0F, 0x0B}},
			{"MARK", amd64.MARK(asm.Imm(0x12345678)), []byte{0x0F, 0x1F, 0x80, 0x78, 0x56, 0x34, 0x12}},
		}
		for _, tt := range tests {
			got, err := amd64.New().Encode(tt.inst)
			require.NoError(t, err, tt.name)
			require.Equal(t, tt.want, got, tt.name)
		}
	})

	t.Run("decodes to every opcode at every register", func(t *testing.T) {
		seen := map[amd64.Op]bool{amd64.OpUSE: true, amd64.OpDEF: true}
		check := func(inst asm.Instruction, op x86asm.Op, args ...x86asm.Arg) {
			seen[amd64.Op(inst.Op)] = true
			code, err := amd64.New().Encode(inst)
			require.NoError(t, err, inst)
			got, err := x86asm.Decode(code, 64)
			require.NoError(t, err, "%s % x", inst, code)
			require.Equal(t, len(code), got.Len, "%s % x", inst, code)
			require.Equal(t, op, got.Op, "%s % x", inst, code)
			for i, arg := range args {
				if want, ok := arg.(x86asm.Mem); ok {
					m, ok := got.Args[i].(x86asm.Mem)
					require.True(t, ok, "%s % x", inst, code)
					if m.Index == 0 {
						m.Scale = 0
					}
					// The decoder leaves a displacement as it was encoded.
					m.Disp = int64(int32(m.Disp))
					require.Equal(t, want, m, "%s % x", inst, code)
					continue
				}
				require.Equal(t, arg, got.Args[i], "%s % x", inst, code)
			}
		}
		low := func(r asm.PReg) x86asm.Reg {
			if r.ID() < 4 {
				return x86asm.AL + x86asm.Reg(r.ID())
			}
			if r.ID() < 8 {
				return x86asm.SPB + x86asm.Reg(r.ID()-4)
			}
			return x86asm.R8B + x86asm.Reg(r.ID()-8)
		}
		half := func(r asm.PReg) x86asm.Reg { return x86asm.AX + x86asm.Reg(r.ID()) }
		reg := func(r asm.PReg) x86asm.Reg {
			switch {
			case r.Type() == asm.RegTypeFloat:
				return x86asm.X0 + x86asm.Reg(r.ID())
			case r.Width() == asm.Width32:
				return x86asm.EAX + x86asm.Reg(r.ID())
			default:
				return x86asm.RAX + x86asm.Reg(r.ID())
			}
		}
		at := func(m asm.Mem) x86asm.Mem {
			return x86asm.Mem{Base: reg(m.Base.(asm.PReg)), Disp: m.Offset}
		}
		ints := [2]asm.PReg{asm.Int32, asm.Int64}
		floats := [2]asm.PReg{asm.Float32, asm.Float64}
		imms := []int64{0, 1, -1, math.MaxInt8, math.MaxInt8 + 1, math.MinInt8, math.MinInt8 - 1, math.MaxInt32, math.MinInt32}
		offsets := []int64{0, 1, -1, math.MaxInt8, math.MaxInt8 + 1, math.MinInt8, math.MinInt8 - 1, math.MaxInt32, math.MinInt32}

		for d := range asm.PReg(16) {
			for s := range asm.PReg(16) {
				for w, bank := range ints {
					x, y := bank+d, bank+s
					rx, ry := reg(x), reg(y)
					check(amd64.MOV(x, y), x86asm.MOV, rx, ry)
					check(amd64.ADD(x, y), x86asm.ADD, rx, ry)
					check(amd64.SUB(x, y), x86asm.SUB, rx, ry)
					check(amd64.AND(x, y), x86asm.AND, rx, ry)
					check(amd64.OR(x, y), x86asm.OR, rx, ry)
					check(amd64.XOR(x, y), x86asm.XOR, rx, ry)
					check(amd64.CMP(x, y), x86asm.CMP, rx, ry)
					check(amd64.TEST(x, y), x86asm.TEST, rx, ry)
					check(amd64.IMUL(x, y), x86asm.IMUL, rx, ry)
					check(amd64.BSF(x, y), x86asm.BSF, rx, ry)
					check(amd64.BSR(x, y), x86asm.BSR, rx, ry)
					check(amd64.MOVZXB(x, y), x86asm.MOVZX, rx, low(y))
					check(amd64.MOVSXB(x, y), x86asm.MOVSX, rx, low(y))
					check(amd64.MOVZXW(x, y), x86asm.MOVZX, rx, half(y))
					check(amd64.MOVSXW(x, y), x86asm.MOVSX, rx, half(y))
					check(amd64.CVTTF2SI(x, asm.Float32+s), x86asm.CVTTSS2SI, rx, reg(asm.Float32+s))
					check(amd64.CVTTF2SI(x, asm.Float64+s), x86asm.CVTTSD2SI, rx, reg(asm.Float64+s))
					check(amd64.CVTSI2F(asm.Float32+d, y), x86asm.CVTSI2SS, reg(asm.Float32+d), ry)
					check(amd64.CVTSI2F(asm.Float64+d, y), x86asm.CVTSI2SD, reg(asm.Float64+d), ry)
					bits := [2]x86asm.Op{x86asm.MOVD, x86asm.MOVQ}[w]
					check(amd64.MOVF(floats[w]+d, y), bits, reg(floats[w]+d), ry)
					check(amd64.MOVF(x, floats[w]+s), bits, rx, reg(floats[w]+s))
				}
				check(amd64.MOV(asm.Int32+d, asm.Int64+s), x86asm.MOV, reg(asm.Int32+d), reg(asm.Int32+s))
				check(amd64.MOVL(asm.Int64+d, asm.Int64+s), x86asm.MOV, reg(asm.Int32+d), reg(asm.Int32+s))
				check(amd64.MOVSXD(asm.Int64+d, asm.Int32+s), x86asm.MOVSXD, reg(asm.Int64+d), reg(asm.Int32+s))

				for w, bank := range floats {
					x, y := bank+d, bank+s
					rx, ry := reg(x), reg(y)
					check(amd64.MOVF(x, y), x86asm.MOVAPS, rx, ry)
					check(amd64.ADDF(x, y), [2]x86asm.Op{x86asm.ADDSS, x86asm.ADDSD}[w], rx, ry)
					check(amd64.SUBF(x, y), [2]x86asm.Op{x86asm.SUBSS, x86asm.SUBSD}[w], rx, ry)
					check(amd64.MULF(x, y), [2]x86asm.Op{x86asm.MULSS, x86asm.MULSD}[w], rx, ry)
					check(amd64.DIVF(x, y), [2]x86asm.Op{x86asm.DIVSS, x86asm.DIVSD}[w], rx, ry)
					check(amd64.MINF(x, y), [2]x86asm.Op{x86asm.MINSS, x86asm.MINSD}[w], rx, ry)
					check(amd64.MAXF(x, y), [2]x86asm.Op{x86asm.MAXSS, x86asm.MAXSD}[w], rx, ry)
					check(amd64.SQRTF(x, y), [2]x86asm.Op{x86asm.SQRTSS, x86asm.SQRTSD}[w], rx, ry)
					check(amd64.UCOMIF(x, y), [2]x86asm.Op{x86asm.UCOMISS, x86asm.UCOMISD}[w], rx, ry)
					check(amd64.CVTF2F(floats[1-w]+d, y), [2]x86asm.Op{x86asm.CVTSS2SD, x86asm.CVTSD2SS}[w], rx, ry)
					check(amd64.ANDPS(x, y), x86asm.ANDPS, rx, ry)
					check(amd64.ANDNPS(x, y), x86asm.ANDNPS, rx, ry)
					check(amd64.ORPS(x, y), x86asm.ORPS, rx, ry)
					check(amd64.XORPS(x, y), x86asm.XORPS, rx, ry)
				}
			}

			for _, bank := range ints {
				x := bank + d
				rx := reg(x)

				check(amd64.NEG(x), x86asm.NEG, rx)
				check(amd64.BSWAP(x), x86asm.BSWAP, rx)
				check(amd64.MUL(x), x86asm.MUL, rx)
				check(amd64.MULH(x), x86asm.MUL, rx)
				check(amd64.DIV(x), x86asm.DIV, rx)
				check(amd64.REM(x), x86asm.DIV, rx)
				check(amd64.IDIV(x), x86asm.IDIV, rx)
				check(amd64.IREM(x), x86asm.IDIV, rx)
				for _, count := range []asm.Imm{0, 1, asm.Imm(bank.Width()) - 1} {
					check(amd64.SHL(x, count), x86asm.SHL, rx, x86asm.Imm(count))
					check(amd64.SHR(x, count), x86asm.SHR, rx, x86asm.Imm(count))
					check(amd64.SAR(x, count), x86asm.SAR, rx, x86asm.Imm(count))
					check(amd64.ROL(x, count), x86asm.ROL, rx, x86asm.Imm(count))
					check(amd64.ROR(x, count), x86asm.ROR, rx, x86asm.Imm(count))
				}
				check(amd64.SHL(x, amd64.RCX), x86asm.SHL, rx, x86asm.CL)
				check(amd64.SHR(x, amd64.RCX), x86asm.SHR, rx, x86asm.CL)
				check(amd64.SAR(x, amd64.RCX), x86asm.SAR, rx, x86asm.CL)
				check(amd64.ROL(x, amd64.RCX), x86asm.ROL, rx, x86asm.CL)
				check(amd64.ROR(x, amd64.RCX), x86asm.ROR, rx, x86asm.CL)
				for _, imm := range imms {
					check(amd64.ADD(x, asm.Imm(imm)), x86asm.ADD, rx, x86asm.Imm(imm))
					check(amd64.SUB(x, asm.Imm(imm)), x86asm.SUB, rx, x86asm.Imm(imm))
					check(amd64.AND(x, asm.Imm(imm)), x86asm.AND, rx, x86asm.Imm(imm))
					check(amd64.OR(x, asm.Imm(imm)), x86asm.OR, rx, x86asm.Imm(imm))
					check(amd64.XOR(x, asm.Imm(imm)), x86asm.XOR, rx, x86asm.Imm(imm))
					check(amd64.CMP(x, asm.Imm(imm)), x86asm.CMP, rx, x86asm.Imm(imm))
					check(amd64.TEST(x, asm.Imm(imm)), x86asm.TEST, rx, x86asm.Imm(imm))
				}
				for cond, op := range conditions {
					check(amd64.SETCC(x, uint8(cond)), op.set, low(x))
					check(amd64.CMOVCC(x, bank+(d+5)%16, uint8(cond)), op.move, rx, reg(bank+(d+5)%16))
				}
			}
			for _, imm := range append(imms, math.MaxUint32, math.MaxUint32+1, math.MinInt32-1, math.MaxInt64, math.MinInt64) {
				inst := amd64.MOVI(asm.Int64+d, imm)
				if imm >= 0 && imm <= math.MaxUint32 {
					check(inst, x86asm.MOV, reg(asm.Int32+d))
				} else {
					check(inst, x86asm.MOV, reg(asm.Int64+d), x86asm.Imm(imm))
				}
			}
			check(amd64.JMP(asm.Int64+d), x86asm.JMP, reg(asm.Int64+d))
			check(amd64.CALL(asm.Int64+d), x86asm.CALL, reg(asm.Int64+d))

			for _, offset := range offsets {
				m, other := mem(asm.Int64+d, offset), (d+7)%16
				x, xl := asm.Int64+other, asm.Int32+other
				check(amd64.MOV(x, m), x86asm.MOV, reg(x), at(m))
				check(amd64.MOV(xl, m), x86asm.MOV, reg(xl), at(m))
				check(amd64.MOV(m, x), x86asm.MOV, at(m), reg(x))
				check(amd64.MOV(m, xl), x86asm.MOV, at(m), reg(xl))
				check(amd64.MOV(m, asm.Imm(-7)), x86asm.MOV, at(m), x86asm.Imm(-7))
				check(amd64.MOVL(x, m), x86asm.MOV, reg(xl), at(m))
				check(amd64.MOVL(m, x), x86asm.MOV, at(m), reg(xl))
				check(amd64.MOVL(m, asm.Imm(7)), x86asm.MOV, at(m), x86asm.Imm(7))
				check(amd64.MOVB(m, x), x86asm.MOV, at(m), low(x))
				check(amd64.MOVB(m, asm.Imm(7)), x86asm.MOV, at(m), x86asm.Imm(7))
				check(amd64.MOVZXB(x, m), x86asm.MOVZX, reg(x), at(m))
				check(amd64.MOVSXB(x, m), x86asm.MOVSX, reg(x), at(m))
				check(amd64.MOVZXW(x, m), x86asm.MOVZX, reg(x), at(m))
				check(amd64.MOVSXW(x, m), x86asm.MOVSX, reg(x), at(m))
				check(amd64.MOVSXD(x, m), x86asm.MOVSXD, reg(x), at(m))
				check(amd64.LEA(x, m), x86asm.LEA, reg(x), at(m))
				check(amd64.ADD(x, m), x86asm.ADD, reg(x), at(m))
				check(amd64.ADD(m, x), x86asm.ADD, at(m), reg(x))
				check(amd64.ADD(m, asm.Imm(300)), x86asm.ADD, at(m), x86asm.Imm(300))
				check(amd64.CMP(xl, m), x86asm.CMP, reg(xl), at(m))
				check(amd64.CMP(m, asm.Imm(3)), x86asm.CMP, at(m), x86asm.Imm(3))
				check(amd64.TEST(m, asm.Imm(3)), x86asm.TEST, at(m), x86asm.Imm(3))
				check(amd64.IMUL(x, m), x86asm.IMUL, reg(x), at(m))
				check(amd64.CMOVCC(x, m, amd64.CondE), x86asm.CMOVE, reg(x), at(m))
				check(amd64.MOVF(asm.Float32+other, m), x86asm.MOVSS, reg(asm.Float32+other), at(m))
				check(amd64.MOVF(asm.Float64+other, m), x86asm.MOVSD_XMM, reg(asm.Float64+other), at(m))
				check(amd64.MOVF(m, asm.Float32+other), x86asm.MOVSS, at(m), reg(asm.Float32+other))
				check(amd64.MOVF(m, asm.Float64+other), x86asm.MOVSD_XMM, at(m), reg(asm.Float64+other))
				check(amd64.JMP(m), x86asm.JMP, at(m))
				check(amd64.CALL(m), x86asm.CALL, at(m))
				check(amd64.EXIT(m), x86asm.CALL, at(m))

				for i := range asm.PReg(16) {
					if asm.Int64+i == amd64.RSP {
						continue
					}
					for _, scale := range []int{1, 2, 4, 8} {
						indexed := at(m)
						indexed.Index, indexed.Scale = reg(asm.Int64+i), uint8(scale)
						check(amd64.Index(amd64.MOV(x, m), asm.Int64+i, scale), x86asm.MOV, reg(x), indexed)
						check(amd64.Index(amd64.MOV(m, x), asm.Int64+i, scale), x86asm.MOV, indexed, reg(x))
						check(amd64.Index(amd64.MOVB(m, x), asm.Int64+i, scale), x86asm.MOV, indexed, low(x))
						check(amd64.Index(amd64.LEA(x, m), asm.Int64+i, scale), x86asm.LEA, reg(x), indexed)
						check(amd64.Index(amd64.MOVF(asm.Float64+other, m), asm.Int64+i, scale), x86asm.MOVSD_XMM, reg(asm.Float64+other), indexed)
					}
				}
			}
		}

		// A displacement counts from the start of the instruction here and
		// from its end in the encoding.
		for _, disp := range []int64{0, 1 << 20, -(1 << 20)} {
			branch := func(inst asm.Instruction) asm.Instruction {
				inst.Src2 = asm.Imm(disp)
				return inst
			}
			check(branch(amd64.JMP(asm.Label(0))), x86asm.JMP, x86asm.Rel(disp-5))
			check(branch(amd64.CALL(asm.Label(0))), x86asm.CALL, x86asm.Rel(disp-5))
			for cond, op := range conditions {
				check(branch(amd64.JCC(uint8(cond), 0)), op.jump, x86asm.Rel(disp-6))
			}
			for d := range asm.PReg(16) {
				check(branch(amd64.LEA(asm.Int64+d, asm.Label(0))), x86asm.LEA, reg(asm.Int64+d), x86asm.Mem{Base: x86asm.RIP, Disp: disp - 7})
			}
		}

		check(amd64.CQO(amd64.RDX, amd64.RAX), x86asm.CQO)
		check(amd64.CQO(amd64.EDX, amd64.EAX), x86asm.CDQ)
		check(amd64.RET(), x86asm.RET)
		check(amd64.UD2(), x86asm.UD2)
		check(amd64.MARK(asm.Imm(1<<20)), x86asm.NOP)

		for op := amd64.OpMOV; op <= amd64.OpMARK; op++ {
			require.True(t, seen[op], "opcode %d is not decoded", op)
		}
	})

	t.Run("carries a MARK's 32 bits after its fixed ones", func(t *testing.T) {
		for _, n := range []int64{0, 1, -1, math.MaxInt32, math.MinInt32, math.MaxUint32} {
			code, err := amd64.New().Encode(amd64.MARK(asm.Imm(n)))
			require.NoError(t, err)
			require.Equal(t, uint32(amd64.MarkBits), binary.LittleEndian.Uint32(code)&0xFFFFFF)
			require.Equal(t, uint32(n), binary.LittleEndian.Uint32(code[3:]))
		}
	})

	t.Run("encodes nothing for a row that only marks a life", func(t *testing.T) {
		for _, inst := range []asm.Instruction{amd64.USE(amd64.RAX), amd64.DEF(amd64.RAX)} {
			code, err := amd64.New().Encode(inst)
			require.NoError(t, err)
			require.Empty(t, code)
		}
	})

	t.Run("refuses operands no encoding has", func(t *testing.T) {
		untied := amd64.ADD(amd64.RAX, amd64.RCX)
		untied.Src1 = amd64.RBX
		far := amd64.JMP(asm.Label(0))
		far.Src2 = asm.Imm(1 << 40)
		tests := []struct {
			name string
			inst asm.Instruction
			want error
		}{
			{"two places in memory", amd64.ADD(mem(amd64.RAX, 0), mem(amd64.RCX, 0)), asm.ErrInvalidOperand},
			{"unequal widths", amd64.ADD(amd64.RAX, amd64.ECX), asm.ErrInvalidOperand},
			{"a destination read elsewhere", untied, asm.ErrInvalidOperand},
			{"a widening MOV", amd64.MOV(amd64.RAX, amd64.ECX), asm.ErrInvalidOperand},
			{"a 64-bit immediate", amd64.ADD(amd64.RAX, asm.Imm(1<<31)), asm.ErrInvalidOperand},
			{"a 64-bit offset", amd64.MOV(amd64.RAX, mem(amd64.RCX, 1<<31)), asm.ErrInvalidOperand},
			{"a 32-bit base", amd64.MOV(amd64.RAX, mem(amd64.ECX, 0)), asm.ErrInvalidOperand},
			{"a 32-bit index", amd64.Index(amd64.MOV(amd64.RAX, mem(amd64.RCX, 0)), amd64.EDX, 1), asm.ErrInvalidOperand},
			{"RSP as the index", amd64.Index(amd64.MOV(amd64.RAX, mem(amd64.RCX, 0)), amd64.RSP, 1), asm.ErrInvalidOperand},
			{"an index scale of 3", amd64.Index(amd64.MOV(amd64.RAX, mem(amd64.RCX, 0)), amd64.RDX, 3), asm.ErrInvalidOperand},
			{"a count outside the width", amd64.SHL(amd64.EAX, asm.Imm(32)), asm.ErrInvalidOperand},
			{"a count outside RCX", amd64.SHL(amd64.RAX, amd64.RDX), asm.ErrInvalidOperand},
			{"a float among integers", amd64.ADD(amd64.RAX, amd64.X0), asm.ErrInvalidOperand},
			{"an integer among floats", amd64.ADDF(amd64.X0, amd64.RAX), asm.ErrInvalidOperand},
			{"a float conversion to its own width", amd64.CVTF2F(amd64.X0, amd64.X1), asm.ErrInvalidOperand},
			{"an immediate into a register by MOV", amd64.MOV(amd64.RAX, asm.Imm(1)), asm.ErrInvalidOperand},
			{"a branch past 2 GiB", far, asm.ErrBranchOutOfRange},
			{"an opcode past the last", asm.Instruction{Op: uint16(amd64.OpMARK) + 1}, amd64.ErrUnsupportedOpcode},
		}
		for _, tt := range tests {
			_, err := amd64.New().Encode(tt.inst)
			require.ErrorIs(t, err, tt.want, tt.name)
		}
	})
}
