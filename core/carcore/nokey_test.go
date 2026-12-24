package carcore

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The owner met "Say Nina" in a guest whose image had no key, with her microphone and voice shown on, and asked what
// was broken (24 December 2026). A car with no key says so: her status carries her words for it, to her dialogue's
// plugins and in her panel's state, which her panel in the car shows in place of its invitation. CONTROL: a car whose
// mind needs no key says nothing of the kind.
func TestACarWithNoKeySaysSoInHerStatus(t *testing.T) {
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
	runningCar(t, home, nil, func(c *Car) {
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
