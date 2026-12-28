package interp

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"sync/atomic"

	"github.com/siyul-park/minivm/internal/register"
	"github.com/siyul-park/minivm/program"
)

// Pool hands out Interpreter instances bound to a shared verified Program for
// use across goroutines. Each Interpreter owns its runtime state; callers must
// borrow one per goroutine via Get/Put or Run.
type Pool struct {
	prog *program.Program
	opts []Option
	size int

	idle chan *Interpreter
	live atomic.Int64

	shared   *shared
	sharedMu sync.Mutex

	mu       sync.RWMutex
	closed   bool
	closeErr error
}

// ErrPoolClosed is returned by Get once the pool is closed.
var ErrPoolClosed = errors.New("pool closed")

// NewPool builds a pool that lends up to size Interpreters constructed from
// prog with opts. It verifies and snapshots prog once, as New does, and returns
// the same errors; Interpreters share that snapshot. size <= 0 is normalized to
// 1. Interpreters are created lazily on Get.
func NewPool(prog *program.Program, size int, opts ...Option) (*Pool, error) {
	snap, err := program.Snapshot(prog)
	if err != nil {
		return nil, err
	}
	if size <= 0 {
		size = 1
	}
	return &Pool{
		prog: snap,
		opts: append([]Option(nil), opts...),
		size: size,
		idle: make(chan *Interpreter, size),
	}, nil
}

// Get returns an Interpreter ready for use. It reuses an idle one if available,
// otherwise creates a new one when below the size cap, otherwise blocks until
// another goroutine calls Put or ctx is canceled. Returns ErrPoolClosed once
// the pool is closed, and ErrHeapExhausted when the program's constants do not
// fit WithHeapLimit.
func (p *Pool) Get(ctx context.Context) (*Interpreter, error) {
	p.mu.RLock()
	if p.closed {
		p.mu.RUnlock()
		return nil, ErrPoolClosed
	}

	select {
	case i := <-p.idle:
		p.mu.RUnlock()
		return i, nil
	default:
	}

	i, err := p.grow()
	p.mu.RUnlock()
	if i != nil || err != nil {
		return i, err
	}

	select {
	case i, ok := <-p.idle:
		if !ok {
			return nil, ErrPoolClosed
		}
		return i, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Put returns i to the pool after resetting its runtime state. If the pool is
// closed or already holds size idle Interpreters, i is closed instead.
func (p *Pool) Put(i *Interpreter) {
	if i == nil {
		return
	}
	i.Reset()

	p.mu.RLock()
	defer p.mu.RUnlock()

	if p.closed {
		p.drop(i)
		return
	}

	select {
	case p.idle <- i:
	default:
		p.drop(i)
	}
}

// Close releases every idle Interpreter and prevents further Get/Put. Outstanding
// Interpreters are closed on their next Put. Close is idempotent; errors from
// individual Interpreter closures are aggregated via errors.Join.
func (p *Pool) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	close(p.idle)
	p.mu.Unlock()

	var errs []error
	for i := range p.idle {
		if err := i.Close(); err != nil {
			errs = append(errs, err)
		}
		p.live.Add(-1)
	}
	p.sharedMu.Lock()
	if p.shared != nil {
		errs = append(errs, p.shared.release())
		p.shared = nil
	}
	if p.closeErr != nil {
		errs = append(errs, p.closeErr)
	}
	p.sharedMu.Unlock()
	return errors.Join(errs...)
}

// Size returns the most Interpreters the pool lends at once.
func (p *Pool) Size() int {
	return p.size
}

// grow reserves a slot below the size cap and returns a fresh Interpreter, or
// nil when the cap is reached so the caller waits. A failed build gives its
// slot back.
func (p *Pool) grow() (*Interpreter, error) {
	for {
		live := p.live.Load()
		if live >= int64(p.size) {
			return nil, nil
		}
		if p.live.CompareAndSwap(live, live+1) {
			i, err := build(p.prog, p.opts...)
			if err != nil {
				p.live.Add(-1)
				return nil, err
			}
			i.pool = p
			p.share(i)
			return i, nil
		}
	}
}

// share adopts a matching interpreter JIT runtime into the pool. The pool owns
// its reference; a mismatched runtime stays private. Interpreters without JIT
// have no shared runtime.
func (p *Pool) share(i *Interpreter) {

	if i.attach() != nil {
		i.thaw(dormancy * register.Grain)
	}
	if i.jit == nil {
		return
	}
	p.sharedMu.Lock()
	defer p.sharedMu.Unlock()

	if p.shared == nil {
		p.shared = i.jit.policy.shared.retain()
		return
	}
	if !reflect.DeepEqual(i.jit.policy.shared.module, p.shared.module) {
		return
	}

	if err := i.jit.join(p.shared.retain()); err != nil && p.closeErr == nil {
		p.closeErr = err
	}
}

func (p *Pool) drop(i *Interpreter) {

	err := i.Close()
	p.sharedMu.Lock()
	if err != nil && p.closeErr == nil {
		p.closeErr = err
	}
	p.sharedMu.Unlock()
	p.live.Add(-1)
}
