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
	m.sole(deopt)
	slot := m.heap(handle)
	m.bnitab(slot, m.layout.Itab, deopt)
	s.c, s.cursor = m.vreg(), m.vreg()
	m.resumable(s, slot, family, deopt)
	return s, true
}

// resumable loads the continuation at slot and its cursor, which deopts unless
// the continuation is fresh or suspended and the cursor of family.
func (m *Machine) resumable(s step, slot asm.VReg, family uint8, deopt asm.Label) {
	steps := m.Label()
	m.ldr(s.c, slot, jit.OffsetData)
	m.ldState(s.c)
	m.bcmpi(target.OpBEQ, target.X16, uint16(m.layout.Fresh), steps)
	m.bcmpi(target.OpBNE, target.X16, uint16(m.layout.Suspended), deopt)
	m.Bind(steps)
	m.ldr(s.cursor, s.c, m.layout.Cursor)
	m.cbz(s.cursor, deopt)
	m.Emit(target.LDRB(target.X16, s.cursor, int16(m.layout.Family)))
	m.bcmpi(target.OpBNE, target.X16, uint16(family), deopt)
}

// nextEntry delivers the next live entry of a map, at the kinds cursor.next
// delivers: an i8 key from its table byte, an i64 raw from its I64 cell. The
// Go step serves a walk that ended, or is at its end, or is of another
// generation (map.clear), or was moved by a rehash since its last step (its
// epoch has a next one), or is over a map of other kinds. The position and the
// started and done flags are written back, never a pointer.
func (m *Machine) nextEntry(op ssa.Operation, s step) {
	table := m.walking(s, op.Shape)
	p, entry := m.scan(s.cursor, table, s.exit)
	m.entryValues(op, s, entry)
	m.walked(s.cursor, p)
}

// walking is the table of the map s walks, once the walk can go on natively:
// not ended, of the same generation and epoch, and of the shape's kinds.
func (m *Machine) walking(s step, shape ssa.Shape) asm.VReg {
	cur, it, table := s.cursor, m.layout.Iterator, m.vreg()
	m.Emit(
		target.LDRB(target.X16, cur, int16(it+jit.OffsetIteratorStarted)), target.LDRB(target.X17, cur, int16(it+jit.OffsetIteratorDone)),
		target.AND(target.X16, target.X16, target.X17),
	)
	m.cbnz(target.X16, s.exit)
	m.ldr(table, cur, it+jit.OffsetIteratorMap)
	m.ldr(target.X16, cur, it+jit.OffsetIteratorGen)
	m.ldr(target.X17, table, jit.OffsetMapGen)
	m.bcmp(target.OpBNE, target.X16, target.X17, s.exit)
	m.ldr(target.X16, cur, it+jit.OffsetIteratorEpoch)
	m.ldr(target.X16, target.X16, jit.OffsetEpochNext)
	m.cbnz(target.X16, s.exit)
	m.ldr(target.X16, table, jit.OffsetMapTyp)
	m.Emit(target.LDRH(target.X16, target.X16, int16(jit.OffsetMapTypeKinds)))
	m.bnei(uint64(shape.Key)|uint64(shape.Elem)<<8, s.exit)
	return table
}

// entryValues loads the key and value of the entry at entry into op's results.
func (m *Machine) entryValues(op ssa.Operation, s step, entry asm.VReg) {
	for j, k := range s.kinds {
		dst, at := m.Reg(op.Results[1+j]), uintptr(8*j)
		switch {
		case k == types.KindI64:
			word := m.vreg()
			m.ldr(word, entry, at)
			m.borrowI64(word, dst, s.exit)
		case k == types.KindI8 && j == 0:
			// A table holds an i8 key as its byte, a Boxed value its lane.
			m.Emit(target.LDRSB(dst, entry, int16(at)))
		default:
			m.ldr(dst, entry, at)
		}
	}
}

// walked writes the position p back to the cursor cur, started and not done.
func (m *Machine) walked(cur, p asm.VReg) {
	it := m.layout.Iterator
	m.str(p, cur, it+jit.OffsetIteratorPos)
	m.ldi(target.X16, 1)
	m.Emit(target.STRB(target.X16, cur, int16(it+jit.OffsetIteratorStarted)), target.STRB(target.XZR, cur, int16(it+jit.OffsetIteratorDone)))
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
	a := m.walkedArray(op.Shape, s)
	p, dst := m.vreg(), m.Reg(op.Results[len(op.Results)-1])
	m.position(p, s, a.ln)
	m.get(address{base: a.ptr, index: p}, a.elem, dst)
	if len(s.kinds) == 2 {
		m.Emit(target.UXTW(m.Reg(op.Results[1]), p))
	}
	m.advancePos(p, s)
}

// walkedArray is the array s walks, which must be of shape's representation.
func (m *Machine) walkedArray(shape ssa.Shape, s step) array {
	held := m.vreg()
	m.ldr(held, s.cursor, m.layout.Container)
	slot := m.heap(held)
	m.bnitab(slot, itab(shape), s.exit)
	return m.span(m.data(slot), shape.Elem)
}

// position loads the walker's position into p, which the Go step serves when it
// is at ln.
func (m *Machine) position(p asm.VReg, s step, ln asm.VReg) {
	m.ldr(p, s.cursor, m.layout.Pos)
	m.bcmp(target.OpBGE, p, ln, s.exit)
}

// advancePos writes the position past p back to the cursor.
func (m *Machine) advancePos(p asm.VReg, s step) {
	m.add(p, p, 1)
	m.str(p, s.cursor, m.layout.Pos)
}

// stepped ends a step native code took: the walker is suspended, and the
// references it delivered are the results' own.
func (m *Machine) stepped(op ssa.Operation, s step) {
	m.setState(s.c, m.layout.Suspended)
	for j, k := range s.kinds {
		if k == types.KindRef {
			m.retain(m.Reg(op.Results[1+j]))
		}
	}
	m.Const(m.Reg(op.Results[0]), 1)
	m.Bind(s.resume)
}
