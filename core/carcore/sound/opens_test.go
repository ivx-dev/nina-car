package sound

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// loudPiece, silence: 20 ms of her voice as her dialogue sends it, with sound and without.
func loudPiece() []byte {
	b := make([]byte, voiceRate/50*2)
	for i := range b {
		b[i] = 0x40
	}
	return b
}

func silence() []byte { return make([]byte, voiceRate/50*2) }

// speaks: her dialogue's side of a reply, as it comes to the car: sound for d, a piece every 20 ms; when it ends
// (ends), the half second of silence that ends each reply, and (told) her dialogue's word that this was all. It
// returns when the last sound of it plays, as the car's player has it: a piece at once, behind the lead of its stream.
func (r *run) speaks(d time.Duration, ends, told bool) time.Time {
	r.h.mu.Lock()
	say, over := r.h.sink, r.h.over
	r.h.mu.Unlock()
	var last time.Time
	for range int(d / (20 * time.Millisecond)) {
		say(loudPiece())
		last = time.Now()
		time.Sleep(20 * time.Millisecond)
	}
	if ends {
		for range 25 {
			say(silence())
			time.Sleep(20 * time.Millisecond)
		}
		if told {
			over()
		}
	}
	return last.Add(20*time.Millisecond + lead)
}

// endsAtOnce: the silence that ends a reply and her dialogue's word, with no time between: a dialogue that has
// fallen behind sends what it has.
func (r *run) endsAtOnce() {
	r.h.mu.Lock()
	say, over := r.h.sink, r.h.over
	r.h.mu.Unlock()
	for range 25 {
		say(silence())
	}
	over()
}

func (r *run) hearing() bool { _, sound, _ := r.h.hears(); return sound }

// opens: when her microphone gives her sound again, counted from then (the stand-in microphone is loud all along).
func (r *run) opens(t *testing.T, from time.Time) time.Duration {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		if r.hearing() {
			return time.Since(from)
		}
	}
	t.Fatal("her microphone does not open again")
	return 0
}

func ready(t *testing.T, r *run) {
	t.Helper()
	until(t, "she hears, and her voice has its sink and its word", func() bool {
		mic, sound, v := r.h.hears()
		r.h.mu.Lock()
		defer r.h.mu.Unlock()
		return mic && sound && v != nil && r.h.over != nil
	})
}

func (r *run) rows(kind string) (out []string) {
	for _, l := range strings.Split(r.said(), "\n") {
		if strings.HasPrefix(l, kind+" ") {
			out = append(out, l)
		}
	}
	return out
}

// HER MICROPHONE OPENS A TAIL AFTER THE LAST SOUND OF A COMPLETE REPLY HAS PLAYED (ivx's measurement, 25 December
// 2026: it opened 1.1 to 1.5 s after her last sound, and a person who answered sooner lost the beginning: 'Passenger
// side to 18 degrees please' came as 'Add to 18 degrees please'). Her dialogue says that the reply's last piece has
// come; the half second of silence that ends a reply is not her sound and is not waited for; so: 0.4 s after her
// last sound. Her log's row says what was so. CONTROL: a dialogue that does not say it (an older one): the car has
// to guess the end from a pause, as before: idle and the tail after the last piece, here 1.3 s after her last sound.
func TestHerMicrophoneOpensATailAfterHerLastSound(t *testing.T) {
	r := start(t, nil)
	ready(t, r)
	last := r.speaks(600*time.Millisecond, true, true)
	if r.hearing() {
		t.Fatal("her microphone is open while her reply plays")
	}
	after := r.opens(t, last)
	if after < 350*time.Millisecond || after > 750*time.Millisecond {
		t.Errorf("told that the reply was complete, her microphone opened %v after her last sound; want the tail, %v", after, tail)
	}
	until(t, "her log's row of the reply", func() bool { return len(r.rows("sound_voice")) == 1 })
	var open, player int
	if _, err := fmt.Sscanf(r.rows("sound_voice")[0], `sound_voice {"open_ms":%d,"player_ms":%d,"told":true}`, &open, &player); err != nil {
		t.Fatalf("%s: %v", r.rows("sound_voice")[0], err)
	}
	if open != int(tail.Milliseconds()) || player < 0 || player > 500 {
		t.Errorf("her log: %s; want open_ms %d and a player that ended with what it was given", r.rows("sound_voice")[0], tail.Milliseconds())
	}

	old := start(t, nil)
	ready(t, old)
	last = old.speaks(600*time.Millisecond, true, false)
	if after := old.opens(t, last); after < 1100*time.Millisecond {
		t.Errorf("CONTROL: not told, her microphone opened %v after her last sound; a guess of the end cannot be that soon", after)
	}
	until(t, "her log's row of the reply", func() bool { return len(old.rows("sound_voice")) == 1 })
	if row := old.rows("sound_voice")[0]; !strings.Contains(row, `"told":false`) {
		t.Errorf("CONTROL: her log: %s", row)
	}
}

