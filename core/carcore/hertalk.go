package carcore

import (
	"strings"
	"sync/atomic"

	"github.com/nina-ai-dev/nina-car/core/carcore/contracts"
)

// Whether she is talking, for her rules (the contract car_moment's talk): her voice is heard now, and what it says may
// wait. A note of hers that is urgent is no such talk: it is not broken off for the road it may be about.

const (
	talkPort = "car_moment/talk"
	carMode  = "car_state/vehicle_mode" // the reading by which what stands is judged (car_standing)
)

// urgentNote: how her dialogue begins the turn that gives her model an urgent note.
const urgentNote = "NOTE (urgent)"

type herTalk struct {
	port   contracts.Port // none: her rules have no word for it
	heard  atomic.Value   // func() bool: her voice is heard now; none before her dialogue is made
	urgent atomic.Bool    // the turn she speaks to is an urgent note
	broken atomic.Bool    // ... or was broken off: what is still heard of it is no talk of hers any more
}

// hears: an event of her dialogue.
func (h *herTalk) hears(e map[string]any) {
	if e["ev"] == "turn" {
		note, _ := e["note"].(bool)
		text, _ := e["text"].(string)
		h.urgent.Store(note && strings.HasPrefix(text, urgentNote))
		h.broken.Store(false)
	}
}

// stops: her talk is broken off, by STOP; what is being said already of what broke it off is not.
func (h *herTalk) stops(stop func() error) error {
	if h.urgent.Load() || h.broken.Swap(true) {
		return nil
	}
	if err := stop(); err != nil {
		h.broken.Store(false)
		return err
	}
	return nil
}

// reading: the atom, or nothing.
func (h *herTalk) reading() []string {
	heard, _ := h.heard.Load().(func() bool)
	if len(h.port.Gives) == 0 || heard == nil || h.urgent.Load() || h.broken.Load() || !heard() {
		return nil
	}
	return []string{h.port.Atom("", "")}
}
