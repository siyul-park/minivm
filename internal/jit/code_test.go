package jit_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/types"
)

type flushArch struct {
	asm.Arch
	flushed []byte
}

func (a *flushArch) Flush(code []byte) {
	a.flushed = slices.Clone(code[:len(ret())])
	a.Arch.Flush(code)
}

// ret is a 4-byte ARM64 RET instruction: valid to link on darwin or linux
// but never run, so tests never branch to it.
func ret() []byte {
	return []byte{0xc0, 0x03, 0x5f, 0xd6}
}

func TestNewCode(t *testing.T) {
	t.Run("publishes through the supplied architecture", func(t *testing.T) {
		arch := &flushArch{Arch: arm64.New()}
		c, err := jit.NewCode(arch, 0, 0, false, jit.Assembly{Bytes: ret()})
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, c.Free()) })

		require.Equal(t, ret(), arch.flushed)
		require.NotZero(t, c.Native())
	})

	t.Run("rejects a missing architecture", func(t *testing.T) {
		c, err := jit.NewCode(nil, 0, 0, false, jit.Assembly{Bytes: ret()})
		require.ErrorIs(t, err, asm.ErrInvalidArgs)
		require.Nil(t, c)
	})

	t.Run("rejects a negative entry offset", func(t *testing.T) {
		c, err := jit.NewCode(arm64.New(), 0, 0, false, jit.Assembly{Bytes: ret(), Start: -1})
		require.ErrorIs(t, err, asm.ErrInvalidArgs)
		require.Nil(t, c)
	})

	t.Run("rejects a restore stub offset past the code", func(t *testing.T) {
		c, err := jit.NewCode(arm64.New(), 0, 0, false, jit.Assembly{Bytes: ret(), Restore: len(ret()) + 4})
		require.ErrorIs(t, err, asm.ErrInvalidArgs)
		require.Nil(t, c)
	})

	t.Run("links code and keeps its metadata", func(t *testing.T) {
		registers := []types.Kind{types.KindI32}
		arguments := []types.Kind{types.KindRef}
		exits := []jit.Exit{{Kind: jit.ExitDeopt}}
		c, err := jit.NewCode(arm64.New(), 3, 0, false, jit.Assembly{Bytes: ret(), Exits: exits, Results: 1, Registers: registers, Arguments: arguments})
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, c.Free()) })

		require.NotZero(t, c.Native())
		require.Equal(t, c.Native(), c.Entry())
		require.Equal(t, 3, c.Address)
		require.Zero(t, c.IP)
		require.False(t, c.OSR)
		require.Equal(t, 1, c.Results)
		require.Equal(t, registers, c.Registers)
		require.Equal(t, arguments, c.Arguments)
		require.Equal(t, exits, c.Exits)
		require.Nil(t, c.Bytes)
	})

	t.Run("places the entry stub at a byte offset from the body", func(t *testing.T) {
		code := append(ret(), ret()...)
		c, err := jit.NewCode(arm64.New(), 3, 0, false, jit.Assembly{Bytes: code, Start: 4})
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, c.Free()) })

		require.Equal(t, c.Native()+4, c.Entry())
	})

	t.Run("keeps an OSR unit's entry IP", func(t *testing.T) {
		c, err := jit.NewCode(arm64.New(), 3, 12, true, jit.Assembly{Bytes: ret()})
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, c.Free()) })

		require.Equal(t, 12, c.IP)
		require.True(t, c.OSR)
	})

	t.Run("keeps OSR true at IP 0: OSR is its own field, never inferred from IP", func(t *testing.T) {
		c, err := jit.NewCode(arm64.New(), 3, 0, true, jit.Assembly{Bytes: ret()})
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, c.Free()) })

		require.Zero(t, c.IP)
		require.True(t, c.OSR)
	})

	t.Run("rejects empty code", func(t *testing.T) {
		_, err := jit.NewCode(arm64.New(), 0, 0, false, jit.Assembly{})
		require.Error(t, err)
	})

	t.Run("rejects an entry stub offset outside the code", func(t *testing.T) {
		_, err := jit.NewCode(arm64.New(), 0, 0, false, jit.Assembly{Bytes: ret(), Start: len(ret()) + 1})
		require.Error(t, err)
	})
}

func TestCode_Restore(t *testing.T) {
	t.Run("points at the restore stub", func(t *testing.T) {
		c, err := jit.NewCode(arm64.New(), 3, 0, false, jit.Assembly{Bytes: slices.Concat(ret(), ret()), Restore: 4})
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, c.Free()) })
		require.Equal(t, c.Native()+4, c.Restore())
	})

	t.Run("is zero for code with no restore stub", func(t *testing.T) {
		c, err := jit.NewCode(arm64.New(), 3, 0, false, jit.Assembly{Bytes: ret()})
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, c.Free()) })
		require.Zero(t, c.Restore())
	})
}

func TestCode_CallSite(t *testing.T) {
	code := slices.Concat(ret(), ret(), ret(), ret())
	sites := []jit.CallSite{{Offset: 4, Exit: 7}, {Offset: 12, Exit: 2}}
	c, err := jit.NewCode(arm64.New(), 3, 0, false, jit.Assembly{Bytes: code, CallSites: sites})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, c.Free()) })

	t.Run("maps a return address to its call's exit", func(t *testing.T) {
		id, ok := c.CallSite(c.Native() + 4)
		require.True(t, ok)
		require.Equal(t, 7, id)

		id, ok = c.CallSite(c.Native() + 12)
		require.True(t, ok)
		require.Equal(t, 2, id)
	})

	t.Run("rejects an address that is not a return address of c", func(t *testing.T) {
		for _, pc := range []uintptr{c.Native() - 4, c.Native(), c.Native() + 8, c.Native() + 16} {
			_, ok := c.CallSite(pc)
			require.False(t, ok)
		}
	})
}

func TestCode_Invalidated(t *testing.T) {
	t.Run("is false while published", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })
		c := code(t, 0)
		require.True(t, s.Publish(c))

		require.False(t, c.Invalidated())
	})

	t.Run("is true once Invalidate clears it", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })
		c := code(t, 0)
		require.True(t, s.Publish(c))

		s.Invalidate(0, 0, false)
		require.True(t, c.Invalidated())
	})

	t.Run("is true once Invalidate clears an OSR code", func(t *testing.T) {
		s := jit.NewCache(1)
		t.Cleanup(func() { require.NoError(t, s.Close()) })
		c := osrCode(t, 0, 12)
		require.True(t, s.Publish(c))

		s.Invalidate(0, 12, true)
		require.True(t, c.Invalidated())
	})
}

func TestCode_Free(t *testing.T) {
	c, err := jit.NewCode(arm64.New(), 0, 0, false, jit.Assembly{Bytes: ret()})
	require.NoError(t, err)

	require.NoError(t, c.Free())
}
