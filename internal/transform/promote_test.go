package transform_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/types"
)

// passing is how the call of anyJoinFunction takes its two arguments: lent to
// borrowed parameters, which the caller never retains; retained for borrowed
// parameters and released after the call; or retained for parameters the callee
// adopts. forked lends them and has the slow path pass its result to the join
// on the first of two edges only, the second releasing it and skipping the
// store.
type passing int

// form is how anyLoopFunction shapes its typed fast path: bare keeps it
// plain, misused adds a use of acc's load promotion cannot alias away, returned
// returns it, and mixed stores acc a second scalar of another type.
type form int

// joinIP is the offset of the store that joins anyJoinFunction's two paths.
const joinIP = 51

const (
	lent passing = iota
	retained
	adopted
	forked
)

const (
	bare form = iota
	misused
	returned
	mixed
)

func slotFunction() *ssa.Function {
	b := ssa.New("f")
	entry, header, body, exit := b.Block(), b.Block(), b.Block(), b.Block()

	zero := b.Value(ssa.TypeI32)
	b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 0, Results: []ssa.Value{zero}})
	state := b.Value(ssa.TypeState)
	b.Add(entry, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1, IP: 1}}, Results: []ssa.Value{state}})
	b.Add(entry, ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Index: 0}, Args: []ssa.Value{zero}, State: state})
	b.Term(entry, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: header}}})

	held := b.Value(ssa.TypeI32)
	b.Add(header, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Index: 0}, Results: []ssa.Value{held}})
	bound := b.Value(ssa.TypeI32)
	b.Add(header, ssa.Operation{Op: ssa.OpConst, Const: 10, Results: []ssa.Value{bound}})
	cond := b.Value(ssa.TypeI1)
	b.Add(header, ssa.Operation{Op: ssa.OpIntCmp, Cond: ssa.CondSLT, Args: []ssa.Value{held, bound}, State: deoptState(b, entry), Results: []ssa.Value{cond}})
	b.Term(header, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{cond}, Edges: []ssa.Edge{{Block: body}, {Block: exit}}})

	counter := b.Value(ssa.TypeI32)
	b.Add(body, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Index: 0}, Results: []ssa.Value{counter}})
	one := b.Value(ssa.TypeI32)
	b.Add(body, ssa.Operation{Op: ssa.OpConst, Const: 1, Results: []ssa.Value{one}})
	next := b.Value(ssa.TypeI32)
	b.Add(body, ssa.Operation{Op: ssa.OpIntAdd, Args: []ssa.Value{counter, one}, State: deoptState(b, entry), Results: []ssa.Value{next}})
	advanced := b.Value(ssa.TypeState)
	b.Add(body, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1, IP: 9}}, Results: []ssa.Value{advanced}})
	b.Add(body, ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Index: 0}, Args: []ssa.Value{next}, State: advanced})
	b.Term(body, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: header}}})

	b.Term(exit, ssa.Terminator{Term: ssa.TermReturn})
	return b.Build()
}

// i64SlotFunction mirrors slotFunction's shape (an entry that stores once, a
// header that loads/checks/branches, a body that loads/updates/stores) but
// with an i64 local: FNV-shaped, one read and one rewrite of the same
// accumulator per iteration, each load guarded exactly as translate's own
// frontend produces it, ahead of promotion.
func i64SlotFunction() *ssa.Function {
	b := ssa.New("f")
	entry, header, body, exit := b.Block(), b.Block(), b.Block(), b.Block()
	b.Entry(ssa.Frame{Address: 1, IP: 0, Returns: 1})

	basis := b.Value(ssa.TypeI64)
	b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: uint64(1234), Results: []ssa.Value{basis}})
	state := b.Value(ssa.TypeState)
	b.Add(entry, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1, IP: 1}}, Results: []ssa.Value{state}})
	b.Add(entry, ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Index: 0}, Args: []ssa.Value{basis}, State: state})
	b.Term(entry, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: header}}})

	held := b.Value(ssa.TypeI64)
	b.Add(header, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Index: 0}, Results: []ssa.Value{held}})
	guarded := b.Value(ssa.TypeI64)
	b.Add(header, ssa.Operation{Op: ssa.OpGuardKind, Args: []ssa.Value{held}, State: deoptState(b, entry), Results: []ssa.Value{guarded}})
	bound := b.Value(ssa.TypeI64)
	b.Add(header, ssa.Operation{Op: ssa.OpConst, Const: uint64(10), Results: []ssa.Value{bound}})
	cond := b.Value(ssa.TypeI1)
	b.Add(header, ssa.Operation{Op: ssa.OpIntCmp, Cond: ssa.CondSLT, Args: []ssa.Value{guarded, bound}, State: deoptState(b, entry), Results: []ssa.Value{cond}})
	b.Term(header, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{cond}, Edges: []ssa.Edge{{Block: body}, {Block: exit}}})

	counter := b.Value(ssa.TypeI64)
	b.Add(body, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Index: 0}, Results: []ssa.Value{counter}})
	guardedCounter := b.Value(ssa.TypeI64)
	b.Add(body, ssa.Operation{Op: ssa.OpGuardKind, Args: []ssa.Value{counter}, State: deoptState(b, entry), Results: []ssa.Value{guardedCounter}})
	one := b.Value(ssa.TypeI64)
	b.Add(body, ssa.Operation{Op: ssa.OpConst, Const: uint64(1), Results: []ssa.Value{one}})
	next := b.Value(ssa.TypeI64)
	b.Add(body, ssa.Operation{Op: ssa.OpIntXor, Args: []ssa.Value{guardedCounter, one}, State: deoptState(b, entry), Results: []ssa.Value{next}})
	advanced := b.Value(ssa.TypeState)
	b.Add(body, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1, IP: 9}}, Results: []ssa.Value{advanced}})
	b.Add(body, ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Index: 0}, Args: []ssa.Value{next}, State: advanced})
	b.Term(body, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: header}}})

	b.Term(exit, ssa.Terminator{Term: ssa.TermReturn})
	return b.Build()
}

