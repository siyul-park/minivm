package interp

import (
	"math"
	"math/bits"
	"unsafe"

	"github.com/siyul-park/minivm/types"
)

// Every value operation is declared here once, as a Go function: one per opcode
// and representation of its operands. internal/codegen reads the directive and
// the signature, and writes the handlers that call it.
//
// A function borrows its operands, lowest on the stack first, and never
// releases one; what it stores it retains. A result it returns belongs to the
// caller, and a trap, its error, leaves everything as it was.

//op:i32.add
func i32Add(x, y int32) int32 {
	return x + y
}

//op:i32.sub
func i32Sub(x, y int32) int32 {
	return x - y
}

//op:i32.mul
func i32Mul(x, y int32) int32 {
	return x * y
}

//op:i32.div_s
func i32DivS(x, y int32) (int32, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	return x / y, nil
}

//op:i32.div_u
func i32DivU(x, y uint32) (uint32, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	return x / y, nil
}

//op:i32.rem_s
func i32RemS(x, y int32) (int32, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	return x % y, nil
}

//op:i32.rem_u
func i32RemU(x, y uint32) (uint32, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	return x % y, nil
}

//op:i32.shl
func i32Shl(x, y int32) int32 {
	return x << (y & 0x1f)
}

//op:i32.shr_s
func i32ShrS(x, y int32) int32 {
	return x >> (y & 0x1f)
}

//op:i32.shr_u
func i32ShrU(x, y uint32) uint32 {
	return x >> (y & 0x1f)
}

//op:i32.xor
func i32Xor(x, y types.Boxed) types.Boxed {
	return types.Bitwise(x, y, uint64(x)^uint64(y))
}

//op:i32.and
func i32And(x, y types.Boxed) types.Boxed {
	return types.Bitwise(x, y, uint64(x)&uint64(y))
}

//op:i32.or
func i32Or(x, y types.Boxed) types.Boxed {
	return types.Bitwise(x, y, uint64(x)|uint64(y))
}

//op:i32.rotl
func i32Rotl(x uint32, y int32) uint32 {
	return bits.RotateLeft32(x, int(y))
}

//op:i32.rotr
func i32Rotr(x uint32, y int32) uint32 {
	return bits.RotateLeft32(x, -int(y))
}

//op:i32.clz
func i32Clz(x uint32) int32 {
	return int32(bits.LeadingZeros32(x))
}

//op:i32.ctz
func i32Ctz(x uint32) int32 {
	return int32(bits.TrailingZeros32(x))
}

//op:i32.popcnt
func i32Popcnt(x uint32) int32 {
	return int32(bits.OnesCount32(x))
}

//op:i32.extend8_s
func i32Extend8S(x int32) int32 {
	return int32(int8(x))
}

//op:i32.extend16_s
func i32Extend16S(x int32) int32 {
	return int32(int16(x))
}

//op:i32.add_ovf_s
func i32AddOvfS(x, y int32) (int32, bool) {
	r := x + y
	return r, (x^r)&(y^r) < 0
}

//op:i32.add_ovf_u
func i32AddOvfU(x, y uint32) (uint32, bool) {
	r := x + y
	return r, r < x
}

//op:i32.sub_ovf_s
func i32SubOvfS(x, y int32) (int32, bool) {
	r := x - y
	return r, (x^y)&(x^r) < 0
}

//op:i32.sub_ovf_u
func i32SubOvfU(x, y uint32) (uint32, bool) {
	r := x - y
	return r, x < y
}

//op:i32.mul_ovf_s
func i32MulOvfS(x, y int32) (int32, bool) {
	wide := int64(x) * int64(y)
	r := int32(wide)
	return r, wide != int64(r)
}

//op:i32.mul_ovf_u
func i32MulOvfU(x, y uint32) (uint32, bool) {
	wide := uint64(x) * uint64(y)
	r := uint32(wide)
	return r, wide>>32 != 0
}

//op:i32.eqz
func i32Eqz(x int32) bool {
	return x == 0
}

//op:i32.eq
func i32Eq(x, y int32) bool {
	return x == y
}

