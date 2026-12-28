package arm64

import (
	"github.com/siyul-park/minivm/internal/asm"
	target "github.com/siyul-park/minivm/internal/asm/arm64"
	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/ssa"
	"github.com/siyul-park/minivm/types"
)

// entry is where a probe of a guarded map ends: at hit, the full slot that
// holds the key, whose index in the table is index, or at miss. A key only the
// interpreter resolves leaves for it and resumes at resume.
type entry struct {
	shape             ssa.Shape
	data, slot, index asm.VReg
	table             table
	hit, miss, resume asm.Label
	bridges           bool
}

// table is the words of a guarded map's table that a probe reads: the map's
// own data word, the control bytes, the key and value words, and the mask.
type table struct {
	data, ctrl, slots, mask asm.VReg
}

// key is what a map operation derives from its key operand: the table word,
// the base hash home mixes, and, for a String, the data pointer and size the
// probe compares by content (zero registers otherwise). A mixed key may be no
// String: its size is -1 when the probe compares by word alone, and -2 when
// the key is an i64 beyond the inline range, which the table holds as an I64
// cell, so ptr is its value and the probe compares by the cell's value. A wide
// operand's word is never a table word (see wide), so only that comparison can
// hit. The key of an i64 operand is no String (scalar), so the probe has no
// content comparison of bytes for it.
type key struct {
	word, base, ptr, size asm.VReg
	mixed, scalar         bool
}

// mapLen loads the entry count of a guarded map.
func (m *Machine) mapLen(op ssa.Operation) {
	if _, ok := m.guarded(op); !ok {
		return
	}
	data := m.container(m.Reg(op.Args[0]))
	m.ldr(m.Reg(op.Results[0]), data, jit.OffsetMapCount)
}

// mapGet loads the element of a key, else the map's zero, retained when it is a
// reference. It mirrors interp.mapGet over Map.Load.
func (m *Machine) mapGet(op ssa.Operation) {
	e, ok := m.find(op)
	if !ok {
		return
	}
	done, dst := m.Label(), m.Reg(op.Results[0])
	m.hit(e, dst)
	m.b(done)
	m.miss(e, dst)
	m.Bind(done)
	m.keep(e, dst)
}

// mapLookup is mapGet that also yields whether the map holds the key.
func (m *Machine) mapLookup(op ssa.Operation) {
	e, ok := m.find(op)
	if !ok {
		return
	}
	done, dst, held := m.Label(), m.Reg(op.Results[0]), m.Reg(op.Results[1])
	m.hit(e, dst)
	m.Const(held, 1)
	m.b(done)
	m.miss(e, dst)
	m.Const(held, 0)
	m.Bind(done)
	m.keep(e, dst)
}

// hit loads into dst the value of the slot where e's probe found the key.
func (m *Machine) hit(e entry, dst asm.VReg) {
	m.Bind(e.hit)
	m.ldr(dst, e.slot, 8)
}

// miss loads into dst the zero of e's map, where its probe found no key.
func (m *Machine) miss(e entry, dst asm.VReg) {
	m.Bind(e.miss)
	m.ldr(dst, e.data, jit.OffsetMapZero)
}

// keep retains the element dst that native code loaded from e's map.
func (m *Machine) keep(e entry, dst asm.VReg) {
	if e.shape.Elem == types.KindRef {
		m.retain(dst)
	}
	if e.bridges {
		m.Bind(e.resume)
	}
}

