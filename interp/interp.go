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

	"github.com/siyul-park/minivm/instr"
	compiled "github.com/siyul-park/minivm/internal/threaded"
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
	// queue is the JIT's WithQueue setting.
	queue int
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
	// overdraft is the latest Error wrap allocated past the heap limit.
	overdraft overdraft

	types     []types.Type
	tags      []*types.Tag
	constants []types.Boxed
	// pinned bounds the addresses of the constant functions, which i.constants
	// holds for as long as the heap does.
	pinned      int
	globals     []types.Boxed
	globalTypes []types.Type
	instrs      [][]byte
	code        [][]func(*Interpreter)
	// registers is set when the interpreter runs register code, window the
	// registers of the running register frame.
	registers *registers
	regs      window
	traps     [][]uint8
	zeros     [][]types.Boxed
	handlers  [][]instr.Handler
	module    *types.Function
	dynamic   map[int]bool

	frames []frame
	fr     *frame
	// prompts are the running continuations, outermost first: each marks the
	// frame and stack positions its resumer left.
	prompts []prompt
	// suspended is the tag a suspend that reached the host root of Resume
	// carries out; Resume takes it.
	suspended *types.Tag
	// scratch is the buffer a native step of a built-in walker appends to.
	scratch []types.Boxed
	stack   []types.Boxed
	// heap is assigned once by build and never copied.
	heap   types.Heap
	source []types.Value
	// snap is the verified snapshot i was built from: interpreters share it
	// only when one Pool built them, which Copy requires.
	snap   *program.Program
	owners map[types.Value]int

	// enc and dec are the scratch a host value converts through, lent to one
	// conversion at a time. A conversion takes a pointer, so building one per
	// field access would allocate on every read; the interpreter executing the
	// access owns it instead, which also keeps a host value shared by pooled
	// interpreters off a single encoder.
	enc *Encoder
	dec *Decoder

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
	// left is the countdown to the next tick that dispatch stopped at, so the
	// short slices of Resume, Invoke, and Throw share one count and reach the
	// safepoint a long slice does. Zero means a full interval. A program running
	// register code counts sixteenths of a unit of work, and register code
	// counts in left as it runs.
	left int
	// stopped is why register code stopped the run at a safepoint: dispatch
	// returns it once the frame waits at park.
	stopped error
	fuel    int64

	// scheduler runs the top-level code of Run as the root continuation. spent
	// marks a scheduled Run that failed: its top-level code is consumed, so a
	// later Run is refused until Reset.
	scheduler Scheduler
	spent     bool
	// pool is the Pool that lent the interpreter, nil for one New built.
	pool *Pool
	// breadth is the most params a tag of the program carries: a host body's
	// results hold max(its returns, breadth) values, room for either outcome.
	breadth int
}

// Scheduler runs the top-level code of a Run as a continuation, the root. Run
// owns root, a fresh continuation that takes nothing. It continues root with
// Resume and Throw, serving the tags its suspensions carry, until root returns,
// and returns root's returns: the values the top-level code leaves, any
// number, which the caller owns. It MUST NOT give root to guest code, whose
// RESUME assumes a continuation returns as many values as its type declares. A
// Scheduler installed in a Pool runs for every Interpreter of the Pool at
// once, so it MUST keep the state of one Run inside that call.
type Scheduler interface {
	Run(ctx context.Context, i *Interpreter, root types.Boxed) ([]types.Boxed, error)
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

	// mark names the native suspension point that wrote this frame of an
	// image, whose rewind entry alone resumes it natively; zero otherwise.
	mark uint32

	ip int
	bp int

	// routine is set for a frame running register code, which stands at the node
	// at in phase, and holds no count for the params kept.
	routine *routine
	at      *node
	phase   phase
	kept    uint64
	// clause is one past the clause of a resume that delivered to the frame,
	// 0 when its continuation returned.
	clause int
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
	queue     int
	scheduler Scheduler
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
}

// overdraft names an Error allocated past the heap limit and its slot.
type overdraft struct {
	addr int
	err  *types.Error
}

// park is the ip a frame waits at while the JIT wakes: past any code.
const park = math.MaxInt

// synthetic is the address of a frame enter runs its own code on. No function
// owns that code, so handler search, hooks, the profiler, call feedback, and
// traces pass over the frame.
const synthetic = -1

// minHints is the fewest owner hints own keeps before it trims.
const minHints = 64

// calls is the code of Invoke over operands already on the stack: one CALL,
// one tick, under a prompt that takes every tag and owns no continuation until
// a suspension reaches it (suspend). The callee frame's return pops the
// prompt; a host callee's return leaves it for enter to pop. The CALL is built
// once with a throwaway threader at package initialization:
// threaded[instr.CALL] is set by its composite literal, the init that follows
// fills only nil entries, and the handler reads nothing of the threader.
var calls = func() []func(*Interpreter) {
	call := threaded[instr.CALL](&threader{})
	return []func(*Interpreter){func(i *Interpreter) {
		i.prompts = append(i.prompts, prompt{fp: i.fp, sp: i.fr.bp})
		call(i)
	}}
}()

// resumes and throws are the code of the host root of Resume over operands
// [args... cont] and of Throw over [exc cont]: a RESUME and a RESUME_THROW with
// no clause, which takes every tag.
var (
	resumes = []func(*Interpreter){func(i *Interpreter) { i.resume(nil, false) }}
	throws  = []func(*Interpreter){func(i *Interpreter) { i.resume(nil, true) }}
)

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

// WithTick sets the execution tick interval. Without the JIT, as in native
// code, it counts units of work: a call or a back edge costs one, and in
// register code each instruction it enters adds a sixteenth. Stack code under
// the JIT counts instructions. A tick of 1 is exact execution: the tick runs at
// every instruction boundary.
func WithTick(val int) Option {
	return func(o *option) { o.tick = val }
}

