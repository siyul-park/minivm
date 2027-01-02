package transform_test

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

// calls returns the offset of every CALL in code, in order.
func calls(code []byte) []int {
	var out []int
	instr.ForEach(code, func(ip int, inst instr.Instruction) bool {
		if inst.Opcode() == instr.CALL {
			out = append(out, ip)
		}
		return true
	})
	return out
}

// width is the encoded size of the instruction opcode with operands.
func width(opcode instr.Opcode, operands ...uint64) int {
	return instr.MustNew(opcode, operands...).Width()
}

func TestTranslate(t *testing.T) {
	t.Run("translates a whole function", func(t *testing.T) {
		fn := &types.Function{
			Typ:    &types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			Locals: []types.Type{types.TypeI32()},
			Code: assemble(t, func(b *instr.Builder) {
				header, done := b.Label(), b.Label()
				b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0)
				b.Bind(header)
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 10).Emit(instr.I32_GE_S).BrIf(done)
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
				b.Br(header)
				b.Bind(done).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
			})}

		out, _, err := transform.Translate(transform.Module{}, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, `func 1:0
blk0: ()
	v1:i32 = const 0
	v2:state = state {addr=1 base=0 ip=5 returns=1 stack=[v1]}
	store local[0], v1 state v2
	jump blk1()
blk1: () <-- (blk0, blk3)
	v3:i32 = load local[0]
	v4:i32 = const 10
	v6:state = state {addr=1 base=0 ip=14 returns=1 stack=[v3, v4]}
	v5:i1 = int.cmp sge v3, v4 state v6
	brif v5, blk2(), blk3()
blk2: () <-- (blk1)
	v7:i32 = load local[0]
	v8:state = state {addr=1 base=0 ip=33 returns=1 stack=[v7]}
	return v7 state v8
blk3: () <-- (blk1)
	v9:i32 = load local[0]
	v10:i32 = const 1
	v12:state = state {addr=1 base=0 ip=25 returns=1 stack=[v9, v10]}
	v11:i32 = int.add v9, v10 state v12
	v13:state = state {addr=1 base=0 ip=26 returns=1 stack=[v11]}
	store local[0], v11 state v13
	jump blk1()
`, ssa.Format(out))
	})

	t.Run("merges facts at a join", func(t *testing.T) {
		fn := &types.Function{
			Typ: &types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			Code: assemble(t, func(b *instr.Builder) {
				join := b.Label()
				b.Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, 1).BrIf(join)
				b.Emit(instr.DROP).Emit(instr.I32_CONST, 2)
				b.Bind(join).Emit(instr.RETURN)
			})}

		out, _, err := transform.Translate(transform.Module{}, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Contains(t, ssa.Format(out), "return")
	})

	t.Run("translates module code the native calling convention refuses", func(t *testing.T) {
		callee := &types.Function{Typ: &types.FunctionType{Returns: []types.Type{types.TypeI32()}}}
		fn := &types.Function{
			Code: assemble(t, func(b *instr.Builder) { b.Emit(instr.CONST_GET, 0).Emit(instr.CALL) })}
		m := transform.Module{
			Constants: []types.Boxed{types.BoxRef(2)},
			Objects:   transform.Objects{2: {Function: callee}}}

		out, _, err := transform.Translate(m, nil, 0, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, `func 0:0
blk0: ()
	v1:ref = const 2
	v3:state = state {addr=0 base=0 ip=3 returns=0 stack=[v1]}
	v2:i32 = call v1 state v3
	v4:state = state {addr=0 base=0 ip=4 returns=0 stack=[v2]}
	complete v2 state v4
`, ssa.Format(out))
	})

	t.Run("gives every operation the state at its own instruction", func(t *testing.T) {
		fn := &types.Function{
			Typ: &types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 2).Emit(instr.I32_ADD).Emit(instr.RETURN)
			})}

		out, _, err := transform.Translate(transform.Module{}, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, `func 1:0
blk0: ()
	v1:i32 = const 1
	v2:i32 = const 2
	v4:state = state {addr=1 base=0 ip=10 returns=1 stack=[v1, v2]}
	v3:i32 = int.add v1, v2 state v4
	v5:state = state {addr=1 base=0 ip=11 returns=1 stack=[v3]}
	return v3 state v5
`, ssa.Format(out))
	})

	t.Run("translates from a loop header", func(t *testing.T) {
		fn, header := loopFunction(t)

		root, _, err := transform.Translate(transform.Module{}, nil, 1, fn, header)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), root))
		require.Equal(t, `func 1:2
blk0: (v1:ref)
	jump blk1(v1)
blk1: (v2:ref) <-- (blk0, blk3)
	v3:i32 = load local[1]
	brif v3, blk2(v2), blk3(v2)
blk2: (v10:ref) <-- (blk1)
	v11:state = state {addr=1 base=0 ip=20 returns=1 stack=[v10 owned]}
	return v10 state v11
blk3: (v4:ref) <-- (blk1)
	v5:i32 = load local[1]
	v6:i32 = const 1
	v7:state = state {addr=1 base=0 ip=14 returns=1 stack=[v4 owned, v5, v6]}
	v8:i32 = int.sub v5, v6 state v7
	v9:state = state {addr=1 base=0 ip=15 returns=1 stack=[v4 owned, v8]}
	store local[1], v8 state v9
	jump blk1(v4)
`, ssa.Format(root))
		// blk0 is a synthetic entry rotate() prepends because blk1, the
		// loop header this unit is rooted at, has a back-edge predecessor
		// (blk3): every later pass and Lower assume block 0 has none.
		require.Empty(t, root.Pred(0))

		entry, _, err := transform.Translate(transform.Module{}, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), entry))
		require.Equal(t, `func 1:0
blk0: ()
	v1:ref = load local[0]
	jump blk1(v1)
blk1: (v2:ref) <-- (blk0, blk3)
	v3:i32 = load local[1]
	brif v3, blk2(v2), blk3(v2)
blk2: (v4:ref) <-- (blk1)
	ref.retain v4
	v5:state = state {addr=1 base=0 ip=20 returns=1 stack=[v4 owned]}
	return v4 state v5
blk3: (v6:ref) <-- (blk1)
	v7:i32 = load local[1]
	v8:i32 = const 1
	v10:state = state {addr=1 base=0 ip=14 returns=1 stack=[v6, v7, v8]}
	v9:i32 = int.sub v7, v8 state v10
	v11:state = state {addr=1 base=0 ip=15 returns=1 stack=[v6, v9]}
	store local[1], v9 state v11
	jump blk1(v6)
`, ssa.Format(entry))

		// The root's entry frame (address, header IP, return count) is what
		// a promoted i64 local's block-0 guard resumes into; it must survive
		// both rotate (the blk0 it prepends above) and a later pass's own
		// rebuild.
		require.Equal(t, ssa.Frame{Address: 1, IP: header, Returns: 1}, root.Entry())
		_, err = transform.NewFoldPass().Run(pass.NewManager(), root)
		require.NoError(t, err)
		require.Equal(t, ssa.Frame{Address: 1, IP: header, Returns: 1}, root.Entry())
	})

	t.Run("translates from a header reached with an empty operand stack", func(t *testing.T) {
		// A join with no live facts at all ("no block param needed") records
		// the same nil in analyze's states as a span analyze never reached;
		// translate must tell them apart through reachability, not content.
		fn := &types.Function{
			Typ:    &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
			Locals: []types.Type{types.TypeI32()},
			Code: assemble(t, func(b *instr.Builder) {
				join := b.Label()
				b.Emit(instr.LOCAL_GET, 0).BrIf(join)
				b.Bind(join).Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_DIV_S).Emit(instr.RETURN)
			})}
		header := instr.MustNew(instr.LOCAL_GET, 0).Width() + instr.MustNew(instr.BR_IF, 0).Width()

		out, _, err := transform.Translate(transform.Module{}, nil, 1, fn, header)
		require.NoError(t, err)
		require.NotNil(t, out)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Empty(t, out.Block(0).Params)
		require.Contains(t, ssa.Format(out), "int.sdiv")
	})

	t.Run("rejects an entry that starts no block", func(t *testing.T) {
		fn, _ := loopFunction(t)
		_, _, err := transform.Translate(transform.Module{}, nil, 1, fn, 1)
		require.ErrorIs(t, err, transform.ErrEntry)
		require.EqualError(t, err, "entry starts no block: entry 1 starts no block")
	})

	t.Run("leaves out a header no path from the entry reaches", func(t *testing.T) {
		b := instr.NewBuilder()
		header := b.Label()
		b.Emit(instr.RETURN)
		headerOffset := instr.MustNew(instr.RETURN).Width()
		b.Bind(header).Emit(instr.I32_CONST, 1).Emit(instr.DROP).Br(header)
		code, err := b.Assemble()
		require.NoError(t, err)

		fn := &types.Function{Code: instr.Marshal(code)}
		out, _, err := transform.Translate(transform.Module{}, nil, 1, fn, headerOffset)
		require.ErrorIs(t, err, transform.ErrUnsupported)
		require.Nil(t, out)
	})

	t.Run("ends a trap's span unreachable, not continuing into the code after it", func(t *testing.T) {
		// Each trap arm holds an owned array, which a return would have to
		// release: an unreachable end neither returns nor releases.
		for _, trap := range []instr.Opcode{instr.THROW, instr.UNREACHABLE} {
			for _, module := range []bool{false, true} {
				fn := &types.Function{
					Typ:    &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
					Locals: []types.Type{types.TypeI32()},
					Code: assemble(t, func(b *instr.Builder) {
						done := b.Label()
						b.Emit(instr.LOCAL_GET, 0).BrIf(done)
						b.Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW_DEFAULT, 0)
						if trap == instr.THROW {
							b.Emit(instr.REF_NULL)
						}
						b.Emit(trap)
						b.Bind(done).Emit(instr.I32_CONST, 1).Emit(instr.RETURN)
					})}
				address := 1
				if module {
					fn.Code = fn.Code[:len(fn.Code)-1]
					address = 0
				}

				out, _, err := transform.Translate(transform.Module{Types: []types.Type{types.NewArrayType(types.TypeI32())}}, nil, address, fn, 0)
				require.NoError(t, err, "%s module=%v", trap, module)
				require.NoError(t, ssa.Verify(pass.NewManager(), out))
				var ends []ssa.Term
				for id := range out.Len() {
					ends = append(ends, out.Block(id).Terminator.Term)
				}
				require.Contains(t, ends, ssa.TermUnreachable, "%s module=%v: %s", trap, module, ssa.Format(out))
			}
		}
	})

	t.Run("translates a protected region without its catch block", func(t *testing.T) {
		fn, _ := protectedFunction(t)

		out, _, err := transform.Translate(transform.Module{}, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, `func 1:0
blk0: ()
	v1:i32 = load local[0]
	v2:i32 = load local[1]
	v4:state = state {addr=1 base=0 ip=4 returns=1 stack=[v1, v2]}
	v3:i32 = int.sdiv v1, v2 state v4
	jump blk1(v3)
blk1: (v5:i32) <-- (blk0)
	v6:state = state {addr=1 base=0 ip=5 returns=1 stack=[v5]}
	return v5 state v6
`, ssa.Format(out))
	})

	protected, catch := protectedFunction(t)
	callee := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeAny()}}}
	idle := transform.Module{Constants: []types.Boxed{types.BoxRef(2)}, Objects: transform.Objects{2: {Function: callee}}}
	afterReturn := width(instr.LOCAL_GET, 0) + width(instr.BR_IF, 0) + width(instr.I32_CONST, 0) + width(instr.RETURN)
	get := width(instr.LOCAL_GET, 0)
	// Native work is what a return, a call, or a back edge counts; a unit without
	// any can never pay for the fallback it ends in.
	for _, tt := range []struct {
		name      string
		module    transform.Module
		fn        *types.Function
		entry     int
		declines  bool
		fallsBack bool
		at        int // the offset of the fallback exit, where the row fixes it
	}{
		{name: "declines a function with no code", fn: &types.Function{Typ: &types.FunctionType{}}, declines: true},
		{name: "declines an entry inside a catch block", fn: protected, entry: catch, declines: true},
		{name: "falls back at a read of a constant no object resolves", fn: function(t, []types.Type{types.TypeI32()}, []types.Type{types.TypeI32()}, func(b *instr.Builder) {
			read := b.Label()
			b.Emit(instr.LOCAL_GET, 0).BrIf(read).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
			b.Bind(read).Emit(instr.CONST_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET).Emit(instr.RETURN)
		}), module: transform.Module{Constants: []types.Boxed{types.BoxRef(2)}, Objects: transform.Objects{}}, fallsBack: true},
		{name: "declines a default struct of no declared struct type", fn: function(t, []types.Type{}, []types.Type{types.TypeAny()}, func(b *instr.Builder) {
			b.Emit(instr.STRUCT_NEW_DEFAULT, 1).Emit(instr.RETURN)
		}), module: transform.Module{Types: []types.Type{types.NewStructType()}}, declines: true},
		{name: "ends the span in a fallback exit at a read of an error", fn: spanAfterReturn(t, []types.Type{types.TypeAny()}, func(b *instr.Builder) { b.Emit(instr.LOCAL_GET, 0).Emit(instr.ERROR_GET) }), fallsBack: true, at: afterReturn + get},
		{name: "ends the span in a fallback exit at an array read of no declared type", fn: spanAfterReturn(t, []types.Type{types.TypeAny()}, func(b *instr.Builder) { b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET) }), fallsBack: true, at: afterReturn + get + width(instr.I32_CONST, 0)},
		{name: "ends the span in a fallback exit at a struct read of no declared type", fn: spanAfterReturn(t, []types.Type{types.TypeAny()}, func(b *instr.Builder) { b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.STRUCT_GET) }), fallsBack: true, at: afterReturn + get + width(instr.I32_CONST, 0)},
		{name: "ends the span in a fallback exit at a map read of no declared type", fn: spanAfterReturn(t, []types.Type{types.TypeAny()}, func(b *instr.Builder) { b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.MAP_GET) }), fallsBack: true, at: afterReturn + get + width(instr.I32_CONST, 0)},
		{name: "ends the span in a fallback exit at a select of operands of two kinds", fn: spanAfterReturn(t, []types.Type{types.TypeI32(), types.TypeI64()}, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.SELECT)
		}), fallsBack: true, at: afterReturn + 3*get},
		{name: "ends the span in a fallback exit at an operand of the wrong kind", fn: spanAfterReturn(t, []types.Type{types.TypeAny()}, func(b *instr.Builder) { b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD) }), fallsBack: true, at: afterReturn + 2*get},
		{name: "falls back at a default array of a struct type instead of an array type", fn: function(t, []types.Type{types.TypeI32()}, []types.Type{types.TypeAny()}, func(b *instr.Builder) {
			allocate := b.Label()
			b.Emit(instr.LOCAL_GET, 0).BrIf(allocate).Emit(instr.REF_NULL).Emit(instr.RETURN)
			b.Bind(allocate).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW_DEFAULT, 0).Emit(instr.RETURN)
		}), module: transform.Module{Types: []types.Type{types.NewStructType()}}, fallsBack: true},
		{name: "falls back at a default array of an index past the types", fn: function(t, []types.Type{types.TypeI32()}, []types.Type{types.TypeAny()}, func(b *instr.Builder) {
			allocate := b.Label()
			b.Emit(instr.LOCAL_GET, 0).BrIf(allocate).Emit(instr.REF_NULL).Emit(instr.RETURN)
			b.Bind(allocate).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW_DEFAULT, 1).Emit(instr.RETURN)
		}), module: transform.Module{Types: []types.Type{types.NewStructType()}}, fallsBack: true},
		{name: "declines a unit that falls back at its entry instruction", fn: function(t, []types.Type{types.TypeAny(), types.TypeI32()}, []types.Type{types.TypeAny()}, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.ERROR_GET).Emit(instr.RETURN)
		}), module: idle, declines: true},
		{name: "declines a unit that falls back on both edges of a branch", fn: function(t, []types.Type{types.TypeAny(), types.TypeI32()}, []types.Type{types.TypeAny()}, func(b *instr.Builder) {
			other := b.Label()
			b.Emit(instr.LOCAL_GET, 1).BrIf(other)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.ERROR_GET).Emit(instr.RETURN)
			b.Bind(other).Emit(instr.LOCAL_GET, 0).Emit(instr.ERROR_GET).Emit(instr.RETURN)
		}), module: idle, declines: true},
		{name: "declines a unit that only tail calls out of the translation", fn: function(t, []types.Type{types.TypeAny(), types.TypeI32()}, []types.Type{types.TypeAny()}, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.RETURN_CALL)
		}), module: idle, declines: true},
		{name: "falls back in a unit that returns natively on another path", fn: function(t, []types.Type{types.TypeAny(), types.TypeI32()}, []types.Type{types.TypeAny()}, func(b *instr.Builder) {
			other := b.Label()
			b.Emit(instr.LOCAL_GET, 1).BrIf(other)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.ERROR_GET).Emit(instr.RETURN)
			b.Bind(other).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
		}), module: idle, fallsBack: true},
		{name: "falls back after a call, which is native work", fn: function(t, []types.Type{types.TypeAny(), types.TypeI32()}, []types.Type{types.TypeAny()}, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.ERROR_GET).Emit(instr.RETURN)
		}), module: idle, fallsBack: true},
		{name: "falls back after a loop, which is native work", fn: function(t, []types.Type{types.TypeAny(), types.TypeI32()}, []types.Type{types.TypeAny()}, func(b *instr.Builder) {
			head := b.Label()
			b.Bind(head).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB).Emit(instr.LOCAL_TEE, 1).BrIf(head)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.ERROR_GET).Emit(instr.RETURN)
		}), module: idle, fallsBack: true},
		{name: "declines a loop whose every iteration falls back", fn: function(t, []types.Type{types.TypeAny(), types.TypeI32()}, []types.Type{types.TypeAny()}, func(b *instr.Builder) {
			head, done := b.Label(), b.Label()
			b.Bind(head).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_EQZ).BrIf(done)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.ERROR_GET).Emit(instr.DROP)
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB).Emit(instr.LOCAL_SET, 1).Br(head)
			b.Bind(done).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
		}), module: idle, declines: true},
		{name: "falls back in a loop that iterates natively on another path", fn: function(t, []types.Type{types.TypeAny(), types.TypeI32()}, []types.Type{types.TypeAny()}, func(b *instr.Builder) {
			head, next, done := b.Label(), b.Label(), b.Label()
			b.Bind(head).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_EQZ).BrIf(done)
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 5).Emit(instr.I32_NE).BrIf(next)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.ERROR_GET).Emit(instr.DROP)
			b.Bind(next).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB).Emit(instr.LOCAL_SET, 1).Br(head)
			b.Bind(done).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
		}), module: idle, fallsBack: true},
		{name: "declines a loop header whose stack a back edge past a fallback reaches", fn: stackedLoop(t, true), entry: width(instr.I32_CONST, 0), declines: true},
		{name: "translates that loop from the entry of its function", fn: stackedLoop(t, true)},
		{name: "translates a loop header no back edge reaches past a fallback", fn: stackedLoop(t, false), entry: width(instr.I32_CONST, 0)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out, _, err := transform.Translate(tt.module, nil, 1, tt.fn, tt.entry)

			if tt.declines {
				require.ErrorIs(t, err, transform.ErrUnsupported)
				require.Nil(t, out)
				return
			}
			require.NoError(t, err)
			require.NoError(t, ssa.Verify(pass.NewManager(), out))
			if tt.fallsBack {
				require.Contains(t, ssa.Format(out), " fallback\n")
			}
			if tt.at != 0 {
				require.Contains(t, ssa.Format(out), fmt.Sprintf("ip=%d returns=1 stack=", tt.at))
			}
		})
	}

	t.Run("steps a built-in walker it made through next", func(t *testing.T) {
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		fn := &types.Function{
			Typ:    &types.FunctionType{Params: []types.Type{types.NewMapType(types.TypeI32(), types.TypeI32())}, Returns: []types.Type{types.TypeI32()}},
			Locals: []types.Type{types.TypeI32()},
			Code: assemble(t, func(b *instr.Builder) {
				step, got, done := b.Label(), b.Label(), b.Label()
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_ITER, 0)
				b.Bind(step).Resume([]uint64{0}, got).Br(done)
				b.Bind(got).Emit(instr.SWAP).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(step)
				b.Bind(done).Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
			})}

		out, _, err := transform.Translate(transform.Module{Tags: []*types.Tag{yield}}, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, `func 1:0
blk0: ()
	v1:ref = load local[0]
	v3:state = state {addr=1 base=0 ip=2 returns=1 stack=[v1]}
	v2:ref = exec map.iter #0, v1 state v3
	jump blk1(v2)
blk1: (v4:ref) <-- (blk0, blk2)
	v7:state = state {addr=1 base=0 ip=5 returns=1 stack=[v4 owned]}
	v5:i1, v6:i32 = next v4 map key i32 elem i32 state v7
	brif v5, blk5(), blk6()
blk2: (v8:i32, v9:ref) <-- (blk5)
	v10:i32 = load local[1]
	v12:state = state {addr=1 base=0 ip=18 returns=1 stack=[v9 owned, v8, v10]}
	v11:i32 = int.add v8, v10 state v12
	v13:state = state {addr=1 base=0 ip=19 returns=1 stack=[v9 owned, v11]}
	store local[1], v11 state v13
	jump blk1(v9)
blk3: () <-- (blk6)
	jump blk4()
blk4: () <-- (blk3)
	v14:i32 = load local[1]
	v15:state = state {addr=1 base=0 ip=26 returns=1 stack=[v14]}
	return v14 state v15
blk5: () <-- (blk1)
	jump blk2(v6, v4)
blk6: () <-- (blk1)
	jump blk3()
`, ssa.Format(out))
	})

	t.Run("starts the body of a continuation it made over a plain function as a call", func(t *testing.T) {
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		body := &types.Function{
			Typ:  &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
			Code: assemble(t, func(b *instr.Builder) { b.Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN) }),
		}
		fn := &types.Function{
			Typ: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
			Code: assemble(t, func(b *instr.Builder) {
				got := b.Label()
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Resume([]uint64{0}, got).Emit(instr.RETURN)
				b.Bind(got).Emit(instr.DROP).Emit(instr.RETURN)
			})}
		m := transform.Module{
			Constants:     []types.Boxed{types.BoxRef(2)},
			Objects:       transform.Objects{2: {Function: body}},
			Tags:          []*types.Tag{yield},
			Continuations: true,
		}

		out, _, err := transform.Translate(m, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, `func 1:0
blk0: ()
	v1:i32 = load local[0]
	v2:ref = const 2
	v4:state = state {addr=1 base=0 ip=5 returns=1 stack=[v1, v2]}
	v3:ref = exec cont.new v2 state v4
	v6:state = state {addr=1 base=0 ip=6 returns=1 stack=[v1, v3 owned]}
	v5:i32 = call v1, v3 resume 2 state v6
	jump blk2()
blk1: (v7:i32) <-- (blk2)
	v8:state = state {addr=1 base=0 ip=13 returns=1 stack=[v7]}
	return v7 state v8
blk2: () <-- (blk0)
	jump blk1(v5)
`, ssa.Format(out))
	})

	t.Run("gives the value a continuation starts with the kind of its param", func(t *testing.T) {
		body := &types.Function{
			Typ:  &types.FunctionType{Params: []types.Type{types.TypeI8()}, Returns: []types.Type{types.TypeI8()}},
			Code: assemble(t, func(b *instr.Builder) { b.Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN) }),
		}
		fn := &types.Function{
			Typ: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI8()}},
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Resume([]uint64{}).Emit(instr.RETURN)
			})}
		m := transform.Module{Constants: []types.Boxed{types.BoxRef(2)}, Objects: transform.Objects{2: {Function: body}}, Continuations: true}

		out, _, err := transform.Translate(m, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, `func 1:0
blk0: ()
	v1:i32 = load local[0]
	v2:ref = const 2
	v4:state = state {addr=1 base=0 ip=5 returns=1 stack=[v1, v2]}
	v3:ref = exec cont.new v2 state v4
	v7:state = state {addr=1 base=0 ip=6 returns=1 stack=[v1, v3 owned]}
	v6:i8 = int.narrow v1 state v7
	v5:i8 = call v6, v3 resume 2 state v7
	jump blk2()
blk1: (v8:i8) <-- (blk2)
	v9:state = state {addr=1 base=0 ip=9 returns=1 stack=[v8]}
	return v8 state v9
blk2: () <-- (blk0)
	jump blk1(v5)
`, ssa.Format(out))
	})

	t.Run("switches to the body of a continuation it made at the clause of a tag the body suspends", func(t *testing.T) {
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}}
		body := &types.Function{
			Typ:  &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
			Code: assemble(t, func(b *instr.Builder) { b.Emit(instr.LOCAL_GET, 0).Emit(instr.SUSPEND, 0).Emit(instr.RETURN) }),
		}
		fn := &types.Function{
			Typ: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
			Code: assemble(t, func(b *instr.Builder) {
				got := b.Label()
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Resume([]uint64{0}, got).Emit(instr.RETURN)
				b.Bind(got).Emit(instr.DROP).Emit(instr.RETURN)
			})}
		m := transform.Module{
			Constants:     []types.Boxed{types.BoxRef(2)},
			Objects:       transform.Objects{2: {Function: body}},
			Tags:          []*types.Tag{yield},
			Continuations: true,
		}

		transform.MarkSuspends(m)

		out, _, err := transform.Translate(m, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, `func 1:0
blk0: ()
	v1:i32 = load local[0]
	v2:ref = const 2
	v4:state = state {addr=1 base=0 ip=5 returns=1 stack=[v1, v2]}
	v3:ref = exec cont.new v2 state v4
	v9:state = state {addr=1 base=0 ip=6 returns=1 stack=[v1, v3 owned]}
	v5:i32, v6:i32, v7:ref, v8:i32 = call v1, v3 resume 2 tags 0x1 state v9
	br_table v8, blk3(), blk4()
blk1: (v10:i32, v11:ref) <-- (blk3)
	v12:state = state {addr=1 base=0 ip=14 returns=1 stack=[v10, v11 owned]}
	ref.release v11 state v12
	v13:state = state {addr=1 base=0 ip=15 returns=1 stack=[v10]}
	return v10 state v13
blk2: (v14:i32) <-- (blk4)
	v15:state = state {addr=1 base=0 ip=13 returns=1 stack=[v14]}
	return v14 state v15
blk3: () <-- (blk0)
	jump blk1(v6, v7)
blk4: () <-- (blk0)
	jump blk2(v5)
`, ssa.Format(out))
	})

	t.Run("suspends in line and continues with the values a resumption delivers", func(t *testing.T) {
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}}
		borrows := &types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI32()}}
		code := assemble(t, func(b *instr.Builder) {
			b.Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 2).Emit(instr.SUSPEND, 0).Emit(instr.I32_ADD).Emit(instr.RETURN)
		})
		m := transform.Module{Tags: []*types.Tag{yield}, Continuations: true}
		for _, fn := range []*types.Function{
			{Typ: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}, Code: code},
			{Typ: borrows, Code: code},
		} {
			out, _, err := transform.Translate(m, nil, 2, fn, 0)
			require.NoError(t, err)
			require.NoError(t, ssa.Verify(pass.NewManager(), out))
			require.Equal(t, `func 2:0
blk0: ()
	v1:i32 = const 1
	v2:i32 = const 2
	v3:state = state {addr=2 base=0 ip=10 returns=1 stack=[v1, v2]}
	v4:i32 = call v2 suspend tag 0 state v3
	v6:state = state {addr=2 base=0 ip=13 returns=1 stack=[v1, v4]}
	v5:i32 = int.add v1, v4 state v6
	v7:state = state {addr=2 base=0 ip=14 returns=1 stack=[v5]}
	return v5 state v7
`, ssa.Format(out))
		}
	})

	t.Run("falls back at a SUSPEND native code cannot hand over", func(t *testing.T) {
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		wide := &types.Tag{Name: "wide", Type: &types.FunctionType{Params: []types.Type{types.TypeI64()}}}
		i32 := &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}
		suspend := func(tag uint64, push instr.Opcode, operand uint64) []byte {
			return assemble(t, func(b *instr.Builder) {
				b.Emit(push, operand).Emit(instr.SUSPEND, tag).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
			})
		}
		for _, tt := range []struct {
			name          string
			fn            *types.Function
			continuations bool
		}{
			{"a tag with an i64 param", &types.Function{Typ: i32, Code: suspend(1, instr.I64_CONST, 1)}, true},
			{"a module with no continuation layout", &types.Function{Typ: i32, Code: suspend(0, instr.I32_CONST, 1)}, false},
			{"a closure", &types.Function{Typ: i32, Code: suspend(0, instr.I32_CONST, 1), Captures: []types.Type{types.TypeI32()}}, true},
		} {
			m := transform.Module{Tags: []*types.Tag{yield, wide}, Continuations: tt.continuations}
			out, _, err := transform.Translate(m, nil, 2, tt.fn, 0)
			if err != nil {
				require.ErrorIs(t, err, transform.ErrUnsupported, tt.name)
				continue
			}
			require.NoError(t, ssa.Verify(pass.NewManager(), out), tt.name)
			require.NotContains(t, ssa.Format(out), "suspend ", tt.name)
		}
	})

	t.Run("starts the body of a continuation whose suspensions no clause takes as a call its prompt passes them through", func(t *testing.T) {
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		other := &types.Tag{Name: "other", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		unary := &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}
		body := &types.Function{Typ: unary, Code: assemble(t, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.SUSPEND, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
		})}
		fn := &types.Function{
			Typ: unary,
			Code: assemble(t, func(b *instr.Builder) {
				got := b.Label()
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Resume([]uint64{0}, got).Emit(instr.RETURN)
				b.Bind(got).Emit(instr.DROP).Emit(instr.RETURN)
			})}
		m := transform.Module{
			Constants:     []types.Boxed{types.BoxRef(2)},
			Objects:       transform.Objects{2: {Function: body, Suspends: 2}},
			Tags:          []*types.Tag{yield, other},
			Continuations: true,
		}

		out, _, err := transform.Translate(m, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		text := ssa.Format(out)
		require.Contains(t, text, "resume 2 state")
		require.NotContains(t, text, " fallback\n")
	})

	t.Run("serves the RESUME of a body native code cannot run", func(t *testing.T) {
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		other := &types.Tag{Name: "other", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		unary := &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}
		plain := &types.Function{Typ: unary, Code: assemble(t, func(b *instr.Builder) { b.Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN) })}
		// borrows borrows its param, which a suspended frame must own, and
		// suspends the tag fn's clause takes.
		borrows := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI32()}}, Code: assemble(t, func(b *instr.Builder) {
			b.Emit(instr.I32_CONST, 1).Emit(instr.SUSPEND, 0).Emit(instr.RETURN)
		})}
		// fn returns its argument when it is zero, so it is never idle, and
		// otherwise resumes a fresh continuation over constant 0 with it.
		fn := &types.Function{
			Typ: unary,
			Code: assemble(t, func(b *instr.Builder) {
				run, got := b.Label(), b.Label()
				b.Emit(instr.LOCAL_GET, 0).BrIf(run).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
				b.Bind(run).Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Resume([]uint64{0}, got).Emit(instr.RETURN)
				b.Bind(got).Emit(instr.DROP).Emit(instr.RETURN)
			})}
		at := width(instr.LOCAL_GET, 0) + width(instr.BR_IF, 0) + width(instr.LOCAL_GET, 0) + width(instr.RETURN) +
			width(instr.LOCAL_GET, 0) + width(instr.CONST_GET, 0) + width(instr.CONT_NEW)
		for _, tt := range []struct {
			name          string
			body          transform.Object
			continuations bool
			profiles      transform.Profiles
		}{
			{"a body that suspends a tag its clause takes from a frame that borrows a param", transform.Object{Function: borrows, Suspends: 1}, true, nil},
			{"a module with no continuation layout", transform.Object{Function: plain}, false, nil},
			{"a RESUME a deopt refuted", transform.Object{Function: plain}, true, transform.Profiles{1: {Refuted: map[int]bool{at: true}}}},
		} {
			m := transform.Module{Constants: []types.Boxed{types.BoxRef(2)}, Objects: transform.Objects{2: tt.body}, Tags: []*types.Tag{yield, other}, Continuations: tt.continuations}
			out, _, err := transform.Translate(m, tt.profiles, 1, fn, 0)
			require.NoError(t, err, tt.name)
			require.NoError(t, ssa.Verify(pass.NewManager(), out), tt.name)
			text := ssa.Format(out)
			require.Contains(t, text, fmt.Sprintf("ip=%d returns=1 stack=", at), tt.name)
			require.Contains(t, text, "resume 0 tags 0x1 state", tt.name)
			require.NotContains(t, text, " fallback\n", tt.name)
		}
	})

	t.Run("resumes the handle a served RESUME's clause delivers with the tag's returns, not the body's params", func(t *testing.T) {
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		// borrows borrows both its params and suspends the tag fn's clause
		// takes, so fn's first RESUME is served.
		borrows := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeAny(), types.TypeAny()}, Returns: []types.Type{types.TypeI32()}}, Code: assemble(t, func(b *instr.Builder) {
			b.Emit(instr.I32_CONST, 1).Emit(instr.SUSPEND, 0).Emit(instr.I32_CONST, 2).Emit(instr.RETURN)
		})}
		// fn resumes a fresh continuation over constant 0 with two refs, drops
		// what it yields, and resumes the handle its clause delivers with no
		// clause.
		fn := &types.Function{
			Typ: &types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			Code: assemble(t, func(b *instr.Builder) {
				got := b.Label()
				b.Emit(instr.CONST_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Resume([]uint64{0}, got).Emit(instr.RETURN)
				b.Bind(got).Emit(instr.SWAP).Emit(instr.DROP).Resume(nil).Emit(instr.RETURN)
			})}
		m := transform.Module{
			Constants:     []types.Boxed{types.BoxRef(2)},
			Objects:       transform.Objects{2: {Function: borrows}},
			Tags:          []*types.Tag{yield},
			Continuations: true,
		}
		transform.MarkSuspends(m)

		out, _, err := transform.Translate(m, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, `func 1:0
blk0: ()
	v1:ref = const 2
	v2:ref = const 2
	v3:ref = const 2
	v5:state = state {addr=1 base=0 ip=9 returns=1 stack=[v1, v2, v3]}
	v4:ref = exec cont.new v3 state v5
	ref.retain v1
	ref.retain v2
	v10:state = state {addr=1 base=0 ip=10 returns=1 stack=[v1 owned, v2 owned, v4 owned]}
	v6:i32, v7:i32, v8:ref, v9:i32 = call v1, v2, v4 resume 0 tags 0x1 state v10
	br_table v9, blk4(), blk5()
blk1: (v11:i32, v12:ref) <-- (blk4)
	v14:state = state {addr=1 base=0 ip=20 returns=1 stack=[v12 owned]}
	v13:i32 = call v12 resume 0 state v14
	jump blk6()
blk2: (v15:i32) <-- (blk5)
	v16:state = state {addr=1 base=0 ip=17 returns=1 stack=[v15]}
	return v15 state v16
blk3: (v17:i32) <-- (blk6)
	v18:state = state {addr=1 base=0 ip=23 returns=1 stack=[v17]}
	return v17 state v18
blk4: () <-- (blk0)
	jump blk1(v7, v8)
blk5: () <-- (blk0)
	jump blk2(v6)
blk6: () <-- (blk1)
	jump blk3(v13)
`, ssa.Format(out))
	})

	t.Run("owns a global-backed value below a RESUME's operands, which the body may overwrite", func(t *testing.T) {
		body := &types.Function{
			Typ:  &types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			Code: assemble(t, func(b *instr.Builder) { b.Emit(instr.I32_CONST, 7).Emit(instr.RETURN) }),
		}
		fn := &types.Function{
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.GLOBAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Resume(nil)
			}),
		}
		m := transform.Module{
			Constants:     []types.Boxed{types.BoxRef(2)},
			Objects:       transform.Objects{2: {Function: body}},
			Globals:       []types.Type{types.TypeAny()},
			Continuations: true,
		}

		out, _, err := transform.Translate(m, nil, 0, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, `func 0:0
blk0: ()
	v1:ref = load global[0]
	v2:ref = const 2
	v4:state = state {addr=0 base=0 ip=6 returns=0 stack=[v1, v2]}
	v3:ref = exec cont.new v2 state v4
	ref.retain v1
	v6:state = state {addr=0 base=0 ip=7 returns=0 stack=[v1 owned, v3 owned]}
	v5:i32 = call v3 resume 2 state v6
	jump blk2()
blk1: (v7:ref, v8:i32) <-- (blk2)
	v9:state = state {addr=0 base=0 ip=10 returns=0 stack=[v7 owned, v8]}
	complete v7, v8 state v9
blk2: () <-- (blk0)
	jump blk1(v1, v5)
`, ssa.Format(out))
	})

	t.Run("gives a walker step its container's shape only when its tag takes the container's kinds", func(t *testing.T) {
		i32, i64 := types.TypeI32(), types.TypeI64()
		for _, tt := range []struct {
			name      string
			iter      instr.Opcode
			container types.Type
			params    []types.Type
			next      string
		}{
			{"a map walker of its key", instr.MAP_ITER, types.NewMapType(i32, i64), []types.Type{i32}, "next v4 map key i32 elem i64 state"},
			{"a map walker of its key and element", instr.MAP_ITER, types.NewMapType(i32, i64), []types.Type{i32, i64}, "next v4 map key i32 elem i64 state"},
			{"a map walker whose tag takes another key kind", instr.MAP_ITER, types.NewMapType(i32, i64), []types.Type{i64}, "next v4 state"},
			{"a map walker whose tag takes another element kind", instr.MAP_ITER, types.NewMapType(i32, i64), []types.Type{i32, i32}, "next v4 state"},
			{"an array walker of its element", instr.ARRAY_ITER, types.NewArrayType(i64), []types.Type{i64}, "next v4 kind i64 state"},
			{"an array walker of its index and element", instr.ARRAY_ITER, types.NewArrayType(i64), []types.Type{i32, i64}, "next v4 kind i64 state"},
			{"an array walker whose tag takes another element kind", instr.ARRAY_ITER, types.NewArrayType(i64), []types.Type{i32}, "next v4 state"},
			{"an array walker whose tag takes another index kind", instr.ARRAY_ITER, types.NewArrayType(i64), []types.Type{i64, i64}, "next v4 state"},
		} {
			tag := &types.Tag{Name: "item", Type: &types.FunctionType{Params: tt.params}}
			fn := &types.Function{
				Typ: &types.FunctionType{Params: []types.Type{tt.container}},
				Code: assemble(t, func(b *instr.Builder) {
					step, got, done := b.Label(), b.Label(), b.Label()
					b.Emit(instr.LOCAL_GET, 0).Emit(tt.iter, 0)
					b.Bind(step).Resume([]uint64{0}, got).Br(done)
					b.Bind(got)
					for range tt.params {
						b.Emit(instr.SWAP).Emit(instr.DROP)
					}
					b.Br(step)
					b.Bind(done).Emit(instr.RETURN)
				})}

			out, _, err := transform.Translate(transform.Module{Tags: []*types.Tag{tag}}, nil, 1, fn, 0)
			require.NoError(t, err, tt.name)
			require.Contains(t, ssa.Format(out), tt.next, tt.name)
		}
	})

	t.Run("falls back at a walker resume its facts do not prove", func(t *testing.T) {
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		other := &types.Tag{Name: "other", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		m := transform.Module{Tags: []*types.Tag{yield, other}}
		mapType := types.NewMapType(types.TypeI32(), types.TypeI32())
		// walk sums a map's keys: made emits the walker, step the resume.
		walk := func(made func(b *instr.Builder), step func(b *instr.Builder, got instr.Label)) *types.Function {
			return &types.Function{
				Typ:    &types.FunctionType{Params: []types.Type{mapType, types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
				Locals: []types.Type{types.TypeI32()},
				Code: assemble(t, func(b *instr.Builder) {
					loop, got, done := b.Label(), b.Label(), b.Label()
					made(b)
					b.Bind(loop)
					step(b, got)
					b.Br(done)
					b.Bind(got).Emit(instr.SWAP).Emit(instr.LOCAL_GET, 2).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2).Br(loop)
					b.Bind(done).Emit(instr.LOCAL_GET, 2).Emit(instr.RETURN)
				})}
		}
		iter := func(b *instr.Builder) { b.Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_ITER, 0) }
		resume := func(b *instr.Builder, got instr.Label) { b.Resume([]uint64{0}, got) }
		at := len(assemble(t, iter))
		for name, c := range map[string]struct {
			fn       *types.Function
			profiles transform.Profiles
		}{
			"at an offset a deopt refuted":        {walk(iter, resume), transform.Profiles{1: {Refuted: map[int]bool{at: true}}}},
			"whose clauses miss the walker's tag": {walk(iter, func(b *instr.Builder, got instr.Label) { b.Resume([]uint64{1}, got) }), nil},
			"of walkers of two tags joined": {walk(func(b *instr.Builder) {
				one, joined := b.Label(), b.Label()
				b.Emit(instr.LOCAL_GET, 1).BrIf(one)
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_ITER, 1).Br(joined)
				b.Bind(one)
				iter(b)
				b.Bind(joined)
			}, resume), nil},
		} {
			out, _, err := transform.Translate(m, c.profiles, 1, c.fn, 0)
			if err != nil {
				require.ErrorIs(t, err, transform.ErrUnsupported, name)
				continue
			}
			require.NoError(t, ssa.Verify(pass.NewManager(), out), name)
			require.NotContains(t, ssa.Format(out), "next", name)
		}
	})

	t.Run("serves a resume and a resume_throw of a continuation it knows the type of alone", func(t *testing.T) {
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		cont := types.NewContinuationType(&types.FunctionType{Returns: []types.Type{types.TypeI32()}})
		for _, tt := range []struct {
			name   string
			handle types.Type
			emit   func(b *instr.Builder, clause instr.Label)
			want   string
		}{
			{
				name:   "a resume",
				handle: cont,
				emit:   func(b *instr.Builder, clause instr.Label) { b.Emit(instr.LOCAL_GET, 0).Resume([]uint64{0}, clause) },
				want:   "v3:i32, v4:i32, v5:ref, v6:i32 = call v2 resume 0 tags 0x1 state v7\n\tbr_table v6, blk5(), blk6()\n",
			},
			{
				name:   "a resume_throw",
				handle: cont,
				emit: func(b *instr.Builder, clause instr.Label) {
					b.Emit(instr.REF_NULL).Emit(instr.LOCAL_GET, 0).ResumeThrow([]uint64{0}, clause)
				},
				want: "v4:i32, v5:i32, v6:ref, v7:i32 = call v2, v3 resume 0 tags 0x1 state v8\n\tbr_table v7, blk5(), blk6()\n",
			},
			{
				name:   "a resume of a handle of no known type",
				handle: types.TypeAny(),
				emit:   func(b *instr.Builder, clause instr.Label) { b.Emit(instr.LOCAL_GET, 0).Resume([]uint64{0}, clause) },
				want:   " fallback\n",
			},
		} {
			var at int
			drive := &types.Function{
				Typ: &types.FunctionType{Params: []types.Type{tt.handle, types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
				Code: assemble(t, func(b *instr.Builder) {
					resume, clause := b.Label(), b.Label()
					b.Emit(instr.LOCAL_GET, 1).BrIf(resume).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
					b.Bind(resume)
					tt.emit(b, clause)
					b.Emit(instr.RETURN)
					b.Bind(clause).Emit(instr.DROP).Emit(instr.RETURN)
				})}
			instr.ForEach(drive.Code, func(ip int, inst instr.Instruction) bool {
				at = ip
				return inst.Opcode() != instr.RESUME && inst.Opcode() != instr.RESUME_THROW
			})
			out, _, err := transform.Translate(transform.Module{Tags: []*types.Tag{yield}}, nil, 1, drive, 0)
			require.NoError(t, err, tt.name)
			require.NoError(t, ssa.Verify(pass.NewManager(), out), tt.name)
			require.Contains(t, ssa.Format(out), fmt.Sprintf("ip=%d returns=1 stack=", at), tt.name)
			require.Contains(t, ssa.Format(out), tt.want, tt.name)
			require.NotContains(t, ssa.Format(out), "next", tt.name)
		}
	})

	t.Run("serves the RESUME of a closure's continuation in a loop over the handle its clause delivers", func(t *testing.T) {
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		gen := &types.FunctionType{Returns: []types.Type{types.TypeI32()}}
		body := &types.Function{Typ: gen, Captures: []types.Type{types.TypeI32()}, Code: assemble(t, func(b *instr.Builder) {
			b.Emit(instr.UPVAL_GET, 0).Emit(instr.SUSPEND, 0).Emit(instr.UPVAL_GET, 0).Emit(instr.RETURN)
		})}
		// drive sums what a continuation over a closure of constant 0 yields
		// and returns.
		drive := &types.Function{
			Typ:    &types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			Locals: []types.Type{types.TypeI32()},
			Code: assemble(t, func(b *instr.Builder) {
				step, got := b.Label(), b.Label()
				b.Emit(instr.I32_CONST, 7).Emit(instr.CLOSURE_NEW, 0).Emit(instr.CONT_NEW)
				b.Bind(step).Resume([]uint64{0}, got).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.RETURN)
				b.Bind(got).Emit(instr.SWAP).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(step)
			})}
		m := transform.Module{
			Constants: []types.Boxed{types.BoxRef(2)},
			Objects:   transform.Objects{2: {Function: body}},
			Tags:      []*types.Tag{yield},
		}

		out, _, err := transform.Translate(m, nil, 1, drive, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		text := ssa.Format(out)
		require.Equal(t, 1, strings.Count(text, " resume 0 tags 0x1 state "), text)
		require.NotContains(t, text, " fallback\n")
	})

	t.Run("declines a continuation body", func(t *testing.T) {
		body := &types.Function{
			Typ: &types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.I32_CONST, 1).Emit(instr.SUSPEND, 0).Emit(instr.I32_CONST, 1).Emit(instr.RETURN)
			})}
		out, _, err := transform.Translate(transform.Module{}, nil, 1, body, 0)
		require.ErrorIs(t, err, transform.ErrUnsupported)
		require.Nil(t, out)
	})

	t.Run("translates a tee of a reference", func(t *testing.T) {
		fn := &types.Function{
			Typ:    &types.FunctionType{Returns: []types.Type{types.TypeAny()}},
			Locals: []types.Type{types.TypeAny()},
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.REF_NULL).Emit(instr.LOCAL_TEE, 0).Emit(instr.RETURN)
			})}

		out, _, err := transform.Translate(transform.Module{}, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NotNil(t, out)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
	})

	t.Run("guards an array load in a function that also calls", func(t *testing.T) {
		callee := &types.Function{Typ: &types.FunctionType{}}
		fn := &types.Function{
			Typ: &types.FunctionType{Params: []types.Type{types.NewArrayType(types.TypeI32())}, Returns: []types.Type{types.TypeI32()}},
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.CONST_GET, 0).Emit(instr.CALL).
					Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET).Emit(instr.RETURN)
			})}
		m := transform.Module{
			Constants: []types.Boxed{types.BoxRef(2)},
			Objects:   transform.Objects{2: {Function: callee}}}

		out, _, err := transform.Translate(m, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NotNil(t, out)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Contains(t, ssa.Format(out), "guard.shape")
	})

	t.Run("leaves an array load at a refuted guard site unguarded", func(t *testing.T) {
		load := instr.MustNew(instr.LOCAL_GET, 0)
		index := instr.MustNew(instr.I32_CONST, 0)
		fn := &types.Function{
			Typ: &types.FunctionType{Params: []types.Type{types.NewArrayType(types.TypeI32())}, Returns: []types.Type{types.TypeI32()}},
			Code: assemble(t, func(b *instr.Builder) {
				b.Append(load, index).Emit(instr.ARRAY_GET).Emit(instr.RETURN)
			})}
		profiles := transform.Profiles{1: {Refuted: map[int]bool{load.Width() + index.Width(): true}}}

		out, _, err := transform.Translate(transform.Module{}, profiles, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.NotContains(t, ssa.Format(out), "guard.shape")
		require.Contains(t, ssa.Format(out), "array.get")
	})

	t.Run("gives a slice the type of its source, a param or a constant", func(t *testing.T) {
		array := types.NewArrayType(types.TypeI32())
		module := transform.Module{Constants: []types.Boxed{types.BoxRef(2)}, Objects: transform.Objects{2: {Type: array}}}
		for _, source := range []instr.Instruction{instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CONST_GET, 0)} {
			fn := &types.Function{
				Typ: &types.FunctionType{Params: []types.Type{array}, Returns: []types.Type{types.TypeI32()}},
				Code: instr.Marshal([]instr.Instruction{source, instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2),
					instr.MustNew(instr.ARRAY_SLICE), instr.MustNew(instr.ARRAY_LEN), instr.MustNew(instr.RETURN)}),
			}

			out, _, err := transform.Translate(module, nil, 1, fn, 0)
			require.NoError(t, err)
			require.NoError(t, ssa.Verify(pass.NewManager(), out))
			// One for the source, one for the slice that array.len reads.
			require.Equal(t, 2, strings.Count(ssa.Format(out), "guard.shape"))
		}
	})

	t.Run("guards an array load through a declared element kind", func(t *testing.T) {
		fn := &types.Function{
			Typ:    &types.FunctionType{Params: []types.Type{types.NewArrayType(types.TypeI32())}, Returns: []types.Type{types.TypeI32()}},
			Locals: []types.Type{types.TypeI32()},
			Code: assemble(t, func(b *instr.Builder) {
				header, done := b.Label(), b.Label()
				b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1)
				b.Bind(header)
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.ARRAY_LEN).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_LE_S).BrIf(done)
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.ARRAY_GET)
				b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
				b.Br(header)
				b.Bind(done).Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
			})}

		out, _, err := transform.Translate(transform.Module{}, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))

		require.Equal(t, `func 1:0
blk0: ()
	v1:i32 = const 0
	v2:state = state {addr=1 base=0 ip=5 returns=1 stack=[v1]}
	store local[1], v1 state v2
	jump blk1()
blk1: () <-- (blk0, blk3)
	v3:ref = load local[0]
	v5:state = state {addr=1 base=0 ip=9 returns=1 stack=[v3]}
	v4:ref = guard.shape v3 kind i32 state v5
	v6:i32 = array.len v4 state v5
	v7:i32 = load local[1]
	v9:state = state {addr=1 base=0 ip=12 returns=1 stack=[v6, v7]}
	v8:i1 = int.cmp sle v6, v7 state v9
	brif v8, blk2(), blk3()
blk2: () <-- (blk1)
	v10:i32 = load local[1]
	v11:state = state {addr=1 base=0 ip=31 returns=1 stack=[v10]}
	return v10 state v11
blk3: () <-- (blk1)
	v12:ref = load local[0]
	v13:i32 = load local[1]
	v15:state = state {addr=1 base=0 ip=20 returns=1 stack=[v12, v13]}
	v14:ref = guard.shape v12 kind i32 state v15
	v16:i32 = array.get v14, v13 state v15
	v17:i32 = load local[1]
	v19:state = state {addr=1 base=0 ip=23 returns=1 stack=[v16, v17]}
	v18:i32 = int.add v16, v17 state v19
	v20:state = state {addr=1 base=0 ip=24 returns=1 stack=[v18]}
	store local[1], v18 state v20
	jump blk1()
`, ssa.Format(out))
	})

	t.Run("guards an array store through the shape the stored value's own kind names", func(t *testing.T) {
		fn := &types.Function{
			Typ: &types.FunctionType{Params: []types.Type{types.NewArrayType(types.TypeI32())}},
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, 5).Emit(instr.ARRAY_SET).Emit(instr.RETURN)
			})}

		out, _, err := transform.Translate(transform.Module{}, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))

		require.Equal(t, `func 1:0
blk0: ()
	v1:ref = load local[0]
	v2:i32 = const 0
	v3:i32 = const 5
	v5:state = state {addr=1 base=0 ip=12 returns=0 stack=[v1, v2, v3]}
	v4:ref = guard.shape v1 kind i32 state v5
	array.set v4, v2, v3 kind i32 state v5
	v6:state = state {addr=1 base=0 ip=13 returns=0 stack=[]}
	return state v6
`, ssa.Format(out))
	})

	t.Run("guards an array store of an i32 value through a declared i1 element kind", func(t *testing.T) {
		fn := &types.Function{
			Typ: &types.FunctionType{Params: []types.Type{types.NewArrayType(types.TypeI1())}},
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_SET).Emit(instr.RETURN)
			})}

		out, _, err := transform.Translate(transform.Module{}, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))

		require.Equal(t, `func 1:0
blk0: ()
	v1:ref = load local[0]
	v2:i32 = const 0
	v3:i32 = const 1
	v5:state = state {addr=1 base=0 ip=12 returns=0 stack=[v1, v2, v3]}
	v4:ref = guard.shape v1 kind i1 state v5
	array.set v4, v2, v3 kind i1 state v5
	v6:state = state {addr=1 base=0 ip=13 returns=0 stack=[]}
	return state v6
`, ssa.Format(out))
	})

	t.Run("guards an array load through a constant cell's resolved element type", func(t *testing.T) {
		fn := &types.Function{
			Typ: &types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.CONST_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET).Emit(instr.RETURN)
			})}
		m := transform.Module{
			Constants: []types.Boxed{types.BoxRef(2)},
			Objects:   transform.Objects{2: {Type: types.NewArrayType(types.TypeI32())}}}

		out, _, err := transform.Translate(m, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NotNil(t, out)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Contains(t, ssa.Format(out), "guard.shape")
	})

	t.Run("attaches array.new_default's declared element type to its result", func(t *testing.T) {
		fn := &types.Function{
			Typ: &types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.I32_CONST, 4).Emit(instr.ARRAY_NEW_DEFAULT, 0).
					Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET).Emit(instr.RETURN)
			})}
		m := transform.Module{Types: []types.Type{types.NewArrayType(types.TypeI32())}}

		out, _, err := transform.Translate(m, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NotNil(t, out)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Contains(t, ssa.Format(out), "guard.shape")
	})

	t.Run("attaches ref.test and ref.cast's checked type and its kind", func(t *testing.T) {
		fn := &types.Function{
			Typ: &types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI1()}},
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, 1).Emit(instr.DROP).
					Emit(instr.LOCAL_GET, 0).Emit(instr.REF_TEST, 0).Emit(instr.RETURN)
			})}
		m := transform.Module{Types: []types.Type{types.TypeI64(), types.TypeF32()}}

		out, _, err := transform.Translate(m, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NotNil(t, out)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))

		shapes := map[ssa.Op]ssa.Shape{}
		for b := range out.Len() {
			for _, o := range out.Block(b).Operations {
				if o.Op == ssa.OpRefTest || o.Op == ssa.OpRefCast {
					shapes[o.Op] = o.Shape
				}
			}
		}
		require.Equal(t, map[ssa.Op]ssa.Shape{
			ssa.OpRefTest: {Elem: types.KindI64},
			ssa.OpRefCast: {Elem: types.KindF32, Index: 1},
		}, shapes)
	})

	t.Run("types a scalar ref.cast by its named type so checked i64 arithmetic over any locals translates", func(t *testing.T) {
		fn := &types.Function{
			Typ: &types.FunctionType{Params: []types.Type{types.TypeAny(), types.TypeAny()}, Returns: []types.Type{types.TypeI64()}},
			Code: assemble(t, func(b *instr.Builder) {
				over := b.Label()
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.REF_CAST, 0).
					Emit(instr.I64_ADD_OVF_S).BrIf(over).Emit(instr.RETURN)
				b.Bind(over).Emit(instr.DROP).Emit(instr.I64_CONST, 0).Emit(instr.RETURN)
			})}
		m := transform.Module{Types: []types.Type{types.TypeI64()}}

		out, _, err := transform.Translate(m, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NotNil(t, out)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))

		var casts []ssa.Type
		for b := range out.Len() {
			for _, o := range out.Block(b).Operations {
				if o.Op == ssa.OpRefCast {
					casts = append(casts, out.Type(o.Results[0]))
				}
			}
		}
		require.Equal(t, []ssa.Type{ssa.TypeI64, ssa.TypeI64}, casts)
	})

	t.Run("names the representation a reference type admits in the shape of its test", func(t *testing.T) {
		structure := types.NewStructType(types.NewStructField(types.TypeI32()))
		array, mapping, signature := types.NewArrayType(types.TypeAny()), types.NewMapType(types.TypeI32(), types.TypeI64()), &types.FunctionType{}
		m := transform.Module{Types: []types.Type{structure, array, mapping, signature, types.TypeString(), types.TypeError(), types.TypeAny()}}
		fn := &types.Function{
			Typ: &types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI1()}},
			Code: assemble(t, func(b *instr.Builder) {
				for index := range m.Types {
					b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_TEST, uint64(index)).Emit(instr.DROP)
				}
				b.Emit(instr.I32_CONST, 1).Emit(instr.RETURN)
			})}

		out, _, err := transform.Translate(m, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))

		var forms []ssa.Form
		var key types.Kind
		for b := range out.Len() {
			for _, o := range out.Block(b).Operations {
				if o.Op == ssa.OpRefTest {
					forms = append(forms, o.Shape.Form)
					if o.Shape.Form == ssa.FormMap {
						key = o.Shape.Key
					}
				}
			}
		}
		require.Equal(t, []ssa.Form{ssa.FormStruct, ssa.FormArray, ssa.FormMap, ssa.FormSignature, ssa.FormString, ssa.FormError, ssa.FormAny}, forms)
		require.Equal(t, types.KindI32, key)
	})

	t.Run("boxes a scalar that joins a reference at a block param", func(t *testing.T) {
		callee := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeAny(), types.TypeAny()}, Returns: []types.Type{types.TypeAny()}}}
		fn := &types.Function{
			Typ: &types.FunctionType{Params: []types.Type{types.TypeAny(), types.TypeAny()}, Returns: []types.Type{types.TypeAny()}},
			Code: assemble(t, func(b *instr.Builder) {
				slow, over, join := b.Label(), b.Label(), b.Label()
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_TEST, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.REF_TEST, 0).
					Emit(instr.I32_AND).Emit(instr.I32_EQZ).BrIf(slow)
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.REF_CAST, 0).
					Emit(instr.I64_ADD_OVF_S).BrIf(over).Br(join)
				b.Bind(over).Emit(instr.DROP)
				b.Bind(slow).Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
				b.Bind(join).Emit(instr.RETURN)
			})}
		m := transform.Module{
			Types:     []types.Type{types.TypeI64()},
			Constants: []types.Boxed{types.BoxRef(2)},
			Objects:   transform.Objects{2: {Function: callee}}}

		out, _, err := transform.Translate(m, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NotNil(t, out)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))

		var boxes []ssa.Value
		for b := range out.Len() {
			for _, o := range out.Block(b).Operations {
				if o.Op == ssa.OpBox {
					require.Equal(t, ssa.TypeI64, out.Type(o.Args[0]))
					require.Equal(t, ssa.TypeRef, out.Type(o.Results[0]))
					boxes = append(boxes, o.Results[0])
				}
			}
		}
		require.Len(t, boxes, 1)

		var joins int
		for b := range out.Len() {
			for _, p := range out.Block(b).Params {
				if out.Type(p) == ssa.TypeRef && len(out.Pred(b)) == 2 {
					joins++
				}
			}
		}
		require.Equal(t, 1, joins)
	})

	t.Run("boxes both incoming values when different scalar kinds join", func(t *testing.T) {
		fn := &types.Function{
			Typ: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeAny()}},
			Code: assemble(t, func(b *instr.Builder) {
				floating, join := b.Label(), b.Label()
				b.Emit(instr.LOCAL_GET, 0).BrIf(floating)
				b.Emit(instr.I32_CONST, 42).Br(join)
				b.Bind(floating).Emit(instr.F64_CONST, math.Float64bits(2.5))
				b.Bind(join).Emit(instr.RETURN)
			}),
		}
		out, _, err := transform.Translate(transform.Module{}, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))

		var incoming []ssa.Type
		for id := range out.Len() {
			block := out.Block(id)
			for _, op := range block.Operations {
				if op.Op != ssa.OpBox {
					continue
				}
				incoming = append(incoming, out.Type(op.Args[0]))
				require.Len(t, block.Terminator.Edges, 1)
				edge := block.Terminator.Edges[0]
				require.Equal(t, op.Results, edge.Args)
				params := out.Block(edge.Block).Params
				require.Len(t, params, 1)
				require.Equal(t, ssa.TypeRef, out.Type(params[0]))
			}
		}
		require.ElementsMatch(t, []ssa.Type{ssa.TypeI32, ssa.TypeF64}, incoming)
	})

	t.Run("boxes fall-through scalars at the span's end, each state holding the boxes before it", func(t *testing.T) {
		fn := &types.Function{
			Typ: &types.FunctionType{Params: []types.Type{types.TypeAny(), types.TypeAny()}, Returns: []types.Type{types.TypeAny()}},
			Code: assemble(t, func(b *instr.Builder) {
				fast, join := b.Label(), b.Label()
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_TEST, 0).BrIf(fast)
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Br(join)
				b.Bind(fast).Emit(instr.I64_CONST, 1<<60).Emit(instr.I64_CONST, 1<<61)
				b.Bind(join).Emit(instr.DROP).Emit(instr.RETURN)
			})}
		m := transform.Module{Types: []types.Type{types.TypeI64()}}

		out, _, err := transform.Translate(m, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))

		states := map[ssa.Value]ssa.Frame{}
		var boxes []ssa.Operation
		for b := range out.Len() {
			for _, o := range out.Block(b).Operations {
				switch o.Op {
				case ssa.OpState:
					states[o.Results[0]] = o.Frames[0]
				case ssa.OpBox:
					boxes = append(boxes, o)
				}
			}
		}
		require.Len(t, boxes, 2)
		for _, box := range boxes {
			require.Equal(t, instr.DROP, instr.Instruction(fn.Code[states[box.State].IP:]).Opcode())
		}
		second := states[boxes[1].State].Stack
		require.Equal(t, ssa.Operand{Value: boxes[0].Results[0], Owned: true}, second[0])
	})

	t.Run("guards a []any array store through the container's element kind, not the stored value's own", func(t *testing.T) {
		fn := &types.Function{
			Typ: &types.FunctionType{},
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.I32_CONST, 4).Emit(instr.ARRAY_NEW_DEFAULT, 0).
					Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, 5).Emit(instr.ARRAY_SET).Emit(instr.RETURN)
			})}
		m := transform.Module{Types: []types.Type{types.NewArrayType(types.TypeAny())}}

		out, _, err := transform.Translate(m, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NotNil(t, out)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Contains(t, ssa.Format(out), "kind ref")
	})

	t.Run("boxes an i64 before the store into a []any array, whose trap then holds the box", func(t *testing.T) {
		fn := &types.Function{
			Typ: &types.FunctionType{},
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.I32_CONST, 4).Emit(instr.ARRAY_NEW_DEFAULT, 0).
					Emit(instr.I32_CONST, 0).Emit(instr.I64_CONST, 1<<60).Emit(instr.ARRAY_SET).Emit(instr.RETURN)
			})}
		m := transform.Module{Types: []types.Type{types.NewArrayType(types.TypeAny())}}

		out, _, err := transform.Translate(m, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))

		states := map[ssa.Value]ssa.Frame{}
		var box, set ssa.Operation
		for _, o := range out.Block(0).Operations {
			switch o.Op {
			case ssa.OpState:
				states[o.Results[0]] = o.Frames[0]
			case ssa.OpBox:
				box = o
			case ssa.OpArraySet:
				set = o
			}
		}
		require.Len(t, box.Results, 1)
		require.Equal(t, box.Results[0], set.Args[2])
		require.Equal(t, ssa.Operand{Value: box.Args[0]}, states[box.State].Stack[2])
		require.Equal(t, ssa.Operand{Value: box.Results[0], Owned: true}, states[set.State].Stack[2])
	})

	t.Run("names the kind of the place a scalar is written to, a reference where a deopt refuted it", func(t *testing.T) {
		record := types.NewStructType(types.NewStructField(types.TypeAny()))
		unknown := func(b *instr.Builder) { b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0) }
		for _, tt := range []struct {
			name    string
			emit    func(b *instr.Builder)
			refuted bool
			op      ssa.Op
			want    types.Kind
		}{
			{"an any local", func(b *instr.Builder) { b.Emit(instr.I32_CONST, 5).Emit(instr.LOCAL_SET, 0) }, false, ssa.OpStore, types.KindRef},
			{"an i32 local", func(b *instr.Builder) { b.Emit(instr.I32_CONST, 5).Emit(instr.LOCAL_SET, 1) }, false, ssa.OpStore, types.KindI32},
			{"an any field", func(b *instr.Builder) {
				b.Emit(instr.STRUCT_NEW_DEFAULT, 0).Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, 5).Emit(instr.STRUCT_SET)
			}, false, ssa.OpStructSet, types.KindRef},
			{"a field of an unknown struct", func(b *instr.Builder) { unknown(b); b.Emit(instr.I32_CONST, 5).Emit(instr.STRUCT_SET) }, false, ssa.OpStructSet, types.KindI32},
			{"a field of a refuted struct", func(b *instr.Builder) { unknown(b); b.Emit(instr.I32_CONST, 5).Emit(instr.STRUCT_SET) }, true, ssa.OpStructSet, types.KindRef},
			{"an element of an unknown array", func(b *instr.Builder) { unknown(b); b.Emit(instr.I32_CONST, 5).Emit(instr.ARRAY_SET) }, false, ssa.OpArraySet, types.KindI32},
			{"an element of a refuted array", func(b *instr.Builder) { unknown(b); b.Emit(instr.I32_CONST, 5).Emit(instr.ARRAY_SET) }, true, ssa.OpArraySet, types.KindRef},
		} {
			code := assemble(t, tt.emit)
			fn := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeAny(), types.TypeI32()}}, Code: append(code, byte(instr.RETURN))}
			profiles := transform.Profiles{1: {Refuted: map[int]bool{len(code) - 1: tt.refuted}}}

			out, _, err := transform.Translate(transform.Module{Types: []types.Type{record}}, profiles, 1, fn, 0)
			require.NoError(t, err, tt.name)
			require.NoError(t, ssa.Verify(pass.NewManager(), out), tt.name)

			var kinds []types.Kind
			for _, o := range out.Block(0).Operations {
				if o.Op == tt.op {
					kinds = append(kinds, o.Shape.Elem)
				}
			}
			require.Equal(t, []types.Kind{tt.want}, kinds, tt.name)
		}
	})

	t.Run("guards a struct store of a constant field through its declared type and the field's kind", func(t *testing.T) {
		record := types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeI1()))
		fn := &types.Function{
			Typ: &types.FunctionType{},
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, 0).Emit(instr.STRUCT_NEW, 0).
					Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 5).Emit(instr.STRUCT_SET).Emit(instr.RETURN)
			})}

		out, _, err := transform.Translate(transform.Module{Types: []types.Type{record}}, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))

		shapes := map[ssa.Op]ssa.Shape{}
		for _, op := range out.Block(0).Operations {
			if op.Op == ssa.OpGuardShape || op.Op == ssa.OpStructSet {
				shapes[op.Op] = op.Shape
			}
		}
		typ := uintptr(unsafe.Pointer(record))
		require.Equal(t, map[ssa.Op]ssa.Shape{
			ssa.OpGuardShape: {Form: ssa.FormStruct, Type: typ},
			ssa.OpStructSet:  {Form: ssa.FormStruct, Type: typ, Elem: types.KindI1},
		}, shapes)
	})

	t.Run("guards a struct store of a dynamic field through a generic struct shape", func(t *testing.T) {
		record := types.NewStructType(types.NewStructField(types.TypeI32()))
		fn := &types.Function{
			Typ: &types.FunctionType{Params: []types.Type{types.TypeI32()}},
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.I32_CONST, 0).Emit(instr.STRUCT_NEW, 0).
					Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 5).Emit(instr.STRUCT_SET).Emit(instr.RETURN)
			})}

		out, _, err := transform.Translate(transform.Module{Types: []types.Type{record}}, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))

		require.Equal(t, fmt.Sprintf(`func 1:0
blk0: ()
	v1:i32 = const 0
	v3:state = state {addr=1 base=0 ip=5 returns=0 stack=[v1]}
	v2:ref = exec struct.new v1 struct type %#x state v3
	v4:i32 = load local[0]
	v5:i32 = const 5
	v7:state = state {addr=1 base=0 ip=15 returns=0 stack=[v2 owned, v4, v5]}
	v6:ref = guard.shape v2 struct type 0x0 state v7
	struct.set v6, v4, v5 state v7
	ref.release v6 state v7
	v8:state = state {addr=1 base=0 ip=16 returns=0 stack=[]}
	return state v8
`, uintptr(unsafe.Pointer(record))), ssa.Format(out))
	})

	t.Run("reads a struct field through a constant cell's resolved record", func(t *testing.T) {
		record := types.NewStructType(types.NewStructField(types.TypeF64()))
		fn := &types.Function{
			Typ: &types.FunctionType{Returns: []types.Type{types.TypeF64()}},
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.CONST_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.STRUCT_GET).Emit(instr.RETURN)
			})}
		m := transform.Module{
			Constants: []types.Boxed{types.BoxRef(2)},
			Objects:   transform.Objects{2: {Type: record}}}

		out, _, err := transform.Translate(m, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Contains(t, ssa.Format(out), "v3:ref = guard.shape v1 struct type ")
		require.Contains(t, ssa.Format(out), "f64 = struct.get v3, v2")
	})

	t.Run("ends a tail call by leaving native execution", func(t *testing.T) {
		callee := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}}
		fn := &types.Function{
			Typ: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
			Code: assemble(t, func(b *instr.Builder) {
				call := b.Label()
				b.Emit(instr.LOCAL_GET, 0).BrIf(call).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
				b.Bind(call).Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.RETURN_CALL)
			})}
		m := transform.Module{
			Constants: []types.Boxed{types.BoxRef(2)},
			Objects:   transform.Objects{2: {Function: callee}}}

		out, _, err := transform.Translate(m, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, `func 1:0
blk0: ()
	v1:i32 = load local[0]
	brif v1, blk1(), blk2()
blk1: () <-- (blk0)
	v2:i32 = load local[0]
	v3:ref = const 2
	ref.retain v3
	v4:state = state {addr=1 base=0 ip=16 returns=1 stack=[v2, v3 owned]}
	exit state v4 fallback
blk2: () <-- (blk0)
	v5:i32 = const 0
	v6:state = state {addr=1 base=0 ip=10 returns=1 stack=[v5]}
	return v5 state v6
`, ssa.Format(out))
	})

	t.Run("loops a self tail call", func(t *testing.T) {
		fn := &types.Function{
			Typ:    &types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
			Locals: []types.Type{types.TypeAny()},
			Code: assemble(t, func(b *instr.Builder) {
				base := b.Label()
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.I32_EQ).BrIf(base)
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB)
				b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD)
				b.Emit(instr.CONST_GET, 0).Emit(instr.RETURN_CALL)
				b.Bind(base).Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
			})}
		m := transform.Module{
			Constants: []types.Boxed{types.BoxRef(1)},
			Objects:   transform.Objects{1: {Function: fn}}}

		out, _, err := transform.Translate(m, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, `func 1:0
blk0: ()
	jump blk1()
blk1: () <-- (blk0, blk3)
	v1:i32 = load local[0]
	v2:i32 = const 0
	v3:state = state {addr=1 base=0 ip=7 returns=1 stack=[v1, v2]}
	v4:i1 = int.cmp eq v1, v2 state v3
	brif v4, blk2(), blk3()
blk2: () <-- (blk1)
	v16:i32 = load local[1]
	v17:state = state {addr=1 base=0 ip=30 returns=1 stack=[v16]}
	return v16 state v17
blk3: () <-- (blk1)
	v5:i32 = load local[0]
	v6:i32 = const 1
	v7:state = state {addr=1 base=0 ip=18 returns=1 stack=[v5, v6]}
	v8:i32 = int.sub v5, v6 state v7
	v9:i32 = load local[1]
	v10:i32 = load local[0]
	v11:state = state {addr=1 base=0 ip=23 returns=1 stack=[v8, v9, v10]}
	v12:i32 = int.add v9, v10 state v11
	v13:ref = const 1
	v14:state = state {addr=1 base=0 ip=27 returns=1 stack=[v8, v12, v13]}
	store local[1], v12 state v14
	store local[0], v8 state v14
	v15:ref = const 0
	store local[2], v15 state v14
	jump blk1()
`, ssa.Format(out))
	})

	t.Run("translates static tail calls between functions as one unit", func(t *testing.T) {
		ping, pong := pingPong(t)
		m := transform.Module{
			Constants: []types.Boxed{types.BoxRef(1), types.BoxRef(2)},
			Objects:   transform.Objects{1: {Function: ping}, 2: {Function: pong}}}

		out, members, err := transform.Translate(m, nil, 1, ping, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, []int{1, 2}, members)
		require.Equal(t, `func 1:0
blk0: ()
	jump blk1()
blk1: () <-- (blk0, blk6)
	v1:i32 = load local[0]
	v2:i32 = const 0
	v3:state = state {addr=1 base=0 ip=7 returns=1 stack=[v1, v2]}
	v4:i1 = int.cmp eq v1, v2 state v3
	brif v4, blk2(), blk3()
blk2: () <-- (blk1)
	v33:i32 = load local[1]
	v34:state = state {addr=1 base=0 ip=30 returns=1 stack=[v33]}
	return v33 state v34
blk3: () <-- (blk1)
	v5:i32 = load local[0]
	v6:i32 = const 1
	v7:state = state {addr=1 base=0 ip=18 returns=1 stack=[v5, v6]}
	v8:i32 = int.sub v5, v6 state v7
	v9:i32 = load local[1]
	v10:i32 = load local[0]
	v11:state = state {addr=1 base=0 ip=23 returns=1 stack=[v8, v9, v10]}
	v12:i32 = int.add v9, v10 state v11
	v13:ref = const 2
	v14:state = state {addr=1 base=0 ip=27 returns=1 stack=[v8, v12, v13]}
	store local[1], v12 state v14
	store local[0], v8 state v14
	v15:ref = const 0
	store local[2], v15 state v14
	jump blk4()
blk4: () <-- (blk3)
	v16:i32 = load local[0]
	v17:i32 = const 0
	v18:state = state {addr=2 base=0 ip=7 returns=1 stack=[v16, v17]}
	v19:i1 = int.cmp eq v16, v17 state v18
	brif v19, blk5(), blk6()
blk5: () <-- (blk4)
	v31:i32 = load local[1]
	v32:state = state {addr=2 base=0 ip=30 returns=1 stack=[v31]}
	return v31 state v32
blk6: () <-- (blk4)
	v20:i32 = load local[0]
	v21:i32 = const 1
	v22:state = state {addr=2 base=0 ip=18 returns=1 stack=[v20, v21]}
	v23:i32 = int.sub v20, v21 state v22
	v24:i32 = load local[1]
	v25:i32 = load local[0]
	v26:state = state {addr=2 base=0 ip=23 returns=1 stack=[v23, v24, v25]}
	v27:i32 = int.add v24, v25 state v26
	v28:ref = const 1
	v29:state = state {addr=2 base=0 ip=27 returns=1 stack=[v23, v27, v28]}
	store local[1], v27 state v29
	store local[0], v23 state v29
	v30:ref = const 0
	store local[2], v30 state v29
	jump blk1()
`, ssa.Format(out))
	})

	for _, tt := range []struct {
		name    string
		module  transform.Module // its root is the function at address 1
		members []int
		has     string
		lacks   string
	}{
		{name: "exits a tail call to a target with another local", module: tailPair(t, func(_, target *types.Function) { target.Locals = []types.Type{types.TypeI32()} }), members: []int{1}, has: "exit state", lacks: "addr=2 "},
		{name: "exits a tail call to a target with another return", module: tailPair(t, func(_, target *types.Function) { target.Typ.Returns = []types.Type{types.TypeI64()} }), members: []int{1}, has: "exit state", lacks: "addr=2 "},
		{name: "exits a tail call to a target with captures", module: tailPair(t, func(_, target *types.Function) { target.Captures = []types.Type{types.TypeI32()} }), members: []int{1}, has: "exit state", lacks: "addr=2 "},
		{name: "exits a tail call to a target with handlers", module: tailPair(t, func(_, target *types.Function) { target.Handlers = []instr.Handler{{Start: 0, End: 1, Catch: 1}} }), members: []int{1}, has: "exit state", lacks: "addr=2 "},
		{name: "exits a tail call to a target with no code", module: tailPair(t, func(_, target *types.Function) { target.Code = nil }), members: []int{1}, has: "exit state", lacks: "addr=2 "},
		{name: "exits a tail call to a target with another parameter count", module: tailPair(t, func(_, target *types.Function) {
			target.Typ.Params, target.Locals = target.Typ.Params[:1], []types.Type{types.TypeI32(), types.TypeAny()}
		}), members: []int{1}, has: "exit state", lacks: "addr=2 "},
		{name: "exits a tail call to a target with a continuation body", module: tailPair(t, func(_, target *types.Function) {
			target.Code = assemble(t, func(b *instr.Builder) { b.Emit(instr.SUSPEND, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN) })
		}), members: []int{1}, has: "exit state", lacks: "addr=2 "},
		{name: "admits a tail target its own facts prove, however the constant reached the stack", module: tailPair(t, func(ping, _ *types.Function) {
			ping.Code = assemble(t, func(b *instr.Builder) {
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.CONST_GET, 1).Emit(instr.DUP).Emit(instr.DROP).Emit(instr.RETURN_CALL)
			})
		}), members: []int{1, 2}, has: "addr=2 "},
		{name: "admits a tail target that falls back at its own tail call through a slot", module: tailPair(t, func(_, pong *types.Function) {
			pong.Code = assemble(t, func(b *instr.Builder) {
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 2).Emit(instr.RETURN_CALL)
			})
		}), members: []int{1, 2}, has: "exit state"},
		{name: "admits a tail target that translates only as a fallback exit", module: tailPair(t, func(_, pong *types.Function) {
			pong.Code = assemble(t, func(b *instr.Builder) {
				b.Emit(instr.REF_NULL).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET).Emit(instr.DROP)
				b.Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
			})
		}), members: []int{1, 2}, has: "exit state"},
		{name: "exits every tail call when a slot is i64", module: tailPair(t, func(ping, pong *types.Function) {
			ping.Locals = append(ping.Locals, types.TypeI64())
			pong.Locals = append(pong.Locals, types.TypeI64())
		}), members: []int{1}, has: "exit state"},
		{name: "exits a tail call whose frame it cannot reuse", module: wideTailModule(t), members: []int{1}, has: "exit state"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out, members, err := transform.Translate(tt.module, nil, 1, tt.module.Objects[1].Function, 0)

			require.NoError(t, err)
			require.NoError(t, ssa.Verify(pass.NewManager(), out))
			require.Equal(t, tt.members, members)
			require.Contains(t, ssa.Format(out), tt.has)
			if tt.lacks != "" {
				require.NotContains(t, ssa.Format(out), tt.lacks)
			}
		})
	}

	t.Run("reads each member's own feedback at its own offsets", func(t *testing.T) {
		build := func(other uint64) *types.Function {
			return &types.Function{
				Typ: &types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeAny()}, Returns: []types.Type{types.TypeI32()}},
				Code: assemble(t, func(b *instr.Builder) {
					b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.CALL).Emit(instr.DROP)
					b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.CONST_GET, other).Emit(instr.RETURN_CALL)
				})}
		}
		ping, pong := build(1), build(0)
		callee := func() *types.Function {
			return &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}}
		}
		m := transform.Module{
			Constants: []types.Boxed{types.BoxRef(1), types.BoxRef(2)},
			Objects:   transform.Objects{1: {Function: ping}, 2: {Function: pong}, 3: {Function: callee()}, 4: {Function: callee()}}}
		at := calls(ping.Code)[0]
		profiles := transform.Profiles{
			1: {Callees: map[int]transform.Callee{at: {Function: 3}}},
			2: {Callees: map[int]transform.Callee{at: {Function: 4}}},
		}

		out, members, err := transform.Translate(m, profiles, 1, ping, 0)
		require.NoError(t, err)
		require.NotNil(t, out)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, []int{1, 2}, members)
		text := ssa.Format(out)
		require.Contains(t, text, "ref = const 3\n")
		require.Contains(t, text, "ref = const 4\n")
		require.Equal(t, 2, strings.Count(text, "guard.value"))
	})

	t.Run("exits a tail call that would grow the members past four functions", func(t *testing.T) {
		fns := make([]*types.Function, 5)
		objects := transform.Objects{}
		var constants []types.Boxed
		for i := range fns {
			next := (i + 1) % len(fns)
			fns[i] = &types.Function{
				Typ: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
				Code: assemble(t, func(b *instr.Builder) {
					call := b.Label()
					b.Emit(instr.LOCAL_GET, 0).BrIf(call).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
					b.Bind(call).Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, uint64(next)).Emit(instr.RETURN_CALL)
				})}
			objects[i+1] = transform.Object{Function: fns[i]}
			constants = append(constants, types.BoxRef(i+1))
		}

		out, _, err := transform.Translate(transform.Module{Constants: constants, Objects: objects}, nil, 1, fns[0], 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		text := ssa.Format(out)
		require.Equal(t, 1, strings.Count(text, "exit state"))
		require.Contains(t, text, "addr=4 ")
		require.NotContains(t, text, "addr=5 ")
	})

	t.Run("speculates a dynamic callee its feedback observed", func(t *testing.T) {
		fn, ips := indirectRecursiveFib(t)
		m := transform.Module{
			Constants: []types.Boxed{types.BoxRef(1)},
			Objects:   transform.Objects{1: {Function: fn}},
		}
		profiles := transform.Profiles{1: {Callees: map[int]transform.Callee{ips[0]: {Function: 1}, ips[1]: {Function: 1}}}}

		out, _, err := transform.Translate(m, profiles, 1, fn, 0)
		require.NoError(t, err)
		require.NotNil(t, out)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, fmt.Sprintf(`func 1:0
blk0: ()
	v1:i32 = load local[0]
	v2:i32 = const 2
	v4:state = state {addr=1 base=0 ip=7 returns=1 stack=[v1, v2]}
	v3:i1 = int.cmp slt v1, v2 state v4
	brif v3, blk1(), blk2()
blk1: () <-- (blk0)
	v5:i32 = load local[0]
	v6:state = state {addr=1 base=0 ip=41 returns=1 stack=[v5]}
	return v5 state v6
blk2: () <-- (blk0)
	v7:i32 = load local[0]
	v8:i32 = const 1
	v10:state = state {addr=1 base=0 ip=18 returns=1 stack=[v7, v8]}
	v9:i32 = int.sub v7, v8 state v10
	v11:ref = load local[1]
	v12:ref = load local[1]
	v13:ref = const 1
	v15:state = state {addr=1 base=0 ip=%[1]d returns=1 stack=[v9, v11, v12]}
	v14:ref = guard.value v12, v13 state v15
	v16:i32 = call v9, v11, v13 state v15
	v17:i32 = load local[0]
	v18:i32 = const 2
	v20:state = state {addr=1 base=0 ip=31 returns=1 stack=[v16, v17, v18]}
	v19:i32 = int.sub v17, v18 state v20
	v21:ref = load local[1]
	v22:ref = load local[1]
	v23:ref = const 1
	v25:state = state {addr=1 base=0 ip=%[2]d returns=1 stack=[v16, v19, v21, v22]}
	v24:ref = guard.value v22, v23 state v25
	v26:i32 = call v19, v21, v23 state v25
	v28:state = state {addr=1 base=0 ip=37 returns=1 stack=[v16, v26]}
	v27:i32 = int.add v16, v26 state v28
	v29:state = state {addr=1 base=0 ip=38 returns=1 stack=[v27]}
	return v27 state v29
`, ips[0], ips[1]), ssa.Format(out))
	})

	t.Run("resolves a closure built in the same unit as a static callee and lends it from its local", func(t *testing.T) {
		target := &types.Function{Typ: &types.FunctionType{Returns: []types.Type{types.TypeI32()}}, Captures: []types.Type{types.TypeI32()}}
		fn := &types.Function{
			Locals: []types.Type{types.TypeAny()},
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.I32_CONST, 5).Emit(instr.CLOSURE_NEW, 0).Emit(instr.LOCAL_SET, 0)
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.CALL)
			}),
		}
		m := transform.Module{Constants: []types.Boxed{types.BoxRef(2)}, Objects: transform.Objects{2: {Function: target}}}

		out, _, err := transform.Translate(m, nil, 0, fn, 0)
		require.NoError(t, err)
		require.NotNil(t, out)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, fmt.Sprintf(`func 0:0
blk0: ()
	v1:i32 = const 5
	v3:state = state {addr=0 base=0 ip=5 returns=0 stack=[v1]}
	v2:ref = exec closure.new #0, v1 state v3
	v4:state = state {addr=0 base=0 ip=8 returns=0 stack=[v2 owned]}
	store local[0], v2 state v4
	v5:ref = load local[0]
	v7:state = state {addr=0 base=0 ip=12 returns=0 stack=[v5]}
	v6:i32 = call v5 closure 2 type 0x%x captures 1 state v7
	v8:state = state {addr=0 base=0 ip=13 returns=0 stack=[v6]}
	complete v6 state v8
`, uintptr(unsafe.Pointer(target.Typ))), ssa.Format(out))
	})

	t.Run("does not call a closure through a local another path re-stores", func(t *testing.T) {
		target := &types.Function{Typ: &types.FunctionType{Returns: []types.Type{types.TypeI32()}}}
		fn := &types.Function{
			Typ:    &types.FunctionType{Params: []types.Type{types.TypeI1(), types.TypeAny()}},
			Locals: []types.Type{types.TypeAny()},
			Code: assemble(t, func(b *instr.Builder) {
				skip := b.Label()
				b.Emit(instr.CLOSURE_NEW, 0).Emit(instr.LOCAL_SET, 2)
				b.Emit(instr.LOCAL_GET, 0).BrIf(skip)
				b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_SET, 2)
				b.Bind(skip).Emit(instr.LOCAL_GET, 2).Emit(instr.CALL).Emit(instr.DROP).Emit(instr.RETURN)
			}),
		}
		m := transform.Module{Constants: []types.Boxed{types.BoxRef(2)}, Objects: transform.Objects{2: {Function: target}}}

		out, _, err := transform.Translate(m, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NotNil(t, out)
		require.NotContains(t, ssa.Format(out), "call")
	})

	t.Run("speculates a closure callee its feedback observed and lends it from its local", func(t *testing.T) {
		target := &types.Function{Typ: &types.FunctionType{Returns: []types.Type{types.TypeI32()}}, Captures: []types.Type{types.TypeI32()}}
		fn := &types.Function{
			Typ: &types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI32()}},
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.CALL).Emit(instr.RETURN)
			}),
		}
		m := transform.Module{
			Constants: []types.Boxed{types.BoxRef(2)},
			Objects:   transform.Objects{2: {Function: target}},
		}
		profiles := transform.Profiles{1: {Callees: map[int]transform.Callee{2: {Function: 2, Closure: true}}}}

		out, _, err := transform.Translate(m, profiles, 1, fn, 0)
		require.NoError(t, err)
		require.NotNil(t, out)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		typ := uintptr(unsafe.Pointer(target.Typ))
		require.Equal(t, fmt.Sprintf(`func 1:0
blk0: ()
	v1:ref = load local[0]
	v3:state = state {addr=1 base=0 ip=2 returns=1 stack=[v1]}
	v2:ref = guard.shape v1 closure 2 type 0x%x captures 1 state v3
	v4:i32 = call v2 closure 2 type 0x%x captures 1 state v3
	v5:state = state {addr=1 base=0 ip=3 returns=1 stack=[v4]}
	return v4 state v5
`, typ, typ), ssa.Format(out))
	})

	t.Run("lends a global-backed argument by owning it and releasing it after the call", func(t *testing.T) {
		callee := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI32()}}}
		fn := &types.Function{
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.GLOBAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
			}),
		}
		m := transform.Module{
			Constants: []types.Boxed{types.BoxRef(2)},
			Objects:   transform.Objects{2: {Function: callee}},
			Globals:   []types.Type{types.TypeAny()},
		}

		out, _, err := transform.Translate(m, nil, 0, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, `func 0:0
blk0: ()
	v1:ref = load global[0]
	v2:ref = const 2
	ref.retain v1
	v4:state = state {addr=0 base=0 ip=6 returns=0 stack=[v1 owned, v2]}
	v3:i32 = call v1, v2 state v4
	ref.release v1 state v4
	v5:state = state {addr=0 base=0 ip=7 returns=0 stack=[v3]}
	complete v3 state v5
`, ssa.Format(out))
	})

	t.Run("keeps a string op's operands with the translated code, since the op stores none of them", func(t *testing.T) {
		fn := &types.Function{
			Typ: &types.FunctionType{Params: []types.Type{types.TypeString()}, Returns: []types.Type{types.TypeString()}},
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.STRING_CONCAT).Emit(instr.RETURN)
			}),
		}
		m := transform.Module{Constants: []types.Boxed{types.BoxRef(2)}}

		out, _, err := transform.Translate(m, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, `func 1:0
blk0: ()
	v1:ref = load local[0]
	v2:ref = const 2
	v4:state = state {addr=1 base=0 ip=5 returns=1 stack=[v1, v2]}
	v3:ref = exec string.concat v1, v2 state v4
	v5:state = state {addr=1 base=0 ip=6 returns=1 stack=[v3 owned]}
	return v3 state v5
`, ssa.Format(out))
	})

	t.Run("ends a never-executed dynamic call's block in an exit and leaves out what only follows it", func(t *testing.T) {
		fn, ip := coldCallFunction(t)
		out, _, err := transform.Translate(transform.Module{}, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NotNil(t, out)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, fmt.Sprintf(`func 1:0
blk0: ()
	v1:i32 = load local[0]
	brif v1, blk1(), blk2()
blk1: () <-- (blk0)
	v2:ref = load local[1]
	ref.retain v2
	v3:state = state {addr=1 base=0 ip=%d returns=1 stack=[v2 owned]}
	exit state v3
blk2: () <-- (blk0)
	v4:i32 = load local[0]
	v5:state = state {addr=1 base=0 ip=7 returns=1 stack=[v4]}
	return v4 state v5
`, ip), ssa.Format(out))
	})

	t.Run("calls a dynamic callee of one shared signature through an owned, signature-carrying call", func(t *testing.T) {
		fn, ip := coldCallFunction(t)
		sig := fn.Typ.Params[1].(*types.FunctionType)
		profiles := transform.Profiles{1: {Callees: map[int]transform.Callee{ip: {Type: sig}}}}
		out, _, err := transform.Translate(transform.Module{}, profiles, 1, fn, 0)
		require.NoError(t, err)
		require.NotNil(t, out)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, fmt.Sprintf(`func 1:0
blk0: ()
	v1:i32 = load local[0]
	brif v1, blk1(), blk2()
blk1: () <-- (blk0)
	v2:ref = load local[1]
	ref.retain v2
	v4:state = state {addr=1 base=0 ip=%d returns=1 stack=[v2 owned]}
	v3:i32 = call v2 callee type 0x%x state v4
	brif v3, blk3(), blk4()
blk2: () <-- (blk0)
	v5:i32 = load local[0]
	v6:state = state {addr=1 base=0 ip=7 returns=1 stack=[v5]}
	return v5 state v6
blk3: () <-- (blk1)
	v7:i32 = const 9
	v8:state = state {addr=1 base=0 ip=25 returns=1 stack=[v7]}
	return v7 state v8
blk4: () <-- (blk1)
	v9:i32 = const 7
	v10:state = state {addr=1 base=0 ip=19 returns=1 stack=[v9]}
	return v9 state v10
`, ip, uintptr(unsafe.Pointer(sig))), ssa.Format(out))
	})

	t.Run("falls back at a dynamic callee whose feedback shares no signature", func(t *testing.T) {
		fn, ip := coldCallFunction(t)
		profiles := transform.Profiles{1: {Callees: map[int]transform.Callee{ip: {}}}}
		out, _, err := transform.Translate(transform.Module{}, profiles, 1, fn, 0)
		require.NoError(t, err)
		require.Contains(t, ssa.Format(out), fmt.Sprintf("ip=%d returns=1 stack=[v2 owned]}", ip))
		require.Contains(t, ssa.Format(out), " fallback\n")
	})

	t.Run("falls back at a call whose feedback names no function", func(t *testing.T) {
		fn, ips := indirectRecursiveFib(t)
		m := transform.Module{
			Constants: []types.Boxed{types.BoxRef(1)},
			Objects:   transform.Objects{1: {Function: fn}, 7: {Type: &types.StructType{}}},
		}
		profiles := transform.Profiles{1: {Callees: map[int]transform.Callee{ips[0]: {Function: 7}, ips[1]: {Function: 7}}}}

		out, _, err := transform.Translate(m, profiles, 1, fn, 0)
		require.NoError(t, err)
		require.True(t, strings.HasSuffix(ssa.Format(out), " fallback\n"))
	})

	t.Run("speculates an owned callee, releasing it once guarded", func(t *testing.T) {
		b := instr.NewBuilder()
		call := b.Label()
		b.Emit(instr.LOCAL_GET, 1).BrIf(call).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		b.Bind(call).Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, 0).Emit(instr.CALL).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		fn := &types.Function{
			Typ:  &types.FunctionType{Params: []types.Type{types.TypeAny(), types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
			Code: instr.Marshal(code),
		}
		ip := calls(fn.Code)[0]
		target := &types.Function{Typ: &types.FunctionType{Returns: []types.Type{types.TypeI32()}}}
		m := transform.Module{
			Constants: []types.Boxed{types.BoxRef(1)},
			Objects:   transform.Objects{1: {Function: target}},
		}
		profiles := transform.Profiles{2: {Callees: map[int]transform.Callee{ip: {Function: 1}}}}

		out, _, err := transform.Translate(m, profiles, 2, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, `func 2:0
blk0: ()
	v1:i32 = load local[1]
	brif v1, blk1(), blk2()
blk1: () <-- (blk0)
	v2:ref = load local[0]
	ref.retain v2
	v4:state = state {addr=2 base=0 ip=13 returns=1 stack=[v2 owned]}
	v3:ref = ref.cast v2 state v4
	v5:ref = const 1
	v7:state = state {addr=2 base=0 ip=16 returns=1 stack=[v3 owned]}
	v6:ref = guard.value v3, v5 state v7
	ref.release v6 state v7
	v9:state = state {addr=2 base=0 ip=16 returns=1 stack=[v5]}
	v8:i32 = call v5 state v9
	v10:state = state {addr=2 base=0 ip=17 returns=1 stack=[v8]}
	return v8 state v10
blk2: () <-- (blk0)
	v11:i32 = const 0
	v12:state = state {addr=2 base=0 ip=10 returns=1 stack=[v11]}
	return v11 state v12
`, ssa.Format(out))
	})

	t.Run("guards an i64 slot load against a heap-promoted value", func(t *testing.T) {
		fn := &types.Function{
			Typ: &types.FunctionType{Params: []types.Type{types.TypeI64()}, Returns: []types.Type{types.TypeI64()}},
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
			})}

		out, _, err := transform.Translate(transform.Module{}, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, `func 1:0
blk0: ()
	v1:i64 = load local[0]
	v3:state = state {addr=1 base=0 ip=0 returns=1 stack=[]}
	v2:i64 = guard.kind v1 state v3
	v4:state = state {addr=1 base=0 ip=2 returns=1 stack=[v2]}
	return v2 state v4
`, ssa.Format(out))
	})

	t.Run("reads a map entry as its declared element kind", func(t *testing.T) {
		fn := &types.Function{
			Typ: &types.FunctionType{Params: []types.Type{types.NewMapType(types.TypeI32(), types.TypeI32())}, Returns: []types.Type{types.TypeI32()}},
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 3).Emit(instr.MAP_GET)
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 4).Emit(instr.MAP_LOOKUP).Emit(instr.DROP)
				b.Emit(instr.I32_ADD).Emit(instr.RETURN)
			})}

		out, _, err := transform.Translate(transform.Module{}, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, `func 1:0
blk0: ()
	v1:ref = load local[0]
	v2:i32 = const 3
	v4:state = state {addr=1 base=0 ip=7 returns=1 stack=[v1, v2]}
	v3:ref = guard.shape v1 map key i32 elem i32 state v4
	v5:i32 = map.get v3, v2 state v4
	v6:ref = load local[0]
	v7:i32 = const 4
	v9:state = state {addr=1 base=0 ip=15 returns=1 stack=[v5, v6, v7]}
	v8:ref = guard.shape v6 map key i32 elem i32 state v9
	v10:i32, v11:i1 = map.lookup v8, v7 state v9
	v13:state = state {addr=1 base=0 ip=17 returns=1 stack=[v5, v10]}
	v12:i32 = int.add v5, v10 state v13
	v14:state = state {addr=1 base=0 ip=18 returns=1 stack=[v12]}
	return v12 state v14
`, ssa.Format(out))
	})

	t.Run("guards the declared map of an integer key before each map operation", func(t *testing.T) {
		mapped := func(key, elem types.Type) *types.Function {
			return &types.Function{
				Typ: &types.FunctionType{Params: []types.Type{types.NewMapType(key, elem)}, Returns: []types.Type{types.TypeI32()}},
				Code: assemble(t, func(b *instr.Builder) {
					b.Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_LEN).Emit(instr.DROP)
					b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 2).Emit(instr.MAP_SET)
					b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.MAP_DELETE)
					b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.MAP_GET).Emit(instr.DROP)
					b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.MAP_LOOKUP).Emit(instr.DROP).Emit(instr.DROP)
					b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
				}),
			}
		}
		sequence := func(out *ssa.Function) []string {
			var got []string
			for _, op := range out.Block(0).Operations {
				switch {
				case op.Op == ssa.OpGuardShape:
					got = append(got, fmt.Sprintf("guard map key %s elem %s", op.Shape.Key, op.Shape.Elem))
					require.Equal(t, ssa.FormMap, op.Shape.Form)
				case op.Reads()&instr.Heap != 0:
					got = append(got, op.Op.String())
				}
			}
			return got
		}

		out, _, err := transform.Translate(transform.Module{}, nil, 1, mapped(types.TypeI32(), types.TypeI32()), 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, []string{
			"guard map key i32 elem i32", "map.len",
			"guard map key i32 elem i32", "map.set",
			"guard map key i32 elem i32", "map.delete",
			"guard map key i32 elem i32", "map.get",
			"guard map key i32 elem i32", "map.lookup",
		}, sequence(out))

		// An i64 element is read through a bridge, so a get or lookup of it gets no
		// guard; the length, the delete, and a set of an i32 value are lowered.
		out, _, err = transform.Translate(transform.Module{}, nil, 1, mapped(types.TypeI32(), types.TypeI64()), 0)
		require.NoError(t, err)
		require.Equal(t, []string{
			"guard map key i32 elem i64", "map.len",
			"guard map key i32 elem i64", "map.set",
			"guard map key i32 elem i64", "map.delete",
			"map.get",
			"map.lookup",
		}, sequence(out))

		for _, key := range []types.Type{types.TypeI1(), types.TypeI8(), types.TypeI64()} {
			out, _, err = transform.Translate(transform.Module{}, nil, 1, mapped(key, types.TypeI32()), 0)
			require.NoError(t, err)
			require.Contains(t, sequence(out), fmt.Sprintf("guard map key %s elem i32", key.Kind()))
		}

		// The operations here push i32 keys, which no float map serves, so only the
		// length of a float map is guarded.
		for _, key := range []types.Type{types.TypeF32(), types.TypeF64()} {
			out, _, err = transform.Translate(transform.Module{}, nil, 1, mapped(key, types.TypeI32()), 0)
			require.NoError(t, err)
			require.Equal(t, []string{fmt.Sprintf("guard map key %s elem i32", key.Kind()), "map.len", "map.set", "map.delete", "map.get", "map.lookup"}, sequence(out))
		}

		// A map of a reference type is guarded for its length, since no i32 key is
		// one, and an any map before every operation, since it serves every key kind.
		out, _, err = transform.Translate(transform.Module{}, nil, 1, mapped(types.TypeString(), types.TypeI32()), 0)
		require.NoError(t, err)
		require.Equal(t, []string{"guard map key ref elem i32", "map.len", "map.set", "map.delete", "map.get", "map.lookup"}, sequence(out))

		out, _, err = transform.Translate(transform.Module{}, nil, 1, mapped(types.NewArrayType(types.TypeI32()), types.TypeI32()), 0)
		require.NoError(t, err)
		require.Equal(t, []string{"guard map key ref elem i32", "map.len", "map.set", "map.delete", "map.get", "map.lookup"}, sequence(out))

		out, _, err = transform.Translate(transform.Module{}, nil, 1, mapped(types.TypeAny(), types.TypeI32()), 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, []string{
			"guard map key any elem i32", "map.len",
			"guard map key any elem i32", "map.set",
			"guard map key any elem i32", "map.delete",
			"guard map key any elem i32", "map.get",
			"guard map key any elem i32", "map.lookup",
		}, sequence(out))
	})

	t.Run("guards a string map before each operation of a string key and no other reference-keyed map", func(t *testing.T) {
		mapped := func(key types.Type) *types.Function {
			return &types.Function{
				Typ: &types.FunctionType{Params: []types.Type{types.NewMapType(key, types.TypeI32()), key}, Returns: []types.Type{types.TypeI32()}},
				Code: assemble(t, func(b *instr.Builder) {
					b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 2).Emit(instr.MAP_SET)
					b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.MAP_DELETE)
					b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.MAP_GET).Emit(instr.DROP)
					b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.MAP_LOOKUP).Emit(instr.DROP).Emit(instr.DROP)
					b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
				}),
			}
		}
		guards := func(out *ssa.Function) (n int) {
			for _, op := range out.Block(0).Operations {
				if op.Op == ssa.OpGuardShape && op.Shape.Form == ssa.FormMap {
					require.Equal(t, types.KindRef, op.Shape.Key)
					n++
				}
			}
			return n
		}

		out, _, err := transform.Translate(transform.Module{}, nil, 1, mapped(types.TypeString()), 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, 4, guards(out))

		out, _, err = transform.Translate(transform.Module{}, nil, 1, mapped(types.NewArrayType(types.TypeI32())), 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Zero(t, guards(out))
	})

	t.Run("names the struct type of a key and a comparison when it holds at most four scalars", func(t *testing.T) {
		flat := func(n int, typ types.Type) *types.StructType {
			return types.NewStructType(slices.Repeat([]types.StructField{types.NewStructField(typ)}, n)...)
		}
		record := flat(4, types.TypeI64())
		for _, tt := range []struct {
			typ, want *types.StructType
			table     []types.Type
		}{
			{record, record, []types.Type{types.TypeI32(), record}},
			{flat(4, types.TypeI64()), record, []types.Type{types.TypeI32(), record}},
			{record, nil, nil},
			{flat(5, types.TypeI64()), nil, []types.Type{types.TypeI32(), flat(5, types.TypeI64())}},
			{flat(1, types.TypeString()), nil, []types.Type{types.TypeI32(), flat(1, types.TypeString())}},
		} {
			fn := &types.Function{
				Typ: &types.FunctionType{Params: []types.Type{types.NewMapType(types.TypeAny(), types.TypeI32()), tt.typ}, Returns: []types.Type{types.TypeI32()}},
				Code: assemble(t, func(b *instr.Builder) {
					b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.REF_TO_VALUE).Emit(instr.MAP_GET)
					b.Emit(instr.LOCAL_GET, 1).Emit(instr.REF_TO_VALUE).Emit(instr.LOCAL_GET, 1).Emit(instr.REF_EQ)
					b.Emit(instr.I32_ADD).Emit(instr.RETURN)
				}),
			}
			out, _, err := transform.Translate(transform.Module{Types: tt.table}, nil, 1, fn, 0)
			require.NoError(t, err)
			require.NoError(t, ssa.Verify(pass.NewManager(), out))

			key := ssa.Shape{Form: ssa.FormMap, Key: types.KindAny, Elem: types.KindI32}
			var compared ssa.Shape
			if tt.want != nil {
				key.Type, key.Index = uintptr(unsafe.Pointer(tt.want)), 1
				compared = ssa.Shape{Form: ssa.FormStruct, Type: key.Type, Index: 1}
			}
			var got []ssa.Shape
			for _, op := range out.Block(0).Operations {
				if op.Op == ssa.OpGuardShape || op.Op == ssa.OpRefCmp {
					got = append(got, op.Shape)
				}
			}
			require.Equal(t, []ssa.Shape{key, compared}, got)
		}
	})

	t.Run("does not guard a map set of an i64 value, which always bridges", func(t *testing.T) {
		fn := &types.Function{
			Typ: &types.FunctionType{Params: []types.Type{types.NewMapType(types.TypeI32(), types.TypeI64())}},
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I64_CONST, 2).Emit(instr.MAP_SET).Emit(instr.RETURN)
			}),
		}
		out, _, err := transform.Translate(transform.Module{}, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		for _, op := range out.Block(0).Operations {
			require.NotEqual(t, ssa.OpGuardShape, op.Op)
		}
	})

	t.Run("skips the map guard at a refuted offset", func(t *testing.T) {
		fn := &types.Function{
			Typ: &types.FunctionType{Params: []types.Type{types.NewMapType(types.TypeI32(), types.TypeI32())}, Returns: []types.Type{types.TypeI32()}},
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_LEN).Emit(instr.RETURN)
			}),
		}
		profiles := transform.Profiles{1: {Refuted: map[int]bool{2: true}}}

		out, _, err := transform.Translate(transform.Module{}, profiles, 1, fn, 0)
		require.NoError(t, err)
		for _, op := range out.Block(0).Operations {
			require.NotEqual(t, ssa.OpGuardShape, op.Op)
		}
	})

	t.Run("retains the ref select picks before releasing both operands", func(t *testing.T) {
		fn := &types.Function{
			Typ: &types.FunctionType{Returns: []types.Type{types.TypeAny()}},
			Code: assemble(t, func(b *instr.Builder) {
				b.Emit(instr.REF_NULL).Emit(instr.REF_NULL).Emit(instr.I32_CONST, 1).Emit(instr.SELECT).Emit(instr.RETURN)
			})}

		out, _, err := transform.Translate(transform.Module{}, nil, 1, fn, 0)
		require.NoError(t, err)
		require.NoError(t, ssa.Verify(pass.NewManager(), out))
		require.Equal(t, `func 1:0
blk0: ()
	v1:ref = const 0
	v2:ref = const 0
	v3:i32 = const 1
	v5:state = state {addr=1 base=0 ip=7 returns=1 stack=[v1 owned, v2 owned, v3]}
	v4:ref = select v1, v2, v3 state v5
	ref.retain v4
	ref.release v1 state v5
	ref.release v2 state v5
	v6:state = state {addr=1 base=0 ip=8 returns=1 stack=[v4 owned]}
	return v4 state v6
`, ssa.Format(out))
	})
}

