package interp

import (
	"math"
	"math/bits"
	"slices"
	"unsafe"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/types"
)

// Register code is a list of nodes. A register is a slot of the frame or, past
// them, a position of the operand stack: position j is register slots+j, so a
// register frame has the layout of a stack one. It holds the boxed word of its
// value, but for an i64, which is raw. A reference in a slot or a constant is
// borrowed; one in its own stack position is owned.

// registerCompiler makes the register code of one function. It never refuses: at
// an instruction it cannot type the code leaves to stack code.
type registerCompiler struct {
	module *transform.Module
	// hints are the types the first call passes for the params declared any, nil
	// entries for those it does not say. A param the function writes takes none.
	hints []types.Type

	// What follows is what the passes learn of u. It only widens, so passes
	// repeat until it holds still.
	u     *function
	slots []types.Type
	// borrows are the params the function never writes (transform.Borrows),
	// lends the same for each constant callee asked about.
	borrows []bool
	lends   map[*types.Function][]bool
	// blocks, leaders and headers are indexed by offset: a block starts at a
	// leader, a loop's header is one a branch reaches from behind.
	blocks           []*block
	leaders, headers []bool

	// What follows is of one pass.
	stack []operand
	// known is as block.known, at ip.
	known []types.Type
	// ip is the offset of the instruction being lowered, end the one past what
	// it takes with it, and live that code reaches it.
	ip, end       int
	live, changed bool
	deepest       int
	// budget is what the passes may still do, in instructions lowered, types
	// recorded and operandCost for each operand recorded: they are superlinear
	// in the code at worst.
	budget int
	// next is the place of the next node, count the nodes before it. Nodes never
	// move: a full piece of nodes is left as it is, and another one started.
	next  *node
	nodes []node
	count uint32
	// starts are, by offset, the first node of the block there.
	starts []*node
	// edges are the successors to fill once every block has its node.
	edges []edge
	// watch is the id of the node whose operands found is, 0 for none, and last
	// that of the last node a pass made, before those of the edges.
	watch, last uint32
	found       []operand
}

// node is one step of a function: registerCompiler makes it and its handler runs
// it. What few nodes have is behind link.
type node struct {
	run handler
	// a, b, c and dst are registers, 0 when unused; operands are lowest on the
	// stack first, and an operation of more than three takes a onwards.
	a, b, c, dst uint16
	// kind is the representation the node works on, KindAny when the handler
	// finds it out.
	kind types.Kind
	// borrowed reports a reference the register read holds no count for.
	borrowed bool
	// ip is the offset of the node's instruction, and width its bytes.
	width uint16
	ip    uint32
	// k is the constant of the node: the register word of an operand, an index,
	// an address or an amount of work.
	k uint64
	// next is the successor, alt the one a taken branch continues at.
	next, alt *node
	link      *link
	// id counts the nodes in the order they are emitted, from 1.
	id uint32
	// low is the depth of the operand stack below the operands of the
	// instruction: what a stack run of it leaves in place.
	low uint16
}

// link is the part of a node that calls, continuations, stack handlers, branch
// tables, type operands and entries of loops need, or a restored frame.
type link struct {
	// typ is the type operand, or the function type a call expects, and kind
	// its kind, read once.
	typ  types.Type
	kind types.Kind
	// takes are the kinds of the words a stack handler reads, and gives those
	// of its results, lowest first.
	takes, gives []types.Kind
	// table is the successors of a br_table, the default last, or of the
	// clauses of a resume.
	table []*node
	// clauses are, per clause of a resume, the kinds it delivers.
	clauses [][]types.Kind
	clause  *clause
	// release are the operands a return or a tail call drops.
	release []uint16
	// callee is the function a call entered last, and host the host function it
	// ran last, whose shapes are the call's.
	callee *function
	host   *HostFunction
	// entry is the loop a node enters from outside.
	entry *regEntry
	// lent is a bit for each argument of a call the caller holds no count for.
	// The callee of a constant call never releases one.
	lent uint64
	// owned reports that the callee register of a call is an operand, whose
	// count the call takes over, and boxes that the call takes an i64.
	owned, boxes bool
	// operands are the operand stack before the node, once a frame that stands
	// there was restored.
	operands []operand
}

// handler runs one node and returns the next, or nil when the running frame is
// no longer one of register code: it left, it pushed a stack frame, or it
// returned to a stack one. Dispatch goes on from there.
type handler func(*node, *Interpreter) *node

// variant names a form of a value node: its opcode, where its operands are, the
// kind it works on, and whether it branches on its result.
type variant struct {
	code   instr.Opcode
	mode   mode
	kind   types.Kind
	branch bool
}

// block is what the code at a leader is entered with.
type block struct {
	stack []operand
	// known is, per slot declared any, the type of what the slot holds, nil
	// when unknown.
	known []types.Type
	// leaves reports a block reached at two depths: stack code runs it.
	leaves bool
}

// operand is an entry of the abstract operand stack.
type operand struct {
	loc  location
	slot uint16
	// imm is the word of a constant.
	imm  uint64
	kind types.Kind
	// typ is the declared type of the value, nil when unknown.
	typ types.Type
	// ref is the constant cell the value is, 0 when unknown.
	ref int
	// known reports an i32 whose value is n.
	known bool
	n     int32
}

// edge is a successor to be the block at ip, which is entered with stack.
type edge struct {
	to **node
	// jump is the node that does nothing but take the edge, if there is one.
	jump *node
	// from is the offset of the instruction that branches.
	from, ip int
	stack    []operand
}

// location is where an operand is.
type location uint8

// mode is where the operands of a binary numeric operation are.
type mode uint8

// registers is what an interpreter running register code holds.
type registers struct {
	module transform.Module
	// lent are cells Local made for a raw i64, released with the call.
	lent []types.Boxed
	// base is the count of lent cells the callers of the current run hold.
	base int
}

// window is the registers of the running frame.
type window struct {
	base unsafe.Pointer
}

// phase is the form of a frame: on the stack, or in registers and where it
// stands about its node at.
type phase uint8

const (
	// inReg is an operand in its own stack position.
	inReg location = iota
	// inSlot is an operand still in a slot.
	inSlot
	// inConst is a constant no register holds.
	inConst
)

const (
	// modeReg reads every operand from a register.
	modeReg mode = iota
	// modeRK reads the right operand from k.
	modeRK
	// modeKR reads the left operand from k.
	modeKR
)

const (
	// stacked is a frame of stack code: every word boxed and counted.
	stacked phase = iota
	// standing is before the node: nothing of it has happened.
	standing
	// releasing is after the node: its result stands, and it releases what it
	// took.
	releasing
	// waiting is at the node, for stack code, which owns the stack from the
	// node's operands up. A frame below another waits whatever its phase says.
	waiting
)

// maxRegisters is the number of registers a node can name.
const maxRegisters = math.MaxUint16

// operandCost is the budget an operand takes, the size of several types.
const operandCost = 4

// Depth implements transform.Stack.
func (c *registerCompiler) Depth() int {
	return len(c.stack)
}

// Operand implements transform.Stack.
func (c *registerCompiler) Operand(i int) transform.Static {
	o := c.stack[len(c.stack)-1-i]
	return transform.Static{Kind: o.kind, Type: o.typ, Ref: o.ref, Int: o.n, Const: o.known}
}

func (i *Interpreter) execute(n *node) {
	for n != nil {
		n = n.run(n, i)
	}
}

