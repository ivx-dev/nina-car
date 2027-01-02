package carcore

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nina-ai-dev/nina-car/core/carcore/carstate"
	"github.com/nina-ai-dev/nina-car/core/carcore/port"
)

// laterRig: laters with everything round it a stand-in, and a clock of its own.
type laterRig struct {
	*laters
	mu      sync.Mutex
	told    []string
	asked   []string
	context string
	state   string
	guided  bool
	there   bool
	busy    bool // the road: her rules conclude nothing
	refuse  bool
	at      time.Time
	rows    []map[string]any
	quiet   time.Time // since when they want to be left in peace
}

func newLaterRig() *laterRig {
	r := &laterRig{state: carstate.Driving, at: time.Unix(1_000_000, 0)}
	r.laters = &laters{
		tell: func(atoms ...string) ([]string, error) {
			if r.refuse {
				return nil, errors.New("no such atom")
			}
			r.told = append(r.told, atoms...)
			if in, ok := strings.CutPrefix(atoms[len(atoms)-1], "later_met("); ok && !r.busy {
				return []string{"later_says(" + in[:strings.LastIndex(in, ",")] + ",still_wanted)"}, nil
			}
			return nil, nil
		},
		deedOf: func(tool string, args map[string]any) (string, string, bool) {
			return "open", "window", tool == "cabin_management"
		},
		car:     func() string { return r.state },
		arrived: func(context.Context) (bool, bool) { return r.there, r.there || r.guided },
		near: func(_ context.Context, p map[string]any) (bool, string, string) {
			switch {
			case p["place"] == "Steinbach" && p["choice"] == nil:
				return false, "", "There are two Steinbach. Which one?"
			case p["place"] == "Nowhere":
				return false, "", "Nowhere was not found."
			}
			return r.there, "Lindenau, Seeland", ""
		},
		ask:   func(text string) error { r.asked = append(r.asked, text); return nil },
		peace: func() time.Time { return r.quiet },
		know:  func(line string) { r.context = line },
		log:   func(_ string, d map[string]any) { r.rows = append(r.rows, d) },
		now:   func() time.Time { return r.at }}
	return r
}

func (r *laterRig) wish(t *testing.T, when, opening string) (string, string) {
	t.Helper()
	return r.keep(context.Background(), map[string]any{"wish": "open my " + opening, "when": when, "tool": "cabin_management",
		"arguments": `{"intent":"CABIN_OPEN","opening":"` + opening + `"}`})
}

func (r *laterRig) step(d time.Duration) { r.at = r.at.Add(d); r.beat(context.Background()) }

// A WISH FOR LATER IS ASKED ONCE WHEN ITS TIME COMES, AND NOTHING IS DONE BY ITSELF (V03-C09-S02).
func TestAWishForLaterIsAskedOnceWhenItsTimeComes(t *testing.T) {
	r := newLaterRig()
	if st, text := r.wish(t, whenParked, "driver's window"); st != "ok" {
		t.Fatalf("%s: %s", st, text)
	}
	if !strings.Contains(r.context, "driver's window") {
		t.Errorf("her context does not have it: %q", r.context)
	}
	for i := 0; i < 5; i++ {
		r.step(time.Minute)
	}
	if len(r.asked) > 0 {
		t.Fatalf("asked before the car was parked: %v", r.asked)
	}
	r.state = carstate.Parked
	r.step(2 * time.Second)
	r.step(time.Minute)
	if len(r.asked) != 1 || !strings.Contains(r.asked[0], "driver's window") || !strings.Contains(r.asked[0], "cabin_management") {
		t.Fatalf("asked %v", r.asked)
	}
	if r.context != "" {
		t.Errorf("still in her context: %q", r.context)
	}
	for _, row := range r.rows { // no words of theirs and no arguments in a log
		for _, v := range row {
			if s, ok := v.(string); ok && strings.Contains(s, "driver's") {
				t.Errorf("a log has their words: %v", row)
			}
		}
	}
}

// While the road does not let her, it waits; and when the moment is gone before she could ask, it waits for the next.
func TestAWishWaitsForTheRoad(t *testing.T) {
	r := newLaterRig()
	r.state = carstate.Parked
	r.wish(t, whenMoving, "window")
	r.busy, r.state = true, carstate.Driving
	for i := 0; i < 4; i++ {
		r.step(laterAgain)
	}
	if len(r.asked) > 0 {
		t.Fatal("asked on a road that does not let her")
	}
	r.busy = false
	r.step(laterAgain)
	if len(r.asked) != 1 {
		t.Fatalf("asked %d times", len(r.asked))
	}
}

