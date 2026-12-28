// Package arm64 lowers SSA to ARM64 rows.
package arm64

import (
	"math/bits"
	"slices"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

// Machine emits ARM64 rows for compile.Lower. X25 holds the frame base,
// the address of the activation's VM slot 0; X16 and X17 are scratch inside
// one lowered row sequence.
type Machine struct {
	kinds []types.Kind
	temp  int32
	end   asm.Label
	// address is the function's own address.
	address int
	// entry is the function's own first row, what Context.Natives would
	// hold for it: a self call branches here directly.
	entry asm.Label
	// call is where the Go entry stub, past its loads, calls the body
	// through its record's Entry: Restore branches to it once it rewound.
	call asm.Label
	// guards is the shape every OpGuardShape result admits, so a container
	// exec op can assert its own container argument is one (compile.Site
	// carries no such query).
	guards map[ssa.Value]ssa.Shape
	// slices is the element pointer and length each OpArrayView result's array
	// had where the slice ran; array ops naming the result read these.
	slices map[ssa.Value][2]asm.VReg
	// bounds is the index register and slice each OpArrayBound result names.
	bounds map[ssa.Value]bound
	// registers is this function's register-convention results (see compile's
	// registers), empty when TermReturn boxes to the VM frame instead.
	registers []types.Kind
	// borrows is per-parameter, from transform.Borrows: TermReturn releases a
	// borrowed slot only at depth 1, the Go-entered activation, since
	// stack-code CALL pushed it owned; a native caller lent it instead. Empty
	// for an OSR unit, whose stack-code-entered frame owns every slot.
	borrows []bool
	// ints is Layout.Ints: Exit calls the stub that saves only the integer
	// registers.
	ints bool
	// upvals holds the activation's upvals base once Prologue loads it
	// (Layout.Upvals); upval slots address it.
	upvals asm.VReg
	// flag is the compare Site.Fuse left in the condition flags, true
	// under cond, for the TermBrIf right after it.
	flag ssa.Value
	cond uint8
	// unwind and completion are the blocks Epilogue emits once a SUSPEND or
	// a pad made their labels (unwinds, completes): the activation's epilogue
	// without its return, leaving for its caller's pad, and the image's
	// completion at the body root. layout is the continuation layout they
	// write.
	unwind, completion asm.Label
	unwinds, completes bool
	layout             jit.ContinuationLayout
}

// bound is an index register proven within the slice an OpArrayBound names.
type bound struct {
	slice ssa.Value
	index asm.VReg
}

// table is the words of a guarded map's table that a probe reads: the map's
// own data word, the control bytes, the key and value words, and the mask.
type table struct {
	data, ctrl, slots, mask asm.VReg
}

// key is what a map operation derives from its key operand: the table word,
// the base hash home mixes, and, for a String, the data pointer and size the
// probe compares by content (zero registers otherwise). A mixed key may be no
// String: its size is -1 when the probe compares by word alone, and -2 when
// the key is an i64 beyond the inline range, which the table holds as an I64
// cell, so ptr is its value and the probe compares by the cell's value. A wide
// operand's word is never a table word (see wide), so only that comparison can
// hit. The key of an i64 operand is no String (scalar), so the probe has no
// content comparison of bytes for it.
type key struct {
	word, base, ptr, size asm.VReg
	mixed, scalar         bool
}

// Ctx holds the *jit.Context for as long as native code runs: the trampoline
// (internal/jit/enter_arm64.s) hands it over in R26 and reads it back on every
// exit, so native code never writes it.
const Ctx = target.X26

// imm12 is the largest immediate the lowerings place in one 12-bit field.
const imm12 = 0xFFF

// jumps is the conditional branch taken under each condition code.
var jumps = [...]target.Op{
	target.CondEQ: target.OpBEQ, target.CondNE: target.OpBNE,
	target.CondCS: target.OpBCS, target.CondCC: target.OpBCC,
	target.CondMI: target.OpBMI, target.CondPL: target.OpBPL,
	target.CondVS: target.OpBVS, target.CondVC: target.OpBVC,
	target.CondHI: target.OpBHI, target.CondLS: target.OpBLS,
	target.CondGE: target.OpBGE, target.CondLT: target.OpBLT,
	target.CondGT: target.OpBGT, target.CondLE: target.OpBLE,
}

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

// New returns an ARM64 machine.
func New() *Machine {
	return &Machine{}
}

// Arch returns the ARM64 assembler target.
func (m *Machine) Arch() asm.Arch {
	return target.New()
}

// Reserve returns the scratch, budget, frame-base, context, and record-pointer
// registers, and Go's goroutine register X28, which the trampoline does not
// restore on its way back to Go.
func (m *Machine) Reserve() []asm.PReg {
	return []asm.PReg{target.X16, target.X17, target.X24, target.X25, Ctx, target.X27, target.X28}
}

// Prologue builds the frame, records the activation (its caller's spill base
// and return address), and starts non-parameter locals at their zeros, loading each
// distinct zero once. Register-convention arguments move from X0/X1 into args
// before those registers are repurposed; the upvals base loads after them.
// A Machine lowers many functions in sequence (a Queue worker reuses one), so
// Prologue resets all per-function state.
func (m *Machine) Prologue(a *asm.Assembler, address int, l compile.Layout, args []asm.VReg) {

	*m = Machine{kinds: l.Kinds, temp: -1, end: a.Label(), address: address, entry: a.Label(), guards: map[ssa.Value]ssa.Shape{}, slices: map[ssa.Value][2]asm.VReg{}, bounds: map[ssa.Value]bound{}, registers: l.Registers, borrows: l.Borrows, ints: l.Ints}
	a.Bind(m.entry)
	push(a)
	base := len(l.Kinds) - len(l.Zeros)
	for i, word := range l.Zeros {
		if slices.Contains(l.Zeros[:i], word) {
			continue
		}
		src := target.XZR
		if word != 0 {
			a.Emit(target.LDI(target.X16, uint64(word))...)
			src = target.X16
		}
		for j := i; j < len(l.Zeros); j++ {
			if l.Zeros[j] == word {
				a.Emit(target.STR(src, target.X25, int16((base+j)*8)))
			}
		}
	}
	for i := range args {
		a.Emit(target.DEF(register(i)))
	}
	for i, dst := range args {
		convention(a, dst, i, true)
	}
	if l.Upvals {
		m.upvals = m.vreg()
		a.Emit(target.LDR(m.upvals, Ctx, int16(jit.OffsetUpvals)))
	}
}

// Epilogue ends a function: every return branches here to pop the record
// and the frame. Before it go the unwind and completion blocks a native
// suspension branched to.
func (m *Machine) Epilogue(a *asm.Assembler) {
	if m.unwinds {
		a.Bind(m.unwind)
		pop(a)
		a.Emit(
			target.LDR(target.W16, target.LR, 0),
			target.LSRI(target.X16, target.X16, 5),
			target.ANDI(target.X16, target.X16, 0xFFFF),
			target.LSLI(target.X16, target.X16, 2),
			target.ADD(target.X16, target.LR, target.X16),
			target.BR(target.X16),
		)
	}
	if m.completes {
		m.complete(a)
	}
	a.Bind(m.end)
	pop(a)
	a.Emit(target.RET())
}

// Enter emits the Go entry stub after the epilogue so native-to-native calls
// still enter at offset 0. The stub loads pinned state and register arguments,
// calls the body through the Entry of its record, a rewind entry Go wrote
// there to resume a suspended continuation, or the body's own entry when Go
// wrote zero, then stages its register results raw in Context.Results,
// which Go boxes: no slot is written, so a body that returned by suspending
// leaves the image and params it wrote at the frame base as they are.
func (m *Machine) Enter(a *asm.Assembler, l compile.Layout) asm.Label {
	label := a.Label()
	a.Bind(label)
	a.Emit(
		target.LDR(target.X25, Ctx, int16(jit.OffsetFB)),
		target.LDR(target.X27, Ctx, int16(jit.OffsetNext)),
		target.LDR(target.X24, Ctx, int16(jit.OffsetBudget)),
	)
	for i, k := range l.Arguments {
		dst := register(i)
		switch k.Repr() {
		case types.KindRef, types.KindF64:
			a.Emit(target.LDR(dst, target.X25, int16(8*i)))
		case types.KindI64:
			a.Emit(target.LDR(dst, target.X25, int16(8*i)))
			a.Emit(target.SBFX(dst, dst, 0, types.VBits))
		default:
			a.Emit(target.LDR(asm.NewPReg(dst.ID(), asm.RegTypeInt, asm.Width32), target.X25, int16(8*i)))
		}
	}
	call := a.Label()
	m.call = a.Label()
	a.Bind(m.call)
	a.Emit(
		target.SUBI(target.SP, target.SP, 16),
		target.STR(target.LR, target.SP, 8),
		target.LDR(target.X16, target.X27, int16(jit.RecordEntry)),
		target.CBNZLabel(target.X16, call),
		target.ADRLabel(target.X16, m.entry),
	)
	a.Bind(call)
	a.Emit(
		target.BLR(target.X16),
		target.STR(target.X24, Ctx, int16(jit.OffsetBudget)),
	)
	switch len(l.Registers) {
	case 0:
	case 1:
		a.Emit(target.STR(register(0), Ctx, int16(jit.OffsetResults)))
	default:
		a.Emit(target.STP(register(0), register(1), Ctx, int16(jit.OffsetResults)))
	}
	a.Emit(
		target.LDR(target.LR, target.SP, 8),
		target.ADDI(target.SP, target.SP, 16),
		target.RET(),
	)
	return label
}

// Restore emits the Go entry's rewind stub after Enter: with the Go entry
// stub's loads, it rewinds the suspended continuation the innermost
// jit.Prompt holds under the Context.Rewind values Go delivered at the frame
// base, as a native RESUME of the function does, and calls the body through
// the rewind entry it wrote to the first record, past Enter's loads. It
// zeroes Context.Rewind first; an image rewind declines it leaves set and
// returns to Go before any write a reader sees.
func (m *Machine) Restore(a *asm.Assembler, s compile.Site) asm.Label {
	label, decline := a.Label(), a.Label()
	a.Bind(label)
	count, handle := m.vreg(), m.vreg()
	a.Emit(
		target.LDR(target.X25, Ctx, int16(jit.OffsetFB)),
		target.LDR(target.X27, Ctx, int16(jit.OffsetNext)),
		target.LDR(target.X24, Ctx, int16(jit.OffsetBudget)),
		target.LDR(count, Ctx, int16(jit.OffsetRewind)),
		target.STR(target.XZR, Ctx, int16(jit.OffsetRewind)),
		target.SUBI(count, count, 1),
		target.LDR(target.X16, Ctx, int16(jit.OffsetPrompt)),
		target.SUBI(target.X16, target.X16, uint16(jit.SizeofPrompt)),
		target.LDR(handle, target.X16, int16(jit.PromptCont)),
	)
	cont := m.container(a, handle)
	m.rewind(a, compile.Call{Callee: m.address, Stub: decline}, s, cont, count)
	a.Emit(target.BLabel(m.call))
	a.Bind(decline)
	a.Emit(target.MOVZ(target.X16, 1, 0), target.STR(target.X16, Ctx, int16(jit.OffsetRewind)), target.RET())
	return label
}

// Lower emits op and reports false when it has no ARM64 lowering. The
// function op belongs to has passed [ssa.Verify], which fixes op's operand and
// result counts and types.
func (m *Machine) Lower(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	switch op.Op {
	case ssa.OpConst:
		if len(op.Results) != 1 {
			return false
		}
		m.Const(a, s.Reg(op.Results[0]), op.Const)
		return true
	case ssa.OpLoad:
		return m.load(a, op, s)
	case ssa.OpStore:
		return m.store(a, op, s)
	case ssa.OpGuardKind:
		return m.guard(a, op, s)
	case ssa.OpGuardShape:
		return m.shape(a, op, s)
	case ssa.OpGuardValue:
		return m.value(a, op, s)
	case ssa.OpArrayView:
		return m.slice(a, op, s)
	case ssa.OpArrayBound:
		return m.bound(op, s)
	case ssa.OpGuardBounds:
		return limit(a, op, s)
	case ssa.OpBox:
		a.Emit(target.MOV(s.Reg(op.Results[0]), box(a, s, op.Args[0])))
		return true
	case ssa.OpRefRetain:
		m.retain(a, s.Reg(op.Args[0]))
		return true
	case ssa.OpRefRelease:
		m.release(a, s.Reg(op.Args[0]), s)
		return true
	case ssa.OpExec:
		switch op.Code {
		case instr.STRUCT_NEW:
			return m.structNew(a, op, s)
		case instr.ARRAY_APPEND:
			return m.arrayAppend(a, op, s)
		}
		return false
	default:
		return op.Op.Data() && m.data(a, op, s)
	}
}

// Branch transfers control to labels: TermBrIf takes labels[0] on nonzero,
// TermBrTable takes labels[i] for index i and the last label out of range. An
// edge to next falls through; an TermBrIf whose nonzero edge is next
// branches on the inverted condition instead. A fused compare's condition
// is read from the flags.
func (m *Machine) Branch(a *asm.Assembler, t ssa.Terminator, s compile.Site, labels []asm.Label, next asm.Label) {
	switch t.Term {
	case ssa.TermJump:
	case ssa.TermBrIf:
		yes, no, invert := labels[0], labels[1], labels[0] == next
		if invert {
			yes, no = no, yes
		}
		switch {
		case t.Args[0] == m.flag && invert:
			a.Emit(target.BCondLabel(jumps[m.cond^1], yes))
		case t.Args[0] == m.flag:
			a.Emit(target.BCondLabel(jumps[m.cond], yes))
		case invert:
			a.Emit(target.CBZLabel(s.Reg(t.Args[0]), yes))
		default:
			a.Emit(target.CBNZLabel(s.Reg(t.Args[0]), yes))
		}
		labels = []asm.Label{no}
	case ssa.TermBrTable:
		index := s.Reg(t.Args[0])
		scratch := target.X16
		if index.Width() == asm.Width32 {
			scratch = target.W16
		}
		for i, label := range labels[:len(labels)-1] {
			if i <= imm12 {
				a.Emit(target.CMPI(index, uint16(i)), target.BCondLabel(target.OpBEQ, label))
			} else {
				a.Emit(target.LDI(scratch, uint64(i))...)
				a.Emit(target.CMP(index, scratch), target.BCondLabel(target.OpBEQ, label))
			}
		}
	}
	if last := labels[len(labels)-1]; last != next {
		a.Emit(target.BLabel(last))
	}
}

// Return boxes results into the interpreter's return slots. TermReturn then
// releases reference-capable frame slots, matching stack-code RETURN. Every
// result is boxed before a slot is released or cleared. A raw i64 reaches it
// already boxed by compile's box pass, so only a narrow scalar boxes here, and
// that never exits.
func (m *Machine) Return(a *asm.Assembler, t ssa.Terminator, s compile.Site) {
	registers := t.Term == ssa.TermReturn && len(m.registers) > 0
	words := make([]asm.Reg, len(t.Args))
	for i, v := range t.Args {
		words[i] = s.Reg(v)
		if s.Type(v) != ssa.TypeRef && (!registers || m.registers[i] == types.KindRef) {
			word := m.vreg()
			a.Emit(target.MOV(word, box(a, s, v)))
			words[i] = word
		}
	}
	base := len(m.kinds)
	if t.Term == ssa.TermReturn {
		base = 0
		if slices.Contains(m.borrows, true) {
			skip := a.Label()
			a.Emit(
				target.ADDI(target.X16, Ctx, uint16(jit.OffsetRecords+jit.SizeofRecord)),
				target.CMP(target.X27, target.X16),
				target.BCondLabel(target.OpBNE, skip),
			)
			for i, borrowed := range m.borrows {
				if !borrowed {
					continue
				}
				word := m.vreg()
				a.Emit(target.LDR(word, target.X25, int16(i*8)))
				m.release(a, word, s)
			}
			a.Bind(skip)
		}
		for i, k := range m.kinds {
			switch k.Repr() {
			case types.KindI32, types.KindF32, types.KindF64:
				continue
			}
			if i < len(m.borrows) && m.borrows[i] {
				a.Emit(target.STR(target.XZR, target.X25, int16(i*8)))
				continue
			}
			word := m.vreg()
			a.Emit(target.LDR(word, target.X25, int16(i*8)))
			m.release(a, word, s)
			a.Emit(target.STR(target.XZR, target.X25, int16(i*8)))
		}
	}
	if registers {
		for i, word := range words {
			convention(a, word, i, false)
		}
		a.Emit(target.USE(target.X0))
		if len(t.Args) > 1 {
			a.Emit(target.USE(target.X1))
		}
	} else {
		for i, word := range words {
			a.Emit(target.STR(word, target.X25, int16((base+i)*8)))
		}
	}
	a.Emit(target.SUBI(target.X24, target.X24, 1), target.BLabel(m.end))
}

// Budget counts units off X24, the pinned budget, and branches to safepoint
// when it is spent.
func (m *Machine) Budget(a *asm.Assembler, safepoint asm.Label, units int64) {
	if units < 1<<12 {
		a.Emit(target.SUBSI(target.X24, target.X24, uint16(units)))
	} else {
		a.Emit(target.LDI(target.X16, uint64(units))...)
		a.Emit(target.SUBS(target.X24, target.X24, target.X16))
	}
	a.Emit(target.BCondLabel(target.OpBLE, safepoint))
}

// Exit stores words to Context.Results, X27 to Context.Next and X24 to
// Context.Budget (their only writer, so both are exact at every exit),
// writes the exit id, then calls the preserving stub through EXIT; a
// resumed exit reloads X24,
// which Go may have refilled. EXIT has BLR encoding with FlowNext, so use
// intervals stay live across the stub; a non-resuming exit does not resume
// and other exits resume in native code.
func (m *Machine) Exit(a *asm.Assembler, id int, k jit.Kind, words, uses []asm.VReg) {
	var done asm.Label
	if k == jit.ExitRelease {
		// The last reference goes to Context.Released while it has room, for
		// the interpreter to release at its next exit; else it exits now.
		full := a.Label()
		done = a.Label()
		a.Emit(
			target.LDR(target.X17, Ctx, int16(jit.OffsetFree)),
			target.CBZLabel(target.X17, full),
			target.SUBI(target.X17, target.X17, 1),
			target.STR(target.X17, Ctx, int16(jit.OffsetFree)),
			target.LSLI(target.X17, target.X17, 3),
			target.ADD(target.X16, Ctx, target.X17),
			target.STR(words[0], target.X16, int16(jit.OffsetReleased)),
			target.BLabel(done),
		)
		a.Bind(full)
		defer a.Bind(done)
	}
	for i, w := range words {
		a.Emit(target.STR(w, Ctx, int16(int(jit.OffsetResults)+8*i)))
	}
	a.Emit(
		target.STR(target.X27, Ctx, int16(jit.OffsetNext)),
		target.STR(target.X24, Ctx, int16(jit.OffsetBudget)),
	)
	a.Emit(target.LDI(target.X16, uint64(id))...)
	a.Emit(target.STR(target.X16, Ctx, int16(jit.OffsetExit)))
	stub := jit.OffsetStub
	if m.ints {
		stub = jit.OffsetInts
	}
	a.Emit(
		target.LDR(target.X16, Ctx, int16(stub)),
		target.EXIT(target.X16),
	)
	for _, u := range uses {
		a.Emit(target.USE(u))
	}
	if !k.Resumes() {
		a.Emit(target.BRK(0))
		return
	}
	a.Emit(target.LDR(target.X24, Ctx, int16(jit.OffsetBudget)))
	if k == jit.ExitBox {
		a.Emit(target.LDR(target.X16, Ctx, int16(jit.OffsetResults)))
	}
}

// Spill saves a value in a fixed spill slot.
func (m *Machine) Spill(a *asm.Assembler, reg asm.VReg, slot int) {
	a.Emit(target.New().Spill(reg, slot))
}

// Results loads each exit result from Context.Results.
func (m *Machine) Results(a *asm.Assembler, regs []asm.VReg) {
	for i, r := range regs {
		a.Emit(target.LDR(r, Ctx, int16(int(jit.OffsetResults)+8*i)))
	}
}

// Call writes boxed arguments at the callee frame base and, when Generic,
// branches to Stub, which serves the call and resumes at Join. Otherwise it
// passes each register-convention argument in its register (a scalar to a ref
// parameter as its boxed slot word) and a closure callee's upvals base through
// Context.Upvals when Upvals,
// and dispatches through Context.Natives, or, when Self, branches directly to
// the unit's own entry. Missing code, depth, or space takes ExitCall, which
// resumes at Join; an owned Target is released once a native callee returns,
// a borrowed one left alone.
func (m *Machine) Call(a *asm.Assembler, c compile.Call, s compile.Site) bool {
	if 8*(c.Base+c.Size) > imm12 {
		return false
	}
	var made []int
	for i, v := range c.Args {
		a.Emit(target.STR(box(a, s, v, made...), target.X25, int16((c.Base+i)*8)))
		if s.Type(v) == ssa.TypeI64 {
			made = append(made, c.Base+i)
		}
	}
	if c.Generic {
		a.Emit(target.BLabel(c.Stub))
		m.join(a, c, s)
		return true
	}
	var code asm.VReg
	if !c.Self && !c.Start {
		code = m.native(a, c)
	}
	a.Emit(
		target.ADDI(target.X16, target.X25, uint16(8*(c.Base+c.Size))),
		target.LDR(target.X17, Ctx, int16(jit.OffsetTop)),
		target.CMP(target.X16, target.X17),
		target.BCondLabel(target.OpBHI, c.Stub),
		target.LDR(target.X17, Ctx, int16(jit.OffsetEdge)),
		target.CMP(target.X27, target.X17),
		target.BCondLabel(target.OpBCS, c.Stub),
	)
	a.Emit(target.SUBSI(target.X24, target.X24, 1), target.BCondLabel(target.OpBLE, c.Safepoint))
	a.Bind(c.Resume)
	if c.Start {
		code = m.start(a, c, s)
	}
	if c.Upvals {
		upvals := m.container(a, s.Reg(c.Target))
		a.Emit(
			target.LDR(upvals, upvals, int16(jit.OffsetClosureUpvals)),
			target.STR(upvals, Ctx, int16(jit.OffsetUpvals)),
		)
	}
	a.Emit(target.ADDI(target.X25, target.X25, uint16(8*c.Base)))

	for i, k := range c.Arguments {
		if k == types.KindRef && s.Type(c.Args[i]) != ssa.TypeRef {
			a.Emit(target.LDR(register(i), target.X25, int16(8*i)))
			continue
		}
		convention(a, s.Reg(c.Args[i]), i, false)
	}
	if c.Self {
		a.Emit(target.BLLabel(m.entry))
	} else {
		a.Emit(target.BLR(code))
	}
	a.Bind(c.Return)
	if c.Point != nil {
		a.Emit(target.MARK(c.Point.Pad))
	}

	// The call reads its argument registers, so they stay live past a reload
	// of its target.
	for i := range c.Arguments {
		a.Emit(target.USE(register(i)))
	}
	for i := range c.Registers {
		a.Emit(target.DEF(register(i)))
	}
	for _, u := range c.Live {
		a.Emit(target.USE(u))
	}
	a.Emit(target.SUBI(target.X25, target.X25, uint16(8*c.Base)))
	if c.Start {
		m.finish(a, c, s)
		return true
	}
	if c.Owned {
		m.release(a, s.Reg(c.Target), s)
	}
	if len(c.Registers) == 0 {
		m.join(a, c, s)
		return true
	}
	for j, v := range c.Results {
		convention(a, s.Reg(v), j, true)
	}
	a.Bind(c.Join)
	return true
}

// Move copies src into dst of the same bank.
func (m *Machine) Move(a *asm.Assembler, dst, src asm.VReg) {
	if dst.Type() == asm.RegTypeFloat {
		a.Emit(target.FMOV(dst, src))
		return
	}
	a.Emit(target.MOV(dst, src))
}

// Const loads word into dst, by dst's register bank.
func (m *Machine) Const(a *asm.Assembler, dst asm.VReg, word uint64) {
	if dst.Type() != asm.RegTypeFloat {
		a.Emit(target.LDI(dst, word)...)
		return
	}
	if dst.Width() == asm.Width32 {
		a.Emit(target.LDI(target.X16, uint64(uint32(word)))...)
		a.Emit(target.FMOV(dst, target.W16))
		return
	}
	a.Emit(target.LDI(target.X16, word)...)
	a.Emit(target.FMOV(dst, target.X16))
}

// Suspend emits c as compile.Suspend describes: the search and checks
// first, then the image Interpreter.suspend writes, scalar by scalar. At the
// prompt's body root, the common case, the image's sizes are static; deeper,
// the activations between unwind through their callers' pads, and the
// prompts the search skipped become the image's inner prompts. Its stores
// reach past the operands below the SUSPEND to its values and the handle,
// slots the call checked against Context.Top only for the function's own,
// so a suspension they would overrun falls back before any of them.
func (m *Machine) Suspend(a *asm.Assembler, c compile.Suspend, s compile.Site) {
	m.layout = s.Continuation()
	layout, p := m.layout, c.Point
	size, n := p.Base, len(c.Params)
	retry, search, skip, deep, ready := a.Label(), a.Label(), a.Label(), a.Label(), a.Label()
	a.Emit(target.LDI(target.X16, uint64(8*max(size+n, n+1)))...)
	a.Emit(
		target.ADD(target.X16, target.X25, target.X16),
		target.LDR(target.X17, Ctx, int16(jit.OffsetTop)),
		target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBHI, c.Overflow),
	)
	m.operands(a, c, s)
	a.Bind(retry)
	prompt, next, handle := m.vreg(), m.vreg(), m.vreg()
	a.Emit(target.LDR(prompt, Ctx, int16(jit.OffsetPrompt)))
	a.Bind(search)
	a.Emit(
		target.SUBI(prompt, prompt, uint16(jit.SizeofPrompt)),
		target.LDR(target.X16, prompt, int16(jit.PromptTags)),
		target.TSTI(target.X16, 1<<c.Bit),
		target.BCondLabel(target.OpBEQ, skip),
		target.LDR(next, prompt, int16(jit.PromptNext)),
		target.LDR(handle, prompt, int16(jit.PromptCont)),
	)
	m.count(a, handle, c.Fallback)
	cont := m.container(a, handle)
	prepare, resume := s.Prepare(handle)
	a.Emit(
		target.CMP(next, target.X27), target.BCondLabel(target.OpBNE, deep),
		target.CMPI(target.X17, 1), target.BCondLabel(target.OpBNE, ready),
	)

	a.Emit(
		target.LDR(target.X16, cont, int16(layout.Frames+jit.OffsetSliceCap)),
		target.CBZLabel(target.X16, ready),
	)
	frames := m.vreg()
	a.Emit(target.LDR(frames, cont, int16(layout.Frames)))
	m.owner(a, frames, p.Function, ready)
	a.Emit(target.LDR(target.X16, cont, int16(layout.Stack+jit.OffsetSliceCap)))
	a.Emit(target.LDI(target.X17, uint64(size))...)
	a.Emit(target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBCC, ready))
	m.flush(a, p, s)
	data := m.vreg()
	a.Emit(target.LDR(data, cont, int16(layout.Stack)))
	for j := range size {
		a.Emit(target.LDR(target.X16, target.X25, int16(8*j)), target.STR(target.X16, data, int16(8*j)))
	}
	for _, field := range []struct {
		base   asm.Reg
		offset uintptr
		word   uint64
	}{
		{cont, layout.Stack + jit.OffsetSliceLen, uint64(size)},
		{frames, layout.Frame.IP, uint64(p.IP)},
		{frames, layout.Frame.BP, 0},
		{cont, layout.Frames + jit.OffsetSliceLen, 1},
		{cont, layout.Mark, uint64(c.Bit) + 1},
	} {
		a.Emit(target.LDI(target.X16, field.word)...)
		a.Emit(target.STR(target.X16, field.base, int16(field.offset)))
	}
	m.mark(a, frames, p.Mark)
	a.Emit(target.MOVZ(target.X16, 1, 0), target.STRB(target.X16, frames, int16(layout.Frame.Release)))
	a.Emit(target.LDI(target.X16, uint64(layout.Suspended))...)
	a.Emit(target.STRB(target.X16, cont, int16(layout.State)))
	for j, v := range c.Params {
		word := asm.Reg(target.X16)
		if s.Type(v) == ssa.TypeI64 {
			a.Emit(target.LDR(target.X16, target.X25, int16(8*(size+j))))
		} else {
			word = box(a, s, v)
		}
		a.Emit(target.STR(word, target.X25, int16(8*j)))
	}
	a.Emit(target.STR(handle, target.X25, int16(8*n)))
	for j := n + 1; j < size+n; j++ {
		a.Emit(target.STR(target.XZR, target.X25, int16(8*j)))
	}
	a.Emit(target.SUBI(target.X24, target.X24, 1), target.BLabel(m.end))

	a.Bind(ready)
	a.Emit(
		target.STR(prompt, Ctx, int16(jit.OffsetUnwind+jit.UnwindPrompt)),
		target.MOVZ(target.X16, 1, 0), target.STR(target.X16, Ctx, int16(jit.OffsetUnwind+jit.UnwindFrames)),
		target.STR(target.XZR, Ctx, int16(jit.OffsetUnwind+jit.UnwindPrompts)),
	)
	m.limit(a, size)
	a.Emit(target.BLabel(prepare))

	a.Bind(deep)
	a.Emit(
		target.CMP(next, target.X27), target.BCondLabel(target.OpBHI, c.Fallback),
		target.STR(prompt, Ctx, int16(jit.OffsetUnwind+jit.UnwindPrompt)),
		target.LDR(target.X16, Ctx, int16(jit.OffsetPrompt)),
		target.SUB(target.X16, target.X16, prompt),
		target.LSRI(target.X16, target.X16, uint8(bits.TrailingZeros64(uint64(jit.SizeofPrompt)))),
		target.SUBI(target.X16, target.X16, 1),
		target.STR(target.X16, Ctx, int16(jit.OffsetUnwind+jit.UnwindPrompts)),
	)
	walk, walked := a.Label(), a.Label()
	at := m.vreg()
	a.Emit(target.MOV(at, next))
	a.Bind(walk)
	a.Emit(
		target.CMP(at, target.X27), target.BCondLabel(target.OpBEQ, walked),
		target.LDR(target.X16, at, int16(jit.RecordPC)),
		target.LDR(target.W16, target.X16, 0),
	)
	a.Emit(target.LDI(target.X17, target.MarkMask)...)
	a.Emit(target.AND(target.X16, target.X16, target.X17))
	expect(a, target.MarkBits, c.Fallback)
	a.Emit(target.ADDI(at, at, uint16(jit.SizeofRecord)), target.BLabel(walk))
	a.Bind(walked)
	j := m.depth(a, next)
	a.Emit(
		target.ADDI(target.X16, j, 1),
		target.STR(target.X16, Ctx, int16(jit.OffsetUnwind+jit.UnwindFrames)),
	)
	m.limit(a, size)
	m.count(a, handle, c.Fallback)
	a.Emit(target.CMPI(target.X17, 1), target.BCondLabel(target.OpBNE, prepare))
	a.Emit(
		target.LDR(target.X16, cont, int16(layout.Frames+jit.OffsetSliceCap)),
		target.CMP(target.X16, j), target.BCondLabel(target.OpBLS, prepare),
		target.LDR(target.X16, cont, int16(layout.Prompts+jit.OffsetSliceCap)),
		target.LDR(target.X17, Ctx, int16(jit.OffsetUnwind+jit.UnwindPrompts)),
		target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBCC, prepare),
	)
	frame := m.frame(a, cont, j)
	m.owner(a, frame, p.Function, prepare)
	root := m.root(a, next)
	a.Emit(
		target.LDR(target.X16, Ctx, int16(jit.OffsetUnwind+jit.UnwindEnd)),
		target.SUB(target.X16, target.X16, root),
		target.LSRI(target.X16, target.X16, 3),
		target.LDR(target.X17, cont, int16(layout.Stack+jit.OffsetSliceCap)),
		target.CMP(target.X17, target.X16), target.BCondLabel(target.OpBCC, prepare),
	)
	a.Emit(target.LDI(target.X16, uint64(c.Bit)+1)...)
	a.Emit(target.STR(target.X16, cont, int16(layout.Mark)))
	m.flush(a, p, s)
	for j, v := range c.Params {
		if s.Type(v) != ssa.TypeI64 {
			a.Emit(target.STR(box(a, s, v), target.X25, int16(8*(size+j))))
		}
	}
	m.place(a, frame, root, p)
	if !m.unwinds {
		m.unwind, m.unwinds = a.Label(), true
	}
	a.Emit(target.LDI(target.X16, uint64(n))...)
	a.Emit(
		target.STR(target.X16, Ctx, int16(jit.OffsetUnwind+jit.UnwindParams)),
		target.BLabel(m.unwind),
	)
	a.Bind(skip)
	a.Emit(
		target.LDR(target.X16, prompt, int16(jit.PromptTakes)),
		target.TSTI(target.X16, 1<<c.Bit),
		target.BCondLabel(target.OpBNE, c.Fallback),
		target.BLabel(search),
	)
	a.Bind(resume)
	a.Emit(target.BLabel(retry))
	a.Bind(p.Return)
}

