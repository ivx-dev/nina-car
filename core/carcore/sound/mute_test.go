package sound

import (
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
	"time"
)

// frames: n frames of her microphone, each with one sample of this height (of 32767) and the rest silence.
func frames(m *muted, n int, sample int16) {
	b := make([]byte, frame)
	binary.LittleEndian.PutUint16(b[100:], uint16(sample))
	for i := 0; i < n; i++ {
		m.took(b)
	}
}

// WHAT THE SILENCE HELD, IN NUMBERS (mute.go): each case is the microphone's frames while it was kept silent, in
// order (20 ms each; L: loud, a sample at half of full scale; q: quiet, a sample at one per cent), and the row.
func TestWhatTheSilenceHeld(t *testing.T) {
	type part struct {
		n    int
		loud bool
	}
	L, q := func(n int) part { return part{n, true} }, func(n int) part { return part{n, false} }
	for _, c := range []struct {
		name             string
		parts            []part
		muted, loud, cut int
		peak             float64
		missed           bool // missed_start: a sound began under the silence and was going on when it opened
	}{
		{"quiet all along", []part{q(100)}, 2000, 0, 0, 0.01, false},
		{"a sentence began 300 ms before it opened", []part{q(85), L(15)}, 2000, 300, 300, 0.5, true},
		{"the sound paused 80 ms before it opened: still going on", []part{q(66), L(30), q(4)}, 2000, 600, 680, 0.5, true},
		{"the sound ended 120 ms before it opened: nothing cut", []part{q(64), L(30), q(6)}, 2000, 600, 0, 0.5, false},
		{"a pause of 100 ms inside the sentence does not end it", []part{q(75), L(10), q(5), L(10)}, 2000, 400, 500, 0.5, true},
		{"a pause of 240 ms: the sentence began after it", []part{q(68), L(10), q(12), L(10)}, 2000, 400, 200, 0.5, true},
		{"loud all along: loud_ms counts the last 1.1 s, no more; the cabin's, no beginning", []part{L(200)}, 4000, 1100, 4000, 0.5, false},
		{"loud for longer than is kept (30 s): the cabin's", []part{q(100), L(1600)}, 34000, 1100, 30000, 0.5, false},
		{"it began 29 s before: still found", []part{q(100), L(1450)}, 31000, 1100, 29000, 0.5, true},
		{"her own voice early in a long silence is not in the last 1.1 s", []part{L(100), q(60)}, 3200, 0, 0, 0.01, false},
		{"shorter than 1.1 s, loud when the silence began: no beginning found", []part{L(3), q(2), L(5)}, 200, 160, 200, 0.5, false},
		{"cut for 100 ms: a beginning missed", []part{q(95), L(5)}, 2000, 100, 100, 0.5, true},
		{"cut for 80 ms: under the floor", []part{q(96), L(4)}, 2000, 80, 80, 0.5, false},
		{"it began a second before: found beyond the last 1.1 s", []part{q(50), L(50)}, 2000, 1000, 1000, 0.5, true},
		{"it began less than a pause after the silence did: no beginning found", []part{q(9), L(91)}, 2000, 1100, 1820, 0.5, false},
		{"it began just a pause after the silence did", []part{q(10), L(90)}, 2000, 1100, 1800, 0.5, true},
		{"her voice from the silence's beginning, 100 ms, then a person: one sound with hers, not told apart", []part{L(80), q(5), L(15)}, 2000, 1000, 2000, 0.5, false},
		{"her voice after a pause, 100 ms, then a person: one sound with hers, and it began under the silence", []part{q(20), L(60), q(5), L(15)}, 2000, 1000, 1600, 0.5, true},
		// IVX's nine sentences into a pause of her answer (s-fd30baf8 evidence/first-word-open-400ms.txt, 25 December
		// 2026): her answer of about ten seconds, the person speaking for 1.35 to 2.11 s when her microphone opened,
		// with a short quiet inside the sentence (loud_ms 920 to 1040 of the last 1100)
		{"IVX 6: 1.35 s into a sentence at the opening", []part{q(418), L(40), q(3), L(25)}, 9720, 1040, 1360, 0.5, true},
		{"IVX 16: 2.11 s into a sentence at the opening", []part{q(425), L(60), q(9), L(37)}, 10620, 920, 2120, 0.5, true},
		{"IVX 9 and 12: the sentence ended before the opening", []part{q(380), L(90), q(23)}, 9860, 640, 0, 0.5, false},
	} {
		var m muted
		for _, p := range c.parts {
			if p.loud {
				frames(&m, p.n, 16384)
			} else {
				frames(&m, p.n, 327)
			}
		}
		row, ok := m.opened()
		if !ok || row["muted_ms"] != c.muted || row["loud_ms"] != c.loud || row["cut_ms"] != c.cut || row["peak"] != c.peak {
			t.Errorf("%s: %v (%v), want muted %d, loud %d, cut %d, peak %v", c.name, row, ok, c.muted, c.loud, c.cut, c.peak)
		}
		if said, there := row["missed_start"]; (said == true) != c.missed || there && !c.missed {
			t.Errorf("%s: missed_start %v (there %v), want %v", c.name, said, there, c.missed)
		}
		if row, ok := m.opened(); ok {
			t.Errorf("%s: a second row with nothing kept silent since: %v", c.name, row)
		}
	}
	// a sample just at the mark is not loud, one above it is; the most negative sample is loud and no more than full scale
	var m muted
	frames(&m, 10, loudOver)
	if row, _ := m.opened(); row["loud_ms"] != 0 {
		t.Errorf("a sample at the mark: %v", row)
	}
	frames(&m, 10, loudOver+1)
	if row, _ := m.opened(); row["loud_ms"] != 200 || row["cut_ms"] != 200 {
		t.Errorf("a sample over the mark: %v", row)
	}
	frames(&m, 10, -32768)
	if row, _ := m.opened(); row["loud_ms"] != 200 || row["peak"] != 1.0 {
		t.Errorf("the most negative sample: %v", row)
	}
}

