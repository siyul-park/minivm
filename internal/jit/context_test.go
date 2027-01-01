package jit_test

import (
	"runtime"
	"slices"
	"testing"
	"unsafe"

	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/asm/amd64"
	"github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/testenv"
	"github.com/stretchr/testify/require"
)

// native writes the machine code these tests run, in the instructions of one
// architecture.
type native struct {
	asm.Arch
	// ctx is the register the trampoline keeps the context in and sp the
	// stack pointer; a, b and f are two integer registers and a float one.
	ctx, sp, a, b, f asm.PReg
	// saved are the registers an exit saves, the float ones first.
	saved []asm.PReg
	// frame is how far prologue leaves sp below where Enter started.
	frame              int64
	prologue, epilogue []asm.Instruction

	// set loads n, its bits for a float register, which it loads by way of an
	// integer one.
	set         func(r asm.PReg, n int64) []asm.Instruction
	load, store func(r, base asm.PReg, offset uintptr) asm.Instruction
	address     func(r, base asm.PReg, offset int64) asm.Instruction
	add         func(dst, src asm.PReg) asm.Instruction
	// leave writes the exit id into the context and calls the stub it holds at
	// offset stub.
	leave func(id int64, stub uintptr) []asm.Instruction
}

// exit is the native side of the protocol: write the exit id into the
// context, then call the stub the state names.
func (n native) exit(id int64) []asm.Instruction {
	return n.leave(id, jit.OffsetStub)
}

// build encodes the rows of body one after another.
func (n native) build(t *testing.T, body ...[]asm.Instruction) []byte {
	t.Helper()
	a := asm.New(n.Arch)
	a.Emit(slices.Concat(body...)...)
	code, err := a.Build()
	require.NoError(t, err)
	return code
}

// link publishes body inside the frame any exiting activation owns.
func (n native) link(t *testing.T, body ...[]asm.Instruction) uintptr {
	t.Helper()
	code := n.build(t, n.prologue, slices.Concat(body...), n.epilogue)
	buffer, err := asm.NewBuffer(n.Arch, code)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, buffer.Free()) })
	return buffer.Address()
}

func grow(n int) int {
	var pad [64]byte
	if n == 0 {
		return int(pad[0])
	}
	return grow(n-1) + 1
}

func TestContext_Layout(t *testing.T) {
	tests := []struct {
		name string
		off  uintptr
		want uintptr
	}{
		{"state", unsafe.Offsetof(jit.Context{}.State), 0},
		{"record size", jit.SizeofRecord, 32},
		{"record fb", jit.RecordFB, 0},
		{"record sp", jit.RecordSP, 8},
		{"record pc", jit.RecordPC, 16},
		{"record entry", jit.RecordEntry, 24},
		{"unwind prompt", jit.UnwindPrompt, 0},
		{"unwind frames", jit.UnwindFrames, 8},
		{"unwind end", jit.UnwindEnd, 16},
		{"unwind params", jit.UnwindParams, 24},
		{"unwind prompts", jit.UnwindPrompts, 32},
		{"prompt size", jit.SizeofPrompt, 32},
		{"prompt next", jit.PromptNext, 0},
		{"prompt cont", jit.PromptCont, 8},
		{"prompt tags", jit.PromptTags, 16},
		{"prompt takes", jit.PromptTakes, 24},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, tt.off)
		})
	}
}

