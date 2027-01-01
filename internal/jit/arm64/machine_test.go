package arm64_test

import (
	"math"
	"reflect"
	"runtime"
	"slices"
	"testing"
	"unsafe"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/arm64"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/internal/testenv"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/types"
)

// regs names value v with the register its type is represented in; every
// exit it is asked for is exit, and every release resumes at resume.
type regs map[ssa.Value]ssa.Type

// fused is regs whose every value is the condition of the branch right
// after its operation.
type fused struct{ regs }

// known is regs where an OpConst defines each value of words and objects.
type known struct {
	compile.Driver
	words   map[ssa.Value]uint64
	objects map[ssa.Value]transform.Object
}

// serving is a Driver that notes that the interpreter serves the operation.
type serving struct {
	compile.Driver
	served bool
}

// marks are the labels a test's call names, made after Prologue.
type marks struct{ stub, back, pad, entry, overflow, fallback asm.Label }

// caller is regs whose call, resume, and suspension are the given ones, and
// that keeps what a unit defers.
type caller struct {
	regs
	call    compile.Call
	resume  compile.Resume
	suspend compile.Suspend
	later   *[]func()
}

// declared is a Driver whose module declares typ at every index.
type declared struct {
	compile.Driver
	typ types.Type
}

const (
	exit   = asm.Label(99)
	resume = asm.Label(98)
)

// continuation is the layout of a continuation the tests give a function.
var continuation = jit.ContinuationLayout{
	Itab: 0xC0DE0, Fn: 0x30, Held: 0x38, Cursor: 0x20, State: 0x70, Family: 0x28, Iterator: 0x18, Container: 0x08, Pos: 0x10,
	Mark: 0x40, Frames: 0x48, Stack: 0x60, Prompts: 0x78,
	Frame:  jit.FrameLayout{Size: 0x50, Ref: 0x30, Release: 0x38, Mark: 0x3C, IP: 0x40, BP: 0x48},
	Prompt: jit.PromptLayout{Size: 0x20, FP: 0x00, SP: 0x08, Cont: 0x10, Clause: 0x18, Site: 0x38},
	Fresh:  0, Suspended: 1, Running: 2, Consumed: 3, Map: 4, Array: 5,
}

func (r regs) Slot(s ssa.Slot) ssa.Type {
	if s.Space == ssa.SpaceGlobal || s.Space == ssa.SpaceUpval {
		return ssa.TypeRef
	}
	return 0
}

func (r regs) Fuse(ssa.Value) bool { return false }

func (r regs) Word(ssa.Value) (uint64, bool) { return 0, false }

func (r regs) Object(ssa.Value) (transform.Object, bool) { return transform.Object{}, false }

func (r regs) Declared(int) types.Type { return nil }

func (r regs) Deopt(jit.Class) asm.Label { return exit }

func (r regs) Safepoint() (asm.Label, asm.Label) { return exit, resume }

func (r regs) Call(ssa.Operation) (compile.Call, bool)       { panic("unused") }
func (r regs) Resume(ssa.Operation) (compile.Resume, bool)   { panic("unused") }
func (r regs) Suspend(ssa.Operation) (compile.Suspend, bool) { panic("unused") }
func (r regs) Later(func())                                  { panic("unused") }
func (r regs) Serve()                                        { panic("unused") }

func (r regs) Bridge() (asm.Label, asm.Label) { return exit, resume }

func (r regs) Release(asm.VReg) (asm.Label, asm.Label) { return exit, resume }

func (r regs) Box(asm.VReg, ...int) (asm.Label, asm.Label) { return exit, resume }

func (r regs) Prepare(asm.VReg) (asm.Label, asm.Label) { return exit, resume }

func (s *serving) Serve() { s.served = true }

func (fused) Fuse(ssa.Value) bool { return true }

func (k known) Word(v ssa.Value) (uint64, bool) {
	word, ok := k.words[v]
	return word, ok
}

func (k known) Object(v ssa.Value) (transform.Object, bool) {
	o, ok := k.objects[v]
	return o, ok
}

func (r regs) Reg(v ssa.Value) asm.VReg {
	switch r[v] {
	case ssa.TypeI64, ssa.TypeRef:
		return asm.NewVReg(int32(v), asm.RegTypeInt, asm.Width64)
	case ssa.TypeF32:
		return asm.NewVReg(int32(v), asm.RegTypeFloat, asm.Width32)
	case ssa.TypeF64:
		return asm.NewVReg(int32(v), asm.RegTypeFloat, asm.Width64)
	default:
		return asm.NewVReg(int32(v), asm.RegTypeInt, asm.Width32)
	}
}

func (r regs) Type(v ssa.Value) ssa.Type { return r[v] }

func (c caller) Call(ssa.Operation) (compile.Call, bool) { return c.call, true }

func (c caller) Resume(ssa.Operation) (compile.Resume, bool) { return c.resume, true }

func (c caller) Suspend(ssa.Operation) (compile.Suspend, bool) { return c.suspend, true }

func (c caller) Later(emit func()) { *c.later = append(*c.later, emit) }

func (d declared) Declared(int) types.Type { return d.typ }

// rows is one row sequence of single instructions and lists.
func rows(parts ...any) []asm.Instruction {
	var out []asm.Instruction
	for _, p := range parts {
		switch p := p.(type) {
		case asm.Instruction:
			out = append(out, p)
		case []asm.Instruction:
			out = append(out, p...)
		}
	}
	return out
}

// lowers reports whether m emits op to a itself, with the values of s.
func lowers(m *arm64.Machine, a *asm.Assembler, op ssa.Operation, s compile.Driver) bool {
	site := &serving{Driver: s}
	m.Assembler, m.Driver = a, site
	m.Lower(op)
	return !site.served
}

// relabel numbers the labels of rows in the order they appear, since the number
// of a label is no part of the code; exit and resume keep theirs.
func relabel(rows []asm.Instruction) []asm.Instruction {
	numbers, out := map[asm.Label]asm.Label{exit: exit, resume: resume}, slices.Clone(rows)
	for i, row := range out {
		if l, ok := row.Src2.(asm.Label); ok {
			if _, ok := numbers[l]; !ok {
				numbers[l] = asm.Label(len(numbers))
			}
			out[i].Src2 = numbers[l]
		}
	}
	return out
}

// fibonacciOf is fibonacci's own result for n, computed in Go.
func fibonacciOf(n int32) int32 {
	if n < 2 {
		return n
	}
	return fibonacciOf(n-1) + fibonacciOf(n-2)
}

// frame is a function without code whose slots are params then locals.
func frame(params, locals []types.Type) *types.Function {
	return &types.Function{Typ: &types.FunctionType{Params: params}, Locals: locals}
}

func state(b *ssa.Builder, block int, stack ...ssa.Operand) ssa.Value {
	v := b.Value(ssa.TypeState)
	b.Add(block, ssa.Operation{Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1, Returns: 1, Stack: stack}}, Results: []ssa.Value{v}})
	return v
}

// canonical is the rows that replace a positive NaN in reg with
// types.BoxedNaN.
func canonical(reg asm.Reg) []asm.Instruction {
	return slices.Concat(
		target.LDI(target.X17, uint64(types.BoxedNaN)-1),
		[]asm.Instruction{target.CMP(reg, target.X17), target.CSINC(reg, reg, target.X17, target.CondLE)},
	)
}

// index is the first position of want as a run in rows, or -1.

// vr is the n-th machine-local virtual register the Machine allocates for
// its own scratch (m.vreg): the first call after Prologue is -2, decreasing
// by one per further call.
func vr(n int) asm.VReg { return asm.NewVReg(int32(-1-n), asm.RegTypeInt, asm.Width64) }

// retainRows is the row sequence m.retain emits for ref: the shared
// reference-count increment TestMachine_Lower's "retain counts any
// reference up" case already specifies independently. retain's own skip
// label is self-allocated (not Driver-provided), so it is the next label
// after Prologue's two (end, entry) in every test here, matching
// TestMachine_Lower's hardcoded 2 for the same reason.
func retainRows(ref asm.VReg) []asm.Instruction {
	rows := []asm.Instruction{target.LSRI(target.X16, ref, 49)}
	rows = append(rows, target.LDI(target.X17, types.Mark(types.KindRef)>>49)...)
	rows = append(rows,
		target.CMP(target.X16, target.X17), target.BCondLabel(target.CondNE, asm.Label(2)),
		target.SBFX(target.X17, ref, 0, 32), target.CBZLabel(target.X17, asm.Label(2)),
		target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetRC)),
		target.LSLI(target.X17, target.X17, 3),
		target.ADD(target.X16, target.X16, target.X17),
		target.LDR(target.X17, target.X16, 0),
		target.ADDI(target.X17, target.X17, 1), target.STR(target.X17, target.X16, 0),
	)
	return rows
}

// releaseRows is the row sequence m.release emits for ref, resuming at
// resume — the shared reference-count decrement TestMachine_Lower's
// "release counts a non-null reference down" case already specifies
// independently.
func releaseRows(ref asm.VReg) []asm.Instruction {
	rows := []asm.Instruction{target.LSRI(target.X16, ref, 49)}
	rows = append(rows, target.LDI(target.X17, types.Mark(types.KindRef)>>49)...)
	rows = append(rows,
		target.CMP(target.X16, target.X17), target.BCondLabel(target.CondNE, resume),
		target.SBFX(target.X17, ref, 0, 32),
		target.CBZLabel(target.X17, resume),
		target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetRC)),
		target.LSLI(target.X17, target.X17, 3),
		target.ADD(target.X16, target.X16, target.X17),
		target.LDR(target.X17, target.X16, 0),
		target.CMPI(target.X17, 1), target.BCondLabel(target.CondLE, exit),
		target.SUBI(target.X17, target.X17, 1), target.STR(target.X17, target.X16, 0),
	)
	return rows
}

func TestNew(t *testing.T) {
	testenv.MustHaveArch(t, "arm64")

	t.Run("suspends at the loop safepoint until the budget is refilled", func(t *testing.T) {
		stack := []types.Boxed{types.BoxI32(10), types.BoxI32(99), types.BoxI32(99)}
		// sum(n) = 0 + 1 + ... + n-1 over one parameter and two locals.
		fn := function(t, []types.Type{types.TypeI32()}, []types.Type{types.TypeI32(), types.TypeI32()}, func(b *instr.Builder) {
			loop, done := b.Label(), b.Label()
			b.Bind(loop)
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_GE_S).BrIf(done)
			b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
			b.Br(loop)
			b.Bind(done).Emit(instr.LOCAL_GET, 2).Emit(instr.RETURN)
		})
		code, exits := lower(t, arm64.New(), translate(t, fn), fn, nil, 0, false)
		ctx := enter(t, stack)
		ctx.Budget = 3

		safepoints := 0
		for exited := jit.Enter(code, ctx); exited; exited = jit.Resume(ctx) {
			require.Equal(t, jit.ExitSafepoint, exits[ctx.Exit()].Kind)
			safepoints++
			ctx.Budget = 3
		}
		require.Equal(t, types.BoxI32(45), types.BoxWord(types.KindI32, ctx.Results[0]))
		require.Equal(t, 3, safepoints)
	})

	t.Run("boxes and stores a wide i64 through a resumable exit", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		one := b.Value(ssa.TypeI64)
		shift := b.Value(ssa.TypeI64)
		wide := b.Value(ssa.TypeI64)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: uint64(1), Results: []ssa.Value{one}})
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: uint64(50), Results: []ssa.Value{shift}})
		at := state(b, entry, ssa.Operand{Value: one}, ssa.Operand{Value: shift})
		b.Add(entry, ssa.Operation{Op: ssa.OpIntShl, Args: []ssa.Value{one, shift}, State: at, Results: []ssa.Value{wide}})
		store := state(b, entry, ssa.Operand{Value: wide})
		b.Add(entry, ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Space: ssa.SpaceLocal}, Args: []ssa.Value{wide}, State: store})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn})

		// The local slot is TypeI64, which Return also releases before it
		// zeroes the slot: rc=1 on the box means that release is the last
		// reference, so it takes its own resumable ExitRelease.
		rc := []int{0, 0, 0, 1}
		stack := []types.Boxed{0}
		code, exits := lower(t, arm64.New(), b.Build(), frame(nil, []types.Type{types.TypeI64()}), nil, 0, false)
		ctx := enter(t, stack)
		ctx.RC = address(t, rc)

		require.True(t, jit.Enter(code, ctx))
		exit := exits[ctx.Exit()]
		require.Equal(t, jit.ExitBox, exit.Kind)
		require.Equal(t, uint64(1<<50), ctx.Results[0])
		ctx.Results[0] = uint64(types.BoxRef(3))

		require.True(t, jit.Resume(ctx))
		exit = exits[ctx.Exit()]
		require.Equal(t, jit.ExitRelease, exit.Kind)
		require.Equal(t, uint64(types.BoxRef(3)), ctx.Results[0])
		require.False(t, jit.Resume(ctx))
		require.Zero(t, stack[0])
	})

	t.Run("boxes and returns a wide i64 through a resumable exit", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		one := b.Value(ssa.TypeI64)
		shift := b.Value(ssa.TypeI64)
		wide := b.Value(ssa.TypeI64)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: uint64(1), Results: []ssa.Value{one}})
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: uint64(50), Results: []ssa.Value{shift}})
		at := state(b, entry, ssa.Operand{Value: one}, ssa.Operand{Value: shift})
		b.Add(entry, ssa.Operation{Op: ssa.OpIntShl, Args: []ssa.Value{one, shift}, State: at, Results: []ssa.Value{wide}})
		ret := state(b, entry, ssa.Operand{Value: wide})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{wide}, State: ret})

		stack := []types.Boxed{0}
		code, exits := lower(t, arm64.New(), b.Build(), frame(nil, []types.Type{types.TypeI32()}), nil, 0, false)
		ctx := enter(t, stack)

		require.True(t, jit.Enter(code, ctx))
		exit := exits[ctx.Exit()]
		require.Equal(t, jit.ExitBox, exit.Kind)
		require.Equal(t, uint64(1<<50), ctx.Results[0])
		ctx.Results[0] = uint64(types.BoxRef(3))
		require.False(t, jit.Resume(ctx))
		require.Equal(t, types.BoxRef(3), stack[0])
	})

	t.Run("releases an i64 slot's old occupant on store, as stack-code LOCAL_SET does", func(t *testing.T) {
		fn := function(t, []types.Type{types.TypeI64()}, nil, func(b *instr.Builder) {
			b.Emit(instr.I64_CONST, 5).Emit(instr.LOCAL_SET, 0)
			b.Emit(instr.I32_CONST, 1).Emit(instr.RETURN)
		})
		code, exits := lower(t, arm64.New(), translate(t, fn), fn, nil, 0, false)

		rc := []int{0, 0, 0, 1}
		stack := []types.Boxed{types.BoxRef(3)}
		ctx := enter(t, stack)
		ctx.RC = address(t, rc)

		// rc=1 on the old occupant: store's release is the last reference,
		// so it takes its own resumable exit; native code never decrements
		// past 1 itself, so this simulates the interpreter's own release.
		require.True(t, jit.Enter(code, ctx))
		exit := exits[ctx.Exit()]
		require.Equal(t, jit.ExitRelease, exit.Kind)
		require.Equal(t, uint64(types.BoxRef(3)), ctx.Results[0])
		rc[3] = 0
		require.False(t, jit.Resume(ctx))
		require.Zero(t, rc[3])
	})

	t.Run("unboxes an inline i64 slot and a heap-promoted one, deopts on a ref to a non-I64", func(t *testing.T) {
		// Three params keep this function out of the register convention
		// (compile.arguments admits at most two), so slot 0's LOCAL_GET
		// reaches guard.kind's own heap-unbox logic instead of a register
		// capture's raw move.
		fn := function(t, []types.Type{types.TypeI64(), types.TypeI32(), types.TypeI32()}, nil, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I64_CONST, 1).Emit(instr.I64_ADD).Emit(instr.RETURN)
		})
		fn.Typ.Returns = []types.Type{types.TypeI64()}
		code, exits := lower(t, arm64.New(), translate(t, fn), fn, nil, 0, false)

		// A register-convention i64 result reaches Context.Results raw.
		inline := []types.Boxed{types.BoxI64(-42)}
		ctx := enter(t, inline)
		require.False(t, jit.Enter(code, ctx))
		raw := int64(-41)
		require.Equal(t, uint64(raw), ctx.Results[0])

		// A heap-promoted i64 (a wide value, from a stack-code caller) unboxes
		// by borrow: no refcount change from the read itself. RETURN still
		// releases the slot's own occupant, so rc starts above one.
		promoted := []types.Boxed{types.BoxRef(3)}
		heap := []types.Value{nil, nil, nil, types.I64(1 << 50)}
		rc := []int{0, 0, 0, 2}
		ctx = enter(t, promoted)
		ctx.Heap = address(t, heap)
		ctx.RC = address(t, rc)
		require.False(t, jit.Enter(code, ctx))
		raw = int64(1<<50) + 1
		require.Equal(t, uint64(raw), ctx.Results[0])
		require.Equal(t, 1, rc[3])

		mismatched := []types.Boxed{types.BoxRef(3)}
		badHeap := []types.Value{nil, nil, nil, types.I32(5)}
		badCtx := enter(t, mismatched)
		badCtx.Heap = address(t, badHeap)
		require.True(t, jit.Enter(code, badCtx))
		require.Equal(t, jit.ExitDeopt, exits[badCtx.Exit()].Kind)
		require.Zero(t, exits[badCtx.Exit()].Frame.IP)
	})

	t.Run("counts references through the Context and exits on the last release", func(t *testing.T) {
		b := ssa.New("f")
		entry := b.Block()
		ref := b.Value(ssa.TypeRef)
		b.Add(entry, ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Space: ssa.SpaceLocal}, Results: []ssa.Value{ref}})
		at := state(b, entry)
		b.Add(entry, ssa.Operation{Op: ssa.OpRefRetain, Args: []ssa.Value{ref}})
		for range 3 {
			b.Add(entry, ssa.Operation{Op: ssa.OpRefRelease, Args: []ssa.Value{ref}, State: at})
		}
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn})

		rc := []int{0, 0, 2}
		stack := []types.Boxed{types.BoxRef(2)}
		code, exits := lower(t, arm64.New(), b.Build(), frame([]types.Type{types.TypeString()}, nil), nil, 0, false)
		ctx := enter(t, stack)
		ctx.RC = address(t, rc)

		require.True(t, jit.Enter(code, ctx))
		exit := exits[ctx.Exit()]
		require.Equal(t, jit.ExitRelease, exit.Kind)
		require.Equal(t, uint64(types.BoxRef(2)), ctx.Results[0])
		require.Equal(t, []int{0, 0, 1}, rc)

		rc[2] = 2
		require.False(t, jit.Resume(ctx))
		require.Equal(t, []int{0, 0, 1}, rc)
	})

	t.Run("releases and clears the references its slots hold on return", func(t *testing.T) {
		fn := function(t, []types.Type{types.TypeString()}, nil, func(b *instr.Builder) {
			b.Emit(instr.I32_CONST, 1).Emit(instr.RETURN)
		})
		code, _ := lower(t, arm64.New(), translate(t, fn), fn, nil, 0, false)

		rc := []int{0, 0, 0, 2}
		stack := []types.Boxed{types.BoxRef(3)}
		ctx := enter(t, stack)
		ctx.RC = address(t, rc)
		require.False(t, jit.Enter(code, ctx))
		require.Equal(t, []int{0, 0, 0, 1}, rc)
		require.Equal(t, types.BoxI32(1), types.BoxWord(types.KindI32, ctx.Results[0]))

		stack[0] = types.BoxRef(3)
		require.True(t, jit.Enter(code, ctx))
		require.Equal(t, uint64(types.BoxRef(3)), ctx.Results[0])
		require.False(t, jit.Resume(ctx))
		require.Equal(t, types.BoxI32(1), types.BoxWord(types.KindI32, ctx.Results[0]))
	})

	t.Run("calls its own entry directly, bypassing the natives table", func(t *testing.T) {
		fib, module := fibonacci(t)
		f, _, err := transform.Translate(module, nil, 2, fib, 0)
		require.NoError(t, err)
		code, _ := lower(t, arm64.New(), f, fib, module.Objects, 2, false)

		// natives[2] is deliberately wrong: a self call never reads it.
		natives := []uintptr{0, 0, 0xdead}
		rc := []int{0, 0, 1}
		stack := make([]types.Boxed, 64)
		stack[0] = types.BoxI32(10)
		ctx := enter(t, stack)
		ctx.Natives = address(t, natives)
		ctx.RC = address(t, rc)

		require.False(t, jit.Enter(code, ctx))
		require.Equal(t, types.BoxI32(55), types.BoxWord(types.KindI32, ctx.Results[0]))
		require.Zero(t, ctx.Level())
		require.Equal(t, []int{0, 0, 1}, rc)
	})

	t.Run("records a nested native call's return address in its own code", func(t *testing.T) {
		fib, module := fibonacci(t)
		f, _, err := transform.Translate(module, nil, 2, fib, 0)
		require.NoError(t, err)
		assembly, err := compile.Lower(pass.NewManager(), f, compile.Unit{Function: fib, Module: transform.Module{Objects: module.Objects}}, arm64.New())
		require.NoError(t, err)
		buffer, err := asm.NewBuffer(target.New(), assembly.Bytes)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, buffer.Free()) })
		code := buffer.Address()

		natives := []uintptr{0, 0, code}
		rc := []int{0, 0, 1}
		stack := make([]types.Boxed, 64)
		stack[0] = types.BoxI32(10)
		ctx := enter(t, stack)
		ctx.Natives = address(t, natives)
		ctx.RC = address(t, rc)
		ctx.SetEdge(2)

		require.True(t, jit.Enter(code+uintptr(assembly.Start), ctx))
		require.Equal(t, jit.ExitCall, assembly.Exits[ctx.Exit()].Kind)
		require.Equal(t, 2, ctx.Level())
		require.GreaterOrEqual(t, ctx.Records[1].PC, code)
		require.Less(t, ctx.Records[1].PC, code+uintptr(len(assembly.Bytes)))
	})

	t.Run("resumes a call to a function without native code with the result the interpreter places", func(t *testing.T) {
		fib, module := fibonacci(t)
		f, _, err := transform.Translate(module, nil, 2, fib, 0)
		require.NoError(t, err)
		code, exits := lower(t, arm64.New(), f, fib, module.Objects, 0, false)

		natives := []uintptr{0, 0, 0}
		rc := []int{0, 0, 1}
		stack := make([]types.Boxed, 64)
		stack[0] = types.BoxI32(10)
		ctx := enter(t, stack)
		ctx.Natives = address(t, natives)
		ctx.RC = address(t, rc)

		var args []int32
		exited := jit.Enter(code, ctx)
		for exited {
			exit := exits[ctx.Exit()]
			require.Equal(t, jit.ExitCall, exit.Kind)
			require.Equal(t, 2, exit.Callee)
			require.Equal(t, []types.Kind{types.KindI32}, exit.Results)
			require.Equal(t, instr.CALL, instr.Opcode(fib.Code[exit.Frame.IP-1]))
			// The boxed argument sits at the callee frame base: past the
			// caller's one slot and the operands below the call.
			n := stack[1+len(exit.Frame.Stack)].I32()
			args = append(args, n)
			ctx.Results[0] = uint64(uint32(fibonacciOf(n)))
			exited = jit.Resume(ctx)
		}
		require.Equal(t, []int32{9, 8}, args)
		require.Equal(t, types.BoxI32(55), types.BoxWord(types.KindI32, ctx.Results[0]))
		// The borrowed callee's retain is never emitted, so a served call
		// costs no RC movement.
		require.Equal(t, []int{0, 0, 1}, rc)
	})

	t.Run("bridges a call past the depth limit or the stack top", func(t *testing.T) {
		fib, module := fibonacci(t)
		f, _, err := transform.Translate(module, nil, 2, fib, 0)
		require.NoError(t, err)
		code, exits := lower(t, arm64.New(), f, fib, module.Objects, 0, false)
		natives := []uintptr{0, 0, code}
		rc := []int{0, 0, 1}

		for _, limit := range []func(ctx *jit.Context, stack []types.Boxed){
			func(ctx *jit.Context, _ []types.Boxed) { ctx.SetEdge(1) },
			func(ctx *jit.Context, stack []types.Boxed) { ctx.Top = uintptr(unsafe.Pointer(&stack[1])) },
		} {
			stack := make([]types.Boxed, 64)
			stack[0] = types.BoxI32(10)
			ctx := enter(t, stack)
			ctx.Natives = address(t, natives)
			ctx.RC = address(t, rc)
			limit(ctx, stack)

			require.True(t, jit.Enter(code, ctx))
			require.Equal(t, jit.ExitCall, exits[ctx.Exit()].Kind)
			require.Equal(t, 1, ctx.Level())
		}
	})

	t.Run("returns each kind through Return's X0 and the Go entry stub's Context.Results", func(t *testing.T) {
		for _, c := range []struct {
			word types.Boxed
			typ  types.Type
		}{
			{types.BoxI1(true), types.TypeI1()}, {types.BoxI8(-1), types.TypeI8()}, {types.BoxI32(-7), types.TypeI32()},
			{types.BoxF32(-2), types.TypeF32()}, {types.BoxF64(1.5), types.TypeF64()}, {types.BoxRef(4), types.TypeString()},
		} {
			b := ssa.New("f")
			entry := b.Block()
			v := b.Value(ssa.TypeOf(c.word.Kind()))
			b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: c.word.Word(), Results: []ssa.Value{v}})
			at := state(b, entry)
			b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{v}, State: at})

			fn := &types.Function{Typ: &types.FunctionType{Returns: []types.Type{c.typ}}}
			ctx := enter(t, make([]types.Boxed, 1))
			code, _ := lower(t, arm64.New(), b.Build(), fn, nil, 0, false)
			require.False(t, jit.Enter(code, ctx))
			require.Equal(t, c.word, types.BoxWord(c.word.Kind(), ctx.Results[0]))
		}
	})

	t.Run("a native call reads a register-convention result and forwards it through its own return", func(t *testing.T) {
		// The callee address (7) differs from the caller's lowering address
		// (0), so Call reaches it through the natives table, exercising
		// Call's DEF/MOV read after a real BLR, not the self-call branch.
		callee := &types.Function{Typ: &types.FunctionType{Returns: []types.Type{types.TypeI32()}}}
		b := ssa.New("callee")
		entry := b.Block()
		v := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 42, Results: []ssa.Value{v}})
		at := state(b, entry)
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{v}, State: at})
		// natives[address] holds the body, not the Go entry stub.
		calleeAssembly, err := compile.Lower(pass.NewManager(), b.Build(), compile.Unit{Function: callee, Address: 7}, arm64.New())
		require.NoError(t, err)
		calleeBuffer, err := asm.NewBuffer(target.New(), calleeAssembly.Bytes)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, calleeBuffer.Free()) })
		calleeBody := calleeBuffer.Address()

		// exit() reads the caller's own bytecode to find the CALL's width
		// for the exit map's IP, even though the CALL op below is built
		// directly as SSA: Code must hold a real CALL at IP 0.
		caller := &types.Function{
			Typ:  &types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			Code: instr.Marshal([]instr.Instruction{instr.MustNew(instr.CALL)}),
		}
		cb := ssa.New("caller")
		centry := cb.Block()
		callee32 := cb.Value(ssa.TypeRef)
		got := cb.Value(ssa.TypeI32)
		cb.Add(centry, ssa.Operation{Op: ssa.OpConst, Const: uint64(types.BoxRef(7)), Results: []ssa.Value{callee32}})
		// Its state does not own the callee, so Call neither retains nor
		// releases it (no Context.RC needed here).
		cat := cb.Value(ssa.TypeState)
		cb.Add(centry, ssa.Operation{
			Op: ssa.OpState, Frames: []ssa.Frame{{Address: 1, Returns: 1, Stack: []ssa.Operand{{Value: callee32}}}},
			Results: []ssa.Value{cat},
		})
		cb.Add(centry, ssa.Operation{Op: ssa.OpCall, Args: []ssa.Value{callee32}, State: cat, Results: []ssa.Value{got}})
		rat := state(cb, centry)
		cb.Term(centry, ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{got}, State: rat})

		objects := transform.Objects{7: {Function: callee}}
		code, _ := lower(t, arm64.New(), cb.Build(), caller, objects, 0, false)

		natives := []uintptr{0, 0, 0, 0, 0, 0, 0, calleeBody}
		stack := make([]types.Boxed, 1)
		ctx := enter(t, stack)
		ctx.Natives = address(t, natives)

		require.False(t, jit.Enter(code, ctx))
		require.Equal(t, types.BoxI32(42), types.BoxWord(types.KindI32, ctx.Results[0]))
	})

	t.Run("lowers each function afresh on one machine", func(t *testing.T) {
		m := arm64.New()
		first := function(t, []types.Type{types.TypeI32(), types.TypeI32()}, nil, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_DIV_S).Emit(instr.RETURN)
		})
		second := function(t, []types.Type{types.TypeI32()}, nil, func(b *instr.Builder) {
			other := b.Label()
			b.Emit(instr.LOCAL_GET, 0).BrIf(other)
			b.Emit(instr.I32_CONST, 1).Emit(instr.RETURN)
			b.Bind(other).Emit(instr.I32_CONST, 2).Emit(instr.RETURN)
		})
		lower(t, m, translate(t, first), first, nil, 0, false)

		stack := []types.Boxed{types.BoxI32(0)}
		code, _ := lower(t, m, translate(t, second), second, nil, 0, false)
		ctx := enter(t, stack)
		require.False(t, jit.Enter(code, ctx))
		require.Equal(t, types.BoxI32(1), types.BoxWord(types.KindI32, ctx.Results[0]))
	})

	t.Run("reads a sliced array across bridge and safepoint resumes that relocate Context.Heap", func(t *testing.T) {
		// sum(a[i] + m[0]) over i < len(a): the bridged map.get (a map of i64 elements gets no
		// guard and keeps the interpreter's map) keeps the loop quiet, so the hoist pass slices a.
		fn := function(t, []types.Type{types.NewArrayType(types.TypeI32()), types.NewMapType(types.TypeI32(), types.TypeI64())}, []types.Type{types.TypeI32(), types.TypeI32()}, func(b *instr.Builder) {
			header, done := b.Label(), b.Label()
			b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 2)
			b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 3)
			b.Bind(header)
			b.Emit(instr.LOCAL_GET, 2)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.ARRAY_LEN)
			b.Emit(instr.I32_GE_S).BrIf(done)
			b.Emit(instr.LOCAL_GET, 3)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 2).Emit(instr.ARRAY_GET)
			b.Emit(instr.I32_ADD)
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 0).Emit(instr.MAP_GET).Emit(instr.I64_TO_I32)
			b.Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 3)
			b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
			b.Br(header)
			b.Bind(done).Emit(instr.LOCAL_GET, 3).Emit(instr.RETURN)
		})
		f := translate(t, fn)
		for _, p := range []pass.Pass[*ssa.Function]{transform.NewPromotePass(), transform.NewLICMPass(), transform.NewDCEPass()} {
			_, err := p.Run(pass.NewManager(), f)
			require.NoError(t, err)
		}
		require.Contains(t, ssa.Format(f), "array.view")

		heap := []types.Value{nil, types.TypedArray[int32]{10, 20, 30, 40, 50, 60, 70}, types.NewMap(types.NewHeap(0, 0, types.Hooks{}), types.NewMapType(types.TypeI32(), types.TypeI64()), 0)}
		stack := []types.Boxed{types.BoxRef(1), types.BoxRef(2), 0, 0}
		// RETURN releases both reference params; counts above one keep
		// those releases from reaching the last reference.
		rc := []int{0, 2, 2}
		code, exits := lower(t, arm64.New(), f, fn, nil, 0, false)
		ctx := enter(t, stack)
		ctx.Heap = address(t, heap)
		ctx.RC = address(t, rc)
		ctx.Budget = 2

		bridges, safepoints := 0, 0
		for exited := jit.Enter(code, ctx); exited; exited = jit.Resume(ctx) {
			switch exit := exits[ctx.Exit()]; exit.Kind {
			case jit.ExitBridge:
				require.Equal(t, instr.MAP_GET, exit.Code)
				ctx.Results[0] = 3
				bridges++
			case jit.ExitSafepoint:
				ctx.Budget = 2
				safepoints++
			default:
				require.Fail(t, "unexpected exit", exit.Kind)
			}
			moved := slices.Clone(heap)
			clear(heap)
			heap = moved
			ctx.Heap = address(t, heap)
		}
		require.Equal(t, types.BoxI32(280+7*3), types.BoxWord(types.KindI32, ctx.Results[0]))
		require.Equal(t, 7, bridges)
		require.Positive(t, safepoints)
	})

	t.Run("deopts string.len of a non-string as the operation's own trap", func(t *testing.T) {
		fn := function(t, []types.Type{types.TypeString()}, nil, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.STRING_LEN).Emit(instr.RETURN)
		})
		heap := []types.Value{nil, types.TypedArray[int32]{1}}
		stack := []types.Boxed{types.BoxRef(1)}
		rc := []int{0, 2}
		code, exits := lower(t, arm64.New(), translate(t, fn), fn, nil, 0, false)
		ctx := enter(t, stack)
		ctx.Heap = address(t, heap)
		ctx.RC = address(t, rc)

		require.True(t, jit.Enter(code, ctx))
		exit := exits[ctx.Exit()]
		require.Equal(t, jit.ExitDeopt, exit.Kind)
		require.Equal(t, jit.ClassTrap, exit.Class)
	})

	t.Run("retains a ref element a guarded array.get reads, through Context.RC", func(t *testing.T) {
		b := instr.NewBuilder()
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET).Emit(instr.RETURN)
		insts, err := b.Assemble()
		require.NoError(t, err)
		fn := &types.Function{
			Typ:  &types.FunctionType{Params: []types.Type{types.NewArrayType(types.TypeAny())}, Returns: []types.Type{types.TypeAny()}},
			Code: instr.Marshal(insts),
		}

		h := types.NewHeap(0, 0, types.Hooks{})
		for range 3 {
			h.Add(types.Null)
		}
		array := types.NewArray(h, types.NewArrayType(types.TypeAny()), 0)
		array.Append(types.BoxRef(2))
		heap := []types.Value{nil, array, nil}
		rc := []int{0, 2, 1}
		stack := []types.Boxed{types.BoxRef(1)}
		code, _ := lower(t, arm64.New(), translate(t, fn), fn, nil, 0, false)
		ctx := enter(t, stack)
		ctx.Heap = address(t, heap)
		ctx.RC = address(t, rc)

		require.False(t, jit.Enter(code, ctx))
		require.Equal(t, types.BoxRef(2), types.BoxWord(types.KindRef, ctx.Results[0]))
		require.Equal(t, 2, rc[2])
	})

	t.Run("reads and writes a struct field through its resolved record", func(t *testing.T) {
		record := types.NewStructType(types.NewStructField(types.TypeI32(), types.WithName("x")))
		b := instr.NewBuilder()
		b.Emit(instr.CONST_GET, 0).Emit(instr.I32_CONST, 0).
			Emit(instr.CONST_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.STRUCT_GET).
			Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).
			Emit(instr.STRUCT_SET).
			Emit(instr.CONST_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.STRUCT_GET).
			Emit(instr.RETURN)
		insts, err := b.Assemble()
		require.NoError(t, err)
		fn := &types.Function{
			Typ:  &types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			Code: instr.Marshal(insts),
		}
		m := transform.Module{
			Constants: []types.Boxed{types.BoxRef(2)},
			Objects:   transform.Objects{2: {Type: record}},
		}
		f, _, err := transform.Translate(m, nil, 1, fn, 0)
		require.NoError(t, err)

		s := types.NewStruct(types.NewHeap(0, 0, types.Hooks{}), record, types.BoxI32(5))
		heap := []types.Value{nil, nil, s}
		stack := make([]types.Boxed, 4)
		code, _ := lower(t, arm64.New(), f, fn, m.Objects, 0, false)
		ctx := enter(t, stack)
		ctx.Heap = address(t, heap)

		require.False(t, jit.Enter(code, ctx))
		require.Equal(t, types.BoxI32(6), types.BoxWord(types.KindI32, ctx.Results[0]))
		require.Equal(t, uint64(6), s.Raw(0))
	})

	t.Run("struct.set stores an i8 field sign-extended to 32 bits and zero-extended to 64, matching Struct.SetField", func(t *testing.T) {
		// types.(*Struct).SetField for KindI8 computes
		// uint64(uint32(int32(val.I8()))): sign-extend to 32 bits, then
		// zero-extend to 64. A raw 64-bit sign extension (SBFX into a
		// 64-bit destination) diverges for any negative int8.
		record := types.NewStructType(types.NewStructField(types.TypeI8(), types.WithName("x")))
		b := ssa.New("f")
		entry := b.Block()
		ref := b.Value(ssa.TypeRef)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: uint64(types.BoxRef(1)), Results: []ssa.Value{ref}})
		guarded := b.Value(ssa.TypeRef)
		guardState := state(b, entry, ssa.Operand{Value: ref})
		b.Add(entry, ssa.Operation{Op: ssa.OpGuardShape, Shape: ssa.Shape{Form: ssa.FormStruct}, Args: []ssa.Value{ref}, State: guardState, Results: []ssa.Value{guarded}})
		idx := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 0, Results: []ssa.Value{idx}})
		val := b.Value(ssa.TypeI8)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 0xFFFFFFFF, Results: []ssa.Value{val}})
		at := state(b, entry, ssa.Operand{Value: guarded}, ssa.Operand{Value: idx}, ssa.Operand{Value: val})
		b.Add(entry, ssa.Operation{Op: ssa.OpStructSet, Args: []ssa.Value{guarded, idx, val}, State: at})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn})

		s := types.NewStruct(types.NewHeap(0, 0, types.Hooks{}), record, types.BoxI32(0))
		heap := []types.Value{nil, s}
		stack := []types.Boxed{0}
		code, _ := lower(t, arm64.New(), b.Build(), frame(nil, nil), nil, 0, false)
		ctx := enter(t, stack)
		ctx.Heap = address(t, heap)

		require.False(t, jit.Enter(code, ctx))
		// int8(-1) -> int32(-1) -> uint32(0xFFFFFFFF) -> uint64(0x00000000FFFFFFFF).
		require.Equal(t, uint64(0xFFFFFFFF), s.Raw(0))
	})

	t.Run("deopts a struct.set whose value kind differs from the field's declared kind", func(t *testing.T) {
		// Stack-code SetField converts by the declared kind: i32 2 into an i1 field stores 1.
		record := types.NewStructType(types.NewStructField(types.TypeI1(), types.WithName("x")))
		b := ssa.New("f")
		entry := b.Block()
		ref := b.Value(ssa.TypeRef)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: uint64(types.BoxRef(1)), Results: []ssa.Value{ref}})
		guarded := b.Value(ssa.TypeRef)
		guardState := state(b, entry, ssa.Operand{Value: ref})
		b.Add(entry, ssa.Operation{Op: ssa.OpGuardShape, Shape: ssa.Shape{Form: ssa.FormStruct}, Args: []ssa.Value{ref}, State: guardState, Results: []ssa.Value{guarded}})
		idx := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 0, Results: []ssa.Value{idx}})
		val := b.Value(ssa.TypeI32)
		b.Add(entry, ssa.Operation{Op: ssa.OpConst, Const: 2, Results: []ssa.Value{val}})
		at := state(b, entry, ssa.Operand{Value: guarded}, ssa.Operand{Value: idx}, ssa.Operand{Value: val})
		b.Add(entry, ssa.Operation{Op: ssa.OpStructSet, Args: []ssa.Value{guarded, idx, val}, State: at})
		b.Term(entry, ssa.Terminator{Term: ssa.TermReturn})

		s := types.NewStruct(types.NewHeap(0, 0, types.Hooks{}), record, types.BoxI1(false))
		heap := []types.Value{nil, s}
		stack := []types.Boxed{0}
		code, exits := lower(t, arm64.New(), b.Build(), frame(nil, nil), nil, 0, false)
		ctx := enter(t, stack)
		ctx.Heap = address(t, heap)

		require.True(t, jit.Enter(code, ctx))
		require.Equal(t, jit.ExitDeopt, exits[ctx.Exit()].Kind)
		require.Equal(t, uint64(0), s.Raw(0))
	})

	t.Run("array.set stores a 4-byte i32 element without clobbering its neighbor", func(t *testing.T) {
		fn := function(t, []types.Type{types.NewArrayType(types.TypeI32())}, nil, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, uint64(0xFFFFFFFF)).Emit(instr.ARRAY_SET)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		heap := []types.Value{nil, types.TypedArray[int32]{0, 42}}
		stack := []types.Boxed{types.BoxRef(1)}
		rc := []int{0, 2}
		code, _ := lower(t, arm64.New(), translate(t, fn), fn, nil, 0, false)
		ctx := enter(t, stack)
		ctx.Heap = address(t, heap)
		ctx.RC = address(t, rc)

		require.False(t, jit.Enter(code, ctx))
		require.Equal(t, types.TypedArray[int32]{-1, 42}, heap[1])
	})

	t.Run("array.set stores a 4-byte f32 element without clobbering its neighbor", func(t *testing.T) {
		fn := function(t, []types.Type{types.NewArrayType(types.TypeF32())}, nil, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.F32_CONST, uint64(math.Float32bits(-1.5))).Emit(instr.ARRAY_SET)
			b.Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})

		heap := []types.Value{nil, types.TypedArray[float32]{0, 42.5}}
		stack := []types.Boxed{types.BoxRef(1)}
		rc := []int{0, 2}
		code, _ := lower(t, arm64.New(), translate(t, fn), fn, nil, 0, false)
		ctx := enter(t, stack)
		ctx.Heap = address(t, heap)
		ctx.RC = address(t, rc)

		require.False(t, jit.Enter(code, ctx))
		require.Equal(t, types.TypedArray[float32]{-1.5, 42.5}, heap[1])
	})

	t.Run("array.set narrows an i32 value into a []i1 element, matching stack-code array.get", func(t *testing.T) {
		b := instr.NewBuilder()
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, 2).Emit(instr.ARRAY_SET)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET).Emit(instr.RETURN)
		insts, err := b.Assemble()
		require.NoError(t, err)
		fn := &types.Function{
			Typ:  &types.FunctionType{Params: []types.Type{types.NewArrayType(types.TypeI1())}, Returns: []types.Type{types.TypeI1()}},
			Code: instr.Marshal(insts),
		}

		heap := []types.Value{nil, types.TypedArray[bool]{false}}
		stack := []types.Boxed{types.BoxRef(1)}
		rc := []int{0, 2}
		code, _ := lower(t, arm64.New(), translate(t, fn), fn, nil, 0, false)
		ctx := enter(t, stack)
		ctx.Heap = address(t, heap)
		ctx.RC = address(t, rc)

		require.False(t, jit.Enter(code, ctx))
		require.Equal(t, types.BoxI1(true), types.BoxWord(types.KindI1, ctx.Results[0]))
	})

	t.Run("enters at a loop header, loading its operand-stack parameter and leaving other locals unset by the prologue", func(t *testing.T) {
		// acc lives on the operand stack across the header (never stored to
		// a local), n and bonus are locals: n is this function's own
		// parameter, bonus an ordinary local an entry-0 prologue would clear.
		fn := function(t, []types.Type{types.TypeI32()}, []types.Type{types.TypeI32(), types.TypeI32()}, func(b *instr.Builder) {
			header, done := b.Label(), b.Label()
			b.Emit(instr.I32_CONST, 0)
			b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1)
			b.Bind(header)
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_GE_S).BrIf(done)
			b.Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD)
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
			b.Br(header)
			b.Bind(done).Emit(instr.LOCAL_GET, 2).Emit(instr.I32_ADD).Emit(instr.RETURN)
		})
		entry := instr.MustNew(instr.I32_CONST, 0).Width()*2 + instr.MustNew(instr.LOCAL_SET, 1).Width()
		f, _, err := transform.Translate(transform.Module{}, nil, 1, fn, entry)
		require.NoError(t, err)
		require.Len(t, f.Block(0).Params, 1)

		code, _ := lower(t, arm64.New(), f, fn, nil, 1, true)
		// n=5, i=3 (partway through the loop), bonus=100: acc starts at 3
		// (the value the interpreter left on the operand stack, slot 3).
		stack := []types.Boxed{types.BoxI32(5), types.BoxI32(3), types.BoxI32(100), types.BoxI32(3)}
		ctx := enter(t, stack)

		require.False(t, jit.Enter(code, ctx))
		// A cleared bonus (an entry-0 prologue's mistake here) would return 2.
		require.Equal(t, types.BoxI32(105), types.BoxWord(types.KindI32, ctx.Results[0]))
		require.Zero(t, ctx.Level())
	})

	t.Run("counts an entry at an address beyond the load/store imm12 range", func(t *testing.T) {
		fn := function(t, []types.Type{types.TypeI32(), types.TypeI32()}, nil, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.RETURN)
		})
		stack := []types.Boxed{types.BoxI32(1), types.BoxI32(2)}
		const at = 4096 // 8*at exceeds the unsigned-offset LDR/STR imm12 (0xFFF) scaled range
		code, _ := lower(t, arm64.New(), translate(t, fn), fn, nil, at, false)

		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		ctx.FB = address(t, stack)
		ctx.Top = ctx.FB + uintptr(len(stack))*unsafe.Sizeof(stack[0])
		ctx.SetEdge(len(ctx.Records))
		ctx.Budget = 1000

		require.False(t, jit.Enter(code, ctx))
		require.Equal(t, types.BoxI32(3), types.BoxWord(types.KindI32, ctx.Results[0]))
	})
}

