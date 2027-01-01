package interp

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/siyul-park/minivm/types"
)

// Codec converts Go values to and from VM values. WithCodec installs one on an
// interpreter; Marshal and Unmarshal delegate to it unchanged.
type Codec interface {
	Marshal(*Interpreter, any) (types.Value, error)
	Unmarshal(*Interpreter, types.Value, any) error
}

// Registry is the built-in Codec. It resolves one conversion per Go type,
// compiles reflection away on first use, and caches the result, so execution
// reads and writes Go memory through stored offsets rather than reflection.
//
// Registration happens during construction, so a Registry never changes after
// NewRegistry returns and may be shared by pooled interpreters.
type Registry struct {
	entries     map[reflect.Type]*conversion
	conversions sync.Map
}

// RegistryOption configures a Registry at construction. Only WithMarshaler and
// WithUnmarshaler produce one, so callers can name and collect options without
// reaching the unexported state they configure.
type RegistryOption func(*registry)

// registry collects registrations until NewRegistry freezes them.
type registry struct {
	entries map[reflect.Type]*conversion
}

// conversion is the compiled adapter for one Go type. It receives a live pointer
// for the call duration; value/box/set convert values and slots, while view
// preserves shared Go storage for pointer-backed values.
type conversion struct {
	typ  reflect.Type
	kind reflect.Kind
	vm   types.Type
	host bool

	value MarshalerFunc
	view  MarshalerFunc
	box   boxer
	set   UnmarshalerFunc
}

// field addresses one exported Go field through a compiled offset.
type field struct {
	name       string
	offset     uintptr
	conversion *conversion
}

// Errors the built-in codec reports.
var (
	ErrMarshalCycle           = errors.New("marshal cycle")
	ErrUnsupportedMarshalType = errors.New("unsupported marshal type")
	ErrInvalidUnmarshalTarget = errors.New("invalid unmarshal target")
	ErrValueOverflow          = errors.New("value overflow")
)

var (
	_ Codec = (*Registry)(nil)

	typeError   = reflect.TypeFor[error]()
	typeContext = reflect.TypeFor[context.Context]()
	typeValue   = reflect.TypeFor[types.Value]()

	typeVMMarshaler   = reflect.TypeFor[VMMarshaler]()
	typeVMUnmarshaler = reflect.TypeFor[VMUnmarshaler]()

	// runtimeTypes are VM types a Go value may hold directly. They
	// bypass structural compilation and pass through as themselves.
	runtimeTypes = map[reflect.Type]types.Type{
		reflect.TypeFor[types.I32]():    types.TypeI32(),
		reflect.TypeFor[types.I64]():    types.TypeI64(),
		reflect.TypeFor[types.F32]():    types.TypeF32(),
		reflect.TypeFor[types.F64]():    types.TypeF64(),
		reflect.TypeFor[types.Ref]():    types.TypeAny(),
		reflect.TypeFor[types.Boxed]():  types.TypeAny(),
		reflect.TypeFor[types.String](): types.TypeString(),
	}
)

