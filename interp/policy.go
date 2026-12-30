package interp

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"sync/atomic"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/cfg"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/prof"
	"github.com/siyul-park/minivm/types"
)

// nativeEntry is a point native code takes a frame at: the start of a function, or a
// loop header.
type nativeEntry struct {
	fn *function
	// ip is where its code enters, and first and end the first and the last
	// offset of what it runs.
	ip, first, end int
	// loop marks a loop header, and the module's start: its code takes the
	// locals as they are, where a function's own starts them.
	loop bool
	// hidden marks the start of a function whose first instruction is a loop
	// header, which has the slot: its code serves native calls alone.
	hidden bool
	*tally
	// due is the work at which the native entry gets a handler, never while it has one;
	// fails is how often its code did not pay since it last did.
	due   int64
	fails uint8
	// code is what the handler enters, nil until there is some.
	code   *jit.Code
	ledger jit.Ledger
}

// tally is what the interpreters of a Pool share of a native entry: the work done at it,
// in grain to the unit, and whether it cannot be compiled.
type tally struct {
	work   atomic.Int64
	failed atomic.Bool
}

// point names a native entry.
type point struct {
	address, ip int
	loop        bool
}

const (
	// hot is the work, in units, that makes a native entry due under the automatic
	// policy.
	hot = 1 << 15
	// climbs caps the doublings of the wait.
	climbs = 12
)

// plant makes the native entries of u, a function of the program: a function a host
// allocated runs no native code, as its address may name another one later.
func (i *Interpreter) plant(u *function) {
	if u.addr != 0 && u.addr >= i.pinned {
		return
	}
	add := func(ip, first, end int, loop bool) {
		s := &nativeEntry{fn: u, ip: ip, first: first, end: end, loop: loop, due: i.hot, tally: &tally{}}
		if i.pool != nil {
			s.tally = i.pool.tally(point{u.addr, ip, loop})
		}
		u.nativeEntries = append(u.nativeEntries, s)
		if len(u.nativeEntries) > 1 && ip == 0 {
			u.nativeEntries[0].hidden, u.nativeEntries[0].due = true, math.MaxInt64
		}
	}
	add(0, 0, len(u.Code), u.addr == 0)
	var back [][2]int
	instr.ForEach(u.Code, func(ip int, inst instr.Instruction) bool {
		switch inst.Opcode() {
		case instr.BR, instr.BR_IF, instr.BR_TABLE, instr.RESUME, instr.RESUME_THROW:
			for _, target := range instr.Targets(u.Code, ip) {
				if target <= ip {
					back = append(back, [2]int{target, ip})
				}
			}
		}
		return true
	})
	if back == nil {
		return
	}
	// Code takes a frame at the header of a natural loop only, which a jump
	// back need not target. A jump belongs to the first header it passes.
	g, err := cfg.New(u.Code, u.Handlers)
	if err != nil {
		return
	}
	headers := g.Headers()
	slices.Sort(headers)
	spans := make([][2]int, len(headers))
	for k, h := range headers {
		spans[k] = [2]int{h, h}
	}
	for _, b := range back {
		if k, _ := slices.BinarySearch(headers, b[0]); k < len(headers) && headers[k] <= b[1] {
			spans[k] = [2]int{min(spans[k][0], b[0]), max(spans[k][1], b[1])}
		}
	}
	for k, h := range headers {
		if h != 0 || u.addr != 0 {
			add(h, spans[k][0], spans[k][1], true)
		}
	}
}

// suspends reports whether the interpreter stands at a SUSPEND.
func (i *Interpreter) suspends() bool {
	f := i.fr
	return f.fn.Function != nil && f.ip < len(f.fn.Code) && instr.Opcode(f.fn.Code[f.ip]) == instr.SUSPEND
}

// count charges work done at ip to every native entry that contains it, and gives one
// that is due its handler.
func (u *function) count(ip, work int) {
	for _, s := range u.nativeEntries {
		if ip < s.first || ip > s.end {
			continue
		}
		if total := s.work.Add(int64(work)); total >= s.due && !s.failed.Load() {
			s.due = math.MaxInt64
			u.activate(tierNative, s.ip, s.run)
		}
	}
}

// awaits reports whether native code that contains ip may still come: none of
// its native entries had some yet, and one can.
func (u *function) awaits(ip int) bool {
	may := false
	for _, s := range u.nativeEntries {
		if s.first <= ip && ip <= s.end {
			if s.code != nil || s.fails > 0 {
				return false
			}
			may = may || !s.failed.Load()
		}
	}
	return may
}

