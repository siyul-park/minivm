package compile

import (
	"errors"
	"fmt"
	"slices"
	"unsafe"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/types"
)

// Resume is a RESUME of the continuation whose handle Target is, over the
// values Args. One native code runs has a Callee, the plain function the
// continuation's body is.
type Resume struct {
	Call
	// Tags are the tags the prompt delivers, bit t for the module's tag t
	// (ssa.Operation.Const), and Takes those its clauses take
	// (transform.Takes).
	Tags, Takes uint64
	// Clauses are the values a suspension with each delivered tag, in bit
	// order, hands back in the callee frame's slots. Selector is the index of
	// the clause the callee suspended to, len(Clauses) when it returned; a
	// value of a path not taken is zero, except past Join, where every value
	// reads its slot.
	Clauses  []Clause
	Selector ssa.Value
}

// Clause is the values a suspension with the tag of bit Bit
// (transform.Deliverable) hands over: the tag's params, then the handle.
type Clause struct {
	Bit    int
	Values []ssa.Value
}

// Call is a call site. A call the interpreter runs has no more than Args,
// Results, Base, End, Stub and Join.
type Call struct {
	// Callee is the callee's function address, its Context.Natives index.
	Callee int
	// Target is the reference called: a function, a closure, or the handle of
	// a continuation. The call releases it once the callee returned when it is
	// Owned; a borrowed one lives in the constant pool or a caller's slot.
	Target ssa.Value
	Owned  bool
	Args   []ssa.Value
	// Lent are the arguments passed without a reference of their own.
	Lent    []int
	Results []ssa.Value
	// Base is the callee's frame base in slots from this activation's, and End
	// where its frame ends, which must fit below Context.Top.
	Base, End int
	// Arguments and Registers are the callee's register-convention parameters
	// and results (see convention): an argument travels in its register on top
	// of its slot store.
	Arguments, Registers []types.Kind
	// Stub has the interpreter run the call, and resumes at Join: past the
	// moves of register results, which it loads itself, or before the reads of
	// slot results.
	Stub, Join asm.Label
	// Return is bound right after the branch to the callee, so the callee's
	// return address names the caller's state there; Live are the registers of
	// that state.
	Return asm.Label
	Live   []asm.VReg
	// Point is the call's Point when a native suspension may unwind through
	// it: a marker after the branch names its Pad. Nil otherwise.
	Point *Point
}

// Machine emits target rows. It lowers many functions in turn (a Queue worker
// reuses one): Prologue begins each and resets what the Machine kept of the one
// before.
type Machine interface {
	// Arch returns the target assembler architecture.
	Arch() asm.Arch
	// Reserve returns registers reserved from allocation.
	Reserve() []asm.PReg
	// Prologue begins a function of shape l, whose rows go to a and which s
	// answers for. It moves each l.Arguments entry's incoming value into args,
	// one register of its class per entry.
	Prologue(a *asm.Assembler, s Driver, l Layout, args []asm.VReg)
	// Lower emits op, or has Driver.Serve the interpreter perform it.
	Lower(op ssa.Operation)
	// Branch transfers control to labels, one per edge of t. next is the
	// label bound right after the branch: an edge to it falls through.
	Branch(t ssa.Terminator, labels []asm.Label, next asm.Label)
	// Return ends the function with a TermReturn or TermComplete t.
	Return(t ssa.Terminator)
	// Budget spends units work units of one loop iteration and branches to
	// safepoint when the budget is spent.
	Budget(safepoint asm.Label, units int64)
	// Exit stores words, at most jit.Staged, to Context.Results in order,
	// and leaves native code through exit id of kind k; uses must stay live
	// up to it. Control continues after Exit when the interpreter resumes.
	Exit(id int, k jit.Kind, words, uses []asm.VReg)
	// Results loads an exit's results from the Context into regs.
	Results(regs []asm.VReg)
	// Spill stores reg into fixed spill slot slot.
	Spill(reg asm.VReg, slot int)
	// Move copies one virtual register to another.
	Move(dst, src asm.VReg)
	// Const loads word into dst, by dst's register bank.
	Const(dst asm.VReg, word uint64)
	// Epilogue ends the native function.
	Epilogue()
	// Enter emits the Go entry stub after Epilogue and returns its label.
	Enter() asm.Label
	// Restore emits, after Enter, the stub through which Go resumes a
	// suspended body of the function, and returns its label.
	Restore() asm.Label
}

