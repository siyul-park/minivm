package jit_test

import (
	"testing"

	"github.com/siyul-park/minivm/internal/jit"
	"github.com/stretchr/testify/require"
)

func TestKind_Resumes(t *testing.T) {
	tests := []struct {
		kind jit.Kind
		want bool
	}{
		{jit.ExitDeopt, false},
		{jit.ExitBridge, true},
		{jit.ExitSafepoint, true},
		{jit.ExitRelease, true},
		{jit.ExitCall, true},
		{jit.ExitBox, true},
	}
	for _, tt := range tests {
		t.Run(tt.kind.String(), func(t *testing.T) {
			require.Equal(t, tt.want, tt.kind.Resumes())
		})
	}
}

func TestKind_String(t *testing.T) {
	tests := []struct {
		kind jit.Kind
		want string
	}{
		{jit.ExitDeopt, "deopt"},
		{jit.ExitBridge, "bridge"},
		{jit.ExitSafepoint, "safepoint"},
		{jit.ExitRelease, "release"},
		{jit.ExitCall, "call"},
		{jit.ExitSuspend, "suspend"},
		{jit.ExitResume, "resume"},
		{jit.Kind(99), "invalid"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			require.Equal(t, tt.want, tt.kind.String())
		})
	}
}
