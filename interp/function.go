package interp

import (
	"slices"
	"unsafe"

	"github.com/siyul-park/minivm/types"
)

// function is what an interpreter knows of one function: the static part of its
// frames. Whatever runs, runs by code[ip], the one place that says in which tier
// (function, ip) runs now.
type function struct {
	// Function is nil for the code a host call runs.
	*types.Function
	addr int
	// params and returns count the signature, slots the params and locals.
	params, returns, slots int
	// weight is the work of entering the function, and edges that of each
	// instruction that branches back, by offset (weigh).
	weight int
	edges  map[int]int
	// zeros are the words of the locals of a fresh stack frame.
	zeros []types.Boxed
	// handlers are, by tier and offset, what runs a frame there, nil where the
	// tier does not take it; a table ends at the last offset its tier takes.
	// code is the active one of each offset (activate).
	handlers [tiers][]func(*Interpreter)
	code     []func(*Interpreter)
	// regEntries are, by offset, the points register code takes a frame at.
	regEntries []*regEntry

	// What follows is register code, empty until it is compiled.
	compiler *registerCompiler
	// size is the registers a frame needs.
	size int
	// wide are the slots that hold an i64, refs those that hold a reference.
	wide, refs []uint16
	// borrows are the params the function never writes.
	borrows uint64
	// blank is zeros with a raw i64.
	blank []types.Boxed
	start *regEntry
	// nativeEntries are where native code takes a frame, none without the JIT.
	nativeEntries []*nativeEntry
}

// tier is a form code runs in, the slower first.
type tier uint8

// regEntry is a point where register code takes a frame: the start of a block, or
// past an instruction another frame may run above.
type regEntry struct {
	ip int
	// node is where a stack frame goes on, nil where only a register frame does,
	// and stack the kinds of the operands it must hold there.
	node  *node
	stack []types.Kind
	// slot holds what runs the frame at ip, own what register code put there.
	slot *unsafe.Pointer
	own  unsafe.Pointer
}

const (
	tierStack tier = iota
	tierRegister
	tierNative
	tiers
)

// maxParams bounds the params of register code: a frame says in one word which
// of them it holds without a count, and a return in the same word which slots it
// may have to release, its last bit standing for everything else.
const maxParams = 63

func newFunction(addr int, fn *types.Function) *function {
	u := &function{Function: fn, addr: addr, slots: slots(fn), zeros: types.Zeros(fn.Locals)}
	if fn.Typ != nil {
		u.params, u.returns = len(fn.Typ.Params), len(fn.Typ.Returns)
	}
	return u
}

// run is the handler of register code at e. A register frame goes on where it
// stands; a stack one is taken when it holds what the block takes, and runs the
// handler below otherwise.
func (e *regEntry) run(i *Interpreter) {
	f := i.fr
	switch {
	case f.phase == waiting:
		i.execute(f.at.rejoin(i))
	case f.phase != stacked:
		i.regs = i.frameWindow(f.bp)
		i.execute(f.at)
	case e.node != nil && i.take(e):
		i.regs = i.frameWindow(f.bp)
		i.execute(e.node)
	default:
		f.fn.below(tierRegister, e.ip)(i)
	}
	// Register code that left with nothing to spend leaves the loop, too.
	i.spend(0)
}

// observe puts at the start of u a handler that compiles its register code: at
// the first entry of a function with a loop, at the second of any other. It
// reports whether it did.
func (u *function) observe(loops bool) bool {
	if u.params > maxParams || u.slots >= maxRegisters || len(u.code) == 0 {
		return false
	}
	due := loops
	u.activate(tierRegister, 0, func(i *Interpreter) {
		if !due {
			due = true
			u.below(tierRegister, 0)(i)
			return
		}
		i.translate(u, i.hints(u.Function, i.fr.bp))
		u.code[0](i)
	})
	return true
}

// translate makes the register code of u.
func (i *Interpreter) translate(u *function, hints []types.Type) {
	r := i.registers
	if r.module.Constants == nil {
		r.module = newModule(i)
	}
	if !(&registerCompiler{module: &r.module, hints: hints}).compile(u) {
		u.activate(tierRegister, 0, nil)
	}
	if i.jit != nil {
		i.plant(u)
	}
}

// activate makes run the handler of t at ip, nil for none, and the handler of
// the highest tier that has one there the active one. Nothing else writes code,
// which is the stack table itself until then.
func (u *function) activate(t tier, ip int, run func(*Interpreter)) {
	if &u.code[0] == &u.handlers[tierStack][0] {
		u.code = slices.Clone(u.code)
	}
	if n := ip + 1 - len(u.handlers[t]); n > 0 {
		u.handlers[t] = append(u.handlers[t], make([]func(*Interpreter), n)...)
	}
	u.handlers[t][ip] = run
	u.code[ip] = u.below(tiers, ip)
}

// below is the handler at ip of the highest tier under t that has one: what
// runs a frame t declines.
func (u *function) below(t tier, ip int) func(*Interpreter) {
	for t--; t > tierStack; t-- {
		if h := u.handlers[t]; ip < len(h) && h[ip] != nil {
			return h[ip]
		}
	}
	return u.handlers[tierStack][ip]
}

// arrive is reach for the node next, which starts an entry or follows an
// instruction another frame ran above; any other node goes on in place.
func (i *Interpreter) arrive(next *node) *node {
	if e := i.fr.fn.regEntries[next.ip]; e != nil && (e.node == nil || e.node == next) {
		return i.reach(e, next)
	}
	return next
}

// reach goes on at next, which register code reached from outside the block
// of e: in place while the slot of e holds register code, and else through
// that slot.
func (i *Interpreter) reach(e *regEntry, next *node) *node {
	if i.left > 0 && *e.slot == e.own {
		return next
	}
	f := i.fr
	f.at, f.ip = next, e.ip
	return nil
}

// take puts the stack frame at e into registers and reports whether it holds
// what e takes.
func (i *Interpreter) take(e *regEntry) bool {
	f := i.fr
	u := f.fn
	base := f.bp + u.slots
	if i.sp != base+len(e.stack) || f.bp+u.size > len(i.stack) {
		return false
	}
	for j, k := range e.stack {
		if !i.holdsKind(i.stack[base+j], k) {
			return false
		}
	}
	for _, s := range u.wide {
		i.unboxSlot(f.bp + int(s))
	}
	for j, k := range e.stack {
		if k == types.KindI64 {
			i.unboxSlot(base + j)
		}
	}
	f.at, f.phase, f.kept, f.clause = e.node, standing, 0, 0
	return true
}

// hints are the types of the references the first call passes for any params.
func (i *Interpreter) hints(fn *types.Function, bp int) []types.Type {
	if fn.Typ == nil {
		return nil
	}
	var hints []types.Type
	for j, t := range fn.Typ.Params {
		if t != types.TypeAny() || bp+j >= len(i.stack) {
			continue
		}
		w := i.stack[bp+j]
		if w.Kind() != types.KindRef || w == types.BoxedNull || !i.heap.Alive(w.Ref()) {
			continue
		}
		// An any slot holds a boxed word, so only the type of an object tells
		// more about it.
		if typ := i.heap.At(w.Ref()).Type(); typ.Kind() == types.KindRef {
			if hints == nil {
				hints = make([]types.Type, len(fn.Typ.Params))
			}
			hints[j] = typ
		}
	}
	return hints
}
