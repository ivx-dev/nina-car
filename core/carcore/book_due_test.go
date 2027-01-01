package carcore

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nina-ai-dev/nina-core/core"
)

// Drive the scheduler's due edges directly, so the two entries reach the
// same beat without racing two clock deadlines. A held question is live
// conversation and its callback must never be recreated after a restart.
func TestDueTogetherAcrossStarts(t *testing.T) {
	home, rules := startHome(t), []string{shipped(t, true)}
	ask := func(k *core.Core) {
		st := k.HoldForConfirmation(core.Held{ID: "music", Demander: "plugin", Plugin: "web-radio", Tool: "radio", Deed: "begin", Class: "music", What: "begin the music", Answer: func(string) (string, error) { t.Error("timer answered her question"); return "", nil }})
		if st != "asked" || len(k.Asking()) != 1 {
			t.Errorf("question: %s %v", st, k.Asking())
		}
	}
	runningCar(t, home, rules, func(c *Car) {
		for verb, subject := range map[string]string{"SET": "tea", "ALARM": "call Elena"} {
			if st, text := call(c.K, "home_timers", map[string]any{"intent": verb, "minutes": 30.0, "subject": subject}); st != "done" {
				t.Errorf("%s: %s %s", verb, st, text)
			}
		}
		ask(c.K)
	})
	runningCar(t, home, rules, func(c *Car) {
		items := c.K.Timers.Items()
		if len(items) != 2 || len(c.K.Asking()) != 0 {
			t.Errorf("after restart: %v %v", items, c.K.Asking())
			return
		}
		ask(c.K)
		for _, x := range items {
			c.K.Timers.Due(fmt.Sprintf("k%d", x.Number))
		}
		until := time.Now().Add(10 * time.Second)
		for time.Now().Before(until) && len(rows(t, home, "timers", "rang")) < 2 {
			time.Sleep(50 * time.Millisecond)
		}
		if len(c.K.Asking()) != 1 {
			t.Error("lost the question")
		}
	})
	runningCar(t, home, rules, func(c *Car) {
		if len(c.K.Timers.Items()) != 0 || len(c.K.Asking()) != 0 {
			t.Errorf("replayed: %v %v", c.K.Timers.Items(), c.K.Asking())
		}
	})
	rings := rows(t, home, "timers", "rang")
	if len(rings) != 2 || !strings.Contains(strings.Join(rings, " "), "tea") || !strings.Contains(strings.Join(rings, " "), "call Elena") {
		t.Errorf("rings: %v", rings)
	}
}
