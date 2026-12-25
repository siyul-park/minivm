package interp_test

import (
	"context"
	"errors"
	"math"
	"reflect"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/prof"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

// mapKey is the key expression a map program pushes for iteration i: i times mul,
// modulo space, shifted by shift, converted to the map's key kind; a float key's
// sign alternates with each run of space iterations, so zero is both +0 and -0.
type mapKey struct {
	kind  types.Type
	shift uint64
}

// castCase is one operand cast to one reference type: threaded casts it when
// hit, and native code leaves it to the interpreter when serve.
type castCase struct {
	name   string
	load   func(b *instr.Builder)
	value  types.Value
	target types.Type
	hit    bool
	serve  bool
}

// run is what one native run of a program did: its exits by kind, the native
// entries it made at any tier and at the optimized tier, the optimized
// compiles finished by its end, and the deopts of every run so far.
type run struct {
	exits                                map[string]float64
	entries, optimized, compiled, deopts float64
}

// heapCell is a castProgram operand held as a heap cell of its value: the
// host allocates it before each run into local 0, since a program can make no
// scalar cell but a wide i64's and a host call keeps native code out.
type heapCell struct{ types.Value }

// ending is what a finished run left: its value as plain data and the heap's
// ref counts.
type ending struct {
	value  any
	counts []int
}

// exceeded is how far one input of a map case passes its exit bounds.
type exceeded struct{ Bridges, Deopts float64 }

// nativeProg is one input of a case that runs many: its name and its program.
type nativeProg struct {
	name string
	prog *program.Program
}

// pollDeadline bounds poll. It is a hang guard, not a performance budget: a
// condition holds in milliseconds, but -race plus atomic coverage on a loaded
// CI runner slows native warmup by an order of magnitude over the 5s a plain
// run needs, and the parallel cases of TestWithThreshold share the runner's
// cores, so an automatic-policy case waits out 2^21 dormant events under that
// load.
const pollDeadline = 180 * time.Second

// castLoops is the iterations of a cast program's loop.
const castLoops = 1000

// castInlineLimit is the magnitude of the inline i64 range boxed words hold.
const castInlineLimit = 1 << (types.VBits - 1)

// exitKinds are the vm_jit_exits_total labels.
var exitKinds = []string{"bridge", "deopt", "release", "call", "safepoint", "box", "suspend", "resume"}

var (
	castScalars = []types.Type{types.TypeI1(), types.TypeI8(), types.TypeI32(), types.TypeI64(), types.TypeF32(), types.TypeF64()}
	castNames   = []string{"i1", "i8", "i32", "i64", "f32", "f64"}
)

// castCells are the heap cells host runs seed into local 0 of a castProgram.
var castCells sync.Map

// castValues are the operands cast programs test and cast: each with the index
// in castScalars of the type a ref.cast of it yields, or -1 for none.
var castValues = []struct {
	name  string
	load  func(b *instr.Builder)
	value types.Value
	cast  int
}{
	{"inline i1", nil, types.I1(true), 0},
	{"inline i8", nil, types.I8(-5), 1},
	{"inline i32", nil, types.I32(7), 2},
	{"inline i64", nil, types.I64(9), 3},
	{"wide heap i64", func(b *instr.Builder) { b.Emit(instr.I64_CONST, 1<<60) }, nil, 3},
	{"inline f32", nil, types.F32(1.5), 4},
	{"inline f64", nil, types.F64(2.5), 5},
	{"positive NaN", nil, types.F64(math.NaN()), 5},
	{"negative NaN", nil, types.F64(math.Float64frombits(0xFFF8000000000001)), 5},
	{"positive infinity", nil, types.F64(math.Inf(1)), 5},
	{"heap i1 cell", nil, heapCell{types.I1(true)}, 0},
	{"heap i8 cell", nil, heapCell{types.I8(-5)}, 1},
	{"heap i32 cell", nil, heapCell{types.I32(7)}, 2},
	{"heap i64 cell", nil, heapCell{types.I64(9)}, 3},
	{"heap f32 cell", nil, heapCell{types.F32(1.5)}, 4},
	// A denormal, whose bits fit an inline i64: threaded makes no temporary
	// cell of fold's i64.reinterpret_f64 that native code keeps raw.
	{"heap f64 cell", nil, heapCell{types.F64(math.Float64frombits(0x123456789ABC))}, 5},
	{"string", nil, types.String("hello"), -1},
	{"null", func(b *instr.Builder) { b.Emit(instr.REF_NULL) }, nil, -1},
}

var (
	fallbackArray  = types.TypeI32Array()
	fallbackStruct = types.NewStructType(types.NewStructField(types.TypeI32()))
	fallbackMap    = types.NewMapType(types.TypeI32(), types.TypeI32())
)

// The reference types cast programs name, after castScalars in their types.
// twin types equal the type before them without being it, so only the
// interpreter can tell they cast.
var (
	castStruct = types.NewStructType(types.NewStructField(types.TypeI32()))
	castTwin   = types.NewStructType(types.NewStructField(types.TypeI32()))
	castWide   = types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeI32()))
	castArray  = types.NewArrayType(types.TypeAny())
	castKin    = types.NewArrayType(types.TypeAny())
	castMap    = types.NewMapType(types.TypeI32(), types.TypeI32())
	castBin    = types.NewMapType(types.TypeI32(), types.TypeI32())
	castFunc   = &types.FunctionType{Returns: []types.Type{types.TypeI32()}}
	castClone  = &types.FunctionType{Returns: []types.Type{types.TypeI32()}}
	castOther  = &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}
)

// castCases are the operands cast to each reference type but any: an object
// of the type itself, or a function or closure of its function type, hits
// inside native code; a String or Error is told apart by its itab alone; a
// word that is no reference never casts to one; any other object, null
// included, is the interpreter's to decide.
var castCases = []castCase{
	{"a struct to its type", nil, types.NewStruct(nil, castStruct, types.BoxI32(1)), castStruct, true, false},
	{"a struct to an equal type", nil, types.NewStruct(nil, castStruct, types.BoxI32(1)), castTwin, true, true},
	{"a struct to a type it extends", nil, types.NewStruct(nil, castWide, types.BoxI32(1), types.BoxI32(2)), castStruct, true, true},
	{"a wide struct to its type", nil, types.NewStruct(nil, castWide, types.BoxI32(1), types.BoxI32(2)), castWide, true, false},
	{"a struct to a type that extends it", nil, types.NewStruct(nil, castStruct, types.BoxI32(1)), castWide, false, true},
	{"an array to a struct type", nil, types.NewArray(nil, castArray, 1), castStruct, false, true},
	{"a string to a struct type", nil, types.String("hello"), castStruct, false, true},
	{"an i32 to a struct type", func(b *instr.Builder) { b.Emit(instr.I32_CONST, 7) }, nil, castStruct, false, false},
	{"null to a struct type", func(b *instr.Builder) { b.Emit(instr.REF_NULL) }, nil, castStruct, false, true},
	{"an array to its type", nil, types.NewArray(nil, castArray, 1), castArray, true, false},
	{"an array to an equal type", nil, types.NewArray(nil, castArray, 1), castKin, true, true},
	{"an i32 array to its type", nil, types.TypedArray[int32]{1, 2}, types.TypeI32Array(), true, false},
	{"an i64 array to an i32 array type", nil, types.TypedArray[int64]{1, 2}, types.TypeI32Array(), false, true},
	{"a struct to an array type", nil, types.NewStruct(nil, castStruct, types.BoxI32(1)), castArray, false, true},
	{"an i32 to an array type", func(b *instr.Builder) { b.Emit(instr.I32_CONST, 7) }, nil, castArray, false, false},
	{"a map to its type", nil, types.NewMap(nil, castMap, 0), castMap, true, false},
	{"a map to an equal type", nil, types.NewMap(nil, castMap, 0), castBin, true, true},
	{"a struct to a map type", nil, types.NewStruct(nil, castStruct, types.BoxI32(1)), castMap, false, true},
	{"a function to its type", nil, castReturns(castFunc), castFunc, true, false},
	{"a closure to its type", castClosure, castReturns(castFunc), castFunc, true, false},
	{"a function to an equal type", nil, castReturns(castFunc), castClone, true, true},
	{"a function of another type to its type", nil, castReturns(castOther), castOther, true, false},
	{"a function to another type", nil, castReturns(castFunc), castOther, false, true},
	{"a closure to another type", castClosure, castReturns(castFunc), castOther, false, true},
	{"a struct to a function type", nil, types.NewStruct(nil, castStruct, types.BoxI32(1)), castFunc, false, true},
	{"an i32 to a function type", func(b *instr.Builder) { b.Emit(instr.I32_CONST, 7) }, nil, castFunc, false, false},
	{"a string to the string type", nil, types.String("hello"), types.TypeString(), true, false},
	{"a struct to the string type", nil, types.NewStruct(nil, castStruct, types.BoxI32(1)), types.TypeString(), false, false},
	{"null to the string type", func(b *instr.Builder) { b.Emit(instr.REF_NULL) }, nil, types.TypeString(), false, false},
	{"an i32 to the string type", func(b *instr.Builder) { b.Emit(instr.I32_CONST, 7) }, nil, types.TypeString(), false, false},
	{"an error to the error type", castError, nil, types.TypeError(), true, false},
	{"a string to the error type", nil, types.String("hello"), types.TypeError(), false, false},
}

// castClosure pushes the closure of constant 0, a function.
func castClosure(b *instr.Builder) { b.Emit(instr.CONST_GET, 0).Emit(instr.CLOSURE_NEW) }

// castError pushes an error.
func castError(b *instr.Builder) {
	b.Emit(instr.REF_NULL).Emit(instr.I32_CONST, 7).Emit(instr.ERROR_NEW)
}

