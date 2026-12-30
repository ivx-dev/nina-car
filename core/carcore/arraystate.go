package carcore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
	"time"

	"github.com/nina-ai-dev/fsttm-live/pkg/dialogue"
)

// The board's levels hold only while its microphone array is set as they assume. ivx-audiod sets the ReSpeaker's
// values (its own gain off) and says so in a state file (Options.ArrayState, /run/ivx/respeaker.json):
// {"array":"held",...}, "not held" or "gone". The board's floor and barge-in margin (-mic-floor, -barge-margin) are
// hers only while it says held; anything else (not held, gone, no file, a file that is not plainly ivx-audiod's) is the
// shipped ones: with the array's gain on, the board's levels make her echo the person's (pi4-nuc-5, 30 December
// 2026: 8 pauses and 5 cuts in one answer).

// levels: a floor (dBFS) and a barge-in margin (dB of the reference; 0 none), as fsttm-live's SetLevels takes them.
type levels struct{ floor, margin float64 }

// arrayHeld: whether the state file says held, and if not, why (in words of its own, never the file's). Opened first
// (not through a link, without waiting on a pipe), then the opened file judged: a plain file that no one but its owner
// may write, of at most 4 KiB.
func arrayHeld(path string) (bool, string) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	switch {
	case errors.Is(err, syscall.ENOENT):
		return false, "no state"
	case errors.Is(err, syscall.ELOOP):
		return false, "the state not a plain file"
	case err != nil:
		return false, "the state unreadable"
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	fi, err := f.Stat()
	switch {
	case err != nil:
		return false, "the state unreadable"
	case !fi.Mode().IsRegular():
		return false, "the state not a plain file"
	case fi.Mode().Perm()&0o022 != 0:
		return false, "the state writable by others"
	case fi.Size() > 4096:
		return false, "the state too long"
	}
	b, err := io.ReadAll(io.LimitReader(f, 4096))
	if err != nil {
		return false, "the state unreadable"
	}
	var st struct {
		Array string `json:"array"`
	}
	if json.Unmarshal(b, &st) != nil {
		return false, "the state not understood"
	}
	switch st.Array {
	case "held":
		return true, "the array held"
	case "not held", "gone":
		return false, "the array " + st.Array
	}
	return false, "the state not understood"
}

// boardOrShipped: the levels for what the state says now.
func boardOrShipped(path string, board, shipped levels) (levels, bool, string) {
	if held, why := arrayHeld(path); held {
		return board, true, why
	} else {
		return shipped, false, why
	}
}

// waitArray: at her start, before her microphone opens: the state, waiting up to bound for it to say held (ivx-audiod
// sets the array within its first two looks, ~2 s), so that a car without the array is never kept deaf.
func waitArray(ctx context.Context, path string, bound, every time.Duration) {
	until := time.Now().Add(bound)
	for {
		if held, _ := arrayHeld(path); held || time.Now().After(until) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// followArray: the levels set at once, and again at every change of the state, looked at every `every`; one line
// each time they change (say), numbers and names only.
func followArray(ctx context.Context, path string, board, shipped levels, every time.Duration, set func(floor, margin float64), say func(kind string, f map[string]any)) {
	last := -1 // 0 shipped, 1 board
	for {
		l, held, why := boardOrShipped(path, board, shipped)
		now := 0
		if held {
			now = 1
		}
		if now != last {
			set(l.floor, l.margin)
			which := "shipped"
			if held {
				which = "board"
			}
			say("levels", map[string]any{"which": which, "why": why, "floor": l.floor, "margin": l.margin})
			last = now
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// arrayLevels: the board's and the shipped levels, from her config as the car's levels and her audio part left it
// (cfg: the shipped ones) and the board's flags (0: the shipped one of the two).
func arrayLevels(cfg *dialogue.Config, floor, margin float64) (board, shipped levels) {
	a := cfg.Audio
	m := a.Barge // as fsttm-live takes it: no reference or below 0, none; 0, its 12 dB
	switch {
	case a.Ref < 0 || m < 0:
		m = 0
	case m == 0:
		m = 12
	}
	shipped = levels{a.MinLevel, m}
	board = shipped
	if floor != 0 {
		board.floor = floor
	}
	if margin != 0 {
		board.margin = margin
	}
	return board, shipped
}

func (l levels) String() string { return fmt.Sprintf("floor %v, margin %v", l.floor, l.margin) }