// leaves holds the conversion of every primitive Go kind, indexed by that kind.
// Only the vm, value, box, and set fields are filled; compile copies them onto
// the conversion it is building. Selecting an entry once at compile time keeps
// value and set free of a per-read kind switch; a scalar box runs
// Encoder.scalar, which the register path calls directly.
var leaves = [...]conversion{
	reflect.Bool: {
		vm:    types.TypeI1(),
		value: func(_ *Encoder, p unsafe.Pointer) (types.Value, error) { return types.I1(*(*bool)(p)), nil },
		box:   boxScalar(reflect.Bool),
		set:   setBool,
	},
	reflect.Int8: {
		vm:    types.TypeI8(),
		value: func(_ *Encoder, p unsafe.Pointer) (types.Value, error) { return types.I8(*(*int8)(p)), nil },
		box:   boxScalar(reflect.Int8),
		set:   setSigned[int8](),
	},
	reflect.Int16: {
		vm:    types.TypeI32(),
		value: func(_ *Encoder, p unsafe.Pointer) (types.Value, error) { return types.I32(*(*int16)(p)), nil },
		box:   boxScalar(reflect.Int16),
		set:   setSigned[int16](),
	},
	reflect.Int32: {
		vm:    types.TypeI32(),
		value: func(_ *Encoder, p unsafe.Pointer) (types.Value, error) { return types.I32(*(*int32)(p)), nil },
		box:   boxScalar(reflect.Int32),
		set:   setSigned[int32](),
	},
	reflect.Int: {
		vm:    types.TypeI64(),
		value: func(_ *Encoder, p unsafe.Pointer) (types.Value, error) { return types.I64(*(*int)(p)), nil },
		box:   boxScalar(reflect.Int),
		set:   setSigned[int](),
	},
	reflect.Int64: {
		vm:    types.TypeI64(),
		value: func(_ *Encoder, p unsafe.Pointer) (types.Value, error) { return types.I64(*(*int64)(p)), nil },
		box:   boxScalar(reflect.Int64),
		set:   setSigned[int64](),
	},
	reflect.Uint8: {
		vm:    types.TypeI32(),
		value: func(_ *Encoder, p unsafe.Pointer) (types.Value, error) { return types.I32(*(*uint8)(p)), nil },
		box:   boxScalar(reflect.Uint8),
		set:   setUnsigned[uint8](),
	},
	reflect.Uint16: {
		vm:    types.TypeI32(),
		value: func(_ *Encoder, p unsafe.Pointer) (types.Value, error) { return types.I32(*(*uint16)(p)), nil },
		box:   boxScalar(reflect.Uint16),
		set:   setUnsigned[uint16](),
	},
	reflect.Uint32: {
		vm: types.TypeI32(),
		value: func(_ *Encoder, p unsafe.Pointer) (types.Value, error) {
			return types.I32(int32(*(*uint32)(p))), nil
		},
		box: boxScalar(reflect.Uint32),
		set: setUnsigned[uint32](),
	},
	reflect.Uint: {
		vm: types.TypeI64(),
		value: func(_ *Encoder, p unsafe.Pointer) (types.Value, error) {
			return types.I64(int64(*(*uint)(p))), nil
		},
		box: boxScalar(reflect.Uint),
		set: setUnsigned[uint](),
	},
	reflect.Uint64: {
		vm: types.TypeI64(),
		value: func(_ *Encoder, p unsafe.Pointer) (types.Value, error) {
			return types.I64(int64(*(*uint64)(p))), nil
		},
		box: boxScalar(reflect.Uint64),
		set: setUnsigned[uint64](),
	},
	reflect.Uintptr: {
		vm: types.TypeI64(),
		value: func(_ *Encoder, p unsafe.Pointer) (types.Value, error) {
			return types.I64(int64(*(*uintptr)(p))), nil
		},
		box: boxScalar(reflect.Uintptr),
		set: setUnsigned[uintptr](),
	},
	reflect.Float32: {
		vm:    types.TypeF32(),
		value: func(_ *Encoder, p unsafe.Pointer) (types.Value, error) { return types.F32(*(*float32)(p)), nil },
		box:   boxScalar(reflect.Float32),
		set:   setFloat[float32](),
	},
	reflect.Float64: {
		vm:    types.TypeF64(),
		value: func(_ *Encoder, p unsafe.Pointer) (types.Value, error) { return types.F64(*(*float64)(p)), nil },
		box:   boxScalar(reflect.Float64),
		set:   setFloat[float64](),
	},
	reflect.String: {
		vm:    types.TypeString(),
		value: func(_ *Encoder, p unsafe.Pointer) (types.Value, error) { return types.String(*(*string)(p)), nil },
		box: func(e *Encoder, p unsafe.Pointer) (types.Boxed, error) {
			return e.alloc(types.String(*(*string)(p)))
		},
		set: setString,
	},
}

var (
	complexF32 = types.NewStructType(
		types.NewStructField(types.TypeF32(), types.WithName("Real")),
		types.NewStructField(types.TypeF32(), types.WithName("Imag")),
	)
	complexF64 = types.NewStructType(
		types.NewStructField(types.TypeF64(), types.WithName("Real")),
		types.NewStructField(types.TypeF64(), types.WithName("Imag")),
	)
)

// WithMarshaler registers m as the conversion of Go type t into a VM value. vm
// is the VM type m produces; enclosing struct, array, and map layouts compile
// from it, so it must not vary per value.
func WithMarshaler(t reflect.Type, vm types.Type, m Marshaler) RegistryOption {
	return func(r *registry) {
		e := r.entry(t)
		e.vm = vm
		e.value = m.Marshal
	}
}

// WithUnmarshaler registers u as the conversion of a VM value into Go type t.
// It needs no VM type: the source value carries its own.
func WithUnmarshaler(t reflect.Type, u Unmarshaler) RegistryOption {
	return func(r *registry) { r.entry(t).set = u.Unmarshal }
}

// NewRegistry builds the built-in codec. Defaults for standard-library types
// install first, so an option naming the same Go type replaces one.
func NewRegistry(opts ...RegistryOption) *Registry {
	r := &registry{entries: make(map[reflect.Type]*conversion)}
	for _, opt := range defaults() {
		opt(r)
	}
	for _, opt := range opts {
		opt(r)
	}
	return &Registry{entries: r.entries}
}

