package pass

// Analysis computes a result of type R for an IR unit of type U. Its address is
// its identity: declare one as a package variable.
type Analysis[U comparable, R any] struct {
	// Run computes the result. It may get other analyses of the unit.
	Run func(*Manager, U) R
	// CFG marks a result that the unit's blocks and the edges between them
	// decide alone. Such an analysis gets only others with the mark.
	CFG bool
}

// Preserved is the analyses a pass leaves valid. Each value includes the ones
// before it.
type Preserved uint8

// Pass transforms an IR unit of type U in place and reports what it preserved.
type Pass[U any] interface {
	Run(*Manager, U) (Preserved, error)
}

// The sets of analyses a pass can preserve.
const (
	// None is no analysis: the zero value.
	None Preserved = iota
	// CFG is the analyses marked CFG: the pass kept every block, its id, and
	// the edges between blocks.
	CFG
	// All is every analysis: the pass changed nothing.
	All
)
