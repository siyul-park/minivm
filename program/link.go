package program

import (
	"errors"
	"fmt"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

// remap holds, per index space, the final slot of every slot of one input.
type remap struct {
	constants []int
	globals   []int
	types     []int
	tags      []int
}

// site is a definition: the input that exports a symbol and the symbol.
type site struct {
	input int
	sym   Symbol
}

// poolLimit is the most entries a pool can hold: operands are two bytes wide.
const poolLimit = 1 << 16

// Link merges progs into one verified program without imports. Inputs are
// initialised in argument order and the last is main: every earlier input with
// top-level code becomes a function named "init" that main's top level calls
// first, and main's code, locals, handlers, and positions are the result's.
// Imports resolve by name to exports, following re-exports, in any input order.
// Constants, globals, and tags are concatenated in argument order; types merge
// by structure (field names included) and a tag pointer shared by two inputs
// becomes one slot. Function names, positions, and source IDs are kept, and
// Origins records where each input starts. The same inputs in the same order
// give the same program; inputs are not mutated. Zero inputs give an empty
// program.
func Link(progs ...*Program) (*Program, error) {
	n := len(progs)
	in := make([]*Program, n)
	for k, p := range progs {
		if err := Verify(p); err != nil {
			return nil, fmt.Errorf("link: input %d: %w", k, err)
		}
		in[k] = p.Clone()
	}
	if n == 0 {
		return New(nil), nil
	}

	// A slot key is a Symbol without a name.
	exports := make(map[string]site)
	imported := make([]map[Symbol]string, n)
	var errs []error
	for k, p := range in {
		imported[k] = make(map[Symbol]string, len(p.Imports))
		for _, sym := range p.Imports {
			imported[k][Symbol{Space: sym.Space, Index: sym.Index}] = sym.Name
		}
		for _, sym := range p.Exports {
			if prev, ok := exports[sym.Name]; ok {
				errs = append(errs, fmt.Errorf("%w: %q in input %d and input %d", ErrDuplicate, sym.Name, prev.input, k))
				continue
			}
			exports[sym.Name] = site{input: k, sym: sym}
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("link: %w", err)
	}

	// Lay out every input's own slots; an import slot is a declaration and has
	// no slot of its own.
	out := &Program{}
	canonical := canon{}
	typeAt := make(map[string]int)
	tagAt := make(map[*types.Tag]int)
	maps := make([]remap, n)
	wrappers := make([]*types.Function, n)
	var inits []int
	for k, p := range in {
		base := Origin{Constants: len(out.Constants), Globals: len(out.Globals), Tags: len(out.Tags)}
		if len(p.Origins) == 0 {
			out.Origins = append(out.Origins, base)
		}
		for _, o := range p.Origins {
			out.Origins = append(out.Origins, Origin{Constants: base.Constants + o.Constants, Globals: base.Globals + o.Globals, Tags: base.Tags + o.Tags})
		}

		m := &maps[k]
		m.constants = make([]int, len(p.Constants))
		for i, v := range p.Constants {
			if _, ok := imported[k][Symbol{Space: instr.SpaceConst, Index: i}]; ok {
				m.constants[i] = -1
				continue
			}
			m.constants[i] = len(out.Constants)
			out.Constants = append(out.Constants, v)
		}
		m.globals = make([]int, len(p.Globals))
		for i, t := range p.Globals {
			if _, ok := imported[k][Symbol{Space: instr.SpaceGlobal, Index: i}]; ok {
				m.globals[i] = -1
				continue
			}
			m.globals[i] = len(out.Globals)
			out.Globals = append(out.Globals, t)
		}
		m.tags = make([]int, len(p.Tags))
		for i, tag := range p.Tags {
			if _, ok := imported[k][Symbol{Space: instr.SpaceTag, Index: i}]; ok {
				m.tags[i] = -1
				continue
			}
			j, ok := tagAt[tag]
			if !ok {
				j = len(out.Tags)
				tagAt[tag] = j
				out.Tags = append(out.Tags, tag)
			}
			m.tags[i] = j
		}
		m.types = make([]int, len(p.Types))
		for i, t := range p.Types {
			t = canonical.typ(t)
			j, ok := typeAt[t.String()]
			if !ok {
				j = len(out.Types)
				typeAt[t.String()] = j
				out.Types = append(out.Types, t)
			}
			m.types[i] = j
		}

		if k < n-1 && len(p.Code) > 0 {
			wrappers[k] = &types.Function{Typ: &types.FunctionType{}, Locals: p.Locals, Handlers: p.Handlers, Positions: p.Positions, Name: "init"}
			inits = append(inits, len(out.Constants))
			out.Constants = append(out.Constants, wrappers[k])
		}
	}

	// Point every import slot at the final slot of its definition.
	for k, p := range in {
		for _, imp := range p.Imports {
			def, err := resolve(exports, imported, imp.Name)
			if err == nil {
				err = compatible(p, imp, in[def.input], def.sym)
			}
			if err != nil {
				errs = append(errs, fmt.Errorf("input %d import %q: %w", k, imp.Name, err))
				continue
			}
			maps[k].of(imp.Space)[imp.Index] = maps[def.input].of(def.sym.Space)[def.sym.Index]
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("link: %w", err)
	}

	for _, pool := range []struct {
		space instr.Space
		size  int
	}{
		{instr.SpaceConst, len(out.Constants)},
		{instr.SpaceGlobal, len(out.Globals)},
		{instr.SpaceType, len(out.Types)},
		{instr.SpaceTag, len(out.Tags)},
	} {
		if pool.size > poolLimit {
			return nil, fmt.Errorf("link: %w: %d %s entries exceed %d", instr.ErrOperandRange, pool.size, pool.space, poolLimit)
		}
	}

	for k, p := range in {
		maps[k].relocate(p.Code)
		for _, v := range p.Values() {
			if fn, ok := v.(*types.Function); ok {
				maps[k].relocate(fn.Code)
			}
		}
		if wrappers[k] != nil {
			wrappers[k].Code = append(p.Code, byte(instr.RETURN))
		}
	}

	// Main's top level runs each init first; the prefix shifts its code offsets.
	main := in[n-1]
	var prefix []byte
	for _, k := range inits {
		prefix = append(prefix, instr.MustNew(instr.CONST_GET, uint64(k))...)
		prefix = append(prefix, instr.MustNew(instr.CALL)...)
	}
	out.Code = append(prefix, main.Code...)
	out.Locals = main.Locals
	out.Handlers = main.Handlers
	for i := range out.Handlers {
		out.Handlers[i].Start += len(prefix)
		out.Handlers[i].End += len(prefix)
		out.Handlers[i].Catch += len(prefix)
	}
	out.Positions = main.Positions
	for i := range out.Positions {
		out.Positions[i].IP += len(prefix)
	}

	for k, p := range in {
		for _, sym := range p.Exports {
			out.Exports = append(out.Exports, Symbol{Name: sym.Name, Space: sym.Space, Index: maps[k].of(sym.Space)[sym.Index]})
		}
	}

	canonical.program(out)
	if err := Verify(out); err != nil {
		return nil, fmt.Errorf("link: %w", err)
	}
	return out, nil
}

// resolve follows name through re-exports to the export that defines it.
func resolve(exports map[string]site, imported []map[Symbol]string, name string) (site, error) {
	seen := make(map[string]bool)
	for !seen[name] {
		seen[name] = true
		def, ok := exports[name]
		if !ok {
			return site{}, fmt.Errorf("%w: no export %q", ErrUnresolved, name)
		}
		next, again := imported[def.input][Symbol{Space: def.sym.Space, Index: def.sym.Index}]
		if !again {
			return def, nil
		}
		name = next
	}
	return site{}, fmt.Errorf("%w: re-export cycle through %q", ErrUnresolved, name)
}

// compatible checks that definition def of input q has the space and type
// import imp of p declares.
func compatible(p *Program, imp Symbol, q *Program, def Symbol) error {
	if imp.Space != def.Space {
		return fmt.Errorf("%w: declared as %s, exported as %s", ErrIncompatible, imp.Space, def.Space)
	}
	want, have := slotType(p, imp), slotType(q, def)
	if !want.Equals(have) {
		return fmt.Errorf("%w: declared %s, exported %s", ErrIncompatible, want, have)
	}
	return nil
}

// slotType returns the type of the slot sym names.
func slotType(p *Program, sym Symbol) types.Type {
	switch sym.Space {
	case instr.SpaceGlobal:
		return p.Globals[sym.Index]
	case instr.SpaceTag:
		return p.Tags[sym.Index].Type
	}
	return p.Constants[sym.Index].Type()
}

// relocate rewrites every pool operand of code in place to its final slot.
func (m *remap) relocate(code []byte) {
	instr.ForEach(code, func(_ int, inst instr.Instruction) bool {
		for index, space := range inst.Spaces() {
			if to := m.of(space); to != nil {
				inst.SetOperand(index, uint64(to[inst.Operand(index)]))
			}
		}
		return true
	})
}

// of returns the slot map of space, or nil for a frame space.
func (m *remap) of(space instr.Space) []int {
	switch space {
	case instr.SpaceConst:
		return m.constants
	case instr.SpaceGlobal:
		return m.globals
	case instr.SpaceType:
		return m.types
	case instr.SpaceTag:
		return m.tags
	}
	return nil
}
