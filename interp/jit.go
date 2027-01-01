package interp

import (
	"errors"
	"slices"
	"sync/atomic"
	"unsafe"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/jit/host"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/prof"
	"github.com/siyul-park/minivm/types"
)

// engine is one interpreter's JIT: it enters native code, serves its exits, and
// materializes its frames, under the compile policy (policy.go).
type engine struct {
	// shared is the runtime the engine compiles and publishes through, nil until
	// the first native entry is due.
	shared *shared
	// feedback is what running code observed, which compile requests snapshot.
	feedback feedback

	// ctx is built by the first entry: its native stack is the largest
	// allocation a JIT makes, and most programs never enter native code.
	ctx *jit.Context
	// reader is the engine's registration with its shared cache.
	reader *jit.Reader
	// quota is the work units a safepoint adds to Context.Budget: the tick
	// of an interpreter with fuel or a hook, else budget.
	quota int64
	// hot is the work, in grain to the unit, that makes a native entry due.
	hot int64
	// queue is the setting of WithQueue.
	queue int
	// scratch is the buffer a native step of a built-in walker appends to.
	scratch []types.Boxed
	// stands are the records of the frames that stand in for suspended native
	// activations, by activation.
	stands []function
	// depth is how many native activations are suspended under a call the
	// interpreter runs for them (bridgeCall): the next entry starts its records
	// above them.
	depth uint64
	// spans are the native activations bridgeCall suspends, outermost
	// first: frame slots their materialization would fill hold stale state
	// until then, which stale reads from the activations instead.
	spans []span
	// kept holds the arguments the callers in spans still own (jit.Exit.Kept).
	kept []types.Boxed
	// resumes caches the stand-in code of the RESUMEs the interpreter
	// serves (jit.ExitResume), by function, offset, and delivered tags.
	resumes map[resumption]*served
	// bits is the bit (transform.Deliverable) of each tag, by index, that
	// native code delivers, zero for any other: what a prompt Go pushes
	// (Interpreter.start, engine.enter) takes and delivers.
	bits []uint64
	// rooms is, by the returns of the host root's synthetic frame up to
	// breadth+1, the bits of the tags whose params and handle fit them: what
	// a prompt Go pushes at the host root delivers.
	rooms   []uint64
	freeErr error
	// tcache is the default structs and arrays built ahead for native code; it is built
	// with ctx, which first reads it.
	tcache tcache
}

// span is one bridgeCall's suspended native activations: levels from
// depth fill frame slots from start, below the stand-in frame at, which
// serves a RESUME at ip, or a call when resume is nil.
type span struct {
	start, at, depth int
	ip               int
	resume           *served
}

// served is the stand-in code of a RESUME the interpreter serves for native
// code (jit.ExitResume): one handler that resumes under syn, which takes the
// exit's Tags, the j-th at offset j+1, and has the RESUME's width, so that
// the stand-in's ip is the RESUME's own less its offset until it ends: at
// the width on a return, past it at a clause, where dispatch stops. cl is
// the RESUME's own clause, which syn gives way to when the frame
// materializes.
//
// kinds are those of the values each clause of syn takes below the handle.
type served struct {
	code    []func(*Interpreter)
	syn, cl *clause
	kinds   [][]types.Kind
}

// resumption names the RESUME a served stand-in runs: its function, its
// offset, and the tags native code delivers there.
type resumption struct {
	addr, ip int
	tags     uint64
}

// callout serves an operation's bridge: serve computes its result word from
// its operands, args holding the deepest first, from code, the operation's
// bytecode, and a served exit costs price. An operation that allocates its
// result adds it to the heap and returns its reference. serve is the
// interpreter's own helper for the operation, which writes no reference count
// of an operand (native code owns and releases each).
type callout struct {
	price int64
	serve func(i *Interpreter, code []byte, args [3]types.Boxed) types.Boxed
}

// shared contains the pool-shareable native runtime: Cache, Queue, and Module.
// refs closes it after the last interpreter releases it.
type shared struct {
	cache  *jit.Cache
	queue  *compile.Queue
	module transform.Module
	// layout is where native code finds a continuation's state.
	layout jit.ContinuationLayout
	// suspends is the Suspends of module's function at each address, zero
	// for any other: what every native start and restore reads without a
	// map lookup.
	suspends []uint64

	// profiles is the feedback compile requests snapshot.
	profiles profiles

	refs atomic.Int64
}

// nativeStack is the native stack size per interpreter.
const nativeStack = 1 << 20

// budget is the work units between safepoints of an unmetered interpreter.
const budget = 1 << 16

// The ledger prices of a served exit (jit.Ledger.Charge), besides
// jit.PriceCall, in jit.Scale units of work; docs/jit-internals.md (Prices)
// derives them.
const (
	priceBridge   int64 = jit.Scale * 24 / 10
	priceRelease  int64 = jit.Scale * 3 / 4
	priceCallout  int64 = jit.Scale * 7 / 4
	priceCast     int64 = jit.Scale * 6 / 5
	priceFallback int64 = jit.Scale * 72 / 10
)

const (
	metricCompiles = "vm_jit_compiles_total"
	metricEntries  = "vm_jit_entries_total"
	metricExits    = "vm_jit_exits_total"

	outcomeOK          = "ok"
	outcomeFailed      = "failed"
	outcomeUnsupported = "unsupported"
)

// bridgeable reports, by opcode, whether an ExitBridge for it runs its
// stack handler in Go and resumes native code; otherwise the exit
// deoptimizes and stack code runs the op once. It denies:
//   - a control transfer (the op writes Branch): no next instruction to resume;
//   - ARRAY_NEW: instr.Type declares two operands, not the 1+count it pops,
//     so its SSA arguments do not cover its operands.
//
// It is a table because every bridge exit reads it.
var bridgeable = func() (out [256]bool) {
	for code := range out {
		op := instr.Opcode(code)
		out[code] = !op.Writes(instr.Branch) && op != instr.ARRAY_NEW
	}
	return out
}()

// callouts serve the bridges of allocating operations, type tests, casts, and
// reference comparisons and changes of form without a scratch frame, operand
// retains, or a handler run.
var callouts = [256]callout{
	instr.STRING_CONCAT: {priceCallout, func(i *Interpreter, _ []byte, args [3]types.Boxed) types.Boxed {
		return i.box(stringConcat(i, deref[types.String](i, args[0]), deref[types.String](i, args[1])))
	}},
	instr.STRING_NEW_UTF32: {priceCallout, func(i *Interpreter, _ []byte, args [3]types.Boxed) types.Boxed {
		return i.box(stringNewUTF32(deref[types.TypedArray[int32]](i, args[0])))
	}},
	instr.STRING_ENCODE_UTF32: {priceCallout, func(i *Interpreter, _ []byte, args [3]types.Boxed) types.Boxed {
		return i.box(stringEncodeUTF32(deref[types.String](i, args[0])))
	}},
	instr.ARRAY_NEW_DEFAULT: {priceCallout, func(i *Interpreter, code []byte, args [3]types.Boxed) types.Boxed {
		v, err := arrayNewDefault(i, i.snap.Types[instr.ParseU16(code, 1)].(*types.ArrayType), args[0].I32())
		if err != nil {
			panic(err)
		}
		return i.box(v)
	}},
	instr.STRUCT_NEW_DEFAULT: {priceCallout, func(i *Interpreter, code []byte, _ [3]types.Boxed) types.Boxed {
		return i.box(structNewDefault(i, i.snap.Types[instr.ParseU16(code, 1)].(*types.StructType)))
	}},
	instr.MAP_NEW_DEFAULT: {priceCallout, func(i *Interpreter, code []byte, args [3]types.Boxed) types.Boxed {
		v, err := mapNewDefault(i, i.snap.Types[instr.ParseU16(code, 1)].(*types.MapType), args[0].I32())
		if err != nil {
			panic(err)
		}
		return i.box(v)
	}},
	instr.ARRAY_SLICE: {priceCallout, func(i *Interpreter, _ []byte, args [3]types.Boxed) types.Boxed {
		if view(i.heap.At(args[0].Ref())) {
			panic(ErrTypeMismatch)
		}
		v, err := arraySlice(i, args[0], args[1].I32(), args[2].I32())
		if err != nil {
			panic(err)
		}
		return i.box(v)
	}},
	instr.REF_TEST: {priceCast, func(i *Interpreter, code []byte, args [3]types.Boxed) types.Boxed {
		return types.BoxI1(refTest(i, i.snap.Types[instr.ParseU16(code, 1)], args[0]))
	}},
	instr.REF_CAST: {priceCast, func(i *Interpreter, code []byte, args [3]types.Boxed) types.Boxed {
		return refCast(i, i.snap.Types[instr.ParseU16(code, 1)], args[0])
	}},
	instr.REF_EQ: {priceCast, func(i *Interpreter, _ []byte, args [3]types.Boxed) types.Boxed {
		return types.BoxI1(refEq(i, args[0], args[1]))
	}},
	instr.REF_NE: {priceCast, func(i *Interpreter, _ []byte, args [3]types.Boxed) types.Boxed {
		return types.BoxI1(refNe(i, args[0], args[1]))
	}},
	instr.REF_TO_VALUE: {priceCast, func(i *Interpreter, _ []byte, args [3]types.Boxed) types.Boxed {
		return reform(i, args[0], true)
	}},
	instr.REF_TO_POINTER: {priceCast, func(i *Interpreter, _ []byte, args [3]types.Boxed) types.Boxed {
		return reform(i, args[0], false)
	}},
}

