package arm64

import (
	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/ssa"
)

// guardKind lowers guard.kind: a raw i64 slot word unboxes as stack-code borrowI64
// does, deopting a ref to any other object; a boxed ref word must hold the
// result's scalar kind inline, and deopts otherwise. A heap cell has an
// identity a value read once would lose. X16 and X17 are scratch.
func (m *Machine) guardKind(op ssa.Operation) {
	src, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	if m.Type(op.Args[0]) != ssa.TypeRef {
		m.borrowI64(src, dst, m.Deopt(jit.ClassDeopt))
		return
	}
	k := m.Type(op.Results[0]).Kind()
	if _, ok := cells[k]; !ok {
		m.Serve()
		return
	}
	hit := m.Label()
	m.tag(src, k, hit)
	m.b(m.Deopt(jit.ClassDeopt))
	m.Bind(hit)
	m.unboxInline(dst, src, k)
}

// guardValue lowers guard.value: Args[0] must equal the admitted word Args[1],
// or the guard deopts. Result is Args[0]'s own word.
func (m *Machine) guardValue(op ssa.Operation) {
	got, want := m.Reg(op.Args[0]), m.Reg(op.Args[1])
	m.bcmp(target.OpBNE, got, want, m.Deopt(jit.ClassDeopt))
	m.Move(m.Reg(op.Results[0]), got)
}

// guardShape lowers guard.shape. It admits only the representation and optional
// concrete type encoded by Shape; null, host, or mismatched containers deopt.
// A closure guard first deopts a word that is no reference at all, since a
// dynamic callee may hold any value.
func (m *Machine) guardShape(op ssa.Operation) {
	expected := itab(op.Shape)
	if expected == 0 {
		m.Serve()
		return
	}
	ref := m.Reg(op.Args[0])
	if op.Shape.Form == ssa.FormClosure {
		m.bnref(ref, m.Deopt(jit.ClassDeopt))
	}
	addr := m.heap(ref)
	m.bnitab(addr, expected, m.Deopt(jit.ClassDeopt))
	switch {
	case op.Shape.Form == ssa.FormStruct && op.Shape.Type != 0:
		m.guardStruct(addr, op.Shape)
	case op.Shape.Form == ssa.FormMap:
		m.guardMap(addr, op.Shape)
	case op.Shape.Form == ssa.FormClosure:
		m.guardClosure(addr, op.Shape)
	}
	m.Move(m.Reg(op.Results[0]), ref)
	m.guards[op.Results[0]] = op.Shape
}

// guardStruct deopts unless the struct at heap slot addr is of shape.Type.
func (m *Machine) guardStruct(addr asm.VReg, shape ssa.Shape) {
	m.ldr(target.X16, addr, jit.OffsetData)
	m.ldr(target.X16, target.X16, jit.OffsetStructTyp)
	m.bnei(uint64(shape.Type), m.Deopt(jit.ClassDeopt))
}

// guardMap deopts unless the map at heap slot addr has shape's key and element
// kinds.
func (m *Machine) guardMap(addr asm.VReg, shape ssa.Shape) {
	m.ldr(target.X16, addr, jit.OffsetData)
	m.ldr(target.X16, target.X16, jit.OffsetMapTyp)
	m.Emit(target.LDRH(target.W16, target.X16, int16(jit.OffsetMapTypeKinds)))
	m.bnei(uint64(shape.Key)|uint64(shape.Elem)<<8, m.Deopt(jit.ClassDeopt))
}

// guardClosure deopts unless the *types.Closure at heap slot addr calls
// shape.Function, has type shape.Type, and holds at least shape.Captures
// upvals.
func (m *Machine) guardClosure(addr asm.VReg, shape ssa.Shape) {
	data := m.data(addr)
	m.Emit(target.LDR(target.W16, data, int16(jit.OffsetClosureFn)))
	m.bnei(uint64(shape.Function), m.Deopt(jit.ClassDeopt))
	m.ldr(target.X16, data, jit.OffsetClosureTyp)
	m.bnei(uint64(shape.Type), m.Deopt(jit.ClassDeopt))
	if shape.Captures == 0 {
		return
	}
	m.ldr(target.X16, data, jit.OffsetClosureUpvals+jit.OffsetSliceLen)
	if shape.Captures <= imm12 {
		m.Emit(target.CMPI(target.X16, uint16(shape.Captures)))
	} else {
		m.ldi(target.X17, uint64(shape.Captures))
		m.Emit(target.CMP(target.X16, target.X17))
	}
	m.bc(target.OpBCC, m.Deopt(jit.ClassDeopt))
}

// guardBounds lowers guard.bounds: it deopts unless the limit is at most the
// length, signed.
func (m *Machine) guardBounds(op ssa.Operation) {
	m.Emit(target.CMP(m.Reg(op.Args[0]), m.Reg(op.Args[1])), target.BCondLabel(target.OpBGT, m.Deopt(jit.ClassDeopt)))
}
