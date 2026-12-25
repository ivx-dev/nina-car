package carcore

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
)

// AFTER RUN NOTHING OF HER CORE WRITES A ROW (ivx-controller, 25 December 2026: "Run waits at its end for what it
// started (her beat, the bounding, the car's state, the seats), three seconds at most, a row in her log naming who
// did not end, her log closed after them; nothing changes while she runs"). The fault it ends: a test that starts her
// twice on one home failed in CI with "UNIQUE constraint failed: events.seq": a beat still going of the first start
// wrote a row after the second had read her log's count.
//
// Her real core, started and ended: while she runs her log takes a row; Run has waited for her beat, her log's
// bounding, the car's state, the seats and her turns; after Run her log takes no row (it is closed), and no row says
// that something did not end. Started again on the same home, three times: she starts each time and her
// rows' numbers go on, none twice (her log would refuse the row and she would not start).
func TestAfterRunNothingOfHerCoreWritesARow(t *testing.T) {
	home := startHome(t)
	last := int64(0)
	for i := 0; i < 3; i++ {
		var car *Car
		runningWith(t, Options{Home: home}, func(c *Car) {
			car = c
			e, err := c.Log.Append(c.K.Cfg.Now(), "sys", "while_she_runs", "", "", map[string]any{"start": i}, 1)
			if err != nil {
				t.Fatalf("start %d: a row while she runs: %v", i, err)
			}
			if e.Seq <= last {
				t.Fatalf("start %d: her row's number %d after %d of the start before", i, e.Seq, last)
			}
			last = e.Seq
		})
		for _, part := range []string{"her beat", "her log's bounding", "the car's state", "the seats", "her turns"} {
			if !slices.Contains(car.waited, part) { // each of them writes rows: none may outlive Run
				t.Fatalf("start %d: Run did not wait for %s at its end: %v", i, part, car.waited)
			}
		}
		if _, err := car.Log.Append(car.K.Cfg.Now(), "sys", "after_her_run", "", "", map[string]any{}, 1); err == nil {
			t.Fatalf("start %d: a row was written after Run had ended: her log is not closed", i)
		}
	}
	if r := rows(t, home, "sys", "after_her_run"); len(r) != 0 {
		t.Errorf("rows written after Run: %v", r)
	}
	if r := rows(t, home, "sys", "run_end"); len(r) != 0 {
		t.Errorf("something of hers did not end in %s: %v", RunEndWait, r)
	}
	if r := rows(t, home, "sys", "while_she_runs"); len(r) != 3 {
		t.Errorf("her rows while she ran, three starts: %v", r)
	}
}

// WHAT DOES NOT END IS NAMED, AND SHE ENDS ALL THE SAME: of three things started, one never ends and one ends late
// but in time: Run's end waits no longer than RunEndWait, her log's row names the one that did not end and only that
// one, and her log is closed after it. CONTROL: all ended: no row, no waiting.
func TestWhatDoesNotEndIsNamedAndSheEndsAllTheSame(t *testing.T) {
	was := RunEndWait
	RunEndWait = 400 * time.Millisecond
	defer func() { RunEndWait = was }()
	open := func() (*Car, string) {
		home := startHome(t)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		car, err := Open(ctx, Options{Home: home, Grpc: "unix:" + socket(t)})
		if err != nil {
			t.Fatal(err)
		}
		return car, home
	}
	ended, never, late := make(chan struct{}), make(chan struct{}), make(chan struct{})
	close(ended)
	go func() { time.Sleep(150 * time.Millisecond); close(late) }()
	car, home := open()
	began := time.Now()
	car.end([]runPart{{"ended at once", ended}, {"ends late, in time", late}, {"never ends", never}, {"ended at once too", ended}})
	if took := time.Since(began); took < 350*time.Millisecond || took > 2*time.Second {
		t.Errorf("her end took %s with something that never ends, want about %s", took, RunEndWait)
	}
	r := rows(t, home, "sys", "run_end")
	if len(r) != 1 || !strings.Contains(r[0], `"still_running":["never ends"]`) {
		t.Errorf("her log's row of what did not end: %v", r)
	}
	if _, err := car.Log.Append(1, "sys", "after", "", "", map[string]any{}, 1); err == nil {
		t.Error("her log is open after her end")
	}
	// CONTROL
	car, home = open()
	began = time.Now()
	car.end([]runPart{{"ended at once", ended}, {"ended late, long ago", late}})
	if took := time.Since(began); took > 300*time.Millisecond {
		t.Errorf("CONTROL: all had ended and her end took %s", took)
	}
	if r := rows(t, home, "sys", "run_end"); len(r) != 0 {
		t.Errorf("CONTROL: all had ended and her log says: %v", r)
	}
}
