package transform

import (
	"maps"
	"slices"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/types"
)

// PromotePass converts eligible entry-frame locals to SSA values: a local
// declared scalar, and an any local that only ever holds one scalar kind.
type PromotePass struct {
	profiles    Profiles
	declared    []types.Type
	speculative bool
}

// slot is a promoted local: the scalar type its reaching value has, and
// whether it is an any local, whose every access is a boxed word, so that
// its entry word needs a kind guard before it is the value.
type slot struct {
	kind  ssa.Type
	boxed bool
}

// candidate is what promotion learns of one local of the entry frame.
type candidate struct {
	// kind is the scalar type its accesses or its converted stores give it,
	// cast the one its loads are cast to; zero is none yet.
	kind, cast ssa.Type
	stored     bool
	// loaded is a load of the scalar, boxed an access of a ref.
	loaded, boxed bool
	// blocked, misused and inexact are what keeps it in memory: conflicting
	// kinds or an unconvertible store, a load a raw scalar cannot serve, and
	// a stored value whose type is not exact.
	blocked, misused, inexact bool
}

// chains indexes function for what promotion converts around the refs stored
// into any slots: the scalar a box wraps, the uses of a value, the states and
// calls, the definitions, the edges into a block, and the
// values a terminator of several edges passes.
type chains struct {
	boxes  map[ssa.Value]ssa.Value
	uses   map[ssa.Value]int
	named  map[ssa.Value]int
	states map[ssa.Value]ssa.Operation
	calls  map[ssa.Value]ssa.Operation
	// definitions say where a value that is a block param is declared.
	definitions []ssa.Definition
	incoming    [][]ssa.Edge
	forked      map[ssa.Value]bool
}

// edits are what promoting slots changes besides the slot accesses: the block
// params retyped to the scalar of the store that adopts them, and the boxes
// dropped on edges into them, naming their scalar.
type edits struct {
	retyped map[ssa.Value]ssa.Operation
	dropped map[ssa.Value]ssa.Value
}

var _ pass.Pass[*ssa.Function] = (*PromotePass)(nil)

// NewPromotePass returns the pass, promoting declared scalar locals only: it
// speculates on nothing, as a compile with no deopt requires.
func NewPromotePass() *PromotePass {
	return &PromotePass{}
}

// NewSpeculativePromotePass returns the pass, promoting an any local too. An
// any local is the scalar kind k when every store gives it a k value, or, with
// no store, every load is cast to k; each of its loads is then the raw k
// value, so the typed fast path over it is free of tests, casts, boxing, and
// reference counting. The kind is speculation: the entry word is guarded as k,
// deopting at the function's entry state when it is not, and a ref stored into
// the local (a call result, or the join of a typed fast path and a slow call)
// is guarded as k where it is produced, deopting at the store's state. An any
// local is not promoted when profiles hold its entry offset as refuted, or the
// offset of a store into it. declared types the entry frame's locals: one
// declared scalar promotes though nothing loads it.
func NewSpeculativePromotePass(profiles Profiles, declared []types.Type) *PromotePass {
	return &PromotePass{profiles: profiles, declared: declared, speculative: true}
}

// Run applies the pass to one SSA function.
func (p *PromotePass) Run(m *pass.Manager, function *ssa.Function) (pass.Preserved, error) {
	chain := &chains{
		boxes:       map[ssa.Value]ssa.Value{},
		uses:        map[ssa.Value]int{},
		named:       map[ssa.Value]int{},
		states:      map[ssa.Value]ssa.Operation{},
		calls:       map[ssa.Value]ssa.Operation{},
		definitions: m.Get(ssa.Definitions, function),
		incoming:    m.Get(ssa.Incoming, function),
		forked:      map[ssa.Value]bool{},
	}
	for b := range function.Len() {
		block := function.Block(b)
		for _, operation := range block.Operations {
			switch operation.Op {
			case ssa.OpBox:
				chain.boxes[operation.Results[0]] = operation.Args[0]
			case ssa.OpCall:
				chain.calls[operation.State] = operation
			case ssa.OpState:
				chain.states[operation.Results[0]] = operation
				for _, frame := range operation.Frames {
					for _, o := range frame.Stack {
						chain.named[o.Value]++
					}
				}
			}
			for _, arg := range operation.Args {
				chain.uses[arg]++
			}
		}
		for _, arg := range block.Terminator.Args {
			chain.uses[arg]++
		}
		for _, edge := range block.Terminator.Edges {
			for _, arg := range edge.Args {
				chain.uses[arg]++
				chain.forked[arg] = chain.forked[arg] || len(block.Terminator.Edges) > 1
			}
		}
	}
	slots := p.promotable(m, function, chain)
	if len(slots) == 0 {
		return pass.All, nil
	}
	return replace(function, promote(m, function, chain, slots)), nil
}

