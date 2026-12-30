// Package register compiles a bytecode function into register nodes for the
// stack interpreter. It states what every node does as data; it holds no
// handler and runs nothing.
//
// A register is a slot of the frame or, past them, a position of the operand
// stack: stack position j is register len(slots)+j, so the frame has the layout
// of stack code. It holds the boxed word of its value, but for an i64, which is
// raw.
package register

import (
	"math"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/internal/transform"
	"github.com/siyul-park/minivm/types"
)

// Code is a compiled unit. Node 0 is its start; a node runs and continues at
// Next or, when it branches, at another successor.
type Code struct {
	Nodes []Node
	// Entries are the points a frame is taken at: the start of every block, and
	// past every instruction another frame may run above.
	Entries []Entry
	// Size is the number of registers a frame needs.
	Size int
	// Weight is the work of entering the function, in sixteenths of a unit: 16
	// and one for each of its nodes outside its loops.
	Weight int

	unit   Unit
	learnt *memory
	frames map[*Node]Frame
}

// Unit is the function Compile compiles.
type Unit struct {
	Module *transform.Module
	// Function is the function at Address, or the module's own code at 0.
	Function *types.Function
	Address  int
	// Hints are the types the first call passes for the params declared any,
	// nil entries for those it does not say. A param the function writes takes
	// none.
	Hints []types.Type
}

// Entry is a point a frame is taken at. An exact one is when its operand stack has
// the kinds of Stack, lowest first, a reference kind being a boxed word; it goes on
// at Node, which is -1 where only a register frame goes on.
type Entry struct {
	IP    int
	Node  int
	Stack []types.Kind
}

// Node is one step of a function. Registers it does not use are 0.
type Node struct {
	Form Form
	// IP is the offset of the node's instruction.
	IP int
	// Dst, A, B and C are registers; operands of a Form are lowest on the stack
	// first. An operation of more than three operands takes A onwards.
	Dst, A, B, C uint16
	// Imm is the constant operand of the form, the pool index the node reads,
	// or the constant function a call names; 0 calls the callee in A.
	Imm uint64
	// Type is the function type a call expects its callee to have.
	Type types.Type
	// Takes are the kinds of the words an exec, call, return, resume or
	// suspend node reads, lowest first; KindRef is a word already boxed.
	Takes []types.Kind
	// Gives are the kinds of its results, raw but for a reference.
	Gives []types.Kind
	// Low is the depth of the operand stack below the operands of a value,
	// exec or call node: what a stack run of the instruction leaves in place.
	Low int
	// Lent are the registers of a call's arguments the caller holds no count
	// for.
	Lent []uint16
	// Release are the registers whose reference the node releases once it has
	// succeeded.
	Release []uint16
	// Next is the successor, Alt the one a taken branch continues at, and Table
	// those of a br_table, in operand order with the default last, or of the
	// clauses of a resume. A successor a node does not have is -1.
	Next, Alt int
	Table     []int
	// Weight is the work of taking a successor back to an earlier node, in
	// sixteenths of a unit: 16 and one for each node of the loop's own body.
	// It is 0 for a node with no such successor.
	Weight int
	// Clauses are, per clause of a resume, the kinds of what it delivers, raw
	// but for a reference.
	Clauses [][]types.Kind
}

// Form is what a node does, and on operands of which kinds and places.
type Form struct {
	Op Op
	// Code is the opcode of OpValue, OpBranch and OpExec.
	Code instr.Opcode
	Mode Mode
	// Kind is the representation the node works on: the element or field of a
	// container operation, else the result, and the word moved, stored or
	// boxed. It is KindAny when the node's handler finds it out, or has none.
	Kind types.Kind
	// Borrowed reports that the node copies a reference it holds no count
	// for: a store then retains, a move or constant holds none.
	Borrowed bool
	// Negate takes a branch when its comparison is false.
	Negate bool
}

// Op is what a node does.
type Op uint8

// Mode is where the operands of a binary numeric operation are.
type Mode uint8

// Frame is the frame at a node: the offset stack code resumes at and where each
// operand of the stack is, lowest first.
type Frame struct {
	IP    int
	Stack []Value
}

// Value is one operand of a Frame.
type Value struct {
	Location Location
	// Reg is the register of an operand in a register or a slot.
	Reg uint16
	// Imm is the word of a constant.
	Imm  uint64
	Kind types.Kind
	// Owned reports that the frame holds the count of a reference.
	Owned bool
}

// Location is where an operand of a Frame is.
type Location uint8

