package compile

import (
	"errors"
	"fmt"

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
	Tier     jit.Tier
	// IP is the bytecode offset translation and lowering root at.
	IP int
	// OSR marks u as rooted at a loop header instead of the function's own
	// entry: IP alone cannot say this, since a header can sit at offset
	// 0 too.
	OSR bool
}

// Compile translates u at its IP, optimizes it for its tier, and lowers
// it with m. A lowering that finds an inlined operation it cannot give its
// own state (ErrInlined) is compiled again without inlining.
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

	stages := passes(u, inline)
	if stages == nil {
		return nil, fmt.Errorf("%w: tier %d", ErrUnsupported, u.Tier)
	}
	pipeline := pass.NewPipeline[*ssa.Function]()
	pipeline.Add(stages...)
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
	c, err := jit.NewCode(m.Arch(), u.Address, u.IP, u.OSR, u.Tier, assembly)
	if err != nil {
		return nil, fmt.Errorf("compile: code: %w", err)
	}
	for _, address := range members {
		c.Deps = append(c.Deps, jit.Dep{Address: address, Generation: u.Profiles.Of(address).Generation})
	}
	return c, nil
}

// passes is the tier's pipeline, then the pass that boxes the results Return
// would. Optimized also inlines leaf callees, when inline, and drops the
// bounds checks no refuted guard keeps (profiles Profile.Refuted).
func passes(u Unit, inline bool) []pass.Pass[*ssa.Function] {
	var stages []pass.Pass[*ssa.Function]
	switch u.Tier {
	case jit.Baseline:
		stages = transform.O1()
	case jit.Optimized:
		stages = transform.Speculate(u.Profiles, u.Function.Declared(), transform.NewBCEPass(u.Profiles))
		if inline {
			stages = append([]pass.Pass[*ssa.Function]{transform.NewInlinePass(u.Module)}, stages...)
		}
	default:
		return nil
	}
	return append(stages, transform.NewBoxPass(registers(u.Function)))
}
