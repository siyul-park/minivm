package asm

import (
	"errors"
	"fmt"
	"maps"
	"slices"
)

// Assembler emits target-architecture instructions into a single-shot
// buffer. Append instructions with Emit, declare labels with Label/Bind, and
// finalize with Build.
//
// Each Assembler builds exactly one machine-code block. Reuse is not
// supported — discard after Build returns.
type Assembler struct {
	arch     Arch
	reserved map[PReg]bool
	insts    []Instruction
	labels   map[Label]int
	nextLbl  Label
	locs     map[VReg]Loc
	slots    int
	offsets  map[Label]int
}

// Label identifies a position in the emitted instruction stream. Labels are
// allocated with Assembler.Label and anchored with Assembler.Bind. Build
// resolves every label reference, so a reference to a label that was never
// bound is an error.
type Label int

// Stable assembler errors.
var (
	ErrInvalidOperand       = errors.New("invalid operand")
	ErrInvalidArgs          = errors.New("invalid arguments")
	ErrBranchOutOfRange     = errors.New("branch offset out of range")
	ErrUnallocated          = errors.New("unallocated register")
	ErrUnresolvedLabel      = errors.New("unresolved label")
	ErrNoRegistersAvailable = errors.New("no registers available")
)

// New constructs an Assembler targeting the given architecture.
func New(arch Arch) *Assembler {
	return &Assembler{
		arch:     arch,
		reserved: make(map[PReg]bool),
		labels:   make(map[Label]int),
	}
}

// Label reserves a label identifier. Anchor it later with Bind.
func (a *Assembler) Label() Label {
	id := a.nextLbl
	a.nextLbl++
	return id
}

// Bind anchors a label at the current instruction index.
func (a *Assembler) Bind(id Label) {
	a.labels[id] = len(a.insts)
}

// Emit appends one or more instructions.
func (a *Assembler) Emit(insts ...Instruction) {
	a.insts = append(a.insts, insts...)
}

// Rows returns the instruction rows before allocation and encoding.
func (a *Assembler) Rows() []Instruction {
	return slices.Clone(a.insts)
}

// Reserve removes registers from the allocator's usable banks.
func (a *Assembler) Reserve(regs ...PReg) {
	for _, reg := range regs {
		a.reserved[reg] = true
	}
}

// ReserveSlots reserves spill slots at the start of the frame.
func (a *Assembler) ReserveSlots(n int) {
	a.slots = max(a.slots, n)
}

// Build finalizes the instruction list into machine code. When the
// architecture is a Frame, every virtual register is allocated first and
// every Slots operand becomes the spill area's size; otherwise a virtual
// register is ErrUnallocated.
func (a *Assembler) Build() ([]byte, error) {
	if a.arch == nil {
		return nil, fmt.Errorf("%w: nil architecture", ErrInvalidArgs)
	}
	insts, labels, slots := slices.Clone(a.insts), maps.Clone(a.labels), a.slots
	if frame, ok := a.arch.(Frame); ok {
		alloc := newAllocator(frame, insts, labels, a.reserved, a.slots)
		var err error
		if insts, labels, err = alloc.allocate(); err != nil {
			return nil, err
		}
		a.locs, slots = alloc.locs, alloc.slots
	}
	size := int64((slots*8 + 15) &^ 15)
	for i := range insts {
		for _, op := range insts[i].operands() {
			if _, ok := (*op).(SlotsOperand); ok {
				*op = Imm(size)
			}
			if err := validate(*op); err != nil {
				return nil, err
			}
		}
	}
	return a.encode(insts, labels)
}

// Loc reports where a virtual register of the rows Build allocated lives.
func (a *Assembler) Loc(v VReg) (Loc, bool) {
	loc, ok := a.locs[v]
	return loc, ok
}

// Live reports, per label of ids, the virtual registers live on entry to it
// in the rows Emit appended, before allocation: what every branch to it must
// have defined. It is nil per label when the architecture allocates nothing
// or the label is unbound.
func (a *Assembler) Live(ids ...Label) [][]VReg {
	live := make([][]VReg, len(ids))
	frame, ok := a.arch.(Frame)
	if !ok {
		return live
	}
	alloc := newAllocator(frame, a.insts, a.labels, a.reserved, a.slots)
	blocks, out := alloc.liveness()
	for i, id := range ids {
		pos, bound := a.labels[id]
		if !bound {
			continue
		}
		for b, blk := range blocks {
			if blk[0] != pos {
				continue
			}
			in := maps.Clone(out[b])
			for row := blk[1] - 1; row >= blk[0]; row-- {
				reads, writes := alloc.access(row)
				for _, v := range writes {
					delete(in, v)
				}
				for _, v := range reads {
					in[v] = true
				}
			}
			for v := range in {
				if v.virtual {
					live[i] = append(live[i], vreg(v))
				}
			}
		}
	}
	return live
}

