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
	}, func(i *interp.Interpreter, params, results []types.Boxed) error {
		vals := make([]types.Value, len(params))
		for idx, param := range params {
			val, err := load(i.Heap(), param)
			if err != nil {
				return err
			}
			vals[idx] = val
		}
		var f *future
		addr, err := i.Alloc(interp.NewContinuation(body, func(i *interp.Interpreter, _, results []types.Boxed) ([]types.Boxed, *types.Tag, error) {
			if f != nil {
				out, err := store(i, typ.Returns, f.out)
				return append(results, out...), nil, err
			}
			s := of(i)
			if s == nil {
				return nil, nil, interp.ErrUnhandledTag
			}
			f = &future{}
			addr, err := i.Alloc(f)
			if err != nil {
				return nil, nil, err
			}
			f.addr = addr
			launch(s, f, fn, vals)
			return append(results, types.BoxRef(addr)), Await, nil
		}))
		results[0] = types.BoxRef(addr)
		return err
	}), nil
}

// launch runs fn over vals on a new goroutine, whose completion reaches the
// scheduler through its inbox. f.stop ends fn's context.
func launch(s *sched, f *future, fn func(ctx context.Context, params []types.Value) ([]types.Value, error), vals []types.Value) {
	ctx, stop := context.WithCancel(s.base)
	f.stop = stop
	s.outstanding++
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer stop()
		out, err := fn(ctx, vals)
		select {
		case s.inbox <- completion{future: f, out: out, err: err}:
		case <-s.base.Done():
		}
	}()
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
// wide i64 and a string on the heap.
func store(i *interp.Interpreter, typs []types.Type, vals []types.Value) ([]types.Boxed, error) {
	if len(vals) != len(typs) {
		return nil, interp.ErrTypeMismatch
	}
	out := make([]types.Boxed, 0, len(vals))
	for idx, val := range vals {
		boxed, err := box(i, typs[idx], val)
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

// box returns val as a word of type typ, or interp.ErrTypeMismatch when val is
// not a Go value of typ.
func box(i *interp.Interpreter, typ types.Type, val types.Value) (types.Boxed, error) {
	switch v := val.(type) {
	case types.I1:
		if typ.Kind() == types.KindI1 {
			return types.BoxI1(bool(v)), nil
		}
	case types.I8:
		if typ.Kind() == types.KindI8 {
			return types.BoxI8(int8(v)), nil
		}
	case types.I32:
		if typ.Kind() == types.KindI32 {
			return types.BoxI32(int32(v)), nil
		}
	case types.I64:
		if typ.Kind() == types.KindI64 && types.IsBoxable(int64(v)) {
			return types.BoxI64(int64(v)), nil
		} else if typ.Kind() == types.KindI64 {
			return alloc(i, v)
		}
	case types.F32:
		if typ.Kind() == types.KindF32 {
			return types.BoxF32(float32(v)), nil
		}
	case types.F64:
		if typ.Kind() == types.KindF64 {
			return types.BoxF64(float64(v)), nil
		}
	case types.String:
		if typ.Equals(types.TypeString()) {
			return alloc(i, v)
		}
	}
	return 0, interp.ErrTypeMismatch
}

// alloc puts val on the heap and returns the reference.
func alloc(i *interp.Interpreter, val types.Value) (types.Boxed, error) {
	addr, err := i.Alloc(val)
	return types.BoxRef(addr), err
}
