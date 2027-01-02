package faults

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// An invented contract: other systems and other spans than her ontology's, so nothing here passes by a name or a number
// that is written in code.
const invented = `
ports:
  fault_report:
    gives: "fault_came(s, w, d) fault_back(s) fault_worse(s, d) fault_cleared(s) fault_silent(s) fault_check(s)"
    family: [thing, sail, rudder, mast]
    unknown: thing
spans: {stands_s: 5, absent_s: 20}
`

func contract(t *testing.T, s string) (*Contract, error) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "c.yaml")
	if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
	return Read(p)
}

// rig: the world of the invented contract, at the test's own clock.
type rig struct {
	t      *testing.T
	c      *Contract
	w      *World
	at     time.Time
	events []sw.Event
}

func newRig(t *testing.T) *rig {
	c, err := contract(t, invented)
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{t: t, c: c, at: time.Unix(1000, 0)}
	r.w = New(c, nil, "", r.keep)
	return r
}

func (r *rig) keep(ev sw.Event) { r.events = append(r.events, ev) }

type row map[string]any

func code(code, part, drive, weight string) row {
	return row{"code": code, "title": "title of " + code, "part": part, "drive": drive, "weight": weight, "origin": "DIAG_CAR", "status": "DIAG_PRESENT"}
}

func state(rows ...row) map[string]any {
	return map[string]any{"car": "DIAG_HEARD", "car_signals": "DIAG_HEARD", "fault": rows}
}

// step: SECONDS pass, one look a second, each at the same state (nil: no answer); what was told.
func (r *rig) step(seconds int, state map[string]any, want ...string) {
	r.t.Helper()
	var s *State
	if state != nil {
		b, _ := json.Marshal(state)
		var err error
		if s, err = Decode(b, r.c); err != nil {
			r.t.Fatal(err)
		}
	}
	var got []string
	for range seconds {
		got = append(got, r.w.Step(s, r.at)...)
		r.at = r.at.Add(time.Second)
	}
	if !slices.Equal(got, want) {
		r.t.Fatalf("at %d: told %v, want %v", r.at.Unix(), got, want)
	}
}

func TestReadRefusesAContractItCannotKeep(t *testing.T) {
	c, err := contract(t, invented)
	if err != nil || c.Stands != 5*time.Second || c.Absent != 20*time.Second || c.Unknown != "thing" || len(c.Family) != 4 {
		t.Fatalf("%+v %v", c, err)
	}
	for _, x := range [][3]string{{"unknown: thing", "unknown: hull", "none of its family"}, {"absent_s: 20", "absent_s: 0", "spans"},
		{"fault_back(s) ", "", "does not give fault_back"}, {"fault_worse(s, d)", "fault_worse(s)", "does not give fault_worse"}, {"sail", "'Sail x'", "is no word"}} {
		if _, err := contract(t, strings.Replace(invented, x[0], x[1], 1)); err == nil || !strings.Contains(err.Error(), x[2]) {
			t.Errorf("%s: %v", x[2], err)
		}
	}
	if _, err := Read(filepath.Join(t.TempDir(), "none")); err == nil {
		t.Error("no file, and no error")
	}
}

