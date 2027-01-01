package task

import (
	"container/list"
	"context"
	"errors"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"
)

// task is one continuation under the scheduler.
type task struct {
	cont      types.Boxed
	scope     *scope
	elem      *list.Element
	fut       *future
	cancelled bool
	// stop cancels a submitted task running in a worker: it ends the context
	// the worker's scheduler watches. It is nil for any other task.
	stop context.CancelFunc
	wait wait
}

// wait is what a parked task waits on and the reference it holds there.
type wait struct {
	fut   *future
	timer *timer
	ch    *channel
	ref   types.Boxed
	// join is the scope the opener waits for; cancellation does not wake it.
	join *scope
	// worker marks a submitted task that waits in the queue for a worker.
	worker bool
}

// Cancelled, Timeout, and Closed are the codes of the exceptions the runtime raises. The
// codes below types.ErrorCodeUserBase are the runtime library's.
const (
	Cancelled types.ErrorCode = 1
	Timeout   types.ErrorCode = 2
	Closed    types.ErrorCode = 3
)

// ErrDeadlock is the first error of a Run whose live tasks all wait on each
// other.
var ErrDeadlock = errors.New("task deadlock")

var (
	// Spawn starts a task over a continuation in the current task's scope and
	// returns its future. In a cancelled scope the future has already failed as
	// cancelled and the task never runs.
	Spawn = interp.NewHostFunction(&types.FunctionType{
		Params:  []types.Type{body},
		Returns: []types.Type{types.TypeAny()},
	}, spawn)

	// Cancel cancels the task of a future and the scopes it opened. It is
	// idempotent and does nothing to a task that has ended.
	Cancel = interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeAny()}}, cancel)
)

// body is the type of the continuation that starts a task.
var body = types.NewContinuationType(&types.FunctionType{Returns: []types.Type{types.TypeAny()}})

// Program returns a program without code that exports the library, for
// program.Link: task.spawn, task.cancel, task.submit, task.channel, and task.close as
// constants; task.await, task.sleep, task.scope, task.send, and task.recv as
// tags.
func Program() *program.Program {
	b := program.NewBuilder()
	b.Export("task.spawn", instr.SpaceConst, b.Const(Spawn))
	b.Export("task.cancel", instr.SpaceConst, b.Const(Cancel))
	b.Export("task.submit", instr.SpaceConst, b.Const(Submit))
	b.Export("task.await", instr.SpaceTag, b.Tag(Await))
	b.Export("task.sleep", instr.SpaceTag, b.Tag(Sleep))
	b.Export("task.scope", instr.SpaceTag, b.Tag(Scope))
	b.Export("task.channel", instr.SpaceConst, b.Const(Channel))
	b.Export("task.close", instr.SpaceConst, b.Const(Close))
	b.Export("task.send", instr.SpaceTag, b.Tag(Send))
	b.Export("task.recv", instr.SpaceTag, b.Tag(Recv))
	return b.MustBuild()
}

func spawn(i *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
	s := of(i)
	if s == nil {
		return 0, nil, interp.ErrUnhandledTag
	}
	f, t, err := enlist(s, params[0])
	if err != nil {
		return 0, nil, err
	}
	results[0] = types.BoxRef(f.addr)
	if t == nil {
		return 1, nil, nil
	}
	i.Heap().Retain(params[0])
	t.cont = params[0]
	s.ready = append(s.ready, wake{task: t})
	return 1, nil, nil
}

// enlist adds a task over the continuation cont to the current task's scope,
// as Spawn and Submit do, and returns its future, whose reference the caller
// owns, and the task, which holds one more. A scope that is cancelled gets a
// future that has failed as cancelled and no task. A continuation that does not
// return exactly one value is ErrTypeMismatch.
func enlist(s *sched, cont types.Boxed) (*future, *task, error) {
	if err := single(s.vm.Heap(), cont); err != nil {
		return nil, nil, err
	}
	f, err := newFuture(s.vm)
	if err != nil {
		return nil, nil, err
	}
	sc := s.cur.scope
	if sc.cancelled {
		f.done, f.err = true, failure(Cancelled)
		return f, nil, nil
	}
	s.vm.Heap().Inc(f.addr, 1)
	t := &task{fut: f}
	f.task = t
	sc.add(t)
	return f, t, nil
}

// single reports ErrTypeMismatch unless cont is a continuation that returns
// exactly one value, the shape every task's body has: its first task's result
// is the one value its future or scope hands on.
func single(h *types.Heap, cont types.Boxed) error {
	if cont.Kind() == types.KindRef && h.Alive(cont.Ref()) {
		if c, ok := h.At(cont.Ref()).(*interp.Continuation); ok && len(c.Typ.Returns) == 1 {
			return nil
		}
	}
	return interp.ErrTypeMismatch
}

func cancel(i *interp.Interpreter, params, _ []types.Boxed) (int, *types.Tag, error) {
	s := of(i)
	if s == nil {
		return 0, nil, interp.ErrUnhandledTag
	}
	f := deref[*future](i.Heap(), params[0])
	if f == nil {
		return 0, nil, interp.ErrTypeMismatch
	}
	if !f.done && f.task != nil {
		s.cancel(f.task)
	}
	return 0, nil, nil
}

// errorCode is interp.ErrorCode of err, but that errors joined to a cancellation
// are none: err then has the code of the first that is not one.
func errorCode(err error) types.ErrorCode {
	if code := interp.ErrorCode(err); code != Cancelled {
		return code
	}
	for e := err; e != nil; e = errors.Unwrap(e) {
		joined, ok := e.(interface{ Unwrap() []error })
		if !ok {
			continue
		}
		for _, each := range joined.Unwrap() {
			if code := errorCode(each); code != Cancelled {
				return code
			}
		}
	}
	return Cancelled
}

// failure is the exception a task raises for code.
func failure(code types.ErrorCode) *types.Error {
	var msg string
	switch code {
	case Cancelled:
		msg = "task cancelled"
	case Timeout:
		msg = "task timeout"
	case Closed:
		msg = "channel closed"
	}
	return types.WrapError(code, errors.New(msg))
}
