package carcore

// Day and night from her settings page (appearance.go): the choice in her home, auto by default, kept across her starts;
// a choice that is none refused and nothing kept; the event told at a change only; DayNightMode's two words taken and no
// other; the page sends the path to her, never to her panel, and tells its event. Controls: appearance_controls.py.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type toldEvents struct{ got []map[string]any }

func (t *toldEvents) tell(kind string, data map[string]any) {
	e := map[string]any{"ev": kind}
	for k, v := range data {
		e[k] = v
	}
	t.got = append(t.got, e)
}

func ask(t *testing.T, a *appearance, body string) map[string]any {
	t.Helper()
	status, out := a.answer([]byte(body))
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatalf("%s: answer %q is no JSON", body, out)
	}
	m["_status"] = float64(status)
	return m
}

func TestAppearanceAutoByDefault(t *testing.T) {
	var told toldEvents
	a := openAppearance(filepath.Join(t.TempDir(), "appearance.json"), told.tell)
	if got := ask(t, a, `{"do":"state"}`); got["choice"] != "auto" {
		t.Fatalf("with nothing kept: %v, want auto", got)
	}
	a.told()
	if len(told.got) != 1 || told.got[0]["ev"] != "appearance" || told.got[0]["choice"] != "auto" || told.got[0]["daynight"] != "" {
		t.Fatalf("at her start she told %v", told.got)
	}
}

func TestAppearanceKeptAcrossHerStarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "share", "appearance.json")
	var told toldEvents
	a := openAppearance(path, told.tell)
	if got := ask(t, a, `{"do":"set","choice":"dark"}`); got["done"] != true || got["choice"] != "dark" {
		t.Fatalf("set dark: %v", got)
	}
	if len(told.got) != 1 || told.got[0]["choice"] != "dark" {
		t.Fatalf("a choice kept was told as %v", told.got)
	}
	if got := ask(t, a, `{"do":"set","choice":"dark"}`); got["done"] != true || len(told.got) != 1 {
		t.Fatalf("the same choice again: %v, told %d times, want done and not told again", got, len(told.got))
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("the kept file: %v %v, want mode 0600", fi, err)
	}
	b := openAppearance(path, (&toldEvents{}).tell) // her next start
	if got := ask(t, b, `{"do":"state"}`); got["choice"] != "dark" {
		t.Fatalf("after her restart: %v, want dark", got)
	}
}

func TestAppearanceRefusals(t *testing.T) {
	path := filepath.Join(t.TempDir(), "appearance.json")
	var told toldEvents
	a := openAppearance(path, told.tell)
	if got := ask(t, a, `{"do":"set","choice":"sepia"}`); got["done"] != false || got["reason"] == "" {
		t.Fatalf("a choice that is none: %v, want done false with a reason", got)
	}
	if _, err := os.Stat(path); err == nil || len(told.got) != 0 {
		t.Fatal("a choice that is none was kept or told")
	}
	if got := ask(t, a, `{"do":"paint"}`); got["error"] == nil || got["_status"] != float64(400) {
		t.Fatalf("a question that is none: %v", got)
	}
	if got := ask(t, a, `not json`); got["error"] == nil {
		t.Fatalf("no JSON: %v", got)
	}
	os.WriteFile(path, []byte(`{"choice":"sepia"}`), 0o600)
	if got := ask(t, openAppearance(path, told.tell), `{"do":"state"}`); got["choice"] != "auto" {
		t.Fatalf("a kept word that is none: %v, want auto", got)
	}
}

func TestAppearanceNotKeptIsSaid(t *testing.T) {
	dir := t.TempDir()
	block := filepath.Join(dir, "file")
	os.WriteFile(block, nil, 0o600) // a file where her folder should be: nothing can be written under it
	var told toldEvents
	a := openAppearance(filepath.Join(block, "appearance.json"), told.tell)
	if got := ask(t, a, `{"do":"set","choice":"light"}`); got["done"] != false || got["reason"] == "" {
		t.Fatalf("a choice that cannot be kept: %v, want done false and why", got)
	}
	if got := ask(t, a, `{"do":"state"}`); got["choice"] != "auto" || len(told.got) != 0 {
		t.Fatalf("after a choice not kept: %v, told %v", got, told.got)
	}
}

func TestAppearanceSensesDayAndNight(t *testing.T) {
	var told toldEvents
	a := openAppearance(filepath.Join(t.TempDir(), "a.json"), told.tell)
	a.sense("DAY")
	a.sense("DAY")
	a.sense("dusk")
	a.sense("NIGHT")
	if len(told.got) != 2 || told.got[0]["daynight"] != "day" || told.got[1]["daynight"] != "night" {
		t.Fatalf("DAY, DAY, dusk, NIGHT told as %v, want day then night", told.got)
	}
	if told.got[1]["choice"] != "auto" {
		t.Fatalf("the event lacks the choice: %v", told.got[1])
	}
	// one who listens later reads it in the state: the event is not kept for a stream that begins after it
	if got := ask(t, a, `{"do":"state"}`); got["daynight"] != "night" || got["choice"] != "auto" {
		t.Fatalf("the state after NIGHT: %v, want daynight night", got)
	}
	if got := ask(t, openAppearance(filepath.Join(t.TempDir(), "b.json"), told.tell), `{"do":"state"}`); got["daynight"] != "" {
		t.Fatalf("the state before any DayNightMode: %v, want daynight empty", got)
	}
}

func TestAppearanceIsTheCarsOwnPath(t *testing.T) {
	var told toldEvents
	look := openAppearance(filepath.Join(t.TempDir(), "a.json"), told.tell)
	asked := 0
	p := &settingsPage{log: func(string, map[string]any) {}, look: look,
		call: func(context.Context, string, string, []byte) (int, []byte, error) {
			asked++
			return 200, []byte(`{}`), nil
		}}
	status, out := p.answer(context.Background(), "/api/appearance", []byte(`{"do":"state"}`))
	if status != 200 || asked != 0 || string(out) != `{"choice":"auto","daynight":""}` {
		t.Fatalf("%d %s, her panel asked %d times", status, out, asked)
	}
	if ev := p.event(map[string]any{"ev": "appearance", "choice": "dark", "daynight": "night"}); ev == nil || ev.Name != "ev" {
		t.Fatal("the appearance event is not told to the page")
	}
}
