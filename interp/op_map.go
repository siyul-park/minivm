package interp

import (
	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

// mapNewDefault is a new empty map of typ sized for capacity entries.
//
//op:map.new_default
func mapNewDefault(i *Interpreter, typ *types.MapType, n int32) (types.Value, error) {
	if n < 0 {
		return nil, ErrIndexOutOfRange
	}
	return types.NewMap(&i.heap, typ, int(n)), nil
}

//op:map.len
func mapLen(m *types.Map) int32 {
	return int32(m.Len())
}

//op:map.len
func mapLenHost(m *HostMap) int32 {
	return int32(m.Len())
}

//op:map.get
func mapGet(i *Interpreter, m *types.Map, key types.Boxed) (types.Boxed, error) {
	val, _, err := mapLookup(i, m, key)
	return val, err
}

//op:map.get
func mapGetHost(i *Interpreter, m *HostMap, key types.Boxed) (types.Boxed, error) {
	val, _, err := mapLookupHost(i, m, key)
	return val, err
}

//op:map.lookup
func mapLookup(i *Interpreter, m *types.Map, key types.Boxed) (types.Boxed, bool, error) {
	if !m.Accepts(key) {
		return 0, false, ErrTypeMismatch
	}
	val, ok := m.Load(key)
	if !ok {
		val = m.Zero
	}
	i.heap.Retain(val)
	return val, ok, nil
}

//op:map.lookup
func mapLookupHost(i *Interpreter, m *HostMap, key types.Boxed) (types.Boxed, bool, error) {
	val, ok, err := m.Load(i, key)
	if err == nil && !ok {
		val = types.Zero(m.typ.ElemKind)
	}
	return val, ok, err
}

//op:map.set
func mapSet(m *types.Map, key, val types.Boxed) error {
	if !m.Accepts(key) {
		return ErrTypeMismatch
	}
	m.Store(key, val)
	return nil
}

//op:map.set
func mapSetHost(i *Interpreter, m *HostMap, key, val types.Boxed) error {
	return m.Store(i, key, val)
}

//op:map.delete
func mapDelete(m *types.Map, key types.Boxed) error {
	if !m.Accepts(key) {
		return ErrTypeMismatch
	}
	m.Delete(key)
	return nil
}

//op:map.delete
func mapDeleteHost(i *Interpreter, m *HostMap, key types.Boxed) error {
	return m.Delete(i, key)
}

//op:map.clear
func mapClear(m *types.Map) {
	m.Clear()
}

//op:map.clear
func mapClearHost(m *HostMap) {
	m.Clear()
}

//op:map.new
func stackMapNew(c *stackCompiler) func(*Interpreter) {
	idx := instr.ParseU16(c.code, c.ip+1)
	c.ip += 3
	if idx >= len(c.types) {
		return trapSegfault
	}
	typ, ok := c.types[idx].(*types.MapType)
	if !ok {
		return trapMismatch
	}
	return func(i *Interpreter) {
		size := i.length(2)
		m := types.NewMap(&i.heap, typ, size)
		args := i.stack[i.sp-1-size*2 : i.sp-1]
		for j := 0; j < size; j++ {
			if !m.Accepts(args[j*2]) {
				panic(ErrTypeMismatch)
			}
		}
		for j := 0; j < size; j++ {
			m.Store(args[j*2], args[j*2+1])
		}
		i.yield(size*2+1, i.heap.Add(m))
		i.fr.ip += 3
	}
}

//op:map.iter
func stackMapIter(c *stackCompiler) func(*Interpreter) {
	return c.iter()
}
