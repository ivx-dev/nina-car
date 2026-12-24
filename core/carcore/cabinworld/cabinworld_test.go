package cabinworld

import (
	"bytes"
	"encoding/gob"
	"strings"
	"testing"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"

	"github.com/nina-ai-dev/nina-car/core/carcore/cabin"
)

// The place's mode as her members read it, from one look at the seats: somebody on any seat is present and known;
// an answer that stands with every seat empty is absent and known; and everything else is NOT KNOWN, read as
// present: no answer yet (her start), an answer too old, no seat in it, a seat it does not know with none taken.
// Not known and empty are two things.
func TestThePlaceIsReadFromTheSeats(t *testing.T) {
	seat := func(pos, occupancy string, episode uint64) cabin.Seat {
		return cabin.Seat{Position: pos, Occupancy: occupancy, Episode: episode}
	}
	for _, c := range []struct {
		name  string
		look  cabin.Look
		mode  string
		known bool
	}{
		{"no answer yet", cabin.Look{Age: cabin.Never}, "present", false},
		{"an answer too old", cabin.Look{Seats: []cabin.Seat{seat("driver", cabin.Empty, 0)}, Source: "sensed"}, "present", false},
		{"an answer with no seat", cabin.Look{Answers: true, Source: "sensed"}, "present", false},
		{"somebody on a seat", cabin.Look{Answers: true, Source: "sensed", Seats: []cabin.Seat{seat("driver", cabin.Taken, 3), seat("rear", cabin.Empty, 0)}}, "present", true},
		{"every seat empty", cabin.Look{Answers: true, Source: "sensed", Seats: []cabin.Seat{seat("driver", cabin.Empty, 0), seat("rear", cabin.Empty, 0)}}, "absent", true},
		{"a seat not known, none taken", cabin.Look{Answers: true, Source: "sensed", Seats: []cabin.Seat{seat("driver", cabin.Empty, 0), seat("rear", cabin.NotKnown, 0)}}, "present", false},
		{"a seat not known, one taken", cabin.Look{Answers: true, Source: "sensed", Seats: []cabin.Seat{seat("driver", cabin.NotKnown, 0), seat("rear", cabin.Taken, 9)}}, "present", true},
		{"taken with no stay that stands", cabin.Look{Answers: true, Source: "sensed", Seats: []cabin.Seat{seat("driver", cabin.Taken, 0)}}, "present", false},
	} {
		look := c.look
		d := New(func() cabin.Look { return look })
		if mode, known, _ := d.place(); mode != c.mode || known != c.known {
			t.Errorf("%s: %s, known %v; want %s, known %v", c.name, mode, known, c.mode, c.known)
		}
	}
	if mode, known, _ := New(nil).place(); mode != "present" || known {
		t.Errorf("nobody to look: %s, known %v", mode, known)
	}
}

func scheduled(t *testing.T, d *Domain, slot, subject string, at float64) {
	t.Helper()
	if _, err := d.Take(sw.Event{At: 100, Kind: "schedule", Sched: &sw.Sched{Owner: "timers", Slot: slot, Subject: subject, At: at}}); err != nil {
		t.Fatal(err)
	}
}

// A settle answers what fell due, once; an event of a kind a cabin does not have is refused by name.
func TestASettleSaysWhatFellDue(t *testing.T) {
	d := New(nil)
	scheduled(t, d, "k1", "tea", 160)
	if out, err := d.Take(sw.Event{At: 150, Kind: "settle"}); err != nil || len(out.Due) != 0 {
		t.Fatalf("before its time: %v %v", out.Due, err)
	}
	out, err := d.Take(sw.Event{At: 161, Kind: "settle"})
	if err != nil || len(out.Due) != 1 || out.Due[0].Subject != "tea" {
		t.Fatalf("at its time: %v %v", out.Due, err)
	}
	if out, _ := d.Take(sw.Event{At: 170, Kind: "settle"}); len(out.Due) != 0 {
		t.Fatalf("a second time: %v", out.Due)
	}
	if _, err := d.Take(sw.Event{At: 171, Kind: "reading"}); err == nil || !strings.Contains(err.Error(), "reading") {
		t.Fatalf("a home's kind of event: %v", err)
	}
}

