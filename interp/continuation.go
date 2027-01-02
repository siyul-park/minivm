package interp

import (
	"slices"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/types"
)

// Continuation is a one-shot resumable computation of type Typ. cont.new
// builds one over a guest callee; NewContinuation builds one whose body is
// Fn. Fn runs until it suspends with tag (results holds the tag's params) or
// returns (tag == nil, results holds its returns).
//
// Fn has HostFunction.Fn's shape and contract: it writes results[:n] and
// returns n, and it MUST NOT keep either slice. params are borrowed for the
// call: the first resume passes the function type's params, a later one the
// values the previous tag delivers, with which Fn runs on rather than returning
// them as a HostFunction's suspension does. A non-nil error, a panic, or a
// count of values the type or tag does not take ends the continuation.
//
// A built-in walker (map.iter, array.iter, string.iter) keeps its state in a
// cursor, and a resume with a clause that takes its tag steps the cursor in
// place without calling Fn. Fn is the walker's view for every other resume, so
// a host that replaces it does not change the in-place step.
type Continuation struct {
	Typ *types.FunctionType
	Fn  func(i *Interpreter, params, results []types.Boxed) (n int, tag *types.Tag, err error)

	// held is the heap ref the body depends on: a fresh guest continuation's
	// callee until its first resume moves the reference to the frame, the
	// host callee cont.new made the body of, or the container a built-in
	// walker reads. It is zero for a host body, and for the module body Run
	// hands a Scheduler.
	held int
	// tag is the tag of the latest suspension Go made, whose returns a resume
	// delivers; a built-in walker's is set when it is made. mark is 1 + the
	// bit (transform.Deliverable) of the tag of a native suspension, which
	// native code records instead, since it writes no Go pointer; Go's
	// suspension clears it. label reads the two.
	tag  *types.Tag
	mark uint64
	// cursor is the state of a built-in walker, nil for any other body.
	cursor *cursor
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
// bytes and each offset is relative to its end. site names that RESUME,
// addr<<32 | the ip past it, in a clause native code captured
// (engine.prepare), and is zero in a stack-code one: native code reuses a
// prompt's clause only under the same site.
type clause struct {
	tags    []int
	offsets []int
	width   int
	site    int
}

// cursor is the position of a built-in walker over the container at addr. Its
// next is the only step: the walker's Fn and the in-place step of resume both
// run it, so the cursor, not Fn, is the walker's state. host marks a walker
// over a live HostArray, which never steps in place: its Element and Len are
// host code, which re-enters the VM only while i.hosts is above zero, and only
// the generic call raises it.
type cursor struct {
	family family
	pair   bool
	host   bool
	addr   int
	pos    int
	m      types.MapIterator
	s      types.StringIterator
}

// family is the kind of container a walker reads and the value it delivers.
type family uint8

const (
	fresh state = iota
	suspended
	running
	consumed
)

const (
	walkMap family = iota
	walkArray
	walkRune
	walkString
)

var (
	_ types.Value     = (*Continuation)(nil)
	_ types.Traceable = (*Continuation)(nil)
)

// walked is the type of a built-in walker: a continuation that takes and
// returns nothing and suspends once per element.
var walked = &types.FunctionType{}

// NewContinuation builds a continuation of type typ whose body is fn, which
// follows the Continuation.Fn contract. fn MUST NOT be nil: NewContinuation
// panics on a nil body. A continuation made here holds no callee, so Copy
// refuses it.
func NewContinuation(typ *types.FunctionType, fn func(i *Interpreter, params, results []types.Boxed) (n int, tag *types.Tag, err error)) *Continuation {
	if fn == nil {
		panic("interp: nil continuation body")
	}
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
	dst = c.words(dst)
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

// over returns a fresh continuation over callee, which it retains. A host callee
// becomes a body that runs it once; a resume after it suspends returns the
// values it delivers, the tag's returns, as the call's own, as a suspended host
// call at a CALL does.
func over(i *Interpreter, callee types.Boxed) *Continuation {
	c := &Continuation{held: callee.Ref()}
	v := i.heap.At(c.held)
	if c.Typ = signature(v); c.Typ == nil {
		panic(ErrTypeMismatch)
	}
	if fn, ok := v.(*HostFunction); ok {
		called := false
		c.Fn = func(i *Interpreter, params, results []types.Boxed) (int, *types.Tag, error) {
			if !called {
				called = true
				n, tag, err := fn.Fn(i, params, results)
				if err == nil && tag != nil && !slices.EqualFunc(tag.Type.Returns, fn.Typ.Returns, types.Type.Equals) {
					i.drop(reported(results, n))
					return 0, nil, ErrTypeMismatch
				}
				return n, tag, err
			}
			for k, param := range params {
				i.heap.Retain(param)
				results[k] = param
			}
			return len(params), nil, nil
		}
	}
	i.heap.Retain(callee)
	return c
}

// words appends the references the stack image holds. A stack frame owns every
// one of its words; a register frame those its node says it does, and the words
// stack code holds above them.
func (c *Continuation) words(dst []types.Ref) []types.Ref {
	add := func(words []types.Boxed) {
		for _, v := range words {
			if v.Kind() == types.KindRef {
				dst = append(dst, types.Ref(v.Ref()))
			}
		}
	}
	at := 0
	for idx, f := range c.frames {
		end := len(c.stack)
		if idx+1 < len(c.frames) {
			end = c.frames[idx+1].bp
		}
		add(c.stack[at:f.bp])
		region := c.stack[f.bp:end]
		at = end
		u := f.fn
		if f.phase == stacked {
			add(region)
			continue
		}
		for _, s := range u.refs {
			if s >= maxParams || f.kept&(1<<s) == 0 {
				add(region[s : s+1])
			}
		}
		low := int(f.at.low)
		for j, o := range u.operands(f.at)[:low] {
			if o.owned() {
				add(region[u.slots+j : u.slots+j+1])
			}
		}
		add(region[u.slots+low:])
	}
	add(c.stack[at:])
	return dst
}

// consume ends c, releasing the reference its body held.
func (c *Continuation) consume(heap *types.Heap) {
	c.state = consumed
	if ref := c.held; ref > 0 {
		c.held = 0
		heap.Dec(ref)
	}
}

// anchor makes the frame at of the image own its function's reference. A
// continuation whose tail call suspended left the image no frame there.
func (c *Continuation) anchor(heap *types.Heap, at int) {
	if at < len(c.frames) && c.frames[at].ref > 0 && !c.frames[at].release {
		heap.Inc(c.frames[at].ref, 1)
		c.frames[at].release = true
	}
}

// fits reports that a resume of c takes takes values and, when its body
// returns, gives gives of them. A walker returns none.
func (c *Continuation) fits(tags []*types.Tag, throw bool, takes, gives int) bool {
	return c.arity(tags, throw) == takes && (c.cursor != nil || c.Typ == nil || len(c.Typ.Returns) == gives)
}

// arity is the number of values a resume of c, fresh or suspended, takes: the
// exception a throw raises, the params of a body not yet started, else what the
// tag it suspended with returns.
func (c *Continuation) arity(tags []*types.Tag, throw bool) int {
	if throw {
		return 1
	}
	return len(c.takes(tags))
}

// takes are the types of the values a resume of c that does not throw delivers.
func (c *Continuation) takes(tags []*types.Tag) []types.Type {
	if c.state == fresh {
		return c.Typ.Params
	}
	return c.label(tags).Type.Returns
}

// runs reports whether a resume of c, a throw when throw, runs code: a throw at
// a fresh continuation, a host body, or a bare one ends it without running.
func (c *Continuation) runs(throw bool) bool {
	return !throw || c.Fn == nil && c.state != fresh && !c.bare()
}

// bare reports whether c is a host function's suspension at Invoke's prompt,
// which left no frames: the values a resume delivers are the call's returns.
func (c *Continuation) bare() bool {
	return c.Fn == nil && c.state == suspended && len(c.frames) == 0
}

// move moves c's image, with the reference its body holds, to next, and
// leaves c consumed to its other holders.
func (c *Continuation) move(next *Continuation) {
	*next = Continuation{Typ: c.Typ, Fn: c.Fn, held: c.held, tag: c.tag, mark: c.mark, cursor: c.cursor, frames: c.frames, stack: c.stack, prompts: c.prompts, state: c.state}
	c.frames, c.stack, c.prompts, c.held, c.state = nil, nil, nil, 0, consumed
}

// steps reports whether c, whose handle is addr, is a built-in walker that
// steps in place (Interpreter.advance): not running or consumed, with no
// reference but its resumer's, and not over a live host array.
func (c *Continuation) steps(heap *types.Heap, addr int) bool {
	return c.cursor != nil && !c.cursor.host && (c.state == fresh || c.state == suspended) && heap.Count(addr) == 1
}

// label returns the tag of c's latest suspension: the program tag of tags
// native code recorded in mark, or tag.
func (c *Continuation) label(tags []*types.Tag) *types.Tag {
	if c.mark != 0 {
		return tags[c.mark-1]
	}
	return c.tag
}

// newClause decodes the clause of the RESUME or RESUME_THROW at ip of code.
func newClause(code []byte, ip int) *clause {
	inst := instr.Instruction(code[ip:])
	operands := inst.Operands()
	cl := &clause{width: inst.Width()}
	for _, tag := range operands[1 : 1+operands[0]] {
		cl.tags = append(cl.tags, int(tag))
	}
	for _, target := range instr.Targets(code, ip) {
		cl.offsets = append(cl.offsets, target-ip-cl.width)
	}
	return cl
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

// next appends the values of the walker's next element to results and reports
// whether there was one; at the end of the walk it appends nothing. A key or
// element reference is retained for the receiver, and a wide i64 key is a fresh
// cell.
func (cur *cursor) next(i *Interpreter, results []types.Boxed) ([]types.Boxed, bool) {
	switch cur.family {
	case walkMap:
		if !cur.m.Next() {
			return results, false
		}
		key, wide := cur.m.Current()
		if wide {
			key = i.boxI64(int64(i.heap.At(key.Ref()).(types.I64)))
		} else {
			i.heap.Retain(key)
		}
		results = append(results, key)
		if cur.pair {
			value := cur.m.Value()
			i.heap.Retain(value)
			results = append(results, value)
		}
	case walkArray:
		if cur.pos >= length(i.heap.At(cur.addr)) {
			return results, false
		}
		elem, err := element(i, i.heap.At(cur.addr), cur.pos)
		if err != nil {
			panic(err)
		}
		if cur.pair {
			results = append(results, types.BoxI32(int32(cur.pos)))
		}
		cur.pos++
		results = append(results, elem)
	case walkRune:
		if !cur.s.Next() {
			return results, false
		}
		results = append(results, types.BoxI32(cur.s.Current()))
	default:
		if !cur.s.Next() {
			return results, false
		}
		results = append(results, types.BoxRef(i.heap.Add(types.String(string(cur.s.Current())))))
	}
	return results, true
}
