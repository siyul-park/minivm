// Package interp executes verified programs and connects them to Go.
//
// Prefer the highest layer that fits; docs/host-integration.md owns the
// contracts:
//
//  1. Registry and the codec: Interpreter.Marshal and Interpreter.Unmarshal
//     convert plain Go values and funcs. A Go func becomes a VM function, and a
//     VM function becomes a typed Go func that takes a leading context.Context
//     and returns a trailing error.
//  2. HostFunction with types.Boxed, for hot paths that need no conversion.
//  3. Alloc, Retain, and Release, only to hold references across calls.
package interp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"slices"
	"unsafe"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/prof"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"
)

// Interpreter executes a program.
type Interpreter struct {
	// ctx is non-nil only while Run is executing and is cleared before Run returns.
	ctx context.Context
	// done is the current Run context's cancellation channel and has the same lifetime.
	done <-chan struct{}
	// hosts counts the HostFunction calls running; a call that panicked skips
	// its decrement, so Run clears the count when it returns.
	hosts int
	// closing counts the finalizers running. A Close is host code that may
	// write neither a local nor a global, but a host call may write globals,
	// so SetGlobal and calls into VM code need their own marker.
	closing  int
	hook     func(*Interpreter) error
	codec    Codec
	profiler *prof.Profiler
	samples  *prof.Collector
	jit      *engine
	// threshold is the JIT's WithThreshold setting, or -1 where the JIT
	// cannot run; attach builds native from it.
	threshold int
	// heat is the work an automatic JIT lets pass, dormant, before it wakes:
	// threaded code spends one at each frame entry and taken back edge, a Run
	// start dormancy/32 (spend). Zero once the JIT is live, fixed, or off.
	heat int
	// parked is the ip of the frame whose handler ran heat out, or whose
	// native code reached a tick it cannot run (due); the frame waits at ip
	// park so dispatch leaves its loop (unpark).
	parked int
	// due reports that the parked frame awaits a tick, which dispatch runs
	// before its next instruction.
	due    bool
	closed bool

	types       []types.Type
	constants   []types.Boxed
	globals     []types.Boxed
	globalTypes []types.Type
	instrs      [][]byte
	code        [][]func(*Interpreter)
	traps       [][]uint8
	zeros       [][]types.Boxed
	coros       []bool
	handlers    [][]instr.Handler
	module      *types.Function
	dynamic     map[int]bool

	frames []frame
	fr     *frame
	stack  []types.Boxed
	// heap is assigned once by build and never copied.
	heap   types.Heap
	source []types.Value
	owners map[types.Value]int

	// enc and dec are the scratch a host value converts through. A conversion
	// takes a pointer, so building one per field access would allocate on every
	// read; the interpreter executing the access owns it instead, which also
	// keeps a host value shared by pooled interpreters off a single encoder.
	enc Encoder
	dec Decoder

	// tail is the append-only byte buffer the most recent string.concat
	// published from. A join whose left operand ends exactly where tail ends
	// extends it and publishes a new ref over the longer prefix; bytes below any
	// published length are never rewritten, so every string already handed out
	// keeps its own content whatever its reference count.
	tail []byte

	fp int
	sp int
	// floor is the frame count below which frames stand for native
	// activations suspended under a call they made (engine.reenter): no handler
	// search crosses it, and a panic it does not catch above it unwinds to
	// their owner.
	floor int
	gas   int64

	tick int
	fuel int64
}

// Option configures an Interpreter or Pool at construction. Only the With
// constructors produce one, so callers can name and collect options without
// reaching the unexported state they configure.
type Option func(*option)

type frame struct {
	addr    int
	returns int

	code   []func(*Interpreter)
	upvals []types.Boxed

	ref     int
	release bool

	coro int

	ip int
	bp int
}

type option struct {
	hook     func(*Interpreter) error
	codec    Codec
	profiler *prof.Profiler

	frame     int
	stack     int
	heap      int
	maxHeap   int
	tick      int
	fuel      uint64
	threshold int
}

// park is the ip a frame waits at while the JIT wakes: past any code.
const park = math.MaxInt

// synthetic is the address of a frame enter runs its own code on. No function
// owns that code, so handler search, hooks, the profiler, call feedback, and
// traces pass over the frame.
const synthetic = -1

// negZeroF32 and negZeroF64 are the bit patterns of -0.0. A map key folds them
// onto +0.0 so both spellings of zero index one entry.
const (
	negZeroF32 = uint32(1) << 31
	negZeroF64 = uint64(1) << 63
)

// minHints is the fewest owner hints own keeps before it trims.
const minHints = 64

// calls is the code of a CALL over operands already on the stack. It is built
// once with a throwaway threader at package initialization: threaded[instr.CALL]
// is set by its composite literal, the init that follows fills only nil
// entries, and the handler reads nothing of the threader.
var calls = []func(*Interpreter){threaded[instr.CALL](&threader{})}

// peeks is the code that reads [coro] already on the stack as [value, done]
// without resuming it: DUP, CORO_VALUE, SWAP, and CORO_DONE read the value and
// the state off the handle and release it. Each handler is built with a
// throwaway threader, since none reads operands and each advances its frame's
// ip by its own width.
var peeks = []func(*Interpreter){
	threaded[instr.DUP](&threader{}),
	threaded[instr.CORO_VALUE](&threader{}),
	threaded[instr.SWAP](&threader{}),
	threaded[instr.CORO_DONE](&threader{}),
}

// resumes is the code of a RESUME over [coro, in] already on the stack that
// leaves [value, done]: RESUME hands control to the coroutine, which leaves its
// handle in place when it yields or returns, and peeks reads it.
var resumes = append([]func(*Interpreter){threaded[instr.RESUME](&threader{})}, peeks...)

// WithHook installs an execution hook. It runs at a tick in a function's code,
// never in the code Invoke or Resume runs to enter one.
func WithHook(fn func(*Interpreter) error) Option {
	return func(o *option) { o.hook = fn }
}

// WithCodec installs the codec Marshal, Unmarshal, and every host conversion
// run through. It defaults to NewRegistry(), so per-type registration is the
// normal way to customize conversion and replacing the codec is the escape
// hatch for a wholly different one.
func WithCodec(c Codec) Option {
	return func(o *option) { o.codec = c }
}

// WithProfiler attaches execution sampling to an interpreter.
func WithProfiler(p *prof.Profiler) Option {
	return func(o *option) { o.profiler = p }
}

// WithFrame sets initial frame capacity.
func WithFrame(val int) Option {
	return func(o *option) { o.frame = val }
}

// WithStack sets initial stack capacity.
func WithStack(val int) Option {
	return func(o *option) { o.stack = val }
}

// WithHeap sets initial heap capacity.
func WithHeap(val int) Option {
	return func(o *option) { o.heap = val }
}

// WithHeapLimit sets the heap limit.
func WithHeapLimit(val int) Option {
	return func(o *option) { o.maxHeap = val }
}

// WithTick sets the execution tick interval: instructions in threaded code,
// work units (back edges, calls, returns) in native code. A tick of 1 is
// exact execution: no fused or native code.
func WithTick(val int) Option {
	return func(o *option) { o.tick = val }
}

// WithFuel sets the execution fuel.
func WithFuel(val uint64) Option {
	return func(o *option) { o.fuel = val }
}

// WithThreshold sets when the JIT compiles. n == 0, the default, is automatic:
// the JIT starts once the program has done enough work to repay a compile and
// adapts its thresholds from runtime metrics. n > 0 compiles a
// *types.Function after n calls and a loop after n back edges. n < 0 disables
// the JIT. The JIT also requires a JIT backend for runtime.GOARCH (arm64 today) and a
// WithTick above 1.
func WithThreshold(n int) Option {
	return func(o *option) { o.threshold = n }
}

// MustNew is New for known-good programs, such as tests and fixtures. It
// panics if prog is rejected.
func MustNew(prog *program.Program, opts ...Option) *Interpreter {
	i, err := New(prog, opts...)
	if err != nil {
		panic(err)
	}
	return i
}

// New builds an interpreter for prog. It runs program.Snapshot(prog), a
// verified copy, so mutating prog afterward, including the bytecode of
// its function constants, does not change execution. A malformed program
// returns the *program.VerifyError, a nil prog returns program.ErrNil, and
// constants that do not fit WithHeapLimit return ErrHeapExhausted. The snapshot shares type objects with prog, such as
// Types and function signatures; they must not be mutated.
func New(prog *program.Program, opts ...Option) (*Interpreter, error) {
	snap, err := program.Snapshot(prog)
	if err != nil {
		return nil, err
	}
	return build(snap, opts...)
}

