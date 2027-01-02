package carcore

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/nina-ai-dev/nina-core/dialoguegate"
)

// A note can start and finish while the inventory of deeds is being read.
func TestAnotherTurnDuringTheLookForAMissedDeed(t *testing.T) {
	for _, next := range []string{"nothing", "person", "note", "cut"} {
		t.Run(next, func(t *testing.T) {
			r := newLaterRig()
			var notes []string
			u := &promised{l: r.laters, car: func() string { return "driving" }, log: r.log, now: func() time.Time { return r.at }, back: func() {}, say: func(string) {}, more: func(string) bool { return true }, note: func(s string) { notes = append(notes, s) }}
			done := func() { u.hears(map[string]any{"ev": "reply_done", "said": "All right."}) }
			u.can = func(context.Context) []dialoguegate.Doable {
				switch next {
				case "note", "person":
					u.hears(map[string]any{"ev": "turn", "text": "Something else.", "note": next == "note"})
					done()
				case "cut":
					u.hears(map[string]any{"ev": "cut"})
				}
				return []dialoguegate.Doable{{Tool: "cabin_open", Deed: "open", Class: "window", Thing: "driver's window"}}
			}
			u.hears(map[string]any{"ev": "turn", "text": "Open my window."})
			done()
			r.at = r.at.Add(time.Second + promisedSettle)
			u.beat()
			u.beat()
			if next == "nothing" {
				if len(notes) != 1 || !strings.Contains(notes[0], "cabin_open") {
					t.Error(notes)
				}
			} else if len(notes) != 0 {
				t.Errorf("superseded order: %q", notes)
			}
		})
	}
}
