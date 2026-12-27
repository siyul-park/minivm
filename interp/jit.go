package interp

import (
	"errors"
	"slices"
	"sync"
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
// materializes its frames, under policy's decisions.
type engine struct {
	// policy decides what compiles and owns the shared runtime; the engine reaches
	// its state only through its methods.
	policy policy

	// ctx is built by the first entry: its native stack is the largest
	// allocation a JIT makes, and most programs never enter native code.
	ctx *jit.Context
	// reader is the engine's registration with its shared cache.
	reader *jit.Reader
	// quota is the work units a safepoint adds to Context.Budget: the tick
	// of an interpreter with fuel or a hook, else budget.
	quota int64
	// unfused caches threaded code for materialized frames, by address.
	unfused [][]func(*Interpreter)
	// depth is how many native activations are suspended under a call the
	// interpreter runs for them (reenter): the next entry starts its records
	// above them.
	depth uint64
	// spans are the native activations reenter suspends, outermost
	// first: frame slots their materialization would fill hold stale state
	// until then, which stale reads from the activations instead.
	spans []span
	// resumes caches the stand-in code of the RESUMEs the interpreter
	// serves (jit.ExitResume), by function, offset, and delivered tags.
	resumes map[resumption]*served
	// bits is the bit (transform.Deliverable) of each tag, by index, that
	// native code delivers, zero for any other: what a prompt Go pushes
	// (engine.start) takes and delivers.
	bits []uint64
	// rooms is, by the returns of the host root's synthetic frame up to
	// breadth+1, the bits of the tags whose params and handle fit them: what
	// a prompt Go pushes at the host root delivers.
	rooms   []uint64
	freeErr error
	// tcache is the default structs and arrays built ahead for native code; it is built
	// with ctx, which first reads it.
	tcache tcache
	// compile is captured once so deoptimization does not add a static
	// dependency from generated threaded handlers back to their compiler.
	// Calling i.compile here directly creates the threaded/fusions
	// initialization cycle.
	compile func(fn *types.Function, exact bool) ([]func(*Interpreter), []uint8)
}

// span is one reenter's suspended native activations: levels from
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
type served struct {
	code    []func(*Interpreter)
	syn, cl *clause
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

	// lost holds each OSR header, by key, whose compile failed for good, and
	// failed each function's, by address: the interpreter that drains a job
	// is not the only one that waits for it. A call reads failed, so it is no
	// map.
	lost   sync.Map
	failed []atomic.Bool

	// calls is the pool-wide CALL count per address, added to by every
	// native sharing r while the address has no published code: a pooled
	// workload's calls compile after about threshold total calls, not
	// threshold calls to any one interpreter.
	calls []atomic.Int64

	// totals is the pool-wide entry count per OSR/entry header, added to by
	// every native sharing r while the site is unsubmitted; built lazily
	// under mu.
	mu     sync.Mutex
	totals map[key]*atomic.Int64

	refs atomic.Int64
}

// nativeStack is the native stack size per interpreter.
const nativeStack = 1 << 20

// budget is the work units between safepoints of an unmetered interpreter.
const budget = 1 << 16

// The ledger prices of a served exit (jit.Ledger.Charge), in jit.Scale units
// of work; docs/jit-internals.md (Prices) derives them.
const (
	priceBridge   int64 = jit.Scale * 24 / 10
	priceRelease  int64 = jit.Scale * 3 / 4
	priceCall     int64 = jit.Scale * 7 / 2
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
// threaded handler in Go and resumes native code; otherwise the exit
// deoptimizes and threaded code runs the op once. It denies:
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

// callouts serve the bridges of allocating operations and of type tests and
// casts without a scratch frame, operand retains, or a handler run.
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
		v, err := arrayNewDefault(i, i.types[index(code)].(*types.ArrayType), args[0].I32())
		if err != nil {
			panic(err)
		}
		return i.box(v)
	}},
	instr.STRUCT_NEW_DEFAULT: {priceCallout, func(i *Interpreter, code []byte, _ [3]types.Boxed) types.Boxed {
		return i.box(structNewDefault(i, i.types[index(code)].(*types.StructType)))
	}},
	instr.MAP_NEW_DEFAULT: {priceCallout, func(i *Interpreter, code []byte, args [3]types.Boxed) types.Boxed {
		v, err := mapNewDefault(i, i.types[index(code)].(*types.MapType), args[0].I32())
		if err != nil {
			panic(err)
		}
		return i.box(v)
	}},
	instr.ARRAY_SLICE: {priceCallout, func(i *Interpreter, _ []byte, args [3]types.Boxed) types.Boxed {
		if hosted(i.heap.At(args[0].Ref())) {
			panic(ErrTypeMismatch)
		}
		return i.box(i.slice(args[0], int(args[1].I32()), int(args[2].I32())))
	}},
	instr.REF_TEST: {priceCast, testCallout},
	instr.REF_CAST: {priceCast, castCallout},
}

// hasJIT reports whether the host architecture has a JIT backend.
var _, hasJIT = host.New()

// newEngine builds i's JIT: live at once for a fixed threshold, dormant for the
// automatic one.
func newEngine(i *Interpreter, threshold int) *engine {

	quota := int64(budget)
	if i.gas >= 0 || i.hook != nil {
		quota = int64(i.tick)
	}
	e := &engine{policy: newPolicy(threshold), quota: quota, compile: i.compile}
	if threshold != 0 {
		e.wake(i)
	}
	return e
}

// wake builds the engine's live state, once, and reports whether it is live. A
// program the policy leaves dormant for good stays without a JIT.
func (e *engine) wake(i *Interpreter) bool {
	if e.policy.live() {
		return true
	}
	if !e.policy.wake(i) {
		return false
	}
	e.reader = e.policy.shared.cache.Attach()
	e.unfused = make([][]func(*Interpreter), len(i.code))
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

	e.policy.observe(i, 0, i.module, e.enter)
	for addr, obj := range e.policy.shared.module.Objects {
		if obj.Function != nil {
			e.policy.observe(i, addr, obj.Function, e.enter)
		}
	}
	return true
}