// Marshal converts v to a VM value; a nil v marshals to null. It transfers the
// heap refs the value holds to the caller, so the caller MUST hand the value to
// Push, Alloc, or Store, or drop it with Alloc then Release. A value that holds
// no refs, such as a scalar, a string, a slice, a map, or a function, needs
// nothing. A panic in a conversion returns as an error.
func (r *Registry) Marshal(i *Interpreter, v any) (val types.Value, err error) {
	defer guard(&err)
	rv := reflect.ValueOf(v)
	if !rv.IsValid() {
		return types.Null, nil
	}
	c, err := r.conversion(rv.Type())
	if err != nil {
		return nil, err
	}
	holder := reflect.New(rv.Type())
	holder.Elem().Set(rv)
	defer runtime.KeepAlive(holder)

	e := r.encoder(i)
	defer func() {
		e.release()
		i.enc = e
	}()
	val, err = c.value(e, holder.UnsafePointer())
	if err != nil {
		val = nil
	}
	return val, err
}

// Unmarshal borrows val and writes a copy of it into dst, which holds no VM
// reference afterward. A Go func converted from a VM function calls val, so the
// caller keeps val alive for as long as it uses the func; declare a trailing
// error result on the func type, because without one a failed call panics. A
// panic in a conversion returns as an error. val may be a slot the guest handed over or a
// standalone value: the slot resolves here, once, so every compiled conversion
// sees the value it names. A container resolves its own elements, because a
// container holds slots however it was reached.
func (r *Registry) Unmarshal(i *Interpreter, val types.Value, dst any) (err error) {
	defer guard(&err)
	rv := reflect.ValueOf(dst)
	if !rv.IsValid() || rv.Kind() != reflect.Pointer || rv.IsNil() {
		return fmt.Errorf("%w: destination must be non-nil pointer", ErrInvalidUnmarshalTarget)
	}
	elem := rv.Type().Elem()
	c, err := r.conversion(elem)
	if err != nil {
		return err
	}
	value, err := standalone(i, val)
	if err != nil {
		return fmt.Errorf("unmarshal %T into %s: %w", val, elem, err)
	}
	d := r.decoder(i)
	err = c.set(d, value, rv.UnsafePointer())
	i.dec = d
	if err != nil {
		return fmt.Errorf("unmarshal %T into %s: %w", val, elem, err)
	}
	return nil
}

// conversion returns t's compiled form, building and caching it on first use.
// Every type the build reached is cached with it, so a type used only inside
// another one compiles once rather than once per referencing type. The set is
// published only after the build succeeds, because compile holds an incomplete
// conversion for every type still in flight.
func (r *Registry) conversion(t reflect.Type) (*conversion, error) {
	if p, ok := r.conversions.Load(t); ok {
		return p.(*conversion), nil
	}
	seen := make(map[reflect.Type]*conversion)
	p, err := r.compile(t, seen)
	if err != nil {
		return nil, err
	}
	for typ, c := range seen {
		r.conversions.LoadOrStore(typ, c)
	}
	actual, _ := r.conversions.LoadOrStore(t, p)
	return actual.(*conversion), nil
}

// compile resolves t by the first rule that matches: a registered entry, a type
// that converts itself, a VM runtime type, then the structural mapping. Only
// the rules that read the registry take it as a receiver; the rest are the
// conversion reading its own Go type. seen holds the compiled form of every
// type on the current path, so a recursive type reaches its own instead of
// compiling forever.
func (r *Registry) compile(t reflect.Type, seen map[reflect.Type]*conversion) (*conversion, error) {
	if p, ok := seen[t]; ok {
		return p, nil
	}
	if p, ok := r.conversions.Load(t); ok {
		return p.(*conversion), nil
	}

	p := &conversion{typ: t, vm: types.TypeAny()}
	seen[t] = p

	switch {
	case r.registered(p), p.converting(), p.native():
	default:
		if err := r.structure(p, seen); err != nil {
			delete(seen, t)
			return nil, err
		}
	}
	p.complete()
	return p, nil
}

