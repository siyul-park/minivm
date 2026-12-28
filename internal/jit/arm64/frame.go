package arm64

import (
	"slices"

	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

func (m *Machine) Prologue(a *asm.Assembler, s compile.Site, l compile.Layout, args []asm.VReg) {
	*m = Machine{
		Assembler: a, Site: s, fn: l, layout: l.Continuation, temp: -1, end: a.Label(), entry: a.Label(),
		guards: map[ssa.Value]ssa.Shape{}, views: map[ssa.Value]array{}, bounds: map[ssa.Value]bound{},
	}
	m.Bind(m.entry)
	m.activate()
	m.zeroLocals()
	m.takeArguments(args)
	if l.Upvals {
		m.loadUpvals()
	}
}

// Epilogue ends a function: every return branches here to pop the record
// and the frame. Before it go the unwind and completion blocks a native
// suspension branched to.
func (m *Machine) Epilogue() {
	if m.unwind != 0 {
		m.leaveToPad()
	}
	if m.completion != 0 {
		m.complete()
	}
	m.Bind(m.end)
	m.leave()
	m.ret()
}

// Enter emits the Go entry stub after the epilogue so native-to-native calls
// still enter at offset 0. The stub loads pinned state and register arguments,
// calls the body through the Entry of its record, a rewind entry Go wrote
// there to resume a suspended continuation, or the body's own entry when Go
// wrote zero, then stages its register results raw in Context.Results,
// which Go boxes: no slot is written, so a body that returned by suspending
// leaves the image and params it wrote at the frame base as they are.
func (m *Machine) Enter() asm.Label {
	label := m.Label()
	m.Bind(label)
	m.pin()
	m.loadArguments()
	m.callBody()
	m.stageResults()
	m.popLink()
	return label
}

// Exit stores words to Context.Results, X27 to Context.Next and X24 to
// Context.Budget (their only writer, so both are exact at every exit), writes
// the exit id, then calls the preserving stub through EXIT; a resumed exit
// reloads X24, which Go may have refilled. EXIT has BLR encoding with FlowNext,
// so uses stay live across the stub.
func (m *Machine) Exit(id int, k jit.Kind, words, uses []asm.VReg) {
	if k == jit.ExitRelease {
		done := m.Label()
		m.postpone(words[0], done)
		defer m.Bind(done)
	}
	m.stage(words)
	m.unpin()
	m.stri(Ctx, jit.OffsetExit, uint64(id))
	m.exit()
	for _, u := range uses {
		m.use(u)
	}
	if !k.Resumes() {
		m.Emit(target.BRK(0))
		return
	}
	m.resumed(k)
}

// Spill saves a value in a fixed spill slot.
func (m *Machine) Spill(reg asm.VReg, slot int) {
	m.Emit(target.New().Spill(reg, slot))
}

// Results loads each exit result from Context.Results.
func (m *Machine) Results(regs []asm.VReg) {
	for i, r := range regs {
		m.ldr(r, Ctx, jit.OffsetResults+uintptr(8*i))
	}
}

// zeroLocals starts the non-parameter locals at their zeros, loading each
// distinct zero once.
func (m *Machine) zeroLocals() {
	zeros := m.fn.Zeros
	base := len(m.fn.Kinds) - len(zeros)
	for i, word := range zeros {
		if slices.Contains(zeros[:i], word) {
			continue
		}
		src := target.XZR
		if word != 0 {
			m.ldi(target.X16, uint64(word))
			src = target.X16
		}
		for j := i; j < len(zeros); j++ {
			if zeros[j] == word {
				m.str(src, target.X25, uintptr((base+j)*8))
			}
		}
	}
}

// takeArguments moves the register-convention arguments into args.
func (m *Machine) takeArguments(args []asm.VReg) {
	for i := range args {
		m.Emit(target.DEF(register(i)))
	}
	for i, dst := range args {
		m.take(dst, i)
	}
}

// loadUpvals loads the upvals base of the activation.
func (m *Machine) loadUpvals() {
	m.upvals = m.vreg()
	m.ldr(m.upvals, Ctx, jit.OffsetUpvals)
}

// leaveToPad is the block that leaves the activation for its caller's pad,
// which the marker at its return address names.
func (m *Machine) leaveToPad() {
	m.Bind(m.unwind)
	m.leave()
	m.Emit(
		target.LDR(target.W16, target.LR, 0),
		target.LSRI(target.X16, target.X16, 5),
		target.ANDI(target.X16, target.X16, 0xFFFF),
		target.LSLI(target.X16, target.X16, 2),
		target.ADD(target.X16, target.LR, target.X16),
		target.BR(target.X16),
	)
}

// loadArguments loads the register-convention arguments from their slots.
func (m *Machine) loadArguments() {
	for i, k := range m.fn.Arguments {
		dst := register(i)
		switch k.Repr() {
		case types.KindRef, types.KindF64:
			m.ldr(dst, target.X25, uintptr(8*i))
		case types.KindI64:
			m.ldr(dst, target.X25, uintptr(8*i))
			m.Emit(target.SBFX(dst, dst, 0, types.VBits))
		default:
			m.ldr(asm.NewPReg(dst.ID(), asm.RegTypeInt, asm.Width32), target.X25, uintptr(8*i))
		}
	}
}

// callBody calls the body through the Entry of its record, else its own, and
// keeps the budget it left.
func (m *Machine) callBody() {
	call := m.Label()
	m.call = m.Label()
	m.Bind(m.call)
	m.Emit(
		target.SUBI(target.SP, target.SP, 16),
		target.STR(target.LR, target.SP, 8),
		target.LDR(target.X16, target.X27, int16(jit.RecordEntry)),
		target.CBNZLabel(target.X16, call),
		target.ADRLabel(target.X16, m.entry),
	)
	m.Bind(call)
	m.Emit(target.BLR(target.X16))
	m.str(target.X24, Ctx, jit.OffsetBudget)
}

// stageResults stores the register results to Context.Results.
func (m *Machine) stageResults() {
	switch len(m.fn.Registers) {
	case 0:
	case 1:
		m.str(register(0), Ctx, jit.OffsetResults)
	default:
		m.Emit(target.STP(register(0), register(1), Ctx, int16(jit.OffsetResults)))
	}
}

// popLink returns through the link callBody saved.
func (m *Machine) popLink() {
	m.ldr(target.LR, target.SP, 8)
	m.Emit(target.ADDI(target.SP, target.SP, 16))
	m.ret()
}

// ret returns from the native function.
func (m *Machine) ret() {
	m.Emit(target.RET())
}

// stage stores words to Context.Results, in order.
func (m *Machine) stage(words []asm.VReg) {
	for i, w := range words {
		m.str(w, Ctx, jit.OffsetResults+uintptr(8*i))
	}
}

// unpin stores the pinned registers an exit reports.
func (m *Machine) unpin() {
	m.str(target.X27, Ctx, jit.OffsetNext)
	m.str(target.X24, Ctx, jit.OffsetBudget)
}

// exit calls the preserving stub.
func (m *Machine) exit() {
	stub := jit.OffsetStub
	if m.fn.Ints {
		stub = jit.OffsetInts
	}
	m.ldr(target.X16, Ctx, stub)
	m.Emit(target.EXIT(target.X16))
}

// resumed reloads what an exit of kind k resumes with.
func (m *Machine) resumed(k jit.Kind) {
	m.ldr(target.X24, Ctx, jit.OffsetBudget)
	if k == jit.ExitBox {
		m.ldr(target.X16, Ctx, jit.OffsetResults)
	}
}

// activate records an activation and builds its frame, as a prologue does: the
// caller's spill base, stack pointer, and return address.
func (m *Machine) activate() {
	m.Emit(
		target.ADDI(target.X16, target.SP, 0),
		target.SUBI(target.SP, target.SP, 16),
		target.STR(target.LR, target.SP, 8),
		asm.Instruction{Op: uint16(target.OpSUBI), Dst: asm.Physical(target.SP), Src1: asm.Physical(target.SP), Src2: asm.Slots()},
		target.STP(target.X25, target.X16, target.X27, int16(jit.RecordFB)),
		target.STR(target.LR, target.X27, int16(jit.RecordPC)),
		target.ADDI(target.X27, target.X27, uint16(jit.SizeofRecord)),
	)
}

// leave drops the activation's record and frame and reloads its return
// address. Unlike Interpreter.leave it releases no callee reference: the
// caller does.
func (m *Machine) leave() {
	m.Emit(
		target.SUBI(target.X27, target.X27, uint16(jit.SizeofRecord)),
		asm.Instruction{Op: uint16(target.OpADDI), Dst: asm.Physical(target.SP), Src1: asm.Physical(target.SP), Src2: asm.Slots()},
		target.LDR(target.LR, target.SP, 8),
		target.ADDI(target.SP, target.SP, 16),
	)
}

// postpone hands ref, whose last reference is dropped, to Context.Released
// while it has room, for the interpreter to release at its next exit, and goes
// on at done.
func (m *Machine) postpone(ref asm.VReg, done asm.Label) {
	full := m.Label()
	m.Emit(
		target.LDR(target.X17, Ctx, int16(jit.OffsetFree)),
		target.CBZLabel(target.X17, full),
		target.SUBI(target.X17, target.X17, 1),
		target.STR(target.X17, Ctx, int16(jit.OffsetFree)),
		target.LSLI(target.X17, target.X17, 3),
		target.ADD(target.X16, Ctx, target.X17),
		target.STR(ref, target.X16, int16(jit.OffsetReleased)),
		target.BLabel(done),
	)
	m.Bind(full)
}

// pin loads the pinned registers.
func (m *Machine) pin() {
	m.Emit(
		target.LDR(target.X25, Ctx, int16(jit.OffsetFB)),
		target.LDR(target.X27, Ctx, int16(jit.OffsetNext)),
		target.LDR(target.X24, Ctx, int16(jit.OffsetBudget)),
	)
}