func TestAWishForLaterIsOver(t *testing.T) {
	park := func(r *laterRig) {
		r.state = carstate.Parked
		r.step(2 * time.Second)
	}
	t.Run("taken back", func(t *testing.T) {
		r := newLaterRig()
		r.wish(t, whenParked, "window")
		if st, _ := r.drop(context.Background(), map[string]any{"number": float64(1)}); st != "ok" {
			t.Fatal(st)
		}
		if park(r); len(r.asked) > 0 {
			t.Error("asked all the same")
		}
	})
	t.Run("one of two taken back, the other stays", func(t *testing.T) {
		r := newLaterRig()
		r.wish(t, whenParked, "driver's window")
		r.wish(t, whenParked, "trunk")
		r.drop(context.Background(), map[string]any{"number": float64(1)})
		r.told = nil
		if park(r); len(r.asked) != 1 || !strings.Contains(r.asked[0], "trunk") || r.told[0] != "later_wish(open,window,at_state)" {
			t.Errorf("asked %v, told %v", r.asked, r.told)
		}
	})
	t.Run("done meanwhile", func(t *testing.T) {
		r := newLaterRig()
		r.wish(t, whenParked, "window")
		r.done("cabin_management", map[string]any{"intent": "CABIN_CLOSE", "opening": "trunk"})
		if len(r.wishes) != 1 {
			t.Fatal("another deed ended it")
		}
		r.done("cabin_management", map[string]any{"intent": "CABIN_OPEN", "opening": "window", "evidence": "open it now"})
		if park(r); len(r.asked) > 0 {
			t.Error("asked about what is done")
		}
	})
	t.Run("the trip is over", func(t *testing.T) {
		r := newLaterRig()
		r.guided = true
		r.wish(t, whenArrived, "window")
		park(r)
		r.step(tripOver)
		if len(r.wishes) != 0 || r.told[len(r.told)-1] != "trip_ended" || len(r.asked) > 0 {
			t.Errorf("wishes %d, told %v", len(r.wishes), r.told)
		}
	})
}

// What cannot be kept is said, and is not kept.
func TestWhatCannotBeKeptForLater(t *testing.T) {
	ctx := context.Background()
	for name, f := range map[string]func(r *laterRig) (string, string){
		"no such occasion": func(r *laterRig) (string, string) { return r.wish(t, "tomorrow", "window") },
		"it is now":        func(r *laterRig) (string, string) { r.state = carstate.Parked; return r.wish(t, whenParked, "window") },
		"nothing guides":   func(r *laterRig) (string, string) { return r.wish(t, whenArrived, "window") },
		"no tool of the car": func(r *laterRig) (string, string) {
			return r.keep(ctx, map[string]any{"wish": "sing", "when": whenParked, "tool": "sing"})
		},
		"no arguments": func(r *laterRig) (string, string) {
			return r.keep(ctx, map[string]any{"wish": "x", "when": whenParked, "tool": "cabin_management", "arguments": "the window"})
		},
		"her rules refuse": func(r *laterRig) (string, string) { r.refuse = true; return r.wish(t, whenParked, "window") },
	} {
		r := newLaterRig()
		if st, _ := f(r); st != "refused" || len(r.wishes) != 0 {
			t.Errorf("%s: %s, %d kept", name, st, len(r.wishes))
		}
	}
	r := newLaterRig() // the same twice is one
	r.wish(t, whenParked, "window")
	r.wish(t, whenParked, "window")
	if len(r.wishes) != 1 {
		t.Errorf("%d kept", len(r.wishes))
	}
}

