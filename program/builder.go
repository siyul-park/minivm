package program

import (
	"errors"
	"fmt"
	"reflect"
	"slices"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

// Builder assembles a whole program: a main code stream with symbolic branch
// targets plus interned constant and type pools. Emit and branch like
// instr.Builder, reference constants and types by value (ConstGet/Type), then
// Build to resolve branches and collect the pools. Builders are mutable;
// discard after Build.
//
// Errors are sticky like instr.Builder's: Build returns the first one, and a
// Builder must not be reused after Build. An error recorded by the program
// itself, such as a nil constant or type, is reported ahead of one recorded by
// the code stream.
type Builder struct {
	code      *instr.Builder
	err       error
	constants []types.Value
	typs      []types.Type
	keys      map[string]int
	tags      []*types.Tag
	imports   []Symbol
	exports   []Symbol
	locals    []types.Type
	globals   []types.Type
}

// ErrNilValue reports a nil constant or type passed to the builder.
var ErrNilValue = errors.New("nil value")

// NewBuilder returns an empty program builder.
func NewBuilder() *Builder {
	return &Builder{code: instr.NewBuilder(), keys: make(map[string]int)}
}

// Label allocates an unbound branch target.
func (b *Builder) Label() instr.Label {
	return b.code.Label()
}

// Bind fixes l to the next instruction emitted.
func (b *Builder) Bind(l instr.Label) *Builder {
	b.code.Bind(l)
	return b
}

// Br emits an unconditional branch to l.
func (b *Builder) Br(l instr.Label) *Builder {
	b.code.Br(l)
	return b
}

// BrIf emits a conditional branch to l.
func (b *Builder) BrIf(l instr.Label) *Builder {
	b.code.BrIf(l)
	return b
}

// BrTable emits a jump table to targets with def as the out-of-range case.
func (b *Builder) BrTable(def instr.Label, targets ...instr.Label) *Builder {
	b.code.BrTable(def, targets...)
	return b
}

// Resume emits RESUME: a suspension with tags[i] continues at targets[i].
func (b *Builder) Resume(tags []uint64, targets ...instr.Label) *Builder {
	b.code.Resume(tags, targets...)
	return b
}

// ResumeThrow emits RESUME_THROW with the clauses Resume takes.
func (b *Builder) ResumeThrow(tags []uint64, targets ...instr.Label) *Builder {
	b.code.ResumeThrow(tags, targets...)
	return b
}

// Try declares a protected region [start, end) landing on catch, with depth the
// operand-stack height at the region's entry. Declare inner regions before the
// outer ones that enclose them. Build resolves the labels into the program's
// top-level exception table.
func (b *Builder) Try(start, end, catch instr.Label, depth int) *Builder {
	b.code.Try(start, end, catch, depth)
	return b
}

// ConstGet interns v and emits CONST_GET for its index.
func (b *Builder) ConstGet(v types.Value) *Builder {
	idx := b.Const(v)
	if idx < 0 {
		return b
	}
	return b.Emit(instr.CONST_GET, uint64(idx))
}

// Emit appends one instruction built from op and operands.
func (b *Builder) Emit(op instr.Opcode, operands ...uint64) *Builder {
	b.code.Emit(op, operands...)
	return b
}

// Append appends pre-built instructions verbatim.
func (b *Builder) Append(instrs ...instr.Instruction) *Builder {
	b.code.Append(instrs...)
	return b
}

// Const interns v into the constant pool and returns its index, or -1 and a
// recorded ErrNilValue when v is nil. Comparable
// values reuse equal slots; pointer values therefore use identity. Values that
// cannot be compared are appended because their String form is diagnostic, not
// an equality contract.
func (b *Builder) Const(v types.Value) int {
	typ := reflect.TypeOf(v)
	if typ == nil {
		return b.fail("constant")
	}
	if typ.Comparable() {
		for idx, existing := range b.constants {
			etype := reflect.TypeOf(existing)
			if etype == nil || !etype.Comparable() {
				continue
			}
			if existing == v {
				return idx
			}
		}
	}
	idx := len(b.constants)
	b.constants = append(b.constants, v)
	return idx
}

// Locals declares the entry frame's local scratch slots in order; their
// positions are the indices used by LOCAL_* at the top level.
func (b *Builder) Locals(ts ...types.Type) *Builder {
	b.locals = append(b.locals, ts...)
	return b
}

// Globals declares the module's global slots and their types; their positions
// are the indices used by GLOBAL_* at the top level, forming the module's
// fixed global table. GLOBAL_* past the declared count traps. Declaring
// globals gives each interpreter a pre-sized, kind-stable global table so
// GLOBAL_GET/SET emit native traces. Seed per-run input into a declared slot
// with Interpreter.SetGlobal before Run.
func (b *Builder) Globals(ts ...types.Type) *Builder {
	b.globals = append(b.globals, ts...)
	return b
}

// MustBuild is like Build but panics on failure. Use it only with statically
// known-good programs, such as in tests and fixtures.
func (b *Builder) MustBuild() *Program {
	prog, err := b.Build()
	if err != nil {
		panic(err)
	}
	return prog
}

// Build resolves every branch and returns the assembled program with its
// constant and type pools. It returns the first recorded error.
func (b *Builder) Build() (*Program, error) {
	if b.err != nil {
		return nil, b.err
	}
	instrs, err := b.code.Assemble()
	if err != nil {
		return nil, err
	}
	return &Program{
		Code:      instr.Marshal(instrs),
		Locals:    b.locals,
		Globals:   b.globals,
		Constants: b.constants,
		Types:     b.typs,
		Tags:      b.tags,
		Handlers:  b.code.Handlers(),
		Imports:   b.imports,
		Exports:   b.exports,
	}, nil
}

// Tag adds t to the tag pool and returns its index, reusing the slot of the same
// pointer. Equal tags stay distinct. It returns -1 and records ErrNilValue when
// t is nil.
func (b *Builder) Tag(t *types.Tag) int {
	if t == nil {
		return b.fail("tag")
	}
	if idx := slices.Index(b.tags, t); idx >= 0 {
		return idx
	}
	b.tags = append(b.tags, t)
	return len(b.tags) - 1
}

// Import declares slot index of space as the import name; the slot holds the
// declaration, built with Const, Globals, or Tag.
func (b *Builder) Import(name string, space instr.Space, index int) *Builder {
	b.imports = append(b.imports, Symbol{Name: name, Space: space, Index: index})
	return b
}

// Export offers slot index of space as name.
func (b *Builder) Export(name string, space instr.Space, index int) *Builder {
	b.exports = append(b.exports, Symbol{Name: name, Space: space, Index: index})
	return b
}

// Type interns t into the type pool and returns its index, reusing an existing
// slot when a type with the same String, field names included, is present. It returns -1 and records
// ErrNilValue when t is nil.
func (b *Builder) Type(t types.Type) int {
	if t == nil {
		return b.fail("type")
	}
	key := t.String()
	if idx, ok := b.keys[key]; ok {
		return idx
	}
	idx := len(b.typs)
	b.keys[key] = idx
	b.typs = append(b.typs, t)
	return idx
}

// fail records ErrNilValue for what unless an error is already recorded, and
// returns -1 as the missing pool index.
func (b *Builder) fail(what string) int {
	if b.err == nil {
		b.err = fmt.Errorf("%w: %s", ErrNilValue, what)
	}
	return -1
}
