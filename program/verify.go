package program

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

// VerifyError reports the first violation found in a program, located by
// function slot (0 = top-level code, j+1 = constant j, matching the
// interpreter's compiled code layout) and instruction byte offset. A function
// nested in a literal constant j reports slot j+1.
type VerifyError struct {
	Slot   int
	IP     int
	Opcode instr.Opcode
	Err    error
}

// checker verifies one function slot: it proves structural integrity (decode,
// operand bounds, control flow, termination) and then, where the bytecode is
// statically determinable, that the operand stack stays balanced and
// type-consistent.
type checker struct {
	prog *Program

	code      []byte
	locals    []types.Type
	captures  []types.Type
	table     []instr.Handler
	positions []instr.Position

	slot    int
	returns int
}

// block is one node of the control-flow graph: a maximal straight-line run of
// code [start, end) plus the indices of its successor and predecessor blocks.
type block struct {
	start int
	end   int
	succs []int
	preds []int
}

// stack is the abstract operand stack threaded through a basic block.
type stack struct {
	slots []slot
}

// slot is one abstract operand-stack entry: its kind plus, when the entry
// definitely holds a function or closure reference, that reference's signature.
// The signature lets CALL recover a callee's arity statically even though the
// bytecode carries no call type operand.
type slot struct {
	kind types.Kind
	typ  types.Type
}

// edge is the stack a terminator hands to the block that starts at byte offset to.
type edge struct {
	to int
	st *stack
}

// anyKind is the verifier's top element over types.Kind: a slot whose concrete
// kind could not be determined statically (a dynamic load, a host result, or a
// control-flow merge of two different kinds). anyKind satisfies any required
// kind and absorbs any merge, so the verifier never rejects on an unknown kind —
// only on a definite disagreement between two concrete kinds.
const anyKind = instr.KindAny

var (
	// ErrTruncated reports an instruction cut off by the end of its code.
	ErrTruncated = errors.New("truncated instruction")
	// ErrIndexOutOfRange reports an operand index outside its pool or frame.
	ErrIndexOutOfRange = errors.New("operand index out of range")
	// ErrStackUnderflow reports an instruction that pops more values than the stack holds.
	ErrStackUnderflow = errors.New("stack underflow")
	// ErrStackMismatch reports control-flow paths that reach a point with different stacks.
	ErrStackMismatch = errors.New("stack mismatch at control-flow merge")
	// ErrTypeMismatch reports an operand whose kind differs from the required one.
	ErrTypeMismatch = errors.New("operand type mismatch")
	// ErrFallThrough reports a function whose last path does not end in a return or jump.
	ErrFallThrough = errors.New("control falls off end of function")
	// ErrInvalidJump reports a branch target that is not an instruction boundary.
	ErrInvalidJump = errors.New("invalid jump")
	// ErrHandlerRange reports an exception handler whose protected range is invalid.
	ErrHandlerRange = errors.New("invalid exception handler range")
	// ErrHandlerTarget reports an exception handler whose catch target or depth is invalid.
	ErrHandlerTarget = errors.New("invalid exception handler target")
	// ErrPosition reports a source position that is unsorted, off an instruction boundary, or past the code.
	ErrPosition = errors.New("invalid source position")
	// ErrConstantRef reports an Array, Struct, or Map constant bound to a heap
	// or holding a reference other than null: either names slots of some other
	// heap, so nested references go through the literal forms.
	ErrConstantRef = errors.New("constant holds a reference")
	// ErrTag reports a nil control tag or one without a type.
	ErrTag = errors.New("invalid control tag")
	// ErrSymbol reports an import or export with an empty name, a space that
	// cannot be linked, an index outside its pool, or a const import that does
	// not name a body-less function.
	ErrSymbol = errors.New("invalid symbol")
	// ErrUndefined reports a body-less function outside a const import slot.
	ErrUndefined = errors.New("function has no body")
	// ErrDuplicate reports an export name defined twice.
	ErrDuplicate = errors.New("duplicate export")
	// ErrUnresolved reports an import with no definition, or a re-export cycle;
	// Snapshot also reports it for a program that still has imports.
	ErrUnresolved = errors.New("unresolved import")
	// ErrIncompatible reports an import and its export that differ in space or
	// type.
	ErrIncompatible = errors.New("incompatible import")
	// ErrNil reports a nil program.
	ErrNil = errors.New("nil program")
)