func TestMachine_Restore(t *testing.T) {
	t.Run("loads the pinned registers, rewinds, and calls the body past Enter's loads, or declines to Go", func(t *testing.T) {
		m, a := arm64.New(), asm.New(target.New())
		m.Prologue(a, regs{}, compile.Layout{Address: 7, Continuation: continuation}, nil)
		m.Epilogue()
		m.Enter()
		start := len(a.Rows())
		m.Restore()
		got := a.Rows()[start:]

		require.Equal(t, []asm.Instruction{
			target.LDR(target.X25, arm64.Ctx, int16(jit.OffsetFB)),
			target.LDR(target.X27, arm64.Ctx, int16(jit.OffsetNext)),
			target.LDR(target.X24, arm64.Ctx, int16(jit.OffsetBudget)),
		}, got[:3])
		require.Equal(t, rows(target.BLabel(4), target.RET()), got[len(got)-2:])
		_, err := a.Build()
		require.NoError(t, err)
	})
}

func TestMachine_Branch(t *testing.T) {
	r := regs{1: ssa.TypeI32}
	index := r.Reg(1)
	br := ssa.Terminator{Term: ssa.TermBrIf, Args: []ssa.Value{1}}

	t.Run("jumps to a label that is not next and falls through to next", func(t *testing.T) {
		a := asm.New(target.New())
		to, next := a.Label(), a.Label()
		(&arm64.Machine{Assembler: a, Driver: r}).Branch(ssa.Terminator{Term: ssa.TermJump}, []asm.Label{to}, next)
		require.Equal(t, []asm.Instruction{target.BLabel(to)}, a.Rows())

		a = asm.New(target.New())
		next = a.Label()
		(&arm64.Machine{Assembler: a, Driver: r}).Branch(ssa.Terminator{Term: ssa.TermJump}, []asm.Label{next}, next)
		require.Empty(t, a.Rows())
	})

	t.Run("branches on nonzero, inverting to fall through to whichever label is next", func(t *testing.T) {
		a := asm.New(target.New())
		yes, no, next := a.Label(), a.Label(), a.Label()
		(&arm64.Machine{Assembler: a, Driver: r}).Branch(br, []asm.Label{yes, no}, next)
		require.Equal(t, []asm.Instruction{target.CBNZLabel(index, yes), target.BLabel(no)}, a.Rows())

		a = asm.New(target.New())
		yes, no = a.Label(), a.Label()
		(&arm64.Machine{Assembler: a, Driver: r}).Branch(br, []asm.Label{yes, no}, no)
		require.Equal(t, []asm.Instruction{target.CBNZLabel(index, yes)}, a.Rows())

		a = asm.New(target.New())
		yes, no = a.Label(), a.Label()
		(&arm64.Machine{Assembler: a, Driver: r}).Branch(br, []asm.Label{yes, no}, yes)
		require.Equal(t, []asm.Instruction{target.CBZLabel(index, no)}, a.Rows())
	})

	t.Run("branches on the flags of a fused compare, inverting to fall through to the nonzero label", func(t *testing.T) {
		m, a := arm64.New(), asm.New(target.New())
		s := fused{regs{1: ssa.TypeI1, 2: ssa.TypeI32, 3: ssa.TypeI32}}
		yes, no := a.Label(), a.Label()
		require.True(t, lowers(m, a, ssa.Operation{Op: ssa.OpIntCmp, Cond: ssa.CondSLT, Args: []ssa.Value{2, 3}, Results: []ssa.Value{1}}, s))
		m.Assembler, m.Driver = a, s
		m.Branch(br, []asm.Label{yes, no}, no)
		require.Equal(t, []asm.Instruction{target.CMP(s.Reg(2), s.Reg(3)), target.BCondLabel(target.CondLT, yes)}, a.Rows())

		m, a = arm64.New(), asm.New(target.New())
		s = fused{regs{1: ssa.TypeI1, 2: ssa.TypeF64, 3: ssa.TypeF64}}
		yes, no = a.Label(), a.Label()
		require.True(t, lowers(m, a, ssa.Operation{Op: ssa.OpFloatCmp, Cond: ssa.CondOLT, Args: []ssa.Value{2, 3}, Results: []ssa.Value{1}}, s))
		m.Assembler, m.Driver = a, s
		m.Branch(br, []asm.Label{yes, no}, yes)
		require.Equal(t, []asm.Instruction{target.FCMP(s.Reg(2), s.Reg(3)), target.BCondLabel(target.CondPL, no)}, a.Rows())
	})

	t.Run("takes the last label for an index out of range, falling through when it is next", func(t *testing.T) {
		a := asm.New(target.New())
		first, second, rest, next := a.Label(), a.Label(), a.Label(), a.Label()
		(&arm64.Machine{Assembler: a, Driver: r}).Branch(ssa.Terminator{Term: ssa.TermBrTable, Args: []ssa.Value{1}}, []asm.Label{first, second, rest}, next)
		require.Equal(t, []asm.Instruction{
			target.CMPI(index, 0), target.BCondLabel(target.CondEQ, first),
			target.CMPI(index, 1), target.BCondLabel(target.CondEQ, second),
			target.BLabel(rest),
		}, a.Rows())

		a = asm.New(target.New())
		first, rest = a.Label(), a.Label()
		(&arm64.Machine{Assembler: a, Driver: r}).Branch(ssa.Terminator{Term: ssa.TermBrTable, Args: []ssa.Value{1}}, []asm.Label{first, rest}, rest)
		require.Equal(t, []asm.Instruction{target.CMPI(index, 0), target.BCondLabel(target.CondEQ, first)}, a.Rows())
	})

	t.Run("loads a case index through a register past CMPI's imm12 range", func(t *testing.T) {
		a := asm.New(target.New())
		labels := make([]asm.Label, 0xFFF+3)
		for i := range labels {
			labels[i] = a.Label()
		}
		(&arm64.Machine{Assembler: a, Driver: r}).Branch(ssa.Terminator{Term: ssa.TermBrTable, Args: []ssa.Value{1}}, labels, a.Label())
		rows := a.Rows()
		want := append([]asm.Instruction{target.MOVZ(target.W16, 0x1000, 0)},
			target.CMP(index, target.W16), target.BCondLabel(target.CondEQ, labels[0x1000]),
			target.BLabel(labels[len(labels)-1]))
		require.Equal(t, want, rows[len(rows)-len(want):])
	})

	t.Run("compares a case past an immediate through a register", func(t *testing.T) {
		m, a := arm64.New(), asm.New(target.New())
		m.Prologue(a, r, compile.Layout{}, nil)
		labels := make([]asm.Label, 4098)
		for i := range labels {
			labels[i] = a.Label()
		}
		start := len(a.Rows())

		m.Branch(ssa.Terminator{Term: ssa.TermBrTable, Args: []ssa.Value{1}}, labels, labels[len(labels)-1])

		ordered(t, a.Rows()[start:], rows(target.LDI(target.W16, 4096), target.CMP(r.Reg(1), target.W16), target.BCondLabel(target.CondEQ, labels[4096])))
	})
}

func TestMachine_Return(t *testing.T) {
	r := regs{1: ssa.TypeI32}
	word := asm.NewVReg(-2, asm.RegTypeInt, asm.Width64)
	boxed := slices.Concat(
		[]asm.Instruction{target.UXTW(target.X16, r.Reg(1))},
		target.LDI(target.X17, types.Mark(types.KindI32)),
		[]asm.Instruction{target.ORR(target.X16, target.X16, target.X17), target.MOV(word, target.X16)},
	)
	stored := func(slot int16) []asm.Instruction {
		return []asm.Instruction{target.STR(word, target.X25, slot), target.SUBI(target.X24, target.X24, 1), target.BLabel(0)}
	}
	rows := func(slot int16) []asm.Instruction {
		return slices.Concat(boxed, stored(slot))
	}
	scalars := []types.Kind{types.KindI32, types.KindF64}

	t.Run("stores results from slot zero and completed operands past the locals", func(t *testing.T) {
		for _, c := range []struct {
			op   ssa.Term
			slot int16
		}{{ssa.TermReturn, 0}, {ssa.TermComplete, 16}} {
			m, a := arm64.New(), asm.New(target.New())
			m.Prologue(a, regs{}, compile.Layout{Kinds: scalars}, nil)
			start := len(a.Rows())
			m.Driver = r
			m.Return(ssa.Terminator{Term: c.op, Args: []ssa.Value{1}})
			require.Equal(t, rows(c.slot), a.Rows()[start:])
		}
	})

	t.Run("boxes results before it releases and clears every slot that can hold a reference", func(t *testing.T) {
		sweep := func(slot int16, word asm.VReg) []asm.Instruction {
			return slices.Concat(
				[]asm.Instruction{target.LDR(word, target.X25, slot), target.LSRI(target.X16, word, 49)},
				target.LDI(target.X17, types.Mark(types.KindRef)>>49),
				[]asm.Instruction{
					target.CMP(target.X16, target.X17),
					target.BCondLabel(target.CondNE, resume),
					target.SBFX(target.X17, word, 0, 32),
					target.CBZLabel(target.X17, resume),
					target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetRC)),
					target.LSLI(target.X17, target.X17, 3),
					target.ADD(target.X16, target.X16, target.X17),
					target.LDR(target.X17, target.X16, 0),
					target.CMPI(target.X17, 1),
					target.BCondLabel(target.CondLE, exit),
					target.SUBI(target.X17, target.X17, 1),
					target.STR(target.X17, target.X16, 0),
					target.STR(target.XZR, target.X25, slot),
				},
			)
		}

		m, a := arm64.New(), asm.New(target.New())
		m.Prologue(a, regs{}, compile.Layout{Kinds: []types.Kind{types.KindI32, types.KindRef, types.KindI8, types.KindI64}, Zeros: []types.Boxed{types.BoxedNull, types.BoxI8(0), types.BoxI64(0)}}, nil)
		start := len(a.Rows())
		m.Driver = r
		m.Return(ssa.Terminator{Term: ssa.TermReturn, Args: []ssa.Value{1}})
		require.Equal(t, slices.Concat(
			boxed,
			sweep(8, asm.NewVReg(-3, asm.RegTypeInt, asm.Width64)),
			sweep(24, asm.NewVReg(-4, asm.RegTypeInt, asm.Width64)),
			stored(0),
		), a.Rows()[start:])
	})

	t.Run("releases borrowed parameters only at depth 1", func(t *testing.T) {
		release := func(word asm.VReg) []asm.Instruction {
			return slices.Concat(
				[]asm.Instruction{target.LSRI(target.X16, word, 49)},
				target.LDI(target.X17, types.Mark(types.KindRef)>>49),
				[]asm.Instruction{
					target.CMP(target.X16, target.X17),
					target.BCondLabel(target.CondNE, resume),
					target.SBFX(target.X17, word, 0, 32),
					target.CBZLabel(target.X17, resume),
					target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetRC)),
					target.LSLI(target.X17, target.X17, 3),
					target.ADD(target.X16, target.X16, target.X17),
					target.LDR(target.X17, target.X16, 0),
					target.CMPI(target.X17, 1),
					target.BCondLabel(target.CondLE, exit),
					target.SUBI(target.X17, target.X17, 1),
					target.STR(target.X17, target.X16, 0),
				},
			)
		}
		word2, word3 := asm.NewVReg(-2, asm.RegTypeInt, asm.Width64), asm.NewVReg(-3, asm.RegTypeInt, asm.Width64)

		m, a := arm64.New(), asm.New(target.New())
		m.Prologue(a, regs{}, compile.Layout{Kinds: []types.Kind{types.KindRef, types.KindRef}, Borrows: []bool{true, false}}, nil)

		skip := asm.Label(2)
		start := len(a.Rows())
		m.Driver = r
		m.Return(ssa.Terminator{Term: ssa.TermReturn})
		require.Equal(t, slices.Concat(
			[]asm.Instruction{target.ADDI(target.X16, arm64.Ctx, uint16(jit.OffsetRecords+jit.SizeofRecord)), target.CMP(target.X27, target.X16), target.BCondLabel(target.CondNE, skip)},
			[]asm.Instruction{target.LDR(word2, target.X25, 0)},
			release(word2),
			[]asm.Instruction{target.STR(target.XZR, target.X25, 0)},
			[]asm.Instruction{target.LDR(word3, target.X25, 8)},
			release(word3),
			[]asm.Instruction{target.STR(target.XZR, target.X25, 8)},
			[]asm.Instruction{target.SUBI(target.X24, target.X24, 1), target.BLabel(0)},
		), a.Rows()[start:])
	})

	t.Run("emits no depth-1 guard when no parameter is borrowed", func(t *testing.T) {

		m, a := arm64.New(), asm.New(target.New())
		m.Prologue(a, regs{}, compile.Layout{Kinds: []types.Kind{types.KindI32}, Borrows: []bool{false}}, nil)
		start := len(a.Rows())
		m.Driver = r
		m.Return(ssa.Terminator{Term: ssa.TermReturn})
		require.Equal(t, []asm.Instruction{target.SUBI(target.X24, target.X24, 1), target.BLabel(0)}, a.Rows()[start:])
	})

	t.Run("moves register-convention results to X0 and X1 instead of boxing them, a float by FMOV", func(t *testing.T) {
		r2 := regs{1: ssa.TypeF64, 2: ssa.TypeRef}
		for _, c := range []struct {
			regs    regs
			results []types.Kind
			args    []ssa.Value
			rows    []asm.Instruction
		}{
			{r, []types.Kind{types.KindI32}, []ssa.Value{1}, []asm.Instruction{
				target.MOV(target.W0, r.Reg(1)),
				target.USE(target.X0),
				target.SUBI(target.X24, target.X24, 1),
				target.BLabel(0),
			}},
			{r2, []types.Kind{types.KindF64, types.KindRef}, []ssa.Value{1, 2}, []asm.Instruction{
				target.FMOV(target.X0, r2.Reg(1)),
				target.MOV(target.X1, r2.Reg(2)),
				target.USE(target.X0),
				target.USE(target.X1),
				target.SUBI(target.X24, target.X24, 1),
				target.BLabel(0),
			}},
		} {
			m, a := arm64.New(), asm.New(target.New())
			m.Prologue(a, regs{}, compile.Layout{Kinds: scalars, Registers: c.results}, nil)
			start := len(a.Rows())
			m.Driver = c.regs
			m.Return(ssa.Terminator{Term: ssa.TermReturn, Args: c.args})
			require.Equal(t, c.rows, a.Rows()[start:])
		}
	})

	t.Run("keeps TermComplete boxing to slots even under the register convention", func(t *testing.T) {
		m, a := arm64.New(), asm.New(target.New())
		m.Prologue(a, regs{}, compile.Layout{Kinds: scalars, Registers: []types.Kind{types.KindI32}}, nil)
		start := len(a.Rows())
		m.Driver = r
		m.Return(ssa.Terminator{Term: ssa.TermComplete, Args: []ssa.Value{1}})
		require.Equal(t, rows(16), a.Rows()[start:])
	})
}

