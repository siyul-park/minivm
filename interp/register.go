package interp

import (
	"slices"
	"unsafe"

	"github.com/siyul-park/minivm/instr"
	compiled "github.com/siyul-park/minivm/internal/threaded"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/types"
)

// Register code runs what internal/threaded compiles. A node's handler returns
// the next node, and nil when the running frame is no longer one of register
// code: it left, it pushed an exact frame, or it returned to an exact one. The
// exact dispatch goes on from there.
//
// A register frame has the layout of an exact one, and holds in its registers
// the boxed word of every value but an i64, which is raw. A reference in a
// slot or a constant is borrowed; one in its own stack position is owned.

// handler runs one node.
type handler func(*node, *Interpreter) *node

// window is the registers of the running frame.
type window struct {
	base unsafe.Pointer
}

// node is one compiled.Node bound to its handler.
type node struct {
	run  handler
	a    uint16
	b    uint16
	c    uint16
	dst  uint16
	kind types.Kind
	// width is the bytes of the node's instruction.
	width uint16
	// index is the node's place among those of its routine.
	index uint32
	// k is the constant word of the node, boxed but for an i64.
	k         uint64
	next, alt *node
	src       *compiled.Node
	// x is what only calls, tables, types and exact handlers need.
	x *link
}

// link is the part of a node few nodes have.
type link struct {
	typ   types.Type
	table []*node
	// first is the node whose operand regRelease releases once it has run.
	first *node
	// callee is the routine a call entered last, whose shape is the call's: the
	// only one of a constant function.
	callee *routine
	// host is the host function a call ran last, whose shape is the call's.
	host *HostFunction
	// kept are the params the callee of a constant call never releases.
	kept uint64
	// gives are, per clause of a resume, the kinds it delivers.
	gives [][]types.Kind
	// clause is the table of a resume.
	clause *clause
	// weight is the work of a back edge of a node that branches both ways.
	weight int
	// boxes reports that a call takes an i64, owned that its callee register
	// is an operand, whose count the call takes over.
	boxes, owned bool
}

// routine is one function in register code.
type routine struct {
	code *compiled.Code
	fn   *types.Function
	addr int
	// params and returns count the signature, slots the params and locals,
	// size the registers a frame needs; weight is the work of entering it.
	params, returns, slots, size, weight int
	// raw are the slots that hold an i64, refs those that hold a reference.
	raw, refs []uint16
	// borrows are the params the function never writes.
	borrows uint64
	// zeros are the words of the locals of a fresh frame.
	zeros []types.Boxed
	nodes []node
	// entries is, per offset, one past the index in code.Entries of the entry
	// there.
	entries []int
	start   *node
	// resume is the code of a register frame that waits for exact code.
	resume []func(*Interpreter)
}

// registers is what an interpreter running register code holds.
type registers struct {
	module   transform.Module
	routines []*routine
	// exact is the exact code of each function without the entries into
	// register code, which i.code carries.
	exact [][]func(*Interpreter)
	// entered marks a function entered once: a function without a loop takes
	// register code on its second entry.
	entered []bool
	// lent are cells Local made for a raw i64, released with the call.
	lent []types.Boxed
	// base is the count of lent cells the callers of the current run hold.
	base int
}

// maxParams bounds the params of a routine: a frame says in one word which of
// them it holds without a count, and a return in the same word which slots it
// may have to release, its last bit standing for everything else.
const maxParams = 63

func (w window) get(r uint16) types.Boxed {
	return *(*types.Boxed)(unsafe.Add(w.base, uintptr(r)*8))
}

func (w window) set(r uint16, v types.Boxed) {
	*(*types.Boxed)(unsafe.Add(w.base, uintptr(r)*8)) = v
}

func newRegisters() *registers {
	return &registers{}
}