// Her world prunes its log before a snapshot: a timer that runs has to be in it. A snapshot restored into a new
// cabin has the same hash and the same timer, which falls due there; one that is cut is refused and nothing of it
// is kept; of one that cannot be restored the schedule is still taken. And nothing of a seat is in the snapshot or
// the hash: with somebody on a seat and with nobody they are the same bytes.
func TestASnapshotKeepsTheScheduleAndNothingOfASeat(t *testing.T) {
	look := cabin.Look{Answers: true, Source: "sensed", Seats: []cabin.Seat{{Position: "driver", Occupancy: cabin.Taken, Episode: 4}}}
	d := New(func() cabin.Look { return look })
	scheduled(t, d, "k1", "tea", 500)
	scheduled(t, d, "k2", "the long one", 9000)
	if _, err := d.Take(sw.Event{At: 120, Kind: "settle"}); err != nil {
		t.Fatal(err)
	}
	snap, err := d.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	hash := d.Hash()
	look = cabin.Look{Answers: true, Source: "sensed", Seats: []cabin.Seat{{Position: "driver", Occupancy: cabin.Empty}}}
	if _, err := d.Take(sw.Event{At: 120, Kind: "settle"}); err != nil { // the board reads the seats again
		t.Fatal(err)
	}
	if d.Hash() != hash { // the snapshot carries this hash, and is refused at a restore when its state is another
		t.Errorf("the seats moved, and the hash moved with them")
	}
	if strings.Contains(string(snap), "driver") || strings.Contains(string(snap), "sensed") {
		t.Errorf("the snapshot names a seat or its source")
	}

	fresh := New(nil)
	if fresh.Hash() == hash {
		t.Fatal("an empty cabin hashes as one with two timers")
	}
	if err := fresh.Restore(snap); err != nil {
		t.Fatal(err)
	}
	if fresh.Hash() != hash {
		t.Errorf("restored: another hash")
	}
	if out, _ := fresh.Take(sw.Event{At: 501, Kind: "settle"}); len(out.Due) != 1 || out.Due[0].Subject != "tea" {
		t.Errorf("the restored timer at its time: %v", out.Due)
	}
	if e, ok := fresh.W.Sched.Get("timers", "k2"); !ok || e.Subject != "the long one" {
		t.Errorf("the other restored timer: %v %v", e, ok)
	}

	// the hash is of the schedule too: two cabins at the same time that differ by one timer
	one, two := New(nil), New(nil)
	scheduled(t, one, "k1", "tea", 500)
	scheduled(t, two, "k1", "tea", 500)
	if one.Hash() != two.Hash() {
		t.Fatal("two cabins with the same timer hash differently")
	}
	scheduled(t, two, "k2", "eggs", 600)
	if one.Hash() == two.Hash() {
		t.Errorf("a timer more, and the same hash")
	}
	// a snapshot whose state is not the one its hash says is refused, and nothing of it is kept
	var x snapshot
	if err := gob.NewDecoder(bytes.NewReader(snap)).Decode(&x); err != nil {
		t.Fatal(err)
	}
	delete(x.Sched.Entries, "timers/k2")
	if len(x.Sched.Entries) != 1 {
		t.Fatalf("the schedule's keys are not owner/slot: %v", x.Sched.Entries)
	}
	var forged bytes.Buffer
	if err := gob.NewEncoder(&forged).Encode(x); err != nil {
		t.Fatal(err)
	}
	other := New(nil)
	if err := other.Restore(forged.Bytes()); err == nil || !strings.Contains(err.Error(), "hash") {
		t.Errorf("a snapshot with a timer taken out of it: %v", err)
	}
	if _, ok := other.W.Sched.Get("timers", "k1"); ok {
		t.Errorf("a refused snapshot left its timer")
	}

	cut := New(nil)
	scheduled(t, cut, "k9", "its own", 700)
	before := cut.Hash()
	if err := cut.Restore(snap[:len(snap)/2]); err == nil {
		t.Errorf("a snapshot cut in half was restored")
	}
	if cut.Hash() != before {
		t.Errorf("a refused snapshot changed the cabin")
	}

	taste := New(nil)
	if err := taste.RestoreTaste(snap); err != nil {
		t.Fatal(err)
	}
	if _, ok := taste.W.Sched.Get("timers", "k1"); !ok {
		t.Errorf("the schedule of a snapshot whose rest is not restored")
	}
}

// A snapshot of an empty cabin restores (gob drops empty maps: a writer finds them made).
func TestAnEmptyCabinRestores(t *testing.T) {
	snap, err := New(nil).Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	d := New(nil)
	if err := d.Restore(snap); err != nil {
		t.Fatal(err)
	}
	scheduled(t, d, "k1", "tea", 500) // writes into the restored maps
	if _, err := d.Take(sw.Event{At: 100, Kind: "prefer", Member: "music"}); err != nil && strings.Contains(err.Error(), "nil map") {
		t.Fatal(err)
	}
}

// Do not disturb in a cabin: the person's switch is an event of her world, as in a home's; quiet is not known until
// it was ever set (and a world never told keeps its hash), then on or off by the last word, with where it was set.
// A value that is neither is refused and changes nothing. A snapshot keeps it.
func TestDoNotDisturbIsTheCabinsQuiet(t *testing.T) {
	d := New(nil)
	never := d.Hash()
	if p, known := d.Quiet(); known || p != 0 {
		t.Fatalf("quiet before anybody said: %v, known %v", p, known)
	}
	if _, err := d.Take(sw.Event{At: 10, Kind: "dnd", Value: "later", Ref: "settings"}); err == nil {
		t.Fatal("a do-not-disturb that is neither on nor off was taken")
	}
	if d.Hash() != never {
		t.Fatal("a refused event changed her world")
	}
	if _, err := d.Take(sw.Event{At: 20, Kind: "dnd", Value: "on", Ref: "settings"}); err != nil {
		t.Fatal(err)
	}
	if p, known := d.Quiet(); !known || p != 1 {
		t.Fatalf("quiet after on: %v, known %v", p, known)
	}
	if v := d.W.Var(Self, DND); v == nil || v.Src.Kind != "person" || v.Src.Ref != "settings" {
		t.Fatalf("who said it: %+v", v)
	}
	on := d.Hash()
	if on == never {
		t.Fatal("her world's hash does not move with do-not-disturb")
	}
	snap, err := d.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Take(sw.Event{At: 30, Kind: "dnd", Value: "off", Ref: "settings"}); err != nil {
		t.Fatal(err)
	}
	if p, known := d.Quiet(); !known || p != 0 {
		t.Fatalf("quiet after off: %v, known %v", p, known)
	}
	again := New(nil)
	if err := again.Restore(snap); err != nil {
		t.Fatal(err)
	}
	if p, known := again.Quiet(); !known || p != 1 || again.Hash() != on {
		t.Fatalf("after a restore: quiet %v, known %v", p, known)
	}
}
