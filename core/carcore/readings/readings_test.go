package readings

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"

	"github.com/nina-ai-dev/nina-car/core/carcore/vss"
	kuksa "github.com/nina-ai-dev/nina-car/core/carcore/vss/kuksa"
)

// shippedTable: the table as her rules' package installs it (CAR_PERSONALITY: its ontology, a link to
// nina-narratives', as CI has it).
func shippedTable(t *testing.T) string {
	t.Helper()
	car := os.Getenv("CAR_PERSONALITY")
	if car == "" {
		t.Skip("CAR_PERSONALITY not set")
	}
	return filepath.Join(car, "domains", "ontology", File)
}

func table(t *testing.T) *Table {
	t.Helper()
	tb, err := Read(shippedTable(t))
	if err != nil {
		t.Fatal(err)
	}
	return tb
}

// The table is read from its file, and what her world subscribes to is exactly what it names: signals of the
// catalogue, the 23 the car's token may read, none of the driver's, no seat. Its levels are her core's carriers, one a quality in a sphere.
// CONTROLS: a table with a path of the driver's, or of a seat, or a level with one edge, is refused.
func TestTheTableIsReadFromItsFileAndNamesWhatIsRead(t *testing.T) {
	tb := table(t)
	// the catalogue the table's signals: line names: read here, by a test, never by her world
	b, err := os.ReadFile(filepath.Join(filepath.Dir(shippedTable(t)), tb.Signals))
	if err != nil {
		t.Fatal(err)
	}
	signals := map[string]bool{} // a sensor's or an actuator's: an actuator's value now is read as well
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Split(l, "\t"); len(f) > 1 && !strings.HasPrefix(l, "#") {
			signals[f[0]] = true
		}
	}
	paths := tb.Paths()
	for _, p := range paths {
		if !signals[p] {
			t.Errorf("%s is read, and it is no signal of the catalogue", p)
		}
		if strings.HasPrefix(p, "Vehicle.Driver") || strings.Contains(p, ".Seat.") {
			t.Errorf("%s is read", p)
		}
	}
	if len(paths) != 23 { // ivx-image's token reads these 23 (s-c1be9513 car-paths.txt): a change is told there
		t.Errorf("%d paths, the token's scope is 23: %v", len(paths), paths)
	}
	c := tb.Carriers()
	if len(c) != len(tb.Levels) || c[0].Reads.Member != Member || c[0].Reads.High[Pred(c[0].Quality, c[0].Sphere)] != High {
		t.Errorf("carriers: %+v", c)
	}
	src, _ := os.ReadFile(shippedTable(t))
	for _, x := range []struct{ name, old, new, why string }{
		{"a path of the driver's", "path: Vehicle.ADAS.ABS.IsEngaged,", "path: Vehicle.Driver.HeartRate,", "left out"},
		{"a seat's", "path: Vehicle.ADAS.ESC.IsEngaged,", "path: Vehicle.Cabin.Seat.Row1.DriverSide.IsOccupied,", "never an event"},
		{"one edge", "edges: [18, 26], band: 1, from: home}", "edges: [18], band: 1, from: home}", "two rising edges"},
	} {
		if !strings.Contains(string(src), x.old) {
			t.Fatalf("CONTROL %s: the table has no %q", x.name, x.old)
		}
		p := filepath.Join(t.TempDir(), "car-readings.yaml")
		os.WriteFile(p, []byte(strings.Replace(string(src), x.old, x.new, 1)), 0o600)
		if _, err := Read(p); err == nil || !strings.Contains(err.Error(), x.why) {
			t.Errorf("CONTROL %s: %v", x.name, err)
		}
	}
}

// In a car the table is installed alone beside her.rows: no car.yaml, no vss.tsv. It is read from its rows alone and
// the file its `signals:` names is never opened (that line is for the ontology's own test, which holds the catalogue).
// CONTROL: the folder has nothing else in it, and nothing but the table was asked for.
func TestTheTableIsReadAloneAsACarHasIt(t *testing.T) {
	src, err := os.ReadFile(shippedTable(t))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), "signals: vss.tsv") {
		t.Fatal("the table names no signals file: this test proves nothing")
	}
	dir := filepath.Join(t.TempDir(), "ontology")
	if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(File)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, File), src, 0o600); err != nil {
		t.Fatal(err)
	}
	tb, err := Read(filepath.Join(dir, File))
	if err != nil {
		t.Fatalf("the table alone: %v", err)
	}
	if len(tb.Paths()) != 23 || len(tb.Carriers()) != 3 {
		t.Errorf("the table alone: %d paths, %d carriers", len(tb.Paths()), len(tb.Carriers()))
	}
	var there []string
	filepath.Walk(dir, func(p string, i os.FileInfo, _ error) error {
		if !i.IsDir() {
			there = append(there, strings.TrimPrefix(p, dir+"/"))
		}
		return nil
	})
	if !slices.Equal(there, []string{File}) {
		t.Errorf("CONTROL, the folder: %v", there)
	}
}

func num(v float64) vss.Reading {
	now := time.Unix(1767100000, 0)
	return vss.Reading{Value: &kuksa.Value{TypedValue: &kuksa.Value_Float{Float: float32(v)}}, Taken: now, Heard: now}
}
func yes(b bool) vss.Reading {
	return vss.Reading{Value: &kuksa.Value{TypedValue: &kuksa.Value_Bool{Bool: b}}, Taken: time.Unix(1767100000, 0), Heard: time.Unix(1767100000, 0)}
}
func word(s string) vss.Reading {
	return vss.Reading{Value: &kuksa.Value{TypedValue: &kuksa.Value_String_{String_: s}}, Taken: time.Unix(1767100000, 0), Heard: time.Unix(1767100000, 0)}
}
func none(why string) vss.Reading { return vss.Reading{Absent: why, Heard: time.Unix(1767100000, 0)} }

