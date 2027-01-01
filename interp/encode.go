package interp

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"sync"
	"unsafe"

	"github.com/siyul-park/minivm/internal/abi"
	"github.com/siyul-park/minivm/types"
)

// Marshaler converts values of one Go type into VM values. Register one with
// WithMarshaler to override how the built-in codec handles that type. A
// types.Boxed reference it returns is lent: a container built from it retains
// it. A Marshaler that made a value returns the value itself, not a reference
// it allocated, which nobody would release. For a struct, array, or complex type
// that value becomes a value reference, so it MUST be fresh: one the VM can also
// change elsewhere is returned as a types.Boxed in the form it is to have.
type Marshaler interface {
	// Marshal converts the value at p. p addresses a live Go value of the
	// registered type and is valid only for the duration of the call.
	Marshal(*Encoder, unsafe.Pointer) (types.Value, error)
}

// MarshalerFunc adapts a function to Marshaler.
type MarshalerFunc func(*Encoder, unsafe.Pointer) (types.Value, error)

// VMMarshaler lets a Go type convert itself. The registry compiles an
// implementing type into a Marshaler and resolves it ahead of the structural
// mapping.
type VMMarshaler interface {
	MarshalVM(*Encoder) (types.Value, error)
}

// Encoder is one marshal conversion in flight. A Marshaler uses it to reach the
// interpreter and to convert the dependencies of the value it owns, so nested
// conversion always runs through the codec that started the call.
type Encoder struct {
	interp   *Interpreter
	registry *Registry
	seen     map[visit]bool
	// owned holds the references the conversion took, all released at its end:
	// what it built counts its own.
	owned []int
	// words is a stack of the words converted for the containers under way. A
	// container is built once every word of it is converted, so a conversion
	// that fails leaves none that counts.
	words []types.Boxed
}

// visit is one Go value being converted: a slice and its first element share an
// address, so the address alone does not name it.
type visit struct {
	ptr unsafe.Pointer
	typ reflect.Type
}

// extent reports the base pointer and length of the Go array or slice at p.
type extent func(unsafe.Pointer) (unsafe.Pointer, int)

// boxer writes the Go value at p into a VM slot. It has no public counterpart
// because a registered Marshaler produces a standalone value and the codec
// derives the slot form from it.
type boxer func(*Encoder, unsafe.Pointer) (types.Boxed, error)

// sliceHeader mirrors the runtime layout of a Go slice, so a compiled conversion
// reaches the elements without materializing a reflect.Value per access.
type sliceHeader struct {
	data unsafe.Pointer
	len  int
	cap  int
}

// callFrame is the scratch one call of a wrapped Go func needs: the argument
// slots the params decode into, the argument list handed to reflect, and the
// holders the results are read from, and the Decoder and Encoder the call
// converts with. The interpreter's shared pair cannot serve: a conversion may
// call back into the VM, and that nested call needs a pair of its own. A frame
// is built once per signature and
// recycled, so a call allocates none of it.
type callFrame struct {
	in      []reflect.Value
	args    []reflect.Value
	holders []reflect.Value
	dec     Decoder
	enc     Encoder
}

// Marshal converts a value to its encoded form.
func (f MarshalerFunc) Marshal(e *Encoder, p unsafe.Pointer) (types.Value, error) {
	return f(e, p)
}

// Interp returns the interpreter this conversion runs against.
func (e *Encoder) Interp() *Interpreter {
	return e.interp
}

// Encode converts the Go value of type t at p, resolving t through the same
// codec that started the conversion.
func (e *Encoder) Encode(t reflect.Type, p unsafe.Pointer) (types.Value, error) {
	c, err := e.registry.conversion(t)
	if err != nil {
		return nil, err
	}
	return c.value(e, p)
}

// marshalConverting calls the type's own MarshalVM through the pointer method
// set, so a value receiver is reached without copying the value out of its slot.
func marshalConverting(t reflect.Type) MarshalerFunc {
	return func(e *Encoder, p unsafe.Pointer) (types.Value, error) {
		return reflect.NewAt(t, p).Interface().(VMMarshaler).MarshalVM(e)
	}
}

