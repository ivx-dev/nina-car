package port

import (
	"context"
	"encoding/json"
	"fmt"
	"google.golang.org/protobuf/types/dynamicpb"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nina-ai-dev/nina-core/core"
	"github.com/nina-ai-dev/nina-core/dialoguegate"
	nlog "github.com/nina-ai-dev/nina-core/log"
)

// gatedRadio: the test radio with the car's real director, its tools behind her dialogue gate; said: a person's turn.
func gatedRadio(t *testing.T, n *fakeNode) (l *life, call func(tool string, args map[string]any) map[string]any, said func(words string), verdicts func() string) {
	return gatedRadioWith(t, n, nil)
}

func gatedRadioWith(t *testing.T, n *fakeNode, seats *core.Seats) (l *life, call func(tool string, args map[string]any) map[string]any, said func(words string), verdicts func() string) {
	t.Helper()
	l, _ = radioLifeWith(t, n, seats)
	var recs []string
	g := NewGate(func(kind, _ string, d any) {
		if m, ok := d.(map[string]any); ok && kind == "verdict" {
			recs = append(recs, fmt.Sprint(m["tool"], " ", m["outcome"], " ", m["reason"]))
		}
	}, l.a.cfg.Core.NoDeed)
	funcs := map[string]dialoguegate.ToolFunc{}
	for _, p := range l.a.plugins {
		for _, vt := range l.a.toolsOf(p) {
			_, funcs[vt.Name] = g.Tool(vt)
		}
	}
	turn := 0
	said = func(words string) {
		turn++
		g.G.Observe(map[string]any{"ev": "turn", "turn": fmt.Sprint(turn), "text": words})
	}
	call = func(tool string, args map[string]any) map[string]any { return funcs[tool](context.Background(), args) }
	return l, call, said, func() string { return strings.Join(recs, "; ") }
}

// "What is Radio Paradise?" does not play it. What the turn was goes with the call to her director, and her rules
// leave a deed that a question names; a request in the person's own words plays. Without the gate's arguments, or with
// words nobody said, nothing is asked of anybody. Revisor's finding 2, s-9421bfa0 step 4.
func TestAQuestionAboutTheRadioDoesNotPlayIt(t *testing.T) {
	n := &fakeNode{phase: "RADIO_STOPPED", after: "RADIO_PLAYING"}
	_, call, said, verdicts := gatedRadio(t, n)
	play := func(act, evidence string) map[string]any {
		a := map[string]any{"station": "Radio Paradise", dialoguegate.SaidTo: dialoguegate.AddressedHer}
		if act != "" {
			a["act"] = act
		}
		if evidence != "" {
			a["evidence"] = evidence
		}
		return call("radio_play", a)
	}
	for _, c := range []struct {
		name, words, act, evidence string
		played                     bool
	}{
		{"a question", "What is Radio Paradise?", "question", "What is Radio Paradise?", false},
		{"a statement", "I used to listen to Radio Paradise.", "statement", "Radio Paradise", false},
		{"no act named", "Play Radio Paradise.", "", "Play Radio Paradise", false},
		{"words nobody said", "What a day.", "request", "play Radio Paradise", false},
		{"said to someone else", "Elena, play Radio Paradise.", "request", "play Radio Paradise", false},
		{"a request in their words", "Play Radio Paradise, please.", "request", "Play Radio Paradise", true}, // CONTROL
	} {
		before := n.made("RadioPlay")
		said(c.words)
		var r map[string]any
		if c.name == "said to someone else" {
			r = call("radio_play", map[string]any{"station": "Radio Paradise", "act": c.act, "evidence": c.evidence,
				dialoguegate.SaidTo: dialoguegate.AddressedOther})
		} else {
			r = play(c.act, c.evidence)
		}
		if played := n.made("RadioPlay") > before; played != c.played {
			t.Errorf("%s: played %v, want %v: %v\n%s", c.name, played, c.played, r, verdicts())
		}
	}
}