// mapSet stores a value under a key of a guarded map, as Map.Swap does: it
// replaces the value of a full slot holding the key, else fills the first
// tombstone on the probe, or the empty slot that ended it, and appends that
// slot to the insertion order. An insert that would rehash changes nothing and
// bridges, so the Go set owns growth, and so does an insert of a wide i64 key,
// which needs a cell; a hit of one replaces the value natively. A map of
// references (or wide i64s) adopts the value and releases the one it replaced.
// A reference key borrowed from the caller (a String in a string map, any
// reference in an any map; retain skips a scalar word at run time) is retained
// when it is stored, and only then: a hit leaves the stored key and the caller
// releases the incoming one, as Store does.
func (m *Machine) mapSet(op ssa.Operation) {
	shape, ok := m.guarded(op)
	if !ok {
		return
	}
	exit, resume := m.Bridge()
	hit, empty := m.Label(), m.Label()
	word := m.hold(m.box(op.Args[2]))
	data := m.container(m.Reg(op.Args[0]))
	k := m.key(shape, op.Args[1], exit, exit)
	t := m.table(data)
	index, tag := m.home(t, k)
	free := m.minusOne()
	slot := m.probe(t, k, index, tag, free, hit, empty)

	m.Bind(empty)
	m.bridgeWide(k, exit)
	m.insert(t, k, index, tag, free, slot, word, exit)
	if m.Type(op.Args[1]).Kind() == types.KindRef {
		m.retain(k.word)
	}
	m.b(resume)
	m.Bind(hit)
	m.overwrite(shape.Elem, slot, word)
	m.Bind(resume)
}

// minusOne is a register holding -1, no slot.
func (m *Machine) minusOne() asm.VReg {
	v := m.vreg()
	m.Emit(target.MOVN(v, 0, 0))
	return v
}

// bridgeWide leaves an insert of a wide i64 key to the interpreter: it needs a
// cell.
func (m *Machine) bridgeWide(k key, exit asm.Label) {
	if k.mixed {
		m.Emit(target.CMNI(k.size, 2), target.BCondLabel(target.OpBEQ, exit))
	}
}

// insert fills the slot of t at free, else at index, with k and word, and
// appends it to the order. A full order leaves at exit, for the rehash.
func (m *Machine) insert(t table, k key, index, tag, free, slot, word asm.VReg, exit asm.Label) {
	used, want, limit, order, pos, count := m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg()
	data := t.data
	m.Emit(
		// (used+1)*4 > (mask+1)*3 is the order's capacity, at which Map.insert rehashes.
		target.LDR(used, data, int16(jit.OffsetMapUsed)), target.ADDI(want, used, 1), target.LSLI(want, want, 2),
		target.ADDI(limit, t.mask, 1), target.LSLI(target.X16, limit, 1), target.ADD(limit, limit, target.X16),
		target.CMP(want, limit), target.BCondLabel(target.OpBGT, exit),
		target.CMPI(free, 0), target.CSEL(index, free, index, target.CondGE),
		target.STRBR(tag, t.ctrl, index),
		target.LSLI(slot, index, 4), target.ADD(slot, t.slots, slot),
		target.STR(k.word, slot, 0), target.STR(word, slot, 8),
		target.LDR(order, data, int16(jit.OffsetMapOrder)), target.STRWR(index, order, used),
		target.LDR(pos, data, int16(jit.OffsetMapPos)), target.STRWR(used, pos, index),
		target.ADDI(used, used, 1), target.STR(used, data, int16(jit.OffsetMapUsed)),
		target.LDR(count, data, int16(jit.OffsetMapCount)), target.ADDI(count, count, 1), target.STR(count, data, int16(jit.OffsetMapCount)),
	)
}

// overwrite stores word as the value of the full slot at slot, releasing the
// one a map of references replaced.
func (m *Machine) overwrite(elem types.Kind, slot, word asm.VReg) {
	if owns(elem) {
		m.replace(address{base: slot, offset: 8}, word)
		return
	}
	m.str(word, slot, 8)
}

// mapDelete removes a key from a guarded map, as Map.Delete does: the slot
// becomes a tombstone the order passes over and the count drops, leaving the key
// and value words in place. A map of references releases the removed value, and
// a map of string, i64, or any keys the stored key before it, which release
// skips when it is no reference. The operation adopts a reference operand, so a
// hit or a miss ends releasing the incoming one.
func (m *Machine) mapDelete(op ssa.Operation) {
	e, ok := m.find(op)
	if !ok {
		return
	}
	kind := m.Type(op.Args[1]).Kind()
	m.Bind(e.hit)
	m.bury(e)
	if owns(e.shape.Key) || e.shape.Key == types.KindAny && owns(kind) {
		m.releaseAt(e.slot, 0)
	}
	if owns(e.shape.Elem) {
		m.releaseAt(e.slot, 8)
	}
	m.Bind(e.miss)
	if kind == types.KindRef {
		m.release(m.Reg(op.Args[1]))
	}
	if e.bridges {
		m.Bind(e.resume)
	}
}

