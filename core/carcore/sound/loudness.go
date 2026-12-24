package sound

import (
	"encoding/binary"
	"math"
)

// How loud her voice is, by the person's one knob: the sound bubble of Nina Live's settings, the metres her voice
// carries (fsttm-live's prefs bubble, bubble_slope, bubble_offset, and its limits). fsttm-live hands an application's
// own speaker her voice as it was recorded, so the car applies the knob itself. ivx-audiod's levels, the master and a
// lowering, are of her stream and come on top.

// Bubble is where she is as loud as recorded, and where a car starts (car.yaml): 6 dB more are left above it.
const Bubble = 2

// Carries is the gain, in dB over her voice as recorded, with which it carries to the bubble. slope 0: the free
// field's 6 dB for each doubling, as in fsttm-live.
func Carries(bubble, slope, offset float64) float64 {
	if bubble <= 0 {
		return 0
	}
	if slope <= 0 {
		slope = 6
	}
	return offset + slope*math.Log2(bubble) - 6*math.Log2(Bubble)
}

// loudness keeps the gain between her pieces: it moves within one and never jumps (a click), and it goes no higher
// than the piece's peak allows, so that louder than recorded is not distorted.
type loudness struct{ now float64 }

func (l *loudness) apply(pcm []byte, db float64) []byte {
	peak := 1.0
	for i := 0; i+1 < len(pcm); i += 2 {
		peak = math.Max(peak, math.Abs(float64(int16(binary.LittleEndian.Uint16(pcm[i:])))))
	}
	to := math.Pow(10, db/20)
	if to > 1 {
		to = math.Max(1, math.Min(to, 32000/peak))
	}
	from := l.now
	if from == 0 {
		from = to
	}
	from = math.Min(from, math.Max(1, 32000/peak)) // the piece's peak may be its first sample
	if to > from*1.1 {
		to = from * 1.1 // up again slowly, or a loud syllable would pump the next
	}
	l.now = to
	if from == 1 && to == 1 {
		return append([]byte(nil), pcm...)
	}
	out := make([]byte, len(pcm)&^1)
	n := len(out) / 2
	for i := range n {
		g := from + (to-from)*float64(i)/float64(n)
		v := float64(int16(binary.LittleEndian.Uint16(pcm[2*i:]))) * g
		binary.LittleEndian.PutUint16(out[2*i:], uint16(int16(math.Max(-32768, math.Min(32767, v)))))
	}
	return out
}
