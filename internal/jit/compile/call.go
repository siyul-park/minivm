package compile

import (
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

// Call implements Site.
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

// Resume implements Site.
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

// Suspend implements Site.
func (l *lowering) Suspend(op ssa.Operation) (Suspend, bool) {
	frame, ok := l.frame(op.State)
	if !ok || len(l.def(op.State).Frames) != 1 || frame.Address != l.unit.Address {
		return Suspend{}, l.fail(fmt.Errorf("%w: suspend outside its own frame", ErrUnsupported))
	}
	tag, bit, ok := transform.Deliverable(l.unit.Module.Tags, int(op.Const))
	if !ok || l.inst(frame).Opcode() != instr.SUSPEND || len(op.Args) != len(tag.Type.Params) {
		return Suspend{}, l.fail(fmt.Errorf("%w: suspend at ip %d", ErrUnsupported, frame.IP))
	}
	c := Suspend{Bit: bit, Params: op.Args, Results: op.Results, Overflow: l.Deopt(jit.ClassFallback), Return: l.a.Label()}
	if c.Point = l.point(c.Return, op.Results); c.Point != nil {
		// Past Overflow every param stands boxed in its operand slot.
		l.boxes = l.wide(op.Args, c.Point.Base)
	}
	c.Fallback = l.Deopt(jit.ClassFallback)
	return c, true
}

// call is what every call of op has, and the id of the exit map of the
// caller's state after it. target is the callee, nil when unknown, params the
// function whose parameters op passes, nil when they are not target's own, and
// results what the callee returns.
func (l *lowering) call(op ssa.Operation, target, params *types.Function, results []ssa.Value) (Call, int, bool) {
	c, ok := l.slots(op, target, results)
	if !ok {
		return c, 0, false
	}
	c.Arguments, c.Registers = arguments(params), registers(target)
	if c.Registers == nil && l.wide(results, 0) != nil {
		return c, 0, l.fail(fmt.Errorf("%w: i64 result of a call through slots", ErrUnsupported))
	}
	l.boxes = l.wide(c.Args, c.Base)
	id := l.exit(jit.ExitCall)
	out := &l.outlets[id]
	out.exit.Callee, out.exit.Args, out.exit.Owned = c.Callee, len(c.Args), c.Owned
	if op.Shape.Form != ssa.FormNone {
		out.exit.Target = &jit.Value{}
		l.place(id, out.exit.Target, c.Target)
	}
	frame, _ := l.frame(op.State)
	operands := frame.Stack[len(frame.Stack)-len(op.Args):]
	for j, borrowed := range transform.Borrows(params) {
		switch {
		case !borrowed:
		case operands[j].Owned:
			out.exit.Kept = append(out.exit.Kept, j)
		default:
			c.Lent = append(c.Lent, j)
		}
	}
	out.exit.Lent = c.Lent
	if c.Registers != nil {
		out.exit.Results, out.results = l.gives(results)
	}
	return c, id, true
}

// slots is the Call of op by the slots it uses alone: its operands, the callee
// last, stand on the stack where the callee's frame starts.
func (l *lowering) slots(op ssa.Operation, target *types.Function, results []ssa.Value) (Call, bool) {
	frame, ok := l.frame(op.State)
	if !ok || len(frame.Stack) < len(op.Args) {
		return Call{}, l.fail(fmt.Errorf("%w: call without its operands", ErrUnsupported))
	}
	n := len(op.Args) - 1
	size := max(n, len(results))
	if target != nil {
		size = max(len(target.Slots()), len(target.Typ.Returns))
	}
	base := l.base(frame, len(op.Args))
	return Call{
		Callee: op.Shape.Function, Target: op.Args[n], Owned: frame.Stack[len(frame.Stack)-1].Owned,
		Args: op.Args[:n], Results: results, Base: base, End: base + size,
	}, true
}

// enters completes c, a call native code may enter, whose state after it is
// that of exit id: where it returns, and its Point when its callee suspends.
func (l *lowering) enters(c *Call, id int, suspends bool) {
	c.Return, c.Live = l.a.Label(), l.live(id)
	l.returns = append(l.returns, stub{label: c.Return, id: id})
	if suspends {
		c.Point = l.point(c.Return, nil)
	}
}

// resumption places the ExitResume stub of r at the current operation, a
// RESUME or RESUME_THROW: the interpreter serves the instruction over the
// values the call stores in slots, retaining the kept ones for the callee frame
// (jit.Exit.Kept), and native code resumes where the call reads them back.
func (l *lowering) resumption(r Resume, kept []int) (exit, resume asm.Label) {
	id := l.exit(jit.ExitResume)
	out := &l.outlets[id]
	frame, _ := l.frame(l.op.State)
	out.exit.Code, out.exit.Owned, out.exit.Args = l.inst(frame).Opcode(), r.Owned, len(r.Args)
	out.exit.Tags, out.exit.Kept, out.exit.Target = r.Tags, kept, &jit.Value{}
	l.place(id, out.exit.Target, r.Target)
	out.exit.Returns, _ = l.gives(r.Results)
	if r.Tags != 0 {
		out.results = []asm.VReg{l.Reg(r.Selector)}
	}
	return l.stub(id)
}

// split splits the results of op, a FormResume call whose prompt delivers
// the tags of op.Const, into the body's returns, each delivered tag's clause
// values, and the selector (ssa.Shape).
func (l *lowering) split(op ssa.Operation) Resume {
	r := Resume{Tags: op.Const}
	r.Results = op.Results
	if op.Const == 0 {
		return r
	}
	at := len(op.Results) - 1
	r.Selector = op.Results[at]
	for bit := 63; bit >= 0; bit-- {
		if op.Const&(1<<bit) != 0 {
			n := len(l.unit.Module.Tags[bit].Type.Params) + 1
			at -= n
			r.Clauses = append(r.Clauses, Clause{Bit: bit, Values: op.Results[at : at+n]})
		}
	}
	slices.Reverse(r.Clauses)
	r.Results = op.Results[:at]
	return r
}

// base is the slot of the lowest of the n topmost operands of frame.
func (l *lowering) base(frame ssa.Frame, n int) int {
	return len(l.layout.Kinds) + len(frame.Stack) - n
}

// wide are the slots of args, from base, that hold a box native code made: a
// raw i64 among them, whatever type the slot it passes to declares.
func (l *lowering) wide(args []ssa.Value, base int) []int {
	var slots []int
	for j, v := range args {
		if l.Type(v) == ssa.TypeI64 {
			slots = append(slots, base+j)
		}
	}
	return slots
}

// registers reports fn's register-convention results. The same static fact
// governs every unit of fn, so a caller compiled separately from its callee
// always agrees with it.
func registers(fn *types.Function) []types.Kind {
	if fn == nil || fn.Typ == nil {
		return nil
	}
	return convention(fn.Typ.Returns)
}

// arguments reports fn's register-convention parameters. Every other function
// passes its arguments through slots alone.
func arguments(fn *types.Function) []types.Kind {
	if fn == nil || fn.Typ == nil {
		return nil
	}
	return convention(fn.Typ.Params)
}

// convention is the kinds of ts when they travel in registers: up to
// jit.Convention values of any kind, an i64 raw.
func convention(ts []types.Type) []types.Kind {
	if len(ts) == 0 || len(ts) > jit.Convention {
		return nil
	}
	return types.Kinds(ts)
}
