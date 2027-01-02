// Package cabinworld is what her world is about in a car (s-6cc9d47a, the host plan's step 3): the semantic world her
// personality's members run on, with the place they read (present, absent) told from the seats.
//
// It is small because a cabin has little of a home: no map of rooms, nothing discovered, no device that carries a
// command (a car's deeds are its plugins'). What is left is what her own members need of any place: the world's
// schedule (a timer falls due), its watches, her taste, the board her members' beliefs are read from, and the two
// ports of the place contract, place_mode and place_mood (nina-narratives workspaces/persona/README.md).
//
// NOTHING OF A SEAT IS FOR A LOG. Her world's log has every event its domain takes, and a snapshot of its state.
// So the seats never enter this world as events and are no variable of it: the place's ports read the cabin's
// fold in memory, each time they are asked. The snapshot and the hash keep nothing of a seat, nor the board's
// state, which is made of what the ports said. After a start the seats are NOT KNOWN until the observer answers;
// not known and empty are two things here, and place_mode says which (its second result).
package cabinworld

import (
	"bytes"
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"fmt"
	"sort"
	"sync"

	"github.com/metis-lang-dev/metis-runtime/pkg/hostkit"
	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"

	"github.com/nina-ai-dev/nina-car/core/carcore/cabin"
	"github.com/nina-ai-dev/nina-car/core/carcore/faults"
	"github.com/nina-ai-dev/nina-car/core/carcore/readings"
)

// MapFile is the name of the cabin's map under her catalog's world/. Her world's beginning names a file and keeps
// its digest, so that a replay knows it is the same place; a cabin's is the car, and the file says only that.
const MapFile = "cabin.map.json"

// Map is that file's content.
const Map = "{\"place\": \"cabin\"}\n"

// Domain is the cabin as her world's domain.
type Domain struct {
	W     *sw.World
	B     *sw.Board
	look  func() cabin.Look
	table *readings.Table // what her world reads of the car (readings.go); nil: nothing
	// of the states (readings.go), under the world's lock and never in its state: whether she runs (a replay is over),
	// which were heard since, and the edges not taken yet
	live  bool
	heard map[string]bool
	moved []string
	road  string // the road as it was last known ("": never), its unknown left out
}

// New is a cabin whose place is read from LOOK (the cabin's fold; nil: never known).
func New(look func() cabin.Look) *Domain { return NewWith(look, nil) }

// NewWith is New with what her world reads of the car: TABLE's levels on the board, and its readings (readings.go).
func NewWith(look func() cabin.Look, table *readings.Table) *Domain {
	w := sw.New()
	d := &Domain{W: w, B: sw.NewBoard(w), look: look, heard: map[string]bool{}}
	modes := []string{"present", "absent", "quiet"}
	d.B.Offer(&sw.Port{Name: "place_mode", One: "M",
		Keys: func() [][]string {
			out := make([][]string, len(modes))
			for i, m := range modes {
				out[i] = []string{m}
			}
			return out
		},
		Src: func([]string) sw.Source {
			if _, known, source := d.place(); known {
				return sw.Source{Kind: "sensor", Who: source}
			}
			return sw.Source{Kind: "prior"}
		},
		P: func(a []string) (float64, bool) {
			mode, known, _ := d.place()
			if a[0] == mode {
				return 1, known
			}
			return 0, known
		}})
	// place_mood: a cabin has no mood of its own (a home's is set by its people, and her music reads it): no key.
	d.B.Offer(&sw.Port{Name: "place_mood", One: "M", Keys: func() [][]string { return nil },
		Src: func([]string) sw.Source { return sw.Source{Kind: "prior"} },
		P:   func([]string) (float64, bool) { return 0, false }})
	// quiet: the probability that quiet is asked, as a home's world offers it (nina-home home/quiet.go): here by
	// do-not-disturb alone (a car has no narration level). Nothing set: no key, and a world never told keeps its hash.
	d.B.Offer(&sw.Port{Name: "quiet",
		Keys: func() [][]string {
			if w.Var(Self, DND) == nil {
				return nil
			}
			return [][]string{{}}
		},
		Src: func([]string) sw.Source {
			if v := w.Var(Self, DND); v != nil {
				return v.Src
			}
			return sw.Source{}
		},
		P: func([]string) (float64, bool) { return d.quiet() }})
	if table != nil {
		d.offerReadings(table)
	}
	return d
}

