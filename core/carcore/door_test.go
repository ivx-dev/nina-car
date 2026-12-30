package carcore

import (
	"context"
	"os"
	"testing"
	"time"
)

// A DOOR IS OPENED AT ONCE WHEN ASKED, WHILE THE CAR IS PARKED (the owner, 2026-12-30, s-c1be9513 OWNER-DECISIONS-
// 2026-12-30-night.md; revisor's case A): the Cabin plugin's cabin_open on a door, called as her voice calls it, is
// asked of her director and carried out with no question before it: one deed, no row of a held question (core/
// confirm.go). CONTROL: the same while driving is not done, the Cabin's node answering that it is not parked. And
// what her side does alone with a node that says free while driving, as it is today: carried (D3 turns it over). Seen (2026-12-30, Cabin 0.4.5 from ivx-hvac-plugin main): parked, one deed and no question; driving as
// the node says, refused; driving with a node that says free, her side carries it as well. CAR_CABIN_PLUGIN: the Cabin plugin's folder, as
// installed, with the doors (Cabin 0.4.2 on), read where it is (a private plugin, never copied here); without it:
// skipped.
func TestACarDoorOpensAtOnceWhileParked(t *testing.T) {
	dir := os.Getenv("CAR_CABIN_PLUGIN")
	if dir == "" {
		t.Skip("CAR_CABIN_PLUGIN not set")
	}
	for _, c := range []struct {
		name, state string
		reach       []string // what the Cabin's node answers of the door (its readings.yaml atoms)
		deeds       int
	}{
		{"parked", "PARKED", []string{"reach(free)"}, 1},
		{"driving, as its node says", "DRIVING", []string{"reach(barred)", "because(ready)"}, 0},
		// TODAY her side carries it: parked is the node's word alone (it takes it from State Management, and refuses in
		// its service too). With D3 the plugin names a door's own class and the ontology's car-conditions.yaml bars it
		// in her director: then this case is 0 (revisor, s-c1be9513, 30 Dec 2026)
		{"driving, a node that says free", "DRIVING", []string{"reach(free)"}, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			startCabin(t, false, []string{pluginRoot(t, dir)}, func(cb *cabinRun) {
				cb.carry.reach = func(string) []string { return c.reach }
				cb.sm.say(c.state)
				time.Sleep(2500 * time.Millisecond)
				var card func(context.Context, map[string]any) (string, string)
				for _, x := range cb.c.K.PackageTools("voice") {
					if x.Domain == "cabin_management" {
						card = x.Call
					}
				}
				if card == nil {
					t.Fatal("the Cabin plugin's card is not hers")
				}
				st, text := card(context.Background(), map[string]any{"intent": "CABIN_OPEN", "opening": "driver's door"})
				time.Sleep(1500 * time.Millisecond)
				held := len(rows(t, cb.home, "confirm", "held")) + len(rows(t, cb.home, "confirm", "asked"))
				var all int
				for _, kind := range []string{"held", "asked", "card", "question", "answered"} {
					all += len(rows(t, cb.home, "confirm", kind))
				}
				t.Logf("%s: status %s (%d chars), deeds %v, rows of a question %d", c.state, st, len(text), cb.carry.deeds, all)
				if got := cb.carry.count(); got != c.deeds {
					t.Errorf("%s: %d deeds, want %d (%s)", c.state, got, c.deeds, st)
				}
				if c.name == "parked" && (held > 0 || all > 0 || st != "ok" && st != "done") {
					t.Errorf("parked: not done at once (%s, %d rows of a question)", st, all)
				}
			})
		})
	}
}
