package transform

import (
	"errors"
	"fmt"
	"slices"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/cfg"
	"github.com/siyul-park/minivm/internal/graph"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

// Module contains the program facts translation may assume beyond the
// bytecode. It is fixed for the program's lifetime: nothing recorded at run
// time belongs here (see Profile).
type Module struct {
	// Constants is the constant pool.
	Constants []types.Boxed
	// Globals is the declared global-kind table.
	Globals []types.Kind
	// Objects resolves constant references to known cells.
	Objects Objects
	// Types is the declared-type table.
	Types []types.Type
	// Tags is the control tag pool, whose identity is the pointer.
	Tags []*types.Tag
	// Continuation is where native code finds a continuation's state; the
	// zero Continuation knows none, so every walker step takes its slow path
	// and every RESUME of a fresh body falls back.
	Continuation Continuation
}

// Continuation is the interpreter's layout of a continuation, which only the
// interpreter can take: Itab is the first word of its heap value, Fn the
// offset of its host body, nil for a guest one, Held that of the heap
// reference its body depends on, Cursor that of its pointer to a built-in
// walker's cursor, State that of its state byte, Family that of the cursor's
// family byte, Iterator that of the cursor's types.MapIterator, Container that
// of the heap reference of the array it walks, and Pos that of the next index
// of an array walk. Mark is the offset of the word a native suspension
// records its tag in, 1 + the tag's bit (Deliverable), and Frames, Stack, and Prompts those of the slice headers of its suspended
// image, whose frames Frame lays out and whose prompts Prompt does. Fresh, Suspended, Running, and Consumed
// are its state bytes; a walker step starts from Fresh or Suspended and
// leaves Suspended. Map and Array are the family bytes of a map and an array
// walk.
type Continuation struct {
	Itab      uintptr
	Fn        uintptr
	Held      uintptr
	Cursor    uintptr
	State     uintptr
	Family    uintptr
	Iterator  uintptr
	Container uintptr
	Pos       uintptr
	Mark      uintptr
	Frames    uintptr
	Stack     uintptr
	Prompts   uintptr
	Frame     Frame
	Prompt    Prompt
	Fresh     uint8
	Suspended uint8
	Running   uint8
	Consumed  uint8
	Map       uint8
	Array     uint8
}

// Frame is the interpreter's layout of one captured frame of a suspended
// continuation: Size is its size, Addr and Ref the offsets of the function
// and reference native code checks a frame against, and Release (a byte),
// IP, and BP those of the scalar fields it writes.
type Frame struct {
	Size    uintptr
	Addr    uintptr
	Ref     uintptr
	Release uintptr
	IP      uintptr
	BP      uintptr
}

// Prompt is the interpreter's layout of one inner prompt of a suspended
// continuation's image: Size is its size, FP, SP, and Cont the offsets of the
// scalar fields native code writes, Clause that of the pointer to its clause,
// and Site the offset, in that clause, of the word naming the RESUME it was
// decoded from, Function<<32 | IP past the RESUME, which native code checks
// a prompt against.
type Prompt struct {
	Size   uintptr
	FP     uintptr
	SP     uintptr
	Cont   uintptr
	Clause uintptr
	Site   uintptr
}

// Profile is the runtime feedback recorded for one function, keyed by
// bytecode offsets in that function. A value is never mutated once
// published: a change publishes a new one with the next Generation.
type Profile struct {
	// Callees maps a dynamic CALL's offset to what was observed there;
	// absent for a site never seen, the zero Callee for a site that saw
	// callees of differing types.
	Callees map[int]Callee
	// Refuted holds the offsets whose guard native code has seen fail: a
	// container op there translates unguarded, so it bridges instead of
	// speculating its shape again.
	Refuted map[int]bool
	// Generation counts the changes recorded so far; compiled code is stale
	// once the generation of any function it read moved.
	Generation uint64
}

// Profiles resolves a function address to its current Profile. A Profiles
// is a snapshot taken for one compile.
type Profiles []*Profile

// Callee is what a dynamic CALL site observed.
type Callee struct {
	// Function is the called function's reference when the site saw one
	// callee, zero when it saw several.
	Function int
	// Closure reports that the site calls Function through a closure.
	Closure bool
	// Type is the function type of the callee a site saw, or shared by the
	// several it saw; nil when they differ.
	Type *types.FunctionType
}

// Objects maps constant references to object facts.
type Objects map[int]Object

// Object contains facts known for one referenced cell.
type Object struct {
	// Function is the referenced function, when known.
	Function *types.Function
	// Struct is the referenced struct type, when known.
	Struct *types.StructType
	// Array is the referenced array's own type, when known.
	Array *types.ArrayType
	// I64 is the referenced i64 cell's value, when known.
	I64 *types.I64
	// String is the referenced string, when known.
	String *types.String
	// Suspends is the tags a call of the referenced function may suspend
	// with, its own SUSPENDs' and its callees', bit t for the tag
	// Deliverable gives bit t. MarkSuspends sets it; until then it is zero,
	// which claims a call suspends nothing, so a Module MUST be marked
	// before Translate reads it.
	Suspends uint64
}

// translation is what one Translate call compiles: a root function and the
// members a static tail call proves it can share its frame with, their spans
// in one list, which is how a tail call reaches another member. Its members
// are fixed before analysis, and it is immutable after.
type translation struct {
	module Module
	acts   members
	spans  []span
}

// span is one block of a member, its ids those of the translation's spans.
type span struct {
	// act indexes the translation member whose code the span covers.
	act int
	cfg.Block
	// flow is Succs ascending, each once.
	flow []int
	// tail marks a span that ends in RETURN_CALL: it continues into the
	// first span of the member it loops to, which only translation knows.
	tail bool
}

// members are a translation's functions, root first.
type members []activation

type activation struct {
	function *types.Function
	address  int
	slots    []types.Type
	// first is the index of the function's first span.
	first int
	// profile is the feedback recorded for the function.
	profile Profile
}

// reach is what analysis learned: the facts live at each span's entry, which
// spans were reached and which of those end in an exit, a fallback one or
// not, the tail call targets it proved, and, per tail span whose call loops,
// the member span it jumps to.
type reach struct {
	states []facts
	seen   []bool
	exits  []bool
	falls  []bool
	proofs []proof
	jumps  map[int]int
}

// proof is a tail call target the walker resolved with its own facts.
type proof struct {
	address  int
	function *types.Function
}

// memberMax caps a translation's functions, the root included.
const memberMax = 4

var (
	// ErrEntry reports an entry offset that does not start a basic block.
	ErrEntry = errors.New("entry starts no block")
	// ErrUnsupported reports bytecode that translation does not express.
	ErrUnsupported = errors.New("unsupported translation")
)

// Translate converts one bytecode function from entry to SSA, together with
// every function a static tail call from it proves can share its frame (see
// newTranslation), and returns the addresses of those functions, root
// first: the code depends on each one's profile.
// It returns ErrEntry for a non-block entry and ErrUnsupported for code it
// does not express: a unit that does no native work before it falls back
// (idle), and a unit with a loop whose every iteration falls back (cuts).
// Any other instruction it cannot translate ends its span in a fallback
// exit.
func Translate(module Module, profiles Profiles, address int, function *types.Function, entry int) (*ssa.Function, []int, error) {
	if function == nil || len(function.Code) == 0 {
		return nil, nil, fmt.Errorf("%w: no code", ErrUnsupported)
	}
	g, err := cfg.New(function.Code, function.Handlers)
	if err != nil {
		return nil, nil, err
	}
	root, ok := g.At(entry)
	if !ok {
		return nil, nil, fmt.Errorf("%w: entry %d starts no block", ErrEntry, entry)
	}
	t, ok := newTranslation(module, activation{function: function, address: address, slots: function.Declared(), profile: profiles.Of(address)}, g.Blocks, profiles)
	if !ok {
		return nil, nil, fmt.Errorf("%w: analysis", ErrUnsupported)
	}
	reached, ok := t.analyze(0, facts{closures: make([]int, len(t.acts[0].slots))})
	if !ok {
		return nil, nil, fmt.Errorf("%w: analysis", ErrUnsupported)
	}
	if root != 0 {
		if !reached.seen[root] {
			return nil, nil, fmt.Errorf("%w: entry %d unreached", ErrUnsupported, entry)
		}
		if !t.covers(reached, root) {
			return nil, nil, fmt.Errorf("%w: entry %d stack facts", ErrUnsupported, entry)
		}
		reached, ok = t.analyze(root, reached.states[root].owning())
		if !ok {
			return nil, nil, fmt.Errorf("%w: analysis at entry %d", ErrUnsupported, entry)
		}
	}
	if t.cuts(reached) {
		return nil, nil, fmt.Errorf("%w: a loop that falls back on every iteration", ErrUnsupported)
	}
	built := t.build(reached, root)
	if built == nil {
		return nil, nil, fmt.Errorf("%w: operation", ErrUnsupported)
	}
	if idle(built) {
		return nil, nil, fmt.Errorf("%w: no native work before a fallback", ErrUnsupported)
	}
	if len(built.Pred(0)) > 0 {
		built = rotate(built)
	}
	addresses := make([]int, len(t.acts))
	for i, act := range t.acts {
		addresses[i] = act.address
	}
	return built, addresses, nil
}

// Borrows reports, per parameter, whether function borrows it: a reference
// parameter function never writes, in a function with no RETURN_CALL, which
// may replace every parameter. Its native caller keeps ownership for the
// call; function neither retains nor releases it.
func Borrows(function *types.Function) []bool {
	if function == nil || function.Typ == nil {
		return nil
	}
	written, tail := map[int]bool{}, false
	instr.ForEach(function.Code, func(_ int, inst instr.Instruction) bool {
		if inst.Opcode().Writes(instr.Local) {
			written[int(inst.Operand(0))] = true
		}
		tail = tail || inst.Opcode() == instr.RETURN_CALL
		return true
	})
	borrows := make([]bool, len(function.Typ.Params))
	for i, param := range function.Typ.Params {
		borrows[i] = param.Kind() == types.KindRef && !written[i] && !tail
	}
	return borrows
}

// Deliverable reports the tag at index of tags and its bit, the lowest index
// of the same tag, when native code delivers it: within the first 64 tags,
// with every param and return of a kind a slot word unboxes to without a
// guard (no i64).
func Deliverable(tags []*types.Tag, index int) (*types.Tag, int, bool) {
	if index < 0 || index >= len(tags) {
		return nil, 0, false
	}
	tag := tags[index]
	bit := slices.Index(tags, tag)
	if bit >= 64 || tag.Type == nil {
		return nil, 0, false
	}
	for _, list := range [...][]types.Type{tag.Type.Params, tag.Type.Returns} {
		for _, t := range list {
			if k, ok := typ(t.Kind()); !ok || k == ssa.TypeI64 {
				return nil, 0, false
			}
		}
	}
	return tag, bit, true
}

// Takes returns the bits (Deliverable) of the tags the clauses of inst, a
// RESUME or RESUME_THROW, take: a suspension with a tag outside them passes
// the prompt on. A tag Deliverable refuses is never one a native suspension
// searches for, so it has no bit.
func Takes(tags []*types.Tag, inst instr.Instruction) uint64 {
	operands := inst.Operands()
	var mask uint64
	for _, index := range operands[1 : 1+operands[0]] {
		if _, bit, ok := Deliverable(tags, int(index)); ok {
			mask |= 1 << bit
		}
	}
	return mask
}

// MarkSuspends sets the Suspends of every function object of m by a fixed
// point over its constant call graph: a function suspends the tag of each
// SUSPEND in its code, all tags for a tag Deliverable refuses, every tag but
// those a RESUME or RESUME_THROW of it takes, which its prompt passes on, all
// tags for a CALL or RETURN_CALL of a callee other than a constant function,
// and what its constant callees suspend. A function suspends only tags some SUSPEND of m
// names.
func MarkSuspends(m Module) {
	own := map[int]uint64{}
	callees := map[int][]int{}
	var named uint64
	for ref, o := range m.Objects {
		if o.Function == nil {
			continue
		}
		var mask uint64
		var last instr.Instruction
		instr.ForEach(o.Function.Code, func(_ int, inst instr.Instruction) bool {
			switch inst.Opcode() {
			case instr.SUSPEND:
				bit := ^uint64(0)
				if _, b, ok := Deliverable(m.Tags, int(inst.Operand(0))); ok {
					bit = 1 << b
				}
				mask, named = mask|bit, named|bit
			case instr.RESUME, instr.RESUME_THROW:
				mask |= ^Takes(m.Tags, inst)
			case instr.CALL, instr.RETURN_CALL:
				if callee, ok := constant(m, last); ok {
					callees[ref] = append(callees[ref], callee)
				} else {
					mask = ^uint64(0)
				}
			}
			last = inst
			return true
		})
		own[ref] = mask
	}
	for changed := true; changed; {
		changed = false
		for ref, mask := range own {
			for _, callee := range callees[ref] {
				mask |= own[callee]
			}
			if mask != own[ref] {
				own[ref], changed = mask, true
			}
		}
	}
	for ref, mask := range own {
		o := m.Objects[ref]
		o.Suspends = mask & named
		m.Objects[ref] = o
	}
}

// Adopts returns the number of code's topmost popped operands whose
// ownership it takes: every one when it enters a frame, the stored value
// when it overwrites heap contents and yields nothing, the operand a cast
// yields again as a reference. The other operands, a cast's included when it
// unboxes a scalar, stay their owner's to release after code.
func Adopts(code instr.Opcode, pops int, results []types.Kind) int {
	switch {
	case code.Writes(instr.Frame), code == instr.REF_CAST && results[0] == types.KindRef:
		return pops
	case code.Reads(instr.Heap) && code.Writes(instr.Heap) && len(results) == 0:
		return 1
	default:
		return 0
	}
}

// NewObject returns what is known of a cell holding v.
func NewObject(v types.Value) Object {
	switch v := v.(type) {
	case *types.Function:
		return Object{Function: v}
	case *types.Struct:
		return Object{Struct: v.Typ}
	case types.I64:
		return Object{I64: &v}
	case types.String:
		return Object{String: &v}
	default:
		if at, ok := v.Type().(*types.ArrayType); ok {
			return Object{Array: at}
		}
		return Object{}
	}
}

// Of returns the profile of the function at address: the zero Profile when
// none was recorded.
func (p Profiles) Of(address int) Profile {
	if address < 0 || address >= len(p) || p[address] == nil {
		return Profile{}
	}
	return *p[address]
}

// constant reports the function a CONST_GET inst pushes, by its address.
func constant(m Module, inst instr.Instruction) (int, bool) {
	if inst == nil || inst.Opcode() != instr.CONST_GET {
		return 0, false
	}
	k := int(inst.Operand(0))
	if k >= len(m.Constants) || m.Constants[k].Kind() != types.KindRef {
		return 0, false
	}
	ref := m.Constants[k].Ref()
	return ref, m.Objects[ref].Function != nil
}

// rotate prepends an empty block ahead of f's own block 0 when it has a
// predecessor — root is a loop header, reached from both outside f and its
// own back edge — so block 0 has none: every later pass and Lower assume
// this. The new block carries block 0's own params, forwarded unchanged.
func rotate(f *ssa.Function) *ssa.Function {
	r := newRebuilder(f)
	first := r.builder.Block()
	origin := f.Block(0).Params
	args := make([]ssa.Value, len(origin))
	for i, p := range origin {
		args[i] = r.builder.Param(first, f.Type(p))
	}
	for _, block := range graph.Order(f) {
		id := r.open(block)
		b := f.Block(block)
		for _, operation := range b.Operations {
			r.builder.Add(id, r.define(r.operation(operation)))
		}
		r.builder.Term(id, r.terminator(b.Terminator))
	}
	r.builder.Term(first, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: r.block(0), Args: args}}, Source: f.Block(0).Source()})
	return r.builder.Build()
}

