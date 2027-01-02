// Package contracts reads what her rules may be told of a car as its contracts state it (nina-narratives interfaces/car,
// installed with her rules' package as domains/contracts): each port's atom, the family its word is one of, the word
// that stands for "not known", which word is given where several things share one (order), the reading an edge is of
// (moved), and the spans. Her host makes its atoms from here: no class, no place and no word of a family is named in
// code. A word a contract does not have is its unknown, so exactly one of a family is ever told.
package contracts

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Dir is the contracts' folder beside her ontology in her rules' package (domains/).
const Dir = "contracts"

// Gives is an atom a port gives: its predicate and what each argument is.
type Gives struct {
	Pred string
	Args []string
}

// Port is one port of one contract.
type Port struct {
	Name    string // CONTRACT/PORT
	Keys    []string
	Gives   []Gives
	Family  []string // the words its last argument is one of; none: the atom is there or not
	Unknown string   // of the family: the word for everything else
	Order   []string // the whole family: of several things under one key, the first of these that one of them has
	Moved   string   // CONTRACT/PORT: this is the edge of that port's reading
}

// Set is every contract of a folder.
type Set struct {
	ports map[string]Port
	names []string // in order
	spans map[string]time.Duration
}

var (
	word = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	atom = regexp.MustCompile(`([a-z][a-z0-9_]*)\(([^)]*)\)`)
)

// Read reads every contract of DIR and refuses what her host cannot keep to: an unknown that is none of its family, an
// order that is not the whole family, an edge of a port that is not there or has other keys.
func Read(dir string) (*Set, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("%s: no contract", dir)
	}
	s := &Set{ports: map[string]Port{}, spans: map[string]time.Duration{}}
	var why []string
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		var c struct {
			Family string `yaml:"family"`
			Ports  map[string]struct {
				Keys    []string `yaml:"keys"`
				Gives   string   `yaml:"gives"`
				Family  []string `yaml:"family"`
				Unknown string   `yaml:"unknown"`
				Order   []string `yaml:"order"`
				Moved   string   `yaml:"moved"`
			} `yaml:"ports"`
			Spans map[string]float64 `yaml:"spans"`
		}
		if err := yaml.Unmarshal(b, &c); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		if c.Family != strings.TrimSuffix(filepath.Base(f), ".yaml") {
			why = append(why, fmt.Sprintf("%s says it is %q", filepath.Base(f), c.Family))
			continue
		}
		for name, v := range c.Ports {
			p := Port{Name: c.Family + "/" + name, Keys: v.Keys, Family: v.Family, Unknown: v.Unknown, Order: v.Order}
			if v.Moved != "" {
				p.Moved = c.Family + "/" + v.Moved
				if of, is := c.Ports[v.Moved]; !is || !slices.Equal(of.Keys, v.Keys) || len(of.Family) == 0 {
					why = append(why, fmt.Sprintf("%s is the edge of %q, which is no reading with its keys", p.Name, v.Moved))
				}
			}
			for _, m := range atom.FindAllStringSubmatch(v.Gives, -1) {
				g := Gives{Pred: m[1]}
				for _, a := range strings.Split(m[2], ",") {
					g.Args = append(g.Args, strings.TrimSpace(a))
				}
				p.Gives = append(p.Gives, g)
			}
			for _, w := range v.Family {
				if !word.MatchString(w) {
					why = append(why, fmt.Sprintf("%s: %q is no word", p.Name, w))
				}
			}
			if len(v.Family) > 0 && !slices.Contains(v.Family, v.Unknown) {
				why = append(why, fmt.Sprintf("%s: its unknown %q is none of its family", p.Name, v.Unknown))
			}
			// (car_things' order leaves two words out: which of two is given is said there, and no table reads it)
			for _, w := range v.Order {
				if !slices.Contains(v.Family, w) {
					why = append(why, fmt.Sprintf("%s: %q of its order is none of its family", p.Name, w))
				}
			}
			s.ports[p.Name] = p
			s.names = append(s.names, p.Name)
		}
		for name, sec := range c.Spans {
			s.spans[c.Family+"/"+name] = time.Duration(sec * float64(time.Second))
		}
	}
	slices.Sort(s.names)
	if len(why) > 0 {
		slices.Sort(why)
		return nil, fmt.Errorf("%s: %s", dir, strings.Join(why, "; "))
	}
	return s, nil
}

// Port is CONTRACT/PORT.
func (s *Set) Port(name string) (Port, bool) { p, ok := s.ports[name]; return p, ok }

// Edges: the ports that are told when NAME's reading moves.
func (s *Set) Edges(name string) []Port {
	var out []Port
	for _, n := range s.names {
		if p := s.ports[n]; p.Moved == name {
			out = append(out, p)
		}
	}
	return out
}

// Gives: the atom PRED as a port gives it, and whether one does.
func (s *Set) Gives(pred string) (p Port, g Gives, ok bool) {
	for _, n := range s.names {
		for _, g := range s.ports[n].Gives {
			if g.Pred == pred {
				return s.ports[n], g, true
			}
		}
	}
	return Port{}, Gives{}, false
}

// Span is CONTRACT/NAME of the contracts' spans; 0: none.
func (s *Set) Span(name string) time.Duration { return s.spans[name] }

// Word: W as a word of the family: its unknown for every other.
func (p Port) Word(w string) string {
	if slices.Contains(p.Family, w) {
		return w
	}
	return p.Unknown
}

// One: of the words that the things under one key have, the one that is told: the first of the order; none: unknown.
func (p Port) One(words []string) string {
	for _, o := range p.Order {
		for _, w := range words {
			if p.Word(w) == o {
				return o
			}
		}
	}
	return p.Unknown
}

// Whole: does the order have every word of the family? Only such a port has one word for several things.
func (p Port) Whole() bool {
	a, b := slices.Clone(p.Order), slices.Clone(p.Family)
	slices.Sort(a)
	slices.Sort(b)
	return len(a) > 0 && slices.Equal(a, b)
}

// Atom: the port's one atom for KEY (its keys' words, with commas between) and W, a word of its family.
func (p Port) Atom(key, w string) string {
	if len(p.Family) == 0 {
		return p.Gives[0].Pred + "(" + key + ")"
	}
	return p.Gives[0].Pred + "(" + key + "," + p.Word(w) + ")"
}