// attachRegisters puts the entries into register code in front of the exact
// code of the function at addr.
func (i *Interpreter) attachRegisters(addr int, fn *types.Function) {
	r := i.registers
	if n := addr + 1 - len(r.exact); n > 0 {
		r.exact = append(r.exact, make([][]func(*Interpreter), n)...)
		r.routines = append(r.routines, make([]*routine, n)...)
		r.entered = append(r.entered, make([]bool, n)...)
	}
	exact := i.code[addr]
	r.exact[addr], r.routines[addr], r.entered[addr] = exact, nil, false

	code := slices.Clone(exact)
	hook := func(ip int) {
		inner := exact[ip]
		code[ip] = func(i *Interpreter) {
			if !i.enterRegisters(addr, ip) {
				inner(i)
			}
		}
	}
	if len(code) > 0 {
		hook(0)
	}
	for _, ip := range headers(fn.Code) {
		if ip > 0 && ip < len(code) {
			hook(ip)
		}
	}
	i.code[addr] = code
}

// enterRegisters turns the exact frame at ip of the function at addr into a register
// one and runs it, when it stands as an entry of the register code takes it.
func (i *Interpreter) enterRegisters(addr, ip int) bool {
	f := i.fr
	u := i.routineFor(addr, f.bp)
	if u == nil || ip >= len(u.entries) || u.entries[ip] == 0 {
		return false
	}
	entry := &u.code.Entries[u.entries[ip]-1]
	base := f.bp + u.slots
	if i.sp != base+len(entry.Stack) || f.bp+u.size > len(i.stack) {
		return false
	}
	for j, k := range entry.Stack {
		if !i.holdsKind(i.stack[base+j], k) {
			return false
		}
	}
	for _, s := range u.raw {
		i.unboxSlot(f.bp + int(s))
	}
	for j, k := range entry.Stack {
		if k == types.KindI64 {
			i.unboxSlot(base + j)
		}
	}
	n := &u.nodes[entry.Node]
	f.routine, f.at, f.phase, f.kept, f.clause = u, n, standing, 0, 0
	i.regs = i.frameWindow(f.bp)
	i.execute(n)
	return true
}

// detachRegisters forgets the function a removed cell held.
func (i *Interpreter) detachRegisters(addr int) {
	if r := i.registers; r != nil && addr < len(r.routines) {
		r.routines[addr], r.exact[addr], r.entered[addr] = nil, nil, false
	}
}

// routineFor is the register code of the function at addr, compiled when due: at
// the first entry of a function with a loop and the second of any other. The
// args at i.stack[bp:] say what an any param is given.
func (i *Interpreter) routineFor(addr, bp int) *routine {
	r := i.registers
	if addr >= len(r.routines) || r.exact[addr] == nil {
		return nil
	}
	if u := r.routines[addr]; u != nil {
		return u
	}
	fn := i.function(addr)
	params := 0
	if fn.Typ != nil {
		params = len(fn.Typ.Params)
	}
	if params > maxParams || len(fn.Code) == 0 {
		return nil
	}
	if !r.entered[addr] && len(headers(fn.Code)) == 0 {
		r.entered[addr] = true
		return nil
	}
	u := i.compileRoutine(addr, fn, i.hints(fn, bp))
	r.routines[addr] = u
	return u
}

// headers are the offsets a branch of code reaches from behind.
func headers(code []byte) []int {
	var out []int
	instr.ForEach(code, func(ip int, inst instr.Instruction) bool {
		switch inst.Opcode() {
		case instr.BR, instr.BR_IF, instr.BR_TABLE, instr.RESUME, instr.RESUME_THROW:
			for _, target := range instr.Targets(code, ip) {
				if target <= ip && !slices.Contains(out, target) {
					out = append(out, target)
				}
			}
		}
		return true
	})
	return out
}

