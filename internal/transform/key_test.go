package transform_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/types"
)

func TestNewKeyPass(t *testing.T) {
	t.Run("returns a pass over ssa.Function", func(t *testing.T) {
		var p pass.Pass[*ssa.Function] = transform.NewKeyPass(nil, nil)
		require.NotNil(t, p)
	})
}

func TestKeyPass_Run(t *testing.T) {
	record := func(typs ...types.Type) *types.StructType {
		var fields []types.StructField
		for _, typ := range typs {
			fields = append(fields, types.NewStructField(typ))
		}
		return types.NewStructType(fields...)
	}
	pair := record(types.TypeI64(), types.TypeI8())
	// translate returns the SSA of a function of a map of any keys, an i64, and
	// an i32, whose type table is table.
	translate := func(t *testing.T, table []types.Type, elem types.Type, emit func(b *instr.Builder)) *ssa.Function {
		fn := &types.Function{
			Typ:    &types.FunctionType{Params: []types.Type{types.NewMapType(types.TypeAny(), elem), types.TypeI64(), types.TypeI32()}},
			Locals: []types.Type{types.TypeAny()},
			Code:   assemble(t, emit),
		}
		out, _, err := transform.Translate(transform.Module{Types: table}, nil, 1, fn, 0)
		require.NoError(t, err)
		return out
	}
	const at = 6
	lookup := func(code instr.Opcode) func(b *instr.Builder) {
		return func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 2)
			b.Emit(instr.STRUCT_NEW, 0).Emit(instr.REF_TO_VALUE).Emit(code).Emit(instr.DROP)
			if code == instr.MAP_LOOKUP {
				b.Emit(instr.DROP)
			}
			b.Emit(instr.RETURN)
		}
	}

	t.Run("looks up by the fields and resumes every exit at the struct.new", func(t *testing.T) {
		for _, tt := range []struct {
			code instr.Opcode
			op   ssa.Op
		}{{instr.MAP_GET, ssa.OpMapGet}, {instr.MAP_LOOKUP, ssa.OpMapLookup}} {
			fn := translate(t, []types.Type{pair}, types.TypeI32(), lookup(tt.code))

			_, err := transform.NewKeyPass([]types.Type{pair}, nil).Run(pass.NewManager(), fn)

			require.NoError(t, err)
			require.NoError(t, ssa.Verify(pass.NewManager(), fn))
			ips := map[ssa.Value]int{}
			type step struct {
				op ssa.Op
				ip int
			}
			var got []step
			for _, operation := range fn.Block(0).Operations {
				switch operation.Op {
				case ssa.OpState:
					ips[operation.Results[0]] = operation.Frames[0].IP
				case ssa.OpLoad, ssa.OpGuardKind:
				default:
					got = append(got, step{operation.Op, ips[operation.State]})
				}
			}
			require.Equal(t, []step{{ssa.OpStructKey, 0}, {ssa.OpGuardShape, at}, {tt.op, at}}, got)
		}
	})

	t.Run("keeps a struct that does more than serve one lookup, or whose lookup native code does not run", func(t *testing.T) {
		wide := record(slices.Repeat([]types.Type{types.TypeI64()}, 5)...)
		text := record(types.TypeString())
		table := func(b *instr.Builder) *instr.Builder { return b.Emit(instr.LOCAL_GET, 0) }
		made := func(b *instr.Builder) *instr.Builder {
			return b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 2).Emit(instr.STRUCT_NEW, 0)
		}
		dropped := []string{}
		for _, tt := range []struct {
			name    string
			typ     *types.StructType
			elem    types.Type
			refuted bool
			emit    func(b *instr.Builder)
		}{
			{"a key looked up twice", pair, types.TypeI32(), false, func(b *instr.Builder) {
				made(b).Emit(instr.REF_TO_VALUE).Emit(instr.DUP)
				table(b).Emit(instr.SWAP).Emit(instr.MAP_GET).Emit(instr.DROP)
				table(b).Emit(instr.SWAP).Emit(instr.MAP_GET).Emit(instr.DROP).Emit(instr.RETURN)
			}},
			{"a key a local keeps", pair, types.TypeI32(), false, func(b *instr.Builder) {
				made(table(b)).Emit(instr.REF_TO_VALUE).Emit(instr.LOCAL_TEE, 3).Emit(instr.MAP_GET).Emit(instr.DROP).Emit(instr.RETURN)
			}},
			{"a pointer", pair, types.TypeI32(), false, func(b *instr.Builder) {
				made(table(b)).Emit(instr.MAP_GET).Emit(instr.DROP).Emit(instr.RETURN)
			}},
			{"a stored key", pair, types.TypeI32(), false, func(b *instr.Builder) {
				made(table(b)).Emit(instr.REF_TO_VALUE).Emit(instr.I32_CONST, 1).Emit(instr.MAP_SET).Emit(instr.RETURN)
			}},
			{"more fields than native code compares", wide, types.TypeI32(), false, func(b *instr.Builder) {
				table(b)
				for range 5 {
					b.Emit(instr.LOCAL_GET, 1)
				}
				b.Emit(instr.STRUCT_NEW, 0).Emit(instr.REF_TO_VALUE).Emit(instr.MAP_GET).Emit(instr.DROP).Emit(instr.RETURN)
			}},
			{"a reference field", text, types.TypeI32(), false, func(b *instr.Builder) {
				table(b).Emit(instr.REF_NULL).Emit(instr.STRUCT_NEW, 0).Emit(instr.REF_TO_VALUE).Emit(instr.MAP_GET).Emit(instr.DROP).Emit(instr.RETURN)
			}},
			{"an element native code does not read", pair, types.TypeI64(), false, lookup(instr.MAP_GET)},
			{"a refuted offset", pair, types.TypeI32(), true, lookup(instr.MAP_GET)},
		} {
			fn := translate(t, []types.Type{tt.typ}, tt.elem, tt.emit)
			var profiles transform.Profiles
			if tt.refuted {
				profiles = transform.Profiles{nil, {Refuted: map[int]bool{at: true}}}
			}

			preserved, err := transform.NewKeyPass([]types.Type{tt.typ}, profiles).Run(pass.NewManager(), fn)

			require.NoError(t, err)
			if preserved != pass.All {
				dropped = append(dropped, tt.name)
			}
		}
		require.Empty(t, dropped)
	})
}