// hasJIT reports whether the host architecture has a JIT backend.
var _, hasJIT = host.New()

// wake builds the engine's live state, once.
func (e *engine) wake(i *Interpreter) {
	if e.shared != nil {
		return
	}
	if i.pool != nil {
		e.shared = i.pool.adopt(i)
	} else {
		e.shared = newShared(i)
	}
	e.feedback.table = &e.shared.profiles
	e.reader = e.shared.cache.Attach()
	e.bits = make([]uint64, len(i.tags))
	for t := range i.tags {
		if _, bit, ok := transform.Deliverable(i.tags, t); ok {
			e.bits[t] = 1 << bit
		}
	}
	e.rooms = make([]uint64, i.breadth+2)
	for t, bit := range e.bits {
		for r := len(i.tags[t].Type.Params) + 1; r < len(e.rooms); r++ {
			e.rooms[r] |= bit
		}
	}
}

// close releases the engine's reference to its shared runtime.
func (e *engine) close() error {
	if e.shared == nil {
		return nil
	}
	e.reader.Detach()
	return errors.Join(e.freeErr, e.shared.release())
}

// restore is Interpreter.restore's hook for c, a suspended guest body whose
// handle cont stands above the values a resumption delivers at base, resumed
// under cl by a RESUME of width or, with cl nil, by the host root. It enters
// the restore stub of the image's root function (Machine.Restore) under the
// prompt Interpreter.restore would push and a native one over the same
// handle, which rewinds the image as a native RESUME of that function does,
// and reports whether it did. Before anything changes it declines what only
// the Go entry checks: an image without frames, a body that may suspend a
// tag the native prompt does not deliver, a root function whose code rests or
// has no restore stub, and no interpreter frames for the image or record for
// its root; the stub declines the rest before any write a reader sees.
func (e *engine) restore(i *Interpreter, c *Continuation, cl *clause, cont, base, width int) bool {
	if e.shared == nil || len(c.frames) == 0 || c.frames[0].mark == 0 {
		return false
	}
	u := c.frames[0].fn
	if e.crosses(i, u.addr, cl) || i.fp+len(c.frames) > len(i.frames) || e.ctx == nil || e.depth+1 >= uint64(len(e.ctx.Records)) {
		return false
	}
	code := e.shared.cache.Writer(c.frames[0].mark)
	if code == nil || code.Restore() == 0 || code.Address != u.addr || i.left <= 0 {
		return false
	}
	// Code that rests is entered neither way.
	at := slices.IndexFunc(u.nativeEntries, func(s *nativeEntry) bool { return s.code == code })
	if at < 0 {
		return false
	}
	i.prompts = append(i.prompts, prompt{fp: i.fp, sp: base, cont: cont, clause: cl})
	i.fr.ip += width
	f := &i.frames[i.fp]
	*f = frame{fn: u, ref: u.addr, release: true, bp: base}
	i.fr = f
	i.fp++
	if !e.enter(i, u.nativeEntries[at], code) {
		i.fp--
		i.fr = &i.frames[i.fp-1]
		i.fr.ip -= width
		i.prompts = i.prompts[:len(i.prompts)-1]
		return false
	}
	return true
}

// crosses reports whether a body of the function at addr may suspend a tag
// the native prompt of cl does not deliver (tags), or addr names no
// function of the module: the suspension would cross the Go entry, which
// only stack code does. It reads one word, so a start or restore it
// declines drains nothing.
func (e *engine) crosses(i *Interpreter, addr int, cl *clause) bool {
	suspends := e.shared.suspends
	return addr <= 0 || addr >= len(suspends) || suspends[addr]&^e.tags(i.fr, cl) != 0
}

// enter runs the running frame, a stack one, in code, entered at s: from its
// start, or, for the root of a suspended body, by its restore stub. It reports
// false, with nothing changed, when code does not take the frame.
func (e *engine) enter(i *Interpreter, s *nativeEntry, code *jit.Code) bool {
	f := i.fr
	if len(f.upvals) < len(s.fn.Captures) || e.ctx != nil && e.depth >= uint64(len(e.ctx.Records)) {
		return false
	}
	for n, k := range code.Arguments {
		if k == types.KindI64 && i.stack[f.bp+n].Kind() == types.KindRef {
			return false
		}
	}
	e.load(i, f.bp, 1)
	ctx := e.ctx
	native, body := e.body(i, f)
	if body && slices.Contains(code.Borrows, true) {
		// A native suspension owns every value it captures.
		ctx.Truncate(int(e.depth))
		return false
	}
	entry, params := code.Entry(), i.stack[f.bp:]
	if native != nil {
		if c := i.heap.At(types.Boxed(native.Cont).Ref()).(*Continuation); c.state == suspended {
			ctx.Rewind, entry, params = uint64(len(c.label(i.tags).Type.Returns))+1, code.Restore(), c.stack
		}
	}
	// A return above depth 1 releases no borrowed param.
	var buf [4]types.Boxed
	owned := buf[:0]
	if e.depth > 0 {
		for p, b := range code.Borrows {
			if b {
				owned = append(owned, params[p])
			}
		}
	}
	ctx.Upvals = base(f.upvals)
	mark := ctx.Budget
	start := i.fp - 1
	// The caller may be gone when native code leaves.
	var caller *function
	at := 0
	if start > 0 {
		caller, at = i.frames[start-1].fn, i.frames[start-1].ip
	}
	// Rewinding an image costs what the interpreter's own restore does, and a
	// crossing from a caller that may still become native is its warm-up.
	price := jit.PriceCall
	if ctx.Rewind != 0 || caller != nil && caller.awaits(at) {
		price = 0
	}
	exited := jit.Enter(entry, ctx)
	if ctx.Rewind != 0 {
		ctx.Rewind = 0
		ctx.Truncate(int(e.depth))
		return false
	}
	metric(i, metricEntries, 1)
	work, returned, fault := e.settle(i, code, s, exited, mark, start,
		func(exit *jit.Exit) { e.materialize(i, exit, start, f.ref, f.release) },
	)
	// The loops around s, and what called it, are as hot as when the interpreter
	// does the work.
	s.fn.count(s.ip, int(work)*grain)
	if caller != nil {
		caller.count(at, int(work)*grain)
	}
	op, _ := i.Opcode()
	if s.ip == 0 && (returned || op == instr.SUSPEND) {
		// Native code counts its calls and back edges; the rest of a body that
		// returned or suspended is work too.
		price -= int64(s.fn.weight-grain) * jit.Scale / grain
	}
	if !s.ledger.Charge(price) {
		s.rest()
	}
	if e.depth == 0 && e.tcache.dirty {
		e.tcache.flush(i)
	}
	if fault != nil {
		panic(fault)
	}
	if !returned {
		return true
	}
	if native != nil {
		ctx.Truncate(int(e.depth))
		if e.switched(i, f, native) {
			return true
		}
	}
	i.drop(owned)
	e.leaveOSR(i, code)
	return true
}

