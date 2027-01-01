// Package jit owns the native tier's runtime contract: what native code and
// the interpreter share while native code runs, and how native code reports
// back.
package jit

import (
	"unsafe"
)

// Context is the runtime state shared by native code and the interpreter.
// State leads the layout; the remaining fields are native exit state.
type Context struct {
	State
	exit uint64

	// Bases are all written by the interpreter before Enter; Heap and RC are
	// rewritten before every Resume too, since serving an exit can grow and
	// so relocate those two append-grown slices, never the others.
	Heap    uintptr
	Globals uintptr
	RC      uintptr
	Natives uintptr
	// Resumes is the base of the Cache's table of rewind entries, Rewinds
	// slots of rewind entry addresses: what native code enters each frame of a
	// suspended continuation's image through.
	Resumes uintptr
	Top     uintptr
	FB      uintptr
	// Bins is the base of the Bin table, Sizes entries per type index: the
	// default objects Go built ahead for native code to take.
	Bins uintptr
	// Upvals is the upvals base of the activation being entered, 0 for none:
	// the interpreter writes it before an OSR Enter and a native closure call
	// before its branch; only a prologue reads it.
	Upvals uintptr

	// Next is the address of the record the next native prologue fills,
	// &Records[depth]: native code keeps it in a register and moves it by
	// SizeofRecord, so a call never turns a depth into an address. It
	// assumes Context never moves while native code runs: it is Go-heap
	// allocated by NewContext and Go's collector does not move heap objects.
	// Level and SetLevel convert it to and from an activation count; Go never
	// reads it as one.
	Next uintptr
	// Edge is the address from which Next may not advance a call: the
	// address of Records[limit]. SetEdge converts a record count.
	Edge   uintptr
	Budget int64
	// Prompt is the address of the prompt the next native RESUME pushes,
	// &Prompts[n+1] with n prompts live: Prompts[0] is never one, so native
	// code reads the innermost prompt without testing for none, and takes
	// every tag while delivering none, so a search for a tag ends there.
	Prompt uintptr
	// Rewind is, while Go enters a Code's restore stub, one more than the
	// count of values Go delivered to the suspended body it resumes: the stub
	// zeroes it as it reads it and sets it again when it declines the image.
	Rewind uint64
	// Unwind is what a native suspension hands down the activations it
	// captures, written before its first check.
	Unwind  Unwind
	Results [Staged]uint64
	Records [256]Record
	// Prompts holds one more than Records: each live prompt but Prompts[0]
	// is a body's, whose root holds a record of its own, so a body at every
	// record fills the table.
	Prompts [257]Prompt
	// Free is how many places of Released native code may still fill with the
	// last reference to an object, whose release Go runs at the next exit; 0
	// makes every last release exit at its instruction.
	Free     uint64
	Released [Releases]uint64
}

// Unwind is a native suspension in flight: Prompt is the address of the
// jit.Prompt it suspends to, whose body's activation records end at
// Prompt.Next; Frames is how many activations it captures, the suspending
// one last; End is the address past the suspending activation's operand
// stack below the tag's params, the end of the image's slots; Params is
// the tag's param count, the values above End it delivers; and Prompts is
// how many prompts above Prompt it captures, the image's inner prompts.
type Unwind struct {
	Prompt  uintptr
	Frames  uint64
	End     uintptr
	Params  uint64
	Prompts uint64
}

// Prompt marks a continuation body a native RESUME, or Go (Push), runs:
// the body's own activation records end at Next, Cont is the boxed handle
// the prompt owns, Tags has bit t set for each tag t the RESUME's clauses
// take that native code delivers, and Takes for each tag t they take. A SUSPEND switches
// natively to the innermost prompt that takes its tag when that prompt
// delivers it, skipping the prompts above, which the image captures.
type Prompt struct {
	Next  uintptr
	Cont  uint64
	Tags  uint64
	Takes uint64
}

// Record identifies one native activation. Its prologue writes every field,
// so a caller stores nothing for a native call.
type Record struct {
	FB uintptr
	// SP is the caller's spill base at the call: the stack pointer the
	// activation found on entry, where its caller's spilled values live.
	SP uintptr
	// PC is the caller return address.
	PC uintptr
	// Entry is the rewind entry a resumption enters the activation at this
	// record through: the resumer, a native RESUME or Go, writes it for every
	// frame of the image before it enters the first, and each rewind entry
	// branches to the next record's. No prologue writes it; the Go entry
	// stub calls through it, Go writing zero for an entry at the body.
	Entry uintptr
}

