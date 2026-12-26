package interp_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"math/big"
	"math/bits"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/testenv"
	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/optimize"
	"github.com/siyul-park/minivm/prof"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"
)

type upperCodec byte

type trackedValue struct {
	refs   []types.Ref
	closed int
}

// askScheduler is a Scheduler that answers every suspension of the root with
// reply. With code set it throws an error of that code instead of resuming at
// step at; with fail set it returns that error at the first suspension, root
// unfinished.
type askScheduler struct {
	reply int32
	code  types.ErrorCode
	at    int
	fail  error
}

// sliceScheduler is a Scheduler that resumes the root in at most slices short
// slices, answering every suspension with 0, and then stops with stop.
type sliceScheduler struct {
	slices int
	stop   error
}

// meetScheduler is an askScheduler whose every Run waits until two Runs have
// entered, and fails when they do not within a bound.
type meetScheduler struct {
	askScheduler
	entered atomic.Int32
	both    chan struct{}
}

// countScheduler is a Scheduler that counts its Runs, keeps the context of the
// last, and resumes the root once.
type countScheduler struct {
	runs int
	ctx  context.Context
}

// plainValue is an opaque host value: it holds no reference and has no Close.
// drive is what the driver of switched does between the suspensions.
type drive struct {
	// ask answers each suspension, of tag ask, with 3v+1.
	ask bool
	// stop drops the handle after that many suspensions, 0 for never.
	stop int
	// held keeps a second reference to the handle in a local.
	held bool
}

type plainValue struct{ n int }

// traceOnly is a host value that reports references but has no Close.
type traceOnly struct{ n int }

// blob is an opaque host value that is not comparable.
type blob []byte

// panicCloser is a host value whose Close panics.
type panicCloser struct{ trackedValue }

// writerCloser is a host value whose Close tries to write the caller's local 1
// and global 1, and to call call when set, recording what it got back.
type writerCloser struct {
	trackedValue
	vm     *interp.Interpreter
	call   func() error
	local  error
	global error
	called error
}

// observerCloser is a host value whose Close calls observe, the way a finalizer
// reads the container that held it.
type observerCloser struct {
	trackedValue
	observe func()
}

// sinkCloser is a host value whose Close calls sink, the way a host object that
// shut down calls a Go func the VM bound to one of its functions.
type sinkCloser struct {
	trackedValue
	sink  func(string) error
	calls int
	err   error
}

func (c *sinkCloser) Close() error {
	c.calls++
	c.err = c.sink("closed")
	return nil
}

// hostContainer builds an array, struct, or map holding one reference, and
// drops that reference through the container's own methods.
type hostContainer struct {
	name  string
	build func(heap *types.Heap, child types.Boxed) types.Value
	drop  func(v types.Value)
}

type structGetHostFields struct {
	Count  int32
	hidden int32
}

type marshalBenchData struct {
	Count int32
	Ratio float64
	Name  string
	Flag  bool
}

type marshalBenchMethods struct {
	Count  int32
	hidden int32
}

// hostRun configures compareHost. A zero value runs prog as is until native
// code has entered it.
type hostRun struct {
	// bind runs before every run, with that run's cancel.
	bind func(vm *interp.Interpreter, cancel context.CancelFunc)
	// observe returns what the host side saw during a run and clears it.
	observe func() []int
	opts    []interp.Option
	// frames also requires the frames of a failed run to be equal.
	frames bool
	// uncompiled runs a fixed number of native runs for a program that may
	// never enter native code.
	uncompiled bool
}

// hostOutcome is what a run of compareHost's program left.
type hostOutcome struct {
	value  types.Value
	err    error
	seen   []int
	counts []int
}

// checkedCase is one input of an overflow-checked operator.
type checkedCase struct {
	name string
	op   instr.Opcode
	// arithmetic is 0 for add, 1 for sub, 2 for mul.
	arithmetic int
	unsigned   bool
	wide       bool
	x, y       int64
}

// runTest is one program and what running it ends with.
type runTest struct {
	name    string
	program *program.Program
	values  []types.Value
	err     error
	// exits are the kinds of exit the last run that enters native code takes,
	// less those that only free a value or refill the budget.
	exits []string
	// threaded marks a program native code does not enter.
	threaded bool
}

// record is what judged saw: the native entries and exits of its last 8 runs,
// the exits of those before them, and what it compiled.
type record struct {
	entries      int
	settled, was string
	compiles     int
}

const (
	// heapRunway mirrors the interpreter's unexported heapRunway. Keep in sync.
	heapRunway = 64
	// hot is the iterations of a table row's loop: past the entries that
	// promote a callee, so one row covers Baseline, Optimized, and the change
	// between them.
	hot = 1500
	// generated is how often the body of switched suspends.
	generated = 512
	// mapPasses is how often the map loops run.
	mapPasses = 3000
	// checkedPasses is odd, so it is invertible modulo 2^32: that many copies of a
	// wrong result never fold to the checksum of the right one.
	checkedPasses = 201
	// checkedChunk bounds the inputs of one program: native compile time grows
	// faster than the number of loops.
	checkedChunk = 12
	// comparePasses is how often compareProgram applies each relation.
	comparePasses = 1000
)

// zeroTypes declares one slot of each kind, plus any; zeroReads pushes each
// unwritten local, and zeroValues is what an unwritten local or global reads,
// popped last first.
var (
	zeroTypes  = []types.Type{types.TypeI32(), types.TypeI8(), types.TypeI1(), types.TypeI64(), types.TypeF32(), types.TypeF64(), types.TypeString(), types.TypeAny()}
	zeroValues = []types.Value{types.Null, types.Null, types.F64(0), types.F32(0), types.I64(0), types.I1(false), types.I8(0), types.I32(0)}
	zeroReads  = []instr.Instruction{
		instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.LOCAL_GET, 3),
		instr.MustNew(instr.LOCAL_GET, 4), instr.MustNew(instr.LOCAL_GET, 5), instr.MustNew(instr.LOCAL_GET, 6), instr.MustNew(instr.LOCAL_GET, 7),
	}
	// errorRead and castedCallee are loop bodies native code cannot carry on past.
	errorRead    = []instr.Instruction{instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.ERROR_NEW), instr.MustNew(instr.ERROR_GET), instr.MustNew(instr.REF_CAST, 0), instr.MustNew(instr.DROP)}
	castedCallee = []instr.Instruction{instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.REF_CAST, 1), instr.MustNew(instr.CALL), instr.MustNew(instr.DROP)}
)

// runTests is what programs mean: each runs exact, fused, and native, and
// ends alike.
var runTests = slices.Concat([]runTest{
	{
		name:    "nop leaves the stack",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.NOP)}),
		values:  []types.Value{types.I32(1)},
	},
	{
		name:     "unreachable traps",
		program:  program.New([]instr.Instruction{instr.MustNew(instr.UNREACHABLE)}),
		err:      interp.ErrUnreachableExecuted,
		threaded: true,
	},
	{
		name:    "drop discards the top value",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.DROP)}),
		values:  []types.Value{types.I32(1)},
	},
	{
		name:    "dup copies the top value",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.DUP)}),
		values:  []types.Value{types.I32(7), types.I32(7)},
	},
	{
		name:    "swap exchanges the top two values",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.SWAP)}),
		values:  []types.Value{types.I32(1), types.I32(2)},
	},
	{
		name: "select keeps the first value when the condition is not zero",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 20), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.SELECT),
		}),
		values: []types.Value{types.I32(10)},
	},
	{
		name: "br skips forward",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.BR, 5),
			instr.MustNew(instr.I32_CONST, 999),
			instr.MustNew(instr.I32_CONST, 1),
		}),
		values: []types.Value{types.I32(1)},
	},
	{
		name: "br_if branches on a non-zero condition",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1),
			instr.MustNew(instr.BR_IF, 6),
			instr.MustNew(instr.I32_CONST, 999),
			instr.MustNew(instr.DROP),
			instr.MustNew(instr.I32_CONST, 1),
		}),
		values: []types.Value{types.I32(1)},
	},
	{
		name: "br_table takes its default for an index past the table",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 0),
			instr.MustNew(instr.BR_TABLE, 1, 6, 0),
			instr.MustNew(instr.I32_CONST, 999),
			instr.MustNew(instr.DROP),
			instr.MustNew(instr.I32_CONST, 1),
		}),
		values: []types.Value{types.I32(1)},
	},
	{
		name: "call returns a callee's result",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0),
			instr.MustNew(instr.CALL),
		}, program.WithConstants(types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
			Append(instr.MustNew(instr.I32_CONST, 42), instr.MustNew(instr.RETURN)).MustBuild())),
		values: []types.Value{types.I32(42)},
	},
	{
		name: "call returns two results in order",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0),
			instr.MustNew(instr.CALL),
		}, program.WithConstants(types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32(), types.TypeI32()}}).
			Append(instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 20), instr.MustNew(instr.RETURN)).MustBuild())),
		values: []types.Value{types.I32(20), types.I32(10)},
	},
	{
		name: "return_call replaces the frame with the callee's",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 5),
			instr.MustNew(instr.CONST_GET, 0),
			instr.MustNew(instr.RETURN_CALL),
		}, program.WithConstants(types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).
			Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)).MustBuild())),
		values:   []types.Value{types.I32(6)},
		threaded: true,
	},
	{
		name: "return_call runs a callee that has locals",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 5),
			instr.MustNew(instr.CONST_GET, 0),
			instr.MustNew(instr.RETURN_CALL),
		}, program.WithConstants(types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).
			Locals(types.TypeI32()).
			Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 100), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)).MustBuild())),
		values:   []types.Value{types.I32(105)},
		threaded: true,
	},
	{
		name: "global.set and global.get",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.GLOBAL_SET, 0), instr.MustNew(instr.GLOBAL_GET, 0),
		}, program.WithGlobals(types.TypeI32())),
		values: []types.Value{types.I32(3)},
	},
	{
		name:    "global.tee keeps the value",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 6), instr.MustNew(instr.GLOBAL_TEE, 0)}, program.WithGlobals(types.TypeI32())),
		values:  []types.Value{types.I32(6)},
	},
	{
		name: "local.set and local.get",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.LOCAL_SET, 0), instr.MustNew(instr.LOCAL_GET, 0),
		}, program.WithLocals(types.TypeI32())),
		values: []types.Value{types.I32(5)},
	},
	{
		name:    "local.tee keeps the value",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 9), instr.MustNew(instr.LOCAL_TEE, 0)}, program.WithLocals(types.TypeI32())),
		values:  []types.Value{types.I32(9)},
	},
	{
		name:    "an unwritten local of each type reads as its zero",
		program: program.New(zeroReads, program.WithLocals(zeroTypes...)),
		values:  zeroValues,
	},
	{
		name: "an unwritten global of each type reads as its zero",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.GLOBAL_GET, 1), instr.MustNew(instr.GLOBAL_GET, 2), instr.MustNew(instr.GLOBAL_GET, 3),
			instr.MustNew(instr.GLOBAL_GET, 4), instr.MustNew(instr.GLOBAL_GET, 5), instr.MustNew(instr.GLOBAL_GET, 6), instr.MustNew(instr.GLOBAL_GET, 7),
		}, program.WithGlobals(zeroTypes...)),
		values: zeroValues,
	},
	{
		name:    "a callee's unwritten locals read as zeros",
		program: program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(zeroFunction())),
		values:  zeroValues,
	},
	{
		name:     "a closure's unwritten locals read as zeros",
		program:  program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CLOSURE_NEW), instr.MustNew(instr.CALL)}, program.WithConstants(zeroFunction())),
		values:   zeroValues,
		threaded: true,
	},
	{
		name:     "a tail callee's unwritten locals read as zeros",
		program:  program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.RETURN_CALL)}, program.WithConstants(zeroFunction())),
		values:   zeroValues,
		threaded: true,
	},
	{
		name: "a reused frame's unwritten locals read as zeros",

		program: program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(
			types.NewFunctionBuilder(&types.FunctionType{Returns: zeroTypes}).Locals(types.TypeI32()).Append(
				instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.LOCAL_SET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.RETURN_CALL),
			).MustBuild(),
			zeroFunction(),
		)),
		values:   zeroValues,
		threaded: true,
	},
	{
		name:    "const.get pushes a constant",
		program: program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0)}, program.WithConstants(types.I32(11))),
		values:  []types.Value{types.I32(11)},
	},
	{
		name: "closure.new captures a value the body reads",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 7),
			instr.MustNew(instr.CONST_GET, 0),
			instr.MustNew(instr.CLOSURE_NEW),
			instr.MustNew(instr.CALL),
		}, program.WithConstants(types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
			Captures(types.TypeI32()).Append(instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.RETURN)).MustBuild())),
		values: []types.Value{types.I32(7)},
		exits:  []string{"bridge"},
	},
	{
		name: "closure.new captures a value the body ignores",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 0),
			instr.MustNew(instr.CONST_GET, 0),
			instr.MustNew(instr.CLOSURE_NEW),
			instr.MustNew(instr.CALL),
		}, program.WithConstants(types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
			Captures(types.TypeI32()).Append(
			instr.MustNew(instr.I32_CONST, 99), instr.MustNew(instr.UPVAL_SET, 0), instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.RETURN),
		).MustBuild())),
		values: []types.Value{types.I32(99)},
		exits:  []string{"bridge"},
	},
	{
		name:    "ref.null is the null reference",
		program: program.New([]instr.Instruction{instr.MustNew(instr.REF_NULL)}),
		values:  []types.Value{types.Null},
	},
	{
		name:    "ref.test matches a scalar of the type",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.REF_TEST, 0)}, program.WithTypes(types.TypeI32())),
		values:  []types.Value{types.I1(true)},
	},
	{
		name:    "ref.cast keeps a scalar of the type",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.REF_CAST, 0)}, program.WithTypes(types.TypeI32())),
		values:  []types.Value{types.I32(5)},
	},
	{
		name:    "ref.cast keeps a wide i64",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 1<<60), instr.MustNew(instr.REF_CAST, 0)}, program.WithTypes(types.TypeI64())),
		values:  []types.Value{types.I64(1 << 60)},
		exits:   []string{"box"},
	},
	{
		name:    "ref.cast refuses a scalar of another type",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.REF_CAST, 0)}, program.WithTypes(types.TypeI64())),
		err:     interp.ErrTypeMismatch,
		exits:   []string{"bridge"},
	},
	{
		name:    "ref.is_null reports null",
		program: program.New([]instr.Instruction{instr.MustNew(instr.REF_NULL), instr.MustNew(instr.REF_IS_NULL)}),
		values:  []types.Value{types.I1(true)},
	},
	{
		name:    "ref.eq holds for two nulls",
		program: program.New([]instr.Instruction{instr.MustNew(instr.REF_NULL), instr.MustNew(instr.REF_NULL), instr.MustNew(instr.REF_EQ)}),
		values:  []types.Value{types.I1(true)},
	},
	{
		name:    "ref.ne tells null from a string",
		program: program.New([]instr.Instruction{instr.MustNew(instr.REF_NULL), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.REF_NE)}, program.WithConstants(types.String("x"))),
		values:  []types.Value{types.I1(true)},
	},
	{
		name:    "i32.const pushes its operand",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 42)}),
		values:  []types.Value{types.I32(42)},
	},
	{
		name:    "i32.add",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.I32_ADD)}),
		values:  []types.Value{types.I32(5)},
	},
	{
		name:    "i32.sub",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.I32_SUB)}),
		values:  []types.Value{types.I32(2)},
	},
	{
		name:    "i32.mul",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.I32_CONST, 4), instr.MustNew(instr.I32_MUL)}),
		values:  []types.Value{types.I32(12)},
	},
	{
		name: "i32.add_ovf_s of small operands does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(2)), instr.MustNew(instr.I32_CONST, i32operand(3)), instr.MustNew(instr.I32_ADD_OVF_S),
		}),
		values: []types.Value{types.I1(false), types.I32(5)},
	},
	{
		name: "i32.add_ovf_s overflows past the maximum",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(math.MaxInt32)), instr.MustNew(instr.I32_CONST, i32operand(1)), instr.MustNew(instr.I32_ADD_OVF_S),
		}),
		values: []types.Value{types.I1(true), types.I32(math.MinInt32)},
	},
	{
		name: "i32.add_ovf_s overflows below the minimum",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(math.MinInt32)), instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_ADD_OVF_S),
		}),
		values: []types.Value{types.I1(true), types.I32(math.MaxInt32)},
	},
	{
		name: "i32.add_ovf_s of the maximum and the minimum does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(math.MaxInt32)), instr.MustNew(instr.I32_CONST, i32operand(math.MinInt32)), instr.MustNew(instr.I32_ADD_OVF_S),
		}),
		values: []types.Value{types.I1(false), types.I32(-1)},
	},
	{
		name: "i32.add_ovf_s of the minimum and zero does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(math.MinInt32)), instr.MustNew(instr.I32_CONST, i32operand(0)), instr.MustNew(instr.I32_ADD_OVF_S),
		}),
		values: []types.Value{types.I1(false), types.I32(math.MinInt32)},
	},
	{
		name: "i32.sub_ovf_s of small operands does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(5)), instr.MustNew(instr.I32_CONST, i32operand(3)), instr.MustNew(instr.I32_SUB_OVF_S),
		}),
		values: []types.Value{types.I1(false), types.I32(2)},
	},
	{
		name: "i32.sub_ovf_s overflows below the minimum",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(math.MinInt32)), instr.MustNew(instr.I32_CONST, i32operand(1)), instr.MustNew(instr.I32_SUB_OVF_S),
		}),
		values: []types.Value{types.I1(true), types.I32(math.MaxInt32)},
	},
	{
		name: "i32.sub_ovf_s overflows past the maximum",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(math.MaxInt32)), instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_SUB_OVF_S),
		}),
		values: []types.Value{types.I1(true), types.I32(math.MinInt32)},
	},
	{
		name: "i32.sub_ovf_s of the minimum from itself does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(math.MinInt32)), instr.MustNew(instr.I32_CONST, i32operand(math.MinInt32)), instr.MustNew(instr.I32_SUB_OVF_S),
		}),
		values: []types.Value{types.I1(false), types.I32(0)},
	},
	{
		name: "i32.sub_ovf_s of the minimum from zero overflows",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(0)), instr.MustNew(instr.I32_CONST, i32operand(math.MinInt32)), instr.MustNew(instr.I32_SUB_OVF_S),
		}),
		values: []types.Value{types.I1(true), types.I32(math.MinInt32)},
	},
	{
		name: "i32.mul_ovf_s of small operands does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(3)), instr.MustNew(instr.I32_CONST, i32operand(4)), instr.MustNew(instr.I32_MUL_OVF_S),
		}),
		values: []types.Value{types.I1(false), types.I32(12)},
	},
	{
		name: "i32.mul_ovf_s of the minimum by minus one overflows",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(math.MinInt32)), instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_MUL_OVF_S),
		}),
		values: []types.Value{types.I1(true), types.I32(math.MinInt32)},
	},
	{
		name: "i32.mul_ovf_s of minus one by the minimum overflows",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_CONST, i32operand(math.MinInt32)), instr.MustNew(instr.I32_MUL_OVF_S),
		}),
		values: []types.Value{types.I1(true), types.I32(math.MinInt32)},
	},
	{
		name: "i32.mul_ovf_s overflows past the maximum",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(math.MaxInt32)), instr.MustNew(instr.I32_CONST, i32operand(2)), instr.MustNew(instr.I32_MUL_OVF_S),
		}),
		values: []types.Value{types.I1(true), types.I32(-2)},
	},
	{
		name: "i32.mul_ovf_s of zero does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(0)), instr.MustNew(instr.I32_CONST, i32operand(math.MinInt32)), instr.MustNew(instr.I32_MUL_OVF_S),
		}),
		values: []types.Value{types.I1(false), types.I32(0)},
	},
	{
		name: "i32.mul_ovf_s of the minimum by one does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(math.MinInt32)), instr.MustNew(instr.I32_CONST, i32operand(1)), instr.MustNew(instr.I32_MUL_OVF_S),
		}),
		values: []types.Value{types.I1(false), types.I32(math.MinInt32)},
	},
	{
		name: "i32.div_s truncates toward zero",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(-7)), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_DIV_S),
		}),
		values: []types.Value{types.I32(-3)},
	},
	{
		name: "i32.div_u reads the dividend as unsigned",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_DIV_U),
		}),
		values: []types.Value{types.I32(int32(uint32(math.MaxUint32) / 2))},
	},
	{
		name: "i32.rem_s takes the sign of the dividend",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(-7)), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.I32_REM_S),
		}),
		values: []types.Value{types.I32(-1)},
	},
	{
		name: "i32.rem_u reads the dividend as unsigned",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.I32_REM_U),
		}),
		values: []types.Value{types.I32(int32(uint32(math.MaxUint32) % 3))},
	},
	{
		name:    "i32.shl",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.I32_SHL)}),
		values:  []types.Value{types.I32(8)},
	},
	{
		name: "i32.shr_s keeps the sign",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(-8)), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_SHR_S),
		}),
		values: []types.Value{types.I32(-4)},
	},
	{
		name: "i32.shr_u fills with zeros",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_SHR_U),
		}),
		values: []types.Value{types.I32(int32(uint32(math.MaxUint32) >> 1))},
	},
	{
		name:    "i32.and",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 12), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_AND)}),
		values:  []types.Value{types.I32(8)},
	},
	{
		name:    "i32.or",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 12), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_OR)}),
		values:  []types.Value{types.I32(14)},
	},
	{
		name:    "i32.xor",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 12), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_XOR)}),
		values:  []types.Value{types.I32(6)},
	},
	{
		name:    "i32.clz",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CLZ)}),
		values:  []types.Value{types.I32(31)},
	},
	{
		name:    "i32.ctz",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 8), instr.MustNew(instr.I32_CTZ)}),
		values:  []types.Value{types.I32(3)},
	},
	{
		name:    "i32.popcnt",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.I32_POPCNT)}),
		values:  []types.Value{types.I32(3)},
	},
	{
		name:    "i32.rotl",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 4), instr.MustNew(instr.I32_ROTL)}),
		values:  []types.Value{types.I32(16)},
	},
	{
		name:    "i32.rotr",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 16), instr.MustNew(instr.I32_CONST, 4), instr.MustNew(instr.I32_ROTR)}),
		values:  []types.Value{types.I32(1)},
	},
	{
		name:    "i32.extend8_s",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 255), instr.MustNew(instr.I32_EXTEND8_S)}),
		values:  []types.Value{types.I32(-1)},
	},
	{
		name:    "i32.extend16_s",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 65535), instr.MustNew(instr.I32_EXTEND16_S)}),
		values:  []types.Value{types.I32(-1)},
	},
	{
		name:    "i32.eqz",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_EQZ)}),
		values:  []types.Value{types.I1(true)},
	},
	{
		name:    "i32.eq",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.I32_EQ)}),
		values:  []types.Value{types.I1(true)},
	},
	{
		name:    "i32.ne",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.I32_CONST, 6), instr.MustNew(instr.I32_NE)}),
		values:  []types.Value{types.I1(true)},
	},
	{
		name:    "i32.lt_s compares signed",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_LT_S)}),
		values:  []types.Value{types.I1(true)},
	},
	{
		name:    "i32.lt_u compares unsigned",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_LT_U)}),
		values:  []types.Value{types.I1(false)},
	},
	{
		name:    "i32.gt_s compares signed",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_GT_S)}),
		values:  []types.Value{types.I1(true)},
	},
	{
		name:    "i32.gt_u compares unsigned",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_GT_U)}),
		values:  []types.Value{types.I1(false)},
	},
	{
		name:    "i32.le_s compares signed",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_LE_S)}),
		values:  []types.Value{types.I1(true)},
	},
	{
		name:    "i32.le_u compares unsigned",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_LE_U)}),
		values:  []types.Value{types.I1(false)},
	},
	{
		name:    "i32.ge_s holds for equal operands",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_GE_S)}),
		values:  []types.Value{types.I1(true)},
	},
	{
		name:    "i32.ge_u compares unsigned",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_GE_U)}),
		values:  []types.Value{types.I1(false)},
	},
	{
		name:    "i32.to_i64_s extends the sign",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_TO_I64_S)}),
		values:  []types.Value{types.I64(-1)},
	},
	{
		name:    "i32.to_i64_u extends with zeros",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_TO_I64_U)}),
		values:  []types.Value{types.I64(int64(uint32(math.MaxUint32)))},
	},
	{
		name:    "i32.to_f32_s",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_TO_F32_S)}),
		values:  []types.Value{types.F32(float32(int32(-1)))},
	},
	{
		name:    "i32.to_f32_u",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_TO_F32_U)}),
		values:  []types.Value{types.F32(float32(uint32(math.MaxUint32)))},
	},
	{
		name:    "i32.to_f64_s",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_TO_F64_S)}),
		values:  []types.Value{types.F64(float64(int32(-1)))},
	},
	{
		name:    "i32.to_f64_u",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_TO_F64_U)}),
		values:  []types.Value{types.F64(float64(uint32(math.MaxUint32)))},
	},
	{
		name:    "i32.reinterpret_f32 keeps the bits",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(1))), instr.MustNew(instr.I32_REINTERPRET_F32)}),
		values:  []types.Value{types.I32(int32(math.Float32bits(1)))},
	},
	{
		name:    "i64.const pushes its operand",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 42)}),
		values:  []types.Value{types.I64(42)},
	},
	{
		name:    "i64.add",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 2), instr.MustNew(instr.I64_CONST, 3), instr.MustNew(instr.I64_ADD)}),
		values:  []types.Value{types.I64(5)},
	},
	{
		name:    "i64.sub",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 5), instr.MustNew(instr.I64_CONST, 3), instr.MustNew(instr.I64_SUB)}),
		values:  []types.Value{types.I64(2)},
	},
	{
		name:    "i64.mul",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 3), instr.MustNew(instr.I64_CONST, 4), instr.MustNew(instr.I64_MUL)}),
		values:  []types.Value{types.I64(12)},
	},
	{
		name: "i64.add_ovf_s of small operands does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(2)), instr.MustNew(instr.I64_CONST, i64operand(3)), instr.MustNew(instr.I64_ADD_OVF_S),
		}),
		values: []types.Value{types.I1(false), types.I64(5)},
	},
	{
		name: "i64.add_ovf_s overflows past the maximum",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(math.MaxInt64)), instr.MustNew(instr.I64_CONST, i64operand(1)), instr.MustNew(instr.I64_ADD_OVF_S),
		}),
		values: []types.Value{types.I1(true), types.I64(math.MinInt64)},
		exits:  []string{"box"},
	},
	{
		name: "i64.add_ovf_s overflows below the minimum",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(math.MinInt64)), instr.MustNew(instr.I64_CONST, i64operand(-1)), instr.MustNew(instr.I64_ADD_OVF_S),
		}),
		values: []types.Value{types.I1(true), types.I64(math.MaxInt64)},
		exits:  []string{"box"},
	},
	{
		name: "i64.add_ovf_s of the maximum and the minimum does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(math.MaxInt64)), instr.MustNew(instr.I64_CONST, i64operand(math.MinInt64)), instr.MustNew(instr.I64_ADD_OVF_S),
		}),
		values: []types.Value{types.I1(false), types.I64(-1)},
	},
	{
		name: "i64.add_ovf_s of the minimum and zero does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(math.MinInt64)), instr.MustNew(instr.I64_CONST, i64operand(0)), instr.MustNew(instr.I64_ADD_OVF_S),
		}),
		values: []types.Value{types.I1(false), types.I64(math.MinInt64)},
		exits:  []string{"box"},
	},
	{
		name: "i64.sub_ovf_s of small operands does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(5)), instr.MustNew(instr.I64_CONST, i64operand(3)), instr.MustNew(instr.I64_SUB_OVF_S),
		}),
		values: []types.Value{types.I1(false), types.I64(2)},
	},
	{
		name: "i64.sub_ovf_s overflows below the minimum",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(math.MinInt64)), instr.MustNew(instr.I64_CONST, i64operand(1)), instr.MustNew(instr.I64_SUB_OVF_S),
		}),
		values: []types.Value{types.I1(true), types.I64(math.MaxInt64)},
		exits:  []string{"box"},
	},
	{
		name: "i64.sub_ovf_s overflows past the maximum",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(math.MaxInt64)), instr.MustNew(instr.I64_CONST, i64operand(-1)), instr.MustNew(instr.I64_SUB_OVF_S),
		}),
		values: []types.Value{types.I1(true), types.I64(math.MinInt64)},
		exits:  []string{"box"},
	},
	{
		name: "i64.sub_ovf_s of the minimum from itself does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(math.MinInt64)), instr.MustNew(instr.I64_CONST, i64operand(math.MinInt64)), instr.MustNew(instr.I64_SUB_OVF_S),
		}),
		values: []types.Value{types.I1(false), types.I64(0)},
	},
	{
		name: "i64.sub_ovf_s of the minimum from zero overflows",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(0)), instr.MustNew(instr.I64_CONST, i64operand(math.MinInt64)), instr.MustNew(instr.I64_SUB_OVF_S),
		}),
		values: []types.Value{types.I1(true), types.I64(math.MinInt64)},
		exits:  []string{"box"},
	},
	{
		name: "i64.mul_ovf_s of small operands does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(3)), instr.MustNew(instr.I64_CONST, i64operand(4)), instr.MustNew(instr.I64_MUL_OVF_S),
		}),
		values: []types.Value{types.I1(false), types.I64(12)},
	},
	{
		name: "i64.mul_ovf_s of the minimum by minus one overflows",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(math.MinInt64)), instr.MustNew(instr.I64_CONST, i64operand(-1)), instr.MustNew(instr.I64_MUL_OVF_S),
		}),
		values: []types.Value{types.I1(true), types.I64(math.MinInt64)},
		exits:  []string{"box"},
	},
	{
		name: "i64.mul_ovf_s of minus one by the minimum overflows",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(-1)), instr.MustNew(instr.I64_CONST, i64operand(math.MinInt64)), instr.MustNew(instr.I64_MUL_OVF_S),
		}),
		values: []types.Value{types.I1(true), types.I64(math.MinInt64)},
		exits:  []string{"box"},
	},
	{
		name: "i64.mul_ovf_s overflows past the maximum",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(math.MaxInt64)), instr.MustNew(instr.I64_CONST, i64operand(2)), instr.MustNew(instr.I64_MUL_OVF_S),
		}),
		values: []types.Value{types.I1(true), types.I64(-2)},
	},
	{
		name: "i64.mul_ovf_s of zero does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(0)), instr.MustNew(instr.I64_CONST, i64operand(math.MinInt64)), instr.MustNew(instr.I64_MUL_OVF_S),
		}),
		values: []types.Value{types.I1(false), types.I64(0)},
	},
	{
		name: "i64.mul_ovf_s of the minimum by one does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(math.MinInt64)), instr.MustNew(instr.I64_CONST, i64operand(1)), instr.MustNew(instr.I64_MUL_OVF_S),
		}),
		values: []types.Value{types.I1(false), types.I64(math.MinInt64)},
		exits:  []string{"box"},
	},
	{
		name: "i64.mul_ovf_s overflows with a zero low half",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(1099511627776)), instr.MustNew(instr.I64_CONST, i64operand(1099511627776)), instr.MustNew(instr.I64_MUL_OVF_S),
		}),
		values: []types.Value{types.I1(true), types.I64(0)},
	},
	{
		name: "i64.mul_ovf_s overflows to the minimum",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(4294967296)), instr.MustNew(instr.I64_CONST, i64operand(2147483648)), instr.MustNew(instr.I64_MUL_OVF_S),
		}),
		values: []types.Value{types.I1(true), types.I64(math.MinInt64)},
		exits:  []string{"box"},
	},
	{
		name: "i64.mul_ovf_s reaching the minimum does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(-4294967296)), instr.MustNew(instr.I64_CONST, i64operand(2147483648)), instr.MustNew(instr.I64_MUL_OVF_S),
		}),
		values: []types.Value{types.I1(false), types.I64(math.MinInt64)},
		exits:  []string{"box"},
	},
	{
		name: "i32.add_ovf_u of zeros does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(0)), instr.MustNew(instr.I32_CONST, i32operand(0)), instr.MustNew(instr.I32_ADD_OVF_U),
		}),
		values: []types.Value{types.I1(false), types.I32(0)},
	},
	{
		name: "i32.add_ovf_u of the maximum and one overflows",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_CONST, i32operand(1)), instr.MustNew(instr.I32_ADD_OVF_U),
		}),
		values: []types.Value{types.I1(true), types.I32(0)},
	},
	{
		name: "i32.add_ovf_u of two maximums overflows",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_ADD_OVF_U),
		}),
		values: []types.Value{types.I1(true), types.I32(-2)},
	},
	{
		name: "i32.add_ovf_u of two high bits overflows",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(-2147483648)), instr.MustNew(instr.I32_CONST, i32operand(-2147483648)), instr.MustNew(instr.I32_ADD_OVF_U),
		}),
		values: []types.Value{types.I1(true), types.I32(0)},
	},
	{
		name: "i32.sub_ovf_u below zero overflows",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(0)), instr.MustNew(instr.I32_CONST, i32operand(1)), instr.MustNew(instr.I32_SUB_OVF_U),
		}),
		values: []types.Value{types.I1(true), types.I32(-1)},
	},
	{
		name: "i32.sub_ovf_u of a smaller value does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(5)), instr.MustNew(instr.I32_CONST, i32operand(3)), instr.MustNew(instr.I32_SUB_OVF_U),
		}),
		values: []types.Value{types.I1(false), types.I32(2)},
	},
	{
		name: "i32.sub_ovf_u of a larger value overflows",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(3)), instr.MustNew(instr.I32_CONST, i32operand(5)), instr.MustNew(instr.I32_SUB_OVF_U),
		}),
		values: []types.Value{types.I1(true), types.I32(-2)},
	},
	{
		name: "i32.mul_ovf_u of the maximum by two overflows",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_CONST, i32operand(2)), instr.MustNew(instr.I32_MUL_OVF_U),
		}),
		values: []types.Value{types.I1(true), types.I32(-2)},
	},
	{
		name: "i32.mul_ovf_u of zero does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(0)), instr.MustNew(instr.I32_CONST, i32operand(-1)), instr.MustNew(instr.I32_MUL_OVF_U),
		}),
		values: []types.Value{types.I1(false), types.I32(0)},
	},
	{
		name: "i32.mul_ovf_u reaching two to the 32nd overflows",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(65536)), instr.MustNew(instr.I32_CONST, i32operand(65536)), instr.MustNew(instr.I32_MUL_OVF_U),
		}),
		values: []types.Value{types.I1(true), types.I32(0)},
	},
	{
		name: "i32.mul_ovf_u just below two to the 32nd does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, i32operand(65536)), instr.MustNew(instr.I32_CONST, i32operand(65535)), instr.MustNew(instr.I32_MUL_OVF_U),
		}),
		values: []types.Value{types.I1(false), types.I32(-65536)},
	},
	{
		name: "i64.add_ovf_u of zeros does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(0)), instr.MustNew(instr.I64_CONST, i64operand(0)), instr.MustNew(instr.I64_ADD_OVF_U),
		}),
		values: []types.Value{types.I1(false), types.I64(0)},
	},
	{
		name: "i64.add_ovf_u of the maximum and one overflows",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(-1)), instr.MustNew(instr.I64_CONST, i64operand(1)), instr.MustNew(instr.I64_ADD_OVF_U),
		}),
		values: []types.Value{types.I1(true), types.I64(0)},
	},
	{
		name: "i64.add_ovf_u of two maximums overflows",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(-1)), instr.MustNew(instr.I64_CONST, i64operand(-1)), instr.MustNew(instr.I64_ADD_OVF_U),
		}),
		values: []types.Value{types.I1(true), types.I64(-2)},
	},
	{
		name: "i64.add_ovf_u of two high bits overflows",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(-9223372036854775808)), instr.MustNew(instr.I64_CONST, i64operand(-9223372036854775808)), instr.MustNew(instr.I64_ADD_OVF_U),
		}),
		values: []types.Value{types.I1(true), types.I64(0)},
	},
	{
		name: "i64.sub_ovf_u below zero overflows",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(0)), instr.MustNew(instr.I64_CONST, i64operand(1)), instr.MustNew(instr.I64_SUB_OVF_U),
		}),
		values: []types.Value{types.I1(true), types.I64(-1)},
	},
	{
		name: "i64.sub_ovf_u of a smaller value does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(5)), instr.MustNew(instr.I64_CONST, i64operand(3)), instr.MustNew(instr.I64_SUB_OVF_U),
		}),
		values: []types.Value{types.I1(false), types.I64(2)},
	},
	{
		name: "i64.sub_ovf_u of a larger value overflows",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(3)), instr.MustNew(instr.I64_CONST, i64operand(5)), instr.MustNew(instr.I64_SUB_OVF_U),
		}),
		values: []types.Value{types.I1(true), types.I64(-2)},
	},
	{
		name: "i64.mul_ovf_u of the maximum by two overflows",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(-1)), instr.MustNew(instr.I64_CONST, i64operand(2)), instr.MustNew(instr.I64_MUL_OVF_U),
		}),
		values: []types.Value{types.I1(true), types.I64(-2)},
	},
	{
		name: "i64.mul_ovf_u of zero does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(0)), instr.MustNew(instr.I64_CONST, i64operand(-1)), instr.MustNew(instr.I64_MUL_OVF_U),
		}),
		values: []types.Value{types.I1(false), types.I64(0)},
	},
	{
		name: "i64.mul_ovf_u reaching two to the 64th overflows",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(4294967296)), instr.MustNew(instr.I64_CONST, i64operand(4294967296)), instr.MustNew(instr.I64_MUL_OVF_U),
		}),
		values: []types.Value{types.I1(true), types.I64(0)},
	},
	{
		name: "i64.mul_ovf_u just below two to the 64th does not overflow",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(4294967296)), instr.MustNew(instr.I64_CONST, i64operand(4294967295)), instr.MustNew(instr.I64_MUL_OVF_U),
		}),
		values: []types.Value{types.I1(false), types.I64(-4294967296)},
	},
	{
		name: "i64.mul_ovf_s of two negative operands overflows",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(-4294967296)), instr.MustNew(instr.I64_CONST, i64operand(-2147483648)), instr.MustNew(instr.I64_MUL_OVF_S),
		}),
		values: []types.Value{types.I1(true), types.I64(math.MinInt64)},
		exits:  []string{"box"},
	},
	{
		name: "i64.div_s truncates toward zero",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(-7)), instr.MustNew(instr.I64_CONST, 2), instr.MustNew(instr.I64_DIV_S),
		}),
		values: []types.Value{types.I64(-3)},
	},
	{
		name: "i64.div_u reads the dividend as unsigned",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(-1)), instr.MustNew(instr.I64_CONST, 2), instr.MustNew(instr.I64_DIV_U),
		}),
		values: []types.Value{types.I64(int64(uint64(math.MaxUint64) / 2))},
		exits:  []string{"box"},
	},
	{
		name: "i64.rem_s takes the sign of the dividend",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(-7)), instr.MustNew(instr.I64_CONST, 3), instr.MustNew(instr.I64_REM_S),
		}),
		values: []types.Value{types.I64(-1)},
	},
	{
		name: "i64.rem_u reads the dividend as unsigned",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(-1)), instr.MustNew(instr.I64_CONST, 3), instr.MustNew(instr.I64_REM_U),
		}),
		values: []types.Value{types.I64(int64(uint64(math.MaxUint64) % 3))},
	},
	{
		name:    "i64.shl",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 1), instr.MustNew(instr.I64_CONST, 3), instr.MustNew(instr.I64_SHL)}),
		values:  []types.Value{types.I64(8)},
	},
	{
		name: "i64.shr_s keeps the sign",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(-8)), instr.MustNew(instr.I64_CONST, 1), instr.MustNew(instr.I64_SHR_S),
		}),
		values: []types.Value{types.I64(-4)},
	},
	{
		name: "i64.shr_u fills with zeros",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(-1)), instr.MustNew(instr.I64_CONST, 1), instr.MustNew(instr.I64_SHR_U),
		}),
		values: []types.Value{types.I64(int64(uint64(math.MaxUint64) >> 1))},
		exits:  []string{"box"},
	},
	{
		name:    "i64.xor",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 12), instr.MustNew(instr.I64_CONST, 10), instr.MustNew(instr.I64_XOR)}),
		values:  []types.Value{types.I64(6)},
	},
	{
		name:    "i64.and",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 12), instr.MustNew(instr.I64_CONST, 10), instr.MustNew(instr.I64_AND)}),
		values:  []types.Value{types.I64(8)},
	},
	{
		name:    "i64.or",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 12), instr.MustNew(instr.I64_CONST, 10), instr.MustNew(instr.I64_OR)}),
		values:  []types.Value{types.I64(14)},
	},
	{
		name:    "i64.clz",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 1), instr.MustNew(instr.I64_CLZ)}),
		values:  []types.Value{types.I64(63)},
	},
	{
		name:    "i64.ctz",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 8), instr.MustNew(instr.I64_CTZ)}),
		values:  []types.Value{types.I64(3)},
	},
	{
		name:    "i64.popcnt",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 7), instr.MustNew(instr.I64_POPCNT)}),
		values:  []types.Value{types.I64(3)},
	},
	{
		name:    "i64.rotl",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 1), instr.MustNew(instr.I64_CONST, 4), instr.MustNew(instr.I64_ROTL)}),
		values:  []types.Value{types.I64(16)},
	},
	{
		name:    "i64.rotr",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 16), instr.MustNew(instr.I64_CONST, 4), instr.MustNew(instr.I64_ROTR)}),
		values:  []types.Value{types.I64(1)},
	},
	{
		name:    "i64.extend8_s",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 255), instr.MustNew(instr.I64_EXTEND8_S)}),
		values:  []types.Value{types.I64(-1)},
	},
	{
		name:    "i64.extend16_s",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 65535), instr.MustNew(instr.I64_EXTEND16_S)}),
		values:  []types.Value{types.I64(-1)},
	},
	{
		name:    "i64.extend32_s",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, uint64(uint32(math.MaxUint32))), instr.MustNew(instr.I64_EXTEND32_S)}),
		values:  []types.Value{types.I64(-1)},
	},
	{
		name:    "i64.eqz",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 0), instr.MustNew(instr.I64_EQZ)}),
		values:  []types.Value{types.I1(true)},
	},
	{
		name:    "i64.eq",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 5), instr.MustNew(instr.I64_CONST, 5), instr.MustNew(instr.I64_EQ)}),
		values:  []types.Value{types.I1(true)},
	},
	{
		name:    "i64.ne",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 5), instr.MustNew(instr.I64_CONST, 6), instr.MustNew(instr.I64_NE)}),
		values:  []types.Value{types.I1(true)},
	},
	{
		name:    "i64.lt_s compares signed",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, i64operand(-1)), instr.MustNew(instr.I64_CONST, 0), instr.MustNew(instr.I64_LT_S)}),
		values:  []types.Value{types.I1(true)},
	},
	{
		name:    "i64.lt_u compares unsigned",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, i64operand(-1)), instr.MustNew(instr.I64_CONST, 0), instr.MustNew(instr.I64_LT_U)}),
		values:  []types.Value{types.I1(false)},
	},
	{
		name:    "i64.gt_s compares signed",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 0), instr.MustNew(instr.I64_CONST, i64operand(-1)), instr.MustNew(instr.I64_GT_S)}),
		values:  []types.Value{types.I1(true)},
	},
	{
		name:    "i64.gt_u compares unsigned",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 0), instr.MustNew(instr.I64_CONST, i64operand(-1)), instr.MustNew(instr.I64_GT_U)}),
		values:  []types.Value{types.I1(false)},
	},
	{
		name:    "i64.le_s compares signed",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, i64operand(-1)), instr.MustNew(instr.I64_CONST, i64operand(-1)), instr.MustNew(instr.I64_LE_S)}),
		values:  []types.Value{types.I1(true)},
	},
	{
		name:    "i64.le_u compares unsigned",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, i64operand(-1)), instr.MustNew(instr.I64_CONST, 0), instr.MustNew(instr.I64_LE_U)}),
		values:  []types.Value{types.I1(false)},
	},
	{
		name:    "i64.ge_s holds for equal operands",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 0), instr.MustNew(instr.I64_CONST, 0), instr.MustNew(instr.I64_GE_S)}),
		values:  []types.Value{types.I1(true)},
	},
	{
		name:    "i64.ge_u compares unsigned",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 0), instr.MustNew(instr.I64_CONST, i64operand(-1)), instr.MustNew(instr.I64_GE_U)}),
		values:  []types.Value{types.I1(false)},
	},
	{
		name:    "i64.to_i32 keeps the low half",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, uint64(int64(1)<<32+1)), instr.MustNew(instr.I64_TO_I32)}),
		values:  []types.Value{types.I32(1)},
	},
	{
		name:    "i64.to_f32_s",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, i64operand(-1)), instr.MustNew(instr.I64_TO_F32_S)}),
		values:  []types.Value{types.F32(float32(int64(-1)))},
	},
	{
		name:    "i64.to_f32_u",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, i64operand(-1)), instr.MustNew(instr.I64_TO_F32_U)}),
		values:  []types.Value{types.F32(float32(uint64(math.MaxUint64)))},
	},
	{
		name:    "i64.to_f64_s",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, i64operand(-1)), instr.MustNew(instr.I64_TO_F64_S)}),
		values:  []types.Value{types.F64(float64(int64(-1)))},
	},
	{
		name:    "i64.to_f64_u",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, i64operand(-1)), instr.MustNew(instr.I64_TO_F64_U)}),
		values:  []types.Value{types.F64(float64(uint64(math.MaxUint64)))},
	},
	{
		name:    "i64.reinterpret_f64 keeps the bits",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F64_CONST, math.Float64bits(1)), instr.MustNew(instr.I64_REINTERPRET_F64)}),
		values:  []types.Value{types.I64(int64(math.Float64bits(1)))},
		exits:   []string{"box"},
	},
	{
		name:    "f32.const pushes its operand",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(1.5)))}),
		values:  []types.Value{types.F32(1.5)},
	},
	{
		name: "f32.add",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(1.5))), instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(2.25))), instr.MustNew(instr.F32_ADD),
		}),
		values: []types.Value{types.F32(3.75)},
	},
	{
		name: "f32.sub",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(5.5))), instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(2.25))), instr.MustNew(instr.F32_SUB),
		}),
		values: []types.Value{types.F32(3.25)},
	},
	{
		name: "f32.mul",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(2.5))), instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(4))), instr.MustNew(instr.F32_MUL),
		}),
		values: []types.Value{types.F32(10)},
	},
	{
		name: "f32.div",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(10))), instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(4))), instr.MustNew(instr.F32_DIV),
		}),
		values: []types.Value{types.F32(2.5)},
	},
	{
		name: "f32.rem takes the sign of the dividend",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(-7))), instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(3))), instr.MustNew(instr.F32_REM),
		}),
		values: []types.Value{types.F32(-1)},
		exits:  []string{"bridge"},
	},
	{
		name: "f32.mod takes the sign of the divisor",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(-7))), instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(3))), instr.MustNew(instr.F32_MOD),
		}),
		values: []types.Value{types.F32(2)},
		exits:  []string{"bridge"},
	},
	{
		name: "f32.rem by zero traps",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(1))), instr.MustNew(instr.F32_CONST, 0), instr.MustNew(instr.F32_REM),
		}),
		err:   interp.ErrDivideByZero,
		exits: []string{"bridge"},
	},
	{
		name: "f32.mod by zero traps",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(1))), instr.MustNew(instr.F32_CONST, 0), instr.MustNew(instr.F32_MOD),
		}),
		err:   interp.ErrDivideByZero,
		exits: []string{"bridge"},
	},
	{
		name:    "f32.abs",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(-3.5))), instr.MustNew(instr.F32_ABS)}),
		values:  []types.Value{types.F32(3.5)},
	},
	{
		name:    "f32.neg",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(3.5))), instr.MustNew(instr.F32_NEG)}),
		values:  []types.Value{types.F32(-3.5)},
	},
	{
		name:    "f32.sqrt",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(9))), instr.MustNew(instr.F32_SQRT)}),
		values:  []types.Value{types.F32(3)},
	},
	{
		name:    "f32.ceil",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(1.2))), instr.MustNew(instr.F32_CEIL)}),
		values:  []types.Value{types.F32(2)},
	},
	{
		name:    "f32.floor",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(1.8))), instr.MustNew(instr.F32_FLOOR)}),
		values:  []types.Value{types.F32(1)},
	},
	{
		name:    "f32.trunc",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(-1.8))), instr.MustNew(instr.F32_TRUNC)}),
		values:  []types.Value{types.F32(-1)},
	},
	{
		name:    "f32.nearest",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(2.5))), instr.MustNew(instr.F32_NEAREST)}),
		values:  []types.Value{types.F32(2)},
	},
	{
		name: "f32.min",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(3))), instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(5))), instr.MustNew(instr.F32_MIN),
		}),
		values: []types.Value{types.F32(3)},
	},
	{
		name: "f32.max",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(3))), instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(5))), instr.MustNew(instr.F32_MAX),
		}),
		values: []types.Value{types.F32(5)},
	},
	{
		name: "f32.copysign",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(3))), instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(-1))), instr.MustNew(instr.F32_COPYSIGN),
		}),
		values: []types.Value{types.F32(-3)},
	},
	{
		name: "f32.eq",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(2))), instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(2))), instr.MustNew(instr.F32_EQ),
		}),
		values: []types.Value{types.I1(true)},
	},
	{
		name: "f32.ne",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(2))), instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(3))), instr.MustNew(instr.F32_NE),
		}),
		values: []types.Value{types.I1(true)},
	},
	{
		name: "f32.lt",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(2))), instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(3))), instr.MustNew(instr.F32_LT),
		}),
		values: []types.Value{types.I1(true)},
	},
	{
		name: "f32.gt",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(3))), instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(2))), instr.MustNew(instr.F32_GT),
		}),
		values: []types.Value{types.I1(true)},
	},
	{
		name: "f32.le",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(2))), instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(2))), instr.MustNew(instr.F32_LE),
		}),
		values: []types.Value{types.I1(true)},
	},
	{
		name: "f32.ge",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(2))), instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(2))), instr.MustNew(instr.F32_GE),
		}),
		values: []types.Value{types.I1(true)},
	},
	{
		name:    "f32.to_i32_s truncates toward zero",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(-3.7))), instr.MustNew(instr.F32_TO_I32_S)}),
		values:  []types.Value{types.I32(-3)},
	},
	{
		name:    "f32.to_i32_u",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(3.7))), instr.MustNew(instr.F32_TO_I32_U)}),
		values:  []types.Value{types.I32(3)},
	},
	{
		name:    "f32.to_i64_s truncates toward zero",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(-3.7))), instr.MustNew(instr.F32_TO_I64_S)}),
		values:  []types.Value{types.I64(-3)},
	},
	{
		name:    "f32.to_i64_u",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(3.7))), instr.MustNew(instr.F32_TO_I64_U)}),
		values:  []types.Value{types.I64(3)},
	},
	{
		name:    "f32.to_f64",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(1.5))), instr.MustNew(instr.F32_TO_F64)}),
		values:  []types.Value{types.F64(float64(float32(1.5)))},
	},
	{
		name:    "f32.reinterpret_i32 keeps the bits",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, uint64(math.Float32bits(1))), instr.MustNew(instr.F32_REINTERPRET_I32)}),
		values:  []types.Value{types.F32(1)},
	},
	{
		name:    "f64.const pushes its operand",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F64_CONST, math.Float64bits(2.5))}),
		values:  []types.Value{types.F64(2.5)},
	},
	{
		name: "f64.add",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(1.5)), instr.MustNew(instr.F64_CONST, math.Float64bits(2.25)), instr.MustNew(instr.F64_ADD),
		}),
		values: []types.Value{types.F64(3.75)},
	},
	{
		name: "f64.sub",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(5.5)), instr.MustNew(instr.F64_CONST, math.Float64bits(2.25)), instr.MustNew(instr.F64_SUB),
		}),
		values: []types.Value{types.F64(3.25)},
	},
	{
		name: "f64.mul",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(2.5)), instr.MustNew(instr.F64_CONST, math.Float64bits(4)), instr.MustNew(instr.F64_MUL),
		}),
		values: []types.Value{types.F64(10)},
	},
	{
		name: "f64.div",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(10)), instr.MustNew(instr.F64_CONST, math.Float64bits(4)), instr.MustNew(instr.F64_DIV),
		}),
		values: []types.Value{types.F64(2.5)},
	},
	{
		name: "f64.copysign takes the sign of a positive NaN",
		// Boxing keeps a NaN's sign, so abs and copysign see it in every tier.
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(1)),
			instr.MustNew(instr.F64_CONST, math.Float64bits(math.Inf(1))), instr.MustNew(instr.F64_CONST, math.Float64bits(math.Inf(1))), instr.MustNew(instr.F64_SUB),
			instr.MustNew(instr.F64_ABS), instr.MustNew(instr.F64_COPYSIGN),
		}),
		values: []types.Value{types.F64(1)},
	},
	{
		name: "f64.copysign takes the sign of a negated NaN",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(1)),
			instr.MustNew(instr.F64_CONST, math.Float64bits(math.Inf(1))), instr.MustNew(instr.F64_CONST, math.Float64bits(math.Inf(1))), instr.MustNew(instr.F64_SUB),
			instr.MustNew(instr.F64_ABS), instr.MustNew(instr.F64_NEG), instr.MustNew(instr.F64_COPYSIGN),
		}),
		values: []types.Value{types.F64(-1)},
	},
	{
		name: "f64.rem takes the sign of the dividend",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(-7)), instr.MustNew(instr.F64_CONST, math.Float64bits(3)), instr.MustNew(instr.F64_REM),
		}),
		values: []types.Value{types.F64(-1)},
		exits:  []string{"bridge"},
	},
	{
		name: "f64.mod takes the sign of the divisor",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(-7)), instr.MustNew(instr.F64_CONST, math.Float64bits(3)), instr.MustNew(instr.F64_MOD),
		}),
		values: []types.Value{types.F64(2)},
		exits:  []string{"bridge"},
	},
	{
		name: "f64.rem by zero traps",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(1)), instr.MustNew(instr.F64_CONST, 0), instr.MustNew(instr.F64_REM),
		}),
		err:   interp.ErrDivideByZero,
		exits: []string{"bridge"},
	},
	{
		name: "f64.mod by zero traps",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(1)), instr.MustNew(instr.F64_CONST, 0), instr.MustNew(instr.F64_MOD),
		}),
		err:   interp.ErrDivideByZero,
		exits: []string{"bridge"},
	},
	{
		name:    "f64.abs",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F64_CONST, math.Float64bits(-3.5)), instr.MustNew(instr.F64_ABS)}),
		values:  []types.Value{types.F64(3.5)},
	},
	{
		name:    "f64.neg",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F64_CONST, math.Float64bits(3.5)), instr.MustNew(instr.F64_NEG)}),
		values:  []types.Value{types.F64(-3.5)},
	},
	{
		name:    "f64.sqrt",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F64_CONST, math.Float64bits(9)), instr.MustNew(instr.F64_SQRT)}),
		values:  []types.Value{types.F64(3)},
	},
	{
		name:    "f64.ceil",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F64_CONST, math.Float64bits(1.2)), instr.MustNew(instr.F64_CEIL)}),
		values:  []types.Value{types.F64(2)},
	},
	{
		name:    "f64.floor",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F64_CONST, math.Float64bits(1.8)), instr.MustNew(instr.F64_FLOOR)}),
		values:  []types.Value{types.F64(1)},
	},
	{
		name:    "f64.trunc",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F64_CONST, math.Float64bits(-1.8)), instr.MustNew(instr.F64_TRUNC)}),
		values:  []types.Value{types.F64(-1)},
	},
	{
		name:    "f64.nearest",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F64_CONST, math.Float64bits(2.5)), instr.MustNew(instr.F64_NEAREST)}),
		values:  []types.Value{types.F64(2)},
	},
	{
		name: "f64.min",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(3)), instr.MustNew(instr.F64_CONST, math.Float64bits(5)), instr.MustNew(instr.F64_MIN),
		}),
		values: []types.Value{types.F64(3)},
	},
	{
		name: "f64.max",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(3)), instr.MustNew(instr.F64_CONST, math.Float64bits(5)), instr.MustNew(instr.F64_MAX),
		}),
		values: []types.Value{types.F64(5)},
	},
	{
		name: "f64.copysign",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(3)), instr.MustNew(instr.F64_CONST, math.Float64bits(-1)), instr.MustNew(instr.F64_COPYSIGN),
		}),
		values: []types.Value{types.F64(-3)},
	},
	{
		name: "f64.eq",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(2)), instr.MustNew(instr.F64_CONST, math.Float64bits(2)), instr.MustNew(instr.F64_EQ),
		}),
		values: []types.Value{types.I1(true)},
	},
	{
		name: "f64.ne",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(2)), instr.MustNew(instr.F64_CONST, math.Float64bits(3)), instr.MustNew(instr.F64_NE),
		}),
		values: []types.Value{types.I1(true)},
	},
	{
		name: "f64.lt",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(2)), instr.MustNew(instr.F64_CONST, math.Float64bits(3)), instr.MustNew(instr.F64_LT),
		}),
		values: []types.Value{types.I1(true)},
	},
	{
		name: "f64.gt",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(3)), instr.MustNew(instr.F64_CONST, math.Float64bits(2)), instr.MustNew(instr.F64_GT),
		}),
		values: []types.Value{types.I1(true)},
	},
	{
		name: "f64.le",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(2)), instr.MustNew(instr.F64_CONST, math.Float64bits(2)), instr.MustNew(instr.F64_LE),
		}),
		values: []types.Value{types.I1(true)},
	},
	{
		name: "f64.ge",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(2)), instr.MustNew(instr.F64_CONST, math.Float64bits(2)), instr.MustNew(instr.F64_GE),
		}),
		values: []types.Value{types.I1(true)},
	},
	{
		name:    "f64.to_i32_s truncates toward zero",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F64_CONST, math.Float64bits(-3.7)), instr.MustNew(instr.F64_TO_I32_S)}),
		values:  []types.Value{types.I32(-3)},
	},
	{
		name:    "f64.to_i32_u",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F64_CONST, math.Float64bits(3.7)), instr.MustNew(instr.F64_TO_I32_U)}),
		values:  []types.Value{types.I32(3)},
	},
	{
		name:    "f64.to_i64_s truncates toward zero",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F64_CONST, math.Float64bits(-3.7)), instr.MustNew(instr.F64_TO_I64_S)}),
		values:  []types.Value{types.I64(-3)},
	},
	{
		name:    "f64.to_i64_u",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F64_CONST, math.Float64bits(3.7)), instr.MustNew(instr.F64_TO_I64_U)}),
		values:  []types.Value{types.I64(3)},
	},
	{
		name:    "f64.to_f32",
		program: program.New([]instr.Instruction{instr.MustNew(instr.F64_CONST, math.Float64bits(1.5)), instr.MustNew(instr.F64_TO_F32)}),
		values:  []types.Value{types.F32(1.5)},
	},
	{
		name:    "f64.reinterpret_i64 keeps the bits",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, math.Float64bits(1)), instr.MustNew(instr.F64_REINTERPRET_I64)}),
		values:  []types.Value{types.F64(1)},
	},
	{
		name: "string.new_utf32 makes a string of code points",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 72), instr.MustNew(instr.I32_CONST, 105), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_NEW, 0),
			instr.MustNew(instr.STRING_NEW_UTF32),
		}, program.WithTypes(types.TypeI32Array())),
		values: []types.Value{types.String("Hi")},
		exits:  []string{"bridge"},
	},
	{
		name:    "string.len",
		program: program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.STRING_LEN)}, program.WithConstants(types.String("Hi"))),
		values:  []types.Value{types.I32(2)},
	},
	{
		name: "string.concat",
		program: program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.STRING_CONCAT)},
			program.WithConstants(types.String("Hi"), types.String("There"))),
		values: []types.Value{types.String("HiThere")},
		exits:  []string{"bridge"},
	},
	{
		name: "string.eq",
		program: program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.STRING_EQ)},
			program.WithConstants(types.String("Go"), types.String("Go"))),
		values: []types.Value{types.I1(true)},
	},
	{
		name: "string.ne",
		program: program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.STRING_NE)},
			program.WithConstants(types.String("Go"), types.String("No"))),
		values: []types.Value{types.I1(true)},
	},
	{
		name: "string.eq of a concatenation and a constant",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.STRING_CONCAT),
			instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.STRING_EQ),
		}, program.WithConstants(types.String("Hi"), types.String("There"), types.String("HiThere"))),
		values: []types.Value{types.I1(true)},
		exits:  []string{"bridge"},
	},
	{
		name: "string.ne of a concatenation and an equal constant",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.STRING_CONCAT),
			instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.STRING_NE),
		}, program.WithConstants(types.String("Hi"), types.String("There"), types.String("HiThere"))),
		values: []types.Value{types.I1(false)},
		exits:  []string{"bridge"},
	},
	{
		name: "a concatenation keeps its value after another is made from it",
		program: program.New([]instr.Instruction{

			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.STRING_CONCAT),
			instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.STRING_CONCAT),
			instr.MustNew(instr.DROP),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.STRING_EQ),
		}, program.WithConstants(types.String("Hi"), types.String("There"), types.String("HiThere")),
			program.WithLocals(types.TypeString())),
		values: []types.Value{types.I1(true)},
		exits:  []string{"bridge"},
	},
	{
		name:    "string.concat of two empty strings",
		program: program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.STRING_CONCAT)}, program.WithConstants(types.String(""), types.String(""))),
		values:  []types.Value{types.String("")},
		exits:   []string{"bridge"},
	},
	{
		name: "a concatenation is unchanged by a longer one built from it",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.STRING_CONCAT),
			instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.STRING_CONCAT),
			instr.MustNew(instr.DROP),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CONST_GET, 3), instr.MustNew(instr.STRING_EQ),
		}, program.WithConstants(
			types.String("abc"), types.String("def"), types.String("0123456789abcdef"), types.String("abcdef")),
			program.WithLocals(types.TypeString())),
		values: []types.Value{types.I1(true)},
		exits:  []string{"bridge"},
	},
	{
		name: "string.eq of a concatenation made after another was dropped",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.STRING_CONCAT), instr.MustNew(instr.DROP),
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.STRING_CONCAT),
			instr.MustNew(instr.CONST_GET, 3), instr.MustNew(instr.STRING_EQ),
		}, program.WithConstants(types.String("a"), types.String("b"), types.String("c"), types.String("ac"))),
		values: []types.Value{types.I1(true)},
		exits:  []string{"bridge"},
	},
	{
		name: "string.eq of null traps",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.REF_NULL), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.STRING_EQ),
		}, program.WithConstants(types.String("Go"))),
		err:   interp.ErrTypeMismatch,
		exits: []string{"deopt"},
	},
	{
		name: "string.lt",
		program: program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.STRING_LT)},
			program.WithConstants(types.String("Go"), types.String("No"))),
		values: []types.Value{types.I1(true)},
	},
	{
		name: "string.gt",
		program: program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.STRING_GT)},
			program.WithConstants(types.String("No"), types.String("Go"))),
		values: []types.Value{types.I1(true)},
	},
	{
		name: "string.le",
		program: program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.STRING_LE)},
			program.WithConstants(types.String("Go"), types.String("Go"))),
		values: []types.Value{types.I1(true)},
	},
	{
		name: "string.ge",
		program: program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.STRING_GE)},
			program.WithConstants(types.String("Go"), types.String("Go"))),
		values: []types.Value{types.I1(true)},
	},
	{
		name:    "string.encode_utf32 returns the code points",
		program: program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.STRING_ENCODE_UTF32)}, program.WithConstants(types.String("Hi"))),
		values:  []types.Value{types.TypedArray[int32]{72, 105}},
		exits:   []string{"bridge"},
	},
	{
		name: "array.new takes its elements from the stack",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 20), instr.MustNew(instr.I32_CONST, 30), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.ARRAY_NEW, 0),
		}, program.WithTypes(types.TypeI32Array())),
		values: []types.Value{types.TypedArray[int32]{10, 20, 30}},
		exits:  []string{"bridge"},
	},
	{
		name:    "array.new_default of i32 is zeros",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0)}, program.WithTypes(types.TypeI32Array())),
		values:  []types.Value{types.TypedArray[int32]{0, 0, 0}},
		exits:   []string{"bridge"},
	},
	{
		name: "array.new_default of any is zeros",
		program: program.New(
			[]instr.Instruction{instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0)},
			program.WithTypes(types.NewArrayType(types.TypeAny())),
		),
		values: []types.Value{newArray(nil, types.NewArrayType(types.TypeAny()), types.BoxedNull, types.BoxedNull)},
		exits:  []string{"bridge"},
	},
	{
		name: "array.len",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 20), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_NEW, 0),
			instr.MustNew(instr.ARRAY_LEN),
		}, program.WithTypes(types.TypeI32Array())),
		values: []types.Value{types.I32(2)},
		exits:  []string{"bridge"},
	},
	{
		name: "array.get reads an element",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 100), instr.MustNew(instr.I32_CONST, 200), instr.MustNew(instr.I32_CONST, 300), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.ARRAY_NEW, 0),
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_GET),
		}, program.WithTypes(types.TypeI32Array())),
		values:   []types.Value{types.I32(200)},
		threaded: true,
	},
	{
		name: "array.set writes an element",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.ARRAY_NEW, 0),
			instr.MustNew(instr.DUP),
			instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, 99), instr.MustNew(instr.ARRAY_SET),
			instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET),
		}, program.WithTypes(types.TypeI32Array())),
		values:   []types.Value{types.I32(99)},
		threaded: true,
	},
	{
		name: "array.fill writes a range",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.DUP),
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.ARRAY_FILL),
			instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_GET),
		}, program.WithTypes(types.TypeI32Array())),
		values: []types.Value{types.I32(7)},
		exits:  []string{"bridge"},
	},
	{
		name: "array.fill writes a range of floats",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.DUP),
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.F64_CONST, math.Float64bits(1.5)), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.ARRAY_FILL),
			instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_GET),
		}, program.WithTypes(types.TypeF64Array())),
		values: []types.Value{types.F64(1.5)},
		exits:  []string{"bridge"},
	},
	{
		name: "an array stored in an array is read back",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.DUP),
			instr.MustNew(instr.I32_CONST, 0),
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.DUP),
			instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, 9), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.ARRAY_FILL),
			instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_COPY),
			instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET),
		}, program.WithTypes(types.TypeI32Array())),
		values: []types.Value{types.I32(9)},
		exits:  []string{"bridge"},
	},
	{
		name: "array.append adds elements at the end",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_NEW, 0),
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.I32_CONST, 4), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_APPEND),
		}, program.WithTypes(types.TypeI32Array())),
		values: []types.Value{types.TypedArray[int32]{1, 2, 3, 4}},
		exits:  []string{"bridge"},
	},
	{
		name: "array.delete returns the removed element",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.ARRAY_NEW, 0),
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_DELETE),
		}, program.WithTypes(types.TypeI32Array())),
		values:   []types.Value{types.I32(2)},
		threaded: true,
	},
	{
		name: "array.slice returns a range",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 20), instr.MustNew(instr.I32_CONST, 30), instr.MustNew(instr.I32_CONST, 40), instr.MustNew(instr.I32_CONST, 4), instr.MustNew(instr.ARRAY_NEW, 0),
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.ARRAY_SLICE),
		}, program.WithTypes(types.TypeI32Array())),
		values: []types.Value{types.TypedArray[int32]{20, 30}},
		exits:  []string{"bridge"},
	},
	{
		name: "an unwritten element of an any array under an i32 array local is null",

		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET),
		},
			program.WithTypes(types.NewArrayType(types.TypeAny())),
			program.WithLocals(types.TypeI32Array()),
		),
		values: []types.Value{types.Null},
		exits:  []string{"bridge"},
	},
	{
		name: "an f32 array under an i32 array local reads as its element",

		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET),
		},
			program.WithConstants(types.TypedArray[float32]{1.5}),
			program.WithLocals(types.TypeI32Array()),
		),
		values: []types.Value{types.F32(1.5)},
		exits:  []string{"bridge"},
	},
	{
		name: "struct.new takes its fields from the stack",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.F64_CONST, math.Float64bits(2.5)), instr.MustNew(instr.STRUCT_NEW, 0),
		}, program.WithTypes(types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeF64())))),
		values: []types.Value{types.NewStruct(nil,
			types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeF64())),
			types.BoxI32(7), types.BoxF64(2.5),
		)},
		exits: []string{"bridge"},
	},
	{
		name: "struct.new_default is zeros",
		program: program.New([]instr.Instruction{instr.MustNew(instr.STRUCT_NEW_DEFAULT, 0)},
			program.WithTypes(types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeF64())))),
		values: []types.Value{types.NewStruct(nil, types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeF64())))},
		exits:  []string{"bridge"},
	},
	{
		name: "an unwritten any field is null",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.STRUCT_NEW_DEFAULT, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.STRUCT_GET),
			instr.MustNew(instr.REF_IS_NULL),
		}, program.WithTypes(types.NewStructType(types.NewStructField(types.TypeAny())))),
		values: []types.Value{types.I1(true)},
		exits:  []string{"bridge"},
	},
	{
		name: "ref.test refuses a null field",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.STRUCT_NEW_DEFAULT, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.STRUCT_GET),
			instr.MustNew(instr.REF_TEST, 1),
		}, program.WithTypes(types.NewStructType(types.NewStructField(types.TypeAny())), types.TypeF64())),
		values: []types.Value{types.I1(false)},
		exits:  []string{"bridge"},
	},
	{
		name: "a second unwritten any field is null",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.STRUCT_NEW_DEFAULT, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.STRUCT_GET),
			instr.MustNew(instr.REF_IS_NULL),
		}, program.WithTypes(types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.NewStructType(types.NewStructField(types.TypeI32())))))),
		values: []types.Value{types.I1(true)},
		exits:  []string{"bridge"},
	},
	{
		name:    "an unwritten struct local is null",
		program: program.New([]instr.Instruction{instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.REF_IS_NULL)}, program.WithLocals(types.TypeAny())),
		values:  []types.Value{types.I1(true)},
	},
	{
		name: "a zero i32 in an any local is not null",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.REF_IS_NULL),
		}, program.WithLocals(types.TypeAny())),
		values: []types.Value{types.I1(false)},
	},
	{
		name: "a zero i64 in an any local is not null",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, 0), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.REF_IS_NULL),
		}, program.WithLocals(types.TypeAny())),
		values: []types.Value{types.I1(false)},
	},
	{
		name: "a zero f64 in an any local is not null",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, 0), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.REF_IS_NULL),
		}, program.WithLocals(types.TypeAny())),
		values: []types.Value{types.I1(false)},
	},
	{
		name: "a NaN in an any local is not null",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(math.NaN())), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.REF_IS_NULL),
		}, program.WithLocals(types.TypeAny())),
		values: []types.Value{types.I1(false)},
	},
	{
		name: "an empty string is not null",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.REF_IS_NULL),
		}, program.WithLocals(types.TypeAny()), program.WithConstants(types.String(""))),
		values: []types.Value{types.I1(false)},
	},
	{
		name: "a struct is not null",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.STRUCT_NEW_DEFAULT, 0), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.REF_IS_NULL),
		}, program.WithLocals(types.TypeAny()), program.WithTypes(types.NewStructType(types.NewStructField(types.TypeI32())))),
		values: []types.Value{types.I1(false)},
		exits:  []string{"bridge"},
	},
	{
		name: "struct.get reads the second field",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.F64_CONST, math.Float64bits(2.5)), instr.MustNew(instr.STRUCT_NEW, 0),
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.STRUCT_GET),
		}, program.WithTypes(types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeF64())))),
		values: []types.Value{types.F64(2.5)},
		exits:  []string{"bridge"},
	},
	{
		name: "struct.set writes a field",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.F64_CONST, math.Float64bits(2.5)), instr.MustNew(instr.STRUCT_NEW, 0),
			instr.MustNew(instr.DUP),
			instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, 99), instr.MustNew(instr.STRUCT_SET),
			instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.STRUCT_GET),
		}, program.WithTypes(types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeF64())))),
		values: []types.Value{types.I32(99)},
		exits:  []string{"bridge"},
	},
	{
		name: "struct.get reads a field of a struct in a local",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.F64_CONST, math.Float64bits(2.5)), instr.MustNew(instr.STRUCT_NEW, 0),
			instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.STRUCT_GET),
		},
			program.WithTypes(types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeF64()))),
			program.WithLocals(types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeF64()))),
		),
		values: []types.Value{types.I32(7)},
		exits:  []string{"bridge"},
	},
	{
		name: "struct.get reads the second field of a struct in a local",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.F64_CONST, math.Float64bits(2.5)), instr.MustNew(instr.STRUCT_NEW, 0),
			instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.STRUCT_GET),
		},
			program.WithTypes(types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeF64()))),
			program.WithLocals(types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeF64()))),
		),
		values: []types.Value{types.F64(2.5)},
		exits:  []string{"bridge"},
	},
	{
		name: "struct.get takes its index from a constant",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.F64_CONST, math.Float64bits(2.5)), instr.MustNew(instr.STRUCT_NEW, 0),
			instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.STRUCT_GET),
		},
			program.WithTypes(types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeF64()))),
			program.WithLocals(types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeF64()))),
			program.WithConstants(types.I32(1)),
		),
		values:   []types.Value{types.F64(2.5)},
		threaded: true,
	},
	{
		name: "struct.get reads a string field",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.STRUCT_NEW, 0),
			instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.STRUCT_GET),
		},
			program.WithConstants(types.String("hi")),
			program.WithTypes(types.NewStructType(types.NewStructField(types.TypeString()))),
			program.WithLocals(types.NewStructType(types.NewStructField(types.TypeString()))),
		),
		values: []types.Value{types.String("hi")},
		exits:  []string{"bridge"},
	},
	{
		name: "struct.get of an i32 traps",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.STRUCT_GET),
		}, program.WithLocals(types.NewStructType(types.NewStructField(types.TypeI32())))),
		err:   interp.ErrTypeMismatch,
		exits: []string{"bridge"},
	},
	{
		name: "struct.get of an unwritten local traps",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.STRUCT_GET),
		}, program.WithLocals(types.NewStructType(types.NewStructField(types.TypeI32())))),
		err:   interp.ErrTypeMismatch,
		exits: []string{"bridge"},
	},
	{
		name: "struct.get of null traps",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.REF_NULL), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.STRUCT_GET),
		}, program.WithLocals(types.NewStructType(types.NewStructField(types.TypeI32())))),
		err:   interp.ErrTypeMismatch,
		exits: []string{"bridge"},
	},
	{
		name: "struct.get past the last field traps for a one-field struct",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 9), instr.MustNew(instr.STRUCT_NEW, 0),
			instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.STRUCT_GET),
		},
			program.WithTypes(types.NewStructType(types.NewStructField(types.TypeI32()))),
			program.WithLocals(types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeF64()))),
		),
		err:   interp.ErrSegmentationFault,
		exits: []string{"bridge"},
	},
	{
		name: "struct.get far past the last field traps",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.STRUCT_NEW, 0),
			instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.STRUCT_GET),
		},
			program.WithTypes(types.NewStructType(types.NewStructField(types.TypeI32()))),
			program.WithLocals(types.NewStructType(types.NewStructField(types.TypeI32()))),
		),
		err:      interp.ErrSegmentationFault,
		threaded: true,
	},
	{
		name: "an array stored in a global is read back",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 20), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_NEW, 0),
			instr.MustNew(instr.GLOBAL_SET, 0),
			instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_GET),
		},
			program.WithTypes(types.TypeI32Array()),
			program.WithGlobals(types.TypeI32Array()),
		),
		values:   []types.Value{types.I32(20)},
		threaded: true,
	},
	{
		name: "a struct stored in a global is read back",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.F64_CONST, math.Float64bits(2.5)), instr.MustNew(instr.STRUCT_NEW, 0),
			instr.MustNew(instr.GLOBAL_SET, 0),
			instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.STRUCT_GET),
		},
			program.WithTypes(types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeF64()))),
			program.WithGlobals(types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeF64()))),
		),
		values:   []types.Value{types.I32(7)},
		threaded: true,
	},
	{
		name: "an any array stored in a global is read back",

		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.GLOBAL_SET, 0),
			instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET),
		},
			program.WithTypes(types.TypeI32Array()),
			program.WithGlobals(types.TypeI32Array()),
		),
		values:   []types.Value{types.I32(0)},
		threaded: true,
	},
	{
		name: "an f32 array stored in a global is read back",

		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.GLOBAL_SET, 0),
			instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET),
		},
			program.WithConstants(types.TypedArray[float32]{1.5}),
			program.WithGlobals(types.TypeF32Array()),
		),
		values:   []types.Value{types.F32(1.5)},
		threaded: true,
	},
	{
		name: "a closure reads an element of a captured array",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 20), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_NEW, 0),
			instr.MustNew(instr.CONST_GET, 0),
			instr.MustNew(instr.CLOSURE_NEW),
			instr.MustNew(instr.CALL),
		},
			program.WithTypes(types.TypeI32Array()),
			program.WithConstants(types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
				Captures(types.TypeI32Array()).
				Append(instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_GET), instr.MustNew(instr.RETURN)).
				MustBuild()),
		),
		values: []types.Value{types.I32(20)},
		exits:  []string{"bridge"},
	},
	{
		name: "a closure reads a field of a captured struct",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.F64_CONST, math.Float64bits(2.5)), instr.MustNew(instr.STRUCT_NEW, 0),
			instr.MustNew(instr.CONST_GET, 0),
			instr.MustNew(instr.CLOSURE_NEW),
			instr.MustNew(instr.CALL),
		},
			program.WithTypes(types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeF64()))),
			program.WithConstants(types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
				Captures(types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeF64()))).
				Append(instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.STRUCT_GET), instr.MustNew(instr.RETURN)).
				MustBuild()),
		),
		values: []types.Value{types.I32(7)},
		exits:  []string{"bridge", "call"},
	},
	{
		name: "a closure reads an unwritten element of a captured array",

		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.CONST_GET, 0),
			instr.MustNew(instr.CLOSURE_NEW),
			instr.MustNew(instr.CALL),
		},
			program.WithTypes(types.TypeI32Array()),
			program.WithConstants(types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
				Captures(types.TypeI32Array()).
				Append(instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET), instr.MustNew(instr.RETURN)).
				MustBuild()),
		),
		values: []types.Value{types.I32(0)},
		exits:  []string{"bridge"},
	},
	{
		name: "a closure reads an element of a captured f32 array",

		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0),
			instr.MustNew(instr.CONST_GET, 1),
			instr.MustNew(instr.CLOSURE_NEW),
			instr.MustNew(instr.CALL),
		},
			program.WithConstants(
				types.TypedArray[float32]{1.5},
				types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeF32()}}).
					Captures(types.TypeF32Array()).
					Append(instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET), instr.MustNew(instr.RETURN)).
					MustBuild(),
			),
		),
		values: []types.Value{types.F32(1.5)},
		exits:  []string{"bridge"},
	},
	{
		name: "closure.new refuses an i32 for an array capture",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_NEW, 0),
			instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET),
			instr.MustNew(instr.CONST_GET, 0),
			instr.MustNew(instr.CLOSURE_NEW),
			instr.MustNew(instr.CALL),
		},
			program.WithTypes(types.NewArrayType(types.TypeAny())),
			program.WithConstants(types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
				Captures(types.TypeI32Array()).
				Append(instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET), instr.MustNew(instr.RETURN)).
				MustBuild()),
		),
		err:      interp.ErrTypeMismatch,
		threaded: true,
	},
	{
		name: "closure.new refuses an i32 for a struct capture",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_NEW, 0),
			instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET),
			instr.MustNew(instr.CONST_GET, 0),
			instr.MustNew(instr.CLOSURE_NEW),
			instr.MustNew(instr.CALL),
		},
			program.WithTypes(types.NewArrayType(types.TypeAny())),
			program.WithConstants(types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
				Captures(types.NewStructType(types.NewStructField(types.TypeI32()))).
				Append(instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.STRUCT_GET), instr.MustNew(instr.RETURN)).
				MustBuild()),
		),
		err:      interp.ErrTypeMismatch,
		threaded: true,
	},
	{
		name: "map.get finds a key",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_CONST, 20), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_GET),
		}, program.WithTypes(types.NewMapType(types.TypeI32(), types.TypeI32()))),
		values: []types.Value{types.I32(10)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.get finds a constant string key by an equal concatenation",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.STRING_CONCAT),
			instr.MustNew(instr.MAP_GET),
		}, program.WithTypes(types.NewMapType(types.TypeString(), types.TypeI32())),
			program.WithConstants(types.String("Hi"), types.String("There"), types.String("HiThere"))),
		values: []types.Value{types.I32(10)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.get finds a concatenated key by an equal constant",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.STRING_CONCAT),
			instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.MAP_GET),
		}, program.WithTypes(types.NewMapType(types.TypeString(), types.TypeI32())),
			program.WithConstants(types.String("Hi"), types.String("There"), types.String("HiThere"))),
		values: []types.Value{types.I32(10)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.delete removes a key by an equal concatenation",
		// A key deleted through a ref of equal content is gone.
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.DUP), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.STRING_CONCAT), instr.MustNew(instr.MAP_DELETE),
			instr.MustNew(instr.MAP_LEN),
		}, program.WithTypes(types.NewMapType(types.TypeString(), types.TypeI32())),
			program.WithConstants(types.String("Hi"), types.String("There"), types.String("HiThere"))),
		values: []types.Value{types.I32(0)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.set through a concatenation updates the constant's entry",
		// A key set through a ref of equal content replaces the value and keeps its place.
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.CONST_GET, 3), instr.MustNew(instr.I32_CONST, 20), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.DUP), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.STRING_CONCAT), instr.MustNew(instr.I32_CONST, 30), instr.MustNew(instr.MAP_SET),
			instr.MustNew(instr.DUP), instr.MustNew(instr.MAP_LEN), instr.MustNew(instr.LOCAL_SET, 1),
			instr.MustNew(instr.DUP), instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.MAP_GET), instr.MustNew(instr.LOCAL_SET, 2),
			instr.MustNew(instr.CONST_GET, 4), instr.MustNew(instr.CALL), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET),
			instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 2),
		}, program.WithTypes(types.NewMapType(types.TypeString(), types.TypeI32()), types.NewArrayType(types.TypeString())), program.WithTags(keysTag),
			program.WithConstants(types.String("Hi"), types.String("There"), types.String("HiThere"), types.String("other"), keysOf(types.NewMapType(types.TypeString(), types.TypeI32()))),
			program.WithLocals(types.TypeI32(), types.TypeI32(), types.TypeI32())),
		values: []types.Value{types.I32(30), types.I32(2), types.String("HiThere")},
		exits:  []string{"bridge", "deopt", "call"},
	},
	{
		name: "map.keys lists concatenated keys",
		// A key deleted and set again goes last, whichever ref sets it.
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.CONST_GET, 3), instr.MustNew(instr.I32_CONST, 20), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.DUP), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.STRING_CONCAT), instr.MustNew(instr.MAP_DELETE),
			instr.MustNew(instr.DUP), instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.I32_CONST, 11), instr.MustNew(instr.MAP_SET),
			instr.MustNew(instr.CONST_GET, 4), instr.MustNew(instr.CALL), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_GET),
		}, program.WithTypes(types.NewMapType(types.TypeString(), types.TypeI32()), types.NewArrayType(types.TypeString())), program.WithTags(keysTag),
			program.WithConstants(types.String("Hi"), types.String("There"), types.String("HiThere"), types.String("other"), keysOf(types.NewMapType(types.TypeString(), types.TypeI32()))),
			program.WithLocals(types.NewArrayType(types.TypeString()))),
		values: []types.Value{types.String("HiThere"), types.String("other")},
		exits:  []string{"bridge", "call"},
	},
	{
		name: "map.get of an i32 keyed map returns its value and length",
		// An i8 key and an i32 key of the same value are one key of an any map.
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_NEW, 0), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 1), instr.MustNew(instr.LOCAL_SET, 1),
			instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_SET),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET), instr.MustNew(instr.I32_CONST, 20), instr.MustNew(instr.MAP_SET),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.MAP_LEN),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_GET),
		}, program.WithTypes(types.NewMapType(types.TypeAny(), types.TypeI32()), types.TypeI8Array()),
			program.WithLocals(types.NewMapType(types.TypeAny(), types.TypeI32()), types.TypeI8Array())),
		values: []types.Value{types.I32(20), types.I32(1)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.get treats negative zero as zero",
		// -0 and +0 are one key of an any map.
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, 1<<63), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_NEW, 0), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.F64_CONST, 0), instr.MustNew(instr.I32_CONST, 20), instr.MustNew(instr.MAP_SET),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.MAP_LEN),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.F64_CONST, 1<<63), instr.MustNew(instr.MAP_GET),
		}, program.WithTypes(types.NewMapType(types.TypeAny(), types.TypeI32())),
			program.WithLocals(types.NewMapType(types.TypeAny(), types.TypeI32()))),
		values: []types.Value{types.I32(20), types.I32(1)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.get of a wide i64 key",
		// A wide i64 key of an any map is found through another cell of equal value.
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, 1<<60), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_NEW, 0), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I64_CONST, 1<<60), instr.MustNew(instr.MAP_GET),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I64_CONST, 7), instr.MustNew(instr.MAP_GET),
		}, program.WithTypes(types.NewMapType(types.TypeAny(), types.TypeI32())),
			program.WithLocals(types.NewMapType(types.TypeAny(), types.TypeI32()))),
		values: []types.Value{types.I32(0), types.I32(10)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.get of a null key",
		// A null key of an any map is a key.
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.REF_NULL), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_NEW, 0), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.REF_NULL), instr.MustNew(instr.MAP_GET),
		}, program.WithTypes(types.NewMapType(types.TypeAny(), types.TypeI32())),
			program.WithLocals(types.NewMapType(types.TypeAny(), types.TypeI32()))),
		values: []types.Value{types.I32(10)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.get of a struct key is by identity",
		// A struct key of an any map is its identity: another struct of equal fields is another key.
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.STRUCT_NEW_DEFAULT, 1), instr.MustNew(instr.LOCAL_SET, 1),
			instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_NEW, 0), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.MAP_GET),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.STRUCT_NEW_DEFAULT, 1), instr.MustNew(instr.MAP_GET),
		}, program.WithTypes(types.NewMapType(types.TypeAny(), types.TypeI32()), types.NewStructType(types.NewStructField(types.TypeI32()))),
			program.WithLocals(types.NewMapType(types.TypeAny(), types.TypeI32()), types.NewStructType(types.NewStructField(types.TypeI32())))),
		values: []types.Value{types.I32(0), types.I32(10)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.get finds a key by a second equal concatenation",
		// A string key of an any map is found through a ref of equal content.
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_NEW, 0), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.STRING_CONCAT), instr.MustNew(instr.MAP_GET),
		}, program.WithTypes(types.NewMapType(types.TypeAny(), types.TypeI32())),
			program.WithConstants(types.String("Hi"), types.String("There"), types.String("HiThere")),
			program.WithLocals(types.NewMapType(types.TypeAny(), types.TypeI32()))),
		values: []types.Value{types.I32(10)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.get with an i32 key of a string map traps",
		// A scalar is no key of a string map.
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_GET),
		}, program.WithTypes(types.NewMapType(types.TypeString(), types.TypeI32())), program.WithConstants(types.String("one"))),
		err:   interp.ErrTypeMismatch,
		exits: []string{"bridge"},
	},
	{
		name: "map.delete with an array key of a string map traps",
		// An array is no key of a string map.
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_NEW, 1), instr.MustNew(instr.MAP_DELETE),
		}, program.WithTypes(types.NewMapType(types.TypeString(), types.TypeI32()), types.NewArrayType(types.TypeI32())), program.WithConstants(types.String("one"))),
		err:   interp.ErrTypeMismatch,
		exits: []string{"bridge"},
	},
	{
		name: "map.get finds a key by an equal concatenation",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.STRING_CONCAT),
			instr.MustNew(instr.MAP_GET),
		}, program.WithTypes(types.NewMapType(types.TypeAny(), types.TypeI32())),
			program.WithConstants(types.String("Hi"), types.String("There"), types.String("HiThere"))),
		values: []types.Value{types.I32(10)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.get of a computed i1 key",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_EQZ),
			instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_EQZ), instr.MustNew(instr.MAP_GET),
		}, program.WithTypes(types.NewMapType(types.TypeAny(), types.TypeI32()))),
		values: []types.Value{types.I32(10)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.new_default is empty",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 4), instr.MustNew(instr.MAP_NEW_DEFAULT, 0),
			instr.MustNew(instr.MAP_LEN),
		}, program.WithTypes(types.NewMapType(types.TypeI32(), types.TypeI32()))),
		values: []types.Value{types.I32(0)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.len counts the entries",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_CONST, 20), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.MAP_LEN),
		}, program.WithTypes(types.NewMapType(types.TypeI32(), types.TypeI32()))),
		values: []types.Value{types.I32(2)},
		exits:  []string{"bridge"},
	},
	{
		name: "negative zero and zero are one f64 key",
		// -0 and +0 are one f64 key.
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(math.Copysign(0, -1))), instr.MustNew(instr.I32_CONST, 10),
			instr.MustNew(instr.F64_CONST, 0), instr.MustNew(instr.I32_CONST, 20), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.MAP_LEN),
		}, program.WithTypes(types.NewMapType(types.TypeF64(), types.TypeI32()))),
		values: []types.Value{types.I32(1)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.get by negative zero finds the last write to zero",
		// -0 and +0 are one f64 key.
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(math.Copysign(0, -1))), instr.MustNew(instr.I32_CONST, 10),
			instr.MustNew(instr.F64_CONST, 0), instr.MustNew(instr.I32_CONST, 20), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.F64_CONST, math.Float64bits(math.Copysign(0, -1))), instr.MustNew(instr.MAP_GET),
		}, program.WithTypes(types.NewMapType(types.TypeF64(), types.TypeI32()))),
		values: []types.Value{types.I32(20)},
		exits:  []string{"bridge"},
	},
	{
		name: "two f64 NaNs are two keys",
		// NaN never matches, so both entries stay.
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(math.NaN())), instr.MustNew(instr.I32_CONST, 10),
			instr.MustNew(instr.F64_CONST, math.Float64bits(math.NaN())), instr.MustNew(instr.I32_CONST, 20), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.MAP_LEN),
		}, program.WithTypes(types.NewMapType(types.TypeF64(), types.TypeI32()))),
		values: []types.Value{types.I32(2)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.get never finds an f64 NaN key",
		// NaN never matches, so get misses.
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(math.NaN())), instr.MustNew(instr.I32_CONST, 10),
			instr.MustNew(instr.F64_CONST, math.Float64bits(math.NaN())), instr.MustNew(instr.I32_CONST, 20), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.F64_CONST, math.Float64bits(math.NaN())), instr.MustNew(instr.MAP_GET),
		}, program.WithTypes(types.NewMapType(types.TypeF64(), types.TypeI32()))),
		values: []types.Value{types.I32(0)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.get by zero finds a negative zero key",
		// A key set as -0 is found by +0.
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F64_CONST, math.Float64bits(math.Copysign(0, -1))), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.F64_CONST, 0), instr.MustNew(instr.MAP_GET),
		}, program.WithTypes(types.NewMapType(types.TypeF64(), types.TypeI32()))),
		values: []types.Value{types.I32(10)},
		exits:  []string{"bridge"},
	},
	{
		name: "negative zero and zero are one f32 key",
		// -0 and +0 are one f32 key.
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(float32(math.Copysign(0, -1))))), instr.MustNew(instr.I32_CONST, 10),
			instr.MustNew(instr.F32_CONST, 0), instr.MustNew(instr.I32_CONST, 20), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.MAP_LEN),
		}, program.WithTypes(types.NewMapType(types.TypeF32(), types.TypeI32()))),
		values: []types.Value{types.I32(1)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.get by zero finds a negative zero f32 key",
		// A key set as -0 is found by +0.
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(float32(math.Copysign(0, -1))))), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.F32_CONST, 0), instr.MustNew(instr.MAP_GET),
		}, program.WithTypes(types.NewMapType(types.TypeF32(), types.TypeI32()))),
		values: []types.Value{types.I32(10)},
		exits:  []string{"bridge"},
	},
	{
		name: "two f32 NaNs are two keys",
		// NaN never matches, so both f32 entries stay.
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(float32(math.NaN())))), instr.MustNew(instr.I32_CONST, 10),
			instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(float32(math.NaN())))), instr.MustNew(instr.I32_CONST, 20), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.MAP_LEN),
		}, program.WithTypes(types.NewMapType(types.TypeF32(), types.TypeI32()))),
		values: []types.Value{types.I32(2)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.get never finds an f32 NaN key",
		// NaN never matches, so an f32 get misses.
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(float32(math.NaN())))), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(float32(math.NaN())))), instr.MustNew(instr.MAP_GET),
		}, program.WithTypes(types.NewMapType(types.TypeF32(), types.TypeI32()))),
		values: []types.Value{types.I32(0)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.get of a missing key is zero",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.MAP_GET),
		}, program.WithTypes(types.NewMapType(types.TypeI32(), types.TypeI32()))),
		values: []types.Value{types.I32(0)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.get reads a small value",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1),
			instr.MustNew(instr.I32_CONST, 42),
			instr.MustNew(instr.I32_CONST, 1),
			instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.I32_CONST, 1),
			instr.MustNew(instr.MAP_GET),
		}, program.WithTypes(types.NewMapType(types.TypeI32(), types.TypeAny()))),
		values: []types.Value{types.I32(42)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.lookup reports the key found",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_LOOKUP),
		}, program.WithTypes(types.NewMapType(types.TypeI32(), types.TypeI32()))),
		values: []types.Value{types.I1(true), types.I32(10)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.set adds a key",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.DUP),
			instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_CONST, 20), instr.MustNew(instr.MAP_SET),
			instr.MustNew(instr.MAP_LEN),
		}, program.WithTypes(types.NewMapType(types.TypeI32(), types.TypeI32()))),
		values: []types.Value{types.I32(2)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.delete removes a key",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_CONST, 20), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.DUP),
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_DELETE),
			instr.MustNew(instr.MAP_LEN),
		}, program.WithTypes(types.NewMapType(types.TypeI32(), types.TypeI32()))),
		values: []types.Value{types.I32(1)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.clear empties the map",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.DUP),
			instr.MustNew(instr.MAP_CLEAR),
			instr.MustNew(instr.MAP_LEN),
		}, program.WithTypes(types.NewMapType(types.TypeI32(), types.TypeI32()))),
		values: []types.Value{types.I32(0)},
		exits:  []string{"bridge"},
	},
	{
		name: "map.keys of a literal map has its length",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_CONST, 20), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL), instr.MustNew(instr.ARRAY_LEN),
		}, program.WithTypes(types.NewMapType(types.TypeI32(), types.TypeI32()), types.NewArrayType(types.TypeI32())), program.WithTags(keysTag),
			program.WithConstants(keysOf(types.NewMapType(types.TypeI32(), types.TypeI32())))),
		values: []types.Value{types.I32(2)},
		exits:  []string{"bridge", "call"},
	},
	{
		name: "map.keys keeps insertion order",
		// Keys come back in insertion order: an update keeps its place, a deleted
		// key set again goes last.
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.I32_CONST, 30), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 10),
			instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_CONST, 20), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.DUP), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.MAP_DELETE),
			instr.MustNew(instr.DUP), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 11), instr.MustNew(instr.MAP_SET),
			instr.MustNew(instr.DUP), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.I32_CONST, 31), instr.MustNew(instr.MAP_SET),
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_GET),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_GET),
		}, program.WithTypes(types.NewMapType(types.TypeI32(), types.TypeI32()), types.NewArrayType(types.TypeI32())), program.WithLocals(types.NewArrayType(types.TypeI32())), program.WithTags(keysTag),
			program.WithConstants(keysOf(types.NewMapType(types.TypeI32(), types.TypeI32())))),
		values: []types.Value{types.I32(3), types.I32(2), types.I32(1)},
		exits:  []string{"bridge", "call"},
	},
	{
		name: "map.keys holds a concatenated key past the map",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.STRING_CONCAT),
			instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.DUP), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.CALL),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.MAP_CLEAR),
			instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET),
		}, program.WithTypes(types.NewMapType(types.TypeString(), types.TypeI32()), types.NewArrayType(types.TypeString())), program.WithTags(keysTag),
			program.WithConstants(types.String("Hi"), types.String("There"), keysOf(types.NewMapType(types.TypeString(), types.TypeI32()))),
			program.WithLocals(types.NewMapType(types.TypeString(), types.TypeI32()))),
		values: []types.Value{types.String("HiThere")},
		exits:  []string{"bridge", "deopt", "call"},
	},
	{
		name: "a map walker yields the first key",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 10), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.MAP_ITER, 0), instr.MustNew(instr.RESUME, 1, 0, 1, 1), instr.MustNew(instr.UNREACHABLE), instr.MustNew(instr.DROP),
		}, program.WithTypes(types.NewMapType(types.TypeI32(), types.TypeI32())), program.WithTags(&types.Tag{Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}})),
		values: []types.Value{types.I32(1)},
		exits:  []string{"bridge"},
	},
	{
		name: "throw ends the run with the thrown value",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 99),
			instr.MustNew(instr.THROW),
			instr.MustNew(instr.I32_CONST, 0),
			instr.MustNew(instr.NOP),
		}, program.WithHandlers(instr.Handler{Start: 0, End: 6, Catch: 11, Depth: 0})),
		values:   []types.Value{types.I32(99)},
		threaded: true,
	},
	{
		name:    "error.new makes an error that carries its value",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.ERROR_NEW)}),
		values:  []types.Value{types.NewError(types.ErrorCode(7), "5", types.BoxI32(5))},
		exits:   []string{"bridge"},
	},
	{
		name: "error.get returns the value",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.ERROR_NEW), instr.MustNew(instr.ERROR_GET),
		}),
		values:   []types.Value{types.I32(5)},
		threaded: true,
	},
	{
		name: "error.code returns the code",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.ERROR_NEW), instr.MustNew(instr.ERROR_CODE),
		}),
		values: []types.Value{types.I32(7)},
		exits:  []string{"bridge"},
	},
	{
		name: "a string walker yields the first code point",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.STRING_ITER, 0), instr.MustNew(instr.RESUME, 1, 0, 1, 1), instr.MustNew(instr.UNREACHABLE), instr.MustNew(instr.DROP),
		}, program.WithConstants(types.String("Hi")), program.WithTags(&types.Tag{Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}})),
		values: []types.Value{types.I32(72)},
		exits:  []string{"bridge"},
	},
	{
		name: "an array walker yields the first element",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.ARRAY_ITER, 0), instr.MustNew(instr.RESUME, 1, 0, 1, 1), instr.MustNew(instr.UNREACHABLE), instr.MustNew(instr.DROP),
		}, program.WithConstants(types.TypedArray[int32]{3, 5}), program.WithTags(&types.Tag{Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}})),
		values: []types.Value{types.I32(3)},
		exits:  []string{"bridge"},
	},
	{
		name: "a coroutine yields to its resumer",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW), instr.MustNew(instr.RESUME, 1, 0, 1, 1), instr.MustNew(instr.UNREACHABLE), instr.MustNew(instr.DROP),
		}, program.WithConstants(types.NewFunctionBuilder(&types.FunctionType{}).Append(
			instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.SUSPEND, 0), instr.MustNew(instr.RETURN)).MustBuild()),
			program.WithTags(&types.Tag{Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}})),
		values: []types.Value{types.I32(5)},
		exits:  []string{"bridge", "suspend"},
	},
	{
		name: "resume_throw raises in a suspended coroutine",
		program: func() *program.Program {
			fb := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}})
			from, to, catch := fb.Label(), fb.Label(), fb.Label()
			fb.Bind(from).Emit(instr.I32_CONST, 5).Emit(instr.SUSPEND, 0).Bind(to).Emit(instr.I32_CONST, 1).Emit(instr.RETURN)
			fb.Bind(catch).Emit(instr.I32_CONST, 1000).Emit(instr.I32_ADD).Emit(instr.RETURN)
			fb.Try(from, to, catch, 0)
			b := instr.NewBuilder()
			next, never, end := b.Label(), b.Label(), b.Label()
			b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Resume([]uint64{0}, next).Emit(instr.UNREACHABLE)
			b.Bind(next).Emit(instr.SWAP).Emit(instr.DROP).Emit(instr.I32_CONST, 9).Emit(instr.SWAP)
			b.ResumeThrow([]uint64{0}, never).Br(end)
			b.Bind(never).Emit(instr.DROP).Emit(instr.DROP).Emit(instr.UNREACHABLE)
			b.Bind(end)
			code, err := b.Assemble()
			if err != nil {
				panic(err)
			}
			return program.New(code, program.WithConstants(fb.MustBuild()),
				program.WithTags(&types.Tag{Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}))
		}(),
		values: []types.Value{types.I32(1000 + 9)},
		exits:  []string{"bridge", "suspend", "resume"},
	},
	{
		name: "array.get of a constant array",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0),
			instr.MustNew(instr.I32_CONST, 1),
			instr.MustNew(instr.ARRAY_GET),
		}, program.WithConstants(types.TypedArray[int32]{3, 5})),
		values: []types.Value{types.I32(5)},
	},
	{
		name: "struct.get of a constant struct",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0),
			instr.MustNew(instr.I32_CONST, 0),
			instr.MustNew(instr.STRUCT_GET),
		}, program.WithConstants(types.NewStruct(nil, types.NewStructType(types.NewStructField(types.TypeI32())), types.BoxI32(7)))),
		values: []types.Value{types.I32(7)},
	},
	{
		name: "call runs a host function",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.I32_CONST, 4),
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
		}, program.WithConstants(interp.NewHostFunction(
			&types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
			func(_ *interp.Interpreter, args, results []types.Boxed) (int, *types.Tag, error) {
				results[0] = types.BoxI32(args[0].I32() + args[1].I32())
				return 1, nil, nil
			},
		))),
		values: []types.Value{types.I32(7)},
		exits:  []string{"call"},
	},
	{
		name: "array.get past the end traps",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.ARRAY_GET),
		}, program.WithTypes(types.TypeI32Array())),
		err:   interp.ErrIndexOutOfRange,
		exits: []string{"bridge", "deopt"},
	},
	{
		name: "array.set past the end traps",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.I32_CONST, 9), instr.MustNew(instr.ARRAY_SET),
		}, program.WithTypes(types.TypeI32Array())),
		err:   interp.ErrIndexOutOfRange,
		exits: []string{"bridge", "deopt"},
	},
	{
		name: "array.fill past the end traps",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.ARRAY_FILL),
		}, program.WithTypes(types.TypeI32Array())),
		err:   interp.ErrIndexOutOfRange,
		exits: []string{"bridge"},
	},
	{
		name: "array.delete past the end traps",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.ARRAY_DELETE),
		}, program.WithTypes(types.TypeI32Array())),
		err:   interp.ErrIndexOutOfRange,
		exits: []string{"bridge"},
	},
	{
		name: "array.copy past the end traps",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.I32_CONST, 0),
			instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, 5),
			instr.MustNew(instr.ARRAY_COPY),
		}, program.WithTypes(types.TypeI32Array())),
		err:   interp.ErrIndexOutOfRange,
		exits: []string{"bridge"},
	},
	{
		name: "array.copy with a negative count traps",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.I32_CONST, 2),
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_CONST, uint64(^uint32(0))),
			instr.MustNew(instr.ARRAY_COPY),
		}, program.WithTypes(types.TypeI32Array())),
		err:   interp.ErrIndexOutOfRange,
		exits: []string{"bridge"},
	},
	{
		name: "array.set of a constant array is seen by the next read",

		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 42), instr.MustNew(instr.ARRAY_SET),
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_GET),
		}, program.WithConstants(types.TypedArray[int32]{1, 2, 3})),
		values: []types.Value{types.I32(42)},
	},
	{
		name: "array.set of an array in a local is seen by the next read",

		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 42), instr.MustNew(instr.ARRAY_SET),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_GET),
		},
			program.WithTypes(types.TypeI32Array()),
			program.WithLocals(types.TypeI32Array()),
		),
		values: []types.Value{types.I32(42)},
		exits:  []string{"bridge"},
	},
	{
		name: "array.set of an array in a global is seen by the next read",

		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.GLOBAL_SET, 0),
			instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 42), instr.MustNew(instr.ARRAY_SET),
			instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_GET),
		},
			program.WithTypes(types.TypeI32Array()),
			program.WithGlobals(types.TypeI32Array()),
		),
		values:   []types.Value{types.I32(42)},
		threaded: true,
	},
	{
		name: "a closure sees a captured array's write",

		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.CONST_GET, 0),
			instr.MustNew(instr.CLOSURE_NEW),
			instr.MustNew(instr.CALL),
		},
			program.WithTypes(types.TypeI32Array()),
			program.WithConstants(types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
				Captures(types.TypeI32Array()).
				Append(instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 42), instr.MustNew(instr.ARRAY_SET),
					instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_GET), instr.MustNew(instr.RETURN)).
				MustBuild()),
		),
		values: []types.Value{types.I32(42)},
		exits:  []string{"bridge"},
	},
	{
		name: "an i1 array element keeps its type",

		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_SET),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET),
		},
			program.WithTypes(types.TypeI1Array()),
			program.WithLocals(types.TypeI1Array()),
		),
		values: []types.Value{types.I1(true)},
		exits:  []string{"bridge"},
	},
	{
		name: "an i8 array element is read back",

		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.ARRAY_SET),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET),
		},
			program.WithTypes(types.TypeI8Array()),
			program.WithLocals(types.TypeI8Array()),
		),
		values: []types.Value{types.I8(7)},
		exits:  []string{"bridge"},
	},
	{
		name: "an i32 array element is read back",

		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, 42), instr.MustNew(instr.ARRAY_SET),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET),
		},
			program.WithTypes(types.TypeI32Array()),
			program.WithLocals(types.TypeI32Array()),
		),
		values: []types.Value{types.I32(42)},
		exits:  []string{"bridge"},
	},
	{
		name: "an i64 array element is read back",

		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I64_CONST, i64operand(42)), instr.MustNew(instr.ARRAY_SET),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET),
		},
			program.WithTypes(types.TypeI64Array()),
			program.WithLocals(types.TypeI64Array()),
		),
		values: []types.Value{types.I64(42)},
		exits:  []string{"bridge"},
	},
	{
		name: "an f32 array element is read back",

		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(1.5))), instr.MustNew(instr.ARRAY_SET),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET),
		},
			program.WithTypes(types.TypeF32Array()),
			program.WithLocals(types.TypeF32Array()),
		),
		values: []types.Value{types.F32(1.5)},
		exits:  []string{"bridge"},
	},
	{
		name: "an f64 array element is read back",

		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.F64_CONST, math.Float64bits(2.5)), instr.MustNew(instr.ARRAY_SET),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET),
		},
			program.WithTypes(types.TypeF64Array()),
			program.WithLocals(types.TypeF64Array()),
		),
		values: []types.Value{types.F64(2.5)},
		exits:  []string{"bridge"},
	},
	{
		name: "an any array under an i32 array local stores and reads an element",

		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, 42), instr.MustNew(instr.ARRAY_SET),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET),
		},
			program.WithTypes(types.NewArrayType(types.TypeAny())),
			program.WithLocals(types.TypeI32Array()),
		),
		values: []types.Value{types.I32(42)},
		exits:  []string{"bridge", "deopt"},
	},
	{
		name: "an f32 array under an i32 array local takes an i32 write",

		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_SET),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET),
		},
			program.WithConstants(types.TypedArray[float32]{1.5}),
			program.WithLocals(types.TypeI32Array()),
		),
		values: []types.Value{types.F32(0)},
		exits:  []string{"bridge", "deopt"},
	},
	{
		name: "array.set past the end of an array in a local traps",

		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.I32_CONST, 9), instr.MustNew(instr.ARRAY_SET),
		},
			program.WithTypes(types.TypeI32Array()),
			program.WithLocals(types.TypeI32Array()),
		),
		err:   interp.ErrIndexOutOfRange,
		exits: []string{"bridge", "deopt"},
	},
	{
		name: "array.set of a local that holds an i32 traps",

		program: program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, 9), instr.MustNew(instr.ARRAY_SET),
		}, program.WithLocals(types.TypeI32Array())),
		err:   interp.ErrTypeMismatch,
		exits: []string{"bridge"},
	},
	{
		name: "i32.xor of two cast operands",
		// A bitwise operation keeps the kind its operands share and is an i32 for any other pair:
		// two any locals cast to their own types, the result stored to an any local and tested.
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.LOCAL_SET, 1),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.REF_CAST, 1),
			instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.REF_CAST, 2),
			instr.MustNew(instr.I32_XOR), instr.MustNew(instr.LOCAL_SET, 2),
			instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.REF_TEST, 2),
		}, program.WithConstants(types.I8(-5), types.I32(3)), program.WithTypes(types.TypeI1(), types.TypeI8(), types.TypeI32()),
			program.WithLocals(types.TypeAny(), types.TypeAny(), types.TypeAny())),
		values: []types.Value{types.I1(true)},
	},
	{
		name: "i32.and of two cast operands",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.LOCAL_SET, 1),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.REF_CAST, 2),
			instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.REF_CAST, 1),
			instr.MustNew(instr.I32_AND), instr.MustNew(instr.LOCAL_SET, 2),
			instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.REF_TEST, 2),
		}, program.WithConstants(types.I32(3), types.I8(-5)), program.WithTypes(types.TypeI1(), types.TypeI8(), types.TypeI32()),
			program.WithLocals(types.TypeAny(), types.TypeAny(), types.TypeAny())),
		values: []types.Value{types.I1(true)},
	},
	{
		name: "i32.or of one value cast twice",
		program: program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.LOCAL_SET, 1),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.REF_CAST, 1),
			instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.REF_CAST, 1),
			instr.MustNew(instr.I32_OR), instr.MustNew(instr.LOCAL_SET, 2),
			instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.REF_TEST, 1),
		}, program.WithConstants(types.I8(-5), types.I8(-5)), program.WithTypes(types.TypeI1(), types.TypeI8(), types.TypeI32()),
			program.WithLocals(types.TypeAny(), types.TypeAny(), types.TypeAny())),
		values: []types.Value{types.I1(true)},
	},
	{
		name:    "a borrowed any argument releases the cell of a wide i64",
		program: wideArgument(),
		values:  []types.Value{types.I32(200 * 201 / 2)},
		exits:   []string{"call", "box"},
	},
	{
		name:    "a caller resumes after a callee without native code",
		program: loopProgram(8, 64, 64, false, guardFunction(1000, false), loopFunction(0, false), types.String("s")),
		values:  []types.Value{types.String("s"), types.I32(guardedSums(0))},
		exits:   []string{"call"},
	},
	{
		name:    "a callee without native code takes an argument it owns",
		program: loopProgram(8, 64, 64, false, guardFunction(1000, false), loopFunction(0, true), types.String("s")),
		values:  []types.Value{types.String("s"), types.I32(guardedSums(0))},
		exits:   []string{"call"},
	},
	{
		name:    "a callee without native code calls native code that calls it again",
		program: loopProgram(8, 64, 64, false, guardFunction(1000, false), loopFunction(4, false), types.String("s"), relayFunction(0, false), relayFunction(3, true)),
		values:  []types.Value{types.String("s"), types.I32(guardedSums(2))},
		exits:   []string{"call"},
	},
	{
		name:    "a call site that takes turns between two callees lends its argument to each",
		program: mixedProgram(64, false),
		values:  []types.Value{types.String("s"), types.I32(64*63/2 + 32*1 + 32*3)},
	},
	{
		name:    "a borrowed argument outlives a served call",
		program: borrowedServed(),
		values:  []types.Value{types.String("chain")},
		exits:   []string{"call"},
	},
	{
		name:    "a callee that ignores a dying argument releases it",
		program: dyingArgument(),
		values:  []types.Value{types.String("native-release")},
		exits:   []string{"bridge"},
	},
	{
		name:    "an argument lent through two native frames survives the deopt that refutes its callee",
		program: lentProgram(hot),
		values:  []types.Value{types.I32(hot * (hot - 1))},
	},
	{
		name:    "a self tail call runs as a loop and releases what it overwrites",
		program: tailRefProgram(1000),
		values:  []types.Value{types.I32(1000 * 1001 / 2)},
	},
	{
		name:    "mutual tail calls run as one unit",
		program: pingPongProgram(1000, -1, false),
		values:  []types.Value{types.I32(500500)},
	},
	{
		name:    "mutual tail calls entered through an owned reference run as one unit",
		program: pingPongProgram(1000, -1, true),
		values:  []types.Value{types.I32(500500)},
	},
	{
		name:    "a trap inside the second member of mutual tail calls releases what they carry",
		program: pingPongProgram(1000, 499, false),
		err:     interp.ErrDivideByZero,
		exits:   []string{"deopt"},
	},
	{
		name:    "a trap inside the second member of an owned mutual tail call releases what they carry",
		program: pingPongProgram(1000, 499, true),
		err:     interp.ErrDivideByZero,
		exits:   []string{"deopt"},
	},
	{
		name:    "a br_table edge over dead code is taken",
		program: tableEdgeOverDeadCode(),
		values:  []types.Value{types.I32(2)},
	},
	{
		name:    "a module ends with the values past a trap arm",
		program: valuesPastTrapSpan(),
		values:  []types.Value{types.I32(16), types.I32(7)},
	},
	{
		name:    "a trap arm that owns a value leaves its loop native",
		program: ownedTrapArm(),
		values:  []types.Value{types.I32(64 * 63 / 2)},
	},
	{
		name:    "a trap arm that owns a value leaves its callee native",
		program: ownedTrapArmInCallee(),
		values:  []types.Value{types.I32(64 * 65 / 2)},
	},
	{
		name:    "a division by zero after warm calls traps in the callee",
		program: trapPastWarmCalls(),
		err:     interp.ErrDivideByZero,
		exits:   []string{"deopt"},
	},
	{
		name:    "string.concat in a callee bridges",
		program: concatLoop(),
		values:  []types.Value{types.String("bridge-concat")},
		exits:   []string{"bridge"},
	},
	{
		name:    "struct.new in a loop bridges",
		program: structLoop(),
		values:  []types.Value{types.String("held")},
		exits:   []string{"bridge"},
	},
	{
		name:    "array.new_default in a loop is served",
		program: defaultArrayLoop(),
		values:  []types.Value{types.I32(4 * hot)},
		exits:   []string{"bridge"},
	},
	{
		name:    "a divide by zero whose quotient is dropped traps",
		program: droppedQuotient(),
		err:     interp.ErrDivideByZero,
		exits:   []string{"deopt"},
	},
	{
		name:    "a tail call out of the translation leaves it native",
		program: tailCallOut(),
		values:  []types.Value{types.I32(6)},
		exits:   []string{"deopt"},
	},
	{
		name:    "NaN is unordered in float comparisons",
		program: nanComparisons(),
		values:  []types.Value{types.I32(1)},
	},
	{
		name:    "a handler catches a native division by zero",
		program: caughtDivision(),
		values:  []types.Value{types.I32(int32(interp.TrapCodeDivideByZero))},
		exits:   []string{"deopt"},
	},
	{
		name:    "select keeps one of two refs",
		program: selectRefsLoop(),
		values:  []types.Value{types.I32(300)},
	},
	{
		name:    "string.concat of an array deopts and traps",
		program: concatArrayAfterWarm(),
		err:     interp.ErrTypeMismatch,
		exits:   []string{"bridge"},
	},
	{
		name:    "a callee entered through a local bridges",
		program: dynamicConcatLoop(),
		values:  []types.Value{types.String("dyn-call")},
		exits:   []string{"call"},
	},
	{
		name:    "a bridge two activations deep resumes both",
		program: twoActivationsDeep(),
		values:  []types.Value{types.String("deep-concat")},
		exits:   []string{"bridge"},
	},
	{
		name:    "a callee cast out of an any parameter is called natively",
		program: castCallee(false),
		values:  []types.Value{types.I32(1000)},
	},
	{
		name:    "a closure cast out of an any parameter is called",
		program: castCallee(true),
		values:  []types.Value{types.I32(1000)},
		exits:   []string{"bridge"},
	},
	{
		name:    "a callee's caught traps leave its caller entering",
		program: caughtCalleeTraps(),
		values:  []types.Value{types.I32(32)},
		exits:   []string{"deopt"},
	},
	{
		name:    "a protected loop stays native past the traps it catches",
		program: protectedLoop(),
		values:  []types.Value{types.I32(protectedSum())},
		exits:   []string{"deopt"},
	},
	{
		name:    "a native callee's throw is caught by its native caller",
		program: caughtThrow(),
		values:  []types.Value{types.I32(thrownSum())},
		exits:   []string{"bridge"},
	},
	{
		name:    "a guard refuted inside a tail-call member traps",
		program: memberGuardProgram(1000, 499),
		err:     interp.ErrTypeMismatch,
		exits:   []string{"bridge"},
	},
	{
		name:    "a call site takes a callee of another signature",
		program: mixedProgram(64, true),
		values:  []types.Value{types.String("s"), types.I32(64*63/2 + 32*1 + 32*3 + 64 + 100)},
	},
	{
		name:    "an uncaught trap in a resumed callee ends the run",
		program: loopProgram(8, 50, 100, false, guardFunction(60, false), loopFunction(0, false), types.String("s")),
		err:     interp.ErrDivideByZero,
		exits:   []string{"call"},
	},
	{
		name:    "a served callee that traps reaches the handler",
		program: loopProgram(8, 50, 100, true, guardFunction(60, false), loopFunction(0, false), types.String("s")),
		values:  []types.Value{types.String("s"), types.I32(-1)},
		exits:   []string{"call"},
	},
	{
		name:    "a served callee that traps releases an argument it owns",
		program: loopProgram(8, 50, 100, true, guardFunction(60, false), loopFunction(0, true), types.String("s")),
		values:  []types.Value{types.String("s"), types.I32(-1)},
		exits:   []string{"call"},
	},
	{
		name:    "a served callee that throws reaches the handler",
		program: loopProgram(8, 50, 100, true, guardFunction(60, true), loopFunction(0, false), types.String("s")),
		values:  []types.Value{types.String("s"), types.I32(-1)},
		exits:   []string{"call"},
	},
	{
		name:    "a hot recursive function returns through native frames",
		program: fibCallsProgram(20),
		values:  []types.Value{types.I32(20 * 610)},
	},
	{
		name:    "a callee calls itself through a parameter",
		program: indirectFibCallsProgram(20, 50),
		values:  []types.Value{types.I32(50 * 6765)},
	},
	{
		name:    "a caught native trap records the frames it passed",
		program: caughtTrapFrames(),
		values:  []types.Value{types.NewError(interp.TrapCodeDivideByZero, "divide by zero", types.BoxedNull)},
		exits:   []string{"deopt"},
	},
	{
		name:    "a callee's caught trap records the native callers above it",
		program: relayedTrapFrames(),
		values:  []types.Value{types.NewError(interp.TrapCodeDivideByZero, "divide by zero", types.BoxedNull)},
		exits:   []string{"call"},
	},
	{
		name:    "a throw past a module loop is not caught",
		program: throwPastLoop(),
		err:     interp.ErrUncaughtException,
		exits:   []string{"bridge"},
	},
	{
		name:     "a directly called function faults on an upval it lacks",
		program:  missingUpval(),
		err:      interp.ErrSegmentationFault,
		threaded: true,
	},
	{
		name:    "an out of bounds array read in a callee is caught",
		program: caughtOutOfBounds(),
		values:  []types.Value{types.I32(-10)},
		exits:   []string{"call"},
	},
	{
		name:    "a trap outside the handled range of a module loop is reported",
		program: protectedModuleLoop(),
		err:     interp.ErrDivideByZero,
		exits:   []string{"deopt"},
	},
	{
		name:    "a trap inside a callee's loop is caught by its caller",
		program: caughtLoopTrap(),
		values:  []types.Value{types.I32(-9)},
		exits:   []string{"deopt"},
	},
	{
		name:    "a deleted key that no string map accepts traps",
		program: badStringKey(instr.MustNew(instr.I32_CONST, 1)),
		err:     interp.ErrTypeMismatch,
		exits:   []string{"bridge"},
	},
	{
		name:    "a deleted array key that no string map accepts traps",
		program: badStringKey(instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_NEW, 1)),
		err:     interp.ErrTypeMismatch,
		exits:   []string{"bridge"},
	},
	{
		name:    "a callee that deopts under a loop keeps the promoted locals",
		program: deopt(hot, hot-10),
		values:  []types.Value{types.I32(4*hot + hot*(hot-1)/2 + 6)},
		exits:   []string{"bridge"},
	},
	{
		name:    "a call site that meets two callee types runs as threaded code does",
		program: mixedCalleeTypes(),
		values:  []types.Value{types.I32(16)},
		exits:   []string{"deopt"},
	},
	{
		name:    "a back edge past a fallback reaches the header with another stack",
		program: revisitedHeader(),
		values:  []types.Value{types.I32(1)},
		exits:   []string{"call"},
	},
	{
		name:    "i64.div_s of a wide value by zero traps",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 1<<60), instr.MustNew(instr.I64_CONST, 0), instr.MustNew(instr.I64_DIV_S)}),
		err:     interp.ErrDivideByZero,
		exits:   []string{"deopt"},
	},
	{
		name:    "i64.rem_u of a wide value by zero traps",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 1<<60), instr.MustNew(instr.I64_CONST, 0), instr.MustNew(instr.I64_REM_U)}),
		err:     interp.ErrDivideByZero,
		exits:   []string{"deopt"},
	},
	{
		name:    "struct.new that traps on a field after a reference leaves its operands",
		program: trappedStruct(types.TypeAny(), instr.MustNew(instr.CONST_GET, 0)),
		err:     interp.ErrTypeMismatch,
		exits:   []string{"bridge"},
	},
	{
		name:    "struct.new that traps on a field after a wide i64 leaves its operands",
		program: trappedStruct(types.TypeI64(), instr.MustNew(instr.I64_CONST, math.MaxInt64)),
		err:     interp.ErrTypeMismatch,
		exits:   []string{"bridge"},
	},
	{
		name:    "a call releases the frame slots it takes",
		program: wideCalls(),
	},
	{
		name:    "string.concat releases every intermediate",
		program: concatIntermediates(),
		values:  []types.Value{types.I32(4 * heapRunway)},
		exits:   []string{"bridge"},
	},
	{
		name:    "a suspend that nothing resumes traps at the module frame",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.SUSPEND, 0)}, program.WithTags(&types.Tag{Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}})),
		err:     interp.ErrUnhandledTag,
		exits:   []string{"deopt"},
	},
	{
		name:    "select keeps the chosen wide value and releases the other",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 1<<60|1), instr.MustNew(instr.I64_CONST, 1<<60|2), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.SELECT)}),
		values:  []types.Value{types.I64(1<<60 | 1)},
		exits:   []string{"box"},
	},
	{
		name:    "global.tee keeps the value it stores",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 1<<60|1), instr.MustNew(instr.GLOBAL_TEE, 0), instr.MustNew(instr.DROP)}, program.WithGlobals(types.TypeAny())),
		exits:   []string{"box"},
	},
	{
		name:    "ref.eq releases both arrays it compares",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0), instr.MustNew(instr.REF_EQ)}, program.WithTypes(types.TypeI32Array())),
		values:  []types.Value{types.I1(false)},
		exits:   []string{"bridge"},
	},
	{
		name:    "ref.ne releases both arrays it compares",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0), instr.MustNew(instr.REF_NE)}, program.WithTypes(types.TypeI32Array())),
		values:  []types.Value{types.I1(true)},
		exits:   []string{"bridge"},
	},
	{
		name:    "ref.test releases the value it tests",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 1<<60|1), instr.MustNew(instr.REF_TEST, 0)}, program.WithTypes(types.TypeI32())),
		values:  []types.Value{types.I1(false)},
	},
	{
		name:    "ref.is_null releases the value it tests",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0), instr.MustNew(instr.REF_IS_NULL)}, program.WithTypes(types.TypeI32Array())),
		values:  []types.Value{types.I1(false)},
		exits:   []string{"bridge"},
	},
	{
		name:    "array.fill releases every element it overwrites",
		program: refilledArray(),
		exits:   []string{"bridge"},
	},
	{
		name:    "upval.get retains the capture it reads",
		program: captured(types.TypeAny(), 1<<60|5, types.TypeAny(), instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.DROP), instr.MustNew(instr.UPVAL_GET, 0)),
		values:  []types.Value{types.I64(1<<60 | 5)},
		exits:   []string{"bridge"},
	},
	{
		name:    "upval.set releases the capture it overwrites",
		program: captured(types.TypeAny(), 1<<60|5, types.TypeI32(), instr.MustNew(instr.I64_CONST, 1<<60|1), instr.MustNew(instr.UPVAL_SET, 0), instr.MustNew(instr.I32_CONST, 1)),
		values:  []types.Value{types.I32(1)},
		exits:   []string{"bridge", "box"},
	},
	{
		name:    "upval.set releases the wide i64 capture it overwrites",
		program: captured(types.TypeI64(), 1<<50, types.TypeI64(), instr.MustNew(instr.I64_CONST, 1<<51), instr.MustNew(instr.UPVAL_SET, 0), instr.MustNew(instr.UPVAL_GET, 0)),
		values:  []types.Value{types.I64(1 << 51)},
		exits:   []string{"bridge", "box"},
	},
	{
		name:    "a loop calls a leaf callee by name",
		program: leafSumBy(false, 3),
		values:  []types.Value{types.I32(leafSum(3))},
	},
	{
		name:    "a loop calls a leaf callee it reads from a global",
		program: leafSumBy(true, -7),
		values:  []types.Value{types.I32(leafSum(-7))},
	},
	{
		name:    "a leaf callee called by name traps on a zero divisor",
		program: leafSumBy(false, 0),
		err:     interp.ErrDivideByZero,
		exits:   []string{"deopt"},
	},
	{
		name:    "a leaf callee read from a global traps on a zero divisor",
		program: leafSumBy(true, 0),
		err:     interp.ErrDivideByZero,
		exits:   []string{"deopt"},
	},
	{
		name:    "a caller sums a typed array across a callee call",
		program: summedArray(),
		values:  []types.Value{types.I32(100)},
	},
	{
		name:    "a caller reads what its callee stores and appends to an array",
		program: mutatedByCallee(),
		values:  []types.Value{types.I32(calleeStores())},
		exits:   []string{"bridge"},
	},
	{
		name:    "a loop reads what it stores after appending past the capacity",
		program: reallocatedInLoop(),
		values:  []types.Value{types.I32(3 * hot * (hot + 1) / 2)},
		exits:   []string{"bridge"},
	},
	{
		name:    "null stores over and under a string keep arrays and structs",
		program: nullStores(),
		values:  []types.Value{types.I32(hot)},
	},
	{
		name:    "a ref array element is read and replaced by a new string",
		program: clearedRefArray(),
		values:  []types.Value{types.String("held-open")},
		exits:   []string{"bridge"},
	},
	{
		name:    "a struct list is walked through its links",
		program: clearedStructTree(),
		values:  []types.Value{types.I32(60)},
	},
	{
		name:    "a scalar stored over a ref releases it",
		program: store(hot),
	},
	{
		name:    "a trapping array.new_default is not compiled away",
		program: trappedNewDefault(),
		err:     interp.ErrIndexOutOfRange,
		exits:   []string{"bridge"},
	},
	{
		name:    "string operations bridge from native code",
		program: texts(hot),
		values:  []types.Value{types.String(strings.Repeat("ab", hot))},
		exits:   []string{"bridge"},
	},
	{
		name:    "operators without a lowering bridge inside a loop",
		program: unloweredOperators(),
		values:  []types.Value{types.I32(300*299 + 15*300)},
		exits:   []string{"bridge"},
	},
	{
		name:    "a closure keeps its counter across calls",
		program: counterProgram(),
		values:  []types.Value{types.I32(65), types.String("held")},
		exits:   []string{"bridge"},
	},
	{
		name:    "a closure frame keeps its upvalues past a declined bridge",
		program: declinedClosureBridge(),
		values:  []types.Value{types.I32(1 + 2*64*100)},
		exits:   []string{"bridge"},
	},
	{
		name:    "closure.new bridges on every iteration",
		program: closureEachIteration(),
		values:  []types.Value{types.String("held")},
		exits:   []string{"bridge"},
	},
	{
		name:    "an any parameter holding a wide i64 returns the same cell",
		program: returnedCell(),
		values:  []types.Value{types.I1(true)},
		exits:   []string{"box"},
	},
	{
		name:    "a callee returns a wide i64",
		program: wideReturn(),
		values:  []types.Value{types.I64(1 << 50)},
		exits:   []string{"box"},
	},
	{
		name:    "native recursion returns a wide i64",
		program: wideRecursion(),
		values:  []types.Value{types.I64(wideLeaves)},
		exits:   []string{"box"},
	},
	{
		name:    "a wide i64 passes into a function as an argument",
		program: wideArgumentPassed(),
		values:  []types.Value{types.I64(1<<50 + 1)},
		exits:   []string{"box"},
	},
	{
		name:    "a caller passes wide i64 arguments to two callees",
		program: wideRegisterArgument(),
		values:  []types.Value{types.I64(1<<50 + 2)},
		exits:   []string{"box"},
	},
	{
		name:    "a loop unit returns a wide i64",
		program: wideFromLoop(),
		values:  []types.Value{types.I64(1<<50 + hot*(hot-1)/2)},
		exits:   []string{"box"},
	},
	{
		name:    "a narrow i64 accumulator grows wide in a loop",
		program: narrowAccumulator(),
		values:  []types.Value{types.I64(0)},
	},
	{
		name:    "a wide i64 accumulator mixes a hash in a loop",
		program: fnvAccumulator(),
		values:  []types.Value{types.I64(mixed())},
		exits:   []string{"box"},
	},
	{
		name:    "a loop boxes a wide i64 into a global each iteration",
		program: wideStoreEachIteration(),
		values:  []types.Value{types.I64(1<<50 + hot - 1)},
		exits:   []string{"box"},
	},
	{
		name:    "a callee stays alive across a boxed wide i64 argument",
		program: calleeAcrossBoxing(),
		values:  []types.Value{types.I32(2)},
		exits:   []string{"box"},
	},
	{
		name:    "module code ends with a wide i64 still in a local",
		program: wideModuleLocal(),
		values:  []types.Value{types.I64(1 << 60)},
		exits:   []string{"box"},
	},
	{
		name:    "a function reads zero from each local it never wrote",
		program: zeroedLocals(),
		values:  zeroValues,
	},
	{
		name:    "a module reads zero from each local and global it never wrote",
		program: zeroedModule(),
		values:  slices.Concat(zeroValues, zeroValues),
	},
	{
		name:    "struct.new_default leaves reference fields null",
		program: defaultNullFields(),
		values:  []types.Value{types.I32(hot)},
		exits:   []string{"bridge"},
	},
	{
		name:    "a null test of any value is exact",
		program: nullTests(),
		values:  []types.Value{types.I32(1500)},
	},
	{
		name:     "a struct literal in a map literal is read",
		program:  structConstants(),
		values:   []types.Value{types.I32(20)},
		threaded: true,
	},
	{
		name:     "nested array literals are read",
		program:  nestedConstants(),
		values:   []types.Value{types.I32(3)},
		threaded: true,
	},
	{
		name:    "a repeated literal key keeps its first place and last value",
		program: repeatedKeys(),
		values:  []types.Value{types.I32(3), types.I32(2), types.String("a")},
		exits:   []string{"deopt", "call"},
	},
	{
		name:     "a repeated literal key with equal values is one entry",
		program:  equalValues(),
		values:   []types.Value{types.String("same")},
		threaded: true,
	},
	{
		name:    "a function held in an array literal is called",
		program: calledFromArray(),
		values:  []types.Value{types.I32(7)},
	},
	{
		name:    "a negative array.new_default length traps",
		program: chains(hot, hot/2, 1, -1),
		err:     interp.ErrIndexOutOfRange,
		exits:   []string{"bridge"},
	},
	{
		name:    "unseeded globals read zero of their type",
		program: program.New([]instr.Instruction{instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.GLOBAL_GET, 1), instr.MustNew(instr.GLOBAL_GET, 2)}, program.WithGlobals(types.TypeI32(), types.TypeF64(), types.TypeAny())),
		values:  []types.Value{types.Ref(0), types.F64(0), types.I32(2)},
	},
	{
		name:    "a declared global is read in a fused window",
		program: program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.GLOBAL_SET, 0), instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_ADD)}, program.WithGlobals(types.TypeI32())),
		values:  []types.Value{types.I32(7)},
	},
	{
		name:    "an any parameter takes a scalar argument natively",
		program: scalarThroughAny(),
		values:  []types.Value{types.I32(300)},
	},
	{
		name:    "an any result gives a scalar back",
		program: scalarFromAny(5),
		values:  []types.Value{types.I32(300)},
	},
	{
		name:    "an any result gives a wide scalar back",
		program: scalarFromAny(1 << 60),
		values:  []types.Value{types.I32(300)},
		exits:   []string{"box"},
	},
	{
		name:    "any results of dynamic calls stay in locals",
		program: dynamicAnyFib(),
		values:  []types.Value{types.I64(610)},
	},
	{
		name:    "maps i1 keys",
		program: mapOps(types.TypeI1(), 0, 2, 4096),
		values:  []types.Value{types.I32(churned(residues(2), nil))},
	},
	{
		name:    "maps negative i8 keys",
		program: mapOps(types.TypeI8(), 30, 61, 4096),
		values:  []types.Value{types.I32(churned(residues(61), nil))},
	},
	{
		name:    "maps i32 keys",
		program: mapOps(types.TypeI32(), 0, 61, 4096),
		values:  []types.Value{types.I32(churned(residues(61), nil))},
	},
	{
		name:    "rehashes a map that churns past its capacity",
		program: mapOps(types.TypeI32(), 0, 61, 128),
		values:  []types.Value{types.I32(churned(residues(61), nil))},
		exits:   []string{"bridge"},
	},
	{
		name:    "maps i64 keys",
		program: mapOps(types.TypeI64(), 0, 61, 4096),
		values:  []types.Value{types.I32(churned(residues(61), nil))},
	},
	{
		name:    "maps f32 keys with both zeros one key",
		program: mapOps(types.TypeF32(), 15, 31, 4096),
		values:  []types.Value{types.I32(churned(signed(31, 15), nil))},
	},
	{
		name:    "maps f64 keys with both zeros one key",
		program: mapOps(types.TypeF64(), 15, 31, 4096),
		values:  []types.Value{types.I32(churned(signed(31, 15), nil))},
	},
	{
		name:    "bridges a NaN f32 map key",
		program: nanKeys(types.TypeF32(), func(b *instr.Builder) { b.Emit(instr.F32_CONST, uint64(math.Float32bits(float32(math.NaN())))) }),
		values:  []types.Value{types.I32(mapPasses)},
		exits:   []string{"bridge"},
	},
	{
		name:    "bridges a NaN f64 map key",
		program: nanKeys(types.TypeF64(), func(b *instr.Builder) { b.Emit(instr.F64_CONST, math.Float64bits(math.NaN())) }),
		values:  []types.Value{types.I32(mapPasses)},
		exits:   []string{"bridge"},
	},
	{
		name:    "finds a string key through another ref of equal content",
		program: stringKeys(4096),
		values:  []types.Value{types.I32(churned(residues(31), nil))},
	},
	{
		name:    "rehashes string keys and releases the refs it drops",
		program: stringKeys(128),
		values:  []types.Value{types.I32(churned(residues(31), nil))},
		exits:   []string{"bridge"},
	},
	{
		name:    "matches literal string keys with keys built at run time",
		program: builtKeys(types.TypeString(), 4096),
		values:  []types.Value{types.I32(builtSum())},
		exits:   []string{"bridge"},
	},
	{
		name:    "matches literal and built strings as any keys",
		program: builtKeys(types.TypeAny(), 4096),
		values:  []types.Value{types.I32(builtSum())},
		exits:   []string{"bridge"},
	},
	{
		name:    "maps any keys of every kind",
		program: anyKeys(4096),
		values:  []types.Value{types.I32(churned(anyKeyed, alsoByInt))},
	},
	{
		name:    "rehashes any keys and releases the refs it drops",
		program: anyKeys(128),
		values:  []types.Value{types.I32(churned(anyKeyed, alsoByInt))},
		exits:   []string{"bridge"},
	},
	{
		name:    "reads a scalar any element under a wide i64 key",
		program: wideKeyedAny(),
		values:  []types.Value{types.I32(300*1000 + 1)},
	},
	{
		name:    "lists i32 map keys in insertion order",
		program: keyOrder(types.TypeI32()),
		values:  []types.Value{types.TypedArray[int32]{1, 2, 3}},
		exits:   []string{"bridge", "call"},
	},
	{
		name:    "lists i8 map keys in insertion order",
		program: keyOrder(types.TypeI8()),
		values:  []types.Value{types.TypedArray[int8]{1, 2, 3}},
		exits:   []string{"bridge", "call"},
	},
	{
		name:    "keeps f32 map elements",
		program: mapElements(types.TypeF32(), 4096, func(b *instr.Builder) { b.Emit(instr.I32_TO_F32_S) }, func(b *instr.Builder) { b.Emit(instr.F32_TO_I32_S) }),
		values:  []types.Value{types.I32(churned(residues(61), nil))},
	},
	{
		name:    "keeps f64 map elements",
		program: mapElements(types.TypeF64(), 4096, func(b *instr.Builder) { b.Emit(instr.I32_TO_F64_S) }, func(b *instr.Builder) { b.Emit(instr.F64_TO_I32_S) }),
		values:  []types.Value{types.I32(churned(residues(61), nil))},
	},
	{
		name:    "keeps wide i64 map elements",
		program: mapElements(types.TypeI64(), 4096, func(b *instr.Builder) { b.Emit(instr.I32_TO_I64_S).Emit(instr.I64_CONST, 1<<50+5).Emit(instr.I64_MUL) }, func(b *instr.Builder) { b.Emit(instr.I64_CONST, 1<<50+5).Emit(instr.I64_DIV_S).Emit(instr.I64_TO_I32) }),
		values:  []types.Value{types.I32(churned(residues(61), nil))},
		exits:   []string{"bridge"},
	},
	{
		name:    "counts the refs of string map elements",
		program: mapRefs(types.TypeString(), 4096),
		values:  []types.Value{types.I32(refsFound())},
	},
	{
		name:    "counts the refs of any map elements",
		program: mapRefs(types.TypeAny(), 4096),
		values:  []types.Value{types.I32(refsFound())},
	},
	{
		name:    "counts the refs a rehash moves",
		program: mapRefs(types.TypeString(), 128),
		values:  []types.Value{types.I32(refsFound())},
		exits:   []string{"bridge"},
	},
	{
		name:    "deopts a map with another element kind than declared",
		program: otherMap(types.TypeI32(), types.NewMap(nil, types.NewMapType(types.TypeI32(), types.TypeF64()), 0)),
		values:  []types.Value{types.I32(churned(residues(61), nil))},
		exits:   []string{"deopt"},
	},
	{
		name:    "deopts a map with another key kind than declared",
		program: otherMap(types.TypeI32(), types.NewMap(nil, types.NewMapType(types.TypeI8(), types.TypeI32()), 0)),
		values:  []types.Value{types.I32(churned(residues(61), nil))},
		exits:   []string{"deopt"},
	},
	{
		name:    "deopts a map with a wider key kind than declared",
		program: otherMap(types.TypeI8(), types.NewMap(nil, types.NewMapType(types.TypeI32(), types.TypeI32()), 0)),
		values:  []types.Value{types.I32(churned(residues(61), nil))},
		exits:   []string{"deopt"},
	},
	{
		name:    "deopts a set through a local that declares another element kind",
		program: splitMap(),
		values:  []types.Value{types.I32(7)},
		exits:   []string{"deopt"},
	},
	{
		name:    "walks a map that native code sets and deletes in",
		program: walkedMap(),
		values:  []types.Value{types.I32(3*59*60/2 + 60)},
		exits:   []string{"bridge"},
	},
	{
		name:    "tests an i32 xor held by i8 locals against i8",
		program: i8Bitwise(instr.I32_XOR),
		values:  []types.Value{types.I1(false)},
	},
	{
		name:    "tests an i32 and held by i8 locals against i8",
		program: i8Bitwise(instr.I32_AND),
		values:  []types.Value{types.I1(false)},
	},
	{
		name:    "tests an i32 or held by i8 locals against i8",
		program: i8Bitwise(instr.I32_OR),
		values:  []types.Value{types.I1(false)},
	},
	{
		name:    "counts two type tests of an any local",
		program: doubleRefTest(),
		values:  []types.Value{types.I32(2 * castLoops)},
	},
	{
		name:    "takes a type test miss edge back to the loop head",
		program: refTestBackEdge(),
		values:  []types.Value{types.I32(castLoops)},
	},
	{
		name:    "releases a wide i64 ref.cast unboxes on the stack",
		program: castProgram(func(b *instr.Builder) { b.Emit(instr.I32_CONST, 0) }, nil, func(b *instr.Builder) { b.Emit(instr.I64_CONST, 1<<60|5).Emit(instr.REF_CAST, 3); fold(b, 3, 3) }),
		values:  []types.Value{types.I32(castLoops * digestWide(1<<60|5))},
	},
	{
		name:    "branches on a cast of an owned wide i64 it holds",
		program: ownedCast(i64Const(1<<60|5), nil),
		values:  []types.Value{types.I32(castLoops * digestWide(1<<60|5))},
	},
	{
		name:    "branches on a cast of an owned string it misses",
		program: ownedCast(nil, types.String("hello")),
		values:  []types.Value{types.I32(99 * castLoops)},
	},
	{
		name:    "adds any operands behind ref.test with inline operands",
		program: castCall(i64Const(5), i64Const(7)),
		values:  []types.Value{types.I64(5 + 7)},
	},
	{
		name:    "adds any operands behind ref.test with a sum outside the inline range",
		program: castCall(i64Const(1<<60|5), i64Const(1<<59|7)),
		values:  []types.Value{types.I64(1<<60 + 5 + 1<<59 + 7)},
		exits:   []string{"box"},
	},
	{
		name:    "adds any operands behind ref.test with a sum that overflows",
		program: castCall(i64Const(math.MaxInt64), i64Const(math.MaxInt64)),
		values:  []types.Value{types.I64(math.MaxInt64)},
		exits:   []string{"box"},
	},
	{
		name:    "adds any operands behind ref.test with a string operand",
		program: castCall(i64Const(5), func(b *instr.Builder) { b.Emit(instr.CONST_GET, 2) }),
		values:  []types.Value{types.I64(5)},
	},
	{
		name:    "adds any operands behind ref.test with a null operand",
		program: castCall(func(b *instr.Builder) { b.Emit(instr.REF_NULL) }, i64Const(7)),
		values:  []types.Value{types.Null},
	},
	{
		name:    "sums any locals cast to i64 with inline operands",
		program: castCheckedSum(i64Const(5), i64Const(7)),
		values:  []types.Value{types.I32(castLoops * digestWide(5+7))},
	},
	{
		name:    "sums any locals cast to i64 with wide operands",
		program: castCheckedSum(i64Const(1<<60|5), i64Const(1<<59|7)),
		values:  []types.Value{types.I32(castLoops * digestWide(1<<60+5+1<<59+7))},
	},
	{
		name:    "sums any locals cast to i64 with one wide operand",
		program: castCheckedSum(i64Const(5), i64Const(1<<60|7)),
		values:  []types.Value{types.I32(castLoops * digestWide(5+1<<60+7))},
	},
	{
		name:    "sums any locals cast to i64 with a sum that overflows",
		program: castCheckedSum(i64Const(math.MaxInt64), i64Const(math.MaxInt64)),
		values:  []types.Value{types.I32(1)},
	},
	{
		name:    "sums any locals cast to i64 with an f64 operand",
		program: castCheckedSum(i64Const(5), func(b *instr.Builder) { b.Emit(instr.F64_CONST, math.Float64bits(2.5)) }),
		values:  []types.Value{types.I32(2)},
	},
	{
		name:    "returns a checked sum as any with inline operands",
		program: castCheckedCall(i64Const(5), i64Const(7)),
		values:  []types.Value{types.I64(5 + 7)},
	},
	{
		name:    "returns a checked sum as any with a sum outside the inline range",
		program: castCheckedCall(i64Const(1<<60|5), i64Const(1<<59|7)),
		values:  []types.Value{types.I64(1<<60 + 5 + 1<<59 + 7)},
		exits:   []string{"box"},
	},
	{
		name:    "returns a checked sum as any with a sum at the inline minimum",
		program: castCheckedCall(i64Const(-castInlineLimit), i64Const(0)),
		values:  []types.Value{types.I64(-castInlineLimit)},
	},
	{
		name:    "returns a checked sum as any with a sum above the inline maximum",
		program: castCheckedCall(i64Const(castInlineLimit-1), i64Const(1)),
		values:  []types.Value{types.I64(castInlineLimit)},
		exits:   []string{"box"},
	},
	{
		name:    "returns a checked sum as any with a sum that overflows",
		program: castCheckedCall(i64Const(math.MaxInt64), i64Const(math.MaxInt64)),
		values:  []types.Value{types.I64(math.MaxInt64)},
		exits:   []string{"box"},
	},
	{
		name:    "returns a checked sum as any with an f64 operand",
		program: castCheckedCall(i64Const(5), func(b *instr.Builder) { b.Emit(instr.F64_CONST, math.Float64bits(2.5)) }),
		values:  []types.Value{types.I64(5)},
	},
	{
		name:    "ref.cast fails on an f64 a local turns into",
		program: castTurnsMiss(),
		err:     interp.ErrTypeMismatch,
		exits:   []string{"deopt"},
	},
	{
		name:    "ref.cast fails on an i32 a local turns into",
		program: castTurnsDrop(),
		err:     interp.ErrTypeMismatch,
		exits:   []string{"deopt"},
	},
	{
		name:    "relates a constant second across each immediate edge",
		program: immediateEdges(false),
		values:  []types.Value{types.I32(immediateFold(false))},
	},
	{
		name:    "relates a constant first across each immediate edge",
		program: immediateEdges(true),
		values:  []types.Value{types.I32(immediateFold(true))},
	},
	{
		name:    "traps on a return from the module",
		program: returnAfterLoop(),
		err:     interp.ErrFrameUnderflow,
		exits:   []string{"deopt"},
	},
	{
		name:    "reads back the i64 keys of an any map",
		program: wideAnyKeys(),
		values:  []types.Value{types.I64(1 << 50), types.I64(5)},
		exits:   []string{"bridge", "call"},
	},
}, boxedAddRows(), castRows(), castMissRows(), checkedRows(), comparedRows(), primitiveRows(), loaderRows(), borrowedRows(), producerRows(), rehashRows(), switchedRows(), continuationRows(), keyOrderRows(), castSequenceRows(), nanRows(), sharedKindRows(), slicedRanges(), sharedConstants(), containerOps(), keptArguments(), loopTraps(), stringRelations())

func (v *traceOnly) Kind() types.Kind { return types.KindRef }

func (v *traceOnly) Type() types.Type { return types.TypeAny() }

func (v *traceOnly) String() string { return "traceOnly" }

func (v *traceOnly) Refs(dst []types.Ref) []types.Ref { return dst }

func (s *askScheduler) Run(ctx context.Context, i *interp.Interpreter, root types.Boxed) ([]types.Boxed, error) {
	cont, args := root, []types.Boxed(nil)
	values := make([]types.Boxed, 8)
	for step := 0; ; step++ {
		var n int
		var tag *types.Tag
		var err error
		if s.code != 0 && step == s.at {
			addr, aerr := i.Alloc(types.NewError(s.code, "thrown", types.BoxedNull))
			if aerr != nil {
				return nil, aerr
			}
			n, tag, err = i.Throw(ctx, cont, types.BoxRef(addr), values)
		} else {
			n, tag, err = i.Resume(ctx, cont, args, values)
		}
		if err != nil || tag == nil {
			return values[:n], err
		}
		if s.fail != nil {
			return nil, s.fail
		}
		cont = values[len(tag.Type.Params)]
		args = []types.Boxed{types.BoxI32(s.reply)}
	}
}

func (s *sliceScheduler) Run(ctx context.Context, i *interp.Interpreter, root types.Boxed) ([]types.Boxed, error) {
	cont, args := root, []types.Boxed(nil)
	values := make([]types.Boxed, 8)
	for range s.slices {
		n, tag, err := i.Resume(ctx, cont, args, values)
		if err != nil || tag == nil {
			return values[:n], err
		}
		cont = values[len(tag.Type.Params)]
		args = []types.Boxed{types.BoxI32(0)}
	}
	return nil, s.stop
}

func (s *meetScheduler) Run(ctx context.Context, i *interp.Interpreter, root types.Boxed) ([]types.Boxed, error) {
	if s.entered.Add(1) == 2 {
		close(s.both)
	}
	select {
	case <-s.both:
	case <-time.After(5 * time.Second):
		return nil, errors.New("the scheduler calls did not overlap")
	}
	return s.askScheduler.Run(ctx, i, root)
}

func (s *countScheduler) Run(ctx context.Context, i *interp.Interpreter, root types.Boxed) ([]types.Boxed, error) {
	s.runs++
	s.ctx = ctx
	values := make([]types.Boxed, 8)
	n, _, err := i.Resume(ctx, root, nil, values)
	return values[:n], err
}

func (v *plainValue) Kind() types.Kind { return types.KindRef }

func (v *plainValue) Type() types.Type { return types.TypeAny() }

func (v *plainValue) String() string { return "plain" }

func (blob) Kind() types.Kind { return types.KindRef }

func (blob) Type() types.Type { return types.TypeAny() }

func (blob) String() string { return "blob" }

func (v *trackedValue) Kind() types.Kind { return types.KindRef }

func (v *trackedValue) Type() types.Type { return types.TypeAny() }

func (v *trackedValue) String() string { return "tracked" }

func (v *trackedValue) Refs(dst []types.Ref) []types.Ref {
	return append(dst, v.refs...)
}

func (upperCodec) Marshal(_ *interp.Interpreter, v any) (types.Value, error) {
	s, ok := v.(string)
	if !ok {
		return nil, interp.ErrUnsupportedMarshalType
	}
	return types.String(strings.ToUpper(s)), nil
}

func (upperCodec) Unmarshal(_ *interp.Interpreter, v types.Value, dst any) error {
	s, ok := v.(types.String)
	if !ok {
		return interp.ErrInvalidUnmarshalTarget
	}
	p, ok := dst.(*string)
	if !ok {
		return interp.ErrInvalidUnmarshalTarget
	}
	*p = strings.ToLower(string(s))
	return nil
}

func (v *trackedValue) Close() error {
	v.closed++
	return nil
}

func (c *observerCloser) Close() error {
	c.closed++
	c.observe()
	return nil
}

func (*panicCloser) Close() error {
	panic("close")
}

func (c *writerCloser) Close() error {
	c.closed++
	c.local = c.vm.SetLocal(1, types.BoxI32(100))
	c.global = c.vm.SetGlobal(1, types.BoxI32(7))
	if c.call != nil {
		c.called = c.call()
	}
	return nil
}

func (h *structGetHostFields) Bump(n int32) int32 {
	h.Count += n
	h.hidden++
	return h.Count
}

// scalarCombine leaves one k from two on the stack: narrow kinds have no
// arithmetic that keeps their kind, so they keep the second.
var scalarCombine = [][]instr.Opcode{{instr.SWAP, instr.DROP}, {instr.SWAP, instr.DROP}, {instr.I32_ADD}, {instr.I64_ADD}, {instr.F32_ADD}, {instr.F64_ADD}}

// keysTag carries each key out of the continuation keysOf walks.
var keysTag = &types.Tag{Name: "key", Type: &types.FunctionType{Params: []types.Type{types.TypeAny()}}}

// errPause is the error paused stops a run with.
var errPause = errors.New("pause")

// stringPairs are the operands the string relations compare.
var stringPairs = func() [][2]string {
	long := func(tail string) string { return "0123456789abcdefghij" + tail }
	var out [][2]string
	for _, c := range [][3]string{
		{"empty and empty", "", ""},
		{"empty and non-empty", "", "a"},
		{"equal contents behind different refs", "hello", "hello"},
		{"different lengths", "hello", "hell"},
		{"first byte differs", "xello", "hello"},
		{"middle byte differs", "hexlo", "hello"},
		{"last byte differs", "hellx", "hello"},
		{"one word exactly", "abcdefgh", "abcdefgh"},
		{"one word differing at the end", "abcdefgh", "abcdefgx"},
		{"two words and a tail equal", long("kl"), long("kl")},
		{"second word differs", long("kl")[:8] + "X" + long("kl")[9:], long("kl")},
		{"tail differs after equal words", long("kl"), long("kX")},
		{"non-ascii contents", "héllo wörld, ünïcode", "héllo wörld, ünïcode"},
		{"left a proper prefix", "hell", "hello"},
		{"right a proper prefix", "hello", "hell"},
		{"left a word-long prefix", long("")[:16], long("kl")},
		{"right a word-long prefix", long("kl"), long("")[:16]},
		{"difference inside the first word", "abcxefgh", "abcdefgh"},
		{"difference inside the first word, reversed", "abcdefgh", "abcxefgh"},
		{"difference after the first word", long("kl")[:12] + "x" + long("kl")[13:], long("kl")},
		{"difference after the first word, reversed", long("kl"), long("kl")[:12] + "x" + long("kl")[13:]},
		{"tail byte greater", long("kz"), long("kl")},
		{"tail byte lesser", long("kl"), long("kz")},
		{"bytes at or above 0x80 order unsigned", "é", "z"},
		{"bytes at or above 0x80 order unsigned, reversed", "z", "é"},
		{"high bytes in a word", "abcdefgé", "abcdefgz"},
		{"empty and non-empty, reversed", "a", ""},
	} {
		out = append(out, [2]string{c[1], c[2]})
	}
	return out
}()

// wideLeaves is what wideRecursion returns: fib(20) over leaves n+1<<50, which
// sum to fib(21) times 1<<50 plus fib(20), wrapped.
var wideLeaves = func() int64 {
	f := func(n int) (a int64) {
		b := int64(1)
		for range n {
			a, b = b, a+b
		}
		return a
	}
	return f(21)<<50 + f(20)
}()

// taken lists the exits of exits, less those that only free a value or refill
// the budget.
func taken(exits map[string]float64) string {
	var kinds []string
	for _, kind := range exitKinds {
		if n := exits[kind]; n > 0 && kind != "release" && kind != "safepoint" {
			kinds = append(kinds, fmt.Sprintf("%s:%d", kind, int(n)))
		}
	}
	slices.Sort(kinds)
	return strings.Join(kinds, " ")
}

// fallingLoop runs body 100 times in a function the module calls.
func fallingLoop(body []instr.Instruction) func(*testing.T) *program.Program {
	return func(t *testing.T) *program.Program {
		t.Helper()
		inc := incFunction()
		fb := instr.NewBuilder()
		loop, done := fb.Label(), fb.Label()
		fb.Bind(loop)
		fb.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 100).Emit(instr.I32_GE_S).BrIf(done)
		fb.Append(body...)
		fb.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		fb.Br(loop)
		fb.Bind(done).Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
		fcode, err := fb.Assemble()
		require.NoError(t, err)
		f := &types.Function{
			Typ:    &types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI32()}},
			Locals: []types.Type{types.TypeI32()},
			Code:   instr.Marshal(fcode),
		}
		b := instr.NewBuilder()
		b.Append(refuse()...)
		b.Emit(instr.CONST_GET, 1).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		code, err := b.Assemble()
		require.NoError(t, err)
		return program.New(code, program.WithTypes(types.TypeI32(), inc.Typ), program.WithConstants(f, inc))
	}
}

// wideArgument adds the low word of an i64 accumulator beyond the inline
// range over 200 calls of a callee that borrows it as an any.
func wideArgument() *program.Program {
	low := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI32()}})
	low.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, 0).Emit(instr.I64_TO_I32).Emit(instr.RETURN)
	sum := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
		Locals(types.TypeI32(), types.TypeI64(), types.TypeI32())
	loop, done := sum.Label(), sum.Label()
	sum.Bind(loop)
	sum.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 200).Emit(instr.I32_GE_S).BrIf(done)
	sum.Emit(instr.LOCAL_GET, 1).Emit(instr.I64_CONST, 1<<59+1).Emit(instr.I64_ADD).Emit(instr.LOCAL_SET, 1)
	sum.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 1).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
	sum.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
	sum.Bind(done).Emit(instr.LOCAL_GET, 2).Emit(instr.RETURN)
	return program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL)},
		program.WithConstants(low.MustBuild(), sum.MustBuild()), program.WithTypes(types.TypeI64()))
}

// keptArgument calls step 40 times. step passes the element of an any array, a
// wide i64, to slow 100 times and keeps it across each call; slow borrows it
// and returns wide i64 constants as returns, whose boxes exit at its return.
// promoted returns each from an any local a loop wrote.
func keptArgument(promoted bool, returns ...types.Type) *program.Program {
	elems := types.NewArrayType(types.TypeAny())
	b := instr.NewBuilder()
	var locals []types.Type
	if promoted {
		counter := uint64(1 + len(returns))
		head, done := b.Label(), b.Label()
		b.Bind(head)
		b.Emit(instr.LOCAL_GET, counter).Emit(instr.I32_CONST, 8).Emit(instr.I32_GE_S).BrIf(done)
		for r := range returns {
			b.Emit(instr.I64_CONST, 1<<60|uint64(r)).Emit(instr.LOCAL_SET, uint64(1+r))
			locals = append(locals, types.TypeAny())
		}
		b.Emit(instr.LOCAL_GET, counter).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, counter).Br(head)
		b.Bind(done)
		for r := range returns {
			b.Emit(instr.LOCAL_GET, uint64(1+r))
		}
		locals = append(locals, types.TypeI32())
	} else {
		for r := range returns {
			b.Emit(instr.I64_CONST, 1<<60|uint64(r))
		}
	}
	b.Emit(instr.RETURN)
	body, err := b.Assemble()
	must(err)
	slow := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: returns}).Locals(locals...).Append(body...).MustBuild()

	b = instr.NewBuilder()
	head, done := b.Label(), b.Label()
	b.Bind(head)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 100).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET).Emit(instr.CONST_GET, 1).Emit(instr.CALL)
	for range returns {
		b.Emit(instr.DROP)
	}
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(head)
	b.Bind(done).Emit(instr.RETURN)
	body, err = b.Assemble()
	must(err)
	step := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{elems}}).Locals(types.TypeI32()).Append(body...).MustBuild()

	b = instr.NewBuilder()
	loop, end := b.Label(), b.Label()
	b.Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 0)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.CONST_GET, 2).Emit(instr.ARRAY_SET)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 40).Emit(instr.I32_GE_S).BrIf(end)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(loop)
	b.Bind(end).Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithConstants(step, slow, types.I64(math.MaxInt64-3)),
		program.WithLocals(elems, types.TypeI32()), program.WithTypes(elems))
}

// borrowedServed calls outer hot times, which passes its borrowed string to a
// callee no unit compiles, and returns that string.
func borrowedServed() *program.Program {
	text := []types.Type{types.TypeString()}
	signature := &types.FunctionType{Params: text, Returns: text}
	inner := types.NewFunctionBuilder(signature).Append(refuse()...).Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.RETURN)).MustBuild()
	outer := types.NewFunctionBuilder(signature).Append(
		instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL), instr.MustNew(instr.RETURN)).MustBuild()
	b := program.NewBuilder()
	b.Const(inner)
	b.Const(outer)
	b.Const(types.String("chain"))
	b.Locals(types.TypeI32())
	loop, done := b.Label(), b.Label()
	b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, hot).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.CONST_GET, 2).Emit(instr.CONST_GET, 1).Emit(instr.CALL).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
	b.Bind(done).Emit(instr.CONST_GET, 2).Emit(instr.CONST_GET, 1).Emit(instr.CALL)
	return b.MustBuild()
}

// dyingArgument passes a freshly concatenated string to a callee that ignores
// it, 500 times, and leaves one more.
func dyingArgument() *program.Program {
	ignore := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeString()}, Returns: []types.Type{types.TypeI32()}}).
		Append(instr.MustNew(instr.I32_CONST, 42), instr.MustNew(instr.RETURN)).MustBuild()
	b := program.NewBuilder()
	b.Const(ignore)
	b.Const(types.String("native-"))
	b.Const(types.String("release"))
	b.Locals(types.TypeI32())
	loop, done := b.Label(), b.Label()
	b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 500).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.CONST_GET, 1).Emit(instr.CONST_GET, 2).Emit(instr.STRING_CONCAT)
	b.Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
	b.Bind(done).Emit(instr.CONST_GET, 1).Emit(instr.CONST_GET, 2).Emit(instr.STRING_CONCAT)
	return b.MustBuild()
}

// guardedSums is what loopProgram leaves over guardFunction: nine calls of a
// loop that sums guard(s, i) for i below 64.
func guardedSums(extra int32) int32 {
	var sum int32
	for i := range int32(64) {
		sum += i + 100/(1000-i) + extra
	}
	return 9 * sum
}

// keptArguments are the rows of keptArgument.
func keptArguments() []runTest {
	anys := func(n int) []types.Type { return slices.Repeat([]types.Type{types.TypeAny()}, n) }
	row := func(name string, promoted bool, returns []types.Type) runTest {
		exits := []string{"call", "box"}
		if promoted {
			// The loop's raw locals deopt once before the returns box.
			exits = append(exits, "deopt")
		}
		return runTest{name: "a box at a return releases the argument the caller kept, " + name,
			program: keptArgument(promoted, returns...), values: []types.Value{types.I32(40)}, exits: exits}
	}
	return []runTest{
		row("one any result", false, anys(1)),
		row("two any results in registers", false, anys(2)),
		row("four any results in slots", false, anys(4)),
		row("three i64 results in slots", false, []types.Type{types.TypeI64(), types.TypeI64(), types.TypeI64()}),
		row("two any results from locals", true, anys(2)),
		row("four any results from locals", true, anys(4)),
	}
}

// droppedQuotient divides 7 by its second argument 64 times over in a callee
// and drops it: by 1 first, then by 0.
func droppedQuotient() *program.Program {
	b := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
	loop, done := b.Label(), b.Label()
	b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_EQZ).BrIf(done)
	b.Emit(instr.I32_CONST, 7).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_DIV_S).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB).Emit(instr.LOCAL_SET, 0).Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
	return warmThenTrap(program.NewBuilder(), b.MustBuild(), 1, 0)
}

// warmThenTrap calls fn(64, good) and then fn(64, bad).
func warmThenTrap(p *program.Builder, fn *types.Function, good, bad uint64) *program.Program {
	at := uint64(p.Const(fn))
	p.Emit(instr.I32_CONST, 64).Emit(instr.I32_CONST, good).Emit(instr.CONST_GET, at).Emit(instr.CALL).Emit(instr.DROP)
	return p.Emit(instr.I32_CONST, 64).Emit(instr.I32_CONST, bad).Emit(instr.CONST_GET, at).Emit(instr.CALL).MustBuild()
}

// trapInLoop calls a function whose body runs in a loop, with good in local 1
// and then bad, an i32 array of 128 in local 2, a struct in local 3, and a
// null in local null when local 1 is not 0 and null is not.
func trapInLoop(null, good, bad uint64, emit func(b *instr.Builder)) *program.Program {
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Emit(instr.I32_CONST, 128).Emit(instr.ARRAY_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 2)
	b.Emit(instr.STRUCT_NEW_DEFAULT, 1).Emit(instr.LOCAL_SET, 3)
	if null != 0 {
		keep := b.Label()
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_EQZ).BrIf(keep)
		b.Emit(instr.REF_NULL).Emit(instr.LOCAL_SET, null)
		b.Bind(keep)
	}
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_EQZ).BrIf(done)
	emit(b)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB).Emit(instr.LOCAL_SET, 0).Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
	code, err := b.Assemble()
	must(err)
	array, record := types.NewArrayType(types.TypeI32()), types.NewStructType(types.NewStructField(types.TypeI32()))
	fn := &types.Function{
		Typ:    &types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
		Locals: []types.Type{array, record},
		Code:   instr.Marshal(code),
	}
	p := program.NewBuilder()
	p.Type(array)
	p.Type(record)
	return warmThenTrap(p, fn, good, bad)
}

// loopTraps are the rows of the instructions that trap inside a native loop.
func loopTraps() []runTest {
	// Its arrays are built by bridges; a failed check deopts where one does.
	row := func(name string, null, good, bad uint64, err error, emit func(b *instr.Builder)) runTest {
		return runTest{name: name + " inside a loop traps where it stands", program: trapInLoop(null, good, bad, emit), err: err,
			exits: []string{"bridge", "deopt"}}
	}
	return []runTest{
		row("array.get of null", 2, 0, 1, interp.ErrTypeMismatch, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET).Emit(instr.DROP)
		}),
		row("array.get past the end", 0, 0, 1000, interp.ErrIndexOutOfRange, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 1).Emit(instr.ARRAY_GET).Emit(instr.DROP)
		}),
		row("array.set past the end", 0, 0, 1000, interp.ErrIndexOutOfRange, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_SET)
		}),
		row("struct.get of null", 3, 0, 1, interp.ErrTypeMismatch, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 3).Emit(instr.I32_CONST, 0).Emit(instr.STRUCT_GET).Emit(instr.DROP)
		}),
		row("a division by a zero local after a pending operand", 0, 1, 0, interp.ErrDivideByZero, func(b *instr.Builder) {
			b.Emit(instr.I32_CONST, 7).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_DIV_S).Emit(instr.DROP)
		}),
		row("a division of a local by a zero local", 0, 1, 0, interp.ErrDivideByZero, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_DIV_S).Emit(instr.DROP)
		}),
	}
}

// tableEdgeOverDeadCode takes the listed edge of a br_table past dead code.
func tableEdgeOverDeadCode() *program.Program {

	f := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
	taken, fallback := f.Label(), f.Label()
	f.Emit(instr.LOCAL_GET, 0).BrTable(fallback, taken).Emit(instr.NOP).
		Bind(taken).Emit(instr.I32_CONST, 1).Emit(instr.RETURN).
		Bind(fallback).Emit(instr.I32_CONST, 2).Emit(instr.RETURN)
	return program.New(
		[]instr.Instruction{instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
		program.WithConstants(f.MustBuild()))
}

// valuesPastTrapSpan ends its module loop with one value more than its trap arm holds.
func valuesPastTrapSpan() *program.Program {
	// The loop counts local 1 up to 16 over a 7 it never pops, and its
	// header branches to an UNREACHABLE before the count: the trap's
	// span, which ends without successors, comes first, and leaves one
	// value where the module's end leaves two.
	b := instr.NewBuilder()
	loop, trap, done := b.Label(), b.Label(), b.Label()
	b.Emit(instr.I32_CONST, 7).Br(loop)
	b.Bind(trap).Emit(instr.UNREACHABLE)
	b.Bind(loop).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 100).Emit(instr.I32_GT_S).BrIf(trap)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_TEE, 1).Emit(instr.I32_CONST, 16).Emit(instr.I32_EQ).BrIf(done).Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32()))
}

// ownedTrapArm holds a fresh array in a trap arm its module loop never takes.
func ownedTrapArm() *program.Program {

	// The array sits beneath an i32, where no return would take it.
	b := instr.NewBuilder()
	head, done, skip := b.Label(), b.Label(), b.Label()
	b.Bind(head)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1000).Emit(instr.I32_LE_S).BrIf(skip)
	b.Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW_DEFAULT, 0).Emit(instr.I32_CONST, 0).Emit(instr.UNREACHABLE)
	b.Bind(skip).Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_TEE, 0).Emit(instr.I32_CONST, 64).Emit(instr.I32_EQ).BrIf(done).Br(head)
	b.Bind(done).Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32()), program.WithTypes(types.NewArrayType(types.TypeI32())))
}

// ownedTrapArmInCallee holds a fresh array in a trap arm of a callee that
// a loop native code declines calls.
func ownedTrapArmInCallee() *program.Program {

	// The array sits beneath an i32, where no return would take it.
	f := instr.NewBuilder()
	trap := f.Label()
	f.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1000).Emit(instr.I32_GT_S).BrIf(trap)
	f.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.RETURN)
	f.Bind(trap).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW_DEFAULT, 0).Emit(instr.I32_CONST, 0).Emit(instr.UNREACHABLE)
	body, err := f.Assemble()
	must(err)
	callee := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}, Code: instr.Marshal(body)}

	b := instr.NewBuilder()
	head, done := b.Label(), b.Label()
	b.Bind(head)
	// Inside the loop, refuse keeps the loop's OSR unit too from
	// compiling, so only the callee can enter natively.
	b.Append(refuse()...)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_TEE, 0).Emit(instr.I32_CONST, 64).Emit(instr.I32_EQ).BrIf(done).Br(head)
	b.Bind(done).Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32()), program.WithTypes(types.NewArrayType(types.TypeI32())), program.WithConstants(callee))
}

// trapPastWarmCalls divides 10 by 1 in a callee 1000 times, then by 0.
func trapPastWarmCalls() *program.Program {
	fn := divFunction()
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(1000)).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.I32_CONST, 1).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.I32_CONST, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(fn))
}

// concatLoop concatenates two strings in a callee 1000 times.
func concatLoop() *program.Program {
	fn := concatFunction()
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(1000)).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.CONST_GET, 1).Emit(instr.CONST_GET, 2).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.CONST_GET, 1).Emit(instr.CONST_GET, 2).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32()),
		program.WithConstants(fn, types.String("bridge-"), types.String("concat")))
}

// structLoop builds a struct each pass and reads the last one.
func structLoop() *program.Program {
	record := node()
	b := instr.NewBuilder()
	loop, done, inner, innerDone := b.Label(), b.Label(), b.Label(), b.Label()
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0)
	b.Emit(instr.STRUCT_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 1)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, hot).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 0)
	b.Emit(instr.CONST_GET, 0)
	b.Emit(instr.STRUCT_NEW, 0)
	b.Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 2)
	b.Bind(inner)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 4).Emit(instr.I32_GE_S).BrIf(innerDone)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
	b.Br(inner)
	b.Bind(innerDone)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.STRUCT_GET)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32(), record, types.TypeI32()), program.WithTypes(record),
		program.WithConstants(types.String("held")))
}

// defaultArrayLoop allocates a default array each pass and sums their lengths.
func defaultArrayLoop() *program.Program {
	const length = 4
	elem := types.NewArrayType(types.TypeI32())
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0)
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, hot).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.I32_CONST, length).Emit(instr.ARRAY_NEW_DEFAULT, 0)
	b.Emit(instr.ARRAY_LEN)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32()), program.WithTypes(elem))
}

// tailCallOut tail calls, after 1000 passes, a function its translation cannot
// host.
func tailCallOut() *program.Program {
	// f counts to 1000, then tail calls g, which no member can host: g
	// declares a slot f does not.
	fb := instr.NewBuilder()
	loop, done := fb.Label(), fb.Label()
	fb.Bind(loop)
	fb.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1000).Emit(instr.I32_GE_S).BrIf(done)
	fb.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	fb.Br(loop)
	fb.Bind(done).Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 1).Emit(instr.RETURN_CALL)
	fcode, err := fb.Assemble()
	must(err)
	f := &types.Function{
		Typ:    &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
		Locals: []types.Type{types.TypeI32()},
		Code:   instr.Marshal(fcode),
	}
	gb := instr.NewBuilder()
	gb.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.RETURN)
	gcode, err := gb.Assemble()
	must(err)
	g := &types.Function{
		Typ:  &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
		Code: instr.Marshal(gcode),
	}
	return program.New([]instr.Instruction{
		instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
	}, program.WithConstants(f, g))
}

// nanComparisons sums what three float comparisons of NaN select, in a callee.
func nanComparisons() *program.Program {
	const warm = 1000
	nan := uint64(math.Float32bits(float32(math.NaN())))
	b := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}})
	for _, op := range []instr.Opcode{instr.F32_EQ, instr.F32_NE, instr.F32_LE} {
		b.Append(instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 0))
		b.Append(instr.MustNew(instr.F32_CONST, nan), instr.MustNew(instr.F32_CONST, nan), instr.MustNew(op), instr.MustNew(instr.SELECT))
		if op != instr.F32_EQ {
			b.Append(instr.MustNew(instr.I32_ADD))
		}
	}
	fn := b.Append(instr.MustNew(instr.RETURN)).MustBuild()

	module := instr.NewBuilder()
	loop, done := module.Label(), module.Label()
	module.Bind(loop)
	module.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, warm).Emit(instr.I32_GE_S).BrIf(done)
	module.Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
	module.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	module.Br(loop)
	module.Bind(done).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	code, err := module.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(fn))
}

// caughtDivision catches a callee's division by zero after warm calls of it.
func caughtDivision() *program.Program {
	fn := divFunction()
	b := instr.NewBuilder()
	loop, done, start, end, catch := b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(1000)).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.I32_CONST, 1).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done)
	b.Bind(start).Emit(instr.I32_CONST, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	b.Bind(end)
	b.Bind(catch).Emit(instr.ERROR_CODE)
	b.Try(start, end, catch, 1)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(fn), program.WithHandlers(b.Handlers()...))
}

// selectRefsLoop selects one of two constant strings on each pass.
func selectRefsLoop() *program.Program {
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 300).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.CONST_GET, 0).Emit(instr.CONST_GET, 1)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_AND)
	b.Emit(instr.SELECT).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 0)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(types.String("x"), types.String("y")))
}

// concatArrayAfterWarm concatenates an any local that holds a string for half its
// passes and an i32 array after them.
func concatArrayAfterWarm() *program.Program {
	const warm = hot / 2
	b := instr.NewBuilder()
	loop, done, inner, innerDone, same := b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
	b.Emit(instr.CONST_GET, 0).Emit(instr.LOCAL_SET, 2)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 2*warm).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1)
	b.Bind(inner)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 4).Emit(instr.I32_GE_S).BrIf(innerDone)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(inner)
	b.Bind(innerDone)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, warm).Emit(instr.I32_NE).BrIf(same)
	b.Emit(instr.CONST_GET, 1).Emit(instr.LOCAL_SET, 2)
	b.Bind(same)

	b.Emit(instr.LOCAL_GET, 2).Emit(instr.CONST_GET, 0).Emit(instr.STRING_CONCAT).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 0)
	code, err := b.Assemble()
	must(err)
	return program.New(code,
		program.WithLocals(types.TypeI32(), types.TypeI32(), types.TypeAny()),
		program.WithConstants(types.String("x"), types.TypedArray[int32]{1}))
}

// dynamicConcatLoop calls a concatenating function through a local.
func dynamicConcatLoop() *program.Program {
	fn := concatFunction()
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Emit(instr.CONST_GET, 0).Emit(instr.LOCAL_SET, 1)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(1000)).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.CONST_GET, 1).Emit(instr.CONST_GET, 2).Emit(instr.LOCAL_GET, 1).Emit(instr.CALL).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.CONST_GET, 1).Emit(instr.CONST_GET, 2).Emit(instr.LOCAL_GET, 1).Emit(instr.CALL)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32(), types.TypeAny()),
		program.WithConstants(fn, types.String("dyn-"), types.String("call")))
}

// twoActivationsDeep concatenates two strings two calls deep.
func twoActivationsDeep() *program.Program {
	ib := instr.NewBuilder()
	ib.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.STRING_EQ).Emit(instr.DROP)
	ib.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.STRING_CONCAT).Emit(instr.RETURN)
	icode, err := ib.Assemble()
	must(err)
	inner := &types.Function{
		Typ:  &types.FunctionType{Params: []types.Type{types.TypeString(), types.TypeString()}, Returns: []types.Type{types.TypeString()}},
		Code: instr.Marshal(icode),
	}
	outerBuilder := instr.NewBuilder()
	outerBuilder.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.RETURN)
	outerCode, err := outerBuilder.Assemble()
	must(err)
	outer := &types.Function{
		Typ:  &types.FunctionType{Params: []types.Type{types.TypeString(), types.TypeString()}, Returns: []types.Type{types.TypeString()}},
		Code: instr.Marshal(outerCode),
	}
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, hot).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.CONST_GET, 2).Emit(instr.CONST_GET, 3).Emit(instr.CONST_GET, 1).Emit(instr.CALL).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.CONST_GET, 2).Emit(instr.CONST_GET, 3).Emit(instr.CONST_GET, 1).Emit(instr.CALL)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32()),
		program.WithConstants(inner, outer, types.String("deep-"), types.String("concat")))
}

// caughtCalleeTraps calls a callee that divides by zero each round, and counts the
// catches.
func caughtCalleeTraps() *program.Program {
	const rounds, batches = 32, 64
	b := instr.NewBuilder()
	loop, done, start, end, catch, next := b.Label(), b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(rounds)).Emit(instr.I32_GE_S).BrIf(done)
	b.Bind(start).Emit(instr.I32_CONST, uint64(100)).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
	b.Bind(end).Br(next)
	b.Bind(catch).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Bind(next)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 1)
	b.Try(start, end, catch, 2)
	code, err := b.Assemble()
	must(err)
	rareBuilder := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32(), types.TypeI32())
	rareLoop, rareDone := rareBuilder.Label(), rareBuilder.Label()
	rareBuilder.Bind(rareLoop).Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_GE_S)).BrIf(rareDone)
	rareBuilder.Append(
		instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_SUB), instr.MustNew(instr.I32_NE),
		instr.MustNew(instr.CONST_GET, uint64(1)), instr.MustNew(instr.CALL),
		instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 2),
		instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 1),
	).Br(rareLoop)
	rareBuilder.Bind(rareDone).Append(instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.RETURN))
	rare := rareBuilder.MustBuild()
	return program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32()),
		program.WithConstants(rare, divFunction()), program.WithHandlers(b.Handlers()...))
}

// protectedLoop runs a callee whose loop catches its own divisions by zero.
func protectedLoop() *program.Program {
	const rounds, batches = 32, 64
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(rounds)).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.I32_CONST, uint64(100)).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.I32_CONST, uint64(100)).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	code, err := b.Assemble()
	must(err)
	protectedBuilder := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).
		Locals(types.TypeI32(), types.TypeI32(), types.TypeString())
	protectedLoop, protectedDone, start, end, catch, next := protectedBuilder.Label(), protectedBuilder.Label(), protectedBuilder.Label(), protectedBuilder.Label(), protectedBuilder.Label(), protectedBuilder.Label()
	protectedBuilder.Append(instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.LOCAL_SET, 3))
	protectedBuilder.Bind(protectedLoop).Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_GE_S)).BrIf(protectedDone)
	protectedBuilder.Bind(start).Append(
		instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_CONST, 6400),
		instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.I32_CONST, 63), instr.MustNew(instr.I32_AND),
		instr.MustNew(instr.I32_DIV_S), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 2))
	protectedBuilder.Bind(end).Br(next)
	protectedBuilder.Bind(catch).Append(instr.MustNew(instr.DROP), instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_CONST, 1000), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 2))
	protectedBuilder.Bind(next).Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 1)).Br(protectedLoop)
	protectedBuilder.Bind(protectedDone).Append(instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.RETURN))
	protectedBuilder.Try(start, end, catch, 4)
	protected := protectedBuilder.MustBuild()
	return program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(protected, types.String("owned")))
}

// caughtThrow calls, 32 times, a guard around a callee that throws.
func caughtThrow() *program.Program {
	const calls, batches = 32, 64
	thrower := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
	raise := thrower.Label()
	thrower.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 15), instr.MustNew(instr.I32_AND), instr.MustNew(instr.I32_CONST, 15), instr.MustNew(instr.I32_EQ)).BrIf(raise)
	thrower.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.RETURN))
	thrower.Bind(raise).Append(instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.THROW))

	guard := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
	start, end, catch := guard.Label(), guard.Label(), guard.Label()
	guard.Bind(start).Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL))
	guard.Bind(end).Append(instr.MustNew(instr.RETURN))
	guard.Bind(catch).Append(instr.MustNew(instr.STRING_LEN), instr.MustNew(instr.RETURN))
	guard.Try(start, end, catch, 1)

	b := instr.NewBuilder()
	b.Emit(instr.I32_CONST, 0)
	for x := range calls {
		b.Emit(instr.I32_CONST, uint64(x)).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.I32_ADD)
	}
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithConstants(guard.MustBuild(), thrower.MustBuild(), types.String("boom!")))
}

// castCallee calls inc 1000 times through a ref.cast of an any parameter, a
// function or, when closure, a closure of it.
func castCallee(closure bool) *program.Program {
	inc := incFunction()
	loop := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeAny()}, Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32())
	head, done := loop.Label(), loop.Label()
	loop.Bind(head)
	loop.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1000).Emit(instr.I32_GE_S).BrIf(done)
	loop.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.REF_CAST, 0).Emit(instr.CALL).Emit(instr.LOCAL_SET, 0)
	loop.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2).Br(head)
	loop.Bind(done).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
	b := instr.NewBuilder()
	b.Emit(instr.I32_CONST, 0).Emit(instr.CONST_GET, 1)
	if closure {
		b.Emit(instr.CLOSURE_NEW)
	}
	b.Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithConstants(loop.MustBuild(), inc), program.WithTypes(inc.Typ))
}

// stringRelation applies op to an any local that holds a string for hot/2
// passes and what bad pushes after them.
func stringRelation(op instr.Opcode, bad func(b *program.Builder)) *program.Program {
	b := program.NewBuilder().Locals(types.TypeI32(), types.TypeAny())
	text := uint64(b.Const(types.String("x")))
	loop, done, same := b.Label(), b.Label(), b.Label()
	b.Emit(instr.CONST_GET, text).Emit(instr.LOCAL_SET, 1)
	b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, hot).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, hot/2).Emit(instr.I32_NE).BrIf(same)
	bad(b)
	b.Emit(instr.LOCAL_SET, 1)
	b.Bind(same).Emit(instr.LOCAL_GET, 1).Emit(instr.CONST_GET, text).Emit(op).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 0)
	return b.MustBuild()
}

// stringRelations are the rows of stringRelation.
func stringRelations() []runTest {
	array := func(b *program.Builder) { b.ConstGet(types.TypedArray[int32]{1}) }
	rows := []runTest{{name: "string.eq of a null traps inside a loop", program: stringRelation(instr.STRING_EQ, func(b *program.Builder) { b.Emit(instr.REF_NULL) }),
		err: interp.ErrTypeMismatch, exits: []string{"deopt"}}}
	for _, op := range []instr.Opcode{instr.STRING_EQ, instr.STRING_NE, instr.STRING_LT, instr.STRING_GT, instr.STRING_LE, instr.STRING_GE} {
		rows = append(rows, runTest{name: instr.TypeOf(op).Mnemonic + " of an array traps inside a loop",
			program: stringRelation(op, array), err: interp.ErrTypeMismatch, exits: []string{"deopt"}})
	}
	return rows
}

// protectedSum is what protectedLoop leaves: its callee adds 6400 over each
// divisor, and 1000 for each zero one, which it catches.
func protectedSum() int32 {
	var sum int32
	for i := range int32(100) {
		if d := (i + 1) & 63; d != 0 {
			sum += 6400 / d
		} else {
			sum += 1000
		}
	}
	return sum
}

// thrownSum is what caughtThrow leaves: each x below 32, or the length of the
// thrown "boom!" where x ends in 15.
func thrownSum() int32 {
	var sum int32
	for x := range int32(32) {
		if x%16 == 15 {
			sum += int32(len("boom!"))
		} else {
			sum += x
		}
	}
	return sum
}

func caughtTrapFrames() *program.Program {
	fn := divFunction()
	b := instr.NewBuilder()
	loop, done, start, end, catch := b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(1000)).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.I32_CONST, 1).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done)
	b.Bind(start).Emit(instr.I32_CONST, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	b.Bind(end)
	b.Bind(catch).Emit(instr.NOP)
	b.Try(start, end, catch, 1)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(fn), program.WithHandlers(b.Handlers()...))
}

func relayedTrapFrames() *program.Program {
	catcher := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeString(), types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
	start, end, catch := catcher.Label(), catcher.Label(), catcher.Label()
	catcher.Append(refuse()...)
	catcher.Bind(start).Append(
		instr.MustNew(instr.I32_CONST, 100), instr.MustNew(instr.I32_CONST, 60), instr.MustNew(instr.LOCAL_GET, 1),
		instr.MustNew(instr.I32_SUB), instr.MustNew(instr.I32_DIV_S), instr.MustNew(instr.RETURN),
	)
	catcher.Bind(end)
	catcher.Bind(catch).Append(instr.MustNew(instr.GLOBAL_SET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.RETURN))
	catcher.Try(start, end, catch, 2)

	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 200).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.CONST_GET, 2).Emit(instr.I32_CONST, 100).Emit(instr.CONST_GET, 3).Emit(instr.CALL).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.GLOBAL_GET, 0)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32()), program.WithGlobals(types.TypeAny()),
		program.WithConstants(catcher.MustBuild(), loopFunction(0, false), types.String("s"), relayFunction(1, false)))
}

func throwPastLoop() *program.Program {

	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1000).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
	b.Bind(done).Emit(instr.STRUCT_NEW_DEFAULT, 0).Emit(instr.DUP).Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.STRUCT_SET).Emit(instr.THROW)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32()),
		program.WithTypes(types.NewStructType(types.NewStructField(types.TypeI32()))))
}

func missingUpval() *program.Program {
	const calls = 200
	fb := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeI1()}, Returns: []types.Type{types.TypeI32()}}).Captures(types.TypeI32())
	loop, done, read := fb.Label(), fb.Label(), fb.Label()
	fb.Bind(loop).Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_EQZ)).BrIf(done)
	fb.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_SUB), instr.MustNew(instr.LOCAL_SET, 0)).Br(loop)
	fb.Bind(done).Append(instr.MustNew(instr.LOCAL_GET, 1)).BrIf(read)
	fb.Append(instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN))
	fb.Bind(read).Append(instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.RETURN))
	b := instr.NewBuilder()
	loop, done = b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, calls).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.I32_CONST, 1000).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, calls-1).Emit(instr.I32_EQ)
	b.Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(fb.MustBuild()))
}

func caughtOutOfBounds() *program.Program {
	at := types.NewFunctionBuilder(&types.FunctionType{
		Params: []types.Type{types.NewArrayType(types.TypeI32()), types.TypeI32()}, Returns: []types.Type{types.TypeI32()},
	})
	at.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.ARRAY_GET), instr.MustNew(instr.RETURN))
	atFn := at.MustBuild()
	arr := newArray(nil, types.NewArrayType(types.TypeI32()), types.BoxI32(1), types.BoxI32(2), types.BoxI32(3))

	b := instr.NewBuilder()
	warmLoop, warmDone, start, end, catch := b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
	b.Bind(warmLoop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(hot)).Emit(instr.I32_GE_S).BrIf(warmDone)
	b.Emit(instr.CONST_GET, 1).Emit(instr.I32_CONST, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(warmLoop)
	b.Bind(warmDone)
	b.Bind(start).Emit(instr.CONST_GET, 1).Emit(instr.I32_CONST, 99).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	b.Bind(end)
	b.Bind(catch).Emit(instr.ERROR_CODE)
	b.Try(start, end, catch, 1)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(atFn, arr), program.WithHandlers(b.Handlers()...))
}

func protectedModuleLoop() *program.Program {
	const n = hot
	want := 0
	for i := range n {
		if d := (i + 1) & 63; d == 0 {
			want += 1000
		} else {
			want += 6400 / d
		}
	}
	b := instr.NewBuilder()
	loop, done, start, end, catch, next := b.Label(), b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
	b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(n)).Emit(instr.I32_GE_S).BrIf(done)
	b.Bind(start)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 6400)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.I32_CONST, 63).Emit(instr.I32_AND)
	b.Emit(instr.I32_DIV_S).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Bind(end).Br(next)
	b.Bind(catch).Emit(instr.DROP).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1000).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Bind(next).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
	b.Bind(done).Emit(instr.I32_CONST, 1).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, uint64(want)).Emit(instr.I32_SUB).Emit(instr.I32_DIV_S)
	b.Try(start, end, catch, 2)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32()), program.WithHandlers(b.Handlers()...))
}

func caughtLoopTrap() *program.Program {

	fnBuilder := instr.NewBuilder()
	loop, done := fnBuilder.Label(), fnBuilder.Label()
	fnBuilder.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0)
	fnBuilder.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1)
	fnBuilder.Bind(loop)
	fnBuilder.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(2*hot)).Emit(instr.I32_GE_S).BrIf(done)
	fnBuilder.Emit(instr.LOCAL_GET, 1)
	fnBuilder.Emit(instr.I32_CONST, 100)
	fnBuilder.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(hot)).Emit(instr.I32_SUB)
	fnBuilder.Emit(instr.I32_DIV_S)
	fnBuilder.Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	fnBuilder.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	fnBuilder.Br(loop)
	fnBuilder.Bind(done).Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
	fnCode, err := fnBuilder.Assemble()
	must(err)
	fn := &types.Function{
		Typ:    &types.FunctionType{Returns: []types.Type{types.TypeI32()}},
		Locals: []types.Type{types.TypeI32(), types.TypeI32()},
		Code:   instr.Marshal(fnCode),
	}
	b := instr.NewBuilder()
	start, end, catch, exit := b.Label(), b.Label(), b.Label(), b.Label()
	b.Bind(start).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
	b.Emit(instr.I32_CONST, 0).Br(exit)
	b.Bind(end)
	b.Bind(catch).Emit(instr.ERROR_CODE)
	b.Bind(exit)
	b.Try(start, end, catch, 0)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithConstants(fn), program.WithHandlers(b.Handlers()...))
}

func mixedCalleeTypes() *program.Program {
	wide := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN).MustBuild()
	long := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI64()}}).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_TO_I64_S).Emit(instr.RETURN).MustBuild()
	fb := instr.NewBuilder()
	count, body := fb.Label(), fb.Label()
	fb.Bind(count).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 8).Emit(instr.I32_GE_S).BrIf(body)
	fb.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(count)
	fb.Bind(body)
	fb.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.CALL).Emit(instr.DROP)
	fb.Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
	fcode, err := fb.Assemble()
	must(err)
	f := &types.Function{
		Typ:  &types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeAny()}, Returns: []types.Type{types.TypeI32()}},
		Code: instr.Marshal(fcode),
	}
	b := instr.NewBuilder()
	b.Append(refuse()...)
	b.Emit(instr.I32_CONST, 0).Emit(instr.CONST_GET, 1).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	b.Emit(instr.I32_CONST, 0).Emit(instr.CONST_GET, 2).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.I32_ADD)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithConstants(f, wide, long))
}

func revisitedHeader() *program.Program {
	// The header holds a field index: 0 on entry, 1 on the back edge the
	// interpreter takes after the untyped array read falls back. Field 0
	// is an i32, field 1 an i64, so ref.test i32 holds only on entry.
	record := types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeI64()))
	fb := instr.NewBuilder()
	head, done := fb.Label(), fb.Label()
	fb.Emit(instr.I32_CONST, 0)
	fb.Bind(head)
	fb.Emit(instr.DUP).Emit(instr.LOCAL_GET, 0).Emit(instr.SWAP).Emit(instr.STRUCT_GET).Emit(instr.REF_TEST, 0)
	fb.Emit(instr.LOCAL_GET, 3).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 3)
	fb.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_TEE, 2).Emit(instr.I32_CONST, 1000).Emit(instr.I32_GE_S).BrIf(done)
	fb.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET).Emit(instr.DROP)
	fb.Emit(instr.DROP).Emit(instr.I32_CONST, 1).Br(head)
	fb.Bind(done).Emit(instr.DROP).Emit(instr.LOCAL_GET, 3).Emit(instr.RETURN)
	fcode, err := fb.Assemble()
	must(err)
	f := &types.Function{
		Typ:    &types.FunctionType{Params: []types.Type{record, types.TypeAny()}, Returns: []types.Type{types.TypeI32()}},
		Locals: []types.Type{types.TypeI32(), types.TypeI32()},
		Code:   instr.Marshal(fcode),
	}
	return program.New([]instr.Instruction{
		instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
	}, program.WithTypes(types.TypeI32(), record), program.WithConstants(f, types.NewStruct(nil, record, types.BoxI32(1), types.BoxI64(100)), types.NewArray(nil, types.TypeI32Array(), 1)))
}

// badStringKey deletes a key no string map accepts on the last iteration.
func badStringKey(key ...instr.Instruction) *program.Program {
	typ := types.NewMapType(types.TypeString(), types.TypeI32())
	return mapProgramFrom(typ, func(b *instr.Builder) {
		b.Emit(instr.I32_CONST, 128).Emit(instr.MAP_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 0)
	}, hot, []types.Value{types.String("a")}, nil, func(b *instr.Builder) {
		skip := b.Label()
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.MAP_SET)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, uint64(hot-1)).Emit(instr.I32_NE).BrIf(skip)
		b.Emit(instr.LOCAL_GET, 0)
		b.Append(key...)
		b.Emit(instr.MAP_DELETE)
		b.Bind(skip)
	}, types.NewArrayType(types.TypeI32()))
}

// bare drops where a thrown value was thrown, which a row does not state.
func bare(v types.Value) types.Value {
	if e, ok := v.(*types.Error); ok {
		return types.NewError(e.Code(), e.Error(), e.Value())
	}
	return v
}

// drain releases every value the run left on the stack and in prog's globals,
// so what stays alive past it shows what the run leaked.
func drain(vm *interp.Interpreter, prog *program.Program) {
	for vm.Len() > 0 {
		// A value the run left on the stack is still alive.
		word, err := vm.Peek(0)
		must(err)
		if word.Kind() == types.KindRef && word != types.BoxedNull {
			_, err = vm.RefCount(word.Ref())
			must(err)
		}
		_, err = vm.Pop()
		must(err)
	}
	for i := range prog.Globals {
		global, err := vm.Global(i)
		must(err)
		if global.Kind() == types.KindRef && global != types.BoxedNull {
			must(vm.Release(global.Ref()))
		}
	}
}

// constantRefs counts the references to each of prog's constants, zero for one
// that holds no heap value or was freed.
func constantRefs(vm *interp.Interpreter, prog *program.Program) []int {
	counts := make([]int, len(prog.Constants))
	for i := range counts {
		constant, err := vm.Const(i)
		must(err)
		if constant.Kind() == types.KindRef {
			counts[i], _ = vm.RefCount(constant.Ref())
		}
	}
	return counts
}

// containerOps runs each container operation over a two-element array or a
// struct holding a constant string, dropping what it leaves.
func containerOps() []runTest {
	arr, rec := types.NewArrayType(types.TypeAny()), types.NewStructType(types.NewStructField(types.TypeAny()), types.NewStructField(types.TypeI32()))
	str := func(b *instr.Builder) *instr.Builder { return b.Emit(instr.CONST_GET, 0) }
	// two builds a two-element array of the constant string.
	two := func(b *instr.Builder) *instr.Builder {
		return str(str(b)).Emit(instr.I32_CONST, 2).Emit(instr.ARRAY_NEW, 0)
	}
	// pair builds a struct holding the constant string and 7.
	pair := func(b *instr.Builder) *instr.Builder {
		return str(b).Emit(instr.I32_CONST, 7).Emit(instr.STRUCT_NEW, 1)
	}
	var rows []runTest
	for _, tt := range []struct {
		name     string
		drops    int
		build    func(b *instr.Builder)
		err      error
		exits    []string
		threaded bool
	}{
		{name: "array.new", exits: []string{"bridge"}, drops: 1, build: func(b *instr.Builder) { two(b) }},
		{name: "array.new_default", exits: []string{"bridge"}, drops: 1, build: func(b *instr.Builder) { b.Emit(instr.I32_CONST, 3).Emit(instr.ARRAY_NEW_DEFAULT, 0) }},
		{name: "array.get", threaded: true, drops: 1, build: func(b *instr.Builder) { two(b).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_GET) }},
		{name: "array.get out of range", threaded: true, err: interp.ErrIndexOutOfRange, build: func(b *instr.Builder) { two(b).Emit(instr.I32_CONST, 2).Emit(instr.ARRAY_GET) }},
		{name: "array.set", exits: []string{"bridge"}, drops: 1, build: func(b *instr.Builder) {
			two(b).Emit(instr.DUP).Emit(instr.I32_CONST, 0).Emit(instr.REF_NULL).Emit(instr.ARRAY_SET)
		}},
		{name: "array.set overwrites null", exits: []string{"bridge"}, drops: 1, build: func(b *instr.Builder) {
			b.Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW_DEFAULT, 0).Emit(instr.DUP).Emit(instr.I32_CONST, 0)
			str(b).Emit(instr.ARRAY_SET)
		}},
		{name: "array.set out of range", exits: []string{"bridge"}, err: interp.ErrIndexOutOfRange, build: func(b *instr.Builder) {
			two(b).Emit(instr.I32_CONST, 2)
			str(b).Emit(instr.ARRAY_SET)
		}},
		{name: "array.fill", exits: []string{"bridge"}, drops: 1, build: func(b *instr.Builder) {
			two(b).Emit(instr.DUP).Emit(instr.I32_CONST, 0)
			str(b).Emit(instr.I32_CONST, 2).Emit(instr.ARRAY_FILL)
		}},
		{name: "array.fill out of range", exits: []string{"bridge"}, err: interp.ErrIndexOutOfRange, build: func(b *instr.Builder) {
			two(b).Emit(instr.I32_CONST, 1)
			str(b).Emit(instr.I32_CONST, 2).Emit(instr.ARRAY_FILL)
		}},
		{name: "array.copy", exits: []string{"bridge"}, build: func(b *instr.Builder) {
			two(b).Emit(instr.I32_CONST, 0)
			b.Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW_DEFAULT, 0).Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_COPY)
		}},
		{name: "array.copy within one array", exits: []string{"bridge"}, build: func(b *instr.Builder) {
			two(b).Emit(instr.DUP).Emit(instr.I32_CONST, 1).Emit(instr.SWAP).Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_COPY)
		}},
		{name: "array.copy out of range", exits: []string{"bridge"}, err: interp.ErrIndexOutOfRange, build: func(b *instr.Builder) {
			two(b).Emit(instr.I32_CONST, 0)
			two(b).Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 2).Emit(instr.ARRAY_COPY)
		}},
		{name: "array.append", exits: []string{"bridge"}, drops: 1, build: func(b *instr.Builder) {
			two(b)
			str(b).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_APPEND)
		}},
		{name: "array.delete", threaded: true, drops: 1, build: func(b *instr.Builder) { two(b).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_DELETE) }},
		{name: "array.delete out of range", threaded: true, err: interp.ErrIndexOutOfRange, build: func(b *instr.Builder) { two(b).Emit(instr.I32_CONST, 2).Emit(instr.ARRAY_DELETE) }},
		{name: "array.slice", exits: []string{"bridge"}, drops: 1, build: func(b *instr.Builder) {
			two(b).Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_SLICE)
		}},
		{name: "array.slice out of range", exits: []string{"bridge"}, err: interp.ErrIndexOutOfRange, build: func(b *instr.Builder) {
			two(b).Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 3).Emit(instr.ARRAY_SLICE)
		}},
		{name: "struct.new", exits: []string{"bridge"}, drops: 1, build: func(b *instr.Builder) { pair(b) }},
		{name: "struct.new_default", exits: []string{"bridge"}, drops: 1, build: func(b *instr.Builder) { b.Emit(instr.STRUCT_NEW_DEFAULT, 1) }},
		{name: "struct.get", exits: []string{"bridge"}, drops: 1, build: func(b *instr.Builder) { pair(b).Emit(instr.I32_CONST, 0).Emit(instr.STRUCT_GET) }},
		{name: "struct.set", exits: []string{"bridge"}, drops: 1, build: func(b *instr.Builder) {
			pair(b).Emit(instr.DUP).Emit(instr.I32_CONST, 0).Emit(instr.REF_NULL).Emit(instr.STRUCT_SET)
		}},
		{name: "struct.set overwrites null", exits: []string{"bridge"}, drops: 1, build: func(b *instr.Builder) {
			b.Emit(instr.STRUCT_NEW_DEFAULT, 1).Emit(instr.DUP).Emit(instr.I32_CONST, 0)
			str(b).Emit(instr.STRUCT_SET)
		}},
		{name: "struct.set out of range", exits: []string{"bridge", "deopt"}, err: interp.ErrSegmentationFault, build: func(b *instr.Builder) {
			pair(b).Emit(instr.I32_CONST, 2)
			str(b).Emit(instr.STRUCT_SET)
		}},
	} {
		b := instr.NewBuilder()
		tt.build(b)
		for range tt.drops {
			b.Emit(instr.DROP)
		}
		code, err := b.Assemble()
		must(err)
		rows = append(rows, runTest{
			name:     tt.name + " keeps every count exact",
			program:  program.New(code, program.WithConstants(types.String("s")), program.WithTypes(arr, rec)),
			err:      tt.err,
			exits:    tt.exits,
			threaded: tt.threaded,
		})
	}
	return rows
}

// trappedStruct builds a struct whose second field, an i64, is given a string.
func trappedStruct(first types.Type, value instr.Instruction) *program.Program {
	typ := types.NewStructType(types.NewStructField(first), types.NewStructField(types.TypeI64()))
	return program.New([]instr.Instruction{value, instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.STRUCT_NEW, 0)},
		program.WithConstants(types.String("s")), program.WithTypes(typ))
}

// wideCalls calls a function that leaves its wide i64 argument in its slot.
func wideCalls() *program.Program {
	callee := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI32()}}).
		Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.RETURN)).MustBuild()
	b := program.NewBuilder()
	fn := b.Const(callee)
	loop, done := b.Label(), b.Label()
	b.Locals(types.TypeI32())
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 4*heapRunway).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.I64_CONST, 1<<60).Emit(instr.CONST_GET, uint64(fn)).Emit(instr.CALL).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
	b.Bind(done)
	return b.MustBuild()
}

// concatIntermediates grows a string one character at a time.
func concatIntermediates() *program.Program {
	b := program.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Locals(types.TypeString(), types.TypeI32())
	b.ConstGet(types.String("")).Emit(instr.LOCAL_SET, 0)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 4*heapRunway).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 0).ConstGet(types.String("x")).Emit(instr.STRING_CONCAT).Emit(instr.LOCAL_SET, 0)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(loop)
	b.Bind(done)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.STRING_LEN)
	return b.MustBuild()
}

// refilledArray stores an array in each of three slots and then fills all of
// them with a fourth.
func refilledArray() *program.Program {
	b := instr.NewBuilder()
	b.Emit(instr.I32_CONST, 3).Emit(instr.ARRAY_NEW_DEFAULT, 1)
	for slot := range uint64(3) {
		b.Emit(instr.DUP).Emit(instr.I32_CONST, slot).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW_DEFAULT, 0).Emit(instr.ARRAY_SET)
	}
	b.Emit(instr.DUP).Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW_DEFAULT, 0).Emit(instr.I32_CONST, 3).Emit(instr.ARRAY_FILL)
	b.Emit(instr.DROP)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithTypes(types.TypeI32Array(), types.NewArrayType(types.TypeI32Array())))
}

// captured closes a function over initial and runs body in it, which leaves a
// result of the given type.
func captured(capture types.Type, initial uint64, result types.Type, body ...instr.Instruction) *program.Program {
	fn := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{result}}).
		Captures(capture).Append(append(body, instr.MustNew(instr.RETURN))...).MustBuild()
	return program.New([]instr.Instruction{
		instr.MustNew(instr.I64_CONST, initial), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CLOSURE_NEW), instr.MustNew(instr.CALL),
	}, program.WithConstants(fn))
}

// atModule reports whether err trapped with only the module frame live, so the
// stack and globals are all that holds what the run kept.
func atModule(err error) bool {
	var trap *interp.RuntimeError
	return errors.As(err, &trap) && len(trap.Frames) == 1
}

// leafSumBy runs leafSumProgram after setting the divisor, and the callee when
// it is called indirectly, that the module reads from globals.
func leafSumBy(indirect bool, divisor int32) *program.Program {
	prog := leafSumProgram(indirect)
	set := []instr.Instruction{instr.MustNew(instr.I32_CONST, uint64(uint32(divisor))), instr.MustNew(instr.GLOBAL_SET, 0)}
	if indirect {
		set = append(set, instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.GLOBAL_SET, 1))
	}
	prog.Code = append(instr.Marshal(set), prog.Code...)
	return prog
}

func summedArray() *program.Program {
	identBuilder := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
	identBuilder.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.RETURN))
	ident := identBuilder.MustBuild()
	sum := types.NewFunctionBuilder(&types.FunctionType{
		Params: []types.Type{types.NewArrayType(types.TypeI32())}, Returns: []types.Type{types.TypeI32()},
	})
	header, done := sum.Label(), sum.Label()
	sum.Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 1))
	sum.Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 2))
	sum.Bind(header)
	sum.Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.ARRAY_LEN), instr.MustNew(instr.I32_GE_S)).BrIf(done)
	sum.Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL), instr.MustNew(instr.DROP))
	sum.Append(instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.ARRAY_GET), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 2))
	sum.Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 1))
	sum.Br(header)
	sum.Bind(done).Append(instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.RETURN))
	sumFn := sum.MustBuild()
	sumFn.Locals = []types.Type{types.TypeI32(), types.TypeI32()}

	arr := newArray(nil, types.NewArrayType(types.TypeI32()), types.BoxI32(10), types.BoxI32(20), types.BoxI32(30), types.BoxI32(40))
	b := instr.NewBuilder()
	loop, loopDone := b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(hot)).Emit(instr.I32_GE_S).BrIf(loopDone)
	b.Emit(instr.CONST_GET, 2).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(loopDone).Emit(instr.CONST_GET, 2).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(sumFn, ident, arr))
}

func mutatedByCallee() *program.Program {

	arrayType := types.NewArrayType(types.TypeI32())
	mutate := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{arrayType}, Returns: []types.Type{types.TypeI32()}})
	mutate.Append(
		instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0),
		instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.I32_ADD),
		instr.MustNew(instr.ARRAY_SET),
		instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1),
		instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_GET),
		instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET), instr.MustNew(instr.I32_ADD),
		instr.MustNew(instr.ARRAY_SET),
		// Appending past the capacity moves the array's storage, so a slice of
		// the old storage held across the call reads stale elements.
		instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_APPEND), instr.MustNew(instr.DROP),
		instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.RETURN),
	)

	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Emit(instr.CONST_GET, 1).Emit(instr.LOCAL_SET, 2)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, hot).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET).Emit(instr.I32_ADD)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_GET).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32(), arrayType),
		program.WithConstants(mutate.MustBuild(), types.TypedArray[int32]{0, 0}))
}

func reallocatedInLoop() *program.Program {

	arrayType := types.NewArrayType(types.TypeI32())
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Emit(instr.CONST_GET, 0).Emit(instr.LOCAL_SET, 2)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, hot).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 0)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET).Emit(instr.I32_CONST, 3).Emit(instr.I32_ADD).Emit(instr.ARRAY_SET)
	// Appending past the capacity moves the array's storage, so a slice of
	// the old storage held across the append reads stale elements.
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_APPEND).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET).Emit(instr.I32_ADD)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_GET).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32(), arrayType),
		program.WithConstants(types.TypedArray[int32]{0, 0}))
}

func nullStores() *program.Program {

	arr := types.NewArrayType(types.TypeAny())
	rec := types.NewStructType(types.NewStructField(types.TypeAny()))
	// mix stores null over a string, a string over null, and null over null in
	// both containers, reading each element back.
	m := instr.NewBuilder()
	for _, at := range []uint64{0, 1, 1, 0, 1} {
		m.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, at).Emit(instr.REF_NULL).Emit(instr.ARRAY_SET)
		m.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, at).Emit(instr.CONST_GET, 1).Emit(instr.ARRAY_SET)
		m.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, at).Emit(instr.ARRAY_GET).Emit(instr.DROP)
		m.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, at).Emit(instr.REF_NULL).Emit(instr.ARRAY_SET)
		m.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, at).Emit(instr.REF_NULL).Emit(instr.ARRAY_SET)
		m.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, at).Emit(instr.ARRAY_GET).Emit(instr.DROP)
	}
	for range 2 {
		m.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 0).Emit(instr.REF_NULL).Emit(instr.STRUCT_SET)
		m.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 0).Emit(instr.STRUCT_GET).Emit(instr.DROP)
		m.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 0).Emit(instr.CONST_GET, 1).Emit(instr.STRUCT_SET)
		m.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 0).Emit(instr.STRUCT_GET).Emit(instr.DROP)
	}
	m.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 0).Emit(instr.REF_NULL).Emit(instr.STRUCT_SET)
	m.Emit(instr.RETURN)
	body, err := m.Assemble()
	must(err)
	mix := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{arr, rec}})
	mix.Append(body...)

	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, hot).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.CONST_GET, 2).Emit(instr.CONST_GET, 3).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 0)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32()), program.WithTypes(arr, rec),
		program.WithConstants(mix.MustBuild(), types.String("s"),
			newArray(nil, arr, types.BoxedNull, types.BoxedNull), types.NewStruct(nil, rec, types.BoxedNull)))
}

// then is prog with code appended to its module body.
func then(prog *program.Program, code ...instr.Instruction) *program.Program {
	prog.Code = append(prog.Code, instr.Marshal(code)...)
	return prog
}

// clearedRefArray is refArrayProgram with its constant array emptied again, so
// the run keeps nothing in it.
func clearedRefArray() *program.Program {
	return then(refArrayProgram(hot), instr.MustNew(instr.CONST_GET, 3), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.REF_NULL), instr.MustNew(instr.ARRAY_SET))
}

// clearedStructTree is structTreeProgram with its constant nodes unlinked again.
func clearedStructTree() *program.Program {
	var unlink []instr.Instruction
	for _, node := range []uint64{3, 2} {
		unlink = append(unlink, instr.MustNew(instr.CONST_GET, node), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.REF_NULL), instr.MustNew(instr.STRUCT_SET))
	}
	return then(structTreeProgram(hot), unlink...)
}

func trappedNewDefault() *program.Program {
	elem := types.NewArrayType(types.TypeI32())
	b := instr.NewBuilder()
	loop, done, bad, length, inner, innerDone := b.Label(), b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, hot+1).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, hot).Emit(instr.I32_EQ).BrIf(bad)
	b.Emit(instr.I32_CONST, 1).Br(length)
	b.Bind(bad).Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB)
	b.Bind(length)
	b.Emit(instr.ARRAY_NEW_DEFAULT, 0).Emit(instr.ARRAY_LEN).Emit(instr.DROP)
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1)
	b.Bind(inner)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 4).Emit(instr.I32_GE_S).BrIf(innerDone)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Br(inner)
	b.Bind(innerDone)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32()), program.WithTypes(elem))
}

func unloweredOperators() *program.Program {
	dict, list := types.NewMapType(types.TypeI32(), types.TypeI32()), types.NewArrayType(types.TypeI32())
	wide, named := types.NewMapType(types.TypeI32(), types.TypeI64()), types.NewMapType(types.TypeString(), types.TypeI32())
	b := instr.NewBuilder()
	loop, done, first, firstDone, second, secondDone, third, thirdDone := b.Label(), b.Label(), b.Label(), b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
	b.Emit(instr.I32_CONST, 0).Emit(instr.MAP_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 2)
	b.Emit(instr.I32_CONST, 0).Emit(instr.MAP_NEW_DEFAULT, 3).Emit(instr.LOCAL_SET, 5)
	b.Emit(instr.I32_CONST, 0).Emit(instr.MAP_NEW_DEFAULT, 4).Emit(instr.LOCAL_SET, 6)
	b.Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_NEW_DEFAULT, 1).Emit(instr.LOCAL_SET, 3)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 300).Emit(instr.I32_GE_S).BrIf(done)

	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1)
	b.Bind(first)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 16).Emit(instr.I32_GE_S).BrIf(firstDone)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(first)
	b.Bind(firstDone)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_SET)
	b.Emit(instr.LOCAL_GET, 3).Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_GET)
	b.Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_APPEND).Emit(instr.LOCAL_SET, 3)
	b.Emit(instr.CONST_GET, 0).Emit(instr.CONST_GET, 1).Emit(instr.STRING_EQ)
	b.Emit(instr.LOCAL_GET, 4).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 4)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_LOOKUP).Emit(instr.I32_ADD)
	b.Emit(instr.LOCAL_GET, 4).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 4)
	b.Emit(instr.LOCAL_GET, 3).Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_SLICE).Emit(instr.ARRAY_LEN)
	b.Emit(instr.LOCAL_GET, 4).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 4)
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1)
	b.Bind(second)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 16).Emit(instr.I32_GE_S).BrIf(secondDone)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(second)
	b.Bind(secondDone)
	b.Emit(instr.LOCAL_GET, 3).Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_FILL)
	b.Emit(instr.LOCAL_GET, 3).Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_GET, 3).Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_COPY)
	b.Emit(instr.LOCAL_GET, 3).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_DELETE)
	b.Emit(instr.LOCAL_GET, 4).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 4)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 7).Emit(instr.ERROR_NEW).Emit(instr.ERROR_CODE)
	b.Emit(instr.LOCAL_GET, 4).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 4)
	b.Emit(instr.CONST_GET, 0).Emit(instr.REF_TEST, 2)
	b.Emit(instr.LOCAL_GET, 4).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 4)
	b.Emit(instr.LOCAL_GET, 3).Emit(instr.LOCAL_GET, 3).Emit(instr.REF_EQ)
	b.Emit(instr.LOCAL_GET, 4).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 4)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_DELETE)
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1)
	b.Bind(third)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 16).Emit(instr.I32_GE_S).BrIf(thirdDone)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(third)
	b.Bind(thirdDone)

	b.Emit(instr.LOCAL_GET, 5).Emit(instr.LOCAL_GET, 0).Emit(instr.I64_CONST, 1<<60).Emit(instr.MAP_SET)
	b.Emit(instr.LOCAL_GET, 5).Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_GET)
	b.Emit(instr.I64_CONST, 58).Emit(instr.I64_SHR_U).Emit(instr.I64_TO_I32)
	b.Emit(instr.LOCAL_GET, 4).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 4)
	b.Emit(instr.LOCAL_GET, 5).Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_DELETE)

	b.Emit(instr.LOCAL_GET, 6).Emit(instr.CONST_GET, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_SET)
	b.Emit(instr.LOCAL_GET, 6).Emit(instr.CONST_GET, 0).Emit(instr.MAP_DELETE)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
	b.Bind(done)
	b.Emit(instr.LOCAL_GET, 4)
	code, err := b.Assemble()
	must(err)
	return program.New(code,
		program.WithLocals(types.TypeI32(), types.TypeI32(), dict, list, types.TypeI32(), wide, named),
		program.WithTypes(dict, list, types.TypeString(), wide, named),
		program.WithConstants(types.String("x"), types.String("y")))
}

func declinedClosureBridge() *program.Program {
	const calls = 64
	fb := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeI1()}, Returns: []types.Type{types.TypeI32()}}).Captures(types.TypeI32())
	loop, done, slow := fb.Label(), fb.Label(), fb.Label()
	fb.Bind(loop).Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_EQZ)).BrIf(done)
	fb.Append(instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.UPVAL_SET, 0))
	fb.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_SUB), instr.MustNew(instr.LOCAL_SET, 0)).Br(loop)
	fb.Bind(done).Append(instr.MustNew(instr.LOCAL_GET, 1)).BrIf(slow)
	fb.Append(instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.RETURN))
	fb.Bind(slow).Append(instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_NEW, 0), instr.MustNew(instr.ARRAY_LEN))
	fb.Append(instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN))
	gb := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeAny(), types.TypeI32(), types.TypeI32())
	loop, done = gb.Label(), gb.Label()
	gb.Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CLOSURE_NEW), instr.MustNew(instr.LOCAL_SET, 0))
	gb.Bind(loop).Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, calls), instr.MustNew(instr.I32_GE_S)).BrIf(done)
	gb.Append(instr.MustNew(instr.I32_CONST, 100), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, calls-1), instr.MustNew(instr.I32_EQ))
	gb.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CALL), instr.MustNew(instr.LOCAL_SET, 2))
	gb.Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 1)).Br(loop)
	gb.Bind(done).Append(instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.RETURN))
	b := instr.NewBuilder()
	b.Emit(instr.CONST_GET, 1).Emit(instr.CALL)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithConstants(fb.MustBuild(), gb.MustBuild()), program.WithTypes(types.NewArrayType(types.TypeI32())))
}

func closureEachIteration() *program.Program {
	const n = hot
	fn := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeString()}}).
		Captures(types.TypeString()).
		Append(instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.RETURN)).
		MustBuild()
	b := instr.NewBuilder()
	loop, done, inner, innerDone := b.Label(), b.Label(), b.Label(), b.Label()
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, n).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.CONST_GET, 0).Emit(instr.CONST_GET, 1).Emit(instr.CLOSURE_NEW).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 2)
	b.Bind(inner)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 4).Emit(instr.I32_GE_S).BrIf(innerDone)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
	b.Br(inner)
	b.Bind(innerDone)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.CONST_GET, 0)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32(), types.TypeAny(), types.TypeI32()), program.WithConstants(types.String("held"), fn))
}

// sliced sums the lengths of n slices of an eight-element array of elem; refs
// fills two of its elements, so a ref slice copies them. from and to push the
// bounds.
func sliced(elem types.Type, refs bool, n uint64, from, to instr.Instruction) *program.Program {
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Emit(instr.I32_CONST, 8).Emit(instr.ARRAY_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 0)
	if refs {
		for _, at := range []uint64{0, 3} {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, at).Emit(instr.CONST_GET, 0).Emit(instr.ARRAY_SET)
		}
	}
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, n).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 0)
	b.Append(from, to)
	b.Emit(instr.ARRAY_SLICE).Emit(instr.ARRAY_LEN)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 2)
	code, err := b.Assemble()
	must(err)
	return program.New(code,
		program.WithLocals(types.TypeAny(), types.TypeI32(), types.TypeI32()),
		program.WithTypes(types.NewArrayType(elem)),
		program.WithConstants(types.String("ref")))
}

// slices are the rows of sliced.
func slicedRanges() []runTest {
	bound := func(v int32) instr.Instruction { return instr.MustNew(instr.I32_CONST, uint64(uint32(v))) }
	counter := instr.MustNew(instr.LOCAL_GET, 1)
	var rows []runTest
	for _, tt := range []struct {
		name     string
		elem     types.Type
		refs     bool
		from, to instr.Instruction
		count    int32
		err      error
	}{
		{name: "a typed range", elem: types.TypeI32(), from: bound(1), to: bound(5), count: 4},
		{name: "an empty typed range", elem: types.TypeI32(), from: bound(3), to: bound(3)},
		{name: "a whole typed array", elem: types.TypeI32(), from: bound(0), to: bound(8), count: 8},
		{name: "a ref range", elem: types.TypeAny(), refs: true, from: bound(1), to: bound(5), count: 4},
		{name: "a whole ref array", elem: types.TypeAny(), refs: true, from: bound(0), to: bound(8), count: 8},
		{name: "an empty ref range", elem: types.TypeAny(), refs: true, from: bound(2), to: bound(2)},
		{name: "a typed end past the length", elem: types.TypeI32(), from: bound(0), to: counter, err: interp.ErrIndexOutOfRange},
		{name: "a ref end past the length", elem: types.TypeAny(), refs: true, from: bound(0), to: counter, err: interp.ErrIndexOutOfRange},
		{name: "a negative start", elem: types.TypeI32(), from: bound(-1), to: bound(4), err: interp.ErrIndexOutOfRange},
		{name: "a start past the end", elem: types.TypeAny(), refs: true, from: bound(5), to: bound(2), err: interp.ErrIndexOutOfRange},
	} {
		n := int32(hot)
		if tt.err != nil {
			n = 12
		}
		row := runTest{name: "array.slice of " + tt.name, program: sliced(tt.elem, tt.refs, uint64(n), tt.from, tt.to), err: tt.err, exits: []string{"bridge"}}
		if tt.err == nil {
			row.values = []types.Value{types.I32(n * tt.count)}
		}
		rows = append(rows, row)
	}
	return rows
}

func returnedCell() *program.Program {

	// f(a) sums a cast to i64 over 200 steps and returns a, which the
	// caller compares with the cell it passed.
	f := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeAny()}})
	f.Locals(types.TypeI32(), types.TypeI64())
	loop, done := f.Label(), f.Label()
	f.Bind(loop)
	f.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 200).Emit(instr.I32_GE_S).BrIf(done)
	f.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, 0).Emit(instr.I64_ADD).Emit(instr.LOCAL_SET, 2)
	f.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(loop)
	f.Bind(done).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
	b := instr.NewBuilder()
	b.Emit(instr.I64_CONST, 1<<60|5).Emit(instr.LOCAL_SET, 0)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.LOCAL_GET, 0).Emit(instr.REF_EQ)
	code, err := b.Assemble()
	must(err)

	// The entry guard refuses the cell, so the first native run deopts and
	// the next compile leaves a unpromoted.
	return program.New(code,
		program.WithConstants(f.MustBuild()),
		program.WithLocals(types.TypeAny()),
		program.WithTypes(types.TypeI64()))
}

func wideReturn() *program.Program {
	fnBuilder := instr.NewBuilder()
	fnBuilder.Emit(instr.LOCAL_GET, 0).Emit(instr.I64_CONST, 50).Emit(instr.I64_SHL).Emit(instr.RETURN)
	fnCode, err := fnBuilder.Assemble()
	must(err)
	fn := &types.Function{
		Typ:  &types.FunctionType{Params: []types.Type{types.TypeI64()}, Returns: []types.Type{types.TypeI64()}},
		Code: instr.Marshal(fnCode),
	}
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(1000)).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.I64_CONST, 1).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.I64_CONST, 1).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(fn))
}

func wideRecursion() *program.Program {
	fnBuilder := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI64()}, Returns: []types.Type{types.TypeI64()}})
	small := fnBuilder.Label()
	fnBuilder.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I64_CONST, 2), instr.MustNew(instr.I64_LT_S)).BrIf(small)
	fnBuilder.Append(
		instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I64_CONST, 1), instr.MustNew(instr.I64_SUB), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
		instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I64_CONST, 2), instr.MustNew(instr.I64_SUB), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
		instr.MustNew(instr.I64_ADD), instr.MustNew(instr.RETURN),
	)
	fnBuilder.Bind(small).Append(
		instr.MustNew(instr.LOCAL_GET, 0),
		instr.MustNew(instr.I64_CONST, 1), instr.MustNew(instr.I64_CONST, 50), instr.MustNew(instr.I64_SHL), instr.MustNew(instr.I64_ADD),
		instr.MustNew(instr.RETURN),
	)
	fn := fnBuilder.MustBuild()
	b := instr.NewBuilder()
	b.Emit(instr.I64_CONST, uint64(20)).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithConstants(fn))
}

func wideArgumentPassed() *program.Program {
	fn := wideArgFunction()
	b := instr.NewBuilder()
	for range 4 {
		b.Emit(instr.I64_CONST, 1).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
	}
	b.Emit(instr.I64_CONST, 1).Emit(instr.I64_CONST, 50).Emit(instr.I64_SHL).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithConstants(fn))
}

func wideRegisterArgument() *program.Program {
	inner := wideArgFunction()
	outerBuilder := instr.NewBuilder()
	loop, done := outerBuilder.Label(), outerBuilder.Label()
	outerBuilder.Bind(loop)
	outerBuilder.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 4).Emit(instr.I32_GE_S).BrIf(done)
	outerBuilder.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	outerBuilder.Br(loop)
	outerBuilder.Bind(done)
	outerBuilder.Emit(instr.LOCAL_GET, 0).Emit(instr.I64_CONST, 1).Emit(instr.I64_CONST, 50).Emit(instr.I64_SHL).Emit(instr.I64_ADD)
	outerBuilder.Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.RETURN)
	outerCode, err := outerBuilder.Assemble()
	if err != nil {
		panic(err)
	}
	outer := &types.Function{
		Typ:    &types.FunctionType{Params: []types.Type{types.TypeI64()}, Returns: []types.Type{types.TypeI64()}},
		Locals: []types.Type{types.TypeI32()},
		Code:   instr.Marshal(outerCode),
	}
	b := instr.NewBuilder()
	for index := range 4 {
		b.Emit(instr.I64_CONST, 1).Emit(instr.CONST_GET, uint64(index/2)).Emit(instr.CALL).Emit(instr.DROP)
	}
	b.Emit(instr.I64_CONST, 1).Emit(instr.CONST_GET, 1).Emit(instr.CALL)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithConstants(inner, outer))
}

func wideFromLoop() *program.Program {
	fnBuilder := instr.NewBuilder()
	loop, done := fnBuilder.Label(), fnBuilder.Label()
	fnBuilder.Bind(loop)
	fnBuilder.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_GE_S).BrIf(done)
	fnBuilder.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
	fnBuilder.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	fnBuilder.Br(loop)
	fnBuilder.Bind(done)
	fnBuilder.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_TO_I64_S)
	fnBuilder.Emit(instr.I64_CONST, 1).Emit(instr.I64_CONST, 50).Emit(instr.I64_SHL).Emit(instr.I64_ADD)
	fnBuilder.Emit(instr.RETURN)
	fnCode, err := fnBuilder.Assemble()
	must(err)
	fn := &types.Function{
		Typ:    &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI64()}},
		Locals: []types.Type{types.TypeI32(), types.TypeI32()},
		Code:   instr.Marshal(fnCode),
	}
	b := instr.NewBuilder()
	b.Emit(instr.I32_CONST, hot).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithConstants(fn))
}

func narrowAccumulator() *program.Program {
	fn := wideArgFunction()
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Emit(instr.I64_CONST, 0).Emit(instr.LOCAL_SET, 0)
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, hot).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.I64_CONST, 5).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I64_XOR).Emit(instr.LOCAL_SET, 0)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 0)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI64(), types.TypeI32()), program.WithConstants(fn))
}

func fnvAccumulator() *program.Program {
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Emit(instr.I64_CONST, uint64(0x1234567)).Emit(instr.LOCAL_SET, 0)
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, uint64(hot)).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 0)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_TO_I64_U).Emit(instr.I64_XOR)
	b.Emit(instr.I64_CONST, 1099511628211).Emit(instr.I64_MUL)
	b.Emit(instr.LOCAL_SET, 0)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 0)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI64(), types.TypeI32()))
}

func wideStoreEachIteration() *program.Program {
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(hot)).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.I64_CONST, 1).Emit(instr.I64_CONST, 50).Emit(instr.I64_SHL)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_TO_I64_S).Emit(instr.I64_ADD)
	b.Emit(instr.GLOBAL_SET, 0)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.GLOBAL_GET, 0)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32()), program.WithGlobals(types.TypeI64()))
}

func calleeAcrossBoxing() *program.Program {
	b := instr.NewBuilder()
	b.Emit(instr.I32_CONST, 1).Emit(instr.RETURN)
	code, err := b.Assemble()
	must(err)
	callee := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeI64()}, Returns: []types.Type{types.TypeI32()}}, Code: instr.Marshal(code)}
	b = instr.NewBuilder()
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I64_CONST, 50).Emit(instr.I64_SHL).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.RETURN)
	code, err = b.Assemble()
	must(err)
	caller := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeI64()}, Returns: []types.Type{types.TypeI32()}}, Code: instr.Marshal(code)}
	b = instr.NewBuilder()
	warm, warmed := b.Label(), b.Label()
	b.Bind(warm)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, hot).Emit(instr.I32_GE_S).BrIf(warmed)
	b.Emit(instr.I64_CONST, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(warm)
	b.Bind(warmed).Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0)
	loop, done := b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, hot).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.I64_CONST, 0).Emit(instr.CONST_GET, 1).Emit(instr.CALL).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done)
	b.Emit(instr.I64_CONST, 1).Emit(instr.CONST_GET, 1).Emit(instr.CALL)
	b.Emit(instr.I64_CONST, 1).Emit(instr.CONST_GET, 1).Emit(instr.CALL).Emit(instr.I32_ADD)
	code, err = b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(callee, caller))
}

func zeroedLocals() *program.Program {
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, hot).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	for range zeroTypes {
		b.Emit(instr.DROP)
	}
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(zeroFunction()))
}

func wideModuleLocal() *program.Program {
	b := instr.NewBuilder()
	b.Emit(instr.I64_CONST, 1<<60).Emit(instr.LOCAL_SET, 0)
	for range 20 {
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 3).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	}
	b.Emit(instr.LOCAL_GET, 0)
	code, err := b.Assemble()
	must(err)

	return program.New(code, program.WithLocals(types.TypeI64(), types.TypeI32()))
}

func zeroedModule() *program.Program {
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, hot).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done)
	for j := range zeroTypes {
		b.Emit(instr.LOCAL_GET, uint64(j+1))
	}
	for j := range zeroTypes {
		b.Emit(instr.GLOBAL_GET, uint64(j))
	}
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(append([]types.Type{types.TypeI32()}, zeroTypes...)...), program.WithGlobals(zeroTypes...))
}

func defaultNullFields() *program.Program {
	const n = hot
	// Local 1 counts the iterations whose default any field is no f64 and
	// whose default ref field is null.
	typ := types.NewStructType(types.NewStructField(types.TypeAny()), types.NewStructField(types.NewStructType(types.NewStructField(types.TypeI32()))))
	b := instr.NewBuilder()
	loop, done, next := b.Label(), b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, n).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.STRUCT_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 2)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 0).Emit(instr.STRUCT_GET).Emit(instr.REF_TEST, 1).BrIf(next)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.STRUCT_GET).Emit(instr.REF_IS_NULL).Emit(instr.I32_EQZ).BrIf(next)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Bind(next)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32(), typ), program.WithTypes(typ, types.TypeF64()))
}

func nullTests() *program.Program {
	const n = hot
	// Locals 2 to 8 are any slots holding null, i32 0, i64 0, f64 0.0, an
	// f64 NaN, a string, and a struct; local 1 counts the null tests that
	// answer true, one per iteration.
	typ := types.NewStructType(types.NewStructField(types.TypeI32()))
	b := instr.NewBuilder()
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 3)
	b.Emit(instr.I64_CONST, 0).Emit(instr.LOCAL_SET, 4)
	b.Emit(instr.F64_CONST, 0).Emit(instr.LOCAL_SET, 5)
	b.Emit(instr.F64_CONST, math.Float64bits(math.NaN())).Emit(instr.LOCAL_SET, 6)
	b.Emit(instr.CONST_GET, 0).Emit(instr.LOCAL_SET, 7)
	b.Emit(instr.STRUCT_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 8)
	loop, done := b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, n).Emit(instr.I32_GE_S).BrIf(done)
	for slot := uint64(2); slot <= 8; slot++ {
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, slot).Emit(instr.REF_IS_NULL).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	}
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	must(err)
	dyn := types.TypeAny()
	return program.New(code,
		program.WithLocals(types.TypeI32(), types.TypeI32(), dyn, dyn, dyn, dyn, dyn, dyn, dyn),
		program.WithTypes(typ), program.WithConstants(types.String("s")))
}

// structConstants reads a field of a struct literal held in a map literal.
func structConstants() *program.Program {
	structType := types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeString()))
	first := &types.StructLiteral{Typ: structType, Fields: []types.Value{types.I32(10), types.String("ten")}}
	second := &types.StructLiteral{Typ: structType, Fields: []types.Value{types.I32(20), types.String("twenty")}}
	value := &types.MapLiteral{Typ: types.NewMapType(types.TypeI32(), structType), Keys: []types.Value{types.I32(1), types.I32(2)}, Values: []types.Value{first, second}}
	b := program.NewBuilder()
	b.ConstGet(value).Emit(instr.I32_CONST, 2).Emit(instr.MAP_GET).Emit(instr.I32_CONST, 0).Emit(instr.STRUCT_GET)
	return b.MustBuild()
}

// nestedConstants reads an element of an array literal of array literals.
func nestedConstants() *program.Program {
	typ := types.NewArrayType(types.TypeI32())
	value := &types.ArrayLiteral{Typ: types.NewArrayType(typ), Elems: []types.Value{
		&types.ArrayLiteral{Typ: typ, Elems: []types.Value{types.I32(1), types.I32(2)}},
		&types.ArrayLiteral{Typ: typ, Elems: []types.Value{types.I32(3), types.I32(4)}},
	}}
	b := program.NewBuilder()
	b.ConstGet(value).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_GET).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET)
	return b.MustBuild()
}

// repeatedKeys leaves the first key, the length and the last value of a map
// literal that names a key twice.
func repeatedKeys() *program.Program {
	typ := types.NewMapType(types.TypeString(), types.TypeI32())
	b := program.NewBuilder()
	literal := b.Const(&types.MapLiteral{Typ: typ, Keys: []types.Value{types.String("a"), types.String("b"), types.String("a")}, Values: []types.Value{types.I32(1), types.I32(2), types.I32(3)}})
	b.Type(typ)
	b.Type(types.NewArrayType(types.TypeString()))
	b.Tag(keysTag)
	keys := b.Const(keysOf(typ))
	b.Emit(instr.CONST_GET, uint64(literal)).Emit(instr.CONST_GET, uint64(keys)).Emit(instr.CALL).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET)
	b.Emit(instr.CONST_GET, uint64(literal)).Emit(instr.MAP_LEN)
	b.Emit(instr.CONST_GET, uint64(literal)).ConstGet(types.String("a")).Emit(instr.MAP_GET)
	return b.MustBuild()
}

// equalValues reads a map literal that names a key twice with equal values.
func equalValues() *program.Program {
	b := program.NewBuilder()
	b.ConstGet(&types.MapLiteral{Typ: types.NewMapType(types.TypeI32(), types.TypeString()), Keys: []types.Value{types.I32(1), types.I32(1)}, Values: []types.Value{types.String("same"), types.String("same")}}).
		Emit(instr.I32_CONST, 1).Emit(instr.MAP_GET)
	return b.MustBuild()
}

// calledFromArray calls a function an array literal holds.
func calledFromArray() *program.Program {
	typ := &types.FunctionType{Returns: []types.Type{types.TypeI32()}}
	fn := types.NewFunctionBuilder(typ).Emit(instr.I32_CONST, 7).Emit(instr.RETURN).MustBuild()
	b := program.NewBuilder()
	b.ConstGet(&types.ArrayLiteral{Typ: types.NewArrayType(typ), Elems: []types.Value{fn}}).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET).Emit(instr.CALL)
	return b.MustBuild()
}

// sharedConstant writes 9 through the reference write leaves and reads it back
// through the one read leaves.
func sharedConstant(constants []types.Value, write, read []instr.Instruction) *program.Program {
	code := slices.Concat(write,
		[]instr.Instruction{instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_CONST, 9), instr.MustNew(instr.ARRAY_SET)},
		read,
		[]instr.Instruction{instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET)})
	return program.New(code, program.WithConstants(constants...))
}

// sharedConstants are the rows of sharedConstant.
func sharedConstants() []runTest {
	typ := types.NewArrayType(types.TypeI32())
	shared := newArray(nil, typ, types.BoxI32(1))
	typed := types.TypedArray[int32]{1}
	first, second := []instr.Instruction{instr.MustNew(instr.CONST_GET, 0)}, []instr.Instruction{instr.MustNew(instr.CONST_GET, 1)}
	at := func(index uint64) []instr.Instruction {
		return []instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.I32_CONST, index), instr.MustNew(instr.ARRAY_GET)}
	}
	var rows []runTest
	for _, tt := range []struct {
		name        string
		constants   []types.Value
		write, read []instr.Instruction
		exits       []string
		threaded    bool
	}{
		{"two constants", []types.Value{shared, shared}, first, second, []string{"bridge", "deopt"}, false},
		{"a literal nested twice", []types.Value{&types.ArrayLiteral{Typ: types.NewArrayType(typ), Elems: []types.Value{shared, shared}}}, at(0), at(1), nil, true},
		{"a typed array named twice", []types.Value{typed, typed}, first, second, nil, false},
	} {
		rows = append(rows, runTest{name: tt.name + " share one mutable value", program: sharedConstant(tt.constants, tt.write, tt.read), values: []types.Value{types.I32(9)}, exits: tt.exits, threaded: tt.threaded})
	}
	return rows
}

// boxedAdds sums base+i for i in [0, hot) into an any accumulator through an
// add(any, any) that traps on a raw word; the callee is read from a parameter
// when dynamic.
func boxedAdds(base int64, dynamic bool) *program.Program {
	anys := &types.FunctionType{Params: []types.Type{types.TypeAny(), types.TypeAny()}, Returns: []types.Type{types.TypeAny()}}
	add := types.NewFunctionBuilder(anys)
	over, miss := add.Label(), add.Label()
	add.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_TEST, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.REF_TEST, 0).Emit(instr.I32_AND).Emit(instr.I32_EQZ).BrIf(miss)
	add.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.REF_CAST, 0).Emit(instr.I64_ADD_OVF_S).BrIf(over).Emit(instr.RETURN)
	add.Bind(over).Emit(instr.DROP)
	add.Bind(miss).Emit(instr.UNREACHABLE)

	build := func(base int64, dynamic bool) *types.Function {
		params := []types.Type{types.TypeI64()}
		if dynamic {
			params = append(params, anys)
		}
		r := types.NewFunctionBuilder(&types.FunctionType{Params: params, Returns: []types.Type{types.TypeAny()}})
		r.Locals(types.TypeI64(), types.TypeAny(), types.TypeAny())
		i, acc, tmp := uint64(len(params)), uint64(len(params)+1), uint64(len(params)+2)
		loop, done := r.Label(), r.Label()
		r.Emit(instr.I64_CONST, 0).Emit(instr.LOCAL_SET, acc)
		r.Bind(loop)
		r.Emit(instr.LOCAL_GET, i).Emit(instr.LOCAL_GET, 0).Emit(instr.I64_GE_S).BrIf(done)
		r.Emit(instr.LOCAL_GET, i).Emit(instr.I64_CONST, uint64(base)).Emit(instr.I64_ADD).Emit(instr.LOCAL_SET, tmp)
		r.Emit(instr.LOCAL_GET, acc).Emit(instr.LOCAL_GET, tmp)
		if dynamic {
			r.Emit(instr.LOCAL_GET, 1)
		} else {
			r.Emit(instr.CONST_GET, 0)
		}
		r.Emit(instr.CALL).Emit(instr.LOCAL_SET, acc)
		r.Emit(instr.LOCAL_GET, i).Emit(instr.I64_CONST, 1).Emit(instr.I64_ADD).Emit(instr.LOCAL_SET, i).Br(loop)
		r.Bind(done).Emit(instr.LOCAL_GET, acc).Emit(instr.RETURN)
		return r.MustBuild()
	}
	b := instr.NewBuilder()
	b.Emit(instr.I64_CONST, hot)
	if dynamic {
		b.Emit(instr.CONST_GET, 0)
	}
	b.Emit(instr.CONST_GET, 1).Emit(instr.CALL)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithConstants(add.MustBuild(), build(base, dynamic)), program.WithTypes(types.TypeI64()))
}

// boxedAddRows are the rows of boxedAdds.
func boxedAddRows() []runTest {
	var rows []runTest
	for _, base := range []int64{0, 1 << 50, -(1 << 50)} {
		for _, dynamic := range []bool{false, true} {
			name := fmt.Sprintf("any locals from %d pass to an any parameter boxed", base)
			if dynamic {
				name += " through a parameter"
			}
			row := runTest{name: name, program: boxedAdds(base, dynamic), values: []types.Value{types.I64(hot*base + hot*(hot-1)/2)}}
			if base != 0 {
				// A wide sum is boxed, and the callee it boxes for is called.
				row.exits = []string{"call", "box"}
			}
			rows = append(rows, row)
		}
	}
	return rows
}

// sharedKindRows count, over 500 steps, the results of a bitwise operation or
// add stored to an any local whose kind is what the operands share: an i32 when
// they differ or for an add.
func sharedKindRows() []runTest {
	const steps = 500
	count := func(op instr.Opcode, result uint64) *types.Function {
		f := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeAny(), types.TypeAny()}, Returns: []types.Type{types.TypeI32()}})
		f.Locals(types.TypeI32(), types.TypeAny(), types.TypeI32())
		loop, done := f.Label(), f.Label()
		f.Bind(loop)
		f.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, steps).Emit(instr.I32_GE_S).BrIf(done)
		f.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, 1).Emit(instr.LOCAL_GET, 1).Emit(instr.REF_CAST, 2).Emit(op).Emit(instr.LOCAL_SET, 3)
		f.Emit(instr.LOCAL_GET, 3).Emit(instr.REF_TEST, result).Emit(instr.LOCAL_GET, 4).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 4)
		f.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2).Br(loop)
		f.Bind(done).Emit(instr.LOCAL_GET, 4).Emit(instr.RETURN)
		return f.MustBuild()
	}
	var rows []runTest
	for _, tt := range []struct {
		name string
		a, b types.Value
	}{
		{"two i8", types.I8(-5), types.I8(3)},
		{"two i1", types.I1(true), types.I1(false)},
		{"i8 and i32", types.I8(-5), types.I32(3)},
		{"i32 and i8", types.I32(3), types.I8(-5)},
		{"i1 and i8", types.I1(true), types.I8(3)},
		{"i8 and i1", types.I8(3), types.I1(true)},
		{"i1 and i32", types.I1(true), types.I32(3)},
		{"i32 and i1", types.I32(3), types.I1(true)},
	} {
		for _, op := range []instr.Opcode{instr.I32_XOR, instr.I32_AND, instr.I32_OR, instr.I32_ADD} {
			result := uint64(0)
			if op != instr.I32_ADD && tt.a.Type().Kind() == tt.b.Type().Kind() {
				result = 1
			}
			b := instr.NewBuilder()
			b.Emit(instr.CONST_GET, 1).Emit(instr.CONST_GET, 2).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
			code, err := b.Assemble()
			must(err)
			rows = append(rows, runTest{
				name:    fmt.Sprintf("%s of %s keeps the kind they share", instr.TypeOf(op).Mnemonic, tt.name),
				program: program.New(code, program.WithConstants(count(op, result), tt.a, tt.b), program.WithTypes(types.TypeI32(), tt.a.Type(), tt.b.Type())),
				values:  []types.Value{types.I32(steps)},
			})
		}
	}
	return rows
}

// scalarThroughAny passes an i64 to a callee that takes and returns any.
func scalarThroughAny() *program.Program {
	id := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeAny()}})
	id.Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 300).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.I64_CONST, 5).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.REF_TEST, 0)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	must(err)
	return program.New(code,
		program.WithLocals(types.TypeI32(), types.TypeI32()),
		program.WithConstants(id.MustBuild()),
		program.WithTypes(types.TypeI64()))
}

// scalarFromAny reads v back from a callee that returns any.
func scalarFromAny(v uint64) *program.Program {
	ret := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeAny()}})
	ret.Emit(instr.I64_CONST, v).Emit(instr.RETURN)
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 300).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.REF_TEST, 0)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	must(err)
	return program.New(code,
		program.WithLocals(types.TypeI32(), types.TypeI32()),
		program.WithConstants(ret.MustBuild()),
		program.WithTypes(types.TypeI64()))
}

// dynamicAnyFib computes fib(15) through calls whose any results stay in any
// locals.
func dynamicAnyFib() *program.Program {
	h := &types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeAny()}}
	fib := types.NewFunctionBuilder(h)
	fib.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CONST_GET, 1).Emit(instr.CALL).Emit(instr.RETURN)
	f := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeAny(), h}, Returns: []types.Type{types.TypeAny()}}).
		Locals(types.TypeAny(), types.TypeAny())
	leaf, miss := f.Label(), f.Label()
	f.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, 0).Emit(instr.I64_CONST, 2).Emit(instr.I64_LT_S).BrIf(leaf)
	f.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, 0).Emit(instr.I64_CONST, 1).Emit(instr.I64_SUB)
	f.Emit(instr.LOCAL_GET, 1).Emit(instr.CALL).Emit(instr.LOCAL_SET, 2)
	f.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, 0).Emit(instr.I64_CONST, 2).Emit(instr.I64_SUB)
	f.Emit(instr.LOCAL_GET, 1).Emit(instr.CALL).Emit(instr.LOCAL_SET, 3)
	f.Emit(instr.LOCAL_GET, 2).Emit(instr.REF_TEST, 0).Emit(instr.LOCAL_GET, 3).Emit(instr.REF_TEST, 0)
	f.Emit(instr.I32_AND).Emit(instr.I32_EQZ).BrIf(miss)
	f.Emit(instr.LOCAL_GET, 2).Emit(instr.REF_CAST, 0).Emit(instr.LOCAL_GET, 3).Emit(instr.REF_CAST, 0).Emit(instr.I64_ADD).Emit(instr.RETURN)
	f.Bind(leaf).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
	f.Bind(miss).Emit(instr.UNREACHABLE)
	return program.New(
		[]instr.Instruction{instr.MustNew(instr.I64_CONST, 15), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
		program.WithConstants(fib.MustBuild(), f.MustBuild()),
		program.WithTypes(types.TypeI64()))
}

// mapOps sets, deletes, gets and looks up i32 elements under space keys of key's
// kind, in a map built for capacity entries.
func mapOps(key types.Type, shift, space uint64, capacity int) *program.Program {
	return mapProgram(types.NewMapType(key, types.TypeI32()), capacity, mapPasses, nil, nil, mapBody(mapKey{key, shift}, space, identity, identity))
}

// mapElements is mapOps over i32 keys with elements of elem, which in and out
// convert from and to i32.
func mapElements(elem types.Type, capacity int, in, out func(b *instr.Builder)) *program.Program {
	return mapProgram(types.NewMapType(types.TypeI32(), elem), capacity, 3000, nil, nil, mapBody(mapKey{types.TypeI32(), 0}, 61, in, out))
}

// nanKeys sets, deletes and gets a NaN key of a float map.
func nanKeys(key types.Type, nan func(b *instr.Builder)) *program.Program {
	return mapProgram(types.NewMapType(key, types.TypeI32()), 4096, 3000, nil, nil, func(b *instr.Builder) {
		b.Emit(instr.LOCAL_GET, 0)
		nan(b)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.MAP_SET)
		b.Emit(instr.LOCAL_GET, 0)
		nan(b)
		b.Emit(instr.MAP_DELETE)
		b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 0)
		nan(b)
		b.Emit(instr.MAP_GET).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
	})
}

// stringKeys maps strings of 1 to 20 bytes, each key having two refs of equal
// content: a literal and one string.concat built from two halves.
func stringKeys(capacity int) *program.Program {
	const space = 31
	strs := types.NewArrayType(types.TypeString())
	var constants []types.Value
	for i := range space {
		text := strings.Repeat("k", i%20) + strconv.Itoa(i)
		constants = append(constants, types.String(text), types.String(text[:len(text)/2]), types.String(text[len(text)/2:]))
	}
	key := func(array uint64, mul uint64) func(b *instr.Builder) {
		return func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, array).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, mul).Emit(instr.I32_MUL).Emit(instr.I32_CONST, space).Emit(instr.I32_REM_S).Emit(instr.ARRAY_GET)
		}
	}
	typ := types.NewMapType(types.TypeString(), types.TypeI32())
	prog := mapProgramFrom(typ, func(b *instr.Builder) {
		b.Emit(instr.I32_CONST, uint64(capacity)).Emit(instr.MAP_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 0)
		for i := range space {
			b.Emit(instr.CONST_GET, uint64(3*i))
		}
		b.Emit(instr.I32_CONST, space).Emit(instr.ARRAY_NEW, 1).Emit(instr.LOCAL_SET, 3)
		for i := range space {
			b.Emit(instr.CONST_GET, uint64(3*i+1)).Emit(instr.CONST_GET, uint64(3*i+2)).Emit(instr.STRING_CONCAT)
		}
		b.Emit(instr.I32_CONST, space).Emit(instr.ARRAY_NEW, 1).Emit(instr.LOCAL_SET, 4)
	}, 3000, constants, []types.Type{strs, strs}, func(b *instr.Builder) {
		skip, hit, next := b.Label(), b.Label(), b.Label()
		b.Emit(instr.LOCAL_GET, 0)
		key(3, 37)(b)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.MAP_SET)

		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 3).Emit(instr.I32_REM_S).BrIf(skip)
		b.Emit(instr.LOCAL_GET, 0)
		key(4, 5)(b)
		b.Emit(instr.MAP_DELETE)
		b.Bind(skip)

		b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 0)
		key(4, 11)(b)
		b.Emit(instr.MAP_GET).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)

		b.Emit(instr.LOCAL_GET, 0)
		key(3, 13)(b)
		b.Emit(instr.MAP_LOOKUP).BrIf(hit)
		b.Emit(instr.DROP).Br(next)
		b.Bind(hit)
		b.Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_GET, 2).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
		b.Bind(next)
	}, strs)
	return prog
}

// builtKeys stores literal string keys and probes them with keys built at run
// time, and the reverse, in a map with keys of key.
func builtKeys(key types.Type, capacity int) *program.Program {
	lengths := []int{1, 3, 8, 17, 20}
	var constants []types.Value
	for i, n := range lengths {
		text := strings.Repeat("k", n-1) + strconv.Itoa(i)[:1]
		constants = append(constants, types.String(text), types.String(text[:len(text)/2]), types.String(text[len(text)/2:]))
	}
	body := func(b *instr.Builder) {
		built := func(j int) {
			b.Emit(instr.CONST_GET, uint64(3*j+1)).Emit(instr.CONST_GET, uint64(3*j+2)).Emit(instr.STRING_CONCAT)
		}
		for j := range lengths {
			skip, hit, next := b.Label(), b.Label(), b.Label()
			// A literal key stored is probed through the built key.
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, uint64(3*j)).Emit(instr.LOCAL_GET, 1).Emit(instr.MAP_SET)
			b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 0)
			built(j)
			b.Emit(instr.MAP_GET).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
			// A built key stored is probed through the literal.
			b.Emit(instr.LOCAL_GET, 0)
			built(j)
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 2).Emit(instr.I32_ADD).Emit(instr.MAP_SET)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, uint64(3*j)).Emit(instr.MAP_LOOKUP).BrIf(hit)
			b.Emit(instr.DROP).Br(next)
			b.Bind(hit)
			b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
			b.Bind(next)
			// Every third iteration leaves the literal deleted.
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 3).Emit(instr.I32_REM_S).BrIf(skip)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, uint64(3*j)).Emit(instr.MAP_DELETE)
			b.Bind(skip)
		}
	}
	return mapProgram(types.NewMapType(key, types.TypeI32()), capacity, 3000, constants, nil, body)
}

// anyKeys maps keys of every kind through any: strings held by two refs,
// integers also set through an i32 operand, both zeros, a float and two structs.
func anyKeys(capacity int) *program.Program {
	const space = 20
	const count = 2*space + 3
	anys := types.NewArrayType(types.TypeAny())
	shape := types.NewStructType(types.NewStructField(types.TypeI32()))
	var constants []types.Value
	for i := range space {
		text := strings.Repeat("k", i%12) + strconv.Itoa(i)
		constants = append(constants, types.String(text), types.String(text[:len(text)/2]), types.String(text[len(text)/2:]))
	}
	key := func(array uint64, mul uint64) func(b *instr.Builder) {
		return func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, array).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, mul).Emit(instr.I32_MUL).Emit(instr.I32_CONST, count).Emit(instr.I32_REM_S).Emit(instr.ARRAY_GET)
		}
	}
	typ := types.NewMapType(types.TypeAny(), types.TypeI32())
	prog := mapProgramFrom(typ, func(b *instr.Builder) {
		b.Emit(instr.I32_CONST, uint64(capacity)).Emit(instr.MAP_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 0)
		for i := range space {
			b.Emit(instr.CONST_GET, uint64(3*i))
		}
		for i := range space {
			b.Emit(instr.I32_CONST, uint64(i))
		}
		b.Emit(instr.F64_CONST, 1<<63).Emit(instr.F64_CONST, math.Float64bits(1.5)).Emit(instr.STRUCT_NEW_DEFAULT, 2)
		b.Emit(instr.I32_CONST, count).Emit(instr.ARRAY_NEW, 1).Emit(instr.LOCAL_SET, 3)
		for i := range space {
			b.Emit(instr.CONST_GET, uint64(3*i+1)).Emit(instr.CONST_GET, uint64(3*i+2)).Emit(instr.STRING_CONCAT)
		}
		for i := range space {
			b.Emit(instr.I32_CONST, uint64(i))
		}
		b.Emit(instr.F64_CONST, 0).Emit(instr.F64_CONST, math.Float64bits(1.5)).Emit(instr.STRUCT_NEW_DEFAULT, 2)
		b.Emit(instr.I32_CONST, count).Emit(instr.ARRAY_NEW, 1).Emit(instr.LOCAL_SET, 4)
	}, 3000, constants, []types.Type{anys, anys}, func(b *instr.Builder) {
		skip, hit, next := b.Label(), b.Label(), b.Label()
		b.Emit(instr.LOCAL_GET, 0)
		key(3, 37)(b)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.MAP_SET)

		b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 5).Emit(instr.I32_REM_S).Emit(instr.LOCAL_GET, 1).Emit(instr.MAP_SET)

		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 3).Emit(instr.I32_REM_S).BrIf(skip)
		b.Emit(instr.LOCAL_GET, 0)
		key(4, 5)(b)
		b.Emit(instr.MAP_DELETE)
		b.Bind(skip)

		b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 0)
		key(4, 11)(b)
		b.Emit(instr.MAP_GET).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)

		b.Emit(instr.LOCAL_GET, 0)
		key(3, 13)(b)
		b.Emit(instr.MAP_LOOKUP).BrIf(hit)
		b.Emit(instr.DROP).Br(next)
		b.Bind(hit)
		b.Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_GET, 2).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
		b.Bind(next)
	}, anys, shape)
	return prog
}

// wideKeyedAny reads a scalar any element under a wide i64 key.
func wideKeyedAny() *program.Program {
	typ := types.NewMapType(types.TypeI64(), types.TypeAny())
	prog := mapProgramFrom(typ, func(b *instr.Builder) {
		b.Emit(instr.I32_CONST, 8).Emit(instr.MAP_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 0)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I64_CONST, 1<<60).Emit(instr.I64_CONST, 5).Emit(instr.MAP_SET)
	}, 300, nil, []types.Type{types.TypeAny()}, func(b *instr.Builder) {
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I64_CONST, 1<<60).Emit(instr.MAP_GET).Emit(instr.LOCAL_SET, 3)
		b.Emit(instr.LOCAL_GET, 3).Emit(instr.REF_TEST, 1).Emit(instr.LOCAL_GET, 2).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
	}, types.TypeI64())
	return prog
}

// keyOrder rebuilds a map with deletes and overwrites in one function and
// leaves its keys.
func keyOrder(key types.Type) *program.Program {
	mapType := types.NewMapType(key, types.TypeI32())
	fn := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{mapType}, Returns: []types.Type{mapType}})
	fn.Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_CLEAR)
	for _, k := range []uint64{3, 1, 2} {
		fn.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, k).Emit(instr.I32_CONST, k).Emit(instr.MAP_SET)
	}
	fn.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 3).Emit(instr.MAP_DELETE)
	fn.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 3).Emit(instr.I32_CONST, 30).Emit(instr.MAP_SET)
	fn.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 10).Emit(instr.MAP_SET)
	fn.Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)

	b := program.NewBuilder()
	b.Locals(mapType, types.TypeI32())
	call := b.Const(fn.MustBuild())
	keys := b.Const(keysOf(mapType))
	b.Type(mapType)
	b.Type(types.NewArrayType(key))
	b.Tag(keysTag)
	loop, done := b.Label(), b.Label()
	b.Emit(instr.I32_CONST, 0).Emit(instr.MAP_NEW_DEFAULT, uint64(b.Type(mapType))).Emit(instr.LOCAL_SET, 0)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 300).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, uint64(call)).Emit(instr.CALL).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(loop)
	b.Bind(done)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, uint64(call)).Emit(instr.CALL).Emit(instr.CONST_GET, uint64(keys)).Emit(instr.CALL)
	prog := b.MustBuild()
	return prog
}

// mapRefs stores, replaces, deletes and reads ref elements of elem.
func mapRefs(elem types.Type, capacity int) *program.Program {
	typ := types.NewMapType(types.TypeI32(), elem)
	key := mapKey{types.TypeI32(), 0}
	prog := mapProgram(typ, capacity, 3000, []types.Value{types.String("a"), types.String("bb")}, []types.Type{elem}, func(b *instr.Builder) {
		skip, hit, next := b.Label(), b.Label(), b.Label()
		b.Emit(instr.LOCAL_GET, 0)
		key.emit(b, 37, 61)
		b.Emit(instr.CONST_GET, 0).Emit(instr.CONST_GET, 1).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 2).Emit(instr.I32_REM_S).Emit(instr.SELECT)
		b.Emit(instr.MAP_SET)

		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 3).Emit(instr.I32_REM_S).BrIf(skip)
		b.Emit(instr.LOCAL_GET, 0)
		key.emit(b, 5, 61)
		b.Emit(instr.MAP_DELETE)
		b.Bind(skip)

		b.Emit(instr.LOCAL_GET, 0)
		key.emit(b, 11, 61)
		b.Emit(instr.MAP_GET).Emit(instr.LOCAL_SET, 3)

		b.Emit(instr.LOCAL_GET, 0)
		key.emit(b, 13, 61)
		b.Emit(instr.MAP_LOOKUP).BrIf(hit)
		b.Emit(instr.DROP).Br(next)
		b.Bind(hit)
		b.Emit(instr.LOCAL_SET, 3).Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
		b.Bind(next)
	})
	return prog
}

// otherMap runs map operations declared for key on a constant of another map
// type.
func otherMap(key types.Type, actual types.Value) *program.Program {
	return mapProgramFrom(types.NewMapType(key, types.TypeI32()), func(b *instr.Builder) {
		b.Emit(instr.CONST_GET, 0).Emit(instr.LOCAL_SET, 0)
	}, 3000, []types.Value{actual}, nil, mapBody(mapKey{key, 0}, 61, identity, identity))
}

// splitMap holds one map[i32]string in two locals, the second declared
// map[i32]i32, and sets through both.
func splitMap() *program.Program {
	strMap := types.NewMapType(types.TypeI32(), types.TypeString())
	intMap := types.NewMapType(types.TypeI32(), types.TypeI32())
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Emit(instr.CONST_GET, 0).Emit(instr.LOCAL_SET, 0)
	b.Emit(instr.CONST_GET, 0).Emit(instr.LOCAL_SET, 3)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 2000).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 7).Emit(instr.I32_REM_S)
	b.Emit(instr.CONST_GET, 1).Emit(instr.CONST_GET, 2).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 2).Emit(instr.I32_REM_S).Emit(instr.SELECT).Emit(instr.MAP_SET)
	b.Emit(instr.LOCAL_GET, 3).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 7).Emit(instr.I32_REM_S).Emit(instr.LOCAL_GET, 1).Emit(instr.MAP_SET)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(loop)
	b.Bind(done)
	b.Emit(instr.LOCAL_GET, 3).Emit(instr.MAP_LEN)
	code, err := b.Assemble()
	must(err)
	prog := program.New(code,
		program.WithLocals(strMap, types.TypeI32(), types.TypeI32(), intMap),
		program.WithTypes(strMap, intMap),
		program.WithConstants(types.NewMap(nil, strMap, 0), types.String("a"), types.String("bb")))
	return prog
}

// walkedMap walks a map while a call deletes the key just produced and inserts
// one above 1000, and leaves the sum of the original keys.
func walkedMap() *program.Program {
	typ := types.NewMapType(types.TypeI32(), types.TypeI32())
	mutate := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{typ, types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
	mutate.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.MAP_SET)
	mutate.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1000).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.I32_CONST, 1).Emit(instr.MAP_SET)
	mutate.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.MAP_DELETE)
	mutate.Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_LEN).Emit(instr.RETURN)

	// The module fills a small map, walks it, and calls mutate on each key
	// below 1000 it produces: the key just produced is deleted and a key above
	// 1000 inserted, which the walk may or may not produce. The sum of the
	// original keys does not depend on that.
	b := instr.NewBuilder()
	fill, fillDone, walk, next, walked := b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
	b.Emit(instr.I32_CONST, 0).Emit(instr.MAP_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 0)
	b.Bind(fill)
	b.Emit(instr.LOCAL_GET, 3).Emit(instr.I32_CONST, 60).Emit(instr.I32_GE_S).BrIf(fillDone)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 3).Emit(instr.I32_CONST, 3).Emit(instr.I32_MUL).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_GET, 3).Emit(instr.MAP_SET)
	b.Emit(instr.LOCAL_GET, 3).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 3).Br(fill)
	b.Bind(fillDone)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_ITER, 0).Emit(instr.LOCAL_SET, 1)
	b.Bind(walk)
	b.Emit(instr.LOCAL_GET, 1).Resume([]uint64{0}, next).Br(walked)
	b.Bind(next)
	b.Emit(instr.LOCAL_SET, 1).Emit(instr.LOCAL_SET, 4)
	b.Emit(instr.LOCAL_GET, 4).Emit(instr.I32_CONST, 1000).Emit(instr.I32_GE_S).BrIf(walk)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 4).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 4).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
	b.Br(walk)
	b.Bind(walked)
	b.Emit(instr.LOCAL_GET, 2)
	code, err := b.Assemble()
	must(err)
	return program.New(code,
		program.WithLocals(typ, types.NewContinuationType(&types.FunctionType{}), types.TypeI32(), types.TypeI32(), types.TypeI32()),
		program.WithTypes(typ),
		program.WithTags(&types.Tag{Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}),
		program.WithConstants(mutate.MustBuild()))
}

// i8Bitwise returns op of two i8 locals that hold i32 words as any and tests
// it against i8.
func i8Bitwise(op instr.Opcode) *program.Program {
	f := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeAny()}})
	f.Locals(types.TypeI8(), types.TypeI8())
	f.Emit(instr.I32_CONST, 1).Emit(instr.LOCAL_SET, 0).Emit(instr.I32_CONST, 2).Emit(instr.LOCAL_SET, 1)
	f.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(op).Emit(instr.RETURN)
	b := instr.NewBuilder()
	b.Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.REF_TEST, 0)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithConstants(f.MustBuild()), program.WithTypes(types.TypeI8()))
}

// doubleRefTest counts two ref.test of an any local holding an i64 beside an
// i64 accumulator.
func doubleRefTest() *program.Program {
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Emit(instr.I64_CONST, 5).Emit(instr.LOCAL_SET, 0)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, castLoops).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_TEST, 3).Emit(instr.LOCAL_GET, 0).Emit(instr.REF_TEST, 3).Emit(instr.I32_ADD)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
	b.Emit(instr.LOCAL_GET, 3).Emit(instr.I64_CONST, 1).Emit(instr.I64_ADD).Emit(instr.LOCAL_SET, 3)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 2)
	code, err := b.Assemble()
	must(err)
	return program.New(code,
		program.WithLocals(types.TypeAny(), types.TypeI32(), types.TypeI32(), types.TypeI64()),
		program.WithTypes(castScalars...))
}

// refTestBackEdge takes the miss edge of a ref.test branch back to the loop head.
func refTestBackEdge() *program.Program {
	b := instr.NewBuilder()
	start, back, more, cast := b.Label(), b.Label(), b.Label(), b.Label()
	b.Br(start)
	b.Bind(back).Emit(instr.DROP)
	b.Bind(start)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, castLoops).Emit(instr.I32_LT_S).BrIf(more)
	b.Emit(instr.I64_CONST, 0).Br(cast)
	b.Bind(more).Emit(instr.LOCAL_GET, 0)
	b.Bind(cast)
	castOrBranch(b, 3, back)
	b.Emit(instr.DROP).Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeAny(), types.TypeI32()), program.WithTypes(castScalars...))
}

// castTurnsMiss casts an i64 local that holds an f64 near the end of its loop.
func castTurnsMiss() *program.Program {
	b := instr.NewBuilder()
	loop, done, keep := b.Label(), b.Label(), b.Label()
	b.Emit(instr.I64_CONST, 1<<60).Emit(instr.LOCAL_SET, 0)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, castLoops).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, castLoops-100).Emit(instr.I32_NE).BrIf(keep)
	b.Emit(instr.F64_CONST, uint64(math.Float64bits(2.5))).Emit(instr.LOCAL_SET, 0)
	b.Bind(keep)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, 3).Emit(instr.LOCAL_GET, 2).Emit(instr.I64_ADD).Emit(instr.LOCAL_SET, 2)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeAny(), types.TypeI32(), types.TypeI64()), program.WithTypes(castScalars...))
}

// castTurnsDrop casts an f64 local that holds an i32 near the end of its loop.
func castTurnsDrop() *program.Program {
	b := instr.NewBuilder()
	loop, done, keep := b.Label(), b.Label(), b.Label()
	b.Emit(instr.F64_CONST, uint64(math.Float64bits(2.5))).Emit(instr.LOCAL_SET, 0)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, castLoops).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, castLoops-100).Emit(instr.I32_NE).BrIf(keep)
	b.Emit(instr.I32_CONST, 7).Emit(instr.LOCAL_SET, 0)
	b.Bind(keep)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, 5).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeAny(), types.TypeI32()), program.WithTypes(castScalars...))
}

// castMiss casts a local that holds a hit of miss's target, then miss.
func castMiss(miss castCase) *program.Program {
	var hit castCase
	for _, c := range castCases {
		if c.hit && c.target == miss.target && (c.load == nil || c.value == nil) {
			hit = c
			break
		}
	}
	var constants []types.Value
	put := func(b *instr.Builder, c castCase) {
		if c.load != nil {
			c.load(b)
			return
		}
		b.Emit(instr.CONST_GET, uint64(len(constants)))
		constants = append(constants, c.value)
	}
	b := instr.NewBuilder()
	loop, done, keep := b.Label(), b.Label(), b.Label()
	put(b, hit)
	b.Emit(instr.LOCAL_SET, 0)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, castLoops).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, castLoops-100).Emit(instr.I32_NE).BrIf(keep)
	put(b, miss)
	b.Emit(instr.LOCAL_SET, 0)
	b.Bind(keep)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, 6).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeAny(), types.TypeI32()), program.WithTypes(append(append([]types.Type(nil), castScalars...), miss.target)...), program.WithConstants(constants...))
}

// castRows tests, branches on and casts each castCases operand. Native code
// leaves a case it cannot decide to the interpreter with a bridge.
func castRows() []runTest {
	var rows []runTest
	for _, c := range castCases {
		var exits []string
		if c.serve {
			exits = []string{"bridge"}
		}
		tested, branched := int32(0), int32(99*castLoops)
		if c.hit {
			tested, branched = castLoops, castLoops
		}
		rows = append(rows,
			runTest{name: "ref.test of " + c.name, program: castProgramOf(c, func(b *instr.Builder) {
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_TEST, 6)
			}), values: []types.Value{types.I32(tested)}, exits: exits},
			runTest{name: "a type test branch of " + c.name, program: castProgramOf(c, func(b *instr.Builder) {
				miss, join := b.Label(), b.Label()
				b.Emit(instr.LOCAL_GET, 0)
				castOrBranch(b, 6, miss)
				b.Emit(instr.DROP).Emit(instr.I32_CONST, 1).Br(join)
				b.Bind(miss).Emit(instr.DROP).Emit(instr.I32_CONST, 99).Bind(join)
			}), values: []types.Value{types.I32(branched)}, exits: exits})
		if c.hit {
			rows = append(rows, runTest{name: "ref.cast of " + c.name, program: castProgramOf(c, func(b *instr.Builder) {
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, 6).Emit(instr.DROP).Emit(instr.I32_CONST, 1)
			}), values: []types.Value{types.I32(castLoops)}, exits: exits})
		}
		c.target = types.TypeAny()
		rows = append(rows,
			runTest{name: "ref.test of " + c.name + " against any", program: castProgramOf(c, func(b *instr.Builder) {
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_TEST, 6)
			}), values: []types.Value{types.I32(castLoops)}},
			runTest{name: "a cast branch of " + c.name + " against any", program: castProgramOf(c, func(b *instr.Builder) {
				miss, join := b.Label(), b.Label()
				b.Emit(instr.LOCAL_GET, 0)
				castOrBranch(b, 6, miss)
				b.Emit(instr.REF_CAST, 6).Emit(instr.DROP).Emit(instr.I32_CONST, 1).Br(join)
				b.Bind(miss).Emit(instr.DROP).Emit(instr.I32_CONST, 99).Bind(join)
			}), values: []types.Value{types.I32(castLoops)}})
	}
	return rows
}

// castMissRows casts, for each miss of a constant or a loaded operand, a local
// that holds a hit until the loop's last hundred passes.
func castMissRows() []runTest {
	var rows []runTest
	for _, c := range castCases {
		if c.hit || c.load != nil && c.value != nil {
			continue
		}
		exits := []string{"deopt"}
		if c.serve {
			exits = []string{"bridge"}
		}
		rows = append(rows, runTest{name: "ref.cast fails on " + c.name, program: castMiss(c), err: interp.ErrTypeMismatch, exits: exits})
	}
	return rows
}

// ownedCast branches on a type test of an operand a select keeps owned and
// casts it on a hit.
func ownedCast(load func(b *instr.Builder), value types.Value) *program.Program {
	return castProgram(load, value, func(b *instr.Builder) {
		miss, join := b.Label(), b.Label()
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.SELECT)
		castOrBranch(b, 3, miss)
		fold(b, 3, 3)
		b.Br(join)
		b.Bind(miss).Emit(instr.DROP).Emit(instr.I32_CONST, 99).Bind(join)
	})
}

// checkedFold folds the wrapped result of c (an i64 as its low half plus three
// times its high half) and its overflow flag as checkedProgram's loop does.
func checkedFold(c checkedCase) int32 {
	bits := uint(32)
	if c.wide {
		bits = 64
	}
	unsigned := c.unsigned
	modulus := new(big.Int).Lsh(big.NewInt(1), bits)
	x, y := big.NewInt(c.x), big.NewInt(c.y)
	if unsigned {
		x, y = x.Mod(x, modulus), y.Mod(y, modulus)
	}
	exact := new(big.Int)
	switch c.arithmetic {
	case 0:
		exact.Add(x, y)
	case 1:
		exact.Sub(x, y)
	default:
		exact.Mul(x, y)
	}
	low, high := new(big.Int), new(big.Int).Lsh(big.NewInt(1), bits-1)
	low.Neg(high)
	if unsigned {
		low, high = big.NewInt(0), modulus
	}
	overflow := exact.Cmp(high) >= 0 || exact.Cmp(low) < 0
	wrapped := new(big.Int).And(exact, new(big.Int).Sub(modulus, big.NewInt(1))).Uint64()
	var fold, hits int32
	for range checkedPasses {
		fold += int32(uint32(wrapped))
		if c.wide {
			fold += 3 * int32(uint32(wrapped>>32))
		}
		if overflow {
			hits++
			fold += 7
		}
	}
	return fold + 31*hits
}

// checkedProgram runs every case as a loop of its own and leaves their folds in
// an array.
func checkedProgram(cases []checkedCase) *program.Program {
	results := types.NewArrayType(types.TypeI32())
	b := instr.NewBuilder()
	b.Emit(instr.I32_CONST, uint64(len(cases))).Emit(instr.ARRAY_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 6)
	for index, c := range cases {
		loop, done, hit, skip := b.Label(), b.Label(), b.Label(), b.Label()
		constant, operand := instr.I32_CONST, i32operand(int32(c.x))
		other := i32operand(int32(c.y))
		if c.wide {
			constant, operand, other = instr.I64_CONST, i64operand(c.x), i64operand(c.y)
		}
		b.Emit(constant, operand).Emit(instr.LOCAL_SET, 4).Emit(constant, other).Emit(instr.LOCAL_SET, 5)
		for _, local := range []uint64{0, 1, 2} {
			b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, local)
		}
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, checkedPasses).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 4).Emit(instr.LOCAL_GET, 5).Emit(c.op).Emit(instr.LOCAL_SET, 3)
		if c.wide {
			b.Emit(instr.DUP).Emit(instr.I64_TO_I32).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
			b.Emit(instr.I64_CONST, 32).Emit(instr.I64_SHR_S).Emit(instr.I64_TO_I32).Emit(instr.I32_CONST, 3).Emit(instr.I32_MUL)
		}
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		b.Emit(instr.LOCAL_GET, 3).Emit(instr.I32_CONST, 7).Emit(instr.I32_MUL).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		b.Emit(instr.LOCAL_GET, 3).BrIf(hit).Br(skip)
		b.Bind(hit)
		b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
		b.Bind(skip)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
		b.Bind(done)
		b.Emit(instr.LOCAL_GET, 6).Emit(instr.I32_CONST, uint64(index))
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 31).Emit(instr.I32_MUL).Emit(instr.I32_ADD).Emit(instr.ARRAY_SET)
	}
	b.Emit(instr.LOCAL_GET, 6)
	code, err := b.Assemble()
	must(err)
	operandType := types.TypeI32()
	if cases[0].wide {
		operandType = types.TypeI64()
	}
	return program.New(code, program.WithTypes(results),
		program.WithLocals(types.TypeI32(), types.TypeI32(), types.TypeI32(), types.TypeI32(), operandType, operandType, results))
}

// checkedRows applies each overflow-checked operator to every pair of its edge
// values.
func checkedRows() []runTest {
	var out []runTest
	for _, wide := range []bool{false, true} {
		lo, hi := int64(math.MinInt32), int64(math.MaxInt32)
		ops := []instr.Opcode{
			instr.I32_ADD_OVF_S, instr.I32_ADD_OVF_U, instr.I32_SUB_OVF_S, instr.I32_SUB_OVF_U, instr.I32_MUL_OVF_S, instr.I32_MUL_OVF_U,
		}
		if wide {
			lo, hi = math.MinInt64, math.MaxInt64
			ops = []instr.Opcode{
				instr.I64_ADD_OVF_S, instr.I64_ADD_OVF_U, instr.I64_SUB_OVF_S, instr.I64_SUB_OVF_U, instr.I64_MUL_OVF_S, instr.I64_MUL_OVF_U,
			}
		}
		// -1 is the largest unsigned value and lo the smallest sign-set one.
		edges := []int64{0, 1, -1, 2, lo, hi, lo | 1}
		if wide {
			edges = append(edges, 1<<32, 1<<32-1, -(1 << 32), 1<<31, 3037000500)
		} else {
			edges = append(edges, 65536, 65535, 46341, -46341)
		}
		// ops lists add, sub, mul, each signed then unsigned.
		for index, op := range ops {
			var cases []checkedCase
			for _, x := range edges {
				for _, y := range edges {
					cases = append(cases, checkedCase{
						name: fmt.Sprintf("%s %d %d", instr.TypeOf(op).Mnemonic, x, y), op: op,
						arithmetic: index / 2, unsigned: index%2 == 1, wide: wide, x: x, y: y,
					})
				}
			}
			for chunk := range slices.Chunk(cases, checkedChunk) {
				want := make(types.TypedArray[int32], len(chunk))
				for i, c := range chunk {
					want[i] = checkedFold(c)
				}
				out = append(out, runTest{name: fmt.Sprintf("%s folds from %d %d", instr.TypeOf(op).Mnemonic, chunk[0].x, chunk[0].y), program: checkedProgram(chunk), values: []types.Value{want}})
			}
		}
	}
	return out
}

// comparedRows apply each string relation to every stringPairs pair, built at
// run time so equal contents sit behind different refs, and ref.eq and ref.ne
// to constants and nulls, where equal string constants are one ref.
func comparedRows() []runTest {
	holds := map[instr.Opcode]func(x, y string) bool{
		instr.STRING_EQ: func(x, y string) bool { return x == y },
		instr.STRING_NE: func(x, y string) bool { return x != y },
		instr.STRING_LT: func(x, y string) bool { return x < y },
		instr.STRING_GT: func(x, y string) bool { return x > y },
		instr.STRING_LE: func(x, y string) bool { return x <= y },
		instr.STRING_GE: func(x, y string) bool { return x >= y },
	}
	hits := func(holds []bool) []types.Value {
		want := make(types.TypedArray[int32], len(holds))
		for i, ok := range holds {
			if ok {
				want[i] = comparePasses
			}
		}
		return []types.Value{want}
	}
	var rows []runTest
	for _, op := range []instr.Opcode{instr.STRING_EQ, instr.STRING_NE, instr.STRING_LT, instr.STRING_GT, instr.STRING_LE, instr.STRING_GE} {
		var constants []types.Value
		var want []bool
		for _, c := range stringPairs {
			constants = append(constants, types.String(c[0]), types.String(c[1]))
			want = append(want, holds[op](c[0], c[1]))
		}
		load := func(b *instr.Builder, i int, x, y uint64) {
			for j, local := range []uint64{x, y} {
				b.Emit(instr.CONST_GET, uint64(2*i+j)).Emit(instr.STRING_ENCODE_UTF32).Emit(instr.STRING_NEW_UTF32).Emit(instr.LOCAL_SET, local)
			}
		}
		rows = append(rows, runTest{name: instr.TypeOf(op).Mnemonic + " orders strings behind different refs", program: compareProgram(types.TypeString(), constants, len(want), load, op), values: hits(want)})
	}
	null := func(b *instr.Builder) { b.Emit(instr.REF_NULL) }
	first := func(b *instr.Builder) { b.Emit(instr.CONST_GET, 0) }
	second := func(b *instr.Builder) { b.Emit(instr.CONST_GET, 1) }
	pairs := []struct {
		x, y  func(b *instr.Builder)
		equal bool
	}{{first, first, true}, {first, second, true}, {null, null, true}, {null, first, false}, {first, null, false}}
	for _, op := range []instr.Opcode{instr.REF_EQ, instr.REF_NE} {
		var want []bool
		for _, p := range pairs {
			want = append(want, p.equal == (op == instr.REF_EQ))
		}
		load := func(b *instr.Builder, i int, x, y uint64) {
			pairs[i].x(b)
			b.Emit(instr.LOCAL_SET, x)
			pairs[i].y(b)
			b.Emit(instr.LOCAL_SET, y)
		}
		rows = append(rows, runTest{name: instr.TypeOf(op).Mnemonic + " tells refs and nulls apart", program: compareProgram(types.TypeAny(), []types.Value{types.String("same"), types.String("same")}, len(want), load, op), values: hits(want)})
	}
	return rows
}

// compareProgram loads every pair into locals of its own ahead of the first
// loop, so no loop builds anything, then counts in a loop per pair how often op
// holds and leaves the counts.
func compareProgram(operand types.Type, constants []types.Value, size int, load func(b *instr.Builder, i int, x, y uint64), op instr.Opcode) *program.Program {
	b := instr.NewBuilder()
	b.Emit(instr.I32_CONST, uint64(size)).Emit(instr.ARRAY_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 4)
	locals := []types.Type{operand, operand, types.TypeI32(), types.TypeI32(), types.NewArrayType(types.TypeI32())}
	for i := range size {
		load(b, i, uint64(5+2*i), uint64(6+2*i))
		locals = append(locals, operand, operand)
	}
	for i := range size {
		loop, done, hit, skip := b.Label(), b.Label(), b.Label(), b.Label()
		b.Emit(instr.LOCAL_GET, uint64(5+2*i)).Emit(instr.LOCAL_SET, 0).Emit(instr.LOCAL_GET, uint64(6+2*i)).Emit(instr.LOCAL_SET, 1)
		for _, local := range []uint64{2, 3} {
			b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, local)
		}
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, comparePasses).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(op).BrIf(hit).Br(skip)
		b.Bind(hit)
		b.Emit(instr.LOCAL_GET, 3).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 3)
		b.Bind(skip)
		b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2).Br(loop)
		b.Bind(done)
		b.Emit(instr.LOCAL_GET, 4).Emit(instr.I32_CONST, uint64(i)).Emit(instr.LOCAL_GET, 3).Emit(instr.ARRAY_SET)
	}
	b.Emit(instr.LOCAL_GET, 4)
	code, err := b.Assemble()
	must(err)
	counts := types.NewArrayType(types.TypeI32())
	return program.New(code, program.WithTypes(counts), program.WithConstants(constants...), program.WithLocals(locals...))
}

// immediateEdges folds every add, sub and relation of operands on both sides of
// each immediate-range edge with a constant, which is the first operand when
// first is set.
func immediateEdges(first bool) *program.Program {
	const limit = 21
	ops32 := []instr.Opcode{
		instr.I32_ADD, instr.I32_SUB, instr.I32_EQ, instr.I32_NE,
		instr.I32_LT_S, instr.I32_GT_S, instr.I32_LE_S, instr.I32_GE_S,
		instr.I32_LT_U, instr.I32_GT_U, instr.I32_LE_U, instr.I32_GE_U,
	}
	ops64 := []instr.Opcode{
		instr.I64_ADD, instr.I64_SUB, instr.I64_EQ, instr.I64_NE,
		instr.I64_LT_S, instr.I64_GT_S, instr.I64_LE_S, instr.I64_GE_S,
		instr.I64_LT_U, instr.I64_GT_U, instr.I64_LE_U, instr.I64_GE_U,
	}
	edges := []int64{0, 1, -1, 4095, 4096, -4095, -4096, math.MinInt32, math.MaxInt32}
	wide := append([]int64{1 << 32, 1<<32 - 1, math.MinInt64, math.MaxInt64}, edges...)
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, limit).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 7).Emit(instr.I32_REM_S).Emit(instr.I32_CONST, 3).Emit(instr.I32_SUB)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 7).Emit(instr.I32_DIV_S).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB).Emit(instr.I32_CONST, 4096).Emit(instr.I32_MUL)
	b.Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 0x80000000).Emit(instr.I32_XOR).Emit(instr.LOCAL_SET, 3)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_TO_I64_S).Emit(instr.LOCAL_SET, 4)
	b.Emit(instr.LOCAL_GET, 3).Emit(instr.I32_TO_I64_S).Emit(instr.LOCAL_SET, 5)
	operand := func(c int64, x int, wide bool, op instr.Opcode) {
		push := func() {
			if wide {
				b.Emit(instr.I64_CONST, uint64(c))
			} else {
				b.Emit(instr.I32_CONST, uint64(uint32(c)))
			}
		}
		if first {
			push()
		}
		b.Emit(instr.LOCAL_GET, uint64(x))
		if !first {
			push()
		}
		b.Emit(op)
	}
	fold := func() {
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 31).Emit(instr.I32_MUL).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	}
	for _, op := range ops32 {
		for _, c := range edges {
			for _, x := range []int{2, 3} {
				operand(c, x, false, op)
				fold()
			}
		}
	}
	for _, op := range ops64 {
		for _, c := range wide {
			for _, x := range []int{4, 5} {
				operand(c, x, true, op)
				if op == instr.I64_ADD || op == instr.I64_SUB {
					b.Emit(instr.DUP).Emit(instr.I64_TO_I32)
					fold()
					b.Emit(instr.I64_CONST, 32).Emit(instr.I64_SHR_S).Emit(instr.I64_TO_I32)
				}
				fold()
			}
		}
	}
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(
		types.TypeI32(), types.TypeI32(), types.TypeI32(), types.TypeI32(), types.TypeI64(), types.TypeI64()))
}

// boxed is the exits of a run whose result is v: an i64 outside the inline
// range leaves native code boxed.
func boxed(v types.Value) []string {
	if n, ok := v.(types.I64); ok && (n < -castInlineLimit || n >= castInlineLimit) {
		return []string{"box"}
	}
	return nil
}

// primitive calls op on args in a function 1000 times, then runs end, whose
// call applies op once more and leaves the result.
func primitive(op instr.Opcode, end func(b *instr.Builder, call func()), args ...types.Value) *program.Program {
	params := make([]types.Type, len(args))
	for i, arg := range args {
		params[i] = arg.Type()
	}
	fb := types.NewFunctionBuilder(&types.FunctionType{Params: params, Returns: params[:1]})
	for i := range params {
		fb.Append(instr.MustNew(instr.LOCAL_GET, uint64(i)))
	}
	fn := fb.Append(instr.MustNew(op), instr.MustNew(instr.RETURN)).MustBuild()
	b := instr.NewBuilder()
	call := func() {
		for _, arg := range args {
			switch v := arg.(type) {
			case types.I32:
				b.Emit(instr.I32_CONST, uint64(uint32(v)))
			case types.I64:
				b.Emit(instr.I64_CONST, uint64(v))
			case types.F32:
				b.Emit(instr.F32_CONST, uint64(math.Float32bits(float32(v))))
			case types.F64:
				b.Emit(instr.F64_CONST, math.Float64bits(float64(v)))
			}
		}
		b.Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	}
	loop, done := b.Label(), b.Label()
	b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1000).Emit(instr.I32_GE_S).BrIf(done)
	call()
	b.Emit(instr.DROP).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
	b.Bind(done)
	end(b, call)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(fn))
}

// primitiveRows applies each primitive operator to its edge values.
func primitiveRows() []runTest {
	var rows []runTest
	row := func(want types.Value, op instr.Opcode, args ...types.Value) {
		rows = append(rows, runTest{name: fmt.Sprintf("%s of %v", instr.TypeOf(op).Mnemonic, args), program: primitive(op, func(_ *instr.Builder, call func()) { call() }, args...), values: []types.Value{want}, exits: boxed(want)})
	}
	for _, x := range []int32{0, -1, math.MinInt32} {
		row(types.I32(bits.LeadingZeros32(uint32(x))), instr.I32_CLZ, types.I32(x))
		row(types.I32(bits.TrailingZeros32(uint32(x))), instr.I32_CTZ, types.I32(x))
	}
	for _, x := range []int32{0, -1, 0x55555555} {
		row(types.I32(bits.OnesCount32(uint32(x))), instr.I32_POPCNT, types.I32(x))
	}
	for _, n := range []int32{4, -1, 37} {
		row(types.I32(bits.RotateLeft32(0x12345678, int(n))), instr.I32_ROTL, types.I32(0x12345678), types.I32(n))
		row(types.I32(bits.RotateLeft32(0x12345678, -int(n))), instr.I32_ROTR, types.I32(0x12345678), types.I32(n))
	}
	for _, x := range []int64{0, -1, 1 << 47} {
		row(types.I64(bits.LeadingZeros64(uint64(x))), instr.I64_CLZ, types.I64(x))
		row(types.I64(bits.TrailingZeros64(uint64(x))), instr.I64_CTZ, types.I64(x))
	}
	for _, x := range []int64{0, -1, 0x555555555555} {
		row(types.I64(bits.OnesCount64(uint64(x))), instr.I64_POPCNT, types.I64(x))
	}
	const word = 0x123456789ABC
	for _, n := range []int64{4, -1, 69} {
		row(types.I64(bits.RotateLeft64(word, int(n))), instr.I64_ROTL, types.I64(word), types.I64(n))
		row(types.I64(bits.RotateLeft64(word, -int(n))), instr.I64_ROTR, types.I64(word), types.I64(n))
	}
	negative32, negative := types.F32(math.Copysign(0, -1)), types.F64(math.Copysign(0, -1))
	row(types.F32(-1.5), instr.F32_COPYSIGN, types.F32(1.5), types.F32(-1))
	row(negative32, instr.F32_COPYSIGN, types.F32(0), negative32)
	row(types.F64(-1.5), instr.F64_COPYSIGN, types.F64(1.5), types.F64(-1))
	row(negative, instr.F64_COPYSIGN, types.F64(0), negative)
	rows = append(rows, runTest{name: "f32.copysign gives a NaN the sign", program: primitive(instr.F32_COPYSIGN, func(b *instr.Builder, call func()) {
		call()
		call()
		b.Emit(instr.F32_NE)
		call()
		b.Emit(instr.I32_REINTERPRET_F32).Emit(instr.I32_CONST, 31).Emit(instr.I32_SHR_U)
	}, types.F32(math.NaN()), types.F32(-1)), values: []types.Value{types.I32(1), types.I1(true)}})
	rows = append(rows, runTest{name: "f64.copysign gives a NaN the sign", program: primitive(instr.F64_COPYSIGN, func(b *instr.Builder, call func()) {
		// The payload is unspecified: state that it is a NaN and its sign.
		call()
		call()
		b.Emit(instr.F64_NE)
		call()
		b.Emit(instr.I64_REINTERPRET_F64).Emit(instr.I64_CONST, 63).Emit(instr.I64_SHR_U)
	}, types.F64(math.NaN()), types.F64(-1)), values: []types.Value{types.I64(1), types.I1(true)}})
	// rem takes the sign of the dividend, mod of the divisor. Both call out.
	for _, x := range []float64{5.5, -5.5} {
		rem, mod := math.Mod(x, 2), x-2*math.Floor(x/2)
		row(types.F32(rem), instr.F32_REM, types.F32(x), types.F32(2))
		row(types.F32(mod), instr.F32_MOD, types.F32(x), types.F32(2))
		row(types.F64(rem), instr.F64_REM, types.F64(x), types.F64(2))
		row(types.F64(mod), instr.F64_MOD, types.F64(x), types.F64(2))
		for i := len(rows) - 4; i < len(rows); i++ {
			rows[i].exits = []string{"bridge"}
		}
	}
	return rows
}

// loaderRows read the operands a fused handler loads from locals, captures
// and globals.
func loaderRows() []runTest {
	upvalI32Const := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
		Captures(types.TypeI32()).Append(
		instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.I32_CONST, i32operand(3)), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN),
	).MustBuild()
	upvalI64Const := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI64()}}).
		Captures(types.TypeI64()).Append(
		instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.I64_CONST, i64operand(3)), instr.MustNew(instr.I64_ADD), instr.MustNew(instr.RETURN),
	).MustBuild()
	upvalF32Const := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeF32()}}).
		Captures(types.TypeF32()).Append(
		instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(3))), instr.MustNew(instr.F32_ADD), instr.MustNew(instr.RETURN),
	).MustBuild()
	upvalF64Const := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeF64()}}).
		Captures(types.TypeF64()).Append(
		instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.F64_CONST, math.Float64bits(3)), instr.MustNew(instr.F64_ADD), instr.MustNew(instr.RETURN),
	).MustBuild()
	upvalLocal := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
		Captures(types.TypeI32()).Locals(types.TypeI32()).Append(
		instr.MustNew(instr.I32_CONST, i32operand(3)), instr.MustNew(instr.LOCAL_SET, 0),
		instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN),
	).MustBuild()
	globalUpval := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI64()}}).
		Captures(types.TypeI64()).Append(
		instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.I64_ADD), instr.MustNew(instr.RETURN),
	).MustBuild()
	upvalPair := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
		Captures(types.TypeI32(), types.TypeI32()).Append(
		instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.UPVAL_GET, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN),
	).MustBuild()

	return []runTest{
		{
			name: "loads local and local i64",
			program: program.New([]instr.Instruction{
				instr.MustNew(instr.I64_CONST, i64operand(5)), instr.MustNew(instr.LOCAL_SET, 0),
				instr.MustNew(instr.I64_CONST, i64operand(3)), instr.MustNew(instr.LOCAL_SET, 1),
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I64_ADD),
			}, program.WithLocals(types.TypeI64(), types.TypeI64())),
			values: []types.Value{types.I64(8)},
		},
		{
			name: "loads local and local f32",
			program: program.New([]instr.Instruction{
				instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(5))), instr.MustNew(instr.LOCAL_SET, 0),
				instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(3))), instr.MustNew(instr.LOCAL_SET, 1),
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.F32_ADD),
			}, program.WithLocals(types.TypeF32(), types.TypeF32())),
			values: []types.Value{types.F32(8)},
		},
		{
			name: "loads local and local f64",
			program: program.New([]instr.Instruction{
				instr.MustNew(instr.F64_CONST, math.Float64bits(5)), instr.MustNew(instr.LOCAL_SET, 0),
				instr.MustNew(instr.F64_CONST, math.Float64bits(3)), instr.MustNew(instr.LOCAL_SET, 1),
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.F64_ADD),
			}, program.WithLocals(types.TypeF64(), types.TypeF64())),
			values: []types.Value{types.F64(8)},
		},
		{
			name:  "loads upval and i32 constant",
			exits: []string{"bridge"},
			program: program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, i32operand(5)), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CLOSURE_NEW), instr.MustNew(instr.CALL),
			}, program.WithConstants(upvalI32Const)),
			values: []types.Value{types.I32(8)},
		},
		{
			name:  "loads upval and i64 constant",
			exits: []string{"bridge"},
			program: program.New([]instr.Instruction{
				instr.MustNew(instr.I64_CONST, i64operand(5)), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CLOSURE_NEW), instr.MustNew(instr.CALL),
			}, program.WithConstants(upvalI64Const)),
			values: []types.Value{types.I64(8)},
		},
		{
			name:  "loads upval and f32 constant",
			exits: []string{"bridge"},
			program: program.New([]instr.Instruction{
				instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(5))), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CLOSURE_NEW), instr.MustNew(instr.CALL),
			}, program.WithConstants(upvalF32Const)),
			values: []types.Value{types.F32(8)},
		},
		{
			name:  "loads upval and f64 constant",
			exits: []string{"bridge"},
			program: program.New([]instr.Instruction{
				instr.MustNew(instr.F64_CONST, math.Float64bits(5)), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CLOSURE_NEW), instr.MustNew(instr.CALL),
			}, program.WithConstants(upvalF64Const)),
			values: []types.Value{types.F64(8)},
		},
		{
			name:  "loads upval and local",
			exits: []string{"bridge"},
			program: program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, i32operand(5)), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CLOSURE_NEW), instr.MustNew(instr.CALL),
			}, program.WithConstants(upvalLocal)),
			values: []types.Value{types.I32(8)},
		},
		{
			name: "loads global and i32 constant",
			program: program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, i32operand(5)), instr.MustNew(instr.GLOBAL_SET, 0),
				instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.I32_CONST, i32operand(3)), instr.MustNew(instr.I32_ADD),
			}, program.WithGlobals(types.TypeI32())),
			values: []types.Value{types.I32(8)},
		},
		{
			name: "loads two globals",
			program: program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, i32operand(5)), instr.MustNew(instr.GLOBAL_SET, 0),
				instr.MustNew(instr.I32_CONST, i32operand(3)), instr.MustNew(instr.GLOBAL_SET, 1),
				instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.GLOBAL_GET, 1), instr.MustNew(instr.I32_ADD),
			}, program.WithGlobals(types.TypeI32(), types.TypeI32())),
			values: []types.Value{types.I32(8)},
		},
		{
			name:  "loads global and upval",
			exits: []string{"bridge"},
			program: program.New([]instr.Instruction{
				instr.MustNew(instr.I64_CONST, i64operand(5)), instr.MustNew(instr.GLOBAL_SET, 0),
				instr.MustNew(instr.I64_CONST, i64operand(3)), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CLOSURE_NEW), instr.MustNew(instr.CALL),
			}, program.WithConstants(globalUpval), program.WithGlobals(types.TypeI64())),
			values: []types.Value{types.I64(8)},
		},
		{
			name:  "loads two upvals",
			exits: []string{"bridge"},
			program: program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, i32operand(5)), instr.MustNew(instr.I32_CONST, i32operand(3)),
				instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CLOSURE_NEW), instr.MustNew(instr.CALL),
			}, program.WithConstants(upvalPair)),
			values: []types.Value{types.I32(8)},
		},
	}
}

// borrowedRows read a wide i64 from a slot twice: the slot keeps its one ref.
func borrowedRows() []runTest {
	huge := int64(1) << 62
	upval := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI64()}}).
		Captures(types.TypeI64()).Append(
		instr.MustNew(instr.I64_CONST, i64operand(1)), instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.I64_ADD), instr.MustNew(instr.DROP),
		instr.MustNew(instr.I64_CONST, i64operand(1)), instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.I64_ADD),
		instr.MustNew(instr.RETURN),
	).MustBuild()

	return []runTest{
		{
			name:  "repeated local reads keep the local reference",
			exits: []string{"box"},
			program: program.New([]instr.Instruction{
				instr.MustNew(instr.I64_CONST, i64operand(huge)), instr.MustNew(instr.LOCAL_SET, 0),
				instr.MustNew(instr.I64_CONST, i64operand(1)), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I64_ADD), instr.MustNew(instr.DROP),
				instr.MustNew(instr.I64_CONST, i64operand(1)), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I64_ADD),
			}, program.WithLocals(types.TypeI64())),
			values: []types.Value{types.I64(huge + 1)},
		},
		{
			name:  "mixed local reads keep the local reference",
			exits: []string{"box"},
			program: program.New([]instr.Instruction{
				instr.MustNew(instr.I64_CONST, i64operand(huge)), instr.MustNew(instr.LOCAL_SET, 0),
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I64_CONST, i64operand(1)), instr.MustNew(instr.I64_ADD), instr.MustNew(instr.DROP),
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I64_ADD),
			}, program.WithLocals(types.TypeI64())),
			values: []types.Value{types.I64(2 * huge)},
		},
		{
			name:  "repeated global reads keep the global reference",
			exits: []string{"box"},
			program: program.New([]instr.Instruction{
				instr.MustNew(instr.I64_CONST, i64operand(huge)), instr.MustNew(instr.GLOBAL_SET, 0),
				instr.MustNew(instr.I64_CONST, i64operand(1)), instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.I64_ADD), instr.MustNew(instr.DROP),
				instr.MustNew(instr.I64_CONST, i64operand(1)), instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.I64_ADD),
			}, program.WithGlobals(types.TypeI64())),
			values: []types.Value{types.I64(huge + 1)},
		},
		{
			name:  "repeated upval reads preserve the captured value",
			exits: []string{"bridge", "box"},
			program: program.New([]instr.Instruction{
				instr.MustNew(instr.I64_CONST, i64operand(huge)),
				instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CLOSURE_NEW), instr.MustNew(instr.CALL),
			}, program.WithConstants(upval)),
			values: []types.Value{types.I64(huge + 1)},
		},
		{
			name:  "paired global reads preserve the global reference",
			exits: []string{"box"},
			program: program.New([]instr.Instruction{
				instr.MustNew(instr.I64_CONST, i64operand(huge)), instr.MustNew(instr.GLOBAL_SET, 0),
				instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.I64_ADD), instr.MustNew(instr.DROP),
				instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.I64_ADD),
			}, program.WithGlobals(types.TypeI64())),
			values: []types.Value{types.I64(2 * huge)},
		},
	}
}

// producerRows return what each producer a RETURN fuses with leaves, through a
// parameter, a global, a capture or a constant.
func producerRows() []runTest {
	wide := uint64(1) << 60 // outside the inline i64 range, so the value lives on the heap
	half := uint64(1) << 47
	ret := instr.MustNew(instr.RETURN)
	call := instr.MustNew(instr.CALL)
	// A row calls a function that returns what its body produces: via names how the body
	// reaches arg, a parameter, a global set first, or a closure capture.
	tests := []struct {
		name    string
		via     string
		typ     types.Type
		arg     instr.Instruction
		body    []instr.Instruction
		consts  []types.Value
		returns []types.Type
		want    []types.Value
		exits   []string
	}{
		{name: "local i32", want: []types.Value{types.I32(7)}, via: "param", typ: types.TypeI32(), arg: instr.MustNew(instr.I32_CONST, 7), body: []instr.Instruction{instr.MustNew(instr.LOCAL_GET, 0), ret}},
		{name: "local i64", exits: []string{"box"}, want: []types.Value{types.I64(1 << 60)}, via: "param", typ: types.TypeI64(), arg: instr.MustNew(instr.I64_CONST, wide), body: []instr.Instruction{instr.MustNew(instr.LOCAL_GET, 0), ret}},
		{name: "local f32", want: []types.Value{types.F32(1.5)}, via: "param", typ: types.TypeF32(), arg: instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(1.5))), body: []instr.Instruction{instr.MustNew(instr.LOCAL_GET, 0), ret}},
		{name: "local f64", want: []types.Value{types.F64(2.5)}, via: "param", typ: types.TypeF64(), arg: instr.MustNew(instr.F64_CONST, math.Float64bits(2.5)), body: []instr.Instruction{instr.MustNew(instr.LOCAL_GET, 0), ret}},
		{name: "local ref", want: []types.Value{types.String("ref")}, via: "param", typ: types.TypeAny(), arg: instr.MustNew(instr.CONST_GET, 1), consts: []types.Value{types.String("ref")}, body: []instr.Instruction{instr.MustNew(instr.LOCAL_GET, 0), ret}},
		{name: "global i32", want: []types.Value{types.I32(9)}, via: "global", typ: types.TypeI32(), arg: instr.MustNew(instr.I32_CONST, 9), body: []instr.Instruction{instr.MustNew(instr.GLOBAL_GET, 0), ret}},
		{name: "global i64", exits: []string{"box"}, want: []types.Value{types.I64(1 << 60)}, via: "global", typ: types.TypeI64(), arg: instr.MustNew(instr.I64_CONST, wide), body: []instr.Instruction{instr.MustNew(instr.GLOBAL_GET, 0), ret}},
		{name: "global ref", want: []types.Value{types.String("ref")}, via: "global", typ: types.TypeAny(), arg: instr.MustNew(instr.CONST_GET, 1), consts: []types.Value{types.String("ref")}, body: []instr.Instruction{instr.MustNew(instr.GLOBAL_GET, 0), ret}},
		{name: "upvalue i32", exits: []string{"bridge"}, want: []types.Value{types.I32(4)}, via: "capture", typ: types.TypeI32(), arg: instr.MustNew(instr.I32_CONST, 4), body: []instr.Instruction{instr.MustNew(instr.UPVAL_GET, 0), ret}},
		{name: "upvalue i64", exits: []string{"bridge", "box"}, want: []types.Value{types.I64(1 << 60)}, via: "capture", typ: types.TypeI64(), arg: instr.MustNew(instr.I64_CONST, wide), body: []instr.Instruction{instr.MustNew(instr.UPVAL_GET, 0), ret}},
		{name: "upvalue ref", exits: []string{"bridge"}, want: []types.Value{types.String("ref")}, via: "capture", typ: types.TypeAny(), arg: instr.MustNew(instr.CONST_GET, 1), consts: []types.Value{types.String("ref")}, body: []instr.Instruction{instr.MustNew(instr.UPVAL_GET, 0), ret}},
		{name: "constant i32", want: []types.Value{types.I32(5)}, typ: types.TypeI32(), consts: []types.Value{types.I32(5)}, body: []instr.Instruction{instr.MustNew(instr.CONST_GET, 1), ret}},
		{name: "constant i64", exits: []string{"box"}, want: []types.Value{types.I64(1 << 60)}, typ: types.TypeI64(), consts: []types.Value{types.I64(1 << 60)}, body: []instr.Instruction{instr.MustNew(instr.CONST_GET, 1), ret}},
		{name: "constant f32", want: []types.Value{types.F32(1.5)}, typ: types.TypeF32(), consts: []types.Value{types.F32(1.5)}, body: []instr.Instruction{instr.MustNew(instr.CONST_GET, 1), ret}},
		{name: "constant f64", want: []types.Value{types.F64(2.5)}, typ: types.TypeF64(), consts: []types.Value{types.F64(2.5)}, body: []instr.Instruction{instr.MustNew(instr.CONST_GET, 1), ret}},
		{name: "immediate i32", want: []types.Value{types.I32(3)}, typ: types.TypeI32(), body: []instr.Instruction{instr.MustNew(instr.I32_CONST, 3), ret}},
		{name: "immediate i64", exits: []string{"box"}, want: []types.Value{types.I64(1 << 60)}, typ: types.TypeI64(), body: []instr.Instruction{instr.MustNew(instr.I64_CONST, wide), ret}},
		{name: "immediate f32", want: []types.Value{types.F32(1.5)}, typ: types.TypeF32(), body: []instr.Instruction{instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(1.5))), ret}},
		{name: "immediate f64", want: []types.Value{types.F64(2.5)}, typ: types.TypeF64(), body: []instr.Instruction{instr.MustNew(instr.F64_CONST, math.Float64bits(2.5)), ret}},
		{name: "i32.add", want: []types.Value{types.I32(12)}, via: "param", typ: types.TypeI32(), arg: instr.MustNew(instr.I32_CONST, 6), body: []instr.Instruction{instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.DUP), instr.MustNew(instr.I32_ADD), ret}},
		{name: "i32.and", want: []types.Value{types.I32(6)}, via: "param", typ: types.TypeI32(), arg: instr.MustNew(instr.I32_CONST, 6), body: []instr.Instruction{instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.DUP), instr.MustNew(instr.I32_AND), ret}},
		{name: "i64.add on the heap", exits: []string{"box"}, want: []types.Value{types.I64(1 << 61)}, via: "param", typ: types.TypeI64(), arg: instr.MustNew(instr.I64_CONST, wide), body: []instr.Instruction{instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.DUP), instr.MustNew(instr.I64_ADD), ret}},
		{name: "i64.add overflowing the inline range", exits: []string{"box"}, want: []types.Value{types.I64(1 << 48)}, via: "param", typ: types.TypeI64(), arg: instr.MustNew(instr.I64_CONST, half), body: []instr.Instruction{instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.DUP), instr.MustNew(instr.I64_ADD), ret}},
		{name: "f32.add", want: []types.Value{types.F32(3)}, via: "param", typ: types.TypeF32(), arg: instr.MustNew(instr.F32_CONST, uint64(math.Float32bits(1.5))), body: []instr.Instruction{instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.DUP), instr.MustNew(instr.F32_ADD), ret}},
		{name: "f64.mul", want: []types.Value{types.F64(2.25)}, via: "param", typ: types.TypeF64(), arg: instr.MustNew(instr.F64_CONST, math.Float64bits(1.5)), body: []instr.Instruction{instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.DUP), instr.MustNew(instr.F64_MUL), ret}},
		{name: "two results", want: []types.Value{types.I32(2), types.I32(2)}, via: "param", typ: types.TypeI32(), returns: []types.Type{types.TypeI32(), types.TypeI32()}, arg: instr.MustNew(instr.I32_CONST, 2), body: []instr.Instruction{instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 0), ret}},
	}
	top := func(code []instr.Instruction, opts ...func(*program.Program)) *program.Program {
		return program.New(code, opts...)
	}
	rows := []runTest{
		{name: "returns from the module", program: top([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), ret}), err: interp.ErrFrameUnderflow, threaded: true},
		{name: "returns a local from the module", program: top([]instr.Instruction{instr.MustNew(instr.LOCAL_GET, 0), ret}, program.WithLocals(types.TypeI32())), err: interp.ErrFrameUnderflow, threaded: true},
	}
	for _, tt := range tests {
		sig := &types.FunctionType{Returns: []types.Type{tt.typ}}
		if tt.returns != nil {
			sig.Returns = tt.returns
		}
		builder := types.NewFunctionBuilder(sig)
		code := []instr.Instruction{}
		opts := []func(*program.Program){}
		switch tt.via {
		case "param":
			sig.Params = []types.Type{tt.typ}
			code = append(code, tt.arg, instr.MustNew(instr.CONST_GET, 0), call)
		case "global":
			opts = append(opts, program.WithGlobals(tt.typ))
			code = append(code, tt.arg, instr.MustNew(instr.GLOBAL_SET, 0), instr.MustNew(instr.CONST_GET, 0), call)
		case "capture":
			builder.Captures(tt.typ)
			code = append(code, tt.arg, instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CLOSURE_NEW), call)
		default:
			code = append(code, instr.MustNew(instr.CONST_GET, 0), call)
		}
		consts := append([]types.Value{builder.Append(tt.body...).MustBuild()}, tt.consts...)
		rows = append(rows, runTest{name: "returns " + tt.name, program: top(code, append(opts, program.WithConstants(consts...))...), values: tt.want, exits: tt.exits})
	}
	return rows
}

// returnAfterLoop returns from the module once a hot loop ends.
func returnAfterLoop() *program.Program {
	b := program.NewBuilder().Locals(types.TypeI32())
	loop, done := b.Label(), b.Label()
	b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, hot).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
	b.Bind(done).Emit(instr.RETURN)
	return b.MustBuild()
}

// orderedKeys is a map of keys given by push, updated and reinserted, whose
// three keys it leaves in order: a reinserted key goes last and an updated one
// keeps its place.
func orderedKeys(key types.Type, push []func(b *program.Builder)) *program.Program {
	mapType := types.NewMapType(key, types.TypeI32())
	b := program.NewBuilder()
	b.Locals(mapType, types.NewArrayType(key))
	typ := b.Type(mapType)
	b.Type(types.NewArrayType(key))
	b.Tag(keysTag)
	keys := b.Const(keysOf(mapType))
	b.Emit(instr.I32_CONST, 0).Emit(instr.MAP_NEW_DEFAULT, uint64(typ)).Emit(instr.LOCAL_SET, 0)
	set := func(at int, value uint64) {
		b.Emit(instr.LOCAL_GET, 0)
		push[at](b)
		b.Emit(instr.I32_CONST, value).Emit(instr.MAP_SET)
	}
	for _, at := range []int{2, 0, 1} {
		set(at, uint64(at+1))
	}
	b.Emit(instr.LOCAL_GET, 0)
	push[2](b)
	b.Emit(instr.MAP_DELETE)
	set(2, 30)
	set(0, 10)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, uint64(keys)).Emit(instr.CALL).Emit(instr.LOCAL_SET, 1)
	for i := range 3 {
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, uint64(i)).Emit(instr.ARRAY_GET)
	}
	return b.MustBuild()
}

// keyOrderRows list the keys of a map of each key kind.
func keyOrderRows() []runTest {
	i32s := []func(b *program.Builder){
		func(b *program.Builder) { b.Emit(instr.I32_CONST, 1) },
		func(b *program.Builder) { b.Emit(instr.I32_CONST, 2) },
		func(b *program.Builder) { b.Emit(instr.I32_CONST, 3) },
	}
	f64s := []func(b *program.Builder){
		func(b *program.Builder) { b.Emit(instr.I32_CONST, 1).Emit(instr.I32_TO_F64_S) },
		func(b *program.Builder) { b.Emit(instr.I32_CONST, 2).Emit(instr.I32_TO_F64_S) },
		func(b *program.Builder) { b.Emit(instr.I32_CONST, 3).Emit(instr.I32_TO_F64_S) },
	}
	strs := []func(b *program.Builder){
		func(b *program.Builder) { b.ConstGet(types.String("one")) },
		func(b *program.Builder) { b.ConstGet(types.String("two")) },
		func(b *program.Builder) { b.ConstGet(types.String("three")) },
	}
	anys := []func(b *program.Builder){i32s[0], strs[1], func(b *program.Builder) { b.Emit(instr.I64_CONST, 1<<50) }}
	return []runTest{
		{name: "keeps i32 keys in insertion order", exits: []string{"bridge", "call"}, program: orderedKeys(types.TypeI32(), i32s), values: []types.Value{types.I32(3), types.I32(2), types.I32(1)}},
		{name: "keeps i8 keys in insertion order", exits: []string{"bridge", "call"}, program: orderedKeys(types.TypeI8(), i32s), values: []types.Value{types.I8(3), types.I8(2), types.I8(1)}},
		{name: "keeps f64 keys in insertion order", exits: []string{"bridge", "call"}, program: orderedKeys(types.TypeF64(), f64s), values: []types.Value{types.F64(3), types.F64(2), types.F64(1)}},
		{name: "keeps string keys in insertion order", exits: []string{"bridge", "call"}, program: orderedKeys(types.TypeString(), strs), values: []types.Value{types.String("three"), types.String("two"), types.String("one")}},
		{name: "keeps any keys in insertion order", exits: []string{"bridge", "call"}, program: orderedKeys(types.TypeAny(), anys), values: []types.Value{types.I64(1 << 50), types.String("two"), types.I32(1)}},
	}
}

// wideAnyKeys reads back the i64 keys of an any map, one inline and one wide.
func wideAnyKeys() *program.Program {
	mapType := types.NewMapType(types.TypeAny(), types.TypeI32())
	b := program.NewBuilder()
	b.Locals(types.NewArrayType(types.TypeAny()))
	b.Emit(instr.I64_CONST, 5).Emit(instr.I32_CONST, 1).Emit(instr.I64_CONST, 1<<50).Emit(instr.I32_CONST, 2).Emit(instr.I32_CONST, 2).Emit(instr.MAP_NEW, uint64(b.Type(mapType)))
	b.Type(types.NewArrayType(types.TypeAny()))
	b.Tag(keysTag)
	b.Emit(instr.CONST_GET, uint64(b.Const(keysOf(mapType)))).Emit(instr.CALL).Emit(instr.LOCAL_SET, 0)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_GET)
	return b.MustBuild()
}

// checkedCasts adds the operands a and b push as i64 behind ref.test branches,
// which unwind the cast operand on a miss.
func checkedCasts(a, b func(b *instr.Builder)) *program.Program {
	c := instr.NewBuilder()
	slowA, slowB, over, done := c.Label(), c.Label(), c.Label(), c.Label()
	a(c)
	b(c)
	c.Emit(instr.SWAP)
	castOrBranch(c, 3, slowA)
	c.Emit(instr.SWAP)
	castOrBranch(c, 3, slowB)
	c.Emit(instr.I64_ADD_OVF_S).BrIf(over)
	c.Emit(instr.I64_TO_I32).Br(done)
	c.Bind(over).Emit(instr.DROP).Emit(instr.I32_CONST, 1).Br(done)
	c.Bind(slowB).Emit(instr.DROP).Emit(instr.DROP).Emit(instr.I32_CONST, 2).Br(done)
	c.Bind(slowA).Emit(instr.DROP).Emit(instr.DROP).Emit(instr.I32_CONST, 3)
	c.Bind(done)
	code, err := c.Assemble()
	must(err)
	return program.New(code, program.WithConstants(types.String("x")), program.WithTypes(castScalars...))
}

// castMissBackEdge takes a cast's miss edge back to the loop head until the
// loop ends on an i64.
func castMissBackEdge() *program.Program {
	b := instr.NewBuilder()
	start, back, more, cast := b.Label(), b.Label(), b.Label(), b.Label()
	b.Br(start)
	b.Bind(back).Emit(instr.DROP)
	b.Bind(start)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, hot).Emit(instr.I32_LT_S).BrIf(more)
	b.Emit(instr.I64_CONST, 0).Br(cast)
	b.Bind(more).Emit(instr.CONST_GET, 0)
	b.Bind(cast)
	castOrBranch(b, 3, back)
	b.Emit(instr.DROP).Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithConstants(types.String("x")), program.WithLocals(types.TypeAny(), types.TypeI32()), program.WithTypes(castScalars...))
}

// castSequenceRows are the shapes of a sum of two casts.
func castSequenceRows() []runTest {
	i64 := func(v uint64) func(b *instr.Builder) {
		return func(b *instr.Builder) { b.Emit(instr.I64_CONST, v) }
	}
	str := func(b *instr.Builder) { b.Emit(instr.CONST_GET, 0) }
	row := func(name string, a, b func(b *instr.Builder), want int32) runTest {
		return runTest{name: "sums two casts with " + name, program: checkedCasts(a, b), values: []types.Value{types.I32(want)}}
	}
	return []runTest{
		row("inline operands", i64(5), i64(7), 12),
		row("heap operands", i64(1<<60|5), i64(1<<59|7), 12),
		row("an overflow", i64(math.MaxInt64), i64(1), 1),
		row("a second operand that misses", i64(5), str, 2),
		row("a first operand that misses", str, i64(7), 3),
		{name: "takes a cast's miss edge back to the loop head", program: castMissBackEdge(), values: []types.Value{types.I32(hot)}},
	}
}

// nanBits returns the bits of ops applied to Inf - Inf, a positive quiet NaN
// in hardware, from a function called in a loop.
func nanBits(ops []instr.Instruction) *program.Program {
	fb := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeF64()}, Returns: []types.Type{types.TypeI64()}})
	fb.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.F64_SUB)).Append(ops...).Append(instr.MustNew(instr.I64_REINTERPRET_F64), instr.MustNew(instr.RETURN))
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 200).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.F64_CONST, math.Float64bits(math.Inf(1))).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	must(err)
	return program.New(code, program.WithConstants(fb.MustBuild()), program.WithLocals(types.TypeI32(), types.TypeI64()))
}

// nanRows state the bits each operator leaves of a NaN.
func nanRows() []runTest {
	// A NaN leaves the call boxed as BoxedNaN, whose sign the sign operators
	// flip; arithmetic on a negated one gives the quiet NaN with its sign, and
	// f32 the quiet f32 NaN.
	const canonical = types.I64(types.BoxedNaN)
	negated := canonical | math.MinInt64
	quieted := types.I64(math.Float64bits(math.NaN())) | math.MinInt64
	single := types.I64(math.Float32bits(float32(math.NaN())))
	f64 := func(v float64) instr.Instruction { return instr.MustNew(instr.F64_CONST, math.Float64bits(v)) }
	neg, f32 := instr.MustNew(instr.F64_NEG), instr.MustNew(instr.I32_REINTERPRET_F32)
	var rows []runTest
	for _, tt := range []struct {
		name string
		bits types.I64
		ops  []instr.Instruction
	}{
		{"nan", canonical, nil},
		{"neg", negated, []instr.Instruction{neg}},
		{"neg neg", canonical, []instr.Instruction{neg, neg}},
		{"neg add", quieted, []instr.Instruction{neg, f64(1), instr.MustNew(instr.F64_ADD)}},
		{"neg mul", quieted, []instr.Instruction{neg, f64(-1), instr.MustNew(instr.F64_MUL)}},
		{"neg sqrt", quieted, []instr.Instruction{neg, instr.MustNew(instr.F64_SQRT)}},
		{"neg nearest", quieted, []instr.Instruction{neg, instr.MustNew(instr.F64_NEAREST)}},
		{"abs neg", negated, []instr.Instruction{instr.MustNew(instr.F64_ABS), neg}},
		{"neg abs", canonical, []instr.Instruction{neg, instr.MustNew(instr.F64_ABS)}},
		{"copysign negative", negated, []instr.Instruction{f64(-1), instr.MustNew(instr.F64_COPYSIGN)}},
		{"neg min", quieted, []instr.Instruction{neg, f64(1), instr.MustNew(instr.F64_MIN)}},
		{"min neg", quieted, []instr.Instruction{f64(1), instr.MustNew(instr.SWAP), neg, instr.MustNew(instr.F64_MIN)}},
		{"neg max", quieted, []instr.Instruction{neg, f64(1), instr.MustNew(instr.F64_MAX)}},
		{"neg to f32", single | 1<<31, []instr.Instruction{neg, instr.MustNew(instr.F64_TO_F32), f32, instr.MustNew(instr.I32_TO_I64_U), instr.MustNew(instr.F64_REINTERPRET_I64)}},
		{"payload to f32", single, []instr.Instruction{instr.MustNew(instr.DROP), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I64_REINTERPRET_F64), instr.MustNew(instr.I64_CONST, 0x0008123456780000), instr.MustNew(instr.I64_OR), instr.MustNew(instr.F64_REINTERPRET_I64), instr.MustNew(instr.F64_TO_F32), f32, instr.MustNew(instr.I32_TO_I64_U), instr.MustNew(instr.F64_REINTERPRET_I64)}},
		{"f32 neg", single | 1<<31, []instr.Instruction{instr.MustNew(instr.F64_TO_F32), instr.MustNew(instr.F32_NEG), f32, instr.MustNew(instr.I32_TO_I64_U), instr.MustNew(instr.F64_REINTERPRET_I64)}},
	} {
		rows = append(rows, runTest{name: "keeps the NaN bits of " + tt.name, program: nanBits(tt.ops), values: []types.Value{tt.bits}, exits: boxed(tt.bits)})
	}
	return rows
}

// churned is what a loop of mapBody's shape leaves over a map keyed by key:
// the elements it reads and finds, times 1000, plus the map's length. A string
// case holds two key arrays, 3 and 4; more is what the body sets besides.
func churned(key func(i, mul, array int) int, more func(m map[int]int32, i int)) int32 {
	m, sum := map[int]int32{}, int32(0)
	for i := range mapPasses {
		m[key(i, 37, 3)] = int32(i)
		if more != nil {
			more(m, i)
		}
		if i%3 == 0 {
			delete(m, key(i, 5, 4))
		}
		sum += m[key(i, 11, 4)]
		if v, ok := m[key(i, 13, 3)]; ok {
			sum += v + 1
		}
	}
	return sum*1000 + int32(len(m))
}

// residues are the keys of an integer or string map over space.
func residues(space int) func(i, mul, array int) int {
	return func(i, mul, _ int) int { return i * mul % space }
}

// signed are float keys, shifted below zero and with a sign that flips with
// each run of space passes, whose two zeros are one key.
func signed(space, shift int) func(i, mul, array int) int {
	return func(i, mul, _ int) int { return (i*mul%space - shift) * (1 - 2*(i/space&1)) }
}

// anyKeyed is the key at i*mul of anyKeys' arrays of 43: each array's last
// element is a struct of its own.
func anyKeyed(i, mul, array int) int {
	if k := i * mul % 43; k < 42 {
		return k
	}
	return 42 + array
}

// alsoByInt is anyKeys' set through an i32 operand, the keys from 20 up.
func alsoByInt(m map[int]int32, i int) { m[20+i%5] = int32(i) }

// refsFound is what mapRefs leaves: its lookups that hit, times 1000, plus the
// map's length.
func refsFound() int32 {
	m, found := map[int]bool{}, int32(0)
	key := residues(61)
	for i := range mapPasses {
		m[key(i, 37, 0)] = true
		if i%3 == 0 {
			delete(m, key(i, 5, 0))
		}
		if m[key(i, 13, 0)] {
			found++
		}
	}
	return found*1000 + int32(len(m))
}

// builtSum is what builtKeys leaves: each pass reads i and finds i+2 under
// each of five keys, which stay in the map.
func builtSum() int32 {
	var sum int32
	for i := range int32(mapPasses) {
		sum += 5 * (i + (i + 2))
	}
	return sum*1000 + 5
}

// digestWide is the i32 fold leaves of an i64.
func digestWide(v int64) int32 { return int32(v) + int32(v>>56) }

// immediateFold is what immediateEdges leaves, computed in Go.
func immediateFold(first bool) int32 {
	var sum int32
	fold := func(v int32) { sum = v + 31*sum }
	truth := func(ok bool) {
		if ok {
			fold(1)
			return
		}
		fold(0)
	}
	edges := []int64{0, 1, -1, 4095, 4096, -4095, -4096, math.MinInt32, math.MaxInt32}
	wide := append([]int64{1 << 32, 1<<32 - 1, math.MinInt64, math.MaxInt64}, edges...)
	for index := range int32(21) {
		low := index%7 - 3 + (index/7-1)*4096
		operands := []int32{low, low ^ math.MinInt32}
		relations := []func(x, y int64, ux, uy uint64) bool{
			func(x, y int64, _, _ uint64) bool { return x == y },
			func(x, y int64, _, _ uint64) bool { return x != y },
			func(x, y int64, _, _ uint64) bool { return x < y },
			func(x, y int64, _, _ uint64) bool { return x > y },
			func(x, y int64, _, _ uint64) bool { return x <= y },
			func(x, y int64, _, _ uint64) bool { return x >= y },
			func(_, _ int64, x, y uint64) bool { return x < y },
			func(_, _ int64, x, y uint64) bool { return x > y },
			func(_, _ int64, x, y uint64) bool { return x <= y },
			func(_, _ int64, x, y uint64) bool { return x >= y },
		}
		for op := range 2 + len(relations) {
			for _, c := range edges {
				for _, x := range operands {
					a, b := x, int32(c)
					if first {
						a, b = b, a
					}
					switch op {
					case 0:
						fold(a + b)
					case 1:
						fold(a - b)
					default:
						truth(relations[op-2](int64(a), int64(b), uint64(uint32(a)), uint64(uint32(b))))
					}
				}
			}
		}
		for op := range 2 + len(relations) {
			for _, c := range wide {
				for _, x := range operands {
					a, b := int64(x), c
					if first {
						a, b = b, a
					}
					switch op {
					case 0, 1:
						v := a + b
						if op == 1 {
							v = a - b
						}
						fold(int32(v))
						fold(int32(v >> 32))
					default:
						truth(relations[op-2](a, b, uint64(a), uint64(b)))
					}
				}
			}
		}
	}
	return sum
}

// leafSum is what leafSumBy leaves for divisor.
func leafSum(divisor int32) int32 {
	var sum int32
	for i := range int32(64) {
		sum += (i + 1) / divisor
		sum += i + 1
	}
	return sum
}

// calleeStores is what mutatedByCallee leaves: each call adds 3 to the first
// element and the first to the second, and the loop sums both.
func calleeStores() int32 {
	var first, second, sum int32
	for range hot {
		first += 3
		second += first
		sum += first + second
	}
	return sum
}

// mixed is what fnvAccumulator leaves.
func mixed() int64 {
	h := int64(0x1234567)
	for i := range int64(hot) {
		h = (h ^ i) * 1099511628211
	}
	return h
}

// rehashRows run the map loops in a table of 128 entries, which fills and
// rehashes: native code re-reads what moved.
func rehashRows() []runTest {
	row := func(name string, prog *program.Program, want int32) runTest {
		return runTest{name: "rehashes " + name, program: prog, values: []types.Value{types.I32(want)}, exits: []string{"bridge"}}
	}
	toF32 := func(b *instr.Builder) { b.Emit(instr.I32_TO_F32_S) }
	fromF32 := func(b *instr.Builder) { b.Emit(instr.F32_TO_I32_S) }
	toF64 := func(b *instr.Builder) { b.Emit(instr.I32_TO_F64_S) }
	fromF64 := func(b *instr.Builder) { b.Emit(instr.F64_TO_I32_S) }
	toWide := func(b *instr.Builder) { b.Emit(instr.I32_TO_I64_S).Emit(instr.I64_CONST, 1<<50+5).Emit(instr.I64_MUL) }
	fromWide := func(b *instr.Builder) { b.Emit(instr.I64_CONST, 1<<50+5).Emit(instr.I64_DIV_S).Emit(instr.I64_TO_I32) }
	return []runTest{
		row("i1 keys", mapOps(types.TypeI1(), 0, 2, 128), churned(residues(2), nil)),
		row("negative i8 keys", mapOps(types.TypeI8(), 30, 61, 128), churned(residues(61), nil)),
		row("i64 keys", mapOps(types.TypeI64(), 0, 61, 128), churned(residues(61), nil)),
		row("f32 keys", mapOps(types.TypeF32(), 15, 31, 128), churned(signed(31, 15), nil)),
		row("f64 keys", mapOps(types.TypeF64(), 15, 31, 128), churned(signed(31, 15), nil)),
		row("f32 elements", mapElements(types.TypeF32(), 128, toF32, fromF32), churned(residues(61), nil)),
		row("f64 elements", mapElements(types.TypeF64(), 128, toF64, fromF64), churned(residues(61), nil)),
		row("wide i64 elements", mapElements(types.TypeI64(), 128, toWide, fromWide), churned(residues(61), nil)),
		row("string keys built at run time", builtKeys(types.TypeString(), 128), builtSum()),
		row("any keys built at run time", builtKeys(types.TypeAny(), 128), builtSum()),
		row("any elements", mapRefs(types.TypeAny(), 128), refsFound()),
	}
}

// switchedRows are a driver that resumes a continuation whose body suspends
// natively, each with a different step between two suspensions.
func switchedRows() []runTest {
	// The body yields (i*i+7*i)%1009; the driver sums what it gets mod 65521.
	sum := func(stop int) int32 {
		var total int32
		for i := int32(0); i < generated && (stop == 0 || i < int32(stop)); i++ {
			total = (total + (i*i+7*i)%1009) % 65521
		}
		return total
	}
	// An asking driver answers 3v+1, which the body sums and returns.
	var answers int32
	for i := int32(0); i < generated; i++ {
		answers += 3*((i*i+7*i)%1009) + 1
	}
	// Beside what it yields, a body may return a sum of lengths.
	var lengths int32
	for i := int32(0); i < generated; i++ {
		lengths += i&3 + 1
	}
	row := func(name string, d drive, step func(b *instr.Builder), want int32, exits ...string) runTest {
		return runTest{name: name, program: switched(d, step), values: []types.Value{types.I32(want)}, exits: exits}
	}
	suspend := func(b *instr.Builder) { b.Emit(instr.SUSPEND, 0) }
	traps := func(name string, err error, step func(b *instr.Builder), exits ...string) runTest {
		return runTest{name: name, program: switched(drive{}, step), err: err, exits: exits}
	}
	return []runTest{
		row("a generator switches natively at each yield", drive{}, suspend, sum(0), "suspend"),
		row("a two-way generator switches natively", drive{ask: true}, func(b *instr.Builder) {
			b.Emit(instr.SUSPEND, 1).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		}, answers, "suspend"),
		row("a generator its driver drops early", drive{stop: 5}, suspend, sum(5), "suspend"),
		row("a generator whose handle has a second reference", drive{held: true}, suspend, sum(0), "suspend"),
		row("a generator whose helper awaits 1 deep", drive{}, awaited(1), sum(0), "suspend"),
		row("a generator whose helper awaits 2 deep", drive{}, awaited(2), sum(0), "suspend"),
		row("a generator whose helper awaits 3 deep", drive{}, awaited(3), sum(0), "suspend"),
		row("a generator whose helper awaits 4 deep", drive{}, awaited(4), sum(0), "suspend"),
		row("a two-way generator whose helper asks", drive{ask: true}, func(b *instr.Builder) {
			b.Emit(instr.CONST_GET, 7).Emit(instr.CALL).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		}, answers, "suspend"),
		row("a helper borrows a reference across its suspension", drive{}, func(b *instr.Builder) {
			b.Emit(instr.CONST_GET, 10).Emit(instr.CONST_GET, 8).Emit(instr.CALL)
		}, sum(0), "suspend"),
		row("a generator holds a reference under its helper's await", drive{}, func(b *instr.Builder) {
			b.Emit(instr.CONST_GET, 10).Emit(instr.SWAP).Emit(instr.CONST_GET, 4).Emit(instr.CALL).Emit(instr.DROP)
		}, sum(0), "suspend"),
		row("a generator holds an array it made under its helper's await", drive{}, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 3).Emit(instr.I32_AND).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.ARRAY_NEW_DEFAULT, 0)
			b.Emit(instr.SWAP).Emit(instr.CONST_GET, 4).Emit(instr.CALL)
			b.Emit(instr.ARRAY_LEN).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		}, sum(0)+lengths, "bridge", "suspend"),
		row("a generator lends a local's array to a helper that suspends", drive{}, func(b *instr.Builder) {
			b.Emit(instr.I32_CONST, 2).Emit(instr.ARRAY_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 2)
			b.Emit(instr.LOCAL_GET, 2).Emit(instr.CONST_GET, 8).Emit(instr.CALL)
			b.Emit(instr.LOCAL_GET, 2).Emit(instr.ARRAY_LEN).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		}, sum(0)+2*generated, "bridge", "suspend"),
		row("a generator alternates an unwound helper with a captured one", drive{}, func(b *instr.Builder) {
			captured, after := b.Label(), b.Label()
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_AND).BrIf(captured)
			b.Emit(instr.CONST_GET, 4).Emit(instr.CALL).Br(after)
			b.Bind(captured).Emit(instr.CONST_GET, 9).Emit(instr.CALL)
			b.Bind(after)
		}, sum(0), "suspend"),
		row("a generator's helper awaits through a dynamic call", drive{}, func(b *instr.Builder) {
			b.Emit(instr.CONST_GET, 3).Emit(instr.CONST_GET, 13).Emit(instr.CALL)
		}, sum(0), "suspend"),
		row("a nested generator suspends a tag only the outer prompt takes", drive{}, resumed(3), sum(0), "bridge", "suspend"),
		row("a nested generator's inner handle has a second reference", drive{}, func(b *instr.Builder) {
			other, after := b.Label(), b.Label()
			b.Emit(instr.CONST_GET, 3).Emit(instr.CONT_NEW).Emit(instr.LOCAL_TEE, 2).Resume([]uint64{2}, other).Br(after)
			b.Bind(other).Emit(instr.DROP).Emit(instr.DROP)
			b.Bind(after)
		}, sum(0), "bridge", "suspend"),
		row("a generator's helper awaits through a closure", drive{}, func(b *instr.Builder) {
			b.Emit(instr.CONST_GET, 3).Emit(instr.CLOSURE_NEW).Emit(instr.CALL)
		}, sum(0), "bridge", "deopt"),
		traps("a generator's helper suspends under a host call", interp.ErrUnhandledTag, func(b *instr.Builder) {
			b.Emit(instr.CONST_GET, 11).Emit(instr.CALL)
		}, "deopt", "call"),
		traps("a generator suspends a tag no clause takes", interp.ErrUnhandledTag, func(b *instr.Builder) { b.Emit(instr.SUSPEND, 2) }, "bridge", "deopt"),
		traps("a generator divides by zero between two yields", interp.ErrDivideByZero, func(b *instr.Builder) {
			b.Emit(instr.I32_CONST, 100).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 9).Emit(instr.I32_SUB).Emit(instr.I32_DIV_S).Emit(instr.I32_ADD).Emit(instr.SUSPEND, 0)
		}, "deopt", "suspend"),
	}
}

// awaited calls, with what the body yields, the helper that suspends depth
// calls deep.
func awaited(depth int) func(b *instr.Builder) {
	return func(b *instr.Builder) { b.Emit(instr.CONST_GET, uint64(2+depth)).Emit(instr.CALL) }
}

// resumed resumes a fresh continuation over constant body with what the body
// yields, under a prompt that takes only the tag other.
func resumed(body uint64) func(b *instr.Builder) {
	return func(b *instr.Builder) {
		other, after := b.Label(), b.Label()
		b.Emit(instr.CONST_GET, body).Emit(instr.CONT_NEW).Resume([]uint64{2}, other).Br(after)
		b.Bind(other).Emit(instr.DROP).Emit(instr.DROP)
		b.Bind(after)
	}
}

// switched is a driver that sums what the body of switchedBody yields, or
// answers each ask with 3v+1, and adds what the body returns. Its local 0 is
// the sum, 1 the step count and 2 a second reference to the handle.
func switched(d drive, step func(b *instr.Builder)) *program.Program {
	yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
	ask := &types.Tag{Name: "ask", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}}
	other := &types.Tag{Name: "other", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
	body := switchedBody(step)

	stop := uint64(1 << 20)
	if d.stop > 0 {
		stop = uint64(d.stop)
	}
	b := instr.NewBuilder()
	first, got, dropped, finish := b.Label(), b.Label(), b.Label(), b.Label()
	b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW)
	if d.ask {
		again := b.Label()
		b.Resume([]uint64{1}, got).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(finish)
		b.Bind(got).Emit(instr.SWAP).Emit(instr.I32_CONST, 3).Emit(instr.I32_MUL).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.SWAP)
		b.Bind(again).Resume([]uint64{1}, got)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(finish)
	} else {
		b.Bind(first).Resume([]uint64{0}, got)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(finish)
		b.Bind(got)
		if d.held {
			b.Emit(instr.LOCAL_TEE, 2)
		}
		b.Emit(instr.SWAP).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.I32_CONST, 65521).Emit(instr.I32_REM_S).Emit(instr.LOCAL_SET, 0)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_TEE, 1).Emit(instr.I32_CONST, stop).Emit(instr.I32_EQ).BrIf(dropped)
		b.Br(first)
	}
	b.Bind(dropped).Emit(instr.DROP)
	b.Bind(finish).Emit(instr.LOCAL_GET, 0)
	code := assembled(b)
	handle := types.NewContinuationType(&types.FunctionType{Returns: []types.Type{types.TypeI32()}})
	constants := switchedConstants(body, yield)
	return program.New(code, program.WithConstants(constants...), program.WithLocals(types.TypeI32(), types.TypeI32(), handle),
		program.WithTags(yield, ask, other), program.WithTypes(types.NewArrayType(types.TypeI32())))
}

// switchedBody yields (i*i+7*i)%1009 for i in [0, generated), each through
// step, and returns local 1.
func switchedBody(step func(b *instr.Builder)) *types.Function {
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, generated).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_MUL).Emit(instr.I32_CONST, 7).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_MUL).Emit(instr.I32_ADD)
	b.Emit(instr.I32_CONST, 1009).Emit(instr.I32_REM_S)
	step(b)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
	code := assembled(b)
	return &types.Function{Typ: &types.FunctionType{Returns: []types.Type{types.TypeI32()}}, Locals: []types.Type{types.TypeI32(), types.TypeI32(), types.TypeAny()}, Code: instr.Marshal(code)}
}

// switchedConstants are the functions a step of switched reaches, at the
// constant indexes its comments give. Constant 0 is the body.
func switchedConstants(body *types.Function, yield *types.Tag) []types.Value {
	// nest invokes nested, its second argument, on its first: a native run
	// of its own under the body's native activation, which traps under
	// nested's handler on 0 and so abandons.
	nested := func() *types.Function {
		b := instr.NewBuilder()
		from, to, catch := b.Label(), b.Label(), b.Label()
		b.Bind(from).Emit(instr.I32_CONST, 100).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_DIV_S).Emit(instr.RETURN)
		b.Bind(to).Bind(catch).Emit(instr.DROP).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		b.Try(from, to, catch, 1)
		code := assembled(b)
		return &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}, Code: instr.Marshal(code), Handlers: b.Handlers()}
	}()
	nest := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeAny()}, Returns: []types.Type{types.TypeI32()}},
		func(vm *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
			returns := make([]types.Boxed, 1)
			if _, _, err := vm.Invoke(vm.Context(), params[1], []types.Boxed{params[0]}, returns); err != nil {
				return 0, nil, err
			}
			results[0] = returns[0]
			return 1, nil, nil
		})

	// helper is a function of params whose code emit writes, with locals.
	helper := func(params, locals, returns []types.Type, emit func(b *instr.Builder)) *types.Function {
		b := instr.NewBuilder()
		emit(b)
		code := assembled(b)
		return &types.Function{Typ: &types.FunctionType{Params: params, Returns: returns}, Locals: locals, Code: instr.Marshal(code)}
	}
	i32 := []types.Type{types.TypeI32()}
	// Constants 3 to 6 are await helpers 1 to 4 deep: helper 1 yields
	// its param, helper k calls helper k-1 with it.
	awaits := []types.Value{helper(i32, nil, nil, func(b *instr.Builder) { b.Emit(instr.LOCAL_GET, 0).Emit(instr.SUSPEND, 0).Emit(instr.RETURN) })}
	for k := 1; k < 4; k++ {
		awaits = append(awaits, helper(i32, nil, nil, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, uint64(2+k)).Emit(instr.CALL).Emit(instr.RETURN)
		}))
	}
	// Constant 7 asks with its param and returns the answer; 8 yields its
	// first param and reads its second, a borrowed reference, past the
	// suspension; 9 yields with an i64 local live across the SUSPEND,
	// which only the interpreter captures; 10 is the string 8 borrows; 11
	// yields its param from a nested host invocation of constant 3.
	answer := helper(i32, nil, i32, func(b *instr.Builder) { b.Emit(instr.LOCAL_GET, 0).Emit(instr.SUSPEND, 1).Emit(instr.RETURN) })
	borrow := helper([]types.Type{types.TypeI32(), types.TypeAny()}, nil, nil, func(b *instr.Builder) {
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.SUSPEND, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.DROP).Emit(instr.RETURN)
	})
	wide := helper(i32, []types.Type{types.TypeI64()}, nil, func(b *instr.Builder) {
		b.Emit(instr.I64_CONST, 5).Emit(instr.LOCAL_SET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.SUSPEND, 0)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.DROP).Emit(instr.RETURN)
	})
	hosted := helper(i32, nil, nil, func(b *instr.Builder) {
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 3).Emit(instr.CONST_GET, 12).Emit(instr.CALL).Emit(instr.DROP).Emit(instr.RETURN)
	})
	invoke := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeAny()}, Returns: i32},
		func(vm *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
			// The suspension delivers its param and the continuation,
			// which the host declines.
			delivered := make([]types.Boxed, 2)
			n, tag, err := vm.Invoke(vm.Context(), params[1], []types.Boxed{params[0]}, delivered)
			if err != nil {
				return 0, nil, err
			}
			if tag != nil {
				if tag != yield || n != 2 {
					return 0, nil, fmt.Errorf("delivered %d values of %v", n, tag)
				}
				if err := vm.Release(delivered[1].Ref()); err != nil {
					return 0, nil, err
				}
				return 0, nil, interp.ErrUnhandledTag
			}
			results[0] = types.BoxI32(0)
			return 1, nil, nil
		})
	// Constant 13 calls its second param, a function, on its first;
	// 14 yields its param, then, as a nested body resumed past its
	// suspension, divides by its param less 170 under a handler that
	// catches the trap.
	apply := helper([]types.Type{types.TypeI32(), types.TypeAny()}, nil, nil, func(b *instr.Builder) {
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.CALL).Emit(instr.RETURN)
	})
	throwing := func() *types.Function {
		b := instr.NewBuilder()
		from, to, catch := b.Label(), b.Label(), b.Label()
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.SUSPEND, 0)
		b.Bind(from).Emit(instr.I32_CONST, 100).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 170).Emit(instr.I32_SUB).Emit(instr.I32_DIV_S).Emit(instr.DROP).Emit(instr.RETURN)
		b.Bind(to).Bind(catch).Emit(instr.DROP).Emit(instr.RETURN)
		b.Try(from, to, catch, 1)
		code := assembled(b)
		return &types.Function{Typ: &types.FunctionType{Params: i32}, Code: instr.Marshal(code), Handlers: b.Handlers()}
	}()
	return slices.Concat([]types.Value{body, nest, nested}, awaits, []types.Value{answer, borrow, wide, types.String("x"), hosted, invoke, apply, throwing})
}

// assembled are the instructions of b.
func assembled(b *instr.Builder) []instr.Instruction {
	code, err := b.Assemble()
	if err != nil {
		panic(err)
	}
	return code
}

// continuationRows resume continuations and built-in walkers to their end.
func continuationRows() []runTest {
	rows := []runTest{
		{name: "a generator sums what it yields", program: yieldingSum(), values: []types.Value{types.I32(1 + 2 + 3 + 99)}, exits: []string{"suspend", "resume"}},
		{name: "passes a value into each suspension", program: echoing(), values: []types.Value{types.I32(1 + 100 + 1000)}, exits: []string{"bridge", "suspend", "resume"}},
		{name: "round-robins two green threads", program: greenThreads(), values: []types.Value{types.I32(121212)}, exits: []string{"suspend"}},
		{name: "leaves the heap as it found it once a generator finishes", program: drainedGenerator(), exits: []string{"suspend", "resume"}},
		{name: "suspends across nested guest calls", program: nestedSuspension(), values: []types.Value{types.I32(7 + 40 + 1)}, exits: []string{"bridge", "suspend"}},
		{name: "keeps an inner handler across a suspension it does not handle", program: innerHandler(), values: []types.Value{types.I32(5 + 100 + 1)}, exits: []string{"bridge", "suspend", "resume"}},
		{name: "raises resume_throw at the suspension of a suspended continuation", program: throwAtSuspension(), values: []types.Value{types.I32(9 + 1000)}, exits: []string{"bridge", "suspend", "resume"}},
		{name: "raises resume_throw in the resumer of a continuation that never started", program: throwUnstarted(), values: []types.Value{types.I32(9 + 2)}, exits: []string{"bridge", "resume"}},
		{name: "traps a continuation resumed twice", program: resumedTwice(), err: interp.ErrContinuationConsumed, exits: []string{"bridge", "suspend", "resume"}},
		{name: "traps a continuation that resumes itself", program: resumesItself(), err: interp.ErrContinuationRunning, exits: []string{"bridge", "resume"}},
		{name: "traps a suspension no handler takes", program: unhandledSuspension(), err: interp.ErrUnhandledTag, exits: []string{"bridge", "deopt"}},
		{name: "consumes a continuation over a host function that fails", program: failedHostBody(), err: interp.ErrContinuationConsumed, exits: []string{"bridge", "resume"}},
		{name: "leaves an exception a continuation raises to the resumer", program: raisingBody(), values: []types.Value{types.I32(7 + 1)}, exits: []string{"bridge", "resume"}},
		{name: "walks an array by element", program: elementWalk(), values: []types.Value{types.I32(10 + 20 + 30)}, exits: []string{"resume"}},
		{name: "walks an array by index and element", program: entryWalk(), values: []types.Value{types.I32(0 + 1 + 2 + 10 + 20 + 30)}, exits: []string{"resume"}},
		{name: "walks an array to the elements appended during the walk", program: appendingWalk(), values: []types.Value{types.I32(7 + 100)}, exits: []string{"bridge", "resume"}},
		{name: "walks a string by rune", program: runeWalk(), values: []types.Value{types.I32(104 + 233 + 121)}, exits: []string{"resume"}},
		{name: "walks a string by one-rune string", program: runeStringWalk(), values: []types.Value{types.I32(1 + 2 + 1)}, exits: []string{"resume"}},
		{name: "steps a walker in place under a clause that takes another tag first", program: secondClause(), values: []types.Value{types.I32(10 + 20 + 30)}, threaded: true},
		{name: "traps the handle a copied walker left behind after a step in place", program: staleWalker(), err: interp.ErrContinuationConsumed, exits: []string{"bridge", "deopt"}},
	}
	// A scalar suspended under a tag of any is read back.
	for _, tt := range []struct {
		name  string
		typ   types.Type
		value []instr.Instruction
		want  types.Value
		exits []string
	}{
		{"inline i64", types.TypeI64(), []instr.Instruction{instr.MustNew(instr.I64_CONST, 1)}, types.I64(1), []string{"bridge", "suspend"}},
		{"wide i64", types.TypeI64(), []instr.Instruction{instr.MustNew(instr.I64_CONST, 1<<60)}, types.I64(1 << 60), []string{"bridge", "box", "suspend"}},
		{"f64", types.TypeF64(), []instr.Instruction{instr.MustNew(instr.F64_CONST, math.Float64bits(1.5))}, types.F64(1.5), []string{"bridge", "suspend"}},
		{"i1", types.TypeI1(), []instr.Instruction{instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_EQZ)}, types.I1(true), []string{"bridge", "suspend"}},
	} {
		rows = append(rows, runTest{name: "suspends a scalar under a tag of any: " + tt.name + " under a tag of any", program: scalarSuspension(tt.typ, tt.value), values: []types.Value{tt.want}, exits: tt.exits})
	}
	// A guest handler inside a host call catches a suspension the host's
	// results cannot hold.
	overflow := []types.Value{types.I32(interp.ErrorCode(interp.ErrStackOverflow))}
	rows = append(rows,
		runTest{name: "catches a host call's oversized suspension in the module", program: guardedSuspension(false), values: overflow, exits: []string{"deopt", "call"}},
		runTest{name: "catches a host call's oversized suspension in a continuation", program: guardedSuspension(true), values: overflow, exits: []string{"bridge", "deopt", "call"}})
	// The container is read through an any local, so the verifier lets its
	// shape reach the interpreter.
	for _, tt := range []struct {
		name string
		iter instr.Opcode
		tag  []types.Type
		elem types.Value
	}{
		{"array with a string tag", instr.ARRAY_ITER, []types.Type{types.TypeString()}, types.TypedArray[int32]{1}},
		{"array with three values", instr.ARRAY_ITER, []types.Type{types.TypeI32(), types.TypeI32(), types.TypeI32()}, types.TypedArray[int32]{1}},
		{"string with an f32 tag", instr.STRING_ITER, []types.Type{types.TypeF32()}, types.String("a")},
		{"string iterated as an array", instr.ARRAY_ITER, []types.Type{types.TypeI32()}, types.String("a")},
		{"array iterated as a string", instr.STRING_ITER, []types.Type{types.TypeI32()}, types.TypedArray[int32]{1}},
		{"array iterated as a map", instr.MAP_ITER, []types.Type{types.TypeI32()}, types.TypedArray[int32]{1}},
	} {
		rows = append(rows, runTest{name: "traps an iterator: " + tt.name, program: unfitWalk(tt.iter, tt.tag, tt.elem), err: interp.ErrTypeMismatch, exits: []string{"bridge"}})
	}
	return rows
}

// yieldingSum sums what a generator yields and then returns.
func yieldingSum() *program.Program {
	yield := named("yield", types.TypeI32())
	numbers := types.NewContinuationType(&types.FunctionType{Returns: []types.Type{types.TypeI32()}})
	gen := function(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}, []types.Type{types.TypeI32()}, func(b *instr.Builder) {
		loop, done := b.Label(), b.Label()
		b.Emit(instr.I32_CONST, 1).Emit(instr.LOCAL_SET, 0)
		b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 4).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.SUSPEND, 0)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
		b.Bind(done).Emit(instr.I32_CONST, 99).Emit(instr.RETURN)
	})
	code := assembledBy(func(b *instr.Builder) {
		loop, next, done := b.Label(), b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Emit(instr.LOCAL_SET, 0)
		b.Bind(loop).Emit(instr.LOCAL_GET, 0).Resume([]uint64{0}, next).Br(done)
		b.Bind(next).Emit(instr.LOCAL_SET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD)
	})
	return program.New(code, program.WithTags(yield), program.WithConstants(gen), program.WithLocals(numbers, types.TypeI32()))
}

// echoing passes a value into each suspension of its continuation.
func echoing() *program.Program {
	echo := named("echo", types.TypeI32())
	echo.Type.Returns = []types.Type{types.TypeI32()}
	numbers := types.NewContinuationType(&types.FunctionType{Returns: []types.Type{types.TypeI32()}})
	body := function(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}, nil, func(b *instr.Builder) {
		b.Emit(instr.I32_CONST, 1).Emit(instr.SUSPEND, 0).Emit(instr.SUSPEND, 0).Emit(instr.RETURN)
	})
	code := assembledBy(func(b *instr.Builder) {
		first, second, never, end := b.Label(), b.Label(), b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Emit(instr.LOCAL_SET, 0)
		b.Emit(instr.LOCAL_GET, 0).Resume([]uint64{0}, first).Emit(instr.UNREACHABLE)
		b.Bind(first).Emit(instr.LOCAL_SET, 0).Emit(instr.I32_CONST, 100).Emit(instr.I32_ADD)
		b.Emit(instr.LOCAL_GET, 0).Resume([]uint64{0}, second).Emit(instr.UNREACHABLE)
		b.Bind(second).Emit(instr.LOCAL_SET, 0).Emit(instr.I32_CONST, 1000).Emit(instr.I32_ADD)
		b.Emit(instr.LOCAL_GET, 0).Resume([]uint64{0}, never).Br(end)
		b.Bind(never).Emit(instr.DROP).Emit(instr.DROP).Emit(instr.UNREACHABLE)
		b.Bind(end)
	})
	return program.New(code, program.WithTags(echo), program.WithConstants(body), program.WithLocals(numbers))
}

// greenThreads resumes two threads in turn and records their order.
func greenThreads() *program.Program {
	yield := named("yield", types.TypeI32())
	unit := types.NewContinuationType(&types.FunctionType{})
	thread := func(id uint64) *types.Function {
		return function(&types.FunctionType{}, nil, func(b *instr.Builder) {
			for range 3 {
				b.Emit(instr.I32_CONST, id).Emit(instr.SUSPEND, 0)
			}
			b.Emit(instr.RETURN)
		})
	}
	code := assembledBy(func(b *instr.Builder) {
		loop, next, done := b.Label(), b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Emit(instr.LOCAL_SET, 0)
		b.Emit(instr.CONST_GET, 1).Emit(instr.CONT_NEW).Emit(instr.LOCAL_SET, 1)
		b.Bind(loop).Emit(instr.LOCAL_GET, 4).Emit(instr.I32_CONST, 6).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 0).Resume([]uint64{0}, next).Emit(instr.UNREACHABLE)
		b.Bind(next).Emit(instr.LOCAL_SET, 3)
		b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 10).Emit(instr.I32_MUL).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_SET, 0).Emit(instr.LOCAL_GET, 3).Emit(instr.LOCAL_SET, 1)
		b.Emit(instr.LOCAL_GET, 4).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 4).Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 2)
	})
	return program.New(code, program.WithTags(yield), program.WithConstants(thread(1), thread(2)),
		program.WithLocals(unit, unit, types.TypeI32(), unit, types.TypeI32()))
}

// drainedGenerator resumes a generator of two yields until it returns.
func drainedGenerator() *program.Program {
	yield := named("yield", types.TypeI32())
	unit := types.NewContinuationType(&types.FunctionType{})
	gen := function(&types.FunctionType{}, nil, func(b *instr.Builder) {
		b.Emit(instr.I32_CONST, 1).Emit(instr.SUSPEND, 0).Emit(instr.I32_CONST, 2).Emit(instr.SUSPEND, 0).Emit(instr.RETURN)
	})
	code := assembledBy(func(b *instr.Builder) {
		loop, next, done := b.Label(), b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Emit(instr.LOCAL_SET, 0)
		b.Bind(loop).Emit(instr.LOCAL_GET, 0).Resume([]uint64{0}, next).Br(done)
		b.Bind(next).Emit(instr.LOCAL_SET, 0).Emit(instr.DROP).Br(loop)
		b.Bind(done)
	})
	return program.New(code, program.WithTags(yield), program.WithConstants(gen), program.WithLocals(unit))
}

// nestedSuspension suspends from a callee of a continuation body.
func nestedSuspension() *program.Program {
	yield := named("yield", types.TypeI32())
	inner := function(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}, nil, func(b *instr.Builder) {
		b.Emit(instr.I32_CONST, 7).Emit(instr.SUSPEND, 0).Emit(instr.I32_CONST, 40).Emit(instr.RETURN)
	})
	body := function(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}, nil, func(b *instr.Builder) {
		b.Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.RETURN)
	})
	code := assembledBy(func(b *instr.Builder) {
		next, never, end := b.Label(), b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 1).Emit(instr.CONT_NEW).Resume([]uint64{0}, next).Emit(instr.UNREACHABLE)
		b.Bind(next).Resume([]uint64{0}, never).Emit(instr.I32_ADD).Br(end)
		b.Bind(never).Emit(instr.DROP).Emit(instr.DROP).Emit(instr.UNREACHABLE)
		b.Bind(end)
	})
	return program.New(code, program.WithTags(yield), program.WithConstants(inner, body))
}

// lastReference suspends from a function that only the element of a constant
// array holds and that clears that element: its handler serves the trap past
// the suspension only while its frame keeps it alive.
func lastReference() *program.Program {
	yield := named("yield", types.TypeI32())
	b := instr.NewBuilder()
	from, to, catch := b.Label(), b.Label(), b.Label()
	b.Emit(instr.CONST_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.REF_NULL).Emit(instr.ARRAY_SET)
	b.Emit(instr.I32_CONST, 7).Emit(instr.SUSPEND, 0)
	b.Bind(from).Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 0).Emit(instr.I32_DIV_S).Emit(instr.RETURN)
	b.Bind(to).Bind(catch).Emit(instr.DROP).Emit(instr.I32_CONST, 40).Emit(instr.RETURN)
	b.Try(from, to, catch, 0)
	code := assembled(b)
	inner := &types.Function{Typ: &types.FunctionType{Returns: []types.Type{types.TypeI32()}}, Code: instr.Marshal(code), Handlers: b.Handlers()}
	body := function(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}, nil, func(b *instr.Builder) {
		b.Emit(instr.CONST_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET).Emit(instr.CALL).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.RETURN)
	})
	root := assembledBy(func(b *instr.Builder) {
		next, never, end := b.Label(), b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 1).Emit(instr.CONT_NEW).Resume([]uint64{0}, next).Emit(instr.UNREACHABLE)
		b.Bind(next).Resume([]uint64{0}, never).Emit(instr.I32_ADD).Br(end)
		b.Bind(never).Emit(instr.DROP).Emit(instr.DROP).Emit(instr.UNREACHABLE)
		b.Bind(end)
	})
	elements := &types.ArrayLiteral{Typ: types.NewArrayType(inner.Typ), Elems: []types.Value{inner}}
	return program.New(root, program.WithTags(yield), program.WithConstants(elements, body))
}

// innerHandler suspends past an inner prompt that takes another tag.
func innerHandler() *program.Program {
	yield := named("yield", types.TypeI32())
	other := named("other", types.TypeI32())
	numbers := types.NewContinuationType(&types.FunctionType{Returns: []types.Type{types.TypeI32()}})
	sub := function(&types.FunctionType{}, nil, func(b *instr.Builder) {
		b.Emit(instr.I32_CONST, 5).Emit(instr.SUSPEND, 1).Emit(instr.I32_CONST, 1).Emit(instr.SUSPEND, 0).Emit(instr.RETURN)
	})
	mid := function(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}, nil, func(b *instr.Builder) {
		handled, finished := b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Resume([]uint64{0}, handled).Br(finished)
		b.Bind(handled).Emit(instr.DROP).Emit(instr.I32_CONST, 100).Emit(instr.I32_ADD).Emit(instr.RETURN)
		b.Bind(finished).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
	})
	code := assembledBy(func(b *instr.Builder) {
		outer, again, done := b.Label(), b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 1).Emit(instr.CONT_NEW).Emit(instr.LOCAL_SET, 0)
		b.Emit(instr.LOCAL_GET, 0).Resume([]uint64{1}, outer).Emit(instr.UNREACHABLE)
		b.Bind(outer).Emit(instr.LOCAL_SET, 0).Emit(instr.LOCAL_GET, 0).Resume([]uint64{1}, again).Br(done)
		b.Bind(again).Emit(instr.UNREACHABLE)
		b.Bind(done).Emit(instr.I32_ADD)
	})
	return program.New(code, program.WithTags(yield, other), program.WithConstants(sub, mid), program.WithLocals(numbers))
}

// throwAtSuspension resumes a suspended continuation with an exception.
func throwAtSuspension() *program.Program {
	yield := named("yield", types.TypeI32())
	fb := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}})
	from, to, catch := fb.Label(), fb.Label(), fb.Label()
	fb.Bind(from).Emit(instr.I32_CONST, 5).Emit(instr.SUSPEND, 0).Bind(to).Emit(instr.I32_CONST, 1).Emit(instr.RETURN)
	fb.Bind(catch).Emit(instr.I32_CONST, 1000).Emit(instr.I32_ADD).Emit(instr.RETURN)
	fb.Try(from, to, catch, 0)
	body := fb.MustBuild()
	code := assembledBy(func(b *instr.Builder) {
		next, never, end := b.Label(), b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Resume([]uint64{0}, next).Emit(instr.UNREACHABLE)
		b.Bind(next).Emit(instr.SWAP).Emit(instr.DROP).Emit(instr.I32_CONST, 9).Emit(instr.SWAP)
		b.ResumeThrow([]uint64{0}, never).Br(end)
		b.Bind(never).Emit(instr.DROP).Emit(instr.DROP).Emit(instr.UNREACHABLE)
		b.Bind(end)
	})
	return program.New(code, program.WithTags(yield), program.WithConstants(body))
}

// throwUnstarted throws into a continuation before its first RESUME.
func throwUnstarted() *program.Program {
	yield := named("yield", types.TypeI32())
	numbers := types.NewContinuationType(&types.FunctionType{Returns: []types.Type{types.TypeI32()}})
	body := function(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}, nil, func(b *instr.Builder) {
		b.Emit(instr.I32_CONST, 1).Emit(instr.RETURN)
	})
	b := instr.NewBuilder()
	from, to, catch, never, end := b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
	b.Bind(from).Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Emit(instr.LOCAL_SET, 0)
	b.Emit(instr.I32_CONST, 9).Emit(instr.LOCAL_GET, 0).ResumeThrow([]uint64{0}, never).Br(end)
	b.Bind(never).Emit(instr.DROP).Emit(instr.DROP).Emit(instr.UNREACHABLE)
	b.Bind(to)
	b.Bind(catch).Emit(instr.I32_CONST, 2).Emit(instr.I32_ADD)
	b.Bind(end)
	b.Try(from, to, catch, 1)
	code := assembled(b)
	return program.New(code, program.WithTags(yield), program.WithConstants(body), program.WithLocals(numbers), program.WithHandlers(b.Handlers()...))
}

// resumedTwice resumes a handle its first RESUME consumed.
func resumedTwice() *program.Program {
	yield := named("yield", types.TypeI32())
	unit := types.NewContinuationType(&types.FunctionType{})
	body := function(&types.FunctionType{}, nil, func(b *instr.Builder) {
		b.Emit(instr.I32_CONST, 1).Emit(instr.SUSPEND, 0).Emit(instr.RETURN)
	})
	code := assembledBy(func(b *instr.Builder) {
		first, stale, end := b.Label(), b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Emit(instr.LOCAL_SET, 0)
		b.Emit(instr.LOCAL_GET, 0).Resume([]uint64{0}, first).Emit(instr.UNREACHABLE)
		b.Bind(first).Emit(instr.DROP)
		b.Emit(instr.LOCAL_GET, 0).Resume([]uint64{0}, stale).Br(end)
		b.Bind(stale).Emit(instr.DROP).Emit(instr.DROP).Emit(instr.UNREACHABLE)
		b.Bind(end)
	})
	return program.New(code, program.WithTags(yield), program.WithConstants(body), program.WithLocals(unit))
}

// resumesItself resumes, from its body, the handle that runs it.
func resumesItself() *program.Program {
	yield := named("yield", types.TypeI32())
	unit := types.NewContinuationType(&types.FunctionType{})
	body := function(&types.FunctionType{}, nil, func(b *instr.Builder) {
		again, end := b.Label(), b.Label()
		b.Emit(instr.GLOBAL_GET, 0).Resume([]uint64{0}, again).Br(end)
		b.Bind(again).Emit(instr.DROP).Emit(instr.DROP)
		b.Bind(end).Emit(instr.RETURN)
	})
	code := assembledBy(func(b *instr.Builder) {
		next, end := b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Emit(instr.GLOBAL_TEE, 0)
		b.Resume([]uint64{0}, next).Br(end)
		b.Bind(next).Emit(instr.DROP).Emit(instr.DROP).Emit(instr.UNREACHABLE)
		b.Bind(end)
	})
	return program.New(code, program.WithTags(yield), program.WithConstants(body), program.WithGlobals(unit))
}

// unhandledSuspension suspends a tag no clause takes.
func unhandledSuspension() *program.Program {
	yield := named("yield", types.TypeI32())
	other := named("other", types.TypeI32())
	body := function(&types.FunctionType{}, nil, func(b *instr.Builder) {
		b.Emit(instr.I32_CONST, 1).Emit(instr.SUSPEND, 1).Emit(instr.RETURN)
	})
	code := assembledBy(func(b *instr.Builder) {
		next, end := b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Resume([]uint64{0}, next).Br(end)
		b.Bind(next).Emit(instr.DROP).Emit(instr.DROP).Emit(instr.UNREACHABLE)
		b.Bind(end)
	})
	return program.New(code, program.WithTags(yield, other), program.WithConstants(body))
}

// failedHostBody resumes again a continuation whose host body failed.
func failedHostBody() *program.Program {
	unit := types.NewContinuationType(&types.FunctionType{})
	boom := errors.New("boom")
	host := interp.NewHostFunction(&types.FunctionType{}, func(*interp.Interpreter, []types.Boxed, []types.Boxed) (int, *types.Tag, error) { return 0, nil, boom })
	b := instr.NewBuilder()
	from, to, catch := b.Label(), b.Label(), b.Label()
	b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Emit(instr.LOCAL_SET, 0)
	b.Bind(from).Emit(instr.LOCAL_GET, 0).Resume(nil).Emit(instr.UNREACHABLE).Bind(to)
	b.Bind(catch).Emit(instr.DROP).Emit(instr.LOCAL_GET, 0).Resume(nil)
	b.Try(from, to, catch, 1)
	code := assembled(b)
	return program.New(code, program.WithConstants(host), program.WithLocals(unit), program.WithHandlers(b.Handlers()...))
}

// raisingBody resumes a body that throws, under a handler.
func raisingBody() *program.Program {
	yield := named("yield", types.TypeI32())
	body := function(&types.FunctionType{}, nil, func(b *instr.Builder) {
		b.Emit(instr.I32_CONST, 7).Emit(instr.THROW)
	})
	b := instr.NewBuilder()
	from, to, catch, next := b.Label(), b.Label(), b.Label(), b.Label()
	b.Bind(from).Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Resume([]uint64{0}, next).Emit(instr.UNREACHABLE)
	b.Bind(next).Emit(instr.DROP).Emit(instr.DROP).Emit(instr.UNREACHABLE)
	b.Bind(to)
	b.Bind(catch).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD)
	b.Try(from, to, catch, 0)
	code := assembled(b)
	return program.New(code, program.WithTags(yield), program.WithConstants(body), program.WithHandlers(b.Handlers()...))
}

// elementWalk walks an array by element.
func elementWalk() *program.Program {
	walker := program.WithLocals(types.NewContinuationType(&types.FunctionType{}), types.TypeI32())
	code := walkOf(instr.ARRAY_ITER, 1, nil, func(b *instr.Builder) { b.Emit(instr.CONST_GET, 0) })
	return program.New(code, program.WithTags(named("item", types.TypeI32())), program.WithConstants(types.TypedArray[int32]{10, 20, 30}), walker)
}

// entryWalk walks an array by index and element.
func entryWalk() *program.Program {
	walker := program.WithLocals(types.NewContinuationType(&types.FunctionType{}), types.TypeI32())
	code := walkOf(instr.ARRAY_ITER, 2, nil, func(b *instr.Builder) { b.Emit(instr.CONST_GET, 0) })
	return program.New(code, program.WithTags(named("item", types.TypeI32(), types.TypeI32())), program.WithConstants(types.TypedArray[int32]{10, 20, 30}), walker)
}

// appendingWalk appends to the array it walks.
func appendingWalk() *program.Program {
	unit := types.NewContinuationType(&types.FunctionType{})
	arr := types.NewArrayType(types.TypeI32())
	b := instr.NewBuilder()
	loop, next, once, done := b.Label(), b.Label(), b.Label(), b.Label()
	b.Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 2)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 7).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_APPEND).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.ARRAY_ITER, 0).Emit(instr.LOCAL_SET, 0)
	b.Bind(loop).Emit(instr.LOCAL_GET, 0).Resume([]uint64{0}, next).Br(done)
	b.Bind(next).Emit(instr.LOCAL_SET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.LOCAL_GET, 3).BrIf(once)
	b.Emit(instr.I32_CONST, 1).Emit(instr.LOCAL_SET, 3)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 100).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_APPEND).Emit(instr.DROP)
	b.Bind(once).Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 1)
	code := assembled(b)
	return program.New(code, program.WithTags(named("item", types.TypeI32())), program.WithTypes(arr),
		program.WithLocals(unit, types.TypeI32(), arr, types.TypeI32()))
}

// runeWalk walks a string by rune.
func runeWalk() *program.Program {
	walker := program.WithLocals(types.NewContinuationType(&types.FunctionType{}), types.TypeI32())
	code := walkOf(instr.STRING_ITER, 1, nil, func(b *instr.Builder) { b.Emit(instr.CONST_GET, 0) })
	return program.New(code, program.WithTags(named("item", types.TypeI32())), program.WithConstants(types.String("héy")), walker)
}

// runeStringWalk walks a string by one-rune string and sums the lengths.
func runeStringWalk() *program.Program {
	walker := program.WithLocals(types.NewContinuationType(&types.FunctionType{}), types.TypeI32())
	code := walkOf(instr.STRING_ITER, 1, []instr.Opcode{instr.STRING_LEN}, func(b *instr.Builder) { b.Emit(instr.CONST_GET, 0) })
	return program.New(code, program.WithTags(named("item", types.TypeString())), program.WithConstants(types.String("héy")), walker)
}

// secondClause walks under a resume whose first clause takes another tag.
func secondClause() *program.Program {
	code := assembledBy(func(b *instr.Builder) {
		loop, other, next, done := b.Label(), b.Label(), b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 0).Emit(instr.ARRAY_ITER, 1)
		b.Bind(loop).Resume([]uint64{0, 1}, other, next).Br(done)
		b.Bind(other).Emit(instr.UNREACHABLE)
		b.Bind(next).Emit(instr.SWAP).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 0)
	})
	return program.New(code, program.WithTags(named("item", types.TypeString()), named("item", types.TypeI32())),
		program.WithConstants(types.TypedArray[int32]{10, 20, 30}), program.WithLocals(types.TypeI32()))
}

// staleWalker resumes a walker by a handle an earlier step left behind.
func staleWalker() *program.Program {
	unit := types.NewContinuationType(&types.FunctionType{})
	code := assembledBy(func(b *instr.Builder) {
		first, second, stale, end := b.Label(), b.Label(), b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 0).Emit(instr.ARRAY_ITER, 0).Resume([]uint64{0}, first).Br(end)
		b.Bind(first).Emit(instr.SWAP).Emit(instr.DROP).Emit(instr.DUP).Emit(instr.LOCAL_SET, 0)
		b.Resume([]uint64{0}, second).Br(end)
		b.Bind(second).Emit(instr.SWAP).Emit(instr.DROP).Emit(instr.DROP)
		b.Emit(instr.LOCAL_GET, 0).Resume([]uint64{0}, stale).Br(end)
		b.Bind(stale).Emit(instr.DROP).Emit(instr.DROP)
		b.Bind(end)
	})
	return program.New(code, program.WithTags(named("item", types.TypeI32())), program.WithConstants(types.TypedArray[int32]{10, 20, 30}), program.WithLocals(unit))
}

// guardedSuspension calls a host, from the module or a continuation, whose
// Invoke of a guarded function suspends more than the host's results hold; the
// function's handler returns the code of the trap.
func guardedSuspension(resumed bool) *program.Program {
	yield := named("yield", types.TypeI32())
	// The handler returns the code of the trap it catches.
	fb := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}})
	from, to, catch := fb.Label(), fb.Label(), fb.Label()
	fb.Bind(from).Emit(instr.I32_CONST, 1).Emit(instr.SUSPEND, 0).Bind(to).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
	fb.Bind(catch).Emit(instr.ERROR_CODE).Emit(instr.RETURN)
	fb.Try(from, to, catch, 0)
	guarded := fb.MustBuild()
	host := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeI32()}},
		func(vm *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
			fn, err := vm.Const(0)
			if err != nil {
				return 0, nil, err
			}
			returns := make([]types.Boxed, 1)
			if _, _, err = vm.Invoke(vm.Context(), fn, nil, returns); err != nil {
				return 0, nil, err
			}
			results[0] = returns[0]
			return 1, nil, nil
		})
	body := function(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}, nil, func(b *instr.Builder) {
		b.Emit(instr.CONST_GET, 1).Emit(instr.CALL).Emit(instr.RETURN)
	})
	code := []instr.Instruction{instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL)}
	if resumed {
		code = assembledBy(func(b *instr.Builder) {
			next, end := b.Label(), b.Label()
			b.Emit(instr.CONST_GET, 2).Emit(instr.CONT_NEW).Resume([]uint64{0}, next).Br(end)
			b.Bind(next).Emit(instr.DROP).Emit(instr.DROP).Emit(instr.I32_CONST, 0)
			b.Bind(end)
		})
	}
	return program.New(code, program.WithTags(yield), program.WithConstants(guarded, host, body))
}

// scalarSuspension suspends value under a tag of any and casts it to typ.
func scalarSuspension(typ types.Type, value []instr.Instruction) *program.Program {
	tag := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeAny()}}}
	body := function(&types.FunctionType{Returns: []types.Type{types.TypeAny()}}, nil, func(b *instr.Builder) {
		for _, inst := range value {
			b.Emit(inst.Opcode(), inst.Operands()...)
		}
		b.Emit(instr.SUSPEND, 0).Emit(instr.RETURN)
	})
	code := assembledBy(func(b *instr.Builder) {
		yielded := b.Label()
		b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Resume([]uint64{0}, yielded).Emit(instr.UNREACHABLE)
		b.Bind(yielded).Emit(instr.DROP).Emit(instr.REF_CAST, 0)
	})
	return program.New(code, program.WithTags(tag), program.WithTypes(typ), program.WithConstants(body))
}

// unfitWalk makes an iterator whose tag does not fit its container.
func unfitWalk(iter instr.Opcode, tag []types.Type, container types.Value) *program.Program {
	code := assembledBy(func(b *instr.Builder) {
		b.Emit(instr.CONST_GET, 0).Emit(instr.LOCAL_SET, 0).Emit(instr.LOCAL_GET, 0).Emit(iter, 0).Emit(instr.DROP)
	})
	return program.New(code, program.WithTags(named("item", tag...)), program.WithConstants(container), program.WithLocals(types.TypeAny()))
}

// named is a tag that delivers params.
func named(name string, params ...types.Type) *types.Tag {
	return &types.Tag{Name: name, Type: &types.FunctionType{Params: params}}
}

// assembledBy are the instructions build emits.
func assembledBy(build func(b *instr.Builder)) []instr.Instruction {
	b := instr.NewBuilder()
	build(b)
	return assembled(b)
}

// function is the function of type typ whose body build emits.
func function(typ *types.FunctionType, locals []types.Type, build func(b *instr.Builder)) *types.Function {
	return types.NewFunctionBuilder(typ).Locals(locals...).Append(assembledBy(build)...).MustBuild()
}

// walkOf walks the container build leaves with iter under tag, summing the i32
// every yielded value converts to through conv.
func walkOf(iter instr.Opcode, params int, conv []instr.Opcode, build func(b *instr.Builder)) []instr.Instruction {
	return assembledBy(func(b *instr.Builder) {
		loop, next, done := b.Label(), b.Label(), b.Label()
		build(b)
		b.Emit(iter, 0).Emit(instr.LOCAL_SET, 0)
		b.Bind(loop).Emit(instr.LOCAL_GET, 0).Resume([]uint64{0}, next).Br(done)
		b.Bind(next).Emit(instr.LOCAL_SET, 0)
		for range params {
			for _, op := range conv {
				b.Emit(op)
			}
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		}
		b.Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 1)
	})
}

// digestScalar folds the k on the stack into an i32, as fold does, but a
// float digests its value and sign, not its bits, since a NaN's payload is
// unspecified.
func digestScalar(b *instr.Builder, kind int) {
	if castScalars[kind].Kind() != types.KindF64 {
		fold(b, kind, 3)
		return
	}
	b.Emit(instr.DUP).Emit(instr.F64_TO_I32_S).Emit(instr.SWAP).Emit(instr.F64_CONST, math.Float64bits(1)).Emit(instr.SWAP).Emit(instr.F64_COPYSIGN).Emit(instr.F64_TO_I32_S).Emit(instr.I32_ADD)
}

// castOrBranch emits the cast of the stack's top to the type at index, which
// branches to miss with the operand untouched when the test fails.
func castOrBranch(b *instr.Builder, index uint64, miss instr.Label) {
	b.Emit(instr.DUP).Emit(instr.REF_TEST, index).Emit(instr.I32_EQZ).BrIf(miss)
	b.Emit(instr.REF_CAST, index)
}

// hostContainers returns one hostContainer per container kind.
func hostContainers() []hostContainer {
	array := types.NewArrayType(types.TypeAny())
	structure := types.NewStructType(types.NewStructField(types.TypeAny()))
	table := types.NewMapType(types.TypeI32(), types.TypeAny())
	return []hostContainer{
		{
			name:  "array",
			build: func(h *types.Heap, child types.Boxed) types.Value { return newArray(h, array, child) },
			drop:  func(v types.Value) { v.(*types.Array).SetIndex(0, types.BoxedNull) },
		},
		{
			name:  "struct",
			build: func(h *types.Heap, child types.Boxed) types.Value { return types.NewStruct(h, structure, child) },
			drop:  func(v types.Value) { v.(*types.Struct).SetField(0, types.BoxedNull) },
		},
		{
			name: "map",
			build: func(h *types.Heap, child types.Boxed) types.Value {
				m := types.NewMap(h, table, 0)
				m.Store(types.BoxI32(1), child)
				return m
			},
			drop: func(v types.Value) { v.(*types.Map).Store(types.BoxI32(1), types.BoxedNull) },
		},
	}
}

func (v *marshalBenchMethods) Bump(n int32) int32 {
	v.Count += n
	v.hidden++
	return v.Count
}

// keysOf is a function of (map) -> []K that collects the keys of a map of
// typ in walk order; a program that holds it declares keysTag as tag 0 and
// the types typ and []K.
func keysOf(typ *types.MapType) *types.Function {
	b := instr.NewBuilder()
	loop, yield, done := b.Label(), b.Label(), b.Label()
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_ITER, 0).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_NEW_DEFAULT, 1).Emit(instr.LOCAL_SET, 2)
	b.Bind(loop).Emit(instr.LOCAL_GET, 1).Resume([]uint64{0}, yield).Br(done)
	b.Bind(yield).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.LOCAL_SET, 3).Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 3).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_APPEND).Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 2).Emit(instr.RETURN)
	code, err := b.Assemble()
	if err != nil {
		panic(err)
	}
	return types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{typ}, Returns: []types.Type{types.NewArrayType(typ.Key)}}).
		Locals(types.NewContinuationType(&types.FunctionType{}), types.NewArrayType(typ.Key), types.TypeAny()).
		Append(code...).MustBuild()
}

// zeroFunction returns its locals, one of each zeroTypes, unwritten.
func zeroFunction() *types.Function {
	return types.NewFunctionBuilder(&types.FunctionType{Returns: zeroTypes}).
		Locals(zeroTypes...).
		Append(append(slices.Clone(zeroReads), instr.MustNew(instr.RETURN))...).
		MustBuild()
}

func i32operand(v int32) uint64 {
	return uint64(uint32(v))
}

func i64operand(v int64) uint64 {
	return uint64(v)
}

// structSumTree builds a small binary-tree kernel shaped like
// benchmarks/memory_test.go's structTreeWalk, except sumFn's tree parameter
// is declared as the concrete node struct type instead of types.TypeAny, so
// every struct.get on it is a LOCAL_GET whose declared type is a concrete
// *types.StructType -- the shape interp/threaded.go's generated STRUCT_GET
// local-container fusion specializes.
func structSumTree(depth, repeats int32) *program.Program {
	nodeType := types.NewStructType(
		types.NewStructField(types.TypeI32(), types.WithName("value")),
		types.NewStructField(types.TypeAny(), types.WithName("left")),
		types.NewStructField(types.TypeAny(), types.WithName("right")),
	)

	buildBuilder := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeAny()}}).
		Params(types.TypeI32()).
		Locals(types.TypeAny())
	buildDone := buildBuilder.Label()
	buildFn := buildBuilder.
		Append(
			instr.MustNew(instr.STRUCT_NEW_DEFAULT, 0), instr.MustNew(instr.LOCAL_SET, 1),
			instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 0),
			instr.MustNew(instr.I32_CONST, 1),
			instr.MustNew(instr.STRUCT_SET),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.I32_LE_S),
		).
		BrIf(buildDone).
		Append(
			instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 1),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_SUB),
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
			instr.MustNew(instr.STRUCT_SET),
			instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 2),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_SUB),
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
			instr.MustNew(instr.STRUCT_SET),
		).
		Bind(buildDone).
		Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.RETURN)).
		MustBuild()

	sumBuilder := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
		Params(nodeType)
	nullCase := sumBuilder.Label()
	sumFn := sumBuilder.
		Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.REF_IS_NULL)).
		BrIf(nullCase).
		Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.STRUCT_GET),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.STRUCT_GET),
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
			instr.MustNew(instr.I32_ADD),
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.STRUCT_GET),
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
			instr.MustNew(instr.I32_ADD),
			instr.MustNew(instr.RETURN),
		).
		Bind(nullCase).
		Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.RETURN)).
		MustBuild()

	b := program.NewBuilder()
	buildIdx := b.Const(buildFn)
	sumIdx := b.Const(sumFn)
	b.Type(nodeType)
	b.Locals(types.TypeAny(), types.TypeI32(), types.TypeI32())
	loop := b.Label()
	done := b.Label()
	b.Emit(instr.I32_CONST, uint64(uint32(depth))).
		Emit(instr.CONST_GET, uint64(buildIdx)).Emit(instr.CALL).
		Emit(instr.LOCAL_SET, 0).
		Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1).
		Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 2).
		Bind(loop).
		Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, uint64(uint32(repeats))).Emit(instr.I32_GE_S).
		BrIf(done).
		Emit(instr.LOCAL_GET, 2).
		Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, uint64(sumIdx)).Emit(instr.CALL).
		Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2).
		Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).
		Br(loop).
		Bind(done).
		Emit(instr.LOCAL_GET, 2)
	prog, err := b.Build()
	if err != nil {
		panic(err)
	}
	return prog
}

// arraySumGlobal builds a kernel that holds a size-length int32 array in a
// declared GLOBAL_GET slot and sums its elements repeats times in a nested
// loop, so every array.get is a GLOBAL_GET whose declared type is a concrete
// *types.ArrayType -- the shape interp/threaded.go's generated ARRAY_GET
// global-container fusion specializes.
func arraySumGlobal(size, repeats int32) *program.Program {
	elems := make([]int32, size)
	for i := range elems {
		elems[i] = int32(i)
	}

	b := program.NewBuilder()
	b.Globals(types.TypeI32Array())
	b.Locals(types.TypeI32(), types.TypeI32(), types.TypeI32())
	outerLoop, outerDone := b.Label(), b.Label()
	innerLoop, innerDone := b.Label(), b.Label()
	b.ConstGet(types.TypedArray[int32](elems)).Emit(instr.GLOBAL_SET, 0).
		Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 2).
		Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0).
		Bind(outerLoop).
		Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(uint32(repeats))).Emit(instr.I32_GE_S).
		BrIf(outerDone).
		Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1).
		Bind(innerLoop).
		Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, uint64(uint32(size))).Emit(instr.I32_GE_S).
		BrIf(innerDone).
		Emit(instr.LOCAL_GET, 2).
		Emit(instr.GLOBAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.ARRAY_GET).
		Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2).
		Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).
		Br(innerLoop).
		Bind(innerDone).
		Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).
		Br(outerLoop).
		Bind(outerDone).
		Emit(instr.LOCAL_GET, 2)
	prog, err := b.Build()
	if err != nil {
		panic(err)
	}
	return prog
}

// arraySumUpvalue builds the same kernel as arraySumGlobal, except the array
// is captured as a closure upvalue instead of stored in a global, so every
// array.get is a UPVAL_GET whose declared type is a concrete *types.ArrayType
// -- the shape interp/threaded.go's generated ARRAY_GET upvalue-container
// fusion specializes.
func arraySumUpvalue(size, repeats int32) *program.Program {
	elems := make([]int32, size)
	for i := range elems {
		elems[i] = int32(i)
	}

	sumBuilder := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
		Captures(types.TypeI32Array()).
		Locals(types.TypeI32(), types.TypeI32(), types.TypeI32())
	outerLoop, outerDone := sumBuilder.Label(), sumBuilder.Label()
	innerLoop, innerDone := sumBuilder.Label(), sumBuilder.Label()
	sumFn := sumBuilder.
		Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 2)).
		Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 0)).
		Bind(outerLoop).
		Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, uint64(uint32(repeats))), instr.MustNew(instr.I32_GE_S)).
		BrIf(outerDone).
		Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 1)).
		Bind(innerLoop).
		Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, uint64(uint32(size))), instr.MustNew(instr.I32_GE_S)).
		BrIf(innerDone).
		Append(
			instr.MustNew(instr.LOCAL_GET, 2),
			instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.ARRAY_GET),
			instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 2),
			instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 1),
		).
		Br(innerLoop).
		Bind(innerDone).
		Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 0)).
		Br(outerLoop).
		Bind(outerDone).
		Append(instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.RETURN)).
		MustBuild()

	b := program.NewBuilder()
	fnIdx := b.Const(sumFn)
	b.ConstGet(types.TypedArray[int32](elems))
	b.Emit(instr.CONST_GET, uint64(fnIdx)).Emit(instr.CLOSURE_NEW).Emit(instr.CALL)
	prog, err := b.Build()
	if err != nil {
		panic(err)
	}
	return prog
}

// arrayFillLocal builds a kernel that holds a size-length int32 array in a
// declared LOCAL_GET slot and writes arr[j] = j repeats times in a nested
// loop, so every array.set is a LOCAL_GET whose declared type is a concrete
// *types.ArrayType -- the shape interp/threaded.go's generated ARRAY_SET
// local-container fusion specializes. A final pass sums the written array
// once to produce a checksum the benchmark can verify.
func arrayFillLocal(size, repeats int32) *program.Program {
	b := program.NewBuilder()
	b.Locals(types.TypeI32Array(), types.TypeI32(), types.TypeI32(), types.TypeI32())
	outerLoop, outerDone := b.Label(), b.Label()
	innerLoop, innerDone := b.Label(), b.Label()
	sumLoop, sumDone := b.Label(), b.Label()
	b.ConstGet(types.TypedArray[int32](make([]int32, size))).Emit(instr.LOCAL_SET, 0).
		Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1).
		Bind(outerLoop).
		Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, uint64(uint32(repeats))).Emit(instr.I32_GE_S).
		BrIf(outerDone).
		Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 2).
		Bind(innerLoop).
		Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, uint64(uint32(size))).Emit(instr.I32_GE_S).
		BrIf(innerDone).
		Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 2).Emit(instr.ARRAY_SET).
		Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2).
		Br(innerLoop).
		Bind(innerDone).
		Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).
		Br(outerLoop).
		Bind(outerDone).
		Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 3).
		Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 2).
		Bind(sumLoop).
		Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, uint64(uint32(size))).Emit(instr.I32_GE_S).
		BrIf(sumDone).
		Emit(instr.LOCAL_GET, 3).
		Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 2).Emit(instr.ARRAY_GET).
		Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 3).
		Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2).
		Br(sumLoop).
		Bind(sumDone).
		Emit(instr.LOCAL_GET, 3)
	prog, err := b.Build()
	if err != nil {
		panic(err)
	}
	return prog
}

// arrayFillGlobal builds the same kernel as arrayFillLocal, except the array
// is held in a declared GLOBAL_GET slot instead of a local, so every
// array.set is a GLOBAL_GET whose declared type is a concrete
// *types.ArrayType -- the shape interp/threaded.go's generated ARRAY_SET
// global-container fusion specializes.
func arrayFillGlobal(size, repeats int32) *program.Program {
	b := program.NewBuilder()
	b.Globals(types.TypeI32Array())
	b.Locals(types.TypeI32(), types.TypeI32(), types.TypeI32())
	outerLoop, outerDone := b.Label(), b.Label()
	innerLoop, innerDone := b.Label(), b.Label()
	sumLoop, sumDone := b.Label(), b.Label()
	b.ConstGet(types.TypedArray[int32](make([]int32, size))).Emit(instr.GLOBAL_SET, 0).
		Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0).
		Bind(outerLoop).
		Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(uint32(repeats))).Emit(instr.I32_GE_S).
		BrIf(outerDone).
		Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1).
		Bind(innerLoop).
		Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, uint64(uint32(size))).Emit(instr.I32_GE_S).
		BrIf(innerDone).
		Emit(instr.GLOBAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 1).Emit(instr.ARRAY_SET).
		Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).
		Br(innerLoop).
		Bind(innerDone).
		Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).
		Br(outerLoop).
		Bind(outerDone).
		Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 2).
		Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1).
		Bind(sumLoop).
		Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, uint64(uint32(size))).Emit(instr.I32_GE_S).
		BrIf(sumDone).
		Emit(instr.LOCAL_GET, 2).
		Emit(instr.GLOBAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.ARRAY_GET).
		Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2).
		Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).
		Br(sumLoop).
		Bind(sumDone).
		Emit(instr.LOCAL_GET, 2)
	prog, err := b.Build()
	if err != nil {
		panic(err)
	}
	return prog
}

// arrayFillUpvalue builds the same kernel as arrayFillLocal, except the
// array is captured as a closure upvalue instead of stored in a local, so
// every array.set is a UPVAL_GET whose declared type is a concrete
// *types.ArrayType -- the shape interp/threaded.go's generated ARRAY_SET
// upvalue-container fusion specializes.
func arrayFillUpvalue(size, repeats int32) *program.Program {
	fillBuilder := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
		Captures(types.TypeI32Array()).
		Locals(types.TypeI32(), types.TypeI32(), types.TypeI32())
	outerLoop, outerDone := fillBuilder.Label(), fillBuilder.Label()
	innerLoop, innerDone := fillBuilder.Label(), fillBuilder.Label()
	sumLoop, sumDone := fillBuilder.Label(), fillBuilder.Label()
	fillFn := fillBuilder.
		Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 0)).
		Bind(outerLoop).
		Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, uint64(uint32(repeats))), instr.MustNew(instr.I32_GE_S)).
		BrIf(outerDone).
		Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 1)).
		Bind(innerLoop).
		Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, uint64(uint32(size))), instr.MustNew(instr.I32_GE_S)).
		BrIf(innerDone).
		Append(
			instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.ARRAY_SET),
			instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 1),
		).
		Br(innerLoop).
		Bind(innerDone).
		Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 0)).
		Br(outerLoop).
		Bind(outerDone).
		Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 2)).
		Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.LOCAL_SET, 1)).
		Bind(sumLoop).
		Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, uint64(uint32(size))), instr.MustNew(instr.I32_GE_S)).
		BrIf(sumDone).
		Append(
			instr.MustNew(instr.LOCAL_GET, 2),
			instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.ARRAY_GET),
			instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 2),
			instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 1),
		).
		Br(sumLoop).
		Bind(sumDone).
		Append(instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.RETURN)).
		MustBuild()

	b := program.NewBuilder()
	fnIdx := b.Const(fillFn)
	b.ConstGet(types.TypedArray[int32](make([]int32, size)))
	b.Emit(instr.CONST_GET, uint64(fnIdx)).Emit(instr.CLOSURE_NEW).Emit(instr.CALL)
	prog, err := b.Build()
	if err != nil {
		panic(err)
	}
	return prog
}

// structGetHostLoop reads field 0 of a host-backed struct repeats times,
// accumulating the reads so nothing is optimized away.
func structGetHostLoop(repeats int32) *program.Program {
	b := program.NewBuilder()
	b.Locals(types.TypeAny(), types.TypeI32(), types.TypeI32())
	loop := b.Label()
	done := b.Label()
	b.Emit(instr.LOCAL_SET, 0).
		Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1).
		Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 2).
		Bind(loop).
		Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, uint64(uint32(repeats))).Emit(instr.I32_GE_S).
		BrIf(done).
		Emit(instr.LOCAL_GET, 2).
		Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.STRUCT_GET).
		Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2).
		Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).
		Br(loop).
		Bind(done).
		Emit(instr.LOCAL_GET, 2)
	prog, err := b.Build()
	if err != nil {
		panic(err)
	}
	return prog
}

// words returns the elements of a in order.
func words(a *types.Array) []types.Boxed {
	out := make([]types.Boxed, a.Len())
	for i := range out {
		out[i] = a.Index(i)
	}
	return out
}

// newArray returns an array of type typ holding elems.
func newArray(heap *types.Heap, typ *types.ArrayType, elems ...types.Boxed) *types.Array {
	array := types.NewArray(heap, typ, 0)
	array.Append(elems...)
	return array
}

func TestWithHook(t *testing.T) {
	tests := []struct {
		name string
		prog *program.Program
		want types.Value
		ops  int
	}{
		{
			name: "arithmetic",
			prog: program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_ADD),
			}),
			want: types.I32(3),
			ops:  3,
		},
		{
			name: "local arithmetic store",
			prog: program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.LOCAL_SET, 0),
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 0),
				instr.MustNew(instr.LOCAL_GET, 0),
			}, program.WithLocals(types.TypeI32())),
			want: types.I32(8),
			ops:  7,
		},
		{
			name: "typed array load",
			prog: program.New([]instr.Instruction{
				instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_GET),
			}, program.WithConstants(types.TypedArray[int32]{3, 5})),
			want: types.I32(5),
			ops:  3,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			i := interp.MustNew(tt.prog, interp.WithTick(1), interp.WithHook(func(*interp.Interpreter) error {
				calls++
				return nil
			}))
			defer i.Close()

			require.NoError(t, i.Run(context.Background()))
			value, err := i.Pop()
			require.NoError(t, err)
			require.Equal(t, tt.want, value)
			require.Equal(t, tt.ops, calls)
		})
	}
}

func TestWithCodec(t *testing.T) {
	i := interp.MustNew(program.New(nil), interp.WithCodec(upperCodec(0)))
	defer i.Close()

	v, err := i.Marshal("go")
	require.NoError(t, err)
	require.Equal(t, types.String("GO"), v)

	var dst string
	require.NoError(t, i.Unmarshal(v, &dst))
	require.Equal(t, "go", dst)
}

func TestWithProfiler(t *testing.T) {
	profiler := prof.New()
	i := interp.MustNew(program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1)}), interp.WithProfiler(profiler), interp.WithTick(1))
	defer i.Close()
	require.NoError(t, i.Run(context.Background()))

	i.Flush()
	samples, ok := profiler.Metric("vm_samples_total")
	require.True(t, ok)
	require.Equal(t, float64(1), samples)
}

func TestWithFrame(t *testing.T) {
	t.Run("function call overflows once frames are exhausted", func(t *testing.T) {
		selfFn := types.NewFunctionBuilder(&types.FunctionType{}).Append(
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL), instr.MustNew(instr.RETURN),
		).MustBuild()
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
		}, program.WithConstants(selfFn))
		i := interp.MustNew(prog, interp.WithFrame(3))
		defer i.Close()

		require.ErrorIs(t, i.Run(context.Background()), interp.ErrFrameOverflow)
	})

	t.Run("host call succeeds once frames are exhausted", func(t *testing.T) {
		hostFn := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			func(_ *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				results[0] = types.BoxI32(1)
				return 1, nil, nil
			})
		fillFn := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL), instr.MustNew(instr.RETURN),
		).MustBuild()
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
		}, program.WithConstants(fillFn, hostFn))
		i := interp.MustNew(prog, interp.WithFrame(2))
		defer i.Close()

		require.NoError(t, i.Run(context.Background()))
		v, err := i.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(1), v)
	})
}

func TestWithStack(t *testing.T) {
	t.Run("reports overflow", func(t *testing.T) {
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_CONST, 3),
		})
		i := interp.MustNew(prog, interp.WithStack(2))
		defer i.Close()

		require.ErrorIs(t, i.Run(context.Background()), interp.ErrStackOverflow)
	})

	t.Run("reports overflow where a native body suspends past the stack", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		const depth = 5
		i32 := types.TypeI32()
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{i32}}}
		// body, constant 1, suspends 7 above depth operands: the stack holds
		// the operands but not the value, which native code keeps in a
		// register until the SUSPEND writes the image.
		b := instr.NewBuilder()
		for range depth {
			b.Emit(instr.I32_CONST, 1)
		}
		b.Emit(instr.I32_CONST, 7).Emit(instr.SUSPEND, 0).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		body := &types.Function{Typ: &types.FunctionType{Returns: []types.Type{i32}}, Code: instr.Marshal(code)}
		// drive, constant 0, starts body and returns what it yields.
		b = instr.NewBuilder()
		got := b.Label()
		b.Emit(instr.CONST_GET, 1).Emit(instr.CONT_NEW).Resume([]uint64{0}, got).Emit(instr.RETURN)
		b.Bind(got).Emit(instr.DROP).Emit(instr.RETURN)
		code, err = b.Assemble()
		require.NoError(t, err)
		drive := &types.Function{Typ: &types.FunctionType{Returns: []types.Type{i32}}, Code: instr.Marshal(code)}
		prog := program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
			program.WithConstants(drive, body), program.WithTags(yield))
		require.NoError(t, program.Verify(prog))
		threaded := interp.MustNew(prog, interp.WithStack(depth), interp.WithThreshold(-1))
		defer threaded.Close()
		require.ErrorIs(t, threaded.Run(context.Background()), interp.ErrStackOverflow)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithStack(depth), interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		var errs []error
		poll(t, func() bool {
			entries := nativeEntries(profiler)
			errs = append(errs, vm.Run(context.Background()))
			vm.Reset()
			vm.Flush()
			return nativeEntries(profiler) > entries
		})
		for _, err := range errs {
			require.ErrorIs(t, err, interp.ErrStackOverflow)
		}
	})

	t.Run("zero normalizes to one slot", func(t *testing.T) {
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1),
		})
		i := interp.MustNew(prog, interp.WithStack(0))
		defer i.Close()

		require.NoError(t, i.Run(context.Background()))
		v, err := i.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(1), v)
	})
}

func TestWithHeap(t *testing.T) {
	t.Run("initial capacity grows", func(t *testing.T) {
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, 1<<60|1),
			instr.MustNew(instr.I64_CONST, 1<<60|2),
			instr.MustNew(instr.I64_CONST, 1<<60|3),
		})
		i := interp.MustNew(prog, interp.WithHeap(1))
		defer i.Close()

		require.NoError(t, i.Run(context.Background()))
		require.Equal(t, 3, i.Len())
	})

	t.Run("collects cycle at backing capacity", func(t *testing.T) {
		i := interp.MustNew(program.New(nil), interp.WithHeap(2))
		defer i.Close()

		value, addr := selfCycle(t, i)

		reused, err := i.Alloc(types.I32(1))
		require.NoError(t, err)
		require.Equal(t, addr, reused)
		require.Equal(t, 1, value.closed)
	})

	t.Run("negative capacity normalizes", func(t *testing.T) {
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, 1<<60|1),
		})
		i := interp.MustNew(prog, interp.WithHeap(-1))
		defer i.Close()

		require.NoError(t, i.Run(context.Background()))
		require.Equal(t, 1, i.Len())
	})

	t.Run("collects cycles at adaptive goal", func(t *testing.T) {
		const capacity = 2 * heapRunway

		i := interp.MustNew(program.New(nil), interp.WithHeap(capacity), interp.WithHeapLimit(capacity))
		defer i.Close()

		_, err := i.Alloc(types.I32(1))
		require.NoError(t, err)
		for range capacity - 2 {
			selfCycle(t, i)
		}

		_, err = i.Alloc(types.I32(2))
		require.NoError(t, err)

		cycle, _ := selfCycle(t, i)

		for n := range heapRunway - 2 {
			_, err = i.Alloc(types.I32(n + 3))
			require.NoError(t, err)
		}
		require.Equal(t, 0, cycle.closed)

		_, err = i.Alloc(types.I32(heapRunway + 1))
		require.NoError(t, err)
		require.Equal(t, 1, cycle.closed)
	})

	t.Run("paces from live set", func(t *testing.T) {
		const capacity = 3 * heapRunway

		i := interp.MustNew(program.New(nil), interp.WithHeap(capacity), interp.WithHeapLimit(capacity))
		defer i.Close()

		for n := range heapRunway + 1 {
			_, err := i.Alloc(types.I32(n))
			require.NoError(t, err)
		}
		for range capacity - heapRunway - 2 {
			selfCycle(t, i)
		}

		_, err := i.Alloc(types.I32(heapRunway + 1))
		require.NoError(t, err)

		cycle, _ := selfCycle(t, i)

		for n := range heapRunway - 2 {
			_, err = i.Alloc(types.I32(n + heapRunway + 2))
			require.NoError(t, err)
		}
		require.Equal(t, 0, cycle.closed)

		_, err = i.Alloc(types.I32(2 * heapRunway))
		require.NoError(t, err)
		require.Equal(t, 0, cycle.closed)

		_, err = i.Alloc(types.I32(2*heapRunway + 1))
		require.NoError(t, err)
		require.Equal(t, 1, cycle.closed)
	})

	t.Run("resets adaptive goal", func(t *testing.T) {
		const capacity = 3 * heapRunway

		i := interp.MustNew(program.New(nil), interp.WithHeap(capacity), interp.WithHeapLimit(4*heapRunway))
		defer i.Close()

		for n := range capacity {
			_, err := i.Alloc(types.I32(n))
			require.NoError(t, err)
		}
		i.Reset()

		cycle, _ := selfCycle(t, i)

		for n := range heapRunway - 1 {
			_, err := i.Alloc(types.I32(n))
			require.NoError(t, err)
		}
		require.Equal(t, 0, cycle.closed)

		_, err := i.Alloc(types.I32(heapRunway - 1))
		require.NoError(t, err)
		require.Equal(t, 1, cycle.closed)
	})
}

func TestWithHeapLimit(t *testing.T) {
	t.Run("releases the handle of a native body whose boxed return finds the heap full once", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		i64 := types.TypeI64()
		body := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{i64}}).Append(
			instr.MustNew(instr.I64_CONST, uint64(1)<<60), instr.MustNew(instr.RETURN)).MustBuild()
		maker := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.NewContinuationType(body.Typ)}}).Append(
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW), instr.MustNew(instr.RETURN)).MustBuild()
		profiler := prof.New()
		vm := interp.MustNew(program.New(nil, program.WithConstants(body, maker)), interp.WithThreshold(1), interp.WithProfiler(profiler), interp.WithHeapLimit(64))
		defer vm.Close()
		fn, err := vm.Const(1)
		require.NoError(t, err)
		results := make([]types.Boxed, 1)
		poll(t, func() bool {
			_, _, err := vm.Invoke(context.Background(), fn, nil, results)
			require.NoError(t, err)
			_, _, err = vm.Resume(context.Background(), results[0], nil, results)
			require.NoError(t, err)
			vm.Heap().Release(results[0])
			vm.Flush()
			return nativeEntries(profiler) > 10
		})
		callee, err := vm.Const(0)
		require.NoError(t, err)
		count := vm.Heap().Count(callee.Ref())
		_, _, err = vm.Invoke(context.Background(), fn, nil, results)
		require.NoError(t, err)
		cont := results[0]
		for {
			if _, err := vm.Alloc(types.String("x")); err != nil {
				break
			}
		}

		_, _, err = vm.Resume(context.Background(), cont, nil, results)
		require.ErrorIs(t, err, interp.ErrHeapExhausted)
		require.Zero(t, vm.Heap().Count(cont.Ref()), "the handle")
		require.Equal(t, count, vm.Heap().Count(callee.Ref()), "the callee")
	})

	// concats joins the joins of the constant string with itself.
	concats := func(b *instr.Builder) {
		b.Emit(instr.CONST_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.STRING_CONCAT)
		b.Emit(instr.CONST_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.STRING_CONCAT)
		b.Emit(instr.STRING_CONCAT)
	}

	t.Run("leaves every operand counted when an allocation traps", func(t *testing.T) {
		arr, rec := types.NewArrayType(types.TypeAny()), types.NewStructType(types.NewStructField(types.TypeAny()), types.NewStructField(types.TypeAny()))
		capture := types.NewFunctionBuilder(&types.FunctionType{}).Captures(types.TypeAny()).Append(instr.MustNew(instr.RETURN)).MustBuild()
		tests := []struct {
			name  string
			limit int
			build func(b *instr.Builder)
			// extra is a constant beside the string at index 0.
			extra []types.Value
		}{
			{name: "array.new", limit: 2, build: func(b *instr.Builder) {
				b.Emit(instr.CONST_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.I32_CONST, 2).Emit(instr.ARRAY_NEW, 0)
			}},
			{name: "struct.new", limit: 2, build: func(b *instr.Builder) {
				b.Emit(instr.CONST_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.STRUCT_NEW, 1)
			}},
			{name: "array.slice", limit: 3, build: func(b *instr.Builder) {
				b.Emit(instr.CONST_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.I32_CONST, 2).Emit(instr.ARRAY_NEW, 0)
				b.Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_SLICE)
			}},
			{name: "closure.new", limit: 3, extra: []types.Value{capture}, build: func(b *instr.Builder) {
				b.Emit(instr.CONST_GET, 0).Emit(instr.CONST_GET, 1).Emit(instr.CLOSURE_NEW)
			}},
			{name: "string.concat of two constants", limit: 2, build: concats},
			{name: "a second string.concat", limit: 3, build: concats},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				b := instr.NewBuilder()
				tt.build(b)
				code, err := b.Assemble()
				require.NoError(t, err)
				consts := append([]types.Value{types.String("s")}, tt.extra...)
				vm := interp.MustNew(program.New(code, program.WithConstants(consts...), program.WithTypes(arr, rec)),
					interp.WithThreshold(-1), interp.WithHeapLimit(tt.limit))
				defer vm.Close()

				require.ErrorIs(t, vm.Run(context.Background()), interp.ErrHeapExhausted)
				text, err := vm.Const(0)
				require.NoError(t, err)
				for vm.Len() > 0 {
					word, err := vm.PopBoxed()
					require.NoError(t, err)
					if word.Kind() == types.KindRef {
						require.NoError(t, vm.Release(word.Ref()))
					}
				}
				count, err := vm.RefCount(text.Ref())
				require.NoError(t, err)
				require.Equal(t, 1, count)
			})
		}
	})

	t.Run("delivers exhaustion raised at the limit to a handler", func(t *testing.T) {
		b := instr.NewBuilder()
		start, end, catch := b.Label(), b.Label(), b.Label()
		b.Bind(start)
		concats(b)
		b.Bind(end)
		b.Bind(catch).Emit(instr.ERROR_CODE)
		b.Try(start, end, catch, 0)
		code, err := b.Assemble()
		require.NoError(t, err)
		vm := interp.MustNew(program.New(code, program.WithConstants(types.String("s")), program.WithHandlers(b.Handlers()...)),
			interp.WithThreshold(-1), interp.WithHeapLimit(2))
		defer vm.Close()

		require.NoError(t, vm.Run(context.Background()))
		got, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(interp.ErrorCode(interp.ErrHeapExhausted)), got)
	})

	t.Run("reports the trap when its Error does not fit", func(t *testing.T) {
		b := instr.NewBuilder()
		start, end, again, done := b.Label(), b.Label(), b.Label(), b.Label()
		b.Bind(start)
		concats(b)
		b.Bind(end)
		b.Bind(again)
		concats(b)
		b.Bind(done).Emit(instr.NOP)
		b.Try(start, end, again, 0)
		b.Try(again, done, done, 1)
		code, err := b.Assemble()
		require.NoError(t, err)
		vm := interp.MustNew(program.New(code, program.WithConstants(types.String("s")), program.WithHandlers(b.Handlers()...)),
			interp.WithThreshold(-1), interp.WithHeapLimit(2))
		defer vm.Close()

		require.ErrorIs(t, vm.Run(context.Background()), interp.ErrHeapExhausted)
	})

	t.Run("rejects live heap at limit", func(t *testing.T) {
		prog := program.New([]instr.Instruction{instr.MustNew(instr.I64_CONST, 1<<60|1)})
		i := interp.MustNew(prog, interp.WithHeapLimit(1))
		defer i.Close()

		require.ErrorIs(t, i.Run(context.Background()), interp.ErrHeapExhausted)
	})

	t.Run("preserves host-owned reference", func(t *testing.T) {
		i := interp.MustNew(program.New(nil), interp.WithHeap(2), interp.WithHeapLimit(2))
		defer i.Close()

		value := &trackedValue{}
		addr, err := i.Alloc(value)
		require.NoError(t, err)
		_, err = i.Alloc(types.String("blocked"))
		require.ErrorIs(t, err, interp.ErrHeapExhausted)
		got, err := i.Load(addr)
		require.NoError(t, err)
		require.Same(t, value, got)
		require.Equal(t, 0, value.closed)
		require.NoError(t, i.Release(addr))
		require.Equal(t, 1, value.closed)
	})

	t.Run("preserves duplicate nested constant edges", func(t *testing.T) {
		const leafAddr = 3

		leaf := &trackedValue{}
		arrayType := types.NewArrayType(types.TypeAny())
		mid := &types.ArrayLiteral{Typ: arrayType, Elems: []types.Value{leaf}}
		root := &types.ArrayLiteral{Typ: arrayType, Elems: []types.Value{mid, mid}}
		prog := program.New(nil, program.WithConstants(root))
		i := interp.MustNew(prog, interp.WithHeap(4), interp.WithHeapLimit(4))
		defer i.Close()

		_, err := i.Alloc(types.String("blocked"))
		require.ErrorIs(t, err, interp.ErrHeapExhausted)
		got, err := i.Load(leafAddr)
		require.NoError(t, err)
		require.Same(t, leaf, got)
		require.Equal(t, 0, leaf.closed)

		i.Reset()
		_, err = i.Alloc(types.String("blocked again"))
		require.ErrorIs(t, err, interp.ErrHeapExhausted)
		got, err = i.Load(leafAddr)
		require.NoError(t, err)
		require.Same(t, leaf, got)
		require.Equal(t, 0, leaf.closed)
	})

	t.Run("collects unreachable cycle", func(t *testing.T) {
		i := interp.MustNew(program.New(nil), interp.WithHeap(3), interp.WithHeapLimit(3))
		defer i.Close()

		left := &trackedValue{}
		leftAddr, err := i.Alloc(left)
		require.NoError(t, err)
		right := &trackedValue{}
		rightAddr, err := i.Alloc(right)
		require.NoError(t, err)
		left.refs = []types.Ref{types.Ref(rightAddr)}
		right.refs = []types.Ref{types.Ref(leftAddr)}
		_, err = i.Retain(rightAddr)
		require.NoError(t, err)
		_, err = i.Retain(leftAddr)
		require.NoError(t, err)
		require.NoError(t, i.Release(leftAddr))
		require.NoError(t, i.Release(rightAddr))

		addr, err := i.Alloc(types.String("reused"))
		require.NoError(t, err)
		require.Equal(t, 1, left.closed)
		require.Equal(t, 1, right.closed)
		require.NoError(t, i.Release(addr))
	})

	t.Run("preserves host-rooted cycle", func(t *testing.T) {
		i := interp.MustNew(program.New(nil), interp.WithHeap(3), interp.WithHeapLimit(3))
		defer i.Close()

		left := &trackedValue{}
		leftAddr, err := i.Alloc(left)
		require.NoError(t, err)
		right := &trackedValue{}
		rightAddr, err := i.Alloc(right)
		require.NoError(t, err)
		left.refs = []types.Ref{types.Ref(rightAddr)}
		right.refs = []types.Ref{types.Ref(leftAddr)}
		_, err = i.Retain(rightAddr)
		require.NoError(t, err)
		_, err = i.Retain(leftAddr)
		require.NoError(t, err)
		require.NoError(t, i.Release(rightAddr))

		_, err = i.Alloc(types.String("blocked"))
		require.ErrorIs(t, err, interp.ErrHeapExhausted)
		got, err := i.Load(leftAddr)
		require.NoError(t, err)
		require.Same(t, left, got)
		got, err = i.Load(rightAddr)
		require.NoError(t, err)
		require.Same(t, right, got)
		require.Equal(t, 0, left.closed)
		require.Equal(t, 0, right.closed)

		require.NoError(t, i.Release(leftAddr))
		addr, err := i.Alloc(types.String("reused"))
		require.NoError(t, err)
		require.Equal(t, 1, left.closed)
		require.Equal(t, 1, right.closed)
		require.NoError(t, i.Release(addr))
	})

	t.Run("collects self cycle", func(t *testing.T) {
		i := interp.MustNew(program.New(nil), interp.WithHeap(2), interp.WithHeapLimit(2))
		defer i.Close()

		value, _ := selfCycle(t, i)

		reused, err := i.Alloc(types.String("reused"))
		require.NoError(t, err)
		require.Equal(t, 1, value.closed)
		require.NoError(t, i.Release(reused))
	})

	t.Run("collects duplicate cycle edges", func(t *testing.T) {
		i := interp.MustNew(program.New(nil), interp.WithHeap(3), interp.WithHeapLimit(3))
		defer i.Close()

		left := &trackedValue{}
		leftAddr, err := i.Alloc(left)
		require.NoError(t, err)
		right := &trackedValue{}
		rightAddr, err := i.Alloc(right)
		require.NoError(t, err)
		left.refs = []types.Ref{types.Ref(rightAddr), types.Ref(rightAddr)}
		right.refs = []types.Ref{types.Ref(leftAddr)}
		_, err = i.Retain(rightAddr)
		require.NoError(t, err)
		_, err = i.Retain(rightAddr)
		require.NoError(t, err)
		_, err = i.Retain(leftAddr)
		require.NoError(t, err)
		require.NoError(t, i.Release(leftAddr))
		require.NoError(t, i.Release(rightAddr))

		reused, err := i.Alloc(types.String("reused"))
		require.NoError(t, err)
		require.Equal(t, 1, left.closed)
		require.Equal(t, 1, right.closed)
		require.NoError(t, i.Release(reused))
	})

	t.Run("settles dead edges to live object", func(t *testing.T) {
		i := interp.MustNew(program.New(nil), interp.WithHeap(4), interp.WithHeapLimit(4))
		defer i.Close()

		left := &trackedValue{}
		leftAddr, err := i.Alloc(left)
		require.NoError(t, err)
		right := &trackedValue{}
		rightAddr, err := i.Alloc(right)
		require.NoError(t, err)
		live := &trackedValue{}
		liveAddr, err := i.Alloc(live)
		require.NoError(t, err)
		left.refs = []types.Ref{types.Ref(rightAddr), types.Ref(liveAddr)}
		right.refs = []types.Ref{types.Ref(leftAddr)}
		_, err = i.Retain(rightAddr)
		require.NoError(t, err)
		_, err = i.Retain(liveAddr)
		require.NoError(t, err)
		_, err = i.Retain(leftAddr)
		require.NoError(t, err)
		require.NoError(t, i.Release(leftAddr))
		require.NoError(t, i.Release(rightAddr))

		reused, err := i.Alloc(types.String("reused"))
		require.NoError(t, err)
		require.Equal(t, 1, left.closed)
		require.Equal(t, 1, right.closed)
		got, err := i.Load(liveAddr)
		require.NoError(t, err)
		require.IsType(t, live, got)
		require.Same(t, live, got)
		require.Equal(t, 0, live.closed)
		require.NoError(t, i.Release(liveAddr))
		require.Equal(t, 1, live.closed)
		require.NoError(t, i.Release(reused))
	})

	t.Run("reads a map key beyond the inline range natively where threaded reads it", func(t *testing.T) {
		testenv.MustHaveJIT(t)

		typ := types.NewMapType(types.TypeI64(), types.TypeI32())
		prog := mapProgramFrom(typ, func(b *instr.Builder) {
			b.Emit(instr.I32_CONST, 8).Emit(instr.MAP_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 0)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I64_CONST, 1<<50).Emit(instr.I32_CONST, 7).Emit(instr.MAP_SET)
		}, 3000, nil, nil, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 0).Emit(instr.I64_CONST, 1<<50).Emit(instr.MAP_GET).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
		})
		limit := fits(t, prog)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler), interp.WithHeapLimit(limit))
		defer vm.Close()
		warm(t, vm, profiler)
		vm.Flush()
		entered := nativeEntries(profiler)
		require.NoError(t, vm.Run(context.Background()))
		vm.Flush()
		require.Greater(t, nativeEntries(profiler), entered)
		got, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(7*3000*1000+1), got)
	})

	t.Run("fails a native STRUCT_NEW_DEFAULT where threaded fails", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		prog := links(2000, -1, true)

		limit := fits(t, prog)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler), interp.WithHeapLimit(limit))
		defer vm.Close()
		warm(t, vm, profiler)
		vm.Flush()
		deopts, _ := profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "deopt"})
		require.NoError(t, vm.Run(context.Background()))
		vm.Flush()
		after, _ := profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "deopt"})
		require.Equal(t, deopts, after)
		vm.Reset()

		shortProfiler := prof.New()
		short := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(shortProfiler), interp.WithHeapLimit(limit-1))
		defer short.Close()
		warm(t, short, shortProfiler)
		require.ErrorIs(t, short.Run(context.Background()), interp.ErrHeapExhausted)

		threaded := interp.MustNew(prog, interp.WithThreshold(-1), interp.WithHeapLimit(limit-1))
		defer threaded.Close()
		require.ErrorIs(t, threaded.Run(context.Background()), interp.ErrHeapExhausted)
		require.Equal(t, liveOf(threaded), liveOf(short))
	})

	t.Run("fails a native ARRAY_NEW_DEFAULT where threaded fails", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		prog := chains(2000, 0, 1, 1)

		limit := fits(t, prog)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler), interp.WithHeapLimit(limit))
		defer vm.Close()
		warm(t, vm, profiler)
		vm.Flush()
		entered := nativeEntries(profiler)
		require.NoError(t, vm.Run(context.Background()))
		vm.Flush()
		require.Greater(t, nativeEntries(profiler), entered)
		vm.Reset()

		shortProfiler := prof.New()
		short := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(shortProfiler), interp.WithHeapLimit(limit-1))
		defer short.Close()
		warm(t, short, shortProfiler)
		require.ErrorIs(t, short.Run(context.Background()), interp.ErrHeapExhausted)

		threaded := interp.MustNew(prog, interp.WithThreshold(-1), interp.WithHeapLimit(limit-1))
		defer threaded.Close()
		require.ErrorIs(t, threaded.Run(context.Background()), interp.ErrHeapExhausted)
		require.Equal(t, liveOf(threaded), liveOf(short))
	})
}

func TestWithTick(t *testing.T) {
	calls := 0
	prog := program.New([]instr.Instruction{
		instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.I32_CONST, 4),
	})
	i := interp.MustNew(prog, interp.WithTick(2), interp.WithHook(func(i *interp.Interpreter) error {
		calls++
		return nil
	}))
	defer i.Close()

	require.NoError(t, i.Run(context.Background()))
	require.Equal(t, 2, calls)
}

func TestWithScheduler(t *testing.T) {
	i32 := types.TypeI32()
	ask := &types.Tag{Name: "ask", Type: &types.FunctionType{Returns: []types.Type{i32}}}
	// topLevel is a program whose top-level code is emit, with the ask tag.
	topLevel := func(t *testing.T, emit func(b *instr.Builder), opts ...func(*program.Program)) *program.Program {
		t.Helper()
		b := instr.NewBuilder()
		emit(b)
		code, err := b.Assemble()
		require.NoError(t, err)
		return program.New(code, append(opts, program.WithTags(ask), program.WithHandlers(b.Handlers()...))...)
	}
	run := func(t *testing.T, prog *program.Program, s interp.Scheduler, opts ...interp.Option) *interp.Interpreter {
		t.Helper()
		vm := interp.MustNew(prog, append(opts, interp.WithScheduler(s))...)
		t.Cleanup(func() { require.NoError(t, vm.Close()) })
		return vm
	}
	twice := func(b *instr.Builder) {
		b.Emit(instr.SUSPEND, 0).Emit(instr.SUSPEND, 0).Emit(instr.I32_ADD)
	}

	t.Run("serves the suspensions of the top level and leaves its result", func(t *testing.T) {
		vm := run(t, topLevel(t, twice), &askScheduler{reply: 7})

		require.NoError(t, vm.Run(context.Background()))
		got, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(14), got)
	})

	t.Run("serves a suspension inside a callee of the top level", func(t *testing.T) {
		callee := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{i32}}).Append(
			instr.MustNew(instr.SUSPEND, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)).MustBuild()
		prog := topLevel(t, func(b *instr.Builder) { b.Emit(instr.CONST_GET, 0).Emit(instr.CALL) }, program.WithConstants(callee))
		vm := run(t, prog, &askScheduler{reply: 7})

		require.NoError(t, vm.Run(context.Background()))
		got, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(8), got)
	})

	t.Run("lets the top level catch what the scheduler throws", func(t *testing.T) {
		prog := topLevel(t, func(b *instr.Builder) {
			from, to, catch, end := b.Label(), b.Label(), b.Label(), b.Label()
			b.Bind(from).Emit(instr.SUSPEND, 0).Emit(instr.DROP)
			b.Bind(to).Emit(instr.I32_CONST, 0).Br(end)
			b.Bind(catch).Emit(instr.DROP).Emit(instr.I32_CONST, 99)
			b.Bind(end)
			b.Try(from, to, catch, 0)
		})
		vm := run(t, prog, &askScheduler{code: 5, at: 1})

		require.NoError(t, vm.Run(context.Background()))
		got, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(99), got)
	})

	t.Run("leaves every value the top level leaves in the order it would without one", func(t *testing.T) {
		emit := func(b *instr.Builder) { b.Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 2) }
		plain := interp.MustNew(topLevel(t, emit))
		t.Cleanup(func() { require.NoError(t, plain.Close()) })
		require.NoError(t, plain.Run(context.Background()))
		vm := run(t, topLevel(t, emit), &askScheduler{})
		require.NoError(t, vm.Run(context.Background()))

		require.Equal(t, plain.Len(), vm.Len())
		for range plain.Len() {
			want, err := plain.Pop()
			require.NoError(t, err)
			got, err := vm.Pop()
			require.NoError(t, err)
			require.Equal(t, want, got)
		}
	})

	t.Run("returns the scheduler's error, refuses a later Run until Reset, and runs once per Reset", func(t *testing.T) {
		boom := errors.New("boom")
		prog := topLevel(t, func(b *instr.Builder) {
			twice(b)
			b.Emit(instr.DROP).Emit(instr.GLOBAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.GLOBAL_SET, 0)
		}, program.WithGlobals(i32))
		s := &askScheduler{reply: 7, fail: boom}
		vm := run(t, prog, s)

		require.ErrorIs(t, vm.Run(context.Background()), boom)
		require.ErrorIs(t, vm.Run(context.Background()), interp.ErrInterpreterBusy)

		vm.Reset()
		s.fail = nil
		require.NoError(t, vm.Run(context.Background()))
		got, err := vm.Global(0)
		require.NoError(t, err)
		require.Equal(t, types.BoxI32(1), got)
		require.NoError(t, vm.Run(context.Background()), "a completed top level is not run again")
		got, err = vm.Global(0)
		require.NoError(t, err)
		require.Equal(t, types.BoxI32(1), got)
	})

	t.Run("does not run the top level when the root is thrown at before it starts", func(t *testing.T) {
		prog := topLevel(t, func(b *instr.Builder) { b.Emit(instr.I32_CONST, 1).Emit(instr.GLOBAL_SET, 0) }, program.WithGlobals(i32))
		vm := run(t, prog, &askScheduler{code: 5, at: 0})

		require.Error(t, vm.Run(context.Background()))
		got, err := vm.Global(0)
		require.NoError(t, err)
		require.Equal(t, types.BoxI32(0), got)
	})

	t.Run("leaves no more live values than a top level without a scheduler", func(t *testing.T) {
		plain := interp.MustNew(topLevel(t, func(b *instr.Builder) { b.Emit(instr.I32_CONST, 14) }))
		t.Cleanup(func() { require.NoError(t, plain.Close()) })
		require.NoError(t, plain.Run(context.Background()))
		vm := run(t, topLevel(t, twice), &askScheduler{reply: 7})
		require.NoError(t, vm.Run(context.Background()))

		require.Equal(t, liveOf(plain), liveOf(vm))
	})

	t.Run("gives the native and the threaded tier the same result for a top level that suspends in a loop", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		loop := func(b *instr.Builder) {
			head, done := b.Label(), b.Label()
			b.Bind(head).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 200).Emit(instr.I32_GE_S).BrIf(done)
			b.Emit(instr.SUSPEND, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(head)
			b.Bind(done).Emit(instr.LOCAL_GET, 1)
		}
		prog := topLevel(t, loop, program.WithLocals(i32, i32))
		threaded := run(t, prog, &askScheduler{reply: 7}, interp.WithThreshold(-1))
		require.NoError(t, threaded.Run(context.Background()))
		threadedValue, err := threaded.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(1400), threadedValue)

		profiler := prof.New()
		vm := run(t, prog, &askScheduler{reply: 7}, interp.WithThreshold(1), interp.WithProfiler(profiler))
		poll(t, func() bool {
			require.NoError(t, vm.Run(context.Background()))
			got, perr := vm.Pop()
			require.NoError(t, perr)
			require.Equal(t, threadedValue, got)
			vm.Reset()
			vm.Flush()
			return nativeEntries(profiler) > 0
		})
	})

	t.Run("traps a top-level return as it does without a scheduler", func(t *testing.T) {
		emit := func(b *instr.Builder) { b.Emit(instr.I32_CONST, 1).Emit(instr.RETURN) }
		plain := interp.MustNew(topLevel(t, emit))
		t.Cleanup(func() { require.NoError(t, plain.Close()) })
		require.ErrorIs(t, plain.Run(context.Background()), interp.ErrFrameUnderflow)
		vm := run(t, topLevel(t, emit), &askScheduler{})

		require.ErrorIs(t, vm.Run(context.Background()), interp.ErrFrameUnderflow)
	})

	t.Run("runs an empty top level without a scheduler as the plain one does", func(t *testing.T) {
		s := &countScheduler{}
		vm := run(t, topLevel(t, func(*instr.Builder) {}), s)

		require.NoError(t, vm.Run(context.Background()))
		require.NoError(t, vm.Run(context.Background()))
		require.LessOrEqual(t, s.runs, 1)
	})

	t.Run("accepts a nil context as it does without a scheduler", func(t *testing.T) {
		var ctx context.Context
		s := &countScheduler{}
		vm := run(t, topLevel(t, func(b *instr.Builder) { b.Emit(instr.I32_CONST, 1) }), s)

		require.NoError(t, vm.Run(ctx))
		require.NotNil(t, s.ctx)
	})

	t.Run("refuses the values of a top level that do not fit the stack", func(t *testing.T) {
		prog := topLevel(t, func(b *instr.Builder) { b.Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 2) }, program.WithLocals(i32))
		vm := run(t, prog, &askScheduler{}, interp.WithStack(2))

		require.ErrorIs(t, vm.Run(context.Background()), interp.ErrStackOverflow)
		require.ErrorIs(t, vm.Run(context.Background()), interp.ErrInterpreterBusy)
	})

	t.Run("raises the values of a top level that do not fit the scheduler's results", func(t *testing.T) {
		prog := topLevel(t, func(b *instr.Builder) {
			for range 9 {
				b.Emit(instr.I64_CONST, 1<<60)
			}
		})
		vm := run(t, prog, &countScheduler{})
		live := liveOf(vm)

		require.ErrorIs(t, vm.Run(context.Background()), interp.ErrStackOverflow, "the scheduler's buffer holds 8")
		require.Equal(t, live, liveOf(vm), "the unwound top level released its values")
	})

	t.Run("refuses a root the heap cannot hold", func(t *testing.T) {
		prog := topLevel(t, twice)
		for limit := 0; limit < 64; limit++ {
			vm, err := interp.New(prog, interp.WithScheduler(&askScheduler{reply: 7}), interp.WithHeapLimit(limit))
			if err != nil {
				continue
			}
			err = vm.Run(context.Background())
			require.NoError(t, vm.Close())
			if err == nil {
				continue
			}
			require.ErrorIs(t, err, interp.ErrHeapExhausted)
			return
		}
		t.Fatal("no heap limit admits the program but not its root")
	})

	t.Run("reaches a safepoint across short resumed slices", func(t *testing.T) {
		errSlices := errors.New("slices")
		loop := func(b *instr.Builder) {
			head := b.Label()
			b.Bind(head).Emit(instr.SUSPEND, 0).Emit(instr.DROP).Br(head)
		}

		vm := run(t, topLevel(t, loop), &sliceScheduler{slices: 2000, stop: errSlices}, interp.WithFuel(1), interp.WithThreshold(-1))
		require.ErrorIs(t, vm.Run(context.Background()), interp.ErrFuelExhausted)

		var ticks int
		hooked := run(t, topLevel(t, loop), &sliceScheduler{slices: 200, stop: errSlices},
			interp.WithTick(8), interp.WithThreshold(-1), interp.WithHook(func(*interp.Interpreter) error { ticks++; return nil }))
		require.ErrorIs(t, hooked.Run(context.Background()), errSlices)
		require.Positive(t, ticks)
	})

	t.Run("gives the top level the locals the host set before Run as it does without a scheduler", func(t *testing.T) {
		emit := func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.GLOBAL_SET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.GLOBAL_SET, 1)
		}
		prog := func(t *testing.T) *program.Program {
			return topLevel(t, emit, program.WithLocals(i32, types.TypeString()), program.WithGlobals(i32, types.TypeString()))
		}
		seen := func(t *testing.T, vm *interp.Interpreter) (types.Boxed, types.Value) {
			t.Helper()
			require.NoError(t, vm.SetLocal(0, types.BoxI32(5)))
			addr, err := vm.Alloc(types.String("hi"))
			require.NoError(t, err)
			require.NoError(t, vm.SetLocal(1, types.BoxRef(addr)))
			require.NoError(t, vm.Run(context.Background()))
			scalar, err := vm.Global(0)
			require.NoError(t, err)
			ref, err := vm.Global(1)
			require.NoError(t, err)
			val, err := vm.Load(ref.Ref())
			require.NoError(t, err)
			return scalar, val
		}
		plain := interp.MustNew(prog(t))
		t.Cleanup(func() { require.NoError(t, plain.Close()) })
		wantScalar, wantRef := seen(t, plain)
		vm := run(t, prog(t), &askScheduler{})

		gotScalar, gotRef := seen(t, vm)
		require.Equal(t, wantScalar, gotScalar)
		require.Equal(t, wantRef, gotRef)
		require.Equal(t, liveOf(plain), liveOf(vm))
	})

	t.Run("serves the interpreters of a pool at once", func(t *testing.T) {
		meet := &meetScheduler{askScheduler: askScheduler{reply: 7}, both: make(chan struct{})}
		pool, err := interp.NewPool(topLevel(t, twice), 2, interp.WithScheduler(meet))
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, pool.Close()) })

		type result struct {
			got types.Value
			err error
		}
		results := make(chan result, 2)
		var wg sync.WaitGroup
		for range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				vm, err := pool.Get(context.Background())
				if err != nil {
					results <- result{err: err}
					return
				}
				defer pool.Put(vm)
				if err = vm.Run(context.Background()); err != nil {
					results <- result{err: err}
					return
				}
				got, err := vm.Pop()
				results <- result{got, err}
			}()
		}
		wg.Wait()
		close(results)
		for r := range results {
			require.NoError(t, r.err)
			require.Equal(t, types.I32(14), r.got)
		}
	})
}

func TestWithFuel(t *testing.T) {
	prog := program.New([]instr.Instruction{
		instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_CONST, 2), instr.MustNew(instr.I32_ADD),
	})
	i := interp.MustNew(prog, interp.WithTick(1), interp.WithFuel(2))
	defer i.Close()

	require.ErrorIs(t, i.Run(context.Background()), interp.ErrFuelExhausted)
}

func TestWithThreshold(t *testing.T) {
	t.Run("runs a body a threaded resumer starts or restores in native code with threaded parity", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}}
		item := &types.Tag{Name: "item", Type: &types.FunctionType{Params: []types.Type{types.TypeString()}}}
		typ := &types.FunctionType{Returns: []types.Type{types.TypeI32()}}
		contType := types.NewContinuationType(typ)
		body := func(code ...instr.Instruction) *types.Function {
			return types.NewFunctionBuilder(typ).Append(code...).MustBuild()
		}
		// Constant 0 is the body, 1 a string, 2 a helper that yields 9.
		helper := body(instr.MustNew(instr.I32_CONST, 9), instr.MustNew(instr.SUSPEND, 0), instr.MustNew(instr.RETURN))
		// loop yields 0, 1, and 2 and returns the sum of what it is resumed
		// with.
		loop := func() *types.Function {
			b := types.NewFunctionBuilder(typ).Locals(types.TypeI32(), types.TypeI32())
			top, done := b.Label(), b.Label()
			b.Bind(top).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 3).Emit(instr.I32_GE_S).BrIf(done)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.SUSPEND, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(top)
			b.Bind(done).Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
			return b.MustBuild()
		}()
		// inner resumes the helper under a prompt that takes only item, so
		// its yield crosses that prompt, and adds one to what it returns.
		inner := func() *types.Function {
			b := instr.NewBuilder()
			other := b.Label()
			b.Emit(instr.CONST_GET, 2).Emit(instr.CONT_NEW).Resume([]uint64{1}, other).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.RETURN)
			b.Bind(other).Emit(instr.DROP).Emit(instr.DROP).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
			code, err := b.Assemble()
			require.NoError(t, err)
			return &types.Function{Typ: typ, Code: instr.Marshal(code)}
		}()
		// A body whose suspension no clause of the module takes, or that
		// suspends more than once, runs at the host root alone; so does one
		// that never suspends, whose module code compiles and starts it under
		// its own native RESUME instead.
		bodies := []struct {
			name     string
			fn       *types.Function
			root     bool
			suspends int
		}{
			{"yields an i32 and returns", body(instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.SUSPEND, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)), false, 1},
			{"suspends a string", body(instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.SUSPEND, 1), instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.RETURN)), true, 1},
			{"yields from a helper frame", body(instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.CALL), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)), false, 1},
			{"returns without suspending", body(instr.MustNew(instr.I32_CONST, 8), instr.MustNew(instr.RETURN)), true, 0},
			{"yields from a loop", loop, true, 3},
			{"yields through an inner prompt", inner, false, 1},
		}
		// The module resumes the body under a clause of yield, delivering 41,
		// or leaves the handle on the stack for the host root.
		b := instr.NewBuilder()
		handled, done := b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Resume([]uint64{0}, handled).Br(done)
		b.Bind(handled).Emit(instr.LOCAL_SET, 0).Emit(instr.DROP).Emit(instr.I32_CONST, 41).Emit(instr.LOCAL_GET, 0).Resume(nil)
		b.Bind(done)
		clause, err := b.Assemble()
		require.NoError(t, err)
		root := []instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW)}

		// drive runs prog once and reports what each suspension and the return
		// delivered, the host root resuming a handle it holds a second
		// reference to when shared, and the live values left. It calls mark
		// where the resumes begin: before the Run under a clause, past it at
		// the host root, where the module's own native code is done.
		drive := func(vm *interp.Interpreter, host, shared bool, mark func()) ([]string, int, error) {
			vm.Reset()
			if !host {
				mark()
			}
			if err := vm.Run(context.Background()); err != nil {
				return nil, 0, err
			}
			var trace []string
			if !host {
				v, err := vm.Pop()
				trace = append(trace, fmt.Sprint(v))
				vm.Flush()
				return trace, liveOf(vm), err
			}
			cont, err := vm.PopBoxed()
			if err != nil {
				return nil, 0, err
			}
			if shared {
				vm.Heap().Retain(cont)
				defer vm.Heap().Release(cont)
			}
			mark()
			values, args := make([]types.Boxed, 2), []types.Boxed(nil)
			for {
				n, tag, err := vm.Resume(context.Background(), cont, args, values)
				if err != nil {
					return nil, 0, err
				}
				if tag == nil {
					return append(trace, fmt.Sprint(values[:n])), liveOf(vm), nil
				}
				var got any
				if err := vm.Unmarshal(values[0], &got); err != nil {
					return nil, 0, err
				}
				trace = append(trace, tag.Name, fmt.Sprint(got))
				vm.Heap().Release(values[0])
				cont, args = values[n-1], nil
				if tag == yield {
					args = []types.Boxed{types.BoxI32(41)}
				}
			}
		}
		type outcome struct {
			name  string
			trace []string
			live  int
		}
		var want, got []outcome
		for _, tt := range bodies {
			for _, mode := range []struct {
				name         string
				host, shared bool
			}{{"under a clause", false, false}, {"at the host root", true, false}, {"at the host root over a shared handle", true, true}} {
				if tt.root && !mode.host {
					continue
				}
				code := clause
				if mode.host {
					code = root
				}
				prog := program.New(code, program.WithTags(yield, item), program.WithConstants(tt.fn, types.String("s"), helper),
					program.WithLocals(contType))
				threaded := interp.MustNew(prog, interp.WithThreshold(-1))
				t.Cleanup(func() { require.NoError(t, threaded.Close()) })
				wantTrace, wantLive, err := drive(threaded, mode.host, mode.shared, func() {})
				require.NoError(t, err)
				want = append(want, outcome{tt.name + " " + mode.name, wantTrace, wantLive})

				profiler := prof.New()
				vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
				t.Cleanup(func() { require.NoError(t, vm.Close()) })
				// steady drives vm once with threaded parity and reports
				// whether each resume entered native code once and took no
				// deopt, call, or RESUME exit: the body started and
				// restored natively, and its helper, suspension, and return
				// stayed native. A body threaded code runs takes none of
				// these entries, and its helper's suspension would cross a
				// Go entry. Under the module's clause only the start enters:
				// its second RESUME takes no tag the body may suspend.
				resumes := tt.suspends + 1
				if !mode.host {
					resumes = 1
				}
				var trace []string
				var live int
				// Every warm drive starts the body natively and stays native.
				streak(t, 5, func() bool {
					var entries float64
					var before map[string]float64
					trace, live, err = drive(vm, mode.host, mode.shared, func() {
						vm.Flush()
						entries, before = nativeEntries(profiler), exitsOf(profiler)
					})
					if err != nil || !slices.Equal(trace, wantTrace) || live != wantLive {
						return true
					}
					vm.Flush()
					after := exitsOf(profiler)
					for _, kind := range []string{"deopt", "call", "resume"} {
						if after[kind] != before[kind] {
							return false
						}
					}
					return nativeEntries(profiler)-entries == float64(resumes)
				})
				require.NoError(t, err)
				got = append(got, outcome{tt.name + " " + mode.name, trace, live})
			}
		}
		require.Equal(t, want, got)
	})

	// A trap arm that holds a fresh array never returns or completes, so it
	// must not make a return over owned values decline the unit.
	// The trap arm is in a function a refused module loop calls.
	t.Run("reports threaded's heap exhaustion from a callout with threaded's counts", func(t *testing.T) {
		testenv.MustHaveJIT(t)

		b := instr.NewBuilder()
		loop, inner, next := b.Label(), b.Label(), b.Label()
		b.Bind(loop)
		b.Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW_DEFAULT, 0).Emit(instr.DUP)
		b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.ARRAY_SET)
		b.Emit(instr.LOCAL_SET, 0)
		b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1)
		b.Bind(inner)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 8).Emit(instr.I32_GE_S).BrIf(next)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		b.Br(inner)
		b.Bind(next)
		b.Br(loop)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.TypeAny(), types.TypeI32()), program.WithTypes(types.NewArrayType(types.TypeAny())))

		threaded := interp.MustNew(prog, interp.WithThreshold(-1), interp.WithHeapLimit(300))
		defer threaded.Close()
		wantErr := threaded.Run(context.Background())
		require.ErrorIs(t, wantErr, interp.ErrHeapExhausted)

		wantCounts := make([]int, threaded.HeapLen()-1)
		for j := range wantCounts {
			wantCounts[j], _ = threaded.RefCount(j + 1)
		}

		var runErr error
		var bridges float64
		var counts []int
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler), interp.WithHeapLimit(300))
		defer vm.Close()
		poll(t, func() bool {
			runErr = vm.Run(context.Background())
			counts = make([]int, vm.HeapLen()-1)
			for j := range counts {
				counts[j], _ = vm.RefCount(j + 1)
			}
			vm.Reset()
			vm.Flush()
			bridges, _ = profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "bridge"})
			return bridges > 0
		})
		require.Equal(t, wantErr, runErr)
		require.Equal(t, wantCounts, counts)
	})

	t.Run("runs a hot function natively by default", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		prog := fibCallsProgram(20)
		want := runProgram(t, prog)

		var runErr, popErr error
		var result types.Value
		var entries float64
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithProfiler(profiler))
		defer vm.Close()
		poll(t, func() bool {
			runErr = vm.Run(context.Background())
			if runErr != nil {
				return true
			}
			result, popErr = vm.Pop()
			if popErr != nil {
				return true
			}
			vm.Reset()
			vm.Flush()
			entries = nativeEntries(profiler)
			return entries > 0
		})
		require.NoError(t, runErr)
		require.NoError(t, popErr)
		require.Equal(t, want, result)
	})

	t.Run("enters native code within one long profiled Run by default", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		// 2048 calls of fib(15) are 4,040,704 frame entries: one Run outlasts
		// the automatic policy's 2^21 dormancy and then a compile.
		prog := fibCallsProgram(2048)
		want := runProgram(t, prog)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithProfiler(profiler), interp.WithQueue(0))
		defer vm.Close()
		require.NoError(t, vm.Run(context.Background()))
		got, err := vm.Pop()
		require.NoError(t, err)
		vm.Flush()

		require.Equal(t, want, got)
		require.Greater(t, nativeEntries(profiler), float64(0))
	})

	t.Run("enters native code within one long Run without safepoints by default", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		// Each program outlasts the automatic policy's 2^21 dormancy and then
		// a compile: 2048 calls of fib(15) are 4,040,704 frame entries, and
		// 4<<20 iterations are as many back edges and more.
		for _, prog := range []*program.Program{
			fibCallsProgram(2048),
			iterativeFibProgram(t, 4<<20),
		} {
			want := runProgram(t, prog)

			profiler := prof.New()
			vm := interp.MustNew(prog, interp.WithProfiler(profiler), interp.WithTick(1<<30), interp.WithQueue(0))
			require.NoError(t, vm.Run(context.Background()))
			got, err := vm.Pop()
			require.NoError(t, err)
			vm.Flush()
			require.NoError(t, vm.Close())

			require.Equal(t, want, got)
			require.Greater(t, nativeEntries(profiler), float64(0))
		}
	})

	t.Run("enters native code under a hook or fuel", func(t *testing.T) {
		testenv.MustHaveJIT(t)

		b := instr.NewBuilder()
		b.Emit(instr.I32_CONST, 20).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		code, err := b.Assemble()
		require.NoError(t, err)
		for _, prog := range []*program.Program{
			fibCallsProgram(64),
			// 1<<12 back edges span 32 safepoint ticks.
			iterativeFibProgram(t, 1<<12),
			program.New(code, program.WithConstants(fibFunction())),
		} {
			want := runProgram(t, prog)
			for _, opt := range []interp.Option{
				interp.WithHook(func(*interp.Interpreter) error { return nil }),
				interp.WithFuel(math.MaxUint64),
			} {
				profiler := prof.New()
				vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler), opt)
				var runErr, popErr error
				var result types.Value
				run := func() bool {
					if runErr = vm.Run(context.Background()); runErr == nil {
						result, popErr = vm.Pop()
					}
					vm.Reset()
					vm.Flush()
					return runErr == nil && popErr == nil && result == want
				}
				poll(t, func() bool {
					return !run() || nativeEntries(profiler) > 0
				})

				for range 64 {
					if !run() {
						break
					}
				}
				require.NoError(t, vm.Close())
				require.NoError(t, runErr)
				require.NoError(t, popErr)
				require.Equal(t, want, result)
			}
		}
	})

	t.Run("exhausts fuel inside a native loop", func(t *testing.T) {
		testenv.MustHaveJIT(t)

		prog := iterativeFibProgram(t, 1<<22)
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler), interp.WithFuel(1<<20))
		defer vm.Close()
		var runErr error
		poll(t, func() bool {
			runErr = vm.Run(context.Background())
			vm.Reset()
			vm.Flush()
			return runErr != interp.ErrFuelExhausted || nativeEntries(profiler) > 0
		})
		require.Equal(t, interp.ErrFuelExhausted, runErr)
	})

	t.Run("shows a hook threaded state inside a native loop and keeps its writes", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		const n = 1 << 20
		prog := iterativeFibProgram(t, n)
		// The loop header follows the three local initializations; the
		// locals hold through its exit test, the next four instructions.
		var bounds [11]int
		k := 1
		instr.ForEach(prog.Code, func(ip int, inst instr.Instruction) bool {
			bounds[k] = ip + inst.Width()
			k++
			return k < len(bounds)
		})
		require.Equal(t, len(bounds), k)
		header, body := bounds[6], bounds[10]
		fibs := make([]int32, n+2)
		fibs[1] = 1
		for k := 2; k < len(fibs); k++ {
			fibs[k] = fibs[k-1] + fibs[k-2]
		}

		seen, stop, at, torn := 0, -1, 0, false
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler), interp.WithHook(func(vm *interp.Interpreter) error {
			ip := vm.IP()
			if ip < header || ip > body || stop >= 0 {
				return nil
			}
			var locals [3]int32
			for slot := range locals {
				v, err := vm.Local(slot)
				if err != nil {
					return err
				}
				locals[slot] = v.I32()
			}
			i := locals[0]
			torn = torn || i < 0 || i >= n || locals[1] != fibs[i] || locals[2] != fibs[i+1]
			if seen++; seen == 64 {
				stop, at = int(i), ip
				return vm.SetLocal(0, types.BoxI32(n))
			}
			return nil
		}))
		defer vm.Close()
		var runErr, popErr error
		var result types.Value
		run := func() {
			seen, stop = 0, -1
			if runErr = vm.Run(context.Background()); runErr == nil {
				result, popErr = vm.Pop()
			}
			vm.Reset()
			vm.Flush()
		}
		poll(t, func() bool {
			run()
			return runErr != nil || popErr != nil || nativeEntries(profiler) > 0
		})
		entries := nativeEntries(profiler)
		run()

		require.NoError(t, runErr)
		require.NoError(t, popErr)
		require.Greater(t, nativeEntries(profiler), entries)
		require.False(t, torn)
		require.Positive(t, stop)
		want := fibs[stop+1]
		if at == header {
			want = fibs[stop]
		}
		require.Equal(t, types.I32(want), result)
	})

	t.Run("shows a hook the native callers of a call it runs", func(t *testing.T) {
		testenv.MustHaveJIT(t)

		g := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
		g.Append(refuse()...)
		g.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.RETURN))
		f := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).
			Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL), instr.MustNew(instr.RETURN)).
			MustBuild()
		b := instr.NewBuilder()
		loop, done := b.Label(), b.Label()
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1<<12).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 1)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32()), program.WithConstants(f, g.MustBuild()))

		resume, found := 0, false
		instr.ForEach(prog.Code[resume:], func(offset int, inst instr.Instruction) bool {
			if inst.Opcode() == instr.CALL {
				resume += offset
				found = true
				return false
			}
			return true
		})
		require.True(t, found)
		resume++

		ips := map[int]int{}
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithTick(2), interp.WithProfiler(profiler), interp.WithHook(func(vm *interp.Interpreter) error {
			callee, err := vm.Const(1)
			if err != nil || vm.Func() != callee.Ref() {
				return err
			}
			_, ip, err := vm.Frame(2)
			ips[ip]++
			return err
		}))
		defer vm.Close()
		var runErr error
		poll(t, func() bool {
			runErr = vm.Run(context.Background())
			vm.Reset()
			vm.Flush()
			return runErr != nil || nativeEntries(profiler) > 0
		})
		require.NoError(t, runErr)
		clear(ips)
		require.NoError(t, vm.Run(context.Background()))

		require.Equal(t, []int{resume}, slices.Collect(maps.Keys(ips)))
	})

	t.Run("stops a Run with a hook's error inside native code", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		prog := iterativeFibProgram(t, 1<<20)
		stop := errors.New("stop")
		calls := 0
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler), interp.WithHook(func(*interp.Interpreter) error {
			if calls++; calls == 256 {
				return stop
			}
			return nil
		}))
		defer vm.Close()
		var runErr error
		poll(t, func() bool {
			calls = 0
			runErr = vm.Run(context.Background())
			vm.Reset()
			vm.Flush()
			return runErr != stop || nativeEntries(profiler) > 0
		})
		require.Equal(t, stop, runErr)
	})

	t.Run("runs WithTick(1) exactly, without native code", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		prog := iterativeFibProgram(t, 1<<12)
		count := func(opts ...interp.Option) int {
			calls := 0
			vm := interp.MustNew(prog, append(opts, interp.WithTick(1), interp.WithHook(func(*interp.Interpreter) error {
				calls++
				return nil
			}))...)
			defer vm.Close()
			for range 8 {
				require.NoError(t, vm.Run(context.Background()))
				vm.Reset()
			}
			return calls
		}
		want := count(interp.WithThreshold(-1))

		profiler := prof.New()
		got := count(interp.WithThreshold(1), interp.WithProfiler(profiler))

		require.Equal(t, want, got)
		require.Zero(t, nativeEntries(profiler))
	})

	t.Run("learns the callee of a dynamic call to a gated function or a closure from its deopt by default", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		// 2000 calls are 7 times the automatic policy's 256-call floor, so
		// each run's site is hot, and 16 runs repeat the site's learned callee.
		const n, runs = 2000, 16

		// loop(acc, f) calls f(acc) n times; inc and dec are short enough that
		// the automatic policy gates their CALL hook, and a closure's threaded
		// CALL has none: neither records its callee.
		loop := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeAny()}, Returns: []types.Type{types.TypeI32()}})
		loop.Locals(types.TypeI32())
		head, done := loop.Label(), loop.Label()
		loop.Bind(head)
		loop.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, n).Emit(instr.I32_GE_S).BrIf(done)
		loop.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.CALL).Emit(instr.LOCAL_SET, 0)
		loop.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2).Br(head)
		loop.Bind(done).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
		apply := loop.MustBuild()

		for _, closure := range []bool{false, true} {
			b := instr.NewBuilder()
			b.Emit(instr.I32_CONST, 0).Emit(instr.GLOBAL_GET, 0)
			if closure {
				b.Emit(instr.CLOSURE_NEW)
			}
			b.Emit(instr.CONST_GET, 0).Emit(instr.CALL)
			code, err := b.Assemble()
			require.NoError(t, err)
			prog := program.New(code, program.WithGlobals(types.TypeAny()),
				program.WithConstants(apply, incFunction(), decFunction()))

			profiler := prof.New()
			vm := interp.MustNew(prog, interp.WithThreshold(0), interp.WithProfiler(profiler))
			defer vm.Close()
			call := func(c int) (types.Value, error) {
				defer vm.Flush()
				defer vm.Reset()
				callee, err := vm.Const(c)
				if err != nil {
					return nil, err
				}
				if err = vm.SetGlobal(0, callee); err != nil {
					return nil, err
				}
				if err = vm.Run(context.Background()); err != nil {
					return nil, err
				}
				return vm.Pop()
			}
			deopts := func() float64 { return exitsOf(profiler)["deopt"] }

			var got types.Value
			poll(t, func() bool {
				got, err = call(1)
				return err != nil || got != types.I32(n) || nativeEntries(profiler) > 0
			})
			require.NoError(t, err)
			require.Equal(t, types.I32(n), got)
			before := deopts()
			for range runs {
				got, err = call(1)
				require.NoError(t, err)
				require.Equal(t, types.I32(n), got)
			}
			require.LessOrEqual(t, deopts()-before, float64(1), "closure=%v: the one deopt at the unseen site teaches it", closure)

			before = deopts()
			for range runs {
				got, err = call(2)
				require.NoError(t, err)
				require.Equal(t, types.I32(-n), got)
			}
			require.LessOrEqual(t, deopts()-before, float64(2), "closure=%v: a second callee's miss makes the site generic", closure)
		}
	})

	t.Run("recompiles a invalidated function only after more calls than its first compile", func(t *testing.T) {
		testenv.MustHaveJIT(t)

		inc := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
		inc.Append(refuse()...)
		inc.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN))
		dec := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
		dec.Append(refuse()...)
		dec.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_SUB), instr.MustNew(instr.RETURN))
		b := instr.NewBuilder()
		b.Emit(instr.I32_CONST, 7).Emit(instr.GLOBAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithGlobals(types.TypeAny()),
			program.WithConstants(applyFunction(), inc.MustBuild(), dec.MustBuild()))

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(0), interp.WithProfiler(profiler))
		defer vm.Close()
		// calls runs the program with callee constant c until apply has
		// compiled ok compiles in total, and returns how many calls it took.
		const step = 8
		var runErr error
		calls := func(c, ok int) int {
			callee, err := vm.Const(c)
			require.NoError(t, err)
			n := 0
			poll(t, func() bool {
				for range step {

					if runErr = vm.SetGlobal(0, callee); runErr != nil {
						return true
					}
					if runErr = vm.Run(context.Background()); runErr != nil {
						return true
					}
					vm.Reset()
				}
				n += step
				vm.Flush()
				v, _ := profiler.Metric("vm_jit_compiles_total", prof.Label{Key: "tier", Value: "baseline"}, prof.Label{Key: "outcome", Value: "ok"})
				return v >= float64(ok)
			})
			require.NoError(t, runErr)
			return n
		}
		first := calls(1, 1)
		second := calls(2, 2)

		require.Greater(t, second, 2*first)
	})

	t.Run("runs code shorter than a Go entry threaded by default", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		for _, prog := range []*program.Program{
			program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.NOP)}),
			program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(incFunction())),
		} {
			profiler := prof.New()
			vm := interp.MustNew(prog, interp.WithProfiler(profiler))

			// Runs for long enough that a unit submitted in error is published
			// and entered.
			for start := time.Now(); time.Since(start) < 50*time.Millisecond; {
				require.NoError(t, vm.Run(context.Background()))
				vm.Reset()
			}
			vm.Flush()
			require.NoError(t, vm.Close())

			require.Zero(t, nativeEntries(profiler))
		}
	})

	t.Run("completes a deep self tail call without growing frames", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		// 100_000 tail calls outgrow the 4 frames 25_000 times over.
		prog := tailRefProgram(100_000)
		want := runProgram(t, prog)

		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithFrame(4))
		defer vm.Close()
		for range 8 {
			require.NoError(t, vm.Run(context.Background()))
			result, err := vm.Pop()
			require.NoError(t, err)
			require.Equal(t, want, result)
			vm.Reset()
			vm.Flush()
		}
	})

	t.Run("cancels a long self tail call", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		prog := tailRefProgram(math.MaxInt32)

		var runErr error
		var exits float64
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		poll(t, func() bool {
			ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
			defer cancel()
			runErr = vm.Run(ctx)
			if !errors.Is(runErr, context.DeadlineExceeded) {
				return false
			}
			vm.Reset()
			vm.Flush()
			exits, _ = profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "safepoint"})
			return exits > 0
		})
		require.ErrorIs(t, runErr, context.DeadlineExceeded)
	})

	// Each row runs a program past the point its native code is judged, then
	// states the exits of 8 more runs and those taken in all before.
	t.Run("gives up native code that does not pay, and keeps what does", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		tests := []struct {
			name    string
			program func(*testing.T) *program.Program
			want    record
		}{
			{"a loop-free module that bridges once a run", bridgedCalls, record{8, "bridge:8", "bridge:254", 3}},
			{"a loop that only bridges and releases", concatDrop, record{0, "", "bridge:88", 2}},
			{"a declined bridge its own work pays for", paidDecline, record{8, "bridge:8", "bridge:256", 2}},
			{"a declined bridge its caller's work pays for", callerPays, record{8, "bridge:8", "bridge:255", 4}},
			{"a bridge the interpreter never serves", unserved, record{0, "", "bridge:25 call:27", 4}},
			{"a type test its back edges nearly pay for", typeTest, record{0, "", "bridge:1699", 3}},
			{"a callee its own calls pay for", amortized, record{8, "bridge:32000", "bridge:1023998", 4}},
			{"a caller its served calls outweigh", servedCalls, record{0, "", "call:58", 3}},
			{"a loop header that always bridges", iterating, record{0, "", "bridge:68", 2}},
			{"a module that suspends each run", resumer, record{8, "suspend:8", "resume:112 suspend:256", 3}},
			{"a loop that reads an error each iteration", fallingLoop(errorRead), record{}},
			{"a loop that calls a callee cast from any", fallingLoop(castedCallee), record{entries: 8, was: "deopt:2", compiles: 5}},
		}
		for _, tt := range tests {
			require.Equal(t, tt.want, judged(t, tt.program(t), 256), tt.name)
		}
	})

	t.Run("refills a loop's budget at a safepoint", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		sum := sumFunction(t)
		b := instr.NewBuilder()
		loop, done := b.Label(), b.Label()
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(1000)).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.I32_CONST, 1).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done).Emit(instr.I32_CONST, uint64(200000)).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(sum))
		want := runProgram(t, prog)

		var runErr, popErr error
		var result types.Value
		var exits float64
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		poll(t, func() bool {
			runErr = vm.Run(context.Background())
			if runErr != nil {
				return true
			}
			result, popErr = vm.Pop()
			if popErr != nil {
				return true
			}
			vm.Reset()
			vm.Flush()
			exits, _ = profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "safepoint"})
			return exits > 0
		})
		require.NoError(t, runErr)
		require.NoError(t, popErr)
		require.Equal(t, want, result)
	})

	t.Run("declines a string op that exhausts the heap", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		const limit = 20_000
		prog := texts(2 * limit)
		threaded := interp.MustNew(prog, interp.WithHeapLimit(limit), interp.WithThreshold(-1))
		wantErr := threaded.Run(context.Background())
		require.ErrorIs(t, wantErr, interp.ErrHeapExhausted)
		ab, err := threaded.Const(1)
		require.NoError(t, err)
		wantConst, err := threaded.RefCount(ab.Ref())
		require.NoError(t, err)
		require.NoError(t, threaded.Close())

		var gotErr, constErr error
		var constCount int
		var bridges, entries float64
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithHeapLimit(limit), interp.WithProfiler(profiler))
		defer vm.Close()
		poll(t, func() bool {
			gotErr = vm.Run(context.Background())
			constCount, constErr = vm.RefCount(ab.Ref())
			vm.Reset()
			vm.Flush()
			bridges, _ = profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "bridge"})
			entries, _ = profiler.Metric("vm_jit_entries_total", prof.Label{Key: "tier", Value: "optimized"})
			return bridges > entries
		})
		require.Greater(t, bridges, entries)
		require.True(t, errorsEqual(gotErr, wantErr), "got %v, want %v", gotErr, wantErr)
		require.NoError(t, constErr)
		require.Equal(t, wantConst, constCount)
	})

	t.Run("tests each value against each scalar type natively as threaded does", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		var progs []nativeProg
		for _, v := range castValues {
			for k := range castNames {
				progs = append(progs, nativeProg{v.name + " as " + castNames[k], castProgram(v.load, v.value, func(b *instr.Builder) {
					b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_TEST, uint64(k))
				})})
			}
		}
		requireNatives(t, progs)
	})

	t.Run("branches a type test into a cast of each value as each scalar type natively as threaded does", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		var progs []nativeProg
		for _, v := range castValues {
			for k := range castNames {
				progs = append(progs, nativeProg{v.name + " as " + castNames[k], castProgram(v.load, v.value, func(b *instr.Builder) {
					miss, join := b.Label(), b.Label()
					b.Emit(instr.LOCAL_GET, 0)
					castOrBranch(b, uint64(k), miss)
					fold(b, k, 3)
					b.Br(join)
					b.Bind(miss).Emit(instr.DROP).Emit(instr.I32_CONST, 99).Bind(join)
				})})
			}
		}
		requireNatives(t, progs)
	})

	t.Run("casts each value to its scalar type natively as threaded does", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		var progs []nativeProg
		for _, v := range castValues {
			if v.cast < 0 {
				continue
			}
			progs = append(progs, nativeProg{v.name, castProgram(v.load, v.value, func(b *instr.Builder) {
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, uint64(v.cast))
				fold(b, v.cast, 3)
			})})
		}
		requireNatives(t, progs)
	})

	// The three shapes the optimizer fuses a cast across, on a representative
	// hit and miss of a scalar, a struct that extends the target, and any: a
	// type test and branch split from the cast, the fall-through, and the taken
	// form. FuzzRefCastBranch holds their exact-execution matrix.
	castForms := []struct {
		name  string
		build func(b *instr.Builder, k int, tail func(b *instr.Builder))
	}{
		{"split", func(b *instr.Builder, k int, tail func(b *instr.Builder)) {
			hit, join := b.Label(), b.Label()
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_TEST, uint64(k)).BrIf(hit)
			b.Emit(instr.I32_CONST, 99).Br(join)
			b.Bind(hit).Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, uint64(k))
			tail(b)
			b.Bind(join)
		}},
		{"fall-through", func(b *instr.Builder, k int, tail func(b *instr.Builder)) {
			miss, join := b.Label(), b.Label()
			b.Emit(instr.LOCAL_GET, 0)
			castOrBranch(b, uint64(k), miss)
			tail(b)
			b.Br(join)
			b.Bind(miss).Emit(instr.DROP).Emit(instr.I32_CONST, 99).Bind(join)
		}},
		{"taken", func(b *instr.Builder, k int, tail func(b *instr.Builder)) {
			hit, join := b.Label(), b.Label()
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.DUP).Emit(instr.REF_TEST, uint64(k)).BrIf(hit)
			b.Emit(instr.DROP).Emit(instr.I32_CONST, 99).Br(join)
			b.Bind(hit).Emit(instr.REF_CAST, uint64(k))
			tail(b)
			b.Bind(join)
		}},
	}
	t.Run("fuses a cast of each value in each form natively as threaded does", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		var progs []nativeProg
		deopts, want := map[string]float64{}, map[string]float64{}
		for _, form := range castForms {
			for _, tt := range []struct {
				value string
				as    int
			}{
				{"inline i32", 2}, {"inline i32", 3},
				{"inline i1", 0}, {"inline i1", 1},
				{"wide heap i64", 3}, {"wide heap i64", 2},
				{"heap f64 cell", 5}, {"heap f64 cell", 4},
				{"null", 2}, {"string", 2},
			} {
				var v = castValues[0]
				for _, c := range castValues {
					if c.name == tt.value {
						v = c
					}
				}
				progs = append(progs, nativeProg{form.name + " " + tt.value + " as " + castNames[tt.as], castProgram(v.load, v.value, func(b *instr.Builder) {
					form.build(b, tt.as, func(b *instr.Builder) { fold(b, tt.as, 3) })
				})})
			}
			for _, name := range []string{"a struct to its type", "a struct to a type it extends", "a struct to a type that extends it", "a string to a struct type"} {
				c := castCases[slices.IndexFunc(castCases, func(c castCase) bool { return c.name == name })]
				for _, target := range []types.Type{c.target, types.TypeAny()} {
					c.target = target
					exits := compareNative(t, castProgramOf(c, func(b *instr.Builder) {
						form.build(b, 6, func(b *instr.Builder) { b.Emit(instr.DROP).Emit(instr.I32_CONST, 1) })
					}))
					key := fmt.Sprintf("%s %s as %s", form.name, name, target)
					deopts[key], want[key] = exits["deopt"], 0
				}
			}
		}
		requireNatives(t, progs)
		require.Equal(t, want, deopts)
	})

	t.Run("keeps any locals of every scalar kind raw across a typed fast path natively as threaded does", func(t *testing.T) {
		testenv.MustHaveJIT(t)

		const n, rounds = 100, 40
		// The accumulator a leaves callee as its digest or as its any result.
		const (
			digested = iota
			returned
		)
		type row struct {
			name  string
			k     int
			use   int
			a, x  types.Value
			wrong types.Value
			// live compares the counts of the objects left alive, not their
			// places: native code keeps a wide accumulator raw and never allocates
			// the cells threaded makes and frees.
			live bool
			// returns adds a row that returns the accumulator, not its digest.
			returns bool
		}
		// callee(a, x any) loops n times: while a and x are both of kind k,
		// a = cast(a) op cast(x). Locals 0 and 1 are read at the loop header, and
		// 2, 3, and 4 count, scratch, and sum the digests.
		callee := func(k, use int) *types.Function {
			b := instr.NewBuilder()
			head, done := b.Label(), b.Label()
			b.Bind(head)
			b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, n).Emit(instr.I32_GE_S).BrIf(done)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_TEST, uint64(k)).Emit(instr.LOCAL_GET, 1).Emit(instr.REF_TEST, uint64(k)).Emit(instr.I32_AND).Emit(instr.I32_EQZ).BrIf(done)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, uint64(k)).Emit(instr.LOCAL_GET, 1).Emit(instr.REF_CAST, uint64(k))
			for _, op := range scalarCombine[k] {
				b.Emit(op)
			}
			b.Emit(instr.LOCAL_SET, 0)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, uint64(k))
			digestScalar(b, k)
			b.Emit(instr.LOCAL_GET, 4).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 4)
			b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2).Br(head)
			b.Bind(done)
			sig := &types.FunctionType{Params: []types.Type{types.TypeAny(), types.TypeAny()}, Returns: []types.Type{types.TypeI32()}}
			if use == returned {
				b.Emit(instr.LOCAL_GET, 0)
				sig.Returns = []types.Type{types.TypeAny()}
			} else {
				b.Emit(instr.LOCAL_GET, 4)
			}
			b.Emit(instr.RETURN)
			body, err := b.Assemble()
			require.NoError(t, err)
			return types.NewFunctionBuilder(sig).Locals(types.TypeI32(), types.TypeI32(), types.TypeI32()).Append(body...).MustBuild()
		}
		// build calls callee(a, x) rounds times, then once with wrong in place
		// of a when it is not nil, and sums the digests of the results.
		build := func(r row) *program.Program {
			b := instr.NewBuilder()
			loop, done := b.Label(), b.Label()
			call := func(first uint64) {
				b.Emit(instr.CONST_GET, first)
				b.Emit(instr.CONST_GET, 2).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
				if r.use == returned {
					b.Emit(instr.REF_CAST, uint64(r.k))
					digestScalar(b, r.k)
				}
				b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
			}
			b.Bind(loop)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, rounds).Emit(instr.I32_GE_S).BrIf(done)
			call(1)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
			b.Bind(done)
			consts := []types.Value{callee(r.k, r.use), r.a, r.x}
			if r.wrong != nil {
				call(3)
				consts = append(consts, r.wrong)
			}
			b.Emit(instr.LOCAL_GET, 1)
			code, err := b.Assemble()
			require.NoError(t, err)
			return program.New(code,
				program.WithConstants(consts...),
				program.WithLocals(types.TypeI32(), types.TypeI32(), types.TypeI32(), types.TypeI32()),
				program.WithTypes(castScalars...))
		}

		var rows []row
		for _, v := range []row{
			{name: "i1", k: 0, a: types.I1(true), x: types.I1(true), wrong: types.F64(2.5)},
			{name: "i1 false", k: 0, a: types.I1(false), x: types.I1(true)},
			{name: "i8", k: 1, a: types.I8(-5), x: types.I8(7), wrong: types.I32(3), returns: true},
			{name: "i8 at the sign edge", k: 1, a: types.I8(-128), x: types.I8(127)},
			{name: "i32", k: 2, a: types.I32(7), x: types.I32(math.MaxInt32), wrong: types.F64(2.5)},
			{name: "inline i64", k: 3, a: types.I64(5), x: types.I64(7), wrong: types.I32(3), returns: true},
			{name: "wide i64", k: 3, a: types.I64(1<<60 | 5), x: types.I64(1<<59 | 7), live: true, returns: true},
			{name: "i64 growing past the inline range", k: 3, a: types.I64(5), x: types.I64(1<<47 | 7), live: true},
			{name: "f32", k: 4, a: types.F32(1.5), x: types.F32(2.5), wrong: types.I32(3)},
			{name: "f64", k: 5, a: types.F64(2.5), x: types.F64(1.25), wrong: types.I32(3), returns: true},
			{name: "f64 NaN", k: 5, a: types.F64(math.NaN()), x: types.F64(1)},
			{name: "f64 negative zero", k: 5, a: types.F64(math.Copysign(0, -1)), x: types.F64(math.Copysign(0, -1))},
		} {
			base := v
			base.wrong, base.returns = nil, false
			rows = append(rows, base)
			if v.wrong != nil {
				entry := base
				entry.wrong, entry.live = v.wrong, false
				entry.name = v.name + " with an entry value of another kind"
				rows = append(rows, entry)
			}
			if v.returns {
				returns := base
				returns.name, returns.use = v.name+" returned", returned
				rows = append(rows, returns)
			}
		}
		for _, tt := range rows {
			// A refuted entry guess deopts once and recompiles without the
			// promotion, so the last run, which enters optimized code, takes none.
			compareOptimized(t, build(tt), tt.live)
		}
	})

	t.Run("keeps an any local raw across a slow path that joins the typed fast path natively as threaded does", func(t *testing.T) {
		testenv.MustHaveJIT(t)

		const n, rounds = 100, 40
		const (
			same = iota
			other
			wide
			small
		)
		type row struct {
			name             string
			k                int
			a, x             types.Value
			mode             int
			use              int
			overflow, direct bool
			// refuted is whether a ref reaching the slot is of another kind or a
			// wide i64's cell, which the guard refuses, so a run may deopt once
			// and the next recovers unpromoted; live compares the counts of the
			// objects left alive, not their places.
			refuted, live bool
		}
		// slow(a, x any) any returns a, a value of another kind than k, a wide
		// i64, or a small one.
		slow := func(use, k int) *types.Function {
			b := instr.NewBuilder()
			switch {
			case use == same:
				b.Emit(instr.LOCAL_GET, 0)
			case use == wide:
				b.Emit(instr.I64_CONST, 1<<60|3)
			case use == small:
				b.Emit(instr.I64_CONST, 5)
			case castScalars[k].Kind() == types.KindI32:
				b.Emit(instr.F64_CONST, math.Float64bits(2.5))
			default:
				b.Emit(instr.I32_CONST, 3)
			}
			b.Emit(instr.RETURN)
			body, err := b.Assemble()
			require.NoError(t, err)
			return types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeAny(), types.TypeAny()}, Returns: []types.Type{types.TypeAny()}}).Append(body...).MustBuild()
		}
		finish := func(b *instr.Builder) *types.Function {
			body, err := b.Assemble()
			require.NoError(t, err)
			sig := &types.FunctionType{Params: []types.Type{types.TypeAny(), types.TypeAny(), types.TypeI32()}, Returns: []types.Type{types.TypeAny()}}
			return types.NewFunctionBuilder(sig).Locals(types.TypeI32()).Append(body...).MustBuild()
		}
		// step(a, x any, mode i32) any loops n times. While a and x are both of kind
		// k and mode is 0 it stores cast(a) op cast(x) into a, a typed fast path
		// that joins a call of slow, whose any result is stored into a too. With
		// overflow the fast path of i32 or i64 adds checked and calls slow when the
		// sum overflows. With
		// direct each iteration only stores the call's result into a, which it
		// casts and drops.
		step := func(r row) *types.Function {
			b := instr.NewBuilder()
			head, done, fast, call, over, join := b.Label(), b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
			b.Bind(head)
			b.Emit(instr.LOCAL_GET, 3).Emit(instr.I32_CONST, n).Emit(instr.I32_GE_S).BrIf(done)
			if r.direct {
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.CONST_GET, 1).Emit(instr.CALL).Emit(instr.LOCAL_SET, 0)
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, uint64(r.k)).Emit(instr.DROP)
				b.Emit(instr.LOCAL_GET, 3).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 3).Br(head)
				b.Bind(done).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
				return finish(b)
			}
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_TEST, uint64(r.k)).Emit(instr.LOCAL_GET, 1).Emit(instr.REF_TEST, uint64(r.k)).Emit(instr.I32_AND)
			b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_EQZ).Emit(instr.I32_AND).BrIf(fast)
			b.Bind(call)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.CONST_GET, 1).Emit(instr.CALL).Br(join)
			b.Bind(fast)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, uint64(r.k)).Emit(instr.LOCAL_GET, 1).Emit(instr.REF_CAST, uint64(r.k))
			if r.overflow {
				checked := instr.I64_ADD_OVF_S
				if castScalars[r.k].Kind() == types.KindI32 {
					checked = instr.I32_ADD_OVF_S
				}
				b.Emit(checked).BrIf(over).Br(join)
				b.Bind(over)
				b.Emit(instr.DROP).Br(call)
			} else {
				for _, op := range scalarCombine[r.k] {
					b.Emit(op)
				}
			}
			b.Bind(join)
			b.Emit(instr.LOCAL_SET, 0)
			b.Emit(instr.LOCAL_GET, 3).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 3).Br(head)
			b.Bind(done).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
			return finish(b)
		}
		// build calls step(a, x, mode) rounds times and sums the digests of the
		// results that are of kind k.
		build := func(r row) *program.Program {
			b := instr.NewBuilder()
			loop, done, cast, end := b.Label(), b.Label(), b.Label(), b.Label()
			b.Bind(loop)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, rounds).Emit(instr.I32_GE_S).BrIf(done)
			b.Emit(instr.CONST_GET, 2).Emit(instr.CONST_GET, 3).Emit(instr.I32_CONST, uint64(r.mode)).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
			b.Emit(instr.DUP).Emit(instr.REF_TEST, uint64(r.k)).BrIf(cast).Emit(instr.DROP).Emit(instr.I32_CONST, 0).Br(end)
			b.Bind(cast)
			b.Emit(instr.REF_CAST, uint64(r.k))
			digestScalar(b, r.k)
			b.Bind(end)
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
			b.Bind(done).Emit(instr.LOCAL_GET, 1)
			code, err := b.Assemble()
			require.NoError(t, err)
			return program.New(code,
				program.WithConstants(step(r), slow(r.use, r.k), r.a, r.x),
				program.WithLocals(types.TypeI32(), types.TypeI32(), types.TypeI32(), types.TypeI32()),
				program.WithTypes(castScalars...))
		}

		var rows []row
		for _, v := range []row{
			{name: "i1", k: 0, a: types.I1(true), x: types.I1(true)},
			{name: "i8", k: 1, a: types.I8(-5), x: types.I8(7)},
			{name: "i32", k: 2, a: types.I32(7), x: types.I32(math.MaxInt32)},
			{name: "i64", k: 3, a: types.I64(5), x: types.I64(7)},
			{name: "f32", k: 4, a: types.F32(1.5), x: types.F32(2.5)},
			{name: "f64", k: 5, a: types.F64(2.5), x: types.F64(1.25)},
		} {
			fast := v
			fast.name = v.name + " fast path only"
			slowSame := v
			slowSame.name, slowSame.mode = v.name+" slow path of the same kind", 1
			slowOther := slowSame
			slowOther.name, slowOther.use, slowOther.refuted = v.name+" slow path of another kind", other, true
			stored := v
			stored.name, stored.direct = v.name+" slow result stored directly", true
			rows = append(rows, fast, slowSame, slowOther, stored)
		}
		// A wide accumulator overflows into the slow path once per call, which
		// returns a value that does not overflow again: a slow path taken every
		// iteration with wide cells costs more in exits than native code saves,
		// so the tiering policy drops the code. The row that overflows every
		// iteration returns its own argument, the box the call's state owns.
		rows = append(rows,
			row{name: "i32 adding checked without overflow", k: 2, a: types.I32(7), x: types.I32(1), overflow: true},
			row{name: "i32 overflowing into a slow path returning a small value", k: 2, a: types.I32(math.MaxInt32 - 300), x: types.I32(7), use: same, overflow: true},
			row{name: "i64 overflowing into a slow path returning a wide value", k: 3, a: types.I64(math.MaxInt64 - 300), x: types.I64(7), use: wide, overflow: true, refuted: true, live: true},
			row{name: "i64 overflowing every iteration into a slow path returning its own argument", k: 3, a: types.I64(1<<62 | 5), x: types.I64(1 << 62), overflow: true, live: true},
			row{name: "i64 overflowing into a slow path returning a small value", k: 3, a: types.I64(math.MaxInt64 - 300), x: types.I64(7), use: small, overflow: true, refuted: true, live: true},
			row{name: "i64 overflowing into a slow path returning a small value from an inline start", k: 3, a: types.I64(1<<46 | 5), x: types.I64(1 << 45), use: small, overflow: true, refuted: true, live: true},
		)
		for _, tt := range rows {
			exits, deopts := compareOptimized(t, build(tt), tt.live)
			require.Zero(t, exits["bridge"], "%s: a promoted slot's test and cast fold away", tt.name)
			if !tt.refuted {
				require.Zero(t, deopts, tt.name)
			}
		}
	})

	t.Run("overflows a small frame limit inside a served call", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		fib := fibFunction()
		b := instr.NewBuilder()
		loop, done := b.Label(), b.Label()
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(1000)).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.I32_CONST, 5).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done).Emit(instr.I32_CONST, uint64(30)).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(fib))
		wantErr := runProgramErr(t, prog, interp.WithFrame(8), interp.WithThreshold(-1))
		require.Error(t, wantErr)

		var gotErr error
		var exits float64
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithFrame(8), interp.WithProfiler(profiler))
		defer vm.Close()
		poll(t, func() bool {
			gotErr = vm.Run(context.Background())
			if gotErr == nil {
				return false
			}
			vm.Reset()
			vm.Flush()
			exits, _ = profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "call"})
			return exits > 0
		})
		require.Error(t, gotErr)
		// The innermost frame's IP is ignored: a deoptimized frame runs exact
		// code, so a trap at a fused CONST_GET;CALL call site (fib's own
		// recursive call) resumes at CALL's own IP rather than the fused
		// unit's, unlike the threaded baseline which never separates them.
		var got, want *interp.RuntimeError
		require.ErrorAs(t, gotErr, &got)
		require.ErrorAs(t, wantErr, &want)
		require.ErrorIs(t, got.Err, interp.ErrFrameOverflow)
		require.ErrorIs(t, want.Err, interp.ErrFrameOverflow)
		require.Len(t, got.Frames, len(want.Frames))
		for i := range got.Frames {
			require.Equal(t, want.Frames[i].Func, got.Frames[i].Func)
			if i > 0 {
				require.Equal(t, want.Frames[i].IP, got.Frames[i].IP)
			}
		}
	})

	t.Run("deopts self-recursive fib at a frame limit", func(t *testing.T) {
		testenv.MustHaveJIT(t)

		fib := fibFunction()
		b := instr.NewBuilder()
		loop, done, start, end, catch := b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(1000)).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.I32_CONST, 5).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done)
		b.Bind(start).Emit(instr.I32_CONST, uint64(30)).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		b.Bind(end)
		b.Bind(catch).Emit(instr.ERROR_CODE)
		b.Try(start, end, catch, 1)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(fib), program.WithHandlers(b.Handlers()...))
		wantVM := interp.MustNew(prog, interp.WithFrame(8), interp.WithThreshold(-1))
		defer wantVM.Close()
		require.NoError(t, wantVM.Run(context.Background()))
		wantConst, err := wantVM.Const(0)
		require.NoError(t, err)
		wantRC, err := wantVM.RefCount(wantConst.Ref())
		require.NoError(t, err)
		require.Equal(t, 1, wantRC)

		var runErr, rcErr error
		var gotRC int
		var exits float64
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithFrame(8), interp.WithProfiler(profiler))
		defer vm.Close()
		poll(t, func() bool {
			runErr = vm.Run(context.Background())
			if runErr != nil {
				return true
			}
			c, _ := vm.Const(0)
			gotRC, rcErr = vm.RefCount(c.Ref())
			vm.Reset()
			vm.Flush()
			exits, _ = profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "call"})
			return exits > 0
		})
		require.NoError(t, runErr)
		require.NoError(t, rcErr)

		require.Equal(t, wantRC, gotRC)
	})

	t.Run("deopts a callee with register-passed ref and i32 parameters", func(t *testing.T) {
		testenv.MustHaveJIT(t)

		fb := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeString(), types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
		small := fb.Label()
		fb.Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_LT_S)).BrIf(small)
		fb.Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_SUB),
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN),
		)
		fb.Bind(small).Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.RETURN))
		rec := fb.MustBuild()

		mb := instr.NewBuilder()
		loop, done, start, end, catch := mb.Label(), mb.Label(), mb.Label(), mb.Label(), mb.Label()
		mb.Bind(loop)
		mb.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1000).Emit(instr.I32_GE_S).BrIf(done)
		mb.Emit(instr.CONST_GET, 1).Emit(instr.I32_CONST, 2).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
		mb.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		mb.Br(loop)
		mb.Bind(done)
		mb.Bind(start).Emit(instr.CONST_GET, 1).Emit(instr.I32_CONST, 30).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		mb.Bind(end)
		mb.Bind(catch).Emit(instr.ERROR_CODE)
		mb.Try(start, end, catch, 1)
		code, err := mb.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(rec, types.String("s")), program.WithHandlers(mb.Handlers()...))

		wantVM := interp.MustNew(prog, interp.WithFrame(8), interp.WithThreshold(-1))
		defer wantVM.Close()
		require.NoError(t, wantVM.Run(context.Background()))
		want, err := wantVM.Pop()
		require.NoError(t, err)
		wantConst, err := wantVM.Const(1)
		require.NoError(t, err)
		wantRC, err := wantVM.RefCount(wantConst.Ref())
		require.NoError(t, err)

		var runErr, popErr, rcErr error
		var got types.Value
		var gotRC int
		var exits float64
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithFrame(8), interp.WithProfiler(profiler))
		defer vm.Close()
		poll(t, func() bool {
			runErr = vm.Run(context.Background())
			if runErr != nil {
				return true
			}
			got, popErr = vm.Pop()
			c, _ := vm.Const(1)
			gotRC, rcErr = vm.RefCount(c.Ref())
			vm.Reset()
			vm.Flush()
			exits, _ = profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "call"})
			return exits > 0
		})
		require.NoError(t, runErr)
		require.NoError(t, popErr)
		require.NoError(t, rcErr)
		require.Equal(t, want, got)
		require.Equal(t, wantRC, gotRC)
	})

	t.Run("resumes a caller after recursion past the native activation limit", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		sum := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeString(), types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
		zero := sum.Label()
		sum.Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_EQZ)).BrIf(zero)
		sum.Append(
			instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_SUB),
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN),
		)
		sum.Bind(zero).Append(instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.RETURN))
		prog := loopProgram(8, 10, 600, false, guardFunction(1000, false), sum.MustBuild(), types.String("s"))
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithQueue(0), interp.WithFrame(1024), interp.WithStack(1<<14), interp.WithProfiler(profiler))
		defer vm.Close()

		require.NoError(t, vm.Run(context.Background()))
		got, _, err := popLoop(vm)
		require.NoError(t, err)
		vm.Flush()

		require.Equal(t, types.I32(8*10*11/2+600*601/2), got)
		require.Positive(t, exitsOf(profiler)["call"])
		require.Zero(t, exitsOf(profiler)["deopt"])
	})

	t.Run("deopts a dynamic call only once it runs", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		for _, c := range []struct {
			name  string
			final int
		}{
			{"it stays cold", -1},
			{"it runs", 3},
		} {
			b := instr.NewBuilder()
			loop, done := b.Label(), b.Label()
			b.Emit(instr.CONST_GET, 2).Emit(instr.LOCAL_SET, 2)
			b.Bind(loop)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(64)).Emit(instr.I32_GE_S).BrIf(done)
			b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 100).Emit(instr.I32_CONST, uint64(math.MaxUint32)).Emit(instr.CONST_GET, 1).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
			b.Br(loop)
			b.Bind(done)
			b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 100).Emit(instr.I32_CONST, uint64(c.final)).Emit(instr.CONST_GET, 1).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 2)
			code, err := b.Assemble()
			require.NoError(t, err)
			coldBuilder := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeString(), types.TypeI32(), types.TypeI32(), types.TypeAny()}, Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32(), types.TypeI32())
			coldLoop, coldDone, hit, next := coldBuilder.Label(), coldBuilder.Label(), coldBuilder.Label(), coldBuilder.Label()
			coldBuilder.Bind(coldLoop).Append(instr.MustNew(instr.LOCAL_GET, 5), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_GE_S)).BrIf(coldDone)
			coldBuilder.Append(instr.MustNew(instr.LOCAL_GET, 5), instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_EQ)).BrIf(hit)
			coldBuilder.Append(instr.MustNew(instr.LOCAL_GET, 5)).Br(next)
			coldBuilder.Bind(hit).Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 5), instr.MustNew(instr.LOCAL_GET, 3), instr.MustNew(instr.CALL))
			coldBuilder.Bind(next).Append(
				instr.MustNew(instr.LOCAL_GET, 4), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 4),
				instr.MustNew(instr.LOCAL_GET, 5), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 5),
			).Br(coldLoop)
			coldBuilder.Bind(coldDone).Append(instr.MustNew(instr.LOCAL_GET, 4), instr.MustNew(instr.RETURN))
			cold := coldBuilder.MustBuild()
			prog := program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32(), types.TypeString()),
				program.WithConstants(cold, bumpFunction(1), types.String("s")))
			want := interp.MustNew(prog, interp.WithThreshold(-1))
			require.NoError(t, want.Run(context.Background()), c.name)
			wantSum, wantCount, err := popLoop(want)
			require.NoError(t, err, c.name)
			require.NoError(t, want.Close())

			profiler := prof.New()
			vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
			metric := func(name string, labels ...prof.Label) float64 {
				vm.Flush()
				v, _ := profiler.Metric(name, labels...)
				return v
			}
			run := func() {
				require.NoError(t, vm.Run(context.Background()), c.name)
				sum, count, err := popLoop(vm)
				require.NoError(t, err, c.name)
				require.Equal(t, wantSum, sum, c.name)
				require.Equal(t, wantCount, count, c.name)
				vm.Reset()
			}
			entered := prof.Label{Key: "tier", Value: "baseline"}
			poll(t, func() bool {
				err := vm.Run(context.Background())
				vm.Reset()
				return err != nil || metric("vm_jit_entries_total", entered) > 0
			})
			for range 16 {
				run()
			}
			deopts := metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "deopt"})
			if c.final < 0 {
				require.Zero(t, deopts, c.name)
			} else {
				require.Positive(t, deopts, c.name)
			}
			require.NoError(t, vm.Close())
		}
	})

	t.Run("passes a borrowed parameter through native recursion", func(t *testing.T) {
		testenv.MustHaveJIT(t)

		fib := indirectFibFunction()
		b := instr.NewBuilder()
		loop, done, start, end, catch := b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(1000)).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.I32_CONST, 5).Emit(instr.CONST_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done)
		b.Bind(start).Emit(instr.I32_CONST, uint64(30)).Emit(instr.CONST_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		b.Bind(end)
		b.Bind(catch).Emit(instr.ERROR_CODE)
		b.Try(start, end, catch, 1)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(fib), program.WithHandlers(b.Handlers()...))
		wantVM := interp.MustNew(prog, interp.WithFrame(8), interp.WithThreshold(-1))
		defer wantVM.Close()
		require.NoError(t, wantVM.Run(context.Background()))
		wantConst, err := wantVM.Const(0)
		require.NoError(t, err)
		wantRC, err := wantVM.RefCount(wantConst.Ref())
		require.NoError(t, err)

		var runErr, rcErr error
		var gotRC int
		var exits float64
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithFrame(8), interp.WithProfiler(profiler))
		defer vm.Close()
		poll(t, func() bool {
			runErr = vm.Run(context.Background())
			if runErr != nil {
				return true
			}
			c, _ := vm.Const(0)
			gotRC, rcErr = vm.RefCount(c.Ref())
			vm.Reset()
			vm.Flush()
			exits, _ = profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "call"})
			return exits > 0
		})
		require.NoError(t, runErr)
		require.NoError(t, rcErr)

		require.Equal(t, wantRC, gotRC)
	})

	t.Run("deopts a deep recursion at its frame limit", func(t *testing.T) {
		testenv.MustHaveJIT(t)

		record := types.NewStructType(types.NewStructField(types.TypeI32(), types.WithName("n")))
		fb := instr.NewBuilder()
		loop, done, small := fb.Label(), fb.Label(), fb.Label()
		fb.Bind(loop)
		fb.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 20000).Emit(instr.I32_GE_S).BrIf(done)
		fb.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		fb.Br(loop)
		fb.Bind(done)
		fb.Emit(instr.STRUCT_NEW_DEFAULT, 0).Emit(instr.DROP)
		fb.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_LT_S).BrIf(small)
		fb.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.RETURN)
		fb.Bind(small).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
		fnCode, err := fb.Assemble()
		require.NoError(t, err)
		fn := &types.Function{
			Typ:    &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
			Locals: []types.Type{types.TypeI32()},
			Code:   instr.Marshal(fnCode),
		}

		mb := instr.NewBuilder()
		wloop, wdone, start, end, catch := mb.Label(), mb.Label(), mb.Label(), mb.Label(), mb.Label()
		mb.Bind(wloop)
		mb.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 5).Emit(instr.I32_GE_S).BrIf(wdone)
		mb.Emit(instr.I32_CONST, 2).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
		mb.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		mb.Br(wloop)
		mb.Bind(wdone)
		mb.Bind(start).Emit(instr.I32_CONST, 15).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		mb.Bind(end)
		mb.Bind(catch).Emit(instr.ERROR_CODE)
		mb.Try(start, end, catch, 1)
		code, err := mb.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.TypeI32()), program.WithTypes(record), program.WithConstants(fn), program.WithHandlers(mb.Handlers()...))

		wantVM := interp.MustNew(prog, interp.WithFrame(8), interp.WithThreshold(-1))
		defer wantVM.Close()
		require.NoError(t, wantVM.Run(context.Background()))
		want, err := wantVM.Pop()
		require.NoError(t, err)

		var runErr, popErr error
		var got types.Value
		var safepoints, releases, calls float64
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithFrame(8), interp.WithProfiler(profiler))
		defer vm.Close()
		poll(t, func() bool {
			runErr = vm.Run(context.Background())
			if runErr != nil {
				return true
			}
			got, popErr = vm.Pop()
			if popErr != nil {
				return true
			}
			vm.Reset()
			vm.Flush()
			safepoints, _ = profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "safepoint"})
			releases, _ = profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "release"})
			calls, _ = profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "call"})
			return safepoints > 0 && releases > 0 && calls > 0
		})
		require.NoError(t, runErr)
		require.NoError(t, popErr)
		require.Equal(t, want, got)
	})

	t.Run("compiles a loop seeded with a wide i64", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		seed := int64(-3750763034362895579)
		for _, c := range []struct {
			name string
			prog *program.Program
		}{
			{"const", fnvProgram(t, 100_000, instr.I64_CONST, uint64(seed))},
			{"pool cell", fnvProgram(t, 100_000, instr.CONST_GET, 1, types.I64(seed))},
		} {
			want := runProgram(t, c.prog)

			var got types.Value
			var runErr, popErr error
			var deopts, compiles float64
			profiler := prof.New()
			vm := interp.MustNew(c.prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
			defer vm.Close()
			poll(t, func() bool {
				runErr = vm.Run(context.Background())
				if runErr != nil {
					return true
				}
				got, popErr = vm.Pop()
				if popErr != nil {
					return true
				}
				vm.Reset()
				vm.Flush()
				deopts, _ = profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "deopt"})
				compiles, _ = profiler.Metric("vm_jit_compiles_total", prof.Label{Key: "tier", Value: "optimized"}, prof.Label{Key: "outcome", Value: "ok"})
				return compiles > 0
			})
			require.NoError(t, runErr, c.name)
			require.NoError(t, popErr, c.name)
			require.Zero(t, deopts, c.name)
			require.Equal(t, want, got, c.name)
		}
	})

	t.Run("keeps a wide i64 constant's RefCount across a shape-guard deopt", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		seed := int64(-3750763034362895579)
		fnBuilder := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.NewArrayType(types.TypeI32())}, Returns: []types.Type{types.TypeI64()}})
		fnBuilder.Append(instr.MustNew(instr.I64_CONST, uint64(seed)))
		fnBuilder.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.ARRAY_LEN), instr.MustNew(instr.DROP))
		fnBuilder.Append(instr.MustNew(instr.RETURN))
		fn := fnBuilder.MustBuild()
		elem := types.NewArrayType(types.TypeI32())
		b := instr.NewBuilder()
		loop, done := b.Label(), b.Label()
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(20000)).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.I32_CONST, 4).Emit(instr.ARRAY_NEW_DEFAULT, 0)
		b.Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done).Emit(instr.GLOBAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.TypeI32()), program.WithGlobals(elem),
			program.WithConstants(fn), program.WithTypes(elem))

		threaded := interp.MustNew(prog, interp.WithThreshold(-1))
		defer threaded.Close()
		hostVal, err := threaded.Marshal([]int32{1, 2, 3})
		require.NoError(t, err)
		hostAddr, err := threaded.Alloc(hostVal)
		require.NoError(t, err)
		require.NoError(t, threaded.SetGlobal(0, types.BoxRef(hostAddr)))
		require.NoError(t, threaded.Run(context.Background()))
		wantBoxed, err := threaded.PopBoxed()
		require.NoError(t, err)
		wantRC, err := threaded.RefCount(wantBoxed.Ref())
		require.NoError(t, err)
		require.Equal(t, 1, wantRC)

		var runErr, popErr, rcErr, marshalErr, allocErr, globalErr error
		var gotBoxed types.Boxed
		var gotRC int
		var exits float64
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		poll(t, func() bool {
			var hostVal types.Value
			hostVal, marshalErr = vm.Marshal([]int32{1, 2, 3})
			if marshalErr != nil {
				return true
			}
			var hostAddr int
			hostAddr, allocErr = vm.Alloc(hostVal)
			if allocErr != nil {
				return true
			}
			globalErr = vm.SetGlobal(0, types.BoxRef(hostAddr))
			if globalErr != nil {
				return true
			}
			runErr = vm.Run(context.Background())
			if runErr != nil {
				return true
			}
			gotBoxed, popErr = vm.PopBoxed()
			if popErr != nil {
				return true
			}
			gotRC, rcErr = vm.RefCount(gotBoxed.Ref())
			vm.Reset()
			vm.Flush()
			exits, _ = profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "deopt"})
			return exits > 0
		})
		require.NoError(t, marshalErr)
		require.NoError(t, allocErr)
		require.NoError(t, globalErr)
		require.NoError(t, runErr)
		require.NoError(t, popErr)
		require.NoError(t, rcErr)
		require.Equal(t, wantRC, gotRC)
	})

	t.Run("tiers a hot function up to Optimized", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		prog := fibFlatCallsProgram(t, 2000)
		want := runProgram(t, prog)

		var got types.Value
		var compiles float64
		var runErr, popErr error
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		poll(t, func() bool {
			runErr = vm.Run(context.Background())
			if runErr != nil {
				return true
			}
			got, popErr = vm.Pop()
			if popErr != nil {
				return true
			}
			vm.Reset()
			vm.Flush()
			compiles, _ = profiler.Metric("vm_jit_compiles_total", prof.Label{Key: "tier", Value: "optimized"}, prof.Label{Key: "outcome", Value: "ok"})
			return compiles > 0
		})
		require.NoError(t, runErr)
		require.NoError(t, popErr)
		require.Equal(t, want, got)
	})

	t.Run("escapes guest handlers on a cancelled context", func(t *testing.T) {
		testenv.MustHaveJIT(t)

		sum := sumFunction(t)
		b := instr.NewBuilder()
		loop, done, start, end, catch := b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, hot).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.I32_CONST, 1).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done)
		b.Bind(start).Emit(instr.I32_CONST, uint64(2_000_000_000)).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
		b.Br(start)
		b.Bind(end)
		b.Bind(catch).Emit(instr.ERROR_CODE)
		b.Try(start, end, catch, 1)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(sum), program.WithHandlers(b.Handlers()...))

		var runErr error
		var exits float64
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		poll(t, func() bool {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			time.AfterFunc(time.Second, cancel)
			runErr = vm.Run(ctx)
			if !errors.Is(runErr, context.Canceled) {
				return false
			}
			vm.Reset()
			vm.Flush()
			exits, _ = profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "safepoint"})
			return exits > 0
		})
		require.Error(t, runErr)
		require.ErrorIs(t, runErr, context.Canceled)
	})

	t.Run("runs a function allocated after construction interpreted", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		b := instr.NewBuilder()
		b.Emit(instr.I32_CONST, 7).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		fn := &types.Function{Typ: &types.FunctionType{Returns: []types.Type{types.TypeI32()}}, Code: instr.Marshal(code)}
		b = instr.NewBuilder()
		b.Emit(instr.GLOBAL_GET, 0).Emit(instr.CALL)
		code, err = b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithGlobals(types.TypeAny()))

		vm := interp.MustNew(prog, interp.WithThreshold(1))
		defer vm.Close()
		addr, err := vm.Alloc(fn)
		require.NoError(t, err)
		require.NoError(t, vm.SetGlobal(0, types.BoxRef(addr)))
		require.NoError(t, vm.Run(context.Background()))
		result, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(7), result)
	})

	t.Run("starts a continuation of a function allocated after construction interpreted", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		b := instr.NewBuilder()
		b.Emit(instr.I32_CONST, 7).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		fn := &types.Function{Typ: &types.FunctionType{Returns: []types.Type{types.TypeI32()}}, Code: instr.Marshal(code)}
		b = instr.NewBuilder()
		b.Emit(instr.GLOBAL_GET, 0).Emit(instr.CONT_NEW).Resume(nil)
		code, err = b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithGlobals(types.TypeAny()))

		vm := interp.MustNew(prog, interp.WithThreshold(1))
		defer vm.Close()
		// The first run wakes the JIT sized to the heap; the second runs a
		// body allocated past it.
		for _, padding := range []int{0, 4} {
			vm.Reset()
			for range padding {
				_, err = vm.Alloc(types.String("padding"))
				require.NoError(t, err)
			}
			addr, err := vm.Alloc(&types.Function{Typ: fn.Typ, Code: fn.Code})
			require.NoError(t, err)
			require.NoError(t, vm.SetGlobal(0, types.BoxRef(addr)))
			require.NoError(t, vm.Run(context.Background()))
			result, err := vm.Pop()
			require.NoError(t, err)
			require.Equal(t, types.I32(7), result)
		}
	})

	t.Run("checks what a read at a refuted offset gives against the declared kind", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		i32, i64s, f32, f64, anyT := types.TypeI32(), types.TypeI64(), types.TypeF32(), types.TypeF64(), types.TypeAny()
		half, wide := uint64(math.Float32bits(1.5)), int64(1)<<60
		box := types.NewArrayType(anyT)
		// hide stores what emit leaves into local 0 through an []any, so no
		// declaration says what it is.
		hide := func(b *program.Builder, emit func()) {
			b.Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW_DEFAULT, uint64(b.Type(box))).Emit(instr.DUP).Emit(instr.I32_CONST, 0)
			emit()
			b.Emit(instr.ARRAY_SET).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET).Emit(instr.LOCAL_SET, 0)
		}
		pairs := func(b *program.Builder, typ *types.MapType, value instr.Opcode, word uint64) {
			b.Emit(instr.I32_CONST, 1).Emit(value, word).Emit(instr.I32_CONST, 1).Emit(instr.MAP_NEW, uint64(b.Type(typ)))
		}
		tests := []struct {
			name string
			// emit reads through a local whose declared type is not, or says
			// less than, the type of what it holds.
			emit func(b *program.Builder)
			// host, when set, is the value global 0 holds.
			host any
			want []types.Value
			// native is whether every read gives its declared kind, so that
			// runs keep entering native code.
			native bool
		}{
			{name: "array.get", emit: func(b *program.Builder) {
				b.Locals(types.TypeI32Array())
				b.ConstGet(types.TypedArray[float32]{1.5}).Emit(instr.LOCAL_SET, 0)
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET)
			}, want: []types.Value{types.F32(1.5)}},
			{name: "array.get of an array that passed through any", emit: func(b *program.Builder) {
				b.Locals(anyT, types.TypeI32Array())
				b.ConstGet(types.TypedArray[float32]{1.5}).Emit(instr.LOCAL_SET, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_SET, 1)
				b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET)
			}, want: []types.Value{types.F32(1.5)}},
			{name: "array.delete removes one element once", emit: func(b *program.Builder) {
				b.Locals(types.TypeI32Array())
				hide(b, func() { b.ConstGet(types.TypedArray[float32]{1.5, 2.5}) })
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_DELETE)
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.ARRAY_LEN)
			}, want: []types.Value{types.I32(1), types.F32(1.5)}},
			{name: "map.get", emit: func(b *program.Builder) {
				b.Locals(types.NewMapType(i32, i32))
				pairs(b, types.NewMapType(i32, f32), instr.F32_CONST, half)
				b.Emit(instr.LOCAL_SET, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.MAP_GET)
			}, want: []types.Value{types.F32(1.5)}},
			{name: "map.get of a declared i64", emit: func(b *program.Builder) {
				b.Locals(types.NewMapType(i32, i64s))
				hide(b, func() { pairs(b, types.NewMapType(i32, f64), instr.F64_CONST, math.Float64bits(1.5)) })
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.MAP_GET)
			}, want: []types.Value{types.F64(1.5)}},
			{name: "map.lookup", emit: func(b *program.Builder) {
				b.Locals(types.NewMapType(i32, i32))
				pairs(b, types.NewMapType(i32, f32), instr.F32_CONST, half)
				b.Emit(instr.LOCAL_SET, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.MAP_LOOKUP).Emit(instr.DROP)
			}, want: []types.Value{types.F32(1.5)}},
			{name: "struct.get", emit: func(b *program.Builder) {
				// The nop keeps threaded code from fusing the read, whose
				// fused form traps on a struct of another type.
				b.Locals(types.NewStructType(types.NewStructField(i32)))
				b.Emit(instr.F32_CONST, half).Emit(instr.STRUCT_NEW, uint64(b.Type(types.NewStructType(types.NewStructField(f32)))))
				b.Emit(instr.LOCAL_SET, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.NOP).Emit(instr.STRUCT_GET)
			}, want: []types.Value{types.F32(1.5)}},
			{name: "a wide i64 under another element type", emit: func(b *program.Builder) {
				b.Locals(types.TypeF32Array())
				b.ConstGet(types.TypedArray[int64]{wide}).Emit(instr.LOCAL_SET, 0)
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET)
			}, want: []types.Value{types.I64(wide)}},
			{name: "a wide i64 field of a struct extending the declared one", emit: func(b *program.Builder) {
				b.Locals(types.NewStructType(types.NewStructField(i64s)))
				b.Emit(instr.I64_CONST, uint64(wide)).Emit(instr.I32_CONST, 7).Emit(instr.STRUCT_NEW, uint64(b.Type(types.NewStructType(types.NewStructField(i64s), types.NewStructField(i32)))))
				b.Emit(instr.LOCAL_SET, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.STRUCT_GET)
			}, want: []types.Value{types.I64(wide)}, native: true},
			{name: "a host array", emit: func(b *program.Builder) {
				b.Locals(types.TypeI32Array()).Globals(anyT)
				b.Emit(instr.GLOBAL_GET, 0).Emit(instr.LOCAL_SET, 0)
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_GET)
			}, host: &[]int32{3, 5}, want: []types.Value{types.I32(5)}, native: true},
		}
		for _, tt := range tests {
			b := program.NewBuilder()
			tt.emit(b)
			prog := b.MustBuild()
			require.NoError(t, program.Verify(prog), tt.name)
			profiler := prof.New()
			vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithQueue(0), interp.WithProfiler(profiler))
			defer vm.Close()
			live := liveOf(vm)
			var entries []float64

			// The first compiles guard the declared type; a refuted guard
			// recompiles, and the runs after take that code.
			for range 12 {
				if tt.host != nil {
					view, err := interp.NewRegistry().Marshal(vm, tt.host)
					require.NoError(t, err, tt.name)
					addr, err := vm.Alloc(view)
					require.NoError(t, err, tt.name)
					require.NoError(t, vm.SetGlobal(0, types.BoxRef(addr)), tt.name)
				}
				require.NoError(t, vm.Run(context.Background()), tt.name)
				for _, want := range tt.want {
					got, err := vm.Pop()
					require.NoError(t, err, tt.name)
					require.Equal(t, want, got, tt.name)
				}
				vm.Reset()
				vm.Flush()
				require.Equal(t, live, liveOf(vm), tt.name)
				entries = append(entries, nativeEntries(profiler))
			}
			// Refutations that teach nothing give the code up: it is entered no
			// more.
			require.Equal(t, tt.native, entries[11] > entries[10], tt.name)
		}
	})

	t.Run("deopts a host array that fails its shape guard", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		ln := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.NewArrayType(types.TypeI32())}, Returns: []types.Type{types.TypeI32()}})
		ln.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.ARRAY_LEN), instr.MustNew(instr.RETURN))
		lnFn := ln.MustBuild()

		b := instr.NewBuilder()
		loop, done := b.Label(), b.Label()
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(20000)).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.GLOBAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done).Emit(instr.GLOBAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.TypeI32()), program.WithGlobals(types.NewArrayType(types.TypeI32())), program.WithConstants(lnFn))

		threaded := interp.MustNew(prog, interp.WithThreshold(-1))
		defer threaded.Close()
		hostVal, err := threaded.Marshal([]int32{1, 2, 3, 4, 5})
		require.NoError(t, err)
		hostAddr, err := threaded.Alloc(hostVal)
		require.NoError(t, err)
		require.NoError(t, threaded.SetGlobal(0, types.BoxRef(hostAddr)))
		require.NoError(t, threaded.Run(context.Background()))
		got, err := threaded.Pop()
		require.NoError(t, err)
		want := types.I32(5)
		require.Equal(t, want, got)

		var runErr, popErr, marshalErr, allocErr, globalErr error
		var result types.Value
		var exits float64
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		poll(t, func() bool {
			hostVal, marshalErr := vm.Marshal([]int32{1, 2, 3, 4, 5})
			if marshalErr != nil {
				return true
			}
			hostAddr, allocErr := vm.Alloc(hostVal)
			if allocErr != nil {
				return true
			}
			globalErr = vm.SetGlobal(0, types.BoxRef(hostAddr))
			if globalErr != nil {
				return true
			}
			runErr = vm.Run(context.Background())
			if runErr != nil {
				return true
			}
			result, popErr = vm.Pop()
			if popErr != nil {
				return true
			}
			vm.Reset()
			vm.Flush()
			exits, _ = profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "deopt"})
			return exits > 0
		})
		require.NoError(t, marshalErr)
		require.NoError(t, allocErr)
		require.NoError(t, globalErr)
		require.NoError(t, runErr)
		require.NoError(t, popErr)
		require.Equal(t, want, result)
	})

	t.Run("recompiles a null array's refuted container guard with its site bridged", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		const rounds, batches = 64, 8
		at := types.NewFunctionBuilder(&types.FunctionType{
			Params: []types.Type{types.NewArrayType(types.TypeI32()), types.TypeI32()}, Returns: []types.Type{types.TypeI32()},
		}).Locals(types.TypeI32())
		count, counted := at.Label(), at.Label()
		at.Bind(count).Append(instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_CONST, 8), instr.MustNew(instr.I32_GE_S)).BrIf(counted)
		at.Append(instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 2)).Br(count)
		at.Bind(counted).Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.ARRAY_GET), instr.MustNew(instr.RETURN))
		arr := newArray(nil, types.NewArrayType(types.TypeI32()), types.BoxI32(1), types.BoxI32(2), types.BoxI32(3))

		b := instr.NewBuilder()
		loop, done, start, end, catch, next, null, picked := b.Label(), b.Label(), b.Label(), b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 1).Emit(instr.LOCAL_SET, 2)
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(rounds)).Emit(instr.I32_GE_S).BrIf(done)

		// The module never compiles.
		b.Append(refuse()...)
		b.Bind(start)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 15).Emit(instr.I32_AND).Emit(instr.I32_CONST, 15).Emit(instr.I32_EQ).BrIf(null)
		b.Emit(instr.LOCAL_GET, 2).Br(picked)
		b.Bind(null).Emit(instr.LOCAL_GET, 3)
		b.Bind(picked).Emit(instr.I32_CONST, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
		b.Bind(end).Br(next)
		b.Bind(catch).Emit(instr.DROP)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		b.Bind(next)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 1)
		b.Try(start, end, catch, 4)
		code, err := b.Assemble()
		require.NoError(t, err)
		array := types.NewArrayType(types.TypeI32())
		prog := program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32(), array, array),
			program.WithConstants(at.MustBuild(), arr), program.WithHandlers(b.Handlers()...))
		want := types.I32(rounds / 16)
		require.Equal(t, want, runProgram(t, prog))

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		metric := func(name string, labels ...prof.Label) float64 {
			vm.Flush()
			v, _ := profiler.Metric(name, labels...)
			return v
		}
		entries := func() float64 {
			return metric("vm_jit_entries_total", prof.Label{Key: "tier", Value: "baseline"}) +
				metric("vm_jit_entries_total", prof.Label{Key: "tier", Value: "optimized"})
		}
		var runErr error
		poll(t, func() bool {
			runErr = vm.Run(context.Background())
			vm.Reset()
			return runErr != nil || metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "deopt"}) > 0
		})
		require.NoError(t, runErr)

		var got types.Value
		var gained float64
		poll(t, func() bool {
			before := entries()
			for range batches {
				if runErr = vm.Run(context.Background()); runErr != nil {
					return true
				}
				if got, runErr = vm.Pop(); runErr != nil {
					return true
				}
				vm.Reset()
				if !sameValue(want, got) {
					return true
				}
			}
			gained = entries() - before
			return gained >= float64(batches*rounds)
		})
		require.NoError(t, runErr)
		require.Equal(t, want, got)
		require.GreaterOrEqual(t, gained, float64(batches*rounds))
	})

	t.Run("keeps a loop with a never-true null array read native", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		const runs = 32

		b := instr.NewBuilder()
		loop, skip, done := b.Label(), b.Label(), b.Label()
		b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1)
		b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 2)
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 20_000).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 0).Emit(instr.I32_GE_S).BrIf(skip)
		b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.ARRAY_GET).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
		b.Bind(skip)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		b.Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 2)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.NewArrayType(types.TypeI32()), types.TypeI32(), types.TypeI32()))
		want := runProgram(t, prog)

		var errs []error
		var results []types.Value
		var entries, deopts float64
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		poll(t, func() bool {
			errs, results = nil, nil
			for range runs {
				if err := vm.Run(context.Background()); err != nil {
					errs = append(errs, err)
					return true
				}
				result, err := vm.Pop()
				if err != nil {
					errs = append(errs, err)
					return true
				}
				results = append(results, result)
				vm.Reset()
			}
			vm.Reset()
			vm.Flush()
			entries, _ = profiler.Metric("vm_jit_entries_total", prof.Label{Key: "tier", Value: "optimized"})
			deopts, _ = profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "deopt"})
			return entries >= runs/2
		})
		require.Empty(t, errs)
		require.Len(t, results, runs)
		for _, result := range results {
			require.Equal(t, want, result)
		}
		require.Less(t, deopts, float64(2))
	})

	t.Run("guards an array replaced inside an Optimized loop afresh", func(t *testing.T) {
		testenv.MustHaveJIT(t)

		b := instr.NewBuilder()
		loop, done := b.Label(), b.Label()
		b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1)
		b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 2)
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 200_000).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 3).Emit(instr.I32_AND).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD)
		b.Emit(instr.ARRAY_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 0)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 3).Emit(instr.I32_AND).Emit(instr.LOCAL_GET, 1).Emit(instr.ARRAY_SET)
		b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 3).Emit(instr.I32_AND).Emit(instr.ARRAY_GET).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		b.Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 2)
		code, err := b.Assemble()
		require.NoError(t, err)
		elem := types.NewArrayType(types.TypeI32())
		prog := program.New(code, program.WithLocals(elem, types.TypeI32(), types.TypeI32()), program.WithTypes(elem))
		want := runProgram(t, prog)

		var runErr, popErr error
		var result types.Value
		var entries float64
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		poll(t, func() bool {
			runErr = vm.Run(context.Background())
			if runErr != nil {
				return true
			}
			result, popErr = vm.Pop()
			if popErr != nil {
				return true
			}
			vm.Reset()
			vm.Flush()
			entries, _ = profiler.Metric("vm_jit_entries_total", prof.Label{Key: "tier", Value: "optimized"})
			return entries > 0
		})
		require.NoError(t, runErr)
		require.NoError(t, popErr)
		require.Equal(t, want, result)
	})

	t.Run("reports no vm_jit metrics for a short first Run by default", func(t *testing.T) {
		profiler := prof.New()
		vm := interp.MustNew(fibCallsProgram(3), interp.WithProfiler(profiler))
		defer vm.Close()
		require.NoError(t, vm.Run(context.Background()))
		vm.Flush()

		for _, m := range profiler.Metrics() {
			require.NotContains(t, m.Name, "vm_jit_")
		}
	})

	t.Run("enters a module loop by OSR", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		prog := iterativeFibProgram(t, 200_000)
		want := runProgram(t, prog)

		var got types.Value
		var entries float64
		var runErr, popErr error
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		poll(t, func() bool {
			runErr = vm.Run(context.Background())
			if runErr != nil {
				return true
			}
			got, popErr = vm.Pop()
			if popErr != nil {
				return true
			}
			vm.Reset()
			vm.Flush()
			entries, _ = profiler.Metric("vm_jit_entries_total", prof.Label{Key: "tier", Value: "optimized"})
			return entries > 0
		})
		require.NoError(t, runErr)
		require.NoError(t, popErr)
		require.Equal(t, want, got)
	})

	t.Run("compiles a module loop straight to Optimized", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		const n = 20000
		want := runProgram(t, concat(t, n))
		prog := concat(t, n)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		// Compiles finish asynchronously and count when a later entry drains
		// them, so rerun until one has.
		var got types.Value
		var err error
		poll(t, func() bool {
			got, err = cycle(vm)
			if err != nil || !sameValue(want, got) {
				return true
			}
			compiles, _ := profiler.Metric("vm_jit_compiles_total", prof.Label{Key: "tier", Value: "optimized"}, prof.Label{Key: "outcome", Value: "ok"})
			return compiles > 0

		})
		require.NoError(t, err)
		requireEqualValue(t, want, got)
	})

	t.Run("restores spilled operands of every outer activation when a callee deopts five activations deep", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		const warm = 2000
		want := runProgram(t, descent(warm))
		prog := descent(warm)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		// Compiles finish asynchronously, so rerun until optimized code has
		// both compiled and left through an exit below the entry.
		var got types.Value
		var err error
		poll(t, func() bool {
			got, err = cycle(vm)
			if err != nil || !sameValue(want, got) {
				return true
			}
			compiles, _ := profiler.Metric("vm_jit_compiles_total", prof.Label{Key: "tier", Value: "optimized"}, prof.Label{Key: "outcome", Value: "ok"})
			deopts, _ := profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "deopt"})
			return compiles > 0 && deopts > 0

		})
		require.NoError(t, err)
		requireEqualValue(t, want, got)
	})

	t.Run("tiers up a callee reached only from native code", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		// Each run makes 4000·67 = 268k fib(8) entries, 261 times the 1024
		// Baseline prologue entries that graduate fib; the module loop's OSR
		// site compiles straight to Optimized.
		const n = 4000
		want := runProgram(t, fib(t, n))
		prog := fib(t, n)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		// Compiles finish asynchronously and count when a later entry drains
		// them, so rerun until both the caller and the callee have.
		var got types.Value
		var err error
		poll(t, func() bool {
			got, err = cycle(vm)
			if err != nil || !sameValue(want, got) {
				return true
			}
			compiles, _ := profiler.Metric("vm_jit_compiles_total", prof.Label{Key: "tier", Value: "optimized"}, prof.Label{Key: "outcome", Value: "ok"})
			return compiles >= 2

		})
		require.NoError(t, err)
		requireEqualValue(t, want, got)
	})

	t.Run("tiers up a native-only callee across short Runs", func(t *testing.T) {
		testenv.MustHaveJIT(t)

		b := instr.NewBuilder()
		loop, done := b.Label(), b.Label()
		b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0)
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 100).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 0)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(incFunction()))
		want := runProgram(t, prog)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()

		var got types.Value
		var runErr, popErr error
		var compiles float64
		poll(t, func() bool {
			runErr = vm.Run(context.Background())
			if runErr != nil {
				return true
			}
			got, popErr = vm.Pop()
			if popErr != nil {
				return true
			}
			vm.Reset()
			vm.Flush()
			compiles, _ = profiler.Metric("vm_jit_compiles_total", prof.Label{Key: "tier", Value: "optimized"}, prof.Label{Key: "outcome", Value: "ok"})
			return compiles >= 2
		})
		require.NoError(t, runErr)
		require.NoError(t, popErr)
		require.Equal(t, want, got)
		require.GreaterOrEqual(t, compiles, float64(2))
	})

	t.Run("enters a function's loop header mid-call by OSR", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		// warmCalls*warmEach back edges warm sum's own loop-header OSR site
		// across calls too few (warmCalls) to ever reach its entry-0 CALL
		// threshold on their own, so entry-0 never compiles: the final call
		// starts threaded and can only enter native code through OSR, mid-call,
		// once the site resolves.
		const threshold, warmCalls, warmEach, n = 1000, 20, 300, 200_000
		sum := sumFunction(t)
		b := instr.NewBuilder()
		loop, done := b.Label(), b.Label()
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(warmCalls)).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.I32_CONST, uint64(warmEach)).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done).Emit(instr.I32_CONST, uint64(n)).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(sum))
		want := runProgram(t, prog)

		var got types.Value
		var entries float64
		var runErr, popErr error
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(threshold), interp.WithProfiler(profiler))
		defer vm.Close()
		poll(t, func() bool {
			runErr = vm.Run(context.Background())
			if runErr != nil {
				return true
			}
			got, popErr = vm.Pop()
			if popErr != nil {
				return true
			}
			vm.Reset()
			vm.Flush()
			entries, _ = profiler.Metric("vm_jit_entries_total", prof.Label{Key: "tier", Value: "optimized"})
			return entries > 0
		})
		require.NoError(t, runErr)
		require.NoError(t, popErr)
		require.Equal(t, want, got)
	})

	t.Run("unwraps an OSR loop header that cannot compile", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		b := instr.NewBuilder()
		header, done := b.Label(), b.Label()
		b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0)
		b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1)
		b.Bind(header)
		b.Emit(instr.LOCAL_GET, 1).BrIf(done)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, hot).Emit(instr.I32_GE_S).Emit(instr.LOCAL_SET, 1)
		b.Br(header)
		b.Bind(done).Emit(instr.LOCAL_GET, 0)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32()))
		want := runProgram(t, prog)

		var got types.Value
		var unsupported float64
		var runErr, popErr error
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		poll(t, func() bool {
			runErr = vm.Run(context.Background())
			if runErr != nil {
				return true
			}
			got, popErr = vm.Pop()
			if popErr != nil {
				return true
			}
			vm.Reset()
			vm.Flush()
			unsupported, _ = profiler.Metric("vm_jit_compiles_total", prof.Label{Key: "tier", Value: "optimized"}, prof.Label{Key: "outcome", Value: "unsupported"})
			return unsupported > 0
		})
		require.NoError(t, runErr)
		require.NoError(t, popErr)
		require.Equal(t, want, got)

		require.Equal(t, float64(1), unsupported)

		require.NoError(t, vm.Run(context.Background()))
		got2, popErr2 := vm.Pop()
		require.NoError(t, popErr2)
		require.Equal(t, want, got2)
		vm.Flush()
		again, _ := profiler.Metric("vm_jit_compiles_total", prof.Label{Key: "tier", Value: "optimized"}, prof.Label{Key: "outcome", Value: "unsupported"})
		require.Equal(t, float64(1), again)
	})

	t.Run("steps a built-in walker natively as threaded code does", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		strType, i32Type, i64Type := types.TypeString(), types.TypeI32(), types.TypeI64()
		unit := types.NewContinuationType(&types.FunctionType{})
		item := func(params ...types.Type) *types.Tag {
			return &types.Tag{Name: "item", Type: &types.FunctionType{Params: params}}
		}
		type step func(b *instr.Builder)
		none := func(*instr.Builder) {}
		strlen := func(b *instr.Builder) { b.Emit(instr.STRING_LEN) }
		high := func(b *instr.Builder) { b.Emit(instr.I64_CONST, 40).Emit(instr.I64_SHR_S).Emit(instr.I64_TO_I32) }
		// Constant 0 is the guest function that shows a handle to the host
		// probe, the last constant: a host call with a reference argument
		// falls back, and a fallback into a loop header that holds the
		// walker would keep the loop from compiling. Strings start at
		// constant 1.
		consts := []types.Value{nil, types.String("a"), types.String("bb"), types.String("ccc"), types.String("dddd"), types.String("héyx")}
		for k := range 20 {
			consts = append(consts, types.String(fmt.Sprintf("n%d", k)))
		}
		const textAt, insertAt = 5, 6
		pairs := func(key func(k int) step, value func(k int) step, n int) step {
			return func(b *instr.Builder) {
				for k := range n {
					key(k)(b)
					value(k)(b)
				}
				b.Emit(instr.I32_CONST, uint64(n)).Emit(instr.MAP_NEW, 0)
			}
		}
		elems := func(elem func(k int) step, n int) step {
			return func(b *instr.Builder) {
				for k := range n {
					elem(k)(b)
				}
				b.Emit(instr.I32_CONST, uint64(n)).Emit(instr.ARRAY_NEW, 0)
			}
		}
		str := func(k int) step { return func(b *instr.Builder) { b.Emit(instr.CONST_GET, uint64(1+k)) } }
		// fresh is a string no constant holds, so the map owns its only
		// reference and an unretained step would free it.
		fresh := func(k int) step {
			return func(b *instr.Builder) {
				b.Emit(instr.CONST_GET, uint64(1+k)).Emit(instr.CONST_GET, uint64(1+k)).Emit(instr.STRING_CONCAT)
			}
		}
		i32 := func(base int) func(k int) step {
			return func(k int) step { return func(b *instr.Builder) { b.Emit(instr.I32_CONST, uint64(base*(k+1))) } }
		}
		wide := func(k int) step {
			return func(b *instr.Builder) { b.Emit(instr.I64_CONST, uint64(k+1)<<50) }
		}
		insert := func(b *instr.Builder) {
			for k := range 20 {
				b.Emit(instr.LOCAL_GET, 1).Emit(instr.CONST_GET, uint64(insertAt+k)).Emit(instr.I32_CONST, uint64(k)).Emit(instr.MAP_SET)
			}
		}
		clearMap := func(b *instr.Builder) { b.Emit(instr.LOCAL_GET, 1).Emit(instr.MAP_CLEAR) }
		deleteLast := func(b *instr.Builder) { b.Emit(instr.LOCAL_GET, 1).Emit(instr.CONST_GET, 4).Emit(instr.MAP_DELETE) }
		appendOne := func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 99).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_APPEND).Emit(instr.DROP)
		}
		removeAt := func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 3).Emit(instr.ARRAY_DELETE).Emit(instr.DROP)
		}
		strMap, i32Map, i64Map := types.NewMapType(strType, i32Type), types.NewMapType(i32Type, i32Type), types.NewMapType(i64Type, i32Type)
		textMap := types.NewMapType(strType, strType)
		i32Array, i64Array, strArray := types.NewArrayType(i32Type), types.NewArrayType(i64Type), types.NewArrayType(strType)
		walks := []struct {
			name   string
			iter   instr.Opcode
			typ    types.Type
			tag    *types.Tag
			build  step
			conv   []step
			mutate step
			host   []int32
		}{
			{"string map keys", instr.MAP_ITER, strMap, item(strType), pairs(str, i32(1), 4), []step{strlen}, none, nil},
			{"fresh string map entries", instr.MAP_ITER, textMap, item(strType, strType), pairs(fresh, func(k int) step { return fresh(3 - k) }, 4), []step{strlen, strlen}, none, nil},
			{"string map entries under an insert with a rehash", instr.MAP_ITER, strMap, item(strType, i32Type), pairs(str, i32(1), 4), []step{strlen, none}, insert, nil},
			{"string map keys under a clear", instr.MAP_ITER, strMap, item(strType), pairs(str, i32(1), 4), []step{strlen}, clearMap, nil},
			{"string map keys under a delete ahead", instr.MAP_ITER, strMap, item(strType), pairs(str, i32(1), 4), []step{strlen}, deleteLast, nil},
			{"i32 map entries", instr.MAP_ITER, i32Map, item(i32Type, i32Type), pairs(i32(1), i32(10), 4), []step{none, none}, none, nil},
			{"wide i64 map entries", instr.MAP_ITER, i64Map, item(i64Type, i32Type), pairs(wide, i32(1), 4), []step{high, none}, none, nil},
			{"i32 array entries under an append", instr.ARRAY_ITER, i32Array, item(i32Type, i32Type), elems(i32(10), 4), []step{none, none}, appendOne, nil},
			{"i32 array elements under a delete ahead", instr.ARRAY_ITER, i32Array, item(i32Type), elems(i32(10), 6), []step{none}, removeAt, nil},
			{"string array elements", instr.ARRAY_ITER, strArray, item(strType), elems(str, 4), []step{strlen}, none, nil},
			{"fresh string array entries", instr.ARRAY_ITER, strArray, item(i32Type, strType), elems(fresh, 4), []step{none, strlen}, none, nil},
			{"wide i64 array entries", instr.ARRAY_ITER, i64Array, item(i32Type, i64Type), elems(wide, 4), []step{none, high}, none, nil},
			{"string runes", instr.STRING_ITER, nil, item(i32Type), func(b *instr.Builder) { b.Emit(instr.CONST_GET, textAt) }, []step{none}, none, nil},
			{"string rune strings", instr.STRING_ITER, nil, item(strType), func(b *instr.Builder) { b.Emit(instr.CONST_GET, textAt) }, []step{strlen}, none, nil},
			{"host array elements", instr.ARRAY_ITER, i32Array, item(i32Type), func(b *instr.Builder) { b.Emit(instr.GLOBAL_GET, 0) }, []step{none}, none, []int32{5, 6, 7}},
		}

		// outcome is what one Run leaves: its sum, the handles the probe
		// saw, the heap values live when the walk ends and once the frame is
		// reset, and the bridge exits it took.
		type outcome struct {
			sum     types.Value
			refs    []int
			held    int
			live    int
			bridges float64
		}
		for _, w := range walks {
			for _, copied := range []bool{false, true} {
				var refs []int
				probe := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{unit}},
					func(_ *interp.Interpreter, params, _ []types.Boxed) (int, *types.Tag, error) {
						refs = append(refs, params[0].Ref())
						return 0, nil, nil
					})
				// The walk sums what each step yields and counts the
				// yields; its first yield mutates the container, and its
				// first two show their handle to the probe. A copied walk
				// keeps a second reference to the handle in local 3, so no
				// step can re-arm it.
				b := instr.NewBuilder()
				loop, got, done, mutate, show := b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
				w.build(b)
				b.Emit(instr.LOCAL_SET, 1).Emit(instr.LOCAL_GET, 1).Emit(w.iter, 0)
				b.Bind(loop)
				if copied {
					b.Emit(instr.DUP).Emit(instr.LOCAL_SET, 3)
				}
				b.Resume([]uint64{0}, got).Br(done)
				b.Bind(got)
				for j := len(w.conv) - 1; j >= 0; j-- {
					b.Emit(instr.SWAP)
					w.conv[j](b)
					b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
				}
				b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_TEE, 2)
				b.Emit(instr.I32_CONST, 1).Emit(instr.I32_EQ).BrIf(mutate)
				b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 2).Emit(instr.I32_EQ).BrIf(show).Br(loop)
				b.Bind(mutate)
				w.mutate(b)
				b.Bind(show).Emit(instr.DUP).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Br(loop)
				b.Bind(done).Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 2)
				code, err := b.Assemble()
				require.NoError(t, err)

				container := w.typ
				if container == nil {
					container = strType
				}
				peek := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{unit}}).
					Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, uint64(len(consts))).Emit(instr.CALL).Emit(instr.RETURN).MustBuild()
				opts := []func(*program.Program){
					program.WithTags(w.tag), program.WithConstants(append(append([]types.Value{peek}, consts[1:]...), probe)...),
					program.WithLocals(i32Type, container, i32Type, unit),
				}
				if w.typ != nil {
					opts = append(opts, program.WithTypes(w.typ))
				}
				if w.host != nil {
					opts = append(opts, program.WithGlobals(w.typ))
				}
				prog := program.New(code, opts...)
				require.NoError(t, program.Verify(prog))

				// run measures one Run of vm; when native, the first that
				// entered the loop's OSR code, which every step past the
				// first runs in: the only Optimized code, since peek's
				// stays Baseline for 1024 calls. A walker whose steps take
				// the slow path must also have bridged each of them.
				run := func(threshold int) outcome {
					profiler := prof.New()
					vm := interp.MustNew(prog, interp.WithThreshold(threshold), interp.WithProfiler(profiler))
					t.Cleanup(func() { require.NoError(t, vm.Close()) })
					var out outcome
					var runErr error
					poll(t, func() bool {
						if w.host != nil {
							var value types.Value
							var addr int
							if value, runErr = interp.NewRegistry().Marshal(vm, w.host); runErr != nil {
								return true
							}
							if addr, runErr = vm.Alloc(value); runErr != nil {
								return true
							}
							if runErr = vm.SetGlobal(0, types.BoxRef(addr)); runErr != nil {
								return true
							}
						}
						refs = nil
						bridges := exitsOf(profiler)["bridge"]
						entries, _ := profiler.Metric("vm_jit_entries_total", prof.Label{Key: "tier", Value: "optimized"})
						if runErr = vm.Run(context.Background()); runErr != nil {
							return true
						}
						yields, err := vm.Pop()
						if runErr = err; runErr != nil {
							return true
						}
						sum, err := vm.Pop()
						if runErr = err; runErr != nil {
							return true
						}
						held := liveOf(vm)
						vm.Reset()
						vm.Flush()
						entered, _ := profiler.Metric("vm_jit_entries_total", prof.Label{Key: "tier", Value: "optimized"})
						out = outcome{sum: sum, refs: refs, held: held, live: liveOf(vm), bridges: exitsOf(profiler)["bridge"] - bridges}
						switch {
						case threshold < 0:
							return true
						case entered == entries:
							return false
						case copied || w.host != nil || w.iter != instr.STRING_ITER:
							return true
						}
						return out.bridges >= float64(yields.(types.I32))
					})
					require.NoError(t, runErr)
					return out
				}
				threaded, native := run(-1), run(1)

				require.Equal(t, threaded.sum, native.sum, "both tiers yield the same values")
				require.Equal(t, threaded.held, native.held, "both tiers hold the same heap values when the walk ends")
				require.Equal(t, threaded.live, native.live, "both tiers leave the same heap values live")
				require.Len(t, native.refs, len(threaded.refs))
				if len(native.refs) == 2 {
					require.Equal(t, threaded.refs[0] == threaded.refs[1], native.refs[0] == native.refs[1], "both tiers keep or replace the handle alike")
				}
				if !copied && w.host == nil && len(native.refs) == 2 {
					require.Equal(t, native.refs[0], native.refs[1], "a step re-armed the handle")
				}
			}
		}
	})

	t.Run("steps a quiet map or array walk in native code and bridges a map walk a rehash moves", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		const n = 64
		i32Type := types.TypeI32()
		i32Map, i32Array := types.NewMapType(i32Type, i32Type), types.NewArrayType(i32Type)
		// walk builds a map of keys 0..n-1, sized so building never rehashes,
		// or an array of elements 0..n-1, then sums the keys or elements its
		// walk yields and counts them; a rehashing walk also inserts key+1000
		// for every key below 1000, which outgrows the table during the walk.
		walk := func(container types.Type, rehash bool) *program.Program {
			made, set, iter := instr.MAP_NEW_DEFAULT, instr.MAP_SET, instr.MAP_ITER
			if container == i32Array {
				made, set, iter = instr.ARRAY_NEW_DEFAULT, instr.ARRAY_SET, instr.ARRAY_ITER
			}
			b := instr.NewBuilder()
			build, walked, loop, got, done, skip := b.Label(), b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
			b.Emit(instr.I32_CONST, n).Emit(made, 0).Emit(instr.LOCAL_SET, 1)
			b.Bind(build)
			b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, n).Emit(instr.I32_GE_S).BrIf(walked)
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 2).Emit(set)
			b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2).Br(build)
			b.Bind(walked).Emit(instr.LOCAL_GET, 1).Emit(iter, 0)
			b.Bind(loop).Resume([]uint64{0}, got).Br(done)
			b.Bind(got)
			b.Emit(instr.SWAP).Emit(instr.LOCAL_TEE, 4).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
			b.Emit(instr.LOCAL_GET, 3).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 3)
			if rehash {
				b.Emit(instr.LOCAL_GET, 4).Emit(instr.I32_CONST, 1000).Emit(instr.I32_GE_S).BrIf(skip)
				b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 4).Emit(instr.I32_CONST, 1000).Emit(instr.I32_ADD).Emit(instr.I32_CONST, 0).Emit(instr.MAP_SET)
			}
			b.Bind(skip).Br(loop)
			b.Bind(done).Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 3)
			code, err := b.Assemble()
			require.NoError(t, err)
			prog := program.New(code, program.WithTags(&types.Tag{Name: "key", Type: &types.FunctionType{Params: []types.Type{i32Type}}}),
				program.WithTypes(container), program.WithLocals(i32Type, container, i32Type, i32Type, i32Type))
			require.NoError(t, program.Verify(prog))
			return prog
		}
		// run returns the bridge exits of each of the first runs of prog that
		// enter native code, and the elements each yields.
		run := func(prog *program.Program, runs int) (bridges []float64, yields []int32) {
			profiler := prof.New()
			vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
			defer vm.Close()
			var runErr error
			poll(t, func() bool {
				before, entries := exitsOf(profiler)["bridge"], nativeEntries(profiler)
				if runErr = vm.Run(context.Background()); runErr != nil {
					return true
				}
				count, err := vm.Pop()
				if runErr = err; runErr != nil {
					return true
				}
				if _, runErr = vm.Pop(); runErr != nil {
					return true
				}
				vm.Reset()
				vm.Flush()
				if nativeEntries(profiler) > entries {
					bridges, yields = append(bridges, exitsOf(profiler)["bridge"]-before), append(yields, int32(count.(types.I32)))
				}
				return len(bridges) == runs
			})
			require.NoError(t, runErr)
			return bridges, yields
		}

		for _, container := range []types.Type{i32Map, i32Array} {
			bridges, yields := run(walk(container, false), 8)
			for i := range bridges {
				require.Equal(t, int32(n), yields[i])
				require.LessOrEqual(t, bridges[i], float64(2), "%s run %d: a quiet walk bridges its *.iter and its end, not its %d elements", container, i, n)
			}
		}
		// The first native run may enter its OSR code only late in the walk,
		// once the compile finishes; the second enters before the walk starts.
		bridges, yields := run(walk(i32Map, true), 2)
		require.Equal(t, int32(2*n), yields[1])
		require.Greater(t, bridges[1], float64(2), "a walk a rehash moves takes the Go step")
	})

	t.Run("steps a walker in place and in native code after the SSA pass rewrites its loop", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		i32Type, i64Type, strType := types.TypeI32(), types.TypeI64(), types.TypeString()
		type step func(b *instr.Builder)
		none := func(*instr.Builder) {}
		strlen := func(b *instr.Builder) { b.Emit(instr.STRING_LEN) }
		// A container holds n elements. Constants 1 to 4 are strings; fresh
		// concatenates two of them, so the container owns the only reference
		// to it.
		const n = 16
		consts := []types.Value{types.String("a"), types.String("bb"), types.String("ccc"), types.String("héyx")}
		fresh := func(k int) step {
			return func(b *instr.Builder) {
				b.Emit(instr.CONST_GET, uint64(1+k%4)).Emit(instr.CONST_GET, uint64(1+k/4%4)).Emit(instr.STRING_CONCAT)
			}
		}
		pairs := func(key, value func(k int) step) step {
			return func(b *instr.Builder) {
				for k := range n {
					key(k)(b)
					value(k)(b)
				}
				b.Emit(instr.I32_CONST, n).Emit(instr.MAP_NEW, 0)
			}
		}
		elems := func(elem func(k int) step) step {
			return func(b *instr.Builder) {
				for k := range n {
					elem(k)(b)
				}
				b.Emit(instr.I32_CONST, n).Emit(instr.ARRAY_NEW, 0)
			}
		}
		text := func(b *instr.Builder) { b.Emit(instr.CONST_GET, 4) }
		type row struct {
			name  string
			iter  instr.Opcode
			typ   types.Type
			tag   []types.Type
			build step
			conv  []step
		}
		walks := []row{
			{"string runes", instr.STRING_ITER, strType, []types.Type{i32Type}, text, []step{none}},
			{"string rune strings", instr.STRING_ITER, strType, []types.Type{strType}, text, []step{strlen}},
		}
		// Each scalar kind walks values at its edges, constants from 5 on,
		// and the string kind fresh strings: a map of every key kind and value
		// kind, every key kind's keys, and every kind's array by element and
		// by index and element. conv folds a value into an i32.
		scalar := func(values ...types.Value) func(k int) step {
			at := 1 + len(consts)
			consts = append(consts, values...)
			return func(k int) step { return func(b *instr.Builder) { b.Emit(instr.CONST_GET, uint64(at+k%len(values))) } }
		}
		fold := func(b *instr.Builder) {
			b.Emit(instr.DUP).Emit(instr.I64_CONST, 32).Emit(instr.I64_SHR_S).Emit(instr.I64_XOR).Emit(instr.I64_TO_I32)
		}
		negative, nan := math.Copysign(0, -1), math.NaN()
		kinds := []struct {
			typ  types.Type
			elem func(k int) step
			conv step
		}{
			{types.TypeI1(), scalar(types.I1(false), types.I1(true)), none},
			{types.TypeI8(), scalar(types.I8(-128), types.I8(-1), types.I8(5), types.I8(127)), none},
			{i32Type, scalar(types.I32(-1), types.I32(math.MinInt32), types.I32(7), types.I32(math.MaxInt32)), none},
			{i64Type, scalar(types.I64(-1), types.I64(1<<48), types.I64(-1<<48), types.I64(1<<50), types.I64(-1<<50), types.I64(math.MinInt64), types.I64(math.MaxInt64)), fold},
			{types.TypeF32(), scalar(types.F32(nan), types.F32(negative), types.F32(math.Inf(1)), types.F32(math.Inf(-1)), types.F32(1.5)), func(b *instr.Builder) { b.Emit(instr.I32_REINTERPRET_F32) }},
			{types.TypeF64(), scalar(types.F64(nan), types.F64(negative), types.F64(math.Inf(1)), types.F64(math.Inf(-1)), types.F64(1.5)), func(b *instr.Builder) { b.Emit(instr.I64_REINTERPRET_F64); fold(b) }},
			{strType, fresh, strlen},
		}
		for _, key := range kinds {
			for _, value := range kinds {
				walks = append(walks, row{fmt.Sprintf("%s to %s map entries", key.typ, value.typ), instr.MAP_ITER, types.NewMapType(key.typ, value.typ), []types.Type{key.typ, value.typ}, pairs(key.elem, value.elem), []step{key.conv, value.conv}})
			}
			walks = append(walks,
				row{fmt.Sprintf("%s map keys", key.typ), instr.MAP_ITER, types.NewMapType(key.typ, i32Type), []types.Type{key.typ}, pairs(key.elem, func(int) step { return func(b *instr.Builder) { b.Emit(instr.I32_CONST, 1) } }), []step{key.conv}},
				row{fmt.Sprintf("%s array elements", key.typ), instr.ARRAY_ITER, types.NewArrayType(key.typ), []types.Type{key.typ}, elems(key.elem), []step{key.conv}},
				row{fmt.Sprintf("%s array entries", key.typ), instr.ARRAY_ITER, types.NewArrayType(key.typ), []types.Type{i32Type, key.typ}, elems(key.elem), []step{none, key.conv}},
			)
		}
		for _, w := range walks {
			// walk sums what each step yields, plus 2*3, which the pass
			// folds, over the walk of its container.
			b := instr.NewBuilder()
			loop, got, done := b.Label(), b.Label(), b.Label()
			b.Emit(instr.LOCAL_GET, 0).Emit(w.iter, 0)
			b.Bind(loop).Resume([]uint64{0}, got).Br(done)
			b.Bind(got)
			for j := len(w.conv) - 1; j >= 0; j-- {
				b.Emit(instr.SWAP)
				w.conv[j](b)
				b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
			}
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 2).Emit(instr.I32_CONST, 3).Emit(instr.I32_MUL).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(loop)
			b.Bind(done).Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
			code, err := b.Assemble()
			require.NoError(t, err)
			walk := &types.Function{Typ: &types.FunctionType{Params: []types.Type{w.typ}, Returns: []types.Type{i32Type}}, Locals: []types.Type{i32Type}, Code: instr.Marshal(code)}
			// The module never compiles.
			b = instr.NewBuilder()
			b.Append(refuse()...)
			w.build(b)
			b.Emit(instr.CONST_GET, 0).Emit(instr.CALL)
			code, err = b.Assemble()
			require.NoError(t, err)
			tag := &types.Tag{Name: "item", Type: &types.FunctionType{Params: w.tag}}
			// build is the program over its own copy of walk, which the pass rewrites in place.
			build := func() *program.Program {
				copied := *walk
				opts := []func(*program.Program){program.WithTags(tag), program.WithConstants(append([]types.Value{&copied}, consts...)...)}
				if w.typ != strType {
					opts = append(opts, program.WithTypes(w.typ))
				}
				return program.New(code, opts...)
			}
			prog := build()
			require.NoError(t, program.Verify(prog))
			optimized, err := optimize.New(optimize.O3).Optimize(build())
			require.NoError(t, err)
			require.NoError(t, program.Verify(optimized))
			require.NotEqual(t, walk.Code, optimized.Constants[0].(*types.Function).Code, "the pass rewrites the walk")

			// outcome is what one Run leaves: its sum, the heap values
			// live when the walk ends and once the frame is reset beyond
			// the program's own, and the walker's Fn calls; and the most
			// bridge exits and all the deopts of the Runs that entered
			// native code.
			type outcome struct {
				sum        types.Value
				held, live int
				calls      int
				bridges    float64
				deopts     float64
			}
			// run measures one Run of prog: threaded at an exact tick,
			// whose hook wraps the Fn of each continuation it finds,
			// or, when native, Runs until the third that enters native
			// code, whose values it keeps.
			run := func(prog *program.Program, native bool) outcome {
				var out outcome
				wrapped := map[*interp.Continuation]bool{}
				opts := []interp.Option{interp.WithThreshold(-1), interp.WithTick(1), interp.WithHook(func(vm *interp.Interpreter) error {
					for addr := 1; addr < vm.HeapLen(); addr++ {
						value, err := vm.Load(addr)
						c, ok := value.(*interp.Continuation)
						if err != nil || !ok || wrapped[c] {
							continue
						}
						wrapped[c] = true
						body := c.Fn
						c.Fn = func(vm *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
							out.calls++
							return body(vm, params, results)
						}
					}
					return nil
				})}
				profiler := prof.New()
				if native {
					opts = []interp.Option{interp.WithThreshold(1), interp.WithProfiler(profiler)}
				}
				vm := interp.MustNew(prog, opts...)
				t.Cleanup(func() { require.NoError(t, vm.Close()) })
				base, runs := liveOf(vm), 0
				var runErr error
				poll(t, func() bool {
					exits, entries := exitsOf(profiler), nativeEntries(profiler)
					if runErr = vm.Run(context.Background()); runErr != nil {
						return true
					}
					sum, err := vm.Pop()
					if runErr = err; runErr != nil {
						return true
					}
					held := liveOf(vm)
					vm.Reset()
					vm.Flush()
					out.sum, out.held, out.live = sum, held-base, liveOf(vm)-base
					if native && nativeEntries(profiler) > entries {
						runs++
						out.bridges = max(out.bridges, exitsOf(profiler)["bridge"]-exits["bridge"])
						out.deopts += exitsOf(profiler)["deopt"] - exits["deopt"]
					}
					return !native || runs == 3
				})
				require.NoError(t, runErr)
				if !native {
					require.NotEmpty(t, wrapped, "the hook saw the walker")
				}
				return out
			}
			threaded, rewritten, native := run(prog, false), run(optimized, false), run(optimized, true)

			require.Equal(t, threaded.sum, rewritten.sum, "the rewritten walk yields the same values")
			require.Equal(t, threaded.sum, native.sum, "native code yields the same values")
			require.Equal(t, threaded.held, rewritten.held, "the rewritten walk holds the same heap values when it ends")
			require.Equal(t, threaded.live, rewritten.live, "the rewritten walk leaves the same heap values live")
			require.Equal(t, threaded.live, native.live, "native code leaves the same heap values live")
			require.Zero(t, threaded.calls, "the walk steps in place")
			require.Zero(t, rewritten.calls, "the rewritten walk steps in place")
			// Only the walk compiles, so only it bridges: its *.iter, and its
			// end where Baseline code ends it, and a string walk each step.
			require.Zero(t, native.deopts, "native code runs the rewritten walk without deopting")
			if w.iter != instr.STRING_ITER {
				require.LessOrEqual(t, native.bridges, float64(2), "native code steps each of the walk's %d elements", n)
			}
		}
	})

	t.Run("starts a fresh continuation body natively under its RESUME's prompt", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		const n = 64
		unary := &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		// helper yields its argument and returns it once resumed.
		b := instr.NewBuilder()
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.SUSPEND, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		helper := &types.Function{Typ: unary, Code: instr.Marshal(code)}

		tests := []struct {
			name string
			// body emits the body's code: f(x) i32 with two i32 locals,
			// calling helper through constant 1.
			body func(b *instr.Builder)
			hook bool
			// steady reports that a run starts every body natively: no
			// deopt, and no call or RESUME the interpreter serves.
			steady bool
			// exits are the exit kinds only a natively started body takes,
			// none for a body whose own loop enters native code anyway.
			exits []string
		}{
			{
				name: "a body that returns",
				body: func(b *instr.Builder) {
					b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 3).Emit(instr.I32_MUL).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.RETURN)
				},
				steady: true,
			},
			{
				name: "a body whose helper suspends",
				body: func(b *instr.Builder) {
					b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 1).Emit(instr.CALL).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.RETURN)
				},
				// The helper's suspension switches natively to the body's
				// prompt, which Go pushes under the threaded RESUME.
				steady: true,
			},
			{
				name: "a body that traps under the RESUME's handler",
				body: func(b *instr.Builder) {
					b.Emit(instr.I32_CONST, 100).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 7).Emit(instr.I32_SUB).Emit(instr.I32_DIV_S).Emit(instr.RETURN)
				},
				exits: []string{"deopt"},
			},
			{
				name: "a body that loops under a hook",
				body: func(b *instr.Builder) {
					loop, done := b.Label(), b.Label()
					b.Bind(loop).Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_GE_S).BrIf(done)
					b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 2).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
					b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2).Br(loop)
					b.Bind(done).Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
				},
				hook: true,
			},
		}
		for _, tt := range tests {
			b := instr.NewBuilder()
			tt.body(b)
			code, err := b.Assemble()
			require.NoError(t, err)
			body := &types.Function{Typ: unary, Locals: []types.Type{types.TypeI32(), types.TypeI32()}, Code: instr.Marshal(code)}

			// The driver sums, for i in [0, n), what a fresh continuation
			// over body yields or returns for i, 1000 for a trap.
			b = instr.NewBuilder()
			loop, from, to, got, catch, next, done := b.Label(), b.Label(), b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
			b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, n).Emit(instr.I32_GE_S).BrIf(done)
			b.Bind(from).Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Resume([]uint64{0}, got)
			b.Bind(to).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(next)
			b.Bind(got).Emit(instr.DROP).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(next)
			b.Bind(catch).Emit(instr.DROP).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1000).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
			b.Bind(next).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
			b.Bind(done).Emit(instr.LOCAL_GET, 1)
			b.Try(from, to, catch, 2)
			code, err = b.Assemble()
			require.NoError(t, err)
			prog := program.New(code, program.WithConstants(body, helper), program.WithLocals(types.TypeI32(), types.TypeI32()),
				program.WithHandlers(b.Handlers()...), program.WithTags(yield))
			require.NoError(t, program.Verify(prog))

			profiler := prof.New()
			opts := []interp.Option{interp.WithThreshold(1), interp.WithProfiler(profiler)}
			if tt.hook {
				opts = append(opts, interp.WithHook(func(*interp.Interpreter) error { return nil }))
			}
			vm := interp.MustNew(prog, opts...)
			t.Cleanup(func() { require.NoError(t, vm.Close()) })
			parity(t, prog, vm, profiler, func(vm *interp.Interpreter) (any, error) {
				if err := vm.Run(context.Background()); err != nil {
					return nil, err
				}
				return vm.Pop()
			}, func(exits map[string]float64) bool {
				if tt.steady {
					return exits["deopt"] == 0 && exits["call"] == 0 && exits["resume"] == 0
				}
				// A run can enter native code before the body compiles, so
				// the poll waits for a run that takes the exit a native
				// body takes.
				return tt.exits == nil || slices.ContainsFunc(tt.exits, func(kind string) bool { return exits[kind] > 0 })
			})
		}
	})

	t.Run("starts a body natively once it compiles under a native driver that served its RESUME", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		const n = 64
		unary := &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}
		b := instr.NewBuilder()
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 3).Emit(instr.I32_MUL).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		body := &types.Function{Typ: unary, Code: instr.Marshal(code)}
		// The driver sums, for i in [0, n), what a fresh continuation over
		// body returns for i, but only while global 0 is set: until then the
		// body has never run, so it compiles after the driver does.
		b = instr.NewBuilder()
		loop, next, done := b.Label(), b.Label(), b.Label()
		b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, n).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.GLOBAL_GET, 0).Emit(instr.I32_EQZ).BrIf(next)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Resume(nil)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		b.Bind(next).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 1)
		code, err = b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithConstants(body), program.WithLocals(types.TypeI32(), types.TypeI32()), program.WithGlobals(types.TypeI32()))
		require.NoError(t, program.Verify(prog))

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		// run runs the driver with global 0 at on and reports whether the
		// run entered native code and the exits it took.
		run := func(on int32) (bool, map[string]float64, error) {
			entries, before := nativeEntries(profiler), exitsOf(profiler)
			err := vm.SetGlobal(0, types.BoxI32(on))
			if err == nil {
				err = vm.Run(context.Background())
			}
			if err == nil {
				_, err = vm.Pop()
			}
			vm.Reset()
			vm.Flush()
			exits := exitsOf(profiler)
			for kind := range exits {
				exits[kind] -= before[kind]
			}
			return nativeEntries(profiler) > entries, exits, err
		}
		var native bool
		var runErr error
		poll(t, func() bool {
			native, _, runErr = run(0)
			return runErr != nil || native
		})
		require.NoError(t, runErr)
		// The driver runs natively and serves the body's RESUME, which
		// submits the body. Its code must start the body natively well
		// before the driver's entry site would drain on its own cadence.
		const runs = 128
		var exits map[string]float64
		var k int
		poll(t, func() bool {
			native, exits, runErr = run(1)
			k++
			return runErr != nil || native && exits["resume"] == 0 || k == runs
		})
		require.NoError(t, runErr)
		require.True(t, native && exits["resume"] == 0)
	})

	t.Run("switches a continuation's body natively between its RESUME and its SUSPEND", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		// What a row does not state: how often an exit is taken, and a run
		// under a hook or the automatic policy.
		tests := []struct {
			name string
			step func(b *instr.Builder)
			// automatic runs under the automatic policy instead of threshold
			// 1, so the body's code and resume entry may come after its
			// resumer's.
			automatic bool
			hook      bool
			// exits bounds each exit kind of a steady run, in which every
			// switch stays native, past the prepare exits of its image; nil
			// for a body that leaves native code.
			exits map[string]float64
		}{
			{
				name:      "a generator under the automatic policy",
				step:      func(b *instr.Builder) { b.Emit(instr.SUSPEND, 0) },
				automatic: true,
				exits:     map[string]float64{},
			},
			{
				name:      "a generator whose helper awaits 3 deep under the automatic policy",
				step:      awaited(3),
				automatic: true,
				exits:     map[string]float64{},
			},
			{
				name: "a generator whose host call nests a native run that abandons",
				step: func(b *instr.Builder) {
					skip := b.Label()
					b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 2).Emit(instr.I32_NE).BrIf(skip)
					b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 2).Emit(instr.I32_SUB).Emit(instr.CONST_GET, 2).Emit(instr.CONST_GET, 1).Emit(instr.CALL).Emit(instr.I32_ADD)
					b.Bind(skip).Emit(instr.SUSPEND, 0)
				},
				exits: map[string]float64{"deopt": 1, "call": 1},
			},
			{
				name:  "a nested generator whose inner body traps under its handler once resumed",
				step:  resumed(14),
				exits: map[string]float64{"deopt": 1},
			},
			{
				name: "a nested generator under a hook",
				step: resumed(3),
				hook: true,
			},
			{
				name: "a generator under a hook",
				step: func(b *instr.Builder) { b.Emit(instr.SUSPEND, 0) },
				hook: true,
			},
		}
		for _, tt := range tests {
			prog := switched(drive{}, tt.step)

			profiler := prof.New()
			opts := []interp.Option{interp.WithThreshold(1), interp.WithProfiler(profiler)}
			if tt.automatic {
				opts[0] = interp.WithThreshold(0)
			}
			if tt.hook {
				opts = append(opts, interp.WithHook(func(*interp.Interpreter) error { return nil }))
			}
			vm := interp.MustNew(prog, opts...)
			t.Cleanup(func() { require.NoError(t, vm.Close()) })
			parity(t, prog, vm, profiler, func(vm *interp.Interpreter) (any, error) {
				if err := vm.Run(context.Background()); err != nil {
					return nil, err
				}
				return vm.Pop()
			}, func(exits map[string]float64) bool {
				if tt.exits == nil {
					return true
				}
				// Each run's continuation is fresh, so a native suspension
				// prepares its image once, an asking driver's first RESUME,
				// threaded ahead of its loop, included: a run with none
				// switched threaded.
				return exits["suspend"] > 0 && exits["deopt"] == tt.exits["deopt"] && exits["call"] == tt.exits["call"]
			})
		}
	})

	t.Run("serves the RESUME of a host body for a native driver", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		const n = 64
		i32 := types.TypeI32()
		gen := &types.FunctionType{Returns: []types.Type{i32}}
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{i32}}}
		other := &types.Tag{Name: "other", Type: &types.FunctionType{Params: []types.Type{i32}}}
		third := &types.Tag{Name: "third", Type: &types.FunctionType{Params: []types.Type{i32}}}
		boom := errors.New("boom")
		// drive, constant 0, sums what the continuation it takes yields and
		// returns, spinning 8 times a step so that its native code pays for
		// the served exit.
		b := instr.NewBuilder()
		step, got, spin := b.Label(), b.Label(), b.Label()
		b.Emit(instr.LOCAL_GET, 0)
		b.Bind(step).Resume([]uint64{0}, got).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.RETURN)
		b.Bind(got).Emit(instr.SWAP).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 2)
		b.Bind(spin).Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_TEE, 2).Emit(instr.I32_CONST, 8).Emit(instr.I32_LT_S).BrIf(spin)
		b.Br(step)
		code, err := b.Assemble()
		require.NoError(t, err)
		drive := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.NewContinuationType(gen)}, Returns: []types.Type{i32}}, Locals: []types.Type{i32, i32}, Code: instr.Marshal(code)}
		// The module runs drive over global 0 as a continuation's body under
		// a prompt that takes other, whose clause drops the value and resumes
		// the rest.
		b = instr.NewBuilder()
		taken, again, retaken, end := b.Label(), b.Label(), b.Label(), b.Label()
		b.Emit(instr.GLOBAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Resume([]uint64{1}, taken).Br(end)
		b.Bind(taken).Emit(instr.SWAP).Emit(instr.DROP)
		b.Bind(again).Resume([]uint64{1}, retaken).Br(end)
		b.Bind(retaken).Emit(instr.SWAP).Emit(instr.DROP).Br(again)
		b.Bind(end)
		code, err = b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithConstants(drive), program.WithGlobals(types.NewContinuationType(gen)), program.WithTags(yield, other, third))
		require.NoError(t, program.Verify(prog))

		tests := []struct {
			name string
			// end is what the body does at step 5 instead of yielding.
			end func(results []types.Boxed) (int, *types.Tag, error)
			// steady reports a run in which every step stays native.
			steady bool
		}{
			{
				name:   "a host body",
				steady: true,
			},
			{
				name: "a host body that returns an error",
				end:  func([]types.Boxed) (int, *types.Tag, error) { return 0, nil, boom },
			},
			{
				name: "a host body that panics",
				end:  func([]types.Boxed) (int, *types.Tag, error) { panic(boom) },
			},
			{
				name: "a host body that returns more values than its type takes",
				end: func(results []types.Boxed) (int, *types.Tag, error) {
					copy(results, []types.Boxed{types.BoxI32(1), types.BoxI32(2)})
					return 2, nil, nil
				},
			},
			{
				name: "a host body that suspends a tag only an outer prompt takes",
				end: func(results []types.Boxed) (int, *types.Tag, error) {
					results[0] = types.BoxI32(5)
					return 1, other, nil
				},
			},
			{
				name: "a host body that suspends a tag no prompt takes",
				end: func(results []types.Boxed) (int, *types.Tag, error) {
					results[0] = types.BoxI32(5)
					return 1, third, nil
				},
			},
		}
		for _, tt := range tests {
			// body yields (k*k)%97 for k in [0, n), except as tt.end at 5,
			// then returns 1000.
			body := func() *interp.Continuation {
				k := 0
				return interp.NewContinuation(gen, func(_ *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
					k++
					switch {
					case k-1 == 5 && tt.end != nil:
						return tt.end(results)
					case k-1 < n:
						results[0] = types.BoxI32(int32((k - 1) * (k - 1) % 97))
						return 1, yield, nil
					}
					results[0] = types.BoxI32(1000)
					return 1, nil, nil
				})
			}
			profiler := prof.New()
			vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
			t.Cleanup(func() { require.NoError(t, vm.Close()) })
			parity(t, prog, vm, profiler, func(vm *interp.Interpreter) (any, error) {
				addr, err := vm.Alloc(body())
				if err == nil {
					err = vm.SetGlobal(0, types.BoxRef(addr))
				}
				if err == nil {
					err = vm.Run(context.Background())
				}
				if err != nil {
					return nil, err
				}
				return vm.Pop()
			}, func(exits map[string]float64) bool {
				if !tt.steady {
					return exits["resume"] > 0
				}
				return exits["deopt"] == 0 && exits["resume"] == n
			})
		}
	})

	t.Run("selects a native RESUME's clause by the tag each native suspension records", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		// gen suspends ping with 1 and pong with 2 in turn; the driver's ping
		// clause adds the delivered value and its pong clause adds 100 times
		// it, so a clause taken for the other tag changes the sum.
		ping := &types.Tag{Name: "ping", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		pong := &types.Tag{Name: "pong", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		typ := &types.FunctionType{Returns: []types.Type{types.TypeI32()}}
		gen := types.NewFunctionBuilder(typ)
		loop := gen.Label()
		gen.Bind(loop).Emit(instr.I32_CONST, 1).Emit(instr.SUSPEND, 0).Emit(instr.I32_CONST, 2).Emit(instr.SUSPEND, 1).Br(loop)
		// The driver keeps the handle on the stack, its one reference, and
		// counts steps in local 0 and the sum in local 1.
		b := instr.NewBuilder()
		next, pinged, ponged, done := b.Label(), b.Label(), b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW)
		b.Bind(next).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1000).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Resume([]uint64{0, 1}, pinged, ponged).Br(done)
		b.Bind(pinged).Emit(instr.SWAP).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(next)
		b.Bind(ponged).Emit(instr.SWAP).Emit(instr.I32_CONST, 100).Emit(instr.I32_MUL).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(next)
		b.Bind(done).Emit(instr.DROP).Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		driver := &types.Function{Typ: typ, Locals: []types.Type{types.TypeI32(), types.TypeI32()}, Code: instr.Marshal(code)}
		prog := program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL)},
			program.WithTags(ping, pong), program.WithConstants(gen.MustBuild(), driver))

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		// run runs prog once, requires the threaded sum, and reports whether
		// the driver ran natively and rewound gen in native code every step:
		// no RESUME exit, no deopt, and no Go preparation of the image
		// (ExitSuspend) but the fresh image's first.
		run := func() bool {
			vm.Flush()
			entries, before := nativeEntries(profiler), exitsOf(profiler)
			require.NoError(t, vm.Run(context.Background()))
			got, err := vm.Pop()
			require.NoError(t, err)
			require.Equal(t, types.I32(500*1+500*2*100), got)
			vm.Reset()
			vm.Flush()
			after := exitsOf(profiler)
			return nativeEntries(profiler) > entries && after["resume"] == before["resume"] && after["deopt"] == before["deopt"] && after["suspend"]-before["suspend"] <= 1
		}
		// The driver rewinds gen and takes each clause natively.
		streak(t, 5, run)

	})

	t.Run("rewinds natively, past an OSR entry, an image a threaded tail call back to its body left, releasing the root reference once", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		// f suspends 1 and tail-calls g, which suspends 2 and tail-calls f.
		// Run threaded, g's tail call leaves f's frame running f through no
		// reference of its own, and the driver, entering its loop's native
		// code mid-run, rewinds the image f then suspends: a return or a
		// suspension that released f's reference there would free f.
		ping := &types.Tag{Name: "ping", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		typ := &types.FunctionType{Returns: []types.Type{types.TypeI32()}}
		body := func(value, next uint64) *types.Function {
			return types.NewFunctionBuilder(typ).Append(
				instr.MustNew(instr.I32_CONST, value), instr.MustNew(instr.SUSPEND, 0),
				instr.MustNew(instr.CONST_GET, next), instr.MustNew(instr.RETURN_CALL),
			).MustBuild()
		}
		const steps = 200000
		b := instr.NewBuilder()
		next, pinged, done := b.Label(), b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW)
		b.Bind(next).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, steps).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Resume([]uint64{0}, pinged).Br(done)
		b.Bind(pinged).Emit(instr.SWAP).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(next)
		b.Bind(done).Emit(instr.DROP).Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		driver := &types.Function{Typ: typ, Locals: []types.Type{types.TypeI32(), types.TypeI32()}, Code: instr.Marshal(code)}
		prog := program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.CALL)},
			program.WithTags(ping), program.WithConstants(body(1, 1), body(2, 0), driver))

		// The driver runs once per interpreter, so each attempt is a fresh
		// one: the threaded sum and the heap's live values must hold, and
		// the attempt counts once the driver entered native code.
		var got types.Value
		var live, reset int
		var runErr error
		poll(t, func() bool {
			profiler := prof.New()
			vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
			defer vm.Close()
			live = liveOf(vm)
			if runErr = vm.Run(context.Background()); runErr != nil {
				return true
			}
			if got, runErr = vm.Pop(); runErr != nil {
				return true
			}
			vm.Reset()
			reset = liveOf(vm)
			vm.Flush()
			return got != types.I32(steps/2*1+steps/2*2) || live != reset || nativeEntries(profiler) > 0
		})
		require.NoError(t, runErr)
		require.Equal(t, types.I32(steps/2*1+steps/2*2), got)
		require.Equal(t, live, reset)
	})

	t.Run("keeps the borrowed parameter of an image a nested Resume restores natively above depth 1 and that suspends again", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		// A body borrows its parameter and suspends 3 times before it
		// returns 7. The native driver d(h, s) calls the host function r,
		// whose nested Resumes start h with s and restore it through the Go
		// entry above depth 1; each restored body suspends natively again,
		// moving the parameter into its new image, which owns it. r records
		// the parameter's count after each step against its count at entry,
		// which a native caller that lends it leaves one lower.
		i32, anyT := types.TypeI32(), types.TypeAny()
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{i32}}}
		typ := &types.FunctionType{Params: []types.Type{anyT}, Returns: []types.Type{i32}}
		contType := types.NewContinuationType(typ)
		fb := types.NewFunctionBuilder(typ)
		loop, done := fb.Label(), fb.Label()
		fb.Bind(loop).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 3).Emit(instr.I32_GE_S).BrIf(done)
		fb.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		fb.Emit(instr.LOCAL_GET, 1).Emit(instr.SUSPEND, 0).Br(loop)
		fb.Bind(done).Emit(instr.I32_CONST, 7).Emit(instr.RETURN)
		body := fb.MustBuild()
		body.Locals = []types.Type{i32}
		var counts []int
		r := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{contType, anyT}, Returns: []types.Type{i32}},
			func(vm *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
				entry := vm.Heap().Count(params[1].Ref())
				vm.Heap().Retain(params[0])
				vm.Heap().Retain(params[1])
				cont, args, values := params[0], []types.Boxed{params[1]}, make([]types.Boxed, 2)
				for {
					n, tag, err := vm.Resume(vm.Context(), cont, args, values)
					if err != nil {
						return 0, nil, err
					}
					counts = append(counts, vm.Heap().Count(params[1].Ref())-entry)
					if tag == nil {
						results[0] = values[0]
						return n, nil, nil
					}
					cont, args = values[1], nil
				}
			})
		driver := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{contType, anyT}, Returns: []types.Type{i32}}).Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.CONST_GET, 3), instr.MustNew(instr.CALL), instr.MustNew(instr.RETURN)).MustBuild()
		// constants: 0 body, 1 driver, 2 the parameter, 3 r
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW), instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
		}, program.WithTags(yield), program.WithConstants(body, driver, types.String("p"), r))
		run := func(vm *interp.Interpreter) ([]int, types.Value, error) {
			counts = nil
			if err := vm.Run(context.Background()); err != nil {
				return nil, nil, err
			}
			got, err := vm.Pop()
			vm.Reset()
			vm.Flush()
			return counts, got, err
		}
		ref := interp.MustNew(prog, interp.WithThreshold(-1))
		want, got, err := run(ref)
		require.NoError(t, err)
		require.Equal(t, types.I32(7), got)
		ref.Close()

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		runs := 0
		var seen []int
		poll(t, func() bool {
			seen, got, err = run(vm)
			runs++
			return err != nil || got != types.I32(7) || !slices.Equal(want, seen) || runs >= 50 && nativeEntries(profiler) >= 300
		})
		require.NoError(t, err)
		require.Equal(t, types.I32(7), got)
		require.Equal(t, want, seen)
	})

	t.Run("releases the borrowed parameter of an image it rewinds natively above depth 1 once", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		// Bodies b1, b2 borrow their parameter, suspend 3 times, and return
		// 7 and 9. A driver d(h, s) starts h with s and resumes it at one
		// RESUME site; the module calls d on a b1 handle and a b2 handle, so
		// a served RESUME above depth 1 rewinds each body through the Go
		// entry, and the parameter Go releases on its return is the image's.
		i32, anyT := types.TypeI32(), types.TypeAny()
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{i32}}}
		typ := &types.FunctionType{Params: []types.Type{anyT}, Returns: []types.Type{i32}}
		body := func(ret uint64) *types.Function {
			fb := types.NewFunctionBuilder(typ)
			loop, done := fb.Label(), fb.Label()
			fb.Bind(loop).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 3).Emit(instr.I32_GE_S).BrIf(done)
			fb.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
			fb.Emit(instr.LOCAL_GET, 1).Emit(instr.SUSPEND, 0).Br(loop)
			fb.Bind(done).Emit(instr.I32_CONST, ret).Emit(instr.RETURN)
			f := fb.MustBuild()
			f.Locals = []types.Type{i32}
			return f
		}
		b := instr.NewBuilder()
		on, done := b.Label(), b.Label()
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Resume([]uint64{0}, on).Br(done)
		b.Bind(on).Emit(instr.SWAP).Emit(instr.DROP).Resume([]uint64{0}, on).Br(done)
		b.Bind(done).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		driver := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.NewContinuationType(typ), anyT}, Returns: []types.Type{i32}}).Append(code...).MustBuild()
		// constants: 0 b1, 1 b2, 2 the parameter, 3 driver
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW), instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.CONST_GET, 3), instr.MustNew(instr.CALL),
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CONT_NEW), instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.CONST_GET, 3), instr.MustNew(instr.CALL),
			instr.MustNew(instr.I32_ADD),
		}, program.WithTags(yield), program.WithConstants(body(7), body(9), body(0), driver))

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		_, counts := heapOf(vm)
		runs := 0
		var got types.Value
		var now []int
		var runErr error
		poll(t, func() bool {
			runs++
			if runErr = vm.Run(context.Background()); runErr != nil {
				return true
			}
			if got, runErr = vm.Pop(); runErr != nil {
				return true
			}
			vm.Reset()
			vm.Flush()
			_, now = heapOf(vm)
			return got != types.I32(16) || !slices.Equal(counts, now[:len(counts)]) || runs >= 50 && nativeEntries(profiler) >= 300
		})
		require.NoError(t, runErr)
		require.Equal(t, types.I32(16), got)
		require.Equal(t, counts, now[:len(counts)], "run %d", runs)
	})

	t.Run("serves a RESUME_THROW at a natively switched body's suspension", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		const n = 64
		i32 := types.TypeI32()
		gen := &types.FunctionType{Returns: []types.Type{i32}}
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{i32}}}
		// drive, constant 0, sums what a fresh continuation over constant 1
		// yields and returns, but throws 9 at its fifth suspension; its
		// handler returns the sum plus 100000.
		b := instr.NewBuilder()
		from, step, got, throw, to, catch := b.Label(), b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
		b.Bind(from).Emit(instr.CONST_GET, 1).Emit(instr.CONT_NEW)
		b.Bind(step).Resume([]uint64{0}, got).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.RETURN)
		b.Bind(got).Emit(instr.SWAP).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_TEE, 1).Emit(instr.I32_CONST, 5).Emit(instr.I32_EQ).BrIf(throw)
		b.Br(step)
		b.Bind(throw).Emit(instr.I32_CONST, 9).Emit(instr.SWAP).ResumeThrow([]uint64{0}, got).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.RETURN)
		b.Bind(to).Bind(catch).Emit(instr.DROP).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 100000).Emit(instr.I32_ADD).Emit(instr.RETURN)
		b.Try(from, to, catch, 2)
		code, err := b.Assemble()
		require.NoError(t, err)
		drive := &types.Function{Typ: &types.FunctionType{Returns: []types.Type{i32}}, Locals: []types.Type{i32, i32}, Code: instr.Marshal(code), Handlers: b.Handlers()}

		tests := []struct {
			name string
			// catch emits the body's handler of the exception thrown at its
			// suspension, nil for none.
			catch func(b *instr.Builder)
			// served is the RESUMEs the interpreter serves in a steady run.
			served float64
		}{
			{
				name:   "a body that runs a finally block and rethrows",
				served: 1,
				catch: func(b *instr.Builder) {
					b.Emit(instr.GLOBAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.GLOBAL_SET, 0).Emit(instr.THROW)
				},
			},
			{
				name:   "a body that does not catch",
				served: 1,
			},
			{
				// The handler's SUSPEND has no rewind entry, so the next
				// RESUME is served too.
				name:   "a body that catches and suspends again",
				served: 2,
				catch: func(b *instr.Builder) {
					b.Emit(instr.DROP).Emit(instr.I32_CONST, 777).Emit(instr.SUSPEND, 0).Emit(instr.I32_CONST, 5).Emit(instr.RETURN)
				},
			},
		}
		for _, tt := range tests {
			// The body yields its local 0 for each of its n steps and
			// returns 7.
			b := instr.NewBuilder()
			from, loop, to, done, catch := b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
			b.Bind(from).Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, n).Emit(instr.I32_GE_S).BrIf(done)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.SUSPEND, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
			b.Bind(to).Bind(done).Emit(instr.I32_CONST, 7).Emit(instr.RETURN)
			b.Bind(catch)
			if tt.catch != nil {
				tt.catch(b)
				b.Try(from, to, catch, 1)
			}
			code, err := b.Assemble()
			require.NoError(t, err)
			body := &types.Function{Typ: gen, Locals: []types.Type{i32}, Code: instr.Marshal(code), Handlers: b.Handlers()}
			// The module leaves drive's result and global 0, which counts
			// the finally blocks run.
			prog := program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL), instr.MustNew(instr.GLOBAL_GET, 0)},
				program.WithConstants(drive, body), program.WithGlobals(i32), program.WithTags(yield))
			require.NoError(t, program.Verify(prog))
			profiler := prof.New()
			vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
			t.Cleanup(func() { require.NoError(t, vm.Close()) })
			parity(t, prog, vm, profiler, func(vm *interp.Interpreter) (any, error) {
				if err := errors.Join(vm.SetGlobal(0, types.BoxI32(0)), vm.Run(context.Background())); err != nil {
					return nil, err
				}
				count, err := vm.Pop()
				if err != nil {
					return nil, err
				}
				sum, err := vm.Pop()
				return []types.Value{sum, count}, err
			}, func(exits map[string]float64) bool {
				return exits["resume"] == tt.served && exits["deopt"] == 0
			})
		}
	})

	t.Run("keeps an outer served RESUME's clause when a nested one at the same site fails", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		i32 := types.TypeI32()
		gen := &types.FunctionType{Returns: []types.Type{i32}}
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{i32}}}
		// drive, constant 0, resumes the continuation it takes, whose RESUME
		// native code serves, and returns what it returns plus 1000 or what it
		// yields plus 100; the real clause's offset is not the stand-in's.
		b := instr.NewBuilder()
		got := b.Label()
		b.Emit(instr.LOCAL_GET, 0).Resume([]uint64{0}, got).Emit(instr.I32_CONST, 1000).Emit(instr.I32_ADD).Emit(instr.RETURN)
		b.Bind(got).Emit(instr.DROP).Emit(instr.I32_CONST, 100).Emit(instr.I32_ADD).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		drive := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.NewContinuationType(gen)}, Returns: []types.Type{i32}}, Code: instr.Marshal(code)}
		// outer, constant 1, drives inner under a handler that catches its
		// throw and yields 5 to the drive running outer.
		b = instr.NewBuilder()
		from, to, catch := b.Label(), b.Label(), b.Label()
		b.Bind(from).Emit(instr.CONST_GET, 2).Emit(instr.CONT_NEW).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.RETURN)
		b.Bind(to).Bind(catch).Emit(instr.DROP).Emit(instr.I32_CONST, 5).Emit(instr.SUSPEND, 0).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		b.Try(from, to, catch, 0)
		code, err = b.Assemble()
		require.NoError(t, err)
		outer := &types.Function{Typ: gen, Code: instr.Marshal(code), Handlers: b.Handlers()}
		// inner, constant 2, throws.
		b = instr.NewBuilder()
		b.Emit(instr.I32_CONST, 9).Emit(instr.THROW)
		code, err = b.Assemble()
		require.NoError(t, err)
		inner := &types.Function{Typ: gen, Code: instr.Marshal(code)}
		prog := program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CONT_NEW), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
			program.WithConstants(drive, outer, inner), program.WithTags(yield))
		require.NoError(t, program.Verify(prog))
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		require.Equal(t, types.I32(105), parity(t, prog, vm, profiler, func(vm *interp.Interpreter) (any, error) {
			if err := vm.Run(context.Background()); err != nil {
				return nil, err
			}
			return vm.Pop()
		}, func(exits map[string]float64) bool {
			return exits["resume"] == 2
		}))
	})

	t.Run("moves a shared handle's image to a new handle and traps the old one as stale, yielding at the body root", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		const n = 64
		gen := &types.FunctionType{Returns: []types.Type{types.TypeI32()}}
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		// The body yields i for i in [0, n) and returns n.
		b := instr.NewBuilder()
		loop, done := b.Label(), b.Label()
		b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, n).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 0)
		b.Emit(instr.SUSPEND, 0)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		body := &types.Function{Typ: gen, Locals: []types.Type{types.TypeI32()}, Code: instr.Marshal(code)}
		// The driver sums what the body yields and returns, keeping
		// a copy of each handle delivered in local 2, so every
		// suspension finds its handle shared; at step global 0 it
		// resumes that copy instead, the handle the step's
		// suspension replaced, and ends.
		b = instr.NewBuilder()
		first, got, stale, finish := b.Label(), b.Label(), b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW)
		b.Bind(first).Resume([]uint64{0}, got)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(finish)
		b.Bind(got).Emit(instr.LOCAL_GET, 1).Emit(instr.GLOBAL_GET, 0).Emit(instr.I32_EQ).BrIf(stale)
		b.Emit(instr.LOCAL_TEE, 2).Emit(instr.SWAP).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(first)
		b.Bind(stale).Emit(instr.DROP).Emit(instr.DROP).Emit(instr.LOCAL_GET, 2).Resume(nil).Emit(instr.LOCAL_SET, 0)
		b.Bind(finish).Emit(instr.LOCAL_GET, 0)
		code, err = b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithConstants(body), program.WithTags(yield), program.WithGlobals(types.TypeI32()),
			program.WithLocals(types.TypeI32(), types.TypeI32(), types.NewContinuationType(gen)))
		require.NoError(t, program.Verify(prog))

		// run runs vm with its step-th handle resumed stale under
		// the heap limit, 0 for none, and returns its result or
		// error.
		run := func(vm *interp.Interpreter, step, limit int) (any, error) {
			vm.Reset()
			if err := vm.SetGlobal(0, types.BoxI32(int32(step))); err != nil {
				return nil, err
			}
			vm.Heap().SetLimit(limit)
			defer vm.Heap().SetLimit(0)
			if err := vm.Run(context.Background()); err != nil {
				return nil, err
			}
			return vm.Pop()
		}
		threaded := interp.MustNew(prog, interp.WithThreshold(-1))
		t.Cleanup(func() { require.NoError(t, threaded.Close()) })
		_, stalled := run(threaded, 5, 0)
		require.ErrorIs(t, stalled, interp.ErrContinuationConsumed)
		// The fewest heap slots a run needs, and so the limit at
		// which its first shared suspension cannot allocate the new
		// handle.
		need := 1
		for ; ; need++ {
			if _, err := run(threaded, -1, need); err == nil {
				break
			}
		}
		_, exhausted := run(threaded, -1, need-1)
		require.ErrorIs(t, exhausted, interp.ErrHeapExhausted)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		t.Cleanup(func() { require.NoError(t, vm.Close()) })
		base := liveOf(vm)
		parity(t, prog, vm, profiler, func(vm *interp.Interpreter) (any, error) { return run(vm, -1, 0) }, func(exits map[string]float64) bool {
			return exits["suspend"] >= n && exits["deopt"] == 0 && exits["call"] == 0
		})
		// Steady, every shared suspension allocates natively; the
		// old handle is consumed whichever code captured it, and a
		// run that cannot allocate fails as threaded code does.
		_, err = run(vm, 5, 0)
		require.Equal(t, stalled, err)
		_, err = run(vm, -1, need-1)
		require.Equal(t, exhausted, err)
		vm.Reset()
		vm.Flush()
		require.Equal(t, base, liveOf(vm))
	})

	t.Run("moves a shared handle's image to a new handle and traps the old one as stale, yielding from a helper", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		const n = 64
		gen := &types.FunctionType{Returns: []types.Type{types.TypeI32()}}
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		// Constant 1 yields its param.
		b := instr.NewBuilder()
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.SUSPEND, 0).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		await := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeI32()}}, Code: instr.Marshal(code)}
		// The body yields i for i in [0, n) and returns n.
		b = instr.NewBuilder()
		loop, done := b.Label(), b.Label()
		b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, n).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 0)
		b.Emit(instr.CONST_GET, 1).Emit(instr.CALL)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
		code, err = b.Assemble()
		require.NoError(t, err)
		body := &types.Function{Typ: gen, Locals: []types.Type{types.TypeI32()}, Code: instr.Marshal(code)}
		// The driver sums what the body yields and returns, keeping
		// a copy of each handle delivered in local 2, so every
		// suspension finds its handle shared; at step global 0 it
		// resumes that copy instead, the handle the step's
		// suspension replaced, and ends.
		b = instr.NewBuilder()
		first, got, stale, finish := b.Label(), b.Label(), b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW)
		b.Bind(first).Resume([]uint64{0}, got)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(finish)
		b.Bind(got).Emit(instr.LOCAL_GET, 1).Emit(instr.GLOBAL_GET, 0).Emit(instr.I32_EQ).BrIf(stale)
		b.Emit(instr.LOCAL_TEE, 2).Emit(instr.SWAP).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(first)
		b.Bind(stale).Emit(instr.DROP).Emit(instr.DROP).Emit(instr.LOCAL_GET, 2).Resume(nil).Emit(instr.LOCAL_SET, 0)
		b.Bind(finish).Emit(instr.LOCAL_GET, 0)
		code, err = b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithConstants(body, await), program.WithTags(yield), program.WithGlobals(types.TypeI32()),
			program.WithLocals(types.TypeI32(), types.TypeI32(), types.NewContinuationType(gen)))
		require.NoError(t, program.Verify(prog))

		// run runs vm with its step-th handle resumed stale under
		// the heap limit, 0 for none, and returns its result or
		// error.
		run := func(vm *interp.Interpreter, step, limit int) (any, error) {
			vm.Reset()
			if err := vm.SetGlobal(0, types.BoxI32(int32(step))); err != nil {
				return nil, err
			}
			vm.Heap().SetLimit(limit)
			defer vm.Heap().SetLimit(0)
			if err := vm.Run(context.Background()); err != nil {
				return nil, err
			}
			return vm.Pop()
		}
		threaded := interp.MustNew(prog, interp.WithThreshold(-1))
		t.Cleanup(func() { require.NoError(t, threaded.Close()) })
		_, stalled := run(threaded, 5, 0)
		require.ErrorIs(t, stalled, interp.ErrContinuationConsumed)
		// The fewest heap slots a run needs, and so the limit at
		// which its first shared suspension cannot allocate the new
		// handle.
		need := 1
		for ; ; need++ {
			if _, err := run(threaded, -1, need); err == nil {
				break
			}
		}
		_, exhausted := run(threaded, -1, need-1)
		require.ErrorIs(t, exhausted, interp.ErrHeapExhausted)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		t.Cleanup(func() { require.NoError(t, vm.Close()) })
		base := liveOf(vm)
		parity(t, prog, vm, profiler, func(vm *interp.Interpreter) (any, error) { return run(vm, -1, 0) }, func(exits map[string]float64) bool {
			return exits["suspend"] >= n && exits["deopt"] == 0 && exits["call"] == 0
		})
		// Steady, every shared suspension allocates natively; the
		// old handle is consumed whichever code captured it, and a
		// run that cannot allocate fails as threaded code does.
		_, err = run(vm, 5, 0)
		require.Equal(t, stalled, err)
		_, err = run(vm, -1, need-1)
		require.Equal(t, exhausted, err)
		vm.Reset()
		vm.Flush()
		require.Equal(t, base, liveOf(vm), "a failed run releases every handle")
	})

	t.Run("resumes threaded the inner prompts of an image native code captured", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		const n, k = 64, 16
		gen := &types.FunctionType{Returns: []types.Type{types.TypeI32()}}
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		other := &types.Tag{Name: "other", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		// Constant 1 yields its param, then suspends it with other;
		// constant 0, the outer body, resumes a fresh continuation over it
		// with 3i+1 for i in [0, n) under a prompt that takes only other,
		// which drops it, so each yield crosses that prompt and each other
		// stops there, and returns n.
		b := instr.NewBuilder()
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.SUSPEND, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.SUSPEND, 1).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		inner := &types.Function{Typ: &types.FunctionType{Params: []types.Type{types.TypeI32()}}, Code: instr.Marshal(code)}
		b = instr.NewBuilder()
		loop, done, taken, after := b.Label(), b.Label(), b.Label(), b.Label()
		b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, n).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 3).Emit(instr.I32_MUL).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD)
		b.Emit(instr.CONST_GET, 1).Emit(instr.CONT_NEW).Resume([]uint64{1}, taken).Br(after)
		b.Bind(taken).Emit(instr.DROP).Emit(instr.DROP)
		b.Bind(after).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
		code, err = b.Assemble()
		require.NoError(t, err)
		body := &types.Function{Typ: gen, Locals: []types.Type{types.TypeI32()}, Code: instr.Marshal(code)}

		// Constant 2, the driver, sums the first k values the body yields
		// and returns the sum and the suspended handle; the module calls it.
		b = instr.NewBuilder()
		first, got, stop := b.Label(), b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW)
		b.Bind(first).Resume([]uint64{0}, got).Emit(instr.UNREACHABLE)
		b.Bind(got).Emit(instr.SWAP).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_TEE, 1).Emit(instr.I32_CONST, k).Emit(instr.I32_EQ).BrIf(stop)
		b.Br(first)
		b.Bind(stop).Emit(instr.LOCAL_GET, 0).Emit(instr.SWAP).Emit(instr.RETURN)
		code, err = b.Assemble()
		require.NoError(t, err)
		drive := &types.Function{
			Typ:    &types.FunctionType{Returns: []types.Type{types.TypeI32(), types.NewContinuationType(gen)}},
			Locals: []types.Type{types.TypeI32(), types.TypeI32()},
			Code:   instr.Marshal(code),
		}
		prog := program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.CALL)},
			program.WithConstants(body, inner, drive), program.WithTags(yield, other))
		require.NoError(t, program.Verify(prog))

		want := 0
		for i := range n {
			want += 3*i + 1
		}
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		result := parity(t, prog, vm, profiler, func(vm *interp.Interpreter) (any, error) {
			if err := vm.Run(context.Background()); err != nil {
				return nil, err
			}
			handle, err := vm.PopBoxed()
			if err != nil {
				return nil, err
			}
			sum, err := vm.Pop()
			if err != nil {
				return nil, err
			}
			// Go resumes the rest threaded, from the host root prompt.
			total := int(sum.(types.I32))
			for {
				values := make([]types.Boxed, 2)
				n, tag, err := vm.Resume(context.Background(), handle, nil, values)
				values = values[:n]
				if err != nil || tag != yield {
					return []any{total, values, tag}, err
				}
				total += int(values[0].I32())
				handle = values[1]
			}
		}, func(exits map[string]float64) bool {
			// The run's continuation is fresh, so a native capture prepared
			// its image once; the Go resumes run threaded.
			return exits["deopt"] == 0 && exits["call"] == 0 && exits["suspend"] > 0
		})
		require.Equal(t, []any{want, []types.Boxed{types.BoxI32(n)}, (*types.Tag)(nil)}, result)
	})

	t.Run("deopts a native walker step over a cursor of another family", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		// walk sums the keys of a map walk, calling the host tamper after
		// each. No guest code reaches a walker of another family where a map
		// walker's step is, so tamper, once armed, turns the walker's cursor
		// into that of a rune walk over nothing (family walkRune, 2), whose
		// next step ends the walk.
		const n = 16
		b := instr.NewBuilder()
		loop, got, done := b.Label(), b.Label(), b.Label()
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_ITER, 0)
		b.Bind(loop).Resume([]uint64{0}, got).Br(done)
		b.Bind(got).Emit(instr.SWAP).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Emit(instr.CONST_GET, 1).Emit(instr.CALL).Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		mapType := types.NewMapType(types.TypeI32(), types.TypeI32())
		walk := &types.Function{Typ: &types.FunctionType{Params: []types.Type{mapType}, Returns: []types.Type{types.TypeI32()}}, Locals: []types.Type{types.TypeI32()}, Code: instr.Marshal(code)}
		armed := false
		tamper := interp.NewHostFunction(&types.FunctionType{}, func(vm *interp.Interpreter, _, _ []types.Boxed) (int, *types.Tag, error) {
			for addr := 1; armed && addr < vm.HeapLen(); addr++ {
				value, err := vm.Load(addr)
				if c, ok := value.(*interp.Continuation); err == nil && ok {
					if cur := reflect.ValueOf(c).Elem().FieldByName("cursor"); !cur.IsNil() {
						family := cur.Elem().FieldByName("family")
						reflect.NewAt(family.Type(), unsafe.Pointer(family.UnsafeAddr())).Elem().SetUint(2)
					}
				}
			}
			return 0, nil, nil
		})
		b = instr.NewBuilder()
		for k := range n {
			b.Emit(instr.I32_CONST, uint64(k+1)).Emit(instr.I32_CONST, 0)
		}
		b.Emit(instr.I32_CONST, n).Emit(instr.MAP_NEW, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		code, err = b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithConstants(walk, tamper), program.WithTypes(mapType),
			program.WithTags(&types.Tag{Name: "item", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}))
		require.NoError(t, program.Verify(prog))

		threaded := interp.MustNew(prog, interp.WithThreshold(-1))
		defer threaded.Close()
		base := liveOf(threaded)
		armed = true
		require.NoError(t, threaded.Run(context.Background()))
		result, err := threaded.Pop()
		require.NoError(t, err)
		threaded.Reset()
		threaded.Flush()
		want := types.I32(1)
		require.Equal(t, want, result)
		require.Equal(t, base, liveOf(threaded))

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		base, armed = liveOf(vm), false
		// The run before the tampered one steps every key natively: its loop
		// serves each call to tamper, so the next run's step is native too.
		var sum types.Value
		poll(t, func() bool {
			entries, calls := nativeEntries(profiler), exitsOf(profiler)["call"]
			sum, err = cycle(vm)
			return err != nil || sum != types.I32(n*(n+1)/2) || nativeEntries(profiler) > entries && exitsOf(profiler)["call"]-calls == n
		})
		require.NoError(t, err)
		require.Equal(t, types.I32(n*(n+1)/2), sum)
		entries, deopts := nativeEntries(profiler), exitsOf(profiler)["deopt"]
		armed = true
		sum, err = cycle(vm)
		require.NoError(t, err)
		require.Equal(t, want, sum)
		require.Greater(t, nativeEntries(profiler), entries, "the tampered run enters native code")
		require.Greater(t, exitsOf(profiler)["deopt"], deopts, "the tampered step deopts")
		require.Equal(t, base, liveOf(vm))
	})

	t.Run("reuses a resolved OSR site after Reset", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		prog := iterativeFibProgram(t, 200_000)
		want := runProgram(t, prog)

		profiler := prof.New()
		pool, err := interp.NewPool(prog, 2, interp.WithThreshold(1), interp.WithProfiler(profiler))
		require.NoError(t, err)
		defer pool.Close()
		first, err := pool.Get(context.Background())
		require.NoError(t, err)
		second, err := pool.Get(context.Background())
		require.NoError(t, err)

		var gotFirst, gotSecond types.Value
		var entries float64
		var runErr, firstErr, secondErr error
		poll(t, func() bool {
			runErr = first.Run(context.Background())
			if runErr != nil {
				return true
			}
			gotFirst, firstErr = first.Pop()
			if firstErr != nil {
				return true
			}
			runErr = second.Run(context.Background())
			if runErr != nil {
				return true
			}
			gotSecond, secondErr = second.Pop()
			if secondErr != nil {
				return true
			}
			first.Reset()
			second.Reset()
			first.Flush()
			second.Flush()
			entries, _ = profiler.Metric("vm_jit_entries_total", prof.Label{Key: "tier", Value: "optimized"})
			return entries > 0
		})
		require.NoError(t, runErr)
		require.NoError(t, firstErr)
		require.NoError(t, secondErr)
		require.Equal(t, want, gotFirst)
		require.Equal(t, want, gotSecond)
	})

	t.Run("recompiles a unit invalidated by a later-recorded site", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		prog := indirectFibCallsProgram(20, 50)
		want := runProgram(t, prog)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		metric := func(name string, labels ...prof.Label) float64 {
			vm.Flush()
			v, _ := profiler.Metric(name, labels...)
			return v
		}
		compiled := prof.Label{Key: "tier", Value: "baseline"}
		ok := prof.Label{Key: "outcome", Value: "ok"}
		poll(t, func() bool {
			err := vm.Run(context.Background())
			vm.Reset()
			return err != nil || metric("vm_jit_compiles_total", compiled, ok) >= 2
		})

		// 16 runs in a row that deopt nowhere: the recompile has landed.
		var got types.Value
		var runErr error
		prior := metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "deopt"})
		streak(t, 16, func() bool {
			got, runErr = cycle(vm)
			deopts := metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "deopt"})
			quiet := deopts == prior
			prior = deopts
			return runErr != nil || !sameValue(want, got) || quiet
		})
		require.NoError(t, runErr)
		requireEqualValue(t, want, got)
		var err error
		for range 16 {
			got, err = cycle(vm)
			require.NoError(t, err)
			requireEqualValue(t, want, got)
		}
		require.Equal(t, prior, metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "deopt"}))
	})

	t.Run("compiles a unit before its dynamic sites ran", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		prog := indirectFibCallsProgram(20, 50)
		want := runProgram(t, prog)

		var runErr, popErr error
		var got types.Value
		var unsupported, ok float64
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		poll(t, func() bool {
			runErr = vm.Run(context.Background())
			if runErr != nil {
				return true
			}
			got, popErr = vm.Pop()
			if popErr != nil {
				return true
			}
			vm.Reset()
			vm.Flush()
			unsupported, _ = profiler.Metric("vm_jit_compiles_total", prof.Label{Key: "tier", Value: "baseline"}, prof.Label{Key: "outcome", Value: "unsupported"})
			ok, _ = profiler.Metric("vm_jit_compiles_total", prof.Label{Key: "tier", Value: "baseline"}, prof.Label{Key: "outcome", Value: "ok"})
			return ok >= 1
		})
		require.NoError(t, runErr)
		require.NoError(t, popErr)
		require.Equal(t, want, got)
		require.Zero(t, unsupported)
	})

	t.Run("invalidates a speculated callee refuted by a second function", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		prog := applyProgram(t, 3000)

		wantVM := interp.MustNew(applyProgram(t, 3000), interp.WithThreshold(-1))
		defer wantVM.Close()
		require.NoError(t, wantVM.Run(context.Background()))
		want, err := wantVM.Pop()
		require.NoError(t, err)
		wantInc, err := wantVM.Const(1)
		require.NoError(t, err)
		wantIncRC, err := wantVM.RefCount(wantInc.Ref())
		require.NoError(t, err)
		wantDec, err := wantVM.Const(2)
		require.NoError(t, err)
		wantDecRC, err := wantVM.RefCount(wantDec.Ref())
		require.NoError(t, err)

		var runErr, popErr, rcErr error
		var got types.Value
		var gotIncRC, gotDecRC int
		var deopts float64
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		poll(t, func() bool {
			runErr = vm.Run(context.Background())
			if runErr != nil {
				return true
			}
			got, popErr = vm.Pop()
			if popErr != nil {
				return true
			}
			gotInc, err := vm.Const(1)
			if err != nil {
				popErr = err
				return true
			}
			gotIncRC, rcErr = vm.RefCount(gotInc.Ref())
			if rcErr != nil {
				return true
			}
			gotDec, err := vm.Const(2)
			if err != nil {
				popErr = err
				return true
			}
			gotDecRC, rcErr = vm.RefCount(gotDec.Ref())
			if rcErr != nil {
				return true
			}
			vm.Reset()
			vm.Flush()
			deopts, _ = profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "deopt"})
			return deopts >= 1
		})
		require.NoError(t, runErr)
		require.NoError(t, popErr)
		require.NoError(t, rcErr)
		require.Equal(t, want, got)
		require.Equal(t, wantIncRC, gotIncRC)
		require.Equal(t, wantDecRC, gotDecRC)
		require.GreaterOrEqual(t, deopts, float64(1))

		require.Less(t, deopts, float64(3000))
	})

	t.Run("recompiles a polymorphic speculated site generic", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		const n, runs = 200, 16
		b := instr.NewBuilder()
		loop, done, inner, counted, high, chosen := b.Label(), b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 3).Emit(instr.LOCAL_SET, 2)
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(n)).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 3)
		b.Bind(inner)
		b.Emit(instr.LOCAL_GET, 3).Emit(instr.I32_CONST, 8).Emit(instr.I32_GE_S).BrIf(counted)
		b.Emit(instr.LOCAL_GET, 3).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 3)
		b.Br(inner)
		b.Bind(counted)
		b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 0)
		b.Emit(instr.GLOBAL_GET, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_AND).Emit(instr.I32_CONST, 1).Emit(instr.I32_AND).BrIf(high)
		b.Emit(instr.CONST_GET, 1).Br(chosen)
		b.Bind(high).Emit(instr.CONST_GET, 2)
		b.Bind(chosen).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 1)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32(), types.TypeString(), types.TypeI32()), program.WithGlobals(types.TypeI32()),
			program.WithConstants(relayDynamicFunction(), bumpFunction(1), bumpFunction(3), types.String("s")))

		threaded := interp.MustNew(prog, interp.WithThreshold(-1))
		defer threaded.Close()
		require.NoError(t, threaded.SetGlobal(0, types.BoxI32(1)))
		require.NoError(t, threaded.Run(context.Background()))
		want, err := threaded.Pop()
		require.NoError(t, err)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		metric := func(name string, labels ...prof.Label) float64 {
			vm.Flush()
			v, _ := profiler.Metric(name, labels...)
			return v
		}
		deopts := func() float64 { return metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "deopt"}) }
		calls := func() float64 { return metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "call"}) }

		step := func() (types.Value, error) {
			if err := vm.SetGlobal(0, types.BoxI32(1)); err != nil {
				return nil, err
			}
			return cycle(vm)
		}

		compiled := prof.Label{Key: "tier", Value: "baseline"}
		ok := prof.Label{Key: "outcome", Value: "ok"}
		var runErr error
		poll(t, func() bool {
			runErr = vm.Run(context.Background())
			vm.Reset()
			return runErr != nil || metric("vm_jit_compiles_total", compiled, ok) >= 2
		})
		require.NoError(t, runErr)
		for range runs {
			require.NoError(t, vm.Run(context.Background()))
			vm.Reset()
		}

		// 16 runs in a row that deopt nowhere: the recompile has landed.
		turned := deopts()
		var got types.Value
		prior := turned
		streak(t, runs, func() bool {
			got, runErr = step()
			now := deopts()
			quiet := now == prior
			prior = now
			return runErr != nil || !sameValue(want, got) || quiet
		})
		require.NoError(t, runErr)
		requireEqualValue(t, want, got)
		require.Less(t, deopts()-turned, float64(8))

		settled, served := deopts(), calls()
		for range runs {
			got, runErr = step()
			require.NoError(t, runErr)
			requireEqualValue(t, want, got)
		}
		require.Equal(t, settled, deopts())
		require.Greater(t, calls(), served)
	})

	t.Run("traps a closure callee's site until native code records it", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		b := instr.NewBuilder()
		loop, done := b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 0).Emit(instr.CLOSURE_NEW).Emit(instr.LOCAL_SET, 1)
		b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0)
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(50)).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.CONST_GET, 1).Emit(instr.CALL).Emit(instr.DROP)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 0)
		code, err := b.Assemble()
		require.NoError(t, err)

		wrap := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeAny()}, Returns: []types.Type{types.TypeI32()}})
		wrap.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.CALL), instr.MustNew(instr.RETURN))
		prog := program.New(code, program.WithLocals(types.TypeI32(), types.TypeAny()),
			program.WithConstants(incFunction(), wrap.MustBuild()))
		want := runProgram(t, prog)

		vm := interp.MustNew(prog, interp.WithThreshold(1))
		defer vm.Close()
		require.NoError(t, vm.Run(context.Background()))
		got, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, want, got)
	})

	t.Run("keeps a caller entering while its closure callee's Baseline is pending", func(t *testing.T) {
		testenv.MustHaveJIT(t)

		prog := counterProgram()
		want := runProgram(t, prog)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(2*8), interp.WithProfiler(profiler))
		defer vm.Close()

		metric := func(name string, label prof.Label) float64 {
			v, _ := profiler.Metric(name, label)
			return v
		}
		entry, call := prof.Label{Key: "tier", Value: "optimized"}, prof.Label{Key: "kind", Value: "call"}

		var got types.Value
		var runErr, popErr error
		var entries, called float64
		poll(t, func() bool {
			vm.Flush()
			entered, exited := metric("vm_jit_entries_total", entry), metric("vm_jit_exits_total", call)
			if runErr = vm.Run(context.Background()); runErr != nil {
				return true
			}
			if got, popErr = vm.Pop(); popErr != nil {
				return true
			}
			vm.Reset()
			vm.Flush()
			entries, called = metric("vm_jit_entries_total", entry)-entered, metric("vm_jit_exits_total", call)-exited
			return entries > 0 && called == 0
		})
		require.NoError(t, runErr)
		require.NoError(t, popErr)
		require.Equal(t, want, got)
		require.Positive(t, entries)
		require.Zero(t, called)
	})

	t.Run("compiles a closure body reached only from native code", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		counter := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
			Captures(types.TypeI32()).
			Append(instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.DUP), instr.MustNew(instr.UPVAL_SET, 0), instr.MustNew(instr.RETURN)).
			MustBuild()
		gb := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeAny(), types.TypeI32())
		loop, done := gb.Label(), gb.Label()
		gb.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CLOSURE_NEW), instr.MustNew(instr.LOCAL_SET, 1))
		gb.Bind(loop).Append(instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_CONST, 64), instr.MustNew(instr.I32_GE_S)).BrIf(done)
		gb.Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.CALL), instr.MustNew(instr.DROP))
		gb.Append(instr.MustNew(instr.LOCAL_GET, 2), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.LOCAL_SET, 2)).Br(loop)
		gb.Bind(done).Append(instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.CALL), instr.MustNew(instr.RETURN))
		b := instr.NewBuilder()
		b.Emit(instr.I32_CONST, 7).Emit(instr.CONST_GET, 1).Emit(instr.CALL)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithConstants(counter, gb.MustBuild()))
		want := runProgram(t, prog)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		metric := func(name string, labels ...prof.Label) float64 {
			v, _ := profiler.Metric(name, labels...)
			return v
		}
		baseline, optimized := prof.Label{Key: "tier", Value: "baseline"}, prof.Label{Key: "tier", Value: "optimized"}
		call := prof.Label{Key: "kind", Value: "call"}
		entered := func() float64 {
			return metric("vm_jit_entries_total", baseline) + metric("vm_jit_entries_total", optimized)
		}

		var got types.Value
		var runErr, popErr error
		var compiled, entries, called float64
		poll(t, func() bool {
			vm.Flush()
			before, exited := entered(), metric("vm_jit_exits_total", call)
			if runErr = vm.Run(context.Background()); runErr != nil {
				return true
			}
			if got, popErr = vm.Pop(); popErr != nil {
				return true
			}
			vm.Reset()
			vm.Flush()
			compiled = metric("vm_jit_compiles_total", baseline, prof.Label{Key: "outcome", Value: "ok"})
			entries, called = entered()-before, metric("vm_jit_exits_total", call)-exited
			return compiled >= 2 && entries > 0 && called == 0
		})
		require.NoError(t, runErr)
		require.NoError(t, popErr)
		require.Equal(t, want, got)
		require.GreaterOrEqual(t, compiled, float64(2))
		require.Positive(t, entries)
		require.Zero(t, called)
	})

	t.Run("serves STRUCT_NEW_DEFAULT from the tcache and leaves threaded's heap", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		const n = 2000
		prog := links(n, -1, false)

		threaded := interp.MustNew(prog, interp.WithThreshold(-1))
		defer threaded.Close()
		require.NoError(t, threaded.Run(context.Background()))
		want, err := threaded.Pop()
		require.NoError(t, err)
		wantLen, wantCounts := heapOf(threaded)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		warm(t, vm, profiler)

		vm.Flush()
		before, _ := profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "bridge"})
		entered := nativeEntries(profiler)
		require.NoError(t, vm.Run(context.Background()))
		vm.Flush()
		after, _ := profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "bridge"})

		got, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, want, got)
		require.Greater(t, nativeEntries(profiler), entered)
		require.Less(t, after-before, float64(n)/32) // almost every allocation stays native
		gotLen, gotCounts := heapOf(vm)
		require.Equal(t, wantLen, gotLen)
		require.Equal(t, wantCounts, gotCounts)
	})

	t.Run("returns the tcache when a host value's Close panics in native code", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		record := node()
		b := instr.NewBuilder()
		loop, done, keep := b.Label(), b.Label(), b.Label()
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 2000).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1000).Emit(instr.I32_NE).BrIf(keep)
		b.Emit(instr.REF_NULL).Emit(instr.GLOBAL_SET, 0)
		b.Bind(keep)
		b.Emit(instr.STRUCT_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 2)
		b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.LOCAL_GET, 1).Emit(instr.STRUCT_SET)
		b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_SET, 1)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 0)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.TypeI32(), record, record),
			program.WithGlobals(types.TypeAny()), program.WithTypes(record))

		// hold stores a value whose Close panics in global 0, which iteration
		// 1000 releases.
		hold := func(vm *interp.Interpreter) {
			addr, err := vm.Alloc(&panicCloser{})
			require.NoError(t, err)
			require.NoError(t, vm.SetGlobal(0, types.BoxRef(addr)))
		}

		threaded := interp.MustNew(prog, interp.WithThreshold(-1))
		defer threaded.Close()
		hold(threaded)
		require.Error(t, threaded.Run(context.Background()))

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		warm(t, vm, profiler)
		vm.Flush()
		entered := nativeEntries(profiler)
		hold(vm)
		require.Error(t, vm.Run(context.Background()))
		vm.Flush()
		require.Greater(t, nativeEntries(profiler), entered)
		require.Equal(t, liveOf(threaded), liveOf(vm))
	})

	t.Run("builds no batch for a native call that allocates once", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		record := node()
		f := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
			Append(instr.MustNew(instr.STRUCT_NEW_DEFAULT, 0), instr.MustNew(instr.DROP), instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN)).
			MustBuild()
		b := instr.NewBuilder()
		loop, done := b.Label(), b.Label()
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 200).Emit(instr.I32_GE_S).BrIf(done)
		// The module never compiles, not even at its loop header, so f is
		// entered from threaded code, at depth 0, every call.
		b.Append(refuse()...)
		b.Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 0)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.TypeI32()), program.WithTypes(record), program.WithConstants(f))

		// A heap this small collects whenever a batch outgrows it.
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler), interp.WithHeap(8))
		defer vm.Close()
		warm(t, vm, profiler)

		// Its ledger retires f's code once the exits outweigh the work, so the
		// whole warm-up is the window native code ran in.
		cycles, _ := profiler.Metric("vm_gc_cycles_total")
		require.Positive(t, nativeEntries(profiler))
		require.Zero(t, cycles)
	})

	t.Run("returns the tcache to a callee that allocates at the heap limit", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		record := node()
		second := types.NewStructType(types.NewStructField(types.TypeI32()))
		g := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}})
		g.Append(refuse()...)
		g.Append(instr.MustNew(instr.STRUCT_NEW_DEFAULT, 1), instr.MustNew(instr.DROP), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.RETURN))

		// Each pass keeps a node, counts to 64 so its work pays for the call,
		// and calls g, which never compiles: native code reaches it through
		// ExitCall while its tcache holds the nodes it built ahead.
		b := instr.NewBuilder()
		loop, done, count, counted := b.Label(), b.Label(), b.Label(), b.Label()
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 2000).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.STRUCT_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 2)
		b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.LOCAL_GET, 1).Emit(instr.STRUCT_SET)
		b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_SET, 1)
		b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 3)
		b.Bind(count).Emit(instr.LOCAL_GET, 3).Emit(instr.I32_CONST, 64).Emit(instr.I32_GE_S).BrIf(counted)
		b.Emit(instr.LOCAL_GET, 3).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 3).Br(count)
		b.Bind(counted).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 0)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.TypeI32(), record, record, types.TypeI32()),
			program.WithTypes(record, second), program.WithConstants(g.MustBuild()))

		limit := fits(t, prog)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler), interp.WithHeapLimit(limit))
		defer vm.Close()
		warm(t, vm, profiler)

		vm.Flush()
		entered := nativeEntries(profiler)
		require.NoError(t, vm.Run(context.Background()))
		vm.Flush()
		require.Greater(t, nativeEntries(profiler), entered)
		got, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(2000), got)
	})

	t.Run("returns the tcache when a trap leaves native code mid-loop", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		prog := links(2000, 1500, false)

		threaded := interp.MustNew(prog, interp.WithThreshold(-1))
		defer threaded.Close()
		wantErr := threaded.Run(context.Background())
		require.Error(t, wantErr)
		wantLen, wantCounts := heapOf(threaded)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		warm(t, vm, profiler)

		vm.Flush()
		entered := nativeEntries(profiler)
		require.EqualError(t, vm.Run(context.Background()), wantErr.Error())
		vm.Flush()
		require.Greater(t, nativeEntries(profiler), entered)
		gotLen, gotCounts := heapOf(vm)
		require.Equal(t, wantLen, gotLen)
		require.Equal(t, wantCounts, gotCounts)
	})
	t.Run("serves ARRAY_NEW_DEFAULT from the tcache and leaves threaded's heap", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		const n = 2000
		prog := chains(n, 0, 1, 1)

		threaded := interp.MustNew(prog, interp.WithThreshold(-1))
		defer threaded.Close()
		require.NoError(t, threaded.Run(context.Background()))
		want, err := threaded.Pop()
		require.NoError(t, err)
		wantLen, wantCounts := heapOf(threaded)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		warm(t, vm, profiler)

		vm.Flush()
		before, _ := profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "bridge"})
		entered := nativeEntries(profiler)
		require.NoError(t, vm.Run(context.Background()))
		vm.Flush()
		after, _ := profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "bridge"})

		got, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, want, got)
		require.Greater(t, nativeEntries(profiler), entered)
		require.Less(t, after-before, float64(n)/32) // almost every allocation stays native
		gotLen, gotCounts := heapOf(vm)
		require.Equal(t, wantLen, gotLen)
		require.Equal(t, wantCounts, gotCounts)
	})

	t.Run("refills ARRAY_NEW_DEFAULT when the requested length changes mid-loop", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		prog := chains(2000, 1000, 1, 3)

		threaded := interp.MustNew(prog, interp.WithThreshold(-1))
		defer threaded.Close()
		require.NoError(t, threaded.Run(context.Background()))
		got, err := threaded.Pop()
		require.NoError(t, err)
		want := types.I32(3)
		require.Equal(t, want, got)
		wantLive := liveOf(threaded)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		warm(t, vm, profiler)

		vm.Flush()
		before, _ := profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "bridge"})
		entered := nativeEntries(profiler)
		require.NoError(t, vm.Run(context.Background()))
		vm.Flush()
		after, _ := profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "bridge"})

		got, err = vm.Pop()
		require.NoError(t, err)
		require.Equal(t, want, got)
		require.Greater(t, nativeEntries(profiler), entered)
		require.Less(t, after-before, float64(64))
		// Bins of other lengths may leave free slots below a live one, so the heap
		// can be longer than threaded's; what it holds live is the same.
		require.Equal(t, wantLive, liveOf(vm))
	})

	t.Run("serves ARRAY_NEW_DEFAULT of lengths cycling through the size classes natively", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		const n = 2000
		array := types.NewArrayType(types.TypeAny())
		b := instr.NewBuilder()
		loop, done := b.Label(), b.Label()
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, n).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 5).Emit(instr.I32_REM_S).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD)
		b.Emit(instr.ARRAY_NEW_DEFAULT, 0).Emit(instr.DROP)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 0)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.TypeI32()), program.WithTypes(array))

		threaded := interp.MustNew(prog, interp.WithThreshold(-1))
		defer threaded.Close()
		require.NoError(t, threaded.Run(context.Background()))
		want, err := threaded.Pop()
		require.NoError(t, err)
		wantLive := liveOf(threaded)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		warm(t, vm, profiler)

		vm.Flush()
		before, _ := profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "bridge"})
		entered := nativeEntries(profiler)
		require.NoError(t, vm.Run(context.Background()))
		vm.Flush()
		after, _ := profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "bridge"})

		got, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, want, got)
		require.Greater(t, nativeEntries(profiler), entered)
		require.Less(t, after-before, float64(n)/8) // each length keeps its own bin
		// Bins of other lengths may leave free slots below a live one, so the heap
		// can be longer than threaded's; what it holds live is the same.
		require.Equal(t, wantLive, liveOf(vm))
	})

	t.Run("stops caching ARRAY_NEW_DEFAULT of a type whose length alternates", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		// Lengths alternate between low and low+1, both at or past the last size
		// class, which holds one length.
		for _, low := range []uint64{7, 8} {
			array := types.NewArrayType(types.TypeAny())
			b := instr.NewBuilder()
			loop, done := b.Label(), b.Label()
			b.Bind(loop)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 2000).Emit(instr.I32_GE_S).BrIf(done)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_AND).Emit(instr.I32_CONST, low).Emit(instr.I32_ADD)
			b.Emit(instr.ARRAY_NEW_DEFAULT, 0).Emit(instr.DROP)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
			b.Br(loop)
			b.Bind(done).Emit(instr.LOCAL_GET, 0)
			code, err := b.Assemble()
			require.NoError(t, err)
			prog := program.New(code, program.WithLocals(types.TypeI32()), program.WithTypes(array))

			threaded := interp.MustNew(prog, interp.WithThreshold(-1), interp.WithHeap(64))
			defer threaded.Close()
			require.NoError(t, threaded.Run(context.Background()))
			want, err := threaded.Pop()
			require.NoError(t, err)

			profiler := prof.New()
			vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler), interp.WithHeap(64))
			defer vm.Close()
			// The alternating lengths make every allocation a callout, so the ledger
			// retires the loop's code within the warm-up: it is the window native
			// code ran in.
			warm(t, vm, profiler)
			vm.Flush()
			cycles, _ := profiler.Metric("vm_gc_cycles_total")
			require.Positive(t, nativeEntries(profiler))
			require.Zero(t, cycles)

			require.NoError(t, vm.Run(context.Background()))
			got, err := vm.Pop()
			require.NoError(t, err)
			require.Equal(t, want, got)
			require.Equal(t, liveOf(threaded), liveOf(vm))
		}
	})

	t.Run("reuses the arrays a native entry cached and did not take", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		prog := chains(2000, 0, 1, 1)
		run := func(vm *interp.Interpreter) float64 {
			return testing.AllocsPerRun(20, func() {
				require.NoError(t, vm.Run(context.Background()))
				vm.Reset()
			})
		}

		// Threaded code reuses every array at Reset; what it still allocates is
		// the collector's closure and the free list regrowing, and the race
		// detector adds to both.
		threaded := interp.MustNew(prog, interp.WithThreshold(-1))
		defer threaded.Close()
		run(threaded)
		want := run(threaded)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		warm(t, vm, profiler)
		run(vm)

		vm.Flush()
		entered := nativeEntries(profiler)
		// AllocsPerRun counts every goroutine, so a background compile only
		// adds: the least of three runs is the entry's own cost.
		got := min(run(vm), run(vm), run(vm))
		vm.Flush()
		require.Greater(t, nativeEntries(profiler), entered)
		// Native code and its profiler allocate about 35 more than threaded code
		// does; a cached array rebuilt in Go on every entry adds over 140.
		require.LessOrEqual(t, got, want+96)
	})

	t.Run("builds nothing ahead for a typed array the entry allocates twice", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		b := instr.NewBuilder()
		loop, done, skip := b.Label(), b.Label(), b.Label()
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 4000).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 2).Emit(instr.I32_GE_S).BrIf(skip)
		b.Emit(instr.I32_CONST, 128).Emit(instr.ARRAY_NEW_DEFAULT, 0).Emit(instr.DROP)
		b.Bind(skip).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 0)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.TypeI32()), program.WithTypes(types.NewArrayType(types.TypeI32())))
		run := func(vm *interp.Interpreter) float64 {
			return testing.AllocsPerRun(20, func() {
				require.NoError(t, vm.Run(context.Background()))
				vm.Reset()
			})
		}

		threaded := interp.MustNew(prog, interp.WithThreshold(-1))
		defer threaded.Close()
		run(threaded)
		want := run(threaded)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		warm(t, vm, profiler)
		for range 4 {
			run(vm)
		}

		vm.Flush()
		entered := nativeEntries(profiler)
		got := run(vm)
		vm.Flush()
		require.Greater(t, nativeEntries(profiler), entered)
		// A typed array is never reused, so a batch built ahead and returned
		// unused costs a Go allocation each; the entry learned it needs only the
		// two it served.
		require.LessOrEqual(t, got, want+8)
	})

	t.Run("fills no more than the heap holds before a collection", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		b := instr.NewBuilder()
		loop, done := b.Label(), b.Label()
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 500).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW_DEFAULT, 0).Emit(instr.DROP)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 0)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.TypeI32()), program.WithTypes(types.NewArrayType(types.TypeAny())))

		threadedProfiler := prof.New()
		threaded := interp.MustNew(prog, interp.WithThreshold(-1), interp.WithProfiler(threadedProfiler))
		defer threaded.Close()
		require.NoError(t, threaded.Run(context.Background()))
		threaded.Flush()
		want, _ := threadedProfiler.Metric("vm_gc_cycles_total")

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		warm(t, vm, profiler)
		for range 4 {
			require.NoError(t, vm.Run(context.Background()))
			vm.Reset()
		}

		vm.Flush()
		entered := nativeEntries(profiler)
		before, _ := profiler.Metric("vm_gc_cycles_total")
		const runs = 4
		for range runs {
			require.NoError(t, vm.Run(context.Background()))
			vm.Reset()
		}
		vm.Flush()
		after, _ := profiler.Metric("vm_gc_cycles_total")
		require.Greater(t, nativeEntries(profiler), entered)
		require.LessOrEqual(t, after-before, runs*want)
	})

	t.Run("builds one smallest batch past what the last entry used", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		// The loop allocates as many arrays as global 0 says.
		b := instr.NewBuilder()
		loop, done := b.Label(), b.Label()
		b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.GLOBAL_GET, 0).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW_DEFAULT, 0).Emit(instr.DROP)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithGlobals(types.TypeI32()), program.WithLocals(types.TypeI32()), program.WithTypes(types.NewArrayType(types.TypeI32())))
		const learned, batch = 24, 16
		// allocs counts the Go allocations of an entry that uses what the one
		// before it did and of an entry that uses one more.
		allocs := func(vm *interp.Interpreter) float64 {
			return testing.AllocsPerRun(20, func() {
				for _, n := range []int32{learned, learned + 1} {
					require.NoError(t, vm.SetGlobal(0, types.BoxI32(n)))
					require.NoError(t, vm.Run(context.Background()))
					vm.Reset()
				}
			})
		}

		threaded := interp.MustNew(prog, interp.WithThreshold(-1))
		defer threaded.Close()
		allocs(threaded)
		want := allocs(threaded)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		require.NoError(t, vm.SetGlobal(0, types.BoxI32(learned)))
		warm(t, vm, profiler)

		vm.Flush()
		entered := nativeEntries(profiler)
		got := allocs(vm)
		vm.Flush()
		require.Greater(t, nativeEntries(profiler), entered)
		// An array is a slice and its interface value: two allocations for
		// each one built and returned unused.
		require.LessOrEqual(t, got, want+2*batch+8)
	})

	t.Run("fills a bin with as many arrays as the last entry used", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		prog := chains(128, 0, 1, 1)
		limit := fits(t, prog)

		// At the smallest heap threaded code runs prog in, a fill that builds
		// more than the loop takes reaches the limit and collects once more than
		// threaded code does; doubling from 16 overshoots, a fill of what the
		// last entry used does not.
		threadedProfiler := prof.New()
		threaded := interp.MustNew(prog, interp.WithThreshold(-1), interp.WithProfiler(threadedProfiler), interp.WithHeapLimit(limit))
		defer threaded.Close()
		require.NoError(t, threaded.Run(context.Background()))
		threaded.Flush()
		want, _ := threadedProfiler.Metric("vm_gc_cycles_total")

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler), interp.WithHeapLimit(limit))
		defer vm.Close()
		warm(t, vm, profiler)
		for range 4 {
			require.NoError(t, vm.Run(context.Background()))
			vm.Reset()
		}

		vm.Flush()
		entered := nativeEntries(profiler)
		before, _ := profiler.Metric("vm_gc_cycles_total")
		const runs = 4
		for range runs {
			require.NoError(t, vm.Run(context.Background()))
			vm.Reset()
		}
		vm.Flush()
		after, _ := profiler.Metric("vm_gc_cycles_total")
		require.Greater(t, nativeEntries(profiler), entered)
		require.Equal(t, runs*want, after-before)
	})

	t.Run("runs map operations natively for an i64 key beyond the inline range", func(t *testing.T) {
		testenv.MustHaveJIT(t)

		// Wide keys beside inline ones at both edges of the inline range.
		keys := []uint64{
			1 << 50, -(1 << 50) & (1<<64 - 1), 0x7FFC000000000001, 0xFFFC000000000001,
			1<<48 - 1, -(1 << 48) & (1<<64 - 1), 5, -5 & (1<<64 - 1),
		}
		const absent = 1 << 51
		for _, tt := range []struct {
			name string
			key  types.Type
			cell bool
		}{
			{"i64 map", types.TypeI64(), false},
			{"any map with an i64 operand", types.TypeAny(), false},
			{"any map with an I64 cell operand", types.TypeAny(), true},
		} {
			typ := types.NewMapType(tt.key, types.TypeI32())
			push := func(b *instr.Builder, k uint64) {
				b.Emit(instr.I64_CONST, k)
				if tt.cell {
					b.Emit(instr.LOCAL_SET, 3).Emit(instr.LOCAL_GET, 3)
				}
			}
			prog := mapProgramFrom(typ, func(b *instr.Builder) {
				b.Emit(instr.I32_CONST, 8).Emit(instr.MAP_NEW_DEFAULT, 0).Emit(instr.LOCAL_SET, 0)
				for _, k := range keys {
					b.Emit(instr.LOCAL_GET, 0)
					push(b, k)
					b.Emit(instr.I32_CONST, 7).Emit(instr.MAP_SET)
				}
			}, 3000, nil, []types.Type{types.TypeAny()}, func(b *instr.Builder) {
				skip := b.Label()
				for _, k := range append(keys, absent) {
					b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 0)
					push(b, k)
					b.Emit(instr.MAP_GET).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
					b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 0)
					push(b, k)
					b.Emit(instr.MAP_LOOKUP).Emit(instr.I32_ADD).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
					b.Emit(instr.LOCAL_GET, 0)
					push(b, k)
					b.Emit(instr.LOCAL_GET, 1).Emit(instr.MAP_SET)
					b.Emit(instr.LOCAL_GET, 0)
					push(b, absent+1)
					b.Emit(instr.MAP_DELETE)
				}
				b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 100).Emit(instr.I32_NE).BrIf(skip)
				for _, k := range keys {
					b.Emit(instr.LOCAL_GET, 0)
					push(b, k)
					b.Emit(instr.MAP_DELETE)
					b.Emit(instr.LOCAL_GET, 0)
					push(b, k)
					b.Emit(instr.I32_CONST, 9).Emit(instr.MAP_SET)
				}
				b.Bind(skip)
			})
			exits := compareNative(t, prog)
			require.LessOrEqual(t, exits["bridge"], float64(2*len(keys)+1), "%s: only inserts bridge", tt.name)
			require.Zero(t, exits["deopt"], tt.name)
		}
	})

	t.Run("grows a map past the load factor mid-loop through the interpreter and keeps running natively", func(t *testing.T) {
		testenv.MustHaveJIT(t)

		typ := types.NewMapType(types.TypeI32(), types.TypeI32())
		prog := mapProgram(typ, 0, 600, nil, nil, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 7).Emit(instr.I32_MUL).Emit(instr.LOCAL_GET, 1).Emit(instr.MAP_SET)
			b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 7).Emit(instr.I32_MUL).Emit(instr.MAP_GET).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
		})
		compareNative(t, prog)

		// The first run that enters native code may enter after the map stopped
		// growing, so the bridges are counted over runs that start native.
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		var bridges float64
		var err error
		poll(t, func() bool {
			before, entries := exitsOf(profiler)["bridge"], nativeEntries(profiler)
			_, err = cycle(vm)
			bridges = exitsOf(profiler)["bridge"] - before
			return err != nil || entries > 0 && bridges > 0
		})
		require.NoError(t, err)
		require.Less(t, bridges, float64(20), "only the inserts that rehash leave native code")
	})

	t.Run("falls back at error.get and matches threaded", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		requireFallsBack(t, nil, nil, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 7).Emit(instr.ERROR_NEW).Emit(instr.ERROR_GET).Emit(instr.REF_CAST, 0)
		})
	})

	t.Run("falls back at an array read of no declared type and matches threaded", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		requireFallsBack(t, []types.Value{types.NewArray(nil, fallbackArray, 1)}, nil, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET)
		})
	})

	t.Run("falls back at a struct read of no declared type and matches threaded", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		requireFallsBack(t, []types.Value{types.NewStruct(nil, fallbackStruct, types.BoxI32(3))}, nil, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 0).Emit(instr.STRUCT_GET).Emit(instr.REF_CAST, 0)
		})
	})

	t.Run("falls back at a map read of no declared type and matches threaded", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		requireFallsBack(t, []types.Value{types.NewMap(nil, fallbackMap, 0)}, nil, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 3).Emit(instr.MAP_GET).Emit(instr.REF_CAST, 0)
		})
	})

	t.Run("falls back at an array of a count unknown until run time and matches threaded", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		requireFallsBack(t, nil, nil, func(b *instr.Builder) {
			b.Emit(instr.I32_CONST, 7).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 7).Emit(instr.I32_SUB).Emit(instr.ARRAY_NEW, 1).Emit(instr.I32_CONST, 0).Emit(instr.ARRAY_GET)
		})
	})

	t.Run("falls back at a closure of no known function and matches threaded", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		requireFallsBack(t, []types.Value{types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Emit(instr.I32_CONST, 5).Emit(instr.RETURN).MustBuild()}, nil, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.CLOSURE_NEW).Emit(instr.DROP).Emit(instr.I32_CONST, 9)
		})
	})

	t.Run("falls back at a select of operands of two kinds and matches threaded", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		requireFallsBack(t, nil, nil, func(b *instr.Builder) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I64_CONST, 5).Emit(instr.LOCAL_GET, 0).Emit(instr.SELECT).Emit(instr.REF_CAST, 0)
		})
	})

}

func TestWithQueue(t *testing.T) {
	t.Run("compiles with a queue of 0 before the program goes on", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		prog := fibCallsProgram(4)
		var entries []float64
		for range 2 {
			profiler := prof.New()
			vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithQueue(0), interp.WithProfiler(profiler))

			require.NoError(t, vm.Run(context.Background()))
			got, err := vm.Pop()
			require.NoError(t, err)
			vm.Flush()
			require.NoError(t, vm.Close())

			require.Equal(t, types.I32(4*610), got)
			require.Positive(t, nativeEntries(profiler))
			entries = append(entries, nativeEntries(profiler))
		}
		require.Equal(t, entries[0], entries[1])
	})

	t.Run("enters a loop it compiled with a queue of 0 at the same visit", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		// Too few iterations for the site's next look at the cache.
		prog := iterativeFibProgram(t, 8)
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithQueue(0), interp.WithProfiler(profiler))
		defer vm.Close()

		require.NoError(t, vm.Run(context.Background()))
		got, err := vm.Pop()
		require.NoError(t, err)
		vm.Flush()

		require.Equal(t, runProgram(t, prog), got)
		require.Positive(t, nativeEntries(profiler))
	})

	t.Run("shares one publication between the members of a pool", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		profiler := prof.New()
		pool, err := interp.NewPool(fibCallsProgram(4), 2, interp.WithThreshold(1), interp.WithQueue(0), interp.WithProfiler(profiler))
		require.NoError(t, err)
		defer pool.Close()
		var members []*interp.Interpreter
		var published float64
		for range 2 {
			vm, err := pool.Get(context.Background())
			require.NoError(t, err)
			members = append(members, vm)

			require.NoError(t, vm.Run(context.Background()))
			got, err := vm.Pop()
			require.NoError(t, err)
			vm.Flush()

			require.Equal(t, types.I32(4*610), got)
			if published == 0 {
				published = compiles(profiler)
			}
		}
		require.Positive(t, published)
		require.Equal(t, published, compiles(profiler))
		for _, vm := range members {
			pool.Put(vm)
		}
	})
}

func TestMustNew(t *testing.T) {
	t.Run("builds a verified program", func(t *testing.T) {
		i := interp.MustNew(program.New([]instr.Instruction{instr.MustNew(instr.NOP)}))
		defer i.Close()
		require.NotNil(t, i)
	})

	t.Run("panics on a malformed program", func(t *testing.T) {
		require.Panics(t, func() {
			interp.MustNew(program.New([]instr.Instruction{instr.MustNew(instr.I32_ADD)}))
		})
	})
}

func TestNew(t *testing.T) {
	t.Run("rejects a program with unresolved imports", func(t *testing.T) {
		prog := program.New(nil, program.WithConstants(&types.Function{Typ: &types.FunctionType{}}))
		prog.Imports = []program.Symbol{{Name: "task.spawn", Space: instr.SpaceConst, Index: 0}}
		i, err := interp.New(prog)
		require.ErrorIs(t, err, program.ErrUnresolved)
		require.Nil(t, i)
	})

	t.Run("reports constants past the heap limit", func(t *testing.T) {
		pb := program.NewBuilder()
		pb.Const(types.String("constant"))
		i, err := interp.New(pb.MustBuild(), interp.WithHeapLimit(1))
		require.ErrorIs(t, err, interp.ErrHeapExhausted)
		require.Nil(t, i)
	})

	t.Run("rejects a container constant holding a reference", func(t *testing.T) {
		other := interp.MustNew(program.New(nil))
		defer other.Close()
		mapType := types.NewMapType(types.TypeString(), types.TypeI32())
		foreign := types.NewMap(other.Heap(), mapType, 0)
		key := other.Heap().Add(types.String("k"))
		foreign.Store(types.BoxRef(key), types.BoxI32(1))
		structType := types.NewStructType(types.NewStructField(types.TypeAny()))
		array := types.NewArray(nil, types.NewArrayType(types.TypeAny()), 0)
		array.Append(types.BoxRef(3))

		t.Run("map", func(t *testing.T) {
			// A rejection must leave the source heap as it found it, so the
			// same constant is refused every time without releasing its key.
			for range 3 {
				i, err := interp.New(program.New(nil, program.WithConstants(foreign)))
				require.ErrorIs(t, err, program.ErrConstantRef)
				require.Nil(t, i)
				require.Equal(t, 1, other.Heap().Count(key))
			}
		})
		for name, constant := range map[string]types.Value{
			"array":         array,
			"struct":        types.NewStruct(nil, structType, types.BoxRef(3)),
			"bound to heap": types.NewArray(other.Heap(), types.NewArrayType(types.TypeAny()), 2),
		} {
			t.Run(name, func(t *testing.T) {
				i, err := interp.New(program.New(nil, program.WithConstants(constant)))
				require.ErrorIs(t, err, program.ErrConstantRef)
				require.Nil(t, i)
			})
		}
	})

	t.Run("loads a container constant of nulls", func(t *testing.T) {
		array := types.NewArray(nil, types.NewArrayType(types.TypeAny()), 2)
		i, err := interp.New(program.New(nil, program.WithConstants(array)))
		require.NoError(t, err)
		require.NoError(t, i.Close())
	})

	t.Run("runs a program", func(t *testing.T) {
		i := interp.MustNew(program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 5)}))
		defer i.Close()

		require.NoError(t, i.Run(context.Background()))
		v, err := i.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(5), v)
	})

	t.Run("loads a cyclic constant literal", func(t *testing.T) {
		// Loading shares one copy per object, so a literal holding itself keeps the cycle.
		lit := &types.ArrayLiteral{Typ: types.NewArrayType(types.TypeAny())}
		lit.Elems = []types.Value{lit}
		i := interp.MustNew(program.New(nil, program.WithConstants(lit)))
		defer i.Close()

		c, err := i.Const(0)
		require.NoError(t, err)
		require.NotNil(t, c)
	})

	t.Run("interns duplicate string constants", func(t *testing.T) {
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.STRING_EQ),
		}, program.WithConstants(types.String("same"), types.String("same")))
		i := interp.MustNew(prog)
		defer i.Close()

		c0, err := i.Const(0)
		require.NoError(t, err)
		c1, err := i.Const(1)
		require.NoError(t, err)
		require.Equal(t, types.KindRef, c0.Kind())
		require.Equal(t, types.KindRef, c1.Kind())
		require.Equal(t, c0.Ref(), c1.Ref())
		require.NoError(t, i.Run(context.Background()))
		got, err := i.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I1(true), got)
	})

	t.Run("rejects a malformed program", func(t *testing.T) {
		i, err := interp.New(program.New([]instr.Instruction{instr.MustNew(instr.I32_ADD)}))
		require.Nil(t, i)
		var ve *program.VerifyError
		require.ErrorAs(t, err, &ve)
		require.ErrorIs(t, err, program.ErrStackUnderflow)
	})

	t.Run("rejects a nil program", func(t *testing.T) {
		i, err := interp.New(nil)
		require.Nil(t, i)
		require.ErrorIs(t, err, program.ErrNil)
	})

	t.Run("ignores later mutation of the program code", func(t *testing.T) {
		prog := program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 5)})
		i := interp.MustNew(prog)
		defer i.Close()
		clear(prog.Code)

		require.NoError(t, i.Run(context.Background()))
		v, err := i.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(5), v)
	})

	t.Run("ignores later mutation of a function constant", func(t *testing.T) {
		fn := &types.Function{
			Typ:  &types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			Code: instr.Marshal([]instr.Instruction{instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN)}),
		}
		prog := program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(fn))
		i := interp.MustNew(prog)
		defer i.Close()
		clear(fn.Code)

		require.NoError(t, i.Run(context.Background()))
		v, err := i.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(7), v)
	})
}

func TestInterpreter_Run(t *testing.T) {
	scalars := []types.Type{types.TypeI1(), types.TypeI8(), types.TypeI32(), types.TypeI64(), types.TypeF32(), types.TypeF64()}
	rec := types.NewStructType(types.NewStructField(types.TypeI32()))
	arr := types.NewArrayType(types.TypeI32())
	sub := types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeI32()))
	all := append(slices.Clone(scalars), rec, arr, types.TypeAny(), sub)
	names := []string{"i1", "i8", "i32", "i64", "f32", "f64", "struct", "array", "any"}
	// constants are the string loads read and the i1 the inline i1 load reads:
	// no opcode pushes an i1 itself.
	constants := []types.Value{types.String("x"), types.I1(true)}
	loads := []struct {
		name string
		load func(b *instr.Builder)
	}{
		{"inline i1", func(b *instr.Builder) { b.Emit(instr.CONST_GET, 1) }},
		{"inline i32", func(b *instr.Builder) { b.Emit(instr.I32_CONST, 7) }},
		{"inline i64", func(b *instr.Builder) { b.Emit(instr.I64_CONST, 9) }},
		{"wide i64", func(b *instr.Builder) { b.Emit(instr.I64_CONST, 1<<60|5) }},
		{"inline f32", func(b *instr.Builder) { b.Emit(instr.F32_CONST, uint64(math.Float32bits(1.5))) }},
		{"inline f64", func(b *instr.Builder) { b.Emit(instr.F64_CONST, math.Float64bits(2.5)) }},
		{"negative NaN", func(b *instr.Builder) { b.Emit(instr.F64_CONST, 0xFFF8000000000001) }},
		{"string", func(b *instr.Builder) { b.Emit(instr.CONST_GET, 0) }},
		{"null", func(b *instr.Builder) { b.Emit(instr.REF_NULL) }},
		{"struct", func(b *instr.Builder) { b.Emit(instr.STRUCT_NEW_DEFAULT, 6) }},
		{"struct extending the target", func(b *instr.Builder) { b.Emit(instr.STRUCT_NEW_DEFAULT, 9) }},
		{"array", func(b *instr.Builder) { b.Emit(instr.I32_CONST, 2).Emit(instr.ARRAY_NEW_DEFAULT, 7) }},
	}
	// exec executes prog under opts and returns its value and heap ref counts.
	exec := func(t *testing.T, opts []interp.Option, code func(b *instr.Builder)) (types.Value, []int) {
		b := instr.NewBuilder()
		code(b)
		insts, err := b.Assemble()
		require.NoError(t, err)
		vm := interp.MustNew(program.New(insts,
			program.WithLocals(types.TypeI32(), types.TypeI32()),
			program.WithConstants(constants...),
			program.WithTypes(all...)), opts...)
		defer vm.Close()
		require.NoError(t, vm.Run(context.Background()))
		got, err := vm.Pop()
		require.NoError(t, err)
		_, counts := heapOf(vm)
		return got, counts
	}
	// run executes prog threaded.
	run := func(t *testing.T, code func(b *instr.Builder)) (types.Value, []int) {
		return exec(t, []interp.Option{interp.WithThreshold(-1)}, code)
	}

	t.Run("ref.test and ref.cast across a br_if", func(t *testing.T) {
		// A cast fused across its branch edge runs as exact execution does: the
		// operand keeps its count on the edge without the cast, and leaves the
		// edge with it unboxed as ref.cast does.
		shapes := []struct {
			name  string
			build func(b *instr.Builder, k int)
		}{
			{"miss branch", func(b *instr.Builder, k int) {
				miss, join := b.Label(), b.Label()
				b.Emit(instr.DUP).Emit(instr.REF_TEST, uint64(k)).Emit(instr.I32_EQZ).BrIf(miss)
				b.Emit(instr.REF_CAST, uint64(k))
				fold(b, k, 0)
				b.Br(join)
				b.Bind(miss).Emit(instr.DROP).Emit(instr.I32_CONST, 99).Bind(join)
			}},
			{"hit branch", func(b *instr.Builder, k int) {
				hit, join := b.Label(), b.Label()
				b.Emit(instr.DUP).Emit(instr.REF_TEST, uint64(k)).BrIf(hit)
				b.Emit(instr.DROP).Emit(instr.I32_CONST, 99).Br(join)
				b.Bind(hit).Emit(instr.REF_CAST, uint64(k))
				fold(b, k, 0)
				b.Bind(join)
			}},
		}
		for _, shape := range shapes {
			for _, v := range loads {
				for k, name := range names {
					t.Run("fused "+shape.name+" matches exact execution for "+v.name+" as "+name, func(t *testing.T) {
						build := func(b *instr.Builder) {
							v.load(b)
							shape.build(b, k)
						}
						want, wantCounts := exec(t, []interp.Option{interp.WithTick(1)}, build)
						got, gotCounts := run(t, build)
						requireEqualValue(t, want, got)
						require.Equal(t, wantCounts, gotCounts)
					})
				}
			}
		}

		// The test is the cast rule: it is true exactly when the cast would not trap.
		for _, v := range loads {
			for k, name := range names {
				t.Run("ref.test of "+v.name+" as "+name+" is true exactly when ref.cast succeeds", func(t *testing.T) {
					cast := func(opts ...interp.Option) error {
						b := instr.NewBuilder()
						v.load(b)
						b.Emit(instr.REF_CAST, uint64(k))
						insts, err := b.Assemble()
						require.NoError(t, err)
						vm := interp.MustNew(program.New(insts, program.WithConstants(constants...), program.WithTypes(all...)), opts...)
						defer vm.Close()
						return vm.Run(context.Background())
					}
					want := types.I1(cast(interp.WithTick(1)) == nil)
					for _, opts := range [][]interp.Option{{interp.WithTick(1)}, {interp.WithThreshold(-1)}} {
						got, _ := exec(t, opts, func(b *instr.Builder) {
							v.load(b)
							b.Emit(instr.REF_TEST, uint64(k))
						})
						require.Equal(t, want, got)
					}
				})
			}
		}

		// The cast rule's two widenings over an exact type test, as plain facts.
		for _, tt := range []struct {
			name string
			load func(b *instr.Builder)
			typ  int
			want bool
		}{
			{"a struct that extends the type", func(b *instr.Builder) { b.Emit(instr.STRUCT_NEW_DEFAULT, 9) }, 6, true},
			{"a struct to a type that extends it", func(b *instr.Builder) { b.Emit(instr.STRUCT_NEW_DEFAULT, 6) }, 9, false},
			{"null to any", func(b *instr.Builder) { b.Emit(instr.REF_NULL) }, 8, true},
			{"an i32 to any", func(b *instr.Builder) { b.Emit(instr.I32_CONST, 7) }, 8, true},
			{"a struct to any", func(b *instr.Builder) { b.Emit(instr.STRUCT_NEW_DEFAULT, 6) }, 8, true},
			{"an i32 to i64", func(b *instr.Builder) { b.Emit(instr.I32_CONST, 7) }, 3, false},
		} {
			t.Run("ref.test of "+tt.name, func(t *testing.T) {
				for _, opts := range [][]interp.Option{{interp.WithTick(1)}, {interp.WithThreshold(-1)}} {
					got, _ := exec(t, opts, func(b *instr.Builder) {
						tt.load(b)
						b.Emit(instr.REF_TEST, uint64(tt.typ))
					})
					require.Equal(t, types.I1(tt.want), got)
				}
			})
		}

		// A run of casts is one dispatch each: hooks fire per tick, so the fused
		// run reaches far fewer than the exact run's five or six per cast.
		for _, tt := range []struct {
			name string
			cast func(b *instr.Builder)
		}{
			{"miss branch", func(b *instr.Builder) {
				miss, next := b.Label(), b.Label()
				b.Emit(instr.DUP).Emit(instr.REF_TEST, 6).Emit(instr.I32_EQZ).BrIf(miss)
				b.Emit(instr.REF_CAST, 6).Br(next)
				b.Bind(miss).Emit(instr.UNREACHABLE).Bind(next)
			}},
			{"hit branch", func(b *instr.Builder) {
				hit := b.Label()
				b.Emit(instr.DUP).Emit(instr.REF_TEST, 6).BrIf(hit)
				b.Emit(instr.UNREACHABLE).Bind(hit).Emit(instr.REF_CAST, 6)
			}},
		} {
			t.Run("fused "+tt.name+" runs in one dispatch", func(t *testing.T) {
				const n = 40
				dispatches := func(tick int) int {
					b := instr.NewBuilder()
					b.Emit(instr.STRUCT_NEW_DEFAULT, 6)
					for range n {
						tt.cast(b)
					}
					insts, err := b.Assemble()
					require.NoError(t, err)
					calls := 0
					vm := interp.MustNew(program.New(insts, program.WithTypes(all...)),
						interp.WithThreshold(-1), interp.WithTick(tick), interp.WithHook(func(*interp.Interpreter) error { calls++; return nil }))
					defer vm.Close()
					require.NoError(t, vm.Run(context.Background()))
					return calls * tick
				}
				require.Less(t, dispatches(2), dispatches(1)-2*n)
			})
		}

		t.Run("fused hit branch loops over a back edge to termination", func(t *testing.T) {
			const n = 200000
			got, _ := run(t, func(b *instr.Builder) {
				start, head, done := b.Label(), b.Label(), b.Label()
				b.Emit(instr.I64_CONST, 0).Br(start)
				b.Bind(head).Emit(instr.REF_CAST, 3)
				b.Bind(start)
				b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
				b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, n).Emit(instr.I32_GE_S).BrIf(done)
				b.Emit(instr.DUP).Emit(instr.REF_TEST, 3).BrIf(head)
				b.Bind(done).Emit(instr.DROP).Emit(instr.LOCAL_GET, 1)
			})
			requireEqualValue(t, types.I32(n), got)
		})

		// A pattern that does not match runs unfused and agrees with exact
		// execution, in value and in trap.
		for _, tt := range []struct {
			name  string
			load  func(b *instr.Builder)
			build func(b *instr.Builder)
		}{
			{"cast of another type", func(b *instr.Builder) { b.Emit(instr.STRUCT_NEW_DEFAULT, 6) }, func(b *instr.Builder) {
				hit, join := b.Label(), b.Label()
				b.Emit(instr.DUP).Emit(instr.REF_TEST, 6).BrIf(hit)
				b.Emit(instr.DROP).Emit(instr.I32_CONST, 99).Br(join)
				b.Bind(hit).Emit(instr.REF_CAST, 7).Emit(instr.DROP).Emit(instr.I32_CONST, 1).Bind(join)
			}},
			{"cast of another type, missing", func(b *instr.Builder) { b.Emit(instr.REF_NULL) }, func(b *instr.Builder) {
				hit, join := b.Label(), b.Label()
				b.Emit(instr.DUP).Emit(instr.REF_TEST, 6).BrIf(hit)
				b.Emit(instr.DROP).Emit(instr.I32_CONST, 99).Br(join)
				b.Bind(hit).Emit(instr.REF_CAST, 7).Emit(instr.DROP).Emit(instr.I32_CONST, 1).Bind(join)
			}},
			{"target that is not a cast", func(b *instr.Builder) { b.Emit(instr.STRUCT_NEW_DEFAULT, 6) }, func(b *instr.Builder) {
				hit, join := b.Label(), b.Label()
				b.Emit(instr.DUP).Emit(instr.REF_TEST, 6).BrIf(hit)
				b.Emit(instr.DROP).Emit(instr.I32_CONST, 99).Br(join)
				b.Bind(hit).Emit(instr.DROP).Emit(instr.I32_CONST, 5).Bind(join)
			}},
			{"target at the next instruction", func(b *instr.Builder) { b.Emit(instr.STRUCT_NEW_DEFAULT, 6) }, func(b *instr.Builder) {
				next := b.Label()
				b.Emit(instr.DUP).Emit(instr.REF_TEST, 6).BrIf(next)
				b.Bind(next).Emit(instr.REF_CAST, 6).Emit(instr.DROP).Emit(instr.I32_CONST, 5)
			}},
			{"target at the next instruction, missing", func(b *instr.Builder) { b.Emit(instr.REF_NULL) }, func(b *instr.Builder) {
				next := b.Label()
				b.Emit(instr.DUP).Emit(instr.REF_TEST, 6).BrIf(next)
				b.Bind(next).Emit(instr.REF_CAST, 6).Emit(instr.DROP).Emit(instr.I32_CONST, 5)
			}},
		} {
			t.Run("fused "+tt.name+" matches exact execution", func(t *testing.T) {
				outcome := func(opts ...interp.Option) (string, []int) {
					b := instr.NewBuilder()
					tt.load(b)
					tt.build(b)
					insts, err := b.Assemble()
					require.NoError(t, err)
					vm := interp.MustNew(program.New(insts, program.WithTypes(all...)), opts...)
					defer vm.Close()
					if err := vm.Run(context.Background()); err != nil {
						return err.Error(), nil
					}
					got, err := vm.Pop()
					require.NoError(t, err)
					_, counts := heapOf(vm)
					return fmt.Sprint(got), counts
				}
				want, wantCounts := outcome(interp.WithTick(1))
				got, gotCounts := outcome(interp.WithThreshold(-1))
				require.Equal(t, want, got)
				require.Equal(t, wantCounts, gotCounts)
			})
		}

		// The back edge spends heat: when a dormant JIT's heat runs out the frame
		// parks at the loop header, the cast, and the JIT wakes and tries to compile.
		// A run's entry spends a fraction of the heat, so the loop outlasts the rest.
		t.Run("fused hit branch back edge spends heat and parks at its target", func(t *testing.T) {
			testenv.MustHaveJIT(t)
			const n = 1 << 23
			b := instr.NewBuilder()
			start, head, done := b.Label(), b.Label(), b.Label()
			b.Emit(instr.LOCAL_GET, 0).Br(start)
			b.Bind(head).Emit(instr.REF_CAST, 2)
			b.Bind(start)
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, n).Emit(instr.I32_GE_S).BrIf(done)
			b.Emit(instr.DUP).Emit(instr.REF_TEST, 2).BrIf(head)
			b.Bind(done).Emit(instr.DROP).Emit(instr.LOCAL_GET, 1)
			insts, err := b.Assemble()
			require.NoError(t, err)
			prog := program.New(insts, program.WithLocals(types.TypeAny(), types.TypeI32()), program.WithTypes(all...))

			profiler := prof.New()
			vm := interp.MustNew(prog, interp.WithProfiler(profiler))
			defer vm.Close()
			// The first iteration takes a reference: a host i32 cell in local 0.
			addr, err := vm.Alloc(types.I32(7))
			require.NoError(t, err)
			require.NoError(t, vm.SetLocal(0, types.BoxRef(addr)))
			require.NoError(t, vm.Run(context.Background()))
			vm.Flush()
			require.Positive(t, nativeEntries(profiler))
			got, err := vm.Pop()
			require.NoError(t, err)
			require.Equal(t, types.I32(n), got)
		})
	})

	t.Run("binds a constant container to its heap", func(t *testing.T) {
		arr, rec := types.NewArrayType(types.TypeAny()), types.NewStructType(types.NewStructField(types.TypeAny()))
		tests := []struct {
			name     string
			constant types.Value
			build    func(b *instr.Builder)
		}{
			{name: "array", constant: newArray(nil, arr, types.BoxedNull), build: func(b *instr.Builder) {
				b.Emit(instr.CONST_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.CONST_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_FILL)
			}},
			{name: "struct", constant: types.NewStruct(nil, rec, types.BoxedNull), build: func(b *instr.Builder) {
				b.Emit(instr.CONST_GET, 0).Emit(instr.DUP).Emit(instr.I32_CONST, 0).Emit(instr.CONST_GET, 1).Emit(instr.STRUCT_SET)
				b.Emit(instr.I32_CONST, 0).Emit(instr.REF_NULL).Emit(instr.STRUCT_SET)
			}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				b := instr.NewBuilder()
				tt.build(b)
				code, err := b.Assemble()
				require.NoError(t, err)
				vm := interp.MustNew(program.New(code, program.WithConstants(tt.constant, types.String("s")), program.WithTypes(arr, rec)),
					interp.WithThreshold(-1))
				defer vm.Close()

				require.NoError(t, vm.Run(context.Background()))
			})
		}
	})

	t.Run("slices a host array without leaking its elements", func(t *testing.T) {
		code, err := instr.NewBuilder().Emit(instr.GLOBAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_SLICE).Emit(instr.DROP).Assemble()
		require.NoError(t, err)
		vm := interp.MustNew(program.New(code, program.WithGlobals(types.TypeAny())), interp.WithThreshold(-1))
		defer vm.Close()
		names := []string{"a", "b"}
		view, err := interp.NewRegistry().Marshal(vm, &names)
		require.NoError(t, err)
		require.IsType(t, &interp.HostArray{}, view)
		addr, err := vm.Alloc(view)
		require.NoError(t, err)
		require.NoError(t, vm.SetGlobal(0, types.BoxRef(addr)))

		require.NoError(t, vm.Run(context.Background()))
		for slot := 1; slot < vm.HeapLen(); slot++ {
			if slot == addr {
				continue
			}
			if count, err := vm.RefCount(slot); err == nil {
				require.Zero(t, count, "slot %d leaks", slot)
			}
		}
	})

	t.Run("finishes a container store before a replaced closer runs", func(t *testing.T) {
		arr, rec := types.NewArrayType(types.TypeAny()), types.NewStructType(types.NewStructField(types.TypeAny()))
		tests := []struct {
			name  string
			code  func(b *instr.Builder)
			build func(vm *interp.Interpreter, closer types.Boxed) types.Value
		}{
			{
				name: "struct.set",
				code: func(b *instr.Builder) {
					b.Emit(instr.GLOBAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.REF_NULL).Emit(instr.STRUCT_SET)
				},
				build: func(vm *interp.Interpreter, closer types.Boxed) types.Value {
					return types.NewStruct(vm.Heap(), rec, closer)
				},
			},
			{
				name: "array.copy",
				code: func(b *instr.Builder) {
					b.Emit(instr.GLOBAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.GLOBAL_GET, 1).Emit(instr.I32_CONST, 0).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_COPY)
				},
				build: func(vm *interp.Interpreter, closer types.Boxed) types.Value {
					return newArray(vm.Heap(), arr, closer)
				},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				b := instr.NewBuilder()
				tt.code(b)
				code, err := b.Assemble()
				require.NoError(t, err)
				vm := interp.MustNew(program.New(code, program.WithGlobals(types.TypeAny(), types.TypeAny()), program.WithTypes(arr, rec)), interp.WithThreshold(-1))
				defer vm.Close()

				var holder int
				var seen types.Boxed
				closer := &observerCloser{observe: func() {
					value, err := vm.Load(holder)
					require.NoError(t, err)
					switch value := value.(type) {
					case *types.Struct:
						seen = value.Field(0)
					case *types.Array:
						seen = value.Index(0)
					}
				}}
				closerAddr, err := vm.Alloc(closer)
				require.NoError(t, err)
				holder, err = vm.Alloc(tt.build(vm, types.BoxRef(closerAddr)))
				require.NoError(t, err)
				require.NoError(t, vm.SetGlobal(0, types.BoxRef(holder)))
				source, err := vm.Alloc(newArray(vm.Heap(), arr, types.BoxedNull))
				require.NoError(t, err)
				require.NoError(t, vm.SetGlobal(1, types.BoxRef(source)))

				require.NoError(t, vm.Run(context.Background()))
				require.Equal(t, 1, closer.closed)
				require.Equal(t, types.BoxedNull, seen)
			})
		}
	})

	t.Run("records the frames of its first raise on a caught Error", func(t *testing.T) {
		throws := func(t *testing.T) *types.Function {
			b := instr.NewBuilder()
			b.Emit(instr.I32_CONST, 5).Emit(instr.LOCAL_GET, 0).Emit(instr.ERROR_NEW).Emit(instr.THROW)
			code, err := b.Assemble()
			require.NoError(t, err)
			return &types.Function{
				Typ:  &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
				Code: instr.Marshal(code),
			}
		}
		fails := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
			func(_ *interp.Interpreter, _, _ []types.Boxed) (int, *types.Tag, error) {
				return 0, nil, errors.New("boom")
			})

		callees := map[string]types.Value{"trap": divFunction(), "host error": fails, "throw": throws(t)}
		for name, callee := range callees {
			for _, rethrow := range []bool{false, true} {
				if rethrow {
					name += " rethrown"
				}
				b := instr.NewBuilder()
				outer, inner, innerEnd, innerCatch, outerEnd, outerCatch := b.Label(), b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
				b.Bind(outer).Bind(inner).Emit(instr.I32_CONST, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
				b.Bind(innerEnd)
				if rethrow {
					b.Bind(innerCatch).Emit(instr.THROW)
					b.Try(inner, innerEnd, innerCatch, 1)
				}
				b.Bind(outerEnd)
				b.Bind(outerCatch).Emit(instr.NOP)
				b.Try(outer, outerEnd, outerCatch, 1)
				code, err := b.Assemble()
				require.NoError(t, err, name)

				escaped := runProgramErr(t, program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(callee)), interp.WithThreshold(-1))
				var want *interp.RuntimeError
				require.ErrorAs(t, escaped, &want, name)
				require.NotEmpty(t, want.Frames, name)

				caught, ok := runProgram(t, program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(callee), program.WithHandlers(b.Handlers()...))).(*types.Error)
				require.True(t, ok, name)
				require.Equal(t, want.Frames, caught.Frames(), name)
			}
		}
	})

	t.Run("runs a finalizer as host code that writes no local or global", func(t *testing.T) {
		const n = 200000
		b := instr.NewBuilder()
		loop, done, keep := b.Label(), b.Label(), b.Label()
		b.Emit(instr.I32_CONST, 1).Emit(instr.LOCAL_SET, 1)
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, n).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, n/2).Emit(instr.I32_NE).BrIf(keep)
		b.Emit(instr.REF_NULL).Emit(instr.GLOBAL_SET, 0)
		b.Bind(keep)
		b.Emit(instr.LOCAL_GET, 2).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 2)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code,
			program.WithLocals(types.TypeI32(), types.TypeI32(), types.TypeI32()),
			program.WithGlobals(types.TypeAny(), types.TypeI32()))
		optimized, err := optimize.New(optimize.O3).Optimize(prog)
		require.NoError(t, err)

		// run holds a closer in global 0 that the loop drops at n/2, and
		// returns the sum with the closer.
		run := func(t *testing.T, vm *interp.Interpreter) (types.Value, *writerCloser) {
			t.Helper()
			closer := &writerCloser{vm: vm}
			addr, err := vm.Alloc(closer)
			require.NoError(t, err)
			require.NoError(t, vm.SetGlobal(0, types.BoxRef(addr)))
			require.NoError(t, vm.Run(context.Background()))
			got, err := vm.Pop()
			require.NoError(t, err)
			return got, closer
		}

		for name, prog := range map[string]*program.Program{"threaded": prog, "optimized": optimized} {
			t.Run(name, func(t *testing.T) {
				vm := interp.MustNew(prog, interp.WithThreshold(-1))
				defer vm.Close()
				got, closer := run(t, vm)
				require.Equal(t, types.I32(n), got)
				require.Equal(t, 1, closer.closed)
				require.ErrorIs(t, closer.local, interp.ErrHostCall)
				require.ErrorIs(t, closer.global, interp.ErrHostCall)
			})
		}

		t.Run("native", func(t *testing.T) {
			testenv.MustHaveJIT(t)
			profiler := prof.New()
			vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
			defer vm.Close()
			poll(t, func() bool {
				got, closer := run(t, vm)
				require.Equal(t, types.I32(n), got)
				require.ErrorIs(t, closer.local, interp.ErrHostCall)
				require.ErrorIs(t, closer.global, interp.ErrHostCall)
				vm.Reset()
				vm.Flush()
				return nativeEntries(profiler) > 0
			})
		})

		t.Run("rejects a VM function Close calls", func(t *testing.T) {
			write := types.NewFunctionBuilder(&types.FunctionType{}).Append(
				instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.GLOBAL_SET, 1), instr.MustNew(instr.RETURN)).MustBuild()
			prog := program.New([]instr.Instruction{instr.MustNew(instr.REF_NULL), instr.MustNew(instr.GLOBAL_SET, 0)},
				program.WithGlobals(types.TypeAny(), types.TypeI32()))
			vm := interp.MustNew(prog, interp.WithThreshold(-1))
			defer vm.Close()
			closer := &writerCloser{vm: vm}
			require.NoError(t, interp.NewRegistry().Unmarshal(vm, write, &closer.call))
			addr, err := vm.Alloc(closer)
			require.NoError(t, err)
			require.NoError(t, vm.SetGlobal(0, types.BoxRef(addr)))

			require.NoError(t, vm.Run(context.Background()))
			require.Equal(t, 1, closer.closed)
			require.ErrorIs(t, closer.called, interp.ErrHostCall)
			got, err := vm.Global(1)
			require.NoError(t, err)
			require.Equal(t, types.BoxI32(0), got)
		})

		t.Run("releases the argument a rejected finalizer call encoded", func(t *testing.T) {
			// A string argument reaches the heap, so one the call leaves behind
			// stays live.
			sink := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeString()}}).
				Append(instr.MustNew(instr.RETURN)).MustBuild()
			prog := program.New([]instr.Instruction{instr.MustNew(instr.REF_NULL), instr.MustNew(instr.GLOBAL_SET, 0)},
				program.WithGlobals(types.TypeAny()))
			vm := interp.MustNew(prog, interp.WithThreshold(-1))
			defer vm.Close()
			closer := &sinkCloser{}
			require.NoError(t, interp.NewRegistry().Unmarshal(vm, sink, &closer.sink))
			addr, err := vm.Alloc(closer)
			require.NoError(t, err)
			require.NoError(t, vm.SetGlobal(0, types.BoxRef(addr)))

			live := func() int {
				n := 0
				for addr := 1; addr < vm.HeapLen(); addr++ {
					if count, err := vm.RefCount(addr); err == nil && count > 0 {
						n++
					}
				}
				return n
			}
			before := live()

			// The guard rejects the call before the argument reaches the stack,
			// so the rejected call releases it.
			require.NoError(t, vm.Run(context.Background()))
			require.Equal(t, 1, closer.calls)
			require.ErrorIs(t, closer.err, interp.ErrHostCall)
			require.Equal(t, before-1, live(), "the closer is freed and the argument is not left live")
		})

		t.Run("rejects a VM function a swept finalizer calls before it touches the heap", func(t *testing.T) {
			fn := types.NewFunctionBuilder(&types.FunctionType{}).Append(instr.MustNew(instr.RETURN)).MustBuild()
			vm := interp.MustNew(program.New(nil), interp.WithHeap(2))
			defer vm.Close()
			registry := interp.NewRegistry()
			closers := make([]*writerCloser, 40)
			for idx := range closers {
				closers[idx] = &writerCloser{vm: vm}
				require.NoError(t, registry.Unmarshal(vm, fn, &closers[idx].call))
				addr, err := vm.Alloc(closers[idx])
				require.NoError(t, err)
				closers[idx].refs = []types.Ref{types.Ref(addr)}
				_, err = vm.Retain(addr)
				require.NoError(t, err)
				require.NoError(t, vm.Release(addr))
			}

			// Allocating to the heap's capacity sweeps the cycles.
			for n := 0; closers[len(closers)-1].closed == 0 && n < 64; n++ {
				_, err := vm.Alloc(types.I32(int32(n)))
				require.NoError(t, err)
			}
			for _, closer := range closers {
				require.Equal(t, 1, closer.closed)
				require.ErrorIs(t, closer.called, interp.ErrHostCall)
			}
		})

		t.Run("restores the host count when Close panics", func(t *testing.T) {
			vm := interp.MustNew(program.New(nil, program.WithLocals(types.TypeAny()), program.WithGlobals(types.TypeI32())), interp.WithThreshold(-1))
			defer vm.Close()
			addr, err := vm.Alloc(&panicCloser{})
			require.NoError(t, err)
			require.NoError(t, vm.SetLocal(0, types.BoxRef(addr)))
			require.Panics(t, func() { _ = vm.SetLocal(0, types.BoxI32(0)) })
			require.NoError(t, vm.SetLocal(0, types.BoxI32(1)))
			require.NoError(t, vm.SetGlobal(0, types.BoxI32(1)))
		})
	})

	t.Run("clears the host count when a handler catches a host panic", func(t *testing.T) {
		fired := false
		boom := interp.NewHostFunction(&types.FunctionType{}, func(_ *interp.Interpreter, _, _ []types.Boxed) (int, *types.Tag, error) {
			fired = true
			panic(errors.New("boom"))
		})
		b := instr.NewBuilder()
		start, end, catch, next := b.Label(), b.Label(), b.Label(), b.Label()
		b.Bind(start).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		b.Bind(end).Emit(instr.I32_CONST, 0).Br(next)
		b.Bind(catch).Emit(instr.DROP).Emit(instr.I32_CONST, 0)
		b.Bind(next).Emit(instr.NOP).Emit(instr.NOP)
		b.Try(start, end, catch, 1)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(boom), program.WithHandlers(b.Handlers()...))

		var writes []error
		vm := interp.MustNew(prog, interp.WithThreshold(-1), interp.WithTick(1), interp.WithHook(func(vm *interp.Interpreter) error {
			if fired {
				writes = append(writes, vm.SetLocal(0, types.BoxI32(1)))
			}
			return nil
		}))
		defer vm.Close()
		require.NoError(t, vm.Run(context.Background()))
		require.NotEmpty(t, writes)
		for _, err := range writes {
			require.NoError(t, err)
		}
	})

	t.Run("map.new leaves every count exact when a later allocation traps", func(t *testing.T) {
		mapType := types.NewMapType(types.TypeAny(), types.TypeAny())
		fn := types.NewFunctionBuilder(&types.FunctionType{}).Append(
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.I32_CONST, 1),
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.I32_CONST, 2),
			instr.MustNew(instr.I64_CONST, 1<<50), instr.MustNew(instr.DUP), instr.MustNew(instr.I32_CONST, 3),
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.MAP_NEW, 0), instr.MustNew(instr.DROP),
			instr.MustNew(instr.RETURN),
		).MustBuild()
		for limit := 3; limit <= 14; limit++ {
			t.Run(fmt.Sprintf("heap limit %d", limit), func(t *testing.T) {
				prog := program.New(nil, program.WithConstants(types.String("a")), program.WithTypes(mapType))
				vm, err := interp.New(prog, interp.WithThreshold(-1), interp.WithHeapLimit(limit))
				require.NoError(t, err)
				defer vm.Close()
				var call func() error
				if err := interp.NewRegistry().Unmarshal(vm, fn, &call); err != nil {
					t.Skip("heap too small to bind the call")
				}
				if err := call(); err != nil {
					require.ErrorIs(t, err, interp.ErrHeapExhausted, "limit %d", limit)
				}
				_, counts := heapOf(vm)
				require.Equal(t, 1, counts[0], "the constant a")
				for addr, count := range counts[1:] {
					require.Zero(t, count, "address %d", addr+2)
				}
			})
		}
	})

	t.Run("map.iter leaves every count exact when a later allocation traps", func(t *testing.T) {
		mapType := types.NewMapType(types.TypeAny(), types.TypeI32())
		fn := types.NewFunctionBuilder(&types.FunctionType{}).Append(
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.I32_CONST, 1),
			instr.MustNew(instr.I64_CONST, 1<<50), instr.MustNew(instr.I32_CONST, 2),
			instr.MustNew(instr.I64_CONST, 1<<51), instr.MustNew(instr.I32_CONST, 3),
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.MAP_NEW, 0),
			instr.MustNew(instr.MAP_ITER, 0), instr.MustNew(instr.DROP), instr.MustNew(instr.RETURN),
		).MustBuild()
		for limit := 3; limit <= 14; limit++ {
			t.Run(fmt.Sprintf("heap limit %d", limit), func(t *testing.T) {
				prog := program.New(nil, program.WithConstants(types.String("a")), program.WithTypes(mapType), program.WithTags(keysTag))
				vm, err := interp.New(prog, interp.WithThreshold(-1), interp.WithHeapLimit(limit))
				require.NoError(t, err)
				defer vm.Close()
				var call func() error
				if err := interp.NewRegistry().Unmarshal(vm, fn, &call); err != nil {
					t.Skip("heap too small to bind the call")
				}
				if err := call(); err != nil {
					require.ErrorIs(t, err, interp.ErrHeapExhausted, "limit %d", limit)
				}
				_, counts := heapOf(vm)
				require.Equal(t, 1, counts[0], "the constant a")
				for addr, count := range counts[1:] {
					require.Zero(t, count, "address %d", addr+2)
				}
			})
		}
	})

	t.Run("map.iter over a host map view leaves the view's count when a later allocation traps", func(t *testing.T) {
		typ := types.NewMapType(types.TypeString(), types.TypeString())
		fn := types.NewFunctionBuilder(&types.FunctionType{}).Append(
			instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.MAP_ITER, 0), instr.MustNew(instr.DROP), instr.MustNew(instr.RETURN),
		).MustBuild()
		for limit := 2; limit <= 8; limit++ {
			t.Run(fmt.Sprintf("heap limit %d", limit), func(t *testing.T) {
				vm, err := interp.New(program.New(nil, program.WithGlobals(typ), program.WithTags(keysTag)), interp.WithThreshold(-1), interp.WithHeapLimit(limit))
				require.NoError(t, err)
				defer vm.Close()
				value, err := interp.NewRegistry().Marshal(vm, map[string]string{"a": "x"})
				require.NoError(t, err)
				addr, err := vm.Alloc(value)
				if err != nil {
					t.Skip("heap too small to alloc")
				}
				require.NoError(t, vm.SetGlobal(0, types.BoxRef(addr)))
				var call func() error
				if err := interp.NewRegistry().Unmarshal(vm, fn, &call); err != nil {
					t.Skip("heap too small to bind the call")
				}
				if err := call(); err != nil {
					require.ErrorIs(t, err, interp.ErrHeapExhausted, "limit %d", limit)
				}
				count, err := vm.RefCount(addr)
				require.NoError(t, err)
				require.Equal(t, 1, count)
			})
		}
	})

	t.Run("ignores mutation of the input after New", func(t *testing.T) {
		fnType := &types.FunctionType{Returns: []types.Type{types.TypeI32()}}
		nested := types.NewFunctionBuilder(fnType).
			Append(instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN)).
			MustBuild()
		raw := newArray(nil, types.NewArrayType(types.TypeI32()), types.BoxI32(1))
		lit := &types.ArrayLiteral{Typ: types.NewArrayType(fnType), Elems: []types.Value{nested}}

		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET), instr.MustNew(instr.CALL),
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_GET),
			instr.MustNew(instr.I32_ADD),
		}, program.WithConstants(lit, types.Value(raw)))
		vm := interp.MustNew(prog, interp.WithThreshold(-1))
		defer vm.Close()

		nested.Code[1] = byte(instr.NOP)
		raw.SwapIndex(0, types.BoxI32(100))
		lit.Elems[0] = types.I32(0)

		for range 2 {
			require.NoError(t, vm.Run(context.Background()))
			got, err := vm.PopBoxed()
			require.NoError(t, err)
			require.Equal(t, types.BoxI32(8), got)
			vm.Reset()
		}
	})

	t.Run("rejects an invalid function nested in a constant", func(t *testing.T) {
		bad := types.NewFunction(nil, nil, []instr.Instruction{instr.MustNew(instr.DROP), instr.MustNew(instr.RETURN)})
		prog := program.New([]instr.Instruction{instr.MustNew(instr.NOP)}, program.WithConstants(
			&types.ArrayLiteral{Typ: types.NewArrayType(types.TypeAny()), Elems: []types.Value{bad}}))

		_, err := interp.New(prog)
		var ve *program.VerifyError
		require.ErrorAs(t, err, &ve)
		require.Equal(t, 1, ve.Slot)
	})

	t.Run("covers every runtime opcode", func(t *testing.T) {
		covered := make(map[instr.Opcode]struct{})
		names := make(map[string]int)
		for _, tt := range runTests {
			require.NotEmpty(t, tt.name)
			names[tt.name]++
			codes := [][]byte{tt.program.Code}
			for _, constant := range tt.program.Constants {
				if fn, ok := constant.(*types.Function); ok {
					codes = append(codes, fn.Code)
				}
			}
			for _, code := range codes {
				instr.ForEach(code, func(ip int, inst instr.Instruction) bool {
					covered[inst.Opcode()] = struct{}{}
					width := inst.Width()
					require.Positive(t, width)
					require.LessOrEqual(t, ip+width, len(code))
					return true
				})
			}
		}

		var missing []string
		for code := 0; code < 256; code++ {
			op := instr.Opcode(code)
			if !instr.Valid(op) {
				continue
			}
			if _, ok := covered[op]; !ok {
				missing = append(missing, instr.TypeOf(op).Mnemonic)
			}
		}
		require.Empty(t, missing)

		for name, count := range names {
			require.Equal(t, 1, count, name)
		}
	})

	t.Run("keeps a string constant a map literal also holds as a key after the map deletes it", func(t *testing.T) {
		b := program.NewBuilder()
		b.ConstGet(&types.MapLiteral{
			Typ:    types.NewMapType(types.TypeString(), types.TypeI32()),
			Keys:   []types.Value{types.String("a")},
			Values: []types.Value{types.I32(1)},
		})
		b.ConstGet(types.String("a")).Emit(instr.MAP_DELETE)
		b.ConstGet(types.String("a")).Emit(instr.STRING_LEN)
		prog, err := b.Build()
		require.NoError(t, err)
		require.NoError(t, program.Verify(prog))

		vm := interp.MustNew(prog, interp.WithThreshold(-1))
		defer vm.Close()
		require.NoError(t, vm.Run(context.Background()))
		got, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(1), got)
	})

	t.Run("map walker resumed after clear retains no released key", func(t *testing.T) {
		typ := types.NewMapType(types.TypeAny(), types.TypeI32())
		b := instr.NewBuilder()
		for n := uint64(1); n <= 3; n++ {
			b.Emit(instr.I64_CONST, 1<<60|n).Emit(instr.I32_CONST, n)
		}
		yield, end := b.Label(), b.Label()
		b.Emit(instr.I32_CONST, 3).Emit(instr.MAP_NEW, 0).Emit(instr.LOCAL_SET, 0)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_ITER, 0).Emit(instr.LOCAL_SET, 1)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_CLEAR)
		b.Emit(instr.LOCAL_GET, 1).Resume([]uint64{0}, yield).Emit(instr.I32_CONST, 1).Emit(instr.I32_EQZ).Emit(instr.I32_EQZ).Br(end)
		b.Bind(yield).Emit(instr.UNREACHABLE)
		b.Bind(end)
		code, err := b.Assemble()
		require.NoError(t, err)
		vm := interp.MustNew(program.New(code, program.WithTypes(typ),
			program.WithTags(&types.Tag{Type: &types.FunctionType{Params: []types.Type{types.TypeAny()}}}),
			program.WithLocals(typ, types.NewContinuationType(&types.FunctionType{}))))
		defer vm.Close()
		require.NoError(t, vm.Run(t.Context()))
		done, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I1(true), done)

		live := 0
		for addr := 1; addr < vm.HeapLen(); addr++ {
			if count, err := vm.RefCount(addr); err == nil && count > 0 {
				live++
			}
		}
		require.Equal(t, 2, live, "only the map and its walker stay alive")
	})

	t.Run("map.iter releases the map when the walk finishes", func(t *testing.T) {
		typ := types.NewMapType(types.TypeI32(), types.TypeI32())
		b := instr.NewBuilder()
		loop, yield, done := b.Label(), b.Label(), b.Label()
		for n := 1; n <= 5; n++ {
			b.Emit(instr.I32_CONST, uint64(n)).Emit(instr.I32_CONST, uint64(n))
		}
		b.Emit(instr.I32_CONST, 5).Emit(instr.MAP_NEW, 0).Emit(instr.LOCAL_SET, 0)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.MAP_ITER, 0).Emit(instr.LOCAL_SET, 1)
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 1).Resume([]uint64{0}, yield).Br(done)
		b.Bind(yield).Emit(instr.LOCAL_SET, 1).Emit(instr.DROP).Br(loop)
		b.Bind(done).Emit(instr.NOP)
		code, err := b.Assemble()
		require.NoError(t, err)

		vm := interp.MustNew(program.New(code, program.WithTypes(typ),
			program.WithTags(&types.Tag{Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}),
			program.WithLocals(typ, types.NewContinuationType(&types.FunctionType{}))))
		defer vm.Close()
		require.NoError(t, vm.Run(t.Context()))
		counts := []int{}
		for addr := 1; addr < vm.HeapLen(); addr++ {
			if count, err := vm.RefCount(addr); err == nil && count > 0 {
				counts = append(counts, count)
			}
		}
		require.Equal(t, []int{1, 1}, counts, "the map is held by its local only, and so is the finished walker")
	})

	t.Run("boxes every f64 NaN as an f64", func(t *testing.T) {
		// sub(a) = a - a, called with +Inf: on ARM64 the hardware NaN it
		// returns is a positive quiet NaN, whose raw bits decode as an i32.
		fb := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeF64()}, Returns: []types.Type{types.TypeF64()}})
		fb.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.F64_SUB), instr.MustNew(instr.RETURN))
		sub := fb.MustBuild()
		// caller calls sub in a loop. An i64 on the operand stack across the
		// loop header keeps the caller threaded, so native sub returns through
		// its entry stub; otherwise the native caller boxes sub's result.
		caller := func(threaded bool) *program.Program {
			b := instr.NewBuilder()
			loop, done := b.Label(), b.Label()
			if threaded {
				b.Emit(instr.I64_CONST, 0)
			}
			b.Bind(loop)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 200).Emit(instr.I32_GE_S).BrIf(done)
			b.Emit(instr.F64_CONST, math.Float64bits(math.Inf(1))).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.LOCAL_SET, 1)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
			b.Br(loop)
			b.Bind(done).Emit(instr.LOCAL_GET, 1)
			code, err := b.Assemble()
			require.NoError(t, err)
			return program.New(code, program.WithConstants(sub), program.WithLocals(types.TypeI32(), types.TypeF64()))
		}
		run := func(t *testing.T, vm *interp.Interpreter) {
			require.NoError(t, vm.Run(t.Context()))
			v, err := vm.PopBoxed()
			require.NoError(t, err)
			require.Equal(t, types.KindF64, v.Kind())
			require.True(t, math.IsNaN(v.F64()))
			vm.Reset()
		}

		t.Run("threaded", func(t *testing.T) {
			vm := interp.MustNew(caller(true), interp.WithThreshold(-1))
			defer vm.Close()
			run(t, vm)
		})
		for name, threaded := range map[string]bool{"native caller": false, "native callee": true} {
			t.Run(name, func(t *testing.T) {
				testenv.MustHaveJIT(t)
				profiler := prof.New()
				vm := interp.MustNew(caller(threaded), interp.WithThreshold(1), interp.WithProfiler(profiler))
				defer vm.Close()
				poll(t, func() bool {
					vm.Flush()
					entries := nativeEntries(profiler)
					run(t, vm)
					return entries > 0
				})
			})
		}
	})

	t.Run("casts a reference to a scalar type into its value", func(t *testing.T) {
		// run casts the cell value, which a host allocated and global 0 holds, to
		// typ; the stack's reference to the cell is its own.
		run := func(t *testing.T, value types.Value, typ types.Type) (*interp.Interpreter, int, types.Boxed) {
			t.Helper()
			prog := program.New([]instr.Instruction{instr.MustNew(instr.GLOBAL_GET, 0), instr.MustNew(instr.REF_CAST, 0)},
				program.WithGlobals(types.TypeAny()), program.WithTypes(typ))
			vm := interp.MustNew(prog, interp.WithThreshold(-1))
			t.Cleanup(func() { _ = vm.Close() })
			addr, err := vm.Alloc(value)
			require.NoError(t, err)
			require.NoError(t, vm.SetGlobal(0, types.BoxRef(addr)))
			require.NoError(t, vm.Run(context.Background()))
			word, err := vm.PopBoxed()
			require.NoError(t, err)
			return vm, addr, word
		}

		t.Run("unboxes a cell and releases the stack's reference", func(t *testing.T) {
			vm, addr, word := run(t, types.I32(5), types.TypeI32())
			require.Equal(t, types.KindI32, word.Kind())
			require.Equal(t, int32(5), word.I32())
			count, err := vm.RefCount(addr)
			require.NoError(t, err)
			require.Equal(t, 1, count)
		})

		t.Run("boxes a narrow i64 cell inline", func(t *testing.T) {
			vm, addr, word := run(t, types.I64(9), types.TypeI64())
			require.Equal(t, types.KindI64, word.Kind())
			require.Equal(t, int64(9), word.I64())
			count, err := vm.RefCount(addr)
			require.NoError(t, err)
			require.Equal(t, 1, count)
		})

		t.Run("keeps a wide i64 cell", func(t *testing.T) {
			vm, addr, word := run(t, types.I64(1<<60), types.TypeI64())
			require.Equal(t, types.KindRef, word.Kind())
			require.Equal(t, addr, word.Ref())
			count, err := vm.RefCount(addr)
			require.NoError(t, err)
			require.Equal(t, 2, count)
		})

		t.Run("keeps the reference of a non-scalar type", func(t *testing.T) {
			vm, addr, word := run(t, types.I32(5), types.TypeAny())
			require.Equal(t, types.KindRef, word.Kind())
			require.Equal(t, addr, word.Ref())
			count, err := vm.RefCount(addr)
			require.NoError(t, err)
			require.Equal(t, 2, count)
		})
	})

	t.Run("preserves i64 cast values and alias ownership at the inline limits", func(t *testing.T) {
		const limit int64 = 1 << (types.VBits - 1)
		for _, tt := range []struct {
			name   string
			value  int64
			inline bool
		}{
			{"below the minimum", -limit - 1, false},
			{"at the minimum", -limit, true},
			{"at the maximum", limit - 1, true},
			{"above the maximum", limit, false},
		} {
			code := []instr.Instruction{instr.MustNew(instr.I64_CONST, uint64(tt.value)), instr.MustNew(instr.DUP), instr.MustNew(instr.REF_CAST, 0)}
			prog := program.New(code, program.WithTypes(types.TypeI64()))
			require.NoError(t, program.Verify(prog), tt.name)
			vm := interp.MustNew(prog, interp.WithThreshold(-1))
			t.Cleanup(func() { _ = vm.Close() })
			require.NoError(t, vm.Run(t.Context()), tt.name)

			word, err := vm.Peek(0)
			require.NoError(t, err, tt.name)
			alias, err := vm.Peek(1)
			require.NoError(t, err, tt.name)
			if tt.inline {
				require.Equal(t, types.BoxI64(tt.value), word, tt.name)
				require.Equal(t, types.BoxI64(tt.value), alias, tt.name)
				continue
			}
			require.Equal(t, types.KindRef, alias.Kind(), tt.name)
			require.Equal(t, types.I64(tt.value), vm.Heap().At(alias.Ref()), tt.name)
			require.Equal(t, alias, word, tt.name)
			require.Equal(t, 2, vm.Heap().Count(alias.Ref()), tt.name)
		}
	})

	t.Run("keeps a function alive while a suspended frame holds its last reference", func(t *testing.T) {
		for _, threshold := range []int{-1, 1} {
			vm := interp.MustNew(lastReference(), interp.WithThreshold(threshold))
			t.Cleanup(func() { require.NoError(t, vm.Close()) })

			require.NoError(t, vm.Run(context.Background()))

			got, err := vm.Pop()
			require.NoError(t, err)
			require.Equal(t, types.I32(7+40+1), got)
		}
	})

	t.Run("runs every program exact and fused", func(t *testing.T) {
		for _, mode := range []struct {
			name string
			opts []interp.Option
		}{
			{name: "exact", opts: []interp.Option{interp.WithTick(1)}},
			{name: "fused", opts: []interp.Option{interp.WithThreshold(-1)}},
		} {
			for _, tt := range runTests {
				name := tt.name + "/" + mode.name
				vm := interp.MustNew(tt.program, mode.opts...)
				before, constants := refsOf(vm), constantRefs(vm, tt.program)

				err := vm.Run(context.Background())

				require.ErrorIs(t, err, tt.err, name)
				if tt.err == nil {
					for _, want := range tt.values {
						got, err := vm.Pop()
						require.NoError(t, err, name)
						requireEqualValue(t, want, bare(got), name)
					}
					require.Equal(t, len(tt.program.Locals), vm.Len(), name)
				}
				drain(vm, tt.program)
				// A trapped run keeps what its frames hold, but never gives up a
				// reference a constant still has.
				for idx, count := range constantRefs(vm, tt.program) {
					require.GreaterOrEqual(t, count, constants[idx], name)
				}
				if tt.err == nil || atModule(err) {
					require.Equal(t, before, refsOf(vm), name)
				}
				require.NoError(t, vm.Close(), name)
			}
		}
	})

	t.Run("runs every program natively as fused does", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		for _, tt := range runTests {
			fused := interp.MustNew(tt.program, interp.WithThreshold(-1))
			want := fused.Run(context.Background())
			exact := interp.MustNew(tt.program, interp.WithTick(1))
			if got := exact.Run(context.Background()); want != nil {
				require.EqualError(t, got, want.Error(), tt.name)
			}
			require.NoError(t, exact.Close(), tt.name)
			var popped []types.Value
			if tt.err == nil {
				for range tt.values {
					got, err := fused.Pop()
					require.NoError(t, err, tt.name)
					popped = append(popped, got)
				}
			}
			// held is what a successful run keeps alive once its stack and globals are
			// released, as a module local is not program semantics: a reference native code
			// keeps past it is leaked, and one it drops early is missing. A
			// trapped run's frames keep what their tier put there.
			drain(fused, tt.program)
			held := refsOf(fused)
			require.NoError(t, fused.Close(), tt.name)

			profiler := prof.New()
			vm := interp.MustNew(tt.program, interp.WithThreshold(1), interp.WithQueue(0), interp.WithProfiler(profiler))
			var exits []string
			entered := false
			// The first run compiles; a later one takes what a refuted guess
			// compiles again.
			for range 5 {
				entries, before := nativeEntries(profiler), exitsOf(profiler)

				err := vm.Run(context.Background())

				require.ErrorIs(t, err, tt.err, tt.name)
				if want != nil {
					require.EqualError(t, err, want.Error(), tt.name)
				}
				if tt.err == nil {
					for i, value := range tt.values {
						got, err := vm.Pop()
						require.NoError(t, err, tt.name)
						requireEqualValue(t, value, bare(got), tt.name)
						if e, ok := got.(*types.Error); ok {
							require.Equal(t, popped[i].(*types.Error).Frames(), e.Frames(), tt.name)
						}
					}
					drain(vm, tt.program)
					require.Equal(t, held, refsOf(vm), tt.name)
				}
				vm.Reset()
				vm.Flush()
				if nativeEntries(profiler) == entries {
					continue
				}
				entered, exits = true, nil
				after := exitsOf(profiler)
				for _, kind := range exitKinds {
					// Freeing a value and refilling the budget say nothing of
					// the program.
					if kind != "release" && kind != "safepoint" && after[kind] > before[kind] {
						exits = append(exits, kind)
					}
				}
			}
			require.Equal(t, !tt.threaded, entered, tt.name)
			require.ElementsMatch(t, tt.exits, exits, tt.name)
			require.NoError(t, vm.Close(), tt.name)
		}
	})

	t.Run("reuses the frame across a self tail call", func(t *testing.T) {

		fb := types.NewFunctionBuilder(&types.FunctionType{
			Params:  []types.Type{types.TypeI32()},
			Returns: []types.Type{types.TypeI32()},
		}).Locals(types.TypeI32())
		done := fb.Label()
		fb.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_EQZ)).BrIf(done)
		fb.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_SUB))
		fb.Append(instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.RETURN_CALL))
		fb.Bind(done)
		fb.Append(instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN))
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 2000),
			instr.MustNew(instr.CONST_GET, 0),
			instr.MustNew(instr.CALL),
		}, program.WithConstants(fb.MustBuild()))
		require.NoError(t, program.Verify(prog))

		i := interp.MustNew(prog, interp.WithStack(64))
		defer i.Close()

		require.NoError(t, i.Run(context.Background()))
		value, err := i.PopBoxed()
		require.NoError(t, err)
		require.Equal(t, types.BoxI32(7), value)
	})

	t.Run("matches exact and fused state", func(t *testing.T) {
		type state struct {
			code    types.ErrorCode
			ip      int
			fp      int
			sp      int
			stack   []types.Boxed
			globals []types.Boxed
			rc      map[int]int
		}

		huge := int64(1) << 50
		fn := types.NewFunctionBuilder(nil).Append(instr.MustNew(instr.RETURN)).MustBuild()
		for _, tt := range []struct {
			name string
			prog *program.Program
			err  error
		}{
			{
				name: "integer arithmetic",
				prog: program.New([]instr.Instruction{
					instr.MustNew(instr.I32_CONST, 20),
					instr.MustNew(instr.I32_CONST, 22),
					instr.MustNew(instr.I32_ADD),
				}),
			},
			{
				name: "local arithmetic store",
				prog: program.New([]instr.Instruction{
					instr.MustNew(instr.I32_CONST, 5),
					instr.MustNew(instr.LOCAL_SET, 0),
					instr.MustNew(instr.LOCAL_GET, 0),
					instr.MustNew(instr.I32_CONST, 3),
					instr.MustNew(instr.I32_ADD),
					instr.MustNew(instr.LOCAL_SET, 0),
					instr.MustNew(instr.LOCAL_GET, 0),
				}, program.WithLocals(types.TypeI32())),
			},
			{
				name: "global mutation",
				prog: program.New([]instr.Instruction{
					instr.MustNew(instr.I32_CONST, 7),
					instr.MustNew(instr.GLOBAL_SET, 0),
					instr.MustNew(instr.GLOBAL_GET, 0),
				}, program.WithGlobals(types.TypeI32())),
			},
			{
				name: "array access",
				prog: program.New([]instr.Instruction{
					instr.MustNew(instr.CONST_GET, 0),
					instr.MustNew(instr.I32_CONST, 1),
					instr.MustNew(instr.ARRAY_GET),
				}, program.WithConstants(types.TypedArray[int32]{10, 20, 30})),
			},
			{
				name: "promoted i64 eqz branch",
				prog: program.New([]instr.Instruction{
					instr.MustNew(instr.I64_CONST, i64operand(huge)),
					instr.MustNew(instr.I64_EQZ),
					instr.MustNew(instr.BR_IF, 0),
				}),
			},
			{
				name: "promoted i64 comparison branch",
				prog: program.New([]instr.Instruction{
					instr.MustNew(instr.I64_CONST, i64operand(huge)),
					instr.MustNew(instr.I64_CONST, i64operand(huge)),
					instr.MustNew(instr.I64_EQ),
					instr.MustNew(instr.BR_IF, 0),
				}),
			},
			{
				name: "promoted i64 local binary",
				prog: program.New([]instr.Instruction{
					instr.MustNew(instr.I64_CONST, i64operand(1)),
					instr.MustNew(instr.LOCAL_SET, 0),
					instr.MustNew(instr.I64_CONST, i64operand(huge)),
					instr.MustNew(instr.LOCAL_GET, 0),
					instr.MustNew(instr.I64_ADD),
					instr.MustNew(instr.DROP),
				}, program.WithLocals(types.TypeI64())),
			},
			{
				name: "local ref drop",
				prog: program.New([]instr.Instruction{
					instr.MustNew(instr.I64_CONST, 1<<60|7),
					instr.MustNew(instr.LOCAL_SET, 0),
					instr.MustNew(instr.LOCAL_GET, 0),
					instr.MustNew(instr.DROP),
				}, program.WithLocals(types.TypeAny())),
			},
			{
				name: "function constant drop",
				prog: program.New([]instr.Instruction{
					instr.MustNew(instr.CONST_GET, 0),
					instr.MustNew(instr.DROP),
				}, program.WithConstants(fn)),
			},
			{
				name: "string constant drop",
				prog: program.New([]instr.Instruction{
					instr.MustNew(instr.CONST_GET, 0),
					instr.MustNew(instr.DROP),
				}, program.WithConstants(types.String("value"))),
			},
			{
				name: "i32 divide by zero",
				prog: program.New([]instr.Instruction{
					instr.MustNew(instr.I32_CONST, 90),
					instr.MustNew(instr.I32_CONST, 0),
					instr.MustNew(instr.I32_DIV_S),
				}),
				err: interp.ErrDivideByZero,
			},
			{
				name: "promoted i64 divide by zero",
				prog: program.New([]instr.Instruction{
					instr.MustNew(instr.I64_CONST, i64operand(huge)),
					instr.MustNew(instr.I64_CONST, 0),
					instr.MustNew(instr.I64_DIV_S),
				}),
				err: interp.ErrDivideByZero,
			},
			{
				name: "promoted i64 local divide by zero",
				prog: program.New([]instr.Instruction{
					instr.MustNew(instr.I64_CONST, i64operand(huge)),
					instr.MustNew(instr.LOCAL_SET, 0),
					instr.MustNew(instr.LOCAL_GET, 0),
					instr.MustNew(instr.I64_CONST, 0),
					instr.MustNew(instr.I64_DIV_S),
				}, program.WithLocals(types.TypeI64())),
				err: interp.ErrDivideByZero,
			},
			{
				name: "module completion adopts a borrowed constant reference",
				prog: program.New([]instr.Instruction{
					instr.MustNew(instr.CONST_GET, 0),
				}, program.WithConstants(types.TypedArray[int32]{1, 2, 3})),
			},
			{
				name: "owned reference dropped before module completion",
				prog: program.New([]instr.Instruction{
					instr.MustNew(instr.REF_NULL),
					instr.MustNew(instr.DROP),
					instr.MustNew(instr.CONST_GET, 0),
				}, program.WithConstants(types.TypedArray[int32]{1, 2, 3})),
			},
		} {
			states := make([]state, 0, 2)
			for _, opts := range [][]interp.Option{
				{interp.WithTick(1)},
				{},
			} {
				i := interp.MustNew(tt.prog, opts...)
				err := i.Run(context.Background())
				if tt.err == nil {
					require.NoError(t, err, tt.name)
				} else {
					require.ErrorIs(t, err, tt.err, tt.name)
				}

				got := state{
					code: interp.ErrorCode(err),
					ip:   i.IP(),
					fp:   i.FP(),
					sp:   i.Len(),
					rc:   make(map[int]int),
				}
				for idx := 0; idx < got.sp; idx++ {
					v, peekErr := i.Peek(got.sp - 1 - idx)
					require.NoError(t, peekErr, tt.name)
					got.stack = append(got.stack, v)
				}
				for idx := range tt.prog.Globals {
					v, globalErr := i.Global(idx)
					require.NoError(t, globalErr, tt.name)
					got.globals = append(got.globals, v)
				}
				for addr := 1; addr < i.HeapLen(); addr++ {
					count, rcErr := i.RefCount(addr)
					if rcErr != nil || count == 0 {
						continue
					}
					got.rc[addr] = count
				}
				states = append(states, got)
				require.NoError(t, i.Close(), tt.name)
			}
			require.Equal(t, states[0], states[1], tt.name)
		}
	})

	t.Run("STRUCT_NEW_DEFAULT reports stack overflow before mutating sp", func(t *testing.T) {
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1),
			instr.MustNew(instr.STRUCT_NEW_DEFAULT, 0),
		}, program.WithTypes(types.NewStructType(types.NewStructField(types.TypeI32()))))
		i := interp.MustNew(prog, interp.WithStack(1))
		defer i.Close()

		require.ErrorIs(t, i.Run(context.Background()), interp.ErrStackOverflow)
		require.Equal(t, 1, i.Len())
	})

	t.Run("rejects a negative size", func(t *testing.T) {
		ops := []struct {
			name string
			emit func(b *instr.Builder, typ int, zero instr.Instruction)
		}{
			{"array.new", func(b *instr.Builder, typ int, _ instr.Instruction) {
				b.Emit(instr.I32_CONST, i32operand(-1)).Emit(instr.ARRAY_NEW, uint64(typ))
			}},
			{"array.new_default", func(b *instr.Builder, typ int, _ instr.Instruction) {
				b.Emit(instr.I32_CONST, i32operand(-1)).Emit(instr.ARRAY_NEW_DEFAULT, uint64(typ))
			}},
			{"array.append", func(b *instr.Builder, typ int, _ instr.Instruction) {
				b.Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW_DEFAULT, uint64(typ))
				b.Emit(instr.I32_CONST, i32operand(-1)).Emit(instr.ARRAY_APPEND)
			}},
			{"array.fill", func(b *instr.Builder, typ int, zero instr.Instruction) {
				b.Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW_DEFAULT, uint64(typ)).Emit(instr.I32_CONST, 0)
				b.Append(zero).Emit(instr.I32_CONST, i32operand(-1)).Emit(instr.ARRAY_FILL)
			}},
			{"array.copy", func(b *instr.Builder, typ int, _ instr.Instruction) {
				for range 2 {
					b.Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW_DEFAULT, uint64(typ)).Emit(instr.I32_CONST, 0)
				}
				b.Emit(instr.I32_CONST, i32operand(-1)).Emit(instr.ARRAY_COPY)
			}},
		}
		elems := []struct {
			name string
			zero instr.Instruction
		}{
			{"of scalars", instr.MustNew(instr.I32_CONST, 0)},
			{"of references", instr.MustNew(instr.REF_NULL)},
		}
		arrays := program.WithTypes(types.TypeI32Array(), types.NewArrayType(types.TypeAny()))
		for typ, elem := range elems {
			for _, op := range ops {
				t.Run(op.name+" "+elem.name, func(t *testing.T) {
					b := instr.NewBuilder()
					op.emit(b, typ, elem.zero)
					code, err := b.Assemble()
					require.NoError(t, err)
					vm := interp.MustNew(program.New(code, arrays), interp.WithThreshold(-1))
					defer vm.Close()

					require.ErrorIs(t, vm.Run(context.Background()), interp.ErrIndexOutOfRange)
				})
			}
		}
	})

	t.Run("calls a host function with a scalar signature on the generic path", func(t *testing.T) {
		hostFn := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
			func(_ *interp.Interpreter, args, results []types.Boxed) (int, *types.Tag, error) {
				results[0] = types.BoxI32(args[0].I32() * args[1].I32())
				return 1, nil, nil
			})
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 6), instr.MustNew(instr.I32_CONST, 7),
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
		}, program.WithConstants(hostFn))
		i := interp.MustNew(prog, interp.WithTick(1))
		defer i.Close()

		require.NoError(t, i.Run(context.Background()))
		v, err := i.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(42), v)
	})

	t.Run("host call releases a ref param the callee does not return", func(t *testing.T) {
		for _, tt := range []struct {
			name string
			opts []interp.Option
		}{
			{name: "fused"},
			{name: "generic", opts: []interp.Option{interp.WithTick(1)}},
		} {
			hostFn := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI32()}},
				func(_ *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
					results[0] = types.BoxI32(1)
					return 1, nil, nil
				})
			prog := program.New([]instr.Instruction{
				instr.MustNew(instr.I64_CONST, 1<<60|9),
				instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
			}, program.WithConstants(hostFn))
			i := interp.MustNew(prog, tt.opts...)

			require.NoError(t, i.Run(context.Background()), tt.name)
			_, err := i.RefCount(2)
			require.ErrorIs(t, err, interp.ErrSegmentationFault, tt.name)
			require.NoError(t, i.Close(), tt.name)
		}
	})

	t.Run("host call releases the consumed callable ref", func(t *testing.T) {
		for _, tt := range []struct {
			name string
			opts []interp.Option
		}{
			{name: "fused"},
			{name: "generic", opts: []interp.Option{interp.WithTick(1)}},
		} {
			hostFn := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
				func(_ *interp.Interpreter, args, results []types.Boxed) (int, *types.Tag, error) {
					results[0] = args[0]
					return 1, nil, nil
				})
			prog := program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 9),
				instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
			}, program.WithConstants(hostFn))
			i := interp.MustNew(prog, tt.opts...)

			require.NoError(t, i.Run(context.Background()), tt.name)
			rc, err := i.RefCount(1)
			require.NoError(t, err, tt.name)
			require.Equal(t, 1, rc, tt.name)
			require.NoError(t, i.Close(), tt.name)
		}
	})

	t.Run("host tail call from the module runs the host function once", func(t *testing.T) {
		for _, tt := range []struct {
			name string
			opts []interp.Option
		}{
			{name: "fused"},
			{name: "generic", opts: []interp.Option{interp.WithTick(1)}},
		} {
			var callIPs []int
			getHost := instr.MustNew(instr.CONST_GET, 0)
			hostFn := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeI32()}},
				func(vm *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
					callIPs = append(callIPs, vm.IP())
					results[0] = types.BoxI32(7)
					return 1, nil, nil
				})
			prog := program.New([]instr.Instruction{
				getHost, instr.MustNew(instr.RETURN_CALL),
			}, program.WithConstants(hostFn))
			i := interp.MustNew(prog, tt.opts...)

			require.NoError(t, i.Run(context.Background()), tt.name)
			require.Equal(t, []int{len(getHost)}, callIPs, tt.name)
			got, err := i.PopBoxed()
			require.NoError(t, err, tt.name)
			require.Equal(t, types.BoxI32(7), got, tt.name)
			require.NoError(t, i.Close(), tt.name)
		}
	})

	t.Run("host errors identify the call instruction in fused and standalone handlers", func(t *testing.T) {
		boom := errors.New("host failed")
		getHost := instr.MustNew(instr.CONST_GET, 0)
		for _, op := range []instr.Opcode{instr.CALL, instr.RETURN_CALL} {
			for _, tick := range []int{128, 1} {
				calls := 0
				fn := interp.NewHostFunction(&types.FunctionType{}, func(_ *interp.Interpreter, _, _ []types.Boxed) (int, *types.Tag, error) {
					calls++
					return 0, nil, boom
				})
				prog := program.New([]instr.Instruction{getHost, instr.MustNew(op)}, program.WithConstants(fn))
				i := interp.MustNew(prog, interp.WithThreshold(-1), interp.WithTick(tick))

				err := i.Run(context.Background())
				require.ErrorIs(t, err, boom, "%v at tick %d", op, tick)
				var fault *interp.RuntimeError
				require.ErrorAs(t, err, &fault)
				require.Equal(t, []types.Frame{{Func: 0, IP: len(getHost)}}, fault.Frames, "%v at tick %d", op, tick)
				require.Equal(t, 1, calls)
				require.NoError(t, i.Close())
			}
		}
	})

	t.Run("generic host call can return the consumed callable ref after retaining it", func(t *testing.T) {
		hostFn := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeAny()}},
			func(vm *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				if _, err := vm.Retain(1); err != nil {
					return 0, nil, err
				}
				results[0] = types.BoxRef(1)
				return 1, nil, nil
			})
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
		}, program.WithConstants(hostFn))
		i := interp.MustNew(prog, interp.WithTick(1))
		defer i.Close()

		require.NoError(t, i.Run(context.Background()))
		rc, err := i.RefCount(1)
		require.NoError(t, err)
		require.Equal(t, 2, rc)
	})

	t.Run("host call releases a promoted i64 param", func(t *testing.T) {
		huge := int64(1) << 50
		hostFn := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeI64()}, Returns: []types.Type{types.TypeI32()}},
			func(_ *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				results[0] = types.BoxI32(1)
				return 1, nil, nil
			})
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, i64operand(huge)),
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
		}, program.WithConstants(hostFn))
		i := interp.MustNew(prog)
		defer i.Close()

		require.NoError(t, i.Run(context.Background()))
		_, err := i.RefCount(2)
		require.ErrorIs(t, err, interp.ErrSegmentationFault)
	})

	t.Run("keeps continuation captures live without duplicate collector edges", func(t *testing.T) {
		fn := types.NewFunctionBuilder(&types.FunctionType{
			Params:  []types.Type{types.TypeAny()},
			Returns: []types.Type{types.TypeI64()}}).Captures(types.TypeAny()).Append(
			instr.MustNew(instr.LOCAL_GET, 0),
			instr.MustNew(instr.REF_CAST, 0),
			instr.MustNew(instr.UPVAL_GET, 0),
			instr.MustNew(instr.REF_CAST, 0),
			instr.MustNew(instr.I64_CONST, 1<<60|30),
			instr.MustNew(instr.SUSPEND, 0),
			instr.MustNew(instr.DROP),
			instr.MustNew(instr.I64_ADD),
			instr.MustNew(instr.RETURN)).MustBuild()
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, 1<<60|10),
			instr.MustNew(instr.CONST_GET, 0),
			instr.MustNew(instr.CLOSURE_NEW),
			instr.MustNew(instr.DUP),
			instr.MustNew(instr.CONT_NEW),
			instr.MustNew(instr.I64_CONST, 1<<60|20),
			instr.MustNew(instr.SWAP),
			instr.MustNew(instr.RESUME, 1, 0, 1, 1),
			instr.MustNew(instr.UNREACHABLE),
			instr.MustNew(instr.I32_CONST, 0),
			instr.MustNew(instr.SWAP),
			instr.MustNew(instr.RESUME, 0, 0)},
			program.WithConstants(fn), program.WithTypes(types.TypeI64()),
			program.WithTags(&types.Tag{Type: &types.FunctionType{Params: []types.Type{types.TypeI64()}, Returns: []types.Type{types.TypeI32()}}}))
		collected := false
		var callableStoreErr error
		var continuationStoreErr error
		var functionStoreErr error
		vm := interp.MustNew(prog,
			interp.WithHeap(8),
			interp.WithHeapLimit(8),
			interp.WithTick(1),
			interp.WithHook(func(vm *interp.Interpreter) error {
				if collected || vm.IP() != 33 {
					return nil
				}
				collected = true
				callable, err := vm.Peek(2)
				if err != nil {
					return err
				}
				callableStoreErr = vm.Store(callable.Ref(), types.I32(99))
				continuation, err := vm.Peek(0)
				if err != nil {
					return err
				}
				continuationStoreErr = vm.Store(continuation.Ref(), types.I32(99))
				value, err := vm.Load(callable.Ref())
				if err != nil {
					return err
				}
				closure, ok := value.(*types.Closure)
				if !ok {
					return interp.ErrTypeMismatch
				}
				functionStoreErr = vm.Store(int(closure.Fn), types.I32(99))
				selfCycle(t, vm)
				pressure, err := vm.Alloc(types.I32(1))
				if err != nil {
					return err
				}
				return vm.Release(pressure)
			}))
		defer vm.Close()

		require.NoError(t, vm.Run(context.Background()))
		require.True(t, collected)
		require.ErrorIs(t, callableStoreErr, interp.ErrTypeMismatch)
		require.ErrorIs(t, continuationStoreErr, interp.ErrTypeMismatch)
		require.ErrorIs(t, functionStoreErr, interp.ErrTypeMismatch)
		value, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I64(1<<61|30), value)
	})

	// live counts the heap values still referenced.
	live := func(vm *interp.Interpreter) int {
		n := 0
		for addr := 1; addr < vm.HeapLen(); addr++ {
			if count, err := vm.RefCount(addr); err == nil && count > 0 {
				n++
			}
		}
		return n
	}

	// both runs prog threaded and with the threshold at one, and requires the
	// two to leave the same value.
	both := func(t *testing.T, prog *program.Program) types.Value {
		t.Helper()
		want := runProgram(t, prog)
		vm := interp.MustNew(prog, interp.WithThreshold(1))
		defer vm.Close()
		require.NoError(t, vm.Run(context.Background()))
		got, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, want, got)
		return want
	}
	// assemble builds the instructions build emits.
	assemble := func(t *testing.T, build func(b *instr.Builder)) []instr.Instruction {
		t.Helper()
		b := instr.NewBuilder()
		build(b)
		code, err := b.Assemble()
		require.NoError(t, err)
		return code
	}
	// fnOf is the function of type typ whose body build emits.
	fnOf := func(t *testing.T, typ *types.FunctionType, locals []types.Type, build func(b *instr.Builder)) *types.Function {
		t.Helper()
		return types.NewFunctionBuilder(typ).Locals(locals...).Append(assemble(t, build)...).MustBuild()
	}
	yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
	numbers := types.NewContinuationType(&types.FunctionType{Returns: []types.Type{types.TypeI32()}})
	unit := types.NewContinuationType(&types.FunctionType{})

	t.Run("re-arms a continuation the stack carries and hands a local-held one a new handle", func(t *testing.T) {
		gen := fnOf(t, &types.FunctionType{Returns: []types.Type{types.TypeI32()}}, []types.Type{types.TypeI32()}, func(b *instr.Builder) {
			loop, done := b.Label(), b.Label()
			b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 50).Emit(instr.I32_GE_S).BrIf(done)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.SUSPEND, 0)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
			b.Bind(done).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		})
		// The stack idiom carries the continuation from the clause back to the
		// loop header; the local idiom keeps it in local 0.
		stack := assemble(t, func(b *instr.Builder) {
			loop, next, done := b.Label(), b.Label(), b.Label()
			b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW)
			b.Bind(loop).Resume([]uint64{0}, next).Br(done)
			b.Bind(next).Emit(instr.SWAP).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
			b.Emit(instr.CONST_GET, 1).Emit(instr.CALL).Br(loop)
			b.Bind(done).Emit(instr.DROP).Emit(instr.LOCAL_GET, 1)
		})
		local := assemble(t, func(b *instr.Builder) {
			loop, next, done := b.Label(), b.Label(), b.Label()
			b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Emit(instr.LOCAL_SET, 0)
			b.Bind(loop).Emit(instr.LOCAL_GET, 0).Resume([]uint64{0}, next).Br(done)
			b.Bind(next).Emit(instr.CONST_GET, 1).Emit(instr.CALL).Emit(instr.LOCAL_SET, 0)
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(loop)
			b.Bind(done).Emit(instr.DROP).Emit(instr.LOCAL_GET, 1)
		})
		// steps runs code threaded or with the threshold at one, and returns
		// its value and, for each step, the handle and the heap's length a
		// probe the step calls saw.
		steps := func(t *testing.T, code []instr.Instruction, threshold int) (types.Value, []int, []int) {
			t.Helper()
			var refs, lens []int
			probe := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{numbers}, Returns: []types.Type{numbers}},
				func(vm *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
					refs, lens = append(refs, params[0].Ref()), append(lens, vm.HeapLen())
					vm.Heap().Retain(params[0])
					results[0] = params[0]
					return 1, nil, nil
				})
			prog := program.New(code, program.WithTags(yield), program.WithConstants(gen, probe), program.WithLocals(numbers, types.TypeI32()))
			require.NoError(t, program.Verify(prog))
			vm := interp.MustNew(prog, interp.WithThreshold(threshold))
			defer vm.Close()
			require.NoError(t, vm.Run(context.Background()))
			value, err := vm.Pop()
			require.NoError(t, err)
			return value, refs, lens
		}

		for _, threshold := range []int{-1, 1} {
			value, refs, lens := steps(t, stack, threshold)
			require.Equal(t, types.I32(49*50/2), value)
			require.Len(t, refs, 50)
			for step := range refs {
				require.Equal(t, refs[0], refs[step], "step %d re-armed the handle the stack carried", step)
				require.Equal(t, lens[0], lens[step], "step %d allocated nothing", step)
			}

			value, refs, _ = steps(t, local, threshold)
			require.Equal(t, types.I32(49*50/2), value)
			for step := 1; step < len(refs); step++ {
				require.NotEqual(t, refs[step-1], refs[step], "step %d left the local's handle behind", step)
			}
		}
	})

	tagOf := func(params ...types.Type) *types.Tag {
		return &types.Tag{Name: "item", Type: &types.FunctionType{Params: params}}
	}
	walker := program.WithLocals(unit, types.TypeI32())

	t.Run("steps a built-in walker in place when its handle is the stack's only reference", func(t *testing.T) {
		const insertAt, textAt = 5, 25
		str := func(k int) uint64 { return uint64(1 + k) }
		consts := []types.Value{nil, types.String("a"), types.String("bb"), types.String("ccc"), types.String("dddd")}
		for k := range 20 {
			consts = append(consts, types.String(fmt.Sprintf("n%d", k)))
		}
		consts = append(consts, types.String("héyx"))
		item := func(params ...types.Type) *types.Tag {
			return &types.Tag{Name: "item", Type: &types.FunctionType{Params: params}}
		}
		strType, i32Type := types.TypeString(), types.TypeI32()
		strMap, i32Map := types.NewMapType(strType, i32Type), types.NewMapType(i32Type, i32Type)
		strArray, i32Array := types.NewArrayType(strType), types.NewArrayType(i32Type)
		none := func(*instr.Builder) {}
		strlen := func(b *instr.Builder) { b.Emit(instr.STRING_LEN) }
		type step func(b *instr.Builder)
		// mut is a change to the container made once after the first element,
		// and the sum the walk then yields.
		type mut struct {
			do   step
			want int32
		}
		type walk struct {
			name  string
			iter  instr.Opcode
			typ   types.Type
			tag   *types.Tag
			build step
			conv  []step
			muts  map[string]mut
			host  []int32
		}
		insert := func(key func(k int) step) step {
			return func(b *instr.Builder) {
				for k := range 20 {
					b.Emit(instr.LOCAL_GET, 2)
					key(k)(b)
					b.Emit(instr.I32_CONST, uint64(k)).Emit(instr.MAP_SET)
				}
			}
		}
		strKey := func(k int) step { return func(b *instr.Builder) { b.Emit(instr.CONST_GET, uint64(insertAt+k)) } }
		i32Key := func(k int) step { return func(b *instr.Builder) { b.Emit(instr.I32_CONST, uint64(100+k)) } }
		clearMap := func(b *instr.Builder) { b.Emit(instr.LOCAL_GET, 2).Emit(instr.MAP_CLEAR) }
		deleteKey := func(key step) step {
			return func(b *instr.Builder) { b.Emit(instr.LOCAL_GET, 2); key(b); b.Emit(instr.MAP_DELETE) }
		}
		removeAt := func(index uint64) step {
			return func(b *instr.Builder) {
				b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, index).Emit(instr.ARRAY_DELETE).Emit(instr.DROP)
			}
		}
		appendOf := func(elem step) step {
			return func(b *instr.Builder) {
				b.Emit(instr.LOCAL_GET, 2)
				elem(b)
				b.Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_APPEND).Emit(instr.DROP)
			}
		}
		mapMuts := func(key func(k int) step, last step, wants ...int32) map[string]mut {
			return map[string]mut{
				"": {none, wants[0]}, "insert with a rehash": {insert(key), wants[1]},
				"clear": {clearMap, wants[2]}, "delete ahead": {deleteKey(last), wants[3]},
			}
		}
		arrayMuts := func(elem step, wants ...int32) map[string]mut {
			return map[string]mut{
				"": {none, wants[0]}, "append": {appendOf(elem), wants[1]},
				"delete ahead": {removeAt(3), wants[2]}, "delete behind": {removeAt(0), wants[3]},
			}
		}
		buildStrMap := func(b *instr.Builder) {
			for k := range 4 {
				b.Emit(instr.CONST_GET, str(k)).Emit(instr.I32_CONST, uint64(k+1))
			}
			b.Emit(instr.I32_CONST, 4).Emit(instr.MAP_NEW, 0)
		}
		buildI32Map := func(b *instr.Builder) {
			for k := range 4 {
				b.Emit(instr.I32_CONST, uint64(k+1)).Emit(instr.I32_CONST, uint64(10*(k+1)))
			}
			b.Emit(instr.I32_CONST, 4).Emit(instr.MAP_NEW, 0)
		}
		buildStrArray := func(b *instr.Builder) {
			for k := range 4 {
				b.Emit(instr.CONST_GET, str(k))
			}
			b.Emit(instr.I32_CONST, 4).Emit(instr.ARRAY_NEW, 0)
		}
		buildI32Array := func(b *instr.Builder) {
			for k := range 4 {
				b.Emit(instr.I32_CONST, uint64(10*(k+1)))
			}
			b.Emit(instr.I32_CONST, 4).Emit(instr.ARRAY_NEW, 0)
		}
		buildText := func(b *instr.Builder) { b.Emit(instr.CONST_GET, textAt) }
		buildHost := func(b *instr.Builder) { b.Emit(instr.GLOBAL_GET, 0) }
		lastStr := func(b *instr.Builder) { b.Emit(instr.CONST_GET, str(3)) }
		lastI32 := func(b *instr.Builder) { b.Emit(instr.I32_CONST, 4) }
		strElem := func(b *instr.Builder) { b.Emit(instr.CONST_GET, insertAt) }
		i32Elem := func(b *instr.Builder) { b.Emit(instr.I32_CONST, 99) }
		one := func(want int32) map[string]mut { return map[string]mut{"": {none, want}} }
		// A wide i64 is the part of its high word the sum keeps or the low one.
		low := func(b *instr.Builder) { b.Emit(instr.I64_TO_I32) }
		high := func(b *instr.Builder) { b.Emit(instr.I64_CONST, 40).Emit(instr.I64_SHR_S).Emit(instr.I64_TO_I32) }
		wides := []uint64{1 << 50, 2, -(1 << 50) & (1<<64 - 1), 1<<60 | 7}
		buildI64Map := func(b *instr.Builder) {
			for k, key := range wides {
				b.Emit(instr.I64_CONST, key).Emit(instr.I32_CONST, uint64(k+1))
			}
			b.Emit(instr.I32_CONST, 4).Emit(instr.MAP_NEW, 0)
		}
		buildI64Array := func(b *instr.Builder) {
			for _, elem := range wides {
				b.Emit(instr.I64_CONST, elem)
			}
			b.Emit(instr.I32_CONST, 4).Emit(instr.ARRAY_NEW, 0)
		}
		i64Map, i64Array := types.NewMapType(types.TypeI64(), i32Type), types.NewArrayType(types.TypeI64())
		walks := []walk{
			{"string map keys", instr.MAP_ITER, strMap, item(strType), buildStrMap, []step{strlen}, mapMuts(strKey, lastStr, 10, 60, 1, 6), nil},
			{"string map entries", instr.MAP_ITER, strMap, item(strType, i32Type), buildStrMap, []step{strlen, none}, mapMuts(strKey, lastStr, 20, 260, 2, 12), nil},
			{"i32 map keys", instr.MAP_ITER, i32Map, item(i32Type), buildI32Map, []step{none}, mapMuts(i32Key, lastI32, 10, 2200, 1, 6), nil},
			{"i32 map entries", instr.MAP_ITER, i32Map, item(i32Type, i32Type), buildI32Map, []step{none, none}, mapMuts(i32Key, lastI32, 110, 2490, 11, 66), nil},
			{"wide i64 map keys low word", instr.MAP_ITER, i64Map, item(types.TypeI64()), buildI64Map, []step{low}, one(9), nil},
			{"wide i64 map keys high word", instr.MAP_ITER, i64Map, item(types.TypeI64()), buildI64Map, []step{high}, one(1 << 20), nil},
			{"wide i64 map entries", instr.MAP_ITER, i64Map, item(types.TypeI64(), i32Type), buildI64Map, []step{high, none}, one(1<<20 + 10), nil},
			{"string array elements", instr.ARRAY_ITER, strArray, item(strType), buildStrArray, []step{strlen}, arrayMuts(strElem, 10, 12, 6, 8), nil},
			{"string array entries", instr.ARRAY_ITER, strArray, item(i32Type, strType), buildStrArray, []step{none, strlen}, arrayMuts(strElem, 16, 22, 9, 11), nil},
			{"i32 array elements", instr.ARRAY_ITER, i32Array, item(i32Type), buildI32Array, []step{none}, arrayMuts(i32Elem, 100, 199, 60, 80), nil},
			{"i32 array entries", instr.ARRAY_ITER, i32Array, item(i32Type, i32Type), buildI32Array, []step{none, none}, arrayMuts(i32Elem, 106, 209, 63, 83), nil},
			{"wide i64 array elements low word", instr.ARRAY_ITER, i64Array, item(types.TypeI64()), buildI64Array, []step{low}, one(9), nil},
			{"wide i64 array elements high word", instr.ARRAY_ITER, i64Array, item(types.TypeI64()), buildI64Array, []step{high}, one(1 << 20), nil},
			{"string runes", instr.STRING_ITER, nil, item(i32Type), buildText, []step{none}, one(104 + 233 + 121 + 120), nil},
			{"string rune strings", instr.STRING_ITER, nil, item(strType), buildText, []step{strlen}, one(5), nil},
			{"host array elements", instr.ARRAY_ITER, i32Array, item(i32Type), buildHost, []step{none}, one(18), []int32{5, 6, 7}},
		}

		// outcome is what a run leaves: the sum of every value the walk
		// yielded, the calls the walker's Fn took, the handle each step saw,
		// and the heap values still live.
		type outcome struct {
			sum       types.Value
			calls     int
			refs      []int
			liveStart int
			live      int
		}
		// run walks w with mutate once at the first element, with the handle
		// the stack's only reference, or, when copied, with a second reference
		// under it at every resume, after the O3 pipeline when optimized. The
		// pass leaves the walk as it is: the probe reads the walker.
		run := func(t *testing.T, w walk, mutate step, copied, optimized bool, threshold int) outcome {
			t.Helper()
			var out outcome
			wrapped := false
			probe := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{unit}},
				func(vm *interp.Interpreter, params, _ []types.Boxed) (int, *types.Tag, error) {
					out.refs = append(out.refs, params[0].Ref())
					if wrapped {
						return 0, nil, nil
					}
					wrapped = true
					out.liveStart = live(vm)
					value, err := vm.Load(params[0].Ref())
					require.NoError(t, err)
					cont := value.(*interp.Continuation)
					body := cont.Fn
					cont.Fn = func(vm *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
						out.calls++
						return body(vm, params, results)
					}
					return 0, nil, nil
				})
			b := instr.NewBuilder()
			loop, next, done, skip := b.Label(), b.Label(), b.Label(), b.Label()
			w.build(b)
			b.Emit(instr.LOCAL_SET, 2).Emit(instr.LOCAL_GET, 2).Emit(w.iter, 0)
			b.Bind(loop).Emit(instr.DUP).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
			if copied {
				b.Emit(instr.DUP)
			}
			b.Resume([]uint64{0}, next).Br(done)
			b.Bind(next)
			for j := len(w.conv) - 1; j >= 0; j-- {
				b.Emit(instr.SWAP)
				w.conv[j](b)
				b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
			}
			if copied {
				b.Emit(instr.SWAP).Emit(instr.DROP)
			}
			b.Emit(instr.LOCAL_GET, 3).BrIf(skip).Emit(instr.I32_CONST, 1).Emit(instr.LOCAL_SET, 3)
			mutate(b)
			b.Bind(skip).Br(loop)
			b.Bind(done)
			if copied {
				b.Emit(instr.DROP)
			}
			b.Emit(instr.LOCAL_GET, 1)
			code, err := b.Assemble()
			require.NoError(t, err)

			container := w.typ
			if container == nil {
				container = strType
			}
			opts := []func(*program.Program){
				program.WithTags(w.tag), program.WithConstants(append([]types.Value{probe}, consts[1:]...)...),
				program.WithLocals(unit, i32Type, container, i32Type),
			}
			if w.typ != nil {
				opts = append(opts, program.WithTypes(w.typ))
			}
			if w.host != nil {
				opts = append(opts, program.WithGlobals(w.typ))
			}
			prog := program.New(code, opts...)
			require.NoError(t, program.Verify(prog))
			if optimized {
				prog, err = optimize.New(optimize.O3).Optimize(prog)
				require.NoError(t, err)
				require.NoError(t, program.Verify(prog))
			}
			vm := interp.MustNew(prog, interp.WithThreshold(threshold))
			defer vm.Close()
			if w.host != nil {
				value, err := interp.NewRegistry().Marshal(vm, w.host)
				require.NoError(t, err)
				addr, err := vm.Alloc(value)
				require.NoError(t, err)
				require.NoError(t, vm.SetGlobal(0, types.BoxRef(addr)))
			}
			require.NoError(t, vm.Run(context.Background()))
			out.sum, err = vm.Pop()
			require.NoError(t, err)
			out.live = live(vm)
			return out
		}

		for _, w := range walks {
			for name, m := range w.muts {
				t.Run(w.name+" "+name, func(t *testing.T) {
					for _, threshold := range []int{-1, 1} {
						fast := run(t, w, m.do, false, false, threshold)
						slow := run(t, w, m.do, true, false, threshold)
						optimized := run(t, w, m.do, false, true, threshold)
						require.Equal(t, fast.sum, optimized.sum, "the optimized walk yields the same values")
						require.Equal(t, fast.calls, optimized.calls, "the optimized walk takes the same path")
						require.Equal(t, fast.liveStart-fast.live, optimized.liveStart-optimized.live, "the optimized walk releases what the walk does")
						require.Len(t, optimized.refs, len(fast.refs), "the optimized walk takes the same steps")
						for at := range optimized.refs {
							require.Equal(t, fast.refs[0] == fast.refs[at], optimized.refs[0] == optimized.refs[at], "step %d keeps or replaces the handle alike", at)
						}
						require.Equal(t, types.I32(m.want), fast.sum, "the walk yields the expected sum")
						require.Equal(t, slow.sum, fast.sum, "both paths yield the same values")
						require.Equal(t, fast.liveStart-1, fast.live, "the walk leaves only its walker released")
						require.Equal(t, slow.liveStart-1, slow.live, "the generic walk leaves only its walker released")
						require.Len(t, fast.refs, len(slow.refs), "both paths take the same steps")
						if w.host != nil {
							require.Equal(t, slow.calls, fast.calls, "a host array walker takes the generic path")
							continue
						}
						require.Zero(t, fast.calls, "the fast path never runs the walker's Fn")
						require.Equal(t, len(slow.refs), slow.calls, "the generic path runs the Fn once per step")
						for at := range fast.refs {
							require.Equal(t, fast.refs[0], fast.refs[at], "step %d re-armed the handle", at)
						}
						for at := 1; at < len(slow.refs); at++ {
							require.NotEqual(t, slow.refs[at-1], slow.refs[at], "step %d took a new handle", at)
						}
					}
				})
			}
		}
	})

	t.Run("runs a walker's Fn once per step under a resume that lacks its tag", func(t *testing.T) {
		mapType := types.NewMapType(types.TypeI32(), types.TypeI32())
		calls := 0
		probe := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{unit}},
			func(vm *interp.Interpreter, params, _ []types.Boxed) (int, *types.Tag, error) {
				value, err := vm.Load(params[0].Ref())
				require.NoError(t, err)
				cont := value.(*interp.Continuation)
				body := cont.Fn
				cont.Fn = func(vm *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
					calls++
					return body(vm, params, results)
				}
				return 0, nil, nil
			})
		gen := fnOf(t, &types.FunctionType{}, nil, func(b *instr.Builder) {
			b.Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 10).Emit(instr.I32_CONST, 2).Emit(instr.I32_CONST, 20).Emit(instr.I32_CONST, 3).Emit(instr.I32_CONST, 30)
			b.Emit(instr.I32_CONST, 3).Emit(instr.MAP_NEW, 0).Emit(instr.MAP_ITER, 0)
			b.Emit(instr.DUP).Emit(instr.CONST_GET, 1).Emit(instr.CALL).Resume(nil).Emit(instr.RETURN)
		})
		code := assemble(t, func(b *instr.Builder) {
			loop, next, done := b.Label(), b.Label(), b.Label()
			b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW)
			b.Bind(loop).Resume([]uint64{0}, next).Br(done)
			b.Bind(next).Emit(instr.SWAP).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
			b.Bind(done).Emit(instr.LOCAL_GET, 0)
		})
		prog := program.New(code, program.WithTypes(mapType), program.WithTags(tagOf(types.TypeI32())), program.WithConstants(gen, probe), program.WithLocals(types.TypeI32()))
		require.NoError(t, program.Verify(prog))
		vm := interp.MustNew(prog, interp.WithThreshold(-1))
		defer vm.Close()
		require.NoError(t, vm.Run(context.Background()))
		value, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(6), value)
		require.Equal(t, 4, calls, "three elements and the end")
	})

	t.Run("propagates a walker's suspension past a resume that lacks its tag", func(t *testing.T) {
		mapType := types.NewMapType(types.TypeI32(), types.TypeI32())
		// gen walks a map under a resume with no clause, so each key goes to the module.
		gen := fnOf(t, &types.FunctionType{}, nil, func(b *instr.Builder) {
			b.Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 10).Emit(instr.I32_CONST, 2).Emit(instr.I32_CONST, 20).Emit(instr.I32_CONST, 3).Emit(instr.I32_CONST, 30)
			b.Emit(instr.I32_CONST, 3).Emit(instr.MAP_NEW, 0).Emit(instr.MAP_ITER, 0).Resume(nil).Emit(instr.RETURN)
		})
		code := assemble(t, func(b *instr.Builder) {
			loop, next, done := b.Label(), b.Label(), b.Label()
			b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW).Emit(instr.LOCAL_SET, 0)
			b.Bind(loop).Emit(instr.LOCAL_GET, 0).Resume([]uint64{0}, next).Br(done)
			b.Bind(next).Emit(instr.LOCAL_SET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(loop)
			b.Bind(done).Emit(instr.LOCAL_GET, 1)
		})
		prog := program.New(code, program.WithTypes(mapType), program.WithTags(tagOf(types.TypeI32())), program.WithConstants(gen), walker)
		require.NoError(t, program.Verify(prog))
		require.Equal(t, types.I32(6), both(t, prog))

		vm := interp.MustNew(prog, interp.WithThreshold(-1))
		defer vm.Close()
		base := live(vm)
		require.NoError(t, vm.Run(context.Background()))
		_, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, base+1, live(vm), "only the finished handle in local 0 is left")
	})

	// suspender is the C(i32) that suspends its argument with tag 0, and
	// forwarder the C(i32) whose walker over a one-element array of it does
	// under a resume without clauses; relay is the B(i32) that calls constant 0
	// with its argument: B compiles, and the suspension under its call to C
	// leaves native code, through the call or a fallback at the SUSPEND.
	suspender := fnOf(t, &types.FunctionType{Params: []types.Type{types.TypeI32()}}, nil, func(b *instr.Builder) {
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.SUSPEND, 0).Emit(instr.RETURN)
	})
	forwarder := fnOf(t, &types.FunctionType{Params: []types.Type{types.TypeI32()}}, nil, func(b *instr.Builder) {
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.ARRAY_NEW, 0).Emit(instr.ARRAY_ITER, 0).Resume(nil).Emit(instr.RETURN)
	})
	relay := fnOf(t, &types.FunctionType{Params: []types.Type{types.TypeI32()}}, nil, func(b *instr.Builder) {
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.RETURN)
	})
	// counter is a body that calls constant 1 with 0..n-1 in a loop and returns
	// n, after a suspension of 1000 when tail.
	counter := func(t *testing.T, n uint64, tail bool) *types.Function {
		return fnOf(t, &types.FunctionType{Returns: []types.Type{types.TypeI32()}}, []types.Type{types.TypeI32()}, func(b *instr.Builder) {
			loop, done := b.Label(), b.Label()
			b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, n).Emit(instr.I32_GE_S).BrIf(done)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 1).Emit(instr.CALL)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
			b.Bind(done)
			if tail {
				b.Emit(instr.I32_CONST, 1000).Emit(instr.SUSPEND, 0)
			}
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
		})
	}
	// summing is the module that resumes a continuation over constant 2 until
	// it returns and leaves the sum of what it yields and returns.
	summing := assemble(t, func(b *instr.Builder) {
		loop, next, done := b.Label(), b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 2).Emit(instr.CONT_NEW).Emit(instr.LOCAL_SET, 0)
		b.Bind(loop).Emit(instr.LOCAL_GET, 0).Resume([]uint64{0}, next).Br(done)
		b.Bind(next).Emit(instr.LOCAL_SET, 0).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD)
	})
	// settled runs prog once, threaded when ready is nil, else with the
	// threshold at one after runs until ready holds of its profiler, and
	// returns the value it leaves and the heap values live after it.
	settled := func(t *testing.T, prog *program.Program, ready func(*prof.Profiler) bool) (types.Value, int) {
		t.Helper()
		profiler := prof.New()
		threshold := 1
		if ready == nil {
			threshold = -1
		}
		vm := interp.MustNew(prog, interp.WithThreshold(threshold), interp.WithProfiler(profiler))
		defer vm.Close()
		if ready != nil {
			poll(t, func() bool {
				err := vm.Run(context.Background())
				vm.Reset()
				vm.Flush()
				return err != nil || ready(profiler)
			})
		}
		require.NoError(t, vm.Run(context.Background()))
		value, err := vm.Pop()
		require.NoError(t, err)
		return value, live(vm)
	}
	left := func(profiler *prof.Profiler) bool {
		exits := exitsOf(profiler)
		return exits["call"]+exits["deopt"] > 0
	}

	t.Run("suspends from a callee of native code to a prompt below it", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		// A body the module's threaded RESUME starts or restores in its native
		// code switches natively past relay's native call instead of leaving.
		switched := func(profiler *prof.Profiler) bool {
			exits := exitsOf(profiler)
			return exits["call"]+exits["deopt"]+exits["suspend"] > 0
		}
		for _, tt := range []struct {
			name   string
			callee *types.Function
			body   *types.Function
			want   types.I32
			ready  func(*prof.Profiler) bool
		}{
			{name: "body the threaded module starts and restores", callee: suspender, body: counter(t, 200, true), want: 199*200/2 + 1000 + 200, ready: switched},
			{name: "body entered by OSR", callee: suspender, body: counter(t, 200, false), want: 199*200/2 + 200, ready: switched},
			{name: "walker suspended in a callee", callee: forwarder, body: counter(t, 200, false), want: 199*200/2 + 200, ready: left},
		} {
			t.Run(tt.name, func(t *testing.T) {
				prog := program.New(summing, program.WithTypes(types.NewArrayType(types.TypeI32())), program.WithTags(yield),
					program.WithConstants(tt.callee, relay, tt.body), program.WithLocals(numbers, types.TypeI32()))
				require.NoError(t, program.Verify(prog))
				want, held := settled(t, prog, nil)
				require.Equal(t, tt.want, want)

				value, after := settled(t, prog, tt.ready)
				require.Equal(t, want, value)
				require.Equal(t, held, after)
			})
		}
	})

	t.Run("pins a suspension inside a host call under native code", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		host := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeI32()}},
			func(vm *interp.Interpreter, params, _ []types.Boxed) (int, *types.Tag, error) {
				fn, err := vm.Const(3)
				if err != nil {
					return 0, nil, err
				}
				// The suspension stops at the Invoke's prompt, below the guest's
				// clause, and this host refuses it.
				values := make([]types.Boxed, 2)
				n, tag, err := vm.Invoke(vm.Context(), fn, []types.Boxed{params[0]}, values)
				for _, value := range values[:n] {
					vm.Heap().Release(value)
				}
				if err == nil && tag != nil {
					err = interp.ErrUnhandledTag
				}
				return 0, nil, err
			})
		prog := program.New(summing, program.WithTags(yield), program.WithConstants(host, relay, counter(t, 200, false), suspender), program.WithLocals(numbers, types.TypeI32()))
		require.ErrorIs(t, runProgramErr(t, prog, interp.WithThreshold(-1)), interp.ErrUnhandledTag)

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		var err error
		poll(t, func() bool {
			err = vm.Run(context.Background())
			vm.Reset()
			vm.Flush()
			return nativeEntries(profiler) > 0
		})
		require.ErrorIs(t, err, interp.ErrUnhandledTag)
	})

	t.Run("returns from a continuation body entered by OSR", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		body := fnOf(t, &types.FunctionType{Returns: []types.Type{types.TypeI32()}}, []types.Type{types.TypeI32(), types.TypeI32()}, func(b *instr.Builder) {
			loop, done := b.Label(), b.Label()
			b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 500).Emit(instr.I32_GE_S).BrIf(done)
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
			b.Bind(done).Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
		})
		prog := program.New(summing, program.WithTags(yield), program.WithConstants(suspender, relay, body), program.WithLocals(numbers, types.TypeI32()))
		reference, held := settled(t, prog, nil)
		require.Equal(t, types.I32(499*500/2), reference)

		value, after := settled(t, prog, func(p *prof.Profiler) bool { return nativeEntries(p) > 0 })
		require.Equal(t, reference, value)
		require.Equal(t, held, after, "the body's return released its prompt's reference")
	})

	t.Run("a loop calling a marshaled host function stays native", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		setup := interp.MustNew(program.New(nil))
		mix, err := interp.NewRegistry().Marshal(setup, func(a, b int32) int32 { return (a*31 + b) % 1000003 })
		require.NoError(t, err)
		require.NoError(t, setup.Close())

		b := instr.NewBuilder()
		loop, done := b.Label(), b.Label()
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 64).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.LOCAL_SET, 1)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 1)
		code, err := b.Assemble()
		require.NoError(t, err)
		requireNative(t, program.New(code, program.WithConstants(mix), program.WithLocals(types.TypeI32(), types.TypeI32())))
	})

	t.Run("a served host call preserves a live float and returns mixed results", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		setup := interp.MustNew(program.New(nil))
		defer setup.Close()
		fn, err := interp.NewRegistry().Marshal(setup, func(n int32) (float64, int32) {
			return float64(n) + 0.5, n + 1
		})
		require.NoError(t, err)

		b := instr.NewBuilder()
		loop, done := b.Label(), b.Label()
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 64).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
		b.Emit(instr.LOCAL_SET, 0).Emit(instr.F64_ADD).Emit(instr.LOCAL_SET, 1)
		b.Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 1)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithConstants(fn), program.WithLocals(types.TypeI32(), types.TypeF64()))

		host := compareHost(t, prog, hostRun{})
		require.NoError(t, host.err)
		require.Equal(t, types.F64(2048), host.value)
	})

	t.Run("a host function calling a VM function that calls it back runs the same natively", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		var call func(int32) (int32, error)
		setup := interp.MustNew(program.New(nil))
		f, err := interp.NewRegistry().Marshal(setup, func(n int32) int32 {
			if n <= 0 {
				return 0
			}
			r, err := call(n - 1)
			if err != nil {
				panic(err)
			}
			return r + n
		})
		require.NoError(t, err)
		require.NoError(t, setup.Close())
		g := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL), instr.MustNew(instr.RETURN)).MustBuild()

		prog := hostLoop(t, 64, func(b *instr.Builder) { b.Emit(instr.I32_CONST, 5) }, f)
		host := compareHost(t, prog, hostRun{bind: func(vm *interp.Interpreter, _ context.CancelFunc) {
			require.NoError(t, interp.NewRegistry().Unmarshal(vm, g, &call))
		}})
		require.NoError(t, host.err)
		require.Equal(t, types.I32(64*15), host.value)
	})

	t.Run("a host function that panics runs once per call and fails the same natively", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		const failAt = 20
		calls := 0
		boom := errors.New("boom")
		fn := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			func(_ *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				calls++
				if calls == failAt {
					panic(boom)
				}
				results[0] = types.BoxI32(1)
				return 1, nil, nil
			})
		prog := hostLoop(t, 64, func(*instr.Builder) {}, fn)
		want := compareHost(t, prog, hostRun{frames: true, observe: func() []int { n := calls; calls = 0; return []int{n} }})
		require.ErrorIs(t, want.err, boom)
		require.Equal(t, []int{failAt}, want.seen)
	})

	t.Run("a host function whose parameter does not convert never runs natively", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		calls := 0
		setup := interp.MustNew(program.New(nil))
		fn, err := interp.NewRegistry().Marshal(setup, func(a int16) int32 { calls++; return int32(a) })
		require.NoError(t, err)
		require.NoError(t, setup.Close())

		prog := hostLoop(t, 64, func(b *instr.Builder) { b.Emit(instr.I32_CONST, 40000) }, fn)
		want := compareHost(t, prog, hostRun{frames: true, observe: func() []int { n := calls; calls = 0; return []int{n} }})
		require.Error(t, want.err)
		require.Equal(t, []int{0}, want.seen)
	})

	t.Run("a boxed host function taking and returning a ref runs the same natively", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		typ := &types.FunctionType{Params: []types.Type{types.TypeString()}, Returns: []types.Type{types.TypeString()}}
		fn := interp.NewHostFunction(typ, func(i *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
			v, err := i.Load(params[0].Ref())
			if err != nil {
				return 0, nil, err
			}
			addr, err := i.Alloc(types.String(string(v.(types.String)) + "x"))
			if err != nil {
				return 0, nil, err
			}
			results[0] = types.BoxRef(addr)
			return 1, nil, nil
		})
		b := instr.NewBuilder()
		loop, done := b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 1).Emit(instr.LOCAL_SET, 1)
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 64).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.LOCAL_SET, 1)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 1)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithConstants(fn, types.String("a")), program.WithLocals(types.TypeI32(), types.TypeString()))

		host := compareHost(t, prog, hostRun{})
		require.NoError(t, host.err)
		require.Equal(t, types.String("a"+strings.Repeat("x", 64)), host.value)
	})

	t.Run("a nested VM call that fails under a host function fails the same natively", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		throws := func() *types.Function {
			b := instr.NewBuilder()
			b.Emit(instr.I32_CONST, 5).Emit(instr.LOCAL_GET, 0).Emit(instr.ERROR_NEW).Emit(instr.THROW)
			code, err := b.Assemble()
			require.NoError(t, err)
			return &types.Function{
				Typ:  &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
				Code: instr.Marshal(code),
			}
		}
		spin := func() *types.Function {
			b := instr.NewBuilder()
			loop, done := b.Label(), b.Label()
			b.Bind(loop)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.I32_EQ).BrIf(done)
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_SUB).Emit(instr.LOCAL_SET, 0).Br(loop)
			b.Bind(done).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
			code, err := b.Assemble()
			require.NoError(t, err)
			return &types.Function{
				Typ:  &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
				Code: instr.Marshal(code),
			}
		}
		for _, tt := range []struct {
			name   string
			nested *types.Function
			arg    uint64
			cancel bool
		}{
			{name: "trap", nested: divFunction(), arg: 0},
			{name: "throw", nested: throws(), arg: 1},
			{name: "cancellation", nested: spin(), arg: 2000, cancel: true},
		} {
			t.Run(tt.name, func(t *testing.T) {
				var call func(int32) (int32, error)
				var cancel context.CancelFunc
				fn := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
					func(_ *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
						if tt.cancel {
							cancel()
						}
						r, err := call(params[0].I32())
						if err != nil {
							return 0, nil, err
						}
						results[0] = types.BoxI32(r)
						return 1, nil, nil
					})
				prog := hostLoop(t, 64, func(b *instr.Builder) { b.Emit(instr.I32_CONST, tt.arg) }, fn)
				want := compareHost(t, prog, hostRun{frames: !tt.cancel, bind: func(vm *interp.Interpreter, c context.CancelFunc) {
					cancel = c
					require.NoError(t, interp.NewRegistry().Unmarshal(vm, tt.nested, &call))
				}})
				if tt.cancel {
					require.ErrorIs(t, want.err, context.Canceled)
					return
				}
				require.Error(t, want.err)
			})
		}
	})

	t.Run("a host-calling loop raises the same hook events natively", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		events := 0
		fn := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			func(_ *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				results[0] = types.BoxI32(1)
				return 1, nil, nil
			})
		prog := hostLoop(t, 64, func(*instr.Builder) {}, fn)
		want := compareHost(t, prog, hostRun{
			uncompiled: true,
			observe:    func() []int { n := events; events = 0; return []int{n} },
			opts:       []interp.Option{interp.WithTick(1), interp.WithHook(func(*interp.Interpreter) error { events++; return nil })},
		})
		require.NoError(t, want.err)
		require.Positive(t, want.seen[0])
	})

	t.Run("a loop of served host calls pays for them and goes threaded", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		fn := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			func(_ *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				results[0] = types.BoxI32(1)
				return 1, nil, nil
			})
		profiler := prof.New()
		vm := interp.MustNew(hostLoop(t, 1<<12, func(*instr.Builder) {}, fn), interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()

		var served, calls float64
		poll(t, func() bool {
			require.NoError(t, vm.Run(context.Background()))
			vm.Reset()
			vm.Flush()
			total, _ := profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "call"})
			calls, served = total-served, total
			return served > 0 && calls == 0
		})
	})

	// Each iteration does sixteen arithmetic groups besides its call:
	// native time it saves outweighs the call's round trip.
	arithmeticWork := func(b *instr.Builder) {
		for j := range 16 {
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, uint64(31+j)).Emit(instr.I32_MUL).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_XOR)
			b.Emit(instr.I32_CONST, 7).Emit(instr.I32_SHR_U).Emit(instr.LOCAL_SET, 1)
		}
	}

	t.Run("a loop of served host calls stays native while its body's work pays for them", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		fn := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			func(_ *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				results[0] = types.BoxI32(1)
				return 1, nil, nil
			})
		const n = 1 << 12
		// A function's loop is entered by a call and keeps the ledger of its
		// address; the module's loop is an OSR site with its own.
		b := instr.NewBuilder()
		loop, done := b.Label(), b.Label()
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, n).Emit(instr.I32_GE_S).BrIf(done)
		arithmeticWork(b)
		b.Emit(instr.CONST_GET, 1).Emit(instr.CALL).Emit(instr.LOCAL_SET, 2)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 2).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
		code, err := b.Assemble()
		require.NoError(t, err)
		body := &types.Function{Typ: &types.FunctionType{Returns: []types.Type{types.TypeI32()}}, Locals: []types.Type{types.TypeI32(), types.TypeI32(), types.TypeI32()}, Code: instr.Marshal(code)}
		called := program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, program.WithConstants(body, fn))
		for name, prog := range map[string]*program.Program{"module loop": hostLoop(t, n, arithmeticWork, fn), "function loop": called} {
			t.Run(name, func(t *testing.T) {
				profiler := prof.New()
				vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
				defer vm.Close()

				var served float64
				run := func() float64 {
					require.NoError(t, vm.Run(context.Background()))
					vm.Reset()
					vm.Flush()
					total, _ := profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "call"})
					calls := total - served
					served = total
					return calls
				}
				poll(t, func() bool { return run() == n })
				for range 8 {
					require.Equal(t, float64(n), run())
				}
			})
		}
	})

	t.Run("a host-calling loop heavier than a tick pays a tick per tick of work", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		var calls int
		fn := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			func(_ *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				calls++
				results[0] = types.BoxI32(1)
				return 1, nil, nil
			})
		const fuel, tick = 1 << 14, 2
		profiler := prof.New()
		vm := interp.MustNew(hostLoop(t, 1<<30, arithmeticWork, fn), interp.WithThreshold(1), interp.WithProfiler(profiler), interp.WithFuel(fuel), interp.WithTick(tick))
		defer vm.Close()
		var served float64
		poll(t, func() bool {
			calls = 0
			require.ErrorIs(t, vm.Run(context.Background()), interp.ErrFuelExhausted)
			vm.Reset()
			vm.Flush()
			total, _ := profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "call"})
			native := total - served
			served = total
			return native > 0 && native == float64(calls)
		})
		// Each iteration weighs more than two work units, a tick's worth:
		// fuel/tick ticks pay for fewer than half as many iterations.
		require.Less(t, calls, fuel/tick/2)
	})

	t.Run("a host-calling loop exhausts fuel natively as threaded does", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		fn := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			func(_ *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				results[0] = types.BoxI32(1)
				return 1, nil, nil
			})
		prog := hostLoop(t, 1<<20, func(*instr.Builder) {}, fn)
		want := compareHost(t, prog, hostRun{opts: []interp.Option{interp.WithFuel(1000)}})
		require.ErrorIs(t, want.err, interp.ErrFuelExhausted)
	})

	t.Run("a host function returning an i64 runs the same natively", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		setup := interp.MustNew(program.New(nil))
		fn, err := interp.NewRegistry().Marshal(setup, func(a int32) int64 { return int64(a) << 40 })
		require.NoError(t, err)
		require.NoError(t, setup.Close())
		b := instr.NewBuilder()
		loop, done := b.Label(), b.Label()
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 64).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.I64_ADD).Emit(instr.LOCAL_SET, 1)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 1)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithConstants(fn), program.WithLocals(types.TypeI32(), types.TypeI64()))

		host := compareHost(t, prog, hostRun{uncompiled: true})
		require.NoError(t, host.err)
		require.Equal(t, types.I64(int64(63*64/2)<<40), host.value)
	})

	t.Run("a host function reads its caller's local and frame the same natively", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		var seen []int
		fn := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
			func(i *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				local, err := i.Local(0)
				if err != nil {
					return 0, nil, err
				}
				addr, ip, err := i.Frame(1)
				if err != nil {
					return 0, nil, err
				}
				seen = append(seen, int(local.I32()), addr, ip)
				results[0] = types.BoxI32(1)
				return 1, nil, nil
			})
		b := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32())
		loop, done := b.Label(), b.Label()
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 64).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
		body := b.MustBuild()
		prog := program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL)}, program.WithConstants(fn, body))

		want := compareHost(t, prog, hostRun{observe: func() []int { out := seen; seen = nil; return out }})
		require.NoError(t, want.err)
		require.Len(t, want.seen, 3*64)
	})

	t.Run("releases an uncaught exception and its payload", func(t *testing.T) {
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, 1<<60), instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.ERROR_NEW), instr.MustNew(instr.THROW),
		})
		vm := interp.MustNew(prog)
		defer vm.Close()
		live := liveOf(vm)

		err := vm.Run(context.Background())
		require.Equal(t, types.ErrorCode(7), interp.ErrorCode(err))
		require.Equal(t, live, liveOf(vm))
	})

	t.Run("LOCAL_TEE retains the ref stored into the local", func(t *testing.T) {
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.I64_CONST, 1<<60|1),
			instr.MustNew(instr.LOCAL_TEE, 0),
			instr.MustNew(instr.DROP),
		}, program.WithLocals(types.TypeI32Array()))
		i := interp.MustNew(prog)
		defer i.Close()

		require.NoError(t, i.Run(context.Background()))

		l, err := i.Local(0)
		require.NoError(t, err)
		require.Equal(t, 1, l.Ref())
		rc, err := i.RefCount(1)
		require.NoError(t, err)
		require.Equal(t, 1, rc)
	})

	t.Run("a caught trap keeps the count of a constant", func(t *testing.T) {
		wide := types.I64(1 << 60)
		consts := []types.Value{wide, types.String("s"), types.TypedArray[int64]{1}}
		ints := types.NewArrayType(types.TypeI64())
		// full holds the three constants and the null slot, so the next
		// allocation traps.
		const full = 4
		op := instr.MustNew
		get0, get1, get2 := op(instr.CONST_GET, 0), op(instr.CONST_GET, 1), op(instr.CONST_GET, 2)
		one, swap := op(instr.I64_CONST, 1), op(instr.SWAP)

		for _, tt := range []struct {
			name  string
			limit int
			want  error
			code  []instr.Instruction
		}{
			{"i64.div_s by zero", 0, interp.ErrDivideByZero, []instr.Instruction{get0, op(instr.I64_CONST, 0), op(instr.I64_DIV_S)}},
			{"i64.rem_u by zero", 0, interp.ErrDivideByZero, []instr.Instruction{get0, op(instr.I64_CONST, 0), op(instr.I64_REM_U)}},
			{"i64.add at the heap limit", full, interp.ErrHeapExhausted, []instr.Instruction{get0, get0, swap, op(instr.I64_ADD)}},
			{"i64.add_ovf_s at the heap limit", full, interp.ErrHeapExhausted, []instr.Instruction{get0, get0, swap, op(instr.I64_ADD_OVF_S)}},
			{"i64.shl at the heap limit", full, interp.ErrHeapExhausted, []instr.Instruction{get0, one, swap, swap, op(instr.I64_SHL)}},
			{"a fused i64.add at the heap limit", full, interp.ErrHeapExhausted, []instr.Instruction{get0, one, op(instr.I64_ADD)}},
			{"array.new at the heap limit", full, interp.ErrHeapExhausted, []instr.Instruction{get0, op(instr.I32_CONST, 1), op(instr.ARRAY_NEW, 0)}},
			{"array.new of a later string", 0, interp.ErrTypeMismatch, []instr.Instruction{get0, get1, op(instr.I32_CONST, 2), op(instr.ARRAY_NEW, 0)}},
			{"array.append of a later string", 0, interp.ErrTypeMismatch, []instr.Instruction{get2, get0, get1, op(instr.I32_CONST, 2), op(instr.ARRAY_APPEND)}},
			{"array.len of a string", 0, interp.ErrTypeMismatch, []instr.Instruction{get1, op(instr.ARRAY_LEN)}},
			{"string.eq of an i64", 0, interp.ErrTypeMismatch, []instr.Instruction{get1, get0, op(instr.LOCAL_SET, 0), op(instr.LOCAL_GET, 0), op(instr.STRING_EQ)}},
		} {
			b := instr.NewBuilder()
			start, end := b.Label(), b.Label()
			b.Bind(start)
			for _, inst := range tt.code {
				b.Emit(inst.Opcode(), inst.Operands()...)
			}
			b.Emit(instr.UNREACHABLE)
			b.Bind(end).Emit(instr.ERROR_CODE)
			b.Try(start, end, end, 0)
			code, err := b.Assemble()
			require.NoError(t, err, tt.name)
			prog := program.New(code, program.WithLocals(types.TypeAny()), program.WithConstants(consts...), program.WithTypes(ints), program.WithHandlers(b.Handlers()...))
			options := []interp.Option{interp.WithThreshold(-1)}
			if tt.limit > 0 {
				options = append(options, interp.WithHeapLimit(tt.limit))
			}
			vm := interp.MustNew(prog, options...)
			before := constantRefs(vm, prog)

			require.NoError(t, vm.Run(context.Background()), tt.name)

			got, err := vm.Pop()
			require.NoError(t, err, tt.name)
			require.Equal(t, types.I32(interp.ErrorCode(tt.want)), got, tt.name)
			require.Equal(t, before, constantRefs(vm, prog), tt.name)
			word, err := vm.Const(0)
			require.NoError(t, err, tt.name)
			value, err := vm.Load(word.Ref())
			require.NoError(t, err, tt.name)
			require.Equal(t, wide, value, tt.name)
			require.NoError(t, vm.Close(), tt.name)
		}
	})

	t.Run("a trap in a bridged operation leaves the heap as threaded does", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		// The loop fills a []i64 with a wide i64 and its second pass runs past
		// the end of the array.
		b := instr.NewBuilder()
		start, end, done := b.Label(), b.Label(), b.Label()
		b.Bind(start)
		b.Emit(instr.CONST_GET, 0).Emit(instr.I32_CONST, 0).Emit(instr.I64_CONST, 1<<60)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 8).Emit(instr.I32_MUL).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD)
		b.Emit(instr.ARRAY_FILL)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 2).Emit(instr.I32_LT_S).BrIf(start)
		b.Emit(instr.I32_CONST, 0).Br(done)
		b.Bind(end).Emit(instr.ERROR_CODE)
		b.Bind(done)
		b.Try(start, end, end, 0)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(types.TypedArray[int64]{0, 0}), program.WithHandlers(b.Handlers()...))

		type state struct {
			code types.Value
			refs []int
			heap int
		}
		run := func(threshold int, profiler *prof.Profiler) state {
			vm := interp.MustNew(prog, interp.WithThreshold(threshold), interp.WithQueue(0), interp.WithProfiler(profiler))
			defer vm.Close()
			require.NoError(t, vm.Run(context.Background()))
			got, err := vm.Pop()
			require.NoError(t, err)
			vm.Flush()
			return state{code: got, refs: constantRefs(vm, prog), heap: vm.HeapLen()}
		}
		profiler := prof.New()

		require.Equal(t, run(-1, prof.New()), run(1, profiler))

		bridged, _ := profiler.Metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "bridge"})
		require.Positive(t, bridged)
	})
}

func TestInterpreter_Invoke(t *testing.T) {
	inc := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).Append(
		instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)).MustBuild()
	echo := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeAny()}}).Append(
		instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.RETURN)).MustBuild()
	drop := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI32()}}).Append(
		instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN)).MustBuild()
	div := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).Append(
		instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_DIV_S), instr.MustNew(instr.RETURN)).MustBuild()
	count := func(t *testing.T, i *interp.Interpreter, addr int) int {
		t.Helper()
		n, err := i.RefCount(addr)
		require.NoError(t, err)
		return n
	}

	t.Run("takes a struct that extends the parameter type", func(t *testing.T) {
		field := types.NewStructField(types.TypeI32())
		base, extending, other := types.NewStructType(field), types.NewStructType(field, field), types.NewStructType(types.NewStructField(types.TypeF32()))
		first := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{base}, Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.STRUCT_GET), instr.MustNew(instr.RETURN)).MustBuild()
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		fn, err := i.Alloc(first)
		require.NoError(t, err)
		sub, err := i.Alloc(types.NewStruct(nil, extending, types.BoxI32(7), types.BoxI32(8)))
		require.NoError(t, err)
		unrelated, err := i.Alloc(types.NewStruct(nil, other, types.BoxF32(1)))
		require.NoError(t, err)

		results := make([]types.Boxed, 1)
		_, _, err = i.Invoke(context.Background(), types.BoxRef(fn), []types.Boxed{types.BoxRef(sub)}, results)
		require.NoError(t, err)
		require.Equal(t, types.BoxI32(7), results[0])

		_, _, err = i.Invoke(context.Background(), types.BoxRef(fn), []types.Boxed{types.BoxRef(unrelated)}, results)
		require.ErrorIs(t, err, interp.ErrTypeMismatch)
	})

	t.Run("refuses results short of the returns and releases the params", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		addr, err := i.Alloc(drop)
		require.NoError(t, err)
		live := liveOf(i)
		wide, err := i.Alloc(types.I64(1 << 60))
		require.NoError(t, err)

		_, _, err = i.Invoke(context.Background(), types.BoxRef(addr), []types.Boxed{types.BoxRef(wide)}, nil)
		require.ErrorIs(t, err, interp.ErrStackOverflow)
		require.Equal(t, live, liveOf(i))
	})

	t.Run("returns a suspension as the root prompt, making its continuation only then", func(t *testing.T) {
		yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}}
		// echo suspends 5 and returns what it is resumed with plus one.
		echo := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.SUSPEND, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)).MustBuild()
		i := interp.MustNew(program.New(nil, program.WithTags(yield)), interp.WithThreshold(-1))
		defer i.Close()
		addr, err := i.Alloc(echo)
		require.NoError(t, err)
		live := liveOf(i)

		results := make([]types.Boxed, 2)
		n, tag, err := i.Invoke(context.Background(), types.BoxRef(addr), nil, results)
		require.NoError(t, err)
		require.Same(t, yield, tag)
		require.Equal(t, 2, n)
		require.Equal(t, types.BoxI32(5), results[0])
		require.Equal(t, live+1, liveOf(i), "the suspension made the continuation")

		n, tag, err = i.Resume(context.Background(), results[1], []types.Boxed{types.BoxI32(41)}, results)
		require.NoError(t, err)
		require.Nil(t, tag)
		require.Equal(t, []types.Boxed{types.BoxI32(42)}, results[:n])
		require.Equal(t, live, liveOf(i))
	})

	t.Run("spends one tick of fuel and fails no call that ran", func(t *testing.T) {
		for fuel := uint64(1); fuel <= 3; fuel++ {
			calls := 0
			host := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeI32()}},
				func(_ *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
					calls++
					results[0] = types.BoxI32(7)
					return 1, nil, nil
				})
			i := interp.MustNew(program.New(nil, program.WithConstants(host)), interp.WithTick(1), interp.WithFuel(fuel), interp.WithThreshold(-1))
			fn, err := i.Const(0)
			require.NoError(t, err)
			results := make([]types.Boxed, 1)
			n, _, err := i.Invoke(context.Background(), fn, nil, results)
			require.NoError(t, err, "fuel %d", fuel)
			require.Equal(t, 1, n)
			require.Equal(t, 1, calls)
			for range fuel - 1 {
				_, _, err = i.Invoke(context.Background(), fn, nil, results)
				require.NoError(t, err, "fuel %d", fuel)
			}
			_, _, err = i.Invoke(context.Background(), fn, nil, results)
			require.ErrorIs(t, err, interp.ErrFuelExhausted, "fuel %d", fuel)
			require.Equal(t, int(fuel), calls)
			require.NoError(t, i.Close())
		}
	})

	t.Run("calls without allocating when nothing suspends", func(t *testing.T) {
		i := interp.MustNew(program.New(nil), interp.WithThreshold(-1))
		defer i.Close()
		addr, err := i.Alloc(inc)
		require.NoError(t, err)
		params, results := []types.Boxed{types.BoxI32(41)}, make([]types.Boxed, 1)

		allocs := testing.AllocsPerRun(100, func() {
			_, _, err = i.Invoke(context.Background(), types.BoxRef(addr), params, results)
		})
		require.NoError(t, err)
		require.Zero(t, allocs)
		require.Equal(t, types.BoxI32(42), results[0])
	})

	t.Run("releases an exception that escapes a nested call", func(t *testing.T) {
		boom := types.NewFunctionBuilder(&types.FunctionType{}).Append(
			instr.MustNew(instr.I64_CONST, 1<<60), instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.ERROR_NEW), instr.MustNew(instr.THROW)).MustBuild()
		var nested error
		host := interp.NewHostFunction(&types.FunctionType{}, func(vm *interp.Interpreter, _, _ []types.Boxed) (int, *types.Tag, error) {
			fn, err := vm.Const(0)
			if err != nil {
				return 0, nil, err
			}
			_, _, nested = vm.Invoke(vm.Context(), fn, nil, nil)
			return 0, nil, nil
		})
		vm := interp.MustNew(program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL)}, program.WithConstants(boom, host)))
		defer vm.Close()
		live := liveOf(vm)

		require.NoError(t, vm.Run(context.Background()))
		require.Equal(t, types.ErrorCode(7), interp.ErrorCode(nested))
		require.Equal(t, live, liveOf(vm))
	})

	t.Run("runs a function as the root of a Run outside Run", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		addr, err := i.Alloc(inc)
		require.NoError(t, err)

		for range 2 {
			returns := make([]types.Boxed, 1)
			_, _, err = i.Invoke(context.Background(), types.BoxRef(addr), []types.Boxed{types.BoxI32(41)}, returns)
			require.NoError(t, err)
			require.Equal(t, []types.Boxed{types.BoxI32(42)}, returns)
		}
		require.Equal(t, 1, count(t, i, addr))
	})

	t.Run("keeps an inline i64 word inline in an any parameter", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		addr, err := i.Alloc(echo)
		require.NoError(t, err)
		length := i.HeapLen()

		returns := make([]types.Boxed, 1)
		_, _, err = i.Invoke(context.Background(), types.BoxRef(addr), []types.Boxed{types.BoxI64(5)}, returns)
		require.NoError(t, err)
		require.Len(t, returns, 1)
		require.Equal(t, types.KindI64, returns[0].Kind())
		require.Equal(t, int64(5), returns[0].I64())
		require.Equal(t, length, i.HeapLen())
	})

	t.Run("runs nested inside a host function and shows the result to the guest", func(t *testing.T) {
		var before, after int
		host := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI32()}},
			func(vm *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
				before = count(t, vm, params[0].Ref())
				returns := make([]types.Boxed, 1)
				_, _, err := vm.Invoke(vm.Context(), params[0], []types.Boxed{types.BoxI32(41)}, returns)
				after = count(t, vm, params[0].Ref())
				if err != nil {
					return 0, nil, err
				}
				results[0] = returns[0]
				return 1, nil, nil
			})
		i := interp.MustNew(program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
		}, program.WithConstants(inc, host)))
		defer i.Close()

		require.NoError(t, i.Run(context.Background()))
		got, err := i.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(42), got)
		require.Equal(t, before, after)
	})

	t.Run("takes params, borrows the function, and hands the returns to the caller", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		fn, err := i.Alloc(echo)
		require.NoError(t, err)
		text, err := i.Alloc(types.String("hi"))
		require.NoError(t, err)
		_, err = i.Retain(text)
		require.NoError(t, err)

		returns := make([]types.Boxed, 1)
		_, _, err = i.Invoke(context.Background(), types.BoxRef(fn), []types.Boxed{types.BoxRef(text)}, returns)
		require.NoError(t, err)
		require.Equal(t, 1, count(t, i, fn))
		require.Equal(t, 2, count(t, i, text), "the caller's reference and the return's")
		require.Equal(t, text, returns[0].Ref())
		require.NoError(t, i.Release(text))
		require.Equal(t, 1, count(t, i, text))

		dropFn, err := i.Alloc(drop)
		require.NoError(t, err)
		_, err = i.Retain(text)
		require.NoError(t, err)
		_, _, err = i.Invoke(context.Background(), types.BoxRef(dropFn), []types.Boxed{types.BoxRef(text)}, make([]types.Boxed, 1))
		require.NoError(t, err)
		require.Equal(t, 1, count(t, i, text), "the callee's frame released the param")
	})

	t.Run("refuses a non-callable function with a type mismatch and releases params", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		note, err := i.Alloc(types.String("no"))
		require.NoError(t, err)

		for name, val := range map[string]types.Boxed{"scalar": types.BoxI32(1), "heap value": types.BoxRef(note)} {
			text, err := i.Alloc(types.String("hi"))
			require.NoError(t, err)
			_, _, err = i.Invoke(context.Background(), val, []types.Boxed{types.BoxRef(text)}, make([]types.Boxed, 1))
			require.ErrorIs(t, err, interp.ErrTypeMismatch, name)
			_, err = i.Load(text)
			require.ErrorIs(t, err, interp.ErrSegmentationFault, name)
		}
		require.Equal(t, 1, count(t, i, note))
	})

	t.Run("refuses a call during Run outside a host function as busy and releases params", func(t *testing.T) {
		var busy error
		var text, fn int
		i := interp.MustNew(program.New([]instr.Instruction{instr.MustNew(instr.NOP)}), interp.WithTick(1), interp.WithHook(func(vm *interp.Interpreter) error {
			var err error
			if text, err = vm.Alloc(types.String("hi")); err != nil {
				return err
			}
			_, _, busy = vm.Invoke(context.Background(), types.BoxRef(fn), []types.Boxed{types.BoxRef(text)}, make([]types.Boxed, 1))
			return nil
		}))
		defer i.Close()
		var err error
		fn, err = i.Alloc(drop)
		require.NoError(t, err)

		require.NoError(t, i.Run(context.Background()))
		require.ErrorIs(t, busy, interp.ErrInterpreterBusy)
		_, err = i.Load(text)
		require.ErrorIs(t, err, interp.ErrSegmentationFault)
		require.Equal(t, 1, count(t, i, fn))
	})

	t.Run("refuses a nested call when frames are exhausted and releases params", func(t *testing.T) {
		var refused error
		var text, before, after int
		host := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI32()}},
			func(vm *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
				var err error
				if text, err = vm.Alloc(types.String("hi")); err != nil {
					return 0, nil, err
				}
				before = count(t, vm, params[0].Ref())
				_, _, refused = vm.Invoke(vm.Context(), params[0], []types.Boxed{types.BoxRef(text)}, make([]types.Boxed, 1))
				after = count(t, vm, params[0].Ref())
				results[0] = types.BoxI32(1)
				return 1, nil, nil
			})
		fill := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.CALL), instr.MustNew(instr.RETURN)).MustBuild()
		i := interp.MustNew(program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
		}, program.WithConstants(fill, drop, host)), interp.WithFrame(2))
		defer i.Close()

		require.NoError(t, i.Run(context.Background()))
		require.ErrorIs(t, refused, interp.ErrFrameOverflow)
		require.Equal(t, before, after)
		_, err := i.Load(text)
		require.ErrorIs(t, err, interp.ErrSegmentationFault)
	})

	t.Run("refuses params that do not fit the callee's signature and releases them", func(t *testing.T) {
		add := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.LOCAL_GET, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)).MustBuild()
		wide := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI64()}, Returns: []types.Type{types.TypeI64()}}).Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.RETURN)).MustBuild()

		t.Run("too many at the root", func(t *testing.T) {
			i := interp.MustNew(program.New(nil))
			defer i.Close()
			fn, err := i.Alloc(inc)
			require.NoError(t, err)
			text, err := i.Alloc(types.String("hi"))
			require.NoError(t, err)

			_, _, err = i.Invoke(context.Background(), types.BoxRef(fn), []types.Boxed{types.BoxI32(1), types.BoxRef(text)}, make([]types.Boxed, 1))
			require.ErrorIs(t, err, interp.ErrTypeMismatch)
			_, err = i.Load(text)
			require.ErrorIs(t, err, interp.ErrSegmentationFault)
			require.Equal(t, 1, count(t, i, fn))
			require.Equal(t, 0, i.Len())
		})

		t.Run("too few inside a host function", func(t *testing.T) {
			var refused error
			var text int
			host := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI32()}},
				func(vm *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
					var err error
					if text, err = vm.Alloc(types.String("hi")); err != nil {
						return 0, nil, err
					}
					_, _, refused = vm.Invoke(vm.Context(), params[0], []types.Boxed{types.BoxRef(text)}, make([]types.Boxed, 1))
					results[0] = types.BoxI32(5)
					return 1, nil, nil
				})
			i := interp.MustNew(program.New([]instr.Instruction{
				instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
			}, program.WithConstants(add, host)))
			defer i.Close()

			require.NoError(t, i.Run(context.Background()))
			require.ErrorIs(t, refused, interp.ErrTypeMismatch)
			_, err := i.Load(text)
			require.ErrorIs(t, err, interp.ErrSegmentationFault)
			got, err := i.Pop()
			require.NoError(t, err)
			require.Equal(t, types.I32(5), got)
			require.Equal(t, 0, i.Len())
		})

		t.Run("a kind the declared type does not hold", func(t *testing.T) {
			i := interp.MustNew(program.New(nil))
			defer i.Close()
			fn, err := i.Alloc(wide)
			require.NoError(t, err)
			text, err := i.Alloc(types.String("hi"))
			require.NoError(t, err)

			_, _, err = i.Invoke(context.Background(), types.BoxRef(fn), []types.Boxed{types.BoxF64(1.5)}, make([]types.Boxed, 1))
			require.ErrorIs(t, err, interp.ErrTypeMismatch)
			_, _, err = i.Invoke(context.Background(), types.BoxRef(fn), []types.Boxed{types.BoxRef(text)}, make([]types.Boxed, 1))
			require.ErrorIs(t, err, interp.ErrTypeMismatch)
			_, err = i.Load(text)
			require.ErrorIs(t, err, interp.ErrSegmentationFault)
			require.Equal(t, 1, count(t, i, fn))
		})

		t.Run("a ref to a value of another type than the declared one", func(t *testing.T) {
			echo := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeString()}, Returns: []types.Type{types.TypeString()}}).Append(
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.RETURN)).MustBuild()
			i := interp.MustNew(program.New(nil))
			defer i.Close()
			fn, err := i.Alloc(echo)
			require.NoError(t, err)
			big, err := i.Alloc(types.I64(1 << 62))
			require.NoError(t, err)

			_, _, err = i.Invoke(context.Background(), types.BoxRef(fn), []types.Boxed{types.BoxRef(big)}, make([]types.Boxed, 1))
			require.ErrorIs(t, err, interp.ErrTypeMismatch)
			_, err = i.Load(big)
			require.ErrorIs(t, err, interp.ErrSegmentationFault)
			returns := make([]types.Boxed, 1)
			_, _, err = i.Invoke(context.Background(), types.BoxRef(fn), []types.Boxed{types.BoxedNull}, returns)
			require.NoError(t, err)
			require.Equal(t, []types.Boxed{types.BoxedNull}, returns)
		})

		t.Run("a wide i64 held on the heap", func(t *testing.T) {
			i := interp.MustNew(program.New(nil))
			defer i.Close()
			fn, err := i.Alloc(wide)
			require.NoError(t, err)
			big, err := i.Alloc(types.I64(1 << 62))
			require.NoError(t, err)

			returns := make([]types.Boxed, 1)
			n, _, err := i.Invoke(context.Background(), types.BoxRef(fn), []types.Boxed{types.BoxRef(big)}, returns)
			require.NoError(t, err)
			require.Equal(t, 1, n)
			require.Equal(t, types.KindRef, returns[0].Kind())
			v, err := i.Load(returns[0].Ref())
			require.NoError(t, err)
			require.Equal(t, types.I64(1<<62), v)
			require.NoError(t, i.Release(returns[0].Ref()))
		})
	})

	t.Run("returns the error Run would for a trapping callee and stays usable", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		fn, err := i.Alloc(div)
		require.NoError(t, err)
		ok, err := i.Alloc(inc)
		require.NoError(t, err)

		_, _, got := i.Invoke(context.Background(), types.BoxRef(fn), []types.Boxed{types.BoxI32(0)}, make([]types.Boxed, 1))
		require.ErrorIs(t, got, interp.ErrDivideByZero)
		require.Equal(t, 0, i.Len())

		returns := make([]types.Boxed, 1)
		_, _, err = i.Invoke(context.Background(), types.BoxRef(ok), []types.Boxed{types.BoxI32(1)}, returns)
		require.NoError(t, err)
		require.Equal(t, []types.Boxed{types.BoxI32(2)}, returns)

		want := interp.MustNew(program.New([]instr.Instruction{
			instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
		}, program.WithConstants(div)))
		defer want.Close()
		wantErr := want.Run(context.Background())
		require.ErrorIs(t, wantErr, interp.ErrDivideByZero)
		var gotTrap, wantTrap *interp.RuntimeError
		require.ErrorAs(t, got, &gotTrap)
		require.ErrorAs(t, wantErr, &wantTrap)
		require.Equal(t, wantTrap.Err.Error(), gotTrap.Err.Error())
		require.Equal(t, wantTrap.Frames[:1], gotTrap.Frames, "the callee's frame alone; the outer one is the module's")
	})

	t.Run("keeps a module try out of a root call", func(t *testing.T) {
		i := interp.MustNew(program.New([]instr.Instruction{instr.MustNew(instr.NOP), instr.MustNew(instr.RETURN), instr.MustNew(instr.DROP)},
			program.WithHandlers(instr.Handler{Start: 0, End: 1, Catch: 2})))
		defer i.Close()
		fn, err := i.Alloc(types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.THROW)).MustBuild())
		require.NoError(t, err)

		returns := make([]types.Boxed, 1)
		_, _, err = i.Invoke(context.Background(), types.BoxRef(fn), nil, returns)
		require.ErrorIs(t, err, interp.ErrUncaughtException)
		require.Equal(t, make([]types.Boxed, 1), returns)
		require.Equal(t, 0, i.Len())
	})

	t.Run("shows hooks and the profiler guest instructions only", func(t *testing.T) {
		i := interp.MustNew(program.New(nil), interp.WithTick(1), interp.WithProfiler(prof.New()), interp.WithHook(func(vm *interp.Interpreter) error {
			_, err := vm.Opcode()
			return err
		}))
		defer i.Close()
		fn, err := i.Alloc(inc)
		require.NoError(t, err)

		returns := make([]types.Boxed, 1)
		_, _, err = i.Invoke(context.Background(), types.BoxRef(fn), []types.Boxed{types.BoxI32(41)}, returns)
		require.NoError(t, err)
		require.Equal(t, []types.Boxed{types.BoxI32(42)}, returns)
	})

	t.Run("refuses a call from a finalizer as a host call and releases params", func(t *testing.T) {
		vm := interp.MustNew(program.New([]instr.Instruction{instr.MustNew(instr.REF_NULL), instr.MustNew(instr.GLOBAL_SET, 0)},
			program.WithGlobals(types.TypeAny())), interp.WithThreshold(-1))
		defer vm.Close()
		fn, err := vm.Alloc(drop)
		require.NoError(t, err)
		var text int
		closer := &writerCloser{vm: vm}
		closer.call = func() error {
			var err error
			if text, err = vm.Alloc(types.String("hi")); err != nil {
				return err
			}
			_, _, err = vm.Invoke(context.Background(), types.BoxRef(fn), []types.Boxed{types.BoxRef(text)}, make([]types.Boxed, 1))
			return err
		}
		addr, err := vm.Alloc(closer)
		require.NoError(t, err)
		require.NoError(t, vm.SetGlobal(0, types.BoxRef(addr)))

		require.NoError(t, vm.Run(context.Background()))
		require.Equal(t, 1, closer.closed)
		require.ErrorIs(t, closer.called, interp.ErrHostCall)
		_, err = vm.Load(text)
		require.ErrorIs(t, err, interp.ErrSegmentationFault)
		require.Equal(t, 1, count(t, vm, fn))
	})

	t.Run("refuses a call that does not fit the stack and releases params", func(t *testing.T) {
		i := interp.MustNew(program.New(nil), interp.WithStack(1))
		defer i.Close()
		fn, err := i.Alloc(drop)
		require.NoError(t, err)
		text, err := i.Alloc(types.String("hi"))
		require.NoError(t, err)

		_, _, err = i.Invoke(context.Background(), types.BoxRef(fn), []types.Boxed{types.BoxRef(text)}, make([]types.Boxed, 1))
		require.ErrorIs(t, err, interp.ErrStackOverflow)
		require.Equal(t, 1, count(t, i, fn))
		_, err = i.Load(text)
		require.ErrorIs(t, err, interp.ErrSegmentationFault)
		require.Equal(t, 0, i.Len())
	})

	t.Run("stops at a canceled context at the root and nested", func(t *testing.T) {
		spin := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(
			instr.MustNew(instr.NOP), instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.RETURN)).MustBuild()
		canceled, cancel := context.WithCancel(context.Background())
		cancel()

		root := interp.MustNew(program.New(nil), interp.WithTick(1))
		defer root.Close()
		addr, err := root.Alloc(spin)
		require.NoError(t, err)
		_, _, err = root.Invoke(canceled, types.BoxRef(addr), nil, make([]types.Boxed, 1))
		require.ErrorIs(t, err, context.Canceled)
		require.Equal(t, 0, root.Len())

		var nested error
		var before, after int
		host := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI32()}},
			func(vm *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
				before = vm.Len()
				_, _, nested = vm.Invoke(canceled, params[0], nil, make([]types.Boxed, 1))
				after = vm.Len()
				results[0] = types.BoxI32(1)
				return 1, nil, nil
			})
		i := interp.MustNew(program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
		}, program.WithConstants(spin, host)), interp.WithTick(1))
		defer i.Close()

		require.NoError(t, i.Run(context.Background()))
		require.ErrorIs(t, nested, context.Canceled)
		require.Equal(t, before, after)
	})

	t.Run("leaves the caller's spare capacity untouched", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		addr, err := i.Alloc(inc)
		require.NoError(t, err)
		params := []types.Boxed{types.BoxI32(1), types.BoxI32(99)}

		returns := make([]types.Boxed, 1)
		_, _, err = i.Invoke(context.Background(), types.BoxRef(addr), params[:1], returns)
		require.NoError(t, err)
		require.Equal(t, []types.Boxed{types.BoxI32(2)}, returns)
		require.Equal(t, types.BoxI32(99), params[1])
	})

	t.Run("runs a host function as the root", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		host, err := i.Alloc(interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
			func(_ *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
				results[0] = types.BoxI32(params[0].I32() + 1)
				return 1, nil, nil
			}))
		require.NoError(t, err)

		returns := make([]types.Boxed, 1)
		_, _, err = i.Invoke(context.Background(), types.BoxRef(host), []types.Boxed{types.BoxI32(41)}, returns)
		require.NoError(t, err)
		require.Equal(t, []types.Boxed{types.BoxI32(42)}, returns)
	})

	t.Run("lets a nil root context host a nested call", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()
		fn, err := i.Alloc(inc)
		require.NoError(t, err)
		host, err := i.Alloc(interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			func(vm *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				returns := make([]types.Boxed, 1)
				_, _, err = vm.Invoke(vm.Context(), types.BoxRef(fn), []types.Boxed{types.BoxI32(41)}, returns)
				if err != nil {
					return 0, nil, err
				}
				results[0] = returns[0]
				return 1, nil, nil
			}))
		require.NoError(t, err)

		returns := make([]types.Boxed, 1)
		//nolint:staticcheck // a nil context is the case under test
		_, _, err = i.Invoke(nil, types.BoxRef(host), nil, returns)
		require.NoError(t, err)
		require.Equal(t, []types.Boxed{types.BoxI32(42)}, returns)
	})

	t.Run("runs nested inside a host function called from native code", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		const n = 2000
		host := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI32()}},
			func(vm *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
				returns := make([]types.Boxed, 1)
				_, _, err := vm.Invoke(vm.Context(), params[0], []types.Boxed{types.BoxI32(1)}, returns)
				if err != nil {
					return 0, nil, err
				}
				results[0] = returns[0]
				return 1, nil, nil
			})
		b := instr.NewBuilder()
		loop, done := b.Label(), b.Label()
		b.Bind(loop)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, n).Emit(instr.I32_GE_S).BrIf(done)
		b.Emit(instr.CONST_GET, 0).Emit(instr.CONST_GET, 1).Emit(instr.CALL)
		b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
		b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
		b.Bind(done).Emit(instr.LOCAL_GET, 1)
		code, err := b.Assemble()
		require.NoError(t, err)
		profiler := prof.New()
		i := interp.MustNew(program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32()), program.WithConstants(inc, host)),
			interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer i.Close()

		poll(t, func() bool {
			i.Reset()
			require.NoError(t, i.Run(context.Background()))
			got, err := i.Pop()
			require.NoError(t, err)
			require.Equal(t, types.I32(2*n), got)
			i.Flush()
			return nativeEntries(profiler) > 0
		})
	})
}

// compareHost runs prog threaded, then at threshold 1 until a run enters native
// code (and, when it succeeds, never deoptimizes), requiring every native run's result, error, host observation, and heap
// reference counts to equal threaded's. It returns threaded's outcome.
func compareHost(t *testing.T, prog *program.Program, cfg hostRun) hostOutcome {
	t.Helper()

	once := func(vm *interp.Interpreter) hostOutcome {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		if cfg.bind != nil {
			cfg.bind(vm, cancel)
		}
		var out hostOutcome
		out.err = vm.Run(ctx)
		if out.err == nil {
			v, err := vm.Pop()
			require.NoError(t, err)
			out.value = v
		}
		if cfg.observe != nil {
			out.seen = cfg.observe()
		}
		if out.err != nil {
			// A failed generic CALL leaves its callee ref on the stack until the
			// stack is released, so compare the counts once it is.
			vm.Reset()
		}
		_, out.counts = heapOf(vm)
		return out
	}

	threaded := interp.MustNew(prog, append([]interp.Option{interp.WithThreshold(-1)}, cfg.opts...)...)
	defer threaded.Close()
	want := once(threaded)

	profiler := prof.New()
	vm := interp.MustNew(prog, append([]interp.Option{interp.WithThreshold(1), interp.WithProfiler(profiler)}, cfg.opts...)...)
	defer vm.Close()
	prior, priorDeopts, runs := 0.0, 0.0, 0
	poll(t, func() bool {
		got := once(vm)
		if want.err == nil {
			require.NoError(t, got.err)
			requireEqualValue(t, want.value, got.value)
		} else {
			require.EqualError(t, got.err, want.err.Error())
			var w, g *interp.RuntimeError
			if cfg.frames && errors.As(want.err, &w) {
				require.ErrorAs(t, got.err, &g)
				require.Equal(t, w.Frames, g.Frames)
			}
		}
		require.Equal(t, want.seen, got.seen)
		require.Equal(t, want.counts, got.counts)
		vm.Reset()
		vm.Flush()
		total, exits := nativeEntries(profiler), exitsOf(profiler)["deopt"]
		entered, deopted := total > prior, exits > priorDeopts
		prior, priorDeopts = total, exits
		runs++
		// A run that succeeds must stay native: a deopt is the call not served.
		return entered && (want.err != nil || !deopted) || cfg.uncompiled && runs >= 20
	})
	return want
}

// hostLoop returns n iterations of acc += call(args), with the callee constant
// 0, local 0 the iteration, local 1 the sum, and local 2 the latest result.
func hostLoop(t *testing.T, n int, args func(b *instr.Builder), callee types.Value) *program.Program {
	t.Helper()
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(n)).Emit(instr.I32_GE_S).BrIf(done)
	args(b)
	b.Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.LOCAL_SET, 2)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 2).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithConstants(callee), program.WithLocals(types.TypeI32(), types.TypeI32(), types.TypeI32()))
}

func TestInterpreter_Resume(t *testing.T) {
	yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}}
	contType := types.NewContinuationType(&types.FunctionType{Returns: []types.Type{types.TypeI32()}})
	// echo suspends 5 and returns what it is resumed with plus one.
	echo := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(
		instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.SUSPEND, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)).MustBuild()
	boom := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Append(
		instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.THROW)).MustBuild()
	// maker returns a fresh continuation over the function constant 0.
	maker := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{contType}}).Append(
		instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW), instr.MustNew(instr.RETURN)).MustBuild()
	// start builds a continuation over body and hands its reference to the test.
	start := func(t *testing.T, body *types.Function, opts ...func(*program.Program)) (*interp.Interpreter, types.Boxed, *types.Tag) {
		t.Helper()
		prog := program.New(nil, append(opts, program.WithTags(yield), program.WithConstants(body, maker))...)
		vm := interp.MustNew(prog, interp.WithThreshold(-1))
		t.Cleanup(func() { require.NoError(t, vm.Close()) })
		fn, err := vm.Const(1)
		require.NoError(t, err)
		returns := make([]types.Boxed, 1)
		_, _, err = vm.Invoke(context.Background(), fn, nil, returns)
		require.NoError(t, err)
		return vm, returns[0], prog.Tags[0]
	}

	t.Run("returns the values a suspend carries with the continuation, then the returns", func(t *testing.T) {
		vm, cont, tag := start(t, echo)
		base := liveOf(vm)

		values := make([]types.Boxed, 2)
		n, got, err := vm.Resume(context.Background(), cont, nil, values)
		require.NoError(t, err)
		require.Same(t, tag, got)
		require.Equal(t, []types.Boxed{types.BoxI32(5), cont}, values[:n], "the taken handle comes back as the continuation")

		next := make([]types.Boxed, 2)
		n, got, err = vm.Resume(context.Background(), values[1], []types.Boxed{types.BoxI32(41)}, next)
		require.NoError(t, err)
		require.Nil(t, got)
		require.Equal(t, []types.Boxed{types.BoxI32(42)}, next[:n])
		require.Equal(t, base-1, liveOf(vm), "the finished continuation released the handle it took")
	})

	t.Run("consumes the walker a failed step ends", func(t *testing.T) {
		tag := &types.Tag{Name: "item", Type: &types.FunctionType{Params: []types.Type{types.TypeString()}}}
		b := instr.NewBuilder()
		next, end := b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 0).Emit(instr.STRING_ITER, 0).Resume([]uint64{0}, next).Br(end)
		b.Bind(next).Emit(instr.DROP).Emit(instr.DROP)
		b.Bind(end)
		code, err := b.Assemble()
		require.NoError(t, err)
		// A heap of three values holds the null slot, the string, and the
		// walker, so the first step fails to allocate its one-rune string.
		vm := interp.MustNew(program.New(code, program.WithTags(tag), program.WithConstants(types.String("ab"))), interp.WithThreshold(-1), interp.WithHeapLimit(3))
		defer vm.Close()
		require.ErrorIs(t, vm.Run(context.Background()), interp.ErrHeapExhausted)
		cont, err := vm.Peek(0)
		require.NoError(t, err)

		_, _, err = vm.Resume(context.Background(), cont, nil, make([]types.Boxed, 2))
		require.ErrorIs(t, err, interp.ErrContinuationConsumed)
	})

	t.Run("traps a handle the continuation left behind", func(t *testing.T) {
		vm, cont, _ := start(t, echo)
		vm.Heap().Retain(cont)

		values := make([]types.Boxed, 2)
		_, _, err := vm.Resume(context.Background(), cont, nil, values)
		require.NoError(t, err)
		require.NotEqual(t, cont, values[1], "a second handle re-arms the continuation elsewhere")
		_, _, err = vm.Resume(context.Background(), cont, nil, make([]types.Boxed, 2))
		require.ErrorIs(t, err, interp.ErrContinuationConsumed)

		vm.Heap().Retain(values[1])
		_, _, err = vm.Resume(context.Background(), values[1], []types.Boxed{types.BoxI32(0)}, make([]types.Boxed, 2))
		require.NoError(t, err)
		_, _, err = vm.Resume(context.Background(), values[1], []types.Boxed{types.BoxI32(0)}, make([]types.Boxed, 2))
		require.ErrorIs(t, err, interp.ErrContinuationConsumed, "the continuation returned")
	})

	t.Run("raises the heap exhaustion of a new handle at the suspend and leaves the heap as it was", func(t *testing.T) {
		// body concatenates into a local, so the suspension's image holds a fresh string.
		body := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeString()).Append(
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.STRING_CONCAT), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.SUSPEND, 0), instr.MustNew(instr.RETURN)).MustBuild()
		prog := program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW), instr.MustNew(instr.GLOBAL_SET, 0)},
			program.WithTags(yield), program.WithConstants(body, types.String("a"), types.String("b")), program.WithGlobals(contType))
		vm := interp.MustNew(prog, interp.WithThreshold(-1), interp.WithHeapLimit(6))
		defer vm.Close()
		require.NoError(t, vm.Run(context.Background()))
		handle, err := vm.Global(0)
		require.NoError(t, err)
		fn, err := vm.Const(0)
		require.NoError(t, err)

		// The global keeps the first handle, so the suspension needs a new one, and the heap has no slot for it.
		vm.Heap().Retain(handle)
		_, _, err = vm.Resume(context.Background(), handle, nil, make([]types.Boxed, 2))
		require.ErrorIs(t, err, interp.ErrHeapExhausted)
		var rerr *interp.RuntimeError
		require.ErrorAs(t, err, &rerr)
		require.Equal(t, types.Frame{Func: fn.Ref(), IP: 14}, rerr.Frames[0], "the suspend raised it")
		_, counts := heapOf(vm)
		require.Equal(t, []int{1, 1, 1, 1, 0}, counts, "the body, both strings, and the global's handle to the ended continuation; the image's string is freed")
	})

	t.Run("steps a generator without a continuation per step", func(t *testing.T) {
		b := instr.NewBuilder()
		loop := b.Label()
		b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.SUSPEND, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
		code, err := b.Assemble()
		require.NoError(t, err)
		gen := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32()).Append(code...).MustBuild()
		vm, cont, _ := start(t, gen)

		values := make([]types.Boxed, 2)
		_, _, err = vm.Resume(context.Background(), cont, nil, values)
		require.NoError(t, err)
		heap := vm.HeapLen()
		for step := 1; step <= 100; step++ {
			n, _, err := vm.Resume(context.Background(), values[1], []types.Boxed{types.BoxI32(1)}, values)
			require.NoError(t, err)
			require.Equal(t, []types.Boxed{types.BoxI32(int32(step)), cont}, values[:n])
		}
		require.Equal(t, heap, vm.HeapLen())
	})

	t.Run("resumes into the caller's buffer without allocating", func(t *testing.T) {
		b := instr.NewBuilder()
		loop := b.Label()
		b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.SUSPEND, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
		code, err := b.Assemble()
		require.NoError(t, err)
		gen := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32()).Append(code...).MustBuild()
		vm, cont, _ := start(t, gen)
		values := make([]types.Boxed, 2)
		_, _, err = vm.Resume(context.Background(), cont, nil, values)
		require.NoError(t, err)
		params := []types.Boxed{types.BoxI32(1)}

		allocs := testing.AllocsPerRun(100, func() {
			_, _, err = vm.Resume(context.Background(), values[1], params, values)
		})
		require.NoError(t, err)
		require.Zero(t, allocs)
	})

	t.Run("refuses a continuation whose returns do not fit the results and leaves it with the caller", func(t *testing.T) {
		vm, cont, _ := start(t, echo)
		wide, err := vm.Alloc(types.I64(1 << 60))
		require.NoError(t, err)
		base := liveOf(vm)

		_, _, err = vm.Resume(context.Background(), cont, nil, nil)
		require.ErrorIs(t, err, interp.ErrStackOverflow)
		count, err := vm.RefCount(cont.Ref())
		require.NoError(t, err)
		require.Equal(t, 1, count, "the refused resume took nothing")
		results := make([]types.Boxed, 2)
		n, tag, err := vm.Resume(context.Background(), cont, nil, results)
		require.NoError(t, err, "the refused resume left it fresh")
		require.Equal(t, 2, n)
		require.NotNil(t, tag)

		_, _, err = vm.Resume(context.Background(), results[1], []types.Boxed{types.BoxRef(wide)}, results[:0])
		require.ErrorIs(t, err, interp.ErrStackOverflow)
		require.Equal(t, base-1, liveOf(vm), "the params are released as Invoke's are")
		n, tag, err = vm.Resume(context.Background(), results[1], []types.Boxed{types.BoxI32(41)}, results)
		require.NoError(t, err, "the refused resume kept the suspended continuation")
		require.Nil(t, tag)
		require.Equal(t, []types.Boxed{types.BoxI32(42)}, results[:n])
	})

	t.Run("raises a suspension that does not fit the results at the suspend and releases its values", func(t *testing.T) {
		vm, cont, _ := start(t, echo)
		base := liveOf(vm)
		vm.Heap().Retain(cont)
		fn, err := vm.Const(0)
		require.NoError(t, err)

		_, _, err = vm.Resume(context.Background(), cont, nil, make([]types.Boxed, 1))
		require.ErrorIs(t, err, interp.ErrStackOverflow)
		var rerr *interp.RuntimeError
		require.ErrorAs(t, err, &rerr)
		require.Equal(t, fn.Ref(), rerr.Frames[0].Func, "the suspend raised it")
		_, _, err = vm.Resume(context.Background(), cont, nil, make([]types.Boxed, 2))
		require.ErrorIs(t, err, interp.ErrContinuationConsumed)
		require.Equal(t, base-1, liveOf(vm), "the unwound continuation released the handle it took")
	})

	t.Run("lets the body catch a suspension that does not fit the results", func(t *testing.T) {
		b := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}})
		begin, end, catch := b.Label(), b.Label(), b.Label()
		b.Bind(begin).Emit(instr.I32_CONST, 5).Emit(instr.SUSPEND, 0)
		b.Bind(end).Emit(instr.RETURN)
		b.Bind(catch).Emit(instr.DROP).Emit(instr.I32_CONST, 9).Emit(instr.RETURN)
		b.Try(begin, end, catch, 0)
		vm, cont, _ := start(t, b.MustBuild())

		results := make([]types.Boxed, 1)
		n, tag, err := vm.Resume(context.Background(), cont, nil, results)
		require.NoError(t, err)
		require.Nil(t, tag)
		require.Equal(t, []types.Boxed{types.BoxI32(9)}, results[:n])
	})

	t.Run("rejects an operand that is not a live continuation and releases the arguments", func(t *testing.T) {
		vm, cont, _ := start(t, echo)
		base := liveOf(vm)
		wide, err := vm.Alloc(types.I64(1 << 60))
		require.NoError(t, err)

		_, _, err = vm.Resume(context.Background(), types.BoxI32(1), []types.Boxed{types.BoxRef(wide)}, make([]types.Boxed, 2))
		require.ErrorIs(t, err, interp.ErrTypeMismatch)
		_, _, err = vm.Resume(context.Background(), types.BoxRef(wide), nil, make([]types.Boxed, 2))
		require.ErrorIs(t, err, interp.ErrTypeMismatch, "the cell is not a continuation")
		require.Equal(t, base, liveOf(vm))

		blank, err := vm.Alloc(&interp.Continuation{})
		require.NoError(t, err)
		wide, err = vm.Alloc(types.I64(1 << 60))
		require.NoError(t, err)
		_, _, err = vm.Resume(context.Background(), types.BoxRef(blank), []types.Boxed{types.BoxRef(wide)}, make([]types.Boxed, 2))
		require.ErrorIs(t, err, interp.ErrTypeMismatch, "a continuation without a type")
		require.NoError(t, vm.Release(blank))
		require.Equal(t, base, liveOf(vm))

		vm.Heap().Retain(cont)
		_, _, err = vm.Resume(context.Background(), cont, []types.Boxed{types.BoxI32(1)}, make([]types.Boxed, 2))
		require.ErrorIs(t, err, interp.ErrTypeMismatch, "a fresh echo takes no arguments")
		count, err := vm.RefCount(cont.Ref())
		require.NoError(t, err)
		require.Equal(t, 1, count, "the refused resume released the handle it took")
		_, _, err = vm.Resume(context.Background(), cont, nil, make([]types.Boxed, 2))
		require.NoError(t, err, "the refused resume left it fresh")
	})

	t.Run("returns the error that escapes the body and consumes the continuation", func(t *testing.T) {
		vm, cont, _ := start(t, boom)
		base := liveOf(vm)
		vm.Heap().Retain(cont)

		_, _, err := vm.Resume(context.Background(), cont, nil, make([]types.Boxed, 2))
		require.ErrorIs(t, err, interp.ErrUncaughtException)
		_, _, err = vm.Resume(context.Background(), cont, nil, make([]types.Boxed, 2))
		require.ErrorIs(t, err, interp.ErrContinuationConsumed)
		require.Equal(t, base-1, liveOf(vm))
	})

	t.Run("resumes a continuation nested inside a host function", func(t *testing.T) {
		host := interp.NewHostFunction(&types.FunctionType{Params: []types.Type{contType}, Returns: []types.Type{types.TypeI32()}},
			func(vm *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
				vm.Heap().Retain(params[0])
				first := make([]types.Boxed, 2)
				if _, _, err := vm.Resume(vm.Context(), params[0], nil, first); err != nil {
					return 0, nil, err
				}
				last := make([]types.Boxed, 2)
				_, tag, err := vm.Resume(vm.Context(), first[1], []types.Boxed{types.BoxI32(41)}, last)
				if err != nil {
					return 0, nil, err
				}
				if tag != nil {
					return 0, nil, interp.ErrTypeMismatch
				}
				results[0] = types.BoxI32(first[0].I32() + last[0].I32())
				return 1, nil, nil
			})
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL), instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.CALL),
		}, program.WithTags(yield), program.WithConstants(echo, maker, host))
		vm := interp.MustNew(prog, interp.WithThreshold(-1))
		defer vm.Close()
		base := liveOf(vm)

		require.NoError(t, vm.Run(context.Background()))
		got, err := vm.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(47), got)
		require.Equal(t, base, liveOf(vm))
	})

	t.Run("pins the host call: a suspend inside Invoke reaches the Invoke's prompt", func(t *testing.T) {
		pinned := types.NewFunctionBuilder(&types.FunctionType{}).Append(
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.SUSPEND, 0), instr.MustNew(instr.DROP), instr.MustNew(instr.RETURN)).MustBuild()
		var got *types.Tag
		host := interp.NewHostFunction(&types.FunctionType{},
			func(vm *interp.Interpreter, _, _ []types.Boxed) (int, *types.Tag, error) {
				fn, err := vm.Const(0)
				if err != nil {
					return 0, nil, err
				}
				values := make([]types.Boxed, 2)
				n, tag, err := vm.Invoke(vm.Context(), fn, nil, values)
				got = tag
				for _, value := range values[:n] {
					vm.Heap().Release(value)
				}
				return 0, nil, err
			})
		b := instr.NewBuilder()
		handled, done := b.Label(), b.Label()
		b.Emit(instr.CONST_GET, 1).Emit(instr.CONT_NEW).Resume([]uint64{0}, handled).Br(done)
		b.Bind(handled).Emit(instr.DROP).Emit(instr.DROP)
		b.Bind(done)
		code, err := b.Assemble()
		require.NoError(t, err)
		body := types.NewFunctionBuilder(&types.FunctionType{}).Append(instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.CALL), instr.MustNew(instr.RETURN)).MustBuild()
		prog := program.New(code, program.WithTags(yield), program.WithConstants(pinned, body, host))
		vm := interp.MustNew(prog, interp.WithThreshold(-1))
		defer vm.Close()
		live := liveOf(vm)

		require.NoError(t, vm.Run(context.Background()), "the guest's clause never runs")
		require.Same(t, prog.Tags[0], got)
		require.Equal(t, live, liveOf(vm), "the host released the continuation it took")
	})

	t.Run("takes the tag of a host continuation body at the root", func(t *testing.T) {
		vm, _, _ := start(t, echo)
		answer := &types.Tag{Name: "answer", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		step := 0
		body := interp.NewContinuation(&types.FunctionType{Returns: []types.Type{types.TypeI32()}},
			func(_ *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				step++
				if step == 1 {
					results[0] = types.BoxI32(9)
					return 1, answer, nil
				}
				results[0] = types.BoxI32(10)
				return 1, nil, nil
			})
		addr, err := vm.Alloc(body)
		require.NoError(t, err)

		values := make([]types.Boxed, 2)
		n, tag, err := vm.Resume(context.Background(), types.BoxRef(addr), nil, values)
		require.NoError(t, err)
		require.Same(t, answer, tag)
		require.Equal(t, []types.Boxed{types.BoxI32(9), types.BoxRef(addr)}, values[:n])
		n, tag, err = vm.Resume(context.Background(), values[1], nil, values)
		require.NoError(t, err)
		require.Nil(t, tag)
		require.Equal(t, []types.Boxed{types.BoxI32(10)}, values[:n])
		require.False(t, vm.Heap().Alive(addr), "the finished body released the handle it took")
	})

	t.Run("starts a body only Resume runs in its native code, which suspends to the root natively", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		// The module leaves handles fresh continuations on the stack, so
		// every native entry while the host resumes them is a body's start.
		const handles = 16
		var code []instr.Instruction
		for range handles {
			code = append(code, instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW))
		}
		prog := program.New(code, program.WithTags(yield), program.WithConstants(echo))
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		metric := func(name string, labels ...prof.Label) float64 {
			vm.Flush()
			v, _ := profiler.Metric(name, labels...)
			return v
		}
		deopt := prof.Label{Key: "kind", Value: "deopt"}
		// run resumes each continuation the module made through its suspend
		// and its return, and reports the native entries and deopts they took
		// and the heap's live values left.
		run := func() (float64, float64, int) {
			vm.Reset()
			require.NoError(t, vm.Run(context.Background()))
			deopts := metric("vm_jit_exits_total", deopt)
			entries := nativeEntries(profiler)
			values := make([]types.Boxed, 2)
			for range handles {
				cont, err := vm.PopBoxed()
				require.NoError(t, err)
				n, tag, err := vm.Resume(context.Background(), cont, nil, values)
				require.NoError(t, err)
				require.Same(t, prog.Tags[0], tag)
				require.Equal(t, 2, n)
				require.Equal(t, types.BoxI32(5), values[0])
				n, tag, err = vm.Resume(context.Background(), values[1], []types.Boxed{types.BoxI32(41)}, values)
				require.NoError(t, err)
				require.Nil(t, tag)
				require.Equal(t, []types.Boxed{types.BoxI32(42)}, values[:n])
			}
			deopts = metric("vm_jit_exits_total", deopt) - deopts
			return nativeEntries(profiler) - entries, deopts, liveOf(vm)
		}
		_, _, live := run()
		// Each start, and each restore past it, enters the body's native
		// code, and the body suspends natively, not through a SUSPEND
		// fallback.
		streak(t, 3, func() bool {
			entered, deopts, after := run()
			require.Equal(t, live, after)
			return entered == 2*handles && deopts == 0
		})
	})

	t.Run("restores a suspended body in its native code, which suspends to the root natively again under a new tag without Go and allocating nothing", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		// gen suspends its running sum under yield and twin in turn and adds
		// what it is resumed with: each suspension finds the image holding the
		// other tag, which native code records itself.
		twin := &types.Tag{Name: "twin", Type: yield.Type}
		gen := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32())
		loop := gen.Label()
		gen.Bind(loop)
		for tag := range uint64(2) {
			gen.Emit(instr.LOCAL_GET, 0).Emit(instr.SUSPEND, tag).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
		}
		gen.Br(loop)
		prog := program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW)},
			program.WithTags(yield, twin), program.WithConstants(gen.MustBuild()))
		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		metric := func(name string, labels ...prof.Label) float64 {
			vm.Flush()
			v, _ := profiler.Metric(name, labels...)
			return v
		}
		require.NoError(t, vm.Run(context.Background()))
		cont, err := vm.PopBoxed()
		require.NoError(t, err)
		values, sum, args := make([]types.Boxed, 2), int32(0), []types.Boxed(nil)
		// step resumes the generator once, delivering 3 past its first
		// suspension, and reports the native entries, deopts, and Go
		// preparations of the image (ExitSuspend) it took.
		step := func() (float64, float64, float64) {
			deopts := metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "deopt"})
			prepares := metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "suspend"})
			entries := nativeEntries(profiler)
			n, tag, err := vm.Resume(context.Background(), cont, args, values)
			require.NoError(t, err)
			require.Same(t, prog.Tags[sum/3%2], tag)
			require.Equal(t, []types.Boxed{types.BoxI32(sum), values[1]}, values[:n])
			cont, args = values[1], []types.Boxed{types.BoxI32(3)}
			sum += 3
			deopts = metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "deopt"}) - deopts
			prepares = metric("vm_jit_exits_total", prof.Label{Key: "kind", Value: "suspend"}) - prepares
			return nativeEntries(profiler) - entries, deopts, prepares
		}
		// Each resume rewinds the image into the body's native code, the
		// body suspends natively, not through a SUSPEND fallback, and native
		// code records the new tag without Go.
		streak(t, 64, func() bool {
			entered, deopts, prepares := step()
			return entered == 1 && deopts == 0 && prepares == 0
		})
		// A step allocates nothing. AllocsPerRun counts every goroutine, so a
		// background compile only adds: the least of three runs is the step's
		// own cost.
		three := []types.Boxed{types.BoxI32(3)}
		resume := func() float64 {
			return testing.AllocsPerRun(100, func() {
				n, _, err := vm.Resume(context.Background(), cont, three, values)
				require.NoError(t, err)
				require.Equal(t, 2, n)
				cont = values[1]
			})
		}
		require.Zero(t, min(resume(), resume(), resume()))
	})

	t.Run("decides a native RESUME's rewind of each image as the Go entry's restore does", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		ping := &types.Tag{Name: "ping", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}}}
		other := &types.Tag{Name: "other", Type: &types.FunctionType{}}
		typ := &types.FunctionType{Returns: []types.Type{types.TypeI32()}}
		void := &types.FunctionType{}
		build := func(typ *types.FunctionType, emit func(b *instr.Builder)) *types.Function {
			b := instr.NewBuilder()
			emit(b)
			code, err := b.Assemble()
			require.NoError(t, err)
			return &types.Function{Typ: typ, Code: instr.Marshal(code)}
		}
		// Each body suspends ping, its value the step's, forever; constant 0
		// is the body a continuation starts. A decision is all for every
		// steady resume rewound natively, some for at least one declined and
		// one rewound, and none for every one declined.
		tests := []struct {
			name   string
			bodies []*types.Function
			// host is the Go entry's decision, site the native RESUME's.
			host, site string
		}{
			{
				name: "a root frame",
				bodies: []*types.Function{build(typ, func(b *instr.Builder) {
					loop := b.Label()
					b.Bind(loop).Emit(instr.I32_CONST, 1).Emit(instr.SUSPEND, 0).Br(loop)
				})},
				host: "all", site: "all",
			},
			{
				name: "a callee frame above the root",
				bodies: []*types.Function{
					build(typ, func(b *instr.Builder) {
						loop := b.Label()
						b.Bind(loop).Emit(instr.CONST_GET, 1).Emit(instr.CALL).Br(loop)
					}),
					build(void, func(b *instr.Builder) {
						b.Emit(instr.I32_CONST, 2).Emit(instr.SUSPEND, 0).Emit(instr.RETURN)
					}),
				},
				host: "all", site: "all",
			},
			{
				name: "an inner prompt whose body suspends past it",
				bodies: []*types.Function{
					// f resumes its own inner body each time it suspends
					// other to f's prompt, so a rewind that left the inner
					// prompt another handle resumes the wrong body.
					build(typ, func(b *instr.Builder) {
						start, resume, handled := b.Label(), b.Label(), b.Label()
						b.Bind(start).Emit(instr.CONST_GET, 1).Emit(instr.CONT_NEW)
						b.Bind(resume).Resume([]uint64{1}, handled).Emit(instr.DROP).Br(start)
						b.Bind(handled).Br(resume)
					}),
					func() *types.Function {
						// The inner body counts its suspensions, pinging
						// past f's prompt but every third, which f takes.
						f := build(typ, func(b *instr.Builder) {
							loop, other := b.Label(), b.Label()
							b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
							b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 3).Emit(instr.I32_REM_S).Emit(instr.I32_EQZ).BrIf(other)
							b.Emit(instr.LOCAL_GET, 0).Emit(instr.SUSPEND, 0).Br(loop)
							b.Bind(other).Emit(instr.SUSPEND, 1).Br(loop)
						})
						f.Locals = []types.Type{types.TypeI32()}
						return f
					}(),
				},
				host: "all", site: "all",
			},
			{
				name: "a frame suspended at more offsets than have rewind entries",
				bodies: []*types.Function{build(typ, func(b *instr.Builder) {
					loop := b.Label()
					b.Bind(loop)
					for k := range jit.Rewinds + 2 {
						b.Emit(instr.I32_CONST, uint64(k)).Emit(instr.SUSPEND, 0)
					}
					b.Br(loop)
				})},
				host: "some", site: "some",
			},
			{
				name: "a root that tail-calls itself",
				bodies: []*types.Function{build(typ, func(b *instr.Builder) {
					loop := b.Label()
					b.Bind(loop).Emit(instr.I32_CONST, 1).Emit(instr.SUSPEND, 0).Emit(instr.I32_CONST, 0).BrIf(loop)
					b.Emit(instr.CONST_GET, 0).Emit(instr.RETURN_CALL)
				})},
				host: "all", site: "all",
			},
			{
				name: "a root that tail-calls away and back",
				bodies: []*types.Function{
					build(typ, func(b *instr.Builder) {
						loop := b.Label()
						b.Bind(loop).Emit(instr.I32_CONST, 1).Emit(instr.SUSPEND, 0).Emit(instr.I32_CONST, 0).BrIf(loop)
						b.Emit(instr.CONST_GET, 1).Emit(instr.RETURN_CALL)
					}),
					build(typ, func(b *instr.Builder) {
						loop := b.Label()
						b.Bind(loop).Emit(instr.I32_CONST, 2).Emit(instr.SUSPEND, 0).Emit(instr.I32_CONST, 0).BrIf(loop)
						b.Emit(instr.CONST_GET, 0).Emit(instr.RETURN_CALL)
					}),
				},
				// Neither body publishes code of its own, and the RESUME
				// starts f only through it: each image is served.
				host: "none", site: "none",
			},
		}
		const steps = 200
		decision := func(rewound, declined int) string {
			switch {
			case declined == 0:
				return "all"
			case rewound == 0:
				return "none"
			default:
				return "some"
			}
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				constants := make([]types.Value, 0, len(tt.bodies)+1)
				for _, body := range tt.bodies {
					constants = append(constants, body)
				}
				// steady runs run until the compiles and what it reports hold
				// for several runs in a row, so no compile lands past it, and,
				// when want is set, until what it reports is want: a slow build
				// may not have compiled anything for the first runs.
				steady := func(profiler *prof.Profiler, want string, run func() string) string {
					var last string
					var compiled float64
					streak(t, 8, func() bool {
						got := run()
						var now float64
						for _, tier := range []string{"baseline", "optimized"} {
							v, _ := profiler.Metric("vm_jit_compiles_total", prof.Label{Key: "tier", Value: tier}, prof.Label{Key: "outcome", Value: "ok"})
							now += v
						}
						same := got == last && now == compiled && (want == "" || got == want)
						last, compiled = got, now
						return same
					})
					return last
				}
				// host resumes two bodies steps times from the host root, the
				// first twice for each time the second, so a resume of one
				// may find the other's leftovers in the native context, and
				// reports the sum of the values they suspended
				// with and the Go entry's decision over the resumes past each
				// one's first; the heap's live values must hold.
				host := func(want string, opts ...interp.Option) (int32, string) {
					prog := program.New([]instr.Instruction{
						instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW),
						instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW),
					}, program.WithTags(ping, other), program.WithConstants(constants...))
					profiler := prof.New()
					vm := interp.MustNew(prog, append(opts, interp.WithProfiler(profiler))...)
					defer vm.Close()
					var sum int32
					live := liveOf(vm)
					got := steady(profiler, want, func() string {
						vm.Reset()
						require.Equal(t, live, liveOf(vm))
						require.NoError(t, vm.Run(context.Background()))
						conts := make([]types.Boxed, 2)
						for k := len(conts) - 1; k >= 0; k-- {
							var err error
							conts[k], err = vm.PopBoxed()
							require.NoError(t, err)
						}
						values := make([]types.Boxed, 2)
						sum = 0
						var rewound, declined int
						for step := range steps {
							k := step % 3 / 2
							vm.Flush()
							entries := nativeEntries(profiler)
							n, tag, err := vm.Resume(context.Background(), conts[k], nil, values)
							require.NoError(t, err)
							require.Same(t, ping, tag)
							require.Equal(t, 2, n)
							sum += values[0].I32()
							conts[k] = values[1]
							vm.Flush()
							switch {
							case step < 3:
							case nativeEntries(profiler) > entries:
								rewound++
							default:
								declined++
							}
						}
						return decision(rewound, declined)
					})
					return sum, got
				}
				// site runs a driver whose RESUME takes the handle back
				// through its clause steps times, and reports the sum and
				// the decision of its native code's RESUMEs: threaded for a
				// run that never entered it, deopt for one that left it.
				site := func(want string, opts ...interp.Option) (int32, string) {
					b := instr.NewBuilder()
					next, pinged, done := b.Label(), b.Label(), b.Label()
					b.Emit(instr.CONST_GET, 0).Emit(instr.CONT_NEW)
					b.Bind(next).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, steps).Emit(instr.I32_GE_S).BrIf(done)
					b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
					b.Resume([]uint64{0}, pinged).Br(done)
					b.Bind(pinged).Emit(instr.SWAP).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(next)
					b.Bind(done).Emit(instr.DROP).Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
					code, err := b.Assemble()
					require.NoError(t, err)
					driver := &types.Function{Typ: typ, Locals: []types.Type{types.TypeI32(), types.TypeI32()}, Code: instr.Marshal(code)}
					prog := program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, uint64(len(constants))), instr.MustNew(instr.CALL)},
						program.WithTags(ping, other), program.WithConstants(append(slices.Clone(constants), driver)...))
					profiler := prof.New()
					vm := interp.MustNew(prog, append(opts, interp.WithProfiler(profiler))...)
					defer vm.Close()
					var sum int32
					got := steady(profiler, want, func() string {
						vm.Flush()
						entries, before := nativeEntries(profiler), exitsOf(profiler)
						require.NoError(t, vm.Run(context.Background()))
						got, err := vm.Pop()
						require.NoError(t, err)
						sum = int32(got.(types.I32))
						vm.Reset()
						vm.Flush()
						after := exitsOf(profiler)
						switch {
						case nativeEntries(profiler) == entries:
							return "threaded"
						case after["deopt"] != before["deopt"]:
							return "deopt"
						}
						// The driver, entered natively, starts the body at its
						// first RESUME and rewinds an image at each other one,
						// or serves it.
						declined := int(after["resume"] - before["resume"])
						return decision(max(steps-1-declined, 0), declined)
					})
					return sum, got
				}

				want, _ := host("", interp.WithThreshold(-1))
				got, decided := host(tt.host, interp.WithThreshold(1))
				require.Equal(t, want, got)
				require.Equal(t, tt.host, decided, "the Go entry")

				want, _ = site("", interp.WithThreshold(-1))
				got, decided = site(tt.site, interp.WithThreshold(1))
				require.Equal(t, want, got)
				require.Equal(t, tt.site, decided, "the native RESUME")
			})
		}
	})

	t.Run("stages each image's own inner handle when the Go entry rewinds two images in turn", func(t *testing.T) {
		testenv.MustHaveJIT(t)
		// Outer bodies f1, f2 each run their own inner body g1, g2 under an
		// inner prompt whose clause takes other. g counts and alternates
		// other, which f's clause resumes, and ping, which passes f's prompt
		// to the host, so every Go entry into an image [f, g] first suspends
		// other natively to the inner prompt it staged. g1 pings its count,
		// g2 1000 plus it: a handle staged from the wrong image resumes the
		// other g.
		i32 := types.TypeI32()
		ping := &types.Tag{Name: "ping", Type: &types.FunctionType{Params: []types.Type{i32}}}
		other := &types.Tag{Name: "other", Type: &types.FunctionType{}}
		typ := &types.FunctionType{Returns: []types.Type{i32}}
		build := func(emit func(b *instr.Builder), locals ...types.Type) *types.Function {
			b := instr.NewBuilder()
			emit(b)
			code, err := b.Assemble()
			require.NoError(t, err)
			return &types.Function{Typ: typ, Code: instr.Marshal(code), Locals: locals}
		}
		outer := func(g uint64) *types.Function {
			return build(func(b *instr.Builder) {
				start, resume, handled := b.Label(), b.Label(), b.Label()
				b.Bind(start).Emit(instr.CONST_GET, g).Emit(instr.CONT_NEW)
				b.Bind(resume).Resume([]uint64{1}, handled).Emit(instr.DROP).Br(start)
				b.Bind(handled).Br(resume)
			})
		}
		inner := func(offset uint64) *types.Function {
			return build(func(b *instr.Builder) {
				loop, pinging := b.Label(), b.Label()
				b.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
				b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 2).Emit(instr.I32_REM_S).Emit(instr.I32_EQZ).BrIf(pinging)
				b.Emit(instr.SUSPEND, 1).Br(loop)
				b.Bind(pinging).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, offset).Emit(instr.I32_ADD).Emit(instr.SUSPEND, 0).Br(loop)
			}, i32)
		}
		// constants: 0 f1, 1 f2, 2 g1, 3 g2
		prog := program.New([]instr.Instruction{
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW),
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CONT_NEW),
		}, program.WithTags(ping, other), program.WithConstants(outer(2), outer(3), inner(0), inner(1000)))

		// run resumes f1 and f2 in turn and hashes what they ping.
		const steps = 200
		run := func(vm *interp.Interpreter) int32 {
			vm.Reset()
			require.NoError(t, vm.Run(context.Background()))
			conts := make([]types.Boxed, 2)
			for k := len(conts) - 1; k >= 0; k-- {
				var err error
				conts[k], err = vm.PopBoxed()
				require.NoError(t, err)
			}
			values := make([]types.Boxed, 2)
			var sum int32
			for step := range steps {
				k := step % 2
				n, tag, err := vm.Resume(context.Background(), conts[k], nil, values)
				require.NoError(t, err)
				require.Same(t, ping, tag)
				require.Equal(t, 2, n)
				sum = sum*31 + values[0].I32()
				conts[k] = values[1]
			}
			vm.Reset()
			vm.Flush()
			return sum
		}
		ref := interp.MustNew(prog, interp.WithThreshold(-1))
		want := run(ref)
		ref.Close()

		profiler := prof.New()
		vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithProfiler(profiler))
		defer vm.Close()
		run(vm)
		_, counts := heapOf(vm)
		runs := 0
		poll(t, func() bool {
			require.Equal(t, want, run(vm), "run %d", runs)
			_, now := heapOf(vm)
			require.Equal(t, counts, now[:len(counts)], "run %d", runs)
			runs++
			return runs >= 20 && nativeEntries(profiler) >= 2000
		})
		// The Go entry rewinds natively with no deopt, and the inner body
		// suspends other natively to the staged handle: a staged handle
		// native code cannot use deopts or exits at each suspension.
		streak(t, 3, func() bool {
			entries, before := nativeEntries(profiler), exitsOf(profiler)
			require.Equal(t, want, run(vm))
			after := exitsOf(profiler)
			return nativeEntries(profiler) > entries && after["deopt"] == before["deopt"] && after["suspend"]-before["suspend"] < steps/4
		})
	})
}

func TestInterpreter_Throw(t *testing.T) {
	yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}}
	contType := types.NewContinuationType(&types.FunctionType{Returns: []types.Type{types.TypeI32()}})
	i32 := types.TypeI32()
	const code = types.ErrorCode(7)
	build := func(b *instr.Builder) *types.Function {
		assembled, err := b.Assemble()
		require.NoError(t, err)
		return &types.Function{Typ: &types.FunctionType{Returns: []types.Type{i32}}, Code: instr.Marshal(assembled), Handlers: b.Handlers()}
	}
	// finally suspends inside a protected range whose handler writes global 0
	// and rethrows; it returns 0 when nothing throws.
	finally := func() *types.Function {
		b := instr.NewBuilder()
		from, to, catch := b.Label(), b.Label(), b.Label()
		b.Bind(from).Emit(instr.I32_CONST, 5).Emit(instr.SUSPEND, 0).Emit(instr.DROP).Bind(to).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		b.Bind(catch).Emit(instr.DROP).Emit(instr.I32_CONST, 1).Emit(instr.GLOBAL_SET, 0).Emit(instr.I32_CONST, 2).Emit(instr.RETURN)
		b.Try(from, to, catch, 0)
		return build(b)
	}()
	// catcher catches the throw and suspends again with 9.
	catcher := func() *types.Function {
		b := instr.NewBuilder()
		from, to, catch := b.Label(), b.Label(), b.Label()
		b.Bind(from).Emit(instr.I32_CONST, 5).Emit(instr.SUSPEND, 0).Emit(instr.DROP).Bind(to).Emit(instr.I32_CONST, 0).Emit(instr.RETURN)
		b.Bind(catch).Emit(instr.DROP).Emit(instr.I32_CONST, 9).Emit(instr.SUSPEND, 0).Emit(instr.RETURN)
		b.Try(from, to, catch, 0)
		return build(b)
	}()
	// marker writes global 0 before it suspends.
	marker := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{i32}}).Append(
		instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.GLOBAL_SET, 0),
		instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.SUSPEND, 0), instr.MustNew(instr.RETURN)).MustBuild()
	maker := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{contType}}).Append(
		instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW), instr.MustNew(instr.RETURN)).MustBuild()
	// start builds a continuation over body, resumed once to its suspend when run.
	start := func(t *testing.T, body *types.Function, run bool) (*interp.Interpreter, types.Boxed) {
		t.Helper()
		prog := program.New(nil, program.WithTags(yield), program.WithGlobals(i32), program.WithConstants(body, maker))
		vm := interp.MustNew(prog, interp.WithThreshold(-1))
		t.Cleanup(func() { require.NoError(t, vm.Close()) })
		fn, err := vm.Const(1)
		require.NoError(t, err)
		returns := make([]types.Boxed, 1)
		_, _, err = vm.Invoke(context.Background(), fn, nil, returns)
		require.NoError(t, err)
		cont := returns[0]
		if run {
			values := make([]types.Boxed, 2)
			_, _, err := vm.Resume(context.Background(), cont, nil, values)
			require.NoError(t, err)
			cont = values[1]
		}
		return vm, cont
	}
	exception := func(t *testing.T, vm *interp.Interpreter) types.Boxed {
		t.Helper()
		addr, err := vm.Alloc(types.NewError(code, "boom", types.BoxedNull))
		require.NoError(t, err)
		return types.BoxRef(addr)
	}
	global := func(t *testing.T, vm *interp.Interpreter) int32 {
		t.Helper()
		value, err := vm.Global(0)
		require.NoError(t, err)
		return value.I32()
	}

	t.Run("throws at a fresh continuation or a host function's suspension without a buffer", func(t *testing.T) {
		vm, cont := start(t, finally, false)
		base := liveOf(vm)
		_, _, err := vm.Throw(context.Background(), cont, exception(t, vm), nil)
		require.Equal(t, code, interp.ErrorCode(err), "a fresh continuation ends without running")
		require.Equal(t, base-1, liveOf(vm))

		// ask suspends with a reference the throw's resumer must release.
		ask := &types.Tag{Name: "ask", Type: &types.FunctionType{Params: []types.Type{types.TypeString()}, Returns: []types.Type{i32}}}
		asking := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{i32}},
			func(vm *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				addr, err := vm.Alloc(types.String("owned"))
				if err != nil {
					return 0, nil, err
				}
				results[0] = types.BoxRef(addr)
				return 1, ask, nil
			})
		addr, err := vm.Alloc(asking)
		require.NoError(t, err)
		base = liveOf(vm)
		results := make([]types.Boxed, 2)
		n, tag, err := vm.Invoke(context.Background(), types.BoxRef(addr), nil, results)
		require.NoError(t, err)
		require.Same(t, ask, tag)
		require.Equal(t, 2, n)
		vm.Heap().Release(results[0])
		_, _, err = vm.Throw(context.Background(), results[1], exception(t, vm), nil)
		require.Equal(t, code, interp.ErrorCode(err), "the suspended host call raises at its resumer")
		require.Equal(t, base, liveOf(vm))
	})

	t.Run("raises at the suspension, runs its finally, and consumes the continuation", func(t *testing.T) {
		vm, cont := start(t, finally, true)
		vm.Heap().Retain(cont)
		exc := exception(t, vm)
		base := liveOf(vm)

		_, _, err := vm.Throw(context.Background(), cont, exc, make([]types.Boxed, 2))
		require.NoError(t, err, "the handler returns normally")
		require.Equal(t, int32(1), global(t, vm))
		_, _, err = vm.Resume(context.Background(), cont, nil, make([]types.Boxed, 2))
		require.ErrorIs(t, err, interp.ErrContinuationConsumed)
		require.Equal(t, base-2, liveOf(vm), "the exception and the finished continuation are released")
	})

	t.Run("returns the suspend a handler reaches next", func(t *testing.T) {
		vm, cont := start(t, catcher, true)
		exc := exception(t, vm)

		values := make([]types.Boxed, 2)
		n, tag, err := vm.Throw(context.Background(), cont, exc, values)
		require.NoError(t, err)
		require.Same(t, yield, tag)
		require.Equal(t, int32(9), values[0].I32())
		require.Equal(t, 2, n)
	})

	t.Run("returns the exception that escapes the body", func(t *testing.T) {
		vm, cont := start(t, marker, true)
		exc := exception(t, vm)
		base := liveOf(vm)

		_, _, err := vm.Throw(context.Background(), cont, exc, make([]types.Boxed, 2))
		require.Equal(t, code, interp.ErrorCode(err))
		require.Equal(t, base-2, liveOf(vm), "the exception and the continuation are released")
	})

	t.Run("ends a fresh continuation without running its body", func(t *testing.T) {
		vm, cont := start(t, marker, false)
		exc := exception(t, vm)

		_, _, err := vm.Throw(context.Background(), cont, exc, make([]types.Boxed, 2))
		require.Equal(t, code, interp.ErrorCode(err))
		require.Zero(t, global(t, vm))
	})

	t.Run("ends a host body without calling it again", func(t *testing.T) {
		vm, _ := start(t, marker, false)
		calls := 0
		body := interp.NewContinuation(&types.FunctionType{Returns: []types.Type{i32}},
			func(_ *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
				calls++
				results[0] = types.BoxI32(1)
				return 1, yield, nil
			})
		addr, err := vm.Alloc(body)
		require.NoError(t, err)
		values := make([]types.Boxed, 2)
		_, _, err = vm.Resume(context.Background(), types.BoxRef(addr), nil, values)
		require.NoError(t, err)
		exc := exception(t, vm)

		_, _, err = vm.Throw(context.Background(), values[1], exc, make([]types.Boxed, 2))
		require.Equal(t, code, interp.ErrorCode(err))
		require.Equal(t, 1, calls)
	})

	t.Run("rejects an operand that is not a continuation and releases the exception", func(t *testing.T) {
		vm, _ := start(t, marker, false)
		base := liveOf(vm)
		exc := exception(t, vm)

		_, _, err := vm.Throw(context.Background(), types.BoxI32(1), exc, make([]types.Boxed, 2))
		require.ErrorIs(t, err, interp.ErrTypeMismatch)
		require.Equal(t, base, liveOf(vm))
	})
}

func TestInterpreter_Breadth(t *testing.T) {
	i32 := types.TypeI32()
	for _, tt := range []struct {
		name string
		tags []*types.Tag
		want int
	}{
		{name: "no tags", want: 0},
		{name: "the widest tag's params", tags: []*types.Tag{
			{Name: "one", Type: &types.FunctionType{Params: []types.Type{i32}, Returns: []types.Type{i32, i32, i32, i32}}},
			{Name: "three", Type: &types.FunctionType{Params: []types.Type{i32, i32, i32}}},
		}, want: 3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			vm := interp.MustNew(program.New(nil, program.WithTags(tt.tags...)))
			defer vm.Close()

			require.Equal(t, tt.want, vm.Breadth())
		})
	}
}

func TestInterpreter_Context(t *testing.T) {
	var got context.Context
	prog := program.New([]instr.Instruction{instr.MustNew(instr.NOP)})
	i := interp.MustNew(prog, interp.WithTick(1), interp.WithHook(func(i *interp.Interpreter) error {
		got = i.Context()
		return nil
	}))
	defer i.Close()

	ctx := context.Background()
	require.NoError(t, i.Run(ctx))
	require.Equal(t, ctx, got)
}

func TestInterpreter_FP(t *testing.T) {
	i := paused(t, []instr.Instruction{instr.MustNew(instr.I32_CONST, 1)})
	require.Equal(t, 1, i.FP())
}

func TestInterpreter_Opcode(t *testing.T) {
	i := paused(t, []instr.Instruction{instr.MustNew(instr.I32_CONST, 1)})
	op, err := i.Opcode()
	require.NoError(t, err)
	require.Equal(t, instr.NOP, op)
}

func TestInterpreter_Func(t *testing.T) {
	i := paused(t, []instr.Instruction{instr.MustNew(instr.I32_CONST, 1)})
	require.Equal(t, 0, i.Func())
}

func TestInterpreter_IP(t *testing.T) {
	i := paused(t, []instr.Instruction{instr.MustNew(instr.I32_CONST, 1)})
	require.Equal(t, 5, i.IP())
}

func TestInterpreter_Frame(t *testing.T) {
	i := paused(t, []instr.Instruction{instr.MustNew(instr.I32_CONST, 1)})
	fn, ip, err := i.Frame(0)
	require.NoError(t, err)
	require.Equal(t, 0, fn)
	require.Equal(t, 5, ip)
}

func TestInterpreter_Const(t *testing.T) {
	i := interp.MustNew(program.New(nil, program.WithConstants(types.I32(9))))
	defer i.Close()

	v, err := i.Const(0)
	require.NoError(t, err)
	require.Equal(t, types.BoxI32(9), v)
}

func TestInterpreter_Global(t *testing.T) {
	prog := program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 4), instr.MustNew(instr.GLOBAL_SET, 0)}, program.WithGlobals(types.TypeI32()))
	i := interp.MustNew(prog)
	defer i.Close()

	require.NoError(t, i.Run(context.Background()))
	v, err := i.Global(0)
	require.NoError(t, err)
	require.Equal(t, types.BoxI32(4), v)
}

func TestInterpreter_SetGlobal(t *testing.T) {
	t.Run("sets scalar", func(t *testing.T) {
		prog := program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.GLOBAL_SET, 0)}, program.WithGlobals(types.TypeI32()))
		i := interp.MustNew(prog)
		defer i.Close()

		require.NoError(t, i.Run(context.Background()))
		require.NoError(t, i.SetGlobal(0, types.BoxI32(8)))
		v, err := i.Global(0)
		require.NoError(t, err)
		require.Equal(t, types.BoxI32(8), v)
	})

	t.Run("rejects incompatible type", func(t *testing.T) {
		prog := program.New(nil, program.WithGlobals(types.TypeI32()))
		i := interp.MustNew(prog)
		defer i.Close()

		require.ErrorIs(t, i.SetGlobal(0, types.BoxF32(1)), interp.ErrTypeMismatch)
	})

	t.Run("accepts dynamic ref value", func(t *testing.T) {
		prog := program.New(nil, program.WithGlobals(types.TypeAny()))
		i := interp.MustNew(prog)
		defer i.Close()

		require.NoError(t, i.SetGlobal(0, types.BoxI32(8)))
	})

	t.Run("accepts heap backed i64", func(t *testing.T) {
		prog := program.New(nil, program.WithGlobals(types.TypeI64()))
		i := interp.MustNew(prog)
		defer i.Close()

		require.NoError(t, i.Push(types.I64(1<<60)))
		val, err := i.PopBoxed()
		require.NoError(t, err)
		require.Equal(t, types.KindRef, val.Kind())
		require.NoError(t, i.SetGlobal(0, val))
	})

	t.Run("rejects incompatible concrete ref type", func(t *testing.T) {
		prog := program.New(nil, program.WithGlobals(types.NewArrayType(types.TypeI32())))
		i := interp.MustNew(prog)
		defer i.Close()

		matching, err := i.Alloc(types.TypedArray[int32]{1})
		require.NoError(t, err)
		require.NoError(t, i.SetGlobal(0, types.BoxRef(matching)))

		mismatching, err := i.Alloc(types.TypedArray[float32]{1})
		require.NoError(t, err)
		require.ErrorIs(t, i.SetGlobal(0, types.BoxRef(mismatching)), interp.ErrTypeMismatch)
		require.NoError(t, i.Release(mismatching))
	})

	t.Run("preserves same reference", func(t *testing.T) {
		prog := program.New(nil, program.WithGlobals(types.TypeAny()))
		i := interp.MustNew(prog)
		defer i.Close()

		addr, err := i.Alloc(types.String("value"))
		require.NoError(t, err)
		require.NoError(t, i.SetGlobal(0, types.BoxRef(addr)))
		require.NoError(t, i.SetGlobal(0, types.BoxRef(addr)))
		v, err := i.Load(addr)
		require.NoError(t, err)
		require.Equal(t, types.String("value"), v)
	})

	t.Run("rejects invalid reference", func(t *testing.T) {
		prog := program.New(nil, program.WithGlobals(types.TypeAny()))
		i := interp.MustNew(prog)
		defer i.Close()

		before, err := i.Global(0)
		require.NoError(t, err)
		require.ErrorIs(t, i.SetGlobal(0, types.BoxRef(9999)), interp.ErrSegmentationFault)
		after, err := i.Global(0)
		require.NoError(t, err)
		require.Equal(t, before, after)
	})
}

func TestInterpreter_Local(t *testing.T) {
	i := paused(t, []instr.Instruction{
		instr.MustNew(instr.I32_CONST, 6), instr.MustNew(instr.LOCAL_SET, 0),
	}, program.WithLocals(types.TypeI32()))
	v, err := i.Local(0)
	require.NoError(t, err)
	require.Equal(t, types.BoxI32(6), v)
}

func TestInterpreter_SetLocal(t *testing.T) {
	t.Run("sets scalar", func(t *testing.T) {
		i := paused(t, nil, program.WithLocals(types.TypeI32()))
		require.NoError(t, i.SetLocal(0, types.BoxI32(3)))
		v, err := i.Local(0)
		require.NoError(t, err)
		require.Equal(t, types.BoxI32(3), v)
	})

	t.Run("preserves same reference", func(t *testing.T) {
		prog := program.New(nil, program.WithLocals(types.TypeAny()))
		i := interp.MustNew(prog)
		defer i.Close()

		addr, err := i.Alloc(types.String("value"))
		require.NoError(t, err)
		require.NoError(t, i.SetLocal(0, types.BoxRef(addr)))
		require.NoError(t, i.SetLocal(0, types.BoxRef(addr)))
		v, err := i.Load(addr)
		require.NoError(t, err)
		require.Equal(t, types.String("value"), v)
	})

	t.Run("rejects a write from a host function", func(t *testing.T) {
		var got error
		hostFn := interp.NewHostFunction(&types.FunctionType{},
			func(i *interp.Interpreter, _, _ []types.Boxed) (int, *types.Tag, error) {
				got = i.SetLocal(0, types.BoxI32(9))
				return 0, nil, nil
			})
		i := paused(t, []instr.Instruction{
			instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.LOCAL_SET, 0),
			instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
		}, program.WithLocals(types.TypeI32()), program.WithConstants(hostFn))
		require.ErrorIs(t, got, interp.ErrHostCall)
		v, err := i.Local(0)
		require.NoError(t, err)
		require.Equal(t, types.BoxI32(1), v)
		require.NoError(t, i.SetLocal(0, types.BoxI32(3)))
	})

	t.Run("rejects invalid reference", func(t *testing.T) {
		prog := program.New(nil, program.WithLocals(types.TypeAny()))
		i := interp.MustNew(prog)
		defer i.Close()

		before, err := i.Local(0)
		require.NoError(t, err)
		require.ErrorIs(t, i.SetLocal(0, types.BoxRef(9999)), interp.ErrSegmentationFault)
		after, err := i.Local(0)
		require.NoError(t, err)
		require.Equal(t, before, after)
	})
}

func TestInterpreter_Load(t *testing.T) {
	i := interp.MustNew(program.New(nil))
	defer i.Close()

	addr, err := i.Alloc(types.I32(5))
	require.NoError(t, err)
	v, err := i.Load(addr)
	require.NoError(t, err)
	require.Equal(t, types.I32(5), v)

	t.Run("a host holding a counted reference mutates a container through its methods", func(t *testing.T) {
		for _, c := range hostContainers() {
			i := interp.MustNew(program.New(nil))
			child, err := i.Alloc(types.String("x"))
			require.NoError(t, err, c.name)
			value := c.build(nil, types.BoxRef(child))
			addr, err := i.Alloc(value)
			require.NoError(t, err, c.name)

			loaded, err := i.Load(addr)
			require.NoError(t, err, c.name)
			c.drop(loaded)
			_, err = i.RefCount(child)
			require.ErrorIs(t, err, interp.ErrSegmentationFault, c.name)
			require.NoError(t, i.Release(addr), c.name)
			require.NoError(t, i.Close(), c.name)
		}
	})
}

func TestInterpreter_Store(t *testing.T) {
	t.Run("finalizes replaced value", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		old := &trackedValue{}
		addr, err := i.Alloc(old)
		require.NoError(t, err)
		next := &trackedValue{}
		require.NoError(t, i.Store(addr, next))
		require.Equal(t, 1, old.closed)
		v, err := i.Load(addr)
		require.NoError(t, err)
		require.Same(t, next, v)
	})

	t.Run("releases replaced child", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		child, err := i.Alloc(types.String("child"))
		require.NoError(t, err)
		_, err = i.Retain(child)
		require.NoError(t, err)
		parent := &trackedValue{refs: []types.Ref{types.Ref(child)}}
		addr, err := i.Alloc(parent)
		require.NoError(t, err)
		require.NoError(t, i.Release(child))
		require.NoError(t, i.Store(addr, &trackedValue{}))
		_, err = i.Load(child)
		require.ErrorIs(t, err, interp.ErrSegmentationFault)
	})

	t.Run("ignores same-address ref", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		value := &trackedValue{}
		addr, err := i.Alloc(value)
		require.NoError(t, err)
		for _, ref := range []types.Value{types.BoxRef(addr), types.Ref(addr)} {
			require.NoError(t, i.Store(addr, ref))
			require.Equal(t, 0, value.closed)
			v, err := i.Load(addr)
			require.NoError(t, err)
			require.Same(t, value, v)
		}
	})

	t.Run("ignores identical value", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		value := &trackedValue{}
		addr, err := i.Alloc(value)
		require.NoError(t, err)
		loaded, err := i.Load(addr)
		require.NoError(t, err)
		require.NoError(t, i.Store(addr, loaded))
		require.Equal(t, 0, value.closed)
	})

	t.Run("rejects different-address ref", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		source := &trackedValue{}
		sourceAddr, err := i.Alloc(source)
		require.NoError(t, err)
		targetAddr, err := i.Alloc(types.TypedArray[int32]{5})
		require.NoError(t, err)

		for _, ref := range []types.Value{types.BoxRef(sourceAddr), types.Ref(sourceAddr)} {
			require.ErrorIs(t, i.Store(targetAddr, ref), interp.ErrTypeMismatch)
			require.Equal(t, 0, source.closed)
			v, err := i.Load(targetAddr)
			require.NoError(t, err)
			require.Equal(t, types.TypedArray[int32]{5}, v)
		}
	})

	t.Run("rejects owned pointer", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		source := &trackedValue{}
		_, err := i.Alloc(source)
		require.NoError(t, err)
		targetAddr, err := i.Alloc(types.TypedArray[int32]{5})
		require.NoError(t, err)

		require.ErrorIs(t, i.Store(targetAddr, source), interp.ErrTypeMismatch)
		require.Equal(t, 0, source.closed)
		v, err := i.Load(targetAddr)
		require.NoError(t, err)
		require.Equal(t, types.TypedArray[int32]{5}, v)
	})

	t.Run("rejects invalid ref", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		addr, err := i.Alloc(types.TypedArray[int32]{5})
		require.NoError(t, err)
		for _, ref := range []types.Value{types.Ref(9999), types.BoxRef(9999)} {
			require.ErrorIs(t, i.Store(addr, ref), interp.ErrSegmentationFault)
			v, err := i.Load(addr)
			require.NoError(t, err)
			require.Equal(t, types.TypedArray[int32]{5}, v)
		}
	})

	t.Run("rejects representation change", func(t *testing.T) {
		structU := types.NewStructType(types.NewStructField(types.TypeI32()))
		structT := types.NewStructType(types.NewStructField(types.TypeF64()))
		cases := []struct {
			name string
			old  types.Value
			val  types.Value
		}{
			{"struct to string", types.NewStruct(nil, structU, types.BoxI32(1)), types.String("s")},
			{"struct T to struct U", types.NewStruct(nil, structU, types.BoxI32(1)), types.NewStruct(nil, structT, types.BoxF64(1))},
			{"i32 array to f64 array", types.TypedArray[int32]{1}, types.TypedArray[float64]{1}},
			{"map type to map type", types.NewMap(nil, types.NewMapType(types.TypeString(), types.TypeI32()), 0), types.NewMap(nil, types.NewMapType(types.TypeString(), types.TypeF64()), 0)},
			{"string to scalar", types.String("s"), types.I32(1)},
			{"array to string", types.TypedArray[int32]{1}, types.String("s")},
			{"string is immutable", types.String("a"), types.String("b")},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				i := interp.MustNew(program.New(nil))
				defer i.Close()

				addr, err := i.Alloc(tc.old)
				require.NoError(t, err)
				require.ErrorIs(t, i.Store(addr, tc.val), interp.ErrTypeMismatch)
				v, err := i.Load(addr)
				require.NoError(t, err)
				require.Equal(t, tc.old, v)
			})
		}
	})

	t.Run("stores same representation", func(t *testing.T) {
		typ := types.NewStructType(types.NewStructField(types.TypeI32()))
		mapTyp := types.NewMapType(types.TypeString(), types.TypeI32())
		cases := []struct {
			name string
			old  types.Value
			val  types.Value
		}{
			{"struct", types.NewStruct(nil, typ, types.BoxI32(1)), types.NewStruct(nil, typ, types.BoxI32(2))},
			{"array", types.TypedArray[int32]{1}, types.TypedArray[int32]{2, 3}},
			{"map", types.NewMap(nil, mapTyp, 0), types.NewMap(nil, mapTyp, 0)},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				i := interp.MustNew(program.New(nil))
				defer i.Close()

				addr, err := i.Alloc(tc.old)
				require.NoError(t, err)
				require.NoError(t, i.Store(addr, tc.val))
				v, err := i.Load(addr)
				require.NoError(t, err)
				require.Equal(t, tc.val, v)
			})
		}
	})

	t.Run("rejects a scalar cell", func(t *testing.T) {
		cases := []struct {
			name string
			old  types.Value
			val  types.Value
		}{
			{"i32 cell same kind", types.I32(5), types.BoxI32(9)},
			{"i32 cell other kind", types.I32(5), types.F64(1.5)},
			{"wide i64 cell", types.I64(math.MaxInt64), types.BoxI64(1)},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				i := interp.MustNew(program.New(nil))
				defer i.Close()

				addr, err := i.Alloc(tc.old)
				require.NoError(t, err)
				require.ErrorIs(t, i.Store(addr, tc.val), interp.ErrTypeMismatch)
				v, err := i.Load(addr)
				require.NoError(t, err)
				require.Equal(t, tc.old, v)
			})
		}
	})

	t.Run("adopts an unbound container", func(t *testing.T) {
		for _, c := range hostContainers() {
			i := interp.MustNew(program.New(nil))
			addr, err := i.Alloc(c.build(i.Heap(), types.BoxedNull))
			require.NoError(t, err, c.name)
			child, err := i.Alloc(types.String("x"))
			require.NoError(t, err, c.name)

			value := c.build(nil, types.BoxRef(child))
			require.NoError(t, i.Store(addr, value), c.name)
			c.drop(value)
			_, err = i.RefCount(child)
			require.ErrorIs(t, err, interp.ErrSegmentationFault, c.name)
			require.NoError(t, i.Close(), c.name)
		}
	})

	t.Run("rejects a container bound to another heap and leaves the slot unchanged", func(t *testing.T) {
		for _, c := range hostContainers() {
			i, other := interp.MustNew(program.New(nil)), interp.MustNew(program.New(nil))
			old := c.build(i.Heap(), types.BoxedNull)
			addr, err := i.Alloc(old)
			require.NoError(t, err, c.name)
			nulls, err := i.RefCount(0)
			require.NoError(t, err, c.name)

			require.ErrorIs(t, i.Store(addr, c.build(other.Heap(), types.BoxedNull)), interp.ErrTypeMismatch, c.name)
			loaded, err := i.Load(addr)
			require.NoError(t, err, c.name)
			require.Same(t, old, loaded, c.name)
			count, err := i.RefCount(0)
			require.NoError(t, err, c.name)
			require.Equal(t, nulls, count, c.name)
			require.NoError(t, i.Close(), c.name)
			require.NoError(t, other.Close(), c.name)
		}
	})
}

func TestInterpreter_Alloc(t *testing.T) {
	t.Run("allocates value", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		addr, err := i.Alloc(types.String("hi"))
		require.NoError(t, err)
		v, err := i.Load(addr)
		require.NoError(t, err)
		require.Equal(t, types.String("hi"), v)
	})

	t.Run("copies boxed reference ownership", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		addr, err := i.Alloc(types.String("hi"))
		require.NoError(t, err)
		copyAddr, err := i.Alloc(types.BoxRef(addr))
		require.NoError(t, err)
		require.Equal(t, addr, copyAddr)
		require.NoError(t, i.Release(addr))
		v, err := i.Load(copyAddr)
		require.NoError(t, err)
		require.Equal(t, types.String("hi"), v)
		require.NoError(t, i.Release(copyAddr))
	})

	t.Run("copies reference ownership", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		addr, err := i.Alloc(types.String("hi"))
		require.NoError(t, err)
		copyAddr, err := i.Alloc(types.Ref(addr))
		require.NoError(t, err)
		require.Equal(t, addr, copyAddr)
		require.NoError(t, i.Release(addr))
		v, err := i.Load(copyAddr)
		require.NoError(t, err)
		require.Equal(t, types.String("hi"), v)
		require.NoError(t, i.Release(copyAddr))
	})

	t.Run("rejects owned pointer", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		value := &trackedValue{}
		addr, err := i.Alloc(value)
		require.NoError(t, err)
		_, err = i.Alloc(value)
		require.ErrorIs(t, err, interp.ErrTypeMismatch)
		loaded, err := i.Load(addr)
		require.NoError(t, err)
		require.Same(t, value, loaded)
		require.Equal(t, 0, value.closed)
	})

	t.Run("rejects pointer read back out of the heap", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		addr, err := i.Alloc(&trackedValue{})
		require.NoError(t, err)
		for range 4 * heapRunway {
			_, err := i.Alloc(&trackedValue{})
			require.NoError(t, err)
		}

		loaded, err := i.Load(addr)
		require.NoError(t, err)
		_, err = i.Alloc(loaded)
		require.ErrorIs(t, err, interp.ErrTypeMismatch)
	})

	t.Run("accepts pointer whose slot was released", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		value := &trackedValue{}
		addr, err := i.Alloc(value)
		require.NoError(t, err)
		require.NoError(t, i.Release(addr))

		reused, err := i.Alloc(value)
		require.NoError(t, err)
		require.NotEqual(t, 0, reused)
	})

	t.Run("adopts an unbound container", func(t *testing.T) {
		for _, c := range hostContainers() {
			i := interp.MustNew(program.New(nil))
			child, err := i.Alloc(types.String("x"))
			require.NoError(t, err, c.name)

			value := c.build(nil, types.BoxRef(child))
			addr, err := i.Alloc(value)
			require.NoError(t, err, c.name)
			c.drop(value)
			_, err = i.RefCount(child)
			require.ErrorIs(t, err, interp.ErrSegmentationFault, c.name)
			require.NoError(t, i.Release(addr), c.name)
			require.NoError(t, i.Close(), c.name)
		}
	})

	t.Run("rejects a container bound to another heap", func(t *testing.T) {
		for _, c := range hostContainers() {
			i, other := interp.MustNew(program.New(nil)), interp.MustNew(program.New(nil))
			value := c.build(other.Heap(), types.BoxedNull)
			length := i.HeapLen()
			nulls, err := i.RefCount(0)
			require.NoError(t, err, c.name)

			_, err = i.Alloc(value)
			require.ErrorIs(t, err, interp.ErrTypeMismatch, c.name)
			require.Equal(t, length, i.HeapLen(), c.name)
			count, err := i.RefCount(0)
			require.NoError(t, err, c.name)
			require.Equal(t, nulls, count, c.name)

			_, err = other.Alloc(value)
			require.NoError(t, err, c.name)
			require.NoError(t, i.Close(), c.name)
			require.NoError(t, other.Close(), c.name)
		}
	})
}

func TestInterpreter_Retain(t *testing.T) {
	i := interp.MustNew(program.New(nil))
	defer i.Close()

	addr, err := i.Alloc(types.String("hi"))
	require.NoError(t, err)
	v, err := i.Retain(addr)
	require.NoError(t, err)
	require.Equal(t, types.String("hi"), v)
	require.NoError(t, i.Release(addr))
	require.NoError(t, i.Release(addr))
}

func TestInterpreter_Release(t *testing.T) {
	i := interp.MustNew(program.New(nil))
	defer i.Close()

	addr, err := i.Alloc(types.String("hi"))
	require.NoError(t, err)
	require.NoError(t, i.Release(addr))
	_, err = i.Load(addr)
	require.ErrorIs(t, err, interp.ErrSegmentationFault)
}

func TestInterpreter_RefCount(t *testing.T) {
	t.Run("counts a fresh allocation", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		addr, err := i.Alloc(types.String("hi"))
		require.NoError(t, err)
		count, err := i.RefCount(addr)
		require.NoError(t, err)
		require.Equal(t, 1, count)
	})

	t.Run("tracks retain and release", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		addr, err := i.Alloc(types.String("hi"))
		require.NoError(t, err)
		_, err = i.Retain(addr)
		require.NoError(t, err)
		count, err := i.RefCount(addr)
		require.NoError(t, err)
		require.Equal(t, 2, count)

		require.NoError(t, i.Release(addr))
		count, err = i.RefCount(addr)
		require.NoError(t, err)
		require.Equal(t, 1, count)
	})

	t.Run("balances a map constant whose key repeats", func(t *testing.T) {
		b := program.NewBuilder()
		b.ConstGet(&types.MapLiteral{
			Typ:    types.NewMapType(types.TypeString(), types.TypeString()),
			Keys:   []types.Value{types.String("a"), types.String("b"), types.String("a")},
			Values: []types.Value{types.String("x"), types.String("z"), types.String("y")},
		})
		i := interp.MustNew(b.MustBuild())
		defer i.Close()

		live := map[string]int{}
		for addr := 1; addr < i.HeapLen(); addr++ {
			count, err := i.RefCount(addr)
			if err != nil {
				continue
			}
			v, err := i.Load(addr)
			require.NoError(t, err)
			if text, ok := v.(types.String); ok {
				live[string(text)] = count
			}
		}
		require.Equal(t, map[string]int{"a": 1, "b": 1, "z": 1, "y": 1}, live, "the replaced value is freed")
	})

	t.Run("rejects a dead address", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		addr, err := i.Alloc(types.String("hi"))
		require.NoError(t, err)
		require.NoError(t, i.Release(addr))

		_, err = i.RefCount(addr)
		require.ErrorIs(t, err, interp.ErrSegmentationFault)
	})
}

func TestInterpreter_Copy(t *testing.T) {
	i32 := types.TypeI32()
	yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{i32}, Returns: []types.Type{i32}}}
	item := &types.Tag{Name: "item", Type: &types.FunctionType{Params: []types.Type{types.TypeString()}}}
	contType := types.NewContinuationType(&types.FunctionType{Returns: []types.Type{i32}})
	closureType := &types.FunctionType{Returns: []types.Type{i32}}
	// answer returns 42; echo suspends 5; adder returns its capture plus one.
	answer := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{i32}}).Append(
		instr.MustNew(instr.I32_CONST, 42), instr.MustNew(instr.RETURN)).MustBuild()
	echo := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{i32}}).Append(
		instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.SUSPEND, 0), instr.MustNew(instr.RETURN)).MustBuild()
	adder := types.NewFunctionBuilder(closureType).Captures(i32).Append(
		instr.MustNew(instr.UPVAL_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)).MustBuild()
	// makeCont returns a fresh continuation over answer; makeClosure a closure
	// of adder over 7.
	makeCont := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{contType}}).Append(
		instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW), instr.MustNew(instr.RETURN)).MustBuild()
	makeClosure := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{closureType}}).Append(
		instr.MustNew(instr.I32_CONST, 7), instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.CLOSURE_NEW), instr.MustNew(instr.RETURN)).MustBuild()
	// makeEcho returns a fresh continuation over echo; makeHost one over a host
	// function that returns 4.
	makeEcho := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{contType}}).Append(
		instr.MustNew(instr.CONST_GET, 5), instr.MustNew(instr.CONT_NEW), instr.MustNew(instr.RETURN)).MustBuild()
	hostFour := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{i32}}, func(_ *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
		results[0] = types.BoxI32(4)
		return 1, nil, nil
	})
	makeHost := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{contType}}).Append(
		instr.MustNew(instr.CONST_GET, 7), instr.MustNew(instr.CONT_NEW), instr.MustNew(instr.RETURN)).MustBuild()
	// pair returns two interpreters of one pool; the module code leaves a
	// walker over a string on src's stack.
	pair := func(t *testing.T, opts ...interp.Option) (src, dst *interp.Interpreter) {
		t.Helper()
		code := []instr.Instruction{instr.MustNew(instr.CONST_GET, 4), instr.MustNew(instr.STRING_ITER, 1)}
		prog := program.New(code, program.WithTags(yield, item), program.WithConstants(answer, makeCont, adder, makeClosure, types.String("ab"), echo, makeEcho, hostFour, makeHost))
		pool, err := interp.NewPool(prog, 2, append(opts, interp.WithThreshold(-1))...)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, pool.Close()) })
		src, err = pool.Get(context.Background())
		require.NoError(t, err)
		require.NoError(t, src.Run(context.Background()))
		dst, err = pool.Get(context.Background())
		require.NoError(t, err)
		return src, dst
	}
	call := func(t *testing.T, vm *interp.Interpreter, idx int) types.Boxed {
		t.Helper()
		fn, err := vm.Const(idx)
		require.NoError(t, err)
		returns := make([]types.Boxed, 1)
		_, _, err = vm.Invoke(context.Background(), fn, nil, returns)
		require.NoError(t, err)
		return returns[0]
	}
	alloc := func(t *testing.T, vm *interp.Interpreter, val types.Value) types.Boxed {
		t.Helper()
		addr, err := vm.Alloc(val)
		require.NoError(t, err)
		return types.BoxRef(addr)
	}
	load := func(t *testing.T, vm *interp.Interpreter, w types.Boxed) types.Value {
		t.Helper()
		val, err := vm.Load(w.Ref())
		require.NoError(t, err)
		return val
	}
	anyArray := types.NewArrayType(types.TypeAny())

	t.Run("returns a scalar and null as they are", func(t *testing.T) {
		src, dst := pair(t)

		for _, w := range []types.Boxed{types.BoxI32(5), types.BoxF64(1.5), types.BoxedNull} {
			got, err := dst.Copy(src, w)
			require.NoError(t, err)
			require.Equal(t, w, got)
		}
	})

	t.Run("copies a string, a wide i64, and a typed array", func(t *testing.T) {
		src, dst := pair(t)

		for _, val := range []types.Value{types.String("hi"), types.I64(1 << 60), types.TypedArray[int32]{1, 2, 3}} {
			got, err := dst.Copy(src, alloc(t, src, val))
			require.NoError(t, err)
			require.Equal(t, val, load(t, dst, got))
		}
	})

	t.Run("shares a string, a host value, and a function as the identical Go value", func(t *testing.T) {
		src, dst := pair(t)
		str := types.String("shared")
		plain := &plainValue{n: 3}
		fn := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{i32}}).Append(
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.RETURN)).MustBuild()

		got, err := dst.Copy(src, alloc(t, src, str))
		require.NoError(t, err)
		require.Same(t, unsafe.StringData(string(str)), unsafe.StringData(string(load(t, dst, got).(types.String))))

		for _, val := range []types.Value{plain, fn} {
			from := alloc(t, src, val)
			got, err = dst.Copy(src, from)
			require.NoError(t, err)
			require.Same(t, val, load(t, dst, got))
			count, err := dst.RefCount(got.Ref())
			require.NoError(t, err)
			require.Equal(t, 1, count)
		}
	})

	t.Run("copies a host value that is not comparable though the target holds one at the same address", func(t *testing.T) {
		src, dst := pair(t)
		from, held := alloc(t, src, blob("a")), alloc(t, dst, blob("b"))
		for from.Ref() < held.Ref() {
			from = alloc(t, src, blob("a"))
		}
		for held.Ref() < from.Ref() {
			held = alloc(t, dst, blob("b"))
		}

		got, err := dst.Copy(src, from)
		require.NoError(t, err)
		require.Equal(t, blob("a"), load(t, dst, got))
	})

	t.Run("copies a typed array apart from its source", func(t *testing.T) {
		src, dst := pair(t)
		from := alloc(t, src, types.TypedArray[int32]{1, 2, 3})

		got, err := dst.Copy(src, from)
		require.NoError(t, err)
		load(t, dst, got).(types.TypedArray[int32])[0] = 9
		require.Equal(t, types.TypedArray[int32]{1, 2, 3}, load(t, src, from))
	})

	t.Run("copies a struct with a reference field apart from its source", func(t *testing.T) {
		src, dst := pair(t)
		typ := types.NewStructType(types.NewStructField(i32), types.NewStructField(types.TypeString()))
		from := alloc(t, src, types.NewStruct(src.Heap(), typ, types.BoxI32(5), alloc(t, src, types.String("hi"))))

		got, err := dst.Copy(src, from)
		require.NoError(t, err)
		s := load(t, dst, got).(*types.Struct)
		require.Equal(t, types.BoxI32(5), s.Field(0))
		require.Equal(t, types.String("hi"), load(t, dst, s.Field(1)))
		s.SetField(0, types.BoxI32(9))
		require.Equal(t, types.BoxI32(5), load(t, src, from).(*types.Struct).Field(0))
	})

	t.Run("copies a map in insertion order", func(t *testing.T) {
		src, dst := pair(t)
		m := types.NewMap(src.Heap(), types.NewMapType(types.TypeString(), i32), 3)
		for k, key := range []string{"b", "a", "c"} {
			m.Store(alloc(t, src, types.String(key)), types.BoxI32(int32(k)))
		}
		from := alloc(t, src, m)

		got, err := dst.Copy(src, from)
		require.NoError(t, err)
		var keys []types.Value
		load(t, dst, got).(*types.Map).Range(func(key, value types.Boxed) bool {
			keys = append(keys, load(t, dst, key))
			return true
		})
		require.Equal(t, []types.Value{types.String("b"), types.String("a"), types.String("c")}, keys)
	})

	t.Run("keeps a shared value shared and a cycle a cycle", func(t *testing.T) {
		src, dst := pair(t)
		typ := types.NewStructType(types.NewStructField(i32))
		shared := alloc(t, src, types.NewStruct(src.Heap(), typ, types.BoxI32(1)))
		a := types.NewArray(src.Heap(), anyArray, 2)
		a.SetIndex(0, shared)
		_, err := src.Retain(shared.Ref())
		require.NoError(t, err)
		a.SetIndex(1, shared)
		from := alloc(t, src, a)

		got, err := dst.Copy(src, from)
		require.NoError(t, err)
		b := load(t, dst, got).(*types.Array)
		require.Equal(t, b.Index(0), b.Index(1))
		count, err := dst.RefCount(b.Index(0).Ref())
		require.NoError(t, err)
		require.Equal(t, 2, count)

		loop := types.NewArray(src.Heap(), anyArray, 1)
		self := alloc(t, src, loop)
		_, err = src.Retain(self.Ref())
		require.NoError(t, err)
		loop.SetIndex(0, self)
		got, err = dst.Copy(src, self)
		require.NoError(t, err)
		c := load(t, dst, got).(*types.Array)
		require.Equal(t, got, c.Index(0))
	})

	t.Run("copies a closure over a constant function", func(t *testing.T) {
		src, dst := pair(t)
		from := call(t, src, 3)

		got, err := dst.Copy(src, from)
		require.NoError(t, err)
		cl := load(t, dst, got).(*types.Closure)
		want, err := dst.Const(2)
		require.NoError(t, err)
		require.Equal(t, want.Ref(), int(cl.Fn), "the closure names the constant of dst")
		returns := make([]types.Boxed, 1)
		_, _, err = dst.Invoke(context.Background(), got, nil, returns)
		require.NoError(t, err)
		require.Equal(t, []types.Boxed{types.BoxI32(8)}, returns)
	})

	t.Run("copies a fresh continuation that dst resumes", func(t *testing.T) {
		src, dst := pair(t)
		from := call(t, src, 1)

		got, err := dst.Copy(src, from)
		require.NoError(t, err)
		returns := make([]types.Boxed, 2)
		n, tag, err := dst.Resume(context.Background(), got, nil, returns)
		require.NoError(t, err)
		require.Nil(t, tag)
		require.Equal(t, []types.Boxed{types.BoxI32(42)}, returns[:n])
		_, tag, err = src.Resume(context.Background(), from, nil, make([]types.Boxed, 2))
		require.NoError(t, err)
		require.Nil(t, tag, "the source continuation is not consumed")
	})

	t.Run("copies a guest continuation over a host function and shares the host function", func(t *testing.T) {
		src, dst := pair(t)
		from := call(t, src, 8)

		got, err := dst.Copy(src, from)
		require.NoError(t, err)
		returns := make([]types.Boxed, 2)
		n, tag, err := dst.Resume(context.Background(), got, nil, returns)
		require.NoError(t, err)
		require.Nil(t, tag)
		require.Equal(t, []types.Boxed{types.BoxI32(4)}, returns[:n])
	})

	t.Run("copies a function a host allocated", func(t *testing.T) {
		src, dst := pair(t)
		fn := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{i32}}).Append(
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.RETURN)).MustBuild()
		host := interp.NewHostFunction(&types.FunctionType{Returns: []types.Type{i32}}, func(_ *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
			results[0] = types.BoxI32(4)
			return 1, nil, nil
		})

		for k, val := range []types.Value{fn, host} {
			got, err := dst.Copy(src, alloc(t, src, val))
			require.NoError(t, err)
			returns := make([]types.Boxed, 1)
			_, _, err = dst.Invoke(context.Background(), got, nil, returns)
			require.NoError(t, err)
			require.Equal(t, []types.Boxed{types.BoxI32(int32(3 + k))}, returns)
		}
	})

	t.Run("copies within one heap to an independent value", func(t *testing.T) {
		src, _ := pair(t)
		a := types.NewArray(src.Heap(), anyArray, 1)
		a.SetIndex(0, alloc(t, src, types.String("hi")))
		from := alloc(t, src, a)

		got, err := src.Copy(src, from)
		require.NoError(t, err)
		require.NotEqual(t, from, got)
		b := load(t, src, got).(*types.Array)
		b.SetIndex(0, types.BoxedNull)
		require.Equal(t, types.String("hi"), load(t, src, a.Index(0)))
	})

	t.Run("rejects what cannot be copied and keeps nothing", func(t *testing.T) {
		src, dst := pair(t)
		walker, err := src.PopBoxed()
		require.NoError(t, err)
		consumed := call(t, src, 1)
		_, _, err = src.Resume(context.Background(), consumed, nil, make([]types.Boxed, 2))
		require.NoError(t, err)
		values := make([]types.Boxed, 2)
		_, tag, err := src.Resume(context.Background(), call(t, src, 6), nil, values)
		require.NoError(t, err)
		require.Equal(t, yield, tag)
		suspended := values[1]
		running, err := src.Alloc(interp.NewContinuation(&types.FunctionType{Returns: []types.Type{i32}}, idle))
		require.NoError(t, err)
		sealed := types.NewArray(src.Heap(), anyArray, 2)
		sealed.SetIndex(0, alloc(t, src, types.String("ok")))
		sealed.SetIndex(1, alloc(t, src, &traceOnly{}))
		base := liveOf(dst)

		for name, from := range map[string]types.Boxed{
			"walker":    walker,
			"consumed":  consumed,
			"suspended": suspended,
			"body":      types.BoxRef(running),
			"error":     alloc(t, src, types.NewError(1, "no", types.BoxedNull)),
			"closer":    alloc(t, src, &trackedValue{}),
			"traceable": alloc(t, src, &traceOnly{}),
			"container": alloc(t, src, sealed),
		} {
			_, err := dst.Copy(src, from)
			require.ErrorIs(t, err, interp.ErrTypeMismatch, name)
			require.Equal(t, base, liveOf(dst), name)
		}
	})

	t.Run("rejects an interpreter of another snapshot though neither has constants", func(t *testing.T) {
		pools := make([]*interp.Interpreter, 2)
		for k := range pools {
			pool, err := interp.NewPool(program.New(nil), 1)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, pool.Close()) })
			pools[k], err = pool.Get(context.Background())
			require.NoError(t, err)
		}
		fn := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{i32}}).Append(
			instr.MustNew(instr.I32_CONST, 3), instr.MustNew(instr.RETURN)).MustBuild()
		from := alloc(t, pools[0], fn)

		_, err := pools[1].Copy(pools[0], from)
		require.ErrorIs(t, err, interp.ErrTypeMismatch)
		_, err = pools[0].Copy(pools[0], from)
		require.NoError(t, err)
	})

	t.Run("releases the copied key of a map entry whose value cannot be copied", func(t *testing.T) {
		src, dst := pair(t)
		m := types.NewMap(src.Heap(), types.NewMapType(types.TypeString(), types.TypeAny()), 1)
		m.Store(alloc(t, src, types.String("k")), alloc(t, src, types.NewError(1, "no", types.BoxedNull)))
		from := alloc(t, src, m)
		base := liveOf(dst)

		_, err := dst.Copy(src, from)
		require.ErrorIs(t, err, interp.ErrTypeMismatch)
		require.Equal(t, base, liveOf(dst))
	})

	t.Run("rejects an interpreter of another program", func(t *testing.T) {
		src, _ := pair(t)
		other := interp.MustNew(program.New(nil))
		defer other.Close()

		_, err := other.Copy(src, alloc(t, src, types.String("hi")))
		require.ErrorIs(t, err, interp.ErrTypeMismatch)
	})

	t.Run("fails with the heap limit and leaks nothing", func(t *testing.T) {
		src, dst := pair(t, interp.WithHeapLimit(256))
		a := types.NewArray(src.Heap(), anyArray, 8)
		for k := range 8 {
			a.SetIndex(k, alloc(t, src, types.String("hi")))
		}
		self := alloc(t, src, a)
		_, err := src.Retain(self.Ref())
		require.NoError(t, err)
		a.SetIndex(0, self)

		for range 1000 {
			got, err := dst.Copy(src, self)
			require.NoError(t, err)
			require.NoError(t, dst.Release(got.Ref()))
		}

		big := types.NewArray(src.Heap(), anyArray, 100)
		for k := range 100 {
			big.SetIndex(k, alloc(t, src, types.I64(int64(1<<60+k))))
		}
		huge := alloc(t, src, big)
		first, err := dst.Copy(src, huge)
		require.NoError(t, err)
		held := liveOf(dst)
		_, err = dst.Copy(src, huge)
		require.NoError(t, err)
		_, err = dst.Copy(src, huge)
		require.ErrorIs(t, err, interp.ErrHeapExhausted)
		require.NoError(t, dst.Release(first.Ref()))
		require.Equal(t, held, liveOf(dst), "a failed copy keeps nothing, and the released copy is gone")
	})
}

func TestInterpreter_HeapLen(t *testing.T) {
	t.Run("grows to cover a new allocation", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		before := i.HeapLen()
		addr, err := i.Alloc(types.String("hi"))
		require.NoError(t, err)
		require.GreaterOrEqual(t, i.HeapLen(), before)
		require.Less(t, addr, i.HeapLen())
	})

	t.Run("bounds a scan over live addresses", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		first, err := i.Alloc(types.String("one"))
		require.NoError(t, err)
		second, err := i.Alloc(types.String("two"))
		require.NoError(t, err)

		live := map[int]int{}
		for addr := 1; addr < i.HeapLen(); addr++ {
			count, rcErr := i.RefCount(addr)
			if rcErr != nil {
				continue
			}
			live[addr] = count
		}
		require.Equal(t, map[int]int{first: 1, second: 1}, live)
	})

	t.Run("keeps a released slot in range until it is reused", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		addr, err := i.Alloc(types.String("hi"))
		require.NoError(t, err)
		require.NoError(t, i.Release(addr))

		require.Less(t, addr, i.HeapLen())
		_, err = i.RefCount(addr)
		require.ErrorIs(t, err, interp.ErrSegmentationFault)
	})
}

func TestInterpreter_Pool(t *testing.T) {
	t.Run("is nil for an interpreter New built", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		require.Nil(t, i.Pool())
	})

	t.Run("is the pool that lent the interpreter, before and after a Put", func(t *testing.T) {
		pool, err := interp.NewPool(program.New(nil), 1)
		require.NoError(t, err)
		defer pool.Close()

		i, err := pool.Get(context.Background())
		require.NoError(t, err)
		require.Same(t, pool, i.Pool())
		pool.Put(i)
		again, err := pool.Get(context.Background())
		require.NoError(t, err)
		require.Same(t, i, again)
		require.Same(t, pool, again.Pool())
		pool.Put(again)
	})
}

func TestInterpreter_Heap(t *testing.T) {
	t.Run("returns the heap the interpreter allocates in", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		heap := i.Heap()

		addr, err := i.Alloc(types.String("hi"))
		require.NoError(t, err)
		require.Same(t, heap, i.Heap())
		require.Equal(t, types.String("hi"), i.Heap().At(addr))
		require.Equal(t, i.HeapLen(), i.Heap().Len())
	})
}

func TestInterpreter_Push(t *testing.T) {
	t.Run("pushes scalar", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		require.NoError(t, i.Push(types.I32(4)))
		require.Equal(t, 1, i.Len())
	})

	t.Run("rejects owned pointer", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		value := &trackedValue{}
		_, err := i.Alloc(value)
		require.NoError(t, err)
		require.ErrorIs(t, i.Push(value), interp.ErrTypeMismatch)
		require.Equal(t, 0, i.Len())
		require.Equal(t, 0, value.closed)
	})

	t.Run("adopts an unbound container", func(t *testing.T) {
		for _, c := range hostContainers() {
			i := interp.MustNew(program.New(nil))
			child, err := i.Alloc(types.String("x"))
			require.NoError(t, err, c.name)

			value := c.build(nil, types.BoxRef(child))
			require.NoError(t, i.Push(value), c.name)
			c.drop(value)
			_, err = i.RefCount(child)
			require.ErrorIs(t, err, interp.ErrSegmentationFault, c.name)
			require.NoError(t, i.Close(), c.name)
		}
	})

	t.Run("rejects a container bound to another heap", func(t *testing.T) {
		for _, c := range hostContainers() {
			i, other := interp.MustNew(program.New(nil)), interp.MustNew(program.New(nil))
			value := c.build(other.Heap(), types.BoxedNull)
			length := i.HeapLen()
			nulls, err := i.RefCount(0)
			require.NoError(t, err, c.name)

			require.ErrorIs(t, i.Push(value), interp.ErrTypeMismatch, c.name)
			require.Equal(t, 0, i.Len(), c.name)
			require.Equal(t, length, i.HeapLen(), c.name)
			count, err := i.RefCount(0)
			require.NoError(t, err, c.name)
			require.Equal(t, nulls, count, c.name)
			require.NoError(t, i.Close(), c.name)
			require.NoError(t, other.Close(), c.name)
		}
	})
}

func TestInterpreter_Pop(t *testing.T) {
	t.Run("scalar", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		require.NoError(t, i.Push(types.I32(4)))
		value, err := i.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(4), value)
	})

	t.Run("reference value releases its heap ownership", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		require.NoError(t, i.Push(types.String("value")))
		boxed, err := i.Peek(0)
		require.NoError(t, err)
		value, err := i.Pop()
		require.NoError(t, err)
		require.Equal(t, types.String("value"), value)
		_, err = i.Load(boxed.Ref())
		require.ErrorIs(t, err, interp.ErrSegmentationFault)
	})

	t.Run("returns a struct that later allocations do not reuse", func(t *testing.T) {
		record := types.NewStructType(types.NewStructField(types.TypeI32()))
		build := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{record}}).Append(
			instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.STRUCT_NEW, 0), instr.MustNew(instr.RETURN)).MustBuild()
		i := interp.MustNew(program.New(nil, program.WithTypes(record), program.WithConstants(build)))
		defer i.Close()
		fn, err := i.Const(0)
		require.NoError(t, err)
		pop := func(n int32) *types.Struct {
			returns := make([]types.Boxed, 1)
			_, _, err = i.Invoke(context.Background(), fn, []types.Boxed{types.BoxI32(n)}, returns)
			require.NoError(t, err)
			require.NoError(t, i.Push(returns[0]))
			value, err := i.Pop()
			require.NoError(t, err)
			return value.(*types.Struct)
		}

		first := pop(7)
		second := pop(9)
		require.NotSame(t, first, second)
		require.Equal(t, types.BoxI32(7), first.Field(0))
	})

	t.Run("stack underflow", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		_, err := i.Pop()
		require.ErrorIs(t, err, interp.ErrStackUnderflow)
	})
}

func TestInterpreter_PopBoxed(t *testing.T) {
	t.Run("scalar f64 returns raw box without allocation", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		require.NoError(t, i.Push(types.F64(3.5)))
		v, err := i.PopBoxed()
		require.NoError(t, err)
		require.Equal(t, types.KindF64, v.Kind())
		require.Equal(t, 3.5, v.F64())
		require.Equal(t, 0, i.Len())
	})

	t.Run("ref kind transfers the reference to the caller", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		require.NoError(t, i.Push(types.String("hello")))
		v, err := i.PopBoxed()
		require.NoError(t, err)
		require.Equal(t, types.KindRef, v.Kind())
		require.Equal(t, 0, i.Len())

		val, err := i.Load(v.Ref())
		require.NoError(t, err)
		require.Equal(t, types.String("hello"), val)
		require.NoError(t, i.Release(v.Ref()))
	})

	t.Run("stack underflow", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		_, err := i.PopBoxed()
		require.ErrorIs(t, err, interp.ErrStackUnderflow)
	})
}

func TestInterpreter_Peek(t *testing.T) {
	t.Run("leaves value on stack", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		require.NoError(t, i.Push(types.I32(4)))
		value, err := i.Peek(0)
		require.NoError(t, err)
		require.Equal(t, types.BoxI32(4), value)
		require.Equal(t, 1, i.Len())
	})

	t.Run("keeps reference owned by stack", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		require.NoError(t, i.Push(types.String("value")))
		value, err := i.Peek(0)
		require.NoError(t, err)
		loaded, err := i.Load(value.Ref())
		require.NoError(t, err)
		require.Equal(t, types.String("value"), loaded)
		require.Equal(t, 1, i.Len())
	})

	t.Run("invalid depth", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		_, err := i.Peek(0)
		require.ErrorIs(t, err, interp.ErrStackUnderflow)
	})
}

func TestInterpreter_Len(t *testing.T) {
	i := interp.MustNew(program.New(nil))
	defer i.Close()

	require.Equal(t, 0, i.Len())
	require.NoError(t, i.Push(types.I32(1)))
	require.Equal(t, 1, i.Len())
}

func TestInterpreter_Flush(t *testing.T) {
	t.Run("publishes pending samples to the profiler", func(t *testing.T) {
		profiler := prof.New()
		i := interp.MustNew(program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1)}), interp.WithProfiler(profiler), interp.WithTick(1))
		defer i.Close()
		require.NoError(t, i.Run(context.Background()))

		i.Flush()
		samples, ok := profiler.Metric("vm_samples_total")
		require.True(t, ok)
		require.Equal(t, float64(1), samples)
	})

	t.Run("does nothing without a profiler", func(t *testing.T) {
		i := interp.MustNew(program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 1)}), interp.WithTick(1))
		defer i.Close()
		require.NoError(t, i.Run(context.Background()))

		require.NotPanics(t, i.Flush)
	})
}

func TestInterpreter_Reset(t *testing.T) {
	t.Run("clears pushed values", func(t *testing.T) {
		i := interp.MustNew(program.New(nil))
		defer i.Close()

		require.NoError(t, i.Push(types.I32(1)))
		i.Reset()
		require.Equal(t, 0, i.Len())
	})

	t.Run("restarts module after unpopped result", func(t *testing.T) {
		prog := program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 7)})
		i := interp.MustNew(prog)
		defer i.Close()

		for range 64 {
			require.NoError(t, i.Run(context.Background()))
			require.Equal(t, 1, i.Len())
			i.Reset()
			require.Equal(t, 1, i.FP())
			fn, ip, err := i.Frame(0)
			require.NoError(t, err)
			require.Equal(t, 0, fn)
			require.Equal(t, 0, ip)
		}
		require.NoError(t, i.Run(context.Background()))
		v, err := i.Pop()
		require.NoError(t, err)
		require.Equal(t, types.I32(7), v)
	})

	t.Run("restores declared-kind zero globals", func(t *testing.T) {
		prog := program.New(nil, program.WithGlobals(types.TypeI32(), types.TypeAny()))
		i := interp.MustNew(prog)
		defer i.Close()

		require.NoError(t, i.SetGlobal(0, types.BoxI32(9)))
		i.Reset()

		g, err := i.Global(0)
		require.NoError(t, err)
		require.Equal(t, types.BoxI32(0), g)
		g, err = i.Global(1)
		require.NoError(t, err)
		require.Equal(t, types.BoxedNull, g)
	})

	t.Run("restores heap baseline after reset", func(t *testing.T) {
		prog := program.New(nil, program.WithConstants(types.Ref(42)))
		i := interp.MustNew(prog)
		defer i.Close()

		require.NoError(t, i.Push(types.String("temporary")))
		boxed, err := i.Peek(0)
		require.NoError(t, err)
		addr := boxed.Ref()

		i.Reset()
		require.Equal(t, 0, i.Len())

		reused, err := i.Alloc(types.String("temporary"))
		require.NoError(t, err)
		require.Equal(t, addr, reused)
	})

	t.Run("restores mutable constants to their initial contents", func(t *testing.T) {
		prog := refArrayProgram(1)
		i := interp.MustNew(prog, interp.WithThreshold(-1))
		defer i.Close()

		constant, err := i.Const(3)
		require.NoError(t, err)
		array := func() *types.Array {
			value, err := i.Load(constant.Ref())
			require.NoError(t, err)
			return value.(*types.Array)
		}

		require.NoError(t, i.Run(context.Background()))
		first, _, err := popString(i)
		require.NoError(t, err)
		require.NotEqual(t, types.BoxedNull, array().Index(0))

		i.Reset()
		after, err := i.Const(3)
		require.NoError(t, err)
		require.Equal(t, constant, after)
		require.Equal(t, []types.Boxed{types.BoxedNull, types.BoxedNull}, words(array()))

		require.NoError(t, i.Run(context.Background()))
		second, _, err := popString(i)
		require.NoError(t, err)
		require.Equal(t, first, second)
	})

	t.Run("gives each interpreter its own mutable constants", func(t *testing.T) {
		prog := refArrayProgram(1)
		original := prog.Constants[3].(*types.Array)
		a := interp.MustNew(prog, interp.WithThreshold(-1))
		defer a.Close()
		b := interp.MustNew(prog, interp.WithThreshold(-1))
		defer b.Close()

		require.NoError(t, a.Run(context.Background()))

		constant, err := b.Const(3)
		require.NoError(t, err)
		value, err := b.Load(constant.Ref())
		require.NoError(t, err)
		require.NotSame(t, original, value)
		require.Equal(t, []types.Boxed{types.BoxedNull, types.BoxedNull}, words(value.(*types.Array)))
		require.Equal(t, []types.Boxed{types.BoxedNull, types.BoxedNull}, words(original))
	})

	t.Run("finalizes and clears dynamic values", func(t *testing.T) {
		i := interp.MustNew(program.New(nil), interp.WithHeap(4))

		value := &trackedValue{}
		addr, err := i.Alloc(value)
		require.NoError(t, err)
		count, err := i.RefCount(addr)
		require.NoError(t, err)
		require.Equal(t, 1, count)

		i.Reset()
		require.Equal(t, 1, value.closed)

		_, err = i.RefCount(addr)
		require.ErrorIs(t, err, interp.ErrSegmentationFault)

		require.NoError(t, i.Close())
		require.Equal(t, 1, value.closed)
	})

	t.Run("preserves arrays detached by pop", func(t *testing.T) {
		typ := types.NewArrayType(types.TypeAny())
		prog := program.New(
			[]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0)},
			program.WithTypes(typ),
		)
		i := interp.MustNew(prog)
		defer i.Close()

		require.NoError(t, i.Run(context.Background()))
		value, err := i.Pop()
		require.NoError(t, err)
		first := value.(*types.Array)
		i.Reset()

		require.NoError(t, i.Run(context.Background()))
		value, err = i.Pop()
		require.NoError(t, err)
		second := value.(*types.Array)
		require.NotSame(t, first, second)
		require.Same(t, typ, first.Typ)
		require.Equal(t, []types.Boxed{types.BoxedNull}, words(first))
	})

	t.Run("preserves arrays reclaimed before reset", func(t *testing.T) {
		typ := types.NewArrayType(types.TypeAny())
		prog := program.New(
			[]instr.Instruction{instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0)},
			program.WithTypes(typ),
		)
		i := interp.MustNew(prog)
		defer i.Close()

		require.NoError(t, i.Run(context.Background()))
		ref, err := i.PopBoxed()
		require.NoError(t, err)
		value, err := i.Load(ref.Ref())
		require.NoError(t, err)
		first := value.(*types.Array)
		require.NoError(t, i.Release(ref.Ref()))
		i.Reset()

		require.NoError(t, i.Run(context.Background()))
		value, err = i.Pop()
		require.NoError(t, err)
		second := value.(*types.Array)
		require.NotSame(t, first, second)
		require.Same(t, typ, first.Typ)
		require.Equal(t, []types.Boxed{types.BoxedNull}, words(first))
	})
}

func TestInterpreter_Marshal(t *testing.T) {

	i := interp.MustNew(program.New(nil), interp.WithCodec(upperCodec(0)))
	defer i.Close()

	got, err := i.Marshal("go")
	require.NoError(t, err)
	require.Equal(t, types.String("GO"), got)
}

func TestInterpreter_Unmarshal(t *testing.T) {
	i := interp.MustNew(program.New(nil), interp.WithCodec(upperCodec(0)))
	defer i.Close()

	var dst string
	require.NoError(t, i.Unmarshal(types.String("GO"), &dst))
	require.Equal(t, "go", dst)
}

func TestInterpreter_Close(t *testing.T) {
	i := interp.MustNew(program.New(nil))
	value := &trackedValue{}
	_, err := i.Alloc(value)
	require.NoError(t, err)

	require.NoError(t, i.Close())
	require.Equal(t, 1, value.closed)
	require.NoError(t, i.Close())
	require.Equal(t, 1, value.closed)
}

// selfCycle allocates a value that references only itself, held by the heap
// alone: it stays reachable from no root, so only cycle collection frees it.
func selfCycle(t *testing.T, i *interp.Interpreter) (*trackedValue, int) {
	t.Helper()
	value := &trackedValue{}
	addr, err := i.Alloc(value)
	require.NoError(t, err)
	value.refs = []types.Ref{types.Ref(addr)}
	_, err = i.Retain(addr)
	require.NoError(t, err)
	require.NoError(t, i.Release(addr))
	return value, addr
}

func BenchmarkNew(b *testing.B) {
	b.Run("Empty", func(b *testing.B) {
		prog := program.New(nil)
		var vm *interp.Interpreter
		var closeErr error
		var elapsed time.Duration
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			start := time.Now()
			vm = interp.MustNew(prog)
			elapsed += time.Since(start)
			closeErr = vm.Close()
		}
		b.ReportMetric(float64(elapsed.Nanoseconds())/float64(b.N), "ns/op")
		require.NoError(b, closeErr)
	})

	b.Run("Program", func(b *testing.B) {
		prog := program.New([]instr.Instruction{instr.MustNew(instr.I32_CONST, 42)})
		var vm *interp.Interpreter
		var closeErr error
		var elapsed time.Duration
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			start := time.Now()
			vm = interp.MustNew(prog)
			elapsed += time.Since(start)
			closeErr = vm.Close()
		}
		b.ReportMetric(float64(elapsed.Nanoseconds())/float64(b.N), "ns/op")
		require.NoError(b, closeErr)
	})
}

func FuzzCheckedArithmetic(f *testing.F) {
	edges := []int64{math.MinInt64, math.MaxInt64, math.MinInt64 + 1, math.MaxInt64 - 1, math.MinInt64 | 1, -1, 0, 1, 1 << 31, 1<<31 | 1, 1 << 32, 3037000500, 46341}
	for op := byte(0); op < 12; op++ {
		for _, x := range edges {
			for _, y := range edges {
				f.Add(op, x, y)
			}
		}
	}

	f.Fuzz(func(t *testing.T, operation byte, left, right int64) {
		// operation picks one of the twelve checked opcodes: i32 then i64, each
		// add, sub, mul in a signed then an unsigned form. An i32 one takes the
		// operands' low halves.
		ops := []instr.Opcode{
			instr.I32_ADD_OVF_S, instr.I32_ADD_OVF_U, instr.I32_SUB_OVF_S, instr.I32_SUB_OVF_U, instr.I32_MUL_OVF_S, instr.I32_MUL_OVF_U,
			instr.I64_ADD_OVF_S, instr.I64_ADD_OVF_U, instr.I64_SUB_OVF_S, instr.I64_SUB_OVF_U, instr.I64_MUL_OVF_S, instr.I64_MUL_OVF_U,
		}
		index := int(operation) % len(ops)
		op, wide, unsigned, arithmetic := ops[index], index >= 6, index%2 == 1, index%6/2
		bits, code, a, b := uint(32), instr.I32_CONST, uint64(uint32(left)), uint64(uint32(right))
		x, y := big.NewInt(int64(int32(left))), big.NewInt(int64(int32(right)))
		if wide {
			bits, code, a, b = 64, instr.I64_CONST, uint64(left), uint64(right)
			x, y = big.NewInt(left), big.NewInt(right)
		}
		modulus := new(big.Int).Lsh(big.NewInt(1), bits)
		if unsigned {
			x, y = x.Mod(x, modulus), y.Mod(y, modulus)
		}
		exact := new(big.Int)
		switch arithmetic {
		case 0:
			exact.Add(x, y)
		case 1:
			exact.Sub(x, y)
		default:
			exact.Mul(x, y)
		}
		low, high := new(big.Int), new(big.Int).Lsh(big.NewInt(1), bits-1)
		low.Neg(high)
		if unsigned {
			low, high = big.NewInt(0), modulus
		}
		overflow := exact.Cmp(high) >= 0 || exact.Cmp(low) < 0
		wrapped := new(big.Int).And(exact, new(big.Int).Sub(modulus, big.NewInt(1))).Uint64()
		var want types.Value = types.I32(int32(uint32(wrapped)))
		if wide {
			want = types.I64(int64(wrapped))
		}

		prog := program.New([]instr.Instruction{instr.MustNew(code, a), instr.MustNew(code, b), instr.MustNew(op)})
		require.NoError(t, program.Verify(prog))
		for _, opts := range [][]interp.Option{{interp.WithThreshold(-1)}, {interp.WithTick(1), interp.WithThreshold(-1)}} {
			vm := interp.MustNew(prog, opts...)
			require.NoError(t, vm.Run(context.Background()))
			flag, err := vm.Pop()
			require.NoError(t, err)
			result, err := vm.Pop()
			require.NoError(t, err)
			require.Equal(t, types.I1(overflow), flag)
			require.Equal(t, want, result)
			require.NoError(t, vm.Close())
		}
	})
}

func FuzzRefIsNull(f *testing.F) {
	for _, bits := range []uint64{0, 1, 1 << 31, 1 << 32, 1 << 63, math.Float64bits(math.NaN()), math.Float64bits(math.Inf(1)), uint64(types.BoxedNull), uint64(types.BoxedNaN), uint64(types.BoxedFalse)} {
		f.Add(bits)
	}

	f.Fuzz(func(t *testing.T, bits uint64) {
		// bits is stored into an any slot as an i32 (its low half), an i64,
		// and an f64; no scalar word is null, whatever its bits.
		for _, code := range []instr.Opcode{instr.I32_CONST, instr.I64_CONST, instr.F64_CONST} {
			word := bits
			if code == instr.I32_CONST {
				word = uint64(uint32(bits))
			}
			prog := program.New([]instr.Instruction{
				instr.MustNew(code, word), instr.MustNew(instr.LOCAL_SET, 0),
				instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.REF_IS_NULL),
			}, program.WithLocals(types.TypeAny()))
			require.NoError(t, program.Verify(prog))
			for _, opts := range [][]interp.Option{{interp.WithTick(1), interp.WithThreshold(-1)}, {interp.WithThreshold(-1)}, nil} {
				vm := interp.MustNew(prog, opts...)
				require.NoError(t, vm.Run(context.Background()))
				got, err := vm.Pop()
				require.NoError(t, err)
				require.Equal(t, types.I1(false), got)
				require.NoError(t, vm.Close())
			}
		}
	})
}

func FuzzRefCastBranch(f *testing.F) {
	edges := []uint64{0, 1, 1<<31 - 1, 1 << 31, 1<<47 - 1, 1 << 47, 1 << 60, 1<<63 - 1, 1 << 63, math.MaxUint64, math.Float64bits(math.NaN()), 0xFFF8000000000001}
	for shape := byte(0); shape < 11; shape++ {
		for kind := byte(0); kind < 8; kind++ {
			for _, bits := range edges {
				f.Add(shape, kind, bits)
			}
		}
	}

	f.Fuzz(func(t *testing.T, shape, kind byte, bits uint64) {
		// shape picks the value in an any slot: an i64 or f64 word, an i32 or f32
		// word, a heap cell of a wide i64, a narrow i64, an i32 or an f64 that the
		// host allocates into local 0, a string, a struct that extends the
		// target, or null. kind picks the target: a scalar, the struct, or an
		// array. Each program folds the cast value into an i64
		// sum over a loop, so its edges run both ways, the hit edge is a back
		// edge, and native code runs it as well: a type test and branch that
		// split from the cast, the fused fall-through shape, and the fused taken
		// shape must all match exact execution in value and heap counts.
		const n = 100
		kind %= 8
		scalars := []types.Type{types.TypeI1(), types.TypeI8(), types.TypeI32(), types.TypeI64(), types.TypeF32(), types.TypeF64()}
		rec := types.NewStructType(types.NewStructField(types.TypeI32()))
		sub := types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(types.TypeI32()))
		all := append(slices.Clone(scalars), rec, types.NewArrayType(types.TypeI32()), sub)
		fold := func(b *instr.Builder) {
			switch kind {
			case 0, 1, 2:
				b.Emit(instr.I32_TO_I64_S)
			case 4:
				b.Emit(instr.I32_REINTERPRET_F32).Emit(instr.I32_TO_I64_S)
			case 5:
				b.Emit(instr.I64_REINTERPRET_F64)
			case 6, 7:
				b.Emit(instr.DROP).Emit(instr.I64_CONST, 1)
			}
		}
		var cell types.Value
		switch shape % 11 {
		case 5:
			cell = types.I64(int64(bits) << 16 >> 16)
		case 6:
			cell = types.I32(int32(uint32(bits)))
		case 7:
			cell = types.F64(math.Float64frombits(bits))
		}
		build := func(body func(b *instr.Builder, hit, join instr.Label)) *program.Program {
			b := instr.NewBuilder()
			loop, done, hit, join := b.Label(), b.Label(), b.Label(), b.Label()
			switch shape % 11 {
			case 0:
				b.Emit(instr.I64_CONST, bits)
			case 1:
				b.Emit(instr.I32_CONST, uint64(uint32(bits)))
			case 2:
				b.Emit(instr.F64_CONST, bits)
			case 3:
				b.Emit(instr.F32_CONST, uint64(uint32(bits)))
			case 4:
				b.Emit(instr.I64_CONST, bits&^(1<<63)|1<<62)
			case 8:
				b.Emit(instr.CONST_GET, 0)
			case 9:
				b.Emit(instr.STRUCT_NEW_DEFAULT, 8)
			case 10:
				b.Emit(instr.REF_NULL)
			}
			if cell == nil {
				b.Emit(instr.LOCAL_SET, 0)
			}
			b.Bind(loop)
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, n).Emit(instr.I32_GE_S).BrIf(done)
			body(b, hit, join)
			b.Emit(instr.LOCAL_GET, 2).Emit(instr.I64_ADD).Emit(instr.LOCAL_SET, 2)
			b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1).Br(loop)
			b.Bind(done).Emit(instr.LOCAL_GET, 2)
			code, err := b.Assemble()
			require.NoError(t, err)
			return program.New(code,
				program.WithLocals(types.TypeAny(), types.TypeI32(), types.TypeI64()),
				program.WithConstants(types.String("x")),
				program.WithTypes(all...))
		}
		split := build(func(b *instr.Builder, hit, join instr.Label) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_TEST, uint64(kind)).BrIf(hit)
			b.Emit(instr.I64_CONST, 99).Br(join)
			b.Bind(hit).Emit(instr.LOCAL_GET, 0).Emit(instr.REF_CAST, uint64(kind))
			fold(b)
			b.Bind(join)
		})
		fall := build(func(b *instr.Builder, miss, join instr.Label) {
			b.Emit(instr.LOCAL_GET, 0)
			castOrBranch(b, uint64(kind), miss)
			fold(b)
			b.Br(join)
			b.Bind(miss).Emit(instr.DROP).Emit(instr.I64_CONST, 99).Bind(join)
		})
		taken := build(func(b *instr.Builder, hit, join instr.Label) {
			b.Emit(instr.LOCAL_GET, 0).Emit(instr.DUP).Emit(instr.REF_TEST, uint64(kind)).BrIf(hit)
			b.Emit(instr.DROP).Emit(instr.I64_CONST, 99).Br(join)
			b.Bind(hit).Emit(instr.REF_CAST, uint64(kind))
			fold(b)
			b.Bind(join)
		})

		var want types.Value
		var wantCounts []int
		for _, prog := range []*program.Program{split, fall, taken} {
			require.NoError(t, program.Verify(prog))
			for _, opts := range [][]interp.Option{{interp.WithTick(1)}, {interp.WithThreshold(-1)}} {
				vm := interp.MustNew(prog, opts...)
				if cell != nil {
					addr, err := vm.Alloc(cell)
					require.NoError(t, err)
					require.NoError(t, vm.SetLocal(0, types.BoxRef(addr)))
				}
				require.NoError(t, vm.Run(context.Background()))
				got, err := vm.Pop()
				require.NoError(t, err)
				_, counts := heapOf(vm)
				if want == nil {
					want, wantCounts = got, counts
				} else {
					require.Equal(t, want, got)
					require.Equal(t, wantCounts, counts)
				}
				require.NoError(t, vm.Close())
			}
		}
	})
}

// FuzzMapIterParity requires a map walk that native code steps in place to
// match threaded execution while the walk's map changes under it: each byte of
// ops sets, deletes, clears, or inserts past the load factor before a step,
// and the walk restarts once a clear or its end finishes it. Both tiers must
// yield the same keys and values in the same order, leave the same final table,
// and hold the same heap values.
func FuzzMapIterParity(f *testing.F) {
	f.Add([]byte{0, 4, 8, 1, 5, 3, 0, 2, 12, 7})
	f.Add([]byte{3, 3, 3, 1, 9, 13, 17, 2, 6, 3})
	f.Add([]byte{2, 0, 4, 8, 12, 16, 20, 24, 28, 3, 1, 5})

	f.Fuzz(func(t *testing.T, ops []byte) {
		if len(ops) == 0 || len(ops) > 64 {
			t.Skip()
		}
		i32Type, strType := types.TypeI32(), types.TypeString()
		table := types.NewMapType(i32Type, strType)
		// Locals: the map, the ops, the next op, the fold, the op's argument,
		// the op, an insert's count, and the value a step delivers.
		const mapAt, opsAt, nextAt, foldAt, argAt, opAt, countAt, valueAt = 0, 1, 2, 3, 4, 5, 6, 7
		b := instr.NewBuilder()
		fresh := func() { b.Emit(instr.CONST_GET, 0).Emit(instr.CONST_GET, 1).Emit(instr.STRING_CONCAT) }
		// apply runs op ops[next] on the map: byte b sets, deletes, clears
		// (only for an argument below 8; it sets otherwise), or inserts 32 keys
		// from 1000+64*arg, with arg = b>>2.
		apply := func() {
			set, del, clear, insert, inserting, out := b.Label(), b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
			b.Emit(instr.LOCAL_GET, opsAt).Emit(instr.LOCAL_GET, nextAt).Emit(instr.ARRAY_GET).Emit(instr.LOCAL_SET, opAt)
			b.Emit(instr.LOCAL_GET, nextAt).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, nextAt)
			b.Emit(instr.LOCAL_GET, opAt).Emit(instr.I32_CONST, 2).Emit(instr.I32_SHR_U).Emit(instr.LOCAL_SET, argAt)
			b.Emit(instr.LOCAL_GET, opAt).Emit(instr.I32_CONST, 3).Emit(instr.I32_AND).BrTable(set, set, del, clear, insert)
			b.Bind(set).Emit(instr.LOCAL_GET, mapAt).Emit(instr.LOCAL_GET, argAt)
			fresh()
			b.Emit(instr.MAP_SET).Br(out)
			b.Bind(del).Emit(instr.LOCAL_GET, mapAt).Emit(instr.LOCAL_GET, argAt).Emit(instr.MAP_DELETE).Br(out)
			b.Bind(clear).Emit(instr.LOCAL_GET, argAt).Emit(instr.I32_CONST, 8).Emit(instr.I32_GE_S).BrIf(set)
			b.Emit(instr.LOCAL_GET, mapAt).Emit(instr.MAP_CLEAR).Br(out)
			b.Bind(insert).Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, countAt)
			b.Bind(inserting).Emit(instr.LOCAL_GET, countAt).Emit(instr.I32_CONST, 32).Emit(instr.I32_GE_S).BrIf(out)
			b.Emit(instr.LOCAL_GET, mapAt).Emit(instr.LOCAL_GET, argAt).Emit(instr.I32_CONST, 64).Emit(instr.I32_MUL).Emit(instr.I32_CONST, 1000).Emit(instr.I32_ADD).Emit(instr.LOCAL_GET, countAt).Emit(instr.I32_ADD)
			fresh()
			b.Emit(instr.MAP_SET)
			b.Emit(instr.LOCAL_GET, countAt).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, countAt).Br(inserting)
			b.Bind(out)
		}
		// fold folds a step's key, then its value's length, into the fold,
		// leaving the handle: the clause stack is [key value handle].
		fold := func() {
			b.Emit(instr.SWAP).Emit(instr.LOCAL_SET, valueAt).Emit(instr.SWAP)
			b.Emit(instr.LOCAL_GET, foldAt).Emit(instr.I32_CONST, 31).Emit(instr.I32_MUL).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, foldAt)
			b.Emit(instr.LOCAL_GET, valueAt).Emit(instr.STRING_LEN)
			b.Emit(instr.LOCAL_GET, foldAt).Emit(instr.I32_CONST, 31).Emit(instr.I32_MUL).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, foldAt)
		}
		for _, op := range ops {
			b.Emit(instr.I32_CONST, uint64(op))
		}
		b.Emit(instr.I32_CONST, uint64(len(ops))).Emit(instr.ARRAY_NEW, 0).Emit(instr.LOCAL_SET, opsAt)
		b.Emit(instr.I32_CONST, 8).Emit(instr.MAP_NEW_DEFAULT, 1).Emit(instr.LOCAL_SET, mapAt)
		walk, step, got, done, last, final, settled := b.Label(), b.Label(), b.Label(), b.Label(), b.Label(), b.Label(), b.Label()
		b.Bind(walk)
		b.Emit(instr.LOCAL_GET, nextAt).Emit(instr.LOCAL_GET, opsAt).Emit(instr.ARRAY_LEN).Emit(instr.I32_GE_S).BrIf(done)
		apply()
		b.Emit(instr.LOCAL_GET, mapAt).Emit(instr.MAP_ITER, 0)
		b.Bind(step).Resume([]uint64{0}, got).Br(walk)
		b.Bind(got)
		fold()
		b.Emit(instr.LOCAL_GET, nextAt).Emit(instr.LOCAL_GET, opsAt).Emit(instr.ARRAY_LEN).Emit(instr.I32_GE_S).BrIf(step)
		apply()
		b.Br(step)
		// The final table: its walk once nothing changes it, and its length.
		b.Bind(done).Emit(instr.LOCAL_GET, mapAt).Emit(instr.MAP_ITER, 0)
		b.Bind(last).Resume([]uint64{0}, final).Br(settled)
		b.Bind(final)
		fold()
		b.Br(last)
		b.Bind(settled).Emit(instr.LOCAL_GET, foldAt).Emit(instr.LOCAL_GET, mapAt).Emit(instr.MAP_LEN)
		code, err := b.Assemble()
		require.NoError(t, err)
		prog := program.New(code,
			program.WithTags(&types.Tag{Name: "entry", Type: &types.FunctionType{Params: []types.Type{i32Type, strType}}}),
			program.WithTypes(types.NewArrayType(i32Type), table),
			program.WithConstants(types.String("a"), types.String("b")),
			program.WithLocals(table, types.NewArrayType(i32Type), i32Type, i32Type, i32Type, i32Type, i32Type, strType))
		require.NoError(t, program.Verify(prog))

		// run is one Run of prog: its fold, the final length, and the heap
		// values held when it ends and once it resets. A native one compiles in
		// place, so the walk steps natively from its first loop.
		run := func(threshold int) [4]any {
			vm := interp.MustNew(prog, interp.WithThreshold(threshold), interp.WithQueue(0))
			defer vm.Close()
			require.NoError(t, vm.Run(context.Background()))
			length, err := vm.Pop()
			require.NoError(t, err)
			folded, err := vm.Pop()
			require.NoError(t, err)
			held := liveOf(vm)
			vm.Reset()
			return [4]any{folded, length, held, liveOf(vm)}
		}
		testenv.MustHaveJIT(t)
		require.Equal(t, run(-1), run(1), "fold, final length, held and live heap values")
	})
}

func BenchmarkInterpreter_Run(b *testing.B) {
	for _, tt := range runTests {
		for _, mode := range []struct {
			name string
			opts []interp.Option
		}{
			{name: "Threaded", opts: []interp.Option{interp.WithTick(1), interp.WithThreshold(-1)}},
			{name: "Fused"},
		} {
			b.Run(tt.name+"/"+mode.name, func(b *testing.B) {
				ctx := context.Background()
				vm := interp.MustNew(tt.program, mode.opts...)
				b.Cleanup(func() { require.NoError(b, vm.Close()) })

				err := vm.Run(ctx)
				if tt.err != nil {
					require.ErrorIs(b, err, tt.err)
				} else {
					require.NoError(b, err)
					for _, want := range tt.values {
						got, err := vm.Pop()
						require.NoError(b, err)
						require.Equal(b, want, got)
					}
				}
				vm.Reset()

				var runErr error
				var elapsed time.Duration
				b.ReportAllocs()
				b.ResetTimer()
				for b.Loop() {
					start := time.Now()
					runErr = vm.Run(ctx)
					elapsed += time.Since(start)
					vm.Reset()
				}
				b.ReportMetric(float64(elapsed.Nanoseconds())/float64(b.N), "ns/op")
				if tt.err != nil {
					require.ErrorIs(b, runErr, tt.err)
				} else {
					require.NoError(b, runErr)
				}
			})
		}
	}

	// Checked compares a hot i64 loop of 10000 iterations that tests overflow
	// with the checked opcode against the manual sequence (add) or the plain
	// opcode as a floor (mul, which has no cheap manual sequence).
	const iterations = 10000
	build := func(carries bool, body func(b *instr.Builder, out instr.Label)) *program.Program {
		code := instr.NewBuilder()
		loop, out, done := code.Label(), code.Label(), code.Label()
		code.Emit(instr.I64_CONST, 1).Emit(instr.LOCAL_SET, 1).Emit(instr.I64_CONST, 1).Emit(instr.LOCAL_SET, 2)
		code.Bind(loop)
		code.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, iterations).Emit(instr.I32_GE_S).BrIf(done)
		body(code, out)
		code.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
		code.Bind(out)
		if carries {
			code.Emit(instr.DROP)
		}
		code.Bind(done).Emit(instr.LOCAL_GET, 0)
		assembled, err := code.Assemble()
		require.NoError(b, err)
		return program.New(assembled, program.WithLocals(types.TypeI32(), types.TypeI64(), types.TypeI64(), types.TypeI64()))
	}
	checked := func(op instr.Opcode) *program.Program {
		return build(true, func(code *instr.Builder, out instr.Label) {
			code.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 2).Emit(op).BrIf(out).Emit(instr.LOCAL_SET, 1)
		})
	}
	manual := build(false, func(code *instr.Builder, out instr.Label) {
		code.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 2).Emit(instr.I64_ADD).Emit(instr.LOCAL_TEE, 3)
		code.Emit(instr.LOCAL_GET, 1).Emit(instr.I64_XOR).Emit(instr.LOCAL_GET, 3).Emit(instr.LOCAL_GET, 2).Emit(instr.I64_XOR)
		code.Emit(instr.I64_AND).Emit(instr.I64_CONST, 0).Emit(instr.I64_LT_S).BrIf(out)
		code.Emit(instr.LOCAL_GET, 3).Emit(instr.LOCAL_SET, 1)
	})
	plain := build(false, func(code *instr.Builder, out instr.Label) {
		code.Emit(instr.LOCAL_GET, 1).Emit(instr.LOCAL_GET, 2).Emit(instr.I64_MUL).Emit(instr.LOCAL_SET, 1)
	})
	for _, tt := range []struct {
		name string
		prog *program.Program
	}{
		{"add ovf", checked(instr.I64_ADD_OVF_S)},
		{"add manual", manual},
		{"mul ovf", checked(instr.I64_MUL_OVF_S)},
		{"mul plain", plain},
	} {
		for _, mode := range []string{"Threaded", "JIT"} {
			b.Run("Checked/"+tt.name+"/"+mode, func(b *testing.B) {
				ctx := context.Background()
				opts := []interp.Option{interp.WithThreshold(-1)}
				var profiler *prof.Profiler
				if mode == "JIT" {
					testenv.MustHaveJIT(b)
					profiler = prof.New()
					opts = []interp.Option{interp.WithThreshold(1), interp.WithProfiler(profiler)}
				}
				vm := interp.MustNew(tt.prog, opts...)
				b.Cleanup(func() { require.NoError(b, vm.Close()) })
				run := func() {
					require.NoError(b, vm.Run(ctx))
					got, err := vm.Pop()
					require.NoError(b, err)
					require.Equal(b, types.I32(iterations), got)
					vm.Reset()
					vm.Flush()
				}
				run()
				if profiler != nil {
					for deadline := time.Now().Add(10 * time.Second); ; {
						before := nativeEntries(profiler)
						run()
						if nativeEntries(profiler) > before {
							break
						}
						require.True(b, time.Now().Before(deadline), "never entered native code")
					}
				}
				b.ReportAllocs()
				b.ResetTimer()
				for b.Loop() {
					run()
				}
				b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/iterations, "ns/iter")
			})
		}
	}

	for _, tt := range runTests {
		if tt.err != nil {
			continue
		}
		b.Run("PerOp/"+tt.name, func(b *testing.B) {
			ctx := context.Background()
			vm := interp.MustNew(tt.program)
			b.Cleanup(func() { require.NoError(b, vm.Close()) })

			require.NoError(b, vm.Run(ctx))
			for _, want := range tt.values {
				got, err := vm.Pop()
				require.NoError(b, err)
				require.Equal(b, want, got)
			}
			vm.Reset()

			var runErr error
			var elapsed time.Duration
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				start := time.Now()
				runErr = vm.Run(ctx)
				elapsed += time.Since(start)
				vm.Reset()
			}
			b.ReportMetric(float64(elapsed.Nanoseconds())/float64(b.N), "ns/op")
			require.NoError(b, runErr)
		})
	}
}

func BenchmarkInterpreter_Resume(b *testing.B) {
	yield := &types.Tag{Name: "yield", Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}}
	contType := types.NewContinuationType(&types.FunctionType{Returns: []types.Type{types.TypeI32()}})
	// gen suspends its running sum and adds what it is resumed with.
	gen := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Locals(types.TypeI32())
	loop := gen.Label()
	gen.Bind(loop).Emit(instr.LOCAL_GET, 0).Emit(instr.SUSPEND, 0).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(loop)
	prog := program.New([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CONT_NEW), instr.MustNew(instr.GLOBAL_SET, 0)},
		program.WithTags(yield), program.WithConstants(gen.MustBuild()), program.WithGlobals(contType))
	vm := interp.MustNew(prog)
	defer vm.Close()
	require.NoError(b, vm.Run(context.Background()))
	cont, err := vm.Global(0)
	require.NoError(b, err)
	vm.Heap().Retain(cont)

	results := make([]types.Boxed, 2)
	_, _, err = vm.Resume(context.Background(), cont, nil, results)
	require.NoError(b, err)
	params := []types.Boxed{types.BoxI32(1)}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, _, err := vm.Resume(context.Background(), results[1], params, results); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkInterpreter_Reset(b *testing.B) {
	tests := []struct {
		name string
		prog *program.Program
	}{
		{
			name: "Scalar",
			prog: program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 42), instr.MustNew(instr.GLOBAL_SET, 0),
			}, program.WithGlobals(types.TypeI32())),
		},
		{
			name: "Heap",
			prog: program.New([]instr.Instruction{
				instr.MustNew(instr.I32_CONST, 8), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
			}, program.WithTypes(types.NewArrayType(types.TypeAny()))),
		},
	}

	for _, tt := range tests {
		b.Run(tt.name, func(b *testing.B) {
			vm := interp.MustNew(tt.prog)
			defer vm.Close()
			require.NoError(b, vm.Run(context.Background()))

			var elapsed time.Duration
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				start := time.Now()
				vm.Reset()
				elapsed += time.Since(start)
			}
			b.ReportMetric(float64(elapsed.Nanoseconds())/float64(b.N), "ns/op")
		})
	}
}

func BenchmarkInterpreter_Push(b *testing.B) {
	b.Run("Scalar", func(b *testing.B) {
		vm := interp.MustNew(program.New(nil))
		defer vm.Close()
		var pushErr error
		var elapsed time.Duration
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			start := time.Now()
			pushErr = vm.Push(types.I32(42))
			elapsed += time.Since(start)
			vm.Reset()
		}
		b.ReportMetric(float64(elapsed.Nanoseconds())/float64(b.N), "ns/op")
		require.NoError(b, pushErr)
	})

	b.Run("Reference", func(b *testing.B) {
		vm := interp.MustNew(program.New(nil))
		defer vm.Close()
		var pushErr error
		var elapsed time.Duration
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			start := time.Now()
			pushErr = vm.Push(types.String("value"))
			elapsed += time.Since(start)
			vm.Reset()
		}
		b.ReportMetric(float64(elapsed.Nanoseconds())/float64(b.N), "ns/op")
		require.NoError(b, pushErr)
	})
}

func BenchmarkInterpreter_Pop(b *testing.B) {
	vm := interp.MustNew(program.New(nil))
	defer vm.Close()
	var value types.Value
	var pushErr, popErr error
	var elapsed time.Duration
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		pushErr = vm.Push(types.I32(42))
		start := time.Now()
		value, popErr = vm.Pop()
		elapsed += time.Since(start)
	}
	b.ReportMetric(float64(elapsed.Nanoseconds())/float64(b.N), "ns/op")
	require.NoError(b, pushErr)
	require.NoError(b, popErr)
	require.Equal(b, types.I32(42), value)
}

func BenchmarkInterpreter_PopBoxed(b *testing.B) {
	vm := interp.MustNew(program.New(nil))
	defer vm.Close()
	var value types.Boxed
	var pushErr, popErr error
	var elapsed time.Duration
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		pushErr = vm.Push(types.I32(42))
		start := time.Now()
		value, popErr = vm.PopBoxed()
		elapsed += time.Since(start)
	}
	b.ReportMetric(float64(elapsed.Nanoseconds())/float64(b.N), "ns/op")
	require.NoError(b, pushErr)
	require.NoError(b, popErr)
	require.Equal(b, types.BoxI32(42), value)
}

func BenchmarkInterpreter_Peek(b *testing.B) {
	vm := interp.MustNew(program.New(nil))
	defer vm.Close()
	require.NoError(b, vm.Push(types.I32(42)))
	var value types.Boxed
	var err error
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		value, err = vm.Peek(0)
	}
	require.NoError(b, err)
	require.Equal(b, types.BoxI32(42), value)
}

func BenchmarkInterpreter_Alloc(b *testing.B) {
	vm := interp.MustNew(program.New(nil))
	defer vm.Close()
	var addr int
	var err error
	var elapsed time.Duration
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		start := time.Now()
		addr, err = vm.Alloc(types.String("value"))
		elapsed += time.Since(start)
		require.NoError(b, err)
		require.NoError(b, vm.Release(addr))
	}
	b.ReportMetric(float64(elapsed.Nanoseconds())/float64(b.N), "ns/op")
}

func BenchmarkInterpreter_Retain(b *testing.B) {
	vm := interp.MustNew(program.New(nil))
	defer vm.Close()
	addr, err := vm.Alloc(types.String("value"))
	require.NoError(b, err)
	var elapsed time.Duration
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		start := time.Now()
		_, err = vm.Retain(addr)
		elapsed += time.Since(start)
		require.NoError(b, err)
		require.NoError(b, vm.Release(addr))
	}
	b.ReportMetric(float64(elapsed.Nanoseconds())/float64(b.N), "ns/op")
	require.NoError(b, vm.Release(addr))
}

func BenchmarkInterpreter_Release(b *testing.B) {
	vm := interp.MustNew(program.New(nil))
	defer vm.Close()
	addr, err := vm.Alloc(types.String("value"))
	require.NoError(b, err)
	var releaseErr error
	var elapsed time.Duration
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_, err = vm.Retain(addr)
		require.NoError(b, err)
		start := time.Now()
		releaseErr = vm.Release(addr)
		elapsed += time.Since(start)
		require.NoError(b, releaseErr)
	}
	b.ReportMetric(float64(elapsed.Nanoseconds())/float64(b.N), "ns/op")
	require.NoError(b, vm.Release(addr))
}

func BenchmarkInterpreter_StructGetLocalFusion(b *testing.B) {
	prog := structSumTree(12, 500)
	vm := interp.MustNew(prog)
	b.Cleanup(func() { require.NoError(b, vm.Close()) })
	ctx := context.Background()

	require.NoError(b, vm.Run(ctx))
	want, err := vm.PopBoxed()
	require.NoError(b, err)
	vm.Reset()

	b.ReportAllocs()
	for b.Loop() {
		require.NoError(b, vm.Run(ctx))
		got, err := vm.PopBoxed()
		require.NoError(b, err)
		require.Equal(b, want, got)
		vm.Reset()
	}
}

// BenchmarkInterpreter_ArrayGetContainerFusion covers GLOBAL_GET and UPVAL_GET
// container fusion; both paths share the same sum-loop shape.
func BenchmarkInterpreter_ArrayGetContainerFusion(b *testing.B) {
	const size, repeats = 64, 4000
	for _, tt := range []struct {
		name string
		prog *program.Program
	}{
		{name: "global", prog: arraySumGlobal(size, repeats)},
		{name: "upvalue", prog: arraySumUpvalue(size, repeats)},
	} {
		b.Run(tt.name, func(b *testing.B) {
			vm := interp.MustNew(tt.prog)
			b.Cleanup(func() { require.NoError(b, vm.Close()) })
			ctx := context.Background()

			require.NoError(b, vm.Run(ctx))
			want, err := vm.PopBoxed()
			require.NoError(b, err)
			vm.Reset()

			b.ReportAllocs()
			for b.Loop() {
				require.NoError(b, vm.Run(ctx))
				got, err := vm.PopBoxed()
				require.NoError(b, err)
				require.Equal(b, want, got)
				vm.Reset()
			}
		})
	}
}

// BenchmarkInterpreter_ArraySetContainerFusion measures fused LOCAL_GET, GLOBAL_GET,
// and UPVAL_GET stores; a final sum verifies the writes outside the timed body.
func BenchmarkInterpreter_ArraySetContainerFusion(b *testing.B) {
	const size, repeats = 64, 4000
	for _, tt := range []struct {
		name string
		prog *program.Program
	}{
		{name: "local", prog: arrayFillLocal(size, repeats)},
		{name: "global", prog: arrayFillGlobal(size, repeats)},
		{name: "upvalue", prog: arrayFillUpvalue(size, repeats)},
	} {
		b.Run(tt.name, func(b *testing.B) {
			vm := interp.MustNew(tt.prog)
			b.Cleanup(func() { require.NoError(b, vm.Close()) })
			ctx := context.Background()

			require.NoError(b, vm.Run(ctx))
			want, err := vm.PopBoxed()
			require.NoError(b, err)
			vm.Reset()

			b.ReportAllocs()
			for b.Loop() {
				require.NoError(b, vm.Run(ctx))
				got, err := vm.PopBoxed()
				require.NoError(b, err)
				require.Equal(b, want, got)
				vm.Reset()
			}
		})
	}
}

// BenchmarkInterpreter_StructGetHost isolates STRUCT_GET on a host struct with an
// unexported field; field 0 is i32, so the loop measures dispatch apart from boxing.
func BenchmarkInterpreter_StructGetHost(b *testing.B) {
	const repeats = 10000
	prog := structGetHostLoop(repeats)
	vm := interp.MustNew(prog)
	b.Cleanup(func() { require.NoError(b, vm.Close()) })
	ctx := context.Background()

	run := func() types.Boxed {
		host, err := vm.Marshal(&structGetHostFields{Count: 1})
		require.NoError(b, err)
		require.NoError(b, vm.Push(host))
		require.NoError(b, vm.Run(ctx))
		got, err := vm.PopBoxed()
		require.NoError(b, err)
		vm.Reset()
		return got
	}

	want := run()
	b.ReportAllocs()
	for b.Loop() {
		require.Equal(b, want, run())
	}
}

// BenchmarkInterpreter_Marshal records the per-shape cost of the reflection
// codec. Every iteration resets the interpreter so the heap stays at one
// conversion's worth; that reset cost is identical across runs, so it does not
// disturb a before/after comparison.
func BenchmarkInterpreter_Marshal(b *testing.B) {
	elems := make([]int32, 64)
	for idx := range elems {
		elems[idx] = int32(idx)
	}
	entries := make(map[string]int32, 16)
	for idx := range 16 {
		entries[string(rune('a'+idx))] = int32(idx)
	}

	counters := make(map[int64]int32, 16)
	for idx := range 16 {
		counters[1<<50+int64(idx)] = int32(idx)
	}

	for _, tt := range []struct {
		name  string
		value any
	}{
		{name: "scalar", value: int32(7)},
		{name: "struct", value: marshalBenchData{Count: 7, Ratio: 2.5, Name: "x", Flag: true}},
		{name: "slice", value: elems},
		{name: "map", value: entries},
		{name: "map i64 key", value: counters},
		{name: "methods", value: &marshalBenchMethods{Count: 7}},
	} {
		b.Run(tt.name, func(b *testing.B) {
			i := interp.MustNew(program.New(nil))
			b.Cleanup(func() { require.NoError(b, i.Close()) })

			_, err := i.Marshal(tt.value)
			require.NoError(b, err)
			i.Reset()

			b.ReportAllocs()
			for b.Loop() {
				if _, err := i.Marshal(tt.value); err != nil {
					b.Fatal(err)
				}
				i.Reset()
			}
		})
	}
}

// BenchmarkInterpreter_Unmarshal records the reverse direction over the same
// shapes. The source value is marshaled once outside the loop, so only decode
// cost is measured; the destination is reused because Unmarshal overwrites it.
func BenchmarkInterpreter_Unmarshal(b *testing.B) {
	elems := make([]int32, 64)
	for idx := range elems {
		elems[idx] = int32(idx)
	}
	entries := make(map[string]int32, 16)
	for idx := range 16 {
		entries[string(rune('a'+idx))] = int32(idx)
	}

	for _, tt := range []struct {
		name  string
		value any
		dst   any
	}{
		{name: "scalar", value: int32(7), dst: new(int32)},
		{name: "struct", value: marshalBenchData{Count: 7, Ratio: 2.5, Name: "x", Flag: true}, dst: new(marshalBenchData)},
		{name: "slice", value: elems, dst: new([]int32)},
		{name: "map", value: entries, dst: new(map[string]int32)},
	} {
		b.Run(tt.name, func(b *testing.B) {
			i := interp.MustNew(program.New(nil))
			b.Cleanup(func() { require.NoError(b, i.Close()) })

			value, err := i.Marshal(tt.value)
			require.NoError(b, err)
			require.NoError(b, i.Unmarshal(value, tt.dst))

			b.ReportAllocs()
			for b.Loop() {
				if err := i.Unmarshal(value, tt.dst); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// paused runs code followed by a NOP and returns the interpreter with its
// frame left at that NOP: a hook at every instruction stops the run there.
func paused(t *testing.T, code []instr.Instruction, opts ...func(*program.Program)) *interp.Interpreter {
	t.Helper()
	i := interp.MustNew(program.New(append(code, instr.MustNew(instr.NOP)), opts...), interp.WithTick(1), interp.WithHook(func(vm *interp.Interpreter) error {
		if op, err := vm.Opcode(); err == nil && op == instr.NOP {
			return errPause
		}
		return nil
	}))
	t.Cleanup(func() { require.NoError(t, i.Close()) })
	require.ErrorIs(t, i.Run(context.Background()), errPause)
	return i
}

// parity runs run, which runs prog on an interpreter and reads what the run
// leaves, on a threaded interpreter and returns its result. It then runs run
// on vm, a fresh interpreter whose profiler is profiler, until ready accepts
// the exits taken by a run that entered native code, and requires every run
// on vm to end as the threaded one: with its result or error, holding its
// heap values when it ends, and leaving its heap values once reset.
func parity(t *testing.T, prog *program.Program, vm *interp.Interpreter, profiler *prof.Profiler, run func(*interp.Interpreter) (any, error), ready func(exits map[string]float64) bool) any {
	t.Helper()
	type outcome struct {
		got        any
		err        string
		held, live int
	}
	measure := func(vm *interp.Interpreter, base int) outcome {
		got, err := run(vm)
		o := outcome{got: got, held: liveOf(vm) - base}
		if err != nil {
			o.err = err.Error()
		}
		vm.Reset()
		vm.Flush()
		o.live = liveOf(vm) - base
		return o
	}
	threaded := interp.MustNew(prog, interp.WithThreshold(-1))
	defer threaded.Close()
	want := measure(threaded, liveOf(threaded))

	base := liveOf(vm)
	var outcomes []outcome
	poll(t, func() bool {
		entries, before := nativeEntries(profiler), exitsOf(profiler)
		outcomes = append(outcomes, measure(vm, base))
		if nativeEntries(profiler) == entries {
			return false
		}
		last := exitsOf(profiler)
		for kind := range last {
			last[kind] -= before[kind]
		}
		return ready(last)
	})
	require.Equal(t, slices.Repeat([]outcome{want}, len(outcomes)), outcomes)
	return want.got
}

// judged runs prog warm+8 times, compiling in the foreground, each run with
// threaded's result.
func judged(t *testing.T, prog *program.Program, warm int) record {
	t.Helper()
	want := runProgram(t, prog)
	profiler := prof.New()
	vm := interp.MustNew(prog, interp.WithThreshold(1), interp.WithQueue(0), interp.WithProfiler(profiler))
	t.Cleanup(func() { require.NoError(t, vm.Close()) })
	run := func(runs int) {
		for range runs {
			got, err := cycle(vm)
			require.NoError(t, err)
			requireEqualValue(t, want, got)
		}
	}
	run(warm)
	was, entries := exitsOf(profiler), nativeEntries(profiler)
	run(8)
	now := exitsOf(profiler)
	for kind := range now {
		now[kind] -= was[kind]
	}
	return record{int(nativeEntries(profiler) - entries), taken(now), taken(was), int(compiles(profiler))}
}

func bridgedCalls(t *testing.T) *program.Program {
	t.Helper()
	record := node()
	b := instr.NewBuilder()
	b.Emit(instr.STRUCT_NEW_DEFAULT, 0).Emit(instr.DROP)
	for range 16 {
		b.Emit(instr.I32_CONST, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL).Emit(instr.DROP)
	}
	b.Emit(instr.I32_CONST, 0)
	code, err := b.Assemble()
	require.NoError(t, err)
	// The callee is too large to inline, so its calls stay calls.
	inc := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
	for range 40 {
		inc.Emit(instr.NOP)
	}
	inc.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.RETURN)
	return program.New(code, program.WithTypes(record), program.WithConstants(inc.MustBuild()))
}

func concatDrop(t *testing.T) *program.Program {
	t.Helper()
	b := instr.NewBuilder()
	loop, done := b.Label(), b.Label()
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0)
	b.Bind(loop)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 100).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.CONST_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.STRING_CONCAT).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(loop)
	b.Bind(done).Emit(instr.LOCAL_GET, 0)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithLocals(types.TypeI32()), program.WithConstants(types.String("a")))
}

// Each run spins 6 back edges, then reaches an ARRAY_NEW the
// interpreter never serves: a fallback its work pays for, where a deopt
// would refute the site instead. The module never compiles, so f is
// entered from threaded code every run. With the run's call credits,
// the work sits between the fallback's price and the fallback plus a
// bridge price, so a declined bridge charged twice invalidates f.
func paidDecline(t *testing.T) *program.Program {
	t.Helper()
	fb := instr.NewBuilder()
	loop, done := fb.Label(), fb.Label()
	fb.Bind(loop)
	fb.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 6).Emit(instr.I32_GE_S).BrIf(done)
	fb.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	fb.Br(loop)
	fb.Bind(done).Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 2).Emit(instr.I32_CONST, 2).Emit(instr.ARRAY_NEW, 0).Emit(instr.DROP)
	fb.Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
	fcode, err := fb.Assemble()
	require.NoError(t, err)
	f := &types.Function{
		Typ:    &types.FunctionType{Returns: []types.Type{types.TypeI32()}},
		Locals: []types.Type{types.TypeI32()},
		Code:   instr.Marshal(fcode),
	}
	b := instr.NewBuilder()
	b.Append(refuse()...)
	b.Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithTypes(types.TypeI32Array()), program.WithConstants(f))
}

// f makes 16 native calls, then reaches an ARRAY_NEW the interpreter
// never serves; g calls f natively, so f's work and its fallback are
// both g's run's. The module never compiles: g is entered from threaded
// code, every run.
func callerPays(t *testing.T) *program.Program {
	t.Helper()
	one := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Emit(instr.I32_CONST, 1).Emit(instr.RETURN).MustBuild()
	fb := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}})
	for range 16 {
		fb.Emit(instr.CONST_GET, 2).Emit(instr.CALL).Emit(instr.DROP)
	}
	fb.Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 2).Emit(instr.I32_CONST, 2).Emit(instr.ARRAY_NEW, 0).Emit(instr.DROP)
	fb.Emit(instr.I32_CONST, 7).Emit(instr.RETURN)
	g := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).Emit(instr.CONST_GET, 1).Emit(instr.CALL).Emit(instr.RETURN).MustBuild()
	b := instr.NewBuilder()
	b.Append(refuse()...)
	b.Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithTypes(types.TypeI32Array()), program.WithConstants(g, fb.MustBuild(), one))
}

// ARRAY_NEW is never served natively: each run exits at its first one.
func unserved(t *testing.T) *program.Program {
	t.Helper()
	fb := instr.NewBuilder()
	loop, done := fb.Label(), fb.Label()
	fb.Bind(loop)
	fb.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 100).Emit(instr.I32_GE_S).BrIf(done)
	fb.Emit(instr.I32_CONST, 1).Emit(instr.I32_CONST, 2).Emit(instr.I32_CONST, 2).Emit(instr.ARRAY_NEW, 0).Emit(instr.DROP)
	fb.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	fb.Br(loop)
	fb.Bind(done).Emit(instr.LOCAL_GET, 0).Emit(instr.RETURN)
	fcode, err := fb.Assemble()
	require.NoError(t, err)
	f := &types.Function{
		Typ:    &types.FunctionType{Returns: []types.Type{types.TypeI32()}},
		Locals: []types.Type{types.TypeI32()},
		Code:   instr.Marshal(fcode),
	}
	return program.New([]instr.Instruction{
		instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
	}, program.WithTypes(types.TypeI32Array()), program.WithConstants(f))
}

// Each iteration serves one ref.test, a struct of a structurally equal
// type, and credits one back edge: a cast serve's 1.2 units leave the
// ledger 0.2 in debt per iteration, where a callout's 1.75 would leave
// 0.75 and spend its 64 units of slack within 90 serves.
func typeTest(t *testing.T) *program.Program {
	t.Helper()
	declared := types.NewStructType(types.NewStructField(types.TypeI32()))
	equal := types.NewStructType(types.NewStructField(types.TypeI32()))
	fb := instr.NewBuilder()
	loop, done := fb.Label(), fb.Label()
	fb.Bind(loop)
	fb.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 100).Emit(instr.I32_GE_S).BrIf(done)
	fb.Emit(instr.LOCAL_GET, 0).Emit(instr.REF_TEST, 1).Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	fb.Br(loop)
	fb.Bind(done).Emit(instr.LOCAL_GET, 1).Emit(instr.RETURN)
	fcode, err := fb.Assemble()
	require.NoError(t, err)
	f := &types.Function{
		Typ:    &types.FunctionType{Params: []types.Type{types.TypeAny()}, Returns: []types.Type{types.TypeI32()}},
		Locals: []types.Type{types.TypeI32()},
		Code:   instr.Marshal(fcode),
	}
	return program.New([]instr.Instruction{
		instr.MustNew(instr.STRUCT_NEW_DEFAULT, 0), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
	}, program.WithTypes(declared, equal), program.WithConstants(f))
}

// The loop adds f(i) for i < n. f(0) bridges three string ops with no
// native work between them; every other f(i) loops four times first,
// amortizing its bridges.
func amortized(t *testing.T) *program.Program {
	t.Helper()
	const n = 2000
	fb := instr.NewBuilder()
	work, loop, done := fb.Label(), fb.Label(), fb.Label()
	fb.Emit(instr.LOCAL_GET, 0).BrIf(work)
	fb.Emit(instr.CONST_GET, 1).Emit(instr.STRING_ENCODE_UTF32).Emit(instr.STRING_NEW_UTF32).Emit(instr.STRING_LEN).Emit(instr.RETURN)
	fb.Bind(work).Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 1)
	fb.Bind(loop)
	fb.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 4).Emit(instr.I32_GE_S).BrIf(done)
	fb.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	fb.Br(loop)
	fb.Bind(done).Emit(instr.CONST_GET, 1).Emit(instr.STRING_ENCODE_UTF32).Emit(instr.STRING_NEW_UTF32).Emit(instr.STRING_LEN).Emit(instr.RETURN)
	fcode, err := fb.Assemble()
	require.NoError(t, err)
	f := &types.Function{
		Typ:    &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}},
		Locals: []types.Type{types.TypeI32()},
		Code:   instr.Marshal(fcode),
	}

	b := instr.NewBuilder()
	header, exit, inner, innerDone := b.Label(), b.Label(), b.Label(), b.Label()
	b.Bind(header)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(n)).Emit(instr.I32_GE_S).BrIf(exit)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	b.Emit(instr.LOCAL_GET, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 1)
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 2)
	b.Bind(inner)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 4).Emit(instr.I32_GE_S).BrIf(innerDone)
	b.Emit(instr.LOCAL_GET, 2).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 2)
	b.Br(inner)
	b.Bind(innerDone)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(header)
	b.Bind(exit).Emit(instr.LOCAL_GET, 1)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithLocals(types.TypeI32(), types.TypeI32(), types.TypeI32()), program.WithConstants(f, types.String("ab")))
}

func servedCalls(t *testing.T) *program.Program {
	t.Helper()
	const runs = 16

	held := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
	held.Append(refuse()...)
	held.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.RETURN))
	served := types.NewFunctionBuilder(&types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}})
	served.Append(instr.MustNew(instr.I32_CONST, 0))
	for range 16 {
		served.Append(instr.MustNew(instr.LOCAL_GET, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL), instr.MustNew(instr.I32_ADD))
	}
	served.Append(instr.MustNew(instr.RETURN))

	b := instr.NewBuilder()
	b.Emit(instr.I32_CONST, 1).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithConstants(served.MustBuild(), held.MustBuild()))
}

func iterating(t *testing.T) *program.Program {
	t.Helper()
	const n = 600
	b := instr.NewBuilder()
	header, done := b.Label(), b.Label()
	b.Emit(instr.I32_CONST, 0).Emit(instr.LOCAL_SET, 0)
	b.Bind(header)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, uint64(n)).Emit(instr.I32_GE_S).BrIf(done)
	b.Emit(instr.I32_CONST, 0).Emit(instr.MAP_NEW_DEFAULT, 0).Emit(instr.MAP_ITER, 0).Emit(instr.DROP)
	b.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0)
	b.Br(header)
	b.Bind(done).Emit(instr.LOCAL_GET, 0)
	code, err := b.Assemble()
	require.NoError(t, err)
	return program.New(code, program.WithLocals(types.TypeI32()), program.WithTags(keysTag), program.WithTypes(types.NewMapType(types.TypeI32(), types.TypeI32())))
}

func resumer(t *testing.T) *program.Program {
	t.Helper()
	gen := types.NewFunctionBuilder(&types.FunctionType{Returns: []types.Type{types.TypeI32()}}).
		Append(instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.SUSPEND, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.I32_ADD), instr.MustNew(instr.RETURN)).MustBuild()
	fb := instr.NewBuilder()
	count, body, got := fb.Label(), fb.Label(), fb.Label()
	fb.Bind(count).Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 8).Emit(instr.I32_GE_S).BrIf(body)
	fb.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_CONST, 1).Emit(instr.I32_ADD).Emit(instr.LOCAL_SET, 0).Br(count)
	fb.Bind(body)
	fb.Emit(instr.LOCAL_GET, 1).Resume([]uint64{0}, got).Emit(instr.UNREACHABLE)
	fb.Bind(got).Emit(instr.LOCAL_SET, 1).Emit(instr.DROP).Emit(instr.I32_CONST, 41).Emit(instr.LOCAL_GET, 1).Resume(nil)
	fb.Emit(instr.LOCAL_GET, 0).Emit(instr.I32_ADD).Emit(instr.RETURN)
	fcode, err := fb.Assemble()
	require.NoError(t, err)
	f := &types.Function{
		Typ:  &types.FunctionType{Params: []types.Type{types.TypeI32(), types.NewContinuationType(gen.Typ)}, Returns: []types.Type{types.TypeI32()}},
		Code: instr.Marshal(fcode),
	}
	b := instr.NewBuilder()
	b.Append(refuse()...)
	b.Emit(instr.I32_CONST, 0).Emit(instr.CONST_GET, 1).Emit(instr.CONT_NEW).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	code, err := b.Assemble()
	require.NoError(t, err)
	tag := &types.Tag{Type: &types.FunctionType{Params: []types.Type{types.TypeI32()}, Returns: []types.Type{types.TypeI32()}}}
	return program.New(code, program.WithTypes(types.TypeI32()), program.WithTags(tag), program.WithConstants(f, gen))
}