// marshalNative passes a Go value that already holds a VM value through. A
// standalone conversion resolves a reference it carries so the caller sees the
// value itself; a slot keeps the word, and so its form.
func marshalNative(t reflect.Type, vm types.Type) (MarshalerFunc, boxer) {
	load := func(p unsafe.Pointer) types.Value {
		val, ok := reflect.NewAt(t, p).Elem().Interface().(types.Value)
		if rv := reflect.ValueOf(val); !ok || rv.Kind() == reflect.Pointer && rv.IsNil() {
			return types.Null
		}
		return val
	}
	value := func(e *Encoder, p unsafe.Pointer) (types.Value, error) {
		return standalone(e.interp, load(p))
	}
	return value, func(e *Encoder, p unsafe.Pointer) (types.Boxed, error) {
		return e.boxAs(load(p), vm)
	}
}

// marshalDynamic converts through the concrete type an interface slot holds. A
// slot takes the form of that type's own slot, which the converted value alone
// no longer names.
func marshalDynamic(t reflect.Type) (MarshalerFunc, boxer) {
	value := func(e *Encoder, p unsafe.Pointer) (types.Value, error) {
		rv := reflect.NewAt(t, p).Elem()
		if rv.IsNil() {
			return types.Null, nil
		}
		elem := rv.Elem()
		holder := reflect.New(elem.Type())
		holder.Elem().Set(elem)
		return e.Encode(elem.Type(), holder.UnsafePointer())
	}
	return value, func(e *Encoder, p unsafe.Pointer) (types.Boxed, error) {
		rv := reflect.NewAt(t, p).Elem()
		if rv.IsNil() {
			return types.BoxedNull, nil
		}
		return e.slot(rv.Elem())
	}
}

// marshalPointer follows a pointer, refusing one that reaches itself.
//
// A pointer to a value the codec can view is the caller asking for a reference,
// so it produces that view rather than a copy: copying would drop exactly the
// aliasing that made the caller pass a pointer. A view is shallow, so it cannot
// reach itself and needs no cycle check.
func marshalPointer(elem *conversion) (MarshalerFunc, boxer) {
	if elem.view != nil {
		value := func(e *Encoder, p unsafe.Pointer) (types.Value, error) {
			target := *(*unsafe.Pointer)(p)
			if target == nil {
				return types.Null, nil
			}
			return elem.view(e, target)
		}
		return value, func(e *Encoder, p unsafe.Pointer) (types.Boxed, error) {
			val, err := value(e, p)
			if err != nil {
				return 0, err
			}
			return e.ref(val)
		}
	}
	value := func(e *Encoder, p unsafe.Pointer) (types.Value, error) {
		target := *(*unsafe.Pointer)(p)
		if target == nil {
			return types.Null, nil
		}
		v := visit{target, elem.typ}
		if !e.enter(v) {
			return nil, fmt.Errorf("%w: %s", ErrMarshalCycle, elem.typ)
		}
		defer e.leave(v)
		return elem.value(e, target)
	}
	return value, func(e *Encoder, p unsafe.Pointer) (types.Boxed, error) {
		target := *(*unsafe.Pointer)(p)
		if target == nil {
			return types.BoxedNull, nil
		}
		v := visit{target, elem.typ}
		if !e.enter(v) {
			return 0, fmt.Errorf("%w: %s", ErrMarshalCycle, elem.typ)
		}
		defer e.leave(v)
		// A pointer stays a pointer when its pointee is copied, so the box of
		// the pointee, which marks a value, is skipped. elem is read here
		// because a recursive type is still being compiled above.
		if copied(elem.typ) || elem.typ.Kind() == reflect.Interface {
			val, err := elem.value(e, target)
			if err != nil {
				return 0, err
			}
			return e.boxAs(val, elem.vm)
		}
		return elem.box(e, target)
	}
}

// marshalFunc exposes a Go function value as a bound VM function.
func marshalFunc(t reflect.Type, typ *types.FunctionType) MarshalerFunc {
	return func(e *Encoder, p unsafe.Pointer) (types.Value, error) {
		fn := reflect.NewAt(t, p).Elem()
		if fn.IsNil() {
			return types.Null, nil
		}
		return e.wrap(fn, typ), nil
	}
}