// A read is no deed: it needs no act and takes no quote, so the words that ask for the state may carry a request too;
// said to someone else it is not hers.
func TestAReadPassesTheGateOnItsAddresseeAlone(t *testing.T) {
	n := &fakeNode{phase: "RADIO_PLAYING"}
	_, call, said, _ := gatedRadio(t, n)
	said("What is playing? And stop it.")
	if r := call("radio_now", map[string]any{dialoguegate.SaidTo: dialoguegate.AddressedHer}); r["status"] != "ok" || n.made("RadioNow") == 0 {
		t.Fatalf("a read: %v", r)
	}
	if r := call("radio_stop", map[string]any{"act": "request", "evidence": "stop it", dialoguegate.SaidTo: dialoguegate.AddressedHer}); r["status"] != "done" || n.made("RadioStop") != 1 {
		t.Fatalf("the request in the same words: %v", r)
	}
	before := n.made("RadioNow")
	said("Elena, what is playing?")
	call("radio_now", map[string]any{dialoguegate.SaidTo: dialoguegate.AddressedOther})
	if n.made("RadioNow") != before {
		t.Errorf("a read on words said to someone else was made")
	}
}

// A request the interpreter read with no words of the person's is held by her rules; a yes that counts makes it, once.
// Revisor's finding 3: before, nothing could release it. Whose yes counts is her rules' (the car's composition takes
// the authority unit: answerer(R)); her core tells them the role of whoever answered from the seat it was heard at.
// (For music a guest's yes counts with her rules too; which role's does not is theirs to say, and not tested here.)
func TestAnUnquotedRequestWaitsForTheYes(t *testing.T) {
	n := &fakeNode{phase: "RADIO_STOPPED", after: "RADIO_PLAYING"}
	l, call, said, verdicts := gatedRadioWith(t, n, &core.Seats{Roles: map[string]string{"driver": core.Owner}})
	k := l.a.cfg.Core
	unquoted := func() map[string]any {
		said("Some music would be nice.")
		return call("radio_play", map[string]any{"station": "Radio Paradise", "act": "request", dialoguegate.SaidTo: dialoguegate.AddressedHer})
	}
	k.HeardFrom("driver")
	if r := unquoted(); n.made("RadioPlay") != 0 || len(k.Asking()) != 1 || !strings.Contains(fmt.Sprint(r["text"]), "Ask the person") {
		t.Fatalf("held: %v, %d calls, asking %v\n%s", r, n.made("RadioPlay"), k.Asking(), verdicts())
	}
	if answered, became := k.ConfirmSays(core.ViaRoom, "Yes."); !answered || n.made("RadioPlay") != 1 || len(k.Asking()) != 0 {
		t.Fatalf("the owner's yes: answered %v %q, %d calls, asking %v", answered, became, n.made("RadioPlay"), k.Asking())
	}
}

// The car as it is today (carcore.UnsensedSeats): nothing senses the seat, a turn is from no seat, and that is the
// owner's: the speaker's yes makes the doubted deed, once. With no table at all (the car before this) her rules were
// told nobody's role and no yes counted: that is the control, and it fails closed.
func TestInTheCarAsItIsTheSpeakersYesCounts(t *testing.T) {
	for _, c := range []struct {
		name  string
		seats *core.Seats
		calls int
	}{
		{"the car's table", &core.Seats{Roles: map[string]string{"": core.Owner}}, 1},
		{"CONTROL: no table", nil, 0},
	} {
		n := &fakeNode{phase: "RADIO_STOPPED", after: "RADIO_PLAYING"}
		l, call, said, _ := gatedRadioWith(t, n, c.seats)
		k := l.a.cfg.Core
		said("Some music would be nice.")
		call("radio_play", map[string]any{"station": "Radio Paradise", "act": "request", dialoguegate.SaidTo: dialoguegate.AddressedHer})
		if len(k.Asking()) != 1 || n.made("RadioPlay") != 0 {
			t.Fatalf("%s: not held: asking %v, %d calls", c.name, k.Asking(), n.made("RadioPlay"))
		}
		answered, became := k.ConfirmSays(core.ViaRoom, "Yes.")
		if !answered || n.made("RadioPlay") != c.calls || strings.Contains(became, "not one that counts") != (c.calls == 0) {
			t.Errorf("%s: answered %v %q, %d calls", c.name, answered, became, n.made("RadioPlay"))
		}
	}
}

