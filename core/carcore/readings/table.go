// Package readings is what her world reads of the car and what each reading is to her rules (s-c1be9513 step C,
// B.2): the table is the ontology's own file (fields/car-readings.yaml, revisor's), read as it is and never copied
// into code. It names, for each read-only signal of the car's catalogue (VSS), whether it is a quality's level, an
// occurrence going on, a sign that the road is busy, or a part of what is worked out (surmise), and which qualities
// no signal reads at all.
//
// The states (how the things of a class are at a place) are words of a contract's port: with the contracts they are
// bound to it (Bind), and without it they are not read.
//
// The fold (fold.go) turns the link's readings (vss.Readings: a value with its time, or why there is none) into her
// world's events, one only when a level, a going on, the road or an absence changes; her world (cabinworld) keeps
// them and offers the levels to her core's carriers (Carriers) and the rest as her readings.
//
// Nothing of a person's body is read: a path under left_out (Vehicle.Driver) refuses the whole table, and who sits
// where (never_an_event) is the cabin's observer's, read in memory, never here.
package readings

import (
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/nina-ai-dev/nina-core/core"

	"github.com/nina-ai-dev/nina-car/core/carcore/contracts"
)

// File is the table's name under her ontology.
const File = "fields/car-readings.yaml"

// Member is the name of her world's member whose level atoms are the table's levels, as her carriers read them.
const Member = "car_readings"

// Table is the file as it is written.
type Table struct {
	Field        string     `yaml:"field"`
	Signals      string     `yaml:"signals"` // the ontology's own test's catalogue: never opened here, a car has none
	Levels       []Level    `yaml:"levels"`
	Unsensed     []Unsensed `yaml:"unsensed"`
	Going        []Going    `yaml:"going"`
	Road         []Road     `yaml:"road"`
	States       []State    `yaml:"states"`
	Surmise      []Surmise  `yaml:"surmise"`
	NeverAnEvent []struct {
		Path string `yaml:"path"`
		Why  string `yaml:"why"`
	} `yaml:"never_an_event"`
	LeftOut []string `yaml:"left_out"`

	groups []Group // the states, bound
	road   []contracts.Port
}

// Level: a quality in a sphere read from one path; at or under the first edge low, at or over the second high,
// between fair; back from low or high only a band past the edge.
type Level struct {
	Quality string    `yaml:"quality"`
	Sphere  string    `yaml:"sphere"`
	Path    string    `yaml:"path"`
	Edges   []float64 `yaml:"edges"`
	Band    float64   `yaml:"band"`
	From    string    `yaml:"from"`
}

// Unsensed: a quality no signal reads: always unread(Q, S, unsensed).
type Unsensed struct {
	Quality string `yaml:"quality"`
	Sphere  string `yaml:"sphere"`
	Why     string `yaml:"why"`
}

// When: what a path's value must be for its row to hold: over a number, or equal to a value (true, FAST).
type When struct {
	Over *float64 `yaml:"over"`
	Is   any      `yaml:"is"`
}

// Going: an occurrence in a sphere (here when unnamed), going on while the value holds at any of its paths.
type Going struct {
	Class  string              `yaml:"class"`
	Sphere string              `yaml:"sphere"`
	Path   string              `yaml:"path"`
	At     map[string][]string `yaml:"at"`
	When   When                `yaml:"when"`
}

// Road: a sign that the road is busy while it holds.
type Road struct {
	Path string              `yaml:"path"`
	At   map[string][]string `yaml:"at"`
	When When                `yaml:"when"`
	Why  string              `yaml:"why"`
}

// State: what each value of a signal says of a thing of a class at a place, in the words of a contract's port.
type State struct {
	Port    string              `yaml:"port"` // CONTRACT/PORT
	Class   string              `yaml:"class"`
	Sphere  string              `yaml:"sphere"`
	Path    string              `yaml:"path"`
	At      map[string][]string `yaml:"at"`
	Is      map[any]string      `yaml:"is"`      // a value, and the word it is
	Between string              `yaml:"between"` // of a position: the word for a number between two that Is names
}

// Group: the things her rules have one word for: a port's, for a class at a place.
type Group struct {
	Port  contracts.Port
	Key   string           // class,sphere, or a class alone
	Edges []contracts.Port // told when its word moves
	Looks []contracts.Port // told when something else moved by which it is judged
	of    []pathState
}