// marshalStruct writes exported fields into a VM struct.
func marshalStruct(vm *types.StructType, fields []field) MarshalerFunc {
	return func(e *Encoder, p unsafe.Pointer) (types.Value, error) {
		base := len(e.words)
		defer func() { e.words = e.words[:base] }()
		for _, f := range fields {
			boxed, err := f.conversion.box(e, unsafe.Add(p, f.offset))
			if err != nil {
				return nil, fmt.Errorf("struct field %s: %w", f.name, err)
			}
			e.words = append(e.words, boxed)
		}
		return types.NewStruct(&e.interp.heap, vm, e.words[base:]...), nil
	}
}

// marshalHostStruct exposes the Go struct at p as a live view instead of copying
// it. The view keeps p after the call returns, which is what makes it live: an
// unsafe.Pointer is pointer-shaped to the GC, so the Go struct stays alive for
// as long as the VM holds the view.
func marshalHostStruct(t reflect.Type, vm *types.StructType, fields []field) MarshalerFunc {
	return func(e *Encoder, p unsafe.Pointer) (types.Value, error) {
		return &HostStruct{typ: vm, fields: fields, registry: e.registry, rtyp: t, ptr: p}, nil
	}
}

func marshalHostArray(t reflect.Type, vm *types.ArrayType, elem *conversion, copy MarshalerFunc) MarshalerFunc {
	bounds, stride := extentOf(t), t.Elem().Size()
	return func(e *Encoder, p unsafe.Pointer) (types.Value, error) {
		return &HostArray{
			typ: vm, elem: elem, copy: copy, registry: e.registry,
			bounds: bounds, stride: stride, rtyp: t, ptr: p,
		}, nil
	}
}

func marshalHostMap(t reflect.Type, vm *types.MapType, index UnmarshalerFunc, elem *conversion, copy MarshalerFunc) MarshalerFunc {
	return func(e *Encoder, p unsafe.Pointer) (types.Value, error) {
		return &HostMap{typ: vm, index: index, elem: elem, copy: copy, registry: e.registry, rtyp: t, ptr: p}, nil
	}
}

// marshalArray converts a Go array or slice into the array of its element type,
// a typed array for a scalar one. A plain scalar Go element is read straight from
// memory, by a reader chosen at compile time; anything else converts element by
// element, where an element can reach the container again and the walk has to
// refuse the cycle.
func marshalArray(t reflect.Type, at *types.ArrayType, elem *conversion) MarshalerFunc {
	bounds, stride := extentOf(t), t.Elem().Size()
	switch elem.kind {
	case reflect.Bool:
		return typedArray(bounds, stride, func(p unsafe.Pointer) bool { return *(*bool)(p) })
	case reflect.Int8:
		return typedArray(bounds, stride, func(p unsafe.Pointer) int8 { return *(*int8)(p) })
	case reflect.Uint8:
		return typedArray(bounds, stride, func(p unsafe.Pointer) int32 { return int32(*(*uint8)(p)) })
	case reflect.Int16:
		return typedArray(bounds, stride, func(p unsafe.Pointer) int32 { return int32(*(*int16)(p)) })
	case reflect.Int32:
		return typedArray(bounds, stride, func(p unsafe.Pointer) int32 { return *(*int32)(p) })
	case reflect.Uint16:
		return typedArray(bounds, stride, func(p unsafe.Pointer) int32 { return int32(*(*uint16)(p)) })
	case reflect.Uint32:
		return typedArray(bounds, stride, func(p unsafe.Pointer) int32 { return int32(*(*uint32)(p)) })
	case reflect.Int:
		return typedArray(bounds, stride, func(p unsafe.Pointer) int64 { return int64(*(*int)(p)) })
	case reflect.Int64:
		return typedArray(bounds, stride, func(p unsafe.Pointer) int64 { return *(*int64)(p) })
	case reflect.Uint:
		return typedArray(bounds, stride, func(p unsafe.Pointer) int64 { return int64(*(*uint)(p)) })
	case reflect.Uint64:
		return typedArray(bounds, stride, func(p unsafe.Pointer) int64 { return int64(*(*uint64)(p)) })
	case reflect.Uintptr:
		return typedArray(bounds, stride, func(p unsafe.Pointer) int64 { return int64(*(*uintptr)(p)) })
	case reflect.Float32:
		return typedArray(bounds, stride, func(p unsafe.Pointer) float32 { return *(*float32)(p) })
	case reflect.Float64:
		return typedArray(bounds, stride, func(p unsafe.Pointer) float64 { return *(*float64)(p) })
	}
	return func(e *Encoder, p unsafe.Pointer) (types.Value, error) {
		elems, n := bounds(p)
		if elems != nil {
			v := visit{elems, t}
			if !e.enter(v) {
				return nil, fmt.Errorf("%w: %s", ErrMarshalCycle, t)
			}
			defer e.leave(v)
		}
		base := len(e.words)
		defer func() { e.words = e.words[:base] }()
		for idx := range n {
			boxed, err := elem.box(e, unsafe.Add(elems, uintptr(idx)*stride))
			if err != nil {
				return nil, fmt.Errorf("array element %d: %w", idx, err)
			}
			e.words = append(e.words, boxed)
		}
		if at.ElemKind != types.KindRef {
			values := make([]types.Value, 0, n)
			for _, w := range e.words[base:] {
				values = append(values, e.interp.value(w))
			}
			return scalarArray(e.interp, at, values)
		}
		array := types.NewArray(&e.interp.heap, at, 0)
		array.Append(e.words[base:]...)
		return array, nil
	}
}