// Run executes the program until it returns or exits.
func (i *Interpreter) Run(ctx context.Context) (err error) {
	i.ctx = ctx
	i.done = nil
	if ctx != nil {
		i.done = ctx.Done()
	}
	if i.attach() != nil {
		i.spend(dormancy / 32)
	}
	for {

		caught, err := i.dispatch()
		if caught {
			continue
		}
		i.ctx = nil
		i.done = nil
		i.hosts = 0
		if i.jit != nil {
			// A panic out of native code skips the return that releases
			// the tcache; dispatch recovered it, so return it here.
			if i.jit.tcache.dirty {
				i.jit.tcache.flush(i)
			}
			i.jit.quiesce()
		}
		return err
	}
}

// Invoke calls fn with params. fn is borrowed; params are taken: a call it
// starts releases them with the stack, a refused one releases them here. The
// caller releases the returns. Outside Run it runs fn as the root of a Run;
// inside a host function it runs nested.
func (i *Interpreter) Invoke(ctx context.Context, fn types.Boxed, params ...types.Boxed) ([]types.Boxed, error) {
	target, ok := i.callable(fn)
	var typ *types.FunctionType
	if ok {
		typ, ok = target.Type().(*types.FunctionType)
	}
	ok = ok && len(params) == len(typ.Params)
	for idx := 0; ok && idx < len(params); idx++ {
		got, want := params[idx], typ.Params[idx]
		switch {
		case want.Equals(types.TypeAny()):
		case want.Kind() == types.KindRef && got.Kind() == types.KindRef:
			// A null fits any ref type; a live ref must hold a value of it.
			ok = got.Ref() == 0 || i.heap.Alive(got.Ref()) && verify(i.heap.At(got.Ref()), want) == nil
		case got.Kind() == want.Kind():
		case want.Kind() == types.KindI64 && got.Kind() == types.KindRef && i.heap.Alive(got.Ref()):
			// A wide i64 lives on the heap.
			_, ok = i.heap.At(got.Ref()).(types.I64)
		default:
			ok = false
		}
	}
	if !ok {
		for _, param := range params {
			i.heap.Release(param)
		}
		return nil, ErrTypeMismatch
	}
	i.heap.Inc(fn.Ref(), 1)
	return i.enter(ctx, calls, append(params[:len(params):len(params)], fn))
}

// Resume continues coro with in as the result of its pending YIELD; an
// iterator from MAP_ITER or STRING_ITER advances and discards in. coro is
// borrowed; in is taken; the caller releases value. done reports that the
// coroutine finished, and value is then its return. Outside Run it runs as the
// root of a Run; inside a host function it runs nested.
func (i *Interpreter) Resume(ctx context.Context, coro, in types.Boxed) (value types.Boxed, done bool, err error) {
	return i.drive(ctx, resumes, []types.Boxed{coro, in})
}

// Context returns the current execution context.
func (i *Interpreter) Context() context.Context {
	return i.ctx
}

// FP returns the current frame pointer.
func (i *Interpreter) FP() int {
	return i.fp
}

// Opcode returns the current opcode.
func (i *Interpreter) Opcode() (instr.Opcode, error) {
	fn, ip := i.Func(), i.IP()
	if fn < 0 || fn >= len(i.instrs) || ip < 0 || ip >= len(i.instrs[fn]) {
		return 0, ErrSegmentationFault
	}
	return instr.Opcode(i.instrs[fn][ip]), nil
}

// Func returns the current function address; it is -1 while Invoke or Resume
// runs its own code rather than a function's.
func (i *Interpreter) Func() int {
	return i.fr.addr
}

// IP returns the current instruction pointer.
func (i *Interpreter) IP() int {
	return i.fr.ip
}

// Frame returns an active frame by depth; fn is -1 for a frame Invoke or Resume
// runs its own code on.
func (i *Interpreter) Frame(n int) (fn, ip int, err error) {
	if n < 0 || n >= i.fp {
		return 0, 0, ErrFrameUnderflow
	}
	f := i.apparent(i.fp - 1 - n)
	return f.Func, f.IP, nil
}

// Const borrows the constant at idx; the constant pool keeps its reference.
func (i *Interpreter) Const(idx int) (types.Boxed, error) {
	if idx < 0 || idx >= len(i.constants) {
		return 0, ErrSegmentationFault
	}
	return i.constants[idx], nil
}

// Global borrows the global at idx; the slot keeps its reference.
func (i *Interpreter) Global(idx int) (types.Boxed, error) {
	if idx < 0 || idx >= len(i.globals) {
		return 0, ErrSegmentationFault
	}
	return i.globals[idx], nil
}

// SetGlobal transfers a different KindRef val to global slot idx and releases the
// reference the slot held: the caller MUST NOT release val afterward, and
// retains first to keep an independent reference. Reassigning the current value
// is a no-op that leaves the caller's ownership unchanged. A finalizer, a
// value's Close, MUST NOT write a global: SetGlobal returns ErrHostCall until
// it returns.
func (i *Interpreter) SetGlobal(idx int, val types.Boxed) error {
	if i.closing > 0 {
		return ErrHostCall
	}
	if idx < 0 || idx >= len(i.globals) {
		return ErrSegmentationFault
	}
	actual := val.Type()
	if val.Kind() == types.KindRef {
		if !i.heap.Alive(val.Ref()) {
			return ErrSegmentationFault
		}
		actual = i.heap.At(val.Ref()).Type()
	}
	if !i.globalTypes[idx].Cast(actual) {
		return ErrTypeMismatch
	}
	old := i.globals[idx]
	if old == val {
		return nil
	}
	i.globals[idx] = val
	if old.Kind() == types.KindRef {
		i.heap.Dec(old.Ref())
	}
	return nil
}

// Local borrows the local at idx; the slot keeps its reference.
func (i *Interpreter) Local(idx int) (types.Boxed, error) {
	f := i.fr
	addr := f.bp + idx
	if addr < 0 || addr >= i.sp {
		return 0, ErrSegmentationFault
	}
	return i.stack[addr], nil
}

// SetLocal transfers a different KindRef val to local slot idx and releases the
// reference the slot held: the caller MUST NOT release val afterward, and
// retains first to keep an independent reference. Reassigning the current value
// is a no-op that leaves the caller's ownership unchanged. A host function
// running under Run MUST NOT write its caller's locals: SetLocal returns
// ErrHostCall until the call returns.
func (i *Interpreter) SetLocal(idx int, val types.Boxed) error {
	if i.hosts > 0 {
		return ErrHostCall
	}
	f := i.fr
	addr := f.bp + idx
	if addr < 0 || addr >= i.sp {
		return ErrSegmentationFault
	}
	if val.Kind() == types.KindRef && !i.heap.Alive(val.Ref()) {
		return ErrSegmentationFault
	}
	old := i.stack[addr]
	if old == val {
		return nil
	}
	i.stack[addr] = val
	if old.Kind() == types.KindRef {
		i.heap.Dec(old.Ref())
	}
	return nil
}

// Load borrows the heap value at addr: the reference count is unchanged, so the
// value stays valid only while the caller or the VM holds a reference to it.
func (i *Interpreter) Load(addr int) (types.Value, error) {
	if !i.heap.Alive(addr) {
		return nil, ErrSegmentationFault
	}
	val := i.heap.At(addr)
	i.own(addr, val)
	return val, nil
}

// Store transfers a concrete val to the slot at addr and releases the value it
// replaces. val MUST NOT already be VM-owned; a heap ref is accepted only when
// it already names addr. A slot keeps its representation for its lifetime: val
// must have the Go type and declared type of the value it replaces, else Store
// returns ErrTypeMismatch. A scalar cell and a String are immutable, so Store
// refuses to replace one: native code reads a cell's scalar once, and a map
// keys a string by its cell.
func (i *Interpreter) Store(addr int, val types.Value) (err error) {
	defer i.guard(&err)
	if !i.heap.Alive(addr) {
		return ErrSegmentationFault
	}
	ref, alias := 0, false
	switch v := val.(type) {
	case types.Boxed:
		if v.Kind() == types.KindRef {
			ref, alias = v.Ref(), true
		} else {
			val = types.Unbox(v)
		}
	case types.Ref:
		ref, alias = int(v), true
	}
	if alias {
		if !i.heap.Alive(ref) {
			return ErrSegmentationFault
		}
		if ref == addr {
			return nil
		}
		return ErrTypeMismatch
	}
	if owner := i.owner(val); owner >= 0 {
		if owner == addr {
			return nil
		}
		return ErrTypeMismatch
	}
	old := i.heap.At(addr)
	switch old.(type) {
	case *types.Function, *types.Closure, *coroutine, types.String,
		types.I1, types.I8, types.I32, types.I64, types.F32, types.F64:
		return ErrTypeMismatch
	}
	if reflect.TypeOf(old) != reflect.TypeOf(val) || !old.Type().Equals(val.Type()) {
		return ErrTypeMismatch
	}
	if !i.heap.Adopt(val) {
		return ErrTypeMismatch
	}
	i.heap.Set(addr, val)
	i.own(addr, val)
	i.heap.Dispose(addr, old)
	if fn, ok := val.(*types.Function); ok {
		i.bind(addr, fn, true)
	}
	return nil
}