// Bin is one size bin of a type's default objects built ahead of native
// code: Refs is the base of N boxed refs, each an object of count 1 that only native code
// may take, last first. Native code lowers N and takes Refs[N]; Go alone
// writes Refs and raises N, so native code never writes a Go pointer or a
// count. Len is the length of every array a bin of an array type holds,
// which native code compares with the length it is asked for; the bins of
// type t are Bins[t*Sizes : (t+1)*Sizes].
type Bin struct {
	Refs uintptr
	N    int64
	Len  int64
}

// Sizes is how many bins each type has: size c below the last holds
// arrays of length c, and the last holds arrays of one exact length at or
// past it. A struct type uses size 0.
const Sizes = 8

// Convention is how many values a native function passes or returns in
// registers; more travel through its VM frame. It is VM ABI policy shared by
// every backend: each compile.Machine picks which registers carry them.
const Convention = 2

// Staged is how many words Context.Results holds: the results of a call of
// the register convention, or the presence word and up to two element values
// of a walker step's exit.
const Staged = Convention + 1

// Releases is how many releases native code buffers in Context.Released.
const Releases = 64

// Offsets of the Context fields native code reads or writes around an exit.
const (
	OffsetStub     = unsafe.Offsetof(Context{}.stub)
	OffsetInts     = unsafe.Offsetof(Context{}.ints)
	OffsetExit     = unsafe.Offsetof(Context{}.exit)
	OffsetHeap     = unsafe.Offsetof(Context{}.Heap)
	OffsetGlobals  = unsafe.Offsetof(Context{}.Globals)
	OffsetRC       = unsafe.Offsetof(Context{}.RC)
	OffsetNatives  = unsafe.Offsetof(Context{}.Natives)
	OffsetResumes  = unsafe.Offsetof(Context{}.Resumes)
	OffsetTop      = unsafe.Offsetof(Context{}.Top)
	OffsetFB       = unsafe.Offsetof(Context{}.FB)
	OffsetBins     = unsafe.Offsetof(Context{}.Bins)
	OffsetUpvals   = unsafe.Offsetof(Context{}.Upvals)
	OffsetNext     = unsafe.Offsetof(Context{}.Next)
	OffsetEdge     = unsafe.Offsetof(Context{}.Edge)
	OffsetBudget   = unsafe.Offsetof(Context{}.Budget)
	OffsetPrompt   = unsafe.Offsetof(Context{}.Prompt)
	OffsetRewind   = unsafe.Offsetof(Context{}.Rewind)
	OffsetUnwind   = unsafe.Offsetof(Context{}.Unwind)
	OffsetFree     = unsafe.Offsetof(Context{}.Free)
	OffsetReleased = unsafe.Offsetof(Context{}.Released)
	OffsetResults  = unsafe.Offsetof(Context{}.Results)
	OffsetRecords  = unsafe.Offsetof(Context{}.Records)

	SizeofBin    = unsafe.Sizeof(Bin{})
	OffsetBinN   = unsafe.Offsetof(Bin{}.N)
	OffsetBinLen = unsafe.Offsetof(Bin{}.Len)

	SizeofRecord = unsafe.Sizeof(Record{})
	RecordFB     = unsafe.Offsetof(Record{}.FB)
	RecordSP     = unsafe.Offsetof(Record{}.SP)
	RecordPC     = unsafe.Offsetof(Record{}.PC)
	RecordEntry  = unsafe.Offsetof(Record{}.Entry)

	UnwindPrompt  = unsafe.Offsetof(Unwind{}.Prompt)
	UnwindFrames  = unsafe.Offsetof(Unwind{}.Frames)
	UnwindEnd     = unsafe.Offsetof(Unwind{}.End)
	UnwindParams  = unsafe.Offsetof(Unwind{}.Params)
	UnwindPrompts = unsafe.Offsetof(Unwind{}.Prompts)

	SizeofPrompt = unsafe.Sizeof(Prompt{})
	PromptNext   = unsafe.Offsetof(Prompt{}.Next)
	PromptCont   = unsafe.Offsetof(Prompt{}.Cont)
	PromptTags   = unsafe.Offsetof(Prompt{}.Tags)
	PromptTakes  = unsafe.Offsetof(Prompt{}.Takes)
)

// Rewinds is the size of the Cache's table of rewind entries, a power of two:
// an entry takes the slot its mark names modulo Rewinds, from any entry
// there, whose images then resume in stack code.
const Rewinds = 4096