// body pushes the native prompt of the running frame's own body, entered at
// one of its native entries, when the frame is its root and may suspend a tag that
// native code ends at that prompt; body reports whether the frame is a body's
// root at all.
func (e *engine) body(i *Interpreter, f *frame) (native *jit.Prompt, body bool) {
	n, addr := len(i.prompts)-1, f.fn.addr
	if n < 0 || i.prompts[n].fp != i.fp-1 || i.prompts[n].cont == 0 || !f.release || f.ref != addr || addr <= 0 {
		return nil, false
	}
	p, suspends := i.prompts[n], e.shared.suspends
	tags := e.tags(&i.frames[i.fp-2], p.clause)
	if addr >= len(suspends) || suspends[addr]&tags == 0 {
		return nil, true
	}
	takes := tags
	if p.clause == nil {
		takes = ^uint64(0)
	}
	return e.ctx.Push(uint64(types.BoxRef(p.cont)), tags, takes), true
}

// tags returns the tags the native prompt of a body resumer resumed under cl
// delivers: a RESUME's clause, those of its clauses native code delivers,
// and no other it takes; the host root, which takes every tag, those whose
// params and handle fit the results resumer holds, the room of the synthetic
// frame that resumes, so stack code raises any other.
func (e *engine) tags(resumer *frame, cl *clause) uint64 {
	var tags uint64
	if cl != nil {
		for _, t := range cl.tags {
			tags |= e.bits[t]
		}
		return tags
	}
	return e.rooms[min(resumer.fn.returns, len(e.rooms)-1)]
}

// switched reports whether the body f ran, entered at a native entry under
// native, suspended to it, and if so delivers as Interpreter.suspend does.
func (e *engine) switched(i *Interpreter, f *frame, native *jit.Prompt) bool {
	c := i.heap.At(types.Boxed(native.Cont).Ref()).(*Continuation)
	if c.state != suspended {
		return false
	}
	p := i.prompts[len(i.prompts)-1]
	i.prompts = i.prompts[:len(i.prompts)-1]
	tag, bp := c.label(i.tags), f.bp
	*f = frame{}
	i.fp--
	i.fr = &i.frames[i.fp-1]
	i.sp = bp + len(tag.Type.Params) + 1
	i.deliver(p.clause, tag)
	return true
}

// materialize materializes every native activation of the current run, from
// depth upward, as frames from start and positions the interpreter at the
// innermost one. The run's first activation was entered through ref, and
// release reports whether it owns that reference. An activation a RESUME
// started runs under its prompt, which goes to i.prompts below every prompt
// of a frame above the run.
func (e *engine) materialize(i *Interpreter, exit *jit.Exit, start, ref int, release bool) {
	ctx := e.ctx
	floor, depth := int(e.depth), ctx.Level()

	maps := make([]jit.Frame, depth-floor)
	refs := make([]int, depth-floor)
	owns := make([]bool, depth-floor)

	lent := make([][]int, depth-floor)
	var prompts []prompt
	maps[depth-floor-1] = exit.Frame
	refs[0], owns[0] = ref, release
	for k := depth - 2; k >= floor; k-- {
		call := e.callSite(k)
		maps[k-floor] = call.Frame
		refs[k-floor+1] = e.callee(k, call)
		owns[k-floor+1] = call.Owned || call.Code == instr.RESUME
		lent[k-floor+1] = call.Lent
		if call.Code == instr.RESUME {
			cont := types.Boxed(ctx.Read(k, *call.Target)).Ref()
			// The call's frame stands past its RESUME.
			code, at := i.function(call.Frame.Address).Code, 0
			instr.ForEach(code, func(ip int, inst instr.Instruction) bool {
				at = ip
				return ip+inst.Width() < call.Frame.IP
			})
			cl := newClause(code, at)
			prompts = append(prompts, prompt{fp: start + k - floor + 1, sp: e.frameBase(i, k+1), cont: cont, clause: cl})
		}
	}
	slices.Reverse(prompts)
	at := len(i.prompts)
	for at > 0 && i.prompts[at-1].fp > start {
		at--
	}
	i.prompts = slices.Insert(i.prompts, at, prompts...)

	var moved []int
	for j := range maps {
		if ref := e.frame(i, start+j, floor+j, maps[j], refs[j], owns[j]); ref > 0 {
			moved = append(moved, ref)
		}
	}
	for j := 1; j < len(maps); j++ {
		bp := i.frames[start+j].bp
		for _, p := range lent[j] {
			i.heap.Retain(i.stack[bp+p])
		}
	}
	i.fp = start + len(maps)
	i.fr = &i.frames[i.fp-1]
	ctx.Truncate(floor)
	ctx.Abandon()
	// Last: a Close that panics unwinds these frames, which have to be whole.
	// Deferred, so that one that does leaves no other reference held.
	for _, ref := range moved {
		defer i.heap.Dec(ref)
	}
}

// suspended reports the frame a suspended native activation leaves stale in
// frame slot, read from its call site, or the frame a served RESUME's
// stand-in in slot runs at that RESUME's offset, and whether slot is such a
// frame.
func (e *engine) suspended(i *Interpreter, slot int) (types.Frame, bool) {
	for _, s := range e.spans {
		if slot >= s.start && slot < s.at {
			m := e.callSite(s.depth + slot - s.start).Frame
			return types.Frame{Func: m.Address, IP: m.IP}, true
		}
		if slot == s.at && s.resume != nil {
			return types.Frame{Func: i.frames[slot].fn.addr, IP: s.ip + i.frames[slot].ip}, true
		}
	}
	return types.Frame{}, false
}

// callSite returns the exit of the call suspended native activation k makes.
func (e *engine) callSite(k int) *jit.Exit {
	pc := e.ctx.Records[k+1].PC
	code := e.reader.Find(pc)
	id, ok := code.CallSite(pc)
	if !ok {
		panic("interp: native return address with no call site")
	}
	return &code.Exits[id]
}

// frame materializes activation k from m as frame at, entered through ref.
// release reports whether k owns ref: the run's first activation follows the
// entering call site, and every other one follows the call site's own Owned
// decision in the caller's compiled code. It returns the reference the frame
// owned and no longer runs through, for its caller to release, or zero.
func (e *engine) frame(i *Interpreter, at, k int, m jit.Frame, ref int, release bool) (moved int) {
	ctx := e.ctx
	u, upvals := i.callee(ref)
	if to := i.functions[m.Address]; u != to {
		// A tail call inside native code moved to another function of its
		// translation: stack code released ref there and the frame runs addr through
		// no reference of its own.
		if release {
			moved = ref
		}
		u, ref, release, upvals = to, m.Address, false, nil
	}
	f := &i.frames[at]
	f.fn, f.phase = u, stacked
	f.ref = ref
	f.release = release
	f.bp = e.frameBase(i, k)
	f.ip = m.IP
	f.upvals = upvals

	sp := f.bp + u.slots
	if sp+len(m.Stack) > len(i.stack) {
		panic(ErrStackOverflow)
	}
	// The operation boxes its values again when it runs.
	for _, n := range m.Boxes {
		i.heap.Release(i.stack[f.bp+n])
	}
	for j, o := range m.Stack {
		i.stack[sp+j] = i.operand(o.Value.Kind, ctx.Read(k, o.Value), o.Owned)
	}
	sp += len(m.Stack)

	e.writeback(i, k, f.bp, m.Locals)

	if k == ctx.Level()-1 {
		i.sp = sp
	}
	return moved
}

