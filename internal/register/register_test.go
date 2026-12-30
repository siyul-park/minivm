package register_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/register"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

var names = map[register.Op]string{
	register.OpValue: "value", register.OpBranch: "branch", register.OpMove: "move", register.OpConst: "const",
	register.OpStore: "store", register.OpUnbox: "unbox", register.OpBox: "box", register.OpSwap: "swap",
	register.OpRelease: "release", register.OpJump: "jump", register.OpEnter: "enter", register.OpBrIf: "br_if", register.OpBrTable: "br_table",
	register.OpExec: "exec", register.OpCall: "call", register.OpTail: "tail", register.OpReturn: "return",
	register.OpResume: "resume", register.OpSuspend: "suspend", register.OpDone: "done", register.OpLeave: "leave",
}

// list writes one line per node of code: its form, registers and successors.
// A successor that is the next node is left out.
func list(code *register.Code) string {
	var b strings.Builder
	for i, n := range code.Nodes {
		b.WriteString(names[n.Form.Op])
		switch n.Form.Op {
		case register.OpValue, register.OpBranch, register.OpExec:
			fmt.Fprintf(&b, " %s", instr.TypeOf(n.Form.Code).Mnemonic)
		}
		if n.Form.Kind != types.KindAny {
			fmt.Fprintf(&b, ".%s", n.Form.Kind)
		}
		switch n.Form.Mode {
		case register.ModeRK:
			b.WriteString(" rk")
		case register.ModeKR:
			b.WriteString(" kr")
		}
		if n.Form.Borrowed {
			b.WriteString(" borrowed")
		}
		if n.Form.Negate {
			b.WriteString(" not")
		}
		fmt.Fprintf(&b, " d%d a%d b%d c%d", n.Dst, n.A, n.B, n.C)
		if n.Imm != 0 {
			fmt.Fprintf(&b, " #%d", n.Imm)
		}
		for _, v := range []struct {
			name string
			of   []uint16
		}{{"lent", n.Lent}, {"free", n.Release}} {
			if len(v.of) > 0 {
				fmt.Fprintf(&b, " %s%v", v.name, v.of)
			}
		}
		if len(n.Takes) > 0 {
			fmt.Fprintf(&b, " takes%v", n.Takes)
		}
		if len(n.Gives) > 0 {
			fmt.Fprintf(&b, " gives%v", n.Gives)
		}
		if n.Next != i+1 && n.Next >= 0 {
			fmt.Fprintf(&b, " next=%d", n.Next)
		}
		if n.Alt >= 0 {
			fmt.Fprintf(&b, " alt=%d", n.Alt)
		}
		if n.Table != nil {
			fmt.Fprintf(&b, " table=%v", n.Table)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// function is a function of code with slots as locals, taking no params.
func function(slots []types.Type, code ...instr.Instruction) *types.Function {
	return &types.Function{Typ: &types.FunctionType{}, Locals: slots, Code: instr.Marshal(code)}
}

func TestCompile(t *testing.T) {
	i1, i32, i64, f64 := types.TypeI1(), types.TypeI32(), types.TypeI64(), types.TypeF64()
	str, anything := types.TypeString(), types.TypeAny()
	floats := types.NewArrayType(f64)
	anys := types.NewArrayType(anything)
	record := types.NewStructType(types.NewStructField(f64), types.NewStructField(str))
	pair := types.NewStructType(types.NewStructField(i32))
	callee := &types.Function{Typ: &types.FunctionType{Params: []types.Type{str, i32}, Returns: []types.Type{str}}}
	sink := &types.FunctionType{Params: []types.Type{str}}
	tag := &types.Tag{Type: &types.FunctionType{Params: []types.Type{i32}, Returns: []types.Type{i64}}}
	module := &transform.Module{
		Constants: []types.Boxed{types.BoxRef(1)},
		Objects:   transform.Objects{1: transform.NewObject(callee)},
		Globals:   []types.Type{i64, str},
		Types:     []types.Type{record, pair},
		Tags:      []*types.Tag{tag},
	}
	get := func(s uint64) instr.Instruction { return instr.MustNew(instr.LOCAL_GET, s) }
	set := func(s uint64) instr.Instruction { return instr.MustNew(instr.LOCAL_SET, s) }
	k := func(v uint64) instr.Instruction { return instr.MustNew(instr.I32_CONST, v) }
	op := func(o instr.Opcode, operands ...uint64) instr.Instruction { return instr.MustNew(o, operands...) }

	for _, tt := range []struct {
		name  string
		fn    *types.Function
		at    int
		hints []types.Type
		want  []string
	}{
		{
			"an operation reads locals where they are and writes the slot the next instruction sets",
			function([]types.Type{i32, i32, i32}, get(0), get(1), op(instr.I32_ADD), set(2)), 0, nil,
			[]string{"value i32.add.i32 d2 a0 b1 c0", "done d0 a0 b0 c0"},
		},
		{
			"a constant is immediate, mirrored when it is the left operand",
			function([]types.Type{i32},
				get(0), k(5), op(instr.I32_ADD), set(0),
				k(5), get(0), op(instr.I32_SUB), set(0),
				k(5), get(0), op(instr.I32_LT_S), op(instr.DROP),
				k(1), k(2), op(instr.I32_ADD), op(instr.DROP)), 0, nil,
			[]string{
				"value i32.add.i32 rk d0 a0 b0 c0 #5",
				"value i32.sub.i32 kr d0 a0 b0 c0 #5",
				"value i32.gt_s.i1 rk d1 a0 b0 c0 #5",
				"const.i32 d1 a0 b0 c0 #1",
				"value i32.add.i32 rk d1 a1 b0 c0 #2",
				"done d0 a0 b0 c0",
			},
		},
		{
			"an i64 is raw, and a float addition keeps its operand order",
			function([]types.Type{i64, f64},
				get(0), op(instr.I64_CONST, 3), op(instr.I64_ADD), set(0),
				op(instr.F64_CONST, 0x3ff0000000000000), get(1), op(instr.F64_ADD), set(1)), 0, nil,
			[]string{"value i64.add.i64 rk d0 a0 b0 c0 #3", "value f64.add.f64 kr d1 a0 b1 c0 #4607182418800017408", "done d0 a0 b0 c0"},
		},
		{
			"moves emit nothing until an operand is read",
			function(nil, k(1), op(instr.DUP), op(instr.DROP), k(2), op(instr.SWAP), op(instr.I32_SUB), op(instr.DROP)), 0, nil,
			[]string{"const.i32 d0 a0 b0 c0 #2", "value i32.sub.i32 rk d0 a0 b0 c0 #1", "done d0 a0 b0 c0"},
		},
		{
			"a comparison a br_if follows branches itself, an eqz between negates it",
			assemble(t, []types.Type{i32, i32}, func(b *instr.Builder) {
				end := b.Label()
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_LT_S).Emit(instr.I32_EQZ).BrIf(end)
				b.Bind(end)
			}), 0, nil,
			[]string{"branch i32.lt_s.i1 not d0 a0 b1 c0 alt=1", "done d0 a0 b0 c0"},
		},
		{
			"a loop jumps back to its header",
			assemble(t, []types.Type{i32}, func(b *instr.Builder) {
				loop, end := b.Label(), b.Label()
				b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 10).Emit(instr.I32_GE_S).BrIf(end)
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
				b.Bind(end)
			}), 0, nil,
			[]string{"enter d0 a0 b0 c0", "branch i32.ge_s.i1 rk d0 a0 b0 c0 #10 alt=4", "value i32.add.i32 rk d0 a0 b0 c0 #1", "jump d0 a0 b0 c0 next=1", "done d0 a0 b0 c0"},
		},
		{
			"a br_table lists its successors, the default last",
			assemble(t, []types.Type{i32}, func(b *instr.Builder) {
				a, z := b.Label(), b.Label()
				b.Emit(instr.LOCAL_GET, 0).BrTable(z, a)
				b.Bind(a).Emit(instr.NOP)
				b.Bind(z)
			}), 0, nil,
			[]string{"br_table d0 a0 b0 c0 table=[1 1]", "done d0 a0 b0 c0"},
		},
		{
			"code no branch reaches is not compiled",
			assemble(t, nil, func(b *instr.Builder) {
				end := b.Label()
				b.Br(end).Emit(instr.I32_CONST, 1).Emit(instr.DROP)
				b.Bind(end)
			}), 0, nil,
			[]string{"jump d0 a0 b0 c0", "done d0 a0 b0 c0"},
		},
		{
			"paths that join with two kinds box an i64 on its edge",
			assemble(t, nil, func(b *instr.Builder) {
				other, join := b.Label(), b.Label()
				b.Emit(instr.I32_CONST, 0).BrIf(other)
				b.Emit(instr.I64_CONST, 1).Br(join)
				b.Bind(other).Emit(instr.F64_CONST, 0x4000000000000000).Br(join)
				b.Bind(join).Emit(instr.DROP)
			}), 0, nil,
			[]string{
				"const.i32 d0 a0 b0 c0",
				"br_if d0 a0 b0 c0 alt=4",
				"const.i64 d0 a0 b0 c0 #1",
				"jump d0 a0 b0 c0 next=8",
				"const.f64 d0 a0 b0 c0 #4611686018427387904",
				"jump d0 a0 b0 c0",
				"release.ref d0 a0 b0 c0",
				"done d0 a0 b0 c0",
				"box.i64 d0 a0 b0 c0",
				"enter d0 a0 b0 c0 next=6",
			},
		},
		{
			"a block reached at two depths is left to stack code",
			assemble(t, nil, func(b *instr.Builder) {
				join := b.Label()
				b.Emit(instr.I32_CONST, 0).BrIf(join)
				b.Emit(instr.I32_CONST, 1)
				b.Bind(join)
			}), 0, nil,
			[]string{"const.i32 d0 a0 b0 c0", "br_if d0 a0 b0 c0 alt=4", "const.i32 d0 a0 b0 c0 #1", "leave d0 a0 b0 c0", "leave d0 a0 b0 c0"},
		},
		{
			"a caught exception is a block the region enters with the exception on top",
			assemble(t, []types.Type{i32}, func(b *instr.Builder) {
				start, end, catch, done := b.Label(), b.Label(), b.Label(), b.Label()
				b.Try(start, end, catch, 1)
				b.Bind(start).Emit(instr.I32_CONST, 1).Emit(instr.LOCAL_SET, 0).Br(done)
				b.Bind(end).Bind(catch).Emit(instr.DROP)
				b.Bind(done)
			}), 0, nil,
			[]string{"const.i32 d0 a0 b0 c0 #1", "jump d0 a0 b0 c0 next=3", "release.ref d0 a1 b0 c0", "done d0 a0 b0 c0"},
		},
		{
			"an array element of a declared type is read raw",
			function([]types.Type{floats, i32, f64}, get(0), get(1), op(instr.ARRAY_GET), set(2), get(0), get(1), get(2), op(instr.ARRAY_SET)), 0, nil,
			[]string{"value array.get.f64 d2 a0 b1 c0", "value array.set.f64 d0 a0 b1 c2", "done d0 a0 b0 c0"},
		},
		{
			"an element of an unknown container is boxed and released",
			function([]types.Type{anything, i32}, get(0), get(1), op(instr.ARRAY_GET), op(instr.DROP)), 0, nil,
			[]string{"value array.get d2 a0 b1 c0", "release.ref d0 a2 b0 c0", "done d0 a0 b0 c0"},
		},
		{
			"a scalar stored in an array of any is its own word",
			function([]types.Type{anys, i32, i32}, get(0), get(1), get(2), op(instr.ARRAY_SET)), 0, nil,
			[]string{"move.i32 d5 a2 b0 c0", "value array.set.ref d0 a0 b1 c5 free[5]", "done d0 a0 b0 c0"},
		},
		{
			"a stored reference is borrowed: the store retains it and the node releases it",
			function([]types.Type{anys, i32}, get(0), get(1), get(0), get(1), op(instr.ARRAY_GET), op(instr.ARRAY_SET)), 0, nil,
			[]string{"value array.get.ref d4 a0 b1 c0", "value array.set.ref d0 a0 b1 c4 free[4]", "done d0 a0 b0 c0"},
		},
		{
			"a field of a constant index is read as its kind, one of a computed index boxed",
			function([]types.Type{record, i32}, get(0), k(0), op(instr.STRUCT_GET), op(instr.DROP), get(0), get(1), op(instr.STRUCT_GET), op(instr.DROP)), 0, nil,
			[]string{"value struct.get.f64 rk d2 a0 b0 c0", "value struct.get d2 a0 b1 c0", "release.ref d0 a2 b0 c0", "done d0 a0 b0 c0"},
		},
		{
			"a global is loaded and stored as its declared kind",
			function(nil, op(instr.GLOBAL_GET, 0), op(instr.GLOBAL_TEE, 0), op(instr.DROP), op(instr.GLOBAL_GET, 1), op(instr.GLOBAL_SET, 1)), 0, nil,
			[]string{
				"value global.get.i64 d0 a0 b0 c0",
				"value global.tee.i64 d0 a0 b0 c0",
				"value global.get.ref d0 a0 b0 c0 #1",
				"value global.set.ref d0 a0 b0 c0 #1",
				"done d0 a0 b0 c0",
			},
		},
		{
			"a load keeps the operands below it",
			function([]types.Type{i64}, get(0), op(instr.GLOBAL_GET, 0), op(instr.I64_ADD), op(instr.DROP)), 0, nil,
			[]string{"value global.get.i64 d2 a0 b0 c0", "value i64.add.i64 d1 a0 b2 c0", "done d0 a0 b0 c0"},
		},
		{
			"a reference is stored borrowed from a slot, and a boxed scalar unboxed",
			function([]types.Type{str, str, anything, i32}, get(0), set(1), get(2), set(3)), 0, nil,
			[]string{"store.ref borrowed d1 a0 b0 c0", "unbox.i32 d3 a2 b0 c0", "done d0 a0 b0 c0"},
		},
		{
			"an operand borrowing a slot takes its own copy before the slot changes",
			function([]types.Type{i32}, get(0), k(1), set(0), op(instr.DROP)), 0, nil,
			[]string{"move.i32 d1 a0 b0 c0", "const.i32 d0 a0 b0 c0 #1", "done d0 a0 b0 c0"},
		},
		{
			"a narrow slot given another kind takes the word as it is",
			function([]types.Type{i1, i32}, get(1), set(0), get(0), op(instr.DROP)), 0, nil,
			[]string{"move.i32 d0 a1 b0 c0", "done d0 a0 b0 c0"},
		},
		{
			"an operation with no register form runs its stack handler in place",
			function(nil, k(1), op(instr.STRUCT_NEW, 1), op(instr.DROP)), 0, nil,
			[]string{"const.i32 d0 a0 b0 c0 #1", "exec struct.new d0 a0 b0 c0 takes[i32] gives[ref]", "release.ref d0 a0 b0 c0", "done d0 a0 b0 c0"},
		},
		{
			"a call of a constant lends the params it never writes",
			function([]types.Type{str}, get(0), k(2), op(instr.CONST_GET, 0), op(instr.CALL), op(instr.DROP)), 0, nil,
			[]string{
				"move.ref borrowed d1 a0 b0 c0",
				"const.i32 d2 a0 b0 c0 #2",
				"call d1 a0 b0 c0 #1 lent[1] takes[ref i32] gives[ref]",
				"release.ref d0 a1 b0 c0",
				"done d0 a0 b0 c0",
			},
		},
		{
			"an unknown callee is lent every reference",
			function([]types.Type{sink, str}, get(1), get(0), op(instr.CALL)), 0, nil,
			[]string{"move.ref borrowed d2 a1 b0 c0", "call d2 a0 b0 c0 lent[2] takes[ref]", "done d0 a0 b0 c0"},
		},
		{
			"a slot declared any keeps the type stored to it across blocks",
			assemble(t, []types.Type{anything}, func(b *instr.Builder) {
				next := b.Label()
				b.Emit(instr.STRUCT_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 0).Br(next)
				b.Bind(next).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.STRUCT_GET).Emit(instr.DROP)
			}), 0, nil,
			[]string{
				"value struct.new_default.ref d1 a0 b0 c0",
				"store.ref d0 a1 b0 c0",
				"jump d0 a0 b0 c0",
				"value struct.get.f64 rk d1 a0 b0 c0",
				"done d0 a0 b0 c0",
			},
		},
		{
			"a param declared any takes the type of the first call",
			&types.Function{Typ: &types.FunctionType{Params: []types.Type{anything}}, Code: instr.Marshal([]instr.Instruction{get(0), op(instr.CALL)})}, 1,
			[]types.Type{&types.FunctionType{}},
			[]string{"call d1 a0 b0 c0", "leave d0 a0 b0 c0"},
		},
		{
			"a tail call owns every argument",
			&types.Function{Typ: &types.FunctionType{Params: []types.Type{str, i32}, Returns: []types.Type{str}}, Code: instr.Marshal([]instr.Instruction{get(0), get(1), op(instr.CONST_GET, 0), op(instr.RETURN_CALL)})}, 1, nil,
			[]string{"move.ref d2 a0 b0 c0", "move.i32 d3 a1 b0 c0", "tail d2 a0 b0 c0 #1 takes[ref i32] gives[ref]"},
		},
		{
			"a return owns its results",
			&types.Function{Typ: &types.FunctionType{Params: []types.Type{str}, Returns: []types.Type{str}}, Code: instr.Marshal([]instr.Instruction{get(0), op(instr.RETURN)})}, 1, nil,
			[]string{"move.ref d1 a0 b0 c0", "return d0 a1 b0 c0 takes[ref]"},
		},
		{
			"a resume delivers each clause its tag's params and the continuation",
			&types.Function{
				Typ: &types.FunctionType{Params: []types.Type{types.NewContinuationType(&types.FunctionType{Returns: []types.Type{i32}})}, Returns: []types.Type{i32}},
				Code: assemble(t, nil, func(b *instr.Builder) {
					clause := b.Label()
					b.Emit(instr.LOCAL_GET, 0).Resume([]uint64{0}, clause).Emit(instr.RETURN)
					b.Bind(clause).Emit(instr.DROP).Emit(instr.RETURN)
				}).Code,
			}, 1, nil,
			[]string{
				"move.ref d1 a0 b0 c0",
				"resume d1 a1 b0 c0 takes[ref] gives[i32] table=[3]",
				"return d0 a1 b0 c0 takes[i32]",
				"release.ref d0 a2 b0 c0",
				"return d0 a1 b0 c0 takes[i32]",
			},
		},
		{
			"a suspension hands over its params and takes the tag's returns",
			function(nil, k(1), op(instr.SUSPEND, 0), op(instr.DROP)), 0, nil,
			[]string{"const.i32 d0 a0 b0 c0 #1", "suspend d0 a0 b0 c0 takes[i32] gives[i64]", "done d0 a0 b0 c0"},
		},
		{
			"a throw consumes its operand and does not go on",
			function(nil, k(1), op(instr.THROW)), 0, nil,
			[]string{"const.i32 d0 a0 b0 c0 #1", "exec throw d0 a0 b0 c0 takes[i32]"},
		},
		{
			"a call of an unknown type leaves",
			function([]types.Type{anything}, get(0), op(instr.CALL)), 0, nil,
			[]string{"leave d0 a0 b0 c0"},
		},
		{
			"arithmetic on any leaves",
			function([]types.Type{anything}, get(0), get(0), op(instr.I32_ADD)), 0, nil,
			[]string{"leave d0 a0 b0 c0"},
		},
		{
			"a count known only at run time leaves",
			function([]types.Type{i32}, get(0), op(instr.ARRAY_NEW, 0)), 0, nil,
			[]string{"leave d0 a0 b0 c0"},
		},
		{
			"a scalar where a typed value is declared leaves",
			function([]types.Type{str}, k(1), set(0)), 0, nil,
			[]string{"leave d0 a0 b0 c0"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			code := register.Compile(register.Unit{Module: module, Function: tt.fn, Address: tt.at, Hints: tt.hints})

			require.Equal(t, strings.Join(tt.want, "\n")+"\n", list(code))
		})
	}

	t.Run("states the entries and the registers", func(t *testing.T) {
		fn := assemble(t, []types.Type{i1, i32}, func(b *instr.Builder) {
			loop := b.Label()
			b.Emit(instr.I32_CONST, 1)
			b.Bind(loop).Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_SET, 0).Br(loop)
		})

		code := register.Compile(register.Unit{Module: module, Function: fn})

		require.Equal(t, []register.Entry{{IP: 0, Node: 0}, {IP: 5, Node: 2, Stack: []types.Kind{types.KindI32}}}, code.Entries)
		require.Equal(t, 4, code.Size)
	})

	t.Run("weighs a back edge by every instruction of its loop", func(t *testing.T) {
		// The reads of locals and constants have no node of their own.
		b := instr.NewBuilder()
		loop, done := b.Label(), b.Label()
		b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1000).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
		b.Bind(done)
		code, err := b.Assemble()
		require.NoError(t, err)

		got := register.Compile(register.Unit{Module: &transform.Module{}, Function: function([]types.Type{types.TypeI32()}, code...)})

		var back []int
		for _, n := range got.Nodes {
			if n.Weight > 0 {
				back = append(back, n.Weight)
			}
		}
		require.Equal(t, []int{register.Grain + 9}, back)
		require.Equal(t, register.Grain, got.Weight)
	})
}

