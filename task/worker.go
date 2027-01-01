package task

import (
	"context"
	"errors"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

// Submit starts a fresh continuation as a task of the current scope in a worker
// isolate and returns its future, as Spawn does. The worker gets a copy of the
// continuation made at the call (Interpreter.Copy), runs it in an interpreter
// of its own on a goroutine of its own, and hands its result back as a copy.
// It never waits: with every worker busy the task queues. Without workers it
// is interp.ErrUnhandledTag, and so it is inside a worker.
var Submit = interp.NewHostFunction(&types.FunctionType{
	Params:  []types.Type{body},
	Returns: []types.Type{types.TypeAny()},
}, submit)

func submit(i *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
	s := of(i)
	if s == nil || s.limit == 0 {
		return 0, nil, interp.ErrUnhandledTag
	}
	f, t, err := enlist(s, params[0])
	if err != nil {
		return 0, nil, err
	}
	if t == nil {
		results[0] = types.BoxRef(f.addr)
		return 1, nil, nil
	}
	w := s.worker()
	dst := s.vm
	if w != nil {
		dst = w
	}
	cont, err := dst.Copy(s.vm, params[0])
	if err != nil {
		s.give(w)
		s.exit(t)
		i.Heap().Release(types.BoxRef(f.addr))
		return 0, nil, err
	}
	results[0] = types.BoxRef(f.addr)
	if w == nil {
		t.cont, t.wait = cont, wait{worker: true}
		s.queue = append(s.queue, t)
		return 1, nil, nil
	}
	s.start(t, w, cont)
	return 1, nil, nil
}

// land ends the submitted task of c: it copies the worker's result into the
// owner's heap, recycles the worker, and finishes or fails the task.
func (s *sched) land(c completion) {
	t, err := c.future.task, c.err
	t.stop()
	var value types.Boxed
	if err == nil {
		value, err = s.vm.Copy(c.vm, c.value)
		c.vm.Heap().Release(c.value)
	}
	if failed := c.vm.Reset(); failed != nil {
		// The task may have been cancelled, which fails no scope.
		s.vm.Heap().Release(value)
		err = errors.Join(err, failed)
		t.scope.fail(s, err)
	}
	s.give(c.vm)
	if err != nil {
		s.fail(t, err)
	} else {
		s.finish(t, []types.Boxed{value})
	}
	s.dispatch()
}

// dispatch starts the queued tasks, in submit order, on idle workers.
func (s *sched) dispatch() {
	for len(s.queue) > 0 && s.fault == nil {
		w := s.worker()
		if w == nil {
			return
		}
		t := s.queue[0]
		s.queue = s.queue[1:]
		cont, err := w.Copy(s.vm, t.cont)
		s.vm.Heap().Release(t.cont)
		t.cont, t.wait = 0, wait{}
		if err != nil {
			s.give(w)
			s.fail(t, err)
			continue
		}
		s.start(t, w, cont)
	}
}

// start runs the submitted task t, whose continuation cont is already in the
// heap of the worker w, on a goroutine of its own, as the root task of a
// scheduler of its own that reports the task's result, which lives in w's heap.
// The owner cancels the task through t.stop.
func (s *sched) start(t *task, w *interp.Interpreter, cont types.Boxed) {
	quit, stop := context.WithCancel(context.Background())
	t.stop = stop
	launch(s, func(ctx context.Context) completion {
		// A Blocking body suspends with Await from Go, which the program need
		// not declare: one param and the handle.
		ws := &sched{vm: w, base: ctx, inbox: make(chan completion), root: newScope(), quit: quit.Done(), results: make([]types.Boxed, max(2, w.Breadth()+1))}
		values, err := ws.run(cont)
		var value types.Boxed
		if err == nil {
			value = values[0]
		}
		return completion{future: t.fut, vm: w, value: value, err: err}
	})
}

// worker returns an idle worker, borrowing one from the pool while fewer than
// limit are borrowed, or nil when every worker is busy.
func (s *sched) worker() *interp.Interpreter {
	if n := len(s.spare); n > 0 {
		w := s.spare[n-1]
		s.spare = s.spare[:n-1]
		return w
	}
	if len(s.workers) == s.limit {
		return nil
	}
	w, err := s.pool.Get(s.base)
	if err != nil {
		s.fault = err
		return nil
	}
	s.workers = append(s.workers, w)
	return w
}

// give returns the worker w, which got no task, to the idle workers.
func (s *sched) give(w *interp.Interpreter) {
	if w != nil {
		s.spare = append(s.spare, w)
	}
}
