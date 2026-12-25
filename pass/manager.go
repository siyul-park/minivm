package pass

// Manager caches the results of analyses for the unit it serves and the units
// within it. It is not safe for concurrent use.
type Manager struct {
	cache map[key]any
}

type key struct {
	analysis, unit any
}

// NewManager returns a pass manager.
func NewManager() *Manager {
	return &Manager{cache: map[key]any{}}
}

// Invalidate drops cached analyses when they may be stale.
func (m *Manager) Invalidate(preserved bool) {
	if !preserved {
		clear(m.cache)
	}
}