// Offset reports id's byte offset in the code Build returned, valid only
// after a successful Build.
func (a *Assembler) Offset(id Label) (int, bool) {
	off, ok := a.offsets[id]
	return off, ok
}

// encode drafts instructions with label placeholders, then asks the target
// Relaxer to rewrite out-of-range branches. Each branch relaxes at most once,
// and all splices for a pass are batched.
func (a *Assembler) encode(insts []Instruction, labels map[Label]int) ([]byte, error) {
	relaxer, relaxes := a.arch.(Relaxer)
	for {
		draft, offsets, err := a.draft(insts)
		if err != nil {
			return nil, err
		}
		if relaxes {
			if at, repl := collect(relaxer, insts, labels, offsets); len(at) > 0 {
				insts, labels = splice(insts, labels, at, repl)
				continue
			}
		}
		a.offsets = make(map[Label]int, len(labels))
		for id, pos := range labels {
			a.offsets[id] = offsets[pos]
		}
		return a.resolve(insts, draft, offsets, labels)
	}
}

// draft encodes each instruction with #0 substituted for label operands so
// widths can be measured before label offsets are known. offsets holds the
// start of every instruction plus the total length.
func (a *Assembler) draft(insts []Instruction) ([][]byte, []int, error) {
	enc := a.arch.Encoder()
	draft := make([][]byte, len(insts))
	offsets := make([]int, len(insts)+1)

	for i, inst := range insts {
		if _, ok := inst.Src2.(LabelOperand); ok {
			inst.Src2 = Imm(0)
		}
		bytes, err := enc.Encode(inst)
		if err != nil {
			return nil, nil, err
		}
		draft[i] = bytes
		offsets[i+1] = offsets[i] + len(bytes)
	}
	return draft, offsets, nil
}

// resolve concatenates the drafted encodings, re-encoding each label branch
// with its resolved displacement.
func (a *Assembler) resolve(
	insts []Instruction, draft [][]byte, offsets []int, labels map[Label]int,
) ([]byte, error) {
	enc := a.arch.Encoder()
	out := make([]byte, 0, offsets[len(insts)])
	for i, inst := range insts {
		lbl, isLabel := inst.Src2.(LabelOperand)
		if !isLabel {
			out = append(out, draft[i]...)
			continue
		}
		target, bound := labels[lbl.ID]
		if !bound {
			return nil, fmt.Errorf("%w: label %d", ErrUnresolvedLabel, lbl.ID)
		}
		inst.Src2 = Imm(int64(offsets[target] - offsets[i]))
		bytes, err := enc.Encode(inst)
		if err != nil {
			return nil, err
		}
		out = append(out, bytes...)
	}
	return out, nil
}

func validate(op Operand) error {
	switch op := op.(type) {
	case nil, PRegOperand, ImmOperand, LabelOperand:
		return nil
	case VRegOperand:
		return fmt.Errorf("%w: %v", ErrUnallocated, op.Reg)
	case MemOperand:
		return validate(op.Base)
	default:
		return fmt.Errorf("%w: %T", ErrInvalidOperand, op)
	}
}

// collect drafts a Relaxer replacement for every label branch whose
// displacement is out of range, in instruction order. at and repl are
// parallel: at[k] is the index of the branch replaced by repl[k].
func collect(
	relaxer Relaxer, insts []Instruction, labels map[Label]int, offsets []int,
) (at []int, repl [][]Instruction) {
	for i, inst := range insts {
		lbl, ok := inst.Src2.(LabelOperand)
		if !ok {
			continue
		}
		target, bound := labels[lbl.ID]
		if !bound {
			continue
		}
		replacement, relaxed := relaxer.Relax(inst, int64(offsets[target]-offsets[i]))
		if !relaxed {
			continue
		}
		at = append(at, i)
		repl = append(repl, replacement)
	}
	return at, repl
}

// splice rebuilds insts with every collected replacement spliced in and
// rebases labels across the resulting per-instruction length deltas.
func splice(insts []Instruction, labels map[Label]int, at []int, repl [][]Instruction) ([]Instruction, map[Label]int) {
	shift := make([]int, len(insts)+1)
	for k, i := range at {
		shift[i+1] = len(repl[k]) - 1
	}
	for i := range insts {
		shift[i+1] += shift[i]
	}

	out := make([]Instruction, 0, len(insts)+shift[len(insts)])
	k := 0
	for i, inst := range insts {
		if k < len(at) && at[k] == i {
			out = append(out, repl[k]...)
			k++
			continue
		}
		out = append(out, inst)
	}

	rebased := make(map[Label]int, len(labels))
	for id, pos := range labels {
		rebased[id] = pos + shift[pos]
	}
	return out, rebased
}
