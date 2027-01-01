package object

import (
	"github.com/siyul-park/minivm/internal/asm"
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
// content comparison of bytes for it. A key of a struct type, record, compares
// its fields at ptr when it is a value reference; exit then takes a stored
// struct of another type, which may be equal to it.
type key struct {
	word, base, ptr, size asm.VReg
	mixed, scalar         bool
	record                *types.StructType
	exit                  asm.Label
}

// GuardMap deopts unless the map at heap slot addr has shape's key and element
// kinds and, when shape names the struct type of a reference key, is keyed by a
// struct type: a string map has the same kinds.
func (l *Lowering) GuardMap(addr asm.VReg, shape ssa.Shape) {
	deopt := l.Deopt(jit.ClassDeopt)
	typ := l.load(l.Data(addr), jit.OffsetMapTyp)
	l.expectKinds(typ, shape, deopt)
	if shape.Key != types.KindRef || shape.Type == 0 {
		return
	}
	l.expect(l.load(typ, jit.OffsetMapTypeKey), uint64(jit.TypeItab((*types.StructType)(nil))), deopt)
}

func (l *Lowering) mapLen(op ssa.Operation) {
	if _, ok := l.guarded(op); !ok {
		return
	}
	l.Load(l.Reg(op.Results[0]), At(l.Container(l.Reg(op.Args[0])), jit.OffsetMapCount))
}

// mapGet loads the element of a key, else the map's zero, retained when it is a
// reference. It mirrors interp.mapGet over Map.Load.
func (l *Lowering) mapGet(op ssa.Operation) {
	e, ok := l.find(op)
	if !ok {
		return
	}
	done, dst := l.Label(), l.Reg(op.Results[0])
	l.hit(e, dst)
	l.Jump(done)
	l.miss(e, dst)
	l.Bind(done)
	l.keep(e, dst)
}

// mapLookup is mapGet that also yields whether the map holds the key.
func (l *Lowering) mapLookup(op ssa.Operation) {
	e, ok := l.find(op)
	if !ok {
		return
	}
	done, dst, held := l.Label(), l.Reg(op.Results[0]), l.Reg(op.Results[1])
	l.hit(e, dst)
	l.Const(held, 1)
	l.Jump(done)
	l.miss(e, dst)
	l.Const(held, 0)
	l.Bind(done)
	l.keep(e, dst)
}

// mapSet stores a value under a key of a guarded map, as Map.Swap does: it
// replaces the value of a full slot holding the key, else fills the first
// tombstone on the probe, or the empty slot that ended it, and appends that
// slot to the insertion order. An insert that would rehash changes nothing and
// bridges, so the Go set owns growth, and so does an insert of a wide i64 key,
// which needs a cell; a hit of one replaces the value natively. A map of
// references (or wide i64s) adopts the value and releases the one it replaced.
// A reference key borrowed from the caller (a String in a string map, any
// reference in an any map; Retain skips a scalar word at run time) is retained
// when it is stored, and only then: a hit leaves the stored key and the caller
// releases the incoming one, as Store does.
func (l *Lowering) mapSet(op ssa.Operation) {
	shape, ok := l.guarded(op)
	if !ok {
		return
	}
	exit, resume := l.Bridge()
	hit, empty := l.Label(), l.Label()
	word := l.Boxed(op.Args[2])
	data := l.Container(l.Reg(op.Args[0]))
	k := l.key(shape, op.Args[1], exit, exit)
	t := l.table(data)
	index, tag := l.home(t, k)
	// free is -1, no slot.
	free := l.literal(1<<64 - 1)
	slot := l.probe(t, k, index, tag, free, hit, empty)

	l.Bind(empty)
	// An insert of a wide i64 key needs a cell.
	if k.mixed {
		l.JumpIf(ssa.CondEQ, k.size, asm.Imm(-2), exit)
	}
	l.insert(t, k, index, tag, free, slot, word, exit)
	if l.Type(op.Args[1]).Kind() == types.KindRef {
		l.Retain(k.word)
	}
	l.Jump(resume)
	l.Bind(hit)
	l.overwrite(shape.Elem, slot, word)
	l.Bind(resume)
}

// mapDelete removes a key from a guarded map, as Map.Delete does: the slot
// becomes a tombstone the order passes over and the count drops, leaving the key
// and value words in place. A map of references releases the removed value, and
// a map of string, i64, or any keys the stored key before it, which Drop
// skips when it is no reference. The operation adopts a reference operand, so a
// hit or a miss ends releasing the incoming one.
func (l *Lowering) mapDelete(op ssa.Operation) {
	e, ok := l.find(op)
	if !ok {
		return
	}
	kind := l.Type(op.Args[1]).Kind()
	l.Bind(e.hit)
	l.bury(e)
	if jit.Owns(e.shape.Key) || e.shape.Key == types.KindAny && jit.Owns(kind) {
		l.DropAt(At(e.slot, 0))
	}
	if jit.Owns(e.shape.Elem) {
		l.DropAt(At(e.slot, 8))
	}
	l.Bind(e.miss)
	if kind == types.KindRef {
		l.Drop(l.Reg(op.Args[1]))
	}
	if e.bridges {
		l.Bind(e.resume)
	}
}

// find looks the key of op up in its guarded map, as Map.find does, and ends at
// one of the entry's labels.
func (l *Lowering) find(op ssa.Operation) (entry, bool) {
	shape, ok := l.guarded(op)
	if !ok {
		return entry{}, false
	}
	if len(op.Results) > 0 && l.Type(op.Results[0]).Kind() != shape.Elem {
		l.Serve()
		return entry{}, false
	}
	e := entry{shape: shape, bridges: l.keyExits(shape, op.Args[1])}
	var exit asm.Label
	if e.bridges {
		exit, e.resume = l.Bridge()
	}
	e.hit, e.miss = l.Label(), l.Label()
	e.data = l.Container(l.Reg(op.Args[0]))
	k := l.key(shape, op.Args[1], exit, e.miss)
	e.table = l.table(e.data)
	index, tag := l.home(e.table, k)
	e.index, e.slot = index, l.probe(e.table, k, index, tag, asm.VReg{}, e.hit, e.miss)
	return e, true
}

// expectKinds branches to miss unless the map type typ has the key and element
// kinds of shape.
func (l *Lowering) expectKinds(typ asm.VReg, shape ssa.Shape, miss asm.Label) {
	l.expect(l.loadN(At(typ, jit.OffsetMapTypeKinds), 2), uint64(shape.Key)|uint64(shape.Elem)<<8, miss)
}

// guarded is the shape of the map op names, which a guard admitted. It has the
// interpreter perform an operation native code does not serve for its kinds.
func (l *Lowering) guarded(op ssa.Operation) (ssa.Shape, bool) {
	shape, ok := l.guards[op.Args[0]]
	var kinds [2]types.Kind
	for i, v := range op.Args[1:] {
		kinds[i] = l.Type(v).Kind()
	}
	if !ok || shape.Form != ssa.FormMap || !shape.Serves(op.Op, kinds[0], kinds[1]) {
		l.Serve()
		return shape, false
	}
	return shape, true
}

// hit loads into dst the value of the slot where e's probe found the key.
func (l *Lowering) hit(e entry, dst asm.VReg) {
	l.Bind(e.hit)
	l.Load(dst, At(e.slot, 8))
}

// miss loads into dst the zero of e's map, where its probe found no key.
func (l *Lowering) miss(e entry, dst asm.VReg) {
	l.Bind(e.miss)
	l.Load(dst, At(e.data, jit.OffsetMapZero))
}

// keep retains the element dst that native code loaded from e's map.
func (l *Lowering) keep(e entry, dst asm.VReg) {
	if e.shape.Elem == types.KindRef {
		l.Retain(dst)
	}
	if e.bridges {
		l.Bind(e.resume)
	}
}

// insert fills the slot of t at free, else at index, with k and word, and
// appends it to the order. A full order leaves at exit, for the rehash.
func (l *Lowering) insert(t table, k key, index, tag, free, slot, word asm.VReg, exit asm.Label) {
	used, want, limit, thrice := l.load(t.data, jit.OffsetMapUsed), l.word(), l.word(), l.word()
	// (used+1)*4 > (mask+1)*3 is the order's capacity, at which Map.insert rehashes.
	l.Add(want, used, asm.Imm(1))
	l.Shl(want, want, asm.Imm(2))
	l.Add(limit, t.mask, asm.Imm(1))
	l.Shl(thrice, limit, asm.Imm(1))
	l.Add(limit, limit, thrice)
	l.JumpIf(ssa.CondSGT, want, limit, exit)

	fresh := l.Label()
	l.JumpIf(ssa.CondSLT, free, asm.Imm(0), fresh)
	l.Move(index, free)
	l.Bind(fresh)
	l.Store(Address{Base: t.ctrl, Index: index, Size: 1}, tag)
	l.slot(slot, t.slots, index)
	l.Store(At(slot, 0), k.word)
	l.Store(At(slot, 8), word)
	l.Store(Address{Base: l.load(t.data, jit.OffsetMapOrder), Index: used, Size: 4}, index)
	l.Store(Address{Base: l.load(t.data, jit.OffsetMapPos), Index: index, Size: 4}, used)
	l.Add(used, used, asm.Imm(1))
	l.Store(At(t.data, jit.OffsetMapUsed), used)
	l.recount(t.data, 1)
}

// overwrite stores word as the value of the full slot at slot, releasing the
// one a map of references replaced.
func (l *Lowering) overwrite(elem types.Kind, slot, word asm.VReg) {
	if jit.Owns(elem) {
		l.Replace(At(slot, 8), word)
		return
	}
	l.Store(At(slot, 8), word)
}

// bury makes the slot e's probe found a tombstone and drops the count.
func (l *Lowering) bury(e entry) {
	l.Store(Address{Base: e.table.ctrl, Index: e.index, Size: 1}, asm.Imm(jit.SlotDead))
	l.recount(e.data, -1)
}

// recount adds n to the live entry count of the map data.
func (l *Lowering) recount(data asm.VReg, n int) {
	count := l.load(data, jit.OffsetMapCount)
	l.Add(count, count, asm.Imm(n))
	l.Store(At(data, jit.OffsetMapCount), count)
}

// table loads the words of the map table whose data word is data.
func (l *Lowering) table(data asm.VReg) table {
	return table{
		data: data, ctrl: l.load(data, jit.OffsetMapCtrl), slots: l.load(data, jit.OffsetMapSlots), mask: l.load(data, jit.OffsetMapMask),
	}
}

// home is the home slot and control byte of k, as Map.find computes them
// from the hash (base ^ seed) * MapHash: the slot is hash >> shift & mask, and
// the control byte SlotFull with the seven hash bits below the slot's.
func (l *Lowering) home(t table, k key) (index, tag asm.VReg) {
	index, tag = l.word(), l.word()
	l.Xor(tag, k.base, l.load(t.data, jit.OffsetMapSeed))
	l.Mul(tag, tag, l.literal(jit.MapHash))
	shift := l.load(t.data, jit.OffsetMapShift)
	l.Shr(index, tag, shift)
	l.And(index, index, t.mask)
	l.Sub(shift, shift, asm.Imm(7))
	l.Shr(tag, tag, shift)
	l.And(tag, tag, asm.Imm(0x7F))
	l.Or(tag, tag, asm.Imm(jit.SlotFull))
	return index, tag
}

// probe walks the table linearly from index, as Map.find does. It branches
// to miss at an empty slot and to hit at a full slot holding k's word, or, for a
// String key, a String of equal content, for a wide i64 key, an I64 cell of
// equal value, or, for a value reference to a struct, one to a struct of equal
// fields: that check runs only on a tag hit of another word. It leaves the
// slot's index in index and its address in the returned register. A slot whose
// control byte is not tag, a dead one included, is passed over. A set passes
// free, holding -1, and probe leaves in it the first dead slot it passed.
func (l *Lowering) probe(t table, k key, index, tag, free asm.VReg, hit, miss asm.Label) asm.VReg {
	loop, next := l.Label(), l.Label()
	l.Bind(loop)
	state := l.loadN(Address{Base: t.ctrl, Index: index}, 1)
	l.JumpIf(ssa.CondEQ, state, asm.Imm(0), miss)
	l.JumpIf(ssa.CondNE, state, tag, next)
	slot := l.word()
	l.slot(slot, t.slots, index)
	word := l.load(slot, 0)
	l.JumpIf(ssa.CondEQ, word, k.word, hit)
	switch {
	case k.record != nil:
		l.JumpBits(ssa.CondEQ, k.word, types.ValueBit, next)
		l.ExpectRef(word, next)
		l.JumpBits(ssa.CondEQ, word, types.ValueBit, next)
		l.equalFields(k.record, k.ptr, l.instance(word, k.record, next, k.exit), next)
		l.Jump(hit)
	case k.size != (asm.VReg{}):
		l.content(word, k, hit, next)
	}
	l.Bind(next)
	if free != (asm.VReg{}) {
		step := l.Label()
		l.JumpIf(ssa.CondNE, state, asm.Imm(jit.SlotDead), step)
		l.JumpIf(ssa.CondSGE, free, asm.Imm(0), step)
		l.Move(free, index)
		l.Bind(step)
	}
	l.Add(index, index, asm.Imm(1))
	l.And(index, index, t.mask)
	l.Jump(loop)
	return slot
}

// slot sets dst to the address of slot index of slots.
func (l *Lowering) slot(dst, slots, index asm.VReg) {
	l.Shl(dst, index, asm.Imm(4))
	l.Add(dst, dst, slots)
}

// content branches to hit when the table word word refers to a String of the
// key's bytes, or, for a wide key (size -2), to an I64 cell of its value, and to
// next when it refers to anything else or to other bytes. A map of another
// reference type may hold any reference, so the word is checked, and a key that
// is neither (a mixed key of size -1) matches by word alone; the key's pointer
// is copied since ExpectBytes advances what it is given.
func (l *Lowering) content(word asm.VReg, k key, hit, next asm.Label) {
	if k.mixed {
		text := next
		if !k.scalar {
			text = l.Label()
			l.JumpIf(ssa.CondSGE, k.size, asm.Imm(0), text)
		}
		l.JumpIf(ssa.CondNE, k.size, asm.Imm(-2), next)
		l.ExpectRef(word, next)
		got := l.word()
		l.LoadI64(word, got, next)
		l.either(got, k.ptr, hit, next)
		if k.scalar {
			return
		}
		l.Bind(text)
	}
	l.ExpectRef(word, next)
	ptr, size := l.Text(word, next)
	own := l.word()
	l.Move(own, k.ptr)
	l.ExpectBytes([2]asm.VReg{size, k.size}, [2]asm.VReg{ptr, own}, next)
	l.Jump(hit)
}

// keyExits reports whether deriving the key of operand v can branch to the
// bridge: a string map's non-constant reference and an any map's reference key.
// Every other key path, a wide i64 included, only branches to nan.
func (l *Lowering) keyExits(shape ssa.Shape, v ssa.Value) bool {
	kind := l.Type(v).Kind()
	if kind == types.KindRef {
		if o, ok := l.Object(v); ok && o.String != nil {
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
// from the module (see constant). A NaN never hits, so it branches to nan,
// which a lookup or delete ends and a set bridges through before the table is
// touched. An i64 beyond the inline range is matched by value (see wide). In a
// string map, a reference key is a String's own word hashed by its bytes, and
// anything else, a scalar word, null, or another reference, bridges through
// exit, so the interpreter raises the type mismatch Map.Accepts does before the
// table is touched; an any map takes other references as dispatch does (see
// boxed).
func (l *Lowering) key(shape ssa.Shape, v ssa.Value, exit, nan asm.Label) key {
	word := l.Reg(v)
	if record, ok := l.Declared(shape.Index).(*types.StructType); ok && shape.Type != 0 {
		return l.composite(word, record, exit, nan)
	}
	switch shape.Key {
	case types.KindAny:
		if l.Type(v).Kind() == types.KindRef {
			if k, ok := l.constant(v); ok {
				return k
			}
		}
		return l.boxed(word, l.Type(v).Kind(), exit, nan)
	case types.KindRef:
		if k, ok := l.constant(v); ok {
			return k
		}
		l.ExpectRef(word, exit)
		ptr, size := l.Text(word, exit)
		return key{word: word, base: l.hash(ptr, size), ptr: ptr, size: size}
	case types.KindI64:
		return l.wide(word, false)
	}
	k := l.scalar(word, shape.Key, nan)
	return key{word: k, base: k}
}

// composite derives the key of reference operand word to a struct of type
// record, as Heap.hash does: a pointer is its word by identity, and a value
// reference its word hashed by its fields, with a NaN field branching to nan. A
// word that refers to anything else bridges through exit.
func (l *Lowering) composite(word asm.VReg, record *types.StructType, exit, nan asm.Label) key {
	l.ExpectRef(word, exit)
	k := key{word: word, base: l.word(), ptr: l.instance(word, record, exit, exit), record: record, exit: exit}
	done := l.Label()
	l.Move(k.base, word)
	l.JumpBits(ssa.CondEQ, word, types.ValueBit, done)
	k0, k1 := l.literal(types.HashMix0), l.literal(types.HashMix1)
	sum := l.literal(types.Hashkey() ^ uint64(len(record.Fields)))
	for i, f := range record.Fields {
		l.mix(sum, l.comparand(k.ptr, i, f.Kind, nan), k0, k1)
	}
	l.Move(k.base, sum)
	l.Bind(done)
	return k
}

// constant derives the key of operand v when it is a constant String, in a map
// of String or any keys: the word and bytes are the dynamic path's, and the hash
// is an immediate, since the operand is known to be that String and no table
// seed is part of the base.
func (l *Lowering) constant(v ssa.Value) (key, bool) {
	o, ok := l.Object(v)
	if !ok || o.String == nil {
		return key{}, false
	}
	word := l.Reg(v)
	ptr, size := l.view(l.Heap(word))
	return key{word: word, base: l.literal(o.String.Hash()), ptr: ptr, size: size}, true
}

// boxed derives the table word of operand word of kind in an any map, as
// Map.resolve does for the boxed value: an i1, i8, or i32 retags to an i32
// carrying its payload, so equal integers of any width are one key; a float is
// its boxed bits, an f32 with its tag and -0 folded into +0; an inline i64 is
// its boxed word, and a wide one is matched by value (see wide), since the table
// holds such a key as a heap cell. A reference operand is a boxed value of unknown
// kind, which dispatch derives at run time.
func (l *Lowering) boxed(word asm.VReg, kind types.Kind, exit, nan asm.Label) key {
	switch kind {
	case types.KindRef:
		return l.dispatch(word, exit, nan)
	case types.KindI64:
		return l.wide(word, true)
	}
	tag := types.KindI32
	if kind == types.KindF32 {
		tag = kind
	}
	if kind == types.KindI8 {
		// The payload of a boxed i8 is its sign-extended 32 bits.
		lane := l.Temp(asm.RegTypeInt, asm.Width32)
		l.SignExtend(lane, word, 8)
		word, kind = lane, types.KindI32
	}
	k := l.scalar(word, kind, nan)
	if kind != types.KindF64 {
		l.Tag(k, tag)
	}
	return key{word: k, base: k}
}

// wide derives the key of i64 operand word: inside the inline range it is the
// word a typed i64 map stores, or, tagged, the boxed word an any map does; beyond
// it the table holds the key as an I64 cell, so the key is matched by value: the
// base hash and ptr are the value, the size is -2, and the word is the reserved
// tag 111, which no table holds, so only the probe's content check can hit it.
func (l *Lowering) wide(word asm.VReg, tagged bool) key {
	k := key{word: l.word(), base: l.word(), ptr: word, size: l.word(), mixed: true, scalar: true}
	big, done := l.Label(), l.Label()
	l.SignExtend(k.word, word, types.VBits)
	l.JumpIf(ssa.CondNE, k.word, word, big)
	if tagged {
		l.And(k.word, word, asm.Imm(types.VMask))
		l.Tag(k.word, types.KindI64)
	}
	l.Move(k.base, k.word)
	l.Const(k.size, 1<<64-1)
	l.Jump(done)
	l.Bind(big)
	l.Const(k.word, types.Mark(types.TMask))
	l.Move(k.base, word)
	l.Const(k.size, 1<<64-2)
	l.Bind(done)
	return k
}

// dispatch derives the key of a boxed word of unknown kind (see boxed): a
// scalar is its folded word, a String its word hashed by its bytes, a wide I64
// cell its word by value, and any other pointer its word by identity. A null
// reference, an I64 cell of an inline value, or another value reference bridges
// through exit; a NaN branches to nan. The size starts at -1; a String gives it
// a length and a wide I64 cell -2.
func (l *Lowering) dispatch(word asm.VReg, exit, nan asm.Label) key {
	ref, other, ident, same, done := l.Label(), l.Label(), l.Label(), l.Label(), l.Label()
	k := key{word: l.word(), base: l.word(), ptr: l.literal(0), size: l.literal(1<<64 - 1), mixed: true}
	l.fold(word, k.word, ref, nan)
	l.Jump(same)

	l.Bind(ref)
	l.JumpIf(ssa.CondEQ, l.address(word), asm.Imm(0), exit)
	l.Move(k.word, word)
	ptr, size := l.Text(word, other)
	l.Move(k.ptr, ptr)
	l.Move(k.size, size)
	l.Move(k.base, l.hash(ptr, size))
	l.Jump(done)

	l.Bind(other)
	l.LoadI64(word, k.ptr, ident)
	l.SignExtend(k.base, k.ptr, types.VBits)
	l.JumpIf(ssa.CondEQ, k.base, k.ptr, exit)
	l.Move(k.base, k.ptr)
	l.Const(k.size, 1<<64-2)
	l.Jump(done)

	l.Bind(ident)
	l.JumpBits(ssa.CondNE, word, types.ValueBit, exit)
	l.Bind(same)
	l.Move(k.base, k.word)
	l.Bind(done)
	return k
}

// hash is String.Hash of the size bytes at ptr, emitted bit for bit: a string of
// 8 or more bytes folds all but its last 8 in 8-byte mixes of the running hash
// and takes its last 8 as a; one of 4 to 7 takes its first and last 4 as a and
// b; one of 1 to 3 packs its first, middle, and last byte into a; and a final
// mix of a and b with the hash yields the result. Every load stays inside the
// string, the tails by backing up from its end.
func (l *Lowering) hash(ptr, size asm.VReg) asm.VReg {
	loop, last, short, tiny, fold := l.Label(), l.Label(), l.Label(), l.Label(), l.Label()
	k0, k1, h, a, b := l.literal(types.HashMix0), l.literal(types.HashMix1), l.literal(types.Hashkey()), l.literal(0), l.literal(0)
	end, at, t := l.word(), l.word(), l.word()
	l.Xor(h, h, size)
	l.Add(end, ptr, size)
	l.JumpIf(ssa.CondULT, size, asm.Imm(8), short)
	// at < end is i+8 < size.
	l.Sub(end, end, asm.Imm(8))
	l.Move(at, ptr)

	l.Bind(loop)
	l.JumpIf(ssa.CondUGE, at, end, last)
	l.mix(h, l.load(at, 0), k0, k1)
	l.Add(at, at, asm.Imm(8))
	l.Jump(loop)

	l.Bind(last)
	l.Load(a, At(end, 0))
	l.Jump(fold)

	l.Bind(short)
	l.JumpIf(ssa.CondULT, size, asm.Imm(4), tiny)
	l.Load(a, Address{Base: ptr, Size: 4})
	l.Sub(end, end, asm.Imm(4))
	l.Load(b, Address{Base: end, Size: 4})
	l.Jump(fold)

	l.Bind(tiny)
	l.JumpIf(ssa.CondEQ, size, asm.Imm(0), fold)
	l.Load(a, Address{Base: ptr, Size: 1})
	l.Shl(a, a, asm.Imm(8))
	l.Shr(at, size, asm.Imm(1))
	l.Load(t, Address{Base: ptr, Index: at, Size: 1})
	l.Or(a, a, t)
	l.Shl(a, a, asm.Imm(8))
	l.Sub(end, end, asm.Imm(1))
	l.Load(t, Address{Base: end, Size: 1})
	l.Or(a, a, t)

	l.Bind(fold)
	l.Xor(h, h, b)
	l.mix(h, a, k0, k1)
	return h
}

// mix folds x into the running hash h, as types.String.Hash mixes: k0 and k1
// hold HashMix0 and HashMix1.
func (l *Lowering) mix(h, x, k0, k1 asm.VReg) {
	left, right := l.word(), l.word()
	l.Xor(left, x, k1)
	l.Xor(right, h, k0)
	l.Mix(h, left, right)
}
