package port

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	nlog "github.com/nina-ai-dev/nina-core/log"
)

// What a plugin's tool is to a routine, and whether it can be asked now; nothing of it reaches the plugin.
func TestAToolAsAStep(t *testing.T) {
	n := &fakeNode{phase: "RADIO_STOPPED", after: "RADIO_PLAYING"}
	l, h := radioLife(t, n)
	a := l.a
	s, ok := a.StepOf("radio_play")
	if !ok || s.Title != l.inst.Title || s.Rules != l.inst.Rules() || s.Verb != "RADIO_PLAY" || s.Read {
		t.Errorf("a deed: %+v %v", s, ok)
	}
	// what it is to her agency is known from its rules, by those two words
	if d, known := h.k.PackageDeeds(s.Rules, s.Verb); !known || len(d) != 1 || d[0].Class != "music" {
		t.Errorf("the deed of %s: %v %v", s.Verb, d, known)
	}
	if s, ok := a.StepOf("radio_now"); !ok || !s.Read || s.Rules != "" {
		t.Errorf("a read: %+v %v", s, ok)
	}
	if a.TitleOf(l.inst.Name) != l.inst.Title || a.TitleOf(strings.ToUpper(l.inst.Title)) != l.inst.Title || a.TitleOf("sauna") != "" {
		t.Errorf("titles: %q %q", a.TitleOf(l.inst.Name), a.TitleOf("sauna"))
	}
	if air, _ := airLife(t, &airNode{}); true { // the thing it is about, as its plugin declares it
		if s, _ := air.a.StepOf("air_set"); s.Thing != "zone" {
			t.Errorf("a deed on a zone: %+v", s)
		}
	}
	if _, ok := a.StepOf("sauna_on"); ok {
		t.Error("a tool that nobody has is a step")
	}
	play := map[string]any{"station": "jazz"}
	if no := a.StepNow("radio_play", play); no != "" {
		t.Errorf("it is there: %s", no)
	}
	if no := a.StepNow("radio_play", map[string]any{"station": "jazz", "loudness": 3}); !strings.Contains(no, "does not fit") {
		t.Errorf("a call that its request has not: %q", no)
	}
	if no := a.StepNow("sauna_on", nil); !strings.Contains(no, "nothing installed in this car has sauna_on") {
		t.Errorf("a tool that nobody has: %q", no)
	}
	a.mu.Lock()
	a.off = []string{l.inst.Name}
	a.mu.Unlock()
	if no := a.StepNow("radio_play", play); !strings.Contains(no, "is switched off") {
		t.Errorf("switched off: %q", no)
	}
	a.mu.Lock()
	p := a.byTool["radio_play"]
	a.off, p.live = nil, nil
	a.mu.Unlock()
	if no := a.StepNow("radio_play", play); !strings.Contains(no, "is not running") {
		t.Errorf("not there: %q", no)
	}
	if n.made("RadioPlay") != 0 {
		t.Error("the plugin was asked")
	}
}

// A step is asked as a standing deed, by nobody; the car's screen stays as it is; and what the routine may not do is asked
// of no plugin. CONTROL: the same deed asked by her voice is a person's, and brings the plugin's page.
func TestAStepIsAStandingDeed(t *testing.T) {
	l, s, _ := withScreen(t, &fakeNode{phase: "RADIO_STOPPED", after: "RADIO_PLAYING"}, Attention{})
	roles := func() (out []string) {
		l.a.cfg.Core.Log.Read(context.Background(), 0, func(e nlog.Event) error {
			var d struct{ Role string }
			if json.Unmarshal(e.Data, &d) == nil && e.Kind == "package-call" {
				out = append(out, d.Role)
			}
			return nil
		}, "ontology")
		return out
	}
	may := func() string { return "" }
	if st, text := l.a.DoStep(context.Background(), "radio_play", map[string]any{"station": "jazz"}, time.Second, may); st != "sent" && st != "done" {
		t.Fatal(st, text)
	}
	settledAttention(t, l.a)
	if got := s.all(); len(got) != 0 {
		t.Errorf("a step turned the screen: %v", got)
	}
	if st, text := l.a.Call(context.Background(), "radio_stop", map[string]any{}); st != "done" && st != "sent" {
		t.Fatal(st, text)
	}
	settledAttention(t, l.a)
	if got := s.all(); len(got) != 1 {
		t.Errorf("CONTROL: her voice's deed brought %v", got)
	}
	if got := strings.Join(roles(), " "); !strings.HasPrefix(got, "standing ") || strings.HasSuffix(got, "standing") {
		t.Errorf("who asked, the step and then her voice: %q", got)
	}
	if st, text := l.a.DoStep(context.Background(), "radio_play", map[string]any{"station": "jazz"}, time.Second, func() string { return "not this" }); st != "refused" || text != "not this" {
		t.Errorf("a step that a routine may not do: %s %q", st, text)
	}
}

// Her car started a moment ago and the plugin has not attached yet: the step waits for it, and no longer than it may.
func TestAStepWaitsForItsPlugin(t *testing.T) {
	n := &fakeNode{phase: "RADIO_STOPPED", after: "RADIO_PLAYING"}
	l, _ := radioLife(t, n)
	a, p := l.a, l.a.byTool["radio_play"]
	put := func(l *life) { a.mu.Lock(); p.live = l; a.mu.Unlock() }
	put(nil)
	time.AfterFunc(600*time.Millisecond, func() { put(l) })
	asked := false
	may := func() string { asked = a.ready("radio_play"); return "" }
	began := time.Now()
	if st, text := a.DoStep(context.Background(), "radio_play", map[string]any{"station": "jazz"}, 10*time.Second, may); st != "sent" && st != "done" {
		t.Fatal(st, text)
	}
	if took := time.Since(began); took < 500*time.Millisecond || took > 5*time.Second || !asked {
		t.Errorf("done after %v, whether it may asked with the plugin there: %v", took, asked)
	}
	put(nil)
	if st, text := a.DoStep(context.Background(), "radio_play", map[string]any{"station": "jazz"}, 300*time.Millisecond, may); st != "refused" || !strings.Contains(text, "is not running") {
		t.Errorf("one that never came: %s %q", st, text)
	}
	if n.made("RadioPlay") != 1 {
		t.Errorf("asked %d times", n.made("RadioPlay"))
	}
}

// A standing call can still be waiting for its effect when the driver
// asks for the opposite. Only the newer call can own the next reading.
func TestDriverOvertakesARunningRoutine(t *testing.T) {
	for _, stop := range []bool{false, true} {
		n := &fakeNode{phase: "RADIO_STOPPED", after: "RADIO_STARTING"}
		l, h := radioLife(t, n)
		if st, text := l.a.DoStep(context.Background(), "radio_play", map[string]any{"station": "jazz"}, time.Second, func() string { return "" }); st != "sent" {
			t.Fatal(st, text)
		}
		want, stops := `"status":"confirmed"`, 0
		if stop {
			if st, text := l.a.Call(context.Background(), "radio_stop", nil); st != "done" {
				t.Fatal(st, text)
			}
			want, stops = `"status":"unknown"`, 1
		} else {
			n.set("RADIO_PLAYING", "")
			l.look()
		}
		if got := h.settled(t, time.Second); !strings.Contains(got, want) || n.made("RadioPlay") != 1 || n.made("RadioStop") != stops || h.aloud() != "" {
			t.Errorf("driver stopped %v: settlement %s, plays %d stops %d, said %q", stop, got, n.made("RadioPlay"), n.made("RadioStop"), h.aloud())
		}
	}
}
