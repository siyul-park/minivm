package interp

import (
	"errors"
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

// policy decides when to compile, promote, and invalidate native code: HotSpot's
// CompilationPolicy. It compiles and publishes through shared and never runs
// native code.
type policy struct {
	// shared is the runtime policy compiles and publishes through, built by
	// wake and rebound by join: its one owner.
	shared *shared
	// feedback is what running code observed, which compile requests snapshot.
	feedback feedback

	// threshold is the call count that compiles an address's Baseline, and
	// each OSR header's back-edge count: WithThreshold's n, or floor when auto.
	threshold int
	// auto reports WithThreshold(0): an invalidation raises the address's thresholds
	// (unit.backoff), and the engine stays dormant until the interpreter's heat runs out.
	auto bool
	// units is what the policy knows of each address.
	units []unit
	// gates closes the CALL hook per address: a failed Baseline or trivial
	// code. It folds both into one load to keep call inlinable.
	gates []bool
	// entries is native-writable: Context.Entries points at it, and every
	// Baseline function prologue increments its own address there, including
	// native-to-native entries.
	entries []int64
	// headers indexes every observed OSR header by (address, ip): drain looks
	// a failed OSR unit's header up here to restore its threaded handler.
	headers map[key]*header
}

// unit is what the policy knows of one address.
type unit struct {
	// backoff counts the address's invalidations, up to steps: each raises its
	// automatic call and promotion thresholds 4×.
	backoff uint8
	// trivial marks, under the automatic policy, an address whose every run
	// executes fewer than short instructions (length): Go runs it threaded,
	// and only its native callers' served calls count it (replay).
	trivial bool
	// refutes counts the address's refuted speculations since its last
	// invalidation.
	refutes int
	// ledger weighs the address's native work against its exits' cost across
	// Go entries.
	ledger jit.Ledger
}

// key identifies one OSR header by its (address, ip): how drain looks it up
// to restore it once its unit's compile permanently fails.
type key struct {
	address, ip int
}

// failure names one compile that failed for good: of the OSR header at key,
// or, with ip whole, of the function at key's address, at tier.
type failure struct {
	key
	tier jit.Tier
}

// header is one OSR entry's observation state — a loop header, or loop-free
// module code's ip 0 — owned by the wrapper closure that replaces its
// threaded handler when the JIT is constructed.
type header struct {
	address, ip int
	fn          *types.Function
	// module reports whether fn completes through TermComplete instead of
	// returning through TermReturn.
	module bool
	// inner is h's own threaded handler, restored in place of the observer
	// once h is known to never resolve.
	inner func(*Interpreter)
	// entry reports that h observes module code's ip 0, once per Run.
	entry bool
	// loops lists addr's own loop headers, set only on an entry header: empty
	// for loop-free module code, which has no safepoint, so entry declines a
	// cancelled Run instead; non-empty for module code with loops, which
	// reaches one at each of them, so entry need not. Submit also reads it,
	// waiting for every one of them to resolve before competing with them for
	// addr's one queue slot.
	loops []int
	// threshold is h's submit count; cadence is how often past it h retries
	// submission, looks up published code, and drains on a cached entry.
	threshold, cadence int64

	count int64
	// total is h's pool-wide entry counter while unsubmitted. It is looked
	// up on first observation: observe runs before Pool.share replaces the
	// native's shared runtime.
	total     *atomic.Int64
	submitted bool
	// code is the published code once a cache lookup has found it; nil
	// until then, and again once the header fails.
	code *jit.Code
	// refutes counts h's refuted speculations and re-arms: never reset, so
	// they bound h's recompiles.
	refutes int
	// ledger weighs h's native work against its exits' cost, independently
	// of native CALL entries at the same address.
	ledger jit.Ledger
}

// whole is the ip of a failure of a function's compile.
const whole = -1

// interval is how many back edges pass — once a loop header has crossed
// the submit threshold — between its cache lookups (and, while unsubmitted,
// its Queue.Submit retries): rare enough that the lock CodeAt and Submit
// take never runs on the per-iteration path. An entry header observes Runs
// and uses 1.
const interval = 256

// tolerance is the count of refuted speculations under unchanged feedback that
// invalidates native code.
const tolerance = 8

// graduate is the Baseline entry count that tiers an address to Optimized.
const graduate = 1024

// The automatic policy (WithThreshold(0)). One wake — analysis, the first
// compiles, and their garbage — costs ~0.3–0.6 ms of the interpreter's time,
// so a dormant JIT waits for ~30 ms of threaded work before it can cost a
// program 2 %: dormancy frame entries and taken back edges at ~15 ns. A Run
// spends a 32nd of it.
const (
	dormancy = 1 << 21
	// floor is the automatic call and back-edge threshold before any invalidation.
	floor = 256
	// steps caps the invalidations that raise an address's thresholds.
	steps = 4
	// ceiling is the highest automatic threshold: floor raised steps times.
	ceiling = floor << (2 * steps)
	// short is the fewest instructions a run must execute to repay a Go
	// entry: the entry's ~15 ns round trip over the ~0.5 ns native code saves
	// per threaded instruction.
	short = 32
)

// newPolicy returns the dormant policy for WithThreshold(n): the automatic one
// for 0, else a fixed one.
func newPolicy(threshold int) policy {
	if threshold == 0 {
		return policy{auto: true, threshold: floor}
	}
	return policy{threshold: threshold}
}

// wake builds the policy's live state and runtime for i's program and reports whether it
// is live. Under the automatic policy a program whose code is all trivial has
// nothing a Go entry could repay: it stays dormant, unchanged.
func (p *policy) wake(i *Interpreter) bool {
	units := make([]unit, len(i.code))
	if p.auto {
		lengths := map[int]int{}
		units[0].trivial = p.length(i, 0, lengths) < short
		all := units[0].trivial
		for _, c := range i.constants {
			if c.Kind() != types.KindRef {
				continue
			}
			if _, ok := i.heap.At(c.Ref()).(*types.Function); ok {
				units[c.Ref()].trivial = p.length(i, c.Ref(), lengths) < short
				all = all && units[c.Ref()].trivial
			}
		}
		if all {
			return false
		}
	}
	p.shared = newShared(i)
	p.units = units
	p.entries = make([]int64, len(i.code))
	p.headers = map[key]*header{}
	p.feedback.table = &p.shared.profiles
	p.gates = make([]bool, len(i.code))
	for addr, u := range units {
		p.gates[addr] = u.trivial
	}
	return true
}

// length returns how many instructions one run of the code at addr executes,
// its constant callees' included, or short when it may run more: a loop, a
// call through anything but a constant function, a tail call, or recursion.
func (p *policy) length(i *Interpreter, addr int, lengths map[int]int) int {
	if count, ok := lengths[addr]; ok {
		return count
	}

	lengths[addr] = short
	code := i.function(addr).Code
	count, callee := 0, -1
	instr.ForEach(code, func(ip int, inst instr.Instruction) bool {
		switch inst.Opcode() {
		case instr.CALL:
			if callee < 0 {
				count = short
				return false
			}
			count += p.length(i, callee, lengths)
		case instr.RETURN_CALL:
			count = short
			return false
		case instr.BR, instr.BR_IF, instr.BR_TABLE, instr.RESUME, instr.RESUME_THROW:
			for _, target := range instr.Targets(code, ip) {
				if target <= ip {
					count = short
					return false
				}
			}
		}
		callee = -1
		if inst.Opcode() == instr.CONST_GET {
			if c := i.constants[inst.Operand(0)]; c.Kind() == types.KindRef {
				if _, ok := i.heap.At(c.Ref()).(*types.Function); ok {
					callee = c.Ref()
				}
			}
		}
		count++
		return count < short
	})
	count = min(count, short)
	lengths[addr] = count
	return count
}

// join rebinds the policy to r, a Pool's runtime, and returns the runtime it
// was bound to for the caller to release.
func (p *policy) join(r *shared) *shared {
	own := p.shared
	p.shared = r
	p.feedback = feedback{table: &r.profiles}
	return own
}

// live reports whether the policy has built its state and runtime.
func (p *policy) live() bool {
	return p.shared != nil
}

// release drops the policy's reference to its runtime.
func (p *policy) release() error {
	return p.shared.release()
}

// counters is the address of the per-address Baseline entry counts native code
// increments.
func (p *policy) counters() uintptr {
	return base(p.entries)
}

// admit is a direct CALL's tier decision: it records the callee seen when the
// call owns its target, and returns addr's published code, nil when the call
// runs threaded: the function has captures, the native records are full (full),
// or no code is published yet, which counts the call toward compilation.
func (p *policy) admit(i *Interpreter, addr int, fn *types.Function, release, full bool) *jit.Code {
	if release {
		p.feedback.see(i, transform.Callee{Function: addr})
	}
	if len(fn.Captures) > 0 || full {
		return nil
	}
	p.drain(i)
	code := p.shared.cache.Code(addr)
	if code == nil {
		p.count(i, addr, fn)
	}
	return code
}

// reached records the callee of a call the interpreter replays with see, and
// counts it: a closure callee is counted, since the threaded closure CALL has
// no native hook; so is trivial code, whose hook is gated.
func (p *policy) reached(i *Interpreter, ref int) {
	if ref <= 0 || ref >= i.heap.Len() {
		return
	}
	p.see(i, ref)
	switch callee := i.heap.At(ref).(type) {
	case *types.Closure:
		p.cold(i, int(callee.Fn))
	case *types.Function:
		if ref < len(p.units) && p.units[ref].trivial && p.shared.cache.Code(ref) == nil {
			p.count(i, ref, callee)
		}
	}
}

// cold counts a call of the function at addr no native hook counts, a
// closure call or a fresh continuation's start, while it has no code. A
// function allocated after the policy woke stays uncounted, as engine.call
// leaves it.
func (p *policy) cold(i *Interpreter, addr int) {
	if addr > 0 && addr < len(p.gates) && p.shared.cache.Code(addr) == nil {
		p.count(i, addr, i.function(addr))
	}
}

// count tracks cold calls, pool-wide, and requests Baseline compilation once
// the total across every native sharing addr's code reaches threshold.
func (p *policy) count(i *Interpreter, addr int, fn *types.Function) {
	total := p.shared.calls[addr].Add(1)
	if total < int64(p.threshold)<<p.raise(addr) || p.hasFailed(addr, jit.Baseline) {
		return
	}
	p.shared.queue.Submit(p.request(addr, fn, jit.Baseline))
}

// account settles an exit that leaves native code, by its class: a trap costs
// nothing, a fallback its price, and a deopt, which refuted a speculation, is
// recorded and judged. A fallback is charged to ledger, the run's, which its
// native callees' work is credited to as well; a refusal invalidates the code
// that took the exit, a native callee's in place. A deopt is judged against
// that code. It reports whether the run's own code is invalidated.
func (p *policy) account(i *Interpreter, exit *jit.Exit, class jit.Class, entered, code *jit.Code, h *header) bool {
	switch class {
	case jit.ClassTrap:
		return false
	case jit.ClassFallback:
		if p.warming(i, entered) || p.ledger(code, h).Charge(priceFallback) {
			return false
		}
		if entered == code {
			return true
		}
		if !entered.Invalidated() {
			p.invalidate(entered)
		}
		return false
	case jit.ClassDeopt:
		return p.reject(i, exit, entered, code, h)
	}
	panic("interp: account of an exit that is not a fallback, a deopt, or a trap")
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
func (p *policy) warming(i *Interpreter, entered *jit.Code) bool {
	code := i.function(i.fr.addr).Code
	if i.fr.ip >= len(code) {
		return false
	}
	if inst := instr.Instruction(code[i.fr.ip:]); inst.Opcode() == instr.SUSPEND {
		past := i.fr.ip + inst.Width()
		return entered.Address == i.fr.addr && slices.ContainsFunc(entered.Entries, func(e jit.Entry) bool { return e.IP == past })
	}
	if instr.Opcode(code[i.fr.ip]) != instr.RESUME || i.stack[i.sp-1].Kind() != types.KindRef {
		return false
	}
	c, ok := i.heap.At(i.stack[i.sp-1].Ref()).(*Continuation)
	return ok && p.waits(c)
}

// waits reports whether native code for c's body may still come: a fresh
// guest body whose function is pending, or a suspended image a frame of
// which runs a pending function, whose code brings the frame's rewind entry.
func (p *policy) waits(c *Continuation) bool {
	if c.Fn != nil || c.cursor != nil {
		return false
	}
	switch c.state {
	case fresh:
		return p.pending(c.held)
	case suspended:
		return slices.ContainsFunc(c.frames, func(f frame) bool { return p.pending(f.addr) })
	}
	return false
}

// ledger is the native-work ledger of code entered at h, or, with h nil, at
// its address across Go entries: a header's is independent of native CALL
// entries at the same address.
func (p *policy) ledger(code *jit.Code, h *header) *jit.Ledger {
	if h != nil {
		return &h.ledger
	}
	return &p.units[code.Address].ledger
}

// reject records exit, a deopt that refuted a speculation, and judges it. A
// deopt at a CALL also records the callee on the materialized stack with see:
// the threaded CALL records none when its callee's hook is gated, or is a
// closure's, so this deopt is how a compiled site learns its callee.
func (p *policy) reject(i *Interpreter, exit *jit.Exit, entered, code *jit.Code, h *header) bool {
	p.feedback.record(exit)
	if body := i.function(i.fr.addr).Code; i.fr.ip < len(body) && instr.Opcode(body[i.fr.ip]) == instr.CALL && i.stack[i.sp-1].Kind() == types.KindRef {
		p.see(i, i.stack[i.sp-1].Ref())
	}
	return p.judge(entered, code, h)
}

// see records ref, the callee of i's current CALL, in its site's feedback: a
// closure as its function, a host function as its signature alone.
func (p *policy) see(i *Interpreter, ref int) {
	switch callee := i.heap.At(ref).(type) {
	case *types.Closure:
		p.feedback.see(i, transform.Callee{Function: int(callee.Fn), Closure: true})
	case *types.Function:
		p.feedback.see(i, transform.Callee{Function: ref})
	case *HostFunction:
		p.feedback.see(i, transform.Callee{Type: callee.Typ})
	}
}

// judge weighs a refuted speculation in entered, the code that took the
// exit, and reports whether the run's own code is invalidated. refute judges the
// run's own code; a native callee's code that is still published is judged
// against its own feedback and count, and invalidated here.
func (p *policy) judge(entered, code *jit.Code, h *header) bool {
	if entered == code {
		return p.refute(code, h)
	}
	if !entered.Invalidated() && p.refute(entered, nil) {
		p.invalidate(entered)
	}
	return false
}

// refute counts one refuted speculation of code, entered at h or, with h
// nil, at its address, and reports whether code is invalidated: at once when
// a profile it was compiled from moved, which a recompile can use, else at
// the tolerance count. An address's count restarts at its invalidation; a
// header's never does, so it also bounds the header's recompiles.
func (p *policy) refute(code *jit.Code, h *header) bool {
	refutes := &p.units[code.Address].refutes
	if h != nil {
		refutes = &h.refutes
	}
	if p.feedback.stale(code.Deps) {
		return true
	}
	*refutes++
	return *refutes >= tolerance
}

// invalidate unpublishes the code at code's address and restarts its counters.
// code's tier fails, for every interpreter sharing it, only when no profile it
// was built from moved: a recompile would get no new input.
func (p *policy) invalidate(code *jit.Code) {
	addr := code.Address
	p.shared.cache.Invalidate(addr)
	if !p.feedback.stale(code.Deps) {
		p.markFailed(addr, code.Tier)
	}
	u := &p.units[addr]
	if p.auto && u.backoff < steps {
		u.backoff++
	}
	p.shared.calls[addr].Store(0)
	p.entries[addr], u.refutes, u.ledger = 0, 0, jit.Ledger{}
}

// observe wraps every loop header's threaded handler of fn at addr with OSR
// observation, address 0 (module code) included, entering through enter. A
// header a fusion absorbed (code[ip] == nil) is left alone: nothing runs there
// to observe.
//
// Module code is also observed at ip 0, whether or not it has loops: its
// entry header's submit waits for every loop header of the same address to
// resolve first (resolved), so it never takes the queue's one address-0
// slot ahead of them.
func (p *policy) observe(i *Interpreter, addr int, fn *types.Function, enter func(*Interpreter, *header) bool) {
	g, err := cfg.New(fn.Code, fn.Handlers)
	if err != nil {
		metric(i, metricCompiles, 1, prof.Label{Key: "tier", Value: jit.Optimized.String()}, prof.Label{Key: "outcome", Value: outcomeFailed})
		return
	}
	headers := g.Headers()
	code := i.code[addr]

	install := func(ip int, entry bool) {
		if ip < 0 || ip >= len(code) || code[ip] == nil {
			return
		}
		threshold, cadence := int64(p.threshold), int64(interval)
		var own []int
		if entry {

			threshold, cadence = max(threshold, 2), 1
			own = headers
			if len(headers) > 0 {
				cadence = interval
			}
		}
		h := &header{address: addr, ip: ip, fn: fn, module: addr == 0, inner: code[ip], entry: entry, loops: own, threshold: threshold, cadence: cadence}
		p.headers[key{addr, ip}] = h
		code[ip] = p.observer(h, enter)
	}
	for _, ip := range headers {
		install(ip, false)
	}

	if addr == 0 && !slices.Contains(headers, 0) && !p.units[0].trivial {
		install(0, true)
	}
}

// observer wraps h's own threaded handler. Once resolved (h.code set), its
// steady cost is one field read and a call either into native code (enter)
// or straight through to the handler; a header that enters native code never
// falls through to it itself, since native code always leaves the interpreter
// at the right next instruction, materialized or not.
func (p *policy) observer(h *header, enter func(*Interpreter, *header) bool) func(*Interpreter) {
	return func(i *Interpreter) {
		if h.code != nil && enter(i, h) {
			return
		}
		due := h.onCadence()
		switch {
		case !h.submitted:
			if h.total == nil {
				h.total = p.shared.total(key{h.address, h.ip})
			}
			total := h.total.Add(1)
			if total >= h.threshold && (total-h.threshold)%h.cadence == 0 && p.resolved(h.address, h.loops) {

				p.drain(i)
				if p.lost(key{h.address, h.ip}) {
					p.disable(i, h)
					break
				}
				u := p.request(h.address, h.fn, jit.Optimized)
				u.IP, u.OSR = h.ip, true
				var compiled bool
				h.submitted, compiled = p.shared.queue.Submit(u)
				if compiled {
					p.drain(i)
					h.code = p.shared.cache.CodeAt(h.address, h.ip)
				}
			}
		case due:
			p.drain(i)
			h.code = p.shared.cache.CodeAt(h.address, h.ip)
			// Another interpreter of the pool may have drained the failure.
			if h.code == nil && p.lost(key{h.address, h.ip}) {
				p.disable(i, h)
			}
		}
		h.inner(i)
	}
}

// resolved reports whether every one of addr's loop headers at ips has
// published, permanently failed, or disabled: an entry header's submit waits
// for this instead of competing with them for addr's one queue slot. A
// header absent from headers has been disabled (drain and invalidateHeader
// delete it); one still present is resolved once the cache holds its published
// code or its compile failed anywhere in the pool.
func (p *policy) resolved(addr int, ips []int) bool {
	for _, ip := range ips {
		k := key{addr, ip}
		if _, ok := p.headers[k]; ok && p.shared.cache.CodeAt(addr, ip) == nil && !p.lost(k) {
			return false
		}
	}
	return true
}

// drain publishes completed jobs, records permanent compile failures, and
// tiers every Baseline candidate whose prologue count reached graduate.
// A candidate leaves once it is no longer Baseline or Optimized has failed.
func (p *policy) drain(i *Interpreter) {
	for _, job := range p.shared.queue.Drain() {
		if job.Err != nil {

			if job.Unit.OSR {
				k := key{job.Unit.Address, job.Unit.IP}
				p.shared.failures.Store(failure{k, job.Unit.Tier}, struct{}{})
				if h, ok := p.headers[k]; ok {
					p.disable(i, h)
				}
			} else if p.feedback.generation(job.Unit.Address) == job.Unit.Profiles.Of(job.Unit.Address).Generation {

				p.markFailed(job.Unit.Address, job.Unit.Tier)
			}
			outcome := outcomeFailed
			if errors.Is(job.Err, compile.ErrUnsupported) {
				outcome = outcomeUnsupported
			}
			metric(i, metricCompiles, 1, prof.Label{Key: "tier", Value: job.Unit.Tier.String()}, prof.Label{Key: "outcome", Value: outcome})
			continue
		}
		p.shared.cache.Publish(job.Code)
		if job.Code.Tier == jit.Baseline {
			p.shared.nominate(job.Unit.Address)
		}
		metric(i, metricCompiles, 1, prof.Label{Key: "tier", Value: job.Unit.Tier.String()}, prof.Label{Key: "outcome", Value: outcomeOK})
	}

	p.shared.sweep(func(addr int) bool {
		code := p.shared.cache.Code(addr)
		if code == nil || code.Tier != jit.Baseline || p.hasFailed(addr, jit.Optimized) {
			return false
		}
		if p.entries[addr] >= graduate<<p.raise(addr) {
			p.shared.queue.Submit(p.request(addr, i.function(addr), jit.Optimized))
		}
		return true
	})
}

// request is the compile unit of fn at addr for tier, over the feedback seen so
// far.
func (p *policy) request(addr int, fn *types.Function, tier jit.Tier) compile.Unit {
	return compile.Unit{Address: addr, Function: fn, Module: p.shared.module, Continuation: p.shared.layout, Profiles: p.feedback.snapshot(), Tier: tier}
}

// refresh returns h's published code, looked up again once invalidated; nil
// when none is, which clears h.code.
func (p *policy) refresh(h *header) *jit.Code {
	c := h.code
	if c.Invalidated() {
		if c = p.shared.cache.CodeAt(h.address, h.ip); c == nil {
			// Whoever dropped it may never compile it again.
			h.code, h.submitted = nil, false
			return nil
		}
		h.code = c
	}
	return c
}

// invalidateHeader unpublishes h's code, of which code just ran. Feedback that
// moved re-arms h for a recompile, bounded by tolerance and, under the
// automatic policy, spaced by a raised threshold; otherwise h is disabled.
func (p *policy) invalidateHeader(i *Interpreter, h *header, code *jit.Code) {
	p.shared.cache.InvalidateAt(h.address, h.ip)
	h.code = nil
	if h.refutes < tolerance && p.feedback.stale(code.Deps) {

		h.refutes++
		h.submitted = false
		h.ledger = jit.Ledger{}
		if p.auto {
			h.threshold = min(h.threshold<<2, ceiling)
		}
		return
	}
	// Another member of the pool waits for this code, so record the failure.
	p.shared.failures.Store(failure{key{h.address, h.ip}, code.Tier}, struct{}{})
	p.disable(i, h)
}

// disable restores h's threaded handler and forgets h.
func (p *policy) disable(i *Interpreter, h *header) {
	i.code[h.address][h.ip] = h.inner
	delete(p.headers, key{h.address, h.ip})
}

// pending reports whether addr has no code yet but may still compile: a
// served call to it is its callee's warm-up, which costs the caller nothing.
func (p *policy) pending(addr int) bool {
	return addr < len(p.units) && !p.hasFailed(addr, jit.Baseline) && p.shared.cache.Code(addr) == nil
}

// raise is the shift addr's invalidations apply to its call and promotion
// thresholds: 4× per invalidation under the automatic policy, none when fixed.
func (p *policy) raise(addr int) uint {
	return 2 * uint(p.units[addr].backoff)
}

// lost reports whether the compile of the OSR header k failed for good.
func (p *policy) lost(k key) bool {
	_, ok := p.shared.failures.Load(failure{k, jit.Optimized})
	return ok
}

// hasFailed reports whether addr's compile at tier permanently failed.
func (p *policy) hasFailed(addr int, tier jit.Tier) bool {
	_, ok := p.shared.failures.Load(failure{key{addr, whole}, tier})
	return ok
}

// markFailed permanently marks addr's compile at tier as failed, pool-wide.
func (p *policy) markFailed(addr int, tier jit.Tier) {
	p.shared.failures.Store(failure{key{addr, whole}, tier}, struct{}{})
	if tier == jit.Baseline {

		p.gates[addr] = true
	}
}

func (h *header) onCadence() bool {
	h.count++
	return h.count%h.cadence == 0
}
