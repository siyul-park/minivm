package transform

import (
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/types"
)

// O1 folds constants, simplifies block params and merges, and removes dead code. It is the JIT's Baseline tier.
func O1() []pass.Pass[*ssa.Function] {
	return []pass.Pass[*ssa.Function]{NewFoldPass(), NewSimplifyPass(), NewDCEPass()}
}

// O2 adds common subexpression and redundant guard elimination to O1, and
// splits a branch on two type tests into one branch per test.
func O2() []pass.Pass[*ssa.Function] {
	return []pass.Pass[*ssa.Function]{NewFoldPass(), NewSimplifyPass(), NewCSEPass(), NewGuardPass(), NewSplitPass(), NewDCEPass()}
}

// O3 adds slot forwarding, promotion and LICM to O2, and simplifies and folds
// again what promotion exposes. late runs before the last dead-code removal,
// for a caller's own passes. Its promotion is static, as a compile with no
// deopt requires.
func O3(late ...pass.Pass[*ssa.Function]) []pass.Pass[*ssa.Function] {
	return optimized(NewPromotePass(), late)
}

// Speculate is O3 whose promotion also speculates on the scalar kind of an
// any local, guarded at entry and refuted by profiles (see
// NewSpeculativePromotePass). It is the JIT's Optimized tier, whose late pass
// reads profiles.
func Speculate(profiles Profiles, declared []types.Type, late ...pass.Pass[*ssa.Function]) []pass.Pass[*ssa.Function] {
	return optimized(NewSpeculativePromotePass(profiles, declared), late)
}

func optimized(promote *PromotePass, late []pass.Pass[*ssa.Function]) []pass.Pass[*ssa.Function] {
	passes := []pass.Pass[*ssa.Function]{
		NewFoldPass(), NewSimplifyPass(), NewForwardPass(), NewCSEPass(), NewGuardPass(),
		NewDCEPass(), promote, NewSimplifyPass(), NewFoldPass(), NewLICMPass(), NewSplitPass(),
	}
	passes = append(passes, late...)
	return append(passes, NewDCEPass())
}
