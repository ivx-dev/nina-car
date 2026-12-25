package sound

import (
	"encoding/binary"
	"time"
)

// What her microphone had while it was kept silent for her (she spoke, or had just spoken): numbers for her log,
// nothing of the sound. A person who answers her at once speaks into that silence, and the beginning of what they
// say never reaches her (IVX, "the first word lost", 24 December 2026: the way up to her capture loses nothing,
// s-fd30baf8 evidence/first-word-path.txt; what is left is this silence and her wake). The row sound_mute, written
// when the microphone opens again, says for that reply:
//
//	muted_ms  how long the microphone was kept silent
//	loud_ms   how much of the last second or so of it (idle + tail: after the last piece of her voice came) was loud
//	cut_ms    how long the sound that was still going on when it opened had gone on already, as far back as the
//	          silence is kept (kept: 30 s): the beginning of a sentence that fell under the silence (0: it was quiet
//	          when it opened)
//	peak      the loudest sample of that last second, of full scale
//	missed_start  true, and only then there: a sound BEGAN under the silence and was still going on when the
//	          microphone opened: cut_ms at least 100 (beganOver), and its beginning found inside the silence (a
//	          pause before it). Then her dialogue is told (Her.HomeMissedStart): if it is a person speaking, their
//	          turn lacks its beginning. A sound that was there from the silence's own beginning, or all through
//	          what is kept of it, is the cabin's (the road, music), not a sentence's beginning: not said.
//
// The walk back goes over the whole silence and not its last second: a person who speaks into a pause of her answer
// has spoken for a second and a half and more when her microphone opens (IVX, 25 December 2026, nine of eighteen
// sentences: s-fd30baf8 evidence/first-word-open-400ms.txt; a look over 1.1 s took each of them for the cabin).
//
// What a level cannot tell: speech from another sound with pauses (speech on the radio that goes on at the opening is
// said too; music without pauses is not), and, where her microphone hears her own voice, a person who begins less
// than a pause (200 ms) after her last sound from her voice itself: then the sound is one with hers, and it is said
// only if her own voice had a pause before.
//
// Loud is a frame with a sample over 2 per cent of full scale (loudOver). Where her microphone hears her own voice (a car's
// speakers, no headphones) her last words are loud too: there loud_ms counts them, and cut_ms is an upper bound
// if her voice ran into the person's without a pause. With private sound it is the person's alone.
const (
	loudOver  = 655                    // of 32767 (2 per cent of full scale): a frame with a sample over it is loud
	pause     = 200 * time.Millisecond // a quiet this long ends a sound
	stillOn   = 100 * time.Millisecond // loud this shortly before the opening: it was still going on
	beganOver = 100 * time.Millisecond // a sound cut for at least this long is a beginning missed (missed_start)
	frameTime = 20 * time.Millisecond  // one frame of her microphone (frame bytes)
	lastOnes  = int((idle + tail) / frameTime)
	kept      = int(30 * time.Second / frameTime) // how much of the silence is kept to find a sound's beginning in
)

type muted struct {
	frames int
	last   [kept]int16 // each of the last frames' loudest sample; the newest at frames-1
}

// took: a frame of the microphone that she did not get.
func (m *muted) took(pcm []byte) {
	peak := 0
	for i := 0; i+1 < len(pcm); i += 2 {
		v := int(int16(binary.LittleEndian.Uint16(pcm[i:])))
		if v < 0 {
			v = -v
		}
		if v > peak {
			peak = v
		}
	}
	if peak > 32767 {
		peak = 32767
	}
	m.last[m.frames%kept] = int16(peak)
	m.frames++
}

// opened: the microphone is hers again: what the silence held, and the count begins anew. ok is false when nothing
// was kept silent.
func (m *muted) opened() (row map[string]any, ok bool) {
	if m.frames == 0 {
		return nil, false
	}
	n := min(m.frames, kept)
	over := int16(loudOver)
	loud, peak := 0, int16(0)
	cut, quiet, on := 0, 0, false // walking back from the newest frame
	walking, began := true, false // began: the walk came to the pause before the sound that was going on
	for back := 0; back < n && (walking || back < lastOnes); back++ {
		p := m.last[(m.frames-1-back)%kept]
		if back < lastOnes { // the numbers of the last second or so
			if p > peak {
				peak = p
			}
			if p > over {
				loud++
			}
		}
		if !walking {
			continue
		}
		switch {
		case p > over:
			on, quiet, cut = true, 0, back+1
		case !on && time.Duration(back+1)*frameTime >= stillOn:
			walking = false // it was quiet when the microphone opened
		case on && time.Duration(quiet+1)*frameTime >= pause:
			walking, began = false, true // the sound that was going on began after this pause
		default:
			quiet++
		}
	}
	row = map[string]any{
		"muted_ms": m.frames * int(frameTime/time.Millisecond),
		"loud_ms":  loud * int(frameTime/time.Millisecond),
		"cut_ms":   cut * int(frameTime/time.Millisecond),
		"peak":     float64(int(float64(peak)/32767*100+0.5)) / 100,
	}
	if began && time.Duration(cut)*frameTime >= beganOver {
		row["missed_start"] = true
	}
	*m = muted{}
	return row, true
}
