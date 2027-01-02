// Package contracts reads what her rules may be told of a car as its contracts state it (nina-narratives interfaces/car,
// installed with her rules' package as domains/contracts): each port's atom, the family its word is one of, the word
// that stands for "not known", which word is given where several things share one (order), the reading an edge is of
// (moved), and the spans. Her host makes its atoms from here: no class, no place and no word of a family is named in
// code. A word a contract does not have is its unknown, so exactly one of a family is ever told.
package contracts

import (
	"fmt"
	"maps"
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
	Alike   bool     // ... and without an order: their word where every one of them has the same, else its unknown
	Moved   string   // CONTRACT/PORT: this is the edge of that port's reading
	Looks   string   // CONTRACT/PORT: that reading is looked at again, for every key it has,
	When    string   // ... when this one (CONTRACT/PORT) becomes another
	ToldFor []string // the keys it is told for with every question
	To      []string // ... when its word becomes one of these; none: any other word
	// of a port that a person's words tell (Turn)
	Means string            // when it is told, for her voice's model
	Words map[string][]Word // each key's words
	From  map[string]string // the contract a key's words are the family of, where they are another's
	Of    string            // CONTRACT/PORT: the reading that is spoken of, with the same keys
	With  []string          // CONTRACT/PORT: readings told with it, for the same key
}

// Word is one word of a key, and what it is ("": its name says it).
type Word struct{ Word, Is string }

// Turn is the contract of what a person's words tell (the one that names a tool): its ports, and what her rules conclude
// that is for a person to hear, with each one's weight.
type Turn struct {
	Tool  string
	Ports []Port
	Says  map[string]string
}

