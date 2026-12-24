package port

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/nina-ai-dev/nina-car/core/carcore/cabin"
	"github.com/nina-ai-dev/nina-car/core/carcore/carstate"
	"github.com/nina-ai-dev/nina-car/core/carcore/carworld"
	nlog "github.com/nina-ai-dev/nina-core/log"
)

// carNow: the car's world as the test sets it: how the car stands, and the rear seat as the fold would give it
// ("" never told of).
type carNow struct {
	mu          sync.Mutex
	state, rear string
	rows        []map[string]any // her host's own rows (car_readings)
}

func (c *carNow) set(state, rear string) {
	c.mu.Lock()
	c.state, c.rear = state, rear
	c.mu.Unlock()
}

func (c *carNow) world() *carworld.World {
	return &carworld.World{
		Car: func() carstate.Look {
			c.mu.Lock()
			defer c.mu.Unlock()
			return carstate.Look{State: c.state, Source: carstate.SourceSM}
		},
		Cabin: func() cabin.Look {
			c.mu.Lock()
			defer c.mu.Unlock()
			l := cabin.Look{Source: "simulated", Answers: true, Seats: []cabin.Seat{{Position: "driver_seat", Occupancy: cabin.Taken, Episode: 3}}}
			switch c.rear {
			case cabin.Taken:
				l.Seats = append(l.Seats, cabin.Seat{Position: "rear_seat", Occupancy: cabin.Taken, Episode: 5})
			case cabin.Empty, cabin.NotKnown:
				l.Seats = append(l.Seats, cabin.Seat{Position: "rear_seat", Occupancy: c.rear})
			}
			return l
		}}
}

func (c *carNow) logf(kind string, data map[string]any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if kind == "car_readings" {
		c.rows = append(c.rows, data)
	}
}

var stewardDir = filepath.Join("testjudge", "steward", "rules", "build")

// stewardAir: the stand-in with zones, and in her core the stand-in that judges by the car's world, loaded as her car
// core loads a judging package (carworld.Load): no host of its own, its readings answered from the car's world.
func stewardAir(t *testing.T) (*life, *airNode, *carNow, *herSide) {
	t.Helper()
	n := newAir()
	l, h := airLife(t, n)
	c := &carNow{state: carstate.Parked}
	if name, err := carworld.Load(l.a.cfg.Core, c.world(), c.logf, stewardDir, ""); err != nil || name != "steward" {
		t.Fatalf("the stand-in that judges by the car's world is not taken: %q %v", name, err)
	}
	return l, n, c, h
}

// A deed of a judged class is judged from the car's world, by her host and nobody else: the driver's zone goes on
// whoever sits in the rear; the rear's zone with somebody there is theirs, with the judge's own sentence; and with
// nobody known in the rear (empty, not known, never told of: one to a rule) nothing is done.
func TestADeedIsJudgedFromTheCarsWorld(t *testing.T) {
	l, n, c, h := stewardAir(t)
	sent := func(zone string) int { return n.made("AirSet " + zone) }

	for i, rear := range []string{"", cabin.Empty, cabin.NotKnown, cabin.Taken} { // revisor: the driver's own air with the rear taken
		c.set(carstate.Parked, rear)
		if st, text := air(l, "air_set", "driver", map[string]any{"celsius": 21 + i}); st != "sent" || sent("driver") != i+1 {
			t.Fatalf("the driver's zone, the rear %q: %s %q, %d calls", rear, st, text, sent("driver"))
		}
	}
	c.set(carstate.Parked, cabin.Taken)
	st, text := air(l, "air_set", "rear", map[string]any{"celsius": 22})
	if st != "refused" || text != "Not done: somebody sits in the rear, and the rear is theirs to set. Ask them." || sent("rear") != 0 {
		t.Errorf("the rear's zone with somebody there: %s %q, %d calls", st, text, sent("rear"))
	}
	for _, rear := range []string{"", cabin.Empty, cabin.NotKnown} {
		c.set(carstate.Parked, rear)
		if st, text = air(l, "air_set", "rear", map[string]any{"celsius": 22}); st != "refused" || !strings.Contains(text, "did not answer") || sent("rear") != 0 {
			t.Errorf("the rear's zone, the rear %q: %s %q, %d calls", rear, st, text, sent("rear"))
		}
	}
	// the car's state is not something this judge asks: on the road the same
	c.set(carstate.Driving, cabin.Taken)
	if st, _ = air(l, "air_set", "rear", map[string]any{"celsius": 22}); st != "refused" || sent("rear") != 0 {
		t.Errorf("on the road: %s, %d calls", st, sent("rear"))
	}

	// HER LOG HAS NOTHING OF A SEAT. Of each reading: that it was answered. Of her host: the sources and their ages.
	// What a judging's own row says (the rear's air, referred) is the deed's outcome, and stays.
	var all, readings, judged []string
	h.log.Read(context.Background(), 0, func(e nlog.Event) error {
		all = append(all, string(e.Data))
		switch e.Kind {
		case "package-readings":
			if strings.Contains(string(e.Data), `"plugin":"steward"`) {
				readings = append(readings, string(e.Data))
			}
		case "package-judged":
			judged = append(judged, string(e.Data))
		}
		return nil
	})
	c.mu.Lock()
	rows, _ := json.Marshal(c.rows)
	asked := len(c.rows)
	c.mu.Unlock()
	all = append(all, string(rows))
	for _, row := range all {
		for _, word := range []string{"present(", "rear_seat", "driver_seat", "about(", `"atoms"`, `"episode"`, `"occupancy"`, `"set":`} {
			if strings.Contains(row, word) {
				t.Errorf("her log has %q: %s", word, row)
			}
		}
	}
	if asked != 9 || len(readings) != 9 || len(judged) != 9 {
		t.Fatalf("9 judgings: her host was asked %d times, %d readings rows, %d judged rows", asked, len(readings), len(judged))
	}
	for _, r := range readings {
		if r != `{"answered":true,"plugin":"steward","verb":"STEWARD_JUDGE"}` {
			t.Errorf("a readings row: %s", r)
		}
	}
	c.mu.Lock()
	first, last := c.rows[0], c.rows[8]
	c.mu.Unlock()
	if len(first) != 8 || first["judge"] != "steward" || first["verb"] != "STEWARD_JUDGE" || first["car"] != carstate.Parked || first["car_source"] != "sm" ||
		first["cabin_source"] != "simulated" || first["cabin_answers"] != true || last["car"] != carstate.Driving {
		t.Errorf("her host's row: %v … %v", first, last)
	}
	if !strings.Contains(judged[4], `"reports":["refer"]`) || !strings.Contains(judged[4], `"thing":"rear_air"`) || !strings.Contains(judged[5], `"why":"judge_silent"`) {
		t.Errorf("the judging's own rows: %s | %s", judged[4], judged[5])
	}
}

