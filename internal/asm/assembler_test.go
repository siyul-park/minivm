package asm_test

import (
	"encoding/binary"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/stretchr/testify/require"
)

func TestNew(t *testing.T) {
	require.NotNil(t, asm.New(arm64.New()))
}

func TestAssembler_Label(t *testing.T) {
	assembler := asm.New(arm64.New())
	target := assembler.Label()
	assembler.Emit(arm64.BLabel(target), arm64.RET())
	assembler.Bind(target)
	assembler.Emit(arm64.RET())

	code, err := assembler.Build()
	require.NoError(t, err)
	require.Equal(t, []byte{0x02, 0x00, 0x00, 0x14}, code[:4])
}

func TestAssembler_Emit(t *testing.T) {
	assembler := asm.New(arm64.New())
	assembler.Emit(arm64.MOV(arm64.X0, arm64.X1), arm64.RET())

	code, err := assembler.Build()
	require.NoError(t, err)
	require.NotEmpty(t, code)
}

func TestAssembler_Grow(t *testing.T) {
	a := asm.New(arm64.New())
	a.Emit(arm64.MOVZ(arm64.X0, 1, 0))
	a.Grow(8)
	a.Emit(arm64.RET())
	require.Equal(t, []asm.Instruction{arm64.MOVZ(arm64.X0, 1, 0), arm64.RET()}, a.Rows())
}

func TestAssembler_Rows(t *testing.T) {
	a := asm.New(arm64.New())
	want := []asm.Instruction{arm64.MOVZ(arm64.X0, 1, 0), arm64.MOVZ(arm64.X1, 2, 0), arm64.ADD(arm64.X2, arm64.X0, arm64.X1)}
	a.Emit(want...)
	require.Equal(t, want, a.Rows())
	_, err := a.Build()
	require.NoError(t, err)
	require.Equal(t, want, a.Rows())
}

