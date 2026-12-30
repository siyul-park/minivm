package asm_test

import (
	"encoding/binary"
	"math/rand/v2"
	"testing"

	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/stretchr/testify/require"
)

// narrow is an ARM64 frame whose integer bank holds one register.
type narrow struct {
	asm.Arch
}

func (narrow) Registers(typ asm.RegType) []asm.PReg {
	if typ == asm.RegTypeFloat {
		return arm64.New().Registers(typ)
	}
	return []asm.PReg{arm64.X0}
}

// recorder is an ARM64 frame with few registers whose encoder keeps each row
// Build hands it and spells it as its own index, so the code reads back as
// the physical rows.
type recorder struct {
	asm.Arch
	rows *[]asm.Instruction
}

func (recorder) Registers(typ asm.RegType) []asm.PReg {
	if typ == asm.RegTypeFloat {
		return []asm.PReg{arm64.D0, arm64.D1, arm64.D2}
	}
	return []asm.PReg{arm64.X0, arm64.X1, arm64.X2, arm64.X3}
}

func (r recorder) Encoder() asm.Encoder {
	return r
}

func (r recorder) Encode(inst asm.Instruction) ([]byte, error) {
	*r.rows = append(*r.rows, inst)
	return binary.LittleEndian.AppendUint32(nil, uint32(len(*r.rows)-1)), nil
}

// program is a random program of rows over virtual registers, kept beside
// the positions of its labels so it can be run before allocation.
type program struct {
	rand   *rand.Rand
	a      *asm.Assembler
	rows   []asm.Instruction
	labels map[asm.Label]int
}

func (p *program) emit(rows ...asm.Instruction) {
	p.a.Emit(rows...)
	p.rows = append(p.rows, rows...)
}

func (p *program) bind(label asm.Label) {
	p.a.Bind(label)
	p.labels[label] = len(p.rows)
}

func (p *program) int() asm.VReg {
	return vint(p.rand.Int32N(8))
}

func (p *program) float() asm.VReg {
	return vfloat(8 + p.rand.Int32N(5))
}

// block emits a few statements, branching and looping while depth allows.
func (p *program) block(depth int) {
	for range 2 + p.rand.IntN(6) {
		switch kind := p.rand.IntN(12); {
		case kind == 0 && depth > 0:
			other, join := p.a.Label(), p.a.Label()
			p.emit(arm64.CBZLabel(p.int(), other))
			p.block(depth - 1)
			p.emit(arm64.BLabel(join))
			p.bind(other)
			p.block(depth - 1)
			p.bind(join)
		case kind == 1 && depth > 0:
			head := p.a.Label()
			p.bind(head)
			p.block(depth - 1)
			p.emit(arm64.CBNZLabel(p.int(), head))
		case kind == 2:
			p.emit(arm64.BLR(arm64.X17))
		case kind == 3:
			// A parallel copy of two values, sequenced through a third.
			x, y, t := p.int(), p.int(), vint(20)
			p.emit(arm64.MOV(t, x), arm64.MOV(x, y), arm64.MOV(y, t))
		case kind == 4:
			p.emit(arm64.MOV(arm64.X0, p.int()), arm64.ADD(p.int(), p.int(), p.int()), arm64.MOV(p.int(), arm64.X0))
		case kind == 5:
			p.emit(arm64.MOVK(p.int(), uint16(p.rand.IntN(100)), 16))
		case kind == 6:
			p.emit(arm64.MOV(p.int(), p.int()), arm64.FMOV(p.float(), p.float()))
		case kind == 7:
			p.emit(arm64.FADD(p.float(), p.float(), p.float()), arm64.STR(p.float(), arm64.X17, 0))
		case kind == 8:
			p.emit(arm64.STR(p.int(), arm64.X17, 0))
		default:
			p.emit(arm64.ADD(p.int(), p.int(), p.int()))
		}
	}
}

// run interprets rows and returns what they store and branch on. target names
// the row a branch row goes to; a call overwrites every allocatable register;
// taken decides each conditional branch in turn, and none once spent.
func run(rows []asm.Instruction, target func(row int) int, arch asm.Arch, taken []bool) []uint64 {
	regs := map[asm.Reg]uint64{}
	slots := map[int64]uint64{}
	var seen []uint64
	key := func(op asm.Operand) asm.Reg {
		if v, ok := op.(asm.VRegOperand); ok {
			return v.Reg
		}
		r := op.(asm.PRegOperand).Reg
		return asm.NewPReg(r.ID(), r.Type(), asm.Width64)
	}
	get := func(op asm.Operand) uint64 {
		if imm, ok := op.(asm.ImmOperand); ok {
			return uint64(imm.Value)
		}
		return regs[key(op)]
	}
	for row := 0; row < len(rows); row++ {
		inst := rows[row]
		switch op := arm64.Op(inst.Op); op {
		case arm64.OpMOVZ:
			regs[key(inst.Dst)] = get(inst.Src1) << get(inst.Src2)
		case arm64.OpMOVK:
			shift := get(inst.Src2)
			regs[key(inst.Dst)] = get(inst.Src3)&^(0xFFFF<<shift) | get(inst.Src1)<<shift
		case arm64.OpADD, arm64.OpFADD:
			regs[key(inst.Dst)] = get(inst.Src1) + get(inst.Src2)
		case arm64.OpMOV, arm64.OpFMOV:
			regs[key(inst.Dst)] = get(inst.Src1)
		case arm64.OpSTR:
			mem := inst.Dst.(asm.MemOperand)
			if key(mem.Base) == arm64.SP {
				slots[mem.Offset] = get(inst.Src1)
			} else {
				seen = append(seen, get(inst.Src1))
			}
		case arm64.OpLDR:
			regs[key(inst.Dst)] = slots[inst.Src1.(asm.MemOperand).Offset]
		case arm64.OpCBZ, arm64.OpCBNZ:
			seen = append(seen, get(inst.Src1))
			if len(taken) > 0 {
				if taken[0] {
					row = target(row) - 1
				}
				taken = taken[1:]
			}
		case arm64.OpB:
			row = target(row) - 1
		case arm64.OpBLR:
			for _, typ := range []asm.RegType{asm.RegTypeInt, asm.RegTypeFloat} {
				for _, r := range arch.Registers(typ) {
					regs[r] = 0xDEAD + uint64(row)
				}
			}
		}
	}
	return seen
}