// charge takes the work w from the budget on the way to next. Once none is left
// the frame yields at next, if next starts a block, and dispatch refills it
// through the slot of that entry; the block leaves register code at once
// otherwise, and the next one that starts an entry yields.
func (i *Interpreter) charge(w int, next *node) *node {
	if i.left -= w; i.left > 0 {
		return next
	}
	// The block starts at or before the instruction of its first node.
	ip := next.ip
	for i.fr.fn.regEntries[ip] == nil {
		ip--
	}
	if e := i.fr.fn.regEntries[ip]; e.node == next {
		return i.reach(e, next)
	}
	return next
}

// trap raises err at n, as the stack handler of its instruction would.
func (i *Interpreter) trap(n *node, err error) {
	i.record(n)
	panic(err)
}

// skip leaves register code past n, whose operation gave a result of another
// kind than its form states: results replace the operands of the instruction
// on the stack, as stack code leaves them.
func (i *Interpreter) skip(n *node, results ...types.Boxed) *node {
	f := i.fr
	var held []types.Boxed
	for j, o := range f.fn.operands(n)[n.low:] {
		if o.owned() {
			held = append(held, i.regs.get(uint16(f.fn.slots)+n.low+uint16(j)))
		}
	}
	f.at, f.phase = n, waiting
	base := f.bp + f.fn.slots + int(n.low)
	i.materialize(i.fp - 1)
	f.ip = int(n.ip) + int(n.width)
	copy(i.stack[base:], results)
	i.sp = base + len(results)
	for _, w := range held {
		i.heap.Release(w)
	}
	return nil
}

// vacate releases what the frame running n holds beyond its results: the
// references of its slots and operands, and its function. Each word is cleared before its release, so that a Close that
// panics leaves no count to drop twice.
func (i *Interpreter) vacate(f *frame, n *node) {
	i.record(n)
	r := i.regs
	drop := func(at uint16) {
		if w := r.get(at); w.IsRef() && w != types.BoxedNull {
			r.set(at, types.BoxedNull)
			i.heap.Dec(w.Ref())
		}
	}
	for _, s := range f.fn.refs {
		if s >= maxParams || f.kept&(1<<s) == 0 {
			drop(s)
		}
	}
	if n.link != nil {
		for _, at := range n.link.release {
			drop(at)
		}
	}
	if f.release {
		f.release = false
		i.heap.Dec(f.ref)
	}
}

// release drops the count of w, which n took or replaced, once its result
// stands: a Close that panics finds the frame after n.
func (i *Interpreter) release(n *node, w types.Boxed) {
	if !w.IsRef() || w == types.BoxedNull {
		return
	}
	// A count that stays above zero runs no host code.
	if i.heap.Count(w.Ref()) > 1 {
		i.heap.Dec(w.Ref())
		return
	}
	f := i.record(n)
	f.phase = releasing
	i.heap.Dec(w.Ref())
	f.phase = standing
}

// expose states the running register frame for host code: its offset, and the
// stack above it free. Stack code that runs for the frame has stated both.
func (i *Interpreter) expose() {
	if f := i.fr; f.phase != stacked && f.phase != waiting {
		f.ip, i.sp = int(f.at.ip), f.bp+f.fn.size
	}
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
	i.reclaim(i.registers.base)
}