// Alloc transfers a concrete val to a new heap slot and returns the one
// reference the caller owns, which the caller MUST release or hand to the VM.
// val MUST NOT already be VM-owned. Given an existing heap ref, Alloc adds one
// owner to it instead.
func (i *Interpreter) Alloc(val types.Value) (addr int, err error) {
	defer i.guard(&err)
	switch v := val.(type) {
	case types.Boxed:
		if v.Kind() == types.KindRef {
			addr = v.Ref()
			if !i.heap.Alive(addr) {
				return 0, ErrSegmentationFault
			}
			i.heap.Inc(addr, 1)
			return addr, nil
		}
		val = types.Unbox(v)
	case types.Ref:
		addr = int(v)
		if !i.heap.Alive(addr) {
			return 0, ErrSegmentationFault
		}
		i.heap.Inc(addr, 1)
		return addr, nil
	}
	if i.owner(val) >= 0 || !i.heap.Adopt(val) {
		return 0, ErrTypeMismatch
	}
	addr = i.heap.Add(val)
	i.own(addr, val)
	if fn, ok := val.(*types.Function); ok {
		i.bind(addr, fn, true)
	}
	return addr, nil
}

// Retain retains addr for the caller, who owns the added reference and MUST
// release it or hand it to the VM.
func (i *Interpreter) Retain(addr int) (types.Value, error) {
	if !i.heap.Alive(addr) {
		return nil, ErrSegmentationFault
	}
	i.heap.Inc(addr, 1)
	val := i.heap.At(addr)
	i.own(addr, val)
	return val, nil
}

// Release releases one reference the caller owns; the value is reclaimed with
// its last reference.
func (i *Interpreter) Release(addr int) error {
	if !i.heap.Alive(addr) {
		return ErrSegmentationFault
	}
	i.heap.Dec(addr)
	return nil
}

// RefCount returns the live reference count for the heap value at addr, or
// ErrSegmentationFault if addr does not name a live value. An embedder that
// passes references across the host boundary with Retain and Release has no
// other way to verify that the two stayed balanced.
func (i *Interpreter) RefCount(addr int) (int, error) {
	if !i.heap.Alive(addr) {
		return 0, ErrSegmentationFault
	}
	return i.heap.Count(addr), nil
}

// HeapLen returns one past the highest heap address the interpreter has
// allocated, so an embedder can walk live addresses with RefCount or Load.
// It bounds a scan; it is not a count of live values, because released slots
// stay in range until they are reused, and it is not the backing array's
// capacity, which runs ahead of it. Watching it grow against WithHeapLimit is
// the only way to observe memory pressure before allocation fails.
func (i *Interpreter) HeapLen() int {
	return i.heap.Len()
}

// Heap returns the interpreter's heap, whose unchecked methods are for the
// runtime that owns it: Alloc, Load, Retain, and Release validate addresses
// for the host.
func (i *Interpreter) Heap() *types.Heap {
	return &i.heap
}

// Push transfers val to the operand stack. The reference of a heap ref val
// moves into the stack, so the caller MUST NOT release it afterward; retain
// first to keep an independent reference.
func (i *Interpreter) Push(val types.Value) (err error) {
	defer i.guard(&err)
	if i.sp == len(i.stack) {
		return ErrStackOverflow
	}
	if i.owner(val) >= 0 || !i.heap.Adopt(val) {
		return ErrTypeMismatch
	}
	boxed := i.box(val)
	if boxed.Kind() == types.KindRef {
		i.own(boxed.Ref(), val)
	}
	i.stack[i.sp] = boxed
	i.sp++
	return nil
}

// Pop releases the stack's reference to the top value and returns the detached
// value. The heap refs a value holds are released with its last reference, so
// read them before Pop or keep them alive with Retain.
func (i *Interpreter) Pop() (types.Value, error) {
	if i.sp == 0 {
		return nil, ErrStackUnderflow
	}
	i.sp--
	boxed := i.stack[i.sp]
	val := i.unbox(boxed)
	if boxed.Kind() == types.KindRef {
		i.own(boxed.Ref(), val)
	}
	return val, nil
}

// PopBoxed transfers the stack word's reference to the caller without
// allocating; the caller MUST release a KindRef result or hand it to the VM.
func (i *Interpreter) PopBoxed() (types.Boxed, error) {
	if i.sp == 0 {
		return 0, ErrStackUnderflow
	}
	i.sp--
	return i.stack[i.sp], nil
}

// Peek returns the raw NaN-boxed value at position n from the top of the stack
// (n=0 is TOS) without consuming it or modifying reference counts.
func (i *Interpreter) Peek(n int) (types.Boxed, error) {
	if n < 0 || i.sp <= n {
		return 0, ErrStackUnderflow
	}
	return i.stack[i.sp-1-n], nil
}

// Len returns the operand stack length.
func (i *Interpreter) Len() int {
	return i.sp
}

// Flush publishes the interpreter's pending execution samples into the
// attached profiler without closing the interpreter. It has no observable
// effect when no profiler is attached (see WithProfiler).
func (i *Interpreter) Flush() {
	i.flush()
}

// Reset restores the initial interpreter state.
func (i *Interpreter) Reset() {
	i.heap.Reset()
	// Drop every frame above the module's and return it to its first
	// instruction with its locals zeroed.
	for i.fp > 1 {
		i.fp--
		i.frames[i.fp] = frame{}
	}
	i.sp = 0
	f := &i.frames[i.fp-1]
	f.addr = 0
	f.ref = 0
	f.release = false
	f.bp = i.sp
	f.ip = 0
	f.returns = 0
	f.code = i.code[0]
	f.upvals = nil
	i.fr = f
	if locals := len(i.zeros[0]); locals > 0 {
		copy(i.stack[i.sp:i.sp+locals], i.zeros[0])
		i.sp += locals
	}

	i.gas = i.fuel

	// Constants reload from the program into the same addresses, so no
	// mutable constant keeps a ref into the freed dynamic region.
	i.tail = nil
	i.load(i.source)

	i.seed()
}

// Marshal transfers the heap refs of the returned value to the caller, which
// MUST hand the value to Push, Alloc, or Store, or drop it with Alloc then
// Release. See Registry.Marshal.
func (i *Interpreter) Marshal(v any) (val types.Value, err error) {
	defer i.guard(&err)
	return i.codec.Marshal(i, v)
}

// Unmarshal borrows v. See Registry.Unmarshal.
func (i *Interpreter) Unmarshal(v types.Value, dst any) (err error) {
	defer i.guard(&err)
	return i.codec.Unmarshal(i, v, dst)
}

// Close releases interpreter-owned resources and is idempotent.
func (i *Interpreter) Close() error {
	if i.closed {
		return nil
	}
	i.flush()
	i.Reset()
	i.heap.Drain()
	i.closed = true
	if i.jit == nil {
		return nil
	}
	return i.jit.close()
}