type pathState struct {
	path string
	row  *State
}

// Surmise: an occurrence worked out while every one of its conditions holds.
type Surmise struct {
	Class  string `yaml:"class"`
	Sphere string `yaml:"sphere"`
	All    []struct {
		Path string `yaml:"path"`
		When When   `yaml:"when"`
	} `yaml:"all"`
}

// Read reads the table at PATH and refuses one her world cannot keep to: a level without two rising edges, a row
// without its path or its words, and any path under one of left_out.
func Read(path string) (*Table, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var t Table
	if err := yaml.Unmarshal(b, &t); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for i := range t.Going {
		if t.Going[i].Sphere == "" {
			t.Going[i].Sphere = "here"
		}
	}
	for i := range t.Surmise {
		if t.Surmise[i].Sphere == "" {
			t.Surmise[i].Sphere = "here"
		}
	}
	var why []string
	for _, l := range t.Levels {
		if l.Quality == "" || l.Sphere == "" || l.Path == "" || len(l.Edges) != 2 || l.Edges[0] >= l.Edges[1] || l.Band < 0 {
			why = append(why, fmt.Sprintf("level %s,%s at %q: a quality, a sphere, a path and two rising edges", l.Quality, l.Sphere, l.Path))
		}
	}
	for _, g := range t.Going {
		if g.Class == "" || g.Path == "" || !g.When.set() {
			why = append(why, fmt.Sprintf("going %q at %q: a class, a path and when", g.Class, g.Path))
		}
	}
	for _, r := range t.Road {
		if r.Path == "" || !r.When.set() {
			why = append(why, fmt.Sprintf("road at %q: a path and when", r.Path))
		}
	}
	for _, s := range t.Surmise {
		if s.Class == "" || len(s.All) == 0 {
			why = append(why, fmt.Sprintf("surmise %q: a class and its conditions", s.Class))
		}
		for _, c := range s.All {
			if c.Path == "" || !c.When.set() {
				why = append(why, fmt.Sprintf("surmise %q at %q: a path and when", s.Class, c.Path))
			}
		}
	}
	for _, p := range t.Paths() {
		for _, out := range t.LeftOut {
			if p == out || strings.HasPrefix(p, out+".") {
				why = append(why, fmt.Sprintf("%s is under %s, which is left out", p, out))
			}
		}
		for _, n := range t.NeverAnEvent {
			if like(n.Path, p) {
				why = append(why, fmt.Sprintf("%s is never an event", p))
			}
		}
		if strings.Contains(p, "{") {
			why = append(why, fmt.Sprintf("%s: a part it has no value for", p))
		}
	}
	if len(why) > 0 {
		return nil, fmt.Errorf("%s: %s", path, strings.Join(why, "; "))
	}
	return &t, nil
}

// Bind gives the states their ports of SET. A row her host cannot keep to takes all of them away, and says why: a port
// that is not there, one that has no one word for several things, or a word that the port does not have.
func (t *Table) Bind(set *contracts.Set) error {
	t.groups = nil
	t.road = nil
	if p, ok := set.Port(roadPort); ok && len(p.Keys) == 0 { // what the road's rows make (road)
		t.road = set.Edges(p.Name)
	}
	var why []string
	var groups []Group
	for i := range t.States {
		r := &t.States[i]
		bad := func(format string, a ...any) {
			why = append(why, fmt.Sprintf("state %s,%s at %q: ", r.Class, r.Sphere, r.Path)+fmt.Sprintf(format, a...))
		}
		if r.Class == "" || r.Path == "" || len(r.Is) == 0 {
			bad("a class, a path and is")
			continue
		}
		p, ok := set.Port(r.Port)
		if !ok || len(p.Gives) != 1 || len(p.Gives[0].Args) != len(p.Keys)+1 || !p.Whole() || !slices.Equal(p.Keys, r.keys()) {
			bad("%q is no port with one word for a class at a place, or for a class where the row has no place", r.Port)
			continue
		}
		words := []string{}
		for _, w := range r.Is {
			words = append(words, w)
		}
		if r.Between != "" {
			words = append(words, r.Between)
		}
		for _, w := range words {
			if !slices.Contains(p.Family, w) {
				bad("%q is no word of %s", w, r.Port)
			}
		}
		key := strings.TrimSuffix(r.Class+","+r.Sphere, ",")
		at := slices.IndexFunc(groups, func(g Group) bool { return g.Port.Name == r.Port && g.Key == key })
		if at < 0 {
			at = len(groups)
			groups = append(groups, Group{Port: p, Key: key, Edges: set.Edges(r.Port), Looks: set.Looks(r.Port)})
		}
		for _, path := range expand(r.Path, r.At) {
			groups[at].of = append(groups[at].of, pathState{path, r})
		}
	}
	if len(why) > 0 {
		t.States = nil
		return fmt.Errorf("the states: %s", strings.Join(why, "; "))
	}
	t.groups = groups
	return nil
}