// AT A PLACE: which one is asked when it is not clear; it is asked about there, by the place's name, once.
func TestAWishForAPlace(t *testing.T) {
	ctx := context.Background()
	r := newLaterRig()
	keep := func(place string, more map[string]any) (string, string) {
		args := map[string]any{"wish": "open the roof", "when": whenPlace, "place": place, "tool": "cabin_management", "arguments": `{"opening":"roof"}`}
		for k, v := range more {
			args[k] = v
		}
		return r.keep(ctx, args)
	}
	if st, _ := r.keep(ctx, map[string]any{"wish": "x", "when": whenPlace, "tool": "cabin_management"}); st != "refused" {
		t.Error("kept with no place")
	}
	if st, _ := keep("Nowhere", nil); st != "refused" {
		t.Error("kept for a place that is not found")
	}
	if st, text := keep("Steinbach", nil); st != "refused" || !strings.Contains(text, "Which one?") {
		t.Errorf("%s: %s", st, text)
	}
	if st, text := keep("Steinbach", map[string]any{"choice": float64(1)}); st != "ok" || !strings.Contains(text, "you are at Lindenau, Seeland") {
		t.Fatalf("%s: %s", st, text)
	}
	r.step(time.Minute)
	if len(r.asked) > 0 {
		t.Fatal("asked on the way")
	}
	r.there = true
	r.step(time.Second)
	r.step(time.Minute)
	if len(r.asked) != 1 || !strings.HasPrefix(r.asked[0], "You are at Lindenau, Seeland now.") {
		t.Fatalf("asked %v", r.asked)
	}
	for _, row := range r.rows {
		for _, v := range row {
			if s, ok := v.(string); ok && (strings.Contains(s, "Lindenau") || strings.Contains(s, "Steinbach")) {
				t.Errorf("a log has a place: %v", row)
			}
		}
	}
}

// What Navigation answers, as its messages come to her (port.Pack.Words).
func TestHowNavigationSaysThatAPlaceIsReached(t *testing.T) {
	for _, c := range []struct {
		status, text string
		there        bool
		name, ask    string
	}{
		{"ok", `{"reason":"PLUGIN_OK","able":"NAV_READY","name":"Lindenau","where":"Seeland","away":"650 metres","there":true}`, true, "Lindenau, Seeland", ""},
		{"ok", `{"reason":"PLUGIN_OK","able":"NAV_READY","name":"Lindenau","where":"Lindenau","away":"12 kilometres"}`, false, "Lindenau", ""},
		{"ok", `{"reason":"PLUGIN_REFUSED","go":"NAV_GO_WHICH","say":"Which one?","choices":[{"choice":1,"name":"Steinbach"}]}`, false, "", "Which one? The choices"},
		{"ok", `{"reason":"PLUGIN_REFUSED"}`, false, "", "not found"},
		{"refused", "", false, "", "can't tell"},
	} {
		there, name, ask := nearBy(func(context.Context, string, map[string]any) (string, string) { return c.status, c.text })(context.Background(), nil)
		if there != c.there || name != c.name || (c.ask == "") != (ask == "") || !strings.Contains(ask, c.ask) {
			t.Errorf("%s: %v %q %q", c.text, there, name, ask)
		}
	}
}

// "When we reach Lindenau", kept as an arrival with nothing guiding: the place they named is waited for.
func TestAPlaceNamedForTheArrivalIsThatPlace(t *testing.T) {
	r := newLaterRig() // nothing guides
	r.near = func(_ context.Context, p map[string]any) (bool, string, string) { return r.there, "Lindenau", "" }
	st, text := r.keep(context.Background(), map[string]any{"wish": "open my roof", "when": whenArrived, "tool": "cabin_management", "place": "Lindenau",
		"street": "", "arguments": `{"intent":"CABIN_OPEN","opening":"roof"}`})
	if st != "ok" || len(r.wishes) != 1 || r.wishes[0].when != whenPlace {
		t.Fatalf("%s: %s", st, text)
	}
	r.there = true
	if r.step(laterAgain); len(r.asked) != 1 {
		t.Errorf("asked %d", len(r.asked))
	}
}