// extentOf compiles the reach of a Go array or slice, whose length a slice
// carries in its header and an array fixes in its type.
func extentOf(t reflect.Type) extent {
	if t.Kind() == reflect.Array {
		n := t.Len()
		return func(p unsafe.Pointer) (unsafe.Pointer, int) { return p, n }
	}
	return func(p unsafe.Pointer) (unsafe.Pointer, int) {
		h := (*sliceHeader)(p)
		return h.data, h.len
	}
}

func typedArray[T types.Scalar](
	bounds extent,
	stride uintptr,
	read func(unsafe.Pointer) T,
) MarshalerFunc {
	return func(_ *Encoder, p unsafe.Pointer) (types.Value, error) {
		base, n := bounds(p)
		out := make(types.TypedArray[T], n)
		for idx := range out {
			out[idx] = read(unsafe.Add(base, uintptr(idx)*stride))
		}
		return out, nil
	}
}

// marshalMap converts a Go map. Go map memory is not addressable, so iteration
// is the one place the run step still uses reflection; how a key boxes is
// chosen once at compile time.
func marshalMap(t reflect.Type, mt *types.MapType, key, elem *conversion) MarshalerFunc {
	box := mapKey(mt, key)
	return func(e *Encoder, p unsafe.Pointer) (types.Value, error) {
		if target := *(*unsafe.Pointer)(p); target != nil {
			v := visit{target, t}
			if !e.enter(v) {
				return nil, fmt.Errorf("%w: %s", ErrMarshalCycle, t)
			}
			defer e.leave(v)
		}
		rv := reflect.NewAt(t, p).Elem()
		out := types.NewMap(&e.interp.heap, mt, rv.Len())
		base := len(e.words)
		defer func() { e.words = e.words[:base] }()
		entryKey, entryValue := reflect.New(t.Key()).Elem(), reflect.New(t.Elem()).Elem()
		for iter := rv.MapRange(); iter.Next(); {
			if key.keeps() {
				entryKey = reflect.New(t.Key()).Elem()
			}
			if elem.keeps() {
				entryValue = reflect.New(t.Elem()).Elem()
			}
			entryKey.SetIterKey(iter)
			entryValue.SetIterValue(iter)
			value, err := elem.box(e, entryValue.Addr().UnsafePointer())
			if err != nil {
				return nil, fmt.Errorf("map value: %w", err)
			}
			k, err := box(e, entryKey.Addr().UnsafePointer())
			if err != nil {
				return nil, fmt.Errorf("map key: %w", err)
			}
			if !out.Accepts(k) {
				return nil, fmt.Errorf("map key: %w: target=%s", ErrTypeMismatch, mt.Key)
			}
			e.words = append(e.words, k, value)
		}
		// Storing compares value keys, which can panic and would leave what the
		// map holds counted.
		stored := false
		defer func() {
			if !stored {
				out.Clear()
			}
		}()
		for entries := e.words[base:]; len(entries) > 0; entries = entries[2:] {
			out.Store(entries[0], entries[1])
		}
		stored = true
		return out, nil
	}
}