// newTranslation fixes the translation's members before any joint
// analysis. It analyzes the root alone, with every tail call to another
// function an exit, and collects the targets the walker's facts prove;
// then, breadth first up to memberMax functions, it admits each target that
// can share the root's frame and translates alone, and collects the targets
// that member proves in turn. A target proven only by facts that flow across
// members is missed, which leaves its call an exit. It fails when the root
// itself does not translate.
func newTranslation(m Module, root activation, blocks []cfg.Block, profiles Profiles) (*translation, bool) {
	t := &translation{module: m}
	t.add(root, blocks)
	reached, ok := t.analyze(0, facts{closures: make([]int, len(root.slots))})
	if !ok {
		return nil, false
	}
	queue := reached.proofs
	for q := 0; q < len(queue) && len(t.acts) < memberMax; q++ {
		target := queue[q]
		if _, known := t.acts.find(target.address); known || !t.admits(target.address, target.function) {
			continue
		}
		g, err := cfg.New(target.function.Code, target.function.Handlers)
		if err != nil {
			continue
		}
		act := activation{function: target.function, address: target.address, slots: target.function.Declared(), profile: profiles.Of(target.address)}
		alone := &translation{module: m}
		alone.add(act, g.Blocks)
		reached, ok := alone.analyze(0, facts{closures: make([]int, len(act.slots))})
		if !ok {
			continue
		}
		t.add(act, g.Blocks)
		queue = append(queue, reached.proofs...)
	}
	return t, true
}

