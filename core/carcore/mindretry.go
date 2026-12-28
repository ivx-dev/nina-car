package carcore

import (
	"context"
	"time"
)

// Her mind tried again (the owner at the bench, 27 December 2026: "now it's connected and have voice, but you have to
// fix this retry"). A Pi's Nina started with no internet: her status said unreachable, and it stayed so after the
// network came, until her core was restarted. Her dialogue dials her mind once at its start (fsttm-live pkg/dialogue
// Run: Mind.Connect), and again only at a turn; but her panel's microphone is off while she is unreachable (nina-qt
// CarBar.qml), so no turn comes, and a stale unreachable also takes away her microphone.
//
// So the car's host tries her mind again by itself, with fsttm-live's public API alone: while her status says she is
// unreachable for the network (not for a missing key: noKeyWords, which only placing a key mends), Mind.Connect again
// after retryWait (netwatch.go: 1 s doubling to 60 s, with jitter), and at once when the network changes (the owner,
// 28 December 2026: "it doesnt see and doesnt retry services"); and once it is reached her status is read, which clears its
// unreachable (Dialogue.Status: an open session ends whatever failed before). Her status is the engine's snapshot, told
// at least every 100 ms (fsttm-live internal/dialog Engine.Run), so it is read again for mindSettle before a try counts
// as failed. Her log has each change of reach, never the error's text (it may name a server).

// mindLook: how often her status is looked at while she is reached, for a failure to come. (A variable for her tests.)
var mindLook = 5 * time.Second

// mindSettle: how long her status is given to say a session that opened.
const mindSettle = time.Second

// mindReach: what tryMind needs of her dialogue.
type mindReach struct {
	unreachable func() string                   // her status's unreachable ("": reached)
	connect     func(ctx context.Context) error // her mind dialled again (Dialogue.Mind.Connect)
	log         func(kind string, data map[string]any)
	changed     <-chan struct{} // the network changed (netWatch.Changed); nil: never told
}

// tryMind: until ctx ends, her mind dialled again while she is unreachable for the network.
func tryMind(ctx context.Context, m mindReach) {
	failures := 0
	t := time.NewTimer(retryFirst)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-m.changed: // the network changed: tried now if she is unreachable, else looked at as on time
			t.Stop()
		}
		switch why := m.unreachable(); {
		case why == "" || why == noKeyWords: // reached, or only a key mends it: nothing to try
			failures = 0
		case m.connect(ctx) == nil && cleared(ctx, m): // reading her status clears it once her session is open
			m.log("mind_reached", map[string]any{"again": true})
			failures = 0
		default:
			if failures == 0 {
				m.log("mind_unreached", map[string]any{"again": true, "every_s_most": retryMost.Seconds()})
			}
			failures++
		}
		wait := mindLook
		if failures > 0 {
			wait = retryWait(failures)
		}
		t.Reset(wait)
	}
}

// cleared: her status says she is reached within mindSettle (each look at it clears it once her session is open).
func cleared(ctx context.Context, m mindReach) bool {
	for end := time.Now().Add(mindSettle); ; {
		if m.unreachable() == "" {
			return true
		}
		if time.Now().After(end) || ctx.Err() != nil {
			return false
		}
		time.Sleep(25 * time.Millisecond)
	}
}