// quiesce marks a quiescent point, where the engine runs no native activation and
// holds no code it read before, then frees what every reader has passed.
func (e *engine) quiesce() {
	if e.shared == nil {
		return
	}
	e.reader.Quiesce()
	e.freeErr = errors.Join(e.freeErr, e.shared.cache.Reclaim())
}

// settle serves the exits of code's activation, entered at native entry s and entered
// or resumed with exited true, through safepoints, releases, bridges, and
// calls. mark is Context.Budget at entry, and the entered activation
// materializes as frame start. work is what native code did, in units;
// returned reports that the activation returned; fault is a panic a call
// raised past its native caller, which the caller re-raises once native code
// has returned.
//
// Each exit costs the code by its class (jit.Class): a trap nothing; a deopt
// its refutation (account); a fallback its price; a runtime exit its price,
// charged to the entry's ledger before it is served. Code that no longer pays
// rests.
func (e *engine) settle(i *Interpreter, code *jit.Code, s *nativeEntry, exited bool, mark int64, start int, deopt func(*jit.Exit)) (work int64, returned bool, fault any) {
	ctx := e.ctx
	ledger := &s.ledger
	for {
		entered, worth := code, code.Worth
		if exited && ctx.Level() != int(e.depth)+1 {
			entered = e.reader.Find(ctx.PC())
			worth += entered.Worth
		}
		spent := mark - ctx.Budget
		work += spent
		mark = ctx.Budget
		if len(code.CallSites) > 0 {
			// Work past that stays native when code rests.
			spent = min(spent, worth)
		}
		ledger.Spend(spent)
		e.release(i)
		if !exited {
			return work, true, nil
		}

		exit := &entered.Exits[ctx.Exit()]
		if i.profiler != nil {
			metric(i, metricExits, 1, prof.Label{Key: "kind", Value: exit.Kind.String()})
		}
		switch exit.Kind {
		case jit.ExitSafepoint:
			// A back edge heavier than the quota owes a tick per quota it
			// spent.
			ticks := 1
			for ctx.Budget += e.quota; ctx.Budget <= 0; ctx.Budget += e.quota {
				ticks++
			}
			spent := i.hook != nil || i.cancelled()
			if i.metered() {
				for t := 0; t < ticks && !spent; t++ {
					spent = !i.burn()
				}
				i.sample(exit.Frame.Address, exit.Frame.IP)
			}
			if spent {
				// The tick is due in dispatch, which does what native code
				// cannot.
				deopt(exit)
				i.left, i.wait = 0, i.share
				return work, false, nil
			}
			e.sync(i)
			mark = ctx.Budget
			e.drain(i)
			exited = jit.Resume(ctx)
		case jit.ExitSuspend:
			ledger.Charge(priceCallout)
			e.prepare(i, exit)
			e.sync(i)
			exited = jit.Resume(ctx)
		case jit.ExitRelease:
			ledger.Charge(priceRelease)
			e.free(i, types.Boxed(ctx.Results[0]).Ref(), start, s.loop)
			e.sync(i)
			exited = jit.Resume(ctx)
		case jit.ExitBridge, jit.ExitBox:
			// Charged before serving: a deopt that refuses the charge would
			// run a bridge's op twice. A bridge the interpreter declines costs
			// its fallback alone.
			c, price := callouts[exit.Code], priceBridge
			if exit.Kind != jit.ExitBridge {
				c = callout{}
			}
			walks := exit.Kind == jit.ExitBridge && exit.Code == instr.RESUME
			switch {
			case walks:
				price = priceCallout
			case c.serve != nil:
				price = c.price
			}
			class := jit.ClassRuntime
			if exit.Kind == jit.ExitBridge && c.serve == nil {
				class = e.classify(i, exit)
			}
			if class == jit.ClassRuntime {
				if !ledger.Charge(price) {
					deopt(exit)
					s.rest()
					return work, false, nil
				}
				var served bool
				var refuted []types.Boxed
				switch {
				case walks:
					if fault := e.next(i, exit); fault != nil {
						deopt(exit)
						return work, false, fault
					}
					served = true
				case c.serve != nil:
					served = completes(func() { e.callout(i, exit, c.serve) })
				case exit.Kind == jit.ExitBridge:
					var fault any
					if refuted, served, fault = e.bridge(i, exit); fault != nil {
						deopt(exit)
						e.account(i, exit, jit.ClassTrap, entered, s)
						return work, false, fault
					}
					// A native struct.new takes its object from the bin its
					// miss fills.
					if served && exit.Code == instr.STRUCT_NEW {
						e.tcache.fill(i, instr.ParseU16(i.function(exit.Frame.Address).Code, exit.Frame.IP+1), 0)
					}
				default:
					// Boxed in place, as stack-code boxI64 does; heap
					// exhaustion declines.
					served = completes(func() { ctx.Results[0] = uint64(i.boxI64(int64(ctx.Results[0]))) })
				}
				if refuted != nil {
					deopt(exit)
					e.skip(i, exit, refuted)
					e.account(i, exit, jit.ClassDeopt, entered, s)
					return work, false, nil
				}
				if served {
					e.sync(i)
					exited = jit.Resume(ctx)
					continue
				}
				class = jit.ClassTrap
			}
			deopt(exit)
			e.account(i, exit, class, entered, s)
			return work, false, nil
		case jit.ExitCall, jit.ExitResume:
			ref := e.callee(ctx.Level()-1, exit)
			if i.hook != nil {
				deopt(exit)
				e.replay(i, exit, ref)
				return work, false, nil
			}
			// A callee compiled meanwhile is called directly from now on: no
			// site of its own may ask again.
			e.drain(i)
			free, ok := e.admits(i, exit, ref)
			if !ok {
				deopt(exit)
				e.replay(i, exit, ref)
				e.account(i, exit, jit.ClassFallback, entered, s)
				return work, false, nil
			}
			if !free && !ledger.Charge(jit.PriceCall) {
				deopt(exit)
				e.replay(i, exit, ref)
				s.rest()
				return work, false, nil
			}
			if fault, ok := e.bridgeCall(i, exit, ref, start, deopt); !ok {
				return work, false, fault
			}
			e.sync(i)
			mark = ctx.Budget
			exited = jit.Resume(ctx)
		default:
			deopt(exit)
			e.account(i, exit, exit.Class, entered, s)
			return work, false, nil
		}
	}
}

// load points the native context at i for an entry whose frame starts at stack
// index bp. spare is how many more nested activations the entry may start: an
// OSR entry replaces the running frame instead of pushing one.
func (e *engine) load(i *Interpreter, bp, spare int) {
	if e.ctx == nil {
		ctx, err := jit.NewContext(nativeStack)
		if err != nil {
			panic(err)
		}
		e.tcache = newTcache(len(i.snap.Types))
		ctx.Budget = e.quota
		ctx.Bins = base(e.tcache.table)
		e.ctx = ctx
	}
	ctx := e.ctx
	e.sync(i)
	ctx.Globals = base(i.globals)
	ctx.Natives = uintptr(e.shared.cache.Natives())
	ctx.Resumes = uintptr(e.shared.cache.Resumes())
	ctx.Top = base(i.stack) + uintptr(len(i.stack))*unsafe.Sizeof(types.Boxed(0))
	ctx.FB = base(i.stack[bp:])
	ctx.SetEdge(min(len(ctx.Records), int(e.depth)+len(i.frames)-i.fp+spare))
	ctx.SetLevel(int(e.depth))
	ctx.Truncate(int(e.depth))
	// A native rewind left rewind entries in the records it filled; the stub
	// enters the body itself through a zero one.
	ctx.Records[e.depth].Entry = 0
}

