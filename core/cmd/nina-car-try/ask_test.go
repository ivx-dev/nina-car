package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"

	panelv1 "github.com/nina-ai-dev/fsttm-live/api/panel/v1"
)

// panel: her panel as far as -ask uses it. Her status first; on a typed line, the tool she called and her reply, to
// the stream that asked (the newest: a stream of an ask that ended may still be open here a moment, and with one
// channel for all it took the next ask's tool, sent to nobody; the maintainer's machine under load, 2026-12-30).
type panel struct {
	typed chan string
	mu    sync.Mutex
	cur   chan *panelv1.Event
}

func (p *panel) Stream(_ *emptypb.Empty, s grpc.ServerStreamingServer[panelv1.Event]) error {
	events := make(chan *panelv1.Event, 4)
	p.mu.Lock()
	p.cur = events
	p.mu.Unlock()
	if err := s.Send(&panelv1.Event{Kind: &panelv1.Event_Status{Status: &panelv1.Status{Awake: true}}}); err != nil {
		return err
	}
	for {
		select {
		case e := <-events:
			if err := s.Send(e); err != nil {
				return err
			}
		case <-s.Context().Done():
			return nil
		}
	}
}

func (p *panel) Do(_ context.Context, a *panelv1.Action) (*panelv1.Status, error) {
	if a.Action == "type" {
		p.typed <- a.Arg
		p.mu.Lock()
		events := p.cur
		p.mu.Unlock()
		go func() {
			events <- &panelv1.Event{Kind: &panelv1.Event_Tool{Tool: &panelv1.Tool{Name: "web_search",
				Args: []*panelv1.Arg{{Key: "query", Value: "heat pump"}}, Result: &panelv1.ToolResult{Status: "done", Text: "found"}}}}
			events <- &panelv1.Event{Kind: &panelv1.Event_ReplyDone{ReplyDone: &panelv1.Reply{Said: "A heat pump moves heat."}}}
		}()
	}
	return &panelv1.Status{}, nil
}

func (p *panel) GetState(context.Context, *emptypb.Empty) (*panelv1.State, error) {
	return &panelv1.State{}, nil
}
func (p *panel) GetConversation(context.Context, *emptypb.Empty) (*panelv1.Events, error) {
	return &panelv1.Events{}, nil
}
func (p *panel) GetRecent(context.Context, *emptypb.Empty) (*panelv1.Events, error) {
	return &panelv1.Events{}, nil
}
func (p *panel) SetPrefs(_ context.Context, x *panelv1.Prefs) (*panelv1.Prefs, error) { return x, nil }
func (p *panel) SetScreen(context.Context, *panelv1.ScreenWrite) (*panelv1.ScreenAnswer, error) {
	return &panelv1.ScreenAnswer{}, nil
}

// printed: what ask writes on stdout.
func printed(t *testing.T, run func() error) []string {
	t.Helper()
	r, w, _ := os.Pipe()
	was := os.Stdout
	os.Stdout = w
	err := run()
	os.Stdout = was
	w.Close()
	b, _ := io.ReadAll(r)
	if err != nil {
		t.Fatalf("ask: %v\n%s", err, b)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

// With -json a program reads her: the typed line, then every event as it came, each one JSON line with its seconds;
// the tool with its arguments and result, her reply's words. Without it the lines a person reads stay as they were.
func TestAskAsJSONGivesEveryEventOnALine(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "core.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	p := &panel{typed: make(chan string, 2)}
	s := grpc.NewServer()
	panelv1.RegisterPanelServer(s, p)
	go s.Serve(l)
	defer s.Stop()

	lines := printed(t, func() error {
		return ask(sock, "Search the web for what a heat pump is", 5*time.Second, 300*time.Millisecond, true)
	})
	if got := <-p.typed; got != "Search the web for what a heat pump is" {
		t.Fatalf("typed %q", got)
	}
	var first struct{ Typed string }
	if json.Unmarshal([]byte(lines[0]), &first) != nil || first.Typed == "" {
		t.Fatalf("first line: %s", lines[0])
	}
	var tool, said bool
	for _, line := range lines[1:] {
		var e struct {
			At    float64
			Event struct {
				Tool *struct {
					Name   string
					Args   []struct{ Key, Value string }
					Result struct{ Status string }
				}
				ReplyDone *struct{ Said string }
			}
		}
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("not one JSON line: %s: %v", line, err)
		}
		if x := e.Event.Tool; x != nil {
			tool = x.Name == "web_search" && len(x.Args) == 1 && x.Args[0].Value == "heat pump" && x.Result.Status == "done"
		}
		if x := e.Event.ReplyDone; x != nil {
			said = x.Said == "A heat pump moves heat."
		}
	}
	if !tool || !said {
		t.Fatalf("tool %v, said %v:\n%s", tool, said, strings.Join(lines, "\n"))
	}

	lines = printed(t, func() error { return ask(sock, "again", 5*time.Second, 300*time.Millisecond, false) })
	<-p.typed
	sc := bufio.NewScanner(strings.NewReader(strings.Join(lines, "\n")))
	var plain []string
	for sc.Scan() {
		plain = append(plain, strings.Join(strings.Fields(sc.Text())[1:], " "))
	}
	if len(plain) != 3 || plain[0] != "again" || !strings.HasPrefix(plain[1], "CALLS web_search") || plain[2] != "NINA A heat pump moves heat." {
		t.Fatalf("the person's lines: %q", lines)
	}
}
