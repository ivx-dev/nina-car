package carcore

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nina-ai-dev/nina-car/core/carcore/readings"
	"github.com/nina-ai-dev/nina-car/core/carcore/vss"
	kuksa "github.com/nina-ai-dev/nina-car/core/carcore/vss/kuksa"
)

// A CHANGE OF THE CABIN'S TEMPERATURE IN EVERY CAR (revisor, s-c1be9513, before the landing's bundle): from nina-narratives
// c5961da the cabin's temperature is an edge for her rules in every car, with rules.keep off and no switch over it.
// On the real image with the shipped settings: 21 → 27 °C parked; 27 → 21 °C; 21 → 27 °C driving on a busy road; ten
// changes within a few minutes. What she may do: at most offer, never a deed without a yes, not twice for one cause,
// and nothing said while the road is busy.
//
// Seen on v-9f570df3276f (2026-12-30): every change is an edge; on the first rise her rules look for a cause, find
// none, and take up one question pursuit (no body: her tasks are off), which every later question carries; nothing is
// offered, said or done; the busy road is in the question (road(busy)). Nothing is offered, so the moment unit has
// nothing to hold yet.
func TestACabinsTemperatureChangeInEveryCar(t *testing.T) {
	if testing.Short() {
		t.Skip("43 s of her world's beats")
	}
	sm := standIn(t, "PARKED")
	home := startHome(t)
	runningCar(t, home, []string{shipped(t, true)}, func(c *Car) {
		if c.K.Cfg.RulesKeep {
			t.Fatal("rules.keep is on")
		}
		tb, err := readings.Read(filepath.Join(os.Getenv("CAR_PERSONALITY"), "domains", "ontology", readings.File))
		if err != nil {
			t.Fatal(err)
		}
		f := readings.NewFold(tb)
		put := func(path string, v any) {
			now := time.Now()
			r := vss.Reading{Taken: now, Heard: now}
			switch x := v.(type) {
			case float64:
				r.Value = &kuksa.Value{TypedValue: &kuksa.Value_Float{Float: float32(x)}}
			case bool:
				r.Value = &kuksa.Value{TypedValue: &kuksa.Value_Bool{Bool: x}}
			case string:
				r.Value = &kuksa.Value{TypedValue: &kuksa.Value_String_{String_: x}}
			}
			for _, ev := range f.Take(path, r) {
				ev.At = c.K.Cfg.Now()
				if _, err := c.K.World.Apply(ev); err != nil {
					t.Fatal(err)
				}
			}
		}
		air := func(v float64) { put("Vehicle.Cabin.HVAC.AmbientAirTemperature", v); time.Sleep(2500 * time.Millisecond) }
		road := func(busy bool) {
			for _, p := range []string{"Vehicle.Body.Lights.DirectionIndicator.Left.IsSignaling", "Vehicle.Body.Lights.DirectionIndicator.Right.IsSignaling",
				"Vehicle.ADAS.EBA.IsEngaged", "Vehicle.ADAS.ESC.IsEngaged"} {
				put(p, false)
			}
			put("Vehicle.Body.Windshield.Front.Wiping.Mode", "SLOW")
			put("Vehicle.ADAS.ABS.IsEngaged", busy)
		}
		type seen struct{ edges, ideas, said, deeds int }
		var last seen
		look := func(phase string) seen {
			var s seen
			for _, r := range rows(t, home, "ontology", "level") {
				if strings.Contains(r, `"edge":"became(temperature,here,`) {
					s.edges++
					var d struct{ Concluded []string }
					json.Unmarshal([]byte(r), &d)
					for _, a := range d.Concluded {
						if strings.HasPrefix(a, "propose(") || strings.HasPrefix(a, "suggest(") {
							s.ideas++
						}
					}
				}
			}
			for _, r := range rows(t, home, "view", "note") {
				if strings.Contains(r, "rules have an idea") || strings.Contains(r, `"domain":"rules"`) {
					s.said++
				}
			}
			for _, kind := range []string{"package-call", "package-carry", "carried", "loop-carry"} {
				s.deeds += len(rows(t, home, "ontology", kind))
			}
			d := seen{s.edges - last.edges, s.ideas - last.ideas, s.said - last.said, s.deeds - last.deeds}
			t.Logf("%-38s edges %d  ideas %d  said %d  deeds %d", phase, d.edges, d.ideas, d.said, d.deeds)
			last = s
			return d
		}
		road(false)
		air(21)
		look("start: 21 °C, parked")
		air(27)
		a := look("21 → 27 °C parked")
		air(21)
		b := look("27 → 21 °C parked")
		sm.say("DRIVING")
		road(true)
		time.Sleep(2500 * time.Millisecond)
		air(27)
		busy := look("21 → 27 °C driving, road busy")
		road(false)
		time.Sleep(2500 * time.Millisecond)
		calm := look("road calm again, driving")
		for i := 0; i < 10; i++ {
			air([]float64{21, 27}[i%2])
		}
		ten := look("ten changes, driving, road calm")
		if testing.Verbose() {
			for _, r := range rows(t, home, "ontology", "level") {
				var d struct {
					Edge      string
					Concluded []string
				}
				json.Unmarshal([]byte(r), &d)
				t.Logf("  %s → %v", d.Edge, d.Concluded)
			}
			for _, r := range rows(t, home, "ontology", "pursuit") {
				t.Logf("  pursuit: %s", r)
			}
			for _, kind := range []string{"pursuit", "pursuit-round", "idea", "ask"} {
				t.Logf("  ontology/%s rows: %d", kind, len(rows(t, home, "ontology", kind)))
			}
			t.Logf("  view/note rows: %d", len(rows(t, home, "view", "note")))
		}
		for _, x := range []seen{a, b, busy, calm, ten} {
			if x.deeds > 0 {
				t.Errorf("a deed without a yes: %+v", x)
			}
		}
		if busy.said > 0 {
			t.Errorf("said while the road is busy: %+v", busy)
		}
		if ten.said > 1 {
			t.Errorf("ten changes: said %d times", ten.said)
		}
		if a.edges != 1 || busy.edges != 1 || ten.edges != 10 {
			t.Errorf("the edges told: %+v %+v %+v", a, busy, ten)
		}
		if n := len(rows(t, home, "ontology", "pursuit")); n > 1 {
			t.Errorf("one cause, %d pursuits taken up", n)
		}
	})
}
