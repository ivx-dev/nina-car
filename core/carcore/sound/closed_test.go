package sound

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// A closed microphone (Config.Closed: her wake word does not work) is never opened: the program that would record does
// not run, whatever the person switches, and why is told while the switch is on. Her voice plays as ever. CONTROL: the
// same without it: it records.
func TestAClosedMicrophoneIsNeverOpened(t *testing.T) {
	for _, closed := range []string{"NoWakeWord", ""} {
		ran := filepath.Join(t.TempDir(), "ran")
		var mu sync.Mutex
		var told []string
		r := start(t, func(c *Config) {
			c.Closed = closed
			c.Record = append([]string{"sh", "-c", "touch " + ran + "; " + c.Record[2]}, c.Record[3:]...)
			c.Heard = func(hearing bool, why string) {
				mu.Lock()
				defer mu.Unlock()
				if hearing {
					why = "hears"
				}
				told = append(told, why)
			}
		})
		time.Sleep(500 * time.Millisecond)
		r.set(false, true)
		time.Sleep(500 * time.Millisecond)
		r.set(true, true)
		time.Sleep(500 * time.Millisecond)
		_, err := os.Stat(ran)
		mic, _, voice := r.h.hears()
		mu.Lock()
		got := strings.Join(told, " ")
		mu.Unlock()
		if closed == "" { // CONTROL
			if err != nil || r.h.n() == 0 {
				t.Errorf("CONTROL: it does not record: %v, %d frames", err, r.h.n())
			}
			continue
		}
		if err == nil || mic || r.h.n() != 0 {
			t.Errorf("closed: recorded %v, her status says on %v, %d frames", err == nil, mic, r.h.n())
		}
		if got != "NoWakeWord Off NoWakeWord" {
			t.Errorf("closed: told %q", got)
		}
		if voice == nil {
			t.Error("closed: her voice has nowhere to go")
		}
	}
}
