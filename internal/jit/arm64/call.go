package arm64

import (
	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

// callKnown calls a callee whose function is known: a constant one, or one a
// guard proved. A closure reads its upvals through Context.Upvals.
func (m *Machine) callKnown(op ssa.Operation) {
	c, ok := m.Call(op)
	if !ok || !m.fits(c) {
		return
	}
	safepoint, resume := m.Safepoint()
	m.pass(c)
	code := m.code(c)
	m.room(c, safepoint, resume)
	if op.Shape.Captures > 0 {
		m.passUpvals(c)
	}
	m.enter(c, code)
	m.returned(c)
	m.unwinding(c)
}

// passUpvals leaves the upvals of the closure c calls in Context.Upvals.
func (m *Machine) passUpvals(c compile.Call) {
	upvals := m.container(m.Reg(c.Target))
	m.ldr(upvals, upvals, jit.OffsetClosureUpvals)
	m.str(upvals, Ctx, jit.OffsetUpvals)
}

// callAny has the interpreter call a callee known by its signature alone.
func (m *Machine) callAny(op ssa.Operation) {
	c, ok := m.Call(op)
	if !ok || !m.fits(c) {
		return
	}
	m.pass(c)
	m.b(c.Stub)
	m.join(c)
}

// fits reports whether the callee frame of c is within an immediate offset of
// this one's, and has the interpreter perform the call when it is not.
func (m *Machine) fits(c compile.Call) bool {
	if 8*c.End > imm12 {
		m.Serve()
		return false
	}
	return true
}

// pass writes the arguments of c, boxed, to the slots of the callee frame.
func (m *Machine) pass(c compile.Call) {
	var made []int
	for i, v := range c.Args {
		m.str(m.box(v, made...), target.X25, uintptr((c.Base+i)*8))
		if m.Type(v) == ssa.TypeI64 {
			made = append(made, c.Base+i)
		}
	}
}

// code is the entry of the callee: none for this function itself, whose entry
// is a label, else what Context.Natives holds.
func (m *Machine) code(c compile.Call) asm.VReg {
	if c.Callee == m.fn.Address && !m.fn.OSR {
		return asm.VReg{}
	}
	return m.native(c)
}

// native loads the callee's entry from Context.Natives, and leaves c to the
// interpreter when it has none.
func (m *Machine) native(c compile.Call) asm.VReg {
	code := m.vreg()
	m.ldr(code, Ctx, jit.OffsetNatives)
	m.ldi(target.X16, uint64(c.Callee))
	m.Emit(target.LDRR(code, code, target.X16), target.CBZLabel(code, c.Stub))
	return code
}

// room leaves c to the interpreter unless the callee's frame and record fit
// below Context.Top and Context.Edge, and spends one unit of the budget.
func (m *Machine) room(c compile.Call, safepoint, resume asm.Label) {
	m.Emit(
		target.ADDI(target.X16, target.X25, uint16(8*c.End)),
		target.LDR(target.X17, Ctx, int16(jit.OffsetTop)),
		target.CMP(target.X16, target.X17),
		target.BCondLabel(target.OpBHI, c.Stub),
		target.LDR(target.X17, Ctx, int16(jit.OffsetEdge)),
		target.CMP(target.X27, target.X17),
		target.BCondLabel(target.OpBCS, c.Stub),
	)
	m.Budget(safepoint, 1)
	m.Bind(resume)
}

// enter calls the native code of c, this function's own when code is zero, at
// the callee's frame.
func (m *Machine) enter(c compile.Call, code asm.VReg) {
	m.frameUp(c.Base)
	m.arguments(c)
	m.blTo(code)
	m.Bind(c.Return)
	m.markPad(c)
	m.liveThrough(c)
	m.frameDown(c.Base)
}

// frameUp moves the frame base slots up, to a callee's frame.
func (m *Machine) frameUp(slots int) {
	m.Emit(target.ADDI(target.X25, target.X25, uint16(8*slots)))
}

// frameDown moves the frame base slots back down.
func (m *Machine) frameDown(slots int) {
	m.Emit(target.SUBI(target.X25, target.X25, uint16(8*slots)))
}

// arguments moves each register-convention argument of c to its register, a
// scalar for a ref parameter as its boxed slot word.
func (m *Machine) arguments(c compile.Call) {
	for i, k := range c.Arguments {
		if k == types.KindRef && m.Type(c.Args[i]) != ssa.TypeRef {
			m.ldr(register(i), target.X25, uintptr(8*i))
			continue
		}
		m.give(i, m.Reg(c.Args[i]))
	}
}

// blTo calls the code, this function's own entry when code is zero.
func (m *Machine) blTo(code asm.VReg) {
	if code == (asm.VReg{}) {
		m.Emit(target.BLLabel(m.entry))
		return
	}
	m.Emit(target.BLR(code))
}

// markPad marks the return address just bound with the pad of c, when a
// suspension may unwind through the call.
func (m *Machine) markPad(c compile.Call) {
	if c.Point != nil {
		m.Emit(target.MARK(c.Point.Pad))
	}
}

// liveThrough keeps live what the call of c reads and writes: its argument
// registers, which stay live past a reload of its target, its result
// registers, and the registers of the state at its return address.
func (m *Machine) liveThrough(c compile.Call) {
	for i := range c.Arguments {
		m.use(register(i))
	}
	for i := range c.Registers {
		m.Emit(target.DEF(register(i)))
	}
	for _, u := range c.Live {
		m.use(u)
	}
}

// returned ends c once the callee returned: it releases an owned target and
// takes the results.
func (m *Machine) returned(c compile.Call) {
	if c.Owned {
		m.release(m.Reg(c.Target))
	}
	if len(c.Registers) == 0 {
		m.join(c)
		return
	}
	m.takes(c)
	m.Bind(c.Join)
}

// join is where the interpreter resumes a call whose results are in the slots
// of the callee frame, and loads them.
func (m *Machine) join(c compile.Call) {
	m.Bind(c.Join)
	m.loads(c.Results, c.Base)
}

// takes moves the register results of c into its values.
func (m *Machine) takes(c compile.Call) {
	for i, v := range c.Results {
		m.take(m.Reg(v), i)
	}
}

// loads loads vs from the slots at base.
func (m *Machine) loads(vs []ssa.Value, base int) {
	for i, v := range vs {
		m.ldr(m.Reg(v), target.X25, uintptr(8*(base+i)))
	}
}

// give moves v to register-convention register i, by v's type and width.
func (m *Machine) give(i int, v asm.Reg) {
	reg := register(i)
	switch {
	case v.Type() == asm.RegTypeFloat:
		m.fmov(reg, v)
	case v.Width() == asm.Width32:
		m.mov(asm.NewPReg(reg.ID(), asm.RegTypeInt, asm.Width32), v)
	default:
		m.mov(reg, v)
	}
}

// take moves register-convention register i to v, by v's type and width.
func (m *Machine) take(v asm.Reg, i int) {
	reg := register(i)
	switch {
	case v.Type() == asm.RegTypeFloat:
		m.fmov(v, reg)
	case v.Width() == asm.Width32:
		m.Emit(target.MOVW(v, reg))
	default:
		m.mov(v, reg)
	}
}

// register is register-convention register i, 0 or 1.
func register(i int) asm.PReg {
	if i == 1 {
		return target.X1
	}
	return target.X0
}
