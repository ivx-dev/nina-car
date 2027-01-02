package carcore

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/nina-ai-dev/nina-core/core"
	"github.com/nina-ai-dev/nina-core/dialoguegate"
	nlog "github.com/nina-ai-dev/nina-core/log"

	vo "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/vehicle_observer"

	"github.com/nina-ai-dev/nina-car/core/carcore/readings"
)

// rows: her log's rows of one stream and kind, their data.
func rows(t *testing.T, home, stream, kind string) []string {
	t.Helper()
	L, err := nlog.Open(LogPath(home))
	if err != nil {
		t.Fatal(err)
	}
	defer L.Close()
	var out []string
	L.Read(context.Background(), 0, func(e nlog.Event) error {
		if e.Kind == kind {
			out = append(out, string(e.Data))
		}
		return nil
	}, stream)
	return out
}

func call(k *core.Core, tool string, args map[string]any) (string, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	o := k.Call(ctx, tool, args)
	return o.Status, o.Text
}

// WITH HER RULES SHE HAS HER WORLD IN A CAR (the host plan's step 3): her personality's whole composition runs on
// the cabin's world under its own director. Her voice is given her timers; not her music (the car's is its radio),
// not her habits (they do not repeat a plugin's deed yet) and not the reading of a home. A timer is set through her director, rings when it is due,
// and she is told to say it; one that still runs is there after a restart on the same log, and can be cancelled.
func TestInACarHerTimersAreSetRingAndOutliveARestart(t *testing.T) {
	home, rules := startHome(t), []string{shipped(t, true)}
	runningCar(t, home, rules, func(c *Car) {
		var names []string
		for _, d := range voiceTools(nil, c.K, nil, nil).Decls {
			for _, f := range d.FunctionDeclarations {
				names = append(names, f.Name)
			}
		}
		sort.Strings(names)
		if got := strings.Join(names, " "); got != "home_routines home_timers" {
			t.Errorf("her own tools for her voice in a car: %s", got)
		}
		if c.K.Timers == nil {
			t.Fatal("she keeps no timers")
		}
		if st, text := call(c.K, "home_timers", map[string]any{"intent": "SET", "minutes": 0.05, "subject": "tea"}); st != "done" || !strings.Contains(text, "tea") {
			t.Fatalf("a timer for tea: %s %q", st, text)
		}
		if st, text := call(c.K, "home_timers", map[string]any{"intent": "SET", "minutes": 30.0, "subject": "the long one"}); st != "done" {
			t.Fatalf("a timer for half an hour: %s %q", st, text)
		}
		deadline := time.Now().Add(12 * time.Second)
		for len(rows(t, home, "timers", "rang")) == 0 && time.Now().Before(deadline) {
			time.Sleep(200 * time.Millisecond)
		}
		if rang := rows(t, home, "timers", "rang"); len(rang) != 1 || !strings.Contains(rang[0], "tea") {
			t.Fatalf("the timer for tea rang: %v", rang)
		}
		var items []string
		for _, x := range c.K.Timers.Items() {
			items = append(items, x.Text)
		}
		if got := strings.Join(items, "|"); got != "the long one" {
			t.Errorf("her timers after the ring: %s", got)
		}
	})
	// she is told to say the ring, as a note of her own, and it REACHED HER VOICE as an urgent note (said at the next
	// free floor whether she is talking or asleep): her core has her dialogue as its voice in a car
	said := false
	for _, n := range rows(t, home, "view", "note") {
		var d struct{ Level, Text, Voice string }
		json.Unmarshal([]byte(n), &d)
		said = said || (d.Level == "urgent" && strings.Contains(d.Text, "tea") && d.Voice == "note:urgent")
	}
	if !said {
		t.Errorf("no urgent note of hers that reached her voice says the ring: %v", rows(t, home, "view", "note"))
	}
	if s := strings.Join(rows(t, home, "sys", "rules_director"), "\n"); !strings.Contains(s, `"world":"cabin"`) {
		t.Errorf("her log does not say that her director has the cabin's world: %s", s)
	}

	// a second start on the same home: the timer that still runs is there, and is cancelled by its number
	runningCar(t, home, rules, func(c *Car) {
		items := c.K.Timers.Items()
		if len(items) != 1 || items[0].Text != "the long one" {
			t.Fatalf("her timers after a restart: %+v", items)
		}
		if st, text := call(c.K, "home_timers", map[string]any{"intent": "CANCEL", "number": float64(items[0].Number)}); st != "done" {
			t.Fatalf("cancelled by its number: %s %q", st, text)
		}
		if items := c.K.Timers.Items(); len(items) != 0 {
			t.Errorf("after the cancel: %+v", items)
		}
	})
	for _, kind := range []string{"replay_mismatch", "replay_refused"} {
		if r := rows(t, home, "world", kind); len(r) != 0 {
			t.Errorf("her world's log has %s: %v", kind, r)
		}
	}
	if testing.Verbose() {
		fmt.Println("her log's world rows: genesis", len(rows(t, home, "world", "genesis")), "checkpoint", len(rows(t, home, "world", "checkpoint")))
	}
}