// admits reports whether target, the function at address, can share the
// root's frame: a plain function (no captures, so no upvals, and no
// handlers, and one no call of which suspends, since a suspension would
// capture the root's frame as target's) with code, and the root's
// parameters, slots and results, so every slot-typed fact stays valid across
// the jump.
func (t *translation) admits(address int, target *types.Function) bool {
	root := t.acts[0].function
	return target.Typ != nil && len(target.Code) > 0 && len(target.Captures) == 0 && len(target.Handlers) == 0 && t.module.Objects[address].Suspends == 0 &&
		len(target.Typ.Params) == len(root.Typ.Params) &&
		slices.EqualFunc(target.Declared(), t.acts[0].slots, types.Type.Equals) &&
		slices.EqualFunc(target.Typ.Returns, root.Typ.Returns, types.Type.Equals)
}

// add appends act and blocks, those of its code, as a member.
func (t *translation) add(act activation, blocks []cfg.Block) {
	offset := len(t.spans)
	act.first = offset
	for _, b := range blocks {
		s := span{act: len(t.acts), Block: b}
		s.tail = b.Start < b.End && instr.Opcode(act.function.Code[b.Last]) == instr.RETURN_CALL
		s.Succs, s.Preds = shifted(b.Succs, offset), shifted(b.Preds, offset)
		s.flow = slices.Clone(s.Succs)
		slices.Sort(s.flow)
		s.flow = slices.Compact(s.flow)
		t.spans = append(t.spans, s)
	}
	t.acts = append(t.acts, act)
}

