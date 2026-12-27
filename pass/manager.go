package pass

import "maps"

// Manager caches the results of analyses for the unit it serves and the units
// within it. It is not safe for concurrent use.
type Manager struct {
	cache map[key]entry
}

type key struct {
	analysis, unit any
}

type entry struct {
	result any
	cfg    bool
}

// NewManager returns an empty manager.
func NewManager() *Manager {
	return &Manager{cache: map[key]entry{}}
}

// Get returns a's result for unit, computed when m holds no valid one. The
// result is read-only.
func (m *Manager) Get[U comparable, R any](a *Analysis[U, R], unit U) R {
	k := key{a, unit}
	if cached, ok := m.cache[k]; ok {
		// A key holds only its own analysis's type; the two-value form
		// reads the nil of an interface R.
		result, _ := cached.result.(R)
		return result
	}
	result := a.Run(m, unit)
	m.cache[k] = entry{result, a.CFG}
	return result
}

// Invalidate drops the cached results that are not in preserved, those of the
// units within the unit included.
func (m *Manager) Invalidate(preserved Preserved) {
	maps.DeleteFunc(m.cache, func(_ key, e entry) bool {
		return preserved == None || preserved == CFG && !e.cfg
	})
}
