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
	"unicode/utf8"

	ivx "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/ivx_plugin"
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
	if r := unquoted(); n.made("RadioPlay") != 0 || len(k.Asking()) != 1 || !strings.Contains(fmt.Sprint(r["text"]), "exactly this and nothing else: \"May I begin the music") {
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

// A plugin whose pack reads well and whose rules her core then refuses is told so by its Attach's answer, with a
// sentence for a person: "yes" to one she cannot use stood as ready on the Plugins card (claudia's run 1b, s-9421bfa0).
// Her worker loads after the answer is begun, so the answer waits a moment for it; and a yes that is not known is
// not said: until the load is decided she gives no answer, and the node asks again.
func TestAPackRefusedAtLoadIsToldAtItsAttach(t *testing.T) {
	if os.Getenv("RADIO_ROOT") != "" {
		t.Skip("the real radio's folder is given: the changed test plugin is not it")
	}
	other := filepath.Dir(changed(t, "nina/readings.yaml", "music: {phase: [RadioPhase_RADIO_PLAYING]}", "cooking: {phase: [RadioPhase_RADIO_PLAYING]}"))
	l, h, long := radioLifeAt(t, &fakeNode{phase: "RADIO_STOPPED"}, nil, other)
	if l != nil || !strings.Contains(long, "cooking") {
		t.Fatalf("the changed plugin was taken, or her log does not say why: %q", long)
	}
	a := h.a
	a.cfg.Plugins = []string{other}
	p := a.plugins[1]
	refused := func(name string, r *ivx.PluginAttached, err error) {
		t.Helper()
		// the card's sentence is for a person in a car: what is wrong with the rules is in her log (long), not here
		if err != nil || r.Reason != ivx.PluginReason_PluginReason_PLUGIN_REFUSED || r.Why != sayFault || forAPerson(r.Why) != "" {
			t.Errorf("%s: %v %v", name, r, err)
		}
	}
	none := func(name string, r *ivx.PluginAttached, err error) {
		t.Helper()
		if r != nil || err == nil {
			t.Errorf("%s: %v %v, want no answer", name, r, err)
		}
	}
	fresh := func(up bool) { // as before a process of it attaches: no start of it here, nothing decided
		a.mu.Lock()
		p.up, p.cur, p.next, p.decided, p.refused = up, "", "", "", ""
		a.mu.Unlock()
	}
	// the same process again (its node asks every 5 s while it is refused): by the load that was
	r, err := a.attach(attachOf(p, "1"))
	refused("the process whose load was refused, again", r, err)

	// a new process, her worker at work: the load is decided while the answer waits
	fresh(true)
	stop := make(chan struct{})
	worked := make(chan struct{})
	go func() {
		defer close(worked)
		for {
			select {
			case f := <-a.work:
				f()
			case <-stop:
				return
			}
		}
	}()
	r, err = a.attach(attachOf(p, "2"))
	refused("a new process", r, err)
	close(stop)
	<-worked

	// THE CARD NEVER SAYS READY: her worker takes a second to get to the load, and refuses it. The node asks
	// again and again meanwhile: no answer each time, never a yes, and the refusal once it is known
	fresh(true)
	go func() {
		time.Sleep(time.Second)
		(<-a.work)()
	}()
	asked := 0
	for end := time.Now().Add(5 * time.Second); ; asked++ {
		r, err = a.attach(attachOf(p, "3"))
		if r != nil && r.Reason == ivx.PluginReason_PluginReason_PLUGIN_OK {
			t.Fatalf("asked the %d. time while her load was not decided: she said yes", asked+1)
		}
		if r != nil || !time.Now().Before(end) {
			break
		}
	}
	refused("the process whose load took a second", r, err)
	if asked < 2 {
		t.Errorf("asked %d times before the load was decided: the wait is not bounded as said", asked)
	}

	// another process of it after that one: the refusal of the one before is not its answer; its own load decides
	a.mu.Lock()
	p.cur = "" // as when the address of the one before went
	a.mu.Unlock()
	began := time.Now()
	r, err = a.attach(attachOf(p, "3b"))
	none("a new process, its own load not decided", r, err)
	if time.Since(began) < loadWait {
		t.Errorf("its load was on its way and she gave no answer after %v: not waited for", time.Since(began))
	}
	(<-a.work)()

	// its address seen before it was known (installed while she runs): lateSeen brings the load, and the answer waits
	fresh(false)
	a.mu.Lock()
	a.late = map[uint32]int{1: 1}
	a.mu.Unlock()
	go func() {
		time.Sleep(30 * time.Millisecond)
		a.mu.Lock()
		a.addr(p, true) // as lateSeen does
		a.mu.Unlock()
		(<-a.work)()
	}()
	r, err = a.attach(attachOf(p, "4"))
	refused("a process whose address came before it was known", r, err)

	// its address not seen at all yet: that cannot come while her answer is out: no answer, at once
	fresh(false)
	a.mu.Lock()
	a.late = nil
	a.mu.Unlock()
	began = time.Now()
	r, err = a.attach(attachOf(p, "5"))
	none("an address not seen yet", r, err)
	if time.Since(began) > loadWait/2 {
		t.Errorf("an address not seen yet: no answer only after %v, want at once", time.Since(began))
	}

	// CONTROL: the plugin as it is: yes, with no sentence, once its load is decided
	_, h, why := radioLifeAt(t, &fakeNode{phase: "RADIO_STOPPED"}, nil, filepath.Dir(changed(t, "", "", "")))
	if why != "" {
		t.Fatalf("CONTROL: the test plugin as it is, from a copy: %s", why)
	}
	a, p = h.a, h.a.plugins[1]
	a.cfg.Plugins = []string{filepath.Dir(p.inst.Dir)}
	if r, err = a.attach(attachOf(p, "1")); err != nil || r.Reason != ivx.PluginReason_PluginReason_PLUGIN_OK || r.Why != "" {
		t.Errorf("CONTROL: %v %v", r, err)
	}
}

// A pack that cannot be read is refused at its Attach in one way: a sentence for a person in the answer, and one row
// in her log with what is wrong, for whoever can mend it. A pack of a newer form says so, the one fault a person can
// act on; any other fault says only that it has one.
func TestAPackThatCannotBeReadIsRefusedInOneWay(t *testing.T) {
	for _, c := range []struct{ name, old, new, say, long string }{
		{"a newer form", "form: 2", "form: 4", "Nina cannot read its part for her: made for a newer Nina (form 4, she reads up to 3).", "made for a newer Nina"},
		{"a key she does not know", "form: 2", "form: 2\nshiny: true", sayFault, "shiny"},
	} {
		root := filepath.Dir(changed(t, "nina/tools.yaml", c.old, c.new))
		var rows, attaches []string
		a := &Agent{work: make(chan func(), 16), plugins: map[uint32]*plugin{}, byTool: map[string]*plugin{},
			cfg: Config{Plugins: []string{root}, Log: func(kind string, d map[string]any) {
				switch kind {
				case "plugin_refused":
					rows = append(rows, fmt.Sprint(d["plugin"], ": ", d["why"]))
				case "plugin_attach":
					attaches = append(attaches, fmt.Sprint(d["reason"], ": ", d["said"]))
				}
			}}}
		good, _ := ReadRecord([]string{"testdata"})
		for i := 0; i < 3; i++ { // its node asks every 5 s
			r, err := a.attach(&attachMsg{Plugin: good[0].ID, Name: good[0].Name, Start: "s1", Version: good[0].Version, Model: "0000000000000000"})
			if err != nil || r.Reason != ivx.PluginReason_PluginReason_PLUGIN_REFUSED || r.Why != c.say || forAPerson(r.Why) != "" {
				t.Fatalf("%s: %v %v, want refused with %q", c.name, r, err, c.say)
			}
		}
		if len(rows) != 1 || !strings.Contains(rows[0], c.long) || !strings.HasPrefix(rows[0], good[0].Name+": ") || len(attaches) != 1 {
			t.Errorf("%s: her log has %d rows of the refusal %q and %d of the attach, want one of each with %q", c.name, len(rows), rows, len(attaches), c.long)
		}
	}
}

// The sentence an Attach's answer carries fits the field (159 bytes), is cut at a whole character and has no byte
// that is no text: a longer or broken one would not be sent at all.
func TestTheSentenceFitsItsField(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"short", "No plugin with this number is installed for Nina.", "No plugin with this number is installed for Nina."},
		{"just fits", strings.Repeat("a", 159), strings.Repeat("a", 159)},
		{"one too long", strings.Repeat("a", 160), strings.Repeat("a", 156) + "…"},
		{"cut inside a letter of two bytes", strings.Repeat("a", 155) + "éééé", strings.Repeat("a", 155) + "…"},
		{"a byte that is no text", "its file says \xff here", "its file says ? here"},
	} {
		got := said(c.in)
		if got != c.want || len(got) > 159 || !utf8.ValidString(got) {
			t.Errorf("%s: %q (%d bytes)", c.name, got, len(got))
		}
	}
}

