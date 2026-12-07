// Package task runs asynchronous tasks over continuations: a cooperative
// scheduler, scopes, channels, and blocking host work (docs/tasks.md).
package task

import (
	"container/heap"
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

// Runtime runs a program's root task and every task it spawns on one
// Interpreter of a Pool.
type Runtime struct {
	pool    *interp.Pool
	workers int
}

// Option configures a Runtime.
type Option func(*Runtime)

// sched is the state of one Run, owned by the goroutine that runs it.
type sched struct {
	vm     *interp.Interpreter
	ctx    context.Context
	base   context.Context
	ready  []wake
	timers timers
	root   *scope
	cur    *task
	// inbox receives the completions of Blocking functions: outstanding counts
	// those not yet received and wg those still running.
	inbox       chan completion
	outstanding int
	wg          sync.WaitGroup
	// fault stops the loop: the context's error or a failure of the scheduler's
	// own allocation.
	fault error
	// alarm is the timer idle waits on, reset for each wait.
	alarm *time.Timer
	// pool, limit, workers, spare, and queue are the owner's worker isolates:
	// the pool they come from, how many may run at once, every one borrowed, the
	// borrowed ones that are idle, and the submitted tasks that wait for one. A
	// worker's own scheduler has a limit of zero.
	pool    *interp.Pool
	limit   int
	workers []*interp.Interpreter
	spare   []*interp.Interpreter
	queue   []*task
	// stuck reports that a deadlock was already broken once.
	stuck bool
}

// wake is a ready task and what resumes it: the first n of args, or exc thrown
// at its suspension. It owns what it carries.
type wake struct {
	task  *task
	args  [2]types.Boxed
	n     int
	exc   types.Boxed
	throw bool
}

// key is the context key under which a Run reaches its scheduler.
type key struct{}

// ErrWorkers is the error of a Run whose pool lends fewer Interpreters than its
// workers and the root need.
var ErrWorkers = errors.New("task: pool smaller than workers")

// WithWorkers lets up to n submitted tasks run at once, each in an isolate of
// its own on a goroutine of its own. Without it, or with n <= 0, task.submit
// is interp.ErrUnhandledTag.
func WithWorkers(n int) Option {
	return func(r *Runtime) { r.workers = n }
}

// New returns a runtime that runs each Run on an Interpreter of p, with opts.
func New(p *interp.Pool, opts ...Option) *Runtime {
	r := &Runtime{pool: p}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

// Run runs the program's top-level code, which leaves the root task's
// cont[func() -> any], then every task until the root scope is empty. It
// returns the root scope's first error, else the root task's result, detached
// as Interpreter.Pop detaches, or its exception. The top-level code runs
// without a scheduler. Canceling ctx aborts the guest
// without running its finally bodies and returns ctx.Err().
func (r *Runtime) Run(ctx context.Context) (types.Value, error) {
	if r.workers > 0 && r.workers >= r.pool.Size() {
		return nil, ErrWorkers
	}
	vm, err := r.pool.Get(ctx)
	if err != nil {
		return nil, err
	}
	defer r.pool.Put(vm)

	base, halt := context.WithCancel(ctx)
	s := &sched{vm: vm, base: base, inbox: make(chan completion), root: newScope(), pool: r.pool, limit: r.workers}
	defer func() {
		halt()
		if s.alarm != nil {
			s.alarm.Stop()
		}
		s.wg.Wait()
		for _, w := range s.workers {
			r.pool.Put(w)
		}
	}()
	if err := vm.Run(base); err != nil {
		return nil, err
	}
	root, err := s.start()
	if err != nil {
		return nil, err
	}
	s.drive(root)
	value, err := s.result()
	if err != nil {
		return nil, err
	}
	if err := vm.Push(value); err != nil {
		return nil, err
	}
	return vm.Pop()
}

// of returns the scheduler of the Run that i executes, or nil outside one.
func of(i *interp.Interpreter) *sched {
	ctx := i.Context()
	if ctx == nil {
		return nil
	}
	s, _ := ctx.Value(key{}).(*sched)
	return s
}

// start pops the continuation the top-level code left, checks it takes nothing
// and returns one value, and makes it the root scope's first task.
func (s *sched) start() (*task, error) {
	cont, err := s.vm.PopBoxed()
	if err != nil {
		return nil, interp.ErrTypeMismatch
	}
	if cont.Kind() == types.KindRef && s.vm.Heap().Alive(cont.Ref()) {
		if c, ok := s.vm.Heap().At(cont.Ref()).(*interp.Continuation); ok && len(c.Typ.Params) == 0 && len(c.Typ.Returns) == 1 {
			t := &task{cont: cont, scope: s.root}
			s.root.add(t)
			return t, nil
		}
	}
	s.vm.Heap().Release(cont)
	return nil, interp.ErrTypeMismatch
}

// drive runs the scheduler over root until its scope is empty or it faults.
func (s *sched) drive(root *task) {
	s.ctx = context.WithValue(s.base, key{}, s)
	s.ready = append(s.ready, wake{task: root})
	s.loop()
}

// loop runs ready tasks, wakes due sleepers, and waits for the next timer until
// the root scope is empty or the Run faults.
func (s *sched) loop() {
	for s.fault == nil && s.root.tasks.Len() > 0 {
		if err := s.ctx.Err(); err != nil {
			s.fault = err
			break
		}
		s.fire()
		s.drain()
		if len(s.ready) > 0 {
			w := s.ready[0]
			s.ready = s.ready[1:]
			s.step(w)
			continue
		}
		s.idle()
	}
}

// fire makes ready every sleeper whose deadline has passed, in deadline order.
func (s *sched) fire() {
	if s.timers.Len() == 0 {
		return
	}
	at := now()
	for s.timers.Len() > 0 && !s.timers.top().when.After(at) {
		tm := heap.Pop(&s.timers).(*timer)
		if tm.scope != nil {
			tm.scope.expired = true
			tm.scope.cancel(s)
			continue
		}
		tm.task.wait = wait{}
		s.ready = append(s.ready, wake{task: tm.task})
	}
}

// idle blocks until a timer fires or a Blocking function completes. With
// neither to wait for and no task ready the live tasks wait on each other: it
// cancels the root scope with ErrDeadlock as its first error, and faults if
// that was already done.
func (s *sched) idle() {
	var due <-chan time.Time
	var inbox <-chan completion
	if s.timers.Len() > 0 {
		d := time.Until(s.timers.top().when)
		if s.alarm == nil {
			s.alarm = time.NewTimer(d)
		} else {
			s.alarm.Reset(d)
		}
		due = s.alarm.C
	}
	if s.outstanding > 0 {
		inbox = s.inbox
	}
	if due == nil && inbox == nil {
		if s.stuck {
			s.fault = ErrDeadlock
			return
		}
		s.stuck = true
		if s.root.err == nil {
			s.root.err = ErrDeadlock
		}
		s.root.cancel(s)
		return
	}
	select {
	case c := <-inbox:
		s.complete(c)
	case <-due:
	case <-s.ctx.Done():
		s.fault = s.ctx.Err()
	}
}

// drain completes the Blocking functions that have returned, without waiting.
func (s *sched) drain() {
	for s.outstanding > 0 {
		select {
		case c := <-s.inbox:
			s.complete(c)
		default:
			return
		}
	}
}

// complete settles the future of a Blocking function that has returned.
func (s *sched) complete(c completion) {
	s.outstanding--
	if c.vm != nil {
		s.land(c)
		return
	}
	f := c.future
	f.out, f.err, f.done = c.out, c.err, true
	f.value = types.BoxedNull
	f.settle(s)
}

// step resumes w's task, then serves what it suspends for, and keeps resuming
// it while the service completes without waiting.
func (s *sched) step(w wake) {
	for {
		t := w.task
		s.cur = t
		var values []types.Boxed
		var tag *types.Tag
		var err error
		if w.throw {
			values, tag, err = s.vm.Throw(s.ctx, t.cont, w.exc)
		} else {
			values, tag, err = s.vm.Resume(s.ctx, t.cont, w.args[:w.n]...)
		}
		switch {
		case err != nil:
			s.fail(t, err)
			return
		case tag == nil:
			s.finish(t, values[0])
			return
		}
		n := len(tag.Type.Params)
		t.cont = values[n]
		var ok bool
		switch tag {
		case Await:
			w, ok = await(s, t, values[:n])
		case Sleep:
			w, ok = sleep(s, t, values[:n])
		case Scope:
			w, ok = open(s, t, values[:n])
		case Send:
			w, ok = send(s, t, values[:n])
		case Recv:
			w, ok = recv(s, t, values[:n])
		default:
			for _, value := range values[:n] {
				s.vm.Heap().Release(value)
			}
			w, ok = s.raise(t, interp.ErrUnhandledTag)
		}
		if !ok {
			return
		}
	}
}

// finish ends t with its return value: it settles t's future, else it is the
// scope's first task and the value is the scope's result.
func (s *sched) finish(t *task, value types.Boxed) {
	if f := t.fut; f != nil {
		f.done, f.value = true, value
		f.settle(s)
	} else {
		t.scope.result, t.scope.returned = value, true
	}
	s.exit(t)
}

// fail ends t with err. The first error that is not a cancellation fails the
// scope and cancels the rest of it.
func (s *sched) fail(t *task, err error) {
	if s.ctx.Err() != nil {
		s.fault = s.ctx.Err()
		return
	}
	sc := t.scope
	if interp.ErrorCode(err) != Cancelled && sc.err == nil {
		sc.err = err
		sc.cancel(s)
	}
	if f := t.fut; f != nil {
		f.done, f.err = true, err
		f.settle(s)
	} else {
		sc.exc = err
	}
	s.exit(t)
}

// cancel marks t cancelled and, when it waits, wakes it with Cancelled.
func (s *sched) cancel(t *task) {
	t.cancelled = true
	if sc := t.wait.join; sc != nil {
		sc.cancel(s)
		return
	}
	if t.wait == (wait{}) {
		return
	}
	s.unpark(t)
	if w, ok := s.raise(t, failure(Cancelled)); ok {
		s.ready = append(s.ready, w)
	}
}

// cancelled reports whether a wait of t must throw Cancelled.
func (s *sched) cancelled(t *task) bool {
	return t.cancelled || t.scope.cancelled
}

// unpark takes the waiting task t out of what it waits on and releases the
// reference it holds there.
func (s *sched) unpark(t *task) {
	w := t.wait
	t.wait = wait{}
	if f := w.fut; f != nil {
		f.remove(t)
		if f.stop != nil {
			f.stop()
		}
		s.vm.Heap().Release(w.ref)
	}
	if ch := w.ch; ch != nil {
		ch.remove(s, t)
		s.vm.Heap().Release(w.ref)
	}
	if w.timer != nil {
		heap.Remove(&s.timers, w.timer.index)
	}
	if w.worker {
		s.queue = slices.DeleteFunc(s.queue, func(q *task) bool { return q == t })
	}
}

// exit removes the ended task t from its scope and releases its future.
func (s *sched) exit(t *task) {
	sc := t.scope
	sc.remove(t)
	if t.fut != nil {
		s.vm.Heap().Release(types.BoxRef(t.fut.addr))
	}
	if sc.opener != nil && sc.tasks.Len() == 0 {
		s.join(sc)
	}
}

// join resumes the opener of sc, now empty, with the outcome of the scope.
func (s *sched) join(sc *scope) {
	if sc.timer != nil && sc.timer.index >= 0 {
		heap.Remove(&s.timers, sc.timer.index)
	}
	t := sc.opener
	t.wait = wait{}
	w, ok := wake{task: t, args: [2]types.Boxed{sc.result}, n: 1}, true
	switch {
	case sc.err != nil:
		if sc.returned {
			s.vm.Heap().Release(sc.result)
		}
		w, ok = s.raise(t, sc.err)
	case sc.returned:
	case sc.expired:
		w, ok = s.raise(t, failure(Timeout))
	default:
		w, ok = s.raise(t, sc.exc)
	}
	if ok {
		s.ready = append(s.ready, w)
	}
}

// raise returns the wake that throws err at t's suspension, or false after
// faulting when the exception cannot be allocated.
func (s *sched) raise(t *task, err error) (wake, bool) {
	addr, allocErr := s.vm.Alloc(types.WrapError(interp.ErrorCode(err), err))
	if allocErr != nil {
		s.fault = allocErr
		return wake{}, false
	}
	return wake{task: t, exc: types.BoxRef(addr), throw: true}, true
}

// i64 takes an i64 operand, inline or on the heap, and releases it.
func (s *sched) i64(value types.Boxed) int64 {
	val, _ := load(s.vm.Heap(), value)
	s.vm.Heap().Release(value)
	wide, _ := val.(types.I64)
	return int64(wide)
}

// result is the root task's value, which the caller owns, or the error that
// ended the loop: a fault, the root scope's first error, or the root's exception.
func (s *sched) result() (types.Boxed, error) {
	switch {
	case s.fault != nil:
		return 0, s.fault
	case s.root.err != nil:
		return 0, s.root.err
	case s.root.returned:
		return s.root.result, nil
	}
	return 0, s.root.exc
}
