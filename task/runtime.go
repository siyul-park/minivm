// Package task runs asynchronous tasks over continuations: a cooperative
// scheduler, scopes, channels, and blocking host work (docs/tasks.md).
package task

import (
	"context"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

// Runtime runs a program's root task and every task it spawns on one
// Interpreter of a Pool.
type Runtime struct {
	pool *interp.Pool
}

// sched is the state of one Run: the owner goroutine's ready queue and the
// root task's outcome.
type sched struct {
	vm     *interp.Interpreter
	ctx    context.Context
	ready  []wake
	result types.Value
	err    error
}

// task is one continuation under the scheduler.
type task struct {
	cont types.Boxed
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
// cont[func() -> any], then every task until the root task ends. It returns the
// root task's result, detached as Interpreter.Pop detaches, or its exception.
// Canceling ctx aborts the guest without running its finally bodies and returns
// ctx.Err().
func (r *Runtime) Run(ctx context.Context) (types.Value, error) {
	vm, err := r.pool.Get(ctx)
	if err != nil {
		return nil, err
	}
	defer r.pool.Put(vm)

	s := &sched{vm: vm}
	s.ctx = context.WithValue(ctx, key{}, s)
	if err := vm.Run(s.ctx); err != nil {
		return nil, err
	}
	root, err := s.root()
	if err != nil {
		return nil, err
	}
	s.ready = append(s.ready, wake{task: root})
	for len(s.ready) > 0 && s.err == nil && s.result == nil {
		w := s.ready[0]
		s.ready = s.ready[1:]
		s.step(w)
	}
	if s.err != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return s.result, s.err
}

// root pops the continuation the top-level code left and checks it takes
// nothing and returns one value.
func (s *sched) root() (*task, error) {
	cont, err := s.vm.PopBoxed()
	if err != nil {
		return nil, interp.ErrTypeMismatch
	}
	if cont.Kind() == types.KindRef && s.vm.Heap().Alive(cont.Ref()) {
		if c, ok := s.vm.Heap().At(cont.Ref()).(*interp.Continuation); ok && len(c.Typ.Params) == 0 && len(c.Typ.Returns) == 1 {
			return &task{cont: cont}, nil
		}
	}
	s.vm.Heap().Release(cont)
	return nil, interp.ErrTypeMismatch
}

// step resumes w's task and acts on how it stops.
func (s *sched) step(w wake) {
	var values []types.Boxed
	var tag *types.Tag
	var err error
	if w.throw {
		values, tag, err = s.vm.Throw(s.ctx, w.task.cont, w.exc)
	} else {
		values, tag, err = s.vm.Resume(s.ctx, w.task.cont, w.args...)
	}
	switch {
	case err != nil:
		s.err = err
	case tag == nil:
		s.result, s.err = s.detach(values[0])
	default:
		for _, value := range values[:len(tag.Type.Params)] {
			s.vm.Heap().Release(value)
		}
		w.task.cont = values[len(tag.Type.Params)]
		s.throw(w.task, types.WrapError(interp.TrapCodeUnhandledTag, interp.ErrUnhandledTag))
	}
}

// throw makes t ready to resume by raising err at its suspension.
func (s *sched) throw(t *task, err *types.Error) {
	addr, allocErr := s.vm.Alloc(err)
	if allocErr != nil {
		s.err = allocErr
		return
	}
	s.ready = append(s.ready, wake{task: t, exc: types.BoxRef(addr), throw: true})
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
