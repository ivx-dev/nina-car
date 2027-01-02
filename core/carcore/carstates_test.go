package carcore

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/nina-ai-dev/nina-core/dialoguegate"

	"github.com/nina-ai-dev/nina-car/core/carcore/carstate"
	"github.com/nina-ai-dev/nina-car/core/carcore/vss"
)

const (
	frontDoors = "Vehicle.Cabin.Door.Row1."
	rearDoors  = "Vehicle.Cabin.Door.Row2."
	trunks     = "Vehicle.Body.Trunk."
)

// stateRun: her car on her real rules, what they keep kept, and its doors and locks as the Databroker gives them.
func stateRun(t *testing.T, rules, home string, f func(*cabinRun)) {
	t.Helper()
	sm := standIn(t, "PARKED")
	runningWith(t, Options{Home: home, Rules: []string{rules}, RulesKeep: true}, func(c *Car) {
		if c.reads == nil || len(rows(t, home, "sys", "readings_none")) != 0 {
			t.Fatal("nothing of the car is read: ", rows(t, home, "sys", "readings_none"))
		}
		f(&cabinRun{t: t, home: home, c: c, sm: sm, f: c.heardOf})
	})
}

// all: one leaf of both sides of a row, or both ends of the trunk.
func (cb *cabinRun) all(at, leaf string, v any) {
	for _, s := range map[bool][]string{true: {"Front", "Rear"}, false: {"DriverSide", "PassengerSide"}}[at == trunks] {
		cb.put(at+s+"."+leaf, v)
	}
}

// asks: what her rules conclude of ATOMS, without the readings. Said once: what her director was too busy for is told it
// late, by her link, and its conclusions are then her log's.
func (cb *cabinRun) asks(from string, atoms ...string) []string {
	cb.t.Helper()
	late := func() (n int, out []string) {
		mine := false
		for _, x := range rows(cb.t, cb.home, "ontology", "crossing") {
			var c struct{ Cause, From, What string }
			json.Unmarshal([]byte(x), &c)
			switch {
			case !strings.HasSuffix(c.Cause, "(told late)"):
			case c.From == "link":
				mine = strings.HasPrefix(c.What, strings.Join(atoms, " "))
			case c.From == "director" && mine && !strings.HasPrefix(c.What, "busy"):
				n, out, mine = n+1, strings.Fields(c.What), false
			}
		}
		return n, out
	}
	before, _ := late()
	out, err := cb.c.K.TellAsked(dialoguegate.WithFrom(context.Background(), from), atoms...)
	if err != nil {
		cb.t.Fatal(err)
	}
	for end := time.Now().Add(20 * time.Second); out == nil; time.Sleep(50 * time.Millisecond) {
		if n, o := late(); n > before {
			out = append([]string{}, o...)
		} else if time.Now().After(end) {
			cb.t.Fatalf("her rules were not told in time: %v", atoms)
		}
	}
	out = slices.DeleteFunc(slices.Clone(out), func(a string) bool {
		return strings.HasPrefix(a, "stands_at(") || strings.HasPrefix(a, "asker") || strings.HasPrefix(a, "road(")
	})
	cb.t.Logf("%s %v -> %v", from, atoms, out)
	return out
}

func (cb *cabinRun) parked(word, want string) {
	cb.t.Helper()
	cb.sm.say(word)
	for end := time.Now().Add(5 * time.Second); cb.c.car.State() != want; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			cb.t.Fatalf("the car: %s, want %s", cb.c.car.State(), want)
		}
	}
}

// A LOCKED DOOR IS ITS PLUGIN'S TO REFUSE: an asking does not say which door it means, and the hood is one that has no lock.
// So with every lock of the car shut her rules hear that the locks are, and still let the deed go to the plugin, which
// knows the one (Cabin: reach locked). CONTROL in the same run: on the way the same asking is turned away.
func TestALockedCarLeavesTheDoorToItsPlugin(t *testing.T) {
	stateRun(t, shipped(t, true), startHome(t), func(cb *cabinRun) {
		asked := func(when string, goes bool) {
			t.Helper()
			out := cb.asks(dialoguegate.FromElsewhere, "asked(open,door)")
			if slices.Contains(out, "go(open,door)") != goes || slices.Contains(out, "latch_says(secured_door)") {
				t.Errorf("%s: %v", when, out)
			}
		}
		asked("nothing heard", true)
		for _, at := range []string{frontDoors, rearDoors} {
			cb.all(at, "IsLocked", true)
		}
		for _, at := range []string{"here", "beside"} {
			if a := "stands_at(lock," + at + ",closed)"; !slices.Contains(cb.c.K.Cfg.HostReadings(), a) {
				t.Errorf("her rules do not hear %s: %v", a, cb.c.K.Cfg.HostReadings())
			}
		}
		asked("all locked", true)
		cb.parked("DRIVING", carstate.Driving)
		asked("CONTROL, on the way", false)
	})
}

