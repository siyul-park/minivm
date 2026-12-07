package task

import (
	"container/heap"
	"time"

	"github.com/siyul-park/minivm/types"
)

// timers is a min-heap of timers by deadline, then by creation order. It
// implements heap.Interface.
type timers struct {
	items []*timer
	seq   uint64
}

// timer wakes its task at when. Timers fire in (when, seq) order.
type timer struct {
	when time.Time
	seq  uint64
	// task is the sleeper to wake; a deadline has the scope to expire instead.
	task  *task
	scope *scope
	index int
}

// Sleep suspends a task for a duration in nanoseconds. A duration of zero or
// less yields: the task resumes after every task that is ready.
var Sleep = &types.Tag{
	Name: "task.sleep",
	Type: &types.FunctionType{Params: []types.Type{types.TypeI64()}},
}

// Len returns the number of timers.
func (h *timers) Len() int {
	return len(h.items)
}

// Less orders by deadline, then creation.
func (h *timers) Less(a, b int) bool {
	x, y := h.items[a], h.items[b]
	if !x.when.Equal(y.when) {
		return x.when.Before(y.when)
	}
	return x.seq < y.seq
}

// Swap exchanges two timers.
func (h *timers) Swap(a, b int) {
	h.items[a], h.items[b] = h.items[b], h.items[a]
	h.items[a].index, h.items[b].index = a, b
}

// Push appends x, a *timer.
func (h *timers) Push(x any) {
	tm := x.(*timer)
	tm.index = len(h.items)
	h.items = append(h.items, tm)
}

// Pop removes the last timer.
func (h *timers) Pop() any {
	last := len(h.items) - 1
	tm := h.items[last]
	tm.index = -1
	h.items[last] = nil
	h.items = h.items[:last]
	return tm
}

// sleep serves Sleep for t.
func sleep(s *sched, t *task, args []types.Boxed) (wake, bool) {
	ns := s.i64(args[0])
	switch {
	case s.cancelled(t):
		return s.raise(t, failure(Cancelled))
	case ns <= 0:
		s.ready = append(s.ready, wake{task: t})
	default:
		t.wait = wait{timer: s.timers.add(now().Add(time.Duration(ns)), t, nil)}
	}
	return wake{}, false
}

// add schedules a wake of t, or the expiry of sc, at when.
func (h *timers) add(when time.Time, t *task, sc *scope) *timer {
	h.seq++
	tm := &timer{when: when, seq: h.seq, task: t, scope: sc}
	heap.Push(h, tm)
	return tm
}

// top returns the earliest timer.
func (h *timers) top() *timer {
	return h.items[0]
}

// now is the only clock the scheduler reads.
func now() time.Time {
	return time.Now()
}
