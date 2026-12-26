package pass

// Pipeline runs an ordered sequence of transforms over an IR unit of type U,
// invalidating stale analyses between passes. It is itself a Pass.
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

// Run runs each pass in order and reports what all of them preserved.
func (p *Pipeline[U]) Run(m *AnalysisManager, unit U) (Preserved, error) {
	preserved := All
	for _, pass := range p.passes {
		kept, err := pass.Run(m, unit)
		if err != nil {
			kept = None
		}
		m.Invalidate(kept)
		preserved = min(preserved, kept)
		if err != nil {
			return preserved, err
		}
	}
	return preserved, nil
}