func TestEnter(t *testing.T) {
	t.Run("returns when the code returns", func(t *testing.T) {
		n := host(t)
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)

		require.False(t, jit.Enter(n.link(t), ctx))
	})

	t.Run("reports the exit id native code wrote", func(t *testing.T) {
		n := host(t)
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		code := n.link(t, n.set(n.a, 42), n.exit(7))

		require.True(t, jit.Enter(code, ctx))
		require.Equal(t, uint64(7), ctx.Exit())
		require.Equal(t, uint64(42), ctx.Reg(n.a))
	})

	t.Run("calls native code with the stack pointer aligned", func(t *testing.T) {
		n := host(t)
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		code := n.link(t, []asm.Instruction{n.address(n.a, n.sp, n.frame)}, n.exit(1))

		require.True(t, jit.Enter(code, ctx))
		stack := ctx.Reg(n.a)
		require.NotZero(t, stack)
		require.Zero(t, stack%16)
	})

	t.Run("handles a small stack allocation", func(t *testing.T) {
		n := host(t)
		ctx, err := jit.NewContext(8)
		require.NoError(t, err)

		require.False(t, jit.Enter(n.link(t), ctx))
	})

	t.Run("nests below a suspended activation", func(t *testing.T) {
		n := host(t)
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		outer := n.link(t,
			n.set(n.a, 1), []asm.Instruction{n.store(n.a, n.sp, 0)},
			n.exit(1),
			[]asm.Instruction{n.load(n.a, n.sp, 0)},
			n.exit(2),
		)
		inner := n.link(t, n.set(n.b, 2), []asm.Instruction{n.store(n.b, n.sp, 0)})

		require.True(t, jit.Enter(outer, ctx))
		require.False(t, jit.Enter(inner, ctx))
		require.True(t, jit.Resume(ctx))
		require.Equal(t, uint64(1), ctx.Reg(n.a))
		require.False(t, jit.Resume(ctx))
	})

	t.Run("abandoning a nested integer exit preserves the outer registers and resume address", func(t *testing.T) {
		n := host(t)
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		outer := n.link(t, n.set(n.f, 1), n.set(n.a, 1), n.exit(1), n.exit(2))
		inner := n.link(t, n.set(n.f, 2), n.set(n.a, 2), n.leave(3, jit.OffsetInts))

		require.True(t, jit.Enter(outer, ctx))
		require.True(t, jit.Enter(inner, ctx))
		ctx.Abandon()

		require.True(t, jit.Resume(ctx))
		require.Equal(t, uint64(2), ctx.Exit())
		require.Equal(t, uint64(1), ctx.Reg(n.a))
		require.Equal(t, uint64(1), ctx.Reg(n.f))
		require.False(t, jit.Resume(ctx))
	})
}

func TestResume(t *testing.T) {
	t.Run("returns when the resumed code returns", func(t *testing.T) {
		n := host(t)
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		code := n.link(t, n.exit(1))

		require.True(t, jit.Enter(code, ctx))
		require.False(t, jit.Resume(ctx))
	})

	t.Run("reports the next exit", func(t *testing.T) {
		n := host(t)
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		code := n.link(t, n.exit(1), n.exit(2))

		require.True(t, jit.Enter(code, ctx))
		require.True(t, jit.Resume(ctx))
		require.Equal(t, uint64(2), ctx.Exit())
	})

	t.Run("continues where the activation exited", func(t *testing.T) {
		n := host(t)
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		code := n.link(t,
			n.set(n.a, 42), n.set(n.b, 1),
			n.exit(1),
			[]asm.Instruction{n.add(n.a, n.b)},
			n.exit(2),
		)

		require.True(t, jit.Enter(code, ctx))
		require.True(t, jit.Resume(ctx))
		require.Equal(t, uint64(43), ctx.Reg(n.a))
		require.False(t, jit.Resume(ctx))
	})

	t.Run("restores every saved register after a nested activation ran", func(t *testing.T) {
		n := host(t)
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		fill := func(from int64) []asm.Instruction {
			var insts []asm.Instruction
			for i, r := range n.saved {
				insts = append(insts, n.set(r, from+int64(i))...)
			}
			return insts
		}
		outer := n.link(t, fill(1), n.exit(1), n.exit(2))
		nested := n.link(t, fill(1000), n.exit(1))

		// As reenter does: save the suspended state, run a nested
		// activation that writes every register, restore, and resume.
		require.True(t, jit.Enter(outer, ctx))
		state := ctx.State
		require.True(t, jit.Enter(nested, ctx))
		ctx.State = state
		require.True(t, jit.Resume(ctx))
		for i, r := range n.saved {
			require.Equal(t, uint64(1+i), ctx.Reg(r), r.String())
		}
		require.False(t, jit.Resume(ctx))
	})

	t.Run("survives Go stack growth and collection while suspended", func(t *testing.T) {
		n := host(t)
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		code := n.link(t,
			n.set(n.a, 3), []asm.Instruction{n.store(n.a, n.sp, 0)},
			n.exit(1),
			[]asm.Instruction{n.load(n.b, n.sp, 0), n.add(n.a, n.b)},
			n.exit(2),
		)

		require.True(t, jit.Enter(code, ctx))
		require.Equal(t, 1<<16, grow(1<<16))
		runtime.GC()
		require.True(t, jit.Resume(ctx))
		require.Equal(t, uint64(6), ctx.Reg(n.a))
		require.False(t, jit.Resume(ctx))
	})
}