const (
	// OpValue runs the value operation of Form.Code.
	OpValue Op = iota + 1
	// OpBranch branches on the comparison Form.Code.
	OpBranch
	// OpMove copies register A to Dst, retaining a reference unless Borrowed.
	OpMove
	// OpConst writes Imm to Dst, retaining a reference unless Borrowed.
	OpConst
	// OpStore writes register A, boxed when Form.Kind is a scalar, to the
	// reference slot Dst and releases the reference it held.
	OpStore
	// OpUnbox writes the scalar of Form.Kind boxed in register A to slot Dst,
	// and leaves when A holds another.
	OpUnbox
	// OpBox writes the i64 in register A, boxed, to Dst.
	OpBox
	// OpSwap exchanges registers A and B.
	OpSwap
	// OpRelease releases the reference in register A.
	OpRelease
	OpJump
	// OpEnter enters the loop at IP from outside.
	OpEnter
	// OpBrIf branches when register A is not zero.
	OpBrIf
	// OpBrTable branches to the successor register A indexes.
	OpBrTable
	// OpExec runs the stack handler of Form.Code on the operands in their stack
	// positions, A the lowest.
	OpExec
	// OpCall calls register A, or the constant Imm, on the arguments at Dst,
	// which also take its results.
	OpCall
	// OpTail replaces the frame by a call of register A, or the constant Imm,
	// on the arguments at Dst.
	OpTail
	// OpReturn returns the results from A.
	OpReturn
	// OpResume resumes the continuation on top; A is the lowest operand, and
	// Dst takes the results.
	OpResume
	// OpSuspend suspends with the params at A, which the resumption's values
	// replace.
	OpSuspend
	// OpDone ends the module.
	OpDone
	// OpLeave ends stack code: stack code runs on from IP.
	OpLeave
)

const (
	// ModeReg reads every operand from a register.
	ModeReg Mode = iota
	// ModeRK reads the right operand from Imm.
	ModeRK
	// ModeKR reads the left operand from Imm.
	ModeKR
)

const (
	// InReg is an operand in its own stack position.
	InReg Location = iota
	// InSlot is an operand still in a slot.
	InSlot
	// InConst is a constant no register holds.
	InConst
)

// Grain is the sixteenths of a unit of work Weight counts in: a call or a back
// edge costs a unit and a sixteenth for each instruction of what it enters, so
// that a tick costs stack code, which counts a sixteenth per handler, the same.
const Grain = 16

// none is the successor of a node that has none.
const none = -1

// limit is the number of registers a node can name.
const limit = math.MaxUint16

// Compile compiles unit. It never refuses: at an instruction it cannot type the
// code leaves.
func Compile(unit Unit) *Code {
	m := newMemory(unit)
	p := newPass(unit, m, none)
	for p.run(); p.changed; p.run() {
		p.reset()
	}
	code := p.result()
	code.unit, code.learnt = unit, m
	return code
}

// Weigh is the work of code in sixteenths of a unit: of entering it, and of each
// branch back, by offset. A loop is the offsets from the block a back edge goes to
// up to the edge; an instruction counts for the innermost loop holding it, or for
// the function outside them.
func Weigh(code []byte) (start int, edges map[int]int) {
	type loop struct{ from, to, size int }
	var loops []loop
	start = Grain
	instr.ForEach(code, func(ip int, inst instr.Instruction) bool {
		start++
		switch inst.Opcode() {
		case instr.BR, instr.BR_IF, instr.BR_TABLE, instr.RESUME, instr.RESUME_THROW:
			for _, target := range instr.Targets(code, ip) {
				if target <= ip {
					loops = append(loops, loop{from: target, to: ip})
				}
			}
		}
		return true
	})
	if len(loops) == 0 {
		return start, nil
	}
	instr.ForEach(code, func(ip int, _ instr.Instruction) bool {
		inner := -1
		for k, l := range loops {
			if l.from <= ip && ip <= l.to && (inner < 0 || l.to-l.from < loops[inner].to-loops[inner].from) {
				inner = k
			}
		}
		if inner >= 0 {
			loops[inner].size++
			start--
		}
		return true
	})
	edges = make(map[int]int, len(loops))
	for _, l := range loops {
		edges[l.to] = max(edges[l.to], Grain+l.size)
	}
	return start, edges
}

// Frame is the frame before node, one of c.Nodes, runs.
func (c *Code) Frame(node *Node) Frame {
	if f, ok := c.frames[node]; ok {
		return f
	}
	at := 0
	for &c.Nodes[at] != node {
		at++
	}
	p := newPass(c.unit, c.learnt, at)
	p.run()
	if c.frames == nil {
		c.frames = map[*Node]Frame{}
	}
	c.frames[node] = p.found
	return p.found
}
