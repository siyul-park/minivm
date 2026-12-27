package asm

import (
	"fmt"
	"iter"
	"math"
	"math/bits"
	"slices"
)

// Loc is where a virtual register lives for its whole life once Build has
// allocated: in Reg or, when Spilled, in spill slot Slot.
type Loc struct {
	Reg     PReg
	Slot    int
	Spilled bool
}

// allocator assigns whole-life locations by linear scan. Spilled values are
// rewritten around each use/definition, then allocation repeats.
type allocator struct {
	arch      Arch
	insts     []Instruction
	labels    map[Label]int
	usable    map[value]bool
	registers [2][]PReg

	locs  map[VReg]Loc
	tiny  map[VReg]bool
	slots int
	next  int32
}

// value is what an interval belongs to: a virtual register, or an
// allocatable physical register a row names, whose interval is fixed.
type value struct {
	virtual bool
	id      int32
	typ     RegType
	width   RegWidth
}

// interval is the disjoint row ranges within which a value is live, whether it
// is live across a call and, once scan has assigned it, its register.
type interval struct {
	value      value
	start, end int
	ranges     [][2]int
	call       bool
	reg        PReg
	held       bool
}

// liveness is the rows seen as the values they read and write, each value
// numbered, and, per block, the numbers live on entry and on exit.
type liveness struct {
	values  []value
	rows    []access
	blocks  [][2]int
	in, out []set
}

// access is what one row reads and, when writes is set, writes, by number.
type access struct {
	reads  [4]int
	n      int
	write  int
	writes bool
}

// set is a set of value numbers.
type set []uint64

// partner is the interval on the other side of a copy at row.
type partner struct {
	*interval
	row int
}

func newAllocator(arch Arch, insts []Instruction, labels map[Label]int, reserved map[PReg]bool, slots int) *allocator {
	a := &allocator{
		arch:   arch,
		insts:  insts,
		labels: labels,
		usable: map[value]bool{},
		locs:   map[VReg]Loc{},
		tiny:   map[VReg]bool{},
		slots:  slots,
	}
	for _, typ := range []RegType{RegTypeInt, RegTypeFloat} {
		registers := slices.Clone(arch.Registers(typ))
		a.registers[typ] = slices.DeleteFunc(registers, func(r PReg) bool { return reserved[r] })
		for _, r := range a.registers[typ] {
			a.usable[physical(r)] = true
		}
	}
	for _, inst := range insts {
		for _, op := range inst.operands() {
			if v, ok := register(*op).(VReg); ok {
				a.next = max(a.next, v.ID()+1)
			}
		}
	}
	return a
}

// allocate runs scans and rewrites until one scan assigns every virtual
// register, then rewrites the rows to physical registers.
func (a *allocator) allocate() ([]Instruction, map[Label]int, error) {
	for {
		by, spilled, err := a.scan(a.intervals())
		if err != nil {
			return nil, nil, err
		}
		if len(spilled) == 0 {
			a.assign(by)
			return a.insts, a.labels, nil
		}
		a.rewrite(spilled)
	}
}

// intervals computes each value's live ranges: a value holds one register for
// its whole life, but another value may share it through the holes.
func (a *allocator) intervals() []*interval {
	lv := a.liveness()
	ivs := make([]*interval, len(lv.values))
	for n, v := range lv.values {
		ivs[n] = &interval{value: v}
	}

	// Blocks are walked last first, each backwards, so ranges arrive in
	// descending order; end is where a live value's open range ends.
	end := make([]int, len(ivs))
	for b := len(lv.blocks) - 1; b >= 0; b-- {
		live, first, last := slices.Clone(lv.out[b]), lv.blocks[b][0], lv.blocks[b][1]-1
		for n := range live.all() {
			end[n] = last
		}
		for row := last; row >= first; row-- {
			r := lv.rows[row]
			if r.writes {
				if !live.has(r.write) {
					end[r.write] = row
				}
				live.drop(r.write)
				ivs[r.write].add(row, end[r.write])
			}
			if a.arch.Flow(a.insts[row]) == FlowCall {
				for n := range live.all() {
					ivs[n].call = ivs[n].value.virtual
				}
			}
			for _, n := range r.reads[:r.n] {
				if !live.has(n) {
					live.add(n)
					end[n] = row
				}
			}
		}
		for n := range live.all() {
			ivs[n].add(first, end[n])
		}
	}

	for _, iv := range ivs {
		slices.Reverse(iv.ranges)
		iv.start, iv.end = iv.ranges[0][0], iv.ranges[len(iv.ranges)-1][1]
	}
	slices.SortFunc(ivs, func(x, y *interval) int {
		if x.start != y.start {
			return x.start - y.start
		}
		return x.value.compare(y.value)
	})
	return ivs
}

