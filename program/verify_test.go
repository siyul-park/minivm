package program_test

import (
	"math"
	"testing"

	"github.com/siyul-park/minivm/instr"
	program "github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

// arrayLiteral is the literal of an array of typ holding words.
func arrayLiteral(typ *types.ArrayType, words ...types.Boxed) *types.ArrayLiteral {
	return &types.ArrayLiteral{Typ: typ, Elems: values(words)}
}

// structLiteral is the literal of a struct of typ holding words.

func values(words []types.Boxed) []types.Value {
	out := make([]types.Value, len(words))
	for i, w := range words {
		out[i] = types.Unbox(w)
	}
	return out
}

func TestVerify(t *testing.T) {
	// Wraps fn as the sole constant of a top-level NOP program.
	withFunction := func(fn *types.Function) *program.Program {
		return program.New([]instr.Instruction{instr.MustNew(instr.NOP)}, program.WithConstants(fn))
	}
	// Assembles a program through the label-based builder.
	assemble := func(emit func(b *program.Builder)) *program.Program {
		b := program.NewBuilder()
		emit(b)
		prog, err := b.Build()
		require.NoError(t, err)
		return prog
	}
	// Declares a function by its signature alone.
	decl := func(typ *types.FunctionType) *types.Function {
		return &types.Function{Typ: typ}
	}
	// Attaches import and export tables to prog.
	with := func(prog *program.Program, imports, exports []program.Symbol) *program.Program {
		prog.Imports, prog.Exports = imports, exports
		return prog
	}
	// Builds the if/else merge skeleton; the else arm pushes extra before the merge.
	merge := func(extra ...uint64) *program.Program {
		return assemble(func(b *program.Builder) {
			els, end := b.Label(), b.Label()
			b.Emit(instr.I32_CONST, 0)
			b.BrIf(els)
			b.Emit(instr.I32_CONST, 1)
			b.Br(end)
			b.Bind(els)
			b.Emit(instr.I32_CONST, 2)
			for _, v := range extra {
				b.Emit(instr.I32_CONST, v)
			}
			b.Bind(end)
			b.Emit(instr.DROP)
		})
	}
	// Builds a generator loop: a continuation over a function that suspends once
	// on yield(i64), resumed in a loop. body runs at the yield label, entered
	// with [i64 cont] on the stack, and must leave [cont] for the loop to rejoin.
	yieldLoop := func(body func(b *program.Builder)) *program.Program {
		return assemble(func(b *program.Builder) {
			gen := types.NewFunction(nil, nil, []instr.Instruction{
				instr.MustNew(instr.I64_CONST, 1), instr.MustNew(instr.SUSPEND, 0), instr.MustNew(instr.RETURN),
			})
			tag := b.Tag(&types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI64()}}})
			loop, yield, done := b.Label(), b.Label(), b.Label()
			b.ConstGet(gen).Emit(instr.CONT_NEW)
			b.Bind(loop).Resume([]uint64{uint64(tag)}, yield).Br(done)
			b.Bind(yield)
			body(b)
			b.Br(loop).Bind(done)
		})
	}
	// Walks a local of the container type with an iteration tag of the given shape.
	iterate := func(op instr.Opcode, container types.Type, params, returns []types.Type) *program.Program {
		return assemble(func(b *program.Builder) {
			tag := b.Tag(&types.Tag{Type: &types.FunctionType{Params: params, Returns: returns}})
			b.Locals(container).Emit(instr.LOCAL_GET, 0).Emit(op, uint64(tag)).Emit(instr.DROP)
		})
	}
	// A CALL through a reference of unknown signature cannot be typed; an
	// I32_ADD on an empty stack is refused.
	untypable := func(b *program.Builder) { b.Emit(instr.REF_NULL).Emit(instr.CALL) }
	bad := func(b *program.Builder) { b.Emit(instr.I32_ADD) }
	f32 := instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(1)))

	// Builds a closure over a function with the captures, from what push leaves.
	closure := func(captures []types.Type, push func(b *program.Builder)) *program.Program {
		fn := types.NewFunctionBuilder(&types.FunctionType{}).Captures(captures...).Append(instr.MustNew(instr.RETURN)).MustBuild()
		return assemble(func(b *program.Builder) {
			push(b)
			b.ConstGet(fn).Emit(instr.CLOSURE_NEW)
		})
	}
	// Builds a closure over whichever of two functions the branch leaves; the
	// i32 it captures fits either.
	either := func() *program.Program {
		first := types.NewFunctionBuilder(&types.FunctionType{}).Captures(types.TypeI32()).Append(instr.MustNew(instr.RETURN)).MustBuild()
		second := types.NewFunctionBuilder(&types.FunctionType{}).Captures(types.TypeAny()).Append(instr.MustNew(instr.RETURN)).MustBuild()
		return assemble(func(b *program.Builder) {
			other, join := b.Label(), b.Label()
			b.Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 0).BrIf(other)
			b.ConstGet(first).Br(join)
			b.Bind(other)
			b.ConstGet(second)
			b.Bind(join)
			b.Emit(instr.CLOSURE_NEW)
		})
	}

	// Builds a program that leaves what operand emits in local 0 of type local.
	store := func(op instr.Opcode, local types.Type, operand func(b *program.Builder)) *program.Program {
		return assemble(func(b *program.Builder) {
			b.Locals(local)
			operand(b)
			b.Emit(op, 0)
		})
	}
	// Leaves a value of unknown type: an element of an []any.
	unknown := func(b *program.Builder) {
		typ := b.Type(types.NewArrayType(types.TypeAny()))
		b.Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW_DEFAULT, uint64(typ)).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET)
	}
	wrong := func(b *program.Builder) { b.Emit(instr.F32_CONST, uint64(math.Float32bits(1))) }
	narrow := func(b *program.Builder) { b.Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_EQ) }
	wide := func(b *program.Builder) { b.Emit(instr.I64_CONST, 1) }
	i32s := []types.Type{types.TypeI32()}
	// A function of the results whose body is emit.
	function := func(params, returns []types.Type, emit func(b *types.FunctionBuilder)) *types.Function {
		b := types.NewFunctionBuilder(&types.FunctionType{Params: params, Returns: returns})
		emit(b)
		return b.MustBuild()
	}
	// Calls a function of one i32 param with what arg leaves.
	invoke := func(op instr.Opcode, arg func(b *program.Builder)) *program.Program {
		fn := function(i32s, nil, func(b *types.FunctionBuilder) { b.Emit(instr.RETURN) })
		return assemble(func(b *program.Builder) {
			arg(b)
			b.ConstGet(fn).Emit(op)
		})
	}
	// Returns what result leaves from a function that declares an i32.
	returning := func(result func(b *program.Builder)) *program.Program {
		body := program.NewBuilder()
		result(body)
		body.Emit(instr.RETURN)
		prog, err := body.Build()
		require.NoError(t, err)
		return program.New(nil, program.WithConstants(types.NewFunction(&types.FunctionType{Returns: i32s}, nil, instr.Unmarshal(prog.Code))), program.WithTypes(prog.Types...))
	}
	// Tail calls a function of the given results from one that declares an i32.
	tailing := func(returns []types.Type) *program.Program {
		callee := function(nil, returns, func(b *types.FunctionBuilder) { b.Emit(instr.UNREACHABLE) })
		caller := function(nil, i32s, func(b *types.FunctionBuilder) { b.Emit(instr.CONST_GET, 0).Emit(instr.RETURN_CALL) })
		return program.New(nil, program.WithConstants(callee, caller))
	}
	// Resumes a continuation over a function of one i32 param with what arg leaves.
	resume := func(arg func(b *program.Builder)) *program.Program {
		fn := function(i32s, nil, func(b *types.FunctionBuilder) { b.Emit(instr.RETURN) })
		return assemble(func(b *program.Builder) {
			arg(b)
			b.ConstGet(fn).Emit(instr.CONT_NEW).Resume(nil)
		})
	}
	// Suspends on a tag of one i32 param with what arg leaves.
	suspend := func(arg func(b *program.Builder)) *program.Program {
		return assemble(func(b *program.Builder) {
			tag := b.Tag(&types.Tag{Type: &types.FunctionType{Params: i32s}})
			arg(b)
			b.Emit(instr.SUSPEND, uint64(tag))
		})
	}
	// Builds a struct of one i32 field from what arg leaves.
	structure := func(arg func(b *program.Builder)) *program.Program {
		return assemble(func(b *program.Builder) {
			typ := b.Type(types.NewStructType(types.NewStructField(types.TypeI32())))
			arg(b)
			b.Emit(instr.STRUCT_NEW, uint64(typ))
		})
	}
	// Uses a new map[i32]i32 or []i32 as op does, with what key and value leave.
	container := func(typ types.Type, op instr.Opcode, operands ...func(b *program.Builder)) *program.Program {
		return assemble(func(b *program.Builder) {
			b.Locals(typ).Emit(instr.LOCAL_GET, 0)
			for _, operand := range operands {
				operand(b)
			}
			b.Emit(op)
		})
	}
	i32map := types.NewMapType(types.TypeI32(), types.TypeI32())

	tests := []struct {
		name     string
		prog     *program.Program
		wantErr  error
		wantSlot int // asserted only when positive
	}{
		{
			name: "valid/arithmetic",
			prog: program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 1),
				instr.MustNew(instr.I32_CONST, 2),
				instr.MustNew(instr.I32_ADD),
			}),
		},
		{
			// i8 and i1 share the i32 representation: an i8 param and an i1
			// comparison result both satisfy i32 operands.
			name: "valid/narrow int operands",
			prog: withFunction(types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI8()}, Returns: []types.Type{types.TypeI32()}}).
				Append(
					instr.MustNew(instr.LOCAL_GET, 0),
					instr.MustNew(instr.I32_CONST, 1),
					instr.MustNew(instr.I32_LT_S),
					instr.MustNew(instr.LOCAL_GET, 0),
					instr.MustNew(instr.I32_ADD),
					instr.MustNew(instr.RETURN),
				).MustBuild()),
		},
		{
			// Width-closed bitwise ops on a shared narrow kind keep that kind
			// (i8 & i8 -> i8); the result still satisfies an i32 operand, so
			// chaining another i32 op on it verifies.
			name: "valid/narrow bitwise operands",
			prog: withFunction(types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI8()}, Returns: []types.Type{types.TypeI32()}}).
				Append(
					instr.MustNew(instr.LOCAL_GET, 0),
					instr.MustNew(instr.LOCAL_GET, 0),
					instr.MustNew(instr.I32_AND),
					instr.MustNew(instr.I32_CONST, 1),
					instr.MustNew(instr.I32_OR),
					instr.MustNew(instr.RETURN),
				).MustBuild()),
		},
		{
			name: "calls/function returns",
			prog: withFunction(types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
				Append(instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN)).
				MustBuild()),
		},
		{
			// A raw literal: it needs a BR_IF with a hand-picked jump operand
			// landing past the function's last real instruction, which
			// FunctionBuilder cannot produce.
			name: "control/function branch to end",
			prog: withFunction(&types.Function{
				Typ: &types.FunctionType{},
				Code: instr.Marshal([]instr.Instruction{
					instr.MustNew(instr.I32_CONST, 1),
					instr.MustNew(instr.BR_IF, 0),
				}),
			}),
			wantErr: program.ErrInvalidJump,
		},
		{
			name: "control/function falls through",
			prog: withFunction(types.NewFunctionBuilder(&types.FunctionType{}).
				Append(instr.MustNew(instr.I32_CONST, 1)).
				MustBuild()),
			wantErr:  program.ErrFallThrough,
			wantSlot: 1,
		},
		{
			name: "control/function falls through a final br_if",
			prog: withFunction(func() *types.Function {
				b := types.NewFunctionBuilder(&types.FunctionType{})
				loop := b.Label()
				b.Bind(loop).Emit(instr.I32_CONST, 1).BrIf(loop)
				return b.MustBuild()
			}()),
			wantErr:  program.ErrFallThrough,
			wantSlot: 1,
		},
		{
			name: "calls/direct call",
			prog: program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 5),
				instr.MustNew(instr.CONST_GET, 0),
				instr.MustNew(instr.CALL),
			}, program.WithConstants(types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).
				Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.RETURN)).
				MustBuild())),
		},
		{
			name: "control/balanced merge",
			prog: merge(),
		},
		{
			name:    "stack/unbalanced merge",
			prog:    merge(3),
			wantErr: program.ErrStackMismatch,
		},
		{
			name: "control/loop fixpoint",
			prog: assemble(func(b *program.Builder) {
				loop := b.Label()
				b.Bind(loop)
				b.Emit(instr.I32_CONST, 1)
				b.BrIf(loop)
			}),
		},
		{
			name: "valid/top-level locals",
			prog: program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 7),
				instr.MustNew(instr.LOCAL_SET, 0),
				instr.MustNew(instr.LOCAL_GET, 0),
				instr.MustNew(instr.DROP),
			}, program.WithLocals(types.TypeI32())),
		},
		{
			name:    "bounds/top-level local",
			prog:    program.New([]instr.Instruction{instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.DROP)}),
			wantErr: program.ErrIndexOutOfRange,
		},
		{
			name:    "bounds/constant index",
			prog:    program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 5)}),
			wantErr: program.ErrIndexOutOfRange,
		},
		{
			name:    "bounds/local index",
			prog:    program.New([]instr.Instruction{instr.MustNew(instr.LOCAL_GET, 9)}),
			wantErr: program.ErrIndexOutOfRange,
		},
		{
			name:    "bounds/global index",
			prog:    program.New([]instr.Instruction{instr.MustNew(instr.GLOBAL_GET, 9)}, program.WithGlobals(types.TypeI32())),
			wantErr: program.ErrIndexOutOfRange,
		},
		{
			name:    "stack/underflow",
			prog:    program.New([]instr.Instruction{instr.MustNew(instr.I32_ADD)}),
			wantErr: program.ErrStackUnderflow,
		},
		{
			name: "valid/checked arithmetic",
			prog: program.New([]instr.Instruction{
				instr.MustNew(instr.I64_CONST, 1),
				instr.MustNew(instr.I64_CONST, 2),
				instr.MustNew(instr.I64_ADD_OVF_S),
				instr.MustNew(instr.BR_IF, 0),
				instr.MustNew(instr.I64_CONST, 3),
				instr.MustNew(instr.I64_ADD),
			}),
		},
		{
			name:    "stack/checked arithmetic underflow",
			prog:    program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_MUL_OVF_S)}),
			wantErr: program.ErrStackUnderflow,
		},
		{
			name:    "types/checked arithmetic operand mismatch",
			prog:    program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I64_SUB_OVF_S)}),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name: "valid/ref.is_null of an any slot holding a scalar",
			prog: program.New([]instr.Instruction{
				instr.MustNew(instr.F64_CONST, 0), instr.MustNew(instr.LOCAL_SET, 0),
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.REF_IS_NULL),
			}, program.WithLocals(types.TypeAny())),
		},
		{
			name:    "types/select on an i64",
			prog:    program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I64_CONST, 1), instr.MustNew(instr.SELECT)}),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name:    "types/ref.is_null of an i32",
			prog:    program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.REF_IS_NULL)}),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name:    "types/checked arithmetic result is i1",
			prog:    program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_ADD_OVF_S), instr.MustNew(instr.I64_CONST, 1), instr.MustNew(instr.I64_ADD)}),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name: "valid/array mutation",
			prog: program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 0),
				instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
				instr.MustNew(instr.DUP),
				instr.MustNew(instr.I32_CONST, 10),
				instr.MustNew(instr.ARRAY_APPEND),
				instr.MustNew(instr.DUP),
				instr.MustNew(instr.I32_CONST, 0),
				instr.MustNew(instr.ARRAY_DELETE),
				instr.MustNew(instr.I32_CONST, 0),
				instr.MustNew(instr.I32_CONST, 1),
				instr.MustNew(instr.ARRAY_SLICE),
				instr.MustNew(instr.DROP),
			}, program.WithTypes(types.NewArrayType(types.TypeI32()))),
		},
		{
			name: "stack/array.delete leaves nothing",
			prog: program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 1),
				instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
				instr.MustNew(instr.I32_CONST, 0),
				instr.MustNew(instr.ARRAY_DELETE),
				instr.MustNew(instr.DROP),
			}, program.WithTypes(types.NewArrayType(types.TypeI32()))),
			wantErr: program.ErrStackUnderflow,
		},
		{
			name:    "stack/array append underflow",
			prog:    program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_APPEND)}),
			wantErr: program.ErrStackUnderflow,
		},
		{
			name: "types/array.append of a value the declared element refuses",
			prog: program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 0),
				instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
				f32,
				instr.MustNew(instr.ARRAY_APPEND),
			}, program.WithTypes(types.NewArrayType(types.TypeI32()))),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name:    "stack/array delete underflow",
			prog:    program.New([]instr.Instruction{instr.MustNew(instr.ARRAY_DELETE)}),
			wantErr: program.ErrStackUnderflow,
		},
		{
			name:    "types/operand mismatch",
			prog:    program.New([]instr.Instruction{f32, instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_ADD)}),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name:    "types/global set mismatch",
			prog:    program.New([]instr.Instruction{f32, instr.MustNew(instr.GLOBAL_SET, 0)}, program.WithGlobals(types.TypeI32())),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name:    "types/global tee mismatch",
			prog:    program.New([]instr.Instruction{f32, instr.MustNew(instr.GLOBAL_TEE, 0)}, program.WithGlobals(types.TypeI32())),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name:    "structure/unknown opcode",
			prog:    &program.Program{Code: []byte{0xFE}},
			wantErr: instr.ErrUnknownOpcode,
		},
		{
			name:    "structure/truncated instruction",
			prog:    &program.Program{Code: []byte{byte(instr.I32_CONST), 0x01}},
			wantErr: program.ErrTruncated,
		},
		{
			name: "valid/global index",
			prog: program.New([]instr.Instruction{
				instr.MustNew(instr.GLOBAL_GET, 0),
				instr.MustNew(instr.DROP),
			}, program.WithGlobals(types.TypeI32())),
		},
		{
			name: "types/dynamic global accepts scalar",
			prog: program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 1),
				instr.MustNew(instr.GLOBAL_SET, 0),
			}, program.WithGlobals(types.TypeAny())),
		},
		{
			name: "types/global concrete ref mismatch",
			prog: program.New([]instr.Instruction{
				instr.MustNew(instr.CONST_GET, 0),
				instr.MustNew(instr.GLOBAL_SET, 0),
			}, program.WithConstants(types.TypedArray[float32]{1}), program.WithGlobals(types.NewArrayType(types.TypeI32()))),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name:    "control/invalid jump",
			prog:    program.New([]instr.Instruction{instr.MustNew(instr.BR, 100)}),
			wantErr: program.ErrInvalidJump,
		},
		{
			name: "control/branch table target inside instruction",
			prog: program.New([]instr.Instruction{
				instr.MustNew(instr.BR_TABLE, 0, 7),
				instr.MustNew(instr.I64_CONST, uint64(7)<<48),
			}),
			wantErr: program.ErrInvalidJump,
		},
		{
			name: "handlers/valid protected region",
			prog: assemble(func(b *program.Builder) {
				start, end, catch := b.Label(), b.Label(), b.Label()
				b.Bind(start)
				b.Emit(instr.I32_CONST, 1)
				b.Emit(instr.THROW)
				b.Bind(end)
				b.Bind(catch)
				b.Emit(instr.DROP)
				b.Try(start, end, catch, 0)
			}),
		},
		{
			name: "handlers/target off instruction boundary",
			prog: program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 1),
				instr.MustNew(instr.THROW),
			}, program.WithHandlers(instr.Handler{Start: 0, End: 5, Catch: 1})),
			wantErr: program.ErrHandlerTarget,
		},
		{
			name: "handlers/range out of bounds",
			prog: program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 1),
				instr.MustNew(instr.THROW),
			}, program.WithHandlers(instr.Handler{Start: 0, End: 99, Catch: 5})),
			wantErr: program.ErrHandlerRange,
		},
		{
			name: "positions/valid",
			prog: program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 1),
				instr.MustNew(instr.DROP),
			}, program.WithPositions(instr.Position{IP: 0, Source: 1}, instr.Position{IP: 5, Source: 0})),
		},
		{
			name: "positions/unsorted",
			prog: program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 1),
				instr.MustNew(instr.DROP),
			}, program.WithPositions(instr.Position{IP: 5, Source: 1}, instr.Position{IP: 0, Source: 2})),
			wantErr: program.ErrPosition,
		},
		{
			name: "positions/duplicate ip",
			prog: program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 1),
				instr.MustNew(instr.DROP),
			}, program.WithPositions(instr.Position{IP: 0, Source: 1}, instr.Position{IP: 0, Source: 2})),
			wantErr: program.ErrPosition,
		},
		{
			name: "positions/mid instruction",
			prog: program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 1),
				instr.MustNew(instr.DROP),
			}, program.WithPositions(instr.Position{IP: 1, Source: 1})),
			wantErr: program.ErrPosition,
		},
		{
			name: "positions/ip past code",
			prog: program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 1),
				instr.MustNew(instr.DROP),
			}, program.WithPositions(instr.Position{IP: 6, Source: 1})),
			wantErr: program.ErrPosition,
		},
		{
			name:    "positions/empty code",
			prog:    program.New(nil, program.WithPositions(instr.Position{IP: 0, Source: 1})),
			wantErr: program.ErrPosition,
		},
		{
			name: "positions/negative ip",
			prog: program.New([]instr.Instruction{instr.MustNew(instr.NOP)},
				program.WithPositions(instr.Position{IP: -1, Source: 1})),
			wantErr: program.ErrPosition,
		},
		{
			name: "positions/function mid instruction",
			prog: withFunction(&types.Function{
				Typ:       &types.FunctionType{},
				Code:      instr.Marshal([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.DROP), instr.MustNew(instr.RETURN)}),
				Positions: []instr.Position{{IP: 2, Source: 1}},
			}),
			wantErr:  program.ErrPosition,
			wantSlot: 1,
		},
		{
			name: "counts/array.new takes its count of elements",
			prog: assemble(func(b *program.Builder) {
				b.Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW, uint64(b.Type(types.TypeI32Array())), 2)
			}),
			wantErr: program.ErrStackUnderflow,
		},
		{
			name: "counts/array.new of no element at any height",
			prog: assemble(func(b *program.Builder) {
				b.Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW, uint64(b.Type(types.TypeI32Array())), 0).Emit(instr.DROP).Emit(instr.DROP)
			}),
		},
		{
			name: "counts/array.new leaves an array of its type",
			prog: assemble(func(b *program.Builder) {
				b.Globals(types.TypeI32())
				b.Emit(instr.ARRAY_NEW, uint64(b.Type(types.TypeI32Array())), 0).Emit(instr.GLOBAL_SET, 0)
			}),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name: "counts/map.new takes a key and a value per entry",
			prog: assemble(func(b *program.Builder) {
				typ := uint64(b.Type(types.NewMapType(types.TypeI32(), types.TypeI32())))
				b.Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 2).Emit(instr.MAP_NEW, typ, 2)
			}),
			wantErr: program.ErrStackUnderflow,
		},
		{
			name: "valid/a select of an any value and a reference stays any",
			prog: assemble(func(b *program.Builder) {
				ints, table := uint64(b.Type(types.TypeI32Array())), uint64(b.Type(types.NewMapType(types.TypeI32(), types.TypeI32())))
				b.Locals(types.TypeAny(), types.TypeI32())
				value := func() { b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_NULL).Emit(instr.LOCAL_GET, 1).Emit(instr.SELECT) }
				value()
				b.Emit(instr.ARRAY_NEW, ints, 1).Emit(instr.DROP)
				value()
				value()
				b.Emit(instr.MAP_NEW, table, 1).Emit(instr.DROP)
			}),
		},
		{
			name: "types/array.new of an element the declared one refuses",
			prog: assemble(func(b *program.Builder) {
				b.Emit(instr.I32_CONST, 1).Emit(instr.F32_CONST, 0).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW, uint64(b.Type(types.TypeI32Array())), 3)
			}),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name: "types/map.new of a key the declared one refuses",
			prog: assemble(func(b *program.Builder) {
				typ := uint64(b.Type(types.NewMapType(types.TypeI32(), types.TypeF32())))
				b.Emit(instr.I32_CONST, 1).Emit(instr.F32_CONST, 0).Emit(instr.F32_CONST, 0).Emit(instr.F32_CONST, 0).Emit(instr.MAP_NEW, typ, 2)
			}),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name: "types/map.new of a value the declared one refuses",
			prog: assemble(func(b *program.Builder) {
				typ := uint64(b.Type(types.NewMapType(types.TypeI32(), types.TypeF32())))
				b.Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 1).Emit(instr.MAP_NEW, typ, 1)
			}),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name: "types/map.new takes its entries in key then value order",
			prog: assemble(func(b *program.Builder) {
				typ := uint64(b.Type(types.NewMapType(types.TypeI32(), types.TypeF32())))
				b.Emit(instr.I32_CONST, 1).Emit(instr.F32_CONST, 0).Emit(instr.I32_CONST, 2).Emit(instr.F32_CONST, 0).Emit(instr.MAP_NEW, typ, 2).Emit(instr.DROP)
			}),
		},
		{
			name: "valid/array.append in a loop leaves nothing",
			prog: assemble(func(b *program.Builder) {
				loop := b.Label()
				b.Locals(types.TypeI32Array())
				b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 7).Emit(instr.ARRAY_APPEND).Br(loop)
			}),
		},
		{
			name: "types/array.append with a count",
			prog: assemble(func(b *program.Builder) {
				loop := b.Label()
				b.Locals(types.TypeI32Array())
				b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 7).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_APPEND).Emit(instr.DROP).Br(loop)
			}),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name: "valid/array.new of another type traps before what follows",
			prog: assemble(func(b *program.Builder) {
				b.Globals(types.TypeI32Array())
				b.Emit(instr.ARRAY_NEW, uint64(b.Type(types.NewStructType())), 0).Emit(instr.GLOBAL_SET, 0)
			}),
		},
		{
			name: "valid/map.new of another type traps before what follows",
			prog: assemble(func(b *program.Builder) {
				b.Globals(types.TypeI32Array())
				b.Emit(instr.MAP_NEW, uint64(b.Type(types.NewStructType())), 0).Emit(instr.GLOBAL_SET, 0)
			}),
		},
		{
			name: "valid/array.new of another type traps before it takes its operands",
			prog: assemble(func(b *program.Builder) {
				b.Emit(instr.ARRAY_NEW, uint64(b.Type(types.NewStructType())), 1)
			}),
		},
		{
			name: "valid/map.new of another type traps before it takes its operands",
			prog: assemble(func(b *program.Builder) {
				b.Emit(instr.MAP_NEW, uint64(b.Type(types.NewStructType())), 1)
			}),
		},
		{
			name: "counts/closure.new leaves a closure of its function's type",
			prog: assemble(func(b *program.Builder) {
				b.Globals(types.TypeI32())
				fn := types.NewFunctionBuilder(&types.FunctionType{}).Emit(instr.RETURN).MustBuild()
				b.Emit(instr.CONST_GET, uint64(b.Const(fn))).Emit(instr.CLOSURE_NEW).Emit(instr.GLOBAL_SET, 0)
			}),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name: "valid/array.new with several elements before a merge",
			prog: assemble(func(b *program.Builder) {
				els, end := b.Label(), b.Label()
				typ := uint64(b.Type(types.TypeI32Array()))
				b.Emit(instr.I32_CONST, 0).BrIf(els)
				b.Emit(instr.I32_CONST, 10).Emit(instr.I32_CONST, 20).Emit(instr.I32_CONST, 30)
				b.Emit(instr.ARRAY_NEW, typ, 3)
				b.Br(end)
				b.Bind(els).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW_DEFAULT, typ)
				b.Bind(end).Emit(instr.DROP)
			}),
		},
		{
			name: "ref.cast/result is the target type, rejected by a mismatched global",
			prog: assemble(func(b *program.Builder) {
				b.Locals(types.TypeAny()).Globals(types.TypeI32())
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, uint64(b.Type(types.TypeF32()))).Emit(instr.GLOBAL_SET, 0)
			}),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name: "valid/ref.cast result is accepted by a matching global",
			prog: assemble(func(b *program.Builder) {
				b.Locals(types.TypeAny()).Globals(types.TypeF32())
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, uint64(b.Type(types.TypeF32()))).Emit(instr.GLOBAL_SET, 0)
			}),
		},
		{
			name: "valid/ref.cast to any keeps a scalar operand scalar",
			prog: assemble(func(b *program.Builder) {
				b.Locals(types.TypeI32()).Globals(types.TypeI32())
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, uint64(b.Type(types.TypeAny()))).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.GLOBAL_SET, 0)
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, uint64(b.Type(types.TypeAny()))).Emit(instr.GLOBAL_SET, 0)
			}),
		},
		{
			name: "ref.cast/to any keeps the operand type, rejected by a mismatched global",
			prog: assemble(func(b *program.Builder) {
				b.Locals(types.TypeI32()).Globals(types.TypeF32())
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, uint64(b.Type(types.TypeAny()))).Emit(instr.GLOBAL_SET, 0)
			}),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name: "valid/function nested in a literal",
			prog: program.New([]instr.Instruction{instr.MustNew(instr.NOP)}, program.WithConstants(
				&types.ArrayLiteral{Typ: types.NewArrayType(types.TypeAny()), Elems: []types.Value{
					types.NewFunction(nil, nil, []instr.Instruction{instr.MustNew(instr.RETURN)}),
				}},
			)),
		},
		{
			name: "constants/invalid function nested in an array literal",
			prog: program.New([]instr.Instruction{instr.MustNew(instr.NOP)}, program.WithConstants(
				types.I32(1),
				&types.ArrayLiteral{Typ: types.NewArrayType(types.TypeAny()), Elems: []types.Value{
					types.NewFunction(nil, nil, []instr.Instruction{instr.MustNew(instr.DROP), instr.MustNew(instr.RETURN)}),
				}},
			)),
			wantErr:  program.ErrStackUnderflow,
			wantSlot: 2,
		},
		{
			name: "constants/invalid function nested in a map and struct literal",
			prog: program.New([]instr.Instruction{instr.MustNew(instr.NOP)}, program.WithConstants(
				&types.MapLiteral{
					Typ:  types.NewMapType(types.TypeI32(), types.TypeAny()),
					Keys: []types.Value{types.I32(1)},
					Values: []types.Value{&types.StructLiteral{
						Typ: types.NewStructType(types.NewStructField(types.TypeAny())),
						Fields: []types.Value{
							types.NewFunction(nil, nil, []instr.Instruction{instr.MustNew(instr.DROP), instr.MustNew(instr.RETURN)}),
						},
					}},
				},
			)),
			wantErr:  program.ErrStackUnderflow,
			wantSlot: 1,
		},
		{
			name:     "constants/array",
			prog:     program.New(nil, program.WithConstants(types.NewArray(types.NewHeap(1, 0, types.Hooks{}), types.NewArrayType(types.TypeAny()), 1))),
			wantErr:  program.ErrConstantRef,
			wantSlot: 1,
		},
		{
			name:     "constants/struct",
			prog:     program.New(nil, program.WithConstants(types.NewStruct(types.NewHeap(1, 0, types.Hooks{}), types.NewStructType(types.NewStructField(types.TypeI32()))))),
			wantErr:  program.ErrConstantRef,
			wantSlot: 1,
		},
		{
			name:     "constants/map",
			prog:     program.New(nil, program.WithConstants(types.NewMap(types.NewHeap(1, 0, types.Hooks{}), types.NewMapType(types.TypeI32(), types.TypeI32()), 0))),
			wantErr:  program.ErrConstantRef,
			wantSlot: 1,
		},
		{
			name:    "nil program",
			prog:    nil,
			wantErr: program.ErrNil,
		},
		{
			name: "valid tag",
			prog: program.New(nil, program.WithTags(&types.Tag{Type: &types.FunctionType{}})),
		},
		{
			name:    "nil tag",
			prog:    program.New(nil, program.WithTags(nil)),
			wantErr: program.ErrTag,
		},
		{
			name:    "nil tag type",
			prog:    program.New(nil, program.WithTags(&types.Tag{Name: "x"})),
			wantErr: program.ErrTag,
		},
		{
			name: "continuations/generator loop",
			prog: yieldLoop(func(b *program.Builder) { b.Emit(instr.SWAP).Emit(instr.DROP) }),
		},
		{
			name:    "continuations/clause label keeps the yielded value and continuation",
			prog:    yieldLoop(func(b *program.Builder) {}),
			wantErr: program.ErrStackMismatch,
		},
		{
			name: "continuations/resume values and fall-through results",
			prog: assemble(func(b *program.Builder) {
				fn := types.NewFunction(&types.FunctionType{Params: []types.Type{types.TypeI64()}, Returns: []types.Type{types.TypeI32()}}, nil, []instr.Instruction{
					instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN),
				})
				b.Emit(instr.I64_CONST, 1).ConstGet(fn).Emit(instr.CONT_NEW).Resume(nil).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.DROP)
			}),
		},
		{
			name: "continuations/resume lacks the function's params",
			prog: assemble(func(b *program.Builder) {
				fn := types.NewFunction(&types.FunctionType{Params: []types.Type{types.TypeI64()}}, nil, []instr.Instruction{instr.MustNew(instr.RETURN)})
				b.ConstGet(fn).Emit(instr.CONT_NEW).Resume(nil)
			}),
			wantErr: program.ErrStackUnderflow,
		},
		{
			name: "continuations/resume_throw takes the exception instead of params",
			prog: assemble(func(b *program.Builder) {
				fn := types.NewFunction(&types.FunctionType{Params: []types.Type{types.TypeI64(), types.TypeI64()}}, nil, []instr.Instruction{instr.MustNew(instr.RETURN)})
				b.Emit(instr.I32_CONST, 1).ConstGet(fn).Emit(instr.CONT_NEW).ResumeThrow(nil)
			}),
		},
		{
			name: "continuations/resume_throw lacks the exception",
			prog: assemble(func(b *program.Builder) {
				b.ConstGet(types.NewFunction(nil, nil, []instr.Instruction{instr.MustNew(instr.RETURN)})).Emit(instr.CONT_NEW).ResumeThrow(nil)
			}),
			wantErr: program.ErrStackUnderflow,
		},
		{
			name:    "continuations/resume without a continuation",
			prog:    assemble(func(b *program.Builder) { b.Resume(nil) }),
			wantErr: program.ErrStackUnderflow,
		},
		{
			name: "continuations/fall-through and clause of one target disagree",
			prog: assemble(func(b *program.Builder) {
				next := b.Label()
				tag := b.Tag(&types.Tag{Type: &types.FunctionType{Params: []types.Type{types.TypeI64()}}})
				b.ConstGet(types.NewFunction(nil, nil, []instr.Instruction{instr.MustNew(instr.RETURN)})).Emit(instr.CONT_NEW).
					Resume([]uint64{uint64(tag)}, next).Bind(next).Emit(instr.NOP)
			}),
			wantErr: program.ErrStackMismatch,
		},
		{
			name: "continuations/unknown continuation stops the dataflow",
			prog: assemble(func(b *program.Builder) {
				b.Locals(types.TypeAny()).Emit(instr.LOCAL_GET, 0).Resume(nil).Emit(instr.DROP).Emit(instr.DROP)
			}),
		},
		{
			name: "continuations/unknown callee stops the dataflow",
			prog: assemble(func(b *program.Builder) {
				b.Locals(types.TypeAny()).Emit(instr.LOCAL_GET, 0).Emit(instr.CONT_NEW).Emit(instr.DROP).Emit(instr.DROP)
			}),
		},
		{
			name:    "continuations/cont.new without a callee",
			prog:    assemble(func(b *program.Builder) { b.Emit(instr.CONT_NEW) }),
			wantErr: program.ErrStackUnderflow,
		},
		{
			name: "continuations/resume ends a function",
			prog: program.New([]instr.Instruction{instr.MustNew(instr.NOP)},
				program.WithConstants(types.NewFunction(nil, nil, []instr.Instruction{instr.MustNew(instr.RESUME, 0, 0)})),
			),
			wantErr: program.ErrFallThrough,
		},
		{
			name:    "continuations/resume tag and target counts differ",
			prog:    program.New([]instr.Instruction{instr.MustNew(instr.RESUME, 1, 0, 0)}, program.WithTags(&types.Tag{Type: &types.FunctionType{}})),
			wantErr: instr.ErrOperandCount,
		},
		{
			name:    "continuations/resume_throw tag and target counts differ",
			prog:    program.New([]instr.Instruction{instr.MustNew(instr.RESUME_THROW, 0, 1, 0)}),
			wantErr: instr.ErrOperandCount,
		},
		{
			name:    "continuations/resume tag out of range",
			prog:    program.New([]instr.Instruction{instr.MustNew(instr.RESUME, 1, 1, 1, 0)}, program.WithTags(&types.Tag{Type: &types.FunctionType{}})),
			wantErr: program.ErrIndexOutOfRange,
		},
		{
			name:    "continuations/resume clause past the code",
			prog:    program.New([]instr.Instruction{instr.MustNew(instr.RESUME, 1, 0, 1, 100)}, program.WithTags(&types.Tag{Type: &types.FunctionType{}})),
			wantErr: program.ErrInvalidJump,
		},
		{
			name: "continuations/suspend passes params and receives returns",
			prog: assemble(func(b *program.Builder) {
				tag := b.Tag(&types.Tag{Type: &types.FunctionType{Params: []types.Type{types.TypeI64()}, Returns: []types.Type{types.TypeI32()}}})
				b.Emit(instr.I64_CONST, 1).Emit(instr.SUSPEND, uint64(tag)).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.DROP)
			}),
		},
		{
			name: "continuations/suspend lacks the tag's params",
			prog: assemble(func(b *program.Builder) {
				b.Emit(instr.SUSPEND, uint64(b.Tag(&types.Tag{Type: &types.FunctionType{Params: []types.Type{types.TypeI64()}}})))
			}),
			wantErr: program.ErrStackUnderflow,
		},
		{
			name: "continuations/suspend param kind differs",
			prog: assemble(func(b *program.Builder) {
				tag := b.Tag(&types.Tag{Type: &types.FunctionType{Params: []types.Type{types.TypeI64()}}})
				b.Emit(instr.F32_CONST, uint64(math.Float32bits(1))).Emit(instr.SUSPEND, uint64(tag))
			}),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name: "continuations/suspend passes a scalar as any",
			prog: assemble(func(b *program.Builder) {
				tag := b.Tag(&types.Tag{Type: &types.FunctionType{Params: []types.Type{types.TypeAny()}}})
				b.Emit(instr.I64_CONST, 1).Emit(instr.SUSPEND, uint64(tag))
			}),
		},
		{
			name:    "continuations/suspend tag out of range",
			prog:    program.New([]instr.Instruction{instr.MustNew(instr.SUSPEND, 0)}),
			wantErr: program.ErrIndexOutOfRange,
		},
		{
			name:    "continuations/iter tag out of range",
			prog:    program.New([]instr.Instruction{instr.MustNew(instr.ARRAY_ITER, 0)}),
			wantErr: program.ErrIndexOutOfRange,
		},
		{
			name:    "continuations/iter without a container",
			prog:    program.New([]instr.Instruction{instr.MustNew(instr.STRING_ITER, 0)}, program.WithTags(&types.Tag{Type: &types.FunctionType{}})),
			wantErr: program.ErrStackUnderflow,
		},
		{
			name:    "continuations/iter tag with returns",
			prog:    iterate(instr.ARRAY_ITER, types.NewArrayType(types.TypeI64()), []types.Type{types.TypeI64()}, []types.Type{types.TypeI32()}),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name: "continuations/iter result resumes without values",
			prog: assemble(func(b *program.Builder) {
				tag := b.Tag(&types.Tag{Type: &types.FunctionType{Params: []types.Type{types.TypeI64()}}})
				done := b.Label()
				b.Locals(types.NewArrayType(types.TypeI64())).Emit(instr.LOCAL_GET, 0).Emit(instr.ARRAY_ITER, uint64(tag)).
					Resume(nil).Br(done).Bind(done)
			}),
		},
		{
			name: "continuations/iter map key",
			prog: iterate(instr.MAP_ITER, types.NewMapType(types.TypeI32(), types.TypeI64()), []types.Type{types.TypeI32()}, nil),
		},
		{
			name: "continuations/iter map key and value",
			prog: iterate(instr.MAP_ITER, types.NewMapType(types.TypeI32(), types.TypeI64()), []types.Type{types.TypeI32(), types.TypeI64()}, nil),
		},
		{
			name:    "continuations/iter map value only",
			prog:    iterate(instr.MAP_ITER, types.NewMapType(types.TypeI32(), types.TypeI64()), []types.Type{types.TypeI64()}, nil),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name:    "continuations/iter map extra param",
			prog:    iterate(instr.MAP_ITER, types.NewMapType(types.TypeI32(), types.TypeI64()), []types.Type{types.TypeI32(), types.TypeI64(), types.TypeI64()}, nil),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name:    "continuations/iter map no params",
			prog:    iterate(instr.MAP_ITER, types.NewMapType(types.TypeI32(), types.TypeI64()), []types.Type{}, nil),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name: "continuations/iter array element",
			prog: iterate(instr.ARRAY_ITER, types.NewArrayType(types.TypeI64()), []types.Type{types.TypeI64()}, nil),
		},
		{
			name: "continuations/iter array index and element",
			prog: iterate(instr.ARRAY_ITER, types.NewArrayType(types.TypeI64()), []types.Type{types.TypeI32(), types.TypeI64()}, nil),
		},
		{
			name:    "continuations/iter array index only",
			prog:    iterate(instr.ARRAY_ITER, types.NewArrayType(types.TypeI64()), []types.Type{types.TypeI32()}, nil),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name:    "continuations/iter array swapped",
			prog:    iterate(instr.ARRAY_ITER, types.NewArrayType(types.TypeI64()), []types.Type{types.TypeI64(), types.TypeI32()}, nil),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name: "continuations/iter string rune",
			prog: iterate(instr.STRING_ITER, types.TypeString(), []types.Type{types.TypeI32()}, nil),
		},
		{
			name: "continuations/iter string value",
			prog: iterate(instr.STRING_ITER, types.TypeString(), []types.Type{types.TypeString()}, nil),
		},
		{
			name:    "continuations/iter string wide",
			prog:    iterate(instr.STRING_ITER, types.TypeString(), []types.Type{types.TypeI64()}, nil),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name:    "continuations/iter string pair",
			prog:    iterate(instr.STRING_ITER, types.TypeString(), []types.Type{types.TypeI32(), types.TypeI32()}, nil),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name:    "continuations/iter map over an array",
			prog:    iterate(instr.MAP_ITER, types.NewArrayType(types.TypeI64()), []types.Type{types.TypeI64()}, nil),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name:    "continuations/iter array over a map",
			prog:    iterate(instr.ARRAY_ITER, types.NewMapType(types.TypeI32(), types.TypeI64()), []types.Type{types.TypeI32()}, nil),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name:    "continuations/iter string over an array",
			prog:    iterate(instr.STRING_ITER, types.NewArrayType(types.TypeI32()), []types.Type{types.TypeI32()}, nil),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name:    "continuations/iter array over a string",
			prog:    iterate(instr.ARRAY_ITER, types.TypeString(), []types.Type{types.TypeI32()}, nil),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name:    "continuations/iter over a scalar",
			prog:    iterate(instr.MAP_ITER, types.TypeI32(), []types.Type{types.TypeI32()}, nil),
			wantErr: program.ErrTypeMismatch,
		},
		{
			name: "continuations/iter unknown typed map",
			prog: iterate(instr.MAP_ITER, types.TypeAny(), []types.Type{types.TypeI64(), types.TypeI64(), types.TypeI64()}, nil),
		},
		{
			name: "continuations/iter unknown typed array",
			prog: iterate(instr.ARRAY_ITER, types.TypeAny(), []types.Type{types.TypeString()}, nil),
		},
		{
			name: "continuations/iter unknown typed string",
			prog: iterate(instr.STRING_ITER, types.TypeAny(), []types.Type{types.TypeI64()}, nil),
		},
		{
			name: "symbols/import-bearing program verifies and calls its declaration",
			prog: with(program.New(
				[]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
				program.WithConstants(decl(&types.FunctionType{Params: []types.Type{types.TypeI32()}})),
			), []program.Symbol{{Name: "f", Space: instr.SpaceConst, Index: 0}}, []program.Symbol{{Name: "g", Space: instr.SpaceConst, Index: 0}}),
		},
		{
			name: "symbols/declaration is typed by its signature",
			prog: with(program.New(
				[]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
				program.WithConstants(decl(&types.FunctionType{Params: []types.Type{types.TypeI32()}})),
			), []program.Symbol{{Name: "f", Space: instr.SpaceConst, Index: 0}}, nil),
			wantErr: program.ErrStackUnderflow,
		},
		{
			name:    "symbols/empty name",
			prog:    with(program.New(nil, program.WithGlobals(types.TypeI32())), nil, []program.Symbol{{Space: instr.SpaceGlobal}}),
			wantErr: program.ErrSymbol,
		},
		{
			name:    "symbols/unlinkable space",
			prog:    with(program.New(nil, program.WithTypes(types.TypeI32())), nil, []program.Symbol{{Name: "t", Space: instr.SpaceType}}),
			wantErr: program.ErrSymbol,
		},
		{
			name:    "symbols/zero space",
			prog:    with(program.New(nil), []program.Symbol{{Name: "t"}}, nil),
			wantErr: program.ErrSymbol,
		},
		{
			name:    "symbols/index past the pool",
			prog:    with(program.New(nil, program.WithGlobals(types.TypeI32())), nil, []program.Symbol{{Name: "g", Space: instr.SpaceGlobal, Index: 1}}),
			wantErr: program.ErrSymbol,
		},
		{
			name:    "symbols/negative index",
			prog:    with(program.New(nil, program.WithGlobals(types.TypeI32())), nil, []program.Symbol{{Name: "g", Space: instr.SpaceGlobal, Index: -1}}),
			wantErr: program.ErrSymbol,
		},
		{
			name:    "symbols/const import names a value that is not a function",
			prog:    with(program.New(nil, program.WithConstants(types.I32(1))), []program.Symbol{{Name: "c", Space: instr.SpaceConst}}, nil),
			wantErr: program.ErrSymbol,
		},
		{
			name: "symbols/const import names a function with a body",
			prog: with(program.New(nil, program.WithConstants(
				types.NewFunction(nil, nil, []instr.Instruction{instr.MustNew(instr.RETURN)}),
			)), []program.Symbol{{Name: "c", Space: instr.SpaceConst}}, nil),
			wantErr: program.ErrSymbol,
		},
		{
			name: "symbols/slot imported twice",
			prog: with(program.New(nil, program.WithConstants(decl(&types.FunctionType{}))),
				[]program.Symbol{{Name: "a", Space: instr.SpaceConst}, {Name: "b", Space: instr.SpaceConst}}, nil),
			wantErr: program.ErrSymbol,
		},
		{
			name: "symbols/duplicate export name",
			prog: with(program.New(nil, program.WithGlobals(types.TypeI32(), types.TypeI32())), nil, []program.Symbol{
				{Name: "x", Space: instr.SpaceGlobal, Index: 0},
				{Name: "x", Space: instr.SpaceGlobal, Index: 1},
			}),
			wantErr: program.ErrDuplicate,
		},
		{
			name: "symbols/duplicate name across spaces is a duplicate",
			prog: with(program.New(nil, program.WithGlobals(types.TypeI32()), program.WithTags(&types.Tag{Type: &types.FunctionType{}})), nil, []program.Symbol{
				{Name: "x", Space: instr.SpaceGlobal, Index: 0},
				{Name: "x", Space: instr.SpaceTag, Index: 0},
			}),
			wantErr: program.ErrDuplicate,
		},
		{
			name: "symbols/same name as import and export is allowed",
			prog: with(program.New(nil, program.WithConstants(decl(&types.FunctionType{}))),
				[]program.Symbol{{Name: "x", Space: instr.SpaceConst}}, []program.Symbol{{Name: "x", Space: instr.SpaceConst}}),
		},
		{
			name:     "declarations/body-less function outside an import slot",
			prog:     program.New(nil, program.WithConstants(types.I32(1), decl(&types.FunctionType{}))),
			wantErr:  program.ErrUndefined,
			wantSlot: 2,
		},
		{
			name: "declarations/import slot declaration reused at another slot",
			prog: func() *program.Program {
				decl := decl(&types.FunctionType{})
				return with(program.New(nil, program.WithConstants(decl, decl)), []program.Symbol{{Name: "f", Space: instr.SpaceConst}}, nil)
			}(),
			wantErr:  program.ErrUndefined,
			wantSlot: 2,
		},
		{
			name: "declarations/body-less function in a literal",
			prog: program.New(nil, program.WithConstants(
				&types.ArrayLiteral{Typ: types.NewArrayType(types.TypeAny()), Elems: []types.Value{decl(&types.FunctionType{})}},
			)),
			wantErr:  program.ErrUndefined,
			wantSlot: 1,
		},
		{
			name: "declarations/import slot declaration also held by a literal",
			prog: func() *program.Program {
				decl := decl(&types.FunctionType{})
				lit := &types.ArrayLiteral{Typ: types.NewArrayType(types.TypeAny()), Elems: []types.Value{decl}}
				return with(program.New(nil, program.WithConstants(decl, lit)), []program.Symbol{{Name: "f", Space: instr.SpaceConst}}, nil)
			}(),
			wantErr:  program.ErrUndefined,
			wantSlot: 2,
		},
	}

	// br_table(1, 0) over a dead nop: the default target drops more than the
	// function holds.
	table := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
	taken, fallback := table.Label(), table.Label()
	table.Emit(instr.LOCAL_GET, 0).BrTable(fallback, taken).Emit(instr.NOP).
		Bind(taken).Emit(instr.I32_CONST, 1).Emit(instr.RETURN).
		Bind(fallback).Emit(instr.DROP).Emit(instr.DROP).Emit(instr.DROP).Emit(instr.I32_CONST, 2).Emit(instr.RETURN)
	// A branch reaches the code after return_call with another stack depth.
	tail := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
	other := tail.Label()
	tail.Emit(instr.LOCAL_GET, 0).BrIf(other).Emit(instr.I32_CONST, 9).Emit(instr.I32_CONST, 5).Emit(instr.CONST_GET, 1).Emit(instr.RETURN_CALL).
		Bind(other).Emit(instr.I32_CONST, 7).Emit(instr.RETURN)
	id := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).
		Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
	tests = append(tests, []struct {
		name     string
		prog     *program.Program
		wantErr  error
		wantSlot int
	}{
		{name: "control/dead code after br_table keeps its edges", prog: withFunction(table.MustBuild()), wantErr: program.ErrStackUnderflow},
		{name: "control/return_call ends its block", prog: program.New(nil, program.WithConstants(tail.MustBuild(), id.MustBuild()))},
		{name: "control/a bad fall-through is refused when the target cannot be typed", prog: assemble(func(b *program.Builder) {
			target, end := b.Label(), b.Label()
			b.Emit(instr.I32_CONST, 1)
			b.BrIf(target)
			bad(b)
			b.Br(end)
			b.Bind(target)
			untypable(b)
			b.Bind(end)
		}), wantErr: program.ErrStackUnderflow},
		{name: "control/a bad target is refused when the fall-through cannot be typed", prog: assemble(func(b *program.Builder) {
			target, end := b.Label(), b.Label()
			b.Emit(instr.I32_CONST, 1)
			b.BrIf(target)
			untypable(b)
			b.Br(end)
			b.Bind(target)
			bad(b)
			b.Bind(end)
		}), wantErr: program.ErrStackUnderflow},
		{name: "control/a join is checked with the signature that reaches it before a merge drops it", prog: assemble(func(b *program.Builder) {
			none := types.NewFunction(nil, nil, []instr.Instruction{instr.MustNew(instr.RETURN)})
			one := types.NewFunction(&types.FunctionType{Params: []types.Type{types.TypeI32()}}, nil, []instr.Instruction{instr.MustNew(instr.RETURN)})
			target, join := b.Label(), b.Label()
			b.Emit(instr.I32_CONST, 1)
			b.BrIf(target)
			b.ConstGet(none).Br(join)
			b.Bind(target)
			b.ConstGet(one)
			b.Bind(join)
			b.Emit(instr.CALL)
		}), wantErr: program.ErrStackUnderflow},
		{name: "local.set/a mismatch", prog: store(instr.LOCAL_SET, types.TypeI32(), wrong), wantErr: program.ErrTypeMismatch},
		{name: "local.set/an i64 for a ref", prog: store(instr.LOCAL_SET, types.TypeI32Array(), wide), wantErr: program.ErrTypeMismatch},
		{name: "local.set/a match", prog: store(instr.LOCAL_SET, types.TypeF32(), wrong)},
		{name: "local.set/an unknown value", prog: store(instr.LOCAL_SET, types.TypeI32(), unknown)},
		{name: "ref.to_value/keeps the operand type", prog: store(instr.LOCAL_SET, types.TypeI32Array(), func(b *program.Builder) {
			typ := b.Type(types.TypeI32Array())
			b.Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW_DEFAULT, uint64(typ)).Emit(instr.REF_TO_VALUE).Emit(instr.REF_TO_POINTER)
		})},
		{name: "ref.to_value/keeps the operand type, rejected by another", prog: store(instr.LOCAL_SET, types.NewArrayType(types.TypeF32()), func(b *program.Builder) {
			typ := b.Type(types.TypeI32Array())
			b.Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW_DEFAULT, uint64(typ)).Emit(instr.REF_TO_VALUE)
		}), wantErr: program.ErrTypeMismatch},
		{name: "ref.to_value/a null", prog: store(instr.LOCAL_SET, types.TypeI32Array(), func(b *program.Builder) { b.Emit(instr.REF_NULL).Emit(instr.REF_TO_VALUE) })},
		{name: "ref.to_value/an i32", prog: store(instr.LOCAL_SET, types.TypeI32(), func(b *program.Builder) { b.Emit(instr.I32_CONST, 1).Emit(instr.REF_TO_VALUE) }), wantErr: program.ErrTypeMismatch},
		{name: "ref.to_pointer/an i32", prog: store(instr.LOCAL_SET, types.TypeI32(), func(b *program.Builder) { b.Emit(instr.I32_CONST, 1).Emit(instr.REF_TO_POINTER) }), wantErr: program.ErrTypeMismatch},
		{name: "ref.to_pointer/an empty stack", prog: program.New([]instr.Instruction{instr.MustNew(instr.REF_TO_POINTER)}), wantErr: program.ErrStackUnderflow},
		{name: "local.set/a value declared any", prog: store(instr.LOCAL_SET, types.TypeI32Array(), func(b *program.Builder) {
			b.Locals(types.TypeAny()).Emit(instr.LOCAL_GET, 1)
		})},
		{name: "local.set/a selected value declared any", prog: store(instr.LOCAL_SET, types.TypeI32(), func(b *program.Builder) {
			b.Locals(types.TypeAny()).Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.SELECT)
		})},
		{name: "local.set/a selected value of a wrong type", prog: store(instr.LOCAL_SET, types.TypeI32Array(), func(b *program.Builder) {
			b.Locals(types.NewArrayType(types.TypeF32())).Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.SELECT)
		}), wantErr: program.ErrTypeMismatch},
		{name: "local.set/an i1 for an i32", prog: store(instr.LOCAL_SET, types.TypeI32(), narrow)},
		{name: "local.set/a typed i1 for an i32", prog: store(instr.LOCAL_SET, types.TypeI32(), func(b *program.Builder) {
			b.Locals(types.TypeI1()).Emit(instr.LOCAL_GET, 1)
		})},
		{name: "local.set/a null for a ref", prog: store(instr.LOCAL_SET, types.TypeI32Array(), func(b *program.Builder) { b.Emit(instr.REF_NULL) })},
		{name: "local.set/a struct with more fields", prog: store(instr.LOCAL_SET, types.NewStructType(types.NewStructField(types.TypeI32())), func(b *program.Builder) {
			typ := b.Type(types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeI32())))
			b.Emit(instr.STRUCT_NEW_DEFAULT, uint64(typ)).Emit(instr.REF_CAST, uint64(typ))
		})},
		{name: "local.set/a struct with fewer fields may hold the declared one", prog: store(instr.LOCAL_SET, types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeI32())), func(b *program.Builder) {
			typ := b.Type(types.NewStructType(types.NewStructField(types.TypeI32())))
			b.Emit(instr.STRUCT_NEW_DEFAULT, uint64(typ)).Emit(instr.REF_CAST, uint64(typ))
		})},
		{name: "local.set/a struct of another field type", prog: store(instr.LOCAL_SET, types.NewStructType(types.NewStructField(types.TypeI32())), func(b *program.Builder) {
			typ := b.Type(types.NewStructType(types.NewStructField(types.TypeF32())))
			b.Emit(instr.STRUCT_NEW_DEFAULT, uint64(typ)).Emit(instr.REF_CAST, uint64(typ))
		}), wantErr: program.ErrTypeMismatch},
		{name: "return_call/top-level code goes on after the callee", prog: assemble(func(b *program.Builder) {
			b.ConstGet(function(nil, i32s, func(b *types.FunctionBuilder) { b.Emit(instr.UNREACHABLE) })).Emit(instr.RETURN_CALL).Emit(instr.I32_CONST, 2).Emit(instr.I32_ADD)
		})},
		{name: "return_call/top-level code after it is checked", prog: assemble(func(b *program.Builder) {
			b.ConstGet(function(nil, nil, func(b *types.FunctionBuilder) { b.Emit(instr.UNREACHABLE) })).Emit(instr.RETURN_CALL).Emit(instr.I32_ADD)
		}), wantErr: program.ErrStackUnderflow},
		{name: "calls/a function without a type takes and gives nothing", prog: program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
			program.WithConstants(&types.Function{Code: instr.Marshal([]instr.Instruction{instr.MustNew(instr.RETURN)})}))},
		{name: "local.set/a function without a type", prog: program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.LOCAL_SET, 0)},
			program.WithConstants(&types.Function{Code: instr.Marshal([]instr.Instruction{instr.MustNew(instr.RETURN)})}), program.WithLocals(&types.FunctionType{}))},
		{name: "local.tee/a mismatch", prog: store(instr.LOCAL_TEE, types.TypeI32(), wrong), wantErr: program.ErrTypeMismatch},
		{name: "local.tee/a match keeps the operand", prog: store(instr.LOCAL_TEE, types.TypeI32(), func(b *program.Builder) {
			b.Locals(types.TypeI1()).Emit(instr.LOCAL_GET, 1)
		})},
		{name: "local.tee/an unknown value", prog: store(instr.LOCAL_TEE, types.TypeI32(), unknown)},
		{name: "upval.set/a mismatch", prog: program.New(nil, program.WithConstants(&types.Function{
			Typ: &types.FunctionType{}, Captures: i32s,
			Code: instr.Marshal([]instr.Instruction{f32, instr.MustNew(instr.UPVAL_SET, 0), instr.MustNew(instr.RETURN)}),
		})), wantErr: program.ErrTypeMismatch, wantSlot: 1},
		{name: "upval.set/a match", prog: program.New(nil, program.WithConstants(&types.Function{
			Typ: &types.FunctionType{}, Captures: []types.Type{types.TypeF32()},
			Code: instr.Marshal([]instr.Instruction{f32, instr.MustNew(instr.UPVAL_SET, 0), instr.MustNew(instr.RETURN)}),
		}))},
		{name: "call/an argument mismatch", prog: invoke(instr.CALL, wrong), wantErr: program.ErrTypeMismatch},
		{name: "call/a matching argument", prog: invoke(instr.CALL, narrow)},
		{name: "call/an unknown argument", prog: invoke(instr.CALL, unknown)},
		{name: "return_call/an argument mismatch", prog: invoke(instr.RETURN_CALL, wrong), wantErr: program.ErrTypeMismatch},
		{name: "return/a mismatch", prog: returning(wrong), wantErr: program.ErrTypeMismatch},
		{name: "return/a match", prog: returning(narrow)},
		{name: "return/an unknown value", prog: returning(unknown)},
		{name: "return/no value", prog: returning(func(*program.Builder) {}), wantErr: program.ErrStackUnderflow},
		{name: "return/top-level code has no results", prog: program.New([]instr.Instruction{f32, instr.MustNew(instr.RETURN)})},
		{name: "return_call/matching results", prog: tailing(i32s)},
		{name: "return_call/a result of another narrow kind", prog: tailing([]types.Type{types.TypeI8()}), wantErr: program.ErrTypeMismatch},
		{name: "return_call/a result of another type", prog: tailing([]types.Type{types.TypeF32()}), wantErr: program.ErrTypeMismatch},
		{name: "return_call/a result too few", prog: tailing(nil), wantErr: program.ErrTypeMismatch},
		{name: "return_call/a result too many", prog: tailing([]types.Type{types.TypeI32(), types.TypeI32()}), wantErr: program.ErrTypeMismatch},
		{name: "return_call/top-level code takes any results", prog: assemble(func(b *program.Builder) {
			b.ConstGet(function(nil, i32s, func(b *types.FunctionBuilder) { b.Emit(instr.UNREACHABLE) })).Emit(instr.RETURN_CALL)
		})},
		{name: "resume/a value mismatch", prog: resume(wrong), wantErr: program.ErrTypeMismatch},
		{name: "resume/a matching value", prog: resume(narrow)},
		{name: "resume/an unknown value", prog: resume(unknown)},
		{name: "suspend/a mismatch", prog: suspend(wrong), wantErr: program.ErrTypeMismatch},
		{name: "suspend/a match", prog: suspend(narrow)},
		{name: "suspend/an unknown value", prog: suspend(unknown)},
		{name: "struct.new/a field mismatch", prog: structure(wrong), wantErr: program.ErrTypeMismatch},
		{name: "struct.new/a matching field", prog: structure(narrow)},
		{name: "struct.new/an unknown value", prog: structure(unknown)},
		{name: "map.set/a key mismatch", prog: container(i32map, instr.MAP_SET, wrong, narrow), wantErr: program.ErrTypeMismatch},
		{name: "map.set/a value mismatch", prog: container(i32map, instr.MAP_SET, narrow, wrong), wantErr: program.ErrTypeMismatch},
		{name: "map.set/a match", prog: container(i32map, instr.MAP_SET, narrow, narrow)},
		{name: "map.set/unknown values", prog: container(i32map, instr.MAP_SET, unknown, unknown)},
		{name: "map.get/a key mismatch", prog: container(i32map, instr.MAP_GET, wrong), wantErr: program.ErrTypeMismatch},
		{name: "map.lookup/a key mismatch", prog: container(i32map, instr.MAP_LOOKUP, wrong), wantErr: program.ErrTypeMismatch},
		{name: "map.delete/a key mismatch", prog: container(i32map, instr.MAP_DELETE, wrong), wantErr: program.ErrTypeMismatch},
		{name: "map.get/a matching key", prog: container(i32map, instr.MAP_GET, narrow)},
		{name: "array.set/a value mismatch", prog: container(types.TypeI32Array(), instr.ARRAY_SET, narrow, wrong), wantErr: program.ErrTypeMismatch},
		{name: "array.set/a match", prog: container(types.TypeI32Array(), instr.ARRAY_SET, narrow, narrow)},
		{name: "array.set/an unknown value", prog: container(types.TypeI32Array(), instr.ARRAY_SET, narrow, unknown)},
		{name: "closures/captures in their declared order", prog: closure([]types.Type{types.TypeI32(), types.TypeF64()}, func(b *program.Builder) {
			b.Emit(instr.I32_CONST, 1).Emit(instr.F64_CONST, 0)
		})},
		{name: "closures/a scalar for a capture of type any", prog: closure([]types.Type{types.TypeAny()}, func(b *program.Builder) {
			b.Emit(instr.I32_CONST, 1)
		})},
		{name: "closures/a callee that two paths leave differently", prog: either()},
		{name: "closures/captures in swapped order", prog: closure([]types.Type{types.TypeI32(), types.TypeF64()}, func(b *program.Builder) {
			b.Emit(instr.F64_CONST, 0).Emit(instr.I32_CONST, 1)
		}), wantErr: program.ErrTypeMismatch},
		{name: "closures/an array of another type for a capture", prog: closure([]types.Type{types.TypeI32Array()}, func(b *program.Builder) {
			b.ConstGet(arrayLiteral(types.NewArrayType(types.TypeAny())))
		}), wantErr: program.ErrTypeMismatch},
		{name: "closures/a new array of another type for a capture", prog: assemble(func(b *program.Builder) {
			typ := b.Type(types.NewArrayType(types.TypeAny()))
			fn := types.NewFunctionBuilder(&types.FunctionType{}).Captures(types.TypeI32Array()).Append(instr.MustNew(instr.RETURN)).MustBuild()
			b.Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW_DEFAULT, uint64(typ)).ConstGet(fn).Emit(instr.CLOSURE_NEW)
		}), wantErr: program.ErrTypeMismatch},
		{name: "closures/a capture too few", prog: closure([]types.Type{types.TypeI32()}, func(*program.Builder) {}), wantErr: program.ErrStackUnderflow},
	}...)

	cyclic := &types.ArrayLiteral{Typ: types.NewArrayType(types.TypeAny())}
	cyclic.Elems = []types.Value{cyclic}
	tests = append(tests, struct {
		name     string
		prog     *program.Program
		wantErr  error
		wantSlot int
	}{name: "cyclic constant literal", prog: program.New(nil, program.WithConstants(cyclic))})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := program.Verify(tt.prog)
			if tt.wantErr == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tt.wantErr)
			if tt.prog == nil {
				return
			}
			var ve *program.VerifyError
			require.ErrorAs(t, err, &ve)
			if tt.wantSlot > 0 {
				require.Equal(t, tt.wantSlot, ve.Slot)
			}
		})
	}
}

