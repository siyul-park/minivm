// Package interp executes verified programs and connects them to Go. A function
// runs as stack code, register code, or native code (docs/architecture.md).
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
	"github.com/siyul-park/minivm/prof"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"
)

// Interpreter executes a program.
type Interpreter struct {
	// ctx is non-nil only while Run is executing and is cleared before Run returns.
	//
	//lighthouse:disable-next-line design/no-stored-context -- it holds the context of one Run only; as a parameter it would pass through every opcode handler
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
	// hot is the work, in grain to the unit, that makes a native entry due.
	hot int64
	// queue is the JIT's WithQueue setting.
	queue  int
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
	// functions is, per address, what the interpreter knows of the function there.
	functions []*function
	// registers is set when the interpreter runs register code, regs the
	// registers of the running register frame.
	registers *registers
	regs      window
	module    *types.Function
	// roots are, by frame slot, the records of the frames that run the code a
	// host call runs.
	roots []function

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
	// activations suspended under a call they made (engine.bridgeCall): no handler
	// search crosses it, and a panic it does not catch above it unwinds to
	// their owner.
	floor int
	gas   int64

	tick int
	// left is what remains of share, the work granted last, in sixteenths of a
	// unit, and wait the work until the next tick. All go on across runs, so the
	// short slices of Resume, Invoke, and Throw reach the safepoint a long one
	// does.
	left, share, wait int
	fuel              int64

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

// frame is one activation of fn. ip is where it goes on: at its instruction
// while it runs, past its CALL or RESUME while another frame runs above it.
type frame struct {
	fn     *function
	upvals []types.Boxed

	ref     int
	release bool
	// phase says in which form the frame is.
	phase phase

	// mark names the native suspension point that wrote this frame of an
	// image, whose rewind entry alone resumes it natively; zero otherwise.
	mark uint32

	ip int
	bp int

	// at is the node a register frame stands at, kept the params it holds no
	// count for.
	at   *node
	kept uint64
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

// The budget (docs/architecture.md, Budget) is counted in grain to the unit of
// work. Frame entries, taken back edges, resumes, and caught throws spend it
// from left as their last step; register code takes what its blocks cost. Once
// left runs out, dispatch refills it.

// grain is the sixteenths of a unit of work, one for each instruction, so that a
// tick costs stack code, which counts per handler, what it costs register code.
const grain = 16

// idle is the bit of a frame's ip that ends dispatch's loop when the budget is
// spent: past any code, so the test the loop makes anyway finds it.
const idle = 1 << 62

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
// once with a throwaway stackCompiler at package initialization:
// stackHandlers[instr.CALL] is set by its composite literal, the init that follows
// fills only nil entries, and the handler reads nothing of the compiler.
var calls = func() []func(*Interpreter) {
	call := stackHandlers[instr.CALL](&stackCompiler{})
	return []func(*Interpreter){func(i *Interpreter) {
		i.prompts = append(i.prompts, prompt{fp: i.fp, sp: i.fr.bp})
		call(i)
	}}
}()

// resumes and throws are the code of the host root of Resume over operands
// [args... cont] and of Throw over [exc cont]: a RESUME and a RESUME_THROW with
// no clause, which takes every tag.
var (
	resumes = []func(*Interpreter){func(i *Interpreter) { i.resume(nil, false); i.spend(grain) }}
	throws  = []func(*Interpreter){func(i *Interpreter) { i.resume(nil, true); i.spend(grain) }}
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

// WithTick sets the execution tick interval, in units of work: a call, a taken
// back edge, a resume, or a caught throw costs one, and each instruction adds a
// sixteenth. Fuel, the hook, and the profiler run once per tick. A tick of 1 runs
// them at every instruction boundary, in stack code.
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

// WithThreshold sets when the JIT compiles. Work is counted in the units of
// WithTick. n == 0, the default, is automatic: a function or loop compiles after
// 2^15 units of work. n > 0 compiles it after n units. Native code that does not
// pay for itself waits 2^16 units, twice as long each time. n < 0 disables the
// JIT. The JIT also requires a JIT backend for runtime.GOARCH (arm64 today) and
// a WithTick above 1.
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
	return build(snap, nil, opts...)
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
	case i.scheduler == nil || i.ctx != nil || i.fp != 1 || i.fr.ip != 0 || len(i.module.Code) == 0:
		return i.run(ctx)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	i.fr.ip = len(i.module.Code)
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
	return i.launch(ctx, calls, params, fn, results)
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
	if fn < 0 || fn >= len(i.functions) || i.functions[fn] == nil || ip < 0 || ip >= len(i.functions[fn].Code) {
		return 0, ErrSegmentationFault
	}
	return instr.Opcode(i.functions[fn].Code[ip]), nil
}

// Func returns the current function address; it is -1 while Invoke or Resume
// runs its own code rather than a function's.
func (i *Interpreter) Func() int {
	return i.fr.fn.addr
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
	if idx < 0 || idx >= f.fn.slots {
		return 0, ErrSegmentationFault
	}
	v := i.stack[f.bp+idx]
	if f.phase != stacked && slices.Contains(f.fn.wide, uint16(idx)) {
		// The cell is lent until the host call returns.
		if v = i.operand(types.KindI64, uint64(v), true); v.IsRef() {
			i.registers.lent = append(i.registers.lent, v)
		}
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
		i.bind(addr, fn)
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
		i.bind(addr, fn)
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
	f := &i.frames[0]
	*f = frame{fn: i.functions[0]}
	i.fr = f
	if i.registers != nil {
		i.registers.lent, i.registers.base = i.registers.lent[:0], 0
	}
	if zeros := i.functions[0].zeros; len(zeros) > 0 {
		copy(i.stack[i.sp:], zeros)
		i.sp += len(zeros)
	}

	i.gas = i.fuel
	i.spent = false
	// Fuel and a hook see the ticks of every Run alike, so their tick starts
	// over, less what the share in hand has spent. The share stays, so that
	// the work of short runs adds up.
	if i.gas >= 0 || i.hook != nil {
		used := i.share - i.left
		i.wait = i.quantum()
		if i.wait <= math.MaxInt-used {
			i.wait += used
		}
	}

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
func build(prog *program.Program, pool *Pool, opts ...Option) (*Interpreter, error) {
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
	opt.stack = max(opt.stack, len(prog.Locals), 1)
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
		functions:   make([]*function, len(prog.Constants)+1),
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
	i.seed()

	i.pool = pool
	if opt.tick > 1 {
		i.registers = &registers{}
	}
	if jitEnabled(opt) {
		i.queue, i.hot = opt.queue, hot*grain
		if opt.threshold > 0 {
			i.hot = int64(opt.threshold) * grain
		}
		i.jit = &engine{quota: budget}
		if i.gas >= 0 || i.hook != nil {
			i.jit.quota = int64(i.tick)
		}
	}
	i.bind(0, i.module)

	// Functions nested in array, map, or struct constants live in the constant
	// region too, so the region is scanned rather than the top-level list.
	for addr := 1; addr < i.heap.Len(); addr++ {
		if fn, ok := i.heap.At(addr).(*types.Function); ok {
			i.bind(addr, fn)
		}
	}

	i.frames[0].fn = i.functions[0]
	if zeros := i.functions[0].zeros; len(zeros) > 0 {
		copy(i.stack[i.sp:i.sp+len(zeros)], zeros)
		i.sp += len(zeros)
	}
	i.fp = 1
	i.fr = &i.frames[0]
	i.wait = i.quantum()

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
	return i.launch(ctx, code, args, cont, results)
}

// launch runs code over args and top pushed on the stack on a synthetic frame,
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
// launch takes args and top: a call it starts releases them with the stack, and
// a refused one releases them here.
func (i *Interpreter) launch(ctx context.Context, code []func(*Interpreter), args []types.Boxed, top types.Boxed, results []types.Boxed) (n int, tag *types.Tag, err error) {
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
			err = i.abandon(1, base, err)
		}
		i.sp = base
		i.fr = &i.frames[0]
		*i.fr = saved
	}()

	*i.fr = frame{fn: i.boundary(0, code, len(results)), ref: top.Ref(), bp: base}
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
	// The frame a run starts costs what a pushed one does.
	i.left -= i.fr.fn.weight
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
	i.frames[fp] = frame{fn: i.boundary(fp, code, len(results)), ref: ref, bp: base}
	i.fr, i.fp, i.floor, i.hosts = &i.frames[fp], fp+1, fp+1, 0
	i.ctx, i.done = ctx, ctx.Done()
	// A run nested in register code keeps the cells lent to its caller.
	var lent int
	if r := i.registers; r != nil {
		lent = r.base
		r.base = len(r.lent)
	}

	fault, err := i.guarded()
	if fault != nil {
		err = i.fault(fault)
	}
	if err != nil {
		err = i.abandon(fp+1, base, err)
	} else {
		i.finish()
		n = copy(results, i.stack[base:i.sp])
	}
	i.sp = base
	i.fr, i.fp, i.floor, i.hosts, i.ctx, i.done, i.frames[fp], i.regs = fr, fp, floor, hosts, outer, done, saved, regs
	if r := i.registers; r != nil {
		r.base = lent
	}
	return n, err
}

// guarded runs the stack-code loop for bridgeCall until its stand-in frame's CALL
// completes, reporting a cancellation as err and any panic no handler above
// the floor caught as fault.
func (i *Interpreter) guarded() (fault any, err error) {
	defer func() {
		fault = recover()
	}()
	for caught := true; caught; {
		caught, err = i.dispatch()
	}
	return nil, err
}

// dispatch runs the handlers of the current frame until it returns, a safepoint
// stops it, or a panic unwinds it. Its recover lands a catchable throw/trap on a
// guest handler (reported via caught so run re-enters here), or wraps an
// uncatchable failure as a RuntimeError. The inner loop is the interpreter's hot
// path: nothing is checked between two handlers.
func (i *Interpreter) dispatch() (caught bool, err error) {
	defer func() {
		if r := recover(); r != nil {
			left, landed := i.handle(r)
			if landed {
				// Only the panicking host can still be counted: nest saves
				// and clears the count per level, and handlers do not cross it.
				i.hosts = 0
				caught = true
				return
			}
			if i.floor > 0 {
				panic(left)
			}
			err = i.fault(left)
		}
	}()

	// A run whose context is cancelled already ends before its first instruction.
	i.hosted()
	i.spend(0)
	for {
		f := i.fr
		code := f.fn.code
		for f.ip < len(code) {
			code[f.ip](i)
			f = i.fr
			code = f.fn.code
		}
		due := f.ip&idle != 0
		f.ip &^= idle
		switch {
		case due && f.ip < len(code):
			if err := i.refill(); err != nil {
				return false, err
			}
			if i.left > 0 {
				continue
			}
			// Every instruction has a safepoint before it.
			f.fn.code[f.ip](i)
		case f.phase != stacked:
			// The last instruction of the module was a call.
			i.execute(f.at.rejoin(i))
		case f.fn.addr != 0 || i.fp == 1:
			return false, nil
		default:
			i.complete()
		}
		i.spend(0)
	}
}

// execute runs register code from n until the running frame leaves it.
func (i *Interpreter) execute(n *node) {
	for n != nil {
		n = n.run(n, i)
	}
}

// complete ends the module code a Scheduler's root runs, which falls off its
// end: its results are every value it left after its locals, as native module
// completion defines them. Under the root prompt, more results than the
// caller's room raise ErrStackOverflow before anything changes.
func (i *Interpreter) complete() {
	returns := i.sp - i.fr.bp - len(i.functions[0].zeros)
	if k := len(i.prompts) - 1; k >= 0 && i.prompts[k].clause == nil && returns > i.frames[i.prompts[k].fp-1].fn.returns {
		panic(ErrStackOverflow)
	}
	i.retire(returns)
}

// refill grants the next share of work once left has run out: it ends a
// cancelled run, charges the share that was spent, and runs the safepoint of
// each tick due. With a tick of 1 and something to run at it, every instruction
// has one of its own.
func (i *Interpreter) refill() error {
	stepping := i.tick == 1 && i.metered()
	for due := true; due; due = i.left <= 0 && !stepping {
		if i.cancelled() {
			i.materializeFrames()
			return i.ctx.Err()
		}
		if i.jit != nil {
			i.fr.fn.count(i.fr.ip, i.share)
		}
		i.wait -= i.share
		tick := i.wait <= 0 || stepping
		if tick {
			i.wait += i.quantum()
		}
		// A share has no common divisor with the work of a loop, so that the
		// safepoint does not keep in step with it.
		i.share = 1<<10*grain - 3
		if i.jit != nil {
			i.share = min(i.share, int(i.hot)-3)
		}
		if i.metered() {
			i.share = min(i.share, i.wait)
		}
		if stepping {
			i.share, i.left, i.wait = 0, 0, 0
		} else {
			i.left += i.share
		}
		if !tick {
			continue
		}
		// A hook reads the frames, and an error leaves them, as stack code does.
		if i.hook != nil {
			i.materializeFrames()
		}
		if err := i.safepoint(); err != nil {
			i.materializeFrames()
			return err
		}
	}
	return nil
}

// quantum is the work between two safepoints.
func (i *Interpreter) quantum() int {
	return min(i.tick, math.MaxInt/grain) * grain
}

// metered reports whether a tick has work beyond cancellation: fuel, a hook,
// or a profiler.
func (i *Interpreter) metered() bool {
	return i.gas >= 0 || i.hook != nil || i.profiler != nil
}

// safepoint runs the work of a tick: fuel metering, the user hook, and the
// profiler sample.
func (i *Interpreter) safepoint() error {
	if !i.burn() {
		return ErrFuelExhausted
	}
	if i.fr.fn.addr == synthetic {
		return nil
	}
	if i.hook != nil {
		if err := i.hook(i); err != nil {
			return err
		}
	}
	i.sample(i.fr.fn.addr, i.fr.ip)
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
		i.samples.Add(addr, ip, instr.Opcode(i.functions[addr].Code[ip]))
	}
}

func (i *Interpreter) flush() {
	if i.profiler != nil {
		i.profiler.Flush(i.samples)
	}
}

// target is the address the callee on top names. The payload of a scalar is not
// one: a frame owns a reference to its function, and a scalar gives it none.
func (i *Interpreter) target() int {
	if i.depth() < 1 {
		panic(ErrStackUnderflow)
	}
	callee := i.stack[i.sp-1]
	if !callee.IsRef() {
		panic(ErrTypeMismatch)
	}
	return callee.Ref()
}

// tailCall replaces the running frame by one of u, over the params below the
// callee on top. The module's frame stays: a tail call from it pushes one.
func (i *Interpreter) tailCall(u *function, ref int, upvals []types.Boxed) {
	if i.fp == 1 {
		i.enter(u, ref, upvals)
		return
	}
	f := i.fr
	switch {
	case u == nil:
		panic(ErrTypeMismatch)
	case i.depth() < u.params+1:
		panic(ErrStackUnderflow)
	case f.bp+u.slots > len(i.stack):
		panic(ErrStackOverflow)
	}
	args := i.sp - u.params - 1
	i.drop(i.stack[f.bp:args])
	copy(i.stack[f.bp:], i.stack[args:i.sp-1])
	if f.release {
		i.heap.Dec(f.ref)
	}
	if len(u.zeros) > 0 {
		copy(i.stack[f.bp+u.params:], u.zeros)
	}
	f.fn, f.upvals, f.ref, f.release, f.ip = u, upvals, ref, true, 0
	i.sp = f.bp + u.slots
	i.spend(u.weight)
}

// enter pushes a frame of u over the params below the callee on top, its locals
// at their zeros.
func (i *Interpreter) enter(u *function, ref int, upvals []types.Boxed) {
	switch {
	case u == nil:
		panic(ErrTypeMismatch)
	case i.fp == len(i.frames):
		panic(ErrFrameOverflow)
	case i.depth() < u.params+1:
		panic(ErrStackUnderflow)
	}
	bp := i.sp - u.params - 1
	if bp+u.slots > len(i.stack) {
		panic(ErrStackOverflow)
	}
	if len(u.zeros) > 0 {
		copy(i.stack[i.sp-1:], u.zeros)
	}
	f := &i.frames[i.fp]
	f.fn, f.upvals, f.ref, f.release, f.phase = u, upvals, ref, true, stacked
	f.ip, f.bp = 0, bp
	i.sp = bp + u.slots
	i.fr.ip++
	i.fp++
	i.fr = f
	i.spend(u.weight)
}

// spill makes the running frame, yielded at the start of a block whose operands
// are of stack, a stack one that goes on at that start: every operand is in its
// position there, while materialize goes on at the node the block starts with.
func (i *Interpreter) spill(stack []types.Kind) {
	if i.fp > 1 && i.frames[i.fp-2].phase != stacked {
		i.frames[i.fp-2].phase = waiting
	}
	f := i.fr
	base := f.bp + f.fn.slots
	for j, k := range stack {
		if k == types.KindI64 {
			i.stack[base+j] = i.operand(k, uint64(i.stack[base+j]), true)
		}
	}
	i.sp = base + len(stack)
	i.claim(f)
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
		if _, ok := value.(*types.Function); ok {
			// The pool's own entries load before what they nest.
			if head < len(constants) {
				i.pinned = boxed.Ref() + 1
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

// seed restores each global from its declaration rather than its previous value.
func (i *Interpreter) seed() {
	for idx, typ := range i.globalTypes {
		i.globals[idx] = types.Zero(typ.Kind())
	}
}

// bind makes the record of fn, the function at addr.
func (i *Interpreter) bind(addr int, fn *types.Function) {
	if n := addr + 1 - len(i.functions); n > 0 {
		i.functions = append(i.functions, make([]*function, n)...)
	}
	u := newFunction(addr, fn)
	c := &stackCompiler{types: i.types, constants: i.constants}
	c.compile(u)
	i.functions[addr] = u
	// A function without register code yet gets its native entries with it (translate).
	if i.registers != nil && u.observe(len(c.edges) > 0) {
		return
	}
	if i.jit != nil {
		u.plant(i)
	}
}

// boundary is the record of the frame in slot fp that runs code, to which a host
// call gives returns results.
func (i *Interpreter) boundary(fp int, code []func(*Interpreter), returns int) *function {
	if i.roots == nil {
		i.roots = make([]function, len(i.frames))
	}
	u := &i.roots[fp]
	u.addr, u.returns, u.code = synthetic, returns, code
	return u
}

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
	defer i.heap.Release(b)
	i.heap.Release(a)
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
					i.drop(reported(results, n))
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
	if i.depth() < 1 {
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
	if i.depth() < 1 {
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
	if i.depth() < n+1 {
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
	case c.Fn != nil && i.ended():
		// The safepoint the caller's spend brings ends the run here.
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
	i.fr.ip += cl.width
	i.follow(cl, at)
	return true
}

// advance runs one step of the built-in walker c, which steps in place, through
// its handle addr: it appends the element's values to dst and reports true, or,
// at the end of the walk, consumes c and releases addr, the reference its
// resumer held. The stack-code step and the native walker step both run it. No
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
// base as its arguments.
func (i *Interpreter) start(c *Continuation, cl *clause, addr, base, n, width int) {
	// The module body Run hands a Scheduler holds no callee.
	u, upvals := i.functions[0], []types.Boxed(nil)
	if c.held != 0 {
		u, upvals = i.callee(c.held)
	}
	locals := len(u.zeros)
	switch {
	case i.fp == len(i.frames):
		panic(ErrFrameOverflow)
	case base+n+locals > len(i.stack):
		panic(ErrStackOverflow)
	}
	if u.addr == 0 {
		// It takes over the module frame's locals, host-set ones included, and
		// leaves zeros in their place.
		copy(i.stack[base+n:base+n+locals], i.stack[:locals])
		copy(i.stack[:locals], u.zeros)
	} else {
		copy(i.stack[base+n:base+n+locals], u.zeros)
	}
	i.prompts = append(i.prompts, prompt{fp: i.fp, sp: base, cont: addr, clause: cl})
	i.fr.ip += width
	f := &i.frames[i.fp]
	*f = frame{fn: u, upvals: upvals, ref: c.held, release: c.held != 0, bp: base}
	c.state, c.held = running, 0
	i.sp = base + n + locals
	i.fp++
	i.fr = f
}

// callee is the record of the function a call of ref enters and the upvals it
// reads, nil when ref names no function of the program.
func (i *Interpreter) callee(ref int) (*function, []types.Boxed) {
	switch fn := i.heap.At(ref).(type) {
	case *types.Function:
		return i.function(ref), nil
	case *types.Closure:
		return i.function(int(fn.Fn)), fn.Upvals
	default:
		return nil, nil
	}
}

// function is the record of the function at addr, nil when none is there.
func (i *Interpreter) function(addr int) *function {
	if addr < 0 || addr >= len(i.functions) {
		return nil
	}
	return i.functions[addr]
}

// restore re-enters the frames of a suspended guest continuation, in their
// native code when it can (engine.restore). The n values at base are
// delivered as the results of its pending suspend, or, when throw, the one
// value is thrown at it. When the suspension came from a body in Fn,
// the innermost captured prompt, that body takes them at its resumer's RESUME
// instead; when that prompt marks a guest body whose tail call suspended,
// leaving it no frames, they are its returns.
func (i *Interpreter) restore(c *Continuation, cl *clause, addr, base, n, width int, throw bool) {
	if !throw && i.jit != nil && i.jit.restore(i, c, cl, addr, base, width) {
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
	i.fr = &i.frames[i.fp-1]
	i.sp = base + size + delivered
	c.frames, c.stack, c.prompts = c.frames[:0], c.stack[:0], c.prompts[:0]
	c.state = running
	if short {
		// The registers do not fit here; stack frames need only the image.
		i.materializeFrames()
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
		short = short || f.phase != stacked && f.bp+f.fn.size > len(i.stack)
	}
	// The image is spent. Native code may write the next one over its frames,
	// which states no phase: that one is a stack image.
	for idx := range c.frames {
		c.frames[idx].phase = stacked
	}
	i.fp += count
	return short
}

// invoke calls the host function fn on the params below the callee on top. A
// tail call then retires the frame.
func (i *Interpreter) invoke(fn *HostFunction, tail bool) {
	if i.ended() {
		i.spend(0)
		return
	}
	params, returns := len(fn.Typ.Params), len(fn.Typ.Returns)
	if i.depth() < params+1 {
		panic(ErrStackUnderflow)
	}
	room := max(returns, i.breadth)
	top := i.sp
	if top+room > len(i.stack) {
		panic(ErrStackOverflow)
	}
	args := i.stack[top-params-1 : top-1]
	results := i.stack[top : top+room]
	clear(results)
	i.sp = top + room
	i.hosts++
	n, tag, err := fn.Fn(i, args, results)
	i.hosts--
	i.hosted()
	base := top - params - 1
	if n != returns || tag != nil || err != nil {
		i.pause(fn, tag, n, err, base, top, tail)
		return
	}
	i.drop(args)
	callee := i.stack[top-1]
	i.stack[top-1] = types.BoxedNull
	i.heap.Release(callee)
	copy(i.stack[base:], results)
	i.sp = base + returns
	i.fr.ip++
	if tail && i.fp > 1 {
		i.retire(i.fr.fn.returns)
	}
}

// retire finishes the current frame exactly as stack-code RETURN does: results
// at bp, sp, frame pop, and the frame's release of its callee ref. Generated
// RETURN and native's own OSR return path share it so the two never diverge.
func (i *Interpreter) retire(returns int) {
	f := i.fr
	if i.depth() < returns {
		panic(ErrStackUnderflow)
	}
	// drop, spelled out: calling it costs a call in stack code 4 %.
	words := i.stack[f.bp : i.sp-returns]
	for k, w := range words {
		if w.IsRef() && w != types.BoxedNull {
			words[k] = types.BoxedNull
			i.heap.Dec(w.Ref())
		}
	}
	switch returns {
	case 0:
	case 1:
		i.stack[f.bp] = i.stack[i.sp-1]
	default:
		copy(i.stack[f.bp:f.bp+returns], i.stack[i.sp-returns:i.sp])
	}
	i.leave(f, f.bp+returns)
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
	f.fn = nil
	i.fp--
	i.fr = &i.frames[i.fp-1]
	if n := len(i.prompts); n > 0 && i.prompts[n-1].fp >= i.fp {
		i.finish()
	}
}

// ended reports whether host code cancelled the run before a host call, which
// then does not happen.
func (i *Interpreter) ended() bool {
	return i.left <= 0 && i.cancelled()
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
	i.hosted()
	want := len(c.Typ.Returns)
	if tag != nil {
		want = len(tag.Type.Params)
	}
	if err == nil && (k != want || k > room) {
		i.drop(reported(results, k))
		err = ErrTypeMismatch
	}
	if err != nil {
		i.sp = top
		i.finish()
		panic(err)
	}
	i.drop(i.stack[p.sp:top])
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
		i.drop(reported(i.stack[top:i.sp], k))
		i.sp = top
		panic(ErrTypeMismatch)
	}
	i.drop(i.stack[base:top])
	copy(i.stack[base:], i.stack[top:top+k])
	i.sp = base + k
	i.suspend(tag, 1, tail)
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
// activation's floor escapes, so that engine.bridgeCall searches again once it
// has materialized the frames below. With tail, the running frame, unless it
// is the module's, made the instruction as a tail call: it leaves, as its
// return would, once the suspension cannot fail, so its handlers see a
// failure, and the resume delivers to its caller.
func (i *Interpreter) suspend(tag *types.Tag, width int, tail bool) {
	n := len(tag.Type.Params)
	if i.depth() < n {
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
		if i.floor > 0 && i.frames[i.floor-1].fn.addr != synthetic {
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
	case i.prompts[k].sp+n+1 > len(i.stack), i.prompts[k].clause == nil && n+1 > i.frames[i.prompts[k].fp-1].fn.returns:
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
		i.drop(i.stack[f.bp:end])
		copy(i.stack[f.bp:], i.stack[end:i.sp])
		i.sp = f.bp + n
		if f.release {
			i.heap.Dec(f.ref)
		}
		f.fn = nil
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

// drop releases the references of words. Each word goes before its count, so a
// Close that panics leaves none without one.
func (i *Interpreter) drop(words []types.Boxed) {
	for k, w := range words {
		if w.IsRef() && w != types.BoxedNull {
			words[k] = types.BoxedNull
			i.heap.Dec(w.Ref())
		}
	}
}

// depth is the number of operands of the running frame: what lies below is its
// callers', which no instruction takes.
func (i *Interpreter) depth() int {
	return i.sp - i.fr.bp - i.fr.fn.slots
}

// capture moves the frames above the prompt p, at k, and the stack from p.sp
// up to end into the image of c, and takes the frames off.
func (i *Interpreter) capture(c *Continuation, p prompt, k, end int) {
	c.frames = append(c.frames[:0], i.frames[p.fp:i.fp]...)
	// An image is the same whichever tier wrote it, so either resumes it: the
	// root frame of each continuation in it (anchor below) owns its
	// function's reference, though a stack-code tail call left it none, and
	// every other frame borrows a plain function the constant pool holds, as
	// a native call of one releases nothing.
	for idx := range c.frames {
		f := &c.frames[idx]
		f.bp -= p.sp
		f.mark = 0
		// A register frame keeps its registers; it waits for what the frame
		// above it, or the suspension, delivers.
		if f.phase != stacked {
			f.phase = waiting
		}
		if idx > 0 && f.release && f.ref == f.fn.addr && f.ref < i.pinned {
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
	i.follow(cl, cl.find(i, tag))
}

// follow moves the running frame, past its RESUME of cl, to the clause at. A
// clause that branches back is a back edge, whose work stack code takes here
// and register code where it goes on (regJumpBack). It does not end the share:
// the RESUME's own spend does.
func (i *Interpreter) follow(cl *clause, at int) {
	f, to := i.fr, cl.offsets[at]
	if to <= -cl.width && f.phase == stacked {
		i.left -= f.fn.edges[f.ip-cl.width]
	}
	f.ip += to
	f.clause = at + 1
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
//
// It returns what is left to end the run when no handler takes r. A Close that
// panics while the unwinding releases operands ends the run too, and is joined to
// r: it is host code, whose panic does not leave Run. An Error that finds no room
// leaves r alone.
func (i *Interpreter) handle(r any) (left any, caught bool) {
	defer func() {
		switch failure := i.cause(recover()); {
		case failure == nil:
		case errors.Is(failure, ErrHeapExhausted):
			left, caught = r, false
		default:
			left, caught = errors.Join(i.cause(r), failure), false
		}
	}()
	i.materializeFrames()
	if _, ok := r.(escape); ok {
		return r, false
	}
	err, ok := r.(error)
	if !ok {
		return r, false
	}
	fp, h, ok := i.handler()
	if !ok {
		return r, false
	}
	i.land(fp, h, i.wrap(err))
	return nil, true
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
	i.materializeFrames()
	for fp := i.fp; fp > i.floor; fp-- {
		f := &i.frames[fp-1]
		ip := f.ip
		if fp != i.fp {
			ip--
		}
		if f.fn.Function == nil {
			continue
		}
		for _, h := range f.fn.Handlers {
			if h.Start <= ip && ip < h.End {
				return fp, h, true
			}
		}
	}
	return 0, instr.Handler{}, false
}

// materializeFrames makes every register frame from floor up a stack one, so
// that handler search, unwinding and suspension read them.
func (i *Interpreter) materializeFrames() {
	if i.registers == nil {
		return
	}
	for k := i.fp - 1; k >= i.floor; k-- {
		if i.frames[k].phase != stacked {
			i.materialize(k)
		}
	}
	i.registers.reclaim(&i.heap, i.registers.base)
}

// materialize makes the register frame in slot k a stack one, and the frame
// below, when it runs register code, wait for it. It does not fail: register
// code already paid for these values, so their boxes may pass the heap limit.
func (i *Interpreter) materialize(k int) {
	f := &i.frames[k]
	u, n := f.fn, f.at
	if k > 0 && i.frames[k-1].phase != stacked {
		i.frames[k-1].phase = waiting
	}
	waits := f.phase == waiting || k < i.fp-1
	stack := u.operands(n)
	switch {
	case waits:
		stack = stack[:n.low]
	case f.phase == releasing:
		// The next node also has the operands pushed without a node, which
		// stack code has not reached: it holds as many as n leaves.
		row := instr.TypeOf(instr.Opcode(u.Code[n.ip]))
		after := u.operands(n.next)
		stack = after[:min(len(after), len(stack)-len(row.Pop)+len(row.Push))]
	}
	r := newWindow(i.stack, f.bp)
	base := f.bp + u.slots
	// Operands first: one may still be in a slot, which holds a raw word.
	for j, o := range stack {
		var w types.Boxed
		switch o.loc {
		case inSlot:
			w = r.get(o.slot)
		case inConst:
			w = constant(o.kind, o.imm)
		default:
			// A call may leave more results than registers have numbers.
			w = i.stack[base+j]
		}
		kind, owned := types.KindRef, o.owned()
		if o.kind == types.KindI64 {
			kind, owned = types.KindI64, true
		}
		i.stack[base+j] = i.operand(kind, uint64(w), owned)
	}
	if k == i.fp-1 && !waits {
		f.ip, i.sp = int(n.ip), base+len(stack)
	}
	i.claim(f)
}

// claim gives the register frame f what a stack one holds: its i64 slots boxed,
// and a count of each param it borrowed and of its callee.
func (i *Interpreter) claim(f *frame) {
	for _, s := range f.fn.wide {
		i.stack[f.bp+int(s)] = i.operand(types.KindI64, uint64(i.stack[f.bp+int(s)]), true)
	}
	for kept, s := f.kept, 0; kept != 0; kept, s = kept>>1, s+1 {
		if kept&1 != 0 {
			i.heap.Retain(i.stack[f.bp+s])
		}
	}
	if !f.release && f.ref > 0 {
		i.heap.Inc(f.ref, 1)
		f.release = true
	}
	f.kept, f.phase = 0, stacked
}

// wrap allocates a heap Error wrapping a Go failure so a recovered trap or
// host error becomes a catchable guest value while staying errors.Is/As aware.
// The Error may pass the heap limit, so that exhaustion reaches its handler,
// unless an earlier Error that passed it is still in use. It panics when the
// Error finds no room.
func (i *Interpreter) wrap(err error) types.Boxed {
	value := types.WrapError(ErrorCode(err), err)
	limit := i.heap.Limit()
	lifted := limit > 0 && !i.overdrawn()
	if lifted {
		i.heap.SetLimit(0)
		defer i.heap.SetLimit(limit)
	}
	addr := i.heap.Add(value)
	if lifted && i.heap.Live() > limit {
		i.overdraft = overdraft{addr: addr, err: value}
	}
	return types.BoxRef(addr)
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
	f := &i.frames[fp-1]
	base := f.bp + max(h.Depth, f.fn.slots)
	i.unwind(fp, base)
	i.stack[base] = exc
	i.sp = base + 1
	f.ip = h.Catch
	i.fr = f
	// The catch may lie before the throw, a loop without a back edge: every
	// catch spends a unit, here for every tier.
	i.spend(grain)
}

// spend takes work from the budget on behalf of the running frame, which leaves
// the loop when none is left. It MUST be the last thing that moves the frame.
func (i *Interpreter) spend(work int) {
	if i.left -= work; i.left <= 0 {
		i.fr.ip |= idle
	}
}

// abandon unwinds as unwind does past every Close that panics, and returns err
// joined with those panics.
func (i *Interpreter) abandon(fp, base int, err error) (out error) {
	defer func() {
		if failure := i.cause(recover()); failure != nil {
			out = i.abandon(fp, base, errors.Join(err, failure))
		}
	}()
	i.unwind(fp, base)
	return err
}

// unwind drops the frames above the first fp, releasing each one's function
// reference, ends the continuations they ran, and releases the stack down to
// base. What it releases is gone first, so that it goes on where a Close that
// panics stopped it.
func (i *Interpreter) unwind(fp, base int) {
	for i.fp > fp {
		i.fp--
		f := i.frames[i.fp]
		i.frames[i.fp].fn, i.frames[i.fp].upvals = nil, nil
		if f.release {
			i.heap.Dec(f.ref)
		}
	}
	i.finish()
	for i.sp > base {
		i.sp--
		i.heap.Release(i.stack[i.sp])
	}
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

func (i *Interpreter) fault(r any) (err error) {
	failed := &RuntimeError{Err: i.cause(r), Frames: i.trace()}
	if e, ok := r.(escape); ok {
		// The value may be a host object whose Close panics.
		defer func() {
			if failure := i.cause(recover()); failure != nil {
				failed.Err = errors.Join(failed.Err, failure)
				err = failed
			}
		}()
		i.heap.Release(e.exc)
	}
	return failed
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

// apparent returns the frame in slot as stack code would leave it: a slot a
// suspended native activation leaves stale reads its call site.
func (i *Interpreter) apparent(slot int) types.Frame {
	if i.jit != nil {
		if f, ok := i.jit.suspended(i, slot); ok {
			return f
		}
	}
	f := &i.frames[slot]
	return types.Frame{Func: f.fn.addr, IP: f.ip}
}

func (i *Interpreter) guard(err *error) {
	if r := recover(); r != nil {
		*err = i.cause(r)
	}
}

func (i *Interpreter) cause(r any) error {
	switch e := r.(type) {
	case nil:
		return nil
	case escape:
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

// operand is the boxed word of a value of kind held as word, whose i64 is raw
// and whose reference the frame holds only when owned. The code that holds it
// paid for the value, so the cell of an i64 may pass the heap limit.
func (i *Interpreter) operand(kind types.Kind, word uint64, owned bool) types.Boxed {
	if kind == types.KindI64 {
		if !types.IsBoxable(int64(word)) {
			defer i.heap.SetLimit(i.heap.SetLimit(0))
		}
		return i.boxI64(int64(word))
	}
	v := types.BoxWord(kind, word)
	if !owned && kind == types.KindRef {
		i.heap.Retain(v)
	}
	return v
}

// boxI64 boxes val inline when it fits and on the heap when it does not.
func (i *Interpreter) boxI64(val int64) types.Boxed {
	if types.IsBoxable(val) {
		return types.BoxI64(val)
	}
	return types.BoxRef(i.heap.Add(types.I64(val)))
}

// unbox makes the words from base, of kinds, register words, and reports whether
// they are of those kinds; it changes nothing otherwise.
func (i *Interpreter) unbox(base int, kinds []types.Kind) bool {
	for j, k := range kinds {
		w := i.stack[base+j]
		if k == types.KindRef || w.Kind() == k {
			continue
		}
		if _, ok := i.raw(w, k); !ok {
			return false
		}
	}
	for j, k := range kinds {
		if k == types.KindI64 {
			v := &i.stack[base+j]
			*v = types.Boxed(i.unboxI64(v))
		}
	}
	return true
}

// unboxI64 consumes the i64 in slot: a slot whose heap cell it releases is
// left holding none, so a trap that unwinds the stack does not release the cell
// again. It does not use deref: its generic assertion costs stack-code wide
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

// raw is the register word of w, a boxed word of kind, and whether w is one.
func (i *Interpreter) raw(w types.Boxed, kind types.Kind) (types.Boxed, bool) {
	switch {
	case kind != types.KindI64:
		return w, w.Kind() == kind
	case w.Kind() == types.KindI64:
		return types.Boxed(w.I64()), true
	case w.IsRef():
		v, ok := i.heap.At(w.Ref()).(types.I64)
		return types.Boxed(v), ok
	default:
		return 0, false
	}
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

func (i *Interpreter) finalize(addr int, v types.Value) {
	if _, ok := v.(*types.Function); ok {
		i.remove(addr)
	}
	if c, ok := v.(io.Closer); ok {
		// The code finds the frame of register code at its offset, and the stack
		// above it free. Stack code that runs for the frame has stated both.
		if f := i.fr; f.phase != stacked && f.phase != waiting {
			f.ip, i.sp = int(f.at.ip), f.bp+f.fn.size
		}
		// Close is host code: it may not write the locals or globals the
		// optimizer holds across the instruction that released v.
		i.hosts++
		i.closing++
		defer func() {
			i.hosts--
			i.closing--
		}()
		_ = c.Close()
		i.hosted()
	}
}

// hosted follows every run of host code: a cancelled run ends at the next
// safepoint, which this makes due.
func (i *Interpreter) hosted() {
	if i.cancelled() {
		i.left = 0
	}
}

// cancelled reports whether the context of the run is done, without blocking.
func (i *Interpreter) cancelled() bool {
	if i.done == nil {
		return false
	}
	select {
	case <-i.done:
		return true
	default:
		return false
	}
}

func (i *Interpreter) remove(addr int) {
	if addr >= 0 && addr < len(i.functions) {
		i.functions[addr] = nil
	}
}

// weigh is the work of code in sixteenths of a unit: of entering it, and of each
// branch back, by offset. A loop is the offsets from the block a back edge goes to
// up to the edge; an instruction counts for the innermost loop holding it, or for
// the function outside them.
func weigh(code []byte) (start int, edges map[int]int) {
	type loop struct{ from, to, size int }
	var loops []loop
	var ips []int
	start = grain
	instr.ForEach(code, func(ip int, inst instr.Instruction) bool {
		start++
		ips = append(ips, ip)
		switch inst.Opcode() {
		case instr.BR, instr.BR_IF, instr.BR_TABLE, instr.RESUME, instr.RESUME_THROW:
			for _, target := range instr.Targets(code, ip) {
				if target <= ip {
					loops = append(loops, loop{from: target, to: ip})
				}
			}
		}
		return true
	})
	if len(loops) == 0 {
		return start, nil
	}
	// The smaller loops take their instructions first; free[k] leads to the first
	// instruction from k on that no loop has taken.
	slices.SortStableFunc(loops, func(a, b loop) int { return (a.to - a.from) - (b.to - b.from) })
	free := make([]int, len(ips)+1)
	for k := range free {
		free[k] = k
	}
	first := func(k int) int {
		for free[k] != k {
			free[k] = free[free[k]]
			k = free[k]
		}
		return k
	}
	for k := range loops {
		l := &loops[k]
		at, _ := slices.BinarySearch(ips, l.from)
		for at = first(at); at < len(ips) && ips[at] <= l.to; at = first(at) {
			free[at] = at + 1
			l.size++
			start--
		}
	}
	edges = make(map[int]int, len(loops))
	for _, l := range loops {
		edges[l.to] = max(edges[l.to], grain+l.size)
	}
	return start, edges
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

// reported is the part of results that a host body's count n names. A word past
// it was never handed over, so no reference of it is the VM's to release.
func reported(results []types.Boxed, n int) []types.Boxed {
	return results[:min(max(n, 0), len(results))]
}

// aliasable reports whether val is a pointer, the only shape two slots can
// share. A pointer is stored directly in the interface word and is comparable,
// so the interface itself keys the index.
func aliasable(val types.Value) bool {
	typ := reflect.TypeOf(val)
	return typ != nil && typ.Kind() == reflect.Pointer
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
