package interp

import (
	"slices"
	"unsafe"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/register"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/types"
)

// Register code runs what internal/register compiles. A node's handler returns
// the next node, and nil when the running frame is no longer one of register
// code: it left, it pushed a stack frame, or it returned to a stack one. The
// stack dispatch goes on from there.
//
// A register frame has the layout of a stack one, and holds in its registers
// the boxed word of every value but an i64, which is raw. A reference in a
// slot or a constant is borrowed; one in its own stack position is owned.

// handler runs one node.
type handler func(*node, *Interpreter) *node

// window is the registers of the running frame.
type window struct {
	base unsafe.Pointer
}

// node is one register.Node bound to its handler.
type node struct {
	run  handler
	a    uint16
	b    uint16
	c    uint16
	dst  uint16
	kind types.Kind
	// width is the bytes of the node's instruction.
	width uint16
	// ip is the offset of its instruction.
	ip uint32
	// k is the constant word of the node, boxed but for an i64.
	k         uint64
	next, alt *node
	src       *register.Node
	// x is what only calls, tables, types and stack handlers need.
	x *link
}

// link is the part of a node few nodes have.
type link struct {
	// typ is the type operand, and kind its kind, read once.
	typ   types.Type
	kind  types.Kind
	table []*node
	// first is the node whose operand regRelease releases once it has run.
	first *node
	// into is the loop an edge enters.
	into *entry
	// callee is the function a call entered last, whose shape is the call's: the
	// only one of a constant function.
	callee *function
	// host is the host function a call ran last, whose shape is the call's.
	host *HostFunction
	// kept are the params the callee of a constant call never releases.
	kept uint64
	// gives are, per clause of a resume, the kinds it delivers.
	gives [][]types.Kind
	// clause is the table of a resume.
	clause *clause
	// weight is the work of a back edge of a node that branches both ways.
	weight int
	// boxes reports that a call takes an i64, owned that its callee register
	// is an operand, whose count the call takes over.
	boxes, owned bool
}

// registers is what an interpreter running register code holds.
type registers struct {
	module transform.Module
	// lent are cells Local made for a raw i64, released with the call.
	lent []types.Boxed
	// base is the count of lent cells the callers of the current run hold.
	base int
}

func (w window) get(r uint16) types.Boxed {
	return *(*types.Boxed)(unsafe.Add(w.base, uintptr(r)*8))
}

func (w window) set(r uint16, v types.Boxed) {
	*(*types.Boxed)(unsafe.Add(w.base, uintptr(r)*8)) = v
}

// bindNode binds node n of u.
func (i *Interpreter) bindNode(u *function, n int) {
	src := &u.plan.Nodes[n]
	out := &u.nodes[n]
	form := src.Form
	*out = node{a: src.A, b: src.B, c: src.C, dst: src.Dst, kind: form.Kind, src: src, ip: uint32(src.IP)}
	if src.IP < len(u.Code) {
		out.width = uint16(instr.Instruction(u.Code[src.IP:]).Width())
	}
	if src.Next >= 0 && src.Next < len(u.nodes) {
		out.next = &u.nodes[src.Next]
	}
	if src.Alt >= 0 {
		out.alt = &u.nodes[src.Alt]
	}
	if form.Negate {
		out.next, out.alt = out.alt, out.next
	}

	switch form.Op {
	case register.OpValue, register.OpBranch:
		i.bindValue(u, out, form)
		if form.Code != instr.SELECT {
			releases(out)
		}
	case register.OpMove:
		out.run = moveHandler(form)
	case register.OpConst:
		out.k = uint64(constant(form.Kind, src.Imm))
		out.run = constHandler(form)
	case register.OpStore:
		out.run = regStore
	case register.OpUnbox:
		out.run = regUnbox
		releases(out)
	case register.OpBox:
		out.run = regBox
	case register.OpSwap:
		out.run = regSwap
	case register.OpRelease:
		out.run = regDrop
	case register.OpJump:
		out.run = regJump
	case register.OpEnter:
		out.x = &link{into: u.entries[src.IP]}
		out.run = regEnter
	case register.OpBrIf:
		out.run = regBrIf
	case register.OpBrTable:
		out.x = &link{table: make([]*node, len(src.Table))}
		for j, t := range src.Table {
			out.x.table[j] = &u.nodes[t]
		}
		out.run = regBrTable
	case register.OpExec:
		out.run = regExec
	case register.OpSuspend:
		out.run = regSuspend
	case register.OpResume:
		out.x = &link{table: make([]*node, len(src.Table)), gives: src.Clauses, clause: newClause(u.Code, src.IP)}
		for j, t := range src.Table {
			out.x.table[j] = &u.nodes[t]
		}
		out.run = regResume
	case register.OpCall:
		out.k = src.Imm
		out.x = &link{boxes: slices.Contains(src.Takes, types.KindI64), owned: slices.Contains(src.Release, out.a)}
		if src.Imm != 0 {
			for _, at := range src.Lent {
				out.x.kept |= 1 << (at - src.Dst)
			}
		}
		out.run = regCallRef
		if src.Imm != 0 {
			out.run = regCall
		}
	case register.OpTail:
		out.k = src.Imm
		out.x = &link{}
		out.run = regTail
	case register.OpReturn:
		out.b = uint16(len(src.Takes))
		for _, s := range u.refs {
			out.k |= 1 << min(s, maxParams)
		}
		if len(src.Release) > 0 {
			out.k |= 1 << maxParams
		}
		out.run = regReturn
	case register.OpDone:
		out.run = regDone
	default:
		out.run = regDeopt
	}
}

