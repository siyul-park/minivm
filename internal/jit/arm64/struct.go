package arm64

import (
	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

// bin is a type's bin of default objects (Context.Bins): at offset at of entry,
// n boxed refs at refs, each with count 1 and native code's alone to take, so
// neither a count nor a Go pointer is written. The interpreter makes the object
// of an empty bin, and fills it.
type bin struct {
	entry, n, refs asm.VReg
	at             int
	empty, resume  asm.Label
}

// structNew takes a struct.new's object from its type's bin and writes its
// fields, converting each operand as SetField does. A ref field holds its own
// reference. An empty bin bridges before any field is written, so the
// stack handler sees the operands untouched.
func (m *Machine) structNew(op ssa.Operation) {
	record, ok := m.Declared(op.Shape.Index).(*types.StructType)
	if op.Shape.Form != ssa.FormStruct || !ok || len(record.Fields) != len(op.Args) {
		m.Serve()
		return
	}
	for i, field := range record.Fields {
		if !converts(m.Type(op.Args[i]).Kind(), field.Kind) {
			m.Serve()
			return
		}
	}

	b := m.bin(op)
	m.stock(b)
	m.pick(op, b)
	base := m.fields(m.container(m.Reg(op.Results[0])))
	for i, f := range record.Fields {
		m.initField(base, i, f.Kind, op.Args[i])
	}
	m.Bind(b.resume)
}

// initField writes v to field i of kind k of a struct just taken, whose data
// is at base. A ref field holds its own reference.
func (m *Machine) initField(base asm.VReg, i int, k types.Kind, v ssa.Value) {
	at := address{base: base, offset: int16(i * 8)}
	if i > imm12 {
		index := m.vreg()
		m.ldi(index, uint64(i))
		at = address{base: m.offset(base, index, 3)}
	}
	if k == types.KindRef {
		m.retain(m.Reg(v))
	}
	m.stx(m.field(v, k), at)
}

// structGet loads the field at an index off a guarded struct. The shape guard
// pinned the struct type, so the field kind is the result's own static type and
// no bounds check applies. A ref field is retained, matching stack-code
// STRUCT_GET.
func (m *Machine) structGet(op ssa.Operation) {
	if !m.record(op) {
		return
	}
	dst, kind := m.Reg(op.Results[0]), m.Type(op.Results[0]).Kind()
	m.get(m.fieldAt(op, stride(kind)), kind, dst)
	if kind == types.KindRef {
		m.retain(dst)
	}
}

// structSet writes a statically typed value to a guarded struct. A struct.set
// specialized (op.Shape) to the struct type the guard pins names the kind of
// its constant field, and the value converts to it. Else bounds use the
// runtime field count, and a field whose declared kind differs from the
// value's deopts, since stack-code SetField converts by the declared kind. A ref
// field releases the old value and adopts the new one.
func (m *Machine) structSet(op ssa.Operation) {
	if !m.record(op) {
		return
	}
	kind := m.Type(op.Args[2]).Kind()
	if op.Shape.Type != 0 && op.Shape.Type == m.guards[op.Args[0]].Type {
		m.fieldSet(op, op.Shape.Elem)
		return
	}
	m.setField(m.declaredAt(op, kind), op.Args[2], kind)
}

// declaredAt addresses the field op names by the runtime field table of its
// struct: it traps on an index past it, and deopts a field of another declared
// kind than kind.
func (m *Machine) declaredAt(op ssa.Operation, kind types.Kind) address {
	data := m.container(m.Reg(op.Args[0]))
	typ := m.vreg()
	m.ldr(typ, data, jit.OffsetStructTyp)
	length := m.vreg()
	m.ldr(length, typ, jit.OffsetStructTypeFields+jit.OffsetSliceLen)
	idx := m.index(m.Reg(op.Args[1]), length)
	m.bnkind(typ, idx, kind)
	return address{base: m.offset(m.fields(data), idx, 3)}
}

// bnkind deopts unless field idx of the struct type typ is declared of kind.
func (m *Machine) bnkind(typ, idx asm.VReg, kind types.Kind) {
	fields, row := m.vreg(), m.vreg()
	m.ldr(fields, typ, jit.OffsetStructTypeFields)
	m.ldi(target.X16, uint64(jit.SizeofStructField))
	m.Emit(target.MUL(row, idx, target.X16), target.ADD(row, fields, row))
	m.Emit(target.LDRB(target.X16, row, int16(jit.OffsetStructFieldKind)))
	m.bcmpi(target.OpBNE, target.X16, uint16(kind), m.Deopt(jit.ClassDeopt))
}

// fieldSet writes the constant field op names of a struct whose type the guard
// pinned, of declared kind k.
func (m *Machine) fieldSet(op ssa.Operation, k types.Kind) {
	c, ok := m.Word(op.Args[1])
	if !ok || int32(c) < 0 || !converts(m.Type(op.Args[2]).Kind(), k) {
		m.Serve()
		return
	}
	m.setField(m.fieldAt(op, 8), op.Args[2], k)
}

// setField writes v to the field of kind k at at, which adopts a reference and
// releases the one it held.
func (m *Machine) setField(at address, v ssa.Value, k types.Kind) {
	val := m.field(v, k)
	if k == types.KindRef {
		m.replace(at, val)
		return
	}
	m.stx(val, at)
}

// record reports whether a guard proved the operand of op a struct, and has the
// interpreter perform op when none did.
func (m *Machine) record(op ssa.Operation) bool {
	if m.guards[op.Args[0]].Form != ssa.FormStruct {
		m.Serve()
		return false
	}
	return true
}

// fieldAt addresses the field op names, of size bytes: at an immediate offset
// when the index is a constant whose offset fits the access.
func (m *Machine) fieldAt(op ssa.Operation, size int) address {
	at := address{base: m.fields(m.container(m.Reg(op.Args[0])))}
	if c, ok := m.Word(op.Args[1]); ok && int32(c) >= 0 && int(int32(c))*8/size <= imm12 {
		at.offset = int16(c * 8)
		return at
	}
	idx := m.vreg()
	m.Emit(target.SXTW(idx, m.Reg(op.Args[1])))
	at.base = m.offset(at.base, idx, 3)
	return at
}

// fields loads the data of the struct data.
func (m *Machine) fields(data asm.VReg) asm.VReg {
	base := m.vreg()
	m.ldr(base, data, jit.OffsetStructData)
	return base
}

// field returns v widened to a struct.Data slot's 64 bits for a field of kind
// k, converting a narrow v as Struct.SetField does. Unlike box, an i64 or f64
// stores its raw bits, since struct.Data is not NaN-boxed.
func (m *Machine) field(v ssa.Value, k types.Kind) asm.Reg {
	src, from := m.Reg(v), m.Type(v).Kind()
	if k == types.KindI1 && from != types.KindI1 {
		if from == types.KindI8 {
			m.Emit(target.SBFX(target.W16, src, 0, 8))
			m.nonzero(target.X16, target.W16)
		} else {
			m.nonzero(target.X16, src)
		}
		return target.X16
	}
	if k == types.KindI8 || from == types.KindI8 {
		k = types.KindI8
	}
	switch k {
	case types.KindI64, types.KindF64, types.KindRef:
		return src
	case types.KindF32:
		m.fmov(target.W16, src)
	case types.KindI8:
		// SetField stores uint64(uint32(int32(val.I8()))): SBFX into W16
		// sign-extends to 32 bits and zeroes the upper 32.
		m.Emit(target.SBFX(target.W16, src, 0, 8))
	default: // KindI1, KindI32
		m.Emit(target.UXTW(target.X16, src))
	}
	return target.X16
}

// structNewDefault takes the struct the first bin of the type holds.
func (m *Machine) structNewDefault(op ssa.Operation) {
	b := m.bin(op)
	m.stock(b)
	m.pick(op, b)
	m.Bind(b.resume)
}

// arrayNewDefault takes an array of the length operand from the bin of its
// size: the length itself below the last size, and the last size from there
// up. A bin holds arrays of one length, so any other length, a negative one
// included, which compares as huge, is the interpreter's.
func (m *Machine) arrayNewDefault(op ssa.Operation) {
	b := m.bin(op)
	length, held := m.sizeBin(b, op.Args[0])
	m.stock(b)
	m.bnlen(b, held, length)
	m.pick(op, b)
	m.Bind(b.resume)
}

// sizeBin moves b.entry to the bin of the size of the array length v, and
// returns that length and a register for the length the bin's arrays have.
func (m *Machine) sizeBin(b bin, v ssa.Value) (length, held asm.VReg) {
	length, held, size := m.vreg(), m.vreg(), m.vreg()
	m.Emit(target.SXTW(length, m.Reg(v)))
	m.ldi(target.X17, jit.Sizes-1)
	m.Emit(target.CMPI(length, jit.Sizes-1), target.CSEL(size, length, target.X17, target.CondCC))
	m.ldi(target.X16, uint64(jit.SizeofBin))
	m.Emit(target.MADD(b.entry, size, target.X16, b.entry))
	return length, held
}

// bnlen leaves for the interpreter unless the arrays of b have length, read
// into held.
func (m *Machine) bnlen(b bin, held, length asm.VReg) {
	m.ldr(held, b.entry, uintptr(b.at)+jit.OffsetBinLen)
	m.bcmp(target.OpBNE, length, held, b.empty)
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

// bin finds the first bin of the type op names: the bytecode operand, which
// verification bounds by the program's types.
func (m *Machine) bin(op ssa.Operation) bin {
	b := bin{at: op.Shape.Index * jit.Sizes * int(jit.SizeofBin)}
	b.empty, b.resume = m.Bridge()
	b.entry, b.n, b.refs = m.vreg(), m.vreg(), m.vreg()
	m.ldr(b.entry, Ctx, jit.OffsetBins)
	if b.at+int(jit.OffsetBinLen) > 8*imm12 {
		m.ldi(target.X16, uint64(b.at))
		m.Emit(target.ADD(b.entry, b.entry, target.X16))
		b.at = 0
	}
	return b
}

// stock loads how many objects b holds, and leaves for the interpreter when it
// holds none.
func (m *Machine) stock(b bin) {
	m.ldr(b.n, b.entry, uintptr(b.at)+jit.OffsetBinN)
	m.cbz(b.n, b.empty)
}

// pick takes the last object of b, op's result.
func (m *Machine) pick(op ssa.Operation, b bin) {
	m.Emit(target.SUBI(b.n, b.n, 1))
	m.str(b.n, b.entry, uintptr(b.at)+jit.OffsetBinN)
	m.ldr(b.refs, b.entry, uintptr(b.at))
	m.ldr(m.Reg(op.Results[0]), m.offset(b.refs, b.n, 3), 0)
}

// converts reports whether field converts a value of kind from into a field of
// kind to: the same kind, or one narrow kind into another.
func converts(from, to types.Kind) bool {
	narrow := func(k types.Kind) bool { return k == types.KindI1 || k == types.KindI8 || k == types.KindI32 }
	return from == to || narrow(from) && narrow(to)
}