// structure compiles the reflection mapping for t's kind.
func (r *Registry) structure(p *conversion, seen map[reflect.Type]*conversion) error {
	t := p.typ
	switch t.Kind() {
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32,
		reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr, reflect.Float32, reflect.Float64, reflect.String:
		l := leaves[t.Kind()]
		p.kind = t.Kind()
		p.vm, p.value, p.box, p.set = l.vm, l.value, l.box, l.set
		return nil

	case reflect.Interface:
		p.vm = types.TypeAny()
		p.value, p.box = marshalDynamic(t)
		p.set = unmarshalValue(t)
		return nil

	case reflect.Pointer:
		elem, err := r.compile(t.Elem(), seen)
		if err != nil {
			return err
		}
		p.vm = elem.vm
		p.value, p.box = marshalPointer(elem)
		p.set = unmarshalPointer(elem)
		return nil

	case reflect.Func:
		fn, err := r.function(t, seen)
		if err != nil {
			return err
		}
		p.vm = fn
		p.value = marshalFunc(t, fn)
		if t.PkgPath() == "iter" && strings.HasPrefix(t.Name(), "Seq[") {
			p.set = r.unmarshalSeq(t, t.In(0).In(0))
		} else {
			p.set = r.unmarshalFunc(t, fn)
		}
		return nil

	case reflect.Array, reflect.Slice:
		elem, err := r.compile(t.Elem(), seen)
		if err != nil {
			return err
		}
		at := types.NewArrayType(elem.vm)
		// A Go slice is a reference: its elements live somewhere the caller
		// still shares, so a copy drops every write. A Go array is a value and
		// copies faithfully; only a pointer to one asks for a view.
		copy := marshalArray(t, at, elem)
		p.vm = at
		p.views(copy, marshalHostArray(t, at, elem, copy), t.Kind() == reflect.Slice)
		p.set = unmarshalHost(t, unmarshalArray(t, elem))
		return nil

	case reflect.Map:
		key, err := r.compile(t.Key(), seen)
		if err != nil {
			return fmt.Errorf("map key type: %w", err)
		}
		elem, err := r.compile(t.Elem(), seen)
		if err != nil {
			return fmt.Errorf("map value type: %w", err)
		}
		mt := types.NewMapType(key.vm, elem.vm)
		// A Go map is a reference like a slice, so it is always a view. A
		// dynamic key carries no Go type of its own, so it decodes to the one
		// unmarshalKey names for its VM key kind; every other key type decodes
		// as itself.
		index := key.set
		if t.Key().Kind() == reflect.Interface && t.Key().NumMethod() == 0 {
			index = unmarshalKey
		}
		copy := marshalMap(t, mt, key, elem)
		p.vm = mt
		p.views(copy, marshalHostMap(t, mt, index, elem, copy), true)
		p.set = unmarshalHost(t, unmarshalMap(t, index, elem))
		return nil

	case reflect.Struct:
		vm, fields, err := r.layout(t, seen)
		if err != nil {
			return err
		}
		// Everything a copy can reproduce copies: a struct handed over by
		// value carries all of its state into the VM struct, and a method
		// that mutates that copy is Go value semantics rather than a loss.
		// Asking for a view is what a pointer means, and marshalPointer is
		// where that is answered.
		p.vm = vm
		p.views(marshalStruct(vm, fields), marshalHostStruct(t, vm, fields), opaque(t))
		p.set = unmarshalHost(t, unmarshalStruct(fields))
		return nil
	}
	return fmt.Errorf("%w: type=%s", ErrUnsupportedMarshalType, t)
}

// layout compiles a Go struct into a VM struct type: exported data fields in
// declaration order. A field whose type has no VM representation is skipped.
// One layout serves both forms of the struct, because a value and a pointer to
// it must report the same VM type.
func (r *Registry) layout(t reflect.Type, seen map[reflect.Type]*conversion) (*types.StructType, []field, error) {
	var slots []types.StructField
	var fields []field

	for idx := range t.NumField() {
		f := t.Field(idx)
		if f.PkgPath != "" {
			continue
		}
		child, err := r.compile(f.Type, seen)
		if err != nil {
			return nil, nil, fmt.Errorf("struct field %s: %w", f.Name, err)
		}
		slots = append(slots, types.NewStructField(child.vm, types.WithName(f.Name)))
		fields = append(fields, field{name: f.Name, offset: f.Offset, conversion: child})
	}
	return types.NewStructType(slots...), fields, nil
}

// function compiles a Go function signature into a VM function type. An exact
// context.Context parameter and a trailing error return stay on the host side,
// so they do not appear in the VM signature. Position does not matter for the
// context: a method expression carries its receiver first, and the context that
// follows is no less host-only for it.
func (r *Registry) function(t reflect.Type, seen map[reflect.Type]*conversion) (*types.FunctionType, error) {
	var params []types.Type
	for idx := range t.NumIn() {
		if t.In(idx) == typeContext {
			continue
		}
		p, err := r.compile(t.In(idx), seen)
		if err != nil {
			return nil, fmt.Errorf("function param %d: %w", idx, err)
		}
		params = append(params, p.vm)
	}
	outs := t.NumOut()
	if outs > 0 && t.Out(outs-1).Implements(typeError) {
		outs--
	}
	returns := make([]types.Type, outs)
	for idx := range returns {
		p, err := r.compile(t.Out(idx), seen)
		if err != nil {
			return nil, fmt.Errorf("function return %d: %w", idx, err)
		}
		returns[idx] = p.vm
	}
	return &types.FunctionType{Params: params, Returns: returns}, nil
}

