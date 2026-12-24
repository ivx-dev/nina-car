//go:build grpc

package carcore

// Her mood reaches a view typed (panel.v1's Mood, fsttm-live df4484f; ivx-controller, 25 December 2026: "the typed
// Persona in panel.v1: go"). claudia's finding on her host: with her moods on, the car's Settings page shows and
// works them, and nothing of her mood reached her window: nina-qt's face took the day's look by the date.

import (
	"context"
	"testing"
	"time"

	panelv1 "github.com/nina-ai-dev/fsttm-live/api/panel/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// carWithPanel: her core started with o on a socket, and her panel's client.
func carWithPanel(t *testing.T, o Options) panelv1.PanelClient {
	t.Helper()
	sock := socket(t)
	o.Grpc = "unix:" + sock
	ctx, cancel := context.WithCancel(context.Background())
	car, err := Open(ctx, o)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- car.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("her core did not end in 10 s")
		}
	})
	cc, err := grpc.NewClient("unix:"+sock, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cc.Close() })
	return *panelv1.NewPanelClient(cc)
}

// WITH HER MOODS ON, a view that opens reads the mood she is in and its look in her state, typed; a look pinned in
// her settings comes as a typed event, and a view that opens after it reads the pinned one. CONTROL: as a car ships
// (no temperament) her state has no mood, and a view keeps its own look.
func TestHerMoodReachesAViewTyped(t *testing.T) {
	look := map[string]string{"brisk": "chalk", "still": "slate"}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	c := carWithPanel(t, Options{Home: startHome(t), Temperament: temperamentFile(t, madeUpTemperament)})
	var first *panelv1.Mood
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end) && first == nil; time.Sleep(100 * time.Millisecond) {
		if st, err := c.GetState(ctx, grpc.WaitForReady(true)); err == nil {
			first = st.GetFacts().GetMood()
		}
	}
	if first == nil || look[first.GetMood()] == "" || first.GetArtwork() != look[first.GetMood()] || first.GetPinned() != "" {
		t.Fatalf("her state's mood for a view that opens: %v, want one of the file's two with its look, none pinned", first)
	}
	if _, err := time.Parse(time.RFC3339, first.GetSince()); err != nil {
		t.Errorf("since when she is in it: %q: %v", first.GetSince(), err)
	}
	other := "brisk"
	if first.GetMood() == "brisk" {
		other = "still"
	}
	evs, err := c.Stream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// her status first: it says the stream is taken (a look pinned before that could be told before this stream is)
	if e, err := evs.Recv(); err != nil || e.GetStatus() == nil {
		t.Fatalf("her stream's first event: %v %v, want her status", e, err)
	}
	if _, err := c.Do(ctx, &panelv1.Action{Action: "look", Arg: look[other]}); err != nil {
		t.Fatalf("her look pinned: %v", err)
	}
	for {
		e, err := evs.Recv()
		if err != nil {
			t.Fatalf("no typed event of the pinned look %s: %v", look[other], err)
		}
		if m := e.GetMood(); m != nil {
			if m.GetArtwork() != look[other] || m.GetMood() != other || m.GetPinned() != other {
				t.Fatalf("the typed event after the look was pinned: %v, want %s in %s, pinned", m, other, look[other])
			}
			break
		}
	}
	st, err := c.GetState(ctx)
	if m := st.GetFacts().GetMood(); err != nil || m.GetArtwork() != look[other] || m.GetPinned() != other {
		t.Errorf("her state's mood for a view that opens after it: %v %v", m, err)
	}

	// CONTROL: a car as it ships
	plain := carWithPanel(t, Options{Home: startHome(t)})
	time.Sleep(3 * time.Second) // her core tells its facts a moment after its start
	if st, err := plain.GetState(ctx, grpc.WaitForReady(true)); err != nil || st.GetFacts().GetMood() != nil {
		t.Errorf("CONTROL: a car with no temperament: %v %v, want no mood", st.GetFacts().GetMood(), err)
	}
}
