package transform_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/types"
)

// boundedLoop is `for i := init; i < limit; i += step { a[index] }` over a
// sliced i32 array a, its header entry state at ip 2.
type boundedLoop struct {
	init, step, limit uint64
	// length makes the limit array.len of a instead of a constant.
	length bool
	// variable makes the step a preheader parameter instead of a constant.
	variable bool
	// offset indexes a at i+1 instead of i.
	offset bool
	// second adds a body block that reads a second array at i.
	second bool
	// test is the header compare, its operands in order (i, limit) unless
	// swapped.
	test    ssa.Cond
	swapped bool
}

const (
	preheaderBlock = iota
	headerBlock
)

func (l boundedLoop) build() *ssa.Function {
	b := ssa.New("f")
	pre, header, body, exit := b.Block(), b.Block(), b.Block(), b.Block()
	array := b.Param(pre, ssa.TypeRef)
	entry := b.Value(ssa.TypeState)
	b.Add(pre, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1, IP: 1}}, Results: []ssa.Value{entry}})
	guarded, sliced := b.Value(ssa.TypeRef), b.Value(ssa.TypeRef)
	b.Add(pre, ssa.Operation{Op: ssa.OpGuardShape, Shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindI32}, Args: []ssa.Value{array}, State: entry, Results: []ssa.Value{guarded}})
	b.Add(pre, ssa.Operation{Op: ssa.OpArrayView, Args: []ssa.Value{guarded}, Results: []ssa.Value{sliced}})
	other := sliced
	if l.second {
		param := b.Param(pre, ssa.TypeRef)
		checked := b.Value(ssa.TypeRef)
		other = b.Value(ssa.TypeRef)
		b.Add(pre, ssa.Operation{Op: ssa.OpGuardShape, Shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindI32}, Args: []ssa.Value{param}, State: entry, Results: []ssa.Value{checked}})
		b.Add(pre, ssa.Operation{Op: ssa.OpArrayView, Args: []ssa.Value{checked}, Results: []ssa.Value{other}})
	}
	init, limit, step := b.Value(ssa.TypeI32), b.Value(ssa.TypeI32), b.Value(ssa.TypeI32)
	b.Add(pre, ssa.Operation{Op: ssa.OpConst, Const: l.init, Results: []ssa.Value{init}})
	if l.length {
		b.Add(pre, ssa.Operation{Op: ssa.OpArrayLen, Args: []ssa.Value{sliced}, State: entry, Results: []ssa.Value{limit}})
	} else {
		b.Add(pre, ssa.Operation{Op: ssa.OpConst, Const: l.limit, Results: []ssa.Value{limit}})
	}
	if l.variable {
		b.Add(pre, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Index: 1}, Results: []ssa.Value{step}})
	} else {
		b.Add(pre, ssa.Operation{Op: ssa.OpConst, Const: l.step, Results: []ssa.Value{step}})
	}
	b.Term(pre, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: header, Args: []ssa.Value{init}}}})

	i := b.Param(header, ssa.TypeI32)
	at := b.Value(ssa.TypeState)
	b.Add(header, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1, IP: 2, Stack: []ssa.Operand{{Value: i}, {Value: limit}}}}, Results: []ssa.Value{at}})
	cond := b.Value(ssa.TypeI1)
	args := []ssa.Value{i, limit}
	if l.swapped {
		args = []ssa.Value{limit, i}
	}
	b.Add(header, ssa.Operation{Op: ssa.OpIntCmp, Cond: l.test, Args: args, State: at, Results: []ssa.Value{cond}})
	edges := []ssa.Edge{{Block: exit}, {Block: body}}
	if l.test == ssa.CondSLT || l.test == ssa.CondSGT {
		edges = []ssa.Edge{{Block: body}, {Block: exit}}
	}
	b.Term(header, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{cond}, Edges: edges})

	index := i
	if l.offset {
		index = b.Value(ssa.TypeI32)
		b.Add(body, ssa.Operation{Op: ssa.OpIntAdd, Args: []ssa.Value{i, step}, State: at, Results: []ssa.Value{index}})
	}
	element, next := b.Value(ssa.TypeI32), b.Value(ssa.TypeI32)
	b.Add(body, ssa.Operation{Op: ssa.OpArrayGet, Args: []ssa.Value{sliced, index}, State: at, Results: []ssa.Value{element}})
	b.Add(body, ssa.Operation{Op: ssa.OpIntAdd, Args: []ssa.Value{i, step}, State: at, Results: []ssa.Value{next}})
	latch := body
	if l.second {
		latch = b.Block()
		b.Term(body, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: latch}}})
		b.Add(latch, ssa.Operation{Op: ssa.OpArrayGet, Args: []ssa.Value{other, index}, State: at, Results: []ssa.Value{b.Value(ssa.TypeI32)}})
	}
	b.Term(latch, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: header, Args: []ssa.Value{next}}}})
	b.Term(exit, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{i}})
	return b.Build()
}

