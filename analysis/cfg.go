package analysis

import (
	"github.com/siyul-park/minivm/internal/cfg"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/types"
)

// The control-flow graph of bytecode.
type (
	Graph     = cfg.Graph
	Block     = cfg.Block
	JumpError = cfg.JumpError
)

// Result is the control-flow graph of a function, or why its code has none.
type Result struct {
	Graph *Graph
	Err   error
}

// CFG is the control-flow graph of a function.
var CFG = &pass.Analysis[*types.Function, Result]{Run: func(_ *pass.AnalysisManager, function *types.Function) Result {
	g, err := cfg.New(function.Code, function.Handlers)
	return Result{g, err}
}}
