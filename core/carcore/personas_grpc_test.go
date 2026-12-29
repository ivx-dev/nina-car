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

// IN A CAR WITH HER MOODS A STAND-IN'S HELD MOOD IS ITS OWN, AND NINA'S LOOK STAYS HERS (the fence: "a stand-in's
// moods must not change what Nina's own look/temperament settings do when she is back"). Her real core and her real
// rules: Elio stands in and his mood is held: her core has it and her log's row of the mood names him; Nina's own
// hold stays none. Nina back: her own hold is what the person sets for her, and his is still kept for him.
// CONTROL: a car as it ships (no temperament's file): the action is not taken and her log has no mood of anybody.
func TestInACarAStandInsHeldMoodIsItsOwnAndNinasLookStaysHers(t *testing.T) {
	root := t.TempDir()
	dir := persona(t, root, "elio", "Elio", "Enceladus", elioMD, false)
	os.WriteFile(filepath.Join(dir, "temperament.yaml"), []byte(elioTemperament), 0o644)
	for _, with := range []bool{true, false} {
		standIn(t, "PARKED")
		home := startHome(t)
		o := Options{Home: home, Personas: []string{root}}
		if with {
			o.Temperament = temperamentFile(t, madeUpTemperament)
		}
		runningWith(t, o, func(car *Car) {
			car.who.mu.Lock()
			car.who.d = becomes{car.who.d} // the test's text mind cannot become somebody else (fsttm-live): here it can
			car.who.mu.Unlock()
			if ok, err := car.who.Action("persona", "elio"); !ok || err != nil {
				t.Fatalf("moods %v: persona elio: %v %v", with, ok, err)
			}
			ok, err := car.who.Action("persona_hold", "elio calm")
			if !with {
				if ok {
					t.Errorf("CONTROL: a car as it ships took persona_hold: %v", err)
				}
				time.Sleep(2500 * time.Millisecond) // two beats: nobody's mood
				if r := moodRows(t, home); len(r) != 0 {
					t.Errorf("CONTROL: a car as it ships has a mood in her log: %v", r)
				}
				return
			}
			if !ok || err != nil {
				t.Fatalf("persona_hold elio calm: %v %v", ok, err)
			}
			if his, hers := car.K.HeldMood("elio"), car.K.HeldMood(""); his != "calm" || hers != "" {
				t.Fatalf("held: his %q, Nina's %q", his, hers)
			}
			named := false
			for end := time.Now().Add(10 * time.Second); time.Now().Before(end) && !named; time.Sleep(100 * time.Millisecond) {
				for _, r := range rows(t, home, "persona", "calm") {
					named = named || strings.Contains(r, `"stands_in":"elio"`)
				}
			}
			if !named {
				t.Errorf("her log has no row of his held mood: %v", moodRows(t, home))
			}
			if ok, err := car.who.Action("persona", "nina"); !ok || err != nil {
				t.Fatalf("persona nina: %v %v", ok, err)
			}
			if hers := car.K.HeldMood(""); hers != "" {
				t.Errorf("THE FENCE: Nina is back and her own hold is %q after his", hers)
			}
			if ok, err := car.who.Action("persona_hold", "nina still"); !ok || err != nil || car.K.HeldMood("") != "still" || car.K.HeldMood("elio") != "calm" {
				t.Errorf("Nina's own hold: %v %v: hers %q, his %q", ok, err, car.K.HeldMood(""), car.K.HeldMood("elio"))
			}
		})
	}
}

// becomes: her dialogue with a mind that can become somebody else (the tests' text mind cannot change its system
// prompt, and the Live one is not in a test): the switch goes through; all else is her real dialogue's.
type becomes struct{ personaDialogue }

func (becomes) SetPersona(string, []string, string) error { return nil }
func (becomes) SetVoiceName(string) error                 { return nil }

// IN A RUNNING CORE a person laid in her folders can be chosen without a new start; and those among the car's plugins are
// hers from the first moment.
func TestARunningCoreFindsAPersonInstalled(t *testing.T) {
	names := func(car *Car) string {
		car.who.mu.Lock()
		defer car.who.mu.Unlock()
		var all []string
		for _, b := range car.who.reg.List() {
			all = append(all, b.Name)
		}
		return strings.Join(all, ",")
	}
	standIn(t, "PARKED")
	root := t.TempDir()
	runningWith(t, Options{Home: startHome(t), Personas: []string{root}}, func(car *Car) {
		if names(car) != "nina" {
			t.Fatalf("before: %s", names(car))
		}
		installs(t, root, "elio", "Elio", "Enceladus")
		for deadline := time.Now().Add(15 * time.Second); names(car) != "nina,elio"; time.Sleep(50 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("not found: %s", names(car))
			}
		}
	})
	plugins := installed(t, "The radio.")
	installs(t, plugins, "elio", "Elio", "Enceladus")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	car, err := Open(ctx, Options{Home: startHome(t), Grpc: "unix:" + socket(t), Plugins: []string{plugins}})
	if err != nil {
		t.Fatal(err)
	}
	if names(car) != "nina,elio" {
		t.Fatalf("among the car's plugins: %s", names(car))
	}
}