func TestMachine_Budget(t *testing.T) {
	for _, tt := range []struct {
		name  string
		units int64
		rows  []asm.Instruction
	}{
		{"an immediate", 1, []asm.Instruction{target.SUBSI(target.X24, target.X24, 1)}},
		{"the widest immediate", 1<<12 - 1, []asm.Instruction{target.SUBSI(target.X24, target.X24, 1<<12-1)}},
		{"a register past the immediate", 1 << 12, slices.Concat(target.LDI(target.X16, 1<<12), []asm.Instruction{target.SUBS(target.X24, target.X24, target.X16)})},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, a := arm64.New(), asm.New(target.New())
			m.Prologue(a, regs{}, compile.Layout{}, nil)
			start := len(a.Rows())
			m.Budget(exit, tt.units)
			require.Equal(t, append(tt.rows, target.BCondLabel(target.CondLE, exit)), a.Rows()[start:])
		})
	}
}

func TestMachine_Prologue(t *testing.T) {
	t.Run("starts locals at their zeros", func(t *testing.T) {
		a := asm.New(target.New())
		arm64.New().Prologue(a, regs{}, compile.Layout{Kinds: []types.Kind{types.KindI32, types.KindI64, types.KindRef}, Zeros: []types.Boxed{types.BoxI64(0), types.BoxedNull}}, nil)
		require.Equal(t, []asm.Instruction{
			target.ADDI(target.X16, target.SP, 0),
			target.SUBI(target.SP, target.SP, 16),
			target.STR(target.LR, target.SP, 8),
			{Op: uint16(target.OpSUBI), Dst: target.SP, Src1: target.SP, Src2: asm.Slots{}},
			target.STP(target.X25, target.X16, target.X27, int16(jit.RecordFB)),
			target.STR(target.LR, target.X27, int16(jit.RecordPC)),
			target.ADDI(target.X27, target.X27, uint16(jit.SizeofRecord)),
			target.MOVZ(target.X16, 0x7ff4, 48),
			target.STR(target.X16, target.X25, 8),
			target.MOVZ(target.X16, 0x7ff6, 48),
			target.STR(target.X16, target.X25, 16),
		}, a.Rows())
	})

	t.Run("loads each distinct zero once and stores the zero word from XZR", func(t *testing.T) {
		a := asm.New(target.New())
		layout := compile.Layout{
			Kinds: []types.Kind{types.KindI32, types.KindI32, types.KindF64, types.KindI32, types.KindF64},
			Zeros: []types.Boxed{types.BoxI32(0), types.BoxF64(0), types.BoxI32(0), types.BoxF64(0)},
		}
		arm64.New().Prologue(a, regs{}, layout, nil)
		require.Equal(t, []asm.Instruction{
			target.MOVZ(target.X16, 0x7ff8, 48),
			target.STR(target.X16, target.X25, 8),
			target.STR(target.X16, target.X25, 24),
			target.STR(target.XZR, target.X25, 16),
			target.STR(target.XZR, target.X25, 32),
		}, a.Rows()[7:])
	})

	t.Run("moves register-passed parameters into their registers once the frame is built", func(t *testing.T) {
		a := asm.New(target.New())
		args := []asm.VReg{asm.NewVReg(1, asm.RegTypeInt, asm.Width32), asm.NewVReg(2, asm.RegTypeInt, asm.Width64)}
		arm64.New().Prologue(a, regs{}, compile.Layout{Kinds: []types.Kind{types.KindI32, types.KindRef}, Arguments: []types.Kind{types.KindI32, types.KindRef}}, args)
		require.Equal(t, []asm.Instruction{
			target.DEF(target.X0),
			target.DEF(target.X1),
			target.MOVW(args[0], target.X0),
			target.MOV(args[1], target.X1),
		}, a.Rows()[7:])
	})

	t.Run("loads the upvals base after the register-passed parameters", func(t *testing.T) {
		a := asm.New(target.New())
		args := []asm.VReg{asm.NewVReg(1, asm.RegTypeInt, asm.Width32)}
		arm64.New().Prologue(a, regs{}, compile.Layout{Kinds: []types.Kind{types.KindI32}, Arguments: []types.Kind{types.KindI32}, Upvals: true}, args)
		require.Equal(t, []asm.Instruction{
			target.DEF(target.X0),
			target.MOVW(args[0], target.X0),
			target.LDR(vr(1), arm64.Ctx, int16(jit.OffsetUpvals)),
		}, a.Rows()[7:])
	})

	t.Run("moves a float register-passed parameter by FMOV and an i64 by a raw 64-bit MOV", func(t *testing.T) {
		for _, c := range []struct {
			kinds []types.Kind
			args  []asm.VReg
			move  func(dst, src asm.Reg) asm.Instruction
		}{
			{
				[]types.Kind{types.KindF32, types.KindF64},
				[]asm.VReg{asm.NewVReg(1, asm.RegTypeFloat, asm.Width32), asm.NewVReg(2, asm.RegTypeFloat, asm.Width64)},
				target.FMOV,
			},
			{
				[]types.Kind{types.KindI64, types.KindRef},
				[]asm.VReg{asm.NewVReg(1, asm.RegTypeInt, asm.Width64), asm.NewVReg(2, asm.RegTypeInt, asm.Width64)},
				target.MOV,
			},
		} {
			a := asm.New(target.New())
			arm64.New().Prologue(a, regs{}, compile.Layout{Kinds: c.kinds, Arguments: c.kinds}, c.args)
			require.Equal(t, []asm.Instruction{
				target.DEF(target.X0),
				target.DEF(target.X1),
				c.move(c.args[0], target.X0),
				c.move(c.args[1], target.X1),
			}, a.Rows()[7:])
		}
	})
}

func TestMachine_Epilogue(t *testing.T) {
	pop := []asm.Instruction{
		target.SUBI(target.X27, target.X27, uint16(jit.SizeofRecord)),
		{Op: uint16(target.OpADDI), Dst: target.SP, Src1: target.SP, Src2: asm.Slots{}},
		target.LDR(target.LR, target.SP, 8),
		target.ADDI(target.SP, target.SP, 16),
		target.RET(),
	}

	m, a := arm64.New(), asm.New(target.New())
	m.Prologue(a, regs{}, compile.Layout{}, nil)
	start := len(a.Rows())
	m.Epilogue()
	require.Equal(t, pop, a.Rows()[start:])
}