// close releases the engine's reference to its shared runtime.
func (e *engine) close() error {
	if !e.policy.live() {
		return nil
	}
	e.reader.Detach()
	return errors.Join(e.freeErr, e.policy.release())
}

// join moves the engine onto r, a Pool's runtime, releasing its own; it has never
// entered native code.
func (e *engine) join(r *shared) error {
	e.reader.Detach()
	own := e.policy.join(r)
	e.reader = e.policy.shared.cache.Attach()
	return own.release()
}

// call is the CALL handler's hook for a *types.Function target at addr,
// generated into pushFrame's function-target path. It reports whether it ran
// the call to completion, in which case the caller must not push a frame.
// release and advance mirror the call site's own releaseTarget and ip
// advance, since native completion must apply them exactly as pushFrame
// would.
//
//gcassert:inline
func (e *engine) call(i *Interpreter, addr int, fn *types.Function, release bool, advance int) bool {

	if addr >= len(e.policy.gates) || e.policy.gates[addr] {
		return false
	}
	return e.attempt(i, addr, fn, release, advance)
}

// attempt is call's slow path; call stays small enough to inline into the
// threaded CALL handlers. Only a direct call reaches it, which carries no
// upvals: a function with captures runs natively only through its closure.
func (e *engine) attempt(i *Interpreter, addr int, fn *types.Function, release bool, advance int) bool {
	code := e.policy.admit(i, addr, fn, release, e.depth >= uint64(len(e.ctx.Records)))
	if code == nil {
		return false
	}

	bp := i.sp - len(fn.Typ.Params)
	if release {
		bp--
	}
	for index, k := range code.Arguments {
		if k == types.KindI64 && i.stack[bp+index].Kind() == types.KindRef {
			return false
		}
	}
	_, invalidate, fault := e.run(i, addr, fn, code, bp, release, advance, prompt{})
	if fault != nil {
		panic(fault)
	}
	if invalidate {
		e.policy.invalidate(i, code)
	}
	return true
}

// start is Interpreter.start's hook for c, a fresh body of a plain function
// whose handle cont stands above its params at base, resumed under cl by a
// RESUME of width or, with cl nil, by the host root. It runs the body in its
// native code under the prompt Interpreter.start would push and a native one
// over the same handle, and reports whether it did; it declines, before
// anything changes, a body with captures or no code, one that borrows a
// param (a native suspension owns every value it captures), one that may
// suspend a tag the native prompt does not deliver (the suspension would
// cross the Go entry, which only threaded code does), an i64 param that is a
// heap cell, and no frame or prompt to spare.
func (e *engine) start(i *Interpreter, c *Continuation, cl *clause, cont, base, width int) bool {
	addr := c.held
	if e.crosses(i, addr, cl) {
		return false
	}
	// The host root reaches no other drain: a body only Resume runs would
	// never publish its code.
	e.policy.drain(i)
	if addr >= len(e.policy.gates) || e.policy.gates[addr] || i.fp == len(i.frames) || e.depth+1 >= uint64(len(e.ctx.Records)) {
		return false
	}
	code, fn := e.policy.shared.cache.Code(addr), i.function(addr)
	if code == nil || len(fn.Captures) > 0 || slices.Contains(code.Borrows, true) {
		return false
	}
	for index, k := range code.Arguments {
		if k == types.KindI64 && i.stack[base+index].Kind() == types.KindRef {
			return false
		}
	}
	p := prompt{fp: i.fp, sp: base, cont: cont, clause: cl}
	i.prompts = append(i.prompts, p)
	c.state, c.held = running, 0
	_, invalidate, fault := e.run(i, addr, fn, code, base, true, width, p)
	if fault != nil {
		panic(fault)
	}
	if invalidate {
		e.policy.invalidate(i, code)
	}
	return true
}

// restore is Interpreter.restore's hook for c, a suspended guest body whose
// handle cont stands above the values a resumption delivers at base, resumed
// under cl by a RESUME of width or, with cl nil, by the host root. It enters
// the restore stub of the image's root function (Machine.Restore) under the
// prompt Interpreter.restore would push and a native one over the same
// handle, which rewinds the image as a native RESUME of that function does,
// and reports whether it did. Before anything changes it declines what only
// the Go entry checks: an image without frames, a body that may suspend a
// tag the native prompt does not deliver, a gated root function or one with
// no restore stub published, and no interpreter frames for the image or
// record for its root; the stub declines the rest before any write a reader
// sees.
func (e *engine) restore(i *Interpreter, c *Continuation, cl *clause, cont, base, width int) bool {
	count := len(c.frames)
	if count == 0 || c.frames[0].mark == 0 || e.crosses(i, c.frames[0].addr, cl) {
		return false
	}
	e.policy.drain(i)
	addr := c.frames[0].addr
	if i.fp+count > len(i.frames) || e.depth+1 >= uint64(len(e.ctx.Records)) || addr >= len(e.policy.gates) || e.policy.gates[addr] {
		return false
	}
	code := e.policy.shared.cache.Writer(c.frames[0].mark)
	if code == nil || code.Restore() == 0 || code.Address != addr {
		return false
	}
	p := prompt{fp: i.fp, sp: base, cont: cont, clause: cl}
	i.prompts = append(i.prompts, p)
	ran, invalidate, fault := e.run(i, addr, i.function(addr), code, base, true, width, p)
	if !ran {
		i.prompts = i.prompts[:len(i.prompts)-1]
		return false
	}
	if fault != nil {
		panic(fault)
	}
	if invalidate {
		e.policy.invalidate(i, code)
	}
	return true
}

