package instr_test

import (
	"testing"

	"github.com/siyul-park/minivm/instr"
	"github.com/stretchr/testify/require"
)

func TestParseHandler(t *testing.T) {
	t.Run("round trip", func(t *testing.T) {
		want := instr.Handler{Start: 1, End: 12, Catch: 13, Depth: 2}
		got, err := instr.ParseHandler(want.String())
		require.NoError(t, err)
		require.Equal(t, want, got)
	})

	for name, s := range map[string]string{
		"missing field":  "start=0 end=1 catch=1",
		"repeated field": "start=0 start=0 end=1 catch=1 depth=0",
		"unknown field":  "start=0 end=1 catch=1 depth=0 width=1",
		"negative value": "start=-1 end=1 catch=1 depth=0",
		"overflow":       "start=0 end=2147483648 catch=1 depth=0",
	} {
		t.Run("rejects "+name, func(t *testing.T) {
			_, err := instr.ParseHandler(s)
			require.Error(t, err)
		})
	}
}

func TestHandler_String(t *testing.T) {
	require.Equal(t, "start=0 end=5 catch=5 depth=1", instr.Handler{End: 5, Catch: 5, Depth: 1}.String())
}
