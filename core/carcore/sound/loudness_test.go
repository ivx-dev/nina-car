package sound

import (
	"encoding/binary"
	"math"
	"testing"
)

func tone(peak float64) []byte { // 20 ms
	b := make([]byte, 960)
	for i := range 480 {
		binary.LittleEndian.PutUint16(b[2*i:], uint16(int16(peak*math.Sin(float64(i)/7))))
	}
	return b
}

func loudest(b []byte) (peak float64) {
	for i := 0; i+1 < len(b); i += 2 {
		peak = math.Max(peak, math.Abs(float64(int16(binary.LittleEndian.Uint16(b[i:])))))
	}
	return
}

func TestTheBubbleIsHowFarHerVoiceCarries(t *testing.T) {
	for _, c := range []struct{ bubble, slope, offset, want float64 }{
		{0, 0, 0, 0}, {Bubble, 0, 0, 0}, {1, 0, 0, -6}, {0.5, 6, 0, -12}, {4, 6, 0, 6}, {1, 4, 3, -3}, {2, 4, 3, 1},
	} {
		if got := Carries(c.bubble, c.slope, c.offset); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%+v: %v dB", c, got)
		}
	}
}

func TestHerVoiceIsBroughtToItsLevelWithoutAJumpOrDistortion(t *testing.T) {
	var l loudness
	play := func(peak, db float64) float64 {
		var got float64
		for range 30 {
			got = loudest(l.apply(tone(peak), db))
		}
		return got
	}
	near := func(what string, got, want float64) {
		if math.Abs(got-want) > want*0.02 {
			t.Errorf("%s: peak %.0f, want %.0f", what, got, want)
		}
	}
	near("as recorded", play(8000, 0), 8000)
	near("half", play(8000, -6.0206), 4000)
	near("double", play(8000, 6.0206), 16000)
	if got := loudest(l.apply(tone(30000), 6.0206)); got > 32100 { // a loud syllable, at once
		t.Errorf("distorted: %.0f", got)
	}
	if got := loudest(l.apply(tone(8000), 6.0206)); got > 8000*32000/30000*1.15 {
		t.Errorf("it pumps: %.0f", got)
	}
	quiet := tone(8000)
	was := l.apply(quiet, 6)
	now := l.apply(quiet, -12)
	if a, b := int16(binary.LittleEndian.Uint16(was[20:])), int16(binary.LittleEndian.Uint16(now[20:])); math.Abs(float64(a-b)) > 0.1*math.Abs(float64(a)) {
		t.Errorf("a jump: %d then %d", a, b)
	}
}