// sync points the native context at i's heap and counts, which a bridge or a
// call may have moved, and gives native code its release buffer, unless the
// heap holds a value with a Close, which every release must run at once.
func (e *engine) sync(i *Interpreter) {
	e.ctx.Heap, e.ctx.RC = i.heap.Bases()
	e.ctx.Free = jit.Releases
	if i.heap.Closes() {
		e.ctx.Free = 0
	}
}

// release releases what native code buffered since the last exit, in the
// order it did, which fills the buffer from its end.
func (e *engine) release(i *Interpreter) {
	for k := jit.Releases - 1; k >= 0 && e.ctx.Released[k] != 0; k-- {
		i.heap.Dec(types.Boxed(e.ctx.Released[k]).Ref())
		e.ctx.Released[k] = 0
	}
}

// free releases the last reference to addr for native code entered at frame
// start. A Close that panics leaves words behind that no longer own a
// reference, which a sweep would release again. Native code releases from
// registers what operand slots name, so each of them is forgotten. It clears or
// overwrites a local it releases at a loop or in the module, so there only the
// local naming addr goes. A called function releases its borrowed params
// without clearing them, so it forgets every local too. A forgotten word that
// still owned its reference leaks it until Reset.
func (e *engine) free(i *Interpreter, addr, start int, loop bool) {
	done := false
	defer func() {
		if done {
			return
		}
		f := &i.frames[start]
		kept := 0
		if loop {
			kept = f.fn.slots
		}
		words := i.stack[f.bp:i.sp]
		for k, w := range words {
			if k >= kept || w.IsRef() && w.Ref() == addr {
				words[k] = types.BoxedNull
			}
		}
	}()
	i.heap.Dec(addr)
	done = true
}

// classify reports the class of a bridge exit: jit.ClassTrap for a control
// transfer and jit.ClassFallback for an op the interpreter does not run, and
// jit.ClassRuntime when bridge can run it: its handler admits the operands
// (bridgeable), a frame is free, and no operand is a host view, whose
// conversions are host code. It changes nothing.
func (e *engine) classify(i *Interpreter, exit *jit.Exit) jit.Class {
	switch {
	case exit.Code == instr.RESUME:
		if c, _ := e.walker(i, exit); c == nil {
			return jit.ClassDeopt
		}
		return jit.ClassRuntime
	case !bridgeable[exit.Code] && exit.Code.Writes(instr.Branch):
		return jit.ClassTrap
	case !bridgeable[exit.Code], i.fp >= len(i.frames):
		return jit.ClassFallback
	}
	k := e.ctx.Level() - 1
	m := exit.Frame
	for _, o := range m.Stack[len(m.Stack)-exit.Pops:] {
		if o.Value.Kind != types.KindRef {
			continue
		}
		if v := fromWord(i, o.Value.Kind, e.ctx.Read(k, o.Value)); v.Kind() == types.KindRef && view(i.heap.At(v.Ref())) {
			return jit.ClassFallback
		}
	}
	return jit.ClassRuntime
}

// bridge runs exit's stack handler once against its boxed operands, which
// classify admitted. It reports false when the heap refuses an operand's box,
// which stack code raises, and a handler's panic, the op's trap, as fault.
// It leaves native registers untouched; asm.Resume restores them.
//
// Native code takes each result as the kind exit declares, which the handler
// does not hold to when the declaration is wrong about a value: bridge then
// hands native code nothing and returns the results, for skip.
//
// The caller raises fault at the op, which does not run again: the panic may be
// that of a Close the op ran, after its effect. Before running it, bridge retains every ref
// operand for the handler; on a panic it releases the operand slots, which own
// what they still hold (docs/memory-model.md). A trapped attempt can leave
// changed only heap and count storage growth, stack slots above the frame, and
// i.frames[i.fp]: bridgeable admits no handler that writes heap contents,
// allocates, or retains anything but its operands before its last panic point.
func (e *engine) bridge(i *Interpreter, exit *jit.Exit) (refuted []types.Boxed, ok bool, fault any) {
	ctx := e.ctx
	k := ctx.Level() - 1
	m := exit.Frame
	bp := e.frameBase(i, k)
	sp := bp + i.functions[m.Address].slots

	tail := m.Stack[len(m.Stack)-exit.Pops:]
	made := 0
	if !completes(func() {
		for j, o := range tail {
			i.stack[sp+j], made = fromWord(i, o.Value.Kind, ctx.Read(k, o.Value)), j+1
		}
	}) {
		// The heap refused the box of a wide i64: stack code raises it.
		for j, o := range tail[:made] {
			if o.Value.Kind == types.KindI64 {
				i.heap.Release(i.stack[sp+j])
			}
		}
		return nil, false, nil
	}
	for j, o := range tail {
		if o.Value.Kind == types.KindRef {
			i.heap.Retain(i.stack[sp+j])
		}
	}

	savedFr, savedSP := i.fr, i.sp
	f := &i.frames[i.fp]
	*f = frame{fn: i.functions[m.Address], bp: bp, ip: m.IP}
	i.fr = f
	i.sp = sp + len(tail)

	func() {
		defer func() { fault = recover() }()
		f.fn.handlers[tierStack][f.ip](i)
	}()
	if fault == nil {
		results := i.stack[i.sp-len(exit.Results) : i.sp]
		for j, kind := range exit.Results {
			// Native code takes any value as a ref, and an i64 boxed or not.
			if _, ok := i.raw(results[j], kind); !ok && kind != types.KindRef {
				refuted = slices.Clone(results)
				i.fr, i.sp = savedFr, savedSP
				return refuted, true, nil
			}
		}
		for j, kind := range exit.Results {
			ctx.Results[j] = toWord(i, kind, results[j])
		}

		for _, o := range tail[len(tail)-exit.Adopts:] {
			if o.Value.Kind == types.KindRef {
				i.heap.Release(types.Boxed(ctx.Read(k, o.Value)))
			}
		}
	} else {
		// The operand slots own what they hold, so a release of each undoes
		// the retain and drops a cell fromWord boxed.
		for _, v := range i.stack[sp : sp+len(tail)] {
			i.heap.Release(v)
		}
	}
	i.fr, i.sp = savedFr, savedSP
	return nil, fault == nil, fault
}

// callout serves exit, a bridge of an operation callouts serve with serve: it
// hands native code serve's result word through Context.Results. A panic
// (heap exhaustion, or the operation's own fault, a cast that misses
// included) happens before anything is published and leaves every operand's
// reference count as it was; stack code runs the operation again and
// reports it.
func (e *engine) callout(i *Interpreter, exit *jit.Exit, serve func(*Interpreter, []byte, [3]types.Boxed) types.Boxed) {
	ctx := e.ctx
	k := ctx.Level() - 1
	m := exit.Frame
	var args [3]types.Boxed
	for j, o := range m.Stack[len(m.Stack)-exit.Pops:] {
		args[j] = fromWord(i, o.Value.Kind, ctx.Read(k, o.Value))
	}
	code := i.function(m.Address).Code[m.IP:]
	v := types.BoxedNull
	defer func() {
		// The box of a wide i64 has no owner, unless it is the result.
		for j, o := range m.Stack[len(m.Stack)-exit.Pops:] {
			if o.Value.Kind == types.KindI64 && args[j] != v {
				i.heap.Release(args[j])
			}
		}
	}()
	v = serve(i, code, args)
	ctx.Results[0] = toWord(i, exit.Results[0], v)
	switch exit.Code {
	case instr.STRUCT_NEW_DEFAULT:
		e.tcache.fill(i, instr.ParseU16(code, 1), 0)
	case instr.ARRAY_NEW_DEFAULT:
		e.tcache.fill(i, instr.ParseU16(code, 1), int(args[0].I32()))
	}
}