// told: the events' "ID Var Value [why]", in order.
func told(evs []sw.Event) (out []string) {
	for _, e := range evs {
		s := e.ID + " " + e.Var + " " + e.Value
		if w, _ := e.Attrs["why"].(string); w != "" {
			s += " " + w
		}
		out = append(out, strings.TrimSpace(strings.ReplaceAll(s, "  ", " ")))
	}
	return out
}

// A reading is an event of her world only when a level, a going on, the road or an absence changes, and the event
// says which, never the value. A level comes back from an edge only a band past it. CONTROL: the same level read
// again, a value within the band, the same absence again: no event.
func TestAReadingIsAnEventOnlyWhenWhatItIsChanges(t *testing.T) {
	f := NewFold(table(t))
	const air = "Vehicle.Cabin.HVAC.AmbientAirTemperature"
	key := func(evs []sw.Event) []string {
		var out []string
		for _, s := range told(evs) {
			if strings.HasPrefix(s, "level temperature,here") {
				out = append(out, strings.TrimPrefix(s, "level temperature,here "))
			}
		}
		return out
	}
	for _, step := range []struct {
		r    vss.Reading
		want string // "": no event of the level
	}{
		{num(21), "fair"}, {num(21.5), ""}, {num(26), "high"}, {num(25.2), ""}, {num(24.9), "fair"},
		{num(18), "low"}, {num(18.9), ""}, {num(19.2), "fair"},
		{none(vss.Stale), "unread stale"}, {none(vss.Stale), ""}, {none(vss.Disconnected), "unread silent"},
		{none(vss.UnknownPath), "unread unsensed"}, {num(22), "fair"},
	} {
		got := key(f.Take(air, step.r))
		if want := []string{step.want}; step.want == "" && len(got) != 0 || step.want != "" && !slices.Equal(got, want) {
			t.Errorf("%+v: told %q, want %q", step.r.Value.GetTypedValue(), got, step.want)
		}
	}
	// what goes on: still only when every path of it is read, on when any one holds (a fold of its own: the first
	// reading of any path tells what each row is, unread among it)
	f = NewFold(table(t))
	var blowing []string
	for _, p := range []string{"Row1.Driver", "Row1.Passenger", "Row2.Driver", "Row2.Passenger"} {
		for _, s := range told(f.Take("Vehicle.Cabin.HVAC.Station."+p+".FanSpeed", num(0))) {
			if strings.HasPrefix(s, "going blowing,here") {
				blowing = append(blowing, strings.TrimPrefix(s, "going blowing,here "))
			}
		}
	}
	if !slices.Equal(blowing, []string{"unread", "still"}) {
		t.Errorf("the fans, one by one at 0: %q, want unread then still", blowing)
	}
	if got := told(f.Take("Vehicle.Cabin.HVAC.Station.Row2.Driver.FanSpeed", num(3))); !slices.Contains(got, "going blowing,here going") {
		t.Errorf("a fan at 3: %q", got)
	}
	// the road: unknown until all of it is read, busy while any sign holds, calm when none
	f = NewFold(table(t))
	var road []string
	for _, p := range []string{"Vehicle.Body.Lights.DirectionIndicator.Left.IsSignaling", "Vehicle.Body.Lights.DirectionIndicator.Right.IsSignaling",
		"Vehicle.ADAS.ABS.IsEngaged", "Vehicle.ADAS.EBA.IsEngaged", "Vehicle.ADAS.ESC.IsEngaged"} {
		for _, s := range told(f.Take(p, yes(false))) {
			if strings.HasPrefix(s, "road") {
				road = append(road, s)
			}
		}
	}
	for _, s := range told(f.Take("Vehicle.Body.Windshield.Front.Wiping.Mode", word("SLOW"))) {
		if strings.HasPrefix(s, "road") {
			road = append(road, s)
		}
	}
	for _, s := range told(f.Take("Vehicle.ADAS.ABS.IsEngaged", yes(true))) {
		if strings.HasPrefix(s, "road") {
			road = append(road, s)
		}
	}
	if !slices.Equal(road, []string{"road road_unknown", "road calm", "road busy"}) {
		t.Errorf("the road: %q", road)
	}
	// worked out: fast wipers while the car moves
	f.Take("Vehicle.IsMoving", yes(true))
	if got := told(f.Take("Vehicle.Body.Windshield.Front.Wiping.Mode", word("FAST"))); !slices.Contains(got, "surmise spray,outside suspected") {
		t.Errorf("fast wipers while moving: %q", got)
	}
	if got := told(f.Take("Vehicle.IsMoving", yes(false))); !slices.Contains(got, "surmise spray,outside none") {
		t.Errorf("fast wipers, standing: %q", got)
	}
	// no event holds a value: only the names above, and why
	all := []string{Low, Fair, High, Unread, GoingOn, Still, Busy, Calm, RoadUnknown, Suspected, None}
	for _, e := range f.Take(air, num(30)) {
		if !slices.Contains(all, e.Value) || len(e.Attrs) > 1 {
			t.Errorf("an event with a value: %+v", e)
		}
	}
}
