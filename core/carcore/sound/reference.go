package sound

import (
	"encoding/binary"
	"math"
	"strconv"
)

// Her microphone with the echo reference (the owner at the bench, 27 December 2026: she "is missing the first syllable";
// Nina Live on the same ReSpeaker array hears well). The array gives its processed speech (channel 0, its own echo
// canceller over what it plays) and what it plays (channel 5, the reference). A car source of both (Config.Channels 2,
// Speech 0, Ref 1) lets her microphone be shut only while her own sound is in the reference, and open the moment it is
// gone: not by guessed times after her last piece (idle, tail), which lost the person's first syllable.
//
// Only the speech channel reaches her dialogue (HomeFrame takes mono and no reference: fsttm-live's barge-in on the
// reference is its own capture's, not reachable through its public API). So she is still not interrupted while her
// sound plays; she hears again as soon as it has stopped at the speaker.

const (
	// refFloor: the reference's envelope above this (dBFS) is her sound at the speaker. Silence there is digital zero.
	refFloor = -70.0
	// refFall: how fast the envelope falls, in dB per 20 ms frame (200 dB/s): -30 dBFS is gone in 200 ms, -25 in 240 ms,
	// which spans a pause between words and the cabin's echo, not a pause between sentences
	refFall = 4.0
)

// reference: the envelope of what she plays, as the array's reference channel has it (silence before its first frame).
type reference struct {
	env   float64
	begun bool
}

// heard: her sound is at the speaker, after this frame of the reference (its RMS).
func (r *reference) heard(rms int) bool {
	if !r.begun {
		r.env, r.begun = -120, true
	}
	r.env = math.Max(dbfs(rms), r.env-refFall)
	if r.env < -120 {
		r.env = -120
	}
	return r.env > refFloor
}

func dbfs(rms int) float64 {
	if rms <= 0 {
		return -120
	}
	return 20 * math.Log10(float64(rms)/32768)
}

// split: of n channels of s16le frames, channel speech into mono (len(in)/n bytes) and the RMS of channel ref
// (ref < 0: none, 0).
func split(in, mono []byte, n, speech, ref int) (refRMS int) {
	var sum float64
	frames := len(in) / (2 * n)
	for i := 0; i < frames; i++ {
		at := i * 2 * n
		copy(mono[2*i:2*i+2], in[at+2*speech:at+2*speech+2])
		if ref >= 0 {
			v := float64(int16(binary.LittleEndian.Uint16(in[at+2*ref:])))
			sum += v * v
		}
	}
	if ref < 0 || frames == 0 {
		return 0
	}
	return int(math.Sqrt(sum / float64(frames)))
}

// PipeWireFrom: her microphone from a named PipeWire source of n channels (s16le, 16 kHz, interleaved).
func PipeWireFrom(source string, n int) []string {
	return []string{"pw-record", "--raw", "--rate=16000", "--channels=" + strconv.Itoa(n), "--format=s16", "--latency=20ms",
		"--media-role=Communication", "--target=" + source, "-"}
}

const (
	// bargeMargin: while her sound plays, a frame of speech within this many dB of the reference's envelope is the
	// person's voice over hers (fsttm-live's audio.barge, 12 dB by default: the same rule, before her dialogue)
	bargeMargin = 12.0
	// bargeFloor: and at least this loud (dBFS): the cabin's hum near a quiet reference is nobody's
	bargeFloor = -50.0
	// bargeFall: the barge envelope's fall per frame (fsttm-live's: 40 dB/s)
	bargeFall = 0.8
	// bargeOf, bargeIn: so many of the last bargeOf frames over it, and it is the person (fsttm-live's 8 of 15)
	bargeOf, bargeIn = 15, 8
)

// gate: her microphone by the reference, in her turn only (hers: the times after her voice say it may come back). The
// reference carries all the array plays, music and the phone's sound too: out of her turn it shuts nothing, as on Nina
// Live, where the reference is read only for a barge-in while she speaks (the array's canceller takes the music out of
// the speech channel; "Nina" over the radio is heard). In her turn: her sound not at the speaker, every frame passes. At the speaker: shut,
// unless the person speaks over her (bargeIn of bargeOf frames clearly above her echo); then the frames held since
// that began pass at once (the person's first syllable too), and it stays open until her sound has stopped.
type gate struct {
	played reference
	env    float64
	hist   []bool
	held   [][]byte
	barged bool
}

// frame: what of this speech frame (and those held) reaches her, and whether her microphone is shut for it.
func (g *gate) frame(speech []byte, refRMS int, hers bool) (pass [][]byte, shut bool) {
	if !g.played.begun {
		g.env = -120 // silence before the first frame, as the reference's
	}
	heard := g.played.heard(refRMS)
	if g.env = math.Max(dbfs(refRMS), g.env-bargeFall); g.env < -120 {
		g.env = -120
	}
	if !heard || !hers {
		g.hist, g.held, g.barged = g.hist[:0], nil, false
		return [][]byte{speech}, false
	}
	if g.barged {
		return [][]byte{speech}, false
	}
	g.hist = append(g.hist, dbfs(rmsOf(speech)) >= math.Max(g.env-bargeMargin, bargeFloor))
	g.held = append(g.held, append([]byte(nil), speech...))
	if len(g.hist) > bargeOf {
		g.hist, g.held = g.hist[1:], g.held[1:]
	}
	n := 0
	for _, v := range g.hist {
		if v {
			n++
		}
	}
	if n < bargeIn {
		return nil, true
	}
	g.barged = true
	first := 0 // from the first frame over her echo: what came before it is hers
	for !g.hist[first] {
		first++
	}
	pass, g.held = g.held[first:], nil
	return pass, false
}

// rmsOf: of s16le samples.
func rmsOf(pcm []byte) int {
	var sum float64
	n := len(pcm) / 2
	for i := 0; i < n; i++ {
		v := float64(int16(binary.LittleEndian.Uint16(pcm[2*i:])))
		sum += v * v
	}
	if n == 0 {
		return 0
	}
	return int(math.Sqrt(sum / float64(n)))
}
