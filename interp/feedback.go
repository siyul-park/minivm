package interp

import (
	"maps"
	"slices"
	"sync/atomic"

	"github.com/siyul-park/minivm/internal/jit"
	"github.com/siyul-park/minivm/internal/transform"
)

// feedback is one interpreter's use of the shared profiles.
type feedback struct {
	table *profiles
	// view is the snapshot of table a Submit hands out, rebuilt once table's
	// version moves past seen.
	view transform.Profiles
	seen uint64
	// last is the most recent callee see recorded, with its type, and the
	// site it saw it at. Seeing it there again changes nothing: a site only
	// moves toward mixed, which holds every callee it held, so see stops at
	// a repeat before it reads the shared profile.
	last struct {
		addr, ip int
		callee   transform.Callee
	}
}

// profiles is what running code observed, per address, shared by every
// native of a shared runtime: its dynamic CALL sites' observed callees (see)
// and its refuted guard sites (record). An entry is never mutated once
// installed; a change replaces it with the next generation, so a snapshot of
// the table is a consistent view.
type profiles struct {
	entries []atomic.Pointer[transform.Profile]
	// version counts the replacements of entries.
	version atomic.Uint64
}

// stale reports whether the generation of any profile in deps moved.
func (f *feedback) stale(deps []jit.Dep) bool {
	return slices.ContainsFunc(deps, func(d jit.Dep) bool {
		return d.Address < len(f.table.entries) && f.current(d.Address).Generation != d.Generation
	})
}

// see records the callee seen at the current dynamic CALL: i.fr's own
// address and ip (the CALL's own, per call's doc). A synthetic caller or one
// past construction (bound dynamically) is skipped. The transition is unset ->
// callee -> mixed (the zero Function) once a second, different callee is seen;
// it never moves back, and a mixed site keeps its signature until a callee of
// another one is seen. Only a transition revises the profile.
func (f *feedback) see(i *Interpreter, callee transform.Callee) {
	addr, ip := i.fr.fn.addr, i.fr.ip
	if addr == synthetic || addr >= len(f.table.entries) {
		return
	}
	if callee.Function != 0 {
		callee.Type = i.function(callee.Function).Typ
	}
	if f.last.addr == addr && f.last.ip == ip && f.last.callee == callee {
		return
	}
	f.last.addr, f.last.ip, f.last.callee = addr, ip, callee
	for {
		old := f.table.entries[addr].Load()
		var site transform.Callee
		var seen bool
		if old != nil {
			site, seen = old.Callees[ip]
		}
		next := callee
		switch {
		case !seen:
		case site == callee:
			return
		case site.Type != nil && !site.Type.Equals(callee.Type):
			next = transform.Callee{}
		default:
			next = transform.Callee{Type: site.Type}
		}
		if seen && next == site {
			return
		}
		p := revision(old)
		p.Callees[ip] = next
		if f.table.replace(addr, old, p) {
			return
		}
	}
}

// record notes exit's site, a deopt that refuted a speculation, so the next compile of its
// function translates the site generic (transform.Profile.Refuted). The
// site belongs to the function of the exit's frame, which is a member of the
// code that took the exit when it is not the code's root.
func (f *feedback) record(exit *jit.Exit) {
	addr, ip := exit.Frame.Address, exit.Frame.IP
	if addr >= len(f.table.entries) {
		return
	}
	for {
		old := f.table.entries[addr].Load()
		if old != nil && old.Refuted[ip] {
			return
		}
		p := revision(old)
		p.Refuted[ip] = true
		if f.table.replace(addr, old, p) {
			return
		}
	}
}

// generation is addr's current profile generation.
func (f *feedback) generation(addr int) uint64 {
	return f.current(addr).Generation
}

// current is addr's current profile, the zero one when none was
// recorded.
func (f *feedback) current(addr int) transform.Profile {
	if p := f.table.entries[addr].Load(); p != nil {
		return *p
	}
	return transform.Profile{}
}

// snapshot is the profile table a compile reads. It is never mutated after
// it is handed out: a revision replaces the entry it came from, not the
// snapshot.
func (f *feedback) snapshot() transform.Profiles {
	if version := f.table.version.Load(); f.view == nil || version != f.seen {
		f.view = make(transform.Profiles, len(f.table.entries))
		for addr := range f.table.entries {
			f.view[addr] = f.table.entries[addr].Load()
		}
		f.seen = version
	}
	return f.view
}

// revision is a copy of old, a profile or nil for the zero one, at the next
// generation, for the caller to change before it replaces old.
func revision(old *transform.Profile) *transform.Profile {
	var from transform.Profile
	if old != nil {
		from = *old
	}
	p := &transform.Profile{Callees: maps.Clone(from.Callees), Refuted: maps.Clone(from.Refuted), Generation: from.Generation + 1}
	if p.Callees == nil {
		p.Callees = map[int]transform.Callee{}
	}
	if p.Refuted == nil {
		p.Refuted = map[int]bool{}
	}
	return p
}

// replace installs p as addr's profile and reports whether old was still
// current.
func (t *profiles) replace(addr int, old, p *transform.Profile) bool {
	if !t.entries[addr].CompareAndSwap(old, p) {
		return false
	}
	t.version.Add(1)
	return true
}