// Self is her own entry in her world, and DND its one variable in a cabin: do-not-disturb, on or off, the person's
// switch on her settings page (the same event and the same variable as in a home's world: nina-core core/quiet.go
// applies it, core/dnd.go keeps the switch and its times of day).
const (
	Self = "nina"
	DND  = "dnd"
)

// setDND: do-not-disturb is ON or not, by REF (where it was set). The world's lock is held.
func (d *Domain) setDND(on bool, ref string, now float64) {
	w := d.W
	if w.Entries[Self] == nil {
		w.Add(&sw.Entry{ID: Self, Kind: sw.KAgent, Name: "Nina"})
	}
	if w.Var(Self, DND) == nil {
		w.Declare(Self, DND, sw.VCat, []string{"on", "off"}, sw.Belief{"off": 1})
	}
	k := "off"
	if on {
		k = "on"
	}
	w.SetCat(Self, DND, sw.Belief{k: 1}, sw.Source{Kind: "person", Ref: ref}, now)
}

// quiet: the probability that quiet is asked now, and whether the person ever said.
func (d *Domain) quiet() (float64, bool) {
	v := d.W.Var(Self, DND)
	if v == nil {
		return 0, false
	}
	return v.P("on"), true
}

// Quiet: quiet, with the world's lock taken.
func (d *Domain) Quiet() (float64, bool) {
	d.W.Lock()
	defer d.W.Unlock()
	return d.quiet()
}

// place: the place's mode as the seats say it now, whether it is known, and the observer's source. Somebody on any
// seat: present. An answer that stands with every seat of it empty: absent. Otherwise NOT KNOWN (no answer yet, an
// answer too old, or a seat it does not know with none taken), and the mode it is then read as is present, the
// prior: whoever speaks to her is there, and what she owes them (a timer that rings) is said.
func (d *Domain) place() (mode string, known bool, source string) {
	if d.look == nil {
		return "present", false, ""
	}
	l := d.look()
	if !l.Answers || len(l.Seats) == 0 {
		return "present", false, l.Source
	}
	unknown := false
	for _, s := range l.Seats {
		switch {
		case s.Occupancy == cabin.Taken && s.Episode != 0:
			return "present", true, l.Source
		case s.Occupancy != cabin.Empty:
			unknown = true
		}
	}
	if unknown {
		return "present", false, l.Source
	}
	return "absent", true, l.Source
}

// Take folds an event: the neutral kinds on her world; a settle answers what fell due, the watches that fired and
// each member's lines. A cabin's one kind beside them is dnd, the person's do-not-disturb, as a home's world takes it.
func (d *Domain) Take(ev sw.Event) (sw.Out, error) {
	if ok, err := sw.ApplyNeutral(d.W, ev); ok || err != nil {
		return sw.Out{}, err
	}
	if ev.Kind == DND {
		if ev.Value != "on" && ev.Value != "off" {
			return sw.Out{}, fmt.Errorf("cabin: dnd %q: on or off", ev.Value)
		}
		d.W.Lock()
		defer d.W.Unlock()
		d.setDND(ev.Value == "on", ev.Ref, ev.At)
		return sw.Out{}, nil
	}
	if ev.Kind == readings.Kind {
		d.W.Lock()
		defer d.W.Unlock()
		return sw.Out{}, d.read(ev)
	}
	if ev.Kind == faults.Kind {
		d.W.Lock()
		defer d.W.Unlock()
		return sw.Out{}, d.fault(ev)
	}
	if ev.Kind != "settle" {
		return sw.Out{}, fmt.Errorf("cabin: unknown event kind %q", ev.Kind)
	}
	var out sw.Out
	d.W.Lock()
	defer d.W.Unlock()
	d.W.Now = ev.At
	out.Due = d.W.Sched.Settle(ev.At)
	out.Changed = d.W.Watches.Settle(d.W.VarOf, ev.At)
	d.B.Settle()
	out.Wake, out.Lines = map[string]bool{}, map[string][]string{}
	for _, m := range d.B.Members() {
		out.Lines[m] = d.B.Lines(m)
		out.Wake[m] = d.B.Wake(m, ev.At)
	}
	return out, nil
}

