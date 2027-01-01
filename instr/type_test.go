package instr_test

import (
	"strings"
	"testing"

	"github.com/siyul-park/minivm/instr"
	"github.com/stretchr/testify/require"
)

func TestTypeOf(t *testing.T) {
	t.Run("defined opcode", func(t *testing.T) {
		require.Equal(t, instr.Type{
			Mnemonic: "i32.const",
			Widths:   []int{4},
			Push:     []instr.Kind{instr.KindI32},
		}, instr.TypeOf(instr.I32_CONST))
	})

	t.Run("undefined opcode", func(t *testing.T) {
		require.Zero(t, instr.TypeOf(instr.Opcode(0xff)))
	})

	t.Run("operand spaces name every indexing operand", func(t *testing.T) {
		spaces := map[instr.Opcode][]instr.Space{
			instr.CONST_GET:          {instr.SpaceConst},
			instr.GLOBAL_GET:         {instr.SpaceGlobal},
			instr.GLOBAL_SET:         {instr.SpaceGlobal},
			instr.GLOBAL_TEE:         {instr.SpaceGlobal},
			instr.LOCAL_GET:          {instr.SpaceLocal},
			instr.LOCAL_SET:          {instr.SpaceLocal},
			instr.LOCAL_TEE:          {instr.SpaceLocal},
			instr.UPVAL_GET:          {instr.SpaceUpval},
			instr.UPVAL_SET:          {instr.SpaceUpval},
			instr.REF_TEST:           {instr.SpaceType},
			instr.REF_CAST:           {instr.SpaceType},
			instr.ARRAY_NEW:          {instr.SpaceType},
			instr.ARRAY_NEW_DEFAULT:  {instr.SpaceType},
			instr.STRUCT_NEW:         {instr.SpaceType},
			instr.STRUCT_NEW_DEFAULT: {instr.SpaceType},
			instr.MAP_NEW:            {instr.SpaceType},
			instr.MAP_NEW_DEFAULT:    {instr.SpaceType},
			instr.SUSPEND:            {instr.SpaceTag},
			instr.ARRAY_ITER:         {instr.SpaceTag},
			instr.MAP_ITER:           {instr.SpaceTag},
			instr.STRING_ITER:        {instr.SpaceTag},
			instr.RESUME:             {instr.SpaceTag},
			instr.RESUME_THROW:       {instr.SpaceTag},
		}
		for code := 0; code < 256; code++ {
			op := instr.Opcode(code)
			if !instr.Valid(op) {
				continue
			}
			require.Equal(t, spaces[op], instr.TypeOf(op).Spaces, instr.TypeOf(op).Mnemonic)
		}
	})

	t.Run("opcodes without a static effect have a verifier policy", func(t *testing.T) {
		policies := map[instr.Opcode]string{
			instr.NOP:          "fixed zero effect",
			instr.UNREACHABLE:  "terminator",
			instr.DUP:          "duplicates the current top kind",
			instr.SWAP:         "swaps the current top kinds",
			instr.BR:           "fixed zero effect",
			instr.SELECT:       "unifies the selected operand kinds",
			instr.CALL:         "uses the statically known callee signature",
			instr.RETURN:       "checks the declared return arity",
			instr.RETURN_CALL:  "uses the statically known callee signature",
			instr.GLOBAL_TEE:   "preserves the stored value on the stack",
			instr.LOCAL_GET:    "uses the declared local kind",
			instr.LOCAL_TEE:    "preserves the stored value on the stack",
			instr.CONST_GET:    "uses the constant value kind",
			instr.UPVAL_GET:    "uses the declared capture kind",
			instr.STRUCT_NEW:   "uses the declared struct field count",
			instr.ARRAY_NEW:    "uses the constant count on the stack",
			instr.ARRAY_APPEND: "uses the constant count on the stack",
			instr.MAP_NEW:      "uses the constant count on the stack",
			instr.CLOSURE_NEW:  "uses the constant callee's captures",
			instr.SUSPEND:      "uses the tag's declared params and returns",
			instr.RESUME:       "uses the continuation's static signature and the clause tags",
			instr.RESUME_THROW: "uses the continuation's static signature and the clause tags",
		}
		for code := 0; code < 256; code++ {
			op := instr.Opcode(code)
			if !instr.Valid(op) {
				continue
			}
			typ := instr.TypeOf(op)
			if typ.Pop != nil || typ.Push != nil {
				continue
			}
			require.NotEmpty(t, policies[op])
		}
	})
}

func TestValid(t *testing.T) {
	mnemonics := make(map[string]instr.Opcode)
	for op := instr.NOP; op <= instr.STRING_ITER; op++ {
		require.True(t, instr.Valid(op))
		typ := instr.TypeOf(op)
		require.NotEmpty(t, typ.Mnemonic)
		_, exists := mnemonics[typ.Mnemonic]
		require.False(t, exists)
		mnemonics[typ.Mnemonic] = op
		for _, width := range typ.Widths {
			require.Contains(t, []int{-8, -4, -2, -1, 1, 2, 4, 8}, width)
		}
	}

	require.Equal(t, instr.I32_CONST, mnemonics["i32.const"])
	for code := int(instr.STRING_ITER) + 1; code < 256; code++ {
		require.False(t, instr.Valid(instr.Opcode(code)))
	}
}