// anyLoopFunction is the typed fast path over any locals (#399): acc, local 0,
// is stored a scalar of kind by the entry and every iteration; x, local 1, is
// an any parameter only cast; local 2 counts. The fast path tests both
// operands, casts them, combines them, and stores the result into acc.
func anyLoopFunction(kind ssa.Type, variant form) *ssa.Function {
	b := ssa.New("f")
	entry, header, body, fast, slow, exit := b.Block(), b.Block(), b.Block(), b.Block(), b.Block(), b.Block()
	b.Entry(ssa.Frame{Address: 1, IP: 0, Returns: 1})
	shape := ssa.Shape{Elem: kind.Kind(), Index: 1}
	acc, x, count := ssa.Slot{Index: 0}, ssa.Slot{Index: 1}, ssa.Slot{Index: 2}

	init, zero := b.Value(kind), b.Value(ssa.TypeI32)
	b.Add(entry, ssa.Operation{Op: ssa.OpConst, Results: []ssa.Value{init}})
	addStore(b, entry, acc, init)
	if variant == mixed {
		other := ssa.TypeI32
		if kind == ssa.TypeI32 {
			other = ssa.TypeI64
		}
		second := b.Value(other)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Results: []ssa.Value{second}})
		addStore(b, entry, acc, second)
	}
	b.Add(entry, ssa.Operation{Op: ssa.OpConst, Results: []ssa.Value{zero}})
	addStore(b, entry, count, zero)
	b.Term(entry, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: header}}})

	n, limit, more := b.Value(ssa.TypeI32), b.Value(ssa.TypeI32), b.Value(ssa.TypeI1)
	b.Add(header, ssa.Operation{Op: ssa.OpLoad, Slot: count, Results: []ssa.Value{n}})
	b.Add(header, ssa.Operation{Op: ssa.OpConst, Const: 10, Results: []ssa.Value{limit}})
	b.Add(header, ssa.Operation{Op: ssa.OpIntCmp, Cond: ssa.CondSLT, Args: []ssa.Value{n, limit}, State: deoptState(b, entry), Results: []ssa.Value{more}})
	b.Term(header, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{more}, Edges: []ssa.Edge{{Block: body}, {Block: exit}}})

	a1, x1, ta, tx, both := b.Value(ssa.TypeRef), b.Value(ssa.TypeRef), b.Value(ssa.TypeI1), b.Value(ssa.TypeI1), b.Value(ssa.TypeI1)
	b.Add(body, ssa.Operation{Op: ssa.OpLoad, Slot: acc, Results: []ssa.Value{a1}})
	b.Add(body, ssa.Operation{Op: ssa.OpLoad, Slot: x, Results: []ssa.Value{x1}})
	b.Add(body, ssa.Operation{Op: ssa.OpRefTest, Shape: shape, Args: []ssa.Value{a1}, State: deoptState(b, entry), Results: []ssa.Value{ta}})
	b.Add(body, ssa.Operation{Op: ssa.OpRefTest, Shape: shape, Args: []ssa.Value{x1}, State: deoptState(b, entry), Results: []ssa.Value{tx}})
	b.Add(body, ssa.Operation{Op: ssa.OpIntAnd, Args: []ssa.Value{ta, tx}, State: deoptState(b, entry), Results: []ssa.Value{both}})
	b.Term(body, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{both}, Edges: []ssa.Edge{{Block: fast}, {Block: slow}}})

	b.Term(slow, ssa.Terminator{Term: ssa.TermExit, State: deoptState(b, entry)})

	a2, x2, ca, cx, next := b.Value(ssa.TypeRef), b.Value(ssa.TypeRef), b.Value(kind), b.Value(kind), b.Value(kind)
	b.Add(fast, ssa.Operation{Op: ssa.OpLoad, Slot: acc, Results: []ssa.Value{a2}})
	b.Add(fast, ssa.Operation{Op: ssa.OpLoad, Slot: x, Results: []ssa.Value{x2}})
	if variant == misused {
		null := b.Value(ssa.TypeI1)
		b.Add(fast, ssa.Operation{Op: ssa.OpRefIsNull, Args: []ssa.Value{a2}, State: deoptState(b, entry), Results: []ssa.Value{null}})
	}
	// The word is retained for a deopt state to own and stored to a global.
	b.Add(fast, ssa.Operation{Op: ssa.OpRefRetain, Args: []ssa.Value{a2}})
	owned := b.Value(ssa.TypeState)
	b.Add(fast, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1, IP: 3, Stack: []ssa.Operand{{Value: a2, Owned: true}}}}, Results: []ssa.Value{owned}})
	b.Add(fast, ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Space: ssa.SpaceGlobal, Index: 0}, Args: []ssa.Value{a2}, State: owned})
	b.Add(fast, ssa.Operation{Op: ssa.OpRefCast, Shape: shape, Args: []ssa.Value{a2}, State: deoptState(b, entry), Results: []ssa.Value{ca}})
	b.Add(fast, ssa.Operation{Op: ssa.OpRefCast, Shape: shape, Args: []ssa.Value{x2}, State: deoptState(b, entry), Results: []ssa.Value{cx}})
	combine := ssa.OpIntXor
	if kind == ssa.TypeF32 || kind == ssa.TypeF64 {
		combine = ssa.OpFloatAdd
	}
	b.Add(fast, ssa.Operation{Op: combine, Args: []ssa.Value{ca, cx}, State: deoptState(b, entry), Results: []ssa.Value{next}})
	addStore(b, fast, acc, next)
	one, bumped := b.Value(ssa.TypeI32), b.Value(ssa.TypeI32)
	b.Add(fast, ssa.Operation{Op: ssa.OpConst, Const: 1, Results: []ssa.Value{one}})
	b.Add(fast, ssa.Operation{Op: ssa.OpIntAdd, Args: []ssa.Value{n, one}, State: deoptState(b, entry), Results: []ssa.Value{bumped}})
	addStore(b, fast, count, bumped)
	b.Term(fast, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: header}}})

	a3 := b.Value(ssa.TypeRef)
	b.Add(exit, ssa.Operation{Op: ssa.OpLoad, Slot: acc, Results: []ssa.Value{a3}})
	b.Add(exit, ssa.Operation{Op: ssa.OpRefRetain, Args: []ssa.Value{a3}})
	if variant == returned {
		b.Term(exit, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{a3}})
	} else {
		b.Add(exit, ssa.Operation{Op: ssa.OpRefRelease, Args: []ssa.Value{a3}, State: deoptState(b, entry)})
		b.Term(exit, ssa.Terminator{Term: ssa.TermReturn})
	}
	return b.Build()
}