func TestBorrows(t *testing.T) {
	tests := []struct {
		name string
		fn   *types.Function
		want []bool
	}{
		{
			name: "an IRF-shaped func(i32, any) never writes either param",
			fn: types.NewFunction(
				&types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeAny()}},
				nil,
				[]instr.Instruction{instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.RETURN)},
			),
			want: []bool{false, true},
		},
		{
			name: "a ref parameter written by local.set",
			fn: types.NewFunction(
				&types.FunctionType{Params: []types.Type{types.TypeAny()}},
				nil,
				[]instr.Instruction{instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 0), instr.MustNew(instr.RETURN)},
			),
			want: []bool{false},
		},
		{
			name: "a ref parameter written by local.tee",
			fn: types.NewFunction(
				&types.FunctionType{Params: []types.Type{types.TypeAny()}},
				nil,
				[]instr.Instruction{instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_TEE, 0), instr.MustNew(instr.RETURN)},
			),
			want: []bool{false},
		},
		{
			name: "a ref parameter in a function that tail calls",
			fn: types.NewFunction(
				&types.FunctionType{Params: []types.Type{types.TypeAny()}},
				nil,
				[]instr.Instruction{instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.RETURN_CALL)},
			),
			want: []bool{false},
		},
		{
			name: "an i64 parameter",
			fn: types.NewFunction(
				&types.FunctionType{Params: []types.Type{types.TypeI64()}},
				nil,
				[]instr.Instruction{instr.MustNew(instr.RETURN)},
			),
			want: []bool{false},
		},
		{
			name: "nil",
			fn:   nil,
			want: nil,
		},
		{
			name: "Typ == nil",
			fn:   &types.Function{},
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, transform.Borrows(tt.fn))
		})
	}
}

