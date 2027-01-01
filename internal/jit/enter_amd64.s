#include "go_asm.h"
#include "textflag.h"

// The jit runtime's native stack trampoline. BX holds the *State (the
// Context, which State leads) for as long as native code runs and native code
// never writes it; it must be the context register internal/jit/amd64 pins
// (internal/jit/amd64.Ctx). Go's SP and BP live in the state from the moment
// control leaves Go until the moment it returns, so nothing below ever touches
// the goroutine stack. Go's own fixed registers, R14 and X15, are the ABI0
// wrappers' to restore.

// func enter(code uintptr, s *State)
TEXT ·enter(SB), NOSPLIT|NOFRAME, $0-16
	MOVQ	code+0(FP), AX
	MOVQ	s+8(FP), BX
	MOVQ	SP, (State_link+0)(BX)
	MOVQ	BP, (State_link+8)(BX)
	MOVQ	State_nsp(BX), CX
	MOVQ	CX, State_base(BX)
	MOVQ	CX, SP
	CALL	AX
	// A native activation returned: its entry SP is the native SP again.
	MOVQ	SP, State_nsp(BX)
	MOVQ	$0, State_exited(BX)
	MOVQ	(State_link+8)(BX), BP
	MOVQ	(State_link+0)(BX), SP
	RET

// func resume(s *State)
//
// Resuming is the exit stub's call returning: every register the stub saved
// comes back, and the stack pointer is the one native code called from. The
// resume address goes through the state, which is still at hand once every
// register holds native code's value.
TEXT ·resume(SB), NOSPLIT|NOFRAME, $0-8
	MOVQ	s+0(FP), BX
	MOVQ	SP, (State_link+0)(BX)
	MOVQ	BP, (State_link+8)(BX)
	MOVQ	State_nsp(BX), SP
	MOVQ	240(SP), AX
	MOVQ	AX, (State_link+16)(BX)
	MOVSD	256(SP), X0
	MOVSD	264(SP), X1
	MOVSD	272(SP), X2
	MOVSD	280(SP), X3
	MOVSD	288(SP), X4
	MOVSD	296(SP), X5
	MOVSD	304(SP), X6
	MOVSD	312(SP), X7
	MOVSD	320(SP), X8
	MOVSD	328(SP), X9
	MOVSD	336(SP), X10
	MOVSD	344(SP), X11
	MOVSD	352(SP), X12
	MOVSD	360(SP), X13
	MOVSD	368(SP), X14
	MOVSD	376(SP), X15
	MOVQ	0(SP), AX
	MOVQ	8(SP), CX
	MOVQ	16(SP), DX
	MOVQ	40(SP), BP
	MOVQ	48(SP), SI
	MOVQ	56(SP), DI
	MOVQ	64(SP), R8
	MOVQ	72(SP), R9
	MOVQ	80(SP), R10
	MOVQ	88(SP), R11
	MOVQ	96(SP), R12
	MOVQ	104(SP), R13
	MOVQ	112(SP), R14
	MOVQ	120(SP), R15
	ADDQ	$const_regfile, SP
	// JMP, not RET: see ints.
	JMP	(State_link+16)(BX)

// func exit()
//
// Native code arrives here by CALL, whose return address, where Resume
// continues, takes the last cell of the register file. exit stores the float
// half of the file ints then pushes, and continues there.
TEXT ·exit(SB), NOSPLIT|NOFRAME, $0-0
	SUBQ	$(const_regfile-8), SP
	MOVSD	X0, 256(SP)
	MOVSD	X1, 264(SP)
	MOVSD	X2, 272(SP)
	MOVSD	X3, 280(SP)
	MOVSD	X4, 288(SP)
	MOVSD	X5, 296(SP)
	MOVSD	X6, 304(SP)
	MOVSD	X7, 312(SP)
	MOVSD	X8, 320(SP)
	MOVSD	X9, 328(SP)
	MOVSD	X10, 336(SP)
	MOVSD	X11, 344(SP)
	MOVSD	X12, 352(SP)
	MOVSD	X13, 360(SP)
	MOVSD	X14, 368(SP)
	MOVSD	X15, 376(SP)
	ADDQ	$(const_regfile-8), SP
	JMP	·ints(SB)

// func ints()
//
// Returning to Go reuses the SP and BP the most recent enter or resume saved.
TEXT ·ints(SB), NOSPLIT|NOFRAME, $0-0
	SUBQ	$(const_regfile-8), SP
	MOVQ	AX, 0(SP)
	MOVQ	CX, 8(SP)
	MOVQ	DX, 16(SP)
	MOVQ	BP, 40(SP)
	MOVQ	SI, 48(SP)
	MOVQ	DI, 56(SP)
	MOVQ	R8, 64(SP)
	MOVQ	R9, 72(SP)
	MOVQ	R10, 80(SP)
	MOVQ	R11, 88(SP)
	MOVQ	R12, 96(SP)
	MOVQ	R13, 104(SP)
	MOVQ	R14, 112(SP)
	MOVQ	R15, 120(SP)
	MOVQ	(const_regfile-8)(SP), AX
	MOVQ	AX, 240(SP)
	MOVQ	SP, State_nsp(BX)
	MOVQ	$1, State_exited(BX)
	MOVQ	(State_link+8)(BX), BP
	MOVQ	(State_link+0)(BX), SP
	// JMP, not RET, here and in resume: the CPU predicts a RET to return to
	// its latest CALL, which here is on the other side of the switch.
	POPQ	AX
	JMP	AX

// func stubs() (exit, ints uintptr)
TEXT ·stubs(SB), NOSPLIT, $0-16
	LEAQ	·exit(SB), AX
	MOVQ	AX, exit+0(FP)
	LEAQ	·ints(SB), AX
	MOVQ	AX, ints+8(FP)
	RET
