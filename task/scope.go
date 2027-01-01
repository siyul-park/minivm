package task

import (
	"container/list"
	"time"

	"github.com/siyul-park/minivm/types"
)

// scope is the set of tasks that end together. Its first task's outcome is the
// scope's result, and the first error of any task fails it.
type scope struct {
	tasks     *list.List
	opener    *task
	timer     *timer
	err       error
	cancelled bool
	expired   bool
	// result is the first task's returns once returned, which the root scope's
	// task leaves in any number; exc is the error it ended with.
	result   []types.Boxed
	returned bool
	exc      error
}

// Scope suspends the current task, the opener, while it runs a continuation as
// the first task of a new scope with a deadline in nanoseconds. The opener
// resumes after every task of the scope has ended, with the first task's value,
// or raises the scope's failure.
//
// A deadline of zero is none; a negative one has passed, so the first task
// never runs. When the deadline passes the scope is cancelled. The join picks
// the first that applies: the scope's first error, the first task's value,
// Timeout when the deadline passed, the exception the first task ended with.
var Scope = &types.Tag{
	Name: "task.scope",
	Type: &types.FunctionType{Params: []types.Type{body, types.TypeI64()}, Returns: []types.Type{types.TypeAny()}},
}

// open serves Scope for t: it starts the first task of a new scope and parks t
// until the scope joins.
func (s *sched) open(t *task, args []types.Boxed) (wake, bool) {
	ns := s.i64(args[1])
	switch err := single(s.vm.Heap(), args[0]); {
	case err != nil:
		s.vm.Heap().Release(args[0])
		return s.raise(t, err)
	case s.cancelled(t):
		s.vm.Heap().Release(args[0])
		return s.raise(t, failure(Cancelled))
	case ns < 0:
		s.vm.Heap().Release(args[0])
		return s.raise(t, failure(Timeout))
	}
	sc := newScope()
	sc.opener = t
	first := &task{cont: args[0]}
	sc.add(first)
	if ns > 0 {
		sc.timer = s.timers.add(time.Now().Add(time.Duration(ns)), nil, sc)
	}
	t.wait = wait{join: sc}
	s.ready = append(s.ready, wake{task: first})
	return wake{}, false
}

func newScope() *scope {
	return &scope{tasks: list.New()}
}

// add makes t a live task of sc.
func (sc *scope) add(t *task) {
	t.scope, t.elem = sc, sc.tasks.PushBack(t)
}

// remove takes the ended task t out of sc.
func (sc *scope) remove(t *task) {
	sc.tasks.Remove(t.elem)
}

// fail ends sc with err, unless an earlier error did, and cancels its tasks.
func (sc *scope) fail(s *sched, err error) {
	if sc.err == nil {
		sc.err = err
		sc.cancel(s)
	}
}

// cancel cancels every task of sc, in spawn order.
func (sc *scope) cancel(s *sched) {
	sc.cancelled = true
	for e := sc.tasks.Front(); e != nil; e = e.Next() {
		s.cancel(e.Value.(*task))
	}
}