// HER LOG SAYS IT WHEN THE MICROPHONE OPENS AGAIN. The stand-in microphone is loud all the time (as a person who
// talks through her reply and on): after her reply one row sound_mute says that the sound at the opening had gone
// on for the whole of the last 1.1 s. CONTROLS: a silent microphone gives a row with nothing loud and nothing cut;
// with headphones (Duplex) nothing is kept silent and there is no row; before any reply there is none.
func TestHerLogSaysWhatTheSilenceHeld(t *testing.T) {
	rows := func(r *run) (out []string) {
		for _, l := range strings.Split(r.said(), "\n") {
			if strings.HasPrefix(l, "sound_mute ") {
				out = append(out, l)
			}
		}
		return out
	}
	reply := func(r *run) {
		var voice func([]byte)
		until(t, "her microphone on, with frames, and her voice's sink", func() bool {
			mic, _, v := r.h.hears()
			r.h.mu.Lock()
			n := len(r.h.frames)
			r.h.mu.Unlock()
			voice = v
			return mic && n > 0 && v != nil
		})
		if len(rows(r)) != 0 {
			t.Errorf("a row before any reply: %v", rows(r))
		}
		voice(make([]byte, 4800))
	}
	r := start(t, nil)
	reply(r)
	until(t, "the row after her reply", func() bool { return len(rows(r)) == 1 })
	// one piece of her voice: silent for idle + tail (1.1 s) from it, less what the stand-in's frames come late
	var got struct{ Cut, Loud, Muted int }
	row := rows(r)[0]
	if _, err := fmt.Sscanf(row, `sound_mute {"cut_ms":%d,"loud_ms":%d,"muted_ms":%d,`, &got.Cut, &got.Loud, &got.Muted); err != nil {
		t.Fatalf("%s: %v", row, err)
	}
	if got.Muted < 700 || got.Muted > 1100 || got.Cut != got.Muted || got.Loud != got.Muted {
		t.Errorf("a microphone loud all along: %s; want all of the silence (0.7 to 1.1 s) loud and cut", row)
	}
	time.Sleep(300 * time.Millisecond)
	if n := len(rows(r)); n != 1 {
		t.Errorf("%d rows for one reply: %v", n, rows(r))
	}

	quiet := start(t, func(c *Config) {
		c.Record = []string{"sh", "-c", `while :; do head -c 640 /dev/zero; sleep 0.02; done`}
	})
	reply(quiet)
	until(t, "the row after her reply, a silent microphone", func() bool { return len(rows(quiet)) == 1 })
	if row := rows(quiet)[0]; !strings.Contains(row, `"cut_ms":0`) || !strings.Contains(row, `"loud_ms":0`) || !strings.Contains(row, `"peak":0`) {
		t.Errorf("CONTROL: a silent microphone: %s", row)
	}

	duplex := start(t, func(c *Config) { c.Duplex = true })
	reply(duplex)
	time.Sleep(idle + tail + 500*time.Millisecond)
	if n := len(rows(duplex)); n != 0 {
		t.Errorf("CONTROL: with headphones nothing is kept silent, and her log has %v", rows(duplex))
	}
}