//op:i32.ne
func i32Ne(x, y int32) bool {
	return x != y
}

//op:i32.lt_s
func i32LtS(x, y int32) bool {
	return x < y
}

//op:i32.gt_s
func i32GtS(x, y int32) bool {
	return x > y
}

//op:i32.le_s
func i32LeS(x, y int32) bool {
	return x <= y
}

//op:i32.ge_s
func i32GeS(x, y int32) bool {
	return x >= y
}

//op:i32.lt_u
func i32LtU(x, y uint32) bool {
	return x < y
}

//op:i32.gt_u
func i32GtU(x, y uint32) bool {
	return x > y
}

//op:i32.le_u
func i32LeU(x, y uint32) bool {
	return x <= y
}

//op:i32.ge_u
func i32GeU(x, y uint32) bool {
	return x >= y
}

//op:i32.to_i64_s
func i32ToI64S(x int32) int64 {
	return int64(x)
}

//op:i32.to_i64_u
func i32ToI64U(x uint32) int64 {
	return int64(x)
}

//op:i32.to_f32_s
func i32ToF32S(x int32) float32 {
	return float32(x)
}

//op:i32.to_f32_u
func i32ToF32U(x uint32) float32 {
	return float32(x)
}

//op:i32.to_f64_s
func i32ToF64S(x int32) float64 {
	return float64(x)
}

//op:i32.to_f64_u
func i32ToF64U(x uint32) float64 {
	return float64(x)
}

//op:i32.reinterpret_f32
func i32ReinterpretF32(x float32) int32 {
	return int32(math.Float32bits(x))
}

//op:f32.add
func f32Add(x, y float32) float32 {
	return x + y
}

//op:f32.sub
func f32Sub(x, y float32) float32 {
	return x - y
}

//op:f32.mul
func f32Mul(x, y float32) float32 {
	return x * y
}

//op:f32.div
func f32Div(x, y float32) (float32, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	return x / y, nil
}

//op:f32.rem
func f32Rem(x, y float32) (float32, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	return float32(math.Mod(float64(x), float64(y))), nil
}

//op:f32.mod
func f32Mod(x, y float32) (float32, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	m := math.Mod(float64(x), float64(y))
	if m != 0 && (m < 0) != (y < 0) {
		m += float64(y)
	}
	return float32(m), nil
}

//op:f32.abs
func f32Abs(x float32) float32 {
	return float32(math.Abs(float64(x)))
}

//op:f32.sqrt
func f32Sqrt(x float32) float32 {
	return float32(math.Sqrt(float64(x)))
}

//op:f32.ceil
func f32Ceil(x float32) float32 {
	return float32(math.Ceil(float64(x)))
}

//op:f32.floor
func f32Floor(x float32) float32 {
	return float32(math.Floor(float64(x)))
}

//op:f32.trunc
func f32Trunc(x float32) float32 {
	return float32(math.Trunc(float64(x)))
}

//op:f32.nearest
func f32Nearest(x float32) float32 {
	return float32(math.RoundToEven(float64(x)))
}

//op:f32.neg
func f32Neg(x float32) float32 {
	return -x
}

//op:f32.min
func f32Min(x, y float32) float32 {
	return min(x, y)
}

//op:f32.max
func f32Max(x, y float32) float32 {
	return max(x, y)
}

//op:f32.copysign
func f32Copysign(x, y float32) float32 {
	return float32(math.Copysign(float64(x), float64(y)))
}

//op:f32.eq
func f32Eq(x, y float32) bool {
	return x == y
}

//op:f32.ne
func f32Ne(x, y float32) bool {
	return x != y
}

//op:f32.lt
func f32Lt(x, y float32) bool {
	return x < y
}

//op:f32.gt
func f32Gt(x, y float32) bool {
	return x > y
}

//op:f32.le
func f32Le(x, y float32) bool {
	return x <= y
}

//op:f32.ge
func f32Ge(x, y float32) bool {
	return x >= y
}

//op:f32.to_i32_s
func f32ToI32S(x float32) int32 {
	return signed(float64(x), int32(math.MinInt32), math.MaxInt32)
}

