package faults

import (
	"fmt"
	"slices"
	"time"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// Unheard: a source is silent once nobody heard it for so long. One question lost, or the seconds until the plugin's
// process is there after a start, is no silence. (The contract has no span for it: freshness is the host's.)
const Unheard = 10 * time.Second

// Kind is the kind of this package's events in her semantic world, and what each is of (Event.ID).
const (
	Kind     = "car_fault"
	OfReport = "report" // Var the system, Value what it means for the drive, Over or "" (forgotten), Ref the gravest code
	OfDrive  = "drive"  // Value On or Over
	On       = "under_way"
	Over     = "over"
)

// Kept is an open report, or one cleared on this drive, as her world keeps it.
type Kept struct {
	System, Drive string // Drive Over: cleared, and not back on this drive
	Code, Origin  string
	Silent        bool
}

// Values of a report's variable: what it means for the drive, and that it is over.
func Values() []string { return append(slices.Clone(drives), Over) }

// report is a system's: open, cleared on this drive, or neither (seen, not yet counted).
type report struct {
	open, cleared, silent bool
	drive, code, origin   string
	title                 string    // of its gravest code, as last heard; not kept over a start
	since                 time.Time // reported without a break since (not open yet)
	rose                  time.Time // graver than open.drive since
	absent                time.Time // heard, and not reported since
	unheard               time.Time // not heard since
}

// World makes the contract's atoms of the plugin's state. One caller at a time.
type World struct {
	c     *Contract
	keep  func(sw.Event) // her semantic world's Apply
	all   map[string]*report
	drive string
}

// New continues from what her world keeps: the reports and whether a drive is under way ("" never heard).
func New(c *Contract, kept []Kept, drive string, keep func(sw.Event)) *World {
	w := &World{c: c, keep: keep, all: map[string]*report{}, drive: drive}
	for _, k := range kept {
		if slices.Contains(c.Family, k.System) { // else of another contract's family: her rules do not have it either
			w.all[k.System] = &report{open: k.Drive != Over, cleared: k.Drive == Over, drive: k.Drive, code: k.Code, origin: k.Origin, silent: k.Silent}
		}
	}
	return w
}

// Open: the systems with an open report, in the contract's order.
func (w *World) Open() (out []string) {
	for _, s := range w.c.Family {
		if r := w.all[s]; r != nil && r.open {
			out = append(out, s)
		}
	}
	return out
}

// Of: the gravest code of a system's report and its title ("" not known here), also of the one just cleared.
func (w *World) Of(system string) (code, title string) {
	if r := w.all[system]; r != nil {
		return r.code, r.title
	}
	return "", ""
}

// Drive: how the car stands now. True once when a new drive begins: it leaves where it was parked. Not known is no
// news, and a start of her process while it is driven is no new drive.
func (w *World) Drive(parked, known bool, now time.Time) bool {
	if !known || parked == (w.drive != On) && w.drive != "" {
		return false
	}
	w.drive = On
	if parked {
		w.drive = Over
	}
	w.event(sw.Event{ID: OfDrive, Value: w.drive}, now)
	if parked {
		return false
	}
	for _, s := range w.c.Family { // back again is said of a return on the same drive
		if r := w.all[s]; r != nil && r.cleared {
			r.cleared = false
			if !r.open {
				w.event(sw.Event{ID: OfReport, Var: s}, now)
			}
		}
	}
	return true
}

// Step: the plugin's state now (nil: it does not answer). The edges, in the contract's order of systems.
func (w *World) Step(s *State, now time.Time) (edges []string) {
	here := map[string][]Fault{}
	last := map[string]bool{}
	if s != nil {
		for _, f := range s.Faults {
			if f.Last {
				last[f.System] = true
			} else {
				here[f.System] = append(here[f.System], f)
			}
		}
	}
	for _, sys := range w.c.Family {
		r := w.all[sys]
		if r == nil {
			if len(here[sys]) == 0 {
				continue
			}
			r = &report{}
			w.all[sys] = r
		}
		switch {
		case len(here[sys]) > 0:
			edges = append(edges, w.reported(sys, r, here[sys], now)...)
		case !r.open:
			r.since = time.Time{}
		default:
			r.rose = time.Time{}
			heard := s != nil && !last[sys] && !s.silent[r.origin]
			edges = append(edges, w.missing(sys, r, heard, s != nil && s.short, now)...)
		}
	}
	return edges
}

// reported: the system is reported now, by these codes.
func (w *World) reported(sys string, r *report, by []Fault, now time.Time) []string {
	r.absent, r.unheard = time.Time{}, time.Time{}
	g, weight := gravest(by)
	if !r.open {
		if r.since.IsZero() {
			r.since = now
		}
		if now.Sub(r.since) < w.c.Stands {
			return nil
		}
		back := r.cleared
		*r = report{open: true, drive: g.Drive, code: g.Code, origin: g.Origin, title: g.Title}
		w.kept(sys, r, now)
		out := []string{fmt.Sprintf("fault_came(%s,%s,%s)", sys, weight, g.Drive)}
		if back {
			out = append(out, fmt.Sprintf("fault_back(%s)", sys))
		}
		return out
	}
	if r.silent {
		r.silent = false
		w.kept(sys, r, now)
	}
	if r.title == "" && g.Code == r.code { // after a start
		r.title = g.Title
	}
	if rank(drives, g.Drive) <= rank(drives, r.drive) {
		r.rose = time.Time{}
		return nil
	}
	if r.rose.IsZero() { // a rise is a report too: it counts once it has stood
		r.rose = now
	}
	if now.Sub(r.rose) < w.c.Stands {
		return nil
	}
	r.rose, r.drive, r.code, r.origin, r.title = time.Time{}, g.Drive, g.Code, g.Origin, g.Title
	w.kept(sys, r, now)
	return []string{fmt.Sprintf("fault_worse(%s,%s)", sys, g.Drive)}
}

// missing: an open report is not among what is reported now. Its source heard: it is absent; the list short: nobody
// can tell; else it is not heard, which clears nothing.
func (w *World) missing(sys string, r *report, heard, short bool, now time.Time) []string {
	if heard {
		r.unheard = time.Time{}
		if r.silent {
			r.silent = false
			w.kept(sys, r, now)
		}
		if short {
			r.absent = time.Time{}
			return nil
		}
		if r.absent.IsZero() {
			r.absent = now
		}
		if now.Sub(r.absent) < w.c.Absent {
			return nil
		}
		*r = report{cleared: true, drive: Over, code: r.code, origin: r.origin, title: r.title}
		w.kept(sys, r, now)
		return []string{fmt.Sprintf("fault_cleared(%s)", sys)}
	}
	r.absent = time.Time{}
	if r.unheard.IsZero() {
		r.unheard = now
	}
	if r.silent || now.Sub(r.unheard) < Unheard {
		return nil
	}
	r.silent = true
	w.kept(sys, r, now)
	return []string{fmt.Sprintf("fault_silent(%s)", sys)}
}

// gravest: the code that means most for the drive (then the one told soonest, then by its letters, so that the same
// codes give the same one), and the soonest of all their weights.
func gravest(by []Fault) (g Fault, weight string) {
	g = by[0]
	weight = g.Weight
	for _, f := range by[1:] {
		if rank(weights, f.Weight) > rank(weights, weight) {
			weight = f.Weight
		}
		d, e := rank(drives, f.Drive)-rank(drives, g.Drive), rank(weights, f.Weight)-rank(weights, g.Weight)
		if d > 0 || d == 0 && (e > 0 || e == 0 && f.Code < g.Code) {
			g = f
		}
	}
	return g, weight
}

func rank(of []string, w string) int { return slices.Index(of, w) }

func (w *World) kept(sys string, r *report, now time.Time) {
	w.event(sw.Event{ID: OfReport, Var: sys, Value: r.drive, Ref: r.code, Attrs: map[string]any{"origin": r.origin, "silent": r.silent}}, now)
}

func (w *World) event(ev sw.Event, now time.Time) {
	ev.Kind, ev.At = Kind, float64(now.UnixNano())/1e9
	w.keep(ev)
}
