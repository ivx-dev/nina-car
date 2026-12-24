package carworld

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"
	"github.com/nina-ai-dev/nina-car/core/carcore/cabin"
	"github.com/nina-ai-dev/nina-car/core/carcore/carstate"
	"gopkg.in/yaml.v3"
)

// seated: a cabin's look with the rear as said ("": the observer never told of it).
func seated(rear string) cabin.Look {
	l := cabin.Look{Source: "simulated", Answers: true, Seats: []cabin.Seat{{Position: "driver_seat", Occupancy: cabin.Taken, Episode: 7}}}
	switch rear {
	case cabin.Taken:
		l.Seats = append(l.Seats, cabin.Seat{Position: "rear_seat", Occupancy: cabin.Taken, Episode: 9})
	case cabin.Empty, cabin.NotKnown:
		l.Seats = append(l.Seats, cabin.Seat{Position: "rear_seat", Occupancy: rear})
	}
	return l
}

func snap(state, rear, thing string) Snapshot {
	w := &World{Car: func() carstate.Look { return carstate.Look{State: state, Source: carstate.SourceSM} },
		Cabin: func() cabin.Look { return seated(rear) }}
	frame := map[string]any{"deed": "set", "class": "heating"}
	if thing != "" {
		frame["thing"] = thing
	}
	return w.Snapshot(frame)
}

// Her vocabulary: the car's four states and no other, a position, a thing; and nothing else that looks like an atom.
func TestWhatSheCanTell(t *testing.T) {
	for _, a := range []string{"car(parked)", "car(started)", "car(driving)", "car(state_unknown)", "present(rear_seat)", "about(driver_air)"} {
		if !Tells(a) {
			t.Errorf("%s is hers to tell", a)
		}
	}
	for _, a := range []string{"car(flying)", "car()", "empty(rear_seat)", "own_thing", "present(rear_seat, driver_seat)", "present(Rear)",
		" about(x)", "about(x) ", "level_in(noise,rear,high)", "assigned(v1,rear_seat)", ""} {
		if Tells(a) {
			t.Errorf("%q is taken as one she can tell", a)
		}
		if snap(carstate.Parked, cabin.Taken, "x").Holds(a) {
			t.Errorf("%q holds, and she cannot tell it", a)
		}
	}
}

// What holds: exactly one state of the car; a position only by a stay that stands (empty, not known, never told of
// and taken without a stay are all not present); the thing of the frame and no other.
func TestWhatHolds(t *testing.T) {
	for _, state := range states {
		s := snap(state, cabin.Empty, "")
		var held []string
		for _, x := range states {
			if s.Holds("car(" + x + ")") {
				held = append(held, x)
			}
		}
		if !slices.Equal(held, []string{state}) {
			t.Errorf("the car is %s, and what holds of its state is %v", state, held)
		}
	}
	if snap("a word of nobody", cabin.Empty, "").Holds("car(a word of nobody)") {
		t.Error("a state that is none of the four holds")
	}
	for rear, want := range map[string]bool{cabin.Taken: true, cabin.Empty: false, cabin.NotKnown: false, "": false} {
		if got := snap(carstate.Parked, rear, "").Holds("present(rear_seat)"); got != want {
			t.Errorf("the rear %q: present %v", rear, got)
		}
	}
	noStay := Snapshot{Cabin: cabin.Look{Seats: []cabin.Seat{{Position: "rear_seat", Occupancy: cabin.Taken}}}}
	if noStay.Holds("present(rear_seat)") {
		t.Error("taken with no stay is present")
	}
	if s := snap(carstate.Parked, cabin.Taken, "rear_air"); !s.Holds("about(rear_air)") || s.Holds("about(driver_air)") || !s.Holds("present(driver_seat)") {
		t.Errorf("the thing and the driver's seat: %+v", s)
	}
	if snap(carstate.Parked, cabin.Taken, "").Holds("about()") {
		t.Error("no thing said, and it is about something")
	}
}

// The answer is made of the atoms the verb declares and of no other, each once, whatever else holds.
func TestTheAnswerIsOfWhatIsDeclared(t *testing.T) {
	s := snap(carstate.Parked, cabin.Taken, "rear_air")
	got := s.Answer([][]string{{"about(rear_air)"}, {"about(rear_air)", "car(driving)"}, {"about(driver_air)"}})
	if fmt.Sprint(got) != "[about(rear_air)]" {
		t.Errorf("declared: a thing and driving; answered %v (the car is parked, somebody sits in the rear)", got)
	}
	if got = s.Answer([][]string{{"car(driving)"}}); got == nil || len(got) != 0 {
		t.Errorf("nothing of what is declared holds: %v", got)
	}
	if got = s.Answer(nil); got == nil || len(got) != 0 {
		t.Errorf("nothing declared: %v", got)
	}
}