func TestNewBCEPass(t *testing.T) {
	var p pass.Pass[*ssa.Function] = transform.NewBCEPass(nil)
	require.NotNil(t, p)
}

func TestBCEPass_Run(t *testing.T) {
	counted := boundedLoop{init: 0, step: 1, limit: 256, test: ssa.CondSGE}
	minus := uint64(uint32(math.MaxUint32))
	tests := []struct {
		name    string
		loop    boundedLoop
		refuted transform.Profiles
		// guards counts the guard.bounds in the preheader, bounds the array
		// accesses indexed by a bound of the header's induction variable.
		guards, bounds int
	}{
		{name: "bounds an index below a constant limit behind a preheader guard", loop: counted, guards: 1, bounds: 1},
		{name: "guards two arrays in the order of the blocks that read them", loop: boundedLoop{step: 1, limit: 256, test: ssa.CondSGE, second: true}, guards: 2, bounds: 2},
		{name: "bounds an index below a stay-on-true compare", loop: boundedLoop{step: 1, limit: 256, test: ssa.CondSLT}, guards: 1, bounds: 1},
		{name: "bounds an index below a swapped compare", loop: boundedLoop{step: 1, limit: 256, test: ssa.CondSLE, swapped: true}, guards: 1, bounds: 1},
		{name: "bounds an index stepping by a constant that cannot wrap past the limit", loop: boundedLoop{init: 2, step: 3, limit: 256, test: ssa.CondSGE}, guards: 1, bounds: 1},
		{name: "guards an index below the array's own length", loop: boundedLoop{step: 1, length: true, test: ssa.CondSGE}, guards: 1, bounds: 1},
		{name: "leaves an index starting negative", loop: boundedLoop{init: minus, step: 1, limit: 256, test: ssa.CondSGE}},
		{name: "leaves an index stepping by a variable", loop: boundedLoop{step: 1, limit: 256, variable: true, test: ssa.CondSGE}},
		{name: "leaves an index whose step could wrap past a constant limit", loop: boundedLoop{step: 2, limit: math.MaxInt32, test: ssa.CondSGE}},
		{name: "leaves an index stepping by more than one below the array's length", loop: boundedLoop{step: 2, length: true, test: ssa.CondSGE}},
		{name: "leaves an index that is not the induction variable", loop: boundedLoop{step: 1, limit: 256, offset: true, test: ssa.CondSGE}},
		{name: "leaves an unsigned compare", loop: boundedLoop{step: 1, limit: 256, test: ssa.CondUGE}},
		{name: "leaves a loop whose header entry a guard refuted", loop: counted, refuted: transform.Profiles{1: {Refuted: map[int]bool{2: true}}}},
		{name: "bounds a loop whose header offset only another function refuted", loop: counted, refuted: transform.Profiles{2: {Refuted: map[int]bool{2: true}}}, guards: 1, bounds: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fn := tt.loop.build()
			require.NoError(t, ssa.Verify(pass.NewAnalysisManager(), fn))

			_, err := transform.NewBCEPass(tt.refuted).Run(pass.NewAnalysisManager(), fn)

			require.NoError(t, err)
			require.NoError(t, ssa.Verify(pass.NewAnalysisManager(), fn))
			out := ssa.Format(fn)
			induction := fn.Block(headerBlock).Params[0]
			require.Equal(t, tt.guards, strings.Count(out, "guard.bounds"), out)
			require.Equal(t, tt.guards, strings.Count(blockChunk(out, preheaderBlock), "guard.bounds"), out)
			require.Equal(t, tt.bounds, strings.Count(out, "array.bound v"), out)
			require.Equal(t, tt.bounds, strings.Count(out, fmt.Sprintf("array.bound v%d,", induction)), out)
			// An order taken from a map shows only in some runs.
			for range 100 {
				again := tt.loop.build()
				_, err := transform.NewBCEPass(tt.refuted).Run(pass.NewAnalysisManager(), again)
				require.NoError(t, err)
				require.Equal(t, out, ssa.Format(again))
			}
		})
	}
}
