package analysis

import (
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/types"
)

type outcome struct {
	blocks []*BasicBlock
	err    error
}

var graphs = &pass.Analysis[*types.Function, outcome]{Run: func(_ *pass.Manager, function *types.Function) outcome {
	blocks, err := Blocks(function)
	return outcome{blocks, err}
}}

// CFG returns the control-flow blocks of function, which m caches.
func CFG(m *pass.Manager, function *types.Function) ([]*BasicBlock, error) {
	r := graphs.Get(m, function)
	return r.blocks, r.err
}