// bury makes the slot e's probe found a tombstone and drops the count.
func (m *Machine) bury(e entry) {
	state, count := m.vreg(), m.vreg()
	m.ldi(state, jit.SlotDead)
	m.Emit(target.STRBR(state, e.table.ctrl, e.index))
	m.ldr(count, e.data, jit.OffsetMapCount)
	m.add(count, count, -1)
	m.str(count, e.data, jit.OffsetMapCount)
}

// find looks the key of op up in its guarded map, as Map.find does, and ends at
// one of the entry's labels.
func (m *Machine) find(op ssa.Operation) (entry, bool) {
	shape, ok := m.guarded(op)
	if !ok {
		return entry{}, false
	}
	if len(op.Results) > 0 && m.Type(op.Results[0]).Kind() != shape.Elem {
		m.Serve()
		return entry{}, false
	}
	e := entry{shape: shape, bridges: m.keyExits(shape, op.Args[1])}
	var exit asm.Label
	if e.bridges {
		exit, e.resume = m.Bridge()
	}
	e.hit, e.miss = m.Label(), m.Label()
	e.data = m.container(m.Reg(op.Args[0]))
	k := m.key(shape, op.Args[1], exit, e.miss)
	e.table = m.table(e.data)
	index, tag := m.home(e.table, k)
	e.index, e.slot = index, m.probe(e.table, k, index, tag, asm.VReg{}, e.hit, e.miss)
	return e, true
}

// guarded is the shape of the map op names, which a guard admitted. It has the
// interpreter perform an operation native code does not serve for its kinds.
func (m *Machine) guarded(op ssa.Operation) (ssa.Shape, bool) {
	shape, ok := m.guards[op.Args[0]]
	var kinds [2]types.Kind
	for i, v := range op.Args[1:] {
		kinds[i] = m.Type(v).Kind()
	}
	if !ok || shape.Form != ssa.FormMap || !shape.Serves(op.Op, kinds[0], kinds[1]) {
		m.Serve()
		return shape, false
	}
	return shape, true
}

// table loads the words of the map table whose data word is data.
func (m *Machine) table(data asm.VReg) table {
	t := table{data: data, ctrl: m.vreg(), slots: m.vreg(), mask: m.vreg()}
	m.Emit(
		target.LDR(t.ctrl, data, int16(jit.OffsetMapCtrl)),
		target.LDR(t.slots, data, int16(jit.OffsetMapSlots)),
		target.LDR(t.mask, data, int16(jit.OffsetMapMask)),
	)
	return t
}

// home is the home slot and control byte of k, as Map.find computes them
// from the hash (base ^ seed) * MapHash: the slot is hash >> shift & mask, and
// the control byte SlotFull with the seven hash bits below the slot's.
func (m *Machine) home(t table, k key) (index, tag asm.VReg) {
	index, tag = m.vreg(), m.vreg()
	m.Emit(target.LDR(target.X16, t.data, int16(jit.OffsetMapSeed)), target.EOR(tag, k.base, target.X16))
	m.ldi(target.X17, jit.MapHash)
	m.Emit(
		target.MUL(tag, tag, target.X17),
		target.LDR(target.X16, t.data, int16(jit.OffsetMapShift)),
		target.LSR(index, tag, target.X16),
		target.AND(index, index, t.mask),
		target.SUBI(target.X16, target.X16, 7),
		target.LSR(tag, tag, target.X16),
		target.ANDI(tag, tag, 0x7F),
		target.ORRI(tag, tag, jit.SlotFull),
	)
	return index, tag
}

