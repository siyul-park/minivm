package transform_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/pass"
)

func TestNewForwardPass(t *testing.T) {
	t.Run("returns a pass over ssa.Function", func(t *testing.T) {
		var p pass.Pass[*ssa.Function] = transform.NewForwardPass(false)
		require.NotNil(t, p)
	})
}

func TestForwardPass_Run(t *testing.T) {
	local := func(index int) ssa.Slot {
		return ssa.Slot{Space: ssa.SpaceLocal, Index: index}
	}

	t.Run("forwards a repeated read of one slot onto the first", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		first, second := b.Value(ssa.TypeI32), b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: local(0), Results: []ssa.Value{first}})
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: local(0), Results: []ssa.Value{second}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{first, second}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		preserved, err := transform.NewForwardPass(false).Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.NotEqual(t, pass.All, preserved)
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))
		require.Equal(t, "func f\nblk0: ()\n\tv1:i32 = load local[0]\n\treturn v1, v1\n", ssa.Format(fn))
	})

	t.Run("forwards into a block only one edge reaches", func(t *testing.T) {
		b := ssa.New("f")
		entry, next := b.Block(), b.Block()
		first, second := b.Value(ssa.TypeI32), b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: local(0), Results: []ssa.Value{first}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: next}}})
		b.Add(next, ssa.Operation{Op: ssa.OpLoad, Slot: local(0), Results: []ssa.Value{second}})
		b.Term(next, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{first, second}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		preserved, err := transform.NewForwardPass(false).Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.NotEqual(t, pass.All, preserved)
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))
		require.Equal(t, 1, strings.Count(ssa.Format(fn), "load local[0]"))
	})

	t.Run("replaces a read after a store with the stored value", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		first, second, state := b.Value(ssa.TypeI32), b.Value(ssa.TypeI32), b.Value(ssa.TypeState)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: local(0), Results: []ssa.Value{first}})
		b.Add(entry, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1}}, Results: []ssa.Value{state}})
		b.Add(entry, ssa.Operation{Op: ssa.OpStore, Slot: local(0), Args: []ssa.Value{first}, State: state})
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: local(0), Results: []ssa.Value{second}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{second}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		preserved, err := transform.NewForwardPass(false).Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.NotEqual(t, pass.All, preserved)
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))
		require.Equal(t, 1, strings.Count(ssa.Format(fn), "load local[0]"))
	})

	t.Run("keeps a read a store to another slot does not separate", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		first, second, state := b.Value(ssa.TypeI32), b.Value(ssa.TypeI32), b.Value(ssa.TypeState)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: local(0), Results: []ssa.Value{first}})
		b.Add(entry, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1}}, Results: []ssa.Value{state}})
		b.Add(entry, ssa.Operation{Op: ssa.OpStore, Slot: local(1), Args: []ssa.Value{first}, State: state})
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: local(0), Results: []ssa.Value{second}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{second}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		preserved, err := transform.NewForwardPass(false).Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.NotEqual(t, pass.All, preserved)
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))
		require.Equal(t, 1, strings.Count(ssa.Format(fn), "load local[0]"))
	})

	t.Run("keeps a global read and a local read a call separates", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		callee := b.Param(entry, ssa.TypeRef)
		global, held, redundant, state := b.Value(ssa.TypeI32), b.Value(ssa.TypeI32), b.Value(ssa.TypeI32), b.Value(ssa.TypeState)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Space: ssa.SpaceGlobal}, Results: []ssa.Value{global}})
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: local(0), Results: []ssa.Value{held}})
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: local(0), Results: []ssa.Value{redundant}})
		b.Add(entry, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1}}, Results: []ssa.Value{state}})
		b.Add(entry, ssa.Operation{Op: ssa.OpCall, Args: []ssa.Value{callee}, State: state})
		again, local0 := b.Value(ssa.TypeI32), b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Space: ssa.SpaceGlobal}, Results: []ssa.Value{again}})
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: local(0), Results: []ssa.Value{local0}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{global, held, redundant, again, local0}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		preserved, err := transform.NewForwardPass(false).Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.NotEqual(t, pass.All, preserved)
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))
		out := ssa.Format(fn)
		require.Equal(t, 2, strings.Count(out, "load global[0]"))
		require.Equal(t, 2, strings.Count(out, "load local[0]"))
	})

	t.Run("keeps a read in a block more than one edge reaches", func(t *testing.T) {
		b := ssa.New("f")
		entry, left, right, join := b.Block(), b.Block(), b.Block(), b.Block()
		cond := b.Param(entry, ssa.TypeI1)
		first := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: local(0), Results: []ssa.Value{first}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{cond}, Edges: []ssa.Edge{{Block: left}, {Block: right}}})
		b.Term(left, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: join}}})
		stored, state := b.Value(ssa.TypeI32), b.Value(ssa.TypeState)
		b.Add(right, ssa.Operation{Op: ssa.OpConst, Const: 0, Results: []ssa.Value{stored}})
		b.Add(right, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1}}, Results: []ssa.Value{state}})
		b.Add(right, ssa.Operation{Op: ssa.OpStore, Slot: local(0), Args: []ssa.Value{stored}, State: state})
		b.Term(right, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: join}}})
		second := b.Value(ssa.TypeI32)
		b.Add(join, ssa.Operation{Op: ssa.OpLoad, Slot: local(0), Results: []ssa.Value{second}})
		b.Term(join, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{first, second}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		preserved, err := transform.NewForwardPass(false).Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.Equal(t, pass.All, preserved)
		require.Equal(t, 2, strings.Count(ssa.Format(fn), "load local[0]"))
	})

	// store emits "store slot, v" where v is a fresh constant of type t.
	store := func(b *ssa.Builder, block int, slot ssa.Slot, t ssa.Type) ssa.Value {
		v, state := b.Value(t), b.Value(ssa.TypeState)
		b.Add(block, ssa.Operation{Op: ssa.OpConst, Const: 7, Results: []ssa.Value{v}})
		b.Add(block, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1}}, Results: []ssa.Value{state}})
		b.Add(block, ssa.Operation{Op: ssa.OpStore, Slot: slot, Args: []ssa.Value{v}, State: state})
		return v
	}
	global := ssa.Slot{Space: ssa.SpaceGlobal}

	t.Run("forwards a stored value to a later read of a global", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		v := store(b, entry, global, ssa.TypeI32)
		got := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: global, Results: []ssa.Value{got}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		preserved, err := transform.NewForwardPass(false).Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.NotEqual(t, pass.All, preserved)
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))
		require.Equal(t, 0, strings.Count(ssa.Format(fn), "load global[0]"))
		require.Contains(t, ssa.Format(fn), "return v"+fmt.Sprint(int(v)))
	})

	t.Run("forwards a stored value to a later read of a local", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		store(b, entry, local(0), ssa.TypeI32)
		got := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: local(0), Results: []ssa.Value{got}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		preserved, err := transform.NewForwardPass(false).Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.NotEqual(t, pass.All, preserved)
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))
		require.Equal(t, 0, strings.Count(ssa.Format(fn), "load local[0]"))
	})

	t.Run("keeps a read whose type differs from the stored value", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		store(b, entry, local(0), ssa.TypeI32)
		got := b.Value(ssa.TypeI64)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: local(0), Results: []ssa.Value{got}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		preserved, err := transform.NewForwardPass(false).Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.Equal(t, pass.All, preserved)
		require.Equal(t, 1, strings.Count(ssa.Format(fn), "load local[0]"))
	})

	t.Run("keeps a read after an i64 store", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		store(b, entry, global, ssa.TypeI64)
		got := b.Value(ssa.TypeI64)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: global, Results: []ssa.Value{got}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		preserved, err := transform.NewForwardPass(false).Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.Equal(t, pass.All, preserved)
		require.Equal(t, 1, strings.Count(ssa.Format(fn), "load global[0]"))
	})

	t.Run("keeps a read after a reference store", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		store(b, entry, local(0), ssa.TypeRef)
		got := b.Value(ssa.TypeRef)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: local(0), Results: []ssa.Value{got}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		preserved, err := transform.NewForwardPass(false).Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.Equal(t, pass.All, preserved)
		require.Equal(t, 1, strings.Count(ssa.Format(fn), "load local[0]"))
	})

	t.Run("forwards a stored reference when refs is set", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		store(b, entry, local(0), ssa.TypeRef)
		last := store(b, entry, local(0), ssa.TypeRef)
		got := b.Value(ssa.TypeRef)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: local(0), Results: []ssa.Value{got}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		_, err := transform.NewForwardPass(true).Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.NotContains(t, ssa.Format(fn), "load local[0]")
		require.Equal(t, last, fn.Block(0).Terminator.Args[0], "the last store's value")
	})

	// A SUSPEND has the effects of a call: others run while the body waits.
	t.Run("keeps a stored global or capture a call or a SUSPEND overwrites", func(t *testing.T) {
		tests := []struct {
			name  string
			shape ssa.Shape
			space ssa.Space
			load  string
			typ   ssa.Type
		}{
			{name: "a global reference across a call", space: ssa.SpaceGlobal, load: "load global[0]", typ: ssa.TypeRef},
			{name: "a global across a call", space: ssa.SpaceGlobal, load: "load global[0]", typ: ssa.TypeI32},
			{name: "a capture across a call", space: ssa.SpaceUpval, load: "load upval[0]", typ: ssa.TypeI32},
			{name: "a global across a SUSPEND", shape: ssa.Shape{Form: ssa.FormSuspend}, space: ssa.SpaceGlobal, load: "load global[0]", typ: ssa.TypeI32},
			{name: "a capture across a SUSPEND", shape: ssa.Shape{Form: ssa.FormSuspend}, space: ssa.SpaceUpval, load: "load upval[0]", typ: ssa.TypeI32},
		}
		for _, tt := range tests {
			b := ssa.New("f")
			entry := b.Block()
			callee := b.Param(entry, ssa.TypeRef)
			slot := ssa.Slot{Space: tt.space}
			store(b, entry, slot, tt.typ)
			state, got := b.Value(ssa.TypeState), b.Value(tt.typ)
			b.Add(entry, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1}}, Results: []ssa.Value{state}})
			call := ssa.Operation{Op: ssa.OpCall, Shape: tt.shape, State: state}
			if tt.shape.Form != ssa.FormSuspend {
				call.Args = []ssa.Value{callee}
			}
			b.Add(entry, call)
			b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: slot, Results: []ssa.Value{got}})
			b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})
			fn := b.Build()
			require.NoError(t, ssa.Verify(pass.NewManager(), fn), tt.name)

			preserved, err := transform.NewForwardPass(true).Run(pass.NewManager(), fn)

			require.NoError(t, err, tt.name)
			require.Equal(t, pass.All, preserved, tt.name)
			require.Equal(t, 1, strings.Count(ssa.Format(fn), tt.load), tt.name)
		}
	})

	t.Run("forwards a stored value into a block one edge reaches only", func(t *testing.T) {
		b := ssa.New("f")
		entry, next := b.Block(), b.Block()
		store(b, entry, local(0), ssa.TypeI32)
		b.Term(entry, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: next}}})
		got := b.Value(ssa.TypeI32)
		b.Add(next, ssa.Operation{Op: ssa.OpLoad, Slot: local(0), Results: []ssa.Value{got}})
		b.Term(next, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		preserved, err := transform.NewForwardPass(false).Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.NotEqual(t, pass.All, preserved)
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))
		require.Equal(t, 0, strings.Count(ssa.Format(fn), "load local[0]"))
	})

	t.Run("keeps a read of a stored slot in a join block", func(t *testing.T) {
		b := ssa.New("f")
		entry, left, right, join := b.Block(), b.Block(), b.Block(), b.Block()
		cond := b.Param(entry, ssa.TypeI1)
		store(b, entry, local(0), ssa.TypeI32)
		b.Term(entry, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{cond}, Edges: []ssa.Edge{{Block: left}, {Block: right}}})
		b.Term(left, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: join}}})
		b.Term(right, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: join}}})
		got := b.Value(ssa.TypeI32)
		b.Add(join, ssa.Operation{Op: ssa.OpLoad, Slot: local(0), Results: []ssa.Value{got}})
		b.Term(join, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		preserved, err := transform.NewForwardPass(false).Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.Equal(t, pass.All, preserved)
		require.Equal(t, 1, strings.Count(ssa.Format(fn), "load local[0]"))
	})
}
