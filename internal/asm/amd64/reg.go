package amd64

import "github.com/siyul-park/minivm/internal/asm"

// x86-64 integer and floating-point register names. The L forms are the low 32
// bits of R8 to R15; the X registers hold a double and the S forms a single.
const (
	RAX = asm.Int64 + 0
	RCX = asm.Int64 + 1
	RDX = asm.Int64 + 2
	RBX = asm.Int64 + 3
	RSP = asm.Int64 + 4
	RBP = asm.Int64 + 5
	RSI = asm.Int64 + 6
	RDI = asm.Int64 + 7
	R8  = asm.Int64 + 8
	R9  = asm.Int64 + 9
	R10 = asm.Int64 + 10
	R11 = asm.Int64 + 11
	R12 = asm.Int64 + 12
	R13 = asm.Int64 + 13
	R14 = asm.Int64 + 14
	R15 = asm.Int64 + 15

	EAX  = asm.Int32 + 0
	ECX  = asm.Int32 + 1
	EDX  = asm.Int32 + 2
	EBX  = asm.Int32 + 3
	ESP  = asm.Int32 + 4
	EBP  = asm.Int32 + 5
	ESI  = asm.Int32 + 6
	EDI  = asm.Int32 + 7
	R8L  = asm.Int32 + 8
	R9L  = asm.Int32 + 9
	R10L = asm.Int32 + 10
	R11L = asm.Int32 + 11
	R12L = asm.Int32 + 12
	R13L = asm.Int32 + 13
	R14L = asm.Int32 + 14
	R15L = asm.Int32 + 15

	X0  = asm.Float64 + 0
	X1  = asm.Float64 + 1
	X2  = asm.Float64 + 2
	X3  = asm.Float64 + 3
	X4  = asm.Float64 + 4
	X5  = asm.Float64 + 5
	X6  = asm.Float64 + 6
	X7  = asm.Float64 + 7
	X8  = asm.Float64 + 8
	X9  = asm.Float64 + 9
	X10 = asm.Float64 + 10
	X11 = asm.Float64 + 11
	X12 = asm.Float64 + 12
	X13 = asm.Float64 + 13
	X14 = asm.Float64 + 14
	X15 = asm.Float64 + 15

	S0  = asm.Float32 + 0
	S1  = asm.Float32 + 1
	S2  = asm.Float32 + 2
	S3  = asm.Float32 + 3
	S4  = asm.Float32 + 4
	S5  = asm.Float32 + 5
	S6  = asm.Float32 + 6
	S7  = asm.Float32 + 7
	S8  = asm.Float32 + 8
	S9  = asm.Float32 + 9
	S10 = asm.Float32 + 10
	S11 = asm.Float32 + 11
	S12 = asm.Float32 + 12
	S13 = asm.Float32 + 13
	S14 = asm.Float32 + 14
	S15 = asm.Float32 + 15
)
