package transform_test

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

type run[U, R any] func(*pass.AnalysisManager, U) (R, error)

// sliceFunction returns a function that slices its array param and stores the
// slice to a global of bytes.
func sliceFunction(array types.Type) *types.Function {
	return types.NewFunctionBuilder(&types.FunctionType{
		Params:  []types.Type{array, types.TypeI32()},
		Returns: []types.Type{types.TypeI32()}}).Append(
		instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.ARRAY_SLICE),
		instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.SWAP),
		instr.MustNew(instr.GLOBAL_SET, 0), instr.MustNew(instr.RETURN)).MustBuild()
}

func pipeline() *pass.Pipeline[*ssa.Function] {
	pipeline := pass.NewPipeline[*ssa.Function]()
	pipeline.Add(transform.NewFoldPass())
	pipeline.Add(transform.NewPromotePass())
	pipeline.Add(transform.NewCSEPass())
	pipeline.Add(transform.NewGuardPass())
	pipeline.Add(transform.NewLICMPass())
	pipeline.Add(transform.NewDCEPass())
	return pipeline
}

// castOrBranch appends the cast of the stack's top to the type at index, which
// branches to miss with the value untouched when it does not hold.
func castOrBranch(fn *types.FunctionBuilder, index uint64, miss instr.Label) {
	fn.Append(instr.MustNew(instr.DUP), instr.MustNew(instr.REF_TEST, index), instr.MustNew(instr.I32_EQZ))
	fn.BrIf(miss)
	fn.Append(instr.MustNew(instr.REF_CAST, index))
}

// positioned gives the instruction at index i of code the source base+i+1.
func positioned(code []byte, base uint32) []instr.Position {
	var positions []instr.Position
	var i uint32
	instr.ForEach(code, func(ip int, _ instr.Instruction) bool {
		positions = append(positions, instr.Position{IP: ip, Source: base + i + 1})
		i++
		return true
	})
	return positions
}

// sourcesOf returns the source covering each instruction of code.
func sourcesOf(code []byte, positions []instr.Position) []uint32 {
	var sources []uint32
	instr.ForEach(code, func(ip int, _ instr.Instruction) bool {
		sources = append(sources, instr.Find(positions, ip))
		return true
	})
	return sources
}

func duplicateConstants(input *program.Program) *program.Program {
	out := *input
	out.Code = append([]byte(nil), input.Code...)
	out.Locals = append([]types.Type(nil), input.Locals...)
	out.Handlers = append([]instr.Handler(nil), input.Handlers...)
	out.Constants = append([]types.Value(nil), input.Constants...)
	for i, v := range out.Constants {
		fn, ok := v.(*types.Function)
		if !ok {
			continue
		}
		copied := *fn
		copied.Code = append([]byte(nil), fn.Code...)
		copied.Locals = append([]types.Type(nil), fn.Locals...)
		copied.Handlers = append([]instr.Handler(nil), fn.Handlers...)
		out.Constants[i] = &copied
	}
	return &out
}

func TestNewSSAPass(t *testing.T) {
	require.NotNil(t, transform.NewSSAPass(pass.NewPipeline[*ssa.Function](), false))
	require.NotNil(t, transform.NewSSAPass(pass.NewPipeline[*ssa.Function](), true))
}

