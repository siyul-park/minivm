package compile

import (
	"errors"

	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/types"
)

// Machine emits target rows for one function.
type Machine interface {
	// Arch returns the target assembler architecture.
	Arch() asm.Arch
	// Reserve returns registers reserved from allocation.
	Reserve() []asm.PReg
	// Prologue begins a function at address, whose shape is l. A Machine
	// lowers many functions in sequence (a Queue worker reuses one), so
	// Prologue resets all per-function state. Prologue moves each l.Arguments
	// entry's incoming value into args, one register of its class per entry,
	// and keeps l.Registers for TermReturn to consult.
	Prologue(a *asm.Assembler, address int, l Layout, args []asm.VReg)
	// Epilogue ends the native function.
	Epilogue(a *asm.Assembler)
	// Enter emits the Go entry stub after Epilogue and returns its label:
	// what Lower resolves to the native code's entry offset. l.Arguments and
	// l.Registers are the function's register-convention parameters and
	// results, empty when none apply.
	Enter(a *asm.Assembler, l Layout) asm.Label
	// Restore emits, after Enter, the stub through which Go resumes a
	// suspended body of the function, as a native RESUME's Start call
	// rewinds it, and returns its label.
	Restore(a *asm.Assembler, s Site) asm.Label
	// Lower emits op and reports false when the target cannot lower it.
	Lower(a *asm.Assembler, op ssa.Operation, s Site) bool
	// Branch transfers control to labels, one per edge of t. next is the
	// label bound right after the branch: an edge to it falls through.
	Branch(a *asm.Assembler, t ssa.Terminator, s Site, labels []asm.Label, next asm.Label)
	// Return ends the function with an TermReturn or TermComplete t.
	Return(a *asm.Assembler, t ssa.Terminator, s Site)
	// Budget spends units work units of one loop iteration and branches to
	// safepoint when the budget is spent.
	Budget(a *asm.Assembler, safepoint asm.Label, units int64)
	// Exit stores words, at most jit.Staged, to Context.Results in order,
	// and leaves native code through exit id of kind k; uses must stay live
	// up to it. Control continues after Exit when the interpreter resumes.
	// It saves every register the function's Layout can hold live.
	Exit(a *asm.Assembler, id int, k jit.Kind, words, uses []asm.VReg)
	// Spill stores reg into fixed spill slot slot.
	Spill(a *asm.Assembler, reg asm.VReg, slot int)
	// Results loads an exit's results from the Context into regs.
	Results(a *asm.Assembler, regs []asm.VReg)
	// Call emits call site c and reports false when the target cannot.
	Call(a *asm.Assembler, c Call, s Site) bool
	// Suspend emits the SUSPEND c describes, binding c.Point.Return where
	// the function continues once resumed.
	Suspend(a *asm.Assembler, c Suspend, s Site)
	// Pad emits the unwind pad of p, a call's Point, at p.Pad.
	Pad(a *asm.Assembler, p Point, s Site)
	// Rewind emits the rewind entry of p at p.Entry.
	Rewind(a *asm.Assembler, p Point, s Site)
	// Move copies one virtual register to another.
	Move(a *asm.Assembler, dst, src asm.VReg)
	// Const loads word into dst, by dst's register bank. Reg calls it at
	// each use of a remat constant.
	Const(a *asm.Assembler, dst asm.VReg, word uint64)
}

// Layout is one function's shape for Prologue and Enter, built once in
// lowering.function.
type Layout struct {
	// Kinds is the function's slots, params first then locals.
	Kinds []types.Kind
	// Zeros is the word Prologue starts each of the trailing len(Zeros)
	// Kinds entries at (types.Zeros of the declared locals); nil for an OSR
	// unit, whose locals are live.
	Zeros []types.Boxed
	// Arguments is the function's register-convention parameters (see
	// arguments), empty when none apply.
	Arguments []types.Kind
	// Registers is the function's register-convention results (see
	// registers), empty when none apply.
	Registers []types.Kind
	// Borrows is transform.Borrows for a non-OSR unit and nil for an OSR
	// unit, whose threaded-entered frame owns every slot.
	Borrows []bool
	// Upvals reports that the function reads or writes its upvals: Prologue
	// loads their base from Context.Upvals.
	Upvals bool
	// Ints reports that the function holds no float value, so no float
	// register is live at an exit and Exit may save only the integer ones.
	Ints bool
}