// Verify checks every function slot of prog and returns the first violation as
// a *VerifyError, or nil when the program is well-formed. Every function
// reachable from a constant is checked, including one nested in an array, map,
// or struct literal. A nil prog returns ErrNil.
func Verify(prog *Program) error {
	if prog == nil {
		return ErrNil
	}
	for _, tag := range prog.Tags {
		if tag == nil || tag.Type == nil {
			return &VerifyError{Err: ErrTag}
		}
	}
	if err := declarations(prog); err != nil {
		return err
	}
	top := &types.Function{Typ: &types.FunctionType{}, Locals: prog.Locals, Code: prog.Code, Handlers: prog.Handlers, Positions: prog.Positions}
	if err := newChecker(prog, 0, top).run(); err != nil {
		return err
	}
	for j, v := range prog.Values() {
		if fn, ok := v.(*types.Function); ok {
			if err := newChecker(prog, j+1, fn).run(); err != nil {
				return err
			}
			continue
		}
		if heap(v) != nil || !nullOnly(v) {
			return &VerifyError{Slot: j + 1, Err: ErrConstantRef}
		}
		elems, _ := children(v)
		for _, elem := range elems {
			if fn, ok := elem.(*types.Function); ok && len(fn.Code) == 0 {
				return &VerifyError{Slot: j + 1, Err: ErrUndefined}
			}
		}
	}
	return nil
}

// Snapshot returns a verified copy of prog: Clone, then Verify, so the copy
// that passed verification is the only one a caller runs. It returns Verify's
// errors, and ErrUnresolved naming every import when prog still has any: such a
// program runs nowhere.
func Snapshot(prog *Program) (*Program, error) {
	snap := prog.Clone()
	if err := Verify(snap); err != nil {
		return nil, err
	}
	if len(snap.Imports) > 0 {
		names := make([]string, len(snap.Imports))
		for i, sym := range snap.Imports {
			names[i] = sym.Name
		}
		return nil, fmt.Errorf("%w: %s", ErrUnresolved, strings.Join(names, ", "))
	}
	return snap, nil
}

func (e *VerifyError) Error() string {
	return fmt.Sprintf("verify: slot %d, ip %d, %s: %v", e.Slot, e.IP, instr.TypeOf(e.Opcode).Mnemonic, e.Err)
}

func (e *VerifyError) Unwrap() error {
	return e.Err
}

// declarations checks prog's import and export tables and that a body-less
// function sits only at a const import slot.
func declarations(prog *Program) error {
	declared := make(map[int]bool)
	slots := make(map[Symbol]bool, len(prog.Imports))
	for _, sym := range prog.Imports {
		if err := checkSymbol(prog, sym); err != nil {
			return err
		}
		slot := Symbol{Space: sym.Space, Index: sym.Index}
		if slots[slot] {
			return &VerifyError{Err: fmt.Errorf("%w: %q: %s %d is imported twice", ErrSymbol, sym.Name, sym.Space, sym.Index)}
		}
		slots[slot] = true
		if sym.Space != instr.SpaceConst {
			continue
		}
		if fn, ok := prog.Constants[sym.Index].(*types.Function); !ok || len(fn.Code) != 0 {
			return &VerifyError{Err: fmt.Errorf("%w: %q: const %d is not a body-less function", ErrSymbol, sym.Name, sym.Index)}
		}
		declared[sym.Index] = true
	}
	names := make(map[string]bool, len(prog.Exports))
	for _, sym := range prog.Exports {
		if err := checkSymbol(prog, sym); err != nil {
			return err
		}
		if names[sym.Name] {
			return &VerifyError{Err: fmt.Errorf("%w: %q", ErrDuplicate, sym.Name)}
		}
		names[sym.Name] = true
	}
	for j, c := range prog.Constants {
		if fn, ok := c.(*types.Function); ok && len(fn.Code) == 0 && !declared[j] {
			return &VerifyError{Slot: j + 1, Err: ErrUndefined}
		}
	}
	return nil
}

// checkSymbol checks that sym has a name, a linkable space, and an index inside
// its pool.
func checkSymbol(prog *Program, sym Symbol) error {
	if sym.Name == "" {
		return &VerifyError{Err: fmt.Errorf("%w: empty name", ErrSymbol)}
	}
	if sym.Space != instr.SpaceConst && sym.Space != instr.SpaceGlobal && sym.Space != instr.SpaceTag {
		return &VerifyError{Err: fmt.Errorf("%w: %q: %s is not linkable", ErrSymbol, sym.Name, sym.Space)}
	}
	if sym.Index < 0 || sym.Index >= prog.size(sym.Space) {
		return &VerifyError{Err: fmt.Errorf("%w: %q: %s index %d out of range", ErrSymbol, sym.Name, sym.Space, sym.Index)}
	}
	return nil
}