func (p *PromotePass) promotable(m *pass.Manager, function *ssa.Function, chain *chains) map[int]slot {
	candidates, loads := map[int]*candidate{}, map[ssa.Value]int{}
	// A raw i1, i8, or i32 keeps no tag, so an any slot holds one only when
	// every value stored has the exact tag of its type (exactness): else its
	// ref.test would not fold and would bridge on every pass.
	var exact map[ssa.Value]bool
	if p.speculative {
		exact = exactness(m, function)
	}
	var stores []ssa.Definition
	for b := range function.Len() {
		for i, operation := range function.Block(b).Operations {
			var held ssa.Value
			switch operation.Op {
			case ssa.OpExec:
				if (operation.Reads()|operation.Writes())&instr.Local != 0 {
					return nil
				}
				continue
			case ssa.OpState:
				if entry(operation) < 0 {
					return nil
				}
				continue
			case ssa.OpLoad:
				held = operation.Results[0]
			case ssa.OpStore:
				held = operation.Args[0]
			default:
				continue
			}
			if operation.Slot.Space != ssa.SpaceLocal || operation.Slot.Base != 0 {
				continue
			}
			index, t := operation.Slot.Index, function.Type(held)
			c := candidates[index]
			if c == nil {
				c = &candidate{}
				candidates[index] = c
			}
			switch {
			case t == ssa.TypeRef && operation.Op == ssa.OpStore:
				c.boxed = true
				stores = append(stores, ssa.Definition{Block: b, Index: i})
			case t == ssa.TypeRef:
				c.boxed, loads[held] = true, index
			default:
				c.blocked = c.blocked || c.kind != 0 && c.kind != t
				c.kind = t
				c.loaded = c.loaded || operation.Op == ssa.OpLoad
				c.inexact = c.inexact || operation.Op == ssa.OpStore && !exact[held]
			}
			c.stored = c.stored || operation.Op == ssa.OpStore
		}
	}

	slots := map[int]slot{}
	for index, c := range candidates {
		// A speculative pass reads the entry word of an any local unguarded
		// when nothing loads it, so only one declared scalar is safe then.
		scalar := index < len(p.declared) && p.declared[index].Kind() != types.KindRef
		if c.kind != 0 && (c.loaded || scalar || !p.speculative) && !c.blocked && c.stored && !c.boxed {
			slots[index] = slot{kind: c.kind}
		}
	}
	head := function.Entry()
	if len(loads) == 0 || !p.speculative || p.profiles.Of(head.Address).Refuted[head.IP] {
		return slots
	}
	// A store of a ref into an any slot leaves the slot a raw scalar when the
	// ref is converted where it is produced: a block param the store adopts,
	// which every edge into its block feeds either a box of a scalar or another
	// ref, becomes the scalar, the box dropped on an edge and the ref guarded
	// and released at the end of its predecessor, which must have that one
	// edge, lest its other edges run the guard too; a ref that is no param is
	// guarded and released at the store. Each guard deopts at the store's own
	// offset, and a store whose offset profiles hold as refuted is not
	// converted. The scalar type of the boxes is the kind the slot then holds.
store:
	for _, s := range stores {
		operation := function.Block(s.Block).Operations[s.Index]
		held := operation.Args[0]
		c := candidates[operation.Slot.Index]
		state, ok := chain.states[operation.State]
		if !ok {
			c.blocked = true
			continue
		}
		frame := state.Frames[entry(state)]
		n := len(frame.Stack)
		if n == 0 || frame.Stack[n-1] != (ssa.Operand{Value: held, Owned: true}) || p.profiles.Of(frame.Address).Refuted[frame.IP] {
			c.blocked = true
			continue
		}
		if _, isLoad := loads[held]; isLoad {
			c.blocked = true
			continue
		}
		param, index, isParam := chain.param(held)
		if !isParam {
			continue
		}
		if param != s.Block || param == 0 || chain.uses[held] != 1 {
			c.blocked = true
			continue
		}
		for _, earlier := range function.Block(s.Block).Operations[:s.Index] {
			if earlier.Op != ssa.OpState {
				c.blocked = true
				continue store
			}
		}
		for _, o := range frame.Stack[:n-1] {
			if peer, _, joined := chain.param(o.Value); joined && peer == s.Block {
				c.blocked = true
				continue store
			}
		}
		var kind ssa.Type
		for _, edge := range chain.incoming[s.Block] {
			arg := edge.Args[index]
			if scalar, isBox := chain.boxes[arg]; isBox {
				t := function.Type(scalar)
				if chain.uses[arg] != 1 || chain.named[arg] != 0 || t == ssa.TypeRef || t == ssa.TypeState || kind != 0 && kind != t || !exact[scalar] {
					c.blocked = true
					continue store
				}
				kind = t
				continue
			}
			if _, isLoad := loads[arg]; isLoad || function.Type(arg) != ssa.TypeRef || chain.forked[arg] {
				c.blocked = true
				continue store
			}
		}
		if kind == 0 {
			continue
		}
		c.blocked = c.blocked || c.kind != 0 && c.kind != kind
		c.kind = kind
	}

	// A load of an any slot may be tested, cast to a scalar, retained,
	// released, stored, returned, named in a deopt state, or passed as a call
	// argument, each of which a raw scalar of the cast's kind serves: lowering
	// boxes it where a ref is expected, and a call boxes the argument itself
	// (see build). A load passed twice to one call, or to a call whose state
	// does not hold it as an operand, is not among them, and misuses its slot,
	// as do casts of its loads to two kinds.
	for b := range function.Len() {
		block := function.Block(b)
		for _, operation := range block.Operations {
			switch operation.Op {
			case ssa.OpRefTest, ssa.OpRefRetain, ssa.OpRefRelease, ssa.OpState, ssa.OpStore:
			case ssa.OpRefCast:
				index, ok := loads[operation.Args[0]]
				if !ok {
					break
				}
				t := function.Type(operation.Results[0])
				c := candidates[index]
				c.misused = c.misused || t == ssa.TypeRef || c.cast != 0 && c.cast != t
				c.cast = t
			case ssa.OpCall:
				args := passed(operation)
				if len(args) < len(operation.Args) {
					if index, ok := loads[operation.Args[len(args)]]; ok {
						candidates[index].misused = true
					}
				}
				state := chain.states[operation.State]
				var stack []ssa.Operand
				if len(state.Frames) > 0 && entry(state) == len(state.Frames)-1 {
					stack = state.Frames[entry(state)].Stack
				}
				below := len(stack) - len(operation.Args)
				for j, arg := range args {
					index, ok := loads[arg]
					if ok && (below < 0 || stack[below+j].Value != arg || slices.Index(operation.Args, arg) != j) {
						candidates[index].misused = true
					}
				}
			default:
				for _, arg := range operation.Args {
					if index, ok := loads[arg]; ok {
						candidates[index].misused = true
					}
				}
			}
		}
		term := block.Terminator
		if term.Term != ssa.TermReturn {
			for _, arg := range term.Args {
				if index, ok := loads[arg]; ok {
					candidates[index].misused = true
				}
			}
		}
		for _, edge := range term.Edges {
			for _, arg := range edge.Args {
				if index, ok := loads[arg]; ok {
					candidates[index].misused = true
				}
			}
		}
	}
	for index, c := range candidates {
		if !c.boxed || c.blocked || c.loaded || c.misused {
			continue
		}
		kind := c.kind
		if kind == 0 {
			kind = c.cast
		}
		if kind == 0 || c.cast != 0 && c.cast != kind || c.inexact {
			continue
		}
		slots[index] = slot{kind: kind, boxed: true}
	}
	return slots
}