// anyJoinFunction is the loop of #399: acc, local 0, and x, local 1, are any
// parameters, and local 2 counts. The typed fast path boxes the combination of
// both when both are of kind; the slow path calls a function with both, lent
// to its borrowed parameters, that returns an any. A join stores whichever
// result into acc, and how the call takes its arguments is how.
func anyJoinFunction(kind ssa.Type, how passing) *ssa.Function {
	b := ssa.New("f")
	entry, header, body, fast, slow, join, exit := b.Block(), b.Block(), b.Block(), b.Block(), b.Block(), b.Block(), b.Block()
	b.Entry(ssa.Frame{Address: 1, IP: 0, Returns: 1})
	shape := ssa.Shape{Elem: kind.Kind(), Index: 1}
	acc, x, count := ssa.Slot{Index: 0}, ssa.Slot{Index: 1}, ssa.Slot{Index: 2}

	zero := b.Value(ssa.TypeI32)
	b.Add(entry, ssa.Operation{Op: ssa.OpConst, Results: []ssa.Value{zero}})
	addStore(b, entry, count, zero)
	b.Term(entry, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: header}}})

	n, limit, more := b.Value(ssa.TypeI32), b.Value(ssa.TypeI32), b.Value(ssa.TypeI1)
	b.Add(header, ssa.Operation{Op: ssa.OpLoad, Slot: count, Results: []ssa.Value{n}})
	b.Add(header, ssa.Operation{Op: ssa.OpConst, Const: 10, Results: []ssa.Value{limit}})
	b.Add(header, ssa.Operation{Op: ssa.OpIntCmp, Cond: ssa.CondSLT, Args: []ssa.Value{n, limit}, State: deoptState(b, entry), Results: []ssa.Value{more}})
	b.Term(header, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{more}, Edges: []ssa.Edge{{Block: body}, {Block: exit}}})

	a1, x1, ta, tx, both := b.Value(ssa.TypeRef), b.Value(ssa.TypeRef), b.Value(ssa.TypeI1), b.Value(ssa.TypeI1), b.Value(ssa.TypeI1)
	b.Add(body, ssa.Operation{Op: ssa.OpLoad, Slot: acc, Results: []ssa.Value{a1}})
	b.Add(body, ssa.Operation{Op: ssa.OpLoad, Slot: x, Results: []ssa.Value{x1}})
	b.Add(body, ssa.Operation{Op: ssa.OpRefTest, Shape: shape, Args: []ssa.Value{a1}, State: deoptState(b, entry), Results: []ssa.Value{ta}})
	b.Add(body, ssa.Operation{Op: ssa.OpRefTest, Shape: shape, Args: []ssa.Value{x1}, State: deoptState(b, entry), Results: []ssa.Value{tx}})
	b.Add(body, ssa.Operation{Op: ssa.OpIntAnd, Args: []ssa.Value{ta, tx}, State: deoptState(b, entry), Results: []ssa.Value{both}})
	// The slow path is also taken on the fifth iteration, which no kind decides.
	five, odd, take := b.Value(ssa.TypeI32), b.Value(ssa.TypeI1), b.Value(ssa.TypeI1)
	b.Add(body, ssa.Operation{Op: ssa.OpConst, Const: 5, Results: []ssa.Value{five}})
	b.Add(body, ssa.Operation{Op: ssa.OpIntCmp, Cond: ssa.CondNE, Args: []ssa.Value{n, five}, State: deoptState(b, entry), Results: []ssa.Value{odd}})
	b.Add(body, ssa.Operation{Op: ssa.OpIntAnd, Args: []ssa.Value{both, odd}, State: deoptState(b, entry), Results: []ssa.Value{take}})
	b.Term(body, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{take}, Edges: []ssa.Edge{{Block: fast}, {Block: slow}}})

	a2, x2, ca, cx, next, boxed := b.Value(ssa.TypeRef), b.Value(ssa.TypeRef), b.Value(kind), b.Value(kind), b.Value(kind), b.Value(ssa.TypeRef)
	b.Add(fast, ssa.Operation{Op: ssa.OpLoad, Slot: acc, Results: []ssa.Value{a2}})
	b.Add(fast, ssa.Operation{Op: ssa.OpLoad, Slot: x, Results: []ssa.Value{x2}})
	b.Add(fast, ssa.Operation{Op: ssa.OpRefCast, Shape: shape, Args: []ssa.Value{a2}, State: deoptState(b, entry), Results: []ssa.Value{ca}})
	b.Add(fast, ssa.Operation{Op: ssa.OpRefCast, Shape: shape, Args: []ssa.Value{x2}, State: deoptState(b, entry), Results: []ssa.Value{cx}})
	combine := ssa.OpIntXor
	if kind == ssa.TypeF32 || kind == ssa.TypeF64 {
		combine = ssa.OpFloatAdd
	}
	b.Add(fast, ssa.Operation{Op: combine, Args: []ssa.Value{ca, cx}, State: deoptState(b, entry), Results: []ssa.Value{next}})
	b.Add(fast, ssa.Operation{Op: ssa.OpBox, Args: []ssa.Value{next}, State: deoptState(b, entry), Results: []ssa.Value{boxed}})
	b.Term(fast, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: join, Args: []ssa.Value{boxed}}}})

	a3, x3, callee, result, calling := b.Value(ssa.TypeRef), b.Value(ssa.TypeRef), b.Value(ssa.TypeRef), b.Value(ssa.TypeRef), b.Value(ssa.TypeState)
	b.Add(slow, ssa.Operation{Op: ssa.OpLoad, Slot: acc, Results: []ssa.Value{a3}})
	b.Add(slow, ssa.Operation{Op: ssa.OpLoad, Slot: x, Results: []ssa.Value{x3}})
	b.Add(slow, ssa.Operation{Op: ssa.OpConst, Const: 2, Results: []ssa.Value{callee}})
	owned := how == retained || how == adopted
	if owned {
		b.Add(slow, ssa.Operation{Op: ssa.OpRefRetain, Args: []ssa.Value{a3}})
		b.Add(slow, ssa.Operation{Op: ssa.OpRefRetain, Args: []ssa.Value{x3}})
	}
	b.Add(slow, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1, IP: 36, Stack: []ssa.Operand{{Value: a3, Owned: owned}, {Value: x3, Owned: owned}, {Value: callee}}}}, Results: []ssa.Value{calling}})
	b.Add(slow, ssa.Operation{Op: ssa.OpCall, Args: []ssa.Value{a3, x3, callee}, State: calling, Results: []ssa.Value{result}})
	if how == retained {
		b.Add(slow, ssa.Operation{Op: ssa.OpRefRelease, Args: []ssa.Value{a3}, State: calling})
		b.Add(slow, ssa.Operation{Op: ssa.OpRefRelease, Args: []ssa.Value{x3}, State: calling})
	}
	if how == forked {
		drop := b.Block()
		b.Add(drop, ssa.Operation{Op: ssa.OpRefRelease, Args: []ssa.Value{result}, State: deoptState(b, drop)})
		b.Term(drop, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: header}}})
		b.Term(slow, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{odd}, Edges: []ssa.Edge{{Block: join, Args: []ssa.Value{result}}, {Block: drop}}})
	} else {
		b.Term(slow, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: join, Args: []ssa.Value{result}}}})
	}

	stored, joined := b.Param(join, ssa.TypeRef), b.Value(ssa.TypeState)
	b.Add(join, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1, IP: joinIP, Stack: []ssa.Operand{{Value: stored, Owned: true}}}}, Results: []ssa.Value{joined}})
	b.Add(join, ssa.Operation{Op: ssa.OpStore, Slot: acc, Args: []ssa.Value{stored}, State: joined})
	n2, one, bumped := b.Value(ssa.TypeI32), b.Value(ssa.TypeI32), b.Value(ssa.TypeI32)
	b.Add(join, ssa.Operation{Op: ssa.OpLoad, Slot: count, Results: []ssa.Value{n2}})
	b.Add(join, ssa.Operation{Op: ssa.OpConst, Const: 1, Results: []ssa.Value{one}})
	b.Add(join, ssa.Operation{Op: ssa.OpIntAdd, Args: []ssa.Value{n2, one}, State: deoptState(b, entry), Results: []ssa.Value{bumped}})
	addStore(b, join, count, bumped)
	b.Term(join, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: header}}})

	a4 := b.Value(ssa.TypeRef)
	b.Add(exit, ssa.Operation{Op: ssa.OpLoad, Slot: acc, Results: []ssa.Value{a4}})
	b.Add(exit, ssa.Operation{Op: ssa.OpRefRetain, Args: []ssa.Value{a4}})
	b.Term(exit, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{a4}})
	return b.Build()
}

