package task

import (
	"container/list"

	"github.com/siyul-park/minivm/types"
)

// scope is the set of tasks that end together. Its first task's outcome is the
// scope's result, and the first error of any task fails it.
type scope struct {
	tasks     *list.List
	err       error
	cancelled bool
	// result is the first task's return value once returned; exc is the error
	// it ended with.
	result   types.Boxed
	returned bool
	exc      error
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
