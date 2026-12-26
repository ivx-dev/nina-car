package carcore

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

// asked: a stand-in for her panel that keeps what it was asked.
type asked struct {
	calls  [][3]string
	status int
	out    string
	err    error
}

func (a *asked) call(_ context.Context, method, path string, body []byte) (int, []byte, error) {
	a.calls = append(a.calls, [3]string{method, path, string(body)})
	return a.status, []byte(a.out), a.err
}

func pageOn(a *asked) (*settingsPage, *[]map[string]any) {
	var logged []map[string]any
	return &settingsPage{start: "s1", call: a.call, log: func(_ string, d map[string]any) { logged = append(logged, d) }}, &logged
}

func errorOf(t *testing.T, body []byte) string {
	t.Helper()
	var m map[string]string
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("no JSON: %s", body)
	}
	return m["error"]
}

// THE CAR'S THREE LISTS. A page asks her panel in a car only what a car has: her state, the actions and the
// preferences on the car's lists. Anything else is answered 404 in her panel's own form before her panel hears of
// it: a path of her panel that is no page's in a car (a guest's pass, her screen, her sound), an action of a card the
// car does not show, a preference that is not the page's. What is on the lists reaches her panel as the page sent it.
func TestTheSettingsPageAsksHerPanelOnlyWhatACarHas(t *testing.T) {
	a := &asked{status: 200, out: `{"awake":true}`}
	p, logged := pageOn(a)
	ctx := context.Background()
	for _, c := range []struct{ path, body, why string }{
		{"/api/guest", `{"scope":"all"}`, "not in the car"},
		{"/api/screen", `{"page":"home"}`, "not in the car"},
		{"/api/audio", ``, "not in the car"},
		{"/api/events", ``, "not in the car"},
		{"/api/conversation", ``, "not in the car"},
		{"/api/state", `{"x":1}`, "not in the car"}, // her state is read, never written
		{"/api/do", ``, "not in the car"},
		{"/api/do", `{"action":"setup_value","arg":"a key"}`, "not in the car yet (setup_value)"},
		{"/api/do", `{"action":"plugin_install","arg":"x"}`, "not in the car yet (plugin_install)"},
		{"/api/do", `{"action":"backup_restore","arg":"x"}`, "not in the car yet (backup_restore)"},
		{"/api/do", `{"action":"look","arg":"calm"}`, "not in the car yet (look)"},
		{"/api/do", `{"action":"greet","arg":"on"}`, "not in the car yet (greet)"},
		{"/api/do", `{"action":"persona_hold","arg":"teodor calm"}`, "not in the car yet (persona_hold)"},
		{"/api/do", `{"action":"task_models","arg":"m"}`, "not in the car yet (task_models)"},
		{"/api/do", `{"action":"type","arg":"open the windows"}`, "not in the car yet (type)"},
		{"/api/do", `not json`, "not in the car yet ()"},
		{"/api/prefs", `{"mic":false}`, "not in the car yet (mic)"},
		{"/api/prefs", `{"noise_filter":true,"voice":false}`, "not in the car yet (voice)"},
	} {
		status, body := p.answer(ctx, c.path, []byte(c.body))
		if status != 404 || errorOf(t, body) != c.why {
			t.Errorf("%s %s: %d %s, want 404 %q", c.path, c.body, status, body, c.why)
		}
	}
	if len(a.calls) != 0 {
		t.Fatalf("her panel was asked what a car has not: %v", a.calls)
	}
	if len(*logged) != 18 {
		t.Errorf("her log has %d refusals, want 18: %v", len(*logged), *logged)
	}
	for _, d := range *logged { // what was refused, never what it carried
		if b, _ := json.Marshal(d); strings.Contains(string(b), "a key") || strings.Contains(string(b), "open the windows") {
			t.Errorf("her log keeps what a refused call carried: %s", b)
		}
	}
	for _, c := range []struct{ path, body, method string }{
		{"/api/do", `{"action":"dnd","arg":"on"}`, "POST"},
		{"/api/do", `{"action":"dnd_spans","arg":"[]"}`, "POST"},
		{"/api/prefs", `{"noise_filter":true}`, "POST"},
		{"/api/prefs", `{"bubble":1.5}`, "POST"},
		{"/api/do", `{"action":"louder","arg":""}`, "POST"},
		{"/api/do", `{"action":"quieter","arg":""}`, "POST"},
		{"/api/do", `{"action":"sample","arg":""}`, "POST"},
		{"/api/do", `{"action":"bubble_here","arg":"1.2"}`, "POST"},
		{"/api/do", `{"action":"bubble_reset","arg":""}`, "POST"},
	} {
		a.calls = nil
		status, body := p.answer(ctx, c.path, []byte(c.body))
		if status != 200 || string(body) != a.out || len(a.calls) != 1 || a.calls[0] != [3]string{c.method, c.path, c.body} {
			t.Errorf("%s %s: %d %s, her panel asked %v", c.path, c.body, status, body, a.calls)
		}
	}
	// her panel's own refusal comes as it is: its status, its words
	a.status, a.out = 400, `{"error":"dnd: on or off, not \"later\""}`
	if status, body := p.answer(ctx, "/api/do", []byte(`{"action":"dnd","arg":"later"}`)); status != 400 || string(body) != a.out {
		t.Errorf("her panel's refusal: %d %s", status, body)
	}
	// longer than the model's answer may be: 413, never a part of it
	a.status, a.out = 200, `{"long":"`+strings.Repeat("x", pageBodyMost)+`"}`
	if status, body := p.answer(ctx, "/api/do", []byte(`{"action":"dnd","arg":"on"}`)); status != 413 || errorOf(t, body) != "too long for the car" {
		t.Errorf("an answer past the bound: %d %.60s", status, body)
	}
	// her panel has not started: the page is told so and asks again
	a.err = errors.New("the panel has not started")
	if status, body := p.answer(ctx, "/api/state", nil); status != 503 || errorOf(t, body) != "the panel has not started" {
		t.Errorf("before her panel: %d %s", status, body)
	}
}