func TestNewContext(t *testing.T) {
	t.Run("rejects an empty stack", func(t *testing.T) {
		_, err := jit.NewContext(0)
		require.ErrorIs(t, err, asm.ErrInvalidArgs)
	})

	t.Run("starts with no exit taken", func(t *testing.T) {
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		require.Zero(t, ctx.Exit())
	})

	t.Run("starts with no prompt", func(t *testing.T) {
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		require.Equal(t, uintptr(unsafe.Pointer(&ctx.Prompts[1])), ctx.Prompt)
	})

	t.Run("ends every prompt search below the first prompt", func(t *testing.T) {
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		require.Equal(t, jit.Prompt{Takes: ^uint64(0)}, ctx.Prompts[0])
	})

	t.Run("names the exit stub", func(t *testing.T) {
		n := host(t)
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		code := n.link(t, []asm.Instruction{n.load(n.a, n.ctx, jit.OffsetStub)}, n.exit(1))

		require.True(t, jit.Enter(code, ctx))
		require.NotZero(t, ctx.Reg(n.a))
	})
}

func TestContext_Level(t *testing.T) {
	t.Run("counts the records below Next", func(t *testing.T) {
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		require.Zero(t, ctx.Level())

		ctx.Next += 3 * jit.SizeofRecord
		require.Equal(t, 3, ctx.Level())
	})
}

func TestContext_SetLevel(t *testing.T) {
	t.Run("points Next at the record after n activations", func(t *testing.T) {
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)

		ctx.SetLevel(2)
		require.Equal(t, uintptr(unsafe.Pointer(&ctx.Records[2])), ctx.Next)
		require.Equal(t, 2, ctx.Level())
	})
}

func TestContext_Suspending(t *testing.T) {
	t.Run("returns the prompt a native suspension suspends to, in place, its body root's level, and the inner prompt a pad pops", func(t *testing.T) {
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		ctx.Prompts[2] = jit.Prompt{Next: uintptr(unsafe.Pointer(&ctx.Records[4])), Cont: 7, Tags: 1}
		ctx.Unwind.Prompt = uintptr(unsafe.Pointer(&ctx.Prompts[2]))
		ctx.Prompt = uintptr(unsafe.Pointer(&ctx.Prompts[5]))

		p, root, inner := ctx.Suspending()
		require.Same(t, &ctx.Prompts[2], p)
		require.Equal(t, 3, root)
		require.Equal(t, 1, inner, "Prompts[4], the innermost live prompt, is the second above Prompts[2]")
	})
}

func TestContext_Push(t *testing.T) {
	t.Run("pushes the prompt of the body the next activation runs", func(t *testing.T) {
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		ctx.SetLevel(2)

		p := ctx.Push(7, 0b10, ^uint64(0))
		require.Same(t, &ctx.Prompts[1], p)
		require.Equal(t, jit.Prompt{Next: uintptr(unsafe.Pointer(&ctx.Records[3])), Cont: 7, Tags: 0b10, Takes: ^uint64(0)}, *p, "the body the next activation runs ends its records at Next")
		require.Equal(t, uintptr(unsafe.Pointer(&ctx.Prompts[2])), ctx.Prompt)

		ctx.Truncate(2)
		require.Equal(t, uintptr(unsafe.Pointer(&ctx.Prompts[1])), ctx.Prompt, "an entry at its level pops it")
	})

	t.Run("holds the prompt of a body at every record", func(t *testing.T) {
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)

		for level := range ctx.Records {
			ctx.SetLevel(level)
			ctx.Push(uint64(level), 0, 0)
		}
		require.Equal(t, uintptr(unsafe.Pointer(&ctx.Prompts[0]))+uintptr(len(ctx.Records)+1)*jit.SizeofPrompt, ctx.Prompt)
	})
}

