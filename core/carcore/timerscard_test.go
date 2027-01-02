package carcore

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	nlog "github.com/nina-ai-dev/nina-core/log"
	"github.com/nina-ai-dev/nina-core/timers"
	"github.com/perotheia/theia/go/limits"

	tm "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_timers"
)

func at(s int64) time.Time { return time.Unix(s, 0) }

// Her timers as the card lists them: the next to ring first, whatever their numbers; one that has no time now (it
// waits for an occasion) after those; words cut to the model's bounds and never in the middle of a letter; the first
// twelve, and how many more she keeps.
func TestHerTimersAsTheCardListsThem(t *testing.T) {
	long := strings.Repeat("ä", 40) // 80 bytes
	st := timersOf([]timers.Item{
		{Number: 1, Text: "the eggs", At: at(900)},
		{Number: 2, Text: long, When: "when you arrive"},
		{Number: 3, Text: "", At: at(300)},
		{Number: 4, Text: "wake", At: at(600), When: "every day at 07:00"},
	})
	var got []string
	for _, x := range st.Timers {
		got = append(got, fmt.Sprintf("%d/%s/%d/%s", x.Number, x.What, x.At, x.ComesBack))
	}
	want := []string{"3//300/", "4/wake/600/every day at 07:00", "1/the eggs/900/", "2/" + strings.Repeat("ä", 31) + "/0/when you arrive"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("the list:\n got %v\nwant %v", got, want)
	}
	if w := st.Timers[3].What; len(w) > timerWhat || !utf8.ValidString(w) {
		t.Errorf("what it is for, cut: %d bytes, valid %v", len(w), utf8.ValidString(w))
	}
	if st.More != 0 {
		t.Errorf("more: %d, want 0", st.More)
	}
	if err := limits.Check(st); err != nil {
		t.Errorf("the state against the model's bounds: %v", err)
	}

	var many []timers.Item
	for i := 1; i <= 15; i++ {
		many = append(many, timers.Item{Number: i, At: at(int64(2000 - i))})
	}
	st = timersOf(many)
	if len(st.Timers) != 12 || st.More != 3 || st.Timers[0].Number != 15 {
		t.Errorf("fifteen: %d listed, %d more, the first is number %d; want 12, 3, 15", len(st.Timers), st.More, st.Timers[0].Number)
	}
	if err := limits.Check(st); err != nil {
		t.Errorf("fifteen against the model's bounds: %v", err)
	}
	if st := timersOf(nil); len(st.Timers) != 0 || st.More != 0 {
		t.Errorf("none: %v", st)
	}
	// CONTROL for the bounds' check: a state over them is refused by it
	if err := limits.Check(&tm.TimersState{Timers: []*tm.Timer{{What: long}}}); err == nil {
		t.Error("CONTROL: a word of 80 bytes passes the model's bounds, so the check above shows nothing")
	}
}

// The state's number goes up when what a view would show changed, and only then; a read and the telling give the
// same number for the same timers; and a state is told once.
func TestTheCardsNumberCountsChanges(t *testing.T) {
	c := &timersCard{start: "s1"}
	one := []timers.Item{{Number: 1, Text: "tea", At: at(500)}}
	a := c.state(nil)
	if a.Stamp.Start != "s1" || a.Stamp.Revision != 1 || len(a.Timers) != 0 {
		t.Fatalf("the first state: %v", a)
	}
	if b := c.state(nil); b.Stamp.Revision != 1 {
		t.Errorf("read again, nothing changed: number %d, want 1", b.Stamp.Revision)
	}
	if b := c.state(one); b.Stamp.Revision != 2 || len(b.Timers) != 1 {
		t.Errorf("a timer set: %v, want number 2 with one timer", b)
	}
	n := c.news(one)
	if n == nil || n.Stamp.Revision != 2 {
		t.Fatalf("the telling after a read of the same timers: %v, want the state with number 2", n)
	}
	if again := c.news(one); again != nil {
		t.Errorf("told a second time with nothing changed: %v", again)
	}
	if n := c.news(nil); n == nil || n.Stamp.Revision != 3 || len(n.Timers) != 0 {
		t.Errorf("it rang: %v, want number 3 with none", n)
	}
	a.Timers = append(a.Timers, &tm.Timer{Number: 9}) // what was given out is the caller's: the card's own is not changed by it
	if b := c.state(nil); len(b.Timers) != 0 || b.Stamp.Revision != 3 {
		t.Errorf("after a caller changed what it was given: %v", b)
	}
}

// The whole state is told after each event of her timers that changed what a view would show: not for an event of
// another stream, not twice for one change; and when nobody could be told, her log says so.
func TestTheCardTellsEachChange(t *testing.T) {
	c := &timersCard{start: "s1"}
	var now []timers.Item
	events := make(chan nlog.Event)
	told := make(chan *tm.TimersState, 8)
	logged := make(chan map[string]any, 8)
	var fail error
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.follow(ctx, events, func() []timers.Item { return now }, func(st *tm.TimersState) error { told <- st; return fail },
			func(kind string, d map[string]any) {
				if kind == "plugin_served_told" {
					logged <- d
				}
			})
	}()
	none := func(what string) {
		t.Helper()
		// The next receive proves follow finished reading the previous snapshot.
		events <- nlog.Event{Stream: "sys"}
		select {
		case st := <-told:
			t.Fatalf("%s: told %v", what, st)
		default:
		}
	}
	next := func(what string) *tm.TimersState {
		t.Helper()
		select {
		case st := <-told:
			<-logged
			return st
		case <-time.After(2 * time.Second):
			t.Fatalf("%s: nothing told", what)
			return nil
		}
	}
	c.state(nil) // a view read it first: number 1
	now = []timers.Item{{Number: 1, Text: "tea", At: at(500)}}
	events <- nlog.Event{Stream: "sys", Kind: "set"}
	none("an event of another stream")
	events <- nlog.Event{Stream: "timers", Kind: "set"}
	if st := next("a timer set"); st.Stamp.Revision != 2 || len(st.Timers) != 1 || st.Timers[0].What != "tea" {
		t.Errorf("a timer set: told %v", st)
	}
	events <- nlog.Event{Stream: "timers", Kind: "said"}
	none("an event of her timers that changed nothing a view shows")
	now = nil
	fail = fmt.Errorf("group not watched")
	events <- nlog.Event{Stream: "timers", Kind: "rang"}
	select {
	case <-told:
	case <-time.After(2 * time.Second):
		t.Fatal("it rang: nothing told")
	}
	if d := <-logged; d["error"] != "group not watched" || d["revision"] != uint64(3) {
		t.Errorf("nobody could be told: her log has %v", d)
	}
	cancel()
	<-done
}
