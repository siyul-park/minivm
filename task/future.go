package task

import (
	"context"
	"slices"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

// future is the guest's handle on a task's outcome. The task holds one
// reference to it until it ends; a waiter holds one while parked.
type future struct {
	addr    int
	done    bool
	value   types.Boxed
	err     error
	task    *task
	waiters []*task
	// out and stop belong to a future a Blocking function completes: its
	// returns, and the cancel of its context.
	out  []types.Value
	stop context.CancelFunc
}

// Await suspends a task until a future is done: it resumes with the future's
// value, or raises the error it failed with.
var Await = &types.Tag{
	Name: "task.await",
	Type: &types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeAny()}},
}

var _ types.Traceable = (*future)(nil)

// Kind returns the value kind.
func (f *future) Kind() types.Kind {
	return types.KindRef
}

// Type returns the value type.
func (f *future) Type() types.Type {
	return types.TypeAny()
}

// String returns a diagnostic form.
func (f *future) String() string {
	return "task.future"
}

// Refs reports the reference to the task's value.
func (f *future) Refs(dst []types.Ref) []types.Ref {
	if f.done && f.value.Kind() == types.KindRef {
		dst = append(dst, types.Ref(f.value.Ref()))
	}
	return dst
}

// await serves Await for t: it takes the future's reference, resumes t at once
// with a done future's outcome, and parks t on a pending one unless t is
// cancelled.
func await(s *sched, t *task, args []types.Boxed) (wake, bool) {
	f := futureOf(s.vm.Heap(), args[0])
	switch {
	case f == nil:
		s.vm.Heap().Release(args[0])
		return s.raise(t, interp.ErrTypeMismatch)
	case f.done:
		s.vm.Heap().Release(args[0])
		return f.result(s, t)
	case s.cancelled(t):
		if f.stop != nil {
			f.stop()
		}
		s.vm.Heap().Release(args[0])
		return s.raise(t, failure(Cancelled))
	}
	f.waiters = append(f.waiters, t)
	t.wait = wait{fut: f, ref: args[0]}
	return wake{}, false
}

// newFuture allocates a future whose reference the caller owns.
func newFuture(i *interp.Interpreter) (*future, error) {
	f := &future{}
	addr, err := i.Alloc(f)
	if err != nil {
		return nil, err
	}
	f.addr = addr
	return f, nil
}

// futureOf returns the future that value refers to, or nil.
func futureOf(h *types.Heap, value types.Boxed) *future {
	if value.Kind() != types.KindRef || !h.Alive(value.Ref()) {
		return nil
	}
	f, _ := h.At(value.Ref()).(*future)
	return f
}

// settle makes every task parked on the done future f ready with its outcome.
func (f *future) settle(s *sched) {
	for _, t := range f.waiters {
		s.vm.Heap().Release(t.wait.ref)
		t.wait = wait{}
		if w, ok := f.result(s, t); ok {
			s.ready = append(s.ready, w)
		}
	}
	f.waiters = nil
}

// result returns the wake that gives t the outcome of the done future f.
func (f *future) result(s *sched, t *task) (wake, bool) {
	if f.err != nil {
		return s.raise(t, f.err)
	}
	s.vm.Heap().Retain(f.value)
	return wake{task: t, args: [2]types.Boxed{f.value}, n: 1}, true
}

// remove takes t out of the tasks parked on f.
func (f *future) remove(t *task) {
	f.waiters = slices.DeleteFunc(f.waiters, func(w *task) bool { return w == t })
}
