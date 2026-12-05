package types

// Tag is a control tag. Identity is the pointer: tags with equal Type are
// distinct.
type Tag struct {
	Name string        // debug name, never read by the VM
	Type *FunctionType // params: values carried on suspend; returns: values delivered on resume
}

func (t *Tag) String() string {
	if t.Name == "" {
		return t.Type.String()
	}
	return t.Name + " " + t.Type.String()
}