// probe walks the table linearly from index, as Map.find does. It branches
// to miss at an empty slot and to hit at a full slot holding k's word, or, for a
// String key, a String of equal content, or, for a wide i64 key, an I64 cell of
// equal value: that check runs only on a tag hit of another word. It leaves the
// slot's index in index and its address in the returned register. A slot whose
// control byte is not tag, a dead one included, is passed over. A set passes
// free, holding -1, and probe leaves in it the first dead slot it passed.
func (m *Machine) probe(t table, k key, index, tag, free asm.VReg, hit, miss asm.Label) asm.VReg {
	loop, next := m.Label(), m.Label()
	state, slot, word := m.vreg(), m.vreg(), m.vreg()
	m.Bind(loop)
	m.Emit(
		target.LDRBR(state, t.ctrl, index), target.CBZLabel(state, miss),
		target.CMP(state, tag), target.BCondLabel(target.OpBNE, next),
		target.LSLI(slot, index, 4), target.ADD(slot, t.slots, slot),
		target.LDR(word, slot, 0), target.CMP(word, k.word), target.BCondLabel(target.OpBEQ, hit),
	)
	if k.size != (asm.VReg{}) {
		m.content(word, k, hit, next)
	}
	m.Bind(next)
	if free != (asm.VReg{}) {
		step := m.Label()
		m.Emit(
			target.CMPI(state, jit.SlotDead), target.BCondLabel(target.OpBNE, step),
			target.CMPI(free, 0), target.BCondLabel(target.OpBGE, step),
			target.MOV(free, index),
		)
		m.Bind(step)
	}
	m.Emit(target.ADDI(index, index, 1), target.AND(index, index, t.mask), target.BLabel(loop))
	return slot
}

// content branches to hit when the table word word refers to a String of the
// key's bytes, or, for a wide key (size -2), to an I64 cell of its value, and to
// next when it refers to anything else or to other bytes. A map of another
// reference type may hold any reference, so the word is checked, and a key that
// is neither (a mixed key of size -1) matches by word alone; the key's pointer
// is copied since strcmp advances what it is given.
func (m *Machine) content(word asm.VReg, k key, hit, next asm.Label) {
	if k.mixed {
		var text asm.Label
		if !k.scalar {
			text = m.Label()
			m.Emit(target.CMPI(k.size, 0), target.BCondLabel(target.OpBGE, text))
		}
		m.Emit(target.CMNI(k.size, 2), target.BCondLabel(target.OpBNE, next))
		m.bnref(word, next)
		cell := m.heap(word)
		m.ldr(target.X16, cell, 0)
		m.bnei(uint64(jit.Itab(types.I64(0))), next)
		m.Emit(target.LDR(cell, cell, int16(jit.OffsetData)), target.LDR(cell, cell, 0), target.CMP(cell, k.ptr), target.BCondLabel(target.OpBEQ, hit), target.BLabel(next))
		if k.scalar {
			return
		}
		m.Bind(text)
	}
	m.bnref(word, next)
	ptr, size := m.text(word, next)
	own := m.vreg()
	m.mov(own, k.ptr)
	m.strcmp([2]asm.VReg{size, k.size}, [2]asm.VReg{ptr, own}, target.CondEQ)
	m.Emit(target.BCondLabel(target.OpBEQ, hit))
}

// keyExits reports whether deriving the key of operand v can branch to the
// bridge: a string map's non-constant reference and an any map's reference key.
// Every other key path, a wide i64 included, only branches to nan.
func (m *Machine) keyExits(shape ssa.Shape, v ssa.Value) bool {
	kind := m.Type(v).Kind()
	if kind == types.KindRef {
		if o, ok := m.Object(v); ok && o.String != nil {
			return false
		}
	}
	switch shape.Key {
	case types.KindRef:
		return true
	case types.KindAny:
		return kind == types.KindRef
	}
	return false
}

// key derives the table word of operand v, as Map.resolve makes it. A scalar
// is its word in the typed map of its kind (see scalar), and in an any map it
// is the retagged word boxed derives. A constant String operand takes its hash
// from the module (see literal). A NaN never hits, so it branches to nan,
// which a lookup or delete ends and a set bridges through before the table is
// touched. An i64 beyond the inline range is matched by value (see wide). In a
// string map, a reference key is a String's own word hashed by its bytes, and
// anything else, a scalar word, null, or another reference, bridges through
// exit, so the interpreter raises the type mismatch Map.Accepts does before the
// table is touched; an any map takes other references by identity (see boxed
// and dispatch).
func (m *Machine) key(shape ssa.Shape, v ssa.Value, exit, nan asm.Label) key {
	word := m.Reg(v)
	switch shape.Key {
	case types.KindAny:
		if m.Type(v).Kind() == types.KindRef {
			if k, ok := m.literal(v); ok {
				return k
			}
		}
		return m.boxed(word, m.Type(v).Kind(), exit, nan)
	case types.KindRef:
		if k, ok := m.literal(v); ok {
			return k
		}
		m.bnref(word, exit)
		ptr, size := m.text(word, exit)
		return key{word: word, base: m.hash(ptr, size), ptr: ptr, size: size}
	}
	if shape.Key == types.KindI64 {
		return m.wide(word, false)
	}
	k := m.scalar(word, shape.Key, nan)
	return key{word: k, base: k}
}