// run is the handler of native code at s: it runs the frame there, and the tier
// below does when there is no code yet, the code does not take the frame, or it
// left at the instruction it entered by.
func (s *nativeEntry) run(i *Interpreter) {
	fn, ip := s.fn, s.ip
	if !s.load(i) {
		s.wait(max(i.hot/16, 1))
		fn.code[ip](i)
		return
	}
	// Native code takes a stack frame.
	switch i.fr.phase {
	case stacked:
	case waiting:
		i.materialize(i.fp - 1)
		i.fr.clause = 0
	default:
		i.spill(fn.regEntries[ip].stack)
	}
	f := i.fr
	if !i.jit.enter(i, s, s.code) || i.left > 0 && i.fr == f && f.fn == fn && f.ip == ip {
		fn.below(tierNative, ip)(i)
	}
	i.spend(0)
}

// load looks for the native code of s, asking for it when there is none, and
// reports whether there is some.
func (s *nativeEntry) load(i *Interpreter) bool {
	if s.code != nil && !s.code.Invalidated() {
		return true
	}
	if start := s.fn.nativeEntries[0]; start.hidden && s.ip == 0 {
		i.jit.ready(i, start)
	}
	s.code = i.jit.ready(i, s)
	return s.code != nil
}

// account settles an exit that leaves native code, by its class, for s, the
// native entry the run entered at: a trap costs nothing, a fallback its price, and a
// deopt is recorded, to which a profile that moved adds that the code that
// left, entered, is dropped. What did not pay rests.
func (e *engine) account(i *Interpreter, exit *jit.Exit, class jit.Class, entered *jit.Code, s *nativeEntry) {
	switch class {
	case jit.ClassFallback:
		if e.warming(i, entered) {
			return
		}
	case jit.ClassDeopt:
		e.feedback.record(exit)
		// A deopt at a CALL also records the callee: this is how a compiled call site
		// learns it.
		if f := i.fr; f.ip < len(f.fn.Code) && instr.Opcode(f.fn.Code[f.ip]) == instr.CALL && i.stack[i.sp-1].Kind() == types.KindRef {
			e.see(i, i.stack[i.sp-1].Ref())
		}
		if e.feedback.stale(entered.Deps) {
			if !entered.Invalidated() {
				e.drop(i, entered)
			}
			return
		}
		// A deopt that teaches nothing costs what a fallback does.
	default:
		return
	}
	if !s.ledger.Charge(priceFallback) {
		s.rest()
	}
}

// ready returns the published code of s, and asks for it when there is none.
func (e *engine) ready(i *Interpreter, s *nativeEntry) *jit.Code {
	e.wake(i)
	e.drain(i)
	if s.fn.addr >= len(e.shared.profiles.entries) {
		s.failed.Store(true)
		return nil
	}
	at := point{s.fn.addr, s.ip, s.loop}
	if code := e.shared.cache.At(at.address, at.ip, at.loop); code != nil || s.failed.Load() {
		return code
	}
	u := compile.Unit{Address: at.address, IP: at.ip, OSR: at.loop, Function: s.fn.Function, Module: e.shared.module,
		Continuation: e.shared.layout, Marks: e.shared.cache.Marks(), Profiles: e.feedback.snapshot()}
	if _, compiled := e.shared.queue.Submit(u); compiled {
		e.drain(i)
	}
	return e.shared.cache.At(at.address, at.ip, at.loop)
}

// drain publishes completed jobs and records what cannot be compiled.
func (e *engine) drain(i *Interpreter) {
	for _, job := range e.shared.queue.Drain() {
		outcome := outcomeOK
		u := job.Unit
		switch {
		case job.Err == nil:
			e.shared.cache.Publish(job.Code)
		case errors.Is(job.Err, compile.ErrUnsupported):
			outcome = outcomeUnsupported
		default:
			outcome = outcomeFailed
		}
		metric(i, metricCompiles, 1, prof.Label{Key: "outcome", Value: outcome})
		// A loop header's failure holds; a function's only while no profile
		// it was built from moved, which a recompile could use.
		if job.Err == nil || !u.OSR && e.feedback.generation(u.Address) != u.Profiles.Of(u.Address).Generation {
			continue
		}
		// The interpreter that drains a job is not the only one that waits for
		// it, and may have no native entry there itself.
		if i.pool != nil {
			i.pool.tally(point{u.Address, u.IP, u.OSR}).failed.Store(true)
		} else if s := i.functions[u.Address].nativeEntry(u.IP, u.OSR); s != nil {
			s.failed.Store(true)
		}
	}
}

// drop unpublishes code, whose assumption was refuted.
func (e *engine) drop(i *Interpreter, code *jit.Code) {
	e.shared.cache.Invalidate(code.Address, code.IP, code.OSR)
	if s := i.functions[code.Address].nativeEntry(code.IP, code.OSR); s != nil && !s.hidden {
		s.rest()
	}
}