// unmarshalFunc binds a VM function to a Go func of type t. The returned
// conversion keeps what it needs from the decoder that ran it, because the
// decoder is scratch a later conversion resets.
func (r *Registry) unmarshalFunc(t reflect.Type, fn *types.FunctionType) UnmarshalerFunc {
	failing := t.NumOut() > 0 && t.Out(t.NumOut()-1).Implements(typeError)
	return func(d *Decoder, val types.Value, p unsafe.Pointer) error {
		target, _ := d.interp.resolve(val)
		if typ := signature(target); typ == nil || !typ.Equals(fn) {
			return fmt.Errorf("%w: source=%T target=%s", ErrTypeMismatch, val, t)
		}
		// The conversion's decoder is scratch a later conversion resets, so the
		// call keeps a copy of it.
		copied := *d
		d = &copied
		call := reflect.MakeFunc(t, func(in []reflect.Value) []reflect.Value {
			out := make([]reflect.Value, t.NumOut())
			for idx := range out {
				out[idx] = reflect.Zero(t.Out(idx))
			}
			fail := func(err error) []reflect.Value {
				if !failing {
					panic(err)
				}
				out[len(out)-1] = reflect.ValueOf(err)
				return out
			}

			// A finalizer may not touch the heap, and encoding a param or taking
			// the callee a reference would, so refuse before either.
			if d.interp.closing > 0 {
				return fail(ErrHostCall)
			}

			ctx := context.Background()
			enc := &Encoder{interp: d.interp, registry: d.registry}
			defer enc.release()
			params := make([]types.Boxed, 0, len(fn.Params))
			for idx := range in {
				arg := in[idx]
				if t.In(idx) == typeContext {
					if caller, _ := arg.Interface().(context.Context); caller != nil {
						ctx = caller
					}
					continue
				}
				boxed, err := enc.slot(arg)
				if err != nil {
					return fail(fmt.Errorf("function param %d: %w", len(params), err))
				}
				params = append(params, boxed)
			}
			enc.give(params)

			// Invoke borrows the callee, so a callee val does not already name
			// gets a reference of its own for the call.
			callee, owned := types.Boxed(0), false
			if boxed, ok := val.(types.Boxed); ok {
				callee = boxed
			} else if addr := d.interp.owner(target); addr >= 0 {
				d.interp.heap.Inc(addr, 1)
				callee, owned = types.BoxRef(addr), true
			} else if addr, err := d.interp.Alloc(target); err == nil {
				callee, owned = types.BoxRef(addr), true
			} else {
				for _, param := range params {
					d.interp.heap.Release(param)
				}
				return fail(err)
			}
			// A Go func cannot suspend, so a suspension of the callee raises
			// ErrUnhandledTag where it suspended, as a guest's with no prompt
			// to reach, and the callee's handlers run. The buffer holds the
			// widest suspension, so every one comes back to be thrown at.
			returns := make([]types.Boxed, max(len(fn.Returns), d.interp.breadth+1))
			n, tag, err := d.interp.Invoke(ctx, callee, params, returns)
			for err == nil && tag != nil {
				cont := returns[n-1]
				for _, value := range returns[:n-1] {
					d.interp.heap.Release(value)
				}
				var exc int
				if exc, err = d.interp.Alloc(types.WrapError(ErrorCode(ErrUnhandledTag), ErrUnhandledTag)); err != nil {
					d.interp.heap.Release(cont)
					break
				}
				n, tag, err = d.interp.Throw(ctx, cont, types.BoxRef(exc), returns)
			}
			if owned {
				d.interp.heap.Release(callee)
			}
			if err != nil {
				return fail(err)
			}
			returns = returns[:n]
			defer func() {
				for _, value := range returns {
					d.interp.heap.Release(value)
				}
			}()
			for idx := range returns {
				result := reflect.New(t.Out(idx))
				if err := r.Unmarshal(d.interp, returns[idx], result.Interface()); err != nil {
					return fail(fmt.Errorf("function return %d: %w", idx, err))
				}
				out[idx] = result.Elem()
			}
			return out
		})
		reflect.NewAt(t, p).Elem().Set(call)
		return nil
	}
}

