package jit

// Ledger weighs the native work of one code account against the round trips
// its exits cost the interpreter, both in work units: Context.Budget's back
// edges, calls, and returns. The zero Ledger is empty.
type Ledger struct {
	// debt is unpaid exit cost minus work, in 1/scale work units, floored
	// at -slack.
	debt int64
}

const (
	// scale is the ledger's fixed-point resolution: a work unit is scale debt.
	scale = 8
	// slack is how far the ledger's debt or credit may run, 64 work units:
	// warm-up and bursts of exits pass, a sustained loss does not.
	slack = 64 * scale
)

// Spend credits work units of native work.
func (l *Ledger) Spend(work int64) {
	l.debt = max(l.debt-work*scale, -slack)
}

// Charge debits one exit of price, in eighths of a work unit, and reports
// whether native code still pays for its exits; once it does not, the code
// should be invalidated.
func (l *Ledger) Charge(price int64) bool {
	l.debt += price
	return l.debt <= slack
}