func newChecker(prog *Program, slot int, fn *types.Function) *checker {
	c := &checker{prog: prog, code: fn.Code, captures: fn.Captures, table: fn.Handlers, positions: fn.Positions, slot: slot}
	if fn.Typ != nil {
		c.locals = append(c.locals, fn.Typ.Params...)
		c.returns = len(fn.Typ.Returns)
	}
	c.locals = append(c.locals, fn.Locals...)
	return c
}

// run verifies the slot in four passes: structural decode/bounds, control-flow
// graph (branch targets), termination, then the best-effort stack dataflow.
func (c *checker) run() error {
	if len(c.code) == 0 {
		return c.sources()
	}
	if err := c.structure(); err != nil {
		return err
	}
	if err := c.handlers(); err != nil {
		return err
	}
	if err := c.sources(); err != nil {
		return err
	}
	blocks, err := c.blocks()
	if err != nil {
		return err
	}
	if err := c.terminate(blocks); err != nil {
		return err
	}
	return c.flow(blocks)
}

// handlers validates the exception table: each protected region is a non-empty
// in-bounds range whose start, end, and catch land on instruction boundaries.
// It runs before the CFG is built so a malformed table cannot split blocks
// mid-instruction.
func (c *checker) handlers() error {
	if len(c.table) == 0 {
		return nil
	}
	starts := c.starts()
	for _, h := range c.table {
		if h.Start < 0 || h.End > len(c.code) || h.Start >= h.End || !starts[h.Start] || !starts[h.End] {
			return c.fail(h.Start, instr.THROW, ErrHandlerRange)
		}
		if h.Catch < 0 || h.Catch >= len(c.code) || !starts[h.Catch] {
			return c.fail(h.Catch, instr.THROW, ErrHandlerTarget)
		}
	}
	return nil
}

// sources validates the source positions: IPs strictly ascend and each lands
// on an instruction boundary inside the code.
func (c *checker) sources() error {
	if len(c.positions) == 0 {
		return nil
	}
	starts := c.starts()
	prev := -1
	for _, p := range c.positions {
		if p.IP <= prev || p.IP >= len(c.code) || !starts[p.IP] {
			return c.fail(max(p.IP, 0), instr.NOP, ErrPosition)
		}
		prev = p.IP
	}
	return nil
}

// structure walks the code once, proving every instruction decodes within
// bounds, names a defined opcode, and carries in-range pool/local/upval indices.
func (c *checker) structure() error {
	for ip := 0; ip < len(c.code); {
		op := instr.Opcode(c.code[ip])
		if !instr.Valid(op) {
			return c.fail(ip, op, instr.ErrUnknownOpcode)
		}
		width, ok := c.width(ip)
		if !ok || ip+width > len(c.code) {
			return c.fail(ip, op, ErrTruncated)
		}
		if err := c.bounds(ip, op); err != nil {
			return err
		}
		ip += width
	}
	return nil
}

func (c *checker) bounds(ip int, op instr.Opcode) error {
	inst := instr.Instruction(c.code[ip:])
	if op == instr.RESUME || op == instr.RESUME_THROW {
		operands := inst.Operands()
		if tags := operands[0]; tags != operands[1+tags] {
			return c.fail(ip, op, instr.ErrOperandCount)
		}
	}
	for index, space := range inst.Spaces() {
		size := c.prog.size(space)
		switch space {
		case instr.SpaceLocal:
			size = len(c.locals)
		case instr.SpaceUpval:
			size = len(c.captures)
		}
		if inst.Operand(index) >= uint64(size) {
			return c.fail(ip, op, ErrIndexOutOfRange)
		}
	}
	return nil
}