// unmarshalSeq binds a t of iter.Seq[elem] to the continuation val names. The
// Go func borrows the handle and hands Resume a reference of its own at the
// first step, then owns the latest continuation and hands it over at each. It
// resumes the continuation with no arguments: the tag of its first suspension
// fixes the element tag, which MUST carry one param, and each step yields that
// param. A return ends the sequence. A second range, another tag, or a failed
// resume or decode panics, since a Seq has no error result to carry it.
func (r *Registry) unmarshalSeq(t, elem reflect.Type) UnmarshalerFunc {
	return func(d *Decoder, val types.Value, p unsafe.Pointer) error {
		vm := d.interp
		loaded, addr := vm.resolve(val)
		if addr < 0 {
			addr = vm.owner(loaded)
		}
		cont, ok := loaded.(*Continuation)
		if !ok || addr < 0 {
			return fmt.Errorf("%w: source=%T target=%s", ErrTypeMismatch, val, t)
		}
		handle := types.BoxRef(addr)
		seq := reflect.MakeFunc(t, func(in []reflect.Value) []reflect.Value {
			// The loop runs inside the Run it was started from, if any, so that
			// Run's cancellation reaches every step.
			ctx := vm.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			item := reflect.New(elem)
			var tag *types.Tag
			// A step delivers its one param and the continuation, the end the
			// continuation's returns; the buffer holds the widest suspension,
			// so a tag of other params comes back to be refused.
			values := make([]types.Boxed, max(2, len(cont.Typ.Returns), vm.breadth+1))
			vm.heap.Retain(handle)
			for current := handle; ; {
				n, got, err := vm.Resume(ctx, current, nil, values)
				if err == nil && got != nil && (tag != nil && got != tag || len(got.Type.Params) != 1) {
					err = fmt.Errorf("%w: tag %s", ErrTypeMismatch, got)
				}
				if err != nil {
					for _, value := range values[:n] {
						vm.heap.Release(value)
					}
					panic(fmt.Errorf("iter: %w", err))
				}
				if got == nil {
					for _, value := range values[:n] {
						vm.heap.Release(value)
					}
					return nil
				}
				tag, current = got, values[1]
				item.Elem().SetZero()
				err = r.Unmarshal(vm, values[0], item.Interface())
				vm.heap.Release(values[0])
				if err != nil {
					vm.heap.Release(current)
					panic(fmt.Errorf("iter: %w", err))
				}
				if !in[0].Call([]reflect.Value{item.Elem()})[0].Bool() {
					vm.heap.Release(current)
					return nil
				}
			}
		})
		reflect.NewAt(t, p).Elem().Set(seq)
		return nil
	}
}

// registered copies a construction-time registration into p.
func (r *Registry) registered(p *conversion) bool {
	e, ok := r.entries[p.typ]
	if !ok {
		return false
	}
	p.vm, p.value, p.set = e.vm, e.value, e.set
	if p.vm == nil {
		p.vm = types.TypeAny()
	}
	return true
}

// encoder and decoder lend the interpreter's scratch, reset for one
// conversion; the caller gives it back by assigning it to enc or dec when the
// conversion is done. A nested conversion finds none and gets its own.
func (r *Registry) encoder(i *Interpreter) *Encoder {
	e := i.enc
	if e == nil {
		e = &Encoder{}
	}
	i.enc = nil
	e.reset(i, r)
	return e
}

func (r *Registry) decoder(i *Interpreter) *Decoder {
	d := i.dec
	if d == nil {
		d = &Decoder{}
	}
	i.dec = nil
	*d = Decoder{interp: i, registry: r}
	return d
}

func (r *registry) entry(t reflect.Type) *conversion {
	e, ok := r.entries[t]
	if !ok {
		e = &conversion{typ: t, vm: types.TypeAny()}
		r.entries[t] = e
	}
	return e
}

// converting resolves a type that implements the conversion on itself. The
// pointer method set is used in both directions, so a value-receiver
// MarshalVM is reached without copying the value out of its slot.
func (p *conversion) converting() bool {
	ptr := reflect.PointerTo(p.typ)
	marshals := ptr.Implements(typeVMMarshaler)
	unmarshals := ptr.Implements(typeVMUnmarshaler)
	if !marshals && !unmarshals {
		return false
	}
	if marshals {
		p.value = marshalConverting(p.typ)
	}
	if unmarshals {
		p.set = unmarshalConverting(p.typ)
	}
	return true
}

// native resolves a Go type that already holds a VM value.
func (p *conversion) native() bool {
	vm, ok := runtimeTypes[p.typ]
	if !ok {
		if !p.typ.Implements(typeValue) {
			return false
		}
		vm = types.TypeAny()
	}
	p.vm = vm
	p.value, p.box = marshalNative(p.typ, vm)
	p.set = unmarshalValue(p.typ)
	return true
}

// views installs a container's two marshaling forms and settles which one value
// takes. A Go value a copy cannot reproduce is its view, so every route in —
// standalone, slot, or through a pointer — reaches the same Go memory.
func (p *conversion) views(copy, view MarshalerFunc, host bool) {
	p.host, p.view, p.value = host, view, copy
	if host {
		p.value = view
	}
}

// complete fills the directions a resolution rule left open, so every compiled
// form is callable and an unsupported direction reports itself instead of
// panicking.
func (p *conversion) complete() {
	if p.value == nil {
		p.value = func(*Encoder, unsafe.Pointer) (types.Value, error) {
			return nil, fmt.Errorf("%w: type=%s", ErrUnsupportedMarshalType, p.typ)
		}
	}
	if p.box == nil {
		value, vm, copies := p.value, p.vm, copied(p.typ)
		p.box = func(e *Encoder, ptr unsafe.Pointer) (types.Boxed, error) {
			val, err := value(e, ptr)
			if err != nil {
				return 0, err
			}
			w, err := e.boxAs(val, vm)
			if err != nil || !copies {
				return w, err
			}
			// A reference the Marshaler returned keeps its form, and only an
			// object with both forms, not a view, is marked.
			switch val.(type) {
			case types.Boxed, types.Ref:
			default:
				if pointer, byValue := e.interp.heap.Forms(w); pointer && byValue {
					w = w.ToValue()
				}
			}
			return w, nil
		}
	}
	if p.set == nil {
		p.set = func(*Decoder, types.Value, unsafe.Pointer) error {
			return fmt.Errorf("%w: type=%s", ErrUnsupportedMarshalType, p.typ)
		}
	}
}