// Pad emits the unwind pad of p, a call's Point: entered from the callee's
// unwind with X25 at the callee frame, it flushes p's values to their slots,
// retains each parameter the callee borrowed of a lent value, writes this
// activation's frame of the image and the callee frame's release, at a
// Start call pops the call's prompt into the image's inner prompts, and
// unwinds on: at the body root it finishes the image, else it leaves for
// its own caller's pad. A frame of another function, or an inner prompt
// whose clause is another RESUME's, takes the prepare exit first.
func (m *Machine) Pad(a *asm.Assembler, p compile.Point, s compile.Site) {
	m.layout = s.Continuation()
	a.Bind(p.Pad)
	a.Emit(target.SUBI(target.X25, target.X25, uint16(8*p.Base)))
	m.flush(a, p, s)
	for _, q := range p.Lent {
		lent := m.vreg()
		a.Emit(target.LDR(lent, target.X25, int16(8*(p.Base+q))))
		m.retain(a, lent)
	}
	prompt, next, handle := m.vreg(), m.vreg(), m.vreg()
	a.Emit(
		target.LDR(prompt, Ctx, int16(jit.OffsetUnwind+jit.UnwindPrompt)),
		target.LDR(next, prompt, int16(jit.PromptNext)),
		target.LDR(handle, prompt, int16(jit.PromptCont)),
	)
	check := a.Label()
	a.Bind(check)
	cont := m.container(a, handle)
	prepare, resume := s.Prepare(handle)
	j := m.depth(a, next)
	frame := m.frame(a, cont, j)
	m.owner(a, frame, p.Function, prepare)
	var inner, slot asm.VReg
	if p.Start != nil {
		inner, slot = m.inner(a, cont, prepare, p)
	}
	root := m.root(a, next)
	m.place(a, frame, root, p)
	if p.Start != nil {
		pl := m.layout.Prompt
		a.Emit(target.ADDI(target.X16, j, 1), target.STR(target.X16, slot, int16(pl.FP)))
		a.Emit(target.LDI(target.X16, uint64(8*p.Base))...)
		a.Emit(
			target.ADD(target.X16, target.X25, target.X16),
			target.SUB(target.X16, target.X16, root),
			target.LSRI(target.X16, target.X16, 3),
			target.STR(target.X16, slot, int16(pl.SP)),
			target.LDR(target.X16, inner, int16(jit.PromptCont)),
			target.SBFX(target.X16, target.X16, 0, 32),
			target.STR(target.X16, slot, int16(pl.Cont)),
			target.STR(inner, Ctx, int16(jit.OffsetPrompt)),
		)
	}
	if p.Owned {
		a.Emit(target.MOVZ(target.X16, 1, 0))
	} else {
		a.Emit(target.MOV(target.X16, target.XZR))
	}
	if !m.unwinds {
		m.unwind, m.unwinds = a.Label(), true
	}
	if !m.completes {
		m.completion, m.completes = a.Label(), true
	}
	a.Emit(
		target.STRB(target.X16, frame, int16(m.layout.Frame.Size+m.layout.Frame.Release)),
		target.CMP(target.X27, next), target.BCondLabel(target.OpBEQ, m.completion),
		target.BLabel(m.unwind),
	)
	a.Bind(resume)
	a.Emit(target.BLabel(check))
}

// Rewind emits the rewind entry of p: the activation's prologue, without
// zeroing its locals, then the reload of every value the code past p reads,
// each lent parameter released, as Pad retained them.
// At a call it enters the callee frame's own entry, the next record's
// Entry, with the call's return address as its link, at a Start call once
// it pushed the call's prompt, whose handle the resumer left in the slot
// (rewind); at a SUSPEND it loads the delivered values and continues past
// it.
func (m *Machine) Rewind(a *asm.Assembler, p compile.Point, s compile.Site) {
	a.Bind(p.Entry)
	// The entry names its mark, which rewind reads before it enters.
	a.Emit(target.MARKImm(uint16(p.Mark)), target.MARKImm(uint16(p.Mark>>16)))
	push(a)
	for i, o := range p.Stack {
		a.Emit(target.LDR(s.Reg(o.Value), target.X25, int16(8*(p.Slots+i))))
	}
	for _, local := range p.Locals {
		a.Emit(target.LDR(s.Reg(local.Value), target.X25, int16(8*local.Index)))
	}
	for _, v := range p.Consts {
		word, _ := s.Const(v)
		m.Const(a, s.Reg(v), word)
	}
	for i, r := range p.Params {
		if r == (asm.VReg{}) {
			continue
		}
		a.Emit(target.LDR(r, target.X25, int16(8*i)))
		if p.Arguments[i].Repr() == types.KindI64 {
			a.Emit(target.SBFX(r, r, 0, types.VBits))
		}
	}
	for _, q := range p.Lent {
		lent := m.vreg()
		a.Emit(target.LDR(lent, target.X25, int16(8*(p.Base+q))))
		m.release(a, lent, s)
	}
	if c := p.Start; c != nil {
		prompt := m.vreg()
		a.Emit(
			target.LDR(prompt, Ctx, int16(jit.OffsetPrompt)),
			target.ADDI(target.X16, target.X27, uint16(jit.SizeofRecord)),
			target.STR(target.X16, prompt, int16(jit.PromptNext)),
			target.LDR(s.Reg(c.Target), prompt, int16(jit.PromptCont)),
		)
		m.tags(a, prompt, c)
		a.Emit(
			target.ADDI(prompt, prompt, uint16(jit.SizeofPrompt)),
			target.STR(prompt, Ctx, int16(jit.OffsetPrompt)),
		)
	}
	if p.Results != nil {
		for i, v := range p.Results {
			a.Emit(target.LDR(s.Reg(v), target.X25, int16(8*(p.Base+i))))
		}
		a.Emit(target.BLabel(p.Return))
		return
	}
	a.Emit(
		target.ADDI(target.X25, target.X25, uint16(8*p.Base)),
		target.LDR(target.X16, target.X27, int16(jit.RecordEntry)),
		target.ADRLabel(target.LR, p.Return),
		target.BR(target.X16),
	)
}

// operands boxes c's wide params into their operand slots, before the
// suspension changes anything a refused box's deopt reads: the image, the
// frame's slots, or the handle its prompt holds (engine.prepare). A box of
// another kind is never refused, so it is made where it is stored.
func (m *Machine) operands(a *asm.Assembler, c compile.Suspend, s compile.Site) {
	var made []int
	for j, v := range c.Params {
		if s.Type(v) == ssa.TypeI64 {
			a.Emit(target.STR(box(a, s, v, made...), target.X25, int16(8*(c.Point.Base+j))))
			made = append(made, c.Point.Base+j)
		}
	}
}

