//go:build grpc

package carcore

// EXP-T15, THE ONE RUN (IVX-EXP, Experience Orchestration v0.2, the table of tests):
//
//	"EXP-T15 | Choice selected via voice, touch or rotary | Same semantic `choiceId`; one action admission"
//
// Her real core with the car's real rules on one side, L8's real choices on the other (ivx-hmi experience/Choices.h
// with Offer.h, in its test window tests/dial: dial_host --lines), and this test between them as the shell's
// presenter is in a car: her panel's card goes to the window as a view and a choice of the same three words (the
// card, its generation, the options' ids); what the window carries (a touch, the dial's press) goes to her panel
// as choice_answer, and her panel's refusal of it back to the window as not_taken; the card she closes with an
// answer is told to the window as answered, whoever chose, and one that ends otherwise as closed.
//
//	DIAL_LINES="sh …/ivx-hmi/tests/dial/run.sh …/bazel-bin/tests/dial/dial_host --lines" CAR_PERSONALITY=… go test -tags grpc,nosherpa ./carcore -run EXP_T15TheOneRun -v
//
// (ivx-hmi cf3c7b1 or later: tests/dial/README.md, "--lines: driven by another process"; run.sh starts it offscreen
// with a HOME of its own; it ends when its input does.)
//
// WITHOUT DIAL_LINES the window is a STAND-IN here (standInWindow, written after experience/Choices.cpp and the
// lines agreed on s-fd30baf8): that run proves this driver, it is NOT the one run, and the test says so in its
// first line.
//
// The lines (one JSON object a line; IN to the window, OUT from it):
//
//	IN   {"view":{presentation,session,activity,profile,policy,revision,text,options:[{id,text}]}}
//	     {"decide":{"choice","owner","options":[ids],"for_ms","answers":"owner"}}   {"closed":{"choice"}}
//	     {"touch":{"option"}}   {"turn":N}   {"press":true}   {"said":{"choice","option"}}
//	     {"answered":{"choice","option","by"}}   {"not_taken":{"choice","option","reason"}}
//	OUT  {"ready":true}   {"face":{"choice","painted","options"}} or {"face":null}
//	     {"admitted_choice":{"choice"}}   {"refused_choice":{"choice","reason"}}
//	     {"carried":{"choice","option","by"}}   {"chosen":{"choice","option","by"}}
//	     {"refused":{"choice","option","by","reason"[,"carried":true]}}   {"ignored":{"line","reason"}}
//
// THE RULE (ivx-controller, s-fd30baf8, 25 December 2026, after the first run counted 15 of 45 questions in which
// L8's record named another option than her core's answer): A CHOICE THAT NINA ASKED HAS ONE ANSWER, HER CORE'S.
// L8 does not admit a hand's pick of it, it CARRIES it to her; what is recorded and shown as chosen is what her core
// answered, whoever chose; a pick she did not take is "carried, refused". In the lines (ivx-hmi f99358e, 1a6b461):
// decide has "answers":"owner"; a hand's pick is {"carried":{choice,option,by}} with no "admitted"; her word goes in
// as {"answered":{choice,option,by}} or {"not_taken":{choice,option,reason}} and comes out as
// {"chosen":{choice,option,by}}, once, or {"refused":{...,"carried":true}}.
//
// WHAT FAILS IT: a deed answered more or less than once; a pick of her question that L8 ADMITS; a question with
// more or less than one "chosen"; a "chosen" that names ANOTHER option than her core answered the deed with (the
// bar is 0 of 45); a second pick taken by either side after the answer.

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	panelv1 "github.com/nina-ai-dev/fsttm-live/api/panel/v1"

	"github.com/nina-ai-dev/nina-core/core"
)

// l8line: one line the window wrote, and when it was read.
type l8line struct {
	at   time.Time
	name string         // ready, face, admitted, refused, carried, admitted_choice, refused_choice, ignored
	m    map[string]any // what stands under the name; nil: null, or not an object
	raw  string
}

func (l l8line) s(k string) string { v, _ := l.m[k].(string); return v }

// l8: the test window by its lines.
type l8 struct {
	t       *testing.T
	in      io.Writer
	standIn bool
	mu      sync.Mutex
	got     []l8line
	sent    []string
	more    chan struct{}
	sync    int
}

