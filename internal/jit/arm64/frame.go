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

// Prologue builds the frame, records the activation (its caller's spill base
// and return address), and starts non-parameter locals at their zeros, loading
// each distinct zero once. Register-convention arguments move from X0 and X1
// into args before those registers are repurposed; the upvals base loads after
// them.
func (m *Machine) Prologue(a *asm.Assembler, s compile.Site, l compile.Layout, args []asm.VReg) {
	*m = Machine{
		Assembler: a, Site: s, fn: l, layout: l.Continuation, temp: -1, end: a.Label(), entry: a.Label(),
		guards: map[ssa.Value]ssa.Shape{}, views: map[ssa.Value]array{}, bounds: map[ssa.Value]bound{},
	}
	m.Bind(m.entry)
	m.push()
	base := len(l.Kinds) - len(l.Zeros)
	for i, word := range l.Zeros {
		if slices.Contains(l.Zeros[:i], word) {
			continue
		}
		src := target.XZR
		if word != 0 {
			m.Emit(target.LDI(target.X16, uint64(word))...)
			src = target.X16
		}
		for j := i; j < len(l.Zeros); j++ {
			if l.Zeros[j] == word {
				m.Emit(target.STR(src, target.X25, int16((base+j)*8)))
			}
		}
	}
	for i := range args {
		m.Emit(target.DEF(register(i)))
	}
	for i, dst := range args {
		m.take(dst, i)
	}
	if l.Upvals {
		m.upvals = m.vreg()
		m.Emit(target.LDR(m.upvals, Ctx, int16(jit.OffsetUpvals)))
	}
}

// Epilogue ends a function: every return branches here to pop the record
// and the frame. Before it go the unwind and completion blocks a native
// suspension branched to.
func (m *Machine) Epilogue() {
	if m.unwind != 0 {
		m.Bind(m.unwind)
		m.pop()
		m.Emit(
			target.LDR(target.W16, target.LR, 0),
			target.LSRI(target.X16, target.X16, 5),
			target.ANDI(target.X16, target.X16, 0xFFFF),
			target.LSLI(target.X16, target.X16, 2),
			target.ADD(target.X16, target.LR, target.X16),
			target.BR(target.X16),
		)
	}
	if m.completion != 0 {
		m.complete()
	}
	m.Bind(m.end)
	m.pop()
	m.Emit(target.RET())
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
	for i, k := range m.fn.Arguments {
		dst := register(i)
		switch k.Repr() {
		case types.KindRef, types.KindF64:
			m.Emit(target.LDR(dst, target.X25, int16(8*i)))
		case types.KindI64:
			m.Emit(target.LDR(dst, target.X25, int16(8*i)), target.SBFX(dst, dst, 0, types.VBits))
		default:
			m.Emit(target.LDR(asm.NewPReg(dst.ID(), asm.RegTypeInt, asm.Width32), target.X25, int16(8*i)))
		}
	}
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
	m.Emit(
		target.BLR(target.X16),
		target.STR(target.X24, Ctx, int16(jit.OffsetBudget)),
	)
	switch len(m.fn.Registers) {
	case 0:
	case 1:
		m.Emit(target.STR(register(0), Ctx, int16(jit.OffsetResults)))
	default:
		m.Emit(target.STP(register(0), register(1), Ctx, int16(jit.OffsetResults)))
	}
	m.Emit(
		target.LDR(target.LR, target.SP, 8),
		target.ADDI(target.SP, target.SP, 16),
		target.RET(),
	)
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
	for i, w := range words {
		m.Emit(target.STR(w, Ctx, int16(int(jit.OffsetResults)+8*i)))
	}
	m.Emit(
		target.STR(target.X27, Ctx, int16(jit.OffsetNext)),
		target.STR(target.X24, Ctx, int16(jit.OffsetBudget)),
	)
	m.word(Ctx, jit.OffsetExit, uint64(id))
	stub := jit.OffsetStub
	if m.fn.Ints {
		stub = jit.OffsetInts
	}
	m.Emit(
		target.LDR(target.X16, Ctx, int16(stub)),
		target.EXIT(target.X16),
	)
	for _, u := range uses {
		m.Emit(target.USE(u))
	}
	if !k.Resumes() {
		m.Emit(target.BRK(0))
		return
	}
	m.Emit(target.LDR(target.X24, Ctx, int16(jit.OffsetBudget)))
	if k == jit.ExitBox {
		m.Emit(target.LDR(target.X16, Ctx, int16(jit.OffsetResults)))
	}
}

// Spill saves a value in a fixed spill slot.
func (m *Machine) Spill(reg asm.VReg, slot int) {
	m.Emit(target.New().Spill(reg, slot))
}

// Results loads each exit result from Context.Results.
func (m *Machine) Results(regs []asm.VReg) {
	for i, r := range regs {
		m.Emit(target.LDR(r, Ctx, int16(int(jit.OffsetResults)+8*i)))
	}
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

// push records an activation and builds its frame, as a prologue does: the
// caller's spill base, stack pointer, and return address.
func (m *Machine) push() {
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

// pop drops the activation's record and frame and reloads its return
// address.
func (m *Machine) pop() {
	m.Emit(
		target.SUBI(target.X27, target.X27, uint16(jit.SizeofRecord)),
		asm.Instruction{Op: uint16(target.OpADDI), Dst: asm.Physical(target.SP), Src1: asm.Physical(target.SP), Src2: asm.Slots()},
		target.LDR(target.LR, target.SP, 8),
		target.ADDI(target.SP, target.SP, 16),
	)
}