func (i *Interpreter) compileRoutine(addr int, fn *types.Function, hints []types.Type) *routine {
	r := i.registers
	if r.module.Constants == nil {
		r.module = newModule(i)
	}
	code := compiled.Compile(compiled.Unit{Module: &r.module, Function: fn, Address: addr, Hints: hints})
	u := &routine{code: code, fn: fn, addr: addr, size: code.Size, weight: code.Weight}
	if fn.Typ != nil {
		u.params, u.returns = len(fn.Typ.Params), len(fn.Typ.Returns)
	}
	declared := fn.Declared()
	u.slots = len(declared)
	for s, t := range declared {
		switch t.Kind() {
		case types.KindI64:
			u.raw = append(u.raw, uint16(s))
		case types.KindRef:
			u.refs = append(u.refs, uint16(s))
		}
	}
	for j, borrowed := range transform.Borrows(fn) {
		if borrowed {
			u.borrows |= 1 << j
		}
	}
	u.zeros = types.Zeros(fn.Locals)
	for n, t := range fn.Locals {
		if t.Kind() == types.KindI64 {
			u.zeros[n] = 0
		}
	}
	u.entries = make([]int, len(fn.Code)+1)
	for n, e := range code.Entries {
		u.entries[e.IP] = n + 1
	}

	resume := func(i *Interpreter) { i.execute(i.resumeAt(i.fr.at)) }
	u.resume = make([]func(*Interpreter), len(fn.Code)+1)
	for ip := range u.resume {
		u.resume[ip] = resume
	}

	u.nodes = make([]node, len(code.Nodes))
	for n := range code.Nodes {
		i.bindNode(u, n)
		polls(&u.nodes[n])
	}
	u.start = &u.nodes[0]
	return u
}

// hints are the types of the references the first call passes for any params.
func (i *Interpreter) hints(fn *types.Function, bp int) []types.Type {
	if fn.Typ == nil {
		return nil
	}
	var hints []types.Type
	for j, t := range fn.Typ.Params {
		if t != types.TypeAny() || bp+j >= len(i.stack) {
			continue
		}
		w := i.stack[bp+j]
		if w.Kind() != types.KindRef || w == types.BoxedNull || !i.heap.Alive(w.Ref()) {
			continue
		}
		// An any slot holds a boxed word, so only the type of an object tells
		// more about it.
		if typ := i.heap.At(w.Ref()).Type(); typ.Kind() == types.KindRef {
			if hints == nil {
				hints = make([]types.Type, len(fn.Typ.Params))
			}
			hints[j] = typ
		}
	}
	return hints
}

// bindNode binds node n of u.
func (i *Interpreter) bindNode(u *routine, n int) {
	src := &u.code.Nodes[n]
	out := &u.nodes[n]
	form := src.Form
	*out = node{a: src.A, b: src.B, c: src.C, dst: src.Dst, kind: form.Kind, src: src, index: uint32(n)}
	if src.IP < len(u.fn.Code) {
		out.width = uint16(instr.Instruction(u.fn.Code[src.IP:]).Width())
	}
	if src.Next >= 0 && src.Next < len(u.nodes) {
		out.next = &u.nodes[src.Next]
	}
	if src.Alt >= 0 {
		out.alt = &u.nodes[src.Alt]
	}
	if form.Negate {
		out.next, out.alt = out.alt, out.next
	}

	switch form.Op {
	case compiled.OpValue, compiled.OpBranch:
		i.bindValue(u, out, form)
		if form.Code != instr.SELECT {
			releases(out)
		}
	case compiled.OpMove:
		out.run = moveHandler(form)
	case compiled.OpConst:
		out.k = uint64(constant(form.Kind, src.Imm))
		out.run = constHandler(form)
	case compiled.OpStore:
		out.run = regStore
	case compiled.OpUnbox:
		out.run = regUnbox
		releases(out)
	case compiled.OpBox:
		out.run = regBox
	case compiled.OpSwap:
		out.run = regSwap
	case compiled.OpRelease:
		out.run = regDrop
	case compiled.OpJump:
		out.run = regJump
	case compiled.OpBrIf:
		out.run = regBrIf
	case compiled.OpBrTable:
		out.x = &link{table: make([]*node, len(src.Table))}
		for j, t := range src.Table {
			out.x.table[j] = &u.nodes[t]
		}
		out.run = regBrTable
	case compiled.OpExec:
		out.run = regExec
	case compiled.OpSuspend:
		out.run = regSuspend
	case compiled.OpResume:
		out.x = &link{table: make([]*node, len(src.Table)), gives: src.Clauses, clause: newClause(u.fn.Code, src.IP)}
		for j, t := range src.Table {
			out.x.table[j] = &u.nodes[t]
		}
		out.run = regResume
	case compiled.OpCall:
		out.k = src.Imm
		out.x = &link{boxes: slices.Contains(src.Takes, types.KindI64), owned: slices.Contains(src.Release, out.a)}
		if src.Imm != 0 {
			for _, at := range src.Lent {
				out.x.kept |= 1 << (at - src.Dst)
			}
		}
		out.run = regCallRef
		if src.Imm != 0 {
			out.run = regCall
		}
	case compiled.OpTail:
		out.k = src.Imm
		out.x = &link{}
		out.run = regTail
	case compiled.OpReturn:
		out.b = uint16(len(src.Takes))
		for _, s := range u.refs {
			out.k |= 1 << min(s, maxParams)
		}
		if len(src.Release) > 0 {
			out.k |= 1 << maxParams
		}
		out.run = regReturn
	case compiled.OpDone:
		out.run = regDone
	default:
		out.run = regDepart
	}
}