// unbox stores the scalar of the given kind and raw bits into the Go scalar at
// dst, without building a types.Value. It reports mismatched for a conversion
// that is not a primitive scalar, and the caller then converts through set,
// which reports why a scalar that did not fit failed.
func (p *conversion) unbox(kind types.Kind, bits uint64, dst unsafe.Pointer) fit {
	var status fit
	switch p.kind {
	case reflect.Bool:
		_, status = storeBool(kind, bits, dst)
	case reflect.Int8:
		_, status = storeSigned[int8](kind, bits, dst)
	case reflect.Int16:
		_, status = storeSigned[int16](kind, bits, dst)
	case reflect.Int32:
		_, status = storeSigned[int32](kind, bits, dst)
	case reflect.Int:
		_, status = storeSigned[int](kind, bits, dst)
	case reflect.Int64:
		_, status = storeSigned[int64](kind, bits, dst)
	case reflect.Uint8:
		_, status = storeUnsigned[uint8](kind, bits, dst)
	case reflect.Uint16:
		_, status = storeUnsigned[uint16](kind, bits, dst)
	case reflect.Uint32:
		_, status = storeUnsigned[uint32](kind, bits, dst)
	case reflect.Uint:
		_, status = storeUnsigned[uint](kind, bits, dst)
	case reflect.Uint64:
		_, status = storeUnsigned[uint64](kind, bits, dst)
	case reflect.Uintptr:
		_, status = storeUnsigned[uintptr](kind, bits, dst)
	case reflect.Float32:
		_, status = storeFloat[float32](kind, bits, dst)
	case reflect.Float64:
		_, status = storeFloat[float64](kind, bits, dst)
	default:
		return mismatched
	}
	return status
}

// keeps reports whether what p converts to may keep the pointer it converted
// from: a view does, and so may one nested in a copied struct or array.
func (p *conversion) keeps() bool {
	return p.host || copied(p.typ)
}

// copied reports whether a conversion of t copies a Go value, which makes the
// object a slot holds for it a value reference.
func copied(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Struct, reflect.Array, reflect.Complex64, reflect.Complex128:
		return true
	default:
		return false
	}
}

// opaque reports whether t carries state no VM struct slot holds. Such a value
// has no faithful copy, so the view is its only form.
func opaque(t reflect.Type) bool {
	for idx := range t.NumField() {
		if t.Field(idx).PkgPath != "" {
			return true
		}
	}
	return false
}

func uintBits(kind types.Kind, bits uint64) (uint64, bool) {
	switch kind {
	case types.KindI32:
		return uint64(uint32(bits)), true
	case types.KindI64:
		return bits, true
	default:
		return 0, false
	}
}

// defaults registers the standard-library types that have no direct VM kind.
// They take the same path as a user registration, so naming one of them in
// NewRegistry replaces it rather than layering on it.
func defaults() []RegistryOption {
	return []RegistryOption{
		WithMarshaler(reflect.TypeFor[time.Time](), types.TypeI64(), MarshalerFunc(
			func(_ *Encoder, p unsafe.Pointer) (types.Value, error) {
				return types.I64((*(*time.Time)(p)).UnixNano()), nil
			})),
		WithUnmarshaler(reflect.TypeFor[time.Time](), UnmarshalerFunc(
			func(_ *Decoder, val types.Value, p unsafe.Pointer) error {
				n, ok := asInt(val)
				if !ok {
					return fmt.Errorf("%w: source=%T target=time.Time", ErrTypeMismatch, val)
				}
				*(*time.Time)(p) = time.Unix(0, n)
				return nil
			})),
		WithMarshaler(reflect.TypeFor[complex64](), complexF32, MarshalerFunc(
			func(e *Encoder, p unsafe.Pointer) (types.Value, error) {
				c := *(*complex64)(p)
				return types.NewStruct(&e.interp.heap, complexF32, types.BoxF32(real(c)), types.BoxF32(imag(c))), nil
			})),
		WithUnmarshaler(reflect.TypeFor[complex64](), UnmarshalerFunc(
			func(d *Decoder, val types.Value, p unsafe.Pointer) error {
				c, err := complexOf(d, val)
				if err != nil {
					return err
				}
				if math.IsInf(float64(float32(real(c))), 0) || math.IsInf(float64(float32(imag(c))), 0) {
					return fmt.Errorf("%w: %v overflows complex64", ErrValueOverflow, c)
				}
				*(*complex64)(p) = complex64(c)
				return nil
			})),
		WithMarshaler(reflect.TypeFor[complex128](), complexF64, MarshalerFunc(
			func(e *Encoder, p unsafe.Pointer) (types.Value, error) {
				c := *(*complex128)(p)
				return types.NewStruct(&e.interp.heap, complexF64, types.BoxF64(real(c)), types.BoxF64(imag(c))), nil
			})),
		WithUnmarshaler(reflect.TypeFor[complex128](), UnmarshalerFunc(
			func(d *Decoder, val types.Value, p unsafe.Pointer) error {
				c, err := complexOf(d, val)
				if err != nil {
					return err
				}
				*(*complex128)(p) = c
				return nil
			})),
	}
}