// next serves exit, the slow path of a native walker step, with the step
// stack-code RESUME takes (Interpreter.advance): the presence word and the
// element's values reach native code through Context.Results, and the end of
// the walk releases the handle native code passed. A panic (heap exhaustion)
// is fault, which stack code raises at the RESUME once native code has
// returned, as its own step would.
func (e *engine) next(i *Interpreter, exit *jit.Exit) (fault any) {
	defer func() {
		fault = recover()
	}()
	c, addr := e.walker(i, exit)
	values, more := i.advance(c, addr, e.scratch[:0])
	e.scratch = values[:0]
	e.ctx.Results[0] = toWord(i, types.KindI1, types.BoxI1(more))
	for j, v := range values {
		e.ctx.Results[1+j] = toWord(i, exit.Results[1+j], v)
	}
	return nil
}

// walker returns the built-in walker exit, the slow path of a native walker
// step (ssa.OpNext at a RESUME), steps, and the handle native code passes for
// it; the walker is nil when it cannot step in place (Continuation.steps): that
// deopt refutes the site, and stack code runs the RESUME.
func (e *engine) walker(i *Interpreter, exit *jit.Exit) (*Continuation, int) {
	m := exit.Frame
	addr := types.Boxed(e.ctx.Read(e.ctx.Level()-1, m.Stack[len(m.Stack)-exit.Pops].Value)).Ref()
	if c, ok := i.heap.At(addr).(*Continuation); ok && c.steps(&i.heap, addr) {
		return c, addr
	}
	return nil, addr
}

// prepare serves exit, an ExitSuspend of a native suspension in flight
// (jit.Unwind): it gives the image of the continuation the suspension's
// prompt holds what native code writes only scalars beside, as
// Interpreter.suspend would leave it. At the SUSPEND it makes room for every
// frame, every inner prompt, and the image's slots, whose tag native code
// records itself (Continuation.mark); at a RESUME it makes the inner prompt
// the RESUME's pad pops one of its clause;
// in every case it makes the frame of exit's activation one of its function,
// entered through the function's own reference: its stack code,
// reference, and return count. A handle with another reference stays with
// its other holders consumed, as Interpreter.suspend leaves it, and the
// prompt owns a new handle the image moves to; without room for one, the
// prompt stops delivering, so the suspension falls back and stack code
// reports the failure.
func (e *engine) prepare(i *Interpreter, exit *jit.Exit) {
	ctx, m := e.ctx, exit.Frame
	p, root, inner := ctx.Suspending()
	ref := types.Boxed(p.Cont).Ref()
	c := i.heap.At(ref).(*Continuation)
	if i.heap.Count(ref) > 1 {
		next := &Continuation{}
		if !completes(func() { ref = i.heap.Add(next) }) {
			p.Tags = 0
			return
		}
		c.move(next)
		i.heap.Dec(types.Boxed(p.Cont).Ref())
		p.Cont, c = uint64(types.BoxRef(ref)), next
	}
	fn := i.function(m.Address)
	switch instr.Opcode(fn.Code[m.IP]) {
	case instr.SUSPEND:
		if n := int(ctx.Unwind.Frames); cap(c.frames) < n {
			c.frames = slices.Grow(c.frames[:cap(c.frames)], n-cap(c.frames))[:0]
		}
		if n := int(ctx.Unwind.End-ctx.Records[root].FB) / 8; cap(c.stack) < n {
			c.stack = make([]types.Boxed, 0, n)
		}
		if n := int(ctx.Unwind.Prompts); cap(c.prompts) < n {
			c.prompts = slices.Grow(c.prompts[:cap(c.prompts)], n-cap(c.prompts))[:0]
		}
	case instr.RESUME:
		cl := newClause(fn.Code, m.IP)
		cl.site = int(uint64(m.Address)<<32 | uint64(m.IP+cl.width))
		c.prompts[:cap(c.prompts)][inner] = prompt{clause: cl}
	}
	f := &c.frames[:cap(c.frames)][ctx.Level()-1-root]
	if f.fn == nil || f.fn.addr != m.Address || f.ref != m.Address {
		*f = frame{fn: i.functions[m.Address], ref: m.Address}
	}
}

// admits reports whether exit's call or RESUME through ref can run while its
// native caller stays suspended (ok): with room to push the callee or the
// handle, for a callee target resolves, or a continuation that takes the
// values exit passes and returns the kinds native code reads back, unless
// stack code raises at its RESUME anyway. free reports a guest callee or
// body whose native code may still come: its warm-up costs the caller nothing.
func (e *engine) admits(i *Interpreter, exit *jit.Exit, ref int) (free, ok bool) {
	bp := e.frameBase(i, e.ctx.Level()-1)
	if bp+i.functions[exit.Frame.Address].slots+len(exit.Frame.Stack)+exit.Args >= len(i.stack) {
		return false, false
	}
	if exit.Kind == jit.ExitCall {
		addr, ok := target(i, exit, ref)
		if !ok {
			return false, false
		}
		// A host callee never compiles, so it is never pending.
		_, host := i.heap.At(ref).(*HostFunction)
		return !host && e.pending(i, addr), true
	}
	if ref <= 0 || ref >= i.heap.Len() {
		return false, false
	}
	c, ok := i.heap.At(ref).(*Continuation)
	if !ok || c.state == consumed || c.state == running {
		return false, true
	}
	passes := c.arity(i.tags, exit.Code == instr.RESUME_THROW)
	if passes != exit.Args || !slices.Equal(types.Kinds(c.Typ.Returns), exit.Returns) {
		return false, false
	}
	return e.waits(i, c), true
}