func TestContext_Truncate(t *testing.T) {
	// cursor is the address of ctx.Prompts[k], one past the table at its
	// length.
	cursor := func(ctx *jit.Context, k int) uintptr {
		return uintptr(unsafe.Pointer(&ctx.Prompts[0])) + uintptr(k)*jit.SizeofPrompt
	}
	// pushed is a context whose prompts are those of bodies at levels, in
	// push order, as a native RESUME pushes them.
	pushed := func(t *testing.T, levels ...int) *jit.Context {
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		for k, level := range levels {
			ctx.Prompts[k+1] = jit.Prompt{Next: uintptr(unsafe.Pointer(&ctx.Records[0])) + uintptr(level+1)*jit.SizeofRecord}
		}
		ctx.Prompt = cursor(ctx, len(levels)+1)
		return ctx
	}
	// full is a body at every record.
	full := make([]int, len(jit.Context{}.Prompts)-1)
	for level := range full {
		full[level] = level
	}
	tests := []struct {
		name   string
		levels []int
		n      int
		want   int
	}{
		{name: "drops the prompts of bodies at level n and above", levels: []int{0, 2, 3}, n: 2, want: 1},
		{name: "keeps an outer run's prompts when a nested entry at level n abandons", levels: []int{0, 1, 2, 2}, n: 2, want: 2},
		{name: "keeps the prompts of bodies below level n", levels: []int{0, 2}, n: 3, want: 2},
		{name: "drops every prompt at level 0", levels: []int{0, 1}, n: 0, want: 0},
		{name: "never drops past the live prompts", levels: nil, n: 4, want: 0},
		{name: "keeps a full table's prompts below level n", levels: full, n: len(jit.Context{}.Records), want: len(full)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := pushed(t, tt.levels...)
			ctx.Truncate(tt.n)
			require.Equal(t, cursor(ctx, tt.want+1), ctx.Prompt)
		})
	}
}

func TestContext_SetEdge(t *testing.T) {
	t.Run("points Edge at the record n activations in", func(t *testing.T) {
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)

		ctx.SetEdge(len(ctx.Records))
		require.Equal(t, uintptr(unsafe.Pointer(&ctx.Records[0]))+uintptr(len(ctx.Records))*jit.SizeofRecord, ctx.Edge)
	})
}

func TestContext_Read(t *testing.T) {
	t.Run("innermost register value reads the saved register file", func(t *testing.T) {
		n := host(t)
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		require.True(t, jit.Enter(n.link(t, n.set(n.a, 42), n.exit(1)), ctx))
		ctx.SetLevel(1)

		got := ctx.Read(0, jit.Value{Loc: asm.Loc{Reg: n.a}})
		require.Equal(t, uint64(42), got)
	})

	t.Run("outer activation reads the spill slot at the next record's SP", func(t *testing.T) {
		n := host(t)
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		code := n.link(t,
			n.set(n.b, 99),
			[]asm.Instruction{n.store(n.b, n.sp, 16), n.address(n.a, n.sp, 0)},
			n.exit(1),
		)

		require.True(t, jit.Enter(code, ctx))
		ctx.SetLevel(2)
		ctx.Records[1].SP = uintptr(ctx.Reg(n.a))

		got := ctx.Read(0, jit.Value{Loc: asm.Loc{Spilled: true, Slot: 2}})
		require.Equal(t, uint64(99), got)
	})

	t.Run("outer activation with a register location is a programmer error", func(t *testing.T) {
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		ctx.SetLevel(2)

		require.Panics(t, func() { ctx.Read(0, jit.Value{Loc: asm.Loc{Reg: arm64.X0}}) })
	})

	t.Run("innermost spilled value reads the suspended native stack slot", func(t *testing.T) {
		n := host(t)
		ctx, err := jit.NewContext(4096)
		require.NoError(t, err)
		code := n.link(t, n.set(n.a, 7), []asm.Instruction{n.store(n.a, n.sp, 0)}, n.exit(1))
		ctx.SetLevel(1)

		require.True(t, jit.Enter(code, ctx))

		got := ctx.Read(0, jit.Value{Loc: asm.Loc{Spilled: true, Slot: 0}})
		require.Equal(t, uint64(7), got)
	})
}

