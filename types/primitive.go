package types

import "fmt"

// Scalar is the Go type of a scalar array element or map key.
type Scalar interface {
	bool | int8 | int32 | int64 | float32 | float64
}

// I32, I64, F32, and F64 are scalar VM values.
type I32 int32

// I64 is a 64-bit integer value.
type I64 int64

// F32 is a 32-bit float value.
type F32 float32

// F64 is a 64-bit float value.
type F64 float64

// I1 is a boolean value (the i1 type). It shares the i32 representation but
// keeps its own kind/type so it can be pushed, popped, and stored as a distinct
// bool without an extra runtime representation.
type I1 bool

// I8 is an 8-bit integer value (the i8 type / byte). It shares the i32
// representation but keeps its own kind/type.
type I8 int8

// Ref is a heap reference value.
type Ref int32

// basic is a type without parts, the same as itself alone.
type basic struct {
	name string
	kind Kind
}

// Null is the null reference.
const Null = Ref(0)

// typeAny is the top of the type lattice: Cast accepts every type, so an any
// slot holds any value. Its kind is KindRef because that is the
// representation, which a string, an array, and a function share. The
// variables keep their concrete type, so comparing a Type with one, which a map
// does for every key, needs no runtime call.
var (
	typeI1     = &basic{"i1", KindI1}
	typeI8     = &basic{"i8", KindI8}
	typeI32    = &basic{"i32", KindI32}
	typeI64    = &basic{"i64", KindI64}
	typeF32    = &basic{"f32", KindF32}
	typeF64    = &basic{"f64", KindF64}
	typeString = &basic{"string", KindRef}
	typeError  = &basic{"error", KindRef}
	typeAny    = &basic{"any", KindRef}
)

var _ Value = I1(false)
var _ Value = I8(0)
var _ Value = I32(0)
var _ Value = I64(0)
var _ Value = F32(0)
var _ Value = F64(0)
var _ Value = Ref(0)

// TypeI1 returns the canonical i1 type.
func TypeI1() Type {
	return typeI1
}

// TypeI8 returns the canonical i8 type.
func TypeI8() Type {
	return typeI8
}

// TypeI32 returns the canonical i32 type.
func TypeI32() Type {
	return typeI32
}

// TypeI64 returns the canonical i64 type.
func TypeI64() Type {
	return typeI64
}

// TypeF32 returns the canonical f32 type.
func TypeF32() Type {
	return typeF32
}

// TypeF64 returns the canonical f64 type.
func TypeF64() Type {
	return typeF64
}

// TypeAny returns the canonical any type.
func TypeAny() Type {
	return typeAny
}

func (i I32) Kind() Kind {
	return KindI32
}

func (i I32) Type() Type {
	return TypeI32()
}

func (i I32) String() string {
	return fmt.Sprintf("%d", int32(i))
}

func (i I64) Kind() Kind {
	return KindI64
}

func (i I64) Type() Type {
	return TypeI64()
}

func (i I64) String() string {
	return fmt.Sprintf("%d", int64(i))
}

func (f F32) Kind() Kind {
	return KindF32
}

func (f F32) Type() Type {
	return TypeF32()
}

func (f F32) String() string {
	return fmt.Sprintf("%g", float32(f))
}

func (f F64) Kind() Kind {
	return KindF64
}

func (f F64) Type() Type {
	return TypeF64()
}

func (f F64) String() string {
	return fmt.Sprintf("%g", float64(f))
}

func (b I1) Kind() Kind {
	return KindI1
}

func (b I1) Type() Type {
	return TypeI1()
}

func (b I1) String() string {
	if b {
		return "true"
	}
	return "false"
}

func (i I8) Kind() Kind {
	return KindI8
}

func (i I8) Type() Type {
	return TypeI8()
}

func (i I8) String() string {
	return fmt.Sprintf("%d", int8(i))
}

func (r Ref) Kind() Kind {
	return KindRef
}

func (r Ref) Type() Type {
	return TypeAny()
}

func (r Ref) String() string {
	return fmt.Sprintf("%d", r)
}

func (t *basic) Kind() Kind {
	return t.kind
}

func (t *basic) Cast(other Type) bool {
	return t == typeAny || t == other
}

func (t *basic) Equals(other Type) bool {
	return t == other
}

func (t *basic) String() string {
	return t.name
}
