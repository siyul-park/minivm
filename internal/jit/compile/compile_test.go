package compile_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"github.com/siyul-park/minivm/pass"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/types"
)

// machine records every call Lower makes, in order.
type machine struct {
	calls     []string
	kinds     []types.Kind
	arguments []types.Kind
	args      []asm.VReg
	results   []types.Kind
	upvals    bool
	ints      bool
	regs      map[ssa.Value]asm.VReg
	moves     [][2]asm.VReg
	uses      [][]asm.VReg
	words     [][]asm.VReg
	spills    []int
	sites     []compile.Call
	// suspends records every Suspend lowered.
	suspends []compile.Suspend
	// pads and rewinds record every Pad and Rewind emitted.
	pads    []compile.Point
	rewinds []compile.Point
	// held keeps a register of the machine's own live across a Suspend.
	held   bool
	consts []uint64
	// objects records what Site.Object reported for each operand of a lowered op.
	objects map[ssa.Value]transform.Object
	// operands records every Site.Operand a lowering read.
	operands []int
	// falls records, per Branch, whether one of its labels is next.
	falls []bool
	// fused records every result Site.Fuse admitted.
	fused []ssa.Value
	// shapes records every shape guard's Shape, and deopts a null operand at
	// its operation's state.
	shapes []ssa.Shape
	// native lowers MAP_SET with a slow path that bridges, as a machine that
	// serves the operation inline does.
	native bool
}

func (m *machine) Arch() asm.Arch      { return arm64.New() }
func (m *machine) Reserve() []asm.PReg { return nil }

func (m *machine) Prologue(_ *asm.Assembler, _ int, l compile.Layout, args []asm.VReg) {
	m.calls = append(m.calls, "prologue")
	m.kinds = l.Kinds
	m.arguments = l.Arguments
	m.args = args
	m.results = l.Registers
	m.upvals = l.Upvals
	m.ints = l.Ints
}

func (m *machine) Epilogue(*asm.Assembler) { m.calls = append(m.calls, "epilogue") }

func (m *machine) Enter(a *asm.Assembler, l compile.Layout) asm.Label {
	m.calls = append(m.calls, "enter")
	m.arguments = l.Arguments
	m.results = l.Registers
	label := a.Label()
	a.Bind(label)
	return label
}

func (m *machine) Restore(a *asm.Assembler, _ compile.Site) asm.Label {
	m.calls = append(m.calls, "restore")
	label := a.Label()
	a.Bind(label)
	return label
}

func (m *machine) Lower(a *asm.Assembler, op ssa.Operation, s compile.Site) bool {
	if op.Op == ssa.OpMapGet || op.Op == ssa.OpMapSet && !m.native || op.Op == ssa.OpExec && op.Code == instr.MAP_NEW_DEFAULT {
		return false
	}
	m.calls = append(m.calls, op.Op.String())
	for _, v := range op.Args {
		if o, ok := s.Object(v); ok {
			if m.objects == nil {
				m.objects = map[ssa.Value]transform.Object{}
			}
			m.objects[v] = o
		}
	}
	if m.regs == nil {
		m.regs = map[ssa.Value]asm.VReg{}
	}
	switch {
	case op.Op == ssa.OpGuardShape:
		m.shapes = append(m.shapes, op.Shape)
		a.Emit(arm64.CBZLabel(s.Reg(op.Args[0]), s.Deopt()))
	case op.Op == ssa.OpMapSet:
		exit, resume := s.Bridge()
		a.Emit(arm64.CBZLabel(s.Reg(op.Args[1]), exit))
		a.Bind(resume)
	case op.Op == ssa.OpIntSDiv:
		a.Emit(arm64.CBZLabel(s.Reg(op.Args[1]), s.Trap()))
	case op.Op == ssa.OpStructNewDefault || op.Op == ssa.OpArrayNewDefault:
		m.operands = append(m.operands, op.Shape.Index)
		exit, resume := s.Bridge()
		a.Emit(arm64.CBZLabel(s.Reg(op.Results[0]), exit))
		a.Bind(resume)
	case op.Op == ssa.OpRefRelease:
		exit, resume := s.Release(s.Reg(op.Args[0]))
		a.Emit(arm64.CBZLabel(s.Reg(op.Args[0]), exit))
		a.Bind(resume)
	case op.Op == ssa.OpStore && s.Type(op.Args[0]) == ssa.TypeI64:
		exit, resume := s.Box(s.Reg(op.Args[0]))
		a.Emit(arm64.CBNZLabel(s.Reg(op.Args[0]), exit))
		a.Bind(resume)
	}
	for _, v := range op.Results {
		if s.Fuse(v) {
			m.fused = append(m.fused, v)
		}
		m.regs[v] = s.Reg(v)
		a.Emit(arm64.LDI(s.Reg(v), 0)...)
	}
	return true
}

func (m *machine) Branch(a *asm.Assembler, t ssa.Terminator, s compile.Site, labels []asm.Label, next asm.Label) {
	m.calls = append(m.calls, t.Term.String())
	m.falls = append(m.falls, slices.Contains(labels, next))
	if t.Term != ssa.TermJump {
		a.Emit(arm64.CBNZLabel(s.Reg(t.Args[0]), labels[0]))
		labels = labels[1:]
	}
	a.Emit(arm64.BLabel(labels[len(labels)-1]))
}

func (m *machine) Return(a *asm.Assembler, t ssa.Terminator, _ compile.Site) {
	m.calls = append(m.calls, t.Term.String())
	a.Emit(arm64.RET())
}

func (m *machine) Budget(a *asm.Assembler, safepoint asm.Label, units int64) {
	m.calls = append(m.calls, fmt.Sprintf("budget %d", units))
	a.Emit(arm64.BCondLabel(arm64.OpBLE, safepoint))
}

func (m *machine) Spill(a *asm.Assembler, reg asm.VReg, slot int) {
	m.spills = append(m.spills, slot)
	a.Emit(arm64.STR(reg, arm64.SP, int16(8*slot)))
}

func (m *machine) Exit(a *asm.Assembler, id int, k jit.Kind, words, uses []asm.VReg) {
	m.calls = append(m.calls, fmt.Sprintf("exit %d %d", id, k))
	m.uses = append(m.uses, uses)
	m.words = append(m.words, words)
	for _, u := range uses {
		a.Emit(arm64.USE(u))
	}
	a.Emit(arm64.BLR(arm64.X16))
}

func (m *machine) Results(a *asm.Assembler, regs []asm.VReg) {
	m.calls = append(m.calls, "results")
	for _, r := range regs {
		a.Emit(arm64.LDI(r, 0)...)
	}
}

func (m *machine) Call(a *asm.Assembler, c compile.Call, s compile.Site) bool {
	m.calls = append(m.calls, "call")
	m.sites = append(m.sites, c)
	for _, u := range c.Live {
		a.Emit(arm64.USE(u))
	}
	a.Emit(arm64.BLabel(c.Stub))
	if !c.Generic {
		a.Bind(c.Return)
		a.Bind(c.Resume)
	}
	if c.Start {
		// A Start call reads its handle once the body returns.
		a.Emit(arm64.USE(s.Reg(c.Target)))
	}
	for _, v := range c.Results {
		a.Emit(arm64.LDI(s.Reg(v), 0)...)
	}
	a.Bind(c.Join)
	return true
}

func (m *machine) Suspend(a *asm.Assembler, c compile.Suspend, s compile.Site) {
	m.calls = append(m.calls, "suspend")
	m.suspends = append(m.suspends, c)
	held := i64(1 << 20)
	if m.held {
		a.Emit(arm64.MOVZ(held, 1, 0))
	}
	exit, resume := s.Prepare(s.Reg(c.Params[0]))
	a.Emit(arm64.BLabel(c.Fallback), arm64.BLabel(exit))
	a.Bind(resume)
	a.Bind(c.Point.Return)
	if m.held {
		a.Emit(arm64.USE(held))
	}
	for _, v := range c.Point.Results {
		a.Emit(arm64.LDI(s.Reg(v), 0)...)
	}
}

func (m *machine) Pad(a *asm.Assembler, p compile.Point, _ compile.Site) {
	m.calls = append(m.calls, "pad")
	m.pads = append(m.pads, p)
	a.Bind(p.Pad)
	a.Emit(arm64.RET())
}

func (m *machine) Rewind(a *asm.Assembler, p compile.Point, s compile.Site) {
	m.calls = append(m.calls, "rewind")
	m.rewinds = append(m.rewinds, p)
	a.Bind(p.Entry)
	for _, o := range p.Stack {
		a.Emit(arm64.LDI(s.Reg(o.Value), 0)...)
	}
	for _, local := range p.Locals {
		a.Emit(arm64.LDI(s.Reg(local.Value), 0)...)
	}
	for _, v := range slices.Concat(p.Results, p.Consts) {
		a.Emit(arm64.LDI(s.Reg(v), 0)...)
	}
	a.Emit(arm64.BLabel(p.Return))
}

func (m *machine) Move(a *asm.Assembler, dst, src asm.VReg) {
	m.calls = append(m.calls, "move")
	m.moves = append(m.moves, [2]asm.VReg{dst, src})
	a.Emit(arm64.MOV(dst, src))
}

func (m *machine) Const(a *asm.Assembler, dst asm.VReg, word uint64) {
	m.calls = append(m.calls, "const")
	m.consts = append(m.consts, word)
	a.Emit(arm64.LDI(dst, 0)...)
}

func i32(id int32) asm.VReg { return asm.NewVReg(id, asm.RegTypeInt, asm.Width32) }
func i64(id int32) asm.VReg { return asm.NewVReg(id, asm.RegTypeInt, asm.Width64) }

// state adds the interpreter state at ip with stack to block.
func state(b *ssa.Builder, block, ip int, stack ...ssa.Operand) ssa.Value {
	v := b.Value(ssa.TypeState)
	b.Add(block, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1, IP: ip, Returns: 1, Stack: stack}}, Results: []ssa.Value{v}})
	return v
}

// function is a bytecode function of code whose params and locals are i32
// slots.
func function(params, locals int, code ...instr.Instruction) *types.Function {
	slots := func(n int) []types.Type {
		var out []types.Type
		for range n {
			out = append(out, types.TypeI32())
		}
		return out
	}
	return &types.Function{
		Typ:    &types.FunctionType{Params: slots(params), Returns: []types.Type{types.TypeI32()}},
		Locals: slots(locals),
		Code:   instr.Marshal(code),
	}
}

func constant(b *ssa.Builder, block int, c types.Boxed) ssa.Value {
	v := b.Value(ssa.TypeOf(c.Kind()))
	b.Add(block, ssa.Operation{Op: ssa.OpConst, Const: c.Word(), Results: []ssa.Value{v}})
	return v
}

