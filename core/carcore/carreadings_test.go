package carcore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nina-ai-dev/nina-car/core/carcore/readings"
	"github.com/nina-ai-dev/nina-car/core/carcore/vss"
	kuksa "github.com/nina-ai-dev/nina-car/core/carcore/vss/kuksa"
)

// WHAT HER WORLD READS OF THE CAR REACHES HER RULES. With the table in her rules' package, a reading of the cabin's
// air is her world's event, its level her world's member's, and a level that moves is an edge for her rules
// (became), as her home's are; her log has the level, never the degrees. CONTROL: a package without the table: her
// log says readings_none.
func TestInACarWhatHerWorldReadsOfTheCarReachesHerRules(t *testing.T) {
	home := startHome(t)
	runningCar(t, home, []string{shipped(t, true)}, func(c *Car) {
		if r := rows(t, home, "sys", "readings_none"); len(r) != 0 {
			t.Fatalf("the table is there and she says: %v", r)
		}
		if c.K.World == nil {
			t.Fatal("no world")
		}
		tb, err := readings.Read(filepath.Join(os.Getenv("CAR_PERSONALITY"), "domains", "ontology", readings.File))
		if err != nil {
			t.Fatal(err)
		}
		f := readings.NewFold(tb)
		read := func(v float64) {
			now := time.Now()
			for _, ev := range f.Take("Vehicle.Cabin.HVAC.AmbientAirTemperature", vss.Reading{Taken: now, Heard: now,
				Value: &kuksa.Value{TypedValue: &kuksa.Value_Float{Float: float32(v)}}}) {
				ev.At = c.K.Cfg.Now()
				if _, err := c.K.World.Apply(ev); err != nil {
					t.Fatal(err)
				}
			}
		}
		edge := func() bool {
			for _, r := range rows(t, home, "ontology", "level") {
				if strings.Contains(r, `"edge":"became(temperature,here,high)"`) {
					return true
				}
			}
			return false
		}
		read(21.4)
		time.Sleep(2500 * time.Millisecond) // her world's settles (a beat a second): fair is known before it moves
		read(27.6)
		for deadline := time.Now().Add(10 * time.Second); !edge() && time.Now().Before(deadline); {
			time.Sleep(200 * time.Millisecond)
		}
		if !edge() {
			t.Errorf("no edge of the cabin's temperature for her rules: %v", rows(t, home, "ontology", "level"))
		}
		// her world's log has the levels (read while she runs: a snapshot at her end prunes it)
		logged := strings.Join(rows(t, home, "world", readings.Kind), "\n")
		if !strings.Contains(logged, `"value":"fair"`) || !strings.Contains(logged, `"value":"high"`) {
			t.Errorf("her world's log has not the levels read: %s", logged)
		}
		for _, r := range rows(t, home, "world", readings.Kind) {
			if strings.Contains(r, "27.6") || strings.Contains(r, "21.4") {
				t.Errorf("her world's log has the degrees: %s", r)
			}
		}
	})
	for _, stream := range []string{"world", "ontology", "sys"} {
		for _, kind := range []string{"event", "level", "reading", "readings_link"} {
			for _, r := range rows(t, home, stream, kind) {
				if strings.Contains(r, "27.6") || strings.Contains(r, "21.4") {
					t.Errorf("her log has the degrees: %s %s %s", stream, kind, r)
				}
			}
		}
	}

	// CONTROL: a package without the table
	home2, bare := startHome(t), shipped(t, true)
	if err := os.Remove(filepath.Join(bare, "domains", "ontology", readings.File)); err != nil {
		t.Fatal(err)
	}
	runningCar(t, home2, []string{bare}, func(c *Car) {})
	if r := rows(t, home2, "sys", "readings_none"); len(r) != 1 {
		t.Errorf("CONTROL, no table: readings_none %v", r)
	}
}