// inner returns the prompt a Start call's pad pops, the innermost, and its
// slot of the image's inner prompts, past those of the prompts below it the
// suspension skipped, once the slot's clause has p's site: else it takes
// prepare.
func (m *Machine) inner(a *asm.Assembler, cont asm.VReg, prepare asm.Label, p compile.Point) (prompt, slot asm.VReg) {
	pl := m.layout.Prompt
	prompt, slot = m.vreg(), m.vreg()
	a.Emit(
		target.LDR(prompt, Ctx, int16(jit.OffsetPrompt)),
		target.SUBI(prompt, prompt, uint16(jit.SizeofPrompt)),
		target.LDR(target.X16, Ctx, int16(jit.OffsetUnwind+jit.UnwindPrompt)),
		target.SUB(target.X16, prompt, target.X16),
		target.LSRI(target.X16, target.X16, uint8(bits.TrailingZeros64(uint64(jit.SizeofPrompt)))),
		target.SUBI(target.X16, target.X16, 1),
	)
	a.Emit(target.LDI(target.X17, uint64(pl.Size))...)
	a.Emit(
		target.MUL(target.X16, target.X16, target.X17),
		target.LDR(slot, cont, int16(m.layout.Prompts)),
		target.ADD(slot, slot, target.X16),
		target.LDR(target.X16, slot, int16(pl.Clause)),
		target.CBZLabel(target.X16, prepare),
		target.LDR(target.X16, target.X16, int16(pl.Site)),
	)
	expect(a, uint64(p.Function)<<32|uint64(p.IP), prepare)
	return prompt, slot
}

// flush writes p's values, every reference among them owned, to their
// slots, boxed: what engine.frame does with an exit map. A promoted any
// local's slot still holds its entry word, whose reference it releases, as
// engine.writeback does.
func (m *Machine) flush(a *asm.Assembler, p compile.Point, s compile.Site) {
	for i, o := range p.Stack {
		a.Emit(target.STR(box(a, s, o.Value), target.X25, int16(8*(p.Slots+i))))
	}
	for _, local := range p.Locals {
		slot := ssa.Slot{Space: ssa.SpaceLocal, Index: local.Index}
		if s.Slot(slot) == ssa.TypeRef && s.Type(local.Value) != ssa.TypeRef {
			old := m.vreg()
			a.Emit(target.LDR(old, target.X25, int16(8*local.Index)))
			m.release(a, old, s)
		}
		a.Emit(target.STR(box(a, s, local.Value), target.X25, int16(8*local.Index)))
	}
}

// limit stores the address past the activation's slots below base,
// Context.Unwind.End: where the image's slots end at a SUSPEND.
func (m *Machine) limit(a *asm.Assembler, base int) {
	a.Emit(target.LDI(target.X16, uint64(8*base))...)
	a.Emit(
		target.ADD(target.X16, target.X25, target.X16),
		target.STR(target.X16, Ctx, int16(jit.OffsetUnwind+jit.UnwindEnd)),
	)
}

// depth is the image index of the running activation's frame: its records
// past next, the end of the body root's record.
func (m *Machine) depth(a *asm.Assembler, next asm.VReg) asm.VReg {
	j := m.vreg()
	a.Emit(target.SUB(j, target.X27, next), target.LSRI(j, j, uint8(bits.TrailingZeros64(uint64(jit.SizeofRecord)))))
	return j
}

// root is the frame base of the body root whose record ends at next.
func (m *Machine) root(a *asm.Assembler, next asm.VReg) asm.VReg {
	fb := m.vreg()
	a.Emit(
		target.SUBI(fb, next, uint16(jit.SizeofRecord)),
		target.LDR(fb, fb, int16(jit.RecordFB)),
	)
	return fb
}

// frame is the address of frame j of cont's image.
func (m *Machine) frame(a *asm.Assembler, cont, j asm.VReg) asm.VReg {
	f := m.vreg()
	a.Emit(target.LDI(target.X16, uint64(m.layout.Frame.Size))...)
	a.Emit(
		target.MUL(target.X16, j, target.X16),
		target.LDR(f, cont, int16(m.layout.Frames)),
		target.ADD(f, f, target.X16),
	)
	return f
}

// owner branches to miss unless frame, a frame of an image, runs the
// function at addr through its own reference, so its stack code and
// upvals are already the function's.
func (m *Machine) owner(a *asm.Assembler, frame asm.VReg, addr int, miss asm.Label) {
	a.Emit(target.LDR(target.X16, frame, int16(m.layout.Frame.Addr)))
	expect(a, uint64(addr), miss)
	a.Emit(target.LDR(target.X16, frame, int16(m.layout.Frame.Ref)))
	expect(a, uint64(addr), miss)
}

// complete emits the completion block: at the body root, X25 its frame base, it
// copies the image's slots up to Context.Unwind.End, sets the image's
// lengths, its inner prompts' included, the root frame's release, and the
// suspended state, delivers the
// tag's params and the handle at the frame base, zeroing the slots above
// them up to the params' old end, and returns to the resumer.
func (m *Machine) complete(a *asm.Assembler) {
	layout := m.layout
	a.Bind(m.completion)
	handle, cont, data, at, end := m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg()
	a.Emit(
		target.LDR(target.X16, Ctx, int16(jit.OffsetUnwind+jit.UnwindPrompt)),
		target.LDR(handle, target.X16, int16(jit.PromptCont)),
	)
	a.Emit(target.SBFX(cont, handle, 0, 32), target.LSLI(cont, cont, 4))
	a.Emit(
		target.LDR(target.X16, Ctx, int16(jit.OffsetHeap)),
		target.ADD(cont, target.X16, cont),
		target.LDR(cont, cont, int16(jit.OffsetData)),
		target.LDR(target.X16, cont, int16(layout.Frames)),
		target.MOVZ(target.X17, 1, 0),
		target.STRB(target.X17, target.X16, int16(layout.Frame.Release)),
		target.LDR(end, Ctx, int16(jit.OffsetUnwind+jit.UnwindEnd)),
		target.LDR(data, cont, int16(layout.Stack)),
		target.MOV(at, target.X25),
	)
	copied, moved, cleared := a.Label(), a.Label(), a.Label()
	copying, moving, clearing := a.Label(), a.Label(), a.Label()
	a.Bind(copying)
	a.Emit(
		target.CMP(at, end), target.BCondLabel(target.OpBEQ, copied),
		target.LDR(target.X16, at, 0), target.STR(target.X16, data, 0),
		target.ADDI(at, at, 8), target.ADDI(data, data, 8), target.BLabel(copying),
	)
	a.Bind(copied)
	a.Emit(
		target.SUB(target.X16, end, target.X25), target.LSRI(target.X16, target.X16, 3),
		target.STR(target.X16, cont, int16(layout.Stack+jit.OffsetSliceLen)),
		target.LDR(target.X16, Ctx, int16(jit.OffsetUnwind+jit.UnwindFrames)),
		target.STR(target.X16, cont, int16(layout.Frames+jit.OffsetSliceLen)),
		target.LDR(target.X16, Ctx, int16(jit.OffsetUnwind+jit.UnwindPrompts)),
		target.STR(target.X16, cont, int16(layout.Prompts+jit.OffsetSliceLen)),
	)
	a.Emit(target.LDI(target.X16, uint64(layout.Suspended))...)
	params := m.vreg()
	a.Emit(
		target.STRB(target.X16, cont, int16(layout.State)),
		target.LDR(params, Ctx, int16(jit.OffsetUnwind+jit.UnwindParams)),
		target.MOV(at, target.X25),
	)
	a.Bind(moving)
	a.Emit(
		target.CBZLabel(params, moved),
		target.LDR(target.X16, end, 0), target.STR(target.X16, at, 0),
		target.ADDI(end, end, 8), target.ADDI(at, at, 8), target.SUBI(params, params, 1), target.BLabel(moving),
	)
	a.Bind(moved)
	a.Emit(target.STR(handle, at, 0), target.ADDI(at, at, 8))
	a.Bind(clearing)
	a.Emit(
		target.CMP(at, end), target.BCondLabel(target.OpBCS, cleared),
		target.STR(target.XZR, at, 0), target.ADDI(at, at, 8), target.BLabel(clearing),
	)
	a.Bind(cleared)
	a.Emit(target.SUBI(target.X24, target.X24, 1), target.BLabel(m.end))
}

// place writes frame's resume ip, its base relative to root, the body root's
// frame base, and p's mark.
func (m *Machine) place(a *asm.Assembler, frame, root asm.VReg, p compile.Point) {
	m.mark(a, frame, p.Mark)
	a.Emit(target.LDI(target.X16, uint64(p.IP))...)
	a.Emit(
		target.STR(target.X16, frame, int16(m.layout.Frame.IP)),
		target.SUB(target.X16, target.X25, root),
		target.LSRI(target.X16, target.X16, 3),
		target.STR(target.X16, frame, int16(m.layout.Frame.BP)),
	)
}

// mark writes frame's mark.
func (m *Machine) mark(a *asm.Assembler, frame asm.VReg, mark uint32) {
	a.Emit(target.LDI(target.X16, uint64(mark))...)
	a.Emit(target.STRW(target.W16, frame, int16(m.layout.Frame.Mark)))
}

// start deopts unless the handle c.Target holds is a guest continuation over
// c.Callee, fresh or, when c.Tags is nonzero, suspended, and returns the code
// the call enters. A fresh one is marked running and its reference to
// c.Callee moves to the callee frame, as Interpreter.start does; a suspended
// one is rewound. A nonzero c.Tags or a Point then pushes the callee's
// prompt.
func (m *Machine) start(a *asm.Assembler, c compile.Call, s compile.Site) asm.VReg {
	layout, deopt := s.Continuation(), s.Deopt()
	slot := m.heap(a, s.Reg(c.Target))
	a.Emit(target.LDR(target.X16, slot, 0))
	expect(a, uint64(layout.Itab), deopt)
	cont, code := m.vreg(), asm.VReg{}
	a.Emit(
		target.LDR(cont, slot, int16(jit.OffsetData)),
		target.LDR(target.X16, cont, int16(layout.Fn)), target.CBNZLabel(target.X16, deopt),
		target.LDRB(target.X16, cont, int16(layout.State)), target.CMPI(target.X16, uint16(layout.Fresh)),
	)
	fresh, run := a.Label(), a.Label()
	if c.Tags == 0 {
		a.Emit(target.BCondLabel(target.OpBNE, deopt))
	} else {
		a.Emit(target.BCondLabel(target.OpBEQ, fresh), target.CMPI(target.X16, uint16(layout.Suspended)), target.BCondLabel(target.OpBNE, deopt))
		code = m.rewind(a, c, s, cont, asm.VReg{})
		a.Emit(target.BLabel(run))
	}
	a.Bind(fresh)
	a.Emit(target.LDR(target.X16, cont, int16(layout.Held)))
	expect(a, uint64(c.Callee), deopt)
	entry := m.native(a, c)
	if code == (asm.VReg{}) {
		code = entry
	} else {
		a.Emit(target.MOV(code, entry))
	}
	a.Emit(target.LDI(target.X16, uint64(layout.Running))...)
	a.Emit(target.STRB(target.X16, cont, int16(layout.State)), target.STR(target.XZR, cont, int16(layout.Held)))
	a.Bind(run)
	if c.Tags == 0 && c.Point == nil {
		return code
	}
	a.Emit(
		target.LDR(target.X16, Ctx, int16(jit.OffsetPrompt)),
		target.ADDI(target.X17, target.X27, uint16(jit.SizeofRecord)),
		target.STR(target.X17, target.X16, int16(jit.PromptNext)),
		target.STR(s.Reg(c.Target), target.X16, int16(jit.PromptCont)),
	)
	m.tags(a, target.X16, &c)
	a.Emit(
		target.ADDI(target.X16, target.X16, uint16(jit.SizeofPrompt)),
		target.STR(target.X16, Ctx, int16(jit.OffsetPrompt)),
	)
	return code
}

// tags writes c's Tags and Takes to the jit.Prompt at prompt.
func (m *Machine) tags(a *asm.Assembler, prompt asm.Reg, c *compile.Call) {
	a.Emit(target.LDI(target.X17, c.Tags)...)
	takes := asm.Reg(target.X17)
	if c.Takes != c.Tags {
		takes = m.vreg()
		a.Emit(target.LDI(takes, c.Takes)...)
	}
	a.Emit(target.STP(target.X17, takes, prompt, int16(jit.PromptTags)))
}

// rewind returns the rewind entry of the first frame of cont, the suspended
// continuation c.Target holds, once it has copied cont's image in under
// the values a resumption delivers at c.Base and marked it running: an image of
// frames whose first runs c.Callee through c.Callee's own reference, which
// every image's root frame owns and finish releases on a return (a frame
// whose reference is a function runs that function), with inner prompts
// prompts admits, each frame's resume point having a rewind entry
// (Context.Resumes), which it writes to the frame's record-to-be, and whose
// records and slots fit below Context.Edge and Context.Top. Any other falls
// back through c.Stub before any write a reader sees: the rewind entries and
// inner handles it writes while it checks lie past the record Context.Next
// names and the prompt Context.Prompt names, neither of which it has moved
// yet. A native RESUME delivers c.Args, and
// rewinds before it pushes its prompt; Restore, the Go entry's, passes count,
// which holds how many values Go delivered, once Go pushed the prompt.
func (m *Machine) rewind(a *asm.Assembler, c compile.Call, s compile.Site, cont, count asm.VReg) asm.VReg {
	m.layout = s.Continuation()
	layout := m.layout
	frames, depth, record, table, code, size := m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg()
	// The call checked room for one record already.
	roomy, nested, checked := a.Label(), a.Label(), a.Label()
	a.Emit(
		target.LDR(depth, cont, int16(layout.Frames+jit.OffsetSliceLen)), target.CBZLabel(depth, c.Stub),
		target.CMPI(depth, 1), target.BCondLabel(target.OpBEQ, roomy),
		target.LSLI(target.X16, depth, uint8(bits.TrailingZeros64(uint64(jit.SizeofRecord)))),
		target.ADD(target.X16, target.X27, target.X16),
		target.LDR(target.X17, Ctx, int16(jit.OffsetEdge)),
		target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBHI, c.Stub),
	)
	a.Bind(roomy)
	a.Emit(target.LDR(target.X16, cont, int16(layout.Prompts+jit.OffsetSliceLen)), target.CBNZLabel(target.X16, nested))
	a.Bind(checked)
	a.Emit(
		target.LDR(frames, cont, int16(layout.Frames)),
		target.LDR(target.X16, frames, int16(layout.Frame.Ref)),
	)
	expect(a, uint64(c.Callee), c.Stub)
	a.Emit(target.MOV(record, target.X27), target.LDR(table, Ctx, int16(jit.OffsetResumes)))
	frame := a.Label()
	a.Bind(frame)
	a.Emit(
		target.LDR(target.W17, frames, int16(layout.Frame.Mark)),
		target.ANDI(target.X16, target.X17, jit.Rewinds-1),
		target.LSLI(target.X16, target.X16, 3),
		target.ADD(target.X16, table, target.X16),
		target.LDR(code, target.X16, 0),
		target.CBZLabel(code, c.Stub),
	)
	m.named(a, code)
	a.Emit(
		target.LDR(target.W17, frames, int16(layout.Frame.Mark)),
		target.CMP(target.W16, target.W17), target.BCondLabel(target.OpBNE, c.Stub),
		target.STR(code, record, int16(jit.RecordEntry)),
		target.ADDI(record, record, uint16(jit.SizeofRecord)),
		target.ADDI(frames, frames, uint16(layout.Frame.Size)),
		target.SUBSI(depth, depth, 1), target.BCondLabel(target.OpBNE, frame),
		target.LDR(code, target.X27, int16(jit.RecordEntry)),
	)
	n := len(c.Args)
	a.Emit(
		target.CBZLabel(code, c.Stub),
		target.LDR(size, cont, int16(layout.Stack+jit.OffsetSliceLen)),
		target.LSLI(target.X17, size, 3),
		target.ADD(target.X16, target.X25, target.X17),
	)
	if count == (asm.VReg{}) {
		a.Emit(target.ADDI(target.X16, target.X16, uint16(8*(c.Base+n))))
	} else {
		a.Emit(target.LSLI(target.X17, count, 3), target.ADD(target.X16, target.X16, target.X17))
	}
	a.Emit(
		target.LDR(target.X17, Ctx, int16(jit.OffsetTop)),
		target.CMP(target.X16, target.X17),
		target.BCondLabel(target.OpBHI, c.Stub),
		target.LSLI(target.X17, size, 3),
		target.ADD(target.X16, target.X25, target.X17),
	)
	for j := n - 1; j >= 0; j-- {
		a.Emit(target.LDR(target.X17, target.X25, int16(8*(c.Base+j))), target.STR(target.X17, target.X16, int16(8*(c.Base+j))))
	}
	if count != (asm.VReg{}) {
		// The values move up by the image's size, past themselves when it
		// is smaller: the last first.
		value := m.vreg()
		move, moved := a.Label(), a.Label()
		a.Bind(move)
		a.Emit(
			target.CBZLabel(count, moved),
			target.SUBI(count, count, 1),
			target.LSLI(target.X17, count, 3),
			target.ADD(value, target.X25, target.X17),
			target.LDR(value, value, 0),
			target.ADD(target.X17, target.X16, target.X17),
			target.STR(value, target.X17, 0),
			target.BLabel(move),
		)
		a.Bind(moved)
	}
	data := m.vreg()
	loop, done := a.Label(), a.Label()
	a.Emit(target.LDR(data, cont, int16(layout.Stack)), target.ADDI(target.X16, target.X25, uint16(8*c.Base)))
	a.Bind(loop)
	a.Emit(
		target.CBZLabel(size, done),
		target.LDR(target.X17, data, 0), target.STR(target.X17, target.X16, 0),
		target.ADDI(data, data, 8), target.ADDI(target.X16, target.X16, 8), target.SUBI(size, size, 1),
		target.BLabel(loop),
	)
	a.Bind(done)
	a.Emit(
		target.STR(target.XZR, cont, int16(layout.Stack+jit.OffsetSliceLen)),
		target.STR(target.XZR, cont, int16(layout.Frames+jit.OffsetSliceLen)),
		target.STR(target.XZR, cont, int16(layout.Prompts+jit.OffsetSliceLen)),
	)
	a.Emit(target.LDI(target.X16, uint64(layout.Running))...)
	a.Emit(target.STRB(target.X16, cont, int16(layout.State)))
	end := a.Label()
	a.Emit(target.BLabel(end))
	a.Bind(nested)
	m.prompts(a, c, cont, depth, target.X16, count != (asm.VReg{}))
	a.Emit(target.BLabel(checked))
	a.Bind(end)
	return code
}

// named loads into W16 the mark the rewind entry at code names, whose two
// MARKs carry its halves, the low one first.
func (m *Machine) named(a *asm.Assembler, code asm.VReg) {
	a.Emit(
		target.LDR(target.X16, code, 0),
		target.LSRI(target.X17, target.X16, 37), target.ANDI(target.X17, target.X17, 0xFFFF),
		target.LSRI(target.X16, target.X16, 5), target.ANDI(target.X16, target.X16, 0xFFFF),
		target.LSLI(target.X17, target.X17, 16), target.ORR(target.X16, target.X16, target.X17),
	)
}

