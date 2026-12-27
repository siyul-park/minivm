package ssa

import (
	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

// Value identifies one SSA definition.
type Value int32

// Type identifies an SSA value representation.
type Type uint8

// NoValue identifies an absent value.
const NoValue Value = 0

const (
	TypeI1 Type = iota + 1
	TypeI8
	TypeI32
	TypeI64
	TypeF32
	TypeF64
	TypeRef
	TypeState
)

// TypeOf returns the SSA type for a guest kind.
func TypeOf(kind types.Kind) Type {
	switch kind {
	case types.KindI1:
		return TypeI1
	case types.KindI8:
		return TypeI8
	case types.KindI32:
		return TypeI32
	case types.KindI64:
		return TypeI64
	case types.KindF32:
		return TypeF32
	case types.KindF64:
		return TypeF64
	case types.KindRef:
		return TypeRef
	default:
		return 0
	}
}

// Lane returns the type of the register lane t occupies: i1, i8, and i32 share
// the 32-bit lane, which an i8 holds sign-extended; every other type is its own.
func (t Type) Lane() Type {
	switch t {
	case TypeI1, TypeI8:
		return TypeI32
	default:
		return t
	}
}

// Zero reports whether word, a constant of type t, is a zero divisor: an
// integer zero, or a float zero of either sign.
func (t Type) Zero(word uint64) bool {
	switch t {
	case TypeI64:
		return word == 0
	case TypeF64:
		return word<<1 == 0
	case TypeF32:
		return uint32(word)<<1 == 0
	default:
		return uint32(word) == 0
	}
}

// Kind returns the guest kind t represents, KindAny for none.
func (t Type) Kind() types.Kind {
	switch t {
	case TypeI1:
		return types.KindI1
	case TypeI8:
		return types.KindI8
	case TypeI32:
		return types.KindI32
	case TypeI64:
		return types.KindI64
	case TypeF32:
		return types.KindF32
	case TypeF64:
		return types.KindF64
	case TypeRef:
		return types.KindRef
	default:
		return instr.KindAny
	}
}

// String returns the type name.
func (t Type) String() string {
	switch t {
	case TypeI1:
		return "i1"
	case TypeI8:
		return "i8"
	case TypeI32:
		return "i32"
	case TypeI64:
		return "i64"
	case TypeF32:
		return "f32"
	case TypeF64:
		return "f64"
	case TypeRef:
		return "ref"
	case TypeState:
		return "state"
	default:
		return "invalid"
	}
}

// valid reports whether v names a value of a function with n value ids.
func (v Value) valid(n int) bool {
	return v > NoValue && int(v) < n
}
