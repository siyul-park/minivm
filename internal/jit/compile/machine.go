package compile

import (
	"errors"

	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/types"
)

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
	Prologue(a *asm.Assembler, s Site, l Layout, args []asm.VReg)
	// Lower emits op, or has Site.Serve the interpreter perform it.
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
	// unit, whose threaded-entered frame owns every slot.
	Borrows []bool
	// Upvals reports that the function reads or writes its upvals.
	Upvals bool
	// Ints reports that the function holds no float value, so no float
	// register is live at an exit.
	Ints bool
	// Continuation is the module's layout of a continuation.
	Continuation jit.ContinuationLayout
}

// Site answers for the function a Machine emits and for the operation it
// lowers: its values, and the exits the operation takes, each at the
// interpreter state of the operation.
type Site interface {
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
	// speculation failed (jit.ClassDeopt), the operation raises in threaded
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

var (
	// ErrUnsupported reports SSA the backend does not lower.
	ErrUnsupported = errors.New("unsupported lowering")
	// ErrInlined reports a bridge or callout whose state does not name its own
	// operation: the interpreter would serve the opcode at the state's IP, so
	// the operation must not be lowered with that state (inlined code carries
	// its caller's).
	ErrInlined = errors.New("bridge state names another operation")
)
