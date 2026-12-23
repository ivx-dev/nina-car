//go:build grpc

package carcore

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	panelv1 "github.com/nina-ai-dev/fsttm-live/api/panel/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// systemMind: an OpenAI-compatible endpoint that answers every turn and keeps the last system prompt it was sent.
func systemMind(t *testing.T) (string, func() (string, int)) {
	var mu sync.Mutex
	last, asked := "", 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role    string `json:"role"`
				Content any    `json:"content"`
			} `json:"messages"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		asked++
		for _, m := range body.Messages {
			if s, ok := m.Content.(string); ok && m.Role == "system" {
				last = s
			}
		}
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
			"message": map[string]any{"role": "assistant", "content": "ok"}, "finish_reason": "stop"}}})
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/v1/chat/completions", func() (string, int) { mu.Lock(); defer mu.Unlock(); return last, asked }
}

// Through her panel on its socket: `persona NAME` reaches the switch, which answers in words (a persona not installed,
// a mind that cannot switch) and keeps only a choice that was made.
func TestWhoIsHereIsChosenOnHerPanel(t *testing.T) {
	url, system := systemMind(t)
	root := t.TempDir()
	persona(t, root, "elio", "Elio", "Enceladus", elioMD, false)
	home := carHome(t, url, "")
	turn := func(c panelv1.PanelClient, line string) string {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_, before := system()
		if _, err := c.Do(ctx, &panelv1.Action{Action: "type", Arg: line}); err != nil {
			t.Fatal(err)
		}
		for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			if s, n := system(); n > before {
				return s
			}
		}
		t.Fatalf("her mind was never asked after %q", line)
		return ""
	}
	open := func() panelv1.PanelClient {
		ctx, cancel := context.WithCancel(context.Background())
		sock := socket(t)
		car, err := Open(ctx, Options{Home: home, Grpc: "unix:" + sock, Personas: []string{root}})
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- car.Run(ctx) }()
		t.Cleanup(func() { cancel(); <-done })
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			if _, err := os.Stat(sock); err == nil {
				break
			} else if time.Now().After(deadline) {
				t.Fatal("her panel's socket never appeared")
			}
		}
		cc, err := grpc.NewClient("unix:"+sock, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cc.Close() })
		return *panelv1.NewPanelClient(cc)
	}
	c := open()
	// Who can be here reaches a view that has her gRPC panel alone (panel.v1 Facts.personas, fsttm-live 3d0936c): she,
	// here, and the stand-in that is installed, not here.
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		sctx, scancel := context.WithTimeout(context.Background(), 5*time.Second)
		st, err := c.GetState(sctx)
		scancel()
		var she, elio *panelv1.Persona
		for _, p := range st.GetFacts().GetPersonas() {
			if p.GetName() == "elio" {
				elio = p
			} else if p.GetHere() {
				she = p
			}
		}
		if err == nil && she != nil && !she.GetStandsIn() && elio != nil && elio.GetStandsIn() && !elio.GetHere() &&
			elio.GetSaid() == "Elio" && elio.GetVoice() == "Enceladus" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("who can be here, typed in her state: %v (%v)", st.GetFacts().GetPersonas(), err)
		}
	}
	if s := turn(c, "hello"); !strings.Contains(s, "You are Nina") {
		t.Fatalf("before any choice her system prompt is not her charter:\n%s", s)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// The test's mind is an OpenAI-compatible text mind, which cannot change its system prompt (fsttm-live): the switch
	// is refused on her panel in words and nothing is kept. Her car's mind (Gemini Live) can; the switch itself is
	// TestTheOwnerChoosesWhoIsHere's, on a fake dialogue.
	_, err := c.Do(ctx, &panelv1.Action{Action: "persona", Arg: "elio"})
	switch {
	case err != nil && strings.Contains(err.Error(), "cannot change its system prompt"):
		if _, serr := os.Stat(PersonaPath(home)); serr == nil {
			t.Fatalf("a switch her mind refused was kept")
		}
		if s := turn(c, "still you?"); !strings.Contains(s, "You are Nina") {
			t.Fatalf("after a refused switch her system prompt changed:\n%s", s)
		}
	case err != nil:
		t.Fatal(err)
	default:
		if s := turn(c, "who's there?"); !strings.Contains(s, "You're covering for Nina") || !strings.Contains(s, "## In the car") {
			t.Fatalf("after persona elio her system prompt:\n%s", s)
		}
		if b, err := os.ReadFile(PersonaPath(home)); err != nil || !strings.Contains(string(b), `"active":"elio"`) {
			t.Fatalf("the choice kept: %s %v", b, err)
		}
	}
	if _, err := c.Do(ctx, &panelv1.Action{Action: "persona", Arg: "nobody"}); err == nil {
		t.Fatal("a persona not installed was taken on her panel")
	}
}