func TestDeliverable(t *testing.T) {
	i32, i64 := types.TypeI32(), types.TypeI64()
	yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{i32}}}
	wide := &types.Tag{Name: "wide", Type: &types.FunctionType{Returns: []types.Type{i64}}}
	tags := []*types.Tag{wide, yield, yield}
	for range 64 {
		tags = append(tags, &types.Tag{Name: "pad", Type: &types.FunctionType{}})
	}
	tests := []struct {
		name  string
		index int
		bit   int
		ok    bool
	}{
		{"a tag at its own index", 1, 1, true},
		{"a tag again, at the index it first holds", 2, 1, true},
		{"a tag that returns an i64", 0, 0, false},
		{"a tag past the first 64", 66, 0, false},
		{"an index past the pool", len(tags), 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tag, bit, ok := transform.Deliverable(tags, tt.index)
			require.Equal(t, tt.ok, ok)
			if ok {
				require.Same(t, tags[tt.index], tag)
				require.Equal(t, tt.bit, bit)
			}
		})
	}
}

func TestTakes(t *testing.T) {
	i32, i64 := types.TypeI32(), types.TypeI64()
	yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{i32}}}
	ask := &types.Tag{Name: "ask", Type: &types.FunctionType{Params: []types.Type{i32}, Returns: []types.Type{i32}}}
	wide := &types.Tag{Name: "wide", Type: &types.FunctionType{Returns: []types.Type{i64}}}
	tags := []*types.Tag{wide, yield, ask, yield}
	tests := []struct {
		name    string
		clauses []uint64
		want    uint64
	}{
		{"no clause", nil, 0},
		{"each clause's tag", []uint64{2, 1}, 0b110},
		{"a tag again under its first index", []uint64{3}, 0b10},
		{"no bit for a tag native code does not deliver", []uint64{0, 2}, 0b100},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := instr.NewBuilder()
			labels := make([]instr.Label, len(tt.clauses))
			for k := range labels {
				labels[k] = b.Label()
			}
			b.Resume(tt.clauses, labels...)
			for _, l := range labels {
				b.Bind(l)
			}
			code, err := b.Assemble()
			require.NoError(t, err)
			require.Equal(t, tt.want, transform.Takes(tags, instr.Instruction(instr.Marshal(code))))
		})
	}
}

