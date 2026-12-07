package program

import (
	"fmt"
	"iter"
	"slices"
	"strings"

	"github.com/siyul-park/minivm/types"

	"github.com/siyul-park/minivm/instr"
)

// Program is a loadable unit: top-level code plus its local, global, constant, type, and tag pools and exception handlers.
type Program struct {
	Code      []byte
	Locals    []types.Type
	Globals   []types.Type
	Constants []types.Value
	Types     []types.Type
	Tags      []*types.Tag
	Handlers  []instr.Handler
	Positions []instr.Position
	Imports   []Symbol
	Exports   []Symbol
	Origins   []Origin
}

// Origin is the first slot one link input holds in each pool. Only Link writes
// origins and the VM never reads them; they let a debugger attribute a slot to
// its input. No origins means one input starting at 0.
type Origin struct {
	Constants int
	Globals   int
	Tags      int
}

// Symbol names slot Index of space Space for linking. Name is uninterpreted.
type Symbol struct {
	Name  string
	Space instr.Space
	Index int
}

// WithConstants sets the constant pool.
func WithConstants(consts ...types.Value) func(*Program) {
	return func(p *Program) {
		p.Constants = consts
	}
}

// WithTypes sets the type pool.
func WithTypes(types ...types.Type) func(*Program) {
	return func(p *Program) {
		p.Types = types
	}
}

// WithTags sets the control tag pool.
func WithTags(tags ...*types.Tag) func(*Program) {
	return func(p *Program) {
		p.Tags = tags
	}
}

// WithLocals declares the entry frame's local scratch slots, addressable by
// LOCAL_* at the top level just as a function's locals are. It lets a compiler
// hold module-level temporaries in frame locals instead of reserving globals.
func WithLocals(locals ...types.Type) func(*Program) {
	return func(p *Program) {
		p.Locals = locals
	}
}

// WithGlobals declares the module's global slots and their types, forming the
// fixed global table addressed by GLOBAL_GET/SET/TEE; GLOBAL_* past the
// declared count traps. Declaring globals gives each interpreter a pre-sized,
// kind-stable global table so GLOBAL_GET/SET emit native traces at the top
// level. Seed per-run input into a declared slot with Interpreter.SetGlobal
// before Run.
func WithGlobals(globals ...types.Type) func(*Program) {
	return func(p *Program) {
		p.Globals = globals
	}
}

// WithHandlers attaches the exception table for the top-level code (slot 0).
func WithHandlers(handlers ...instr.Handler) func(*Program) {
	return func(p *Program) {
		p.Handlers = handlers
	}
}

// WithPositions attaches the source positions for the top-level code (slot 0).
func WithPositions(positions ...instr.Position) func(*Program) {
	return func(p *Program) {
		p.Positions = positions
	}
}

// New returns a program for instrs configured by options.
func New(instrs []instr.Instruction, options ...func(*Program)) *Program {
	p := &Program{Code: instr.Marshal(instrs)}
	for _, opt := range options {
		opt(p)
	}
	return p
}

// Lookup returns the export named name.
func (p *Program) Lookup(name string) (Symbol, bool) {
	for _, sym := range p.Exports {
		if sym.Name == name {
			return sym, true
		}
	}
	return Symbol{}, false
}

// Module returns the top-level code as a function taking and returning nothing,
// sharing p's code, locals, handlers, and positions.
func (p *Program) Module() *types.Function {
	return &types.Function{Typ: &types.FunctionType{}, Locals: p.Locals, Code: p.Code, Handlers: p.Handlers, Positions: p.Positions}
}

// Values yields every value reachable from p.Constants with the index of the
// top-level constant it hangs from: each constant in slot order, then the
// elements of an array, map, or struct literal depth-first. A value reachable
// from several positions is yielded once, at its first.
func (p *Program) Values() iter.Seq2[int, types.Value] {
	return func(yield func(int, types.Value) bool) {
		seen := make(map[any]bool)
		var walk func(slot int, v types.Value) bool
		walk = func(slot int, v types.Value) bool {
			if id, ok := types.Identity(v); ok {
				if seen[id] {
					return true
				}
				seen[id] = true
			}
			if !yield(slot, v) {
				return false
			}
			elems, _ := children(v)
			for _, elem := range elems {
				if !walk(slot, elem) {
					return false
				}
			}
			return true
		}
		for slot, v := range p.Constants {
			if !walk(slot, v) {
				return
			}
		}
	}
}

// Clone returns a snapshot that shares no mutable state with p: Code, Locals,
// Globals, Constants, Types, Tags, Handlers, Positions, Imports, and Exports get fresh slices, and the constant
// graph is copied. Every *types.Function, including one nested in an array,
// map, or struct literal, is replaced by a copy owning its Code, Locals,
// Captures, Handlers, and Positions; literals are rebuilt around copied children and other
// mutable constants are cloned (types.Clone). An object reachable from several
// positions is copied once, so the snapshot shares it as p does. Type objects,
// including each function's signature, stay shared and must not be mutated; Tags
// shares its *types.Tag pointers, which are identity. A
// nil receiver returns nil.
func (p *Program) Clone() *Program {
	if p == nil {
		return nil
	}
	c := &Program{
		Code:      slices.Clone(p.Code),
		Locals:    slices.Clone(p.Locals),
		Globals:   slices.Clone(p.Globals),
		Constants: slices.Clone(p.Constants),
		Types:     slices.Clone(p.Types),
		Tags:      slices.Clone(p.Tags),
		Handlers:  slices.Clone(p.Handlers),
		Positions: slices.Clone(p.Positions),
		Imports:   slices.Clone(p.Imports),
		Exports:   slices.Clone(p.Exports),
		Origins:   slices.Clone(p.Origins),
	}
	copies := make(map[any]types.Value)
	for i, v := range c.Constants {
		c.Constants[i] = cloneConstant(v, copies)
	}
	return c
}