// run executes one native call whose frame starts at bp and reports whether
// it ran, whether it should invalidate, and the fault settle reports. A
// continuation body runs under body, the threaded prompt its resumer pushed,
// and a native prompt over body's handle that delivers the tags of body's
// clause (engine.tags) and takes them alone, or, at the host root, every
// tag: a return ends the continuation as Interpreter.leave does, and a
// suspension to it, which leaves the tag's params and the handle, the one the
// native prompt holds then, at bp, pops both prompts and delivers as
// Interpreter.suspend does. A suspended body enters through code's restore stub, under the values its
// tag's returns deliver at bp; an image the stub declines leaves everything
// as it was and does not run. A CALL's body has no cont.
func (e *engine) run(i *Interpreter, addr int, fn *types.Function, code *jit.Code, bp int, release bool, advance int, body prompt) (bool, bool, any) {
	returns := len(fn.Typ.Returns)
	h := e.policy.header(code)

	e.load(i, bp, 0)
	ctx := e.ctx
	entry := code.Entry()
	params := i.stack[bp:]
	var native *jit.Prompt
	if body.cont != 0 {
		tags := e.tags(i.fr, body.clause)
		takes := tags
		if body.clause == nil {
			takes = ^uint64(0)
		}
		native = ctx.Push(uint64(types.BoxRef(body.cont)), tags, takes)
		if c := i.heap.At(body.cont).(*Continuation); c.state == suspended {
			ctx.Rewind, entry, params = uint64(len(c.label(i.tags).Type.Returns))+1, code.Restore(), c.stack
		}
	}
	mark := ctx.Budget

	// Threaded code pushed every argument owned, but a return above depth 1
	// releases no borrowed parameter: Go releases each once it returns. A
	// suspended body's parameters are its image's, which the stub copies in.
	var buf [4]types.Boxed
	owned := buf[:0]
	if e.depth > 0 {
		for p, b := range code.Borrows {
			if b {
				owned = append(owned, params[p])
			}
		}
	}

	// The caller's ip moves past its CALL before native code runs, so the
	// frames a served call records see the return address threaded code would.
	i.fr.ip += advance
	start := i.fp
	exited := jit.Enter(entry, ctx)
	if ctx.Rewind != 0 {
		ctx.Rewind = 0
		ctx.Truncate(int(e.depth))
		i.fr.ip -= advance
		return false, false, nil
	}
	metric(i, metricEntries, 1)
	ok, invalidate, fault := e.settle(i, code, h, exited, mark, start,
		func(exit *jit.Exit) { e.materialize(i, exit, start, addr, release) },
	)
	if e.depth == 0 && e.tcache.dirty {
		e.tcache.flush(i)
	}
	if !ok {
		return true, invalidate, fault
	}
	// Native execution finished; any fault during return cleanup belongs to CALL.
	i.fr.ip -= advance
	if native != nil {
		ctx.Truncate(int(e.depth))
		if c := i.heap.At(types.Boxed(native.Cont).Ref()).(*Continuation); c.state == suspended {
			// The suspension moved the borrowed parameters into the new
			// image, which owns them now.
			i.prompts = i.prompts[:len(i.prompts)-1]
			tag := c.label(i.tags)
			i.sp = bp + len(tag.Type.Params) + 1
			i.fr.ip += advance
			i.deliver(body.clause, tag)
			return true, false, nil
		}
	}
	for _, v := range owned {
		i.heap.Release(v)
	}
	if native != nil {
		// A body's callee reference is its frame's and its handle the
		// prompt's, and its return released the frame, so neither stays on
		// the stack for a box the heap refuses to release again; a CALL's
		// callee stays there until the box succeeds.
		if release {
			i.heap.Dec(addr)
		}
		if len(code.Registers) > 0 {
			clear(i.stack[bp:i.sp])
		}
	}
	boxRegisters(i, ctx, code, bp)
	if release && native == nil {
		i.heap.Dec(addr)
	}
	i.sp = bp + returns
	i.fr.ip += advance
	if native != nil {
		i.finish()
	}
	return true, false, nil
}

// crosses reports whether a body of the function at addr may suspend a tag
// the native prompt of cl does not deliver (tags), or addr names no
// function of the module: the suspension would cross the Go entry, which
// only threaded code does. It reads one word, so a start or restore it
// declines drains nothing.
func (e *engine) crosses(i *Interpreter, addr int, cl *clause) bool {
	suspends := e.policy.shared.suspends
	return addr <= 0 || addr >= len(suspends) || suspends[addr]&^e.tags(i.fr, cl) != 0
}

// enter runs the current frame as h's cached OSR activation. Loop-free
// module code reaches no safepoint, so an entry header with no loops declines a
// cancelled Run, leaving threaded code to report it; an entry header whose
// module has loops reaches one at each header, so settle already reports
// cancellation there. Native code reads a word per capture without a
// bounds check, so a frame without its captures declines too.
func (e *engine) enter(i *Interpreter, h *header) bool {
	if (h.entry && len(h.loops) == 0 && cancelled(i)) || len(i.fr.upvals) < len(h.fn.Captures) || e.depth >= uint64(len(e.ctx.Records)) {
		return false
	}
	// Every entry drains, as a Go-entered CALL's admit does: a callee or body
	// reached only from this native code would otherwise publish only at a
	// safepoint or this header's cadence, which counts entries, not time.
	e.policy.drain(i)
	if h.onCadence() && e.depth == 0 {
		e.quiesce()
	}
	c := e.policy.refresh(h)
	if c == nil {
		return false
	}

	e.load(i, i.fr.bp, 1)
	ctx := e.ctx
	ctx.Upvals = base(i.fr.upvals)
	mark := ctx.Budget

	metric(i, metricEntries, 1)

	start := i.fp - 1
	f := i.fr
	native := e.body(i, h)
	ok, invalidate, fault := e.settle(i, c, h, jit.Enter(c.Entry(), ctx), mark, start,
		func(exit *jit.Exit) { e.materialize(i, exit, start, f.ref, f.release) },
	)
	if e.depth == 0 && e.tcache.dirty {
		e.tcache.flush(i)
	}
	if ok && native != nil {
		ctx.Truncate(int(e.depth))
	}
	if ok {
		if !e.switched(i, f, native) {
			e.finish(i, h, c)
		}
	}
	if invalidate {
		e.policy.invalidateHeader(i, h, c)
	}
	if fault != nil {
		panic(fault)
	}
	// Native code that left at h's own instruction would enter again and
	// leave again: the instruction runs threaded once.
	return ok || i.fr != f || f.addr != h.address || f.ip != h.ip || cancelled(i)
}