func TestMarkSuspends(t *testing.T) {
	unary := &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}
	yield := &types.Tag{Name: "yield", Type: unary}
	ask := &types.Tag{Name: "ask", Type: unary}
	function := func(emit func(b *instr.Builder)) *types.Function {
		return &types.Function{Typ: unary, Code: assemble(t, emit)}
	}
	suspends := func(tag uint64) *types.Function {
		return function(func(b *instr.Builder) { b.Emit(instr.LOCAL_GET, 0).Emit(instr.SUSPEND, tag).Emit(instr.RETURN) })
	}
	calls := func(k uint64) *types.Function {
		return function(func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, k).Emit(instr.CALL).Emit(instr.RETURN)
		})
	}
	resumes := function(func(b *instr.Builder) {
		got := b.Label()
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 0).Resume([]uint64{0}, got).Emit(instr.RETURN)
		b.Bind(got).Emit(instr.DROP).Emit(instr.RETURN)
	})
	unknown := function(func(b *instr.Builder) {
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.CALL).Emit(instr.RETURN)
	})
	tails := func(k uint64) *types.Function {
		return function(func(b *instr.Builder) { b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, k).Emit(instr.RETURN_CALL) })
	}
	tailsUnknown := function(func(b *instr.Builder) {
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN_CALL)
	})
	plain := function(func(b *instr.Builder) { b.Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN) })

	tests := []struct {
		name    string
		objects transform.Objects
		want    map[int]uint64
	}{
		{
			name: "suspends the tags its code and its constant callees name",
			objects: transform.Objects{
				1: {Function: suspends(0)}, 2: {Function: calls(0)}, 3: {Function: calls(1)}, 4: {Function: suspends(1)}, 5: {Function: plain},
			},
			want: map[int]uint64{1: 0b01, 2: 0b01, 3: 0b01, 4: 0b10, 5: 0},
		},
		{
			name: "passes on the tags a RESUME does not take and every tag past an unknown call",
			objects: transform.Objects{
				1: {Function: suspends(0)}, 2: {Function: resumes}, 3: {Function: unknown}, 4: {Function: suspends(1)},
			},
			want: map[int]uint64{1: 0b01, 2: 0b10, 3: 0b11, 4: 0b10},
		},
		{
			name: "suspends what its constant tail callees name and every tag past an unknown tail call",
			objects: transform.Objects{
				1: {Function: suspends(0)}, 2: {Function: tails(0)}, 3: {Function: tailsUnknown}, 4: {Function: suspends(1)},
			},
			want: map[int]uint64{1: 0b01, 2: 0b01, 3: 0b11, 4: 0b10},
		},
		{
			name: "suspends nothing in a module without a SUSPEND",
			objects: transform.Objects{
				2: {Function: resumes}, 3: {Function: unknown}, 5: {Function: plain},
			},
			want: map[int]uint64{2: 0, 3: 0, 5: 0},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := transform.Module{
				Constants: []types.Boxed{types.BoxRef(1), types.BoxRef(2)},
				Objects:   tt.objects,
				Tags:      []*types.Tag{yield, ask},
			}
			transform.MarkSuspends(m)

			got := map[int]uint64{}
			for ref, o := range m.Objects {
				got[ref] = o.Suspends
			}
			require.Equal(t, tt.want, got)
		})
	}
}

