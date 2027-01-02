package carcore

import (
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A ROAD THAT BECOMES BUSY BREAKS HER TALK OFF, AND A CALM ONE OFFERS IT BACK, ONCE: her rules decide, from the car's own
// signals and her own voice. CONTROLS: she is silent, or says an urgent note: nothing is broken off and nothing offered;
// a road lost and back the same is no news.
func TestABusyRoadBreaksHerTalkOff(t *testing.T) {
	stateRun(t, shipped(t, true), startHome(t), func(cb *cabinRun) {
		var talks atomic.Bool
		cb.c.talk.heard.Store(talks.Load)
		stopped := make(chan struct{}, 8)
		cb.c.turn.stop = func() error { stopped <- struct{}{}; talks.Store(false); return nil }
		notes := cb.notes()
		cb.parked("DRIVING", "driving")
		calm(cb, true)
		cb.quiet()
		turn := func(text string, note bool) {
			cb.c.hears(map[string]any{"ev": "turn", "turn": text, "text": text, "note": note})
		}
		broken := func() bool {
			select {
			case <-stopped:
				return true
			case <-time.After(2 * time.Second):
				return false
			}
		}
		for _, c := range []struct {
			name  string
			turn  string
			note  bool
			talks bool
			want  bool
		}{
			{"silent", "tell me of the lake", false, false, false},
			{"an urgent note", "NOTE (urgent): the brakes", true, true, false},
			{"her talk", "tell me of the lake", false, true, true},
			{"a note that may wait", "NOTE (important): your agenda", true, true, true},
		} {
			turn(c.turn, c.note)
			talks.Store(c.talks)
			calm(cb, false)
			if got := broken(); got != c.want {
				t.Errorf("%s, the road becomes busy: broken off %v, want %v", c.name, got, c.want)
			}
			if got := notes(500 * time.Millisecond); len(got) != 0 {
				t.Errorf("%s: offered while the road is busy: %q", c.name, got)
			}
			if c.want { // lost, and busy again: she talks again by then, and it is no news
				talks.Store(true)
				cb.put("Vehicle.ADAS.ABS.IsEngaged", nil)
				cb.put("Vehicle.ADAS.ABS.IsEngaged", true)
				if broken() {
					t.Errorf("%s: a road read busy again broke her off", c.name)
				}
			}
			talks.Store(false)
			calm(cb, true)
			cb.quiet() // the next question: what was held is given back with it
			got := notes(time.Second)
			if offered := slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, "important: You stopped") }); offered != c.want || len(got) > 1 {
				t.Errorf("%s, calm again: %q, want it offered back: %v", c.name, got, c.want)
			}
			cb.quiet()
			if got := notes(500 * time.Millisecond); len(got) != 0 {
				t.Errorf("%s: offered back again: %q", c.name, got)
			}
		}
		if n := strings.Count(fmt.Sprint(rows(t, cb.home, "ontology", "crossing")), "went_busy"); n < 4 {
			t.Errorf("the edge was told %d times", n)
		}
	})
}
