// Package compile lowers SSA functions to native code through a target Machine.
package compile

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"sync/atomic"
	"unsafe"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/cfg"
	"github.com/siyul-park/minivm/internal/graph"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/types"
)

// lowering emits one function: the facts of it, where it stands, and what is
// still to come out of line.
type lowering struct {
	facts
	manager *pass.Manager
	unit    Unit
	marks   *atomic.Uint64
	m       Machine
	a       *asm.Assembler
	layout  Layout
	labels  []asm.Label
	// prefix marks an OSR unit that starts before its loop (see outside).
	prefix bool

	// op is the operation or terminator being lowered, at index at of block.
	// fuse is the block's fused condition, and boxes the operand slots that
	// hold a box native code made for op: an exit that runs op again names
	// them.
	op    ssa.Operation
	block int
	at    int
	fuse  ssa.Value
	boxes []int
	// args holds each register-passed parameter's incoming value while it
	// still equals its slot: only during block 0, which runs once per
	// activation (see rotate), and until an OpStore to that slot; the zero
	// register after. inline marks an OpLoad result that read an i64 one:
	// already the raw payload, so its guard.kind moves instead of unboxing it.
	args   []asm.VReg
	inline map[ssa.Value]bool
	// tmp is the next one-use register id, past the SSA values and the four
	// ids scratch reserves.
	tmp int32

	// outlets hold one build state per exit, by exit id. deopts are the stubs
	// refute has yet to place, stubs those placed at the end, and returns the
	// label after each native call's branch with the exit id of the caller's
	// state there.
	outlets                []outlet
	deopts, stubs, returns []stub
	edges                  []edge
	points                 []*point
	later                  []func()
	err                    error
}

type edge struct {
	label asm.Label
	block int
	moves []move
}

type move struct {
	dst, src asm.VReg
}

// outlet is one exit under construction: its published map plus the rows
// its stub still has to emit.
type outlet struct {
	exit   *jit.Exit
	places []place
	// saves are the values the stub spills, by slot.
	saves []save
	// words are the registers its stub stores to Context.Results, and results
	// the registers a resumed exit loads from there.
	words, results []asm.VReg
}

// place is where value v of exit map entry to lives in the rows: register reg,
// zero for a constant the stub has yet to load.
type place struct {
	to  *jit.Value
	v   ssa.Value
	reg asm.VReg
}

type save struct {
	v    ssa.Value
	slot int
}

type stub struct {
	label  asm.Label
	id     int
	resume asm.Label
}

// facts are what lowering reads of a function: found before it emits a row,
// and not changed after.
type facts struct {
	f *ssa.Function
	// order is the blocks as they are emitted.
	order []int
	// loops is, per block, the body of its innermost loop, nil outside every
	// loop, and weights, per loop header, the work units an iteration spends.
	loops   []map[int]bool
	weights []int64
	defs    []ssa.Definition
	uses    []use
	// homes numbers the locals the deopt states name: the spill slot an exit
	// saves each in.
	homes map[int]int
}

// use is how a function reads one value.
type use struct {
	// count is the operations, terminators, edges and frames that read it.
	count int
	// looped reports a use in a loop, loaded one that needs a register, and
	// compared one as the second operand of an int.cmp, which may be an
	// immediate.
	looped, loaded, compared bool
	// remat marks a constant loaded at each use instead of held in a register
	// a call would force to spill.
	remat bool
}

// laid is f with the successors arrange visits in its order.
type laid struct {
	*ssa.Function
	succs [][]int
}

// point is a Point with what resolves its rewind entry: where the activation
// continues past it, and the values the entry reloads.
type point struct {
	*Point
	back    asm.Label
	reloads []ssa.Value
}

// grain is the SSA operations of a loop body one work unit stands for,
// counting those that emit code (not a state or a constant). A jit.Ledger
// price is measured against the native time a short loop's back edge saves,
// so an iteration spends its innermost body's operations over grain, rounded
// up and at least one unit. Every arm of a branching body counts, though one
// runs. A host-calling function loop calibrates it: a body that
// native code runs faster than stack code despite the served call spends the
// call's price.
const grain = 16

// rowsPerOp is how many instruction rows an operation lowers to, to presize
// the assembler with.
const rowsPerOp = 8

// live are the values live out of each block, by the backward dataflow to a
// fixed point.
var live = &pass.Analysis[*ssa.Function, []map[ssa.Value]bool]{Run: func(m *pass.Manager, f *ssa.Function) []map[ssa.Value]bool {
	out, in := make([]map[ssa.Value]bool, f.Len()), make([]map[ssa.Value]bool, f.Len())
	for b := range out {
		out[b] = map[ssa.Value]bool{}
	}
	defs := facts{f: f, defs: m.Get(ssa.Definitions, f)}
	order := m.Get(ssa.Order, f)
	for changed := true; changed; {
		changed = false
		for _, id := range slices.Backward(order) {
			for _, succ := range f.Succ(id) {
				maps.Copy(out[id], in[succ])
			}
			before := defs.before(out[id], id, 0)
			for _, p := range f.Block(id).Params {
				delete(before, p)
			}
			if len(before) != len(in[id]) {
				in[id], changed = before, true
			}
		}
	}
	return out
}}