// prompts checks the n inner prompts of cont's image of count frames, which
// rewind checked fit below Context.Edge, before rewind writes anything,
// falling back through c.Stub: fewer prompts than frames, each prompt's
// frame, the root of its body, lies above the first and runs the function it
// owns a reference to, the Callee of the first rewind entry (Context.Resumes)
// keyed by its resumer's ip. It leaves each prompt's handle in the jit.Prompt
// it becomes, past the one start pushes, for the resumer's rewind entry to
// push (Rewind): a live prompt's body holds a record, so n < count keeps
// every such jit.Prompt inside Context.Prompts. pushed reports that the
// resumer's own prompt is pushed already, as Go's is.
func (m *Machine) prompts(a *asm.Assembler, c compile.Call, cont, count, n asm.Reg, pushed bool) {
	layout := m.layout
	pl, fl := layout.Prompt, layout.Frame
	at, slot, left, frame := m.vreg(), m.vreg(), m.vreg(), m.vreg()
	a.Emit(
		target.CMP(n, count), target.BCondLabel(target.OpBCS, c.Stub),
		target.MOV(left, n),
		target.LDR(at, cont, int16(layout.Prompts)),
		target.LDR(slot, Ctx, int16(jit.OffsetPrompt)),
	)
	if pushed {
		a.Emit(target.SUBI(slot, slot, uint16(jit.SizeofPrompt)))
	}
	loop := a.Label()
	a.Bind(loop)
	a.Emit(
		target.ADDI(slot, slot, uint16(jit.SizeofPrompt)),
		target.LDR(frame, at, int16(pl.FP)),
		target.CBZLabel(frame, c.Stub),
		target.CMP(frame, count), target.BCondLabel(target.OpBCS, c.Stub),
	)
	a.Emit(target.LDI(target.X16, uint64(fl.Size))...)
	a.Emit(
		target.MUL(frame, frame, target.X16),
		target.LDR(target.X16, cont, int16(layout.Frames)),
		target.ADD(frame, frame, target.X16),
		target.LDR(target.X16, frame, int16(fl.Addr)),
		target.LDR(target.X17, frame, int16(fl.Ref)),
		target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBNE, c.Stub),
		target.LDRB(target.X17, frame, int16(fl.Release)), target.CBZLabel(target.X17, c.Stub),
		target.LDR(target.X16, at, int16(pl.Cont)),
	)
	a.Emit(target.LDI(target.X17, types.Mark(types.KindRef))...)
	a.Emit(
		target.ORR(target.X16, target.X16, target.X17),
		target.STR(target.X16, slot, int16(jit.PromptCont)),
		target.ADDI(at, at, uint16(pl.Size)),
		target.SUBSI(left, left, 1), target.BCondLabel(target.OpBNE, loop),
	)
}

// finish closes a Start call once its callee returned or suspended to its
// prompt. A return consumes the continuation, releasing the callee frame's
// reference to c.Callee, as Interpreter.leave does, and, as Owned, the
// handle, as Interpreter.finish does, and moves the results; a suspension
// reads the clause's values from the callee frame's slots. It pops the
// prompt start pushed first, and with c.Tags nonzero reloads c.Target from
// it, since a suspension of a shared handle left a new one there
// (engine.prepare), and sets c.Selector, zeroing every value of the paths
// not taken. c.Stub, the RESUME the interpreter serves, resumes at c.Join,
// which reads the results and every clause's values from the slots (join).
func (m *Machine) finish(a *asm.Assembler, c compile.Call, s compile.Site) {
	layout := s.Continuation()
	var cont asm.VReg
	suspended := a.Label()
	if c.Tags != 0 || c.Point != nil {
		a.Emit(
			target.LDR(target.X16, Ctx, int16(jit.OffsetPrompt)),
			target.SUBI(target.X16, target.X16, uint16(jit.SizeofPrompt)),
			target.STR(target.X16, Ctx, int16(jit.OffsetPrompt)),
		)
	}
	if c.Tags != 0 {
		a.Emit(target.LDR(s.Reg(c.Target), target.X16, int16(jit.PromptCont)))
		cont = m.container(a, s.Reg(c.Target))
		a.Emit(
			target.LDRB(target.X16, cont, int16(layout.State)), target.CMPI(target.X16, uint16(layout.Suspended)),
			target.BCondLabel(target.OpBEQ, suspended),
		)
	}
	callee := m.vreg()
	m.Const(a, callee, uint64(types.BoxRef(c.Callee)))
	m.release(a, callee, s)
	consumed := m.container(a, s.Reg(c.Target))
	a.Emit(target.LDI(target.X16, uint64(layout.Consumed))...)
	a.Emit(target.STRB(target.X16, consumed, int16(layout.State)))
	if c.Owned {
		m.release(a, s.Reg(c.Target), s)
	}
	if c.Tags == 0 && len(c.Registers) == 0 {
		m.join(a, c, s)
		return
	}
	merge := a.Label()
	for j, v := range c.Results {
		if len(c.Registers) == 0 {
			a.Emit(target.LDR(s.Reg(v), target.X25, int16((c.Base+j)*8)))
			continue
		}
		convention(a, s.Reg(v), j, true)
	}
	zero := func(skip int) {
		for j, cl := range c.Clauses {
			if j == skip {
				continue
			}
			for _, v := range cl.Values {
				m.Const(a, s.Reg(v), 0)
			}
		}
	}
	if c.Tags != 0 {
		zero(-1)
		m.Const(a, s.Reg(c.Selector), uint64(len(c.Clauses)))
	}
	a.Emit(target.BLabel(merge))
	m.join(a, c, s)
	if c.Tags == 0 {
		a.Bind(merge)
		return
	}
	a.Emit(target.BLabel(merge))
	a.Bind(suspended)
	for j, cl := range c.Clauses {
		next := a.Label()
		if j < len(c.Clauses)-1 {
			a.Emit(target.LDR(target.X16, cont, int16(layout.Mark)))
			expect(a, uint64(cl.Bit)+1, next)
		}
		for _, v := range c.Results {
			m.Const(a, s.Reg(v), 0)
		}
		zero(j)
		for i, v := range cl.Values {
			a.Emit(target.LDR(s.Reg(v), target.X25, int16((c.Base+i)*8)))
		}
		m.Const(a, s.Reg(c.Selector), uint64(j))
		a.Emit(target.BLabel(merge))
		a.Bind(next)
	}
	a.Bind(merge)
}

// native loads c.Callee's entry from Context.Natives, branching to c.Stub
// when it has none.
func (m *Machine) native(a *asm.Assembler, c compile.Call) asm.VReg {
	code := m.vreg()
	a.Emit(target.LDR(code, Ctx, int16(jit.OffsetNatives)))
	a.Emit(target.LDI(target.X16, uint64(c.Callee))...)
	a.Emit(target.LDRR(code, code, target.X16), target.CBZLabel(code, c.Stub))
	return code
}

// load unboxes a slot: a narrow or f32 payload is the slot's low 32 bits,
// f64 and ref are the whole word. An i64 slot holds the word unchecked; its
// kind guard unboxes it.
func (m *Machine) load(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	if len(op.Results) != 1 {
		return false
	}
	base, ok := m.base(a, op.Slot)
	if !ok {
		return false
	}
	a.Emit(target.LDR(s.Reg(op.Results[0]), base, int16(op.Slot.Index*8)))
	return true
}

// store overwrites a slot, releasing its old reference when its declared
// representation is boxed.
func (m *Machine) store(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	if len(op.Args) != 1 {
		return false
	}
	base, ok := m.base(a, op.Slot)
	if !ok {
		return false
	}

	word := box(a, s, op.Args[0])

	if k := s.Slot(op.Slot); k == ssa.TypeRef || k == ssa.TypeI64 {
		if _, ok := word.(asm.VReg); !ok {

			boxed := m.vreg()
			a.Emit(target.MOV(boxed, word))
			word = boxed
		}
		old := m.vreg()
		a.Emit(target.LDR(old, base, int16(op.Slot.Index*8)))
		m.release(a, old, s)
	}
	a.Emit(target.STR(word, base, int16(op.Slot.Index*8)))
	return true
}

// base is the register a slot is addressed from: X25 for a local of this
// activation, the globals base for a global, the upvals base for an upval.
func (m *Machine) base(a *asm.Assembler, slot ssa.Slot) (asm.Reg, bool) {
	if slot.Index < 0 || slot.Index > imm12 {
		return nil, false
	}
	switch {
	case slot.Space == ssa.SpaceLocal && slot.Base == 0:
		return target.X25, true
	case slot.Space == ssa.SpaceGlobal:
		base := m.vreg()
		a.Emit(target.LDR(base, Ctx, int16(jit.OffsetGlobals)))
		return base, true
	case slot.Space == ssa.SpaceUpval && m.upvals != asm.VReg{}:
		return m.upvals, true
	default:
		return nil, false
	}
}

// data lowers a data operation. Width comes from the types of its values: a
// 32-bit lane or f32 is 32 bits wide, an i64 or f64 64.
func (m *Machine) data(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	switch op.Op {
	case ssa.OpIntAdd:
		return arith(a, op, s, true)
	case ssa.OpIntSub:
		return arith(a, op, s, false)
	case ssa.OpIntMul:
		return binary(a, op, s, target.MUL)
	case ssa.OpIntSAddOvf, ssa.OpIntSSubOvf, ssa.OpIntSMulOvf, ssa.OpIntUAddOvf, ssa.OpIntUSubOvf, ssa.OpIntUMulOvf:
		return checked(a, op, s)
	case ssa.OpIntAnd:
		return binary(a, op, s, target.AND)
	case ssa.OpIntOr:
		return binary(a, op, s, target.ORR)
	case ssa.OpIntXor:
		return binary(a, op, s, target.EOR)
	case ssa.OpIntShl:
		return binary(a, op, s, target.LSL)
	case ssa.OpIntAShr:
		return binary(a, op, s, target.ASR)
	case ssa.OpIntLShr:
		return binary(a, op, s, target.LSR)
	case ssa.OpIntRotr:
		return binary(a, op, s, target.ROR)
	case ssa.OpIntRotl:
		return m.rotl(a, op, s)
	case ssa.OpIntSDiv, ssa.OpIntUDiv, ssa.OpIntSRem, ssa.OpIntURem:
		return divide(a, op, s)
	case ssa.OpIntCmp:
		cond, ok := integer[op.Cond]
		return ok && m.compare(a, op, s, cond)
	case ssa.OpFloatCmp:
		cond, ok := float[op.Cond]
		return ok && m.compare(a, op, s, cond)
	case ssa.OpRefCmp:
		cond, ok := integer[op.Cond]
		return ok && m.refCompare(a, op, s, cond)
	case ssa.OpStringCmp:
		cond, ok := integer[op.Cond]
		return ok && m.stringCompare(a, op, s, cond)
	case ssa.OpIntSExt8:
		return unary(a, op, s, target.SXTB)
	case ssa.OpIntSExt16:
		return unary(a, op, s, target.SXTH)
	case ssa.OpIntSExt32:
		return unary(a, op, s, target.SXTW)
	case ssa.OpIntClz:
		return unary(a, op, s, target.CLZ)
	case ssa.OpIntCtz:
		return m.ctz(a, op, s)
	case ssa.OpIntPopcnt:
		return m.popcnt(a, op, s)
	case ssa.OpIntSExt:
		return unary(a, op, s, target.SXTW)
	case ssa.OpIntZExt:
		return unary(a, op, s, target.UXTW)
	case ssa.OpIntSIToFP:
		return unary(a, op, s, target.SCVTF)
	case ssa.OpIntUIToFP:
		return unary(a, op, s, target.UCVTF)
	case ssa.OpFloatFPExt:
		return unary(a, op, s, target.FCVT)
	case ssa.OpFloatFPTrunc:
		return demote(a, op, s)
	case ssa.OpIntWrap:
		return unary(a, op, s, target.MOVW)
	case ssa.OpIntBitcast, ssa.OpFloatBitcast:
		return reinterpret(a, op, s)
	case ssa.OpFloatAdd:
		return binary(a, op, s, target.FADD)
	case ssa.OpFloatSub:
		return binary(a, op, s, target.FSUB)
	case ssa.OpFloatMul:
		return binary(a, op, s, target.FMUL)
	case ssa.OpFloatDiv:
		return quotient(a, op, s)
	case ssa.OpFloatMin:
		return binary(a, op, s, target.FMIN)
	case ssa.OpFloatMax:
		return binary(a, op, s, target.FMAX)
	case ssa.OpFloatAbs:
		return unary(a, op, s, target.FABS)
	case ssa.OpFloatNeg:
		return negate(a, op, s)
	case ssa.OpFloatSqrt:
		return unary(a, op, s, target.FSQRT)
	case ssa.OpFloatCeil:
		return unary(a, op, s, target.FRINTP)
	case ssa.OpFloatFloor:
		return unary(a, op, s, target.FRINTM)
	case ssa.OpFloatTrunc:
		return unary(a, op, s, target.FRINTZ)
	case ssa.OpFloatNearest:
		return unary(a, op, s, target.FRINTN)
	case ssa.OpFloatCopysign:
		return m.copysign(a, op, s)
	case ssa.OpFloatFPToSISat:
		return unary(a, op, s, target.FCVTZS)
	case ssa.OpFloatFPToUISat:
		return unary(a, op, s, target.FCVTZU)
	case ssa.OpSelect:
		return choose(a, op, s)
	case ssa.OpRefIsNull:
		return refIsNull(a, op, s)
	case ssa.OpRefTest, ssa.OpRefCast:
		return m.refType(a, op, s)
	case ssa.OpArrayGet:
		return m.arrayGet(a, op, s)
	case ssa.OpArraySet:
		return m.arraySet(a, op, s)
	case ssa.OpArrayLen:
		return m.arrayLen(a, op, s)
	case ssa.OpStringLen:
		return m.stringLen(a, op, s)
	case ssa.OpStructNewDefault:
		a.Bind(m.reserve(a, op, s, 0))
		return true
	case ssa.OpArrayNewDefault:
		a.Bind(m.reserve(a, op, s, 1))
		return true
	case ssa.OpStructGet:
		return m.structGet(a, op, s)
	case ssa.OpStructSet:
		return m.structSet(a, op, s)
	case ssa.OpMapLen:
		return m.mapLen(a, op, s)
	case ssa.OpMapGet, ssa.OpMapLookup:
		return m.mapGet(a, op, s)
	case ssa.OpMapSet:
		return m.mapSet(a, op, s)
	case ssa.OpMapDelete:
		return m.mapDelete(a, op, s)
	case ssa.OpNext:
		return m.next(a, op, s)
	default:
		return false
	}
}

// refCompare lowers ref.cmp as stack-code same decides it: equal words are one
// value, and so are two I64 cells of one integer. A word that is no such cell
// branches to done with the flags of its failed check, which read unequal. An
// operand that is no cell by construction leaves the words to decide.
func (m *Machine) refCompare(a *asm.Assembler, op ssa.Operation, s compile.Site, cond uint8) bool {
	if cellless(s, op.Args[0]) || cellless(s, op.Args[1]) {
		return m.compare(a, op, s, cond)
	}
	x, y, dst := s.Reg(op.Args[0]), s.Reg(op.Args[1]), s.Reg(op.Results[0])
	done := a.Label()
	a.Emit(target.CMP(x, y), target.BCondLabel(target.OpBEQ, done))
	var n [2]asm.VReg
	for i, ref := range []asm.Reg{x, y} {
		expectRef(a, ref, done)
		n[i] = m.vreg()
		m.cell(a, ref, n[i], done)
	}
	a.Emit(target.CMP(n[0], n[1]))
	a.Bind(done)
	m.set(a, s, op.Results[0], dst, cond)
	return true
}

// ctz counts trailing zeros as RBIT then CLZ: bit-reversal turns the
// trailing run into a leading one, matching bits.TrailingZeros for every
// input including zero (RBIT(0)=0, CLZ(0)=width).
func (m *Machine) ctz(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	x, dst := s.Reg(op.Args[0]), s.Reg(op.Results[0])
	t := m.ivreg(dst.Width())
	a.Emit(target.RBIT(t, x))
	a.Emit(target.CLZ(dst, t))
	return true
}

// popcnt counts set bits via the SIMD byte-wise CNT, summed by ADDV and
// moved back through the general registers: ARM64 has no scalar popcount.
func (m *Machine) popcnt(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	x, dst := s.Reg(op.Args[0]), s.Reg(op.Results[0])
	v, c, sum := m.fvreg(dst.Width()), m.fvreg(dst.Width()), m.fvreg(dst.Width())
	a.Emit(target.FMOV(v, x))
	a.Emit(target.CNT(c, v))
	a.Emit(target.ADDV(sum, c))
	a.Emit(target.FMOV(dst, sum))
	return true
}

// rotl rotates left by negating the count and reusing RORV: ARM64 has no
// left-rotate register form, and RORV's right rotate by -k is a left
// rotate by k mod width, matching bits.RotateLeft's own negation rule.
func (m *Machine) rotl(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	x, y, dst := s.Reg(op.Args[0]), s.Reg(op.Args[1]), s.Reg(op.Results[0])
	t := m.ivreg(dst.Width())
	a.Emit(target.NEG(t, y))
	a.Emit(target.ROR(dst, x, t))
	return true
}

// copysign combines x's magnitude with y's sign through the integer
// registers, the same bit trick math.Copysign uses, so it is exact for
// every input including NaN payloads.
func (m *Machine) copysign(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	x, y, dst := s.Reg(op.Args[0]), s.Reg(op.Args[1]), s.Reg(op.Results[0])
	signBit, magMask := uint64(1)<<63, uint64(1)<<63-1
	if dst.Width() == asm.Width32 {
		signBit, magMask = uint64(1)<<31, uint64(1)<<31-1
	}
	mag, sign := m.ivreg(dst.Width()), m.ivreg(dst.Width())
	a.Emit(target.FMOV(mag, x))
	if dst.Width() == asm.Width64 {
		canonical(a, mag)
	}
	a.Emit(target.FMOV(sign, y))
	a.Emit(target.ANDI(mag, mag, magMask))
	a.Emit(target.ANDI(sign, sign, signBit))
	a.Emit(target.ORR(mag, mag, sign))
	a.Emit(target.FMOV(dst, mag))
	return true
}

// compare lowers integer and float comparisons.
func (m *Machine) compare(a *asm.Assembler, op ssa.Operation, s compile.Site, cond uint8) bool {
	x, dst := s.Reg(op.Args[0]), s.Reg(op.Results[0])
	switch n, ok := immediate(s, op.Args[1], x.Width()); {
	case x.Type() == asm.RegTypeFloat:
		y := s.Reg(op.Args[1])
		a.Emit(target.FCMP(x, y))
	case ok && n >= 0:
		a.Emit(target.CMPI(x, uint16(n)))
	case ok && signed(cond):
		// CMN x, c leaves the flags of x - (-c) but its carry, which only an
		// unsigned condition reads.
		a.Emit(target.CMNI(x, uint16(-n)))
	default:
		y := s.Reg(op.Args[1])
		a.Emit(target.CMP(x, y))
	}
	m.set(a, s, op.Results[0], dst, cond)
	return true
}

// guard lowers guard.kind: a raw i64 slot word unboxes as stack-code borrowI64
// does, deopting a ref to any other object; a boxed ref word must hold the
// result's scalar kind inline, and deopts otherwise. A heap cell has an
// identity a value read once would lose. X16 and X17 are scratch.
func (m *Machine) guard(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	src, dst := s.Reg(op.Args[0]), s.Reg(op.Results[0])
	if s.Type(op.Args[0]) != ssa.TypeRef {
		m.i64(a, src, dst, s.Deopt())
		return true
	}
	k := s.Type(op.Results[0]).Kind()
	if _, ok := cells[k]; !ok {
		return false
	}
	hit := a.Label()
	m.tag(a, src, k, hit)
	a.Emit(target.BLabel(s.Deopt()))
	a.Bind(hit)
	switch k {
	case types.KindI64:
		a.Emit(target.SBFX(dst, src, 0, types.VBits))
	case types.KindF64:
		a.Emit(target.FMOV(dst, src))
	case types.KindF32:
		a.Emit(target.UXTW(target.W16, src), target.FMOV(dst, target.W16))
	default:
		a.Emit(target.UXTW(dst, src))
	}
	return true
}