// castReturns is a function that returns 5 of the type typ.
func castReturns(typ *types.FunctionType) *types.Function {
	return types.NewFunctionBuilder(typ).Emit(instr.I32_CONST, 5).Emit(instr.RETURN).MustBuild()
}

// castProgramOf is castProgram for c: its target is type 6, after castScalars.
func castProgramOf(t *testing.T, c castCase, body func(b *instr.Builder)) *program.Program {
	t.Helper()
	prog := castProgram(t, c.load, c.value, body)
	prog.Types = append(prog.Types, c.target)
	return prog
}

// indirectFibFunction is fib(n, self) = n < 2 ? n : fib(n-1, self)(n-1, self)
// + fib(n-2, self)(n-2, self), calling itself through param 1 (the callee
// arrives on the stack, not by CONST_GET) instead of constant 0.
func indirectFibFunction() *types.Function {
	b := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeAny()}, Returns: []types.Type{types.TypeI32()}})
	small := b.Label()
	b.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_LT_S)).BrIf(small)
	b.Append(
		instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_SUB),
		instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.CALL),
		instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_SUB),
		instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.CALL),
		instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN),
	)
	b.Bind(small).Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.RETURN))
	return b.MustBuild()
}

// incFunction returns its one parameter plus one.
func incFunction() *types.Function {
	b := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
	b.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN))
	return b.MustBuild()
}

// decFunction returns its one parameter minus one.
func decFunction() *types.Function {
	b := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
	b.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_SUB), instr.MustNew(instr.RETURN))
	return b.MustBuild()
}

// applyFunction calls fn(x) through param 1, a dynamic CALL.
func applyFunction() *types.Function {
	b := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeAny()}, Returns: []types.Type{types.TypeI32()}})
	b.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.CALL), instr.MustNew(instr.RETURN))
	return b.MustBuild()
}

// node is the struct type structs (below) allocates each iteration: an i32
// counter and an any-typed held reference.
func node() *types.StructType {
	return types.NewStructType(
		types.NewStructField(types.TypeI32(), types.FieldWithName("n")),
		types.NewStructField(types.TypeAny(), types.FieldWithName("held")),
	)
}

// links builds a chain of n default nodes, each holding the one before and its
// index, and leaves the last node's stamp on the stack. A nonnegative trap
// divides by zero in that iteration; spare also keeps one default struct of a
// second type, whose bin the loop never takes. Every node stays live to the
// end, so the heap a run leaves is a function of n alone.
func links(t *testing.T, n, trap int, spare bool) *program.Program {
	t.Helper()
	record := node()
	second := types.NewStructType(types.NewStructField(types.TypeI32()))
	b := instr.NewBuilder()
	loop, done, skip := b.Label(), b.Label(), b.Label()
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0)
	if spare {
		b.Emit(instr.STRUCT_NEW_DEFAULT, 1).Emit(instr.LOCAL_SET, 3)
	}
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(n)).Emit(instr.I32_GE_S).BrIf(done)
	if trap >= 0 {
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(trap)).Emit(instr.I32_NE).BrIf(skip)
		b.Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 0).Emit(instr.I32_DIV_S).Emit(instr.DROP)
		b.Bind(skip)
	}
	b.Emit(instr.STRUCT_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 2)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.STRUCT_SET)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.LOCAL_GET, 1).Emit(instr.STRUCT_SET)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 0).Emit(instr.STRUCT_GET)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithLocals(types.TypeI32(), record, record, second), program.WithTypes(record, second))
}

// chains builds a chain of n default arrays, each holding the one before in its
// first element, like benchmarks/fixtures/allocation-graph.mvm, and leaves the
// last array's length on the stack. The first split arrays have length short
// and the rest length long. Every array stays live to the end, so the heap a
// run leaves is a function of n alone.
func chains(t *testing.T, n, split, short, long int) *program.Program {
	t.Helper()
	array := types.NewArrayType(types.TypeAny())
	b := instr.NewBuilder()
	loop, done, wide, made := b.Label(), b.Label(), b.Label(), b.Label()
	b.Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 0)
	b.Emit(instr.I32_CONST, 1).Emit(instr.LOCAL_SET, 1)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, uint64(n)).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, uint64(split)).Emit(instr.I32_GE_S).BrIf(wide)
	b.Emit(instr.I32_CONST, uint64(uint32(short))).Br(made)
	b.Bind(wide).Emit(instr.I32_CONST, uint64(uint32(long)))
	b.Bind(made).Emit(instr.ARRAY_NEW_DEFAULT, 0)
	b.Emit(instr.DUP).Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.ARRAY_SET)
	b.Emit(instr.LOCAL_SET, 0)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 0).Emit(instr.ARRAY_LEN)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithLocals(array, types.TypeI32()), program.WithTypes(array))
}

// heapOf is the heap a finished run left: its length and every live count.
func heapOf(vm *interp.Interpreter) (int, []int) {
	counts := make([]int, vm.HeapLen()-1)
	for j := range counts {
		counts[j], _ = vm.RefCount(j + 1)
	}
	return vm.HeapLen(), counts
}

// liveOf is how many objects a finished run left alive.
func liveOf(vm *interp.Interpreter) int {
	_, counts := heapOf(vm)
	live := 0
	for _, count := range counts {
		if count > 0 {
			live++
		}
	}
	return live
}

// fits returns the smallest heap limit threaded code runs prog within. An
// unlimited Run's HeapLen bounds it, and a larger limit never fails where a
// smaller one passes, so it is searched by halves.
func fits(t *testing.T, prog *program.Program) int {
	t.Helper()
	unlimited := interp.MustNew(prog, interp.WithThreshold(-1))
	require.NoError(t, unlimited.Run(context.Background()))
	bound := unlimited.HeapLen()
	require.NoError(t, unlimited.Close())
	return 1 + sort.Search(bound, func(k int) bool {
		vm, err := interp.New(prog, interp.WithThreshold(-1), interp.WithHeapLimit(k+1))
		if err != nil {
			return false
		}
		defer vm.Close()
		return vm.Run(context.Background()) == nil
	})
}

// warm runs prog on vm until native code has run it, then resets vm.
func warm(t *testing.T, vm *interp.Interpreter, profiler *prof.Profiler) {
	t.Helper()
	poll(t, func() bool {
		_ = vm.Run(context.Background())
		vm.Reset()
		vm.Flush()
		return nativeEntries(profiler) > 0
	})
}

// wideArgFunction returns its i64 parameter plus one.
func wideArgFunction() *types.Function {
	b := instr.NewBuilder()
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I64_CONST, 1).Emit(instr.I64_ADD).Emit(instr.RETURN)
	code, err := b.Assemble()
	if err != nil {
		panic(err)
	}
	return &types.Function{
		Typ:  &types.FunctionType{Params: []types.Type{types.TypeI64()}, Returns: []types.Type{types.TypeI64()}},
		Code: instr.Marshal(code),
	}
}

// guardFunction is guard(s, x) = x + 100 / (limit - x), or, when throw, s
// thrown once x reaches limit. It never compiles, so a native caller always
// reaches it through ExitCall.
func guardFunction(limit int, throw bool) *types.Function {
	b := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeString(), types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
	raise := b.Label()
	b.Append(refuse()...)
	if throw {
		b.Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, uint64(limit)), instr.MustNew(instr.I32_GE_S)).BrIf(raise)
	}
	b.Append(
		instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 100), instr.MustNew(instr.I32_CONST, uint64(limit)), instr.MustNew(instr.LOCAL_GET, 1),
		instr.MustNew(instr.I32_SUB), instr.MustNew(instr.I32_DIV_S), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN),
	)
	b.Bind(raise).Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.THROW))
	return b.MustBuild()
}

// relayFunction is relay(s, x) = callee(s, x) + 1 through constant callee;
// when guarded, it never compiles.
func relayFunction(callee int, guarded bool) *types.Function {
	b := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeString(), types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
	if guarded {
		b.Append(refuse()...)
	}
	b.Append(
		instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.CONST_GET, uint64(callee)), instr.MustNew(instr.CALL),
		instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN),
	)
	return b.MustBuild()
}

// refuse returns a prologue that no unit whose code starts with it compiles,
// inside a loop not even the loop's OSR unit: taken is reached with an i32 from
// one branch and a reference from another, so the join widens it to a
// reference while the branch's fall-through successor keeps the i32, and
// successors that disagree on the kind of a stack slot make the translator
// decline the whole function (walker.edges). No run takes the reference edge,
// so the prologue allocates nothing. An instruction the translator declines
// would not do: it falls back instead.
func refuse() []instr.Instruction {
	b := instr.NewBuilder()
	null, taken, body := b.Label(), b.Label(), b.Label()
	b.Emit(instr.I32_CONST, 0).BrIf(null)
	b.Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 1).BrIf(taken)
	b.Emit(instr.DROP).Br(body)
	b.Bind(null).Emit(instr.REF_NULL).Br(taken)
	b.Bind(taken).Emit(instr.DROP)
	b.Bind(body)
	code, err := b.Assemble()
	if err != nil {
		panic(err)
	}
	return code
}

// loopFunction is loop(s, n) = callee(s, 0) + ... + callee(s, n-1) through
// constant callee, counting an inner loop to 8 before each call, so its own
// work pays for a served call; when global, it passes global 0 instead of
// s, which the call owns rather than lends.
func loopFunction(callee int, global bool) *types.Function {
	arg := instr.MustNew(instr.LOCAL_GET, 0)
	if global {
		arg = instr.MustNew(instr.GLOBAL_GET, 0)
	}
	b := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeString(), types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32(), types.TypeI32(), types.TypeI32())
	loop, done, count, counted := b.Label(), b.Label(), b.Label(), b.Label()
	b.Bind(loop).Append(instr.MustNew(instr.LOCAL_GET, 3), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_GE_S)).BrIf(done)
	b.Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 4))
	b.Bind(count).Append(instr.MustNew(instr.LOCAL_GET, 4), instr.MustNew(instr.I32_CONST, 8), instr.MustNew(instr.I32_GE_S)).BrIf(counted)
	b.Append(instr.MustNew(instr.LOCAL_GET, 4), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 4)).Br(count)
	b.Bind(counted).Append(
		arg, instr.MustNew(instr.LOCAL_GET, 3), instr.MustNew(instr.CONST_GET, uint64(callee)), instr.MustNew(instr.CALL),
		instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 2),
		instr.MustNew(instr.LOCAL_GET, 3), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 3),
	).Br(loop)
	b.Bind(done).Append(instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.RETURN))
	return b.MustBuild()
}

