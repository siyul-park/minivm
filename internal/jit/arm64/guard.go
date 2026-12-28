package arm64

import (
	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/ssa"
)

// guardKind lowers guard.kind: a raw i64 slot word unboxes as threaded borrowI64
// does, deopting a ref to any other object; a boxed ref word must hold the
// result's scalar kind inline, and deopts otherwise. A heap cell has an
// identity a value read once would lose. X16 and X17 are scratch.
func (m *Machine) guardKind(op ssa.Operation) {
	src, dst := m.Reg(op.Args[0]), m.Reg(op.Results[0])
	if m.Type(op.Args[0]) != ssa.TypeRef {
		m.i64(src, dst, m.Deopt(jit.ClassDeopt))
		return
	}
	k := m.Type(op.Results[0]).Kind()
	if _, ok := cells[k]; !ok {
		m.Serve()
		return
	}
	hit := m.Label()
	m.tag(src, k, hit)
	m.Emit(target.BLabel(m.Deopt(jit.ClassDeopt)))
	m.Bind(hit)
	m.payload(dst, src, k)
}

// guardValue lowers guard.value: Args[0] must equal the admitted word Args[1],
// or the guard deopts. Result is Args[0]'s own word.
func (m *Machine) guardValue(op ssa.Operation) {
	got, want := m.Reg(op.Args[0]), m.Reg(op.Args[1])
	m.Emit(target.CMP(got, want), target.BCondLabel(target.OpBNE, m.Deopt(jit.ClassDeopt)))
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
		m.expectRef(ref, m.Deopt(jit.ClassDeopt))
	}
	addr := m.heap(ref)
	m.Emit(target.LDR(target.X16, addr, 0))
	m.expect(uint64(expected), m.Deopt(jit.ClassDeopt))
	switch {
	case op.Shape.Form == ssa.FormStruct && op.Shape.Type != 0:
		m.Emit(target.LDR(target.X16, addr, int16(jit.OffsetData)), target.LDR(target.X16, target.X16, int16(jit.OffsetStructTyp)))
		m.expect(uint64(op.Shape.Type), m.Deopt(jit.ClassDeopt))
	case op.Shape.Form == ssa.FormMap:
		m.Emit(target.LDR(target.X16, addr, int16(jit.OffsetData)), target.LDR(target.X16, target.X16, int16(jit.OffsetMapTyp)))
		m.Emit(target.LDRH(target.W16, target.X16, int16(jit.OffsetMapTypeKinds)))
		m.expect(uint64(op.Shape.Key)|uint64(op.Shape.Elem)<<8, m.Deopt(jit.ClassDeopt))
	case op.Shape.Form == ssa.FormClosure:
		m.closure(addr, op.Shape)
	}
	m.Move(m.Reg(op.Results[0]), ref)
	m.guards[op.Results[0]] = op.Shape
}

// closure deopts unless the *types.Closure at heap slot addr calls
// shape.Function, has type shape.Type, and holds at least shape.Captures
// upvals.
func (m *Machine) closure(addr asm.VReg, shape ssa.Shape) {
	data := m.vreg()
	m.Emit(target.LDR(data, addr, int16(jit.OffsetData)), target.LDR(target.W16, data, int16(jit.OffsetClosureFn)))
	m.expect(uint64(shape.Function), m.Deopt(jit.ClassDeopt))
	m.Emit(target.LDR(target.X16, data, int16(jit.OffsetClosureTyp)))
	m.expect(uint64(shape.Type), m.Deopt(jit.ClassDeopt))
	if shape.Captures == 0 {
		return
	}
	m.Emit(target.LDR(target.X16, data, int16(jit.OffsetClosureUpvals+jit.OffsetSliceLen)))
	if shape.Captures <= imm12 {
		m.Emit(target.CMPI(target.X16, uint16(shape.Captures)))
	} else {
		m.Emit(target.LDI(target.X17, uint64(shape.Captures))...)
		m.Emit(target.CMP(target.X16, target.X17))
	}
	m.Emit(target.BCondLabel(target.OpBCC, m.Deopt(jit.ClassDeopt)))
}

// arrayView loads a guarded array's element pointer and length for the array
// ops naming op's result, which is the same reference.
func (m *Machine) arrayView(op ssa.Operation) {
	if a, ok := m.elements(op); ok {
		m.Move(m.Reg(op.Results[0]), m.Reg(op.Args[0]))
		m.views[op.Results[0]] = a
	}
}

// arrayBound records op's index as proven within the view op names, for the
// array ops indexed by op's result: it emits no rows, and nothing else reads
// the result's register.
func (m *Machine) arrayBound(op ssa.Operation) {
	if _, ok := m.views[op.Args[1]]; !ok {
		m.Serve()
		return
	}
	m.bounds[op.Results[0]] = bound{view: op.Args[1], index: m.Reg(op.Args[0])}
}

// guardBounds lowers guard.bounds: it deopts unless the limit is at most the
// length, signed.
func (m *Machine) guardBounds(op ssa.Operation) {
	m.Emit(target.CMP(m.Reg(op.Args[0]), m.Reg(op.Args[1])), target.BCondLabel(target.OpBGT, m.Deopt(jit.ClassDeopt)))
}
