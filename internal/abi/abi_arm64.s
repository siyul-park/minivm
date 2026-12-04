#include "textflag.h"
#include "funcdata.h"

// func Call(fn unsafe.Pointer, r *Regs)
//
// Mirrors runtime CALLFN: the 256-byte frame is the spill area the callee may
// use for its 16 integer and 16 float register arguments. Call is not NOSPLIT
// and not a WRAPPER, because it is never deferred.
TEXT ·Call(SB), $256-16
	NO_LOCAL_POINTERS
	MOVD	r+8(FP), R19
	LDP	0(R19), (R0, R1)
	LDP	16(R19), (R2, R3)
	LDP	32(R19), (R4, R5)
	LDP	48(R19), (R6, R7)
	LDP	64(R19), (R8, R9)
	LDP	80(R19), (R10, R11)
	LDP	96(R19), (R12, R13)
	LDP	112(R19), (R14, R15)
	FLDPD	128(R19), (F0, F1)
	FLDPD	144(R19), (F2, F3)
	FLDPD	160(R19), (F4, F5)
	FLDPD	176(R19), (F6, F7)
	FLDPD	192(R19), (F8, F9)
	FLDPD	208(R19), (F10, F11)
	FLDPD	224(R19), (F12, F13)
	FLDPD	240(R19), (F14, F15)
	MOVD	fn+0(FP), R26
	MOVD	(R26), R20
	PCDATA	$PCDATA_StackMapIndex, $0
	BL	(R20)
	// The stack may have moved during the call: reload r.
	MOVD	r+8(FP), R19
	STP	(R0, R1), 0(R19)
	STP	(R2, R3), 16(R19)
	STP	(R4, R5), 32(R19)
	STP	(R6, R7), 48(R19)
	STP	(R8, R9), 64(R19)
	STP	(R10, R11), 80(R19)
	STP	(R12, R13), 96(R19)
	STP	(R14, R15), 112(R19)
	FSTPD	(F0, F1), 128(R19)
	FSTPD	(F2, F3), 144(R19)
	FSTPD	(F4, F5), 160(R19)
	FSTPD	(F6, F7), 176(R19)
	FSTPD	(F8, F9), 192(R19)
	FSTPD	(F10, F11), 208(R19)
	FSTPD	(F12, F13), 224(R19)
	FSTPD	(F14, F15), 240(R19)
	RET