//op:f32.to_i32_u
func f32ToI32U(x float32) uint32 {
	return unsigned[uint32](float64(x), math.MaxUint32)
}

//op:f32.to_i64_s
func f32ToI64S(x float32) int64 {
	return signed(float64(x), int64(math.MinInt64), math.MaxInt64)
}

//op:f32.to_i64_u
func f32ToI64U(x float32) uint64 {
	return unsigned[uint64](float64(x), math.MaxUint64)
}

//op:f64.add
func f64Add(x, y float64) float64 {
	return x + y
}

//op:f64.sub
func f64Sub(x, y float64) float64 {
	return x - y
}

//op:f64.mul
func f64Mul(x, y float64) float64 {
	return x * y
}

//op:f64.div
func f64Div(x, y float64) (float64, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	return x / y, nil
}

//op:f64.rem
func f64Rem(x, y float64) (float64, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	return math.Mod(x, y), nil
}

//op:f64.mod
func f64Mod(x, y float64) (float64, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	m := math.Mod(x, y)
	if m != 0 && (m < 0) != (y < 0) {
		m += y
	}
	return m, nil
}

//op:f64.abs
func f64Abs(x float64) float64 {
	return math.Abs(x)
}

//op:f64.sqrt
func f64Sqrt(x float64) float64 {
	return math.Sqrt(x)
}

//op:f64.ceil
func f64Ceil(x float64) float64 {
	return math.Ceil(x)
}

//op:f64.floor
func f64Floor(x float64) float64 {
	return math.Floor(x)
}

//op:f64.trunc
func f64Trunc(x float64) float64 {
	return math.Trunc(x)
}

//op:f64.nearest
func f64Nearest(x float64) float64 {
	return math.RoundToEven(x)
}

//op:f64.neg
func f64Neg(x float64) float64 {
	return -x
}

//op:f64.min
func f64Min(x, y float64) float64 {
	return math.Min(x, y)
}

//op:f64.max
func f64Max(x, y float64) float64 {
	return math.Max(x, y)
}

//op:f64.copysign
func f64Copysign(x, y float64) float64 {
	return math.Copysign(x, y)
}

//op:f64.eq
func f64Eq(x, y float64) bool {
	return x == y
}

//op:f64.ne
func f64Ne(x, y float64) bool {
	return x != y
}

//op:f64.lt
func f64Lt(x, y float64) bool {
	return x < y
}

//op:f64.gt
func f64Gt(x, y float64) bool {
	return x > y
}

//op:f64.le
func f64Le(x, y float64) bool {
	return x <= y
}

//op:f64.ge
func f64Ge(x, y float64) bool {
	return x >= y
}

//op:f64.to_i32_s
func f64ToI32S(x float64) int32 {
	return signed(x, int32(math.MinInt32), math.MaxInt32)
}

//op:f64.to_i32_u
func f64ToI32U(x float64) uint32 {
	return unsigned[uint32](x, math.MaxUint32)
}

//op:f64.to_i64_s
func f64ToI64S(x float64) int64 {
	return signed(x, int64(math.MinInt64), math.MaxInt64)
}

//op:f64.to_i64_u
func f64ToI64U(x float64) uint64 {
	return unsigned[uint64](x, math.MaxUint64)
}

//op:f32.to_f64
func f32ToF64(x float32) float64 {
	return float64(x)
}

//op:f64.to_f32
func f64ToF32(x float64) float32 {
	return float32(x)
}

//op:f32.reinterpret_i32
func f32ReinterpretI32(x int32) float32 {
	return math.Float32frombits(uint32(x))
}

//op:i64.eqz
func i64Eqz(x int64) bool {
	return x == 0
}

//op:i64.eq
func i64Eq(x, y int64) bool {
	return x == y
}

//op:i64.ne
func i64Ne(x, y int64) bool {
	return x != y
}

//op:i64.lt_s
func i64LtS(x, y int64) bool {
	return x < y
}

//op:i64.gt_s
func i64GtS(x, y int64) bool {
	return x > y
}