// analyze returns the facts live at each span's entry, which spans are
// reached from root, and the tail call targets walkers proved; nothing flows
// past a span that ends in an exit. A reached span's stack is nil, not just
// absent, when nothing is live there (e.g. an empty operand stack at a loop
// header): seen is what tells reached apart from never visited. A tail
// call's span continues into the first span of the member it loops to,
// found as it is translated.
func (t *translation) analyze(root int, in facts) (reach, bool) {
	r := reach{states: make([]facts, len(t.spans)), seen: make([]bool, len(t.spans)), exits: make([]bool, len(t.spans)), falls: make([]bool, len(t.spans)), jumps: map[int]int{}}
	r.seen[root] = true
	r.states[root] = in
	work := []int{root}
	for len(work) > 0 {
		id := work[len(work)-1]
		work = work[:len(work)-1]
		w, term, ok := t.transfer(t.spans[id], r.states[id])
		if !ok {
			return reach{}, false
		}
		if w.proof.function != nil && !slices.Contains(r.proofs, w.proof) {
			r.proofs = append(r.proofs, w.proof)
		}
		if t.spans[id].tail && w.jump >= 0 {
			r.jumps[id] = w.jump
		}
		if term.Term == ssa.TermExit {
			r.exits[id], r.falls[id] = true, term.Fallback
			continue
		}
		succs, stacks, ok := r.forked(t.spans[id], id, w)
		if !ok {
			return reach{}, false
		}
		for j, succ := range succs {
			exit := facts{stack: make([]fact, len(stacks[j])), closures: w.closures}
			for i, o := range stacks[j] {
				exit.stack[i] = o.fact
			}
			if !r.seen[succ] {
				r.seen[succ] = true
				r.states[succ] = facts{stack: slices.Clone(exit.stack), closures: slices.Clone(exit.closures)}
				work = append(work, succ)
				continue
			}
			changed, ok := r.states[succ].merge(exit)
			if !ok {
				return reach{}, false
			}
			if changed {
				work = append(work, succ)
			}
		}
	}
	return r, true
}