// body pushes the native prompt of the running frame's own body, entered at
// a loop header, when the frame is one's root and may suspend a tag that
// native code ends at that prompt. Any other leaves native code, as without
// the prompt.
func (e *engine) body(i *Interpreter, h *header) *jit.Prompt {
	n, f := len(i.prompts)-1, i.fr
	if n < 0 || i.prompts[n].fp != i.fp-1 || i.prompts[n].cont == 0 || !f.release || f.ref != h.address || h.address <= 0 {
		return nil
	}
	p, suspends := i.prompts[n], e.policy.shared.suspends
	tags := e.tags(&i.frames[i.fp-2], p.clause)
	if h.address >= len(suspends) || suspends[h.address]&tags == 0 {
		return nil
	}
	takes := tags
	if p.clause == nil {
		takes = ^uint64(0)
	}
	return e.ctx.Push(uint64(types.BoxRef(p.cont)), tags, takes)
}

// tags returns the tags the native prompt of a body resumer resumed under cl
// delivers: a RESUME's clause, those of its clauses native code delivers,
// and no other it takes; the host root, which takes every tag, those whose
// params and handle fit the results resumer holds, the room of the synthetic
// frame that resumes, so threaded code raises any other.
func (e *engine) tags(resumer *frame, cl *clause) uint64 {
	var tags uint64
	if cl != nil {
		for _, t := range cl.tags {
			tags |= e.bits[t]
		}
		return tags
	}
	return e.rooms[min(resumer.returns, len(e.rooms)-1)]
}

