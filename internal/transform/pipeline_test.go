package transform_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

// checked runs a pass over a manager that holds every analysis, and requires
// that what the pass reports preserved is what a new manager computes.
type checked struct {
	pass.Pass[*ssa.Function]
	t testing.TB
}

func (c checked) Run(m *pass.Manager, f *ssa.Function) (bool, error) {
	results(m, f)
	preserved, err := c.Pass.Run(m, f)
	if preserved {
		require.Equal(c.t, results(pass.NewManager(), f), results(m, f), fmt.Sprintf("%T", c.Pass))
	}
	return preserved, err
}

func results(m *pass.Manager, f *ssa.Function) []any {
	return []any{ssa.Order.Get(m, f), ssa.Dominance.Get(m, f), ssa.Loops.Get(m, f), ssa.Definitions.Get(m, f), ssa.Incoming.Get(m, f)}
}

func names(passes []pass.Pass[*ssa.Function]) []string {
	out := make([]string, len(passes))
	for i, p := range passes {
		out[i] = fmt.Sprintf("%T", p)
	}
	return out
}

func TestO1(t *testing.T) {
	require.Equal(t, names([]pass.Pass[*ssa.Function]{transform.NewFoldPass(), transform.NewSimplifyPass(), transform.NewDCEPass()}), names(transform.O1()))
}

func TestO2(t *testing.T) {
	require.Equal(t, names([]pass.Pass[*ssa.Function]{
		transform.NewFoldPass(), transform.NewSimplifyPass(), transform.NewCSEPass(), transform.NewGuardPass(), transform.NewSplitPass(), transform.NewDCEPass(),
	}), names(transform.O2()))

	t.Run("folds, deduplicates, eliminates a redundant guard, and sweeps the dead code left behind", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		array := b.Param(entry, ssa.TypeRef)

		x, y := b.Value(ssa.TypeI32), b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 2, Results: []ssa.Value{x}})
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 3, Results: []ssa.Value{y}})
		sum1 := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpIntAdd, Args: []ssa.Value{x, y}, State: deoptState(b, entry), Results: []ssa.Value{sum1}})
		sum2 := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpIntAdd, Args: []ssa.Value{x, y}, State: deoptState(b, entry), Results: []ssa.Value{sum2}})

		unused := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 99, Results: []ssa.Value{unused}})

		state := b.Value(ssa.TypeState)
		b.Add(entry, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1}}, Results: []ssa.Value{state}})
		first := b.Value(ssa.TypeRef)
		b.Add(entry, ssa.Operation{Op: ssa.OpGuardShape, Shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindI32}, Args: []ssa.Value{array}, State: state, Results: []ssa.Value{first}})
		second := b.Value(ssa.TypeRef)
		b.Add(entry, ssa.Operation{Op: ssa.OpGuardShape, Shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindI32}, Args: []ssa.Value{array}, State: state, Results: []ssa.Value{second}})

		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{sum1, sum2, second}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		pipeline := pass.NewPipeline[*ssa.Function]()
		for _, p := range transform.O2() {
			pipeline.Add(p)
		}
		out, err := pipeline.Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.Same(t, fn, out)
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		got := ssa.Format(fn)
		require.NotContains(t, got, "int.add")
		require.NotContains(t, got, "const 99")
		require.Equal(t, 1, strings.Count(got, "guard.shape"))

		require.Equal(t, 1, strings.Count(got, "const 5"))
	})
}