// Of her state a car sends the facts the page's cards read, and of her settings the parts a car has. What a home's
// Nina keeps beside them (a marketplace, backups, her setup's steps, a messenger's groups, an account) is not sent,
// though her panel has it; her preferences, their choices and her status go as they are.
func TestTheSettingsPageSendsOfHerStateWhatACarHas(t *testing.T) {
	a := &asked{status: 200, out: `{"prefs":{"mic":true,"noise_filter":false},"choices":{"noise_filter":["on","off"]},
		"status":{"awake":true},"through":7,"run":"r1","facts":{
		"settings":{"ev":"settings","name":"","persona":"","dnd":{"on":true,"spans":[]},"greet":false,
			"market":{"available":[{"name":"personality","shipped":true}]},"plugins":[{"name":"weather"}],"backups":[{"at":1}],
			"setup":{"steps":["key"]},"whatsapp":{"linked":true},"whatsapp_show":["Office"],"still":true,
			"account":"somebody@example.org","task_models":{"active":["m"]}},
		"personas":{"ev":"personas","ts":3,"personas":[{"name":"nina","said":"Nina","stands_in":false,"here":false},
			{"name":"elio","said":"Elio","stands_in":true,"here":true,"voice":"Enceladus","credit":"c","face":"/x/personas/elio/car"}]},
		"screen":{"page":"home"},"narration":{"on":true},"panel":{"grpc":"unix:/x"}}}`}
	p, _ := pageOn(a)
	status, body := p.answer(context.Background(), "/api/state", nil)
	if status != 200 {
		t.Fatalf("her state: %d %s", status, body)
	}
	var st struct {
		Prefs, Choices, Status map[string]any
		Through                float64
		Run                    string
		Facts                  map[string]map[string]any
		Does                   []string
	}
	if err := json.Unmarshal(body, &st); err != nil {
		t.Fatal(err)
	}
	if st.Prefs["mic"] != true || st.Choices["noise_filter"] == nil || st.Status["awake"] != true || st.Through != 7 || st.Run != "r1" {
		t.Errorf("her preferences, choices, status and numbers are not as her panel gave them: %s", body)
	}
	var facts, parts []string
	for k := range st.Facts {
		facts = append(facts, k)
	}
	for k := range st.Facts["settings"] {
		parts = append(parts, k)
	}
	if !sameSet(facts, "settings", "personas") {
		t.Errorf("the facts a car sends: %v", facts)
	}
	// who can be here, in the form Live's card reads: list and active; the car's own form (personas, here, a face's
	// folder on this machine) is her view's and is not the page's
	who := st.Facts["personas"]
	list, _ := who["list"].([]any)
	if who["active"] != "elio" || who["personas"] != nil || who["ev"] != "personas" || who["ts"] != 3.0 || len(list) != 2 {
		t.Fatalf("who is here for Live's card: %v", who)
	}
	if nina, elio := list[0].(map[string]any), list[1].(map[string]any); nina["name"] != "nina" || nina["said"] != "Nina" || nina["stands_in"] != false ||
		elio["name"] != "elio" || elio["stands_in"] != true || elio["voice"] != "Enceladus" || elio["here"] != nil || elio["face"] != nil {
		t.Errorf("who can be here: %v", list)
	}
	// what she does from the page in this car, by name: the page shows the rows that work
	if !sameSet(st.Does, "dnd", "dnd_spans", "persona", "persona_voice", "persona_attire", "noise_filter", // her wake word is no choice in a car (wake.go)
		"bubble", "bubble_here", "bubble_reset", "louder", "quieter", "sample") {
		t.Errorf("what she does in a car: %v", st.Does)
	}
	if !sameSet(parts, "ev", "name", "persona", "dnd", "greet", "task_models", "market") { // market: her core's, the car's own view
		t.Errorf("the parts of her settings a car sends: %v", parts)
	}
	for _, word := range []string{"weather", "example.org", "Office", "backups", "setup", "still", "unix:/x", "/x/personas"} {
		if strings.Contains(string(body), word) {
			t.Errorf("a car's page is sent %q: %s", word, body)
		}
	}
}

