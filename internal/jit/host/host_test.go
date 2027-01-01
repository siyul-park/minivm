package host_test

import (
	"runtime"
	"testing"

	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/asm/amd64"
	"github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit/host"
	"github.com/stretchr/testify/require"
)

func TestNew(t *testing.T) {
	m, ok := host.New()

	want := map[string]asm.Arch{
		"darwin/arm64":  arm64.New(),
		"linux/arm64":   arm64.New(),
		"windows/amd64": amd64.New(),
	}[runtime.GOOS+"/"+runtime.GOARCH]
	require.Equal(t, want != nil, ok)
	if !ok {
		require.Nil(t, m)
		return
	}
	require.Equal(t, want, m.Arch())
}
