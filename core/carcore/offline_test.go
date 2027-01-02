//go:build grpc

package carcore

import (
	"testing"
	"time"
)

// A car with no internet and a local model out of reach (2 January 2027, a test guest with its way out cut: her bar
// said "here" and a typed question got no word): she answers at once that she cannot reach it, her status says why
// ("network": her bar's "no internet") and that her mind is not there, and the next question is answered in the car's
// own words for it. startHome's mind is at 127.0.0.1:9, where nobody listens: a dial refused, as with no route.
// CONTROL: before any question her status says nothing of the kind (she has not tried yet).
func TestACarWithNoInternetSaysSoAndHerStatusKnowsWhy(t *testing.T) {
	runningCar(t, keyedHome(t, ""), nil, func(c *Car) { // a key placed (of nothing): what is missing is the internet
		if s := c.D.Status(); s.Unreachable != "" || s.UnreachableWhy != "" { // CONTROL
			t.Fatalf("CONTROL: before she tried, unreachable %q why %q", s.Unreachable, s.UnreachableWhy)
		}
		evs, done := c.D.Subscribe()
		defer done()
		ask := func(q string) string {
			if err := c.D.Do("type", q); err != nil {
				t.Fatal(err)
			}
			until := time.After(8 * time.Second)
			for {
				select {
				case e := <-evs:
					if e["ev"] == "reply_done" {
						s, _ := e["said"].(string)
						return s
					}
				case <-until:
					t.Fatalf("no answer to %q within 8 s", q)
				}
			}
		}
		if said := ask("How warm is it in the cabin?"); said != noNetworkWords { // the first too (fsttm-live 8e6361e)
			t.Fatalf("the first question: %q, not the car's words %q", said, noNetworkWords)
		}
		s := c.D.Status() // her failure reaches her status by her log's event: a moment after her reply
		for until := time.Now().Add(6 * time.Second); s.UnreachableWhy == "" && time.Now().Before(until); s = c.D.Status() {
			time.Sleep(50 * time.Millisecond)
		}
		if s.Mind || s.UnreachableWhy != "network" || s.Unreachable != noNetworkWords {
			t.Fatalf("after a question her status: mind %v, why %q, unreachable %q", s.Mind, s.UnreachableWhy, s.Unreachable)
		}
		if said := ask("Are you there?"); said != noNetworkWords {
			t.Fatalf("the next question: %q, not the car's words %q", said, noNetworkWords)
		}
	})
}