func TestMachine_Lower(t *testing.T) {
	// Every operation has a unit.
	{
		// 1 to 3 are i32, 4 and 5 i64, 6 is f32, 7 and 8 f64, 9 to 13 refs,
		// 14 i1, and 15 f64.
		r := regs{
			1: ssa.TypeI32, 2: ssa.TypeI32, 3: ssa.TypeI32, 4: ssa.TypeI64, 5: ssa.TypeI64, 6: ssa.TypeF32, 7: ssa.TypeF64, 8: ssa.TypeF64,
			9: ssa.TypeRef, 10: ssa.TypeRef, 11: ssa.TypeRef, 12: ssa.TypeRef, 13: ssa.TypeRef, 14: ssa.TypeI1, 15: ssa.TypeF64,
		}
		of := func(op ssa.Op, result ssa.Value, args ...ssa.Value) ssa.Operation {
			return ssa.Operation{Op: op, Args: args, Results: []ssa.Value{result}}
		}
		guard := func(shape ssa.Shape) ssa.Operation {
			g := of(ssa.OpGuardShape, 12, 9)
			g.Shape = shape
			return g
		}
		array := guard(ssa.Shape{Form: ssa.FormArray, Elem: types.KindI32})
		record := guard(ssa.Shape{Form: ssa.FormStruct})
		table := guard(ssa.Shape{Form: ssa.FormMap, Key: types.KindI32, Elem: types.KindI32})
		view := of(ssa.OpArrayView, 13, 12)
		with := func(op ssa.Operation, shape ssa.Shape, cond ssa.Cond) ssa.Operation {
			op.Shape, op.Cond = shape, cond
			return op
		}

		type prelude = []ssa.Operation
		var ops []ssa.Operation
		before := map[ssa.Op]prelude{}
		add := func(op ssa.Operation, first ...ssa.Operation) {
			ops = append(ops, op)
			before[op.Op] = first
		}
		add(of(ssa.OpConst, 1))
		add(ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Space: ssa.SpaceLocal}, Results: []ssa.Value{1}})
		add(ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Space: ssa.SpaceLocal}, Args: []ssa.Value{1}})
		add(of(ssa.OpGuardKind, 1, 9))
		add(array)
		add(ssa.Operation{Op: ssa.OpGuardBounds, Args: []ssa.Value{1, 2}})
		add(of(ssa.OpGuardValue, 3, 1, 2))
		add(ssa.Operation{Op: ssa.OpRefRetain, Args: []ssa.Value{9}})
		add(ssa.Operation{Op: ssa.OpRefRelease, Args: []ssa.Value{9}})
		add(view, array)
		add(of(ssa.OpArrayBound, 3, 1, 13), array, view)
		add(of(ssa.OpBox, 9, 1))
		add(of(ssa.OpSelect, 3, 1, 2, 14))
		for op := ssa.OpIntAdd; op <= ssa.OpIntRotr; op++ {
			add(of(op, 3, 1, 2))
		}
		for _, op := range []ssa.Op{ssa.OpIntClz, ssa.OpIntCtz, ssa.OpIntPopcnt, ssa.OpIntSExt8, ssa.OpIntSExt16, ssa.OpIntSExt32, ssa.OpIntSExt, ssa.OpIntZExt, ssa.OpIntWrap} {
			add(of(op, 3, 1))
		}
		add(with(of(ssa.OpIntCmp, 14, 1, 2), ssa.Shape{}, ssa.CondEQ))
		add(of(ssa.OpIntSIToFP, 15, 1))
		add(of(ssa.OpIntUIToFP, 15, 1))
		add(of(ssa.OpIntBitcast, 4, 7))
		for op := ssa.OpIntSAddOvf; op <= ssa.OpIntUMulOvf; op++ {
			add(ssa.Operation{Op: op, Args: []ssa.Value{1, 2}, Results: []ssa.Value{3, 14}})
		}
		for op := ssa.OpFloatAdd; op <= ssa.OpFloatCopysign; op++ {
			add(of(op, 15, 7, 8))
		}
		for op := ssa.OpFloatNeg; op <= ssa.OpFloatNearest; op++ {
			add(of(op, 15, 7))
		}
		add(with(of(ssa.OpFloatCmp, 14, 7, 8), ssa.Shape{}, ssa.CondOEQ))
		add(of(ssa.OpFloatFPExt, 15, 6))
		add(of(ssa.OpFloatFPTrunc, 6, 7))
		add(of(ssa.OpFloatFPToSISat, 1, 7))
		add(of(ssa.OpFloatFPToUISat, 1, 7))
		add(of(ssa.OpFloatBitcast, 15, 4))
		add(with(of(ssa.OpRefCmp, 14, 9, 10), ssa.Shape{}, ssa.CondEQ))
		add(of(ssa.OpRefIsNull, 14, 9))
		add(of(ssa.OpRefToValue, 9, 10))
		add(of(ssa.OpRefToPointer, 9, 10))
		add(with(of(ssa.OpRefTest, 14, 9), ssa.Shape{Elem: types.KindI32}, 0))
		add(with(of(ssa.OpRefCast, 3, 9), ssa.Shape{Elem: types.KindI32}, 0))
		add(with(of(ssa.OpStringCmp, 14, 9, 10), ssa.Shape{}, ssa.CondEQ))
		add(of(ssa.OpStringLen, 3, 9))
		add(with(of(ssa.OpArrayNewDefault, 11, 1), ssa.Shape{Form: ssa.FormArray, Elem: types.KindI32}, 0))
		add(of(ssa.OpArrayGet, 3, 12, 1), array)
		add(ssa.Operation{Op: ssa.OpArraySet, Args: []ssa.Value{12, 1, 2}}, array)
		add(of(ssa.OpArrayLen, 3, 12), array)
		add(with(of(ssa.OpStructNewDefault, 11), ssa.Shape{Form: ssa.FormStruct}, 0))
		add(of(ssa.OpStructGet, 3, 12, 1), record)
		add(ssa.Operation{Op: ssa.OpStructSet, Args: []ssa.Value{12, 1, 2}}, record)
		add(of(ssa.OpMapLen, 3, 12), table)
		add(of(ssa.OpMapGet, 3, 12, 1), table)
		add(ssa.Operation{Op: ssa.OpMapLookup, Args: []ssa.Value{12, 1}, Results: []ssa.Value{3, 14}}, table)
		add(ssa.Operation{Op: ssa.OpMapSet, Args: []ssa.Value{12, 1, 2}}, table)
		add(ssa.Operation{Op: ssa.OpMapDelete, Args: []ssa.Value{12, 1}}, table)
		add(ssa.Operation{Op: ssa.OpNext, Args: []ssa.Value{9}, Shape: ssa.Shape{Form: ssa.FormMap, Key: types.KindI32, Elem: types.KindI32}, Results: []ssa.Value{14, 1, 2}})

		// An OpState names values and emits nothing; OpExec and OpCall have
		// their units by opcode and by form.
		require.Len(t, before, int(ssa.OpNext)+1-3)
		for _, op := range ops {
			t.Run(op.Op.String(), func(t *testing.T) {
				m, a := arm64.New(), asm.New(target.New())
				m.Prologue(a, r, compile.Layout{Continuation: continuation}, nil)
				for _, first := range before[op.Op] {
					require.True(t, lowers(m, a, first, r))
				}

				require.True(t, lowers(m, a, op, r))
			})
		}
	}

	// Calls, resumes, and suspensions.
	{
		r := regs{1: ssa.TypeI32, 2: ssa.TypeRef, 3: ssa.TypeF64, 4: ssa.TypeRef, 6: ssa.TypeI32, 7: ssa.TypeRef, 8: ssa.TypeI32}
		live := asm.NewVReg(9, asm.RegTypeInt, asm.Width32)
		layout := compile.Layout{Continuation: continuation}
		// The machine makes end and entry first.
		entry := asm.Label(1)
		known := func(k marks) compile.Call {
			return compile.Call{Callee: 5, Target: 2, Owned: true, Args: []ssa.Value{1}, Results: []ssa.Value{3}, Base: 4, End: 7, Live: []asm.VReg{live}, Stub: k.stub, Join: k.fallback, Return: k.back}
		}
		point := func(k marks) *compile.Point {
			return &compile.Point{Mark: 0x20007, IP: 12, Base: 3, Stack: []ssa.Operand{{Value: 1}}, Locals: []ssa.Local{{Index: 0, Value: 4}}, Pad: k.pad, Entry: k.entry, Rewinds: true}
		}
		code := vr(1)
		room := func(k marks) []asm.Instruction {
			return rows(
				target.ADDI(target.X16, target.X25, 56), target.LDR(target.X17, arm64.Ctx, int16(jit.OffsetTop)),
				target.CMP(target.X16, target.X17), target.BCondLabel(target.CondHI, k.stub),
				target.LDR(target.X17, arm64.Ctx, int16(jit.OffsetEdge)), target.CMP(target.X27, target.X17), target.BCondLabel(target.CondCS, k.stub),
				target.SUBSI(target.X24, target.X24, 1), target.BCondLabel(target.CondLE, exit),
			)
		}
		released := rows(target.CMPI(target.X17, 1), target.BCondLabel(target.CondLE, exit))

		for _, c := range []struct {
			name   string
			form   ssa.Form
			shape  ssa.Shape
			site   func(k marks, c *caller)
			served bool
			want   func(k marks) [][]asm.Instruction
			absent func(k marks) []asm.Instruction
		}{
			{
				name: "a call goes through the natives table and leaves for the interpreter without room",
				site: func(k marks, s *caller) { s.call = known(k) },
				want: func(k marks) [][]asm.Instruction {
					return [][]asm.Instruction{
						rows(target.STR(target.X16, target.X25, 32), target.LDR(code, arm64.Ctx, int16(jit.OffsetNatives)), target.LDI(target.X16, 5), target.LDRR(code, code, target.X16), target.CBZLabel(code, k.stub)),
						room(k),
						rows(target.ADDI(target.X25, target.X25, 32), target.BLR(code), target.USE(live), target.SUBI(target.X25, target.X25, 32)),
						released,
						rows(target.LDR(r.Reg(3), target.X25, 32)),
					}
				},
			},
			{
				name: "a self call branches to its entry and a borrowed target is not released",
				site: func(k marks, s *caller) {
					s.call = known(k)
					s.call.Callee, s.call.Owned = 0, false
				},
				want: func(k marks) [][]asm.Instruction {
					return [][]asm.Instruction{room(k), rows(target.BLLabel(entry), target.USE(live), target.SUBI(target.X25, target.X25, 32), target.LDR(r.Reg(3), target.X25, 32))}
				},
				absent: func(marks) []asm.Instruction { return rows(target.LDR(code, arm64.Ctx, int16(jit.OffsetNatives))) },
			},
			{
				name:  "a closure call hands over its upvals",
				form:  ssa.FormClosure,
				shape: ssa.Shape{Captures: 1},
				site:  func(k marks, s *caller) { s.call = known(k) },
				want: func(marks) [][]asm.Instruction {
					return [][]asm.Instruction{rows(target.LDR(vr(3), vr(3), int16(jit.OffsetClosureUpvals)), target.STR(vr(3), arm64.Ctx, int16(jit.OffsetUpvals)))}
				},
			},
			{
				name: "register arguments travel in X0 and register results come back in it",
				site: func(k marks, s *caller) {
					s.call = known(k)
					s.call.Arguments, s.call.Registers = []types.Kind{types.KindI32}, []types.Kind{types.KindF64}
				},
				want: func(marks) [][]asm.Instruction {
					w0 := asm.NewPReg(target.X0.ID(), asm.RegTypeInt, asm.Width32)
					return [][]asm.Instruction{rows(target.MOV(w0, r.Reg(1)), target.BLR(code), target.USE(target.X0), target.DEF(target.X0), target.USE(live)), rows(target.FMOV(r.Reg(3), target.X0))}
				},
			},
			{
				name: "a scalar argument of a ref parameter travels as its boxed slot word",
				site: func(k marks, s *caller) {
					s.call = known(k)
					s.call.Arguments = []types.Kind{types.KindRef}
				},
				want: func(marks) [][]asm.Instruction {
					return [][]asm.Instruction{rows(target.LDR(target.X0, target.X25, 0), target.BLR(code))}
				},
			},
			{
				name: "a call that may suspend marks its pad and writes its rewind entry past the body",
				site: func(k marks, s *caller) {
					s.call = known(k)
					s.call.Point, s.call.Lent = point(k), []int{0}
				},
				want: func(k marks) [][]asm.Instruction {
					return [][]asm.Instruction{
						rows(target.BLR(code), target.MARK(k.pad)),
						rows(target.MARKImm(7), target.MARKImm(2)),
						rows(target.LDR(target.X16, target.X27, int16(jit.RecordEntry)), target.ADRLabel(target.LR, k.back), target.BR(target.X16)),
					}
				},
			},
			{
				name:   "a frame past the reach of an immediate is the interpreter's",
				site:   func(k marks, s *caller) { s.call = known(k); s.call.End = 512 },
				served: true,
			},
			{
				name: "a callee known by its signature alone is the interpreter's call",
				form: ssa.FormSignature,
				site: func(k marks, s *caller) { s.call = known(k) },
				want: func(k marks) [][]asm.Instruction {
					return [][]asm.Instruction{rows(target.STR(target.X16, target.X25, 32), target.BLabel(k.stub), target.LDR(r.Reg(3), target.X25, 32))}
				},
			},
			{
				name: "a RESUME of an unknown body is the interpreter's, which leaves every clause's values in slots",
				form: ssa.FormResume,
				site: func(k marks, s *caller) {
					s.resume = compile.Resume{Call: known(k), Clauses: []compile.Clause{{Values: []ssa.Value{6, 7}}}}
				},
				want: func(k marks) [][]asm.Instruction {
					return [][]asm.Instruction{rows(target.BLabel(k.stub), target.LDR(r.Reg(3), target.X25, 32), target.LDR(r.Reg(6), target.X25, 32), target.LDR(r.Reg(7), target.X25, 40))}
				},
			},
			{
				name: "a SUSPEND native code cannot write falls back",
				form: ssa.FormSuspend,
				site: func(k marks, s *caller) { s.suspend = compile.Suspend{Overflow: k.overflow} },
				want: func(k marks) [][]asm.Instruction { return [][]asm.Instruction{rows(target.BLabel(k.overflow))} },
			},
		} {
			t.Run(c.name, func(t *testing.T) {
				m, a := arm64.New(), asm.New(target.New())
				s := caller{regs: r, later: &[]func(){}}
				m.Prologue(a, s, layout, nil)
				k := marks{a.Label(), a.Label(), a.Label(), a.Label(), a.Label(), a.Label()}
				c.site(k, &s)
				op := ssa.Operation{Op: ssa.OpCall, Shape: c.shape}
				op.Shape.Form = c.form
				start := len(a.Rows())

				require.Equal(t, !c.served, lowers(m, a, op, s))
				for i := 0; i < len(*s.later); i++ {
					(*s.later)[i]()
				}

				got := a.Rows()[start:]
				if c.want != nil {
					ordered(t, got, c.want(k)...)
				}
				if c.absent != nil {
					for _, row := range c.absent(k) {
						require.NotContains(t, got, row)
					}
				}
			})
		}
	}

	// What it cannot encode or does not know stays with the interpreter.
	{
		r := regs{1: ssa.TypeRef, 2: ssa.TypeI32, 3: ssa.TypeI32, 4: ssa.TypeRef, 5: ssa.TypeF32, 6: ssa.TypeF32, 7: ssa.TypeF32, 8: ssa.TypeF64}
		wide := make([]ssa.Value, 4096)
		for i := range wide {
			wide[i] = 2
		}
		for _, c := range []struct {
			name   string
			op     ssa.Operation
			before []ssa.Operation
		}{
			{name: "a local past an immediate", op: ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Space: ssa.SpaceLocal, Index: 4096}, Results: []ssa.Value{2}}},
			{name: "an upval of a function without them", op: ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Space: ssa.SpaceUpval}, Args: []ssa.Value{2}}},
			{name: "a kind no cell holds", op: ssa.Operation{Op: ssa.OpGuardKind, Args: []ssa.Value{1}, Results: []ssa.Value{4}}},
			{name: "a shape native code does not know", op: ssa.Operation{Op: ssa.OpGuardShape, Args: []ssa.Value{1}, Shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindAny}, Results: []ssa.Value{4}}},
			{name: "a bound of an array without a view", op: ssa.Operation{Op: ssa.OpArrayBound, Args: []ssa.Value{2, 1}, Results: []ssa.Value{3}}},
			{name: "an array no guard proved", op: ssa.Operation{Op: ssa.OpArrayGet, Args: []ssa.Value{1, 2}, Results: []ssa.Value{3}}},
			{name: "an append without a shape", op: ssa.Operation{Op: ssa.OpExec, Code: instr.ARRAY_APPEND, Args: []ssa.Value{1, 2, 3}, Results: []ssa.Value{4}}},
			{name: "a struct no guard proved", op: ssa.Operation{Op: ssa.OpStructGet, Args: []ssa.Value{1, 2}, Results: []ssa.Value{3}}},
			{name: "a map no guard proved", op: ssa.Operation{Op: ssa.OpMapGet, Args: []ssa.Value{1, 2}, Results: []ssa.Value{3}}},
			{name: "a walker of an unknown form", op: ssa.Operation{Op: ssa.OpNext, Args: []ssa.Value{1}, Results: []ssa.Value{3, 4}}},
			{name: "a test of a scalar word", op: ssa.Operation{Op: ssa.OpRefTest, Args: []ssa.Value{2}, Shape: ssa.Shape{Form: ssa.FormAny}, Results: []ssa.Value{3}}},
			{name: "a cast to an unknown type", op: ssa.Operation{Op: ssa.OpRefCast, Args: []ssa.Value{1}, Shape: ssa.Shape{Form: ssa.FormClosure}, Results: []ssa.Value{4}}},
			{name: "an unordered float comparison", op: ssa.Operation{Op: ssa.OpFloatCmp, Cond: ssa.CondUEQ, Args: []ssa.Value{5, 6}, Results: []ssa.Value{3}}},
			{name: "an exec without a unit", op: ssa.Operation{Op: ssa.OpExec, Code: instr.STRING_CONCAT, Args: []ssa.Value{1, 1}, Results: []ssa.Value{4}}},
			{
				name:   "an append of more values than an immediate",
				before: []ssa.Operation{{Op: ssa.OpGuardShape, Args: []ssa.Value{1}, Shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindI32}, Results: []ssa.Value{4}}},
				op:     ssa.Operation{Op: ssa.OpExec, Code: instr.ARRAY_APPEND, Shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindI32}, Args: append(append([]ssa.Value{4}, wide...), 2), Results: []ssa.Value{4}},
			},
		} {
			t.Run(c.name, func(t *testing.T) {
				m, a := arm64.New(), asm.New(target.New())
				m.Prologue(a, r, compile.Layout{}, nil)
				for _, op := range c.before {
					require.True(t, lowers(m, a, op, r))
				}
				start := len(a.Rows())

				require.False(t, lowers(m, a, c.op, r))
				require.Empty(t, a.Rows()[start:], "a refused operation emits nothing")
			})
		}
	}

	// What an immediate field cannot hold is materialized.
	{
		r := regs{1: ssa.TypeRef, 2: ssa.TypeI32, 3: ssa.TypeI32, 4: ssa.TypeRef, 5: ssa.TypeF32, 6: ssa.TypeF32, 7: ssa.TypeF32}
		values := func(n int) []ssa.Value {
			out := make([]ssa.Value, n)
			for i := range out {
				out[i] = 2
			}
			return out
		}
		fields := make([]types.StructField, 4097)
		for i := range fields {
			fields[i] = types.NewStructField(types.TypeI32())
		}
		record := types.NewStructType(fields...)
		for _, c := range []struct {
			name   string
			word   uint64
			op     ssa.Operation
			before []ssa.Operation
			want   [][]asm.Instruction
		}{
			{
				name: "a negative constant compares by CMN",
				word: uint64(uint32(0xFFFFFFFF)),
				op:   ssa.Operation{Op: ssa.OpIntCmp, Cond: ssa.CondSLT, Args: []ssa.Value{2, 3}, Results: []ssa.Value{6}},
				want: [][]asm.Instruction{rows(target.CMNI(r.Reg(2), 1))},
			},
			{
				name: "an unsigned comparison of one loads it",
				word: uint64(uint32(0xFFFFFFFF)),
				op:   ssa.Operation{Op: ssa.OpIntCmp, Cond: ssa.CondULT, Args: []ssa.Value{2, 3}, Results: []ssa.Value{6}},
				want: [][]asm.Instruction{rows(target.CMP(r.Reg(2), r.Reg(3)))},
			},
			{
				name: "a float select",
				op:   ssa.Operation{Op: ssa.OpSelect, Args: []ssa.Value{5, 6, 2}, Results: []ssa.Value{7}},
				want: [][]asm.Instruction{rows(target.CMPI(r.Reg(2), 0), target.FCSEL(r.Reg(7), r.Reg(5), r.Reg(6), target.CondNE))},
			},
			{
				name: "a closure of more upvals than an immediate",
				op:   ssa.Operation{Op: ssa.OpGuardShape, Args: []ssa.Value{1}, Shape: ssa.Shape{Form: ssa.FormClosure, Captures: 4096}, Results: []ssa.Value{4}},
				want: [][]asm.Instruction{rows(target.LDI(target.X17, 4096), target.CMP(target.X16, target.X17), target.BCondLabel(target.CondCC, exit))},
			},
			{
				name: "a bin past an immediate offset",
				op:   ssa.Operation{Op: ssa.OpStructNewDefault, Shape: ssa.Shape{Form: ssa.FormStruct, Index: 1000}, Results: []ssa.Value{4}},
				want: [][]asm.Instruction{rows(target.LDI(target.X16, uint64(1000*jit.Sizes*int(jit.SizeofBin))), target.ADD(vr(1), vr(1), target.X16))},
			},
			{
				name: "a struct of more fields than an immediate",
				op:   ssa.Operation{Op: ssa.OpExec, Code: instr.STRUCT_NEW, Shape: ssa.Shape{Form: ssa.FormStruct}, Args: values(4097), Results: []ssa.Value{4}},
				want: [][]asm.Instruction{rows(target.LDI(vr(8), 4096), target.LSLI(vr(9), vr(8), 3))},
			},
			{
				name:   "a constant index past an immediate is checked in a register",
				word:   4096,
				before: []ssa.Operation{{Op: ssa.OpGuardShape, Args: []ssa.Value{1}, Shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindI32}, Results: []ssa.Value{4}}},
				op:     ssa.Operation{Op: ssa.OpArrayGet, Args: []ssa.Value{4, 3}, Results: []ssa.Value{2}},
				want:   [][]asm.Instruction{rows(target.BCondLabel(target.CondCS, exit))},
			},
			{
				name:   "a constant field past an immediate is addressed by register",
				word:   4096,
				before: []ssa.Operation{{Op: ssa.OpGuardShape, Args: []ssa.Value{1}, Shape: ssa.Shape{Form: ssa.FormStruct}, Results: []ssa.Value{4}}},
				op:     ssa.Operation{Op: ssa.OpStructGet, Args: []ssa.Value{4, 3}, Results: []ssa.Value{2}},
				want:   [][]asm.Instruction{rows(target.SXTW(vr(5), r.Reg(3)))},
			},
		} {
			t.Run(c.name, func(t *testing.T) {
				m, a := arm64.New(), asm.New(target.New())
				s := declared{Driver: known{Driver: r, words: map[ssa.Value]uint64{3: c.word}}, typ: record}
				m.Prologue(a, s, compile.Layout{}, nil)
				for _, op := range c.before {
					require.True(t, lowers(m, a, op, s))
				}
				start := len(a.Rows())

				require.True(t, lowers(m, a, c.op, s))

				ordered(t, a.Rows()[start:], c.want...)
			})
		}
	}

	type emit2 = func(dst, src asm.Reg) asm.Instruction
	type emit3 = func(dst, src1, src2 asm.Reg) asm.Instruction
	type test struct {
		name string
		regs regs
		// layout is the function shape the prologue before op starts.
		layout compile.Layout
		// guard, when set, lowers a shape guard first, unmeasured, so op's
		// own rows can assume it already ran.
		guard *ssa.Operation
		// slice, then bound, when set, lower after guard, unmeasured.
		slice, bound *ssa.Operation
		// consts are the values an OpConst defines, by word.
		consts map[ssa.Value]uint64
		// objects are the facts the module knows of constant references.
		objects map[ssa.Value]transform.Object
		op      ssa.Operation
		// fuse lowers op through a Driver that fuses its result into the
		// branch right after it.
		fuse  bool
		rows  []asm.Instruction
		lower bool
	}
	i32, i64, f32, f64 := ssa.TypeI32, ssa.TypeI64, ssa.TypeF32, ssa.TypeF64
	reg := func(typ ssa.Type, v ssa.Value) asm.VReg { return regs{v: typ}.Reg(v) }
	exec := func(op ssa.Op, cond ssa.Cond, args ...ssa.Value) ssa.Operation {
		return ssa.Operation{Op: op, Cond: cond, Args: args, Results: []ssa.Value{ssa.Value(len(args) + 1)}}
	}
	boxed := func(k types.Kind, rows ...asm.Instruction) []asm.Instruction {
		rows = append(rows, target.LDI(target.X17, types.Mark(k))...)
		return append(rows, target.ORR(target.X16, target.X16, target.X17))
	}
	// cell is the tail of a scalar ref.test or ref.cast: a word of no inline
	// match must refer to a heap cell of value's type, else it misses.
	cell := func(value types.Value, miss asm.Label) []asm.Instruction {
		rows := target.LDI(target.X17, types.Mark(types.KindRef)>>49)
		rows = append(rows, target.CMP(target.X16, target.X17), target.BCondLabel(target.CondNE, miss),
			target.SBFX(vr(1), reg(ssa.TypeRef, 1), 0, 32), target.LSLI(vr(1), vr(1), 4),
			target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
			target.ADD(vr(1), target.X16, vr(1)),
			target.LDR(target.X16, vr(1), 0))
		rows = append(rows, target.LDI(target.X17, uint64(jit.Itab(value)))...)
		return append(rows, target.CMP(target.X16, target.X17), target.BCondLabel(target.CondNE, miss))
	}
	// admit is a representation a reference type admits, as the machine reads
	// it: the itab, and the offset of the declared type, noType when none.
	type repr struct {
		itab uintptr
		typ  uintptr
	}
	const noType = ^uintptr(0)
	// chain is the rows that test the heap object of the reference operand
	// against each admit, ending in a branch to slow: the word's own tag first,
	// branching to miss unless it is a reference.
	chain := func(admits []repr, typ uintptr, miss, hit, slow asm.Label, next asm.Label) []asm.Instruction {
		rows := []asm.Instruction{target.LSRI(target.X16, reg(ssa.TypeRef, 1), 49)}
		rows = append(rows, target.LDI(target.X17, types.Mark(types.KindRef)>>49)...)
		rows = append(rows, target.CMP(target.X16, target.X17), target.BCondLabel(target.CondNE, miss),
			target.SBFX(vr(1), reg(ssa.TypeRef, 1), 0, 32), target.LSLI(vr(1), vr(1), 4),
			target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
			target.ADD(vr(1), target.X16, vr(1)),
			target.LDR(target.X16, vr(1), 0))
		for i, kind := range admits {
			rows = append(rows, target.LDI(target.X17, uint64(kind.itab))...)
			rows = append(rows, target.CMP(target.X16, target.X17), target.BCondLabel(target.CondNE, next+asm.Label(i)))
			if kind.typ == noType {
				rows = append(rows, target.BLabel(hit))
				continue
			}
			rows = append(rows, target.LDR(target.X16, vr(1), int16(jit.OffsetData)), target.LDR(target.X16, target.X16, int16(kind.typ)))
			rows = append(rows, target.LDI(target.X17, uint64(typ))...)
			rows = append(rows, target.CMP(target.X16, target.X17), target.BCondLabel(target.CondEQ, hit), target.BLabel(slow))
		}
		return rows
	}
	// reference is the rows of a type test of the reference operand into dst:
	// 1 on a hit, 0 on a miss, and, unless the itab decides, the interpreter's
	// serve, which resumes at done. next is the label of the first admit's
	// successor.
	reference := func(dst asm.Reg, admits []repr, typ uintptr, next, slow, done asm.Label, decisive bool) []asm.Instruction {
		hit, miss := asm.Label(2), asm.Label(3)
		end := slow
		if decisive {
			end = miss
		}
		rows := append(chain(admits, typ, miss, hit, slow, next), target.BLabel(end))
		return append(rows, target.LDI(dst, 1)[0], target.BLabel(done), target.LDI(dst, 0)[0])
	}
	// castRows is reference for a cast, which moves the word to dst on a hit
	// and traps on a miss.
	castRows := func(dst, src asm.Reg, admits []repr, typ uintptr, slow, done asm.Label) []asm.Instruction {
		hit, miss := asm.Label(2), asm.Label(3)
		rows := append(chain(admits, typ, miss, hit, slow, asm.Label(6)), target.BLabel(slow))
		return append(rows, target.MOV(dst, src), target.BLabel(done), target.BLabel(slow))
	}
	castStruct := ssa.Shape{Form: ssa.FormStruct, Elem: types.KindRef, Index: 3, Type: uintptr(unsafe.Pointer(types.NewStructType(types.NewStructField(types.TypeI32()))))}
	castMap := ssa.Shape{Form: ssa.FormMap, Key: types.KindI32, Elem: types.KindI32, Index: 3, Type: uintptr(unsafe.Pointer(types.NewMapType(types.TypeI32(), types.TypeI32())))}
	castFunc := ssa.Shape{Form: ssa.FormSignature, Elem: types.KindRef, Index: 3, Type: uintptr(unsafe.Pointer(&types.FunctionType{}))}
	castArray := ssa.Shape{Form: ssa.FormArray, Elem: types.KindRef, Index: 3, Type: uintptr(unsafe.Pointer(types.NewArrayType(types.TypeAny())))}
	local := func(i int) ssa.Slot { return ssa.Slot{Space: ssa.SpaceLocal, Index: i} }
	globals := asm.NewVReg(-2, asm.RegTypeInt, asm.Width64)
	old := asm.NewVReg(-3, asm.RegTypeInt, asm.Width64)
	word, prior := old, asm.NewVReg(-4, asm.RegTypeInt, asm.Width64)
	heap := asm.NewVReg(-2, asm.RegTypeInt, asm.Width64)
	counter := []asm.Instruction{
		target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetRC)),
		target.LSLI(target.X17, target.X17, 3),
		target.ADD(target.X16, target.X16, target.X17),
		target.LDR(target.X17, target.X16, 0),
	}

	// strcmp is the rows of the shared string comparison over the sizes and data
	// pointers size and ptr, with rest the byte count left: equality relations
	// leave early on unequal sizes; the flags are those of the first differing
	// word or byte, else of the sizes.
	strcmp := func(size, ptr [2]asm.VReg, rest asm.VReg, out, tail, step, words, bytes asm.Label, eq bool) []asm.Instruction {
		rows := []asm.Instruction{target.CMP(size[0], size[1])}
		if eq {
			rows = append(rows, target.BCondLabel(target.CondNE, out))
		}
		return append(rows,
			target.CSEL(rest, size[0], size[1], target.CondCC),
			target.CMP(ptr[0], ptr[1]), target.BCondLabel(target.CondEQ, tail),
			target.CMPI(rest, 8), target.BCondLabel(target.CondCC, bytes),
			target.LDR(target.X16, ptr[0], 0), target.LDR(target.X17, ptr[1], 0),
			target.CMP(target.X16, target.X17), target.BCondLabel(target.CondEQ, step),
			target.REV(target.X16, target.X16), target.REV(target.X17, target.X17),
			target.CMP(target.X16, target.X17), target.BLabel(out),
			target.ADDI(ptr[0], ptr[0], 8), target.ADDI(ptr[1], ptr[1], 8),
			target.SUBI(rest, rest, 8), target.BLabel(words),
			target.CBZLabel(rest, tail),
			target.LDRB(target.X16, ptr[0], 0), target.LDRB(target.X17, ptr[1], 0),
			target.CMP(target.X16, target.X17), target.BCondLabel(target.CondNE, out),
			target.ADDI(ptr[0], ptr[0], 1), target.ADDI(ptr[1], ptr[1], 1),
			target.SUBI(rest, rest, 1), target.BLabel(bytes),
			target.CMP(size[0], size[1]),
		)
	}
	// text is the rows that check a ref is a String, branching to miss when it is
	// not, and load the String's data pointer and size through the registers addr
	// (its heap slot), data, size, and ptr.
	text := func(ref asm.Reg, addr, data, size, ptr asm.VReg, miss asm.Label) []asm.Instruction {
		rows := []asm.Instruction{
			target.SBFX(addr, ref, 0, 32), target.LSLI(addr, addr, 4),
			target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
			target.ADD(addr, target.X16, addr),
			target.LDR(target.X16, addr, 0),
		}
		rows = append(rows, target.LDI(target.X17, uint64(jit.Itab(types.String(""))))...)
		return append(rows,
			target.CMP(target.X16, target.X17), target.BCondLabel(target.CondNE, miss),
			target.LDR(data, addr, int16(jit.OffsetData)),
			target.LDR(size, data, int16(jit.OffsetStringLen)),
			target.LDR(ptr, data, 0),
		)
	}
	// stringCompare is the rows the six string relations lower to: cond reads
	// the flags of the comparison.
	stringCompare := func(cond uint8, eq bool) []asm.Instruction {
		const out, tail, step, words, bytes = 2, 3, 4, 5, 6
		var rows []asm.Instruction
		for i, addr := range []int{1, 5} {
			rows = append(rows, text(reg(ssa.TypeRef, ssa.Value(i+1)), vr(addr), vr(addr+1), vr(addr+2), vr(addr+3), exit)...)
		}
		rows = append(rows, strcmp([2]asm.VReg{vr(3), vr(7)}, [2]asm.VReg{vr(4), vr(8)}, vr(9), out, tail, step, words, bytes, eq)...)
		return append(rows, target.CSET(reg(ssa.TypeI1, 3), cond))
	}
	binIndex, farIndex := 3, 5000
	var tests []test
	for _, c := range []struct {
		op   ssa.Op
		cond ssa.Cond
		typ  ssa.Type
		emit emit3
	}{
		{ssa.OpIntAdd, 0, i32, target.ADD}, {ssa.OpIntSub, 0, i32, target.SUB}, {ssa.OpIntMul, 0, i32, target.MUL},
		{ssa.OpIntAnd, 0, i32, target.AND}, {ssa.OpIntOr, 0, i32, target.ORR}, {ssa.OpIntXor, 0, i32, target.EOR},
		{ssa.OpIntShl, 0, i32, target.LSL}, {ssa.OpIntAShr, 0, i32, target.ASR}, {ssa.OpIntLShr, 0, i32, target.LSR},
		{ssa.OpIntRotr, 0, i32, target.ROR},
		{ssa.OpIntAdd, 0, i64, target.ADD}, {ssa.OpIntSub, 0, i64, target.SUB}, {ssa.OpIntMul, 0, i64, target.MUL},
		{ssa.OpIntAnd, 0, i64, target.AND}, {ssa.OpIntOr, 0, i64, target.ORR}, {ssa.OpIntXor, 0, i64, target.EOR},
		{ssa.OpIntShl, 0, i64, target.LSL}, {ssa.OpIntAShr, 0, i64, target.ASR}, {ssa.OpIntLShr, 0, i64, target.LSR},
		{ssa.OpIntRotr, 0, i64, target.ROR},
		{ssa.OpFloatAdd, 0, f32, target.FADD}, {ssa.OpFloatSub, 0, f32, target.FSUB}, {ssa.OpFloatMul, 0, f32, target.FMUL},
		{ssa.OpFloatMin, 0, f32, target.FMIN}, {ssa.OpFloatMax, 0, f32, target.FMAX},
		{ssa.OpFloatAdd, 0, f64, target.FADD}, {ssa.OpFloatSub, 0, f64, target.FSUB}, {ssa.OpFloatMul, 0, f64, target.FMUL},
	} {
		tests = append(tests, test{
			name: c.op.String() + " " + c.cond.String(),
			regs: regs{1: c.typ, 2: c.typ, 3: c.typ},
			op:   exec(c.op, c.cond, 1, 2),
			rows: []asm.Instruction{c.emit(reg(c.typ, 3), reg(c.typ, 1), reg(c.typ, 2))}, lower: true,
		})
	}
	for _, c := range []struct {
		op    ssa.Op
		emit  emit3
		limit uint64
	}{{ssa.OpFloatMin, target.FMIN, 0xFFF0 << 48}, {ssa.OpFloatMax, target.FMAX, 0x7FF0 << 48}} {
		x, y, dst := reg(f64, 1), reg(f64, 2), reg(f64, 3)
		tests = append(tests, test{
			name: c.op.String() + " of doubles, whose infinity wins over a NaN",
			regs: regs{1: f64, 2: f64, 3: f64},
			op:   exec(c.op, 0, 1, 2),
			rows: rows(
				c.emit(dst, x, y), target.FCMP(dst, dst), target.BCondLabel(target.CondVC, 2),
				target.LDI(target.X16, c.limit),
				target.FMOV(target.X17, x), target.CMP(target.X17, target.X16), target.FCSEL(dst, x, dst, target.CondEQ),
				target.FMOV(target.X17, y), target.CMP(target.X17, target.X16), target.FCSEL(dst, y, dst, target.CondEQ),
			), lower: true,
		})
	}
	for _, c := range []struct {
		op   ssa.Op
		cond ssa.Cond
		typ  ssa.Type
		flag uint8
	}{
		{ssa.OpIntCmp, ssa.CondEQ, i32, target.CondEQ}, {ssa.OpIntCmp, ssa.CondNE, i32, target.CondNE},
		{ssa.OpIntCmp, ssa.CondSLT, i32, target.CondLT}, {ssa.OpIntCmp, ssa.CondULT, i32, target.CondCC},
		{ssa.OpIntCmp, ssa.CondSGT, i32, target.CondGT}, {ssa.OpIntCmp, ssa.CondUGT, i32, target.CondHI},
		{ssa.OpIntCmp, ssa.CondSLE, i32, target.CondLE}, {ssa.OpIntCmp, ssa.CondULE, i32, target.CondLS},
		{ssa.OpIntCmp, ssa.CondSGE, i32, target.CondGE}, {ssa.OpIntCmp, ssa.CondUGE, i32, target.CondCS},
		{ssa.OpIntCmp, ssa.CondEQ, i64, target.CondEQ}, {ssa.OpIntCmp, ssa.CondNE, i64, target.CondNE},
		{ssa.OpIntCmp, ssa.CondSLT, i64, target.CondLT}, {ssa.OpIntCmp, ssa.CondULT, i64, target.CondCC},
		{ssa.OpIntCmp, ssa.CondSGT, i64, target.CondGT}, {ssa.OpIntCmp, ssa.CondUGT, i64, target.CondHI},
		{ssa.OpIntCmp, ssa.CondSLE, i64, target.CondLE}, {ssa.OpIntCmp, ssa.CondULE, i64, target.CondLS},
		{ssa.OpIntCmp, ssa.CondSGE, i64, target.CondGE}, {ssa.OpIntCmp, ssa.CondUGE, i64, target.CondCS},
	} {
		tests = append(tests, test{
			name: c.op.String() + " " + c.cond.String(),
			regs: regs{1: c.typ, 2: c.typ, 3: ssa.TypeI1},
			op:   exec(c.op, c.cond, 1, 2),
			rows: []asm.Instruction{target.CMP(reg(c.typ, 1), reg(c.typ, 2)), target.CSET(reg(ssa.TypeI1, 3), c.flag)}, lower: true,
		})
	}
	for _, c := range []struct {
		op   ssa.Op
		cond ssa.Cond
		typ  ssa.Type
		flag uint8
	}{
		{ssa.OpFloatCmp, ssa.CondOEQ, f32, target.CondEQ}, {ssa.OpFloatCmp, ssa.CondUNE, f32, target.CondNE},
		{ssa.OpFloatCmp, ssa.CondOLT, f32, target.CondMI}, {ssa.OpFloatCmp, ssa.CondOGT, f32, target.CondGT},
		{ssa.OpFloatCmp, ssa.CondOLE, f32, target.CondLS}, {ssa.OpFloatCmp, ssa.CondOGE, f32, target.CondGE},
		{ssa.OpFloatCmp, ssa.CondOEQ, f64, target.CondEQ}, {ssa.OpFloatCmp, ssa.CondUNE, f64, target.CondNE},
		{ssa.OpFloatCmp, ssa.CondOLT, f64, target.CondMI}, {ssa.OpFloatCmp, ssa.CondOGT, f64, target.CondGT},
		{ssa.OpFloatCmp, ssa.CondOLE, f64, target.CondLS}, {ssa.OpFloatCmp, ssa.CondOGE, f64, target.CondGE},
	} {
		tests = append(tests, test{
			name: c.op.String() + " " + c.cond.String(),
			regs: regs{1: c.typ, 2: c.typ, 3: ssa.TypeI1},
			op:   exec(c.op, c.cond, 1, 2),
			rows: []asm.Instruction{target.FCMP(reg(c.typ, 1), reg(c.typ, 2)), target.CSET(reg(ssa.TypeI1, 3), c.flag)}, lower: true,
		})
	}
	for _, c := range []struct {
		op       ssa.Op
		cond     ssa.Cond
		from, to ssa.Type
		emit     emit2
	}{
		{ssa.OpIntSExt8, 0, i32, i32, target.SXTB}, {ssa.OpIntSExt16, 0, i32, i32, target.SXTH},
		{ssa.OpIntClz, 0, i32, i32, target.CLZ}, {ssa.OpIntClz, 0, i64, i64, target.CLZ},
		{ssa.OpIntSExt8, 0, i64, i64, target.SXTB}, {ssa.OpIntSExt16, 0, i64, i64, target.SXTH},
		{ssa.OpIntSExt32, 0, i64, i64, target.SXTW},
		{ssa.OpFloatAbs, 0, f32, f32, target.FABS}, {ssa.OpFloatNeg, 0, f32, f32, target.FNEG}, {ssa.OpFloatSqrt, 0, f32, f32, target.FSQRT},
		{ssa.OpFloatCeil, 0, f32, f32, target.FRINTP}, {ssa.OpFloatFloor, 0, f32, f32, target.FRINTM},
		{ssa.OpFloatTrunc, 0, f32, f32, target.FRINTZ}, {ssa.OpFloatNearest, 0, f32, f32, target.FRINTN},
		{ssa.OpFloatAbs, 0, f64, f64, target.FABS}, {ssa.OpFloatSqrt, 0, f64, f64, target.FSQRT},
		{ssa.OpFloatCeil, 0, f64, f64, target.FRINTP}, {ssa.OpFloatFloor, 0, f64, f64, target.FRINTM},
		{ssa.OpFloatTrunc, 0, f64, f64, target.FRINTZ}, {ssa.OpFloatNearest, 0, f64, f64, target.FRINTN},
		{ssa.OpIntSExt, 0, i32, i64, target.SXTW}, {ssa.OpIntZExt, 0, i32, i64, target.UXTW},
		{ssa.OpIntWrap, 0, i64, i32, target.MOVW},
		{ssa.OpIntSIToFP, 0, i32, f32, target.SCVTF}, {ssa.OpIntUIToFP, 0, i32, f32, target.UCVTF},
		{ssa.OpIntSIToFP, 0, i32, f64, target.SCVTF}, {ssa.OpIntUIToFP, 0, i32, f64, target.UCVTF},
		{ssa.OpIntSIToFP, 0, i64, f32, target.SCVTF}, {ssa.OpIntUIToFP, 0, i64, f32, target.UCVTF},
		{ssa.OpIntSIToFP, 0, i64, f64, target.SCVTF}, {ssa.OpIntUIToFP, 0, i64, f64, target.UCVTF},
		{ssa.OpFloatFPToSISat, 0, f32, i32, target.FCVTZS}, {ssa.OpFloatFPToUISat, 0, f32, i32, target.FCVTZU},
		{ssa.OpFloatFPToSISat, 0, f32, i64, target.FCVTZS}, {ssa.OpFloatFPToUISat, 0, f32, i64, target.FCVTZU},
		{ssa.OpFloatFPToSISat, 0, f64, i32, target.FCVTZS}, {ssa.OpFloatFPToUISat, 0, f64, i32, target.FCVTZU},
		{ssa.OpFloatFPToSISat, 0, f64, i64, target.FCVTZS}, {ssa.OpFloatFPToUISat, 0, f64, i64, target.FCVTZU},
		{ssa.OpFloatFPExt, 0, f32, f64, target.FCVT},
		{ssa.OpIntBitcast, 0, f32, i32, target.FMOV}, {ssa.OpFloatBitcast, 0, i32, f32, target.FMOV},
		{ssa.OpFloatBitcast, 0, i64, f64, target.FMOV},
	} {
		tests = append(tests, test{
			name: c.op.String() + " " + c.cond.String(),
			regs: regs{1: c.from, 2: c.to},
			op:   exec(c.op, c.cond, 1),
			rows: []asm.Instruction{c.emit(reg(c.to, 2), reg(c.from, 1))}, lower: true,
		})
	}
	tests = append(tests,
		test{
			name: "float.neg f64 negates a positive NaN as BoxedNaN",
			regs: regs{1: f64, 2: f64},
			op:   exec(ssa.OpFloatNeg, 0, 1),
			rows: slices.Concat([]asm.Instruction{target.FMOV(target.X16, reg(f64, 1))}, canonical(target.X16),
				[]asm.Instruction{target.EORI(target.X16, target.X16, 1<<63), target.FMOV(reg(f64, 2), target.X16)}), lower: true,
		},
		test{
			name: "float.fptrunc narrows a positive NaN as BoxedNaN",
			regs: regs{1: f64, 2: f32},
			op:   exec(ssa.OpFloatFPTrunc, 0, 1),
			rows: slices.Concat(
				[]asm.Instruction{target.FCVT(reg(f32, 2), reg(f64, 1)), target.FMOV(target.X16, reg(f64, 1))},
				target.LDI(target.X17, uint64(types.BoxedNaN)-1),
				[]asm.Instruction{target.CMP(target.X16, target.X17), target.FMOV(target.W16, reg(f32, 2))},
				target.LDI(target.X17, uint64(math.Float32bits(float32(math.Float64frombits(uint64(types.BoxedNaN)))))),
				[]asm.Instruction{target.CSEL(target.W16, target.W17, target.W16, target.CondGT), target.FMOV(reg(f32, 2), target.W16)},
			), lower: true,
		},
		test{
			name: "int.bitcast f64 reads a positive NaN as BoxedNaN",
			regs: regs{1: f64, 2: i64},
			op:   exec(ssa.OpIntBitcast, 0, 1),
			rows: slices.Concat([]asm.Instruction{target.FMOV(reg(i64, 2), reg(f64, 1))}, canonical(reg(i64, 2))), lower: true,
		},
	)
	overflowing := func(op ssa.Op) ssa.Operation {
		return ssa.Operation{Op: op, Args: []ssa.Value{1, 2}, Results: []ssa.Value{3, 4}}
	}
	for _, typ := range []ssa.Type{i32, i64} {
		x, y, dst, flag := reg(typ, 1), reg(typ, 2), reg(typ, 3), reg(ssa.TypeI1, 4)
		signedProduct := []asm.Instruction{
			target.SMULH(target.X16, x, y), target.MUL(dst, x, y), target.ASRI(target.X17, dst, 63),
			target.CMP(target.X16, target.X17), target.CSET(flag, target.CondNE),
		}
		unsignedProduct := []asm.Instruction{
			target.UMULH(target.X16, x, y), target.MUL(dst, x, y), target.CMPI(target.X16, 0), target.CSET(flag, target.CondNE),
		}
		if typ == i32 {
			signedProduct = []asm.Instruction{
				target.SMULL(target.X16, x, y), target.SXTW(target.X17, target.W16),
				target.CMP(target.X16, target.X17), target.MOVW(dst, target.X16), target.CSET(flag, target.CondNE),
			}
			unsignedProduct = []asm.Instruction{
				target.UMULL(target.X16, x, y), target.UXTW(target.X17, target.W16),
				target.CMP(target.X16, target.X17), target.MOVW(dst, target.X16), target.CSET(flag, target.CondNE),
			}
		}
		for _, c := range []struct {
			op   ssa.Op
			rows []asm.Instruction
		}{
			{ssa.OpIntSAddOvf, []asm.Instruction{target.ADDS(dst, x, y), target.CSET(flag, target.CondVS)}},
			{ssa.OpIntSSubOvf, []asm.Instruction{target.SUBS(dst, x, y), target.CSET(flag, target.CondVS)}},
			{ssa.OpIntSMulOvf, signedProduct},
			{ssa.OpIntUAddOvf, []asm.Instruction{target.ADDS(dst, x, y), target.CSET(flag, target.CondCS)}},
			{ssa.OpIntUSubOvf, []asm.Instruction{target.SUBS(dst, x, y), target.CSET(flag, target.CondCC)}},
			{ssa.OpIntUMulOvf, unsignedProduct},
		} {
			tests = append(tests, test{
				name: c.op.String() + " " + typ.String(),
				regs: regs{1: typ, 2: typ, 3: typ, 4: ssa.TypeI1},
				op:   overflowing(c.op),
				rows: c.rows, lower: true,
			})
		}
	}
	for _, typ := range []ssa.Type{i32, i64} {
		tests = append(tests, test{
			name:   "int.cmp eq with zero " + typ.String(),
			regs:   regs{1: typ, 2: typ, 3: ssa.TypeI1},
			consts: map[ssa.Value]uint64{2: 0},
			op:     exec(ssa.OpIntCmp, ssa.CondEQ, 1, 2),
			rows:   []asm.Instruction{target.CMPI(reg(typ, 1), 0), target.CSET(reg(ssa.TypeI1, 3), target.CondEQ)}, lower: true,
		})
	}

	// immediates are add, sub and compare rows over a constant operand: the
	// constant becomes an immediate only when it fits imm12 at the op's width.
	for _, c := range []struct {
		name string
		typ  ssa.Type
		word uint64
		// code is the opcode lowered, with the constant second unless first.
		op    ssa.Op
		cond  ssa.Cond
		first bool
		fuse  bool
		rows  func(x, y asm.VReg) []asm.Instruction
	}{
		{"i32.add 7", i32, 7, ssa.OpIntAdd, 0, false, false, func(x, y asm.VReg) []asm.Instruction { return []asm.Instruction{target.ADDI(reg(i32, 3), x, 7)} }},
		{"i32.add 0", i32, 0, ssa.OpIntAdd, 0, false, false, func(x, y asm.VReg) []asm.Instruction { return []asm.Instruction{target.ADDI(reg(i32, 3), x, 0)} }},
		{"i32.add 4095", i32, 4095, ssa.OpIntAdd, 0, false, false, func(x, y asm.VReg) []asm.Instruction { return []asm.Instruction{target.ADDI(reg(i32, 3), x, 4095)} }},
		{"i32.add 4096", i32, 4096, ssa.OpIntAdd, 0, false, false, func(x, y asm.VReg) []asm.Instruction { return []asm.Instruction{target.ADD(reg(i32, 3), x, y)} }},
		{"i32.add 1<<20", i32, 1 << 20, ssa.OpIntAdd, 0, false, false, func(x, y asm.VReg) []asm.Instruction { return []asm.Instruction{target.ADD(reg(i32, 3), x, y)} }},
		{"i32.add -1 wraps at 32 bits", i32, 0xFFFFFFFF, ssa.OpIntAdd, 0, false, false, func(x, y asm.VReg) []asm.Instruction { return []asm.Instruction{target.SUBI(reg(i32, 3), x, 1)} }},
		{"i32.add -4095", i32, 0xFFFFF001, ssa.OpIntAdd, 0, false, false, func(x, y asm.VReg) []asm.Instruction { return []asm.Instruction{target.SUBI(reg(i32, 3), x, 4095)} }},
		{"i32.add -4096", i32, 0xFFFFF000, ssa.OpIntAdd, 0, false, false, func(x, y asm.VReg) []asm.Instruction { return []asm.Instruction{target.ADD(reg(i32, 3), x, y)} }},
		{"i32.add first", i32, 7, ssa.OpIntAdd, 0, true, false, func(x, y asm.VReg) []asm.Instruction { return []asm.Instruction{target.ADDI(reg(i32, 3), y, 7)} }},
		{"i32.sub 7", i32, 7, ssa.OpIntSub, 0, false, false, func(x, y asm.VReg) []asm.Instruction { return []asm.Instruction{target.SUBI(reg(i32, 3), x, 7)} }},
		{"i32.sub -1 wraps at 32 bits", i32, 0xFFFFFFFF, ssa.OpIntSub, 0, false, false, func(x, y asm.VReg) []asm.Instruction { return []asm.Instruction{target.ADDI(reg(i32, 3), x, 1)} }},
		{"i32.sub 4096", i32, 4096, ssa.OpIntSub, 0, false, false, func(x, y asm.VReg) []asm.Instruction { return []asm.Instruction{target.SUB(reg(i32, 3), x, y)} }},
		{"i32.sub first", i32, 7, ssa.OpIntSub, 0, true, false, func(x, y asm.VReg) []asm.Instruction { return []asm.Instruction{target.SUB(reg(i32, 3), x, y)} }},
		{"i64.add 4095", i64, 4095, ssa.OpIntAdd, 0, false, false, func(x, y asm.VReg) []asm.Instruction { return []asm.Instruction{target.ADDI(reg(i64, 3), x, 4095)} }},
		{"i64.add 4096", i64, 4096, ssa.OpIntAdd, 0, false, false, func(x, y asm.VReg) []asm.Instruction { return []asm.Instruction{target.ADD(reg(i64, 3), x, y)} }},
		{"i64.add 0xFFFFFFFF is not -1", i64, 0xFFFFFFFF, ssa.OpIntAdd, 0, false, false, func(x, y asm.VReg) []asm.Instruction { return []asm.Instruction{target.ADD(reg(i64, 3), x, y)} }},
		{"i64.add -1", i64, math.MaxUint64, ssa.OpIntAdd, 0, false, false, func(x, y asm.VReg) []asm.Instruction { return []asm.Instruction{target.SUBI(reg(i64, 3), x, 1)} }},
		{"i64.sub -4095", i64, 0xFFFFFFFFFFFFF001, ssa.OpIntSub, 0, false, false, func(x, y asm.VReg) []asm.Instruction { return []asm.Instruction{target.ADDI(reg(i64, 3), x, 4095)} }},
		{"i64.sub -4096", i64, 0xFFFFFFFFFFFFF000, ssa.OpIntSub, 0, false, false, func(x, y asm.VReg) []asm.Instruction { return []asm.Instruction{target.SUB(reg(i64, 3), x, y)} }},
		{"i64.add first", i64, 1 << 20, ssa.OpIntAdd, 0, true, false, func(x, y asm.VReg) []asm.Instruction { return []asm.Instruction{target.ADD(reg(i64, 3), x, y)} }},
		{"i32.lt_s 2", i32, 2, ssa.OpIntCmp, ssa.CondSLT, false, false, func(x, y asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.CMPI(x, 2), target.CSET(reg(ssa.TypeI1, 3), target.CondLT)}
		}},
		{"i32.lt_s 0", i32, 0, ssa.OpIntCmp, ssa.CondSLT, false, false, func(x, y asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.CMPI(x, 0), target.CSET(reg(ssa.TypeI1, 3), target.CondLT)}
		}},
		{"i32.lt_s 4095", i32, 4095, ssa.OpIntCmp, ssa.CondSLT, false, false, func(x, y asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.CMPI(x, 4095), target.CSET(reg(ssa.TypeI1, 3), target.CondLT)}
		}},
		{"i32.lt_s 4096", i32, 4096, ssa.OpIntCmp, ssa.CondSLT, false, false, func(x, y asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.CMP(x, y), target.CSET(reg(ssa.TypeI1, 3), target.CondLT)}
		}},
		{"i32.lt_s 1<<20", i32, 1 << 20, ssa.OpIntCmp, ssa.CondSLT, false, false, func(x, y asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.CMP(x, y), target.CSET(reg(ssa.TypeI1, 3), target.CondLT)}
		}},
		{"i32.lt_s -1 wraps at 32 bits", i32, 0xFFFFFFFF, ssa.OpIntCmp, ssa.CondSLT, false, false, func(x, y asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.CMNI(x, 1), target.CSET(reg(ssa.TypeI1, 3), target.CondLT)}
		}},
		{"i32.ge_s -4095", i32, 0xFFFFF001, ssa.OpIntCmp, ssa.CondSGE, false, false, func(x, y asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.CMNI(x, 4095), target.CSET(reg(ssa.TypeI1, 3), target.CondGE)}
		}},
		{"i32.lt_s -4096", i32, 0xFFFFF000, ssa.OpIntCmp, ssa.CondSLT, false, false, func(x, y asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.CMP(x, y), target.CSET(reg(ssa.TypeI1, 3), target.CondLT)}
		}},
		{"i32.eq -1", i32, 0xFFFFFFFF, ssa.OpIntCmp, ssa.CondEQ, false, false, func(x, y asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.CMNI(x, 1), target.CSET(reg(ssa.TypeI1, 3), target.CondEQ)}
		}},
		{"i32.lt_u 2", i32, 2, ssa.OpIntCmp, ssa.CondULT, false, false, func(x, y asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.CMPI(x, 2), target.CSET(reg(ssa.TypeI1, 3), target.CondCC)}
		}},
		{"i32.lt_u -1 stays a register compare", i32, 0xFFFFFFFF, ssa.OpIntCmp, ssa.CondULT, false, false, func(x, y asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.CMP(x, y), target.CSET(reg(ssa.TypeI1, 3), target.CondCC)}
		}},
		{"i32.ge_u -1 stays a register compare", i32, 0xFFFFFFFF, ssa.OpIntCmp, ssa.CondUGE, false, false, func(x, y asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.CMP(x, y), target.CSET(reg(ssa.TypeI1, 3), target.CondCS)}
		}},
		{"i32.lt_s first", i32, 2, ssa.OpIntCmp, ssa.CondSLT, true, false, func(x, y asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.CMP(x, y), target.CSET(reg(ssa.TypeI1, 3), target.CondLT)}
		}},
		{"i64.gt_s 4095", i64, 4095, ssa.OpIntCmp, ssa.CondSGT, false, false, func(x, y asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.CMPI(x, 4095), target.CSET(reg(ssa.TypeI1, 3), target.CondGT)}
		}},
		{"i64.gt_s 0xFFFFFFFF is not -1", i64, 0xFFFFFFFF, ssa.OpIntCmp, ssa.CondSGT, false, false, func(x, y asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.CMP(x, y), target.CSET(reg(ssa.TypeI1, 3), target.CondGT)}
		}},
		{"i64.le_s -1", i64, math.MaxUint64, ssa.OpIntCmp, ssa.CondSLE, false, false, func(x, y asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.CMNI(x, 1), target.CSET(reg(ssa.TypeI1, 3), target.CondLE)}
		}},
		{"i64.ne -4096", i64, 0xFFFFFFFFFFFFF000, ssa.OpIntCmp, ssa.CondNE, false, false, func(x, y asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.CMP(x, y), target.CSET(reg(ssa.TypeI1, 3), target.CondNE)}
		}},
		{"i64.gt_u -1 stays a register compare", i64, math.MaxUint64, ssa.OpIntCmp, ssa.CondUGT, false, false, func(x, y asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.CMP(x, y), target.CSET(reg(ssa.TypeI1, 3), target.CondHI)}
		}},
		{"i64.le_u 9", i64, 9, ssa.OpIntCmp, ssa.CondULE, false, false, func(x, y asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.CMPI(x, 9), target.CSET(reg(ssa.TypeI1, 3), target.CondLS)}
		}},
		{"ref.ne null", ssa.TypeRef, uint64(types.BoxedNull), ssa.OpRefCmp, ssa.CondNE, false, false, func(x, y asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.CMP(x, y), target.CSET(reg(ssa.TypeI1, 3), target.CondNE)}
		}},
		{"i32.lt_s 2 fused", i32, 2, ssa.OpIntCmp, ssa.CondSLT, false, true, func(x, y asm.VReg) []asm.Instruction { return []asm.Instruction{target.CMPI(x, 2)} }},
		{"i32.lt_s -1 fused", i32, 0xFFFFFFFF, ssa.OpIntCmp, ssa.CondSLT, false, true, func(x, y asm.VReg) []asm.Instruction { return []asm.Instruction{target.CMNI(x, 1)} }},
	} {
		// The constant is the second operand, or the first; add and sub
		// keep their operand type, a comparison yields i1.
		operand, result := ssa.Value(2), ssa.TypeI1
		if c.first {
			operand = 1
		}
		if slices.Contains([]ssa.Op{ssa.OpIntAdd, ssa.OpIntSub}, c.op) {
			result = c.typ
		}
		tests = append(tests, test{
			name:   c.name + " immediate",
			regs:   regs{1: c.typ, 2: c.typ, 3: result},
			consts: map[ssa.Value]uint64{operand: c.word},
			op:     exec(c.op, c.cond, 1, 2), fuse: c.fuse,
			rows: c.rows(reg(c.typ, 1), reg(c.typ, 2)), lower: true,
		})
	}

	x := func(v ssa.Value) asm.VReg { return reg(i64, v) }
	w := func(v ssa.Value) asm.VReg { return reg(i32, v) }
	tests = append(tests, []test{
		{
			name: "i32.lt_s leaves a fused condition in the flags",
			regs: regs{1: i32, 2: i32, 3: ssa.TypeI1},
			op:   exec(ssa.OpIntCmp, ssa.CondSLT, 1, 2), fuse: true,
			rows: []asm.Instruction{target.CMP(reg(i32, 1), reg(i32, 2))}, lower: true,
		},
		{
			name: "f64.le leaves a fused condition in the flags",
			regs: regs{1: f64, 2: f64, 3: ssa.TypeI1},
			op:   exec(ssa.OpFloatCmp, ssa.CondOLE, 1, 2), fuse: true,
			rows: []asm.Instruction{target.FCMP(reg(f64, 1), reg(f64, 2))}, lower: true,
		},
		{
			name:   "i64.eqz leaves a fused condition in the flags",
			regs:   regs{1: i64, 2: i64, 3: ssa.TypeI1},
			consts: map[ssa.Value]uint64{2: 0},
			op:     exec(ssa.OpIntCmp, ssa.CondEQ, 1, 2), fuse: true,
			rows: []asm.Instruction{target.CMPI(reg(i64, 1), 0)}, lower: true,
		},
		{
			name: "i64.div_s fails on a zero divisor",
			regs: regs{1: i64, 2: i64, 3: i64},
			op:   exec(ssa.OpIntSDiv, 0, 1, 2),
			rows: []asm.Instruction{target.CBZLabel(x(2), exit), target.SDIV(x(3), x(1), x(2))}, lower: true,
		},
		{
			name: "i32.div_u fails on a zero divisor",
			regs: regs{1: i32, 2: i32, 3: i32},
			op:   exec(ssa.OpIntUDiv, 0, 1, 2),
			rows: []asm.Instruction{target.CBZLabel(w(2), exit), target.UDIV(w(3), w(1), w(2))}, lower: true,
		},
		{
			name: "i32.rem_u subtracts the quotient",
			regs: regs{1: i32, 2: i32, 3: i32},
			op:   exec(ssa.OpIntURem, 0, 1, 2),
			rows: []asm.Instruction{
				target.CBZLabel(w(2), exit), target.UDIV(target.W16, w(1), w(2)), target.MSUB(w(3), target.W16, w(2), w(1)),
			}, lower: true,
		},
		{
			name: "f32.div fails on a zero divisor of either sign",
			regs: regs{1: f32, 2: f32, 3: f32},
			op:   exec(ssa.OpFloatDiv, 0, 1, 2),
			rows: []asm.Instruction{target.FMOV(target.W16, reg(f32, 2)), target.LSLI(target.W16, target.W16, 1), target.CBZLabel(target.W16, exit), target.FDIV(reg(f32, 3), reg(f32, 1), reg(f32, 2))}, lower: true,
		},
		{
			name:   "f64.div by a constant other than zero needs no test",
			regs:   regs{1: f64, 2: f64, 3: f64},
			op:     exec(ssa.OpFloatDiv, 0, 1, 2),
			consts: map[ssa.Value]uint64{2: math.Float64bits(2)},
			rows:   []asm.Instruction{target.FDIV(reg(f64, 3), reg(f64, 1), reg(f64, 2))}, lower: true,
		},
		{
			name: "i64.rem_s subtracts the quotient",
			regs: regs{1: i64, 2: i64, 3: i64},
			op:   exec(ssa.OpIntSRem, 0, 1, 2),
			rows: []asm.Instruction{
				target.CBZLabel(x(2), exit), target.SDIV(target.X16, x(1), x(2)), target.MSUB(x(3), target.X16, x(2), x(1)),
			}, lower: true,
		},
		{
			name: "select takes the first operand on a nonzero condition",
			regs: regs{1: i64, 2: i64, 3: i32, 4: i64},
			op:   exec(ssa.OpSelect, 0, 1, 2, 3),
			rows: []asm.Instruction{target.CMPI(w(3), 0), target.CSEL(x(4), x(1), x(2), target.CondNE)}, lower: true,
		},
		{
			name: "select chooses between float registers",
			regs: regs{1: f64, 2: f64, 3: i32, 4: f64},
			op:   exec(ssa.OpSelect, 0, 1, 2, 3),
			rows: []asm.Instruction{target.CMPI(w(3), 0), target.FCSEL(reg(f64, 4), reg(f64, 1), reg(f64, 2), target.CondNE)}, lower: true,
		},
		{
			name: "const i1 is its truth value",
			regs: regs{1: ssa.TypeI1},
			op:   ssa.Operation{Op: ssa.OpConst, Const: 1, Results: []ssa.Value{1}},
			rows: target.LDI(w(1), 1), lower: true,
		},
		{
			name: "const i8 is its sign-extended lane",
			regs: regs{1: ssa.TypeI8},
			op:   ssa.Operation{Op: ssa.OpConst, Const: 0xffffffff, Results: []ssa.Value{1}},
			rows: target.LDI(w(1), 0xffffffff), lower: true,
		},
		{
			name: "const i64 is its value",
			regs: regs{1: i64},
			op:   ssa.Operation{Op: ssa.OpConst, Const: uint64(0xfffffffffffffffd), Results: []ssa.Value{1}},
			rows: target.LDI(x(1), uint64(0xfffffffffffffffd)), lower: true,
		},
		{
			name: "const f32 moves its bits through scratch",
			regs: regs{1: f32},
			op:   ssa.Operation{Op: ssa.OpConst, Const: uint64(math.Float32bits(1.5)), Results: []ssa.Value{1}},
			rows: append(target.LDI(target.X16, uint64(math.Float32bits(1.5))), target.FMOV(reg(f32, 1), target.W16)), lower: true,
		},
		{
			name: "const f64 moves its bits through scratch",
			regs: regs{1: f64},
			op:   ssa.Operation{Op: ssa.OpConst, Const: math.Float64bits(1.5), Results: []ssa.Value{1}},
			rows: append(target.LDI(target.X16, math.Float64bits(1.5)), target.FMOV(reg(f64, 1), target.X16)), lower: true,
		},
		{
			name: "const ref is its boxed word",
			regs: regs{1: ssa.TypeRef},
			op:   ssa.Operation{Op: ssa.OpConst, Const: uint64(types.BoxRef(4)), Results: []ssa.Value{1}},
			rows: target.LDI(x(1), uint64(types.BoxRef(4))), lower: true,
		},
		{
			name: "load i64 keeps the slot word for its guard",
			regs: regs{1: i64},
			op:   ssa.Operation{Op: ssa.OpLoad, Slot: local(2), Results: []ssa.Value{1}},
			rows: []asm.Instruction{target.LDR(x(1), target.X25, 16)}, lower: true,
		},
		{
			name: "guard.kind unboxes an inline i64 or a heap-promoted one, deopts on a ref to another object",
			regs: regs{1: i64, 2: i64},
			op:   ssa.Operation{Op: ssa.OpGuardKind, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows: slices.Concat(
				[]asm.Instruction{
					target.LSRI(target.X16, x(1), 49),
					target.TSTI(target.X16, 1),
					target.BCondLabel(target.CondEQ, 2),
				},
				target.LDI(target.X17, types.Mark(types.KindRef)>>49),
				[]asm.Instruction{
					target.CMP(target.X16, target.X17),
					target.BCondLabel(target.CondNE, 2),
					target.SBFX(heap, x(1), 0, 32),
					target.LSLI(heap, heap, 4),
					target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
					target.ADD(heap, target.X16, heap),
					target.LDR(target.X16, heap, 0),
				},
				target.LDI(target.X17, uint64(jit.Itab(types.I64(0)))),
				[]asm.Instruction{
					target.CMP(target.X16, target.X17),
					target.BCondLabel(target.CondNE, exit),
					target.LDR(x(2), heap, int16(jit.OffsetData)),
					target.LDR(x(2), x(2), 0),
					target.BLabel(3),
					target.SBFX(x(2), x(1), 0, 49),
				},
			), lower: true,
		},
		{
			name: "guard.value compares its argument with the admitted word and deopts on any other",
			regs: regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: ssa.TypeRef},
			op:   ssa.Operation{Op: ssa.OpGuardValue, Args: []ssa.Value{1, 2}, Results: []ssa.Value{3}},
			rows: []asm.Instruction{
				target.CMP(x(1), x(2)),
				target.BCondLabel(target.CondNE, exit),
				target.MOV(x(3), x(1)),
			}, lower: true,
		},
		{
			name: "retain counts a non-null reference up",
			regs: regs{1: ssa.TypeRef},
			op:   ssa.Operation{Op: ssa.OpRefRetain, Args: []ssa.Value{1}},
			rows: slices.Concat(
				[]asm.Instruction{target.LSRI(target.X16, x(1), 49)},
				target.LDI(target.X17, types.Mark(types.KindRef)>>49),
				[]asm.Instruction{
					target.CMP(target.X16, target.X17),
					target.BCondLabel(target.CondNE, 2),
					target.SBFX(target.X17, x(1), 0, 32),
					target.CBZLabel(target.X17, 2),
				},
				counter,
				[]asm.Instruction{target.ADDI(target.X17, target.X17, 1), target.STR(target.X17, target.X16, 0)},
			), lower: true,
		},
		{
			name: "release counts a non-null reference down and exits on the last",
			regs: regs{1: ssa.TypeRef},
			op:   ssa.Operation{Op: ssa.OpRefRelease, Args: []ssa.Value{1}},
			rows: slices.Concat(
				[]asm.Instruction{target.LSRI(target.X16, x(1), 49)},
				target.LDI(target.X17, types.Mark(types.KindRef)>>49),
				[]asm.Instruction{
					target.CMP(target.X16, target.X17),
					target.BCondLabel(target.CondNE, resume),
					target.SBFX(target.X17, x(1), 0, 32),
					target.CBZLabel(target.X17, resume),
				},
				counter,
				[]asm.Instruction{
					target.CMPI(target.X17, 1),
					target.BCondLabel(target.CondLE, exit),
					target.SUBI(target.X17, target.X17, 1),
					target.STR(target.X17, target.X16, 0),
				},
			), lower: true,
		},
		{
			name: "load f32 reads the low word",
			regs: regs{1: f32},
			op:   ssa.Operation{Op: ssa.OpLoad, Slot: local(2), Results: []ssa.Value{1}},
			rows: []asm.Instruction{target.LDR(reg(f32, 1), target.X25, 16)}, lower: true,
		},
		{
			name: "load ref keeps its boxed word",
			regs: regs{1: ssa.TypeRef},
			op:   ssa.Operation{Op: ssa.OpLoad, Slot: local(2), Results: []ssa.Value{1}},
			rows: []asm.Instruction{target.LDR(x(1), target.X25, 16)}, lower: true,
		},
		{
			name: "load global addresses the globals base",
			regs: regs{1: i32},
			op:   ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Space: ssa.SpaceGlobal, Index: 2}, Results: []ssa.Value{1}},
			rows: []asm.Instruction{target.LDR(globals, arm64.Ctx, int16(jit.OffsetGlobals)), target.LDR(w(1), globals, 16)}, lower: true,
		},
		{
			name: "store i8 tags its lane",
			regs: regs{1: ssa.TypeI8},
			op:   ssa.Operation{Op: ssa.OpStore, Slot: local(2), Args: []ssa.Value{1}},
			rows: append(boxed(types.KindI8, target.UXTW(target.X16, w(1))), target.STR(target.X16, target.X25, 16)), lower: true,
		},
		{

			name: "store i64 boxes outside the inline range",
			regs: regs{1: i64},
			op:   ssa.Operation{Op: ssa.OpStore, Slot: local(1), Args: []ssa.Value{1}},
			rows: append(boxed(types.KindI64, append(target.LDI(target.X16, 1<<48),
				target.ADD(target.X17, x(1), target.X16),
				target.LSRI(target.X17, target.X17, 49),
				target.CBNZLabel(target.X17, exit),
				target.ANDI(target.X16, x(1), types.VMask),
			)...), target.STR(target.X16, target.X25, 8)), lower: true,
		},
		{
			name: "store f32 tags its bits",
			regs: regs{1: f32},
			op:   ssa.Operation{Op: ssa.OpStore, Slot: local(1), Args: []ssa.Value{1}},
			rows: append(boxed(types.KindF32, target.FMOV(target.W16, reg(f32, 1))), target.STR(target.X16, target.X25, 8)), lower: true,
		},
		{
			name: "store f64 writes its bits, a positive NaN canonical",
			regs: regs{1: f64},
			op:   ssa.Operation{Op: ssa.OpStore, Slot: local(1), Args: []ssa.Value{1}},
			rows: slices.Concat([]asm.Instruction{target.FMOV(target.X16, reg(f64, 1))}, canonical(target.X16), []asm.Instruction{target.STR(target.X16, target.X25, 8)}), lower: true,
		},
		{
			name: "box i64 boxes outside the inline range into an owned reference",
			regs: regs{1: i64, 2: ssa.TypeRef},
			op:   ssa.Operation{Op: ssa.OpBox, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows: append(boxed(types.KindI64, append(target.LDI(target.X16, 1<<48),
				target.ADD(target.X17, x(1), target.X16),
				target.LSRI(target.X17, target.X17, 49),
				target.CBNZLabel(target.X17, exit),
				target.ANDI(target.X16, x(1), types.VMask),
			)...), target.MOV(x(2), target.X16)), lower: true,
		},
		{
			name: "box i32 tags its lane",
			regs: regs{1: i32, 2: ssa.TypeRef},
			op:   ssa.Operation{Op: ssa.OpBox, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows: append(boxed(types.KindI32, target.UXTW(target.X16, w(1))), target.MOV(x(2), target.X16)), lower: true,
		},
		{
			name: "box f64 writes its bits, a positive NaN canonical",
			regs: regs{1: f64, 2: ssa.TypeRef},
			op:   ssa.Operation{Op: ssa.OpBox, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows: slices.Concat([]asm.Instruction{target.FMOV(target.X16, reg(f64, 1))}, canonical(target.X16), []asm.Instruction{target.MOV(x(2), target.X16)}), lower: true,
		},
		{
			name: "store global addresses the globals base",
			regs: regs{1: ssa.TypeRef},
			op:   ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Space: ssa.SpaceGlobal, Index: 1}, Args: []ssa.Value{1}},
			rows: slices.Concat(
				[]asm.Instruction{
					target.LDR(globals, arm64.Ctx, int16(jit.OffsetGlobals)),
					target.LDR(old, globals, 8),
					target.LSRI(target.X16, old, 49),
				},
				target.LDI(target.X17, types.Mark(types.KindRef)>>49),
				[]asm.Instruction{
					target.CMP(target.X16, target.X17),
					target.BCondLabel(target.CondNE, resume),
					target.SBFX(target.X17, old, 0, 32),
					target.CBZLabel(target.X17, resume),
				},
				counter,
				[]asm.Instruction{
					target.CMPI(target.X17, 1),
					target.BCondLabel(target.CondLE, exit),
					target.SUBI(target.X17, target.X17, 1),
					target.STR(target.X17, target.X16, 0),
					target.STR(x(1), globals, 8),
				},
			), lower: true,
		},
		{
			name: "store global boxes an i64 before releasing the old word",
			regs: regs{1: i64},
			op:   ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Space: ssa.SpaceGlobal, Index: 1}, Args: []ssa.Value{1}},
			rows: slices.Concat(
				[]asm.Instruction{target.LDR(globals, arm64.Ctx, int16(jit.OffsetGlobals))},
				boxed(types.KindI64, append(target.LDI(target.X16, 1<<48),
					target.ADD(target.X17, x(1), target.X16),
					target.LSRI(target.X17, target.X17, 49),
					target.CBNZLabel(target.X17, exit),
					target.ANDI(target.X16, x(1), types.VMask),
				)...),
				[]asm.Instruction{
					target.MOV(word, target.X16),
					target.LDR(prior, globals, 8),
					target.LSRI(target.X16, prior, 49),
				},
				target.LDI(target.X17, types.Mark(types.KindRef)>>49),
				[]asm.Instruction{
					target.CMP(target.X16, target.X17),
					target.BCondLabel(target.CondNE, resume),
					target.SBFX(target.X17, prior, 0, 32),
					target.CBZLabel(target.X17, resume),
				},
				counter,
				[]asm.Instruction{
					target.CMPI(target.X17, 1),
					target.BCondLabel(target.CondLE, exit),
					target.SUBI(target.X17, target.X17, 1),
					target.STR(target.X17, target.X16, 0),
					target.STR(word, globals, 8),
				},
			), lower: true,
		},
		{
			name:   "load upval addresses the upvals base",
			regs:   regs{1: i32},
			layout: compile.Layout{Upvals: true},
			op:     ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Space: ssa.SpaceUpval, Index: 2}, Results: []ssa.Value{1}},
			rows:   []asm.Instruction{target.LDR(w(1), vr(1), 16)}, lower: true,
		},
		{
			name:   "store upval releases the old word through the upvals base",
			regs:   regs{1: ssa.TypeRef},
			layout: compile.Layout{Upvals: true},
			op:     ssa.Operation{Op: ssa.OpStore, Slot: ssa.Slot{Space: ssa.SpaceUpval, Index: 1}, Args: []ssa.Value{1}},
			rows: slices.Concat(
				[]asm.Instruction{
					target.LDR(vr(2), vr(1), 8),
					target.LSRI(target.X16, vr(2), 49),
				},
				target.LDI(target.X17, types.Mark(types.KindRef)>>49),
				[]asm.Instruction{
					target.CMP(target.X16, target.X17),
					target.BCondLabel(target.CondNE, resume),
					target.SBFX(target.X17, vr(2), 0, 32),
					target.CBZLabel(target.X17, resume),
				},
				counter,
				[]asm.Instruction{
					target.CMPI(target.X17, 1),
					target.BCondLabel(target.CondLE, exit),
					target.SUBI(target.X17, target.X17, 1),
					target.STR(target.X17, target.X16, 0),
					target.STR(x(1), vr(1), 8),
				},
			), lower: true,
		},
		{
			name: "declines an upval slot of a function that never loads its upvals base",
			regs: regs{1: i32},
			op:   ssa.Operation{Op: ssa.OpLoad, Slot: ssa.Slot{Space: ssa.SpaceUpval}, Results: []ssa.Value{1}},
		},
		{
			name: "declines an opcode without a lowering",
			regs: regs{1: ssa.TypeRef, 2: i32, 3: ssa.TypeRef},
			op:   ssa.Operation{Op: ssa.OpExec, Code: instr.CONT_NEW, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
		},
		{
			name: "declines a step whose element is not of the array's element kind",
			regs: regs{1: ssa.TypeRef, 2: ssa.TypeI1, 3: i64},
			op:   ssa.Operation{Op: ssa.OpNext, Shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindI32}, Args: []ssa.Value{1}, Results: []ssa.Value{2, 3}},
		},
		{
			name: "declines a step whose index is no i32",
			regs: regs{1: ssa.TypeRef, 2: ssa.TypeI1, 3: i64, 4: i64},
			op:   ssa.Operation{Op: ssa.OpNext, Shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindI64}, Args: []ssa.Value{1}, Results: []ssa.Value{2, 3, 4}},
		},
		{
			name: "declines a step of a walker of unknown container, which takes its slow path",
			regs: regs{1: ssa.TypeRef, 2: ssa.TypeI1, 3: i32},
			op:   ssa.Operation{Op: ssa.OpNext, Args: []ssa.Value{1}, Results: []ssa.Value{2, 3}},
		},
		{
			name: "declines a step of a walker over a map of any keys",
			regs: regs{1: ssa.TypeRef, 2: ssa.TypeI1, 3: ssa.TypeRef},
			op:   ssa.Operation{Op: ssa.OpNext, Shape: ssa.Shape{Form: ssa.FormMap, Key: types.KindAny, Elem: types.KindI32}, Args: []ssa.Value{1}, Results: []ssa.Value{2, 3}},
		},
		{
			name: "declines a step whose value is not of the map's element kind",
			regs: regs{1: ssa.TypeRef, 2: ssa.TypeI1, 3: i32, 4: i64},
			op:   ssa.Operation{Op: ssa.OpNext, Shape: ssa.Shape{Form: ssa.FormMap, Key: types.KindI32, Elem: types.KindI32}, Args: []ssa.Value{1}, Results: []ssa.Value{2, 3, 4}},
		},
	}...)

	i32array := ssa.Operation{Op: ssa.OpGuardShape, Shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindI32}, Args: []ssa.Value{1}, Results: []ssa.Value{2}}
	i8array := ssa.Operation{Op: ssa.OpGuardShape, Shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindI8}, Args: []ssa.Value{1}, Results: []ssa.Value{2}}
	i1array := ssa.Operation{Op: ssa.OpGuardShape, Shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindI1}, Args: []ssa.Value{1}, Results: []ssa.Value{2}}
	refarray := ssa.Operation{Op: ssa.OpGuardShape, Shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindRef}, Args: []ssa.Value{1}, Results: []ssa.Value{2}}
	structShape := ssa.Operation{Op: ssa.OpGuardShape, Shape: ssa.Shape{Form: ssa.FormStruct, Type: 0x10}, Args: []ssa.Value{1}, Results: []ssa.Value{2}}

	tests = append(tests, []test{
		{
			name: "admits a matching array and passes the same word through",
			regs: regs{1: ssa.TypeRef, 2: ssa.TypeRef},
			op:   ssa.Operation{Op: ssa.OpGuardShape, Shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindI32}, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows: func() []asm.Instruction {
				rows := []asm.Instruction{
					target.SBFX(vr(1), reg(ssa.TypeRef, 1), 0, 32), target.LSLI(vr(1), vr(1), 4),
					target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
					target.ADD(vr(1), target.X16, vr(1)),
					target.LDR(target.X16, vr(1), 0),
				}
				rows = append(rows, target.LDI(target.X17, uint64(jit.Itab(types.TypedArray[int32](nil))))...)
				return append(rows,
					target.CMP(target.X16, target.X17), target.BCondLabel(target.CondNE, exit),
					target.MOV(reg(ssa.TypeRef, 2), reg(ssa.TypeRef, 1)),
				)
			}(),
			lower: true,
		},
		{
			name: "admits a struct of the exact type and additionally checks Typ",
			regs: regs{1: ssa.TypeRef, 2: ssa.TypeRef},
			op:   ssa.Operation{Op: ssa.OpGuardShape, Shape: ssa.Shape{Form: ssa.FormStruct, Type: 0x2a}, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows: func() []asm.Instruction {
				rows := []asm.Instruction{
					target.SBFX(vr(1), reg(ssa.TypeRef, 1), 0, 32), target.LSLI(vr(1), vr(1), 4),
					target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
					target.ADD(vr(1), target.X16, vr(1)),
					target.LDR(target.X16, vr(1), 0),
				}
				rows = append(rows, target.LDI(target.X17, uint64(jit.Itab((*types.Struct)(nil))))...)
				rows = append(rows, target.CMP(target.X16, target.X17), target.BCondLabel(target.CondNE, exit))
				rows = append(rows,
					target.LDR(target.X16, vr(1), int16(jit.OffsetData)),
					target.LDR(target.X16, target.X16, int16(jit.OffsetStructTyp)),
				)
				rows = append(rows, target.LDI(target.X17, uint64(0x2a))...)
				return append(rows,
					target.CMP(target.X16, target.X17), target.BCondLabel(target.CondNE, exit),
					target.MOV(reg(ssa.TypeRef, 2), reg(ssa.TypeRef, 1)),
				)
			}(),
			lower: true,
		},
		{
			name: "admits any struct generically when Type is unset",
			regs: regs{1: ssa.TypeRef, 2: ssa.TypeRef},
			op:   ssa.Operation{Op: ssa.OpGuardShape, Shape: ssa.Shape{Form: ssa.FormStruct}, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows: func() []asm.Instruction {
				rows := []asm.Instruction{
					target.SBFX(vr(1), reg(ssa.TypeRef, 1), 0, 32), target.LSLI(vr(1), vr(1), 4),
					target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
					target.ADD(vr(1), target.X16, vr(1)),
					target.LDR(target.X16, vr(1), 0),
				}
				rows = append(rows, target.LDI(target.X17, uint64(jit.Itab((*types.Struct)(nil))))...)
				return append(rows,
					target.CMP(target.X16, target.X17), target.BCondLabel(target.CondNE, exit),
					target.MOV(reg(ssa.TypeRef, 2), reg(ssa.TypeRef, 1)),
				)
			}(),
			lower: true,
		},
		{
			name: "admits a closure over the function, of its type, holding its captures",
			regs: regs{1: ssa.TypeRef, 2: ssa.TypeRef},
			op:   ssa.Operation{Op: ssa.OpGuardShape, Shape: ssa.Shape{Form: ssa.FormClosure, Function: 3, Type: 0x2a, Captures: 1}, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows: slices.Concat(
				[]asm.Instruction{target.LSRI(target.X16, reg(ssa.TypeRef, 1), 49)},
				target.LDI(target.X17, types.Mark(types.KindRef)>>49),
				[]asm.Instruction{
					target.CMP(target.X16, target.X17), target.BCondLabel(target.CondNE, exit),
					target.SBFX(vr(1), reg(ssa.TypeRef, 1), 0, 32), target.LSLI(vr(1), vr(1), 4),
					target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
					target.ADD(vr(1), target.X16, vr(1)),
					target.LDR(target.X16, vr(1), 0),
				},
				target.LDI(target.X17, uint64(jit.Itab((*types.Closure)(nil)))),
				[]asm.Instruction{
					target.CMP(target.X16, target.X17), target.BCondLabel(target.CondNE, exit),
					target.LDR(vr(2), vr(1), int16(jit.OffsetData)),
					target.LDR(target.W16, vr(2), int16(jit.OffsetClosureFn)),
				},
				target.LDI(target.X17, 3),
				[]asm.Instruction{
					target.CMP(target.X16, target.X17), target.BCondLabel(target.CondNE, exit),
					target.LDR(target.X16, vr(2), int16(jit.OffsetClosureTyp)),
				},
				target.LDI(target.X17, 0x2a),
				[]asm.Instruction{
					target.CMP(target.X16, target.X17), target.BCondLabel(target.CondNE, exit),
					target.LDR(target.X16, vr(2), int16(jit.OffsetClosureUpvals+jit.OffsetSliceLen)),
					target.CMPI(target.X16, 1), target.BCondLabel(target.CondCC, exit),
					target.MOV(reg(ssa.TypeRef, 2), reg(ssa.TypeRef, 1)),
				},
			),
			lower: true,
		},
		{
			name: "declines a shape naming no representation",
			regs: regs{1: ssa.TypeRef, 2: ssa.TypeRef},
			op:   ssa.Operation{Op: ssa.OpGuardShape, Shape: ssa.Shape{Form: ssa.FormArray, Elem: types.Kind(99)}, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
		},
		{
			name:  "array.len loads the element count",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: i32},
			guard: &i32array,
			op:    ssa.Operation{Op: ssa.OpArrayLen, Args: []ssa.Value{2}, Results: []ssa.Value{3}},
			rows: []asm.Instruction{
				target.SBFX(vr(2), reg(ssa.TypeRef, 2), 0, 32), target.LSLI(vr(2), vr(2), 4),
				target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
				target.ADD(vr(2), target.X16, vr(2)),
				target.LDR(vr(3), vr(2), int16(jit.OffsetData)),
				target.LDR(vr(4), vr(3), 0),
				target.LDR(vr(5), vr(3), int16(jit.OffsetSliceLen)),
				target.MOVW(reg(i32, 3), vr(5)),
			},
			lower: true,
		},
		{
			name:  "array.get loads a 4-byte scalar element",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: i32, 4: i32},
			guard: &i32array,
			op:    ssa.Operation{Op: ssa.OpArrayGet, Args: []ssa.Value{2, 3}, Results: []ssa.Value{4}},
			rows: []asm.Instruction{
				target.SBFX(vr(2), reg(ssa.TypeRef, 2), 0, 32), target.LSLI(vr(2), vr(2), 4),
				target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
				target.ADD(vr(2), target.X16, vr(2)),
				target.LDR(vr(3), vr(2), int16(jit.OffsetData)),
				target.LDR(vr(4), vr(3), 0),
				target.LDR(vr(5), vr(3), int16(jit.OffsetSliceLen)),
				target.SXTW(vr(6), reg(i32, 3)),
				target.CMP(vr(6), vr(5)), target.BCondLabel(target.CondCS, exit),
				target.LDRR(reg(i32, 4), vr(4), vr(6)),
			},
			lower: true,
		},
		{
			name:  "array.get loads a signed 1-byte element",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: i32, 4: ssa.TypeI8},
			guard: &i8array,
			op:    ssa.Operation{Op: ssa.OpArrayGet, Args: []ssa.Value{2, 3}, Results: []ssa.Value{4}},
			rows: []asm.Instruction{
				target.SBFX(vr(2), reg(ssa.TypeRef, 2), 0, 32), target.LSLI(vr(2), vr(2), 4),
				target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
				target.ADD(vr(2), target.X16, vr(2)),
				target.LDR(vr(3), vr(2), int16(jit.OffsetData)),
				target.LDR(vr(4), vr(3), 0),
				target.LDR(vr(5), vr(3), int16(jit.OffsetSliceLen)),
				target.SXTW(vr(6), reg(i32, 3)),
				target.CMP(vr(6), vr(5)), target.BCondLabel(target.CondCS, exit),
				target.LDRSBR(reg(ssa.TypeI8, 4), vr(4), vr(6)),
			},
			lower: true,
		},
		{
			name:  "array.get retains a loaded ref element",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: i32, 4: ssa.TypeRef},
			guard: &refarray,
			op:    ssa.Operation{Op: ssa.OpArrayGet, Args: []ssa.Value{2, 3}, Results: []ssa.Value{4}},
			rows: func() []asm.Instruction {
				rows := []asm.Instruction{
					target.SBFX(vr(2), reg(ssa.TypeRef, 2), 0, 32), target.LSLI(vr(2), vr(2), 4),
					target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
					target.ADD(vr(2), target.X16, vr(2)),
					target.LDR(vr(3), vr(2), int16(jit.OffsetData)),
					target.ADDI(vr(3), vr(3), uint16(jit.OffsetArrayElems)),
					target.LDR(vr(4), vr(3), 0),
					target.LDR(vr(5), vr(3), int16(jit.OffsetSliceLen)),
					target.SXTW(vr(6), reg(i32, 3)),
					target.CMP(vr(6), vr(5)), target.BCondLabel(target.CondCS, exit),
					target.LDRR(reg(ssa.TypeRef, 4), vr(4), vr(6)),
				}
				return append(rows, retainRows(reg(ssa.TypeRef, 4))...)
			}(),
			lower: true,
		},
		{
			name:  "array.set releases the old element and stores a new ref, adopting it",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: i32, 4: ssa.TypeRef},
			guard: &refarray,
			op:    ssa.Operation{Op: ssa.OpArraySet, Args: []ssa.Value{2, 3, 4}},
			rows: func() []asm.Instruction {
				rows := []asm.Instruction{
					target.SBFX(vr(2), reg(ssa.TypeRef, 2), 0, 32), target.LSLI(vr(2), vr(2), 4),
					target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
					target.ADD(vr(2), target.X16, vr(2)),
					target.LDR(vr(3), vr(2), int16(jit.OffsetData)),
					target.ADDI(vr(3), vr(3), uint16(jit.OffsetArrayElems)),
					target.LDR(vr(4), vr(3), 0),
					target.LDR(vr(5), vr(3), int16(jit.OffsetSliceLen)),
					target.SXTW(vr(6), reg(i32, 3)),
					target.CMP(vr(6), vr(5)), target.BCondLabel(target.CondCS, exit),
					target.LDRR(vr(7), vr(4), vr(6)),
					target.STRR(reg(ssa.TypeRef, 4), vr(4), vr(6)),
				}
				return append(rows, releaseRows(vr(7))...)
			}(),
			lower: true,
		},
		{
			name:  "array.set boxes a scalar written into a []any element",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: i32, 4: i32},
			guard: &refarray,
			op:    ssa.Operation{Op: ssa.OpArraySet, Args: []ssa.Value{2, 3, 4}},
			rows: func() []asm.Instruction {
				rows := []asm.Instruction{
					target.SBFX(vr(2), reg(ssa.TypeRef, 2), 0, 32), target.LSLI(vr(2), vr(2), 4),
					target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
					target.ADD(vr(2), target.X16, vr(2)),
					target.LDR(vr(3), vr(2), int16(jit.OffsetData)),
					target.ADDI(vr(3), vr(3), uint16(jit.OffsetArrayElems)),
					target.LDR(vr(4), vr(3), 0),
					target.LDR(vr(5), vr(3), int16(jit.OffsetSliceLen)),
					target.SXTW(vr(6), reg(i32, 3)),
					target.CMP(vr(6), vr(5)), target.BCondLabel(target.CondCS, exit),
					target.UXTW(target.X16, reg(i32, 4)),
				}
				rows = append(rows, target.LDI(target.X17, types.Mark(types.KindI32))...)
				rows = append(rows,
					target.ORR(target.X16, target.X16, target.X17),
					target.LDRR(vr(7), vr(4), vr(6)),
					target.STRR(target.X16, vr(4), vr(6)),
				)
				return append(rows, releaseRows(vr(7))...)
			}(),
			lower: true,
		},
		{
			name:  "array.set stores a 4-byte i32 element with the narrow STRW form",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: i32, 4: i32},
			guard: &i32array,
			op:    ssa.Operation{Op: ssa.OpArraySet, Args: []ssa.Value{2, 3, 4}},
			rows: []asm.Instruction{
				target.SBFX(vr(2), reg(ssa.TypeRef, 2), 0, 32), target.LSLI(vr(2), vr(2), 4),
				target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
				target.ADD(vr(2), target.X16, vr(2)),
				target.LDR(vr(3), vr(2), int16(jit.OffsetData)),
				target.LDR(vr(4), vr(3), 0),
				target.LDR(vr(5), vr(3), int16(jit.OffsetSliceLen)),
				target.SXTW(vr(6), reg(i32, 3)),
				target.CMP(vr(6), vr(5)), target.BCondLabel(target.CondCS, exit),
				target.STRWR(reg(i32, 4), vr(4), vr(6)),
			},
			lower: true,
		},
		{
			name:  "array.set stores a 1-byte scalar element",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: i32, 4: ssa.TypeI8},
			guard: &i8array,
			op:    ssa.Operation{Op: ssa.OpArraySet, Args: []ssa.Value{2, 3, 4}},
			rows: []asm.Instruction{
				target.SBFX(vr(2), reg(ssa.TypeRef, 2), 0, 32), target.LSLI(vr(2), vr(2), 4),
				target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
				target.ADD(vr(2), target.X16, vr(2)),
				target.LDR(vr(3), vr(2), int16(jit.OffsetData)),
				target.LDR(vr(4), vr(3), 0),
				target.LDR(vr(5), vr(3), int16(jit.OffsetSliceLen)),
				target.SXTW(vr(6), reg(i32, 3)),
				target.CMP(vr(6), vr(5)), target.BCondLabel(target.CondCS, exit),
				target.STRBR(reg(ssa.TypeI8, 4), vr(4), vr(6)),
			},
			lower: true,
		},
		{
			name:  "array.set narrows an i32 value to a 0/1 byte for an i1 element",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: i32, 4: i32},
			guard: &i1array,
			op:    ssa.Operation{Op: ssa.OpArraySet, Args: []ssa.Value{2, 3, 4}},
			rows: []asm.Instruction{
				target.SBFX(vr(2), reg(ssa.TypeRef, 2), 0, 32), target.LSLI(vr(2), vr(2), 4),
				target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
				target.ADD(vr(2), target.X16, vr(2)),
				target.LDR(vr(3), vr(2), int16(jit.OffsetData)),
				target.LDR(vr(4), vr(3), 0),
				target.LDR(vr(5), vr(3), int16(jit.OffsetSliceLen)),
				target.SXTW(vr(6), reg(i32, 3)),
				target.CMP(vr(6), vr(5)), target.BCondLabel(target.CondCS, exit),
				target.CMPI(reg(i32, 4), 0), target.CSET(vr(7), target.CondNE),
				target.STRBR(vr(7), vr(4), vr(6)),
			},
			lower: true,
		},
		{
			name:  "slice loads a guarded array's element pointer and length and passes the same word through",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 5: ssa.TypeRef},
			guard: &i32array,
			op:    ssa.Operation{Op: ssa.OpArrayView, Args: []ssa.Value{2}, Results: []ssa.Value{5}},
			rows: []asm.Instruction{
				target.SBFX(vr(2), reg(ssa.TypeRef, 2), 0, 32), target.LSLI(vr(2), vr(2), 4),
				target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
				target.ADD(vr(2), target.X16, vr(2)),
				target.LDR(vr(3), vr(2), int16(jit.OffsetData)),
				target.LDR(vr(4), vr(3), 0),
				target.LDR(vr(5), vr(3), int16(jit.OffsetSliceLen)),
				target.MOV(reg(ssa.TypeRef, 5), reg(ssa.TypeRef, 2)),
			},
			lower: true,
		},
		{
			name: "declines a slice of a container that carries no shape guard",
			regs: regs{1: ssa.TypeRef, 5: ssa.TypeRef},
			op:   ssa.Operation{Op: ssa.OpArrayView, Args: []ssa.Value{1}, Results: []ssa.Value{5}},
		},
		{
			name:  "array.get through a slice reads its element pointer and length, no heap word",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: i32, 4: i32, 5: ssa.TypeRef},
			guard: &i32array,
			slice: &ssa.Operation{Op: ssa.OpArrayView, Args: []ssa.Value{2}, Results: []ssa.Value{5}},
			op:    ssa.Operation{Op: ssa.OpArrayGet, Args: []ssa.Value{5, 3}, Results: []ssa.Value{4}},
			rows: []asm.Instruction{
				target.SXTW(vr(6), reg(i32, 3)),
				target.CMP(vr(6), vr(5)), target.BCondLabel(target.CondCS, exit),
				target.LDRR(reg(i32, 4), vr(4), vr(6)),
			},
			lower: true,
		},
		{
			name:  "array.len through a slice moves its length",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: i32, 5: ssa.TypeRef},
			guard: &i32array,
			slice: &ssa.Operation{Op: ssa.OpArrayView, Args: []ssa.Value{2}, Results: []ssa.Value{5}},
			op:    ssa.Operation{Op: ssa.OpArrayLen, Args: []ssa.Value{5}, Results: []ssa.Value{3}},
			rows:  []asm.Instruction{target.MOVW(reg(i32, 3), vr(5))},
			lower: true,
		},
		{
			name:  "bound marks an index within a slice and emits no rows",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: i32, 5: ssa.TypeRef, 6: i32},
			guard: &i32array,
			slice: &ssa.Operation{Op: ssa.OpArrayView, Args: []ssa.Value{2}, Results: []ssa.Value{5}},
			op:    ssa.Operation{Op: ssa.OpArrayBound, Args: []ssa.Value{3, 5}, Results: []ssa.Value{6}},
			rows:  []asm.Instruction{},
			lower: true,
		},
		{
			name:  "array.get at a bound index loads through its sign-extended register with no bounds check",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: i32, 4: i32, 5: ssa.TypeRef, 6: i32},
			guard: &i32array,
			slice: &ssa.Operation{Op: ssa.OpArrayView, Args: []ssa.Value{2}, Results: []ssa.Value{5}},
			bound: &ssa.Operation{Op: ssa.OpArrayBound, Args: []ssa.Value{3, 5}, Results: []ssa.Value{6}},
			op:    ssa.Operation{Op: ssa.OpArrayGet, Args: []ssa.Value{5, 6}, Results: []ssa.Value{4}},
			rows:  []asm.Instruction{target.LDRR(reg(i32, 4), vr(4), reg(i32, 3))},
			lower: true,
		},
		{
			name:  "array.set at a bound index stores through its sign-extended register with no bounds check",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: i32, 4: ssa.TypeI8, 5: ssa.TypeRef, 6: i32},
			guard: &i8array,
			slice: &ssa.Operation{Op: ssa.OpArrayView, Args: []ssa.Value{2}, Results: []ssa.Value{5}},
			bound: &ssa.Operation{Op: ssa.OpArrayBound, Args: []ssa.Value{3, 5}, Results: []ssa.Value{6}},
			op:    ssa.Operation{Op: ssa.OpArraySet, Args: []ssa.Value{5, 6, 4}},
			rows:  []asm.Instruction{target.STRBR(reg(ssa.TypeI8, 4), vr(4), reg(i32, 3))},
			lower: true,
		},
		{
			name: "declines a bound within a container no slice names",
			regs: regs{1: ssa.TypeRef, 3: i32, 6: i32},
			op:   ssa.Operation{Op: ssa.OpArrayBound, Args: []ssa.Value{3, 1}, Results: []ssa.Value{6}},
		},
		{
			name: "string.len loads a string's length after checking its representation",
			regs: regs{1: ssa.TypeRef, 2: i32},
			op:   ssa.Operation{Op: ssa.OpStringLen, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows: func() []asm.Instruction {
				rows := []asm.Instruction{
					target.SBFX(vr(1), reg(ssa.TypeRef, 1), 0, 32), target.LSLI(vr(1), vr(1), 4),
					target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
					target.ADD(vr(1), target.X16, vr(1)),
					target.LDR(target.X16, vr(1), 0),
				}
				rows = append(rows, target.LDI(target.X17, uint64(jit.Itab(types.String(""))))...)
				return append(rows,
					target.CMP(target.X16, target.X17), target.BCondLabel(target.CondNE, exit),
					target.LDR(vr(2), vr(1), int16(jit.OffsetData)),
					target.LDR(reg(i32, 2), vr(2), int16(jit.OffsetStringLen)),
				)
			}(),
			lower: true,
		},
		{
			name:  "string.eq compares lengths, then data pointers, then eight bytes at a time and the tail byte by byte",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: ssa.TypeI1},
			op:    exec(ssa.OpStringCmp, ssa.CondEQ, 1, 2),
			rows:  stringCompare(target.CondEQ, true),
			lower: true,
		},
		{
			name:  "string.ne reads the flags string.eq does, for not equal",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: ssa.TypeI1},
			op:    exec(ssa.OpStringCmp, ssa.CondNE, 1, 2),
			rows:  stringCompare(target.CondNE, true),
			lower: true,
		},
		{
			name:  "string.lt reads the first differing byte unsigned, else the lengths",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: ssa.TypeI1},
			op:    exec(ssa.OpStringCmp, ssa.CondULT, 1, 2),
			rows:  stringCompare(target.CondCC, false),
			lower: true,
		},
		{
			name:  "string.gt is string.lt with the greater condition",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: ssa.TypeI1},
			op:    exec(ssa.OpStringCmp, ssa.CondUGT, 1, 2),
			rows:  stringCompare(target.CondHI, false),
			lower: true,
		},
		{
			name:  "string.le is string.lt with the lower-or-same condition",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: ssa.TypeI1},
			op:    exec(ssa.OpStringCmp, ssa.CondULE, 1, 2),
			rows:  stringCompare(target.CondLS, false),
			lower: true,
		},
		{
			name:  "string.ge is string.lt with the higher-or-same condition",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: ssa.TypeI1},
			op:    exec(ssa.OpStringCmp, ssa.CondUGE, 1, 2),
			rows:  stringCompare(target.CondCS, false),
			lower: true,
		},
		{
			name: "guard.bounds deopts unless its limit is at most the length, signed",
			regs: regs{1: i32, 2: i32},
			op:   ssa.Operation{Op: ssa.OpGuardBounds, Args: []ssa.Value{1, 2}},
			rows: []asm.Instruction{
				target.CMP(reg(i32, 1), reg(i32, 2)), target.BCondLabel(target.CondGT, exit),
			},
			lower: true,
		},
		{
			name:   "array.get at a constant index checks the length against it and loads at an immediate offset",
			regs:   regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: i32, 4: i32},
			consts: map[ssa.Value]uint64{3: 4095},
			guard:  &i32array,
			op:     ssa.Operation{Op: ssa.OpArrayGet, Args: []ssa.Value{2, 3}, Results: []ssa.Value{4}},
			rows: []asm.Instruction{
				target.SBFX(vr(2), reg(ssa.TypeRef, 2), 0, 32), target.LSLI(vr(2), vr(2), 4),
				target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
				target.ADD(vr(2), target.X16, vr(2)),
				target.LDR(vr(3), vr(2), int16(jit.OffsetData)),
				target.LDR(vr(4), vr(3), 0),
				target.LDR(vr(5), vr(3), int16(jit.OffsetSliceLen)),
				target.CMPI(vr(5), 4095), target.BCondLabel(target.CondLS, exit),
				target.LDR(reg(i32, 4), vr(4), 4*4095),
			},
			lower: true,
		},
		{
			name:   "array.set at a constant index past the immediate range indexes through its register",
			regs:   regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: i32, 4: i32},
			consts: map[ssa.Value]uint64{3: 4096},
			guard:  &i32array,
			op:     ssa.Operation{Op: ssa.OpArraySet, Args: []ssa.Value{2, 3, 4}},
			rows: []asm.Instruction{
				target.SBFX(vr(2), reg(ssa.TypeRef, 2), 0, 32), target.LSLI(vr(2), vr(2), 4),
				target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
				target.ADD(vr(2), target.X16, vr(2)),
				target.LDR(vr(3), vr(2), int16(jit.OffsetData)),
				target.LDR(vr(4), vr(3), 0),
				target.LDR(vr(5), vr(3), int16(jit.OffsetSliceLen)),
				target.SXTW(vr(6), reg(i32, 3)),
				target.CMP(vr(6), vr(5)), target.BCondLabel(target.CondCS, exit),
				target.STRWR(reg(i32, 4), vr(4), vr(6)),
			},
			lower: true,
		},
		{
			name:   "array.set at a negative constant index indexes through its register, which traps",
			regs:   regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: i32, 4: ssa.TypeI8},
			consts: map[ssa.Value]uint64{3: uint64(uint32(math.MaxUint32))},
			guard:  &i8array,
			op:     ssa.Operation{Op: ssa.OpArraySet, Args: []ssa.Value{2, 3, 4}},
			rows: []asm.Instruction{
				target.SBFX(vr(2), reg(ssa.TypeRef, 2), 0, 32), target.LSLI(vr(2), vr(2), 4),
				target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
				target.ADD(vr(2), target.X16, vr(2)),
				target.LDR(vr(3), vr(2), int16(jit.OffsetData)),
				target.LDR(vr(4), vr(3), 0),
				target.LDR(vr(5), vr(3), int16(jit.OffsetSliceLen)),
				target.SXTW(vr(6), reg(i32, 3)),
				target.CMP(vr(6), vr(5)), target.BCondLabel(target.CondCS, exit),
				target.STRBR(reg(ssa.TypeI8, 4), vr(4), vr(6)),
			},
			lower: true,
		},
		{
			name:   "struct.get at a constant index loads its field at an immediate offset",
			regs:   regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: i32, 4: ssa.TypeI8},
			consts: map[ssa.Value]uint64{3: 2},
			guard:  &structShape,
			op:     ssa.Operation{Op: ssa.OpStructGet, Args: []ssa.Value{2, 3}, Results: []ssa.Value{4}},
			rows: []asm.Instruction{
				target.SBFX(vr(2), reg(ssa.TypeRef, 2), 0, 32), target.LSLI(vr(2), vr(2), 4),
				target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
				target.ADD(vr(2), target.X16, vr(2)),
				target.LDR(vr(3), vr(2), int16(jit.OffsetData)),
				target.LDR(vr(4), vr(3), int16(jit.OffsetStructData)),
				target.LDRSB(reg(ssa.TypeI8, 4), vr(4), 16),
			},
			lower: true,
		},
		{
			name: "declines a container that carries no shape guard",
			regs: regs{1: ssa.TypeRef, 3: i32, 4: i32},
			op:   ssa.Operation{Op: ssa.OpArrayGet, Args: []ssa.Value{1, 3}, Results: []ssa.Value{4}},
		},
		{
			name: "struct.new_default takes the last ref of its type's bin or bridges when it is empty",
			regs: regs{1: ssa.TypeRef},
			op:   ssa.Operation{Op: ssa.OpStructNewDefault, Shape: ssa.Shape{Form: ssa.FormStruct, Index: binIndex}, Results: []ssa.Value{1}},
			rows: []asm.Instruction{
				target.LDR(vr(1), arm64.Ctx, int16(jit.OffsetBins)),
				target.LDR(vr(2), vr(1), int16(3*jit.Sizes*int(jit.SizeofBin)+int(jit.OffsetBinN))),
				target.CBZLabel(vr(2), exit),
				target.SUBI(vr(2), vr(2), 1),
				target.STR(vr(2), vr(1), int16(3*jit.Sizes*int(jit.SizeofBin)+int(jit.OffsetBinN))),
				target.LDR(vr(3), vr(1), int16(3*jit.Sizes*int(jit.SizeofBin))),
				target.LSLI(vr(4), vr(2), 3), target.ADD(vr(4), vr(3), vr(4)),
				target.LDR(reg(ssa.TypeRef, 1), vr(4), 0),
			},
			lower: true,
		},
		{
			name: "struct.new_default reaches a bin entry past the immediate range through an added offset",
			regs: regs{1: ssa.TypeRef},
			op:   ssa.Operation{Op: ssa.OpStructNewDefault, Shape: ssa.Shape{Form: ssa.FormStruct, Index: farIndex}, Results: []ssa.Value{1}},
			rows: func() []asm.Instruction {
				rows := []asm.Instruction{target.LDR(vr(1), arm64.Ctx, int16(jit.OffsetBins))}
				rows = append(rows, target.LDI(target.X16, uint64(5000*jit.Sizes*int(jit.SizeofBin)))...)
				return append(rows,
					target.ADD(vr(1), vr(1), target.X16),
					target.LDR(vr(2), vr(1), int16(jit.OffsetBinN)),
					target.CBZLabel(vr(2), exit),
					target.SUBI(vr(2), vr(2), 1),
					target.STR(vr(2), vr(1), int16(jit.OffsetBinN)),
					target.LDR(vr(3), vr(1), 0),
					target.LSLI(vr(4), vr(2), 3), target.ADD(vr(4), vr(3), vr(4)),
					target.LDR(reg(ssa.TypeRef, 1), vr(4), 0),
				)
			}(),
			lower: true,
		},
		{
			name: "array.new_default takes the last ref of its length class's bin, with a last class of one exact length, or bridges",
			regs: regs{1: ssa.TypeRef, 2: i32},
			op:   ssa.Operation{Op: ssa.OpArrayNewDefault, Shape: ssa.Shape{Form: ssa.FormArray, Index: binIndex}, Args: []ssa.Value{2}, Results: []ssa.Value{1}},
			rows: []asm.Instruction{
				target.LDR(vr(1), arm64.Ctx, int16(jit.OffsetBins)),
				target.SXTW(vr(4), reg(i32, 2)),
				target.LDI(target.X17, jit.Sizes-1)[0], target.CMPI(vr(4), jit.Sizes-1),
				target.CSEL(vr(6), vr(4), target.X17, target.CondCC),
				target.LDI(target.X16, uint64(jit.SizeofBin))[0], target.MADD(vr(1), vr(6), target.X16, vr(1)),
				target.LDR(vr(2), vr(1), int16(3*jit.Sizes*int(jit.SizeofBin)+int(jit.OffsetBinN))),
				target.CBZLabel(vr(2), exit),
				target.LDR(vr(5), vr(1), int16(3*jit.Sizes*int(jit.SizeofBin)+int(jit.OffsetBinLen))),
				target.CMP(vr(4), vr(5)),
				target.BCondLabel(target.CondNE, exit),
				target.SUBI(vr(2), vr(2), 1),
				target.STR(vr(2), vr(1), int16(3*jit.Sizes*int(jit.SizeofBin)+int(jit.OffsetBinN))),
				target.LDR(vr(3), vr(1), int16(3*jit.Sizes*int(jit.SizeofBin))),
				target.LSLI(vr(7), vr(2), 3), target.ADD(vr(7), vr(3), vr(7)),
				target.LDR(reg(ssa.TypeRef, 1), vr(7), 0),
			},
			lower: true,
		},
		{
			name: "array.new_default reaches a bin entry past the immediate range through an added offset",
			regs: regs{1: ssa.TypeRef, 2: i32},
			op:   ssa.Operation{Op: ssa.OpArrayNewDefault, Shape: ssa.Shape{Form: ssa.FormArray, Index: farIndex}, Args: []ssa.Value{2}, Results: []ssa.Value{1}},
			rows: func() []asm.Instruction {
				rows := []asm.Instruction{target.LDR(vr(1), arm64.Ctx, int16(jit.OffsetBins))}
				rows = append(rows, target.LDI(target.X16, uint64(5000*jit.Sizes*int(jit.SizeofBin)))...)
				return append(rows,
					target.ADD(vr(1), vr(1), target.X16),
					target.SXTW(vr(4), reg(i32, 2)),
					target.LDI(target.X17, jit.Sizes-1)[0], target.CMPI(vr(4), jit.Sizes-1),
					target.CSEL(vr(6), vr(4), target.X17, target.CondCC),
					target.LDI(target.X16, uint64(jit.SizeofBin))[0], target.MADD(vr(1), vr(6), target.X16, vr(1)),
					target.LDR(vr(2), vr(1), int16(jit.OffsetBinN)),
					target.CBZLabel(vr(2), exit),
					target.LDR(vr(5), vr(1), int16(jit.OffsetBinLen)),
					target.CMP(vr(4), vr(5)),
					target.BCondLabel(target.CondNE, exit),
					target.SUBI(vr(2), vr(2), 1),
					target.STR(vr(2), vr(1), int16(jit.OffsetBinN)),
					target.LDR(vr(3), vr(1), 0),
					target.LSLI(vr(7), vr(2), 3), target.ADD(vr(7), vr(3), vr(7)),
					target.LDR(reg(ssa.TypeRef, 1), vr(7), 0),
				)
			}(),
			lower: true,
		},
		{
			name:  "struct.get loads a 4-byte field with no bounds check",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: i32, 4: i32},
			guard: &structShape,
			op:    ssa.Operation{Op: ssa.OpStructGet, Args: []ssa.Value{2, 3}, Results: []ssa.Value{4}},
			rows: []asm.Instruction{
				target.SBFX(vr(2), reg(ssa.TypeRef, 2), 0, 32), target.LSLI(vr(2), vr(2), 4),
				target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
				target.ADD(vr(2), target.X16, vr(2)),
				target.LDR(vr(3), vr(2), int16(jit.OffsetData)),
				target.LDR(vr(4), vr(3), int16(jit.OffsetStructData)),
				target.SXTW(vr(5), reg(i32, 3)),
				target.LSLI(vr(6), vr(5), 3), target.ADD(vr(6), vr(4), vr(6)),
				target.LDR(reg(i32, 4), vr(6), 0),
			},
			lower: true,
		},
		{
			name:  "struct.get retains a ref field",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: i32, 4: ssa.TypeRef},
			guard: &structShape,
			op:    ssa.Operation{Op: ssa.OpStructGet, Args: []ssa.Value{2, 3}, Results: []ssa.Value{4}},
			rows: func() []asm.Instruction {
				rows := []asm.Instruction{
					target.SBFX(vr(2), reg(ssa.TypeRef, 2), 0, 32), target.LSLI(vr(2), vr(2), 4),
					target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
					target.ADD(vr(2), target.X16, vr(2)),
					target.LDR(vr(3), vr(2), int16(jit.OffsetData)),
					target.LDR(vr(4), vr(3), int16(jit.OffsetStructData)),
					target.SXTW(vr(5), reg(i32, 3)),
					target.LSLI(vr(6), vr(5), 3), target.ADD(vr(6), vr(4), vr(6)),
					target.LDR(reg(ssa.TypeRef, 4), vr(6), 0),
				}
				return append(rows, retainRows(reg(ssa.TypeRef, 4))...)
			}(),
			lower: true,
		},
		{
			name:  "struct.set stores a 4-byte field, bounds-checked at Typ.Fields' own length",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: i32, 4: i32},
			guard: &structShape,
			op:    ssa.Operation{Op: ssa.OpStructSet, Args: []ssa.Value{2, 3, 4}},
			rows: func() []asm.Instruction {
				rows := []asm.Instruction{
					target.SBFX(vr(2), reg(ssa.TypeRef, 2), 0, 32), target.LSLI(vr(2), vr(2), 4),
					target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
					target.ADD(vr(2), target.X16, vr(2)),
					target.LDR(vr(3), vr(2), int16(jit.OffsetData)),
					target.LDR(vr(4), vr(3), int16(jit.OffsetStructTyp)),
					target.LDR(vr(5), vr(4), int16(jit.OffsetStructTypeFields+jit.OffsetSliceLen)),
					target.SXTW(vr(6), reg(i32, 3)),
					target.CMP(vr(6), vr(5)), target.BCondLabel(target.CondCS, exit),
					target.LDR(vr(7), vr(4), int16(jit.OffsetStructTypeFields)),
				}
				rows = append(rows, target.LDI(target.X16, uint64(jit.SizeofStructField))...)
				return append(rows,
					target.MUL(vr(8), vr(6), target.X16), target.ADD(vr(8), vr(7), vr(8)),
					target.LDRB(target.X16, vr(8), int16(jit.OffsetStructFieldKind)),
					target.CMPI(target.X16, uint16(types.KindI32)), target.BCondLabel(target.CondNE, exit),
					target.LDR(vr(9), vr(3), int16(jit.OffsetStructData)),
					target.LSLI(vr(10), vr(6), 3), target.ADD(vr(10), vr(9), vr(10)),
					target.UXTW(target.X16, reg(i32, 4)),
					target.STR(target.X16, vr(10), 0),
				)
			}(),
			lower: true,
		},
		{
			name:  "struct.set widens and sign-extends a 1-byte field",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: i32, 4: ssa.TypeI8},
			guard: &structShape,
			op:    ssa.Operation{Op: ssa.OpStructSet, Args: []ssa.Value{2, 3, 4}},
			rows: func() []asm.Instruction {
				rows := []asm.Instruction{
					target.SBFX(vr(2), reg(ssa.TypeRef, 2), 0, 32), target.LSLI(vr(2), vr(2), 4),
					target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
					target.ADD(vr(2), target.X16, vr(2)),
					target.LDR(vr(3), vr(2), int16(jit.OffsetData)),
					target.LDR(vr(4), vr(3), int16(jit.OffsetStructTyp)),
					target.LDR(vr(5), vr(4), int16(jit.OffsetStructTypeFields+jit.OffsetSliceLen)),
					target.SXTW(vr(6), reg(i32, 3)),
					target.CMP(vr(6), vr(5)), target.BCondLabel(target.CondCS, exit),
					target.LDR(vr(7), vr(4), int16(jit.OffsetStructTypeFields)),
				}
				rows = append(rows, target.LDI(target.X16, uint64(jit.SizeofStructField))...)
				return append(rows,
					target.MUL(vr(8), vr(6), target.X16), target.ADD(vr(8), vr(7), vr(8)),
					target.LDRB(target.X16, vr(8), int16(jit.OffsetStructFieldKind)),
					target.CMPI(target.X16, uint16(types.KindI8)), target.BCondLabel(target.CondNE, exit),
					target.LDR(vr(9), vr(3), int16(jit.OffsetStructData)),
					target.LSLI(vr(10), vr(6), 3), target.ADD(vr(10), vr(9), vr(10)),
					target.SBFX(target.W16, reg(ssa.TypeI8, 4), 0, 8),
					target.STR(target.X16, vr(10), 0),
				)
			}(),
			lower: true,
		},
		{
			name:  "struct.set releases the old ref field and adopts the new one",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef, 3: i32, 4: ssa.TypeRef},
			guard: &structShape,
			op:    ssa.Operation{Op: ssa.OpStructSet, Args: []ssa.Value{2, 3, 4}},
			rows: func() []asm.Instruction {
				rows := []asm.Instruction{
					target.SBFX(vr(2), reg(ssa.TypeRef, 2), 0, 32), target.LSLI(vr(2), vr(2), 4),
					target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
					target.ADD(vr(2), target.X16, vr(2)),
					target.LDR(vr(3), vr(2), int16(jit.OffsetData)),
					target.LDR(vr(4), vr(3), int16(jit.OffsetStructTyp)),
					target.LDR(vr(5), vr(4), int16(jit.OffsetStructTypeFields+jit.OffsetSliceLen)),
					target.SXTW(vr(6), reg(i32, 3)),
					target.CMP(vr(6), vr(5)), target.BCondLabel(target.CondCS, exit),
					target.LDR(vr(7), vr(4), int16(jit.OffsetStructTypeFields)),
				}
				rows = append(rows, target.LDI(target.X16, uint64(jit.SizeofStructField))...)
				rows = append(rows,
					target.MUL(vr(8), vr(6), target.X16), target.ADD(vr(8), vr(7), vr(8)),
					target.LDRB(target.X16, vr(8), int16(jit.OffsetStructFieldKind)),
					target.CMPI(target.X16, uint16(types.KindRef)), target.BCondLabel(target.CondNE, exit),
					target.LDR(vr(9), vr(3), int16(jit.OffsetStructData)),
					target.LSLI(vr(10), vr(6), 3), target.ADD(vr(10), vr(9), vr(10)),
					target.LDR(vr(11), vr(10), 0),
					target.STR(reg(ssa.TypeRef, 4), vr(10), 0),
				)
				return append(rows, releaseRows(vr(11))...)
			}(),
			lower: true,
		},
		{
			name: "ref.is_null compares the whole boxed word with the null word, no guard required",
			regs: regs{1: ssa.TypeRef, 2: ssa.TypeI1},
			op:   ssa.Operation{Op: ssa.OpRefIsNull, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows: append(target.LDI(target.X16, uint64(types.BoxedNull)),
				target.CMP(reg(ssa.TypeRef, 1), target.X16),
				target.CSET(reg(ssa.TypeI1, 2), target.CondEQ),
			),
			lower: true,
		},
		{
			name: "ref.test of an i32 matches its inline tag or a heap types.I32 cell, yielding 1 on a match and 0 otherwise",
			regs: regs{1: ssa.TypeRef, 2: ssa.TypeI1},
			op:   ssa.Operation{Op: ssa.OpRefTest, Shape: ssa.Shape{Elem: types.KindI32, Index: 3}, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows: func() []asm.Instruction {
				rows := []asm.Instruction{target.LSRI(target.X16, reg(ssa.TypeRef, 1), 49)}
				rows = append(rows, target.LDI(target.X17, types.Mark(types.KindI32)>>49)...)
				rows = append(rows, target.CMP(target.X16, target.X17), target.BCondLabel(target.CondEQ, asm.Label(4)))
				rows = append(rows, cell(types.I32(0), asm.Label(2))...)
				return append(rows, target.LDI(reg(ssa.TypeI1, 2), 1)[0], target.BLabel(asm.Label(3)),
					target.LDI(reg(ssa.TypeI1, 2), 0)[0])
			}(),
			lower: true,
		},
		{
			name: "ref.test of an f64 matches every word but the seven tagged positive NaNs, or a heap types.F64 cell",
			regs: regs{1: ssa.TypeRef, 2: ssa.TypeI1},
			op:   ssa.Operation{Op: ssa.OpRefTest, Shape: ssa.Shape{Elem: types.KindF64, Index: 3}, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows: func() []asm.Instruction {
				rows := []asm.Instruction{target.LSRI(target.X16, reg(ssa.TypeRef, 1), 49)}
				rows = append(rows, target.LDI(target.X17, 0x3FF9)...)
				rows = append(rows, target.SUB(target.X16, target.X16, target.X17), target.CMPI(target.X16, 6), target.BCondLabel(target.CondHI, asm.Label(4)),
					target.ADD(target.X16, target.X16, target.X17))
				rows = append(rows, cell(types.F64(0), asm.Label(2))...)
				return append(rows, target.LDI(reg(ssa.TypeI1, 2), 1)[0], target.BLabel(asm.Label(3)),
					target.LDI(reg(ssa.TypeI1, 2), 0)[0])
			}(),
			lower: true,
		},
		{
			name: "ref.test of an i64 matches its inline tag or a heap types.I64, promoted or a cell",
			regs: regs{1: ssa.TypeRef, 2: ssa.TypeI1},
			op:   ssa.Operation{Op: ssa.OpRefTest, Shape: ssa.Shape{Elem: types.KindI64, Index: 3}, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows: func() []asm.Instruction {
				rows := []asm.Instruction{target.LSRI(target.X16, reg(ssa.TypeRef, 1), 49)}
				rows = append(rows, target.LDI(target.X17, types.Mark(types.KindI64)>>49)...)
				rows = append(rows, target.CMP(target.X16, target.X17), target.BCondLabel(target.CondEQ, asm.Label(4)))
				rows = append(rows, cell(types.I64(0), asm.Label(2))...)
				return append(rows, target.LDI(reg(ssa.TypeI1, 2), 1)[0], target.BLabel(asm.Label(3)),
					target.LDI(reg(ssa.TypeI1, 2), 0)[0])
			}(),
			lower: true,
		},
		{
			name: "ref.cast of an i8 traps unless the word is an inline i8 or a heap types.I8 cell, and keeps the word",
			regs: regs{1: ssa.TypeRef, 2: ssa.TypeRef},
			op:   ssa.Operation{Op: ssa.OpRefCast, Shape: ssa.Shape{Elem: types.KindI8, Index: 3}, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows: func() []asm.Instruction {
				rows := []asm.Instruction{target.LSRI(target.X16, reg(ssa.TypeRef, 1), 49)}
				rows = append(rows, target.LDI(target.X17, types.Mark(types.KindI8)>>49)...)
				rows = append(rows, target.CMP(target.X16, target.X17), target.BCondLabel(target.CondEQ, asm.Label(2)))
				rows = append(rows, cell(types.I8(0), exit)...)
				return append(rows, target.MOV(reg(ssa.TypeRef, 2), reg(ssa.TypeRef, 1)))
			}(),
			lower: true,
		},
		{
			name: "ref.test declines a type that is not scalar",
			regs: regs{1: ssa.TypeRef, 2: ssa.TypeI1},
			op:   ssa.Operation{Op: ssa.OpRefTest, Shape: ssa.Shape{Elem: types.KindRef, Index: 3}, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
		},
		{
			name: "ref.cast declines a type that is not scalar",
			regs: regs{1: ssa.TypeRef, 2: ssa.TypeRef},
			op:   ssa.Operation{Op: ssa.OpRefCast, Shape: ssa.Shape{Elem: types.KindRef, Index: 3}, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
		},
		{
			name: "ref.test declines an operand that is not a ref",
			regs: regs{1: i32, 2: ssa.TypeI1},
			op:   ssa.Operation{Op: ssa.OpRefTest, Shape: ssa.Shape{Elem: types.KindI32, Index: 3}, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
		},
		{
			name:  "ref.test of a struct type hits on its itab and declared type, misses on a word that is no reference, and serves any other object",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeI1},
			op:    ssa.Operation{Op: ssa.OpRefTest, Shape: castStruct, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows:  reference(reg(ssa.TypeI1, 2), []repr{{jit.Itab((*types.Struct)(nil)), jit.OffsetStructTyp}}, castStruct.Type, asm.Label(6), exit, resume, false),
			lower: true,
		},
		{
			name:  "ref.test of a map type hits on its itab and declared type",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeI1},
			op:    ssa.Operation{Op: ssa.OpRefTest, Shape: castMap, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows:  reference(reg(ssa.TypeI1, 2), []repr{{jit.Itab((*types.Map)(nil)), jit.OffsetMapTyp}}, castMap.Type, asm.Label(6), exit, resume, false),
			lower: true,
		},
		{
			name: "ref.test of a function type admits a function and a closure, each by its own declared type",
			regs: regs{1: ssa.TypeRef, 2: ssa.TypeI1},
			op:   ssa.Operation{Op: ssa.OpRefTest, Shape: castFunc, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows: reference(reg(ssa.TypeI1, 2), []repr{
				{jit.Itab((*types.Function)(nil)), jit.OffsetFunctionTyp},
				{jit.Itab((*types.Closure)(nil)), jit.OffsetClosureTyp},
			}, castFunc.Type, asm.Label(6), exit, resume, false),
			lower: true,
		},
		{
			name: "ref.test of an array type of references admits an array by its declared type",
			regs: regs{1: ssa.TypeRef, 2: ssa.TypeI1},
			op:   ssa.Operation{Op: ssa.OpRefTest, Shape: castArray, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows: reference(reg(ssa.TypeI1, 2), []repr{
				{jit.Itab((*types.Array)(nil)), jit.OffsetArrayTyp},
			}, castArray.Type, asm.Label(6), exit, resume, false),
			lower: true,
		},
		{
			name: "ref.test of an array type of any admits an array by its declared type alone, with no itab-only entry",
			regs: regs{1: ssa.TypeRef, 2: ssa.TypeI1},
			op:   ssa.Operation{Op: ssa.OpRefTest, Shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindAny, Index: 3, Type: castArray.Type}, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows: reference(reg(ssa.TypeI1, 2), []repr{
				{jit.Itab((*types.Array)(nil)), jit.OffsetArrayTyp},
			}, castArray.Type, asm.Label(6), exit, resume, false),
			lower: true,
		},
		{
			name: "ref.test of an array type of a scalar admits the typed array of its kind by itab alone",
			regs: regs{1: ssa.TypeRef, 2: ssa.TypeI1},
			op:   ssa.Operation{Op: ssa.OpRefTest, Shape: ssa.Shape{Form: ssa.FormArray, Elem: types.KindI32, Index: 3, Type: castArray.Type}, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows: reference(reg(ssa.TypeI1, 2), []repr{
				{jit.Itab(types.TypedArray[int32](nil)), noType},
			}, castArray.Type, asm.Label(6), exit, resume, false),
			lower: true,
		},
		{
			name:  "ref.test of the string type is decided by the itab of a String alone",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeI1},
			op:    ssa.Operation{Op: ssa.OpRefTest, Shape: ssa.Shape{Form: ssa.FormString, Elem: types.KindRef, Index: 3}, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows:  reference(reg(ssa.TypeI1, 2), []repr{{jit.Itab(types.String("")), noType}}, 0, asm.Label(6), exit, asm.Label(5), true),
			lower: true,
		},
		{
			name:  "ref.test of the error type is decided by the itab of an Error alone",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeI1},
			op:    ssa.Operation{Op: ssa.OpRefTest, Shape: ssa.Shape{Form: ssa.FormError, Elem: types.KindRef, Index: 3}, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows:  reference(reg(ssa.TypeI1, 2), []repr{{jit.Itab((*types.Error)(nil)), noType}}, 0, asm.Label(6), exit, asm.Label(5), true),
			lower: true,
		},
		{
			name:  "ref.cast of a struct type keeps the word of a hit, traps on a miss, and serves any other object",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef},
			op:    ssa.Operation{Op: ssa.OpRefCast, Shape: castStruct, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows:  castRows(reg(ssa.TypeRef, 2), reg(ssa.TypeRef, 1), []repr{{jit.Itab((*types.Struct)(nil)), jit.OffsetStructTyp}}, castStruct.Type, exit, resume),
			lower: true,
		},
		{
			name:  "ref.cast of the string type keeps the word of a String and traps on any other word, which its itab decides",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef},
			op:    ssa.Operation{Op: ssa.OpRefCast, Shape: ssa.Shape{Form: ssa.FormString, Elem: types.KindRef, Index: 3}, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows:  append(chain([]repr{{jit.Itab(types.String("")), noType}}, 0, asm.Label(3), asm.Label(2), asm.Label(4), asm.Label(6)), target.BLabel(asm.Label(3)), target.MOV(reg(ssa.TypeRef, 2), reg(ssa.TypeRef, 1)), target.BLabel(asm.Label(5)), target.BLabel(exit)),
			lower: true,
		},
		{
			name:  "ref.cast of any keeps every word",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeRef},
			op:    ssa.Operation{Op: ssa.OpRefCast, Shape: ssa.Shape{Form: ssa.FormAny, Elem: types.KindRef, Index: 3}, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows:  []asm.Instruction{target.MOV(reg(ssa.TypeRef, 2), reg(ssa.TypeRef, 1))},
			lower: true,
		},
		{
			name:  "ref.test of any is 1 for every word, as the cast to any is",
			regs:  regs{1: ssa.TypeRef, 2: ssa.TypeI1},
			op:    ssa.Operation{Op: ssa.OpRefTest, Shape: ssa.Shape{Form: ssa.FormAny, Elem: types.KindRef, Index: 3}, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows:  target.LDI(reg(ssa.TypeI1, 2), 1),
			lower: true,
		},
	}...)

	// casts unbox a scalar ref.cast's word after its kind check: a word of the
	// Ref tag reads its heap cell's data pointer at the cell's width, any
	// other the inline payload.
	for _, c := range []struct {
		kind  types.Kind
		cell  types.Value
		typ   ssa.Type
		heap  func(dst, base asm.Reg, offset int16) asm.Instruction
		other func(dst asm.VReg) []asm.Instruction
	}{
		{types.KindI1, types.I1(false), ssa.TypeI1, target.LDRB, func(dst asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.UXTW(dst, reg(ssa.TypeRef, 1))}
		}},
		{types.KindI8, types.I8(0), ssa.TypeI8, target.LDRSB, func(dst asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.UXTW(dst, reg(ssa.TypeRef, 1))}
		}},
		{types.KindI32, types.I32(0), ssa.TypeI32, target.LDR, func(dst asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.UXTW(dst, reg(ssa.TypeRef, 1))}
		}},
		{types.KindF32, types.F32(0), ssa.TypeF32, target.LDR, func(dst asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.UXTW(target.W16, reg(ssa.TypeRef, 1)), target.FMOV(dst, target.W16)}
		}},
	} {
		tests = append(tests, test{
			name: "ref.cast of " + c.kind.String() + " into a " + c.kind.String() + " unboxes its inline payload or heap cell",
			regs: regs{1: ssa.TypeRef, 2: c.typ},
			op:   ssa.Operation{Op: ssa.OpRefCast, Shape: ssa.Shape{Elem: c.kind, Index: 3}, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows: func() []asm.Instruction {
				dst := reg(c.typ, 2)
				rows := []asm.Instruction{target.LSRI(target.X16, reg(ssa.TypeRef, 1), 49)}
				rows = append(rows, target.LDI(target.X17, types.Mark(c.kind)>>49)...)
				rows = append(rows, target.CMP(target.X16, target.X17), target.BCondLabel(target.CondEQ, asm.Label(2)))
				rows = append(rows, cell(c.cell, exit)...)
				rows = append(rows, target.LSRI(target.X16, reg(ssa.TypeRef, 1), 49))
				rows = append(rows, target.LDI(target.X17, types.Mark(types.KindRef)>>49)...)
				rows = append(rows, target.CMP(target.X16, target.X17), target.BCondLabel(target.CondNE, asm.Label(3)),
					target.SBFX(vr(2), reg(ssa.TypeRef, 1), 0, 32), target.LSLI(vr(2), vr(2), 4),
					target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
					target.ADD(vr(2), target.X16, vr(2)),
					target.LDR(target.X16, vr(2), int16(jit.OffsetData)),
					c.heap(dst, target.X16, 0), target.BLabel(asm.Label(4)))
				return append(rows, c.other(dst)...)
			}(),
			lower: true,
		})
	}
	tests = append(tests, test{
		name: "ref.cast of f64 into an f64 unboxes its inline word or heap cell",
		regs: regs{1: ssa.TypeRef, 2: f64},
		op:   ssa.Operation{Op: ssa.OpRefCast, Shape: ssa.Shape{Elem: types.KindF64, Index: 3}, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
		rows: func() []asm.Instruction {
			rows := []asm.Instruction{target.LSRI(target.X16, reg(ssa.TypeRef, 1), 49)}
			rows = append(rows, target.LDI(target.X17, 0x3FF9)...)
			rows = append(rows, target.SUB(target.X16, target.X16, target.X17), target.CMPI(target.X16, 6), target.BCondLabel(target.CondHI, asm.Label(2)),
				target.ADD(target.X16, target.X16, target.X17))
			rows = append(rows, cell(types.F64(0), exit)...)
			rows = append(rows, target.LSRI(target.X16, reg(ssa.TypeRef, 1), 49))
			rows = append(rows, target.LDI(target.X17, types.Mark(types.KindRef)>>49)...)
			return append(append(rows, target.CMP(target.X16, target.X17), target.BCondLabel(target.CondNE, asm.Label(3)),
				target.SBFX(vr(2), reg(ssa.TypeRef, 1), 0, 32), target.LSLI(vr(2), vr(2), 4),
				target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
				target.ADD(vr(2), target.X16, vr(2)),
				target.LDR(target.X16, vr(2), int16(jit.OffsetData)),
				target.LDR(reg(f64, 2), target.X16, 0), target.BLabel(asm.Label(4))),
				target.FMOV(reg(f64, 2), reg(ssa.TypeRef, 1)))
		}(),
		lower: true,
	})
	tests = append(tests, test{
		name: "ref.cast of i64 into an i64 traps on a miss, then unboxes through the guard's i64 body",
		regs: regs{1: ssa.TypeRef, 2: i64},
		op:   ssa.Operation{Op: ssa.OpRefCast, Shape: ssa.Shape{Elem: types.KindI64, Index: 3}, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
		rows: func() []asm.Instruction {
			rows := []asm.Instruction{target.LSRI(target.X16, reg(ssa.TypeRef, 1), 49)}
			rows = append(rows, target.LDI(target.X17, types.Mark(types.KindI64)>>49)...)
			rows = append(rows, target.CMP(target.X16, target.X17), target.BCondLabel(target.CondEQ, asm.Label(2)))
			rows = append(rows, cell(types.I64(0), exit)...)
			rows = append(rows, target.LSRI(target.X16, reg(ssa.TypeRef, 1), 49), target.TSTI(target.X16, 1), target.BCondLabel(target.CondEQ, asm.Label(3)))
			rows = append(rows, target.LDI(target.X17, types.Mark(types.KindRef)>>49)...)
			rows = append(rows, target.CMP(target.X16, target.X17), target.BCondLabel(target.CondNE, asm.Label(3)),
				target.SBFX(vr(2), reg(ssa.TypeRef, 1), 0, 32), target.LSLI(vr(2), vr(2), 4),
				target.LDR(target.X16, arm64.Ctx, int16(jit.OffsetHeap)),
				target.ADD(vr(2), target.X16, vr(2)),
				target.LDR(target.X16, vr(2), 0))
			rows = append(rows, target.LDI(target.X17, uint64(jit.Itab(types.I64(0))))...)
			return append(rows, target.CMP(target.X16, target.X17), target.BCondLabel(target.CondNE, exit),
				target.LDR(reg(i64, 2), vr(2), int16(jit.OffsetData)), target.LDR(reg(i64, 2), reg(i64, 2), 0), target.BLabel(asm.Label(4)),
				target.SBFX(reg(i64, 2), reg(ssa.TypeRef, 1), 0, 49))
		}(),
		lower: true,
	})

	// guard.kind of a boxed word unboxes only a scalar held inline, which a heap
	// cell could change behind it, and an i64 cell outside the inline range.
	for _, c := range []struct {
		kind types.Kind
		typ  ssa.Type
		more func(dst asm.VReg) []asm.Instruction
	}{
		{types.KindI1, ssa.TypeI1, func(dst asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.UXTW(dst, reg(ssa.TypeRef, 1))}
		}},
		{types.KindI8, ssa.TypeI8, func(dst asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.UXTW(dst, reg(ssa.TypeRef, 1))}
		}},
		{types.KindI32, ssa.TypeI32, func(dst asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.UXTW(dst, reg(ssa.TypeRef, 1))}
		}},
		{types.KindF32, ssa.TypeF32, func(dst asm.VReg) []asm.Instruction {
			return []asm.Instruction{target.UXTW(target.W16, reg(ssa.TypeRef, 1)), target.FMOV(dst, target.W16)}
		}},
	} {
		tests = append(tests, test{
			name: "guard.kind of " + c.kind.String() + " into a " + c.kind.String() + " deopts unless the word holds it inline",
			regs: regs{1: ssa.TypeRef, 2: c.typ},
			op:   ssa.Operation{Op: ssa.OpGuardKind, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
			rows: func() []asm.Instruction {
				rows := []asm.Instruction{target.LSRI(target.X16, reg(ssa.TypeRef, 1), 49)}
				rows = append(rows, target.LDI(target.X17, types.Mark(c.kind)>>49)...)
				rows = append(rows, target.CMP(target.X16, target.X17), target.BCondLabel(target.CondEQ, asm.Label(2)), target.BLabel(exit))
				return append(rows, c.more(reg(c.typ, 2))...)
			}(),
			lower: true,
		})
	}
	tests = append(tests, test{
		name: "guard.kind of f64 into an f64 deopts on a tagged word, the Ref tag included",
		regs: regs{1: ssa.TypeRef, 2: f64},
		op:   ssa.Operation{Op: ssa.OpGuardKind, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
		rows: func() []asm.Instruction {
			rows := []asm.Instruction{target.LSRI(target.X16, reg(ssa.TypeRef, 1), 49)}
			rows = append(rows, target.LDI(target.X17, 0x3FF9)...)
			return append(rows, target.SUB(target.X16, target.X16, target.X17), target.CMPI(target.X16, 6), target.BCondLabel(target.CondHI, asm.Label(2)), target.ADD(target.X16, target.X16, target.X17), target.BLabel(exit),
				target.FMOV(reg(f64, 2), reg(ssa.TypeRef, 1)))
		}(),
		lower: true,
	})
	tests = append(tests, test{
		name: "guard.kind of i64 into an i64 unboxes an inline word, and deopts on the rest, a wide i64's cell included",
		regs: regs{1: ssa.TypeRef, 2: i64},
		op:   ssa.Operation{Op: ssa.OpGuardKind, Args: []ssa.Value{1}, Results: []ssa.Value{2}},
		rows: func() []asm.Instruction {
			rows := []asm.Instruction{target.LSRI(target.X16, reg(ssa.TypeRef, 1), 49)}
			rows = append(rows, target.LDI(target.X17, types.Mark(types.KindI64)>>49)...)
			return append(rows, target.CMP(target.X16, target.X17), target.BCondLabel(target.CondEQ, asm.Label(2)), target.BLabel(exit),
				target.SBFX(reg(i64, 2), reg(ssa.TypeRef, 1), 0, 49))
		}(),
		lower: true,
	})

	iv := func(n int, w asm.RegWidth) asm.VReg { return asm.NewVReg(int32(-2-n), asm.RegTypeInt, w) }
	fv := func(n int, w asm.RegWidth) asm.VReg { return asm.NewVReg(int32(-2-n), asm.RegTypeFloat, w) }
	for _, c := range []struct {
		op    ssa.Op
		cond  ssa.Cond
		typ   ssa.Type
		width asm.RegWidth
	}{
		{ssa.OpIntCtz, 0, i32, asm.Width32}, {ssa.OpIntCtz, 0, i64, asm.Width64},
	} {
		tests = append(tests, test{
			name: c.op.String() + " " + c.cond.String(),
			regs: regs{1: c.typ, 2: c.typ},
			op:   exec(c.op, c.cond, 1),
			rows: []asm.Instruction{
				target.RBIT(iv(0, c.width), reg(c.typ, 1)),
				target.CLZ(reg(c.typ, 2), iv(0, c.width)),
			}, lower: true,
		})
	}
	for _, c := range []struct {
		op    ssa.Op
		cond  ssa.Cond
		typ   ssa.Type
		width asm.RegWidth
	}{
		{ssa.OpIntPopcnt, 0, i32, asm.Width32}, {ssa.OpIntPopcnt, 0, i64, asm.Width64},
	} {
		tests = append(tests, test{
			name: c.op.String() + " " + c.cond.String(),
			regs: regs{1: c.typ, 2: c.typ},
			op:   exec(c.op, c.cond, 1),
			rows: []asm.Instruction{
				target.FMOV(fv(0, c.width), reg(c.typ, 1)),
				target.CNT(fv(1, c.width), fv(0, c.width)),
				target.ADDV(fv(2, c.width), fv(1, c.width)),
				target.FMOV(reg(c.typ, 2), fv(2, c.width)),
			}, lower: true,
		})
	}
	for _, c := range []struct {
		op    ssa.Op
		cond  ssa.Cond
		typ   ssa.Type
		width asm.RegWidth
	}{
		{ssa.OpIntRotl, 0, i32, asm.Width32}, {ssa.OpIntRotl, 0, i64, asm.Width64},
	} {
		tests = append(tests, test{
			name: c.op.String() + " " + c.cond.String(),
			regs: regs{1: c.typ, 2: c.typ, 3: c.typ},
			op:   exec(c.op, c.cond, 1, 2),
			rows: []asm.Instruction{
				target.NEG(iv(0, c.width), reg(c.typ, 2)),
				target.ROR(reg(c.typ, 3), reg(c.typ, 1), iv(0, c.width)),
			}, lower: true,
		})
	}
	for _, c := range []struct {
		op      ssa.Op
		cond    ssa.Cond
		typ     ssa.Type
		width   asm.RegWidth
		signBit uint64
		magMask uint64
		// canonical makes the f64 magnitude's positive NaN BoxedNaN.
		canonical []asm.Instruction
	}{
		{ssa.OpFloatCopysign, 0, f32, asm.Width32, 1 << 31, 1<<31 - 1, nil},
		{ssa.OpFloatCopysign, 0, f64, asm.Width64, 1 << 63, 1<<63 - 1, canonical(iv(0, asm.Width64))},
	} {
		tests = append(tests, test{
			name: c.op.String() + " " + c.cond.String(),
			regs: regs{1: c.typ, 2: c.typ, 3: c.typ},
			op:   exec(c.op, c.cond, 1, 2),
			rows: slices.Concat(
				[]asm.Instruction{target.FMOV(iv(0, c.width), reg(c.typ, 1))},
				c.canonical,
				[]asm.Instruction{
					target.FMOV(iv(1, c.width), reg(c.typ, 2)),
					target.ANDI(iv(0, c.width), iv(0, c.width), c.magMask),
					target.ANDI(iv(1, c.width), iv(1, c.width), c.signBit),
					target.ORR(iv(0, c.width), iv(0, c.width), iv(1, c.width)),
					target.FMOV(reg(c.typ, 3), iv(0, c.width)),
				},
			), lower: true,
		})
	}

	type walk struct {
		data, ctrl, slots, mask, index, tag, free, state, slot, word int
		step                                                         asm.Label
	}
	intMap := func(key, elem types.Kind) *ssa.Operation {
		return &ssa.Operation{Op: ssa.OpGuardShape, Shape: ssa.Shape{Form: ssa.FormMap, Key: key, Elem: elem}, Args: []ssa.Value{1}, Results: []ssa.Value{2}}
	}

	ref, mapped := ssa.TypeRef, func(kind ssa.Op, results int, args ...ssa.Value) ssa.Operation {
		op := ssa.Operation{Op: kind, Args: args}
		for i := range results {
			op.Results = append(op.Results, ssa.Value(len(args)+2+i))
		}
		return op
	}
	tests = append(tests, []test{
		{
			name: "map.get declines an f64 operand of an f32 map",
			regs: regs{1: ref, 2: ref, 3: f64, 4: i32}, guard: intMap(types.KindF32, types.KindI32),
			op: mapped(ssa.OpMapGet, 1, 2, 3),
		},
		{
			name: "map.get declines a scalar operand of a string map",
			regs: regs{1: ref, 2: ref, 3: i32, 4: i32}, guard: intMap(types.KindRef, types.KindI32),
			op: mapped(ssa.OpMapGet, 1, 2, 3),
		},
		{
			name: "map.get declines a reference operand of an i32 map",
			regs: regs{1: ref, 2: ref, 3: ref, 4: i32}, guard: intMap(types.KindI32, types.KindI32),
			op: mapped(ssa.OpMapGet, 1, 2, 3),
		},
		{
			name: "map.get declines a map that carries no shape guard",
			regs: regs{1: ref, 3: i32, 4: i32},
			op:   mapped(ssa.OpMapGet, 1, 1, 3),
		},
		{
			name: "map.get declines a key whose type is not the map's key kind",
			regs: regs{1: ref, 2: ref, 3: i64, 4: i32}, guard: intMap(types.KindI32, types.KindI32),
			op: mapped(ssa.OpMapGet, 1, 2, 3),
		},
		{
			name: "map.get declines an i64 element, which is not a raw word",
			regs: regs{1: ref, 2: ref, 3: i32, 4: i64}, guard: intMap(types.KindI32, types.KindI64),
			op: mapped(ssa.OpMapGet, 1, 2, 3),
		},
		{
			name: "map.get declines a result of another kind than the map's element",
			regs: regs{1: ref, 2: ref, 3: i32, 4: f64}, guard: intMap(types.KindI32, types.KindI32),
			op: mapped(ssa.OpMapGet, 1, 2, 3),
		},
		{
			name: "map.set declines an i64 value, whose boxing may exit",
			regs: regs{1: ref, 2: ref, 3: i32, 4: i64}, guard: intMap(types.KindI32, types.KindRef),
			op: ssa.Operation{Op: ssa.OpMapSet, Args: []ssa.Value{2, 3, 4}},
		},
		{
			name: "map.delete declines a map that carries no shape guard",
			regs: regs{1: ref, 3: i32},
			op:   ssa.Operation{Op: ssa.OpMapDelete, Args: []ssa.Value{1, 3}},
		},
		{
			name: "map.len declines an array's shape",
			regs: regs{1: ref, 2: ref, 3: i32}, guard: &i32array,
			op: ssa.Operation{Op: ssa.OpMapLen, Args: []ssa.Value{2}, Results: []ssa.Value{3}},
		},
	}...)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, a := arm64.New(), asm.New(target.New())
			tt.layout.Continuation = continuation
			m.Prologue(a, regs{}, tt.layout, nil)
			if tt.guard != nil {
				require.True(t, lowers(m, a, *tt.guard, tt.regs))
			}
			if tt.slice != nil {
				require.True(t, lowers(m, a, *tt.slice, tt.regs))
			}
			if tt.bound != nil {
				require.True(t, lowers(m, a, *tt.bound, tt.regs))
			}
			var s compile.Driver = tt.regs
			if tt.fuse {
				s = fused{tt.regs}
			}
			if tt.consts != nil || tt.objects != nil {
				s = known{Driver: s, words: tt.consts, objects: tt.objects}
			}
			start := len(a.Rows())
			require.Equal(t, tt.lower, lowers(m, a, tt.op, s))
			if tt.lower {
				require.Equal(t, relabel(tt.rows), relabel(a.Rows()[start:]))
			}
		})
	}

}

func TestMachine_Enter(t *testing.T) {
	// The stub calls the body through its record's Entry, a rewind entry Go
	// wrote there, or the body's own entry when Go wrote zero; the call
	// label is the third, past the body's entry and the stub's own.
	call := asm.Label(3)
	enter := func(entry asm.Label) []asm.Instruction {
		return []asm.Instruction{
			target.LDR(target.X16, target.X27, int16(jit.RecordEntry)),
			target.CBNZLabel(target.X16, call),
			target.ADRLabel(target.X16, entry),
			target.BLR(target.X16),
		}
	}

	t.Run("loads the pinned registers, calls the body, and returns with no results", func(t *testing.T) {
		m, a := arm64.New(), asm.New(target.New())
		m.Prologue(a, regs{}, compile.Layout{}, nil)
		m.Epilogue()
		start := len(a.Rows())
		label := m.Enter()

		entry := asm.Label(1)
		require.Equal(t, []asm.Instruction{
			target.LDR(target.X25, arm64.Ctx, int16(jit.OffsetFB)),
			target.LDR(target.X27, arm64.Ctx, int16(jit.OffsetNext)),
			target.LDR(target.X24, arm64.Ctx, int16(jit.OffsetBudget)),
			target.SUBI(target.SP, target.SP, 16),
			target.STR(target.LR, target.SP, 8),
		}, a.Rows()[start:start+5])
		require.Equal(t, enter(entry), a.Rows()[start+5:start+9])
		require.Equal(t, []asm.Instruction{
			target.STR(target.X24, arm64.Ctx, int16(jit.OffsetBudget)),
			target.LDR(target.LR, target.SP, 8),
			target.ADDI(target.SP, target.SP, 16),
			target.RET(),
		}, a.Rows()[start+9:])

		code, err := a.Build()
		require.NoError(t, err)
		off, ok := a.Offset(label)
		require.True(t, ok)
		require.Equal(t, start*4, off)
		require.Len(t, code, len(a.Rows())*4)
	})

	t.Run("stages register results raw in Context.Results for Go to box, leaving every slot", func(t *testing.T) {
		head := slices.Concat([]asm.Instruction{
			target.LDR(target.X25, arm64.Ctx, int16(jit.OffsetFB)),
			target.LDR(target.X27, arm64.Ctx, int16(jit.OffsetNext)),
			target.LDR(target.X24, arm64.Ctx, int16(jit.OffsetBudget)),
			target.SUBI(target.SP, target.SP, 16),
			target.STR(target.LR, target.SP, 8),
		}, enter(1), []asm.Instruction{target.STR(target.X24, arm64.Ctx, int16(jit.OffsetBudget))})
		tail := []asm.Instruction{
			target.LDR(target.LR, target.SP, 8),
			target.ADDI(target.SP, target.SP, 16),
			target.RET(),
		}
		for _, c := range []struct {
			results []types.Kind
			body    []asm.Instruction
		}{
			{[]types.Kind{types.KindI32, types.KindRef}, []asm.Instruction{target.STP(target.X0, target.X1, arm64.Ctx, int16(jit.OffsetResults))}},
			{[]types.Kind{types.KindF64}, []asm.Instruction{target.STR(target.X0, arm64.Ctx, int16(jit.OffsetResults))}},
			{[]types.Kind{types.KindI64}, []asm.Instruction{target.STR(target.X0, arm64.Ctx, int16(jit.OffsetResults))}},
		} {
			m, a := arm64.New(), asm.New(target.New())
			m.Prologue(a, regs{}, compile.Layout{Registers: c.results}, nil)
			m.Epilogue()
			start := len(a.Rows())
			m.Enter()
			require.Equal(t, slices.Concat(head, c.body, tail), a.Rows()[start:])
		}
	})

	t.Run("loads and unboxes register-passed parameters from their slots before the body", func(t *testing.T) {
		pin := []asm.Instruction{
			target.LDR(target.X25, arm64.Ctx, int16(jit.OffsetFB)),
			target.LDR(target.X27, arm64.Ctx, int16(jit.OffsetNext)),
			target.LDR(target.X24, arm64.Ctx, int16(jit.OffsetBudget)),
		}
		tail := slices.Concat([]asm.Instruction{
			target.SUBI(target.SP, target.SP, 16),
			target.STR(target.LR, target.SP, 8),
		}, enter(1), []asm.Instruction{
			target.STR(target.X24, arm64.Ctx, int16(jit.OffsetBudget)),
			target.LDR(target.LR, target.SP, 8),
			target.ADDI(target.SP, target.SP, 16),
			target.RET(),
		})
		narrow := []asm.Instruction{
			target.LDR(asm.NewPReg(target.X0.ID(), asm.RegTypeInt, asm.Width32), target.X25, 0),
			target.LDR(target.X1, target.X25, 8),
		}
		for _, c := range []struct {
			arguments []types.Kind
			loads     []asm.Instruction
		}{
			{[]types.Kind{types.KindI32, types.KindRef}, narrow},
			{[]types.Kind{types.KindF32, types.KindF64}, narrow},
			{[]types.Kind{types.KindI64}, []asm.Instruction{
				target.LDR(target.X0, target.X25, 0),
				target.SBFX(target.X0, target.X0, 0, 49),
			}},
		} {
			m, a := arm64.New(), asm.New(target.New())
			m.Prologue(a, regs{}, compile.Layout{Arguments: c.arguments}, nil)
			m.Epilogue()
			start := len(a.Rows())
			m.Enter()
			require.Equal(t, slices.Concat(pin, c.loads, tail), a.Rows()[start:])
		}
	})
}

func TestMachine_Exit(t *testing.T) {
	uses := []asm.VReg{asm.NewVReg(1, asm.RegTypeInt, asm.Width64), asm.NewVReg(2, asm.RegTypeFloat, asm.Width64)}
	rows := func(id uint64, stub uintptr) []asm.Instruction {
		return slices.Concat(
			[]asm.Instruction{
				target.STR(target.X27, arm64.Ctx, int16(jit.OffsetNext)),
				target.STR(target.X24, arm64.Ctx, int16(jit.OffsetBudget)),
			},
			target.LDI(target.X16, id),
			[]asm.Instruction{target.STR(target.X16, arm64.Ctx, int16(jit.OffsetExit))},
			[]asm.Instruction{
				target.LDR(target.X16, arm64.Ctx, int16(stub)),
				target.EXIT(target.X16),
				target.USE(uses[0]),
				target.USE(uses[1]),
			},
		)
	}

	for _, c := range []struct {
		name string
		id   int
		kind jit.Kind
		tail asm.Instruction
	}{
		{"suspends a resumable exit", 3, jit.ExitBridge, target.LDR(target.X24, arm64.Ctx, int16(jit.OffsetBudget))},
		{"never returns from a deopt", 4, jit.ExitDeopt, target.BRK(0)},
		{"suspends a call for the interpreter to run", 5, jit.ExitCall, target.LDR(target.X24, arm64.Ctx, int16(jit.OffsetBudget))},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := asm.New(target.New())
			(&arm64.Machine{Assembler: a}).Exit(c.id, c.kind, nil, uses)
			require.Equal(t, append(rows(uint64(c.id), jit.OffsetStub), c.tail), a.Rows())
		})
	}

	t.Run("saves only the integer registers of a function that holds no float", func(t *testing.T) {
		m, a := arm64.New(), asm.New(target.New())
		m.Prologue(a, regs{}, compile.Layout{Ints: true}, nil)
		start := len(a.Rows())
		m.Exit(3, jit.ExitBridge, nil, uses)
		require.Equal(t, append(rows(3, jit.OffsetInts), target.LDR(target.X24, arm64.Ctx, int16(jit.OffsetBudget))), a.Rows()[start:])
	})

	t.Run("hands its words to the interpreter in Context.Results", func(t *testing.T) {
		a := asm.New(target.New())
		(&arm64.Machine{Assembler: a}).Exit(6, jit.ExitBox, uses, nil)
		require.Equal(t, []asm.Instruction{
			target.STR(uses[0], arm64.Ctx, int16(jit.OffsetResults)),
			target.STR(uses[1], arm64.Ctx, int16(jit.OffsetResults)+8),
		}, a.Rows()[:2])
	})

	t.Run("buffers a release in Context while it has room, before it exits", func(t *testing.T) {
		a := asm.New(target.New())
		ref := asm.NewVReg(1, asm.RegTypeInt, asm.Width64)
		(&arm64.Machine{Assembler: a}).Exit(6, jit.ExitRelease, []asm.VReg{ref}, nil)
		full := asm.Label(0)
		require.Equal(t, relabel([]asm.Instruction{
			target.LDR(target.X17, arm64.Ctx, int16(jit.OffsetFree)),
			target.CBZLabel(target.X17, full),
			target.SUBI(target.X17, target.X17, 1),
			target.STR(target.X17, arm64.Ctx, int16(jit.OffsetFree)),
			target.LSLI(target.X17, target.X17, 3),
			target.ADD(target.X16, arm64.Ctx, target.X17),
			target.STR(ref, target.X16, int16(jit.OffsetReleased)),
			target.BLabel(full + 1),
			target.STR(ref, arm64.Ctx, int16(jit.OffsetResults)),
		}), relabel(a.Rows()[:9]))
	})
}

func TestMachine_Spill(t *testing.T) {
	a := asm.New(target.New())
	w := asm.NewVReg(1, asm.RegTypeInt, asm.Width32)
	(&arm64.Machine{Assembler: a}).Spill(w, 2)
	require.Equal(t, []asm.Instruction{target.New().Spill(w, 2)}, a.Rows())
}

func TestMachine_Results(t *testing.T) {
	a := asm.New(target.New())
	w := asm.NewVReg(1, asm.RegTypeInt, asm.Width32)
	d := asm.NewVReg(2, asm.RegTypeFloat, asm.Width64)
	(&arm64.Machine{Assembler: a}).Results([]asm.VReg{w, d})
	require.Equal(t, []asm.Instruction{
		target.LDR(w, arm64.Ctx, int16(jit.OffsetResults)),
		target.LDR(d, arm64.Ctx, int16(jit.OffsetResults)+8),
	}, a.Rows())
}

func TestMachine_Arch(t *testing.T) {
	require.Equal(t, target.New(), arm64.New().Arch())
}

func TestMachine_Reserve(t *testing.T) {
	t.Run("reserves the runtime and Go registers", func(t *testing.T) {
		require.Equal(t, target.X26, arm64.Ctx)
		require.Equal(t, []asm.PReg{target.X16, target.X17, target.X24, target.X25, target.X26, target.X27, target.X28}, arm64.New().Reserve())
	})

	t.Run("preserves the allocatable register bank and preference order", func(t *testing.T) {
		m := arm64.New()
		reserved := m.Reserve()
		var available []asm.PReg
		for _, r := range target.New().Registers(asm.RegTypeInt) {
			if !slices.Contains(reserved, r) {
				available = append(available, r)
			}
		}
		require.Equal(t, []asm.PReg{
			target.X0, target.X1, target.X2, target.X3, target.X4, target.X5, target.X6, target.X7,
			target.X8, target.X9, target.X10, target.X11, target.X12, target.X13, target.X14, target.X15,
			target.X19, target.X20, target.X21, target.X22, target.X23,
		}, available)
		for _, r := range target.New().Registers(asm.RegTypeFloat) {
			require.NotContains(t, reserved, r)
		}
	})

	t.Run("returns independently owned reservations", func(t *testing.T) {
		m := arm64.New()
		reserved := m.Reserve()
		reserved[0] = target.X0
		require.NotContains(t, m.Reserve(), target.X0)
		require.Contains(t, m.Reserve(), target.X16)
	})
}

func TestMachine_Move(t *testing.T) {
	a := asm.New(target.New())
	m := &arm64.Machine{Assembler: a}
	w1, w2 := asm.NewVReg(1, asm.RegTypeInt, asm.Width32), asm.NewVReg(2, asm.RegTypeInt, asm.Width32)
	d1, d2 := asm.NewVReg(3, asm.RegTypeFloat, asm.Width64), asm.NewVReg(4, asm.RegTypeFloat, asm.Width64)
	m.Move(w1, w2)
	m.Move(d1, d2)
	require.Equal(t, []asm.Instruction{target.MOV(w1, w2), target.FMOV(d1, d2)}, a.Rows())
}

func TestMachine_Const(t *testing.T) {
	w := asm.NewVReg(1, asm.RegTypeInt, asm.Width32)
	x := asm.NewVReg(2, asm.RegTypeInt, asm.Width64)
	f := asm.NewVReg(3, asm.RegTypeFloat, asm.Width32)
	d := asm.NewVReg(4, asm.RegTypeFloat, asm.Width64)
	for _, c := range []struct {
		name string
		dst  asm.VReg
		word uint64
		rows []asm.Instruction
	}{
		{"i1", w, 1, target.LDI(w, 1)},
		{"i8", w, uint64(uint32(0xFFFFFFFE)), target.LDI(w, uint64(uint32(0xFFFFFFFE)))},
		{"i32", w, uint64(uint32(0xFFFFFFF9)), target.LDI(w, uint64(uint32(0xFFFFFFF9)))},
		{"i64", x, 1 << 40, target.LDI(x, 1<<40)},
		{"wide i64", x, 0xCBF29CE484222325, []asm.Instruction{
			target.MOVZ(x, 0x2325, 0),
			target.MOVK(x, 0x8422, 16),
			target.MOVK(x, 0x9CE4, 32),
			target.MOVK(x, 0xCBF2, 48),
		}},
		{"f32", f, uint64(math.Float32bits(1.5)), append(target.LDI(target.X16, uint64(math.Float32bits(1.5))), target.FMOV(f, target.W16))},
		{"f32 by bank", f, uint64(math.Float32bits(1.5)) | 0xDEAD<<32, append(target.LDI(target.X16, uint64(math.Float32bits(1.5))), target.FMOV(f, target.W16))},
		{"f64", d, math.Float64bits(1.5), append(target.LDI(target.X16, math.Float64bits(1.5)), target.FMOV(d, target.X16))},
		{"ref", x, uint64(types.BoxRef(3)), target.LDI(x, uint64(types.BoxRef(3)))},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := asm.New(target.New())
			(&arm64.Machine{Assembler: a}).Const(c.dst, c.word)
			require.Equal(t, c.rows, a.Rows())
		})
	}
}

