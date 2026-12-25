package debug

import (
	"errors"
	"slices"

	"github.com/siyul-park/minivm/interp"
)

// Debugger pauses an interpreter at breakpoints and single-step boundaries through its Hook.
type Debugger struct {
	mode        mode
	breakpoints []*Breakpoint // in ID order
	next        int           // the last ID given

	stop  *position // where the debugger paused, nil while running
	skip  *position // the instruction a resumed debugger steps over once
	depth int       // the frame depth Next and Finish compare with
}

// Stop identifies where a debugger paused: function, instruction pointer, and the breakpoint ID that fired (0 for a step).
type Stop struct {
	Func       int
	IP         int
	Breakpoint int
}

// Breakpoint pauses execution at an instruction pointer of a function while enabled and its condition holds.
type Breakpoint struct {
	ID      int
	Func    int
	IP      int
	Enabled bool
	Hits    uint64
	Cond    func(*interp.Interpreter) bool
}

type mode int

// position is a pause: where, and at which frame depth.
type position struct {
	Stop
	depth int
}

const (
	running mode = iota
	stepping
	nexting
	finishing
)

// ErrStopped is returned by Hook when execution pauses.
var ErrStopped = errors.New("debug stopped")

// New returns a debugger with no breakpoints that runs until the first one is hit.
func New() *Debugger {
	return &Debugger{}
}

// Hook is the interpreter instruction hook; it returns ErrStopped when the position pauses.
func (d *Debugger) Hook(i *interp.Interpreter) error {
	at := position{Stop: Stop{Func: i.Func(), IP: i.IP()}, depth: i.FP()}
	if s := d.skip; s != nil {
		d.skip = nil
		if s.Func == at.Func && s.IP == at.IP && s.depth == at.depth {
			return nil
		}
	}

	for _, bp := range d.breakpoints {
		if bp.Enabled && bp.Func == at.Func && bp.IP == at.IP && (bp.Cond == nil || bp.Cond(i)) {
			bp.Hits++
			at.Breakpoint = bp.ID
			return d.pause(at)
		}
	}

	switch d.mode {
	case stepping:
		return d.pause(at)
	case nexting:
		if at.depth <= d.depth {
			return d.pause(at)
		}
	case finishing:
		if at.depth < d.depth {
			return d.pause(at)
		}
	}
	return nil
}

// Stop returns the last pause position, or the zero Stop when not paused.
func (d *Debugger) Stop() Stop {
	if d.stop == nil {
		return Stop{}
	}
	return d.stop.Stop
}

// Reset clears the pause state and returns to continue mode; breakpoints remain.
func (d *Debugger) Reset() {
	*d = Debugger{breakpoints: d.breakpoints, next: d.next}
}

// Continue resumes until the next breakpoint.
func (d *Debugger) Continue() {
	d.resume(running)
}

// Step resumes until the next instruction.
func (d *Debugger) Step() {
	d.resume(stepping)
}

// Next resumes until the next instruction at the current call depth or shallower, stepping over calls.
func (d *Debugger) Next() {
	d.resume(nexting)
}

// Finish resumes until the current function returns.
func (d *Debugger) Finish() {
	d.resume(finishing)
}

// Break adds an unconditional breakpoint and returns its ID.
func (d *Debugger) Break(fn, ip int) int {
	return d.BreakIf(fn, ip, nil)
}

// BreakIf adds a breakpoint that pauses only when cond reports true, and returns its ID.
func (d *Debugger) BreakIf(fn, ip int, cond func(*interp.Interpreter) bool) int {
	d.next++
	d.breakpoints = append(d.breakpoints, &Breakpoint{ID: d.next, Func: fn, IP: ip, Enabled: true, Cond: cond})
	return d.next
}

// Clear removes the breakpoint id and reports whether it existed.
func (d *Debugger) Clear(id int) bool {
	n := d.index(id)
	if n < 0 {
		return false
	}
	// Hook may be walking the slice: a condition can clear a breakpoint.
	d.breakpoints = slices.Delete(slices.Clone(d.breakpoints), n, n+1)
	return true
}

// Enable sets whether the breakpoint id can fire and reports whether it exists.
func (d *Debugger) Enable(id int, enabled bool) bool {
	n := d.index(id)
	if n < 0 {
		return false
	}
	d.breakpoints[n].Enabled = enabled
	return true
}

// Breakpoints returns a snapshot of all breakpoints ordered by ID.
func (d *Debugger) Breakpoints() []Breakpoint {
	out := make([]Breakpoint, len(d.breakpoints))
	for n, bp := range d.breakpoints {
		out[n] = *bp
	}
	return out
}

func (d *Debugger) index(id int) int {
	return slices.IndexFunc(d.breakpoints, func(bp *Breakpoint) bool { return bp.ID == id })
}

func (d *Debugger) pause(at position) error {
	d.stop = &at
	d.mode = running
	return ErrStopped
}

// resume leaves the stop in mode m. The depth Next and Finish compare with is
// the stop's, or the module frame's before the first stop.
func (d *Debugger) resume(m mode) {
	d.mode = m
	if d.stop == nil {
		d.depth = max(d.depth, 1)
		return
	}
	d.depth = d.stop.depth
	d.skip, d.stop = d.stop, nil
}
