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
// with a node that says free while driving her own rules bar it, since the plugin says that a door is a door (things:
// kinds:; until Cabin 0.4.9 all it has were openings, and her side carried this). CAR_CABIN_PLUGIN: the Cabin plugin's folder, as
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
		// her rules bar it whatever its node says (nina-narratives ontology/fields/car-conditions.yaml)
		{"driving, a node that says free", "DRIVING", []string{"reach(free)"}, 0},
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
				st, text := card(context.Background(), map[string]any{"intent": "CABIN_OPEN", "opening": "driver's door", "device": "driver's door"}) // device: as her port's call has it (port/deed.go)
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