// fibonacci is fib(n) = n < 2 ? n : fib(n-1) + fib(n-2) at function
// address 2, calling itself through constant 0.
func fibonacci(t *testing.T) (*types.Function, transform.Module) {
	fib := function(t, []types.Type{types.TypeI32()}, nil, func(b *instr.Builder) {
		small := b.Label()
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 2).Emit(instr.I32_LT_S).BrIf(small)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 2).Emit(instr.I32_SUB).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		b.Emit(instr.I32_ADD).Emit(instr.RETURN)
		b.Bind(small).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
	})
	return fib, transform.Module{Constants: []types.Boxed{types.BoxRef(2)}, Objects: transform.Objects{2: {Function: fib}}}
}

func function(t testing.TB, params, locals []types.Type, emit func(*instr.Builder)) *types.Function {
	t.Helper()
	b := instr.NewBuilder()
	emit(b)
	code, err := b.Assemble()
	require.NoError(t, err)
	return &types.Function{
		Typ:    &types.FunctionType{Params: params, Returns: []types.Type{types.TypeI32()}},
		Locals: locals,
		Code:   instr.Marshal(code),
	}
}

func translate(t testing.TB, fn *types.Function) *ssa.Function {
	t.Helper()
	f, _, err := transform.Translate(transform.Module{}, nil, 1, fn, 0)
	require.NoError(t, err)
	return f
}