// blocks builds the control-flow graph over the leaders of the code and
// validates that every branch target lands on an instruction boundary.
// Throws and traps transfer out of band, so no edges are added for them; the
// flow pass seeds catch blocks directly.
func (c *checker) blocks() ([]*block, error) {
	// Leaders are the sorted offsets where blocks start: branch targets,
	// instructions after terminators, and protected-region boundaries.
	// Top-level branches may target the virtual exit at len(code); function
	// branches must stay inside their body.
	offsets := []int{0}
	starts := c.starts()
	var failure error
	instr.ForEach(c.code, func(ip int, inst instr.Instruction) bool {
		next := ip + inst.Width()
		op := inst.Opcode()
		switch op {
		case instr.BR, instr.BR_IF, instr.BR_TABLE, instr.RESUME, instr.RESUME_THROW:
			for _, target := range instr.Targets(c.code, ip) {
				if target < 0 || target > len(c.code) || (target == len(c.code) && c.slot != 0) || !starts[target] {
					failure = c.fail(ip, op, ErrInvalidJump)
					return false
				}
				if target < len(c.code) {
					offsets = append(offsets, target)
				}
			}
		}
		switch op {
		case instr.UNREACHABLE, instr.RETURN, instr.THROW, instr.BR, instr.BR_IF, instr.RESUME, instr.RESUME_THROW:
			if next < len(c.code) {
				offsets = append(offsets, next)
			}
		}
		return true
	})
	if failure != nil {
		return nil, failure
	}
	for _, h := range c.table {
		for _, off := range []int{h.Start, h.End, h.Catch} {
			if off > 0 && off < len(c.code) {
				offsets = append(offsets, off)
			}
		}
	}
	slices.Sort(offsets)
	offsets = slices.Compact(offsets)

	blocks := make([]*block, len(offsets))
	for j := range offsets {
		end := len(c.code)
		if j+1 < len(offsets) {
			end = offsets[j+1]
		}
		blocks[j] = &block{start: offsets[j], end: end}
	}
	for j, b := range blocks {
		op, ip := c.last(b)
		switch op {
		case instr.UNREACHABLE, instr.RETURN, instr.THROW:
		case instr.BR, instr.BR_IF, instr.BR_TABLE, instr.RESUME, instr.RESUME_THROW:
			for _, target := range instr.Targets(c.code, ip) {
				if err := c.link(blocks, j, target); err != nil {
					return nil, err
				}
			}
			if op == instr.BR_IF || op == instr.RESUME || op == instr.RESUME_THROW {
				c.chain(blocks, j)
			}
		default:
			c.chain(blocks, j)
		}
	}
	for _, b := range blocks {
		slices.Sort(b.succs)
		slices.Sort(b.preds)
	}
	return blocks, nil
}

// starts is the set of byte offsets that begin an instruction, plus the
// past-the-end offset that closes the final protected region.
func (c *checker) starts() map[int]bool {
	starts := map[int]bool{len(c.code): true}
	instr.ForEach(c.code, func(ip int, _ instr.Instruction) bool {
		starts[ip] = true
		return true
	})
	return starts
}

// link records an edge from block src to the block containing dst, failing when
// dst is not the start of any block (a jump into the middle of an instruction).
func (c *checker) link(blocks []*block, src, dst int) error {
	if dst == len(c.code) && c.slot == 0 {
		return nil
	}
	for i, b := range blocks {
		if b.start <= dst && dst < b.end {
			blocks[src].succs = append(blocks[src].succs, i)
			blocks[i].preds = append(blocks[i].preds, src)
			return nil
		}
	}
	return c.fail(blocks[src].start, instr.Opcode(c.code[blocks[src].start]), ErrInvalidJump)
}

// chain links block j to its textual successor j+1.
func (c *checker) chain(blocks []*block, j int) {
	if j+1 < len(blocks) {
		blocks[j].succs = append(blocks[j].succs, j+1)
		blocks[j+1].preds = append(blocks[j+1].preds, j)
	}
}

// terminate requires every exit block of a function body to end in a real
// terminator. Top-level code (slot 0) is exempt: the interpreter ends it by
// running off the end of the code, so a trailing fall-through is expected.
func (c *checker) terminate(blocks []*block) error {
	if c.slot == 0 {
		return nil
	}
	for _, b := range blocks {
		op, ip := c.last(b)
		switch {
		case op == instr.BR_IF, op == instr.RESUME, op == instr.RESUME_THROW:
			// A conditional branch that ends the code falls off it when
			// not taken, even when its target gives the block successors. A
			// resume falls off it when the continuation returns.
			if ip+instr.Instruction(c.code[ip:]).Width() == len(c.code) {
				return c.fail(ip, op, ErrFallThrough)
			}
		case len(b.succs) > 0:
		case op == instr.RETURN, op == instr.RETURN_CALL, op == instr.UNREACHABLE, op == instr.THROW:
		default:
			return c.fail(ip, op, ErrFallThrough)
		}
	}
	return nil
}

