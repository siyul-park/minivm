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

// Branch transfers control to labels: TermBrIf takes labels[0] on nonzero,
// TermBrTable takes labels[i] for index i and the last label out of range. An
// edge to next falls through; a TermBrIf whose nonzero edge is next
// branches on the inverted condition instead. A fused compare's condition
// is read from the flags.
func (m *Machine) Branch(t ssa.Terminator, labels []asm.Label, next asm.Label) {
	switch t.Term {
	case ssa.TermJump:
	case ssa.TermBrIf:
		yes, no, invert := labels[0], labels[1], labels[0] == next
		if invert {
			yes, no = no, yes
		}
		switch {
		case t.Args[0] == m.flag && invert:
			m.Emit(target.BCondLabel(jumps[m.cond^1], yes))
		case t.Args[0] == m.flag:
			m.Emit(target.BCondLabel(jumps[m.cond], yes))
		case invert:
			m.Emit(target.CBZLabel(m.Reg(t.Args[0]), yes))
		default:
			m.Emit(target.CBNZLabel(m.Reg(t.Args[0]), yes))
		}
		labels = []asm.Label{no}
	case ssa.TermBrTable:
		m.switchOn(m.Reg(t.Args[0]), labels[:len(labels)-1])
	}
	if last := labels[len(labels)-1]; last != next {
		m.Emit(target.BLabel(last))
	}
}

// Return boxes the results into the interpreter's return slots: register
// results of a TermReturn go raw. A TermReturn then drops the frame, matching
// threaded RETURN; every result is boxed before that. A raw i64 reaches a slot
// already boxed by compile's box pass, so only a narrow scalar boxes here, and
// that never exits.
func (m *Machine) Return(t ssa.Terminator) {
	registers := t.Term == ssa.TermReturn && len(m.fn.Registers) > 0
	words := make([]asm.Reg, len(t.Args))
	for i, v := range t.Args {
		words[i] = m.Reg(v)
		if m.Type(v) != ssa.TypeRef && (!registers || m.fn.Registers[i] == types.KindRef) {
			word := m.vreg()
			m.Emit(target.MOV(word, m.box(v)))
			words[i] = word
		}
	}
	base := len(m.fn.Kinds)
	if t.Term == ssa.TermReturn {
		base = 0
		m.drop()
	}
	for i, word := range words {
		if registers {
			m.give(i, word)
		} else {
			m.Emit(target.STR(word, target.X25, int16((base+i)*8)))
		}
	}
	if registers {
		for i := range words {
			m.Emit(target.USE(register(i)))
		}
	}
	m.Emit(target.SUBI(target.X24, target.X24, 1), target.BLabel(m.end))
}

// Budget counts units off X24, the pinned budget, and branches to safepoint
// when it is spent.
func (m *Machine) Budget(safepoint asm.Label, units int64) {
	if units < 1<<12 {
		m.Emit(target.SUBSI(target.X24, target.X24, uint16(units)))
	} else {
		m.Emit(target.LDI(target.X16, uint64(units))...)
		m.Emit(target.SUBS(target.X24, target.X24, target.X16))
	}
	m.Emit(target.BCondLabel(target.OpBLE, safepoint))
}

// switchOn branches to labels[i] when index is i.
func (m *Machine) switchOn(index asm.VReg, labels []asm.Label) {
	scratch := scratch(index.Width())
	for i, label := range labels {
		if i <= imm12 {
			m.Emit(target.CMPI(index, uint16(i)))
		} else {
			m.Emit(target.LDI(scratch, uint64(i))...)
			m.Emit(target.CMP(index, scratch))
		}
		m.Emit(target.BCondLabel(target.OpBEQ, label))
	}
}

// drop releases every slot of the frame that may hold a reference and clears
// it. A borrowed parameter is the caller's to release, but the frame Go enters
// owns it, whose record is the first.
func (m *Machine) drop() {
	if slices.Contains(m.fn.Borrows, true) {
		skip := m.Label()
		m.Emit(
			target.ADDI(target.X16, Ctx, uint16(jit.OffsetRecords+jit.SizeofRecord)),
			target.CMP(target.X27, target.X16),
			target.BCondLabel(target.OpBNE, skip),
		)
		for i, borrowed := range m.fn.Borrows {
			if borrowed {
				m.releaseAt(target.X25, i*8)
			}
		}
		m.Bind(skip)
	}
	for i, k := range m.fn.Kinds {
		switch k.Repr() {
		case types.KindI32, types.KindF32, types.KindF64:
			continue
		}
		if i >= len(m.fn.Borrows) || !m.fn.Borrows[i] {
			m.releaseAt(target.X25, i*8)
		}
		m.Emit(target.STR(target.XZR, target.X25, int16(i*8)))
	}
}