//op:i64.le_s
func i64LeS(x, y int64) bool {
	return x <= y
}

//op:i64.ge_s
func i64GeS(x, y int64) bool {
	return x >= y
}

//op:i64.lt_u
func i64LtU(x, y uint64) bool {
	return x < y
}

//op:i64.gt_u
func i64GtU(x, y uint64) bool {
	return x > y
}

//op:i64.le_u
func i64LeU(x, y uint64) bool {
	return x <= y
}

//op:i64.ge_u
func i64GeU(x, y uint64) bool {
	return x >= y
}

//op:i64.add
func i64Add(x, y int64) int64 {
	return x + y
}

//op:i64.sub
func i64Sub(x, y int64) int64 {
	return x - y
}

//op:i64.mul
func i64Mul(x, y int64) int64 {
	return x * y
}

//op:i64.div_s
func i64DivS(x, y int64) (int64, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	return x / y, nil
}

//op:i64.div_u
func i64DivU(x, y uint64) (uint64, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	return x / y, nil
}

//op:i64.rem_s
func i64RemS(x, y int64) (int64, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	return x % y, nil
}

//op:i64.rem_u
func i64RemU(x, y uint64) (uint64, error) {
	if y == 0 {
		return 0, ErrDivideByZero
	}
	return x % y, nil
}

//op:i64.shl
func i64Shl(x, y int64) int64 {
	return x << (y & 0x3f)
}

//op:i64.shr_s
func i64ShrS(x, y int64) int64 {
	return x >> (y & 0x3f)
}

//op:i64.shr_u
func i64ShrU(x, y uint64) uint64 {
	return x >> (y & 0x3f)
}

//op:i64.xor
func i64Xor(x, y int64) int64 {
	return x ^ y
}

//op:i64.and
func i64And(x, y int64) int64 {
	return x & y
}

//op:i64.or
func i64Or(x, y int64) int64 {
	return x | y
}

//op:i64.rotl
func i64Rotl(x uint64, y int64) uint64 {
	return bits.RotateLeft64(x, int(y))
}

//op:i64.rotr
func i64Rotr(x uint64, y int64) uint64 {
	return bits.RotateLeft64(x, -int(y))
}

//op:i64.add_ovf_s
func i64AddOvfS(x, y int64) (int64, bool) {
	r := x + y
	return r, (x^r)&(y^r) < 0
}

//op:i64.add_ovf_u
func i64AddOvfU(x, y uint64) (uint64, bool) {
	r := x + y
	return r, r < x
}

//op:i64.sub_ovf_s
func i64SubOvfS(x, y int64) (int64, bool) {
	r := x - y
	return r, (x^y)&(x^r) < 0
}

//op:i64.sub_ovf_u
func i64SubOvfU(x, y uint64) (uint64, bool) {
	r := x - y
	return r, x < y
}

//op:i64.mul_ovf_s
func i64MulOvfS(x, y int64) (int64, bool) {
	high, low := bits.Mul64(uint64(x), uint64(y))
	// Mul64 is unsigned: the high word of the signed product is less by
	// each operand whose other one is negative.
	high -= uint64(x>>63)&uint64(y) + uint64(y>>63)&uint64(x)
	return int64(low), int64(high) != int64(low)>>63
}

//op:i64.mul_ovf_u
func i64MulOvfU(x, y uint64) (uint64, bool) {
	high, low := bits.Mul64(x, y)
	return low, high != 0
}

//op:i64.to_i32
func i64ToI32(x int64) int32 {
	return int32(x)
}

//op:i64.to_f32_s
func i64ToF32S(x int64) float32 {
	return float32(x)
}

//op:i64.to_f32_u
func i64ToF32U(x uint64) float32 {
	return float32(x)
}

//op:i64.to_f64_s
func i64ToF64S(x int64) float64 {
	return float64(x)
}

//op:i64.to_f64_u
func i64ToF64U(x uint64) float64 {
	return float64(x)
}

//op:i64.clz
func i64Clz(x uint64) int64 {
	return int64(bits.LeadingZeros64(x))
}