// flow runs an abstract interpretation of the operand stack over the CFG to a
// fixpoint, checking for underflow, operand type confusion, and height
// disagreement at merges. When an instruction's stack effect cannot be
// determined statically (a dynamic-arity CALL, a stack-counted MAP_NEW, an
// extension op), it stops without a verdict: the structural passes already
// hold, and the interpreter guards the rest at runtime.
func (c *checker) flow(blocks []*block) error {
	entries := make([]*stack, len(blocks))
	entries[0] = &stack{}

	// Every catch block is entered with the exception payload above the
	// operands live at the throw, merging into entries.
	work := []int{0}
	for _, h := range c.table {
		operands := max(h.Depth-len(c.locals), 0)
		seed := &stack{}
		for range operands + 1 {
			seed.push(slot{kind: anyKind})
		}
		idx := slices.IndexFunc(blocks, func(b *block) bool { return b.start == h.Catch })
		if idx < 0 {
			continue
		}
		if entries[idx] == nil {
			entries[idx] = seed
			work = append(work, idx)
		} else if _, balanced := entries[idx].merge(seed); !balanced {
			return c.fail(h.Catch, instr.THROW, ErrStackMismatch)
		}
	}

	for len(work) > 0 {
		i := work[len(work)-1]
		work = work[:len(work)-1]

		st := entries[i].clone()
		done, edges, err := c.exec(blocks[i], st)
		if err != nil {
			return err
		}
		if done {
			return nil
		}
		if edges == nil {
			for _, s := range blocks[i].succs {
				edges = append(edges, edge{to: blocks[s].start, st: st})
			}
		}
		for _, e := range edges {
			s := slices.IndexFunc(blocks, func(b *block) bool { return b.start == e.to })
			if s < 0 {
				continue
			}
			if entries[s] == nil {
				entries[s] = e.st.clone()
				work = append(work, s)
				continue
			}
			changed, balanced := entries[s].merge(e.st)
			if !balanced {
				return c.fail(blocks[s].start, instr.Opcode(c.code[blocks[s].start]), ErrStackMismatch)
			}
			if changed {
				work = append(work, s)
			}
		}
	}
	return nil
}

// exec simulates one block's stack effect, returning done when an
// indeterminate op halts the dataflow. A terminator that hands its successors
// different stacks returns one edge per successor; otherwise edges is nil and
// every successor receives st.
func (c *checker) exec(b *block, st *stack) (done bool, edges []edge, err error) {
	for ip := b.start; ip < b.end; {
		inst := instr.Instruction(c.code[ip:])
		op := inst.Opcode()
		if op == instr.RESUME || op == instr.RESUME_THROW {
			return c.resume(st, inst, ip)
		}
		done, err := c.step(st, inst, op, ip)
		if err != nil {
			return false, nil, err
		}
		if done {
			return true, nil, nil
		}
		if op == instr.RETURN || op == instr.RETURN_CALL || op == instr.UNREACHABLE || op == instr.THROW {
			return false, nil, nil
		}
		width, _ := c.width(ip)
		ip += width
	}
	return false, nil, nil
}