func (w *l8) read(r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<16), 1<<20)
	for sc.Scan() {
		var one map[string]json.RawMessage
		line := l8line{at: time.Now(), raw: sc.Text()}
		if json.Unmarshal(sc.Bytes(), &one) == nil && len(one) == 1 {
			for k, v := range one {
				line.name = k
				json.Unmarshal(v, &line.m)
			}
		}
		w.mu.Lock()
		w.got = append(w.got, line)
		w.mu.Unlock()
		select {
		case w.more <- struct{}{}:
		default:
		}
	}
}

// send writes the lines in ONE write: the window reads them in this order.
func (w *l8) send(lines ...map[string]any) {
	var all []byte
	for _, l := range lines {
		b, _ := json.Marshal(l)
		all = append(append(all, b...), '\n')
	}
	w.mu.Lock()
	w.sent = append(w.sent, strings.TrimSpace(string(all)))
	w.mu.Unlock()
	if _, err := w.in.Write(all); err != nil {
		w.t.Errorf("the window takes no line: %v", err)
	}
}

// mark: how many lines the window has written.
func (w *l8) mark() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.got)
}

// since: the lines from a mark on.
func (w *l8) since(from int) []l8line {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]l8line(nil), w.got[from:]...)
}

// wait: the first line from a mark on that is the one, within eight seconds.
func (w *l8) wait(what string, from int, ok func(l8line) bool) l8line {
	w.t.Helper()
	end := time.After(8 * time.Second)
	for {
		for _, l := range w.since(from) {
			if ok(l) {
				return l
			}
		}
		select {
		case <-w.more:
		case <-time.After(50 * time.Millisecond):
		case <-end:
			var raw []string
			for _, l := range w.since(from) {
				raw = append(raw, l.raw)
			}
			w.t.Fatalf("%s: the window did not say it in 8 s; it said: %v", what, raw)
		}
	}
}

// settled: every line sent so far is read and answered: a line the window cannot read is answered "ignored" (never
// silence), and its answers stand in the order in which things happened.
func (w *l8) settled() {
	w.t.Helper()
	w.mu.Lock()
	w.sync++
	n, from := w.sync, len(w.got)
	w.mu.Unlock()
	word := fmt.Sprintf("sync-%d", n)
	w.send(map[string]any{"sync": map[string]any{"n": word}})
	w.wait("the answer to a line it cannot read ("+word+")", from, func(l l8line) bool { return l.name == "ignored" && strings.Contains(l.raw, "sync") })
}

// startL8 starts the window: ivx-hmi's (DIAL_LINES), or the stand-in.
func startL8(t *testing.T, fault string) *l8 {
	t.Helper()
	w := &l8{t: t, more: make(chan struct{}, 1)}
	if line := os.Getenv("DIAL_LINES"); line != "" && fault == "" {
		args := strings.Fields(line)
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Env = append(os.Environ(), "QT_QPA_PLATFORM=offscreen")
		cmd.Stderr = os.Stderr
		in, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatalf("the window (%s): %v", args[0], err)
		}
		t.Cleanup(func() { // it ends with its input; killed only if it does not (the start script's child would be left)
			in.Close()
			gone := make(chan struct{})
			go func() { cmd.Wait(); close(gone) }()
			select {
			case <-gone:
			case <-time.After(5 * time.Second):
				t.Log("the window did not end with its input: killed")
				cmd.Process.Kill()
				<-gone
			}
		})
		w.in = in
		go w.read(out)
	} else {
		w.standIn = true
		toIt, in := io.Pipe()
		out, fromIt := io.Pipe()
		t.Cleanup(func() { in.Close() })
		w.in = in
		go (&standInWindow{out: fromIt, closed: map[string]bool{}, fault: fault}).run(toIt)
		go w.read(out)
	}
	w.wait("ready", 0, func(l l8line) bool { return l.name == "ready" })
	return w
}

// standInWindow: the lines as ivx-hmi's window answers them, after experience/Choices.cpp (one choice open; a closed
// one does not come back; a choice that its owner answers: a hand's pick is carried and the options are off the
// window until her word; what she answered is chosen, once; what she did not take is refused and may be picked
// again) and tests/dial/README.md.
type standInWindow struct {
	out     io.Writer
	profile string
	policy  any
	viewed  bool
	open    *standInChoice
	marked  string
	closed  map[string]bool // "owner/id"
	painted int
	// fault, planted by a test of this driver: "carried is chosen": the pick it carried is said as chosen at once
	// and her word no more (the fault of the first run, 15 of 45); "admitted": a carried pick is recorded as admitted
	fault string
}

