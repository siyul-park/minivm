package instr

// Handler defines a protected byte-IP range [Start, End) and Catch target.
// Depth is the number of frame slots kept at entry, the parameters and locals
// and the operands above them; handlers are ordered innermost first.
type Handler struct {
	Start int
	End   int
	Catch int
	Depth int
}