// step applies one instruction's effect to st. Most opcodes use the fixed stack
// effect carried by instr.Type; the rest read program context (constants,
// locals, declared types, the callee signature) or report an indeterminate
// effect.
func (c *checker) step(st *stack, inst instr.Instruction, op instr.Opcode, ip int) (bool, error) {
	switch op {
	case instr.NOP, instr.UNREACHABLE, instr.BR:
		return false, nil
	case instr.REF_CAST:
		// A cast leaves its operand as the target type.
		if st.len() == 0 {
			return false, c.fail(ip, op, ErrStackUnderflow)
		}
		v := st.pop()
		t := c.prog.Types[inst.Operand(0)]
		if t == types.TypeAny() {
			// any admits every operand and leaves it as it was.
			st.push(v)
			return false, nil
		}
		st.push(slot{kind: t.Kind(), typ: t})
		return false, nil
	case instr.LOCAL_GET, instr.UPVAL_GET, instr.CONST_GET, instr.GLOBAL_GET:
		var t types.Type
		switch op {
		case instr.LOCAL_GET:
			t = c.locals[inst.Operand(0)]
		case instr.UPVAL_GET:
			t = c.captures[inst.Operand(0)]
		case instr.GLOBAL_GET:
			t = c.prog.Globals[inst.Operand(0)]
		default:
			v := c.prog.Constants[inst.Operand(0)]
			st.push(slot{kind: v.Kind(), typ: v.Type()})
			return false, nil
		}
		st.push(slot{kind: t.Kind(), typ: t})
		return false, nil
	case instr.LOCAL_TEE, instr.GLOBAL_TEE, instr.GLOBAL_SET:
		if st.len() == 0 {
			return false, c.fail(ip, op, ErrStackUnderflow)
		}
		switch op {
		case instr.GLOBAL_TEE:
			if !acceptsType(st.top(), c.prog.Globals[inst.Operand(0)]) {
				return false, c.fail(ip, op, ErrTypeMismatch)
			}
		case instr.GLOBAL_SET:
			if !acceptsType(st.pop(), c.prog.Globals[inst.Operand(0)]) {
				return false, c.fail(ip, op, ErrTypeMismatch)
			}
		}
		return false, nil
	case instr.DUP, instr.SWAP, instr.SELECT:
		need := 1
		switch op {
		case instr.SWAP:
			need = 2
		case instr.SELECT:
			need = 3
		}
		if st.len() < need {
			return false, c.fail(ip, op, ErrStackUnderflow)
		}
		switch op {
		case instr.DUP:
			st.push(st.top())
		case instr.SWAP:
			st.swap()
		default:
			st.pop()
			b := st.pop()
			a := st.pop()
			st.push(slot{kind: unify(a.kind, b.kind)})
		}
		return false, nil
	case instr.I32_AND, instr.I32_OR, instr.I32_XOR:
		if st.len() < 2 {
			return false, c.fail(ip, op, ErrStackUnderflow)
		}
		b := st.pop()
		a := st.pop()
		if !accepts(a.kind, types.KindI32) || !accepts(b.kind, types.KindI32) {
			return false, c.fail(ip, op, ErrTypeMismatch)
		}
		st.push(slot{kind: bitwise(a.kind, b.kind)})
		return false, nil
	case instr.CALL:
		return c.call(st, ip, op, false)
	case instr.RETURN_CALL:
		return c.call(st, ip, op, true)
	case instr.RETURN:
		if st.len() < c.returns {
			return false, c.fail(ip, op, ErrStackUnderflow)
		}
		return false, nil
	case instr.STRUCT_NEW:
		t, ok := c.prog.Types[inst.Operand(0)].(*types.StructType)
		if !ok {
			return true, nil
		}
		if st.len() < len(t.Fields) {
			return false, c.fail(ip, instr.STRUCT_NEW, ErrStackUnderflow)
		}
		st.drop(len(t.Fields))
		st.push(slot{kind: types.KindRef, typ: t})
		return false, nil
	case instr.ARRAY_NEW, instr.MAP_NEW, instr.CLOSURE_NEW:
		return true, nil
	case instr.CONT_NEW:
		return c.cont(st, ip, op)
	case instr.SUSPEND:
		return c.suspend(st, inst, ip, op)
	case instr.MAP_ITER, instr.ARRAY_ITER, instr.STRING_ITER:
		return c.iter(st, inst, ip, op)
	}

	t := inst.Type()
	if t.Pop == nil && t.Push == nil {
		return true, nil
	}
	if st.len() < len(t.Pop) {
		return false, c.fail(ip, op, ErrStackUnderflow)
	}
	for _, want := range t.Pop {
		if got := st.pop(); !accepts(got.kind, want) {
			return false, c.fail(ip, op, ErrTypeMismatch)
		}
	}
	for _, k := range t.Push {
		st.push(slot{kind: k})
	}
	return false, nil
}

// call resolves a CALL or RETURN_CALL: it pops the callee reference and, when
// the callee signature is statically known, the arguments, pushing the
// declared results. A dynamic target whose arity is unknown stops the dataflow.
func (c *checker) call(st *stack, ip int, op instr.Opcode, tail bool) (bool, error) {
	if st.len() == 0 {
		return false, c.fail(ip, op, ErrStackUnderflow)
	}
	fn, ok := st.pop().typ.(*types.FunctionType)
	if !ok {
		return true, nil
	}
	if st.len() < len(fn.Params) {
		return false, c.fail(ip, op, ErrStackUnderflow)
	}
	st.drop(len(fn.Params))
	if tail {
		return false, nil
	}
	pushAll(st, fn.Returns)
	return false, nil
}

// cont resolves CONT_NEW: it pops the callee and, when the callee signature is
// statically known, pushes the continuation over it. A dynamic callee stops the
// dataflow, as it does for CALL.
func (c *checker) cont(st *stack, ip int, op instr.Opcode) (bool, error) {
	if st.len() == 0 {
		return false, c.fail(ip, op, ErrStackUnderflow)
	}
	fn, ok := st.pop().typ.(*types.FunctionType)
	if !ok {
		return true, nil
	}
	st.push(contSlot(fn))
	return false, nil
}