// Set is every contract of a folder.
type Set struct {
	ports map[string]Port
	names []string // in order
	spans map[string]time.Duration
	turn  *Turn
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
			Family string            `yaml:"family"`
			Tool   string            `yaml:"tool"`
			Says   map[string]string `yaml:"says"`
			Ports  map[string]struct {
				Keys    []string `yaml:"keys"`
				Gives   string   `yaml:"gives"`
				Family  []string `yaml:"family"`
				Unknown string   `yaml:"unknown"`
				Order   []string `yaml:"order"`
				Several string   `yaml:"several"`
				Moved   string   `yaml:"moved"`
				Looks   string   `yaml:"looks"`
				When    string   `yaml:"when"`
				To      []string `yaml:"to"`
				ToldFor []string `yaml:"told_for"`
				Means   string   `yaml:"means"`
				Of      string   `yaml:"of"`
				With    []string `yaml:"with"`
				Words   map[string]yaml.Node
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
			p := Port{Name: c.Family + "/" + name, Keys: v.Keys, Family: v.Family, Unknown: v.Unknown, Order: v.Order, Alike: v.Several == "alike", To: v.To, ToldFor: v.ToldFor, Means: v.Means, Of: v.Of, With: v.With}
			if c.Tool != "" {
				p.Words, p.From = map[string][]Word{}, map[string]string{}
				for key, n := range v.Words {
					var is map[string]string
					if n.Kind == yaml.ScalarNode {
						p.From[key] = n.Value
					} else if err := n.Decode(&is); err != nil {
						why = append(why, fmt.Sprintf("%s: the words of %s: %v", p.Name, key, err))
					}
					for w, what := range is {
						p.Words[key] = append(p.Words[key], Word{w, what})
					}
				}
			}
			if v.Moved != "" {
				p.Moved = c.Family + "/" + v.Moved
				if of, is := c.Ports[v.Moved]; !is || !slices.Equal(of.Keys, v.Keys) || len(of.Family) == 0 {
					why = append(why, fmt.Sprintf("%s is the edge of %q, which is no reading with its keys", p.Name, v.Moved))
				} else if slices.ContainsFunc(v.To, func(w string) bool { return !slices.Contains(of.Family, w) || w == of.Unknown }) {
					why = append(why, fmt.Sprintf("%s: %v are not words that %q becomes", p.Name, v.To, v.Moved))
				}
			}
			if v.Looks != "" || v.When != "" {
				p.Looks, p.When = c.Family+"/"+v.Looks, v.When
				if of, is := c.Ports[v.Looks]; !is || !slices.Equal(of.Keys, v.Keys) || len(of.Family) == 0 || v.When == "" {
					why = append(why, fmt.Sprintf("%s looks again at %q when %q, which is no reading with its keys and a moment", p.Name, v.Looks, v.When))
				}
			}
			for _, m := range atom.FindAllStringSubmatch(v.Gives, -1) {
				g := Gives{Pred: m[1]}
				for _, a := range strings.Split(m[2], ",") {
					g.Args = append(g.Args, strings.TrimSpace(a))
				}
				p.Gives = append(p.Gives, g)
			}
			if word.MatchString(v.Gives) { // an atom that says it all by its name
				p.Gives = []Gives{{Pred: v.Gives}}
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
		if c.Tool != "" {
			if s.turn != nil {
				why = append(why, fmt.Sprintf("%s and %s both name a tool", s.turn.Tool, c.Tool))
			}
			s.turn = &Turn{Tool: c.Tool, Says: c.Says}
			for _, n := range slices.Sorted(maps.Keys(c.Ports)) {
				s.turn.Ports = append(s.turn.Ports, s.ports[c.Family+"/"+n])
			}
		}
		for name, sec := range c.Spans {
			s.spans[c.Family+"/"+name] = time.Duration(sec * float64(time.Second))
		}
	}
	slices.Sort(s.names)
	why = append(why, s.spoken()...)
	if len(why) > 0 {
		slices.Sort(why)
		return nil, fmt.Errorf("%s: %s", dir, strings.Join(why, "; "))
	}
	return s, nil
}

// spoken fills in the words the turn's ports take from other contracts, and says what is wrong with them.
func (s *Set) spoken() (why []string) {
	if s.turn == nil {
		return nil
	}
	for i := range s.turn.Ports {
		p := &s.turn.Ports[i]
		bad := func(format string, a ...any) { why = append(why, p.Name+": "+fmt.Sprintf(format, a...)) }
		for key, from := range p.From {
			for _, w := range s.ports[from].Family {
				p.Words[key] = append(p.Words[key], Word{Word: w})
			}
			p.From[key], _, _ = strings.Cut(from, "/")
		}
		for _, key := range p.Keys {
			if len(p.Words[key]) == 0 {
				bad("no words for %s", key)
			}
			for _, w := range p.Words[key] {
				if !word.MatchString(w.Word) {
					bad("%q is no word", w.Word)
				}
			}
			slices.SortFunc(p.Words[key], func(a, b Word) int { return strings.Compare(a.Word, b.Word) })
		}
		if len(p.Gives) != 1 || len(p.Keys) == 0 || !slices.Equal(p.Gives[0].Args, p.Keys) || p.Means == "" {
			bad("one atom of its keys, and what it means")
		}
		if of, ok := s.ports[p.Of]; p.Of != "" && (!ok || len(p.Keys) == 0 || !slices.Equal(of.Keys, p.Keys[:len(p.Keys)-1])) {
			bad("%q is no reading of its keys", p.Of)
		}
		for _, n := range p.With {
			if w, ok := s.ports[n]; !ok || !slices.Equal(w.Keys, p.Keys) || len(w.Family) == 0 {
				bad("%q is no reading of its keys", n)
			}
		}
		s.ports[p.Name] = *p
	}
	return why
}

// Turn: what a person's words tell, nil: no contract says.
func (s *Set) Turn() *Turn { return s.turn }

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

// Looks: the ports by which NAME's reading is looked at again when another becomes another.
func (s *Set) Looks(name string) []Port {
	var out []Port
	for _, n := range s.names {
		if p := s.ports[n]; p.Looks == name {
			out = append(out, p)
		}
	}
	return out
}

// Becomes: is it told when the reading is W now, and was WAS the last time it was known ("": never)?
func (p Port) Becomes(was, w string) bool {
	return was != "" && was != w && (len(p.To) == 0 || slices.Contains(p.To, w))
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
	if p.Alike {
		if len(words) == 0 || slices.ContainsFunc(words, func(w string) bool { return w != words[0] }) {
			return p.Unknown
		}
		return p.Word(words[0])
	}
	for _, o := range p.Order {
		for _, w := range words {
			if p.Word(w) == o {
				return o
			}
		}
	}
	return p.Unknown
}

// Whole: has it one word for several things: an order with every word of the family, or the word they all have?
func (p Port) Whole() bool {
	if p.Alike {
		return len(p.Order) == 0
	}
	a, b := slices.Clone(p.Order), slices.Clone(p.Family)
	slices.Sort(a)
	slices.Sort(b)
	return len(a) > 0 && slices.Equal(a, b)
}

// Atom: the port's one atom for KEY (its keys' words, with commas between) and W, a word of its family.
func (p Port) Atom(key, w string) string {
	switch {
	case len(p.Family) > 0 && key == "":
		return p.Gives[0].Pred + "(" + p.Word(w) + ")"
	case len(p.Family) == 0 && key == "":
		return p.Gives[0].Pred
	case len(p.Family) == 0:
		return p.Gives[0].Pred + "(" + key + ")"
	}
	return p.Gives[0].Pred + "(" + key + "," + p.Word(w) + ")"
}
