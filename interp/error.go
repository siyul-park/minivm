package interp

import (
	"errors"
	"fmt"
	"strings"
	"weak"

	"github.com/siyul-park/minivm/types"
)

// RuntimeError wraps a guest execution failure with the VM call stack at the
// point of failure. Frames are innermost first.
type RuntimeError struct {
	Err    error
	Frames []types.Frame
}

// ReleaseError is a failure of host code that the release of a host value ran:
// a Close that panicked, or a Refs that did or that named no slot. It ends the
// Run, and no guest handler sees it.
type ReleaseError struct {
	// Op is "close" or "refs", and Type the Go type of the value.
	Op, Type string
	Err      error
	// vm does not keep the interpreter alive for as long as the error is.
	vm weak.Pointer[Interpreter]
}

// escape carries a throw that found no handler, or a suspend that found no
// prompt, above the floor out of the dispatch loop. dispatch's recover turns it
// into the returned error without searching again, releasing exc, the thrown
// value's one reference; engine.bridgeCall, which frees the frames below the
// floor, runs retry, the search again from where it stopped.
type escape struct {
	err   error
	exc   types.Boxed
	retry func()
}

// TrapCode values are the types.ErrorCode a guest handler sees for the
// matching Err sentinel; TrapCodeHostError covers every other Go error.
const (
	TrapCodeUnknownOpcode        types.ErrorCode = -1
	TrapCodeUnreachableExecuted  types.ErrorCode = -2
	TrapCodeSegmentationFault    types.ErrorCode = -3
	TrapCodeStackOverflow        types.ErrorCode = -4
	TrapCodeStackUnderflow       types.ErrorCode = -5
	TrapCodeFrameOverflow        types.ErrorCode = -6
	TrapCodeFrameUnderflow       types.ErrorCode = -7
	TrapCodeTypeMismatch         types.ErrorCode = -8
	TrapCodeDivideByZero         types.ErrorCode = -9
	TrapCodeIndexOutOfRange      types.ErrorCode = -10
	TrapCodeFuelExhausted        types.ErrorCode = -11
	TrapCodeHeapExhausted        types.ErrorCode = -12
	TrapCodeContinuationConsumed types.ErrorCode = -13
	TrapCodeUncaughtException    types.ErrorCode = -14
	TrapCodeHostError            types.ErrorCode = -15
	TrapCodeContinuationRunning  types.ErrorCode = -16
	TrapCodeUnhandledTag         types.ErrorCode = -17
	TrapCodeCompareLimit         types.ErrorCode = -18
)

// Err sentinels are the semantic failures execution reports.
var (
	ErrUnknownOpcode        = errors.New("unknown opcode")
	ErrUnreachableExecuted  = errors.New("unreachable executed")
	ErrSegmentationFault    = errors.New("segmentation fault")
	ErrStackOverflow        = errors.New("stack overflow")
	ErrStackUnderflow       = errors.New("stack underflow")
	ErrFrameOverflow        = errors.New("frame overflow")
	ErrFrameUnderflow       = errors.New("frame underflow")
	ErrTypeMismatch         = errors.New("type mismatch")
	ErrDivideByZero         = errors.New("divide by zero")
	ErrIndexOutOfRange      = errors.New("index out of range")
	ErrFuelExhausted        = errors.New("fuel exhausted")
	ErrHeapExhausted        = errors.New("heap exhausted")
	ErrContinuationConsumed = errors.New("continuation consumed")
	ErrContinuationRunning  = errors.New("continuation running")
	ErrUnhandledTag         = errors.New("unhandled tag")
	// ErrInterpreterBusy is returned by a func Unmarshal bound to a VM function
	// when Run is active and no host function is running, such as from another
	// goroutine or a hook. Inside a host function the call runs nested instead.
	ErrInterpreterBusy = errors.New("interpreter busy")
	// ErrHostCall is returned by SetLocal while a host function runs, and by
	// SetLocal and SetGlobal while a finalizer runs: host code MUST NOT write
	// its caller's locals, and a finalizer MUST NOT write globals either.
	ErrHostCall          = errors.New("host call writes caller state")
	ErrUncaughtException = errors.New("uncaught exception")
)

var errorCodes = []struct {
	err  error
	code types.ErrorCode
}{
	{ErrUnknownOpcode, TrapCodeUnknownOpcode},
	{ErrUnreachableExecuted, TrapCodeUnreachableExecuted},
	{ErrSegmentationFault, TrapCodeSegmentationFault},
	{ErrStackOverflow, TrapCodeStackOverflow},
	{ErrStackUnderflow, TrapCodeStackUnderflow},
	{ErrFrameOverflow, TrapCodeFrameOverflow},
	{ErrFrameUnderflow, TrapCodeFrameUnderflow},
	{ErrTypeMismatch, TrapCodeTypeMismatch},
	{ErrDivideByZero, TrapCodeDivideByZero},
	{ErrIndexOutOfRange, TrapCodeIndexOutOfRange},
	{ErrFuelExhausted, TrapCodeFuelExhausted},
	{ErrHeapExhausted, TrapCodeHeapExhausted},
	{ErrContinuationConsumed, TrapCodeContinuationConsumed},
	{ErrContinuationRunning, TrapCodeContinuationRunning},
	{ErrUnhandledTag, TrapCodeUnhandledTag},
	{types.ErrCompareLimit, TrapCodeCompareLimit},
	{ErrUncaughtException, TrapCodeUncaughtException},
}

// ErrorCode maps err to the types.ErrorCode a guest handler observes: the code
// of a thrown Error, a TrapCode for an execution sentinel, or TrapCodeHostError.
func ErrorCode(err error) types.ErrorCode {
	if err == nil {
		return types.ErrorCodeNone
	}
	var exc *types.Error
	if errors.As(err, &exc) {
		return exc.Code()
	}
	var runtimeErr *RuntimeError
	if errors.As(err, &runtimeErr) {
		err = runtimeErr.Err
	}
	for _, ec := range errorCodes {
		if errors.Is(err, ec.err) {
			return ec.code
		}
	}
	return TrapCodeHostError
}

// Of reports whether i released the value. A failure of another interpreter,
// which a host function may run and return the error of, is a host error to i.
func (e *ReleaseError) Of(i *Interpreter) bool {
	return e.vm == weak.Make(i)
}
func (e *RuntimeError) Error() string {
	if e == nil {
		return "<nil>"
	}
	msg := "<nil>"
	if e.Err != nil {
		msg = e.Err.Error()
	}
	if len(e.Frames) == 0 {
		return msg
	}

	var b strings.Builder
	b.WriteString(msg)
	for idx, f := range e.Frames {
		if idx == 0 {
			fmt.Fprintf(&b, ": fn=%d ip=%d", f.Func, f.IP)
			continue
		}
		fmt.Fprintf(&b, " <- fn=%d ip=%d", f.Func, f.IP)
	}
	return b.String()
}

func (e *RuntimeError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func (e *ReleaseError) Error() string {
	return fmt.Sprintf("%s of %s: %v", e.Op, e.Type, e.Err)
}

func (e *ReleaseError) Unwrap() error {
	return e.Err
}
