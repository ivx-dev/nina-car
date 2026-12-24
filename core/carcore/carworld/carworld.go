// Package carworld is her host's one vocabulary of the car's world, and how a package's readings are answered from
// it (s-6cc9d47a, steps/loader-plan.md).
//
// A package that reads the car's world brings no code, no table and no file of readings: its certified host.yaml
// declares, for a verb, the sets of atoms its answer may be, and that declaration is its question. Her host takes
// every atom the verb declares, keeps those that hold now, and answers with them. Her core then takes the answer
// only if it is exactly one of the declared sets (ontolink.ReadAnswer): anything else is no answer, and a judge that
// is not answered does not let the deed go on. So a package is told only what its declaration names, and an atom
// her host cannot tell refuses the package when it is loaded (Tells).
//
// The atoms are the contracts' own (nina-narratives interfaces/car):
//
//	car(parked) car(started) car(driving) car(state_unknown)   car_state.yaml: exactly one holds
//	present(P)                                                 car_cabin.yaml: somebody sits at position P
//	about(T)                                                   the thing the deed is on, in the judge's own word
//
// No atom says that a seat is empty: empty and not known are one to a rule, as the contract has it.
package carworld

import (
	"regexp"
	"slices"
	"time"

	"github.com/nina-ai-dev/nina-car/core/carcore/cabin"
	"github.com/nina-ai-dev/nina-car/core/carcore/carstate"
)

// World is where a snapshot is taken from: the car's state and the cabin, each by one look.
type World struct {
	Car   func() carstate.Look
	Cabin func() cabin.Look
	Now   func() time.Time // nil: the clock
}

// Snapshot is one value of each for one question: the car's state, every seat with its stay, and the thing asked
// about, each source with its name and the age of its last answer. An answer is made from this value alone. (The
// state and the seats are two sources and have no common instant: none is pretended.)
type Snapshot struct {
	At    time.Time
	Car   carstate.Look
	Cabin cabin.Look
	Thing string // her core's frame: the judge's own word for the thing ("" none said)
}

// Snapshot takes one look at each source, and the thing from the frame her core asks with.
func (w *World) Snapshot(frame map[string]any) Snapshot {
	s := Snapshot{At: time.Now(), Car: w.Car(), Cabin: w.Cabin()}
	if w.Now != nil {
		s.At = w.Now()
	}
	s.Thing, _ = frame["thing"].(string)
	return s
}

var (
	atomRe = regexp.MustCompile(`^(car|present|about)\(([a-z][a-z0-9_]*)\)$`)
	states = []string{carstate.Parked, carstate.Started, carstate.Driving, carstate.StateUnknown}
)

// Tells: the atom is one of her vocabulary: she can say of it, with every snapshot, whether it holds.
func Tells(atom string) bool {
	m := atomRe.FindStringSubmatch(atom)
	return m != nil && (m[1] != "car" || slices.Contains(states, m[2]))
}

// Holds: the atom holds in this snapshot. One she cannot tell never holds.
func (s Snapshot) Holds(atom string) bool {
	m := atomRe.FindStringSubmatch(atom)
	if m == nil {
		return false
	}
	switch m[1] {
	case "car":
		return slices.Contains(states, m[2]) && s.Car.State == m[2]
	case "present":
		return s.Cabin.Present(m[2])
	}
	return s.Thing == m[2]
}

// Answer: of the atoms a verb declares (its sets), those that hold, each once, sorted; never nil.
func (s Snapshot) Answer(sets [][]string) []string {
	out := []string{}
	for _, set := range sets {
		for _, a := range set {
			if s.Holds(a) && !slices.Contains(out, a) {
				out = append(out, a)
			}
		}
	}
	slices.Sort(out)
	return out
}