// WithScheduler runs the top-level code under s (Scheduler). Without one, a
// suspension that reaches the top level is ErrUnhandledTag.
func WithScheduler(s Scheduler) Option {
	return func(o *option) { o.scheduler = s }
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

// WithQueue sets how many compiles may wait for the JIT's worker. A compile
// that finds no place runs where it was requested, before the program goes on;
// with 0 every compile does, so the same program takes the same native code on
// every run. A negative n, the default, sets no limit.
func WithQueue(n int) Option {
	return func(o *option) { o.queue = n }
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

// Run executes the program until it returns or exits. With a Scheduler, the
// first Run after New or Reset hands the top-level code to it as the root
// continuation and pushes what it returns; the top-level code runs once, so a
// later Run after a success runs nothing until Reset, and one after a failure
// is refused with ErrInterpreterBusy.
func (i *Interpreter) Run(ctx context.Context) error {
	switch {
	case i.spent:
		return ErrInterpreterBusy
	case i.scheduler == nil || i.ctx != nil || i.fp != 1 || i.fr.ip != 0 || len(i.fr.code) == 0:
		return i.run(ctx)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	i.fr.ip = len(i.fr.code)
	addr, err := i.Alloc(&Continuation{Typ: i.module.Typ})
	if err != nil {
		i.spent = true
		return err
	}
	values, err := i.scheduler.Run(ctx, i, types.BoxRef(addr))
	if err == nil && i.sp+len(values) > len(i.stack) {
		for _, value := range values {
			i.heap.Release(value)
		}
		err = ErrStackOverflow
	}
	if err != nil {
		i.spent = true
		return err
	}
	copy(i.stack[i.sp:], values)
	i.sp += len(values)
	return nil
}

// Invoke calls fn with params as the root prompt, as Resume does a fresh
// continuation over fn: it writes to results[:n] fn's returns with a nil tag,
// or the values a suspend of tag carries followed by the continuation of the
// call, which only a suspension allocates. fn is borrowed; params are taken: a
// call it starts releases them with the stack, a refused one releases them
// here. The caller owns results[:n]. results short of fn's returns refuses the
// call with ErrStackOverflow, and a suspension that delivers more raises it as
// Resume's does. Outside Run it runs fn as the root of a Run; inside a host
// function it runs nested.
func (i *Interpreter) Invoke(ctx context.Context, fn types.Boxed, params, results []types.Boxed) (n int, tag *types.Tag, err error) {
	// fn is resolved before callable sees it, since a Boxed in an interface
	// allocates.
	var target types.Value
	ok := fn.Kind() == types.KindRef && i.heap.Alive(fn.Ref())
	if ok {
		target, ok = i.callable(i.heap.At(fn.Ref()))
	}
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
			ok = got.Ref() == 0 || i.heap.Alive(got.Ref()) && assignable(i.heap.At(got.Ref()), want) == nil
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
		return 0, nil, ErrTypeMismatch
	}
	if len(typ.Returns) > len(results) {
		for _, param := range params {
			i.heap.Release(param)
		}
		return 0, nil, ErrStackOverflow
	}
	i.heap.Inc(fn.Ref(), 1)
	return i.enter(ctx, calls, params, fn, results)
}

// Resume continues cont with params as its parameters, or as the values its
// pending suspend returns. The call is the root prompt: it writes to results[:n]
// the continuation's returns with a nil tag when it finishes, or the values a
// suspend of tag carries followed by the continuation to resume next. cont and
// params are taken, released with the stack when a resume refuses them; the
// caller owns results[:n], so a suspension hands back the continuation it
// took, under the same reference unless another one is left. A continuation
// whose type returns more values than results holds is refused with
// ErrStackOverflow before anything is taken but params, and stays with the
// caller; a suspension or a module body's completion that delivers more
// raises ErrStackOverflow where it delivers them, as a full stack does.
// Outside Run it runs as the root of a Run; inside a host function it runs
// nested.
func (i *Interpreter) Resume(ctx context.Context, cont types.Boxed, params, results []types.Boxed) (n int, tag *types.Tag, err error) {
	return i.root(ctx, false, cont, params, results)
}

// Throw continues cont by throwing exc at its pending suspend, as RESUME_THROW
// does, as the root prompt. A fresh continuation or a host body ends without
// running. exc is taken like Resume's params; ownership and results follow
// Resume.
func (i *Interpreter) Throw(ctx context.Context, cont, exc types.Boxed, results []types.Boxed) (n int, tag *types.Tag, err error) {
	return i.root(ctx, true, cont, []types.Boxed{exc}, results)
}

// Breadth returns the most params a tag of the program carries, so that
// results of Breadth()+1 hold the params and continuation of any suspension
// Invoke, Resume, or Throw delivers.
func (i *Interpreter) Breadth() int {
	return i.breadth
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
	i.heap.Release(old)
	return nil
}

// Local borrows the local at idx; the slot keeps its reference.
// After a Run, or anywhere native or optimized module code ran, a module
// local's value is unspecified; a program returns values on the stack or in
// globals.
func (i *Interpreter) Local(idx int) (types.Boxed, error) {
	f := i.fr
	if idx < 0 || idx >= i.slotCount(f) {
		return 0, ErrSegmentationFault
	}
	v := i.stack[f.bp+idx]
	if f.routine != nil && slices.Contains(f.routine.raw, uint16(idx)) {
		v = i.lendRaw(v)
	}
	return v, nil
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
	i.heap.Release(old)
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
	return detach(val), nil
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
	case *types.Function, *types.Closure, *Continuation, types.String,
		types.I1, types.I8, types.I32, types.I64, types.F32, types.F64:
		return ErrTypeMismatch
	}
	if reflect.TypeOf(old) != reflect.TypeOf(val) || !old.Type().Equals(val.Type()) {
		return ErrTypeMismatch
	}
	if i.foreign(val) {
		return ErrTypeMismatch
	}
	val = detach(val)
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
// val MUST NOT already be VM-owned, and a container MUST be of this heap. When
// the heap is exhausted, Alloc has released the references val holds. Given an
// existing heap ref, Alloc adds one owner to it instead.
func (i *Interpreter) Alloc(val types.Value) (addr int, err error) {
	defer i.guard(&err)
	switch v := val.(type) {
	case types.Boxed:
		if v.Kind() == types.KindRef {
			addr = v.Ref()
			if !i.heap.Alive(addr) {
				return 0, ErrSegmentationFault
			}
			i.heap.Retain(v)
			return addr, nil
		}
		val = types.Unbox(v)
	case types.Ref:
		addr = int(v)
		if !i.heap.Alive(addr) {
			return 0, ErrSegmentationFault
		}
		i.heap.Retain(types.BoxRef(addr))
		return addr, nil
	}
	if i.owner(val) >= 0 || i.foreign(val) {
		return 0, ErrTypeMismatch
	}
	addr = i.heap.Add(detach(val))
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
	i.heap.Retain(types.BoxRef(addr))
	val := i.heap.At(addr)
	i.own(addr, val)
	return detach(val), nil
}

// Release releases one reference the caller owns; the value is reclaimed with
// its last reference.
func (i *Interpreter) Release(addr int) error {
	if !i.heap.Alive(addr) {
		return ErrSegmentationFault
	}
	i.heap.Release(types.BoxRef(addr))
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

// Copy brings v, a value of src, into i's heap and returns it: a container is
// rebuilt and an immutable or opaque value is shared. The caller owns
// the result's reference in i and keeps its own reference to v in src. src and
// i MUST come from one snapshot of a program, as interpreters of one Pool do, and src MAY be
// i, which makes a copy within one heap. The calling goroutine MUST own both
// while Copy runs. A value that cannot be copied is ErrTypeMismatch, and then i
// holds no reference to the partial copy; a cycle the copy had linked stays
// garbage until the next collection. docs/memory-model.md owns what copies.
func (i *Interpreter) Copy(src *Interpreter, v types.Boxed) (out types.Boxed, err error) {
	if v.Kind() != types.KindRef || v.Ref() == 0 {
		return v, nil
	}
	if i.snap != src.snap {
		return 0, ErrTypeMismatch
	}
	c := &copier{dst: i, src: src, seen: map[int]types.Boxed{}}
	defer func() {
		if r := recover(); r != nil {
			out, err = 0, i.cause(r)
		}
		for _, addr := range c.made {
			i.heap.Release(c.seen[addr])
		}
	}()
	root := c.word(v)
	for k := 0; k < len(c.made); k++ {
		c.fill(c.made[k])
	}
	i.heap.Retain(root)
	return root, nil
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

// Pool returns the Pool that lent i, or nil when New built it. A Scheduler
// that needs more interpreters of the same program borrows them from it.
func (i *Interpreter) Pool() *Pool {
	return i.pool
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
	if i.owner(val) >= 0 || i.foreign(val) {
		return ErrTypeMismatch
	}
	boxed := i.box(detach(val))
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
	if boxed.Kind() != types.KindRef || boxed.Ref() == 0 {
		return types.Unbox(boxed), nil
	}
	val := i.heap.Detach(boxed.Ref())
	i.own(boxed.Ref(), val)
	return detach(val), nil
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
	i.prompts = i.prompts[:0]
	f := &i.frames[i.fp-1]
	f.addr = 0
	f.ref = 0
	f.release = false
	f.bp = i.sp
	f.ip = 0
	f.returns = 0
	f.code = i.code[0]
	f.upvals = nil
	f.routine, f.at, f.phase, f.kept, f.clause = nil, nil, standing, 0, 0
	i.fr = f
	if i.registers != nil {
		i.registers.lent, i.registers.base = i.registers.lent[:0], 0
	}
	if locals := len(i.zeros[0]); locals > 0 {
		copy(i.stack[i.sp:i.sp+locals], i.zeros[0])
		i.sp += locals
	}

	i.gas = i.fuel
	i.left, i.stopped = 0, nil
	i.spent = false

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
		queue: -1,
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

	breadth := 0
	for _, tag := range prog.Tags {
		breadth = max(breadth, len(tag.Type.Params))
	}
	i := &Interpreter{
		breadth:     breadth,
		hook:        opt.hook,
		codec:       activeCodec,
		profiler:    opt.profiler,
		samples:     samples,
		types:       prog.Types,
		tags:        prog.Tags,
		scheduler:   opt.scheduler,
		source:      prog.Constants,
		snap:        prog,
		globals:     make([]types.Boxed, len(prog.Globals)),
		globalTypes: prog.Globals,
		instrs:      make([][]byte, len(prog.Constants)+1),
		code:        make([][]func(*Interpreter), len(prog.Constants)+1),
		traps:       make([][]uint8, len(prog.Constants)+1),
		zeros:       make([][]types.Boxed, len(prog.Constants)+1),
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

	i.module = prog.Module()
	i.instrs[0] = prog.Code
	i.zeros[0] = types.Zeros(prog.Locals)
	i.handlers[0] = prog.Handlers

	i.seed()

	if opt.tick > 1 && !jitEnabled(opt) {
		i.registers = newRegisters()
	}
	i.code[0], i.traps[0] = i.compile(i.module, i.exactOnly())
	if i.registers != nil {
		i.attachRegisters(0, i.module)
	}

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

	i.threshold = -1
	if jitEnabled(opt) {
		i.threshold, i.queue = opt.threshold, opt.queue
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

// root runs resumes, or throws when throw, over [args... cont] as the root
// prompt. It refuses a cont that is not a live reference or names a
// continuation without a type, and, leaving cont with the caller, one whose
// returns results cannot hold when it would run; either refusal releases args.
func (i *Interpreter) root(ctx context.Context, throw bool, cont types.Boxed, args, results []types.Boxed) (n int, tag *types.Tag, err error) {
	if cont.Kind() != types.KindRef || !i.heap.Alive(cont.Ref()) {
		err = ErrTypeMismatch
	} else if c, ok := i.heap.At(cont.Ref()).(*Continuation); ok && c.Typ == nil {
		err = ErrTypeMismatch
	} else if ok && (c.state == fresh || c.state == suspended) && c.runs(throw) && len(c.Typ.Returns) > len(results) {
		err = ErrStackOverflow
	}
	if err != nil {
		for _, arg := range args {
			i.heap.Release(arg)
		}
		return 0, nil, err
	}
	code := resumes
	if throw {
		code = throws
	}
	return i.enter(ctx, code, args, cont, results)
}

// enter runs code over args and top pushed on the stack on a synthetic frame,
// moves the values it leaves to results, returning their count, and takes the
// tag a suspension to its root prompt leaves. The frame's returns is the room
// of results, the most values a suspension to the root prompt or a module
// body's completion may deliver to it; its ref is top, borrowed, whose type a
// continuation Invoke's prompt makes takes. Inside a
// running host function the frame goes above the running one and the code
// runs nested on the same interpreter; outside Run the frame replaces the
// module's in slot 0 until the code, run as the root of a Run, returns. Inside
// a finalizer it is ErrHostCall, since VM code may write a global, and any
// other call during Run is ErrInterpreterBusy.
//
// enter takes args and top: a call it starts releases them with the stack, and
// a refused one releases them here.
func (i *Interpreter) enter(ctx context.Context, code []func(*Interpreter), args []types.Boxed, top types.Boxed, results []types.Boxed) (n int, tag *types.Tag, err error) {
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
	case base+len(args)+1 > len(i.stack):
		err = ErrStackOverflow
	}
	if err != nil {
		for _, arg := range args {
			i.heap.Release(arg)
		}
		i.heap.Release(top)
		return 0, nil, err
	}

	copy(i.stack[base:], args)
	i.stack[base+len(args)] = top
	i.sp = base + len(args) + 1
	if nested {
		n, err = i.nest(ctx, base, code, top.Ref(), results)
		tag, i.suspended = i.suspended, nil
		return n, tag, err
	}

	saved := *i.fr
	defer func() {
		if err != nil {
			for i.fp > 1 {
				i.discard(&i.frames[i.fp-1])
				i.fp--
			}
			i.finish()
			for _, value := range i.stack[base:i.sp] {
				i.heap.Release(value)
			}
		}
		i.sp = base
		i.fr = &i.frames[0]
		*i.fr = saved
	}()

	*i.fr = frame{addr: synthetic, returns: len(results), code: code, ref: top.Ref(), bp: base}
	err = i.run(ctx)
	tag, i.suspended = i.suspended, nil
	if err != nil {
		return 0, nil, err
	}
	i.finish()
	return copy(results, i.stack[base:i.sp]), tag, nil
}

// run executes the code of the current frame until it returns or exits.
func (i *Interpreter) run(ctx context.Context) (err error) {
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

// nest runs code over the operands pushed at base on a synthetic frame above
// the running one and moves the values it leaves to results, as enter does.
// The floor keeps handler search, prompt search, and the dispatch recover
// inside the call, so a fault comes back as err and the interpreter returns to
// the state the host function saw.
func (i *Interpreter) nest(ctx context.Context, base int, code []func(*Interpreter), ref int, results []types.Boxed) (n int, err error) {
	fr, fp, floor, hosts, outer, done, saved, regs := i.fr, i.fp, i.floor, i.hosts, i.ctx, i.done, i.frames[i.fp], i.regs
	i.frames[fp] = frame{addr: synthetic, returns: len(results), code: code, ref: ref, bp: base}
	i.fr, i.fp, i.floor, i.hosts = &i.frames[fp], fp+1, fp+1, 0
	i.ctx, i.done = ctx, ctx.Done()
	// A run nested in register code has a budget of its own, and keeps the
	// cells lent to its caller.
	var left, lent int
	if r := i.registers; r != nil {
		left, lent = i.left, r.base
		i.left, r.base = 0, len(r.lent)
	}

	fault, err := dispatch(i)
	if fault != nil {
		err = i.fault(fault)
	}
	if err != nil {
		for i.fp > fp+1 {
			i.discard(&i.frames[i.fp-1])
			i.fp--
		}
		i.finish()
		for _, value := range i.stack[base:i.sp] {
			i.heap.Release(value)
		}
	} else {
		i.finish()
		n = copy(results, i.stack[base:i.sp])
	}
	i.sp = base
	i.fr, i.fp, i.floor, i.hosts, i.ctx, i.done, i.frames[fp], i.regs = fr, fp, floor, hosts, outer, done, saved, regs
	if r := i.registers; r != nil {
		i.left, r.base = left, lent
	}
	return n, err
}

// dispatch runs the threaded loop until the frame ends, a safepoint stops it, or
// a panic unwinds it. Its recover lands a catchable throw/trap
// on a guest handler (reported via caught so Run re-enters here), or wraps an
// uncatchable failure as a RuntimeError. The loop body is the interpreter's hot
// path and is intentionally kept identical regardless of exception support.
func (i *Interpreter) dispatch() (caught bool, err error) {
	defer func() {
		if r := recover(); r != nil {
			i.restoreFrames()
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

	if i.registers != nil {
		return false, i.runUnits()
	}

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
				if f.addr != 0 || i.fp == 1 {
					return false, nil
				}
				i.complete()
				f = i.fr
				code = f.code
				continue
			}
			i.unpark()
		}
	}

	tick := i.left
	if tick == 0 {
		tick = i.tick
	}

	for {
		for f.ip < len(code) {
			tick--
			if tick == 0 {
				tick = i.tick
				if err := i.safepoint(); err != nil {
					i.left = tick
					return false, err
				}
			}

			code[f.ip](i)

			f = i.fr
			code = f.code
		}
		if f.ip != park {
			if f.addr != 0 || i.fp == 1 {
				i.left = tick
				return false, nil
			}
			i.complete()
			f = i.fr
			code = f.code
			continue
		}
		if i.unpark() {
			tick = 1
		}
	}
}

// runUnits runs the exact frames of a program running register code, which
// counts its tick in units of work: a handler costs a sixteenth of one.
func (i *Interpreter) runUnits() error {
	if i.left == 0 {
		i.left = i.quantum()
	}
	f := i.fr
	code := f.code
	for {
		for f.ip < len(code) {
			if i.left--; i.left <= 0 {
				if err := i.refill(); err != nil {
					return err
				}
				// A restored frame runs exact code.
				code = f.code
			}
			ip, fp, left := f.ip, i.fp, i.left
			code[ip](i)
			f = i.fr
			code = f.code
			// A call and a back edge cost a unit, as in register code, which
			// charges its own.
			if i.left == left && (i.fp > fp || i.fp == fp && f.ip <= ip) {
				i.left -= compiled.Grain
			}
			// An exact handler, which may fuse a call, does not say whether it
			// ran host code, after which a cancelled run calls no host again.
			if i.done != nil && f.ip != park {
				select {
				case <-i.done:
					i.restoreFrames()
					return i.ctx.Err()
				default:
				}
			}
		}
		if f.ip == park {
			err := i.stopped
			i.stopped, f.ip = nil, i.parked
			return err
		}
		if f.addr != 0 || i.fp == 1 {
			return nil
		}
		i.complete()
		f = i.fr
		code = f.code
	}
}

// refill runs a safepoint for each tick left has run out by.
func (i *Interpreter) refill() error {
	for i.left <= 0 {
		i.left += i.quantum()
		// A hook reads the frames, and an error leaves them, as exact code does.
		if i.hook != nil {
			i.restoreFrames()
		}
		if err := i.safepoint(); err != nil {
			i.restoreFrames()
			return err
		}
	}
	return nil
}

// quantum is the sixteenths of a unit between two safepoints.
func (i *Interpreter) quantum() int {
	return min(i.tick, math.MaxInt/compiled.Grain) * compiled.Grain
}

// complete ends the module code a Scheduler's root runs, which falls off its
// end: its results are every value it left after its locals, as native module
// completion defines them. Under the root prompt, more results than the
// caller's room raise ErrStackOverflow before anything changes.
func (i *Interpreter) complete() {
	returns := i.sp - i.fr.bp - len(i.zeros[0])
	if k := len(i.prompts) - 1; k >= 0 && i.prompts[k].clause == nil && returns > i.frames[i.prompts[k].fp-1].returns {
		panic(ErrStackOverflow)
	}
	i.fr.returns = returns
	i.retire(true)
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
		i.samples.Add(addr, ip, instr.Opcode(i.instrs[addr][ip]))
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
	if n := len(i.prompts); n > 0 && i.prompts[n-1].fp >= i.fp {
		i.finish()
	}
}

// encoder and decoder lend the interpreter's scratch, reset for one
// conversion; the caller gives it back by assigning it to enc or dec when the
// conversion is done. A nested conversion finds none and gets its own.
func (i *Interpreter) encoder(r *Registry) *Encoder {
	e := i.enc
	if e == nil {
		e = &Encoder{}
	}
	i.enc = nil
	e.reset(i, r)
	return e
}

func (i *Interpreter) decoder(r *Registry) *Decoder {
	d := i.dec
	if d == nil {
		d = &Decoder{}
	}
	i.dec = nil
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
	i.pinned = 0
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
		case *types.StructLiteral:
			structure := types.NewStruct(&i.heap, value.Typ)
			boxed = types.BoxRef(i.heap.Add(structure))
			for index, elem := range value.Fields {
				queue = append(queue, elem)
				slots = append(slots, func(value types.Boxed) {
					structure.SetField(index, value)
				})
			}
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
			// The pool's own entries load before what they nest.
			if head < len(constants) {
				i.pinned = addr + 1
			}
		}
	}

	i.heap.Recount(i.constants)
	// The load holds every word until each entry is stored: a repeated key may
	// replace the only one that held a value a later entry names.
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
	for _, l := range literals {
		for _, word := range l.words {
			i.heap.Release(word)
		}
	}
}

// fit grows the per-function tables to n entries, keeping what they hold.
func (i *Interpreter) fit(n int) {
	i.instrs = slices.Grow(i.instrs, max(n-len(i.instrs), 0))[:max(n, len(i.instrs))]
	i.handlers = slices.Grow(i.handlers, max(n-len(i.handlers), 0))[:max(n, len(i.handlers))]
}

// seed restores each global from its declaration rather than its previous value.
func (i *Interpreter) seed() {
	for idx, typ := range i.globalTypes {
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
	i.instrs[addr] = fn.Code
	i.handlers[addr] = fn.Handlers
	i.code[addr], i.traps[addr] = i.compile(fn, i.exactOnly())
	if i.registers != nil {
		i.attachRegisters(addr, fn)
	}
	i.zeros[addr] = types.Zeros(fn.Locals)
	if dynamic {
		i.dynamic[addr] = true
	}
}

// exactOnly reports that functions compile to exact code: each tick is one
// instruction, or register code runs on it.
func (i *Interpreter) exactOnly() bool {
	return i.tick == 1 || i.registers != nil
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
		globals:     i.globalDecls(),
		globalTypes: i.globalTypes,
		exact:       exact,
		breadth:     i.breadth,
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
// slice is a new array of the elements start through end of the array array
// refers to.
func (i *Interpreter) slice(array types.Boxed, start, end int) types.Value {
	if array.Kind() != types.KindRef {
		panic(ErrTypeMismatch)
	}
	source := i.heap.At(array.Ref())
	if view, ok := source.(*HostArray); ok {
		switch view.typ.ElemKind {
		case types.KindI1, types.KindI8, types.KindI32, types.KindI64, types.KindF32, types.KindF64:
			value, err := view.Clone(i)
			if err != nil {
				panic(err)
			}
			source = value
		default:
			if start < 0 || end > view.Len() || start > end {
				panic(ErrIndexOutOfRange)
			}
			out := types.NewArray(&i.heap, view.typ, 0)
			_ = i.lend(array.Ref(), start, end-start, func(vals []types.Boxed) error {
				out.Append(vals...)
				return nil
			})
			return out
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
		out := types.NewArray(&i.heap, source.Typ, end-start)
		out.Copy(0, source, start, end-start)
		return out
	default:
		panic(ErrTypeMismatch)
	}
}

// lend calls use with the n elements from from of the array at addr, each
// lent until use returns.
func (i *Interpreter) lend(addr, from, n int, use func(vals []types.Boxed) error) error {
	vals := make([]types.Boxed, 0, min(n, length(i.heap.At(addr))))
	defer func() {
		for _, v := range vals {
			i.heap.Release(v)
		}
	}()
	for k := range n {
		vals = append(vals, i.arrayGet(addr, from+k))
	}
	return use(vals)
}

// releaseThree releases the references of a, b and c as releaseTwo does.
func (i *Interpreter) releaseThree(a, b, c types.Boxed) {
	defer i.heap.Release(c)
	i.releaseTwo(a, b)
}

// releaseTwo releases the references of a and then b, b also when a's Close
// panics.
func (i *Interpreter) releaseTwo(a, b types.Boxed) {
	defer i.heap.Release(b)
	i.heap.Release(a)
}

// yield replaces the n operands on top of the stack with a reference to addr,
// then releases each: a Close that panics finds the result in place.
func (i *Interpreter) yield(n, addr int) {
	base := i.sp - n
	rest := i.stack[base:i.sp]
	var first types.Boxed
	if n > 0 {
		first, rest = rest[0], rest[1:]
	}
	i.stack[base] = types.BoxRef(addr)
	i.sp = base + 1
	i.heap.Release(first)
	for _, w := range rest {
		i.heap.Release(w)
	}
}

// contNew replaces the callee on top of the stack with a fresh continuation
// over it. A host callee becomes a body that runs it once.
func (i *Interpreter) contNew() {
	ref := i.stack[i.sp-1]
	if ref.Kind() != types.KindRef {
		panic(ErrTypeMismatch)
	}
	i.stack[i.sp-1] = types.BoxRef(i.heap.Add(i.over(ref)))
	i.heap.Release(ref)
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
			m.Store(c.word(key), c.word(value))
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
// are the same word, a reference is one to the copy, lent: the copier holds one
// to each until the copy ends.
func (c *copier) word(w types.Boxed) types.Boxed {
	if w.Kind() != types.KindRef || w.Ref() == 0 {
		return w
	}
	addr := w.Ref()
	if d, ok := c.seen[addr]; ok {
		return d
	}
	if !c.src.heap.Alive(addr) {
		panic(ErrSegmentationFault)
	}
	h := &c.dst.heap
	var d int
	switch v := c.src.heap.At(addr).(type) {
	case types.String, types.I64:
		d = h.Add(v)
	case types.TypedArray[bool]:
		d = h.Add(v.Clone())
	case types.TypedArray[int8]:
		d = h.Add(v.Clone())
	case types.TypedArray[int32]:
		d = h.Add(v.Clone())
	case types.TypedArray[int64]:
		d = h.Add(v.Clone())
	case types.TypedArray[float32]:
		d = h.Add(v.Clone())
	case types.TypedArray[float64]:
		d = h.Add(v.Clone())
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
	return out
}

// cont returns dst's address of a fresh continuation over a copy of v's
// callee. A continuation that has run, a walker, and a host body are not
// copied.
func (c *copier) cont(v *Continuation) int {
	if v.state != fresh || v.held == 0 || v.cursor != nil {
		panic(ErrTypeMismatch)
	}
	return c.dst.heap.Add(c.dst.over(c.word(types.BoxRef(v.held))))
}

// over returns a fresh continuation over callee, which it retains. A host callee
// becomes a body that runs it once; a resume after it suspends returns the
// values it delivers, the tag's returns, as the call's own, as a suspended host
// call at a CALL does.
func (i *Interpreter) over(callee types.Boxed) *Continuation {
	c := &Continuation{held: callee.Ref()}
	switch fn := i.heap.At(c.held).(type) {
	case *types.Function:
		c.Typ = fn.Typ
	case *types.Closure:
		c.Typ = fn.Typ
	case *HostFunction:
		c.Typ = fn.Typ
		called := false
		c.Fn = func(i *Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
			if !called {
				called = true
				n, tag, err := fn.Fn(i, params, results)
				if err == nil && tag != nil && !slices.EqualFunc(tag.Type.Returns, fn.Typ.Returns, types.Type.Equals) {
					i.drop(results, n)
					return 0, nil, ErrTypeMismatch
				}
				return n, tag, err
			}
			for k, param := range params {
				i.heap.Retain(param)
				results[k] = param
			}
			return len(params), nil, nil
		}
	default:
		panic(ErrTypeMismatch)
	}
	i.heap.Retain(callee)
	return c
}

// iter replaces the container on top of the stack with a walker over it, a
// continuation that retains the container and suspends with the tag
// at idx once per element of the family op names: a map's entries in
// insertion order, a host map's from a snapshot copy; an array's elements,
// reading the length at every step so an element appended during the walk is
// walked too; a string's runes.
func (i *Interpreter) iter(op instr.Opcode, idx int) {
	if i.sp == 0 {
		panic(ErrStackUnderflow)
	}
	ref, tag := i.stack[i.sp-1], i.tags[idx]
	if ref.Kind() != types.KindRef || i.heap.At(ref.Ref()) == nil || len(tag.Type.Returns) != 0 {
		panic(ErrTypeMismatch)
	}
	addr, pair := ref.Ref(), len(tag.Type.Params) == 2
	cur := &cursor{pair: pair}
	switch v := i.heap.At(addr); op {
	case instr.MAP_ITER:
		typ, ok := v.Type().(*types.MapType)
		if !ok || !accepts(tag, []types.Type{typ.Key}, []types.Type{typ.Key, typ.Elem}) {
			panic(ErrTypeMismatch)
		}
		m, ok := v.(*types.Map)
		if !ok {
			host, ok := v.(*HostMap)
			if !ok {
				panic(ErrTypeMismatch)
			}
			// The walk is over a VM copy, which the walker alone holds.
			copied, err := host.Clone(i)
			if err != nil {
				panic(err)
			}
			addr, m = i.heap.Add(copied), copied
		}
		cur.family, cur.m = walkMap, *types.NewMapIterator(m)
	case instr.ARRAY_ITER:
		typ, ok := v.Type().(*types.ArrayType)
		if !ok || !accepts(tag, []types.Type{typ.Elem}, []types.Type{types.TypeI32(), typ.Elem}) {
			panic(ErrTypeMismatch)
		}
		_, cur.host = v.(*HostArray)
		cur.family = walkArray
	default:
		text, ok := v.(types.String)
		if !ok || !accepts(tag, []types.Type{types.TypeI32()}, []types.Type{types.TypeString()}) {
			panic(ErrTypeMismatch)
		}
		cur.family, cur.s = walkString, *types.NewStringIterator(text)
		if tag.Type.Params[0].Kind() == types.KindI32 {
			cur.family = walkRune
		}
	}
	cur.addr = addr
	fn := func(i *Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
		values, ok := cur.next(i, results[:0])
		if !ok {
			return len(values), nil, nil
		}
		return len(values), tag, nil
	}
	if addr == ref.Ref() {
		i.heap.Retain(ref)
	}
	i.stack[i.sp-1] = types.BoxRef(i.heap.Add(&Continuation{Typ: walked, Fn: fn, held: addr, tag: tag, cursor: cur}))
	i.heap.Release(ref)
}

// resume runs the continuation on top of the operand stack, [args... cont] or
// [exn cont] when throw, under cl; a nil cl is the host root. It returns with
// the continuation running above the resumer, finished, or suspended to cl.
// Resuming a body in Fn or a fresh one by throw ends it and throws at the
// resumer.
func (i *Interpreter) resume(cl *clause, throw bool) {
	if i.sp == 0 {
		panic(ErrStackUnderflow)
	}
	box := i.stack[i.sp-1]
	if box.Kind() != types.KindRef {
		panic(ErrTypeMismatch)
	}
	addr := box.Ref()
	c, ok := i.heap.At(addr).(*Continuation)
	if !ok {
		panic(ErrTypeMismatch)
	}
	if !throw && cl != nil && c.cursor != nil && i.step(c, cl, addr) {
		return
	}
	switch c.state {
	case consumed:
		panic(ErrContinuationConsumed)
	case running:
		panic(ErrContinuationRunning)
	}
	n := c.arity(i.tags, throw)
	if i.sp < n+1 {
		panic(ErrStackUnderflow)
	}
	base := i.sp - 1 - n
	if cl == nil && base != i.fr.bp {
		panic(ErrTypeMismatch)
	}
	width := 1
	if cl != nil {
		width = cl.width
	}

	switch {
	case !c.runs(throw):
		exc := i.stack[base]
		c.consume(&i.heap)
		i.heap.Dec(addr)
		i.sp = base
		i.raise(exc)
	case c.bare():
		c.consume(&i.heap)
		i.heap.Dec(addr)
		i.sp--
		i.fr.ip += width
	case c.Fn != nil:
		i.prompts = append(i.prompts, prompt{fp: i.fp, sp: base, cont: addr, clause: cl})
		i.sp--
		i.call(c, n, width)
	case c.state == fresh:
		i.start(c, cl, addr, base, n, width)
	default:
		i.restore(c, cl, addr, base, n, width, throw)
	}
}

// step runs the built-in walker c, whose handle addr is on top of the stack,
// one step in place, as call and suspend would, and reports whether it did.
// It does when c steps in place (Continuation.steps) and cl takes the walker's
// tag, and declines otherwise before anything changes. An element goes under
// the same handle and the frame jumps to the clause. The end of the walk falls
// through the RESUME.
func (i *Interpreter) step(c *Continuation, cl *clause, addr int) bool {
	base := i.sp - 1
	tag := c.label(i.tags)
	at := cl.find(i, tag)
	if at < 0 || !c.steps(&i.heap, addr) || base+len(tag.Type.Params)+1 > len(i.stack) {
		return false
	}
	values, more := i.advance(c, addr, i.stack[base:base:len(i.stack)])
	if !more {
		i.sp = base
		i.fr.ip += cl.width
		return true
	}
	i.stack[base+len(values)] = types.BoxRef(addr)
	i.sp = base + len(values) + 1
	i.fr.ip += cl.width + cl.offsets[at]
	i.fr.clause = at + 1
	return true
}

// advance runs one step of the built-in walker c, which steps in place, through
// its handle addr: it appends the element's values to dst and reports true, or,
// at the end of the walk, consumes c and releases addr, the reference its
// resumer held. The threaded step and the native walker step both run it. No
// guest code runs inside a step, so c is marked consumed while it runs: a step
// that panics, on an allocation the heap refuses, leaves c consumed, as a
// failed body is.
func (i *Interpreter) advance(c *Continuation, addr int, dst []types.Boxed) ([]types.Boxed, bool) {
	c.state = consumed
	values, more := c.cursor.next(i, dst)
	if !more {
		c.consume(&i.heap)
		i.heap.Dec(addr)
		return values, false
	}
	c.state = suspended
	return values, true
}

// start enters the callee of a fresh guest continuation with the n values at
// base as its arguments. The engine counts the callee, which no CALL hook
// counts, toward its native code, and runs a plain function's body in that
// code when it can (engine.start).
func (i *Interpreter) start(c *Continuation, cl *clause, addr, base, n, width int) {
	code, upvals := c.held, []types.Boxed(nil)
	if closure, ok := i.heap.At(c.held).(*types.Closure); ok {
		code, upvals = int(closure.Fn), closure.Upvals
	}
	if i.jit != nil && i.jit.policy.live() {
		i.jit.policy.cold(i, code)
		if code == c.held && i.jit.start(i, c, cl, addr, base, width) {
			return
		}
	}
	locals := len(i.zeros[code])
	switch {
	case i.fp == len(i.frames):
		panic(ErrFrameOverflow)
	case base+n+locals > len(i.stack):
		panic(ErrStackOverflow)
	}
	if code == 0 {
		// The module body Run hands a Scheduler takes over the module frame's
		// locals, host-set ones included, and leaves zeros in their place.
		copy(i.stack[base+n:base+n+locals], i.stack[:locals])
		copy(i.stack[:locals], i.zeros[0])
	} else {
		copy(i.stack[base+n:base+n+locals], i.zeros[code])
	}
	i.prompts = append(i.prompts, prompt{fp: i.fp, sp: base, cont: addr, clause: cl})
	i.fr.ip += width
	f := &i.frames[i.fp]
	*f = frame{addr: code, returns: len(c.Typ.Returns), code: i.code[code], upvals: upvals, ref: c.held, release: c.held != 0, bp: base}
	c.state, c.held = running, 0
	i.sp = base + n + locals
	i.fp++
	i.fr = f
}

// restore re-enters the frames of a suspended guest continuation, in their
// native code when it can (engine.restore). The n values at base are
// delivered as the results of its pending suspend, or, when throw, the one
// value is thrown at it. When the suspension came from a body in Fn,
// the innermost captured prompt, that body takes them at its resumer's RESUME
// instead; when that prompt marks a guest body whose tail call suspended,
// leaving it no frames, they are its returns.
func (i *Interpreter) restore(c *Continuation, cl *clause, addr, base, n, width int, throw bool) {
	if !throw && i.jit != nil && i.jit.policy.live() && i.jit.restore(i, c, cl, addr, base, width) {
		return
	}
	size, count := len(c.stack), len(c.frames)
	delivered := n
	if throw {
		delivered = 0
	}
	switch {
	case i.fp+count > len(i.frames):
		panic(ErrFrameOverflow)
	case base+size+delivered > len(i.stack):
		panic(ErrStackOverflow)
	}
	exc := i.stack[base]
	copy(i.stack[base+size:base+size+delivered], i.stack[base:base+delivered])
	i.fr.ip += width
	short := i.splice(c, cl, addr, base)
	if i.jit != nil {
		// A frame that left native code runs unobserved code; its next loop
		// header enters native code again.
		i.jit.rethread(i, i.fp-count)
	}
	i.fr = &i.frames[i.fp-1]
	i.sp = base + size + delivered
	c.frames, c.stack, c.prompts = c.frames[:0], c.stack[:0], c.prompts[:0]
	c.state = running
	if short {
		// The registers do not fit here; exact frames need only the image.
		i.restoreFrames()
	}
	if p := i.prompts[len(i.prompts)-1]; p.fp == i.fp {
		inner := i.heap.At(p.cont).(*Continuation)
		if inner.Fn == nil && !throw {
			// A guest body whose tail call suspended left no frames: the
			// values are its returns, past its resumer's RESUME.
			i.finish()
			return
		}
		i.fr.ip -= p.clause.width
		if throw {
			i.finish()
			i.raise(exc)
			return
		}
		i.call(inner, n, p.clause.width)
		return
	}
	if throw {
		i.fr.ip--
		i.raise(exc)
	}
}

// splice puts the image of the suspended c back at base under a prompt of cl,
// which holds the handle at addr. It reports whether a register frame does not
// fit on the stack there.
func (i *Interpreter) splice(c *Continuation, cl *clause, addr, base int) bool {
	copy(i.stack[base:], c.stack)
	i.prompts = append(i.prompts, prompt{fp: i.fp, sp: base, cont: addr, clause: cl})
	for _, p := range c.prompts {
		p.fp += i.fp
		p.sp += base
		i.prompts = append(i.prompts, p)
	}
	count := len(c.frames)
	copy(i.frames[i.fp:], c.frames)
	short := false
	for idx := range count {
		f := &i.frames[i.fp+idx]
		f.bp += base
		short = short || f.routine != nil && f.bp+f.routine.size > len(i.stack)
	}
	i.fp += count
	return short
}

// call runs the Fn of c, whose prompt is the innermost and above every frame,
// over the n values at the prompt's sp, with the resumer at its RESUME of
// width. Fn's results sit above the values, max(c's returns, breadth) of them
// zeroed, inside sp, as a HostFunction's do. A return falls through the
// RESUME, a suspension suspends from the prompt, and an error, a panic, or a
// count of values the type or tag does not take ends c and raises at the
// RESUME.
func (i *Interpreter) call(c *Continuation, n, width int) {
	p := i.prompts[len(i.prompts)-1]
	top := p.sp + n
	room := max(len(c.Typ.Returns), i.breadth)
	if top+room > len(i.stack) {
		i.finish()
		panic(ErrStackOverflow)
	}
	results := i.stack[top : top+room : top+room]
	clear(results)
	i.sp = top + room
	c.state = running
	i.hosts++
	k, tag, err := c.Fn(i, i.stack[p.sp:top:top], results)
	i.hosts--
	want := len(c.Typ.Returns)
	if tag != nil {
		want = len(tag.Type.Params)
	}
	if err == nil && (k != want || k > room) {
		i.drop(results, k)
		err = ErrTypeMismatch
	}
	if err != nil {
		i.sp = top
		i.finish()
		panic(err)
	}
	for _, arg := range i.stack[p.sp:top] {
		i.heap.Release(arg)
	}
	copy(i.stack[p.sp:], results[:k])
	i.sp = p.sp + k
	if tag != nil {
		i.suspend(tag, width, false)
		return
	}
	i.finish()
	i.fr.ip += width
}

// pause ends the call of fn at a CALL whose Fn returned anything but its
// returns, the one cold exit of the generated call: it raises err at the CALL;
// with k values written to the results at top and tag, it suspends with tag
// when the values are tag's params and tag returns fn's returns, which a
// resume delivers as the call's own; and otherwise it releases them and raises
// ErrTypeMismatch at the CALL, as a wrong count ends a continuation body. base is where the call's arguments and callee start. A
// tail call's frame leaves as its return would once the suspension cannot
// fail (suspend), so that the resume delivers to its caller, past that
// caller's CALL; a frame that is a root's leaves its prompt nothing to resume
// but the delivered values.
func (i *Interpreter) pause(fn *HostFunction, tag *types.Tag, k int, err error, base, top int, tail bool) {
	if err != nil {
		i.sp = top
		panic(err)
	}
	room := i.sp - top
	if tag == nil || k != len(tag.Type.Params) || k > room || !slices.EqualFunc(tag.Type.Returns, fn.Typ.Returns, types.Type.Equals) {
		i.drop(i.stack[top:i.sp], k)
		i.sp = top
		panic(ErrTypeMismatch)
	}
	i.consume(i.stack[base:top])
	copy(i.stack[base:], i.stack[top:top+k])
	i.sp = base + k
	i.suspend(tag, 1, tail)
}

// consume releases the arguments a host body borrowed. Each word goes before
// its count, so a Close that panics leaves none without one.
func (i *Interpreter) consume(args []types.Boxed) {
	for k, v := range args {
		if v.IsRef() {
			args[k] = types.BoxedNull
			i.heap.Release(v)
		}
	}
}

// drop releases the values a host body wrote to results before the count k it
// reported proved wrong, at most every value results holds. It clears each
// slot before releasing it, so a stack sweep after a panicking release (a
// value's Close) does not release a value again.
func (i *Interpreter) drop(results []types.Boxed, k int) {
	for j := range results[:min(max(k, 0), len(results))] {
		v := results[j]
		results[j] = 0
		i.heap.Release(v)
	}
}

// suspend suspends with tag the running frame at an instruction of width, its
// params on top of the stack, or, when the innermost prompt lies above every
// frame, the body in Fn that prompt marks, at its resumer's RESUME. It
// captures the frames, stack, and prompts above the innermost prompt that
// takes tag, a body in Fn staying the innermost, and delivers the params and
// the continuation, under the same reference unless another one is left, to
// that prompt's clause. Nothing changes before the search and the new
// handle's allocation succeed: a failure ends a body in Fn and raises at the
// instruction. A host call's floor pins the prompts below it; a native
// activation's floor escapes, so that engine.reenter searches again once it
// has materialized the frames below. With tail, the running frame, unless it
// is the module's, made the instruction as a tail call: it leaves, as its
// return would, once the suspension cannot fail, so its handlers see a
// failure, and the resume delivers to its caller.
func (i *Interpreter) suspend(tag *types.Tag, width int, tail bool) {
	n := len(tag.Type.Params)
	if i.sp < n {
		panic(ErrStackUnderflow)
	}
	k, at := len(i.prompts)-1, -1
	for ; k >= 0 && i.prompts[k].fp >= i.floor; k-- {
		cl := i.prompts[k].clause
		if cl == nil {
			at = 0
			break
		}
		if at = cl.find(i, tag); at >= 0 {
			break
		}
	}
	if at < 0 {
		// A host call stands on a synthetic frame; a native activation's
		// stand-in runs its function, whose run may hold prompts of its own.
		if i.floor > 0 && i.frames[i.floor-1].addr != synthetic {
			panic(escape{err: ErrUnhandledTag, retry: func() { i.suspend(tag, width, tail) }})
		}
		k = -1
	}
	var (
		err  error
		next *Continuation
		ref  int
	)
	switch {
	case k < 0:
		err = ErrUnhandledTag
	case i.prompts[k].sp+n+1 > len(i.stack), i.prompts[k].clause == nil && n+1 > i.frames[i.prompts[k].fp-1].returns:
		// The root prompt delivers to the caller's results, whose room
		// bounds it as the stack does.
		err = ErrStackOverflow
	default:
		// Invoke's prompt makes its continuation now, of its callee's type.
		ref = i.prompts[k].cont
		if ref == 0 {
			next = &Continuation{Typ: i.heap.At(i.frames[i.prompts[k].fp-1].ref).Type().(*types.FunctionType)}
		} else if i.heap.Count(ref) > 1 {
			next = &Continuation{}
		}
		if next != nil && !completes(func() { ref = i.heap.Add(next) }) {
			err = ErrHeapExhausted
		}
	}
	if err != nil {
		i.finish()
		panic(err)
	}
	if tail && i.fp > 1 {
		f, end := i.fr, i.sp-n
		for _, v := range i.stack[f.bp:end] {
			i.heap.Release(v)
		}
		copy(i.stack[f.bp:], i.stack[end:i.sp])
		i.sp = f.bp + n
		if f.release {
			i.heap.Dec(f.ref)
		}
		f.code = nil
		i.fp--
		i.fr = &i.frames[i.fp-1]
	} else {
		i.fr.ip += width
	}

	p := i.prompts[k]
	c := next
	if p.cont != 0 {
		c = i.heap.At(p.cont).(*Continuation)
	}
	end := i.sp - n
	i.capture(c, p, k, end)
	copy(i.stack[p.sp:], i.stack[end:i.sp])
	clear(i.stack[p.sp+n : i.sp])
	i.prompts = i.prompts[:k]
	i.fp = p.fp
	i.fr = &i.frames[i.fp-1]
	i.sp = p.sp + n

	c.state, c.tag, c.mark = suspended, tag, 0
	if c != next && next != nil {
		c.move(next)
		i.heap.Dec(p.cont)
	}
	i.stack[i.sp] = types.BoxRef(ref)
	i.sp++
	i.deliver(p.clause, tag)
}

// capture moves the frames above the prompt p, at k, and the stack from p.sp
// up to end into the image of c, and takes the frames off.
func (i *Interpreter) capture(c *Continuation, p prompt, k, end int) {
	c.frames = append(c.frames[:0], i.frames[p.fp:i.fp]...)
	// An image is the same whichever tier wrote it, so either resumes it: the
	// root frame of each continuation in it (anchor below) owns its
	// function's reference, though a threaded tail call left it none, and
	// every other frame borrows a plain function the constant pool holds, as
	// a native call of one releases nothing.
	for idx := range c.frames {
		f := &c.frames[idx]
		f.bp -= p.sp
		f.mark = 0
		// A register frame keeps its registers; it waits for what the frame
		// above it, or the suspension, delivers.
		if f.routine != nil {
			if idx < len(c.frames)-1 {
				f.ip = f.next()
			}
			f.phase, f.code = waiting, f.routine.resume
		}
		if idx > 0 && f.release && f.ref == f.addr && f.ref < i.pinned {
			i.heap.Dec(f.ref)
			f.release = false
		}
	}
	c.stack = append(c.stack[:0], i.stack[p.sp:end]...)
	c.prompts = append(c.prompts[:0], i.prompts[k+1:]...)
	for idx := range c.prompts {
		c.prompts[idx].fp -= p.fp
		c.prompts[idx].sp -= p.sp
	}
	i.anchor(c.frames, 0)
	for _, q := range c.prompts {
		i.anchor(c.frames, q.fp)
	}
	for idx := p.fp; idx < i.fp; idx++ {
		i.frames[idx] = frame{}
	}
}

// deliver ends a suspension with tag to cl, whose params and handle are on
// top of the stack: the host root, a nil cl, leaves tag to its caller, and a
// RESUME's clause moves the resumer, past the RESUME, to the clause that
// takes tag.
func (i *Interpreter) deliver(cl *clause, tag *types.Tag) {
	if cl == nil {
		i.suspended = tag
		return
	}
	at := cl.find(i, tag)
	i.fr.ip += cl.offsets[at]
	i.fr.clause = at + 1
}

// raise throws exc at the running frame as THROW does.
func (i *Interpreter) raise(exc types.Boxed) {
	if fp, h, ok := i.handler(); ok {
		i.land(fp, h, exc)
		return
	}
	panic(escape{err: i.uncaught(exc), exc: exc, retry: func() { i.raise(exc) }})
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

		result, err := array.Index(i, at)
		if err != nil {
			panic(err)
		}
		return result
	default:
		panic(ErrTypeMismatch)
	}
}

// arraySet writes val, whose reference it releases, to the element at at of the
// array at addr.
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
		array[at] = i.unboxI64(&val)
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
		array.SetIndex(at, val)
		i.heap.Release(val)
	case *HostArray:
		if err := array.SetIndex(i, at, val); err != nil {
			panic(err)
		}
		i.heap.Release(val)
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
	exc, ok := i.wrap(err)
	if !ok {
		return false
	}
	i.land(fp, h, exc)
	return true
}

// anchor makes the frame at of an image own its function's reference. A
// continuation whose tail call suspended left the image no frame there.
func (i *Interpreter) anchor(frames []frame, at int) {
	if at < len(frames) && frames[at].ref > 0 && !frames[at].release {
		i.heap.Inc(frames[at].ref, 1)
		frames[at].release = true
	}
}

// handler walks frames from innermost outward, down to floor, for the first
// protected region covering the active instruction: the throwing site in the
// top frame, the call site (ip-1, CALL/RETURN_CALL are one byte) in each
// suspended caller.
func (i *Interpreter) handler() (int, instr.Handler, bool) {
	i.restoreFrames()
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
// The Error may pass the heap limit, so that exhaustion reaches its handler,
// unless an earlier Error that passed it is still in use. It reports false when
// the Error finds no room.
func (i *Interpreter) wrap(err error) (exc types.Boxed, ok bool) {
	value := types.WrapError(ErrorCode(err), err)
	limit := i.heap.Limit()
	lifted := limit > 0 && !i.overdrawn()
	if lifted {
		i.heap.SetLimit(0)
		defer i.heap.SetLimit(limit)
	}
	defer func() {
		if r := recover(); r != nil {
			if e, exhausted := r.(error); !exhausted || !errors.Is(e, ErrHeapExhausted) {
				panic(r)
			}
		}
	}()
	addr := i.heap.Add(value)
	if lifted && i.heap.Live() > limit {
		i.overdraft = overdraft{addr: addr, err: value}
	}
	return types.BoxRef(addr), true
}

// overdrawn reports whether the Error that passed the heap limit is still in
// use.
func (i *Interpreter) overdrawn() bool {
	o := i.overdraft
	return o.err != nil && i.heap.Alive(o.addr) && i.heap.At(o.addr) == types.Value(o.err)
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
	i.finish()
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

// discard releases an unwound frame's function reference. Operand slots are
// released by land in one sweep, and the continuations the frames ran by
// finish once the unwinding stops.
func (i *Interpreter) discard(f *frame) {
	if f.release {
		i.heap.Dec(f.ref)
	}
	f.code = nil
	f.upvals = nil
}

// finish ends every continuation whose prompt is at or above the frame count:
// those whose frames left by returning or unwinding, and a body in Fn that
// failed. It consumes each and releases the reference its prompt owned; the
// prompt of an Invoke owns none.
func (i *Interpreter) finish() {
	for k := len(i.prompts) - 1; k >= 0 && i.prompts[k].fp >= i.fp; k-- {
		cont := i.prompts[k].cont
		i.prompts = i.prompts[:k]
		if cont == 0 {
			continue // Invoke's prompt owns no continuation until it suspends.
		}
		i.heap.At(cont).(*Continuation).consume(&i.heap)
		i.heap.Dec(cont)
	}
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
	if e, ok := r.(escape); ok {
		i.heap.Release(e.exc)
	}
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
		if f, ok := i.jit.suspended(i, slot); ok {
			return f
		}
	}
	f := &i.frames[slot]
	// A frame that waits stands where its ip says: below a call, past it; while
	// a host function runs, at the CALL.
	if f.routine != nil && f.phase == standing && slot < i.fp-1 {
		return types.Frame{Func: f.addr, IP: f.next()}
	}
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

// unboxI64 consumes the i64 in slot: a slot whose heap cell it releases is
// left holding none, so a trap that unwinds the stack does not release the cell
// again. It does not use deref: its generic assertion costs threaded wide
// i64 kernels 5%.
func (i *Interpreter) unboxI64(slot *types.Boxed) int64 {
	val := *slot
	if val.Kind() != types.KindRef {
		return val.I64()
	}
	addr := val.Ref()
	v, ok := i.heap.At(addr).(types.I64)
	if !ok {
		panic(ErrTypeMismatch)
	}
	*slot = types.BoxI64(0)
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

// foreign reports whether val is a container of another heap.
func (i *Interpreter) foreign(val types.Value) bool {
	c, ok := val.(interface{ Heap() *types.Heap })
	return ok && c.Heap() != &i.heap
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
		i.expose()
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
	i.detachRegisters(addr)
	delete(i.dynamic, addr)
}

// aliasable reports whether val is a pointer, the only shape two slots can
// share. A pointer is stored directly in the interface word and is comparable,
// so the interface itself keys the index.
func aliasable(val types.Value) bool {
	typ := reflect.TypeOf(val)
	return typ != nil && typ.Kind() == reflect.Pointer
}

// detach returns a typed array in a header of its own, its elements shared,
// and any other value as it is. Every typed array crossing to or from the host
// passes it, so native code appends to the header the heap holds without
// changing the length the host's slice has.
func detach(val types.Value) types.Value {
	switch v := val.(type) {
	case types.TypedArray[bool]:
		return v
	case types.TypedArray[int8]:
		return v
	case types.TypedArray[int32]:
		return v
	case types.TypedArray[int64]:
		return v
	case types.TypedArray[float32]:
		return v
	case types.TypedArray[float64]:
		return v
	}
	return val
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

// accepts reports whether the params of tag match one of the shapes.
func accepts(tag *types.Tag, shapes ...[]types.Type) bool {
	for _, shape := range shapes {
		if len(shape) != len(tag.Type.Params) {
			continue
		}
		match := true
		for idx, want := range tag.Type.Params {
			match = match && want.Cast(shape[idx])
		}
		if match {
			return true
		}
	}
	return false
}

// length is the number of elements of the array value, arrayGet's bound.
func length(v types.Value) int {
	switch v := v.(type) {
	case types.TypedArray[bool]:
		return len(v)
	case types.TypedArray[int8]:
		return len(v)
	case types.TypedArray[int32]:
		return len(v)
	case types.TypedArray[int64]:
		return len(v)
	case types.TypedArray[float32]:
		return len(v)
	case types.TypedArray[float64]:
		return len(v)
	case *types.Array:
		return v.Len()
	case *HostArray:
		return v.Len()
	}
	panic(ErrTypeMismatch)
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
