package pass

// Analysis computes a result of type R for an IR unit of type U. Its address is
// its identity: declare one as a package variable.
type Analysis[U comparable, R any] struct {
	// Run computes the result. It may get other analyses of the unit.
	Run func(*Manager, U) R
}

// Pass transforms an IR unit of type U in place, reporting whether all analyses survive.
type Pass[U any] interface {
	Run(*Manager, U) (bool, error)
}

// Get returns the result for unit, computed at the first call since m was
// last invalidated. The result is read-only.
func (a *Analysis[U, R]) Get(m *Manager, unit U) R {
	k := key{a, unit}
	if cached, ok := m.cache[k]; ok {
		// A key holds only its own analysis's type; the two-value form
		// reads the nil of an interface R.
		result, _ := cached.(R)
		return result
	}
	result := a.Run(m, unit)
	m.cache[k] = result
	return result
}