// switched reports whether the body f ran, entered at a loop header under
// native, suspended to it, and if so delivers as Interpreter.suspend does.
func (e *engine) switched(i *Interpreter, f *frame, native *jit.Prompt) bool {
	if native == nil {
		return false
	}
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
		call := e.site(k)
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

	// Materialization must not fail: threaded code would already have paid for
	// these values, so their boxes may pass the heap limit. The next allocation
	// that needs a new entry trips it.
	limit := i.heap.Limit()
	i.heap.SetLimit(0)
	defer func() { i.heap.SetLimit(limit) }()
	for j := range maps {
		e.frame(i, start+j, floor+j, maps[j], refs[j], owns[j])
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
}

// suspended reports the frame a suspended native activation leaves stale in
// frame slot, read from its call site, or the frame a served RESUME's
// stand-in in slot runs at that RESUME's offset, and whether slot is such a
// frame.
func (e *engine) suspended(i *Interpreter, slot int) (types.Frame, bool) {
	for _, s := range e.spans {
		if slot >= s.start && slot < s.at {
			m := e.site(s.depth + slot - s.start).Frame
			return types.Frame{Func: m.Address, IP: m.IP}, true
		}
		if slot == s.at && s.resume != nil {
			return types.Frame{Func: i.frames[slot].addr, IP: s.ip + i.frames[slot].ip}, true
		}
	}
	return types.Frame{}, false
}

// site returns the exit of the call suspended native activation k makes.
func (e *engine) site(k int) *jit.Exit {
	pc := e.ctx.Records[k+1].PC
	code := e.reader.Find(pc)
	id, ok := code.Site(pc)
	if !ok {
		panic("interp: native return address with no call site")
	}
	return &code.Exits[id]
}

// frame materializes activation k from m as frame at, entered through ref.
// release reports whether k owns ref: the run's first activation follows the
// entering call site, and every other one follows the call site's own Owned
// decision in the caller's compiled code.
func (e *engine) frame(i *Interpreter, at, k int, m jit.Frame, ref int, release bool) {
	ctx := e.ctx
	if m.Address != entered(i, ref) {
		// A tail call inside native code moved to another function of its
		// translation: threaded released ref there and the frame runs addr through
		// no reference of its own.
		if release {
			i.heap.Dec(ref)
		}
		ref, release = m.Address, false
	}
	f := &i.frames[at]
	f.addr = m.Address
	f.code = e.unfusedCode(i, m.Address)
	f.ref = ref
	f.release = release
	f.bp = e.frameBase(i, k)
	f.returns = m.Returns
	f.ip = m.IP
	f.upvals = i.upvals(ref, m.Address)

	sp := f.bp + slots(i.function(m.Address))
	if sp+len(m.Stack) > len(i.stack) {
		panic(ErrStackOverflow)
	}
	// The operation boxes its values again when it runs.
	for _, n := range m.Boxes {
		i.heap.Release(i.stack[f.bp+n])
	}
	for j, o := range m.Stack {
		boxed := fromWord(i, o.Value.Kind, ctx.Read(k, o.Value))

		if !o.Owned && o.Value.Kind == types.KindRef {
			i.heap.Retain(boxed)
		}
		i.stack[sp+j] = boxed
	}
	sp += len(m.Stack)

	e.writeback(i, k, f.bp, m.Locals)

	if k == ctx.Level()-1 {
		i.sp = sp
	}
}

// entered is the function a call through ref runs: ref itself, or the
// function of the closure it names.
func entered(i *Interpreter, ref int) int {
	if ref > 0 && ref < i.heap.Len() {
		if cl, ok := i.heap.At(ref).(*types.Closure); ok {
			return int(cl.Fn)
		}
	}
	return ref
}

// quiesce marks a quiescent point, where the engine runs no native activation and
// holds no code it read before, then frees what every reader has passed.
func (e *engine) quiesce() {
	if !e.policy.live() {
		return
	}
	e.reader.Quiesce()
	e.freeErr = errors.Join(e.freeErr, e.policy.shared.cache.Reclaim())
}

// settle serves the exits of code's activation, entered at OSR header h or,
// with h nil, by a call, and entered or resumed with exited true, through
// safepoints, releases, bridges, and calls; false means it returned. mark is
// Context.Budget at entry, and the entered activation materializes as frame
// start. ok reports that the activation returned;
// invalidate reports whether the code is invalidated; fault is a panic a
// call raised past its native caller, which the caller re-raises once native
// code has returned.
//
// Each exit costs the code by its class (jit.Class): a trap nothing; a deopt
// its refutation (judge); a fallback its price; a runtime exit its price,
// charged to its ledger before it is served. Either price invalidates the code
// once its work no longer pays.
func (e *engine) settle(i *Interpreter, code *jit.Code, h *header, exited bool, mark int64, start int, deopt func(*jit.Exit)) (ok, invalidate bool, fault any) {
	ctx := e.ctx
	ledger := e.policy.ledger(code, h)
	for {
		ledger.Spend(mark - ctx.Budget)
		mark = ctx.Budget
		e.release(i)
		if !exited {
			return true, false, nil
		}

		entered := code
		if ctx.Level() != int(e.depth)+1 {
			entered = e.reader.Find(ctx.PC())
		}
		exit := &entered.Exits[ctx.Exit()]
		if i.profiler != nil {
			metric(i, metricExits, 1, prof.Label{Key: "kind", Value: exit.Kind.String()})
		}
		switch exit.Kind {
		case jit.ExitSafepoint:
			if cancelled(i) {

				deopt(exit)
				return false, false, nil
			}
			// A back edge heavier than the quota owes a tick per quota it
			// spent.
			ticks := 1
			for ctx.Budget += e.quota; ctx.Budget <= 0; ctx.Budget += e.quota {
				ticks++
			}
			if i.metered() {
				spent := i.hook != nil
				for t := 0; t < ticks && !spent; t++ {
					spent = !i.burn()
				}
				if spent {

					deopt(exit)
					e.rethread(i, start)
					i.due, i.parked, i.fr.ip = true, i.fr.ip, park
					return false, false, nil
				}
				i.sample(exit.Frame.Address, exit.Frame.IP)
			}
			e.sync(i)
			mark = ctx.Budget
			e.policy.drain(i)
			exited = jit.Resume(ctx)
		case jit.ExitSuspend:
			ledger.Charge(priceCallout)
			e.prepare(i, exit)
			e.sync(i)
			exited = jit.Resume(ctx)
		case jit.ExitRelease:

			ledger.Charge(priceRelease)
			i.heap.Dec(types.Boxed(ctx.Results[0]).Ref())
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
					return false, true, nil
				}
				var served bool
				var refuted []types.Boxed
				var next int
				switch {
				case walks:
					if fault := e.next(i, exit); fault != nil {
						deopt(exit)
						return false, false, fault
					}
					served = true
				case c.serve != nil:
					served = completes(func() { e.callout(i, exit, c.serve) })
				case exit.Kind == jit.ExitBridge:
					refuted, next, served = e.bridge(i, exit)
					// A native struct.new takes its object from the bin its
					// miss fills.
					if served && exit.Code == instr.STRUCT_NEW {
						e.tcache.fill(i, index(i.function(exit.Frame.Address).Code[exit.Frame.IP:]), 0)
					}
				default:
					// Boxed in place, as threaded boxI64 does; heap
					// exhaustion declines.
					served = completes(func() { ctx.Results[0] = uint64(i.boxI64(int64(ctx.Results[0]))) })
				}
				if refuted != nil {
					deopt(exit)
					e.skip(i, exit, next, refuted)
					return false, e.policy.account(i, exit, jit.ClassDeopt, entered, code, h), nil
				}
				if served {
					e.sync(i)
					exited = jit.Resume(ctx)
					continue
				}
				class = jit.ClassTrap
			}
			deopt(exit)
			return false, e.policy.account(i, exit, class, entered, code, h), nil
		case jit.ExitCall, jit.ExitResume:
			ref := e.callee(ctx.Level()-1, exit)
			if i.hook != nil {

				deopt(exit)
				e.replay(i, exit, ref)
				e.rethread(i, start)
				return false, false, nil
			}
			free, ok := e.admits(i, exit, ref)
			if !ok {
				deopt(exit)
				e.replay(i, exit, ref)
				return false, e.policy.account(i, exit, jit.ClassFallback, entered, code, h), nil
			}
			if !free && !ledger.Charge(priceCall) {
				deopt(exit)
				e.replay(i, exit, ref)
				return false, true, nil
			}
			if fault, ok := e.reenter(i, exit, ref, start, deopt); !ok {
				return false, false, fault
			}
			e.sync(i)
			mark = ctx.Budget
			exited = jit.Resume(ctx)
		default:
			deopt(exit)
			return false, e.policy.account(i, exit, exit.Class, entered, code, h), nil
		}
	}
}

