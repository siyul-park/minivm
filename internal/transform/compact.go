package transform

import (
	"reflect"
	"slices"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/pass"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"
)

// CompactPass removes unused and duplicate constants and types.
type CompactPass struct{}

var _ pass.Pass[*program.Program] = (*CompactPass)(nil)

// NewCompactPass returns the pass.
func NewCompactPass() *CompactPass {
	return &CompactPass{}
}

// Run compacts a program's constant and type pools.
func (p *CompactPass) Run(_ *pass.AnalysisManager, prog *program.Program) (pass.Preserved, error) {
	codes := [][]byte{prog.Code}
	for _, v := range prog.Values() {
		if function, ok := v.(*types.Function); ok {
			codes = append(codes, function.Code)
		}
	}

	constants, typs := prog.Constants, prog.Types
	constUsed := make([]bool, len(constants))
	typeUsed := make([]bool, len(typs))
	scan(codes, func(inst instr.Instruction, index int, space instr.Space) {
		if space == instr.SpaceConst {
			constUsed[inst.Operand(index)] = true
		} else {
			typeUsed[inst.Operand(index)] = true
		}
	})

	// An imported or exported constant slot is named for linking, so it is used.
	for _, sym := range slices.Concat(prog.Imports, prog.Exports) {
		if sym.Space == instr.SpaceConst {
			constUsed[sym.Index] = true
		}
	}

	constIndex, constSize := compactValues(constants, constUsed)
	typeIndex, typeSize := compactTypes(typs, typeUsed)
	for i, v := range constIndex {
		if v >= 0 {
			constants[v] = constants[i]
		}
	}
	for i, v := range typeIndex {
		if v >= 0 {
			typs[v] = typs[i]
		}
	}

	scan(codes, func(inst instr.Instruction, index int, space instr.Space) {
		if space == instr.SpaceConst {
			inst.SetOperand(index, uint64(constIndex[inst.Operand(index)]))
		} else {
			inst.SetOperand(index, uint64(typeIndex[inst.Operand(index)]))
		}
	})

	for _, symbols := range [][]program.Symbol{prog.Imports, prog.Exports} {
		for i, sym := range symbols {
			if sym.Space == instr.SpaceConst {
				symbols[i].Index = constIndex[sym.Index]
			}
		}
	}
	// A boundary is the number of compacted slots the slots before it became.
	if len(prog.Origins) > 0 {
		boundary := make([]int, len(constIndex)+1)
		for i, v := range constIndex {
			boundary[i+1] = max(boundary[i], v+1)
		}
		for i, origin := range prog.Origins {
			prog.Origins[i].Constants = boundary[min(origin.Constants, len(constIndex))]
		}
	}

	unchanged := len(constants) == constSize && len(typs) == typeSize
	prog.Constants, prog.Types = constants[:constSize], typs[:typeSize]
	if constSize == 0 {
		prog.Constants = nil
	}
	if typeSize == 0 {
		prog.Types = nil
	}
	if unchanged {
		return pass.All, nil
	}
	return pass.None, nil
}

// scan calls visit for every constant or type operand of codes with its index
// space and operand index.
func scan(codes [][]byte, visit func(inst instr.Instruction, index int, space instr.Space)) {
	for _, code := range codes {
		instr.ForEach(code, func(_ int, inst instr.Instruction) bool {
			for index, space := range inst.Spaces() {
				if space == instr.SpaceConst || space == instr.SpaceType {
					visit(inst, index, space)
				}
			}
			return true
		})
	}
}

func compactValues(items []types.Value, used []bool) ([]int, int) {
	index := make([]int, len(items))
	seen := make(map[types.Value]int, len(items))
	size := 0
	for i, v := range items {
		index[i] = -1
		if !used[i] {
			continue
		}
		if valueType := reflect.TypeOf(v); valueType != nil && !valueType.Comparable() {
			index[i] = size
			size++
			continue
		}
		if j, ok := seen[v]; ok {
			index[i] = j
			continue
		}
		seen[v] = size
		index[i] = size
		size++
	}
	return index, size
}

func compactTypes(items []types.Type, used []bool) ([]int, int) {
	index := make([]int, len(items))
	seen := make(map[string]int, len(items))
	size := 0
	for i, t := range items {
		index[i] = -1
		if !used[i] {
			continue
		}
		key := t.String()
		if j, ok := seen[key]; ok {
			index[i] = j
			continue
		}
		seen[key] = size
		index[i] = size
		size++
	}
	return index, size
}
