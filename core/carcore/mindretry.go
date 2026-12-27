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
// after mindFirst, the wait doubling to mindMost; and once it is reached her status is read, which clears its
// unreachable (Dialogue.Status: an open session ends whatever failed before). Her status is the engine's snapshot, told
// at least every 100 ms (fsttm-live internal/dialog Engine.Run), so it is read again for mindSettle before a try counts
// as failed. Her log has each change of reach, never the error's text (it may name a server).

// mindFirst, mindMost: the waits between her mind's tries. (Variables for her tests alone.)
var mindFirst, mindMost = 5 * time.Second, 60 * time.Second

// mindSettle: how long her status is given to say a session that opened.
const mindSettle = time.Second

// mindReach: what tryMind needs of her dialogue.
type mindReach struct {
	unreachable func() string                   // her status's unreachable ("": reached)
	connect     func(ctx context.Context) error // her mind dialled again (Dialogue.Mind.Connect)
	log         func(kind string, data map[string]any)
}

// tryMind: until ctx ends, her mind dialled again while she is unreachable for the network.
func tryMind(ctx context.Context, m mindReach) {
	wait, failing := mindFirst, false
	t := time.NewTimer(wait)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		switch why := m.unreachable(); {
		case why == "" || why == noKeyWords: // reached, or only a key mends it: nothing to try
			wait, failing = mindFirst, false
		case m.connect(ctx) == nil && cleared(ctx, m): // reading her status clears it once her session is open
			m.log("mind_reached", map[string]any{"again": true})
			wait, failing = mindFirst, false
		default:
			if !failing {
				m.log("mind_unreached", map[string]any{"again": true, "every_s_most": mindMost.Seconds()})
			}
			failing = true
			if wait = 2 * wait; wait > mindMost {
				wait = mindMost
			}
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
