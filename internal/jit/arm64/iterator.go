package arm64

import (
	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

// step is a step of a walker: the continuation c of handle, its cursor, the
// kinds of the values it delivers, and the exits. deopt is for a handle that
// holds no walker of the shape's family, exit for a step the Go step serves;
// both leave with nothing written.
type step struct {
	c, cursor    asm.VReg
	kinds        []types.Kind
	exit, resume asm.Label
}

// next steps a built-in map or array walker in place, as cursor.next steps it
// when the walk goes on. The shape's kinds are the tag's, which the translator
// checked.
func (m *Machine) next(op ssa.Operation) {
	values := op.Results[1:]
	switch shape := op.Shape; shape.Form {
	case ssa.FormMap:
		if s, ok := m.walker(op, m.layout.Map, []types.Kind{shape.Key, shape.Elem}[:len(values)]); ok {
			m.nextEntry(op, s)
			m.stepped(op, s)
		}
	case ssa.FormArray:
		if s, ok := m.walker(op, m.layout.Array, []types.Kind{types.KindI32, shape.Elem}[2-len(values):]); ok {
			m.nextElement(op, s)
			m.stepped(op, s)
		}
	default:
		m.Serve()
	}
}

// walker deopts unless the operand is the only reference to a continuation of
// the module's walker layout, fresh or suspended, with a cursor of family.
func (m *Machine) walker(op ssa.Operation, family uint8, kinds []types.Kind) (step, bool) {
	for i, k := range kinds {
		if m.layout.Itab == 0 || k == types.KindAny || m.Type(op.Results[1+i]) != ssa.TypeOf(k) {
			m.Serve()
			return step{}, false
		}
	}
	handle, deopt := m.Reg(op.Args[0]), m.Deopt(jit.ClassDeopt)
	s := step{kinds: kinds}
	s.exit, s.resume = m.Bridge()
	m.count(handle, deopt)
	m.Emit(target.CMPI(target.X17, 1), target.BCondLabel(target.OpBNE, deopt))
	slot := m.heap(handle)
	m.Emit(target.LDR(target.X16, slot, 0))
	m.expect(uint64(m.layout.Itab), deopt)
	s.c, s.cursor = m.vreg(), m.vreg()
	steps := m.Label()
	m.Emit(
		target.LDR(s.c, slot, int16(jit.OffsetData)),
		target.LDRB(target.X16, s.c, int16(m.layout.State)),
		target.CMPI(target.X16, uint16(m.layout.Fresh)), target.BCondLabel(target.OpBEQ, steps),
		target.CMPI(target.X16, uint16(m.layout.Suspended)), target.BCondLabel(target.OpBNE, deopt),
	)
	m.Bind(steps)
	m.Emit(
		target.LDR(s.cursor, s.c, int16(m.layout.Cursor)), target.CBZLabel(s.cursor, deopt),
		target.LDRB(target.X16, s.cursor, int16(m.layout.Family)), target.CMPI(target.X16, uint16(family)), target.BCondLabel(target.OpBNE, deopt),
	)
	return s, true
}

// nextEntry delivers the next live entry of a map, at the kinds cursor.next
// delivers: an i8 key from its table byte, an i64 raw from its I64 cell. The
// Go step serves a walk that ended, or is at its end, or is of another
// generation (map.clear), or was moved by a rehash since its last step (its
// epoch has a next one), or is over a map of other kinds. The position and the
// started and done flags are written back, never a pointer.
func (m *Machine) nextEntry(op ssa.Operation, s step) {
	cur, it, table := s.cursor, int16(m.layout.Iterator), m.vreg()
	m.Emit(
		target.LDRB(target.X16, cur, it+int16(jit.OffsetIteratorStarted)), target.LDRB(target.X17, cur, it+int16(jit.OffsetIteratorDone)),
		target.AND(target.X16, target.X16, target.X17), target.CBNZLabel(target.X16, s.exit),
		target.LDR(table, cur, it+int16(jit.OffsetIteratorMap)),
		target.LDR(target.X16, cur, it+int16(jit.OffsetIteratorGen)), target.LDR(target.X17, table, int16(jit.OffsetMapGen)),
		target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBNE, s.exit),
		target.LDR(target.X16, cur, it+int16(jit.OffsetIteratorEpoch)), target.LDR(target.X16, target.X16, int16(jit.OffsetEpochNext)),
		target.CBNZLabel(target.X16, s.exit),
		target.LDR(target.X16, table, int16(jit.OffsetMapTyp)), target.LDRH(target.X16, target.X16, int16(jit.OffsetMapTypeKinds)),
	)
	m.expect(uint64(op.Shape.Key)|uint64(op.Shape.Elem)<<8, s.exit)
	p, entry := m.scan(cur, table, s.exit)
	for j, k := range s.kinds {
		dst, at := m.Reg(op.Results[1+j]), int16(8*j)
		switch {
		case k == types.KindI64:
			word := m.vreg()
			m.Emit(target.LDR(word, entry, at))
			m.i64(word, dst, s.exit)
		case k == types.KindI8 && j == 0:
			// A table holds an i8 key as its byte, a Boxed value its lane.
			m.Emit(target.LDRSB(dst, entry, at))
		default:
			m.Emit(target.LDR(dst, entry, at))
		}
	}
	m.Emit(target.STR(p, cur, it+int16(jit.OffsetIteratorPos)))
	m.Emit(target.LDI(target.X16, 1)...)
	m.Emit(target.STRB(target.X16, cur, it+int16(jit.OffsetIteratorStarted)), target.STRB(target.XZR, cur, it+int16(jit.OffsetIteratorDone)))
}

