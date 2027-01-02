package ssa

import (
	"fmt"
	"math"
	"strings"

	"github.com/siyul-park/minivm/types"
)

// Format renders a readable SSA dump.
func Format(function *Function) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "func %s\n", function.Name())
	for id := range function.Len() {
		block := function.Block(id)
		fmt.Fprintf(&sb, "blk%d: (%s)", id, definitions(function, block.Params))
		if preds := function.Pred(id); len(preds) > 0 {
			names := make([]string, len(preds))
			for i, pred := range preds {
				names[i] = fmt.Sprintf("blk%d", pred)
			}
			fmt.Fprintf(&sb, " <-- (%s)", strings.Join(names, ", "))
		}
		sb.WriteString("\n")
		for _, o := range block.Operations {
			fmt.Fprintf(&sb, "\t%s\n", op(function, o))
		}
		fmt.Fprintf(&sb, "\t%s\n", term(block.Terminator))
	}
	return sb.String()
}

func op(function *Function, o Operation) string {
	var sb strings.Builder
	if len(o.Results) > 0 {
		fmt.Fprintf(&sb, "%s = ", definitions(function, o.Results))
	}
	sb.WriteString(o.name())

	var args []string
	switch o.Op {
	case OpConst:
		args = append(args, literal(function, o))
	case OpExec:
		if Immediate(o.Code) {
			args = append(args, fmt.Sprintf("#%d", o.Const))
		}
	case OpLoad, OpStore:
		args = append(args, slot(o.Slot))
	case OpState:
		for _, frame := range o.Frames {
			at := fmt.Sprintf("{addr=%d base=%d ip=%d returns=%d stack=[%s]",
				frame.Address, frame.Base, frame.IP, frame.Returns, strings.Join(stack(frame.Stack), ", "))
			if len(frame.Locals) > 0 {
				at += fmt.Sprintf(" locals=[%s]", strings.Join(locals(frame.Locals), ", "))
			}
			args = append(args, at+"}")
		}
	}
	args = append(args, references(o.Args)...)
	if len(args) > 0 {
		fmt.Fprintf(&sb, " %s", strings.Join(args, ", "))
	}
	sb.WriteString(shape(o))
	if o.State != NoValue {
		fmt.Fprintf(&sb, " state v%d", o.State)
	}
	return sb.String()
}

func term(t Terminator) string {
	var sb strings.Builder
	sb.WriteString(t.Term.String())
	args := references(t.Args)
	for _, edge := range t.Edges {
		args = append(args, fmt.Sprintf("blk%d(%s)", edge.Block, strings.Join(references(edge.Args), ", ")))
	}
	if len(args) > 0 {
		fmt.Fprintf(&sb, " %s", strings.Join(args, ", "))
	}
	if t.State != NoValue {
		fmt.Fprintf(&sb, " state v%d", t.State)
	}
	if t.Fallback {
		sb.WriteString(" fallback")
	}
	return sb.String()
}

// literal renders an OpConst word by its result type.
func literal(function *Function, o Operation) string {
	switch t := function.Type(o.Results[0]); t {
	case TypeI1:
		if o.Const != 0 {
			return "true"
		}
		return "false"
	case TypeI8, TypeI32:
		return fmt.Sprintf("%d", int32(uint32(o.Const)))
	case TypeI64:
		return fmt.Sprintf("%d", int64(o.Const))
	case TypeF32:
		return fmt.Sprintf("%g", math.Float32frombits(uint32(o.Const)))
	case TypeF64:
		return fmt.Sprintf("%g", math.Float64frombits(o.Const))
	case TypeRef:
		return fmt.Sprintf("%d", types.Boxed(o.Const).Ref())
	default:
		return "<invalid>"
	}
}

func slot(s Slot) string {
	if s.Base != 0 {
		return fmt.Sprintf("%s[%d+%d]", s.Space, s.Base, s.Index)
	}
	return fmt.Sprintf("%s[%d]", s.Space, s.Index)
}

// shape renders the Shape an operation carries, nothing for the zero Shape.
func shape(o Operation) string {
	s := o.Shape
	switch s.Form {
	case FormSignature:
		return fmt.Sprintf(" callee type 0x%x", s.Type)
	case FormClosure:
		return fmt.Sprintf(" closure %d type 0x%x captures %d", s.Function, s.Type, s.Captures)
	case FormResume:
		if o.Const != 0 {
			return fmt.Sprintf(" resume %d tags 0x%x", s.Function, o.Const)
		}
		return fmt.Sprintf(" resume %d", s.Function)
	case FormSuspend:
		return fmt.Sprintf(" suspend tag %d", o.Const)
	case FormStruct:
		return fmt.Sprintf(" struct type 0x%x", s.Type)
	case FormMap:
		return fmt.Sprintf(" map key %s elem %s", s.Key, s.Elem)
	case FormArray:
		return fmt.Sprintf(" kind %s", s.Elem)
	default:
		return ""
	}
}

func definitions(function *Function, values []Value) string {
	names := make([]string, len(values))
	for i, v := range values {
		names[i] = fmt.Sprintf("v%d:%s", v, function.Type(v))
	}
	return strings.Join(names, ", ")
}

func stack(operands []Operand) []string {
	names := make([]string, len(operands))
	for i, o := range operands {
		names[i] = fmt.Sprintf("v%d", o.Value)
		if o.Owned {
			names[i] += " owned"
		}
	}
	return names
}

func locals(values []Local) []string {
	names := make([]string, len(values))
	for i, l := range values {
		names[i] = fmt.Sprintf("%d=v%d", l.Index, l.Value)
	}
	return names
}

func references(values []Value) []string {
	names := make([]string, len(values))
	for i, v := range values {
		names[i] = fmt.Sprintf("v%d", v)
	}
	return names
}
