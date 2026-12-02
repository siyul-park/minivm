package compile_test

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/types"
)

// newStub is a Machine factory for a Queue whose units never reach the
// backend: every unit here fails translation before Lower runs.
func newStub() compile.Machine { return stub{} }

// unlowerable is a Unit that fails Compile at translation, fast and without
// touching its Machine.
func unlowerable(address int) compile.Unit {
	return compile.Unit{Address: address, Function: &types.Function{}}
}

func TestNewQueue(t *testing.T) {
	t.Run("panics on a nil machine factory", func(t *testing.T) {
		require.Panics(t, func() { compile.NewQueue(nil, 1) })
	})

	t.Run("panics on fewer than one worker", func(t *testing.T) {
		require.Panics(t, func() { compile.NewQueue(newStub, 0) })
	})

	t.Run("builds no machine until a unit is submitted", func(t *testing.T) {
		var built atomic.Int64
		q := compile.NewQueue(func() compile.Machine { built.Add(1); return stub{} }, 2)
		require.Empty(t, q.Close())

		require.Zero(t, built.Load())
	})
}

func TestQueue_Submit(t *testing.T) {
	t.Run("refuses a second submit of the same address until drained", func(t *testing.T) {
		q := compile.NewQueue(newStub, 1)
		defer q.Close()

		require.True(t, q.Submit(unlowerable(1)))
		require.False(t, q.Submit(unlowerable(1)))

		poll(t, func() bool { return len(q.Drain()) == 1 })
		require.True(t, q.Submit(unlowerable(1)))
	})

	t.Run("refuses once the queue is closed", func(t *testing.T) {
		q := compile.NewQueue(newStub, 1)
		q.Close()

		require.False(t, q.Submit(unlowerable(1)))
	})
}

func TestQueue_Close(t *testing.T) {
	t.Run("refuses submits once closed", func(t *testing.T) {
		q := compile.NewQueue(newStub, 1)
		require.Empty(t, q.Close())

		require.False(t, q.Submit(unlowerable(2)))
		require.Empty(t, q.Close())
	})

	t.Run("returns without waiting for a unit not yet compiled", func(t *testing.T) {
		gate := make(chan struct{})
		defer close(gate)
		q := compile.NewQueue(func() compile.Machine { <-gate; return stub{} }, 1)
		require.True(t, q.Submit(unlowerable(1)))

		closed := make(chan []compile.Job, 1)
		go func() { closed <- q.Close() }()
		var jobs []compile.Job
		poll(t, func() bool {
			select {
			case jobs = <-closed:
				return true
			default:
				return false
			}
		})

		require.Empty(t, jobs)
		require.False(t, q.Submit(unlowerable(1)))
	})
}

func TestQueue_Drain(t *testing.T) {
	q := compile.NewQueue(newStub, 2)
	defer q.Close()

	require.True(t, q.Submit(unlowerable(1)))
	require.True(t, q.Submit(unlowerable(2)))

	var jobs []compile.Job
	poll(t, func() bool {
		jobs = append(jobs, q.Drain()...)
		return len(jobs) == 2
	})

	addresses := map[int]bool{}
	for _, j := range jobs {
		require.ErrorIs(t, j.Err, compile.ErrUnsupported)
		require.Nil(t, j.Code)
		addresses[j.Unit.Address] = true
	}
	require.Equal(t, map[int]bool{1: true, 2: true}, addresses)

	require.True(t, q.Submit(unlowerable(1)))
}

// poll runs cond on the calling goroutine until it holds, so Drain never runs
// after the case's deferred Close. It fails the test after a hang-guard
// deadline.
func poll(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			require.FailNow(t, "condition never satisfied")
		}
		time.Sleep(time.Millisecond)
	}
}