// Said once, kept twice by her model, each time with other words of the gate's beside the plugin's own: one wish, one question
// (the stand of 1 January, round 1). Another window is another wish.
func TestOneWishKeptTwiceIsAskedOnce(t *testing.T) {
	r := newLaterRig()
	r.state = carstate.Parked
	for _, with := range []string{`{"intent":"CABIN_OPEN","opening":"driver's window","act":"open my window"}`,
		`{"intent":"CABIN_OPEN","opening":"driver's window","act":"open my window","evidence":"open my window","said_to":"you","also":[]}`} {
		if st, text := r.keep(context.Background(), map[string]any{"wish": "open my window", "when": whenMoving, "tool": "cabin_management", "arguments": with}); st != "ok" {
			t.Fatalf("%s: %s", st, text)
		}
	}
	r.state = carstate.Driving
	r.step(laterAgain)
	if r.step(laterAgain); len(r.asked) != 1 {
		t.Fatalf("asked %d times: %q", len(r.asked), r.asked)
	}
	if strings.Contains(r.asked[0], "said_to") || strings.Contains(r.asked[0], `"evidence"`) {
		t.Errorf("the gate's words of then are in the call of now: %s", r.asked[0])
	}
	r.state = carstate.Parked
	r.wish(t, whenMoving, "driver's window")
	r.wish(t, whenMoving, "passenger's window")
	r.state = carstate.Driving
	r.step(laterAgain)
	r.step(laterAgain)
	if r.step(laterAgain); len(r.asked) != 3 {
		t.Errorf("two windows, asked %d", len(r.asked)-1)
	}
}

// Left in peace, she asks about no wish from before; after it, if it still is so, she does. One made since is theirs, and is asked.
func TestLeftInPeaceAWishFromBeforeWaits(t *testing.T) {
	r := newLaterRig()
	r.state = carstate.Parked
	r.wish(t, whenMoving, "driver's window")
	r.at = r.at.Add(time.Minute)
	r.quiet = r.at
	r.state = carstate.Driving
	if r.step(laterAgain); len(r.asked) != 0 {
		t.Fatalf("asked, left in peace: %q", r.asked)
	}
	r.state = carstate.Parked
	r.wish(t, whenMoving, "roof")
	r.state = carstate.Driving
	if r.step(laterAgain); len(r.asked) != 1 || !strings.Contains(r.asked[0], "roof") {
		t.Fatalf("one made since: %q", r.asked)
	}
	r.quiet = time.Time{}
	if r.step(laterAgain); len(r.asked) != 2 || !strings.Contains(r.asked[1], "driver's window") {
		t.Errorf("after it: %q", r.asked)
	}
}

func TestLeftInPeace(t *testing.T) {
	var on bool
	state, at, line := carstate.Driving, time.Unix(1_000_000, 0), ""
	p := &peace{core: func(v bool) error { on = v; return nil }, car: func() string { return state }, know: func(l string) { line = l },
		log: func(string, map[string]any) {}, now: func() time.Time { return at }}
	call := func(args map[string]any) {
		t.Helper()
		if st, text := p.call(context.Background(), args); st != "ok" {
			t.Fatalf("%s: %s", st, text)
		}
	}
	after := func(d time.Duration) { at = at.Add(d); p.beat() }
	call(map[string]any{"on": true})
	began := at
	at = at.Add(time.Minute)
	if call(map[string]any{"on": true}); !p.since().Equal(began) {
		t.Error("asked for again, and it began anew")
	}
	if after(5 * time.Hour); !on || line == "" {
		t.Error("it ended on the road")
	}
	state = carstate.Parked
	after(time.Second)
	if after(time.Hour); !on {
		t.Error("a stop on the way ended it")
	}
	if after(tripOver); on || line != "" {
		t.Error("the trip's end did not end it")
	}
	state = carstate.Driving
	call(map[string]any{"on": true, "minutes": float64(20)})
	if after(19 * time.Minute); !on {
		t.Error("over too early")
	}
	if after(2 * time.Minute); on {
		t.Error("their minutes are over, and it is not")
	}
	call(map[string]any{"on": true})
	call(map[string]any{"on": false})
	if on || !p.since().IsZero() {
		t.Error("taken back, and still on")
	}
}

