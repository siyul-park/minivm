package compile

import (
	"fmt"

	"github.com/siyul-park/minivm/internal/graph"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/pass"
)

// facts are what lowering reads of a function: found before it emits a row,
// and not changed after.
type facts struct {
	f *ssa.Function
	// order is the blocks as they are emitted.
	order []int
	// loops is, per block, the body of its innermost loop, nil outside every
	// loop, and weights, per loop header, the work units an iteration spends.
	loops   []map[int]bool
	weights []int64
	defs    []ssa.Definition
	uses    []use
	// homes numbers the locals the deopt states name: the spill slot an exit
	// saves each in.
	homes map[int]int
}

// use is how a function reads one value.
type use struct {
	// count is the operations, terminators, edges and frames that read it.
	count int
	// looped reports a use in a loop, loaded one that needs a register, and
	// compared one as the second operand of an int.cmp, which may be an
	// immediate.
	looped, loaded, compared bool
	// remat marks a constant loaded at each use instead of held in a register
	// a call would force to spill.
	remat bool
}

// laid is f with the successors arrange visits in its order.
type laid struct {
	*ssa.Function
	succs [][]int
}

// grain is the SSA operations of a loop body one work unit stands for,
// counting those that emit code (not a state or a constant). A jit.Ledger
// price is measured against the native time a short loop's back edge saves,
// so an iteration spends its innermost body's operations over grain, rounded
// up and at least one unit. Every arm of a branching body counts, though one
// runs. A host-calling function loop calibrates it: a body that
// native code runs faster than stack code despite the served call spends the
// call's price.
const grain = 16

// Succ returns block's successors in arrange's visiting order.
func (g laid) Succ(block int) []int {
	return g.succs[block]
}

func newFacts(manager *pass.Manager, f *ssa.Function) (facts, error) {
	loops, weights := weigh(f, manager.Get(ssa.Loops, f))
	homes, err := homes(f)
	return facts{
		f: f, order: arrange(f, loops), loops: loops, weights: weights,
		defs: manager.Get(ssa.Definitions, f), uses: count(f, loops), homes: homes,
	}, err
}

// frame is the innermost frame of state, and false when state is none.
func (f *facts) frame(state ssa.Value) (ssa.Frame, bool) {
	frames := f.def(state).Frames
	if len(frames) == 0 {
		return ssa.Frame{}, false
	}
	return frames[len(frames)-1], true
}

// def is the operation that defines v, the zero one when none does.
func (f *facts) def(v ssa.Value) ssa.Operation {
	if v < 0 || int(v) >= len(f.defs) || f.defs[v].Index < 0 || f.defs[v].Block < 0 {
		return ssa.Operation{}
	}
	return f.f.Block(f.defs[v].Block).Operations[f.defs[v].Index]
}

// fused is the condition of the TermBrIf ending b when b's last operation
// defines it and nothing else uses it.
func (f *facts) fused(b ssa.Block) ssa.Value {
	n := len(b.Operations)
	if n == 0 || b.Terminator.Term != ssa.TermBrIf {
		return ssa.NoValue
	}
	if results := b.Operations[n-1].Results; len(results) == 1 && results[0] == b.Terminator.Args[0] && f.uses[results[0]].count == 1 {
		return results[0]
	}
	return ssa.NoValue
}

// weigh returns the body of each block's innermost loop and the work units an
// iteration of the loop each block heads spends, 0 for a block that heads none.
func weigh(f *ssa.Function, loops []graph.Loop) ([]map[int]bool, []int64) {
	inner, weights := make([]map[int]bool, f.Len()), make([]int64, f.Len())
	for _, loop := range loops {
		ops := 0
		for block := range loop.Body {
			if inner[block] != nil {
				continue
			}
			inner[block] = loop.Body
			for _, op := range f.Block(block).Operations {
				if op.Op != ssa.OpState && op.Op != ssa.OpConst {
					ops++
				}
			}
		}
		weights[loop.Header] = int64(max((ops+grain-1)/grain, 1))
	}
	return inner, weights
}

// count returns how f reads each value, and which constants to load at each use:
// a scalar or ref one when f has a call and no loop block uses it, as a loop
// keeps its constants in registers, and an integer zero only compared with,
// which the machine encodes as an immediate and never loads.
func count(f *ssa.Function, loops []map[int]bool) []use {
	uses, calls := make([]use, f.Values()), false
	read := func(block int, args []ssa.Value, compared bool) {
		for i, v := range args {
			u := &uses[v]
			u.count++
			u.compared = u.compared || compared && i == 1
			u.loaded = u.loaded || !compared || i != 1
			u.looped = u.looped || loops[block] != nil
		}
	}
	for id := range f.Len() {
		b := f.Block(id)
		for _, op := range b.Operations {
			calls = calls || op.Op == ssa.OpCall
			read(id, op.Args, op.Op == ssa.OpIntCmp)
			for _, frame := range op.Frames {
				for _, o := range frame.Stack {
					uses[o.Value].count++
				}
				for _, local := range frame.Locals {
					uses[local.Value].count++
				}
			}
		}
		read(id, b.Terminator.Args, false)
		for _, e := range b.Terminator.Edges {
			read(id, e.Args, false)
		}
	}
	for id := range f.Len() {
		for _, op := range f.Block(id).Operations {
			if op.Op != ssa.OpConst {
				continue
			}
			u, t := &uses[op.Results[0]], f.Type(op.Results[0])
			float := t == ssa.TypeF32 || t == ssa.TypeF64
			zero := op.Const == 0 && u.compared && !u.loaded && !float && t != ssa.TypeRef
			u.remat = zero || calls && !u.looped && !float
		}
	}
	return uses
}

// homes numbers the locals of the deopt states of f in the order they appear.
func homes(f *ssa.Function) (map[int]int, error) {
	homes := map[int]int{}
	for id := range f.Len() {
		for _, op := range f.Block(id).Operations {
			for _, frame := range op.Frames {
				if frame.Base != 0 && len(frame.Locals) > 0 {
					return nil, fmt.Errorf("%w: outer-frame deopt", ErrUnsupported)
				}
				for _, local := range frame.Locals {
					if _, ok := homes[local.Index]; !ok {
						homes[local.Index] = len(homes)
					}
				}
			}
		}
	}
	return homes, nil
}

// arrange orders f's blocks for lowering: a reverse postorder in which a
// two-way branch falls through, when it can, to the successor that stays in
// its innermost loop, whichever polarity the branch tests. Reverse postorder
// places the last successor a walk visits right after its block, so the walk
// visits that successor last.
func arrange(f *ssa.Function, loops []map[int]bool) []int {
	succs := make([][]int, f.Len())
	for block := range succs {
		succ := f.Succ(block)
		loop := loops[block]
		if f.Block(block).Terminator.Term == ssa.TermBrIf && len(succ) == 2 && loop != nil && loop[succ[0]] && !loop[succ[1]] {
			succ = []int{succ[1], succ[0]}
		}
		succs[block] = succ
	}
	return graph.Order(laid{f, succs})
}
