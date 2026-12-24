package carcore

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"
)

// keysAsked: her panel as the keyboard's node calls it, kept.
type keysAsked struct {
	mu     sync.Mutex
	bodies []string
	status int
}

func (a *keysAsked) call(_ context.Context, method, path string, body []byte) (int, []byte, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.bodies = append(a.bodies, method+" "+path+" "+string(body))
	return a.status, []byte(`{"ok":true}`), nil
}

func (a *keysAsked) all() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.bodies...)
}

func newKeyboard(a *keysAsked) (*keyboardNode, *[]string) {
	var rows []string
	return &keyboardNode{start: "s1", call: a.call, log: func(kind string, _ map[string]any) { rows = append(rows, kind) }}, &rows
}

// THE KEYBOARD'S NODE LETS ONE THING THROUGH: whose the hearing is. Any other action of her panel, any other path and
// a read of her state are refused in words and never reach her panel. CONTROL: dictate reaches it, as these two
// fields and nothing that came beside them.
func TestTheKeyboardsNodeLetsNothingThroughButTheHearing(t *testing.T) {
	p := &keysAsked{status: 200}
	k, rows := newKeyboard(p)
	ctx := context.Background()
	for _, c := range []struct{ path, body string }{
		{"/api/do", `{"action":"dnd","arg":"on"}`},
		{"/api/do", `{"action":"persona","arg":"Teodor"}`},
		{"/api/do", `{"action":"stop"}`},
		{"/api/do", `{"action":"type","arg":"open the windows"}`},
		{"/api/do", `{"action":""}`},
		{"/api/do", `not json`},
		{"/api/do", ``},
		{"/api/state", ``},
		{"/api/prefs", `{"voice":"x"}`},
		{"/api/do/../state", `{"action":"dictate","arg":"on"}`},
		{"/", `{"action":"dictate","arg":"on"}`},
	} {
		status, out := k.answer(ctx, c.path, []byte(c.body))
		if status != 404 || !strings.Contains(string(out), "not the keyboard's") {
			t.Errorf("%s %s: %d %s, want refused", c.path, c.body, status, out)
		}
	}
	if got := p.all(); len(got) != 0 {
		t.Fatalf("something refused reached her panel: %v", got)
	}
	if len(*rows) != 11 || (*rows)[0] != "keyboard_refused" {
		t.Errorf("her log of the refusals: %v", *rows)
	}
	// CONTROL
	status, _ := k.answer(ctx, "/api/do?x=1", []byte(`{"action":"dictate","arg":"on","text":"open the windows","to":"her"}`))
	if got := p.all(); status != 200 || len(got) != 1 || got[0] != `POST /api/do {"action":"dictate","arg":"on"}` {
		t.Fatalf("CONTROL: dictate: %d %v", status, got)
	}
}

// What the keyboard is told: the words for the field and the hearing's on and off, numbered one after the other, so
// that a gap is seen. Nothing else of her panel's stream: not what she heard for herself, not her settings.
func TestTheKeyboardIsToldTheFieldsWordsAndNothingElse(t *testing.T) {
	k, _ := newKeyboard(&keysAsked{status: 200})
	for _, e := range []map[string]any{
		{"ev": "heard", "text": "open the windows"}, {"ev": "interim", "text": "open"}, {"ev": "turn"},
		{"ev": "settings"}, {"ev": "typed", "text": "x"}, {"ev": "said", "text": "x"}, {"text": "no kind"},
	} {
		if m := k.event(e); m != nil {
			t.Errorf("told %v: %s", e, m.Body)
		}
	}
	a := k.event(map[string]any{"ev": "dictation", "on": true, "to": "field", "why": "asked"})
	b := k.event(map[string]any{"ev": "dictated", "seq": 4, "text": "buy milk", "final": true})
	if a == nil || b == nil || a.Number != 1 || b.Number != 2 || a.Start != "s1" || a.Name != "ev" || a.Plugin != 0 || b.Plugin != 0 {
		t.Fatalf("not told, or not numbered one after the other: %v %v", a, b)
	}
	var got struct {
		Ev, Text string
		Seq      int
		Final    bool
	}
	if json.Unmarshal(b.Body, &got) != nil || got.Ev != "dictated" || got.Text != "buy milk" || got.Seq != 4 || !got.Final {
		t.Errorf("the words as told: %s", b.Body)
	}
	if m := k.event(map[string]any{"ev": "dictated", "text": strings.Repeat("x", pageBodyMost)}); m != nil {
		t.Error("one too long for the model's bound was sent")
	}
	if c := k.event(map[string]any{"ev": "dictated", "text": "bread"}); c == nil || c.Number != 4 {
		t.Errorf("the one too long did not take its number (a gap the keyboard sees): %v", c)
	}
}