// THE SAME WITH HER RULES, on the real image with the Cabin plugin: kept, not asked while the road is busy, asked once when it is
// gentle, and no deed at any time. CAR_CABIN_PLUGIN as in door_test.go.
func TestAWishForLaterWithHerRules(t *testing.T) {
	dir := os.Getenv("CAR_CABIN_PLUGIN")
	if dir == "" {
		t.Skip("CAR_CABIN_PLUGIN not set")
	}
	pack, err := port.ReadPack(filepath.Join(dir, "nina"))
	if err != nil {
		t.Fatal(err)
	}
	tools := map[string]*port.Tool{}
	for _, x := range pack.Tools {
		tools[x.Name] = x
	}
	startCabin(t, false, []string{pluginRoot(t, dir)}, func(cb *cabinRun) {
		cb.carry.reach = func(string) []string { return []string{"reach(free)"} }
		cb.sm.say("PARKED")
		cb.road(false)
		at, state := time.Now(), carstate.Parked
		var asked []string
		k := cb.c.K
		l := &laters{tell: func(atoms ...string) ([]string, error) {
			out, err := k.Tell(atoms...)
			t.Logf("told %v: %v %v", atoms, out, err)
			return out, err
		}, deedOf: func(tool string, args map[string]any) (string, string, bool) {
			d, c, ok := k.PackageDeed("cabin_management", strings.ToUpper(tool), pack.Frame(tools[tool], args)) // as her port asks it (port.Agent.DeedOf)
			t.Logf("deed %s %s %v", d, c, ok)
			return d, c, ok
		}, car: func() string { return state }, arrived: func(context.Context) (bool, bool) { return false, false }, peace: func() time.Time { return time.Time{} },
			ask: func(s string) error { asked = append(asked, s); return nil }, know: func(string) {},
			log: func(_ string, d map[string]any) { t.Log(d) }, now: func() time.Time { return at }}
		keep := func() {
			t.Helper()
			if st, text := l.keep(context.Background(), map[string]any{"wish": "open my window", "when": whenMoving, "tool": "cabin_open",
				"arguments": `{"opening":"driver's window"}`}); st != "ok" {
				t.Fatalf("%s: %s", st, text)
			}
		}
		step := func() { at = at.Add(laterAgain); l.beat(context.Background()) }
		keep()
		step()
		cb.sm.say("DRIVING")
		state = carstate.Driving
		cb.road(true)
		step()
		if len(asked) > 0 {
			t.Error("asked on a busy road")
		}
		cb.road(false)
		step()
		step()
		if len(asked) != 1 {
			t.Errorf("asked %d times", len(asked))
		}
		state = carstate.Parked // taken back: her rules have it no more
		keep()
		l.drop(context.Background(), nil)
		if out, err := k.Tell("later_met(open,window,at_state)"); err != nil || strings.Contains(strings.Join(out, " "), "later_says") {
			t.Errorf("taken back, and her rules ask: %v %v", out, err)
		}
		// A DOOR, wished for while the car drives: kept as a door, and asked once when it is parked. What her rules bar while it
		// drives is the deed, never the wish.
		cb.sm.say("DRIVING")
		state, asked = carstate.Driving, nil
		if st, text := l.keep(context.Background(), map[string]any{"wish": "open my door", "when": whenParked, "tool": "cabin_open",
			"arguments": `{"opening":"driver's door"}`}); st != "ok" || len(l.wishes) != 1 || l.wishes[0].class != "door" && pack.Things.Kinds != nil {
			t.Fatalf("a door: %s: %s %+v", st, text, l.wishes)
		}
		step()
		if len(asked) > 0 {
			t.Error("a door, asked while the car drives")
		}
		cb.sm.say("PARKED")
		state = carstate.Parked
		step()
		step()
		if len(asked) != 1 || !strings.Contains(asked[0], `call cabin_open with {"opening":"driver's door"}`) {
			t.Errorf("a door, when it is parked: %q", asked)
		}
		if n := cb.carry.count(); n != 0 {
			t.Errorf("%d deeds by itself", n)
		}
	})
}

// WHAT HER RULES CONCLUDE LATE COMES AS ONE LINE, with other atoms beside the wish's: it is asked all the same.
func TestAWishConcludedLateAmongOthersIsAsked(t *testing.T) {
	r := newLaterRig()
	if st, text := r.wish(t, whenParked, "driver's window"); st != "ok" {
		t.Fatalf("%s: %s", st, text)
	}
	r.busy, r.state = true, carstate.Parked
	r.step(2 * time.Second)
	r.step(time.Minute)
	if len(r.asked) > 0 {
		t.Fatalf("asked with nothing concluded: %v", r.asked)
	}
	r.concluded("word_goes(talk) later_says(open, door, still_wanted) noted(open,window)")
	if len(r.asked) > 0 {
		t.Fatalf("asked about another thing: %v", r.asked)
	}
	r.concluded("word_goes(talk) later_says(open, window, still_wanted) noted(open,window)")
	if len(r.asked) != 1 || !strings.Contains(r.asked[0], "driver's window") {
		t.Fatalf("asked %v", r.asked)
	}
}
