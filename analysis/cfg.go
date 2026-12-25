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

type outcome struct {
	graph *Graph
	err   error
}

var graphs = &pass.Analysis[*types.Function, outcome]{Run: func(_ *pass.Manager, function *types.Function) outcome {
	g, err := cfg.New(function.Code, function.Handlers)
	return outcome{g, err}
}}

// CFG returns the control-flow graph of function, which m caches.
func CFG(m *pass.Manager, function *types.Function) (*Graph, error) {
	r := graphs.Get(m, function)
	return r.graph, r.err
}