// bumpFunction is bump(s, x) = x + add.
func bumpFunction(add int) *types.Function {
	b := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeString(), types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
	b.Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, uint64(add)), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN))
	return b.MustBuild()
}

// relayDynamicFunction is relay(s, x, fn) = fn(s, x) through param 2, a
// dynamic CALL.
func relayDynamicFunction() *types.Function {
	b := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeString(), types.TypeI32(), types.TypeAny()}, Returns: []types.Type{types.TypeI32()}})
	b.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.CALL), instr.MustNew(instr.RETURN))
	return b.MustBuild()
}

// nativeEntries is the number of native entries at either tier.
func nativeEntries(profiler *prof.Profiler) float64 {
	baseline, _ := profiler.Metric("vm_jit_entries_total", prof.Label{Key: "tier", Value: "baseline"})
	optimized, _ := profiler.Metric("vm_jit_entries_total", prof.Label{Key: "tier", Value: "optimized"})
	return baseline + optimized
}

// fibFunction is fib(n) = n < 2 ? n : fib(n-1) + fib(n-2), calling itself
// through constant 0.
func fibFunction() *types.Function {
	b := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
	small := b.Label()
	b.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_LT_S)).BrIf(small)
	b.Append(
		instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_SUB), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
		instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_SUB), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
		instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN),
	)
	b.Bind(small).Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.RETURN))
	return b.MustBuild()
}

// popString pops vm's single stack value, returning its string content and
// live RefCount. It does not release the reference PopBoxed transfers, since
// the caller inspects RefCount before the VM closes.
func popString(vm *interp.Interpreter) (string, int, error) {
	boxed, err := vm.PopBoxed()
	if err != nil {
		return "", 0, err
	}
	loaded, err := vm.Load(boxed.Ref())
	if err != nil {
		return "", 0, err
	}
	s, ok := loaded.(types.String)
	if !ok {
		return "", 0, interp.ErrTypeMismatch
	}
	count, err := vm.RefCount(boxed.Ref())
	if err != nil {
		return "", 0, err
	}
	return string(s), count, nil
}

// popLoop pops what loopProgram leaves: s, reporting its live RefCount and
// releasing the reference PopBoxed hands over, then the sum under it.
func popLoop(vm *interp.Interpreter) (types.Value, int, error) {
	boxed, err := vm.PopBoxed()
	if err != nil {
		return nil, 0, err
	}
	count, err := vm.RefCount(boxed.Ref())
	if err != nil {
		return nil, 0, err
	}
	if err := vm.Release(boxed.Ref()); err != nil {
		return nil, 0, err
	}
	sum, err := vm.Pop()
	return sum, count, err
}

// errorsEqual reports whether got and want both carry an *interp.RuntimeError
// with the same cause and the same call stack.
func errorsEqual(got, want error) bool {
	var g, w *interp.RuntimeError
	return errors.As(got, &g) && errors.As(want, &w) && reflect.DeepEqual(g, w)
}

// fibCallsProgram calls fib(15) calls times, module locals [0] the counter
// and [1] the running sum, and leaves the sum on the stack.
func fibCallsProgram(t *testing.T, calls int) *program.Program {
	t.Helper()
	fib := fibFunction()
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(calls)).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.I32_CONST, 15).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32()), program.WithConstants(fib))
}

// fibFlatCallsProgram calls fib(15) calls times through straight-line module
// code, no back edge anywhere: unlike fibCallsProgram's own driving loop,
// module code here is never a loop header, so it can never itself OSR-enter
// and start dispatching fib's own calls through native-to-native CALLs,
// which promote's own entry counter (fed only by the interpreter's own
// CALL dispatch) would never see.
func fibFlatCallsProgram(t *testing.T, calls int) *program.Program {
	t.Helper()
	fib := fibFunction()
	b := instr.NewBuilder()
	for range calls {
		b.Emit(instr.I32_CONST, 15).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
	}
	b.Emit(instr.I32_CONST, 0)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithConstants(fib))
}

// indirectFibCallsProgram calls indirectFibFunction(n, self) calls times,
// module locals [0] the counter and [1] the running sum, and leaves the sum
// on the stack.
func indirectFibCallsProgram(t *testing.T, n, calls int) *program.Program {
	t.Helper()
	fib := indirectFibFunction()
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(calls)).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.I32_CONST, uint64(n)).Emit(instr.CONST_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32()), program.WithConstants(fib))
}

// applyProgram calls apply(i, inc) warm times, then apply(i, dec) warm times,
// through the same dynamic CALL site: a polymorphic callee at one ip.
// Constants are [apply, inc, dec]. Module locals [0] the counter and [1] the
// running sum, left on the stack.
func applyProgram(t *testing.T, warm int) *program.Program {
	t.Helper()
	b := instr.NewBuilder()
	for _, callee := range []uint64{1, 2} {
		loop, done := b.Label(), b.Label()
		b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0)
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(warm)).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, callee).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done)
	}
	b.Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32()),
		program.WithConstants(applyFunction(), incFunction(), decFunction()))
}

// lentProgram calls a(i) warm times through global 0 = inc, then warm times
// through global 0 = dec, the same polymorphic feedback and eventual refute
// applyProgram exercises, but one native-to-native call deeper: a's own call
// into apply lends its global-backed argument to apply's borrowed param 1,
// so a refute's deopt rebuilds two native activations, not one. Constants
// are [apply, a, inc, dec]. Module locals [0] the counter and [1] the
// running sum, left on the stack.
func lentProgram(t *testing.T, warm int) *program.Program {
	t.Helper()

	a := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
	a.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL), instr.MustNew(instr.RETURN))
	b := instr.NewBuilder()
	for _, callee := range []uint64{2, 3} {
		b.Emit(instr.CONST_GET, callee).Emit(instr.GLOBAL_SET, 0)
		loop, done := b.Label(), b.Label()
		b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0)
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(warm)).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 1).Emit(instr.CALL)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done)
	}
	b.Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32()), program.WithGlobals(types.TypeAny()),
		program.WithConstants(applyFunction(), a.MustBuild(), incFunction(), decFunction()))
}

// sumFunction is sum(n) = 0 + 1 + ... + n-1 over one parameter and two locals.
func sumFunction(t *testing.T) *types.Function {
	t.Helper()
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 2).Emit(instr.RETURN)
	code, err := b.Assemble()
	require.NoError(t, err)
	return &types.Function{
		Typ:    &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
		Locals: []types.Type{types.TypeI32(), types.TypeI32()},
		Code:   instr.Marshal(code),
	}
}

// divFunction returns 10 / n (i32), so a zero divisor traps inside the
// function body threaded, and inside native code as an ExitDeopt at the
// I32_DIV_S check.
func divFunction(t *testing.T) *types.Function {
	t.Helper()
	b := instr.NewBuilder()
	b.Emit(instr.I32_CONST, 10).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_DIV_S).Emit(instr.RETURN)
	code, err := b.Assemble()
	require.NoError(t, err)
	return &types.Function{
		Typ:  &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
		Code: instr.Marshal(code),
	}
}

// concatFunction returns the STRING_CONCAT of its two parameters. arm64's
// machine lowers no string opcode, so a compiled call to it always bridges:
// the interpreter performs STRING_CONCAT itself once native code exits.
func concatFunction(t *testing.T) *types.Function {
	t.Helper()
	b := instr.NewBuilder()
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.STRING_CONCAT).Emit(instr.RETURN)
	code, err := b.Assemble()
	require.NoError(t, err)
	return &types.Function{
		Typ:  &types.FunctionType{Params: []types.Type{types.TypeString(), types.TypeString()}, Returns: []types.Type{types.TypeString()}},
		Code: instr.Marshal(code),
	}
}

// texts grows a string by "ab" until it is 2n bytes long, re-deriving each
// "ab" through string.encode_utf32 and string.new_utf32 so the ops see
// borrowed, constant, and owned operands, and chains one struct per pass so
// the heap grows. An inner loop amortizes the bridges.
func texts(t *testing.T, n int) *program.Program {
	t.Helper()
	record := node()
	b := instr.NewBuilder()
	loop, done, inner, innerDone := b.Label(), b.Label(), b.Label(), b.Label()
	b.Emit(instr.CONST_GET, 0).Emit(instr.LOCAL_SET, 0)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.STRING_LEN).Emit(instr.LOCAL_TEE, 3)
	b.Emit(instr.I32_CONST, uint64(2*n)).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 2)
	b.Bind(inner)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 4).Emit(instr.I32_GE_S).BrIf(innerDone)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
	b.Br(inner)
	b.Bind(innerDone)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 1)
	b.Emit(instr.STRING_ENCODE_UTF32).Emit(instr.STRING_NEW_UTF32).Emit(instr.STRING_CONCAT).Emit(instr.LOCAL_SET, 0)
	b.Emit(instr.LOCAL_GET, 3).Emit(instr.LOCAL_GET, 1).Emit(instr.STRUCT_NEW, 0).Emit(instr.LOCAL_SET, 1)
	b.Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 0)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithLocals(types.TypeString(), record, types.TypeI32(), types.TypeI32()), program.WithTypes(record),
		program.WithConstants(types.String(""), types.String("ab")))
}

