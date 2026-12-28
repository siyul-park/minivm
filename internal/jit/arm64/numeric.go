package arm64

import (
	"math"

	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

// integer and float map a condition to the flags test that decides it. A float
// condition absent from float has no lowering: the unordered ones exist so
// every condition has an inverse, and no opcode compares by them.
var (
	integer = map[ssa.Cond]uint8{
		ssa.CondEQ: target.CondEQ, ssa.CondNE: target.CondNE,
		ssa.CondSLT: target.CondLT, ssa.CondSLE: target.CondLE, ssa.CondSGT: target.CondGT, ssa.CondSGE: target.CondGE,
		ssa.CondULT: target.CondCC, ssa.CondULE: target.CondLS, ssa.CondUGT: target.CondHI, ssa.CondUGE: target.CondCS,
	}
	float = map[ssa.Cond]uint8{
		ssa.CondOEQ: target.CondEQ, ssa.CondUNE: target.CondNE,
		ssa.CondOLT: target.CondMI, ssa.CondOLE: target.CondLS, ssa.CondOGT: target.CondGT, ssa.CondOGE: target.CondGE,
	}
)

// unary is the unit of an operation one instruction performs.
func unary(row func(dst, x asm.Reg) asm.Instruction) unit {
	return func(m *Machine, op ssa.Operation) {
		m.Emit(row(m.Reg(op.Results[0]), m.Reg(op.Args[0])))
	}
}

// quotient is the unit of a division by div, which traps on zero.
func quotient(div func(dst, x, y asm.Reg) asm.Instruction) unit {
	return func(m *Machine, op ssa.Operation) {
		x, y := m.Reg(op.Args[0]), m.Reg(op.Args[1])
		m.cbz(y, m.Deopt(jit.ClassTrap))
		m.Emit(div(m.Reg(op.Results[0]), x, y))
	}
}

// remainder is the unit of the remainder of a division by div, which traps on
// zero: x - x/y*y.
func remainder(div func(dst, x, y asm.Reg) asm.Instruction) unit {
	return func(m *Machine, op ssa.Operation) {
		x, y, dst := m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Reg(op.Results[0])
		m.cbz(y, m.Deopt(jit.ClassTrap))
		q := scratch(dst.Width())
		m.Emit(div(q, x, y), target.MSUB(dst, q, y, x))
	}
}

// overflow is the unit of an addition or subtraction by row whose exact result
// does not fit the lane when cond holds: the wrapped result, and an i1.
func overflow(row func(dst, x, y asm.Reg) asm.Instruction, cond uint8) unit {
	return func(m *Machine, op ssa.Operation) {
		x, y := m.Reg(op.Args[0]), m.Reg(op.Args[1])
		m.Emit(row(m.Reg(op.Results[0]), x, y), target.CSET(m.Reg(op.Results[1]), cond))
	}
}

// intAdd adds; a small constant, which either operand may be, is an immediate.
func (m *Machine) intAdd(op ssa.Operation) {
	x, y := op.Args[0], op.Args[1]
	if _, ok := m.immediate(y); !ok {
		if _, ok := m.immediate(x); ok {
			x, y = y, x
		}
	}
	if n, ok := m.immediate(y); ok {
		m.add(m.Reg(op.Results[0]), m.Reg(x), n)
		return
	}
	binary(target.ADD)(m, op)
}

// intSub subtracts; a small constant subtrahend is an immediate.
func (m *Machine) intSub(op ssa.Operation) {
	if n, ok := m.immediate(op.Args[1]); ok {
		m.add(m.Reg(op.Results[0]), m.Reg(op.Args[0]), -n)
		return
	}
	binary(target.SUB)(m, op)
}

// binary is unary for two operands.
func binary(row func(dst, x, y asm.Reg) asm.Instruction) unit {
	return func(m *Machine, op ssa.Operation) {
		x, y := m.Reg(op.Args[0]), m.Reg(op.Args[1])
		m.Emit(row(m.Reg(op.Results[0]), x, y))
	}
}

// intSMulOvf compares the high half of the full product with the sign of the
// low half, in X16 and X17 so the operands survive a result that shares their
// register.
func (m *Machine) intSMulOvf(op ssa.Operation) {
	x, y, dst := m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Reg(op.Results[0])
	if x.Width() == asm.Width64 {
		m.Emit(target.SMULH(target.X16, x, y), target.MUL(dst, x, y), target.ASRI(target.X17, dst, 63), target.CMP(target.X16, target.X17))
	} else {
		m.Emit(target.SMULL(target.X16, x, y), target.SXTW(target.X17, target.W16), target.CMP(target.X16, target.X17), target.MOVW(dst, target.X16))
	}
	m.Emit(target.CSET(m.Reg(op.Results[1]), target.CondNE))
}

// intUMulOvf compares the high half of the full product with zero.
func (m *Machine) intUMulOvf(op ssa.Operation) {
	x, y, dst := m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Reg(op.Results[0])
	if x.Width() == asm.Width64 {
		m.Emit(target.UMULH(target.X16, x, y), target.MUL(dst, x, y), target.CMPI(target.X16, 0))
	} else {
		m.Emit(target.UMULL(target.X16, x, y), target.UXTW(target.X17, target.W16), target.CMP(target.X16, target.X17), target.MOVW(dst, target.X16))
	}
	m.Emit(target.CSET(m.Reg(op.Results[1]), target.CondNE))
}

// intRotl rotates left by negating the count and reusing RORV: ARM64 has no
// left-rotate register form, and RORV's right rotate by -k is a left
// rotate by k mod width, matching bits.RotateLeft's own negation rule.
func (m *Machine) intRotl(op ssa.Operation) {
	x, y, dst := m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Reg(op.Results[0])
	t := m.ivreg(dst.Width())
	m.Emit(target.NEG(t, y), target.ROR(dst, x, t))
}

// intCtz counts trailing zeros as RBIT then CLZ: bit-reversal turns the
// trailing run into a leading one, matching bits.TrailingZeros for every
// input including zero (RBIT(0)=0, CLZ(0)=width).
func (m *Machine) intCtz(op ssa.Operation) {
	x, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	t := m.ivreg(dst.Width())
	m.Emit(target.RBIT(t, x), target.CLZ(dst, t))
}

// intPopcnt counts set bits via the SIMD byte-wise CNT, summed by ADDV and
// moved back through the general registers: ARM64 has no scalar popcount.
func (m *Machine) intPopcnt(op ssa.Operation) {
	x, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	v, c, sum := m.fvreg(dst.Width()), m.fvreg(dst.Width()), m.fvreg(dst.Width())
	m.Emit(target.FMOV(v, x), target.CNT(c, v), target.ADDV(sum, c), target.FMOV(dst, sum))
}

// intBitcast reads the bits of a float, those of types.BoxedNaN for a positive
// f64 NaN.
func (m *Machine) intBitcast(op ssa.Operation) {
	x, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	m.fmov(dst, x)
	if x.Width() == asm.Width64 {
		m.canonical(dst)
	}
}

func (m *Machine) intCmp(op ssa.Operation) {
	m.compare(op.Args[0], op.Args[1], integer[op.Cond])
	m.set(op.Results[0], integer[op.Cond])
}

// compare sets the flags for integers or words x and y, which cond will read;
// a small constant y is an immediate.
func (m *Machine) compare(x, y ssa.Value, cond uint8) {
	a := m.Reg(x)
	switch n, ok := m.immediate(y); {
	case ok && n >= 0:
		m.Emit(target.CMPI(a, uint16(n)))
	case ok && signed(cond):
		// CMN x, c leaves the flags of x - (-c) but its carry, which only an
		// unsigned condition reads.
		m.Emit(target.CMNI(a, uint16(-n)))
	default:
		m.Emit(target.CMP(a, m.Reg(y)))
	}
}

func (m *Machine) floatCmp(op ssa.Operation) {
	cond, ok := float[op.Cond]
	if !ok {
		m.Serve()
		return
	}
	x, y := m.Reg(op.Args[0]), m.Reg(op.Args[1])
	m.fcmp(x, y)
	m.set(op.Results[0], cond)
}

// set materializes cond into v's register, unless v is fused into the
// branch right after it: then the flags carry cond to Branch.
func (m *Machine) set(v ssa.Value, cond uint8) {
	if m.Fuse(v) {
		m.flag, m.cond = v, cond
		return
	}
	m.Emit(target.CSET(m.Reg(v), cond))
}

// floatDiv traps on a zero divisor of either sign, as integer division does.
// NaN is no zero, and a constant divisor other than zero needs no test.
func (m *Machine) floatDiv(op ssa.Operation) {
	divisor := op.Args[1]
	if word, ok := m.Word(divisor); !ok || m.Type(divisor).Zero(word) {
		y := m.Reg(divisor)
		bits := scratch(y.Width())
		// Shifting the sign out leaves zero for 0 and -0 alone.
		m.Emit(target.FMOV(bits, y), target.LSLI(bits, bits, 1), target.CBZLabel(bits, m.Deopt(jit.ClassTrap)))
	}
	x, y := m.Reg(op.Args[0]), m.Reg(divisor)
	m.Emit(target.FDIV(m.Reg(op.Results[0]), x, y))
}

// floatNeg flips the sign of an f32, or of an f64 whose positive NaN it first
// makes types.BoxedNaN, the NaN threaded code negates.
func (m *Machine) floatNeg(op ssa.Operation) {
	x, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	if x.Width() != asm.Width64 {
		m.fneg(dst, x)
		return
	}
	m.fmov(target.X16, x)
	m.canonical(target.X16)
	m.flipSign(dst, target.X16)
}

// fneg negates the float x into dst.
func (m *Machine) fneg(dst, x asm.Reg) {
	m.Emit(target.FNEG(dst, x))
}

// flipSign moves the f64 bits in bits, their sign flipped, into dst.
func (m *Machine) flipSign(dst, bits asm.Reg) {
	m.Emit(target.EORI(bits, bits, 1<<63), target.FMOV(dst, bits))
}

// floatFPTrunc narrows an f64 to an f32, the f32 of types.BoxedNaN for a
// positive NaN, whose payload FCVT would otherwise keep.
func (m *Machine) floatFPTrunc(op ssa.Operation) {
	x, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	m.Emit(target.FCVT(dst, x), target.FMOV(target.X16, x))
	m.ldi(target.X17, uint64(types.BoxedNaN)-1)
	m.Emit(target.CMP(target.X16, target.X17), target.FMOV(target.W16, dst))
	// 0x7FC00000 is FCVT of BoxedNaN: the quiet f32 NaN, none of its payload.
	m.ldi(target.X17, 0x7FC00000)
	m.Emit(target.CSEL(target.W16, target.W17, target.W16, target.CondGT), target.FMOV(dst, target.W16))
}

// floatCopysign combines x's magnitude with y's sign through the integer
// registers, the same bit trick math.Copysign uses, so it is exact for
// every input including NaN payloads.
func (m *Machine) floatCopysign(op ssa.Operation) {
	x, y, dst := m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Reg(op.Results[0])
	mag, sign := m.ivreg(dst.Width()), m.ivreg(dst.Width())
	low := uint64(math.MaxInt32)
	m.fmov(mag, x)
	if dst.Width() == asm.Width64 {
		low = math.MaxInt64
		m.canonical(mag)
	}
	m.withSign(dst, mag, sign, y, low)
}

// withSign is the bits of mag under low with the sign of y above them, in dst.
func (m *Machine) withSign(dst, mag, sign, y asm.Reg, low uint64) {
	m.Emit(
		target.FMOV(sign, y),
		target.ANDI(mag, mag, low), target.ANDI(sign, sign, low+1), target.ORR(mag, mag, sign),
		target.FMOV(dst, mag),
	)
}

// fcmp sets the flags for the floats x and y.
func (m *Machine) fcmp(x, y asm.Reg) {
	m.Emit(target.FCMP(x, y))
}

// immediate reports the integer constant v as a signed number when its
// magnitude fits one imm12 field.
func (m *Machine) immediate(v ssa.Value) (int64, bool) {
	word, ok := m.Word(v)
	n := int64(word)
	if m.Type(v).Lane() == ssa.TypeI32 {
		n = int64(int32(word))
	}
	return n, ok && n >= -imm12 && n <= imm12
}

// signed reports whether cond reads no carry flag, so CMN stands for CMP.
func signed(cond uint8) bool {
	switch cond {
	case target.CondEQ, target.CondNE, target.CondLT, target.CondGT, target.CondLE, target.CondGE:
		return true
	}
	return false
}

// scratch is X16 by width.
func scratch(width asm.RegWidth) asm.PReg {
	if width == asm.Width32 {
		return target.W16
	}
	return target.X16
}