func addStore(b *ssa.Builder, block int, slot ssa.Slot, held ssa.Value) {
	state := b.Value(ssa.TypeState)
	b.Add(block, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1, IP: 1}}, Results: []ssa.Value{state}})
	b.Add(block, ssa.Operation{Op: ssa.OpStore, Slot: slot, Args: []ssa.Value{held}, State: state})
}

func findBlock(function *ssa.Function, predicate func(ssa.Block) bool) (int, ssa.Block) {
	for id := range function.Len() {
		if blk := function.Block(id); predicate(blk) {
			return id, blk
		}
	}
	return -1, ssa.Block{}
}

func deoptStateOf(block ssa.Block) (ssa.Operation, bool) {
	for _, op := range block.Operations {
		if op.Op == ssa.OpState {
			return op, true
		}
	}
	return ssa.Operation{}, false
}

func countOperations(function *ssa.Function, want ssa.Op) int {
	n := 0
	for id := range function.Len() {
		for _, op := range function.Block(id).Operations {
			if op.Op == want {
				n++
			}
		}
	}
	return n
}

func TestNewPromotePass(t *testing.T) {
	t.Run("returns a pass over ssa.Function", func(t *testing.T) {
		var p pass.Pass[*ssa.Function] = transform.NewPromotePass()
		require.NotNil(t, p)
	})
}