// bridgeCall runs exit's call in the interpreter while its native caller stays
// suspended, and reports whether native code resumes. A frame standing in
// for the caller runs only its CALL; the native activations below it keep
// their frame slots from start, which no handler search or unwinding crosses
// (Interpreter.floor), and native entries meanwhile start their records
// above them (depth). On return the results go where the call's exit map
// reads them and the suspended state comes back. Anything else leaving the
// callee materializes the caller under the callee's live frames: a
// cancellation continues in stack code, an escape, a THROW or SUSPEND whose search
// the floor stopped, searches again over the materialized frames, and any
// other panic, the retry's included, is fault. A callee that returned a value
// native code cannot read (raws) leaves its results to stack code.
func (e *engine) bridgeCall(i *Interpreter, exit *jit.Exit, ref, start int, deopt func(*jit.Exit)) (fault any, ok bool) {
	ctx := e.ctx
	k := ctx.Level() - 1
	m := exit.Frame
	at := start + k - int(e.depth)
	bp := e.frameBase(i, k)

	state, edge, mark, depth, floor := ctx.State, ctx.Edge, ctx.Prompt, e.depth, i.floor
	fr, fp, sp, saved := i.fr, i.fp, i.sp, i.frames[at]

	if e.stands == nil {
		// Frames hold pointers into stands, which must not move.
		e.stands = make([]function, len(ctx.Records))
	}
	u := i.functions[m.Address]
	caller := &e.stands[k]
	*caller = function{Function: u.Function, addr: u.addr, returns: u.returns, slots: u.slots}
	i.frames[at] = frame{fn: caller, bp: bp, ip: m.IP}
	var s *served
	if exit.Kind == jit.ExitResume {
		s = e.stand(i, exit)
		caller.code, i.frames[at].ip = s.code, 0
	} else {
		// The stand-in's code ends at its CALL, so that dispatch ends there.
		caller.code = u.handlers[tierStack][:m.IP]
	}
	i.fr, i.fp = &i.frames[at], at+1
	args := bp + i.functions[m.Address].slots + len(m.Stack)
	i.sp = args
	// A host function reads its caller's locals.
	e.writeback(i, k, bp, m.Locals)
	e.replay(i, exit, ref)
	held := len(e.kept)
	for _, p := range exit.Kept {
		i.heap.Retain(i.stack[args+p])
		e.kept = append(e.kept, i.stack[args+p])
	}
	e.depth, i.floor = uint64(k+1), at+1
	e.spans = append(e.spans, span{start: start, at: at, depth: int(depth), ip: m.IP, resume: s})
	fault, err := i.guarded()
	e.spans = e.spans[:len(e.spans)-1]
	e.depth, i.floor = depth, floor
	kept := e.kept[held:]
	e.kept = e.kept[:held]

	selector, top, kinds := 0, i.sp, exit.Returns
	if len(exit.Results) > 0 {
		kinds = exit.Results
	}
	if s != nil {
		selector = len(s.kinds)
		if ip := i.frames[at].ip; ip > s.syn.width {
			selector = ip - s.syn.width - 1
			top, kinds = top-1, s.kinds[selector]
		}
	}
	done := err == nil && fault == nil
	if done && raws(i, kinds, i.stack[top-len(kinds):top]) {
		if s != nil {
			ctx.Results[0] = uint64(selector)
		}
		for j, kind := range exit.Results {
			ctx.Results[j] = toWord(i, kind, i.stack[i.sp-len(exit.Results)+j])
		}
		i.fr, i.fp, i.sp, i.frames[at] = fr, fp, sp, saved
		ctx.State, ctx.Edge, ctx.Prompt = state, edge, mark
		ctx.SetLevel(k + 1)
		return nil, true
	}

	i.drop(kept)

	ip, live := i.frames[at].ip, [...]int{i.fp, i.sp}
	inner := i.fr
	ctx.State, ctx.Prompt = state, mark
	ctx.SetLevel(k + 1)
	i.fr, i.fp, i.sp, i.frames[at] = fr, fp, sp, saved
	deopt(exit)
	if s != nil {
		// Clause offsets are relative to the RESUME's own end, where the
		// materialized resumer stands. Only the prompts this stand-in pushed
		// give way: an outer activation of the same RESUME shares syn and
		// still stands in.
		ip += m.IP
		if done && selector < len(s.kinds) {
			ip = m.IP + s.cl.width + s.cl.offsets[slices.Index(s.cl.tags, s.syn.tags[selector])]
		}
		for j := range i.prompts {
			if i.prompts[j].clause == s.syn && i.prompts[j].fp > at {
				i.prompts[j].clause = s.cl
			}
		}
	}
	i.frames[at].ip = ip
	i.fr, i.fp, i.sp = inner, live[0], live[1]
	if e, ok := fault.(escape); ok {
		fault = nil
		func() {
			defer func() { fault = recover() }()
			e.retry()
		}()
	}
	return fault, false
}

// writeback stores activation k's locals, which native code holds in
// registers, to their slots at bp.
func (e *engine) writeback(i *Interpreter, k, bp int, locals []jit.Local) {
	for _, l := range locals {
		boxed := i.operand(l.Value.Kind, e.ctx.Read(k, l.Value), true)
		i.heap.Release(i.stack[bp+l.Index])
		i.stack[bp+l.Index] = boxed
	}
}

// stand returns the stand-in code of exit, an ExitResume, building and
// caching it the first time its RESUME is served.
func (e *engine) stand(i *Interpreter, exit *jit.Exit) *served {
	m := exit.Frame
	key := resumption{addr: m.Address, ip: m.IP, tags: exit.Tags}
	if s := e.resumes[key]; s != nil {
		return s
	}
	code := i.function(m.Address).Code
	cl := newClause(code, m.IP)
	syn := &clause{width: cl.width}
	var kinds [][]types.Kind
	for bit := range 64 {
		if exit.Tags&(1<<bit) != 0 {
			syn.tags = append(syn.tags, bit)
			syn.offsets = append(syn.offsets, len(syn.offsets)+1)
			kinds = append(kinds, types.Kinds(i.tags[bit].Type.Params))
		}
	}
	throw := instr.Opcode(code[m.IP]) == instr.RESUME_THROW
	s := &served{code: []func(*Interpreter){func(i *Interpreter) { i.resume(syn, throw) }}, syn: syn, cl: cl, kinds: kinds}
	if e.resumes == nil {
		e.resumes = map[resumption]*served{}
	}
	e.resumes[key] = s
	return s
}

// frameBase is the stack index where native activation k's frame starts.
func (e *engine) frameBase(i *Interpreter, k int) int {
	return int((e.ctx.Records[k].FB - base(i.stack)) / unsafe.Sizeof(types.Boxed(0)))
}

// replay pushes exit's callee over its arguments at i.fr's CALL, or the
// handle over the values of its RESUME, which the interpreter then runs: it
// retains each lent argument and a borrowed ref, since the instruction
// adopts both. The callee is recorded (see).
func (e *engine) replay(i *Interpreter, exit *jit.Exit, ref int) {
	for _, p := range exit.Lent {
		i.heap.Retain(i.stack[i.sp+p])
	}
	i.sp += exit.Args
	boxed := types.BoxRef(ref)
	if !exit.Owned {
		i.heap.Retain(boxed)
	}
	i.stack[i.sp] = boxed
	i.sp++

	if exit.Kind == jit.ExitCall {
		i.fr.ip--
		e.see(i, ref)
	}
}

// skip finishes exit's bridge in stack code, once materialize has rebuilt
// its frame: it takes the operands the op consumed off the stack, pushes
// results, which own their refs, and goes on past the op, which has taken
// effect and does not run again.
func (e *engine) skip(i *Interpreter, exit *jit.Exit, results []types.Boxed) {
	i.sp -= exit.Pops
	i.drop(i.stack[i.sp : i.sp+exit.Pops])
	i.sp += copy(i.stack[i.sp:], results)
	i.fr.ip = exit.Frame.IP + instr.Instruction(i.fr.fn.Code[exit.Frame.IP:]).Width()
}

// callee is the reference activation k's ExitCall call goes through: the
// body's function of a RESUME, the closure it maps, or else its function;
// or the handle of the continuation an ExitResume resumes.
func (e *engine) callee(k int, call *jit.Exit) int {
	if call.Target == nil || call.Kind == jit.ExitCall && call.Code == instr.RESUME {
		return call.Callee
	}
	return types.Boxed(e.ctx.Read(k, *call.Target)).Ref()
}

// leaveOSR closes the activation that ran the frame once it returned. Ordinary RETURN results are already at the frame base; module
// completion leaves results past locals and advances IP past code so stack
// dispatch completes.
func (e *engine) leaveOSR(i *Interpreter, c *jit.Code) {
	f := i.fr
	if f.fn.addr == 0 {
		f.ip = len(f.fn.Code)
		i.sp = f.bp + f.fn.slots + c.Results
		return
	}
	if len(c.Registers) > 0 {
		// Native code released what the slots held, also for a box the heap
		// refuses.
		clear(i.stack[f.bp:i.sp])
	}
	// The Go entry stub staged each register-convention result raw: box it
	// into its slot, as stack-code RETURN would.
	for n, k := range c.Registers {
		i.stack[f.bp+n] = fromWord(i, k, e.ctx.Results[n])
	}
	i.leave(f, f.bp+f.fn.returns)
}

