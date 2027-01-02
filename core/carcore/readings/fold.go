package readings

import (
	"sync"
	"time"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"

	"github.com/nina-ai-dev/nina-car/core/carcore/vss"
	kuksa "github.com/nina-ai-dev/nina-car/core/carcore/vss/kuksa"
)

// Kind is her world's event of a reading that changed (cabinworld takes it).
const Kind = "reading"

// What a reading's event is of (its ID), and what its Var and Value are.
const (
	OfLevel   = "level"   // Var quality,sphere; Value low, fair, high, or unread with Attrs why
	OfGoing   = "going"   // Var class,sphere; Value going, still, or unread
	OfRoad    = "road"    // Value busy, calm, road_unknown
	OfState   = "state"   // Var the group's name; Value a word of its port's family
	OfSurmise = "surmise" // Var class,sphere; Value suspected or none
)

// The values a reading's event may have.
const (
	Low, Fair, High = "low", "fair", "high"
	Unread          = "unread"
	GoingOn, Still  = "going", "still"
	Busy, Calm      = "busy", "calm"
	RoadUnknown     = "road_unknown"
	Suspected, None = "suspected", "none"
)

// Why a quality is unread, as her rules name it, from the link's reason: unsensed (this car has no such sensor),
// stale (nothing heard lately, or never a value), silent (not let read, or the link is down).
func Why(absent string) string {
	switch absent {
	case vss.UnknownPath:
		return "unsensed"
	case vss.Stale, vss.NoValue:
		return "stale"
	}
	return "silent"
}

// Fold turns the link's readings into her world's events. The values are in memory only: an event says a level, a
// going on, the road or why there is none, never a value (her world's log keeps no raw value).
type Fold struct {
	t      *Table
	mu     sync.Mutex
	vals   map[string]any    // path → its value now: a bool, a number, a string
	absent map[string]string // path → why it has none (vss's reason)
	level  map[string]string // quality,sphere → its level, kept through a spell unread (the band starts from it)
	told   map[string]string // ID var → what was told last
}

// NewFold is a fold of T's rows.
func NewFold(t *Table) *Fold {
	return &Fold{t: t, vals: map[string]any{}, absent: map[string]string{}, level: map[string]string{}, told: map[string]string{}}
}

// Take: a reading of PATH; the events of what changed with it, in the table's order (levels, going, road, states, surmise).
func (f *Fold) Take(path string, r vss.Reading) []sw.Event {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Absent != "" {
		delete(f.vals, path)
		f.absent[path] = r.Absent
	} else if v, ok := value(r.Value); ok {
		delete(f.absent, path)
		f.vals[path] = v
	} else {
		delete(f.vals, path) // a type no row reads: as no value
		f.absent[path] = vss.NoValue
	}
	at, taken := seconds(r.Heard), seconds(r.Taken)
	var out []sw.Event
	tell := func(of, key, v, why, ref string) {
		if f.told[of+" "+key] == v+" "+why {
			return
		}
		f.told[of+" "+key] = v + " " + why
		ev := sw.Event{At: at, Taken: taken, Kind: Kind, ID: of, Var: key, Value: v, Ref: ref}
		if why != "" {
			ev.Attrs = map[string]any{"why": why}
		}
		out = append(out, ev)
	}
	for _, l := range f.t.Levels {
		if l.Path != path {
			continue
		}
		key := l.Quality + "," + l.Sphere
		if a, is := f.absent[path]; is {
			tell(OfLevel, key, Unread, Why(a), path)
			continue
		}
		n, ok := f.vals[path].(float64)
		if !ok {
			tell(OfLevel, key, Unread, "stale", path)
			continue
		}
		f.level[key] = levelOf(n, l, f.level[key])
		tell(OfLevel, key, f.level[key], "", path)
	}
	// going: by class and sphere, over all its rows' paths: on where any holds, still where every one is read and
	// none holds, else not read
	type state struct{ holds, unread, read bool }
	going := map[string]*state{}
	var order []string
	for _, g := range f.t.Going {
		key := g.Class + "," + g.Sphere
		s := going[key]
		if s == nil {
			s = &state{}
			going[key] = s
			order = append(order, key)
		}
		for _, p := range expand(g.Path, g.At) {
			f.see(p, g.When, &s.holds, &s.unread, &s.read)
		}
	}
	for _, key := range order {
		if s := going[key]; s.holds {
			tell(OfGoing, key, GoingOn, "", "")
		} else if s.unread {
			tell(OfGoing, key, Unread, "", "")
		} else {
			tell(OfGoing, key, Still, "", "")
		}
	}
	if len(f.t.Road) > 0 {
		var road state
		for _, r := range f.t.Road {
			for _, p := range expand(r.Path, r.At) {
				// A sign that this car does not have, or has never given, is none of its signs: it would be on no calm road
				// ever, and what waits for one would wait until it parks. One that was read and is lost counts as not read.
				if a := f.absent[p]; a == vss.UnknownPath || a == vss.NoValue {
					continue
				}
				f.see(p, r.When, &road.holds, &road.unread, &road.read)
			}
		}
		switch {
		case road.holds:
			tell(OfRoad, "", Busy, "", "")
		case road.unread, !road.read: // nothing is read at all: nobody knows the road
			tell(OfRoad, "", RoadUnknown, "", "")
		default:
			tell(OfRoad, "", Calm, "", "")
		}
	}
	// states: a group's word once each of its paths was heard of in this run, a value or why there is none: until then
	// it would be told as half of it stands. A path this car does not have is none of its things.
	for _, g := range f.t.groups {
		var words []string
		whole := true
		for _, p := range g.of {
			v, ok := f.vals[p.path]
			why, absent := f.absent[p.path]
			switch {
			case ok:
				words = append(words, g.Port.Word(p.row.word(v)))
			case !absent:
				whole = false
			case why != vss.UnknownPath:
				words = append(words, g.Port.Unknown)
			}
		}
		if whole {
			tell(OfState, g.Name(), g.Port.One(words), "", "")
		}
	}
	for _, s := range f.t.Surmise {
		all := true
		for _, c := range s.All {
			v, ok := f.vals[c.Path]
			all = all && ok && c.When.holds(v)
		}
		if all {
			tell(OfSurmise, s.Class+","+s.Sphere, Suspected, "", "")
		} else {
			tell(OfSurmise, s.Class+","+s.Sphere, None, "", "")
		}
	}
	return out
}