// mapKey selects how a Go key boxes, from the key kind the map type already
// fixed. A key that does not fit the kind is an error; one the map does not
// accept is the caller's.
func mapKey(mt *types.MapType, key *conversion) func(*Encoder, unsafe.Pointer) (types.Boxed, error) {
	switch mt.KeyKind {
	case types.KindI1, types.KindI8, types.KindI32, types.KindI64:
		return func(e *Encoder, p unsafe.Pointer) (types.Boxed, error) {
			val, err := key.value(e, p)
			if err != nil {
				return 0, err
			}
			n, err := keyInt(val, mt.Key)
			if err != nil {
				return 0, err
			}
			switch mt.KeyKind {
			case types.KindI1:
				return types.BoxI1(n != 0), nil
			case types.KindI8:
				return types.BoxI8(int8(n)), nil
			case types.KindI32:
				if n < math.MinInt32 || n > math.MaxInt32 {
					return 0, fmt.Errorf("%w: %d overflows i32", ErrValueOverflow, n)
				}
				return types.BoxI32(int32(n)), nil
			}
			return e.boxI64(n)
		}
	case types.KindF32, types.KindF64:
		return func(e *Encoder, p unsafe.Pointer) (types.Boxed, error) {
			val, err := key.value(e, p)
			if err != nil {
				return 0, err
			}
			f, err := keyFloat(val, mt.Key)
			if err != nil {
				return 0, err
			}
			if mt.KeyKind == types.KindF32 {
				return types.BoxF32(float32(f)), nil
			}
			return types.BoxF64(f), nil
		}
	case types.KindRef, types.KindAny:
		// A recursive key type compiles its box after this one.
		return func(e *Encoder, p unsafe.Pointer) (types.Boxed, error) { return key.box(e, p) }
	}
	return func(*Encoder, unsafe.Pointer) (types.Boxed, error) {
		return 0, fmt.Errorf("%w: map key type=%s", ErrUnsupportedMarshalType, mt.Key)
	}
}

// wrap exposes a bound Go function to the VM. The *HostFunction may be reachable
// from program constants, so pooled interpreters built from the same program
// share it and may call it concurrently from separate goroutines: each call
// takes its own frame from frames, and a nested call takes another.
func (e *Encoder) wrap(fn reflect.Value, typ *types.FunctionType) *HostFunction {
	if h := e.direct(fn, typ); h != nil {
		return h
	}
	registry := e.registry
	sig := fn.Type()
	frames := sync.Pool{New: func() any { return newCallFrame(sig) }}

	return NewHostFunction(typ, func(i *Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
		if len(params) != len(typ.Params) || len(results) < len(typ.Returns) {
			return 0, nil, mismatch(typ, params, results)
		}
		f := frames.Get().(*callFrame)
		defer func() {
			f.reset()
			frames.Put(f)
		}()

		f.dec = Decoder{interp: i, registry: registry}
		f.enc.reset(i, registry)
		dec, enc := &f.dec, &f.enc
		at := 0
		for idx := range f.in {
			if !f.args[idx].IsValid() {
				ctx := i.Context()
				if ctx == nil {
					ctx = context.Background()
				}
				f.in[idx] = reflect.ValueOf(ctx)
				continue
			}
			c, err := registry.conversion(sig.In(idx))
			if err == nil {
				err = slot(dec, c, params[at], f.args[idx].UnsafePointer())
			}
			if err != nil {
				return 0, nil, fmt.Errorf("function param %d: %w", at, err)
			}
			at++
		}

		out := fn.Call(f.in)
		if len(out) > 0 && out[len(out)-1].Type().Implements(typeError) {
			last := out[len(out)-1]
			if err := hostError(last); err != nil {
				return 0, nil, err
			}
			out = out[:len(out)-1]
		}

		// results takes the words once all are converted: the VM owns what it
		// holds when a conversion panics.
		defer enc.release()
		for idx := range out {
			boxed, err := enc.slot(out[idx], f.holders[idx])
			if err != nil {
				return 0, nil, fmt.Errorf("function return %d: %w", idx, err)
			}
			enc.words = append(enc.words, boxed)
		}
		copy(results, enc.words)
		enc.give(results[:len(out)])
		return len(typ.Returns), nil, nil
	})
}

