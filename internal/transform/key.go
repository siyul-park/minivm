package transform

import (
	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/types"
)

// KeyPass drops the allocation of a struct that only serves as the key of one
// map.get or map.lookup, by value: its struct.new becomes an OpStructKey.
//
// Nothing from the allocation to the lookup has an effect, so every exit between
// them resumes at the struct.new, which the interpreter runs again. A lookup
// that would bridge keeps its struct, as the interpreter cannot serve it from
// there, and so does a struct.new whose offset is refuted: the map's guard
// failed, or the lookup met a struct of another type, which only the interpreter
// compares.
type KeyPass struct {
	types    []types.Type
	profiles Profiles
}

var _ pass.Pass[*ssa.Function] = (*KeyPass)(nil)

// NewKeyPass returns the pass; typs is the module's type table, and profiles
// holds, per function, the offsets whose guard native code has seen fail
// (Profile.Refuted).
func NewKeyPass(typs []types.Type, profiles Profiles) *KeyPass {
	return &KeyPass{types: typs, profiles: profiles}
}

// Run applies the pass to one SSA function.
func (p *KeyPass) Run(m *pass.Manager, function *ssa.Function) (pass.Preserved, error) {
	definitions := m.Get(ssa.Definitions, function)
	changed := false
	r := newRebuilder(function)
	for _, block := range m.Get(ssa.Order, function) {
		id := r.open(block)
		b := function.Block(block)
		// The operations up to end, the key's release, are those of key, whose
		// allocation resumed at state.
		end := -1
		var key, state ssa.Value
		for i, operation := range b.Operations {
			if i <= end {
				switch {
				case operation.Op == ssa.OpState:
					r.alias(operation.Results[0], state)
					continue
				case operation.Op == ssa.OpRefToValue:
					r.alias(operation.Results[0], key)
					continue
				case i == end:
					continue
				}
			}
			at, ok := p.release(function, definitions, b.Operations[i:])
			if ok {
				end = i + at
				operation.Op, operation.Code = ssa.OpStructKey, 0
				state, operation.State = r.value(operation.State), ssa.NoValue
				changed = true
			}
			operation = r.define(r.operation(operation))
			if ok {
				key = operation.Results[0]
			}
			r.builder.Add(id, operation)
		}
		r.builder.Term(id, r.terminator(b.Terminator))
	}
	if !changed {
		return pass.All, nil
	}
	return replace(function, r.builder.Build()), nil
}

// release returns where operations, which start at a struct.new, release the
// struct, when all they do until then is look it up in a map once. The release
// is of its only reference, as a second one would be a retain or a store, so
// nothing after it names the struct.
func (p *KeyPass) release(function *ssa.Function, definitions []ssa.Definition, operations []ssa.Operation) (int, bool) {
	made := operations[0]
	if made.Op != ssa.OpExec || made.Code != instr.STRUCT_NEW || !p.holds(function, definitions, made) {
		return 0, false
	}
	key, found := ssa.NoValue, false
	for i, operation := range operations[1:] {
		switch operation.Op {
		case ssa.OpState, ssa.OpGuardShape:
		case ssa.OpRefToValue:
			if operation.Args[0] != made.Results[0] {
				return 0, false
			}
			key = operation.Results[0]
		case ssa.OpMapGet, ssa.OpMapLookup:
			if found || key == ssa.NoValue || operation.Args[1] != key || !p.serves(function, definitions, made, operation) {
				return 0, false
			}
			found = true
		case ssa.OpRefRelease:
			if !found {
				return 0, false
			}
			if operation.Args[0] == key {
				return i + 1, true
			}
		default:
			return 0, false
		}
	}
	return 0, false
}

// holds reports that native code converts each argument of made, a struct.new,
// to the scalar its field holds, and that no deopt refuted its offset.
func (p *KeyPass) holds(function *ssa.Function, definitions []ssa.Definition, made ssa.Operation) bool {
	if made.Shape.Form != ssa.FormStruct {
		return false
	}
	record, ok := p.types[made.Shape.Index].(*types.StructType)
	if !ok || len(record.Fields) != len(made.Args) {
		return false
	}
	for i, field := range record.Fields {
		if !field.Kind.IsNumeric() || function.Type(made.Args[i]).Kind().Repr() != field.Kind.Repr() {
			return false
		}
	}
	at := definitions[made.State]
	frames := function.Block(at.Block).Operations[at.Index].Frames
	frame := frames[len(frames)-1]
	return !p.profiles.Of(frame.Address).Refuted[frame.IP]
}

// serves reports that native code performs lookup on a map guarded to take keys
// of the type made allocates.
func (p *KeyPass) serves(function *ssa.Function, definitions []ssa.Definition, made, lookup ssa.Operation) bool {
	at := definitions[lookup.Args[0]]
	if at.Index < 0 {
		return false
	}
	guard := function.Block(at.Block).Operations[at.Index]
	return guard.Op == ssa.OpGuardShape && guard.Shape.Type == made.Shape.Type &&
		guard.Shape.Serves(lookup.Op, types.KindRef, 0) && function.Type(lookup.Results[0]).Kind() == guard.Shape.Elem
}