// The trampoline addresses the Context through go_asm.h's State-relative
// offsets, so State must lead.
var _ [0]struct{} = [unsafe.Offsetof(Context{}.State)]struct{}{}

// Enter runs the native code at code until that activation returns or exits,
// and reports whether it exited, leaving it suspended for Resume; false means
// it returned.
func Enter(code uintptr, ctx *Context) (exited bool) {
	enter(code, &ctx.State)
	return ctx.exited != 0
}

// Resume continues the suspended activation and reports whether it exited
// again, leaving it suspended for another Resume; false means it returned.
func Resume(ctx *Context) (exited bool) {
	resume(&ctx.State)
	return ctx.exited != 0
}

// NewContext returns a context owning a native stack of size bytes.
func NewContext(size int) (*Context, error) {
	s, err := newState(size)
	if err != nil {
		return nil, err
	}
	c := &Context{State: s}
	c.Prompts[0].Takes = ^uint64(0)
	c.SetLevel(0)
	c.Truncate(0)
	return c, nil
}

// Level returns how many native activations are live: Next as a record count.
func (c *Context) Level() int {
	return int((c.Next - uintptr(unsafe.Pointer(&c.Records[0]))) / SizeofRecord)
}

// SetLevel sets Next to the record after n live activations.
func (c *Context) SetLevel(n int) {
	c.Next = uintptr(unsafe.Pointer(&c.Records[0])) + uintptr(n)*SizeofRecord
}

// Suspending returns the prompt the native suspension in flight suspends to
// (Unwind.Prompt), in place, the activation level of its body's root, and
// the index of the innermost live prompt among those above it, the image's
// inner prompts: the one a pad pops.
func (c *Context) Suspending() (p *Prompt, root, inner int) {
	first := uintptr(unsafe.Pointer(&c.Prompts[0]))
	k := (c.Unwind.Prompt - first) / SizeofPrompt
	p = &c.Prompts[k]
	return p, int((p.Next-uintptr(unsafe.Pointer(&c.Records[0])))/SizeofRecord) - 1, int((c.Prompt-first)/SizeofPrompt-k) - 2
}

// Push pushes the prompt of the body the next activation runs, entered from
// Go, as a native RESUME pushes its body's: the body's own records end at
// Next, cont is its handle, and tags and takes its Tags and Takes. It returns
// the prompt, in place, for Go to read Cont back from once the body returned
// or suspended to it, and Truncate at the body's level pops it. Each live
// prompt is a body's below that level, so Push panics only past the last
// record (Prompts).
func (c *Context) Push(cont, tags, takes uint64) *Prompt {
	p := &c.Prompts[(c.Prompt-uintptr(unsafe.Pointer(&c.Prompts[0])))/SizeofPrompt]
	*p = Prompt{Next: c.Next + SizeofRecord, Cont: cont, Tags: tags, Takes: takes}
	c.Prompt += SizeofPrompt
	return p
}

// Truncate drops every prompt whose body runs at activation level n or
// above, so the prompts left belong to the n activations below. With none
// dropped from a full table, Prompt stays one past its end.
func (c *Context) Truncate(n int) {
	limit := uintptr(unsafe.Pointer(&c.Records[0])) + uintptr(n)*SizeofRecord
	first := uintptr(unsafe.Pointer(&c.Prompts[0]))
	k := 1
	for k < len(c.Prompts) && first+uintptr(k)*SizeofPrompt < c.Prompt && c.Prompts[k].Next <= limit {
		k++
	}
	c.Prompt = first + uintptr(k)*SizeofPrompt
}

// SetEdge sets Edge so that native calls stop once n records are live.
func (c *Context) SetEdge(n int) {
	c.Edge = uintptr(unsafe.Pointer(&c.Records[0])) + uintptr(n)*SizeofRecord
}

// Exit reports the exit identifier native code last wrote before leaving;
// what it names is the code publisher's to say.
func (c *Context) Exit() uint64 {
	return c.exit
}

// Read returns the raw value named by v. An outer activation's spill base is
// the one its callee recorded, in the next record, because registers are
// clobbered across calls.
func (c *Context) Read(record int, v Value) uint64 {
	if record == c.Level()-1 {
		if v.Loc.Spilled {
			return c.Slot(v.Loc.Slot)
		}
		return c.Reg(v.Loc.Reg)
	}
	if !v.Loc.Spilled {
		panic("jit: an outer activation's value must be spilled")
	}
	return c.Word(c.Records[record+1].SP + uintptr(8*v.Loc.Slot))
}
