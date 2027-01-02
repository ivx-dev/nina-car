package cabinworld

// The car's readings in her world (s-c1be9513 step C, B.2): what the table (readings.Table, the ontology's
// fields/car-readings.yaml) makes of the car's signals, kept as the car's own variables. They are her world's state,
// so its hash and its snapshot have them, and a replay of its log brings them back; the log has a level, a going on,
// the road and why there is none, never a value (the fold keeps the values in memory).
//
// The levels are offered on the board, one port a quality in a sphere, and read by one member of the world's own
// (readings.Member): its level atoms are what her core's carriers read (readings.Table.Carriers), so a level that
// moves comes to her rules as her home's do, by the settle's lines (nina-core core/sensing.go). The rest is read for
// her each question (Readings: level_by, unread, going_on, at, still, road, suspected).

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"

	"github.com/nina-ai-dev/nina-car/core/carcore/readings"
)

// Car is the car's own entry in her world: its readings are its variables.
const Car = "car"

// the car's variables, by what they are of
func levelVar(key string) string   { return "level:" + key }
func absentVar(key string) string  { return "absent:" + key }
func goingVar(key string) string   { return "going:" + key }
func surmiseVar(key string) string { return "surmise:" + key }
func stateVar(name string) string  { return "state:" + name } // the last word read, kept through a spell not known
func unheardVar(name string) string {
	return "state_unheard:" + name
}

const roadVar = "road"

var (
	levelValues   = []string{readings.Low, readings.Fair, readings.High}
	absentValues  = []string{"read", "unsensed", "stale", "silent"}
	goingValues   = []string{readings.GoingOn, readings.Still, readings.Unread}
	roadValues    = []string{readings.Busy, readings.Calm, readings.RoadUnknown}
	surmiseValues = []string{readings.Suspected, readings.None}
)

// the level a port gives, as the member's levels quantise it
var levelP = map[string]float64{readings.Low: 0, readings.Fair: 0.5, readings.High: 1}

// offerReadings: the table's levels as ports, and the member that reads them. Under no lock: the world is new.
func (d *Domain) offerReadings(t *readings.Table) {
	d.table = t
	m := &sw.Manifest{Name: readings.Member, Levels: map[string]sw.LevelSpec{}}
	for _, l := range t.Levels {
		key := l.Quality + "," + l.Sphere
		port := "car_" + readings.Pred(l.Quality, l.Sphere)
		d.B.Offer(&sw.Port{Name: port,
			Keys: func() [][]string { return [][]string{{}} },
			Src: func([]string) sw.Source {
				if v := d.W.Var(Car, levelVar(key)); v != nil {
					return v.Src
				}
				return sw.Source{Kind: "prior"}
			},
			P: func([]string) (float64, bool) {
				l, known := d.level(key)
				return levelP[l], known
			}})
		m.Levels[readings.Pred(l.Quality, l.Sphere)] = sw.LevelSpec{From: map[string]string{"belief": port},
			At: []float64{0.25, 0.75}, Names: levelValues}
	}
	if err := d.B.Join(m); err != nil {
		panic(err) // its own ports, offered just above
	}
}

// level: a quality's level now, and whether it is read (a level kept through a spell unread is not).
func (d *Domain) level(key string) (string, bool) {
	a, v := d.W.Var(Car, absentVar(key)), d.W.Var(Car, levelVar(key))
	if a == nil || v == nil {
		return "", false
	}
	if why, _ := a.Top(); why != "read" {
		return "", false
	}
	l, _ := v.Top()
	return l, true
}

// read: a reading's event (readings.Fold). The world's lock is held.
func (d *Domain) read(ev sw.Event) error {
	at := ev.Taken
	if at == 0 {
		at = ev.At
	}
	src := sw.Source{Kind: "sensor", Ref: ev.Ref}
	set := func(name string, values []string, v string) error {
		if !contains(values, v) {
			return fmt.Errorf("cabin: reading %s %s: %q is none of %s", ev.ID, ev.Var, v, strings.Join(values, ", "))
		}
		if d.W.Var(Car, name) == nil {
			d.W.Declare(Car, name, sw.VCat, values, nil)
		}
		d.W.SetCat(Car, name, sw.Belief{v: 1}, src, at)
		return nil
	}
	switch ev.ID {
	case readings.OfLevel:
		if ev.Value == readings.Unread {
			why, _ := ev.Attrs["why"].(string)
			if why == "read" {
				return fmt.Errorf("cabin: reading %s %s: unread, and why is %q", ev.ID, ev.Var, why)
			}
			return set(absentVar(ev.Var), absentValues, why)
		}
		if err := set(levelVar(ev.Var), levelValues, ev.Value); err != nil {
			return err
		}
		return set(absentVar(ev.Var), absentValues, "read")
	case readings.OfGoing:
		return set(goingVar(ev.Var), goingValues, ev.Value)
	case readings.OfRoad:
		if err := set(roadVar, roadValues, ev.Value); err != nil || ev.Value == readings.RoadUnknown {
			return err
		}
		if d.live && d.table != nil {
			for _, e := range d.table.RoadEdges() {
				if a := e.Atom("", ""); e.Becomes(d.road, ev.Value) && !contains(d.moved, a) {
					d.moved = append(d.moved, a)
				}
			}
			d.road = ev.Value
		}
		return nil
	case readings.OfState:
		return d.state(ev, set)
	case readings.OfSurmise:
		return set(surmiseVar(ev.Var), surmiseValues, ev.Value)
	}
	return fmt.Errorf("cabin: a reading of %q", ev.ID)
}