// polls has n charge the work of its back edge.
func polls(n *node) {
	switch w := n.src.Weight; {
	case w == 0:
	case n.src.Form.Op == register.OpJump:
		n.run, n.k = regJumpBack, uint64(w)
	default:
		first := *n
		n.run, n.x = regPolled, &link{first: &first, weight: w}
	}
}

// releases has n release the registers its source names after what it was
// bound to run.
func releases(n *node) {
	// The operands of an operation on two or three are released together, as
	// stack code does; a constructor's many are moved, so no Close runs.
	if k := len(n.src.Release); k == 2 || k == 3 {
		first := *n
		n.run, n.x = regReleaseAll, &link{first: &first}
		return
	}
	for _, r := range n.src.Release {
		first := *n
		n.run, n.a, n.x = regRelease, r, &link{first: &first}
	}
}

// bindValue binds the node of a value or a branch to the handler of its form.
func (i *Interpreter) bindValue(u *function, out *node, form register.Form) {
	src := out.src
	out.run = regDeopt
	out.k = src.Imm
	row := instr.TypeOf(form.Code)
	if form.Mode != register.ModeReg {
		// Only a binary scalar operation has an immediate, of the kind of
		// either operand.
		out.k = uint64(constant(types.Kind(row.Pop[0].Repr()), src.Imm))
	}
	// A type operand is resolved once; a bad one raises in stack code.
	if slices.Contains(row.Spaces, instr.SpaceType) {
		idx := int(instr.Instruction(u.Code[src.IP:]).Operand(0))
		if idx >= len(i.types) {
			return
		}
		out.x = &link{typ: i.types[idx], kind: i.types[idx].Kind()}
	}
	key := variant{code: form.Code, mode: form.Mode, kind: form.Kind, branch: form.Op == register.OpBranch}
	if run, ok := registerHandlers[key]; ok {
		out.run = run
		return
	}
	// A kind a handler does not single out is one it reads off the operands.
	key.kind = types.KindAny
	if run, ok := registerHandlers[key]; ok {
		out.run = run
	}
}

// constant is the register word of an immediate of kind: a boxed word, raw for
// an i64.
func constant(kind types.Kind, imm uint64) types.Boxed {
	switch kind {
	case types.KindI64, types.KindRef, types.KindAny:
		return types.Boxed(imm)
	default:
		return types.BoxWord(kind, imm)
	}
}

func (i *Interpreter) frameWindow(bp int) window {
	return window{base: unsafe.Add(unsafe.Pointer(unsafe.SliceData(i.stack)), uintptr(bp)*8)}
}

// holdsKind reports that w is a value of kind k as a stack frame holds it.
func (i *Interpreter) holdsKind(w types.Boxed, k types.Kind) bool {
	switch {
	case w.Kind() == k:
		return true
	case k == types.KindI64 && w.Kind() == types.KindRef:
		_, ok := i.heap.At(w.Ref()).(types.I64)
		return ok
	default:
		return false
	}
}

// unboxSlot turns the i64 at slot into its raw word.
func (i *Interpreter) unboxSlot(slot int) {
	v := &i.stack[slot]
	*v = types.Boxed(i.unboxI64(v))
}

func (i *Interpreter) execute(n *node) {
	for n != nil {
		n = n.run(n, i)
	}
}
