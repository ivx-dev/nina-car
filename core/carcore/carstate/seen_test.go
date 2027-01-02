package carstate

import (
	"context"
	"testing"
	"time"
)

// Seen waits for nobody: while the source is being asked and does not answer, its last word stands, and only for as
// long as the source allows; before any word, and after that, it is unknown.
func TestWhatWasSeenIsSaidWithoutWaiting(t *testing.T) {
	now := time.Unix(1000, 0)
	asked := 0
	w := &Watch{Now: func() time.Time { return now }, Ask: func(context.Context) (string, error) { asked++; return "DRIVING", nil }}
	if got := w.Seen(); got != StateUnknown || asked != 0 {
		t.Fatalf("before any word: %s, asked %d times", got, asked)
	}
	w.Poll(context.Background())
	w.asking.Lock() // somebody is asking, and the source is silent
	defer w.asking.Unlock()
	for _, c := range []struct {
		after time.Duration
		want  string
	}{{0, Driving}, {Valid, Driving}, {Valid + time.Millisecond, StateUnknown}, {-time.Second, StateUnknown}} {
		now = time.Unix(1000, 0).Add(c.after)
		if got := w.Seen(); got != c.want || asked != 1 {
			t.Errorf("%v after its word: %s, want %s; asked %d times, want the one before", c.after, got, c.want, asked)
		}
	}
}