// The tail is the car's to set (Config.Tail), until it is measured with a real speaker in a cabin. A tail shorter
// than a quarter of a second opens her microphone no sooner than that: her dialogue's word comes after the half
// second of silence that ends a reply, which is sent as sound is, a quarter of a second before it plays.
func TestTheTailIsSet(t *testing.T) {
	r := start(t, func(c *Config) { c.Tail = 800 * time.Millisecond })
	ready(t, r)
	last := r.speaks(400*time.Millisecond, true, true)
	if after := r.opens(t, last); after < 700*time.Millisecond || after > 1100*time.Millisecond {
		t.Errorf("a tail of 800 ms: her microphone opened %v after her last sound", after)
	}
	// not told, the tail is the same one, after the guess of the end: 0.5 s of silence, idle, the tail: 2 s after the
	// last sound came, 1.7 s after it played
	old := start(t, func(c *Config) { c.Tail = 800 * time.Millisecond })
	ready(t, old)
	last = old.speaks(400*time.Millisecond, true, false)
	if after := old.opens(t, last); after < 1600*time.Millisecond {
		t.Errorf("a tail of 800 ms, not told: her microphone opened %v after her last sound", after)
	}
	short := start(t, func(c *Config) { c.Tail = 50 * time.Millisecond })
	ready(t, short)
	last = short.speaks(400*time.Millisecond, true, true)
	if after := short.opens(t, last); after < 150*time.Millisecond || after > 400*time.Millisecond {
		t.Errorf("a tail of 50 ms: her microphone opened %v after her last sound; want it when her dialogue's word came, about 230 ms", after)
	}
}

// A PAUSE INSIDE HER ANSWER DOES NOT OPEN HER MICROPHONE: while her dialogue has not said that the reply is complete,
// a piece may follow, and a noise in the pause would be heard as the person's. Half a second without a piece (longer
// than the tail, shorter than idle): shut all through it. After the pause the player has nothing in hand, and a
// piece plays as it comes, no longer a quarter of a second behind: the reply ends and is told at once, and her
// microphone opens a tail after the last sound as it played then.
func TestAPauseInsideHerAnswerKeepsHerMicrophoneShut(t *testing.T) {
	r := start(t, nil)
	ready(t, r)
	r.speaks(300*time.Millisecond, false, false)
	for end := time.Now().Add(500 * time.Millisecond); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if r.hearing() {
			t.Fatal("her microphone opened in a pause inside her answer")
		}
	}
	last := r.speaks(300*time.Millisecond, false, false).Add(-lead) // no lead left in the player's stream
	r.endsAtOnce()
	if after := r.opens(t, last); after < 350*time.Millisecond || after > 750*time.Millisecond {
		t.Errorf("after the pause the reply ended: her microphone opened %v after her last sound; want the tail", after)
	}
}