func TestSSAPass_Run(t *testing.T) {
	t.Run("a round trip preserves what a program does", func(t *testing.T) {
		assemble := func(emit func(b *program.Builder)) *program.Program {
			b := program.NewBuilder()
			emit(b)
			prog, err := b.Build()
			require.NoError(t, err)
			return prog
		}
		sum := types.NewFunctionBuilder(&types.FunctionType{
			Params:  []types.Type{types.TypeI32(), types.TypeI32()},
			Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_ADD),
			instr.MustNew(instr.RETURN)).MustBuild()

		fib := types.NewFunctionBuilder(&types.FunctionType{
			Params:  []types.Type{types.TypeI32()},
			Returns: []types.Type{types.TypeI32()}})
		base := fib.Label()
		fib.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_LT_S))
		fib.BrIf(base)
		fib.Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_SUB),
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_SUB),
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
			instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN))
		fib.Bind(base).Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.RETURN))

		total := types.NewFunctionBuilder(&types.FunctionType{
			Params:  []types.Type{types.NewArrayType(types.TypeI32())},
			Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32(), types.TypeI32())
		header, done := total.Label(), total.Label()
		total.Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 1))
		total.Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 2))
		total.Bind(header)
		total.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.ARRAY_LEN), instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_LE_S))
		total.BrIf(done)
		total.Append(
			instr.MustNew(instr.LOCAL_GET, 1),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.ARRAY_GET),
			instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 1),
			instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 2))
		total.Br(header)
		total.Bind(done).Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.RETURN))
		for name, prog := range map[string]*program.Program{
			"constants": program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 20), instr.MustNew(instr.I32_CONST, 22), instr.MustNew(instr.I32_ADD)}),
			"stack shuffles": program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.I32_CONST, 3),
				instr.MustNew(instr.SWAP), instr.MustNew(instr.DUP), instr.MustNew(instr.DROP), instr.MustNew(instr.I32_SUB)}),
			"select": program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2),
				instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.SELECT)}),
			"globals": program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.GLOBAL_SET, 0),
				instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.I32_ADD)}, program.WithGlobals(types.TypeI32())),
			"locals": program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.LOCAL_TEE, 0),
				instr.MustNew(instr.LOCAL_SET, 0), instr.MustNew(instr.LOCAL_GET, 0)}, program.WithLocals(types.TypeI32())),
			"constantFunction array": program.New([]instr.Instruction{
				instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_GET)}, program.WithConstants(types.TypedArray[int32]{10, 20, 30})),
			"constantFunction string": program.New([]instr.Instruction{
				instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.STRING_LEN)}, program.WithConstants(types.String("hello"))),
			"recursion": program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 12), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(fib.MustBuild())),
			"array loop": program.New([]instr.Instruction{
				instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(total.MustBuild(), types.TypedArray[int32]{1, 2, 3, 4})),
			"call": program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.I32_CONST, 4),
				instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(sum)),
			"branch": assemble(func(b *program.Builder) {
				other, done := b.Label(), b.Label()
				b.Emit(instr.I32_CONST, 1).BrIf(other)
				b.Emit(instr.I32_CONST, 2).Br(done)
				b.Bind(other).Emit(instr.I32_CONST, 3)
				b.Bind(done)
			}),
			"branch table": assemble(func(b *program.Builder) {
				one, two, done := b.Label(), b.Label(), b.Label()
				b.Locals(types.TypeI32())
				b.Emit(instr.I32_CONST, 1).BrTable(done, one, two)
				b.Bind(one).Emit(instr.I32_CONST, 1).Emit(instr.LOCAL_SET, 0).Br(done)
				b.Bind(two).Emit(instr.I32_CONST, 2).Emit(instr.LOCAL_SET, 0)
				b.Bind(done).Emit(instr.LOCAL_GET, 0)
			}),
			"loop": assemble(func(b *program.Builder) {
				header, done := b.Label(), b.Label()
				b.Locals(types.TypeI32())
				b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0)
				b.Bind(header)
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 10).Emit(instr.I32_GE_S).BrIf(done)
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
				b.Br(header)
				b.Bind(done).Emit(instr.LOCAL_GET, 0)
			}),
			"branch past the end": assemble(func(b *program.Builder) {
				done := b.Label()
				b.Locals(types.TypeI32())
				b.Emit(instr.I32_CONST, 1).BrIf(done)
				b.Emit(instr.I32_CONST, 2).Emit(instr.LOCAL_SET, 0)
				b.Bind(done)
			}),
			"backward branch at the end": assemble(func(b *program.Builder) {
				header := b.Label()
				b.Locals(types.TypeI32()).Globals(types.TypeI32())
				b.Emit(instr.I32_CONST, 3).Emit(instr.LOCAL_SET, 0)
				b.Bind(header)
				b.Emit(instr.GLOBAL_GET, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.GLOBAL_SET, 0)
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB).Emit(instr.LOCAL_TEE, 0)
				b.Emit(instr.I32_CONST, 0).Emit(instr.I32_GT_S).BrIf(header)
			})} {
			require.NoError(t, program.Verify(prog))
			want, wantErr := executionResult(t, prog)

			got := duplicateConstants(prog)
			_, err := transform.NewSSAPass(pass.NewPipeline[*ssa.Function](), false).Run(pass.NewAnalysisManager(), got)
			require.NoError(t, err)
			require.NoError(t, program.Verify(got))

			values, message := executionResult(t, got)
			require.Equal(t, wantErr, message, name)
			require.Equal(t, want, values, name)
		}
	})

	{
		o3 := pass.NewPipeline[*ssa.Function]()
		o3.Add(transform.O3()...)
		build := func(t *testing.T, emit func(b *program.Builder)) *program.Program {
			b := program.NewBuilder()
			emit(b)
			prog, err := b.Build()
			require.NoError(t, err)
			require.NoError(t, program.Verify(prog))
			return prog
		}

		t.Run("a local load whose slot no store reaches before a use is not homed: an outer loop's store does not home a hoisted load", func(t *testing.T) {
			prog := build(t, func(b *program.Builder) {
				outer, outerDone, inner, innerDone := b.Label(), b.Label(), b.Label(), b.Label()
				b.Locals(types.NewArrayType(types.TypeI32()), types.TypeI32(), types.TypeI32(), types.TypeI32())
				b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1).Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 2)
				b.Bind(outer)
				b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 3).Emit(instr.I32_GE_S).BrIf(outerDone)
				b.ConstGet(types.TypedArray[int32]{1, 2, 3, 4}).Emit(instr.LOCAL_SET, 0)
				b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 3)
				b.Bind(inner)
				b.Emit(instr.LOCAL_GET, 3).Emit(instr.I32_CONST, 4).Emit(instr.I32_GE_S).BrIf(innerDone)
				b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 3).Emit(instr.ARRAY_GET).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
				b.Emit(instr.LOCAL_GET, 3).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 3)
				b.Br(inner)
				b.Bind(innerDone)
				b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
				b.Br(outer)
				b.Bind(outerDone).Emit(instr.LOCAL_GET, 1)
			})
			want, wantErr := executionResult(t, prog)

			got := duplicateConstants(prog)
			_, err := transform.NewSSAPass(o3, false).Run(pass.NewAnalysisManager(), got)
			require.NoError(t, err)
			require.NoError(t, program.Verify(got))
			require.LessOrEqual(t, len(got.Locals), len(prog.Locals))

			values, message := executionResult(t, got)
			require.Equal(t, wantErr, message)
			require.Equal(t, want[0], values[0])
		})

		t.Run("a local load whose slot no store reaches before a use is not homed: a store on a path to a use homes the load", func(t *testing.T) {
			prog := build(t, func(b *program.Builder) {
				join := b.Label()
				b.Locals(types.NewArrayType(types.TypeI32())).Globals(types.TypeI32(), types.TypeI32())
				b.ConstGet(types.TypedArray[int32]{1, 2}).Emit(instr.LOCAL_SET, 0)
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.ARRAY_LEN).Emit(instr.GLOBAL_SET, 1)
				b.Emit(instr.GLOBAL_GET, 0).BrIf(join)
				b.ConstGet(types.TypedArray[int32]{1, 2, 3}).Emit(instr.LOCAL_SET, 0)
				b.Bind(join).Emit(instr.LOCAL_GET, 0).Emit(instr.ARRAY_LEN)
			})

			// The join reads the array its entry loaded, past the store that
			// replaced it, so only a homed load gives the first array's length.
			reread := pass.NewPipeline[*ssa.Function]()
			reread.Add(run[*ssa.Function, pass.Preserved](func(_ *pass.AnalysisManager, f *ssa.Function) (pass.Preserved, error) {
				first := ssa.Value(-1)
				for id := range f.Len() {
					block := f.Block(id)
					for i, operation := range block.Operations {
						if operation.Op != ssa.OpLoad || operation.Slot.Space != ssa.SpaceLocal {
							continue
						}
						if first < 0 {
							first = operation.Results[0]
							continue
						}
						for _, later := range block.Operations[i+1:] {
							for k, arg := range later.Args {
								if arg == operation.Results[0] {
									later.Args[k] = first
								}
							}
						}
					}
				}
				return pass.None, nil
			}))
			got := duplicateConstants(prog)
			_, err := transform.NewSSAPass(reread, false).Run(pass.NewAnalysisManager(), got)
			require.NoError(t, err)
			require.NoError(t, program.Verify(got))

			values, message := executionResult(t, got)
			require.Empty(t, message)
			require.Equal(t, types.I32(2), values[0])
		})
	}

	t.Run("a round trip preserves what a generated program does, whatever passes it runs", func(t *testing.T) {
		rnd := rand.New(rand.NewSource(1))
		rewritten := 0
		for range 2000 {
			prog := generatedProgram(t, rnd)
			require.NoError(t, program.Verify(prog))
			want, wantErr := executionResult(t, prog)

			o3 := pass.NewPipeline[*ssa.Function]()
			o3.Add(transform.O3()...)
			for _, pipeline := range []*pass.Pipeline[*ssa.Function]{pass.NewPipeline[*ssa.Function](), pipeline(), o3} {
				got := duplicateConstants(prog)
				preserved, err := transform.NewSSAPass(pipeline, false).Run(pass.NewAnalysisManager(), got)
				require.NoError(t, err)
				require.NoError(t, program.Verify(got))
				if preserved != pass.All {
					rewritten++
				}

				values, message := executionResult(t, got)
				require.Equal(t, wantErr, message)
				require.Equal(t, want, values)
			}
		}
		require.NotZero(t, rewritten)
	})

	t.Run("folds a window every pure opcode computes from constants alone", func(t *testing.T) {
		pipeline := pass.NewPipeline[*ssa.Function]()
		pipeline.Add(transform.NewFoldPass())
		pipeline.Add(transform.NewDCEPass())

		folded := map[instr.Opcode]bool{}
		push := func(kind instr.Kind, v float64) (instr.Instruction, bool) {
			switch kind {
			case instr.KindI1, instr.KindI8, instr.KindI32, instr.KindAny:
				return instr.MustNew(instr.I32_CONST, uint64(uint32(int32(v)))), true
			case instr.KindI64:
				return instr.MustNew(instr.I64_CONST, uint64(int64(v))), true
			case instr.KindF32:
				return instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(float32(v)))), true
			case instr.KindF64:
				return instr.MustNew(instr.F64_CONST, math.Float64bits(v)), true
			case instr.KindRef:
				return instr.MustNew(instr.REF_NULL), true
			default:
				return nil, false
			}
		}
		windowOf := func(op instr.Opcode, left, right float64) ([]instr.Instruction, bool) {
			typ := instr.TypeOf(op)
			if len(typ.Widths) > 0 || len(typ.Pop) == 0 {
				return nil, false
			}
			code := make([]instr.Instruction, 0, len(typ.Pop)+1)
			for i := len(typ.Pop) - 1; i >= 0; i-- {
				value := left
				if i == 0 {
					value = right
				}
				inst, ok := push(typ.Pop[i], value)
				if !ok {
					return nil, false
				}
				code = append(code, inst)
			}
			return append(code, instr.MustNew(op)), true
		}

		var out []struct {
			op   instr.Opcode
			code []instr.Instruction
		}
		for op := instr.Opcode(0); op < math.MaxUint8; op++ {
			if !instr.Valid(op) || !op.IsPure() {
				continue
			}
			// Equal and negative operands tell a compare from its neighbours: lt from le, signed from unsigned.
			for _, operands := range [][2]float64{{6, 3}, {6, 0}, {6, 6}, {6, -3}, {-3, 6}} {
				if code, ok := windowOf(op, operands[0], operands[1]); ok {
					out = append(out, struct {
						op   instr.Opcode
						code []instr.Instruction
					}{op: op, code: code})
				}
			}
		}
		require.NotEmpty(t, out)
		for _, window := range out {
			prog := program.New(window.code)
			require.NoError(t, program.Verify(prog))
			values, message := executionResult(t, prog)

			got := duplicateConstants(prog)
			_, err := transform.NewSSAPass(pipeline, false).Run(pass.NewAnalysisManager(), got)
			require.NoError(t, err)
			require.NoError(t, program.Verify(got))
			if len(got.Code) < len(prog.Code) {
				folded[window.op] = true
			}

			routed, routedMessage := executionResult(t, got)
			require.Equal(t, message, routedMessage)
			require.Len(t, routed, len(values))
			for i, value := range values {
				require.IsType(t, value, routed[i])
				switch v := value.(type) {
				case types.F32:
					if math.IsNaN(float64(v)) {
						require.True(t, math.IsNaN(float64(routed[i].(types.F32))))
						continue
					}
				case types.F64:
					if math.IsNaN(float64(v)) {
						require.True(t, math.IsNaN(float64(routed[i].(types.F64))))
						continue
					}
				}
				require.Equal(t, value, routed[i])
			}
		}
		for _, op := range []instr.Opcode{
			instr.I32_XOR, instr.I32_AND, instr.I32_OR,
			instr.I64_XOR, instr.I64_AND, instr.I64_OR} {
			require.True(t, folded[op])
		}
	})

	t.Run("keeps the i1 type of a comparison xor-ed with itself", func(t *testing.T) {
		pipeline := pass.NewPipeline[*ssa.Function]()
		pipeline.Add(transform.NewFoldPass())
		pipeline.Add(transform.NewDCEPass())
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.I32_GT_U),
			instr.MustNew(instr.DUP), instr.MustNew(instr.I32_XOR)}, program.WithGlobals(types.TypeI32()))
		require.NoError(t, program.Verify(prog))
		values, message := executionResult(t, prog)

		got := duplicateConstants(prog)
		_, err := transform.NewSSAPass(pipeline, false).Run(pass.NewAnalysisManager(), got)
		require.NoError(t, err)
		require.NoError(t, program.Verify(got))

		routed, routedMessage := executionResult(t, got)
		require.Equal(t, message, routedMessage)
		require.Equal(t, values, routed)
		require.Equal(t, []types.Value{types.I1(false)}, routed)
	})

	t.Run("emits a wide i64 as an i64.const immediate, folded or pooled", func(t *testing.T) {
		folding := pass.NewPipeline[*ssa.Function]()
		folding.Add(transform.NewFoldPass())
		pooled := int64(-3750763034362895579)

		for _, tt := range []struct {
			name     string
			pipeline *pass.Pipeline[*ssa.Function]
			prog     *program.Program
			gone     string
			value    uint64
		}{
			{"a folded i64.shl", folding, program.New([]instr.Instruction{
				instr.MustNew(instr.I64_CONST, 1), instr.MustNew(instr.I64_CONST, 50), instr.MustNew(instr.I64_SHL)}), "i64.shl", 1 << 50},
			{"a const.get of a pool cell", pass.NewPipeline[*ssa.Function](), program.New([]instr.Instruction{
				instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.I64_EQZ), instr.MustNew(instr.DROP)}, program.WithConstants(types.I64(pooled))), "const.get", uint64(pooled)},
		} {
			require.NoError(t, program.Verify(tt.prog), tt.name)
			_, err := transform.NewSSAPass(tt.pipeline, false).Run(pass.NewAnalysisManager(), tt.prog)
			require.NoError(t, err, tt.name)
			require.NoError(t, program.Verify(tt.prog), tt.name)
			require.NotContains(t, instr.Format(tt.prog.Code), tt.gone, tt.name)
			require.Contains(t, instr.Format(tt.prog.Code), fmt.Sprintf("i64.const 0x%016X", tt.value), tt.name)
		}
	})

	t.Run("drops the padding an offset-preserving rewrite left behind", func(t *testing.T) {
		pipeline := pass.NewPipeline[*ssa.Function]()
		pipeline.Add(transform.NewDCEPass())

		got := program.New([]instr.Instruction{instr.MustNew(instr.NOP), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.NOP)})
		_, err := transform.NewSSAPass(pipeline, false).Run(pass.NewAnalysisManager(), got)
		require.NoError(t, err)
		require.NoError(t, program.Verify(got))
		require.Equal(t, instr.Format(instr.Marshal([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1)})), instr.Format(got.Code))
	})

	t.Run("drops a computation nothing reads", func(t *testing.T) {
		pipeline := pass.NewPipeline[*ssa.Function]()
		pipeline.Add(transform.NewDCEPass())

		got := program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2),
			instr.MustNew(instr.I32_ADD), instr.MustNew(instr.DROP)})
		_, err := transform.NewSSAPass(pipeline, false).Run(pass.NewAnalysisManager(), got)
		require.NoError(t, err)
		require.NoError(t, program.Verify(got))
		require.Empty(t, got.Code)
	})

	t.Run("drops a block nothing reaches", func(t *testing.T) {
		pipeline := pass.NewPipeline[*ssa.Function]()
		pipeline.Add(transform.NewDCEPass())
		fn := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}})
		done := fn.Label()
		fn.Append(instr.MustNew(instr.I32_CONST, 1))
		fn.Br(done)
		fn.Append(instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.DROP))
		fn.Bind(done).Append(instr.MustNew(instr.RETURN))
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(fn.MustBuild()))
		require.NoError(t, program.Verify(prog))

		want, wantErr := executionResult(t, prog)
		got := duplicateConstants(prog)
		_, err := transform.NewSSAPass(pipeline, false).Run(pass.NewAnalysisManager(), got)
		require.NoError(t, err)
		require.NoError(t, program.Verify(got))
		require.NotContains(t, instr.Format(got.Constants[0].(*types.Function).Code), "i32.const 0x00000002")

		values, message := executionResult(t, got)
		require.Equal(t, wantErr, message)
		require.Equal(t, want, values)
	})

	t.Run("eliminates a repeated computation over a repeated load", func(t *testing.T) {
		pipeline := pass.NewPipeline[*ssa.Function]()
		pipeline.Add(transform.NewForwardPass())
		pipeline.Add(transform.NewCSEPass())
		pipeline.Add(transform.NewDCEPass())

		reloaded := types.NewFunctionBuilder(&types.FunctionType{
			Params:  []types.Type{types.TypeI32(), types.TypeI32()},
			Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_ADD),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_ADD),
			instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)).MustBuild()
		shared := types.NewFunctionBuilder(&types.FunctionType{
			Params:  []types.Type{types.TypeI32()},
			Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.I32_MUL),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.I32_MUL),
			instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)).MustBuild()
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.I32_CONST, 4),
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL)}, program.WithConstants(reloaded, shared))

		want, wantErr := executionResult(t, prog)
		got := duplicateConstants(prog)
		_, err := transform.NewSSAPass(pipeline, false).Run(pass.NewAnalysisManager(), got)
		require.NoError(t, err)
		require.NoError(t, program.Verify(got))

		first := got.Constants[0].(*types.Function)
		require.NotEqual(t, instr.Format(reloaded.Code), instr.Format(first.Code))
		require.Len(t, first.Locals, 1)
		require.Equal(t, 2, strings.Count(instr.Format(first.Code), "i32.add"))

		second := got.Constants[1].(*types.Function)
		require.NotEqual(t, instr.Format(shared.Code), instr.Format(second.Code))
		require.Len(t, second.Locals, 1)
		require.Equal(t, 1, strings.Count(instr.Format(second.Code), "i32.mul"))

		values, message := executionResult(t, got)
		require.Equal(t, wantErr, message)
		require.Equal(t, want, values)
	})

	t.Run("carries a promoted loop counter through the round trip", func(t *testing.T) {
		pipeline := pass.NewPipeline[*ssa.Function]()
		pipeline.Add(transform.NewPromotePass())
		pipeline.Add(transform.NewDCEPass())

		counting := types.NewFunctionBuilder(&types.FunctionType{
			Params:  []types.Type{types.TypeI32()},
			Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32())
		header, done := counting.Label(), counting.Label()
		counting.Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 1))
		counting.Bind(header)
		counting.Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_GE_S))
		counting.BrIf(done)
		counting.Append(
			instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD),
			instr.MustNew(instr.LOCAL_SET, 1))
		counting.Br(header)
		counting.Bind(done)
		counting.Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.RETURN))
		fn := counting.MustBuild()

		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 6), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(fn))

		want, wantErr := executionResult(t, prog)
		got := duplicateConstants(prog)
		_, err := transform.NewSSAPass(pipeline, false).Run(pass.NewAnalysisManager(), got)
		require.NoError(t, err)
		require.NoError(t, program.Verify(got))

		counted := got.Constants[0].(*types.Function)
		// The body falls through its header's test, as written.
		require.Equal(t, instr.Format(fn.Code), instr.Format(counted.Code))

		values, message := executionResult(t, got)
		require.Equal(t, wantErr, message)
		require.Equal(t, want, values)
	})

	t.Run("re-emits an array loop whose hoisted guard slices the array", func(t *testing.T) {
		pipeline := pass.NewPipeline[*ssa.Function]()
		pipeline.Add(transform.NewPromotePass())
		pipeline.Add(transform.NewLICMPass())
		pipeline.Add(transform.NewDCEPass())

		total := types.NewFunctionBuilder(&types.FunctionType{
			Params:  []types.Type{types.NewArrayType(types.TypeI32())},
			Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32(), types.TypeI32())
		header, done := total.Label(), total.Label()
		total.Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 1))
		total.Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 2))
		total.Bind(header)
		total.Append(instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_CONST, 4), instr.MustNew(instr.I32_GE_S))
		total.BrIf(done)
		total.Append(
			instr.MustNew(instr.LOCAL_GET, 1),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.ARRAY_GET),
			instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 1),
			instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 2))
		total.Br(header)
		total.Bind(done).Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.RETURN))
		fn := total.MustBuild()

		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(fn, types.TypedArray[int32]{1, 2, 3, 4}))

		want, wantErr := executionResult(t, prog)
		got := duplicateConstants(prog)
		_, err := transform.NewSSAPass(pipeline, false).Run(pass.NewAnalysisManager(), got)
		require.NoError(t, err)
		require.NoError(t, program.Verify(got))

		// The body falls through its header's test, as written.
		require.Equal(t, instr.Format(fn.Code), instr.Format(got.Constants[0].(*types.Function).Code))

		values, message := executionResult(t, got)
		require.Equal(t, wantErr, message)
		require.Equal(t, want, values)
	})

	t.Run("declines a branch its own layout would put out of range", func(t *testing.T) {
		// The emitted branch spans the filler and the tail, whose dup becomes a second constant.
		four := []instr.Instruction{instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CLZ), instr.MustNew(instr.DROP)}
		five := []instr.Instruction{instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CLZ), instr.MustNew(instr.I32_CLZ), instr.MustNew(instr.DROP)}
		tail := []instr.Instruction{instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.DUP), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.DROP)}
		tailWidth := 0
		for _, in := range tail {
			tailWidth += in.Width()
		}
		tailWidth += instr.MustNew(instr.I32_CONST, 7).Width() - instr.MustNew(instr.DUP).Width()

		for _, tc := range []struct {
			name    string
			emitted int
			expects pass.Preserved
		}{
			{name: "within reach", emitted: math.MaxInt16, expects: pass.None},
			{name: "out of reach", emitted: math.MaxInt16 + 1, expects: pass.All}} {
			fn := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32())
			done := fn.Label()
			fn.Append(instr.MustNew(instr.I32_CONST, 1))
			fn.BrIf(done)
			filler := tc.emitted - tailWidth
			fives := filler % 4
			for range (filler - 5*fives) / 4 {
				fn.Append(four...)
			}
			for range fives {
				fn.Append(five...)
			}
			fn.Append(tail...)
			fn.Bind(done).Append(instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.RETURN))
			span := fn.MustBuild()
			input := program.New([]instr.Instruction{
				instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(span))
			require.NoError(t, program.Verify(input))
			want, wantErr := executionResult(t, input)
			before := input.String()

			preserved, err := transform.NewSSAPass(pass.NewPipeline[*ssa.Function](), false).Run(pass.NewAnalysisManager(), input)
			require.NoError(t, err)
			require.Equal(t, tc.expects, preserved, tc.name)
			require.NoError(t, program.Verify(input))
			if preserved == pass.All {
				require.Equal(t, before, input.String())
			}

			values, message := executionResult(t, input)
			require.Equal(t, wantErr, message)
			require.Equal(t, want, values)
		}
	})

	t.Run("emits a zero compare as a compare against a zero constant", func(t *testing.T) {
		for eqz, want := range map[instr.Opcode][]string{
			instr.I32_EQZ: {"i32.const 0", "i32.eq"},
			instr.I64_EQZ: {"i64.const 0", "i64.eq"},
		} {
			kind, ret := types.TypeI32(), types.TypeI32()
			if eqz == instr.I64_EQZ {
				kind = types.TypeI64()
			}
			fn := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{kind}, Returns: []types.Type{ret}})
			fn.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(eqz), instr.MustNew(instr.RETURN))
			prog := program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(fn.MustBuild()))
			if eqz == instr.I64_EQZ {
				prog = program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 1), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(fn.MustBuild()))
			}
			require.NoError(t, program.Verify(prog))

			_, err := transform.NewSSAPass(pass.NewPipeline[*ssa.Function](), false).Run(pass.NewAnalysisManager(), prog)

			require.NoError(t, err)
			require.NoError(t, program.Verify(prog))
			code := instr.Format(prog.Constants[0].(*types.Function).Code)
			for _, w := range want {
				require.Contains(t, code, w)
			}
			require.NotContains(t, code, "eqz")
		}
	})

	t.Run("emits a zero compare of an i1 against an i32 zero, not a pooled false", func(t *testing.T) {
		f64 := types.TypeF64()
		fn := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{f64, f64}, Returns: []types.Type{types.TypeI1()}})
		fn.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.F64_LT), instr.MustNew(instr.I32_EQZ), instr.MustNew(instr.RETURN))
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(1)), instr.MustNew(instr.F64_CONST, math.Float64bits(2)),
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(fn.MustBuild()))
		require.NoError(t, program.Verify(prog))
		want, wantErr := executionResult(t, prog)

		_, err := transform.NewSSAPass(pass.NewPipeline[*ssa.Function](), false).Run(pass.NewAnalysisManager(), prog)

		require.NoError(t, err)
		require.NoError(t, program.Verify(prog))
		code := instr.Format(prog.Constants[0].(*types.Function).Code)
		require.Regexp(t, `f64\.lt\n\d+:\ti32\.const 0x00000000\n\d+:\ti32\.eq\n`, code)
		require.NotContains(t, code, "const.get")
		values, message := executionResult(t, prog)
		require.Equal(t, wantErr, message)
		require.Equal(t, want, values)
	})

	t.Run("keeps the value a checked operation leaves beneath its overflow branch on the stack", func(t *testing.T) {
		optimized := pass.NewPipeline[*ssa.Function]()
		optimized.Add(transform.O2()...)
		for _, tc := range []struct {
			name     string
			start    int64
			overflow []instr.Instruction
		}{
			{name: "returns the sum when no addition overflows", start: 0, overflow: []instr.Instruction{instr.MustNew(instr.RETURN)}},
			{name: "the overflow path returns the wrapped value", start: math.MaxInt64 - 10, overflow: []instr.Instruction{instr.MustNew(instr.RETURN)}},
			{name: "the overflow path drops the value", start: math.MaxInt64 - 10, overflow: []instr.Instruction{instr.MustNew(instr.DROP), instr.MustNew(instr.I64_CONST, math.MaxUint64), instr.MustNew(instr.RETURN)}},
		} {
			i64 := types.TypeI64()
			fn := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{i64}, Returns: []types.Type{i64}}).Locals(types.TypeI32())
			head, exit, overflow := fn.Label(), fn.Label(), fn.Label()
			fn.Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 1))
			fn.Bind(head).Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 100), instr.MustNew(instr.I32_LT_S), instr.MustNew(instr.I32_EQZ))
			fn.BrIf(exit)
			fn.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_TO_I64_S), instr.MustNew(instr.I64_ADD_OVF_S))
			fn.BrIf(overflow)
			fn.Append(instr.MustNew(instr.LOCAL_SET, 0),
				instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 1))
			fn.Br(head)
			fn.Bind(exit).Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.RETURN))
			fn.Bind(overflow).Append(tc.overflow...)
			sum := fn.MustBuild()
			prog := program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, uint64(tc.start)), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
				program.WithConstants(sum))
			require.NoError(t, program.Verify(prog), tc.name)
			want, wantErr := executionResult(t, prog, interp.WithThreshold(-1))

			got := duplicateConstants(prog)
			_, err := transform.NewSSAPass(optimized, false).Run(pass.NewAnalysisManager(), got)

			require.NoError(t, err, tc.name)
			require.NoError(t, program.Verify(got), tc.name)
			code := got.Constants[0].(*types.Function).Code
			require.Regexp(t, `i64\.add_ovf_s\n\d+:\tbr_if`, instr.Format(code), tc.name)
			require.NotContains(t, instr.Format(code), "const.get", tc.name)
			require.LessOrEqual(t, len(instr.Unmarshal(code)), len(instr.Unmarshal(sum.Code)), "%s\n%s", tc.name, instr.Format(code))
			for _, opts := range [][]interp.Option{{interp.WithThreshold(-1)}, nil} {
				values, message := executionResult(t, got, opts...)
				require.Equal(t, wantErr, message, tc.name)
				require.Equal(t, want, values, tc.name)
			}
		}
	})

	t.Run("homes the value a checked operation leaves beneath a branch to a shared overflow path", func(t *testing.T) {
		optimized := pass.NewPipeline[*ssa.Function]()
		optimized.Add(transform.O2()...)
		for _, start := range []int64{1, math.MaxInt64 - 10, math.MaxInt64 - 4, math.MaxInt64 - 9} {
			i64 := types.TypeI64()
			fn := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{i64, i64}, Returns: []types.Type{i64}})
			overflow := fn.Label()
			fn.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I64_ADD_OVF_S))
			fn.BrIf(overflow)
			fn.Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I64_ADD_OVF_S))
			fn.BrIf(overflow)
			fn.Append(instr.MustNew(instr.RETURN))
			fn.Bind(overflow).Append(instr.MustNew(instr.RETURN))
			prog := program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, uint64(start)), instr.MustNew(instr.I64_CONST, 5), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
				program.WithConstants(fn.MustBuild()))
			require.NoError(t, program.Verify(prog))
			want, wantErr := executionResult(t, prog, interp.WithThreshold(-1))

			got := duplicateConstants(prog)
			_, err := transform.NewSSAPass(optimized, false).Run(pass.NewAnalysisManager(), got)

			require.NoError(t, err)
			require.NoError(t, program.Verify(got))
			for _, opts := range [][]interp.Option{{interp.WithThreshold(-1)}, nil} {
				values, message := executionResult(t, got, opts...)
				require.Equal(t, wantErr, message, start)
				require.Equal(t, want, values, start)
			}
		}
	})

	t.Run("keeps the reference a map lookup leaves beneath its branch on the stack", func(t *testing.T) {
		optimized := pass.NewPipeline[*ssa.Function]()
		optimized.Add(transform.O2()...)
		typ := types.NewMapType(types.TypeI32(), types.TypeString())
		fn := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{typ, types.TypeI32()}, Returns: []types.Type{types.TypeString()}})
		found := fn.Label()
		fn.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.MAP_LOOKUP))
		fn.BrIf(found)
		fn.Append(instr.MustNew(instr.DROP), instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.RETURN))
		fn.Bind(found).Append(instr.MustNew(instr.RETURN))
		lookup := []instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_NEW, 0)}
		var code []instr.Instruction
		for _, key := range []uint64{1, 2} {
			code = append(code, lookup...)
			code = append(code, instr.MustNew(instr.I32_CONST, key), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL))
		}
		prog := program.New(code, program.WithTypes(typ), program.WithConstants(fn.MustBuild(), types.String("one"), types.String("none")))
		require.NoError(t, program.Verify(prog))
		want, wantErr := executionResult(t, prog, interp.WithThreshold(-1))

		got := duplicateConstants(prog)
		_, err := transform.NewSSAPass(optimized, false).Run(pass.NewAnalysisManager(), got)

		require.NoError(t, err)
		require.NoError(t, program.Verify(got))
		emitted := instr.Format(got.Constants[0].(*types.Function).Code)
		require.Regexp(t, `map\.lookup\n\d+:\tbr_if`, emitted)
		require.NotContains(t, emitted, "local.set", emitted)
		for _, opts := range [][]interp.Option{{interp.WithThreshold(-1)}, nil} {
			values, message := executionResult(t, got, opts...)
			require.Equal(t, wantErr, message)
			require.Equal(t, want, values)
		}
	})

	t.Run("does not invalidate program analyses while a temporary SSA pass runs", func(t *testing.T) {
		calls := 0
		manager := pass.NewAnalysisManager()
		size := &pass.Analysis[*program.Program, int]{Run: func(_ *pass.AnalysisManager, prog *program.Program) int {
			calls++
			return len(prog.Code)
		}}
		prog := program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1)})
		size.Get(manager, prog)

		inner := pass.NewPipeline[*ssa.Function]()
		inner.Add(run[*ssa.Function, pass.Preserved](func(*pass.AnalysisManager, *ssa.Function) (pass.Preserved, error) {
			return pass.None, nil
		}))
		outer := pass.NewPipeline[*program.Program]()
		outer.Add(transform.NewSSAPass(inner, false))
		_, err := outer.Run(manager, prog)
		require.NoError(t, err)

		size.Get(manager, prog)
		require.Equal(t, 1, calls)
	})

	{
		optimized := pass.NewPipeline[*ssa.Function]()
		optimized.Add(transform.O3()...)
		run := func(t *testing.T, prog *program.Program, opts ...interp.Option) types.Value {
			vm := interp.MustNew(prog, opts...)
			defer vm.Close()
			require.NoError(t, vm.Run(context.Background()))
			value, err := vm.Pop()
			require.NoError(t, err)
			return value
		}

		fib := types.NewFunctionBuilder(&types.FunctionType{
			Params:  []types.Type{types.TypeI32()},
			Returns: []types.Type{types.TypeI32()}})
		base := fib.Label()
		fib.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_LT_S))
		fib.BrIf(base)
		fib.Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_SUB),
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_SUB),
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
			instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN))
		fib.Bind(base).Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.RETURN))

		// n counts down inside the loop: its load must not be reused after the store.
		countdown := types.NewFunctionBuilder(&types.FunctionType{
			Params:  []types.Type{types.TypeI32()},
			Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32())
		header, done := countdown.Label(), countdown.Label()
		countdown.Bind(header).Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_LE_S))
		countdown.BrIf(done)
		countdown.Append(
			instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 1),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_SUB), instr.MustNew(instr.LOCAL_SET, 0))
		countdown.Br(header)
		countdown.Bind(done).Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.RETURN))

		call := func(arg int32, f *types.Function) *program.Program {
			return program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, uint64(arg)), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(f))
		}

		t.Run("rematerializes constants and unstored loads and falls through a branch: a recursive call keeps its constant callee and no value is homed", func(t *testing.T) {
			f := fib.MustBuild()
			prog := call(20, f)
			_, err := transform.NewSSAPass(optimized, false).Run(pass.NewAnalysisManager(), prog)
			require.NoError(t, err)
			require.NoError(t, program.Verify(prog))

			got := prog.Constants[0].(*types.Function)
			require.Empty(t, got.Locals)
			var ops []instr.Opcode
			instr.ForEach(got.Code, func(_ int, inst instr.Instruction) bool {
				ops = append(ops, inst.Opcode())
				return true
			})
			require.NotContains(t, ops, instr.LOCAL_TEE)
			require.NotContains(t, ops, instr.LOCAL_SET)
			calls := 0
			for i, op := range ops {
				if op == instr.CALL {
					calls++
					require.Equal(t, instr.CONST_GET, ops[i-1])
				}
				if op == instr.BR_IF {
					require.NotEqual(t, instr.BR, ops[i+1])
				}
			}
			require.Equal(t, 2, calls)
			require.Equal(t, types.I32(6765), run(t, prog, interp.WithThreshold(-1)))
			require.Equal(t, types.I32(6765), run(t, prog))
		})

		t.Run("rematerializes constants and unstored loads and falls through a branch: a load a loop store can reach stays homed", func(t *testing.T) {
			for name, pipeline := range map[string]*pass.Pipeline[*ssa.Function]{
				"identity":  pass.NewPipeline[*ssa.Function](),
				"optimized": optimized,
			} {
				prog := call(10, countdown.MustBuild())
				_, err := transform.NewSSAPass(pipeline, false).Run(pass.NewAnalysisManager(), prog)
				require.NoError(t, err, name)
				require.NoError(t, program.Verify(prog), name)
				require.Equal(t, types.I32(55), run(t, prog, interp.WithThreshold(-1)), name)
				require.Equal(t, types.I32(55), run(t, prog), name)
			}
		})
	}

	{
		optimized := pass.NewPipeline[*ssa.Function]()
		optimized.Add(transform.O3()...)
		params := &types.FunctionType{
			Params:  []types.Type{types.TypeI32(), types.TypeI32()},
			Returns: []types.Type{types.TypeI32()}}

		sameBlock := types.NewFunctionBuilder(params).Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.DUP), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)).MustBuild()

		crossBlock := types.NewFunctionBuilder(params)
		taken := crossBlock.Label()
		crossBlock.Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 1))
		crossBlock.BrIf(taken)
		crossBlock.Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN))
		crossBlock.Bind(taken).Append(instr.MustNew(instr.I32_CONST, 100), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN))

		for _, tc := range []struct {
			name string
			f    *types.Function
			flag uint64
			want types.Value
		}{
			{name: "the same block", f: sameBlock, flag: 0, want: types.I32(6)},
			{name: "a later block", f: crossBlock.MustBuild(), flag: 1, want: types.I32(103)},
			{name: "a fallthrough block", f: crossBlock.MustBuild(), flag: 0, want: types.I32(3)},
		} {
			t.Run("keeps a load homed when a store reaches it before a later use: "+tc.name, func(t *testing.T) {
				for name, pipeline := range map[string]*pass.Pipeline[*ssa.Function]{"identity": pass.NewPipeline[*ssa.Function](), "optimized": optimized} {
					prog := program.New([]instr.Instruction{
						instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.I32_CONST, tc.flag),
						instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(tc.f))
					_, err := transform.NewSSAPass(pipeline, false).Run(pass.NewAnalysisManager(), prog)
					require.NoError(t, err)
					require.NoError(t, program.Verify(prog))
					for _, opts := range [][]interp.Option{{interp.WithThreshold(-1)}, nil} {
						values, message := executionResult(t, prog, opts...)
						require.Empty(t, message, tc.name+" "+name)
						require.Equal(t, []types.Value{tc.want}, values, tc.name+" "+name)
					}
				}
			})
		}
	}

	t.Run("inverts a branch only through an exact comparison inverse", func(t *testing.T) {
		kinds := map[instr.Kind]struct {
			typ   types.Type
			konst instr.Opcode
			words []uint64
		}{
			instr.KindI32: {types.TypeI32(), instr.I32_CONST, []uint64{
				1 << 31, 0xFFFFFFFE, 0xFFFFFFFF, 0, 1, 2, math.MaxInt32}},
			instr.KindI64: {types.TypeI64(), instr.I64_CONST, []uint64{
				1 << 63, math.MaxUint64 - 1, math.MaxUint64, 0, 1, 2, math.MaxInt64}},
			instr.KindF32: {types.TypeF32(), instr.F32_CONST, []uint64{
				uint64(math.Float32bits(-1)), uint64(math.Float32bits(0)), uint64(math.Float32bits(1)), uint64(math.Float32bits(float32(math.NaN())))}},
			instr.KindF64: {types.TypeF64(), instr.F64_CONST, []uint64{
				math.Float64bits(-1), math.Float64bits(0), math.Float64bits(1), math.Float64bits(math.NaN())}},
		}
		inverses := map[instr.Opcode]instr.Opcode{}
		for _, pair := range [][2]instr.Opcode{
			{instr.I32_EQ, instr.I32_NE}, {instr.I32_LT_S, instr.I32_GE_S}, {instr.I32_GT_S, instr.I32_LE_S},
			{instr.I32_LT_U, instr.I32_GE_U}, {instr.I32_GT_U, instr.I32_LE_U},
			{instr.I64_EQ, instr.I64_NE}, {instr.I64_LT_S, instr.I64_GE_S}, {instr.I64_GT_S, instr.I64_LE_S},
			{instr.I64_LT_U, instr.I64_GE_U}, {instr.I64_GT_U, instr.I64_LE_U},
			{instr.F32_EQ, instr.F32_NE}, {instr.F64_EQ, instr.F64_NE}} {
			inverses[pair[0]], inverses[pair[1]] = pair[1], pair[0]
		}
		// Ordered float comparisons are false for NaN, so their complement is no inverse.
		ops := []instr.Opcode{instr.F32_LT, instr.F32_GE, instr.F64_LT, instr.F64_LE, instr.F64_GT, instr.F64_GE}
		for op := range inverses {
			ops = append(ops, op)
		}
		for _, op := range ops {
			kind := kinds[instr.TypeOf(op).Pop[0]]
			fn := types.NewFunctionBuilder(&types.FunctionType{
				Params:  []types.Type{kind.typ, kind.typ},
				Returns: []types.Type{types.TypeI32()}})
			taken := fn.Label()
			fn.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(op))
			fn.BrIf(taken)
			fn.Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.RETURN))
			fn.Bind(taken).Append(instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.RETURN))
			f := fn.MustBuild()

			rewritten := duplicateConstants(program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.DROP)}, program.WithConstants(f)))
			_, err := transform.NewSSAPass(pass.NewPipeline[*ssa.Function](), false).Run(pass.NewAnalysisManager(), rewritten)
			require.NoError(t, err)
			var got []instr.Opcode
			instr.ForEach(rewritten.Constants[0].(*types.Function).Code, func(_ int, inst instr.Instruction) bool {
				got = append(got, inst.Opcode())
				return true
			})
			if inverse, ok := inverses[op]; ok {
				require.Contains(t, got, inverse, instr.TypeOf(op).Mnemonic)
				require.NotContains(t, got, op, instr.TypeOf(op).Mnemonic)
			} else {
				require.Contains(t, got, op, instr.TypeOf(op).Mnemonic)
			}

			for _, a := range kind.words {
				for _, b := range kind.words {
					call := program.New([]instr.Instruction{
						instr.MustNew(kind.konst, a), instr.MustNew(kind.konst, b),
						instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(f))
					want, wantErr := executionResult(t, call, interp.WithThreshold(-1))
					call.Constants[0] = rewritten.Constants[0]
					values, message := executionResult(t, call, interp.WithThreshold(-1))
					require.Equal(t, wantErr, message)
					require.Equal(t, want, values, "%s %#x %#x", instr.TypeOf(op).Mnemonic, a, b)
				}
			}
		}
	})

	t.Run("lays a forward join out the same whichever block numbers precede it", func(t *testing.T) {
		build := func(joinFirst bool) *types.Function {
			fn := types.NewFunctionBuilder(&types.FunctionType{
				Params:  []types.Type{types.TypeI32(), types.TypeI32()},
				Returns: []types.Type{types.TypeI32()}})
			left, right, join, taken := fn.Label(), fn.Label(), fn.Label(), fn.Label()
			fn.Append(instr.MustNew(instr.LOCAL_GET, 0)).BrIf(right).Br(left)
			emitJoin := func() {
				fn.Bind(join).Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_LT_S)).BrIf(taken)
				fn.Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.RETURN))
				fn.Bind(taken).Append(instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.RETURN))
			}
			if joinFirst {
				emitJoin()
			}
			fn.Bind(left).Br(join)
			fn.Bind(right).Br(join)
			if !joinFirst {
				emitJoin()
			}
			return fn.MustBuild()
		}
		opcodes := func(f *types.Function) []instr.Opcode {
			rewritten := duplicateConstants(program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.DROP)}, program.WithConstants(f)))
			_, err := transform.NewSSAPass(pass.NewPipeline[*ssa.Function](), false).Run(pass.NewAnalysisManager(), rewritten)
			require.NoError(t, err)
			var got []instr.Opcode
			instr.ForEach(rewritten.Constants[0].(*types.Function).Code, func(_ int, inst instr.Instruction) bool {
				got = append(got, inst.Opcode())
				return true
			})
			return got
		}

		require.Equal(t, opcodes(build(false)), opcodes(build(true)))
	})

	t.Run("leaves the comparison of an earlier block alone", func(t *testing.T) {
		// The branch tests a value two paths join with: only one of them is a comparison.
		fn := types.NewFunctionBuilder(&types.FunctionType{
			Params:  []types.Type{types.TypeI32(), types.TypeI32(), types.TypeI32()},
			Returns: []types.Type{types.TypeI32()}})
		join, compare, taken := fn.Label(), fn.Label(), fn.Label()
		fn.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_EQ), instr.MustNew(instr.LOCAL_GET, 2))
		fn.BrIf(compare)
		fn.Bind(join)
		fn.BrIf(taken)
		fn.Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.RETURN))
		fn.Bind(compare).Append(instr.MustNew(instr.DROP), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_LT_S))
		fn.Br(join)
		fn.Bind(taken).Append(instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.RETURN))
		f := fn.MustBuild()

		for _, args := range [][3]uint64{{1, 2, 0}, {2, 1, 0}, {1, 2, 1}, {2, 1, 1}, {1, 2, 0}, {1, 1, 0}} {
			input := func(f *types.Function) *program.Program {
				return program.New([]instr.Instruction{
					instr.MustNew(instr.I32_CONST, args[0]), instr.MustNew(instr.I32_CONST, args[1]), instr.MustNew(instr.I32_CONST, args[2]),
					instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(f))
			}
			prog := input(f)
			require.NoError(t, program.Verify(prog))
			want, wantErr := executionResult(t, prog, interp.WithThreshold(-1))

			got := duplicateConstants(prog)
			_, err := transform.NewSSAPass(pass.NewPipeline[*ssa.Function](), false).Run(pass.NewAnalysisManager(), got)
			require.NoError(t, err)
			require.NoError(t, program.Verify(got))
			values, message := executionResult(t, got, interp.WithThreshold(-1))
			require.Equal(t, wantErr, message)
			require.Equal(t, want, values, args)
		}
	})

	{
		optimized := pass.NewPipeline[*ssa.Function]()
		optimized.Add(transform.O3()...)
		run := func(t *testing.T, prog *program.Program) []types.Value {
			threaded, message := executionResult(t, prog, interp.WithThreshold(-1), interp.WithFuel(1<<24))
			require.Empty(t, message)
			native, message := executionResult(t, prog, interp.WithFuel(1<<24))
			require.Empty(t, message)
			require.Equal(t, threaded, native)
			return threaded
		}

		fnv := types.NewFunctionBuilder(&types.FunctionType{
			Params:  []types.Type{types.TypeI32()},
			Returns: []types.Type{types.TypeI64()}}).Locals(types.TypeI64(), types.TypeI32())
		header, done := fnv.Label(), fnv.Label()
		fnv.Append(instr.MustNew(instr.I64_CONST, 0xCBF29CE484222325), instr.MustNew(instr.LOCAL_SET, 1),
			instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 2))
		fnv.Bind(header).Append(instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_GE_S))
		fnv.BrIf(done)
		fnv.Append(
			instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_CONST, 255),
			instr.MustNew(instr.I32_AND), instr.MustNew(instr.I32_TO_I64_S), instr.MustNew(instr.I64_XOR),
			instr.MustNew(instr.I64_CONST, 0x00000100000001B3), instr.MustNew(instr.I64_MUL), instr.MustNew(instr.LOCAL_SET, 1),
			instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 2))
		fnv.Br(header)
		fnv.Bind(done).Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.RETURN))

		// Three i32 values travel around the loop at once: any two sharing a local would corrupt the sequence.
		fib := types.NewFunctionBuilder(&types.FunctionType{
			Params:  []types.Type{types.TypeI32()},
			Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32(), types.TypeI32(), types.TypeI32())
		loop, end := fib.Label(), fib.Label()
		fib.Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.LOCAL_SET, 2),
			instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 3))
		fib.Bind(loop).Append(instr.MustNew(instr.LOCAL_GET, 3), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_GE_S))
		fib.BrIf(end)
		fib.Append(
			instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_ADD),
			instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.LOCAL_SET, 1), instr.MustNew(instr.LOCAL_SET, 2),
			instr.MustNew(instr.LOCAL_GET, 3), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 3))
		fib.Br(loop)
		fib.Bind(end).Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.RETURN))

		// The emitter declines a loop a branch closes; the case pins that it still runs the same.
		sum := types.NewFunctionBuilder(&types.FunctionType{
			Params:  []types.Type{types.TypeI32()},
			Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32(), types.TypeI32())
		again := sum.Label()
		sum.Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 1), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 2))
		sum.Bind(again).Append(
			instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 1),
			instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 2),
			instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_LT_S))
		sum.BrIf(again)
		sum.Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.RETURN))

		// Values that trade places each iteration: the back edge moves them in parallel.
		trade := func(count int, order ...int) *types.Function {
			fn := types.NewFunctionBuilder(&types.FunctionType{
				Params:  []types.Type{types.TypeI32()},
				Returns: []types.Type{types.TypeI32()}})
			slots := make([]types.Type, count+2)
			for i := range slots {
				slots[i] = types.TypeI32()
			}
			fn.Locals(slots...)
			counter := uint64(count + 2)
			head, exit := fn.Label(), fn.Label()
			for i := range count {
				fn.Append(instr.MustNew(instr.I32_CONST, uint64(i+1)), instr.MustNew(instr.LOCAL_SET, uint64(i+1)))
			}
			fn.Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, uint64(count+1)), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, counter))
			fn.Bind(head).Append(instr.MustNew(instr.LOCAL_GET, counter), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_GE_S))
			fn.BrIf(exit)
			// order lists the slots to copy as scratch <- first, then each into the one before it, last <- scratch.
			scratch := uint64(count + 1)
			fn.Append(instr.MustNew(instr.LOCAL_GET, uint64(order[0])), instr.MustNew(instr.LOCAL_SET, scratch))
			for i := 1; i < len(order); i++ {
				fn.Append(instr.MustNew(instr.LOCAL_GET, uint64(order[i])), instr.MustNew(instr.LOCAL_SET, uint64(order[i-1])))
			}
			fn.Append(instr.MustNew(instr.LOCAL_GET, scratch), instr.MustNew(instr.LOCAL_SET, uint64(order[len(order)-1])),
				instr.MustNew(instr.LOCAL_GET, counter), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, counter))
			fn.Br(head)
			fn.Bind(exit).Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 100), instr.MustNew(instr.I32_MUL),
				instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_MUL), instr.MustNew(instr.I32_ADD),
				instr.MustNew(instr.LOCAL_GET, uint64(count)), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN))
			return fn.MustBuild()
		}

		for _, tc := range []struct {
			name   string
			f      *types.Function
			arg    uint64
			extras int
			kept   bool
		}{
			{name: "a loop closed by a branch", f: sum.MustBuild(), arg: 10, kept: true},
			{name: "a swap", f: trade(2, 1, 2), arg: 5, extras: 1},
			{name: "a rotation", f: trade(3, 1, 2, 3), arg: 5, extras: 1},
			{name: "an fnv hash", f: fnv.MustBuild(), arg: 1024, kept: true},
			{name: "a fibonacci recurrence", f: fib.MustBuild(), arg: 10},
		} {
			t.Run("homes loop-carried values in the locals the loop already had: "+tc.name, func(t *testing.T) {
				prog := program.New([]instr.Instruction{
					instr.MustNew(instr.I32_CONST, tc.arg), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(tc.f))
				require.NoError(t, program.Verify(prog))
				want := run(t, prog)

				got := duplicateConstants(prog)
				_, err := transform.NewSSAPass(optimized, false).Run(pass.NewAnalysisManager(), got)
				require.NoError(t, err)
				require.NoError(t, program.Verify(got))
				require.Equal(t, want, run(t, got))

				f := got.Constants[0].(*types.Function)
				if tc.kept {
					require.Equal(t, tc.f.Code, f.Code)
				} else {
					require.NotEqual(t, tc.f.Code, f.Code)
				}
				require.LessOrEqual(t, len(f.Locals), len(tc.f.Locals)+tc.extras)
				insts := instr.Unmarshal(f.Code)
				at := make([]int, len(insts)+1)
				for i, inst := range insts {
					at[i+1] = at[i] + inst.Width()
					if i > 0 {
						require.False(t, insts[i-1].Opcode() == instr.LOCAL_GET && inst.Opcode() == instr.DROP)
					}
					if inst.Opcode() == instr.BR && int(int16(inst.Operand(0))) < 0 {
						require.Equal(t, instr.LOCAL_SET, insts[i-1].Opcode())
					}
				}
			})
		}
	}

	t.Run("round-trips a large function with many loops and locals in bounded time", func(t *testing.T) {
		// Performance guard: coalescing once rebuilt block liveness on every retry,
		// 332ms for this function. Coverage instrumentation slows it past any bound.
		const locals, inner = 100, 12
		optimized := pass.NewPipeline[*ssa.Function]()
		optimized.Add(transform.O3()...)
		fn := types.NewFunctionBuilder(&types.FunctionType{
			Params:  []types.Type{types.TypeI32()},
			Returns: []types.Type{types.TypeI32()}})
		slots := make([]types.Type, locals)
		for i := range slots {
			slots[i] = types.TypeI32()
		}
		fn.Locals(slots...)
		outer, outerDone := fn.Label(), fn.Label()
		fn.Bind(outer).Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_GE_S))
		fn.BrIf(outerDone)
		for k := range inner {
			loop, done := fn.Label(), fn.Label()
			counter := uint64(2 + k)
			fn.Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, counter))
			fn.Bind(loop).Append(instr.MustNew(instr.LOCAL_GET, counter), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.I32_GE_S))
			fn.BrIf(done)
			for j := range 8 {
				acc := uint64(2 + inner + (k*8+j)%(locals-inner-2))
				fn.Append(instr.MustNew(instr.LOCAL_GET, acc), instr.MustNew(instr.LOCAL_GET, counter), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, acc))
			}
			fn.Append(instr.MustNew(instr.LOCAL_GET, counter), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, counter))
			fn.Br(loop)
			fn.Bind(done)
		}
		fn.Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 1))
		fn.Br(outer)
		fn.Bind(outerDone).Append(instr.MustNew(instr.LOCAL_GET, uint64(2+inner)), instr.MustNew(instr.RETURN))

		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(fn.MustBuild()))
		require.NoError(t, program.Verify(prog))
		want, wantErr := executionResult(t, prog, interp.WithThreshold(-1))

		got := duplicateConstants(prog)
		start := time.Now()
		_, err := transform.NewSSAPass(optimized, false).Run(pass.NewAnalysisManager(), got)
		elapsed := time.Since(start)
		require.NoError(t, err)
		require.NoError(t, program.Verify(got))
		if testing.CoverMode() == "" {
			require.Less(t, elapsed, 200*time.Millisecond)
		}

		values, message := executionResult(t, got, interp.WithThreshold(-1))
		require.Equal(t, wantErr, message)
		require.Equal(t, want, values)
	})

	{
		optimized := pass.NewPipeline[*ssa.Function]()
		optimized.Add(transform.O3()...)
		arrayType := types.NewArrayType(types.TypeI32())
		run := func(t *testing.T, prog *program.Program) []types.Value {
			threaded, message := executionResult(t, prog, interp.WithThreshold(-1), interp.WithFuel(1<<24))
			require.Empty(t, message)
			native, message := executionResult(t, prog, interp.WithFuel(1<<24))
			require.Empty(t, message)
			require.Equal(t, threaded, native)
			return threaded
		}
		optimize := func(t *testing.T, prog *program.Program) *types.Function {
			require.NoError(t, program.Verify(prog))
			want := run(t, prog)
			got := duplicateConstants(prog)
			_, err := transform.NewSSAPass(optimized, false).Run(pass.NewAnalysisManager(), got)
			require.NoError(t, err)
			require.NoError(t, program.Verify(got))
			require.Equal(t, want, run(t, got))
			return got.Constants[0].(*types.Function)
		}

		t.Run("types a homed reference by what its definitions guarantee: a slice kept across blocks stays in an array local", func(t *testing.T) {
			// A loop reads and writes a slice of the argument, which it keeps in a local.
			fn := types.NewFunctionBuilder(&types.FunctionType{
				Params:  []types.Type{arrayType},
				Returns: []types.Type{types.TypeI32()}}).Locals(arrayType, types.TypeI32(), types.TypeI32())
			head, done := fn.Label(), fn.Label()
			fn.Append(
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, 4), instr.MustNew(instr.ARRAY_SLICE),
				instr.MustNew(instr.LOCAL_SET, 1), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 2),
				instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET), instr.MustNew(instr.LOCAL_SET, 3))
			fn.Bind(head).Append(instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_CONST, 4), instr.MustNew(instr.I32_GE_S))
			fn.BrIf(done)
			fn.Append(
				instr.MustNew(instr.LOCAL_GET, 3), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.ARRAY_GET),
				instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 3),
				instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.ARRAY_SET),
				instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 2))
			fn.Br(head)
			fn.Bind(done).Append(instr.MustNew(instr.LOCAL_GET, 3), instr.MustNew(instr.RETURN))

			f := fn.MustBuild()
			got := optimize(t, program.New([]instr.Instruction{
				instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
				program.WithConstants(f, types.TypedArray[int32]{1, 2, 3, 4}), program.WithTypes(arrayType)))
			require.NotEqual(t, f.Code, got.Code)
			for _, local := range got.Locals {
				require.False(t, local.Equals(types.TypeAny()), local.String())
			}
			// A tee would leave the slice's own, untyped value on the stack where a reload has the local's type.
			instr.ForEach(got.Code, func(_ int, inst instr.Instruction) bool {
				require.NotEqual(t, instr.LOCAL_TEE, inst.Opcode())
				return true
			})
		})

		t.Run("types a homed reference by what its definitions guarantee: a reference stored to slots of different types is typed any", func(t *testing.T) {
			// The slice goes to an []i32 slot and an any slot, then stays on the stack around a loop.
			fn := types.NewFunctionBuilder(&types.FunctionType{
				Params:  []types.Type{arrayType, types.TypeI32()},
				Returns: []types.Type{types.TypeI32()}}).Locals(arrayType, types.TypeAny(), types.TypeI32())
			head, done := fn.Label(), fn.Label()
			fn.Append(
				instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.CALL),
				instr.MustNew(instr.DUP), instr.MustNew(instr.LOCAL_SET, 2), instr.MustNew(instr.DUP), instr.MustNew(instr.LOCAL_SET, 3),
				instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 4))
			fn.Bind(head).Append(instr.MustNew(instr.LOCAL_GET, 4), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_GE_S))
			fn.BrIf(done)
			fn.Append(
				instr.MustNew(instr.DUP), instr.MustNew(instr.ARRAY_LEN), instr.MustNew(instr.DROP),
				instr.MustNew(instr.LOCAL_GET, 4), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 4))
			fn.Br(head)
			fn.Bind(done).Append(instr.MustNew(instr.ARRAY_LEN), instr.MustNew(instr.RETURN))

			f := fn.MustBuild()
			// The reference comes from a call, whose result type emit does not know.
			helper := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{arrayType}}).Append(
				instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.RETURN)).MustBuild()
			prog := program.New([]instr.Instruction{
				instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
				program.WithConstants(f, types.TypedArray[int32]{1, 2, 3}, helper), program.WithTypes(arrayType))
			require.NoError(t, program.Verify(prog))
			want := run(t, prog)

			got := duplicateConstants(prog)
			_, err := transform.NewSSAPass(pass.NewPipeline[*ssa.Function](), false).Run(pass.NewAnalysisManager(), got)
			require.NoError(t, err)
			require.NoError(t, program.Verify(got))
			require.Equal(t, want, run(t, got))

			added := got.Constants[0].(*types.Function).Locals[len(f.Locals):]
			require.True(t, slices.ContainsFunc(added, func(local types.Type) bool { return local.Equals(types.TypeAny()) }))
			for _, local := range added {
				require.False(t, local.Equals(arrayType), local.String())
			}
		})

		t.Run("types a homed reference by what its definitions guarantee: a load keeps the type of what it reads whatever slot its value is stored to", func(t *testing.T) {
			first := types.NewStructType(types.NewStructField(types.TypeI32()))
			second := types.NewStructType(types.NewStructField(types.TypeF64()))
			// The capture is read twice and stored only on one branch, to a slot of another struct type.
			fn := types.NewFunctionBuilder(&types.FunctionType{
				Params:  []types.Type{types.TypeI32()},
				Returns: []types.Type{types.TypeI32()}}).Captures(first).Locals(second)
			narrow := fn.Label()
			fn.Append(instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.DROP), instr.MustNew(instr.LOCAL_GET, 0))
			fn.BrIf(narrow)
			fn.Append(instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.STRUCT_GET), instr.MustNew(instr.RETURN))
			fn.Bind(narrow).Append(instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.LOCAL_SET, 1), instr.MustNew(instr.I32_CONST, 9), instr.MustNew(instr.RETURN))
			f := fn.MustBuild()

			for flag, want := range map[uint64]types.Value{0: types.I32(41), 1: types.I32(9)} {
				prog := program.New([]instr.Instruction{
					instr.MustNew(instr.I32_CONST, flag), instr.MustNew(instr.I32_CONST, 41), instr.MustNew(instr.STRUCT_NEW, 0),
					instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CLOSURE_NEW), instr.MustNew(instr.CALL)},
					program.WithConstants(f), program.WithTypes(first, second))
				require.Equal(t, []types.Value{want}, run(t, prog))
				got := optimize(t, prog)
				for _, local := range got.Locals[len(f.Locals):] {
					require.False(t, local.Equals(second), local.String())
				}
			}
		})

		t.Run("types a homed reference by what its definitions guarantee: a store on one branch does not type a value the other branch uses", func(t *testing.T) {
			// A slice lives in an any slot; only one branch stores it to an []i32 slot.
			fn := types.NewFunctionBuilder(&types.FunctionType{
				Params:  []types.Type{arrayType, types.TypeI32()},
				Returns: []types.Type{types.TypeI32()}}).Locals(arrayType, types.TypeAny())
			narrow := fn.Label()
			fn.Append(
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_SLICE),
				instr.MustNew(instr.LOCAL_SET, 3), instr.MustNew(instr.LOCAL_GET, 1))
			fn.BrIf(narrow)
			fn.Append(instr.MustNew(instr.LOCAL_GET, 3), instr.MustNew(instr.ARRAY_LEN), instr.MustNew(instr.LOCAL_GET, 3), instr.MustNew(instr.ARRAY_LEN), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN))
			fn.Bind(narrow).Append(instr.MustNew(instr.LOCAL_GET, 3), instr.MustNew(instr.LOCAL_SET, 2), instr.MustNew(instr.I32_CONST, 9), instr.MustNew(instr.RETURN))
			f := fn.MustBuild()

			for _, flag := range []uint64{0, 1} {
				got := optimize(t, program.New([]instr.Instruction{
					instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.I32_CONST, flag), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
					program.WithConstants(f, types.TypedArray[int32]{1, 2, 3}), program.WithTypes(arrayType)))
				for _, local := range got.Locals[len(f.Locals):] {
					require.False(t, local.Equals(arrayType), local.String())
				}
			}
		})

		t.Run("types a homed reference by what its definitions guarantee: a global read once and stored to another global on both paths verifies", func(t *testing.T) {
			wide := types.NewArrayType(types.TypeI64())
			fn := types.NewFunctionBuilder(&types.FunctionType{
				Params:  []types.Type{types.TypeI32()},
				Returns: []types.Type{types.TypeI32()}})
			other, next := fn.Label(), fn.Label()
			fn.Append(instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.DROP), instr.MustNew(instr.LOCAL_GET, 0))
			fn.BrIf(other)
			fn.Append(instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.GLOBAL_SET, 1))
			fn.Br(next)
			fn.Bind(other).Append(instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.GLOBAL_SET, 1))
			fn.Bind(next).Append(instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN))
			f := fn.MustBuild()

			for _, flag := range []uint64{0, 1} {
				optimize(t, program.New([]instr.Instruction{
					instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.GLOBAL_SET, 0),
					instr.MustNew(instr.I32_CONST, flag), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
					program.WithConstants(f, types.TypedArray[int64]{5, 6}), program.WithGlobals(wide, wide), program.WithTypes(wide)))
			}
		})

		t.Run("types a homed reference by what its definitions guarantee: a join of different reference types stays any", func(t *testing.T) {
			// A flag picks one of two references, and the join counts it twice, with the types in both orders.
			for _, order := range [][2]uint64{{1, 2}, {2, 1}} {
				fn := types.NewFunctionBuilder(&types.FunctionType{
					Params:  []types.Type{types.TypeI32(), arrayType, types.TypeAny()},
					Returns: []types.Type{types.TypeI32()}})
				other, join := fn.Label(), fn.Label()
				fn.Append(instr.MustNew(instr.LOCAL_GET, 0))
				fn.BrIf(other)
				fn.Append(instr.MustNew(instr.LOCAL_GET, order[0]))
				fn.Br(join)
				fn.Bind(other).Append(instr.MustNew(instr.LOCAL_GET, order[1]))
				fn.Bind(join).Append(instr.MustNew(instr.DUP), instr.MustNew(instr.ARRAY_LEN), instr.MustNew(instr.SWAP), instr.MustNew(instr.ARRAY_LEN),
					instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN))

				f := fn.MustBuild()
				for _, flag := range []uint64{0, 1} {
					got := optimize(t, program.New([]instr.Instruction{
						instr.MustNew(instr.I32_CONST, flag), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CONST_GET, 1),
						instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
						program.WithConstants(f, types.TypedArray[int32]{1, 2, 3}), program.WithTypes(arrayType)))
					require.NotEmpty(t, got.Locals)
					for _, local := range got.Locals {
						require.True(t, local.Equals(types.TypeAny()), local.String())
					}
				}
			}
		})
	}

	{
		optimized := pass.NewPipeline[*ssa.Function]()
		optimized.Add(transform.O3()...)
		arrayType := types.NewArrayType(types.TypeI32())
		// outcome runs prog and returns what it leaves with the live reference total.
		outcome := func(t *testing.T, prog *program.Program, opts ...interp.Option) ([]types.Value, int) {
			vm := interp.MustNew(prog, opts...)
			defer vm.Close()
			require.NoError(t, vm.Run(context.Background()))
			refs := 0
			for addr := 0; addr < vm.HeapLen(); addr++ {
				if n, err := vm.RefCount(addr); err == nil {
					refs += n
				}
			}
			var values []types.Value
			for vm.Len() > 0 {
				value, err := vm.Pop()
				require.NoError(t, err)
				values = append(values, value)
			}
			return values, refs
		}
		// check optimizes prog and requires what it does, references included, to match.
		check := func(t *testing.T, prog *program.Program) *types.Function {
			require.NoError(t, program.Verify(prog))
			got := duplicateConstants(prog)
			_, err := transform.NewSSAPass(optimized, false).Run(pass.NewAnalysisManager(), got)
			require.NoError(t, err)
			require.NoError(t, program.Verify(got))
			for _, opts := range [][]interp.Option{{interp.WithThreshold(-1)}, nil} {
				want, wantRefs := outcome(t, prog, opts...)
				values, refs := outcome(t, got, opts...)
				require.Equal(t, want, values)
				require.Equal(t, wantRefs, refs)
			}
			return got.Constants[0].(*types.Function)
		}
		opcodes := func(f *types.Function) []instr.Opcode {
			var ops []instr.Opcode
			instr.ForEach(f.Code, func(_ int, inst instr.Instruction) bool {
				ops = append(ops, inst.Opcode())
				return true
			})
			return ops
		}

		t.Run("duplicates a value its uses consume in turn instead of homing it: a counter bumps a capture and returns the new count", func(t *testing.T) {
			counter := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Captures(types.TypeI32()).Locals(types.TypeI32()).Append(
				instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 0),
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.UPVAL_SET, 0), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.RETURN)).MustBuild()
			prog := program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CLOSURE_NEW), instr.MustNew(instr.LOCAL_SET, 0),
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CALL), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CALL)},
				program.WithConstants(counter), program.WithLocals(types.TypeAny()))

			f := check(t, prog)
			require.NotEqual(t, counter.Code, f.Code)
			require.Len(t, f.Locals, len(counter.Locals))
			require.Contains(t, opcodes(f), instr.DUP)
			require.NotContains(t, opcodes(f), instr.LOCAL_TEE)
		})

		t.Run("duplicates a value its uses consume in turn instead of homing it: a slice is stored to a global and returned", func(t *testing.T) {
			fn := types.NewFunctionBuilder(&types.FunctionType{
				Params:  []types.Type{arrayType},
				Returns: []types.Type{arrayType}}).Locals(arrayType).Append(
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_SLICE),
				instr.MustNew(instr.LOCAL_SET, 1), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.GLOBAL_SET, 0),
				instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.RETURN)).MustBuild()
			prog := program.New([]instr.Instruction{
				instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
				program.WithConstants(fn, types.TypedArray[int32]{1, 2, 3}), program.WithGlobals(arrayType), program.WithTypes(arrayType))

			f := check(t, prog)
			require.Len(t, f.Locals, len(fn.Locals))
		})

		t.Run("duplicates a value its uses consume in turn instead of homing it: a value stored through a wider operation is homed", func(t *testing.T) {
			// The stored value is the operation's last of three operands: a dup would bury the others.
			fn := types.NewFunctionBuilder(&types.FunctionType{
				Params:  []types.Type{arrayType, types.TypeI32(), types.TypeI32()},
				Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32()).Append(
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.ARRAY_SLICE),
				instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD),
				instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_TEE, 3),
				instr.MustNew(instr.ARRAY_SET), instr.MustNew(instr.LOCAL_GET, 3), instr.MustNew(instr.RETURN)).MustBuild()
			prog := program.New([]instr.Instruction{
				instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, 5),
				instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
				program.WithConstants(fn, types.TypedArray[int32]{1, 2, 3, 4}), program.WithTypes(arrayType))

			f := check(t, prog)
			require.NotContains(t, opcodes(f), instr.DUP)
		})

		t.Run("duplicates a value its uses consume in turn instead of homing it: a value stored twice in a row is duplicated once", func(t *testing.T) {
			fn := types.NewFunctionBuilder(&types.FunctionType{
				Params:  []types.Type{types.TypeI32(), types.TypeI32()},
				Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32()).Append(
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 2),
				instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.GLOBAL_SET, 0), instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.GLOBAL_SET, 1),
				instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.RETURN)).MustBuild()
			f := check(t, program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_CONST, 3),
				instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
				program.WithConstants(fn), program.WithGlobals(types.TypeI32(), types.TypeI32())))
			require.Equal(t, []instr.Opcode{
				instr.LOCAL_GET, instr.LOCAL_GET, instr.I32_ADD, instr.DUP, instr.GLOBAL_SET, instr.GLOBAL_SET, instr.I32_CONST, instr.RETURN}, opcodes(f))
		})

		t.Run("duplicates a value its uses consume in turn instead of homing it: a closure called three times is not duplicated into its calls", func(t *testing.T) {
			// A call can trap, and a trap exposes the stack the caller left.
			bump := types.NewFunctionBuilder(&types.FunctionType{}).Captures(types.TypeI32()).Append(
				instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.UPVAL_SET, 0),
				instr.MustNew(instr.RETURN)).MustBuild()
			outer := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeAny()).Append(
				instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CLOSURE_NEW),
				instr.MustNew(instr.DUP), instr.MustNew(instr.DUP), instr.MustNew(instr.CALL), instr.MustNew(instr.CALL), instr.MustNew(instr.CALL),
				instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.RETURN)).MustBuild()
			f := check(t, program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(outer, bump)))
			require.NotContains(t, opcodes(f), instr.DUP)
		})

		t.Run("duplicates a value its uses consume in turn instead of homing it: a value used again after another operand is pushed", func(t *testing.T) {
			fn := types.NewFunctionBuilder(&types.FunctionType{
				Params:  []types.Type{types.TypeI32(), types.TypeI32()},
				Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32()).Append(
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 2),
				instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.GLOBAL_SET, 0),
				instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_SUB), instr.MustNew(instr.RETURN)).MustBuild()
			f := check(t, program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_CONST, 3),
				instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
				program.WithConstants(fn), program.WithGlobals(types.TypeI32())))
			require.Equal(t, []instr.Opcode{
				instr.LOCAL_GET, instr.LOCAL_GET, instr.I32_ADD, instr.LOCAL_TEE, instr.GLOBAL_SET, instr.I32_CONST, instr.LOCAL_GET, instr.I32_SUB, instr.RETURN}, opcodes(f))
		})

		// offsetSum returns (sum + arr[idx]) * sum, computed through a temporary: the add
		// needs sum beneath the load's result, so sum is loaded first rather than homing
		// the result. array.get can trap; sum is a real local.get that holds its own reference.
		offsetSum := func() *types.Function {
			return types.NewFunctionBuilder(&types.FunctionType{
				Params:  []types.Type{types.TypeI32(), arrayType, types.TypeI32()},
				Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32()).Append(
				instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.ARRAY_GET), instr.MustNew(instr.LOCAL_SET, 3),
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 3), instr.MustNew(instr.I32_ADD),
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_MUL), instr.MustNew(instr.RETURN)).MustBuild()
		}

		t.Run("duplicates a value its uses consume in turn instead of homing it: an operand is loaded ahead of the producer whose result needs it", func(t *testing.T) {
			fn := offsetSum()
			call := func(idx uint64) *program.Program {
				return program.New([]instr.Instruction{
					instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.I32_CONST, idx),
					instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
					program.WithConstants(fn, types.TypedArray[int32]{1, 2, 3}), program.WithTypes(arrayType))
			}

			f := check(t, call(1))
			require.Equal(t, []instr.Opcode{
				instr.LOCAL_GET, instr.LOCAL_GET, instr.LOCAL_GET, instr.ARRAY_GET, instr.I32_ADD, instr.LOCAL_GET, instr.I32_MUL, instr.RETURN}, opcodes(f))
			require.Len(t, f.Locals, len(fn.Locals))
		})

		t.Run("duplicates a value its uses consume in turn instead of homing it: a trap in a producer with an operand loaded ahead of it is caught and released", func(t *testing.T) {
			// The module has a handler, so only fn is rewritten.
			b := program.NewBuilder()
			start, end, catch, done := b.Label(), b.Label(), b.Label(), b.Label()
			b.Type(arrayType)
			b.Bind(start).Emit(instr.I32_CONST, 10).ConstGet(types.TypedArray[int32]{1, 2, 3}).Emit(instr.I32_CONST, 9).ConstGet(offsetSum()).Emit(instr.CALL)
			b.Bind(end).Br(done)
			b.Bind(catch).Emit(instr.DROP).Emit(instr.I32_CONST, 7)
			b.Bind(done)
			b.Try(start, end, catch, 0)
			prog := b.MustBuild()
			require.NoError(t, program.Verify(prog))

			got := duplicateConstants(prog)
			_, err := transform.NewSSAPass(optimized, false).Run(pass.NewAnalysisManager(), got)
			require.NoError(t, err)
			require.NoError(t, program.Verify(got))
			for _, c := range got.Constants {
				if f, ok := c.(*types.Function); ok {
					require.Equal(t, []instr.Opcode{
						instr.LOCAL_GET, instr.LOCAL_GET, instr.LOCAL_GET, instr.ARRAY_GET, instr.I32_ADD, instr.LOCAL_GET, instr.I32_MUL, instr.RETURN}, opcodes(f))
				}
			}
			for _, opts := range [][]interp.Option{{interp.WithThreshold(-1)}, nil} {
				want, wantRefs := outcome(t, prog, opts...)
				values, refs := outcome(t, got, opts...)
				require.Equal(t, []types.Value{types.I32(7)}, values)
				require.Equal(t, want, values)
				require.Equal(t, wantRefs, refs)
			}
		})

		t.Run("duplicates a value its uses consume in turn instead of homing it: operands are loaded ahead of an expression whose result needs them", func(t *testing.T) {
			// sum + arr[i] * (i % 7) through a temporary: the add needs sum beneath the
			// whole product, so sum is loaded before the product's first operation.
			fn := types.NewFunctionBuilder(&types.FunctionType{
				Params:  []types.Type{types.TypeI32(), arrayType, types.TypeI32()},
				Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32()).Append(
				instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.ARRAY_GET),
				instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.I32_REM_S), instr.MustNew(instr.I32_MUL),
				instr.MustNew(instr.LOCAL_SET, 3),
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 3), instr.MustNew(instr.I32_ADD),
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_MUL), instr.MustNew(instr.RETURN)).MustBuild()
			f := check(t, program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.I32_CONST, 2),
				instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
				program.WithConstants(fn, types.TypedArray[int32]{1, 2, 3}), program.WithTypes(arrayType)))
			require.Equal(t, []instr.Opcode{
				instr.LOCAL_GET, instr.LOCAL_GET, instr.LOCAL_GET, instr.ARRAY_GET, instr.LOCAL_GET, instr.I32_CONST, instr.I32_REM_S, instr.I32_MUL,
				instr.I32_ADD, instr.LOCAL_GET, instr.I32_MUL, instr.RETURN}, opcodes(f))
			require.Len(t, f.Locals, len(fn.Locals))
		})

		t.Run("duplicates a value its uses consume in turn instead of homing it: an inner loop's body falls through its header and its exit follows", func(t *testing.T) {
			b := program.NewBuilder()
			outer, outerDone, inner, innerDone := b.Label(), b.Label(), b.Label(), b.Label()
			b.Locals(types.TypeI32(), types.TypeI32(), types.TypeI32())
			b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0)
			b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1)
			b.Bind(outer)
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 2).Emit(instr.I32_GE_S).BrIf(outerDone)
			b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 2)
			b.Bind(inner)
			b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 3).Emit(instr.I32_GE_S).BrIf(innerDone)
			b.Emit(instr.LOCAL_GET, 0).ConstGet(types.TypedArray[int32]{1, 2, 3}).Emit(instr.LOCAL_GET, 2).Emit(instr.ARRAY_GET).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
			b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
			b.Br(inner)
			b.Bind(innerDone)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1000).Emit(instr.I32_REM_S).Emit(instr.LOCAL_SET, 0)
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
			b.Br(outer)
			b.Bind(outerDone).Emit(instr.LOCAL_GET, 0)
			prog := b.MustBuild()
			require.NoError(t, program.Verify(prog))

			got := duplicateConstants(prog)
			_, err := transform.NewSSAPass(optimized, false).Run(pass.NewAnalysisManager(), got)
			require.NoError(t, err)
			require.NoError(t, program.Verify(got))
			want, _ := executionResult(t, prog)
			values, _ := executionResult(t, got)
			require.Equal(t, want, values)

			// Both loops' tests branch out on the inverted comparison; none branches into its body.
			require.NotContains(t, instr.Format(got.Code), "i32.lt_s")
			require.Equal(t, 2, strings.Count(instr.Format(got.Code), "\tbr "), instr.Format(got.Code))
		})

		t.Run("duplicates a value its uses consume in turn instead of homing it: a module's exit falls off the end of its loop", func(t *testing.T) {
			b := program.NewBuilder()
			header, done := b.Label(), b.Label()
			b.Locals(types.TypeI32(), types.TypeI32())
			b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0)
			b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1)
			b.Bind(header)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 3).Emit(instr.I32_GE_S).BrIf(done)
			b.Emit(instr.LOCAL_GET, 1).ConstGet(types.TypedArray[int32]{1, 2, 3}).Emit(instr.LOCAL_GET, 0).Emit(instr.ARRAY_GET).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
			b.Br(header)
			b.Bind(done).Emit(instr.LOCAL_GET, 1)
			prog := b.MustBuild()
			require.NoError(t, program.Verify(prog))

			got := duplicateConstants(prog)
			_, err := transform.NewSSAPass(optimized, false).Run(pass.NewAnalysisManager(), got)
			require.NoError(t, err)
			require.NoError(t, program.Verify(got))
			want, _ := executionResult(t, prog)
			values, _ := executionResult(t, got)
			require.Equal(t, want, values)
			require.Equal(t, []types.Value{types.I32(6), types.I32(6), types.I32(3)}, values)

			brs := 0
			instr.ForEach(got.Code, func(_ int, inst instr.Instruction) bool {
				if inst.Opcode() == instr.BR {
					brs++
				}
				return true
			})
			require.Equal(t, 1, brs, instr.Format(got.Code))
			require.Len(t, got.Locals, len(prog.Locals))
		})
	}

	t.Run("emits only code that verifies", func(t *testing.T) {
		optimized := pass.NewPipeline[*ssa.Function]()
		optimized.Add(transform.O3()...)
		bytes := types.NewArrayType(types.TypeI8())
		// The slice is checked by kind alone, so the original verifies whatever the array's type.
		build := func(array types.Type) *program.Program {
			fn := sliceFunction(array)
			return program.New([]instr.Instruction{
				instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
				program.WithConstants(fn, types.TypedArray[int8]{1, 2, 3, 4}), program.WithGlobals(bytes), program.WithTypes(bytes))
		}

		for name, tc := range map[string]struct {
			array   types.Type
			changed bool
		}{
			"a slice of a typed array":    {array: bytes, changed: true},
			"a slice of an untyped array": {array: types.TypeAny()},
		} {
			for pipelineName, pipeline := range map[string]*pass.Pipeline[*ssa.Function]{"identity": pass.NewPipeline[*ssa.Function](), "optimized": optimized} {
				prog := build(tc.array)
				require.NoError(t, program.Verify(prog), name)
				want, wantErr := executionResult(t, prog, interp.WithThreshold(-1))
				before := prog.Constants[0].(*types.Function).Code

				got := duplicateConstants(prog)
				_, err := transform.NewSSAPass(pipeline, false).Run(pass.NewAnalysisManager(), got)
				require.NoError(t, err, name)
				require.NoError(t, program.Verify(got), name+" "+pipelineName)
				if tc.changed {
					require.NotEqual(t, before, got.Constants[0].(*types.Function).Code, name+" "+pipelineName)
				} else {
					// Nothing the typing rule knows makes the home verify, so the function is left as it was.
					require.Equal(t, before, got.Constants[0].(*types.Function).Code, name+" "+pipelineName)
				}
				for _, opts := range [][]interp.Option{{interp.WithThreshold(-1)}, nil} {
					values, message := executionResult(t, got, opts...)
					require.Equal(t, wantErr, message)
					require.Equal(t, want, values)
				}
			}
		}
	})

	for variant, overflowing := range map[string][]instr.Instruction{
		"returning the sum on overflow": {instr.MustNew(instr.RETURN)},
		"dropping the sum on overflow":  {instr.MustNew(instr.DROP)},
	} {
		t.Run("emits a typed fast path over any params, boxing its scalar at the join, "+variant, func(t *testing.T) {
			anyType, i64 := types.TypeAny(), types.TypeI64()
			slow := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{anyType, anyType}, Returns: []types.Type{anyType}}).
				Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.RETURN)).MustBuild()
			fn := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{anyType, anyType}, Returns: []types.Type{anyType}})
			fall, overflow, join := fn.Label(), fn.Label(), fn.Label()
			// The sum is dead: only a function the pass accepts loses it.
			fn.Append(instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.DROP),
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.REF_TEST, 1), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.REF_TEST, 1),
				instr.MustNew(instr.I32_AND), instr.MustNew(instr.I32_EQZ))
			fn.BrIf(fall)
			fn.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.REF_CAST, 1), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.REF_CAST, 1), instr.MustNew(instr.I64_ADD_OVF_S))
			fn.BrIf(overflow)
			fn.Br(join)
			fn.Bind(overflow).Append(overflowing...)
			fn.Bind(fall).Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL))
			fn.Bind(join).Append(instr.MustNew(instr.RETURN))
			fast := fn.MustBuild()

			wide := int64(math.MaxInt64 - 5)
			for name, args := range map[string][]instr.Instruction{
				"inline sum":      {instr.MustNew(instr.I64_CONST, 1), instr.MustNew(instr.I64_CONST, 2)},
				"wide sum":        {instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.I64_CONST, 3)},
				"overflow":        {instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.CONST_GET, 2)},
				"a non-i64 left":  {instr.MustNew(instr.CONST_GET, 3), instr.MustNew(instr.I64_CONST, 3)},
				"a non-i64 right": {instr.MustNew(instr.I64_CONST, 3), instr.MustNew(instr.CONST_GET, 3)},
			} {
				code := append(append([]instr.Instruction(nil), args...), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL))
				prog := program.New(code, program.WithConstants(fast, slow, types.I64(wide), types.String("s")), program.WithTypes(types.TypeI32(), i64))
				require.NoError(t, program.Verify(prog), name)
				want, wantErr := executionResult(t, prog, interp.WithThreshold(-1))
				before := prog.Constants[0].(*types.Function).Code

				got := duplicateConstants(prog)
				_, err := transform.NewSSAPass(pipeline(), false).Run(pass.NewAnalysisManager(), got)
				require.NoError(t, err, name)
				require.NoError(t, program.Verify(got), name)
				emitted := got.Constants[0].(*types.Function).Code
				require.NotEqual(t, before, emitted, name)
				var typed int
				instr.ForEach(emitted, func(_ int, inst instr.Instruction) bool {
					if op := inst.Opcode(); op == instr.REF_TEST || op == instr.REF_CAST {
						require.Equal(t, uint64(1), inst.Operand(0), name)
						typed++
					}
					return true
				})
				require.Equal(t, 4, typed, name)
				for _, opts := range [][]interp.Option{{interp.WithThreshold(-1)}, nil} {
					values, message := executionResult(t, got, opts...)
					require.Equal(t, wantErr, message, name)
					require.Equal(t, want, values, name)
				}
			}
		})
	}

	for _, tt := range []struct {
		name string
		args []instr.Instruction
	}{
		{"inline sum", []instr.Instruction{instr.MustNew(instr.I64_CONST, 1), instr.MustNew(instr.I64_CONST, 2)}},
		{"wide sum", []instr.Instruction{instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.I64_CONST, 3)}},
		{"overflow", []instr.Instruction{instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.CONST_GET, 2)}},
		{"a non-i64 left", []instr.Instruction{instr.MustNew(instr.CONST_GET, 3), instr.MustNew(instr.I64_CONST, 3)}},
		{"a non-i64 right", []instr.Instruction{instr.MustNew(instr.I64_CONST, 3), instr.MustNew(instr.CONST_GET, 3)}},
	} {
		t.Run("emits a type test, a branch and a cast as one sequence, "+tt.name, func(t *testing.T) {
			anyType, i64 := types.TypeAny(), types.TypeI64()
			slow := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{anyType, anyType}, Returns: []types.Type{anyType}}).
				Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.RETURN)).MustBuild()
			fn := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{anyType, anyType}, Returns: []types.Type{anyType}})
			slowA, slowB, over, call, join := fn.Label(), fn.Label(), fn.Label(), fn.Label(), fn.Label()
			// The sum is dead: only a function the pass accepts loses it.
			fn.Append(instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.DROP),
				instr.MustNew(instr.LOCAL_GET, 0))
			castOrBranch(fn, 1, slowA)
			fn.Append(instr.MustNew(instr.LOCAL_GET, 1))
			castOrBranch(fn, 1, slowB)
			fn.Append(instr.MustNew(instr.I64_ADD_OVF_S))
			fn.BrIf(over)
			fn.Br(join)
			fn.Bind(slowB).Append(instr.MustNew(instr.DROP), instr.MustNew(instr.DROP))
			fn.Br(call)
			fn.Bind(over).Append(instr.MustNew(instr.DROP))
			fn.Br(call)
			fn.Bind(slowA).Append(instr.MustNew(instr.DROP))
			fn.Bind(call).Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL))
			fn.Bind(join).Append(instr.MustNew(instr.RETURN))
			fast := fn.MustBuild()

			wide := int64(math.MaxInt64 - 5)
			code := append(append([]instr.Instruction(nil), tt.args...), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL))
			prog := program.New(code, program.WithConstants(fast, slow, types.I64(wide), types.String("s")), program.WithTypes(types.TypeI32(), i64))
			require.NoError(t, program.Verify(prog))
			want, wantErr := executionResult(t, prog, interp.WithThreshold(-1))
			before := prog.Constants[0].(*types.Function).Code

			got := duplicateConstants(prog)
			_, err := transform.NewSSAPass(pipeline(), false).Run(pass.NewAnalysisManager(), got)
			require.NoError(t, err)
			require.NoError(t, program.Verify(got))
			emitted := got.Constants[0].(*types.Function).Code
			require.NotEqual(t, before, emitted)
			var hot []instr.Opcode
			for _, inst := range instr.Unmarshal(emitted)[:13] {
				hot = append(hot, inst.Opcode())
			}
			// The fast path keeps each tested value on the stack for its cast: no stored test, no reshuffle.
			require.Equal(t, []instr.Opcode{
				instr.LOCAL_GET, instr.DUP, instr.REF_TEST, instr.I32_EQZ, instr.BR_IF, instr.REF_CAST,
				instr.LOCAL_GET, instr.DUP, instr.REF_TEST, instr.I32_EQZ, instr.BR_IF, instr.REF_CAST,
				instr.I64_ADD_OVF_S,
			}, hot)
			for _, opts := range [][]interp.Option{{interp.WithThreshold(-1)}, nil} {
				values, message := executionResult(t, got, opts...)
				require.Equal(t, wantErr, message)
				require.Equal(t, want, values)
			}
		})
	}

	for _, tt := range []struct {
		name    string
		target  uint64
		operand instr.Instruction
	}{
		{"a struct of the tested type", 0, instr.MustNew(instr.STRUCT_NEW_DEFAULT, 0)},
		{"a struct that extends the tested type", 0, instr.MustNew(instr.STRUCT_NEW_DEFAULT, 1)},
		{"a scalar tested against any", 2, instr.MustNew(instr.I64_CONST, 7)},
		{"a reference tested against any", 2, instr.MustNew(instr.STRUCT_NEW_DEFAULT, 0)},
	} {
		t.Run("keeps a type test that branches into a cast exact where the cast rule is wider, "+tt.name, func(t *testing.T) {
			base := types.NewStructType(types.NewStructField(types.TypeI64()))
			extended := types.NewStructType(types.NewStructField(types.TypeI64()), types.NewStructField(types.TypeI64()))
			fn := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI32()}})
			hit := fn.Label()
			// The sum is dead: only a function the pass accepts loses it.
			fn.Append(instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.DROP),
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.DUP), instr.MustNew(instr.REF_TEST, tt.target))
			fn.BrIf(hit)
			fn.Append(instr.MustNew(instr.DROP), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.RETURN))
			fn.Bind(hit).Append(instr.MustNew(instr.REF_CAST, tt.target), instr.MustNew(instr.DROP), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.RETURN))
			prog := program.New([]instr.Instruction{tt.operand, instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
				program.WithConstants(fn.MustBuild()), program.WithTypes(base, extended, types.TypeAny()))
			require.NoError(t, program.Verify(prog))
			want, wantErr := executionResult(t, prog, interp.WithThreshold(-1))

			got := duplicateConstants(prog)
			_, err := transform.NewSSAPass(pipeline(), false).Run(pass.NewAnalysisManager(), got)
			require.NoError(t, err)
			require.NoError(t, program.Verify(got))
			require.NotEqual(t, prog.Constants[0].(*types.Function).Code, got.Constants[0].(*types.Function).Code)
			for _, opts := range [][]interp.Option{{interp.WithThreshold(-1)}, nil} {
				values, message := executionResult(t, got, opts...)
				require.Equal(t, wantErr, message)
				require.Equal(t, want, values)
			}
		})
	}

	for _, tt := range []struct {
		name string
		args []instr.Instruction
	}{
		{"both operands i64", []instr.Instruction{instr.MustNew(instr.I64_CONST, 1), instr.MustNew(instr.I64_CONST, 2)}},
		{"overflow", []instr.Instruction{instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CONST_GET, 1)}},
		{"a left operand that is no i64", []instr.Instruction{instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.I64_CONST, 3)}},
		{"a right operand that is no i64", []instr.Instruction{instr.MustNew(instr.I64_CONST, 3), instr.MustNew(instr.CONST_GET, 2)}},
		{"neither operand i64", []instr.Instruction{instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.CONST_GET, 2)}},
	} {
		t.Run("emits a branch on two type tests as one sequence per test, "+tt.name, func(t *testing.T) {
			anyType, i64 := types.TypeAny(), types.TypeI64()
			fn := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{anyType, anyType}, Returns: []types.Type{i64}})
			slow, over := fn.Label(), fn.Label()
			fn.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.REF_TEST, 1), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.REF_TEST, 1),
				instr.MustNew(instr.I32_AND), instr.MustNew(instr.I32_EQZ))
			fn.BrIf(slow)
			fn.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.REF_CAST, 1), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.REF_CAST, 1),
				instr.MustNew(instr.I64_ADD_OVF_S))
			fn.BrIf(over)
			fn.Append(instr.MustNew(instr.RETURN))
			fn.Bind(over).Append(instr.MustNew(instr.DROP), instr.MustNew(instr.I64_CONST, 2), instr.MustNew(instr.RETURN))
			fn.Bind(slow).Append(instr.MustNew(instr.I64_CONST, 1), instr.MustNew(instr.RETURN))

			code := append(append([]instr.Instruction(nil), tt.args...), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL))
			prog := program.New(code, program.WithConstants(fn.MustBuild(), types.I64(math.MaxInt64-5), types.String("s")), program.WithTypes(types.TypeI32(), i64))
			require.NoError(t, program.Verify(prog))
			want, wantErr := executionResult(t, prog, interp.WithThreshold(-1))

			got := duplicateConstants(prog)
			passes := pass.NewPipeline[*ssa.Function]()
			passes.Add(transform.O3()...)
			_, err := transform.NewSSAPass(passes, false).Run(pass.NewAnalysisManager(), got)
			require.NoError(t, err)
			require.NoError(t, program.Verify(got))

			var emitted []instr.Opcode
			instr.ForEach(got.Constants[0].(*types.Function).Code, func(_ int, inst instr.Instruction) bool {
				emitted = append(emitted, inst.Opcode())
				return true
			})
			sequence := []instr.Opcode{instr.DUP, instr.REF_TEST, instr.I32_EQZ, instr.BR_IF, instr.REF_CAST}
			fused := 0
			for i := range emitted {
				if slices.Equal(emitted[i:min(i+len(sequence), len(emitted))], sequence) {
					fused++
				}
			}
			require.Equal(t, 2, fused)
			for _, opts := range [][]interp.Option{{interp.WithThreshold(-1)}, nil} {
				values, message := executionResult(t, got, opts...)
				require.Equal(t, wantErr, message)
				require.Equal(t, want, values)
			}
		})
	}

	for _, tt := range []struct {
		name string
		args []instr.Instruction
	}{
		{"both operands structs", []instr.Instruction{instr.MustNew(instr.STRUCT_NEW_DEFAULT, 0), instr.MustNew(instr.STRUCT_NEW_DEFAULT, 0)}},
		{"a left operand that is no struct", []instr.Instruction{instr.MustNew(instr.I64_CONST, 7), instr.MustNew(instr.STRUCT_NEW_DEFAULT, 0)}},
		{"a right operand that is no struct", []instr.Instruction{instr.MustNew(instr.STRUCT_NEW_DEFAULT, 0), instr.MustNew(instr.I64_CONST, 7)}},
	} {
		t.Run("keeps the result of two struct type tests, "+tt.name, func(t *testing.T) {
			anyType := types.TypeAny()
			fn := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{anyType, anyType}, Returns: []types.Type{types.TypeI32()}})
			slow := fn.Label()
			fn.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.REF_TEST, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.REF_TEST, 0),
				instr.MustNew(instr.I32_AND), instr.MustNew(instr.I32_EQZ))
			fn.BrIf(slow)
			fn.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.REF_CAST, 0), instr.MustNew(instr.DROP),
				instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.REF_CAST, 0), instr.MustNew(instr.DROP),
				instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.RETURN))
			fn.Bind(slow).Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.RETURN))

			code := append(append([]instr.Instruction(nil), tt.args...), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL))
			prog := program.New(code, program.WithConstants(fn.MustBuild()),
				program.WithTypes(types.NewStructType(types.NewStructField(types.TypeI64())), types.TypeI32()))
			require.NoError(t, program.Verify(prog))
			want, wantErr := executionResult(t, prog, interp.WithThreshold(-1))

			got := duplicateConstants(prog)
			passes := pass.NewPipeline[*ssa.Function]()
			passes.Add(transform.O3()...)
			_, err := transform.NewSSAPass(passes, false).Run(pass.NewAnalysisManager(), got)
			require.NoError(t, err)
			require.NoError(t, program.Verify(got))

			for _, opts := range [][]interp.Option{{interp.WithThreshold(-1)}, nil} {
				values, message := executionResult(t, got, opts...)
				require.Equal(t, wantErr, message)
				require.Equal(t, want, values)
			}
		})
	}

	t.Run("gives the miss stub of a type test branch the source of the branch", func(t *testing.T) {
		anyType, i64 := types.TypeAny(), types.TypeI64()
		fn := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{anyType, anyType}, Returns: []types.Type{i64}})
		slowA, slowB, over, out := fn.Label(), fn.Label(), fn.Label(), fn.Label()
		// The sum is dead: only a function the pass accepts loses it.
		fn.Append(instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.DROP),
			instr.MustNew(instr.LOCAL_GET, 0))
		castOrBranch(fn, 1, slowA)
		fn.Append(instr.MustNew(instr.LOCAL_GET, 1))
		castOrBranch(fn, 1, slowB)
		fn.Append(instr.MustNew(instr.I64_ADD_OVF_S))
		fn.BrIf(over)
		fn.Append(instr.MustNew(instr.RETURN))
		fn.Bind(slowB).Append(instr.MustNew(instr.DROP), instr.MustNew(instr.DROP))
		fn.Br(out)
		fn.Bind(slowA).Append(instr.MustNew(instr.DROP))
		fn.Br(out)
		fn.Bind(over).Append(instr.MustNew(instr.DROP))
		fn.Bind(out).Append(instr.MustNew(instr.I64_CONST, 0), instr.MustNew(instr.RETURN))
		fast := fn.MustBuild()
		fast.Positions = positioned(fast.Code, 0)
		prog := program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 1), instr.MustNew(instr.I64_CONST, 2), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
			program.WithConstants(fast), program.WithTypes(types.TypeI32(), i64))
		require.NoError(t, program.Verify(prog))

		_, err := transform.NewSSAPass(pipeline(), false).Run(pass.NewAnalysisManager(), prog)
		require.NoError(t, err)
		require.NoError(t, program.Verify(prog))
		got := prog.Constants[0].(*types.Function)
		var stubs int
		var before [2]instr.Opcode
		instr.ForEach(got.Code, func(ip int, inst instr.Instruction) bool {
			// A branch on a type test is the one that follows ref.test and i32.eqz.
			tested := inst.Opcode() == instr.BR_IF && before == [2]instr.Opcode{instr.REF_TEST, instr.I32_EQZ}
			before = [2]instr.Opcode{before[1], inst.Opcode()}
			if !tested {
				return true
			}
			target := instr.Targets(got.Code, ip)[0]
			if instr.Instruction(got.Code[target:]).Opcode() == instr.DROP && target > ip && instr.Find(got.Positions, target) == instr.Find(got.Positions, ip) {
				stubs++
			}
			return true
		})
		require.Positive(t, stubs)
	})

	for _, tt := range []struct {
		name  string
		inits [2]instr.Instruction
	}{
		{"i64 operands", [2]instr.Instruction{instr.MustNew(instr.I64_CONST, 0), instr.MustNew(instr.I64_CONST, 0)}},
		{"a non-i64 left", [2]instr.Instruction{instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.I64_CONST, 0)}},
		{"a non-i64 right", [2]instr.Instruction{instr.MustNew(instr.I64_CONST, 0), instr.MustNew(instr.CONST_GET, 1)}},
	} {
		t.Run("emits a type test branch in a loop whose tested values are local loads, "+tt.name, func(t *testing.T) {
			o3 := pass.NewPipeline[*ssa.Function]()
			o3.Add(transform.O3()...)
			anyType, i64 := types.TypeAny(), types.TypeI64()
			fn := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{i64}}).Locals(anyType, types.TypeI32(), anyType)
			head, done, slowA, slowB, over, fail := fn.Label(), fn.Label(), fn.Label(), fn.Label(), fn.Label(), fn.Label()
			fn.Append(tt.inits[0], instr.MustNew(instr.LOCAL_SET, 0), tt.inits[1], instr.MustNew(instr.LOCAL_SET, 2))
			fn.Bind(head).Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 100), instr.MustNew(instr.I32_GE_S))
			fn.BrIf(done)
			fn.Append(instr.MustNew(instr.LOCAL_GET, 0))
			castOrBranch(fn, 1, slowA)
			fn.Append(instr.MustNew(instr.LOCAL_GET, 2))
			castOrBranch(fn, 1, slowB)
			fn.Append(instr.MustNew(instr.I64_ADD_OVF_S))
			fn.BrIf(over)
			fn.Append(instr.MustNew(instr.LOCAL_SET, 0),
				instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_TO_I64_S), instr.MustNew(instr.LOCAL_SET, 2),
				instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 1))
			fn.Br(head)
			fn.Bind(slowB).Append(instr.MustNew(instr.DROP), instr.MustNew(instr.DROP))
			fn.Br(fail)
			fn.Bind(slowA).Append(instr.MustNew(instr.DROP))
			fn.Br(fail)
			fn.Bind(over).Append(instr.MustNew(instr.DROP))
			fn.Bind(fail).Append(instr.MustNew(instr.I64_CONST, math.MaxUint64), instr.MustNew(instr.RETURN))
			fn.Bind(done).Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.REF_CAST, 1), instr.MustNew(instr.RETURN))
			prog := program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
				program.WithConstants(fn.MustBuild(), types.String("s")), program.WithTypes(types.TypeI32(), i64))
			require.NoError(t, program.Verify(prog))
			want, wantErr := executionResult(t, prog, interp.WithThreshold(-1))

			got := duplicateConstants(prog)
			_, err := transform.NewSSAPass(o3, false).Run(pass.NewAnalysisManager(), got)
			require.NoError(t, err)
			require.NoError(t, program.Verify(got))
			var emitted []instr.Opcode
			instr.ForEach(got.Constants[0].(*types.Function).Code, func(_ int, inst instr.Instruction) bool {
				emitted = append(emitted, inst.Opcode())
				return true
			})
			// Each operand is reloaded and cast after its test; the cast values stay on the stack for the add.
			require.Contains(t, fmt.Sprint(emitted), strings.Trim(fmt.Sprint([]instr.Opcode{
				instr.LOCAL_GET, instr.DUP, instr.REF_TEST, instr.I32_EQZ, instr.BR_IF, instr.REF_CAST,
				instr.LOCAL_GET, instr.DUP, instr.REF_TEST, instr.I32_EQZ, instr.BR_IF, instr.REF_CAST,
				instr.I64_ADD_OVF_S,
			}), "[]"))
			for _, opts := range [][]interp.Option{{interp.WithThreshold(-1)}, nil} {
				values, message := executionResult(t, got, opts...)
				require.Equal(t, wantErr, message)
				require.Equal(t, want, values)
			}
		})
	}

	t.Run("emits a branch whose edges carry different args", func(t *testing.T) {
		i32 := types.TypeI32()
		builder := func() *types.FunctionBuilder {
			// The sum is dead: only a function the pass accepts loses it.
			return types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{i32, i32, i32}, Returns: []types.Type{i32}}).
				Append(instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.DROP))
		}
		taking := builder()
		rest := taking.Label()
		taking.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_GET, 2))
		taking.BrIf(rest)
		taking.Append(instr.MustNew(instr.DROP), instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN))
		taking.Bind(rest).Append(instr.MustNew(instr.RETURN))

		falling := builder()
		drops := falling.Label()
		falling.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_ADD),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_LT_S))
		falling.BrIf(drops)
		falling.Append(instr.MustNew(instr.RETURN))
		falling.Bind(drops).Append(instr.MustNew(instr.DROP), instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN))

		for name, fn := range map[string]*types.Function{
			"taking the edge with more args":             taking.MustBuild(),
			"falling through to the edge with more args": falling.MustBuild(),
		} {
			for _, args := range [][3]uint64{{1, 2, 0}, {1, 2, 1}, {2, 1, 0}} {
				prog := program.New([]instr.Instruction{
					instr.MustNew(instr.I32_CONST, args[0]), instr.MustNew(instr.I32_CONST, args[1]), instr.MustNew(instr.I32_CONST, args[2]),
					instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(fn))
				require.NoError(t, program.Verify(prog), name)
				want, wantErr := executionResult(t, prog, interp.WithThreshold(-1))
				before := prog.Constants[0].(*types.Function).Code

				got := duplicateConstants(prog)
				_, err := transform.NewSSAPass(pipeline(), false).Run(pass.NewAnalysisManager(), got)
				require.NoError(t, err, name)
				require.NoError(t, program.Verify(got), name)
				require.NotEqual(t, before, got.Constants[0].(*types.Function).Code, name)
				for _, opts := range [][]interp.Option{{interp.WithThreshold(-1)}, nil} {
					values, message := executionResult(t, got, opts...)
					require.Equal(t, wantErr, message, name)
					require.Equal(t, want, values, name)
				}
			}
		}
	})

	t.Run("preserves a scalar cast that can trap even when its result is dropped", func(t *testing.T) {
		i32 := types.TypeI32()
		fn := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{i32}}).
			Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 2).Emit(instr.I32_ADD).Emit(instr.DROP).
			Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, 1).Emit(instr.DROP).
			Emit(instr.I32_CONST, 42).Emit(instr.RETURN).MustBuild()

		for _, tt := range []struct {
			name    string
			value   types.Value
			wantErr error
		}{
			{"matching value", types.I64(7), nil},
			{"wrong scalar kind", types.I32(7), interp.ErrTypeMismatch},
			{"null", types.Null, interp.ErrTypeMismatch},
		} {
			prog := program.New([]instr.Instruction{
				instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
			}, program.WithConstants(tt.value, fn), program.WithTypes(i32, types.TypeI64()))
			require.NoError(t, program.Verify(prog), tt.name)
			optimized := duplicateConstants(prog)
			_, err := transform.NewSSAPass(pipeline(), false).Run(pass.NewAnalysisManager(), optimized)
			require.NoError(t, err, tt.name)
			require.NoError(t, program.Verify(optimized), tt.name)
			require.NotEqual(t, fn.Code, optimized.Constants[1].(*types.Function).Code, tt.name)

			vm := interp.MustNew(optimized, interp.WithThreshold(-1))
			t.Cleanup(func() { _ = vm.Close() })
			err = vm.Run(t.Context())
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr, tt.name)
				continue
			}
			require.NoError(t, err, tt.name)
			got, err := vm.Pop()
			require.NoError(t, err, tt.name)
			require.Equal(t, types.I32(42), got, tt.name)
		}
	})

	t.Run("leaves a function it cannot express unchanged", func(t *testing.T) {
		body := func(is ...instr.Instruction) *types.Function {
			return types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
				Append(is...).MustBuild()
		}
		guarded := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}})
		start, end, catch := guarded.Label(), guarded.Label(), guarded.Label()
		guarded.Bind(start).Append(instr.MustNew(instr.I32_CONST, 1))
		guarded.Bind(end).Append(instr.MustNew(instr.RETURN))
		guarded.Bind(catch).Append(instr.MustNew(instr.DROP), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.RETURN))
		guarded.Try(start, end, catch, 0)
		for name, input := range map[string]*program.Program{
			"an opcode with an immediate operand": program.New([]instr.Instruction{
				instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(body(
				instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
				instr.MustNew(instr.ARRAY_LEN), instr.MustNew(instr.RETURN))), program.WithTypes(types.NewArrayType(types.TypeI32()))),
			"a tail call": program.New([]instr.Instruction{
				instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(body(
				instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.RETURN_CALL)))),
			"an exception handler": program.New([]instr.Instruction{
				instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(guarded.MustBuild()))} {
			require.NoError(t, program.Verify(input))
			before := input.String()

			preserved, err := transform.NewSSAPass(pass.NewPipeline[*ssa.Function](), false).Run(pass.NewAnalysisManager(), input)
			require.NoError(t, err)
			require.Equal(t, pass.All, preserved, name)
			require.Equal(t, before, input.String(), name)
		}
	})

	t.Run("homes a module value in a new module local", func(t *testing.T) {
		input := program.New([]instr.Instruction{
			instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.DUP), instr.MustNew(instr.I32_ADD)}, program.WithGlobals(types.TypeI32()))

		preserved, err := transform.NewSSAPass(pass.NewPipeline[*ssa.Function](), false).Run(pass.NewAnalysisManager(), input)

		require.NoError(t, err)
		require.NotEqual(t, pass.All, preserved)
		require.NoError(t, program.Verify(input))
		require.Equal(t, []types.Type{types.TypeI32()}, input.Locals)
	})

	t.Run("keeps the source of the operation that survives a merge of repeated computations", func(t *testing.T) {
		pipeline := pass.NewPipeline[*ssa.Function]()
		pipeline.Add(transform.NewForwardPass())
		pipeline.Add(transform.NewCSEPass())
		pipeline.Add(transform.NewDCEPass())

		reloaded := types.NewFunctionBuilder(&types.FunctionType{
			Params:  []types.Type{types.TypeI32(), types.TypeI32()},
			Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_ADD),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_ADD),
			instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)).MustBuild()
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.I32_CONST, 4), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
			program.WithConstants(reloaded))
		plain := duplicateConstants(prog)
		reloaded.Positions = positioned(reloaded.Code, 0)

		_, err := transform.NewSSAPass(pipeline, false).Run(pass.NewAnalysisManager(), prog)
		require.NoError(t, err)
		require.NoError(t, program.Verify(prog))
		_, err = transform.NewSSAPass(pipeline, false).Run(pass.NewAnalysisManager(), plain)
		require.NoError(t, err)

		// The second addition of the pair is gone: sources 4 to 6 with it. The
		// first addition (3), the outer addition (7) and the return (8) stay.
		sources := sourcesOf(reloaded.Code, reloaded.Positions)
		require.Subset(t, []uint32{1, 2, 3, 7, 8}, sources)
		require.Contains(t, sources, uint32(3))
		require.Contains(t, sources, uint32(7))
		require.Equal(t, plain.Constants[0].(*types.Function).Code, reloaded.Code)
		require.Nil(t, plain.Constants[0].(*types.Function).Positions)
	})

	t.Run("keeps the sources of a callee inlined into its caller", func(t *testing.T) {
		optimized := pass.NewPipeline[*ssa.Function]()
		optimized.Add(transform.O3()...)
		leaf := types.NewFunctionBuilder(&types.FunctionType{
			Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)).MustBuild()
		caller := types.NewFunctionBuilder(&types.FunctionType{
			Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL), instr.MustNew(instr.RETURN)).MustBuild()
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 4), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL)},
			program.WithConstants(leaf, caller))
		leaf.Positions, caller.Positions = positioned(leaf.Code, 1000), positioned(caller.Code, 2000)

		_, err := transform.NewSSAPass(optimized, true).Run(pass.NewAnalysisManager(), prog)
		require.NoError(t, err)
		require.NoError(t, program.Verify(prog))
		require.NotContains(t, instr.Format(caller.Code), "call")

		sources := sourcesOf(caller.Code, caller.Positions)
		require.Subset(t, []uint32{1001, 1002, 1003, 1004, 2001, 2002, 2003, 2004}, sources)
		require.NotContains(t, sources, uint32(0))
		require.True(t, slices.ContainsFunc(sources, func(s uint32) bool { return s > 1000 && s < 2000 }))
	})

	t.Run("gives an inlined callee without positions the source of the call", func(t *testing.T) {
		optimized := pass.NewPipeline[*ssa.Function]()
		optimized.Add(transform.O3()...)
		leaf := types.NewFunctionBuilder(&types.FunctionType{
			Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)).MustBuild()
		caller := types.NewFunctionBuilder(&types.FunctionType{
			Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL), instr.MustNew(instr.RETURN)).MustBuild()
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 4), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL)},
			program.WithConstants(leaf, caller))
		caller.Positions = positioned(caller.Code, 2000)

		_, err := transform.NewSSAPass(optimized, true).Run(pass.NewAnalysisManager(), prog)
		require.NoError(t, err)
		require.NoError(t, program.Verify(prog))
		require.NotContains(t, instr.Format(caller.Code), "call")
		require.Nil(t, leaf.Positions)

		sources := sourcesOf(caller.Code, caller.Positions)
		require.NotContains(t, sources, uint32(0))
		require.Subset(t, []uint32{2001, 2002, 2003, 2004}, sources)
	})

	t.Run("keeps the source of an addition inlined into a caller without positions", func(t *testing.T) {
		leaf := types.NewFunctionBuilder(&types.FunctionType{
			Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)).MustBuild()
		leaf.Positions = positioned(leaf.Code, 1000)
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
			program.WithConstants(leaf), program.WithGlobals(types.TypeI32()))

		_, err := transform.NewSSAPass(pass.NewPipeline[*ssa.Function](), true).Run(pass.NewAnalysisManager(), prog)
		require.NoError(t, err)
		require.NoError(t, program.Verify(prog))
		require.NotContains(t, instr.Format(prog.Code), "call")

		var additions []uint32
		instr.ForEach(prog.Code, func(ip int, inst instr.Instruction) bool {
			if inst.Opcode() == instr.I32_ADD {
				additions = append(additions, instr.Find(prog.Positions, ip))
			}
			return true
		})
		require.Equal(t, []uint32{1003}, additions)
	})

	t.Run("restores a function whose fault is reported at a literal holding it", func(t *testing.T) {
		fn := sliceFunction(types.TypeAny())
		literal := &types.ArrayLiteral{Typ: types.NewArrayType(types.TypeAny()), Elems: []types.Value{fn}}
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL)},
			program.WithConstants(literal, fn, types.TypedArray[int8]{1, 2, 3, 4}), program.WithGlobals(types.NewArrayType(types.TypeI8())))
		require.NoError(t, program.Verify(prog))
		before := fn.Code

		_, err := transform.NewSSAPass(pass.NewPipeline[*ssa.Function](), false).Run(pass.NewAnalysisManager(), prog)
		require.NoError(t, err)
		require.NoError(t, program.Verify(prog))
		require.Equal(t, before, fn.Code)
	})

	t.Run("keeps the functions that verify and restores the ones that do not", func(t *testing.T) {
		bytes := types.NewArrayType(types.TypeI8())
		good, first, second := sliceFunction(bytes), sliceFunction(types.TypeAny()), sliceFunction(types.TypeAny())
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 3), instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
			instr.MustNew(instr.CONST_GET, 3), instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
			instr.MustNew(instr.CONST_GET, 3), instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.CALL)},
			program.WithConstants(good, first, second, types.TypedArray[int8]{1, 2, 3, 4}), program.WithGlobals(bytes))
		require.NoError(t, program.Verify(prog))
		good.Positions, first.Positions, second.Positions = positioned(good.Code, 0), positioned(first.Code, 0), positioned(second.Code, 0)
		goodBefore, firstBefore, secondBefore := good.Code, first.Code, second.Code
		firstPositions, secondPositions := first.Positions, second.Positions

		preserved, err := transform.NewSSAPass(pass.NewPipeline[*ssa.Function](), false).Run(pass.NewAnalysisManager(), prog)
		require.NoError(t, err)
		require.NotEqual(t, pass.All, preserved)
		require.NoError(t, program.Verify(prog))
		require.NotEqual(t, goodBefore, good.Code)
		require.Equal(t, firstBefore, first.Code)
		require.Equal(t, secondBefore, second.Code)
		require.Equal(t, firstPositions, first.Positions)
		require.Equal(t, secondPositions, second.Positions)
		require.NotEmpty(t, good.Positions)
	})

	t.Run("returns an invalid program unchanged", func(t *testing.T) {
		bytes := types.NewArrayType(types.TypeI8())
		invalid := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.F64_CONST, 0), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)).MustBuild()
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL)},
			program.WithConstants(invalid, sliceFunction(types.TypeAny()), types.TypedArray[int8]{1, 2, 3, 4}), program.WithGlobals(bytes))
		require.Error(t, program.Verify(prog))
		before := prog.String()

		preserved, err := transform.NewSSAPass(pass.NewPipeline[*ssa.Function](), false).Run(pass.NewAnalysisManager(), prog)
		require.NoError(t, err)
		require.Equal(t, pass.All, preserved)
		require.Equal(t, before, prog.String())
	})

	t.Run("round-trips a function held at two constant slots once", func(t *testing.T) {
		optimized := pass.NewPipeline[*ssa.Function]()
		optimized.Add(transform.O3()...)
		fn := types.NewFunctionBuilder(&types.FunctionType{
			Params:  []types.Type{types.TypeAny(), types.TypeI32()},
			Returns: []types.Type{types.TypeI32(), types.TypeI32()}}).Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.ARRAY_SLICE),
			instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.SWAP),
			instr.MustNew(instr.GLOBAL_SET, 0), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.I32_ADD),
			instr.MustNew(instr.RETURN)).MustBuild()
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
			program.WithConstants(fn, fn, types.TypedArray[int8]{1, 2, 3, 4}), program.WithGlobals(types.NewArrayType(types.TypeI8())))
		require.NoError(t, program.Verify(prog))
		before := fn.Code

		// Only the third call optimizes, so a second round trip of the same function would start from the first one's output.
		calls := 0
		counted := pass.NewPipeline[*ssa.Function]()
		counted.Add(run[*ssa.Function, pass.Preserved](func(manager *pass.AnalysisManager, f *ssa.Function) (pass.Preserved, error) {
			calls++
			if calls == 3 {
				_, err := optimized.Run(manager, f)
				return pass.None, err
			}
			return pass.All, nil
		}))
		preserved, err := transform.NewSSAPass(counted, false).Run(pass.NewAnalysisManager(), prog)
		require.NoError(t, err)
		require.NoError(t, program.Verify(prog))
		require.Equal(t, 2, calls)
		require.Equal(t, pass.All, preserved)
		require.Equal(t, before, fn.Code)
	})

	t.Run("drops the constants a declined function added", func(t *testing.T) {
		optimized := pass.NewPipeline[*ssa.Function]()
		optimized.Add(transform.O3()...)
		fn := types.NewFunctionBuilder(&types.FunctionType{
			Params:  []types.Type{types.TypeAny(), types.TypeI32()},
			Returns: []types.Type{types.TypeI32(), types.TypeI1()}}).Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.ARRAY_SLICE),
			instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.SWAP),
			instr.MustNew(instr.GLOBAL_SET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_LT_S),
			instr.MustNew(instr.RETURN)).MustBuild()
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
			program.WithConstants(fn, types.TypedArray[int8]{1, 2, 3, 4}), program.WithGlobals(types.NewArrayType(types.TypeI8())))
		require.NoError(t, program.Verify(prog))
		before := prog.String()

		preserved, err := transform.NewSSAPass(optimized, false).Run(pass.NewAnalysisManager(), prog)
		require.NoError(t, err)
		require.Equal(t, pass.All, preserved)
		require.Equal(t, before, prog.String())
	})

	t.Run("does not type a loop param after a slice whose array has no type", func(t *testing.T) {
		bytes, ints := types.NewArrayType(types.TypeI8()), types.NewArrayType(types.TypeI32())
		helper := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeAny()}}).Append(
			instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.RETURN)).MustBuild()
		fn := types.NewFunctionBuilder(&types.FunctionType{
			Params: []types.Type{types.TypeI32(), bytes}, Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32())
		head, done := fn.Label(), fn.Label()
		fn.Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 2))
		fn.Bind(head).Append(instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_GE_S))
		fn.BrIf(done)
		fn.Append(
			instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.SWAP), instr.MustNew(instr.ARRAY_LEN), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 2),
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_SLICE))
		fn.Br(head)
		fn.Bind(done).Append(instr.MustNew(instr.DUP), instr.MustNew(instr.GLOBAL_SET, 0), instr.MustNew(instr.ARRAY_LEN), instr.MustNew(instr.RETURN))
		loop := fn.MustBuild()
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 300), instr.MustNew(instr.CONST_GET, 3), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
			program.WithConstants(loop, helper, types.TypedArray[int32]{300, 2000, 3}, types.TypedArray[int8]{1, 2}),
			program.WithGlobals(bytes), program.WithTypes(bytes, ints))
		require.NoError(t, program.Verify(prog))
		want, wantErr := executionResult(t, prog, interp.WithThreshold(-1), interp.WithFuel(1<<24))

		got := duplicateConstants(prog)
		_, err := transform.NewSSAPass(pass.NewPipeline[*ssa.Function](), false).Run(pass.NewAnalysisManager(), got)
		require.NoError(t, err)
		require.NoError(t, program.Verify(got))
		for _, local := range got.Constants[0].(*types.Function).Locals[len(loop.Locals):] {
			require.False(t, local.Equals(bytes), "a local declared as bytes may hold the other array")
		}
		values, message := executionResult(t, got, interp.WithThreshold(-1), interp.WithFuel(1<<24))
		require.Equal(t, wantErr, message)
		require.Equal(t, want, values)
	})

	t.Run("emits the same code whatever order the types of a loop param are met in", func(t *testing.T) {
		bytes, ints := types.NewArrayType(types.TypeI8()), types.NewArrayType(types.TypeI32())
		fn := types.NewFunctionBuilder(&types.FunctionType{
			Params: []types.Type{types.TypeI32(), bytes, ints, types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32())
		second, third, merge, head, done, mid := fn.Label(), fn.Label(), fn.Label(), fn.Label(), fn.Label(), fn.Label()
		fn.Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 4), instr.MustNew(instr.LOCAL_GET, 3), instr.MustNew(instr.I32_EQZ))
		fn.BrIf(second)
		fn.Append(instr.MustNew(instr.LOCAL_GET, 1))
		fn.Br(head)
		fn.Bind(second).Append(instr.MustNew(instr.LOCAL_GET, 4), instr.MustNew(instr.I32_EQZ))
		fn.BrIf(third)
		fn.Append(instr.MustNew(instr.LOCAL_GET, 2))
		fn.Br(merge)
		fn.Bind(third).Append(instr.MustNew(instr.LOCAL_GET, 2))
		fn.Bind(merge)
		fn.Br(head)
		fn.Bind(head).Append(instr.MustNew(instr.LOCAL_GET, 4), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_GE_S))
		fn.BrIf(done)
		fn.Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_SLICE), instr.MustNew(instr.DUP),
			instr.MustNew(instr.LOCAL_GET, 4), instr.MustNew(instr.I32_EQZ))
		fn.BrIf(mid)
		fn.Bind(mid).Append(instr.MustNew(instr.ARRAY_LEN), instr.MustNew(instr.LOCAL_GET, 4), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 4))
		fn.Br(head)
		fn.Bind(done).Append(instr.MustNew(instr.ARRAY_LEN), instr.MustNew(instr.RETURN))
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
			program.WithConstants(fn.MustBuild(), types.TypedArray[int8]{1, 2, 3}, types.TypedArray[int32]{1, 2, 3}), program.WithTypes(bytes, ints))
		require.NoError(t, program.Verify(prog))

		results := map[string]bool{}
		for range 200 {
			got := duplicateConstants(prog)
			_, err := transform.NewSSAPass(pass.NewPipeline[*ssa.Function](), false).Run(pass.NewAnalysisManager(), got)
			require.NoError(t, err)
			require.NoError(t, program.Verify(got))
			results[got.String()] = true
		}
		require.Len(t, results, 1)
	})

	t.Run("does not carry a dead local through a loop", func(t *testing.T) {
		fn := types.NewFunctionBuilder(&types.FunctionType{
			Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32(), types.TypeI32())
		head, done := fn.Label(), fn.Label()
		fn.Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 1))
		fn.Bind(head).Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_GE_S))
		fn.BrIf(done)
		fn.Append(
			instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_MUL), instr.MustNew(instr.LOCAL_SET, 2),
			instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.DROP),
			instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 1))
		fn.Br(head)
		fn.Bind(done).Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.RETURN))
		loop := fn.MustBuild()
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
			program.WithConstants(loop))
		require.NoError(t, program.Verify(prog))
		want, wantErr := executionResult(t, prog, interp.WithThreshold(-1))

		got := duplicateConstants(prog)
		optimized := pass.NewPipeline[*ssa.Function]()
		optimized.Add(transform.O3()...)
		_, err := transform.NewSSAPass(optimized, false).Run(pass.NewAnalysisManager(), got)
		require.NoError(t, err)
		require.NoError(t, program.Verify(got))

		require.LessOrEqual(t, len(got.Constants[0].(*types.Function).Locals), len(loop.Locals))
		for _, opts := range [][]interp.Option{{interp.WithThreshold(-1)}, nil} {
			values, message := executionResult(t, got, opts...)
			require.Equal(t, wantErr, message)
			require.Equal(t, want, values)
		}
	})

	t.Run("inlines a pure scalar leaf only when asked, and keeps a trapping one", func(t *testing.T) {
		optimized := pass.NewPipeline[*ssa.Function]()
		optimized.Add(transform.O3()...)
		pair := func(divisor instr.Instruction) *program.Program {
			leaf := types.NewFunctionBuilder(&types.FunctionType{
				Params: []types.Type{types.TypeI32(), types.TypeI32()}, Returns: []types.Type{types.TypeF64()}}).Append(
				instr.MustNew(instr.F64_CONST, math.Float64bits(1)), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_ADD),
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD),
				instr.MustNew(instr.I32_MUL), divisor, instr.MustNew(instr.I32_DIV_S),
				instr.MustNew(instr.I32_TO_F64_S), instr.MustNew(instr.F64_DIV), instr.MustNew(instr.RETURN)).MustBuild()
			caller := types.NewFunctionBuilder(&types.FunctionType{
				Params: []types.Type{types.TypeI32(), types.TypeI32()}, Returns: []types.Type{types.TypeF64()}}).Append(
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
				instr.MustNew(instr.F64_ADD), instr.MustNew(instr.RETURN)).MustBuild()
			return program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.I32_CONST, 4), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
				program.WithConstants(caller, leaf))
		}
		calls := func(prog *program.Program) int {
			n := 0
			instr.ForEach(prog.Constants[0].(*types.Function).Code, func(_ int, inst instr.Instruction) bool {
				if inst.Opcode() == instr.CALL {
					n++
				}
				return true
			})
			return n
		}

		for name, tc := range map[string]struct {
			divisor instr.Instruction
			calls   int
		}{
			"a constant nonzero divisor": {divisor: instr.MustNew(instr.I32_CONST, 2), calls: 0},
			"a divisor that may be zero": {divisor: instr.MustNew(instr.LOCAL_GET, 1), calls: 2},
			"a constant zero divisor":    {divisor: instr.MustNew(instr.I32_CONST, 0), calls: 2},
		} {
			prog := pair(tc.divisor)
			require.NoError(t, program.Verify(prog), name)
			want, wantErr := executionResult(t, prog, interp.WithThreshold(-1))

			plain := duplicateConstants(prog)
			_, err := transform.NewSSAPass(optimized, false).Run(pass.NewAnalysisManager(), plain)
			require.NoError(t, err, name)
			require.Equal(t, 2, calls(plain), name)

			got := duplicateConstants(prog)
			_, err = transform.NewSSAPass(optimized, true).Run(pass.NewAnalysisManager(), got)
			require.NoError(t, err, name)
			require.NoError(t, program.Verify(got), name)
			require.Equal(t, tc.calls, calls(got), name)
			for _, opts := range [][]interp.Option{{interp.WithThreshold(-1)}, nil} {
				values, message := executionResult(t, got, opts...)
				// A trap names its instruction offsets, which the rewrite moves.
				require.Equal(t, strings.SplitN(wantErr, ":", 2)[0], strings.SplitN(message, ":", 2)[0], name)
				if wantErr == "" {
					require.Equal(t, want, values, name)
				}
			}
		}
	})

	t.Run("inlines the callee as it was before a rejected rewrite", func(t *testing.T) {
		leaf := types.NewFunctionBuilder(&types.FunctionType{
			Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)).MustBuild()
		caller := types.NewFunctionBuilder(&types.FunctionType{
			Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL), instr.MustNew(instr.RETURN)).MustBuild()
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 4), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL)},
			program.WithConstants(leaf, caller))
		require.NoError(t, program.Verify(prog))
		want, wantErr := executionResult(t, prog, interp.WithThreshold(-1))
		leafBefore := leaf.Code

		// The third function rewritten is the leaf's caller; the leaf is the second, and its
		// integer addition becomes a float one, which the emitted code cannot verify.
		calls := 0
		sabotage := pass.NewPipeline[*ssa.Function]()
		sabotage.Add(run[*ssa.Function, pass.Preserved](func(_ *pass.AnalysisManager, f *ssa.Function) (pass.Preserved, error) {
			calls++
			if calls != 2 {
				return pass.All, nil
			}
			for id := range f.Len() {
				for i, operation := range f.Block(id).Operations {
					if operation.Op == ssa.OpExec && operation.Code == instr.I32_ADD {
						f.Block(id).Operations[i].Code = instr.F64_ADD
					}
				}
			}
			return pass.None, nil
		}))
		_, err := transform.NewSSAPass(sabotage, true).Run(pass.NewAnalysisManager(), prog)
		require.NoError(t, err)
		require.NoError(t, program.Verify(prog))
		require.Equal(t, leafBefore, leaf.Code)
		require.NotContains(t, instr.Format(caller.Code), "call")
		values, message := executionResult(t, prog, interp.WithThreshold(-1))
		require.Equal(t, wantErr, message)
		require.Equal(t, want, values)
	})

	t.Run("lays out a loop so its hot path takes no unconditional branch but the back edge", func(t *testing.T) {
		optimized := pass.NewPipeline[*ssa.Function]()
		optimized.Add(transform.O3()...)
		f64 := types.TypeF64()
		fn := types.NewFunctionBuilder(&types.FunctionType{
			Params:  []types.Type{f64, f64, types.TypeI32()},
			Returns: []types.Type{types.TypeI32()}}).Locals(f64, f64, types.TypeI32(), f64, f64, f64, f64)
		head, escaped, done := fn.Label(), fn.Label(), fn.Label()
		fn.Append(instr.MustNew(instr.F64_CONST, 0), instr.MustNew(instr.LOCAL_SET, 3),
			instr.MustNew(instr.F64_CONST, 0), instr.MustNew(instr.LOCAL_SET, 4),
			instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 5))
		fn.Bind(head).Append(instr.MustNew(instr.LOCAL_GET, 5), instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_GE_S))
		fn.BrIf(done)
		fn.Append(
			instr.MustNew(instr.LOCAL_GET, 3), instr.MustNew(instr.LOCAL_GET, 3), instr.MustNew(instr.F64_MUL), instr.MustNew(instr.LOCAL_SET, 6),
			instr.MustNew(instr.LOCAL_GET, 4), instr.MustNew(instr.LOCAL_GET, 4), instr.MustNew(instr.F64_MUL), instr.MustNew(instr.LOCAL_SET, 7),
			instr.MustNew(instr.LOCAL_GET, 6), instr.MustNew(instr.LOCAL_GET, 7), instr.MustNew(instr.F64_ADD),
			instr.MustNew(instr.F64_CONST, math.Float64bits(4)), instr.MustNew(instr.F64_GT))
		fn.BrIf(escaped)
		fn.Append(
			instr.MustNew(instr.LOCAL_GET, 6), instr.MustNew(instr.LOCAL_GET, 7), instr.MustNew(instr.F64_SUB), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.F64_ADD), instr.MustNew(instr.LOCAL_SET, 8),
			instr.MustNew(instr.F64_CONST, math.Float64bits(2)), instr.MustNew(instr.LOCAL_GET, 3), instr.MustNew(instr.F64_MUL), instr.MustNew(instr.LOCAL_GET, 4), instr.MustNew(instr.F64_MUL),
			instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.F64_ADD), instr.MustNew(instr.LOCAL_SET, 9),
			instr.MustNew(instr.LOCAL_GET, 8), instr.MustNew(instr.LOCAL_SET, 3), instr.MustNew(instr.LOCAL_GET, 9), instr.MustNew(instr.LOCAL_SET, 4),
			instr.MustNew(instr.LOCAL_GET, 5), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 5))
		fn.Br(head)
		fn.Bind(escaped).Append(instr.MustNew(instr.LOCAL_GET, 5), instr.MustNew(instr.RETURN))
		fn.Bind(done).Append(instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.RETURN))
		escape := fn.MustBuild()
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(-0.75)), instr.MustNew(instr.F64_CONST, math.Float64bits(0.1)), instr.MustNew(instr.I32_CONST, 50),
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
			program.WithConstants(escape))
		require.NoError(t, program.Verify(prog))
		want, wantErr := executionResult(t, prog, interp.WithThreshold(-1))

		got := duplicateConstants(prog)
		_, err := transform.NewSSAPass(optimized, false).Run(pass.NewAnalysisManager(), got)
		require.NoError(t, err)
		require.NoError(t, program.Verify(got))
		code := instr.Unmarshal(got.Constants[0].(*types.Function).Code)

		jumps := 0
		for _, in := range code {
			if in.Opcode() == instr.BR {
				jumps++
			}
		}
		require.Equal(t, 1, jumps, instr.Format(got.Constants[0].(*types.Function).Code))
		// The counter's test has an inverse and its second edge leaves the loop, so the body falls through.
		require.Regexp(t, `i32\.ge_s\n\d+:\tbr_if`, instr.Format(got.Constants[0].(*types.Function).Code))
		for _, opts := range [][]interp.Option{{interp.WithThreshold(-1)}, nil} {
			values, message := executionResult(t, got, opts...)
			require.Equal(t, wantErr, message)
			require.Equal(t, want, values)
		}
	})

	{
		optimized := pass.NewPipeline[*ssa.Function]()
		optimized.Add(transform.O3()...)
		i32 := types.TypeI32()
		const counter, first, second = 1, 2, 3
		build := func(update ...instr.Instruction) *types.Function {
			fn := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{i32}, Returns: []types.Type{i32}}).Locals(i32, i32, i32)
			head, done := fn.Label(), fn.Label()
			fn.Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, counter),
				instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.LOCAL_SET, first),
				instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.LOCAL_SET, second))
			fn.Bind(head).Append(instr.MustNew(instr.LOCAL_GET, counter), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_GE_S))
			fn.BrIf(done)
			fn.Append(instr.MustNew(instr.LOCAL_GET, counter), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, counter))
			fn.Append(update...)
			fn.Br(head)
			fn.Bind(done).Append(instr.MustNew(instr.LOCAL_GET, first), instr.MustNew(instr.I32_CONST, 100), instr.MustNew(instr.I32_MUL),
				instr.MustNew(instr.LOCAL_GET, second), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN))
			return fn.MustBuild()
		}
		adjacent := func(f *types.Function, op instr.Opcode) bool {
			code := instr.Unmarshal(f.Code)
			for i := 1; i < len(code); i++ {
				if code[i-1].Opcode() == op && code[i].Opcode() == instr.LOCAL_SET {
					return true
				}
			}
			return false
		}
		get := func(slot uint64) instr.Instruction { return instr.MustNew(instr.LOCAL_GET, slot) }
		set := func(slot uint64) instr.Instruction { return instr.MustNew(instr.LOCAL_SET, slot) }
		plus := func(n uint64) []instr.Instruction {
			return []instr.Instruction{instr.MustNew(instr.I32_CONST, n), instr.MustNew(instr.I32_ADD)}
		}

		for _, tc := range []struct {
			name   string
			update []instr.Instruction
			early  []instr.Opcode
		}{
			{
				name: "independent updates",
				update: append(append(append([]instr.Instruction{get(first)}, plus(3)...), set(first), get(second), instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.I32_SUB)),
					set(second)),
				early: []instr.Opcode{instr.I32_ADD, instr.I32_SUB},
			},
			{
				name:   "a later value reads the first one's old value",
				update: append(append([]instr.Instruction{get(first)}, plus(3)...), get(first), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_MUL), set(second), set(first)),
			},
			{
				name:   "the jump passes the first one's old value to the second",
				update: append(append([]instr.Instruction{get(second)}, plus(1)...), get(first), set(second), set(first)),
			},
			{
				name:   "the jump passes the first one's old value on after summing",
				update: []instr.Instruction{get(first), get(second), instr.MustNew(instr.I32_ADD), get(first), set(second), set(first)},
			},
		} {
			t.Run("stores a loop value as soon as it is computed unless a later reader needs its local: "+tc.name, func(t *testing.T) {
				f := build(tc.update...)
				prog := program.New([]instr.Instruction{
					instr.MustNew(instr.I32_CONST, 4), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
					program.WithConstants(f))
				require.NoError(t, program.Verify(prog))
				want, wantErr := executionResult(t, prog, interp.WithThreshold(-1))

				got := duplicateConstants(prog)
				_, err := transform.NewSSAPass(optimized, false).Run(pass.NewAnalysisManager(), got)
				require.NoError(t, err)
				require.NoError(t, program.Verify(got))
				out := got.Constants[0].(*types.Function)
				for _, op := range tc.early {
					require.True(t, adjacent(out, op), instr.Format(out.Code))
				}
				for _, opts := range [][]interp.Option{{interp.WithThreshold(-1)}, nil} {
					values, message := executionResult(t, got, opts...)
					require.Equal(t, wantErr, message)
					require.Equal(t, want, values, instr.Format(out.Code))
				}
			})
		}
	}

	t.Run("rewrites a function that walks a map and keeps its walker steps", func(t *testing.T) {
		optimized := pass.NewPipeline[*ssa.Function]()
		optimized.Add(transform.O3()...)
		i32 := types.TypeI32()
		mapType := types.NewMapType(i32, i32)
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{i32}}}
		// iterate sums key*(2*3) over the keys of its map.
		iterate := &types.Function{
			Typ:    &types.FunctionType{Params: []types.Type{mapType}, Returns: []types.Type{i32}},
			Locals: []types.Type{i32},
			Code: assemble(t, func(b *instr.Builder) {
				loop, got, done := b.Label(), b.Label(), b.Label()
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_ITER, 0)
				b.Bind(loop).Resume([]uint64{0}, got).Br(done)
				b.Bind(got).Emit(instr.SWAP).Emit(instr.I32_CONST, 2).Emit(instr.I32_CONST, 3).Emit(instr.I32_MUL).Emit(instr.I32_MUL)
				b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(loop)
				b.Bind(done).Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
			})}
		root := instr.NewBuilder()
		for k := range 3 {
			root.Emit(instr.I32_CONST, uint64(k+1)).Emit(instr.I32_CONST, uint64(10*(k+1)))
		}
		root.Emit(instr.I32_CONST, 3).Emit(instr.MAP_NEW, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		code, err := root.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithConstants(iterate), program.WithTypes(mapType), program.WithTags(yield))
		require.NoError(t, program.Verify(prog))
		want, wantErr := executionResult(t, prog, interp.WithThreshold(-1))
		require.Equal(t, []types.Value{types.I32(36)}, want)

		got := duplicateConstants(prog)
		_, err = transform.NewSSAPass(optimized, false).Run(pass.NewAnalysisManager(), got)
		require.NoError(t, err)
		require.NoError(t, program.Verify(got))
		out := got.Constants[0].(*types.Function)
		var muls int
		var steps []instr.Instruction
		instr.ForEach(out.Code, func(_ int, inst instr.Instruction) bool {
			switch inst.Opcode() {
			case instr.I32_MUL:
				muls++
			case instr.MAP_ITER, instr.RESUME:
				steps = append(steps, inst)
			}
			return true
		})
		require.Equal(t, 1, muls, "2*3 folds: %s", instr.Format(out.Code))
		require.Len(t, steps, 2, instr.Format(out.Code))
		require.Equal(t, []uint64{0}, steps[0].Operands(), "the walker keeps its tag")
		require.Equal(t, []uint64{1, 0, 1}, steps[1].Operands()[:3], "the step names the walker's tag in its one clause")
		for _, opts := range [][]interp.Option{{interp.WithThreshold(-1)}, nil} {
			values, message := executionResult(t, got, opts...)
			require.Equal(t, wantErr, message)
			require.Equal(t, want, values, instr.Format(out.Code))
		}
	})

	t.Run("rewrites a function that walks a map twice in disjoint loops", func(t *testing.T) {
		optimized := pass.NewPipeline[*ssa.Function]()
		optimized.Add(transform.O3()...)
		i32 := types.TypeI32()
		mapType := types.NewMapType(i32, i32)
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{i32}}}
		// iterate sums key*(2*3) over the keys of its map, twice.
		iterate := &types.Function{
			Typ:    &types.FunctionType{Params: []types.Type{mapType}, Returns: []types.Type{i32}},
			Locals: []types.Type{i32},
			Code: assemble(t, func(b *instr.Builder) {
				for range 2 {
					loop, got, done := b.Label(), b.Label(), b.Label()
					b.Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_ITER, 0)
					b.Bind(loop).Resume([]uint64{0}, got).Br(done)
					b.Bind(got).Emit(instr.SWAP).Emit(instr.I32_CONST, 2).Emit(instr.I32_CONST, 3).Emit(instr.I32_MUL).Emit(instr.I32_MUL)
					b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(loop)
					b.Bind(done)
				}
				b.Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
			})}
		root := instr.NewBuilder()
		for k := range 3 {
			root.Emit(instr.I32_CONST, uint64(k+1)).Emit(instr.I32_CONST, uint64(10*(k+1)))
		}
		root.Emit(instr.I32_CONST, 3).Emit(instr.MAP_NEW, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		code, err := root.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithConstants(iterate), program.WithTypes(mapType), program.WithTags(yield))
		require.NoError(t, program.Verify(prog))
		want, wantErr := executionResult(t, prog, interp.WithThreshold(-1))
		require.Equal(t, []types.Value{types.I32(72)}, want)

		got := duplicateConstants(prog)
		_, err = transform.NewSSAPass(optimized, false).Run(pass.NewAnalysisManager(), got)
		require.NoError(t, err)
		require.NoError(t, program.Verify(got))
		out := got.Constants[0].(*types.Function)
		var muls int
		instr.ForEach(out.Code, func(_ int, inst instr.Instruction) bool {
			if inst.Opcode() == instr.I32_MUL {
				muls++
			}
			return true
		})
		require.Equal(t, 2, muls, "2*3 folds in each loop: %s", instr.Format(out.Code))
		for _, opts := range [][]interp.Option{{interp.WithThreshold(-1)}, nil} {
			values, message := executionResult(t, got, opts...)
			require.Equal(t, wantErr, message)
			require.Equal(t, want, values, instr.Format(out.Code))
		}
	})

	t.Run("rewrites a function with a trap arm and ends the arm at its trap", func(t *testing.T) {
		optimized := pass.NewPipeline[*ssa.Function]()
		optimized.Add(transform.O3()...)
		i32 := types.TypeI32()
		for _, trap := range []instr.Opcode{instr.THROW, instr.UNREACHABLE} {
			// guard returns its param times 2*3, or traps on a negative one
			// with an i32 left beneath the trap.
			guard := &types.Function{
				Typ: &types.FunctionType{Params: []types.Type{i32}, Returns: []types.Type{i32}},
				Code: assemble(t, func(b *instr.Builder) {
					fail := b.Label()
					b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.I32_LT_S).BrIf(fail)
					b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 2).Emit(instr.I32_CONST, 3).Emit(instr.I32_MUL).Emit(instr.I32_MUL).Emit(instr.RETURN)
					b.Bind(fail).Emit(instr.I32_CONST, 1)
					if trap == instr.THROW {
						b.Emit(instr.REF_NULL)
					}
					b.Emit(trap)
				})}
			root := instr.NewBuilder()
			root.Emit(instr.I32_CONST, 7).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
			code, err := root.Assemble()
			require.NoError(t, err)
			prog := program.New(code, program.WithConstants(guard))
			require.NoError(t, program.Verify(prog))
			want, wantErr := executionResult(t, prog, interp.WithThreshold(-1))
			require.Equal(t, []types.Value{types.I32(42)}, want)

			got := duplicateConstants(prog)
			_, err = transform.NewSSAPass(optimized, false).Run(pass.NewAnalysisManager(), got)
			require.NoError(t, err)
			require.NoError(t, program.Verify(got))
			out := got.Constants[0].(*types.Function)
			var muls, returns int
			instr.ForEach(out.Code, func(_ int, inst instr.Instruction) bool {
				switch inst.Opcode() {
				case instr.I32_MUL:
					muls++
				case instr.RETURN:
					returns++
				}
				return true
			})
			require.Equal(t, 1, muls, "%s: 2*3 folds: %s", trap, instr.Format(out.Code))
			require.Equal(t, 1, returns, "%s: nothing follows the trap: %s", trap, instr.Format(out.Code))
			values, message := executionResult(t, got, interp.WithThreshold(-1))
			require.Equal(t, wantErr, message)
			require.Equal(t, want, values)
		}
	})

	t.Run("declines a function with a continuation operation other than a walker step", func(t *testing.T) {
		optimized := pass.NewPipeline[*ssa.Function]()
		optimized.Add(transform.O3()...)
		i32 := types.TypeI32()
		unit := types.NewContinuationType(&types.FunctionType{})
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{i32}}}
		// Each body returns 2*3, which a rewrite would fold.
		for name, tc := range map[string]struct {
			params []types.Type
			body   func(b *instr.Builder)
		}{
			"a suspend": {nil, func(b *instr.Builder) {
				b.Emit(instr.I32_CONST, 1).Emit(instr.SUSPEND, 0)
			}},
			"a resume of a continuation no walker made": {[]types.Type{unit}, func(b *instr.Builder) {
				got, done := b.Label(), b.Label()
				b.Emit(instr.LOCAL_GET, 0).Resume([]uint64{0}, got).Br(done)
				b.Bind(got).Emit(instr.DROP).Emit(instr.DROP)
				b.Bind(done)
			}},
			"a walker step with no element": {[]types.Type{types.TypeAny()}, func(b *instr.Builder) {
				loop, got, done := b.Label(), b.Label(), b.Label()
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_ITER, 1)
				b.Bind(loop).Resume([]uint64{1}, got).Br(done)
				b.Bind(got).Br(loop)
				b.Bind(done)
			}},
			"a resume_throw": {[]types.Type{unit}, func(b *instr.Builder) {
				got, done := b.Label(), b.Label()
				b.Emit(instr.REF_NULL).Emit(instr.LOCAL_GET, 0).ResumeThrow([]uint64{0}, got).Br(done)
				b.Bind(got).Emit(instr.DROP).Emit(instr.DROP)
				b.Bind(done)
			}},
		} {
			fn := &types.Function{
				Typ: &types.FunctionType{Params: tc.params, Returns: []types.Type{i32}},
				Code: assemble(t, func(b *instr.Builder) {
					tc.body(b)
					b.Emit(instr.I32_CONST, 2).Emit(instr.I32_CONST, 3).Emit(instr.I32_MUL).Emit(instr.RETURN)
				})}
			prog := program.New(nil, program.WithConstants(fn), program.WithTags(yield, &types.Tag{Name: "none", Type: &types.FunctionType{}}))
			require.NoError(t, program.Verify(prog), name)

			got := duplicateConstants(prog)
			_, err := transform.NewSSAPass(optimized, false).Run(pass.NewAnalysisManager(), got)
			require.NoError(t, err, name)
			require.Equal(t, fn.Code, got.Constants[0].(*types.Function).Code, name)
		}
	})
}