func TestPromotePass_Run(t *testing.T) {
	t.Run("keeps an unpromoted ref local beside a promoted i32 local", func(t *testing.T) {
		fn, _ := loopFunction(t)
		out, _, err := transform.Translate(transform.Module{}, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))

		_, err = transform.NewPromotePass().Run(pass.NewManager(), out)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		formatted := ssa.Format(out)
		require.Contains(t, formatted, "load local[0]")
		require.Contains(t, formatted, "load local[1]")
	})

	t.Run("carries a loop-carried counter on the back edge as a block parameter", func(t *testing.T) {
		fn := slotFunction()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		preserved, err := transform.NewPromotePass().Run(pass.NewManager(), fn)
		require.NoError(t, err)
		require.NotEqual(t, pass.All, preserved)
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		require.Zero(t, countOperations(fn, ssa.OpLoad))
		require.Zero(t, countOperations(fn, ssa.OpStore))

		header, _ := findBlock(fn, func(blk ssa.Block) bool { return len(blk.Params) == 1 })
		require.NotEqual(t, -1, header)
		counter := fn.Block(header).Params[0]
		require.Equal(t, ssa.TypeI32, fn.Type(counter))

		body, advanced := findBlock(fn, func(blk ssa.Block) bool { return hasOp(blk.Operations, ssa.OpIntAdd) })
		require.NotEqual(t, -1, body)
		var next ssa.Value
		for _, op := range advanced.Operations {
			if op.Op == ssa.OpIntAdd {
				next = op.Results[0]
				require.Equal(t, []ssa.Value{counter, op.Args[1]}, op.Args)
			}
		}
		require.Equal(t, []ssa.Edge{{Block: header, Args: []ssa.Value{next}}}, advanced.Terminator.Edges)
	})

	t.Run("state a deopt with the value the promoted slot held there, omitting the entry value its slot still holds", func(t *testing.T) {
		fn := slotFunction()
		_, err := transform.NewPromotePass().Run(pass.NewManager(), fn)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		header, _ := findBlock(fn, func(blk ssa.Block) bool { return len(blk.Params) == 1 })
		counter := fn.Block(header).Params[0]

		_, body := findBlock(fn, func(blk ssa.Block) bool { return hasOp(blk.Operations, ssa.OpIntAdd) })
		state, ok := deoptStateOf(body)
		require.True(t, ok)
		require.Equal(t, []ssa.Frame{{Address: 1, IP: 9, Locals: []ssa.Local{{Index: 0, Value: counter}}}}, state.Frames)

		entry := fn.Block(0)
		state, ok = deoptStateOf(entry)
		require.True(t, ok)
		require.Equal(t, []ssa.Frame{{Address: 1, IP: 1}}, state.Frames)
		require.Zero(t, countOperations(fn, ssa.OpLoad))
	})

	t.Run("loads and guards the entry value of an i64 local a load reads before any store, once, and omits it from states", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		b.Entry(ssa.Frame{Address: 1, IP: 0, Returns: 1})
		held, guarded := b.Value(ssa.TypeI64), b.Value(ssa.TypeI64)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Index: 0}, Results: []ssa.Value{held}})
		b.Add(entry, ssa.Operation{Op: ssa.OpGuardKind, Args: []ssa.Value{held}, State: deoptState(b, entry), Results: []ssa.Value{guarded}})
		one, next := b.Value(ssa.TypeI64), b.Value(ssa.TypeI64)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 1, Results: []ssa.Value{one}})
		b.Add(entry, ssa.Operation{Op: ssa.OpIntAdd, Args: []ssa.Value{guarded, one}, State: deoptState(b, entry), Results: []ssa.Value{next}})
		addStore(b, entry, ssa.Slot{Index: 0}, next)
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		_, err := transform.NewPromotePass().Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))
		require.Equal(t, 1, countOperations(fn, ssa.OpLoad))
		require.Equal(t, 1, countOperations(fn, ssa.OpGuardKind))
		var entered ssa.Value
		for _, op := range fn.Block(0).Operations {
			if op.Op == ssa.OpGuardKind {
				entered = op.Results[0]
			}
		}
		for id := range fn.Len() {
			for _, op := range fn.Block(id).Operations {
				if op.Op != ssa.OpState {
					continue
				}
				for _, frame := range op.Frames {
					require.NotContains(t, frame.Locals, ssa.Local{Index: 0, Value: entered})
				}
			}
		}
	})

	t.Run("aliases every guard.kind of a promoted i64 local away and keeps no entry guard its stores make dead", func(t *testing.T) {
		fn := i64SlotFunction()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		_, err := transform.NewPromotePass().Run(pass.NewManager(), fn)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		require.Zero(t, countOperations(fn, ssa.OpGuardKind))
		require.Zero(t, countOperations(fn, ssa.OpLoad))
		require.Zero(t, countOperations(fn, ssa.OpStore))
		require.Equal(t, `func f
blk0: ()
	v1:i64 = const 1234
	v2:state = state {addr=1 base=0 ip=1 returns=0 stack=[]}
	v3:state = state {addr=1 base=0 ip=0 returns=0 stack=[] locals=[0=v1]}
	v4:state = state {addr=1 base=0 ip=0 returns=0 stack=[] locals=[0=v1]}
	v5:state = state {addr=1 base=0 ip=0 returns=0 stack=[] locals=[0=v1]}
	v6:state = state {addr=1 base=0 ip=0 returns=0 stack=[] locals=[0=v1]}
	jump blk1(v1)
blk1: (v7:i64) <-- (blk0, blk2)
	v8:i64 = const 10
	v9:i1 = int.cmp slt v7, v8 state v4
	brif v9, blk2(), blk3()
blk2: () <-- (blk1)
	v10:i64 = const 1
	v11:i64 = int.xor v7, v10 state v6
	v12:state = state {addr=1 base=0 ip=9 returns=0 stack=[] locals=[0=v7]}
	jump blk1(v11)
blk3: () <-- (blk1)
	return
`, ssa.Format(fn))
	})

	t.Run("promotes an i32-only local with no entry load, guard, or state", func(t *testing.T) {
		fn := slotFunction()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		_, err := transform.NewPromotePass().Run(pass.NewManager(), fn)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		require.Zero(t, countOperations(fn, ssa.OpGuardKind))
		require.Zero(t, countOperations(fn, ssa.OpLoad))
	})

	t.Run("leaves a slot alone when nothing stores it", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		held := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Index: 0}, Results: []ssa.Value{held}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{held}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))
		before := ssa.Format(fn)

		preserved, err := transform.NewPromotePass().Run(pass.NewManager(), fn)
		require.NoError(t, err)
		require.Equal(t, pass.All, preserved)
		require.Equal(t, before, ssa.Format(fn))
	})

	t.Run("leaves a slot alone when its accesses disagree on a type", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		stored := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 1, Results: []ssa.Value{stored}})
		addStore(b, entry, ssa.Slot{Index: 0}, stored)
		held := b.Value(ssa.TypeF64)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Index: 0}, Results: []ssa.Value{held}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{held}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))
		before := ssa.Format(fn)

		preserved, err := transform.NewPromotePass().Run(pass.NewManager(), fn)
		require.NoError(t, err)
		require.Equal(t, pass.All, preserved)
		require.Equal(t, before, ssa.Format(fn))
	})

	t.Run("leaves a slot alone when it holds a reference", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		stored := b.Value(ssa.TypeRef)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: uint64(types.BoxedNull), Results: []ssa.Value{stored}})
		addStore(b, entry, ssa.Slot{Index: 0}, stored)
		held := b.Value(ssa.TypeRef)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Index: 0}, Results: []ssa.Value{held}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{held}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))
		before := ssa.Format(fn)

		preserved, err := transform.NewPromotePass().Run(pass.NewManager(), fn)
		require.NoError(t, err)
		require.Equal(t, pass.All, preserved)
		require.Equal(t, before, ssa.Format(fn))
	})

	t.Run("leaves a slot alone when it belongs to an inlined frame", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		stored := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 1, Results: []ssa.Value{stored}})
		addStore(b, entry, ssa.Slot{Index: 0, Base: 4}, stored)
		held := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Index: 0, Base: 4}, Results: []ssa.Value{held}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{held}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))
		before := ssa.Format(fn)

		preserved, err := transform.NewPromotePass().Run(pass.NewManager(), fn)
		require.NoError(t, err)
		require.Equal(t, pass.All, preserved)
		require.Equal(t, before, ssa.Format(fn))
	})

	t.Run("leaves a slot alone when it is not a local", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		stored := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 1, Results: []ssa.Value{stored}})
		addStore(b, entry, ssa.Slot{Space: ssa.SpaceGlobal}, stored)
		held := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Space: ssa.SpaceGlobal}, Results: []ssa.Value{held}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{held}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))
		before := ssa.Format(fn)

		preserved, err := transform.NewPromotePass().Run(pass.NewManager(), fn)
		require.NoError(t, err)
		require.Equal(t, pass.All, preserved)
		require.Equal(t, before, ssa.Format(fn))
	})

	t.Run("declines a function that hands a local opcode to the interpreter", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		stored := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 1, Results: []ssa.Value{stored}})
		addStore(b, entry, ssa.Slot{Index: 0}, stored)
		state := b.Value(ssa.TypeState)
		b.Add(entry, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1, IP: 3}}, Results: []ssa.Value{state}})
		b.Add(entry, ssa.Operation{Op: ssa.OpExec, Code: instr.LOCAL_GET, State: state})
		held := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Index: 0}, Results: []ssa.Value{held}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{held}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))
		before := ssa.Format(fn)

		preserved, err := transform.NewPromotePass().Run(pass.NewManager(), fn)
		require.NoError(t, err)
		require.Equal(t, pass.All, preserved)
		require.Equal(t, before, ssa.Format(fn))
	})

	t.Run("promotes an any local and an any parameter of every scalar kind out of the typed fast path", func(t *testing.T) {
		for _, kind := range []ssa.Type{ssa.TypeI1, ssa.TypeI8, ssa.TypeI32, ssa.TypeI64, ssa.TypeF32, ssa.TypeF64} {
			fn := anyLoopFunction(kind, bare)
			require.NoError(t, ssa.Verify(pass.NewManager(), fn), kind.String())

			preserved, err := transform.NewSpeculativePromotePass(transform.Profiles{nil, {}}, nil).Run(pass.NewManager(), fn)
			require.NoError(t, err, kind.String())
			require.NotEqual(t, pass.All, preserved, kind.String())
			_, err = transform.NewFoldPass().Run(pass.NewManager(), fn)
			require.NoError(t, err, kind.String())
			require.NoError(t, ssa.Verify(pass.NewManager(), fn), kind.String())

			entry := fn.Block(0)
			var held, guarded ssa.Operation
			for _, op := range entry.Operations {
				switch op.Op {
				case ssa.OpLoad:
					held = op
				case ssa.OpGuardKind:
					guarded = op
				}
			}
			require.Equal(t, ssa.Slot{Index: 1}, held.Slot, kind.String())
			require.Equal(t, ssa.TypeRef, fn.Type(held.Results[0]), kind.String())
			require.Equal(t, []ssa.Value{held.Results[0]}, guarded.Args, kind.String())
			require.Equal(t, kind, fn.Type(guarded.Results[0]), kind.String())
			require.Equal(t, 1, countOperations(fn, ssa.OpLoad), kind.String())
			require.Equal(t, 1, countOperations(fn, ssa.OpGuardKind), kind.String())
			require.Equal(t, 1, countOperations(fn, ssa.OpStore), kind.String())
			for _, op := range []ssa.Op{ssa.OpBox, ssa.OpRefTest, ssa.OpRefCast, ssa.OpRefRetain, ssa.OpRefRelease} {
				require.Zero(t, countOperations(fn, op), kind.String()+" "+op.String())
			}
			seed, ok := deoptStateOf(entry)
			require.True(t, ok, kind.String())
			require.Equal(t, guarded.State, seed.Results[0], kind.String())
			require.Equal(t, []ssa.Frame{{Address: 1, IP: 0, Returns: 1}}, seed.Frames, kind.String())
		}
	})

	t.Run("leaves an any local alone when its stores disagree on a scalar kind", func(t *testing.T) {
		fn := anyLoopFunction(ssa.TypeI64, mixed)
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		_, err := transform.NewSpeculativePromotePass(transform.Profiles{nil, {}}, nil).Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))
		require.Contains(t, ssa.Format(fn), "load local[0]")
		require.Contains(t, ssa.Format(fn), "ref.cast")
	})

	t.Run("promotes a narrow any local only when every value stored has an exact tag", func(t *testing.T) {
		for _, exact := range []bool{true, false} {
			b := ssa.New("f")
			entry, next := b.Block(), b.Block()
			b.Entry(ssa.Frame{Address: 1, IP: 0, Returns: 1})
			// An entry param may hold a BoxI8 in an i32 slot, so its tag is unknown.
			stored := b.Param(entry, ssa.TypeI32)
			if exact {
				stored = b.Value(ssa.TypeI32)
				b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 7, Results: []ssa.Value{stored}})
			}
			b.Add(entry, ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Index: 0}, Args: []ssa.Value{stored}, State: deoptState(b, entry)})
			b.Term(entry, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: next}}})
			held, test := b.Value(ssa.TypeRef), b.Value(ssa.TypeI1)
			b.Add(next, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Index: 0}, Results: []ssa.Value{held}})
			b.Add(next, ssa.Operation{Op: ssa.OpRefTest, Shape: ssa.Shape{Elem: types.KindI32, Index: 1}, Args: []ssa.Value{held}, State: deoptState(b, next), Results: []ssa.Value{test}})
			b.Term(next, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{test}})
			fn := b.Build()
			require.NoError(t, ssa.Verify(pass.NewManager(), fn))

			_, err := transform.NewSpeculativePromotePass(transform.Profiles{nil, {}}, nil).Run(pass.NewManager(), fn)

			require.NoError(t, err)
			require.NoError(t, ssa.Verify(pass.NewManager(), fn))
			require.Equal(t, !exact, strings.Contains(ssa.Format(fn), "load local[0]"), "exact=%v", exact)
		}
	})

	t.Run("leaves an any local alone when a use of its load needs the word", func(t *testing.T) {
		fn := anyLoopFunction(ssa.TypeI32, misused)
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		_, err := transform.NewSpeculativePromotePass(transform.Profiles{nil, {}}, nil).Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))
		require.Contains(t, ssa.Format(fn), "load local[0]")
	})

	t.Run("promotes an any local whose load is returned, which leaves as its raw scalar", func(t *testing.T) {
		for _, kind := range []ssa.Type{ssa.TypeI32, ssa.TypeI64, ssa.TypeF64} {
			fn := anyLoopFunction(kind, returned)
			require.NoError(t, ssa.Verify(pass.NewManager(), fn))

			_, err := transform.NewSpeculativePromotePass(transform.Profiles{nil, {}}, nil).Run(pass.NewManager(), fn)

			require.NoError(t, err, kind.String())
			require.NoError(t, ssa.Verify(pass.NewManager(), fn), kind.String())
			require.NotContains(t, ssa.Format(fn), "load local[0]", kind.String())
			require.Equal(t, 1, countOperations(fn, ssa.OpLoad), kind.String())
			exit, _ := findBlock(fn, func(blk ssa.Block) bool { return blk.Terminator.Term == ssa.TermReturn })
			require.Equal(t, kind, fn.Type(fn.Block(exit).Terminator.Args[0]), kind.String())
		}
	})

	t.Run("leaves any slots alone in a static pass and at a refuted entry offset", func(t *testing.T) {
		for name, p := range map[string]*transform.PromotePass{
			"static":  transform.NewPromotePass(),
			"refuted": transform.NewSpeculativePromotePass(transform.Profiles{nil, {Refuted: map[int]bool{0: true}}}, nil),
		} {
			fn := anyLoopFunction(ssa.TypeI64, bare)
			_, err := p.Run(pass.NewManager(), fn)

			require.NoError(t, err, name)
			require.NoError(t, ssa.Verify(pass.NewManager(), fn), name)
			require.Contains(t, ssa.Format(fn), "load local[0]", name)
			require.Contains(t, ssa.Format(fn), "load local[1]", name)
			require.Zero(t, countOperations(fn, ssa.OpGuardKind), name)
		}
	})

	t.Run("promotes an any local joined from a typed fast path and a slow call, out of the loop, for every scalar kind", func(t *testing.T) {
		// The slow path boxes the two promoted arguments, releases each box the
		// caller owns after the call, and guards and releases the call's result.
		owned := []ssa.Op{ssa.OpBox, ssa.OpBox, ssa.OpCall, ssa.OpRefRelease, ssa.OpRefRelease, ssa.OpGuardKind, ssa.OpRefRelease}
		forbidden := []ssa.Op{ssa.OpBox, ssa.OpRefTest, ssa.OpRefCast, ssa.OpGuardKind, ssa.OpRefRelease, ssa.OpRefRetain}
		for _, tt := range []struct {
			name string
			how  passing
			want []ssa.Op
		}{
			{"lent", lent, owned},
			{"retained", retained, owned},
			{"adopted", adopted, []ssa.Op{ssa.OpBox, ssa.OpBox, ssa.OpCall, ssa.OpGuardKind, ssa.OpRefRelease}},
		} {
			for _, kind := range []ssa.Type{ssa.TypeI1, ssa.TypeI8, ssa.TypeI32, ssa.TypeI64, ssa.TypeF32, ssa.TypeF64} {
				name := tt.name + " " + kind.String()
				fn := anyJoinFunction(kind, tt.how)
				require.NoError(t, ssa.Verify(pass.NewManager(), fn), name)

				_, err := transform.NewSpeculativePromotePass(transform.Profiles{nil, {}}, nil).Run(pass.NewManager(), fn)
				require.NoError(t, err, name)
				_, err = transform.NewFoldPass().Run(pass.NewManager(), fn)
				require.NoError(t, err, name)
				require.NoError(t, ssa.Verify(pass.NewManager(), fn), name)

				slow, block := findBlock(fn, func(blk ssa.Block) bool {
					return slices.ContainsFunc(blk.Operations, func(op ssa.Operation) bool { return op.Op == ssa.OpCall })
				})
				for id := 1; id < fn.Len(); id++ {
					if id == slow {
						continue
					}
					for _, op := range fn.Block(id).Operations {
						slotted := (op.Op == ssa.OpLoad || op.Op == ssa.OpStore) && op.Slot.Index <= 1
						require.False(t, slotted || slices.Contains(forbidden, op.Op), "%s blk%d %s", name, id, op.Op)
					}
				}
				var ops []ssa.Op
				var boxes []ssa.Value
				var call ssa.Operation
				var stack []ssa.Operand
				for _, op := range block.Operations {
					if op.Op != ssa.OpState && op.Op != ssa.OpConst {
						ops = append(ops, op.Op)
					}
					switch op.Op {
					case ssa.OpBox:
						boxes = append(boxes, op.Results[0])
					case ssa.OpCall:
						call = op
					}
				}
				for _, op := range block.Operations {
					if op.Op == ssa.OpState && op.Results[0] == call.State {
						stack = op.Frames[0].Stack
					}
				}
				require.Equal(t, tt.want, ops, name)
				require.Equal(t, boxes, call.Args[:2], name)
				require.Equal(t, []ssa.Operand{{Value: boxes[0], Owned: true}, {Value: boxes[1], Owned: true}}, stack[:2], name)
				require.Equal(t, kind, fn.Type(block.Terminator.Edges[0].Args[0]), name)
			}
		}
	})

	t.Run("leaves an any local alone when the store that joins its paths is refuted", func(t *testing.T) {
		fn := anyJoinFunction(ssa.TypeI64, lent)

		_, err := transform.NewSpeculativePromotePass(transform.Profiles{nil, {Refuted: map[int]bool{joinIP: true}}}, nil).Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))
		require.Contains(t, ssa.Format(fn), "load local[0]")
		require.Contains(t, ssa.Format(fn), "store local[0]")
	})

	t.Run("leaves an any local alone when a branch passes the slow result to the join on one edge only", func(t *testing.T) {
		// A guard at the end of the branching block would run on its other edge too.
		fn := anyJoinFunction(ssa.TypeI64, forked)
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		_, err := transform.NewSpeculativePromotePass(transform.Profiles{nil, {}}, nil).Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))
		require.Contains(t, ssa.Format(fn), "store local[0]")
	})

	t.Run("promotes an any local with no profiles recorded", func(t *testing.T) {
		fn := anyLoopFunction(ssa.TypeF64, bare)

		_, err := transform.NewSpeculativePromotePass(nil, nil).Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))
		require.Equal(t, 1, countOperations(fn, ssa.OpGuardKind))
	})

	t.Run("promotes a declared scalar local nothing loads", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		b.Entry(ssa.Frame{Address: 1})
		value := b.Value(ssa.TypeF64)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 0, Results: []ssa.Value{value}})
		addStore(b, entry, ssa.Slot{Index: 0}, value)
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn})
		fn := b.Build()

		_, err := transform.NewSpeculativePromotePass(nil, []types.Type{types.TypeF64()}).Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))
		require.NotContains(t, ssa.Format(fn), "store local[0]")
	})

}