// Site is what Machine sees of the operation or terminator it lowers.
type Site interface {
	// Reg returns the register assigned to v.
	Reg(v ssa.Value) asm.VReg
	// Type returns the static type of v.
	Type(v ssa.Value) ssa.Type
	// Slot returns the static type of slot.
	Slot(slot ssa.Slot) ssa.Type
	// Const reports the word of v when an OpConst defines it.
	Const(v ssa.Value) (uint64, bool)
	// Object reports what the module knows of the constant reference v.
	Object(v ssa.Value) (transform.Object, bool)
	// Declared returns the module's declared type at index, nil when it has
	// none.
	Declared(index int) types.Type
	// Continuation returns the module's layout of a continuation.
	Continuation() jit.ContinuationLayout
	// Fuse reports whether v's only use is the condition of the TermBrIf
	// right after its operation, so the machine may leave v in condition
	// flags instead of a register.
	Fuse(v ssa.Value) bool
	// Deopt returns the label of an exit that abandons native code at the
	// interpreter state of the operation when a speculation fails.
	Deopt() asm.Label
	// Trap is Deopt for a check the operation itself raises in threaded
	// code (a zero divisor, an index out of bounds).
	Trap() asm.Label
	// Bridge returns the label of an exit that has the interpreter serve the
	// operation, whose results native code loads on resume, and the label the
	// machine binds where native code resumes.
	Bridge() (exit, resume asm.Label)
	// Release returns the label of an exit that hands the interpreter ref,
	// whose last reference native code drops, and the label the machine
	// binds where native code resumes.
	Release(ref asm.VReg) (exit, resume asm.Label)
	// Box returns the label of an exit that hands the interpreter word, a
	// wide i64 to heap-box, and the label the machine binds where native
	// code resumes with the boxed ref in the same register as word. made are
	// the slots that already hold a box of this operation.
	Box(word asm.VReg, made ...int) (exit, resume asm.Label)
	// Prepare returns the label of an ExitSuspend exit that hands the
	// interpreter cont, the handle of the continuation a native suspension
	// (jit.Unwind) writes the image of, and the label the machine binds where
	// native code resumes.
	Prepare(cont asm.VReg) (exit, resume asm.Label)
}

// Call describes a CALL: one to a statically resolved callee, or, when
// Generic, to any callee of its signature.
type Call struct {
	// Callee is the callee's function address, its Context.Natives index;
	// zero when Generic.
	Callee int
	// Target is the function or closure reference the call adopts when
	// Owned; a borrowed Target lives in the constant pool or a caller's
	// slot, and native code neither retains nor releases it.
	Target        ssa.Value
	Args, Results []ssa.Value
	// Base is the callee's frame base in slots from this activation's, and
	// Size the slots from there the callee's frame must fit below
	// Context.Top.
	Base, Size int
	// Exit is the id of the map of the caller's state after the call; Live
	// are the registers it names, which stay live across the call.
	Exit int
	Live []asm.VReg
	// Stub is the ExitCall stub the call takes when the callee is not native,
	// the activation is too deep, or the frame does not fit, or a Start
	// call's ExitResume stub. The interpreter runs the call itself, and
	// native code resumes at Join.
	Stub asm.Label
	// Safepoint is taken when the call spends the last budget unit.
	Safepoint asm.Label
	// Resume is the call site after the safepoint check.
	Resume asm.Label
	// Return is bound right after the branch to a native callee, so the
	// callee's return address names Exit; unset when Generic.
	Return asm.Label
	// Join is where Stub resumes: past the callee's release, where slot
	// results are read, or past the moves of register results, which Stub
	// loads itself. A Start or Generic call reads each Clause's values from
	// slots there too.
	Join asm.Label
	// Owned reports whether the call's state owns Target's reference, so
	// the call releases it once the callee returns.
	Owned bool
	// Self reports whether Callee is the unit being lowered's own address
	// and the unit is not OSR (its entry is a loop header): the call branches
	// to its own entry instead of Context.Natives.
	Self bool
	// Registers is the callee's register-convention results (see registers),
	// empty when the callee returns through the VM frame. It is a static
	// fact of the callee's own types.Function, so caller and callee always
	// agree on it regardless of which unit either compiles as.
	Registers []types.Kind
	// Arguments is the callee's register-convention parameters (see
	// arguments): each also moves into the target's register-convention
	// registers, on top of its slot store.
	Arguments []types.Kind
	// Upvals reports that Target is a closure over a function with
	// captures: the call writes the closure's upvals base to
	// Context.Upvals.
	Upvals bool
	// Start reports a RESUME of a continuation: Target is the
	// continuation's handle, Callee the plain function its body runs, and Args
	// the values the RESUME passes. The call deopts unless the handle is a
	// guest continuation over Callee, fresh or, when Tags is nonzero,
	// suspended. A fresh one is marked running and its reference to Callee
	// moves into the callee frame before the branch to Callee. A suspended one
	// whose image has no prompt and a rewind entry (Context.Resumes) for each
	// frame, the first of Callee, has the image's slots copied in under Args
	// and is marked running before the branch to the first frame's entry; any
	// other takes Stub, before any write, where the interpreter serves the
	// RESUME. Once the callee returns, the call marks the continuation consumed
	// and releases the frame's reference to Callee and, as Owned, the handle.
	Start bool
	// Tags is the tags the prompt of a Start call delivers, bit t for the
	// module's tag t (ssa.Operation.Const), and Takes the tags its clauses
	// take (transform.Takes): a nonzero Tags or a Point pushes a jit.Prompt
	// for the callee and pops it once the callee returns or suspends to it
	// or past it.
	Tags, Takes uint64
	// Clauses are the values a suspension to the prompt with each delivered
	// tag, in bit order, hands back in the callee frame's slots: the tag's
	// params, then the handle. Selector is the index of the clause the
	// callee suspended to, len(Clauses) when it returned; a value of a path
	// not taken is zero, except past Join, where every value reads its
	// slot.
	Clauses  []Clause
	Selector ssa.Value
	// Generic reports that the callee is unknown: the call stores its
	// arguments and always takes Stub, which serves it and resumes at Join,
	// where results are read from slots. Safepoint and Resume are unset. A
	// Generic call with Clauses is a RESUME the interpreter serves:
	// Target is the handle, and Stub loads Selector.
	Generic bool
	// Point is the call's Point when a native suspension may unwind through
	// it: the return address carries a marker naming Point.Pad. Nil
	// otherwise.
	Point *Point
}

