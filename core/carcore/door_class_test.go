package carcore

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// HER RULES KNOW A DOOR FROM A WINDOW, with one verb over both: the class of the one that is called decides (things: kinds:). Each
// of the car's states, on the real image; the Cabin's node says free to everything here, so what is refused is refused by her rules
// alone (nina-narratives ontology/fields/car-conditions.yaml). Needs a Cabin later than 0.4.9 and a nina-core that tells her rules the car's
// state with each deed. CAR_CABIN_PLUGIN as in door_test.go.
func TestHerRulesKnowADoorFromAWindow(t *testing.T) {
	dir := os.Getenv("CAR_CABIN_PLUGIN")
	if dir == "" {
		t.Skip("CAR_CABIN_PLUGIN not set")
	}
	startCabin(t, false, []string{pluginRoot(t, dir)}, func(cb *cabinRun) {
		cb.carry.reach = func(string) []string { return []string{"reach(free)"} }
		var card func(context.Context, map[string]any) (string, string)
		for _, x := range cb.c.K.PackageTools("voice") {
			if x.Domain == "cabin_management" {
				card = x.Call
			}
		}
		if card == nil {
			t.Fatal("the Cabin plugin's card is not hers")
		}
		for _, s := range []string{"PARKED", "READY", "DRIVING", "RUNNING"} { // RUNNING says nothing of how the car stands: not known
			cb.sm.say(s)
			time.Sleep(2500 * time.Millisecond)
			for _, c := range []struct {
				verb, opening, class string
				goes                 []string
			}{
				{"CABIN_OPEN", "driver's door", "door", []string{"PARKED"}},
				{"CABIN_OPEN", "trunk", "door", []string{"PARKED"}},
				{"CABIN_OPEN", "hood", "door", []string{"PARKED"}},
				{"CABIN_CLOSE", "driver's door", "door", []string{"PARKED"}},
				{"CABIN_CLOSE", "all doors", "door", []string{"PARKED"}},
				{"CABIN_OPEN", "driver's window", "window", []string{"PARKED", "READY", "DRIVING"}},
				{"CABIN_OPEN", "roof", "window", []string{"PARKED", "READY", "DRIVING"}},
				{"CABIN_CLOSE", "driver's window", "window", []string{"PARKED", "READY", "DRIVING", "RUNNING"}},
			} {
				before := cb.carry.count()
				args := map[string]any{"opening": c.opening, "device": c.opening} // device: as her port's call has it (port/deed.go)
				_, class, _ := cb.c.K.PackageDeed("cabin_management", c.verb, args)
				args["intent"] = c.verb
				st, text := card(context.Background(), args)
				time.Sleep(300 * time.Millisecond)
				went := cb.carry.count() > before
				t.Logf("%-8s %-12s %-16s %-7s went=%-5v %s | %s", s, c.verb, c.opening, class, went, st, strings.ReplaceAll(text, "\n", " "))
				if went != slices.Contains(c.goes, s) || class != c.class {
					t.Errorf("%s %s %s: a %s, went %v", s, c.verb, c.opening, class, went)
				}
			}
		}
	})
}
