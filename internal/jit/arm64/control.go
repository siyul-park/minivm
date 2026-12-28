package arm64

import (
	"slices"

	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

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

func (m *Machine) Branch(t ssa.Terminator, labels []asm.Label, next asm.Label) {
	switch t.Term {
	case ssa.TermJump:
	case ssa.TermBrIf:
		labels = []asm.Label{m.brIf(t.Args[0], labels[0], labels[1], next)}
	case ssa.TermBrTable:
		m.switchOn(m.Reg(t.Args[0]), labels[:len(labels)-1])
	}
	if last := labels[len(labels)-1]; last != next {
		m.b(last)
	}
}

// Return boxes the results into the interpreter's return slots: register
// results of a TermReturn go raw. A TermReturn then drops the frame, matching
// stack-code RETURN; every result is boxed before that. A raw i64 reaches a slot
// already boxed by compile's box pass, so only a narrow scalar boxes here, and
// that never exits.
func (m *Machine) Return(t ssa.Terminator) {
	registers := t.Term == ssa.TermReturn && len(m.fn.Registers) > 0
	words := m.words(t.Args, registers)
	base := len(m.fn.Kinds)
	if t.Term == ssa.TermReturn {
		base = 0
		m.sweep()
	}
	if registers {
		m.giveAll(words)
	} else {
		m.storeAll(words, base)
	}
	m.toEnd()
}

// Budget counts units off X24, the pinned budget, and branches to safepoint
// when it is spent.
func (m *Machine) Budget(safepoint asm.Label, units int64) {
	if units < 1<<12 {
		m.Emit(target.SUBSI(target.X24, target.X24, uint16(units)))
	} else {
		m.ldi(target.X16, uint64(units))
		m.Emit(target.SUBS(target.X24, target.X24, target.X16))
	}
	m.Emit(target.BCondLabel(target.OpBLE, safepoint))
}

// brIf branches to yes on a nonzero v, or to no on a zero one when yes is next,
// and returns the label of the other edge.
func (m *Machine) brIf(v ssa.Value, yes, no, next asm.Label) asm.Label {
	invert := yes == next
	if invert {
		yes, no = no, yes
	}
	switch {
	case v == m.flag && invert:
		m.bc(jumps[m.cond^1], yes)
	case v == m.flag:
		m.bc(jumps[m.cond], yes)
	case invert:
		m.cbz(m.Reg(v), yes)
	default:
		m.cbnz(m.Reg(v), yes)
	}
	return no
}

// words boxes each of vs that leaves as a word, and returns the registers.
func (m *Machine) words(vs []ssa.Value, registers bool) []asm.Reg {
	words := make([]asm.Reg, len(vs))
	for i, v := range vs {
		words[i] = m.Reg(v)
		if m.Type(v) != ssa.TypeRef && (!registers || m.fn.Registers[i] == types.KindRef) {
			words[i] = m.dup(m.box(v))
		}
	}
	return words
}

// giveAll moves words to the result registers, which stay live to the end.
func (m *Machine) giveAll(words []asm.Reg) {
	for i, word := range words {
		m.give(i, word)
	}
	for i := range words {
		m.use(register(i))
	}
}

// storeAll stores words to the slots at base.
func (m *Machine) storeAll(words []asm.Reg, base int) {
	for i, word := range words {
		m.str(word, target.X25, uintptr((base+i)*8))
	}
}

// toEnd spends the budget unit of a return and branches to the epilogue: the
// last step of what Interpreter.retire does, after sweep and the stores.
func (m *Machine) toEnd() {
	m.Emit(target.SUBI(target.X24, target.X24, 1))
	m.b(m.end)
}

// sweep releases every slot of the frame that may hold a reference and clears
// it, as Interpreter.retire sweeps. A borrowed parameter is the caller's to
// release, but the frame Go enters owns it, whose record is the first.
func (m *Machine) sweep() {
	m.releaseBorrows()
	for i, k := range m.fn.Kinds {
		switch k.Repr() {
		case types.KindI32, types.KindF32, types.KindF64:
			continue
		}
		if i >= len(m.fn.Borrows) || !m.fn.Borrows[i] {
			m.releaseAt(target.X25, uintptr(i*8))
		}
		m.str(target.XZR, target.X25, uintptr(i*8))
	}
}

// releaseBorrows releases the borrowed parameters in the frame Go entered.
func (m *Machine) releaseBorrows() {
	if !slices.Contains(m.fn.Borrows, true) {
		return
	}
	skip := m.Label()
	m.Emit(target.ADDI(target.X16, Ctx, uint16(jit.OffsetRecords+jit.SizeofRecord)))
	m.bcmp(target.OpBNE, target.X27, target.X16, skip)
	for i, borrowed := range m.fn.Borrows {
		if borrowed {
			m.releaseAt(target.X25, uintptr(i*8))
		}
	}
	m.Bind(skip)
}

// switchOn branches to labels[i] when index is i.
func (m *Machine) switchOn(index asm.VReg, labels []asm.Label) {
	scratch := scratch(index.Width())
	for i, label := range labels {
		if i <= imm12 {
			m.Emit(target.CMPI(index, uint16(i)))
		} else {
			m.ldi(scratch, uint64(i))
			m.Emit(target.CMP(index, scratch))
		}
		m.Emit(target.BCondLabel(target.OpBEQ, label))
	}
}
