package compile

import (
	"fmt"
	"slices"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/types"
)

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

// Deopt implements Site: the stub comes after the next terminator that does
// not fall through, near the checks that take it, so the values its map names
// stay live only that far.
func (l *lowering) Deopt(class jit.Class) asm.Label {
	id := l.exit(jit.ExitDeopt)
	l.outlets[id].exit.Class = class
	s := stub{label: l.a.Label(), id: id}
	l.deopts = append(l.deopts, s)
	return s.label
}

// Bridge implements Site.
func (l *lowering) Bridge() (exit, resume asm.Label) {
	return l.stub(l.exit(jit.ExitBridge))
}

// Safepoint implements Site.
func (l *lowering) Safepoint() (exit, resume asm.Label) {
	return l.stub(l.exit(jit.ExitSafepoint))
}

// Release implements Site.
func (l *lowering) Release(ref asm.VReg) (exit, resume asm.Label) {
	return l.hand(jit.ExitRelease, ref)
}

// Box implements Site.
func (l *lowering) Box(word asm.VReg, made ...int) (exit, resume asm.Label) {
	exit, resume = l.hand(jit.ExitBox, word)
	l.outlets[len(l.outlets)-1].exit.Frame.Boxes = slices.Clone(made)
	return exit, resume
}

// Prepare implements Site.
func (l *lowering) Prepare(cont asm.VReg) (exit, resume asm.Label) {
	return l.hand(jit.ExitSuspend, cont)
}

// Serve implements Site.
func (l *lowering) Serve() {
	if op := l.op.Op; op != ssa.OpExec && (!op.Data() || op == ssa.OpCall) {
		l.fail(fmt.Errorf("%w: %s", ErrUnsupported, op))
		return
	}
	l.leave(l.exit(jit.ExitBridge))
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
	}
	l.operands(id, stack)
	l.locals(id, frame.Locals)
	if k == jit.ExitBridge {
		l.serves(id, l.inst(frame).Opcode())
	}
	return id
}

// outside refuses an exit the prefix of an OSR unit takes on every run: one
// outside every loop, when the unit starts before its loop.
func (l *lowering) outside(k jit.Kind) {
	if l.prefix && l.loops[l.block] == nil && (k == jit.ExitBridge || k == jit.ExitBox) {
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
