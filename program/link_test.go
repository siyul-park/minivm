package program_test

import (
	"context"
	"strings"
	"testing"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/interp"
	program "github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

func TestLink(t *testing.T) {
	i32 := types.TypeI32()
	fn1 := &types.FunctionType{Params: []types.Type{i32}, Returns: []types.Type{i32}}
	decl := func(typ *types.FunctionType) *types.Function { return &types.Function{Typ: typ} }
	body := func(typ *types.FunctionType, ins ...instr.Instruction) *types.Function {
		return types.NewFunctionBuilder(typ).Append(ins...).MustBuild()
	}
	sym := func(name string, space instr.Space, index int) program.Symbol {
		return program.Symbol{Name: name, Space: space, Index: index}
	}
	// with attaches symbol tables to prog.
	with := func(prog *program.Program, imports, exports []program.Symbol) *program.Program {
		prog.Imports, prog.Exports = imports, exports
		return prog
	}
	// run returns what the program leaves on its stack, top first.
	run := func(t *testing.T, prog *program.Program) []types.Boxed {
		vm := interp.MustNew(prog)
		defer vm.Close()
		require.NoError(t, vm.Run(context.Background()))
		var out []types.Boxed
		for {
			v, err := vm.PopBoxed()
			if err != nil {
				return out
			}
			out = append(out, v)
		}
	}
	// inc is a library exporting inc(x) = x + 1.
	inc := func() *program.Program {
		return with(program.New(nil, program.WithConstants(body(fn1,
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN),
		))), nil, []program.Symbol{sym("inc", instr.SpaceConst, 0)})
	}
	// callInc is an application calling the imported inc(41).
	callInc := func() *program.Program {
		return with(program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 41), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
		}, program.WithConstants(decl(fn1))), []program.Symbol{sym("inc", instr.SpaceConst, 0)}, nil)
	}
	must := func(t *testing.T, progs ...*program.Program) *program.Program {
		linked, err := program.Link(progs...)
		require.NoError(t, err)
		return linked
	}
	// pad holds one slot of every pool and defines nothing, so what follows it shifts.
	pad := func() *program.Program {
		return program.New(nil,
			program.WithConstants(types.String("pad")),
			program.WithGlobals(types.TypeI64()),
			program.WithTags(&types.Tag{Name: "pad", Type: &types.FunctionType{}}),
			program.WithTypes(types.TypeString()),
		)
	}

	t.Run("resolves an import and matches the direct path", func(t *testing.T) {
		linked, err := program.Link(inc(), callInc())
		require.NoError(t, err)
		require.NoError(t, program.Verify(linked))
		require.Empty(t, linked.Imports)
		require.Len(t, linked.Constants, 1)
		require.Equal(t, instr.Marshal([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 41), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
		}), linked.Code)

		direct := program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 41), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
		}, program.WithConstants(inc().Constants...))
		require.Equal(t, run(t, direct), run(t, linked))
		require.Equal(t, []types.Boxed{types.BoxI32(42)}, run(t, linked))
	})

	t.Run("lookup finds an export at its final slot", func(t *testing.T) {
		linked, err := program.Link(pad(), inc(), callInc())
		require.NoError(t, err)
		found, ok := linked.Lookup("inc")
		require.True(t, ok)
		require.Equal(t, sym("inc", instr.SpaceConst, 1), found)
		fn, ok := linked.Constants[found.Index].(*types.Function)
		require.True(t, ok)
		require.NotEmpty(t, fn.Code)
	})

	t.Run("relocates const, global, type, and nested literal operands", func(t *testing.T) {
		nested := body(&types.FunctionType{Returns: []types.Type{i32}}, instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.RETURN))
		lit := &types.ArrayLiteral{Typ: types.NewArrayType(nested.Typ), Elems: []types.Value{nested}}
		app := program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET), instr.MustNew(instr.CALL),
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.GLOBAL_SET, 0),
			instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0), instr.MustNew(instr.DROP),
			instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.I32_ADD),
		}, program.WithConstants(lit, types.I32(5)), program.WithGlobals(i32), program.WithTypes(types.NewArrayType(i32)))

		linked, err := program.Link(pad(), app)
		require.NoError(t, err)
		require.Equal(t, instr.Marshal([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET), instr.MustNew(instr.CALL),
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.GLOBAL_SET, 1),
			instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 1), instr.MustNew(instr.DROP),
			instr.MustNew(instr.GLOBAL_GET, 1), instr.MustNew(instr.I32_ADD),
		}), linked.Code)
		got := linked.Constants[1].(*types.ArrayLiteral).Elems[0].(*types.Function)
		require.Equal(t, instr.Marshal([]instr.Instruction{instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.RETURN)}), got.Code)
		require.Equal(t, []types.Boxed{types.BoxI32(8)}, run(t, linked))
		require.Equal(t, instr.Marshal([]instr.Instruction{instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.RETURN)}), nested.Code)
	})

	t.Run("relocates closure.new and points it at the definition of an import", func(t *testing.T) {
		app := with(program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 41), instr.MustNew(instr.CLOSURE_NEW, 0), instr.MustNew(instr.CALL),
		}, program.WithConstants(decl(fn1))), []program.Symbol{sym("inc", instr.SpaceConst, 0)}, nil)

		linked := must(t, pad(), inc(), app)

		require.NoError(t, program.Verify(linked))
		require.Equal(t, instr.MustNew(instr.CLOSURE_NEW, 1), instr.Unmarshal(linked.Code)[1])
		require.NotEmpty(t, linked.Constants[1].(*types.Function).Code)
		require.Equal(t, []types.Boxed{types.BoxI32(42)}, run(t, linked))
	})

	t.Run("relocates tag operands including resume clauses", func(t *testing.T) {
		generator := func() *program.Program {
			b := program.NewBuilder()
			gen := types.NewFunction(nil, nil, []instr.Instruction{
				instr.MustNew(instr.I64_CONST, 1), instr.MustNew(instr.SUSPEND, 0), instr.MustNew(instr.RETURN),
			})
			tag := b.Tag(&types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI64()}}})
			loop, yield, done := b.Label(), b.Label(), b.Label()
			b.ConstGet(gen).Emit(instr.CONT_NEW)
			b.Bind(loop).Resume([]uint64{uint64(tag)}, yield).Br(done)
			b.Bind(yield).Emit(instr.SWAP).Emit(instr.DROP).Br(loop).Bind(done)
			return b.MustBuild()
		}
		alone := run(t, generator())
		linked, err := program.Link(pad(), generator())
		require.NoError(t, err)
		require.Equal(t, alone, run(t, linked))
		fn := linked.Constants[1].(*types.Function)
		require.Equal(t, instr.Marshal([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, 1), instr.MustNew(instr.SUSPEND, 1), instr.MustNew(instr.RETURN),
		}), fn.Code)
	})

	t.Run("resolves imports in both directions", func(t *testing.T) {
		// even and odd call each other across two inputs.
		parity := func(base uint64) *types.Function {
			b := types.NewFunctionBuilder(fn1)
			done := b.Label()
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_EQZ).BrIf(done)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB).Emit(instr.CONST_GET, 1).Emit(instr.CALL).Emit(instr.RETURN)
			b.Bind(done).Emit(instr.I32_CONST, base).Emit(instr.RETURN)
			return b.MustBuild()
		}
		a := with(program.New(nil, program.WithConstants(parity(1), decl(fn1))),
			[]program.Symbol{sym("odd", instr.SpaceConst, 1)}, []program.Symbol{sym("even", instr.SpaceConst, 0)})
		b := with(program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
		}, program.WithConstants(parity(0), decl(fn1))),
			[]program.Symbol{sym("even", instr.SpaceConst, 1)}, []program.Symbol{sym("odd", instr.SpaceConst, 0)})

		linked, err := program.Link(a, b)
		require.NoError(t, err)
		require.Equal(t, []types.Boxed{types.BoxI32(1)}, run(t, linked))
		again, err := program.Link(b, a)
		require.NoError(t, err)
		require.Empty(t, run(t, again), "the last input is main and a has no code")
	})

	t.Run("follows a re-export", func(t *testing.T) {
		relay := with(program.New(nil, program.WithConstants(decl(fn1))),
			[]program.Symbol{sym("inc", instr.SpaceConst, 0)}, []program.Symbol{sym("again", instr.SpaceConst, 0)})
		app := callInc()
		app.Imports = []program.Symbol{sym("again", instr.SpaceConst, 0)}

		linked, err := program.Link(relay, inc(), app)
		require.NoError(t, err)
		require.Equal(t, []types.Boxed{types.BoxI32(42)}, run(t, linked))
		again, ok := linked.Lookup("again")
		require.True(t, ok)
		require.Equal(t, sym("again", instr.SpaceConst, 0), again)
	})

	t.Run("reports every unresolved import, cycles included", func(t *testing.T) {
		missing := with(program.New(nil, program.WithConstants(decl(fn1))), []program.Symbol{sym("missing", instr.SpaceConst, 0)}, nil)
		q := with(program.New(nil, program.WithConstants(decl(fn1))), []program.Symbol{sym("x", instr.SpaceConst, 0)}, []program.Symbol{sym("y", instr.SpaceConst, 0)})
		r := with(program.New(nil, program.WithConstants(decl(fn1))), []program.Symbol{sym("y", instr.SpaceConst, 0)}, []program.Symbol{sym("x", instr.SpaceConst, 0)})

		linked, err := program.Link(missing, q, r)
		require.ErrorIs(t, err, program.ErrUnresolved)
		require.Nil(t, linked)
		for _, want := range []string{`input 0 import "missing"`, `input 1 import "x"`, `input 2 import "y"`, "cycle"} {
			require.ErrorContains(t, err, want)
		}
	})

	t.Run("rejects a duplicate export across inputs", func(t *testing.T) {
		_, err := program.Link(inc(), inc())
		require.ErrorIs(t, err, program.ErrDuplicate)
		require.ErrorContains(t, err, "input 0 and input 1")
	})

	t.Run("rejects an incompatible import naming both inputs", func(t *testing.T) {
		tests := []struct {
			name         string
			export, user *program.Program
		}{
			{
				"signature",
				with(program.New(nil, program.WithConstants(body(&types.FunctionType{}, instr.MustNew(instr.RETURN)))), nil, []program.Symbol{sym("inc", instr.SpaceConst, 0)}),
				callInc(),
			},
			{
				"space",
				with(program.New(nil, program.WithGlobals(i32)), nil, []program.Symbol{sym("inc", instr.SpaceGlobal, 0)}),
				callInc(),
			},
			{
				"value",
				with(program.New(nil, program.WithConstants(types.I32(1))), nil, []program.Symbol{sym("inc", instr.SpaceConst, 0)}),
				callInc(),
			},
			{
				"global type",
				with(program.New(nil, program.WithGlobals(types.TypeI64())), nil, []program.Symbol{sym("inc", instr.SpaceGlobal, 0)}),
				with(program.New(nil, program.WithGlobals(i32)), []program.Symbol{sym("inc", instr.SpaceGlobal, 0)}, nil),
			},
			{
				"tag type",
				with(program.New(nil, program.WithTags(&types.Tag{Type: &types.FunctionType{}})), nil, []program.Symbol{sym("inc", instr.SpaceTag, 0)}),
				with(program.New(nil, program.WithTags(&types.Tag{Type: &types.FunctionType{Params: []types.Type{i32}}})), []program.Symbol{sym("inc", instr.SpaceTag, 0)}, nil),
			},
		}
		for _, tt := range tests {
			_, err := program.Link(tt.export, tt.user)
			require.ErrorIs(t, err, program.ErrIncompatible, tt.name)
			require.ErrorContains(t, err, `input 1 import "inc"`, tt.name)
			require.ErrorContains(t, err, "input 0", tt.name)
		}
	})

	t.Run("resolves global and tag imports to the exporter's slot", func(t *testing.T) {
		tag := &types.Tag{Name: "yield", Type: &types.FunctionType{}}
		lib := with(program.New(nil, program.WithGlobals(types.TypeI64(), i32), program.WithTags(tag)), nil,
			[]program.Symbol{sym("state", instr.SpaceGlobal, 1), sym("yield", instr.SpaceTag, 0)})
		user := with(program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 9), instr.MustNew(instr.GLOBAL_SET, 0), instr.MustNew(instr.GLOBAL_GET, 0)},
			program.WithGlobals(i32), program.WithTags(&types.Tag{Type: &types.FunctionType{}})),
			[]program.Symbol{sym("state", instr.SpaceGlobal, 0), sym("yield", instr.SpaceTag, 0)}, nil)

		linked, err := program.Link(lib, user)
		require.NoError(t, err)
		require.Equal(t, instr.Marshal([]instr.Instruction{instr.MustNew(instr.I32_CONST, 9), instr.MustNew(instr.GLOBAL_SET, 1), instr.MustNew(instr.GLOBAL_GET, 1)}), linked.Code)
		require.Len(t, linked.Globals, 2)
		require.Len(t, linked.Tags, 1)
		require.Same(t, tag, linked.Tags[0])
	})

	t.Run("runs inits in argument order before main and keeps main's result", func(t *testing.T) {
		log := func(code ...instr.Instruction) *program.Program {
			return with(program.New(code, program.WithGlobals(i32)), []program.Symbol{sym("log", instr.SpaceGlobal, 0)}, nil)
		}
		first := with(program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.GLOBAL_SET, 0)}, program.WithGlobals(i32)),
			nil, []program.Symbol{sym("log", instr.SpaceGlobal, 0)})
		second := log(instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_MUL),
			instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.GLOBAL_SET, 0))
		main := log(instr.MustNew(instr.GLOBAL_GET, 0))

		linked, err := program.Link(first, second, main)
		require.NoError(t, err)
		require.Equal(t, []types.Boxed{types.BoxI32(12)}, run(t, linked))
		require.Equal(t, instr.Marshal([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
			instr.MustNew(instr.GLOBAL_GET, 0),
		}), linked.Code)
		for _, c := range linked.Constants {
			require.Equal(t, "init", c.(*types.Function).Name)
		}

		reversed, err := program.Link(second, first, main)
		require.NoError(t, err)
		require.Equal(t, []types.Boxed{types.BoxI32(1)}, run(t, reversed))
	})

	t.Run("skips an input without top-level code and ends an init at its own return", func(t *testing.T) {
		early := program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.RETURN), instr.MustNew(instr.I32_CONST, 6)})
		main := program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 7)})
		linked, err := program.Link(inc(), early, main)
		require.NoError(t, err)
		require.Len(t, linked.Constants, 2)
		require.Equal(t, []types.Boxed{types.BoxI32(7)}, run(t, linked))
	})

	t.Run("shifts main's handlers and positions and keeps init debug facts", func(t *testing.T) {
		b := program.NewBuilder()
		start, end, catch := b.Label(), b.Label(), b.Label()
		b.Bind(start).Emit(instr.I32_CONST, 5).Emit(instr.THROW).Bind(end).Bind(catch).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD)
		b.Try(start, end, catch, 0)
		main := b.MustBuild()
		main.Positions = []instr.Position{{IP: 0, Source: 3}, {IP: 5, Source: 4}}

		init := program.New([]instr.Instruction{instr.MustNew(instr.NOP), instr.MustNew(instr.NOP)}, program.WithPositions(instr.Position{IP: 1, Source: 9}))
		before := main.Handlers[0]

		linked, err := program.Link(init, main)
		require.NoError(t, err)
		require.Equal(t, []types.Boxed{types.BoxI32(6)}, run(t, linked))
		require.Equal(t, instr.Handler{Start: before.Start + 4, End: before.End + 4, Catch: before.Catch + 4, Depth: before.Depth}, linked.Handlers[0])
		require.Equal(t, []instr.Position{{IP: 4, Source: 3}, {IP: 9, Source: 4}}, linked.Positions)
		wrapper := linked.Constants[0].(*types.Function)
		require.Equal(t, "init", wrapper.Name)
		require.Equal(t, []instr.Position{{IP: 1, Source: 9}}, wrapper.Positions)
		require.Equal(t, byte(instr.RETURN), wrapper.Code[len(wrapper.Code)-1])
		require.Equal(t, before, main.Handlers[0])
	})

	t.Run("keeps function names and positions", func(t *testing.T) {
		fn := body(&types.FunctionType{}, instr.MustNew(instr.NOP), instr.MustNew(instr.RETURN))
		fn.Name, fn.Positions = "work", []instr.Position{{IP: 1, Source: 7}}
		lib := program.New(nil, program.WithConstants(fn))

		linked, err := program.Link(pad(), lib)
		require.NoError(t, err)
		got := linked.Constants[1].(*types.Function)
		require.Equal(t, "work", got.Name)
		require.Equal(t, []instr.Position{{IP: 1, Source: 7}}, got.Positions)
	})

	t.Run("origins attribute slots and survive a relink", func(t *testing.T) {
		abc, err := program.Link(pad(), inc(), callInc())
		require.NoError(t, err)
		require.Equal(t, []program.Origin{{}, {Constants: 1, Globals: 1, Tags: 1}, {Constants: 2, Globals: 1, Tags: 1}}, abc.Origins)

		relinked, err := program.Link(pad(), must(t, inc(), callInc()))
		require.NoError(t, err)
		require.Equal(t, abc.String(), relinked.String())

		again, err := program.Link(must(t, pad(), inc()), callInc())
		require.NoError(t, err)
		require.Equal(t, abc.Origins, again.Origins)
	})

	t.Run("relinked origins count the slots a shared tag does not add", func(t *testing.T) {
		shared := &types.Tag{Name: "shared", Type: &types.FunctionType{}}
		own := &types.Tag{Name: "own", Type: &types.FunctionType{}}
		a := program.New(nil, program.WithTags(shared))
		b := program.New(nil, program.WithTags(own))
		c := program.New(nil, program.WithTags(shared))

		flat := must(t, c, a, b)
		require.Equal(t, []program.Origin{{}, {Tags: 1}, {Tags: 1}}, flat.Origins)
		require.Equal(t, flat.Origins, must(t, c, must(t, a, b)).Origins)
	})

	t.Run("keeps structs that differ only in field names apart and shares one tag pointer", func(t *testing.T) {
		tag := &types.Tag{Name: "yield", Type: &types.FunctionType{}}
		field := func(name string) types.Type { return types.NewStructType(types.StructField{Name: name, Type: i32}) }
		x, y := field("x"), field("y")
		a := with(program.New(nil, program.WithTypes(x), program.WithTags(tag)), nil, nil)
		b := with(program.New(nil, program.WithTypes(field("x"), y), program.WithTags(tag)), nil, []program.Symbol{sym("yield", instr.SpaceTag, 0)})

		linked, err := program.Link(a, b)
		require.NoError(t, err)
		require.Len(t, linked.Types, 2)
		require.Equal(t, "struct {x: i32}", linked.Types[0].String())
		require.Equal(t, "struct {y: i32}", linked.Types[1].String())
		require.Len(t, linked.Tags, 1)
		exported, _ := linked.Lookup("yield")
		require.Equal(t, 0, exported.Index)
	})

	t.Run("never mutates a type object of an input", func(t *testing.T) {
		field := func() types.Type { return types.NewStructType(types.StructField{Name: "x", Type: i32}) }
		canonical := program.New(nil, program.WithTypes(field()))
		other := field()
		array := types.NewArrayType(other)
		fn := &types.Function{Typ: &types.FunctionType{Params: []types.Type{other}}}
		fn.Code = instr.Marshal([]instr.Instruction{instr.MustNew(instr.RETURN)})
		user := program.New(nil, program.WithTypes(array, other), program.WithConstants(fn))

		linked, err := program.Link(canonical, user)
		require.NoError(t, err)
		require.Same(t, canonical.Types[0], linked.Types[0])
		require.Same(t, other, array.Elem)
		require.Same(t, other, fn.Typ.Params[0])
		require.Same(t, other, user.Types[1])
	})

	t.Run("rejects a pool past 65536 entries", func(t *testing.T) {
		big := func() *program.Program {
			consts := make([]types.Value, 40000)
			for i := range consts {
				consts[i] = types.I32(int32(i))
			}
			return program.New(nil, program.WithConstants(consts...))
		}
		_, err := program.Link(big(), big())
		require.ErrorIs(t, err, instr.ErrOperandRange)
		require.ErrorContains(t, err, "80000")
	})

	t.Run("is deterministic and leaves inputs unchanged", func(t *testing.T) {
		a, b := inc(), callInc()
		before := a.String() + b.String()
		first, err := program.Link(a, b)
		require.NoError(t, err)
		second, err := program.Link(a, b)
		require.NoError(t, err)
		require.Equal(t, first.String(), second.String())
		require.Equal(t, before, a.String()+b.String())
	})

	t.Run("round trips through text", func(t *testing.T) {
		linked, err := program.Link(pad(), inc(), callInc())
		require.NoError(t, err)
		parsed, err := program.Parse(strings.NewReader(linked.String()))
		require.NoError(t, err)
		require.Equal(t, linked.String(), parsed.String())
		require.Equal(t, linked.Origins, parsed.Origins)
	})

	t.Run("empty and invalid inputs", func(t *testing.T) {
		linked, err := program.Link()
		require.NoError(t, err)
		require.Equal(t, program.New(nil), linked)

		_, err = program.Link(inc(), nil)
		require.ErrorIs(t, err, program.ErrNil)
		require.ErrorContains(t, err, "input 1")

		_, err = program.Link(program.New([]instr.Instruction{instr.MustNew(instr.DROP)}))
		var verr *program.VerifyError
		require.ErrorAs(t, err, &verr)
	})
}
