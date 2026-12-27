package compile

import (
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/types"
)

// Unit is what one compile reads: program data, module facts and a snapshot
// of function profiles only, never the live heap (L11).
type Unit struct {
	Address  int
	Function *types.Function
	Module   transform.Module
	// Continuation is where lowering finds a continuation's state.
	Continuation jit.ContinuationLayout
	// Profiles is the feedback snapshot the compile reads, for the root and
	// every function it joins.
	Profiles transform.Profiles
	// IP is the bytecode offset translation and lowering root at.
	IP int
	// OSR marks u as rooted at a loop header instead of the function's own
	// entry: IP alone cannot say this, since a header can sit at offset
	// 0 too.
	OSR bool
	// Marks numbers the points lowering records, so no two points compiled
	// for one Cache (jit.Cache.Marks) share a mark; nil numbers them from one.
	Marks *atomic.Uint64
}

// Compile translates u at its IP, optimizes it, and lowers it with m. A
// lowering that finds an inlined operation it cannot give its own state
// (ErrInlined) is compiled again without inlining.
func Compile(u Unit, m Machine) (*jit.Code, error) {
	c, err := build(u, m, true)
	if errors.Is(err, ErrInlined) {
		return build(u, m, false)
	}
	return c, err
}

func build(u Unit, m Machine, inline bool) (*jit.Code, error) {
	f, members, err := transform.Translate(u.Module, u.Profiles, u.Address, u.Function, u.IP)
	if errors.Is(err, transform.ErrUnsupported) {
		return nil, fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	if err != nil {
		return nil, fmt.Errorf("compile: translate: %w", err)
	}
	manager := pass.NewManager()
	if err := ssa.Verify(manager, f); err != nil {
		return nil, fmt.Errorf("compile: verify: %w", err)
	}

	pipeline := pass.NewPipeline[*ssa.Function]()
	pipeline.Add(passes(u, inline)...)
	if _, err := pipeline.Run(manager, f); err != nil {
		return nil, fmt.Errorf("compile: optimize: %w", err)
	}
	if err := ssa.Verify(manager, f); err != nil {
		return nil, fmt.Errorf("compile: verify: %w", err)
	}

	assembly, err := Lower(manager, f, u, m)
	if err != nil {
		return nil, err
	}
	c, err := jit.NewCode(m.Arch(), u.Address, u.IP, u.OSR, assembly)
	if err != nil {
		return nil, fmt.Errorf("compile: code: %w", err)
	}
	for _, address := range members {
		c.Deps = append(c.Deps, jit.Dep{Address: address, Generation: u.Profiles.Of(address).Generation})
	}
	return c, nil
}

// passes is u's pipeline: the speculative one, with leaf callees inlined when
// inline and the bounds checks no refuted guard keeps dropped (profiles
// Profile.Refuted), then the pass that boxes the results Return would.
func passes(u Unit, inline bool) []pass.Pass[*ssa.Function] {
	stages := transform.Speculate(u.Profiles, u.Function.Declared(), transform.NewBCEPass(u.Profiles))
	if inline {
		stages = append([]pass.Pass[*ssa.Function]{transform.NewInlinePass(u.Module)}, stages...)
	}
	return append(stages, transform.NewBoxPass(registers(u.Function)))
}
