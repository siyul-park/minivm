// Package object lowers the operations on references, maps, walkers, and
// continuations, whose logic no target changes, to the rows a Target makes.
package object

import (
	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

// Target is the machine a Lowering emits through: the rows every architecture
// has, and the steps of the runtime's conventions whose rows differ. A method
// may use the target's scratch registers, so no value outlives a call in one.
// A dst may be x, never y.
type Target interface {
	compile.Driver

	// Label returns a new label, and Bind anchors one here.
	Label() asm.Label
	Bind(l asm.Label)
	// Temp returns a fresh register no SSA value names.
	Temp(typ asm.RegType, width asm.RegWidth) asm.VReg

	// Move copies the bits of src into dst, zero-extending those of a narrower
	// float, and Const loads word.
	Move(dst, src asm.VReg)
	Const(dst asm.VReg, word uint64)
	// Load and Store access p. A narrower load zero-extends.
	Load(dst asm.Reg, p Address)
	Store(p Address, src asm.Operand)
	// Locate is the address of p, which has no index.
	Locate(dst asm.Reg, p Address)

	// The operand y is a register or an immediate, which for And, Or, and Xor
	// is one run of set bits.
	Add(dst, x asm.Reg, y asm.Operand)
	Sub(dst, x asm.Reg, y asm.Operand)
	And(dst, x asm.Reg, y asm.Operand)
	Or(dst, x asm.Reg, y asm.Operand)
	Xor(dst, x asm.Reg, y asm.Operand)
	Shl(dst, x asm.Reg, y asm.Operand)
	Shr(dst, x asm.Reg, y asm.Operand)
	Mul(dst, x, y asm.Reg)
	// Mix is the exclusive or of the halves of the 128-bit product of x and y.
	Mix(dst, x, y asm.Reg)
	// SignExtend and ZeroExtend extend the low bits of x.
	SignExtend(dst, x asm.Reg, bits int)
	ZeroExtend(dst, x asm.Reg, bits int)
	// Truth sets dst to whether x is not zero.
	Truth(dst, x asm.Reg)

	// Jump branches to l: JumpIf when cond holds of integers x and y, JumpBits
	// when it, CondEQ or CondNE, holds of the bits of x in mask and zero, and
	// JumpNaN when the float x is a NaN.
	Jump(l asm.Label)
	JumpIf(cond ssa.Cond, x asm.Reg, y asm.Operand, l asm.Label)
	JumpBits(cond ssa.Cond, x asm.Reg, mask uint64, l asm.Label)
	JumpNaN(x asm.Reg, l asm.Label)

	// Context is the Context's field at offset, Frame slot n of the
	// activation, and Next the address of the next record.
	Context(offset uintptr) Address
	Frame(n int) Address
	Next() asm.Reg

	// Heap is the address of ref's heap slot.
	Heap(ref asm.Reg) asm.VReg
	// Expect branches to miss unless the heap slot at addr holds a value of
	// itab, and ExpectRef unless word is a reference.
	Expect(addr asm.Reg, itab uintptr, miss asm.Label)
	ExpectRef(word asm.Reg, miss asm.Label)
	// Sole branches to none when ref names no object, and to shared when its
	// reference count is not one.
	Sole(ref asm.VReg, none, shared asm.Label)
	// Retain and Drop count one reference more and less, as Heap.Retain and
	// Heap.Release do.
	Retain(ref asm.VReg)
	Drop(ref asm.VReg)
	// Boxed is v as a boxed word; see compile.Driver.Box for made. Tag sets the
	// tag of kind k in a payload.
	Boxed(v ssa.Value, made ...int) asm.VReg
	Tag(word asm.Reg, k types.Kind)
	// BorrowI64 loads the integer of a boxed i64, branching to miss when word is
	// a reference to another object than an I64 cell.
	BorrowI64(word, dst asm.Reg, miss asm.Label)
	// ExpectBytes branches to miss unless two strings are equal, and advances
	// ptr.
	ExpectBytes(size, ptr [2]asm.VReg, miss asm.Label)
	// Element loads the array element of kind elem at p.
	Element(p Address, elem types.Kind, dst asm.Reg)

	// Fits has the interpreter perform c, and reports false, when its frame is
	// out of reach. Pass stores its arguments to the callee frame, and Room
	// leaves for the interpreter unless the callee has room, and spends a unit
	// of the budget. Native is the callee's entry, and Transfer calls one, this
	// function's own for the zero register. Take moves register result i to v.
	Fits(c compile.Call) bool
	Pass(c compile.Call)
	Room(c compile.Call, safepoint, resume asm.Label)
	Native(c compile.Call) asm.VReg
	Transfer(c compile.Call, code asm.VReg)
	Take(v asm.Reg, i int)

	// Shift moves the frame base slots up, or down for a negative number.
	Shift(slots int)
	// Finish ends the activation: it spends the unit of a return and branches
	// to the epilogue.
	Finish()
	// Activate records the activation and builds its frame, as the prologue
	// does, and Unwind drops them and enters the caller by the pad its call
	// names.
	Activate()
	Unwind()
	// Reenter enters the frame of the next record by its Entry, to return past
	// c.
	Reenter(c compile.Call)
	// Mark emits a row without effect that names mark, and ReadMark reads the
	// one at code.
	Mark(mark uint32)
	ReadMark(dst, code asm.VReg)
	// ExpectPad branches to miss unless the call that returns to pc names a pad.
	ExpectPad(pc asm.VReg, miss asm.Label)
}

// Address is a memory operand: Offset bytes past Base, plus Index scaled by the
// size of the access when it is set. Size is that size in bytes, the width of
// the accessed register when zero.
type Address struct {
	Base, Index asm.Reg
	Offset      uintptr
	Size        int
}

// Lowering lowers the operations of one function.
type Lowering struct {
	Target
	fn     compile.Layout
	guards map[ssa.Value]ssa.Shape
	// unwind and completion are the blocks Epilogue emits once a suspension
	// branched to them (leaves, completes), zero until then, as label 0 is a
	// block's: the activation's epilogue without its return, leaving for its
	// caller's pad, and the image's completion at the body's root.
	unwind, completion asm.Label
}

// unit lowers one operation: the steps of it in order. One that cannot lower
// the operation as it stands calls Driver.Serve before it emits a row.
type unit func(*Lowering, ssa.Operation)

// units are the units by operation, and calls those of an OpCall by the form of
// its callee.
var (
	units = map[ssa.Op]unit{
		ssa.OpRefCmp:       (*Lowering).refCmp,
		ssa.OpRefToValue:   (*Lowering).refToValue,
		ssa.OpRefToPointer: (*Lowering).refToPointer,
		ssa.OpMapLen:       (*Lowering).mapLen,
		ssa.OpMapGet:       (*Lowering).mapGet,
		ssa.OpMapLookup:    (*Lowering).mapLookup,
		ssa.OpMapSet:       (*Lowering).mapSet,
		ssa.OpMapDelete:    (*Lowering).mapDelete,
		ssa.OpNext:         (*Lowering).next,
	}
	calls = map[ssa.Form]unit{
		ssa.FormResume:  (*Lowering).resume,
		ssa.FormSuspend: (*Lowering).suspend,
	}
)

// At is the memory offset bytes past base.
func At(base asm.Reg, offset uintptr) Address {
	return Address{Base: base, Offset: offset}
}

// New returns a Lowering of a function of shape fn through t. guards is the
// shape every OpGuardShape result admits, which t records.
func New(t Target, fn compile.Layout, guards map[ssa.Value]ssa.Shape) *Lowering {
	return &Lowering{Target: t, fn: fn, guards: guards}
}

// Lower emits op and reports true, unless it has no unit for it.
func (l *Lowering) Lower(op ssa.Operation) bool {
	u := units[op.Op]
	if op.Op == ssa.OpCall {
		u = calls[op.Shape.Form]
	}
	if u == nil {
		return false
	}
	u(l, op)
	return true
}

// Container is the data word of ref's heap slot.
func (l *Lowering) Container(ref asm.Reg) asm.VReg {
	return l.Data(l.Heap(ref))
}

// Data is the data word of the heap slot at addr.
func (l *Lowering) Data(addr asm.Reg) asm.VReg {
	return l.load(addr, jit.OffsetData)
}

// Elems moves header, the data word of an array of elem, to its slice header:
// the Elems embedded in *types.Array for KindRef, else itself.
func (l *Lowering) Elems(header asm.Reg, elem types.Kind) {
	if elem == types.KindRef {
		l.Add(header, header, asm.Imm(jit.OffsetArrayElems))
	}
}

// Text is the data pointer and the size of the String ref names, branching to
// miss when it names another object.
func (l *Lowering) Text(ref asm.Reg, miss asm.Label) (ptr, size asm.VReg) {
	addr := l.Heap(ref)
	l.Expect(addr, jit.Itab(types.String("")), miss)
	return l.view(addr)
}

// LoadI64 loads into dst the integer of the I64 cell ref names, branching to
// miss when it names another object.
func (l *Lowering) LoadI64(ref, dst asm.Reg, miss asm.Label) {
	addr := l.Heap(ref)
	l.Expect(addr, jit.Itab(types.I64(0)), miss)
	l.Load(dst, At(addr, jit.OffsetData))
	l.Load(dst, At(dst, 0))
}

// DropAt drops the reference at p.
func (l *Lowering) DropAt(p Address) {
	word := l.word()
	l.Load(word, p)
	l.Drop(word)
}

// Replace stores word at p and drops the reference it overwrote.
func (l *Lowering) Replace(p Address, word asm.Reg) {
	old := l.word()
	l.Load(old, p)
	l.Store(p, word)
	l.Drop(old)
}

// view is Text of the String in the heap slot at addr.
func (l *Lowering) view(addr asm.VReg) (ptr, size asm.VReg) {
	data := l.Data(addr)
	size = l.load(data, jit.OffsetStringLen)
	return l.load(data, 0), size
}

// load is the word at offset past base.
func (l *Lowering) load(base asm.Reg, offset uintptr) asm.VReg {
	v := l.word()
	l.Load(v, At(base, offset))
	return v
}

// literal is the constant w in a register.
func (l *Lowering) literal(w uint64) asm.VReg {
	v := l.word()
	l.Const(v, w)
	return v
}

// expect branches to miss unless x holds w.
func (l *Lowering) expect(x asm.Reg, w uint64, miss asm.Label) {
	l.JumpIf(ssa.CondNE, x, asm.Imm(int64(w)), miss)
}

// state loads the state of the continuation cont.
func (l *Lowering) state(cont asm.Reg) asm.VReg {
	return l.loadN(At(cont, l.fn.Continuation.State), 1)
}

// loadN is the size-byte value at p, zero-extended.
func (l *Lowering) loadN(p Address, size int) asm.VReg {
	v := l.word()
	p.Size = size
	l.Load(v, p)
	return v
}

// word is a fresh 64-bit register.
func (l *Lowering) word() asm.VReg {
	return l.Temp(asm.RegTypeInt, asm.Width64)
}

// setState writes state to the continuation cont.
func (l *Lowering) setState(cont asm.Reg, state uint8) {
	l.Store(Address{Base: cont, Offset: l.fn.Continuation.State, Size: 1}, asm.Imm(state))
}
