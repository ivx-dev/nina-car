package cabinworld

import (
	"reflect"
	"testing"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"

	"github.com/nina-ai-dev/nina-car/core/carcore/faults"
)

// The open reports are her world's own: in its hash, and back from its snapshot. CONTROL: a cabin that heard none has none,
// and a word that is none of the contract's is refused.
func TestTheReportsAreKeptInHerWorld(t *testing.T) {
	d := New(nil)
	if k, drive := d.Faults(); k != nil || drive != "" {
		t.Fatal(k, drive)
	}
	empty := d.Hash()
	take := func(ev sw.Event) error { ev.Kind, ev.At = faults.Kind, 10; _, err := d.Take(ev); return err }
	report := func(s, v, code string, silent bool) sw.Event {
		return sw.Event{ID: faults.OfReport, Var: s, Value: v, Ref: code, Attrs: map[string]any{"origin": "DIAG_CAR", "silent": silent}}
	}
	for _, ev := range []sw.Event{{ID: faults.OfDrive, Value: faults.On}, report("rudder", "stop", "B1", true), report("sail", faults.Over, "A1", false),
		report("mast", "on", "C1", false), {ID: faults.OfReport, Var: "mast"}} {
		if err := take(ev); err != nil {
			t.Fatal(err)
		}
	}
	for _, ev := range []sw.Event{{ID: faults.OfDrive, Value: "x"}, report("sail", "x", "", false), {ID: "x"}, {ID: faults.OfReport}} {
		if take(ev) == nil {
			t.Errorf("taken: %+v", ev)
		}
	}
	want := []faults.Kept{{System: "rudder", Drive: "stop", Code: "B1", Origin: "DIAG_CAR", Silent: true}, {System: "sail", Drive: faults.Over, Code: "A1", Origin: "DIAG_CAR"}}
	k, drive := d.Faults()
	if !reflect.DeepEqual(k, want) || drive != faults.On || d.Hash() == empty {
		t.Fatalf("%+v %q", k, drive)
	}
	b, err := d.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	e := New(nil)
	if err := e.Restore(b); err != nil {
		t.Fatal(err)
	}
	if k, drive := e.Faults(); !reflect.DeepEqual(k, want) || drive != faults.On || e.Hash() != d.Hash() {
		t.Fatalf("restored: %+v %q", k, drive)
	}
}