func TestCode_Frame(t *testing.T) {
	i32, i64, str := types.TypeI32(), types.TypeI64(), types.TypeString()
	lent := &types.Function{Typ: &types.FunctionType{Params: []types.Type{str}}}
	module := &transform.Module{
		Constants: []types.Boxed{types.BoxRef(1)},
		Objects:   transform.Objects{1: transform.NewObject(lent)},
		Tags:      []*types.Tag{{Type: &types.FunctionType{}}},
	}
	for _, tt := range []struct {
		name string
		fn   *types.Function
		node int
		want register.Frame
	}{
		{
			"a trapping operation has its operands where they are",
			function([]types.Type{i32}, instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_DIV_S), instr.MustNew(instr.DROP)), 0,
			register.Frame{IP: 7, Stack: []register.Value{
				{Location: register.InSlot, Kind: types.KindI32},
				{Location: register.InConst, Kind: types.KindI32},
			}},
		},
		{
			"a reference in its position is owned, one in a slot borrowed",
			function([]types.Type{str}, instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.STRING_CONCAT), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.REF_EQ)), 1,
			register.Frame{IP: 7, Stack: []register.Value{
				{Location: register.InReg, Reg: 1, Kind: types.KindRef, Owned: true},
				{Location: register.InSlot, Kind: types.KindRef},
			}},
		},
		{
			"a call lends an argument that stays in its slot",
			function([]types.Type{str}, instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)), 1,
			register.Frame{IP: 5, Stack: []register.Value{
				{Location: register.InSlot, Kind: types.KindRef},
				{Location: register.InConst, Imm: uint64(types.BoxRef(1)), Kind: types.KindRef},
			}},
		},
		{
			"a suspension keeps the operands below where they are",
			function([]types.Type{i64}, instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.SUSPEND, 0)), 0,
			register.Frame{IP: 2, Stack: []register.Value{{Location: register.InSlot, Kind: types.KindI64}}},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			code := register.Compile(register.Unit{Module: module, Function: tt.fn})

			require.Equal(t, tt.want, code.Frame(&code.Nodes[tt.node]))
		})
	}
}

