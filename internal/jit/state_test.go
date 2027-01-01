package jit_test

import (
	"testing"

	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/stretchr/testify/require"
)

func TestState_PC(t *testing.T) {
	t.Run("reports the resume address only while suspended", func(t *testing.T) {
		n := host(t)
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		address := n.link(t, n.exit(1))

		require.True(t, jit.Enter(address, ctx))
		require.Equal(t, address+uintptr(len(n.build(t, n.prologue, n.exit(1)))), ctx.PC())

		require.False(t, jit.Resume(ctx))
		require.PanicsWithValue(t, "jit: no activation is suspended", func() { ctx.PC() })
	})
}

func TestState_Abandon(t *testing.T) {
	n := host(t)
	probe := n.link(t, []asm.Instruction{n.address(n.a, n.sp, n.frame)}, n.exit(1))

	t.Run("runs the next activation from the stack's top", func(t *testing.T) {
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)

		require.True(t, jit.Enter(probe, ctx))
		first := ctx.Reg(n.a)

		ctx.Abandon()

		require.True(t, jit.Enter(probe, ctx))
		require.Equal(t, first, ctx.Reg(n.a))
	})

	t.Run("keeps the activation suspended below the abandoned one", func(t *testing.T) {
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)

		require.True(t, jit.Enter(probe, ctx))
		outer := ctx.Reg(n.a)
		require.True(t, jit.Enter(probe, ctx))
		nested := ctx.Reg(n.a)
		require.Less(t, nested, outer)

		ctx.Abandon()

		require.True(t, jit.Enter(probe, ctx))
		require.Equal(t, nested, ctx.Reg(n.a))
	})
}

func TestState_Reg(t *testing.T) {
	t.Run("panics when no activation is suspended", func(t *testing.T) {
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		require.PanicsWithValue(t, "jit: no activation is suspended", func() { ctx.Reg(arm64.X0) })
	})

	t.Run("reads registers through the suspended activation", func(t *testing.T) {
		n := host(t)
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		code := n.link(t, n.set(n.a, 7), n.set(n.b, -1), n.exit(1))

		require.True(t, jit.Enter(code, ctx))
		require.Equal(t, uint64(7), ctx.Reg(n.a))
		require.Equal(t, ^uint64(0), ctx.Reg(asm.NewPReg(n.b.ID(), asm.RegTypeInt, asm.Width32)), "widths share one saved register")
	})

	t.Run("register files belong to their context", func(t *testing.T) {
		n := host(t)
		first, err := jit.NewContext(4096)
		require.NoError(t, err)
		second, err := jit.NewContext(4096)
		require.NoError(t, err)
		require.True(t, jit.Enter(n.link(t, n.set(n.a, 42), n.exit(1)), first))
		require.True(t, jit.Enter(n.link(t, n.set(n.a, 84), n.exit(1)), second))

		require.Equal(t, uint64(42), first.Reg(n.a))
		require.Equal(t, uint64(84), second.Reg(n.a))
	})

	t.Run("the integer stub saves no float register", func(t *testing.T) {
		n := host(t)
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)

		require.True(t, jit.Enter(n.link(t, n.set(n.f, 1), n.exit(1)), ctx))
		require.Equal(t, uint64(1), ctx.Reg(n.f))
		ctx.Abandon()
		require.True(t, jit.Enter(n.link(t, n.set(n.f, 2), n.set(n.a, 2), n.leave(1, jit.OffsetInts)), ctx))
		require.Equal(t, uint64(2), ctx.Reg(n.a))
		require.Equal(t, uint64(1), ctx.Reg(n.f))
		require.False(t, jit.Resume(ctx))
	})
}

func TestState_Slot(t *testing.T) {
	t.Run("rejects a negative spill slot", func(t *testing.T) {
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		require.Panics(t, func() { ctx.Slot(-1) })
	})
	t.Run("reads a suspended spill slot", func(t *testing.T) {
		n := host(t)
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		code := n.link(t, n.set(n.a, 42), []asm.Instruction{n.store(n.a, n.sp, 8)}, n.exit(1))

		require.True(t, jit.Enter(code, ctx))
		require.Equal(t, uint64(42), ctx.Slot(1))
	})
}

func TestState_Word(t *testing.T) {
	t.Run("reads a word of the native stack by address", func(t *testing.T) {
		n := host(t)
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		code := n.link(t,
			n.set(n.b, 42),
			[]asm.Instruction{n.store(n.b, n.sp, 0), n.address(n.a, n.sp, 0)},
			n.exit(1),
		)

		require.True(t, jit.Enter(code, ctx))
		require.Equal(t, uint64(42), ctx.Word(uintptr(ctx.Reg(n.a))))
	})

	t.Run("rejects an address outside the native stack", func(t *testing.T) {
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		require.Panics(t, func() { ctx.Word(8) })
	})
}
