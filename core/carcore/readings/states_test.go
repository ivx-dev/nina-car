package readings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nina-ai-dev/nina-car/core/carcore/contracts"
	"github.com/nina-ai-dev/nina-car/core/carcore/vss"
	kuksa "github.com/nina-ai-dev/nina-car/core/carcore/vss/kuksa"
)

const aContract = `
family: car_standing
ports:
  standing_at: {keys: [class, sphere], gives: "stands_at(class, sphere, stands)", family: [opened, closed, ajar, stands_unknown], order: [opened, ajar, stands_unknown, closed], unknown: stands_unknown}
  condition_of: {keys: [class], gives: "condition_of(class, condition)", family: [sound, defect, condition_unknown], several: alike, unknown: condition_unknown}
`

const aTable = `
states:
  - {port: car_standing/standing_at, class: lock, sphere: here, path: "Door.{side}.IsLocked", at: {side: [Left, Right]}, is: {true: closed, false: opened}}
  - {port: car_standing/standing_at, class: window, sphere: here, path: Roof, is: {-100: ajar, 0: closed, 100: opened}, between: ajar}
`

func bound(t *testing.T, text string) (*Table, error) {
	t.Helper()
	d := t.TempDir()
	for name, b := range map[string]string{"car_standing.yaml": aContract, "table": text} {
		if err := os.WriteFile(filepath.Join(d, name), []byte(b), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	set, err := contracts.Read(d)
	if err != nil {
		t.Fatal(err)
	}
	tb, err := Read(filepath.Join(d, "table"))
	if err != nil {
		t.Fatal(err)
	}
	return tb, tb.Bind(set)
}

func TestTheStatesOfAClassAtAPlace(t *testing.T) {
	tb, err := bound(t, aTable)
	if err != nil {
		t.Fatal(err)
	}
	f := NewFold(tb)
	// take: what one reading told of the states, "NAME=word"
	take := func(path string, v any, absent string) string {
		r := vss.Reading{Heard: time.Now(), Absent: absent}
		switch x := v.(type) {
		case bool:
			r.Value = &kuksa.Value{TypedValue: &kuksa.Value_Bool{Bool: x}}
		case int:
			r.Value = &kuksa.Value{TypedValue: &kuksa.Value_Int32{Int32: int32(x)}}
		}
		var out []string
		for _, e := range f.Take(path, r) {
			if e.ID == OfState {
				if e.Ref != "" || e.Attrs != nil {
					t.Errorf("more than a word in her world's event: %+v", e)
				}
				out = append(out, strings.TrimPrefix(e.Var, "car_standing/standing_at:")+"="+e.Value)
			}
		}
		return strings.Join(out, " ")
	}
	for i, c := range []struct {
		path   string
		v      any
		absent string
		want   string
	}{
		{"Door.Left.IsLocked", true, "", ""}, // the other was not heard of yet: half of it is no word
		{"Door.Right.IsLocked", true, "", "lock,here=closed"},
		{"Door.Right.IsLocked", false, "", "lock,here=opened"},
		{"Door.Right.IsLocked", nil, vss.Stale, "lock,here=stands_unknown"}, // one shut, one not known: not called shut
		{"Door.Right.IsLocked", nil, vss.UnknownPath, "lock,here=closed"},   // this car has no such door
		{"Door.Left.IsLocked", nil, vss.UnknownPath, "lock,here=stands_unknown"},
		{"Door.Left.IsLocked", nil, vss.UnknownPath, ""}, // said once
		{"Roof", 0, "", "window,here=closed"},
		{"Roof", 1, "", "window,here=ajar"},
		{"Roof", 100, "", "window,here=opened"},
		{"Roof", -40, "", "window,here=ajar"},
		{"Roof", 101, "", "window,here=stands_unknown"}, // past its ends: nothing it has a word for
		{"Roof", true, "", ""},                          // nor this, of another type
	} {
		if got := take(c.path, c.v, c.absent); got != c.want {
			t.Errorf("%d, %s %v %s: %q, want %q", i, c.path, c.v, c.absent, got, c.want)
		}
	}
}

func TestAStateTheContractHasNoWordForTakesThemAllAway(t *testing.T) {
	for what, c := range map[string][2]string{
		"is no word of":   {"true: closed", "true: shut"},
		"is no port with": {"standing_at, class: lock", "standing, class: lock"},
		"a class, a":      {"class: lock", "class: ''"},
		"\"tilted\" is":   {"between: ajar", "between: tilted"},
	} {
		tb, err := bound(t, strings.Replace(aTable, c[0], c[1], 1))
		if err == nil || !strings.Contains(err.Error(), what) {
			t.Errorf("%s: %v", what, err)
		}
		if len(tb.Groups()) != 0 || len(tb.Paths()) != 0 {
			t.Errorf("%s: still read: %v", what, tb.Paths())
		}
	}
	if tb, err := bound(t, aTable); err != nil || len(tb.Groups()) != 2 || len(tb.Paths()) != 3 { // the control
		t.Errorf("%v %v", err, tb.Paths())
	}
}

// A CLASS WHEREVER ITS THINGS ARE: a row without a place, for a port with no sphere among its keys; a lamp this car has not
// is left out. CONTROL: the same row with a place is refused.
func TestTheStateOfAClassAlone(t *testing.T) {
	const row = "\nstates:\n  - {port: car_standing/condition_of, class: lamps, path: \"{at}.IsDefect\", at: {at: [Low, High, Fog]}, is: {true: defect, false: sound}}\n"
	tb, err := bound(t, row)
	if err != nil {
		t.Fatal(err)
	}
	f, got := NewFold(tb), ""
	take := func(path string, r vss.Reading) {
		r.Heard = time.Now()
		for _, e := range f.Take(path, r) {
			got = e.Var + "=" + e.Value
		}
	}
	yes := func(b bool) vss.Reading {
		return vss.Reading{Value: &kuksa.Value{TypedValue: &kuksa.Value_Bool{Bool: b}}}
	}
	take("Low.IsDefect", yes(false))
	take("High.IsDefect", yes(false))
	if got != "" {
		t.Errorf("one was not heard of: %s", got)
	}
	take("Fog.IsDefect", vss.Reading{Absent: vss.UnknownPath})
	if got != "car_standing/condition_of:lamps=sound" {
		t.Errorf("all that are there are sound: %s", got)
	}
	take("High.IsDefect", yes(true))
	if got != "car_standing/condition_of:lamps=condition_unknown" {
		t.Errorf("they differ: %s", got)
	}
	if _, err := bound(t, strings.Replace(row, "class: lamps,", "class: lamps, sphere: here,", 1)); err == nil {
		t.Error("CONTROL: a place for a port that has none")
	}
}
