package port

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"
)

type lines struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lines) Write(p []byte) (int, error) { l.mu.Lock(); defer l.mu.Unlock(); return l.b.Write(p) }
func (l *lines) String() string              { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

// Each call of a plugin's tool is one line of her node's log (Theia's logger; bugs.md #14): which plugin and tool, the
// names of what was asked and never their values, how it ended, how long it took, and the call's number.
func TestEachToolCallIsALineOfHerLogWithItsValuesHeld(t *testing.T) {
	n := &fakeNode{phase: "RADIO_STOPPED", after: "RADIO_STARTING"}
	l, _ := radioLife(t, n)
	var got lines
	l.a.calls = slog.New(slog.NewTextHandler(&got, nil))
	if st, _ := playIt(l); st != "sent" {
		t.Fatal(st)
	}
	if st, _ := l.a.Call(context.Background(), "radio_gone", map[string]any{"place": "Somewhere 1"}); st != "refused" {
		t.Fatal(st)
	}
	out := strings.Split(strings.TrimSpace(got.String()), "\n")
	if len(out) != 2 {
		t.Fatalf("%d lines:\n%s", len(out), got.String())
	}
	for _, want := range []string{"level=INFO", "call=1", "plugin=" + l.inst.Name, "tool=radio_play", "args=station", "values=[held]", "status=sent", "ms="} {
		if !strings.Contains(out[0], want) {
			t.Errorf("no %q in %s", want, out[0])
		}
	}
	for _, want := range []string{"level=WARN", "call=2", "plugin=\"\"", "tool=radio_gone", "args=place", "status=refused"} {
		if !strings.Contains(out[1], want) {
			t.Errorf("no %q in %s", want, out[1])
		}
	}
	if s := got.String(); strings.Contains(s, "Radio Paradise") || strings.Contains(s, "Somewhere") || strings.Contains(s, "Not done") {
		t.Errorf("a value or her answer's words in the log:\n%s", s)
	}
}