type standInChoice struct {
	id, owner string
	options   []string
	until     time.Time
	answers   bool   // its owner answers: a hand's pick is carried, not admitted
	onWay, by string // the pick that was carried and is not answered yet, and whose hand it was
	said      bool   // (a planted fault) what was chosen was said already
}

func (s *standInWindow) say(name string, v any) {
	b, _ := json.Marshal(map[string]any{name: v})
	s.out.Write(append(b, '\n'))
}

func (s *standInWindow) face() {
	if s.open == nil || !s.viewed || s.open.onWay != "" {
		s.say("face", nil)
		return
	}
	s.painted++
	s.say("face", map[string]any{"choice": s.open.id, "painted": s.painted, "options": s.open.options})
}

func (s *standInWindow) close() {
	if s.open == nil {
		return
	}
	s.closed[s.open.owner+"/"+s.open.id] = true
	s.open, s.marked = nil, ""
}

func (s *standInWindow) choose(choice, option, by string) {
	no := func(why string) {
		s.say("refused", map[string]any{"choice": choice, "option": option, "by": by, "reason": why})
	}
	if s.open == nil || s.open.id != choice {
		no("no such choice is open")
		return
	}
	if !time.Now().Before(s.open.until) {
		s.close()
		no("expired")
		s.face()
		return
	}
	known := false
	for _, o := range s.open.options {
		known = known || o == option
	}
	if !known {
		no("no such option")
		return
	}
	if s.open.answers { // her question: carried to her, the options off the window until her word
		if by == "voice" {
			no("its owner hears that itself")
			return
		}
		if s.fault == "admitted" {
			s.say("admitted", map[string]any{"choice": choice, "option": option, "by": by})
		}
		s.say("carried", map[string]any{"choice": choice, "option": option, "by": by})
		s.open.onWay, s.open.by = option, by
		s.face()
		if s.fault == "carried is chosen" && !s.open.said {
			s.open.said = true
			s.say("chosen", map[string]any{"choice": choice, "option": option, "by": by})
		}
		return
	}
	s.close()
	s.say("admitted", map[string]any{"choice": choice, "option": option, "by": by})
	s.say("carried", map[string]any{"choice": choice, "option": option})
	s.face()
}