// literal derives the key of operand v when it is a constant String, in a map
// of String or any keys: the word and bytes are the dynamic path's, and the hash
// is an immediate, since the operand is known to be that String and no table
// seed is part of the base.
func (m *Machine) literal(v ssa.Value) (key, bool) {
	o, ok := m.Object(v)
	if !ok || o.String == nil {
		return key{}, false
	}
	word := m.Reg(v)
	ptr, size := m.view(m.heap(word))
	base := m.vreg()
	m.ldi(base, o.String.Hash())
	return key{word: word, base: base, ptr: ptr, size: size}, true
}

// boxed derives the table word of operand word of kind in an any map, as
// Map.resolve does for the boxed value: an i1, i8, or i32 retags to an i32
// carrying its payload, so equal integers of any width are one key; a float is
// its boxed bits, an f32 with its tag and -0 folded into +0; an inline i64 is
// its boxed word, and a wide one is matched by value (see wide), since the table
// holds such a key as a heap cell. A reference operand is a boxed value of unknown
// kind, which dispatches on its tag at run time: an integer retags, an inline
// i64 is itself, an f64 folds -0 and branches to nan on a NaN, a String is its
// word hashed by its bytes, any other reference is its word by identity, and a
// null reference, an I64 cell of an inline value, or an f32 bridges through
// exit; an I64 cell of a wide value is its word by identity or by value.
func (m *Machine) boxed(word asm.VReg, kind types.Kind, exit, nan asm.Label) key {
	if kind == types.KindRef {
		return m.dispatch(word, exit, nan)
	}
	tag := func(k asm.VReg, kind types.Kind) key {
		m.orTag(k, kind)
		return key{word: k, base: k}
	}
	switch kind {
	case types.KindI1, types.KindI32:
		return tag(m.scalar(word, kind, nan), types.KindI32)
	case types.KindI8:
		k, low := m.vreg(), m.ivreg(asm.Width32)
		m.Emit(target.SXTB(low, word), target.UXTW(k, low))
		return tag(k, types.KindI32)
	case types.KindI64:
		return m.wide(word, true)
	case types.KindF32:
		return tag(m.scalar(word, kind, nan), types.KindF32)
	}
	k := m.scalar(word, kind, nan)
	return key{word: k, base: k}
}

// scalar derives the table word of scalar operand word of kind, as the typed map
// of that kind stores it: an i32 zero-extends, an i8 keeps its low byte, and an
// i1 is 0 or 1 (a Boxed.Bool is any nonzero payload). A float is its bits, with
// -0 folded into the word of +0 by zeroing a word whose bits below the sign are
// clear; a NaN never hits, so it branches to nan. An i64 is derived by wide.
func (m *Machine) scalar(word asm.VReg, kind types.Kind, nan asm.Label) asm.VReg {
	k := m.vreg()
	switch kind {
	case types.KindI32:
		m.Emit(target.UXTW(k, word))
	case types.KindI8:
		m.Emit(target.UXTB(k, word))
	case types.KindF32:
		m.Emit(target.FCMP(word, word), target.BCondLabel(target.OpBVS, nan), target.FMOV(target.W16, word))
		m.Emit(target.TSTI(target.X16, 1<<31-1), target.CSEL(k, target.XZR, target.X16, target.CondEQ))
	case types.KindF64:
		m.Emit(target.FCMP(word, word), target.BCondLabel(target.OpBVS, nan), target.FMOV(target.X16, word))
		m.Emit(target.TSTI(target.X16, 1<<63-1), target.CSEL(k, target.XZR, target.X16, target.CondEQ))
	default:
		m.Emit(target.CMPI(word, 0), target.CSET(k, target.CondNE))
	}
	return k
}