// A PIECE AFTER HER DIALOGUE'S WORD: the reply went on (it was paused after its last piece, and plays its rest). The
// word no longer holds: her microphone stays shut while the rest plays and, when its pieces stop, for idle and the
// tail as in any reply that is not complete (0.95 s looked at; with the word still holding it would open a tail after
// the last sound, at 0.67 s). It opens a tail after the word that follows the rest.
func TestAPieceAfterTheWordAndTheReplyIsNotComplete(t *testing.T) {
	r := start(t, nil)
	ready(t, r)
	r.speaks(300*time.Millisecond, true, true)
	began := time.Now()
	r.speaks(300*time.Millisecond, false, false) // more of it
	for end := time.Now().Add(950 * time.Millisecond); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if r.hearing() {
			t.Fatalf("her microphone opened %v into the rest of her reply: the word before it still held", time.Since(began))
		}
	}
	last := r.speaks(200*time.Millisecond, true, true) // a new player by now, with its lead
	if after := r.opens(t, last); after < 350*time.Millisecond || after > 750*time.Millisecond {
		t.Errorf("the rest ended and was told: her microphone opened %v after her last sound", after)
	}
}

// What is silence in her voice: no sample over the mark, either way.
func TestWhatOfHerVoiceIsSilence(t *testing.T) {
	piece := func(v int16) []byte { b := silence(); b[100], b[101] = byte(v), byte(uint16(v)>>8); return b }
	for v, want := range map[int16]bool{0: true, still: true, -still: true, still + 1: false, -still - 1: false, 16448: false, -32768: false} {
		if got := silent(piece(v)); got != want {
			t.Errorf("a piece with one sample of %d: silent %v, want %v", v, got, want)
		}
	}
	if !silent(nil) || !silent([]byte{0x7f}) {
		t.Error("nothing, or half a sample, is no sound")
	}
}

// A PLAYER THAT BEGINS LATE (it waits for her turn): the whole reply and its word are there before a sound of it has
// played. Her microphone does not open before the sound has played and a tail has passed, told or not. (Before, it
// opened 1.1 s after the last piece came, whenever that was played.)
func TestHerMicrophoneWaitsForAPlayerThatBeginsLate(t *testing.T) {
	for _, told := range []bool{true, false} {
		a := serve(t, "None")
		a.slow = 900 * time.Millisecond
		r := start(t, func(c *Config) { c.Focus = a.l.Addr().String() })
		ready(t, r)
		until(t, "registered", func() bool { return a.seen() == "RegisterStream:" })
		r.h.mu.Lock()
		say, over := r.h.sink, r.h.over
		r.h.mu.Unlock()
		for range 10 { // 0.2 s of her voice, at once
			say(loudPiece())
		}
		for range 25 {
			say(silence())
		}
		if told {
			over()
		}
		until(t, "the player has it", func() bool { return r.played() != "" })
		sounded := time.Now().Add(lead + 200*time.Millisecond)
		if after := r.opens(t, sounded); after < 300*time.Millisecond {
			t.Errorf("told %v: her microphone opened %v after the last sound of a late player; want the tail", told, after)
		}
	}
}

// Her dialogue's word after the player has ended (the pieces had stopped for longer than idle): nothing to do, and
// nothing breaks.
func TestTheWordAfterThePlayerHasEnded(t *testing.T) {
	r := start(t, nil)
	ready(t, r)
	last := r.speaks(100*time.Millisecond, false, false)
	after := r.opens(t, last)
	until(t, "the player gone", func() bool { return strings.HasSuffix(r.played(), "end\n") })
	r.h.mu.Lock()
	over := r.h.over
	r.h.mu.Unlock()
	over()
	time.Sleep(100 * time.Millisecond)
	if !r.hearing() {
		t.Errorf("her microphone, open %v after her last sound, is shut again by a word for nothing", after)
	}
}
