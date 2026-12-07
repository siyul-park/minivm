package transform

import (
	"errors"
	"slices"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"
)

// SSAPass translates, optimizes, and re-emits expressible functions.
type SSAPass struct {
	pipeline *pass.Pipeline[*ssa.Function]
	inline   bool
}

type pool struct {
	prog    *program.Program
	boxed   []types.Boxed
	objects Objects
	at      map[types.Boxed]int
	// callees resolves a function to a copy made before any round trip
	// rewrites it, which the inliner reads: a rewrite later rolled back must
	// leave no trace in a caller.
	callees Objects
}

// change is a function rewritten by a round trip; a nil function is the
// module body.
type change struct {
	function      *types.Function
	before, after original
}

// original is the code, locals, and source positions of a function before a
// round trip.
type original struct {
	code      []byte
	locals    []types.Type
	positions []instr.Position
}

var _ pass.Pass[*program.Program] = (*SSAPass)(nil)

// NewSSAPass returns an SSA round-trip pass. Each function first has each call
// of a pure scalar leaf that cannot trap inlined, when inline, and its deopt
// states stripped, which emission never reads, then runs pipeline.
func NewSSAPass(pipeline *pass.Pipeline[*ssa.Function], inline bool) *SSAPass {
	return &SSAPass{pipeline: pipeline, inline: inline}
}

// Run applies the SSA round trip. The program is verified once afterwards.
// On a fault every changed function is restored and the program verified
// again: if it still fails the input was invalid and comes back unchanged.
// Otherwise each changed function is reapplied alone and kept only if the
// program still verifies, so a function whose emitted code would fail
// verification is left as it was.
func (p *SSAPass) Run(_ *pass.Manager, prog *program.Program) (bool, error) {
	constants := newPool(prog)
	size := len(prog.Constants)
	if p.inline {
		constants.callees = Objects{}
		for ref, object := range constants.objects {
			if object.Function != nil {
				snapshot := *object.Function
				object.Function = &snapshot
			}
			constants.callees[ref] = object
		}
	}

	manager := pass.NewManager()

	var changes []change
	root := &types.Function{Typ: &types.FunctionType{}, Locals: prog.Locals, Code: prog.Code, Handlers: prog.Handlers, Positions: prog.Positions}
	before := original{root.Code, root.Locals, root.Positions}
	changed, err := p.roundtrip(manager, constants, 0, root)
	if err != nil {
		return false, err
	}
	if changed {
		prog.Code, prog.Locals, prog.Positions = root.Code, root.Locals, root.Positions
		changes = append(changes, change{before: before, after: original{root.Code, root.Locals, root.Positions}})
	}
	seen := map[*types.Function]bool{}
	for i, v := range prog.Constants {
		function, ok := v.(*types.Function)
		if !ok || seen[function] {
			continue
		}
		seen[function] = true
		before := original{function.Code, function.Locals, function.Positions}
		done, err := p.roundtrip(manager, constants, i+1, function)
		if err != nil {
			return false, err
		}
		if done {
			changes = append(changes, change{function: function, before: before, after: original{function.Code, function.Locals, function.Positions}})
		}
	}

	kept := len(changes)
	if kept > 0 && program.Verify(prog) != nil {
		for _, c := range changes {
			c.use(prog, c.before)
		}
		kept = 0
		if program.Verify(prog) == nil {
			for _, c := range changes {
				c.use(prog, c.after)
				if program.Verify(prog) != nil {
					c.use(prog, c.before)
					continue
				}
				kept++
			}
		}
	}
	if kept == 0 {
		prog.Constants = prog.Constants[:size]
	}
	return kept == 0, nil
}

// use sets the code, locals, and positions of the changed function.
func (c change) use(prog *program.Program, o original) {
	if c.function == nil {
		prog.Code, prog.Locals, prog.Positions = o.code, o.locals, o.positions
		return
	}
	c.function.Code, c.function.Locals, c.function.Positions = o.code, o.locals, o.positions
}