// wide derives the key of i64 operand word: inside the inline range it is the
// word a typed i64 map stores, or, tagged, the boxed word an any map does; beyond
// it the table holds the key as an I64 cell, so the key is matched by value: the
// base hash and ptr are the value, the size is -2, and the word is the reserved
// tag 111, which no table holds, so only the probe's content check can hit it.
func (m *Machine) wide(word asm.VReg, tagged bool) key {
	k := key{word: m.vreg(), base: m.vreg(), ptr: word, size: m.vreg(), mixed: true, scalar: true}
	big, done := m.Label(), m.Label()
	m.Emit(target.SBFX(target.X16, word, 0, types.VBits), target.CMP(target.X16, word), target.BCondLabel(target.OpBNE, big))
	if tagged {
		m.Emit(target.ANDI(k.word, word, types.VMask))
		m.orTag(k.word, types.KindI64)
	} else {
		m.mov(k.word, word)
	}
	m.Emit(target.MOV(k.base, k.word), target.MOVN(k.size, 0, 0), target.BLabel(done))
	m.Bind(big)
	m.ldi(k.word, types.Mark(types.TMask))
	m.Emit(target.MOV(k.base, word), target.MOVN(k.size, 1, 0))
	m.Bind(done)
	return k
}

// dispatch derives the key of a boxed word of unknown kind (see boxed). Its
// tag, less that of an i32, is 0 or 1 for an i32 or i8, which zero-extend, 2 for
// an i1, whose nonzero payload folds into 1, -1 for a reference, -2 for an inline
// i64, and -3 for an f32; every other word is an f64, which includes +Inf,
// BoxedNaN at -4, and the reserved tag 111, which is never produced. An f64 is
// tested for a NaN and for -0 on the word shifted left once, without the sign.
// The size starts at -1; a String gives it a length and a wide I64 cell -2.
func (m *Machine) dispatch(word asm.Reg, exit, nan asm.Label) key {
	small, ref, same, other, ident, done, flag := m.Label(), m.Label(), m.Label(), m.Label(), m.Label(), m.Label(), m.Label()
	k := key{word: m.vreg(), base: m.vreg(), ptr: m.vreg(), size: m.vreg(), mixed: true}
	m.Emit(target.MOVN(k.size, 0, 0), target.MOVZ(k.ptr, 0, 0), target.LSRI(target.X16, word, types.VBits))
	m.ldi(target.X17, types.Mark(types.KindI32)>>types.VBits)
	m.Emit(
		target.SUB(target.X16, target.X16, target.X17),
		target.CMPI(target.X16, 1), target.BCondLabel(target.OpBLS, small),
		target.CMNI(target.X16, 1), target.BCondLabel(target.OpBEQ, ref),
		target.CMNI(target.X16, 2), target.BCondLabel(target.OpBEQ, same),
		target.CMNI(target.X16, 3), target.BCondLabel(target.OpBEQ, exit),
		target.CMPI(target.X16, 2), target.BCondLabel(target.OpBEQ, flag),
		target.LSLI(target.X16, word, 1),
	)
	m.ldi(target.X17, 0xFFE0<<48)
	m.Emit(
		target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBHI, nan),
		target.CMPI(target.X16, 0), target.CSEL(k.word, target.XZR, word, target.CondEQ),
		target.MOV(k.base, k.word), target.BLabel(done),
	)
	m.Bind(small)
	m.Emit(target.UXTW(k.word, word))
	m.orTag(k.word, types.KindI32)
	m.Emit(target.MOV(k.base, k.word), target.BLabel(done))
	m.Bind(flag)
	m.Emit(target.TSTI(word, types.VMask), target.CSET(k.word, target.CondNE))
	m.orTag(k.word, types.KindI32)
	m.Emit(target.MOV(k.base, k.word), target.BLabel(done))
	m.Bind(same)
	m.Emit(target.MOV(k.word, word), target.MOV(k.base, word), target.BLabel(done))
	m.Bind(ref)
	m.Emit(target.SBFX(target.X16, word, 0, 32), target.CBZLabel(target.X16, exit))
	ptr, size := m.text(word, other)
	m.Emit(target.MOV(k.ptr, ptr), target.MOV(k.size, size), target.MOV(k.word, word))
	m.Emit(target.MOV(k.base, m.hash(ptr, size)), target.BLabel(done))
	m.Bind(other)
	m.ldi(target.X17, uint64(jit.Itab(types.I64(0))))
	m.Emit(target.CMP(target.X16, target.X17), target.BCondLabel(target.OpBNE, ident))
	cell := m.heap(word)
	m.Emit(target.LDR(cell, cell, int16(jit.OffsetData)), target.LDR(cell, cell, 0))
	m.Emit(target.SBFX(target.X16, cell, 0, types.VBits), target.CMP(target.X16, cell), target.BCondLabel(target.OpBEQ, exit))
	m.Emit(target.MOV(k.word, word), target.MOV(k.base, cell), target.MOV(k.ptr, cell), target.MOVN(k.size, 1, 0), target.BLabel(done))
	m.Bind(ident)
	m.Emit(target.MOV(k.word, word), target.MOV(k.base, word))
	m.Bind(done)
	return k
}