// nativeEntry returns the one of u at ip whose code takes a loop header's frame, when
// loop, or a function's, nil when there is none.
func (u *function) nativeEntry(ip int, loop bool) *nativeEntry {
	for _, s := range u.nativeEntries {
		if s.ip == ip && s.loop == loop {
			return s
		}
	}
	return nil
}

// rest has native code that did not pay wait, twice as long each time. Full
// credit in between starts over.
func (s *nativeEntry) rest() {
	if s.ledger.Earned() {
		s.fails = 0
	}
	s.fails = min(s.fails+1, climbs)
	s.ledger = jit.Ledger{}
	s.wait(hot * grain << s.fails)
}

// wait takes the handler of s away until work more is done at it.
func (s *nativeEntry) wait(work int64) {
	s.code, s.due = nil, s.work.Load()+work
	s.fn.activate(tierNative, s.ip, nil)
}

// warming reports whether the interpreter stands at a RESUME that fell back
// only because its body's native code may still come: a fresh body whose
// function is pending, or a suspended image a frame of which runs a pending
// function, whose code brings the frame's rewind entry. Such a fallback is
// the body's warm-up, which costs its resumer nothing, as a served call to a
// pending callee does. So is a fallback at a SUSPEND of entered, the code
// that left, that rewinds past it: entered writes its activation's image,
// and takes the suspension natively once every activation up to the prompt
// that takes it is native, a resumer's warm-up, not entered's.
func (e *engine) warming(i *Interpreter, entered *jit.Code) bool {
	f := i.fr
	if f.ip >= len(f.fn.Code) {
		return false
	}
	inst := instr.Instruction(f.fn.Code[f.ip:])
	switch {
	case inst.Opcode() == instr.SUSPEND:
		past := f.ip + inst.Width()
		return !entered.OSR && entered.Address == f.fn.addr && slices.ContainsFunc(entered.Rewinds, func(e jit.Rewind) bool { return e.IP == past })
	case inst.Opcode() != instr.RESUME || i.stack[i.sp-1].Kind() != types.KindRef:
		return false
	}
	c, ok := i.heap.At(i.stack[i.sp-1].Ref()).(*Continuation)
	return ok && e.waits(i, c)
}

// waits reports whether native code for c's body may still come: a fresh
// guest body whose function is pending, or a suspended image a frame of which
// runs a pending function, or one with a loop that still waits for its code.
func (e *engine) waits(i *Interpreter, c *Continuation) bool {
	if c.Fn != nil || c.cursor != nil {
		return false
	}
	switch c.state {
	case fresh:
		return e.pending(i, c.held)
	case suspended:
		return slices.ContainsFunc(c.frames, func(f frame) bool {
			return e.pending(i, f.fn.addr) || slices.ContainsFunc(f.fn.nativeEntries, func(s *nativeEntry) bool {
				return s.loop && s.ip > 0 && s.code == nil && s.fails == 0 && !s.failed.Load()
			})
		})
	}
	return false
}

// pending reports whether the function at addr has no code yet but may still
// compile: a served call to it is its warm-up, which costs the caller nothing.
func (e *engine) pending(i *Interpreter, addr int) bool {
	if addr >= len(e.shared.profiles.entries) || i.functions[addr] == nil || e.shared.cache.Native(addr) {
		return false
	}
	u := i.functions[addr]
	// A function with no native entry yet gets them once register code is made.
	return (addr == 0 || addr < i.pinned) && (len(u.nativeEntries) == 0 || !u.nativeEntries[0].failed.Load())
}

// see records ref, the callee of i's current CALL, in its call site's feedback: a
// closure as its function, a host function as its signature alone.
func (e *engine) see(i *Interpreter, ref int) {
	switch callee := i.heap.At(ref).(type) {
	case *types.Closure:
		e.feedback.see(i, transform.Callee{Function: int(callee.Fn), Closure: true})
	case *types.Function:
		e.feedback.see(i, transform.Callee{Function: ref})
	case *HostFunction:
		e.feedback.see(i, transform.Callee{Type: callee.Typ})
	}
}

// adopt returns the runtime the interpreters of p share, i's own when its
// program data differs.
func (p *Pool) adopt(i *Interpreter) *shared {
	p.sharedMu.Lock()
	defer p.sharedMu.Unlock()
	own := newShared(i)
	switch {
	case p.shared == nil:
		p.shared = own
	case !reflect.DeepEqual(own.module, p.shared.module):
		return own
	default:
		_ = own.release()
	}
	return p.shared.retain()
}

// tally returns what the pool's interpreters share of a native entry.
func (p *Pool) tally(at point) *tally {
	t, _ := p.tallies.LoadOrStore(at, &tally{})
	return t.(*tally)
}
