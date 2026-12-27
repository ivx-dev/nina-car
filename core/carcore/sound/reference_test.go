package sound

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// sine: a 20 ms frame of a 300 Hz sine at dB (dBFS RMS); dB <= -120: silence.
func sine(dB float64, phase int) []byte {
	out := make([]byte, frame)
	if dB <= -120 {
		return out
	}
	amp := 32768 * math.Pow(10, dB/20) * math.Sqrt2
	for i := 0; i < frame/2; i++ {
		v := amp * math.Sin(2*math.Pi*300*float64(phase+i)/micRate)
		binary.LittleEndian.PutUint16(out[2*i:], uint16(int16(v)))
	}
	return out
}

// stereo: two mono frames interleaved, speech first and the reference second.
func stereo(speech, ref []byte) []byte {
	out := make([]byte, 2*len(speech))
	for i := 0; i < len(speech)/2; i++ {
		copy(out[4*i:], speech[2*i:2*i+2])
		copy(out[4*i+2:], ref[2*i:2*i+2])
	}
	return out
}

func TestSplitKeepsTheSpeechAndMeasuresTheReference(t *testing.T) {
	speech, ref := sine(-20, 0), sine(-30, 7)
	mono := make([]byte, frame)
	r := split(stereo(speech, ref), mono, 2, 0, 1)
	if !bytes.Equal(mono, speech) {
		t.Fatal("the speech channel is not what she hears")
	}
	if d := dbfs(r); math.Abs(d+30) > 0.5 {
		t.Fatalf("the reference measured at %.1f dBFS, want -30", d)
	}
	if r := split(stereo(speech, ref), mono, 2, 1, 0); !bytes.Equal(mono, ref) || math.Abs(dbfs(r)+20) > 0.5 { // CONTROL: the other way round
		t.Fatalf("CONTROL: speech 1, ref 0: the channels are not swapped (ref %.1f dBFS)", dbfs(r))
	}
	if r := split(stereo(speech, ref), mono, 2, 0, -1); r != 0 {
		t.Fatalf("no reference, and one is measured: %d", r)
	}
}

// Her own sound in the reference shuts her microphone, and her echo in the speech channel (30 dB under it, as the
// array's canceller leaves it) never passes; the moment her sound is gone it opens: within 240 ms, not after the guessed
// idle and tail (1.1 s). CONTROL: no sound of hers, every frame passes.
func TestTheReferenceShutsHerMicrophoneOnlyWhileHerSoundPlays(t *testing.T) {
	var g gate
	for i := 0; i < 5; i++ {
		if pass, shut := g.frame(sine(-60, i), 0, true); shut || len(pass) != 1 {
			t.Fatalf("CONTROL: no sound of hers, frame %d: shut %v", i, shut)
		}
	}
	for i := 0; i < 100; i++ { // two seconds of her voice and its echo
		if pass, shut := g.frame(sine(-55, i*320), rmsOf(sine(-25, i*320)), true); !shut || len(pass) != 0 {
			t.Fatalf("her echo passed at frame %d", i)
		}
	}
	opened := -1
	for i := 0; i < 60 && opened < 0; i++ { // her sound stops
		if _, shut := g.frame(sine(-120, 0), 0, true); !shut {
			opened = i
		}
	}
	if opened < 0 || opened > 12 { // -25 dBFS falls to -70 at 4 dB a frame: 12 frames
		t.Fatalf("her microphone opened %d frames after her sound stopped, want at most 12 (240 ms)", opened)
	}
}

// A person who speaks over her (her sound at -25 dBFS in the reference, the person's voice at -30 in the speech channel,
// within 12 dB of it): after 8 of 15 frames it passes, with the frames held since it began, so nothing of the first
// syllable is lost; it stays open while her sound goes on. CONTROL: a voice 20 dB under her echo never passes.
func TestAPersonWhoSpeaksOverHerIsHeardFromTheFirstSyllable(t *testing.T) {
	var g gate
	for i := 0; i < 20; i++ {
		g.frame(sine(-60, i*320), rmsOf(sine(-25, i*320)), true)
	}
	var got [][]byte
	opened := -1
	for i := 0; i < 30; i++ {
		f := sine(-30, i*320)
		f[0] = byte(i) // each of the person's frames known by its first byte
		pass, shut := g.frame(f, rmsOf(sine(-25, i*320)), true)
		if !shut && opened < 0 {
			opened = i
		}
		got = append(got, pass...)
	}
	if opened != bargeIn-1 {
		t.Fatalf("the person's voice passed at frame %d, want %d (8 of 15)", opened, bargeIn-1)
	}
	if len(got) != 30 || got[0][0] != 0 || got[29][0] != 29 {
		t.Fatalf("%d of the person's 30 frames reached her (first %d): the first syllable was lost", len(got), got[0][0])
	}
	var h gate // CONTROL
	for i := 0; i < 100; i++ {
		if pass, shut := h.frame(sine(-65, i*320), rmsOf(sine(-25, i*320)), true); !shut || len(pass) != 0 {
			t.Fatalf("CONTROL: a voice 40 dB under her sound passed at frame %d", i)
		}
	}
}