// suspend resolves SUSPEND: it pops the tag's params and pushes its returns.
func (c *checker) suspend(st *stack, inst instr.Instruction, ip int, op instr.Opcode) (bool, error) {
	tag := c.prog.Tags[inst.Operand(0)].Type
	if st.len() < len(tag.Params) {
		return false, c.fail(ip, op, ErrStackUnderflow)
	}
	for i := len(tag.Params) - 1; i >= 0; i-- {
		if !accepts(st.pop().kind, tag.Params[i].Kind()) {
			return false, c.fail(ip, op, ErrTypeMismatch)
		}
	}
	pushAll(st, tag.Returns)
	return false, nil
}

// resume resolves RESUME and RESUME_THROW, the one op whose successors differ.
// It pops the continuation and its resume values, or the exception for
// RESUME_THROW. The fall-through successor, taken when the continuation
// returns, gets F.Returns. The successor of clause i gets the tag's params
// and the new continuation, which expects the tag's returns. A continuation of
// unknown signature stops the dataflow, as an unknown callee does for CALL.
func (c *checker) resume(st *stack, inst instr.Instruction, ip int) (bool, []edge, error) {
	op := inst.Opcode()
	if st.len() == 0 {
		return false, nil, c.fail(ip, op, ErrStackUnderflow)
	}
	cont, ok := st.pop().typ.(*types.ContinuationType)
	if !ok {
		return true, nil, nil
	}
	fn := cont.Func
	take := len(fn.Params)
	if op == instr.RESUME_THROW {
		take = 1
	}
	if st.len() < take {
		return false, nil, c.fail(ip, op, ErrStackUnderflow)
	}
	st.drop(take)

	operands := inst.Operands()
	next := ip + inst.Width()
	targets := instr.Targets(c.code, ip)

	edges := make([]edge, 0, 1+len(targets))
	for i, target := range targets {
		tag := c.prog.Tags[operands[1+i]].Type
		out := st.clone()
		pushAll(out, tag.Params)
		out.push(contSlot(&types.FunctionType{Params: tag.Returns, Returns: fn.Returns}))
		edges = append(edges, edge{to: target, st: out})
	}
	pushAll(st, fn.Returns)
	return false, append(edges, edge{to: next, st: st}), nil
}

// iter resolves MAP_ITER, ARRAY_ITER, and STRING_ITER: it pops the container
// and pushes the continuation that walks it. The tag takes no resume values,
// and its params must be one of the shapes the container's static type allows;
// a container of unknown type is accepted and checked when it is walked.
func (c *checker) iter(st *stack, inst instr.Instruction, ip int, op instr.Opcode) (bool, error) {
	if st.len() == 0 {
		return false, c.fail(ip, op, ErrStackUnderflow)
	}
	container := st.pop()
	tag := c.prog.Tags[inst.Operand(0)].Type
	if len(tag.Returns) != 0 {
		return false, c.fail(ip, op, ErrTypeMismatch)
	}
	// An unknown or any reference is checked at run time; any other type
	// names its container.
	var shapes [][]types.Type
	dynamic := false
	switch typ := container.typ.(type) {
	case *types.MapType:
		if op == instr.MAP_ITER {
			shapes = [][]types.Type{{typ.Key}, {typ.Key, typ.Elem}}
		}
	case *types.ArrayType:
		if op == instr.ARRAY_ITER {
			shapes = [][]types.Type{{typ.Elem}, {types.TypeI32(), typ.Elem}}
		}
	default:
		switch {
		case typ == types.TypeString() && op == instr.STRING_ITER:
			shapes = [][]types.Type{{types.TypeI32()}, {types.TypeString()}}
		case typ == types.TypeAny(), typ == nil && container.kind == types.KindRef:
			dynamic = true
		}
	}
	if !dynamic && !slices.ContainsFunc(shapes, func(shape []types.Type) bool {
		return slices.EqualFunc(tag.Params, shape, func(param, elem types.Type) bool { return param.Cast(elem) })
	}) {
		return false, c.fail(ip, op, ErrTypeMismatch)
	}
	st.push(contSlot(&types.FunctionType{}))
	return false, nil
}

// contSlot is the slot of a continuation over fn.
func contSlot(fn *types.FunctionType) slot {
	return slot{kind: types.KindRef, typ: types.NewContinuationType(fn)}
}

// last returns the final instruction of a block. run has already checked
// the code's structure, so the block is safe to walk with instr.ForEach.
func (c *checker) last(b *block) (instr.Opcode, int) {
	op, ip := instr.Opcode(0), b.start
	code := c.code[b.start:b.end]
	instr.ForEach(code, func(offset int, inst instr.Instruction) bool {
		op, ip = inst.Opcode(), b.start+offset
		return offset+inst.Width() < len(code)
	})
	return op, ip
}