// Nina Live's TestTheWebIsSearchedOnlyWhenAsked, in the car: the web is searched only on the person's question or
// request (Live's user, 2026-12-19: "When search plugin enabled, anything what I say, she do the search and mix the
// result from the search into conversation"). A plugin's read of statements (AskedClasses: ivx-plugin-search's
// web_search) is judged with the turn's act: small talk ("I had a long day at work", "I like jazz": a statement)
// searches nothing; "who won the 2022 World Cup?" (a question) and "search the web for the Mars rover" (a request) do.
// It is no deed all the same: the same words carry a request beside it. CONTROL: a read that is not asked (the
// radio's) takes no act and is called on its addressee alone.
func TestTheWebIsSearchedOnlyWhenAsked(t *testing.T) {
	g := NewGate(func(string, string, any) {}, nil)
	searched, played := 0, 0
	search := VoiceTool{Name: "web_search", Read: true, Asked: true,
		Parameters: map[string]any{"type": "object", "properties": map[string]any{"query": map[string]any{"type": "string"}}, "required": []any{"query"}},
		Call:       func(context.Context, map[string]any) (string, string) { searched++; return "done", "found" }}
	params, web := g.Tool(search)
	if props := params["properties"].(map[string]any); props["act"] == nil || props["evidence"] == nil || props[dialoguegate.SaidTo] == nil {
		t.Fatalf("web_search carries no act: %v", params)
	}
	nowParams, now := g.Tool(VoiceTool{Name: "radio_now", Read: true, Call: func(context.Context, map[string]any) (string, string) { return "ok", "a station" }})
	if nowParams["properties"].(map[string]any)["act"] != nil {
		t.Fatalf("CONTROL: the radio's read is no asked read: %v", nowParams)
	}
	_, play := g.Tool(VoiceTool{Name: "radio_play", Call: func(context.Context, map[string]any) (string, string) { played++; return "done", "playing" }})
	n := 0
	turn := func(words string) {
		n++
		g.G.Observe(map[string]any{"ev": "turn", "turn": fmt.Sprint(n), "text": words})
	}
	ask := func(words, act string) map[string]any {
		return web(context.Background(), map[string]any{"query": words, "act": act, "evidence": words, dialoguegate.SaidTo: dialoguegate.AddressedHer})
	}
	for _, w := range []string{"I had a long day at work", "I like jazz"} {
		turn(w)
		if r := ask(w, "statement"); r["status"] != "refused" || searched != 0 || !strings.Contains(fmt.Sprint(r["text"]), "Not looked up") {
			t.Fatalf("small talk %q searched: %v", w, r)
		}
	}
	turn("who won the 2022 World Cup?")
	if r := ask("who won the 2022 World Cup?", "question"); r["status"] != "done" || searched != 1 {
		t.Fatalf("a question: %v", r)
	}
	turn("search the web for the Mars rover and play some jazz")
	if r := ask("search the web for the Mars rover and play some jazz", "request"); r["status"] != "done" || searched != 2 {
		t.Fatalf("a request: %v", r)
	}
	// no deed: the same words carry the request beside it
	if r := play(context.Background(), map[string]any{"act": "request", "evidence": "search the web for the Mars rover and play some jazz",
		dialoguegate.SaidTo: dialoguegate.AddressedHer}); r["status"] != "done" || played != 1 {
		t.Fatalf("a search took the quote of the request beside it: %v", r)
	}
	// CONTROL: the radio's read on a remark is made as before
	turn("nice weather today")
	if r := now(context.Background(), map[string]any{dialoguegate.SaidTo: dialoguegate.AddressedHer}); r["status"] != "ok" {
		t.Errorf("CONTROL: a read that is not asked: %v", r)
	}
}
