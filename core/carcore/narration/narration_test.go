package narration

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	nlog "github.com/nina-ai-dev/nina-core/log"
	"github.com/perotheia/theia/go/limits"

	nr "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_narration"
)

type m = map[string]any

func rule(name, says string) m { return m{"rule": name, "says": says, "kind": "clause"} }

// feed: rows of her trace, numbered from the card's last on, one second apart.
type feed struct {
	c   *Card
	seq int64
}

func (f *feed) row(kind string, d m) bool { return f.as("ontology", kind, d) }
func (f *feed) as(stream, kind string, d m) bool {
	f.seq++
	b, _ := json.Marshal(d)
	return f.c.Take(nlog.Event{Seq: f.seq, At: float64(1000 + f.seq), Stream: stream, Kind: kind, Data: b})
}

// said: the steps as lines, the oldest first: number who|what|END end_why|rule: says; …|+more
func said(c *Card) []string {
	var out []string
	for i, st := range c.steps {
		var why []string
		for _, w := range st.Why {
			why = append(why, w.Rule+": "+w.Says)
		}
		line := fmt.Sprintf("%d %s|%s|%s %s|%s", st.Number, st.Who, st.What,
			strings.TrimPrefix(st.End.String(), "NarrationEnd_NARRATION_"), st.EndWhy, strings.Join(why, "; "))
		if st.More > 0 {
			line += fmt.Sprintf("|+%d", st.More)
		}
		if c.cause[i] != "" {
			line += " ~" + c.cause[i]
		}
		out = append(out, line)
	}
	return out
}

