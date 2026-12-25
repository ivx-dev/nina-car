package port

// Her wait for what became of a deed, with her real core, her real port and the test plugin (nina-core
// Config.SentWait; the car's option -sent-wait).
//
// ivx-image and claudia, 25 December 2026, a guest with her real model: "Make it warmer" was said as done in 3 of 4
// and 3 of 10 while her tool's answer read "asked for, not yet seen to have happened": the car confirmed each one, 10
// to 218 ms after the answer (claudia's ten gaps, read from her log). ivx-controller: "bound it at about 600 ms".

import (
	"strings"
	"testing"
	"time"
)

// WITH HER WAIT, A DEED THE PLUGIN'S STATE CONFIRMS WITHIN IT IS ANSWERED AS DONE, and one that fails within it as
// not having worked, ONCE: her port does not tell the person of that failure a second time. One that ends after her
// wait is answered "asked for" as before, and then told as before: the confirmation quietly, the failure in one
// sentence. The plugin is called once whatever came of it. CONTROL: with no wait (a car as it ships) the same early
// confirmation is answered "asked for".
func TestADeedThePluginConfirmsWithinHerWaitIsAnsweredAsDone(t *testing.T) {
	const wait = 600 * time.Millisecond
	for _, c := range []struct {
		name        string
		wait        time.Duration
		after       time.Duration // when the plugin's state changes, and says so
		phase, prob string
		status      string // her answer's
		text        string // in her answer
		later       string // in her log's row of the later telling; "": there must be none
		aloud       string // what her port tells the person besides; "": nothing
	}{
		{"it plays after 0.2 s", wait, 200 * time.Millisecond, "RADIO_PLAYING", "", "done", "Done: ", "", ""},
		{"no sound after 0.2 s", wait, 200 * time.Millisecond, "RADIO_STOPPED", "RADIO_STATION_NO_SOUND", "failed", "RADIO_STATION_NO_SOUND", "", ""},
		{"it plays after her wait", wait, wait + 400*time.Millisecond, "RADIO_PLAYING", "", "sent", "Tell the person that you have asked for it", `"status":"confirmed"`, ""},
		{"no sound after her wait", wait, wait + 400*time.Millisecond, "RADIO_STOPPED", "RADIO_STATION_NO_SOUND", "sent", "Tell the person that you have asked for it", `"status":"failed"`, "did not come about: {\"phase\":\"RADIO_STOPPED\",\"problem\":\"RADIO_STATION_NO_SOUND\""},
		{"CONTROL: no wait, it plays after 0.2 s", 0, 200 * time.Millisecond, "RADIO_PLAYING", "", "sent", "Tell the person that you have asked for it", `"status":"confirmed"`, ""},
		{"CONTROL: no wait, no sound after 0.2 s", 0, 200 * time.Millisecond, "RADIO_STOPPED", "RADIO_STATION_NO_SOUND", "sent", "Do not say that it is done", `"status":"failed"`, "did not come about: {\"phase\":\"RADIO_STOPPED\",\"problem\":\"RADIO_STATION_NO_SOUND\""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			n := &fakeNode{phase: "RADIO_STOPPED", after: "RADIO_STARTING"}
			l, h := radioLife(t, n)
			h.k.Cfg.SentWait = c.wait
			time.AfterFunc(c.after, func() {
				n.set(c.phase, c.prob)
				l.look() // the plugin says that its state changed
			})
			began := time.Now()
			st, text := playIt(l)
			took := time.Since(began)
			if st != c.status || !strings.Contains(text, c.text) {
				t.Fatalf("her answer after %v: %s %q, want %s with %q", took, st, text, c.status, c.text)
			}
			switch {
			case c.later == "" && took > wait-100*time.Millisecond:
				t.Errorf("the end came after %v and she answered after %v: she waited on", c.after, took)
			case c.later != "" && c.wait > 0 && took < c.wait:
				t.Errorf("she answered after %v, before her wait of %v was over", took, c.wait)
			case c.wait == 0 && took > 150*time.Millisecond:
				t.Errorf("with no wait she answered after %v", took)
			}
			if c.later == "" {
				if got := h.settled(t, 400*time.Millisecond); got != "" {
					t.Errorf("the end was her answer, and it was told later too: %s", got)
				}
			} else if got := h.settled(t, 3*time.Second); !strings.Contains(got, c.later) {
				t.Errorf("the later telling: %q, want %s", got, c.later)
			}
			time.Sleep(50 * time.Millisecond) // what her port tells the person comes after the settling
			if a := h.aloud(); (a != "") != (c.aloud != "") || !strings.Contains(a, c.aloud) || strings.Count(a, "\n") != 0 {
				t.Errorf("told to the person besides her answer: %q, want %q, once", a, c.aloud)
			}
			if n.made("RadioPlay") != 1 {
				t.Errorf("the plugin was called %d times", n.made("RadioPlay"))
			}
		})
	}
}
