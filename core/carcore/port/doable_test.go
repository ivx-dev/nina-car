package port

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/nina-ai-dev/nina-core/dialoguegate"
)

// What can be done just now, in her rules' words and the plugin's own names: a thing of no kind (the heater) is not among it, nor
// what only reads; nothing is done by asking, and nothing of a plugin that is switched off.
func TestWhatCanBeDoneNowIsTheToolsOwnWord(t *testing.T) {
	l, _, n := roomLife(t, fieldTable)
	var got []string
	can := l.a.Doable(context.Background())
	for _, d := range can {
		got = append(got, fmt.Sprint(d.Tool, " ", d.Deed, " ", d.Class, " ", d.Thing))
	}
	slices.Sort(got)
	if want := []string{"room_off end airing fan", "room_off end lighting reading lamp", "room_on begin airing fan", "room_on begin lighting reading lamp"}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
	if o := dialoguegate.AskedNow("Begin the reading lamp.", can); len(o) != 1 || o[0].Of[0].Tool != "room_on" {
		t.Errorf("read as %v", o)
	}
	if c := n.made(); len(c) > 0 {
		t.Errorf("done by asking: %q", c)
	}
	l.a.mu.Lock()
	l.a.off = append(l.a.off, l.inst.Name)
	l.a.mu.Unlock()
	if c := l.a.Doable(context.Background()); len(c) > 0 {
		t.Errorf("switched off, and it can do %v", c)
	}
}
