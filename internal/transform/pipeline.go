// Package transform contains bytecode/SSA translation and SSA rewrite passes.
package transform

import (
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/types"
)

// O1 folds constants, simplifies block params and merges, and removes dead code.
func O1() []pass.Pass[*ssa.Function] {
	return []pass.Pass[*ssa.Function]{NewFoldPass(), NewSimplifyPass(), NewDCEPass()}
}

// O2 adds elimination of common subexpressions and redundant guards to O1, and
// splits a branch on two type tests into one branch per test.
func O2() []pass.Pass[*ssa.Function] {
	return []pass.Pass[*ssa.Function]{NewFoldPass(), NewSimplifyPass(), NewCSEPass(), NewSplitPass(), NewDCEPass()}
}

// O3 adds slot forwarding, promotion and LICM to O2, and simplifies and folds
// again what promotion exposes. Its promotion is static, as a compile with no
// deopt requires.
func O3() []pass.Pass[*ssa.Function] {
	return []pass.Pass[*ssa.Function]{
		NewFoldPass(), NewSimplifyPass(), NewForwardPass(false), NewCSEPass(), NewDCEPass(), NewPromotePass(),
		NewSimplifyPass(), NewFoldPass(), NewLICMPass(), NewSplitPass(), NewDCEPass(),
	}
}

// Speculate is the JIT's pipeline: the passes of O3 that pay in native code,
// with a promotion that also speculates on the scalar kind of an any local,
// guarded at entry and refuted by profiles (see NewSpeculativePromotePass).
// late runs last, for a caller's own passes. Lowering needs no dead code
// removed.
func Speculate(profiles Profiles, declared []types.Type, late ...pass.Pass[*ssa.Function]) []pass.Pass[*ssa.Function] {
	return append([]pass.Pass[*ssa.Function]{
		NewSimplifyPass(), NewForwardPass(true), NewCSEPass(), NewSpeculativePromotePass(profiles, declared), NewFoldPass(), NewLICMPass(),
	}, late...)
}