// value lowers guard.value: Args[0] must equal the admitted word Args[1],
// or the guard deopts. Result is Args[0]'s own word.
func (m *Machine) value(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	got, want := s.Reg(op.Args[0]), s.Reg(op.Args[1])
	a.Emit(target.CMP(got, want), target.BCondLabel(target.OpBNE, s.Deopt()))
	m.Move(a, s.Reg(op.Results[0]), got)
	return true
}

// join binds c.Join and loads c's results from the callee frame's slots.
func (m *Machine) join(a *asm.Assembler, c compile.Call, s compile.Site) {
	a.Bind(c.Join)
	for j, v := range c.Results {
		a.Emit(target.LDR(s.Reg(v), target.X25, int16((c.Base+j)*8)))
	}
	for _, cl := range c.Clauses {
		for i, v := range cl.Values {
			a.Emit(target.LDR(s.Reg(v), target.X25, int16((c.Base+i)*8)))
		}
	}
}

// fvreg returns a fresh float scratch register at width.
func (m *Machine) fvreg(width asm.RegWidth) asm.VReg {
	m.temp--
	return asm.NewVReg(m.temp, asm.RegTypeFloat, width)
}

// shape lowers guard.shape. It admits only the representation and optional
// concrete type encoded by Shape; null, host, or mismatched containers deopt.
// A closure guard first deopts a word that is no reference at all, since a
// dynamic callee may hold any value.
func (m *Machine) shape(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	expected := itab(op.Shape)
	if expected == 0 {
		return false
	}
	ref, dst := s.Reg(op.Args[0]), s.Reg(op.Results[0])
	if op.Shape.Form == ssa.FormClosure {
		expectRef(a, ref, s.Deopt())
	}
	addr := m.heap(a, ref)
	a.Emit(target.LDR(target.X16, addr, 0))
	expect(a, uint64(expected), s.Deopt())
	if op.Shape.Form == ssa.FormStruct && op.Shape.Type != 0 {
		a.Emit(target.LDR(target.X16, addr, int16(jit.OffsetData)))
		a.Emit(target.LDR(target.X16, target.X16, int16(jit.OffsetStructTyp)))
		expect(a, uint64(op.Shape.Type), s.Deopt())
	}
	if op.Shape.Form == ssa.FormMap {
		a.Emit(target.LDR(target.X16, addr, int16(jit.OffsetData)))
		a.Emit(target.LDR(target.X16, target.X16, int16(jit.OffsetMapTyp)))
		a.Emit(target.LDRH(target.W16, target.X16, int16(jit.OffsetMapTypeKinds)))
		expect(a, uint64(op.Shape.Key)|uint64(op.Shape.Elem)<<8, s.Deopt())
	}
	if op.Shape.Form == ssa.FormClosure {
		m.closure(a, addr, op.Shape, s)
	}
	m.Move(a, dst, ref)
	m.guards[op.Results[0]] = op.Shape
	return true
}

// closure deopts unless the *types.Closure at heap slot addr calls
// shape.Function, has type shape.Type, and holds at least shape.Captures
// upvals.
func (m *Machine) closure(a *asm.Assembler, addr asm.VReg, shape ssa.Shape, s compile.Site) {
	data := m.vreg()
	a.Emit(target.LDR(data, addr, int16(jit.OffsetData)))
	a.Emit(target.LDR(target.W16, data, int16(jit.OffsetClosureFn)))
	expect(a, uint64(shape.Function), s.Deopt())
	a.Emit(target.LDR(target.X16, data, int16(jit.OffsetClosureTyp)))
	expect(a, uint64(shape.Type), s.Deopt())
	if shape.Captures == 0 {
		return
	}
	a.Emit(target.LDR(target.X16, data, int16(jit.OffsetClosureUpvals+jit.OffsetSliceLen)))
	if shape.Captures <= imm12 {
		a.Emit(target.CMPI(target.X16, uint16(shape.Captures)))
	} else {
		a.Emit(target.LDI(target.X17, uint64(shape.Captures))...)
		a.Emit(target.CMP(target.X16, target.X17))
	}
	a.Emit(target.BCondLabel(target.OpBCC, s.Deopt()))
}

// slice loads a guarded array's element pointer and length for the array
// ops naming op's result, which is the same reference.
func (m *Machine) slice(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	shape, ok := m.guards[op.Args[0]]
	if !ok || shape.Form != ssa.FormArray {
		return false
	}
	ptr, ln := m.elements(a, s, op.Args[0], shape)
	m.Move(a, s.Reg(op.Results[0]), s.Reg(op.Args[0]))
	m.guards[op.Results[0]] = shape
	m.slices[op.Results[0]] = [2]asm.VReg{ptr, ln}
	return true
}

// bound records op's index as proven within the slice op names, for the
// array ops indexed by op's result: it emits no rows, and nothing else reads
// the result's register.
func (m *Machine) bound(op ssa.Operation, s compile.Site) bool {
	if _, ok := m.slices[op.Args[1]]; !ok {
		return false
	}
	m.bounds[op.Results[0]] = bound{slice: op.Args[1], index: s.Reg(op.Args[0])}
	return true
}

// arrayLen loads the element count of a guarded array.
func (m *Machine) arrayLen(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	shape, ok := m.guards[op.Args[0]]
	if !ok {
		return false
	}
	_, ln := m.elements(a, s, op.Args[0], shape)
	a.Emit(target.MOVW(s.Reg(op.Results[0]), ln))
	return true
}

// stringLen loads a string's length, as stack-code STRING_LEN does: a slot
// holding anything else, null included, is the operation's own type
// mismatch, a trap. The W load of the length word is int32(len).
func (m *Machine) stringLen(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	addr := m.heap(a, s.Reg(op.Args[0]))
	a.Emit(target.LDR(target.X16, addr, 0))
	expect(a, uint64(jit.Itab(types.String(""))), s.Trap())
	data := m.vreg()
	a.Emit(target.LDR(data, addr, int16(jit.OffsetData)))
	a.Emit(target.LDR(s.Reg(op.Results[0]), data, int16(jit.OffsetStringLen)))
	return true
}

// stringCompare orders two strings' bytes, as stack-code STRING_EQ through
// STRING_GE do: a slot holding anything else, null included, is the
// operation's own type mismatch, a trap. Interning is gone, so equal contents
// may sit behind different refs, so strcmp compares the bytes. It only loads,
// so no Go pointer is written.
func (m *Machine) stringCompare(a *asm.Assembler, op ssa.Operation, s compile.Site, cond uint8) bool {
	var size, ptr [2]asm.VReg
	for i := range size {
		ptr[i], size[i] = m.text(a, s.Reg(op.Args[i]), s.Trap())
	}
	m.strcmp(a, size, ptr, cond)
	m.set(a, s, op.Results[0], s.Reg(op.Results[0]), cond)
	return true
}

// set materializes cond into dst, v's register, unless v is fused into the
// branch right after it: then the flags carry cond to Branch.
func (m *Machine) set(a *asm.Assembler, s compile.Site, v ssa.Value, dst asm.VReg, cond uint8) {
	if s.Fuse(v) {
		m.flag, m.cond = v, cond
		return
	}
	a.Emit(target.CSET(dst, cond))
}

// arrayGet loads the element at a bounds-checked index off a guarded array.
// A ref element is retained, matching interp.(*Interpreter).arrayGet.
func (m *Machine) arrayGet(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	shape, ok := m.guards[op.Args[0]]
	if !ok {
		return false
	}
	ptr, ln := m.elements(a, s, op.Args[0], shape)
	dst := s.Reg(op.Results[0])
	switch stride(shape.Elem) {
	case 1:
		at := m.element(a, s, op, ptr, ln, 0)
		if shape.Elem == types.KindI8 {
			a.Emit(at.row(target.LDRSB, target.LDRSBR, dst))
		} else {
			a.Emit(at.row(target.LDRB, target.LDRBR, dst))
		}
	case 4:
		a.Emit(m.element(a, s, op, ptr, ln, 2).row(target.LDR, target.LDRR, dst))
	default:
		a.Emit(m.element(a, s, op, ptr, ln, 3).row(target.LDR, target.LDRR, dst))
		if shape.Elem == types.KindRef {
			m.retain(a, dst)
		}
	}
	return true
}

// arraySet writes val at a bounds-checked index into a guarded array. A ref
// element releases the old one and adopts val, matching
// interp.(*Interpreter).arraySet.
func (m *Machine) arraySet(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	shape, ok := m.guards[op.Args[0]]
	if !ok {
		return false
	}
	ptr, ln := m.elements(a, s, op.Args[0], shape)
	val := s.Reg(op.Args[2])
	switch stride(shape.Elem) {
	case 1:
		at := m.element(a, s, op, ptr, ln, 0)
		if shape.Elem == types.KindI1 && s.Type(op.Args[2]).Kind() != types.KindI1 {

			bit := m.vreg()
			a.Emit(target.CMPI(val, 0), target.CSET(bit, target.CondNE))
			val = bit
		}
		put(a, at, shape.Elem, val)
	case 4:
		put(a, m.element(a, s, op, ptr, ln, 2), shape.Elem, val)
	default:
		at := m.element(a, s, op, ptr, ln, 3)
		if shape.Elem == types.KindRef {

			m.replace(a, s, at, box(a, s, op.Args[2]))
		} else {
			put(a, at, shape.Elem, val)
		}
	}
	return true
}

// arrayAppend stores the values of an array.append into the spare capacity of
// its guarded array, converting each as stack-code ARRAY_APPEND does, and grows
// the slice header in place; a ref element holds its own reference, and the
// result holds one more to the array. An array without room bridges before
// anything is written, so stack code grows it.
func (m *Machine) arrayAppend(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	shape, ok := m.guards[op.Args[0]]
	if !ok || shape != op.Shape {
		return false
	}
	values := op.Args[1 : len(op.Args)-1]
	if len(values) > imm12 {
		return false
	}
	for _, v := range values {
		kind := s.Type(v).Kind()
		if shape.Elem == types.KindRef && kind == types.KindI64 || shape.Elem != types.KindRef && !converts(kind, shape.Elem) {
			return false
		}
	}

	full, resume := s.Bridge()
	ref := s.Reg(op.Args[0])
	header := m.container(a, ref)
	if shape.Elem == types.KindRef {
		a.Emit(target.ADDI(header, header, uint16(jit.OffsetArrayElems)))
	}
	ln, capacity, grown := m.vreg(), m.vreg(), m.vreg()
	a.Emit(
		target.LDR(ln, header, int16(jit.OffsetSliceLen)),
		target.LDR(capacity, header, int16(jit.OffsetSliceCap)),
		target.ADDI(grown, ln, uint16(len(values))),
		target.CMP(grown, capacity),
		target.BCondLabel(target.OpBHI, full),
	)
	shift := uint8(bits.TrailingZeros(uint(stride(shape.Elem))))
	ptr := m.vreg()
	a.Emit(target.LDR(ptr, header, 0))
	next := m.offset(a, ptr, ln, shift)
	for i, v := range values {
		at := address{base: next, offset: int16(i << shift)}
		if shape.Elem == types.KindRef {
			word := m.vreg()
			a.Emit(target.MOV(word, box(a, s, v)))
			m.retain(a, word)
			a.Emit(at.row(target.STR, target.STRR, word))
			continue
		}
		put(a, at, shape.Elem, field(a, s, v, shape.Elem))
	}
	a.Emit(target.STR(grown, header, int16(jit.OffsetSliceLen)))
	m.retain(a, ref)
	m.Move(a, s.Reg(op.Results[0]), ref)
	a.Bind(resume)
	return true
}

// put stores val at an element of kind elem, of its storage width.
func put(a *asm.Assembler, at address, elem types.Kind, val asm.Reg) {
	switch {
	case stride(elem) == 1:
		a.Emit(at.row(target.STRB, target.STRBR, val))
	// An integer register stores 8 bytes under STR, so a four-byte element
	// held in one takes STRW; a float register names its own width.
	case stride(elem) == 4 && val.Type() == asm.RegTypeInt:
		a.Emit(at.row(target.STRW, target.STRWR, val))
	default:
		a.Emit(at.row(target.STR, target.STRR, val))
	}
}

// structNew takes a struct.new's object from its type's bin and writes its
// fields, converting each operand as SetField does. A ref field holds its own
// reference. An empty bin bridges before any field is written, so the
// stack handler sees the operands untouched.
func (m *Machine) structNew(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	record, ok := s.Declared(op.Shape.Index).(*types.StructType)
	if op.Shape.Form != ssa.FormStruct || !ok || len(record.Fields) != len(op.Args) {
		return false
	}
	for i, field := range record.Fields {
		if !converts(s.Type(op.Args[i]).Kind(), field.Kind) {
			return false
		}
	}

	resume := m.reserve(a, op, s, 0)
	data := m.container(a, s.Reg(op.Results[0]))
	base := m.vreg()
	a.Emit(target.LDR(base, data, int16(jit.OffsetStructData)))
	for i, f := range record.Fields {
		at := address{base: base, offset: int16(i * 8)}
		if i > imm12 {
			index := m.vreg()
			a.Emit(target.LDI(index, uint64(i))...)
			at = address{base: m.offset(a, base, index, 3)}
		}
		if f.Kind == types.KindRef {
			m.retain(a, s.Reg(op.Args[i]))
		}
		a.Emit(at.row(target.STR, target.STRR, field(a, s, op.Args[i], f.Kind)))
	}
	a.Bind(resume)
	return true
}

// reserve takes the default object of a type from the type's bin, the last
// of its N boxed refs, and lowers N: a ref native code takes is its alone, with
// count 1, so neither a count nor a Go pointer is written. A type has jit.Sizes
// bins, and a struct uses the first. An empty bin takes
// the slow path: the interpreter builds the object and fills the bin. A length
// operand (args is 1) picks the bin of its size, the length itself below
// the last size; a bin holds arrays of one length, so a length that is not
// that length, a negative one included, bridges too. The type index is the
// bytecode operand, and the interpreter sizes the table to the program's
// types, which verification bounds it by.
func (m *Machine) reserve(a *asm.Assembler, op ssa.Operation, s compile.Site, args int) asm.Label {
	index := op.Shape.Index
	empty, resume := s.Bridge()

	entry, n, refs := m.vreg(), m.vreg(), m.vreg()
	a.Emit(target.LDR(entry, Ctx, int16(jit.OffsetBins)))
	at := index * jit.Sizes * int(jit.SizeofBin)
	if at+int(jit.OffsetBinLen) > 8*imm12 {
		a.Emit(target.LDI(target.X16, uint64(at))...)
		a.Emit(target.ADD(entry, entry, target.X16))
		at = 0
	}
	var length, held asm.VReg
	if args == 1 {
		// The size is the length below the last size and the last size
		// from there up; a negative length compares as huge, so it lands in
		// the last size, whose Len no negative length equals.
		length, held = m.vreg(), m.vreg()
		size := m.vreg()
		a.Emit(target.SXTW(length, s.Reg(op.Args[0])))
		a.Emit(target.LDI(target.X17, jit.Sizes-1)...)
		a.Emit(
			target.CMPI(length, jit.Sizes-1),
			target.CSEL(size, length, target.X17, target.CondCC),
		)
		a.Emit(target.LDI(target.X16, uint64(jit.SizeofBin))...)
		a.Emit(target.MADD(entry, size, target.X16, entry))
	}
	a.Emit(
		target.LDR(n, entry, int16(at+int(jit.OffsetBinN))),
		target.CBZLabel(n, empty),
	)
	if args == 1 {
		a.Emit(
			target.LDR(held, entry, int16(at+int(jit.OffsetBinLen))),
			target.CMP(length, held),
			target.BCondLabel(target.OpBNE, empty),
		)
	}
	a.Emit(
		target.SUBI(n, n, 1),
		target.STR(n, entry, int16(at+int(jit.OffsetBinN))),
		target.LDR(refs, entry, int16(at)),
	)
	taken := m.offset(a, refs, n, 3)
	a.Emit(target.LDR(s.Reg(op.Results[0]), taken, 0))
	return resume
}

// structGet loads the field at an index off a guarded struct, at an
// immediate offset when the index is a constant whose offset fits the
// load. The shape guard pinned the struct type, so the field kind is
// Results[0]'s own static type and no bounds check applies. A ref field is
// retained, matching stack-code STRUCT_GET.
func (m *Machine) structGet(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	shape, ok := m.guards[op.Args[0]]
	if !ok || shape.Form != ssa.FormStruct {
		return false
	}
	var load func(dst, base asm.Reg, offset int16) asm.Instruction
	size := 8
	switch s.Type(op.Results[0]).Kind() {
	case types.KindI64, types.KindF64, types.KindRef:
		load = target.LDR
	case types.KindF32, types.KindI32:
		load, size = target.LDR, 4
	case types.KindI8:
		load, size = target.LDRSB, 1
	case types.KindI1:
		load, size = target.LDRB, 1
	default:
		return false
	}

	data := m.container(a, s.Reg(op.Args[0]))
	at := address{base: m.vreg()}
	a.Emit(target.LDR(at.base, data, int16(jit.OffsetStructData)))
	if c, ok := s.Const(op.Args[1]); ok && int32(c) >= 0 && int(int32(c))*8/size <= imm12 {
		at.offset = int16(c * 8)
	} else {
		idx := m.vreg()
		a.Emit(target.SXTW(idx, s.Reg(op.Args[1])))
		at.base = m.offset(a, at.base, idx, 3)
	}

	dst := s.Reg(op.Results[0])
	a.Emit(load(dst, at.base, at.offset))
	if s.Type(op.Results[0]) == ssa.TypeRef {
		m.retain(a, dst)
	}
	return true
}

// structSet writes a statically typed value to a guarded struct. A struct.set
// specialized (op.Shape) to the struct type the guard pins names the kind of
// its constant field, and the value converts to it. Else bounds use the
// runtime field count, and a field whose declared kind differs from the
// value's deopts, since stack-code SetField converts by the declared kind. A ref
// field releases the old value and adopts the new one.
func (m *Machine) structSet(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	shape, ok := m.guards[op.Args[0]]
	if !ok || shape.Form != ssa.FormStruct {
		return false
	}
	kind := s.Type(op.Args[2]).Kind()
	if !kind.IsNumeric() && kind != types.KindRef {
		return false
	}
	if op.Shape.Type != 0 && op.Shape.Type == shape.Type {
		return m.fieldSet(a, op, s, op.Shape.Elem)
	}

	data := m.container(a, s.Reg(op.Args[0]))
	typ := m.vreg()
	a.Emit(target.LDR(typ, data, int16(jit.OffsetStructTyp)))
	length := m.vreg()
	a.Emit(target.LDR(length, typ, int16(jit.OffsetStructTypeFields+jit.OffsetSliceLen)))
	idx := m.index(a, s, s.Reg(op.Args[1]), length)
	fields, row := m.vreg(), m.vreg()
	a.Emit(target.LDR(fields, typ, int16(jit.OffsetStructTypeFields)))
	a.Emit(target.LDI(target.X16, uint64(jit.SizeofStructField))...)
	a.Emit(target.MUL(row, idx, target.X16), target.ADD(row, fields, row))
	a.Emit(target.LDRB(target.X16, row, int16(jit.OffsetStructFieldKind)))
	a.Emit(target.CMPI(target.X16, uint16(kind)), target.BCondLabel(target.OpBNE, s.Deopt()))

	base := m.vreg()
	a.Emit(target.LDR(base, data, int16(jit.OffsetStructData)))
	off := m.offset(a, base, idx, 3)

	val := field(a, s, op.Args[2], kind)
	if kind == types.KindRef {
		m.replace(a, s, address{base: off}, val)
	} else {
		a.Emit(target.STR(val, off, 0))
	}
	return true
}