// Layout is one function's shape.
type Layout struct {
	// Address is the function's own address, and OSR reports that the unit
	// starts at a loop header: a call to Address enters it only when not.
	Address int
	OSR     bool
	// Kinds is the function's slots, params first then locals.
	Kinds []types.Kind
	// Zeros is the word Prologue starts each of the trailing len(Zeros)
	// Kinds entries at (types.Zeros of the declared locals); nil for an OSR
	// unit, whose locals are live.
	Zeros []types.Boxed
	// Arguments and Registers are the function's register-convention
	// parameters and results, empty when none apply (see convention).
	Arguments, Registers []types.Kind
	// Borrows is transform.Borrows for a non-OSR unit and nil for an OSR
	// unit, whose stack-code-entered frame owns every slot.
	Borrows []bool
	// Upvals reports that the function reads or writes its upvals.
	Upvals bool
	// Ints reports that the function holds no float value, so no float
	// register is live at an exit.
	Ints bool
	// Continuation is the module's layout of a continuation.
	Continuation jit.ContinuationLayout
}

// Driver answers for the function a Machine emits and for the operation it
// lowers: its values, and the exits the operation takes, each at the
// interpreter state of the operation.
type Driver interface {
	// Reg returns the register assigned to v; for a constant loaded at each
	// use, a fresh one loaded here.
	Reg(v ssa.Value) asm.VReg
	// Type returns the static type of v.
	Type(v ssa.Value) ssa.Type
	// Slot returns the static type of slot.
	Slot(slot ssa.Slot) ssa.Type
	// Word reports the word of v when an OpConst defines it.
	Word(v ssa.Value) (uint64, bool)
	// Object reports what the module knows of the constant reference v.
	Object(v ssa.Value) (transform.Object, bool)
	// Declared returns the module's declared type at index, nil when it has
	// none.
	Declared(index int) types.Type
	// Fuse reports whether v's only use is the condition of the TermBrIf
	// right after its operation, so the machine may leave v in condition
	// flags instead of a register.
	Fuse(v ssa.Value) bool
	// Call, Resume and Suspend describe an OpCall, and report false for one
	// native code does not run.
	Call(op ssa.Operation) (Call, bool)
	Resume(op ssa.Operation) (Resume, bool)
	Suspend(op ssa.Operation) (Suspend, bool)

	// Serve has the interpreter perform the whole operation, here.
	Serve()
	// Deopt returns the label of an exit that abandons native code: a
	// speculation failed (jit.ClassDeopt), the operation raises in stack
	// code (jit.ClassTrap), or native code goes no further
	// (jit.ClassFallback).
	Deopt(class jit.Class) asm.Label
	// Each of the exits below resumes: it returns the label to leave by and
	// the one the machine binds where native code goes on.

	// Bridge has the interpreter perform the operation, and loads its results.
	Bridge() (exit, resume asm.Label)
	// Safepoint refills the spent budget.
	Safepoint() (exit, resume asm.Label)
	// Release hands over ref, whose last reference native code drops.
	Release(ref asm.VReg) (exit, resume asm.Label)
	// Box hands over word, a wide i64, and gets the ref of its heap cell in
	// the same register. made are the slots that already hold a box of this
	// operation.
	Box(word asm.VReg, made ...int) (exit, resume asm.Label)
	// Prepare readies the image of the continuation cont is the handle of
	// (jit.ExitSuspend).
	Prepare(cont asm.VReg) (exit, resume asm.Label)
	// Later has emit run once every block is emitted, at this operation.
	Later(emit func())
}

// Suspend is a SUSPEND of a plain function with the tag of bit Bit
// (transform.Deliverable), which hands Params, the topmost operands, to its
// resumer and takes Results from the resumption, which continues at Return.
type Suspend struct {
	Bit             int
	Params, Results []ssa.Value
	Return          asm.Label
	// Overflow falls back before any param is boxed, and Fallback once every
	// one stands boxed in its operand slot.
	Overflow, Fallback asm.Label
	// Point is nil when native code cannot write the frame's image: the
	// suspension then always falls back.
	Point *Point
}