// THE PLACE HER MEMBERS READ IS THE SEATS. A reminder for leaving is due when the observer says every seat is
// empty, one for coming back when somebody sits again; neither while nothing changes. It holds that the place
// follows the seats, end to end, and asks her core directly: HER VOICE IS NOT GIVEN THIS VERB IN A CAR NOW (a
// reminder for leaving would be said to an empty cabin), which TestInACarAReminderByAnOccasionIsRefused holds.
func TestInACarAReminderFollowsTheSeats(t *testing.T) {
	standIn(t, "PARKED")
	seats := func(o vo.SeatOccupancy, stay uint64) *vo.CabinSeats {
		return &vo.CabinSeats{Source: vo.CarAreaSource_CarAreaSource_CAR_AREA_STAND_IN, Seat: []*vo.CabinSeat{
			{Position: "driver_seat", Occupancy: o, Stay: stay}, {Position: "front_seat", Occupancy: vo.SeatOccupancy_SeatOccupancy_SEAT_EMPTY}}}
	}
	obs := &seated{say: seats(vo.SeatOccupancy_SeatOccupancy_SEAT_TAKEN, 5)}
	was := askSeats
	askSeats = func() func(context.Context) (*vo.CabinSeats, error) { return obs.ask }
	t.Cleanup(func() { askSeats = was })
	home := startHome(t)
	runningCar(t, home, []string{shipped(t, true)}, func(c *Car) {
		for _, occasion := range []string{"leaving", "coming back"} {
			if st, text := call(c.K, "home_timers", map[string]any{"intent": "REMIND", "occasion": occasion, "subject": "keys " + occasion}); st != "done" {
				t.Fatalf("a reminder for %s: %s %q", occasion, st, text)
			}
		}
		rang := func(what string, want ...string) {
			t.Helper()
			deadline := time.Now().Add(8 * time.Second)
			for len(rows(t, home, "timers", "rang")) < len(want) && time.Now().Before(deadline) {
				time.Sleep(200 * time.Millisecond)
			}
			got := rows(t, home, "timers", "rang")
			if len(got) != len(want) {
				t.Fatalf("%s: rang %v, want %v", what, got, want)
			}
			for i, w := range want {
				if !strings.Contains(got[i], w) {
					t.Fatalf("%s: rang %v, want %v", what, got, want)
				}
			}
		}
		time.Sleep(3 * time.Second)
		rang("somebody sits, nothing changes")
		obs.set(seats(vo.SeatOccupancy_SeatOccupancy_SEAT_EMPTY, 0))
		rang("every seat empty", "keys leaving")
		time.Sleep(3 * time.Second)
		rang("still empty", "keys leaving")
		obs.set(seats(vo.SeatOccupancy_SeatOccupancy_SEAT_TAKEN, 6))
		rang("somebody sits again", "keys leaving", "keys coming back")
	})
	// and nothing of a seat is in her log for it: not in her world's rows either
	L, err := nlog.Open(LogPath(home))
	if err != nil {
		t.Fatal(err)
	}
	defer L.Close()
	L.Read(context.Background(), 0, func(e nlog.Event) error {
		if s := string(e.Data); strings.Contains(s, "driver_seat") || strings.Contains(s, "front_seat") {
			t.Errorf("her log names a seat: %s %s %s", e.Stream, e.Kind, s)
		}
		return nil
	})
}

// imageAlone: the car's personality as an image from before step 3 installs it: the plugin's file, the composition's
// file and its image, and the one file of her ontology; no unit's manifest.
func imageAlone(t *testing.T) string {
	t.Helper()
	car := os.Getenv("CAR_PERSONALITY")
	if car == "" {
		t.Skip("CAR_PERSONALITY not set")
	}
	d := filepath.Join(t.TempDir(), "nina-car-personality-plugin")
	for _, p := range []string{"plugin.yaml", "domains/composition.yaml", "domains/image.golden", "domains/build", "domains/ontology/port/her.rows", "domains/ontology/" + readings.File} {
		from, to := filepath.Join(car, p), filepath.Join(d, p)
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("cp", "-rL", from, to).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", p, err, out)
		}
	}
	return d
}

