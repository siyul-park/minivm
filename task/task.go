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

func spawn(i *interp.Interpreter, params, results []types.Boxed) error {
	s := of(i)
	if s == nil {
		return interp.ErrUnhandledTag
	}
	f, err := newFuture(i)
	if err != nil {
		return err
	}
	addr := f.addr
	results[0] = types.BoxRef(addr)
	sc := s.cur.scope
	if sc.cancelled {
		f.done, f.err = true, failure(Cancelled)
		return nil
	}
	i.Heap().Retain(params[0])
	i.Heap().Inc(addr, 1)
	t := &task{cont: params[0], fut: f}
	f.task = t
	sc.add(t)
	s.ready = append(s.ready, wake{task: t})
	return nil
}

func cancel(i *interp.Interpreter, params, _ []types.Boxed) error {
	s := of(i)
	if s == nil {
		return interp.ErrUnhandledTag
	}
	f := futureOf(i.Heap(), params[0])
	if f == nil {
		return interp.ErrTypeMismatch
	}
	if !f.done && f.task != nil {
		s.cancel(f.task)
	}
	return nil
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
	return types.NewError(code, msg, types.BoxedNull)
}
