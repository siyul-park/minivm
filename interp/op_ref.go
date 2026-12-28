package interp

import (
	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

//op:ref.ne
func refNe(i *Interpreter, x, y types.Boxed) bool {
	return !refEq(i, x, y)
}

//op:ref.eq
func refEq(i *Interpreter, x, y types.Boxed) bool {
	// Two I64 cells of one integer are one value: which wide i64 share a cell is
	// not the program's to choose.
	if x == y {
		return true
	}
	if x.Kind() != types.KindRef || y.Kind() != types.KindRef {
		return false
	}
	a, ok := i.heap.At(x.Ref()).(types.I64)
	if !ok {
		return false
	}
	b, ok := i.heap.At(y.Ref()).(types.I64)
	return ok && a == b
}

//op:ref.is_null
func refIsNull(x types.Boxed) bool {
	return x == types.BoxedNull
}

//op:ref.null
func stackRefNull(c *stackCompiler) func(*Interpreter) {
	c.ip += 1
	return func(i *Interpreter) {
		if i.sp == len(i.stack) {
			panic(ErrStackOverflow)
		}
		i.stack[i.sp] = types.BoxedNull
		i.sp++
		i.fr.ip += 1
	}
}

//op:ref.cast
func stackRefCast(c *stackCompiler) func(*Interpreter) {
	idx := instr.ParseU16(c.code, c.ip+1)
	c.ip += 3
	if idx >= len(c.types) {
		return trapSegfault
	}
	typ := c.types[idx]
	return func(i *Interpreter) {
		if i.sp == 0 {
			panic(ErrStackUnderflow)
		}
		val := i.stack[i.sp-1]
		if out := i.cast(typ, val); out != val {
			i.stack[i.sp-1] = out
			i.heap.Dec(val.Ref())
		}
		i.fr.ip += 3
	}
}

//op:closure.new
func stackClosureNew(c *stackCompiler) func(*Interpreter) {
	c.ip++
	return func(i *Interpreter) {
		if i.sp == 0 {
			panic(ErrStackUnderflow)
		}
		addr := i.stack[i.sp-1].Ref()
		fn, ok := i.heap.At(addr).(*types.Function)
		if !ok {
			panic(ErrTypeMismatch)
		}
		captures := len(fn.Captures)
		if i.sp < captures+1 {
			panic(ErrStackUnderflow)
		}
		base := i.sp - captures - 1
		closure := types.NewClosure(&i.heap, fn.Typ, types.Ref(addr), i.stack[base:base+captures]...)
		ref := i.heap.Add(closure)
		i.yield(i.sp-base, ref)
		i.fr.ip++
	}
}

// testCallout and castCallout are what native code calls for ref.test and
// ref.cast of the type index at code[1]. They leave the operand's count alone.
func testCallout(i *Interpreter, code []byte, args [3]types.Boxed) types.Boxed {
	return types.BoxI1(refTest(i, i.types[index(code)], args[0]))
}

// refTest reports whether v casts to typ. A word that is no reference casts to
// its own scalar type and to any. ref.cast inlines the same rule: a call costs
// it 5% on any-add.
//
//op:ref.test
func refTest(i *Interpreter, typ types.Type, v types.Boxed) bool {
	if v.IsRef() {
		return typ.Cast(i.heap.At(v.Ref()).Type())
	}
	return typ.Kind() == v.Kind() || typ == types.TypeAny()
}

func castCallout(i *Interpreter, code []byte, args [3]types.Boxed) types.Boxed {
	return i.cast(i.types[index(code)], args[0])
}

// cast is val as a value of typ, and traps when it is not one. A scalar type
// unboxes the cell of a reference; the word's count stays with the caller.
func (i *Interpreter) cast(typ types.Type, val types.Boxed) types.Boxed {
	switch kind := val.Kind(); kind {
	case types.KindRef:
		ref := i.heap.At(val.Ref())
		if !typ.Cast(ref.Type()) {
			panic(ErrTypeMismatch)
		}
		if typ.Kind() != types.KindRef {
			if wide, ok := ref.(types.I64); !ok || types.IsBoxable(int64(wide)) {
				return i.box(ref)
			}
		}
	default:
		if typ.Kind() != kind && typ != types.TypeAny() {
			panic(ErrTypeMismatch)
		}
	}
	return val
}

// regCast checks a reference in place, or unboxes the scalar it holds; what it
// cannot take, stack code raises or keeps as it is.
//
//op:ref.cast
func regCast(n *node, i *Interpreter) *node {
	// A cast to a type of another kind than the plan's is stack code's.
	if n.x.kind != n.kind && n.x.typ != types.TypeAny() {
		return i.depart(n)
	}
	r := i.regs
	w := r.get(n.a)
	if w.IsRef() {
		if w == types.BoxedNull || !n.x.typ.Cast(i.heap.At(w.Ref()).Type()) {
			return i.depart(n)
		}
		if n.kind == types.KindRef {
			return n.next
		}
	}
	v, ok := i.raw(w, n.kind)
	if !ok {
		return i.depart(n)
	}
	r.set(n.dst, v)
	return n.next
}
