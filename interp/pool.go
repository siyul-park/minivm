package interp

import (
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"

	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"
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

	shared *shared
	// tallies is what the interpreters share of each native entry.
	tallies  sync.Map
	sharedMu sync.Mutex

	mu       sync.RWMutex
	closed   bool
	closeErr error
}

// copier copies the values of src that one root reaches into dst. seen maps a
// copied address of src to the word dst holds for it, so a value shared or
// cyclic in src is shared or cyclic in dst; made lists the addresses of src
// that have a copy, in the order they are filled. The copier holds one
// reference to each copy until it ends.
type copier struct {
	dst, src *Interpreter
	seen     map[int]types.Boxed
	made     []int
	entries  []entry
}

// entry is one a copied map stores once every copy is filled, since a value
// reference key hashes by its content.
type entry struct {
	m          *types.Map
	key, value types.Boxed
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
// closed or already holds size idle Interpreters, i is closed instead. Close
// reports the first error of either.
func (p *Pool) Put(i *Interpreter) {
	if i == nil {
		return
	}
	p.keep(i.Reset())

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
			i, err := build(p.prog, p, p.opts...)
			if err != nil {
				p.live.Add(-1)
				return nil, err
			}
			return i, nil
		}
	}
}

func (p *Pool) drop(i *Interpreter) {
	p.keep(i.Close())
	p.live.Add(-1)
}

// keep records err for Close to report, unless it has an earlier one.
func (p *Pool) keep(err error) {
	if err == nil {
		return
	}
	p.sharedMu.Lock()
	defer p.sharedMu.Unlock()
	if p.closeErr == nil {
		p.closeErr = err
	}
}

// fill copies what the container at addr of src holds into its copy.
func (c *copier) fill(addr int) {
	h := &c.dst.heap
	d := h.At(c.seen[addr].Ref())
	switch v := c.src.heap.At(addr).(type) {
	case *types.Array:
		a := d.(*types.Array)
		for k := range v.Len() {
			a.SetIndex(k, c.word(v.Index(k)))
		}
	case *types.Struct:
		s := d.(*types.Struct)
		for k, f := range v.Typ.Fields {
			if f.Kind == types.KindRef {
				s.SetField(k, c.word(types.Boxed(v.Raw(k))))
			} else {
				s.SetRaw(k, v.Raw(k))
			}
		}
	case *types.Map:
		m := d.(*types.Map)
		v.Range(func(key, value types.Boxed) bool {
			c.entries = append(c.entries, entry{m, c.word(key), c.word(value)})
			return true
		})
	case *types.Closure:
		cl := d.(*types.Closure)
		fn := c.word(types.BoxRef(int(v.Fn)))
		h.Retain(fn)
		cl.Fn = types.Ref(fn.Ref())
		for k, u := range v.Upvals {
			u = c.word(u)
			h.Retain(u)
			cl.Upvals[k] = u
		}
	}
}

// word returns the word dst holds for w, a word of src: a scalar and null
// are the same word, a reference is one to the copy, by value when w is, lent:
// the copier holds one to each until the copy ends.
func (c *copier) word(w types.Boxed) types.Boxed {
	if w.Kind() != types.KindRef || w.Ref() == 0 {
		return w
	}
	addr := w.Ref()
	if d, ok := c.seen[addr]; ok {
		return like(d, w)
	}
	if !c.src.heap.Alive(addr) {
		panic(ErrSegmentationFault)
	}
	h := &c.dst.heap
	var d int
	switch v := c.src.heap.At(addr).(type) {
	case types.String, types.I64, types.TypedArray[bool], types.TypedArray[int8], types.TypedArray[int32], types.TypedArray[int64], types.TypedArray[float32], types.TypedArray[float64]:
		d = h.Add(types.Clone(v))
	case *types.Array:
		d = h.Add(types.NewArray(h, v.Typ, v.Len()))
	case *types.Struct:
		d = h.Add(types.NewStruct(h, v.Typ))
	case *types.Map:
		d = h.Add(types.NewMap(h, v.Typ, v.Len()))
	case *types.Closure:
		d = h.Add(types.NewClosure(h, v.Typ, 0, make([]types.Boxed, len(v.Upvals))...))
	case *Continuation:
		d = c.cont(v)
	case *types.Error, *HostArray, *HostStruct, *HostMap, types.Traceable, io.Closer:
		panic(ErrTypeMismatch)
	default:
		// An immutable or opaque value is shared as the same Go value: the
		// slot of dst that holds it, such as the constant of a function, else
		// a new slot over it.
		if aliasable(v) && h.Alive(addr) && h.At(addr) == v {
			h.Inc(addr, 1)
			d = addr
		} else if owner := c.dst.owner(v); owner >= 0 {
			h.Inc(owner, 1)
			d = owner
		} else {
			var err error
			if d, err = c.dst.Alloc(v); err != nil {
				panic(err)
			}
		}
	}
	out := types.BoxRef(d)
	c.seen[addr] = out
	c.made = append(c.made, addr)
	return like(out, w)
}

// cont returns dst's address of a fresh continuation over a copy of v's
// callee. A continuation that has run, a walker, and a host body are not
// copied.
func (c *copier) cont(v *Continuation) int {
	if v.state != fresh || v.held == 0 || v.cursor != nil {
		panic(ErrTypeMismatch)
	}
	return c.dst.heap.Add(over(c.dst, c.word(types.BoxRef(v.held))))
}

// like returns the reference ref as w is: by value or by pointer.
func like(ref, w types.Boxed) types.Boxed {
	if w.ByValue() {
		return ref.ToValue()
	}
	return ref
}