// transfer walks s from in and returns the walker, which holds the facts at
// s's end, the span a tail call there looped to and the target it proved,
// and the terminator of s.
func (t *translation) transfer(s span, in facts) (*walker, ssa.Terminator, bool) {
	b := ssa.New("")
	block := b.Block()
	w, ok := newWalker(t, b, block, s, in)
	if !ok {
		return nil, ssa.Terminator{}, false
	}
	return w, w.translate(s), true
}

// covers reports whether the operand facts r found at root hold however the
// interpreter reaches it. Analysis flows nothing past an exit, but the
// interpreter runs on from one, so a span that exits or that analysis never
// reached may bring root operands r never merged. Locals need no check: their
// facts are their declared types, and an OSR entry knows no closure (owning).
func (t *translation) covers(r reach, root int) bool {
	if len(r.states[root].stack) == 0 {
		return true
	}
	preds := make([][]int, len(t.spans))
	for id, s := range t.spans {
		for _, succ := range s.flow {
			preds[succ] = append(preds[succ], id)
		}
	}
	visited := make([]bool, len(t.spans))
	work := []int{root}
	for len(work) > 0 {
		id := work[len(work)-1]
		work = work[:len(work)-1]
		for _, pred := range preds[id] {
			if visited[pred] {
				continue
			}
			if !r.seen[pred] || r.exits[pred] {
				return false
			}
			visited[pred] = true
			work = append(work, pred)
		}
	}
	return true
}

