package cabinworld

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"

	"github.com/nina-ai-dev/nina-car/core/carcore/readings"
	"github.com/nina-ai-dev/nina-car/core/carcore/vss"
	kuksa "github.com/nina-ai-dev/nina-car/core/carcore/vss/kuksa"
)

func carTable(t *testing.T) *readings.Table {
	t.Helper()
	car := os.Getenv("CAR_PERSONALITY")
	if car == "" {
		t.Skip("CAR_PERSONALITY not set")
	}
	tb, err := readings.Read(filepath.Join(car, "domains", "ontology", readings.File))
	if err != nil {
		t.Fatal(err)
	}
	return tb
}

// heard: the fold's events of PATH read as V (a number, a bool, a string, or an absence's reason as vss names it),
// taken into the cabin, and a settle after them; the settle's out.
func heard(t *testing.T, d *Domain, f *readings.Fold, at float64, path string, v any) sw.Out {
	t.Helper()
	when := time.Unix(int64(at), 0)
	r := vss.Reading{Taken: when, Heard: when}
	switch x := v.(type) {
	case float64:
		r.Value = &kuksa.Value{TypedValue: &kuksa.Value_Float{Float: float32(x)}}
	case bool:
		r.Value = &kuksa.Value{TypedValue: &kuksa.Value_Bool{Bool: x}}
	case string:
		if x == vss.Stale || x == vss.Disconnected || x == vss.UnknownPath || x == vss.Denied || x == vss.NoValue {
			r.Absent = x
		} else {
			r.Value = &kuksa.Value{TypedValue: &kuksa.Value_String_{String_: x}}
		}
	}
	for _, ev := range f.Take(path, r) {
		if _, err := d.Take(ev); err != nil {
			t.Fatal(err)
		}
	}
	out, err := d.Take(sw.Event{At: at + 0.5, Kind: "settle"})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

const cabinAir = "Vehicle.Cabin.HVAC.AmbientAirTemperature"

// The car's readings are her world's own: the fold's events become the car's variables, its levels are the level
// atoms of the world's member that her core's carriers read, and a level that moves is a line of the settle (the way
// to her rules: nina-core core/sensing.go). A quality not read has no level atom, and its unread is said. The rest is
// her readings each question. The state is in the hash, a snapshot restores it, and a replay of the events makes the
// same world. CONTROL: a cabin without the table has no member, no port of a reading and no readings.
func TestTheCarsReadingsAreHerWorldsOwn(t *testing.T) {
	tb := carTable(t)
	d, f := NewWith(nil, tb), readings.NewFold(tb)
	empty := d.Hash()
	if !slices.Contains(d.B.Members(), readings.Member) {
		t.Fatalf("no member %s: %v", readings.Member, d.B.Members())
	}
	pred := readings.Pred("temperature", "here")
	if c := tb.Carriers()[0]; c.Reads.Member != readings.Member || c.Reads.High[pred] != readings.High {
		t.Fatalf("the carriers do not read this member's atoms: %+v", c)
	}
	at := 1767100000.0
	heard(t, d, f, at, cabinAir, 21.0)
	if a := d.B.LevelAtoms(readings.Member); !a[pred+"(fair)"] || a[pred+"(high)"] {
		t.Fatalf("21 °C here: %v", a)
	}
	out := heard(t, d, f, at+1, cabinAir, 27.0)
	if a := d.B.LevelAtoms(readings.Member); !a[pred+"(high)"] {
		t.Fatalf("27 °C here: %v", a)
	}
	if !strings.Contains(strings.Join(out.Lines[readings.Member], " "), pred+"(high") {
		t.Errorf("the settle after 27 °C has no line of it: %v", out.Lines[readings.Member])
	}
	heard(t, d, f, at+2, "Vehicle.Cabin.HVAC.IsFrontDefrosterActive", false)
	heard(t, d, f, at+3, "Vehicle.Cabin.HVAC.IsAirConditioningActive", true)
	got := d.Readings()
	for _, want := range []string{"level_by(temperature,here,sensed)", "unread(view,here,unsensed)", "still(demisting,here)",
		"going_on(cooling,here)", "at(cooling,here)", "road(road_unknown)"} {
		if !slices.Contains(got, want) {
			t.Errorf("no %s in %v", want, got)
		}
	}
	for _, not := range []string{"level_by(temperature,outside,sensed)", "unread(temperature,outside,stale)"} {
		if slices.Contains(got, not) {
			t.Errorf("%s, never read, in %v", not, got)
		}
	}
	// the hash and a snapshot have it; a restore gives the same readings
	if d.Hash() == empty {
		t.Error("the readings are not in the hash")
	}
	snap, err := d.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	d2 := NewWith(nil, tb)
	if err := d2.Restore(snap); err != nil {
		t.Fatal(err)
	}
	if g2 := d2.Readings(); !slices.Equal(g2, got) {
		t.Errorf("restored: %v, was %v", g2, got)
	}
	d2.W.Lock()
	d2.B.Settle()
	d2.W.Unlock()
	if a := d2.B.LevelAtoms(readings.Member); !a[pred+"(high)"] {
		t.Errorf("restored: the level atoms %v", a)
	}
	// stale: no level atom, and the unread is said
	heard(t, d, f, at+10, cabinAir, vss.Stale)
	if a := d.B.LevelAtoms(readings.Member); a[pred+"(high)"] || a[pred+"(fair)"] || a[pred+"(low)"] {
		t.Errorf("stale, and a level atom holds: %v", a)
	}
	if g := d.Readings(); !slices.Contains(g, "unread(temperature,here,stale)") || slices.Contains(g, "level_by(temperature,here,sensed)") {
		t.Errorf("stale: %v", g)
	}

	// CONTROL: no table
	c := New(nil)
	if slices.Contains(c.B.Members(), readings.Member) || c.Readings() != nil {
		t.Errorf("CONTROL, no table: members %v, readings %v", c.B.Members(), c.Readings())
	}
	for _, p := range c.B.Ports() {
		if strings.HasPrefix(p, "car_") {
			t.Errorf("CONTROL, no table: a port %s", p)
		}
	}
}

// The same events make the same world (her world's replay of its log), and an event of a reading her world does not
// know is refused, not kept. CONTROL: a value out of its row's names is refused too.
func TestAReplayOfTheReadingsMakesTheSameWorld(t *testing.T) {
	tb := carTable(t)
	d, f := NewWith(nil, tb), readings.NewFold(tb)
	var log []sw.Event
	at := 1767100000.0
	for i, x := range []struct {
		path string
		v    any
	}{{cabinAir, 17.0}, {"Vehicle.Exterior.AirTemperature", 30.0}, {"Vehicle.ADAS.ABS.IsEngaged", true}, {cabinAir, vss.Disconnected}} {
		when := time.Unix(int64(at)+int64(i), 0)
		r := vss.Reading{Taken: when, Heard: when}
		switch v := x.v.(type) {
		case float64:
			r.Value = &kuksa.Value{TypedValue: &kuksa.Value_Float{Float: float32(v)}}
		case bool:
			r.Value = &kuksa.Value{TypedValue: &kuksa.Value_Bool{Bool: v}}
		case string:
			r.Absent = v
		}
		for _, ev := range f.Take(x.path, r) {
			log = append(log, ev)
			if _, err := d.Take(ev); err != nil {
				t.Fatal(err)
			}
		}
	}
	again := NewWith(nil, tb)
	for _, ev := range log {
		if _, err := again.Take(ev); err != nil {
			t.Fatal(err)
		}
	}
	if again.Hash() != d.Hash() || !slices.Equal(again.Readings(), d.Readings()) {
		t.Errorf("the replay: %v, was %v", again.Readings(), d.Readings())
	}
	if !slices.Contains(d.Readings(), "road(busy)") || !slices.Contains(d.Readings(), "unread(temperature,here,silent)") {
		t.Errorf("the readings: %v", d.Readings())
	}
	if _, err := d.Take(sw.Event{At: at, Kind: readings.Kind, ID: "weather", Value: "x"}); err == nil {
		t.Error("a reading of nothing her world knows was taken")
	}
	if _, err := d.Take(sw.Event{At: at, Kind: readings.Kind, ID: readings.OfLevel, Var: "temperature,here", Value: "29.5"}); err == nil {
		t.Error("CONTROL: a raw value as a level was taken")
	}
}

// Sensed: what her model is told of the car is what its sensors read as going on and the levels read; a still and a
// level gone stale are not in it. CONTROL: before any reading, nothing.
func TestSensedIsWhatIsReadNow(t *testing.T) {
	tb := carTable(t)
	d, f := NewWith(nil, tb), readings.NewFold(tb)
	if g, l := d.Sensed(); len(g) != 0 || len(l) != 0 {
		t.Fatalf("nothing read, and sensed %v %v", g, l)
	}
	at := 1767100000.0
	heard(t, d, f, at, "Vehicle.Body.Raindetection.Intensity", 60.0)
	heard(t, d, f, at+1, "Vehicle.Exterior.AirTemperature", 2.0)
	heard(t, d, f, at+2, "Vehicle.Cabin.HVAC.IsFrontDefrosterActive", false)
	g, l := d.Sensed()
	if !slices.Equal(g, []string{"rain,outside"}) || l["temperature,outside"] != readings.Low {
		t.Fatalf("rain 60 and 2 degrees outside: %v %v", g, l)
	}
	heard(t, d, f, at+3, "Vehicle.Body.Raindetection.Intensity", 0.0)
	heard(t, d, f, at+4, "Vehicle.Exterior.AirTemperature", "stale")
	if g, l := d.Sensed(); len(g) != 0 || len(l) != 0 {
		t.Errorf("no rain and a stale temperature, and sensed %v %v", g, l)
	}
}