func TestAdopts(t *testing.T) {
	tests := []struct {
		name    string
		code    instr.Opcode
		pops    int
		results []types.Kind
		want    int
	}{
		{name: "a call adopts every operand", code: instr.CALL, pops: 3, results: []types.Kind{types.KindI32}, want: 3},
		{name: "a heap write with no result adopts the stored value", code: instr.MAP_SET, pops: 3, want: 1},
		{name: "a heap write with a result adopts nothing", code: instr.ARRAY_SLICE, pops: 3, results: []types.Kind{types.KindRef}, want: 0},
		{name: "a cast to a reference adopts the operand it yields again", code: instr.REF_CAST, pops: 1, results: []types.Kind{types.KindRef}, want: 1},
		{name: "a cast to a scalar adopts nothing", code: instr.REF_CAST, pops: 1, results: []types.Kind{types.KindI64}, want: 0},
		{name: "a change of form adopts the operand it yields again", code: instr.REF_TO_VALUE, pops: 1, results: []types.Kind{types.KindRef}, want: 1},
		{name: "a change to a pointer adopts the operand it yields again", code: instr.REF_TO_POINTER, pops: 1, results: []types.Kind{types.KindRef}, want: 1},
		{name: "a heap read adopts nothing", code: instr.MAP_GET, pops: 2, results: []types.Kind{types.KindI32}, want: 0},
		{name: "an allocation adopts nothing", code: instr.STRING_CONCAT, pops: 2, results: []types.Kind{types.KindRef}, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, transform.Adopts(tt.code, tt.pops, tt.results))
		})
	}
}