// direct is wrap for a Go func whose params and results are all primitive Go
// kinds, called through the register ABI without reflection; nil for any
// other func. A conversion of any other kind may run user code, which would
// reach the interpreter while the registers are in use.
func (e *Encoder) direct(fn reflect.Value, typ *types.FunctionType) *HostFunction {
	registry := e.registry
	sig := fn.Type()
	paramAt, resultAt, ok := abi.Assign(sig)
	if !ok {
		return nil
	}
	leaves := func(n int, at func(int) reflect.Type) []*conversion {
		out := make([]*conversion, n)
		for idx := range out {
			c, err := registry.conversion(at(idx))
			if err != nil || c.kind == reflect.Invalid {
				return nil
			}
			out[idx] = c
		}
		return out
	}
	in, out := leaves(len(paramAt), sig.In), leaves(len(resultAt), sig.Out)
	if in == nil || out == nil {
		return nil
	}
	// A func value is pointer-shaped, so its interface data word is its funcval,
	// which the closure keeps alive.
	value := fn.Interface()
	word := (*[2]unsafe.Pointer)(unsafe.Pointer(&value))[1]
	return NewHostFunction(typ, func(i *Interpreter, args, results []types.Boxed) (int, *types.Tag, error) {
		if len(args) != len(typ.Params) || len(results) < len(typ.Returns) {
			return 0, nil, mismatch(typ, args, results)
		}
		var regs abi.Regs
		base := unsafe.Pointer(&regs)
		for idx, c := range in {
			p := unsafe.Add(base, paramAt[idx])
			if kind, bits, ok := boxedBits(args[idx]); ok && c.unbox(kind, bits, p) == fits {
				continue
			}
			if val, err := standalone(i, args[idx]); err == nil {
				if kind, bits, ok := bitsOf(val); ok && c.unbox(kind, bits, p) == fits {
					continue
				}
			}
			// Any other slot converts into a Go value of its own, copied in
			// after, so regs never escapes and only this path allocates.
			v := reflect.New(c.typ).UnsafePointer()
			if err := slot(&Decoder{interp: i, registry: registry}, c, args[idx], v); err != nil {
				return 0, nil, fmt.Errorf("function param %d: %w", idx, err)
			}
			size := c.typ.Size()
			copy(unsafe.Slice((*byte)(p), size), unsafe.Slice((*byte)(v), size))
		}

		abi.Call(word, &regs)

		enc := Encoder{interp: i, registry: registry}
		for idx, c := range out {
			boxed, err := enc.scalar(c.kind, unsafe.Add(base, resultAt[idx]))
			if err != nil {
				enc.release()
				return 0, nil, fmt.Errorf("function return %d: %w", idx, err)
			}
			results[idx] = boxed
		}
		// A scalar is a reference only when it took a cell.
		if len(enc.owned) > 0 {
			enc.give(results[:len(out)])
		}
		return len(out), nil, nil
	})
}

// give ends the conversion of words, each of which it gives a reference.
func (e *Encoder) give(words []types.Boxed) {
	for _, w := range words {
		e.interp.heap.Retain(w)
	}
	e.release()
}

// scalar boxes the primitive Go scalar of kind k at p into the slot its VM kind
// holds. A 64-bit integer that does not fit inline is allocated through the
// interpreter, and the conversion owns that reference until it is discarded.
func (e *Encoder) scalar(k reflect.Kind, p unsafe.Pointer) (types.Boxed, error) {
	switch k {
	case reflect.Bool:
		return types.BoxI1(*(*bool)(p)), nil
	case reflect.Int8:
		return types.BoxI8(*(*int8)(p)), nil
	case reflect.Int16:
		return types.BoxI32(int32(*(*int16)(p))), nil
	case reflect.Int32:
		return types.BoxI32(*(*int32)(p)), nil
	case reflect.Int:
		return e.boxI64(int64(*(*int)(p)))
	case reflect.Int64:
		return e.boxI64(*(*int64)(p))
	case reflect.Uint8:
		return types.BoxI32(int32(*(*uint8)(p))), nil
	case reflect.Uint16:
		return types.BoxI32(int32(*(*uint16)(p))), nil
	case reflect.Uint32:
		return types.BoxI32(int32(*(*uint32)(p))), nil
	case reflect.Uint:
		return e.boxI64(int64(*(*uint)(p)))
	case reflect.Uint64:
		return e.boxI64(int64(*(*uint64)(p)))
	case reflect.Uintptr:
		return e.boxI64(int64(*(*uintptr)(p)))
	case reflect.Float32:
		return types.BoxF32(*(*float32)(p)), nil
	case reflect.Float64:
		return types.BoxF64(*(*float64)(p)), nil
	}
	return 0, fmt.Errorf("%w: %s", ErrUnsupportedMarshalType, k)
}