// Lower emits code for f and its exit maps, for unit u: a call to u.Address is
// its own recursion. An OSR unit's block 0 may carry parameters, the operand
// stack the interpreter left at its header (transform.Translate roots there).
func Lower(manager *pass.Manager, f *ssa.Function, u Unit, m Machine) (jit.Assembly, error) {
	l, err := newLowering(manager, f, u, m)
	if err != nil {
		return jit.Assembly{}, err
	}
	enter, restore := l.function()
	if l.err != nil {
		return jit.Assembly{}, l.err
	}
	code, err := l.a.Build()
	if err != nil {
		return jit.Assembly{}, err
	}
	out := jit.Assembly{
		Bytes: code, Results: completion(f), Worth: l.worth(),
		Registers: l.layout.Registers, Arguments: l.layout.Arguments, Borrows: l.layout.Borrows,
	}
	var ok bool
	if out.Start, ok = l.a.Offset(enter); !ok {
		return jit.Assembly{}, fmt.Errorf("%w: unresolved entry stub", ErrUnsupported)
	}
	// A function no resumption rewinds has no restore stub: offset 0.
	out.Restore, _ = l.a.Offset(restore)
	if out.Exits, err = l.exits(); err != nil {
		return jit.Assembly{}, err
	}
	if out.CallSites, err = l.callSites(); err != nil {
		return jit.Assembly{}, err
	}
	out.Rewinds, err = l.rewinds()
	return out, err
}

