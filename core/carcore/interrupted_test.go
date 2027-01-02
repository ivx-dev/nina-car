package carcore

import (
	"github.com/nina-ai-dev/nina-car/core/carcore/contracts"
	"github.com/nina-ai-dev/nina-car/core/carcore/port"
	"testing"
)

// Drain the actual queue by hand so the next turn can arrive on either side of STOP.
func TestWhoseTalkWasBrokenOff(t *testing.T) {
	for _, tc := range []struct {
		name          string
		stops, offers int
	}{
		{"twice", 1, 1}, {"next turn", 1, 0}, {"next turn before stop", 0, 0}, {"another urgent note", 0, 0}, {"restart", 1, 0}, {"still waiting", 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stops, offers := 0, 0
			start := func() *Car {
				h := &herTalk{}
				q := &turnTold{c: &contracts.Turn{}, back: func(string) {}, stop: func() error { return h.stops(func() error { stops++; return nil }) }, note: func(level, key, text string) {
					if text != goOn {
						t.Fatal(text)
					}
					offers++
				}}
				return &Car{turn: q, talk: h, gate: port.NewGate(nil, nil)}
			}
			c := start()
			turn := func(text string, note bool) {
				c.hears(map[string]any{"ev": "turn", "turn": text, "text": text, "note": note})
			}
			turn("Tell me about the river.", false)
			c.turn.concluded([]string{"break_off"}, "")
			if tc.name == "twice" {
				c.turn.concluded([]string{"break_off"}, "")
			}
			if tc.name == "next turn before stop" {
				turn("Play the radio.", false)
			}
			if tc.name == "another urgent note" {
				turn("NOTE (urgent): the door", true)
			}
			c.turn.beat()
			switch tc.name {
			case "next turn":
				turn("Play the radio.", false)
			case "still waiting":
				turn("NOTE (urgent): the door", true)
			case "restart":
				c = start()
			}
			for range 2 {
				c.turn.concluded([]string{"word_back(talk)"}, "")
				c.turn.beat()
			}
			if stops != tc.stops || offers != tc.offers {
				t.Errorf("%d stops, %d offers, want %d and %d", stops, offers, tc.stops, tc.offers)
			}
		})
	}
}