// rethread points every frame materialized from start at its observed
// threaded code where its ip has a handler, so its loop headers enter native
// code again.
func (e *engine) rethread(i *Interpreter, start int) {
	for at := start; at < i.fp; at++ {
		f := &i.frames[at]
		if code := i.code[f.addr]; f.ip < len(code) && code[f.ip] != nil {
			f.code = code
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
		e.tcache = newTcache(len(i.types))
		ctx.Budget = e.quota
		ctx.Bins = base(e.tcache.table)
		e.ctx = ctx
	}
	ctx := e.ctx
	e.sync(i)
	ctx.Globals = base(i.globals)
	ctx.Natives = uintptr(e.policy.shared.cache.Natives())
	ctx.Resumes = uintptr(e.policy.shared.cache.Resumes())
	ctx.Top = end(i.stack)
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
		if v := fromWord(i, o.Value.Kind, e.ctx.Read(k, o.Value)); v.Kind() == types.KindRef && hosted(i.heap.At(v.Ref())) {
			return jit.ClassFallback
		}
	}
	return jit.ClassRuntime
}

// bridge runs exit's threaded handler once against its boxed operands, which
// classify admitted, and reports whether it completed; false is the op's trap.
// It leaves native registers untouched; asm.Resume restores them.
//
// Native code takes each result as the kind exit declares, which the handler
// does not hold to when the declaration is wrong about a value: bridge then
// hands native code nothing and returns the results and the offset past the op,
// for skip.
//
// A handler that panics traps: threaded code runs the op again after the
// deopt and reports its trap. Before running it, bridge retains every ref
// operand for the handler; on a panic it releases the operand slots, which own
// what they still hold (docs/memory-model.md). A trapped attempt can leave
// changed only heap and count storage growth, stack slots above the frame, and
// i.frames[i.fp]: bridgeable admits no handler that writes heap contents,
// allocates, or retains anything but its operands before its last panic point.
func (e *engine) bridge(i *Interpreter, exit *jit.Exit) (refuted []types.Boxed, next int, ok bool) {
	ctx := e.ctx
	k := ctx.Level() - 1
	m := exit.Frame
	bp := e.frameBase(i, k)
	sp := bp + slots(i.function(m.Address))

	tail := m.Stack[len(m.Stack)-exit.Pops:]
	made := 0
	if !completes(func() {
		for j, o := range tail {
			i.stack[sp+j], made = fromWord(i, o.Value.Kind, ctx.Read(k, o.Value)), j+1
		}
	}) {
		// The heap refused the box of a wide i64: threaded code raises it.
		for j, o := range tail[:made] {
			if o.Value.Kind == types.KindI64 {
				i.heap.Release(i.stack[sp+j])
			}
		}
		return nil, 0, false
	}
	for j, o := range tail {
		if o.Value.Kind == types.KindRef {
			i.heap.Retain(i.stack[sp+j])
		}
	}

	savedFr, savedSP := i.fr, i.sp
	f := &i.frames[i.fp]
	*f = frame{addr: m.Address, code: e.unfusedCode(i, m.Address), bp: bp, ip: m.IP}
	i.fr = f
	i.sp = sp + len(tail)

	ok = completes(func() { f.code[f.ip](i) })
	if ok {
		results := i.stack[i.sp-len(exit.Results) : i.sp]
		for j, kind := range exit.Results {
			// Native code takes any value as a ref, and an i64 boxed or not.
			if v := results[j]; v.Kind() != kind && kind != types.KindRef && (kind != types.KindI64 || !boxedI64(i, v)) {
				refuted, next = slices.Clone(results), f.ip
				i.fr, i.sp = savedFr, savedSP
				return refuted, next, true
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
	return nil, 0, ok
}

// callout serves exit, a bridge of an operation callouts serve with serve: it
// hands native code serve's result word through Context.Results. A panic
// (heap exhaustion, or the operation's own fault, a cast that misses
// included) happens before anything is published and leaves every operand's
// reference count as it was; threaded code runs the operation again and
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
	v := serve(i, code, args)
	ctx.Results[0] = toWord(i, exit.Results[0], v)
	switch exit.Code {
	case instr.STRUCT_NEW_DEFAULT:
		e.tcache.fill(i, index(code), 0)
	case instr.ARRAY_NEW_DEFAULT:
		e.tcache.fill(i, index(code), int(args[0].I32()))
	}
}

// next serves exit, the slow path of a native walker step, with the step
// threaded RESUME takes (Interpreter.advance): the presence word and the
// element's values reach native code through Context.Results, and the end of
// the walk releases the handle native code passed. A panic (heap exhaustion)
// is fault, which threaded code raises at the RESUME once native code has
// returned, as its own step would.
func (e *engine) next(i *Interpreter, exit *jit.Exit) (fault any) {
	defer func() {
		fault = recover()
	}()
	c, addr := e.walker(i, exit)
	values, more := i.advance(c, addr, i.scratch[:0])
	i.scratch = values[:0]
	e.ctx.Results[0] = toWord(i, types.KindI1, types.BoxI1(more))
	for j, v := range values {
		e.ctx.Results[1+j] = toWord(i, exit.Results[1+j], v)
	}
	return nil
}

// walker returns the built-in walker exit, the slow path of a native walker
// step (ssa.OpNext at a RESUME), steps, and the handle native code passes for
// it; the walker is nil when it cannot step in place (Continuation.steps): that
// deopt refutes the site, and threaded code runs the RESUME.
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
// entered through the function's own reference: its threaded code,
// reference, and return count. A handle with another reference stays with
// its other holders consumed, as Interpreter.suspend leaves it, and the
// prompt owns a new handle the image moves to; without room for one, the
// prompt stops delivering, so the suspension falls back and threaded code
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
	if f.addr != m.Address || f.ref != m.Address {
		*f = frame{addr: m.Address, code: i.code[m.Address], ref: m.Address, returns: m.Returns}
	}
}

// admits reports whether exit's call or RESUME through ref can run while its
// native caller stays suspended (ok): with room to push the callee or the
// handle, for a callee target resolves, or a continuation that takes the
// values exit passes and returns the kinds native code reads back, unless
// threaded code raises at its RESUME anyway. free reports a guest callee or
// body whose native code may still come: its warm-up costs the caller nothing.
func (e *engine) admits(i *Interpreter, exit *jit.Exit, ref int) (free, ok bool) {
	bp := e.frameBase(i, e.ctx.Level()-1)
	if bp+slots(i.function(exit.Frame.Address))+len(exit.Frame.Stack)+exit.Args >= len(i.stack) {
		return false, false
	}
	if exit.Kind == jit.ExitCall {
		addr, ok := target(i, exit, ref)
		if !ok {
			return false, false
		}
		// A host callee never compiles, so it is never pending.
		_, host := i.heap.At(ref).(*HostFunction)
		return !host && e.policy.pending(addr), true
	}
	if ref <= 0 || ref >= i.heap.Len() {
		return false, false
	}
	c, ok := i.heap.At(ref).(*Continuation)
	if !ok || c.state == consumed || c.state == running {
		return false, true
	}
	passes := len(c.Typ.Params)
	switch {
	case exit.Code == instr.RESUME_THROW:
		passes = 1
	case c.state == suspended:
		passes = len(c.label(i.tags).Type.Returns)
	}
	if passes != exit.Args || !slices.Equal(types.Kinds(c.Typ.Returns), exit.Returns) {
		return false, false
	}
	return e.policy.waits(c), true
}

// reenter runs exit's call in the interpreter while its native caller stays
// suspended, and reports whether native code resumes. A frame standing in
// for the caller runs only its CALL; the native activations below it keep
// their frame slots from start, which no handler search or unwinding crosses
// (Interpreter.floor), and native entries meanwhile start their records
// above them (depth). On return the results go where the call's exit map
// reads them and the suspended state comes back. Anything else leaving the
// callee materializes the caller under the callee's live frames: a
// cancellation continues threaded, an escape, a THROW or SUSPEND whose search
// the floor stopped, searches again over the materialized frames, and any
// other panic, the retry's included, is fault.
func (e *engine) reenter(i *Interpreter, exit *jit.Exit, ref, start int, deopt func(*jit.Exit)) (fault any, ok bool) {
	ctx := e.ctx
	k := ctx.Level() - 1
	m := exit.Frame
	at := start + k - int(e.depth)
	bp := e.frameBase(i, k)

	state, edge, mark, depth, floor := ctx.State, ctx.Edge, ctx.Prompt, e.depth, i.floor
	fr, fp, sp, saved := i.fr, i.fp, i.sp, i.frames[at]

	var s *served
	if exit.Kind == jit.ExitResume {
		s = e.stand(i, exit)
		i.frames[at] = frame{addr: m.Address, code: s.code, bp: bp, returns: m.Returns}
	} else {
		code := e.unfusedCode(i, m.Address)
		i.frames[at] = frame{addr: m.Address, code: code[:m.IP], bp: bp, ip: m.IP, returns: m.Returns}
	}
	i.fr, i.fp = &i.frames[at], at+1
	args := bp + slots(i.function(m.Address)) + len(m.Stack)
	i.sp = args
	// A host function reads its caller's locals, whose boxes may pass the
	// heap limit as at a materialization.
	limit := i.heap.Limit()
	i.heap.SetLimit(0)
	e.writeback(i, k, bp, m.Locals)
	i.heap.SetLimit(limit)
	e.replay(i, exit, ref)
	for _, p := range exit.Kept {
		i.heap.Retain(i.stack[args+p])
	}
	e.depth, i.floor = uint64(k+1), at+1
	e.spans = append(e.spans, span{start: start, at: at, depth: int(depth), ip: m.IP, resume: s})
	fault, err := dispatch(i)
	e.spans = e.spans[:len(e.spans)-1]
	e.depth, i.floor = depth, floor

	if err == nil && fault == nil {
		if s != nil {
			selector := len(s.syn.tags)
			if ip := i.frames[at].ip; ip > s.syn.width {
				selector = ip - s.syn.width - 1
			}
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

	for _, p := range exit.Kept {
		i.heap.Release(i.stack[args+p])
	}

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
		boxed := fromWord(i, l.Value.Kind, e.ctx.Read(k, l.Value))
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
	for bit := range 64 {
		if exit.Tags&(1<<bit) != 0 {
			syn.tags = append(syn.tags, bit)
			syn.offsets = append(syn.offsets, len(syn.offsets)+1)
		}
	}
	throw := instr.Opcode(code[m.IP]) == instr.RESUME_THROW
	s := &served{code: []func(*Interpreter){func(i *Interpreter) { i.resume(syn, throw) }}, syn: syn, cl: cl}
	if e.resumes == nil {
		e.resumes = map[resumption]*served{}
	}
	e.resumes[key] = s
	return s
}

// unfusedCode returns addr's threaded code compiled unfused, building and caching
// it the first time a deoptimization at addr needs it.
func (e *engine) unfusedCode(i *Interpreter, addr int) []func(*Interpreter) {
	if code := e.unfused[addr]; code != nil {
		return code
	}
	code, _ := e.compile(i.function(addr), true)
	e.unfused[addr] = code
	return code
}

// frameBase is the stack index where native activation k's frame starts.
func (e *engine) frameBase(i *Interpreter, k int) int {
	return int((e.ctx.Records[k].FB - base(i.stack)) / unsafe.Sizeof(types.Boxed(0)))
}

// replay pushes exit's callee over its arguments at i.fr's CALL, or the
// handle over the values of its RESUME, which the interpreter then runs: it
// retains each lent argument and a borrowed ref, since the instruction
// adopts both. The policy counts a callee (reached).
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
		e.policy.reached(i, ref)
	}
}

// skip finishes exit's bridge in threaded code, once materialize has rebuilt
// its frame: it takes the operands the op consumed off the stack, pushes
// results, which own their refs, and goes on at next, past the op. The op has
// taken effect, so it does not run again.
func (e *engine) skip(i *Interpreter, exit *jit.Exit, next int, results []types.Boxed) {
	i.sp -= exit.Pops
	for _, v := range i.stack[i.sp : i.sp+exit.Pops] {
		i.heap.Release(v)
	}
	i.sp += copy(i.stack[i.sp:], results)
	i.fr.ip = next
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

// finish closes an OSR activation after it returned. Ordinary RETURN results are
// already at the frame base; module completion leaves results past locals and
// advances IP past code so threaded dispatch completes.
func (e *engine) finish(i *Interpreter, h *header, c *jit.Code) {
	f := i.fr
	if h.module {
		f.ip = len(h.fn.Code)
		i.sp = f.bp + slots(h.fn) + c.Results
		return
	}
	boxRegisters(i, e.ctx, c, f.bp)
	i.leave(f, f.bp+len(h.fn.Typ.Returns))
}

// newShared builds a fresh, unshared JIT runtime for i's program: a Cache
// sized to i's code, a single-worker compile Queue of i's limit, and i's
// constant module.
func newShared(i *Interpreter) *shared {
	r := &shared{
		cache:  jit.NewCache(len(i.code)),
		queue:  compile.NewQueue(func() compile.Machine { m, _ := host.New(); return m }, 1, i.queue),
		module: newModule(i),
		layout: newLayout(),
		calls:  make([]atomic.Int64, len(i.code)),
		failed: make([]atomic.Bool, len(i.code)),
	}
	r.profiles.entries = make([]atomic.Pointer[transform.Profile], len(i.code))
	r.suspends = make([]uint64, len(i.code))
	for addr, obj := range r.module.Objects {
		if obj.Function != nil {
			r.suspends[addr] = obj.Suspends
		}
	}
	r.refs.Store(1)
	return r
}

// total returns r's pool-wide entry counter for the OSR/entry header k,
// creating it for the first native that observes k.
func (r *shared) total(k key) *atomic.Int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.totals == nil {
		r.totals = map[key]*atomic.Int64{}
	}
	t := r.totals[k]
	if t == nil {
		t = new(atomic.Int64)
		r.totals[k] = t
	}
	return t
}

// retain adds one reference to r, for a Pool sharing it with another
// native, and returns r.
func (r *shared) retain() *shared {
	r.refs.Add(1)
	return r
}

// release drops one reference to r, closing its queue — freeing every code
// it finished but no native ever drained — and its cache once none remain.
// A native's calls into its shared runtime are synchronous, so no native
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

// hosted reports whether v is a host view: its operations run a Registry's
// conversions, host code a declined attempt would run a second time.
func hosted(v types.Value) bool {
	switch v.(type) {
	case *HostStruct, *HostArray, *HostMap:
		return true
	default:
		return false
	}
}

// dispatch runs the threaded loop for reenter until its stand-in frame's CALL
// completes, reporting a cancellation as err and any panic no handler above
// the floor caught as fault.
func dispatch(i *Interpreter) (fault any, err error) {
	defer func() {
		fault = recover()
	}()
	for caught := true; caught; {
		caught, err = i.dispatch()
	}
	return nil, err
}

// cancelled reports whether i's active Run context is done, without
// blocking; ExitSafepoint is the only point native code polls it.
func cancelled(i *Interpreter) bool {
	if i.done == nil {
		return false
	}
	select {
	case <-i.done:
		return true
	default:
		return false
	}
}

// end is the address one past the last word of the operand stack s.
func end(s []types.Boxed) uintptr {
	return base(s) + uintptr(len(s))*unsafe.Sizeof(types.Boxed(0))
}

// slots is fn's parameter and local count, without Declared's allocation.
func slots(fn *types.Function) int {
	if fn.Typ == nil {
		return len(fn.Locals)
	}
	return len(fn.Typ.Params) + len(fn.Locals)
}

// boxRegisters boxes each register-convention result the Go entry stub staged
// raw in ctx.Results into its slot at bp, as threaded RETURN would: a wide i64
// inline or on the heap.
func boxRegisters(i *Interpreter, ctx *jit.Context, code *jit.Code, bp int) {
	for index, k := range code.Registers {
		i.stack[bp+index] = fromWord(i, k, ctx.Results[index])
	}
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

// boxedI64 reports whether v is the reference of an i64 cell.
func boxedI64(i *Interpreter, v types.Boxed) bool {
	if v.Kind() != types.KindRef {
		return false
	}
	_, ok := i.heap.At(v.Ref()).(types.I64)
	return ok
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
	var typ *types.FunctionType
	switch callee := i.heap.At(ref).(type) {
	case *types.Function:
		addr, typ = ref, callee.Typ
	case *types.Closure:
		addr, typ = int(callee.Fn), callee.Typ
	case *HostFunction:
		addr, typ = ref, callee.Typ
	default:
		return 0, false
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
// 0, on a host with a JIT backend, with a tick above 1: a tick of 1 is exact
// execution, every instruction boundary observable, which native code does
// not expose.
func jitEnabled(opt option) bool {
	return opt.threshold >= 0 && hasJIT && opt.tick > 1
}

// index is the two-byte type index the operation at code[0] carries, read
// as the threader reads it.
func index(code []byte) int {
	return int(*(*uint16)(unsafe.Pointer(&code[1])))
}

// base is the address of s's backing array. The heap's is an interface word
// pair per address, read-only to native code except for the non-pointer
// element and field words a guarded exec op writes in place.
func base[T any](s []T) uintptr {
	return uintptr(unsafe.Pointer(unsafe.SliceData(s)))
}

// newModule builds the program data compile.Unit reads: the interpreter's
// own loaded constants and their real heap addresses, never the live heap
// (L11), so it is built once per program.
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
		Globals:       i.globalTypes,
		Objects:       objects,
		Types:         i.types,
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
			Addr:    unsafe.Offsetof(frame{}.addr),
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