func TestSnapshot(t *testing.T) {
	t.Run("returns a verified copy", func(t *testing.T) {
		prog := program.New([]instr.Instruction{instr.MustNew(instr.NOP)})
		snap, err := program.Snapshot(prog)
		require.NoError(t, err)
		require.Equal(t, prog.Code, snap.Code)

		prog.Code[0] = byte(instr.UNREACHABLE)
		require.Equal(t, byte(instr.NOP), snap.Code[0])
	})

	t.Run("rejects a malformed program", func(t *testing.T) {
		prog := program.New([]instr.Instruction{instr.MustNew(instr.DROP)})
		snap, err := program.Snapshot(prog)
		var verr *program.VerifyError
		require.ErrorAs(t, err, &verr)
		require.Nil(t, snap)
	})

	t.Run("rejects a program with imports and names them", func(t *testing.T) {
		prog := program.New(nil, program.WithConstants(&types.Function{Typ: &types.FunctionType{}}, &types.Function{Typ: &types.FunctionType{}}))
		prog.Imports = []program.Symbol{{Name: "task.spawn", Space: instr.SpaceConst, Index: 0}, {Name: "task.await", Space: instr.SpaceConst, Index: 1}}
		snap, err := program.Snapshot(prog)
		require.ErrorIs(t, err, program.ErrUnresolved)
		require.ErrorContains(t, err, "task.spawn")
		require.ErrorContains(t, err, "task.await")
		require.Nil(t, snap)
	})

	t.Run("rejects a nil program", func(t *testing.T) {
		_, err := program.Snapshot(nil)
		require.ErrorIs(t, err, program.ErrNil)
	})
}

func TestVerifyError_Error(t *testing.T) {
	err := &program.VerifyError{Slot: 2, IP: 7, Opcode: instr.I32_ADD, Err: program.ErrStackUnderflow}
	require.Equal(t, "verify: slot 2, ip 7, i32.add: stack underflow", err.Error())
}

func TestVerifyError_Unwrap(t *testing.T) {
	err := &program.VerifyError{Err: program.ErrTypeMismatch}
	require.ErrorIs(t, err, program.ErrTypeMismatch)
}

func FuzzVerify(f *testing.F) {
	f.Add([]byte(nil))
	f.Add([]byte{byte(instr.NOP)})
	f.Add([]byte{byte(instr.I32_CONST), 1})
	f.Add([]byte{0xff})

	f.Fuzz(func(t *testing.T, code []byte) {
		if len(code) > 4096 {
			t.Skip()
		}
		_ = program.Verify(&program.Program{Code: code})
	})
}
