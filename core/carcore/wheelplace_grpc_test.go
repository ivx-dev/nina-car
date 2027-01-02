//go:build grpc

package carcore

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nina-ai-dev/nina-core/dialoguegate"
)

// WHILE SHE RUNS: her gate is given the place of a turn that came with a direction, and no screen is: not on her panel's
// stream, not in its conversation nor in what it says of late. The turn comes as her dialogue tells it.
func TestWhileSheRunsHerGateHasThePlaceAndNoScreenHasTheAngle(t *testing.T) {
	url, _, _ := fakeMind(t)
	car, c := started(t, carHome(t, url, "\ncabin:\n  wheel_sector: [300, 350]\n"), socket(t))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	stream, err := c.Stream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatal(err)
	}
	car.D.Ev.Ev("turn", map[string]any{"turn": 71, "text": "Go slower.", angleField: 321.5})
	seen := ""
	for !strings.Contains(seen, "Go slower.") {
		e, err := stream.Recv()
		if err != nil {
			t.Fatalf("her stream: %v, seen %s", err, seen)
		}
		b, _ := json.Marshal(e)
		seen += string(b)
	}
	from := ""
	for until := time.Now().Add(5 * time.Second); from != dialoguegate.FromWheel && time.Now().Before(until); time.Sleep(20 * time.Millisecond) {
		call := car.gate.G.Wrap("slower", func(ctx context.Context, _ map[string]any) map[string]any {
			from = dialoguegate.From(ctx)
			return map[string]any{"status": "refused", "text": "no"}
		})
		call(ctx, map[string]any{"act": "request", "evidence": "Go slower"})
	}
	if from != dialoguegate.FromWheel {
		t.Errorf("her gate has the voice from %q", from)
	}
	conv, err1 := c.GetConversation(ctx)
	st, err2 := c.GetState(ctx)
	late, err3 := c.GetRecent(ctx)
	if err1 != nil || err2 != nil || err3 != nil {
		t.Fatal(err1, err2, err3)
	}
	all := map[string]string{"her stream": seen, "her conversation": fmt.Sprint(conv), "her state": fmt.Sprint(st), "of late": fmt.Sprint(late)}
	if !strings.Contains(all["her conversation"], "Go slower.") {
		t.Errorf("CONTROL: her conversation: %s", all["her conversation"])
	}
	for where, text := range all {
		if strings.Contains(text, "321.5") || strings.Contains(text, angleField) || strings.Contains(text, `"from":"wheel"`) {
			t.Errorf("%s has where the voice came from: %s", where, text)
		}
	}
}