// build constructs an interpreter that owns prog, which the caller has
// verified and no one else mutates.
func build(prog *program.Program, opts ...Option) (*Interpreter, error) {
	opt := option{
		frame: 128,
		stack: 1024,
		heap:  128,
		tick:  128,
	}
	for _, o := range opts {
		o(&opt)
	}

	// Raise each capacity below its minimum to that minimum.
	opt.frame = max(opt.frame, 1)
	opt.stack = max(opt.stack, 1)
	opt.heap = max(opt.heap, 0)
	opt.tick = max(opt.tick, 1)

	activeCodec := opt.codec
	if activeCodec == nil {
		activeCodec = NewRegistry()
	}
	samples := prof.NewCollector()

	var fuel int64 = -1
	if opt.fuel > 0 {
		ticks := (opt.fuel-1)/uint64(opt.tick) + 1
		fuel = int64(min(ticks, 1<<63-1))
	}

	i := &Interpreter{
		hook:        opt.hook,
		codec:       activeCodec,
		profiler:    opt.profiler,
		samples:     samples,
		types:       prog.Types,
		source:      prog.Constants,
		globals:     make([]types.Boxed, len(prog.Globals)),
		globalTypes: prog.Globals,
		instrs:      make([][]byte, len(prog.Constants)+1),
		code:        make([][]func(*Interpreter), len(prog.Constants)+1),
		traps:       make([][]uint8, len(prog.Constants)+1),
		zeros:       make([][]types.Boxed, len(prog.Constants)+1),
		coros:       make([]bool, len(prog.Constants)+1),
		handlers:    make([][]instr.Handler, len(prog.Constants)+1),
		dynamic:     map[int]bool{},
		frames:      make([]frame, opt.frame),
		stack:       make([]types.Boxed, opt.stack),
		owners:      make(map[types.Value]int),
		tick:        opt.tick,
		fuel:        fuel,
		gas:         fuel,
	}
	i.heap = *types.NewHeap(opt.heap, opt.maxHeap, types.Hooks{
		Exhaust: func() {
			if i.jit != nil && i.jit.tcache.flush(i) {
				return
			}
			panic(ErrHeapExhausted)
		},
		Fault:    func() { panic(ErrSegmentationFault) },
		Finalize: i.finalize,
		Collect: func(slots, _ int) {
			metric(i, "vm_gc_cycles_total", 1)
			metric(i, "vm_gc_slots_total", float64(slots))
		},
	})
	if err := i.preload(prog.Constants); err != nil {
		return nil, err
	}

	i.module = &types.Function{Typ: &types.FunctionType{}, Locals: prog.Locals, Code: prog.Code, Handlers: prog.Handlers}
	i.instrs[0] = prog.Code
	i.zeros[0] = types.Zeros(prog.Locals)
	i.handlers[0] = prog.Handlers
	i.coros[0] = instr.Contains(i.module.Code, instr.YIELD)

	i.seed()

	i.code[0], i.traps[0] = i.compile(i.module, i.tick == 1)

	// Functions nested in array, map, or struct constants live in the constant
	// region too, so the region is scanned rather than the top-level list.
	for addr := 1; addr < i.heap.Len(); addr++ {
		if fn, ok := i.heap.At(addr).(*types.Function); ok {
			i.bind(addr, fn, false)
		}
	}

	i.frames[0].code = i.code[0]
	i.frames[0].bp = i.sp
	if locals := len(i.zeros[0]); locals > 0 {
		copy(i.stack[i.sp:i.sp+locals], i.zeros[0])
		i.sp += locals
	}
	i.fp = 1
	i.fr = &i.frames[0]
	i.heap.Inc(0, 1)

	i.threshold = -1
	if jitEnabled(opt) {
		i.threshold = opt.threshold
		if opt.threshold == 0 {
			i.heat = dormancy
		}
	}

	return i, nil
}

func (i *Interpreter) callable(val types.Value) (types.Value, bool) {
	val, _ = i.resolve(val)
	switch val.(type) {
	case *types.Function, *types.Closure, *HostFunction:
		return val, true
	default:
		return nil, false
	}
}

// resolve returns the heap value val names and its address, which is -1 when val
// is not a heap ref. A ref to nothing alive resolves to nil. It leaves the owner
// hints alone: only the host boundary that hands a pointer on needs one.
func (i *Interpreter) resolve(val types.Value) (types.Value, int) {
	boxed, ok := val.(types.Boxed)
	if !ok {
		return val, -1
	}
	if boxed.Kind() != types.KindRef || !i.heap.Alive(boxed.Ref()) {
		return nil, -1
	}
	return i.heap.At(boxed.Ref()), boxed.Ref()
}

// drive runs code over operands, whose first is a coroutine or iterator that
// code consumes, and returns the [value, done] it leaves. The handle is
// borrowed, so drive takes the reference code consumes; a call that does not
// start releases the rest of the operands, as enter does.
func (i *Interpreter) drive(ctx context.Context, code []func(*Interpreter), operands []types.Boxed) (value types.Boxed, done bool, err error) {
	coro := operands[0]
	if coro.Kind() == types.KindRef && !i.heap.Alive(coro.Ref()) {
		for _, operand := range operands[1:] {
			i.heap.Release(operand)
		}
		return 0, false, ErrTypeMismatch
	}
	i.heap.Retain(coro)
	returns, err := i.enter(ctx, code, operands)
	if err != nil {
		return 0, false, err
	}
	return returns[0], returns[1].Bool(), nil
}

// enter runs code over operands pushed on the stack on a synthetic frame.
// Inside a running host function the frame goes above the running one and the
// code runs nested on the same interpreter; outside Run the frame replaces the
// module's in slot 0 until the code, run as the root of a Run, returns. Inside
// a finalizer it is ErrHostCall, since VM code may write a global, and any
// other call during Run is ErrInterpreterBusy.
//
// enter takes operands: a call it starts releases them with the stack, and a
// refused one releases them here.
func (i *Interpreter) enter(ctx context.Context, code []func(*Interpreter), operands []types.Boxed) (returns []types.Boxed, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	nested := i.ctx != nil
	base := i.sp

	switch {
	case i.closing > 0:
		err = ErrHostCall
	case nested && i.hosts == 0 || !nested && i.fp != 1:
		err = ErrInterpreterBusy
	case nested && i.fp == len(i.frames):
		err = ErrFrameOverflow
	case base+len(operands) > len(i.stack):
		err = ErrStackOverflow
	}
	if err != nil {
		for _, operand := range operands {
			i.heap.Release(operand)
		}
		return nil, err
	}

	copy(i.stack[base:], operands)
	i.sp = base + len(operands)
	if nested {
		return i.nest(ctx, base, code)
	}

	saved := *i.fr
	defer func() {
		if err != nil {
			for i.fp > 1 {
				i.discard(&i.frames[i.fp-1])
				i.fp--
			}
			for _, value := range i.stack[base:i.sp] {
				i.heap.Release(value)
			}
		}
		i.sp = base
		i.fr = &i.frames[0]
		*i.fr = saved
	}()

	*i.fr = frame{addr: synthetic, code: code, bp: base}
	if err = i.Run(ctx); err != nil {
		return nil, err
	}
	returns = append([]types.Boxed(nil), i.stack[base:i.sp]...)
	return returns, nil
}

// nest runs code over the operands pushed at base on a synthetic frame above
// the running one. The floor keeps handler search and the
// dispatch recover inside the call, so a fault comes back as err and the
// interpreter returns to the state the host function saw.
func (i *Interpreter) nest(ctx context.Context, base int, code []func(*Interpreter)) (returns []types.Boxed, err error) {
	fr, fp, floor, hosts, outer, done, saved := i.fr, i.fp, i.floor, i.hosts, i.ctx, i.done, i.frames[i.fp]
	i.frames[fp] = frame{addr: synthetic, code: code, bp: base}
	i.fr, i.fp, i.floor, i.hosts = &i.frames[fp], fp+1, fp+1, 0
	i.ctx, i.done = ctx, ctx.Done()

	fault, err := dispatch(i)
	if fault != nil {
		err = i.fault(fault)
	}
	if err != nil {
		for i.fp > fp+1 {
			i.discard(&i.frames[i.fp-1])
			i.fp--
		}
		for _, value := range i.stack[base:i.sp] {
			i.heap.Release(value)
		}
	} else {
		returns = append([]types.Boxed(nil), i.stack[base:i.sp]...)
	}
	i.sp = base
	i.fr, i.fp, i.floor, i.hosts, i.ctx, i.done, i.frames[fp] = fr, fp, floor, hosts, outer, done, saved
	return returns, err
}

// dispatch runs the threaded loop until the frame ends, a safepoint stops it, or
// a panic unwinds it. Its recover delivers a yield, lands a catchable throw/trap
// on a guest handler (reported via caught so Run re-enters here), or wraps an
// uncatchable failure as a RuntimeError. The loop body is the interpreter's hot
// path and is intentionally kept identical regardless of exception support.
func (i *Interpreter) dispatch() (caught bool, err error) {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(error); ok && errors.Is(e, errYield) {
				err = ErrYield
				return
			}
			r = i.locate(r)
			if i.handle(r) {
				// Only the panicking host can still be counted: nest saves
				// and clears the count per level, and handlers do not cross it.
				i.hosts = 0
				caught = true
				return
			}
			if i.floor > 0 {
				if e, ok := r.(error); ok {
					r = trapped{err: e}
				}
				panic(r)
			}
			err = i.fault(r)
		}
	}()

	f := i.fr
	code := f.code

	if i.done == nil && !i.metered() {
		for {
			for f.ip < len(code) {
				code[f.ip](i)
				f = i.fr
				code = f.code
			}
			if f.ip != park {
				return false, nil
			}
			i.unpark()
		}
	}

	tick := i.tick

	for {
		for f.ip < len(code) {
			tick--
			if tick == 0 {
				tick = i.tick
				if err := i.safepoint(); err != nil {
					return false, err
				}
			}

			code[f.ip](i)

			f = i.fr
			code = f.code
		}
		if f.ip != park {
			return false, nil
		}
		if i.unpark() {
			tick = 1
		}
	}
}

// metered reports whether a tick has work beyond cancellation: fuel, a hook,
// or a profiler.
func (i *Interpreter) metered() bool {
	return i.gas >= 0 || i.hook != nil || i.profiler != nil
}

