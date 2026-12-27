package threaded

import "github.com/siyul-park/minivm/types"

// flush puts the first n operands in their stack positions.
func (p *pass) flush(n int) {
	for j := range n {
		p.settle(j)
	}
}

// box makes operand j a word of any kind that its stack position owns. Only an
// i64 is not already held as one.
func (p *pass) box(j int) {
	o := &p.stack[j]
	if o.kind == types.KindI64 {
		p.emit(Node{Form: Form{Op: OpBox, Kind: o.kind}, A: p.read(j), Dst: p.reg(j)})
		o.loc = InReg
	}
	p.settle(j)
	*o = operand{loc: InReg, kind: types.KindRef, typ: types.TypeAny()}
}

// settle puts operand j in its stack position, which holds its count.
func (p *pass) settle(j int) {
	o := &p.stack[j]
	switch o.loc {
	case InSlot:
		p.emit(Node{Form: Form{Op: OpMove, Kind: o.kind}, A: o.slot, Dst: p.reg(j)})
	case InConst:
		p.emit(Node{Form: Form{Op: OpConst, Kind: o.kind}, Imm: o.imm, Dst: p.reg(j)})
	}
	o.loc = InReg
}

// read is the register operand j is read from.
func (p *pass) read(j int) uint16 {
	switch o := p.stack[j]; o.loc {
	case InSlot:
		return o.slot
	case InConst:
		p.lend(j)
	}
	return p.reg(j)
}

// lend copies operand j into its stack position without a count; the operand
// stays where it was.
func (p *pass) lend(j int) {
	o := p.stack[j]
	borrowed := o.kind == types.KindRef
	switch o.loc {
	case InSlot:
		p.emit(Node{Form: Form{Op: OpMove, Kind: o.kind, Borrowed: borrowed}, A: o.slot, Dst: p.reg(j)})
	case InConst:
		p.emit(Node{Form: Form{Op: OpConst, Kind: o.kind, Borrowed: borrowed}, Imm: o.imm, Dst: p.reg(j)})
	}
}

// owned are the registers in [from, to) that hold a count.
func (p *pass) owned(from, to int) []uint16 {
	var out []uint16
	for j := from; j < to; j++ {
		if o := p.stack[j]; o.loc == InReg && o.kind == types.KindRef {
			out = append(out, p.reg(j))
		}
	}
	return out
}

// words are the kinds of the words of the operands from low up.
func (p *pass) words(low int) []types.Kind {
	out := make([]types.Kind, 0, len(p.stack)-low)
	for _, o := range p.stack[low:] {
		out = append(out, o.kind)
	}
	return out
}

// yields pushes the results of types onto the stack.
func (p *pass) yields(yields []types.Type) {
	for _, t := range yields {
		p.push(result(t))
	}
}

// kindsOf are the kinds of the values of types.
func kindsOf(yields []types.Type) []types.Kind {
	var out []types.Kind
	for _, t := range yields {
		out = append(out, result(t).kind)
	}
	return out
}

// result is the operand a value of type t is, in its stack position; nil is a
// boxed value of any kind.
func result(t types.Type) operand {
	if t == nil {
		t = types.TypeAny()
	}
	return operand{loc: InReg, kind: t.Kind(), typ: t}
}
