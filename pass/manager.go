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

// Invalidate drops the cached results that are not in preserved, those of the
// units within the unit included.
func (m *Manager) Invalidate(preserved Preserved) {
	maps.DeleteFunc(m.cache, func(_ key, e entry) bool {
		return preserved == None || preserved == CFG && !e.cfg
	})
}