// The stand-in that judges by the car's world (port/testjudge/steward) declares what it reads by families (the
// runtime's second form): of its zones exactly one, and somebody in the rear or not. Every atom it asks about is one
// she can tell, and for each of its zones, whoever sits in the rear, what she answers is an answer of its families,
// as the runtime itself reads it (revisor: written as sets, a declaration is the product of what it asks; with three
// sets the driver's air was refused whenever somebody sat in the rear). With no zone said, or one it has no word
// for, it is no answer: the deed does not go on.
func TestTheStewardsAnswersAreAnswersOfItsFamilies(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "port", "testjudge", "steward", "rules", "build", "host.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var host struct {
		Readings *ontolink.Readings `yaml:"readings"`
	}
	if err := yaml.Unmarshal(raw, &host); err != nil {
		t.Fatal(err)
	}
	const verb = "STEWARD_JUDGE"
	asked := host.Readings.Asked(verb)
	if len(host.Readings.Verbs) != 0 || !host.Readings.Has(verb) || len(asked) != 3 {
		t.Fatalf("its declaration: by families, three atoms; got %+v, asked %v", host.Readings, asked)
	}
	for _, a := range asked {
		if !Tells(a) {
			t.Errorf("it asks about %s, which she cannot tell", a)
		}
	}
	b := &ontolink.Bridge{Readings: host.Readings}
	one := func(answer []string) bool {
		out, _ := json.Marshal(map[string]any{"atoms": answer})
		_, err := b.ReadAnswer(verb, out)
		return err == nil
	}
	want := map[string]string{
		"driver_air taken": "[about(driver_air) present(rear_seat)]", "driver_air empty": "[about(driver_air)]",
		"driver_air not_known": "[about(driver_air)]", "driver_air ": "[about(driver_air)]",
		"rear_air taken": "[about(rear_air) present(rear_seat)]", "rear_air empty": "[about(rear_air)]",
		"rear_air not_known": "[about(rear_air)]", "rear_air ": "[about(rear_air)]",
	}
	for _, state := range states {
		for key, w := range want {
			var thing, rear string
			fmt.Sscanf(key, "%s %s", &thing, &rear)
			got := snap(state, rear, thing).Answer([][]string{asked})
			if fmt.Sprint(got) != w || !one(got) {
				t.Errorf("the car %s, %s, the rear %q: answered %v (an answer of its families: %v), want %s", state, thing, rear, got, one(got), w)
			}
		}
		for _, rear := range []string{cabin.Taken, cabin.Empty} {
			if got := snap(state, rear, "").Answer([][]string{asked}); one(got) {
				t.Errorf("no zone said, the rear %s: %v is an answer of its families", rear, got)
			}
			if got := snap(state, rear, "passenger_air").Answer([][]string{asked}); one(got) {
				t.Errorf("a zone it has no word for, the rear %s: %v is an answer of its families", rear, got)
			}
		}
	}
	if one([]string{"about(driver_air)", "about(rear_air)"}) { // CONTROL: the runtime's check is a check
		t.Error("two zones at once is an answer of its families")
	}
}

// A snapshot is one value of each, taken once: what is answered afterwards does not move with the sources.
func TestASnapshotIsOneValueOfEach(t *testing.T) {
	state, rear, looks := carstate.Parked, cabin.Taken, 0
	now := time.Unix(1700000000, 0)
	w := &World{Now: func() time.Time { return now },
		Car: func() carstate.Look {
			looks++
			return carstate.Look{State: state, Source: carstate.SourceSM, Age: 40 * time.Millisecond}
		},
		Cabin: func() cabin.Look { looks++; return seated(rear) }}
	s := w.Snapshot(map[string]any{"thing": "rear_air", "position": "driver_seat"})
	state, rear = carstate.Driving, cabin.Empty
	if looks != 2 || !s.Holds("car(parked)") || !s.Holds("present(rear_seat)") || s.Holds("car(driving)") || !s.At.Equal(now) ||
		s.Car.Source != carstate.SourceSM || s.Car.Age != 40*time.Millisecond || s.Cabin.Source != "simulated" {
		t.Errorf("%d looks; the snapshot %+v", looks, s)
	}
	for i := 0; i < 5; i++ {
		s.Answer([][]string{{"car(parked)", "present(rear_seat)"}})
	}
	if looks != 2 {
		t.Errorf("answering looked again: %d looks", looks)
	}
}
