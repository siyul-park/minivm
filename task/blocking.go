package task

import (
	"context"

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
			f = &future{}
			addr, err := i.Alloc(f)
			if err != nil {
				return 0, nil, err
			}
			f.addr = addr
			f.stop = launch(s, func(ctx context.Context) completion {
				out, err := fn(ctx, vals)
				return completion{future: f, out: out, err: err}
			})
			results[0] = types.BoxRef(addr)
			return 1, Await, nil
		}))
		if err != nil {
			return 0, nil, err
		}
		results[0] = types.BoxRef(addr)
		return 1, nil, nil
	}), nil
}

// launch runs work on a new goroutine, whose completion reaches the scheduler
// through its inbox, and returns the cancel of the context work receives. The
// Run waits for work to return.
func launch(s *sched, work func(ctx context.Context) completion) context.CancelFunc {
	ctx, stop := context.WithCancel(s.base)
	s.outstanding++
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer stop()
		c := work(ctx)
		select {
		case s.inbox <- c:
		case <-s.base.Done():
		}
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
// wide i64 and a string on the heap. A value that is not a Go value of its type
// is interp.ErrTypeMismatch.
func store(i *interp.Interpreter, typs []types.Type, vals []types.Value) ([]types.Boxed, error) {
	if len(vals) != len(typs) {
		return nil, interp.ErrTypeMismatch
	}
	out := make([]types.Boxed, 0, len(vals))
	for idx, val := range vals {
		typ := typs[idx]
		var boxed types.Boxed
		var err error
		switch v := val.(type) {
		case types.I1:
			boxed, err = types.BoxI1(bool(v)), kindErr(typ, types.KindI1)
		case types.I8:
			boxed, err = types.BoxI8(int8(v)), kindErr(typ, types.KindI8)
		case types.I32:
			boxed, err = types.BoxI32(int32(v)), kindErr(typ, types.KindI32)
		case types.I64:
			if err = kindErr(typ, types.KindI64); err == nil {
				boxed = types.BoxI64(int64(v))
				if !types.IsBoxable(int64(v)) {
					boxed, err = alloc(i, v)
				}
			}
		case types.F32:
			boxed, err = types.BoxF32(float32(v)), kindErr(typ, types.KindF32)
		case types.F64:
			boxed, err = types.BoxF64(float64(v)), kindErr(typ, types.KindF64)
		case types.String:
			err = interp.ErrTypeMismatch
			if typ.Equals(types.TypeString()) {
				boxed, err = alloc(i, v)
			}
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

// kindErr is interp.ErrTypeMismatch unless typ is of kind.
func kindErr(typ types.Type, kind types.Kind) error {
	if typ.Kind() != kind {
		return interp.ErrTypeMismatch
	}
	return nil
}

// alloc puts val on the heap and returns the reference.
func alloc(i *interp.Interpreter, val types.Value) (types.Boxed, error) {
	addr, err := i.Alloc(val)
	return types.BoxRef(addr), err
}