// newShared builds a fresh, unshared JIT runtime for i's program: a Cache
// sized to i's code, a single-worker compile Queue of i's limit, and i's
// constant module.
func newShared(i *Interpreter) *shared {
	r := &shared{
		cache:  jit.NewCache(len(i.functions)),
		queue:  compile.NewQueue(func() compile.Machine { m, _ := host.New(); return m }, 1, i.jit.queue),
		module: newModule(i),
		layout: newLayout(),
	}
	r.profiles.entries = make([]atomic.Pointer[transform.Profile], len(i.functions))
	r.suspends = make([]uint64, len(i.functions))
	for addr, obj := range r.module.Objects {
		if obj.Function != nil {
			r.suspends[addr] = obj.Suspends
		}
	}
	r.refs.Store(1)
	return r
}

// retain adds one reference to r, for a Pool sharing it with another
// interpreter, and returns r.
func (r *shared) retain() *shared {
	r.refs.Add(1)
	return r
}

// release drops one reference to r, closing its queue — freeing every code
// it finished but no engine ever drained — and its cache once none remain.
// An engine's calls into its shared runtime are synchronous, so no native
// code is ever suspended when the last reference releases.
func (r *shared) release() error {
	if r.refs.Add(-1) > 0 {
		return nil
	}
	var err error
	for _, job := range r.queue.Close() {
		if job.Code != nil {
			err = errors.Join(err, job.Code.Free())
		}
	}
	return errors.Join(err, r.cache.Close())
}

// completes runs fn and reports whether it completed: a panic in fn is
// recovered and reported as false.
func completes(fn func()) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	fn()
	return true
}

// view reports whether v is a host view: its operations run a Registry's
// conversions, host code a declined attempt would run a second time.
func view(v types.Value) bool {
	switch v.(type) {
	case *HostStruct, *HostArray, *HostMap:
		return true
	default:
		return false
	}
}

// slots is fn's parameter and local count, without Declared's allocation.
func slots(fn *types.Function) int {
	if fn.Typ == nil {
		return len(fn.Locals)
	}
	return len(fn.Typ.Params) + len(fn.Locals)
}

// fromWord converts a native word to the interpreter's Boxed representation.
// Wide i64 values use the normal heap-promotion path.
func fromWord(i *Interpreter, kind types.Kind, word uint64) types.Boxed {
	if kind == types.KindI64 {
		return i.boxI64(int64(word))
	}
	return types.BoxWord(kind, word)
}

// toWord converts v, a value a handler pushed, to the native word of kind,
// consuming a heap-boxed i64's reference; fromWord is its inverse. The word of
// a ref is v itself, whatever kind v holds.
func toWord(i *Interpreter, kind types.Kind, v types.Boxed) uint64 {
	switch kind {
	case types.KindI64:
		return uint64(i.unboxI64(&v))
	case types.KindRef:
		return uint64(v)
	default:
		return v.Word()
	}
}

// raws reports that native code can read each of values as the word of its
// kind: a callee need not return the kinds it declares.
func raws(i *Interpreter, kinds []types.Kind, values []types.Boxed) bool {
	for j, kind := range kinds {
		v := values[j]
		if _, ok := i.raw(v, kind); !ok && kind != types.KindRef && v.Kind().Repr() != kind.Repr() {
			return false
		}
	}
	return true
}

// target resolves exit's callee, the value ref, to the address of the
// function it runs, a host function's being its own ref. A generic call, which
// names none, is served only for a function, closure, or host function that
// takes the call's arguments and returns the kinds it reads back; any other
// callee ok reports false and the caller deoptimizes to run its own CALL.
func target(i *Interpreter, exit *jit.Exit, ref int) (addr int, ok bool) {
	if exit.Callee != 0 {
		return exit.Callee, true
	}
	if ref <= 0 || ref >= i.heap.Len() {
		return 0, false
	}
	v := i.heap.At(ref)
	typ := signature(v)
	if typ == nil {
		return 0, false
	}
	addr = ref
	if fn, ok := v.(*types.Closure); ok {
		addr = int(fn.Fn)
	}
	if len(typ.Params) != exit.Args || len(typ.Returns) != len(exit.Returns) {
		return 0, false
	}
	for j, t := range typ.Returns {
		if t.Kind() != exit.Returns[j] {
			return 0, false
		}
	}
	return addr, true
}

// jitEnabled reports whether opt selects the JIT: WithThreshold(n) with n >=
// 0, on a host with a JIT backend, with a tick above 1: a tick of 1 is stack
// execution, every instruction boundary observable, which native code does
// not expose.
func jitEnabled(opt option) bool {
	return opt.threshold >= 0 && hasJIT && opt.tick > 1
}

// base is the address of s's backing array. The heap's is an interface word
// pair per address, read-only to native code except for the non-pointer
// element and field words a guarded exec op writes in place.
func base[T any](s []T) uintptr {
	return uintptr(unsafe.Pointer(unsafe.SliceData(s)))
}

// newModule builds the program data compile.Unit reads: the interpreter's
// own loaded constants and their real heap addresses, never the live heap,
// which runs on while a compile reads this. The register compiler and the JIT
// each build one, once.
func newModule(i *Interpreter) transform.Module {
	objects := transform.Objects{}
	for _, c := range i.constants {
		if c.Kind() != types.KindRef {
			continue
		}
		objects[c.Ref()] = transform.NewObject(i.heap.At(c.Ref()))
	}
	module := transform.Module{
		Constants:     i.constants,
		Globals:       i.snap.Globals,
		Objects:       objects,
		Types:         i.snap.Types,
		Tags:          i.tags,
		Continuations: true,
	}
	transform.MarkSuspends(module)
	return module
}

// newLayout is the layout of a continuation that native code reads, which only
// the interpreter can take.
func newLayout() jit.ContinuationLayout {
	return jit.ContinuationLayout{
		Itab:      jit.Itab((*Continuation)(nil)),
		Fn:        unsafe.Offsetof(Continuation{}.Fn),
		Held:      unsafe.Offsetof(Continuation{}.held),
		Cursor:    unsafe.Offsetof(Continuation{}.cursor),
		State:     unsafe.Offsetof(Continuation{}.state),
		Family:    unsafe.Offsetof(cursor{}.family),
		Iterator:  unsafe.Offsetof(cursor{}.m),
		Container: unsafe.Offsetof(cursor{}.addr),
		Pos:       unsafe.Offsetof(cursor{}.pos),
		Mark:      unsafe.Offsetof(Continuation{}.mark),
		Frames:    unsafe.Offsetof(Continuation{}.frames),
		Stack:     unsafe.Offsetof(Continuation{}.stack),
		Prompts:   unsafe.Offsetof(Continuation{}.prompts),
		Frame: jit.FrameLayout{
			Size:    unsafe.Sizeof(frame{}),
			Ref:     unsafe.Offsetof(frame{}.ref),
			Release: unsafe.Offsetof(frame{}.release),
			IP:      unsafe.Offsetof(frame{}.ip),
			BP:      unsafe.Offsetof(frame{}.bp),
			Mark:    unsafe.Offsetof(frame{}.mark),
		},
		Prompt: jit.PromptLayout{
			Size:   unsafe.Sizeof(prompt{}),
			FP:     unsafe.Offsetof(prompt{}.fp),
			SP:     unsafe.Offsetof(prompt{}.sp),
			Cont:   unsafe.Offsetof(prompt{}.cont),
			Clause: unsafe.Offsetof(prompt{}.clause),
			Site:   unsafe.Offsetof(clause{}.site),
		},
		Fresh:     uint8(fresh),
		Suspended: uint8(suspended),
		Running:   uint8(running),
		Consumed:  uint8(consumed),
		Map:       uint8(walkMap),
		Array:     uint8(walkArray),
	}
}

func metric(i *Interpreter, name string, value float64, labels ...prof.Label) {
	if i.profiler == nil {
		return
	}
	i.samples.AddMetric(name, value, labels...)
}