// Clause is the values a suspension with the tag of bit Bit
// (transform.Deliverable) hands a Start call.
type Clause struct {
	Bit    int
	Values []ssa.Value
}

// Suspend describes a SUSPEND of a plain function, which suspends with the
// tag of bit Bit (transform.Deliverable), handing its params Params, the
// topmost operands, to the innermost jit.Prompt when that prompt takes Bit,
// every activation between them was entered through a call that carries a
// marker, and the prompt's handle has one reference. It then flushes its
// Point's values to their slots, the params above them, writes its frame of
// the image, the last one, and the tag's mark (jit.ContinuationLayout.Mark),
// and unwinds: at the prompt's body root it finishes the image, a suspended
// continuation of its copied slots and its frames, and delivers the params
// and the handle at the root's frame base to the resumer, which takes the
// clause; above it, it leaves for the caller's unwind pad. When the image
// lacks frame or stack capacity or its frame names another function, it
// first takes Prepare's exit, which always resumes it to check again.
// Any other case takes Fallback, before any write.
type Suspend struct {
	Bit      int
	Params   []ssa.Value
	Point    Point
	Fallback asm.Label
	// Overflow is a fallback exit taken before any param is boxed.
	Overflow asm.Label
}

// Point is where an activation leaves for a native suspension and is
// re-entered by a resumption: a call that may suspend, or a SUSPEND.
// Function is the activation's function, IP the bytecode offset its image
// frame resumes at, past the instruction, Slots its slot count, and Base
// the slot its callee's frame starts at, or, at a SUSPEND, the values a
// resumption delivers. Stack and Locals are the point's exit map values: the
// operands below the instruction's own, every reference among them owned,
// and the locals native code holds, which an unwind writes to their slots,
// boxed, and a rewind loads back. Consts are the other
// constants the code past the point reads, and Params the function's
// register-convention parameters (Arguments) still equal to their slots, a
// zero register when stale: a rewind reloads both. Results are a SUSPEND's
// delivered values, nil at a call. A call's callee frame takes Owned as its
// reference's release, and its parameters Lent (jit.Exit.Lent) are retained
// by an unwind and released by a rewind. Return is where the activation
// continues past the point, Pad where an unwind through a call enters the
// activation, and Entry the rewind entry. Start is the Start call the point
// is at, nil elsewhere: its pad pops the call's prompt into the image's
// inner prompts, and its rewind entry pushes it back, reloading the call's
// Target from it. A plain call's point is never Owned: a call that owns its
// callee's reference is generic, and has no point. A rewind therefore resumes
// no plain call past one that releases its callee.
type Point struct {
	// Mark names the point among all points compiled for a Cache
	// (Unit.Marks): the frame of an image written at it bears Mark, and only
	// this point's rewind entry resumes it. Zero, past the last mark, has no
	// rewind entry.
	Mark      uint32
	Function  int
	IP        int
	Slots     int
	Base      int
	Stack     []ssa.Operand
	Locals    []ssa.Local
	Consts    []ssa.Value
	Params    []asm.VReg
	Arguments []types.Kind
	Results   []ssa.Value
	Owned     bool
	Lent      []int
	Return    asm.Label
	Pad       asm.Label
	Entry     asm.Label
	Start     *Call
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
