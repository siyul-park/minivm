// Package compile lowers SSA functions to native code through a target Machine.
package compile

import (
	"fmt"
	"maps"
	"slices"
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

type lowering struct {
	manager *pass.Manager
	f       *ssa.Function
	m       Machine
	a       *asm.Assembler
	fn      *types.Function
	address int
	// osr reports whether this unit is rooted at a loop header instead of
	// its function's own entry.
	osr   bool
	count bool
	// prologue is the layout Prologue and Enter were handed.
	prologue Layout
	// headers maps f's loop headers to the work units an iteration spends
	// (see work) and inner maps every block in a loop body to the body of its
	// innermost loop; gate rejects a bridge or box exit outside them (see
	// scan); block is the block being lowered.
	headers map[int]int64
	inner   []map[int]bool
	gate    bool
	block   int
	// upvals reports that f reads or writes its upvals.
	upvals       bool
	objects      transform.Objects
	tags         []*types.Tag
	continuation jit.ContinuationLayout
	states       map[ssa.Value]ssa.Operation
	consts       map[ssa.Value]uint64
	raw          map[ssa.Value]bool
	assumes      map[ssa.Value]bool
	homes        map[int]int
	// outlets hold one build state per exit, in exit id order; exit ids
	// index it instead of parallel slices.
	outlets []outlet
	// returns holds the label after each native call's branch with the exit id
	// of the caller's state there, resolved to Sites after Build.
	returns []returned
	// deopts holds the deopt stubs placed since the last terminator that
	// does not fall through, where deopt emits them.
	deopts []stub
	edges  []edge
	stubs  []stub
	err    error
	// enter is the Go entry stub Enter binds, resolved to a byte offset
	// after Build.
	enter asm.Label
	// restore is the Go entry's rewind stub Restore binds when restores: a
	// function with a rewind entry, which a suspended body may resume at.
	restore  asm.Label
	restores bool
	// remats holds each constant loaded at each use (see remat).
	remats map[ssa.Value]bool
	// tmp is the next one-use register id, past the SSA values and the four
	// ids scratch reserves.
	tmp int32
	// args holds each register-passed parameter's incoming value while it
	// still equals its slot: only during block 0, which runs once per
	// activation (see rotate), and until an OpStore to that slot. Cleared
	// entries and every later block read the slot instead.
	args []asm.VReg
	// param marks an OpLoad result that read a register-passed i64
	// parameter (see args): already the raw unboxed payload, so its
	// guard.kind moves instead of unboxing it.
	param map[ssa.Value]bool

	// uses counts each value's uses: operation, terminator, and edge
	// arguments, and the frames of every state.
	uses map[ssa.Value]int
	// fuse is the condition of the TermBrIf ending the block being lowered
	// when the block's last operation defines it and nothing else uses it.
	fuse ssa.Value

	// op is the operation or terminator being lowered, at index at of its
	// block's operations.
	op ssa.Operation
	at int

	// points are the call sites and SUSPENDs a native suspension may unwind
	// through, whose pads and rewind entries function emits out of line;
	// lives is f's liveness, built for the first.
	points []*point
	lives  []map[ssa.Value]bool
}

// point is a Point under construction: the operation it is at, and whether
// a resumption can rewind it, every value the code past it reads being one
// the rewind entry reloads.
type point struct {
	Point
	op      ssa.Operation
	rewinds bool
}

// outlet is one exit under construction: its published map plus the rows
// its stub still has to emit. memo is an ExitCall map's one register per
// remat constant; stalls holds remat constants materialized at the stub;
// words are the registers its stub stores to Context.Results, and results
// the registers a resumed exit loads from there.
type outlet struct {
	exit    *jit.Exit
	places  []place
	saves   []save
	stalls  []stall
	memo    map[ssa.Value]asm.VReg
	words   []asm.VReg
	results []asm.VReg
}

// place is where exit map value to lives in the rows: register reg.
type place struct {
	to  *jit.Value
	reg asm.VReg
}

type edge struct {
	label asm.Label
	block int
	moves []move
}

type move struct {
	dst, src asm.VReg
}

type stub struct {
	label  asm.Label
	id     int
	resume asm.Label
}

// returned is a native call's return label and its exit id.
type returned struct {
	label asm.Label
	exit  int
}

type save struct {
	v    ssa.Value
	slot int
}

// stall is an exit map entry for remat constant v, resolved at the stub.
type stall struct {
	to *jit.Value
	v  ssa.Value
}

// laid is f with the successors layout visits in its order.
type laid struct {
	*ssa.Function
	succs [][]int
}

// grain is the SSA operations of a loop body one work unit stands for,
// counting those that emit code (not a state or a constant). A jit.Ledger
// price is measured against the native time a short loop's back edge saves,
// so an iteration spends its innermost body's operations over grain, rounded
// up and at least one unit. Every arm of a branching body counts, though one
// runs. A host-calling function loop calibrates it: at Optimized, a body that
// native code runs faster than threaded despite the served call spends the
// call's price.
const grain = 16

// Lower emits code for f and its exit maps. address is the unit's own
// function address: a call to it is its own recursion. count requests its
// function-entry hotness counter. An OSR unit's block
// 0 may carry parameters, the operand stack the interpreter left at its
// header (transform.Translate roots there); Lower loads them itself (see
// preload) instead of rejecting them.
func Lower(manager *pass.Manager, f *ssa.Function, u Unit, m Machine) (jit.Assembly, error) {
	l, err := newLowering(manager, f, u, m)
	if err != nil {
		return jit.Assembly{}, err
	}
	if err := l.function(); err != nil {
		return jit.Assembly{}, err
	}
	code, err := l.a.Build()
	if err != nil {
		return jit.Assembly{}, err
	}
	entry, ok := l.a.Offset(l.enter)
	if !ok {
		return jit.Assembly{}, fmt.Errorf("%w: unresolved entry stub", ErrUnsupported)
	}
	restore := 0
	if l.restores {
		if restore, ok = l.a.Offset(l.restore); !ok {
			return jit.Assembly{}, fmt.Errorf("%w: unresolved restore stub", ErrUnsupported)
		}
	}
	entries, err := l.entries()
	if err != nil {
		return jit.Assembly{}, err
	}
	sites := make([]jit.Site, len(l.returns))
	for i, r := range l.returns {
		offset, ok := l.a.Offset(r.label)
		if !ok {
			return jit.Assembly{}, fmt.Errorf("%w: unresolved return of exit %d", ErrUnsupported, r.exit)
		}
		sites[i] = jit.Site{Offset: offset, Exit: r.exit}
	}
	slices.SortFunc(sites, func(a, b jit.Site) int { return a.Offset - b.Offset })
	exits := make([]jit.Exit, len(l.outlets))
	for id, o := range l.outlets {
		for _, p := range o.places {
			loc, ok := l.a.Loc(p.reg)
			if !ok {
				return jit.Assembly{}, fmt.Errorf("%w: exit %d names v%d with no location", ErrUnsupported, id, p.reg.ID())
			}
			p.to.Loc = loc
		}
		exits[id] = *o.exit
	}
	return jit.Assembly{
		Bytes: code, Exits: exits, Sites: sites, Entries: entries, Start: entry, Restore: restore,
		Results: completion(f), Registers: l.prologue.Registers, Arguments: l.prologue.Arguments, Borrows: l.prologue.Borrows,
	}, nil
}

// Reg is v's virtual register, typed by its static representation; for a
// remat constant, a fresh register loaded here.
func (l *lowering) Reg(v ssa.Value) asm.VReg {
	if c, ok := l.remat(v); ok {
		return l.materialize(v, c)
	}
	return vreg(int32(v), l.f.Type(v))
}

// Slot returns the static type of slot.
func (l *lowering) Slot(slot ssa.Slot) ssa.Type {
	kinds := l.fn.Slots()
	if slot.Space == ssa.SpaceLocal && slot.Index >= 0 && slot.Index < len(kinds) {
		return ssa.TypeOf(kinds[slot.Index])
	}
	if slot.Space == ssa.SpaceGlobal {
		return ssa.TypeRef
	}
	if slot.Space == ssa.SpaceUpval && slot.Index >= 0 && slot.Index < len(l.fn.Captures) {
		return ssa.TypeOf(l.fn.Captures[slot.Index].Kind())
	}
	return 0
}

// Const reports the word of v when an OpConst defines it.
func (l *lowering) Const(v ssa.Value) (uint64, bool) {
	word, ok := l.consts[v]
	return word, ok
}

// Object reports what the module knows of the constant reference v.
func (l *lowering) Object(v ssa.Value) (transform.Object, bool) {
	word, ok := l.consts[v]
	if !ok || l.Type(v) != ssa.TypeRef || types.Boxed(word).Kind() != types.KindRef {
		return transform.Object{}, false
	}
	o, ok := l.objects[types.Boxed(word).Ref()]
	return o, ok
}

// Continuation returns the module's layout of a continuation.
func (l *lowering) Continuation() jit.ContinuationLayout {
	return l.continuation
}

// Fuse reports whether v is the condition of the TermBrIf ending the block
// being lowered, defined by the block's last operation and used nowhere else.
func (l *lowering) Fuse(v ssa.Value) bool {
	return v == l.fuse
}

// Trap places a deopt stub as Deopt does, marked as the operation's own trap.
func (l *lowering) Trap() asm.Label {
	label := l.Deopt()
	l.outlets[l.deopts[len(l.deopts)-1].id].exit.Class = jit.ClassTrap
	return label
}

// Deopt places a deopt stub at the current state, out of line after the
// next terminator that does not fall through.
func (l *lowering) Deopt() asm.Label {
	s := stub{label: l.a.Label(), id: l.exit(jit.ExitDeopt)}
	l.deopts = append(l.deopts, s)
	return s.label
}

// Bridge places a bridge stub serving the current operation, which resumes at
// resume, where its caller binds.
func (l *lowering) Bridge() (exit, resume asm.Label) {
	return l.stub(l.exit(jit.ExitBridge))
}

// Release places a release stub for ref.
func (l *lowering) Release(ref asm.VReg) (exit, resume asm.Label) {
	return l.word(jit.ExitRelease, ref)
}

// Box places a box stub for word, a wide i64. made are the slots that already
// hold a box of the current operation.
func (l *lowering) Box(word asm.VReg, made ...int) (exit, resume asm.Label) {
	exit, resume = l.word(jit.ExitBox, word)
	l.outlets[len(l.outlets)-1].exit.Frame.Boxes = slices.Clone(made)
	return exit, resume
}

// Prepare places an ExitSuspend stub for cont, at the terminator's state.
func (l *lowering) Prepare(cont asm.VReg) (exit, resume asm.Label) {
	return l.word(jit.ExitSuspend, cont)
}

// Succ returns block's successors in layout's visiting order.
func (g laid) Succ(block int) []int {
	return g.succs[block]
}

// Type is v's static type.
func (l *lowering) Type(v ssa.Value) ssa.Type {
	return l.f.Type(v)
}

// newLowering rejects shapes the backend does not lower and scans f for what
// lowering consults: homes, loops, uses, and remat constants.
func newLowering(manager *pass.Manager, f *ssa.Function, u Unit, m Machine) (*lowering, error) {
	osr := u.OSR
	if f.Len() == 0 {
		return nil, fmt.Errorf("%w: function shape", ErrUnsupported)
	}
	if !osr && len(f.Block(0).Params) > 0 {
		return nil, fmt.Errorf("%w: entry parameters", ErrUnsupported)
	}
	for _, p := range f.Block(0).Params {

		if f.Type(p) == ssa.TypeI64 {
			return nil, fmt.Errorf("%w: OSR i64 operand", ErrUnsupported)
		}
	}
	homes := map[int]int{}
	for block := 0; block < f.Len(); block++ {
		for _, op := range f.Block(block).Operations {
			if op.Op != ssa.OpState {
				continue
			}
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
	l := &lowering{
		manager: manager, f: f, m: m, a: asm.New(m.Arch()), fn: u.Function, address: u.Address, osr: osr,
		count: u.Tier == jit.Baseline && !osr, objects: u.Module.Objects, tags: u.Module.Tags, continuation: u.Continuation,
		states: map[ssa.Value]ssa.Operation{}, consts: map[ssa.Value]uint64{}, raw: map[ssa.Value]bool{},
		homes: homes, tmp: int32(f.Values()) + 4,
		remats: map[ssa.Value]bool{},
		param:  map[ssa.Value]bool{}, uses: map[ssa.Value]int{},
	}
	l.scan()
	l.a.Reserve(m.Reserve()...)
	l.a.ReserveSlots(len(homes))
	return l, nil
}

// word places a stub of kind k that hands reg to the interpreter in
// Context.Results[0].
func (l *lowering) word(k jit.Kind, reg asm.VReg) (exit, resume asm.Label) {
	id := l.exit(k)
	l.outlets[id].words = []asm.VReg{reg}
	return l.stub(id)
}

// scan fills headers, inner, gate, upvals, uses, and remats. A scalar or ref
// constant is rematerialized when f has a call and no loop block uses it: a
// loop keeps its constants in registers. An integer zero that only int.cmp
// takes as its second operand is always rematerialized, since the machine
// encodes it as an immediate and never loads it.
func (l *lowering) scan() {
	f := l.f
	loops := l.manager.Get(ssa.Loops, f)
	l.headers = make(map[int]int64, len(loops))
	l.inner = make([]map[int]bool, f.Len())
	for _, loop := range loops {
		ops := 0
		for block := range loop.Body {
			if l.inner[block] != nil {
				continue
			}
			l.inner[block] = loop.Body
			for _, op := range f.Block(block).Operations {
				if op.Op != ssa.OpState && op.Op != ssa.OpConst {
					ops++
				}
			}
		}
		l.headers[loop.Header] = int64(max((ops+grain-1)/grain, 1))
	}

	entry := f.Entry().IP
	l.gate = l.osr && entry == 0 && len(l.headers) > 0
	if l.gate {
		if g, err := cfg.New(l.fn.Code, l.fn.Handlers); err == nil && slices.Contains(g.Headers(), entry) {
			l.gate = false
		}
	}
	caller := false
	looped := map[ssa.Value]bool{}
	loaded, immediate := map[ssa.Value]bool{}, map[ssa.Value]bool{}
	for id := 0; id < f.Len(); id++ {
		b := f.Block(id)
		mark := func(args []ssa.Value, imm int) {
			for i, v := range args {
				l.uses[v]++
				loaded[v] = loaded[v] || i != imm
				immediate[v] = immediate[v] || i == imm
				if l.inner[id] != nil {
					looped[v] = true
				}
			}
		}
		for _, op := range b.Operations {
			caller = caller || op.Op == ssa.OpCall
			l.upvals = l.upvals || (op.Op == ssa.OpLoad || op.Op == ssa.OpStore) && op.Slot.Space == ssa.SpaceUpval
			if op.Op == ssa.OpIntCmp && len(op.Args) == 2 {
				mark(op.Args, 1)
			} else {
				mark(op.Args, -1)
			}
			for _, frame := range op.Frames {
				for _, o := range frame.Stack {
					l.uses[o.Value]++
				}
				for _, local := range frame.Locals {
					l.uses[local.Value]++
				}
			}
		}
		mark(b.Terminator.Args, -1)
		for _, e := range b.Terminator.Edges {
			mark(e.Args, -1)
		}
	}
	for id := 0; id < f.Len(); id++ {
		for _, op := range f.Block(id).Operations {
			if op.Op != ssa.OpConst {
				continue
			}
			if op.Const == 0 && immediate[op.Results[0]] && !loaded[op.Results[0]] && (f.Type(op.Results[0]).Lane() == ssa.TypeI32 || f.Type(op.Results[0]) == ssa.TypeI64) {
				l.remats[op.Results[0]] = true
				continue
			}
			if !caller || looped[op.Results[0]] {
				continue
			}
			switch f.Type(op.Results[0]) {
			case ssa.TypeF32, ssa.TypeF64:
			default:
				l.remats[op.Results[0]] = true
			}
		}
	}
}

func (l *lowering) function() error {
	order := l.layout()
	labels := make([]asm.Label, l.f.Len())
	for _, block := range order {
		labels[block] = l.a.Label()
	}

	// Every slot is a live local at an OSR header, not just the params the
	// function was called with: the prologue must start none of them.
	var zeros []types.Boxed
	var args []types.Kind
	var borrows []bool
	if !l.osr {
		zeros = types.Zeros(l.fn.Locals)
		args = arguments(l.fn)
		borrows = transform.Borrows(l.fn)
	}
	ints := true
	for v := range l.f.Values() {
		if t := l.f.Type(ssa.Value(v)); t == ssa.TypeF32 || t == ssa.TypeF64 {
			ints = false
			break
		}
	}
	l.prologue = Layout{Kinds: l.fn.Slots(), Zeros: zeros, Arguments: args, Registers: registers(l.fn), Borrows: borrows, Upvals: l.upvals, Ints: ints}
	l.args = make([]asm.VReg, len(args))
	for i, k := range args {
		l.args[i] = l.fresh(ssa.TypeOf(k))
	}
	l.m.Prologue(l.a, l.address, l.count, l.prologue, l.args)
	if l.osr {
		if err := l.preload(); err != nil {
			return err
		}
	}
	for i, block := range order {
		l.block = block
		b := l.f.Block(block)
		l.a.Bind(labels[block])
		l.fuse = ssa.NoValue
		if n := len(b.Operations); n > 0 && b.Terminator.Term == ssa.TermBrIf {
			if results := b.Operations[n-1].Results; len(results) == 1 && results[0] == b.Terminator.Args[0] && l.uses[results[0]] == 1 {
				l.fuse = results[0]
			}
		}
		weight, header := l.headers[block]
		counted := !header
		for at, op := range b.Operations {
			l.at = at
			if !counted && op.State != ssa.NoValue {
				l.op = op
				safepoint, resume := l.stub(l.exit(jit.ExitSafepoint))
				l.m.Budget(l.a, safepoint, weight)
				l.a.Bind(resume)
				counted = true
			}
			if err := l.operation(op); err != nil {
				return err
			}
		}
		if !counted {
			return fmt.Errorf("%w: loop header %d without state", ErrUnsupported, block)
		}
		next := l.a.Label()
		if i+1 < len(order) {
			next = labels[order[i+1]]
		}
		if err := l.terminator(b.Terminator, labels, next); err != nil {
			return err
		}
		l.args = nil
	}
	for _, e := range l.edges {
		l.a.Bind(e.label)
		l.shuffle(e.moves)
		l.jump(labels[e.block])
	}
	for _, p := range l.points {
		l.op = p.op
		if p.op.Shape.Form != ssa.FormSuspend {
			l.m.Pad(l.a, p.Point, l)
		}
		if p.rewinds {
			l.m.Rewind(l.a, p.Point, l)
		}
	}
	for _, s := range l.stubs {
		l.a.Bind(s.label)
		l.emit(s.id)
		if l.outlets[s.id].exit.Kind.Resumes() {
			l.jump(s.resume)
		}
	}
	l.m.Epilogue(l.a)
	l.enter = l.m.Enter(l.a, l.prologue)
	if l.restores = slices.ContainsFunc(l.points, func(p *point) bool { return p.rewinds }); l.restores {
		l.restore = l.m.Restore(l.a, l)
	}
	return l.err
}

// preload loads block 0's parameters from the operand-stack slots the
// interpreter left them at (translate.go roots an OSR unit at the header,
// block 0's parameters bottom first at len(fn.Slots())+i), boxed exactly as
// OpLoad unboxes a slot: Lower already refused any i64 one.
func (l *lowering) preload() error {
	slots := len(l.fn.Slots())
	for i, p := range l.f.Block(0).Params {
		op := ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Space: ssa.SpaceLocal, Index: slots + i}, Results: []ssa.Value{p}}
		if !l.m.Lower(l.a, op, l) {
			return fmt.Errorf("%w: OSR parameter %d", ErrUnsupported, i)
		}
	}
	return nil
}

func (l *lowering) operation(op ssa.Operation) error {
	if op.Op != ssa.OpGuardKind {
		if err := l.validate(op.Args); err != nil {
			return err
		}
	}
	l.op = op
	switch op.Op {
	case ssa.OpState:
		l.states[op.Results[0]] = op
		return nil
	case ssa.OpConst:
		l.consts[op.Results[0]] = op.Const
		if _, ok := l.remat(op.Results[0]); ok {

			return nil
		}
	case ssa.OpLoad:
		if i, ok := l.argument(op.Slot); ok {
			l.m.Move(l.a, l.Reg(op.Results[0]), l.args[i])
			if l.f.Type(op.Results[0]) == ssa.TypeI64 {
				l.raw[op.Results[0]] = true
				l.param[op.Results[0]] = true
			}
			return nil
		}
		if l.f.Type(op.Results[0]) == ssa.TypeI64 {
			l.raw[op.Results[0]] = true
		}
	case ssa.OpGuardKind:

		if l.param[op.Args[0]] {
			l.m.Move(l.a, l.Reg(op.Results[0]), l.Reg(op.Args[0]))
			return nil
		}

		if !l.raw[op.Args[0]] && l.f.Type(op.Args[0]) != ssa.TypeRef {
			return fmt.Errorf("%w: guard.kind of raw int", ErrUnsupported)
		}
	case ssa.OpCall:
		return l.call(op)
	case ssa.OpExec:
		l.emit(l.exit(jit.ExitBridge))
		return l.err
	case ssa.OpStore:
		if i, ok := l.argument(op.Slot); ok {
			l.args[i] = asm.VReg{}
		}
	case ssa.OpBox:
	case ssa.OpRefRetain, ssa.OpRefRelease, ssa.OpGuardShape, ssa.OpGuardValue, ssa.OpGuardBounds, ssa.OpArrayView, ssa.OpArrayBound:
	default:
		if !op.Op.Data() {
			return fmt.Errorf("%w: %s", ErrUnsupported, op.Op)
		}
		if l.m.Lower(l.a, op, l) {
			return l.err
		}
		l.emit(l.exit(jit.ExitBridge))
		return l.err
	}
	if !l.m.Lower(l.a, op, l) {
		return fmt.Errorf("%w: %s", ErrUnsupported, op.Op)
	}
	return l.err
}

// argument reports the index of the register-passed parameter slot names
// while its incoming register value is still current (see args).
func (l *lowering) argument(slot ssa.Slot) (int, bool) {
	if slot.Space != ssa.SpaceLocal || slot.Base != 0 || slot.Index < 0 || slot.Index >= len(l.args) {
		return 0, false
	}
	return slot.Index, l.args[slot.Index] != asm.VReg{}
}

// terminator lowers t, which falls through to next. An edge that moves
// values gets a stub of its own, so the branch itself never moves anything.
func (l *lowering) terminator(t ssa.Terminator, labels []asm.Label, next asm.Label) error {
	var args []ssa.Value
	for _, e := range t.Edges {
		args = append(args, e.Args...)
	}
	if err := l.validate(append(args, t.Args...)); err != nil {
		return err
	}
	l.op = ssa.Operation{State: t.State}
	switch t.Term {
	case ssa.TermReturn:
		if err := l.leave(t); err != nil {
			return err
		}
		l.m.Return(l.a, t, l)
		l.deopt()
		return l.err
	case ssa.TermComplete:
		l.m.Return(l.a, t, l)
		l.deopt()
		return l.err
	case ssa.TermUnreachable:
		// The trap before it leaves native code and never returns to it.
		l.deopt()
		return l.err
	case ssa.TermExit:
		id := l.exit(jit.ExitDeopt)
		if t.Fallback {
			l.outlets[id].exit.Class = jit.ClassFallback
		}
		l.emit(id)
		l.deopt()
		return l.err
	case ssa.TermJump, ssa.TermBrIf, ssa.TermBrTable:
	default:
		return fmt.Errorf("%w: %s", ErrUnsupported, t.Term)
	}
	edges := make([]edge, len(t.Edges))
	moved := false
	for i, e := range t.Edges {
		moves, err := l.pair(e.Args, l.f.Block(e.Block).Params)
		if err != nil {
			return err
		}
		edges[i] = edge{label: labels[e.Block], block: e.Block, moves: moves}
		moved = moved || len(moves) > 0
	}
	if len(edges) == 0 {
		return fmt.Errorf("%w: %s without edges", ErrUnsupported, t.Term)
	}
	if len(edges) == 1 {
		l.shuffle(edges[0].moves)
		l.m.Branch(l.a, t, l, []asm.Label{edges[0].label}, next)
		if edges[0].label != next {
			l.deopt()
		}
		return nil
	}
	targets := make([]asm.Label, len(edges))
	for i := range edges {
		if moved {
			edges[i].label = l.a.Label()
		}
		targets[i] = edges[i].label
	}
	l.m.Branch(l.a, t, l, targets, next)
	if moved {
		l.edges = append(l.edges, edges...)
	}
	if !slices.Contains(targets, next) {
		l.deopt()
	}
	return nil
}

// validate rejects an unguarded promoted i64 slot word.
func (l *lowering) validate(args []ssa.Value) error {
	for _, v := range args {
		if l.raw[v] {
			return fmt.Errorf("%w: unguarded i64 slot word v%d", ErrUnsupported, v)
		}
	}
	return nil
}

// deopt emits the pending deopt stubs where no row falls through into them:
// near the checks that take them, so the values their maps name stay live
// only that far.
func (l *lowering) deopt() {
	for _, s := range l.deopts {
		l.a.Bind(s.label)
		l.emit(s.id)
	}
	l.deopts = nil
}

// jump branches to label from stub code, whose next row is never label.
func (l *lowering) jump(label asm.Label) {
	next := l.a.Label()
	l.m.Branch(l.a, ssa.Terminator{Term: ssa.TermJump}, l, []asm.Label{label}, next)
	l.a.Bind(next)
}

// call lowers a CALL of a constant function, of the closure its Shape
// names, or, when its Shape names only a function type, of any callee of that
// type, and records the post-call state. A function with captures runs only
// through its closure: called directly, it has no upvals to read.
func (l *lowering) call(op ssa.Operation) error {
	if op.Shape.Form == ssa.FormSuspend {
		return l.suspend(op)
	}
	if op.Shape.Form == ssa.FormResume && op.Shape.Function == 0 {
		return l.serve(op)
	}
	callee := op.Args[len(op.Args)-1]
	generic, start := op.Shape.Form == ssa.FormSignature, op.Shape.Form == ssa.FormResume
	ref, closure := op.Shape.Function, op.Shape.Form == ssa.FormClosure
	var target *types.Function
	if !generic {
		if !closure && !start {
			c, ok := l.consts[callee]
			if !ok || l.f.Type(callee) != ssa.TypeRef {
				return fmt.Errorf("%w: call of v%d", ErrUnsupported, callee)
			}
			ref = types.Boxed(c).Ref()
		}
		target = l.objects[ref].Function
		if target == nil || target.Typ == nil || len(target.Captures) > 0 && !closure {
			return fmt.Errorf("%w: call of %d", ErrUnsupported, ref)
		}
	}
	// A RESUME of a suspended body passes what its tag returns, not the
	// body's params (ssa.Shape.Type): nothing travels by the body's
	// convention or is borrowed by it.
	params := target
	if start && op.Shape.Type != uintptr(unsafe.Pointer(target.Typ)) {
		params = nil
	}
	results := op.Results
	var clauses []Clause
	var selector ssa.Value
	if start && op.Const != 0 {
		results, clauses, selector = l.split(op)
	}
	regs := registers(target)
	if regs == nil {
		for _, v := range results {
			if l.f.Type(v) == ssa.TypeI64 {
				return fmt.Errorf("%w: i64 call result v%d", ErrUnsupported, v)
			}
		}
	}
	state, ok := l.states[op.State]
	if !ok || len(state.Frames) == 0 {
		return fmt.Errorf("%w: call without a state", ErrUnsupported)
	}
	frame := state.Frames[len(state.Frames)-1]
	below := len(frame.Stack) - len(op.Args)
	if below < 0 {
		return fmt.Errorf("%w: call state without its operands", ErrUnsupported)
	}

	owned := frame.Stack[len(frame.Stack)-1].Owned
	var takes uint64
	if start {
		takes = transform.Takes(l.tags, instr.Instruction(l.code(frame.Address)[frame.IP:]))
	}
	id := l.exit(jit.ExitCall)
	out := &l.outlets[id]
	out.exit.Callee = ref
	out.exit.Args = len(op.Args) - 1
	out.exit.Owned = owned
	if start {
		out.exit.Code = instr.RESUME
	}
	if closure || generic || start {
		out.exit.Target = &jit.Value{}
		l.place(id, out.exit.Target, callee)
	}
	if generic {
		for _, v := range op.Results {
			out.exit.Returns = append(out.exit.Returns, l.f.Type(v).Kind())
		}
	}
	for j, b := range transform.Borrows(params) {
		switch {
		case !b:
		case frame.Stack[below+j].Owned:
			out.exit.Kept = append(out.exit.Kept, j)
		default:
			out.exit.Lent = append(out.exit.Lent, j)
		}
	}
	if regs != nil {
		for _, v := range results {
			out.exit.Results = append(out.exit.Results, l.f.Type(v).Kind())
			out.results = append(out.results, l.Reg(v))
		}
	}
	var bridge, join asm.Label
	switch {
	case start && !slices.Contains(out.exit.Results, types.KindI64):
		bridge, join = l.resumption(op, frame, results, op.Const, selector, out.exit.Kept)
	case start:
		bridge, join = l.fallback(), l.a.Label()
	default:
		bridge, join = l.stub(id)
	}
	site := Call{
		Callee:    ref,
		Target:    callee,
		Args:      op.Args[:len(op.Args)-1],
		Results:   results,
		Base:      len(l.fn.Slots()) + below,
		Exit:      id,
		Stub:      bridge,
		Join:      join,
		Owned:     owned,
		Registers: regs,
		Arguments: arguments(params),
		Generic:   generic,
		Start:     start,
		Tags:      op.Const,
		Takes:     takes,
		Clauses:   clauses,
		Selector:  selector,
	}
	if generic {
		site.Size = max(len(op.Args)-1, len(op.Results))
	} else {
		site.Safepoint, site.Resume = l.stub(l.exit(jit.ExitSafepoint))
		site.Return = l.a.Label()
		l.returns = append(l.returns, returned{site.Return, id})
		site.Size = max(len(target.Slots()), len(target.Typ.Returns))
		site.Self = !l.osr && ref == l.address
		site.Upvals = closure && len(target.Captures) > 0
		if !closure && l.objects[ref].Suspends != 0 && (!start || owned) {
			if p := l.point(op, frame, len(op.Args)); p != nil {
				p.Owned, p.Lent, p.Return, p.Pad = owned, out.exit.Lent, site.Return, l.a.Label()
				if start {
					p.Start = &site
				}
				site.Point = &p.Point
			}
		}
	}
	site.Live = l.live(id)
	if !l.m.Call(l.a, site, l) {
		return fmt.Errorf("%w: call of %d", ErrUnsupported, ref)
	}
	// The call's safepoint and deopts run it again, each with every argument
	// boxed in its slot.
	boxes := l.wide(site.Args, site.Base)
	for _, o := range l.outlets[id:] {
		if o.exit.Kind == jit.ExitSafepoint || o.exit.Kind == jit.ExitDeopt {
			o.exit.Frame.Boxes = boxes
		}
	}
	return l.err
}

// serve lowers op, a FormResume call the interpreter serves: the call
// stores the RESUME's values and always takes its ExitResume stub, which
// resumes where the results and the clauses' values are read from slots.
func (l *lowering) serve(op ssa.Operation) error {
	results, clauses, selector := op.Results, []Clause(nil), ssa.NoValue
	if op.Const != 0 {
		results, clauses, selector = l.split(op)
	}
	state, ok := l.states[op.State]
	if !ok || len(state.Frames) == 0 {
		return fmt.Errorf("%w: resume without a state", ErrUnsupported)
	}
	frame := state.Frames[len(state.Frames)-1]
	below := len(frame.Stack) - len(op.Args)
	if below < 0 {
		return fmt.Errorf("%w: resume state without its operands", ErrUnsupported)
	}
	stub, join := l.resumption(op, frame, results, op.Const, selector, nil)
	size := max(len(op.Args)-1, len(results))
	for _, cl := range clauses {
		size = max(size, len(cl.Values))
	}
	site := Call{
		Target:   op.Args[len(op.Args)-1],
		Args:     op.Args[:len(op.Args)-1],
		Results:  results,
		Base:     len(l.fn.Slots()) + below,
		Size:     size,
		Stub:     stub,
		Join:     join,
		Generic:  true,
		Clauses:  clauses,
		Selector: selector,
	}
	if !l.m.Call(l.a, site, l) {
		return fmt.Errorf("%w: resume at ip %d", ErrUnsupported, frame.IP)
	}
	return l.err
}

// resumption places the ExitResume stub of op, a FormResume call at the
// RESUME or RESUME_THROW of frame, its state's innermost, whose body returns
// results and whose prompt delivers tags, the clause's index in selector: the
// interpreter serves the instruction over the values the call stores in
// slots, retaining the kept ones for the callee frame (jit.Exit.Kept), and
// native code resumes where the call reads them back.
func (l *lowering) resumption(op ssa.Operation, frame ssa.Frame, results []ssa.Value, tags uint64, selector ssa.Value, kept []int) (exit, resume asm.Label) {
	id := l.exit(jit.ExitResume)
	out := &l.outlets[id]
	out.exit.Code = instr.Opcode(l.code(frame.Address)[frame.IP])
	out.exit.Owned = frame.Stack[len(frame.Stack)-1].Owned
	out.exit.Args = len(op.Args) - 1
	out.exit.Tags = tags
	out.exit.Kept = kept
	out.exit.Target = &jit.Value{}
	l.place(id, out.exit.Target, op.Args[len(op.Args)-1])
	for _, v := range results {
		out.exit.Returns = append(out.exit.Returns, l.f.Type(v).Kind())
	}
	if tags != 0 {
		out.results = []asm.VReg{l.Reg(selector)}
	}
	return l.stub(id)
}

// split splits the results of op, a FormResume call whose prompt delivers
// the tags of op.Const, into the body's returns, each delivered tag's clause
// values, and the selector (ssa.Shape).
func (l *lowering) split(op ssa.Operation) ([]ssa.Value, []Clause, ssa.Value) {
	var clauses []Clause
	at := len(op.Results) - 1
	for bit := range 64 {
		if op.Const&(1<<bit) != 0 {
			at -= len(l.tags[bit].Type.Params) + 1
		}
	}
	returns := at
	for bit := range 64 {
		if op.Const&(1<<bit) == 0 {
			continue
		}
		n := len(l.tags[bit].Type.Params) + 1
		clauses = append(clauses, Clause{Bit: bit, Values: op.Results[at : at+n]})
		at += n
	}
	return op.Results[:returns], clauses, op.Results[at]
}

// suspend lowers op, an OpCall of FormSuspend in the unit's own function at
// its state's SUSPEND, with its fallback exit there. A SUSPEND whose Point
// native code cannot write takes the fallback.
func (l *lowering) suspend(op ssa.Operation) error {
	state, ok := l.states[op.State]
	if !ok || len(state.Frames) != 1 || state.Frames[0].Address != l.address {
		return fmt.Errorf("%w: suspend outside its own frame", ErrUnsupported)
	}
	frame := state.Frames[0]
	inst := instr.Instruction(l.fn.Code[frame.IP:])
	tag, bit, ok := transform.Deliverable(l.tags, int(op.Const))
	if inst.Opcode() != instr.SUSPEND || !ok || len(op.Args) != len(tag.Type.Params) {
		return fmt.Errorf("%w: suspend at ip %d", ErrUnsupported, frame.IP)
	}
	overflow, fallback := l.fallback(), l.fallback()
	p := l.point(op, frame, len(op.Args))
	if p == nil {
		l.m.Branch(l.a, ssa.Terminator{Term: ssa.TermJump}, l, []asm.Label{overflow}, l.a.Label())
		return nil
	}
	p.Results, p.Return = op.Results, l.a.Label()
	// Past overflow every param stands boxed in its operand slot.
	l.outlets[l.deopts[len(l.deopts)-1].id].exit.Frame.Boxes = l.wide(op.Args, p.Base)
	l.m.Suspend(l.a, Suspend{Bit: bit, Params: op.Args, Point: p.Point, Fallback: fallback, Overflow: overflow}, l)
	return nil
}

// wide are the slots of args, from base, that hold a box native code made: a
// raw i64 among them, whatever type the slot it passes to declares.
func (l *lowering) wide(args []ssa.Value, base int) []int {
	var slots []int
	for j, v := range args {
		if l.f.Type(v) == ssa.TypeI64 {
			slots = append(slots, base+j)
		}
	}
	return slots
}

// fallback places a deopt stub that falls back rather than refutes a
// speculation (jit.ClassFallback).
func (l *lowering) fallback() asm.Label {
	label := l.Deopt()
	l.outlets[l.deopts[len(l.deopts)-1].id].exit.Class = jit.ClassFallback
	return label
}

// point records the Point of op, a call or a SUSPEND at frame, its state's
// innermost frame, popping args operands; nil when native code cannot write
// it: in an OSR unit or one that reads upvals, with a raw i64 among its
// values, which an unwind would have to box on the heap, or a borrowed
// reference among them, which the image would not own. It has no rewind
// entry while an i64 parameter is still current in its register, since the
// parameter's slot may hold a heap cell its raw reload would misread.
func (l *lowering) point(op ssa.Operation, frame ssa.Frame, args int) *point {
	if l.osr || l.upvals || frame.Address != l.address || len(frame.Stack) < args {
		return nil
	}
	below := frame.Stack[:len(frame.Stack)-args]
	restored := map[ssa.Value]bool{}
	for _, v := range op.Results {
		restored[v] = true
	}
	for _, o := range below {
		if l.f.Type(o.Value) == ssa.TypeI64 || !o.Owned && l.f.Type(o.Value) == ssa.TypeRef {
			return nil
		}
		restored[o.Value] = true
	}
	for _, local := range frame.Locals {
		if l.f.Type(local.Value) == ssa.TypeI64 {
			return nil
		}
		restored[local.Value] = true
	}
	p := &point{
		Point: Point{
			Function: l.address, IP: frame.IP + instr.Instruction(l.fn.Code[frame.IP:]).Width(), Slots: len(l.fn.Slots()), Base: len(l.fn.Slots()) + len(below),
			Stack: below, Locals: frame.Locals, Params: slices.Clone(l.args), Arguments: l.prologue.Arguments, Entry: l.a.Label(),
		},
		op: op, rewinds: true,
	}
	for i, r := range l.args {
		if r != (asm.VReg{}) && l.prologue.Arguments[i].Repr() == types.KindI64 {
			p.rewinds = false
		}
	}
	for v := range l.after() {
		if restored[v] || l.f.Type(v) == ssa.TypeState {
			continue
		}
		if _, ok := l.consts[v]; !ok {
			p.rewinds = false
			continue
		}
		if !l.remats[v] {
			p.Consts = append(p.Consts, v)
		}
	}
	slices.Sort(p.Consts)
	// An image threaded code wrote may hold another kind where a guard this
	// unit passed assumed one, and a rewind entry reloads without a guard.
	if p.rewinds {
		assumed := l.assumed()
		for v := range restored {
			p.rewinds = p.rewinds && !assumed[v]
		}
	}
	l.points = append(l.points, p)
	return p
}

// assumed returns the scalars a guard.kind of a reference yields, and the
// block params an edge passes one to: what the unit takes for a scalar and
// another tier may hold as any value.
func (l *lowering) assumed() map[ssa.Value]bool {
	if l.assumes != nil {
		return l.assumes
	}
	l.assumes = map[ssa.Value]bool{}
	for id := range l.f.Len() {
		for _, op := range l.f.Block(id).Operations {
			if op.Op == ssa.OpGuardKind && l.f.Type(op.Args[0]) == ssa.TypeRef {
				l.assumes[op.Results[0]] = true
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for id := range l.f.Len() {
			for _, e := range l.f.Block(id).Terminator.Edges {
				for i, arg := range e.Args {
					if param := l.f.Block(e.Block).Params[i]; l.assumes[arg] && !l.assumes[param] {
						l.assumes[param], changed = true, true
					}
				}
			}
		}
	}
	return l.assumes
}

// after returns the values live past the operation being lowered.
func (l *lowering) after() map[ssa.Value]bool {
	if l.lives == nil {
		l.liveness()
	}
	b := l.f.Block(l.block)
	live := maps.Clone(l.lives[l.block])
	l.kill(live, nil, b.Terminator.Uses())
	for k := len(b.Operations) - 1; k > l.at; k-- {
		l.kill(live, b.Operations[k].Results, b.Operations[k].Uses())
	}
	return live
}

// liveness fills lives with the values live out of each block, by the
// backward dataflow to a fixed point: an operation reads its arguments and,
// through its deopt state, every value the state's frames name. It records
// every state first: liveness runs ahead of the lowering that records them.
func (l *lowering) liveness() {
	f := l.f
	l.lives = make([]map[ssa.Value]bool, f.Len())
	in := make([]map[ssa.Value]bool, f.Len())
	for b := range f.Len() {
		l.lives[b], in[b] = map[ssa.Value]bool{}, map[ssa.Value]bool{}
		for _, op := range f.Block(b).Operations {
			if op.Op == ssa.OpState {
				l.states[op.Results[0]] = op
			}
		}
	}
	order := l.manager.Get(ssa.Order, f)
	for changed := true; changed; {
		changed = false
		for i := len(order) - 1; i >= 0; i-- {
			id := order[i]
			b := f.Block(id)
			for _, succ := range f.Succ(id) {
				for v := range in[succ] {
					l.lives[id][v] = true
				}
			}
			live := maps.Clone(l.lives[id])
			l.kill(live, nil, b.Terminator.Uses())
			for k := len(b.Operations) - 1; k >= 0; k-- {
				l.kill(live, b.Operations[k].Results, b.Operations[k].Uses())
			}
			for _, p := range b.Params {
				delete(live, p)
			}
			if len(live) != len(in[id]) {
				in[id], changed = live, true
			}
		}
	}
}

// kill steps live back over an operation that defines results and reads
// uses: what it defines is not live before it, and what it reads is, with
// every value the frames of a deopt state it reads name.
func (l *lowering) kill(live map[ssa.Value]bool, results, uses []ssa.Value) {
	for _, v := range results {
		delete(live, v)
	}
	for _, v := range uses {
		live[v] = true
		for _, frame := range l.states[v].Frames {
			for _, o := range frame.Stack {
				live[o.Value] = true
			}
			for _, local := range frame.Locals {
				live[local.Value] = true
			}
		}
	}
}

// entries resolves the rewind entries of points a resumption can enter: one
// whose return reads only values its entry reloads, by the rows' own
// liveness, which also sees the registers the machine holds outside SSA. A
// Start call's entry also reloads the call's Target and names its Callee.
func (l *lowering) entries() ([]jit.Entry, error) {
	var points []*point
	var labels []asm.Label
	for _, p := range l.points {
		if p.rewinds {
			points, labels = append(points, p), append(labels, p.Return)
		}
	}
	var entries []jit.Entry
	for i, live := range l.a.Live(labels...) {
		p := points[i]
		reloads := map[asm.VReg]bool{}
		for _, v := range slices.Concat(p.Results, p.Consts) {
			reloads[l.Reg(v)] = true
		}
		for _, o := range p.Stack {
			reloads[l.Reg(o.Value)] = true
		}
		for _, local := range p.Locals {
			reloads[l.Reg(local.Value)] = true
		}
		for _, r := range p.Params {
			reloads[r] = true
		}
		var callee int
		if p.Start != nil {
			reloads[l.Reg(p.Start.Target)], callee = true, p.Start.Callee
		}
		if slices.ContainsFunc(live, func(r asm.VReg) bool { return !reloads[r] }) {
			continue
		}
		offset, ok := l.a.Offset(p.Entry)
		if !ok {
			return nil, fmt.Errorf("%w: unresolved rewind entry at ip %d", ErrUnsupported, p.IP)
		}
		entries = append(entries, jit.Entry{IP: p.IP, Offset: offset, Callee: callee})
	}
	return entries, nil
}

// stub places the stub of exit id; a resumable one continues at resume,
// which its caller binds.
func (l *lowering) stub(id int) (exit, resume asm.Label) {
	s := stub{label: l.a.Label(), id: id}
	if l.outlets[id].exit.Kind.Resumes() {
		s.resume = l.a.Label()
	}
	l.stubs = append(l.stubs, s)
	return s.label, s.resume
}

// leave rejects owned values the native return path would not release.
func (l *lowering) leave(t ssa.Terminator) error {
	state, ok := l.states[t.State]
	if !ok || len(state.Frames) == 0 {
		return nil
	}
	frame := state.Frames[len(state.Frames)-1]
	for _, o := range frame.Stack[:max(len(frame.Stack)-len(t.Args), 0)] {
		if o.Owned {
			return fmt.Errorf("%w: return over owned v%d", ErrUnsupported, o.Value)
		}
	}
	return nil
}

// emit resolves deferred remat constants, saves deferred deopt values,
// leaves native code through exit id, and loads its results on resume.
func (l *lowering) emit(id int) {
	out := &l.outlets[id]
	for _, s := range out.stalls {
		reg := l.materialize(s.v, l.consts[s.v])
		out.places = append(out.places, place{to: s.to, reg: reg})
	}
	for _, save := range out.saves {
		l.m.Spill(l.a, l.Reg(save.v), save.slot)
	}
	l.m.Exit(l.a, id, out.exit.Kind, out.words, l.live(id))
	if len(out.results) > 0 {
		l.m.Results(l.a, out.results)
	}
}

// materialize loads word for v into a fresh register.
func (l *lowering) materialize(v ssa.Value, word uint64) asm.VReg {
	reg := l.fresh(l.f.Type(v))
	l.m.Const(l.a, reg, word)
	return reg
}

// fresh returns an unshared register of type t.
func (l *lowering) fresh(t ssa.Type) asm.VReg {
	id := l.tmp
	l.tmp++
	return vreg(id, t)
}

// exit records the map of an exit of kind k at the current operation's state.
func (l *lowering) exit(k jit.Kind) int {
	if l.gate && l.inner[l.block] == nil && (k == jit.ExitBridge || k == jit.ExitBox) {
		l.fail(fmt.Errorf("%w: prefix %s exit outside every loop", ErrUnsupported, k))
	}
	id := len(l.outlets)
	e := &jit.Exit{Kind: k}
	if k == jit.ExitDeopt {
		e.Class = jit.ClassDeopt
	}
	l.outlets = append(l.outlets, outlet{exit: e})

	if k == jit.ExitRelease {
		return id
	}
	state, ok := l.states[l.op.State]
	if !ok {
		l.fail(fmt.Errorf("%w: %s exits without a state", ErrUnsupported, l.op.Op))
		return id
	}
	frame := state.Frames[len(state.Frames)-1]
	f := &e.Frame
	*f = jit.Frame{Address: frame.Address, IP: frame.IP, Returns: frame.Returns}
	if k == jit.ExitSuspend {
		return id
	}
	stack, code := frame.Stack, l.code(f.Address)
	var performs instr.Opcode
	if k == jit.ExitBridge {
		if f.IP >= len(code) {
			l.fail(fmt.Errorf("%w: bridge of %s at ip %d", ErrInlined, l.op.Op, f.IP))
			return id
		}
		decoded := instr.Instruction(code[f.IP:])
		performs = decoded.Opcode()
		if !transform.Performs(l.f, l.op, performs) ||
			(l.op.Op == ssa.OpStructNewDefault || l.op.Op == ssa.OpArrayNewDefault || l.op.Op == ssa.OpRefTest || l.op.Op == ssa.OpRefCast) && decoded.Operand(0) != uint64(l.op.Shape.Index) {
			l.fail(fmt.Errorf("%w: bridge of %s at ip %d", ErrInlined, l.op.Op, f.IP))
			return id
		}
	}
	if k == jit.ExitCall || k == jit.ExitResume {
		stack = stack[:len(stack)-len(l.op.Args)]
	}
	if k == jit.ExitCall {
		f.IP += instr.Instruction(code[f.IP:]).Width()
	}
	if len(stack) > 0 {
		f.Stack = make([]jit.Operand, len(stack))
	}
	for j, o := range stack {
		f.Stack[j].Owned = o.Owned
		l.place(id, &f.Stack[j].Value, o.Value)
	}
	if len(frame.Locals) > 0 {
		f.Locals = make([]jit.Local, len(frame.Locals))
	}
	for j, local := range frame.Locals {
		to := &f.Locals[j]
		to.Index = local.Index

		if k == jit.ExitCall || k == jit.ExitResume || k == jit.ExitSafepoint || slices.Contains(l.op.Args, local.Value) {
			l.place(id, &to.Value, local.Value)
			continue
		}
		slot, ok := l.homes[local.Index]
		if !ok {
			l.fail(fmt.Errorf("%w: deopt local %d has no home", ErrUnsupported, local.Index))
			continue
		}
		if l.raw[local.Value] {
			l.fail(fmt.Errorf("%w: exit %d names unguarded i64 slot word v%d", ErrUnsupported, id, local.Value))
			continue
		}
		to.Value = jit.Value{Kind: l.f.Type(local.Value).Kind(), Loc: asm.Loc{Slot: slot, Spilled: true}}
		l.outlets[id].saves = append(l.outlets[id].saves, save{v: local.Value, slot: slot})
	}
	if k == jit.ExitBridge {
		e.Code = performs
		e.Pops = len(l.op.Args)
		for _, v := range l.op.Results {
			e.Results = append(e.Results, l.f.Type(v).Kind())
			l.outlets[id].results = append(l.outlets[id].results, l.Reg(v))
		}
		e.Adopts = transform.Adopts(performs, len(l.op.Args), e.Results)
	}
	return id
}

// code returns the bytecode of the function at address: the unit's own, or
// that of a member inlined into it.
func (l *lowering) code(address int) []byte {
	if member := l.objects[address].Function; address != l.address && member != nil {
		return member.Code
	}
	return l.fn.Code
}

func (l *lowering) place(id int, to *jit.Value, v ssa.Value) {
	if l.raw[v] {
		l.fail(fmt.Errorf("%w: exit %d names unguarded i64 slot word v%d", ErrUnsupported, id, v))
	}
	to.Kind = l.f.Type(v).Kind()
	out := &l.outlets[id]
	if _, ok := l.remat(v); ok {

		if out.exit.Kind == jit.ExitCall {
			if out.memo == nil {
				out.memo = map[ssa.Value]asm.VReg{}
			}
			reg, ok := out.memo[v]
			if !ok {
				reg = l.Reg(v)
				out.memo[v] = reg
			}
			out.places = append(out.places, place{to: to, reg: reg})
			return
		}

		out.stalls = append(out.stalls, stall{to: to, v: v})
		return
	}
	out.places = append(out.places, place{to: to, reg: l.Reg(v)})
}

// remat reports v's constant and whether it is loaded at each use instead of
// held in one register a call would force to spill.
func (l *lowering) remat(v ssa.Value) (uint64, bool) {
	c, ok := l.consts[v]
	return c, ok && l.remats[v]
}

func (l *lowering) live(id int) []asm.VReg {
	var regs []asm.VReg
	for _, p := range l.outlets[id].places {
		if !slices.Contains(regs, p.reg) {
			regs = append(regs, p.reg)
		}
	}
	return regs
}

func (l *lowering) fail(err error) {
	if l.err == nil {
		l.err = err
	}
}

func (l *lowering) pair(args, params []ssa.Value) ([]move, error) {
	if len(args) != len(params) {
		return nil, fmt.Errorf("%w: %d edge arguments for %d parameters", ErrUnsupported, len(args), len(params))
	}
	var moves []move
	for i, arg := range args {
		if dst, src := l.Reg(params[i]), l.Reg(arg); dst != src {
			moves = append(moves, move{dst: dst, src: src})
		}
	}
	return moves, nil
}

// shuffle emits moves as one parallel move: a destination is written only
// once no pending move reads it, and a cycle is broken through a scratch
// register of the bank and width it passes through.
func (l *lowering) shuffle(moves []move) {
	pending := slices.Clone(moves)
	for len(pending) > 0 {
		i := slices.IndexFunc(pending, func(p move) bool {
			return !slices.ContainsFunc(pending, func(q move) bool { return q.src == p.dst })
		})
		if i < 0 {
			src := pending[0].src
			tmp := l.scratch(src)
			l.m.Move(l.a, tmp, src)
			for j := range pending {
				if pending[j].src == src {
					pending[j].src = tmp
				}
			}
			continue
		}
		l.m.Move(l.a, pending[i].dst, pending[i].src)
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

// layout orders f's blocks for lowering: a reverse postorder in which a
// two-way branch falls through, when it can, to the successor that stays in
// its innermost loop, whichever polarity the branch tests. Reverse postorder
// places the last successor a walk visits right after its block, so the walk
// visits that successor last.
func (l *lowering) layout() []int {
	f := l.f
	succs := make([][]int, f.Len())
	for block := range succs {
		succ := f.Succ(block)
		loop := l.inner[block]
		if f.Block(block).Terminator.Term == ssa.TermBrIf && len(succ) == 2 && loop != nil && loop[succ[0]] && !loop[succ[1]] {
			succ = []int{succ[1], succ[0]}
		}
		succs[block] = succ
	}
	return graph.Order(laid{f, succs})
}

// registers reports fn's register-convention results: at most two, of any
// kind (an i64 one stays raw; Go boxes it). A function outside that shape
// returns nil, so Return keeps boxing results to slots and Enter's stub
// boxes nothing beyond the slot layout. The same static fact governs every unit
// and tier of fn, so a caller compiled separately from its callee always
// agrees with it.
func registers(fn *types.Function) []types.Kind {
	if fn == nil || fn.Typ == nil {
		return nil
	}
	return convention(fn.Typ.Returns)
}

// arguments reports fn's register-convention parameters: at most two, of any
// kind (an i64 one stays raw), in the target's register-convention registers
// like registers' results. Every other function passes its arguments through
// slots alone. Caller and callee agree on this static fact of fn at every
// unit and tier.
func arguments(fn *types.Function) []types.Kind {
	if fn == nil || fn.Typ == nil {
		return nil
	}
	return convention(fn.Typ.Params)
}

// convention is the kinds of ts when up to jit.Convention values travel in
// registers.
func convention(ts []types.Type) []types.Kind {
	if len(ts) == 0 || len(ts) > jit.Convention {
		return nil
	}
	return types.Kinds(ts)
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
	for id := 0; id < f.Len(); id++ {
		if t := f.Block(id).Terminator; t.Term == ssa.TermComplete {
			return len(t.Args)
		}
	}
	return 0
}
