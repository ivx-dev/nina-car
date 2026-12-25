package sound

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// handMic: a microphone the test holds: a frame every 20 ms, loud while loud is set, else silence.
type handMic struct {
	loud atomic.Bool
	path string
}

func heldMic(t *testing.T) *handMic {
	m := &handMic{path: filepath.Join(t.TempDir(), "mic")}
	if err := syscall.Mkfifo(m.path, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(m.path, os.O_RDWR, 0) // both ways: no waiting for the recorder, and none when it is gone
	if err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop); f.Close() })
	go func() {
		quiet, sound := make([]byte, frame), make([]byte, frame)
		for i := range sound {
			sound[i] = 0x40
		}
		for tick := time.NewTicker(20 * time.Millisecond); ; {
			select {
			case <-stop:
				tick.Stop()
				return
			case <-tick.C:
				if m.loud.Load() {
					f.Write(sound)
				} else {
					f.Write(quiet)
				}
			}
		}
	}()
	return m
}

func (r *run) missed() int { r.h.mu.Lock(); defer r.h.mu.Unlock(); return r.h.missed }

// A PERSON WHO BEGINS UNDER THE SILENCE: 150 ms after her last sound, a quarter of a second before her microphone
// opens. The beginning of the sentence is lost; the car says so to her dialogue before the first frame of it
// (HomeMissedStart), once, and her log's row has missed_start. And A PERSON WHO SPEAKS WHILE SHE STILL DOES (into a
// pause of her answer: IVX's nine sentences, 25 December 2026): 1.6 s into the sentence when her microphone opens,
// longer than the last second of the silence: said too. CONTROLS: a person who begins after her microphone has
// opened, a cabin that is loud all along, and a quiet one: nothing is said.
func TestTheCarSaysThatASentenceBeganUnderTheSilence(t *testing.T) {
	for name, c := range map[string]struct {
		before bool          // loud before her reply and all through it
		reply  time.Duration // how long she speaks
		begins time.Duration // the person begins this long after her last sound has played (before it: negative); 0: never
		want   bool
	}{
		"a person begins under the silence":        {false, 400 * time.Millisecond, 150 * time.Millisecond, true},
		"a person speaks while she still does":     {false, 2 * time.Second, -1200 * time.Millisecond, true},
		"a person begins after it has opened":      {false, 400 * time.Millisecond, 900 * time.Millisecond, false},
		"the cabin is loud all along":              {true, 400 * time.Millisecond, 0, false},
		"nobody says anything, the cabin is quiet": {false, 400 * time.Millisecond, 0, false},
	} {
		t.Run(name, func(t *testing.T) {
			mic := heldMic(t)
			mic.loud.Store(c.before)
			r := start(t, func(cfg *Config) { cfg.Record = []string{"cat", mic.path} })
			until(t, "her microphone on, with frames, her voice's sink and its word", func() bool {
				on, _, v := r.h.hears()
				r.h.mu.Lock()
				defer r.h.mu.Unlock()
				return on && len(r.h.frames) > 10 && v != nil && r.h.over != nil
			})
			if c.begins != 0 { // her last sound plays the reply's length, a piece and the lead from now
				time.AfterFunc(c.reply+20*time.Millisecond+lead+c.begins, func() { mic.loud.Store(true) })
			}
			r.speaks(c.reply, true, true)
			until(t, "her log's row of the silence", func() bool { return len(r.rows("sound_mute")) == 1 })
			time.Sleep(700 * time.Millisecond) // past a late beginning
			row := r.rows("sound_mute")[0]
			if said := strings.Contains(row, `"missed_start":true`); said != c.want || r.missed() != map[bool]int{true: 1, false: 0}[c.want] {
				t.Errorf("her log: %s; her dialogue told %d times; want said %v", row, r.missed(), c.want)
			}
			if strings.Contains(row, `"missed_start":false`) {
				t.Errorf("missed_start is there only when it is so: %s", row)
			}
		})
	}
}