//op:i64.ctz
func i64Ctz(x uint64) int64 {
	return int64(bits.TrailingZeros64(x))
}

//op:i64.popcnt
func i64Popcnt(x uint64) int64 {
	return int64(bits.OnesCount64(x))
}

//op:i64.extend8_s
func i64Extend8S(x int64) int64 {
	return int64(int8(x))
}

//op:i64.extend16_s
func i64Extend16S(x int64) int64 {
	return int64(int16(x))
}

//op:i64.extend32_s
func i64Extend32S(x int64) int64 {
	return int64(int32(x))
}

//op:i64.reinterpret_f64
func i64ReinterpretF64(x float64) int64 {
	return int64(math.Float64bits(x))
}

//op:f64.reinterpret_i64
func f64ReinterpretI64(x uint64) float64 {
	return math.Float64frombits(x)
}

//op:ref.ne
func refNe(i *Interpreter, x, y types.Boxed) bool {
	return !refEq(i, x, y)
}

//op:ref.eq
func refEq(i *Interpreter, x, y types.Boxed) bool {
	// Two I64 cells of one integer are one value: which wide i64 share a cell is
	// not the program's to choose.
	if x == y {
		return true
	}
	if x.Kind() != types.KindRef || y.Kind() != types.KindRef {
		return false
	}
	a, ok := i.heap.At(x.Ref()).(types.I64)
	if !ok {
		return false
	}
	b, ok := i.heap.At(y.Ref()).(types.I64)
	return ok && a == b
}

//op:ref.is_null
func refIsNull(x types.Boxed) bool {
	return x == types.BoxedNull
}

// refTest reports whether v casts to typ. A word that is no reference casts to
// its own scalar type and to any. ref.cast and fusion inline the same rule: a
// call costs them 5% on any-add.
//
//op:ref.test
func refTest(i *Interpreter, typ types.Type, v types.Boxed) bool {
	kind := v.Kind()
	if kind == types.KindRef {
		return typ.Cast(i.heap.At(v.Ref()).Type())
	}
	return typ.Kind() == kind || typ == types.TypeAny()
}

//op:string.len
func stringLen(s types.String) int32 {
	return int32(len(s))
}

// stringConcat is left's text followed by right's. It reuses i.tail when left's
// text ends it: published prefixes are immutable, so any other left is copied to
// a new buffer.
//
//op:string.concat
func stringConcat(i *Interpreter, left, right types.String) types.Value {
	if len(i.tail) != len(left) || unsafe.SliceData(i.tail) != unsafe.StringData(string(left)) {
		i.tail = append(make([]byte, 0, len(left)+len(right)), left...)
	}
	i.tail = append(i.tail, right...)
	return types.String(unsafe.String(unsafe.SliceData(i.tail), len(i.tail)))
}

//op:string.eq
func stringEq(x, y types.String) bool {
	return x == y
}

//op:string.ne
func stringNe(x, y types.String) bool {
	return x != y
}

//op:string.lt
func stringLt(x, y types.String) bool {
	return x < y
}

//op:string.gt
func stringGt(x, y types.String) bool {
	return x > y
}

//op:string.le
func stringLe(x, y types.String) bool {
	return x <= y
}

//op:string.ge
func stringGe(x, y types.String) bool {
	return x >= y
}

//op:string.new_utf32
func stringNewUTF32(a types.TypedArray[int32]) types.Value {
	return types.String(string(a))
}

//op:string.encode_utf32
func stringEncodeUTF32(s types.String) types.Value {
	return types.TypedArray[int32](s)
}

//op:error.new
func errorNew(i *Interpreter, payload, code types.Boxed) (types.Boxed, error) {
	if code.Kind() != types.KindI32 {
		return 0, ErrTypeMismatch
	}
	addr := i.heap.Add(types.NewError(types.ErrorCode(code.I32()), i.errorMessage(payload), payload))
	i.heap.Retain(payload)
	return types.BoxRef(addr), nil
}

//op:error.get
func errorGet(i *Interpreter, e *types.Error) types.Boxed {
	val := e.Value()
	i.heap.Retain(val)
	return val
}

