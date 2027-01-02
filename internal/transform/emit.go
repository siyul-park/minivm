package transform

import (
	"math"
	"slices"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/types"
)

type emitter struct {
	function  *ssa.Function
	constants *pool
	module    bool
	declared  []types.Type
	captures  []types.Type
	returns   []types.Type

	subst   map[ssa.Value]ssa.Value
	ops     [][]ssa.Operation
	terms   []ssa.Terminator
	uses    map[ssa.Value]int
	defined map[ssa.Value]int
	homed   map[ssa.Value]bool
	home    map[ssa.Value]int
	source  map[ssa.Value]ssa.Operation
	remat   map[ssa.Value]bool
	loops   map[int]bool
	carries map[int][]ssa.Value
	// steps are the walker steps (ssa.OpNext) that end their blocks, by
	// block: close emits each as the RESUME that branches. walks are the
	// blocks a walker is held on the operand stack through, beneath every
	// other value, by block, and walkers those walkers.
	steps    map[int]ssa.Operation
	walks    map[int]ssa.Value
	walkers  map[ssa.Value]bool
	bodies   map[int]map[int]bool
	liveIn   []map[ssa.Value]bool
	placed   bool
	order    []int
	after    []int
	settled  map[ssa.Value]bool
	spare    map[ssa.Value]bool
	produced map[ssa.Value]bool
	// last is, for a value its own block alone reads, the index of the last
	// operation that does, the terminator's being the operation count.
	last map[ssa.Value]int
	refs map[ssa.Value]types.Type
	kept map[ssa.Value]bool
	// trees is, by block, the tree result of each of its first operations.
	trees [][]int
	// empty lists, by block, the operations a walk of it last found the operand
	// stack empty at, but for the walker of a walk's body.
	empty [][]int
	// index is the position in its block of the operation that defines a value.
	index map[ssa.Value]int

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
	// base is how many walkers lie beneath the stack's other values.
	base   int
	needed ssa.Value
	failed bool
}