// EXACTLY ONE WORD FOR A CLASS AT A PLACE, for each the table names, whatever was heard; and her world's log has the
// word and never which door.
func TestEachStateIsToldOnceAndNamesNoDoor(t *testing.T) {
	home := startHome(t)
	stateRun(t, shipped(t, true), home, func(cb *cabinRun) {
		count := func() map[string]string {
			got := map[string]string{}
			for _, a := range cb.c.K.Cfg.HostReadings() {
				if x, is := strings.CutPrefix(a, "stands_at("); is {
					i := strings.LastIndex(x, ",")
					if got[x[:i]] != "" {
						t.Errorf("told twice: %s", a)
					}
					got[x[:i]] = strings.TrimSuffix(x[i+1:], ")")
				}
			}
			return got
		}
		n := len(count())
		if n < 8 {
			t.Fatalf("%v", count())
		}
		for k, w := range count() {
			if w != "stands_unknown" {
				t.Errorf("nothing heard, and %s is %s", k, w)
			}
		}
		cb.all(frontDoors, "IsOpen", false)
		cb.put(frontDoors+"PassengerSide.IsOpen", true)
		got := count()
		if len(got) != n || got["door,here"] != "opened" || got["door,beside"] != "stands_unknown" {
			t.Errorf("%v", got)
		}
		logged := 0
		for _, r := range rows(t, home, "world", "reading") {
			if strings.Contains(r, "standing_at") {
				logged++
				if strings.Contains(r, "Side") || strings.Contains(r, "Vehicle.") {
					t.Errorf("her log names the door: %s", r)
				}
			}
		}
		if logged == 0 {
			t.Error("no state in her world's log: this looked at nothing")
		}
	})
}

// A WORD STANDS UNTIL THE THING IS READ ANEW (ontology/policy/accounts, V03-C04-S02): the driver says the door is shut and
// the car reads it open: believed, and said. A reading that is lost and comes back the same ends nothing; another
// reading does, once. CONTROL: the edge not told, and the driver's word of the old reading still stands.
func TestWhatTheDriverSaidEndsWhenTheDoorIsReadAnew(t *testing.T) {
	said := "said_so(door,here,closed)"
	for _, edge := range []bool{true, false} {
		home := startHome(t)
		stateRun(t, shipped(t, true), home, func(cb *cabinRun) {
			told := 0
			cb.c.reads = takeReadings(cb.c.K.World.Apply, cb.c.dom.Moved, func(atoms ...string) ([]string, error) {
				for _, a := range atoms { // a first look at it (stands_check, for her warning gate) is no news
					if strings.HasPrefix(a, "stands_anew(") {
						told++
					}
				}
				if !edge {
					return nil, nil
				}
				return cb.asks(dialoguegate.FromUnknown, atoms...), nil
			}, func(kind string, d map[string]any) { t.Errorf("%s %v", kind, d) })
			cb.all(frontDoors, "IsOpen", true)
			if told != 0 {
				t.Errorf("read for the first time, and told as news %d times", told)
			}
			if out := cb.asks(dialoguegate.FromWheel, said); !slices.Contains(out, "overruled_of(door,here,opened,closed)") {
				t.Fatalf("the driver's word over the reading: %v", out)
			}
			cb.put(frontDoors+"DriverSide.IsOpen", nil)
			cb.put(frontDoors+"DriverSide.IsOpen", true)
			if told != 0 {
				t.Errorf("lost and back as it was: told %d times", told)
			}
			// a passenger says it is open: nothing while the driver's word stands; the reading is theirs, so nothing is asked either way
			cb.all(frontDoors, "IsOpen", false)
			if told != 1 {
				t.Errorf("it was shut: told %d times, want once", told)
			}
			out := cb.asks(dialoguegate.FromElsewhere, "said_so(door,here,opened)")
			if got := slices.Contains(out, "unsure_of(door,here,closed,opened)"); got != edge {
				t.Errorf("edge %v: a passenger disputes the new reading, and she asks the driver: %v (%v)", edge, got, out)
			}
		})
	}
}