// roadPort is the contract's port that the table's road is the reading of.
const roadPort = "car_moment/road"

// keys: what a port must be told by to have this row's word.
func (r *State) keys() []string {
	if r.Sphere == "" {
		return []string{"class"}
	}
	return []string{"class", "sphere"}
}

// RoadEdges: what is told when the road becomes another; none before Bind.
func (t *Table) RoadEdges() []contracts.Port { return t.road }

// Groups: the states as they are told; none before Bind.
func (t *Table) Groups() []Group { return t.groups }

// Name is the group's own, in her world and her log.
func (g Group) Name() string { return g.Port.Name + ":" + g.Key }

// word: what V says of the thing, "" when the row does not say.
func (r *State) word(v any) string {
	n, number := v.(float64)
	below, above := false, false
	for is, w := range r.Is {
		if (When{Is: is}).holds(v) {
			return w
		}
		if x, ok := is.(int); ok && number {
			below, above = below || float64(x) < n, above || float64(x) > n
		}
	}
	if below && above {
		return r.Between
	}
	return ""
}

func (w When) set() bool { return w.Over != nil || w.Is != nil }

// expand: a path with its parts ({row}, {side}) given every value AT names, in order.
func expand(path string, at map[string][]string) []string {
	out := []string{path}
	keys := make([]string, 0, len(at))
	for k := range at {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		var next []string
		for _, p := range out {
			for _, v := range at[k] {
				next = append(next, strings.ReplaceAll(p, "{"+k+"}", v))
			}
		}
		out = next
	}
	return out
}

// like: whether path is one of pattern's, a part in braces ({row}) standing for any one name.
func like(pattern, path string) bool {
	ps, xs := strings.Split(pattern, "."), strings.Split(path, ".")
	if len(ps) != len(xs) {
		return false
	}
	for i, p := range ps {
		if p != xs[i] && !(strings.HasPrefix(p, "{") && strings.HasSuffix(p, "}")) {
			return false
		}
	}
	return true
}

// Paths: every path the table reads, sorted, each once: what her world subscribes to and nothing else.
func (t *Table) Paths() []string {
	var out []string
	for _, l := range t.Levels {
		out = append(out, l.Path)
	}
	for _, g := range t.Going {
		out = append(out, expand(g.Path, g.At)...)
	}
	for _, r := range t.Road {
		out = append(out, expand(r.Path, r.At)...)
	}
	for _, s := range t.States {
		out = append(out, expand(s.Path, s.At)...)
	}
	for _, s := range t.Surmise {
		for _, c := range s.All {
			out = append(out, c.Path)
		}
	}
	sort.Strings(out)
	return slices.Compact(out)
}

// Pred: the member's level pred for a quality in a sphere ("temperature_here").
func Pred(quality, sphere string) string { return quality + "_" + sphere }

// Carriers: her core's carriers for the table's levels: each reads the member's level atom of its quality and sphere.
func (t *Table) Carriers() []core.Carrier {
	var out []core.Carrier
	for _, l := range t.Levels {
		p := Pred(l.Quality, l.Sphere)
		out = append(out, core.Carrier{Quality: l.Quality, Sphere: l.Sphere, Reads: core.CarrierReads{Member: Member,
			High: map[string]string{p: "high"}, Low: map[string]string{p: "low"}, Fair: map[string]string{p: "fair"}}})
	}
	return out
}