// cuts reports whether a loop r reached iterates only past a fallback exit:
// every path from its header back to it ends in one. Each entry would then
// hand the rest of the loop to the interpreter, whose materialized frames run
// unfused threaded code without observers, slower than the fused code a
// declined unit leaves the loop in. A deopt exit does not cut a loop: the
// feedback it records lets a recompile run past it.
func (t *translation) cuts(r reach) bool {
	returns := func(header int, stop []bool) bool {
		visited := make([]bool, len(t.spans))
		work := []int{header}
		for len(work) > 0 {
			id := work[len(work)-1]
			work = work[:len(work)-1]
			if stop[id] {
				continue
			}
			for _, succ := range r.flow(t.spans[id], id) {
				if succ == header {
					return true
				}
				if !visited[succ] {
					visited[succ] = true
					work = append(work, succ)
				}
			}
		}
		return false
	}
	none := make([]bool, len(t.spans))
	for header, s := range t.spans {
		// A loop's header is the target of a branch at or after it.
		backward := slices.ContainsFunc(t.spans, func(pred span) bool {
			return pred.act == s.act && pred.Start >= s.Start && slices.Contains(pred.flow, header)
		})
		if r.seen[header] && backward && returns(header, none) && !returns(header, r.falls) {
			return true
		}
	}
	return false
}

// build emits the spans r reached, in the order a walk from root over their
// successors visits them.
func (t *translation) build(r reach, root int) *ssa.Function {
	queued := make([]bool, len(t.spans))
	queued[root] = true
	order := []int{root}
	for n := 0; n < len(order); n++ {
		for _, successor := range r.succs(t.spans[order[n]], order[n]) {
			if r.seen[successor] && !queued[successor] {
				queued[successor] = true
				order = append(order, successor)
			}
		}
	}
	ids := make([]int, len(t.spans))
	for i := range ids {
		ids[i] = -1
	}
	act := t.acts[0]
	b := ssa.New(fmt.Sprintf("%d:%d", act.address, t.spans[root].Start))
	b.Entry(ssa.Frame{Address: act.address, IP: t.spans[root].Start, Returns: act.returns()})
	for _, id := range order {
		ids[id] = b.Block()
	}

	for _, id := range order {
		w, ok := newWalker(t, b, ids[id], t.spans[id], r.states[id])
		if !ok {
			return nil
		}
		term := w.translate(t.spans[id])
		switch {
		case term.Term == ssa.TermExit:
		case w.forks != nil:
			if term.Edges, ok = t.land(b, w, r, id, ids); !ok {
				return nil
			}
		default:
			if term.Edges, ok = w.edges(r.succs(t.spans[id], id), r.states, ids); !ok {
				return nil
			}
		}
		b.Term(ids[id], term)
	}
	return b.Build()
}

