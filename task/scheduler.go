// Package task runs asynchronous tasks over continuations: a cooperative
// scheduler, scopes, channels, and blocking host work (docs/tasks.md).
package task

import (
	"container/heap"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

// Option configures the scheduler New returns.
type Option func(*scheduler)

// scheduler is the interp.Scheduler New returns: the options every Run shares.
// Each Run keeps its own state in a sched.
type scheduler struct {
	workers int
}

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
	// those not yet received.
	inbox       chan completion
	outstanding int
	// fault stops the loop: the context's error or a failure of the scheduler's
	// own allocation.
	fault error
	// failed are the errors that hold an interp.ReleaseError. They stop the loop
	// too, and no task sees them: guest code cannot handle what a release runs.
	failed []error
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
	// quit is closed when the owner cancels the submitted task this worker's
	// scheduler runs; the loop then cancels its root scope once. It is nil for
	// the owner's scheduler.
	quit <-chan struct{}
	// stuck reports that a deadlock was already broken once.
	stuck bool
	// results receives what each step of a task delivers: room values for the
	// owner, whose root task returns what the top level leaves; for a worker,
	// whose tasks return one value, the params of the program's widest tag,
	// or Await's one, and the continuation (Interpreter.Breadth).
	results []types.Boxed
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

// room is the most values one step of a task of the owner's scheduler
// delivers: the params of its suspension and the continuation, or its returns,
// the top level's included. A step that delivers more raises
// interp.ErrStackOverflow where it delivers them; a task type that returns
// more is refused with it.
const room = 64

// ErrWorkers is the error of a Run whose Interpreter no Pool lent, or whose
// Pool lends fewer Interpreters than its workers and the root need.
var ErrWorkers = errors.New("task: pool smaller than workers")

// New returns a Scheduler that runs the top-level code as the root task of the
// root scope, and every task it starts, with opts. It returns the root scope's
// first error, else the values the root task returns, or its exception. The
// top-level code is the root task, so it can spawn and await. Canceling the
// context of Run aborts the guest without running its finally bodies and
// returns ctx.Err(), joined to the root scope's first error if it had one. An
// interp.ReleaseError, a worker's included, ends the Run as well, and is joined
// to both.
func New(opts ...Option) interp.Scheduler {
	x := &scheduler{}
	for _, opt := range opts {
		opt(x)
	}
	return x
}

// WithWorkers lets up to n submitted tasks run at once, each in an isolate of
// its own on a goroutine of its own, borrowed from the Pool that lent the
// Interpreter. Without it, or with n <= 0, task.submit is
// interp.ErrUnhandledTag.
func WithWorkers(n int) Option {
	return func(x *scheduler) { x.workers = max(0, n) }
}

// Run runs root as the root task of a Run of vm until the root scope is empty.
func (x *scheduler) Run(ctx context.Context, vm *interp.Interpreter, root types.Boxed) ([]types.Boxed, error) {
	pool := vm.Pool()
	if x.workers > 0 && (pool == nil || x.workers >= pool.Size()) {
		vm.Heap().Release(root)
		return nil, ErrWorkers
	}
	s := &sched{vm: vm, base: ctx, inbox: make(chan completion), root: newScope(), pool: pool, limit: x.workers, results: make([]types.Boxed, room)}
	defer func() {
		for _, w := range s.workers {
			pool.Put(w)
		}
	}()
	return s.run(root)
}

// run runs root as the root task of s's root scope until the scope is empty or
// the Run faults, then stops and joins everything the Run started, and returns
// the result. s.base is the context the Run is under; run ends it.
func (s *sched) run(root types.Boxed) ([]types.Boxed, error) {
	ctx := s.base
	base, halt := context.WithCancel(ctx)
	s.base = base
	defer s.reap(halt)
	t := &task{cont: root, scope: s.root}
	s.root.add(t)
	s.ctx = context.WithValue(s.base, key{}, s)
	s.ready = append(s.ready, wake{task: t})
	s.loop()
	s.reap(halt)
	if s.fault == nil && s.broken() {
		// A release after the loop's last look may have ended the context.
		s.fault = ctx.Err()
	}
	return s.result()
}

// reap ends what the Run started with halt, waits for it, and takes the release
// failures of the workers that had not landed. Reaping again does nothing.
func (s *sched) reap(halt context.CancelFunc) {
	halt()
	if s.alarm != nil {
		s.alarm.Stop()
	}
	for ; s.outstanding > 0; s.outstanding-- {
		if c := <-s.inbox; c.vm != nil {
			s.take(c.vm, errors.Join(c.err, c.vm.Reset()))
		}
	}
}

// loop runs ready tasks, wakes due sleepers, and waits for the next timer until
// the root scope is empty or the Run faults.
func (s *sched) loop() {
	for s.fault == nil && s.root.tasks.Len() > 0 {
		select {
		case <-s.quit:
			s.quit = nil
			s.root.cancel(s)
		default:
		}
		s.fire()
		s.drain()
		if err := s.ctx.Err(); err != nil {
			s.fault = err
			break
		}
		if s.broken() {
			break
		}
		switch {
		case len(s.ready) > 0:
			w := s.ready[0]
			s.ready = s.ready[1:]
			s.step(w)
		case s.root.tasks.Len() > 0:
			// A completion drain took may have ended the last task.
			s.idle()
		}
	}
}

// fire makes ready every sleeper whose deadline has passed, in deadline order.
func (s *sched) fire() {
	if s.timers.Len() == 0 {
		return
	}
	at := time.Now()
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
	case <-s.quit:
		s.quit = nil
		s.root.cancel(s)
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
		var count int
		var tag *types.Tag
		var err error
		if w.throw {
			count, tag, err = s.vm.Throw(s.ctx, t.cont, w.exc, s.results)
		} else {
			count, tag, err = s.vm.Resume(s.ctx, t.cont, w.args[:w.n], s.results)
		}
		values := s.results[:count]
		switch {
		case err != nil:
			s.fail(t, err)
			return
		case tag == nil:
			s.finish(t, values)
			return
		}
		n := len(tag.Type.Params)
		t.cont = values[n]
		var ok bool
		switch tag {
		case Await:
			w, ok = s.await(t, values[:n])
		case Sleep:
			w, ok = s.sleep(t, values[:n])
		case Scope:
			w, ok = s.open(t, values[:n])
		case Send:
			w, ok = s.send(t, values[:n])
		case Recv:
			w, ok = s.recv(t, values[:n])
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

// finish ends t with its returns: it settles t's future with the one value, else
// it is the scope's first task and a copy of the values is the scope's result.
func (s *sched) finish(t *task, values []types.Boxed) {
	if f := t.fut; f != nil {
		f.done, f.value = true, values[0]
		f.settle(s)
	} else {
		t.scope.result, t.scope.returned = slices.Clone(values), true
	}
	s.exit(t)
}

// fail ends t with err. The first error that is not a cancellation fails the
// scope and cancels the rest of it. A release failure ends the Run instead.
func (s *sched) fail(t *task, err error) {
	if s.take(s.vm, err) {
		return
	}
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

// broken reports whether a release failed, in the scheduler's own between two
// steps too.
func (s *sched) broken() bool {
	return len(s.failed) > 0 || s.take(s.vm, s.vm.Pending())
}

// take reports whether err holds release failures of vm, and keeps each once,
// with the rest of err unless that only tells that the task was cancelled or
// the Run ended.
func (s *sched) take(vm *interp.Interpreter, err error) bool {
	if err == nil {
		return false
	}
	failed, rest, _ := split(vm, err, s.ctx.Err())
	if len(failed) == 0 {
		return false
	}
	s.failed = append(s.failed, rest...)
	for _, each := range failed {
		if !slices.Contains(s.failed, each) {
			s.failed = append(s.failed, each)
		}
	}
	return true
}

// cancel marks t cancelled and, when it waits, wakes it with Cancelled.
func (s *sched) cancel(t *task) {
	t.cancelled = true
	if t.stop != nil {
		t.stop()
		return
	}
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
	w, ok := wake{task: t}, true
	switch {
	case sc.err != nil:
		for _, value := range sc.result {
			s.vm.Heap().Release(value)
		}
		w, ok = s.raise(t, sc.err)
	case sc.returned:
		w.args[0], w.n = sc.result[0], 1
	case sc.expired:
		w, ok = s.raise(t, failure(Timeout))
	default:
		w, ok = s.raise(t, sc.exc)
	}
	if ok {
		s.ready = append(s.ready, w)
	}
}

// refuse is raise for a suspension whose args the scheduler took and gives up.
func (s *sched) refuse(t *task, args []types.Boxed, err error) (wake, bool) {
	for _, arg := range args {
		s.vm.Heap().Release(arg)
	}
	return s.raise(t, err)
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

// result is the values the root task returned, which the caller owns, or what
// ended the loop: a fault, the root scope's first error, and the release
// failures, joined, or the root's exception.
func (s *sched) result() ([]types.Boxed, error) {
	errs := s.failed
	if err := s.root.err; err != nil && !errors.Is(s.fault, err) && !errors.Is(err, s.fault) {
		errs = append([]error{err}, errs...)
	}
	if s.fault != nil {
		errs = append([]error{s.fault}, errs...)
	}
	switch {
	case len(errs) == 1:
		return nil, errs[0]
	case len(errs) > 1:
		return nil, errors.Join(errs...)
	case s.root.returned:
		return s.root.result, nil
	}
	return nil, s.root.exc
}

// split returns the release failures of vm that err joins, and the rest of err
// without a cancellation and the echo of done, the error of the ended context.
// whole reports that err is all rest, which then is err itself.
func split(vm *interp.Interpreter, err, done error) (failed, rest []error, whole bool) {
	for e := err; e != nil; e = errors.Unwrap(e) {
		if r, ok := e.(*interp.ReleaseError); ok && r.Of(vm) {
			return []error{r}, nil, false
		}
		if joined, ok := e.(interface{ Unwrap() []error }); ok {
			whole = true
			for _, each := range joined.Unwrap() {
				f, r, w := split(vm, each, done)
				failed, rest, whole = append(failed, f...), append(rest, r...), whole && w
			}
			if whole {
				rest = []error{err}
			}
			return failed, rest, whole
		}
	}
	if interp.ErrorCode(err) == Cancelled || done != nil && errors.Is(err, done) {
		return nil, nil, false
	}
	return nil, []error{err}, true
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