// promote rewrites function with slots as SSA values. The first build keeps
// every entry value; the second keeps only those a load or a join reads.
func promote(m *pass.Manager, function *ssa.Function, chain *chains, slots map[int]slot) *ssa.Function {
	indexes := slices.Sorted(maps.Keys(slots))
	live := map[int]bool{}
	for _, index := range indexes {
		live[index] = true
	}
	edit := &edits{retyped: map[ssa.Value]ssa.Operation{}, dropped: map[ssa.Value]ssa.Value{}}
	for b := range function.Len() {
		for _, operation := range function.Block(b).Operations {
			if operation.Op != ssa.OpStore || !promoted(slots, operation.Slot) {
				continue
			}
			param, index, joined := chain.param(operation.Args[0])
			if !joined || function.Type(operation.Args[0]) != ssa.TypeRef {
				continue
			}
			edit.retyped[operation.Args[0]] = operation
			for _, edge := range chain.incoming[param] {
				if scalar, isBox := chain.boxes[edge.Args[index]]; isBox {
					edit.dropped[edge.Args[index]] = scalar
				}
			}
		}
	}
	next, read := build(m, function, chain, slots, indexes, live, edit)
	if len(read) == len(indexes) {
		return next
	}
	next, _ = build(m, function, chain, slots, indexes, read, edit)
	return next
}