func sameSet(got []string, want ...string) bool {
	if len(got) != len(want) {
		return false
	}
	has := map[string]bool{}
	for _, g := range got {
		has[g] = true
	}
	for _, w := range want {
		if !has[w] {
			return false
		}
	}
	return true
}

// Of her panel's events the page is told those its cards read, numbered one by one with the page's id and her
// start; her settings with a car's parts alone. An event too long for the model takes its number and is not sent:
// the page sees the gap and reads her state.
func TestTheSettingsPageIsToldItsEventsNumbered(t *testing.T) {
	p, logged := pageOn(&asked{})
	for _, kind := range []string{"turn", "status", "timers", "narration", "screen", ""} {
		if m := p.event(map[string]any{"ev": kind, "text": "x"}); m != nil {
			t.Errorf("an event of kind %q is told to the settings page: %v", kind, m)
		}
	}
	m := p.event(map[string]any{"ev": "settings", "dnd": map[string]any{"on": true}, "greet": true, "market": map[string]any{"x": 1}, "account": "a@b"})
	var e map[string]any
	if m == nil || m.Plugin != settingsPageID || m.Start != "s1" || m.Number != 1 || m.Name != "ev" || json.Unmarshal(m.Body, &e) != nil {
		t.Fatalf("her settings as an event: %v", m)
	}
	if e["ev"] != "settings" || e["greet"] != true || e["market"] == nil || e["account"] != nil || e["dnd"].(map[string]any)["on"] != true {
		t.Errorf("her settings' event for a car: %s", m.Body)
	}
	if m := p.event(map[string]any{"ev": "settings", "greet": false, "dnd": map[string]any{"on": false}}); m == nil || m.Number != 2 || !strings.Contains(string(m.Body), `"on":false`) {
		t.Errorf("her settings again: %v", m)
	}
	if m := p.event(map[string]any{"ev": "settings", "name": strings.Repeat("x", pageBodyMost)}); m != nil {
		t.Errorf("an event past the bound was sent: %d bytes", len(m.Body))
	}
	if m := p.event(map[string]any{"ev": "settings", "greet": false}); m == nil || m.Number != 4 {
		t.Errorf("the event after one that was too long: %v, want number 4 (a gap at 3)", m)
	}
	// who is here, when it changes: in Live's form too
	who := p.event(map[string]any{"ev": "personas", "personas": []map[string]any{{"name": "nina", "said": "Nina", "stands_in": false, "here": true}}})
	if who == nil || who.Number != 5 || !strings.Contains(string(who.Body), `"active":"nina"`) || !strings.Contains(string(who.Body), `"list":[{"name":"nina"`) || strings.Contains(string(who.Body), `"here"`) {
		t.Errorf("who is here as an event: %v", who)
	}
	if len(*logged) != 1 || (*logged)[0]["event"] != "settings" {
		t.Errorf("her log of the one not sent: %v", *logged)
	}
}