// spill makes the running frame, yielded at the start of a block whose operands
// are of stack, a stack one that goes on at that start: every operand is in its
// position there, while materialize goes on at the node the block starts with.
func (i *Interpreter) spill(stack []types.Kind) {
	if i.fp > 1 && i.frames[i.fp-2].phase != stacked {
		i.frames[i.fp-2].phase = waiting
	}
	defer i.heap.SetLimit(i.heap.SetLimit(0))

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

// lendRaw boxes the raw i64 word of a slot for a host call, which borrows the cell
// until it returns.
func (i *Interpreter) lendRaw(word types.Boxed) types.Boxed {
	v := i.boxUnlimited(word)
	if v.IsRef() {
		i.registers.lent = append(i.registers.lent, v)
	}
	return v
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

// bridgeCall hands the call n to the stack CALL handler, which runs a closure or a
// function not in register code and raises what a frame cannot take. Every
// argument and the callee hold a count there. A host function of the call's
// shape runs here instead.
func (i *Interpreter) bridgeCall(n *node) *node {
	f := i.record(n)
	base := f.bp + f.fn.slots + int(n.low)
	x := n.link
	if x.boxes {
		i.boxTakes(base, x.takes)
	}
	for m := x.lent; m != 0; m &= m - 1 {
		i.heap.Retain(i.regs.get(n.dst + uint16(bits.TrailingZeros64(m))))
	}
	var callee types.Boxed
	if n.k != 0 {
		callee = types.BoxRef(int(n.k))
	} else {
		callee = i.regs.get(n.a)
	}
	if !x.owned {
		i.heap.Retain(callee)
	}
	top := base + len(x.takes) + 1
	i.stack[top-1] = callee
	if callee.IsRef() {
		if fn, ok := i.heap.At(callee.Ref()).(*HostFunction); ok && !i.ended() && x.shaped(fn) &&
			top+max(len(x.gives), i.breadth) <= len(i.stack) {
			return i.host(n, fn, base, top)
		}
	}
	return i.bridge(n, top)
}

// shaped reports that fn has the words of the call, remembering the last
// host function that did.
func (x *link) shaped(fn *HostFunction) bool {
	if fn != x.host && sameShape(fn.Typ, x.typ) {
		x.host = fn
	}
	return fn == x.host
}

// sameShape reports that a function typed a has the words of a call typed b.
func sameShape(a *types.FunctionType, b types.Type) bool {
	t, ok := b.(*types.FunctionType)
	kinds := func(a, b types.Type) bool { return a.Kind() == b.Kind() }
	return ok && a != nil && slices.EqualFunc(a.Params, t.Params, kinds) && slices.EqualFunc(a.Returns, t.Returns, kinds)
}

// deopt leaves register code at n: the frame becomes a stack one, and the stack
// handler of n's instruction runs it, raising what n could not do.
func (i *Interpreter) deopt(n *node) *node {
	f := i.fr
	f.at, f.phase = n, standing
	i.materialize(i.fp - 1)
	if f.ip < len(f.fn.code) {
		f.fn.handlers[tierStack][f.ip](i)
	}
	return nil
}

// bridge runs the stack handler of n's instruction on the stack up to sp, the
// operands below it staying in registers, and goes on in register code when the
// instruction returns to the frame.
func (i *Interpreter) bridge(n *node, sp int) *node {
	f, r := i.fr, i.registers
	f.phase, f.ip = waiting, int(n.ip)
	i.sp = sp
	depth, lent := i.fp, len(r.lent)
	f.fn.handlers[tierStack][f.ip](i)
	i.reclaim(lent)
	// A callee may run above, whose return resumes the frame by its slot. A
	// handler that spent the share leaves the frame to dispatch.
	if i.fp > depth || i.fr != f || f.phase == stacked || f.ip&idle != 0 {
		return nil
	}
	return i.rejoin(n)
}

// rejoin goes on in register code after n, whose results stack code left above
// the operands it kept.
func (i *Interpreter) rejoin(n *node) *node {
	f := i.fr
	i.regs = i.frameWindow(f.bp)
	base := f.bp + f.fn.slots + int(n.low)
	gives, next := n.link.gives, n.next
	if f.clause > 0 && n.link.clause != nil {
		gives, next = n.link.clauses[f.clause-1], n.link.table[f.clause-1]
		f.clause = 0
	}
	if i.sp != base+len(gives) {
		// A tail callee returned another number of results than its caller states.
		f.phase = waiting
		i.materialize(i.fp - 1)
		return nil
	}
	for j, k := range gives {
		if w := i.stack[base+j]; k != types.KindRef && w.Kind() != k && !i.holdsKind(w, k) {
			f.phase = waiting
			i.materialize(i.fp - 1)
			return nil
		}
	}
	for j, k := range gives {
		if k == types.KindI64 {
			i.unboxSlot(base + j)
		}
	}
	f.phase = standing
	return next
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
	defer i.heap.SetLimit(i.heap.SetLimit(0))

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
	r := i.frameWindow(f.bp)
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

func (i *Interpreter) frameWindow(bp int) window {
	return window{base: unsafe.Add(unsafe.Pointer(unsafe.SliceData(i.stack)), uintptr(bp)*8)}
}

// holdsKind reports that w is a value of kind k as a stack frame holds it.
func (i *Interpreter) holdsKind(w types.Boxed, k types.Kind) bool {
	switch {
	case w.Kind() == k:
		return true
	case k == types.KindI64 && w.Kind() == types.KindRef:
		_, ok := i.heap.At(w.Ref()).(types.I64)
		return ok
	default:
		return false
	}
}

// unboxSlot turns the i64 at slot into its raw word.
func (i *Interpreter) unboxSlot(slot int) {
	v := &i.stack[slot]
	*v = types.Boxed(i.unboxI64(v))
}

// record states that node n may fail or run host code now.
func (i *Interpreter) record(n *node) *frame {
	f := i.fr
	f.at = n
	return f
}

// boxTakes boxes the raw i64 words of the operands from base that stack code
// reads.
func (i *Interpreter) boxTakes(base int, takes []types.Kind) {
	for j, k := range takes {
		if k == types.KindI64 {
			i.stack[base+j] = i.boxUnlimited(i.stack[base+j])
		}
	}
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

// operand is the boxed word of a value of kind held as word, whose i64 is raw
// and whose reference the frame holds only when owned. Register frames and
// native ones turn into stack ones through it. It may pass the heap limit:
// the caller lifts it.
func (i *Interpreter) operand(kind types.Kind, word uint64, owned bool) types.Boxed {
	v := fromWord(i, kind, word)
	if !owned && kind == types.KindRef {
		i.heap.Retain(v)
	}
	return v
}

// boxUnlimited boxes the raw i64 word w for stack code. Register code already paid
// for the value, so its cell may pass the heap limit.
func (i *Interpreter) boxUnlimited(w types.Boxed) types.Boxed {
	if v := int64(w); types.IsBoxable(v) {
		return types.BoxI64(v)
	}
	defer i.heap.SetLimit(i.heap.SetLimit(0))
	return i.boxI64(int64(w))
}

// reclaim releases the cells lent since mark. It is small enough to inline, as
// most calls lend none.
func (i *Interpreter) reclaim(mark int) {
	if len(i.registers.lent) > mark {
		i.repay(mark)
	}
}

func (i *Interpreter) repay(mark int) {
	r := i.registers
	for len(r.lent) > mark {
		v := r.lent[len(r.lent)-1]
		r.lent = r.lent[:len(r.lent)-1]
		i.heap.Release(v)
	}
}

func (w window) get(r uint16) types.Boxed {
	return *(*types.Boxed)(unsafe.Add(w.base, uintptr(r)*8))
}

func (w window) set(r uint16, v types.Boxed) {
	*(*types.Boxed)(unsafe.Add(w.base, uintptr(r)*8)) = v
}

// operands are the operand stack before node n of u: the passes over u hold
// still, so one more meets n again.
func (u *function) operands(n *node) []operand {
	if n.link != nil && n.link.operands != nil {
		return n.link.operands
	}
	c := *u.compiler
	c.watch = n.id
	stack := c.rewalk(int(n.ip))
	// Few nodes are met; code that meets many deep ones keeps what the budget holds.
	if u.compiler.budget -= operandCost * len(stack); u.compiler.budget > 0 {
		if n.link == nil {
			n.link = &link{}
		}
		n.link.operands = stack
	}
	return stack
}

// compile gives u its register code and reports whether it did: a function that
// takes more than its budget stays in stack code.
func (c *registerCompiler) compile(u *function) bool {
	// Real code uses a few units a byte; the bound keeps a compile of 160 KB
	// under 64 MB live.
	c.u, c.budget = u, 1<<19+16*len(u.Code)
	c.learn()
	for s, t := range c.slots {
		switch t.Kind() {
		case types.KindI64:
			u.wide = append(u.wide, uint16(s))
		case types.KindRef:
			u.refs = append(u.refs, uint16(s))
		}
	}
	for j, borrowed := range c.borrows {
		if borrowed {
			u.borrows |= 1 << j
		}
	}
	u.blank = slices.Clone(u.zeros)
	for n, t := range u.Locals {
		if t.Kind() == types.KindI64 {
			u.blank[n] = 0
		}
	}

	for c.pass(); c.changed && c.budget > 0; c.pass() {
	}
	if c.budget <= 0 {
		u.regEntries, u.wide, u.refs, u.borrows, u.blank = nil, nil, nil, 0, nil
		return false
	}
	c.last = c.count
	c.resolve(u.edges)
	u.size = len(c.slots) + c.deepest
	c.publish()
	// The frames of u restore by what was learnt alone.
	c.stack, c.known, c.next, c.nodes, c.starts, c.edges = nil, nil, nil, nil, nil, nil
	u.compiler = c
	return true
}

// learn reads the blocks of the function.
func (c *registerCompiler) learn() {
	code := c.u.Code
	size := len(code) + 1
	c.slots, c.borrows = c.u.Declared(), transform.Borrows(c.u.Function)
	c.blocks, c.leaders, c.headers = make([]*block, size), make([]bool, size), make([]bool, size)
	// The offset past the code, where the module ends, has none.
	c.u.regEntries = make([]*regEntry, size)
	for ip := 0; ip < len(code); {
		inst := instr.Instruction(code[ip:])
		op := inst.Opcode()
		switch op {
		case instr.BR, instr.BR_IF, instr.BR_TABLE, instr.RESUME, instr.RESUME_THROW:
			for _, target := range instr.Targets(code, ip) {
				if target < 0 || target >= size {
					continue
				}
				c.leaders[target] = true
				if target <= ip && !c.headers[target] {
					c.headers[target] = true
					c.u.regEntries[target] = &regEntry{ip: target}
				}
			}
			if op == instr.RESUME || op == instr.RESUME_THROW {
				c.leaders[ip+inst.Width()] = true
			}
		}
		ip += inst.Width()
	}
	for _, h := range c.u.Handlers {
		if h.Catch >= 0 && h.Catch < size {
			c.leaders[h.Catch] = true
		}
	}
}

// publish makes the entries of the function: the start of every block, and past
// every instruction another frame may run above.
func (c *registerCompiler) publish() {
	u := c.u
	returns := false
	for ip := 0; ip < len(u.Code); {
		if ip == 0 || c.leaders[ip] || returns {
			e := u.regEntries[ip]
			if e == nil {
				e = &regEntry{ip: ip}
			}
			e.node = c.starts[ip]
			if b := c.blocks[ip]; b != nil {
				e.stack = kinds(b.stack)
			}
			u.regEntries[ip] = e
			u.activate(tierRegister, ip, e.run)
			e.slot = (*unsafe.Pointer)(unsafe.Pointer(&u.code[ip]))
			e.own = *(*unsafe.Pointer)(unsafe.Pointer(&u.handlers[tierRegister][ip]))
		}
		inst := instr.Instruction(u.Code[ip:])
		returns = inst.Opcode() == instr.CALL || inst.Opcode() == instr.SUSPEND
		ip += inst.Width()
	}
	u.start = u.regEntries[0]
}

// rewalk finds the operand stack before the node watch, from the start of the
// block it is in: what a frame that stands at the node ran at least once.
func (c *registerCompiler) rewalk(ip int) []operand {
	starts := func(ip int) bool {
		e := c.u.regEntries[ip]
		return e != nil && c.blocks[ip] != nil && e.node != nil && e.node.id <= c.watch
	}
	for ip >= 0 && !starts(ip) {
		ip--
	}
	if ip < 0 || c.watch > c.last {
		// The nodes of the edges come after those of every block.
		if c.pass(); c.found == nil {
			c.resolve(nil)
		}
		return c.found
	}
	c.known, c.next = make([]types.Type, len(c.slots)), c.place()
	c.count, c.live = c.u.regEntries[ip].node.id-1, false
	c.walk(ip)
	return c.found
}

// pass is one walk over the bytecode.
func (c *registerCompiler) pass() {
	code := c.u.Code
	if c.starts == nil {
		c.stack = make([]operand, 0, 8)
		c.known = make([]types.Type, len(c.slots))
		c.starts = make([]*node, len(code)+1)
		c.nodes = make([]node, 0, len(code)/4+2)
	}
	clear(c.starts)
	clear(c.known)
	c.stack, c.edges, c.nodes = c.stack[:0], c.edges[:0], c.nodes[:0]
	c.changed, c.deepest, c.live, c.count = false, 0, true, 0
	c.next = c.place()

	c.starts[0] = c.next
	c.walk(0)
}

// walk lowers the code from ip on.
func (c *registerCompiler) walk(ip int) {
	code := c.u.Code
	for c.ip = ip; c.ip < len(code); c.ip = c.end {
		if c.budget--; c.budget <= 0 && c.watch == 0 {
			return
		}
		c.end = c.ip + instr.Instruction(code[c.ip:]).Width()
		if c.leaders[c.ip] {
			c.arrive()
		}
		if c.live {
			c.protect()
			if len(c.slots)+len(c.stack) >= maxRegisters {
				c.deopt()
			} else {
				c.lower()
			}
		}
		if c.found != nil {
			return
		}
	}
	if c.leaders[len(code)] {
		c.arrive()
	}
	switch {
	case !c.live:
	case c.u.addr != 0:
		c.deopt()
	default:
		c.emit(node{run: regDone})
	}
}

// arrive ends the block that falls into the leader at ip and starts the next one
// with what that leader takes.
func (c *registerCompiler) arrive() {
	fell := c.live
	if fell {
		c.flush(0, len(c.stack))
		c.join(c.ip, c.stack)
	}
	b := c.blocks[c.ip]
	if b == nil || b.leaves || len(c.slots)+len(b.stack) >= maxRegisters {
		if fell {
			c.deopt()
		}
		c.live = false
		return
	}
	if fell {
		c.convert(b)
	}
	c.live = true
	c.stack = append(c.stack[:0], b.stack...)
	c.known = append(c.known[:0], b.known...)
	c.deepest = max(c.deepest, len(c.stack))
	if fell && c.headers[c.ip] {
		c.emit(node{run: regEnter, link: &link{entry: c.u.regEntries[c.ip]}})
	}
	if c.starts != nil {
		c.starts[c.ip] = c.next
	}
}

// resolve fills every edge: with its block, or with nodes on the way to it that
// box operands, enter a loop, or charge the work of a back edge, which edges
// states by offset.
func (c *registerCompiler) resolve(edges map[int]int) {
	for _, e := range c.edges {
		c.ip, c.end, c.stack = e.ip, e.ip, append(c.stack[:0], e.stack...)
		b, start, jump := c.blocks[e.ip], c.starts[e.ip], e.jump
		// A block without a start is stack code's.
		boxed := start != nil && c.converts(b)
		if start == nil {
			start = c.next
			c.deopt()
		}
		if boxed || jump == nil && c.headers[e.ip] {
			first := c.next
			if boxed {
				c.convert(b)
			}
			jump = c.emit(node{run: regJump})
			jump.next, start = start, first
		}
		switch {
		case e.ip <= e.from:
			jump.run, jump.k = regJumpBack, uint64(edges[e.from])
		case c.headers[e.ip]:
			jump.run, jump.link = regEnter, &link{entry: c.u.regEntries[e.ip]}
		}
		*e.to = start
	}
}

// lower translates the instruction at ip.
func (c *registerCompiler) lower() {
	inst := instr.Instruction(c.u.Code[c.ip:])
	switch code := inst.Opcode(); code {
	case instr.NOP:
	case instr.I32_CONST:
		v := int32(inst.Operand(0))
		c.push(operand{loc: inConst, kind: types.KindI32, imm: uint64(uint32(v)), known: true, n: v})
	case instr.I64_CONST:
		c.push(operand{loc: inConst, kind: types.KindI64, imm: inst.Operand(0)})
	case instr.F32_CONST:
		c.push(operand{loc: inConst, kind: types.KindF32, imm: uint64(uint32(inst.Operand(0)))})
	case instr.F64_CONST:
		c.push(operand{loc: inConst, kind: types.KindF64, imm: uint64(types.BoxF64(math.Float64frombits(inst.Operand(0))))})
	case instr.REF_NULL:
		c.push(operand{loc: inConst, kind: types.KindRef, imm: uint64(types.BoxedNull), typ: types.TypeAny()})
	case instr.CONST_GET:
		v, word, ok := c.module.Constant(int(inst.Operand(0)))
		if !ok {
			c.deopt()
			return
		}
		c.push(operand{loc: inConst, kind: v.Kind, imm: word, ref: v.Ref, typ: v.Type, n: v.Int, known: v.Const})
	case instr.LOCAL_GET:
		c.load(int(inst.Operand(0)))
	case instr.LOCAL_SET:
		c.store(int(inst.Operand(0)))
	case instr.LOCAL_TEE:
		if c.store(int(inst.Operand(0))); c.live {
			c.load(int(inst.Operand(0)))
		}
	case instr.GLOBAL_GET, instr.UPVAL_GET:
		c.global(inst)
	case instr.GLOBAL_SET, instr.GLOBAL_TEE, instr.UPVAL_SET:
		c.assign(inst)
	case instr.DROP, instr.DUP, instr.SWAP:
		c.shuffle(code)
	case instr.BR:
		c.flush(0, len(c.stack))
		jump := c.emit(node{run: regJump})
		c.branch(&jump.next, jump, instr.Targets(c.u.Code, c.ip)[0])
		c.live = false
	case instr.BR_IF, instr.BR_TABLE:
		c.choose(inst)
	case instr.CALL, instr.RETURN_CALL:
		c.call(inst)
	case instr.RETURN:
		c.ret()
	case instr.RESUME, instr.RESUME_THROW:
		c.resume(inst)
	case instr.SUSPEND:
		c.suspend(inst)
	case instr.THROW, instr.UNREACHABLE:
		// Neither goes on.
		if pops := len(instr.TypeOf(code).Pop); len(c.stack) >= pops {
			c.exec(pops, nil)
			c.live = false
		} else {
			c.deopt()
		}
	default:
		c.operate(inst)
	}
}

// operate translates an instruction Step types.
func (c *registerCompiler) operate(inst instr.Instruction) {
	eff, ok := c.module.Step(inst, c)
	if !ok {
		c.deopt()
		return
	}
	code := inst.Opcode()
	row := instr.TypeOf(code)
	top := len(c.stack) - 1
	switch {
	case row.Pop == nil && row.Push == nil, code == instr.CONT_NEW, code == instr.MAP_ITER, code == instr.ARRAY_ITER, code == instr.STRING_ITER,
		code == instr.REF_CAST && c.stack[top].kind != types.KindRef:
		// An object takes its words in place, and a walker its container.
		c.exec(eff.Pops, eff.Yields)
	case code == instr.REF_CAST && eff.Yields[0].Kind() == types.KindRef:
		// A cast to a reference checks it where it is.
		c.operation(node{a: c.read(top), low: uint16(top)}, variant{code: code, kind: types.KindRef})
		c.stack[top].typ = eff.Yields[0]
	default:
		c.value(code, eff)
	}
}

// exec runs the stack handler of the instruction on its operands in their stack
// positions.
func (c *registerCompiler) exec(pops int, yields []types.Type) {
	low := len(c.stack) - pops
	c.flush(low, len(c.stack))
	c.emit(node{run: regExec, low: uint16(low), link: &link{takes: kinds(c.stack[low:]), gives: kindsOf(yields)}})
	c.stack = c.stack[:low]
	c.yields(yields)
}

// value translates an operation on values, which borrows its operands. A
// comparison a br_if follows branches itself.
func (c *registerCompiler) value(code instr.Opcode, eff transform.Effect) {
	row := instr.TypeOf(code)
	low := len(c.stack) - eff.Pops
	yields, boxed := c.fit(code, row, low, eff.Yields)

	n, form := node{low: uint16(low)}, variant{code: code, kind: c.representation(code, low, yields)}
	if boxed {
		form.kind = types.KindAny
	}
	c.locate(&n, &form, row, low)

	if br, negate, ok := c.decides(row, yields); ok {
		c.flush(0, low)
		form.branch = true
		at := c.operation(n, form)
		c.stack = c.stack[:low]
		taken := &at.alt
		if negate {
			at.alt, taken = at.next, &at.next
		}
		c.branch(taken, nil, instr.Targets(c.u.Code, br)[0])
		// The br_if is the edge.
		c.edges[len(c.edges)-1].from = br
		c.end = br + instr.Instruction(c.u.Code[br:]).Width()
		return
	}
	if code == instr.SELECT {
		// k says which of the two operands are owned.
		for j := range 2 {
			if c.stack[low+j].owned() {
				n.k |= 1 << j
			}
		}
	} else {
		c.releases(low)
	}
	c.yield(n, form, low, yields)
}

// load pushes slot s, which stays there until something reads or keeps it.
func (c *registerCompiler) load(s int) {
	if s >= len(c.slots) {
		c.deopt()
		return
	}
	t := c.slots[s]
	if t == types.TypeAny() {
		switch {
		case c.known[s] != nil:
			t = c.known[s]
		case s < len(c.hints) && c.hints[s] != nil && s < len(c.borrows) && c.borrows[s]:
			t = c.hints[s]
		}
	}
	c.push(operand{loc: inSlot, slot: uint16(s), kind: t.Kind(), typ: t})
}

// store pops the top into slot s, after the operands that still borrow s take
// their own copy of it.
func (c *registerCompiler) store(s int) {
	top := len(c.stack) - 1
	if top < 0 || s >= len(c.slots) {
		c.deopt()
		return
	}
	declared, o := c.slots[s], c.stack[top]
	if o.loc == inSlot && int(o.slot) == s {
		c.stack = c.stack[:top]
		return
	}
	if !o.fits(declared) {
		c.deopt()
		return
	}
	for j := range top {
		if o := c.stack[j]; o.loc == inSlot && int(o.slot) == s {
			c.settle(j)
		}
	}

	c.known[s] = nil
	if declared == types.TypeAny() && o.kind == types.KindRef && o.typ != types.TypeAny() {
		c.known[s] = o.typ
	}
	dst := uint16(s)
	switch {
	case declared.Kind() == types.KindRef:
		c.emit(node{run: regStore, kind: o.kind, borrowed: o.kind == types.KindRef && !o.owned(), a: c.read(top), dst: dst})
	case o.kind == types.KindRef:
		a := c.read(top)
		c.releases(top)
		c.emit(node{run: regUnbox, kind: declared.Kind(), a: a, dst: dst})
	case o.loc == inConst:
		c.emit(node{run: regConst, k: uint64(constant(o.kind, o.imm)), dst: dst})
	default:
		c.emit(node{run: regMove, a: c.read(top), dst: dst})
	}
	c.stack = c.stack[:top]
}

// global pushes a global or upvalue.
func (c *registerCompiler) global(inst instr.Instruction) {
	declared, ok := c.declared(inst)
	if !ok {
		c.deopt()
		return
	}
	low := len(c.stack)
	c.yield(node{low: uint16(low), k: inst.Operand(0)}, variant{code: inst.Opcode(), kind: declared.Kind()}, low, []types.Type{declared})
}

// yield emits the operation n, which pops the operands from low up and pushes
// yields. A scalar the next instruction stores is written to its slot.
func (c *registerCompiler) yield(n node, form variant, low int, yields []types.Type) {
	if len(yields) == 1 {
		if s, ok := c.target(low, yields[0]); ok {
			n.dst = uint16(s)
			c.operation(n, form)
			c.stack = c.stack[:low]
			c.end += instr.Instruction(c.u.Code[c.end:]).Width()
			return
		}
	}
	if len(yields) > 0 {
		n.dst = c.reg(low)
	}
	c.operation(n, form)
	c.stack = c.stack[:low]
	c.yields(yields)
}

// assign stores the top to a global or upvalue, which a tee also keeps.
func (c *registerCompiler) assign(inst instr.Instruction) {
	top := len(c.stack) - 1
	declared, ok := c.declared(inst)
	if !ok || top < 0 || !c.stack[top].fits(declared) {
		c.deopt()
		return
	}
	o := c.stack[top]
	tee := inst.Opcode() == instr.GLOBAL_TEE
	borrowed := o.kind == types.KindRef && (tee || !o.owned())
	c.operation(node{a: c.read(top), low: uint16(top), k: inst.Operand(0), borrowed: borrowed}, variant{code: inst.Opcode(), kind: o.kind})
	if !tee {
		c.stack = c.stack[:top]
	}
}

// operation emits n with the handler of form.
func (c *registerCompiler) operation(n node, form variant) *node {
	row := instr.TypeOf(form.code)
	n.kind = form.kind
	if form.mode != modeReg {
		// Only a binary scalar operation has an immediate, of the kind of
		// either operand.
		n.k = uint64(constant(types.Kind(row.Pop[0].Repr()), n.k))
	}
	run, ok := registerHandlers[form]
	if !ok {
		// A kind a handler does not single out is one it reads off the operands.
		form.kind = types.KindAny
		run, ok = registerHandlers[form]
	}
	if slices.Contains(row.Spaces, instr.SpaceType) {
		// A type operand is resolved once; a bad one raises in stack code.
		index := int(instr.Instruction(c.u.Code[c.ip:]).Operand(0))
		if ok = ok && index < len(c.module.Types); ok {
			typ := c.module.Types[index]
			n.link = &link{typ: typ, kind: typ.Kind()}
		}
	}
	if n.run = run; !ok {
		n.run = regDeopt
	}
	return c.emit(n)
}

// shuffle moves operands without reading them.
func (c *registerCompiler) shuffle(code instr.Opcode) {
	top := len(c.stack) - 1
	if top < 0 || code == instr.SWAP && top < 1 {
		c.deopt()
		return
	}
	o := c.stack[top]
	switch code {
	case instr.DROP:
		if o.owned() {
			c.emit(node{run: regDrop, a: c.reg(top)})
		}
		c.stack = c.stack[:top]
	case instr.DUP:
		if o.loc == inReg {
			c.move(o.kind, c.reg(top), c.reg(top+1))
		}
		c.push(o)
	default:
		if o.loc == inReg || c.stack[top-1].loc == inReg {
			c.flush(top-1, top+1)
			c.emit(node{run: regSwap, a: c.reg(top - 1), b: c.reg(top)})
		}
		c.stack[top-1], c.stack[top] = c.stack[top], c.stack[top-1]
	}
}

// choose branches on the i32 on top.
func (c *registerCompiler) choose(inst instr.Instruction) {
	top := len(c.stack) - 1
	if top < 0 || c.stack[top].kind.Repr() != types.KindI32 {
		c.deopt()
		return
	}
	a := c.read(top)
	c.flush(0, top)
	targets := instr.Targets(c.u.Code, c.ip)
	if inst.Opcode() == instr.BR_IF {
		n := c.emit(node{run: regBrIf, a: a})
		c.stack = c.stack[:top]
		c.branch(&n.alt, nil, targets[0])
		return
	}
	table := make([]*node, len(targets))
	c.emit(node{run: regBrTable, a: a, link: &link{table: table}})
	c.stack = c.stack[:top]
	for i, target := range targets {
		c.branch(&table[i], nil, target)
	}
	c.live = false
}

// call translates CALL and RETURN_CALL. A call lends the arguments of params the
// callee never writes; an unknown callee is lent every reference it can be, and
// keeps what it does not borrow.
func (c *registerCompiler) call(inst instr.Instruction) {
	eff, ok := c.module.Step(inst, c)
	if !ok {
		c.deopt()
		return
	}
	top, low := len(c.stack)-1, len(c.stack)-eff.Pops
	callee := c.stack[top]
	fn := callee.typ.(*types.FunctionType)
	if !c.passes(low, fn.Params) {
		c.deopt()
		return
	}
	tail := inst.Opcode() == instr.RETURN_CALL
	if tail && !c.answers(fn.Returns) {
		c.deopt()
		return
	}
	var target *types.Function
	if callee.ref > 0 {
		target = c.module.Objects[callee.ref].Function
	}
	borrows := c.lend(target)

	x := &link{typ: fn, owned: callee.owned()}
	c.refer(low, fn.Params)
	for j := range fn.Params {
		// A frame says in one word which params it borrows.
		if o := c.stack[low+j]; !tail && j < maxParams && o.kind == types.KindRef && !o.owned() && (target == nil || borrows[j]) {
			c.copy(low+j, false)
			x.lent |= 1 << j
		} else {
			c.settle(low + j)
		}
	}
	x.takes, x.gives = kinds(c.stack[low:top]), kindsOf(fn.Returns)
	x.boxes = slices.Contains(x.takes, types.KindI64)
	n := node{run: regCallRef, dst: c.reg(low), low: uint16(low), link: x}
	if callee.loc == inConst && callee.ref > 0 {
		n.run, n.k = regCall, uint64(callee.ref)
	} else {
		n.a = c.read(top)
	}
	if tail {
		n.run, x.release = regTail, c.owned(0, low)
		c.emit(n)
		c.live = false
		return
	}
	c.emit(n)
	c.stack = c.stack[:low]
	c.yields(fn.Returns)
}

// ret returns the results on top, each in its position, and releases the
// references below them.
func (c *registerCompiler) ret() {
	var returns []types.Type
	if typ := c.u.Typ; typ != nil {
		returns = typ.Returns
	}
	low := len(c.stack) - len(returns)
	if c.u.addr == 0 || low < 0 || !c.passes(low, returns) {
		c.deopt()
		return
	}
	c.refer(low, returns)
	c.flush(low, len(c.stack))
	// k is what the frame may have to release: a bit for each slot, the last for
	// every other one and the operands.
	n := node{run: regReturn, a: c.reg(low), b: uint16(len(returns))}
	for _, s := range c.u.refs {
		n.k |= 1 << min(s, maxParams)
	}
	if held := c.owned(0, low); len(held) > 0 {
		n.k |= 1 << maxParams
		n.link = &link{release: held}
	}
	c.emit(n)
	c.live = false
}

// resume runs the continuation on top. Every operand is in its position: the
// next instruction and each clause are blocks.
func (c *registerCompiler) resume(inst instr.Instruction) {
	eff, ok := c.module.Step(inst, c)
	if !ok {
		c.deopt()
		return
	}
	top, low := len(c.stack)-1, len(c.stack)-eff.Pops
	cont := c.stack[top].typ.(*types.ContinuationType).Func
	params := cont.Params
	if inst.Opcode() == instr.RESUME_THROW {
		params = []types.Type{types.TypeAny()}
	}
	operands := inst.Operands()
	tags := operands[1 : 1+operands[0]]
	if !c.passes(low, params) || slices.ContainsFunc(tags, func(tag uint64) bool {
		return int(tag) >= len(c.module.Tags) || c.module.Tags[tag].Type == nil
	}) {
		c.deopt()
		return
	}
	c.refer(low, params)
	c.flush(0, len(c.stack))

	x := &link{takes: kinds(c.stack[low:]), gives: kindsOf(eff.Yields), table: make([]*node, len(tags)), clause: newClause(c.u.Code, c.ip)}
	c.emit(node{run: regResume, a: c.reg(low), dst: c.reg(low), low: uint16(low), link: x})
	c.stack = c.stack[:low]
	targets := instr.Targets(c.u.Code, c.ip)
	for i, index := range tags {
		tag := c.module.Tags[index]
		c.yields(tag.Type.Params)
		c.push(result(types.NewContinuationType(transform.Delivered(cont, tag))))
		x.clauses = append(x.clauses, kinds(c.stack[low:]))
		c.branch(&x.table[i], nil, targets[i])
		c.stack = c.stack[:low]
	}
	c.yields(eff.Yields)
}

// suspend hands the params on top to the resumer; its values take their place.
func (c *registerCompiler) suspend(inst instr.Instruction) {
	eff, ok := c.module.Step(inst, c)
	if !ok {
		c.deopt()
		return
	}
	index := inst.Operand(0)
	params := c.module.Tags[index].Type.Params
	low := len(c.stack) - eff.Pops
	if !c.passes(low, params) {
		c.deopt()
		return
	}
	c.refer(low, params)
	c.flush(low, len(c.stack))
	c.emit(node{run: regSuspend, a: c.reg(low), low: uint16(low), k: index, link: &link{takes: kinds(c.stack[low:]), gives: kindsOf(eff.Yields)}})
	c.stack = c.stack[:low]
	c.yields(eff.Yields)
}

// deopt hands the rest of the block to stack code.
func (c *registerCompiler) deopt() {
	c.emit(node{run: regDeopt})
	c.live = false
}

// answers reports that a tail callee returning results leaves what the callers
// of this function take, which Verify does not check.
func (c *registerCompiler) answers(results []types.Type) bool {
	return c.u.Typ != nil && slices.EqualFunc(results, c.u.Typ.Returns, func(got, want types.Type) bool {
		o := result(got)
		return o.kind == result(want).kind && o.fits(want)
	})
}

// protect records the state a handler whose region starts at ip catches in: the
// stack below its depth and the exception.
func (c *registerCompiler) protect() {
	for _, h := range c.u.Handlers {
		if h.Start != c.ip {
			continue
		}
		depth := h.Depth - len(c.slots)
		if depth < 0 || depth > len(c.stack) {
			continue
		}
		c.join(h.Catch, append(slices.Clone(c.stack[:depth]), result(nil)))
	}
}

// branch records that to is the block at ip, entered with the stack as it is.
func (c *registerCompiler) branch(to **node, jump *node, ip int) {
	c.join(ip, c.stack)
	c.budget -= operandCost * len(c.stack)
	c.edges = append(c.edges, edge{to: to, jump: jump, from: c.ip, ip: ip, stack: slices.Clone(c.stack)})
}

// join records that the block at ip is entered with stack, every operand in its
// stack position, widening what it takes.
func (c *registerCompiler) join(ip int, stack []operand) {
	b := c.blocks[ip]
	if b == nil {
		if c.budget -= operandCost*len(stack) + len(c.known); c.budget <= 0 && c.watch == 0 {
			return
		}
		b = &block{stack: make([]operand, len(stack)), known: slices.Clone(c.known)}
		for j, o := range stack {
			b.stack[j] = operand{kind: o.kind, typ: o.typ}
		}
		c.blocks[ip] = b
		// The pass has gone past a block behind it, and not yet read this one.
		c.changed = c.changed || ip < c.ip
		return
	}
	if b.leaves {
		return
	}
	if len(b.stack) != len(stack) {
		b.leaves, c.changed = true, true
		return
	}
	for s, t := range b.known {
		if t != nil && !same(t, c.known[s]) {
			b.known[s], c.changed = nil, true
		}
	}
	for j, o := range stack {
		was := b.stack[j]
		now := operand{kind: transform.Join(was.kind, o.kind), typ: was.typ}
		if was.kind != o.kind || !same(was.typ, o.typ) {
			now.typ = nil
			if now.kind == types.KindRef {
				now.typ = types.TypeAny()
			}
		}
		if now != was {
			b.stack[j], c.changed = now, true
		}
	}
}

// converts reports that entering b boxes an operand.
func (c *registerCompiler) converts(b *block) bool {
	for j, t := range b.stack {
		if boxes(c.stack[j], t) {
			return true
		}
	}
	return false
}

// convert boxes the operands b takes boxed.
func (c *registerCompiler) convert(b *block) {
	for j, t := range b.stack {
		if boxes(c.stack[j], t) {
			c.box(j)
		}
	}
}

// fit boxes the operands of any kind that the representation of code cannot take
// raw, and reports it when a scalar that a container takes raw was boxed.
func (c *registerCompiler) fit(code instr.Opcode, row instr.Type, low int, yields []types.Type) ([]types.Type, bool) {
	raw := types.KindRef
	switch code {
	case instr.SELECT:
		a, b := c.stack[low], c.stack[low+1]
		if a.kind == b.kind {
			raw = a.kind
		} else {
			yields = []types.Type{types.TypeAny()}
		}
	case instr.ARRAY_SET, instr.ARRAY_FILL, instr.STRUCT_SET:
		raw = c.representation(code, low, nil)
	}
	boxed := false
	for i, want := range row.Pop {
		j := len(c.stack) - 1 - i
		o := c.stack[j]
		if want != instr.KindAny {
			continue
		}
		if o.kind == types.KindRef {
			// Only the handler of any kind reads an i64 out of a boxed word.
			boxed = boxed || raw == types.KindI64
			continue
		}
		if raw != types.KindRef && raw != types.KindAny && o.kind.Repr() == raw.Repr() {
			continue
		}
		boxed = boxed || raw != types.KindRef && code != instr.SELECT
		c.box(j)
	}
	return yields, boxed
}

// representation is the kind the handler of code works on: the element of the
// array or the field of the struct it takes, else its first result.
func (c *registerCompiler) representation(code instr.Opcode, low int, yields []types.Type) types.Kind {
	if len(c.stack) > low {
		switch t := c.stack[low].typ.(type) {
		case *types.ArrayType:
			if code == instr.SELECT {
				// It gives the array, not an element.
				break
			}
			return t.ElemKind
		case *types.StructType:
			if code != instr.STRUCT_GET && code != instr.STRUCT_SET {
				break
			}
			if index := c.stack[low+1]; index.known && index.n >= 0 && int(index.n) < len(t.Fields) {
				return t.Fields[index.n].Kind
			}
			return types.KindAny
		}
	}
	if len(yields) > 0 && yields[0] != nil && code != instr.ARRAY_GET && code != instr.STRUCT_GET {
		return yields[0].Kind()
	}
	return types.KindAny
}

// locate gives n the places of its operands: a constant of a binary numeric
// operation is immediate, and more than three operands are contiguous.
func (c *registerCompiler) locate(n *node, form *variant, row instr.Type, low int) {
	switch pops := len(c.stack) - low; {
	case pops > 3:
		c.flush(low, len(c.stack))
		n.a = c.reg(low)
	case pops == 2 && row.Pop[0].IsNumeric() && row.Pop[1].IsNumeric():
		c.binary(n, form, low)
	case form.kind != types.KindAny && (form.code == instr.STRUCT_GET || form.code == instr.STRUCT_SET):
		// The kind of a field is known by its index, which is a constant.
		form.mode, n.a, n.k = modeRK, c.read(low), uint64(uint32(c.stack[low+1].n))
		if pops == 3 {
			n.c = c.read(low + 2)
		}
	default:
		regs := []*uint16{&n.a, &n.b, &n.c}
		for j := range pops {
			*regs[j] = c.read(low + j)
		}
	}
}

func (c *registerCompiler) binary(n *node, form *variant, low int) {
	left, right := c.stack[low], c.stack[low+1]
	// The word of an immediate takes the kind the operation pops, which a
	// bitwise operation would read in an i1 or i8 constant as well.
	bitwise := form.code == instr.I32_AND || form.code == instr.I32_OR || form.code == instr.I32_XOR
	immediate := func(o operand) bool { return o.loc == inConst && (!bitwise || o.kind == types.KindI32) }
	switch {
	case immediate(right):
		form.mode, n.a, n.k = modeRK, c.read(low), right.imm
	case !immediate(left):
		n.a, n.b = c.read(low), c.read(low+1)
	default:
		if mirror, ok := transform.Mirror(form.code); ok {
			form.code, form.mode, n.a, n.k = mirror, modeRK, c.read(low+1), left.imm
			return
		}
		form.mode, n.b, n.k = modeKR, c.read(low+1), left.imm
	}
}

// decides finds the br_if that follows the instruction, past an eqz that negates
// it, when the instruction is a comparison.
func (c *registerCompiler) decides(row instr.Type, yields []types.Type) (br int, negate, ok bool) {
	if row.Traps || len(yields) != 1 || yields[0] != types.TypeI1() || slices.ContainsFunc(row.Pop, func(k instr.Kind) bool { return !k.IsNumeric() }) {
		return 0, false, false
	}
	br = c.end
	if negate = c.follows(br, instr.I32_EQZ); negate {
		br++
	}
	return br, negate, c.follows(br, instr.BR_IF)
}

// target is the slot the local.set that follows stores a scalar result of type t
// in, when nothing below low borrows it.
func (c *registerCompiler) target(low int, t types.Type) (int, bool) {
	if t == nil || t.Kind() == types.KindRef || !c.follows(c.end, instr.LOCAL_SET) {
		return 0, false
	}
	s := int(instr.Instruction(c.u.Code[c.end:]).Operand(0))
	if s >= len(c.slots) || c.slots[s].Kind() != t.Kind() ||
		slices.ContainsFunc(c.stack[:low], func(o operand) bool { return o.loc == inSlot && int(o.slot) == s }) {
		return 0, false
	}
	return s, true
}

// follows reports the instruction at ip is code and only falls in from the one
// before it.
func (c *registerCompiler) follows(ip int, code instr.Opcode) bool {
	return ip < len(c.u.Code) && instr.Opcode(c.u.Code[ip]) == code && !c.leaders[ip] &&
		!slices.ContainsFunc(c.u.Handlers, func(h instr.Handler) bool { return h.Start == ip })
}

// releases emits what runs the operation after it and then releases the
// references it takes, the operands from low up that hold a count. Only
// array.new, which leaves for want of a handler, takes more than three.
func (c *registerCompiler) releases(low int) {
	switch held := c.owned(low, len(c.stack)); len(held) {
	case 1:
		c.emit(node{run: regRelease, a: held[0]})
	case 2:
		c.emit(node{run: regReleaseAll, a: held[0], b: held[1]})
	case 3:
		c.emit(node{run: regReleaseAll, a: held[0], b: held[1], c: held[2]})
	}
}

// declared is the type of the global or upvalue inst names.
func (c *registerCompiler) declared(inst instr.Instruction) (types.Type, bool) {
	from := c.module.Globals
	if code := inst.Opcode(); code == instr.UPVAL_GET || code == instr.UPVAL_SET {
		from = c.u.Captures
	}
	i := int(inst.Operand(0))
	if i >= len(from) {
		return nil, false
	}
	return from[i], true
}

// lend is transform.Borrows of a constant callee.
func (c *registerCompiler) lend(fn *types.Function) []bool {
	if fn == nil {
		return nil
	}
	b, ok := c.lends[fn]
	if !ok {
		if c.lends == nil {
			c.lends = map[*types.Function][]bool{}
		}
		b = transform.Borrows(fn)
		c.lends[fn] = b
	}
	return b
}

// passes reports that the operands from low up may be handed to params.
func (c *registerCompiler) passes(low int, params []types.Type) bool {
	for j, t := range params {
		o := c.stack[low+j]
		if !o.fits(t) || t.Kind() != types.KindRef && o.kind == types.KindRef {
			return false
		}
	}
	return true
}

// refer boxes the operands from low up that params take as references.
func (c *registerCompiler) refer(low int, params []types.Type) {
	for j, t := range params {
		if t.Kind() == types.KindRef && c.stack[low+j].kind != types.KindRef {
			c.box(low + j)
		}
	}
}

// flush puts the operands in [from, to) in their stack positions.
func (c *registerCompiler) flush(from, to int) {
	for j := from; j < to; j++ {
		c.settle(j)
	}
}

// box makes operand j a word of any kind that its stack position owns. Only an
// i64 is not already held as one.
func (c *registerCompiler) box(j int) {
	if o := &c.stack[j]; o.kind == types.KindI64 {
		c.emit(node{run: regBox, a: c.read(j), dst: c.reg(j)})
	} else {
		c.settle(j)
	}
	c.stack[j] = result(nil)
}

// settle puts operand j in its stack position, which holds its count.
func (c *registerCompiler) settle(j int) {
	c.copy(j, true)
	c.stack[j].loc = inReg
}

// read is the register operand j is read from.
func (c *registerCompiler) read(j int) uint16 {
	switch o := c.stack[j]; o.loc {
	case inSlot:
		return o.slot
	case inConst:
		c.copy(j, false)
	}
	return c.reg(j)
}

// copy writes operand j to its stack position, with a count of its own if
// counted; the operand stays where it was.
func (c *registerCompiler) copy(j int, counted bool) {
	switch o := c.stack[j]; {
	case o.loc == inSlot && counted:
		c.move(o.kind, o.slot, c.reg(j))
	case o.loc == inSlot:
		c.emit(node{run: regMove, a: o.slot, dst: c.reg(j)})
	case o.loc == inConst:
		n := node{run: regConst, k: uint64(constant(o.kind, o.imm)), dst: c.reg(j)}
		if counted && o.kind == types.KindRef {
			n.run = regConstRef
		}
		c.emit(n)
	}
}

// move copies a value of kind from register a to dst, with a count of its own.
func (c *registerCompiler) move(kind types.Kind, a, dst uint16) {
	n := node{run: regMove, a: a, dst: dst}
	if kind == types.KindRef {
		n.run = regMoveRef
	}
	c.emit(n)
}

// emit puts n at the current offset, in the frame the stack is now. It goes on
// at the node emitted after it.
func (c *registerCompiler) emit(n node) *node {
	at := c.next
	c.next = c.place()
	c.count++
	n.next, n.id = c.next, c.count
	n.ip, n.width = uint32(c.ip), uint16(c.end-c.ip)
	if c.count == c.watch {
		c.found = append([]operand{}, c.stack...)
	}
	*at = n
	return at
}

// place is a fresh node.
func (c *registerCompiler) place() *node {
	n := len(c.nodes)
	if n == cap(c.nodes) {
		c.nodes, n = make([]node, 0, n/2+4), 0
	}
	c.nodes = c.nodes[:n+1]
	return &c.nodes[n]
}

// owned are the registers of the operands in [from, to) that hold a count.
func (c *registerCompiler) owned(from, to int) []uint16 {
	var out []uint16
	for j := from; j < to; j++ {
		if c.stack[j].owned() {
			out = append(out, c.reg(j))
		}
	}
	return out
}

// reg is the register of stack position j.
func (c *registerCompiler) reg(j int) uint16 {
	return uint16(len(c.slots) + j)
}

// yields pushes the results of types.
func (c *registerCompiler) yields(yields []types.Type) {
	for _, t := range yields {
		c.push(result(t))
	}
}

func (c *registerCompiler) push(o operand) {
	c.stack = append(c.stack, o)
	c.deepest = max(c.deepest, len(c.stack))
}

// owned reports that the frame holds the count of the reference o is.
func (o operand) owned() bool {
	return o.loc == inReg && o.kind == types.KindRef
}

// fits reports that o may be written to a place declared t: a scalar never goes
// where a typed reference is declared, and a boxed word of any kind goes into a
// scalar place, which checks it.
func (o operand) fits(t types.Type) bool {
	if t.Kind() == types.KindRef {
		return o.kind == types.KindRef || t == types.TypeAny()
	}
	return o.kind == types.KindRef || o.kind.Repr() == t.Kind().Repr()
}

// boxes reports that entering a block that takes t boxes o: only an i64 is not
// held boxed.
func boxes(o, t operand) bool {
	return o.kind == types.KindI64 && t.kind == types.KindRef
}

// same reports that a and b are one type, or both unknown.
func same(a, b types.Type) bool {
	return a == b || a != nil && b != nil && a.Equals(b)
}

func kinds(stack []operand) []types.Kind {
	out := make([]types.Kind, len(stack))
	for j, o := range stack {
		out[j] = o.kind
	}
	return out
}

// kindsOf are the kinds of the values of types.
func kindsOf(yields []types.Type) []types.Kind {
	var out []types.Kind
	for _, t := range yields {
		out = append(out, result(t).kind)
	}
	return out
}

// result is the operand a value of type t is, in its stack position; nil is a
// boxed value of any kind.
func result(t types.Type) operand {
	if t == nil {
		t = types.TypeAny()
	}
	return operand{kind: t.Kind(), typ: t}
}

// constant is the register word of an immediate of kind: a boxed word, raw for an
// i64.
func constant(kind types.Kind, imm uint64) types.Boxed {
	switch kind {
	case types.KindI64, types.KindRef, types.KindAny:
		return types.Boxed(imm)
	default:
		return types.BoxWord(kind, imm)
	}
}
