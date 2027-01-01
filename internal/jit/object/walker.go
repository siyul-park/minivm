package object

import (
	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

// step is a step of a walker: its continuation cont, its cursor, the kinds of
// the values it delivers, and the exit for a step the Go step serves, which
// leaves with nothing written and resumes at resume.
type step struct {
	cont, cursor asm.VReg
	kinds        []types.Kind
	exit, resume asm.Label
}

// next steps a built-in map or array walker in place, as cursor.next steps it
// when the walk goes on. The shape's kinds are the tag's, which the translator
// checked.
func (l *Lowering) next(op ssa.Operation) {
	values := op.Results[1:]
	switch shape := op.Shape; shape.Form {
	case ssa.FormMap:
		if s, ok := l.walker(op, l.fn.Continuation.Map, []types.Kind{shape.Key, shape.Elem}[:len(values)]); ok {
			l.nextEntry(op, s)
			l.stepped(op, s)
		}
	case ssa.FormArray:
		if s, ok := l.walker(op, l.fn.Continuation.Array, []types.Kind{types.KindI32, shape.Elem}[2-len(values):]); ok {
			l.nextElement(op, s)
			l.stepped(op, s)
		}
	default:
		l.Serve()
	}
}

// walker deopts unless the operand is the only reference to a continuation of
// the module's walker layout, fresh or suspended, with a cursor of family.
func (l *Lowering) walker(op ssa.Operation, family uint8, kinds []types.Kind) (step, bool) {
	layout := l.fn.Continuation
	for i, k := range kinds {
		if layout.Itab == 0 || k == types.KindAny || l.Type(op.Results[1+i]) != ssa.TypeOf(k) {
			l.Serve()
			return step{}, false
		}
	}
	handle, deopt, live := l.Reg(op.Args[0]), l.Deopt(jit.ClassDeopt), l.Label()
	s := step{kinds: kinds}
	s.exit, s.resume = l.Bridge()
	l.Sole(handle, deopt, deopt)
	slot := l.Heap(handle)
	l.Expect(slot, layout.Itab, deopt)
	s.cont = l.Data(slot)
	state := l.state(s.cont)
	l.JumpIf(ssa.CondEQ, state, asm.Imm(layout.Fresh), live)
	l.JumpIf(ssa.CondNE, state, asm.Imm(layout.Suspended), deopt)
	l.Bind(live)
	s.cursor = l.load(s.cont, layout.Cursor)
	l.JumpIf(ssa.CondEQ, s.cursor, asm.Imm(0), deopt)
	l.JumpIf(ssa.CondNE, l.loadN(At(s.cursor, layout.Family), 1), asm.Imm(family), deopt)
	return s, true
}

// nextEntry delivers the next live entry of a map, at the kinds cursor.next
// delivers: an i8 key from its table byte, an i64 raw from its I64 cell. The
// Go step serves a walk that ended, or is at its end, or is of another
// generation (map.clear), or was moved by a rehash since its last step (its
// epoch has a next one), or is over a map of other kinds. The position and the
// started and done flags are written back, never a pointer.
func (l *Lowering) nextEntry(op ssa.Operation, s step) {
	it := l.fn.Continuation.Iterator
	table := l.walking(s, op.Shape)
	p, entry := l.scan(s.cursor, table, s.exit)
	for j, k := range s.kinds {
		dst, at := l.Reg(op.Results[1+j]), At(entry, uintptr(8*j))
		switch {
		case k == types.KindI64:
			word := l.word()
			l.Load(word, at)
			l.BorrowI64(word, dst, s.exit)
		case k == types.KindI8 && j == 0:
			// A table holds an i8 key as its byte, a Boxed value its lane.
			l.Element(at, k, dst)
		default:
			l.Load(dst, at)
		}
	}
	l.Store(At(s.cursor, it+jit.OffsetIteratorPos), p)
	l.Store(Address{Base: s.cursor, Offset: it + jit.OffsetIteratorStarted, Size: 1}, asm.Imm(1))
	l.Store(Address{Base: s.cursor, Offset: it + jit.OffsetIteratorDone, Size: 1}, asm.Imm(0))
}

// walking is the table of the map s walks, once the walk can go on natively:
// not ended, of the same generation and epoch, and of the shape's kinds.
func (l *Lowering) walking(s step, shape ssa.Shape) asm.VReg {
	cur, it := s.cursor, l.fn.Continuation.Iterator
	ended := l.loadN(At(cur, it+jit.OffsetIteratorStarted), 1)
	l.And(ended, ended, l.loadN(At(cur, it+jit.OffsetIteratorDone), 1))
	l.JumpIf(ssa.CondNE, ended, asm.Imm(0), s.exit)
	table := l.load(cur, it+jit.OffsetIteratorMap)
	l.JumpIf(ssa.CondNE, l.load(cur, it+jit.OffsetIteratorGen), l.load(table, jit.OffsetMapGen), s.exit)
	moved := l.load(l.load(cur, it+jit.OffsetIteratorEpoch), jit.OffsetEpochNext)
	l.JumpIf(ssa.CondNE, moved, asm.Imm(0), s.exit)
	l.expectKinds(l.load(table, jit.OffsetMapTyp), shape, s.exit)
	return table
}

// scan walks the insertion order of table from cur's position to a live entry,
// and returns the position past it and its slot: order[p] is live while its
// slot is full and points back at p.
func (l *Lowering) scan(cur, table asm.VReg, end asm.Label) (p, entry asm.VReg) {
	p, used := l.load(cur, l.fn.Continuation.Iterator+jit.OffsetIteratorPos), l.load(table, jit.OffsetMapUsed)
	order, ctrl, pos := l.load(table, jit.OffsetMapOrder), l.load(table, jit.OffsetMapCtrl), l.load(table, jit.OffsetMapPos)
	loop := l.Label()
	l.Sub(p, p, asm.Imm(1))
	l.Bind(loop)
	l.Add(p, p, asm.Imm(1))
	l.JumpIf(ssa.CondSGE, p, used, end)
	index := l.loadN(Address{Base: order, Index: p}, 4)
	l.JumpBits(ssa.CondEQ, l.loadN(Address{Base: ctrl, Index: index}, 1), jit.SlotFull, loop)
	l.JumpIf(ssa.CondNE, l.loadN(Address{Base: pos, Index: index}, 4), p, loop)
	entry = l.word()
	l.slot(entry, l.load(table, jit.OffsetMapSlots), index)
	l.Add(p, p, asm.Imm(1))
	return p, entry
}

// nextElement delivers the element at the walker's position, after the position
// itself as its index for a pair, and advances the position. The Go step serves
// an array of another representation than the shape's, a HostArray included,
// and a position at the length read at this step, so an append or a removal
// during the walk is seen as Interpreter.arrayGet sees it.
func (l *Lowering) nextElement(op ssa.Operation, s step) {
	layout, elem := l.fn.Continuation, op.Shape.Elem
	slot := l.Heap(l.load(s.cursor, layout.Container))
	l.Expect(slot, compile.Itab(op.Shape), s.exit)
	header := l.Data(slot)
	l.Elems(header, elem)
	p, dst := l.load(s.cursor, layout.Pos), l.Reg(op.Results[len(op.Results)-1])
	l.JumpIf(ssa.CondSGE, p, l.load(header, jit.OffsetSliceLen), s.exit)
	l.Element(Address{Base: l.load(header, 0), Index: p}, elem, dst)
	if len(s.kinds) == 2 {
		l.ZeroExtend(l.Reg(op.Results[1]), p, 32)
	}
	l.Add(p, p, asm.Imm(1))
	l.Store(At(s.cursor, layout.Pos), p)
}

// stepped ends a step native code took: the walker is suspended, and the
// references it delivered are the results' own.
func (l *Lowering) stepped(op ssa.Operation, s step) {
	l.setState(s.cont, l.fn.Continuation.Suspended)
	for j, k := range s.kinds {
		if k == types.KindRef {
			l.Retain(l.Reg(op.Results[1+j]))
		}
	}
	l.Const(l.Reg(op.Results[0]), 1)
	l.Bind(s.resume)
}
