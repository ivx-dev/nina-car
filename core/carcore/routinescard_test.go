package carcore

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/metis-lang-dev/metis-runtime/pkg/metishome"
	nlog "github.com/nina-ai-dev/nina-core/log"
	"github.com/nina-ai-dev/nina-core/routines"
	"github.com/perotheia/theia/go/limits"

	nr "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_routines"
)

// Her routines as the page lists them: as her core orders them, cut to the model's bounds and never in the middle of a
// letter; the first twelve, and how many more.
func TestHerRoutinesAsTheCardListsThem(t *testing.T) {
	long := strings.Repeat("ä", 100)
	st := routinesOf([]routines.Item{
		{ID: "morning_heating", Name: "morning heating", When: "at 07:30, weekdays", Text: "Climate: driver 22 °C", On: true, Last: at(900)},
		{ID: long, Name: long, When: long, Text: long},
	})
	if a := st.Routines[0]; a.Id != "morning_heating" || a.Name != "morning heating" || a.When != "at 07:30, weekdays" || a.What != "Climate: driver 22 °C" || !a.On || a.Last != 900 {
		t.Errorf("the first: %v", a)
	}
	b := st.Routines[1]
	if b.On || b.Last != 0 {
		t.Errorf("one that is off and never ran: %v", b)
	}
	for _, s := range []string{b.Id, b.Name, b.When, b.What} {
		if !utf8.ValidString(s) || s == "" {
			t.Errorf("cut in the middle of a letter, or away: %q", s)
		}
	}
	if err := limits.Check(st); err != nil {
		t.Errorf("against the model's bounds: %v", err)
	}
	var many []routines.Item
	for i := range 15 {
		many = append(many, routines.Item{ID: fmt.Sprint("r", i)})
	}
	if st := routinesOf(many); len(st.Routines) != 12 || st.More != 3 || limits.Check(st) != nil {
		t.Errorf("fifteen: %d listed, %d more", len(st.Routines), st.More)
	}
	if err := limits.Check(&nr.RoutinesState{Routines: []*nr.Routine{{What: long}}}); err == nil {
		t.Error("CONTROL: words over the bounds pass, so the checks above show nothing")
	}
}

// The state is told whole after an event of her routines that changed what a view shows, once, with a number that went
// up; and what is told of it in her log is how many, never a name.
func TestTheRoutinesCardTellsEachChange(t *testing.T) {
	var now []routines.Item
	c := &routinesCard{start: "s1", items: func() []routines.Item { return now }}
	if a := c.state(); a.Stamp.Start != "s1" || a.Stamp.Revision != 1 || c.state().Stamp.Revision != 1 {
		t.Fatalf("read twice with nothing changed: %v", c.state())
	}
	events, told, logged := make(chan nlog.Event), make(chan *nr.RoutinesState, 8), make(chan map[string]any, 8)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.follow(ctx, events, func(st *nr.RoutinesState) error { told <- st; return nil }, func(_ string, d map[string]any) { logged <- d })
	}()
	defer func() { cancel(); <-done }()
	now = []routines.Item{{ID: "tea", Name: "tea time", On: true}}
	events <- nlog.Event{Stream: "timers", Kind: "set"}
	select {
	case st := <-told:
		t.Fatalf("an event of another stream: told %v", st)
	case <-time.After(100 * time.Millisecond):
	}
	events <- nlog.Event{Stream: "routines", Kind: "armed"}
	if st := <-told; st.Stamp.Revision != 2 || len(st.Routines) != 1 || st.Routines[0].Name != "tea time" {
		t.Errorf("one kept: told %v", st)
	}
	if d := fmt.Sprint(<-logged); strings.Contains(d, "tea") || !strings.Contains(d, "routines:1") {
		t.Errorf("her log's row: %s", d)
	}
	events <- nlog.Event{Stream: "routines", Kind: "step"}
	select {
	case st := <-told:
		t.Fatalf("nothing a view shows changed: told %v", st)
	case <-time.After(100 * time.Millisecond):
	}
}

// A press is asked of her rules by the routine's whole id, and her own words for a no come back.
func TestAPressOnARoutine(t *testing.T) {
	long := strings.Repeat("a", 80)
	c := &routinesCard{items: func() []routines.Item { return []routines.Item{{ID: long}, {ID: "tea"}} }}
	var asked []string
	var no error
	button := func(arg string) (metishome.Outcome, error) {
		asked = append(asked, arg)
		return metishome.Outcome{}, no
	}
	on, off, forget := nr.RoutinePress_RoutinePress_ROUTINE_ON, nr.RoutinePress_RoutinePress_ROUTINE_OFF, nr.RoutinePress_RoutinePress_ROUTINE_FORGET
	for _, m := range []*nr.RoutinePressed{{Id: long[:routineName], Press: off}, {Id: "tea", Press: on}, {Id: "tea", Press: forget}} {
		if a := c.pressed(m, button); !a.Done || a.Why != "" {
			t.Errorf("%v: %v", m, a)
		}
	}
	if got := strings.Join(asked, "|"); got != "off "+long+"|on tea|forget tea" {
		t.Errorf("asked of her rules: %s", got)
	}
	for _, m := range []*nr.RoutinePressed{{Id: "coffee", Press: off}, {Id: "tea"}, {Id: "tea", Press: 9}} {
		if a := c.pressed(m, button); a.Done || a.Why == "" {
			t.Errorf("%v is done: %v", m, a)
		}
	}
	if len(asked) != 3 {
		t.Errorf("a press that means nothing was asked of her rules: %v", asked)
	}
	no = fmt.Errorf(" I have no such routine to turn off. ")
	if a := c.pressed(&nr.RoutinePressed{Id: "tea", Press: off}, button); a.Done || a.Why != "I have no such routine to turn off." {
		t.Errorf("refused: %v", a)
	}
}