// Point is where an activation leaves for a native suspension and is
// re-entered by a resumption: a call that may suspend, or a SUSPEND.
type Point struct {
	// Mark names the point among all points compiled for a Cache
	// (Unit.Marks): the frame of an image written at it bears Mark, and only
	// this point's rewind entry resumes it.
	Mark uint32
	// IP is the bytecode offset the image's frame resumes at, past the
	// instruction.
	IP int
	// Base is the slot its callee's frame starts at, or, at a SUSPEND, the
	// values a resumption delivers.
	Base int
	// Stack are the operands below the instruction's own, every reference
	// among them owned, and Locals the locals native code holds: an unwind
	// writes both to their slots, boxed, and a rewind loads them back.
	Stack  []ssa.Operand
	Locals []ssa.Local
	// Consts are the other constants the code past the point reads, and Params
	// the function's register-convention parameters still equal to their slots,
	// a zero register when stale: a rewind reloads both.
	Consts []ssa.Value
	Params []asm.VReg
	// Pad is where an unwind through a call enters the activation, and Entry
	// the rewind entry, which the point has when it Rewinds: when every value
	// the code past it reads is one the entry reloads.
	Pad, Entry asm.Label
	Rewinds    bool
}

var (
	// ErrUnsupported reports SSA the backend does not lower.
	ErrUnsupported = errors.New("unsupported lowering")
	// ErrInlined reports a bridge or callout whose state does not name its own
	// operation: the interpreter would serve the opcode at the state's IP, so
	// the operation must not be lowered with that state (inlined code carries
	// its caller's).
	ErrInlined = errors.New("bridge state names another operation")
)

// Call implements Driver.
func (l *lowering) Call(op ssa.Operation) (Call, bool) {
	if op.Shape.Form == ssa.FormSignature {
		c, id, ok := l.call(op, nil, nil, op.Results)
		if ok {
			l.outlets[id].exit.Returns, _ = l.gives(op.Results)
			c.Stub, c.Join = l.stub(id)
		}
		return c, ok
	}
	if op.Shape.Form == ssa.FormNone {
		op.Shape.Function = types.Boxed(l.def(op.Args[len(op.Args)-1]).Const).Ref()
	}
	object := l.unit.Module.Objects[op.Shape.Function]
	target := object.Function
	if target == nil || target.Typ == nil || len(target.Captures) > 0 && op.Shape.Form != ssa.FormClosure {
		return Call{}, l.fail(fmt.Errorf("%w: call of %d", ErrUnsupported, op.Shape.Function))
	}
	c, id, ok := l.call(op, target, target, op.Results)
	if !ok {
		return c, false
	}
	c.Stub, c.Join = l.stub(id)
	l.enters(&c, id, op.Shape.Form == ssa.FormNone && object.Suspends != 0)
	return c, true
}

// Resume implements Driver.
func (l *lowering) Resume(op ssa.Operation) (Resume, bool) {
	r := l.split(op)
	if op.Shape.Function == 0 {
		var ok bool
		if r.Call, ok = l.slots(op, nil, r.Results); !ok {
			return r, false
		}
		for _, cl := range r.Clauses {
			r.End = max(r.End, r.Base+len(cl.Values))
		}
		r.Stub, r.Join = l.resumption(r, nil)
		return r, true
	}
	object := l.unit.Module.Objects[op.Shape.Function]
	target := object.Function
	if target == nil || target.Typ == nil || len(target.Captures) > 0 {
		return r, l.fail(fmt.Errorf("%w: resume of %d", ErrUnsupported, op.Shape.Function))
	}
	// A RESUME of a suspended body passes what its tag returns, not the
	// body's params (ssa.Shape.Type): nothing travels by the body's
	// convention or is borrowed by it.
	params := target
	if op.Shape.Type != uintptr(unsafe.Pointer(target.Typ)) {
		params = nil
	}
	c, id, ok := l.call(op, target, params, r.Results)
	if !ok {
		return r, false
	}
	r.Call = c
	e := l.outlets[id].exit
	e.Code = instr.RESUME
	if frame, ok := l.frame(op.State); ok {
		r.Takes = transform.Takes(l.unit.Module.Tags, l.inst(frame))
	}
	if slices.Contains(e.Results, types.KindI64) {
		r.Stub, r.Join = l.Deopt(jit.ClassFallback), l.a.Label()
	} else {
		r.Stub, r.Join = l.resumption(r, e.Kept)
	}
	l.enters(&r.Call, id, object.Suspends != 0 && r.Owned)
	if r.Point != nil {
		p := l.points[len(l.points)-1]
		p.reloads = append(p.reloads, r.Target)
	}
	return r, true
}