// see: whether path's value holds W (holds), or it has none (unread), or it is read and does not.
func (f *Fold) see(path string, w When, holds, unread, read *bool) {
	v, ok := f.vals[path]
	switch {
	case !ok:
		*unread = true
	case w.holds(v):
		*holds = true
	default:
		*read = true
	}
}

// levelOf: N's level by L's edges; from low or high it comes back only a band past the edge (WAS: the level before).
func levelOf(n float64, l Level, was string) string {
	lo, hi := l.Edges[0], l.Edges[1]
	switch {
	case was == Low && n <= lo+l.Band, n <= lo:
		return Low
	case was == High && n >= hi-l.Band, n >= hi:
		return High
	}
	return Fair
}

func (w When) holds(v any) bool {
	if w.Over != nil {
		n, ok := v.(float64)
		return ok && n > *w.Over
	}
	switch is := w.Is.(type) {
	case bool:
		b, ok := v.(bool)
		return ok && b == is
	case string:
		s, ok := v.(string)
		return ok && s == is
	case int:
		n, ok := v.(float64)
		return ok && n == float64(is)
	case float64:
		n, ok := v.(float64)
		return ok && n == is
	}
	return false
}

// value: a datapoint's value as a bool, a number or a string (an array: none of the table's).
func value(v *kuksa.Value) (any, bool) {
	switch x := v.GetTypedValue().(type) {
	case *kuksa.Value_Bool:
		return x.Bool, true
	case *kuksa.Value_String_:
		return x.String_, true
	case *kuksa.Value_Double:
		return x.Double, true
	case *kuksa.Value_Float:
		return float64(x.Float), true
	case *kuksa.Value_Int32:
		return float64(x.Int32), true
	case *kuksa.Value_Int64:
		return float64(x.Int64), true
	case *kuksa.Value_Uint32:
		return float64(x.Uint32), true
	case *kuksa.Value_Uint64:
		return float64(x.Uint64), true
	}
	return nil, false
}

// seconds: a time as her world's clock has it (seconds since the epoch); none: 0.
func seconds(t time.Time) float64 {
	if t.IsZero() {
		return 0
	}
	return float64(t.UnixNano()) / 1e9
}

// Heard: what was heard on the connection that is up now, in this run. A fold is made at her start and a value leaves
// it at any absence (the link lost, stale, null), so what her world brought back from before is not in it. Per
// occurrence (class,sphere): true while a heard value of any of its paths holds; false when every one of its paths was
// heard and none holds; not there otherwise. Per level (quality,sphere): its level while its path has a value.
func (f *Fold) Heard() (going map[string]bool, levels map[string]string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	going, levels = map[string]bool{}, map[string]string{}
	all := map[string]bool{} // class,sphere → every path of it heard so far
	for _, g := range f.t.Going {
		key := g.Class + "," + g.Sphere
		if _, seen := all[key]; !seen {
			all[key] = true
		}
		for _, p := range expand(g.Path, g.At) {
			v, ok := f.vals[p]
			switch {
			case !ok:
				all[key] = false
			case g.When.holds(v):
				going[key] = true
			}
		}
	}
	for key, every := range all {
		if !going[key] && every {
			going[key] = false
		}
	}
	for _, l := range f.t.Levels {
		key := l.Quality + "," + l.Sphere
		if _, ok := f.vals[l.Path].(float64); ok && f.level[key] != "" {
			levels[key] = f.level[key]
		}
	}
	return going, levels
}