// safepoint runs per-tick interpreter coordination: context cancellation,
// fuel metering, the user hook, and the profiler sample.
func (i *Interpreter) safepoint() error {
	if i.done != nil {
		select {
		case <-i.done:
			return i.ctx.Err()
		default:
		}
	}
	if !i.burn() {
		return ErrFuelExhausted
	}
	if i.fr.addr == synthetic {
		return nil
	}
	if i.hook != nil {
		if err := i.hook(i); err != nil {
			return err
		}
	}
	i.sample(i.fr.addr, i.fr.ip)
	return nil
}

// burn charges one tick of fuel and reports whether any remained; without
// fuel it always does.
func (i *Interpreter) burn() bool {
	if i.gas < 0 {
		return true
	}
	if i.gas == 0 {
		return false
	}
	i.gas--
	return true
}

// sample records the instruction at addr's ip with the profiler, if any.
func (i *Interpreter) sample(addr, ip int) {
	if i.profiler != nil {
		i.samples.Add(addr, ip, i.instrs[addr][ip])
	}
}

func (i *Interpreter) flush() {
	if i.profiler != nil {
		i.profiler.Flush(i.samples)
	}
}

// function returns the *types.Function addr names: i.module for address 0,
// the heap object at addr otherwise. native's frame and exact code lookups
// share it, since deopt materialization can name address 0 once OSR can
// enter native code from within module code.
func (i *Interpreter) function(addr int) *types.Function {
	if addr == 0 {
		return i.module
	}
	return i.heap.At(addr).(*types.Function)
}

// upvals returns the upvals a frame running addr through ref reads: the
// closure's own when ref is a closure over addr, none otherwise.
func (i *Interpreter) upvals(ref, addr int) []types.Boxed {
	if ref > 0 && ref < i.heap.Len() {
		if cl, ok := i.heap.At(ref).(*types.Closure); ok && int(cl.Fn) == addr {
			return cl.Upvals
		}
	}
	return nil
}

// retire finishes the current frame exactly as threaded RETURN does: results
// at bp, sp, frame pop, and the frame's release of its callee ref. Generated
// RETURN and native's own OSR return path share it so the two never diverge.
// sweep, the codegen's own compile-time fact, skips releasing intermediate
// operands a frame provably holds none of; always true is always correct.
func (i *Interpreter) retire(sweep bool) {
	f := i.fr
	if i.sp < f.returns {
		panic(ErrStackUnderflow)
	}
	if f.coro != 0 {
		coAddr := f.coro
		co, ok := i.heap.At(coAddr).(*coroutine)
		if !ok {
			panic(ErrTypeMismatch)
		}
		if f.returns > 0 {
			for _, value := range i.stack[f.bp : i.sp-1] {
				i.heap.Release(value)
			}
			co.value = i.stack[i.sp-1]
		} else {
			for _, value := range i.stack[f.bp:i.sp] {
				i.heap.Release(value)
			}
			i.heap.Inc(0, 1)
			co.value = types.BoxedNull
		}
		co.done = true
		co.running = false
		co.image = co.image[:0]
		co.upvals = nil
		co.ref = 0
		co.release = false
		i.stack[f.bp] = types.BoxRef(coAddr)
		f.upvals = nil
		f.coro = 0
		i.leave(f, f.bp+1)
		return
	}
	if sweep {
		for _, value := range i.stack[f.bp : i.sp-f.returns] {
			i.heap.Release(value)
		}
	}
	switch f.returns {
	case 0:
	case 1:
		i.stack[f.bp] = i.stack[i.sp-1]
	default:
		copy(i.stack[f.bp:f.bp+f.returns], i.stack[i.sp-f.returns:i.sp])
	}
	i.leave(f, f.bp+f.returns)
}

// leave pops f once its results already sit at f.bp..sp and the rest of its
// operand stack is accounted for, releasing the frame's own callee ref.
// retire calls it after its copy; native's OSR return path, whose compiled
// RETURN already writes results at f.bp itself, needs no copy and calls it
// directly.
func (i *Interpreter) leave(f *frame, sp int) {
	i.sp = sp
	if f.release {
		i.heap.Dec(f.ref)
	}
	f.code = nil
	i.fp--
	i.fr = &i.frames[i.fp-1]
}

// encoder and decoder hand out the interpreter's own scratch, reset for one
// conversion. A conversion that can nest another owns one instead, which is why
// Marshal and Unmarshal build their own.
func (i *Interpreter) encoder(r *Registry) *Encoder {
	e := &i.enc
	e.reset(i, r)
	return e
}

func (i *Interpreter) decoder(r *Registry) *Decoder {
	d := &i.dec
	*d = Decoder{interp: i, registry: r}
	return d
}

// preload loads constants, reporting a full heap as an error: an embedder sets
// the limit that a program's constants can exceed.
func (i *Interpreter) preload(constants []types.Value) (err error) {
	defer i.guard(&err)
	i.load(constants)
	return nil
}

// load fills an empty heap with the null slot and the constants, then takes
// the constant region as the baseline. Mutable constants are copied so the
// interpreter owns every object it mutates.
func (i *Interpreter) load(constants []types.Value) {
	i.heap.Add(types.Null)

	// Constants load into the heap through a queue, so nested values are
	// allocated before the slot that holds them is filled.
	queue := append([]types.Value(nil), constants...)
	// A background compile reads the previous slice, so reloading builds a new one.
	i.constants = make([]types.Boxed, len(constants))
	slots := make([]func(types.Boxed), len(queue))
	for index := range queue {
		slots[index] = func(value types.Boxed) {
			i.constants[index] = value
		}
	}

	// A map literal is filled once the counts are established, because the
	// edges of an empty map are what Recount counts.
	type literal struct {
		m     *types.Map
		words []types.Boxed
	}
	var literals []literal
	dedup := make(map[string]types.Ref)
	// An object reachable from several positions is copied once, so every
	// position shares the interpreter-owned copy as the program shared the source.
	copies := make(map[any]types.Boxed)
	for head := 0; head < len(queue); head++ {
		value := queue[head]
		slot := slots[head]
		key, keyed := types.Identity(value)
		if keyed {
			if shared, ok := copies[key]; ok {
				slot(shared)
				continue
			}
		}
		var boxed types.Boxed
		switch value := value.(type) {
		case types.String:
			ref, seen := dedup[string(value)]
			if !seen {
				ref = types.Ref(i.heap.Add(value))
				dedup[string(value)] = ref
			}
			boxed = types.BoxRef(int(ref))
		case *types.ArrayLiteral:
			array := types.NewArray(&i.heap, value.Typ, len(value.Elems))
			boxed = types.BoxRef(i.heap.Add(array))
			for index, elem := range value.Elems {
				queue = append(queue, elem)
				slots = append(slots, func(value types.Boxed) {
					array.SetIndex(index, value)
				})
			}
		case *types.MapLiteral:
			m := types.NewMap(&i.heap, value.Typ, len(value.Keys))
			boxed = types.BoxRef(i.heap.Add(m))
			words := make([]types.Boxed, 2*len(value.Keys))
			literals = append(literals, literal{m, words})
			for index, key := range value.Keys {
				queue = append(queue, key)
				slots = append(slots, func(value types.Boxed) {
					words[2*index] = value
				})
				queue = append(queue, value.Values[index])
				slots = append(slots, func(value types.Boxed) {
					words[2*index+1] = value
				})
			}
		case *types.Map:
			// The words are copied before Recount, which holds only for scalar keys and values.
			m := types.NewMap(&i.heap, value.Typ, value.Len())
			value.Range(func(key, val types.Boxed) bool {
				m.Store(key, val)
				return true
			})
			boxed = types.BoxRef(i.heap.Add(m))
		case *types.StructLiteral:
			structure := types.NewStruct(&i.heap, value.Typ)
			boxed = types.BoxRef(i.heap.Add(structure))
			for index, elem := range value.Fields {
				queue = append(queue, elem)
				slots = append(slots, func(value types.Boxed) {
					structure.SetField(index, value)
				})
			}
		case *types.Array:
			// The words are copied uncounted; Recount counts them.
			array := types.NewArray(&i.heap, value.Typ, 0)
			for index := range value.Len() {
				array.Append(value.Index(index))
			}
			boxed = types.BoxRef(i.heap.Add(array))
		case *types.Struct:
			structure := types.NewStruct(&i.heap, value.Typ)
			for index := range value.Typ.Fields {
				structure.SetRaw(index, value.Raw(index))
			}
			boxed = types.BoxRef(i.heap.Add(structure))
		default:
			boxed = i.box(types.Clone(value))
		}
		if keyed {
			copies[key] = boxed
		}
		slot(boxed)
		if fn, ok := value.(*types.Function); ok {
			addr := boxed.Ref()
			i.fit(addr + 1)
			i.instrs[addr] = fn.Code
			i.handlers[addr] = fn.Handlers
			i.coros[addr] = instr.Contains(fn.Code, instr.YIELD)
		}
	}

	i.heap.Recount(i.constants)
	// Each entry is retained, then stored, so a repeated key keeps its first
	// place and last value and releases exactly what it replaces.
	for _, l := range literals {
		for _, word := range l.words {
			i.heap.Retain(word)
		}
	}
	for _, l := range literals {
		for at := 0; at < len(l.words); at += 2 {
			if !l.m.Accepts(l.words[at]) {
				panic(ErrTypeMismatch)
			}
			l.m.Store(l.words[at], l.words[at+1])
		}
	}
}

