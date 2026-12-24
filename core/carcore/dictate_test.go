package carcore

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// A keyboard's voice key in the car is her dialogue's (fsttm-live: the action "dictate": on, none, off): her car's
// panel takes it, and her panel's state says who hears. This car is typed to (her microphone is off), so a field is
// refused, with words; nobody is never refused; off is hers again. CONTROL: a word that is none of the three.
func TestHerCarsPanelGivesTheHearing(t *testing.T) {
	runningCar(t, startHome(t), nil, func(c *Car) {
		ctx := context.Background()
		do := func(arg string) (int, string) {
			body, _ := json.Marshal(map[string]string{"action": "dictate", "arg": arg})
			status, out, err := c.D.PanelCall(ctx, "POST", "/api/do", body)
			if err != nil {
				t.Fatalf("dictate %s: %v", arg, err)
			}
			return status, string(out)
		}
		none := func(want bool) {
			t.Helper()
			var got any
			for until := time.Now().Add(3 * time.Second); time.Now().Before(until); time.Sleep(20 * time.Millisecond) {
				status, body, err := c.D.PanelCall(ctx, "GET", "/api/state", nil)
				var st struct{ Status map[string]any }
				if err != nil || status != 200 || json.Unmarshal(body, &st) != nil {
					t.Fatalf("her panel's state: %d %v", status, err)
				}
				if got = st.Status["heard_none"]; (got == true) == want {
					return
				}
			}
			t.Fatalf("her panel's state says heard_none %v, want %v", got, want)
		}
		if status, body := do("on"); status == 200 || !strings.Contains(body, "the microphone is off") {
			t.Errorf("a field in a car whose microphone is off: %d %s", status, body)
		}
		none(false)
		if status, body := do("none"); status != 200 {
			t.Fatalf("nobody: %d %s", status, body)
		}
		none(true)
		if status, body := do("maybe"); status == 200 || !strings.Contains(body, "on, off or none") {
			t.Errorf("CONTROL: a word that is none of the three: %d %s", status, body)
		}
		none(true)
		if status, body := do("off"); status != 200 {
			t.Fatalf("off: %d %s", status, body)
		}
		none(false)
	})
}