// store loops a module-level header, overwriting an any local with a ref
// and then an i32 each pass. Native OpStore must release the ref.
func store(t *testing.T, n int) *program.Program {
	t.Helper()
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(n)).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.CONST_GET, 0).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithLocals(types.TypeI32(), types.TypeAny()), program.WithConstants(types.String("leaked")))
}

// fnvProgram calls fnvFunction(n) once, leaving its wide result on the
// stack; constants follow the function in the pool.
func fnvProgram(t *testing.T, n int, op instr.Opcode, operand uint64, constants ...types.Value) *program.Program {
	t.Helper()
	b := instr.NewBuilder()
	b.Emit(instr.I32_CONST, uint64(n)).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	code, err := b.Assemble()
	require.NoError(t, err)
	fnBuilder := instr.NewBuilder()
	loop, done := fnBuilder.Label(), fnBuilder.Label()
	fnBuilder.Emit(op, operand).Emit(instr.LOCAL_SET, 1)
	fnBuilder.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 2)
	fnBuilder.Bind(loop)
	fnBuilder.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_GE_S).BrIf(done)
	fnBuilder.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 2).Emit(instr.I32_TO_I64_U).Emit(instr.I64_XOR)
	fnBuilder.Emit(instr.I64_CONST, 1099511628211).Emit(instr.I64_MUL).Emit(instr.LOCAL_SET, 1)
	fnBuilder.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
	fnBuilder.Br(loop)
	fnBuilder.Bind(done).Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
	fnCode, err := fnBuilder.Assemble()
	require.NoError(t, err)
	fn := &types.Function{
		Typ:    &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI64()}},
		Locals: []types.Type{types.TypeI64(), types.TypeI32()},
		Code:   instr.Marshal(fnCode),
	}
	return program.New(code, program.WithConstants(append([]types.Value{fn}, constants...)...))
}

// refArrayProgram warms readWrite(arr) warm times, where readWrite reads
// element 0 (retaining it), releases it, writes a fresh string into element
// 0 (releasing the old element, adopting the new one), and returns the new
// element: array.get and array.set over KindRef elements, whose ownership
// this proves through RefCount. Constant 1 is a two-element ref array whose
// elements are throwaway strings the warmup loop replaces every time.
func refArrayProgram(t *testing.T, warm int) *program.Program {
	t.Helper()
	rw := types.NewFunctionBuilder(&types.FunctionType{
		Params: []types.Type{types.NewArrayType(types.TypeAny())}, Returns: []types.Type{types.TypeAny()},
	})
	rw.Append(
		instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET), instr.MustNew(instr.DROP),
		instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0),
		instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.STRING_CONCAT),
		instr.MustNew(instr.ARRAY_SET),
		instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET),
		instr.MustNew(instr.RETURN),
	)
	rwFn := rw.MustBuild()

	arr := types.NewArray(nil, types.NewArrayType(types.TypeAny()), 2)
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(warm)).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.CONST_GET, 3).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.CONST_GET, 3).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithLocals(types.TypeI32()),
		program.WithConstants(rwFn, types.String("held-"), types.String("open"), arr))
}

// structTreeProgram warms sumTree(node) warm times, walking a 3-node linked
// list of structs {value i32, next any} through struct.get on both fields
// and ref.is_null as the loop condition, summing value. Constants are
// [walkFn, leaf(10), mid(20), root(30)]; the module's own code links
// root->mid->leaf->null once, through struct.set, before ever calling
// walkFn, since a struct constant's heap address exists only once the
// interpreter loads it.
func structTreeProgram(t *testing.T, warm int) *program.Program {
	t.Helper()
	record := types.NewStructType(types.NewStructField(types.TypeI32(), types.FieldWithName("value")), types.NewStructField(types.TypeAny(), types.FieldWithName("next")))

	record.Fields[1].Type = record

	walk := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{record}, Returns: []types.Type{types.TypeI32()}})
	header, done := walk.Label(), walk.Label()
	walk.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_SET, 1))
	walk.Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 2))
	walk.Bind(header)
	walk.Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.REF_IS_NULL)).BrIf(done)
	walk.Append(instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.STRUCT_GET), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 2))
	walk.Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.STRUCT_GET), instr.MustNew(instr.LOCAL_SET, 1))
	walk.Br(header)
	walk.Bind(done).Append(instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.RETURN))
	walkFn := walk.MustBuild()
	walkFn.Locals = []types.Type{record, types.TypeI32()}

	leaf := types.NewStruct(nil, record, types.BoxI32(10), types.BoxedNull)
	mid := types.NewStruct(nil, record, types.BoxI32(20), types.BoxedNull)
	root := types.NewStruct(nil, record, types.BoxI32(30), types.BoxedNull)

	b := instr.NewBuilder()
	b.Emit(instr.CONST_GET, 3).Emit(instr.I32_CONST, 1).Emit(instr.CONST_GET, 2).Emit(instr.STRUCT_SET)
	b.Emit(instr.CONST_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.CONST_GET, 1).Emit(instr.STRUCT_SET)
	loop, done2 := b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(warm)).Emit(instr.I32_GE_S).BrIf(done2)
	b.Emit(instr.CONST_GET, 3).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done2).Emit(instr.CONST_GET, 3).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithLocals(types.TypeI32()),
		program.WithTypes(record), program.WithConstants(walkFn, leaf, mid, root))
}

// loopProgram stores s, constant 2, in global 0, calls constant 1 as f(s, n)
// warm times, then f(s, final) once, and leaves the running sum under s.
// When try, the last call sits in a Try region whose handler drops the
// exception and leaves -1.
func loopProgram(t *testing.T, warm, n, final int, try bool, constants ...types.Value) *program.Program {
	t.Helper()
	b := instr.NewBuilder()
	loop, done, start, end, catch, after := b.Label(), b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
	b.Emit(instr.CONST_GET, 2).Emit(instr.GLOBAL_SET, 0)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(warm)).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.CONST_GET, 2).Emit(instr.I32_CONST, uint64(n)).Emit(instr.CONST_GET, 1).Emit(instr.CALL)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done)
	b.Bind(start).Emit(instr.CONST_GET, 2).Emit(instr.I32_CONST, uint64(final)).Emit(instr.CONST_GET, 1).Emit(instr.CALL)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD)
	if try {
		b.Br(after)
		b.Bind(end)
		b.Bind(catch).Emit(instr.DROP).Emit(instr.I32_CONST, uint64(math.MaxUint32))
		b.Try(start, end, catch, 2)
	}
	b.Bind(after).Emit(instr.CONST_GET, 2)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32()), program.WithGlobals(types.TypeString()), program.WithConstants(constants...), program.WithHandlers(b.Handlers()...))
}

// mixedProgram calls relay(s, i, bump) warm times, bump alternating between
// two functions of one signature by i's low bit through the same dynamic
// CALL site; when other, it then calls relay once more with a function of
// another signature. Constants are [relay, bump1, bump3, s, pair]. Module
// locals [0] the counter, [1] the running sum, and [2] s, left under the sum
// on the stack.
func mixedProgram(t *testing.T, warm int, other bool) *program.Program {
	t.Helper()
	b := instr.NewBuilder()
	loop, done, high, chosen := b.Label(), b.Label(), b.Label(), b.Label()
	b.Emit(instr.CONST_GET, 3).Emit(instr.LOCAL_SET, 2)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(warm)).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 0)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_AND).BrIf(high)
	b.Emit(instr.CONST_GET, 1).Br(chosen)
	b.Bind(high).Emit(instr.CONST_GET, 2)
	b.Bind(chosen).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done)
	if other {
		b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 4).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	}
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 2)
	code, err := b.Assemble()
	require.NoError(t, err)
	pairBuilder := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
	pairBuilder.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 100), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN))
	pair := pairBuilder.MustBuild()
	return program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32(), types.TypeString()),
		program.WithConstants(relayDynamicFunction(), bumpFunction(1), bumpFunction(3), types.String("s"), pair))
}

// tailRefProgram calls tailRefFunction(n, 0, "held") through a wrapper that
// lends it its own ref parameter, and leaves the result; constant 1 is the
// string the call carries.
func tailRefProgram(t *testing.T, n int) *program.Program {
	t.Helper()
	b := instr.NewBuilder()
	b.Emit(instr.I32_CONST, uint64(uint32(n))).Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.RETURN)
	code, err := b.Assemble()
	require.NoError(t, err)
	wrapper := &types.Function{
		Typ:  &types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI32()}},
		Code: instr.Marshal(code),
	}
	b = instr.NewBuilder()
	b.Emit(instr.CONST_GET, 1).Emit(instr.CONST_GET, 2).Emit(instr.CALL)
	code, err = b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithConstants(tailRefFunction(t), types.String("held"), wrapper))
}

// tailRefFunction is sum(n, acc, held) = n == 0 ? acc : sum(n-1, acc+n, held),
// a self tail call through constant 0 that carries a ref parameter and parks
// it in a ref local first, so the call must release the old ref slots.
func tailRefFunction(t *testing.T) *types.Function {
	t.Helper()
	b := instr.NewBuilder()
	base := b.Label()
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.I32_EQ).BrIf(base)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_SET, 3)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.CONST_GET, 0).Emit(instr.RETURN_CALL)
	b.Bind(base).Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
	code, err := b.Assemble()
	require.NoError(t, err)
	return &types.Function{
		Typ:    &types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeI32(), types.TypeAny()}, Returns: []types.Type{types.TypeI32()}},
		Locals: []types.Type{types.TypeAny()},
		Code:   instr.Marshal(code),
	}
}