// fieldSet writes the constant field op names of a struct whose type the guard
// pinned, of declared kind k.
func (m *Machine) fieldSet(a *asm.Assembler, op ssa.Operation, s compile.Site, k types.Kind) bool {
	c, ok := s.Const(op.Args[1])
	if !ok || int32(c) < 0 || !converts(s.Type(op.Args[2]).Kind(), k) {
		return false
	}
	data := m.container(a, s.Reg(op.Args[0]))
	at := address{base: m.vreg()}
	a.Emit(target.LDR(at.base, data, int16(jit.OffsetStructData)))
	if int(int32(c)) <= imm12 {
		at.offset = int16(c * 8)
	} else {
		idx := m.vreg()
		a.Emit(target.SXTW(idx, s.Reg(op.Args[1])))
		at.base = m.offset(a, at.base, idx, 3)
	}
	val := field(a, s, op.Args[2], k)
	if k == types.KindRef {
		m.replace(a, s, at, val)
		return true
	}
	a.Emit(at.row(target.STR, target.STRR, val))
	return true
}

// converts reports whether field converts a value of kind from into a field of
// kind to: the same kind, or one narrow kind into another.
func converts(from, to types.Kind) bool {
	narrow := func(k types.Kind) bool { return k == types.KindI1 || k == types.KindI8 || k == types.KindI32 }
	return from == to || narrow(from) && narrow(to)
}

// mapLen loads the entry count of a guarded map.
func (m *Machine) mapLen(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	if shape, ok := m.mapOf(op.Args[0]); !ok || !shape.Serves(op.Op, 0, 0) {
		return false
	}
	data := m.container(a, s.Reg(op.Args[0]))
	a.Emit(target.LDR(s.Reg(op.Results[0]), data, int16(jit.OffsetMapCount)))
	return true
}

// mapGet looks up a key in a guarded map, as interp's MAP_GET and MAP_LOOKUP
// do with a types.Map: the element at a full slot holding the key, else the map's
// zero, retained when it is a reference; MAP_LOOKUP also yields whether the key
// was found. It mirrors Map.Load.
func (m *Machine) mapGet(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	lookup := op.Op == ssa.OpMapLookup
	results := 1
	if lookup {
		results = 2
	}
	if len(op.Args) != 2 || len(op.Results) != results {
		return false
	}
	shape, ok := m.mapOf(op.Args[0])
	if !ok || !shape.Serves(op.Op, s.Type(op.Args[1]).Kind(), 0) || s.Type(op.Results[0]).Kind() != shape.Elem {
		return false
	}
	if lookup && s.Type(op.Results[1]) != ssa.TypeI1 {
		return false
	}
	dst := s.Reg(op.Results[0])
	var exit, resume asm.Label
	bridge := m.keyExits(s, shape, op.Args[1])
	if bridge {
		exit, resume = s.Bridge()
	}
	hit, miss, done := a.Label(), a.Label(), a.Label()
	data := m.container(a, s.Reg(op.Args[0]))
	k := m.key(a, s, shape, op.Args[1], exit, miss)
	t := m.table(a, data)
	index, tag := m.home(a, t, k)
	slot := m.probe(a, t, k, index, tag, asm.VReg{}, hit, miss)

	a.Bind(hit)
	a.Emit(target.LDR(dst, slot, 8))
	if lookup {
		m.Const(a, s.Reg(op.Results[1]), 1)
	}
	a.Emit(target.BLabel(done))
	a.Bind(miss)
	a.Emit(target.LDR(dst, data, int16(jit.OffsetMapZero)))
	if lookup {
		m.Const(a, s.Reg(op.Results[1]), 0)
	}
	a.Bind(done)
	if shape.Elem == types.KindRef {
		m.retain(a, dst)
	}
	if bridge {
		a.Bind(resume)
	}
	return true
}

// mapSet stores a value under a key of a guarded map, as Map.Swap does: it
// replaces the value of a full slot holding the key, else fills the first
// tombstone on the probe, or the empty slot that ended it, and appends that
// slot to the insertion order. An insert that would rehash changes nothing and
// bridges, so the Go set owns growth, and so does an insert of a wide i64 key,
// which needs a cell; a hit of one replaces the value natively. A map of
// references (or wide i64s) adopts the value and releases the one it replaced.
// A reference key borrowed from the caller (a String in a string map, any
// reference in an any map; retain skips a scalar word at run time) is retained
// when it is stored, and only then: a hit leaves the stored key and the caller
// releases the incoming one, as Store does.
func (m *Machine) mapSet(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	shape, ok := m.mapOf(op.Args[0])
	if !ok || !shape.Serves(op.Op, s.Type(op.Args[1]).Kind(), s.Type(op.Args[2]).Kind()) {
		return false
	}
	exit, resume := s.Bridge()
	hit, empty := a.Label(), a.Label()
	word := box(a, s, op.Args[2])
	if _, ok := word.(asm.VReg); !ok {
		boxed := m.vreg()
		a.Emit(target.MOV(boxed, word))
		word = boxed
	}
	data := m.container(a, s.Reg(op.Args[0]))
	k := m.key(a, s, shape, op.Args[1], exit, exit)
	t := m.table(a, data)
	index, tag := m.home(a, t, k)
	free := m.vreg()
	a.Emit(target.MOVN(free, 0, 0))
	slot := m.probe(a, t, k, index, tag, free, hit, empty)

	a.Bind(empty)
	if k.mixed {
		// An insert of a wide key needs a cell, so the interpreter makes it.
		a.Emit(target.CMNI(k.size, 2), target.BCondLabel(target.OpBEQ, exit))
	}
	used, want, limit, order, pos, count := m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg()
	a.Emit(
		// (used+1)*4 > (mask+1)*3 is the order's capacity, at which Map.insert rehashes.
		target.LDR(used, data, int16(jit.OffsetMapUsed)), target.ADDI(want, used, 1), target.LSLI(want, want, 2),
		target.ADDI(limit, t.mask, 1), target.LSLI(target.X16, limit, 1), target.ADD(limit, limit, target.X16),
		target.CMP(want, limit), target.BCondLabel(target.OpBGT, exit),
		target.CMPI(free, 0), target.CSEL(index, free, index, target.CondGE),
		target.STRBR(tag, t.ctrl, index),
		target.LSLI(slot, index, 4), target.ADD(slot, t.slots, slot),
		target.STR(k.word, slot, 0), target.STR(word, slot, 8),
		target.LDR(order, data, int16(jit.OffsetMapOrder)), target.STRWR(index, order, used),
		target.LDR(pos, data, int16(jit.OffsetMapPos)), target.STRWR(used, pos, index),
		target.ADDI(used, used, 1), target.STR(used, data, int16(jit.OffsetMapUsed)),
		target.LDR(count, data, int16(jit.OffsetMapCount)), target.ADDI(count, count, 1), target.STR(count, data, int16(jit.OffsetMapCount)),
	)
	if s.Type(op.Args[1]).Kind() == types.KindRef {
		m.retain(a, k.word)
	}
	a.Emit(target.BLabel(resume))
	a.Bind(hit)
	if owns(shape.Elem) {
		m.replace(a, s, address{base: slot, offset: 8}, word)
	} else {
		a.Emit(target.STR(word, slot, 8))
	}
	a.Bind(resume)
	return true
}

// mapDelete removes a key from a guarded map, as Map.Delete does: the slot
// becomes a tombstone the order passes over and the count drops, leaving the key
// and value words in place. A map of references releases the removed value, and
// a map of string, i64, or any keys the stored key before it, which release
// skips when it is no reference. The operation adopts a reference operand, so a
// hit or a miss ends releasing the incoming one.
func (m *Machine) mapDelete(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	shape, ok := m.mapOf(op.Args[0])
	if !ok || !shape.Serves(op.Op, s.Type(op.Args[1]).Kind(), 0) {
		return false
	}
	var exit, resume asm.Label
	bridge := m.keyExits(s, shape, op.Args[1])
	if bridge {
		exit, resume = s.Bridge()
	}
	hit, done := a.Label(), a.Label()
	kind := s.Type(op.Args[1]).Kind()
	data := m.container(a, s.Reg(op.Args[0]))
	k := m.key(a, s, shape, op.Args[1], exit, done)
	t := m.table(a, data)
	index, tag := m.home(a, t, k)
	slot := m.probe(a, t, k, index, tag, asm.VReg{}, hit, done)

	a.Bind(hit)
	state, count := m.vreg(), m.vreg()
	a.Emit(target.LDI(state, jit.SlotDead)...)
	a.Emit(
		target.STRBR(state, t.ctrl, index),
		target.LDR(count, data, int16(jit.OffsetMapCount)), target.SUBI(count, count, 1), target.STR(count, data, int16(jit.OffsetMapCount)),
	)
	if shape.Key == types.KindRef || shape.Key == types.KindI64 || (shape.Key == types.KindAny && (kind == types.KindRef || kind == types.KindI64)) {
		stored := m.vreg()
		a.Emit(target.LDR(stored, slot, 0))
		m.release(a, stored, s)
	}
	if owns(shape.Elem) {
		old := m.vreg()
		a.Emit(target.LDR(old, slot, 8))
		m.release(a, old, s)
	}
	a.Bind(done)
	if kind == types.KindRef {
		m.release(a, s.Reg(op.Args[1]), s)
	}
	if bridge {
		a.Bind(resume)
	}
	return true
}

// mapOf is the shape of map operand v when a map guard admitted it.
// next steps a built-in map or array walker in place, as cursor.next steps it
// when the walk goes on: the handle must be the only reference to a
// continuation of the module's walker layout (Site.Continuation), fresh or
// suspended, with a cursor of the shape's family, else it deopts with nothing
// written. A step the Go step serves bridges, also with nothing written.
//
// A map walk bridges when it ended, is of another generation (map.clear), was
// moved by a rehash since its last step (its epoch has a next one), is over a
// map of other kinds than the shape's, or is at its end. Otherwise it scans
// the insertion order from the iterator's position for a live entry, loads its
// key and value at the shape's kinds as cursor.next delivers them (an i8 key
// from its table byte, an i64 raw from its I64 cell), and writes back the
// position and the started and done flags (never a pointer: the epoch is the
// Go step's).
//
// An array walk bridges when its array has another representation than the
// shape's, a HostArray included, or when its position reached the length read
// at this step, so an append or a removal during the walk is seen as
// Interpreter.arrayGet sees it. Otherwise it loads the element at the
// position, a pair also delivering the position as its index, and advances
// the position.
//
// Then it writes the state byte and retains a reference key, value, or
// element. The shape's kinds are the tag's, which the translator checked.
func (m *Machine) next(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	layout, shape := s.Continuation(), op.Shape
	if layout.Itab == 0 || len(op.Args) != 1 || len(op.Results) < 2 || len(op.Results) > 3 {
		return false
	}
	var kinds []types.Kind
	switch shape.Form {
	case ssa.FormMap:
		kinds = []types.Kind{shape.Key, shape.Elem}[:len(op.Results)-1]
	case ssa.FormArray:
		kinds = []types.Kind{types.KindI32, shape.Elem}[3-len(op.Results):]
	default:
		return false
	}
	for j, k := range kinds {
		switch k {
		case types.KindI1, types.KindI8, types.KindI32, types.KindI64, types.KindF32, types.KindF64, types.KindRef:
		default:
			return false
		}
		if s.Type(op.Results[1+j]) != ssa.TypeOf(k) {
			return false
		}
	}
	handle, deopt := s.Reg(op.Args[0]), s.Deopt()
	exit, resume := s.Bridge()

	m.count(a, handle, deopt)
	a.Emit(target.CMPI(target.X17, 1), target.BCondLabel(target.OpBNE, deopt))
	slot := m.heap(a, handle)
	a.Emit(target.LDR(target.X16, slot, 0))
	expect(a, uint64(layout.Itab), deopt)
	c, cur := m.vreg(), m.vreg()
	steps := a.Label()
	a.Emit(
		target.LDR(c, slot, int16(jit.OffsetData)),
		target.LDRB(target.X16, c, int16(layout.State)),
		target.CMPI(target.X16, uint16(layout.Fresh)), target.BCondLabel(target.OpBEQ, steps),
		target.CMPI(target.X16, uint16(layout.Suspended)), target.BCondLabel(target.OpBNE, deopt),
	)
	a.Bind(steps)
	family := layout.Array
	if shape.Form == ssa.FormMap {
		family = layout.Map
	}
	a.Emit(
		target.LDR(cur, c, int16(layout.Cursor)), target.CBZLabel(cur, deopt),
		target.LDRB(target.X16, cur, int16(layout.Family)), target.CMPI(target.X16, uint16(family)), target.BCondLabel(target.OpBNE, deopt),
	)
	if shape.Form == ssa.FormMap {
		it, table := int16(layout.Iterator), m.vreg()
		a.Emit(
			target.LDRB(target.X16, cur, it+int16(jit.OffsetIteratorStarted)), target.LDRB(target.X17, cur, it+int16(jit.OffsetIteratorDone)),
			target.AND(target.X16, target.X16, target.X17), target.CBNZLabel(target.X16, exit),
			target.LDR(table, cur, it+int16(jit.OffsetIteratorMap)),
			target.LDR(target.X16, cur, it+int16(jit.OffsetIteratorGen)), target.LDR(target.X17, table, int16(jit.OffsetMapGen)),
			target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBNE, exit),
			target.LDR(target.X16, cur, it+int16(jit.OffsetIteratorEpoch)), target.LDR(target.X16, target.X16, int16(jit.OffsetEpochNext)),
			target.CBNZLabel(target.X16, exit),
			target.LDR(target.X16, table, int16(jit.OffsetMapTyp)), target.LDRH(target.X16, target.X16, int16(jit.OffsetMapTypeKinds)),
		)
		expect(a, uint64(shape.Key)|uint64(shape.Elem)<<8, exit)

		// order[p] is a live entry while its slot is full and points back at p.
		p, used, order, ctrl, pos := m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg()
		scan := a.Label()
		a.Emit(
			target.LDR(p, cur, it+int16(jit.OffsetIteratorPos)), target.LDR(used, table, int16(jit.OffsetMapUsed)),
			target.LDR(order, table, int16(jit.OffsetMapOrder)), target.LDR(ctrl, table, int16(jit.OffsetMapCtrl)),
			target.LDR(pos, table, int16(jit.OffsetMapPos)),
			target.SUBI(p, p, 1),
		)
		a.Bind(scan)
		a.Emit(
			target.ADDI(p, p, 1),
			target.CMP(p, used), target.BCondLabel(target.OpBGE, exit),
			target.LDRR(target.W16, order, p), target.LDRBR(target.X17, ctrl, target.X16),
			target.TSTI(target.X17, jit.SlotFull), target.BCondLabel(target.OpBEQ, scan),
			target.LDRR(target.W17, pos, target.X16), target.CMP(target.X17, p), target.BCondLabel(target.OpBNE, scan),
		)
		entry := m.vreg()
		a.Emit(
			target.LDR(entry, table, int16(jit.OffsetMapSlots)), target.LSLI(target.X16, target.X16, 4), target.ADD(entry, entry, target.X16),
			target.ADDI(p, p, 1),
		)
		for j, k := range kinds {
			dst, at := s.Reg(op.Results[1+j]), int16(8*j)
			switch {
			case k == types.KindI64:
				word := m.vreg()
				a.Emit(target.LDR(word, entry, at))
				m.i64(a, word, dst, exit)
			case k == types.KindI8 && j == 0:
				// A table holds an i8 key as its byte, a Boxed value its lane.
				a.Emit(target.LDRSB(dst, entry, at))
			default:
				a.Emit(target.LDR(dst, entry, at))
			}
		}
		a.Emit(target.STR(p, cur, it+int16(jit.OffsetIteratorPos)))
		a.Emit(target.LDI(target.X16, 1)...)
		a.Emit(target.STRB(target.X16, cur, it+int16(jit.OffsetIteratorStarted)), target.STRB(target.XZR, cur, it+int16(jit.OffsetIteratorDone)))
	} else {
		held := m.vreg()
		a.Emit(target.LDR(held, cur, int16(layout.Container)))
		array := m.heap(a, held)
		a.Emit(target.LDR(target.X16, array, 0))
		expect(a, uint64(itab(shape)), exit)
		header := m.vreg()
		a.Emit(target.LDR(header, array, int16(jit.OffsetData)))
		ptr, ln := m.span(a, header, shape.Elem)
		p, dst := m.vreg(), s.Reg(op.Results[len(op.Results)-1])
		a.Emit(target.LDR(p, cur, int16(layout.Pos)), target.CMP(p, ln), target.BCondLabel(target.OpBGE, exit))
		switch {
		case shape.Elem == types.KindI8:
			a.Emit(target.LDRSBR(dst, ptr, p))
		case stride(shape.Elem) == 1:
			a.Emit(target.LDRBR(dst, ptr, p))
		default:
			a.Emit(target.LDRR(dst, ptr, p))
		}
		if len(op.Results) == 3 {
			a.Emit(target.UXTW(s.Reg(op.Results[1]), p))
		}
		a.Emit(target.ADDI(p, p, 1), target.STR(p, cur, int16(layout.Pos)))
	}
	a.Emit(target.LDI(target.X16, uint64(layout.Suspended))...)
	a.Emit(target.STRB(target.X16, c, int16(layout.State)))
	for j, k := range kinds {
		if k == types.KindRef {
			m.retain(a, s.Reg(op.Results[1+j]))
		}
	}
	m.Const(a, s.Reg(op.Results[0]), 1)
	a.Bind(resume)
	return true
}

// i64 unboxes the i64 in word into dst as stack-code borrowI64 does: a word
// tagged Ref reads the heap-promoted I64 through its itab (any other object
// branches to miss) and data word, a borrow; every other word sign-extends
// its 49-bit payload. I64 and Ref tags differ only in bit 49, so the inline
// path tests that bit and branches past the ref path.
func (m *Machine) i64(a *asm.Assembler, word, dst asm.Reg, miss asm.Label) {
	inline, done := a.Label(), a.Label()
	a.Emit(target.LSRI(target.X16, word, types.VBits), target.TSTI(target.X16, 1), target.BCondLabel(target.OpBEQ, inline))
	expect(a, types.Mark(types.KindRef)>>types.VBits, inline)
	m.cell(a, word, dst, miss)
	a.Emit(target.BLabel(done))

	a.Bind(inline)
	a.Emit(target.SBFX(dst, word, 0, types.VBits))
	a.Bind(done)
}

// cell loads into dst the integer of the I64 cell the ref word ref names,
// branching to miss when it names any other object.
func (m *Machine) cell(a *asm.Assembler, ref, dst asm.Reg, miss asm.Label) {
	heap := m.heap(a, ref)
	a.Emit(target.LDR(target.X16, heap, 0))
	expect(a, uint64(jit.Itab(types.I64(0))), miss)
	a.Emit(target.LDR(dst, heap, int16(jit.OffsetData)), target.LDR(dst, dst, 0))
}

// retain counts one more reference to ref, as Heap.Retain:
// never the null one.
func (m *Machine) retain(a *asm.Assembler, ref asm.VReg) {
	skip := a.Label()
	m.count(a, ref, skip)
	a.Emit(target.ADDI(target.X17, target.X17, 1), target.STR(target.X17, target.X16, 0))
	a.Bind(skip)
}

func (m *Machine) mapOf(v ssa.Value) (ssa.Shape, bool) {
	shape, ok := m.guards[v]
	return shape, ok && shape.Form == ssa.FormMap
}

// keyExits reports whether deriving the key of operand v can branch to the
// bridge: a string map's non-constant reference and an any map's reference key.
// Every other key path, a wide i64 included, only branches to nan.
func (m *Machine) keyExits(s compile.Site, shape ssa.Shape, v ssa.Value) bool {
	kind := s.Type(v).Kind()
	if kind == types.KindRef {
		if o, ok := s.Object(v); ok && o.String != nil {
			return false
		}
	}
	switch shape.Key {
	case types.KindRef:
		return true
	case types.KindAny:
		return kind == types.KindRef
	}
	return false
}