func TestO3(t *testing.T) {
	base := []pass.Pass[*ssa.Function]{
		transform.NewFoldPass(), transform.NewSimplifyPass(), transform.NewForwardPass(), transform.NewCSEPass(), transform.NewGuardPass(),
		transform.NewDCEPass(), transform.NewPromotePass(), transform.NewSimplifyPass(), transform.NewFoldPass(), transform.NewLICMPass(), transform.NewSplitPass(),
	}

	t.Run("ends with dead-code removal", func(t *testing.T) {
		require.Equal(t, names(append(base[:len(base):len(base)], transform.NewDCEPass())), names(transform.O3()))
	})

	t.Run("runs late passes before the last dead-code removal", func(t *testing.T) {
		late := transform.NewBCEPass(transform.Profiles{})
		want := append(base[:len(base):len(base)], late, transform.NewDCEPass())
		require.Equal(t, names(want), names(transform.O3(late)))
	})

	t.Run("hoists a loop-invariant computation once CSE has unified a redundant guard, and DCE sweeps the rest", func(t *testing.T) {
		b := ssa.New("f")
		pre, header, body, exit := b.Block(), b.Block(), b.Block(), b.Block()
		array := b.Param(pre, ssa.TypeRef)
		x, y := b.Param(pre, ssa.TypeI32), b.Param(pre, ssa.TypeI32)

		bound := b.Value(ssa.TypeI32)
		b.Add(pre, ssa.Operation{Op: ssa.OpConst, Const: 10, Results: []ssa.Value{bound}})
		zero := b.Value(ssa.TypeI32)
		b.Add(pre, ssa.Operation{Op: ssa.OpConst, Const: 0, Results: []ssa.Value{zero}})
		b.Term(pre, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: header, Args: []ssa.Value{zero}}}})

		counter := b.Param(header, ssa.TypeI32)
		cond := b.Value(ssa.TypeI1)
		b.Add(header, ssa.Operation{Op: ssa.OpIntCmp, Cond: ssa.CondSLT, Args: []ssa.Value{counter, bound}, State: deoptState(b, pre), Results: []ssa.Value{cond}})
		b.Term(header, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{cond}, Edges: []ssa.Edge{{Block: body}, {Block: exit}}})

		sum := b.Value(ssa.TypeI32)
		b.Add(body, ssa.Operation{Op: ssa.OpIntAdd, Args: []ssa.Value{x, y}, State: deoptState(b, pre), Results: []ssa.Value{sum}})
		state := b.Value(ssa.TypeState)
		b.Add(body, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1}}, Results: []ssa.Value{state}})
		guardA := b.Value(ssa.TypeRef)
		b.Add(body, ssa.Operation{Op: ssa.OpGuardShape, Shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindI32}, Args: []ssa.Value{array}, State: state, Results: []ssa.Value{guardA}})
		guardB := b.Value(ssa.TypeRef)
		b.Add(body, ssa.Operation{Op: ssa.OpGuardShape, Shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindI32}, Args: []ssa.Value{array}, State: state, Results: []ssa.Value{guardB}})
		length := b.Value(ssa.TypeI32)
		b.Add(body, ssa.Operation{Op: ssa.OpArrayLen, Args: []ssa.Value{guardB}, State: deoptState(b, pre), Results: []ssa.Value{length}})
		next := b.Value(ssa.TypeI32)
		b.Add(body, ssa.Operation{Op: ssa.OpIntAdd, Args: []ssa.Value{counter, sum}, State: deoptState(b, pre), Results: []ssa.Value{next}})
		b.Term(body, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: header, Args: []ssa.Value{next}}}})

		b.Term(exit, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{counter}})
		fn := b.Build()
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		pipeline := pass.NewPipeline[*ssa.Function]()
		for _, p := range transform.O3() {
			pipeline.Add(p)
		}
		out, err := pipeline.Run(pass.NewManager(), fn)

		require.NoError(t, err)
		require.Same(t, fn, out)
		require.NoError(t, ssa.Verify(pass.NewManager(), fn))

		got := ssa.Format(fn)
		require.Equal(t, 1, strings.Count(got, "guard.shape"))
		require.Equal(t, 2, strings.Count(got, "int.add"))
		require.Equal(t, 1, strings.Count(blockChunk(got, 0), "int.add"))
	})

	t.Run("reports preserved only what a new manager computes", func(t *testing.T) {
		files, err := filepath.Glob("../../benchmarks/fixtures/*.mvm")
		require.NoError(t, err)
		require.NotEmpty(t, files)
		for _, file := range files {
			source, err := os.Open(file)
			require.NoError(t, err)
			prog, err := program.Parse(source)
			require.NoError(t, err)
			require.NoError(t, source.Close())
			pipeline := pass.NewPipeline[*ssa.Function]()
			for _, p := range transform.O3() {
				pipeline.Add(checked{p, t})
			}
			_, err = transform.NewSSAPass(pipeline, true).Run(pass.NewManager(), prog)
			require.NoError(t, err, filepath.Base(file))
		}
	})
}

func TestSpeculate(t *testing.T) {
	t.Run("is O3 with a promotion that speculates, running late passes before the last dead-code removal", func(t *testing.T) {
		late := transform.NewBCEPass(transform.Profiles{})
		got := transform.Speculate(transform.Profiles{}, late)
		require.Equal(t, names(transform.O3(late)), names(got))
		at := slices.IndexFunc(got, func(p pass.Pass[*ssa.Function]) bool { _, ok := p.(*transform.PromotePass); return ok })
		require.GreaterOrEqual(t, at, 0)
		require.Equal(t, transform.NewSpeculativePromotePass(transform.Profiles{}), got[at])
	})
}