// pingPongProgram calls ping(n, 0, "held") and leaves the result. ping and
// pong (constants 0 and 1) sum n down to 0 by tail calling each other with a
// ref parameter parked in a ref local; constant 2 is the string they carry.
// pong divides by zero at n == slow, which deoptimizes native code inside
// pong and fails the Run. A dynamic program enters ping through a ref
// parameter its call owns; the other names ping as a constant, which its
// call borrows.
func pingPongProgram(t *testing.T, n, slow int, dynamic bool) *program.Program {
	t.Helper()
	member := func(other uint64, slow int) *types.Function {
		b := instr.NewBuilder()
		base, rare, next := b.Label(), b.Label(), b.Label()
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.I32_EQ).BrIf(base)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(uint32(slow))).Emit(instr.I32_EQ).BrIf(rare)
		b.Bind(next)
		b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_SET, 3)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD)
		b.Emit(instr.LOCAL_GET, 2).Emit(instr.CONST_GET, other).Emit(instr.RETURN_CALL)
		b.Bind(base).Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
		b.Bind(rare).Emit(instr.I32_CONST, 10).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(uint32(slow))).Emit(instr.I32_SUB).Emit(instr.I32_DIV_S).Emit(instr.LOCAL_SET, 1).Br(next)
		code, err := b.Assemble()
		require.NoError(t, err)
		return &types.Function{
			Typ:    &types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeI32(), types.TypeAny()}, Returns: []types.Type{types.TypeI32()}},
			Locals: []types.Type{types.TypeAny()},
			Code:   instr.Marshal(code),
		}
	}
	b := instr.NewBuilder()
	b.Emit(instr.I32_CONST, uint64(uint32(n))).Emit(instr.I32_CONST, 0)
	var params []types.Type
	var main *instr.Builder
	if dynamic {
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.CALL).Emit(instr.RETURN)
		params = []types.Type{types.TypeAny(), types.TypeAny()}
		main = instr.NewBuilder()
		main.Emit(instr.CONST_GET, 0).Emit(instr.CONST_GET, 2).Emit(instr.CONST_GET, 3).Emit(instr.CALL)
	} else {
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.RETURN)
		params = []types.Type{types.TypeAny()}
		main = instr.NewBuilder()
		main.Emit(instr.CONST_GET, 2).Emit(instr.CONST_GET, 3).Emit(instr.CALL)
	}
	code, err := b.Assemble()
	require.NoError(t, err)
	wrapper := &types.Function{
		Typ:  &types.FunctionType{Params: params, Returns: []types.Type{types.TypeI32()}},
		Code: instr.Marshal(code),
	}
	entry, err := main.Assemble()
	require.NoError(t, err)
	return program.New(entry, program.WithConstants(member(1, -1), member(0, slow), types.String("held"), wrapper))
}

// memberGuardProgram calls ping(n, 0, null) and leaves the result. ping and
// pong (constants 0 and 1) sum n down to 0 by tail calling each other with an
// array parameter; at n == slow pong reads an element of it, a container
// guard native code compiles in pong alone and that the null array refutes.
func memberGuardProgram(t *testing.T, n, slow int) *program.Program {
	t.Helper()
	array := types.NewArrayType(types.TypeI32())
	member := func(other uint64, slow int) *types.Function {
		b := instr.NewBuilder()
		base, rare, next := b.Label(), b.Label(), b.Label()
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.I32_EQ).BrIf(base)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(uint32(slow))).Emit(instr.I32_EQ).BrIf(rare)
		b.Bind(next)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD)
		b.Emit(instr.LOCAL_GET, 2).Emit(instr.CONST_GET, other).Emit(instr.RETURN_CALL)
		b.Bind(base).Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
		b.Bind(rare).Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET).Emit(instr.LOCAL_SET, 1).Br(next)
		code, err := b.Assemble()
		require.NoError(t, err)
		return &types.Function{
			Typ:  &types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeI32(), array}, Returns: []types.Type{types.TypeI32()}},
			Code: instr.Marshal(code),
		}
	}
	b := instr.NewBuilder()
	b.Emit(instr.I32_CONST, uint64(uint32(n))).Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(instr.Unmarshal(instr.Marshal(code)), program.WithLocals(array), program.WithConstants(member(1, -1), member(0, slow)))
}

// iterativeFibProgram computes the nth Fibonacci number in a module-level
// loop, carrying every value in locals so the loop header's own operand
// stack is empty: a module-code OSR site, address 0 included.
func iterativeFibProgram(t *testing.T, n int) *program.Program {
	t.Helper()
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0)
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.I32_CONST, 1).Emit(instr.LOCAL_SET, 2)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(n)).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 2).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 3)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.LOCAL_GET, 3).Emit(instr.LOCAL_SET, 2)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32(), types.TypeI32(), types.TypeI32()))
}

// concat runs an address-0 loop with one unpromoted any local beside four
// promoted i32 locals. STRING_CONCAT bridges with the locals live in the exit map.
func concat(t *testing.T, n int) *program.Program {
	t.Helper()
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Emit(instr.CONST_GET, 0).Emit(instr.LOCAL_SET, 0)
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 2)
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 3)
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 4)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, uint64(n)).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
	b.Emit(instr.LOCAL_GET, 3).Emit(instr.I32_CONST, 3).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 3)
	b.Emit(instr.LOCAL_GET, 4).Emit(instr.I32_CONST, 7).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 4)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 1).Emit(instr.STRING_CONCAT).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 3).Emit(instr.I32_ADD).Emit(instr.LOCAL_GET, 4).Emit(instr.I32_ADD)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithLocals(types.TypeAny(), types.TypeI32(), types.TypeI32(), types.TypeI32(), types.TypeI32()),
		program.WithConstants(types.String("seed-"), types.String("tail")))
}

// deopt loops at module level over n calls of f(i) = i, except f(k), which
// adds the length of a constant concatenated with itself: an operation native
// code bridges, so f's native code leaves there while the loop's
// promoted locals live in the caller's native frame.
func deopt(t *testing.T, n, k int) *program.Program {
	t.Helper()
	fb := instr.NewBuilder()
	slow := fb.Label()
	fb.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(k)).Emit(instr.I32_EQ).BrIf(slow)
	fb.Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
	fb.Bind(slow).Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 1).Emit(instr.CONST_GET, 1).Emit(instr.STRING_CONCAT).Emit(instr.STRING_LEN).Emit(instr.I32_ADD).Emit(instr.RETURN)
	fcode, err := fb.Assemble()
	require.NoError(t, err)
	f := &types.Function{
		Typ:  &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
		Code: instr.Marshal(fcode),
	}

	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	for slot := range 4 {
		b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, uint64(slot))
	}
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(n)).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 3).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	b.Emit(instr.LOCAL_GET, 3).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 3)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 2).Emit(instr.I32_ADD).Emit(instr.LOCAL_GET, 3).Emit(instr.I32_ADD)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32(), types.TypeI32(), types.TypeI32()),
		program.WithConstants(f, types.String("abc")))
}

// descent calls g(0, f) warm times through f = inc, then warm times through
// f = dec. g(i, f) is (i+7) + g(i+1, f) below depth 4 and f(i) at it, so the
// refuted dynamic CALL deopts five native activations deep, each holding a
// spilled operand. Constants are [g, inc, dec]. Module locals [0] the counter
// and [1] the running sum, left on the stack.
func descent(t *testing.T, warm int) *program.Program {
	t.Helper()
	g := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeAny()}, Returns: []types.Type{types.TypeI32()}})
	deeper := g.Label()
	g.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 4), instr.MustNew(instr.I32_NE)).BrIf(deeper)
	g.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.CALL), instr.MustNew(instr.RETURN))
	g.Bind(deeper).Append(
		instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.I32_ADD),
		instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD),
		instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
		instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN),
	)

	b := instr.NewBuilder()
	for _, callee := range []uint64{1, 2} {
		loop, done := b.Label(), b.Label()
		b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0)
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(warm)).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.I32_CONST, 0).Emit(instr.CONST_GET, callee).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done)
	}
	b.Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32()),
		program.WithConstants(g.MustBuild(), incFunction(), decFunction()))
}

// counterProgram builds one closure over an i32 counter and a string, calls
// it 64 times from loop-free module code, and leaves the last call's
// results: the ClosureCounter shape.
func counterProgram(t *testing.T) *program.Program {
	t.Helper()
	fn := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeString(), types.TypeI32()}}).
		Captures(types.TypeI32(), types.TypeString()).
		Append(
			instr.MustNew(instr.UPVAL_GET, 1), instr.MustNew(instr.UPVAL_SET, 1), instr.MustNew(instr.UPVAL_GET, 1),
			instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.DUP), instr.MustNew(instr.UPVAL_SET, 0),
			instr.MustNew(instr.RETURN),
		).MustBuild()
	b := instr.NewBuilder()
	b.Emit(instr.I32_CONST, 0).Emit(instr.CONST_GET, 1).Emit(instr.CONST_GET, 0).Emit(instr.CLOSURE_NEW).Emit(instr.LOCAL_SET, 0)
	for range 64 {
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.CALL).Emit(instr.DROP).Emit(instr.DROP)
	}
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.CALL)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithLocals(types.TypeAny()), program.WithConstants(fn, types.String("held")))
}

// fib loops at module level and calls fib(8). Once the header is native,
// the callee enters native code directly and its prologue counts every entry.
func fib(t *testing.T, n int) *program.Program {
	t.Helper()
	fib := fibFunction()
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(n)).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.I32_CONST, 8).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 0)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(fib))
}

// requireNative requires nativeEndings' native ending to equal threaded's.
func requireNative(t *testing.T, prog *program.Program) {
	t.Helper()
	want, got := nativeEndings(t, prog)
	require.Equal(t, want, got)
}

// over is exits' bridges past limit and its deopts.
func over(exits map[string]float64, limit int) exceeded {
	return exceeded{max(exits["bridge"]-float64(limit), 0), exits["deopt"]}
}