// fit grows the per-function tables to n entries, keeping what they hold.
func (i *Interpreter) fit(n int) {
	i.instrs = slices.Grow(i.instrs, max(n-len(i.instrs), 0))[:max(n, len(i.instrs))]
	i.handlers = slices.Grow(i.handlers, max(n-len(i.handlers), 0))[:max(n, len(i.handlers))]
	i.coros = slices.Grow(i.coros, max(n-len(i.coros), 0))[:max(n, len(i.coros))]
}

// seed restores each global from its declaration rather than its previous value.
func (i *Interpreter) seed() {
	for idx, typ := range i.globalTypes {

		if typ.Kind() == types.KindRef {
			i.heap.Inc(0, 1)
		}
		i.globals[idx] = types.Zero(typ.Kind())
	}
}

func (i *Interpreter) bind(addr int, fn *types.Function, dynamic bool) {
	n := addr + 1
	if addr >= len(i.instrs) {
		i.instrs = append(i.instrs, make([][]byte, n-len(i.instrs))...)
	}
	if addr >= len(i.code) {
		i.code = append(i.code, make([][]func(*Interpreter), n-len(i.code))...)
	}
	if addr >= len(i.traps) {
		i.traps = append(i.traps, make([][]uint8, n-len(i.traps))...)
	}
	if addr >= len(i.zeros) {
		i.zeros = append(i.zeros, make([][]types.Boxed, n-len(i.zeros))...)
	}
	if addr >= len(i.handlers) {
		i.handlers = append(i.handlers, make([][]instr.Handler, n-len(i.handlers))...)
	}
	if addr >= len(i.coros) {
		i.coros = append(i.coros, make([]bool, n-len(i.coros))...)
	}
	if dynamic {
		i.coros[addr] = instr.Contains(fn.Code, instr.YIELD)
	}
	i.instrs[addr] = fn.Code
	i.handlers[addr] = fn.Handlers
	i.code[addr], i.traps[addr] = i.compile(fn, i.tick == 1)
	i.zeros[addr] = types.Zeros(fn.Locals)
	if dynamic {
		i.dynamic[addr] = true
	}
}

// compile builds fn's threaded code: fused unless exact, which every
// materialized native frame needs because deopt resumes at any IP and exact
// code runs each instruction as its own handler (a fusion's absorbed
// offsets keep their own handlers; docs/fusion.md). The second
// result is the fused handlers' trap offsets, indexed by ip; see trapped.
func (i *Interpreter) compile(fn *types.Function, exact bool) ([]func(*Interpreter), []uint8) {
	c := &threader{
		types:       i.types,
		constants:   i.constants,
		heap:        &i.heap,
		coros:       i.coros,
		globals:     i.globalDecls(),
		globalTypes: i.globalTypes,
		exact:       exact,
	}
	code := c.Compile(fn.Code, fn.Slots(), fn.Declared(), types.Kinds(fn.Captures), fn.Captures)
	return code, c.traps
}

// globalDecls returns the declared kinds for threaded handler selection.
// Dynamic globals stay unknown so their handlers inspect each boxed value.
func (i *Interpreter) globalDecls() []types.Kind {
	kinds := make([]types.Kind, len(i.globalTypes))
	for idx, typ := range i.globalTypes {
		if typ == types.TypeAny() {
			kinds[idx] = instr.KindAny
		} else {
			kinds[idx] = typ.Kind()
		}
	}
	return kinds
}

// text is the string a UTF-32 array spells.
func (i *Interpreter) text(array types.Boxed) types.String {
	return types.String(string(deref[types.TypedArray[int32]](i, array)))
}

// concat is left's text followed by right's. It reuses i.tail when left's
// text ends it: published prefixes are immutable, so any other left is
// copied to a new buffer.
func (i *Interpreter) concat(left, right types.Boxed) types.String {
	lhs, rhs := deref[types.String](i, left), deref[types.String](i, right)
	if len(i.tail) != len(lhs) || unsafe.SliceData(i.tail) != unsafe.StringData(string(lhs)) {
		i.tail = append(make([]byte, 0, len(lhs)+len(rhs)), lhs...)
	}
	i.tail = append(i.tail, rhs...)
	return types.String(unsafe.String(unsafe.SliceData(i.tail), len(i.tail)))
}

// slice is a new array shaped like the elements start through end of the array
// array refers to. A scalar array comes back cut; a reference array comes back
// sized but unfilled, since window fills it once it is in the heap, so a trap
// while allocating leaves every operand as it was.
func (i *Interpreter) slice(array types.Boxed, start, end int) types.Value {
	if array.Kind() != types.KindRef {
		panic(ErrTypeMismatch)
	}
	source := i.heap.At(array.Ref())
	if view, ok := source.(*HostArray); ok {
		switch view.typ.ElemKind {
		case types.KindI1, types.KindI8, types.KindI32, types.KindI64, types.KindF32, types.KindF64:
			value, err := view.Array(i)
			if err != nil {
				panic(err)
			}
			source = value
		default:
			if start < 0 || end > view.Len() || start > end {
				panic(ErrIndexOutOfRange)
			}
			return types.NewArray(&i.heap, view.typ, 0)
		}
	}
	switch source := source.(type) {
	case types.TypedArray[bool]:
		return cut(source, start, end)
	case types.TypedArray[int8]:
		return cut(source, start, end)
	case types.TypedArray[int32]:
		return cut(source, start, end)
	case types.TypedArray[int64]:
		return cut(source, start, end)
	case types.TypedArray[float32]:
		return cut(source, start, end)
	case types.TypedArray[float64]:
		return cut(source, start, end)
	case *types.Array:
		if start < 0 || end > source.Len() || start > end {
			panic(ErrIndexOutOfRange)
		}
		return types.NewArray(&i.heap, source.Typ, end-start)
	default:
		panic(ErrTypeMismatch)
	}
}

// window fills the array allocated at addr by slice with the elements start
// through end of the array array refers to, each one more reference for its new
// owner. A scalar array is already cut. When a host element fails to convert,
// the new array is released with the elements it holds.
func (i *Interpreter) window(addr int, array types.Boxed, start, end int) {
	out, ok := i.heap.At(addr).(*types.Array)
	if !ok {
		return
	}
	switch source := i.heap.At(array.Ref()).(type) {
	case *types.Array:
		out.Copy(0, source, start, end-start)
	case *HostArray:
		defer func() {
			if r := recover(); r != nil {
				i.heap.Dec(addr)
				panic(r)
			}
		}()
		for at := start; at < end; at++ {
			elem, err := source.Element(i, at)
			if err != nil {
				panic(err)
			}
			out.Append(elem)
		}
	}
}

// runes is a string's UTF-32 array.
func (i *Interpreter) runes(text types.Boxed) types.TypedArray[int32] {
	return types.TypedArray[int32](deref[types.String](i, text))
}

// newMapDefault is a new empty map of typ sized for capacity entries.
func (i *Interpreter) newMapDefault(typ *types.MapType, capacity types.Boxed) *types.Map {
	n := capacity.I32()
	if n < 0 {
		panic(ErrIndexOutOfRange)
	}
	return types.NewMap(&i.heap, typ, int(n))
}

// newArrayDefault is a new array of typ's element kind holding size zero
// elements; a []any's are null.
func (i *Interpreter) newArrayDefault(typ *types.ArrayType, size types.Boxed) types.Value {
	n := size.I32()
	if n < 0 {
		panic(ErrSegmentationFault)
	}
	switch typ.ElemKind {
	case types.KindI1:
		return make(types.TypedArray[bool], n)
	case types.KindI8:
		return make(types.TypedArray[int8], n)
	case types.KindI32:
		return make(types.TypedArray[int32], n)
	case types.KindI64:
		return make(types.TypedArray[int64], n)
	case types.KindF32:
		return make(types.TypedArray[float32], n)
	case types.KindF64:
		return make(types.TypedArray[float64], n)
	default:
		return types.NewArray(&i.heap, typ, int(n))
	}
}