// scan walks the insertion order of table from cur's position to a live entry,
// and returns the position past it and its slot: order[p] is live while its
// slot is full and points back at p.
func (m *Machine) scan(cur, table asm.VReg, end asm.Label) (p, entry asm.VReg) {
	it := int16(m.layout.Iterator)
	p, used, order, ctrl, pos := m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg()
	loop := m.Label()
	m.Emit(
		target.LDR(p, cur, it+int16(jit.OffsetIteratorPos)), target.LDR(used, table, int16(jit.OffsetMapUsed)),
		target.LDR(order, table, int16(jit.OffsetMapOrder)), target.LDR(ctrl, table, int16(jit.OffsetMapCtrl)),
		target.LDR(pos, table, int16(jit.OffsetMapPos)),
		target.SUBI(p, p, 1),
	)
	m.Bind(loop)
	m.Emit(
		target.ADDI(p, p, 1),
		target.CMP(p, used), target.BCondLabel(target.OpBGE, end),
		target.LDRR(target.W16, order, p), target.LDRBR(target.X17, ctrl, target.X16),
		target.TSTI(target.X17, jit.SlotFull), target.BCondLabel(target.OpBEQ, loop),
		target.LDRR(target.W17, pos, target.X16), target.CMP(target.X17, p), target.BCondLabel(target.OpBNE, loop),
	)
	entry = m.vreg()
	m.Emit(
		target.LDR(entry, table, int16(jit.OffsetMapSlots)), target.LSLI(target.X16, target.X16, 4), target.ADD(entry, entry, target.X16),
		target.ADDI(p, p, 1),
	)
	return p, entry
}

// nextElement delivers the element at the walker's position, after the position
// itself as its index for a pair, and advances the position. The Go step serves
// an array of another representation than the shape's, a HostArray included,
// and a position at the length read at this step, so an append or a removal
// during the walk is seen as Interpreter.arrayGet sees it.
func (m *Machine) nextElement(op ssa.Operation, s step) {
	held := m.vreg()
	m.Emit(target.LDR(held, s.cursor, int16(m.layout.Container)))
	array := m.heap(held)
	m.Emit(target.LDR(target.X16, array, 0))
	m.expect(uint64(itab(op.Shape)), s.exit)
	header := m.vreg()
	m.Emit(target.LDR(header, array, int16(jit.OffsetData)))
	a := m.span(header, op.Shape.Elem)
	p, dst := m.vreg(), m.Reg(op.Results[len(op.Results)-1])
	m.Emit(target.LDR(p, s.cursor, int16(m.layout.Pos)), target.CMP(p, a.ln), target.BCondLabel(target.OpBGE, s.exit))
	m.get(address{base: a.ptr, index: p}, a.elem, dst)
	if len(s.kinds) == 2 {
		m.Emit(target.UXTW(m.Reg(op.Results[1]), p))
	}
	m.Emit(target.ADDI(p, p, 1), target.STR(p, s.cursor, int16(m.layout.Pos)))
}

// stepped ends a step native code took: the walker is suspended, and the
// references it delivered are the results' own.
func (m *Machine) stepped(op ssa.Operation, s step) {
	m.Emit(target.LDI(target.X16, uint64(m.layout.Suspended))...)
	m.Emit(target.STRB(target.X16, s.c, int16(m.layout.State)))
	for j, k := range s.kinds {
		if k == types.KindRef {
			m.retain(m.Reg(op.Results[1+j]))
		}
	}
	m.Const(m.Reg(op.Results[0]), 1)
	m.Bind(s.resume)
}