// requireNatives is requireNative for each of progs, compared in one
// assertion so a mismatch names its input.
func requireNatives(t *testing.T, progs []nativeProg) {
	t.Helper()
	type outcome struct {
		Name   string
		Ending ending
	}
	var want, got []outcome
	for _, p := range progs {
		w, g := nativeEndings(t, p.prog)
		want, got = append(want, outcome{p.name, w}), append(got, outcome{p.name, g})
	}
	require.Equal(t, want, got)
}

// nativeEndings runs prog threaded, then under the optimizing tier until a Run
// enters native code and never bridges or deopts, and returns threaded's ending
// and that Run's.
func nativeEndings(t *testing.T, prog *program.Program) (want, got ending) {
	t.Helper()

	threaded := interp.MustNew(prog, interp.WithThreshold(-1))
	defer threaded.Close()
	require.NoError(t, seedCell(threaded, prog))
	require.NoError(t, threaded.Run(context.Background()))
	value, err := threaded.Pop()
	require.NoError(t, err)
	want = ending{plain(value), make([]int, threaded.HeapLen()-1)}
	for i := range want.counts {
		want.counts[i], _ = threaded.RefCount(i + 1)
	}

	profiler := prof.New()
	vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
	defer vm.Close()
	var priorBridges, priorDeopts, priorEntries, bridges, deopts, entries float64
	poll(t, func() bool {
		if err = seedCell(vm, prog); err != nil {
			return true
		}
		if err = vm.Run(context.Background()); err != nil {
			return true
		}
		if value, err = vm.Pop(); err != nil {
			return true
		}
		got = ending{plain(value), make([]int, vm.HeapLen()-1)}
		for i := range got.counts {
			got.counts[i], _ = vm.RefCount(i + 1)
		}
		vm.Reset()
		vm.Flush()
		total, _ := profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "bridge"})
		bridges, priorBridges = total-priorBridges, total
		total, _ = profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "deopt"})
		deopts, priorDeopts = total-priorDeopts, total
		total = nativeEntries(profiler)
		entries, priorEntries = total-priorEntries, total
		return entries > 0 && bridges == 0 && deopts == 0
	})
	require.NoError(t, err)
	return want, got
}

// requireFallsBack compares f(0, arg) against threaded and requires it to
// fall back natively, run after run, where f(n, x) counts n up to 8 by a loop,
// native work, then runs body, which leaves an i32 that may fall back, and
// returns their sum. The program's types are i32, then what body names. args
// is the module's constants after f and constants, and the call's argument x
// when present; the module never compiles, so a native entry is f's.
func requireFallsBack(t *testing.T, args, constants []types.Value, body func(b *instr.Builder)) {
	t.Helper()
	fb := instr.NewBuilder()
	count, loopBody := fb.Label(), fb.Label()
	fb.Bind(count).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 8).Emit(instr.I32_GE_S).BrIf(loopBody)
	fb.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(count)
	fb.Bind(loopBody)
	body(fb)
	fb.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.RETURN)
	fcode, err := fb.Assemble()
	require.NoError(t, err)
	f := &types.Function{
		Typ:  &types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeAny()}, Returns: []types.Type{types.TypeI32()}},
		Code: instr.Marshal(fcode),
	}

	b := instr.NewBuilder()
	b.Append(refuse()...)
	b.Emit(instr.I32_CONST, 0)
	if len(args) > 0 {
		b.Emit(instr.CONST_GET, uint64(1+len(constants)))
	} else {
		b.Emit(instr.REF_NULL)
	}
	b.Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	code, err := b.Assemble()
	require.NoError(t, err)
	module := append([]types.Value{f}, constants...)
	module = append(module, args...)
	prog := program.New(code, program.WithTypes(types.TypeI32(), fallbackArray, fallbackStruct, fallbackMap), program.WithConstants(module...))

	compareNative(t, prog)
	requireFallback(t, prog)
}

// requireFallback requires prog to take a fallback exit natively and match
// threaded, run after run. A guard that refutes instead is judged by feedback:
// its tier fails within tolerance exits, so native code stops being entered.
func requireFallback(t *testing.T, prog *program.Program) {
	t.Helper()
	const runs = 50
	want := runProgram(t, prog)
	profiler := prof.New()
	vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
	defer vm.Close()
	var got types.Value
	var err error
	poll(t, func() bool {
		got, err = cycle(vm)
		return err != nil || !sameValue(want, got) || nativeEntries(profiler) > 0 && exitsOf(profiler)["deopt"] > 0
	})
	require.NoError(t, err)
	requireEqualValue(t, want, got)
	entries, deopts := nativeEntries(profiler), exitsOf(profiler)["deopt"]
	for range runs {
		got, err = cycle(vm)
		require.NoError(t, err)
		requireEqualValue(t, want, got)
	}
	require.GreaterOrEqual(t, nativeEntries(profiler)-entries, float64(runs), "every run still enters native code")
	require.GreaterOrEqual(t, exitsOf(profiler)["deopt"]-deopts, float64(runs), "every run still falls back")
}

// runProgram runs prog threaded and returns the single value it leaves on
// the stack.
func runProgram(t *testing.T, prog *program.Program) types.Value {
	t.Helper()
	vm := interp.MustNew(prog, interp.WithThreshold(-1))
	defer vm.Close()
	require.NoError(t, vm.Run(context.Background()))
	v, err := vm.Pop()
	require.NoError(t, err)
	return v
}

// runProgramErr runs prog threaded with opts and returns Run's error.
func runProgramErr(t *testing.T, prog *program.Program, opts ...interp.Option) error {
	t.Helper()
	vm := interp.MustNew(prog, opts...)
	defer vm.Close()
	return vm.Run(context.Background())
}

// runProgramString runs prog threaded and returns the single stack ref
// value it leaves, as its string content and live RefCount.
func runProgramString(t *testing.T, prog *program.Program) (string, int) {
	t.Helper()
	vm := interp.MustNew(prog, interp.WithThreshold(-1))
	defer vm.Close()
	require.NoError(t, vm.Run(context.Background()))
	value, count, err := popString(vm)
	require.NoError(t, err)
	return value, count
}

// leafSumProgram sums leaf(i+1, d) for i in [0, 64), d global 0: leaf(a, b)
// is a/b + a, which traps for b == 0. It returns the program and the leaf's
// type. Called directly, leaf is constant 0; called indirectly, global 1
// holds the callee and constants 0 and 1 are leaf and its sibling a-b.
func leafSumProgram(t *testing.T, indirect bool) *program.Program {
	t.Helper()
	typ := &types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}
	leaf := types.NewFunctionBuilder(typ)
	leaf.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_DIV_S).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.RETURN)
	sibling := types.NewFunctionBuilder(typ)
	sibling.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_SUB).Emit(instr.RETURN)

	params := []types.Type{types.TypeI32(), types.TypeI32()}
	if indirect {
		params = append(params, typ)
	}
	sum := types.NewFunctionBuilder(&types.FunctionType{Params: params, Returns: []types.Type{types.TypeI32()}})
	sum.Locals(types.TypeI32(), types.TypeI32())
	i, acc := uint64(len(params)), uint64(len(params)+1)
	loop, done := sum.Label(), sum.Label()
	sum.Bind(loop)
	sum.Emit(instr.LOCAL_GET, i).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_GE_S).BrIf(done)
	sum.Emit(instr.LOCAL_GET, i).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_GET, 1)
	if indirect {
		sum.Emit(instr.LOCAL_GET, 2)
	} else {
		sum.Emit(instr.CONST_GET, 0)
	}
	sum.Emit(instr.CALL).Emit(instr.LOCAL_GET, acc).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, acc)
	sum.Emit(instr.LOCAL_GET, i).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, i).Br(loop)
	sum.Bind(done).Emit(instr.LOCAL_GET, acc).Emit(instr.RETURN)

	b := instr.NewBuilder()
	b.Emit(instr.I32_CONST, 64).Emit(instr.GLOBAL_GET, 0)
	if indirect {
		b.Emit(instr.GLOBAL_GET, 1)
	}
	b.Emit(instr.CONST_GET, 2).Emit(instr.CALL)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code,
		program.WithConstants(leaf.MustBuild(), sibling.MustBuild(), sum.MustBuild()),
		program.WithGlobals(types.TypeI32(), typ))
}

// exitsOf is the exits profiler has counted so far, by kind.
func exitsOf(profiler *prof.Profiler) map[string]float64 {
	out := map[string]float64{}
	for _, kind := range exitKinds {
		out[kind], _ = profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: kind})
	}
	return out
}

// castCall compares a call of a function that adds its two any arguments as
// i64 behind a ref.test branch and joins a guest call on every miss, for the
// operands a and b push; constant 2 is the string "x". The callee is a guest
// function: a host callee at a dynamic CALL is not speculated, so its miss
// path would deopt.
func castCall(t *testing.T, a, b func(b *instr.Builder)) {
	t.Helper()
	anys := &types.FunctionType{Params: []types.Type{types.TypeAny(), types.TypeAny()}, Returns: []types.Type{types.TypeAny()}}
	slow := types.NewFunctionBuilder(anys)
	slow.Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
	sum := types.NewFunctionBuilder(anys)
	slowA, slowB, over, join := sum.Label(), sum.Label(), sum.Label(), sum.Label()
	sum.Emit(instr.LOCAL_GET, 0).Emit(instr.DUP).Emit(instr.REF_TEST, 3).Emit(instr.I32_EQZ).BrIf(slowA)
	sum.Emit(instr.REF_CAST, 3)
	sum.Emit(instr.LOCAL_GET, 1).Emit(instr.DUP).Emit(instr.REF_TEST, 3).Emit(instr.I32_EQZ).BrIf(slowB)
	sum.Emit(instr.REF_CAST, 3)
	sum.Emit(instr.I64_ADD_OVF_S).BrIf(over).Br(join)
	call := sum.Label()
	sum.Bind(slowB).Emit(instr.DROP).Emit(instr.DROP).Br(call)
	sum.Bind(over).Emit(instr.DROP).Br(call)
	sum.Bind(slowA).Emit(instr.DROP)
	sum.Bind(call).Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	sum.Bind(join).Emit(instr.RETURN)

	main := instr.NewBuilder()
	a(main)
	b(main)
	main.Emit(instr.CONST_GET, 1).Emit(instr.CALL)
	code, err := main.Assemble()
	require.NoError(t, err)
	exits := compareNative(t, program.New(code,
		program.WithConstants(slow.MustBuild(), sum.MustBuild(), types.String("x")),
		program.WithTypes(castScalars...)))
	require.Zero(t, exits["bridge"])
	require.Zero(t, exits["deopt"])
}