// pushAll pushes one slot per type.
func pushAll(st *stack, typs []types.Type) {
	for _, t := range typs {
		st.push(slot{kind: t.Kind(), typ: t})
	}
}

// width returns the bounds-checked byte length of the instruction at ip,
// reporting ok=false when a variable-width count byte reaches past the code.
func (c *checker) width(ip int) (int, bool) {
	off := 1
	for _, w := range instr.TypeOf(instr.Opcode(c.code[ip])).Widths {
		if w > 0 {
			off += w
			continue
		}
		if ip+off >= len(c.code) {
			return 0, false
		}
		off += 1 + int(c.code[ip+off])*(-w)
	}
	return off, true
}

func (c *checker) fail(ip int, op instr.Opcode, err error) error {
	return &VerifyError{Slot: c.slot, IP: ip, Opcode: op, Err: err}
}

func (s *stack) len() int {
	return len(s.slots)
}

func (s *stack) top() slot {
	return s.slots[len(s.slots)-1]
}

func (s *stack) push(v slot) {
	s.slots = append(s.slots, v)
}

func (s *stack) pop() slot {
	v := s.slots[len(s.slots)-1]
	s.slots = s.slots[:len(s.slots)-1]
	return v
}

func (s *stack) drop(n int) {
	s.slots = s.slots[:len(s.slots)-n]
}

func (s *stack) swap() {
	n := len(s.slots)
	s.slots[n-1], s.slots[n-2] = s.slots[n-2], s.slots[n-1]
}

func (s *stack) clone() *stack {
	return &stack{slots: append([]slot(nil), s.slots...)}
}

// merge folds other's slots into s at a control-flow join, reporting whether s
// changed (so the successor must be re-evaluated) and whether the two states
// agree on height. A height disagreement is a structural defect; differing
// kinds widen to anyKind rather than failing.
func (s *stack) merge(other *stack) (changed, balanced bool) {
	if len(s.slots) != len(other.slots) {
		return false, false
	}
	for i := range s.slots {
		if k := unify(s.slots[i].kind, other.slots[i].kind); k != s.slots[i].kind {
			s.slots[i].kind = k
			changed = true
		}
		if s.slots[i].typ != nil && !s.slots[i].typ.Equals(other.slots[i].typ) {
			s.slots[i].typ = nil
			changed = true
		}
	}
	return changed, true
}

func acceptsType(got slot, want types.Type) bool {
	if want == types.TypeAny() {
		return true
	}
	if got.typ != nil {
		return want.Cast(got.typ)
	}
	return accepts(got.kind, want.Kind())
}

// bitwise computes the result kind of a width-closed integer op (and/or/xor):
// when both operands share one narrow kind the result keeps it (i8&i8 → i8,
// i1&i1 → i1, matching Rust/Swift), since the operation cannot escape that
// kind's value range. A mixed pair widens to the i32 representation they
// compute in; an unknown operand yields anyKind because narrowness cannot be
// proven.
func bitwise(a, b types.Kind) types.Kind {
	if a == b {
		return a
	}
	if a == anyKind || b == anyKind {
		return anyKind
	}
	return types.KindI32
}

// accepts reports whether an actual stack slot of kind got satisfies a required
// operand kind want. anyKind on either side unifies: the verifier stays
// permissive about unknowns and strict only about concrete disagreement.
// Kinds are compared by representation (Repr), so a narrow integer (i1, i8)
// satisfies an i32 operand — they share the i32 representation.
func accepts(got, want types.Kind) bool {
	return got == anyKind || want == anyKind || got.Repr() == want.Repr()
}

// unify folds two slot kinds at a control-flow join: equal kinds survive,
// anything else widens to anyKind.
func unify(a, b types.Kind) types.Kind {
	if a == b {
		return a
	}
	return anyKind
}

// nullOnly reports whether a container constant holds no reference word except
// null. Other values are not containers and pass.
func nullOnly(v types.Value) bool {
	null := func(word types.Boxed) bool {
		return word.Kind() != types.KindRef || word.Ref() == 0
	}
	switch v := v.(type) {
	case *types.Array:
		for i := range v.Len() {
			if !null(v.Index(i)) {
				return false
			}
		}
	case *types.Struct:
		for i := range v.Typ.Fields {
			if v.Typ.Fields[i].Kind == types.KindRef && !null(types.Boxed(v.Raw(i))) {
				return false
			}
		}
	case *types.Map:
		ok := true
		v.Range(func(key, val types.Boxed) bool {
			ok = null(key) && null(val)
			return ok
		})
		return ok
	}
	return true
}