// build rewrites function with slots as SSA values, loading and guarding the
// entry word of each live slot at block 0. It returns the slots whose entry
// value a load or a join param read: a state omits a local no store has
// reached, since its slot keeps the entry word. A stored local is named even
// when it holds the entry value again, since an exit may have written the slot
// since. The entry word of an any slot stays in memory, so the exit that
// writes a local back, and the return that releases the slot, account for it.
func build(m *pass.Manager, function *ssa.Function, chain *chains, slots map[int]slot, indexes []int, live map[int]bool, edit *edits) (*ssa.Function, map[int]bool) {
	guards := slices.ContainsFunc(indexes, func(index int) bool { return live[index] && (slots[index].boxed || slots[index].kind == ssa.TypeI64) })

	params, children := placements(m, function, slots, indexes)
	retyped, dropped := edit.retyped, edit.dropped

	r := newRebuilder(function)

	raw, loaded, read := map[ssa.Value]bool{}, map[ssa.Value]bool{}, map[int]bool{}
	entered := map[int]ssa.Value{}
	// boxes are the boxes a call's state replaces its lent or owned promoted
	// arguments by, and owed those the call's state does not release.
	boxes, owed := map[ssa.Value]map[ssa.Value]ssa.Value{}, map[ssa.Value][]ssa.Value{}
	use := func(index int, v ssa.Value) {
		if live[index] && v == entered[index] {
			read[index] = true
		}
	}
	// settle states state with the values the promoted slots hold in reaching.
	settle := func(state ssa.Operation, reaching map[int]ssa.Value, stored map[int]bool) ssa.Operation {
		at := entry(state)
		stack := state.Frames[at].Stack
		for i, o := range stack {
			stack[i].Owned = o.Owned && r.builder.Type(o.Value) == ssa.TypeRef
		}
		for _, index := range indexes {
			if v := reaching[index]; stored[index] || v != entered[index] {
				state.Frames[at].Locals = append(state.Frames[at].Locals, ssa.Local{Index: index, Value: v})
			}
		}
		return state
	}
	// unbox guards the ref held as the scalar kind, releasing it, in block id.
	unbox := func(id int, held, state ssa.Value, kind ssa.Type) ssa.Value {
		guarded := r.builder.Value(kind)
		r.builder.Add(id, ssa.Operation{Op: ssa.OpGuardKind, Args: []ssa.Value{held}, State: state, Results: []ssa.Value{guarded}})
		r.builder.Add(id, ssa.Operation{Op: ssa.OpRefRelease, Args: []ssa.Value{held}, State: state})
		return guarded
	}
	var walk func(block int, reaching map[int]ssa.Value, stored map[int]bool)
	walk = func(block int, reaching map[int]ssa.Value, stored map[int]bool) {
		id := r.block(block)
		b := function.Block(block)
		for _, param := range b.Params {
			t := function.Type(param)
			if store, ok := retyped[param]; ok {
				t = slots[store.Slot.Index].kind
			}
			r.alias(param, r.builder.Param(id, t))
		}
		for _, index := range params[block] {
			v := r.builder.Param(id, slots[index].kind)
			reaching[index] = v
			if slots[index].kind == ssa.TypeI64 && !slots[index].boxed {
				raw[v] = true
			}
		}
		if block == 0 {
			r.builder.At(b.Source())
			state := ssa.NoValue
			if guards {
				state = seed(r, id)
			}
			for _, index := range indexes {
				if !live[index] {
					continue
				}
				kind, boxed := slots[index].kind, slots[index].boxed
				t := kind
				if boxed {
					t = ssa.TypeRef
				}
				held := r.builder.Value(t)
				r.builder.Add(id, ssa.Operation{
					Op:      ssa.OpLoad,
					Slot:    ssa.Slot{Space: ssa.SpaceLocal, Index: index},
					Results: []ssa.Value{held},
				})
				v := held
				if boxed || kind == ssa.TypeI64 {
					guarded := r.builder.Value(kind)
					r.builder.Add(id, ssa.Operation{
						Op: ssa.OpGuardKind, Args: []ssa.Value{held}, State: state, Results: []ssa.Value{guarded},
					})
					v = guarded
					if !boxed {
						raw[v] = true
					}
				}
				reaching[index], entered[index] = v, v
			}
		}

		for _, operation := range b.Operations {
			original := operation
			operation = r.operation(operation)
			if operation.Op == ssa.OpBox {
				if _, ok := dropped[original.Results[0]]; ok {
					continue
				}
			}
			switch {
			case operation.Op == ssa.OpLoad && promoted(slots, operation.Slot):
				index := operation.Slot.Index
				use(index, reaching[index])
				if slots[index].boxed {
					loaded[operation.Results[0]] = true
				}
				r.alias(operation.Results[0], reaching[index])
				continue
			case operation.Op == ssa.OpStore && promoted(slots, operation.Slot):
				index, held := operation.Slot.Index, operation.Args[0]
				if _, ok := retyped[original.Args[0]]; !ok && function.Type(original.Args[0]) == ssa.TypeRef {
					held = unbox(id, held, operation.State, slots[index].kind)
				}
				reaching[index], stored[index] = held, true
				if slots[index].kind == ssa.TypeI64 {
					raw[held] = true
				}
				continue
			case operation.Op == ssa.OpGuardKind && raw[operation.Args[0]]:
				r.alias(operation.Results[0], operation.Args[0])
				continue
			case operation.Op == ssa.OpRefRelease && boxes[original.State][original.Args[0]] != 0:
				operation.Args[0] = boxes[original.State][original.Args[0]]
			case (operation.Op == ssa.OpRefRetain || operation.Op == ssa.OpRefRelease) && loaded[original.Args[0]]:
				continue
			case operation.Op == ssa.OpState:
				operation = settle(operation, reaching, stored)
				call, ok := chain.calls[original.Results[0]]
				if !ok {
					break
				}
				// A call's promoted any loads are raw scalars here, for the
				// call to take as refs: a box of each replaces the scalar as
				// an owned operand of the call's state. The box is the
				// reference the call's parameter adopts, or the caller
				// releases after a borrowed parameter returns; a load the
				// call's state held lent, without a retain, has no release
				// yet, so owed names its box. Each box deopts at a state that
				// already holds the boxes before it, which native code owns.
				at := entry(operation)
				stack := operation.Frames[at].Stack
				below := len(stack) - len(call.Args)
				if below < 0 || at != len(operation.Frames)-1 {
					break
				}
				key := original.Results[0]
				for j, arg := range passed(call) {
					if !loaded[arg] {
						continue
					}
					before := operation
					before.Frames = slices.Clone(operation.Frames)
					for i := range before.Frames {
						before.Frames[i].Stack = slices.Clone(before.Frames[i].Stack)
						before.Frames[i].Locals = slices.Clone(before.Frames[i].Locals)
					}
					before.Results = []ssa.Value{r.builder.Value(ssa.TypeState)}
					r.builder.Add(id, before)
					box := r.builder.Value(ssa.TypeRef)
					r.builder.Add(id, ssa.Operation{Op: ssa.OpBox, Args: []ssa.Value{stack[below+j].Value}, State: before.Results[0], Results: []ssa.Value{box}})
					if boxes[key] == nil {
						boxes[key] = map[ssa.Value]ssa.Value{}
					}
					boxes[key][arg] = box
					if !original.Frames[at].Stack[below+j].Owned {
						owed[key] = append(owed[key], box)
					}
					stack[below+j] = ssa.Operand{Value: box, Owned: true}
				}
			case operation.Op == ssa.OpCall:
				for j, arg := range passed(original) {
					if box, ok := boxes[original.State][arg]; ok {
						operation.Args[j] = box
					}
				}
			}
			r.builder.Add(id, r.define(operation))
			if operation.Op == ssa.OpCall {
				for _, box := range owed[original.State] {
					r.builder.Add(id, ssa.Operation{Op: ssa.OpRefRelease, Args: []ssa.Value{box}, State: operation.State})
				}
			}
		}

		term := r.terminator(b.Terminator)
		for i, edge := range b.Terminator.Edges {
			for j, param := range function.Block(edge.Block).Params {
				store, ok := retyped[param]
				if !ok {
					continue
				}
				arg := edge.Args[j]
				if scalar, isBox := dropped[arg]; isBox {
					term.Edges[i].Args[j] = r.values[scalar]
					continue
				}
				// The edge's ref was adopted by the store: deopting at the store
				// with the ref on the stack resumes it, as the join's state does.
				state := r.operation(chain.states[store.State])
				stack := state.Frames[entry(state)].Stack
				stack[len(stack)-1] = ssa.Operand{Value: r.values[arg], Owned: true}
				state = settle(state, reaching, stored)
				state.Results = []ssa.Value{r.builder.Value(ssa.TypeState)}
				r.builder.Add(id, state)
				term.Edges[i].Args[j] = unbox(id, r.values[arg], state.Results[0], slots[store.Slot.Index].kind)
			}
			for _, index := range params[edge.Block] {
				use(index, reaching[index])
				term.Edges[i].Args = append(term.Edges[i].Args, reaching[index])
			}
		}
		r.builder.Term(id, term)

		for _, child := range children[block] {
			walk(child, maps.Clone(reaching), maps.Clone(stored))
		}
	}
	walk(0, map[int]ssa.Value{}, map[int]bool{})

	return r.builder.Build(), read
}

