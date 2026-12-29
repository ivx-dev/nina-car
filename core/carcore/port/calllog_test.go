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
// names of what was asked and of a text its length alone, how it ended, how long it took, and the call's number.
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
	for _, want := range []string{"level=INFO", "call=1", "plugin=" + l.inst.Name, "tool=radio_play", "args=station", `values="{\"station\":\"[held 14]\"}"`, "status=sent", "ms="} {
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

// On a test unit (LogValues: the emulator's -log-values) what was asked is written, but places and secrets, at any
// depth, stay held; her answer's words are not written there either. CONTROL: without it every value is held (above).
func TestOnATestUnitTheValuesAreWrittenButPlacesAndSecrets(t *testing.T) {
	n := &fakeNode{phase: "RADIO_STOPPED", after: "RADIO_STARTING"}
	l, _ := radioLife(t, n)
	var got lines
	// without the line's time: its digits are no value of the call (18:24:11.539 holds "1.5", the latitude below)
	l.a.calls = slog.New(slog.NewTextHandler(&got, &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		if a.Key == slog.TimeKey {
			return slog.Attr{}
		}
		return a
	}}))
	l.a.cfg.LogValues = true
	playIt(l)
	l.a.Call(context.Background(), "radio_gone", map[string]any{"volume": 7, "destination": "Somewhere 1", "token": "t-0123",
		"stop": map[string]any{"latitude": 1.5, "name": "a stop"}, "share": map[string]any{"email": "person@example.org", "account": "a-0042"}})
	s := got.String()
	for _, want := range []string{`Radio Paradise`, `\"volume\":7`, `\"destination\":\"[held 11]\"`, `\"token\":\"[held 6]\"`, `\"latitude\":\"[held]\"`, `\"name\":\"a stop\"`} {
		if !strings.Contains(s, want) {
			t.Errorf("no %s in\n%s", want, s)
		}
	}
	for _, no := range []string{"Somewhere", "t-0123", "1.5", "person@", "a-0042", "Not done"} {
		if strings.Contains(s, no) {
			t.Errorf("%q written:\n%s", no, s)
		}
	}
}