// The gate's arguments stand beside a tool's own, and a tool's own field of the same name stays the tool's.
func TestTheGatesArgumentsInADeclaration(t *testing.T) {
	deed := gateArguments(map[string]any{"type": "object", "properties": map[string]any{"station": map[string]any{"type": "string"}},
		"required": []string{"station"}}, true)
	props := deed["properties"].(map[string]any)
	for _, name := range []string{"station", "act", dialoguegate.SaidTo, "evidence", "also"} {
		if props[name] == nil {
			t.Errorf("a deed's declaration has no %s", name)
		}
	}
	if got := fmt.Sprint(deed["required"]); got != "[station act said_to evidence]" {
		t.Errorf("required: %s", got)
	}
	read := gateArguments(nil, false)
	if p := read["properties"].(map[string]any); p[dialoguegate.SaidTo] == nil || p["act"] != nil || p["evidence"] != nil {
		t.Errorf("a read's declaration: %v", p)
	}
	own := gateArguments(map[string]any{"properties": map[string]any{"act": map[string]any{"type": "integer"}}}, true)
	if own["properties"].(map[string]any)["act"].(map[string]any)["type"] != "integer" {
		t.Errorf("a tool's own field was replaced")
	}
}

// What the radio's state says of music reaches her director at each change, whoever caused it. Revisor's finding 4:
// the radio stopped on its screen went on for her until her restart; started there, it never began; its process
// gone while it played, it played on for her. Her own deeds are not told a second time by the state that confirms them.
func TestHerDirectorHearsWhatTheRadiosStateSaysOfMusic(t *testing.T) {
	n := &fakeNode{phase: "RADIO_STOPPED", after: "RADIO_PLAYING"}
	l, h := radioLife(t, n)
	told := func() (out []string) { // what her director was told from the state, in her log
		_ = h.log.Read(context.Background(), 0, func(e nlog.Event) error {
			var d struct {
				Class, Cause string
				Going        bool
				Told         []string
			}
			if e.Kind == "package-going" && json.Unmarshal(e.Data, &d) == nil {
				out = append(out, fmt.Sprintf("%s (%s)", strings.Join(d.Told, " "), d.Cause))
			}
			return nil
		}, "ontology")
		return out
	}
	now := func(what string, want ...string) {
		t.Helper()
		end := time.Now().Add(2 * time.Second)
		for !slices.Equal(told(), want) && time.Now().Before(end) {
			select {
			case f := <-l.a.work:
				f()
			default:
				time.Sleep(10 * time.Millisecond)
			}
		}
		time.Sleep(80 * time.Millisecond) // and nothing more is on its way
		if got := told(); !slices.Equal(got, want) {
			t.Fatalf("%s: her director was told %q, want %q", what, got, want)
		}
	}
	screen := func(phase string) { n.set(phase, ""); l.look() }
	began, ended := "noted(begin,music) (its state)", "noted(end,music) (its state)"

	screen("RADIO_STARTING")
	now("it starts, and nothing goes on yet")
	screen("RADIO_PLAYING")
	now("started on its screen", began)
	screen("RADIO_PLAYING")
	now("the same state again", began)
	screen("RADIO_STOPPED")
	now("stopped on its screen", began, ended)

	if st, text := playIt(l); st != "sent" {
		t.Fatal(st, text)
	}
	if s := h.settled(t, 2*time.Second); !strings.Contains(s, `"status":"confirmed"`) {
		t.Fatalf("her own play: %s", s)
	}
	now("CONTROL: her own play is her deed's to note, and the state that confirms it tells nothing", began, ended)
	l.mu.Lock()
	before, was := l.looks, l.quiet // the last look begun before her stop
	l.mu.Unlock()
	if before <= was {
		t.Fatalf("no look since her play's answer (%d, %d): the test has no read from before her stop alone", before, was)
	}
	if st, text := l.a.Call(context.Background(), "radio_stop", nil); st != "done" {
		t.Fatal(st, text)
	}
	// a read of its state that the follower began before her stop's answer, handed over after it: it says nothing of
	// what goes on (revisor: the radio is silent, and her director would hear that music began)
	playing := dynamicpb.NewMessage(l.pack.State.Reply)
	phase := l.pack.State.Reply.Fields().ByName("phase")
	playing.Set(phase, valueOf(enumValue(phase.Enum(), "RADIO_PLAYING")))
	l.took(before, playing, nil)
	time.Sleep(150 * time.Millisecond) // time for it to be told, before the next read of the state would heal it
	l.look()
	now("her own stop, and a read from before it", began, ended)

	screen("RADIO_PLAYING")
	now("started on its screen again", began, ended, began)
	l.a.mu.Lock()
	l.a.addr(l.a.plugins[1], false) // its process is gone while it plays
	l.a.mu.Unlock()
	now("its process gone", began, ended, began, "noted(end,music) (its plugin is gone (its package was unloaded))")
}