func (d *Domain) World() *sw.World { return d.W }
func (d *Domain) Board() *sw.Board { return d.B }

// Lines: the world's lines for her model. A cabin's world says nothing to her model by itself: what the car is and
// does reaches her through its plugins' parts.
func (d *Domain) Lines(float64) []sw.Line { return nil }

// Live: live time begins: a state read from now on is heard in this run, and one that moved is news.
func (d *Domain) Live(float64) {
	d.W.Lock()
	defer d.W.Unlock()
	d.live = true
	if v := d.W.Var(Car, roadVar); v != nil {
		if r, _ := v.Top(); r != readings.RoadUnknown {
			d.road = r
		}
	}
}

// Hash is a checkpoint: the world's own state (entries, the where document, surprises, the time, her taste, the
// schedule, the watches). Not the board, and so nothing of a seat.
func (d *Domain) Hash() string {
	d.W.Lock()
	defer d.W.Unlock()
	return d.hash()
}

func (d *Domain) hash() string {
	h := sha256.New()
	p := func(format string, a ...any) { fmt.Fprintf(h, format, a...) }
	w := d.W
	for _, id := range sorted(w.Entries) {
		e := w.Entries[id]
		p("E %s %v %s %s %v\n", e.ID, e.Kind, e.Name, e.In, e.Attrs)
		for _, n := range sorted(e.Vars) {
			p("V %s.%s %v\n", id, n, *e.Vars[n])
		}
	}
	if doc := w.Where; doc != nil {
		p("D %v %v %v %v %v %v\n", doc.Places, doc.Belief, doc.Exists, doc.Looked, doc.Gone, doc.Binding)
		for _, k := range sorted(doc.Things) {
			p("T %s %v\n", k, *doc.Things[k])
		}
	}
	p("S %v\nN %v\n", w.Surprises, w.Now)
	p("%s%s%s", w.Taste.HashText(), w.Sched.HashText(), w.Watches.HashText())
	return hex.EncodeToString(h.Sum(nil))
}