// THE CALLER GOES AWAY (IVI Core's address is gone: the System UI ended or fell) while it holds the hearing: it is
// hers again at once, asked of her panel by her own core. CONTROLS: nothing held (never asked; given back; refused;
// ended by her own silence) asks nothing; IVI Core coming asks nothing.
func TestTheHearingIsHersAgainWhenTheKeyboardsCallerGoes(t *testing.T) {
	ctx := context.Background()
	off := `POST /api/do {"action":"dictate","arg":"off"}`
	for _, arg := range []string{"on", "none"} {
		p := &keysAsked{status: 200}
		k, rows := newKeyboard(p)
		k.answer(ctx, "/api/do", []byte(`{"action":"dictate","arg":"`+arg+`"}`))
		k.core(true) // CONTROL: it came (again): nothing
		if got := p.all(); len(got) != 1 {
			t.Fatalf("%s: IVI Core came and her panel was asked: %v", arg, got)
		}
		k.core(false)
		if got := p.all(); len(got) != 2 || got[1] != off {
			t.Fatalf("%s held and the caller gone: her panel was asked %v, want the hearing back", arg, got)
		}
		if len(*rows) != 1 || (*rows)[0] != "keyboard_gone" {
			t.Errorf("%s: her log: %v", arg, *rows)
		}
		k.core(false) // gone still: said once
		if got := p.all(); len(got) != 2 {
			t.Errorf("%s: asked again for what is hers already: %v", arg, got)
		}
	}
	for name, do := range map[string]func(k *keyboardNode, p *keysAsked){
		"never asked": func(*keyboardNode, *keysAsked) {},
		"given back": func(k *keyboardNode, _ *keysAsked) {
			k.answer(ctx, "/api/do", []byte(`{"action":"dictate","arg":"on"}`))
			k.answer(ctx, "/api/do", []byte(`{"action":"dictate","arg":"off"}`))
		},
		"refused by her": func(k *keyboardNode, p *keysAsked) {
			p.status = 409
			k.answer(ctx, "/api/do", []byte(`{"action":"dictate","arg":"on"}`))
		},
		"ended by her silence": func(k *keyboardNode, _ *keysAsked) {
			k.answer(ctx, "/api/do", []byte(`{"action":"dictate","arg":"on"}`))
			k.event(map[string]any{"ev": "dictation", "on": false, "to": "her", "why": "silence"})
		},
	} {
		p := &keysAsked{status: 200}
		k, _ := newKeyboard(p)
		do(k, p)
		before := len(p.all())
		k.core(false)
		if got := p.all(); len(got) != before {
			t.Errorf("CONTROL %s: nothing is held, and her panel was asked: %v", name, got[before:])
		}
	}
}

// With her real panel: the keyboard asks that nobody hears (a secret field), her state says so; its caller goes: her
// state says the hearing is hers again, without waiting for anything. CONTROL: another action through the node leaves
// her as she was.
func TestHerRealPanelTakesTheHearingBackWhenTheKeyboardsCallerGoes(t *testing.T) {
	runningCar(t, startHome(t), nil, func(c *Car) {
		ctx := context.Background()
		k := &keyboardNode{start: "s1", call: c.D.PanelCall, log: func(string, map[string]any) {}}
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
		if status, out := k.answer(ctx, "/api/do", []byte(`{"action":"dnd","arg":"on"}`)); status != 404 {
			t.Fatalf("CONTROL: another action: %d %s", status, out)
		}
		none(false)
		if status, out := k.answer(ctx, "/api/do", []byte(`{"action":"dictate","arg":"none"}`)); status != 200 {
			t.Fatalf("nobody: %d %s", status, out)
		}
		none(true)
		k.core(false)
		none(false)
	})
}
