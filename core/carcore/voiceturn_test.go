package carcore

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestHerVoiceWantsTheTurnBeforeItsSound(t *testing.T) {
	for _, c := range []struct {
		speaking, replying, voice, want bool
	}{
		{false, false, true, false},
		{false, true, true, true},   // replying, her voice on: its sound is coming
		{false, true, false, false}, // replying in writing alone: no sound comes
		{true, false, false, true},  // a narration or the end of a reply that sounds
		{true, true, true, true},
	} {
		if got := voiceWanted(c.speaking, c.replying, c.voice); got != c.want {
			t.Errorf("speaking %v replying %v voice %v: %v", c.speaking, c.replying, c.voice, got)
		}
	}
}

func TestHerVoiceTurnIsHeldThroughAPauseAndGivenBackAfter(t *testing.T) {
	var (
		mu  sync.Mutex
		got []string
		now atomic.Bool
	)
	want := func(on bool) {
		mu.Lock()
		defer mu.Unlock()
		if on {
			got = append(got, "want")
		} else {
			got = append(got, "back")
		}
	}
	seen := func() string { mu.Lock(); defer mu.Unlock(); return strings.Join(got, " ") }
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { holdVoiceTurn(ctx, want, now.Load, 5*time.Millisecond, 100*time.Millisecond); close(done) }()
	time.Sleep(30 * time.Millisecond)
	if s := seen(); s != "" {
		t.Fatal("before she spoke:", s)
	}
	now.Store(true)
	time.Sleep(30 * time.Millisecond)
	now.Store(false) // a pause between her sentences, shorter than the tail
	time.Sleep(40 * time.Millisecond)
	now.Store(true)
	time.Sleep(30 * time.Millisecond)
	if s := seen(); s != "want" {
		t.Fatal("through the pause:", s)
	}
	now.Store(false)
	time.Sleep(200 * time.Millisecond)
	if s := seen(); s != "want back" {
		t.Fatal("after her last sound:", s)
	}
	now.Store(true)
	time.Sleep(30 * time.Millisecond)
	cancel()
	<-done
	if s := seen(); s != "want back want back" {
		t.Fatal("at the end:", s)
	}
}