// The contract of her ontology itself, where its checkout is.
func TestReadTheContractOfHerOntology(t *testing.T) {
	p := filepath.Join(os.Getenv("R"), Source)
	if os.Getenv("R") == "" { // as her pinned personality ships it
		p = filepath.Join(os.Getenv("CAR_PERSONALITY"), "domains", File)
	}
	if os.Getenv("R") == "" && os.Getenv("CAR_PERSONALITY") == "" {
		t.Skip("CAR_PERSONALITY not set")
	}
	if c, err := Read(p); err != nil || len(c.Family) < 10 {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestComesOnceAfterItStood(t *testing.T) {
	r := newRig(t)
	s := state(code("A1", "sail", "DIAG_DRIVE_CAREFULLY", "DIAG_NOTE"), code("A2", "sail", "DIAG_DRIVE_ON", "DIAG_NOW"))
	r.step(5, s)
	r.step(60, s, "fault_came(sail,now,carefully)")
	if c, title := r.w.Of("sail"); c != "A1" || title != "title of A1" {
		t.Fatal(c, title)
	}
	// control: a report that did not stand
	q := newRig(t)
	q.step(4, s)
	q.step(1, state())
	q.step(5, s)
	q.step(1, state())
}

func TestInsideTheAbsentSpanIsOneReport(t *testing.T) {
	r := newRig(t)
	s := state(code("A1", "sail", "DIAG_DRIVE_ON", "DIAG_NOW"))
	r.step(6, s, "fault_came(sail,now,on)")
	for range 5 {
		r.step(19, state())
		r.step(6, s)
	}
	// control: gone for the span, and back on the same drive
	r.step(21, state(), "fault_cleared(sail)")
	r.step(100, state())
	r.step(6, s, "fault_came(sail,now,on)", "fault_back(sail)")
}

func TestBackIsOfTheSameDrive(t *testing.T) {
	r := newRig(t)
	s := state(code("A1", "sail", "DIAG_DRIVE_ON", "DIAG_NOW"))
	if !r.w.Drive(false, true, r.at) {
		t.Fatal("the first drive")
	}
	r.step(6, s, "fault_came(sail,now,on)")
	r.step(21, state(), "fault_cleared(sail)")
	r.w.Drive(false, false, r.at) // not known: no news
	if r.w.Drive(true, true, r.at) || !r.w.Drive(false, true, r.at) || r.w.Drive(false, true, r.at) {
		t.Fatal("a new drive begins once, when it leaves where it was parked")
	}
	r.step(6, s, "fault_came(sail,now,on)")
}

func TestWorseOnceAndMilderNever(t *testing.T) {
	r := newRig(t)
	mild, bad := code("A1", "sail", "DIAG_DRIVE_ON", "DIAG_NOTE"), code("A2", "sail", "DIAG_STOP_SAFELY", "DIAG_NOW")
	r.step(6, state(mild), "fault_came(sail,note,on)")
	r.step(4, state(mild, bad)) // a rise that did not stand
	r.step(2, state(mild))
	r.step(30, state(mild, bad), "fault_worse(sail,stop)")
	r.step(30, state(mild))
	r.step(30, state(mild, bad))
	// control: another code of the same gravity is nothing
	r.step(30, state(mild, bad, code("A3", "sail", "DIAG_STOP_SAFELY", "DIAG_NOW")))
}

func TestSilenceClearsNothing(t *testing.T) {
	r := newRig(t)
	s := state(code("A1", "sail", "DIAG_DRIVE_ON", "DIAG_NOW"))
	r.step(6, s, "fault_came(sail,now,on)")
	r.step(5, nil) // shorter than Unheard
	r.step(2, s)
	r.step(300, nil, "fault_silent(sail)")
	r.step(2, s)
	silent := state()
	silent["car"] = "DIAG_NOT_HEARD"
	r.step(300, silent, "fault_silent(sail)")
	last := code("A1", "sail", "DIAG_DRIVE_ON", "DIAG_NOW")
	last["status"] = "DIAG_LAST_HEARD"
	r.step(300, state(last))
	if !slices.Equal(r.w.Open(), []string{"sail"}) {
		t.Fatal(r.w.Open())
	}
	// control: heard again, and without it
	r.step(20, state())
	r.step(1, state(), "fault_cleared(sail)")
	// a list that is cut short says nothing of what is missing
	q := newRig(t)
	q.step(6, s, "fault_came(sail,now,on)")
	short := state()
	short["more"] = 3
	q.step(100, short)
}

func TestWhatTheSourceDoesNotKnow(t *testing.T) {
	r := newRig(t)
	no := code("A1", "", "DIAG_DRIVE_UNKNOWN", "DIAG_WEIGHT_UNKNOWN")
	delete(no, "part") // a plugin without the field
	r.step(6, state(no), "fault_came(thing,parked,unknown)")
	r.step(6, state(no, code("A2", "a word of its own", "DIAG_DRIVE_ON", "DIAG_NOTE"))) // the same system
	own, over := code("U1", "mast", "DIAG_STOP_SAFELY", "DIAG_NOW"), code("A3", "mast", "DIAG_STOP_SAFELY", "DIAG_NOW")
	own["origin"], over["status"] = "DIAG_THIS_UNIT", "DIAG_STORED"
	r.step(10, state(no, own, over))
	if _, err := Decode([]byte("{"), r.c); err == nil {
		t.Error("no JSON, and no error")
	}
}

// A new process goes on from what was kept; and what is kept is a system, a code and words of the contract.
func TestAStartIsNoNewReport(t *testing.T) {
	r := newRig(t)
	s := state(code("A1", "sail", "DIAG_DRIVE_CAREFULLY", "DIAG_NOW"))
	r.w.Drive(false, true, r.at)
	r.step(6, s, "fault_came(sail,now,carefully)")
	r.w = New(r.c, []Kept{{System: "sail", Drive: "carefully", Code: "A1", Origin: "DIAG_CAR"}, {System: "rudder", Drive: Over}, {System: "keel", Drive: "stop"}}, On, r.keep)
	if r.w.Drive(false, true, r.at) {
		t.Fatal("a start is no new drive")
	}
	r.step(60, s)
	if _, title := r.w.Of("sail"); title != "title of A1" {
		t.Fatal(title)
	}
	r.step(6, state(code("A1", "sail", "DIAG_DRIVE_CAREFULLY", "DIAG_NOW"), code("B1", "rudder", "DIAG_DRIVE_ON", "DIAG_NOTE")), "fault_came(rudder,note,on)", "fault_back(rudder)")
	for _, e := range r.events {
		if b, _ := json.Marshal(e); strings.Contains(string(b), "title") || e.Kind != Kind {
			t.Errorf("kept: %s", b)
		}
	}
	// control: nothing kept, and it is new
	r.w = New(r.c, nil, "", r.keep)
	if !r.w.Drive(false, true, r.at) {
		t.Fatal("nothing kept")
	}
	r.step(6, s, "fault_came(sail,now,carefully)")
}

func ExampleContract_System() {
	c := &Contract{Family: []string{"thing", "sail"}, Unknown: "thing"}
	fmt.Println(c.System("sail"), c.System("anchor"))
	// Output: sail thing
}
