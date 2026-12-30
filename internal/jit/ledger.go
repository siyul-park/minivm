package jit

// Ledger weighs the native work of one code account against the round trips
// its exits cost the interpreter, both in work units: Context.Budget's back
// edges, calls, and returns. The zero Ledger is empty.
type Ledger struct {
	// debt is unpaid exit cost minus work, in 1/Scale work units, floored
	// at -slack.
	debt int64
	// earned reports that the credit was full once.
	earned bool
}

const (
	// Scale is the ledger's fixed-point resolution: a work unit is Scale debt.
	Scale = 8
	// PriceCall is the price of a call one tier runs for the other.
	PriceCall int64 = Scale * 7 / 2
	// slack is how far the ledger's debt or credit may run, 64 work units:
	// warm-up and bursts of exits pass, a sustained loss does not.
	slack = 64 * Scale
)

// Spend credits work units of native work.
func (l *Ledger) Spend(work int64) {
	l.Charge(-work * Scale)
}

// Charge debits one exit of price, in 1/Scale work units, and reports
// whether native code still pays for its exits; once it does not, the code
// should be invalidated.
func (l *Ledger) Charge(price int64) bool {
	l.debt = max(l.debt+price, -slack)
	l.earned = l.earned || l.debt == -slack
	return l.debt <= slack
}

// Earned reports whether the ledger had full credit once.
func (l *Ledger) Earned() bool {
	return l.earned
}