func newPool(prog *program.Program) *pool {
	p := &pool{
		prog:    prog,
		boxed:   make([]types.Boxed, len(prog.Constants)),
		objects: Objects{},
		at:      map[types.Boxed]int{},
	}
	for i, v := range prog.Constants {
		boxed, ok := box(v)
		if !ok {
			boxed = types.BoxRef(i + 1)
			p.objects[i+1] = resolved(v)
		}
		p.boxed[i] = boxed
		if _, seen := p.at[boxed]; !seen {
			p.at[boxed] = i
		}
	}
	MarkSuspends(p.module())
	return p
}

func (p *SSAPass) roundtrip(manager *pass.Manager, constants *pool, address int, function *types.Function) (bool, error) {
	if !expressible(function) {
		return false, nil
	}
	f, _, err := Translate(constants.module(), nil, address, function, 0)
	if errors.Is(err, ErrUnsupported) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if p.inline {
		module := constants.module()
		module.Objects = constants.callees
		if _, err := (&InlinePass{module: module, trapless: true}).Run(manager, f); err != nil {
			return false, err
		}
	}
	if _, err := NewStripPass().Run(manager, f); err != nil {
		return false, err
	}
	if _, err := p.pipeline.Run(manager, f); err != nil {
		return false, err
	}
	out, ok := emit(f, constants, address == 0, function)
	if !ok || (len(out.locals) == 0 && slices.Equal(out.code, function.Code)) {
		return false, nil
	}
	function.Code, function.Positions = out.code, out.positions
	if len(out.locals) > 0 {
		function.Locals = append(slices.Clone(function.Locals), out.locals...)
	}
	return true, nil
}

func (p *pool) module() Module {
	return Module{
		Constants: p.boxed,
		Globals:   types.Kinds(p.prog.Globals),
		Objects:   p.objects,
		Types:     p.prog.Types,
		Tags:      p.prog.Tags,
	}
}

// typeOf returns the type of the object the ref cell c names, or nil when the
// pool knows none.
func (p *pool) typeOf(c types.Boxed) types.Type {
	if c == types.BoxedNull || c.Kind() != types.KindRef {
		return nil
	}
	object := p.objects[c.Ref()]
	switch {
	case object.Array != nil:
		return object.Array
	case object.Struct != nil:
		return object.Struct
	case object.Function != nil && object.Function.Typ != nil:
		return object.Function.Typ
	default:
		return nil
	}
}

func (p *pool) intern(c types.Boxed) (int, bool) {
	if at, ok := p.at[c]; ok {
		return at, true
	}
	if c.Kind() == types.KindRef {
		return 0, false
	}
	at := len(p.prog.Constants)
	p.prog.Constants = append(p.prog.Constants, types.Unbox(c))
	p.boxed = append(p.boxed, c)
	p.at[c] = at
	return at, true
}

// expressible reports whether emit can rewrite function: its handler table
// holds byte offsets that a rewrite would invalidate, a RETURN_CALL ends in a
// frame reuse that only native execution lowers, and of the continuation
// operations only a RESUME can translate, to a walker step, while any other
// RESUME translates to a call native code runs or the interpreter serves,
// which emit declines.
func expressible(function *types.Function) bool {
	if len(function.Handlers) > 0 {
		return false
	}
	ok := true
	instr.ForEach(function.Code, func(_ int, inst instr.Instruction) bool {
		switch inst.Opcode() {
		case instr.SUSPEND, instr.RESUME_THROW, instr.RETURN_CALL:
			ok = false
			return false
		default:
			return true
		}
	})
	return ok
}

func box(v types.Value) (types.Boxed, bool) {
	switch v := v.(type) {
	case types.Boxed:
		return v, v.Kind() != types.KindRef
	case types.I1:
		return types.BoxI1(bool(v)), true
	case types.I8:
		return types.BoxI8(int8(v)), true
	case types.I32:
		return types.BoxI32(int32(v)), true
	case types.I64:
		return types.BoxI64(int64(v)), types.IsBoxable(int64(v))
	case types.F32:
		return types.BoxF32(float32(v)), true
	case types.F64:
		return types.BoxF64(float64(v)), true
	default:
		return 0, false
	}
}

func resolved(v types.Value) Object {
	switch v := v.(type) {
	case *types.Function:
		return Object{Function: v}
	case *types.Struct:
		return Object{Struct: v.Typ}
	case types.I64:
		return Object{I64: &v}
	default:
		if at, ok := v.Type().(*types.ArrayType); ok {
			return Object{Array: at}
		}
		return Object{}
	}
}