// slot converts the Go value v into the slot form of its type, which is the one
// a declared VM signature holds a parameter or a result in. The conversion reads
// v through a pointer to a Go value of v's type: the optional holder, which a
// caller that converts repeatedly owns and reuses, or else a fresh one, which a
// conversion that keeps the pointer always gets.
func (e *Encoder) slot(v reflect.Value, holders ...reflect.Value) (types.Boxed, error) {
	c, err := e.registry.conversion(v.Type())
	if err != nil {
		return 0, err
	}
	holder := reflect.Value{}
	if len(holders) > 0 && !c.keeps() {
		holder = holders[0]
	} else {
		holder = reflect.New(v.Type())
	}
	holder.Elem().Set(v)
	return c.box(e, holder.UnsafePointer())
}

// boxAs narrows a standalone value into a slot of typ, publishing a heap ref when
// the slot holds one.
func (e *Encoder) boxAs(val types.Value, typ types.Type) (types.Boxed, error) {
	kind := typ.Kind()
	switch kind {
	case types.KindI1, types.KindI8, types.KindI32, types.KindI64:
		n, ok := asInt(val)
		switch {
		case !ok:
		case kind == types.KindI1:
			return types.BoxI1(n != 0), nil
		case kind == types.KindI8:
			return types.BoxI8(int8(n)), nil
		case kind == types.KindI64 && !types.IsBoxable(n):
			return e.alloc(types.I64(n))
		case kind == types.KindI64:
			return types.BoxI64(n), nil
		case n < math.MinInt32 || n > math.MaxInt32:
			return 0, fmt.Errorf("%w: %d overflows i32", ErrValueOverflow, n)
		default:
			return types.BoxI32(int32(n)), nil
		}
	case types.KindF32, types.KindF64:
		f, ok := asFloat(val)
		switch {
		case !ok:
		case kind == types.KindF32:
			return types.BoxF32(float32(f)), nil
		default:
			return types.BoxF64(f), nil
		}
	case types.KindRef:
		// Boxed before it is checked, so that the end of the conversion releases
		// a value that does not fit.
		w, err := e.box(val)
		if err != nil || w == types.BoxedNull {
			return w, err
		}
		if w.IsRef() && !e.interp.heap.Alive(w.Ref()) {
			return 0, ErrSegmentationFault
		}
		if err := assignable(e.interp.value(w), typ); err != nil {
			return 0, err
		}
		return w, nil
	}
	return 0, fmt.Errorf("%w: target=%s", ErrTypeMismatch, typ)
}

// assignable reports whether a standalone value may occupy a ref slot of typ.
func assignable(val types.Value, typ types.Type) error {
	if typ.Equals(types.TypeAny()) {
		return nil
	}
	if val == nil {
		return fmt.Errorf("%w: source=<nil> target=%s", ErrTypeMismatch, typ)
	}
	if actual := val.Type(); actual == nil || !typ.Cast(actual) {
		return fmt.Errorf("%w: source=%T target=%s", ErrTypeMismatch, val, typ)
	}
	return nil
}

// reset starts e on a new conversion against i through r, keeping the
// capacity of its lists.
func (e *Encoder) reset(i *Interpreter, r *Registry) {
	*e = Encoder{interp: i, registry: r, owned: e.owned[:0], words: e.words[:0]}
}

// release ends the conversion: it releases every reference it took.
func (e *Encoder) release() {
	for _, addr := range e.owned {
		e.interp.heap.Release(types.BoxRef(addr))
	}
	e.owned = e.owned[:0]
}

// enter records v as being converted and reports whether it already was, so a
// value that reaches itself fails instead of recursing forever.
func (e *Encoder) enter(v visit) bool {
	if e.seen[v] {
		return false
	}
	if e.seen == nil {
		e.seen = make(map[visit]bool)
	}
	e.seen[v] = true
	return true
}

func (e *Encoder) leave(v visit) {
	delete(e.seen, v)
}

