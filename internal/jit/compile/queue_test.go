package compile_test

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/arm64"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/types"
)

// held is a Machine whose first Arch call, at the start of a compile, waits
// for gate after it closes entered.
type held struct {
	compile.Machine
	calls         *atomic.Int64
	entered, gate chan struct{}
}

// newStub is a Machine factory for a Queue whose units never reach the
// backend: every unit here fails translation before Lower runs.
func newStub() compile.Machine { return stub{} }

func (h held) Arch() asm.Arch {
	if h.calls.Add(1) == 1 {
		close(h.entered)
		<-h.gate
	}
	return arm64.New().Arch()
}

// unlowerable is a Unit that fails Compile at translation, fast and without
// touching its Machine.
func unlowerable(address int) compile.Unit {
	return compile.Unit{Address: address, Function: &types.Function{}}
}

func TestNewQueue(t *testing.T) {
	t.Run("panics on a nil machine factory", func(t *testing.T) {
		require.Panics(t, func() { compile.NewQueue(nil, 1, -1) })
	})

	t.Run("panics on fewer than one worker", func(t *testing.T) {
		require.Panics(t, func() { compile.NewQueue(newStub, 0, -1) })
	})

	t.Run("builds no machine until a unit is submitted", func(t *testing.T) {
		var built atomic.Int64
		q := compile.NewQueue(func() compile.Machine { built.Add(1); return stub{} }, 2, -1)
		require.Empty(t, q.Close())

		require.Zero(t, built.Load())
	})
}

func TestQueue_Submit(t *testing.T) {
	t.Run("refuses a second submit of the same address until drained", func(t *testing.T) {
		q := compile.NewQueue(newStub, 1, -1)
		defer q.Close()

		accepted, _ := q.Submit(unlowerable(1))
		require.True(t, accepted)
		accepted, _ = q.Submit(unlowerable(1))
		require.False(t, accepted)

		poll(t, func() bool { return len(q.Drain()) == 1 })
		accepted, _ = q.Submit(unlowerable(1))
		require.True(t, accepted)
	})

	t.Run("compiles in the caller when the waiting units fill the limit", func(t *testing.T) {
		tests := []struct {
			name           string
			limit, waiting int
			caller         bool
		}{
			{name: "no limit queues behind any number", limit: -1, waiting: 3},
			{name: "a limit of 0 has no place", limit: 0, caller: true},
			{name: "a limit of 1 has a place while nothing waits", limit: 1},
			{name: "a limit of 1 is full with one waiting", limit: 1, waiting: 1, caller: true},
			{name: "a limit of 2 has a place with one waiting", limit: 2, waiting: 1},
		}
		for _, tt := range tests {
			var built atomic.Int64
			gate := make(chan struct{})
			// The first machine is the worker's, which takes no unit before
			// gate opens; a limit of 0 starts no worker.
			q := compile.NewQueue(func() compile.Machine {
				if built.Add(1) == 1 && tt.limit != 0 {
					<-gate
				}
				return stub{}
			}, 1, tt.limit)
			for n := range tt.waiting {
				accepted, compiled := q.Submit(unlowerable(n + 1))
				require.True(t, accepted && !compiled, tt.name)
			}
			if tt.waiting > 0 {
				poll(t, func() bool { return built.Load() == 1 })
			}

			accepted, compiled := q.Submit(unlowerable(tt.waiting + 1))

			require.True(t, accepted, tt.name)
			require.Equal(t, tt.caller, compiled, tt.name)
			jobs := q.Drain()
			if tt.caller {
				require.Len(t, jobs, 1, tt.name)
				require.Equal(t, tt.waiting+1, jobs[0].Unit.Address, tt.name)
			} else {
				require.Empty(t, jobs, tt.name)
			}
			close(gate)
			q.Close()
		}
	})

	t.Run("does not count the unit being compiled as waiting", func(t *testing.T) {
		h := held{Machine: new(machine), calls: new(atomic.Int64), entered: make(chan struct{}), gate: make(chan struct{})}
		defer close(h.gate)
		q := compile.NewQueue(func() compile.Machine { return h }, 1, 1)
		defer q.Close()
		accepted, _ := q.Submit(compile.Unit{Address: 1, Function: noop(t), Tier: jit.Baseline})
		require.True(t, accepted)
		<-h.entered

		accepted, compiled := q.Submit(unlowerable(2))

		require.True(t, accepted)
		require.False(t, compiled)
	})

	t.Run("refuses once the queue is closed", func(t *testing.T) {
		q := compile.NewQueue(newStub, 1, -1)
		q.Close()

		accepted, _ := q.Submit(unlowerable(1))
		require.False(t, accepted)
	})
}

func TestQueue_Close(t *testing.T) {
	t.Run("refuses submits once closed", func(t *testing.T) {
		q := compile.NewQueue(newStub, 1, -1)
		require.Empty(t, q.Close())

		accepted, _ := q.Submit(unlowerable(2))
		require.False(t, accepted)
		require.Empty(t, q.Close())
	})

	t.Run("returns without waiting for a unit not yet compiled", func(t *testing.T) {
		gate := make(chan struct{})
		defer close(gate)
		q := compile.NewQueue(func() compile.Machine { <-gate; return stub{} }, 1, -1)
		accepted, _ := q.Submit(unlowerable(1))
		require.True(t, accepted)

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
		accepted, _ = q.Submit(unlowerable(1))
		require.False(t, accepted)
	})

	t.Run("drops the job of a caller still compiling", func(t *testing.T) {
		h := held{Machine: new(machine), calls: new(atomic.Int64), entered: make(chan struct{}), gate: make(chan struct{})}
		q := compile.NewQueue(func() compile.Machine { return h }, 1, 0)
		u := compile.Unit{Address: 1, Function: noop(t), Tier: jit.Baseline}
		done := make(chan bool, 1)
		go func() {
			_, compiled := q.Submit(u)
			done <- compiled
		}()
		<-h.entered

		require.Empty(t, q.Close())
		close(h.gate)

		require.False(t, <-done)
		require.Empty(t, q.Drain())
	})
}

func TestQueue_Drain(t *testing.T) {
	q := compile.NewQueue(newStub, 2, -1)
	defer q.Close()

	accepted, _ := q.Submit(unlowerable(1))
	require.True(t, accepted)
	accepted, _ = q.Submit(unlowerable(2))
	require.True(t, accepted)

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

	accepted, _ = q.Submit(unlowerable(1))
	require.True(t, accepted)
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