type fix struct {
	at      int
	operand int
	// block is the label the fix targets: a block, the end of the code, or a
	// stub, each a position in starts.
	block int
	// drops is, for a branch on a type test that keeps the tested value, the
	// operands its miss target takes fewer than the branch leaves; it goes
	// through a stub that drops them.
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

func emit(m *pass.Manager, function *ssa.Function, constants *pool, module bool, source *types.Function) (emission, bool) {
	e := &emitter{function: function, constants: constants, module: module, declared: source.Declared(), captures: source.Captures}
	if source.Typ != nil {
		e.returns = source.Typ.Returns
	}
	if !e.collect() {
		return emission{}, false
	}
	e.layout(m)
	e.liveness()
	if !e.search() || !e.assign() || !e.walk() {
		return emission{}, false
	}
	code, positions, ok := e.link()
	return emission{code, e.locals, positions}, ok
}

// search finds the values that need a local: it walks the blocks in emission
// order and, where one needs a value the operand stack does not hold, homes it
// and walks again what the home may change: the blocks that mention the value,
// their successors, which take what they leave on the stack, and the branches
// that stop keeping it. The block that defines it is walked from the last point
// before the definition at which the operand stack was empty, or held only the
// walker of the loop: nothing there waits for a later operation, so the code
// before it is the same either way.
func (e *emitter) search() bool {
	clear(e.trees)
	e.home = make(map[ssa.Value]int, len(e.homed))
	for id := range e.function.Len() {
		params := e.function.Block(id).Params
		if e.loops[id] || slices.ContainsFunc(params, func(p ssa.Value) bool { return e.homed[p] }) {
			for _, p := range params {
				e.homed[p] = true
			}
		}
	}
	for v := range e.homed {
		e.home[v] = 0
	}

	mentions, n := e.mentions(), len(e.order)
	position, from, dirty := make([]int, n), make([]int, n), make([]bool, n)
	for at, id := range e.order {
		position[id], dirty[at] = at, true
		e.pair(id)
	}
	next := 0
	touch := func(id int) {
		from[id], dirty[position[id]] = 0, true
		next = min(next, position[id])
	}
	for next < n {
		id := e.order[next]
		if !dirty[next] {
			next++
			continue
		}
		e.needed = ssa.NoValue
		if e.block(id, from[id]) {
			dirty[next] = false
			continue
		}
		v := e.needed
		if e.failed || !e.reread(v) {
			return false
		}
		changed := []ssa.Value{v}
		if params := e.function.Block(e.defined[v]).Params; slices.Contains(params, v) {
			changed = params
		}
		touch(id)
		for _, v := range changed {
			if !e.remat[v] {
				e.homed[v], e.home[v] = true, 0
			}
			for _, block := range mentions[v] {
				known := 0
				if e.defined[v] == block {
					known = e.index[v]
				}
				e.trees[block] = e.trees[block][:min(len(e.trees[block]), known)]
				for _, near := range append(slices.Clone(e.function.Pred(block)), block) {
					if e.pair(near) {
						e.trees[near] = nil
					} else if near != block {
						continue
					}
					touch(near)
					for _, edge := range e.terms[near].Edges {
						touch(edge.Block)
					}
				}
			}
		}
		if at, ok := e.index[v]; ok && e.defined[v] == id {
			if i, _ := slices.BinarySearch(e.empty[id], at+1); i > 0 {
				from[id] = e.empty[id][i-1]
			}
		}
	}
	return true
}

// reread decides how v, which a walk needed and did not find on the stack,
// is read from now on: emitted again at each use when it is a source, else from
// a local. It reports false when that is decided already, or v is a walker,
// which the stack alone holds.
func (e *emitter) reread(v ssa.Value) bool {
	if e.spare[v] {
		delete(e.spare, v)
		e.homed[v] = true
		return true
	}
	if _, ok := e.source[v]; ok {
		again := e.remat[v]
		e.remat[v] = true
		return !again
	}
	if v == ssa.NoValue || e.homed[v] || e.walkers[v] {
		return false
	}
	e.homed[v] = true
	return true
}

// mentions returns, for each value, the blocks that define or read it, and
// records in index the operation that defines it in its block.
func (e *emitter) mentions() map[ssa.Value][]int {
	mentions := map[ssa.Value][]int{}
	e.index = map[ssa.Value]int{}
	for id, ops := range e.ops {
		mention := func(values []ssa.Value) {
			for _, v := range values {
				if at := mentions[v]; len(at) == 0 || at[len(at)-1] != id {
					mentions[v] = append(at, id)
				}
			}
		}
		mention(e.function.Block(id).Params)
		for at, operation := range ops {
			mention(operation.Args)
			mention(operation.Results)
			for _, v := range operation.Results {
				e.index[v] = at
			}
		}
		mention(e.terms[id].Args)
		for _, edge := range e.terms[id].Edges {
			mention(edge.Args)
		}
	}
	return mentions
}

// pair decides whether the branch that ends block id keeps its tested value
// (see keeps), and reports whether that changed.
func (e *emitter) pair(id int) bool {
	// Layout decided by keeps before homing grew, so a paired branch can have
	// stopped keeping its value; one whose hit block layout placed elsewhere (the
	// lowest unplaced block led there first) stays a branch.
	term := e.terms[id]
	kept := e.keeps(id) && e.after[id] == term.Edges[0].Block
	if len(term.Args) != 1 || term.Term != ssa.TermBrIf || kept == e.kept[term.Args[0]] {
		return false
	}
	e.kept[term.Args[0]] = kept
	return true
}

func (e *emitter) collect() bool {
	e.subst, e.uses, e.defined, e.homed = map[ssa.Value]ssa.Value{}, map[ssa.Value]int{}, map[ssa.Value]int{}, map[ssa.Value]bool{}
	e.source, e.remat = map[ssa.Value]ssa.Operation{}, map[ssa.Value]bool{}
	e.spare, e.produced, e.last = map[ssa.Value]bool{}, map[ssa.Value]bool{}, map[ssa.Value]int{}
	e.kept, e.trees, e.empty = map[ssa.Value]bool{}, make([][]int, e.function.Len()), make([][]int, e.function.Len())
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
	if !e.stepped() {
		return false
	}

	for id := range e.function.Len() {
		for at, operation := range e.ops[id] {
			e.count(id, at, operation.Args)
		}
		term := e.terms[id]
		e.count(id, len(e.ops[id]), term.Args)
		for _, edge := range term.Edges {
			e.count(id, len(e.ops[id]), edge.Args)
		}
	}
	for _, step := range e.steps {
		if e.uses[step.Results[0]] != 1 || e.uses[step.Args[0]] != 1 {
			return false
		}
		// The stack holds the walker, never a local.
		delete(e.homed, step.Args[0])
	}
	e.narrows()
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

// narrows homes the results of int.narrow, which no opcode performs: the local
// that holds one converts it. One whose only use puts it in a place of its type
// is converted there.
func (e *emitter) narrows() {
	placed := map[ssa.Value]bool{}
	for id, ops := range e.ops {
		for _, operation := range ops {
			if operation.Op != ssa.OpStore {
				continue
			}
			v, t := operation.Args[0], e.slotType(operation.Slot)
			placed[v] = t != nil && ssa.TypeOf(t.Kind()) == e.function.Type(v)
		}
		if term := e.terms[id]; term.Term == ssa.TermReturn {
			for i, v := range term.Args {
				placed[v] = ssa.TypeOf(e.returns[i].Kind()) == e.function.Type(v)
			}
		}
	}
	for _, ops := range e.ops {
		for _, operation := range ops {
			if operation.Op != ssa.OpIntNarrow {
				continue
			}
			if v := operation.Results[0]; e.uses[v] > 1 || !placed[v] {
				e.homed[v] = true
			}
		}
	}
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
	stores, uses := map[int]map[int][]int{}, map[ssa.Value][]ssa.Definition{}
	for id, ops := range e.ops {
		for at, operation := range ops {
			if operation.Writes()&instr.Local != 0 {
				return
			}
			if operation.Op == ssa.OpStore && operation.Slot.Space == ssa.SpaceLocal {
				if stores[operation.Slot.Index] == nil {
					stores[operation.Slot.Index] = map[int][]int{}
				}
				stores[operation.Slot.Index][id] = append(stores[operation.Slot.Index][id], at)
			}
			for _, v := range operation.Args {
				uses[v] = append(uses[v], ssa.Definition{Block: id, Index: at})
			}
		}
		term := e.terms[id]
		for _, v := range term.Args {
			uses[v] = append(uses[v], ssa.Definition{Block: id, Index: len(ops)})
		}
		for _, edge := range term.Edges {
			for _, v := range edge.Args {
				uses[v] = append(uses[v], ssa.Definition{Block: id, Index: len(ops)})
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
				if use.Block == id {
					intact = intact && !between(writes[id], at, use.Index)
					continue
				}
				intact = intact && !between(writes[id], at, len(ops)) && !between(writes[use.Block], -1, use.Index)
				reached, walk := map[int]bool{}, slices.Clone(e.function.Pred(use.Block))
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
		// The one operand of an Immediate opcode is the operation's Const.
		if n := len(instr.TypeOf(operation.Code).Widths); n > 1 || n == 1 && !ssa.Immediate(operation.Code) {
			return false
		}
	case ssa.OpArrayNewDefault, ssa.OpStructNewDefault:
		return false
	case ssa.OpCall:
		if operation.Shape.Form == ssa.FormResume {
			return false
		}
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

func (e *emitter) count(id, at int, values []ssa.Value) {
	for _, v := range values {
		e.uses[v]++
		e.last[v] = at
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
// are emitted again, so the branch leaves them beneath the value. The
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
		case last.Op == ssa.OpRefTest && last.Results[0] == term.Args[0] && slices.ContainsFunc(e.ops[term.Edges[0].Block], func(operation ssa.Operation) bool {
			return operation.Op == ssa.OpRefCast && operation.Args[0] == last.Args[0]
		}):
			e.carries[id] = e.beneath(id)
		}
	}
}

// stepped records each block that ends in a walker step and a branch on its
// presence, and the blocks its walker is held on the stack through, and
// reports whether every step can be emitted as the RESUME it came from, which
// holds the walker on the stack alone, so that it steps in place: a load from
// a local would leave a second reference. The step is the block's last
// operation, its presence result only the branch reads, and its two edges go
// to distinct blocks that it alone enters, that take no params, and that it
// passes no args. Its walker is the result of a *.iter that only the step
// reads. The blocks the walker is held through are the one its *.iter's block
// jumps to, or the hit block when the step ends that block, and every block
// they reach but through the end of the walk: each is entered only from them
// or from the *.iter's block, and returns or completes nowhere, so every path
// ends at the step. A hit leaves the element's values on the stack for the hit
// block, as carried values.
func (e *emitter) stepped() bool {
	e.steps, e.walks, e.walkers = map[int]ssa.Operation{}, map[int]ssa.Value{}, map[ssa.Value]bool{}
	for id, ops := range e.ops {
		at := slices.IndexFunc(ops, func(operation ssa.Operation) bool { return operation.Op == ssa.OpNext })
		if at < 0 {
			continue
		}
		step, term := ops[at], e.terms[id]
		if at != len(ops)-1 || term.Term != ssa.TermBrIf || term.Args[0] != step.Results[0] || term.Edges[0].Block == term.Edges[1].Block {
			return false
		}
		for _, edge := range term.Edges {
			if len(edge.Args) > 0 || len(e.function.Block(edge.Block).Params) > 0 || !slices.Equal(e.function.Pred(edge.Block), []int{id}) {
				return false
			}
		}
		e.steps[id], e.carries[id] = step, step.Results[1:]
	}
	for id, step := range e.steps {
		walker := step.Args[0]
		made, ok := e.defined[walker]
		if !ok || e.walkers[walker] || !slices.ContainsFunc(e.ops[made], func(operation ssa.Operation) bool {
			return operation.Op == ssa.OpExec && iterates(operation.Code) && slices.Contains(operation.Results, walker)
		}) {
			return false
		}
		e.walkers[walker] = true
		root := e.terms[id].Edges[0].Block
		if made != id {
			if e.terms[made].Term != ssa.TermJump {
				return false
			}
			root = e.terms[made].Edges[0].Block
		}
		for queue := []int{root}; len(queue) > 0; queue = queue[1:] {
			block := queue[0]
			if held, seen := e.walks[block]; seen {
				if held != walker {
					return false
				}
				continue
			}
			if term := e.terms[block].Term; block == made || block == 0 || term == ssa.TermReturn || term == ssa.TermComplete || term == ssa.TermUnreachable {
				return false
			}
			e.walks[block] = walker
			for i, edge := range e.terms[block].Edges {
				if block != id || i == 0 {
					queue = append(queue, edge.Block)
				}
			}
		}
		for block, held := range e.walks {
			if held != walker {
				continue
			}
			for _, pred := range e.function.Pred(block) {
				if e.walks[pred] != walker && pred != made {
					return false
				}
			}
		}
	}
	return true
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

func (e *emitter) assign() bool {
	e.home, e.locals = map[ssa.Value]int{}, nil
	values := make([]ssa.Value, 0, len(e.homed))
	for v := range e.homed {
		values = append(values, v)
	}
	slices.Sort(values)

	conflicts, hints := e.conflicts(), e.hints()
	slots := e.free()
	for _, v := range values {
		t := basic(e.function.Type(v).Kind())
		if t == nil {
			return false
		}
		if ref, ok := e.refs[v]; ok {
			t = ref
		}
		fits := func(s int) bool {
			if !e.slot(s).Equals(t) {
				return false
			}
			for w := range conflicts[v] {
				if home, ok := e.home[w]; ok && home == s {
					return false
				}
			}
			return true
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
			case (operation.Reads()|operation.Writes())&instr.Local != 0:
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

// walk emits the blocks. Every value it reads has its place.
func (e *emitter) walk() bool {
	e.fixes, e.settled = nil, map[ssa.Value]bool{}
	e.starts = make([]int, e.function.Len()+1)
	for _, id := range e.order {
		e.starts[id], e.floor = len(e.code), len(e.code)
		if !e.block(id, 0) {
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
	return !e.failed
}

// block walks block id from the operation at from, where the operand stack is
// empty but for a walker unless that is the first. It reports false, with the
// value needed, when the stack does not hold one where it is read.
func (e *emitter) block(id, from int) bool {
	e.stack, e.base = nil, 0
	if walker, ok := e.walks[id]; ok {
		e.stack, e.base = []ssa.Value{walker}, 1
	}
	e.at = e.function.Block(id).Source()
	if from == 0 && !e.open(id) {
		return false
	}
	at, _ := slices.BinarySearch(e.empty[id], from)
	e.empty[id] = e.empty[id][:at]
	for i := from; i < len(e.ops[id]); i++ {
		if len(e.stack) == e.base {
			e.empty[id] = append(e.empty[id], i)
		}
		operation := e.ops[id][i]
		if e.elided(operation) {
			continue
		}
		e.at = operation.Source
		if !e.preload(id, i) || !e.perform(operation, i) {
			return false
		}
		e.settle(id, i)
	}
	e.at = e.terms[id].Source
	return e.close(id)
}

// preload pushes, ahead of the operation at index that starts an expression
// tree, the leading arguments of the operation after the tree, those of the
// outermost tree that starts there first. The tree's result then lands beside
// them instead of being homed. Each is a real load holding its own reference, so
// a trap inside the tree releases it with the rest of the stack.
func (e *emitter) preload(id, index int) bool {
	for _, leading := range slices.Backward(e.leading(id, index)) {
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
func (e *emitter) layout(m *pass.Manager) {
	n := e.function.Len()
	placed := make([]bool, n)
	e.order, e.after = nil, make([]int, n)
	e.bodies = map[int]map[int]bool{}
	for _, loop := range m.Get(ssa.Loops, e.function) {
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
				if op := e.terms[id].Term; op != ssa.TermComplete && op != ssa.TermReturn && op != ssa.TermUnreachable {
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
//   - a branch that keeps its tested value for the cast falls through to the
//     hit edge;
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
	if e.keeps(id) {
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
	if id == 0 {
		return len(params) == 0
	}
	if preds := e.function.Pred(id); len(preds) == 1 && e.steps[preds[0]].Op == ssa.OpNext {
		step := e.steps[preds[0]]
		if id != e.terms[preds[0]].Edges[0].Block {
			// The end of the walk leaves nothing, so nothing there reads an element.
			if slices.ContainsFunc(step.Results[1:], func(v ssa.Value) bool { return e.liveIn[id][v] }) {
				e.failed = true
				return false
			}
			return true
		}
		// A hit leaves the element's values beneath the walker: each swaps
		// above it, the deepest staying on the stack and every other stored or
		// dropped.
		elems := step.Results[1:]
		for i := len(elems) - 1; i > 0; i-- {
			e.write(instr.SWAP)
			switch v := elems[i]; {
			case e.homed[v]:
				e.write(instr.LOCAL_SET, uint64(e.home[v]))
			case e.uses[v] == 0:
				e.write(instr.DROP)
			default:
				e.needed = v
				return false
			}
		}
		e.write(instr.SWAP)
		return e.results(elems[:1])
	} else if len(preds) == 1 {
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
		for len(e.stack) > e.base && !e.liveIn[id][e.stack[len(e.stack)-1]] {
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
	case ssa.TermUnreachable:
		// The trap the block ends in is already written; nothing follows it.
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
		if step, ok := e.steps[id]; ok {
			return e.resume(id, step)
		}
		if term.Term == ssa.TermBrIf && e.kept[term.Args[0]] {
			args := append(slices.Clone(term.Edges[0].Args), e.carried(id)...)
			if v, ok := e.lifts(id); ok {
				args = append(args, v)
			}
			if !e.carry(args) {
				return false
			}
			// The tested value stays on the stack for the cast of the hit block.
			test := e.ops[id][len(e.ops[id])-1]
			e.write(instr.DUP)
			e.write(instr.REF_TEST, uint64(test.Shape.Index))
			e.write(instr.I32_EQZ)
			e.branch(instr.BR_IF, term.Edges[1].Block)
			e.fixes[len(e.fixes)-1].drops = len(term.Edges[0].Args) - len(term.Edges[1].Args)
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

// resume emits the walker step ending block id as the RESUME it came from,
// with one clause, the walker's tag, to the hit block, and falls through to
// the end of the walk. The walker is the stack's only value.
func (e *emitter) resume(id int, step ssa.Operation) bool {
	if len(e.stack) > e.base {
		e.needed = e.stack[e.base]
		return false
	}
	term := e.terms[id]
	e.write(instr.RESUME, 1, step.Const, 1, 0)
	e.fixes = append(e.fixes, fix{at: len(e.code) - 1, operand: 3, block: term.Edges[0].Block})
	e.stack, e.base = nil, 0
	e.leave(id, term.Edges[1].Block)
	return true
}

// lifts returns the tested value a kept branch ending block id leaves on top
// of what the block carries, for the cast of the hit block, when its edges carry no
// args.
func (e *emitter) lifts(id int) (ssa.Value, bool) {
	term := e.terms[id]
	if term.Term != ssa.TermBrIf || !e.kept[term.Args[0]] || len(term.Edges[0].Args) > 0 {
		return ssa.NoValue, false
	}
	return e.ops[id][len(e.ops[id])-1].Args[0], true
}

// keeps reports whether block id ends in a type test whose branch keeps the
// tested value on the stack for the cast that opens the hit block, which only
// this branch enters, to the tested type. Either the hit edge carries the value
// on top of the args the miss edge carries, with or without the value itself,
// or neither edge carries args, the miss block too is entered by this branch
// alone, and the branch leaves the value on top of what it carries. A cast
// param that a local holds is not the value on the stack, a module's miss edge
// carries what the hit edge does, and values loaded ahead of the cast would
// bury it. The layout decides by it before homing grows, and the emission again
// after, so a branch the layout paired with its hit block may not keep its value.
func (e *emitter) keeps(id int) bool {
	term, ops := e.terms[id], e.ops[id]
	if term.Term != ssa.TermBrIf || len(term.Edges) != 2 || len(ops) == 0 {
		return false
	}
	test := ops[len(ops)-1]
	hit, miss := term.Edges[0], term.Edges[1]
	if test.Op != ssa.OpRefTest || test.Results[0] != term.Args[0] || e.uses[term.Args[0]] != 1 ||
		len(miss.Args) > len(hit.Args) || !slices.Equal(hit.Args[:len(miss.Args)], miss.Args) ||
		hit.Block == miss.Block || e.loops[hit.Block] || e.loops[miss.Block] || !slices.Equal(e.function.Pred(hit.Block), []int{id}) ||
		len(e.function.Block(hit.Block).Params) != len(hit.Args) || len(e.function.Block(miss.Block).Params) != len(miss.Args) {
		return false
	}
	operand := e.casts(id)
	if len(hit.Args) > 0 && (hit.Args[len(hit.Args)-1] != test.Args[0] || e.uses[operand] != 1 || e.homed[operand]) ||
		len(hit.Args) == 0 && !slices.Equal(e.function.Pred(miss.Block), []int{id}) ||
		e.module && len(miss.Args) != len(hit.Args) {
		return false
	}
	for i, operation := range e.ops[hit.Block] {
		if !e.elided(operation) {
			return operation.Op == ssa.OpRefCast && operation.Args[0] == operand && operation.Shape.Index == test.Shape.Index && len(e.leading(hit.Block, i)) == 0
		}
	}
	return false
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

// leading returns the arguments to load ahead of the operation of block id at
// index: for each expression tree that starts there, innermost first, those
// before the tree's result in the next operation emitted, when they are
// rematerialized or homed, and not produced or read inside the tree.
func (e *emitter) leading(id, index int) [][]ssa.Value {
	var out [][]ssa.Value
	ops := e.ops[id]
	for root := index; root < len(ops); root++ {
		if e.elided(ops[root]) {
			continue
		}
		start := e.tree(id, root)
		if start < index {
			break
		}
		if start > index {
			continue
		}
		_, leading := e.consumer(id, root)
		if len(leading) > 0 && !slices.ContainsFunc(leading, func(v ssa.Value) bool {
			return slices.ContainsFunc(ops[start:root+1], func(o ssa.Operation) bool {
				return !e.elided(o) && slices.Contains(o.Results, v) || slices.Contains(o.Args, v)
			})
		}) {
			out = append(out, leading)
		}
		// A larger tree holds this one only through its result.
		if v := ops[root].Results[0]; e.homed[v] || e.remat[v] || e.uses[v] != 1 {
			break
		}
	}
	return out
}

// tree returns the index of the first operation of the expression tree rooted
// at the operation at root, or -1: every argument is rematerialized or homed,
// or the single-use result of the operation emitted just before, itself such a
// tree, so the tree is a contiguous run of operations that leaves one value. A
// tree does not enter a frame.
func (e *emitter) tree(id, root int) int {
	ops := e.ops[id]
	for at := len(e.trees[id]); at <= root; at++ {
		start, operation := at, ops[at]
		if len(operation.Results) != 1 || operation.Writes()&instr.Frame != 0 {
			start = -1
		}
		for i := len(operation.Args) - 1; i >= 0 && start >= 0; i-- {
			v := operation.Args[i]
			if e.remat[v] || e.homed[v] {
				continue
			}
			before := start - 1
			for before >= 0 && e.elided(ops[before]) {
				before--
			}
			if before < 0 || e.uses[v] != 1 || !slices.Equal(ops[before].Results, []ssa.Value{v}) {
				start = -1
			} else {
				start = e.trees[id][before]
			}
		}
		e.trees[id] = append(e.trees[id], start)
	}
	return e.trees[id][root]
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
	if operation.Op == ssa.OpRefTest && e.kept[operation.Results[0]] || operation.Op == ssa.OpNext {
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
	if len(e.stack) != e.base+len(args) {
		e.needed = e.stack[e.base]
		return false
	}
	return true
}

func (e *emitter) load(args []ssa.Value) bool {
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
		return e.perform(e.source[v], 0)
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

func (e *emitter) perform(operation ssa.Operation, index int) bool {
	if !e.load(operation.Args) {
		return false
	}
	// A value this operation alone consumes off the stack, with a use to
	// come, is duplicated rather than homed; a later use that is not next on
	// the stack makes the walk fail and homes it. An operation that can trap
	// or enter a frame keeps the stack its caller left, which a trap exposes.
	if len(operation.Args) == 1 && len(operation.Results) == 0 && !operation.Traps() && operation.Writes()&instr.Frame == 0 && e.spare[operation.Args[0]] && index < e.last[operation.Args[0]] {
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
	case ssa.OpIntNarrow:
		// The place that takes the result converts it (narrows).
	case ssa.OpStore:
		e.write(spaceOps[operation.Slot.Space].write, uint64(operation.Slot.Index))
	default:
		code, ok := codeOf(e.function, operation)
		if !ok {
			e.failed = true
			return false
		}
		var operands []uint64
		switch {
		case operation.Op == ssa.OpRefTest || operation.Op == ssa.OpRefCast:
			operands = append(operands, uint64(operation.Shape.Index))
		case operation.Op == ssa.OpExec && ssa.Immediate(operation.Code):
			operands = append(operands, operation.Const)
		}
		e.write(code, operands...)
	}
	e.stack = e.stack[:len(e.stack)-len(operation.Args)]
	if len(operation.Results) == 1 && e.walkers[operation.Results[0]] {
		// A walker a step reads lies beneath everything until the step.
		if len(e.stack) > 0 {
			e.needed = e.stack[0]
			return false
		}
		e.stack, e.base = operation.Results, 1
		return true
	}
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
	if !e.placed {
		return
	}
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