// vint and vfloat name the virtual registers a case allocates.
func vint(id int32) asm.VReg   { return asm.NewVReg(id, asm.RegTypeInt, asm.Width64) }
func vfloat(id int32) asm.VReg { return asm.NewVReg(id, asm.RegTypeFloat, asm.Width64) }

// slots is a prologue row that reserves the spill area Build sizes.
func slots(op arm64.Op) asm.Instruction {
	return asm.Instruction{Op: uint16(op), Dst: asm.Physical(arm64.SP), Src1: asm.Physical(arm64.SP), Src2: asm.Slots()}
}

// encode spells an expected stream: the physical rows a case states, encoded
// by the encoder whose goldens live in the arm64 package.
func encode(t *testing.T, insts ...asm.Instruction) []byte {
	t.Helper()
	a := asm.New(arm64.New())
	a.Emit(insts...)
	code, err := a.Build()
	require.NoError(t, err)
	return code
}

// branch spells a conditional branch to a byte offset, as Build resolves one.
func branch(op arm64.Op, offset int32, reg asm.Reg) asm.Instruction {
	inst := asm.Instruction{Op: uint16(op), Src2: asm.Imm(int64(offset))}
	if r, ok := reg.(asm.PReg); ok {
		inst.Src1 = asm.Physical(r)
	}
	return inst
}

func TestAssembler_Reserve(t *testing.T) {
	a := asm.New(arm64.New())
	a.Emit(
		arm64.MOVZ(vint(0), 1, 0),
		arm64.MOVZ(vint(1), 2, 0),
		arm64.ADD(vint(2), vint(0), vint(1)),
		arm64.STR(vint(2), arm64.X17, 0),
	)
	a.Reserve(arm64.X0)

	_, err := a.Build()
	require.NoError(t, err)
	loc, ok := a.Loc(vint(0))
	require.True(t, ok)
	require.NotEqual(t, arm64.X0, loc.Reg)
}

func TestAssembler_ReserveSlots(t *testing.T) {
	a := asm.New(arm64.New())
	a.ReserveSlots(2)
	a.Emit(
		arm64.MOVZ(vint(0), 1, 0),
		arm64.BLR(arm64.X1),
		arm64.STR(vint(0), arm64.SP, 16),
		arm64.RET(),
	)

	_, err := a.Build()
	require.NoError(t, err)
	loc, ok := a.Loc(vint(0))
	require.True(t, ok)
	require.Equal(t, asm.Loc{Slot: 2, Spilled: true}, loc)
}

func TestAssembler_Loc(t *testing.T) {
	emit := func() *asm.Assembler {
		a := asm.New(arm64.New())
		a.Emit(
			slots(arm64.OpSUBI),
			arm64.MOVZ(vint(0), 1, 0),
			arm64.MOVZ(vint(1), 2, 0),
			arm64.BLR(arm64.X1),
			arm64.ADD(vint(2), vint(0), vint(1)),
			arm64.STR(vint(2), arm64.X17, 0),
			slots(arm64.OpADDI),
			arm64.RET(),
		)
		return a
	}
	built := func(t *testing.T) *asm.Assembler {
		a := emit()
		_, err := a.Build()
		require.NoError(t, err)
		return a
	}

	t.Run("reports no location before build", func(t *testing.T) {
		_, ok := emit().Loc(vint(0))
		require.False(t, ok)
	})

	t.Run("reports a spilled first value", func(t *testing.T) {
		loc, ok := built(t).Loc(vint(0))
		require.True(t, ok)
		require.Equal(t, asm.Loc{Slot: 0, Spilled: true}, loc)
	})

	t.Run("reports a spilled next value", func(t *testing.T) {
		loc, ok := built(t).Loc(vint(1))
		require.True(t, ok)
		require.Equal(t, asm.Loc{Slot: 1, Spilled: true}, loc)
	})

	t.Run("reports an assigned value", func(t *testing.T) {
		loc, ok := built(t).Loc(vint(2))
		require.True(t, ok)
		require.Equal(t, asm.Loc{Reg: arm64.X0}, loc)
	})

	t.Run("reports no location for an unknown value", func(t *testing.T) {
		loc, ok := built(t).Loc(vint(3))
		require.False(t, ok)
		require.Equal(t, asm.Loc{}, loc)
	})
}
