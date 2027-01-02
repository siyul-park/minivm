package compile

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/types"
)

// Queue compiles at most one unit per address at a time.
type Queue struct {
	machine func() Machine
	// workers is how many workers the first accepted Submit starts; zero
	// once started.
	workers int
	// limit is how many units may wait for a worker; negative is no limit.
	limit int

	pending []Unit
	// active holds every address queued, compiling, or finished but not
	// yet drained; Submit refuses a second one while it is set.
	active map[int]bool
	done   []Job
	closed bool
	// ready is len(done), readable without the lock so Drain on an empty
	// queue — every interpreted call's case — takes no lock.
	ready atomic.Int64

	mu   sync.Mutex
	cond *sync.Cond
}

// Job is one finished compile: its Unit and either its Code or why not.
type Job struct {
	Unit Unit
	Code *jit.Code
	Err  error
}

// Unit is what one compile reads: program data, module facts and a snapshot
// of function profiles only, never the live heap.
type Unit struct {
	Address  int
	Function *types.Function
	Module   transform.Module
	// Continuation is where lowering finds a continuation's state.
	Continuation jit.ContinuationLayout
	// Profiles is the feedback snapshot the compile reads, for the root and
	// every function it joins.
	Profiles transform.Profiles
	// IP is the bytecode offset translation and lowering root at.
	IP int
	// OSR marks u as rooted at a loop header instead of the function's own
	// entry: IP alone cannot say this, since a header can sit at offset
	// 0 too.
	OSR bool
	// Marks numbers the points lowering records, so no two points compiled
	// for one Cache (jit.Cache.Marks) share a mark; nil numbers them from one.
	Marks *atomic.Uint64
}

// Compile translates u at its IP, optimizes it, and lowers it with m. A
// lowering that finds an inlined operation it cannot give its own state
// (ErrInlined) is compiled again without inlining.
func Compile(u Unit, m Machine) (*jit.Code, error) {
	c, err := build(u, m, true)
	if errors.Is(err, ErrInlined) {
		return build(u, m, false)
	}
	return c, err
}

// NewQueue returns a Queue whose workers each own one machine(). Workers
// start at the first accepted Submit, so a Queue never used costs no
// goroutine or machine. At most limit units wait for a worker, the ones being
// compiled not counted; a negative limit sets none. A nil machine or fewer
// than one worker is a programmer error and panics.
func NewQueue(machine func() Machine, workers, limit int) *Queue {
	if machine == nil {
		panic("compile: nil machine factory")
	}
	if workers < 1 {
		panic("compile: at least one worker is required")
	}
	q := &Queue{machine: machine, workers: workers, limit: limit, active: map[int]bool{}}
	q.cond = sync.NewCond(&q.mu)
	return q
}

// Submit hands u to a worker or, when limit units already wait, compiles it
// before returning, and then reports compiled: u's job is ready for Drain. It
// does not accept u when a unit of u.Address is queued, compiling, or finished
// but not drained, or the queue is closed.
func (q *Queue) Submit(u Unit) (accepted, compiled bool) {
	q.mu.Lock()
	if q.closed || q.active[u.Address] {
		q.mu.Unlock()
		return false, false
	}
	q.active[u.Address] = true
	if q.limit >= 0 && len(q.pending) >= q.limit {
		q.mu.Unlock()
		return true, q.compile(u, q.machine())
	}
	defer q.mu.Unlock()
	q.pending = append(q.pending, u)
	for range q.workers {
		go q.work()
	}
	q.workers = 0
	q.cond.Signal()
	return true, false
}

// Close stops accepting units, discards units no worker has started, and
// returns the jobs finished but not yet drained. It does not wait: a worker
// compiling at Close frees that unit's code and exits.
func (q *Queue) Close() []Job {
	q.mu.Lock()
	q.closed = true
	q.pending = nil
	q.cond.Broadcast()
	q.mu.Unlock()
	return q.Drain()
}

// Drain returns every finished job in finish order and frees its address
// for Submit. Its empty case inlines into the caller.
func (q *Queue) Drain() []Job {
	if q.ready.Load() == 0 {
		return nil
	}
	return q.take()
}

// take is Drain under the lock.
func (q *Queue) take() []Job {
	q.mu.Lock()
	defer q.mu.Unlock()
	jobs := q.done
	q.done = nil
	q.ready.Store(0)
	for _, j := range jobs {
		delete(q.active, j.Unit.Address)
	}
	return jobs
}

func (q *Queue) work() {
	m := q.machine()
	for {
		q.mu.Lock()
		for len(q.pending) == 0 && !q.closed {
			q.cond.Wait()
		}
		if len(q.pending) == 0 {
			q.mu.Unlock()
			return
		}
		u := q.pending[0]
		q.pending = q.pending[1:]
		q.mu.Unlock()

		q.compile(u, m)
	}
}

// compile compiles u with m and adds its job to done. A queue closed meanwhile
// takes no job: compile frees the code and reports false.
func (q *Queue) compile(u Unit, m Machine) bool {
	code, err := Compile(u, m)

	q.mu.Lock()
	closed := q.closed
	if !closed {
		q.done = append(q.done, Job{Unit: u, Code: code, Err: err})
		q.ready.Add(1)
	}
	q.mu.Unlock()
	if closed && code != nil {
		_ = code.Free()
	}
	return !closed
}

func build(u Unit, m Machine, inline bool) (*jit.Code, error) {
	f, members, err := transform.Translate(u.Module, u.Profiles, u.Address, u.Function, u.IP)
	if errors.Is(err, transform.ErrUnsupported) {
		return nil, fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	if err != nil {
		return nil, fmt.Errorf("compile: translate: %w", err)
	}
	manager := pass.NewManager()
	if err := ssa.Verify(manager, f); err != nil {
		return nil, fmt.Errorf("compile: verify: %w", err)
	}

	pipeline := pass.NewPipeline[*ssa.Function]()
	pipeline.Add(passes(u, inline)...)
	if _, err := pipeline.Run(manager, f); err != nil {
		return nil, fmt.Errorf("compile: optimize: %w", err)
	}
	if err := ssa.Verify(manager, f); err != nil {
		return nil, fmt.Errorf("compile: verify: %w", err)
	}

	assembly, err := Lower(manager, f, u, m)
	if err != nil {
		return nil, err
	}
	c, err := jit.NewCode(m.Arch(), u.Address, u.IP, u.OSR, assembly)
	if err != nil {
		return nil, fmt.Errorf("compile: code: %w", err)
	}
	for _, address := range members {
		c.Deps = append(c.Deps, jit.Dep{Address: address, Generation: u.Profiles.Of(address).Generation})
	}
	return c, nil
}

// passes is u's pipeline: the speculative one, with leaf callees inlined when
// inline and the bounds checks no refuted guard keeps dropped (profiles
// Profile.Refuted), then the pass that drops the struct of a lookup key and the
// one that boxes the results Return would.
func passes(u Unit, inline bool) []pass.Pass[*ssa.Function] {
	stages := transform.Speculate(u.Profiles, u.Function.Declared(), transform.NewBCEPass(u.Profiles))
	if inline {
		stages = append([]pass.Pass[*ssa.Function]{transform.NewInlinePass(u.Module)}, stages...)
	}
	return append(stages, transform.NewKeyPass(u.Module.Types, u.Profiles), transform.NewBoxPass(registers(u.Function)))
}
