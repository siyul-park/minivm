package jit_test

import (
	"testing"

	"github.com/siyul-park/minivm/internal/jit"
	"github.com/stretchr/testify/require"
)

func TestLedger_Spend(t *testing.T) {
	tests := []struct {
		name  string
		work  int64
		exits int
		want  bool
	}{
		{"credit banks up to slack: 53 unpaid bridges after long work pay", 1 << 20, 53, true},
		{"credit stops at slack: the 54th does not", 1 << 20, 54, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ledger jit.Ledger
			ledger.Spend(tt.work)
			pays := true
			for range tt.exits {
				pays = ledger.Charge(19)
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
		{"a price of 19 with three units of work before it pays", 19, 3, 1000, true},
		{"a price of 19 with two units of work before it does not", 19, 2, 1000, false},
		{"a price of 6 with one unit of work before it pays", 6, 1, 1000, true},
		{"a price of 6 with no work before it does not", 6, 0, 1000, false},
		{"a price of 28 with four units of work before it pays", 28, 4, 1000, true},
		{"a price of 28 with three units of work before it does not", 28, 3, 1000, false},
		{"a price of 14 with two units of work before it pays", 14, 2, 1000, true},
		{"a price of 14 with one unit of work before it does not", 14, 1, 1000, false},
		{"slack absorbs 36 unpaid prices of 14", 14, 0, 36, true},
		{"the 37th unpaid price of 14 exceeds slack", 14, 0, 37, false},
		{"a price of 0 costs nothing", 0, 0, 1000, true},
		{"slack absorbs 26 unpaid prices of 19", 19, 0, 26, true},
		{"the 27th unpaid price of 19 exceeds slack", 19, 0, 27, false},
		{"slack absorbs 18 unpaid prices of 28", 28, 0, 18, true},
		{"the 19th unpaid price of 28 exceeds slack", 28, 0, 19, false},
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
