package carcore

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"testing"
	"time"
)

func writeState(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	next := path + ".next"
	if err := os.WriteFile(next, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(next, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, path); err != nil {
		t.Fatal(err)
	}
}

// Held only as ivx-audiod writes it: a plain file, writable by its owner alone, that says held. Anything else is not
// held: not held, gone, no file, words she does not know, a link, a file others may write.
func TestTheArrayHeldOnlyByItsState(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "respeaker.json")
	held := `{"array":"held","at":"/dev/bus/usb/001/003","values":{"AGCONOFF":0,"AGCGAIN":4}}`
	if ok, why := arrayHeld(path); ok || why != "no state" {
		t.Fatalf("no file: %v %q", ok, why)
	}
	writeState(t, path, held, 0o644)
	if ok, _ := arrayHeld(path); !ok {
		t.Fatal("ivx-audiod's held, 0644: not taken")
	}
	for _, c := range []struct {
		text string
		mode os.FileMode
	}{{`{"array":"not held"}`, 0o644}, {`{"array":"gone"}`, 0o644}, {`held`, 0o644}, {held, 0o664}, {held, 0o666}} {
		writeState(t, path, c.text, c.mode)
		if ok, why := arrayHeld(path); ok {
			t.Fatalf("%q %o taken for held (%s)", c.text, c.mode, why)
		}
	}
	writeState(t, path, `{"array":"whatever the file may say, up to 4 KB"}`, 0o644)
	if ok, why := arrayHeld(path); ok || why != "the state not understood" {
		t.Fatalf("words of the file's own in her log: %v %q", ok, why)
	}
	_ = os.Remove(path)
	if err := syscall.Mkfifo(path, 0o644); err != nil {
		t.Fatal(err)
	}
	done := make(chan string, 1)
	go func() { _, why := arrayHeld(path); done <- why }()
	select {
	case why := <-done:
		if why != "the state not a plain file" {
			t.Fatalf("a pipe: %q", why)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a pipe laid there holds her follower")
	}
	_ = os.Remove(path)
	other := filepath.Join(dir, "elsewhere.json")
	writeState(t, other, held, 0o644)
	_ = os.Remove(path)
	if err := os.Symlink(other, path); err != nil {
		t.Fatal(err)
	}
	if ok, why := arrayHeld(path); ok || why != "the state not a plain file" {
		t.Fatalf("a link to a held state: %v %q", ok, why)
	}
}

// While she runs: the shipped levels at once (not held yet), the board's when it holds, the shipped again the moment
// it does not, the board's again; one line at each change, none between.
func TestHerLevelsFollowTheArray(t *testing.T) {
	path := filepath.Join(t.TempDir(), "respeaker.json")
	board, shipped := levels{-43, 0.5}, levels{-38, 12}
	var mu sync.Mutex
	var set []levels
	var lines []map[string]any
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	writeState(t, path, `{"array":"not held"}`, 0o644)
	go func() {
		followArray(ctx, path, board, shipped, 5*time.Millisecond,
			func(f, m float64) { mu.Lock(); set = append(set, levels{f, m}); mu.Unlock() },
			func(kind string, f map[string]any) { mu.Lock(); f["ev"] = kind; lines = append(lines, f); mu.Unlock() })
		close(done)
	}()
	wait := func(n int) {
		t.Helper()
		for i := 0; i < 400; i++ {
			mu.Lock()
			got := len(set)
			mu.Unlock()
			if got >= n {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("not %d changes", n)
	}
	wait(1)
	writeState(t, path, `{"array":"held"}`, 0o644)
	wait(2)
	writeState(t, path, `{"array":"not held","values":{"AGCONOFF":1}}`, 0o644)
	wait(3)
	time.Sleep(50 * time.Millisecond) // the same state, looked at again and again: nothing more
	writeState(t, path, `{"array":"held"}`, 0o644)
	wait(4)
	cancel()
	<-done
	mu.Lock()
	defer mu.Unlock()
	want := []levels{shipped, board, shipped, board}
	if len(set) != len(want) {
		t.Fatalf("levels set %v, want %v", set, want)
	}
	for i := range want {
		if set[i] != want[i] {
			t.Fatalf("levels set %v, want %v", set, want)
		}
	}
	if len(lines) != 4 || lines[1]["which"] != "board" || lines[2]["which"] != "shipped" || lines[2]["why"] != "the array not held" || lines[1]["margin"] != 0.5 {
		t.Fatalf("the lines: %v", lines)
	}
}

// At her start: she waits for held, as long as ivx-audiod takes (its first two looks), not to the bound; with no
// array (no file) she waits the bound and no more, so a car without one is never kept deaf.
func TestHerStartWaitsForTheArrayBounded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "respeaker.json")
	go func() {
		time.Sleep(60 * time.Millisecond)
		writeState(t, path, `{"array":"held"}`, 0o644)
	}()
	t0 := time.Now()
	waitArray(context.Background(), path, 3*time.Second, 10*time.Millisecond)
	if d := time.Since(t0); d < 50*time.Millisecond || d > time.Second {
		t.Fatalf("held after 60 ms: waited %v", d)
	}
	t0 = time.Now()
	waitArray(context.Background(), filepath.Join(t.TempDir(), "none.json"), 150*time.Millisecond, 10*time.Millisecond)
	if d := time.Since(t0); d < 140*time.Millisecond || d > time.Second {
		t.Fatalf("no array: waited %v, want the bound", d)
	}
}

// THROUGH OPEN AND RUN: with -array-state her config keeps the shipped levels (the board's floor and margin are not
// laid into it), and with the state held the board's are set before her dialogue runs. CONTROL: without -array-state
// the flags are in her config at once.
func TestHerLevelsWiredThroughOpenAndRun(t *testing.T) {
	d, err := os.MkdirTemp("/tmp", "ncr") // a socket's path is short
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(d)
	state := filepath.Join(d, "respeaker.json")
	opened := 0
	open := func(ctx context.Context, array string) *Car {
		t.Helper()
		opened++
		sock := filepath.Join(d, fmt.Sprintf("core%d.sock", opened))
		o := Options{Home: keyedHome(t, ""), MicFloor: -43, BargeMargin: 0.5, ArrayState: array, Grpc: "unix:" + sock}
		car, err := Open(ctx, o)
		if err != nil {
			t.Fatal(err)
		}
		return car
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	plain := open(ctx, "")
	if a := plain.D.Cfg.Audio; a.MinLevel != -43 || a.Barge != 0.5 {
		t.Fatalf("without the state, her config: floor %v margin %v", a.MinLevel, a.Barge)
	}
	cancel()

	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	car := open(ctx, state)
	if a := car.D.Cfg.Audio; a.MinLevel != -38 || a.Barge == 0.5 {
		t.Fatalf("with the state, her config: floor %v margin %v (the shipped -38 and 12 wanted)", a.MinLevel, a.Barge)
	}
	writeState(t, state, `{"array":"held","at":"usb 1-1.3","values":{}}`, 0o644)
	var mu sync.Mutex
	var order []string
	set := car.setLevels
	car.setLevels = func(floor, margin float64) {
		mu.Lock()
		order = append(order, fmt.Sprintf("set %v %v", floor, margin))
		mu.Unlock()
		set(floor, margin)
	}
	run := car.runDialogue
	car.runDialogue = func(ctx context.Context) error {
		mu.Lock()
		order = append(order, "run")
		mu.Unlock()
		return run(ctx)
	}
	done := make(chan error, 1)
	go func() { done <- car.Run(ctx) }()
	for until := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		mu.Lock()
		n := len(order)
		mu.Unlock()
		if n >= 2 || time.Now().After(until) {
			break
		}
	}
	cancel()
	<-done
	mu.Lock()
	defer mu.Unlock()
	if len(order) < 2 || order[0] != "set -43 0.5" || order[1] == "set -38 12" {
		t.Fatalf("her levels and her dialogue, in order: %q", order)
	}
	if i := slices.Index(order, "run"); i < 1 {
		t.Fatalf("her dialogue ran before her levels were set: %q", order)
	}
}