// IN A CAR, WITH HER REAL PANEL AND HER REAL CORE: the page's calls are answered by her panel's own handler inside her
// process. Do not disturb switched on the page is kept by her core, reaches her world (the cabin's quiet), and stands
// in her state and in the event her panel tells; its times of day too. An action of Live's that a car has not is
// refused in words, and her panel never hears it.
func TestInACarHerSettingsPageIsAnsweredByHerPanel(t *testing.T) {
	home, rules := startHome(t), []string{shipped(t, true)}
	runningCar(t, home, rules, func(c *Car) {
		p := &settingsPage{start: "s1", call: c.D.PanelCall, log: func(string, map[string]any) {}}
		ctx := context.Background()
		evs, done := c.D.Subscribe()
		defer done()
		type state struct {
			Prefs map[string]any
			Facts struct {
				Settings map[string]any
				Personas map[string]any
			}
		}
		read := func() (st state, raw string) {
			status, body := p.answer(ctx, "/api/state", nil)
			if status != 200 || json.Unmarshal(body, &st) != nil {
				t.Fatalf("her state: %d %s", status, body)
			}
			return st, string(body)
		}
		// her core tells its settings a few seconds after it has its voice (nina-core: SetVoice)
		var st state
		for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
			if st, _ = read(); st.Facts.Settings != nil {
				break
			}
		}
		if st.Facts.Settings == nil || st.Prefs == nil {
			t.Fatalf("her state has no settings of her core's: %+v", st)
		}
		if dnd, _ := st.Facts.Settings["dnd"].(map[string]any); dnd == nil || dnd["on"] != false {
			t.Fatalf("do not disturb before anything: %v", st.Facts.Settings)
		}
		// her own packages as the car has them, in the form Live's Plugins card reads: the one her rules run on, shipped
		// with her at the image's version; no marketplace, nothing installed from one
		market, _ := st.Facts.Settings["market"].(map[string]any)
		available, _ := market["available"].([]any)
		if len(available) != 1 {
			t.Fatalf("her packages in a car: %v", st.Facts.Settings["market"])
		}
		if one := available[0].(map[string]any); one["name"] != "personality" || one["shipped"] != true || one["shipped_version"] == "" || one["shipped_version"] == nil ||
			one["builtin"] != true || one["installed"] != false || one["description"] == "" || one["kind"] != "knowledge" {
			t.Errorf("her personality as the card reads it: %v", one)
		}
		if mk, ok := market["marketplaces"].([]any); !ok || len(mk) != 0 {
			t.Errorf("a marketplace in a car: %v", market["marketplaces"])
		}
		// who is here: she alone where no one who stands in is installed, in the form Live's card reads
		if list, _ := st.Facts.Personas["list"].([]any); len(list) != 1 || st.Facts.Personas["active"] != list[0].(map[string]any)["name"] {
			t.Errorf("who is here, to the page: %v", st.Facts.Personas)
		}
		do := func(action, arg string) (uint32, string) {
			b, _ := json.Marshal(map[string]string{"action": action, "arg": arg})
			status, body := p.answer(ctx, "/api/do", b)
			return status, string(body)
		}
		if status, body := do("dnd", "on"); status != 200 {
			t.Fatalf("do not disturb on: %d %s", status, body)
		}
		// her state carries her core's settings event, which her panel hears a moment after the action is answered:
		// a read is given that moment (the long run of 45b40b4 read before it and failed here once)
		settled := func(ok func(dnd map[string]any) bool) (string, bool) {
			raw := ""
			for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
				var st state
				st, raw = read()
				if dnd, _ := st.Facts.Settings["dnd"].(map[string]any); dnd != nil && ok(dnd) {
					return raw, true
				}
			}
			return raw, false
		}
		if raw, ok := settled(func(dnd map[string]any) bool { return dnd["on"] == true }); !ok {
			t.Errorf("do not disturb after the page's on: %s", raw)
		}
		if p, known := c.K.World.Dom.(interface{ Quiet() (float64, bool) }).Quiet(); !known || p != 1 {
			t.Errorf("the cabin's quiet after the page's on: %v, known %v", p, known)
		}
		told := false // her panel tells it, and the page's event carries it
		for end := time.After(5 * time.Second); !told; {
			select {
			case e := <-evs:
				if m := p.event(e); m != nil && strings.Contains(string(m.Body), `"ev":"settings"`) && strings.Contains(string(m.Body), `"on":true`) {
					told = true
				}
			case <-end:
				t.Fatal("no event of her settings with do not disturb on")
			}
		}
		if status, body := do("dnd", "later"); status != 400 || !strings.Contains(body, "on or off") {
			t.Errorf("a word that is neither: %d %s", status, body)
		}
		// A night that is not this one, whenever the test runs: its day is neither today, yesterday nor tomorrow (a
		// night that holds now keeps the cabin quiet after the page's off, rightly, and the line below read 1 on any
		// weekday after 22:00).
		day := (int(time.Now().Weekday()) + 2) % 7
		if day == 0 {
			day = 1
		}
		if status, body := do("dnd_spans", `[{"name":"Night","from":"22:00","to":"07:00","days":[`+string(rune('0'+day))+`]}]`); status != 200 {
			t.Errorf("the times of day: %d %s", status, body)
		}
		if status, body := do("dnd", "off"); status != 200 {
			t.Errorf("do not disturb off: %d %s", status, body)
		}
		if raw, ok := settled(func(dnd map[string]any) bool {
			spans, _ := dnd["spans"].([]any)
			return dnd["on"] == false && len(spans) == 1
		}); !ok {
			t.Errorf("her settings after the page's changes: %s", raw)
		}
		if p, known := c.K.World.Dom.(interface{ Quiet() (float64, bool) }).Quiet(); !known || p != 0 {
			t.Errorf("the cabin's quiet after the page's off: %v, known %v", p, known)
		}
		// the sound bubble: where she is as loud as recorded until the person says otherwise, and kept
		if st, raw := read(); st.Prefs["bubble"] != 2.0 {
			t.Errorf("the bubble at first: %s", raw)
		}
		if status, body := do("bubble_here", "1"); status != 200 {
			t.Errorf("comfortable at a metre: %d %s", status, body)
		}
		if status, body := do("quieter", ""); status != 200 {
			t.Errorf("quieter: %d %s", status, body)
		}
		if q := c.D.Prefs(); q.Bubble != 0.71 || q.BubbleOffset != 6 || len(q.BubblePoints) != 1 {
			t.Errorf("the bubble after the page's changes: %v m, %v dB at 1 m, %v", q.Bubble, q.BubbleOffset, q.BubblePoints)
		}
		if status, body := p.answer(ctx, "/api/prefs", []byte(`{"bubble":9}`)); status == 200 {
			t.Errorf("a bubble past its limit: %d %s", status, body)
		}
		if status, body := do("temperament", `{"weights":[1,0,0]}`); status != 404 || !strings.Contains(body, "not in the car yet") {
			t.Errorf("her temperament from a car's page: %d %s", status, body)
		}
		// who is here, from the page: the action reaches her persona host (not the node's "not in the car yet"). This
		// test's mind is a text mind, which cannot take another's character: its own refusal comes back in her
		// panel's words, as the card shows it. (With her voice's mind it is taken: personas_test.go.)
		name, _ := st.Facts.Personas["active"].(string)
		if status, body := do("persona", name); status != 400 || !strings.Contains(body, "this mind cannot change its system prompt") {
			t.Errorf("who is here, chosen on the page (%q): %d %s", name, status, body)
		}
		for _, a := range []string{"plugin_install", "plugin_uninstall", "plugin_enable", "plugin_market_add", "plugin_market_update"} {
			if status, body := do(a, "personality"); status != 404 || !strings.Contains(body, "not in the car yet") {
				t.Errorf("%s from a car's page: %d %s", a, status, body)
			}
		}
		if status, body := do("persona", "nobody-installed"); status != 400 || !strings.Contains(body, "nobody-installed") {
			t.Errorf("one who is not installed: %d %s", status, body)
		}
	})
	// kept: her log has the settings her core was given (a restart reads them again)
	if got := strings.Join(rows(t, home, "settings", "set"), "\n"); !strings.Contains(got, "Night") {
		t.Errorf("her log does not keep the page's settings: %s", got)
	}
}
