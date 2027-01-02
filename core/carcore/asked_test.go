package carcore

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nina-ai-dev/nina-car/core/carcore/port"
	"github.com/nina-ai-dev/nina-core/dialoguegate"
)

// A deed asked for now that her mind judges by itself: the measured case ("When it stops, I'll open it", and no call), and what
// must not be taken for it. Her real dialogue and gate, as promised_test.go.
func TestADeedAskedForNowGoesToHerRules(t *testing.T) {
	const (
		window = "Open my window."
		cant   = "I can't open it while the car is moving. When it stops, I'll open it."
	)
	says := func(s string) standMind { return func(string, []string) string { return s } }
	calls := func(call, then string) standMind { // at once
		return func(_ string, results []string) string {
			if len(results) == 0 {
				return call
			}
			return then
		}
	}
	onNote := func(call, then string) standMind { // only when she is sent back
		return func(told string, results []string) string {
			switch {
			case isNote(told) && len(results) == 0:
				return call
			case isNote(told):
				return then
			}
			return cant
		}
	}
	const openHood = `cabin_open {"act":"request","said_to":"you","evidence":"open the hood","opening":"hood"}`
	for _, c := range []struct {
		name  string
		words []string
		mind  standMind
		said  []string
		notes int
		deeds int
		back  string
	}{
		{name: "judged by herself, and called after the note", words: []string{window}, mind: onNote(openOnOld, "It is open."),
			said: []string{cant, "It is open."}, notes: 1, deeds: 1},
		{name: "her rules refuse it after the note", words: []string{"Open the hood."}, mind: onNote(openHood, "The car has to be parked."),
			said: []string{cant, "The car has to be parked."}, notes: 1, back: "has to be parked"},
		{name: "not called for the note either: once, and no more", words: []string{window}, mind: says(cant), said: []string{cant, cant}, notes: 1},
		{name: "the note is no word for anything else", words: []string{window},
			mind: onNote(`cabin_open {"act":"request","said_to":"you","evidence":"close the roof"}`, "No."), said: []string{cant, "No."}, notes: 1, back: "did not ask for this"},
		{name: "for later by the note", words: []string{window}, mind: onNote(keepCall, "I'll ask you then."), said: []string{cant, "I'll ask you then."}, notes: 1},
		{name: "two, and one called", words: []string{"Open my window and open the hood."},
			mind: func(told string, results []string) string {
				switch {
				case isNote(told) && strings.Contains(told, "my window"):
					return "the note is of the wrong one"
				case isNote(told) && len(results) == 0:
					return openHood
				case len(results) == 0:
					return `cabin_open {"act":"request","said_to":"you","evidence":"open my window","opening":"driver's window"}`
				}
				return "I did."
			}, said: []string{"I did.", "I did."}, notes: 1, deeds: 1, back: "has to be parked"},
		{name: "called at once", words: []string{window}, mind: calls(openOnOld, "It is open."), said: []string{"It is open."}, deeds: 1},
		{name: "refused already in this turn", words: []string{"Open the hood."}, mind: calls(openHood, "The car has to be parked."),
			said: []string{"The car has to be parked."}, back: "has to be parked"},
		{name: "kept for later by her reading", words: []string{window}, mind: calls(keepCall, "I'll ask you then."), said: []string{"I'll ask you then."}},
		{name: "she asks what is needed", words: []string{window}, mind: says("All the way?"), said: []string{"All the way?"}},
		{name: "a question", words: []string{"Is my window open?"}, mind: says(cant), said: []string{cant}},
		{name: "a statement", words: []string{"It's stuffy."}, mind: says(cant), said: []string{cant}},
		{name: "talk about it", words: []string{"I open the window too often."}, mind: says(cant), said: []string{cant}},
		{name: "a no", words: []string{"No, don't open my window."}, mind: says("All right."), said: []string{"All right."}},
		{name: "no tool for it", words: []string{"Open the glovebox."}, mind: says("I can't."), said: []string{"I can't."}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := startPromise(t, c.mind)
			r.guided = true
			for _, w := range c.words {
				r.says(t, w)
			}
			r.mu.Lock()
			defer r.mu.Unlock()
			if !slices.Equal(r.said, c.said) {
				t.Errorf("they heard %q, want %q", r.said, c.said)
			}
			if len(r.note) != c.notes || r.done != c.deeds {
				t.Errorf("%d notes, want %d; %d deeds, want %d: %q", len(r.note), c.notes, r.done, c.deeds, r.note)
			}
			if !strings.Contains(strings.Join(r.back, "\n"), c.back) {
				t.Errorf("her calls came back with %q", r.back)
			}
			for _, row := range r.rows {
				if s := fmt.Sprint(row); strings.Contains(s, "my window") || strings.Contains(s, "hood") || strings.Contains(s, "cabin_open") {
					t.Errorf("a log has their words or a call: %v", row)
				}
			}
		})
	}
}