// box holds val the way the VM holds a value on its stack, so a value reaches a
// slot in the same form an opcode would hand it over. It is the
// error-returning counterpart of (*Interpreter).box, which panics on heap
// exhaustion where conversion must report it.
func (e *Encoder) box(val types.Value) (types.Boxed, error) {
	if w, ok := types.BoxValue(val); ok {
		return w, nil
	}
	switch v := val.(type) {
	case types.Boxed:
		return v, nil
	case types.I64:
		return e.boxI64(int64(v))
	}
	return e.ref(val)
}

// ref publishes val as a heap reference, reusing one it already carries or the
// slot that already holds it, which it takes a reference to. A Keyer the
// conversion names by its Go value is a value reference.
func (e *Encoder) ref(val types.Value) (types.Boxed, error) {
	if val == nil || types.IsNull(val) {
		return types.BoxedNull, nil
	}
	switch v := val.(type) {
	case types.Boxed:
		if v.Kind() == types.KindRef {
			return v, nil
		}
		return e.alloc(types.Unbox(v))
	case types.Ref:
		return e.retain(int(v))
	default:
		var w types.Boxed
		var err error
		if addr := e.interp.owner(val); addr >= 0 {
			w, err = e.retain(addr)
		} else {
			w, err = e.alloc(val)
		}
		if _, ok := val.(types.Keyer); ok {
			w = w.ToValue()
		}
		return w, err
	}
}

// retain takes a reference to a heap value the Go side only named, which keeps
// it alive until what is built holds it.
func (e *Encoder) retain(addr int) (types.Boxed, error) {
	if _, err := e.interp.Retain(addr); err != nil {
		return 0, err
	}
	e.owned = append(e.owned, addr)
	return types.BoxRef(addr), nil
}

// boxI64 stores a 64-bit integer inline when it fits the boxed payload, and on
// the heap when it does not.
func (e *Encoder) boxI64(n int64) (types.Boxed, error) {
	if types.IsBoxable(n) {
		return types.BoxI64(n), nil
	}
	return e.alloc(types.I64(n))
}

func (e *Encoder) alloc(val types.Value) (types.Boxed, error) {
	addr, err := e.interp.Alloc(val)
	if err != nil {
		return 0, err
	}
	e.owned = append(e.owned, addr)
	return types.BoxRef(addr), nil
}

// keyInt and keyFloat read a map key as the VM scalar its declared key type
// fixed, naming that type when the compiled conversion produced another.
func keyInt(val types.Value, typ types.Type) (int64, error) {
	n, ok := asInt(val)
	if !ok {
		return 0, fmt.Errorf("%w: source=%T target=%s", ErrTypeMismatch, val, typ)
	}
	return n, nil
}

func keyFloat(val types.Value, typ types.Type) (float64, error) {
	f, ok := asFloat(val)
	if !ok {
		return 0, fmt.Errorf("%w: source=%T target=%s", ErrTypeMismatch, val, typ)
	}
	return f, nil
}

func newCallFrame(sig reflect.Type) *callFrame {
	f := &callFrame{
		in:      make([]reflect.Value, sig.NumIn()),
		args:    make([]reflect.Value, sig.NumIn()),
		holders: make([]reflect.Value, sig.NumOut()),
	}
	for idx := range f.in {
		if param := sig.In(idx); param != typeContext {
			f.args[idx] = reflect.New(param)
			f.in[idx] = f.args[idx].Elem()
		}
	}
	for idx := range f.holders {
		f.holders[idx] = reflect.New(sig.Out(idx))
	}
	return f
}

// reset drops what the last call left in the frame, so a pooled frame keeps
// nothing the Go side could still reach alive.
func (f *callFrame) reset() {
	for idx := range f.args {
		if f.args[idx].IsValid() {
			f.args[idx].Elem().SetZero()
		} else {
			f.in[idx] = reflect.Value{}
		}
	}
	for idx := range f.holders {
		f.holders[idx].Elem().SetZero()
	}
}

// hostError reports the error a Go call returned in its trailing result, or nil
// when that result is a nil error.
func hostError(v reflect.Value) error {
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		if v.IsNil() {
			return nil
		}
	}
	return v.Interface().(error)
}

// mismatch is the ErrTypeMismatch a wrapped Go func reports for params or
// results of other lengths than typ declares.
func mismatch(typ *types.FunctionType, params, results []types.Boxed) error {
	return fmt.Errorf("%w: got %d params and %d results, want %d and %d",
		ErrTypeMismatch, len(params), len(results), len(typ.Params), len(typ.Returns))
}
