package amd64_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/internal/asm"
	"github.com/siyul-park/minivm/internal/asm/amd64"
)

func TestArch_Writes(t *testing.T) {
	mem := asm.Mem{Base: amd64.RBX}
	tests := []struct {
		name string
		inst asm.Instruction
		want bool
	}{
		{"ADD", amd64.ADD(amd64.RAX, amd64.RCX), true},
		{"ADD to memory", amd64.ADD(mem, amd64.RCX), false},
		{"load", amd64.MOV(amd64.RAX, mem), true},
		{"store", amd64.MOV(mem, amd64.RAX), false},
		{"CMP", amd64.CMP(amd64.RAX, amd64.RCX), false},
		{"TEST", amd64.TEST(amd64.RAX, amd64.RAX), false},
		{"UCOMIF", amd64.UCOMIF(amd64.X0, amd64.X1), false},
		{"SETCC", amd64.SETCC(amd64.RAX, amd64.CondE), true},
		{"DEF", amd64.DEF(amd64.RAX), true},
		{"USE", amd64.USE(amd64.RAX), false},
		{"CALL", amd64.CALL(amd64.RAX), false},
		{"EXIT", amd64.EXIT(mem), false},
		{"JCC", amd64.JCC(amd64.CondE, 0), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, amd64.New().Writes(tt.inst))
		})
	}
}

func TestArch_Copy(t *testing.T) {
	v := func(id int32, width asm.RegWidth) asm.VReg { return asm.NewVReg(id, asm.RegTypeInt, width) }
	tests := []struct {
		name     string
		inst     asm.Instruction
		dst, src asm.Reg
	}{
		{"MOV", amd64.MOV(amd64.RAX, amd64.RCX), amd64.RAX, amd64.RCX},
		{"MOV virtual", amd64.MOV(v(0, asm.Width64), v(1, asm.Width64)), v(0, asm.Width64), v(1, asm.Width64)},
		{"MOV narrowing", amd64.MOV(amd64.EAX, amd64.RCX), amd64.EAX, amd64.RCX},
		{"MOVF", amd64.MOVF(amd64.X0, amd64.X1), amd64.X0, amd64.X1},
		{"MOVL zero-extends", amd64.MOVL(amd64.RAX, amd64.ECX), nil, nil},
		{"MOVF between banks", amd64.MOVF(amd64.X0, amd64.RAX), nil, nil},
		{"load", amd64.MOV(amd64.RAX, asm.Mem{Base: amd64.RBX}), nil, nil},
		{"store", amd64.MOV(asm.Mem{Base: amd64.RBX}, amd64.RAX), nil, nil},
		{"ADD", amd64.ADD(amd64.RAX, amd64.RCX), nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dst, src, ok := amd64.New().Copy(tt.inst)
			require.Equal(t, tt.dst != nil, ok)
			require.Equal(t, tt.dst, dst)
			require.Equal(t, tt.src, src)
		})
	}
}

func TestArch_Flow(t *testing.T) {
	tests := []struct {
		name string
		inst asm.Instruction
		want asm.Flow
	}{
		{"ADD", amd64.ADD(amd64.RAX, amd64.RCX), asm.FlowNext},
		{"JMP label", amd64.JMP(asm.Label(0)), asm.FlowJump},
		{"JMP register", amd64.JMP(amd64.RAX), asm.FlowEnd},
		{"JCC", amd64.JCC(amd64.CondE, 0), asm.FlowBranch},
		{"CALL label", amd64.CALL(asm.Label(0)), asm.FlowCall},
		{"CALL register", amd64.CALL(amd64.RAX), asm.FlowCall},
		{"EXIT", amd64.EXIT(asm.Mem{Base: amd64.RBX}), asm.FlowNext},
		{"RET", amd64.RET(), asm.FlowEnd},
		{"UD2", amd64.UD2(), asm.FlowEnd},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, amd64.New().Flow(tt.inst))
		})
	}
}

func TestArch_Registers(t *testing.T) {
	t.Run("offers every integer register but the stack pointer", func(t *testing.T) {
		got := amd64.New().Registers(asm.RegTypeInt)
		require.Len(t, got, 15)
		require.NotContains(t, got, amd64.RSP)
	})

	t.Run("offers every float register", func(t *testing.T) {
		require.Len(t, amd64.New().Registers(asm.RegTypeFloat), 16)
	})

	t.Run("prefers the integer registers no instruction names", func(t *testing.T) {
		got := amd64.New().Registers(asm.RegTypeInt)
		require.Equal(t, []asm.PReg{amd64.RAX, amd64.RDX, amd64.RCX}, got[12:])
	})
}

func TestArch_Spill(t *testing.T) {
	slot := asm.Mem{Base: amd64.RSP, Offset: 16}
	tests := []struct {
		reg  asm.PReg
		want asm.Instruction
	}{
		{amd64.RAX, amd64.MOV(slot, amd64.RAX)},
		{amd64.EAX, amd64.MOV(slot, amd64.EAX)},
		{amd64.X1, amd64.MOVF(slot, amd64.X1)},
		{amd64.S1, amd64.MOVF(slot, amd64.S1)},
	}
	for _, tt := range tests {
		t.Run(tt.reg.String(), func(t *testing.T) {
			require.Equal(t, tt.want, amd64.New().Spill(tt.reg, 2))
		})
	}
}

func TestArch_Reload(t *testing.T) {
	slot := asm.Mem{Base: amd64.RSP, Offset: 16}
	tests := []struct {
		reg  asm.PReg
		want asm.Instruction
	}{
		{amd64.RAX, amd64.MOV(amd64.RAX, slot)},
		{amd64.EAX, amd64.MOV(amd64.EAX, slot)},
		{amd64.X1, amd64.MOVF(amd64.X1, slot)},
		{amd64.S1, amd64.MOVF(amd64.S1, slot)},
	}
	for _, tt := range tests {
		t.Run(tt.reg.String(), func(t *testing.T) {
			require.Equal(t, tt.want, amd64.New().Reload(tt.reg, 2))
		})
	}
}

func TestArch_Relax(t *testing.T) {
	t.Run("rewrites no branch, whose displacement is always 32 bits", func(t *testing.T) {
		for _, inst := range []asm.Instruction{amd64.JMP(asm.Label(0)), amd64.JCC(amd64.CondE, 0), amd64.CALL(asm.Label(0))} {
			_, ok := amd64.New().Relax(inst, 1<<30)
			require.False(t, ok)
		}
	})
}
