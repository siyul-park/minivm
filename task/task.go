package task

import (
	"container/list"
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
	wait      wait
}

// wait is what a parked task waits on and the reference it holds there.
type wait struct {
	fut   *future
	timer *timer
	ref   types.Boxed
}

// Cancelled is the code of the exception a wait raises in a cancelled task.
// The codes below types.ErrorCodeUserBase are the runtime library's.
const (
	Cancelled types.ErrorCode = 1
)

// ErrDeadlock is the first error of a Run whose live tasks all wait on each
// other.
var ErrDeadlock = errors.New("task deadlock")

var (
	// Spawn starts a task over a continuation in the current task's scope and
	// returns its future. In a cancelled scope the future has already failed as
	// cancelled and the task never runs.
	Spawn = interp.NewHostFunction(&types.FunctionType{
		Params:  []types.Type{types.NewContinuationType(&types.FunctionType{Returns: []types.Type{types.TypeAny()}})},
		Returns: []types.Type{types.TypeAny()},
	}, spawn)

	// Cancel cancels the task of a future and the scopes it opened. It is
	// idempotent and does nothing to a task that has ended.
	Cancel = interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeAny()}}, cancel)
)

var messages = map[types.ErrorCode]string{
	Cancelled: "task cancelled",
}

// Program returns a program without code that exports the library: task.spawn
// and task.cancel as constants, task.await and task.sleep as tags, for
// program.Link.
func Program() *program.Program {
	b := program.NewBuilder()
	b.Export("task.spawn", instr.SpaceConst, b.Const(Spawn))
	b.Export("task.cancel", instr.SpaceConst, b.Const(Cancel))
	b.Export("task.await", instr.SpaceTag, b.Tag(Await))
	b.Export("task.sleep", instr.SpaceTag, b.Tag(Sleep))
	return b.MustBuild()
}

func spawn(i *interp.Interpreter, params, results []types.Boxed) error {
	s := of(i)
	if s == nil {
		return interp.ErrUnhandledTag
	}
	f := &future{}
	addr, err := i.Alloc(f)
	if err != nil {
		return err
	}
	f.addr = addr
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
	if !f.done {
		s.cancel(f.task)
	}
	return nil
}

// failure is the exception a task raises for code.
func failure(code types.ErrorCode) *types.Error {
	return types.NewError(code, messages[code], types.BoxedNull)
}