// lower builds f, the translation of fn at address (an OSR unit when osr),
// with m and publishes it. It returns the Go entry stub's address: what a
// fresh jit.Enter crosses into native code through, not the body's own
// address at offset 0 (what natives[address] holds for a native-to-native
// call: see the "records a nested native call" case, which links directly).
func lower(t testing.TB, m compile.Machine, f *ssa.Function, fn *types.Function, objects transform.Objects, address int, osr bool) (uintptr, []jit.Exit) {
	t.Helper()
	assembly, err := compile.Lower(pass.NewManager(), f, compile.Unit{Function: fn, Module: transform.Module{Objects: objects}, Address: address, OSR: osr}, m)
	require.NoError(t, err)
	buffer, err := asm.NewBuffer(target.New(), assembly.Bytes)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, buffer.Free()) })
	body := buffer.Address()
	return body + uintptr(assembly.Start), assembly.Exits
}

// enter is a context whose next activation has its frame at stack[0].
func enter(t testing.TB, stack []types.Boxed) *jit.Context {
	t.Helper()
	ctx, err := jit.NewContext(4096)
	require.NoError(t, err)
	ctx.FB = address(t, stack)
	ctx.Top = ctx.FB + uintptr(len(stack))*unsafe.Sizeof(stack[0])
	ctx.SetEdge(len(ctx.Records))
	ctx.Budget = 1000
	return ctx
}

// address is the base of s kept on the heap for the test's life: native code
// holds it as a uintptr, which a copied goroutine stack would leave dangling.
func address[T any](t testing.TB, s []T) uintptr {
	t.Cleanup(func() { runtime.KeepAlive(s) })
	return uintptr(unsafe.Pointer(&s[0]))
}

// ordered requires every fragment in rows, one after another.
func ordered(t *testing.T, rows []asm.Instruction, fragments ...[]asm.Instruction) {
	t.Helper()
	at := 0
	for i, want := range fragments {
		next := -1
		for j := at; j+len(want) <= len(rows); j++ {
			if reflect.DeepEqual(rows[j:j+len(want)], want) {
				next = j + len(want)
				break
			}
		}
		require.NotEqual(t, -1, next, "fragment %d %v is not past row %d of %v", i, want, at, rows)
		at = next
	}
}
