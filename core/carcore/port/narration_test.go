package port

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	core "github.com/nina-ai-dev/nina-core/core"
	"github.com/nina-ai-dev/nina-core/dialoguegate"
	nlog "github.com/nina-ai-dev/nina-core/log"
	theia "github.com/perotheia/theia/go"
	"github.com/perotheia/theia/go/limits"
	"google.golang.org/protobuf/proto"

	"github.com/nina-ai-dev/nina-car/core/carcore/narration"
	nr "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_narration"
)

// stepsOf: the card's newest steps of her real log, the oldest first, each as "who|what|END end_why|rule names".
func stepsOf(t *testing.T, c *narration.Card, k *core.Core) (out []string, all []*nr.NarrationStep) {
	t.Helper()
	if _, err := c.Read(context.Background(), k.Log); err != nil {
		t.Fatal(err)
	}
	st := c.State()
	for i := len(st.Steps) - 1; i >= 0; i-- {
		s := st.Steps[i]
		var rules []string
		for _, w := range s.Why {
			name, _, _ := strings.Cut(w.Rule, "[")
			rules = append(rules, name)
		}
		out = append(out, fmt.Sprintf("%s|%s|%s %s|%s", s.Who, s.What, strings.TrimPrefix(s.End.String(), "NarrationEnd_NARRATION_"), s.EndWhy, strings.Join(rules, ",")))
		all = append(all, s)
	}
	return out, all
}

// "What I am doing and why" against her REAL trace: the car's real director, the test radio behind her gate, her
// real log. A question about the radio, a request in the person's words, a request nobody quoted and the yes to it
// are each a step with how it ended and the rule of her director that concluded it, in the rule's own sentence. The
// card's own tests (package narration) build their rows by hand; this one fails when her log's rows change their form.
func TestHerRealTraceAsTheCardsSteps(t *testing.T) {
	n := &fakeNode{phase: "RADIO_STOPPED", after: "RADIO_PLAYING"}
	l, call, said, verdicts := gatedRadioWith(t, n, &core.Seats{Roles: map[string]string{"": core.Owner}})
	k := l.a.cfg.Core
	card := &narration.Card{Start: "s1", Title: l.a.Title}
	rows := k.Log.Subscribe(4096) // as the card's node follows her log: on the disk the station's name is held
	if got, _ := stepsOf(t, card, k); len(got) != 0 {
		t.Fatalf("before anything was asked: %q", got)
	}
	play := func(words, act, evidence string) {
		said(words)
		a := map[string]any{"station": "Radio Paradise", "act": act, dialoguegate.SaidTo: dialoguegate.AddressedHer}
		if evidence != "" {
			a["evidence"] = evidence
		}
		call("radio_play", a)
	}
	play("What is Radio Paradise?", "question", "What is Radio Paradise?")
	play("Play Radio Paradise, please.", "request", "Play Radio Paradise")
	// her rules see the first begun by a reading, before the next is asked: a second one in that gap takes its place
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		for len(rows) > 0 {
			card.Told(<-rows)
		}
		if got, _ := stepsOf(t, card, k); strings.Contains(strings.Join(got, "\n"), "begin on a music (ticket 1)") {
			break
		}
	}
	play("Some music would be nice.", "request", "")
	if len(k.Asking()) != 1 {
		t.Fatalf("the unquoted request is not held: asking %v\n%s", k.Asking(), verdicts())
	}
	if answered, _ := k.ConfirmSays(core.ViaRoom, "Yes."); !answered {
		t.Fatal("the yes was not taken")
	}
	// The radio's deeds are only sent: what became of one comes later, by a reading of its state, as rows of their own
	// (her rules seeing it begun, and the port's word). The calls' own steps are in the order they were made.
	title := l.inst.Title
	var got []string
	var all []*nr.NarrationStep
	for end := time.Now().Add(3 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		for len(rows) > 0 {
			card.Told(<-rows)
		}
		got, all = stepsOf(t, card, k)
		if strings.Contains(strings.Join(got, "\n"), "what became of it|DONE") || time.Now().After(end) {
			break
		}
	}
	var calls, rest []string
	for _, g := range got {
		if strings.Contains(g, "(station Radio Paradise)") {
			calls = append(calls, g)
		} else {
			rest = append(rest, g)
		}
	}
	want := []string{
		"owner|" + title + ": play (station Radio Paradise)|LEFT left|leave",
		"owner|" + title + ": play (station Radio Paradise)|SENT |admit",
		"owner|" + title + ": play (station Radio Paradise)|ASKS doubted|unheard",
	}
	if strings.Join(calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("the calls as steps:\n got\n  %s\nwant\n  %s\n%s", strings.Join(got, "\n  "), strings.Join(want, "\n  "), verdicts())
	}
	for _, w := range []string{
		"owner|begin on a music (ticket 1), confirmed by a reading|NOTED |see_begin", // her rules, when the state showed it
		"|" + title + ": play: what became of it|DONE |",                       // the port's word of the sent deed
		"|" + title + ": play: the person said yes|SENT |",                     // the yes to the one she asked about
	} {
		if !slices.Contains(rest, w) {
			t.Errorf("no step %q in\n  %s", w, strings.Join(got, "\n  "))
		}
	}
	if n.made("RadioPlay") != 2 {
		t.Errorf("%d calls of the radio, want 2 (the request, and the one after the yes)", n.made("RadioPlay"))
	}
	if title == "" || title == l.inst.Rules() {
		t.Errorf("the test's own: the radio's title %q says nothing about the lookup by its rules' name %q", title, l.inst.Rules())
	}
	// each rule in its own sentence, bound: no slot left open, none empty; each step under her log's own number
	last := uint64(0)
	for i, s := range all {
		for _, w := range s.Why {
			if w.Says == "" || strings.ContainsAny(w.Says, "{}") || !strings.Contains(w.Rule, "[") {
				t.Errorf("step %d (%s): the rule %q says %q", i, s.What, w.Rule, w.Says)
			}
		}
		if s.Number <= last || s.At == 0 {
			t.Errorf("step %d (%s): number %d after %d, at %d", i, s.What, s.Number, last, s.At)
		}
		last = s.Number
	}
	if s := all[0].Why[0].Says; !strings.Contains(s, "question") {
		t.Errorf("the rule that left the question says %q, want its sentence about a question", s)
	}
}