// castCheckedCall compares a call of a function that adds its two any
// arguments as i64 behind ref.test and joins a call returning any on the slow
// path, for the operands a and b push, and requires the sum to box exactly
// when boxes.
func castCheckedCall(t *testing.T, a, b func(b *instr.Builder), boxes bool) {
	t.Helper()
	anys := &types.FunctionType{Params: []types.Type{types.TypeAny(), types.TypeAny()}, Returns: []types.Type{types.TypeAny()}}
	slow := types.NewFunctionBuilder(anys)
	slow.Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
	sum := types.NewFunctionBuilder(anys)
	slowPath, over, join := sum.Label(), sum.Label(), sum.Label()
	sum.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_TEST, 3).Emit(instr.LOCAL_GET, 1).Emit(instr.REF_TEST, 3).Emit(instr.I32_AND).Emit(instr.I32_EQZ).BrIf(slowPath)
	sum.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, 3).Emit(instr.LOCAL_GET, 1).Emit(instr.REF_CAST, 3).Emit(instr.I64_ADD_OVF_S).BrIf(over).Br(join)
	sum.Bind(over).Emit(instr.DROP)
	sum.Bind(slowPath).Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	sum.Bind(join).Emit(instr.RETURN)

	main := instr.NewBuilder()
	a(main)
	b(main)
	main.Emit(instr.CONST_GET, 1).Emit(instr.CALL)
	code, err := main.Assemble()
	require.NoError(t, err)
	exits := compareNative(t, program.New(code,
		program.WithConstants(slow.MustBuild(), sum.MustBuild()),
		program.WithTypes(castScalars...)))
	require.Zero(t, exits["bridge"])
	require.Zero(t, exits["deopt"])
	require.Equal(t, boxes, exits["box"] > 0)
}

// castCheckedSum returns a loop that adds the i64 operands a and b push, held
// in any locals, with ref.test and ref.cast, and digests the sum.
func castCheckedSum(t *testing.T, a, b func(b *instr.Builder)) *program.Program {
	t.Helper()
	main := instr.NewBuilder()
	loop, done, slow, over := main.Label(), main.Label(), main.Label(), main.Label()
	a(main)
	main.Emit(instr.LOCAL_SET, 0)
	b(main)
	main.Emit(instr.LOCAL_SET, 1)
	main.Bind(loop)
	main.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, castLoops).Emit(instr.I32_GE_S).BrIf(done)
	main.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_TEST, 3).Emit(instr.LOCAL_GET, 1).Emit(instr.REF_TEST, 3).Emit(instr.I32_AND).Emit(instr.I32_EQZ).BrIf(slow)
	main.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, 3).Emit(instr.LOCAL_GET, 1).Emit(instr.REF_CAST, 3).Emit(instr.I64_ADD_OVF_S).BrIf(over)
	main.Emit(instr.DUP).Emit(instr.I64_TO_I32).Emit(instr.LOCAL_GET, 3).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 3)
	main.Emit(instr.I64_CONST, 56).Emit(instr.I64_SHR_S).Emit(instr.I64_TO_I32).Emit(instr.LOCAL_GET, 3).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 3)
	main.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2).Br(loop)
	main.Bind(over).Emit(instr.DROP).Emit(instr.I32_CONST, 1).Emit(instr.LOCAL_SET, 3).Br(done)
	main.Bind(slow).Emit(instr.I32_CONST, 2).Emit(instr.LOCAL_SET, 3)
	main.Bind(done).Emit(instr.LOCAL_GET, 3)
	code, err := main.Assemble()
	require.NoError(t, err)
	return program.New(code,
		program.WithLocals(types.TypeAny(), types.TypeAny(), types.TypeI32(), types.TypeI32()),
		program.WithTypes(castScalars...))
}

// castProgram returns a program that stores the operand load pushes (constant
// 0 when nil, holding value) in local 0, then runs body castLoops times and
// sums what it leaves as an i32 in local 2.
func castProgram(t *testing.T, load func(b *instr.Builder), value types.Value, body func(b *instr.Builder)) *program.Program {
	t.Helper()
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	cell, isCell := value.(heapCell)
	if !isCell {
		if load == nil {
			load = func(b *instr.Builder) { b.Emit(instr.CONST_GET, 0) }
		}
		load(b)
		b.Emit(instr.LOCAL_SET, 0)
	}
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, castLoops).Emit(instr.I32_GE_S).BrIf(done)
	body(b)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 2)
	code, err := b.Assemble()
	require.NoError(t, err)
	opts := []func(*program.Program){program.WithLocals(types.TypeAny(), types.TypeI32(), types.TypeI32(), types.TypeI32()), program.WithTypes(castScalars...)}
	if value != nil && !isCell {
		opts = append(opts, program.WithConstants(value))
	}
	prog := program.New(code, opts...)
	if isCell {
		castCells.Store(prog, cell.Value)
	}
	return prog
}

// i64Const returns a load of the i64 v.
func i64Const(v int64) func(b *instr.Builder) {
	return func(b *instr.Builder) { b.Emit(instr.I64_CONST, uint64(v)) }
}

// compareNative runs prog threaded, then natively at threshold 1 until native
// code has run it, and requires the same value and the same reference counts of
// every heap object once each run's module locals are released: Module code in
// pass-system.md makes them not program semantics, and native completion leaves
// a promoted or dead-stored local as its entry found it. Releasing them hides a
// reference that only a module local keeps alive, so a test aimed at such a
// leak reads the count itself. It returns the exits the last native run took,
// by kind.
func compareNative(t *testing.T, prog *program.Program) map[string]float64 {
	t.Helper()
	exits, _ := compareRuns(t, prog, false, func(r run) bool { return r.entries > 0 })
	return exits
}

// compareOptimized is compareNative until a run that started after two
// optimized compiles, the module's and the function's, entered
// optimized code and took no deopt: promotion runs only in that tier, and a
// refuted guess recompiles before such a run. Earlier runs MAY have deopted: the program guesses wrong once and a run after that recovers,
// or, when the compile lands after the profile has seen the wide cell, it
// guesses right from the start and never deopts. With live it compares the counts of the objects left
// alive and not where the heap holds them or how many freed slots it grew, for
// a program whose native code avoids cells threaded allocates and frees, such
// as a wide i64 kept raw. It returns the exits of that run and the deopts of
// every run.
func compareOptimized(t *testing.T, prog *program.Program, live bool) (map[string]float64, float64) {
	t.Helper()
	var before float64
	return compareRuns(t, prog, live, func(r run) bool {
		ok := r.optimized > 0 && before >= 2 && r.exits["deopt"] == 0
		before = r.compiled
		return ok
	})
}

// compareRuns requires compareEndings' native ending to equal threaded's, and
// returns the exits of the last run and the deopts of all runs.
func compareRuns(t *testing.T, prog *program.Program, live bool, done func(run) bool) (map[string]float64, float64) {
	t.Helper()
	want, got, exits, deopts := compareEndings(t, prog, live, done)
	require.Equal(t, want, got)
	return exits, deopts
}

// compareEndings runs prog threaded once and natively at threshold 1 until done
// holds for a run, and returns threaded's ending, the last native run's, the
// exits of the last run and the deopts of all runs.
func compareEndings(t *testing.T, prog *program.Program, live bool, done func(run) bool) (want, got ending, exits map[string]float64, deopts float64) {
	t.Helper()

	threaded := interp.MustNew(prog, interp.WithThreshold(-1))
	defer threaded.Close()
	require.NoError(t, seedCell(threaded, prog))
	require.NoError(t, threaded.Run(context.Background()))
	value, err := threaded.Pop()
	require.NoError(t, err)
	release := func(vm *interp.Interpreter) error {
		for j := range prog.Locals {
			if err := vm.SetLocal(j, types.BoxI64(0)); err != nil {
				return err
			}
		}
		return nil
	}
	require.NoError(t, release(threaded))
	_, counts := heapOf(threaded)
	if live {
		counts = alive(counts)
	}
	want = ending{plain(value), counts}

	profiler := prof.New()
	vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
	defer vm.Close()
	var last run
	prior, priorEntries, priorOptimized := map[string]float64{}, 0.0, 0.0
	poll(t, func() bool {
		if err = seedCell(vm, prog); err != nil {
			return true
		}
		if err = vm.Run(context.Background()); err != nil {
			return true
		}
		if value, err = vm.Pop(); err != nil {
			return true
		}
		if err = release(vm); err != nil {
			return true
		}
		_, counts = heapOf(vm)
		if live {
			counts = alive(counts)
		}
		got = ending{plain(value), counts}
		if !reflect.DeepEqual(want, got) {
			return true
		}
		vm.Reset()
		vm.Flush()
		total := exitsOf(profiler)
		last = run{exits: map[string]float64{}}
		for kind, n := range total {
			last.exits[kind], prior[kind] = n-prior[kind], n
		}
		deopts += last.exits["deopt"]
		last.deopts = deopts
		entries, optimized := nativeEntries(profiler), optimizedEntries(profiler)
		last.entries, last.optimized = entries-priorEntries, optimized-priorOptimized
		priorEntries, priorOptimized = entries, optimized
		last.compiled, _ = profiler.Metric("vm_jit_compiles_total", prof.Label{Key: "tier", Value: "optimized"}, prof.Label{Key: "outcome", Value: "ok"})
		return done(last)
	})
	require.NoError(t, err)
	return want, got, last.exits, deopts
}