func TestAssembler_Build(t *testing.T) {
	t.Run("unresolved label", func(t *testing.T) {
		assembler := asm.New(arm64.New())
		assembler.Emit(arm64.BLabel(assembler.Label()))

		_, err := assembler.Build()
		require.ErrorIs(t, err, asm.ErrUnresolvedLabel)
	})
	t.Run("backward branch", func(t *testing.T) {
		assembler := asm.New(arm64.New())
		head := assembler.Label()
		assembler.Bind(head)
		assembler.Emit(arm64.NOP(), arm64.BLLabel(head))

		code, err := assembler.Build()
		require.NoError(t, err)
		require.Equal(t, []byte{0xff, 0xff, 0xff, 0x97}, code[4:8])
	})
	t.Run("relaxes conditional branch", func(t *testing.T) {
		assembler := asm.New(arm64.New())
		target := assembler.Label()
		assembler.Emit(arm64.CBZLabel(arm64.X0, target))
		for range 1 << 18 {
			assembler.Emit(arm64.ADDI(arm64.X1, arm64.X1, 1))
		}
		assembler.Bind(target)
		assembler.Emit(arm64.RET())

		code, err := assembler.Build()
		require.NoError(t, err)
		require.Greater(t, len(code), 1<<20)
	})
	t.Run("resolves an address and a marker to a forward label", func(t *testing.T) {
		assembler := asm.New(arm64.New())
		target := assembler.Label()
		assembler.Emit(arm64.ADRLabel(arm64.X30, target), arm64.MARK(target), arm64.NOP())
		assembler.Bind(target)
		assembler.Emit(arm64.RET())

		code, err := assembler.Build()
		require.NoError(t, err)
		require.Equal(t, []byte{0x7e, 0x00, 0x00, 0x10, 0x5f, 0x00, 0x80, 0xf2}, code[:8])
	})
	t.Run("straight line", func(t *testing.T) {
		a := asm.New(arm64.New())
		a.Emit(
			slots(arm64.OpSUBI),
			arm64.MOVZ(vint(0), 1, 0),
			arm64.ADDI(vint(1), vint(0), 2),
			arm64.STR(vint(1), arm64.X17, 8),
			slots(arm64.OpADDI),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.SUBI(arm64.SP, arm64.SP, 0),
			arm64.MOVZ(arm64.X0, 1, 0),
			arm64.ADDI(arm64.X0, arm64.X0, 2),
			arm64.STR(arm64.X0, arm64.X17, 8),
			arm64.ADDI(arm64.SP, arm64.SP, 0),
			arm64.RET(),
		), code)
	})

	t.Run("reuses a register after its value dies", func(t *testing.T) {
		a := asm.New(arm64.New())
		a.Emit(
			arm64.MOVZ(vint(0), 1, 0),
			arm64.STR(vint(0), arm64.X17, 0),
			arm64.MOVZ(vint(1), 2, 0),
			arm64.STR(vint(1), arm64.X17, 8),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.MOVZ(arm64.X0, 1, 0),
			arm64.STR(arm64.X0, arm64.X17, 0),
			arm64.MOVZ(arm64.X0, 2, 0),
			arm64.STR(arm64.X0, arm64.X17, 8),
			arm64.RET(),
		), code)
	})

	t.Run("drops a copy whose source dies", func(t *testing.T) {
		a := asm.New(arm64.New())
		a.Emit(
			arm64.MOVZ(vint(0), 1, 0),
			arm64.MOV(vint(1), vint(0)),
			arm64.STR(vint(1), arm64.X17, 0),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.MOVZ(arm64.X0, 1, 0),
			arm64.STR(arm64.X0, arm64.X17, 0),
			arm64.RET(),
		), code)
	})

	t.Run("drops a chain of copies", func(t *testing.T) {
		a := asm.New(arm64.New())
		a.Emit(
			arm64.MOVZ(vint(0), 1, 0),
			arm64.MOV(vint(1), vint(0)),
			arm64.MOV(vint(2), vint(1)),
			arm64.STR(vint(2), arm64.X17, 0),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.MOVZ(arm64.X0, 1, 0),
			arm64.STR(arm64.X0, arm64.X17, 0),
			arm64.RET(),
		), code)
	})

	t.Run("drops a float copy whose source dies", func(t *testing.T) {
		a := asm.New(arm64.New())
		a.Emit(
			arm64.LDR(vfloat(0), arm64.X17, 0),
			arm64.FMOV(vfloat(1), vfloat(0)),
			arm64.STR(vfloat(1), arm64.X17, 8),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.LDR(arm64.D0, arm64.X17, 0),
			arm64.STR(arm64.D0, arm64.X17, 8),
			arm64.RET(),
		), code)
	})

	t.Run("keeps a copy whose source stays live", func(t *testing.T) {
		a := asm.New(arm64.New())
		a.Emit(
			arm64.MOVZ(vint(0), 1, 0),
			arm64.MOV(vint(1), vint(0)),
			arm64.STR(vint(1), arm64.X17, 0),
			arm64.STR(vint(0), arm64.X17, 8),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.MOVZ(arm64.X0, 1, 0),
			arm64.MOV(arm64.X1, arm64.X0),
			arm64.STR(arm64.X1, arm64.X17, 0),
			arm64.STR(arm64.X0, arm64.X17, 8),
			arm64.RET(),
		), code)
	})

	t.Run("drops a narrowing move whose source dies", func(t *testing.T) {
		a := asm.New(arm64.New())
		a.Emit(
			arm64.MOVZ(vint(0), 1, 0),
			arm64.MOVW(asm.NewVReg(1, asm.RegTypeInt, asm.Width32), vint(0)),
			arm64.STRW(asm.NewVReg(1, asm.RegTypeInt, asm.Width32), arm64.X17, 0),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.MOVZ(arm64.X0, 1, 0),
			arm64.STRW(arm64.W0, arm64.X17, 0),
			arm64.RET(),
		), code)
	})

	t.Run("keeps a move between banks", func(t *testing.T) {
		a := asm.New(arm64.New())
		a.Emit(
			arm64.MOVZ(vint(0), 1, 0),
			arm64.FMOV(vfloat(1), vint(0)),
			arm64.STR(vfloat(1), arm64.X17, 0),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.MOVZ(arm64.X0, 1, 0),
			arm64.FMOV(arm64.D0, arm64.X0),
			arm64.STR(arm64.D0, arm64.X17, 0),
			arm64.RET(),
		), code)
	})

	t.Run("takes a fixed source's register", func(t *testing.T) {
		a := asm.New(arm64.New())
		a.Emit(
			arm64.MOV(vint(0), arm64.X0),
			arm64.STR(vint(0), arm64.X17, 0),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.STR(arm64.X0, arm64.X17, 0),
			arm64.RET(),
		), code)
	})

	t.Run("takes a fixed destination's register", func(t *testing.T) {
		a := asm.New(arm64.New())
		a.Emit(
			arm64.MOVZ(vint(0), 1, 0),
			arm64.MOV(arm64.X0, vint(0)),
			arm64.USE(arm64.X0),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.MOVZ(arm64.X0, 1, 0),
			arm64.USE(arm64.X0),
			arm64.RET(),
		), code)
	})

	t.Run("keeps a copy whose hinted register a fixed value occupies", func(t *testing.T) {
		a := asm.New(arm64.New())
		a.Emit(
			arm64.MOVZ(vint(0), 1, 0),
			arm64.MOV(vint(1), vint(0)),
			arm64.MOVZ(arm64.X0, 5, 0),
			arm64.USE(arm64.X0),
			arm64.STR(vint(1), arm64.X17, 0),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.MOVZ(arm64.X0, 1, 0),
			arm64.MOV(arm64.X1, arm64.X0),
			arm64.MOVZ(arm64.X0, 5, 0),
			arm64.USE(arm64.X0),
			arm64.STR(arm64.X1, arm64.X17, 0),
			arm64.RET(),
		), code)
	})

	t.Run("rebases labels past a dropped copy", func(t *testing.T) {
		a := asm.New(arm64.New())
		target := a.Label()
		a.Emit(
			arm64.MOVZ(vint(0), 1, 0),
			arm64.MOV(vint(1), vint(0)),
			arm64.BLabel(target),
			arm64.NOP(),
		)
		a.Bind(target)
		a.Emit(
			arm64.STR(vint(1), arm64.X17, 0),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		offset, ok := a.Offset(target)
		require.True(t, ok)
		require.Equal(t, 12, offset)

		want := asm.New(arm64.New())
		skip := want.Label()
		want.Emit(
			arm64.MOVZ(arm64.X0, 1, 0),
			arm64.BLabel(skip),
			arm64.NOP(),
		)
		want.Bind(skip)
		want.Emit(
			arm64.STR(arm64.X0, arm64.X17, 0),
			arm64.RET(),
		)
		expected, err := want.Build()
		require.NoError(t, err)
		require.Equal(t, expected, code)
	})

	t.Run("spills the value that lives longest under pressure in one arm", func(t *testing.T) {
		regs := arm64.New().Registers(asm.RegTypeInt)
		a := asm.New(arm64.New())
		other, join := a.Label(), a.Label()
		a.Emit(slots(arm64.OpSUBI), arm64.MOVZ(vint(0), 7, 0), arm64.CBZLabel(arm64.X1, other))
		for i := range int32(len(regs)) {
			a.Emit(arm64.MOVZ(vint(1+i), uint16(i), 0))
		}
		for i := int32(len(regs)) - 1; i >= 0; i-- {
			a.Emit(arm64.STR(vint(1+i), arm64.X17, int16(8*i)))
		}
		a.Emit(arm64.STR(vint(0), arm64.X17, 200), arm64.BLabel(join))
		a.Bind(other)
		a.Emit(arm64.STR(vint(0), arm64.X17, 208))
		a.Bind(join)
		a.Emit(arm64.STR(vint(0), arm64.X17, 216), slots(arm64.OpADDI), arm64.RET())

		code, err := a.Build()
		require.NoError(t, err)
		want := []asm.Instruction{
			arm64.SUBI(arm64.SP, arm64.SP, 16),
			arm64.MOVZ(arm64.X0, 7, 0),
			arm64.STR(arm64.X0, arm64.SP, 0),
			branch(arm64.OpCBZ, int32(4*(2*len(regs)+4)), arm64.X1),
		}
		for i, r := range regs {
			want = append(want, arm64.MOVZ(r, uint16(i), 0))
		}
		for i := len(regs) - 1; i >= 0; i-- {
			want = append(want, arm64.STR(regs[i], arm64.X17, int16(8*i)))
		}
		want = append(want,
			arm64.LDR(arm64.X0, arm64.SP, 0),
			arm64.STR(arm64.X0, arm64.X17, 200),
			arm64.B(3*4),
			arm64.LDR(arm64.X0, arm64.SP, 0),
			arm64.STR(arm64.X0, arm64.X17, 208),
			arm64.LDR(arm64.X0, arm64.SP, 0),
			arm64.STR(arm64.X0, arm64.X17, 216),
			arm64.ADDI(arm64.SP, arm64.SP, 16),
			arm64.RET(),
		)
		require.Equal(t, encode(t, want...), code)
	})

	t.Run("keeps a value in its register through a block it is dead in", func(t *testing.T) {
		regs := arm64.New().Registers(asm.RegTypeInt)
		a := asm.New(arm64.New())
		cold, use := a.Label(), a.Label()
		a.Emit(slots(arm64.OpSUBI), arm64.MOVZ(vint(0), 7, 0), arm64.CBZLabel(arm64.X1, cold), arm64.BLabel(use))
		a.Bind(cold)
		for i := range int32(len(regs)) {
			a.Emit(arm64.MOVZ(vint(1+i), uint16(i), 0))
		}
		for i := int32(len(regs)) - 1; i >= 0; i-- {
			a.Emit(arm64.STR(vint(1+i), arm64.X17, int16(8*i)))
		}
		a.Emit(slots(arm64.OpADDI), arm64.RET())
		a.Bind(use)
		a.Emit(arm64.STR(vint(0), arm64.X17, 200), slots(arm64.OpADDI), arm64.RET())

		code, err := a.Build()
		require.NoError(t, err)
		want := []asm.Instruction{
			arm64.SUBI(arm64.SP, arm64.SP, 0),
			arm64.MOVZ(arm64.X0, 7, 0),
			branch(arm64.OpCBZ, 8, arm64.X1),
			arm64.B(int32(4 * (2*len(regs) + 3))),
		}
		for i, r := range regs {
			want = append(want, arm64.MOVZ(r, uint16(i), 0))
		}
		for i := len(regs) - 1; i >= 0; i-- {
			want = append(want, arm64.STR(regs[i], arm64.X17, int16(8*i)))
		}
		want = append(want,
			arm64.ADDI(arm64.SP, arm64.SP, 0),
			arm64.RET(),
			arm64.STR(arm64.X0, arm64.X17, 200),
			arm64.ADDI(arm64.SP, arm64.SP, 0),
			arm64.RET(),
		)
		require.Equal(t, encode(t, want...), code)
	})

	t.Run("keeps a loop-carried value in one register", func(t *testing.T) {
		a := asm.New(arm64.New())
		loop := a.Label()
		a.Emit(arm64.MOVZ(vint(0), 0, 0))
		a.Bind(loop)
		a.Emit(
			arm64.ADDI(vint(0), vint(0), 1),
			arm64.CMPI(vint(0), 10),
			arm64.BCondLabel(arm64.CondNE, loop),
			arm64.STR(vint(0), arm64.X17, 0),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.MOVZ(arm64.X0, 0, 0),
			arm64.ADDI(arm64.X0, arm64.X0, 1),
			arm64.CMPI(arm64.X0, 10),
			asm.Instruction{Op: uint16(arm64.OpBCOND), Src1: asm.Imm(arm64.CondNE), Src2: asm.Imm(-8)},
			arm64.STR(arm64.X0, arm64.X17, 0),
			arm64.RET(),
		), code)
	})

	t.Run("spills a value live across a call", func(t *testing.T) {
		a := asm.New(arm64.New())
		a.Emit(
			slots(arm64.OpSUBI),
			arm64.MOVZ(vint(0), 5, 0),
			arm64.BLR(arm64.X1),
			arm64.STR(vint(0), arm64.X17, 0),
			slots(arm64.OpADDI),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.SUBI(arm64.SP, arm64.SP, 16),
			arm64.MOVZ(arm64.X0, 5, 0),
			arm64.STR(arm64.X0, arm64.SP, 0),
			arm64.BLR(arm64.X1),
			arm64.LDR(arm64.X0, arm64.SP, 0),
			arm64.STR(arm64.X0, arm64.X17, 0),
			arm64.ADDI(arm64.SP, arm64.SP, 16),
			arm64.RET(),
		), code)
	})

	t.Run("reloads and parks one register for a row that reads and writes a spilled value", func(t *testing.T) {
		a := asm.New(arm64.New())
		a.Emit(
			slots(arm64.OpSUBI),
			arm64.MOVZ(vint(0), 5, 0),
			arm64.MOVK(vint(0), 1, 48),
			arm64.BLR(arm64.X1),
			arm64.STR(vint(0), arm64.X17, 0),
			slots(arm64.OpADDI),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.SUBI(arm64.SP, arm64.SP, 16),
			arm64.MOVZ(arm64.X0, 5, 0),
			arm64.STR(arm64.X0, arm64.SP, 0),
			arm64.LDR(arm64.X0, arm64.SP, 0),
			arm64.MOVK(arm64.X0, 1, 48),
			arm64.STR(arm64.X0, arm64.SP, 0),
			arm64.BLR(arm64.X1),
			arm64.LDR(arm64.X0, arm64.SP, 0),
			arm64.STR(arm64.X0, arm64.X17, 0),
			arm64.ADDI(arm64.SP, arm64.SP, 16),
			arm64.RET(),
		), code)
	})

	t.Run("spills a float live across a call in its own bank", func(t *testing.T) {
		a := asm.New(arm64.New())
		a.Emit(
			arm64.FMOV(vfloat(0), arm64.X2),
			arm64.BLR(arm64.X1),
			arm64.FMOV(arm64.X0, vfloat(0)),
			arm64.STR(arm64.X0, arm64.X17, 0),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.FMOV(arm64.D0, arm64.X2),
			arm64.STR(arm64.D0, arm64.SP, 0),
			arm64.BLR(arm64.X1),
			arm64.LDR(arm64.D0, arm64.SP, 0),
			arm64.FMOV(arm64.X0, arm64.D0),
			arm64.STR(arm64.X0, arm64.X17, 0),
			arm64.RET(),
		), code)
	})

	t.Run("adds into the loop value it replaces", func(t *testing.T) {
		a := asm.New(arm64.New())
		loop := a.Label()
		a.Emit(arm64.MOVZ(vint(0), 0, 0), arm64.MOVZ(vint(1), 1, 0))
		a.Bind(loop)
		a.Emit(
			arm64.ADD(vint(2), vint(0), vint(1)),
			arm64.MOV(vint(0), vint(2)),
			arm64.CBNZLabel(vint(0), loop),
			arm64.STR(vint(0), arm64.X17, 0),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.MOVZ(arm64.X0, 0, 0),
			arm64.MOVZ(arm64.X1, 1, 0),
			arm64.ADD(arm64.X0, arm64.X0, arm64.X1),
			branch(arm64.OpCBNZ, -4, arm64.X0),
			arm64.STR(arm64.X0, arm64.X17, 0),
			arm64.RET(),
		), code)
	})

	t.Run("keeps an operand a later row reads apart from an earlier result", func(t *testing.T) {
		a := asm.New(arm64.New())
		a.Emit(
			arm64.MOVZ(vint(0), 1, 0),
			arm64.MOVZ(vint(1), 2, 0),
			arm64.ADD(vint(2), vint(0), vint(1)),
			arm64.ADD(vint(3), vint(2), vint(0)),
			arm64.STR(vint(3), arm64.X17, 0),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.MOVZ(arm64.X0, 1, 0),
			arm64.MOVZ(arm64.X1, 2, 0),
			arm64.ADD(arm64.X1, arm64.X0, arm64.X1),
			arm64.ADD(arm64.X1, arm64.X1, arm64.X0),
			arm64.STR(arm64.X1, arm64.X17, 0),
			arm64.RET(),
		), code)
	})

	t.Run("leaves a loop value's register for the result that replaces it", func(t *testing.T) {
		a := asm.New(arm64.New())
		loop := a.Label()
		a.Emit(arm64.MOVZ(vint(0), 9, 0), arm64.MOVZ(vint(1), 0, 0))
		a.Bind(loop)
		a.Emit(
			arm64.SUBI(vint(2), vint(0), 1),
			arm64.ADD(vint(3), vint(1), vint(0)),
			arm64.SUBI(vint(4), vint(2), 1),
			arm64.ADD(vint(5), vint(3), vint(2)),
			arm64.MOV(vint(0), vint(4)),
			arm64.MOV(vint(1), vint(5)),
			arm64.CBNZLabel(vint(0), loop),
			arm64.STR(vint(1), arm64.X17, 0),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.MOVZ(arm64.X0, 9, 0),
			arm64.MOVZ(arm64.X1, 0, 0),
			arm64.SUBI(arm64.X2, arm64.X0, 1),
			arm64.ADD(arm64.X1, arm64.X1, arm64.X0),
			arm64.SUBI(arm64.X0, arm64.X2, 1),
			arm64.ADD(arm64.X1, arm64.X1, arm64.X2),
			branch(arm64.OpCBNZ, -16, arm64.X0),
			arm64.STR(arm64.X1, arm64.X17, 0),
			arm64.RET(),
		), code)
	})

	t.Run("takes the register of the value a copy moves it into before an operand's", func(t *testing.T) {
		a := asm.New(arm64.New())
		a.Emit(
			arm64.MOVZ(vint(0), 1, 0),
			arm64.MOVZ(vint(1), 2, 0),
			arm64.ADD(vint(2), vint(1), vint(0)),
			arm64.MOV(vint(0), vint(2)),
			arm64.STR(vint(0), arm64.X17, 0),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.MOVZ(arm64.X0, 1, 0),
			arm64.MOVZ(arm64.X1, 2, 0),
			arm64.ADD(arm64.X0, arm64.X1, arm64.X0),
			arm64.STR(arm64.X0, arm64.X17, 0),
			arm64.RET(),
		), code)
	})

	t.Run("swaps two loop values through a third register", func(t *testing.T) {
		a := asm.New(arm64.New())
		loop := a.Label()
		a.Emit(arm64.MOVZ(vint(0), 1, 0), arm64.MOVZ(vint(1), 2, 0))
		a.Bind(loop)
		a.Emit(
			arm64.MOV(vint(2), vint(0)),
			arm64.MOV(vint(0), vint(1)),
			arm64.MOV(vint(1), vint(2)),
			arm64.CBNZLabel(vint(0), loop),
			arm64.STR(vint(0), arm64.X17, 0),
			arm64.STR(vint(1), arm64.X17, 8),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.MOVZ(arm64.X0, 1, 0),
			arm64.MOVZ(arm64.X1, 2, 0),
			arm64.MOV(arm64.X2, arm64.X0),
			arm64.MOV(arm64.X0, arm64.X1),
			arm64.MOV(arm64.X1, arm64.X2),
			branch(arm64.OpCBNZ, -12, arm64.X0),
			arm64.STR(arm64.X0, arm64.X17, 0),
			arm64.STR(arm64.X1, arm64.X17, 8),
			arm64.RET(),
		), code)
	})

	t.Run("parks a result in the register its spilled operand used", func(t *testing.T) {
		a := asm.New(narrow{arm64.New()})
		a.Emit(
			slots(arm64.OpSUBI),
			arm64.MOVZ(vint(0), 5, 0),
			arm64.BLR(arm64.X1),
			arm64.ADDI(vint(1), vint(0), 1),
			arm64.BLR(arm64.X1),
			arm64.STR(vint(1), arm64.X17, 0),
			slots(arm64.OpADDI),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.SUBI(arm64.SP, arm64.SP, 16),
			arm64.MOVZ(arm64.X0, 5, 0),
			arm64.STR(arm64.X0, arm64.SP, 0),
			arm64.BLR(arm64.X1),
			arm64.LDR(arm64.X0, arm64.SP, 0),
			arm64.ADDI(arm64.X0, arm64.X0, 1),
			arm64.STR(arm64.X0, arm64.SP, 8),
			arm64.BLR(arm64.X1),
			arm64.LDR(arm64.X0, arm64.SP, 8),
			arm64.STR(arm64.X0, arm64.X17, 0),
			arm64.ADDI(arm64.SP, arm64.SP, 16),
			arm64.RET(),
		), code)
	})

	t.Run("takes a fixed register between the values it holds", func(t *testing.T) {
		a := asm.New(arm64.New())
		a.Emit(
			arm64.MOVZ(arm64.X1, 1, 0),
			arm64.STR(arm64.X1, arm64.X17, 0),
			arm64.MOVZ(vint(0), 2, 0),
			arm64.MOVZ(vint(1), 3, 0),
			arm64.STR(vint(0), arm64.X17, 8),
			arm64.STR(vint(1), arm64.X17, 16),
			arm64.MOVZ(arm64.X1, 4, 0),
			arm64.STR(arm64.X1, arm64.X17, 24),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.MOVZ(arm64.X1, 1, 0),
			arm64.STR(arm64.X1, arm64.X17, 0),
			arm64.MOVZ(arm64.X0, 2, 0),
			arm64.MOVZ(arm64.X1, 3, 0),
			arm64.STR(arm64.X0, arm64.X17, 8),
			arm64.STR(arm64.X1, arm64.X17, 16),
			arm64.MOVZ(arm64.X1, 4, 0),
			arm64.STR(arm64.X1, arm64.X17, 24),
			arm64.RET(),
		), code)
	})

	t.Run("reloads a call target beside an argument the call reads", func(t *testing.T) {
		a := asm.New(arm64.New())
		a.Emit(
			slots(arm64.OpSUBI),
			arm64.MOVZ(vint(0), 8, 0),
			arm64.BLR(arm64.X17),
			arm64.MOVZ(arm64.X0, 7, 0),
			arm64.BLR(vint(0)),
			arm64.USE(arm64.X0),
			slots(arm64.OpADDI),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.SUBI(arm64.SP, arm64.SP, 16),
			arm64.MOVZ(arm64.X0, 8, 0),
			arm64.STR(arm64.X0, arm64.SP, 0),
			arm64.BLR(arm64.X17),
			arm64.MOVZ(arm64.X0, 7, 0),
			arm64.LDR(arm64.X1, arm64.SP, 0),
			arm64.BLR(arm64.X1),
			arm64.USE(arm64.X0),
			arm64.ADDI(arm64.SP, arm64.SP, 16),
			arm64.RET(),
		), code)
	})

	t.Run("keeps a physical register its rows write", func(t *testing.T) {
		a := asm.New(arm64.New())
		a.Emit(
			arm64.MOVZ(vint(0), 1, 0),
			arm64.MOVZ(arm64.X0, 2, 0),
			arm64.STR(arm64.X0, arm64.X17, 0),
			arm64.STR(vint(0), arm64.X17, 8),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.MOVZ(arm64.X1, 1, 0),
			arm64.MOVZ(arm64.X0, 2, 0),
			arm64.STR(arm64.X0, arm64.X17, 0),
			arm64.STR(arm64.X1, arm64.X17, 8),
			arm64.RET(),
		), code)
	})

	t.Run("allocates each bank on its own", func(t *testing.T) {
		a := asm.New(arm64.New())
		a.Emit(
			arm64.MOVZ(vint(0), 1, 0),
			arm64.FMOV(vfloat(0), arm64.X2),
			arm64.STR(vint(0), arm64.X17, 0),
			arm64.STR(vfloat(0), arm64.X17, 8),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.MOVZ(arm64.X0, 1, 0),
			arm64.FMOV(arm64.D0, arm64.X2),
			arm64.STR(arm64.X0, arm64.X17, 0),
			arm64.STR(arm64.D0, arm64.X17, 8),
			arm64.RET(),
		), code)
	})

	t.Run("narrows the register to a 32-bit value", func(t *testing.T) {
		a := asm.New(arm64.New())
		w := asm.NewVReg(0, asm.RegTypeInt, asm.Width32)
		a.Emit(
			arm64.MOVZ(w, 1, 0),
			arm64.BLR(arm64.X1),
			arm64.STRW(w, arm64.X17, 0),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.MOVZ(arm64.W0, 1, 0),
			arm64.STRW(arm64.W0, arm64.SP, 0),
			arm64.BLR(arm64.X1),
			arm64.LDR(arm64.W0, arm64.SP, 0),
			arm64.STRW(arm64.W0, arm64.X17, 0),
			arm64.RET(),
		), code)
	})

	t.Run("sizes an empty spill area without virtual registers", func(t *testing.T) {
		a := asm.New(arm64.New())
		a.Emit(slots(arm64.OpSUBI), arm64.RET())

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t, arm64.SUBI(arm64.SP, arm64.SP, 0), arm64.RET()), code)
	})

	t.Run("keeps a value in its register past a call it is not live at", func(t *testing.T) {
		a := asm.New(arm64.New())
		other, join := a.Label(), a.Label()
		a.Emit(
			arm64.MOVZ(vint(0), 7, 0),
			arm64.CBZLabel(arm64.X1, other),
			arm64.BLR(arm64.X2),
			arm64.BLabel(join),
		)
		a.Bind(other)
		a.Emit(arm64.STR(vint(0), arm64.X17, 0))
		a.Bind(join)
		a.Emit(arm64.RET())

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.MOVZ(arm64.X0, 7, 0),
			branch(arm64.OpCBZ, 12, arm64.X1),
			arm64.BLR(arm64.X2),
			arm64.B(8),
			arm64.STR(arm64.X0, arm64.X17, 0),
			arm64.RET(),
		), code)
	})

	t.Run("spills a single float in its own width", func(t *testing.T) {
		a := asm.New(arm64.New())
		s := asm.NewVReg(0, asm.RegTypeFloat, asm.Width32)
		a.Emit(
			arm64.FMOV(s, arm64.W2),
			arm64.BLR(arm64.X1),
			arm64.FMOV(arm64.W0, s),
			arm64.STRW(arm64.W0, arm64.X17, 0),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.FMOV(arm64.S0, arm64.W2),
			arm64.STR(arm64.S0, arm64.SP, 0),
			arm64.BLR(arm64.X1),
			arm64.LDR(arm64.S0, arm64.SP, 0),
			arm64.FMOV(arm64.W0, arm64.S0),
			arm64.STRW(arm64.W0, arm64.X17, 0),
			arm64.RET(),
		), code)
	})

	t.Run("fails when one row needs more registers than the bank holds", func(t *testing.T) {
		a := asm.New(narrow{arm64.New()})
		a.Emit(
			arm64.MOVZ(vint(0), 1, 0),
			arm64.MOVZ(vint(1), 2, 0),
			arm64.ADD(vint(2), vint(0), vint(1)),
			arm64.STR(vint(2), arm64.X17, 0),
			arm64.RET(),
		)

		_, err := a.Build()
		require.ErrorIs(t, err, asm.ErrNoRegistersAvailable)
	})

	t.Run("keeps a register value untouched through the exit stub alongside reloaded locals", func(t *testing.T) {
		// v0, v1 are call-live locals an earlier BLR forces to spill; v2 is
		// a value defined after that call and used only past EXIT, mirroring
		// an exit map naming both a register value and spilled ones. EXIT is
		// FlowNext, so v2's register is never up for reuse across it.
		a := asm.New(arm64.New())
		a.Emit(
			slots(arm64.OpSUBI),
			arm64.MOVZ(vint(0), 1, 0),
			arm64.MOVZ(vint(1), 2, 0),
			arm64.BLR(arm64.X2),
			arm64.MOVZ(vint(2), 3, 0),
			arm64.EXIT(arm64.X16),
			arm64.USE(vint(0)), arm64.USE(vint(1)), arm64.USE(vint(2)),
			slots(arm64.OpADDI),
			arm64.RET(),
		)

		code, err := a.Build()
		require.NoError(t, err)
		require.Equal(t, encode(t,
			arm64.SUBI(arm64.SP, arm64.SP, 16),
			arm64.MOVZ(arm64.X0, 1, 0),
			arm64.STR(arm64.X0, arm64.SP, 0),
			arm64.MOVZ(arm64.X0, 2, 0),
			arm64.STR(arm64.X0, arm64.SP, 8),
			arm64.BLR(arm64.X2),
			arm64.MOVZ(arm64.X0, 3, 0),
			arm64.EXIT(arm64.X16),
			arm64.LDR(arm64.X1, arm64.SP, 0),
			arm64.LDR(arm64.X1, arm64.SP, 8),
			arm64.ADDI(arm64.SP, arm64.SP, 16),
			arm64.RET(),
		), code)
	})

	t.Run("keeps every value of random programs", func(t *testing.T) {
		for seed := range uint64(400) {
			var rows []asm.Instruction
			arch := recorder{Arch: arm64.New(), rows: &rows}
			p := &program{rand: rand.New(rand.NewPCG(seed, 0)), a: asm.New(arch), labels: map[asm.Label]int{}}

			p.emit(slots(arm64.OpSUBI))
			for i := range int32(8) {
				p.emit(arm64.MOVZ(vint(i), uint16(i+1), 0))
			}
			p.emit(arm64.MOVZ(vint(20), 0, 0))
			for i := range int32(5) {
				p.emit(arm64.FMOV(vfloat(8+i), vint(i)))
			}
			p.block(3)
			for i := range int32(8) {
				p.emit(arm64.STR(vint(i), arm64.X17, 0))
			}
			for i := range int32(5) {
				p.emit(arm64.STR(vfloat(8+i), arm64.X17, 0))
			}
			p.emit(arm64.RET())

			code, err := p.a.Build()
			require.NoError(t, err, "seed %d", seed)
			built := make([]asm.Instruction, len(code)/4)
			for i := range built {
				built[i] = rows[binary.LittleEndian.Uint32(code[4*i:])]
			}

			taken := make([]bool, 64)
			for i := range taken {
				taken[i] = p.rand.IntN(2) == 0
			}
			want := run(p.rows, func(row int) int {
				return p.labels[p.rows[row].Src2.(asm.Label)]
			}, arch, slices.Clone(taken))
			got := run(built, func(row int) int {
				return row + int(built[row].Src2.(asm.Imm))/4
			}, arch, taken)
			require.Equal(t, want, got, "seed %d", seed)
		}
	})
}

