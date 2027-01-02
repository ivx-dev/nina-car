package carcore

import (
	"context"
	"strings"
	"testing"

	nr "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_routines"
)

// The page still shows the kept schedule while the voice reads back a
// revision. Turning on that row cannot accept the unconfirmed revision.
func TestTurningOnTheDisplayedRoutineDoesNotAcceptASpokenChange(t *testing.T) {
	runningCar(t, startHome(t), []string{shipped(t, true)}, func(c *Car) {
		c.steps.agent, c.steps.deeds = &carPlugins{}, carDeeds
		tool := voiceTools(nil, c.K, c.steps, nil).Funcs["home_routines"]
		say := func(args map[string]any) {
			t.Helper()
			if o := tool(context.Background(), args); o["status"] != "done" {
				t.Fatalf("voice: %v", o)
			}
		}
		say(proposed(heatIt, nil))
		say(map[string]any{"intent": "KEEP"})
		say(map[string]any{"intent": "OFF", "name": "morning heating"})
		card := &routinesCard{items: c.steps.items}
		row := card.state().Routines[0]
		if row.On || !strings.Contains(row.When, "07:30") {
			t.Fatal(row)
		}
		say(proposed(heatIt, map[string]any{"intent": "CHANGE", "at": "07:00"}))
		if ans := card.pressed(&nr.RoutinePressed{Id: row.Id, Press: nr.RoutinePress_RoutinePress_ROUTINE_ON}, c.K.RoutineButton); !ans.Done {
			t.Fatal(ans)
		}
		got := card.state().Routines[0]
		if !got.On || got.When != row.When {
			t.Fatalf("turning on %q kept %q", row.When, got.When)
		}
		say(map[string]any{"intent": "KEEP"})
		if got := card.state().Routines[0]; !got.On || !strings.Contains(got.When, "07:00") {
			t.Fatal(got)
		}
	})
}