func (r run[U, R]) Run(m *pass.AnalysisManager, unit U) (R, error) {
	return r(m, unit)
}

func generatedProgram(t *testing.T, random *rand.Rand) *program.Program {
	t.Helper()

	i32 := func() instr.Instruction {
		return []instr.Instruction{
			instr.MustNew(instr.I32_CONST, uint64(random.Intn(4))),
			instr.MustNew(instr.LOCAL_GET, 0),
			instr.MustNew(instr.GLOBAL_GET, 0),
			instr.MustNew(instr.CONST_GET, 2)}[random.Intn(4)]
	}
	ref := func() instr.Instruction {
		return []instr.Instruction{
			instr.MustNew(instr.REF_NULL),
			instr.MustNew(instr.LOCAL_GET, 1),
			instr.MustNew(instr.GLOBAL_GET, 1),
			instr.MustNew(instr.CONST_GET, 3)}[random.Intn(4)]
	}
	array := func() instr.Instruction { return instr.MustNew(instr.CONST_GET, 1) }
	phrases := []func() []instr.Instruction{
		func() []instr.Instruction { return []instr.Instruction{instr.MustNew(instr.NOP)} },
		func() []instr.Instruction { return []instr.Instruction{i32(), instr.MustNew(instr.LOCAL_SET, 0)} },
		func() []instr.Instruction {
			return []instr.Instruction{i32(), instr.MustNew(instr.LOCAL_TEE, 0), instr.MustNew(instr.DROP)}
		},
		func() []instr.Instruction { return []instr.Instruction{i32(), instr.MustNew(instr.GLOBAL_SET, 0)} },
		func() []instr.Instruction { return []instr.Instruction{ref(), instr.MustNew(instr.LOCAL_SET, 1)} },
		func() []instr.Instruction { return []instr.Instruction{ref(), instr.MustNew(instr.DROP)} },
		func() []instr.Instruction {
			return []instr.Instruction{i32(), i32(), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 0)}
		},
		func() []instr.Instruction {
			return []instr.Instruction{i32(), i32(), instr.MustNew(instr.I32_MUL), instr.MustNew(instr.DROP)}
		},
		func() []instr.Instruction {
			return []instr.Instruction{i32(), i32(), instr.MustNew(instr.I32_LT_S), instr.MustNew(instr.DROP)}
		},
		func() []instr.Instruction {
			return []instr.Instruction{i32(), instr.MustNew(instr.DUP), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 0)}
		},
		func() []instr.Instruction {
			return []instr.Instruction{i32(), i32(), instr.MustNew(instr.SWAP), instr.MustNew(instr.I32_SUB), instr.MustNew(instr.DROP)}
		},
		func() []instr.Instruction {
			return []instr.Instruction{i32(), i32(), i32(), instr.MustNew(instr.SELECT), instr.MustNew(instr.DROP)}
		},
		func() []instr.Instruction {
			return []instr.Instruction{array(), instr.MustNew(instr.ARRAY_LEN), instr.MustNew(instr.DROP)}
		},
		func() []instr.Instruction {
			return []instr.Instruction{array(), instr.MustNew(instr.I32_CONST, uint64(random.Intn(3))), instr.MustNew(instr.ARRAY_GET), instr.MustNew(instr.DROP)}
		},
		func() []instr.Instruction {
			return []instr.Instruction{array(), instr.MustNew(instr.I32_CONST, uint64(random.Intn(3))), i32(), instr.MustNew(instr.ARRAY_SET)}
		},
		func() []instr.Instruction {
			return []instr.Instruction{ref(), instr.MustNew(instr.REF_IS_NULL), instr.MustNew(instr.DROP)}
		},
		func() []instr.Instruction {
			return []instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL), instr.MustNew(instr.DROP)}
		},
		func() []instr.Instruction {
			return []instr.Instruction{instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0), instr.MustNew(instr.DROP)}
		},
		func() []instr.Instruction { return []instr.Instruction{instr.MustNew(instr.BR, 0)} },
		func() []instr.Instruction { return []instr.Instruction{i32(), instr.MustNew(instr.BR_IF, 0)} }}

	type branch struct {
		at    int
		after int
	}
	var code []instr.Instruction
	var bounds []int
	var branches []branch
	width := 0
	for n := 2 + random.Intn(9); len(bounds) < n; {
		bounds = append(bounds, width)
		for _, inst := range phrases[random.Intn(len(phrases))]() {
			if op := inst.Opcode(); op == instr.BR || op == instr.BR_IF {
				branches = append(branches, branch{at: len(code), after: len(bounds)})
			}
			code = append(code, inst)
			width += inst.Width()
		}
	}
	bounds = append(bounds, width)
	code = append(code, instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.RETURN))

	offsets := make([]int, len(code))
	at := 0
	for i, inst := range code {
		offsets[i] = at
		at += inst.Width()
	}
	for _, b := range branches {
		target := bounds[b.after+random.Intn(len(bounds)-b.after)]
		code[b.at].SetOperand(0, uint64(uint16(int16(target-offsets[b.at]-code[b.at].Width()))))
	}

	body := &types.Function{
		Typ:    &types.FunctionType{Returns: []types.Type{types.TypeI32()}},
		Locals: []types.Type{types.TypeI32(), types.TypeAny()},
		Code:   instr.Marshal(code)}
	leaf := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
		Append(instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN)).MustBuild()

	return program.New(
		[]instr.Instruction{instr.MustNew(instr.CONST_GET, 4), instr.MustNew(instr.CALL)},
		program.WithConstants(leaf, types.TypedArray[int32]{1, 2, 3}, types.I32(7), types.String("ab"), body),
		program.WithGlobals(types.TypeI32(), types.TypeAny()),
		program.WithTypes(types.NewArrayType(types.TypeI32())))
}

func executionResult(t *testing.T, input *program.Program, opts ...interp.Option) ([]types.Value, string) {
	t.Helper()

	vm := interp.MustNew(input, opts...)
	defer vm.Close()

	message := ""
	if err := vm.Run(context.Background()); err != nil {
		message = err.Error()
	}
	var values []types.Value
	for vm.Len() > 0 {
		value, err := vm.Pop()
		require.NoError(t, err)
		values = append(values, value)
	}
	return values, message
}