func TestNewObject(t *testing.T) {
	fn := &types.Function{Typ: &types.FunctionType{}}
	record := types.NewStructType()
	array := types.NewArrayType(types.TypeString())
	wide := types.I64(1 << 60)
	text := types.String("s")

	for _, tt := range []struct {
		name  string
		value types.Value
		want  transform.Object
	}{
		{"a function", fn, transform.Object{Type: fn.Typ, Function: fn}},
		{"a struct", &types.Struct{Typ: record}, transform.Object{Type: record}},
		{"an i64", wide, transform.Object{Type: types.TypeI64(), I64: &wide}},
		{"a string", text, transform.Object{Type: types.TypeString(), String: &text}},
		{"an array", types.NewArray(types.NewHeap(0, 0, types.Hooks{}), array, 0), transform.Object{Type: array}},
		{"a value of no known fact", types.F64(1), transform.Object{Type: types.TypeF64()}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, transform.NewObject(tt.value))
		})
	}
}

func TestProfiles_Of(t *testing.T) {
	profiles := transform.Profiles{1: {Refuted: map[int]bool{4: true}, Generation: 2}, 2: nil}

	t.Run("returns the profile recorded at an address", func(t *testing.T) {
		require.Equal(t, uint64(2), profiles.Of(1).Generation)
		require.True(t, profiles.Of(1).Refuted[4])
	})

	t.Run("returns the zero profile for an address with none", func(t *testing.T) {
		for _, address := range []int{-1, 0, 2, 3} {
			require.Equal(t, transform.Profile{}, profiles.Of(address))
		}
	})
}

