package task

import (
	"context"
	"errors"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

// completion is the outcome of a function that ran on its own goroutine.
type completion struct {
	future *future
	out    []types.Value
	err    error
	// vm and value are a submitted task's worker and the result in its heap.
	vm    *interp.Interpreter
	value types.Boxed
}

// errExited is the error of a function that ended its goroutine
// (runtime.Goexit) instead of returning.
var errExited = errors.New("task: function ended its goroutine")

// Blocking returns a host function that runs fn on its own goroutine and does
// not block the scheduler. Its guest type is func(typ.Params) ->
// cont[func() -> typ.Returns]: the guest calls it and resumes the result with
// no clause, so the task parks until fn returns, and the resume yields typ's
// returns or raises fn's error.
//
// A parameter and a return are one of i1, i8, i32, i64, f32, f64, and string;
// any other type is interp.ErrTypeMismatch. fn receives and returns Go values
// that no heap holds, so it shares nothing with the VM. Its context ends when
// the task is cancelled or the Run ends, and Run waits for fn to return.
//
// The resume suspends with task.Await, whose param needs room in the results
// the program's widest tag sizes, so the program MUST declare or link
// task.Await: a typ without returns in a program whose tags carry no param
// makes the resume interp.ErrStackOverflow before fn starts.
func Blocking(typ *types.FunctionType, fn func(ctx context.Context, params []types.Value) ([]types.Value, error)) (*interp.HostFunction, error) {
	for _, t := range append(append([]types.Type(nil), typ.Params...), typ.Returns...) {
		switch t.Kind() {
		case types.KindI1, types.KindI8, types.KindI32, types.KindI64, types.KindF32, types.KindF64:
		default:
			if !t.Equals(types.TypeString()) {
				return nil, interp.ErrTypeMismatch
			}
		}
	}
	body := &types.FunctionType{Returns: typ.Returns}
	return interp.NewHostFunction(&types.FunctionType{
		Params:  typ.Params,
		Returns: []types.Type{types.NewContinuationType(body)},
	}, func(i *interp.Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
		vals := make([]types.Value, len(params))
		for idx, param := range params {
			val, err := load(i.Heap(), param)
			if err != nil {
				return 0, nil, err
			}
			vals[idx] = val
		}
		var f *future
		addr, err := i.Alloc(interp.NewContinuation(body, func(i *interp.Interpreter, _, results []types.Boxed) (int, *types.Tag, error) {
			if f != nil {
				out, err := store(i, typ.Returns, f.out)
				return copy(results, out), nil, err
			}
			s := of(i)
			if s == nil {
				return 0, nil, interp.ErrUnhandledTag
			}
			if len(results) == 0 {
				return 0, nil, interp.ErrStackOverflow
			}
			pending, err := newFuture(i)
			if err != nil {
				return 0, nil, err
			}
			f = pending
			f.stop = launch(s, completion{future: f}, func(ctx context.Context, c *completion) {
				c.out, c.err = fn(ctx, vals)
			})
			results[0] = types.BoxRef(f.addr)
			return 1, Await, nil
		}))
		if err != nil {
			return 0, nil, err
		}
		results[0] = types.BoxRef(addr)
		return 1, nil, nil
	}), nil
}

// launch runs work on a new goroutine, which fills in c, and returns the cancel
// of the context work receives. The completion always reaches the scheduler
// through its inbox, also when work ends its goroutine, so the Run waits for
// work.
func launch(s *sched, c completion, work func(ctx context.Context, c *completion)) context.CancelFunc {
	ctx, stop := context.WithCancel(s.base)
	s.outstanding++
	go func() {
		defer stop()
		defer func() {
			if failure := recover(); failure != nil {
				panic(failure)
			}
			s.inbox <- c
		}()
		c.err = errExited
		work(ctx, &c)
	}()
	return stop
}

// load returns the Go value of a scalar or string parameter.
func load(h *types.Heap, param types.Boxed) (types.Value, error) {
	if param.Kind() != types.KindRef {
		return types.Unbox(param), nil
	}
	if val := h.At(param.Ref()); val != nil {
		return val, nil
	}
	return nil, interp.ErrTypeMismatch
}

// store boxes the returns of a function, one per type of types, allocating a
// wide i64 and a string on the heap. A value that is not of its type is
// interp.ErrTypeMismatch.
func store(i *interp.Interpreter, typs []types.Type, vals []types.Value) ([]types.Boxed, error) {
	if len(vals) != len(typs) {
		return nil, interp.ErrTypeMismatch
	}
	out := make([]types.Boxed, 0, len(vals))
	for idx, val := range vals {
		typ := typs[idx]
		boxed, inline := types.BoxValue(val)
		_, str := val.(types.String)
		var err error
		switch {
		case val == nil || val.Kind() != typ.Kind():
			err = interp.ErrTypeMismatch
		case inline:
		case typ.Kind() == types.KindI64 || str && typ.Equals(types.TypeString()):
			boxed, err = alloc(i, val)
		default:
			err = interp.ErrTypeMismatch
		}
		if err != nil {
			for _, b := range out {
				i.Heap().Release(b)
			}
			return nil, err
		}
		out = append(out, boxed)
	}
	return out, nil
}

// alloc puts val on the heap and returns the reference.
func alloc(i *interp.Interpreter, val types.Value) (types.Boxed, error) {
	addr, err := i.Alloc(val)
	return types.BoxRef(addr), err
}