// state: a group's word. One that is not known leaves the last one read where it is, and says so beside it. Another
// word than the last one read is news: the port's edges are owed for it (Moved). The world's lock is held.
func (d *Domain) state(ev sw.Event, set func(name string, values []string, v string) error) error {
	if d.table == nil {
		return nil // a table of before, in the log: nothing reads it now
	}
	groups := d.table.Groups()
	i := slices.IndexFunc(groups, func(g readings.Group) bool { return g.Name() == ev.Var })
	if i < 0 {
		return nil // the same
	}
	g, yesno := groups[i], []string{"yes", "no"}
	if ev.Value == g.Port.Unknown {
		return set(unheardVar(ev.Var), yesno, "yes")
	}
	was := ""
	if v := d.W.Var(Car, stateVar(ev.Var)); v != nil {
		was, _ = v.Top()
	}
	if err := set(stateVar(ev.Var), g.Port.Family, ev.Value); err != nil {
		return err
	}
	if d.live {
		for _, e := range g.Edges {
			if a := e.Atom(g.Key, ""); e.Becomes(was, ev.Value) && !contains(d.moved, a) {
				d.moved = append(d.moved, a)
			}
		}
		if !d.heard[ev.Var] { // the first word of this run: the car may have moved before it was read
			d.heard[ev.Var] = true
			for _, p := range g.Looks {
				if a := p.Atom(g.Key, ""); !contains(d.moved, a) {
					d.moved = append(d.moved, a)
				}
			}
		}
	}
	return set(unheardVar(ev.Var), yesno, "no")
}

// LookAgain: what her director is told when the reading WHEN (CONTRACT/PORT) has become another: that each thing which
// is judged by it is looked at again. None: nothing is, or her rules have no word for it.
func (d *Domain) LookAgain(when string) []string {
	if d.table == nil {
		return nil
	}
	var out []string
	for _, g := range d.table.Groups() {
		for _, p := range g.Looks {
			if p.When == when {
				out = append(out, p.Atom(g.Key, ""))
			}
		}
	}
	return out
}

// Moved: the edges of the readings that moved since it was last asked, for her director: each is told once.
func (d *Domain) Moved() []string {
	d.W.Lock()
	defer d.W.Unlock()
	out := d.moved
	d.moved = nil
	return out
}

func contains(values []string, v string) bool {
	for _, x := range values {
		if x == v {
			return true
		}
	}
	return false
}

// Sensed: what the car's own sensors read now, for the sentence her model is given (nina-car carsays.go): the
// occurrences read as going on (class,sphere) and the levels read (quality,sphere → low, fair or high). Nothing for what
// is not read, nor for what is read as not going on: a still may be her world's last value brought back after its
// source went (seen on a guest without the car's address, 1 Jan 2027), and "no" is not said from it.
func (d *Domain) Sensed() (going []string, levels map[string]string) {
	levels = map[string]string{}
	if d.table == nil {
		return nil, levels
	}
	d.W.Lock()
	defer d.W.Unlock()
	top := func(name string) string {
		if v := d.W.Var(Car, name); v != nil {
			t, _ := v.Top()
			return t
		}
		return ""
	}
	for _, l := range d.table.Levels {
		key := l.Quality + "," + l.Sphere
		if lv := top(levelVar(key)); lv != "" && top(absentVar(key)) == "read" {
			levels[key] = lv
		}
	}
	for _, g := range d.table.Going {
		key := g.Class + "," + g.Sphere
		if top(goingVar(key)) == readings.GoingOn && !slices.Contains(going, key) {
			going = append(going, key)
		}
	}
	sort.Strings(going)
	return going, levels
}

// Readings: what her world reads of the car now, beside the levels, as her rules name it (nina-core
// Config.HostReadings): level_by(Q,S,sensed) for a level read, unread(Q,S,why) for one that is not and for each
// quality no signal reads, going_on(C,S) with at(C,S) while an occurrence goes on and still(C,S) while it does not,
// road(R), the states (each group's one word, its port's unknown until it was heard in this run: a door may have been
// opened while she was off), and suspected(C,S) while it is worked out. Nothing for the others that were never read. No
// table: none.
func (d *Domain) Readings() []string {
	if d.table == nil {
		return nil
	}
	d.W.Lock()
	defer d.W.Unlock()
	var out []string
	top := func(name string) string {
		if v := d.W.Var(Car, name); v != nil {
			t, _ := v.Top()
			return t
		}
		return ""
	}
	for _, l := range d.table.Levels {
		key := l.Quality + "," + l.Sphere
		switch why := top(absentVar(key)); {
		case why == "read" && top(levelVar(key)) != "":
			out = append(out, "level_by("+key+",sensed)")
		case why != "" && why != "read":
			out = append(out, "unread("+key+","+why+")")
		}
	}
	for _, u := range d.table.Unsensed {
		out = append(out, "unread("+u.Quality+","+u.Sphere+",unsensed)")
	}
	seen := map[string]bool{}
	for _, g := range d.table.Going {
		key := g.Class + "," + g.Sphere
		if seen[key] {
			continue
		}
		seen[key] = true
		switch top(goingVar(key)) {
		case readings.GoingOn:
			out = append(out, "going_on("+key+")", "at("+key+")")
		case readings.Still:
			out = append(out, "still("+key+")")
		}
	}
	if r := top(roadVar); r != "" {
		out = append(out, "road("+r+")")
	}
	for _, g := range d.table.Groups() {
		w := g.Port.Unknown
		if name := g.Name(); d.heard[name] && top(unheardVar(name)) == "no" {
			w = top(stateVar(name))
		}
		out = append(out, g.Port.Atom(g.Key, w))
	}
	for _, s := range d.table.Surmise {
		if key := s.Class + "," + s.Sphere; top(surmiseVar(key)) == readings.Suspected {
			out = append(out, "suspected("+key+")")
		}
	}
	sort.Strings(out)
	return out
}