func TestOpcode_Reads(t *testing.T) {
	t.Run("names the storage an opcode reads", func(t *testing.T) {
		require.True(t, instr.LOCAL_GET.Reads(instr.Local))
		require.True(t, instr.GLOBAL_GET.Reads(instr.Global))
		require.True(t, instr.UPVAL_GET.Reads(instr.Upval))
		require.True(t, instr.ARRAY_GET.Reads(instr.Heap))
		require.True(t, instr.ARRAY_SET.Reads(instr.Heap))
		require.False(t, instr.ARRAY_NEW_DEFAULT.Reads(instr.Heap))
		require.False(t, instr.I32_ADD.Reads(instr.Heap))
	})

	t.Run("holds every container opcode to its namespace", func(t *testing.T) {
		spaces := map[string]instr.Effect{
			"local": instr.Local, "global": instr.Global, "upval": instr.Upval,
			"array": instr.Heap, "map": instr.Heap, "struct": instr.Heap,
			"string": instr.Heap, "error": instr.Heap, "cont": instr.Heap,
		}
		for op := instr.NOP; op <= instr.STRING_ITER; op++ {
			mnemonic := instr.TypeOf(op).Mnemonic
			space, _, ok := strings.Cut(mnemonic, ".")
			if effect, named := spaces[space]; ok && named {
				require.True(t, op.Reads(effect) || op.Writes(effect))
			}
		}
	})
}

func TestOpcode_Writes(t *testing.T) {
	t.Run("names the storage an opcode writes", func(t *testing.T) {
		require.True(t, instr.LOCAL_SET.Writes(instr.Local))
		require.True(t, instr.LOCAL_TEE.Writes(instr.Local))
		require.False(t, instr.LOCAL_GET.Writes(instr.Local))
		require.True(t, instr.ARRAY_SET.Writes(instr.Heap))
		require.True(t, instr.ARRAY_NEW_DEFAULT.Writes(instr.Heap))
		require.False(t, instr.ARRAY_GET.Writes(instr.Heap))
	})

	t.Run("enters a frame only where a call or resume does", func(t *testing.T) {
		for op := instr.NOP; op <= instr.STRING_ITER; op++ {
			want := op == instr.CALL || op == instr.RETURN_CALL || op == instr.RESUME || op == instr.RESUME_THROW
			require.Equal(t, want, op.Writes(instr.Frame))
		}
	})

	t.Run("moves the instruction pointer only where control leaves", func(t *testing.T) {
		leaves := map[instr.Opcode]bool{
			instr.BR: true, instr.BR_IF: true, instr.BR_TABLE: true,
			instr.CALL: true, instr.RETURN: true, instr.RETURN_CALL: true,
			instr.THROW: true, instr.UNREACHABLE: true,
			instr.SUSPEND: true, instr.RESUME: true, instr.RESUME_THROW: true,
		}
		for op := instr.NOP; op <= instr.STRING_ITER; op++ {
			require.Equal(t, leaves[op], op.Writes(instr.Branch))
		}
	})
}

func TestOpcode_IsPure(t *testing.T) {
	t.Run("computes from its operands alone", func(t *testing.T) {
		require.True(t, instr.I32_ADD.IsPure())
		require.True(t, instr.F64_LT.IsPure())
		require.True(t, instr.REF_IS_NULL.IsPure())
		require.True(t, instr.SELECT.IsPure())
	})

	t.Run("rejects an opcode that touches anything else", func(t *testing.T) {
		require.False(t, instr.ARRAY_LEN.IsPure())
		require.False(t, instr.STRING_EQ.IsPure())
		require.False(t, instr.REF_EQ.IsPure())
		require.False(t, instr.LOCAL_GET.IsPure())
		require.False(t, instr.CALL.IsPure())
		require.False(t, instr.MAP_NEW.IsPure())
	})

	t.Run("rejects an opcode that yields nothing", func(t *testing.T) {
		require.False(t, instr.NOP.IsPure())
		require.False(t, instr.DROP.IsPure())
	})
}

func TestOpcode_Traps(t *testing.T) {
	t.Run("marks integer division, which traps on a zero divisor", func(t *testing.T) {
		for _, op := range []instr.Opcode{
			instr.I32_DIV_S, instr.I32_DIV_U, instr.I32_REM_S, instr.I32_REM_U,
			instr.F32_DIV, instr.F32_REM, instr.F32_MOD, instr.F64_DIV, instr.F64_REM, instr.F64_MOD,
			instr.I64_DIV_S, instr.I64_DIV_U, instr.I64_REM_S, instr.I64_REM_U,
		} {
			require.True(t, op.Traps(), instr.TypeOf(op).Mnemonic)
			require.True(t, op.IsPure(), instr.TypeOf(op).Mnemonic)
		}
	})

	t.Run("marks resume and resume_throw, which trap on a consumed, running, or mistyped continuation", func(t *testing.T) {
		require.True(t, instr.RESUME.Traps())
		require.True(t, instr.RESUME_THROW.Traps())
	})

	t.Run("marks ref.eq and ref.ne, which trap on a comparison that reaches too much", func(t *testing.T) {
		require.True(t, instr.REF_EQ.Traps())
		require.True(t, instr.REF_NE.Traps())
	})

	t.Run("marks ref.to_value and ref.to_pointer, which trap on an object without the form", func(t *testing.T) {
		require.True(t, instr.REF_TO_VALUE.Traps())
		require.True(t, instr.REF_TO_POINTER.Traps())
	})

	t.Run("leaves an operation total over its operands unmarked", func(t *testing.T) {
		require.False(t, instr.I32_ADD.Traps())
		require.False(t, instr.F64_MUL.Traps())
		require.False(t, instr.NOP.Traps())
	})
}

func TestSpace_String(t *testing.T) {
	for space, name := range map[instr.Space]string{
		instr.SpaceConst:  "const",
		instr.SpaceGlobal: "global",
		instr.SpaceType:   "type",
		instr.SpaceTag:    "tag",
		instr.SpaceLocal:  "local",
		instr.SpaceUpval:  "upval",
	} {
		require.Equal(t, name, space.String())
	}
	require.Equal(t, "space(0)", instr.Space(0).String())
}
