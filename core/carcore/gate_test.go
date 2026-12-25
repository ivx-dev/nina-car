package carcore

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/nina-ai-dev/nina-core/core"
	"github.com/nina-ai-dev/nina-core/dialoguegate"

	"github.com/nina-ai-dev/nina-car/core/carcore/port"
)

// Her gate hears every turn; a person's words go to her open question first, and when they answer it the turn is
// spent before her rules are told (so nothing else is done on it) and what became of it is put beside the turn. Her
// own turns and notes answer nothing.
func TestAPersonsTurnGoesToHerOpenQuestionFirst(t *testing.T) {
	events := make(chan map[string]any, 8)
	var seen, log []string
	answers := map[string]string{"Yes.": "Done on the yes: begin the music."}
	events <- map[string]any{"ev": "turn", "turn": "1", "text": "Yes."}
	events <- map[string]any{"ev": "turn", "turn": "2", "text": "NOTE (info) a timer rang", "note": true}
	events <- map[string]any{"ev": "reply_done", "said": "Okay."}
	events <- map[string]any{"ev": "turn", "turn": "3", "text": "What is playing?"}
	close(events)
	followTurns(context.Background(), events,
		func(e map[string]any) { seen = append(seen, fmt.Sprint(e["ev"])) },
		func(became string) bool { log = append(log, "spend "+became); return true },
		func(via, words string, taken func()) (bool, string) {
			log = append(log, "asked "+via+" "+words)
			became, ok := answers[words]
			if ok {
				taken()
			}
			return ok, became
		},
		func(key, line string) { log = append(log, "know "+key+" "+line) })
	if got := strings.Join(seen, " "); got != "turn turn reply_done turn" {
		t.Errorf("her gate saw %q", got)
	}
	want := []string{"asked " + core.ViaRoom + " Yes.", "spend ", "spend Done on the yes: begin the music.",
		"know answer Their answer to your question: Done on the yes: begin the music.",
		"asked " + core.ViaRoom + " What is playing?", "know answer "}
	if !reflect.DeepEqual(log, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(log, "\n"), strings.Join(want, "\n"))
	}
}

// Every tool her voice has is behind her gate: a deed's declaration asks for the act and the person's words, and with
// no person's turn the call is refused before anybody is asked. A test's tools (no gate) are as they are.
func TestHerVoicesToolsAreBehindHerGate(t *testing.T) {
	called := 0
	tool := port.VoiceTool{Name: "radio_play", Parameters: map[string]any{"type": "object", "properties": map[string]any{}},
		Call: func(context.Context, map[string]any) (string, string) { called++; return "done", "" }}
	gate := port.NewGate(func(string, string, any) {}, nil)
	ts := pluginTools(gate, []port.VoiceTool{tool})
	props := ts.Decls[0].FunctionDeclarations[0].ParametersJsonSchema.(map[string]any)["properties"].(map[string]any)
	for _, name := range []string{"act", dialoguegate.SaidTo, "evidence"} {
		if props[name] == nil {
			t.Errorf("its declaration has no %s", name)
		}
	}
	args := map[string]any{"act": "request", "evidence": "play something", dialoguegate.SaidTo: dialoguegate.AddressedHer}
	if r := ts.Funcs["radio_play"](context.Background(), args); called != 0 || r["status"] != "refused" {
		t.Errorf("with nobody's turn: called %d, %v", called, r)
	}
	gate.G.Observe(map[string]any{"ev": "turn", "turn": "1", "text": "Play something."})
	if r := ts.Funcs["radio_play"](context.Background(), args); called != 1 || r["status"] != "done" {
		t.Errorf("CONTROL, in a person's turn: called %d, %v", called, r)
	}
	plain := pluginTools(nil, []port.VoiceTool{tool})
	if r := plain.Funcs["radio_play"](context.Background(), nil); called != 2 || r["status"] != "done" {
		t.Errorf("with no gate: called %d, %v", called, r)
	}
}

// A TURN WHOSE BEGINNING HER MICROPHONE MISSED (sound: missed_start, said by her dialogue on the turn's event): the
// event goes to her gate whole, and her log's claim for a deed asked in that turn says so. THE DEED IS DONE AS TODAY:
// the fact is counted before anything decides by it (ivx-controller, 25 December 2026: 'measure before it decides').
// CONTROL: the next turn, heard whole: its claim does not carry the word.
func TestHerLogSaysWhichDeedWasAskedInATurnCutAtItsBeginning(t *testing.T) {
	called := 0
	tool := port.VoiceTool{Name: "hvac_set", Parameters: map[string]any{"type": "object", "properties": map[string]any{}},
		Call: func(context.Context, map[string]any) (string, string) { called++; return "done", "" }}
	var claims []map[string]any
	gate := port.NewGate(func(kind, _ string, data any) {
		if kind == "claim" {
			claims = append(claims, data.(map[string]any))
		}
	}, nil)
	ts := pluginTools(gate, []port.VoiceTool{tool})
	events := make(chan map[string]any, 2)
	done := make(chan struct{})
	seen := make(chan struct{}, 2)
	go func() {
		defer close(done)
		followTurns(context.Background(), events, func(e map[string]any) { gate.G.Observe(e); seen <- struct{}{} },
			func(string) bool { return true },
			func(string, string, func()) (bool, string) { return false, "" }, func(string, string) {})
	}()
	turn := func(e map[string]any) { events <- e; <-seen }
	turn(map[string]any{"ev": "turn", "turn": "1", "text": "side to 18 degrees please", "missed_start": true})
	args := func(words string) map[string]any {
		return map[string]any{"act": "request", "evidence": words, dialoguegate.SaidTo: dialoguegate.AddressedHer}
	}
	if r := ts.Funcs["hvac_set"](context.Background(), args("side to 18 degrees please")); called != 1 || r["status"] != "done" {
		t.Errorf("the cut turn's deed: called %d, %v", called, r)
	}
	turn(map[string]any{"ev": "turn", "turn": "2", "text": "and the fan a little lower"})
	if r := ts.Funcs["hvac_set"](context.Background(), args("and the fan a little lower")); called != 2 || r["status"] != "done" {
		t.Errorf("the whole turn's deed: called %d, %v", called, r)
	}
	close(events)
	<-done
	if len(claims) != 2 || claims[0]["missed_start"] != true {
		t.Fatalf("her log's claims: %v", claims)
	}
	if _, said := claims[1]["missed_start"]; said {
		t.Errorf("CONTROL: the whole turn's claim carries the word: %v", claims[1])
	}
}

// Her core in the car has the car's table of seats: without one her rules are told nobody's role with a yes, and no
// yes counts (port: TestInTheCarAsItIsTheSpeakersYesCounts has both).
func TestHerCoreInTheCarHasTheCarsSeats(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	url, _ := systemMind(t)
	car, err := Open(ctx, Options{Home: carHome(t, url, ""), Grpc: "unix:" + socket(t)})
	if err != nil {
		t.Fatal(err)
	}
	if s := car.K.Cfg.Seats; s == nil || s.RoleAt("") != core.Owner || s.RoleAt("rear left") != core.Guest {
		t.Errorf("her core's seats: %+v", s)
	}
}