// Call implements Driver.
func (l *lowering) Call(op ssa.Operation) (Call, bool) {
	if op.Shape.Form == ssa.FormSignature {
		c, id, ok := l.call(op, nil, nil, op.Results)
		if ok {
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

// Suspend implements Driver.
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

// Deopt implements Driver: the stub comes after the next terminator that does
// not fall through, near the checks that take it, so the values its map names
// stay live only that far.
func (l *lowering) Deopt(class jit.Class) asm.Label {
	id := l.exit(jit.ExitDeopt)
	l.outlets[id].exit.Class = class
	s := stub{label: l.a.Label(), id: id}
	l.deopts = append(l.deopts, s)
	return s.label
}

// Bridge implements Driver.
func (l *lowering) Bridge() (exit, resume asm.Label) {
	return l.stub(l.exit(jit.ExitBridge))
}

// Safepoint implements Driver.
func (l *lowering) Safepoint() (exit, resume asm.Label) {
	return l.stub(l.exit(jit.ExitSafepoint))
}

// Release implements Driver.
func (l *lowering) Release(ref asm.VReg) (exit, resume asm.Label) {
	return l.hand(jit.ExitRelease, ref)
}

// Box implements Driver.
func (l *lowering) Box(word asm.VReg, made ...int) (exit, resume asm.Label) {
	exit, resume = l.hand(jit.ExitBox, word)
	l.outlets[len(l.outlets)-1].exit.Frame.Boxes = slices.Clone(made)
	return exit, resume
}

// Prepare implements Driver.
func (l *lowering) Prepare(cont asm.VReg) (exit, resume asm.Label) {
	return l.hand(jit.ExitSuspend, cont)
}

// Serve implements Driver.
func (l *lowering) Serve() {
	if op := l.op.Op; op != ssa.OpExec && (!op.Data() || op == ssa.OpCall) {
		l.fail(fmt.Errorf("%w: %s", ErrUnsupported, op))
		return
	}
	l.leave(l.exit(jit.ExitBridge))
}

// Reg implements Driver.
func (l *lowering) Reg(v ssa.Value) asm.VReg {
	if l.uses[v].remat {
		return l.load(v)
	}
	return vreg(int32(v), l.Type(v))
}

// Slot implements Driver.
func (l *lowering) Slot(slot ssa.Slot) ssa.Type {
	fn := l.unit.Function
	switch {
	case slot.Space == ssa.SpaceLocal && slot.Index >= 0 && slot.Index < len(l.layout.Kinds):
		return ssa.TypeOf(l.layout.Kinds[slot.Index])
	case slot.Space == ssa.SpaceGlobal:
		return ssa.TypeRef
	case slot.Space == ssa.SpaceUpval && slot.Index >= 0 && slot.Index < len(fn.Captures):
		return ssa.TypeOf(fn.Captures[slot.Index].Kind())
	}
	return 0
}

// Word implements Driver.
func (l *lowering) Word(v ssa.Value) (uint64, bool) {
	return l.def(v).Const, l.known(v)
}

// Object implements Driver.
func (l *lowering) Object(v ssa.Value) (transform.Object, bool) {
	word, ok := l.Word(v)
	if !ok || l.Type(v) != ssa.TypeRef || types.Boxed(word).Kind() != types.KindRef {
		return transform.Object{}, false
	}
	o, ok := l.unit.Module.Objects[types.Boxed(word).Ref()]
	return o, ok
}

// Declared implements Driver.
func (l *lowering) Declared(index int) types.Type {
	if index >= len(l.unit.Module.Types) {
		return nil
	}
	return l.unit.Module.Types[index]
}

// Fuse implements Driver.
func (l *lowering) Fuse(v ssa.Value) bool {
	return v == l.fuse
}

// Later implements Driver.
func (l *lowering) Later(emit func()) {
	op := l.op
	l.later = append(l.later, func() {
		l.op = op
		emit()
	})
}

// Succ returns block's successors in arrange's visiting order.
func (g laid) Succ(block int) []int {
	return g.succs[block]
}

// Type implements Driver.
func (l *lowering) Type(v ssa.Value) ssa.Type {
	return l.f.Type(v)
}

// newLowering rejects shapes the backend does not lower.
func newLowering(manager *pass.Manager, f *ssa.Function, u Unit, m Machine) (*lowering, error) {
	if f.Len() == 0 {
		return nil, fmt.Errorf("%w: function shape", ErrUnsupported)
	}
	params := f.Block(0).Params
	if !u.OSR && len(params) > 0 {
		return nil, fmt.Errorf("%w: entry parameters", ErrUnsupported)
	}
	if slices.ContainsFunc(params, func(p ssa.Value) bool { return f.Type(p) == ssa.TypeI64 }) {
		return nil, fmt.Errorf("%w: OSR i64 operand", ErrUnsupported)
	}
	facts, err := newFacts(manager, f)
	if err != nil {
		return nil, err
	}
	l := &lowering{
		facts: facts, manager: manager, unit: u, marks: u.Marks, m: m, inline: map[ssa.Value]bool{}, a: asm.New(m.Arch()), layout: newLayout(f, u),
		labels: make([]asm.Label, f.Len()), prefix: u.OSR && f.Entry().IP == 0 && slices.Max(facts.weights) > 0 && !heads(u.Function, 0), tmp: int32(f.Values()) + 4,
	}
	if l.marks == nil {
		l.marks = &atomic.Uint64{}
	}
	ops := 0
	for b := range f.Len() {
		ops += len(f.Block(b).Operations)
	}
	l.a.Grow(rowsPerOp * ops)
	l.a.Reserve(m.Reserve()...)
	l.a.ReserveSlots(len(l.homes))
	return l, nil
}

// worth is the Worth of the emitted code, rounded up.
func (l *lowering) worth() int64 {
	var units, loops int64
	for _, w := range l.weights {
		if w > 0 {
			units, loops = units+w, loops+1
		}
	}
	return 1 + units + (jit.PriceCall*(int64(len(l.returns))+loops)+jit.Scale-1)/jit.Scale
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
	} else {
		out.exit.Returns, _ = l.gives(results)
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

// hand places a stub of kind k that hands word to the interpreter in
// Context.Results[0].
func (l *lowering) hand(k jit.Kind, word asm.VReg) (exit, resume asm.Label) {
	id := l.exit(k)
	l.outlets[id].words = []asm.VReg{word}
	return l.stub(id)
}

// stub places the stub of exit id, which continues at resume, where its caller
// binds.
func (l *lowering) stub(id int) (exit, resume asm.Label) {
	s := stub{label: l.a.Label(), id: id, resume: l.a.Label()}
	l.stubs = append(l.stubs, s)
	return s.label, s.resume
}

// function emits every row: the blocks, then what they left to come out of
// line, then the stubs Go enters by.
func (l *lowering) function() (enter, restore asm.Label) {
	for _, block := range l.order {
		l.labels[block] = l.a.Label()
	}
	l.args = make([]asm.VReg, len(l.layout.Arguments))
	for i, k := range l.layout.Arguments {
		l.args[i] = l.fresh(ssa.TypeOf(k))
	}
	l.m.Prologue(l.a, l, l.layout, l.args)
	l.preload()
	for i, block := range l.order {
		next := l.a.Label()
		if i+1 < len(l.order) {
			next = l.labels[l.order[i+1]]
		}
		if l.emit(block, next); l.err != nil {
			return enter, restore
		}
		l.args = nil
	}
	for _, e := range l.edges {
		l.a.Bind(e.label)
		l.shuffle(e.moves)
		l.jump(l.labels[e.block])
	}
	for _, emit := range l.later {
		emit()
	}
	for _, s := range l.stubs {
		l.a.Bind(s.label)
		l.leave(s.id)
		l.jump(s.resume)
	}
	l.m.Epilogue()
	enter, restore = l.m.Enter(), l.a.Label()
	if slices.ContainsFunc(l.points, func(p *point) bool { return p.Rewinds }) {
		restore = l.m.Restore()
	}
	return enter, restore
}

// jump branches to label from stub code, whose next row is never label.
func (l *lowering) jump(label asm.Label) {
	next := l.a.Label()
	l.m.Branch(ssa.Terminator{Term: ssa.TermJump}, []asm.Label{label}, next)
	l.a.Bind(next)
}

// preload loads block 0's parameters from the operand-stack slots the
// interpreter left them at: past the function's own slots, bottom first, boxed
// as OpLoad unboxes a slot.
func (l *lowering) preload() {
	for i, p := range l.f.Block(0).Params {
		l.m.Lower(ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Space: ssa.SpaceLocal, Index: len(l.layout.Kinds) + i}, Results: []ssa.Value{p}})
	}
}

// emit emits block, which falls through to next. A loop header spends the work
// of an iteration at its first state.
func (l *lowering) emit(block int, next asm.Label) {
	b := l.f.Block(block)
	l.a.Bind(l.labels[block])
	l.block, l.fuse = block, l.fused(b)
	weight := l.weights[block]
	for at, op := range b.Operations {
		l.op, l.at, l.boxes = op, at, nil
		if weight > 0 && op.State != ssa.NoValue {
			safepoint, resume := l.Safepoint()
			l.m.Budget(safepoint, weight)
			l.a.Bind(resume)
			weight = 0
		}
		if l.operation(op); l.err != nil {
			return
		}
	}
	if weight > 0 {
		l.fail(fmt.Errorf("%w: loop header %d without state", ErrUnsupported, block))
		return
	}
	l.op, l.boxes = ssa.Operation{State: b.Terminator.State}, nil
	l.terminator(b.Terminator, next)
}

// terminator lowers t, which falls through to next.
func (l *lowering) terminator(t ssa.Terminator, next asm.Label) {
	l.guarded(t.Args...)
	falls := false
	switch t.Term {
	case ssa.TermReturn:
		l.unowned(t)
		l.m.Return(t)
	case ssa.TermComplete:
		l.m.Return(t)
	case ssa.TermUnreachable:
		// The trap before it leaves native code and never returns to it.
	case ssa.TermExit:
		id := l.exit(jit.ExitDeopt)
		l.outlets[id].exit.Class = jit.ClassDeopt
		if t.Fallback {
			l.outlets[id].exit.Class = jit.ClassFallback
		}
		l.leave(id)
	default:
		falls = l.branch(t, next)
	}
	if !falls {
		l.refute()
	}
}

// branch lowers t, a terminator with edges, and reports whether it falls
// through to next. An edge that moves values gets a stub of its own when t has
// several, so the branch itself never moves anything.
func (l *lowering) branch(t ssa.Terminator, next asm.Label) bool {
	edges, targets := make([]edge, len(t.Edges)), make([]asm.Label, len(t.Edges))
	moved := false
	for i, e := range t.Edges {
		l.guarded(e.Args...)
		edges[i] = edge{label: l.labels[e.Block], block: e.Block, moves: l.pair(e.Args, l.f.Block(e.Block).Params)}
		moved = moved || len(edges[i].moves) > 0
	}
	switch {
	case len(edges) == 1:
		l.shuffle(edges[0].moves)
	case moved:
		for i := range edges {
			edges[i].label = l.a.Label()
		}
		l.edges = append(l.edges, edges...)
	}
	for i, e := range edges {
		targets[i] = e.label
	}
	l.m.Branch(t, targets, next)
	return slices.Contains(targets, next)
}

func (l *lowering) pair(args, params []ssa.Value) []move {
	var moves []move
	for i, arg := range args {
		if dst, src := l.Reg(params[i]), l.Reg(arg); dst != src {
			moves = append(moves, move{dst: dst, src: src})
		}
	}
	return moves
}

// shuffle emits moves as one parallel move: a destination is written only
// once no pending move reads it, and a cycle is broken through a scratch
// register of the bank and width it passes through. It consumes moves.
func (l *lowering) shuffle(pending []move) {
	for len(pending) > 0 {
		i := slices.IndexFunc(pending, func(p move) bool {
			return !slices.ContainsFunc(pending, func(q move) bool { return q.src == p.dst })
		})
		if i < 0 {
			src := pending[0].src
			tmp := l.scratch(src)
			l.m.Move(tmp, src)
			for j := range pending {
				if pending[j].src == src {
					pending[j].src = tmp
				}
			}
			continue
		}
		l.m.Move(pending[i].dst, pending[i].src)
		pending = slices.Delete(pending, i, i+1)
	}
}

// scratch is a register no SSA value names, one per bank and width.
func (l *lowering) scratch(like asm.VReg) asm.VReg {
	id := int32(l.f.Values())
	if like.Type() == asm.RegTypeFloat {
		id += 2
	}
	if like.Width() == asm.Width64 {
		id++
	}
	return asm.NewVReg(id, like.Type(), like.Width())
}

// refute emits the pending deopt stubs where no row falls through into them.
func (l *lowering) refute() {
	for _, s := range l.deopts {
		l.a.Bind(s.label)
		l.leave(s.id)
	}
	l.deopts = nil
}

// leave leaves native code through exit id: it loads the constants the map
// names, saves the deferred values, and loads the exit's results on resume.
func (l *lowering) leave(id int) {
	out := &l.outlets[id]
	var loaded []place
	for _, p := range out.places {
		if p.reg == (asm.VReg{}) {
			p.reg = l.load(p.v)
			loaded = append(loaded, p)
		}
	}
	out.places = append(slices.DeleteFunc(out.places, func(p place) bool { return p.reg == asm.VReg{} }), loaded...)
	for _, save := range out.saves {
		l.m.Spill(l.Reg(save.v), save.slot)
	}
	l.m.Exit(id, out.exit.Kind, out.words, l.live(id))
	if len(out.results) > 0 {
		l.m.Results(out.results)
	}
}

// exit records the map of an exit of kind k at the current operation's state.
//
//lighthouse:disable-next-line design/coupling -- the one place that turns an SSA state into an exit map: every lowering that can leave calls it
func (l *lowering) exit(k jit.Kind) int {
	id := len(l.outlets)
	e := &jit.Exit{Kind: k}
	l.outlets = append(l.outlets, outlet{exit: e})
	if k == jit.ExitRelease {
		return id
	}
	frame, ok := l.frame(l.op.State)
	if !ok {
		l.fail(fmt.Errorf("%w: %s exits without a state", ErrUnsupported, l.op.Op))
		return id
	}
	e.Frame = jit.Frame{Address: frame.Address, IP: frame.IP, Returns: frame.Returns}
	l.outside(k)
	stack := frame.Stack
	switch k {
	case jit.ExitSuspend:
		return id
	case jit.ExitCall:
		stack = stack[:len(stack)-len(l.op.Args)]
		e.Frame.IP += l.inst(frame).Width()
	case jit.ExitResume:
		stack = stack[:len(stack)-len(l.op.Args)]
	case jit.ExitDeopt, jit.ExitSafepoint:
		e.Frame.Boxes = l.boxes
	case jit.ExitBridge:
		if !l.performs(frame) {
			l.fail(fmt.Errorf("%w: bridge of %s at ip %d", ErrInlined, l.op.Op, frame.IP))
			return id
		}
		e.Draws = l.op.Code == instr.ARRAY_SLICE && l.op.Shape.Form == ssa.FormArray
	}
	l.operands(id, stack)
	l.locals(id, frame.Locals)
	if k == jit.ExitBridge {
		l.serves(id, l.inst(frame).Opcode())
	}
	return id
}

// outside refuses an exit the prefix of an OSR unit takes on every run: one
// outside every loop, when the unit starts before its loop. A reference
// comparison or change of form bridges only for some operands, so its bridge
// is no such exit.
func (l *lowering) outside(k jit.Kind) {
	rare := k == jit.ExitBridge && (l.op.Op == ssa.OpRefCmp || l.op.Op == ssa.OpRefToValue || l.op.Op == ssa.OpRefToPointer)
	if l.prefix && l.loops[l.block] == nil && !rare && (k == jit.ExitBridge || k == jit.ExitBox) {
		l.fail(fmt.Errorf("%w: prefix %s exit outside every loop", ErrUnsupported, k))
	}
}

// performs reports whether the instruction at frame is the one the current
// operation comes from: the interpreter serves the instruction there.
func (l *lowering) performs(frame ssa.Frame) bool {
	if frame.IP >= len(l.code(frame.Address)) || !transform.Performs(l.f, l.op, l.inst(frame).Opcode()) {
		return false
	}
	switch l.op.Op {
	case ssa.OpStructNewDefault, ssa.OpArrayNewDefault, ssa.OpRefTest, ssa.OpRefCast:
		return l.inst(frame).Operand(0) == uint64(l.op.Shape.Index)
	}
	return true
}

// serves states what the bridge id has the interpreter perform: code, over the
// operation's operands and for its results.
func (l *lowering) serves(id int, code instr.Opcode) {
	out := &l.outlets[id]
	out.exit.Code, out.exit.Pops = code, len(l.op.Args)
	out.exit.Results, out.results = l.gives(l.op.Results)
	out.exit.Adopts = transform.Adopts(code, len(l.op.Args), out.exit.Results)
}

// operands maps the operand stack of exit id.
func (l *lowering) operands(id int, stack []ssa.Operand) {
	if len(stack) == 0 {
		return
	}
	f := &l.outlets[id].exit.Frame
	f.Stack = make([]jit.Operand, len(stack))
	for j, o := range stack {
		f.Stack[j].Owned = o.Owned
		l.place(id, &f.Stack[j].Value, o.Value)
	}
}

// locals maps the locals of exit id. A value only a deopt or a bridge reads is
// saved in its home by the stub, so it takes no register across the operation.
func (l *lowering) locals(id int, locals []ssa.Local) {
	if len(locals) == 0 {
		return
	}
	e := l.outlets[id].exit
	e.Frame.Locals = make([]jit.Local, len(locals))
	for j, local := range locals {
		to := &e.Frame.Locals[j]
		to.Index = local.Index
		switch e.Kind {
		case jit.ExitCall, jit.ExitResume, jit.ExitSafepoint:
			l.place(id, &to.Value, local.Value)
			continue
		}
		if slices.Contains(l.op.Args, local.Value) {
			l.place(id, &to.Value, local.Value)
			continue
		}
		slot := l.homes[local.Index]
		l.guarded(local.Value)
		to.Value = jit.Value{Kind: l.Type(local.Value).Kind(), Loc: asm.Loc{Slot: slot, Spilled: true}}
		l.outlets[id].saves = append(l.outlets[id].saves, save{v: local.Value, slot: slot})
	}
}

// place maps v, which exit id names, to to. A constant loaded at each use is
// loaded by the stub, but once, before the branch, for a call, whose map is
// read with no stub run.
func (l *lowering) place(id int, to *jit.Value, v ssa.Value) {
	l.guarded(v)
	to.Kind = l.Type(v).Kind()
	out := &l.outlets[id]
	p := place{to: to, v: v}
	switch i := slices.IndexFunc(out.places, func(p place) bool { return p.v == v }); {
	case !l.uses[v].remat:
		p.reg = l.Reg(v)
	case out.exit.Kind != jit.ExitCall:
	case i >= 0:
		p.reg = out.places[i].reg
	default:
		p.reg = l.load(v)
	}
	out.places = append(out.places, p)
}

// live are the registers the map of exit id names.
func (l *lowering) live(id int) []asm.VReg {
	var regs []asm.VReg
	for _, p := range l.outlets[id].places {
		if !slices.Contains(regs, p.reg) {
			regs = append(regs, p.reg)
		}
	}
	return regs
}

// gives are the kinds and registers of values, nil for none.
func (l *lowering) gives(values []ssa.Value) (kinds []types.Kind, regs []asm.VReg) {
	for _, v := range values {
		kinds, regs = append(kinds, l.Type(v).Kind()), append(regs, l.Reg(v))
	}
	return kinds, regs
}

// operation lowers op: a constant loaded at its uses takes no rows, and a
// parameter still in its register is read there.
func (l *lowering) operation(op ssa.Operation) {
	switch op.Op {
	case ssa.OpState:
		return
	case ssa.OpConst:
		if l.uses[op.Results[0]].remat {
			return
		}
	case ssa.OpLoad:
		if arg := l.argument(op.Slot); arg != nil {
			l.m.Move(l.Reg(op.Results[0]), *arg)
			if l.Type(op.Results[0]) == ssa.TypeI64 {
				l.inline[op.Results[0]] = true
			}
			return
		}
	case ssa.OpStore:
		l.guarded(op.Args...)
		if arg := l.argument(op.Slot); arg != nil {
			*arg = asm.VReg{}
		}
	case ssa.OpGuardKind:
		if l.inline[op.Args[0]] {
			l.m.Move(l.Reg(op.Results[0]), l.Reg(op.Args[0]))
			return
		}
		if l.Type(op.Args[0]) != ssa.TypeRef && l.def(op.Args[0]).Op != ssa.OpLoad {
			l.fail(fmt.Errorf("%w: guard.kind of raw int", ErrUnsupported))
			return
		}
	default:
		l.guarded(op.Args...)
	}
	l.m.Lower(op)
}

// argument is the register that still holds the parameter in slot, nil when
// none does (see args).
func (l *lowering) argument(slot ssa.Slot) *asm.VReg {
	if slot.Space != ssa.SpaceLocal || slot.Base != 0 || slot.Index < 0 || slot.Index >= len(l.args) || l.args[slot.Index] == (asm.VReg{}) {
		return nil
	}
	return &l.args[slot.Index]
}

// guarded rejects an i64 slot word no guard.kind unboxed yet.
func (l *lowering) guarded(values ...ssa.Value) {
	for _, v := range values {
		if l.Type(v) == ssa.TypeI64 && l.def(v).Op == ssa.OpLoad {
			l.fail(fmt.Errorf("%w: unguarded i64 slot word v%d", ErrUnsupported, v))
		}
	}
}

// unowned rejects owned values the native return path would not release.
func (l *lowering) unowned(t ssa.Terminator) {
	frame, _ := l.frame(t.State)
	for _, o := range frame.Stack[:max(len(frame.Stack)-len(t.Args), 0)] {
		if o.Owned {
			l.fail(fmt.Errorf("%w: return over owned v%d", ErrUnsupported, o.Value))
		}
	}
}

// load loads the constant v into a fresh register.
func (l *lowering) load(v ssa.Value) asm.VReg {
	reg := l.fresh(l.Type(v))
	l.m.Const(reg, l.def(v).Const)
	return reg
}

// fresh returns an unshared register of type t.
func (l *lowering) fresh(t ssa.Type) asm.VReg {
	id := l.tmp
	l.tmp++
	return vreg(id, t)
}

// fail records the first error, and reports false.
func (l *lowering) fail(err error) bool {
	if l.err == nil {
		l.err = err
	}
	return false
}

// exits are the exit maps, every value where the allocator put it.
func (l *lowering) exits() ([]jit.Exit, error) {
	exits := make([]jit.Exit, len(l.outlets))
	for id, o := range l.outlets {
		for _, p := range o.places {
			loc, ok := l.a.Loc(p.reg)
			if !ok {
				return nil, fmt.Errorf("%w: exit %d names v%d with no location", ErrUnsupported, id, p.reg.ID())
			}
			p.to.Loc = loc
		}
		exits[id] = *o.exit
	}
	return exits, nil
}

// callSites are the native calls by return address.
func (l *lowering) callSites() ([]jit.CallSite, error) {
	sites := make([]jit.CallSite, len(l.returns))
	for i, r := range l.returns {
		offset, ok := l.a.Offset(r.label)
		if !ok {
			return nil, fmt.Errorf("%w: unresolved return of exit %d", ErrUnsupported, r.id)
		}
		sites[i] = jit.CallSite{Offset: offset, Exit: r.id}
	}
	slices.SortFunc(sites, func(a, b jit.CallSite) int { return a.Offset - b.Offset })
	return sites, nil
}

// point records the Point of the current operation, a call or a SUSPEND that
// continues at back with the values delivered; nil when native code cannot
// write it: in a unit that reads upvals, with a raw i64 among its values, which
// an unwind would have to box on the heap, or a borrowed reference among them,
// which the image would not own. It has no rewind entry while an i64 parameter
// is still current in its register, since the parameter's slot may hold a heap
// cell its raw reload would misread.
func (l *lowering) point(back asm.Label, delivered []ssa.Value) *Point {
	frame, _ := l.frame(l.op.State)
	if l.layout.Upvals || frame.Address != l.unit.Address {
		return nil
	}
	below := frame.Stack[:len(frame.Stack)-len(l.op.Args)]
	reloads := slices.Clone(delivered)
	for _, o := range below {
		if l.Type(o.Value) == ssa.TypeI64 || !o.Owned && l.Type(o.Value) == ssa.TypeRef {
			return nil
		}
		reloads = append(reloads, o.Value)
	}
	for _, local := range frame.Locals {
		if l.Type(local.Value) == ssa.TypeI64 {
			return nil
		}
		reloads = append(reloads, local.Value)
	}
	p := &Point{
		IP: frame.IP + l.inst(frame).Width(), Base: l.base(frame, len(l.op.Args)),
		Stack: below, Locals: frame.Locals, Params: slices.Clone(l.args), Entry: l.a.Label(), Pad: l.a.Label(), Rewinds: true,
	}
	for i, r := range l.args {
		if r != (asm.VReg{}) && l.layout.Arguments[i].Repr() == types.KindI64 {
			p.Rewinds = false
		}
	}
	known := slices.Concat(reloads, l.op.Results)
	for v := range l.before(l.manager.Get(live, l.f)[l.block], l.block, l.at+1) {
		switch {
		case slices.Contains(known, v) || l.Type(v) == ssa.TypeState || l.uses[v].remat:
		case l.known(v):
			p.Consts = append(p.Consts, v)
		default:
			p.Rewinds = false
		}
	}
	slices.Sort(p.Consts)
	// A mark is never reused: past the last one, a point has none.
	if n := l.marks.Add(1); n <= math.MaxUint32 {
		p.Mark = uint32(n)
	}
	p.Rewinds = p.Rewinds && p.Mark != 0
	l.points = append(l.points, &point{Point: p, back: back, reloads: append(reloads, p.Consts...)})
	return p
}

// base is the slot of the lowest of the n topmost operands of frame.
func (l *lowering) base(frame ssa.Frame, n int) int {
	return len(l.layout.Kinds) + len(frame.Stack) - n
}

// inst is the instruction frame resumes at.
func (l *lowering) inst(frame ssa.Frame) instr.Instruction {
	return instr.Instruction(l.code(frame.Address)[frame.IP:])
}

// code returns the bytecode of the function at address: the unit's own, or
// that of a member inlined into it.
func (l *lowering) code(address int) []byte {
	if member := l.unit.Module.Objects[address].Function; address != l.unit.Address && member != nil {
		return member.Code
	}
	return l.unit.Function.Code
}

// known reports whether v is a constant.
func (l *lowering) known(v ssa.Value) bool {
	return len(l.def(v).Results) > 0 && l.def(v).Op == ssa.OpConst
}

// rewinds resolves the rewind entries of points a resumption can enter: one
// whose return reads only values its entry reloads, by the rows' own
// liveness, which also sees the registers the machine holds outside SSA.
func (l *lowering) rewinds() ([]jit.Rewind, error) {
	points := slices.DeleteFunc(l.points, func(p *point) bool { return !p.Rewinds })
	labels := make([]asm.Label, len(points))
	for i, p := range points {
		labels[i] = p.back
	}
	var entries []jit.Rewind
	for i, read := range l.a.Live(labels...) {
		p := points[i]
		reloads := slices.Clone(p.Params)
		for _, v := range p.reloads {
			reloads = append(reloads, l.Reg(v))
		}
		if slices.ContainsFunc(read, func(r asm.VReg) bool { return !slices.Contains(reloads, r) }) {
			continue
		}
		offset, ok := l.a.Offset(p.Entry)
		if !ok {
			return nil, fmt.Errorf("%w: unresolved rewind entry at ip %d", ErrUnsupported, p.IP)
		}
		entries = append(entries, jit.Rewind{Mark: p.Mark, IP: p.IP, Offset: offset})
	}
	return entries, nil
}

func newFacts(manager *pass.Manager, f *ssa.Function) (facts, error) {
	loops, weights := weigh(f, manager.Get(ssa.Loops, f))
	homes, err := homes(f)
	return facts{
		f: f, order: arrange(f, loops), loops: loops, weights: weights,
		defs: manager.Get(ssa.Definitions, f), uses: count(f, loops), homes: homes,
	}, err
}

// fused is the condition of the TermBrIf ending b when b's last operation
// defines it and nothing else uses it.
func (f *facts) fused(b ssa.Block) ssa.Value {
	n := len(b.Operations)
	if n == 0 || b.Terminator.Term != ssa.TermBrIf {
		return ssa.NoValue
	}
	if results := b.Operations[n-1].Results; len(results) == 1 && results[0] == b.Terminator.Args[0] && f.uses[results[0]].count == 1 {
		return results[0]
	}
	return ssa.NoValue
}

// frame is the innermost frame of state, and false when state is none.
func (f *facts) frame(state ssa.Value) (ssa.Frame, bool) {
	frames := f.def(state).Frames
	if len(frames) == 0 {
		return ssa.Frame{}, false
	}
	return frames[len(frames)-1], true
}

// before returns the values live before operation at of block, given those live
// out of the block: an operation reads its arguments and, through its deopt
// state, every value the state's frames name.
func (f *facts) before(out map[ssa.Value]bool, block, at int) map[ssa.Value]bool {
	b, live := f.f.Block(block), maps.Clone(out)
	read := func(values []ssa.Value) {
		for _, v := range values {
			live[v] = true
			if f.f.Type(v) == ssa.TypeState {
				for _, held := range f.def(v).Uses() {
					live[held] = true
				}
			}
		}
	}
	read(b.Terminator.Uses())
	for _, op := range slices.Backward(b.Operations[at:]) {
		for _, v := range op.Results {
			delete(live, v)
		}
		read(op.Uses())
	}
	return live
}

// def is the operation that defines v, the zero one when none does.
func (f *facts) def(v ssa.Value) ssa.Operation {
	if v < 0 || int(v) >= len(f.defs) || f.defs[v].Index < 0 || f.defs[v].Block < 0 {
		return ssa.Operation{}
	}
	return f.f.Block(f.defs[v].Block).Operations[f.defs[v].Index]
}

// weigh returns the body of each block's innermost loop and the work units an
// iteration of the loop each block heads spends, 0 for a block that heads none.
func weigh(f *ssa.Function, loops []graph.Loop) ([]map[int]bool, []int64) {
	inner, weights := make([]map[int]bool, f.Len()), make([]int64, f.Len())
	for _, loop := range loops {
		ops := 0
		for block := range loop.Body {
			if inner[block] != nil {
				continue
			}
			inner[block] = loop.Body
			for _, op := range f.Block(block).Operations {
				if op.Op != ssa.OpState && op.Op != ssa.OpConst {
					ops++
				}
			}
		}
		weights[loop.Header] = int64(max((ops+grain-1)/grain, 1))
	}
	return inner, weights
}

// count returns how f reads each value, and which constants to load at each use:
// a scalar or ref one when f has a call and no loop block uses it, as a loop
// keeps its constants in registers, and an integer zero only compared with,
// which the machine encodes as an immediate and never loads.
func count(f *ssa.Function, loops []map[int]bool) []use {
	uses, calls := make([]use, f.Values()), false
	read := func(block int, args []ssa.Value, compared bool) {
		for i, v := range args {
			u := &uses[v]
			u.count++
			u.compared = u.compared || compared && i == 1
			u.loaded = u.loaded || !compared || i != 1
			u.looped = u.looped || loops[block] != nil
		}
	}
	for id := range f.Len() {
		b := f.Block(id)
		for _, op := range b.Operations {
			calls = calls || op.Op == ssa.OpCall
			read(id, op.Args, op.Op == ssa.OpIntCmp)
			for _, frame := range op.Frames {
				for _, o := range frame.Stack {
					uses[o.Value].count++
				}
				for _, local := range frame.Locals {
					uses[local.Value].count++
				}
			}
		}
		read(id, b.Terminator.Args, false)
		for _, e := range b.Terminator.Edges {
			read(id, e.Args, false)
		}
	}
	for id := range f.Len() {
		for _, op := range f.Block(id).Operations {
			if op.Op != ssa.OpConst {
				continue
			}
			u, t := &uses[op.Results[0]], f.Type(op.Results[0])
			float := t == ssa.TypeF32 || t == ssa.TypeF64
			zero := op.Const == 0 && u.compared && !u.loaded && !float && t != ssa.TypeRef
			u.remat = zero || calls && !u.looped && !float
		}
	}
	return uses
}

// homes numbers the locals of the deopt states of f in the order they appear.
func homes(f *ssa.Function) (map[int]int, error) {
	homes := map[int]int{}
	for id := range f.Len() {
		for _, op := range f.Block(id).Operations {
			for _, frame := range op.Frames {
				if frame.Base != 0 && len(frame.Locals) > 0 {
					return nil, fmt.Errorf("%w: outer-frame deopt", ErrUnsupported)
				}
				for _, local := range frame.Locals {
					if _, ok := homes[local.Index]; !ok {
						homes[local.Index] = len(homes)
					}
				}
			}
		}
	}
	return homes, nil
}

// arrange orders f's blocks for lowering: a reverse postorder in which a
// two-way branch falls through, when it can, to the successor that stays in
// its innermost loop, whichever polarity the branch tests. Reverse postorder
// places the last successor a walk visits right after its block, so the walk
// visits that successor last.
func arrange(f *ssa.Function, loops []map[int]bool) []int {
	succs := make([][]int, f.Len())
	for block := range succs {
		succ := f.Succ(block)
		loop := loops[block]
		if f.Block(block).Terminator.Term == ssa.TermBrIf && len(succ) == 2 && loop != nil && loop[succ[0]] && !loop[succ[1]] {
			succ = []int{succ[1], succ[0]}
		}
		succs[block] = succ
	}
	return graph.Order(laid{f, succs})
}

// newLayout is the shape of f. Every slot is a live local at an OSR header, not
// just the params the function was called with: the prologue starts none.
func newLayout(f *ssa.Function, u Unit) Layout {
	l := Layout{Address: u.Address, OSR: u.OSR, Kinds: u.Function.Slots(), Registers: registers(u.Function), Ints: true, Continuation: u.Continuation}
	if !u.OSR {
		l.Zeros, l.Arguments, l.Borrows = types.Zeros(u.Function.Locals), arguments(u.Function), transform.Borrows(u.Function)
	}
	for v := range f.Values() {
		t := f.Type(ssa.Value(v))
		l.Ints = l.Ints && t != ssa.TypeF32 && t != ssa.TypeF64
	}
	for id := range f.Len() {
		for _, op := range f.Block(id).Operations {
			l.Upvals = l.Upvals || (op.Op == ssa.OpLoad || op.Op == ssa.OpStore) && op.Slot.Space == ssa.SpaceUpval
		}
	}
	return l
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

// heads reports whether a loop of fn starts at ip.
func heads(fn *types.Function, ip int) bool {
	g, err := cfg.New(fn.Code, fn.Handlers)
	return err == nil && slices.Contains(g.Headers(), ip)
}

// vreg is register id typed by t's static representation: its bank and
// width.
func vreg(id int32, t ssa.Type) asm.VReg {
	switch t {
	case ssa.TypeI1, ssa.TypeI8, ssa.TypeI32:
		return asm.NewVReg(id, asm.RegTypeInt, asm.Width32)
	case ssa.TypeI64, ssa.TypeRef:
		return asm.NewVReg(id, asm.RegTypeInt, asm.Width64)
	case ssa.TypeF32:
		return asm.NewVReg(id, asm.RegTypeFloat, asm.Width32)
	case ssa.TypeF64:
		return asm.NewVReg(id, asm.RegTypeFloat, asm.Width64)
	default:
		return asm.VReg{}
	}
}

// completion is the value count a return from f's own TermComplete
// leaves, 0 when f never completes (an ordinary function's RETURN count
// comes from its own Typ.Returns instead).
func completion(f *ssa.Function) int {
	for id := range f.Len() {
		if t := f.Block(id).Terminator; t.Term == ssa.TermComplete {
			return len(t.Args)
		}
	}
	return 0
}
