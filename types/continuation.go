package types

// ContinuationType is the type of one-shot continuations over Func.
type ContinuationType struct {
	Func *FunctionType
}

var _ Type = (*ContinuationType)(nil)

// NewContinuationType returns the continuation type over fn.
func NewContinuationType(fn *FunctionType) *ContinuationType {
	return &ContinuationType{Func: fn}
}

func (t *ContinuationType) Kind() Kind {
	return KindRef
}

func (t *ContinuationType) Cast(other Type) bool {
	return t.Equals(other)
}

func (t *ContinuationType) Equals(other Type) bool {
	if t == other {
		return true
	}
	o, ok := other.(*ContinuationType)
	if !ok {
		return false
	}
	return t.Func.Equals(o.Func)
}

func (t *ContinuationType) String() string {
	return "cont[" + t.Func.String() + "]"
}