//op:error.code
func errorCode(e *types.Error) int32 {
	return int32(e.Code())
}

// arrayNewDefault is a new array of typ's element kind holding size zero
// elements; a []any's are null.
//
//op:array.new_default
func arrayNewDefault(i *Interpreter, typ *types.ArrayType, n int32) (types.Value, error) {
	if n < 0 {
		return nil, ErrIndexOutOfRange
	}
	switch typ.ElemKind {
	case types.KindI1:
		return make(types.TypedArray[bool], n), nil
	case types.KindI8:
		return make(types.TypedArray[int8], n), nil
	case types.KindI32:
		return make(types.TypedArray[int32], n), nil
	case types.KindI64:
		return make(types.TypedArray[int64], n), nil
	case types.KindF32:
		return make(types.TypedArray[float32], n), nil
	case types.KindF64:
		return make(types.TypedArray[float64], n), nil
	default:
		return types.NewArray(&i.heap, typ, int(n)), nil
	}
}

//op:struct.new_default
func structNewDefault(i *Interpreter, typ *types.StructType) types.Value {
	return types.NewStruct(&i.heap, typ)
}

// mapNewDefault is a new empty map of typ sized for capacity entries.
//
//op:map.new_default
func mapNewDefault(i *Interpreter, typ *types.MapType, n int32) (types.Value, error) {
	if n < 0 {
		return nil, ErrIndexOutOfRange
	}
	return types.NewMap(&i.heap, typ, int(n)), nil
}

//op:array.len
func arrayLen[T types.Scalar](a types.TypedArray[T]) int32 {
	return int32(len(a))
}

//op:array.len
func arrayLenRef(a *types.Array) int32 {
	return int32(a.Len())
}

//op:array.len
func arrayLenHost(a *HostArray) int32 {
	return int32(a.Len())
}

//op:array.get
func arrayGet[T types.Scalar](a types.TypedArray[T], at int32) (v T, err error) {
	if err := within(len(a), at, 1); err != nil {
		return v, err
	}
	return a[at], nil
}

//op:array.get
func arrayGetRef(i *Interpreter, a *types.Array, at int32) (types.Boxed, error) {
	if err := within(a.Len(), at, 1); err != nil {
		return 0, err
	}
	v := a.Index(int(at))
	i.heap.Retain(v)
	return v, nil
}

//op:array.get
func arrayGetHost(i *Interpreter, a *HostArray, at int32) (types.Boxed, error) {
	return a.Element(i, int(at))
}

//op:array.set
func arraySet[T types.Scalar](a types.TypedArray[T], at int32, v T) error {
	if err := within(len(a), at, 1); err != nil {
		return err
	}
	a[at] = v
	return nil
}

//op:array.set
func arraySetRef(i *Interpreter, a *types.Array, at int32, v types.Boxed) error {
	if err := within(a.Len(), at, 1); err != nil {
		return err
	}
	i.heap.Retain(v)
	i.heap.Release(a.SwapIndex(int(at), v))
	return nil
}

//op:array.set
func arraySetHost(i *Interpreter, a *HostArray, at int32, v types.Boxed) error {
	return a.SetElement(i, int(at), v)
}

//op:array.fill
func arrayFill[T types.Scalar](a types.TypedArray[T], at int32, v T, n int32) error {
	if err := within(len(a), at, n); err != nil {
		return err
	}
	window := a[at : at+n]
	for k := range window {
		window[k] = v
	}
	return nil
}

//op:array.fill
func arrayFillRef(i *Interpreter, a *types.Array, at int32, v types.Boxed, n int32) error {
	if err := within(a.Len(), at, n); err != nil {
		return err
	}
	i.heap.Retain(v)
	a.Fill(v, int(at), int(n))
	return nil
}

//op:array.fill
func arrayFillHost(i *Interpreter, a *HostArray, at int32, v types.Boxed, n int32) error {
	return a.Fill(i, int(at), int(n), v)
}