// key derives the table word of operand v, as Map.resolve makes it. A scalar
// is its word in the typed map of its kind (see scalar), and in an any map it
// is the retagged word boxed derives. A constant String operand takes its hash
// from the module (see literal). A NaN never hits, so it branches to nan,
// which a lookup or delete ends and a set bridges through before the table is
// touched. An i64 beyond the inline range is matched by value (see wide). In a
// string map, a reference key is a String's own word hashed by its bytes, and
// anything else, a scalar word, null, or another reference, bridges through
// exit, so the interpreter raises the type mismatch Map.Accepts does before the
// table is touched; an any map takes other references by identity (see boxed
// and dispatch).
func (m *Machine) key(a *asm.Assembler, s compile.Site, shape ssa.Shape, v ssa.Value, exit, nan asm.Label) key {
	word := s.Reg(v)
	switch shape.Key {
	case types.KindAny:
		if s.Type(v).Kind() == types.KindRef {
			if k, ok := m.literal(a, s, v); ok {
				return k
			}
		}
		return m.boxed(a, word, s.Type(v).Kind(), exit, nan)
	case types.KindRef:
		if k, ok := m.literal(a, s, v); ok {
			return k
		}
		expectRef(a, word, exit)
		ptr, size := m.text(a, word, exit)
		return key{word: word, base: m.hash(a, ptr, size), ptr: ptr, size: size}
	}
	if shape.Key == types.KindI64 {
		return m.wide(a, word, false)
	}
	k := m.scalar(a, word, shape.Key, nan)
	return key{word: k, base: k}
}

// literal derives the key of operand v when it is a constant String, in a map
// of String or any keys: the word and bytes are the dynamic path's, and the hash
// is an immediate, since the operand is known to be that String and no table
// seed is part of the base.
func (m *Machine) literal(a *asm.Assembler, s compile.Site, v ssa.Value) (key, bool) {
	o, ok := s.Object(v)
	if !ok || o.String == nil {
		return key{}, false
	}
	word := s.Reg(v)
	ptr, size := m.view(a, m.heap(a, word))
	base := m.vreg()
	a.Emit(target.LDI(base, o.String.Hash())...)
	return key{word: word, base: base, ptr: ptr, size: size}, true
}

// boxed derives the table word of operand word of kind in an any map, as
// Map.resolve does for the boxed value: an i1, i8, or i32 retags to an i32
// carrying its payload, so equal integers of any width are one key; a float is
// its boxed bits, an f32 with its tag and -0 folded into +0; an inline i64 is
// its boxed word, and a wide one is matched by value (see wide), since the table
// holds such a key as a heap cell. A reference operand is a boxed value of unknown
// kind, which dispatches on its tag at run time: an integer retags, an inline
// i64 is itself, an f64 folds -0 and branches to nan on a NaN, a String is its
// word hashed by its bytes, any other reference is its word by identity, and a
// null reference, an I64 cell of an inline value, or an f32 bridges through
// exit; an I64 cell of a wide value is its word by identity or by value.
func (m *Machine) boxed(a *asm.Assembler, word asm.VReg, kind types.Kind, exit, nan asm.Label) key {
	if kind == types.KindRef {
		return m.dispatch(a, word, exit, nan)
	}
	tag := func(k asm.VReg, kind types.Kind) key {
		a.Emit(target.LDI(target.X17, types.Mark(kind))...)
		a.Emit(target.ORR(k, k, target.X17))
		return key{word: k, base: k}
	}
	switch kind {
	case types.KindI1, types.KindI32:
		return tag(m.scalar(a, word, kind, nan), types.KindI32)
	case types.KindI8:
		k, low := m.vreg(), m.ivreg(asm.Width32)
		a.Emit(target.SXTB(low, word), target.UXTW(k, low))
		return tag(k, types.KindI32)
	case types.KindI64:
		return m.wide(a, word, true)
	case types.KindF32:
		return tag(m.scalar(a, word, kind, nan), types.KindF32)
	}
	k := m.scalar(a, word, kind, nan)
	return key{word: k, base: k}
}

// scalar derives the table word of scalar operand word of kind, as the typed map
// of that kind stores it: an i32 zero-extends, an i8 keeps its low byte, and an
// i1 is 0 or 1 (a Boxed.Bool is any nonzero payload). A float is its bits, with
// -0 folded into the word of +0 by zeroing a word whose bits below the sign are
// clear; a NaN never hits, so it branches to nan. An i64 is derived by wide.
func (m *Machine) scalar(a *asm.Assembler, word asm.VReg, kind types.Kind, nan asm.Label) asm.VReg {
	k := m.vreg()
	switch kind {
	case types.KindI32:
		a.Emit(target.UXTW(k, word))
	case types.KindI8:
		a.Emit(target.UXTB(k, word))
	case types.KindF32:
		a.Emit(target.FCMP(word, word), target.BCondLabel(target.OpBVS, nan), target.FMOV(target.W16, word))
		a.Emit(target.TSTI(target.X16, 1<<31-1), target.CSEL(k, target.XZR, target.X16, target.CondEQ))
	case types.KindF64:
		a.Emit(target.FCMP(word, word), target.BCondLabel(target.OpBVS, nan), target.FMOV(target.X16, word))
		a.Emit(target.TSTI(target.X16, 1<<63-1), target.CSEL(k, target.XZR, target.X16, target.CondEQ))
	default:
		a.Emit(target.CMPI(word, 0), target.CSET(k, target.CondNE))
	}
	return k
}

// wide derives the key of i64 operand word: inside the inline range it is the
// word a typed i64 map stores, or, tagged, the boxed word an any map does; beyond
// it the table holds the key as an I64 cell, so the key is matched by value: the
// base hash and ptr are the value, the size is -2, and the word is the reserved
// tag 111, which no table holds, so only the probe's content check can hit it.
func (m *Machine) wide(a *asm.Assembler, word asm.VReg, tagged bool) key {
	k := key{word: m.vreg(), base: m.vreg(), ptr: word, size: m.vreg(), mixed: true, scalar: true}
	big, done := a.Label(), a.Label()
	a.Emit(target.SBFX(target.X16, word, 0, types.VBits), target.CMP(target.X16, word), target.BCondLabel(target.OpBNE, big))
	if tagged {
		a.Emit(target.ANDI(k.word, word, types.VMask))
		a.Emit(target.LDI(target.X17, types.Mark(types.KindI64))...)
		a.Emit(target.ORR(k.word, k.word, target.X17))
	} else {
		a.Emit(target.MOV(k.word, word))
	}
	a.Emit(target.MOV(k.base, k.word), target.MOVN(k.size, 0, 0), target.BLabel(done))
	a.Bind(big)
	a.Emit(target.LDI(k.word, types.Mark(types.TMask))...)
	a.Emit(target.MOV(k.base, word), target.MOVN(k.size, 1, 0))
	a.Bind(done)
	return k
}

// dispatch derives the key of a boxed word of unknown kind (see boxed). Its
// tag, less that of an i32, is 0 or 1 for an i32 or i8, which zero-extend, 2 for
// an i1, whose nonzero payload folds into 1, -1 for a reference, -2 for an inline
// i64, and -3 for an f32; every other word is an f64, which includes +Inf,
// BoxedNaN at -4, and the reserved tag 111, which is never produced. An f64 is
// tested for a NaN and for -0 on the word shifted left once, without the sign.
// The size starts at -1; a String gives it a length and a wide I64 cell -2.
func (m *Machine) dispatch(a *asm.Assembler, word asm.Reg, exit, nan asm.Label) key {
	small, ref, same, other, ident, done, flag := a.Label(), a.Label(), a.Label(), a.Label(), a.Label(), a.Label(), a.Label()
	k := key{word: m.vreg(), base: m.vreg(), ptr: m.vreg(), size: m.vreg(), mixed: true}
	a.Emit(target.MOVN(k.size, 0, 0), target.MOVZ(k.ptr, 0, 0))
	a.Emit(target.LSRI(target.X16, word, types.VBits))
	a.Emit(target.LDI(target.X17, types.Mark(types.KindI32)>>types.VBits)...)
	a.Emit(
		target.SUB(target.X16, target.X16, target.X17),
		target.CMPI(target.X16, 1), target.BCondLabel(target.OpBLS, small),
		target.CMNI(target.X16, 1), target.BCondLabel(target.OpBEQ, ref),
		target.CMNI(target.X16, 2), target.BCondLabel(target.OpBEQ, same),
		target.CMNI(target.X16, 3), target.BCondLabel(target.OpBEQ, exit),
		target.CMPI(target.X16, 2), target.BCondLabel(target.OpBEQ, flag),
		target.LSLI(target.X16, word, 1),
	)
	a.Emit(target.LDI(target.X17, 0xFFE0<<48)...)
	a.Emit(
		target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBHI, nan),
		target.CMPI(target.X16, 0), target.CSEL(k.word, target.XZR, word, target.CondEQ),
		target.MOV(k.base, k.word), target.BLabel(done),
	)
	a.Bind(small)
	a.Emit(target.UXTW(k.word, word))
	a.Emit(target.LDI(target.X17, types.Mark(types.KindI32))...)
	a.Emit(target.ORR(k.word, k.word, target.X17), target.MOV(k.base, k.word), target.BLabel(done))
	a.Bind(flag)
	a.Emit(target.TSTI(word, types.VMask), target.CSET(k.word, target.CondNE))
	a.Emit(target.LDI(target.X17, types.Mark(types.KindI32))...)
	a.Emit(target.ORR(k.word, k.word, target.X17), target.MOV(k.base, k.word), target.BLabel(done))
	a.Bind(same)
	a.Emit(target.MOV(k.word, word), target.MOV(k.base, word), target.BLabel(done))
	a.Bind(ref)
	a.Emit(target.SBFX(target.X16, word, 0, 32), target.CBZLabel(target.X16, exit))
	ptr, size := m.text(a, word, other)
	a.Emit(target.MOV(k.ptr, ptr), target.MOV(k.size, size), target.MOV(k.word, word))
	a.Emit(target.MOV(k.base, m.hash(a, ptr, size)), target.BLabel(done))
	a.Bind(other)
	a.Emit(target.LDI(target.X17, uint64(jit.Itab(types.I64(0))))...)
	a.Emit(target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBNE, ident))
	cell := m.heap(a, word)
	a.Emit(target.LDR(cell, cell, int16(jit.OffsetData)), target.LDR(cell, cell, 0))
	a.Emit(target.SBFX(target.X16, cell, 0, types.VBits), target.CMP(target.X16, cell), target.BCondLabel(target.OpBEQ, exit))
	a.Emit(target.MOV(k.word, word), target.MOV(k.base, cell), target.MOV(k.ptr, cell), target.MOVN(k.size, 1, 0), target.BLabel(done))
	a.Bind(ident)
	a.Emit(target.MOV(k.word, word), target.MOV(k.base, word))
	a.Bind(done)
	return k
}

// hash is String.Hash of the size bytes at ptr, emitted bit for bit: a string of
// 8 or more bytes folds all but its last 8 in 8-byte mixes of the running hash
// and takes its last 8 as a; one of 4 to 7 takes its first and last 4 as a and
// b; one of 1 to 3 packs its first, middle, and last byte into a; and a final
// mix of a and b with the hash yields the result. Every load stays inside the
// string, the tails by backing up from its end.
func (m *Machine) hash(a *asm.Assembler, ptr, size asm.VReg) asm.VReg {
	loop, last, short, tiny, fold := a.Label(), a.Label(), a.Label(), a.Label(), a.Label()
	k0, k1, h, lo, hi, end, at, t, u, v, base := m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg()
	a.Emit(target.LDI(k0, types.HashMix0)...)
	a.Emit(target.LDI(k1, types.HashMix1)...)
	a.Emit(target.LDI(target.X17, types.Hashkey())...)
	a.Emit(
		target.EOR(h, target.X17, size), target.MOVZ(lo, 0, 0), target.MOVZ(hi, 0, 0),
		target.CMPI(size, 8), target.BCondLabel(target.OpBCC, short),
		// at < end is i+8 < size.
		target.ADD(end, ptr, size), target.SUBI(end, end, 8), target.MOV(at, ptr),
	)
	a.Bind(loop)
	a.Emit(
		target.CMP(at, end), target.BCondLabel(target.OpBCS, last),
		target.LDR(t, at, 0), target.EOR(t, t, k1), target.EOR(u, h, k0),
		target.MUL(v, t, u), target.UMULH(h, t, u), target.EOR(h, h, v),
		target.ADDI(at, at, 8), target.BLabel(loop),
	)
	a.Bind(last)
	a.Emit(target.LDR(lo, end, 0), target.BLabel(fold))
	a.Bind(short)
	a.Emit(
		target.CMPI(size, 4), target.BCondLabel(target.OpBCC, tiny),
		target.LDR(target.W16, ptr, 0), target.MOV(lo, target.X16),
		target.ADD(t, ptr, size), target.SUBI(t, t, 4), target.LDR(target.W16, t, 0), target.MOV(hi, target.X16),
		target.BLabel(fold),
	)
	a.Bind(tiny)
	a.Emit(
		target.CBZLabel(size, fold),
		target.LDRB(lo, ptr, 0), target.LSLI(lo, lo, 16),
		target.LSRI(t, size, 1), target.LDRBR(t, ptr, t), target.LSLI(t, t, 8), target.ORR(lo, lo, t),
		target.SUBI(t, size, 1), target.LDRBR(t, ptr, t), target.ORR(lo, lo, t),
	)
	a.Bind(fold)
	a.Emit(
		target.EOR(lo, lo, k1), target.EOR(hi, hi, h), target.EOR(hi, hi, k0),
		target.MUL(v, lo, hi), target.UMULH(t, lo, hi), target.EOR(base, v, t),
	)
	return base
}

// table loads the words of the map table whose data word is data.
func (m *Machine) table(a *asm.Assembler, data asm.VReg) table {
	t := table{data: data, ctrl: m.vreg(), slots: m.vreg(), mask: m.vreg()}
	a.Emit(
		target.LDR(t.ctrl, data, int16(jit.OffsetMapCtrl)),
		target.LDR(t.slots, data, int16(jit.OffsetMapSlots)),
		target.LDR(t.mask, data, int16(jit.OffsetMapMask)),
	)
	return t
}

// home is the home slot and control byte of k, as Map.find computes them
// from the hash (base ^ seed) * MapHash: the slot is hash >> shift & mask, and
// the control byte SlotFull with the seven hash bits below the slot's.
func (m *Machine) home(a *asm.Assembler, t table, k key) (index, tag asm.VReg) {
	index, tag = m.vreg(), m.vreg()
	a.Emit(target.LDR(target.X16, t.data, int16(jit.OffsetMapSeed)), target.EOR(tag, k.base, target.X16))
	a.Emit(target.LDI(target.X17, jit.MapHash)...)
	a.Emit(
		target.MUL(tag, tag, target.X17),
		target.LDR(target.X16, t.data, int16(jit.OffsetMapShift)),
		target.LSR(index, tag, target.X16),
		target.AND(index, index, t.mask),
		target.SUBI(target.X16, target.X16, 7),
		target.LSR(tag, tag, target.X16),
		target.ANDI(tag, tag, 0x7F),
		target.ORRI(tag, tag, jit.SlotFull),
	)
	return index, tag
}

// probe walks the table linearly from index, as Map.find does. It branches
// to miss at an empty slot and to hit at a full slot holding k's word, or, for a
// String key, a String of equal content, or, for a wide i64 key, an I64 cell of
// equal value: that check runs only on a tag hit of another word. It leaves the
// slot's index in index and its address in the returned register. A slot whose
// control byte is not tag, a dead one included, is passed over. A set passes
// free, holding -1, and probe leaves in it the first dead slot it passed.
func (m *Machine) probe(a *asm.Assembler, t table, k key, index, tag, free asm.VReg, hit, miss asm.Label) asm.VReg {
	loop, next := a.Label(), a.Label()
	state, slot, word := m.vreg(), m.vreg(), m.vreg()
	a.Bind(loop)
	a.Emit(
		target.LDRBR(state, t.ctrl, index), target.CBZLabel(state, miss),
		target.CMP(state, tag), target.BCondLabel(target.OpBNE, next),
		target.LSLI(slot, index, 4), target.ADD(slot, t.slots, slot),
		target.LDR(word, slot, 0), target.CMP(word, k.word), target.BCondLabel(target.OpBEQ, hit),
	)
	if k.size != (asm.VReg{}) {
		m.content(a, word, k, hit, next)
	}
	a.Bind(next)
	if free != (asm.VReg{}) {
		step := a.Label()
		a.Emit(
			target.CMPI(state, jit.SlotDead), target.BCondLabel(target.OpBNE, step),
			target.CMPI(free, 0), target.BCondLabel(target.OpBGE, step),
			target.MOV(free, index),
		)
		a.Bind(step)
	}
	a.Emit(target.ADDI(index, index, 1), target.AND(index, index, t.mask), target.BLabel(loop))
	return slot
}

// content branches to hit when the table word word refers to a String of the
// key's bytes, or, for a wide key (size -2), to an I64 cell of its value, and to
// next when it refers to anything else or to other bytes. A map of another
// reference type may hold any reference, so the word is checked, and a key that
// is neither (a mixed key of size -1) matches by word alone; the key's pointer
// is copied since strcmp advances what it is given.
func (m *Machine) content(a *asm.Assembler, word asm.VReg, k key, hit, next asm.Label) {
	if k.mixed {
		var text asm.Label
		if !k.scalar {
			text = a.Label()
			a.Emit(target.CMPI(k.size, 0), target.BCondLabel(target.OpBGE, text))
		}
		a.Emit(target.CMNI(k.size, 2), target.BCondLabel(target.OpBNE, next))
		expectRef(a, word, next)
		cell := m.heap(a, word)
		a.Emit(target.LDR(target.X16, cell, 0))
		expect(a, uint64(jit.Itab(types.I64(0))), next)
		a.Emit(target.LDR(cell, cell, int16(jit.OffsetData)), target.LDR(cell, cell, 0), target.CMP(cell, k.ptr), target.BCondLabel(target.OpBEQ, hit), target.BLabel(next))
		if k.scalar {
			return
		}
		a.Bind(text)
	}
	expectRef(a, word, next)
	ptr, size := m.text(a, word, next)
	own := m.vreg()
	a.Emit(target.MOV(own, k.ptr))
	m.strcmp(a, [2]asm.VReg{size, k.size}, [2]asm.VReg{ptr, own}, target.CondEQ)
	a.Emit(target.BCondLabel(target.OpBEQ, hit))
}

// text loads the bytes of the String ref refers to: its data pointer and its
// size. It branches to miss when ref refers to anything else, null included,
// with the heap slot's itab in X16.
func (m *Machine) text(a *asm.Assembler, ref asm.Reg, miss asm.Label) (ptr, size asm.VReg) {
	addr := m.heap(a, ref)
	a.Emit(target.LDR(target.X16, addr, 0))
	expect(a, uint64(jit.Itab(types.String(""))), miss)
	return m.view(a, addr)
}

// view loads the bytes of the String in the heap slot at addr: its data pointer
// and its size.
func (m *Machine) view(a *asm.Assembler, addr asm.VReg) (ptr, size asm.VReg) {
	data := m.vreg()
	size, ptr = m.vreg(), m.vreg()
	a.Emit(
		target.LDR(data, addr, int16(jit.OffsetData)),
		target.LDR(size, data, int16(jit.OffsetStringLen)),
		target.LDR(ptr, data, 0),
	)
	return ptr, size
}