// assemble is function over code a builder writes, for labels.
func assemble(t *testing.T, slots []types.Type, build func(*instr.Builder)) *types.Function {
	b := instr.NewBuilder()
	build(b)
	code, err := b.Assemble()
	require.NoError(t, err)
	fn := function(slots, code...)
	fn.Handlers = b.Handlers()
	return fn
}

func BenchmarkCompile(b *testing.B) {
	i32 := types.TypeI32()
	ints := types.NewArrayType(i32)
	callee := &types.Function{Typ: &types.FunctionType{Params: []types.Type{i32}, Returns: []types.Type{i32}}}
	callee.Code = instr.Marshal([]instr.Instruction{instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.RETURN)})
	module := &transform.Module{
		Constants: []types.Boxed{types.BoxRef(1)},
		Objects:   transform.Objects{1: transform.NewObject(callee)},
		Types:     []types.Type{ints},
	}
	builder := instr.NewBuilder()
	loop, end := builder.Label(), builder.Label()
	builder.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 100).Emit(instr.I32_GE_S).BrIf(end)
	builder.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.ARRAY_GET)
	builder.Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.I32_CONST, 3).Emit(instr.I32_MUL).Emit(instr.ARRAY_SET)
	builder.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
	builder.Bind(end)
	code, err := builder.Assemble()
	require.NoError(b, err)
	fn := function([]types.Type{i32, ints}, code...)
	unit := register.Unit{Module: module, Function: fn}

	b.ReportAllocs()
	for b.Loop() {
		register.Compile(unit)
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64(len(code)), "ns/instr")
}