// spanAfterReturn is a function that returns at once when its last param is
// zero, which is native work, and otherwise runs code. params are the types of
// the params code reads, ahead of the i32 it branches on.
func spanAfterReturn(t *testing.T, params []types.Type, code func(b *instr.Builder)) *types.Function {
	t.Helper()
	return function(t, append(slices.Clone(params), types.TypeI32()), []types.Type{types.TypeI32()}, func(b *instr.Builder) {
		run := b.Label()
		b.Emit(instr.LOCAL_GET, uint64(len(params))).BrIf(run).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		b.Bind(run)
		code(b)
		b.Emit(instr.DROP).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
	})
}

// stackedLoop is a loop that carries a value on the stack around its back edge,
// with a fallback before the edge if asked.
func stackedLoop(t *testing.T, fallback bool) *types.Function {
	t.Helper()
	fn := function(t, []types.Type{types.TypeAny()}, []types.Type{types.TypeI32()}, func(b *instr.Builder) {
		head, next, done := b.Label(), b.Label(), b.Label()
		b.Emit(instr.I32_CONST, 0)
		b.Bind(head)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_TEE, 1).Emit(instr.I32_CONST, 9).Emit(instr.I32_GE_S).BrIf(done)
		if fallback {
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 5).Emit(instr.I32_NE).BrIf(next)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.ERROR_GET).Emit(instr.DROP)
		}
		b.Bind(next).Emit(instr.DROP).Emit(instr.I32_CONST, 1).Br(head)
		b.Bind(done).Emit(instr.RETURN)
	})
	fn.Locals = []types.Type{types.TypeI32()}
	return fn
}

