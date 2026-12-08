package task

import (
	"context"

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

func submit(i *interp.Interpreter, params, results []types.Boxed) error {
	s := of(i)
	if s == nil || s.limit == 0 {
		return interp.ErrUnhandledTag
	}
	sc := s.cur.scope
	if sc.cancelled {
		f, err := newFuture(i)
		if err != nil {
			return err
		}
		f.done, f.err = true, failure(Cancelled)
		results[0] = types.BoxRef(f.addr)
		return nil
	}
	w := s.worker()
	dst := s.vm
	if w != nil {
		dst = w
	}
	cont, err := dst.Copy(s.vm, params[0])
	if err != nil {
		s.give(w)
		return err
	}
	f, err := newFuture(i)
	if err != nil {
		dst.Heap().Release(cont)
		s.give(w)
		return err
	}
	results[0] = types.BoxRef(f.addr)
	i.Heap().Inc(f.addr, 1)
	t := &task{fut: f}
	f.task = t
	sc.add(t)
	if w == nil {
		t.cont, t.wait = cont, wait{worker: true}
		s.queue = append(s.queue, t)
		return nil
	}
	s.start(t, w, cont)
	return nil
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
	c.vm.Reset()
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
// heap of the worker w, on a goroutine of its own. The owner cancels the task
// through t.stop.
func (s *sched) start(t *task, w *interp.Interpreter, cont types.Boxed) {
	quit, stop := context.WithCancel(context.Background())
	t.stop = stop
	launch(s, run(t.fut, w, cont, quit.Done()))
}

// run returns the work that runs the continuation cont on the worker w as the
// root task of a scheduler of its own, then tears that scheduler down, and
// reports the task's result, which lives in w's heap.
func run(f *future, w *interp.Interpreter, cont types.Boxed, quit <-chan struct{}) func(ctx context.Context) completion {
	return func(ctx context.Context) completion {
		ctx, halt := context.WithCancel(ctx)
		defer halt()
		ws := &sched{vm: w, base: ctx, inbox: make(chan completion), root: newScope(), quit: quit}
		root := &task{cont: cont, scope: ws.root}
		ws.root.add(root)
		ws.drive(root)
		halt()
		ws.wg.Wait()
		values, err := ws.result()
		var value types.Boxed
		if err == nil {
			value = values[0]
		}
		return completion{future: f, vm: w, value: value, err: err}
	}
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