//op:array.copy
func arrayCopy[T types.Scalar](dst types.TypedArray[T], at int32, src types.TypedArray[T], from, n int32) error {
	if err := within(len(src), from, n); err != nil {
		return err
	}
	if err := within(len(dst), at, n); err != nil {
		return err
	}
	copy(dst[at:at+n], src[from:from+n])
	return nil
}

//op:array.copy
func arrayCopyRef(dst *types.Array, at int32, src *types.Array, from, n int32) error {
	if err := within(src.Len(), from, n); err != nil {
		return err
	}
	if err := within(dst.Len(), at, n); err != nil {
		return err
	}
	dst.Copy(int(at), src, int(from), int(n))
	return nil
}

// arrayCopyHost converts every element before it writes, so a failure writes
// nothing.
//
//op:array.copy
func arrayCopyHost(i *Interpreter, dst *HostArray, at int32, src types.Boxed, from, n int32) error {
	if n < 0 {
		return ErrIndexOutOfRange
	}
	if src.Kind() != types.KindRef {
		return ErrTypeMismatch
	}
	vals := make([]types.Boxed, 0, min(int(n), dst.Len()))
	defer func() {
		for _, v := range vals {
			i.heap.Release(v)
		}
	}()
	for k := range int(n) {
		vals = append(vals, i.arrayGet(src.Ref(), int(from)+k))
	}
	return dst.write(i, int(at), vals)
}

//op:array.delete
func arrayDelete(i *Interpreter, a types.Boxed, at int32) (types.Boxed, error) {
	if a.Kind() != types.KindRef {
		return 0, ErrTypeMismatch
	}
	addr := a.Ref()
	switch arr := i.heap.At(addr).(type) {
	case types.TypedArray[bool]:
		return remove(i, addr, arr, at, types.BoxI1)
	case types.TypedArray[int8]:
		return remove(i, addr, arr, at, types.BoxI8)
	case types.TypedArray[int32]:
		return remove(i, addr, arr, at, types.BoxI32)
	case types.TypedArray[int64]:
		return remove(i, addr, arr, at, i.boxI64)
	case types.TypedArray[float32]:
		return remove(i, addr, arr, at, types.BoxF32)
	case types.TypedArray[float64]:
		return remove(i, addr, arr, at, types.BoxF64)
	case *types.Array:
		if err := within(arr.Len(), at, 1); err != nil {
			return 0, err
		}
		return arr.Delete(int(at)), nil
	case *HostArray:
		return arr.Delete(i, int(at))
	default:
		return 0, ErrTypeMismatch
	}
}

// remove takes the element at at out of the typed array at addr and returns it
// boxed, before anything changes.
func remove[T types.Scalar](i *Interpreter, addr int, a types.TypedArray[T], at int32, box func(T) types.Boxed) (types.Boxed, error) {
	if err := within(len(a), at, 1); err != nil {
		return 0, err
	}
	out := box(a[at])
	copy(a[at:], a[at+1:])
	i.heap.Set(addr, a[:len(a)-1])
	return out, nil
}

//op:array.slice
func arraySlice(i *Interpreter, a types.Boxed, start, end int32) types.Boxed {
	addr := i.heap.Add(i.slice(a, int(start), int(end)))
	i.window(addr, a, int(start), int(end))
	return types.BoxRef(addr)
}

//op:struct.get
func structGet(i *Interpreter, s *types.Struct, at int32) (types.Boxed, error) {
	if err := within(len(s.Typ.Fields), at, 1); err != nil {
		return 0, ErrSegmentationFault
	}
	n := int(at)
	data := s.Raw(n)
	switch kind := s.Typ.Fields[n].Kind; kind {
	case types.KindI1, types.KindI8, types.KindI32, types.KindF32, types.KindF64:
		return types.BoxWord(kind, data), nil
	case types.KindI64:
		return i.boxI64(int64(data)), nil
	case types.KindRef:
		v := types.Boxed(data)
		i.heap.Retain(v)
		return v, nil
	default:
		return 0, ErrTypeMismatch
	}
}

//op:struct.get
func structGetHost(i *Interpreter, s *HostStruct, at int32) (types.Boxed, error) {
	return s.Field(i, int(at))
}

