package interp

import (
	"github.com/siyul-park/minivm/types"
)

// Continuation is a one-shot resumable computation of type Typ. cont.new
// builds one over a guest callee; NewContinuation builds one whose body is
// Fn. Fn runs until it suspends with tag (results holds the tag's params) or
// returns (tag == nil, results holds its returns).
//
// Fn MUST append its values to results, the VM scratch it receives with
// length zero, and return the grown slice; it MUST NOT keep either slice.
// params are borrowed for the call: the first resume passes the function
// type's params, a later one the values the previous tag delivers. A returned
// value carries one owned reference per KindRef word, as a HostFunction result
// does. A non-nil error, a panic, or a count of values the type or tag does not
// take ends the continuation.
type Continuation struct {
	Typ *types.FunctionType
	Fn  func(i *Interpreter, params, results []types.Boxed) ([]types.Boxed, *types.Tag, error)

	// held is the heap ref the body depends on: a fresh guest continuation's
	// callee until its first resume moves the reference to the frame, the
	// host callee cont.new made the body of, or the container a built-in
	// walker reads.
	held int
	// tag is the tag of the latest suspension, whose returns a resume delivers.
	tag *types.Tag
	// frames, stack, and prompts are the image of a suspended guest body:
	// frame bp and prompt fp and sp are relative to the stack image's start.
	frames  []frame
	stack   []types.Boxed
	prompts []prompt
	state   state
}

type state uint8

// prompt marks a running continuation: its resumer is the frame below fp,
// its frames start at fp and its stack at sp, and it owns one reference to
// cont. A body running in Fn has no frames, so its prompt's fp is the frame
// count while it runs or stays suspended under an outer prompt. clause is the
// RESUME that runs it, nil for the host root of Interpreter.Resume, which takes
// every tag.
type prompt struct {
	fp, sp int
	cont   int
	clause *clause
}

// clause is the tag-to-offset table of one RESUME. width is the instruction's
// bytes and each offset is relative to its end.
type clause struct {
	tags    []int
	offsets []int
	width   int
}

const (
	fresh state = iota
	suspended
	running
	consumed
)

var (
	_ types.Value     = (*Continuation)(nil)
	_ types.Traceable = (*Continuation)(nil)
)

// walked is the type of a built-in walker: a continuation that takes and
// returns nothing and suspends once per element.
var walked = &types.FunctionType{}

// NewContinuation builds a continuation of type typ whose body is fn, which
// follows the Continuation.Fn contract.
func NewContinuation(typ *types.FunctionType, fn func(i *Interpreter, params, results []types.Boxed) ([]types.Boxed, *types.Tag, error)) *Continuation {
	return &Continuation{Typ: typ, Fn: fn}
}

// Kind returns the value kind.
func (c *Continuation) Kind() types.Kind {
	return types.KindRef
}

// Type returns the value type.
func (c *Continuation) Type() types.Type {
	if c.Typ == nil {
		return types.NewContinuationType(&types.FunctionType{})
	}
	return types.NewContinuationType(c.Typ)
}

// Refs reports the references the continuation owns while it is not running:
// its callee or container, its stack image, the callee of each captured frame
// that owns it, and each captured inner continuation.
func (c *Continuation) Refs(dst []types.Ref) []types.Ref {
	if c.held > 0 {
		dst = append(dst, types.Ref(c.held))
	}
	for _, v := range c.stack {
		if v.Kind() == types.KindRef {
			dst = append(dst, types.Ref(v.Ref()))
		}
	}
	for _, f := range c.frames {
		if f.release {
			dst = append(dst, types.Ref(f.ref))
		}
	}
	for _, p := range c.prompts {
		dst = append(dst, types.Ref(p.cont))
	}
	return dst
}

// String returns the textual representation.
func (c *Continuation) String() string {
	return "continuation"
}

// consume ends c, releasing the reference its body held.
func (c *Continuation) consume(heap *types.Heap) {
	c.state = consumed
	if c.held > 0 {
		heap.Dec(c.held)
		c.held = 0
	}
}

// find returns the clause of tag, or -1.
func (cl *clause) find(i *Interpreter, tag *types.Tag) int {
	for idx, t := range cl.tags {
		if i.tags[t] == tag {
			return idx
		}
	}
	return -1
}