// host returns the native code of the architecture running the test, and
// skips a test on one that has none.
func host(t *testing.T) native {
	t.Helper()
	testenv.MustHaveArch(t, "amd64", "arm64")
	if runtime.GOARCH == "amd64" {
		ints := amd64.New().Registers(asm.RegTypeInt)
		return native{
			Arch: amd64.New(), ctx: amd64.RBX, sp: amd64.RSP, a: amd64.RAX, b: amd64.RCX, f: amd64.X3,
			saved: append(amd64.New().Registers(asm.RegTypeFloat), slices.DeleteFunc(ints, func(r asm.PReg) bool { return r == amd64.RBX })...),
			// 32 bytes and the return address.
			frame:    40,
			prologue: []asm.Instruction{amd64.SUB(amd64.RSP, asm.Imm(32))},
			epilogue: []asm.Instruction{amd64.ADD(amd64.RSP, asm.Imm(32)), amd64.RET()},
			set: func(r asm.PReg, n int64) []asm.Instruction {
				if r.Type() == asm.RegTypeFloat {
					return []asm.Instruction{amd64.MOVI(amd64.RAX, n), amd64.MOVF(r, amd64.RAX)}
				}
				return []asm.Instruction{amd64.MOVI(r, n)}
			},
			load: func(r, base asm.PReg, offset uintptr) asm.Instruction {
				return amd64.MOV(r, asm.Mem{Base: base, Offset: int64(offset)})
			},
			store: func(r, base asm.PReg, offset uintptr) asm.Instruction {
				return amd64.MOV(asm.Mem{Base: base, Offset: int64(offset)}, r)
			},
			address: func(r, base asm.PReg, offset int64) asm.Instruction {
				return amd64.LEA(r, asm.Mem{Base: base, Offset: offset})
			},
			add: func(dst, src asm.PReg) asm.Instruction { return amd64.ADD(dst, src) },
			leave: func(id int64, stub uintptr) []asm.Instruction {
				return []asm.Instruction{
					amd64.MOV(asm.Mem{Base: amd64.RBX, Offset: int64(jit.OffsetExit)}, asm.Imm(id)),
					amd64.EXIT(asm.Mem{Base: amd64.RBX, Offset: int64(stub)}),
				}
			},
		}
	}
	return native{
		Arch: arm64.New(), ctx: arm64.X26, sp: arm64.SP, a: arm64.X0, b: arm64.X1, f: asm.NewPReg(3, asm.RegTypeFloat, asm.Width64),
		saved: append(arm64.New().Registers(asm.RegTypeFloat),
			arm64.X0, arm64.X1, arm64.X2, arm64.X3, arm64.X4, arm64.X5, arm64.X6, arm64.X7,
			arm64.X8, arm64.X9, arm64.X10, arm64.X11, arm64.X12, arm64.X13, arm64.X14, arm64.X15,
			arm64.X19, arm64.X20, arm64.X21, arm64.X22, arm64.X23, arm64.X24, arm64.X25, arm64.X27, arm64.X29),
		frame:    32,
		prologue: []asm.Instruction{arm64.SUBI(arm64.SP, arm64.SP, 32), arm64.STR(arm64.LR, arm64.SP, 24)},
		epilogue: []asm.Instruction{arm64.LDR(arm64.LR, arm64.SP, 24), arm64.ADDI(arm64.SP, arm64.SP, 32), arm64.RET()},
		set: func(r asm.PReg, n int64) []asm.Instruction {
			if r.Type() == asm.RegTypeFloat {
				return []asm.Instruction{arm64.MOVZ(arm64.X16, uint16(n), 0), arm64.FMOV(r, arm64.X16)}
			}
			if n < 0 {
				return []asm.Instruction{arm64.MOVN(r, uint16(^n), 0)}
			}
			return []asm.Instruction{arm64.MOVZ(r, uint16(n), 0)}
		},
		load:    func(r, base asm.PReg, offset uintptr) asm.Instruction { return arm64.LDR(r, base, int16(offset)) },
		store:   func(r, base asm.PReg, offset uintptr) asm.Instruction { return arm64.STR(r, base, int16(offset)) },
		address: func(r, base asm.PReg, offset int64) asm.Instruction { return arm64.ADDI(r, base, uint16(offset)) },
		add:     func(dst, src asm.PReg) asm.Instruction { return arm64.ADD(dst, dst, src) },
		leave: func(id int64, stub uintptr) []asm.Instruction {
			return []asm.Instruction{
				arm64.MOVZ(arm64.X16, uint16(id), 0),
				arm64.STR(arm64.X16, arm64.X26, int16(jit.OffsetExit)),
				arm64.LDR(arm64.X16, arm64.X26, int16(stub)),
				arm64.BLR(arm64.X16),
			}
		},
	}
}
