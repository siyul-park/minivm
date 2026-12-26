// Package optimize composes the configured optimization pipeline.
package optimize

import (
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/program"
)

// Optimizer runs the selected optimization level.
type Optimizer struct {
	pipeline *pass.Pipeline[*program.Program]

	level Level
}

// Level selects the optimization pipeline.
type Level int

// Optimization levels.
const (
	O0 Level = iota
	O1
	O2
	O3
)

// New returns an optimizer at level.
func New(level Level) *Optimizer {
	o := &Optimizer{
		pipeline: pass.NewPipeline[*program.Program](),
		level:    level,
	}

	o.pipeline.Add(o.passes()...)

	return o
}

// Optimize runs the configured passes in place and returns prog.
func (o *Optimizer) Optimize(prog *program.Program) (*program.Program, error) {
	_, err := o.pipeline.Run(pass.NewAnalysisManager(), prog)
	return prog, err
}

// Level returns the configured optimization level.
func (o *Optimizer) Level() Level {
	return o.level
}

// Add appends program-level passes.
func (o *Optimizer) Add(passes ...pass.Pass[*program.Program]) {
	o.pipeline.Add(passes...)
}

func (o *Optimizer) passes() []pass.Pass[*program.Program] {
	switch o.level {
	case O1:
		return compose(transform.O1(), false)
	case O2:
		return compose(transform.O2(), false)
	case O3:
		return compose(transform.O3(), true)
	default:
		return nil
	}
}

func compose(passes []pass.Pass[*ssa.Function], inline bool) []pass.Pass[*program.Program] {
	pipeline := pass.NewPipeline[*ssa.Function]()
	pipeline.Add(passes...)
	return []pass.Pass[*program.Program]{transform.NewSSAPass(pipeline, inline), transform.NewCompactPass()}
}