// seedCell allocates the heap cell prog's operand is, when it is one, into
// local 0 of vm before a run.
func seedCell(vm *interp.Interpreter, prog *program.Program) error {
	cell, ok := castCells.Load(prog)
	if !ok {
		return nil
	}
	addr, err := vm.Alloc(cell.(types.Value))
	if err != nil {
		return err
	}
	return vm.SetLocal(0, types.BoxRef(addr))
}

// optimizedEntries is the number of native entries at the optimized tier.
func optimizedEntries(profiler *prof.Profiler) float64 {
	optimized, _ := profiler.Metric("vm_jit_entries_total", prof.Label{Key: "tier", Value: "optimized"})
	return optimized
}

// alive is counts without its trailing freed slots, so objects keep their
// slots but a heap that grew freed slots compares equal.
func alive(counts []int) []int {
	end := len(counts)
	for end > 0 && counts[end-1] <= 0 {
		end--
	}
	return counts[:end]
}

// streak polls cond until it holds k times in a row, so a background
// compile that lands between two calls restarts the count rather than
// failing an assertion made after a single success.
func streak(t *testing.T, k int, cond func() bool) {
	t.Helper()
	n := 0
	poll(t, func() bool {
		if cond() {
			n++
		} else {
			n = 0
		}
		return n == k
	})
}

// requireEqualValue requires got to equal want, a container as plain data.
func requireEqualValue(t *testing.T, want, got types.Value, msgAndArgs ...any) {
	t.Helper()
	require.Equal(t, plain(want), plain(got), msgAndArgs...)
}

// sameValue is requireEqualValue's comparison as a predicate, for a poll
// condition that must not assert.
func sameValue(want, got types.Value) bool {
	return reflect.DeepEqual(plain(want), plain(got))
}

// plain is v as comparable data: the interpreter binds the containers it
// builds to its heap, so an array or struct is its type and words.
func plain(v types.Value) any {
	switch v := v.(type) {
	case *types.Array:
		return struct {
			Typ   types.Type
			Words []types.Boxed
		}{v.Typ, words(v)}
	case *types.Struct:
		fields := make([]uint64, len(v.Typ.Fields))
		for i := range fields {
			fields[i] = v.Raw(i)
		}
		return struct {
			Typ    types.Type
			Fields []uint64
		}{v.Typ, fields}
	}
	return v
}

// poll runs cond on the calling goroutine until it holds, so nothing cond
// touches outlives the case's deferred teardown. It fails the test after
// pollDeadline.
func poll(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(pollDeadline)
	for !cond() {
		if time.Now().After(deadline) {
			require.FailNow(t, "condition never satisfied")
		}
		time.Sleep(time.Millisecond) //nolint:forbidigo // poll's back-off between observations
	}
}

func (k mapKey) emit(b *instr.Builder, mul, space uint64) {
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, mul).Emit(instr.I32_MUL).Emit(instr.I32_CONST, space).Emit(instr.I32_REM_S)
	if k.shift > 0 {
		b.Emit(instr.I32_CONST, k.shift).Emit(instr.I32_SUB)
	}
	if k.kind.Kind() == types.KindI64 {
		b.Emit(instr.I32_TO_I64_S)
	}
	switch k.kind.Kind() {
	case types.KindF32:
		// The sign flips with each run of space iterations. Each run meets every
		// residue once when mul and space are coprime, so a zero key takes both
		// signs whatever the iteration's parity.
		b.Emit(instr.I32_TO_F32_S).Emit(instr.I32_CONST, 1).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, space).Emit(instr.I32_DIV_S).Emit(instr.I32_CONST, 1).Emit(instr.I32_AND)
		b.Emit(instr.I32_CONST, 1).Emit(instr.I32_SHL).Emit(instr.I32_SUB).Emit(instr.I32_TO_F32_S).Emit(instr.F32_MUL)
	case types.KindF64:
		b.Emit(instr.I32_TO_F64_S).Emit(instr.I32_CONST, 1).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, space).Emit(instr.I32_DIV_S).Emit(instr.I32_CONST, 1).Emit(instr.I32_AND)
		b.Emit(instr.I32_CONST, 1).Emit(instr.I32_SHL).Emit(instr.I32_SUB).Emit(instr.I32_TO_F64_S).Emit(instr.F64_MUL)
	}
}

// mapProgram runs iterations of body over local 0, a map of typ made with
// capacity, with local 1 the iteration, local 2 an i32 accumulator, and extra
// locals after them. It leaves the accumulator times 1000 plus the map's length.
func mapProgram(t *testing.T, typ *types.MapType, capacity, iterations int, constants []types.Value, extra []types.Type, body func(b *instr.Builder)) *program.Program {
	t.Helper()
	return mapProgramFrom(t, typ, func(b *instr.Builder) {
		b.Emit(instr.I32_CONST, uint64(capacity)).Emit(instr.MAP_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 0)
	}, iterations, constants, extra, body)
}

// mapProgramFrom is mapProgram with the module's first instructions, which
// leave the map in local 0, given by start, and the types declared after typ.
func mapProgramFrom(t *testing.T, typ *types.MapType, start func(b *instr.Builder), iterations int, constants []types.Value, extra []types.Type, body func(b *instr.Builder), declared ...types.Type) *program.Program {
	t.Helper()
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	start(b)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, uint64(iterations)).Emit(instr.I32_GE_S).BrIf(done)
	body(b)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(loop)
	b.Bind(done)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1000).Emit(instr.I32_MUL).Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_LEN).Emit(instr.I32_ADD)
	code, err := b.Assemble()
	require.NoError(t, err)
	locals := append([]types.Type{typ, types.TypeI32(), types.TypeI32()}, extra...)
	return program.New(code, program.WithLocals(locals...), program.WithTypes(append([]types.Type{typ}, declared...)...), program.WithConstants(constants...))
}

// rehashes bounds how often a mapProgram loop of iterations steps over at most
// space keys can rehash a map built with capacity: an insert never reuses a
// deleted slot, so the table rehashes once its order fills, and the order of a
// table built for capacity holds at least capacity entries, of which at most
// space stay live across a rehash.
func rehashes(capacity, iterations int, space uint64) int {
	return iterations / (capacity - int(space))
}

// mapBody is one iteration over local 0 that sets, deletes every third time,
// gets, and looks up keys of key's kind, folding the elements it reads into the
// accumulator. in and out convert between the i32 it stores and the element type.
func mapBody(key mapKey, space uint64, in, out func(b *instr.Builder)) func(b *instr.Builder) {
	return func(b *instr.Builder) {
		skip, hit, next := b.Label(), b.Label(), b.Label()
		b.Emit(instr.LOCAL_GET, 0)
		key.emit(b, 37, space)
		b.Emit(instr.LOCAL_GET, 1)
		in(b)
		b.Emit(instr.MAP_SET)

		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 3).Emit(instr.I32_REM_S).BrIf(skip)
		b.Emit(instr.LOCAL_GET, 0)
		key.emit(b, 5, space)
		b.Emit(instr.MAP_DELETE)
		b.Bind(skip)

		b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 0)
		key.emit(b, 11, space)
		b.Emit(instr.MAP_GET)
		out(b)
		b.Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)

		b.Emit(instr.LOCAL_GET, 0)
		key.emit(b, 13, space)
		b.Emit(instr.MAP_LOOKUP).BrIf(hit)
		b.Emit(instr.DROP).Br(next)
		b.Bind(hit)
		out(b)
		b.Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_GET, 2).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
		b.Bind(next)
	}
}

// identity leaves the i32 on the stack as it is.
func identity(*instr.Builder) {}

// fold leaves the i32 digest of the value a cast to the scalar type of index
// kind produced, so a wrong unbox or a leftover boxed word changes the result.
// A float or wide i64 digest goes through the local scratch; a kind that is
// not a scalar leaves a constant.
func fold(b *instr.Builder, kind int, scratch uint64) {
	switch kind {
	case 0, 1, 2:
		b.Emit(instr.I32_CONST, 3).Emit(instr.I32_ADD)
	case 3:
		b.Emit(instr.DUP).Emit(instr.I64_CONST, 56).Emit(instr.I64_SHR_S).Emit(instr.I64_TO_I32).Emit(instr.LOCAL_SET, scratch)
		b.Emit(instr.I64_TO_I32).Emit(instr.LOCAL_GET, scratch).Emit(instr.I32_ADD)
	case 4:
		b.Emit(instr.I32_REINTERPRET_F32)
	case 5:
		b.Emit(instr.I64_REINTERPRET_F64).Emit(instr.DUP).Emit(instr.I64_CONST, 32).Emit(instr.I64_SHR_S).Emit(instr.I64_TO_I32).Emit(instr.LOCAL_SET, scratch)
		b.Emit(instr.I64_TO_I32).Emit(instr.LOCAL_GET, scratch).Emit(instr.I32_ADD)
	default:
		b.Emit(instr.DROP).Emit(instr.I32_CONST, 1)
	}
}

// cycle runs vm once, pops its result, and resets and flushes it for the next
// run.
func cycle(vm *interp.Interpreter) (types.Value, error) {
	defer vm.Flush()
	defer vm.Reset()
	if err := vm.Run(context.Background()); err != nil {
		return nil, err
	}
	return vm.Pop()
}

// compiles is the number of units compiled at either tier.
func compiles(profiler *prof.Profiler) float64 {
	var total float64
	for _, tier := range []string{"baseline", "optimized"} {
		n, _ := profiler.Metric("vm_jit_compiles_total", prof.Label{Key: "tier", Value: tier}, prof.Label{Key: "outcome", Value: "ok"})
		total += n
	}
	return total
}
