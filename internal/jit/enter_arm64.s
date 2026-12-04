#include "go_asm.h"
#include "textflag.h"

// The jit runtime's native stack trampoline. R26 holds the *State (the
// Context, which State leads) for as long as native code runs and native code
// never writes it; it must be the context register internal/jit/arm64 pins
// (internal/jit/arm64.Ctx). R16 and R17 are scratch. Go's
// SP, FP, and LR live in the state from the moment control leaves Go until
// the moment it returns, so nothing below ever touches the goroutine stack.

// func enter(code uintptr, s *State)
TEXT ·enter(SB), NOSPLIT|NOFRAME, $0-16
	MOVD	code+0(FP), R16
	MOVD	s+8(FP), R26
	MOVD	RSP, R17
	MOVD	R17, (State_link+0)(R26)
	MOVD	R29, (State_link+8)(R26)
	MOVD	R30, (State_link+16)(R26)
	MOVD	State_nsp(R26), R17
	MOVD	R17, State_base(R26)
	MOVD	R17, RSP
	BL	(R16)
	// A native activation returned: its entry SP is the native SP again.
	MOVD	RSP, R17
	MOVD	R17, State_nsp(R26)
	MOVD	ZR, State_exited(R26)
	MOVD	(State_link+0)(R26), R17
	MOVD	R17, RSP
	MOVD	(State_link+8)(R26), R29
	MOVD	(State_link+16)(R26), R30
	RET

// func resume(s *State)
//
// Resuming is the exit stub's call returning: every register the stub saved
// comes back and LR is the resume address, so native code that exits keeps
// its own LR in its frame exactly as it would around any other call.
TEXT ·resume(SB), NOSPLIT|NOFRAME, $0-8
	MOVD	s+0(FP), R26
	MOVD	RSP, R17
	MOVD	R17, (State_link+0)(R26)
	MOVD	R29, (State_link+8)(R26)
	MOVD	R30, (State_link+16)(R26)
	MOVD	State_nsp(R26), R17
	MOVD	R17, RSP
	FLDPD	256(RSP), (F0, F1)
	FLDPD	272(RSP), (F2, F3)
	FLDPD	288(RSP), (F4, F5)
	FLDPD	304(RSP), (F6, F7)
	FLDPD	320(RSP), (F8, F9)
	FLDPD	336(RSP), (F10, F11)
	FLDPD	352(RSP), (F12, F13)
	FLDPD	368(RSP), (F14, F15)
	FLDPD	384(RSP), (F16, F17)
	FLDPD	400(RSP), (F18, F19)
	FLDPD	416(RSP), (F20, F21)
	FLDPD	432(RSP), (F22, F23)
	FLDPD	448(RSP), (F24, F25)
	FLDPD	464(RSP), (F26, F27)
	FLDPD	480(RSP), (F28, F29)
	FLDPD	496(RSP), (F30, F31)
	LDP	0(RSP), (R0, R1)
	LDP	16(RSP), (R2, R3)
	LDP	32(RSP), (R4, R5)
	LDP	48(RSP), (R6, R7)
	LDP	64(RSP), (R8, R9)
	LDP	80(RSP), (R10, R11)
	LDP	96(RSP), (R12, R13)
	LDP	112(RSP), (R14, R15)
	LDP	152(RSP), (R19, R20)
	LDP	168(RSP), (R21, R22)
	LDP	184(RSP), (R23, R24)
	MOVD	200(RSP), R25
	MOVD	216(RSP), R27
	MOVD	232(RSP), R29
	MOVD	240(RSP), R30
	ADD	$const_regfile, RSP
	// BR, not RET: see ints.
	JMP	(R30)

// func exit()
//
// Native code arrives here by BLR, so LR is where Resume continues; whatever
// it wrote before calling is its own to read back. exit stores the float
// half of the register file ints then pushes, and continues there.
TEXT ·exit(SB), NOSPLIT|NOFRAME, $0-0
	SUB	$const_regfile, RSP
	FSTPD	(F0, F1), 256(RSP)
	FSTPD	(F2, F3), 272(RSP)
	FSTPD	(F4, F5), 288(RSP)
	FSTPD	(F6, F7), 304(RSP)
	FSTPD	(F8, F9), 320(RSP)
	FSTPD	(F10, F11), 336(RSP)
	FSTPD	(F12, F13), 352(RSP)
	FSTPD	(F14, F15), 368(RSP)
	FSTPD	(F16, F17), 384(RSP)
	FSTPD	(F18, F19), 400(RSP)
	FSTPD	(F20, F21), 416(RSP)
	FSTPD	(F22, F23), 432(RSP)
	FSTPD	(F24, F25), 448(RSP)
	FSTPD	(F26, F27), 464(RSP)
	FSTPD	(F28, F29), 480(RSP)
	FSTPD	(F30, F31), 496(RSP)
	ADD	$const_regfile, RSP
	JMP	·ints(SB)

// func ints()
//
// Returning to Go reuses the SP, FP, and LR the most recent enter or resume
// saved.
TEXT ·ints(SB), NOSPLIT|NOFRAME, $0-0
	SUB	$const_regfile, RSP
	STP	(R0, R1), 0(RSP)
	STP	(R2, R3), 16(RSP)
	STP	(R4, R5), 32(RSP)
	STP	(R6, R7), 48(RSP)
	STP	(R8, R9), 64(RSP)
	STP	(R10, R11), 80(RSP)
	STP	(R12, R13), 96(RSP)
	STP	(R14, R15), 112(RSP)
	STP	(R19, R20), 152(RSP)
	STP	(R21, R22), 168(RSP)
	STP	(R23, R24), 184(RSP)
	MOVD	R25, 200(RSP)
	MOVD	R27, 216(RSP)
	MOVD	R29, 232(RSP)
	MOVD	R30, 240(RSP)
	MOVD	RSP, R16
	MOVD	R16, State_nsp(R26)
	MOVD	$1, R16
	MOVD	R16, State_exited(R26)
	MOVD	(State_link+0)(R26), R16
	MOVD	R16, RSP
	MOVD	(State_link+8)(R26), R29
	MOVD	(State_link+16)(R26), R30
	// BR, not RET, here and in resume. RET would pop the return-address
	// stack entry the caller's BL pushed, which names the other side of the
	// switch, and mispredict on every exit and every resume. BR is predicted,
	// but leaves both entries pushed, so the returns that unwind past the
	// activation mispredict once per entry that exited. Measured: BR saves
	// ~18 ns per served exit and costs ~40 ns per such entry, so an entry
	// that serves one exit is slower and one that serves more is faster.
	JMP	(R30)

// func stubs() (exit, ints uintptr)
TEXT ·stubs(SB), NOSPLIT, $0-16
	MOVD	$·exit(SB), R0
	MOVD	R0, exit+0(FP)
	MOVD	$·ints(SB), R0
	MOVD	R0, ints+8(FP)
	RET
