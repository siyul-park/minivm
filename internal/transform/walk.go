package transform

import (
	"slices"
	"unsafe"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

type walker struct {
	Module
	members    members
	builder    *ssa.Builder
	block      int
	activation activation
	stack      []operand
	// closures is, per slot, the function of the closure this unit stored
	// there, 0 when unknown (see facts).
	closures []int

	// jump is the span a tail call looped to, -1 when none did. proof is the
	// target the last tail call resolved, whether or not it loops.
	jump   int
	proof  proof
	ip     int
	before []operand
	state  ssa.Value
	// forks are the stacks a terminator whose successors take different
	// stacks hands each of them, nil when every successor takes the walker's
	// own stack.
	forks []fork
}

// fork is the stack one successor of a terminator takes: succ indexes the
// span's successors.
type fork struct {
	succ  int
	stack []operand
}

// admission is a callee speculate admitted from feedback and the function it
// names.
type admission struct {
	callee Callee
	target *types.Function
}

// maxFields bounds the struct whose fields native code hashes and compares one
// by one: what a struct holds inline.
const maxFields = 4

// Depth implements Stack.
func (w *walker) Depth() int {
	return len(w.stack)
}

// Operand implements Stack.
func (w *walker) Operand(i int) Static {
	return w.stack[len(w.stack)-1-i].Static
}

// newWalker returns a walker at the start of block translating s, its stack
// the params of in's facts; it fails when a fact has no SSA representation.
func newWalker(t *translation, b *ssa.Builder, block int, s span, in facts) (*walker, bool) {
	stack := make([]operand, len(in.stack))
	for i, e := range in.stack {
		t, ok := typ(e.Kind)
		if !ok {
			return nil, false
		}
		stack[i] = operand{value: b.Param(block, t), fact: e}
	}
	return &walker{Module: t.module, members: t.acts, builder: b, block: block, activation: t.acts[s.act], stack: stack, closures: slices.Clone(in.closures), jump: -1}, true
}

// translate walks s and returns its terminator. An instruction the walker
// cannot translate ends the span in a fallback exit at its offset instead of
// failing the unit; nothing after it in s is reachable natively.
func (w *walker) translate(s span) ssa.Terminator {
	code := w.activation.function.Code
	last := instr.NOP
	for ip := s.Start; ip < s.End; {
		inst := instr.Instruction(code[ip:])
		w.begin(ip)
		switch inst.Opcode() {
		case instr.BR:
			return ssa.Terminator{Term: ssa.TermJump}
		case instr.BR_IF, instr.BR_TABLE:
			if len(w.stack) == 0 {
				return w.fallback()
			}
			args := []ssa.Value{w.stack[len(w.stack)-1].value}
			w.stack = w.stack[:len(w.stack)-1]
			if inst.Opcode() == instr.BR_TABLE {
				return ssa.Terminator{Term: ssa.TermBrTable, Args: args}
			}
			return ssa.Terminator{Term: ssa.TermBrIf, Args: args}
		case instr.RETURN:
			// The module has no caller to return to: stack code raises the trap.
			if w.activation.address == 0 || !w.answers() {
				return w.fallback()
			}
			return w.leave(ip)
		case instr.RETURN_CALL:
			return w.tail(ip)
		case instr.RESUME:
			if n := len(w.stack); n > 0 && w.stack[n-1].walk.tag != nil {
				return w.next(inst)
			}
			return w.resume(inst)
		case instr.RESUME_THROW:
			return w.resume(inst)
		case instr.SUSPEND:
			if !w.suspend(inst) {
				return w.fallback()
			}
			ip += inst.Width()
			continue
		case instr.CALL:
			if w.unseen() {
				return w.exit(ip)
			}
		}
		if !w.instruction(inst) {
			return w.fallback()
		}
		last = inst.Opcode()
		ip += inst.Width()
	}
	if len(s.Succs) > 0 {
		w.begin(s.End)
		return ssa.Terminator{Term: ssa.TermJump}
	}
	if last == instr.UNREACHABLE || last == instr.THROW {
		// A trap never returns: the span neither leaves nor completes, so it
		// releases nothing and claims no result count.
		return ssa.Terminator{Term: ssa.TermUnreachable}
	}
	if w.activation.address == 0 {
		return w.complete(s.End)
	}
	return w.leave(s.End)
}

func (w *walker) edges(succs []int, states []facts, ids []int) ([]ssa.Edge, bool) {
	if len(succs) == 0 {
		return nil, true
	}
	for _, succ := range succs {
		if len(states[succ].stack) != len(w.stack) {
			return nil, false
		}
	}
	for i := range w.stack {
		kind := states[succs[0]].stack[i].Kind
		for _, succ := range succs {
			if states[succ].stack[i].Kind != kind {
				return nil, false
			}
		}
		if kind == types.KindRef && w.stack[i].Kind != types.KindRef {
			w.box(i)
		}
		owned, borrowed := false, false
		for _, succ := range succs {
			if states[succ].stack[i].backing == backingStack {
				owned = true
			} else {
				borrowed = true
			}
		}
		if owned && borrowed {
			return nil, false
		}
		if owned {
			w.own(i)
		}
	}
	edges := make([]ssa.Edge, len(succs))
	for i, succ := range succs {
		edges[i] = ssa.Edge{Block: ids[succ], Args: values(w.stack)}
	}
	return edges, true
}

func (w *walker) instruction(inst instr.Instruction) bool {
	operation := inst.Opcode()
	switch operation {
	case instr.NOP:
		return true
	case instr.UNREACHABLE:
		return w.emit(operation, 0, nil)

	case instr.LOCAL_GET:
		return w.load(ssa.SpaceLocal, int(inst.Operand(0)))
	case instr.UPVAL_GET:
		return w.load(ssa.SpaceUpval, int(inst.Operand(0)))
	case instr.GLOBAL_GET:
		return w.load(ssa.SpaceGlobal, int(inst.Operand(0)))
	case instr.LOCAL_SET:
		return w.store(ssa.SpaceLocal, int(inst.Operand(0)))
	case instr.LOCAL_TEE:
		return w.tee(ssa.SpaceLocal, int(inst.Operand(0)))
	case instr.GLOBAL_SET:
		return w.store(ssa.SpaceGlobal, int(inst.Operand(0)))
	case instr.GLOBAL_TEE:
		return w.tee(ssa.SpaceGlobal, int(inst.Operand(0)))
	case instr.UPVAL_SET:
		return w.store(ssa.SpaceUpval, int(inst.Operand(0)))

	case instr.CONST_GET:
		return w.fetch(int(inst.Operand(0)))
	case instr.I32_CONST:
		val := int32(inst.Operand(0))
		return w.constant(uint64(uint32(val)), fact{Static: Static{Kind: types.KindI32, Int: val, Const: true}})
	case instr.I64_CONST:
		val := int64(inst.Operand(0))
		return w.constant(uint64(val), fact{Static: Static{Kind: types.KindI64}})
	case instr.F32_CONST:
		return w.constant(uint64(uint32(inst.Operand(0))), fact{Static: Static{Kind: types.KindF32}})
	case instr.F64_CONST:
		return w.constant(inst.Operand(0), fact{Static: Static{Kind: types.KindF64}})
	case instr.REF_NULL:
		return w.constant(uint64(types.BoxedNull), fact{Static: Static{Kind: types.KindRef}})

	case instr.CALL:
		return w.invoke(inst)

	case instr.DUP:
		if len(w.stack) == 0 {
			return false
		}
		w.dup()
		return true
	case instr.SWAP:
		if len(w.stack) < 2 {
			return false
		}
		n := len(w.stack)
		w.stack[n-1], w.stack[n-2] = w.stack[n-2], w.stack[n-1]
		return true
	case instr.DROP:
		if len(w.stack) == 0 {
			return false
		}
		w.release(w.stack[len(w.stack)-1])
		w.stack = w.stack[:len(w.stack)-1]
		return true
	default:
		return w.operate(inst)
	}
}

// operate translates an instruction Step types.
func (w *walker) operate(inst instr.Instruction) bool {
	operation := inst.Opcode()
	eff, ok := w.Step(inst, w)
	if !ok {
		return false
	}
	results := yielded(eff.Yields)
	pops := eff.Pops
	// Checked first: a case may change the walker.
	named, ok := w.check(operation, pops, results)
	if !ok {
		return false
	}

	switch operation {
	case instr.ARRAY_GET:
		w.guard(len(w.stack)-2, ssa.Shape{Form: ssa.FormArray, Elem: results[0].Kind})
	case instr.ARRAY_LEN:
		if array := w.array(w.Operand(0)); array != nil {
			w.guard(len(w.stack)-1, ssa.Shape{Form: ssa.FormArray, Elem: array.ElemKind})
		}
	case instr.ARRAY_SET:
		shape := w.stored()
		w.guard(len(w.stack)-3, shape)
		w.lift(shape)
	case instr.ARRAY_APPEND:
		if shape := w.appended(); shape.Form == ssa.FormArray {
			w.guard(len(w.stack)-2, shape)
			w.lift(shape)
		}
	case instr.ARRAY_SLICE:
		if shape := w.sliced(); shape.Form == ssa.FormArray {
			w.guard(len(w.stack)-3, ssa.Shape{Form: ssa.FormArray, Elem: shape.Elem})
			results[0].Type = w.typ(w.Operand(2))
		}
	case instr.STRUCT_GET:
		record := w.record(w.Operand(1))
		w.guard(len(w.stack)-2, ssa.Shape{Form: ssa.FormStruct, Type: uintptr(unsafe.Pointer(record))})
	case instr.STRUCT_SET:
		w.guard(len(w.stack)-3, ssa.Shape{Form: ssa.FormStruct, Type: w.written().Type})
	case instr.REF_CAST:
		cast := holds(w.named(inst))
		cast.Kind = results[0].Kind
		results[0] = cast
	case instr.REF_TO_VALUE, instr.REF_TO_POINTER:
		results[0].Type = w.typ(w.Operand(0))
	case instr.MAP_GET, instr.MAP_LOOKUP:
		w.guardMap(operation, w.Operand(pops-1).Type.(*types.MapType), pops)
	case instr.MAP_LEN, instr.MAP_SET, instr.MAP_DELETE:
		if m, ok := w.Operand(pops - 1).Type.(*types.MapType); ok {
			w.guardMap(operation, m, pops)
		}
	case instr.MAP_NEW_DEFAULT, instr.MAP_NEW, instr.STRUCT_NEW, instr.STRUCT_NEW_DEFAULT, instr.ARRAY_NEW_DEFAULT:
		results[0].Type = holds(w.named(inst)).Type
	case instr.MAP_ITER, instr.ARRAY_ITER, instr.STRING_ITER:
		results[0].walk = walk{tag: w.Tags[inst.Operand(0)], container: w.Operand(0).Type}
	case instr.CONT_NEW:
		if target := w.callee(len(w.stack) - 1); target != nil {
			results[0].Type = types.NewContinuationType(target.Typ)
			if callee := w.stack[len(w.stack)-1]; callee.closure == 0 && len(target.Captures) == 0 {
				results[0].body = callee.Ref
			}
		}
	case instr.CLOSURE_NEW:
		fn, _, _ := w.Constant(int(inst.Operand(0)))
		results[0].closure = fn.Ref
		captures := w.Objects[fn.Ref].Function.Captures
		w.narrow(len(w.stack)-len(captures), captures)
	}
	w.apply(operation, pops, named, results)
	return true
}

// lift boxes the i64 on top of the stack for the array of references shape
// admits. Boxing may run a Close that changes the array, so it comes before the
// operation reads the array's storage.
func (w *walker) lift(shape ssa.Shape) {
	if shape.Form == ssa.FormArray && shape.Elem == types.KindRef && w.Operand(0).Kind == types.KindI64 {
		w.box(len(w.stack) - 1)
	}
}

// invoke translates a CALL at w.ip, naming its callee by speculation when the
// stack does not, and typing it by what its site's callees share when it stays
// unresolved.
func (w *walker) invoke(inst instr.Instruction) bool {
	if len(w.stack) == 0 {
		return false
	}
	at := len(w.stack) - 1
	var seen *admission
	target := w.callee(at)
	if target == nil {
		if seen = w.speculate(at); seen != nil {
			target = seen.target
		}
	}
	var typ *types.FunctionType
	if target != nil {
		typ = target.Typ
	} else if callee := w.activation.profile.Callees[w.ip]; callee.Function == 0 {
		typ = callee.Type
	}
	if typ == nil {
		return false
	}
	w.stack[at].Type = typ
	eff, ok := w.Step(inst, w)
	if !ok {
		return false
	}
	results := yielded(eff.Yields)
	named, ok := w.check(instr.CALL, eff.Pops, results)
	if !ok {
		return false
	}
	if seen != nil {
		w.pin(at, *seen)
	}
	w.narrow(at-len(typ.Params), typ.Params)
	w.apply(instr.CALL, eff.Pops, named, results)
	return true
}

// yielded are the facts of yields, which carry only their kind: KindAny, which
// native code cannot hold, for a result of unknown kind.
func yielded(yields []types.Type) []fact {
	out := make([]fact, len(yields))
	for i, t := range yields {
		out[i].Kind = types.KindAny
		if t != nil {
			out[i].Kind = t.Kind()
		}
	}
	return out
}

// guardMap guards the map of operation, which pops pops operands, when native
// code lowers the operation on it (ssa.Shape.Serves): any other operation keeps
// the interpreter's, and a guard it never uses would only cost a deopt. A map of
// a reference type other than string gets none: the guard compares key kinds, so
// it could not tell it from a string map.
func (w *walker) guardMap(operation instr.Opcode, m *types.MapType, pops int) {
	top := len(w.stack)
	shape := ssa.Shape{Form: ssa.FormMap, Key: m.KeyKind, Elem: m.ElemKind}
	var key, value types.Kind
	if pops > 1 {
		key = w.stack[top-pops+1].Kind
		shape.Type, shape.Index = w.fields(w.Operand(pops - 2))
		if m.KeyKind == types.KindRef && shape.Type == 0 && !m.Key.Equals(types.TypeString()) {
			return
		}
	}
	if pops > 2 {
		value = w.stack[top-1].Kind
	}
	if shape.Serves(models[operation].op, key, value) {
		w.guard(top-pops, shape)
	}
}

// tee stores the top of the stack and leaves what the slot holds, borrowed from a
// slot that holds references as a load of it is. Nothing is counted ahead of the store,
// whose state holds the operand once.
func (w *walker) tee(space ssa.Space, index int) bool {
	_, held, ok := w.slot(space, index)
	if !ok || len(w.stack) == 0 {
		return false
	}
	w.narrowTo(len(w.stack)-1, held.Kind)
	top := w.stack[len(w.stack)-1]
	if !w.store(space, index) {
		return false
	}
	if top.Kind == types.KindRef && top.backing != backingConst {
		if held.Kind == types.KindRef {
			top.backing, top.offset = held.backing, held.offset
		} else {
			w.retain(top.value)
			top.backing, top.offset = backingStack, 0
		}
	}
	w.stack = append(w.stack, top)
	return true
}

// dup copies the top of the stack, which the caller has checked exists.
func (w *walker) dup() {
	top := w.stack[len(w.stack)-1]
	if top.Kind == types.KindRef && top.backing == backingStack {
		w.retain(top.value)
	}
	w.stack = append(w.stack, top)
}

// unseen reports whether the CALL at w.ip has no resolvable callee at a site
// that has never run: native code never reaches it, so it ends in an exit.
func (w *walker) unseen() bool {
	if len(w.stack) == 0 || w.callee(len(w.stack)-1) != nil {
		return false
	}
	_, seen := w.activation.profile.Callees[w.ip]
	return !seen
}

// speculate admits an unresolved CALL's callee from the unit's recorded
// feedback at this ip (see Module.Callees): the one function observed there.
// It declines by returning nil and changes nothing: pin applies the admission.
func (w *walker) speculate(at int) *admission {
	callee, ok := w.activation.profile.Callees[w.ip]
	if !ok {
		return nil
	}
	target := w.Objects[callee.Function].Function
	if target == nil || target.Typ == nil {
		return nil
	}
	if o := w.stack[at]; o.Kind != types.KindRef {
		return nil
	}
	return &admission{callee, target}
}

// pin applies what speculate admitted for the operand at: it guards the
// operand against the admitted constant and replaces the stack entry with it,
// so the CALL proceeds exactly as a resolved one; an owned operand (a ref.cast
// result) is released there, the pool keeping the constant alive. A closure
// callee keeps its operand, guarded to be a closure over the admitted function.
func (w *walker) pin(at int, seen admission) {
	ref := seen.callee.Function
	o := w.stack[at]
	if seen.callee.Closure {
		w.guard(at, closure(ref, seen.target))
		w.stack[at].closure = ref
		return
	}
	c := w.builder.Value(ssa.TypeRef)
	w.builder.Add(w.block, ssa.Operation{Op: ssa.OpConst, Const: uint64(types.BoxRef(ref)), Results: []ssa.Value{c}})
	guarded := w.builder.Value(ssa.TypeRef)
	w.builder.Add(w.block, ssa.Operation{
		Op:      ssa.OpGuardValue,
		Args:    []ssa.Value{o.value, c},
		State:   w.deopt(),
		Results: []ssa.Value{guarded},
	})
	w.release(operand{value: guarded, fact: o.fact})
	w.stack[at] = operand{value: c, fact: fact{Static: Static{Kind: types.KindRef, Ref: ref}, backing: backingConst}}
	if o.backing == backingStack && at < len(w.before) {
		w.before[at] = w.stack[at]
		w.state = ssa.NoValue
	}
}

func (w *walker) load(space ssa.Space, index int) bool {
	slot, out, ok := w.slot(space, index)
	if !ok {
		return false
	}
	t, ok := typ(out.Kind)
	if !ok {
		return false
	}
	if space == ssa.SpaceLocal {
		out.closure = w.closures[index]
	}
	value := w.builder.Value(t)
	w.builder.Add(w.block, ssa.Operation{Op: ssa.OpLoad, Slot: slot, Results: []ssa.Value{value}})
	if out.Kind == types.KindI64 {
		guarded := w.builder.Value(t)
		w.builder.Add(w.block, ssa.Operation{
			Op:      ssa.OpGuardKind,
			Args:    []ssa.Value{value},
			State:   w.deopt(),
			Results: []ssa.Value{guarded},
		})
		value = guarded
	}
	w.push(value, out)
	return true
}

func (w *walker) fetch(index int) bool {
	v, word, ok := w.Constant(index)
	if !ok {
		return false
	}
	out := fact{Static: Static{Kind: v.Kind, Ref: v.Ref}}
	if v.Kind == types.KindRef {
		out.backing = backingConst
	}
	return w.constant(word, out)
}

// emit appends opcode, popping pops operands to push results, when check
// admits it.
func (w *walker) emit(opcode instr.Opcode, pops int, results []fact) bool {
	named, ok := w.check(opcode, pops, results)
	if ok {
		w.apply(opcode, pops, named, results)
	}
	return ok
}

// apply appends opcode as emit does, for the named operands check returned for
// it. A case that changes the walker ahead of the append checks first and
// applies after, so the check runs once.
func (w *walker) apply(opcode instr.Opcode, pops, named int, results []fact) {
	out, kinds := make([]ssa.Value, len(results)), make([]types.Kind, len(results))
	for i, r := range results {
		out[i], kinds[i] = w.builder.Value(ssa.TypeOf(r.Kind)), r.Kind
	}
	adopted := Adopts(opcode, pops, kinds)
	var borrows []bool
	var shape ssa.Shape
	switch {
	case opcode.Writes(instr.Frame):
		borrows, shape = w.call()
	case adopted > 0:
		w.own(len(w.stack) - 1)
	}
	switch opcode {
	case instr.ARRAY_SET:
		shape = w.stored()
	case instr.STRUCT_SET:
		shape = w.written()
	case instr.ARRAY_APPEND:
		shape = w.appended()
	case instr.REF_EQ, instr.REF_NE:
		if t, index := w.fields(w.Operand(0)); t != 0 {
			shape = ssa.Shape{Form: ssa.FormStruct, Type: t, Index: index}
		}
	case instr.ARRAY_SLICE:
		shape = w.sliced()
	case instr.STRUCT_NEW:
		if results[0].Type != nil {
			shape = w.allocation(results[0])
		}
	}
	args := values(w.stack[len(w.stack)-named:])
	consumed := append([]operand(nil), w.stack[len(w.stack)-pops:]...)
	w.stack = w.stack[:len(w.stack)-pops]

	operation := ssa.Operation{Op: ssa.OpExec, Code: opcode, Shape: shape, Args: args, Results: out}
	if ssa.Immediate(opcode) {
		operation.Const = instr.Instruction(w.activation.function.Code[w.ip:]).Operand(0)
	}
	if r := models[opcode]; r.op != ssa.OpConst {
		operation.Op, operation.Code, operation.Cond = r.op, 0, r.cond
		if r.zero {
			// The zero is of the operand's lane: an i1 or i8 operand compares
			// with an i32 zero, which emits as an immediate.
			zero := w.builder.Value(w.builder.Type(args[0]).Lane())
			w.builder.Add(w.block, ssa.Operation{Op: ssa.OpConst, Results: []ssa.Value{zero}})
			operation.Args = append(args, zero)
		}
		if r.op == ssa.OpArrayNewDefault || r.op == ssa.OpStructNewDefault {
			operation.Shape = w.allocation(results[0])
		}
		if r.op == ssa.OpRefTest || r.op == ssa.OpRefCast {
			inst := instr.Instruction(w.activation.function.Code[w.ip:])
			operation.Shape = checked(w.named(inst), int(inst.Operand(0)))
		}
	}
	operation.State = w.deopt()
	w.builder.Add(w.block, operation)

	for i, r := range results {
		w.push(out[i], r)
	}

	if opcode == instr.SELECT && results[0].Kind == types.KindRef {
		w.retain(out[0])
	}
	for i := 0; i < len(consumed)-adopted; i++ {
		w.release(consumed[i])
	}

	for i, borrowed := range borrows {
		if borrowed {
			w.release(consumed[i])
		}
	}
}

// check reports whether emit of opcode, popping pops operands Step typed to push
// results, succeeds, and how many of the popped operands the opcode names. It
// changes nothing, so a decline leaves the state it found.
func (w *walker) check(opcode instr.Opcode, pops int, results []fact) (int, bool) {
	if len(w.stack) < pops {
		return 0, false
	}
	effect := instr.TypeOf(opcode)
	named := pops
	if effect.Pop != nil || effect.Push != nil {
		named = len(effect.Pop)
	}
	if named > pops {
		return 0, false
	}
	for _, r := range results {
		if _, ok := typ(r.Kind); !ok {
			return 0, false
		}
	}
	return named, true
}

// allocation is the Shape of the object an allocation at the current
// instruction yields: the declared type it names, and the type's index, which
// native code addresses its free bin by.
func (w *walker) allocation(result fact) ssa.Shape {
	index := int(instr.Instruction(w.activation.function.Code[w.ip:]).Operand(0))
	switch t := result.Type.(type) {
	case *types.StructType:
		return ssa.Shape{Form: ssa.FormStruct, Type: uintptr(unsafe.Pointer(t)), Index: index}
	default:
		array := t.(*types.ArrayType)
		return ssa.Shape{Form: ssa.FormArray, Elem: array.ElemKind, Type: uintptr(unsafe.Pointer(array)), Index: index}
	}
}

// stored is the specialization of an array.set, naming the element kind of the
// array: the value's own, which the guard checks, or the declared type's when it
// is a reference or a narrower integer. Where a deopt refuted that guard the
// place is unknown, so it counts as a reference.
func (w *walker) stored() ssa.Shape {
	kind := w.Operand(0).Kind
	array := w.array(w.Operand(2))
	if array == nil && w.activation.profile.Refuted[w.ip] {
		return ssa.Shape{Elem: types.KindRef}
	}
	if array != nil {
		if elem := array.ElemKind; elem == types.KindRef || (elem == types.KindI1 || elem == types.KindI8) && kind == types.KindI32 {
			kind = elem
		}
	}
	return ssa.Shape{Form: ssa.FormArray, Elem: kind}
}

// appended is the specialization of an array.append to an array of a declared
// type, naming its element kind; else none.
func (w *walker) appended() ssa.Shape {
	array := w.array(w.Operand(1))
	if array == nil {
		return ssa.Shape{}
	}
	return ssa.Shape{Form: ssa.FormArray, Elem: array.ElemKind}
}

// sliced is the specialization of an array.slice of an array of a declared
// type of scalars, naming the bins native code takes the result from
// (ScalarArrays); else none, also where a deopt refuted the guard it needs.
func (w *walker) sliced() ssa.Shape {
	array := w.array(w.Operand(2))
	if array == nil || !array.ElemKind.IsNumeric() || w.activation.profile.Refuted[w.ip] {
		return ssa.Shape{}
	}
	index := slices.IndexFunc(ScalarArrays(), array.Equals)
	return ssa.Shape{Form: ssa.FormArray, Elem: array.ElemKind, Index: len(w.Types) + index}
}

// written is the specialization of a struct.set of a constant field of a
// declared struct type, naming that type and the field's kind so lowering
// writes it with no walk of the type. Else it names only the kind of the field:
// the value's own, which lowering checks, or a reference where a deopt refuted
// the guard it needs.
func (w *walker) written() ssa.Shape {
	at, record := w.Operand(1), w.record(w.Operand(2))
	if record == nil || !at.Const || at.Int < 0 || int(at.Int) >= len(record.Fields) {
		if w.activation.profile.Refuted[w.ip] {
			return ssa.Shape{Elem: types.KindRef}
		}
		return ssa.Shape{Elem: w.Operand(0).Kind}
	}
	return ssa.Shape{Form: ssa.FormStruct, Type: uintptr(unsafe.Pointer(record)), Elem: record.Fields[at.Int].Kind}
}

// fields is the struct type v refers to and its index in the type table, when
// native code compares a value reference to one by its fields: each holds a
// scalar and there are at most maxFields; else none.
func (w *walker) fields(v Static) (uintptr, int) {
	record := w.record(v)
	if record == nil || len(record.Fields) > maxFields {
		return 0, 0
	}
	for _, f := range record.Fields {
		if !f.Kind.IsNumeric() {
			return 0, 0
		}
	}
	index := slices.IndexFunc(w.Types, func(t types.Type) bool { return record.Equals(t) })
	if index < 0 {
		return 0, 0
	}
	return uintptr(unsafe.Pointer(w.Types[index].(*types.StructType))), index
}

// call adopts every stack entry a CALL pops except a callee and an argument
// in a borrowed position (Borrows) backed by a local or a constant: the
// caller's own local cannot change during the call, and the constant pool is
// immortal. A global- or upvalue-backed borrowed argument or callee is
// adopted here, since the callee may overwrite that cell, and released by
// emit after the call instead of by the callee. It returns the resolved
// target's Borrows and, for a closure callee, the closure Shape the CALL
// carries. A CALL of no resolved target adopts every entry and carries the
// function type its site's callees share: nothing is lent or borrowed.
func (w *walker) call() ([]bool, ssa.Shape) {
	top := len(w.stack) - 1
	target := w.callee(top)
	if target == nil {
		w.adopt()
		return nil, ssa.Shape{Form: ssa.FormSignature, Type: uintptr(unsafe.Pointer(w.activation.profile.Callees[w.ip].Type))}
	}
	var shape ssa.Shape
	if ref := w.stack[top].closure; ref != 0 {
		shape = closure(ref, target)
	}
	borrows := Borrows(target)
	base := top - len(borrows)
	for i := max(base, 0); i < top; i++ {
		// A borrowed parameter takes a raw i64 as its boxed word, a heap cell
		// when wide that the callee never releases, so the caller boxes and
		// owns it, and releases it after the call.
		if borrows[i-base] && w.stack[i].Kind == types.KindI64 {
			w.box(i)
		}
	}
	for i := range w.stack {
		if i == top && w.lent(i) {
			continue
		}
		if i >= base && i < top && borrows[i-base] && w.lent(i) {
			continue
		}
		w.own(i)
	}
	return borrows, shape
}

// lent reports whether stack entry i's own backing survives a call unaided:
// a local slot the caller owns, or a constant, neither of which the call can
// change or free out from under it.
func (w *walker) lent(i int) bool {
	o := w.stack[i]
	return o.Kind == types.KindRef && (o.backing == backingLocal || o.backing == backingConst)
}

func (w *walker) complete(ip int) ssa.Terminator {
	w.begin(ip)
	w.adopt()
	return ssa.Terminator{Term: ssa.TermComplete, Args: values(w.stack), State: w.deopt()}
}

// answers reports that the function's results are on top of the stack and that
// the caller may take each scalar one raw, as its declared kind.
func (w *walker) answers() bool {
	n := w.activation.returns()
	if len(w.stack) < n {
		return false
	}
	for i, o := range w.stack[len(w.stack)-n:] {
		want := w.activation.function.Typ.Returns[i].Kind()
		if want != types.KindRef && o.Kind.Repr() != want.Repr() {
			return false
		}
	}
	return true
}

func (w *walker) leave(ip int) ssa.Terminator {
	w.begin(ip)
	n := min(w.activation.returns(), len(w.stack))
	if n > 0 {
		w.narrow(len(w.stack)-n, w.activation.function.Typ.Returns[:n])
		// The RETURN itself leaves with the converted results.
		w.before, w.state = append(w.before[:0], w.stack...), ssa.NoValue
	}
	args := make([]ssa.Value, 0, n)
	for i := len(w.stack) - n; i < len(w.stack); i++ {
		w.own(i)
		args = append(args, w.stack[i].value)
	}
	return ssa.Terminator{Term: ssa.TermReturn, Args: args, State: w.deopt()}
}

// tail ends a RETURN_CALL: a call whose frame a member of the translation can reuse loops to
// the callee's first span, any other leaves native execution.
func (w *walker) tail(ip int) ssa.Terminator {
	if len(w.stack) == 0 {
		return w.fallback()
	}
	target := w.callee(len(w.stack) - 1)
	if target == nil || len(w.stack) < 1+len(target.Typ.Params) {
		return w.fallback()
	}
	member, ok := w.reuses(target)
	if !ok {
		return w.fallback()
	}
	return w.loop(ip, member)
}

// next ends the span at a RESUME. One whose continuation is a built-in walker
// this unit made (walk), that names the walker's tag, and whose offset no
// deopt refuted, and whose tag takes an element (*.iter traps on a tag that
// takes none), becomes OpNext and a TermBrIf: to the RESUME's first clause
// of that tag with the element's values under the handle, or through it with
// the handle consumed (forks). Any other RESUME of a walker falls back: its
// prompt search and capture run in stack code. The step carries its map's Shape, which native code
// steps a map by, only for a map walker whose tag takes the map's key kind,
// and its element kind when it takes two values.
func (w *walker) next(inst instr.Instruction) ssa.Terminator {
	n := len(w.stack)
	if n == 0 || w.stack[n-1].walk.tag == nil || w.activation.profile.Refuted[w.ip] {
		return w.fallback()
	}
	made := w.stack[n-1].walk
	operands := inst.Operands()
	count, at := int(operands[0]), -1
	for i := range count {
		if t := int(operands[1+i]); t < len(w.Tags) && w.Tags[t] == made.tag {
			at = i
			break
		}
	}
	if at < 0 || len(made.tag.Type.Params) == 0 {
		return w.fallback()
	}
	results := []ssa.Value{w.builder.Value(ssa.TypeI1)}
	elems := make([]operand, 0, len(made.tag.Type.Params))
	kinds := make([]types.Kind, 0, len(made.tag.Type.Params))
	for _, param := range made.tag.Type.Params {
		out := holds(param)
		t, ok := typ(out.Kind)
		if !ok {
			return w.fallback()
		}
		value := w.builder.Value(t)
		results = append(results, value)
		elems = append(elems, operand{value: value, fact: out})
		kinds = append(kinds, out.Kind)
	}
	var shape ssa.Shape
	switch c := made.container.(type) {
	case *types.MapType:
		if len(kinds) <= 2 && slices.Equal(kinds, []types.Kind{c.KeyKind, c.ElemKind}[:len(kinds)]) {
			shape = checked(c, 0)
		}
	case *types.ArrayType:
		if len(kinds) <= 2 && slices.Equal(kinds, []types.Kind{types.KindI32, c.ElemKind}[2-len(kinds):]) {
			shape = checked(c, 0)
		}
	}
	w.own(n - 1)
	handle := w.stack[n-1]
	w.builder.Add(w.block, ssa.Operation{Op: ssa.OpNext, Const: operands[1+at], Shape: shape, Args: []ssa.Value{handle.value}, Results: results, State: w.deopt()})
	below := w.stack[:n-1]
	w.forks = []fork{
		{succ: at, stack: append(append(slices.Clone(below), elems...), handle)},
		{succ: count, stack: slices.Clone(below)},
	}
	return ssa.Terminator{Term: ssa.TermBrIf, Args: results[:1]}
}

// resume ends the span at a RESUME or RESUME_THROW of a continuation whose
// function type F the unit knows (the handle's Type). It becomes an OpCall of
// FormResume whose callee argument is the handle; the body's return falls
// through with F's returns and consumes the continuation. Const is the tags
// the prompt delivers (deliveries): a suspension with one of them returns to
// the clause that takes it, through a TermBrTable on the call's last result,
// with the tag's params and the handle in the results before it, clause by
// clause in tag order, past F's returns. Function is the plain function the
// body runs when native code runs it under the RESUME's prompt: a RESUME of
// a continuation this unit made over one (fact.body), starting a fresh one
// and entering a suspended one where it suspended, unless the module has no
// continuation layout, a deopt refuted its check, or the body suspends a tag
// a clause takes but the prompt delivers no tag. Function is 0 for any other:
// the interpreter serves the RESUME (jit.ExitResume), and the prompt
// delivers every tag a clause takes. A suspension with a tag no clause takes
// passes the prompt on. The RESUME falls back when F is unknown or a return
// has no native representation, a served body's i64 included.
func (w *walker) resume(inst instr.Instruction) ssa.Terminator {
	eff, ok := w.Step(inst, w)
	if !ok {
		return w.fallback()
	}
	n := len(w.stack)
	handle, passes := w.stack[n-1], eff.Pops-1
	cont := handle.Type.(*types.ContinuationType).Func
	// A body native code runs delivers every tag a call of it may suspend
	// with (Object.Suspends) when it owns all its params (Borrows), as a
	// suspended frame does; a body the interpreter runs, every tag. Only a
	// fresh handle, whose params are the body's own (the handle's Type), passes
	// them for the body to borrow.
	body, mask, clauses, borrows := handle.body, uint64(0), []int(nil), []bool(nil)
	if body != 0 && inst.Opcode() == instr.RESUME && w.Continuations && !w.activation.profile.Refuted[w.ip] {
		fn := w.Objects[body].Function
		borrows = Borrows(fn)
		if cont != fn.Typ && slices.Contains(borrows, true) {
			// A suspended frame owns its params, which the body's native
			// code would leave to a caller that lent none.
			body = 0
		} else if !slices.Contains(borrows, true) {
			mask, clauses = w.deliveries(inst, w.Objects[body].Suspends)
		}
		if mask == 0 && w.Objects[body].Suspends&Takes(w.Tags, inst) != 0 {
			body = 0
		}
	} else {
		body = 0
	}
	if body == 0 {
		borrows = nil
		mask, clauses = w.deliveries(inst, ^uint64(0))
	}
	results := make([]operand, len(eff.Yields))
	for i, t := range eff.Yields {
		out := holds(t)
		t, ok := typ(out.Kind)
		// The interpreter returns a served body's results boxed in slots.
		if !ok || t == ssa.TypeI64 && body == 0 {
			return w.fallback()
		}
		results[i] = operand{value: w.builder.Value(t), fact: out}
	}
	base := n - 1 - passes
	if inst.Opcode() == instr.RESUME {
		w.narrow(base, cont.Params)
	}
	for i, borrowed := range borrows {
		// A borrowed parameter takes a raw i64 boxed, as call does.
		if borrowed && w.stack[base+i].Kind == types.KindI64 {
			w.box(base + i)
		}
	}
	// The body may overwrite any cell, so every entry is owned across it, as
	// call adopts the entries below its arguments.
	w.adopt()
	below := slices.Clone(w.stack[:base])
	forks := make([]fork, 0, len(clauses)+1)
	outs := values(results)
	operands := inst.Operands()
	for _, at := range clauses {
		tag := w.Tags[operands[1+at]]
		stack := slices.Clone(below)
		for _, param := range tag.Type.Params {
			out := holds(param)
			t, _ := typ(out.Kind)
			stack = append(stack, operand{value: w.builder.Value(t), fact: out})
		}
		stack = append(stack, operand{value: w.builder.Value(ssa.TypeRef), fact: fact{Static: Static{Kind: types.KindRef, Type: types.NewContinuationType(Delivered(cont, tag))}, body: handle.body}})
		for _, o := range stack[base:] {
			outs = append(outs, o.value)
		}
		forks = append(forks, fork{succ: at, stack: stack})
	}
	args := slices.Clone(w.stack[base:])
	var selector ssa.Value
	if mask != 0 {
		selector = w.builder.Value(ssa.TypeI32)
		outs = append(outs, selector)
	}
	w.builder.Add(w.block, ssa.Operation{
		Op:      ssa.OpCall,
		Shape:   ssa.Shape{Form: ssa.FormResume, Function: body, Type: uintptr(unsafe.Pointer(cont))},
		Const:   mask,
		Args:    values(args),
		Results: outs,
		State:   w.deopt(),
	})
	for i, borrowed := range borrows {
		if borrowed {
			w.release(args[i])
		}
	}
	w.forks = append(forks, fork{succ: int(inst.Operand(0)), stack: append(below, results...)})
	if mask == 0 {
		return ssa.Terminator{Term: ssa.TermJump}
	}
	return ssa.Terminator{Term: ssa.TermBrTable, Args: []ssa.Value{selector}}
}

// deliveries returns the tags among those of mask that the prompt of inst, a
// RESUME or RESUME_THROW of a continuation, delivers natively, as a mask of
// their bits (Deliverable), and the first clause that takes each, in bit
// order.
func (w *walker) deliveries(inst instr.Instruction, mask uint64) (uint64, []int) {
	operands := inst.Operands()
	var takes uint64
	var at [64]int
	for k, index := range operands[1 : 1+operands[0]] {
		if _, bit, ok := Deliverable(w.Tags, int(index)); ok && takes&(1<<bit) == 0 {
			takes, at[bit] = takes|1<<bit, k
		}
	}
	mask &= takes
	var clauses []int
	for bit := range 64 {
		if mask&(1<<bit) != 0 {
			clauses = append(clauses, at[bit])
		}
	}
	return mask, clauses
}

// suspend translates a SUSPEND of a plain function into an OpCall of
// FormSuspend, every reference on the stack owned: native code hands the
// stack to the native prompt that takes the tag, through the activations
// between, and the frame continues past it with the tag's returns on top
// once a resumption delivers them. It reports false, before any change, for
// a tag native code does not deliver.
func (w *walker) suspend(inst instr.Instruction) bool {
	_, _, deliverable := Deliverable(w.Tags, int(inst.Operand(0)))
	eff, ok := w.Step(inst, w)
	if !deliverable || !ok || !w.Continuations || len(w.activation.function.Captures) > 0 {
		return false
	}
	n := len(w.stack) - eff.Pops
	w.narrow(n, w.Tags[inst.Operand(0)].Type.Params)
	w.adopt()
	state := w.deopt()
	args := values(w.stack[n:])
	w.stack = w.stack[:n]
	results := make([]ssa.Value, len(eff.Yields))
	for i, t := range eff.Yields {
		out := holds(t)
		k, _ := typ(out.Kind)
		results[i] = w.builder.Value(k)
		w.push(results[i], out)
	}
	w.builder.Add(w.block, ssa.Operation{Op: ssa.OpCall, Shape: ssa.Shape{Form: ssa.FormSuspend}, Const: inst.Operand(0), Args: args, Results: results, State: state})
	return true
}

// fallback ends the span at the current instruction with the interpreter
// running it: native code does not express the instruction, and nothing was
// speculated, so the exit refutes nothing. The walker is in the state it had
// before the instruction (see begin), which is the state the exit hands over.
func (w *walker) fallback() ssa.Terminator {
	term := w.exit(w.ip)
	term.Fallback = true
	return term
}

// callee resolves the function a CALL at operand at calls: a constant
// function, or the function of a closure this unit built (fact.closure).
func (w *walker) callee(at int) *types.Function {
	o := w.stack[at]
	ref := o.closure
	if ref == 0 {
		ref = o.Ref
	}
	if ref <= 0 {
		return nil
	}
	target := w.Objects[ref].Function
	if target == nil || target.Typ == nil {
		return nil
	}
	return target
}

// reuses returns the member the RETURN_CALL at the stack's top calls
// with the frame it already has, when there is one: a plain function, not a
// closure and with no captures, so no upvals, with every argument on the stack
// and no slot a store could box wide, since a deopt part-way through the stores
// could not resume in stack code.
func (w *walker) reuses(target *types.Function) (int, bool) {
	callee := w.stack[len(w.stack)-1]
	if w.activation.address == 0 || callee.closure != 0 || callee.Ref == 0 ||
		len(target.Captures) > 0 || len(w.stack) != 1+len(target.Typ.Params) {
		return 0, false
	}
	for _, slot := range w.activation.slots {
		if slot.Kind() == types.KindI64 {
			return 0, false
		}
		if _, ok := typ(slot.Kind()); !ok {
			return 0, false
		}
	}
	w.proof = proof{callee.Ref, target}
	member, ok := w.members.find(callee.Ref)
	return member, ok && w.members[member].function == target
}

// loop lowers a tail call as stack-code frame reuse does: the arguments
// replace the parameters, every other local is zeroed, each store releasing
// the reference it overwrites, and control moves to member's first span.
// The stores share the call's resume state, which no store can use.
func (w *walker) loop(ip, member int) ssa.Terminator {
	w.begin(ip)
	w.jump = w.members[member].first
	top := len(w.stack) - 1
	w.release(w.stack[top])
	w.stack = w.stack[:top]
	for p := len(w.activation.function.Typ.Params) - 1; p >= 0; p-- {
		w.store(ssa.SpaceLocal, p)
	}
	for slot := len(w.activation.function.Typ.Params); slot < len(w.activation.slots); slot++ {
		kind := w.activation.slots[slot].Kind()
		word := uint64(0)
		if kind == types.KindRef {
			word = uint64(types.BoxedNull)
		}
		w.constant(word, fact{Static: Static{Kind: kind}})
		w.store(ssa.SpaceLocal, slot)
	}
	return ssa.Terminator{Term: ssa.TermJump}
}

func (w *walker) release(o operand) {
	if o.Kind != types.KindRef || o.backing != backingStack {
		return
	}
	w.builder.Add(w.block, ssa.Operation{Op: ssa.OpRefRelease, Args: []ssa.Value{o.value}, State: w.deopt()})
}

func (w *walker) store(space ssa.Space, index int) bool {
	if len(w.stack) == 0 {
		return false
	}
	slot, out, ok := w.slot(space, index)
	if !ok {
		return false
	}
	top := len(w.stack) - 1
	w.own(top)
	w.narrowTo(top, out.Kind)
	// A reference slot releases the word it held, whatever kind replaces it.
	if out.Kind == types.KindRef {
		w.detach(out.backing, out.offset)
	}
	if space == ssa.SpaceLocal {
		w.closures[index] = w.stack[top].closure
	}
	w.builder.Add(w.block, ssa.Operation{
		Op:    ssa.OpStore,
		Slot:  slot,
		Shape: ssa.Shape{Elem: out.Kind},
		Args:  []ssa.Value{w.stack[top].value},
		State: w.deopt(),
	})
	w.stack = w.stack[:top]
	return true
}

func (w *walker) slot(space ssa.Space, index int) (ssa.Slot, fact, bool) {
	slot := ssa.Slot{Space: space, Index: index}
	var out fact
	switch space {
	case ssa.SpaceLocal:
		if index >= len(w.activation.slots) {
			return slot, out, false
		}
		out = holds(w.activation.slots[index])
		out.backing, out.offset = backingLocal, index
	case ssa.SpaceUpval:
		if index >= len(w.activation.function.Captures) {
			return slot, out, false
		}
		out = holds(w.activation.function.Captures[index])
		out.backing, out.offset = backingUpval, index
	default:
		if index >= len(w.Globals) {
			return slot, out, false
		}
		out = fact{Static: Static{Kind: w.Globals[index].Kind()}, backing: backingGlobal, offset: index}
	}
	return slot, out, true
}

func (w *walker) detach(from backing, offset int) {
	for i := range w.stack {
		if w.stack[i].backing == from && w.stack[i].offset == offset {
			w.own(i)
		}
	}
}

func (w *walker) constant(word uint64, out fact) bool {
	t, ok := typ(out.Kind)
	if !ok {
		return false
	}
	value := w.builder.Value(t)
	w.builder.Add(w.block, ssa.Operation{Op: ssa.OpConst, Const: word, Results: []ssa.Value{value}})
	w.push(value, out)
	return true
}

func (w *walker) push(value ssa.Value, out fact) {
	w.stack = append(w.stack, operand{value: value, fact: out})
}

// exit ends the span at ip with the interpreter taking over there, a deopt: a
// speculation failed at this site. fallback is the exit where none did.
func (w *walker) exit(ip int) ssa.Terminator {
	w.begin(ip)
	w.adopt()
	return ssa.Terminator{Term: ssa.TermExit, State: w.deopt()}
}

func (w *walker) adopt() {
	for i := range w.stack {
		w.own(i)
	}
}

func (w *walker) own(at int) {
	o := &w.stack[at]
	if o.Kind != types.KindRef || o.backing == backingStack {
		return
	}
	w.retain(o.value)
	o.backing, o.offset = backingStack, 0
	if at < len(w.before) {
		w.before[at] = *o
		w.state = ssa.NoValue
	}
}

// box replaces the scalar at stack slot at by an owned reference to its box,
// which a later exit's state then holds, as own does for a retain.
func (w *walker) box(at int) {
	value := w.builder.Value(ssa.TypeRef)
	w.builder.Add(w.block, ssa.Operation{
		Op:      ssa.OpBox,
		Args:    []ssa.Value{w.stack[at].value},
		State:   w.deopt(),
		Results: []ssa.Value{value},
	})
	w.stack[at] = operand{value: value, fact: fact{Static: Static{Kind: types.KindRef}, backing: backingStack}}
	if at < len(w.before) {
		w.before[at] = w.stack[at]
		w.state = ssa.NoValue
	}
}

// narrow makes the narrow integers among the stack entries from at up what the
// places declared as declared hold for them.
func (w *walker) narrow(at int, declared []types.Type) {
	for i, t := range declared {
		w.narrowTo(at+i, t.Kind())
	}
}

// narrowTo is narrow of the entry at for a place of kind. An exit still hands
// over the entry as it was.
func (w *walker) narrowTo(at int, kind types.Kind) {
	o := &w.stack[at]
	if o.Kind == kind || o.Kind.Repr() != types.KindI32 || kind.Repr() != types.KindI32 {
		return
	}
	value := w.builder.Value(ssa.TypeOf(kind))
	w.builder.Add(w.block, ssa.Operation{Op: ssa.OpIntNarrow, Args: []ssa.Value{o.value}, State: w.deopt(), Results: []ssa.Value{value}})
	*o = operand{value: value, fact: fact{Static: Static{Kind: kind}}}
}

func (w *walker) retain(value ssa.Value) {
	w.builder.Add(w.block, ssa.Operation{Op: ssa.OpRefRetain, Args: []ssa.Value{value}})
}

func (w *walker) begin(ip int) {
	w.ip, w.state = ip, ssa.NoValue
	var source uint32
	if positions := w.activation.function.Positions; len(positions) > 0 {
		source = instr.Find(positions, ip)
	}
	w.builder.At(source)
	w.before = append(w.before[:0], w.stack...)
}

func (w *walker) guard(at int, shape ssa.Shape) {
	if w.stack[at].Kind != types.KindRef || shape.Function == 0 && w.activation.profile.Refuted[w.ip] {
		return
	}
	value := w.builder.Value(ssa.TypeRef)
	w.builder.Add(w.block, ssa.Operation{
		Op:      ssa.OpGuardShape,
		Shape:   shape,
		Args:    []ssa.Value{w.stack[at].value},
		State:   w.deopt(),
		Results: []ssa.Value{value},
	})
	w.stack[at].value = value
}

func (w *walker) deopt() ssa.Value {
	if w.state != ssa.NoValue {
		return w.state
	}
	stack := make([]ssa.Operand, len(w.before))
	for i, o := range w.before {
		stack[i] = ssa.Operand{Value: o.value, Owned: o.Kind == types.KindRef && o.backing == backingStack}
	}
	w.state = w.builder.Value(ssa.TypeState)
	w.builder.Add(w.block, ssa.Operation{
		Op:      ssa.OpState,
		Frames:  []ssa.Frame{{Address: w.activation.address, IP: w.ip, Returns: w.activation.returns(), Stack: stack}},
		Results: []ssa.Value{w.state},
	})
	return w.state
}

// closure is the Shape of a closure over target, the function at ref, as
// CLOSURE_NEW builds it: of target's type, holding its captures.
func closure(ref int, target *types.Function) ssa.Shape {
	return ssa.Shape{Form: ssa.FormClosure, Function: ref, Type: uintptr(unsafe.Pointer(target.Typ)), Captures: len(target.Captures)}
}

func values(stack []operand) []ssa.Value {
	out := make([]ssa.Value, len(stack))
	for i, o := range stack {
		out[i] = o.value
	}
	return out
}

func typ(kind types.Kind) (ssa.Type, bool) {
	t := ssa.TypeOf(kind)
	return t, t != 0
}

// checked is the Shape of the type t a ref.test or ref.cast
// at type index names: a scalar type by its kind, a reference type by the
// representation it admits (see ssa.Shape), and a type native code does not
// recognize by neither.
func checked(t types.Type, index int) ssa.Shape {
	shape := ssa.Shape{Elem: types.KindRef, Index: index}
	switch t := t.(type) {
	case *types.StructType:
		shape.Form, shape.Type = ssa.FormStruct, uintptr(unsafe.Pointer(t))
	case *types.ArrayType:
		shape.Form, shape.Elem, shape.Type = ssa.FormArray, t.ElemKind, uintptr(unsafe.Pointer(t))
	case *types.MapType:
		shape.Form, shape.Key, shape.Elem, shape.Type = ssa.FormMap, t.KeyKind, t.ElemKind, uintptr(unsafe.Pointer(t))
	case *types.FunctionType:
		shape.Form, shape.Type = ssa.FormSignature, uintptr(unsafe.Pointer(t))
	case nil:
	default:
		switch {
		case t == types.TypeAny():
			shape.Form = ssa.FormAny
		case t == types.TypeString():
			shape.Form = ssa.FormString
		case t == types.TypeError():
			shape.Form = ssa.FormError
		default:
			shape.Elem = t.Kind()
		}
	}
	return shape
}