// What her host refuses, by name, and what that shuts: a package that reads an atom she cannot tell (the warden's
// are its own host's), one that judges nothing, one that is not the certified one, a folder with no built package.
// A judge refused shuts its class: no deed of it is done.
func TestAJudgeHerHostCannotAnswerIsRefusedAndItsClassShut(t *testing.T) {
	copyOf := func(t *testing.T, change func(host string) string) string {
		t.Helper()
		dir := t.TempDir()
		if err := os.CopyFS(dir, os.DirFS(stewardDir)); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(filepath.Join(dir, "host.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "host.yaml"), []byte(change(string(raw))), 0o644); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	shut := func(t *testing.T, l *life, n *airNode) {
		t.Helper()
		if st, text := air(l, "air_set", "driver", map[string]any{"celsius": 22}); st != "refused" || n.made("AirSet") != 0 {
			t.Errorf("its class after it was refused: %s %q, %d calls", st, text, n.made("AirSet"))
		}
	}
	t.Run("an atom she cannot tell", func(t *testing.T) {
		n := newAir()
		l, _ := airLife(t, n)
		c := &carNow{state: carstate.Parked}
		name, err := carworld.Load(l.a.cfg.Core, c.world(), c.logf, filepath.Join("testjudge", "warden", "rules", "build"), "")
		if err == nil || name != "warden" || !strings.Contains(err.Error(), "WARDEN_JUDGE reads '") || !strings.Contains(err.Error(), "which her host cannot tell of the car") {
			t.Fatalf("the warden, whose readings are its own host's: %q %v", name, err)
		}
		shut(t, l, n)
	})
	t.Run("it judges nothing", func(t *testing.T) {
		n := newAir()
		l, _ := airLife(t, n)
		c := &carNow{state: carstate.Parked}
		dir := copyOf(t, func(host string) string { return host[:strings.Index(host, "\njudges:")+1] })
		if _, err := carworld.Load(l.a.cfg.Core, c.world(), c.logf, dir, ""); err == nil || !strings.Contains(err.Error(), "it judges nothing") {
			t.Fatalf("a package that judges nothing: %v", err)
		}
		// no package says that it judges heating; the car's rules do, so the class is shut all the same (part (d))
		if st, text := air(l, "air_set", "driver", map[string]any{"celsius": 22}); st != "refused" || !strings.Contains(text, "is not there") || n.made("AirSet") != 0 {
			t.Errorf("a package that judges nothing, and a class the car's rules say is judged: %s %q", st, text)
		}
	})
	t.Run("not the certified one", func(t *testing.T) {
		n := newAir()
		l, _ := airLife(t, n)
		c := &carNow{state: carstate.Parked}
		if _, err := carworld.Load(l.a.cfg.Core, c.world(), c.logf, stewardDir, strings.Repeat("0", 64)); err == nil {
			t.Fatal("taken at a checksum that is not its own")
		}
		shut(t, l, n)
	})
	t.Run("no built package", func(t *testing.T) {
		n := newAir()
		l, _ := airLife(t, n)
		c := &carNow{state: carstate.Parked}
		if name, err := carworld.Load(l.a.cfg.Core, c.world(), c.logf, t.TempDir(), ""); err == nil || name != "" || !strings.Contains(err.Error(), "no built package") {
			t.Fatalf("an empty folder: %q %v", name, err)
		}
	})
}
