package asm_test

import (
	"testing"

	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/stretchr/testify/require"
)

func TestNewBuffer(t *testing.T) {
	t.Run("maps the code at its address", func(t *testing.T) {
		buffer, err := asm.NewBuffer(arm64.New(), []byte{1, 2, 3})
		require.NoError(t, err)
		require.Equal(t, []byte{1, 2, 3}, []byte(buffer[:3]))
		require.NotZero(t, buffer.Address())
		require.NoError(t, buffer.Free())
		require.NoError(t, buffer.Free(), "a second call is a no-op")
	})

	t.Run("rejects empty code", func(t *testing.T) {
		_, err := asm.NewBuffer(arm64.New(), nil)
		require.ErrorIs(t, err, asm.ErrInvalidArgs)
	})
}
