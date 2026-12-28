// Package arm64 lowers SSA to ARM64 rows.
package arm64

import (
	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/jit/compile"
	"github.com/siyul-park/minivm/internal/ssa"
)

// Machine emits ARM64 rows for compile.Lower. X25 holds the frame base,
// the address of the activation's VM slot 0; X16 and X17 are scratch inside
// one lowered row sequence.
type Machine struct {
	*asm.Assembler
	compile.Site
	fn     compile.Layout
	layout jit.ContinuationLayout
	temp   int32
	// entry is the function's own first row, what Context.Natives would
	// hold for it: a self call branches here directly. end is its epilogue,
	// and call where the Go entry stub, past its loads, calls the body
	// through its record's Entry: Restore branches to it once it rewound.
	entry, end, call asm.Label
	// unwind and completion are the blocks Epilogue emits once a suspension
	// branched to them (leaves, completes), zero until then, as label 0 is a
	// block's: the activation's epilogue without its return, leaving for its
	// caller's pad, and the image's completion at the body's root.
	unwind, completion asm.Label
	// guards is the shape every OpGuardShape result admits, so a container
	// operation can assert its own container argument is one.
	guards map[ssa.Value]ssa.Shape
	// views is where the elements of each OpArrayView result's array were when
	// the view ran; array ops naming the result read these.
	views map[ssa.Value]array
	// bounds is the index register and view each OpArrayBound result names.
	bounds map[ssa.Value]bound
	// upvals holds the activation's upvals base once Prologue loads it
	// (Layout.Upvals); upval slots address it.
	upvals asm.VReg
	// flag is the compare Site.Fuse left in the condition flags, true
	// under cond, for the TermBrIf right after it.
	flag ssa.Value
	cond uint8
}

// bound is an index register proven within the view an OpArrayBound names.
type bound struct {
	view  ssa.Value
	index asm.VReg
}

// unit lowers one operation: the steps of it in order. One that cannot lower
// the operation as it stands calls Site.Serve before it emits a row.
type unit func(*Machine, ssa.Operation)

// Ctx holds the *jit.Context for as long as native code runs: the trampoline
// (internal/jit/enter_arm64.s) hands it over in R26 and reads it back on every
// exit, so native code never writes it.
const Ctx = target.X26

// imm12 is the largest immediate the lowerings place in one 12-bit field.
const imm12 = 0xFFF

