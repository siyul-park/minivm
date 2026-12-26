package pass

import "maps"

// AnalysisManager caches the results of analyses for the unit it serves and
// the units within it. It is not safe for concurrent use.
type AnalysisManager struct {
	cache map[key]entry
}

type key struct {
	analysis, unit any
}

type entry struct {
	result any
	cfg    bool
}

// NewAnalysisManager returns an analysis manager.
func NewAnalysisManager() *AnalysisManager {
	return &AnalysisManager{cache: map[key]entry{}}
}

// Invalidate drops the cached results that are not in preserved, those of the
// units within the unit included.
func (m *AnalysisManager) Invalidate(preserved Preserved) {
	maps.DeleteFunc(m.cache, func(_ key, e entry) bool {
		return preserved == None || preserved == CFG && !e.cfg
	})
}