// land gives each fork of w, which ends span id, a block of its own that takes
// the fork's stack to its successor, and returns the edges into those blocks:
// what the successor's facts need of the stack (a box, a reference of its
// own) runs on that fork's path alone, at the successor's start.
func (t *translation) land(b *ssa.Builder, w *walker, r reach, id int, ids []int) ([]ssa.Edge, bool) {
	succs, stacks, ok := r.forked(t.spans[id], id, w)
	if !ok {
		return nil, false
	}
	edges := make([]ssa.Edge, len(succs))
	for i, succ := range succs {
		w.block, w.stack = b.Block(), stacks[i]
		w.begin(t.spans[succ].Start)
		out, ok := w.edges([]int{succ}, r.states, ids)
		if !ok {
			return nil, false
		}
		b.Term(w.block, ssa.Terminator{Term: ssa.TermJump, Edges: out})
		edges[i] = ssa.Edge{Block: w.block}
	}
	return edges, true
}

// idle reports whether f does no native work before it leaves, and leaves only
// by fallbacks: no path returns, completes, calls or suspends, or takes a
// back edge, which are the work units a ledger credits, so nothing could pay
// for its exits. A deopt exit keeps f: the feedback it records lets a recompile run further.
func idle(f *ssa.Function) bool {
	order := graph.Order(f)
	at := make([]int, f.Len())
	for i, block := range order {
		at[block] = i
	}
	for _, block := range order {
		if slices.ContainsFunc(f.Block(block).Operations, func(o ssa.Operation) bool { return o.Op == ssa.OpCall }) {
			return false
		}
		term := f.Block(block).Terminator
		if term.Term == ssa.TermReturn || term.Term == ssa.TermComplete || term.Term == ssa.TermExit && !term.Fallback {
			return false
		}
		if slices.ContainsFunc(f.Succ(block), func(succ int) bool { return at[succ] <= at[block] }) {
			return false
		}
	}
	return true
}

func (a activation) returns() int {
	if a.function.Typ == nil {
		return 0
	}
	return len(a.function.Typ.Returns)
}

// forked pairs each span the facts at s's end flow into with the stack it
// takes: w's own for every span flow names, or each fork's for a terminator
// whose successors take different stacks. It fails for a fork past s's
// successors.
func (r reach) forked(s span, id int, w *walker) ([]int, [][]operand, bool) {
	if w.forks == nil {
		succs := r.flow(s, id)
		stacks := make([][]operand, len(succs))
		for i := range stacks {
			stacks[i] = w.stack
		}
		return succs, stacks, true
	}
	all := r.succs(s, id)
	succs, stacks := make([]int, len(w.forks)), make([][]operand, len(w.forks))
	for i, f := range w.forks {
		if f.succ >= len(all) {
			return nil, nil, false
		}
		succs[i], stacks[i] = all[f.succ], f.stack
	}
	return succs, stacks, true
}

// flow is the spans facts at s's end flow into: for a tail span, the member
// span its call jumps to, which only analysis knows.
func (r reach) flow(s span, id int) []int {
	if s.tail {
		return r.jumped(id)
	}
	return s.flow
}

// succs is the spans s continues into, by the same rule as flow.
func (r reach) succs(s span, id int) []int {
	if s.tail {
		return r.jumped(id)
	}
	return s.Succs
}

func (r reach) jumped(id int) []int {
	if j, ok := r.jumps[id]; ok {
		return []int{j}
	}
	return nil
}

// shifted returns offsets moved by offset, in a new slice.
func shifted(offsets []int, offset int) []int {
	if offsets == nil {
		return nil
	}
	out := make([]int, len(offsets))
	for i, o := range offsets {
		out[i] = o + offset
	}
	return out
}

// find returns the index of the member at address.
func (m members) find(address int) (int, bool) {
	for i, act := range m {
		if act.address == address {
			return i, true
		}
	}
	return 0, false
}