// A deed its judge was asked about first: the judge's word is the first "why" of the call's step, before her
// director's own rule; one the judge did not let go on ends as left, with her log's word for it.
func TestAJudgedDeedInTheCardsSteps(t *testing.T) {
	l, _, _ := judgedAir(t)
	card := &narration.Card{Title: l.a.Title}
	air(l, "air_set", "driver", map[string]any{"celsius": 22})
	air(l, "air_set", "rear", map[string]any{"celsius": 22})
	got, all := stepsOf(t, card, l.a.cfg.Core)
	title := l.inst.Title
	if len(got) != 2 || got[0] != "owner|"+title+": set (celsius 22, zone driver)|SENT |judge warden,admit" ||
		got[1] != "owner|"+title+": set (celsius 22, zone rear)|LEFT judged|judge warden" {
		t.Fatalf("the judged deeds as steps:\n  %s", strings.Join(got, "\n  "))
	}
	if a, b := all[0].Why[0].Says, all[1].Why[0].Says; a != "Asked first, warden said: go on." || b != "Asked first, warden said: refer." {
		t.Errorf("the judge's word: %q and %q", a, b)
	}
}

// The card on the wire, with real nodes: its two operations are answered by one node of hers, told apart by their
// requests; a page at the model's bounds (twelve steps, four rules each, every word as long as it may be) fits a
// message; and the pages go back over the wire as they do in the card.
func TestTheNarrationCardOnTheWire(t *testing.T) {
	needTipc(t)
	base := 7300 + uint32(os.Getpid()%500)*20
	a, _ := herProcess(t, base)
	node := a.Serve(Served{ID: 15, Name: "narration", Version: "0.1.0", Model: "00aa"})
	card := &narration.Card{Start: a.Start(15)}
	long := strings.Repeat("ä", 200)
	var rules []map[string]any
	for i := 0; i < 6; i++ {
		rules = append(rules, map[string]any{"rule": long, "says": long})
	}
	cause := "owner: " + long
	for i := int64(1); i <= 60; i += 2 { // thirty steps, each the rules of a question and its call
		for j, row := range []map[string]any{
			{"cause": cause, "rules": rules},
			{"plugin": long, "verb": "V", "frame": map[string]any{"k": long}, "role": long, "status": "declined", "reason": long, "cause": cause},
		} {
			b, _ := json.Marshal(row)
			card.Take(nlog.Event{Seq: i + int64(j), At: 1000, Stream: "ontology", Kind: []string{"fired", "package-call"}[j], Data: b})
		}
	}
	theia.OnCall(node, func(*nr.NarrationNow) (*nr.NarrationState, error) { return card.State(), nil })
	theia.OnCall(node, func(r *nr.NarrationBefore) (*nr.NarrationState, error) { return card.Earlier(r.Number), nil })
	run(t, a.proc, a.node)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ref := theia.NewRef("narration_view", node.Addr())
	defer ref.Close()
	now, err := theia.Call[*nr.NarrationState](ctx, ref, &nr.NarrationNow{})
	if err != nil {
		t.Fatalf("Now over the wire, a page at the model's bounds (%d bytes): %v", proto.Size(card.State()), err)
	}
	if len(now.Steps) != 12 || now.Steps[0].Number != 60 || now.Earlier != 38 || now.Stamp.GetStart() != a.Start(15) ||
		len(now.Steps[0].Why) != 4 || now.Steps[0].More != 2 || len(now.Steps[0].Why[3].Says) != 198 || len(now.Steps[0].What) != 118 {
		t.Errorf("Now: %d steps from %d, earlier %d, the first with %d rules and %d more, a sentence of %d bytes, what of %d",
			len(now.Steps), now.Steps[0].Number, now.Earlier, len(now.Steps[0].Why), now.Steps[0].More, len(now.Steps[0].Why[3].Says), len(now.Steps[0].What))
	}
	if err := limits.Check(now); err != nil {
		t.Errorf("what came over the wire against the model's bounds: %v", err)
	}
	if size := proto.Size(now); size < 12000 {
		t.Errorf("the test's own: the page is %d bytes, too small to say anything about a full one", size)
	}
	before, err := theia.Call[*nr.NarrationState](ctx, ref, &nr.NarrationBefore{Number: now.Earlier})
	if err != nil || len(before.Steps) != 12 || before.Steps[0].Number != 36 || before.Earlier != 14 || before.Stamp.GetRevision() != now.Stamp.GetRevision() {
		t.Errorf("Earlier over the wire: %v; %d steps from %d, earlier %d", err, len(before.GetSteps()), before.GetSteps()[0].GetNumber(), before.GetEarlier())
	}
}
