package carcore

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A DOOR OPEN ON THE WAY IS SAID ONCE, by her one warning gate (ontology/policy/concern) and with nobody having spoken
// of it: when the car sets off with it, not again at the next light, and again when it was shut and opens once more.
// CONTROLS: parked, nothing; the third time on one drive, nothing, for the contact comes and goes.
// Of an image from before the gate there is nothing to test here.
func TestADoorOpenOnTheWayIsSaidOnce(t *testing.T) {
	stateRun(t, faultRules(t), startHome(t), func(cb *cabinRun) {
		if len(cb.c.dom.LookAgain(carMode)) == 0 {
			t.Skip("these rules have no gate")
		}
		notes := cb.notes()
		calm(cb, true)
		cb.parked("PARKED", "parked")
		cb.all(frontDoors, "IsOpen", false)
		cb.all(rearDoors, "IsOpen", true)
		cb.quiet()
		for _, x := range []struct {
			name string
			do   func()
			said int
		}{
			{"CONTROL: parked", func() {}, 0},
			{"it sets off", func() { cb.parked("DRIVING", "driving") }, 1},
			{"at a light and on", func() { cb.parked("READY", "started"); cb.parked("DRIVING", "driving") }, 0},
			{"shut", func() { cb.all(rearDoors, "IsOpen", false) }, 0},
			{"open again", func() { cb.all(rearDoors, "IsOpen", true) }, 1},
			{"CONTROL: it comes and goes", func() { cb.all(rearDoors, "IsOpen", false); cb.all(rearDoors, "IsOpen", true) }, 0},
			{"another door", func() { cb.all(frontDoors, "IsOpen", true) }, 1},
		} {
			x.do()
			got := notes(5 * time.Second)
			if len(got) != x.said {
				t.Errorf("%s: %q, want %d", x.name, got, x.said)
			}
			for _, n := range got {
				if !strings.HasPrefix(n, "urgent: ") || !strings.Contains(n, "door") {
					t.Errorf("%s: %q, want a grave word of the door", x.name, n)
				}
			}
		}
	})
}

// A GRAVE WORD BREAKS HER OWN TALK OFF, AND IT IS OFFERED BACK, ONCE. CONTROL: a door that is no matter in a parked car
// breaks nothing off.
func TestAGraveWordBreaksHerTalkOff(t *testing.T) {
	stateRun(t, faultRules(t), startHome(t), func(cb *cabinRun) {
		if len(cb.c.dom.LookAgain(carMode)) == 0 {
			t.Skip("these rules have no gate")
		}
		var talks atomic.Bool
		cb.c.talk.heard.Store(talks.Load)
		stopped := make(chan struct{}, 8)
		cb.c.turn.stop = func() error { stopped <- struct{}{}; talks.Store(false); return nil }
		notes := cb.notes()
		calm(cb, true)
		cb.parked("PARKED", "parked")
		cb.all(rearDoors, "IsOpen", false)
		cb.quiet()
		talks.Store(true)
		cb.all(rearDoors, "IsOpen", true)
		if got := notes(3 * time.Second); len(got) != 0 || len(stopped) != 0 {
			t.Errorf("CONTROL: parked: %q, broken off %d times", got, len(stopped))
		}
		cb.parked("DRIVING", "driving")
		got := notes(5 * time.Second)
		if len(stopped) != 1 {
			t.Errorf("her talk was broken off %d times", len(stopped))
		}
		cb.quiet()
		got = append(got, notes(3*time.Second)...)
		if len(got) != 2 || !strings.HasPrefix(got[0], "urgent: ") || !strings.HasPrefix(got[1], "important: You stopped") {
			t.Errorf("%q, want the door, and then her talk offered back", got)
		}
	})
}