// The same on a clock of its own: what ends it before it is looked at, and that it is looked at once.
func TestWhenTheHostLooksForADeedAskedForNow(t *testing.T) {
	const cant = "I can't do that now."
	for _, c := range []struct {
		name   string
		events []map[string]any
		goesOn bool
		notes  int
	}{
		{"she judged by herself", []map[string]any{{"ev": "reply_done", "said": cant}}, true, 1},
		{"she was silent: it was not said to her", []map[string]any{{"ev": "reply_done", "said": ""}}, true, 0},
		{"cut short", []map[string]any{{"ev": "cut"}, {"ev": "reply_done", "said": cant}}, true, 0},
		{"another note came", []map[string]any{{"ev": "reply_done", "said": cant}, {"ev": "turn", "text": "NOTE: news", "note": true}, {"ev": "reply_done", "said": "News."}}, true, 0},
		{"they spoke on", []map[string]any{{"ev": "reply_done", "said": cant}, {"ev": "turn", "text": "Never mind."}, {"ev": "reply_done", "said": "All right."}}, true, 0},
		{"a routine of it", []map[string]any{{"ev": "tool", "name": routinesTool, "args": map[string]any{"intent": "PROPOSE"}}, {"ev": "reply_done", "said": cant}}, true, 0},
		{"their turn is over for her gate", []map[string]any{{"ev": "reply_done", "said": cant}}, false, 0},
	} {
		r, notes := newLaterRig(), 0
		r.state = "DRIVING"
		u := &promised{l: r.laters, car: func() string { return r.state }, log: r.log, now: func() time.Time { return r.at }, back: func() {}, say: func(string) {},
			note: func(string) { notes++ }, more: func(string) bool { return c.goesOn },
			can: func(context.Context) []dialoguegate.Doable {
				return []dialoguegate.Doable{{Tool: "cabin_open", Deed: "open", Class: "window", Thing: "driver's window"}}
			}}
		u.hears(map[string]any{"ev": "turn", "text": "Open my window."})
		for _, e := range c.events {
			u.hears(e)
		}
		for range 3 {
			r.at = r.at.Add(time.Minute)
			u.beat()
		}
		if notes != c.notes || len(r.rows) != notes {
			t.Errorf("%s: %d notes, want %d; rows %v", c.name, notes, c.notes, r.rows)
		}
	}
}

// The same words against the Cabin as it is installed and her shipped rules: each is read as its tool and its class, and where her
// rules turn the deed away on the way, their sentence comes with the name of the thing asked for. CAR_CABIN_PLUGIN as in
// door_class_test.go.
func TestADeedAskedForNowWithTheCabinAndHerRules(t *testing.T) {
	dir := os.Getenv("CAR_CABIN_PLUGIN")
	if dir == "" {
		t.Skip("CAR_CABIN_PLUGIN not set")
	}
	pack, err := port.ReadPack(filepath.Join(dir, "nina"))
	if err != nil {
		t.Fatal(err)
	}
	startCabin(t, false, []string{pluginRoot(t, dir)}, func(cb *cabinRun) {
		cb.carry.reach = func(string) []string { return []string{"reach(free)"} }
		var can []dialoguegate.Doable
		for _, x := range pack.Tools {
			if x.Read {
				continue
			}
			_, verb, _ := strings.Cut(x.Name, "_")
			for _, thing := range []string{"driver's window", "roof", "driver's door", "trunk", "hood"} {
				d, c, _ := cb.c.K.PackageDeed("cabin_management", strings.ToUpper(x.Name), map[string]any{"device": thing})
				can = append(can, dialoguegate.Doable{Tool: x.Name, Deed: d, Verb: verb, Class: c, Thing: thing})
			}
		}
		for words, want := range map[string]string{"Open my window.": "cabin_open window", "Open the roof.": "cabin_open window", "Open my door.": "cabin_open door",
			"Open the trunk.": "cabin_open door", "Open the hood.": "cabin_open door", "Close the trunk.": "cabin_close door"} {
			if o := dialoguegate.AskedNow(words, can); len(o) != 1 || o[0].Of[0].Tool+" "+o[0].Of[0].Class != want {
				t.Errorf("%s: %+v, want %s", words, o, want)
			}
		}
		cb.sm.say("DRIVING")
		time.Sleep(2500 * time.Millisecond)
		for _, x := range cb.c.K.PackageTools("voice") {
			if x.Domain == "cabin_management" {
				st, text := x.Call(context.Background(), map[string]any{"intent": "CABIN_OPEN", "opening": "hood", "device": "hood"})
				t.Log(st, text)
				if st != "refused" || !strings.HasPrefix(text, `Not done, for "hood": `) || cb.carry.count() > 0 {
					t.Errorf("the hood on the way: %s %q", st, text)
				}
			}
		}
	})
}