func TestAssembler_Live(t *testing.T) {
	t.Run("reports the virtual registers live into a label", func(t *testing.T) {
		a := asm.New(arm64.New())
		join := a.Label()
		a.Emit(
			slots(arm64.OpSUBI),
			arm64.MOVZ(vint(0), 1, 0),
			arm64.MOVZ(vint(1), 2, 0),
			arm64.STR(vint(1), arm64.X17, 0),
			arm64.BLabel(join),
		)
		a.Bind(join)
		a.Emit(arm64.STR(vint(0), arm64.X17, 8), slots(arm64.OpADDI), arm64.RET())

		require.Equal(t, [][]asm.VReg{{vint(0)}}, a.Live(join))
	})
	t.Run("reports nothing for an unbound label", func(t *testing.T) {
		a := asm.New(arm64.New())
		a.Emit(arm64.RET())

		require.Equal(t, [][]asm.VReg{nil}, a.Live(a.Label()))
	})
}

func TestAssembler_Offset(t *testing.T) {
	t.Run("reports a bound label's byte offset after Build", func(t *testing.T) {
		assembler := asm.New(arm64.New())
		label := assembler.Label()
		assembler.Emit(arm64.NOP(), arm64.NOP())
		assembler.Bind(label)
		assembler.Emit(arm64.RET())

		_, err := assembler.Build()
		require.NoError(t, err)

		offset, ok := assembler.Offset(label)
		require.True(t, ok)
		require.Equal(t, 8, offset)
	})
	t.Run("reports nothing before Build", func(t *testing.T) {
		assembler := asm.New(arm64.New())
		label := assembler.Label()
		assembler.Bind(label)
		assembler.Emit(arm64.RET())

		_, ok := assembler.Offset(label)
		require.False(t, ok)
	})
}
