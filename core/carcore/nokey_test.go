package carcore

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The owner met "Say Nina" in a guest whose image had no key, with her microphone and voice shown on, and asked what
// was broken (24 December 2026). A car with no key says so: her status carries her words for it, to her dialogue's
// plugins and in her panel's state, which her panel in the car shows in place of its invitation. CONTROL: a car whose
// mind needs no key says nothing of the kind.
func TestACarWithNoKeySaysSoInHerStatus(t *testing.T) {
	runningCar(t, homeWithNoKey(t), nil, func(c *Car) {
		if got := c.D.Status().Unreachable; got != noKeyWords {
			t.Fatalf("with no key her status says %q, not %q", got, noKeyWords)
		}
		status, body, err := c.D.PanelCall(context.Background(), "GET", "/api/state", nil)
		var st struct{ Status map[string]any }
		if err != nil || status != 200 || json.Unmarshal(body, &st) != nil {
			t.Fatalf("her panel's state: %d %v", status, err)
		}
		if st.Status["unreachable"] != noKeyWords || st.Status["mind"] == true {
			t.Errorf("her panel's state says of her status: %v", st.Status)
		}
	})
	runningCar(t, startHome(t), nil, func(c *Car) { // CONTROL
		if s := c.D.Status(); s.Unreachable != "" || !s.Mind {
			t.Errorf("CONTROL: a car whose mind needs no key: mind %v, unreachable %q", s.Mind, s.Unreachable)
		}
	})
}

// homeWithNoKey: a car's home whose mind opens the car's key, and no key there.
func homeWithNoKey(t *testing.T) string {
	t.Helper()
	home := startHome(t)
	key := filepath.Join(home, "absent", "her.key")
	cfg, err := os.ReadFile(ConfigPath(home))
	if err != nil {
		t.Fatal(err)
	}
	with := strings.Replace(string(cfg), "mind: openai:fake", "mind: google:fake", 1) // a mind that opens the car's key
	lines := strings.Split(with, "\n")
	keyed := 0
	for i, l := range lines {
		if strings.HasPrefix(l, "key:") {
			lines[i], keyed = "key: "+key, keyed+1
		}
	}
	if keyed != 1 || with == string(cfg) {
		t.Fatalf("her config has changed its form: %d key lines", keyed)
	}
	if err := os.WriteFile(ConfigPath(home), []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	return home
}

// WHAT SHE HAS TO TELL IN A CAR WITH NO KEY is said by nobody: her voice takes the note and her mind never gets it
// (ivx-image's guest, 24 December 2026: a ring that nobody said). It is kept in words for the person: one of her
// core's unsaid notes, a row of her log, an event of her panel. CONTROL: a car whose mind is reached keeps nothing.
func TestWhatSheCannotSayInACarWithNoKeyIsKeptInWordsForThePerson(t *testing.T) {
	const text, words = "Your home's rules raise an alert: smoke. Tell the people around now.", "An alert of this home's rules: smoke."
	home := homeWithNoKey(t)
	runningCar(t, home, nil, func(c *Car) {
		evs, done := c.D.Subscribe()
		defer done()
		c.K.View.Within = 900 * time.Millisecond // an urgent note's time: a third
		c.K.View.Say("rules", "urgent", text, words)
		told := false
		for end := time.After(10 * time.Second); !told; {
			select {
			case e := <-evs:
				told = e["ev"] == "unsaid" && e["words"] == words && e["why"] == "unreached" && e["domain"] == "rules"
			case <-end:
				t.Fatalf("no event of her panel with what she could not say; kept: %+v", c.K.Unsaid())
			}
		}
		if u := c.K.Unsaid(); len(u) != 1 || u[0].Words != words || u[0].Level != "urgent" {
			t.Errorf("kept: %+v", u)
		}
	})
	if r := rows(t, home, "view", "unsaid"); len(r) != 1 || !strings.Contains(r[0], words) || strings.Contains(r[0], "Tell the people") {
		t.Errorf("her log's row: %v", r)
	}
	home = startHome(t)
	runningCar(t, home, nil, func(c *Car) { // CONTROL
		c.K.View.Within = 900 * time.Millisecond
		c.K.View.Say("rules", "urgent", text, words)
		time.Sleep(1500 * time.Millisecond)
		if u := c.K.Unsaid(); len(u) != 0 {
			t.Errorf("CONTROL: her mind is reached, and kept as unsaid: %+v", u)
		}
	})
	if r := rows(t, home, "view", "unsaid"); len(r) != 0 {
		t.Errorf("CONTROL: her log's rows: %v", r)
	}
}
