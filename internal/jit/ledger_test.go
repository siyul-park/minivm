package jit_test

import (
	"testing"

	"github.com/siyul-park/minivm/internal/jit"
	"github.com/stretchr/testify/require"
)

func TestLedger_Spend(t *testing.T) {
	tests := []struct {
		name  string
		exits int
		want  bool
	}{
		{"credit banks up to slack: 128 unpaid exits of a work unit after long work pay", 128, true},
		{"credit stops at slack: the 129th does not", 129, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ledger jit.Ledger
			ledger.Spend(1 << 20)
			pays := true
			for range tt.exits {
				pays = ledger.Charge(jit.Scale)
			}
			require.Equal(t, tt.want, pays)
		})
	}
}

func TestLedger_Charge(t *testing.T) {
	tests := []struct {
		name  string
		price int64
		work  int64
		exits int
		want  bool
	}{
		{"pays while the work before each exit covers its price", 3 * jit.Scale, 3, 1000, true},
		{"refuses once the work before each exit falls short of its price", 3 * jit.Scale, 2, 1000, false},
		{"absorbs unpaid exits while their prices fit the slack", jit.Scale, 0, 64, true},
		{"refuses the first unpaid exit past the slack", jit.Scale, 0, 65, false},
		{"costs nothing at a price of zero", 0, 0, 1000, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ledger jit.Ledger
			pays := true
			for range tt.exits {
				ledger.Spend(tt.work)
				pays = ledger.Charge(tt.price)
			}
			require.Equal(t, tt.want, pays)
		})
	}
}

func TestLedger_Earned(t *testing.T) {
	var ledger jit.Ledger
	require.False(t, ledger.Earned())
	ledger.Spend(1 << 20)
	ledger.Charge(0)
	require.True(t, ledger.Earned())
	ledger.Charge(1 << 30)
	require.True(t, ledger.Earned())
}