// tailPair is the module of pingPong after edit.
func tailPair(t *testing.T, edit func(ping, pong *types.Function)) transform.Module {
	t.Helper()
	ping, pong := pingPong(t)
	edit(ping, pong)
	m := transform.Module{
		Constants: []types.Boxed{types.BoxRef(1), types.BoxRef(2)},
		Objects:   transform.Objects{1: {Function: ping}, 2: {Function: pong}}}
	transform.MarkSuspends(m)
	return m
}

// wideTailModule is one function of an i64 param that tail calls itself.
func wideTailModule(t *testing.T) transform.Module {
	t.Helper()
	wide := &types.Function{
		Typ: &types.FunctionType{Params: []types.Type{types.TypeI64()}, Returns: []types.Type{types.TypeI64()}}}
	wide.Code = assemble(t, func(b *instr.Builder) {
		call := b.Label()
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I64_EQZ).BrIf(call).Emit(instr.I64_CONST, 0).Emit(instr.RETURN)
		b.Bind(call).Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.RETURN_CALL)
	})
	return transform.Module{
		Constants: []types.Boxed{types.BoxRef(1)},
		Objects:   transform.Objects{1: {Function: wide}}}
}

func function(t *testing.T, params, returns []types.Type, code func(b *instr.Builder)) *types.Function {
	t.Helper()
	return &types.Function{Typ: &types.FunctionType{Params: params, Returns: returns}, Code: assemble(t, code)}
}

func loopFunction(t *testing.T) (*types.Function, int) {
	t.Helper()
	b := instr.NewBuilder()
	header, exit := b.Label(), b.Label()
	b.Emit(instr.LOCAL_GET, 0)
	b.Bind(header)
	b.Emit(instr.LOCAL_GET, 1).BrIf(exit)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB).Emit(instr.LOCAL_SET, 1).Br(header)
	b.Bind(exit).Emit(instr.RETURN)
	code, err := b.Assemble()
	require.NoError(t, err)
	return &types.Function{
		Typ:    &types.FunctionType{Returns: []types.Type{types.TypeAny()}},
		Locals: []types.Type{types.TypeAny(), types.TypeI32()},
		Code:   instr.Marshal(code),
	}, instr.MustNew(instr.LOCAL_GET, 0).Width()
}

// indirectRecursiveFib builds func(i32, any) i32 calling itself through
// param 1 (the callee arrives on the stack, not by CONST_GET) twice, and
// reports both dynamic CALLs' own ip in source order.
func indirectRecursiveFib(t *testing.T) (*types.Function, []int) {
	t.Helper()
	b := instr.NewBuilder()
	base := b.Label()
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 2).Emit(instr.I32_LT_S).BrIf(base)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 1).Emit(instr.CALL)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 2).Emit(instr.I32_SUB)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 1).Emit(instr.CALL)
	b.Emit(instr.I32_ADD).Emit(instr.RETURN)
	b.Bind(base).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
	code, err := b.Assemble()
	require.NoError(t, err)
	fn := &types.Function{
		Typ:  &types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeAny()}, Returns: []types.Type{types.TypeI32()}},
		Code: instr.Marshal(code),
	}
	return fn, calls(fn.Code)
}

// coldCallFunction builds func(i32, func() i32) i32 whose cold branch calls
// param 1 and branches on its result, and reports that CALL's own ip. The
// two blocks after the call are reached only through it.
func coldCallFunction(t *testing.T) (*types.Function, int) {
	t.Helper()
	b := instr.NewBuilder()
	cold, done := b.Label(), b.Label()
	b.Emit(instr.LOCAL_GET, 0).BrIf(cold)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
	b.Bind(cold).Emit(instr.LOCAL_GET, 1).Emit(instr.CALL).BrIf(done)
	b.Emit(instr.I32_CONST, 7).Emit(instr.RETURN)
	b.Bind(done).Emit(instr.I32_CONST, 9).Emit(instr.RETURN)
	code, err := b.Assemble()
	require.NoError(t, err)
	fn := &types.Function{
		Typ: &types.FunctionType{
			Params:  []types.Type{types.TypeI32(), &types.FunctionType{Returns: []types.Type{types.TypeI32()}}},
			Returns: []types.Type{types.TypeI32()},
		},
		Code: instr.Marshal(code),
	}
	return fn, calls(fn.Code)[0]
}

// pingPong is two functions of one signature that tail call each other,
// stored at addresses 1 and 2.
func pingPong(t *testing.T) (*types.Function, *types.Function) {
	t.Helper()
	build := func(other int) *types.Function {
		return &types.Function{
			Typ:    &types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
			Locals: []types.Type{types.TypeAny()},
			Code: assemble(t, func(b *instr.Builder) {
				base := b.Label()
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.I32_EQ).BrIf(base)
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB)
				b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD)
				b.Emit(instr.CONST_GET, uint64(other)).Emit(instr.RETURN_CALL)
				b.Bind(base).Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
			})}
	}
	return build(1), build(0)
}

func assemble(t *testing.T, emit func(b *instr.Builder)) []byte {
	t.Helper()
	b := instr.NewBuilder()
	emit(b)
	instructions, err := b.Assemble()
	require.NoError(t, err)
	return instr.Marshal(instructions)
}

// protectedFunction divides its parameters inside a protected region whose
// catch block returns 0, and reports the catch block's offset.
func protectedFunction(t *testing.T) (*types.Function, int) {
	t.Helper()
	b := instr.NewBuilder()
	start, end, catch := b.Label(), b.Label(), b.Label()
	b.Bind(start).Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_DIV_S)
	b.Bind(end).Emit(instr.RETURN)
	b.Bind(catch).Emit(instr.DROP).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
	b.Try(start, end, catch, 2)
	code, err := b.Assemble()
	require.NoError(t, err)
	at := instr.MustNew(instr.LOCAL_GET, 0).Width()*2 + instr.MustNew(instr.I32_DIV_S).Width() + instr.MustNew(instr.RETURN).Width()
	return &types.Function{
		Typ:      &types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
		Code:     instr.Marshal(code),
		Handlers: b.Handlers(),
	}, at
}
