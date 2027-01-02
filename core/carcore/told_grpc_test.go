//go:build grpc

package carcore

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	panelv1 "github.com/nina-ai-dev/fsttm-live/api/panel/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// WHAT HER MODEL IS SENT OF HER OWN IN A CAR, read from the request itself: her timers' tool, whose sentence names
// the car's rule engine (the cabin's kind says the place's word), and NOTHING of the members her voice is not given:
// her music and her habits run in her composition, under her director, and stay quiet. No tool, no word of a player
// or of a home in her charter, her context or a tool's text; and nothing of theirs in her log while nobody asks.
func TestInACarHerModelIsToldOfHerTimersAndOfNoHome(t *testing.T) {
	var mu sync.Mutex
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		sent = append(sent, string(b))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`)
	}))
	t.Cleanup(srv.Close)
	home := carHome(t, srv.URL+"/v1/chat/completions", "")
	d, err := os.MkdirTemp("/tmp", "ncr") // a socket's path is short
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(d)
	sock := filepath.Join(d, "core.sock")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	car, err := Open(ctx, Options{Home: home, Grpc: "unix:" + sock, Rules: []string{shipped(t, true)}})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- car.Run(ctx) }()
	cc, err := grpc.NewClient("unix:"+sock, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer cc.Close()
	if _, err := panelv1.NewPanelClient(cc).Do(ctx, &panelv1.Action{Action: "type", Arg: "play some jazz"}, grpc.WaitForReady(true)); err != nil {
		t.Fatal(err)
	}
	body := ""
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end) && body == ""; time.Sleep(50 * time.Millisecond) {
		mu.Lock()
		if len(sent) > 0 {
			body = sent[0]
		}
		mu.Unlock()
	}
	time.Sleep(3 * time.Second) // three of her world's beats: time for a member to say something unasked
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("her end: %v", err)
	}
	var req struct {
		Tools []struct {
			Function struct{ Name, Description string }
		}
	}
	if err := json.Unmarshal([]byte(body), &req); err != nil || body == "" {
		t.Fatalf("her model was not asked: %v %q", err, body)
	}
	var names []string
	for _, x := range req.Tools {
		names = append(names, x.Function.Name)
		if x.Function.Name != peaceTool && !strings.Contains(x.Function.Description, "Ask the car's rule engine") { // hers, of this process
			t.Errorf("%s does not name the car's rule engine: %q", x.Function.Name, x.Function.Description)
		}
	}
	if got := strings.Join(names, " "); got != "home_timers home_routines "+peaceTool+" told_of_the_car" { // the last: what the contract car_turn names
		t.Errorf("the tools her model is sent: %s", got)
	}
	// What her core knows by itself is her silent context since she has her voice in a car (the timers set, what is
	// before them): its lines are counted below as everything else. The HEADING over them is the car's (Reported:
	// "CAR (reported by the car's systems ..."), not her dialogue's default, a home's: it is there, and no word of a
	// home is in it, so nothing is taken out of what is counted below.
	if !strings.Contains(body, strings.TrimSuffix(Reported, "'s systems since your last turn; for you, not to announce):")) || !strings.Contains(Reported, "CAR (reported by the car") {
		t.Errorf("what her model is sent has no heading of the car's over what was reported (%q)", Reported)
	}
	if strings.Contains(body, "HOME (reported") {
		t.Error("her model is told what a HOME's systems reported, in a car")
	}
	// "home" stands only in her tools' names, which stays (the composition's)
	if m := regexp.MustCompile(`(?i)music|\bMPD\b|player|habit|home_read|home(_timers|_routines)?`).FindAllString(body, -1); len(m) != strings.Count(body, "home_timers")+strings.Count(body, "home_routines") {
		t.Errorf("words of a home, her music or her habits in what her model is sent: %v", m)
	}
	for _, stream := range []string{"music", "habits"} {
		for _, kind := range []string{"note", "said", "tuned", "replayed", "rang"} {
			if r := rows(t, home, stream, kind); len(r) != 0 {
				t.Errorf("her %s spoke or acted unasked (%s): %v", stream, kind, r)
			}
		}
	}
	for _, n := range rows(t, home, "view", "note") {
		if regexp.MustCompile(`(?i)music|player|station|radio`).MatchString(n) {
			t.Errorf("a note of hers about music, unasked: %s", n)
		}
	}
}