// strcmp compares the strings of data pointers ptr and sizes size, which it
// advances ptr through: it leaves the flags of the first differing word or
// byte, else of the sizes, for cond to read unsigned. A shared data pointer skips
// the bytes, and an equality relation leaves early on unequal sizes. Otherwise
// a word loop compares 8 bytes while that many of the shorter size remain, and
// a byte loop the tail. It only loads.
func (m *Machine) strcmp(a *asm.Assembler, size, ptr [2]asm.VReg, cond uint8) {
	out, tail, step, words, bytes := a.Label(), a.Label(), a.Label(), a.Label(), a.Label()
	rest := m.vreg()
	a.Emit(target.CMP(size[0], size[1]))
	if cond == target.CondEQ || cond == target.CondNE {
		a.Emit(target.BCondLabel(target.OpBNE, out))
	}
	a.Emit(
		target.CSEL(rest, size[0], size[1], target.CondCC),
		target.CMP(ptr[0], ptr[1]), target.BCondLabel(target.OpBEQ, tail),
	)
	a.Bind(words)
	a.Emit(
		target.CMPI(rest, 8), target.BCondLabel(target.OpBCC, bytes),
		target.LDR(target.X16, ptr[0], 0), target.LDR(target.X17, ptr[1], 0),
		target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBEQ, step),
		target.REV(target.X16, target.X16), target.REV(target.X17, target.X17),
		target.CMP(target.X16, target.X17), target.BLabel(out),
	)
	a.Bind(step)
	a.Emit(
		target.ADDI(ptr[0], ptr[0], 8), target.ADDI(ptr[1], ptr[1], 8),
		target.SUBI(rest, rest, 8), target.BLabel(words),
	)
	a.Bind(bytes)
	a.Emit(
		target.CBZLabel(rest, tail),
		target.LDRB(target.X16, ptr[0], 0), target.LDRB(target.X17, ptr[1], 0),
		target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBNE, out),
		target.ADDI(ptr[0], ptr[0], 1), target.ADDI(ptr[1], ptr[1], 1),
		target.SUBI(rest, rest, 1), target.BLabel(bytes),
	)
	a.Bind(tail)
	a.Emit(target.CMP(size[0], size[1]))
	a.Bind(out)
}

// elements is the element pointer and length of guarded array v: the ones
// its slice loaded, or the span of its heap data word.
func (m *Machine) elements(a *asm.Assembler, s compile.Site, v ssa.Value, shape ssa.Shape) (ptr, ln asm.VReg) {
	if sliced, ok := m.slices[v]; ok {
		return sliced[0], sliced[1]
	}
	return m.span(a, m.container(a, s.Reg(v)), shape.Elem)
}

// span is the element pointer and length of the array whose heap data word is
// header: a boxed slice header for a scalar Kind's TypedArray[T], or the Elems
// header embedded in *types.Array for KindRef, which it moves header to.
func (m *Machine) span(a *asm.Assembler, header asm.VReg, elem types.Kind) (ptr, ln asm.VReg) {
	if elem == types.KindRef {
		a.Emit(target.ADDI(header, header, uint16(jit.OffsetArrayElems)))
	}
	ptr, ln = m.vreg(), m.vreg()
	a.Emit(target.LDR(ptr, header, 0))
	a.Emit(target.LDR(ln, header, int16(jit.OffsetSliceLen)))
	return ptr, ln
}

// container is the heap slot's data word for a guarded ref: *types.Array or
// *types.Struct, the heap's own pointer-shaped representation.
func (m *Machine) container(a *asm.Assembler, ref asm.Reg) asm.VReg {
	addr := m.heap(a, ref)
	data := m.vreg()
	a.Emit(target.LDR(data, addr, int16(jit.OffsetData)))
	return data
}

// heap is the address of ref's own heap slot: Context.Heap plus its index
// scaled by the 16 bytes of a slot's interface word pair.
func (m *Machine) heap(a *asm.Assembler, ref asm.Reg) asm.VReg {
	addr := m.vreg()
	a.Emit(target.SBFX(addr, ref, 0, 32), target.LSLI(addr, addr, 4))
	a.Emit(target.LDR(target.X16, Ctx, int16(jit.OffsetHeap)))
	a.Emit(target.ADD(addr, target.X16, addr))
	return addr
}

// element deopts unless op's array index is within [0, ln) and addresses
// its element of 1<<shift bytes off ptr: through the index's own 32-bit
// register, sign-extended, with no check for an index a bound proves within
// op's slice; at an immediate offset for a constant index the 12-bit compare
// and scaled load fields both hold; else through the checked index register
// the access scales.
func (m *Machine) element(a *asm.Assembler, s compile.Site, op ssa.Operation, ptr, ln asm.Reg, shift uint8) address {
	v := op.Args[1]
	if b, ok := m.bounds[v]; ok && b.slice == op.Args[0] {
		return address{base: ptr, index: b.index}
	}
	if c, ok := s.Const(v); ok && int32(c) >= 0 && int32(c) <= imm12 {
		a.Emit(target.CMPI(ln, uint16(c)), target.BCondLabel(target.OpBLS, s.Trap()))
		return address{base: ptr, offset: int16(c << shift)}
	}
	return address{base: ptr, index: m.index(a, s, s.Reg(v), ln)}
}

// index sign-extends a native i32 index and deopts unless it is within
// [0, length), matching an array or struct bounds guard: one unsigned
// compare, since a negative index extends to above any length.
func (m *Machine) index(a *asm.Assembler, s compile.Site, at, length asm.Reg) asm.VReg {
	idx := m.vreg()
	a.Emit(target.SXTW(idx, at))
	a.Emit(target.CMP(idx, length), target.BCondLabel(target.OpBCS, s.Trap()))
	return idx
}

// offset is ptr advanced by idx elements of 1<<shift bytes.
func (m *Machine) offset(a *asm.Assembler, ptr, idx asm.Reg, shift uint8) asm.VReg {
	off := m.vreg()
	a.Emit(target.LSLI(off, idx, shift))
	a.Emit(target.ADD(off, ptr, off))
	return off
}

// replace stores ref word at p, then releases the word it overwrote.
func (m *Machine) replace(a *asm.Assembler, s compile.Site, p address, word asm.Reg) {
	old := m.vreg()
	a.Emit(p.row(target.LDR, target.LDRR, old))
	a.Emit(p.row(target.STR, target.STRR, word))
	m.release(a, old, s)
}

// release counts one reference to ref less, as Heap.Release:
// never the null one. The last reference leaves through the release stub.
func (m *Machine) release(a *asm.Assembler, ref asm.VReg, s compile.Site) {
	last, resume := s.Release(ref)
	m.count(a, ref, resume)
	a.Emit(
		target.CMPI(target.X17, 1),
		target.BCondLabel(target.OpBLE, last),
		target.SUBI(target.X17, target.X17, 1),
		target.STR(target.X17, target.X16, 0),
	)
	a.Bind(resume)
}

// count points X16 at the reference count of ref and loads it into X17. A
// value that is no reference skips, and so does the null one, a zero index. The
// count stays in X17 past rows that write only X16, as container's do: Suspend
// tests it after them.
func (m *Machine) count(a *asm.Assembler, ref asm.VReg, skip asm.Label) {
	expectRef(a, ref, skip)
	a.Emit(
		target.SBFX(target.X17, ref, 0, 32),
		target.CBZLabel(target.X17, skip),
		target.LDR(target.X16, Ctx, int16(jit.OffsetRC)),
		target.LSLI(target.X17, target.X17, 3),
		target.ADD(target.X16, target.X16, target.X17),
		target.LDR(target.X17, target.X16, 0),
	)
}

// vreg is a fresh 64-bit register no SSA value names.
func (m *Machine) vreg() asm.VReg {
	return m.ivreg(asm.Width64)
}

// ivreg returns a fresh integer scratch register at width, tracked by the
// allocator like any SSA temp.
func (m *Machine) ivreg(width asm.RegWidth) asm.VReg {
	m.temp--
	return asm.NewVReg(m.temp, asm.RegTypeInt, width)
}

// owns reports whether a map of elements of kind owns references through them:
// a ref, or an i64 that is a reference to a heap-promoted value when it is wide.
func owns(kind types.Kind) bool {
	return kind == types.KindRef || kind == types.KindI64
}

// arith lowers add or sub at width. A constant operand within imm12 becomes
// an immediate, a negative one through the opposite operation; only add
// takes it first.
func arith(a *asm.Assembler, op ssa.Operation, s compile.Site, add bool) bool {
	width := s.Reg(op.Results[0]).Width()
	src, k := op.Args[0], op.Args[1]
	n, ok := immediate(s, k, width)
	if !ok && add {
		src, k = k, src
		n, ok = immediate(s, k, width)
	}
	if !ok {
		if add {
			return binary(a, op, s, target.ADD)
		}
		return binary(a, op, s, target.SUB)
	}
	x, dst := s.Reg(src), s.Reg(op.Results[0])
	if add == (n >= 0) {
		a.Emit(target.ADDI(dst, x, uint16(max(n, -n))))
	} else {
		a.Emit(target.SUBI(dst, x, uint16(max(n, -n))))
	}
	return true
}

// signed reports whether cond reads no carry flag, so CMN stands for CMP.
func signed(cond uint8) bool {
	switch cond {
	case target.CondEQ, target.CondNE, target.CondLT, target.CondGT, target.CondLE, target.CondGE:
		return true
	}
	return false
}

// cellless reports whether v is a constant that names no I64 cell: null, a
// scalar word, or a String.
func cellless(s compile.Site, v ssa.Value) bool {
	word, ok := s.Const(v)
	if !ok {
		return false
	}
	if o, ok := s.Object(v); ok && o.String != nil {
		return true
	}
	return types.Boxed(word) == types.BoxedNull || types.Boxed(word).Kind() != types.KindRef
}

// immediate reports the constant v as a signed number at width when its
// magnitude fits one imm12 field.
func immediate(s compile.Site, v ssa.Value, width asm.RegWidth) (int64, bool) {
	word, ok := s.Const(v)
	if !ok {
		return 0, false
	}
	n := int64(word)
	if width == asm.Width32 {
		n = int64(int32(word))
	}
	return n, n >= -imm12 && n <= imm12
}

// checked lowers the overflow-checked add, sub, and mul: the wrapped result,
// then an i1 set when the exact result does not fit the lane, read signed or
// unsigned. Add and sub read the overflow flag, or for unsigned the carry. A
// mul compares the high half of the full product with the sign of the low half
// (unsigned: with zero), in scratch X16 and X17 so the operands survive
// a result that shares their register.
func checked(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	x, y, dst, flag := s.Reg(op.Args[0]), s.Reg(op.Args[1]), s.Reg(op.Results[0]), s.Reg(op.Results[1])
	wide := x.Width() == asm.Width64
	unsigned := op.Op == ssa.OpIntUAddOvf || op.Op == ssa.OpIntUSubOvf || op.Op == ssa.OpIntUMulOvf
	// Signed add and sub read the overflow flag; the unsigned forms read the
	// carry: set after an add, clear after a sub.
	overflow, borrow := target.CondVS, target.CondVS
	if unsigned {
		overflow, borrow = target.CondCS, target.CondCC
	}
	switch op.Op {
	case ssa.OpIntSAddOvf, ssa.OpIntUAddOvf:
		a.Emit(target.ADDS(dst, x, y), target.CSET(flag, overflow))
	case ssa.OpIntSSubOvf, ssa.OpIntUSubOvf:
		a.Emit(target.SUBS(dst, x, y), target.CSET(flag, borrow))
	case ssa.OpIntSMulOvf, ssa.OpIntUMulOvf:
		switch {
		case wide && unsigned:
			a.Emit(target.UMULH(target.X16, x, y), target.MUL(dst, x, y), target.CMPI(target.X16, 0))
		case wide:
			a.Emit(target.SMULH(target.X16, x, y), target.MUL(dst, x, y), target.ASRI(target.X17, dst, 63), target.CMP(target.X16, target.X17))
		case unsigned:
			a.Emit(target.UMULL(target.X16, x, y), target.UXTW(target.X17, target.W16), target.CMP(target.X16, target.X17), target.MOVW(dst, target.X16))
		default:
			a.Emit(target.SMULL(target.X16, x, y), target.SXTW(target.X17, target.W16), target.CMP(target.X16, target.X17), target.MOVW(dst, target.X16))
		}
		a.Emit(target.CSET(flag, target.CondNE))
	default:
		return false
	}
	return true
}

// quotient is the float division, which traps on a zero divisor of either
// sign as integer division does. NaN is no zero.
func quotient(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	divisor := op.Args[1]
	// A constant divisor other than zero needs no test.
	if word, ok := s.Const(divisor); !ok || s.Type(divisor).Zero(word) {
		y := s.Reg(divisor)
		bits := asm.Reg(target.X16)
		if y.Width() == asm.Width32 {
			bits = target.W16
		}
		// Shifting the sign out leaves zero for 0 and -0 alone.
		a.Emit(target.FMOV(bits, y), target.LSLI(bits, bits, 1), target.CBZLabel(bits, s.Trap()))
	}
	return binary(a, op, s, target.FDIV)
}

func binary(a *asm.Assembler, op ssa.Operation, s compile.Site, emit func(dst, src1, src2 asm.Reg) asm.Instruction) bool {
	x, y, dst := s.Reg(op.Args[0]), s.Reg(op.Args[1]), s.Reg(op.Results[0])
	a.Emit(emit(dst, x, y))
	return true
}

func unary(a *asm.Assembler, op ssa.Operation, s compile.Site, emit func(dst, src asm.Reg) asm.Instruction) bool {
	x, dst := s.Reg(op.Args[0]), s.Reg(op.Results[0])
	a.Emit(emit(dst, x))
	return true
}

// divide traps on a zero divisor, then emits the quotient, or for a remainder
// x - quotient*y.
func divide(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	x, y, dst := s.Reg(op.Args[0]), s.Reg(op.Args[1]), s.Reg(op.Results[0])
	a.Emit(target.CBZLabel(y, s.Trap()))
	div, rem := target.UDIV, false
	switch op.Op {
	case ssa.OpIntSDiv:
		div = target.SDIV
	case ssa.OpIntSRem:
		div, rem = target.SDIV, true
	case ssa.OpIntURem:
		rem = true
	}
	if !rem {
		a.Emit(div(dst, x, y))
		return true
	}
	q := target.W16
	if dst.Width() == asm.Width64 {
		q = target.X16
	}
	a.Emit(div(q, x, y))
	a.Emit(target.MSUB(dst, q, y, x))
	return true
}

func reinterpret(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	x, dst := s.Reg(op.Args[0]), s.Reg(op.Results[0])
	a.Emit(target.FMOV(dst, x))
	if x.Type() == asm.RegTypeFloat && x.Width() == asm.Width64 {
		canonical(a, dst)
	}
	return true
}

// negate flips the sign of an f32, or of an f64 whose positive NaN it first
// makes types.BoxedNaN, the NaN stack code negates.
func negate(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	x, dst := s.Reg(op.Args[0]), s.Reg(op.Results[0])
	if x.Width() != asm.Width64 {
		a.Emit(target.FNEG(dst, x))
		return true
	}
	a.Emit(target.FMOV(target.X16, x))
	canonical(a, target.X16)
	a.Emit(target.EORI(target.X16, target.X16, 1<<63), target.FMOV(dst, target.X16))
	return true
}

// demote narrows an f64 to an f32, the f32 of types.BoxedNaN for a positive
// NaN, whose payload FCVT would otherwise keep.
func demote(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	x, dst := s.Reg(op.Args[0]), s.Reg(op.Results[0])
	a.Emit(target.FCVT(dst, x), target.FMOV(target.X16, x))
	a.Emit(target.LDI(target.X17, uint64(types.BoxedNaN)-1)...)
	a.Emit(target.CMP(target.X16, target.X17), target.FMOV(target.W16, dst))
	// 0x7FC00000 is FCVT of BoxedNaN: the quiet f32 NaN, none of its payload.
	a.Emit(target.LDI(target.X17, 0x7FC00000)...)
	a.Emit(target.CSEL(target.W16, target.W17, target.W16, target.CondGT), target.FMOV(dst, target.W16))
	return true
}

func choose(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	yes, no, cond := s.Reg(op.Args[0]), s.Reg(op.Args[1]), s.Reg(op.Args[2])
	dst := s.Reg(op.Results[0])
	a.Emit(target.CMPI(cond, 0))
	if dst.Type() == asm.RegTypeFloat {
		a.Emit(target.FCSEL(dst, yes, no, target.CondNE))
	} else {
		a.Emit(target.CSEL(dst, yes, no, target.CondNE))
	}
	return true
}

// convention moves v to its register-convention slot i when into, or from it
// otherwise, by v's own type and width: FMOV for a float v, a width-narrowed
// move for a 32-bit v, a plain move otherwise. The slot register is always a
// full-width X0/X1; only v may be float or 32-bit.
func convention(a *asm.Assembler, v asm.Reg, i int, into bool) {
	reg := register(i)
	switch {
	case v.Type() == asm.RegTypeFloat:
		if into {
			a.Emit(target.FMOV(v, reg))
		} else {
			a.Emit(target.FMOV(reg, v))
		}
	case v.Width() == asm.Width32:
		if into {

			a.Emit(target.MOVW(v, reg))
		} else {
			a.Emit(target.MOV(asm.NewPReg(reg.ID(), asm.RegTypeInt, asm.Width32), v))
		}
	default:
		if into {
			a.Emit(target.MOV(v, reg))
		} else {
			a.Emit(target.MOV(reg, v))
		}
	}
}

// box returns the register holding v as a boxed word. An i64 outside the
// inline range exits through Box, which takes made, and resumes with its heap
// ref in X16.
func box(a *asm.Assembler, s compile.Site, v ssa.Value, made ...int) asm.Reg {
	src, k := s.Reg(v), s.Type(v).Kind()
	switch k {
	case types.KindRef:
		return src
	case types.KindF64:
		a.Emit(target.FMOV(target.X16, src))
		canonical(a, target.X16)
		return target.X16
	case types.KindI64:
		a.Emit(target.LDI(target.X16, 1<<(types.VBits-1))...)
		a.Emit(target.ADD(target.X17, src, target.X16), target.LSRI(target.X17, target.X17, types.VBits))
		exit, resume := s.Box(src, made...)
		a.Emit(
			target.CBNZLabel(target.X17, exit),
			target.ANDI(target.X16, src, types.VMask),
		)
		a.Emit(target.LDI(target.X17, types.Mark(k))...)
		a.Emit(target.ORR(target.X16, target.X16, target.X17))
		a.Bind(resume)
		return target.X16
	case types.KindF32:
		a.Emit(target.FMOV(target.W16, src))
	default:
		a.Emit(target.UXTW(target.X16, src))
	}
	a.Emit(target.LDI(target.X17, types.Mark(k))...)
	a.Emit(target.ORR(target.X16, target.X16, target.X17))
	return target.X16
}

// canonical replaces the f64 bits in reg with types.BoxedNaN when they are a
// positive NaN, as BoxF64 does after every stack-code f64 op: one signed compare
// against +Inf, whose successor is BoxedNaN. X17 is scratch.
func canonical(a *asm.Assembler, reg asm.Reg) {
	a.Emit(target.LDI(target.X17, uint64(types.BoxedNaN)-1)...)
	a.Emit(target.CMP(reg, target.X17), target.CSINC(reg, reg, target.X17, target.CondLE))
}

// expectRef branches to miss unless ref is tagged Ref, leaving its tag in X16.
func expectRef(a *asm.Assembler, ref asm.Reg, miss asm.Label) {
	a.Emit(target.LSRI(target.X16, ref, types.VBits))
	expect(a, types.Mark(types.KindRef)>>types.VBits, miss)
}

// register is the register-convention register at index i (0 or 1).
func register(i int) asm.PReg {
	if i == 1 {
		return target.X1
	}
	return target.X0
}

// expect branches to miss unless X16 holds word; X17 is scratch.
func expect(a *asm.Assembler, word uint64, miss asm.Label) {
	a.Emit(target.LDI(target.X17, word)...)
	a.Emit(target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBNE, miss))
}

// push records an activation and builds its frame, as a prologue does: the
// caller's spill base, stack pointer, and return address.
func push(a *asm.Assembler) {
	a.Emit(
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
func pop(a *asm.Assembler) {
	a.Emit(
		target.SUBI(target.X27, target.X27, uint16(jit.SizeofRecord)),
		asm.Instruction{Op: uint16(target.OpADDI), Dst: asm.Physical(target.SP), Src1: asm.Physical(target.SP), Src2: asm.Slots()},
		target.LDR(target.LR, target.SP, 8),
		target.ADDI(target.SP, target.SP, 16),
	)
}