func (s *standInWindow) run(in io.Reader) {
	s.say("ready", true)
	sc := bufio.NewScanner(in)
	for sc.Scan() {
		var one map[string]json.RawMessage
		if json.Unmarshal(sc.Bytes(), &one) != nil || len(one) != 1 {
			s.say("ignored", map[string]any{"line": sc.Text(), "reason": "no line of mine"})
			continue
		}
		for name, raw := range one {
			var m map[string]any
			json.Unmarshal(raw, &m)
			str := func(k string) string { v, _ := m[k].(string); return v }
			switch name {
			case "view":
				missing := ""
				for _, k := range []string{"presentation", "session", "activity", "profile", "policy", "revision", "text"} {
					if _, ok := m[k]; !ok {
						missing = k
					}
				}
				switch {
				case missing != "":
					s.say("ignored", map[string]any{"line": "view", "reason": "no " + missing})
				case s.viewed && (m["profile"] != s.profile || m["policy"] != s.policy):
					s.say("ignored", map[string]any{"line": "view", "reason": "another profile or policy"})
				default:
					s.profile, _ = m["profile"].(string)
					s.policy, s.viewed = m["policy"], true
					if s.open != nil {
						s.face()
					}
				}
			case "decide":
				id, owner := str("choice"), str("owner")
				var options []string
				for _, o := range m["options"].([]any) {
					options = append(options, fmt.Sprint(o))
				}
				ms, _ := m["for_ms"].(float64)
				no := func(why string) { s.say("refused_choice", map[string]any{"choice": id, "reason": why}) }
				switch {
				case id == "" || owner == "" || len(options) == 0:
					no("nothing to choose")
				case ms <= 0:
					no("expired")
				case s.closed[owner+"/"+id] || s.open != nil && s.open.owner == owner && s.open.id == id:
					no("offered before")
				case s.open != nil && s.open.owner != owner:
					no("another choice is open")
				default:
					s.close()
					s.open = &standInChoice{id: id, owner: owner, options: options, until: time.Now().Add(time.Duration(ms) * time.Millisecond), answers: str("answers") == "owner"}
					s.marked = options[0]
					s.say("admitted_choice", map[string]any{"choice": id})
					s.face()
				}
			case "said":
				s.choose(str("choice"), str("option"), "voice")
			case "touch":
				option, painted := str("option"), false
				if s.open != nil && s.viewed && s.open.onWay == "" {
					for _, o := range s.open.options {
						painted = painted || o == option
					}
				}
				if !painted {
					s.say("refused", map[string]any{"choice": "", "option": option, "by": "touch", "reason": "not painted"})
				} else {
					s.choose(s.open.id, option, "touch")
				}
			case "turn":
				var step float64
				json.Unmarshal(raw, &step)
				if s.open != nil {
					at := 0
					for i, o := range s.open.options {
						if o == s.marked {
							at = i
						}
					}
					at = max(0, min(len(s.open.options)-1, at+int(step)))
					s.marked = s.open.options[at]
				}
			case "press":
				if s.open == nil {
					s.say("refused", map[string]any{"choice": "", "option": "", "by": "dial", "reason": "no choice is open"})
				} else if s.open.onWay != "" {
					s.say("refused", map[string]any{"choice": "", "option": s.marked, "by": "dial", "reason": "not painted"})
				} else {
					s.choose(s.open.id, s.marked, "dial")
				}
			case "answered": // her core's word: that, and nothing else, is what was chosen
				if s.open == nil || s.open.id != str("choice") || !s.open.answers {
					s.say("ignored", map[string]any{"line": "answered", "reason": "not the open choice"})
					break
				}
				by, painted := str("by"), s.open.onWay == ""
				if by == "tapped" && s.open.onWay == str("option") {
					by = s.open.by // whose hand it was is known of the pick that was carried
				}
				if !s.open.said {
					s.say("chosen", map[string]any{"choice": s.open.id, "option": str("option"), "by": by})
				}
				s.close()
				if painted {
					s.face()
				}
			case "not_taken": // she did not take the pick that was carried: it may be picked again
				if s.open == nil || s.open.id != str("choice") || s.open.onWay == "" || s.open.onWay != str("option") {
					s.say("ignored", map[string]any{"line": "not_taken", "reason": "nothing of that is on its way"})
					break
				}
				s.say("refused", map[string]any{"choice": s.open.id, "option": s.open.onWay, "by": s.open.by, "reason": str("reason"), "carried": true})
				s.open.onWay, s.open.by = "", ""
				s.face()
			case "closed":
				if s.open != nil && s.open.id == str("choice") {
					s.close()
					s.face()
				} else { // as ivx-hmi's: the close of a choice that is not open (it was picked already) is not followed
					s.say("ignored", map[string]any{"line": "closed", "reason": "not the open choice"})
				}
			default:
				s.say("ignored", map[string]any{"line": name, "reason": "no line of mine"})
			}
		}
	}
}

// t15tally: one part of the run, counted.
type t15tally struct {
	questions, once, chosenOnce, same, differ, carried, coreRefused, notTaken int
}

func (c t15tally) String() string {
	return fmt.Sprintf("%d questions: the deed answered once in %d, L8 says once what was chosen in %d, it is her core's option in %d, ANOTHER in %d; L8 carried %d picks, her core refused %d of them",
		c.questions, c.once, c.chosenOnce, c.same, c.differ, c.carried, c.coreRefused)
}

func TestEXP_T15TheOneRunHerCoreAndL8(t *testing.T) { expT15OneRun(t, "") }

// THE DRIVER'S OWN CONTROL: with a fault planted in the stand-in the run fails. T15_PLANTED names it: "carried is
// chosen" (the pick L8 carried is said as chosen whatever her core answers: the first run's fault) or "admitted" (a
// carried pick is recorded as admitted).
func TestEXP_T15TheOneRunFindsARefusedPickSaidAsChosen(t *testing.T) {
	fault := os.Getenv("T15_PLANTED")
	if fault == "" {
		t.Skip("T15_PLANTED is not set: a run that must FAIL (the stand-in says a pick her core refused as chosen)")
	}
	if fault != "carried is chosen" && fault != "admitted" {
		t.Fatalf("T15_PLANTED=%q: carried is chosen, or admitted", fault)
	}
	expT15OneRun(t, fault)
}

