// Package task runs asynchronous tasks over continuations: a cooperative
// scheduler, scopes, channels, and blocking host work (docs/tasks.md).
package task

import (
	"container/heap"
	"context"
	"errors"
	"sync"
	"time"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

// Runtime runs a program's root task and every task it spawns on one
// Interpreter of a Pool.
type Runtime struct {
	pool *interp.Pool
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
	// those not yet received and wg those still running.
	inbox       chan completion
	outstanding int
	wg          sync.WaitGroup
	// fault stops the loop: the context's error or a failure of the scheduler's
	// own allocation.
	fault error
	// stuck reports that a deadlock was already broken once.
	stuck bool
}

// wake is a ready task and what resumes it: args, or exc thrown at its
// suspension. It owns what it carries.
type wake struct {
	task  *task
	args  []types.Boxed
	exc   types.Boxed
	throw bool
}

// key is the context key under which a Run reaches its scheduler.
type key struct{}

// New returns a runtime that runs each Run on an Interpreter of p.
func New(p *interp.Pool) *Runtime {
	return &Runtime{pool: p}
}

// Run runs the program's top-level code, which leaves the root task's
// cont[func() -> any], then every task until the root scope is empty. It
// returns the root scope's first error, else the root task's result, detached
// as Interpreter.Pop detaches, or its exception. Canceling ctx aborts the guest
// without running its finally bodies and returns ctx.Err().
func (r *Runtime) Run(ctx context.Context) (types.Value, error) {
	vm, err := r.pool.Get(ctx)
	if err != nil {
		return nil, err
	}
	defer r.pool.Put(vm)

	base, halt := context.WithCancel(ctx)
	defer halt()
	s := &sched{vm: vm, base: base, inbox: make(chan completion), root: newScope()}
	s.ctx = context.WithValue(base, key{}, s)
	if err := vm.Run(s.ctx); err != nil {
		return nil, err
	}
	root, err := s.start()
	if err != nil {
		return nil, err
	}
	s.ready = append(s.ready, wake{task: root})
	s.loop()
	halt()
	s.wg.Wait()
	return s.outcome()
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

// loop runs ready tasks, wakes due sleepers, and waits for the next timer until
// the root scope is empty or the Run faults.
func (s *sched) loop() {
	for s.fault == nil && s.root.tasks.Len() > 0 {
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
			s.cancelScope(tm.scope)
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
		wait := time.NewTimer(time.Until(s.timers.top().when))
		defer wait.Stop()
		due = wait.C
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
		s.cancelScope(s.root)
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
			values, tag, err = s.vm.Resume(s.ctx, t.cont, w.args...)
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
	s.reclaim(err)
	sc := t.scope
	if interp.ErrorCode(err) != Cancelled && sc.err == nil {
		sc.err = err
		s.cancelScope(sc)
	}
	if f := t.fut; f != nil {
		f.done, f.err = true, err
		f.settle(s)
	} else {
		sc.exc = err
	}
	s.exit(t)
}

// reclaim releases the heap slot of the exception err carries. The interpreter
// leaves the reference an uncaught exception held until Reset, which would
// exhaust a heap bounded by WithHeapLimit under many failures or cancellations.
func (s *sched) reclaim(err error) {
	var exc *types.Error
	if !errors.As(err, &exc) {
		return
	}
	h := s.vm.Heap()
	for addr := 1; addr < s.vm.HeapLen(); addr++ {
		if h.Alive(addr) && h.At(addr) == types.Value(exc) {
			h.Release(types.BoxRef(addr))
			return
		}
	}
}

// cancelScope cancels every task of sc, in spawn order.
func (s *sched) cancelScope(sc *scope) {
	sc.cancelled = true
	for e := sc.tasks.Front(); e != nil; e = e.Next() {
		s.cancel(e.Value.(*task))
	}
}

// cancel marks t cancelled and, when it waits, wakes it with Cancelled.
func (s *sched) cancel(t *task) {
	t.cancelled = true
	if t.child != nil {
		s.cancelScope(t.child)
	}
	if t.wait == (wait{}) || t.wait.join != nil {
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
	t.child, t.wait = nil, wait{}
	w, ok := wake{task: t, args: []types.Boxed{sc.result}}, true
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
	if value.Kind() != types.KindRef {
		return value.I64()
	}
	val, err := s.vm.Load(value.Ref())
	s.vm.Heap().Release(value)
	if wide, ok := val.(types.I64); err == nil && ok {
		return int64(wide)
	}
	return 0
}

// outcome is what Run returns once the loop ends.
func (s *sched) outcome() (types.Value, error) {
	switch {
	case s.fault != nil:
		return nil, s.fault
	case s.root.err != nil:
		return nil, s.root.err
	case s.root.returned:
		return s.detach(s.root.result)
	}
	return nil, s.root.exc
}

// detach releases the reference to value and returns what it held.
func (s *sched) detach(value types.Boxed) (types.Value, error) {
	if value.Kind() != types.KindRef {
		return types.Unbox(value), nil
	}
	val, err := s.vm.Load(value.Ref())
	if err != nil {
		return nil, err
	}
	return val, s.vm.Release(value.Ref())
}