// liveness numbers the values and iterates the backward dataflow to a fixed
// point.
func (a *allocator) liveness() liveness {
	lv := liveness{rows: make([]access, len(a.insts))}
	numbers := map[value]int{}
	for row := range a.insts {
		inst, r := &a.insts[row], &lv.rows[row]
		written := a.arch.Writes(*inst)
		for i, op := range inst.operands() {
			v, ok := a.value(register(*op))
			if !ok {
				continue
			}
			n, ok := numbers[v]
			if !ok {
				n = len(lv.values)
				numbers[v], lv.values = n, append(lv.values, v)
			}
			if _, mem := (*op).(MemOperand); !mem && written && i == 0 {
				r.write, r.writes = n, true
			} else {
				r.reads[r.n] = n
				r.n++
			}
		}
	}

	var succs [][]int
	lv.blocks, succs = a.blocks()
	words := (len(lv.values) + 63) / 64
	lv.in, lv.out = make([]set, len(lv.blocks)), make([]set, len(lv.blocks))
	kill := make([]set, len(lv.blocks))
	for b, blk := range lv.blocks {
		lv.in[b], lv.out[b], kill[b] = make(set, words), make(set, words), make(set, words)
		for row := blk[1] - 1; row >= blk[0]; row-- {
			r := lv.rows[row]
			if r.writes {
				lv.in[b].drop(r.write)
				kill[b].add(r.write)
			}
			for _, n := range r.reads[:r.n] {
				lv.in[b].add(n)
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for b := len(lv.blocks) - 1; b >= 0; b-- {
			for _, s := range succs[b] {
				for w, word := range lv.in[s] {
					lv.out[b][w] |= word
				}
			}
			for w, word := range lv.out[b] {
				if in := lv.in[b][w] | word&^kill[b][w]; in != lv.in[b][w] {
					lv.in[b][w], changed = in, true
				}
			}
		}
	}
	return lv
}

// blocks splits the rows at every label and after every row that leaves,
// returning each block's [start, end) and its successor blocks.
func (a *allocator) blocks() ([][2]int, [][]int) {
	if len(a.insts) == 0 {
		return nil, nil
	}
	starts := make([]bool, len(a.insts)+1)
	starts[0] = true
	for _, pos := range a.labels {
		starts[pos] = true
	}
	for row, inst := range a.insts {
		switch a.arch.Flow(inst) {
		case FlowJump, FlowBranch, FlowEnd:
			starts[row+1] = true
		}
	}

	var blocks [][2]int
	at := make([]int, len(a.insts)+1)
	for row := range a.insts {
		if starts[row] {
			at[row] = len(blocks)
			blocks = append(blocks, [2]int{row, row})
		}
		blocks[len(blocks)-1][1] = row + 1
	}

	succs := make([][]int, len(blocks))
	for b, blk := range blocks {
		last := a.insts[blk[1]-1]
		flow := a.arch.Flow(last)
		if flow != FlowEnd && flow != FlowJump && blk[1] < len(a.insts) {
			succs[b] = append(succs[b], at[blk[1]])
		}
		if flow == FlowJump || flow == FlowBranch {
			if lbl, ok := last.Src2.(LabelOperand); ok {
				if pos, bound := a.labels[lbl.ID]; bound {
					succs[b] = append(succs[b], at[pos])
				}
			}
		}
	}
	return blocks, succs
}

// scan assigns registers in start order; values whose live rows never meet
// share a register. Call-live values spill first; under pressure it evicts
// the longest-lived non-tiny value live alongside the one being assigned.
func (a *allocator) scan(ivs []*interval) (map[value]*interval, []value, error) {
	var spilled []value
	by := make(map[value]*interval, len(ivs))
	for _, iv := range ivs {
		by[iv.value] = iv
		if !iv.value.virtual {
			iv.reg, iv.held = NewPReg(uint8(iv.value.id), iv.value.typ, Width64), true
		} else if iv.call {
			spilled = append(spilled, iv.value)
		}
	}
	if len(spilled) > 0 {
		return nil, spilled, nil
	}

	var active []*interval
	for _, iv := range ivs {
		if !iv.value.virtual {
			continue
		}
		active = slices.DeleteFunc(active, func(o *interval) bool { return o.end < iv.start })
		for {
			if iv.reg, iv.held = a.free(iv, active, by); iv.held {
				active = append(active, iv)
				break
			}
			victim := a.victim(iv, active)
			if victim == nil {
				return nil, nil, fmt.Errorf("%w: row %d", ErrNoRegistersAvailable, iv.start)
			}
			spilled = append(spilled, victim.value)
			if victim == iv {
				break
			}
			active = slices.DeleteFunc(active, func(o *interval) bool { return o == victim })
			victim.held = false
		}
	}
	return by, spilled, nil
}

// free returns the register for iv: one that the value on the other side of
// a copy at iv's first or last row holds, when iv can share it there, else
// the first register of iv's bank that fits.
func (a *allocator) free(iv *interval, active []*interval, by map[value]*interval) (PReg, bool) {
	for _, p := range a.partners(iv, by) {
		if p.held && a.fits(p.reg, iv.without(p.row), active, by, p.value) {
			return p.reg, true
		}
	}
	for _, r := range a.registers[iv.value.typ] {
		if a.fits(r, iv, active, by, value{}) {
			return r, true
		}
	}
	return 0, false
}

// fits reports whether no active interval live at one of span's rows holds r
// and no fixed interval occupies r anywhere within span. A fixed interval of
// partner, the copy's other side, conflicts only where its live rows meet
// span's.
func (a *allocator) fits(r PReg, span *interval, active []*interval, by map[value]*interval, partner value) bool {
	for _, o := range active {
		if o.reg.ID() == r.ID() && o.value.typ == span.value.typ && span.overlaps(o) {
			return false
		}
	}
	f, ok := by[physical(r)]
	switch {
	case !ok:
		return true
	case f.value == partner:
		return !span.overlaps(f)
	default:
		return f.start > span.end || span.start > f.end
	}
}

// partners lists the intervals iv may share a register with at a copy: the
// source of the copy that defines iv, when a live range of it ends there, and
// the destination of the copy that reads iv last, when a live range of it
// starts there.
func (a *allocator) partners(iv *interval, by map[value]*interval) []partner {
	var out []partner
	if dst, src, ok := a.copy(iv.start); ok && dst == iv.value && src != dst {
		if o, found := by[src]; found && o.endsAt(iv.start) {
			out = append(out, partner{o, iv.start})
		}
	}
	if dst, src, ok := a.copy(iv.end); ok && src == iv.value && src != dst {
		if o, found := by[dst]; found && o.startsAt(iv.end) {
			out = append(out, partner{o, iv.end})
		}
	}
	return out
}

// copy reports the values a copy row moves between.
func (a *allocator) copy(row int) (dst, src value, ok bool) {
	d, s, ok := a.arch.Copy(a.insts[row])
	if !ok {
		return value{}, value{}, false
	}
	dst, ok = a.value(d)
	if !ok {
		return value{}, value{}, false
	}
	src, ok = a.value(s)
	return dst, src, ok
}

// victim picks the non-tiny interval among iv and the actives of its bank
// live at one of iv's rows that ends last, or nil.
func (a *allocator) victim(iv *interval, active []*interval) *interval {
	var best *interval
	consider := func(o *interval) {
		if o.value.typ == iv.value.typ && !a.tiny[vreg(o.value)] && (best == nil || o.end > best.end) {
			best = o
		}
	}
	consider(iv)
	for _, o := range active {
		if iv.overlaps(o) {
			consider(o)
		}
	}
	return best
}

// rewrite surrounds spilled reads/writes with reload/park rows using fresh
// temporaries, preserving tied operands.
func (a *allocator) rewrite(spilled []value) {
	slot := map[value]int{}
	for _, v := range spilled {
		slot[v] = a.slots
		a.locs[vreg(v)] = Loc{Slot: a.slots, Spilled: true}
		a.slots++
	}

	var at []int
	var repl [][]Instruction
	for row, inst := range a.insts {
		var before, after []Instruction
		written := a.arch.Writes(inst)
		fresh := map[value]VReg{}
		reloaded, parked := map[value]bool{}, map[value]bool{}
		for i, op := range inst.operands() {
			v, ok := a.value(register(*op))
			if !ok || !v.virtual {
				continue
			}
			n, ok := slot[v]
			if !ok {
				continue
			}
			t, ok := fresh[v]
			if !ok {
				t = a.fresh(v)
				fresh[v] = t
			}
			*op = replace(*op, t)
			if _, mem := (*op).(MemOperand); !mem && written && i == 0 {
				if !parked[v] {
					after = append(after, a.arch.Spill(t, n))
					parked[v] = true
				}
			} else if !reloaded[v] {
				before = append(before, a.arch.Reload(t, n))
				reloaded[v] = true
			}
		}
		if len(before) == 0 && len(after) == 0 {
			continue
		}
		at = append(at, row)
		repl = append(repl, slices.Concat(before, []Instruction{inst}, after))
	}
	a.insts, a.labels = splice(a.insts, a.labels, at, repl)
}

// value keys the register an operand names, and reports false for a physical
// register the allocator never assigns and therefore never tracks.
func (a *allocator) value(r Reg) (value, bool) {
	switch r := r.(type) {
	case VReg:
		return virtual(r), true
	case PReg:
		v := physical(r)
		return v, a.usable[v]
	default:
		return value{}, false
	}
}

// fresh returns a new tiny virtual register of v's bank and width.
func (a *allocator) fresh(v value) VReg {
	t := NewVReg(a.next, v.typ, v.width)
	a.next++
	a.tiny[t] = true
	return t
}

// assign records every virtual register's register and rewrites the rows to
// physical registers narrowed to each value's own width.
func (a *allocator) assign(by map[value]*interval) {
	for v, iv := range by {
		if v.virtual && !a.tiny[vreg(v)] {
			a.locs[vreg(v)] = Loc{Reg: NewPReg(iv.reg.ID(), v.typ, v.width)}
		}
	}
	drop := a.redundant(by)
	for row := range a.insts {
		for _, op := range a.insts[row].operands() {
			if v, ok := register(*op).(VReg); ok {
				*op = replace(*op, NewPReg(by[virtual(v)].reg.ID(), v.Type(), v.Width()))
			}
		}
	}
	a.insts, a.labels = splice(a.insts, a.labels, drop, make([][]Instruction, len(drop)))
}

// redundant lists the rows of copies the allocator introduced whose source
// and destination received one register.
func (a *allocator) redundant(by map[value]*interval) []int {
	var rows []int
	for row, inst := range a.insts {
		dst, src, ok := a.arch.Copy(inst)
		if !ok || !(isVirtual(dst) || isVirtual(src)) {
			continue
		}
		x, okx := a.register(dst, by)
		y, oky := a.register(src, by)
		if okx && oky && x == y {
			rows = append(rows, row)
		}
	}
	return rows
}

// register returns the id of the register r holds once scan has assigned.
func (a *allocator) register(r Reg, by map[value]*interval) (uint8, bool) {
	switch r := r.(type) {
	case VReg:
		if iv, ok := by[virtual(r)]; ok {
			return iv.reg.ID(), true
		}
		return 0, false
	case PReg:
		return r.ID(), true
	default:
		return 0, false
	}
}

// compare orders values totally: physical before virtual, then by bank, id,
// and width.
func (v value) compare(o value) int {
	switch {
	case v.virtual != o.virtual:
		if !v.virtual {
			return -1
		}
		return 1
	case v.typ != o.typ:
		return int(v.typ) - int(o.typ)
	case v.id != o.id:
		return int(v.id - o.id)
	default:
		return int(v.width) - int(o.width)
	}
}

// add puts [start, end] in front of the ranges, which are built descending.
func (iv *interval) add(start, end int) {
	if n := len(iv.ranges); n > 0 && iv.ranges[n-1][0] <= end+1 {
		iv.ranges[n-1] = [2]int{min(iv.ranges[n-1][0], start), max(iv.ranges[n-1][1], end)}
		return
	}
	iv.ranges = append(iv.ranges, [2]int{start, end})
}

// endsAt reports whether one of iv's live ranges ends at row.
func (iv *interval) endsAt(row int) bool {
	return slices.ContainsFunc(iv.ranges, func(r [2]int) bool { return r[1] == row })
}

// startsAt reports whether one of iv's live ranges starts at row.
func (iv *interval) startsAt(row int) bool {
	return slices.ContainsFunc(iv.ranges, func(r [2]int) bool { return r[0] == row })
}

// without returns iv with row left out of its live rows.
func (iv *interval) without(row int) *interval {
	out := *iv
	out.ranges = nil
	for _, r := range iv.ranges {
		if row < r[0] || row > r[1] {
			out.ranges = append(out.ranges, r)
			continue
		}
		if r[0] < row {
			out.ranges = append(out.ranges, [2]int{r[0], row - 1})
		}
		if row < r[1] {
			out.ranges = append(out.ranges, [2]int{row + 1, r[1]})
		}
	}
	out.start, out.end = math.MaxInt, -1
	if n := len(out.ranges); n > 0 {
		out.start, out.end = out.ranges[0][0], out.ranges[n-1][1]
	}
	return &out
}

// overlaps reports whether iv and o are live at a common row.
func (iv *interval) overlaps(o *interval) bool {
	i, j := 0, 0
	for i < len(iv.ranges) && j < len(o.ranges) {
		x, y := iv.ranges[i], o.ranges[j]
		if x[0] <= y[1] && y[0] <= x[1] {
			return true
		}
		if x[1] < y[1] {
			i++
		} else {
			j++
		}
	}
	return false
}

// replace returns op with its register - or its memory base - swapped for r.
func replace(op Operand, r Reg) Operand {
	var wrapped Operand
	switch r := r.(type) {
	case VReg:
		wrapped = Virtual(r)
	case PReg:
		wrapped = Physical(r)
	}
	if mem, ok := op.(MemOperand); ok {
		return Mem(wrapped, mem.Offset)
	}
	return wrapped
}

func isVirtual(r Reg) bool {
	_, ok := r.(VReg)
	return ok
}

func virtual(r VReg) value {
	return value{virtual: true, id: r.ID(), typ: r.Type(), width: r.Width()}
}

// vreg is the inverse of virtual.
func vreg(v value) VReg {
	return VReg{id: v.id, typ: v.typ, width: v.width}
}

// register returns the register an operand names, looking through a memory
// operand to its base, or nil.
func register(op Operand) Reg {
	switch op := op.(type) {
	case VRegOperand:
		return op.Reg
	case PRegOperand:
		return op.Reg
	case MemOperand:
		return register(op.Base)
	default:
		return nil
	}
}

func physical(r PReg) value {
	return value{id: int32(r.ID()), typ: r.Type()}
}

func (s set) has(n int) bool {
	return s[n/64]&(1<<(n%64)) != 0
}

func (s set) add(n int) {
	s[n/64] |= 1 << (n % 64)
}

func (s set) drop(n int) {
	s[n/64] &^= 1 << (n % 64)
}

// all yields the members of s in ascending order.
func (s set) all() iter.Seq[int] {
	return func(yield func(int) bool) {
		for w, word := range s {
			for ; word != 0; word &= word - 1 {
				if !yield(w*64 + bits.TrailingZeros64(word)) {
					return
				}
			}
		}
	}
}