// arrayGet is the generic ARRAY_GET path for all container representations.
// Generic refs are retained on read; the container address itself is owned
// and released by the caller.
func (i *Interpreter) arrayGet(addr, at int) types.Boxed {
	switch array := i.heap.At(addr).(type) {
	case types.TypedArray[bool]:
		if at < 0 || at >= len(array) {
			panic(ErrIndexOutOfRange)
		}
		return types.BoxI1(array[at])
	case types.TypedArray[int8]:
		if at < 0 || at >= len(array) {
			panic(ErrIndexOutOfRange)
		}
		return types.BoxI8(array[at])
	case types.TypedArray[int32]:
		if at < 0 || at >= len(array) {
			panic(ErrIndexOutOfRange)
		}
		return types.BoxI32(array[at])
	case types.TypedArray[int64]:
		if at < 0 || at >= len(array) {
			panic(ErrIndexOutOfRange)
		}
		return i.boxI64(array[at])
	case types.TypedArray[float32]:
		if at < 0 || at >= len(array) {
			panic(ErrIndexOutOfRange)
		}
		return types.BoxF32(array[at])
	case types.TypedArray[float64]:
		if at < 0 || at >= len(array) {
			panic(ErrIndexOutOfRange)
		}
		return types.BoxF64(array[at])
	case *types.Array:
		if at < 0 || at >= array.Len() {
			panic(ErrIndexOutOfRange)
		}
		result := array.Index(at)
		i.heap.Retain(result)
		return result
	case *HostArray:

		result, err := array.Element(i, at)
		if err != nil {
			panic(err)
		}
		return result
	default:
		panic(ErrTypeMismatch)
	}
}

// arraySet writes val to the array at addr and index.
// Reference elements transfer ownership to the array.
func (i *Interpreter) arraySet(addr, at int, val types.Boxed) {
	switch array := i.heap.At(addr).(type) {
	case types.TypedArray[bool]:
		if at < 0 || at >= len(array) {
			panic(ErrIndexOutOfRange)
		}
		array[at] = val.Bool()
	case types.TypedArray[int8]:
		if at < 0 || at >= len(array) {
			panic(ErrIndexOutOfRange)
		}
		array[at] = int8(val.I32())
	case types.TypedArray[int32]:
		if at < 0 || at >= len(array) {
			panic(ErrIndexOutOfRange)
		}
		array[at] = val.I32()
	case types.TypedArray[int64]:
		if at < 0 || at >= len(array) {
			panic(ErrIndexOutOfRange)
		}
		array[at] = i.unboxI64(val)
	case types.TypedArray[float32]:
		if at < 0 || at >= len(array) {
			panic(ErrIndexOutOfRange)
		}
		array[at] = val.F32()
	case types.TypedArray[float64]:
		if at < 0 || at >= len(array) {
			panic(ErrIndexOutOfRange)
		}
		array[at] = val.F64()
	case *types.Array:
		if at < 0 || at >= array.Len() {
			panic(ErrIndexOutOfRange)
		}
		i.heap.Release(array.SwapIndex(at, val))
	case *HostArray:
		if err := array.SetElement(i, at, val); err != nil {
			panic(err)
		}
	default:
		panic(ErrTypeMismatch)
	}
}

// structGet is the generic STRUCT_GET path for VM and host structs. Ref fields
// are retained; the caller owns and releases the container address.
func (i *Interpreter) structGet(addr, at int) types.Boxed {
	switch value := i.heap.At(addr).(type) {
	case *types.Struct:
		if at < 0 || at >= len(value.Typ.Fields) {
			panic(ErrSegmentationFault)
		}
		data, kind := value.Raw(at), value.Typ.Fields[at].Kind
		switch kind {
		case types.KindI1, types.KindI8, types.KindI32, types.KindF32, types.KindF64:
			return types.BoxWord(kind, data)
		case types.KindI64:
			return i.boxI64(int64(data))
		case types.KindRef:
			result := types.Boxed(data)
			i.heap.Retain(result)
			return result
		default:
			panic(ErrTypeMismatch)
		}
	case *HostStruct:

		result, err := value.Field(i, at)
		if err != nil {
			panic(err)
		}
		return result
	default:
		panic(ErrTypeMismatch)
	}
}

// uncaught renders an escaped throw as a Go error. A thrown Error surfaces
// directly (preserving its Unwrap chain); any other value is wrapped with its
// rendered form under ErrUncaughtException.
func (i *Interpreter) uncaught(exc types.Boxed) error {
	if exc.Kind() == types.KindRef {
		v := i.heap.At(exc.Ref())
		if e, ok := v.(*types.Error); ok {
			return e
		}
		return fmt.Errorf("%w: %s", ErrUncaughtException, v.String())
	}
	return fmt.Errorf("%w: %s", ErrUncaughtException, types.Unbox(exc).String())
}

// errorMessage derives an Error message from a payload: a string's contents, else the
// value's rendered form.
func (i *Interpreter) errorMessage(v types.Boxed) string {
	if v.Kind() == types.KindRef {
		if s, ok := i.heap.At(v.Ref()).(types.String); ok {
			return string(s)
		}
		return i.heap.At(v.Ref()).String()
	}
	return types.Unbox(v).String()
}

// handle attempts to deliver a recovered panic to a guest exception handler. An
// escape is a throw that already failed its handler search, so it stays
// terminal; any other Go error (a runtime trap or a host-function failure) is
// converted to an Error value and delivered if a covering handler exists.
func (i *Interpreter) handle(r any) bool {
	if _, ok := r.(escape); ok {
		return false
	}
	err, ok := r.(error)
	if !ok {
		return false
	}
	fp, h, ok := i.handler()
	if !ok {
		return false
	}
	i.land(fp, h, i.wrap(err))
	return true
}

// handler walks frames from innermost outward, down to floor, for the first
// protected region covering the active instruction: the throwing site in the
// top frame, the call site (ip-1, CALL/RETURN_CALL are one byte) in each
// suspended caller.
func (i *Interpreter) handler() (int, instr.Handler, bool) {
	for fp := i.fp; fp > i.floor; fp-- {
		f := &i.frames[fp-1]
		ip := f.ip
		if fp != i.fp {
			ip--
		}
		if f.addr < 0 || f.addr >= len(i.handlers) {
			continue
		}
		for _, h := range i.handlers[f.addr] {
			if h.Start <= ip && ip < h.End {
				return fp, h, true
			}
		}
	}
	return 0, instr.Handler{}, false
}

// wrap allocates a heap Error wrapping a Go failure so a recovered trap or
// host error becomes a catchable guest value while staying errors.Is/As aware.
func (i *Interpreter) wrap(err error) types.Boxed {
	return types.BoxRef(i.heap.Add(types.WrapError(ErrorCode(err), err)))
}

// land unwinds to the handler frame, discarding the frames and operand values
// above the protected region's entry depth, then delivers exc as the sole
// operand and resumes at the catch IP. exc keeps the single reference it already
// owned (popped off the stack by THROW, or freshly allocated for a trap). An
// Error without frames first records the active ones, so a rethrow keeps those
// of its first raise.
func (i *Interpreter) land(fp int, h instr.Handler, exc types.Boxed) {
	if exc.Kind() == types.KindRef {
		if e, ok := i.heap.At(exc.Ref()).(*types.Error); ok && e.Frames() == nil {
			e.SetFrames(i.trace())
		}
	}
	for i.fp > fp {
		i.discard(&i.frames[i.fp-1])
		i.fp--
	}
	f := &i.frames[fp-1]
	base := f.bp + h.Depth
	for s := i.sp - 1; s >= base; s-- {
		i.heap.Release(i.stack[s])
	}
	i.stack[base] = exc
	i.sp = base + 1
	f.ip = h.Catch
	i.fr = f
}

// discard releases an unwound frame's activation: its function reference and any
// in-flight coroutine handle, finishing that coroutine with a null value as a
// return without results would. Operand slots are released by land in one sweep.
func (i *Interpreter) discard(f *frame) {
	if f.release {
		i.heap.Dec(f.ref)
	}
	if f.coro != 0 {
		if co, ok := i.heap.At(f.coro).(*coroutine); ok {
			i.heap.Inc(0, 1)
			co.value = types.BoxedNull
			co.done = true
			co.running = false
		}
		i.heap.Dec(f.coro)
	}
	f.code = nil
	f.upvals = nil
	f.coro = 0
}

// locate moves the running frame's ip to the instruction a trap names, which a
// fused handler leaves at its first instruction, and returns the trap's cause.
// A trapped panic carries its own offset; any other error takes the offset the
// frame's fused handler recorded for its trapping consumer, none for a frame
// running unfused code. The rethrow of an outer floor carries offset zero, so
// the ip moves once.
func (i *Interpreter) locate(r any) any {
	if t, ok := r.(trapped); ok {
		i.fr.ip += t.at
		return t.err
	}
	if _, ok := r.(error); !ok || i.fr == nil {
		return r
	}
	f := i.fr
	if f.addr >= 0 && f.addr < len(i.code) && f.ip >= 0 && f.ip < len(i.traps[f.addr]) && len(f.code) > 0 && &f.code[0] == &i.code[f.addr][0] {
		f.ip += int(i.traps[f.addr][f.ip])
	}
	return r
}

