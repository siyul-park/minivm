package instr

import (
	"fmt"
	"math"
	"slices"
)

// Handler defines a protected byte-IP range [Start, End) and Catch target.
// Depth is the number of frame slots kept at entry, the parameters and locals
// and the operands above them; handlers are ordered innermost first.
type Handler struct {
	Start int
	End   int
	Catch int
	Depth int
}

// ParseHandler parses the "start=N end=N catch=N depth=N" form Handler.String
// writes.
func ParseHandler(s string) (Handler, error) {
	v, err := parseFields(s, "start", "end", "catch", "depth")
	if err != nil {
		return Handler{}, err
	}
	if slices.Max(v) > math.MaxInt32 {
		return Handler{}, fmt.Errorf("handler %q is out of range", s)
	}
	return Handler{Start: int(v[0]), End: int(v[1]), Catch: int(v[2]), Depth: int(v[3])}, nil
}

func (h Handler) String() string {
	return fmt.Sprintf("start=%d end=%d catch=%d depth=%d", h.Start, h.End, h.Catch, h.Depth)
}
