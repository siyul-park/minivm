package pass

// Pipeline runs an ordered sequence of transforms over an IR unit of type U,
// invalidating stale analyses between passes.
type Pipeline[U any] struct {
	passes []Pass[U]
}

// NewPipeline returns a pass pipeline.
func NewPipeline[U any]() *Pipeline[U] {
	return &Pipeline[U]{}
}

// Add appends transforms to the pipeline.
func (p *Pipeline[U]) Add(passes ...Pass[U]) {
	p.passes = append(p.passes, passes...)
}

// Run executes each transform in order and returns the transformed unit.
func (p *Pipeline[U]) Run(m *Manager, unit U) (U, error) {
	for _, pass := range p.passes {
		preserved, err := pass.Run(m, unit)
		if err != nil {
			m.Invalidate(false)
			return unit, err
		}
		m.Invalidate(preserved)
	}
	return unit, nil
}