// ONE REFUSED PATH TAKES NO OTHER WITH IT: the broker refuses a subscription whole for one path; the rest is heard all
// the same, and that one alone has no value. CONTROL: no path refused, one subscription and no more.
func TestARefusedPathIsAloneWithoutAValue(t *testing.T) {
	was, rest := readingsAgain, refusedAgain
	readingsAgain, refusedAgain = time.Millisecond, time.Hour
	defer func() { readingsAgain, refusedAgain = was, rest }()
	paths := []string{"a", "b", "c", "d", "e", "f", "g"}
	for _, bad := range []map[string]codes.Code{{}, {"c": codes.PermissionDenied, "g": codes.NotFound}} {
		ctx, stop := context.WithCancel(context.Background())
		var mu sync.Mutex
		got, asked := map[string]string{}, 0
		subscribe := func(ctx context.Context, ps []string, each func(string, vss.Reading)) error {
			mu.Lock()
			asked++
			mu.Unlock()
			for _, p := range ps {
				if code, is := bad[p]; is {
					why := map[codes.Code]string{codes.PermissionDenied: vss.Denied, codes.NotFound: vss.UnknownPath}[code]
					for _, q := range ps {
						each(q, vss.Reading{Absent: why})
					}
					return status.Error(code, "a broker's words with its address")
				}
			}
			for _, p := range ps {
				each(p, vss.Reading{})
			}
			<-ctx.Done()
			return ctx.Err()
		}
		var logged []string
		done := make(chan struct{})
		go func() {
			defer close(done)
			hear(ctx, subscribe, paths, func(p string, r vss.Reading) {
				mu.Lock()
				defer mu.Unlock()
				if had, is := got[p]; is && had != r.Absent {
					t.Errorf("%s: %q, then %q", p, had, r.Absent)
				}
				got[p] = r.Absent
			}, func(kind string, d map[string]any) {
				b, _ := json.Marshal(d)
				mu.Lock()
				defer mu.Unlock()
				logged = append(logged, string(b))
			})
		}()
		for end := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			mu.Lock()
			n := len(got)
			mu.Unlock()
			if n == len(paths) || time.Now().After(end) {
				break
			}
		}
		stop()
		<-done
		for _, p := range paths {
			want := map[codes.Code]string{codes.PermissionDenied: vss.Denied, codes.NotFound: vss.UnknownPath}[bad[p]]
			if w, is := got[p]; !is || w != want {
				t.Errorf("%v: %s: %q (%v), want %q", bad, p, w, is, want)
			}
		}
		if len(bad) == 0 && asked != 1 {
			t.Errorf("nothing refused: %d subscriptions", asked)
		}
		if s := strings.Join(logged, " "); strings.Contains(s, "address") || len(bad) > 0 && !strings.Contains(s, `"path":"c"`) {
			t.Errorf("her log: %s", s)
		}
	}
}

// HOW THE LAMPS OUTSIDE ARE, told with every question, once: a word only where it is true of each of them, so of whichever
// was meant. What her rules make of it is the scenes' (nina-narratives V03-C03-S01): the class is one that only a plugin's
// port brings, and with none of the lamps' installed her director here has no rule about it.
func TestHowTheLampsAreIsToldWhereItIsTrueOfEachOne(t *testing.T) {
	stateRun(t, shipped(t, true), startHome(t), func(cb *cabinRun) {
		lamps := []string{"Backup", "Beam.High", "Beam.Low", "Brake", "DirectionIndicator.Left", "DirectionIndicator.Right", "Fog.Front", "Fog.Rear",
			"Hazard", "LicensePlate", "Parking", "Running"}
		for i, l := range lamps {
			lamps[i] = "Vehicle.Body.Lights." + l + ".IsDefect"
		}
		told := func(when, want string) {
			t.Helper()
			var got []string
			for _, a := range cb.c.K.Cfg.HostReadings() {
				if strings.HasPrefix(a, "condition_of(") {
					got = append(got, a)
				}
			}
			if !slices.Equal(got, []string{"condition_of(exterior_lighting," + want + ")"}) {
				t.Errorf("%s: %q, want %s alone", when, got, want)
			}
		}
		told("nothing heard yet", "condition_unknown")
		for _, p := range lamps {
			cb.put(p, false)
		}
		told("all sound", "sound")
		cb.put(lamps[3], true)
		told("one of them is not", "condition_unknown")
		for _, p := range lamps {
			cb.put(p, true)
		}
		told("none is", "defect")
	})
}