func sorted[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// snapshot is the world's state after a fold, as the hash walks it (gob: a Gaussian not yet known holds NaN). Her
// world prunes its log before a snapshot, so what is not in here is gone at the next start: a timer that runs is in
// the schedule.
type snapshot struct {
	Entries   map[string]*sw.Entry
	Where     *sw.Doc
	Surprises []sw.Surprise
	Now       float64
	Taste     *sw.Taste
	Sched     *sw.Schedule
	Watches   *sw.Watches
	Hash      string
}

func (d *Domain) Snapshot() ([]byte, error) {
	d.W.Lock()
	defer d.W.Unlock()
	w := d.W
	var b bytes.Buffer
	err := gob.NewEncoder(&b).Encode(snapshot{Entries: w.Entries, Where: w.Where, Surprises: w.Surprises, Now: w.Now,
		Taste: w.Taste, Sched: w.Sched, Watches: w.Watches, Hash: d.hash()})
	return b.Bytes(), err
}

// whole: gob drops empty maps, and a writer must find them made.
func (s *snapshot) whole() {
	if s.Entries == nil {
		s.Entries = map[string]*sw.Entry{}
	}
	for _, e := range s.Entries {
		if e.Vars == nil {
			e.Vars = map[string]*sw.Var{}
		}
		for _, v := range e.Vars {
			if v.Kind == sw.VCat && v.Cat == nil {
				v.Cat = sw.Belief{}
			}
		}
	}
	if s.Where == nil {
		s.Where = sw.NewDoc()
	}
	doc := s.Where
	if doc.Places == nil {
		doc.Places = map[string]map[string]any{}
	}
	for k, p := range doc.Places {
		if p == nil {
			doc.Places[k] = map[string]any{}
		}
	}
	if doc.Things == nil {
		doc.Things = map[string]*sw.Thing{}
	}
	if doc.Belief == nil {
		doc.Belief = map[string]sw.Belief{}
	}
	if doc.Exists == nil {
		doc.Exists = map[string]float64{}
	}
	if doc.Looked == nil {
		doc.Looked = map[string][]string{}
	}
	if doc.Binding == nil {
		doc.Binding = map[string]string{}
	}
	s.taste()
	if s.Sched == nil {
		s.Sched = sw.NewSchedule()
	}
	if s.Sched.Entries == nil {
		s.Sched.Entries = map[string]*sw.Sched{}
	}
	if s.Watches == nil {
		s.Watches = sw.NewWatches()
	}
	if s.Watches.Entries == nil {
		s.Watches.Entries = map[string]*sw.Watch{}
	}
}

func (s *snapshot) taste() {
	if s.Taste == nil {
		s.Taste = sw.NewTaste()
	}
	if s.Taste.Items == nil {
		s.Taste.Items = map[string]*sw.Item{}
	}
	if s.Taste.Prefs == nil {
		s.Taste.Prefs = map[string]*sw.Pref{}
	}
	if s.Taste.Priors == nil {
		s.Taste.Priors = map[string]float64{}
	}
}

// Restore puts a snapshot's state into the world; its hash after it must be the snapshot's, or nothing is kept.
func (d *Domain) Restore(b []byte) error {
	var s snapshot
	if err := gob.NewDecoder(bytes.NewReader(b)).Decode(&s); err != nil {
		return err
	}
	s.whole()
	d.W.Lock()
	defer d.W.Unlock()
	w := d.W
	oe, ow, os, on, ot, oq, ox := w.Entries, w.Where, w.Surprises, w.Now, w.Taste, w.Sched, w.Watches
	w.Entries, w.Where, w.Surprises, w.Now, w.Taste, w.Sched, w.Watches = s.Entries, s.Where, s.Surprises, s.Now, s.Taste, s.Sched, s.Watches
	if got := d.hash(); got != s.Hash {
		w.Entries, w.Where, w.Surprises, w.Now, w.Taste, w.Sched, w.Watches = oe, ow, os, on, ot, oq, ox
		return fmt.Errorf("the restored cabin's hash is %s, the snapshot's %s", got, s.Hash)
	}
	return nil
}

// RestoreTaste takes only her taste and the schedule from a snapshot whose rest cannot be restored (other members).
func (d *Domain) RestoreTaste(b []byte) error {
	var s snapshot
	if err := gob.NewDecoder(bytes.NewReader(b)).Decode(&s); err != nil {
		return err
	}
	had := s.Sched != nil
	s.whole()
	d.W.Lock()
	defer d.W.Unlock()
	if had {
		d.W.Sched, d.W.Watches = s.Sched, s.Watches
	}
	d.W.Taste = s.Taste
	return nil
}

// The cabin as the runtime's kind of world: her members' hosts are given a view of her semantic world, written
// through her log. A cabin has no file of its own in a composition and no handles (a home's lights and rooms).
type kind struct{ sem *hostkit.Sem }

func (k *kind) Backend() string   { return "the cabin's semantic world" }
func (k *kind) NextBeat()         {}
func (k *kind) SetComposed(bool)  {}
func (k *kind) Sem() *hostkit.Sem { return k.sem }

var once sync.Once

// Register makes the cabin this process's kind of world (the runtime has one; the last registration wins). Without
// a kind a composition's members are priced by two names of an older world, and her personality is refused ("the
// host has no weight place_mode").
func Register() {
	once.Do(func() {
		hostkit.RegisterWorld(hostkit.WorldKind{Name: "cabin",
			Place: "car", // the place's word in the sentences her model reads of her tools ("Ask the car's rule engine")
			Open: func(s *hostkit.Shared) (hostkit.World, error) {
				if s.Sem == nil {
					return nil, fmt.Errorf("the cabin: her core gave no semantic world")
				}
				sem := hostkit.NewSem(s.Sem)
				sem.Apply = s.Apply
				if s.Now != nil {
					sem.Now = s.Now
				}
				return &kind{sem: sem}, nil
			},
			Files: func(string) []string { return nil },
			Handles: func(string) ([]string, map[string][]string, map[string][]string, bool) {
				return nil, nil, nil, false
			}})
	})
}