// asInt, asUint, and asFloat read a scalar VM value as the Go number a
// conversion writes. asUint keeps the raw bits an unsigned Go value was stored
// as, which is what makes its round trip through a signed VM slot exact.
func asInt(val types.Value) (int64, bool) {
	kind, bits, ok := bitsOf(val)
	if !ok {
		return 0, false
	}
	return intBits(kind, bits)
}

func intBits(kind types.Kind, bits uint64) (int64, bool) {
	switch kind {
	case types.KindI32:
		return int64(int32(bits)), true
	case types.KindI64:
		return int64(bits), true
	default:
		return 0, false
	}
}

// complexOf reads the {Real, Imag} struct both complex registrations produce.
func complexOf(d *Decoder, val types.Value) (complex128, error) {
	value, err := standalone(d.interp, val)
	if err != nil {
		return 0, err
	}
	st, ok := value.(*types.Struct)
	if !ok {
		return 0, fmt.Errorf("%w: source=%T", ErrTypeMismatch, value)
	}
	re, reOK := asFloat(st.FieldByName("Real"))
	im, imOK := asFloat(st.FieldByName("Imag"))
	if !reOK || !imOK {
		return 0, fmt.Errorf("%w: source=%s", ErrTypeMismatch, st.Typ)
	}
	return complex(re, im), nil
}

func asFloat(val types.Value) (float64, bool) {
	kind, bits, ok := bitsOf(val)
	if !ok {
		return 0, false
	}
	return floatBits(kind, bits)
}

func floatBits(kind types.Kind, bits uint64) (float64, bool) {
	switch kind {
	case types.KindF32:
		return float64(math.Float32frombits(uint32(bits))), true
	case types.KindF64:
		return math.Float64frombits(bits), true
	default:
		return 0, false
	}
}

// bitsOf reduces a scalar VM value to the kind and raw bits it carries.
func bitsOf(val types.Value) (types.Kind, uint64, bool) {
	switch v := val.(type) {
	case types.I1:
		if v {
			return types.KindI32, 1, true
		}
		return types.KindI32, 0, true
	case types.I8:
		return types.KindI32, uint64(uint32(int32(v))), true
	case types.I32:
		return types.KindI32, uint64(uint32(v)), true
	case types.I64:
		return types.KindI64, uint64(v), true
	case types.F32:
		return types.KindF32, uint64(math.Float32bits(float32(v))), true
	case types.F64:
		return types.KindF64, math.Float64bits(float64(v)), true
	case types.Boxed:
		return boxedBits(v)
	}
	return 0, 0, false
}

// boxedBits is bitsOf for a slot, which needs no types.Value to be read.
func boxedBits(v types.Boxed) (types.Kind, uint64, bool) {
	switch v.Kind() {
	case types.KindI32, types.KindI8, types.KindI1:
		return types.KindI32, uint64(uint32(v.I32())), true
	case types.KindI64:
		return types.KindI64, uint64(v.I64()), true
	case types.KindF32:
		return types.KindF32, uint64(math.Float32bits(v.F32())), true
	case types.KindF64:
		return types.KindF64, math.Float64bits(v.F64()), true
	}
	return 0, 0, false
}

// boxScalar is the boxer of the primitive Go scalar kind k.
func boxScalar(k reflect.Kind) boxer {
	return func(e *Encoder, p unsafe.Pointer) (types.Boxed, error) { return e.scalar(k, p) }
}

// standalone follows a value to the one it stands for, so a caller that accepts any
// VM value sees a standalone one however the source stored it. It is the
// borrowing counterpart of unbox: the heap value it reports stays owned by the
// slot that named it.
func standalone(i *Interpreter, val types.Value) (types.Value, error) {
	boxed, ok := val.(types.Boxed)
	if !ok {
		return val, nil
	}
	if boxed.Kind() != types.KindRef {
		return types.Unbox(boxed), nil
	}
	out, err := i.Load(boxed.Ref())
	if err != nil {
		return nil, fmt.Errorf("load ref %d: %w", boxed.Ref(), err)
	}
	return out, nil
}
