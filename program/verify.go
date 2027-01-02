package program

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/cfg"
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

	slot int
	// results are the declared results, none for top-level code.
	results []types.Type
}

// edge is the stack a terminator hands to the block that starts at byte offset to.
type edge struct {
	to int
	st *stack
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
	// fn is the constant function the slot holds, whose captures
	// CLOSURE_NEW checks.
	fn *types.Function
	// count is the constant i32 the slot holds when known, which an
	// instruction that takes as many operands as it says reads.
	count int32
	known bool
}

var (
	// ErrTruncated reports an instruction cut off by the end of its code.
	ErrTruncated = errors.New("truncated instruction")
	// ErrIndexOutOfRange reports an operand index outside its pool or frame.
	ErrIndexOutOfRange = errors.New("operand index out of range")
	// ErrStackUnderflow reports an instruction that pops more values than the stack holds.
	ErrStackUnderflow = errors.New("stack underflow")
	// ErrStackMismatch reports control-flow paths that reach a point with different stacks.
	ErrStackMismatch = errors.New("stack mismatch at control-flow merge")
	// ErrTypeMismatch reports an operand whose kind or type differs from the required one.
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
	// ErrConstantRef reports an Array, Struct, or Map constant, which lives in
	// one heap: a constant is the literal of one.
	ErrConstantRef = errors.New("constant is a heap container")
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
// or struct literal. An operand that definitely disagrees with a declared type is
// a violation (docs/verification.md Declared Types). A nil prog returns ErrNil.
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
	if err := newChecker(prog, 0, prog.Module()).run(); err != nil {
		return err
	}
	for j, v := range prog.Values() {
		if fn, ok := v.(*types.Function); ok {
			if err := newChecker(prog, j+1, fn).run(); err != nil {
				return err
			}
			continue
		}
		if container(v) {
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
		c.results = fn.Typ.Returns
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
	g, err := c.graph()
	if err != nil {
		return err
	}
	if err := c.terminate(g); err != nil {
		return err
	}
	return c.flow(g)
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
		width := instr.Instruction(c.code[ip:]).Width()
		if ip+width > len(c.code) {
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

// graph builds the control-flow graph. Top-level code may branch to its end;
// a function branch must stay inside its body.
func (c *checker) graph() (*cfg.Graph, error) {
	g, err := cfg.New(c.code, c.table)
	var jump *cfg.JumpError
	if errors.As(err, &jump) {
		return nil, c.fail(jump.IP, instr.Opcode(c.code[jump.IP]), ErrInvalidJump)
	}
	if err != nil {
		return nil, err
	}
	if c.slot != 0 && g.Exit >= 0 {
		for _, pred := range g.Pred(g.Exit) {
			ip := g.Blocks[pred].Last
			if slices.Contains(instr.Targets(c.code, ip), len(c.code)) {
				return nil, c.fail(ip, instr.Opcode(c.code[ip]), ErrInvalidJump)
			}
		}
	}
	return g, nil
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

// terminate requires every exit block of a function body to end in a real
// terminator. Top-level code (slot 0) is exempt: the interpreter ends it by
// running off the end of the code, so a trailing fall-through is expected.
func (c *checker) terminate(g *cfg.Graph) error {
	if c.slot == 0 {
		return nil
	}
	for i, b := range g.Blocks {
		if i == g.Exit {
			continue
		}
		op, ip := instr.Opcode(c.code[b.Last]), b.Last
		switch ends, falls := cfg.Ends(op); {
		case ends && falls:
			// A conditional branch that ends the code falls off it when
			// not taken, even when its target gives the block successors. A
			// resume falls off it when the continuation returns.
			if ip+instr.Instruction(c.code[ip:]).Width() == len(c.code) {
				return c.fail(ip, op, ErrFallThrough)
			}
		case ends, len(b.Succs) > 0:
		default:
			return c.fail(ip, op, ErrFallThrough)
		}
	}
	return nil
}

// flow runs an abstract interpretation of the operand stack over the CFG to a
// fixpoint, checking for underflow, operand type confusion, and height
// disagreement at merges. When an instruction's stack effect cannot be
// determined statically (a dynamic-arity CALL, a MAP_NEW of a computed count, an
// extension op), its block hands on no state: code reached only through it is
// not checked, the structural passes already hold, and the interpreter guards
// the rest at runtime.
func (c *checker) flow(g *cfg.Graph) error {
	entries := make([]*stack, g.Len())
	entries[0] = &stack{}

	// Every catch block is entered with the exception payload above the
	// operands live at the throw, merging into entries.
	work := []int{0}
	for _, h := range c.table {
		operands := max(h.Depth-len(c.locals), 0)
		seed := &stack{}
		for range operands + 1 {
			seed.push(slot{kind: instr.KindAny})
		}
		idx, ok := g.At(h.Catch)
		if !ok {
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
		done, edges, err := c.exec(g.Blocks[i], st)
		if err != nil {
			return err
		}
		if done {
			continue
		}
		if edges == nil {
			// A join is checked with the state that reaches it first, before
			// a later merge weakens it, so the order can decide the verdict:
			// a refusal is always on a real path, but code whose callee the
			// check cannot type may pass.
			for _, s := range slices.Sorted(slices.Values(g.Blocks[i].Succs)) {
				edges = append(edges, edge{to: g.Blocks[s].Start, st: st})
			}
		}
		for _, e := range edges {
			s, ok := g.At(e.to)
			if !ok || s == g.Exit {
				continue
			}
			if entries[s] == nil {
				entries[s] = e.st.clone()
				work = append(work, s)
				continue
			}
			changed, balanced := entries[s].merge(e.st)
			if !balanced {
				start := g.Blocks[s].Start
				return c.fail(start, instr.Opcode(c.code[start]), ErrStackMismatch)
			}
			if changed {
				work = append(work, s)
			}
		}
	}
	return nil
}

// exec simulates one block's stack effect, returning done when an
// indeterminate op ends the dataflow of its path. A terminator that hands its successors
// different stacks returns one edge per successor; otherwise edges is nil and
// every successor receives st.
func (c *checker) exec(b cfg.Block, st *stack) (done bool, edges []edge, err error) {
	for ip := b.Start; ip < b.End; {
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
		if op == instr.RETURN_CALL && c.slot == 0 {
			// The module's frame stays: it goes on when the callee returns.
			return false, []edge{{to: ip + inst.Width(), st: st}}, nil
		}
		if ends, falls := cfg.Ends(op); ends && !falls {
			return false, nil, nil
		}
		ip += inst.Width()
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
	case instr.REF_TO_VALUE, instr.REF_TO_POINTER:
		// A change of form leaves the operand what it was.
		if st.len() == 0 {
			return false, c.fail(ip, op, ErrStackUnderflow)
		}
		if !accepts(st.top().kind, types.KindRef) {
			return false, c.fail(ip, op, ErrTypeMismatch)
		}
		return false, nil
	case instr.I32_CONST:
		st.push(slot{kind: types.KindI32, count: int32(inst.Operand(0)), known: true})
		return false, nil
	case instr.CONST_GET:
		v := c.prog.Constants[inst.Operand(0)]
		fn, _ := v.(*types.Function)
		typ := v.Type()
		if fn != nil && fn.Typ == nil {
			// Read as run reads its body: no params and no results.
			typ = &types.FunctionType{}
		}
		count, known := v.(types.I32)
		st.push(slot{kind: v.Kind(), typ: typ, fn: fn, count: int32(count), known: known})
		return false, nil
	case instr.LOCAL_GET, instr.UPVAL_GET, instr.GLOBAL_GET:
		t := c.variable(inst)
		st.push(slot{kind: t.Kind(), typ: t})
		return false, nil
	case instr.LOCAL_SET, instr.LOCAL_TEE, instr.UPVAL_SET, instr.GLOBAL_SET, instr.GLOBAL_TEE:
		t := c.variable(inst)
		if err := c.expect(st, ip, op, t); err != nil {
			return false, err
		}
		if op != instr.LOCAL_TEE && op != instr.GLOBAL_TEE {
			st.drop(1)
		} else if top := st.top(); top.kind != t.Kind() && top.kind.Repr() == types.KindI32 && t.Kind().Repr() == types.KindI32 {
			// The tee leaves the integer as the variable holds it.
			count := types.BoxWord(t.Kind(), uint64(uint32(top.count))).I32()
			st.pop()
			st.push(slot{kind: t.Kind(), typ: t, count: count, known: top.known})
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
			if !accepts(st.pop().kind, types.KindI32) {
				return false, c.fail(ip, op, ErrTypeMismatch)
			}
			b := st.pop()
			a := st.pop()
			v := slot{kind: unify(a.kind, b.kind)}
			// As at a join, a type both operands share survives.
			if a.typ != nil && a.typ.Equals(b.typ) {
				v.typ = a.typ
			}
			st.push(v)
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
		return false, c.expect(st, ip, op, c.results...)
	case instr.STRUCT_NEW:
		t, ok := c.prog.Types[inst.Operand(0)].(*types.StructType)
		if !ok {
			return true, nil
		}
		fields := make([]types.Type, len(t.Fields))
		for i, f := range t.Fields {
			fields[i] = f.Type
		}
		if err := c.expect(st, ip, op, fields...); err != nil {
			return false, err
		}
		st.drop(len(fields))
		st.push(slot{kind: types.KindRef, typ: t})
		return false, nil
	case instr.ARRAY_NEW, instr.MAP_NEW, instr.ARRAY_APPEND:
		return c.counted(st, inst, ip)
	case instr.CLOSURE_NEW:
		return c.closure(st, ip)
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
	if n := len(t.Pop); n > 0 {
		if err := c.expect(st, ip, op, elements(op, st.slots[st.len()-n].typ)...); err != nil {
			return false, err
		}
	}
	for _, want := range t.Pop {
		if got := st.pop(); !accepts(got.kind, want) {
			return false, c.fail(ip, op, ErrTypeMismatch)
		}
	}
	for _, k := range t.Push {
		st.push(slot{kind: k})
	}
	if op == instr.ARRAY_NEW_DEFAULT {
		if typ, ok := c.prog.Types[inst.Operand(0)].(*types.ArrayType); ok {
			st.slots[len(st.slots)-1].typ = typ
		}
	}
	return false, nil
}

// call resolves a CALL or RETURN_CALL: it pops the callee reference and, when
// the callee signature is statically known, the arguments, pushing the
// declared results. The results of a tail callee are the running function's, so
// they must fit its own, in number and type, and a scalar must have its kind: the
// frame that would convert it is gone. Top-level code declares none and takes any. A dynamic target whose arity is unknown ends the dataflow of the path.
func (c *checker) call(st *stack, ip int, op instr.Opcode, tail bool) (bool, error) {
	if st.len() == 0 {
		return false, c.fail(ip, op, ErrStackUnderflow)
	}
	fn, ok := st.pop().typ.(*types.FunctionType)
	if !ok {
		return true, nil
	}
	if err := c.expect(st, ip, op, fn.Params...); err != nil {
		return false, err
	}
	st.drop(len(fn.Params))
	pushAll(st, fn.Returns)
	if !tail || c.slot == 0 {
		return false, nil
	}
	if !slices.EqualFunc(fn.Returns, c.results, func(t, declared types.Type) bool {
		return declared.Kind() == types.KindRef || t.Kind() == types.KindRef || t.Kind() == declared.Kind()
	}) {
		return false, c.fail(ip, op, ErrTypeMismatch)
	}
	return false, c.expect(st, ip, op, c.results...)
}

// counted resolves ARRAY_NEW, MAP_NEW, and ARRAY_APPEND, which take as many
// operands as the count on top of st says: each leaves its container. A count
// known only at run time ends the dataflow of the path, and so does what always
// traps: a negative count, or a type that is not of the container, which traps
// before it takes an operand. The elements are checked when it runs.
func (c *checker) counted(st *stack, inst instr.Instruction, ip int) (bool, error) {
	op := inst.Opcode()
	var typ types.Type
	ok := true
	switch op {
	case instr.ARRAY_NEW:
		typ = c.prog.Types[inst.Operand(0)]
		_, ok = typ.(*types.ArrayType)
	case instr.MAP_NEW:
		typ = c.prog.Types[inst.Operand(0)]
		_, ok = typ.(*types.MapType)
	}
	if !ok {
		return true, nil
	}
	if st.len() == 0 {
		return false, c.fail(ip, op, ErrStackUnderflow)
	}
	top := st.pop()
	if !accepts(top.kind, types.KindI32) {
		return false, c.fail(ip, op, ErrTypeMismatch)
	}
	if !top.known || top.count < 0 {
		return true, nil
	}
	values, container := int(top.count), 0
	switch op {
	case instr.MAP_NEW:
		values *= 2
	case instr.ARRAY_APPEND:
		container = 1
	}
	if st.len() < values+container {
		return false, c.fail(ip, op, ErrStackUnderflow)
	}
	st.drop(values)
	if op == instr.ARRAY_APPEND {
		if !accepts(st.top().kind, types.KindRef) {
			return false, c.fail(ip, op, ErrTypeMismatch)
		}
		return false, nil
	}
	st.push(slot{kind: types.KindRef, typ: typ})
	return false, nil
}

// closure resolves CLOSURE_NEW: it pops the callee and, when the callee is a
// constant function, its captures, each of which must fit its declared type,
// pushing the closure. A dynamic callee ends the dataflow of the path.
func (c *checker) closure(st *stack, ip int) (bool, error) {
	if st.len() == 0 {
		return false, c.fail(ip, instr.CLOSURE_NEW, ErrStackUnderflow)
	}
	callee := st.pop()
	if callee.fn == nil {
		return true, nil
	}
	if err := c.expect(st, ip, instr.CLOSURE_NEW, callee.fn.Captures...); err != nil {
		return false, err
	}
	st.drop(len(callee.fn.Captures))
	st.push(slot{kind: types.KindRef, typ: callee.typ})
	return false, nil
}

// cont resolves CONT_NEW: it pops the callee and, when the callee signature is
// statically known, pushes the continuation over it. A dynamic callee ends the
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
	if err := c.expect(st, ip, op, tag.Params...); err != nil {
		return false, err
	}
	st.drop(len(tag.Params))
	pushAll(st, tag.Returns)
	return false, nil
}

// resume resolves RESUME and RESUME_THROW, the one op whose successors differ.
// It pops the continuation and its resume values, or the exception for
// RESUME_THROW. The fall-through successor, taken when the continuation
// returns, gets F.Returns. The successor of clause i gets the tag's params
// and the new continuation, which expects the tag's returns. A continuation of
// unknown signature ends the dataflow of the path, as an unknown callee does for CALL.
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
	values := fn.Params
	if op == instr.RESUME_THROW {
		values = []types.Type{types.TypeAny()}
	}
	if err := c.expect(st, ip, op, values...); err != nil {
		return false, nil, err
	}
	st.drop(len(values))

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

// variable is the declared type of the local, capture, or global inst names.
func (c *checker) variable(inst instr.Instruction) types.Type {
	switch inst.Opcode() {
	case instr.LOCAL_GET, instr.LOCAL_SET, instr.LOCAL_TEE:
		return c.locals[inst.Operand(0)]
	case instr.UPVAL_GET, instr.UPVAL_SET:
		return c.captures[inst.Operand(0)]
	default:
		return c.prog.Globals[inst.Operand(0)]
	}
}

// expect checks that the operands on top of st fit want, whose last type is the
// top. It leaves them on st.
func (c *checker) expect(st *stack, ip int, op instr.Opcode, want ...types.Type) error {
	if st.len() < len(want) {
		return c.fail(ip, op, ErrStackUnderflow)
	}
	for i, got := range st.slots[st.len()-len(want):] {
		if !acceptsType(got, want[i]) {
			return c.fail(ip, op, ErrTypeMismatch)
		}
	}
	return nil
}

func (c *checker) fail(ip int, op instr.Opcode, err error) error {
	return &VerifyError{Slot: c.slot, IP: ip, Opcode: op, Err: err}
}

// pushAll pushes one slot per type.
func pushAll(st *stack, typs []types.Type) {
	for _, t := range typs {
		st.push(slot{kind: t.Kind(), typ: t})
	}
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
// kinds widen to instr.KindAny rather than failing.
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
		if s.slots[i].fn != nil && s.slots[i].fn != other.slots[i].fn {
			s.slots[i].fn = nil
			changed = true
		}
		if s.slots[i].known && (!other.slots[i].known || s.slots[i].count != other.slots[i].count) {
			s.slots[i].count, s.slots[i].known = 0, false
			changed = true
		}
	}
	return changed, true
}

// elements are the declared types of the operands that op writes into, or looks
// up in, a container of the static type, in stack order.
func elements(op instr.Opcode, container types.Type) []types.Type {
	switch typ := container.(type) {
	case *types.ArrayType:
		if op == instr.ARRAY_SET {
			return []types.Type{types.TypeI32(), typ.Elem}
		}
	case *types.MapType:
		switch op {
		case instr.MAP_SET:
			return []types.Type{typ.Key, typ.Elem}
		case instr.MAP_GET, instr.MAP_LOOKUP, instr.MAP_DELETE:
			return []types.Type{typ.Key}
		}
	}
	return nil
}

// acceptsType reports whether got may stand where want is declared. A static
// type bounds its value from above, so a known reference disagrees only when
// neither type casts to the other: a value typed any, or typed a struct with
// fewer fields, may still be a want. Everything else is compared as accepts does.
func acceptsType(got slot, want types.Type) bool {
	if want == types.TypeAny() || got.typ != nil && got.typ.Cast(want) {
		return true
	}
	if want.Kind() == types.KindRef && got.typ != nil {
		return want.Cast(got.typ)
	}
	return accepts(got.kind, want.Kind())
}

// bitwise computes the result kind of a width-closed integer op (and/or/xor):
// when both operands share one narrow kind the result keeps it (i8&i8 → i8,
// i1&i1 → i1, matching Rust/Swift), since the operation cannot escape that
// kind's value range. A mixed pair widens to the i32 representation they
// compute in; an unknown operand yields instr.KindAny because narrowness cannot be
// proven.
func bitwise(a, b types.Kind) types.Kind {
	if a == b {
		return a
	}
	if a == instr.KindAny || b == instr.KindAny {
		return instr.KindAny
	}
	return types.KindI32
}

// accepts reports whether an actual stack slot of kind got satisfies a required
// operand kind want. instr.KindAny on either side unifies: the verifier stays
// permissive about unknowns and strict only about concrete disagreement.
// Kinds are compared by representation (Repr), so a narrow integer (i1, i8)
// satisfies an i32 operand — they share the i32 representation.
func accepts(got, want types.Kind) bool {
	return got == instr.KindAny || want == instr.KindAny || got.Repr() == want.Repr()
}

// unify folds two slot kinds at a control-flow join: equal kinds survive,
// anything else widens to instr.KindAny.
func unify(a, b types.Kind) types.Kind {
	if a == b {
		return a
	}
	return instr.KindAny
}