func same(t *testing.T, what string, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s:\n got\n  %s\nwant\n  %s", what, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

const playCause = "owner: RADIO_PLAY of web_radio"

func titles(rules string) string {
	return map[string]string{"web_radio": "Radio", "test_air": "Air"}[rules]
}

// A call of a plugin's verb is one step with how it ended and the rules of its own question; what her rules concluded
// with nobody's call is a step of its own; every row has her log's number.
func TestACallIsAStepWithItsRules(t *testing.T) {
	f := &feed{c: &Card{Title: titles}}
	// a request played: her log has the question's rules, then what her rules saw, then the call's own row
	f.row("fired", m{"cause": playCause, "rules": []m{rule("admit[D=begin,K=music,R=owner]", "begin a music: yes.")}})
	f.row("crossing", m{"from": "link", "to": "director", "what": "asked(begin,music)", "cause": playCause})
	f.row("fired", m{"cause": "owner: begin on a music (ticket 1)", "rules": []m{rule("see_begin[K=music]", "A music has begun.")}})
	same(t, "before the call's row", said(f.c), []string{
		"1 owner|RADIO_PLAY of web_radio|NOTED |admit[D=begin,K=music,R=owner]: begin a music: yes. ~" + playCause,
		"3 owner|begin on a music (ticket 1)|NOTED |see_begin[K=music]: A music has begun. ~owner: begin on a music (ticket 1)",
	})
	f.row("package-call", m{"plugin": "web_radio", "verb": "RADIO_PLAY", "frame": m{"device": "front", "station": "Radio Paradise"},
		"from": "voice", "role": "owner", "status": "confirmed", "reason": "", "error": "", "cause": playCause})
	same(t, "a request played", said(f.c), []string{
		"3 owner|begin on a music (ticket 1)|NOTED |see_begin[K=music]: A music has begun. ~owner: begin on a music (ticket 1)",
		"4 owner|Radio: play (device front, station Radio Paradise)|DONE |admit[D=begin,K=music,R=owner]: begin a music: yes.",
	})
	// a question about it: left, with the rule that left it; the call before it keeps its own rules
	f.row("fired", m{"cause": playCause, "rules": []m{rule("leave[D=begin,K=music,F=question]", "Nobody asked me to begin a music.")}})
	f.row("package-call", m{"plugin": "web_radio", "verb": "RADIO_PLAY", "frame": m{"station": "Radio Paradise", "device": "Radio Paradise"},
		"role": "owner", "status": "declined", "reason": "left", "cause": playCause})
	got := said(f.c)
	same(t, "a question about it", got[1:], []string{
		"4 owner|Radio: play (device front, station Radio Paradise)|DONE |admit[D=begin,K=music,R=owner]: begin a music: yes.",
		"6 owner|Radio: play (station Radio Paradise)|LEFT left|leave[D=begin,K=music,F=question]: Nobody asked me to begin a music.",
	})
	// doubted, and the person's yes and no; a deed only sent, and what became of it
	f.row("fired", m{"cause": playCause, "rules": []m{rule("unheard[D=begin,K=music]", "Shall I?")}})
	f.row("package-call", m{"plugin": "web_radio", "verb": "RADIO_PLAY", "role": "guest", "status": "doubted", "reason": "doubted", "cause": playCause})
	f.row("package-held", m{"plugin": "web_radio", "verb": "RADIO_PLAY", "answer": "yes", "status": "sent", "reason": ""})
	f.row("package-carry-later", m{"plugin": "web_radio", "verb": "RADIO_PLAY", "status": "failed", "text": "", "error": ""})
	f.row("package-held", m{"plugin": "unknown_one", "verb": "X_Y", "answer": "no"})
	f.row("package-carry-later", m{"plugin": "web_radio", "verb": "RADIO_STOP", "status": "unknown"})
	f.row("package-carry-later", m{"plugin": "web_radio", "verb": "RADIO_STOP", "status": "confirmed"})
	same(t, "doubted, yes, later", said(f.c)[3:], []string{
		"8 guest|Radio: play|ASKS doubted|unheard[D=begin,K=music]: Shall I?",
		"9 |Radio: play: the person said yes|SENT |",
		"10 |Radio: play: what became of it|FAILED failed|",
		"11 |unknown_one: x y: the person said no|LEFT no|",
		"12 |Radio: stop: what became of it|FAILED unknown|",
		"13 |Radio: stop: what became of it|DONE |",
	})
	// the package asked first is a why of its call, before her director's own rules in the order of her log
	air := "owner: AIR_SET of test_air"
	f.row("package-judged", m{"plugin": "test_air", "verb": "AIR_SET", "judge": "warden", "role": "owner", "reports": []string{"refer"},
		"went": false, "why": "judged", "cause": air})
	f.row("package-call", m{"plugin": "test_air", "verb": "AIR_SET", "frame": m{"celsius": "22", "device": "rear", "zone": "rear"},
		"role": "owner", "status": "declined", "reason": "judged", "cause": air})
	f.row("package-judged", m{"plugin": "test_air", "verb": "AIR_SET", "judge": "warden", "role": "owner", "reports": []string{"go_on"}, "went": true, "cause": air})
	f.row("fired", m{"cause": air, "rules": []m{rule("admit[D=set,K=heating,R=owner]", "set a heating: yes.")}})
	f.row("package-call", m{"plugin": "test_air", "verb": "AIR_SET", "role": "owner", "status": "sent", "reason": "unknown", "cause": air})
	f.row("package-judged", m{"plugin": "test_air", "verb": "AIR_SET", "judge": "warden", "role": "owner", "went": false, "why": "judge_silent", "cause": air})
	f.row("package-call", m{"plugin": "test_air", "verb": "AIR_SET", "role": "owner", "status": "declined", "reason": "judge_silent", "cause": air})
	// the check at the call found no judge's word: its row is no step, the call's own row says how it ended
	f.row("package-judged", m{"plugin": "test_air", "verb": "AIR_SET", "judge": "", "went": false, "why": "not_judged"})
	f.row("package-call", m{"plugin": "test_air", "verb": "AIR_SET", "role": "owner", "status": "declined", "reason": "not_judged", "cause": air})
	// a verb that is her host's own to call, called by her voice: no role, no cause, and it takes nobody's rules
	f.row("fired", m{"cause": "the world", "rules": []m{rule("notice[K=music]", "")}})
	f.row("package-call", m{"plugin": "warden", "verb": "WARDEN_JUDGE", "from": "voice", "status": "declined", "reason": "hosted"})
	// ends her log has that the card has no word for, and one that failed with an error and no status
	f.row("package-call", m{"plugin": "web_radio", "verb": "RADIO_PLAY", "role": "owner", "status": "admitted", "cause": playCause})
	f.row("package-call", m{"plugin": "web_radio", "verb": "RADIO_PLAY", "role": "owner", "status": "", "error": "her director did not answer", "cause": playCause})
	same(t, "judged, hosted, other ends", said(f.c)[9:], []string{
		"15 owner|Air: set (celsius 22, zone rear)|LEFT judged|judge warden: Asked first, warden said: refer.",
		"18 owner|Air: set|SENT unknown|judge warden: Asked first, warden said: go on.; admit[D=set,K=heating,R=owner]: set a heating: yes.",
		"20 owner|Air: set|LEFT judge_silent|judge warden: Asked first, warden gave no word to go on (judge_silent).",
		"22 owner|Air: set|LEFT not_judged|",
		"23 |the world|NOTED |notice[K=music]:  ~the world",
		"24 |warden: judge|LEFT hosted|",
		"25 owner|Radio: play|END_UNKNOWN admitted|",
		"26 owner|Radio: play|FAILED her director did not answer|",
	})
	if err := limits.Check(f.c.State()); err != nil {
		t.Errorf("the state against the model's bounds: %v", err)
	}

	// what is no step: another stream's row, a kind the card does not read, rules that are none, a row read before
	n := len(f.c.steps)
	for what, took := range map[string]bool{
		"another stream's row":     f.as("sys", "package-call", m{"plugin": "web_radio", "verb": "RADIO_PLAY", "status": "confirmed"}),
		"a kind it does not read":  f.row("package-readings", m{"plugin": "warden", "verb": "WARDEN_JUDGE"}),
		"a question with no rules": f.row("fired", m{"cause": playCause, "rules": []m{}}),
		"a row that is not JSON":   f.c.Take(nlog.Event{Seq: 900, Stream: "ontology", Kind: "package-call", Data: []byte("{")}),
		"a row read before":        f.c.Take(nlog.Event{Seq: 5, Stream: "ontology", Kind: "package-call", Data: []byte(`{"plugin":"web_radio","verb":"RADIO_PLAY"}`)}),
	} {
		if took || len(f.c.steps) != n {
			t.Errorf("%s made a step: %v", what, said(f.c)[n:])
		}
	}
}

// Words are cut to the model's bounds, never in the middle of a letter; of the rules the first four, and how many
// more; a call takes the rules of its own question only, and not from further back than it looks.
func TestTheStepsBounds(t *testing.T) {
	f := &feed{c: &Card{}}
	long := strings.Repeat("ä", 150) // 300 bytes
	var rules []m
	for i := 0; i < 7; i++ {
		rules = append(rules, rule(fmt.Sprintf("r%d[%s]", i, long), long))
	}
	f.row("fired", m{"cause": playCause, "rules": rules[:3]})
	f.row("fired", m{"cause": "owner: RADIO_STOP of web_radio", "rules": rules[:1]})
	f.row("fired", m{"cause": playCause, "rules": rules})
	f.row("package-call", m{"plugin": long, "verb": "RADIO_PLAY", "frame": m{"station": long}, "role": long, "status": "declined", "reason": long, "cause": playCause})
	if len(f.c.steps) != 2 {
		t.Fatalf("the steps: %v", said(f.c))
	}
	st := f.c.steps[1]
	// 3 rules of the first row, then the 7 of the third of which 4 are kept and 3 counted: 4 shown, 6 more
	if len(st.Why) != 4 || st.More != 6 || !strings.HasPrefix(st.Why[3].Rule, "r0[") || !strings.HasPrefix(st.Why[0].Rule, "r0[") || !strings.HasPrefix(st.Why[2].Rule, "r2[") {
		t.Errorf("the rules of the call: %d shown, %d more: %v", len(st.Why), st.More, said(f.c)[1][:60])
	}
	if f.c.steps[0].What != "RADIO_STOP of web_radio" || len(f.c.steps[0].Why) != 1 {
		t.Errorf("another question's rules were taken by the call: %v", said(f.c)[0][:80])
	}
	for what, s := range map[string]string{"who": st.Who, "what": st.What, "end_why": st.EndWhy, "says": st.Why[0].Says, "rule": st.Why[0].Rule} {
		if !utf8.ValidString(s) || len(s) < 20 {
			t.Errorf("%s, cut: %d bytes, valid %v", what, len(s), utf8.ValidString(s))
		}
	}
	if err := limits.Check(f.c.State()); err != nil {
		t.Errorf("the state against the model's bounds: %v", err)
	}
	// CONTROL for the bounds' check: a step over them is refused by it
	if err := limits.Check(&nr.NarrationState{Steps: []*nr.NarrationStep{{What: long}}}); err == nil {
		t.Error("CONTROL: a word of 300 bytes passes the model's bounds, so the check above shows nothing")
	}

	// a call looks back a bounded way for its rules: a question's rules further back stay a step of their own
	g := &feed{c: &Card{}}
	g.row("fired", m{"cause": playCause, "rules": rules[:1]})
	for i := 0; i < fold; i++ {
		g.row("fired", m{"cause": fmt.Sprint("other ", i), "rules": rules[:1]})
	}
	g.row("package-call", m{"plugin": "web_radio", "verb": "RADIO_PLAY", "role": "owner", "status": "confirmed", "cause": playCause})
	if last := g.c.steps[len(g.c.steps)-1]; len(g.c.steps) != fold+2 || len(last.Why) != 0 {
		t.Errorf("a call %d steps after a question of its cause: %d steps, %d rules taken; want %d and none", fold+1, len(g.c.steps), len(last.Why), fold+2)
	}
	g.row("fired", m{"cause": playCause, "rules": rules[:1]})
	for i := 0; i < fold-1; i++ {
		g.row("fired", m{"cause": fmt.Sprint("again ", i), "rules": rules[:1]})
	}
	n := len(g.c.steps)
	g.row("package-call", m{"plugin": "web_radio", "verb": "RADIO_PLAY", "role": "owner", "status": "confirmed", "cause": playCause})
	if last := g.c.steps[len(g.c.steps)-1]; len(g.c.steps) != n || len(last.Why) != 1 {
		t.Errorf("a call %d steps after a question of its cause: %d steps (were %d), %d rules taken; want the same number and one", fold, len(g.c.steps), n, len(last.Why))
	}
}

// A page is twelve steps, the newest first, and says by which number the ones before are asked; the last page says
// there are none. She keeps a bounded number of steps.
func TestThePagesGoBack(t *testing.T) {
	f := &feed{c: &Card{Start: "s1"}}
	for i := 0; i < 30; i++ {
		f.row("package-call", m{"plugin": "p", "verb": "V", "status": "confirmed"})
	}
	nums := func(st *nr.NarrationState) string {
		var out []string
		for _, s := range st.Steps {
			out = append(out, fmt.Sprint(s.Number))
		}
		return strings.Join(out, " ") + fmt.Sprint(" <", st.Earlier)
	}
	now := f.c.State()
	if got := nums(now); got != "30 29 28 27 26 25 24 23 22 21 20 19 <19" {
		t.Errorf("the newest: %s", got)
	}
	two := f.c.Earlier(now.Earlier)
	if got := nums(two); got != "18 17 16 15 14 13 12 11 10 9 8 7 <7" {
		t.Errorf("before 19: %s", got)
	}
	three := f.c.Earlier(two.Earlier)
	if got := nums(three); got != "6 5 4 3 2 1 <0" {
		t.Errorf("before 7: %s", got)
	}
	if got := nums(f.c.Earlier(1)); got != " <0" {
		t.Errorf("before the first: %s", got)
	}
	if got := nums(f.c.Earlier(0)); got != nums(now) {
		t.Errorf("before 0 is the newest: %s", got)
	}
	if got := nums(f.c.Earlier(1000)); got != nums(now) {
		t.Errorf("before a number she has not reached: %s", got)
	}
	for what, st := range map[string]*nr.NarrationState{"the second page": two, "the third": three} {
		if st.Stamp == nil || st.Stamp.Start != "s1" || st.Stamp.Revision != now.Stamp.Revision {
			t.Errorf("%s has the stamp %v, want the state's %v", what, st.Stamp, now.Stamp)
		}
	}
	exactly := &feed{c: &Card{}}
	for i := 0; i < Shown; i++ {
		exactly.row("package-call", m{"plugin": "p", "verb": "V", "status": "confirmed"})
	}
	if st := exactly.c.State(); len(st.Steps) != Shown || st.Earlier != 0 {
		t.Errorf("exactly twelve: %s", nums(st))
	}
	for i := 0; i < Kept+50; i++ {
		f.row("package-call", m{"plugin": "p", "verb": "V", "status": "confirmed"})
	}
	if len(f.c.steps) != Kept || len(f.c.cause) != Kept || f.c.steps[0].Number != uint64(30+50+1) {
		t.Errorf("she keeps %d steps from number %d, want %d from %d", len(f.c.steps), f.c.steps[0].Number, Kept, 30+50+1)
	}
}

// The state's number goes up when what a view would show of the newest steps changed, and only then; a state is told
// once; what was given out is the caller's.
func TestTheNumberCountsChanges(t *testing.T) {
	f := &feed{c: &Card{Start: "s1"}}
	a := f.c.State()
	if a.Stamp.Start != "s1" || a.Stamp.Revision != 1 || len(a.Steps) != 0 {
		t.Fatalf("the first state: %v", a)
	}
	if b := f.c.State(); b.Stamp.Revision != 1 {
		t.Errorf("read again, nothing changed: number %d, want 1", b.Stamp.Revision)
	}
	f.row("package-call", m{"plugin": "p", "verb": "V", "status": "confirmed"})
	if b := f.c.Earlier(5); b.Stamp.Revision != 2 {
		t.Errorf("an earlier page after a step: its stamp's number %d, want the state's, 2", b.Stamp.Revision)
	}
	n := f.c.News()
	if n == nil || n.Stamp.Revision != 2 || len(n.Steps) != 1 {
		t.Fatalf("the telling after a read of the same steps: %v, want the state with number 2", n)
	}
	if again := f.c.News(); again != nil {
		t.Errorf("told a second time with nothing changed: %v", again)
	}
	f.row("package-readings", m{})
	if again := f.c.News(); again != nil {
		t.Errorf("told after a row that is no step: %v", again)
	}
	n.Steps[0].What = "changed by the caller"
	if b := f.c.State(); b.Steps[0].What != "p: v" || b.Stamp.Revision != 2 {
		t.Errorf("after a caller changed what it was given: %v", b)
	}
	f.c.Earlier(1000).Steps[0].What = "changed by the caller of an earlier page"
	if b := f.c.Earlier(1000); b.Steps[0].What != "p: v" || f.c.steps[0].What != "p: v" {
		t.Errorf("after a caller changed a page it was given: %v", b)
	}
}

// She reads her log itself: at her start the steps from before it, bounded; later only the rows she has not read.
func TestTheCardReadsHerLog(t *testing.T) {
	L, err := nlog.Open(filepath.Join(t.TempDir(), "nina.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer L.Close()
	put := func(stream, kind string, d m) {
		if _, err := L.Append(1000, stream, kind, "", "", d, 1); err != nil {
			t.Fatal(err)
		}
	}
	put("ontology", "fired", m{"cause": playCause, "rules": []m{rule("admit[D=begin]", "yes.")}})
	put("sys", "plugin_call", m{})
	put("ontology", "package-call", m{"plugin": "web_radio", "verb": "RADIO_PLAY", "role": "owner", "status": "confirmed", "cause": playCause})
	c := &Card{}
	if ch, err := c.Read(context.Background(), L); err != nil || !ch {
		t.Fatalf("the first read: changed %v, %v", ch, err)
	}
	same(t, "from her log", said(c), []string{"3 owner|web_radio: play|DONE |admit[D=begin]: yes."})
	if ch, _ := c.Read(context.Background(), L); ch {
		t.Error("read again with nothing new: changed")
	}
	put("ontology", "package-held", m{"plugin": "web_radio", "verb": "RADIO_PLAY", "answer": "no"})
	if ch, _ := c.Read(context.Background(), L); !ch || len(c.steps) != 2 || c.steps[1].Number != 4 {
		t.Errorf("a new row: %v", said(c))
	}
}

// The owner, 30 December 2026: a step reads as words, and no mark of a held value is shown ("navigation go (number
// [held 1], street [held 21], town Cluj)" was). Her log's row itself is not the card's to change.
func TestHeldValuesAreNotShown(t *testing.T) {
	f := &feed{c: &Card{Title: func(string) string { return "Navigation" }}}
	const cause = "owner: NAVIGATION_GO of nav"
	f.row("fired", m{"cause": cause, "rules": []m{rule("admit[D=go,T=[held 9]]", "go to [held 9] now: yes.")}})
	f.row("package-call", m{"plugin": "nav", "verb": "NAVIGATION_GO", "frame": m{"number": "[held 1]", "street": "[held 21]", "town": "Cluj"},
		"role": "owner", "status": "failed", "error": "context deadline exceeded [held 35]", "cause": cause})
	f.row("package-call", m{"plugin": "nav", "verb": "NAVIGATION_STOP", "frame": m{"way": "[held]"}, "role": "owner", "status": "confirmed"})
	f.row("package-call", m{"plugin": "nav", "verb": "NAVIGATION", "role": "owner", "status": "failed", "error": "[held 12]"})
	same(t, "a step without what is held", said(f.c), []string{
		"2 owner|Navigation: go|FAILED context deadline exceeded|admit[D=go,T=…]: go to … now: yes.",
		"3 owner|Navigation: stop|DONE |",
		"4 owner|Navigation: navigation|FAILED |",
	})
}