// param returns the block and the index of the param v, if it is one.
func (c *chains) param(v ssa.Value) (block, index int, ok bool) {
	at := c.definitions[v]
	return at.Block, ^at.Index, at.Block >= 0 && at.Index < 0
}

// seed emits the unit's entry state in block id: function's Entry frame
// with block 0's params as its stack, refs owned, and no locals, since
// every promoted slot still holds its entry value there.
func seed(r *rebuilder, id int) ssa.Value {
	block := r.from.Block(0)
	var stack []ssa.Operand
	if len(block.Params) > 0 {
		stack = make([]ssa.Operand, len(block.Params))
		for i, param := range block.Params {
			stack[i] = ssa.Operand{Value: r.value(param), Owned: r.from.Type(param) == ssa.TypeRef}
		}
	}
	frame := r.from.Entry()
	frame.Stack = stack
	state := r.builder.Value(ssa.TypeState)
	r.builder.Add(id, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{frame}, Results: []ssa.Value{state}})
	return state
}

// placements returns the slots each block takes a param for, and the blocks it
// dominates directly.
func placements(m *pass.Manager, function *ssa.Function, slots map[int]slot, indexes []int) (params, children [][]int) {
	dominance := m.Get(ssa.Dominance, function)
	stored := map[int][]int{}
	for block := range function.Len() {
		for _, operation := range function.Block(block).Operations {
			if operation.Op != ssa.OpStore || !promoted(slots, operation.Slot) {
				continue
			}
			at := stored[operation.Slot.Index]
			if len(at) == 0 || at[len(at)-1] != block {
				stored[operation.Slot.Index] = append(at, block)
			}
		}
	}

	frontier := dominance.Frontier(function)
	params = make([][]int, function.Len())
	for _, index := range indexes {
		work := append([]int{0}, stored[index]...)
		joined := map[int]bool{}
		for len(work) > 0 {
			block := work[len(work)-1]
			work = work[:len(work)-1]
			for _, join := range frontier[block] {
				if joined[join] {
					continue
				}
				joined[join] = true
				params[join] = append(params[join], index)
				work = append(work, join)
			}
		}
	}
	return params, dominance.Children()
}

func promoted(slots map[int]slot, s ssa.Slot) bool {
	if s.Space != ssa.SpaceLocal || s.Base != 0 {
		return false
	}
	_, ok := slots[s.Index]
	return ok
}

func entry(operation ssa.Operation) int {
	for i, frame := range operation.Frames {
		if frame.Base == 0 {
			return i
		}
	}
	return -1
}

// passed is the arguments call passes: every one but the callee, which a
// suspension has none of.
func passed(call ssa.Operation) []ssa.Value {
	if call.Shape.Form == ssa.FormSuspend {
		return call.Args
	}
	return call.Args[:len(call.Args)-1]
}
