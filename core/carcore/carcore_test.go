//go:build grpc

package carcore

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	panelv1 "github.com/nina-ai-dev/fsttm-live/api/panel/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const reply = "Hello from the car."

// fakeMind: an OpenAI-compatible chat endpoint that answers every turn with reply; asked counts its turns, heard the
// last user line it was sent.
func fakeMind(t *testing.T) (url string, asked *atomic.Int32, heard *atomic.Value) {
	asked, heard = &atomic.Int32{}, &atomic.Value{}
	heard.Store("")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role    string `json:"role"`
				Content any    `json:"content"`
			} `json:"messages"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		for _, m := range body.Messages {
			if s, ok := m.Content.(string); ok && m.Role == "user" {
				heard.Store(s)
			}
		}
		asked.Add(1)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
			"message": map[string]any{"role": "assistant", "content": reply}, "finish_reason": "stop"}}})
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/v1/chat/completions", asked, heard
}

// carHome: a home whose dialogue config names the fake mind (her own config, as a person's edits would be: kept).
func carHome(t *testing.T, mindURL string, extra string) string {
	home := t.TempDir()
	cfg := strings.Replace(string(defaultConfig), "  mind: gemini-3.1-flash-live-preview",
		"  mind: openai:fake\n  mind_url: "+mindURL, 1) + extra
	if err := os.MkdirAll(filepath.Dir(ConfigPath(home)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ConfigPath(home), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	return home
}

// socket: a short unix socket path (a temp dir's can be too long for sun_path)
func socket(t *testing.T) string {
	d, err := os.MkdirTemp("/tmp", "ncc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	return filepath.Join(d, "core.sock")
}

func started(t *testing.T, home, sock string) (*Car, panelv1.PanelClient) {
	t.Helper()
	return startedWith(t, home, sock, nil)
}

func startedWith(t *testing.T, home, sock string, rules []string) (*Car, panelv1.PanelClient) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	car, err := Open(ctx, Options{Home: home, Grpc: "unix:" + sock, Rules: rules})
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- car.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("her core did not end in 10 s")
		}
	})
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(sock); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("her panel's socket never appeared")
		}
		time.Sleep(20 * time.Millisecond)
	}
	cc, err := grpc.NewClient("unix:"+sock, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cc.Close() })
	return car, *panelv1.NewPanelClient(cc)
}

// Her panel on gRPC alone: her state answers over the socket, her facts' panel names the socket and no web address.
func TestHerPanelAnswersOnItsSocketAlone(t *testing.T) {
	url, _, _ := fakeMind(t)
	sock := socket(t)
	_, c := started(t, carHome(t, url, ""), sock)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var st *panelv1.State
	var err error
	for st == nil || st.GetFacts().GetPanel().GetGrpc() == "" {
		if st, err = c.GetState(ctx); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	p := st.GetFacts().GetPanel()
	if p.GetWeb() != "" {
		t.Fatalf("her panel has a web address %q: gRPC alone in the car", p.GetWeb())
	}
	if !strings.Contains(p.GetGrpc(), sock) {
		t.Fatalf("her panel's gRPC %q is not the socket %s", p.GetGrpc(), sock)
	}
}

// A line typed to her through her panel reaches her mind, and her reply comes back on her panel's stream.
func TestATypedLineIsAnsweredOnHerStream(t *testing.T) {
	url, asked, heard := fakeMind(t)
	_, c := started(t, carHome(t, url, ""), socket(t))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	stream, err := c.Stream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Her status first: it says the stream is taken. A line typed before that could be answered before her panel
	// tells this stream anything, and the reply would never come here (seen once on GitHub, nina-car e32a33c: "her
	// stream ended before her reply", 20 s).
	if first, err := stream.Recv(); err != nil || first.GetStatus() == nil || first.GetSeq() != 0 {
		t.Fatalf("her stream's first event: %v %v, want her status, which has no number", first, err)
	}
	if _, err := c.Do(ctx, &panelv1.Action{Action: "type", Arg: "how far to the next fuel stop?"}); err != nil {
		t.Fatal(err)
	}
	var said *panelv1.Event
	for last := uint64(0); said == nil; {
		ev, err := stream.Recv()
		if err != nil {
			t.Fatalf("her stream ended before her reply (mind asked %d times, heard %q): %v", asked.Load(), heard.Load(), err)
		}
		// her events are numbered, each above the one before, of one run (panel.v1 Event.seq, Event.run)
		if n := ev.GetSeq(); n != 0 {
			if n <= last || ev.GetRun() == "" {
				t.Fatalf("her event %v has number %d after %d, run %q", ev, n, last, ev.GetRun())
			}
			last = n
		}
		if ev.GetReplyDone() != nil && strings.Contains(ev.GetReplyDone().GetSaid(), reply) {
			said = ev
		}
	}
	// and her snapshots say how far they go: a view that reads them now has her reply in them, and knows it
	if said.GetSeq() == 0 {
		t.Fatalf("her reply has no number: %v", said)
	}
	conv, err := c.GetConversation(ctx)
	if err != nil || conv.GetRun() != said.GetRun() || conv.GetThrough() < said.GetSeq() {
		t.Fatalf("her conversation after her reply %d of run %s: through %d of run %s (%v)", said.GetSeq(), said.GetRun(), conv.GetThrough(), conv.GetRun(), err)
	}
	in := false
	for _, e := range conv.GetEvents() {
		in = in || strings.Contains(e.GetReplyDone().GetSaid(), reply)
	}
	if st, err := c.GetState(ctx); err != nil || !in || st.GetRun() != said.GetRun() || st.GetThrough() < said.GetSeq() {
		t.Fatalf("her reply in her conversation: %v; her state through %d of run %s (%v)", in, st.GetThrough(), st.GetRun(), err)
	}
	if h, _ := heard.Load().(string); !strings.Contains(h, "fuel stop") {
		t.Fatalf("her mind heard %q", h)
	}
}

// Everything she keeps is under her home: her config, her charter, her log and her events.
func TestSheKeepsEverythingUnderHerHome(t *testing.T) {
	url, _, _ := fakeMind(t)
	home := carHome(t, url, "")
	started(t, home, socket(t))
	for _, p := range []string{ConfigPath(home), filepath.Join(filepath.Dir(ConfigPath(home)), "charter.md"), LogPath(home), EventsPath(home)} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
}

// Her config's panel is set to gRPC alone at each start, whatever the file says (an addr there is not served).
func TestHerPanelIsGRPCAloneWhateverHerConfigSays(t *testing.T) {
	url, _, _ := fakeMind(t)
	home := carHome(t, url, "")
	cfg, _ := os.ReadFile(ConfigPath(home))
	os.WriteFile(ConfigPath(home), []byte(strings.Replace(string(cfg), `addr: ""`, `addr: "127.0.0.1:0"`, 1)), 0o600)
	sock := socket(t)
	_, c := started(t, home, sock)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var st *panelv1.State
	var err error
	for st == nil || st.GetFacts().GetPanel().GetGrpc() == "" {
		if st, err = c.GetState(ctx); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if w := st.GetFacts().GetPanel().GetWeb(); w != "" {
		t.Fatalf("her config's addr was served: %q", w)
	}
}

// With no language of the person's or her config's, her transcriber is given the car's screens' as a hint (the car,
// 2026-12-29: in the car the locale is C, and "Hey Nina" came back in Devanagari letters); the person's own comes first.
// CONTROL: the process's locale (C) does not decide it.
func TestHerTranscriberHasTheScreensLanguage(t *testing.T) {
	t.Setenv("LANG", "C")
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	for _, c := range []struct{ extra, want string }{{"", ScreenLanguage}, {"ro", "ro"}} {
		home := carHome(t, "http://127.0.0.1:1", "")
		if c.extra != "" {
			b, err := os.ReadFile(ConfigPath(home))
			if err != nil {
				t.Fatal(err)
			}
			s := strings.Replace(string(b), "\nprefs:\n", "\nprefs:\n  language: "+c.extra+"\n", 1)
			if s == string(b) {
				t.Fatal("no prefs in the car's config")
			}
			if err := os.WriteFile(ConfigPath(home), []byte(s), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		ctx, cancel := context.WithCancel(context.Background())
		car, err := Open(ctx, Options{Home: home, Grpc: "unix:" + socket(t)})
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		got := car.D.Ears.Languages
		car.Log.Close()
		cancel()
		if len(got) != 1 || got[0] != c.want {
			t.Errorf("prefs language %q: her transcriber has %q, want %q", c.extra, got, c.want)
		}
	}
}