// units are the units by operation, execs those of the guest opcodes an OpExec
// performs, and calls those of an OpCall by the form of its callee. The
// interpreter performs an operation without one.
var (
	units = [...]unit{
		ssa.OpConst:       (*Machine).constant,
		ssa.OpLoad:        (*Machine).load,
		ssa.OpStore:       (*Machine).store,
		ssa.OpGuardKind:   (*Machine).guardKind,
		ssa.OpGuardShape:  (*Machine).guardShape,
		ssa.OpGuardBounds: (*Machine).guardBounds,
		ssa.OpGuardValue:  (*Machine).guardValue,
		ssa.OpRefRetain:   (*Machine).refRetain,
		ssa.OpRefRelease:  (*Machine).refRelease,
		ssa.OpArrayView:   (*Machine).arrayView,
		ssa.OpArrayBound:  (*Machine).arrayBound,
		ssa.OpBox:         (*Machine).refBox,
		ssa.OpSelect:      (*Machine).choose,

		ssa.OpIntAdd:     (*Machine).intAdd,
		ssa.OpIntSub:     (*Machine).intSub,
		ssa.OpIntMul:     binary(target.MUL),
		ssa.OpIntSDiv:    quotient(target.SDIV),
		ssa.OpIntUDiv:    quotient(target.UDIV),
		ssa.OpIntSRem:    remainder(target.SDIV),
		ssa.OpIntURem:    remainder(target.UDIV),
		ssa.OpIntAnd:     binary(target.AND),
		ssa.OpIntOr:      binary(target.ORR),
		ssa.OpIntXor:     binary(target.EOR),
		ssa.OpIntShl:     binary(target.LSL),
		ssa.OpIntAShr:    binary(target.ASR),
		ssa.OpIntLShr:    binary(target.LSR),
		ssa.OpIntRotl:    (*Machine).intRotl,
		ssa.OpIntRotr:    binary(target.ROR),
		ssa.OpIntClz:     unary(target.CLZ),
		ssa.OpIntCtz:     (*Machine).intCtz,
		ssa.OpIntPopcnt:  (*Machine).intPopcnt,
		ssa.OpIntSExt8:   unary(target.SXTB),
		ssa.OpIntSExt16:  unary(target.SXTH),
		ssa.OpIntSExt32:  unary(target.SXTW),
		ssa.OpIntCmp:     (*Machine).intCmp,
		ssa.OpIntSExt:    unary(target.SXTW),
		ssa.OpIntZExt:    unary(target.UXTW),
		ssa.OpIntWrap:    unary(target.MOVW),
		ssa.OpIntSIToFP:  unary(target.SCVTF),
		ssa.OpIntUIToFP:  unary(target.UCVTF),
		ssa.OpIntBitcast: (*Machine).intBitcast,
		ssa.OpIntSAddOvf: overflow(target.ADDS, target.CondVS),
		ssa.OpIntSSubOvf: overflow(target.SUBS, target.CondVS),
		ssa.OpIntSMulOvf: (*Machine).intSMulOvf,
		ssa.OpIntUAddOvf: overflow(target.ADDS, target.CondCS),
		ssa.OpIntUSubOvf: overflow(target.SUBS, target.CondCC),
		ssa.OpIntUMulOvf: (*Machine).intUMulOvf,

		ssa.OpFloatAdd:       binary(target.FADD),
		ssa.OpFloatSub:       binary(target.FSUB),
		ssa.OpFloatMul:       binary(target.FMUL),
		ssa.OpFloatDiv:       (*Machine).floatDiv,
		ssa.OpFloatMin:       binary(target.FMIN),
		ssa.OpFloatMax:       binary(target.FMAX),
		ssa.OpFloatCopysign:  (*Machine).floatCopysign,
		ssa.OpFloatNeg:       (*Machine).floatNeg,
		ssa.OpFloatAbs:       unary(target.FABS),
		ssa.OpFloatSqrt:      unary(target.FSQRT),
		ssa.OpFloatCeil:      unary(target.FRINTP),
		ssa.OpFloatFloor:     unary(target.FRINTM),
		ssa.OpFloatTrunc:     unary(target.FRINTZ),
		ssa.OpFloatNearest:   unary(target.FRINTN),
		ssa.OpFloatCmp:       (*Machine).floatCmp,
		ssa.OpFloatFPExt:     unary(target.FCVT),
		ssa.OpFloatFPTrunc:   (*Machine).floatFPTrunc,
		ssa.OpFloatFPToSISat: unary(target.FCVTZS),
		ssa.OpFloatFPToUISat: unary(target.FCVTZU),
		ssa.OpFloatBitcast:   unary(target.FMOV),

		ssa.OpRefCmp:           (*Machine).refCmp,
		ssa.OpRefIsNull:        (*Machine).refIsNull,
		ssa.OpRefTest:          (*Machine).refTest,
		ssa.OpRefCast:          (*Machine).refCast,
		ssa.OpStringCmp:        (*Machine).stringCmp,
		ssa.OpStringLen:        (*Machine).stringLen,
		ssa.OpArrayNewDefault:  (*Machine).arrayNewDefault,
		ssa.OpArrayGet:         (*Machine).arrayGet,
		ssa.OpArraySet:         (*Machine).arraySet,
		ssa.OpArrayLen:         (*Machine).arrayLen,
		ssa.OpStructNewDefault: (*Machine).structNewDefault,
		ssa.OpStructGet:        (*Machine).structGet,
		ssa.OpStructSet:        (*Machine).structSet,
		ssa.OpMapLen:           (*Machine).mapLen,
		ssa.OpMapGet:           (*Machine).mapGet,
		ssa.OpMapLookup:        (*Machine).mapLookup,
		ssa.OpMapSet:           (*Machine).mapSet,
		ssa.OpMapDelete:        (*Machine).mapDelete,
		ssa.OpNext:             (*Machine).next,
	}
	execs = map[instr.Opcode]unit{
		instr.STRUCT_NEW:   (*Machine).structNew,
		instr.ARRAY_APPEND: (*Machine).arrayAppend,
	}
	calls = map[ssa.Form]unit{
		ssa.FormNone:      (*Machine).callKnown,
		ssa.FormClosure:   (*Machine).callKnown,
		ssa.FormSignature: (*Machine).callAny,
		ssa.FormResume:    (*Machine).resume,
		ssa.FormSuspend:   (*Machine).suspend,
	}
)

// New returns an ARM64 machine.
func New() *Machine {
	return &Machine{}
}

// Arch returns the ARM64 assembler target.
func (m *Machine) Arch() asm.Arch {
	return target.New()
}

// Reserve returns the scratch, budget, frame-base, context, and record-pointer
// registers, and Go's goroutine register X28, which the trampoline does not
// restore on its way back to Go.
func (m *Machine) Reserve() []asm.PReg {
	return []asm.PReg{target.X16, target.X17, target.X24, target.X25, Ctx, target.X27, target.X28}
}

// Lower emits op. The function op belongs to has passed [ssa.Verify], which
// fixes op's operand and result counts and types.
func (m *Machine) Lower(op ssa.Operation) {
	if u := lookup(op); u != nil {
		u(m, op)
		return
	}
	m.Serve()
}

// lookup returns the unit of op, nil when it has none.
func lookup(op ssa.Operation) unit {
	switch op.Op {
	case ssa.OpExec:
		return execs[op.Code]
	case ssa.OpCall:
		return calls[op.Shape.Form]
	}
	return units[op.Op]
}

func (m *Machine) constant(op ssa.Operation) {
	m.Const(m.Reg(op.Results[0]), op.Const)
}

// refBox boxes a scalar into an owned reference.
func (m *Machine) refBox(op ssa.Operation) {
	m.Emit(target.MOV(m.Reg(op.Results[0]), m.box(op.Args[0])))
}

func (m *Machine) refRetain(op ssa.Operation) {
	m.retain(m.Reg(op.Args[0]))
}

func (m *Machine) refRelease(op ssa.Operation) {
	m.release(m.Reg(op.Args[0]))
}

// choose is the select operation: the first operand when the third is not zero,
// else the second.
func (m *Machine) choose(op ssa.Operation) {
	yes, no, dst := m.Reg(op.Args[0]), m.Reg(op.Args[1]), m.Reg(op.Results[0])
	m.Emit(target.CMPI(m.Reg(op.Args[2]), 0))
	if dst.Type() == asm.RegTypeFloat {
		m.Emit(target.FCSEL(dst, yes, no, target.CondNE))
		return
	}
	m.Emit(target.CSEL(dst, yes, no, target.CondNE))
}
