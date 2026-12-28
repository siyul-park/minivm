// Package compile lowers SSA functions to native code through a target Machine.
package compile

import (
	"fmt"
	"slices"
	"sync/atomic"

	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/cfg"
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

// rowsPerOp is how many instruction rows an operation lowers to, to presize
// the assembler with.
const rowsPerOp = 8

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
		Bytes: code, Results: completion(f),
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
	if out.Sites, err = l.sites(); err != nil {
		return jit.Assembly{}, err
	}
	out.Entries, err = l.entries()
	return out, err
}

// Reg implements Site.
func (l *lowering) Reg(v ssa.Value) asm.VReg {
	if l.uses[v].remat {
		return l.load(v)
	}
	return vreg(int32(v), l.Type(v))
}

// Slot implements Site.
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

// Word implements Site.
func (l *lowering) Word(v ssa.Value) (uint64, bool) {
	return l.def(v).Const, l.known(v)
}

// Object implements Site.
func (l *lowering) Object(v ssa.Value) (transform.Object, bool) {
	word, ok := l.Word(v)
	if !ok || l.Type(v) != ssa.TypeRef || types.Boxed(word).Kind() != types.KindRef {
		return transform.Object{}, false
	}
	o, ok := l.unit.Module.Objects[types.Boxed(word).Ref()]
	return o, ok
}

// Declared implements Site.
func (l *lowering) Declared(index int) types.Type {
	if index >= len(l.unit.Module.Types) {
		return nil
	}
	return l.unit.Module.Types[index]
}

// Fuse implements Site.
func (l *lowering) Fuse(v ssa.Value) bool {
	return v == l.fuse
}

// Later implements Site.
func (l *lowering) Later(emit func()) {
	op := l.op
	l.later = append(l.later, func() {
		l.op = op
		emit()
	})
}

// Type implements Site.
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
		facts: facts, manager: manager, unit: u, marks: u.Marks, m: m, a: asm.New(m.Arch()), layout: newLayout(f, u),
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
				l.inlined(op.Results[0])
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

func (l *lowering) inlined(v ssa.Value) {
	if l.inline == nil {
		l.inline = map[ssa.Value]bool{}
	}
	l.inline[v] = true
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

// known reports whether v is a constant.
func (l *lowering) known(v ssa.Value) bool {
	return len(l.def(v).Results) > 0 && l.def(v).Op == ssa.OpConst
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

// sites are the native calls by return address.
func (l *lowering) sites() ([]jit.Site, error) {
	sites := make([]jit.Site, len(l.returns))
	for i, r := range l.returns {
		offset, ok := l.a.Offset(r.label)
		if !ok {
			return nil, fmt.Errorf("%w: unresolved return of exit %d", ErrUnsupported, r.id)
		}
		sites[i] = jit.Site{Offset: offset, Exit: r.id}
	}
	slices.SortFunc(sites, func(a, b jit.Site) int { return a.Offset - b.Offset })
	return sites, nil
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
