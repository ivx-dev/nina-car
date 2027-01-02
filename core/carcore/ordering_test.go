package carcore

import (
	"context"
	"strings"
	"testing"
	"time"

	nr "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_routines"
)

// The page still shows the kept schedule while the voice reads back a
// revision. Turning on that row cannot accept the unconfirmed revision.
func TestTurningOnTheDisplayedRoutineDoesNotAcceptASpokenChange(t *testing.T) {
	runningCar(t, startHome(t), []string{faultRules(t)}, func(c *Car) {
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

// A press to forget intervenes between the readback and the spoken yes.
// The old revision must not recreate a routine that has just been removed.
func TestForgettingARoutineWhileItsChangeIsBeingReadBack(t *testing.T) {
	runningCar(t, startHome(t), []string{shipped(t, true)}, func(c *Car) {
		c.steps.agent, c.steps.deeds = &carPlugins{}, carDeeds
		tool := voiceTools(nil, c.K, c.steps, nil).Funcs["home_routines"]
		for _, args := range []map[string]any{
			proposed(heatIt, nil), {"intent": "KEEP"},
			proposed(heatIt, map[string]any{"intent": "CHANGE", "at": "07:00"}),
		} {
			if o := tool(context.Background(), args); o["status"] != "done" {
				t.Fatal(o)
			}
		}
		card := &routinesCard{items: c.steps.items}
		row := card.state().Routines[0]
		if ans := card.pressed(&nr.RoutinePressed{Id: row.Id, Press: nr.RoutinePress_RoutinePress_ROUTINE_FORGET}, c.K.RoutineButton); !ans.Done || len(card.state().Routines) != 0 {
			t.Fatal(ans)
		}
		if o := tool(context.Background(), map[string]any{"intent": "KEEP"}); o["status"] != "refused" || len(card.state().Routines) != 0 {
			t.Fatalf("the old yes brought it back: %v", o)
		}
	})
}

type pressDuringHeat struct {
	carPlugins
	off func()
}

func (p *pressDuringHeat) DoStep(ctx context.Context, tool string, args map[string]any, wait time.Duration, may func() string) (string, string) {
	status, text := p.carPlugins.DoStep(ctx, tool, args, wait, may)
	if args["zone"] == "driver" {
		p.off()
	}
	return status, text
}

// She has sent the first setting of a spoken RUN. Before the plugin
// returns, the page has acknowledged Off. The second setting must stay put.
func TestOffWhileASpokenRunWaitsForThePlugin(t *testing.T) {
	home := startHome(t)
	runningCar(t, home, []string{shipped(t, true)}, func(c *Car) {
		card := &routinesCard{items: c.steps.items}
		pressed := make(chan *nr.RoutineAnswer, 1)
		p := &pressDuringHeat{off: func() {
			pressed <- card.pressed(&nr.RoutinePressed{Id: "morning_heating", Press: nr.RoutinePress_RoutinePress_ROUTINE_OFF}, c.K.RoutineButton)
		}}
		c.steps.agent, c.steps.deeds = p, carDeeds
		tool := voiceTools(nil, c.K, c.steps, nil).Funcs["home_routines"]
		for _, args := range []map[string]any{proposed(heatIt, nil), {"intent": "KEEP"}, {"intent": "RUN", "name": "morning heating"}} {
			if o := tool(context.Background(), args); o["status"] != "done" {
				t.Fatal(o)
			}
		}
		select {
		case ans := <-pressed:
			if !ans.Done || card.state().Routines[0].On {
				t.Fatal(ans)
			}
		case <-time.After(25 * time.Second):
			t.Fatal("no answer to Off")
		}
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); {
			if len(rows(t, home, "routines", "ended")) > 0 {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("no end of the run")
	})
	if got := rows(t, home, "routines", "begin"); len(got) != 1 {
		t.Errorf("%d steps began, want one", len(got))
	}
	if got := rows(t, home, "routines", "ended"); len(got) != 1 || !strings.Contains(got[0], "stopped") {
		t.Errorf("want one stopped run, got %v", got)
	}
}