// hash is String.Hash of the size bytes at ptr, emitted bit for bit: a string of
// 8 or more bytes folds all but its last 8 in 8-byte mixes of the running hash
// and takes its last 8 as a; one of 4 to 7 takes its first and last 4 as a and
// b; one of 1 to 3 packs its first, middle, and last byte into a; and a final
// mix of a and b with the hash yields the result. Every load stays inside the
// string, the tails by backing up from its end.
func (m *Machine) hash(ptr, size asm.VReg) asm.VReg {
	loop, last, short, tiny, fold := m.Label(), m.Label(), m.Label(), m.Label(), m.Label()
	k0, k1, h, lo, hi, end, at, t, u, v, base := m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg(), m.vreg()
	m.ldi(k0, types.HashMix0)
	m.ldi(k1, types.HashMix1)
	m.ldi(target.X17, types.Hashkey())
	m.Emit(
		target.EOR(h, target.X17, size), target.MOVZ(lo, 0, 0), target.MOVZ(hi, 0, 0),
		target.CMPI(size, 8), target.BCondLabel(target.OpBCC, short),
		// at < end is i+8 < size.
		target.ADD(end, ptr, size), target.SUBI(end, end, 8), target.MOV(at, ptr),
	)
	m.Bind(loop)
	m.Emit(
		target.CMP(at, end), target.BCondLabel(target.OpBCS, last),
		target.LDR(t, at, 0), target.EOR(t, t, k1), target.EOR(u, h, k0),
		target.MUL(v, t, u), target.UMULH(h, t, u), target.EOR(h, h, v),
		target.ADDI(at, at, 8), target.BLabel(loop),
	)
	m.Bind(last)
	m.Emit(target.LDR(lo, end, 0), target.BLabel(fold))
	m.Bind(short)
	m.Emit(
		target.CMPI(size, 4), target.BCondLabel(target.OpBCC, tiny),
		target.LDR(target.W16, ptr, 0), target.MOV(lo, target.X16),
		target.ADD(t, ptr, size), target.SUBI(t, t, 4), target.LDR(target.W16, t, 0), target.MOV(hi, target.X16),
		target.BLabel(fold),
	)
	m.Bind(tiny)
	m.Emit(
		target.CBZLabel(size, fold),
		target.LDRB(lo, ptr, 0), target.LSLI(lo, lo, 16),
		target.LSRI(t, size, 1), target.LDRBR(t, ptr, t), target.LSLI(t, t, 8), target.ORR(lo, lo, t),
		target.SUBI(t, size, 1), target.LDRBR(t, ptr, t), target.ORR(lo, lo, t),
	)
	m.Bind(fold)
	m.Emit(
		target.EOR(lo, lo, k1), target.EOR(hi, hi, h), target.EOR(hi, hi, k0),
		target.MUL(v, lo, hi), target.UMULH(t, lo, hi), target.EOR(base, v, t),
	)
	return base
}

// owns reports whether a map of elements of kind owns references through them:
// a ref, or an i64 that is a reference to a heap-promoted value when it is wide.
func owns(kind types.Kind) bool {
	return kind == types.KindRef || kind == types.KindI64
}