// polls has n charge the work of its back edge.
func polls(n *node) {
	switch w := n.src.Weight; {
	case w == 0:
	case n.src.Form.Op == compiled.OpJump:
		n.run, n.k = regJumpBack, uint64(w)
	default:
		first := *n
		n.run, n.x = regPolled, &link{first: &first, weight: w}
	}
}

// releases has n release the registers its source names after what it was
// bound to run.
func releases(n *node) {
	// The operands of an operation on two or three are released together, as
	// exact code does; a constructor's many are moved, so no Close runs.
	if k := len(n.src.Release); k == 2 || k == 3 {
		first := *n
		n.run, n.x = regReleaseAll, &link{first: &first}
		return
	}
	for _, r := range n.src.Release {
		first := *n
		n.run, n.a, n.x = regRelease, r, &link{first: &first}
	}
}

// bindValue binds the node of a value or a branch to the handler of its form.
func (i *Interpreter) bindValue(u *routine, out *node, form compiled.Form) {
	src := out.src
	out.run = regDepart
	switch form.Code {
	case instr.GLOBAL_GET:
		out.run = regGlobalGet
		out.k = src.Imm
		return
	case instr.GLOBAL_SET, instr.GLOBAL_TEE:
		out.run = regGlobalSet
		out.k = src.Imm
		return
	case instr.UPVAL_GET:
		out.run = regUpvalGet
		out.k = src.Imm
		return
	case instr.UPVAL_SET:
		out.run = regUpvalSet
		out.k = src.Imm
		return
	case instr.SELECT:
		out.run = regSelect
		return
	}

	row := instr.TypeOf(form.Code)
	if form.Mode != compiled.ModeReg {
		// Only a binary scalar operation has an immediate, of the kind of
		// either operand.
		out.k = uint64(constant(types.Kind(row.Pop[0].Repr()), src.Imm))
	}
	// A type operand is resolved once; a bad one raises in exact code.
	if slices.Contains(row.Spaces, instr.SpaceType) {
		idx := int(instr.Instruction(u.fn.Code[src.IP:]).Operand(0))
		if idx >= len(i.types) {
			return
		}
		out.x = &link{typ: i.types[idx]}
	}
	if form.Code == instr.REF_CAST {
		if typ := out.x.typ; typ.Kind() == form.Kind || typ == types.TypeAny() {
			out.run = regCast
		}
		return
	}

	key := variant{code: form.Code, mode: form.Mode, kind: form.Kind, branch: form.Op == compiled.OpBranch}
	if run, ok := registered[key]; ok {
		out.run = run
		return
	}
	// A kind a handler does not single out is one it reads off the operands.
	key.kind = types.KindAny
	if run, ok := registered[key]; ok {
		out.run = run
	}
}

// constant is the register word of an immediate of kind: a boxed word, raw for
// an i64.
func constant(kind types.Kind, imm uint64) types.Boxed {
	switch kind {
	case types.KindI64, types.KindRef, types.KindAny:
		return types.Boxed(imm)
	default:
		return types.BoxWord(kind, imm)
	}
}

func (i *Interpreter) frameWindow(bp int) window {
	return window{base: unsafe.Add(unsafe.Pointer(unsafe.SliceData(i.stack)), uintptr(bp)*8)}
}

// holdsKind reports that w is a value of kind k as an exact frame holds it.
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

func (i *Interpreter) execute(n *node) {
	for n != nil {
		n = n.run(n, i)
	}
}