func (p *Program) String() string {
	var sb strings.Builder
	sb.WriteString(".code\n")
	sb.WriteString(instr.Format(p.Code))
	if len(p.Locals) > 0 {
		sb.WriteString(".locals\n")
		writeIndexed(&sb, p.Locals)
	}
	if len(p.Globals) > 0 {
		sb.WriteString(".globals\n")
		writeIndexed(&sb, p.Globals)
	}
	if len(p.Constants) > 0 {
		sb.WriteString(".constants\n")
		for i, v := range p.Constants {
			if fn, ok := v.(*types.Function); ok {
				writeEntry(&sb, i, fn.String())
			} else {
				sb.WriteString(fmt.Sprintf("%04d:\t%s %s\n", i, v.Type().String(), v.String()))
			}
		}
	}
	if len(p.Types) > 0 {
		sb.WriteString(".types\n")
		writeIndexed(&sb, p.Types)
	}
	if len(p.Tags) > 0 {
		sb.WriteString(".tags\n")
		writeIndexed(&sb, p.Tags)
	}
	if len(p.Handlers) > 0 {
		sb.WriteString(".handlers\n")
		for i, h := range p.Handlers {
			sb.WriteString(fmt.Sprintf("%04d:\tstart=%d end=%d catch=%d depth=%d\n", i, h.Start, h.End, h.Catch, h.Depth))
		}
	}
	if len(p.Positions) > 0 {
		sb.WriteString(".positions\n")
		writeIndexed(&sb, p.Positions)
	}
	if len(p.Imports) > 0 {
		sb.WriteString(".imports\n")
		writeIndexed(&sb, p.Imports)
	}
	if len(p.Exports) > 0 {
		sb.WriteString(".exports\n")
		writeIndexed(&sb, p.Exports)
	}
	if len(p.Origins) > 0 {
		sb.WriteString(".origins\n")
		writeIndexed(&sb, p.Origins)
	}
	return sb.String()
}

func (o Origin) String() string {
	return fmt.Sprintf("constants=%d globals=%d tags=%d", o.Constants, o.Globals, o.Tags)
}

func (s Symbol) String() string {
	return fmt.Sprintf("%s %d %s", s.Space, s.Index, s.Name)
}

// size returns the length of the pool space indexes, or 0 for a frame space.
func (p *Program) size(space instr.Space) int {
	switch space {
	case instr.SpaceConst:
		return len(p.Constants)
	case instr.SpaceGlobal:
		return len(p.Globals)
	case instr.SpaceType:
		return len(p.Types)
	case instr.SpaceTag:
		return len(p.Tags)
	}
	return 0
}

func writeIndexed[T fmt.Stringer](sb *strings.Builder, items []T) {
	for i, item := range items {
		writeEntry(sb, i, item.String())
	}
}

func writeEntry(sb *strings.Builder, index int, s string) {
	head, tail, _ := strings.Cut(s, "\n")
	sb.WriteString(fmt.Sprintf("%04d:\t%s\n", index, head))
	for tail != "" {
		var line string
		line, tail, _ = strings.Cut(tail, "\n")
		sb.WriteString(fmt.Sprintf("\t%s\n", line))
	}
}

func cloneConstant(v types.Value, copies map[any]types.Value) types.Value {
	id, aliased := types.Identity(v)
	if aliased {
		if c, ok := copies[id]; ok {
			return c
		}
	}
	var c types.Value
	if elems, rebuild := children(v); rebuild != nil {
		// The rebuilt literal is recorded before its children are cloned, so a
		// literal that contains itself clones into one that contains itself.
		cloned := make([]types.Value, len(elems))
		c = rebuild(cloned)
		if aliased {
			copies[id] = c
		}
		for i, elem := range elems {
			cloned[i] = cloneConstant(elem, copies)
		}
	} else if fn, ok := v.(*types.Function); ok {
		c = fn.Clone()
	} else if heap(v) != nil {
		// A container bound to a heap is not the program's to copy: a copy counts
		// into that heap. Verify rejects it.
		c = v
	} else {
		c = types.Clone(v)
	}
	if aliased {
		copies[id] = c
	}
	return c
}

// children returns the constants held by an array, map, or struct literal
// and a function rebuilding the literal around replacements for them. Both are
// nil for any other value. A map literal's children are its keys followed by its values.
func children(v types.Value) ([]types.Value, func([]types.Value) types.Value) {
	switch v := v.(type) {
	case *types.ArrayLiteral:
		return v.Elems, func(elems []types.Value) types.Value {
			return &types.ArrayLiteral{Typ: v.Typ, Elems: elems}
		}
	case *types.MapLiteral:
		return slices.Concat(v.Keys, v.Values), func(elems []types.Value) types.Value {
			n := len(v.Keys)
			return &types.MapLiteral{Typ: v.Typ, Keys: elems[:n:n], Values: elems[n:]}
		}
	case *types.StructLiteral:
		return v.Fields, func(elems []types.Value) types.Value {
			return &types.StructLiteral{Typ: v.Typ, Fields: elems}
		}
	}
	return nil, nil
}

// heap returns the heap a container constant is bound to, or nil for an unbound
// container and any other value.
func heap(v types.Value) *types.Heap {
	switch v := v.(type) {
	case *types.Array:
		return v.Heap()
	case *types.Struct:
		return v.Heap()
	case *types.Map:
		return v.Heap()
	}
	return nil
}