//op:struct.set
func structSet(i *Interpreter, s *types.Struct, at int32, v types.Boxed) error {
	if err := within(len(s.Typ.Fields), at, 1); err != nil {
		return ErrSegmentationFault
	}
	n := int(at)
	switch s.Typ.Fields[n].Kind {
	case types.KindI1:
		var bit uint64
		if v.Bool() {
			bit = 1
		}
		s.SetRaw(n, bit)
	case types.KindI8:
		s.SetRaw(n, uint64(uint32(int32(v.I8()))))
	case types.KindI32:
		s.SetRaw(n, uint64(uint32(v.I32())))
	case types.KindI64:
		s.SetRaw(n, uint64(i.borrowI64(v)))
	case types.KindF32:
		s.SetRaw(n, uint64(math.Float32bits(v.F32())))
	case types.KindF64:
		s.SetRaw(n, math.Float64bits(v.F64()))
	case types.KindRef:
		i.heap.Retain(v)
		i.heap.Release(s.SwapField(n, v))
	default:
		return ErrTypeMismatch
	}
	return nil
}

//op:struct.set
func structSetHost(i *Interpreter, s *HostStruct, at int32, v types.Boxed) error {
	return s.SetField(i, int(at), v)
}

//op:map.len
func mapLen(m *types.Map) int32 {
	return int32(m.Len())
}

//op:map.len
func mapLenHost(m *HostMap) int32 {
	return int32(m.Len())
}

//op:map.get
func mapGet(i *Interpreter, m *types.Map, key types.Boxed) (types.Boxed, error) {
	val, _, err := mapLookup(i, m, key)
	return val, err
}

//op:map.get
func mapGetHost(i *Interpreter, m *HostMap, key types.Boxed) (types.Boxed, error) {
	val, _, err := mapLookupHost(i, m, key)
	return val, err
}

//op:map.lookup
func mapLookup(i *Interpreter, m *types.Map, key types.Boxed) (types.Boxed, bool, error) {
	if !m.Accepts(key) {
		return 0, false, ErrTypeMismatch
	}
	val, ok := m.Load(key)
	if !ok {
		val = m.Zero
	}
	i.heap.Retain(val)
	return val, ok, nil
}

//op:map.lookup
func mapLookupHost(i *Interpreter, m *HostMap, key types.Boxed) (types.Boxed, bool, error) {
	return m.Get(i, key)
}

//op:map.set
func mapSet(i *Interpreter, m *types.Map, key, val types.Boxed) error {
	if !m.Accepts(key) {
		return ErrTypeMismatch
	}
	i.heap.Retain(key)
	i.heap.Retain(val)
	m.Store(key, val)
	return nil
}

//op:map.set
func mapSetHost(i *Interpreter, m *HostMap, key, val types.Boxed) error {
	return m.Set(i, key, val)
}

//op:map.delete
func mapDelete(m *types.Map, key types.Boxed) error {
	if !m.Accepts(key) {
		return ErrTypeMismatch
	}
	m.Delete(key)
	return nil
}

//op:map.delete
func mapDeleteHost(i *Interpreter, m *HostMap, key types.Boxed) error {
	return m.Delete(i, key)
}

//op:map.clear
func mapClear(m *types.Map) {
	m.Clear()
}

//op:map.clear
func mapClearHost(m *HostMap) {
	m.Clear()
}

// within traps unless the n elements from from lie within length.
func within(length int, from, n int32) error {
	if n < 0 || from < 0 || int(from)+int(n) > length {
		return ErrIndexOutOfRange
	}
	return nil
}

// signed is v saturated to the range of low and high: NaN is zero.
func signed[T int32 | int64](v float64, low, high T) T {
	switch {
	case math.IsNaN(v):
		return 0
	case v >= -float64(low):
		return high
	case v < float64(low):
		return low
	}
	return T(v)
}

// unsigned is v saturated to the range zero through high: NaN is zero.
func unsigned[T uint32 | uint64](v float64, high T) T {
	switch {
	case math.IsNaN(v) || v < 0:
		return 0
	case v >= float64(high)+1:
		return high
	}
	return T(v)
}