func TestLower(t *testing.T) {
	t.Run("Site.Object reports the object of a constant reference and nothing else", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		known, unknown, scalar := constant(b, entry, types.BoxRef(1)), constant(b, entry, types.BoxRef(2)), constant(b, entry, types.BoxI32(1))
		raw := b.Value(ssa.TypeI64)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: types.BoxRef(1).Word(), Results: []ssa.Value{raw}})
		dynamic, state := b.Value(ssa.TypeI32), b.Value(ssa.TypeState)
		b.Add(entry, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1, IP: 1}}, Results: []ssa.Value{state}})
		b.Add(entry, ssa.Operation{Op: ssa.OpIntSDiv, Args: []ssa.Value{scalar, scalar}, State: state, Results: []ssa.Value{dynamic}})
		b.Add(entry, ssa.Operation{Op: ssa.OpIntSDiv, Args: []ssa.Value{dynamic, scalar}, State: state, Results: []ssa.Value{b.Value(ssa.TypeI32)}})
		b.Add(entry, ssa.Operation{Op: ssa.OpRefRelease, Args: []ssa.Value{known}})
		b.Add(entry, ssa.Operation{Op: ssa.OpRefRelease, Args: []ssa.Value{unknown}})
		b.Add(entry, ssa.Operation{Op: ssa.OpRefRelease, Args: []ssa.Value{raw}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn})

		text := types.String("key")
		objects := transform.Objects{1: {String: &text}}
		m := new(machine)
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0), Module: transform.Module{Objects: objects}}, m)
		require.NoError(t, err)
		require.Equal(t, map[ssa.Value]transform.Object{known: {String: &text}}, m.objects)
	})

	t.Run("saves a deopt-only local on the side exit", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		v := constant(b, entry, types.BoxI32(7))
		state := b.Value(ssa.TypeState)
		b.Add(entry, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1, IP: 1, Locals: []ssa.Local{{Index: 0, Value: v}}}}, Results: []ssa.Value{state}})
		one := constant(b, entry, types.BoxI32(1))
		result := b.Value(ssa.TypeI32)
		dividend := constant(b, entry, types.BoxI32(8))
		b.Add(entry, ssa.Operation{Op: ssa.OpIntSDiv, Args: []ssa.Value{dividend, one}, State: state, Results: []ssa.Value{result}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn})

		m := new(machine)
		assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 1)}, m)
		require.NoError(t, err)
		exits := assembly.Exits
		require.Len(t, exits, 1)
		require.Equal(t, []int{0}, m.spills)
		require.Empty(t, m.uses[0])
		require.Equal(t, []jit.Local{{Index: 0, Value: jit.Value{Kind: types.KindI32, Loc: asm.Loc{Slot: 0, Spilled: true}}}}, exits[0].Frame.Locals)
	})

	t.Run("materializes a zero local only in the division trap stub", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		zero := constant(b, entry, types.BoxI32(0))
		x := constant(b, entry, types.BoxI32(5))
		cond, result, at := b.Value(ssa.TypeI1), b.Value(ssa.TypeI32), b.Value(ssa.TypeState)
		b.Add(entry, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1, Locals: []ssa.Local{{Index: 0, Value: zero}}}}, Results: []ssa.Value{at}})
		b.Add(entry, ssa.Operation{Op: ssa.OpIntCmp, Cond: ssa.CondEQ, Args: []ssa.Value{x, zero}, State: at, Results: []ssa.Value{cond}})
		b.Add(entry, ssa.Operation{Op: ssa.OpIntSDiv, Args: []ssa.Value{x, x}, State: at, Results: []ssa.Value{result}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{result}})
		m := new(machine)
		assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(1, 1)}, m)
		require.NoError(t, err)
		require.Equal(t, 1, slices.Index(m.calls, "const"))
		loads := 0
		for _, call := range m.calls[:slices.Index(m.calls, "return")] {
			if call == "const" {
				loads++
			}
		}
		require.Equal(t, 1, loads)
		require.Equal(t, []uint64{0}, m.consts)
		require.Equal(t, []int{0}, m.spills)
		require.Equal(t, jit.Value{Kind: types.KindI32, Loc: asm.Loc{Slot: 0, Spilled: true}}, assembly.Exits[0].Frame.Locals[0].Value)
	})

	t.Run("keeps a deopt-only local live across a call that a callee deopt can materialize", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		arg := constant(b, entry, types.BoxI32(1))
		callee := constant(b, entry, types.BoxRef(9))
		v := constant(b, entry, types.BoxI32(7))
		at := b.Value(ssa.TypeState)
		b.Add(entry, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1, IP: 0, Returns: 1, Stack: []ssa.Operand{{Value: v}, {Value: arg}, {Value: callee}}, Locals: []ssa.Local{{Index: 0, Value: v}}}}, Results: []ssa.Value{at}})
		got := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpCall, Args: []ssa.Value{arg, callee}, State: at, Results: []ssa.Value{got}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{v}})

		m := new(machine)
		assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(1, 1, instr.MustNew(instr.CALL)), Module: transform.Module{Objects: transform.Objects{9: {Function: function(1, 1)}}}}, m)
		require.NoError(t, err)
		exits := assembly.Exits
		require.Empty(t, m.spills)
		// v, a constant, is loaded once for the call's map and kept live
		// across the call; the local and the stack entry share it.
		require.Len(t, m.sites[0].Live, 1)
		frame := exits[0].Frame
		require.Equal(t, []jit.Local{{Index: 0, Value: frame.Stack[0].Value}}, frame.Locals)
	})

	t.Run("maps each value to a register of its representation", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		for _, c := range []types.Boxed{
			types.BoxI1(true), types.BoxI8(1), types.BoxI32(1), types.BoxI64(1), types.BoxRef(1),
		} {
			constant(b, entry, c)
		}
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn})

		m := new(machine)
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0)}, m)
		require.NoError(t, err)
		require.Equal(t, map[ssa.Value]asm.VReg{1: i32(1), 2: i32(2), 3: i32(3), 4: i64(4), 5: i64(5)}, m.regs)
	})

	t.Run("marks a function integer-only exactly when it holds no float value", func(t *testing.T) {
		for _, c := range []struct {
			typ  ssa.Type
			ints bool
		}{
			{ssa.TypeI64, true},
			{ssa.TypeF32, false},
			{ssa.TypeF64, false},
		} {
			b := ssa.New("f")
			entry := b.Block()
			constant(b, entry, types.BoxI32(1))
			b.Value(c.typ)
			b.Term(entry, ssa.Terminator{Term: ssa.TermReturn})

			m := new(machine)
			_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0)}, m)
			require.NoError(t, err)
			require.Equal(t, c.ints, m.ints, c.typ.String())
		}
	})

	t.Run("lays blocks out in reverse postorder", func(t *testing.T) {
		b := ssa.New("f")
		entry, left, right, join := b.Block(), b.Block(), b.Block(), b.Block()
		cond := constant(b, entry, types.BoxI32(0))
		b.Term(entry, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{cond}, Edges: []ssa.Edge{{Block: left}, {Block: right}}})
		b.Term(left, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: join}}})
		b.Term(right, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: join}}})
		b.Term(join, ssa.Terminator{Term: ssa.TermComplete})

		m := new(machine)
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0)}, m)
		require.NoError(t, err)
		require.Equal(t, []string{"prologue", "const", "brif", "jump", "jump", "complete", "epilogue", "enter"}, m.calls)
		require.Equal(t, []bool{true, false, true}, m.falls)
	})

	t.Run("lays a loop's body right after its header whichever successor the branch names first", func(t *testing.T) {
		for _, first := range []bool{true, false} {
			b := ssa.New("f")
			entry, header, body, exit := b.Block(), b.Block(), b.Block(), b.Block()
			b.Term(entry, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: header}}})
			value := constant(b, header, types.BoxI32(1))
			at := state(b, header, 9, ssa.Operand{Value: value})
			b.Add(header, ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Space: ssa.SpaceLocal}, Args: []ssa.Value{value}, State: at})
			edges := []ssa.Edge{{Block: body}, {Block: exit}}
			if !first {
				slices.Reverse(edges)
			}
			b.Term(header, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{value}, Edges: edges})
			b.Term(body, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: header}}})
			b.Term(exit, ssa.Terminator{Term: ssa.TermReturn})

			m := new(machine)
			_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 1)}, m)
			require.NoError(t, err)
			require.Equal(t, []string{"prologue", "jump", "const", "budget 1", "store", "brif", "jump", "return", "exit 0 2", "jump", "epilogue", "enter"}, m.calls, "body first: %v", first)
		}
	})

	t.Run("never loads a zero that only an int.cmp takes as its second operand", func(t *testing.T) {
		b := ssa.New("f")
		entry, header, body, exit := b.Block(), b.Block(), b.Block(), b.Block()
		b.Term(entry, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: header}}})
		x, zero, cond := constant(b, header, types.BoxI32(5)), constant(b, header, types.BoxI32(0)), b.Value(ssa.TypeI1)
		at := state(b, header, 9, ssa.Operand{Value: x}, ssa.Operand{Value: zero})
		b.Add(header, ssa.Operation{Op: ssa.OpIntCmp, Cond: ssa.CondEQ, Args: []ssa.Value{x, zero}, State: at, Results: []ssa.Value{cond}})
		b.Term(header, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{cond}, Edges: []ssa.Edge{{Block: exit}, {Block: body}}})
		b.Term(body, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: header}}})
		b.Term(exit, ssa.Terminator{Term: ssa.TermReturn})

		m := new(machine)
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0)}, m)

		require.NoError(t, err)
		loads := 0
		for _, call := range m.calls[:slices.Index(m.calls, "brif")] {
			if call == "const" {
				loads++
			}
		}
		require.Equal(t, 1, loads)
		require.Contains(t, m.regs, x)
		require.NotContains(t, m.regs, zero)
	})

	t.Run("keeps a loop table's default next, the only target a table falls through to", func(t *testing.T) {
		b := ssa.New("f")
		entry, header, body, exit := b.Block(), b.Block(), b.Block(), b.Block()
		b.Term(entry, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: header}}})
		value := constant(b, header, types.BoxI32(1))
		at := state(b, header, 9, ssa.Operand{Value: value})
		b.Add(header, ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Space: ssa.SpaceLocal}, Args: []ssa.Value{value}, State: at})
		b.Term(header, ssa.Terminator{Term: ssa.TermBrTable, Args: []ssa.Value{value}, Edges: []ssa.Edge{{Block: body}, {Block: exit}}})
		b.Term(body, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: header}}})
		b.Term(exit, ssa.Terminator{Term: ssa.TermReturn})

		m := new(machine)
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 1)}, m)
		require.NoError(t, err)
		require.Equal(t, []string{"prologue", "jump", "const", "budget 1", "store", "br_table", "return", "jump", "exit 0 2", "jump", "epilogue", "enter"}, m.calls)
	})

	t.Run("falls through into an inner loop's body before the outer loop's latch", func(t *testing.T) {
		b := ssa.New("f")
		entry, outer, inner, body, latch, exit := b.Block(), b.Block(), b.Block(), b.Block(), b.Block(), b.Block()
		b.Term(entry, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: outer}}})
		for _, header := range []struct{ block, in, out int }{{outer, inner, exit}, {inner, body, latch}} {
			value := constant(b, header.block, types.BoxI32(1))
			at := state(b, header.block, 9, ssa.Operand{Value: value})
			b.Add(header.block, ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Space: ssa.SpaceLocal}, Args: []ssa.Value{value}, State: at})
			b.Term(header.block, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{value}, Edges: []ssa.Edge{{Block: header.in}, {Block: header.out}}})
		}
		constant(b, body, types.BoxI32(2))
		b.Term(body, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: inner}}})
		b.Term(latch, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: outer}}})
		b.Term(exit, ssa.Terminator{Term: ssa.TermReturn})

		m := new(machine)
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 1)}, m)
		require.NoError(t, err)
		require.Equal(t, []string{"prologue", "jump", "const", "budget 1", "store", "brif", "const", "budget 1", "store", "brif", "const", "jump", "jump", "return", "exit 0 2", "jump", "exit 1 2", "jump", "epilogue", "enter"}, m.calls)
	})

	t.Run("fuses a compare whose only use is the branch right after it", func(t *testing.T) {
		b := ssa.New("f")
		entry, left, right := b.Block(), b.Block(), b.Block()
		x := constant(b, entry, types.BoxI32(1))
		y := constant(b, entry, types.BoxI32(2))
		at := state(b, entry, 0, ssa.Operand{Value: x}, ssa.Operand{Value: y})
		less := b.Value(ssa.TypeI1)
		b.Add(entry, ssa.Operation{Op: ssa.OpIntCmp, Cond: ssa.CondSLT, Args: []ssa.Value{x, y}, State: at, Results: []ssa.Value{less}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{less}, Edges: []ssa.Edge{{Block: left}, {Block: right}}})
		b.Term(left, ssa.Terminator{Term: ssa.TermComplete})
		b.Term(right, ssa.Terminator{Term: ssa.TermComplete})

		m := new(machine)
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0)}, m)
		require.NoError(t, err)
		require.Equal(t, []ssa.Value{less}, m.fused)
	})

	t.Run("keeps a compare a state also names in its register", func(t *testing.T) {
		b := ssa.New("f")
		entry, left, right := b.Block(), b.Block(), b.Block()
		x := constant(b, entry, types.BoxI32(1))
		y := constant(b, entry, types.BoxI32(2))
		at := state(b, entry, 0, ssa.Operand{Value: x}, ssa.Operand{Value: y})
		less := b.Value(ssa.TypeI1)
		b.Add(entry, ssa.Operation{Op: ssa.OpIntCmp, Cond: ssa.CondSLT, Args: []ssa.Value{x, y}, State: at, Results: []ssa.Value{less}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{less}, Edges: []ssa.Edge{{Block: left}, {Block: right}}})
		b.Term(left, ssa.Terminator{Term: ssa.TermComplete})
		after := state(b, right, 4, ssa.Operand{Value: less})
		b.Term(right, ssa.Terminator{Term: ssa.TermComplete, State: after})

		m := new(machine)
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0)}, m)
		require.NoError(t, err)
		require.Empty(t, m.fused)
	})

	t.Run("moves each edge into its own successor's parameters", func(t *testing.T) {
		b := ssa.New("f")
		entry, left, right := b.Block(), b.Block(), b.Block()
		l := b.Param(left, ssa.TypeI32)
		r := b.Param(right, ssa.TypeI32)
		value := constant(b, entry, types.BoxI32(1))
		b.Term(entry, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{value}, Edges: []ssa.Edge{
			{Block: left, Args: []ssa.Value{value}},
			{Block: right, Args: []ssa.Value{value}},
		}})
		b.Term(left, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{l}})
		b.Term(right, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{r}})

		m := new(machine)
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0)}, m)
		require.NoError(t, err)
		require.Equal(t, [][2]asm.VReg{{i32(1), i32(3)}, {i32(2), i32(3)}}, m.moves)
		require.Equal(t, []string{
			"prologue", "const", "brif", "return", "return",
			"move", "jump", "move", "jump", "epilogue", "enter",
		}, m.calls)
	})

	t.Run("breaks a swap cycle through one scratch register", func(t *testing.T) {
		b := ssa.New("f")
		entry, loop := b.Block(), b.Block()
		p := b.Param(loop, ssa.TypeI32)
		q := b.Param(loop, ssa.TypeI32)
		x := constant(b, entry, types.BoxI32(1))
		y := constant(b, entry, types.BoxI32(2))
		b.Term(entry, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: loop, Args: []ssa.Value{x, y}}}})
		at := state(b, loop, 0)
		b.Add(loop, ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Space: ssa.SpaceLocal}, Args: []ssa.Value{p}, State: at})
		b.Term(loop, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: loop, Args: []ssa.Value{q, p}}}})

		m := new(machine)
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 1)}, m)
		require.NoError(t, err)
		scratch := i32(6)
		require.Equal(t, [][2]asm.VReg{
			{i32(1), i32(3)}, {i32(2), i32(4)},
			{scratch, i32(2)}, {i32(2), i32(1)}, {i32(1), scratch},
		}, m.moves)
	})

	t.Run("bridges an operation the machine declines", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		m1 := constant(b, entry, types.BoxRef(1))
		key := constant(b, entry, types.BoxI32(2))
		at := state(b, entry, 0, ssa.Operand{Value: m1, Owned: true}, ssa.Operand{Value: key})
		got := b.Value(ssa.TypeRef)
		b.Add(entry, ssa.Operation{Op: ssa.OpMapGet, Args: []ssa.Value{m1, key}, State: at, Results: []ssa.Value{got}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})

		m := new(machine)
		assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0, instr.MustNew(instr.MAP_GET))}, m)
		require.NoError(t, err)
		exits := assembly.Exits
		require.Equal(t, []string{"prologue", "const", "const", "exit 0 1", "results", "return", "epilogue", "enter"}, m.calls)
		require.Equal(t, [][]asm.VReg{{i64(1), i32(2)}}, m.uses)
		require.Equal(t, []jit.Exit{{
			Kind: jit.ExitBridge,
			Code: instr.MAP_GET,
			Pops: 2,
			Frame: jit.Frame{Address: 1, IP: 0, Returns: 1, Stack: []jit.Operand{
				{Value: jit.Value{Kind: types.KindRef, Loc: asm.Loc{Reg: arm64.X0}}, Owned: true},
				{Value: jit.Value{Kind: types.KindI32, Loc: asm.Loc{Reg: arm64.W1}}},
			}},
			Results: []types.Kind{types.KindRef},
		}}, exits)
	})

	t.Run("rejects a bridge whose state names another opcode", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		m1 := constant(b, entry, types.BoxRef(1))
		key := constant(b, entry, types.BoxI32(2))
		at := state(b, entry, 0, ssa.Operand{Value: m1}, ssa.Operand{Value: key})
		got := b.Value(ssa.TypeRef)
		b.Add(entry, ssa.Operation{Op: ssa.OpMapGet, Args: []ssa.Value{m1, key}, State: at, Results: []ssa.Value{got}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})

		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0, instr.MustNew(instr.CALL))}, new(machine))
		require.ErrorIs(t, err, compile.ErrInlined)
	})

	t.Run("places a resumable bridge stub and hands its shape's type index to the machine", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		at := state(b, entry, 0)
		got := b.Value(ssa.TypeRef)
		b.Add(entry, ssa.Operation{Op: ssa.OpStructNewDefault, Shape: ssa.Shape{Form: ssa.FormStruct, Index: 7}, State: at, Results: []ssa.Value{got}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})

		m := new(machine)
		assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0, instr.MustNew(instr.STRUCT_NEW_DEFAULT, 7))}, m)
		require.NoError(t, err)
		require.Equal(t, []int{7}, m.operands)
		require.Equal(t, []string{"prologue", "struct.new_default", "return", "exit 0 1", "results", "jump", "epilogue", "enter"}, m.calls)
		require.Len(t, assembly.Exits, 1)
		require.Equal(t, jit.ExitBridge, assembly.Exits[0].Kind)
		require.Equal(t, instr.STRUCT_NEW_DEFAULT, assembly.Exits[0].Code)
		require.Equal(t, []types.Kind{types.KindRef}, assembly.Exits[0].Results)
	})

	t.Run("admits default allocation bridges only for matching type indexes", func(t *testing.T) {
		for _, op := range []ssa.Op{ssa.OpStructNewDefault, ssa.OpArrayNewDefault} {
			for _, index := range []int{7, 8} {
				b := ssa.New("f")
				entry := b.Block()
				operation := ssa.Operation{Op: op, Shape: ssa.Shape{Form: ssa.FormStruct, Index: 7}}
				code := instr.STRUCT_NEW_DEFAULT
				if op == ssa.OpArrayNewDefault {
					operation.Shape.Form = ssa.FormArray
					operation.Args = []ssa.Value{constant(b, entry, types.BoxI32(1))}
					code = instr.ARRAY_NEW_DEFAULT
				}
				operands := []ssa.Operand{}
				for _, v := range operation.Args {
					operands = append(operands, ssa.Operand{Value: v})
				}
				operation.State = state(b, entry, 0, operands...)
				operation.Results = []ssa.Value{b.Value(ssa.TypeRef)}
				b.Add(entry, operation)
				b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: operation.Results})
				_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0, instr.MustNew(code, uint64(index)))}, new(machine))
				if index == 7 {
					require.NoError(t, err)
				} else {
					require.ErrorIs(t, err, compile.ErrInlined)
				}
			}
		}
	})

	t.Run("bridges a heap write with the stored value it adopts", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		m1 := constant(b, entry, types.BoxRef(1))
		key := constant(b, entry, types.BoxI32(2))
		val := constant(b, entry, types.BoxRef(3))
		at := state(b, entry, 0, ssa.Operand{Value: m1}, ssa.Operand{Value: key}, ssa.Operand{Value: val, Owned: true})
		b.Add(entry, ssa.Operation{Op: ssa.OpMapSet, Args: []ssa.Value{m1, key, val}, State: at})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn})

		m := new(machine)
		assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0, instr.MustNew(instr.MAP_SET))}, m)
		require.NoError(t, err)
		exits := assembly.Exits
		require.Len(t, exits, 1)
		require.Equal(t, jit.ExitBridge, exits[0].Kind)
		require.Equal(t, 3, exits[0].Pops)
		require.Equal(t, 1, exits[0].Adopts)
	})

	t.Run("deopts a failed check at its operation's state as the operation's own trap", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		x := constant(b, entry, types.BoxI32(6))
		y := constant(b, entry, types.BoxI32(0))
		at := state(b, entry, 3, ssa.Operand{Value: x}, ssa.Operand{Value: y})
		q := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpIntSDiv, Args: []ssa.Value{x, y}, State: at, Results: []ssa.Value{q}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{q}})

		m := new(machine)
		assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0)}, m)
		require.NoError(t, err)
		exits := assembly.Exits
		require.Equal(t, []string{"prologue", "const", "const", "int.sdiv", "return", "exit 0 0", "epilogue", "enter"}, m.calls)
		require.Len(t, exits, 1)
		require.Equal(t, jit.ExitDeopt, exits[0].Kind)
		require.Equal(t, jit.ClassTrap, exits[0].Class)
		require.Equal(t, 3, exits[0].Frame.IP)
	})

	t.Run("places a deopt stub after the next terminator that does not fall through", func(t *testing.T) {
		b := ssa.New("f")
		entry, left, right := b.Block(), b.Block(), b.Block()
		x := constant(b, entry, types.BoxI32(6))
		y := constant(b, entry, types.BoxI32(0))
		at := state(b, entry, 3, ssa.Operand{Value: x}, ssa.Operand{Value: y})
		q := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpIntSDiv, Args: []ssa.Value{x, y}, State: at, Results: []ssa.Value{q}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{q}, Edges: []ssa.Edge{{Block: left}, {Block: right}}})
		b.Term(left, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{x}})
		b.Term(right, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{y}})

		m := new(machine)
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0)}, m)
		require.NoError(t, err)
		require.Equal(t, []string{"prologue", "const", "const", "int.sdiv", "brif", "return", "exit 0 0", "return", "epilogue", "enter"}, m.calls)
	})

	t.Run("resumes after a release exit", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		ref := constant(b, entry, types.BoxRef(3))
		at := state(b, entry, 5)
		b.Add(entry, ssa.Operation{Op: ssa.OpRefRelease, Args: []ssa.Value{ref}, State: at})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn})

		m := new(machine)
		assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0)}, m)
		require.NoError(t, err)
		exits := assembly.Exits
		require.Equal(t, []string{"prologue", "const", "ref.release", "return", "exit 0 3", "jump", "epilogue", "enter"}, m.calls)
		require.Equal(t, []jit.Exit{{Kind: jit.ExitRelease}}, exits)
		require.Equal(t, [][]asm.VReg{{i64(1)}}, m.words)
	})

	t.Run("maps a box exit with the word and a full state", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		wide := constant(b, entry, types.BoxI64(1))
		at := state(b, entry, 9, ssa.Operand{Value: wide})
		b.Add(entry, ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Space: ssa.SpaceLocal}, Args: []ssa.Value{wide}, State: at})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn})

		m := new(machine)
		assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 1)}, m)
		require.NoError(t, err)
		exits := assembly.Exits
		require.Len(t, exits, 1)
		require.Equal(t, jit.ExitBox, exits[0].Kind)
		require.Equal(t, [][]asm.VReg{{i64(1)}}, m.words)
		require.Equal(t, 9, exits[0].Frame.IP)
	})

	t.Run("lowers a wide i64 constant through a remat stall in a function with a call", func(t *testing.T) {
		seed := int64(-3750763034362895579)
		b := ssa.New("f")
		entry := b.Block()
		wide := b.Value(ssa.TypeI64)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: uint64(seed), Results: []ssa.Value{wide}})
		arg := constant(b, entry, types.BoxI32(7))
		callee := constant(b, entry, types.BoxRef(2))
		// wide sits below the call's own operands, so it stays a deopt-only
		// map entry, materialized only at the exit stall.
		at := state(b, entry, 0, ssa.Operand{Value: wide}, ssa.Operand{Value: arg}, ssa.Operand{Value: callee})
		got := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpCall, Args: []ssa.Value{arg, callee}, State: at, Results: []ssa.Value{got}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})

		m := new(machine)
		caller := function(1, 1, instr.MustNew(instr.CALL))
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: caller, Module: transform.Module{Objects: transform.Objects{2: {Function: function(1, 2)}}}}, m)
		require.NoError(t, err)
		require.Contains(t, m.consts, uint64(seed))
	})

	t.Run("calls a resolved function at the frame base above its operands, borrowing a callee its state does not own", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		below := constant(b, entry, types.BoxI32(5))
		arg := constant(b, entry, types.BoxI32(7))
		callee := constant(b, entry, types.BoxRef(2))
		at := state(b, entry, 0, ssa.Operand{Value: below}, ssa.Operand{Value: arg}, ssa.Operand{Value: callee})
		got := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpCall, Args: []ssa.Value{arg, callee}, State: at, Results: []ssa.Value{got}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})

		m := new(machine)
		caller := function(1, 1, instr.MustNew(instr.CALL))
		assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: caller, Module: transform.Module{Objects: transform.Objects{2: {Function: function(1, 2)}}}}, m)
		require.NoError(t, err)
		exits := assembly.Exits
		require.Len(t, assembly.Sites, 1)
		require.Equal(t, 0, assembly.Sites[0].Exit)
		require.Positive(t, assembly.Sites[0].Offset)
		require.Equal(t, []string{"prologue", "const", "call", "return", "exit 0 4", "results", "jump", "const", "const", "const", "exit 1 2", "jump", "epilogue", "enter"}, m.calls)
		site := m.sites[0]
		site.Stub = 0
		site.Safepoint = 0
		site.Resume = 0
		site.Return = 0
		site.Join = 0
		require.Equal(t, compile.Call{
			Callee: 2, Target: callee, Args: []ssa.Value{arg}, Results: []ssa.Value{got},
			Base: 3, Size: 3, Exit: 0, Live: []asm.VReg{i32(11)}, Owned: false,
			Registers: []types.Kind{types.KindI32},
			Arguments: []types.Kind{types.KindI32},
		}, site)
		require.Equal(t, []jit.Exit{
			{
				Kind:   jit.ExitCall,
				Callee: 2,
				Args:   1,
				Owned:  false,
				Frame: jit.Frame{Address: 1, IP: 1, Returns: 1, Stack: []jit.Operand{
					{Value: jit.Value{Kind: types.KindI32, Loc: asm.Loc{Reg: arm64.W0}}},
				}},
				Results: []types.Kind{types.KindI32},
			},
			{
				Kind: jit.ExitSafepoint,
				Frame: jit.Frame{Address: 1, IP: 0, Returns: 1, Stack: []jit.Operand{
					{Value: jit.Value{Kind: types.KindI32, Loc: asm.Loc{Reg: arm64.W0}}},
					{Value: jit.Value{Kind: types.KindI32, Loc: asm.Loc{Reg: arm64.W1}}},
					{Value: jit.Value{Kind: types.KindRef, Loc: asm.Loc{Reg: arm64.X2}}},
				}},
			},
		}, exits)
	})

	t.Run("resumes a call exit after the instruction of the function its state names", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		arg := constant(b, entry, types.BoxI32(7))
		callee := constant(b, entry, types.BoxRef(2))
		at := b.Value(ssa.TypeState)
		b.Add(entry, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 3, IP: 0, Returns: 1, Stack: []ssa.Operand{{Value: arg}, {Value: callee}}}}, Results: []ssa.Value{at}})
		got := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpCall, Args: []ssa.Value{arg, callee}, State: at, Results: []ssa.Value{got}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})

		root := function(1, 0, instr.MustNew(instr.I32_CONST, 0))
		member := function(1, 0, instr.MustNew(instr.CALL))
		objects := transform.Objects{1: {Function: root}, 2: {Function: function(1, 0)}, 3: {Function: member}}
		assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: root, Module: transform.Module{Objects: objects}, Address: 1}, new(machine))
		require.NoError(t, err)
		require.Equal(t, jit.ExitCall, assembly.Exits[0].Kind)
		require.Equal(t, 3, assembly.Exits[0].Frame.Address)
		require.Equal(t, instr.MustNew(instr.CALL).Width(), assembly.Exits[0].Frame.IP)
	})

	t.Run("calls the closure its call names, passing its upvals and mapping it on the call exit", func(t *testing.T) {
		target := &types.Function{Typ: &types.FunctionType{Returns: []types.Type{types.TypeI32()}}, Captures: []types.Type{types.TypeI32()}}
		b := ssa.New("f")
		entry := b.Block()
		closure := b.Value(ssa.TypeRef)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Space: ssa.SpaceLocal}, Results: []ssa.Value{closure}})
		at := state(b, entry, 0, ssa.Operand{Value: closure})
		got := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpCall, Shape: ssa.Shape{Form: ssa.FormClosure, Function: 2, Captures: 1}, Args: []ssa.Value{closure}, State: at, Results: []ssa.Value{got}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})

		m := new(machine)
		caller := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI32()}}, Code: instr.Marshal([]instr.Instruction{instr.MustNew(instr.CALL)})}
		assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: caller, Module: transform.Module{Objects: transform.Objects{2: {Function: target}}}}, m)
		require.NoError(t, err)
		exits := assembly.Exits
		require.Equal(t, 2, m.sites[0].Callee)
		require.Equal(t, closure, m.sites[0].Target)
		require.True(t, m.sites[0].Upvals)
		require.False(t, m.sites[0].Owned)
		require.Equal(t, jit.ExitCall, exits[0].Kind)
		require.Equal(t, 2, exits[0].Callee)
		require.NotNil(t, exits[0].Target)
		require.Equal(t, types.KindRef, exits[0].Target.Kind)
	})

	t.Run("starts a fresh continuation's body, mapping its handle on the call exit and serving the RESUME through its stub", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		arg := constant(b, entry, types.BoxI32(7))
		handle := b.Value(ssa.TypeRef)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Space: ssa.SpaceLocal, Index: 1}, Results: []ssa.Value{handle}})
		at := state(b, entry, 0, ssa.Operand{Value: arg}, ssa.Operand{Value: handle, Owned: true})
		got := b.Value(ssa.TypeI32)
		body := function(1, 0)
		b.Add(entry, ssa.Operation{Op: ssa.OpCall, Shape: ssa.Shape{Form: ssa.FormResume, Function: 2, Type: uintptr(unsafe.Pointer(body.Typ))}, Args: []ssa.Value{arg, handle}, State: at, Results: []ssa.Value{got}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})

		code, err := instr.NewBuilder().Resume(nil).Assemble()
		require.NoError(t, err)
		resume := code[0]
		m := new(machine)
		caller := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeAny()}, Returns: []types.Type{types.TypeI32()}}, Code: instr.Marshal(code)}
		assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: caller, Module: transform.Module{Objects: transform.Objects{2: {Function: body}}}, Address: 1}, m)
		require.NoError(t, err)
		require.Len(t, m.sites, 1)
		site := m.sites[0]
		require.True(t, site.Start)
		require.Equal(t, 2, site.Callee)
		require.Equal(t, handle, site.Target)
		require.True(t, site.Owned)
		require.Equal(t, []types.Kind{types.KindI32}, site.Arguments, "a fresh body takes its params by its convention")

		var call, served *jit.Exit
		for k := range assembly.Exits {
			switch e := &assembly.Exits[k]; e.Kind {
			case jit.ExitCall:
				call = e
			case jit.ExitResume:
				served = e
			}
		}
		require.NotNil(t, call)
		require.Equal(t, instr.RESUME, call.Code, "the call exit marks a RESUME's body start")
		require.Equal(t, 2, call.Callee)
		require.NotNil(t, call.Target, "the call exit maps the handle its prompt owns")
		require.Equal(t, types.KindRef, call.Target.Kind)
		require.Equal(t, resume.Width(), call.Frame.IP, "the resumer continues past the RESUME")
		require.Empty(t, call.Frame.Stack)
		require.NotNil(t, served, "the stub has the interpreter serve the RESUME")
		require.Equal(t, instr.RESUME, served.Code)
		require.Equal(t, 0, served.Frame.IP, "the interpreter serves the RESUME itself")
		require.Empty(t, served.Frame.Stack, "the RESUME's values and handle are in the callee frame's slots")
		require.Equal(t, 1, served.Args)
		require.NotNil(t, served.Target, "the stub maps the handle the RESUME passes")
		require.True(t, served.Owned)
		require.Equal(t, []types.Kind{types.KindI32}, served.Returns)
		require.Zero(t, served.Tags)
	})

	t.Run("serves a RESUME_THROW or a RESUME of a body native code cannot run, reading its values from slots", func(t *testing.T) {
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		for _, op := range []instr.Opcode{instr.RESUME, instr.RESUME_THROW} {
			b := ssa.New("f")
			entry := b.Block()
			below, exn := constant(b, entry, types.BoxI32(5)), constant(b, entry, types.BoxI32(7))
			handle := b.Value(ssa.TypeRef)
			b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Space: ssa.SpaceLocal}, Results: []ssa.Value{handle}})
			at := state(b, entry, 0, ssa.Operand{Value: below}, ssa.Operand{Value: exn}, ssa.Operand{Value: handle, Owned: true})
			got, yielded, by, selector := b.Value(ssa.TypeI32), b.Value(ssa.TypeI32), b.Value(ssa.TypeRef), b.Value(ssa.TypeI32)
			b.Add(entry, ssa.Operation{Op: ssa.OpCall, Shape: ssa.Shape{Form: ssa.FormResume}, Const: 0b1, Args: []ssa.Value{exn, handle}, State: at, Results: []ssa.Value{got, yielded, by, selector}})
			b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})

			code, err := instr.NewBuilder().Emit(op, 0, 0).Assemble()
			require.NoError(t, err)
			m := new(machine)
			caller := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI32()}}, Code: instr.Marshal(code)}
			assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: caller, Module: transform.Module{Tags: []*types.Tag{yield}}, Address: 1}, m)
			require.NoError(t, err, op)
			require.Len(t, m.sites, 1, op)
			site := m.sites[0]
			require.True(t, site.Generic, op)
			require.False(t, site.Start, op)
			require.Equal(t, handle, site.Target, op)
			require.Equal(t, []ssa.Value{exn}, site.Args, op)
			require.Equal(t, []ssa.Value{got}, site.Results, op)
			require.Equal(t, []compile.Clause{{Bit: 0, Values: []ssa.Value{yielded, by}}}, site.Clauses, op)
			require.Equal(t, selector, site.Selector, op)
			require.Equal(t, 2, site.Base, op)
			require.Equal(t, 2, site.Size, op)

			var served *jit.Exit
			for k := range assembly.Exits {
				if e := &assembly.Exits[k]; e.Kind == jit.ExitResume {
					served = e
				}
			}
			require.NotNil(t, served, op)
			require.Equal(t, op, served.Code)
			require.Equal(t, 0, served.Frame.IP, op)
			require.Len(t, served.Frame.Stack, 1, "the operand below the RESUME's own")
			require.Equal(t, 1, served.Args, op)
			require.Equal(t, uint64(0b1), served.Tags, op)
			require.Equal(t, []types.Kind{types.KindI32}, served.Returns, op)
			require.True(t, served.Owned, op)
		}
	})

	t.Run("splits a switching RESUME's results into the body's returns, each delivered clause's values and the selector", func(t *testing.T) {
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		ask := &types.Tag{Name: "ask", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}}
		b := ssa.New("f")
		entry := b.Block()
		handle := b.Value(ssa.TypeRef)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Space: ssa.SpaceLocal}, Results: []ssa.Value{handle}})
		at := state(b, entry, 0, ssa.Operand{Value: handle, Owned: true})
		got, yielded, by, asked, from, selector := b.Value(ssa.TypeI32), b.Value(ssa.TypeI32), b.Value(ssa.TypeRef), b.Value(ssa.TypeI32), b.Value(ssa.TypeRef), b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpCall, Shape: ssa.Shape{Form: ssa.FormResume, Function: 2}, Const: 0b11, Args: []ssa.Value{handle}, State: at, Results: []ssa.Value{got, yielded, by, asked, from, selector}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})

		code, err := instr.NewBuilder().Resume(nil).Assemble()
		require.NoError(t, err)
		m := new(machine)
		caller := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI32()}}, Code: instr.Marshal(code)}
		_, err = compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: caller, Module: transform.Module{Objects: transform.Objects{2: {Function: function(0, 0)}}, Tags: []*types.Tag{yield, ask}}, Address: 1}, m)
		require.NoError(t, err)
		require.Len(t, m.sites, 1)
		site := m.sites[0]
		require.Equal(t, uint64(0b11), site.Tags)
		require.Equal(t, []ssa.Value{got}, site.Results)
		require.Equal(t, []compile.Clause{
			{Bit: 0, Values: []ssa.Value{yielded, by}},
			{Bit: 1, Values: []ssa.Value{asked, from}},
		}, site.Clauses)
		require.Equal(t, selector, site.Selector)
	})

	t.Run("suspends at a SUSPEND through its Point, falling back to the SUSPEND and preparing the image at its state", func(t *testing.T) {
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}}
		b := ssa.New("f")
		entry := b.Block()
		below, param := constant(b, entry, types.BoxI32(1)), constant(b, entry, types.BoxI32(2))
		at := state(b, entry, 0, ssa.Operand{Value: below}, ssa.Operand{Value: param})
		resumed, sum := b.Value(ssa.TypeI32), b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpCall, Shape: ssa.Shape{Form: ssa.FormSuspend}, Args: []ssa.Value{param}, State: at, Results: []ssa.Value{resumed}})
		b.Add(entry, ssa.Operation{Op: ssa.OpIntAdd, Args: []ssa.Value{below, resumed}, Results: []ssa.Value{sum}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{sum}})

		suspend := instr.MustNew(instr.SUSPEND, 0)
		m := new(machine)
		assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 1, suspend), Module: transform.Module{Tags: []*types.Tag{yield}}, Address: 1}, m)
		require.NoError(t, err)
		require.Len(t, m.suspends, 1)
		got := m.suspends[0]
		require.Equal(t, 0, got.Bit)
		require.Equal(t, []ssa.Value{param}, got.Params)
		require.Equal(t, 1, got.Point.Function)
		require.Equal(t, suspend.Width(), got.Point.IP)
		require.Equal(t, 1, got.Point.Slots)
		require.Equal(t, 2, got.Point.Base)
		require.Equal(t, []ssa.Operand{{Value: below}}, got.Point.Stack)
		require.Equal(t, []ssa.Value{resumed}, got.Point.Results)
		require.Empty(t, m.pads, "a SUSPEND has no unwind pad")
		require.Len(t, m.rewinds, 1)
		require.Equal(t, []jit.Entry{{IP: suspend.Width(), Offset: assembly.Entries[0].Offset}}, assembly.Entries)
		enter := slices.Index(m.calls, "enter")
		require.Equal(t, []string{"enter", "restore"}, m.calls[enter:enter+2], "a function with a rewind entry gets a restore stub")
		require.NotZero(t, assembly.Restore)

		var prepare, fallback *jit.Exit
		for k := range assembly.Exits {
			switch e := &assembly.Exits[k]; {
			case e.Kind == jit.ExitSuspend:
				prepare = e
			case e.Kind == jit.ExitDeopt && e.Class == jit.ClassFallback:
				fallback = e
			}
		}
		require.NotNil(t, prepare, "the image is prepared at the state")
		require.Equal(t, 0, prepare.Frame.IP)
		require.NotNil(t, fallback, "the suspension falls back to the SUSPEND")
		require.Equal(t, 0, fallback.Frame.IP)
		require.Len(t, fallback.Frame.Stack, 2)
	})

	t.Run("pads a call of a function that may suspend and enters it past the call", func(t *testing.T) {
		tests := []struct {
			name     string
			suspends uint64
			osr      bool
			borrowed bool
			// wide is an i64 param the code past the call reads from its
			// register, whose slot may hold a heap cell no rewind entry
			// reloads.
			wide bool
			pads bool
		}{
			{name: "a callee that may suspend", suspends: 1, pads: true},
			{name: "a callee that never suspends", suspends: 0},
			{name: "an OSR unit", suspends: 1, osr: true},
			{name: "a borrowed reference below the call", suspends: 1, borrowed: true},
			{name: "an i64 param read past the call", suspends: 1, wide: true, pads: true},
		}
		for _, tt := range tests {
			b := ssa.New("f")
			entry := b.Block()
			below, callee := constant(b, entry, types.BoxI32(1)), constant(b, entry, types.BoxRef(2))
			operand := ssa.Operand{Value: below}
			if tt.borrowed {
				operand = ssa.Operand{Value: constant(b, entry, types.BoxRef(3))}
			}
			at := state(b, entry, 0, operand, ssa.Operand{Value: callee})
			got, sum := b.Value(ssa.TypeI32), b.Value(ssa.TypeI32)
			b.Add(entry, ssa.Operation{Op: ssa.OpCall, Args: []ssa.Value{callee}, State: at, Results: []ssa.Value{got}})
			b.Add(entry, ssa.Operation{Op: ssa.OpIntAdd, Args: []ssa.Value{below, got}, Results: []ssa.Value{sum}})
			fn := function(0, 0, instr.MustNew(instr.CALL))
			if tt.wide {
				fn.Typ = &types.FunctionType{Params: []types.Type{types.TypeI64()}, Returns: fn.Typ.Returns}
				b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Space: ssa.SpaceLocal}, Results: []ssa.Value{b.Value(ssa.TypeI64)}})
			}
			b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{sum}})

			call := instr.MustNew(instr.CALL)
			m := new(machine)
			objects := transform.Objects{2: {Function: function(0, 0), Suspends: tt.suspends}}
			assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: fn, Module: transform.Module{Objects: objects}, Address: 1, OSR: tt.osr}, m)
			require.NoError(t, err, tt.name)
			require.Len(t, m.sites, 1, tt.name)
			if !tt.pads {
				require.Nil(t, m.sites[0].Point, tt.name)
				require.Empty(t, m.pads, tt.name)
				require.Empty(t, assembly.Entries, tt.name)
				continue
			}
			require.NotNil(t, m.sites[0].Point, tt.name)
			point := *m.sites[0].Point
			require.Equal(t, call.Width(), point.IP, tt.name)
			require.Equal(t, len(fn.Slots())+1, point.Base, tt.name)
			require.Equal(t, []ssa.Operand{{Value: below}}, point.Stack, tt.name)
			require.Equal(t, m.sites[0].Return, point.Return, tt.name)
			require.Len(t, m.pads, 1, tt.name)
			require.Equal(t, point.Pad, m.pads[0].Pad, tt.name)
			if tt.wide {
				require.Empty(t, assembly.Entries, tt.name)
				continue
			}
			require.Equal(t, []jit.Entry{{IP: call.Width(), Offset: assembly.Entries[0].Offset}}, assembly.Entries, tt.name)
		}
	})

	t.Run("pads a RESUME whose body may suspend and enters it past the RESUME under its body's callee", func(t *testing.T) {
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		other := &types.Tag{Name: "other", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		tests := []struct {
			name     string
			suspends uint64
			owned    bool
			pads     bool
		}{
			{name: "a body that may suspend", suspends: 1, owned: true, pads: true},
			{name: "a body that never suspends", owned: true},
			{name: "a handle the state borrows", suspends: 1},
		}
		for _, tt := range tests {
			b := ssa.New("f")
			entry := b.Block()
			handle := b.Value(ssa.TypeRef)
			b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Space: ssa.SpaceLocal}, Results: []ssa.Value{handle}})
			at := state(b, entry, 0, ssa.Operand{Value: handle, Owned: tt.owned})
			got := b.Value(ssa.TypeI32)
			b.Add(entry, ssa.Operation{Op: ssa.OpCall, Shape: ssa.Shape{Form: ssa.FormResume, Function: 2}, Args: []ssa.Value{handle}, State: at, Results: []ssa.Value{got}})
			b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})

			ib := instr.NewBuilder()
			taken := ib.Label()
			ib.Resume([]uint64{1}, taken)
			ib.Bind(taken)
			code, err := ib.Assemble()
			require.NoError(t, err, tt.name)
			resume := instr.Instruction(instr.Marshal(code))
			m := new(machine)
			caller := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI32()}}, Code: instr.Marshal(code)}
			// The handle is suspended: it passes nothing the body's param
			// takes.
			objects := transform.Objects{2: {Function: function(1, 0), Suspends: tt.suspends}}
			assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: caller, Module: transform.Module{Objects: objects, Tags: []*types.Tag{yield, other}}, Address: 1}, m)
			require.NoError(t, err, tt.name)
			require.Len(t, m.sites, 1, tt.name)
			site := m.sites[0]
			require.Empty(t, site.Arguments, "%s: a suspended body takes no param by its convention", tt.name)
			require.Equal(t, uint64(0b10), site.Takes, "%s: the prompt takes the tags of its clauses", tt.name)
			if !tt.pads {
				require.Nil(t, site.Point, tt.name)
				require.Empty(t, assembly.Entries, tt.name)
				continue
			}
			require.NotNil(t, site.Point, tt.name)
			require.NotNil(t, site.Point.Start, "%s: the point pops and pushes back the call's prompt", tt.name)
			require.Equal(t, 2, site.Point.Start.Callee, tt.name)
			require.Equal(t, handle, site.Point.Start.Target, tt.name)
			require.True(t, site.Point.Owned, "%s: the body root frame owns its function's reference", tt.name)
			require.Equal(t, []jit.Entry{{IP: resume.Width(), Offset: assembly.Entries[0].Offset, Callee: 2}}, assembly.Entries, tt.name)
		}
	})

	t.Run("enters no rewind entry where a path may have passed a kind guard on a ref", func(t *testing.T) {
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}}
		suspend := instr.MustNew(instr.SUSPEND, 0)
		tests := []struct {
			name    string
			guard   string
			entries int
		}{
			{name: "no guard", entries: 1},
			{name: "a guard ahead in the block", guard: "block"},
			{name: "a guard two blocks back", guard: "predecessor"},
			{name: "a guard on another path", guard: "sibling", entries: 1},
		}
		for _, tt := range tests {
			b := ssa.New("f")
			entry, mid, other, next := b.Block(), b.Block(), b.Block(), b.Block()
			param := constant(b, entry, types.BoxI32(2))
			held := constant(b, entry, types.BoxRef(2))
			at := state(b, entry, 0, ssa.Operand{Value: param})
			guard := func(block int) {
				b.Add(block, ssa.Operation{Op: ssa.OpGuardKind, Args: []ssa.Value{held}, State: at, Results: []ssa.Value{b.Value(ssa.TypeI32)}})
			}
			if tt.guard == "predecessor" {
				guard(entry)
			}
			if tt.guard == "sibling" {
				guard(other)
			}
			b.Term(entry, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{param}, Edges: []ssa.Edge{{Block: mid}, {Block: other}}})
			b.Term(mid, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: next}}})
			b.Term(other, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{param}})
			if tt.guard == "block" {
				guard(next)
			}
			resumed := b.Value(ssa.TypeI32)
			b.Add(next, ssa.Operation{Op: ssa.OpCall, Shape: ssa.Shape{Form: ssa.FormSuspend}, Args: []ssa.Value{param}, State: at, Results: []ssa.Value{resumed}})
			b.Term(next, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{resumed}})

			assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 1, suspend), Module: transform.Module{Tags: []*types.Tag{yield}}, Address: 1}, new(machine))

			require.NoError(t, err, tt.name)
			require.Len(t, assembly.Entries, tt.entries, tt.name)
		}
	})

	t.Run("enters no rewind entry past a point whose code reads a value the entry cannot reload", func(t *testing.T) {
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}}
		tests := []struct {
			name   string
			hidden bool
			held   bool
		}{
			{name: "an SSA value outside the point's exit map", hidden: true},
			{name: "a register the machine holds across the point", held: true},
		}
		for _, tt := range tests {
			b := ssa.New("f")
			entry := b.Block()
			one, param := constant(b, entry, types.BoxI32(1)), constant(b, entry, types.BoxI32(2))
			read := one
			if tt.hidden {
				read = b.Value(ssa.TypeI32)
				b.Add(entry, ssa.Operation{Op: ssa.OpIntAdd, Args: []ssa.Value{one, param}, Results: []ssa.Value{read}})
			}
			at := state(b, entry, 0, ssa.Operand{Value: param})
			resumed, sum := b.Value(ssa.TypeI32), b.Value(ssa.TypeI32)
			b.Add(entry, ssa.Operation{Op: ssa.OpCall, Shape: ssa.Shape{Form: ssa.FormSuspend}, Args: []ssa.Value{param}, State: at, Results: []ssa.Value{resumed}})
			b.Add(entry, ssa.Operation{Op: ssa.OpIntAdd, Args: []ssa.Value{read, resumed}, Results: []ssa.Value{sum}})
			b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{sum}})

			m := &machine{held: tt.held}
			assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 1, instr.MustNew(instr.SUSPEND, 0)), Module: transform.Module{Tags: []*types.Tag{yield}}, Address: 1}, m)
			require.NoError(t, err, tt.name)
			require.Len(t, m.suspends, 1, tt.name)
			require.Empty(t, assembly.Entries, tt.name)
		}
	})

	t.Run("rejects a suspension native code cannot hand over", func(t *testing.T) {
		wide := &types.Tag{Name: "wide", Type: &types.FunctionType{Params: []types.Type{types.TypeI64()}}}
		narrow := &types.Tag{Name: "narrow", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		tests := []struct {
			name    string
			tag     *types.Tag
			address int
		}{
			{name: "an i64 tag", tag: wide, address: 1},
			{name: "a frame of another function", tag: narrow, address: 2},
		}
		for _, tt := range tests {
			b := ssa.New("f")
			entry := b.Block()
			param := constant(b, entry, types.BoxI32(2))
			at := state(b, entry, 0, ssa.Operand{Value: param})
			b.Add(entry, ssa.Operation{Op: ssa.OpCall, Shape: ssa.Shape{Form: ssa.FormSuspend}, Args: []ssa.Value{param}, State: at})
			b.Term(entry, ssa.Terminator{Term: ssa.TermReturn})

			_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0, instr.MustNew(instr.SUSPEND, 0)), Module: transform.Module{Tags: []*types.Tag{tt.tag}}, Address: tt.address}, new(machine))
			require.ErrorIs(t, err, compile.ErrUnsupported, tt.name)
		}
	})

	t.Run("rejects a direct call of a function that captures", func(t *testing.T) {
		target := &types.Function{Typ: &types.FunctionType{Returns: []types.Type{types.TypeI32()}}, Captures: []types.Type{types.TypeI32()}}
		b := ssa.New("f")
		entry := b.Block()
		callee := constant(b, entry, types.BoxRef(2))
		at := state(b, entry, 0, ssa.Operand{Value: callee})
		got := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpCall, Args: []ssa.Value{callee}, State: at, Results: []ssa.Value{got}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})

		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0, instr.MustNew(instr.CALL)), Module: transform.Module{Objects: transform.Objects{2: {Function: target}}}}, new(machine))
		require.ErrorIs(t, err, compile.ErrUnsupported)
	})

	t.Run("hands the machine a function's upvals only when it reads them", func(t *testing.T) {
		upvals := func(t *testing.T, space ssa.Space) bool {
			b := ssa.New("f")
			entry := b.Block()
			v := b.Value(ssa.TypeI32)
			b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Space: space}, Results: []ssa.Value{v}})
			b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{v}})

			m := new(machine)
			fn := function(1, 0)
			fn.Captures = []types.Type{types.TypeI32()}
			_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: fn}, m)
			require.NoError(t, err)
			return m.upvals
		}

		require.True(t, upvals(t, ssa.SpaceUpval))
		require.False(t, upvals(t, ssa.SpaceLocal))
	})

	t.Run("lends a borrowed argument its state does not own and keeps one it owns", func(t *testing.T) {
		// target never writes param 1 (any), so transform.Borrows marks it
		// borrowed; param 0 (i32) is never borrowable regardless.
		target := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeAny()}, Returns: []types.Type{types.TypeI32()}}}
		borrowed := func(t *testing.T, argOwned bool) (lent, kept []int) {
			b := ssa.New("f")
			entry := b.Block()
			n := constant(b, entry, types.BoxI32(3))
			self := constant(b, entry, types.BoxRef(2))
			callee := constant(b, entry, types.BoxRef(2))
			at := state(b, entry, 0, ssa.Operand{Value: n}, ssa.Operand{Value: self, Owned: argOwned}, ssa.Operand{Value: callee})
			got := b.Value(ssa.TypeI32)
			b.Add(entry, ssa.Operation{Op: ssa.OpCall, Args: []ssa.Value{n, self, callee}, State: at, Results: []ssa.Value{got}})
			b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})

			m := new(machine)
			caller := function(0, 0, instr.MustNew(instr.CALL))
			assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: caller, Module: transform.Module{Objects: transform.Objects{2: {Function: target}}}}, m)
			require.NoError(t, err)
			exits := assembly.Exits
			return exits[0].Lent, exits[0].Kept
		}

		lent, kept := borrowed(t, false)
		require.Equal(t, []int{1}, lent)
		require.Empty(t, kept)
		lent, kept = borrowed(t, true)
		require.Empty(t, lent)
		require.Equal(t, []int{1}, kept)
	})

	t.Run("register-passes an i64 argument", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		arg := constant(b, entry, types.BoxI64(7))
		callee := constant(b, entry, types.BoxRef(2))
		at := state(b, entry, 0, ssa.Operand{Value: arg}, ssa.Operand{Value: callee})
		got := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpCall, Args: []ssa.Value{arg, callee}, State: at, Results: []ssa.Value{got}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})

		m := new(machine)
		caller := function(0, 0, instr.MustNew(instr.CALL))
		target := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeI64()}, Returns: []types.Type{types.TypeI32()}}}
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: caller, Module: transform.Module{Objects: transform.Objects{2: {Function: target}}}}, m)
		require.NoError(t, err)
		require.Equal(t, []types.Kind{types.KindI64}, m.sites[0].Arguments)
	})

	t.Run("releases a callee its state owns once the call returns", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		arg := constant(b, entry, types.BoxI32(7))
		callee := constant(b, entry, types.BoxRef(2))
		b.Add(entry, ssa.Operation{Op: ssa.OpRefRetain, Args: []ssa.Value{callee}})
		at := state(b, entry, 0, ssa.Operand{Value: arg}, ssa.Operand{Value: callee, Owned: true})
		got := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpCall, Args: []ssa.Value{arg, callee}, State: at, Results: []ssa.Value{got}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})

		m := new(machine)
		caller := function(1, 1, instr.MustNew(instr.CALL))
		assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: caller, Module: transform.Module{Objects: transform.Objects{2: {Function: function(1, 2)}}}}, m)
		require.NoError(t, err)
		exits := assembly.Exits
		require.Equal(t, []string{"prologue", "ref.retain", "call", "return", "exit 0 4", "results", "jump", "const", "const", "exit 1 2", "jump", "epilogue", "enter"}, m.calls)
		require.True(t, m.sites[0].Owned)
		require.True(t, exits[0].Owned)
	})

	t.Run("branches to its own entry directly on a self call", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		arg := constant(b, entry, types.BoxI32(7))
		callee := constant(b, entry, types.BoxRef(9))
		at := state(b, entry, 0, ssa.Operand{Value: arg}, ssa.Operand{Value: callee})
		got := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpCall, Args: []ssa.Value{arg, callee}, State: at, Results: []ssa.Value{got}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})

		m := new(machine)
		caller := function(1, 1, instr.MustNew(instr.CALL))
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: caller, Module: transform.Module{Objects: transform.Objects{9: {Function: caller}}}, Address: 9}, m)
		require.NoError(t, err)
		site := m.sites[0]
		require.Equal(t, 9, site.Callee)
		require.True(t, site.Self)
	})

	t.Run("dispatches an OSR unit's call to its own address through the natives table", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		arg := constant(b, entry, types.BoxI32(7))
		callee := constant(b, entry, types.BoxRef(9))
		at := state(b, entry, 0, ssa.Operand{Value: arg}, ssa.Operand{Value: callee})
		got := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpCall, Args: []ssa.Value{arg, callee}, State: at, Results: []ssa.Value{got}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})

		m := new(machine)
		caller := function(1, 1, instr.MustNew(instr.CALL))
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: caller, Module: transform.Module{Objects: transform.Objects{9: {Function: caller}}}, Address: 9, OSR: true}, m)
		require.NoError(t, err)
		site := m.sites[0]
		require.Equal(t, 9, site.Callee)
		require.False(t, site.Self)
	})
	t.Run("hands the machine one register of each register-passed parameter's class", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn})

		m := new(machine)
		fn := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeI8(), types.TypeF64()}}}
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: fn}, m)
		require.NoError(t, err)
		require.Len(t, m.args, 2)
		require.NotEqual(t, m.args[0].ID(), m.args[1].ID())
		require.Equal(t, [2]any{asm.RegTypeInt, asm.Width32}, [2]any{m.args[0].Type(), m.args[0].Width()})
		require.Equal(t, [2]any{asm.RegTypeFloat, asm.Width64}, [2]any{m.args[1].Type(), m.args[1].Width()})
	})

	t.Run("hands the machine the kinds of its slots", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn})

		m := new(machine)
		fn := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeI64()}}, Locals: []types.Type{types.TypeString()}}
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: fn}, m)
		require.NoError(t, err)
		require.Equal(t, []types.Kind{types.KindI64, types.KindRef}, m.kinds)
	})

	t.Run("weighs a loop header's budget by its innermost body's operations", func(t *testing.T) {
		// outer holds 40 stores and loops through inner, which holds 70:
		// outer spends ⌈40/16⌉ units, inner ⌈70/16⌉, and neither counts its
		// constant or state, nor outer inner's stores.
		b := ssa.New("f")
		outer, inner, exit := b.Block(), b.Block(), b.Block()
		body := func(block, ops, ip int) ssa.Value {
			value := constant(b, block, types.BoxI32(1))
			at := state(b, block, ip, ssa.Operand{Value: value})
			b.Add(block, ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Space: ssa.SpaceLocal}, Args: []ssa.Value{value}, State: at})
			for range ops - 1 {
				b.Add(block, ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Space: ssa.SpaceLocal}, Args: []ssa.Value{value}, State: at})
			}
			return value
		}
		cond := body(outer, 40, 9)
		b.Term(outer, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{cond}, Edges: []ssa.Edge{{Block: inner}, {Block: exit}}})
		cond = body(inner, 70, 12)
		b.Term(inner, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{cond}, Edges: []ssa.Edge{{Block: inner}, {Block: outer}}})
		b.Term(exit, ssa.Terminator{Term: ssa.TermReturn})

		m := new(machine)
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 1)}, m)
		require.NoError(t, err)
		var budgets []string
		for _, call := range m.calls {
			if strings.HasPrefix(call, "budget") {
				budgets = append(budgets, call)
			}
		}
		require.Equal(t, []string{"budget 3", "budget 5"}, budgets)
	})

	t.Run("counts the budget in a loop header before its first stateful operation", func(t *testing.T) {
		b := ssa.New("f")
		header, exit := b.Block(), b.Block()
		value := constant(b, header, types.BoxI32(1))
		at := state(b, header, 9, ssa.Operand{Value: value})
		b.Add(header, ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Space: ssa.SpaceLocal}, Args: []ssa.Value{value}, State: at})
		b.Term(header, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{value}, Edges: []ssa.Edge{{Block: header}, {Block: exit}}})
		b.Term(exit, ssa.Terminator{Term: ssa.TermReturn})

		m := new(machine)
		assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 1)}, m)
		require.NoError(t, err)
		exits := assembly.Exits
		require.Equal(t, []string{"prologue", "const", "budget 1", "store", "brif", "return", "exit 0 2", "jump", "epilogue", "enter"}, m.calls)
		require.Equal(t, jit.ExitSafepoint, exits[0].Kind)
		require.Equal(t, 9, exits[0].Frame.IP)
	})

	t.Run("keeps a loop's constant in one register even when the function calls", func(t *testing.T) {
		b := ssa.New("f")
		header, exit := b.Block(), b.Block()
		value := constant(b, header, types.BoxI32(1))
		at := state(b, header, 9, ssa.Operand{Value: value})
		b.Add(header, ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Space: ssa.SpaceLocal}, Args: []ssa.Value{value}, State: at})
		b.Term(header, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{value}, Edges: []ssa.Edge{{Block: header}, {Block: exit}}})
		arg := constant(b, exit, types.BoxI32(7))
		callee := constant(b, exit, types.BoxRef(2))
		call := state(b, exit, 0, ssa.Operand{Value: arg}, ssa.Operand{Value: callee})
		got := b.Value(ssa.TypeI32)
		b.Add(exit, ssa.Operation{Op: ssa.OpCall, Args: []ssa.Value{arg, callee}, State: call, Results: []ssa.Value{got}})
		b.Term(exit, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})

		m := new(machine)
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 1, instr.MustNew(instr.CALL)), Module: transform.Module{Objects: transform.Objects{2: {Function: function(1, 2)}}}}, m)
		require.NoError(t, err)
		// value is lowered once at its definition, not at the store and the
		// branch; arg, outside the loop, is loaded at the call only.
		require.Equal(t, []string{"prologue", "const", "budget 1", "store", "brif", "call"}, m.calls[:6])
	})

	t.Run("deopts at an exit terminator as a refuted speculation, not a trap", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		at := state(b, entry, 4)
		b.Term(entry, ssa.Terminator{Term: ssa.TermExit, State: at})

		m := new(machine)
		assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0)}, m)
		require.NoError(t, err)
		exits := assembly.Exits
		require.Equal(t, []string{"prologue", "exit 0 0", "epilogue", "enter"}, m.calls)
		require.Equal(t, jit.ExitDeopt, exits[0].Kind)
		require.Equal(t, jit.ClassDeopt, exits[0].Class)
	})

	t.Run("falls back at an exit terminator marked as no speculation", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		at := state(b, entry, 4)
		b.Term(entry, ssa.Terminator{Term: ssa.TermExit, State: at, Fallback: true})

		assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0)}, new(machine))
		require.NoError(t, err)
		require.Equal(t, jit.ExitDeopt, assembly.Exits[0].Kind)
		require.Equal(t, jit.ClassFallback, assembly.Exits[0].Class)
	})

	t.Run("rejects a guard.kind of an already-raw i64", func(t *testing.T) {
		// Promote aliases away every guard.kind whose arg is already a raw
		// i64 (its own reaching value), so a genuine one always arrives
		// with a fresh, unguarded slot word as its arg. A second guard on
		// an already-guarded value is exactly the case promote must never
		// produce: refusing it here, instead of silently moving the value
		// through, catches that bug at compile time rather than
		// reinterpreting a raw int's bits as a boxed tag downstream.
		b := ssa.New("f")
		entry := b.Block()
		word := b.Value(ssa.TypeI64)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Space: ssa.SpaceLocal}, Results: []ssa.Value{word}})
		at := state(b, entry, 0)
		value := b.Value(ssa.TypeI64)
		b.Add(entry, ssa.Operation{Op: ssa.OpGuardKind, Args: []ssa.Value{word}, State: at, Results: []ssa.Value{value}})
		again := b.Value(ssa.TypeI64)
		b.Add(entry, ssa.Operation{Op: ssa.OpGuardKind, Args: []ssa.Value{value}, State: at, Results: []ssa.Value{again}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{again}})

		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(1, 0)}, new(machine))
		require.ErrorIs(t, err, compile.ErrUnsupported)
	})

	t.Run("moves a guard.kind of a register-passed i64 parameter instead of unboxing it", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		word := b.Value(ssa.TypeI64)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Space: ssa.SpaceLocal, Index: 0}, Results: []ssa.Value{word}})
		at := state(b, entry, 0)
		value := b.Value(ssa.TypeI64)
		b.Add(entry, ssa.Operation{Op: ssa.OpGuardKind, Args: []ssa.Value{word}, State: at, Results: []ssa.Value{value}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{value}})

		m := new(machine)
		caller := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeI64()}, Returns: []types.Type{types.TypeI64()}}}
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: caller}, m)
		require.NoError(t, err)
		require.Equal(t, []string{"prologue", "move", "move", "return", "epilogue", "enter"}, m.calls)
	})

	t.Run("rejects an unguarded i64 slot word", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		word := b.Value(ssa.TypeI64)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Space: ssa.SpaceLocal}, Results: []ssa.Value{word}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{word}})

		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(1, 0)}, new(machine))
		require.ErrorIs(t, err, compile.ErrUnsupported)
	})

	t.Run("rejects a call of a function it cannot resolve", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		callee := constant(b, entry, types.BoxRef(2))
		at := state(b, entry, 0, ssa.Operand{Value: callee})
		b.Add(entry, ssa.Operation{Op: ssa.OpCall, Args: []ssa.Value{callee}, State: at})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn})

		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0, instr.MustNew(instr.CALL))}, new(machine))
		require.ErrorIs(t, err, compile.ErrUnsupported)
	})

	t.Run("calls an unknown callee of one signature through its bridge alone, owning the callee", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		arg := constant(b, entry, types.BoxI32(7))
		callee := b.Value(ssa.TypeRef)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Space: ssa.SpaceLocal, Index: 1}, Results: []ssa.Value{callee}})
		at := state(b, entry, 0, ssa.Operand{Value: arg, Owned: false}, ssa.Operand{Value: callee, Owned: true})
		got := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpCall, Shape: ssa.Shape{Form: ssa.FormSignature, Type: 1}, Args: []ssa.Value{arg, callee}, State: at, Results: []ssa.Value{got}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})

		m := new(machine)
		caller := &types.Function{
			Typ:  &types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeAny()}, Returns: []types.Type{types.TypeI32()}},
			Code: instr.Marshal([]instr.Instruction{instr.MustNew(instr.CALL)}),
		}
		assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: caller}, m)
		require.NoError(t, err)
		exits := assembly.Exits
		require.Len(t, m.sites, 1)
		site := m.sites[0]
		site.Stub, site.Join = 0, 0
		require.Equal(t, compile.Call{
			Target: callee, Args: []ssa.Value{arg}, Results: []ssa.Value{got},
			Base: 2, Size: 1, Exit: 0, Owned: true, Generic: true,
			Live: site.Live,
		}, site)
		require.Equal(t, []jit.Exit{{
			Kind:    jit.ExitCall,
			Args:    1,
			Returns: []types.Kind{types.KindI32},
			Owned:   true,
			Target:  &jit.Value{Kind: types.KindRef, Loc: asm.Loc{Reg: arm64.X0}},
			Frame:   jit.Frame{Address: 1, IP: 1, Returns: 1},
		}}, exits)
	})

	t.Run("register-passes a call returning an i64", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		callee := constant(b, entry, types.BoxRef(2))
		at := state(b, entry, 0, ssa.Operand{Value: callee})
		got := b.Value(ssa.TypeI64)
		b.Add(entry, ssa.Operation{Op: ssa.OpCall, Args: []ssa.Value{callee}, State: at, Results: []ssa.Value{got}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn})

		target := &types.Function{Typ: &types.FunctionType{Returns: []types.Type{types.TypeI64()}}}
		m := new(machine)
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0, instr.MustNew(instr.CALL)), Module: transform.Module{Objects: transform.Objects{2: {Function: target}}}}, m)
		require.NoError(t, err)
		require.Len(t, m.sites, 1)
		require.Equal(t, []types.Kind{types.KindI64}, m.sites[0].Registers)
	})

	t.Run("rejects a call returning an i64 the callee cannot register-pass", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		callee := constant(b, entry, types.BoxRef(2))
		at := state(b, entry, 0, ssa.Operand{Value: callee})
		got := [3]ssa.Value{b.Value(ssa.TypeI64), b.Value(ssa.TypeI32), b.Value(ssa.TypeI32)}
		b.Add(entry, ssa.Operation{Op: ssa.OpCall, Args: []ssa.Value{callee}, State: at, Results: got[:]})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn})

		target := &types.Function{Typ: &types.FunctionType{Returns: []types.Type{types.TypeI64(), types.TypeI32(), types.TypeI32()}}}
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0, instr.MustNew(instr.CALL)), Module: transform.Module{Objects: transform.Objects{2: {Function: target}}}}, new(machine))
		require.ErrorIs(t, err, compile.ErrUnsupported)
	})

	t.Run("rejects a return over an owned operand", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		ref := constant(b, entry, types.BoxRef(2))
		value := constant(b, entry, types.BoxI32(1))
		at := state(b, entry, 0, ssa.Operand{Value: ref, Owned: true}, ssa.Operand{Value: value})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{value}, State: at})

		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0)}, new(machine))
		require.ErrorIs(t, err, compile.ErrUnsupported)
	})

	t.Run("checks only the returning frame", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		ref := constant(b, entry, types.BoxRef(2))
		value := constant(b, entry, types.BoxI32(1))
		at := b.Value(ssa.TypeState)
		b.Add(entry, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{
			{Address: 2, Stack: []ssa.Operand{{Value: ref, Owned: true}}},
			{Address: 1, Stack: []ssa.Operand{{Value: value}}},
		}, Results: []ssa.Value{at}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{value}, State: at})

		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0)}, new(machine))
		require.NoError(t, err)
	})

	t.Run("routes a shape guard to Machine.Lower", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		ref := constant(b, entry, types.BoxRef(1))
		at := state(b, entry, 0)
		guarded := b.Value(ssa.TypeRef)
		b.Add(entry, ssa.Operation{Op: ssa.OpGuardShape, Args: []ssa.Value{ref}, State: at, Results: []ssa.Value{guarded}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn})

		m := new(machine)
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0)}, m)
		require.NoError(t, err)
		require.Contains(t, m.calls, ssa.OpGuardShape.String())
	})

	t.Run("routes a map shape guard to Machine.Lower and deopts a failed one at the operation's state", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		ref := constant(b, entry, types.BoxRef(1))
		at := state(b, entry, 4, ssa.Operand{Value: ref})
		guarded := b.Value(ssa.TypeRef)
		shape := ssa.Shape{Form: ssa.FormMap, Key: types.KindI32, Elem: types.KindRef}
		b.Add(entry, ssa.Operation{Op: ssa.OpGuardShape, Shape: shape, Args: []ssa.Value{ref}, State: at, Results: []ssa.Value{guarded}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn})

		m := new(machine)
		assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0)}, m)
		require.NoError(t, err)
		require.Equal(t, []ssa.Shape{shape}, m.shapes)
		require.Len(t, assembly.Exits, 1)
		require.Equal(t, jit.ExitDeopt, assembly.Exits[0].Kind)
		require.Equal(t, jit.ClassDeopt, assembly.Exits[0].Class, "a refuted speculation, not the operation's own trap")
		require.Equal(t, 4, assembly.Exits[0].Frame.IP)
	})

	t.Run("places a map.set slow path as a resumable bridge that adopts the stored value", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		m1 := constant(b, entry, types.BoxRef(1))
		key := constant(b, entry, types.BoxI32(2))
		val := constant(b, entry, types.BoxRef(3))
		at := state(b, entry, 0, ssa.Operand{Value: m1}, ssa.Operand{Value: key}, ssa.Operand{Value: val, Owned: true})
		b.Add(entry, ssa.Operation{Op: ssa.OpMapSet, Args: []ssa.Value{m1, key, val}, State: at})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn})

		m := &machine{native: true}
		assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0, instr.MustNew(instr.MAP_SET))}, m)
		require.NoError(t, err)
		require.Equal(t, []string{"prologue", "const", "const", "const", "map.set", "return", "exit 0 1", "jump", "epilogue", "enter"}, m.calls)
		require.Equal(t, []jit.Exit{{
			Kind:    jit.ExitBridge,
			Code:    instr.MAP_SET,
			Pops:    3,
			Adopts:  1,
			Frame:   assembly.Exits[0].Frame,
			Results: nil,
		}}, assembly.Exits)
		require.Len(t, assembly.Exits[0].Frame.Stack, 3)
		require.True(t, assembly.Exits[0].Frame.Stack[2].Owned)
	})

	t.Run("bridges map.new_default with the capacity it pops and the map it yields", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		capacity := constant(b, entry, types.BoxI32(16))
		at := state(b, entry, 0, ssa.Operand{Value: capacity})
		got := b.Value(ssa.TypeRef)
		b.Add(entry, ssa.Operation{Op: ssa.OpExec, Code: instr.MAP_NEW_DEFAULT, Args: []ssa.Value{capacity}, State: at, Results: []ssa.Value{got}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}})

		assembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0, instr.MustNew(instr.MAP_NEW_DEFAULT, 0))}, new(machine))
		require.NoError(t, err)
		require.Len(t, assembly.Exits, 1)
		require.Equal(t, jit.ExitBridge, assembly.Exits[0].Kind)
		require.Equal(t, instr.MAP_NEW_DEFAULT, assembly.Exits[0].Code)
		require.Equal(t, 1, assembly.Exits[0].Pops)
		require.Zero(t, assembly.Exits[0].Adopts)
		require.Equal(t, []types.Kind{types.KindRef}, assembly.Exits[0].Results)
	})

	t.Run("routes a value guard to Machine.Lower", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		v := constant(b, entry, types.BoxRef(1))
		c := constant(b, entry, types.BoxRef(1))
		at := state(b, entry, 0)
		guarded := b.Value(ssa.TypeRef)
		b.Add(entry, ssa.Operation{Op: ssa.OpGuardValue, Args: []ssa.Value{v, c}, State: at, Results: []ssa.Value{guarded}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn})

		m := new(machine)
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0)}, m)
		require.NoError(t, err)
		require.Contains(t, m.calls, ssa.OpGuardValue.String())
	})

	t.Run("rejects an unsupported terminator", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		at := state(b, entry, 0)
		b.Term(entry, ssa.Terminator{Term: ssa.TermUnreachable + 1, State: at})

		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0)}, new(machine))
		require.ErrorIs(t, err, compile.ErrUnsupported)
	})

	t.Run("rejects entry block parameters", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		b.Param(entry, ssa.TypeI32)
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn})

		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(1, 0)}, new(machine))
		require.ErrorIs(t, err, compile.ErrUnsupported)
	})

	t.Run("accepts block 0 parameters on an OSR unit", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		p := b.Param(entry, ssa.TypeI32)
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{p}})

		m := new(machine)
		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 1), OSR: true}, m)
		require.NoError(t, err)
		require.Equal(t, []string{"prologue", "load", "return", "epilogue", "enter"}, m.calls)
	})

	t.Run("rejects an OSR unit whose block 0 parameter is an i64 operand", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		p := b.Param(entry, ssa.TypeI64)
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{p}})

		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 1), OSR: true}, new(machine))
		require.ErrorIs(t, err, compile.ErrUnsupported)
	})

	t.Run("binds the deopt stubs of a last block that traps", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		dividend, divisor := constant(b, entry, types.BoxI32(8)), constant(b, entry, types.BoxI32(2))
		at := state(b, entry, 1)
		b.Add(entry, ssa.Operation{Op: ssa.OpIntSDiv, Args: []ssa.Value{dividend, divisor}, State: at, Results: []ssa.Value{b.Value(ssa.TypeI32)}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermUnreachable, State: at})

		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0)}, new(machine))
		require.NoError(t, err)
	})

	t.Run("rejects an ip-0 OSR unit whose loop-free prefix bridges", func(t *testing.T) {
		b := ssa.New("f")
		entry, header, exit := b.Block(), b.Block(), b.Block()
		m1 := constant(b, entry, types.BoxRef(1))
		mkey := constant(b, entry, types.BoxI32(2))
		at := state(b, entry, 7, ssa.Operand{Value: m1, Owned: true}, ssa.Operand{Value: mkey})
		got := b.Value(ssa.TypeRef)
		b.Add(entry, ssa.Operation{Op: ssa.OpMapGet, Args: []ssa.Value{m1, mkey}, State: at, Results: []ssa.Value{got}})
		b.Term(entry, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: header}}})

		value := constant(b, header, types.BoxI32(1))
		hs := state(b, header, 9, ssa.Operand{Value: value})
		b.Add(header, ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Space: ssa.SpaceLocal}, Args: []ssa.Value{value}, State: hs})
		b.Term(header, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{value}, Edges: []ssa.Edge{{Block: header}, {Block: exit}}})
		b.Term(exit, ssa.Terminator{Term: ssa.TermReturn})

		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 1), OSR: true}, new(machine))
		require.ErrorIs(t, err, compile.ErrUnsupported)
	})

	t.Run("accepts an ip-0 OSR unit whose loop-free prefix has no bridge", func(t *testing.T) {
		b := ssa.New("f")
		entry, header, exit := b.Block(), b.Block(), b.Block()
		b.Term(entry, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: header}}})

		value := constant(b, header, types.BoxI32(1))
		hs := state(b, header, 9, ssa.Operand{Value: value})
		b.Add(header, ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Space: ssa.SpaceLocal}, Args: []ssa.Value{value}, State: hs})
		b.Term(header, ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{value}, Edges: []ssa.Edge{{Block: header}, {Block: exit}}})
		b.Term(exit, ssa.Terminator{Term: ssa.TermReturn})

		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 1), OSR: true}, new(machine))
		require.NoError(t, err)
	})

	t.Run("rejects a loop header without state", func(t *testing.T) {
		b := ssa.New("f")
		header := b.Block()
		constant(b, header, types.BoxI32(1))
		b.Term(header, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: header}}})

		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0)}, new(machine))
		require.ErrorIs(t, err, compile.ErrUnsupported)
	})

	t.Run("rejects an edge whose arguments do not match the parameters", func(t *testing.T) {
		b := ssa.New("f")
		entry, target := b.Block(), b.Block()
		b.Param(target, ssa.TypeI32)
		b.Term(entry, ssa.Terminator{Term: ssa.TermJump, Edges: []ssa.Edge{{Block: target}}})
		b.Term(target, ssa.Terminator{Term: ssa.TermReturn})

		_, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: function(0, 0)}, new(machine))
		require.ErrorIs(t, err, compile.ErrUnsupported)
	})
}
