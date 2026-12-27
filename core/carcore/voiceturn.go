package carcore

import (
	"context"
	"time"
)

// Her voice's turn on ivx-audiod's port while her own dialogue plays her voice (-audio with -audio-port): the service
// keeps her stream muted until her unit has the turn, and the car's sound package, which asked for it before, is not
// started then (sound.VoiceTurn).

const (
	// voiceLook: how often her status is looked at for it
	voiceLook = 50 * time.Millisecond
	// voiceTail: how long the turn is kept after her last sound, so the music does not come up between her sentences
	voiceTail = 600 * time.Millisecond
)

// voiceWanted: she speaks, or replies with her voice switched on, so its sound is coming: the turn is asked for
// before it, and her first word is not muted. A reply heard paused by a person over her keeps it.
func voiceWanted(speaking, replying, voice bool) bool { return speaking || replying && voice }

// holdVoiceTurn wants the turn from the moment wanted says so, and gives it back tail after it last did, and at the
// end.
func holdVoiceTurn(ctx context.Context, want func(bool), wanted func() bool, every, tail time.Duration) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	on, last := false, time.Time{}
	for {
		switch now := time.Now(); {
		case wanted():
			last = now
			if !on {
				on = true
				want(true)
			}
		case on && now.Sub(last) >= tail:
			on = false
			want(false)
		}
		select {
		case <-ctx.Done():
			if on {
				want(false)
			}
			return
		case <-tick.C:
		}
	}
}
