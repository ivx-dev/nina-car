//go:build grpc

package carcore

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	nlog "github.com/nina-ai-dev/nina-core/log"
)

// boundCar: a car's core on home with the log's options given, running; → the car and what ends it and waits for it.
func boundCar(t *testing.T, home string, o Options, before func(*Car)) (*Car, func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	o.Home, o.Grpc = home, "unix:"+socket(t)
	car, err := Open(ctx, o)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if before != nil {
		before(car)
	}
	done := make(chan error, 1)
	go func() { done <- car.Run(ctx) }()
	return car, func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("her core did not end in 10 s")
		}
	}
}

// inLog: how many rows of a stream and a kind her log has, and their data.
func inLog(car *Car, stream, kind string) (rows []map[string]any) {
	car.Log.Read(context.Background(), 0, func(e nlog.Event) error {
		if e.Kind == kind {
			var d map[string]any
			json.Unmarshal(e.Data, &d)
			rows = append(rows, d)
		}
		return nil
	}, stream)
	return rows
}

// old: five rows of forty days ago in a stream, and one of now of the same kind (the newest of a kind is always kept:
// without it one of the five would stay).
func old(car *Car, stream, kind string) {
	now := car.K.Cfg.Now()
	for i := 0; i < 5; i++ {
		car.Log.Append(now-40*24*3600, stream, kind, "", "", map[string]any{}, 1)
	}
	car.Log.Append(now, stream, kind, "", "", map[string]any{}, 1)
}

func waitRows(t *testing.T, what string, n int, rows func() []map[string]any) []map[string]any {
	t.Helper()
	for i := 0; i < 100; i++ {
		if got := rows(); len(got) >= n {
			return got
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("%s: %d in 5 s, want %d", what, len(rows()), n)
	return nil
}

// HER CAR'S CORE BOUNDS HER LOG AT HER START AND FROM THEN ON, with the car's numbers when none are given (thirty
// days): rows of forty days ago in her history (tick) are gone when she runs, and her log says so (sys/log_bound: how
// many, with what numbers); the same rows in her state (settings) are all there. Old rows that come later go at the
// next round (a test's is 300 ms; a car's is a day). And started again on the same home, she bounds again.
func TestHerCarsCoreBoundsHerLogAtHerStartAndFromThenOn(t *testing.T) {
	home := startHome(t)
	car, end := boundCar(t, home, Options{LogBoundEvery: 300 * time.Millisecond}, func(car *Car) {
		car.Log.Append(car.K.Cfg.Now(), "tick", "her-first", "", "", map[string]any{}, 1) // her log's first row is always kept
		old(car, "tick", "an-old-one")
		old(car, "settings", "set")
	})
	said := waitRows(t, "her log's rows log_bound", 1, func() []map[string]any { return inLog(car, "sys", "log_bound") })
	if said[0]["deleted"] != 5.0 || said[0]["older_than_h"] != 720.0 || said[0]["most"] != 200000.0 || said[0]["error"] != nil {
		t.Errorf("her first bound says %v; want 5 deleted, older than 720 h, at most 200000 rows, no error", said[0])
	}
	if n := len(inLog(car, "tick", "an-old-one")); n != 1 {
		t.Errorf("%d rows of her history's old kind left, want the one of now", n)
	}
	if n := len(inLog(car, "settings", "set")); n != 6 {
		t.Errorf("%d rows of her settings left of 6: her state was bounded", n)
	}
	old(car, "tick", "another-old-one") // old rows that come while she runs
	waitRows(t, "a later round that deleted", 1, func() (out []map[string]any) {
		for _, r := range inLog(car, "sys", "log_bound")[1:] {
			if r["deleted"] == 5.0 {
				out = append(out, r)
			}
		}
		return out
	})
	rounds := len(inLog(car, "sys", "log_bound"))
	end()

	car, end = boundCar(t, home, Options{LogBoundEvery: time.Hour}, func(car *Car) { old(car, "gate", "an-old-one") })
	defer end()
	again := waitRows(t, "her log's rows log_bound after a start on the same home", rounds+1, func() []map[string]any { return inLog(car, "sys", "log_bound") })
	if last := again[len(again)-1]; last["deleted"] != 5.0 {
		t.Errorf("started again, her bound says %v; want 5 deleted", last)
	}
	if n := len(inLog(car, "settings", "set")); n != 6 {
		t.Errorf("%d rows of her settings left of 6 after the second start", n)
	}
}

// THE NUMBERS ARE HER OPTIONS'. By number alone (no bound by age, three rows): of twenty rows of now in her history
// the newest stay, and no more than three. CONTROL: both bounds off: nothing goes and her log says nothing of a bound.
func TestHerLogsBoundTakesTheNumbersOfTheCarsOptions(t *testing.T) {
	twenty := func(car *Car) {
		for i := 0; i < 20; i++ {
			car.Log.Append(car.K.Cfg.Now(), "tick", "of-now", "", "", map[string]any{"i": i}, 1)
		}
		old(car, "tick", "an-old-one")
	}
	car, end := boundCar(t, startHome(t), Options{LogAge: -1, LogRows: 3}, twenty)
	said := waitRows(t, "her log's rows log_bound", 1, func() []map[string]any { return inLog(car, "sys", "log_bound") })
	left := inLog(car, "tick", "of-now")
	if said[0]["most"] != 3.0 || said[0]["older_than_h"] != 0.0 || len(left) < 1 || len(left) > 3 || left[len(left)-1]["i"] != 19.0 {
		t.Errorf("by number alone: her bound says %v, %d of the twenty left (%v); want at most 3, the newest among them", said[0], len(left), left)
	}
	end()

	car, end = boundCar(t, startHome(t), Options{LogAge: -1, LogRows: -1}, twenty)
	defer end()
	time.Sleep(time.Second)
	if n, old, said := len(inLog(car, "tick", "of-now")), len(inLog(car, "tick", "an-old-one")), inLog(car, "sys", "log_bound"); n != 20 || old != 6 || len(said) != 0 {
		t.Errorf("CONTROL, both bounds off: %d of the twenty, %d of the six old ones, her log says %v", n, old, said)
	}
}