func expT15OneRun(t *testing.T, fault string) {
	standIn(t, "PARKED")
	home := carHome(t, "http://127.0.0.1:9/v1", "")
	car, c := startedWith(t, home, socket(t), []string{shipped(t, true)})
	ctx, cancel := context.WithTimeout(context.Background(), 170*time.Second)
	defer cancel()
	evs, err := c.Stream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	w := startL8(t, fault)
	if w.standIn {
		t.Log("THE WINDOW IS THE STAND-IN OF THIS FILE (DIAL_LINES is not set): this proves the driver; it is NOT EXP-T15's one run")
	} else {
		t.Logf("the window: %s", os.Getenv("DIAL_LINES"))
	}

	// HER PANEL TO THE WINDOW, as the shell's presenter does it: a card that opens is handed to the test (which shows
	// it); one that closes is told to the window at once (answered: her core's word, whoever chose; else closed),
	// unless the test holds that back to write the lines itself (manual).
	var manual atomic.Bool
	opened, closedCards := make(chan *panelv1.AskedCard, 64), make(chan *panelv1.AskedCard, 64)
	choiceOf := func(a *panelv1.AskedCard) string { return a.GetCard() + "/" + a.GetGeneration() }
	answeredLine := func(a *panelv1.AskedCard) map[string]any {
		return map[string]any{"answered": map[string]any{"choice": choiceOf(a), "option": a.GetChosen(), "by": a.GetBy()}}
	}
	go func() {
		for {
			e, err := evs.Recv()
			if err != nil {
				close(opened)
				close(closedCards)
				return
			}
			a := e.GetCard()
			if a == nil {
				continue
			}
			if a.GetState() == "open" {
				opened <- a
				continue
			}
			if !manual.Load() {
				if a.GetState() == "answered" {
					w.send(answeredLine(a))
				} else {
					w.send(map[string]any{"closed": map[string]any{"choice": choiceOf(a)}})
				}
			}
			closedCards <- a
		}
	}()

	// THE WINDOW TO HER PANEL: a pick L8 carries (a touch, the dial's press) is her panel's choice_answer, with the
	// card's three words. Her panel's answer to that call is her core's verdict: taken (her card then closes as
	// answered, and that is told above), or refused with words, which go back to the window as not_taken.
	var mu sync.Mutex
	cardOf := map[string]*panelv1.AskedCard{} // by choice
	carried := map[string][]error{}           // by choice: what her panel answered each pick L8 carried
	go func() {
		at := 0
		for ctx.Err() == nil {
			lines := w.since(at)
			at += len(lines)
			for _, l := range lines {
				if l.name != "carried" {
					continue
				}
				mu.Lock()
				a := cardOf[l.s("choice")]
				mu.Unlock()
				if a == nil {
					t.Errorf("the window carried a pick of a choice nobody offered: %s", l.raw)
					continue
				}
				arg, _ := json.Marshal(map[string]string{"card": a.GetCard(), "generation": a.GetGeneration(), "option": l.s("option")})
				_, err := c.Do(ctx, &panelv1.Action{Action: "choice_answer", Arg: string(arg)})
				if err != nil {
					w.send(map[string]any{"not_taken": map[string]any{"choice": l.s("choice"), "option": l.s("option"), "reason": err.Error()}})
				}
				mu.Lock()
				carried[l.s("choice")] = append(carried[l.s("choice")], err)
				mu.Unlock()
			}
			select {
			case <-w.more:
			case <-time.After(20 * time.Millisecond):
			}
		}
	}()

	deadline := time.Now().Add(6 * time.Second) // her first look at the car, and a view on her stream
	for car.car.State() != "parked" && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	time.Sleep(1200 * time.Millisecond)

	answers := map[string][]string{} // each held deed's answers, as they came
	type question struct {
		id, choice string
		card       *panelv1.AskedCard
		from       int // the window's lines from here on are this question's
		options    []string
	}
	revision := 0
	ask := func(id string) question {
		t.Helper()
		from := w.mark()
		st := car.K.HoldForConfirmation(core.Held{ID: id, Demander: "plugin", Plugin: "web-radio", Tool: "radio", Deed: "begin", Class: "music",
			What: "play the radio (" + id + ")", Answer: func(choice string) (string, error) {
				mu.Lock()
				answers[id] = append(answers[id], choice)
				mu.Unlock()
				return "done", nil
			}})
		if st != "asked" {
			t.Fatalf("%s held: %s", id, st)
		}
		var a *panelv1.AskedCard
		select {
		case a = <-opened:
		case <-time.After(8 * time.Second):
			t.Fatalf("%s: no card in 8 s", id)
		}
		if a == nil {
			t.Fatalf("%s: her stream ended", id)
		}
		q := question{id: id, choice: choiceOf(a), card: a, from: from}
		var shown []map[string]any
		for _, o := range a.GetOptions() {
			q.options = append(q.options, o.GetId())
			shown = append(shown, map[string]any{"id": o.GetId(), "text": o.GetLabel()})
		}
		mu.Lock()
		cardOf[q.choice] = a
		mu.Unlock()
		revision++
		w.send(map[string]any{"view": map[string]any{"presentation": "ask", "session": "exp-t15", "activity": "nina", "profile": "driver", "policy": 3,
			"revision": revision, "text": a.GetQuestion(), "options": shown}})
		w.send(map[string]any{"decide": map[string]any{"choice": q.choice, "owner": "nina", "options": q.options, "for_ms": 120000, "answers": "owner"}})
		if l := w.wait(id+": the choice opened", from, func(l l8line) bool {
			return (l.name == "admitted_choice" || l.name == "refused_choice") && l.s("choice") == q.choice
		}); l.name != "admitted_choice" {
			t.Fatalf("%s: the window refused the choice: %s", id, l.raw)
		}
		w.wait(id+": its face", from, func(l l8line) bool { return l.name == "face" && l.s("choice") == q.choice })
		return q
	}
	optionOf := func(q question, label string) string { // the id a touch on that label sends
		t.Helper()
		for _, o := range q.card.GetOptions() {
			if o.GetLabel() == label {
				return o.GetId()
			}
		}
		t.Fatalf("no option %q on the card: %v", label, q.card.GetOptions())
		return ""
	}
	touch := func(option string) map[string]any { return map[string]any{"touch": map[string]any{"option": option}} }
	dial := func(q question, option string) []map[string]any { // turned to the option from wherever it stands, and pressed
		at := 0
		for i, o := range q.options {
			if o == option {
				at = i
			}
		}
		return []map[string]any{{"turn": -len(q.options)}, {"turn": at}, {"press": true}}
	}
	said := func(q question, option string) map[string]any {
		return map[string]any{"said": map[string]any{"choice": q.choice, "option": option}}
	}
	closing := func(q question) *panelv1.AskedCard { // her card that closes this question
		t.Helper()
		select {
		case b := <-closedCards:
			if b == nil {
				t.Fatalf("%s: her stream ended", q.id)
			}
			if b.GetState() != "answered" || choiceOf(b) != q.choice {
				t.Fatalf("%s: the card that closes is the card that asked: %v, asked %v", q.id, b, q.card)
			}
			return b
		case <-time.After(8 * time.Second):
			t.Fatalf("%s: her card did not close in 8 s", q.id)
		}
		return nil
	}
	// outcome: what became of one question on both sides, once everything sent is answered: her core's option, and
	// what L8 says was chosen. They must be the same.
	outcome := func(q question, b *panelv1.AskedCard, tally *t15tally) (same bool) {
		t.Helper()
		w.settled()
		time.Sleep(150 * time.Millisecond) // a pick L8 carried is at her panel and answered, and her word back at the window
		w.settled()
		mu.Lock()
		got := append([]string(nil), answers[q.id]...)
		back := append([]error(nil), carried[q.choice]...)
		mu.Unlock()
		var chosen, handed, notTaken []l8line
		for _, l := range w.since(q.from) {
			if l.s("choice") != q.choice {
				continue
			}
			switch {
			case l.name == "admitted":
				t.Errorf("%s: L8 ADMITTED a pick of a question that is hers to answer: %s", q.id, l.raw)
			case l.name == "chosen":
				chosen = append(chosen, l)
			case l.name == "carried":
				handed = append(handed, l)
			case l.name == "refused" && l.m["carried"] == true:
				notTaken = append(notTaken, l)
			}
		}
		tally.questions++
		if len(got) == 1 {
			tally.once++
		} else {
			t.Errorf("%s: the deed was answered %d times: %v", q.id, len(got), got)
		}
		if len(got) > 0 && b.GetChosen() != got[0] {
			t.Errorf("%s: her card closed with %q, the deed was answered %q", q.id, b.GetChosen(), got[0])
		}
		if len(handed) != len(back) {
			t.Errorf("%s: L8 carried %d picks, her panel was asked %d times", q.id, len(handed), len(back))
		}
		tally.carried += len(handed)
		tally.notTaken += len(notTaken)
		for _, err := range back {
			if err != nil {
				tally.coreRefused++
			}
		}
		if len(chosen) == 1 {
			tally.chosenOnce++
		} else {
			t.Errorf("%s: L8 says %d times what was chosen: %v (carried: %v)", q.id, len(chosen), raws(chosen), raws(handed))
			return false
		}
		if same = chosen[0].s("option") == b.GetChosen(); same {
			tally.same++
		} else {
			tally.differ++
			t.Errorf("%s: L8 says %q was chosen (by %s); her core answered the deed %q, %s (her panel answered the picks L8 carried: %v)",
				q.id, chosen[0].s("option"), chosen[0].s("by"), b.GetChosen(), b.GetBy(), back)
		}
		return same
	}
	// after: the question is closed on both sides: a second pick by any way is taken by neither.
	after := func(q question, option string) {
		t.Helper()
		from := w.mark()
		w.send(touch(option))
		w.send(dial(q, option)...)
		w.send(said(q, option))
		w.settled()
		for _, l := range w.since(from) {
			if l.name == "admitted" || l.name == "carried" || l.name == "chosen" {
				t.Errorf("%s: after it was answered the window took a second pick: %s", q.id, l.raw)
			}
		}
		arg, _ := json.Marshal(map[string]string{"card": q.card.GetCard(), "generation": q.card.GetGeneration(), "option": option})
		if _, err := c.Do(ctx, &panelv1.Action{Action: "choice_answer", Arg: string(arg)}); err == nil {
			t.Errorf("%s: after it was answered her panel took a second touch", q.id)
		}
		if car.K.ConfirmFrom(core.ViaRoom, "yes") {
			t.Errorf("%s: after it was answered a spoken yes was taken", q.id)
		}
		mu.Lock()
		n := len(answers[q.id])
		mu.Unlock()
		if n != 1 {
			t.Errorf("%s: after the second picks the deed has %d answers", q.id, n)
		}
	}
	var alone, moment, written t15tally

	// a. A TOUCH on the option's rectangle
	q := ask("touch-1")
	yes, no := optionOf(q, "Yes, this once"), ""
	for _, o := range q.options {
		if o != yes && no == "" {
			no = o
		}
	}
	chosenAs := func(q question, option, by string) { // L8's one word of what was chosen, and whose hand or voice it was
		t.Helper()
		if l := w.wait(q.id+": what was chosen", q.from, func(l l8line) bool { return l.name == "chosen" && l.s("choice") == q.choice }); l.s("option") != option || l.s("by") != by {
			t.Errorf("%s: L8 says %s; want %q by %s", q.id, l.raw, option, by)
		}
	}
	w.send(touch(yes))
	if b := closing(q); b.GetChosen() != yes || b.GetBy() != "tapped" {
		t.Errorf("a touch: her card closed with %q %q, want %q tapped", b.GetChosen(), b.GetBy(), yes)
	} else {
		outcome(q, b, &alone)
		chosenAs(q, yes, "touch")
	}
	after(q, yes)
	// b. THE DIAL, turned to an option and pressed: the first, and one that is not the first
	for i, option := range []string{yes, no} {
		q = ask(fmt.Sprintf("dial-%d", i+1))
		w.send(dial(q, option)...)
		if b := closing(q); b.GetChosen() != option || b.GetBy() != "tapped" {
			t.Errorf("the dial to %q: her card closed with %q %q", option, b.GetChosen(), b.GetBy())
		} else {
			outcome(q, b, &alone)
			chosenAs(q, option, "dial")
		}
		after(q, option)
	}
	// c. BY VOICE: the spoken answer goes to her core, not through L8; what she answered is told to L8 as her word
	for i, spoken := range []string{"yes", "no"} {
		q = ask(fmt.Sprintf("voice-%d", i+1))
		if !car.K.ConfirmFrom(core.ViaRoom, spoken) {
			t.Fatalf("a spoken %s was not taken as the answer", spoken)
		}
		if b := closing(q); b.GetBy() != "said" {
			t.Errorf("a spoken %s: her card closed with %q %q", spoken, b.GetChosen(), b.GetBy())
		} else {
			outcome(q, b, &alone)
			chosenAs(q, b.GetChosen(), "said")
			after(q, b.GetChosen())
		}
	}
	t.Logf("a, b, c (one way at a time): %v", alone)

	// d. TOUCH OR DIAL, AND VOICE, AT ONE MOMENT: the same option, and yes against no, ten times each. The voice goes
	// to her core and the hand's pick to the window, which carries it to her core: she answers one of them.
	for _, spoken := range []string{"yes", "no"} {
		for i := 0; i < 10; i++ {
			q = ask(fmt.Sprintf("moment-%s-%d", spoken, i))
			pick := []map[string]any{touch(yes)}
			if i%2 == 1 {
				pick = dial(q, yes)
			}
			var wg sync.WaitGroup
			start := make(chan struct{})
			wg.Add(2)
			go func() { defer wg.Done(); <-start; car.K.ConfirmFrom(core.ViaRoom, spoken) }()
			go func() { defer wg.Done(); <-start; w.send(pick...) }()
			close(start)
			wg.Wait()
			outcome(q, closing(q), &moment)
		}
	}
	t.Logf("d (voice and touch or dial at one moment, ten times the same option, ten times yes against no): %v", moment)

	// e. THE TWO LINES IN ONE WRITE, each way round, ten times each: her core has taken the spoken answer; her word
	// of it and a touch reach the window together. The touch that stands first is carried, and she refuses it.
	manual.Store(true)
	for _, order := range []string{"answered first", "touch first"} {
		for i := 0; i < 10; i++ {
			spoken := []string{"yes", "no"}[i%2]
			q = ask(fmt.Sprintf("written-%s-%d", strings.Fields(order)[0], i))
			if !car.K.ConfirmFrom(core.ViaRoom, spoken) {
				t.Fatalf("%s: a spoken %s was not taken", q.id, spoken)
			}
			b := closing(q)
			if order == "answered first" {
				w.send(answeredLine(b), touch(yes))
			} else {
				w.send(touch(yes), answeredLine(b))
			}
			outcome(q, b, &written)
		}
	}
	manual.Store(false)
	t.Logf("e (her word of a spoken answer and a touch in one write, ten times each way round, half of them yes against no): %v", written)

	// Her refusal of a carried pick that comes after her answer finds nothing on its way: the window says so and
	// that is counted. Any other line it could not follow fails the run.
	late := 0
	for _, l := range w.since(0) {
		switch {
		case l.name != "ignored" || strings.Contains(l.raw, "sync"):
		case l.s("line") == "not_taken" && l.s("reason") == "nothing of that is on its way":
			late++
		default:
			t.Errorf("the window ignored a line of the driver: %s", l.raw)
		}
	}
	all := alone.questions + moment.questions + written.questions
	refused, told := alone.coreRefused+moment.coreRefused+written.coreRefused, alone.notTaken+moment.notTaken+written.notTaken
	if refused != told+late {
		t.Errorf("her core refused %d carried picks; the window recorded %d as carried and refused and found %d with nothing on its way", refused, told, late)
	}
	t.Logf("COUNTED: her core refused %d carried picks: %d recorded by L8 as carried and refused, %d came after her answer (of %d questions)", refused, told, late, all)
	t.Logf("THE BAR: in %d of %d questions L8 names as chosen another option than the one her core answered the deed with", alone.differ+moment.differ+written.differ, all)
}

func raws(ls []l8line) (out []string) {
	for _, l := range ls {
		out = append(out, l.raw)
	}
	sort.Strings(out)
	return out
}
