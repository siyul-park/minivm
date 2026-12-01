package transform

import (
	"math"
	"slices"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/graph"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

type emitter struct {
	function  *ssa.Function
	constants *pool
	module    bool
	declared  []types.Type
	captures  []types.Type

	subst    map[ssa.Value]ssa.Value
	ops      [][]ssa.Operation
	terms    []ssa.Terminator
	uses     map[ssa.Value]int
	defined  map[ssa.Value]int
	homed    map[ssa.Value]bool
	home     map[ssa.Value]int
	source   map[ssa.Value]ssa.Operation
	remat    map[ssa.Value]bool
	loops    map[int]bool
	carries  map[int][]ssa.Value
	bodies   map[int]map[int]bool
	liveIn   []map[ssa.Value]bool
	placed   bool
	order    []int
	after    []int
	settled  map[ssa.Value]bool
	spare    map[ssa.Value]bool
	produced map[ssa.Value]bool
	used     map[ssa.Value]int
	refs     map[ssa.Value]types.Type
	fused    map[ssa.Value]bool

	locals []types.Type
	code   []instr.Instruction
	// tracked reports whether any operation or terminator carries a source, its
	// own or an inlined callee's; sources then runs parallel to code, each
	// instruction with the source of the operation or terminator it serves,
	// which at holds while one is lowered.
	tracked bool
	sources []uint32
	at      uint32
	floor   int
	starts  []int
	fixes   []fix
	stack   []ssa.Value
	needed  ssa.Value
	failed  bool
}

type fix struct {
	at      int
	operand int
	// block is the label the fix targets: a block, the end of the code, or a
	// stub, each a position in starts.
	block int
	// drops is, for a BR_ON_CAST_FAIL, the operands its miss target takes
	// fewer than the branch leaves; it goes through a stub that drops them.
	drops int
}

// emission is the bytecode emit wrote for a function: its code, the locals the
// code adds to the function's own, and its source positions, nil when
// tracking is disabled.
type emission struct {
	code      []byte
	locals    []types.Type
	positions []instr.Position
}

var spaceOps = [...]struct{ read, write instr.Opcode }{
	ssa.SpaceLocal:  {instr.LOCAL_GET, instr.LOCAL_SET},
	ssa.SpaceGlobal: {instr.GLOBAL_GET, instr.GLOBAL_SET},
	ssa.SpaceUpval:  {instr.UPVAL_GET, instr.UPVAL_SET},
}

func emit(function *ssa.Function, constants *pool, module bool, source *types.Function) (emission, bool) {
	e := &emitter{function: function, constants: constants, module: module, declared: source.Declared(), captures: source.Captures}
	if !e.collect() {
		return emission{}, false
	}
	e.layout()
	e.liveness()
	for range len(e.uses) + 1 {
		e.params()
		e.provision()
		walked := e.walk()
		if e.failed {
			return emission{}, false
		}
		if walked {
			if !e.assign() || !e.walk() || e.failed {
				return emission{}, false
			}
			code, positions, ok := e.link()
			return emission{code, e.locals, positions}, ok
		}
		if e.spare[e.needed] {
			delete(e.spare, e.needed)
			e.homed[e.needed] = true
			continue
		}
		if _, ok := e.source[e.needed]; ok {
			if e.remat[e.needed] {
				return emission{}, false
			}
			e.remat[e.needed] = true
			continue
		}
		if e.needed == ssa.NoValue || e.homed[e.needed] {
			return emission{}, false
		}
		e.homed[e.needed] = true
	}
	return emission{}, false
}

func (e *emitter) collect() bool {
	e.subst, e.uses, e.defined, e.homed = map[ssa.Value]ssa.Value{}, map[ssa.Value]int{}, map[ssa.Value]int{}, map[ssa.Value]bool{}
	e.source, e.remat = map[ssa.Value]ssa.Operation{}, map[ssa.Value]bool{}
	e.spare, e.produced = map[ssa.Value]bool{}, map[ssa.Value]bool{}
	e.ops, e.terms = make([][]ssa.Operation, e.function.Len()), make([]ssa.Terminator, e.function.Len())

	for id := range e.function.Len() {
		block := e.function.Block(id)
		e.tracked = e.tracked || block.Terminator.Source != 0
		for _, p := range block.Params {
			e.defined[p] = id
		}
		for _, operation := range block.Operations {
			e.tracked = e.tracked || operation.Source != 0
			if !e.accept(id, operation) {
				return false
			}
			if operation.Op == ssa.OpConst {
				e.source[operation.Results[0]] = operation
			}
		}
		term := block.Terminator
		term.Args = e.values(term.Args)
		if len(term.Edges) > 0 {
			edges := make([]ssa.Edge, len(term.Edges))
			for i, edge := range term.Edges {
				edge.Args = e.values(edge.Args)
				edges[i] = edge
			}
			term.Edges = edges
		}
		e.terms[id] = term
	}
	e.loads()
	e.carriers()

	for id := range e.function.Len() {
		for _, operation := range e.ops[id] {
			e.count(id, operation.Args)
		}
		term := e.terms[id]
		e.count(id, term.Args)
		for _, edge := range term.Edges {
			e.count(id, edge.Args)
		}
	}
	e.headers()
	e.refs = e.refTypes()
	for v, n := range e.uses {
		switch _, ok := e.source[v]; {
		case n <= 1:
		case ok:
			e.remat[v] = true
		case slices.Contains(e.carries[e.defined[v]], v) && !e.homed[v]:
			// A carried value's uses lie in different successors, so it is never
			// duplicated: a successor that reads it twice homes it.
		case e.produced[v] && !e.homed[v]:
			e.spare[v] = true
		default:
			e.homed[v] = true
		}
	}
	return true
}

// refTypes returns the static type of each ref value whose definition
// guarantees one, which a local holding it can then declare; a ref left out is
// any. A load has its slot's declared type, a constant its cell's type, a
// block param the type all its incoming values share, and an array slice the
// type of the array it slices. A value with none of these takes the type of
// the local slots it is stored to when every store sits in its defining block
// ahead of every other use, so each use reads the value as the slot narrowed
// it; a store on another path never types it.
//
// Params and slices are solved together as a lattice: unknown below every
// type, a type below any. A value is the join of its sources, a param of its
// incoming values and a slice of its array, and a source that is not a load,
// constant, stored value, param or slice is any. Values only rise, so the
// least fixpoint is the answer whatever order they are visited in, and a value
// still unknown at the end is any.
func (e *emitter) refTypes() map[ssa.Value]types.Type {
	fixed, sources := map[ssa.Value]types.Type{}, map[ssa.Value][]ssa.Value{}
	type store struct {
		at int
		t  types.Type
	}
	stores, other := map[ssa.Value][]store{}, map[ssa.Value]bool{}
	for id, ops := range e.ops {
		for i, operation := range ops {
			switch {
			case operation.Op == ssa.OpExec && operation.Code == instr.ARRAY_SLICE:
				sources[operation.Results[0]] = []ssa.Value{operation.Args[0]}
			case operation.Op == ssa.OpLoad && e.function.Type(operation.Results[0]) == ssa.TypeRef:
				if t := e.slotType(operation.Slot); t != nil {
					fixed[operation.Results[0]] = t
				}
			case operation.Op == ssa.OpConst && e.function.Type(operation.Results[0]) == ssa.TypeRef:
				if t := e.constants.typeOf(types.Boxed(operation.Const)); t != nil {
					fixed[operation.Results[0]] = t
				}
			case operation.Op == ssa.OpStore && operation.Slot.Space == ssa.SpaceLocal && operation.Slot.Index < len(e.declared):
				if v := operation.Args[0]; e.produced[v] && e.function.Type(v) == ssa.TypeRef && e.defined[v] == id {
					stores[v] = append(stores[v], store{i, e.declared[operation.Slot.Index]})
				} else {
					other[v] = true
				}
			}
		}
	}
	for _, term := range e.terms {
		for _, edge := range term.Edges {
			for i, param := range e.function.Block(edge.Block).Params {
				if e.function.Type(param) == ssa.TypeRef {
					sources[param] = append(sources[param], edge.Args[i])
				}
			}
		}
	}
	for v, list := range stores {
		if _, ok := fixed[v]; ok || other[v] || sources[v] != nil {
			continue
		}
		last, t := 0, list[0].t
		for _, s := range list {
			last = max(last, s.at)
			if !s.t.Equals(t) {
				t = types.TypeAny()
			}
		}
		early := false
		for _, operation := range e.ops[e.defined[v]][:last] {
			if operation.Op != ssa.OpStore && slices.Contains(operation.Args, v) {
				early = true
			}
		}
		if !early {
			fixed[v] = t
		}
	}

	solved := map[ssa.Value]types.Type{}
	for changed := true; changed; {
		changed = false
		for v, args := range sources {
			var joined types.Type
			for _, arg := range args {
				t := types.TypeAny()
				if _, ok := sources[arg]; ok {
					t = solved[arg]
				} else if f, ok := fixed[arg]; ok {
					t = f
				}
				switch {
				case t == nil:
				case joined == nil:
					joined = t
				case !joined.Equals(t):
					joined = types.TypeAny()
				}
			}
			if joined != nil && (solved[v] == nil || !solved[v].Equals(joined)) {
				solved[v], changed = joined, true
			}
		}
	}

	refs := fixed
	for v := range sources {
		refs[v] = types.TypeAny()
		if t := solved[v]; t != nil {
			refs[v] = t
		}
	}
	return refs
}

// slotType returns the declared type of slot, or nil when none is known.
func (e *emitter) slotType(slot ssa.Slot) types.Type {
	var declared []types.Type
	switch slot.Space {
	case ssa.SpaceLocal:
		declared = e.declared
	case ssa.SpaceGlobal:
		declared = e.constants.prog.Globals
	case ssa.SpaceUpval:
		declared = e.captures
	}
	if slot.Index < 0 || slot.Index >= len(declared) {
		return nil
	}
	return declared[slot.Index]
}

// headers marks the blocks that only jumps reach and a later block jumps back
// to. Their params live in locals, written by each jump that enters them, so
// no value travels on the operand stack across a back edge.
func (e *emitter) headers() {
	e.loops = map[int]bool{}
	reached, back := map[int]bool{}, map[int]bool{}
	for id, term := range e.terms {
		for _, edge := range term.Edges {
			if term.Term != ssa.TermJump {
				reached[edge.Block] = true
			}
			if edge.Block <= id {
				back[edge.Block] = true
			}
		}
	}
	for id := range back {
		if !reached[id] && len(e.function.Block(id).Params) > 0 {
			e.loops[id] = true
		}
	}
}

// loads makes each load of a local slot a source when no store to the slot can
// run between the load and any use of its result, so the use rereads the slot
// and the value is never homed. A use in another block than the load's is
// reached through the blocks that precede it, back to the load's block, which
// the load dominates. Nothing is a source when an opcode writes locals the IR
// does not name.
func (e *emitter) loads() {
	type site struct{ block, at int }
	stores, uses := map[int]map[int][]int{}, map[ssa.Value][]site{}
	for id, ops := range e.ops {
		for at, operation := range ops {
			if operation.Writes()&ssa.EffectLocal != 0 {
				return
			}
			if operation.Op == ssa.OpStore && operation.Slot.Space == ssa.SpaceLocal {
				if stores[operation.Slot.Index] == nil {
					stores[operation.Slot.Index] = map[int][]int{}
				}
				stores[operation.Slot.Index][id] = append(stores[operation.Slot.Index][id], at)
			}
			for _, v := range operation.Args {
				uses[v] = append(uses[v], site{id, at})
			}
		}
		term := e.terms[id]
		for _, v := range term.Args {
			uses[v] = append(uses[v], site{id, len(ops)})
		}
		for _, edge := range term.Edges {
			for _, v := range edge.Args {
				uses[v] = append(uses[v], site{id, len(ops)})
			}
		}
	}
	between := func(writes []int, from, to int) bool {
		return slices.ContainsFunc(writes, func(at int) bool { return at > from && at < to })
	}
	for id, ops := range e.ops {
		for at, operation := range ops {
			if operation.Op != ssa.OpLoad || operation.Slot.Space != ssa.SpaceLocal {
				continue
			}
			writes, intact := stores[operation.Slot.Index], true
			for _, use := range uses[operation.Results[0]] {
				if use.block == id {
					intact = intact && !between(writes[id], at, use.at)
					continue
				}
				intact = intact && !between(writes[id], at, len(ops)) && !between(writes[use.block], -1, use.at)
				reached, walk := map[int]bool{}, slices.Clone(e.function.Pred(use.block))
				for len(walk) > 0 && intact {
					block := walk[len(walk)-1]
					walk = walk[:len(walk)-1]
					if block == id || reached[block] {
						continue
					}
					reached[block] = true
					intact = len(writes[block]) == 0
					walk = append(walk, e.function.Pred(block)...)
				}
			}
			if intact {
				e.source[operation.Results[0]] = operation
			}
		}
	}
}

func (e *emitter) accept(id int, operation ssa.Operation) bool {
	switch operation.Op {
	case ssa.OpGuardKind, ssa.OpGuardShape, ssa.OpGuardValue, ssa.OpArrayView, ssa.OpBox:
		e.subst[operation.Results[0]] = e.resolve(operation.Args[0])
		return true
	case ssa.OpGuardBounds, ssa.OpRefRetain, ssa.OpRefRelease, ssa.OpState:
		return true
	case ssa.OpExec:
		if len(instr.TypeOf(operation.Code).Widths) > 0 {
			return false
		}
	case ssa.OpArrayNewDefault, ssa.OpStructNewDefault:
		return false
	case ssa.OpConst:
	case ssa.OpLoad, ssa.OpStore:
		if operation.Slot.Base != 0 || int(operation.Slot.Space) >= len(spaceOps) {
			return false
		}
	default:
		if !operation.Op.Data() {
			return false
		}
	}
	operation.Args = e.values(operation.Args)
	for _, v := range operation.Results {
		e.defined[v] = id
		e.produced[v] = true
	}
	e.ops[id] = append(e.ops[id], operation)
	return true
}

func (e *emitter) count(id int, values []ssa.Value) {
	for _, v := range values {
		e.uses[v]++
		if e.defined[v] == id || slices.Equal(e.function.Pred(id), []int{e.defined[v]}) && slices.Contains(e.carries[e.defined[v]], v) {
			continue
		}
		if _, ok := e.source[v]; ok {
			e.remat[v] = true
		} else {
			e.homed[v] = true
		}
	}
}

// carriers records, for each block whose last operation's last result is the
// condition of its branch, the operation's other results: they lie beneath
// the condition on the stack, and the branch leaves them there for its
// successors, as the bytecode did, instead of homing them. A block ending in a
// type test whose hit block casts the tested value instead carries the values
// it computes that either successor reads, except constants and loads, which
// are emitted again, so a BR_ON_CAST_FAIL leaves them beneath the value. The
// branch carries only when its two edges go to distinct blocks that it alone
// enters, that take no params, and that it passes no args.
func (e *emitter) carriers() {
	e.carries = map[int][]ssa.Value{}
	for id, term := range e.terms {
		ops := e.ops[id]
		if term.Term != ssa.TermBrIf || len(ops) == 0 || term.Edges[0].Block == term.Edges[1].Block {
			continue
		}
		if slices.ContainsFunc(term.Edges, func(edge ssa.Edge) bool {
			return len(edge.Args) > 0 || len(e.function.Block(edge.Block).Params) > 0 || !slices.Equal(e.function.Pred(edge.Block), []int{id})
		}) {
			continue
		}
		last := ops[len(ops)-1]
		n := len(last.Results)
		switch {
		case n >= 2 && last.Results[n-1] == term.Args[0]:
			e.carries[id] = last.Results[:n-1]
		case tests(last) && last.Results[0] == term.Args[0] && slices.ContainsFunc(e.ops[term.Edges[0].Block], func(operation ssa.Operation) bool {
			return operation.Op == ssa.OpRefCast && operation.Args[0] == last.Args[0]
		}):
			e.carries[id] = e.beneath(id)
		}
	}
}

// beneath returns the values block id computes, other than the tested value, that
// a successor of its type test reads, except constants and loads, which are
// emitted again: the branch leaves them beneath the tested value.
func (e *emitter) beneath(id int) []ssa.Value {
	term, ops := e.terms[id], e.ops[id]
	read := map[ssa.Value]bool{}
	mark := func(values []ssa.Value) {
		for _, v := range values {
			read[v] = true
		}
	}
	for _, edge := range term.Edges {
		for _, operation := range e.ops[edge.Block] {
			mark(operation.Args)
		}
		next := e.terms[edge.Block]
		mark(next.Args)
		for _, out := range next.Edges {
			mark(out.Args)
		}
	}
	var out []ssa.Value
	for _, operation := range ops[:len(ops)-1] {
		if len(operation.Results) != 1 {
			continue
		}
		v := operation.Results[0]
		if _, emitted := e.source[v]; !emitted && v != ops[len(ops)-1].Args[0] && read[v] {
			out = append(out, v)
		}
	}
	return out
}

func (e *emitter) params() {
	for id := range e.function.Len() {
		params := e.function.Block(id).Params
		homed := e.loops[id]
		for _, p := range params {
			homed = homed || e.homed[p]
		}
		if !homed {
			continue
		}
		for _, p := range params {
			e.homed[p] = true
		}
	}
}

// provision gives every homed value a placeholder local: whether a walk
// finds a value out of stack order does not depend on which local it has, so
// the retries that discover the homed set skip the costly assignment. The
// placeholders say nothing about which values share a local, so a walk before
// assign skips only moves that cannot change.
func (e *emitter) provision() {
	e.placed = false
	e.home = make(map[ssa.Value]int, len(e.homed))
	for v := range e.homed {
		e.home[v] = 0
	}
}

func (e *emitter) assign() bool {
	e.home, e.locals = map[ssa.Value]int{}, nil
	values := make([]ssa.Value, 0, len(e.homed))
	for v := range e.homed {
		values = append(values, v)
	}
	slices.Sort(values)

	conflicts, hints := e.conflicts(), e.hints()
	slots := e.free()
	holders := map[int][]ssa.Value{}
	for _, v := range values {
		t, ok := local(e.function.Type(v))
		if !ok {
			return false
		}
		if ref, ok := e.refs[v]; ok {
			t = ref
		}
		fits := func(s int) bool {
			return e.slot(s).Equals(t) && !slices.ContainsFunc(holders[s], func(w ssa.Value) bool { return conflicts[v][w] })
		}
		slot := slices.IndexFunc(slots, func(s int) bool {
			home, ok := e.home[hints[v]]
			return ok && s == home && fits(s)
		})
		if slot < 0 {
			slot = slices.IndexFunc(slots, fits)
		}
		if slot < 0 {
			slots = append(slots, len(e.declared)+len(e.locals))
			slot = len(slots) - 1
			if slots[slot] > math.MaxUint8 {
				return false
			}
			e.locals = append(e.locals, t)
		}
		slot = slots[slot]
		e.home[v] = slot
		holders[slot] = append(holders[slot], v)
	}
	e.placed = true
	return true
}

// hints maps each value a jump passes to a loop header to the param it
// becomes: sharing the param's local makes the move a no-op.
func (e *emitter) hints() map[ssa.Value]ssa.Value {
	hints := map[ssa.Value]ssa.Value{}
	for _, term := range e.terms {
		if term.Term != ssa.TermJump || !e.loops[term.Edges[0].Block] {
			continue
		}
		for i, param := range e.function.Block(term.Edges[0].Block).Params {
			if _, ok := hints[term.Edges[0].Args[i]]; !ok {
				hints[term.Edges[0].Args[i]] = param
			}
		}
	}
	return hints
}

// free returns the declared local slots no emitted operation reads or writes:
// promotion left them unused, so a homed value may take one.
func (e *emitter) free() []int {
	touched := map[int]bool{}
	for _, ops := range e.ops {
		for _, operation := range ops {
			switch {
			case (operation.Reads()|operation.Writes())&ssa.EffectLocal != 0:
				return nil
			case operation.Op == ssa.OpStore && operation.Slot.Space == ssa.SpaceLocal,
				operation.Op == ssa.OpLoad && operation.Slot.Space == ssa.SpaceLocal && e.uses[operation.Results[0]] > 0:
				touched[operation.Slot.Index] = true
			}
		}
	}
	var slots []int
	for slot := range e.declared {
		if !touched[slot] {
			slots = append(slots, slot)
		}
	}
	return slots
}

// conflicts returns, for each homed value, the homed values that are live
// where it is written; two such values cannot share a local.
func (e *emitter) conflicts() map[ssa.Value]map[ssa.Value]bool {
	conflicts := map[ssa.Value]map[ssa.Value]bool{}
	link := func(a, b ssa.Value) {
		if a == b {
			return
		}
		for _, v := range [2][2]ssa.Value{{a, b}, {b, a}} {
			if conflicts[v[0]] == nil {
				conflicts[v[0]] = map[ssa.Value]bool{}
			}
			conflicts[v[0]][v[1]] = true
		}
	}
	for id := range e.liveIn {
		e.live(id, func(v ssa.Value) bool { return e.homed[v] }, link)
	}
	return conflicts
}

// liveness computes, once, the values live on entering each block: every
// value a homing can ever name, which is every one but the rematerialized.
func (e *emitter) liveness() {
	e.liveIn = make([]map[ssa.Value]bool, e.function.Len())
	for id := range e.liveIn {
		e.liveIn[id] = map[ssa.Value]bool{}
	}
	tracked := func(v ssa.Value) bool {
		_, ok := e.source[v]
		return !ok
	}
	for changed := true; changed; {
		changed = false
		for id := len(e.liveIn) - 1; id >= 0; id-- {
			live := e.live(id, tracked, nil)
			if len(live) != len(e.liveIn[id]) {
				e.liveIn[id], changed = live, true
			}
		}
	}
}

// live returns the values keep admits that are live on entering block id,
// and links every such value written in the block to the values live as it is
// written.
func (e *emitter) live(id int, keep func(ssa.Value) bool, link func(a, b ssa.Value)) map[ssa.Value]bool {
	live := map[ssa.Value]bool{}
	use := func(values []ssa.Value) {
		for _, v := range values {
			if keep(v) {
				live[v] = true
			}
		}
	}
	define := func(values []ssa.Value) {
		for _, v := range values {
			if link == nil || !keep(v) {
				continue
			}
			for w := range live {
				link(v, w)
			}
			for _, w := range values {
				if keep(w) {
					link(v, w)
				}
			}
		}
		for _, v := range values {
			delete(live, v)
		}
	}

	term := e.terms[id]
	for _, edge := range term.Edges {
		for v := range e.liveIn[edge.Block] {
			if keep(v) {
				live[v] = true
			}
		}
	}
	use(term.Args)
	for _, edge := range term.Edges {
		use(edge.Args)
	}
	for i := len(e.ops[id]) - 1; i >= 0; i-- {
		operation := e.ops[id][i]
		define(operation.Results)
		use(operation.Args)
	}
	define(e.function.Block(id).Params)
	return live
}

func (e *emitter) walk() bool {
	e.code, e.sources, e.fixes, e.needed = nil, nil, nil, ssa.NoValue
	e.used, e.settled = map[ssa.Value]int{}, map[ssa.Value]bool{}
	e.starts = make([]int, e.function.Len()+1)
	e.fused = map[ssa.Value]bool{}
	for id := range e.function.Len() {
		// Layout decided by fuses before homing grew, so a paired branch can
		// have stopped fusing; one whose hit block layout placed elsewhere (the
		// lowest unplaced block led there first) stays a branch.
		test, at, ok := e.fuses(id)
		if !ok {
			continue
		}
		if hit := e.terms[id].Edges[0].Block; e.after[id] == hit {
			e.fused[test.Results[0]], e.fused[e.ops[hit][at].Results[0]] = true, true
		}
	}
	for _, id := range e.order {
		e.starts[id], e.floor = len(e.code), len(e.code)
		e.at = e.function.Block(id).Source()
		if !e.open(id) {
			return false
		}
		roots := e.rooted(id)
		for i, operation := range e.ops[id] {
			if e.elided(operation) {
				continue
			}
			e.at = operation.Source
			if !e.preload(roots[i], id) || !e.perform(operation) {
				return false
			}
			e.settle(id, i)
		}
		e.at = e.terms[id].Source
		if !e.close(id) {
			return false
		}
	}
	// A stub after the blocks drops what a branch leaves beneath its miss target.
	for i := range len(e.fixes) {
		if e.fixes[i].drops == 0 {
			continue
		}
		miss := e.fixes[i].block
		e.floor = len(e.code)
		if e.tracked {
			e.at = e.sources[e.fixes[i].at]
		}
		e.fixes[i].block = len(e.starts)
		e.starts = append(e.starts, len(e.code))
		for range e.fixes[i].drops {
			e.write(instr.DROP)
		}
		e.branch(instr.BR, miss)
	}
	e.starts[e.function.Len()] = len(e.code)
	return true
}

// preload pushes, ahead of the operation at index that starts an expression
// tree, the leading arguments of the operation after the tree: roots lists the
// trees starting here, outermost first. The tree's result then lands beside
// them instead of being homed. Each is a real load holding its own reference, so
// a trap inside the tree releases it with the rest of the stack.
func (e *emitter) preload(roots []int, id int) bool {
	for _, root := range roots {
		_, leading := e.consumer(id, root)
		for _, v := range leading {
			if !e.fetch(v) {
				return false
			}
		}
	}
	return true
}

// layout orders the blocks for emission: block 0 first, then the fall-through
// successor of the block just placed (see following), else the lowest block
// not yet placed that does not return or complete, or, when only those
// remain, the lowest.
func (e *emitter) layout() {
	n := e.function.Len()
	placed := make([]bool, n)
	e.order, e.after = nil, make([]int, n)
	dominance := graph.NewDominance(e.function)
	e.bodies = map[int]map[int]bool{}
	for _, loop := range graph.Loops(e.function, dominance) {
		e.bodies[loop.Header] = loop.Body
	}
	for len(e.order) < n {
		next := -1
		if len(e.order) > 0 {
			next = e.following(e.order[len(e.order)-1], placed)
		}
		if next < 0 {
			for id := range n {
				if placed[id] {
					continue
				}
				if next < 0 {
					next = id
				}
				if op := e.terms[id].Term; op != ssa.TermComplete && op != ssa.TermReturn {
					next = id
					break
				}
			}
		}
		placed[next] = true
		e.order = append(e.order, next)
	}
	for i, id := range e.order {
		e.after[id] = -1
		if i+1 < n {
			e.after[id] = e.order[i+1]
		}
	}
}

// following returns the fall-through successor of block id when it is not yet
// placed, else -1:
//
//   - a jump to a block that is not a loop header and that only id enters falls
//     through to it;
//   - a branch that fuses into a BR_ON_CAST_FAIL falls through to its hit edge;
//   - any other branch whose condition is not an exact-inverse comparison falls
//     through to its second edge;
//   - a comparison with an inverse keeps the walk order, since the inversion
//     already puts a following exit behind the branch, except in a loop
//     header's branch, where the edge that stays in the loop falls through so
//     an iteration takes the back edge alone.
func (e *emitter) following(id int, placed []bool) int {
	term := e.terms[id]
	if term.Term == ssa.TermJump && !e.loops[term.Edges[0].Block] && len(e.function.Pred(term.Edges[0].Block)) == 1 && !placed[term.Edges[0].Block] {
		return term.Edges[0].Block
	}
	if term.Term != ssa.TermBrIf || len(term.Edges) != 2 {
		return -1
	}
	next := term.Edges[1].Block
	if _, _, ok := e.fuses(id); ok {
		next = term.Edges[0].Block
	} else if e.inverts(id) {
		body := e.bodies[id]
		inside := [2]bool{body[term.Edges[0].Block], body[term.Edges[1].Block]}
		switch {
		case inside[0] && !inside[1]:
			next = term.Edges[0].Block
		case !inside[1] || inside[0]:
			return -1
		}
	}
	if placed[next] {
		return -1
	}
	return next
}

// inverts reports whether block id ends in a branch on a comparison with an
// exact inverse.
func (e *emitter) inverts(id int) bool {
	term, ops := e.terms[id], e.ops[id]
	if len(ops) == 0 || len(term.Args) != 1 {
		return false
	}
	last := ops[len(ops)-1]
	code, ok := codeOf(e.function, last)
	if _, inverse := invert(code); !ok || !inverse {
		return false
	}
	return len(last.Results) == 1 && last.Results[0] == term.Args[0]
}

func (e *emitter) open(id int) bool {
	params := e.function.Block(id).Params
	e.stack = nil
	if id == 0 {
		return len(params) == 0
	}
	if preds := e.function.Pred(id); len(preds) == 1 {
		// What the branch carries that this successor never reads is dropped.
		e.stack = append(e.stack, e.carried(preds[0])...)
		if v, ok := e.lifts(preds[0]); ok {
			// The hit block takes the value cast, on top of what is carried; the
			// miss block reads it, if at all, from where the branch loaded it.
			if id == e.terms[preds[0]].Edges[0].Block {
				e.stack = append(e.stack, v)
				return true
			}
			e.write(instr.DROP)
		}
		for len(e.stack) > 0 && !e.liveIn[id][e.stack[len(e.stack)-1]] {
			e.write(instr.DROP)
			e.stack = e.stack[:len(e.stack)-1]
		}
	}
	if len(params) == 0 || e.loops[id] {
		return true
	}
	if !e.homed[params[0]] {
		e.stack = append(e.stack, params...)
		return true
	}
	for i := len(params) - 1; i >= 0; i-- {
		e.write(instr.LOCAL_SET, uint64(e.home[params[i]]))
	}
	return true
}

// settle stores operation's result to the loop param it feeds as soon as it is
// computed, so the code runs the producer and its store back to back, when
// nothing computed after it reads that param's local. The final walk only: a
// placeholder home says nothing about which values share a local.
func (e *emitter) settle(id, index int) {
	term := e.terms[id]
	if !e.placed || term.Term != ssa.TermJump || !e.loops[term.Edges[0].Block] {
		return
	}
	edge, operation := term.Edges[0], e.ops[id][index]
	if len(operation.Results) != 1 || len(e.stack) == 0 {
		return
	}
	v := operation.Results[0]
	at := slices.Index(edge.Args, v)
	if at < 0 || e.stack[len(e.stack)-1] != v || e.uses[v] != 1 {
		return
	}
	if e.homed[v] || e.remat[v] {
		return
	}
	dest := e.home[e.function.Block(edge.Block).Params[at]]
	reads := func(w ssa.Value) bool { return e.homed[w] && e.home[w] == dest }
	for _, w := range edge.Args {
		if w != v && !e.settled[w] && reads(w) {
			return
		}
	}
	for _, later := range e.ops[id][index+1:] {
		if slices.ContainsFunc(later.Args, reads) {
			return
		}
	}
	e.used[v]++
	e.write(instr.LOCAL_SET, uint64(dest))
	e.stack = e.stack[:len(e.stack)-1]
	e.settled[v] = true
}

func (e *emitter) close(id int) bool {
	term := e.terms[id]
	switch term.Term {
	case ssa.TermReturn:
		if !e.load(term.Args) {
			return false
		}
		e.write(instr.RETURN)
	case ssa.TermComplete:
		if !e.module || !e.carry(term.Args) {
			return false
		}
		if e.after[id] >= 0 {
			e.branch(instr.BR, e.function.Len())
		}
	case ssa.TermJump:
		edge := term.Edges[0]
		args, moves := edge.Args, []int(nil)
		if e.loops[edge.Block] {
			args = nil
			for i, param := range e.function.Block(edge.Block).Params {
				// An argument already in its param's local, or stored as it was computed, needs no move.
				if home, ok := e.home[edge.Args[i]]; ok && (edge.Args[i] == param || e.placed && home == e.home[param]) || e.settled[edge.Args[i]] {
					continue
				}
				args, moves = append(args, edge.Args[i]), append(moves, e.home[param])
			}
		}
		if !e.carry(args) {
			return false
		}
		for i := len(moves) - 1; i >= 0; i-- {
			e.write(instr.LOCAL_SET, uint64(moves[i]))
		}
		e.stack = e.stack[:len(e.stack)-len(moves)]
		e.leave(id, edge.Block)
	case ssa.TermBrIf, ssa.TermBrTable:
		if term.Term == ssa.TermBrIf && e.fused[term.Args[0]] {
			args := append(slices.Clone(term.Edges[0].Args), e.carried(id)...)
			if v, ok := e.lifts(id); ok {
				args = append(args, v)
			}
			if !e.carry(args) {
				return false
			}
			test, _, _ := e.fuses(id)
			e.write(instr.BR_ON_CAST_FAIL, uint64(test.Shape.Index), 0)
			e.fixes = append(e.fixes, fix{at: len(e.code) - 1, operand: 1, block: term.Edges[1].Block, drops: len(term.Edges[0].Args) - len(term.Edges[1].Args)})
			return true
		}
		wide, ok := widest(term.Edges)
		if !ok || !e.carry(append(append(slices.Clone(term.Edges[wide].Args), e.carried(id)...), term.Args[0])) {
			return false
		}
		e.stack = e.stack[:len(e.stack)-1]
		if term.Term == ssa.TermBrTable {
			for _, edge := range term.Edges {
				if len(edge.Args) != len(term.Edges[wide].Args) {
					return false
				}
			}
			e.table(term.Edges)
			return true
		}
		extra := len(term.Edges[wide].Args) - len(term.Edges[1-wide].Args)
		// A back edge, which a branch closing a loop takes, keeps its args beneath
		// nothing to drop: the loop is left to its locals.
		if extra != 0 && (term.Edges[0].Block <= id || term.Edges[1].Block <= id) {
			return false
		}
		// The branch takes the wide edge when the other path must drop what only
		// that edge carries, else the first edge, unless the second can be taken
		// by inverting the comparison so the first falls through.
		taken := 0
		inverse, invertible := instr.Opcode(0), false
		if last := len(e.code) - 1; last >= e.floor {
			inverse, invertible = invert(e.code[last].Opcode())
		}
		switch {
		case extra > 0:
			taken = wide
		case term.Edges[0].Block == e.after[id] && invertible:
			taken = 1
		}
		switch {
		case taken == 1 && invertible:
			e.code[len(e.code)-1] = instr.MustNew(inverse)
		case taken == 1:
			e.write(instr.I32_EQZ)
		}
		e.branch(instr.BR_IF, term.Edges[taken].Block)
		for range extra {
			e.write(instr.DROP)
		}
		e.leave(id, term.Edges[1-taken].Block)
	default:
		return false
	}
	return true
}

// lifts returns the value the BR_ON_CAST_FAIL ending block id leaves on top
// of what the block carries, cast on the hit edge, when its edges carry no
// args.
func (e *emitter) lifts(id int) (ssa.Value, bool) {
	term := e.terms[id]
	if term.Term != ssa.TermBrIf || !e.fused[term.Args[0]] || len(term.Edges[0].Args) > 0 {
		return ssa.NoValue, false
	}
	return e.casts(id), true
}

// fuses reports whether block id ends in a type test whose branch is a
// BR_ON_CAST_FAIL: the hit block, which only this branch enters, first casts
// the tested value to the tested type. Either the hit edge carries the value
// on top of the args the miss edge carries, with or without the value itself,
// or neither edge carries args, the miss block too is entered by this branch
// alone, and the branch leaves the value on top of what it carries. A cast
// param that a local holds would receive the cast value, a module's miss edge
// carries what the hit edge does, and values loaded ahead of the cast would
// bury it. It returns the test and the index of the cast in the hit block. The
// layout decides by it before homing grows, and the emission again after, so
// a branch the layout paired with its hit block may emit unfused.
func (e *emitter) fuses(id int) (ssa.Operation, int, bool) {
	term, ops := e.terms[id], e.ops[id]
	if term.Term != ssa.TermBrIf || len(term.Edges) != 2 || len(ops) == 0 {
		return ssa.Operation{}, 0, false
	}
	test := ops[len(ops)-1]
	hit, miss := term.Edges[0], term.Edges[1]
	if !tests(test) || test.Results[0] != term.Args[0] || e.uses[term.Args[0]] != 1 ||
		len(miss.Args) > len(hit.Args) || !slices.Equal(hit.Args[:len(miss.Args)], miss.Args) ||
		hit.Block == miss.Block || e.loops[hit.Block] || e.loops[miss.Block] || !slices.Equal(e.function.Pred(hit.Block), []int{id}) ||
		len(e.function.Block(hit.Block).Params) != len(hit.Args) || len(e.function.Block(miss.Block).Params) != len(miss.Args) {
		return ssa.Operation{}, 0, false
	}
	operand := e.casts(id)
	if len(hit.Args) > 0 && (hit.Args[len(hit.Args)-1] != test.Args[0] || e.uses[operand] != 1 || e.homed[operand]) ||
		len(hit.Args) == 0 && !slices.Equal(e.function.Pred(miss.Block), []int{id}) ||
		e.module && len(miss.Args) != len(hit.Args) {
		return ssa.Operation{}, 0, false
	}
	for i, operation := range e.ops[hit.Block] {
		if !e.elided(operation) {
			return test, i, operation.Op == ssa.OpRefCast && operation.Args[0] == operand && operation.Shape.Index == test.Shape.Index && len(e.rooted(hit.Block)[i]) == 0
		}
	}
	return ssa.Operation{}, 0, false
}

// casts returns the value block id's hit block casts: the hit block's last
// param, or the tested value when the hit edge carries no args.
func (e *emitter) casts(id int) ssa.Value {
	hit := e.terms[id].Edges[0]
	if len(hit.Args) == 0 {
		return e.ops[id][len(e.ops[id])-1].Args[0]
	}
	params := e.function.Block(hit.Block).Params
	return params[len(params)-1]
}

// rooted returns, by the index of its first operation, each expression tree of
// block id whose result is the argument, after leading ones to load, of the next
// operation emitted: the leading arguments are rematerialized or homed, and not
// produced or read inside the tree. A start lists its roots outermost first.
func (e *emitter) rooted(id int) map[int][]int {
	roots := map[int][]int{}
	for root, operation := range e.ops[id] {
		if e.elided(operation) {
			continue
		}
		start := e.tree(id, root)
		if start < 0 {
			continue
		}
		consumer, leading := e.consumer(id, root)
		if consumer < 0 || len(leading) == 0 {
			continue
		}
		inside := e.ops[id][start : root+1]
		if !slices.ContainsFunc(leading, func(v ssa.Value) bool {
			return slices.ContainsFunc(inside, func(o ssa.Operation) bool {
				return !e.elided(o) && slices.Contains(o.Results, v) || slices.Contains(o.Args, v)
			})
		}) {
			roots[start] = append(roots[start], root)
		}
	}
	for _, list := range roots {
		slices.Reverse(list)
	}
	return roots
}

// tree returns the index of the first operation of the expression tree rooted
// at the operation at root, or -1: every argument is rematerialized or homed,
// or the single-use result of the operation emitted just before, itself such a
// tree, so the tree is a contiguous run of operations that leaves one value. A
// tree does not enter a frame.
func (e *emitter) tree(id, root int) int {
	operation := e.ops[id][root]
	if len(operation.Results) != 1 || operation.Writes()&ssa.EffectFrame != 0 {
		return -1
	}
	start := root
	for i := len(operation.Args) - 1; i >= 0; i-- {
		v := operation.Args[i]
		if e.remat[v] || e.homed[v] {
			continue
		}
		before := start - 1
		for before >= 0 && e.elided(e.ops[id][before]) {
			before--
		}
		if before < 0 || e.uses[v] != 1 || !slices.Equal(e.ops[id][before].Results, []ssa.Value{v}) {
			return -1
		}
		if start = e.tree(id, before); start < 0 {
			return -1
		}
	}
	return start
}

// consumer returns the index of the operation emitted after the one at root
// when it reads root's result as an argument behind others, and those leading
// arguments, which are rematerialized or homed; else -1.
func (e *emitter) consumer(id, root int) (int, []ssa.Value) {
	result := e.ops[id][root].Results[0]
	if e.homed[result] || e.remat[result] || e.uses[result] != 1 {
		return -1, nil
	}
	next := root + 1
	for next < len(e.ops[id]) && e.elided(e.ops[id][next]) {
		next++
	}
	if next == len(e.ops[id]) {
		return -1, nil
	}
	args := e.ops[id][next].Args
	at := slices.Index(args, result)
	if at <= 0 || slices.ContainsFunc(args[:at], func(v ssa.Value) bool { return !e.remat[v] && !e.homed[v] }) {
		return -1, nil
	}
	return next, args[:at]
}

// elided reports whether the walk emits nothing for operation: a value it
// rematerializes at each use, or one nothing reads.
func (e *emitter) elided(operation ssa.Operation) bool {
	if tests(operation) && e.fused[operation.Results[0]] {
		return true
	}
	return (operation.Op == ssa.OpConst || operation.Op == ssa.OpLoad) && (e.remat[operation.Results[0]] || e.uses[operation.Results[0]] == 0)
}

// carried returns the values block id's branch leaves on the stack for its
// successors: the ones it carries that are neither homed nor unused.
func (e *emitter) carried(id int) []ssa.Value {
	var values []ssa.Value
	for _, v := range e.carries[id] {
		if !e.homed[v] && e.uses[v] > 0 {
			values = append(values, v)
		}
	}
	return values
}

func (e *emitter) carry(args []ssa.Value) bool {
	if !e.load(args) {
		return false
	}
	if len(e.stack) != len(args) {
		e.needed = e.stack[0]
		return false
	}
	return true
}

func (e *emitter) load(args []ssa.Value) bool {
	for _, v := range args {
		e.used[v]++
	}
	at := 0
	for n := min(len(args), len(e.stack)); n > 0; n-- {
		if slices.Equal(e.stack[len(e.stack)-n:], args[:n]) {
			at = n
			break
		}
	}
	for _, v := range args[at:] {
		if !e.fetch(v) {
			return false
		}
	}
	return true
}

// fetch pushes v, a value that is rematerialized or homed.
func (e *emitter) fetch(v ssa.Value) bool {
	if e.remat[v] {
		return e.perform(e.source[v])
	}
	slot, ok := e.home[v]
	if !ok {
		e.needed = v
		return false
	}
	e.write(instr.LOCAL_GET, uint64(slot))
	e.stack = append(e.stack, v)
	return true
}

func (e *emitter) perform(operation ssa.Operation) bool {
	if !e.load(operation.Args) {
		return false
	}
	if operation.Op == ssa.OpRefCast && e.fused[operation.Results[0]] {
		// The branch into this block cast the value already.
		e.stack = e.stack[:len(e.stack)-1]
		return e.results(operation.Results)
	}
	if operation.Op == ssa.OpRefCastable {
		// A branch needs its target: only the fusion with the cast emits it.
		e.failed = true
		return false
	}
	// A value this operation alone consumes off the stack, with a use to
	// come, is duplicated rather than homed; a later use that is not next on
	// the stack makes the walk fail and homes it. An operation that can trap
	// or enter a frame keeps the stack its caller left, which a trap exposes.
	if len(operation.Args) == 1 && len(operation.Results) == 0 && !operation.Traps() && operation.Writes()&ssa.EffectFrame == 0 && e.spare[operation.Args[0]] && e.used[operation.Args[0]] < e.uses[operation.Args[0]] {
		e.write(instr.DUP)
		e.stack = append(e.stack, operation.Args[0])
	}
	switch operation.Op {
	case ssa.OpConst:
		if !e.constant(e.function.Type(operation.Results[0]), operation.Const) {
			return false
		}
	case ssa.OpLoad:
		e.write(spaceOps[operation.Slot.Space].read, uint64(operation.Slot.Index))
	case ssa.OpStore:
		e.write(spaceOps[operation.Slot.Space].write, uint64(operation.Slot.Index))
	default:
		code, ok := codeOf(e.function, operation)
		if !ok {
			e.failed = true
			return false
		}
		var operands []uint64
		if operation.Op == ssa.OpRefTest || operation.Op == ssa.OpRefCast {
			operands = append(operands, uint64(operation.Shape.Index))
		}
		e.write(code, operands...)
	}
	e.stack = e.stack[:len(e.stack)-len(operation.Args)]
	return e.results(operation.Results)
}

func (e *emitter) results(results []ssa.Value) bool {
	e.stack = append(e.stack, results...)
	for i := len(results) - 1; i >= 0; i-- {
		v := results[i]
		if !e.homed[v] && e.uses[v] > 0 {
			for _, under := range results[:i] {
				if e.homed[under] || e.uses[under] == 0 {
					e.needed = v
					return false
				}
			}
			return true
		}
		if e.homed[v] {
			e.write(instr.LOCAL_SET, uint64(e.home[v]))
		} else {
			e.write(instr.DROP)
		}
		e.stack = e.stack[:len(e.stack)-1]
	}
	return true
}

func (e *emitter) leave(id, next int) {
	if next != e.after[id] {
		e.branch(instr.BR, next)
	}
}

func (e *emitter) branch(operation instr.Opcode, block int) {
	e.write(operation, 0)
	e.fixes = append(e.fixes, fix{at: len(e.code) - 1, block: block})
}

func (e *emitter) table(edges []ssa.Edge) {
	operands := make([]uint64, len(edges)+1)
	operands[0] = uint64(len(edges) - 1)
	e.write(instr.BR_TABLE, operands...)
	for i, edge := range edges {
		e.fixes = append(e.fixes, fix{at: len(e.code) - 1, operand: i + 1, block: edge.Block})
	}
}

func (e *emitter) constant(t ssa.Type, w uint64) bool {
	var c types.Boxed
	switch t {
	case ssa.TypeI32:
		e.write(instr.I32_CONST, uint64(uint32(w)))
		return true
	case ssa.TypeI64:
		e.write(instr.I64_CONST, w)
		return true
	case ssa.TypeF32:
		e.write(instr.F32_CONST, uint64(uint32(w)))
		return true
	case ssa.TypeF64:
		e.write(instr.F64_CONST, w)
		return true
	case ssa.TypeRef:
		if w == uint64(types.BoxedNull) {
			e.write(instr.REF_NULL)
			return true
		}
		c = types.Boxed(w)
	case ssa.TypeI1:
		c = types.BoxI1(w != 0)
	case ssa.TypeI8:
		c = types.BoxI8(int8(w))
	}
	index, ok := e.constants.intern(c)
	if !ok || index > math.MaxUint16 {
		return false
	}
	e.write(instr.CONST_GET, uint64(index))
	return true
}

func (e *emitter) link() ([]byte, []instr.Position, bool) {
	offsets := make([]int, len(e.code)+1)
	at := 0
	for i, inst := range e.code {
		offsets[i] = at
		at += inst.Width()
	}
	offsets[len(e.code)] = at

	for _, fix := range e.fixes {
		target := offsets[e.starts[fix.block]]
		delta := target - offsets[fix.at] - e.code[fix.at].Width()
		if delta < math.MinInt16 || delta > math.MaxInt16 {
			return nil, nil, false
		}
		e.code[fix.at].SetOperand(fix.operand, uint64(delta))
	}
	var positions []instr.Position
	if e.tracked {
		// Source 0 runs are entries too, so the table covers all of the code.
		for i, source := range e.sources {
			if i == 0 || source != e.sources[i-1] {
				positions = append(positions, instr.Position{IP: offsets[i], Source: source})
			}
		}
	}
	return instr.Marshal(e.code), positions, true
}

func (e *emitter) write(op instr.Opcode, operands ...uint64) {
	source := e.at
	if op == instr.LOCAL_GET && len(e.code) > e.floor {
		// A reload of a typed ref recovers the type the local declares; a tee
		// would keep the value's own, which the analysis may not know.
		t := e.slot(int(operands[0]))
		typed := t.Kind() == types.KindRef && !t.Equals(types.TypeAny())
		if last := e.code[len(e.code)-1]; last.Opcode() == instr.LOCAL_SET && last.Operand(0) == operands[0] && !typed {
			// The tee takes the set's place, and its source.
			e.code = e.code[:len(e.code)-1]
			if e.tracked {
				source = e.sources[len(e.sources)-1]
				e.sources = e.sources[:len(e.sources)-1]
			}
			op = instr.LOCAL_TEE
		}
	}
	inst, err := instr.New(op, operands...)
	if err != nil {
		e.failed = true
		return
	}
	e.code = append(e.code, inst)
	if e.tracked {
		e.sources = append(e.sources, source)
	}
}

// slot returns the type of local slot, declared or new.
func (e *emitter) slot(slot int) types.Type {
	if slot < len(e.declared) {
		return e.declared[slot]
	}
	if slot-len(e.declared) < len(e.locals) {
		return e.locals[slot-len(e.declared)]
	}
	return types.TypeAny()
}

func (e *emitter) values(vals []ssa.Value) []ssa.Value {
	out := make([]ssa.Value, len(vals))
	for i, v := range vals {
		out[i] = e.resolve(v)
	}
	return out
}

func (e *emitter) resolve(v ssa.Value) ssa.Value {
	for {
		at, ok := e.subst[v]
		if !ok {
			return v
		}
		v = at
	}
}

// widest returns the index of the edge whose args every edge's args begin:
// the stack a branch leaves for the edge with the most args holds the others'
// args beneath what only it carries. For the equal args of a uniform branch it
// is the first edge.
func widest(edges []ssa.Edge) (int, bool) {
	wide := 0
	for i, edge := range edges {
		if len(edge.Args) > len(edges[wide].Args) {
			wide = i
		}
	}
	for _, edge := range edges {
		if !slices.Equal(edges[wide].Args[:len(edge.Args)], edge.Args) {
			return 0, false
		}
	}
	return wide, true
}

func local(t ssa.Type) (types.Type, bool) {
	switch t {
	case ssa.TypeI1:
		return types.TypeI1(), true
	case ssa.TypeI8:
		return types.TypeI8(), true
	case ssa.TypeI32:
		return types.TypeI32(), true
	case ssa.TypeI64:
		return types.TypeI64(), true
	case ssa.TypeF32:
		return types.TypeF32(), true
	case ssa.TypeF64:
		return types.TypeF64(), true
	case ssa.TypeRef:
		return types.TypeAny(), true
	default:
		return nil, false
	}
}

// tests reports whether operation is a type test that a branch on it fuses
// with the cast it guards: BR_ON_CAST_FAIL tests by the cast rule, which an
// exact ref.test equals for every target but a struct, which a struct that
// extends it casts to, and any, to which every value casts.
func tests(operation ssa.Operation) bool {
	switch operation.Op {
	case ssa.OpRefCastable:
		return true
	case ssa.OpRefTest:
		return operation.Shape.Form != ssa.FormStruct && operation.Shape.Form != ssa.FormAny
	default:
		return false
	}
}
