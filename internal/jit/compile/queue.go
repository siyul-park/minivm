package compile

import (
	"sync"
	"sync/atomic"

	"github.com/siyul-park/minivm/internal/jit"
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