// The car's recorder with the array's two channels: her echo while she speaks reaches her as silence, the person who
// answers at once after her is heard whole, and the times after her voice do not shut it (they are for a car with no
// reference). CONTROL: the same sound as one channel, shut by the times, loses the person's beginning.
func TestTheCarHearsTheArraysTwoChannels(t *testing.T) {
	var two, one bytes.Buffer
	n := 0
	add := func(frames int, speechDB, refDB float64, mark byte) {
		for i := 0; i < frames; i++ {
			s, r := sine(speechDB, n*320), sine(refDB, n*320)
			if mark != 0 {
				s[0], s[1] = mark, byte(i)
			}
			two.Write(stereo(s, r))
			one.Write(s)
			n++
		}
	}
	add(100, -55, -25, 0)  // two seconds of her voice and its echo
	add(12, -120, -120, 0) // 240 ms: she is done
	add(50, -30, -120, 7)  // the person answers: one second, each frame marked
	add(50, -120, -120, 0)
	dir := t.TempDir()
	twoPath, onePath := filepath.Join(dir, "two"), filepath.Join(dir, "one")
	os.WriteFile(twoPath, two.Bytes(), 0o600)
	os.WriteFile(onePath, one.Bytes(), 0o600)
	heardOf := func(r *run) (marked, loud int) {
		r.h.mu.Lock()
		defer r.h.mu.Unlock()
		for _, f := range r.h.frames {
			if f[0] == 7 && f[1] < 50 {
				marked++
			} else if !bytes.Equal(f, make([]byte, frame)) { // shut, she is given exact silence: anything else is her echo
				loud++
			}
		}
		return
	}
	r := start(t, func(c *Config) {
		c.Record, c.Channels, c.Speech, c.Ref = []string{"sh", "-c", "sleep 0.3; exec cat \"$0\"", twoPath}, 2, 0, 1
	})
	r.s.quiet.Store(1 << 62) // the times say shut for ever: in her turn the reference opens it
	until(t, "the person's second heard", func() bool { m, _ := heardOf(r); return m >= 50 })
	if m, loud := heardOf(r); m != 50 || loud != 0 {
		t.Fatalf("two channels: %d of the person's 50 frames, %d frames of her echo", m, loud)
	}
	c := start(t, func(c *Config) { c.Record = []string{"sh", "-c", "sleep 0.3; exec cat \"$0\"", onePath} }) // CONTROL
	c.s.quiet.Store(1 << 62)
	until(t, "the mono recording read", func() bool { c.h.mu.Lock(); defer c.h.mu.Unlock(); return len(c.h.frames) >= 212 })
	if m, _ := heardOf(c); m != 0 {
		t.Fatalf("CONTROL: one channel shut by the times, and %d of the person's frames passed", m)
	}
}

// Music in the reference out of her turn (the radio at -20 dBFS, the array's canceller leaving it at -60 in the speech
// channel) and the person saying "Nina" quietly over it (-40, 20 dB under the music): every frame reaches her, as
// with no reference. CONTROL: the same in her turn: shut, the voice too far under what plays to be a barge-in.
func TestMusicOutOfHerTurnShutsNothing(t *testing.T) {
	var g, h gate
	for i := 0; i < 100; i++ {
		db := -60.0
		if i >= 40 && i < 70 {
			db = -40
		}
		f, r := sine(db, i*320), rmsOf(sine(-20, i*320))
		if pass, shut := g.frame(f, r, false); shut || len(pass) != 1 || !bytes.Equal(pass[0], f) {
			t.Fatalf("music out of her turn shut her microphone at frame %d", i)
		}
		if pass, shut := h.frame(f, r, true); !shut || len(pass) != 0 {
			t.Fatalf("CONTROL: in her turn, under music 20 dB louder, frame %d passed", i)
		}
	}
}

// The car's recorder: music in the reference, her turn long over (the times say open): the person's quiet words reach
// her whole. CONTROL: the times say shut (her turn), and they do not.
func TestTheCarHearsOverMusicOutOfHerTurn(t *testing.T) {
	var two bytes.Buffer
	for i := 0; i < 100; i++ {
		db := -60.0
		if i >= 40 && i < 70 {
			db = -40
		}
		s := sine(db, i*320)
		if db == -40 {
			s[0], s[1] = 7, byte(i-40)
		}
		two.Write(stereo(s, sine(-20, i*320)))
	}
	path := filepath.Join(t.TempDir(), "two")
	os.WriteFile(path, two.Bytes(), 0o600)
	marked := func(r *run) (n int) {
		r.h.mu.Lock()
		defer r.h.mu.Unlock()
		for _, f := range r.h.frames {
			if f[0] == 7 && f[1] < 30 {
				n++
			}
		}
		return
	}
	for _, hers := range []bool{false, true} {
		r := start(t, func(c *Config) {
			c.Record, c.Channels, c.Speech, c.Ref = []string{"sh", "-c", "sleep 0.3; exec cat \"$0\"", path}, 2, 0, 1
		})
		if hers {
			r.s.quiet.Store(1 << 62)
		}
		until(t, "the recording read", func() bool { r.h.mu.Lock(); defer r.h.mu.Unlock(); return len(r.h.frames) >= 100 })
		if got := marked(r); !hers && got != 30 {
			t.Fatalf("out of her turn %d of the person's 30 frames over music reached her", got)
		} else if hers && got != 0 {
			t.Fatalf("CONTROL: in her turn %d of the person's frames under music passed", got)
		}
	}
}

func TestPipeWireFromNamesItsSourceAndChannels(t *testing.T) {
	args := PipeWireFrom("ivx_respeaker_speech_ref", 2)
	want := map[string]bool{"--channels=2": false, "--target=ivx_respeaker_speech_ref": false, "--rate=16000": false, "--format=s16": false}
	for _, a := range args {
		if _, ok := want[a]; ok {
			want[a] = true
		}
	}
	for a, seen := range want {
		if !seen {
			t.Fatalf("%v lacks %s", args, a)
		}
	}
}