// A class readings.yaml's going names is one the plugin's rules begin or end, or the plugin is not taken.
func TestGoingOfAClassItsRulesDoNotKeep(t *testing.T) {
	_, err := ReadPack(filepath.Join(changed(t, "nina/readings.yaml", "music: {phase: [RadioPhase_RADIO_PLAYING]}", "music: {phase: [RadioPhase_RADIO_LOUD]}"), "nina"))
	if err == nil || !strings.Contains(err.Error(), `going: music: phase has no value "RadioPhase_RADIO_LOUD"`) {
		t.Errorf("a value the state does not have: %v", err)
	}
	other := changed(t, "nina/readings.yaml", "music: {phase: [RadioPhase_RADIO_PLAYING]}", "cooking: {phase: [RadioPhase_RADIO_PLAYING]}")
	p, err := ReadPack(filepath.Join(other, "nina"))
	if err != nil || !slices.Equal(p.Keeps(), []string{"cooking"}) {
		t.Fatalf("the pack alone cannot know her classes: %v %v", err, p)
	}
	if os.Getenv("RADIO_ROOT") != "" {
		t.Skip("the real radio's folder is given: the changed test plugin is not it")
	}
	l, h, why := radioLifeAt(t, &fakeNode{phase: "RADIO_STOPPED"}, nil, filepath.Dir(other))
	if l != nil || !strings.Contains(why, `none of its offers begins or ends "cooking"`) {
		t.Errorf("taken: %v, her log: %q", l != nil, why)
	}
	if err := h.k.PackageGoing("web-radio", "music", false); err == nil || !strings.Contains(err.Error(), "no package") {
		t.Errorf("its rules stayed in her director: %v", err)
	}
	// It runs, and she did not take it: her words for a tool of it say that, and not that it is away and may come
	// back by itself (revisor's finding 10a).
	for _, tool := range []string{"radio_now", "radio_play"} {
		st, text := h.a.Call(context.Background(), tool, map[string]any{"station": "Radio Paradise"})
		if st != "refused" || !strings.Contains(text, "was not taken when it was loaded") || !strings.Contains(text, "cooking") ||
			strings.Contains(text, "may come back") {
			t.Errorf("%s of a plugin whose rules were refused: %s %q", tool, st, text)
		}
	}
	l, h, why = radioLifeAt(t, &fakeNode{phase: "RADIO_STOPPED"}, nil, filepath.Dir(changed(t, "", "", "")))
	if l == nil {
		t.Fatalf("CONTROL: the test plugin as it is, from a copy: %s", why)
	}
	h.a.mu.Lock()
	h.a.addr(h.a.plugins[1], false) // CONTROL: its process away: the words for that
	h.a.mu.Unlock()
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		select {
		case f := <-h.a.work:
			f()
		default:
		}
		if _, text := h.a.Call(context.Background(), "radio_now", nil); strings.Contains(text, "may come back by itself") {
			return
		}
	}
	t.Error("CONTROL: away, and her words do not say that it may come back")
}
