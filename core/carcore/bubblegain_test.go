package carcore

import (
	"math"
	"testing"

	"github.com/nina-ai-dev/fsttm-live/pkg/dialogue"
)

// THE SOUND BUBBLE IS HER VOICE'S GAIN WHERE HER DIALOGUE PLAYS IT (the owner, 2026-12-28: the gain in her settings'
// sound bubble "doesn't work now"; with -audio nothing applied it): at the car's 2 m she is as recorded, each doubling
// 6 dB more (4 m twice as loud), each halving 6 dB less, with a calibration's slope and offset as sound.Carries has them.
// CONTROL (planted by hand, not here): a gain of 1 whatever the bubble fails the 4 m and 1 m checks.
func TestTheSoundBubbleIsHerVoicesGain(t *testing.T) {
	for _, c := range []struct {
		p    dialogue.Prefs
		want float64
	}{
		{dialogue.Prefs{Bubble: 2}, 1},
		{dialogue.Prefs{Bubble: 4}, 2},
		{dialogue.Prefs{Bubble: 1}, 0.5},
		{dialogue.Prefs{Bubble: 0}, 1}, // none set: as recorded
		{dialogue.Prefs{Bubble: 2, BubbleSlope: 6, BubbleOffset: 3}, math.Pow(10, 3.0/20)},
	} {
		if g := bubbleGain(c.p); math.Abs(g-c.want) > 0.02 {
			t.Errorf("bubble %v m (slope %v, offset %v): gain %.3f, want %.3f", c.p.Bubble, c.p.BubbleSlope, c.p.BubbleOffset, g, c.want)
		}
	}
}