// ON AN IMAGE THAT INSTALLS HER PLUGIN'S IMAGE ALONE she starts as she did before step 3: on its director, which a
// plugin's deed is asked of, with no world and no timers, and her log says so and why. CONTROL: the same plugin
// with its domains whole gives her world (TestInACarHerTimersAreSetRingAndOutliveARestart).
func TestOnAnImageWithoutHerUnitsSheStartsOnHerDirectorAlone(t *testing.T) {
	home := startHome(t)
	runningCar(t, home, []string{imageAlone(t)}, func(c *Car) {
		if c.K.Timers != nil || len(c.K.HomeTools()) != 0 {
			t.Errorf("she has timers or tools of her own without her units")
		}
		if ok, why := judged(c.K, "begin", "music"); !ok {
			t.Errorf("a plugin's deed is not asked of her director: %q", why)
		}
	})
	s := strings.Join(rows(t, home, "sys", "rules_director"), "\n")
	if !strings.Contains(s, `"world":"none"`) || !strings.Contains(s, "ships no unit's manifest") {
		t.Errorf("her log does not say that she has no world, and why: %s", s)
	}
}

// IN A CAR HER VOICE IS REFUSED A REMINDER BY AN OCCASION, with a plain sentence, before her rules are asked: nothing
// is set, and her log says what was refused and what she was given to say. A reminder at a time goes as before.
func TestInACarAReminderByAnOccasionIsRefused(t *testing.T) {
	home := startHome(t)
	runningCar(t, home, []string{shipped(t, true)}, func(c *Car) {
		timers := voiceTools(nil, c.K, nil, nil).Funcs["home_timers"]
		if timers == nil {
			t.Fatal("her voice has no home_timers")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		for _, verb := range []string{"REMIND", "remind"} {
			got := timers(ctx, map[string]any{"intent": verb, "occasion": "leaving", "subject": "the keys"})
			if got["status"] != "refused" || got["text"] != "In the car I can remind you at a time." {
				t.Errorf("%s by an occasion: %v", verb, got)
			}
		}
		if items := c.K.Timers.Items(); len(items) != 0 {
			t.Errorf("a refused reminder is set: %+v", items)
		}
		if got := timers(ctx, map[string]any{"intent": "SET", "minutes": 20.0, "subject": "the keys"}); got["status"] != "done" {
			t.Errorf("a reminder at a time: %v", got)
		}
		if items := c.K.Timers.Items(); len(items) != 1 || items[0].Text != "the keys" {
			t.Errorf("her timers after it: %+v", items)
		}
	})
	if r := rows(t, home, "sys", "not_in_a_car"); len(r) != 2 || !strings.Contains(r[0], `"verb":"REMIND"`) || !strings.Contains(r[0], "at a time") {
		t.Errorf("her log's rows of what the car does not offer: %v", r)
	}
}

// IN A CAR A REMINDER THAT ALREADY NAMES A TIME IS SENT BACK TO BE PUT RIGHT, by the verb the car has: REPEAT with
// every, ALARM with a clock time; nothing is set by the refused call (SITL, 2026-12-29: "Remind me every weekday at
// eight…" came as REMIND, was refused plainly, and she gave up). CONTROL: by an occasion it stays the plain refusal.
func TestInACarATimedReminderIsSentBackToItsVerb(t *testing.T) {
	home := startHome(t)
	runningCar(t, home, []string{shipped(t, true)}, func(c *Car) {
		timers := voiceTools(nil, c.K, nil, nil).Funcs["home_timers"]
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		for _, tc := range []struct {
			args map[string]any
			verb string
		}{
			{map[string]any{"intent": "REMIND", "at": "08:00", "every": "weekday", "subject": "call the office"}, "REPEAT"},
			{map[string]any{"intent": "REMIND", "at": "08:00", "every": "", "subject": "call the office"}, "ALARM"},
		} {
			got := timers(ctx, tc.args)
			text, _ := got["text"].(string)
			if got["status"] != "refused" || !dialoguegate.ToRepair(text) || !strings.Contains(text, tc.verb) {
				t.Errorf("%v: %v", tc.args, got)
			}
		}
		got := timers(ctx, map[string]any{"intent": "REMIND", "occasion": "leaving", "subject": "the keys", "every": "false"})
		if got["text"] != "In the car I can remind you at a time." {
			t.Errorf("CONTROL: by an occasion: %v", got)
		}
		if items := c.K.Timers.Items(); len(items) != 0 {
			t.Errorf("a refused reminder is set: %+v", items)
		}
	})
}
