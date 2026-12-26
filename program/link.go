package program

import (
	"errors"
	"fmt"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

// remap holds, per pool space, the final slot of every slot of one input;
// frame spaces have none.
type remap map[instr.Space][]int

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

	out := &Program{}
	canonical := canon{}
	typeAt := make(map[types.Type]int)
	tagAt := make(map[*types.Tag]int)
	maps := make([]remap, n)
	for k := range maps {
		maps[k] = make(remap, 4)
	}
	wrappers := make([]*types.Function, n)
	var inits []int
	for k, p := range in {
		base := Origin{Constants: len(out.Constants), Globals: len(out.Globals), Tags: len(out.Tags)}
		m := maps[k]
		// place records the final slot of each of the input's n slots of space:
		// -1 for an import, resolved below, otherwise what slot appends.
		place := func(space instr.Space, n int, slot func(i int) int) {
			m[space] = make([]int, n)
			for i := range n {
				if _, ok := imported[k][Symbol{Space: space, Index: i}]; ok {
					m[space][i] = -1
					continue
				}
				m[space][i] = slot(i)
			}
		}
		place(instr.SpaceConst, len(p.Constants), func(i int) int {
			out.Constants = append(out.Constants, p.Constants[i])
			return len(out.Constants) - 1
		})
		place(instr.SpaceGlobal, len(p.Globals), func(i int) int {
			out.Globals = append(out.Globals, p.Globals[i])
			return len(out.Globals) - 1
		})
		place(instr.SpaceTag, len(p.Tags), func(i int) int {
			tag := p.Tags[i]
			j, ok := tagAt[tag]
			if !ok {
				j = len(out.Tags)
				tagAt[tag] = j
				out.Tags = append(out.Tags, tag)
			}
			return j
		})
		place(instr.SpaceType, len(p.Types), func(i int) int {
			t := canonical.typ(p.Types[i])
			j, ok := typeAt[t]
			if !ok {
				j = len(out.Types)
				typeAt[t] = j
				out.Types = append(out.Types, t)
			}
			return j
		})

		// An origin is the count of final slots the input's slots before it became.
		origins := p.Origins
		if len(origins) == 0 {
			origins = []Origin{{}}
		}
		for _, o := range origins {
			out.Origins = append(out.Origins, Origin{
				Constants: boundary(m[instr.SpaceConst][:min(o.Constants, len(p.Constants))], base.Constants),
				Globals:   boundary(m[instr.SpaceGlobal][:min(o.Globals, len(p.Globals))], base.Globals),
				Tags:      boundary(m[instr.SpaceTag][:min(o.Tags, len(p.Tags))], base.Tags),
			})
		}

		if k < n-1 && len(p.Code) > 0 {
			wrappers[k] = p.Module()
			wrappers[k].Name = "init"
			inits = append(inits, len(out.Constants))
			out.Constants = append(out.Constants, wrappers[k])
		}
	}

	for k, p := range in {
		for _, imp := range p.Imports {
			def, err := resolve(exports, imported, imp.Name)
			if err == nil {
				err = compatible(p, imp, in[def.input], def)
			}
			if err != nil {
				errs = append(errs, fmt.Errorf("input %d import %q: %w", k, imp.Name, err))
				continue
			}
			maps[k][imp.Space][imp.Index] = maps[def.input][def.sym.Space][def.sym.Index]
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("link: %w", err)
	}

	for _, space := range []instr.Space{instr.SpaceConst, instr.SpaceGlobal, instr.SpaceType, instr.SpaceTag} {
		if size := out.size(space); size > poolLimit {
			return nil, fmt.Errorf("link: %w: %d %s entries exceed %d", instr.ErrOperandRange, size, space, poolLimit)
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
			out.Exports = append(out.Exports, Symbol{Name: sym.Name, Space: sym.Space, Index: maps[k][sym.Space][sym.Index]})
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

// compatible checks that definition def has the space and type import imp of
// p declares.
func compatible(p *Program, imp Symbol, q *Program, def site) error {
	if imp.Space != def.sym.Space {
		return fmt.Errorf("%w: declared as %s, exported by input %d as %s", ErrIncompatible, imp.Space, def.input, def.sym.Space)
	}
	want, have := slotType(p, imp), slotType(q, def.sym)
	if !want.Equals(have) {
		return fmt.Errorf("%w: declared %s, exported by input %d as %s", ErrIncompatible, want, def.input, have)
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
func (m remap) relocate(code []byte) {
	instr.ForEach(code, func(_ int, inst instr.Instruction) bool {
		for index, space := range inst.Spaces() {
			if to := m[space]; to != nil {
				inst.SetOperand(index, uint64(to[inst.Operand(index)]))
			}
		}
		return true
	})
}

// boundary returns the first final slot after those slots map to, at least base.
func boundary(slots []int, base int) int {
	for _, s := range slots {
		base = max(base, s+1)
	}
	return base
}