func (i *Interpreter) fault(r any) error {
	return &RuntimeError{Err: i.cause(r), Frames: i.trace()}
}

// trace returns the active frames, innermost first, without synthetic ones.
func (i *Interpreter) trace() []types.Frame {
	frames := make([]types.Frame, 0, i.fp)
	for idx := i.fp - 1; idx >= 0; idx-- {
		if f := i.apparent(idx); f.Func != synthetic {
			frames = append(frames, f)
		}
	}
	return frames
}

// apparent returns the frame in slot as threaded code would leave it: a slot a
// suspended native activation leaves stale reads its call site.
func (i *Interpreter) apparent(slot int) types.Frame {
	if i.jit != nil {
		if f, ok := i.jit.suspended(slot); ok {
			return f
		}
	}
	f := &i.frames[slot]
	return types.Frame{Func: f.addr, IP: f.ip}
}

func (i *Interpreter) guard(err *error) {
	if r := recover(); r != nil {
		*err = i.cause(r)
	}
}

func (i *Interpreter) cause(r any) error {
	switch e := r.(type) {
	case escape:
		return e.err
	case trapped:
		return e.err
	case error:
		return e
	default:
		return fmt.Errorf("%v", r)
	}
}

func (i *Interpreter) box(val types.Value) types.Boxed {
	switch v := val.(type) {
	case types.Boxed:
		return v
	case types.I1:
		return types.BoxI1(bool(v))
	case types.I8:
		return types.BoxI8(int8(v))
	case types.I32:
		return types.BoxI32(int32(v))
	case types.I64:
		return i.boxI64(int64(v))
	case types.F32:
		return types.BoxF32(float32(v))
	case types.F64:
		return types.BoxF64(float64(v))
	case types.Ref:
		return types.BoxRef(int(v))
	default:
		return types.BoxRef(i.heap.Add(v))
	}
}

// boxI64 boxes val inline when it fits and on the heap when it does not.
func (i *Interpreter) boxI64(val int64) types.Boxed {
	if types.IsBoxable(val) {
		return types.BoxI64(val)
	}
	return types.BoxRef(i.heap.Add(types.I64(val)))
}

func (i *Interpreter) unbox(val types.Boxed) types.Value {
	if val.Kind() != types.KindRef {
		return types.Unbox(val)
	}
	addr := val.Ref()
	v := i.heap.At(addr)
	i.heap.Dec(addr)
	return v
}

// unboxI64 does not use unboxRef: its generic assertion costs threaded wide i64
// kernels 5%.
func (i *Interpreter) unboxI64(val types.Boxed) int64 {
	if val.Kind() != types.KindRef {
		return val.I64()
	}
	addr := val.Ref()
	v, ok := i.heap.At(addr).(types.I64)
	if !ok {
		panic(ErrTypeMismatch)
	}
	i.heap.Dec(addr)
	return int64(v)
}

// borrowI64 reads an I64 without consuming a reference: unlike unboxI64 it
// never releases, so slot-resident values (locals, globals, upvals) keep
// their ownership while the caller only borrows the scalar.
func (i *Interpreter) borrowI64(val types.Boxed) int64 {
	if val.Kind() != types.KindRef {
		return val.I64()
	}
	v, ok := i.heap.At(val.Ref()).(types.I64)
	if !ok {
		panic(ErrTypeMismatch)
	}
	return int64(v)
}

// owner returns the slot that already holds val, or -1 when val is unowned.
// Only a pointer value can be aliased into two slots; every other kind is
// copied into its slot, so unowned is the answer for them by construction.
//
// owners only hints at the answer. The heap is the authority, so a hint left
// behind by a freed or overwritten slot is discarded here instead of being
// tracked on the interpreter's allocation path.
func (i *Interpreter) owner(val types.Value) int {
	if !aliasable(val) {
		return -1
	}
	addr, ok := i.owners[val]
	if !ok || !i.holds(addr, val) {
		return -1
	}
	return addr
}

// own hints that addr holds val. Only the host boundary records hints: the VM
// never hands a value it allocated back to itself, so a pointer the host can
// present has always crossed Alloc, Store, Push, Load, Retain, or Pop first.
func (i *Interpreter) own(addr int, val types.Value) {
	if !aliasable(val) {
		return
	}

	if len(i.owners) >= max(2*i.heap.Live(), minHints) {
		i.trim()
	}
	i.owners[val] = addr
}

// trim drops every hint the heap no longer backs, keeping the index
// proportional to the values the host actually holds without charging hint
// removal to release and sweep.
func (i *Interpreter) trim() {
	for val, addr := range i.owners {
		if !i.holds(addr, val) {
			delete(i.owners, val)
		}
	}
}

// holds reports whether addr still stores val. The heap decides ownership, so
// every hint is confirmed against it before it is trusted or kept.
func (i *Interpreter) holds(addr int, val types.Value) bool {
	return i.heap.Alive(addr) && i.heap.At(addr) == val
}

// deref follows a value to the one it stands for, so a caller that accepts any
// VM value sees a standalone one however the source stored it. It is the
// borrowing counterpart of unbox: the heap value it reports stays owned by the
// slot that named it.
func (i *Interpreter) deref(val types.Value) (types.Value, error) {
	boxed, ok := val.(types.Boxed)
	if !ok {
		return val, nil
	}
	if boxed.Kind() != types.KindRef {
		return types.Unbox(boxed), nil
	}
	out, err := i.Load(boxed.Ref())
	if err != nil {
		return nil, fmt.Errorf("load ref %d: %w", boxed.Ref(), err)
	}
	return out, nil
}

// attach returns i's JIT runtime, nil when the JIT is off, building it on
// first use: an interpreter that never runs pays nothing for it.
func (i *Interpreter) attach() *engine {
	if i.jit == nil && i.threshold >= 0 {
		i.jit = newEngine(i, i.threshold)
	}
	return i.jit
}

// spend charges work against a dormant JIT's heat and wakes it once heat runs
// out.
func (i *Interpreter) spend(work int) {
	if i.heat == 0 {
		return
	}
	if i.heat -= work; i.heat <= 0 {
		i.wake()
	}
}

// unpark returns the parked frame to its ip and reports whether a tick is
// due; otherwise heat ran out, and it wakes the JIT.
func (i *Interpreter) unpark() bool {
	i.fr.ip = i.parked
	if i.due {
		i.due = false
		return true
	}
	i.wake()
	return false
}

// wake makes the dormant JIT live, or turns it off for a program none of
// whose code can repay a Go entry (engine.wake).
func (i *Interpreter) wake() {
	i.heat = 0
	if !i.jit.wake(i) {
		i.jit, i.threshold = nil, -1
	}
}

func (i *Interpreter) finalize(addr int, v types.Value) {
	if _, ok := v.(*types.Function); ok {
		i.remove(addr)
	}
	if c, ok := v.(io.Closer); ok {
		// Close is host code: it may not write the locals or globals the
		// optimizer holds across the instruction that released v.
		i.hosts++
		i.closing++
		defer func() {
			i.hosts--
			i.closing--
		}()
		_ = c.Close()
	}
}

func (i *Interpreter) remove(addr int) {
	if addr < 0 || addr >= len(i.instrs) {
		delete(i.dynamic, addr)
		return
	}
	i.instrs[addr] = nil
	i.code[addr] = nil
	i.traps[addr] = nil
	i.zeros[addr] = nil
	i.handlers[addr] = nil
	i.coros[addr] = false
	delete(i.dynamic, addr)
}

// aliasable reports whether val is a pointer, the only shape two slots can
// share. A pointer is stored directly in the interface word and is comparable,
// so the interface itself keys the index.
func aliasable(val types.Value) bool {
	typ := reflect.TypeOf(val)
	return typ != nil && typ.Kind() == reflect.Pointer
}

func unboxRef[T types.Value](i *Interpreter, val types.Boxed) T {
	v := deref[T](i, val)
	i.heap.Dec(val.Ref())
	return v
}

// deref is the T val references, keeping val's reference.
func deref[T types.Value](i *Interpreter, val types.Boxed) T {
	if val.Kind() != types.KindRef {
		panic(ErrTypeMismatch)
	}
	v, ok := i.heap.At(val.Ref()).(T)
	if !ok {
		panic(ErrTypeMismatch)
	}
	return v
}

// cut is a copy of the elements start through end of array.
func cut[T types.Scalar](array types.TypedArray[T], start, end int) types.TypedArray[T] {
	if start < 0 || end > len(array) || start > end {
		panic(ErrIndexOutOfRange)
	}
	out := make(types.TypedArray[T], end-start)
	copy(out, array[start:end])
	return out
}
