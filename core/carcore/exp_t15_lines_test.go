//go:build grpc

package carcore

// EXP-T15, THE ONE RUN (IVX-EXP, Experience Orchestration v0.2, the table of tests):
//
//	"EXP-T15 | Choice selected via voice, touch or rotary | Same semantic `choiceId`; one action admission"
//
// Her real core with the car's real rules on one side, L8's real choices on the other (ivx-hmi experience/Choices.h
// with Offer.h, in its test window tests/dial: dial_host --lines), and this test between them as the shell's
// presenter is in a car: her panel's card goes to the window as a view and a choice of the same three words (the
// card, its generation, the options' ids); what the window carries (a touch, the dial's press) goes back to her
// panel as choice_answer; what she closes by voice is told to the window as a pick by voice and a close.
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
//	     {"decide":{"choice","owner","options":[ids],"for_ms"}}   {"said":{"choice","option"}}   {"closed":{"choice"}}
//	     {"touch":{"option"}}   {"turn":N}   {"press":true}
//	OUT  {"ready":true}   {"face":{"choice","painted","options"}} or {"face":null}
//	     {"admitted_choice":{"choice"}}   {"refused_choice":{"choice","reason"}}
//	     {"admitted":{"choice","option","by"}}   {"refused":{"choice","option","by","reason"}}
//	     {"carried":{"choice","option"}}   {"ignored":{"line","reason"}}
//
// WHAT FAILS IT: a deed answered more or less than once; a choice that L8 admits more or less than once; L8's
// option another than her core's where both were given the same one; a second pick taken by either side.
// WHAT IT COUNTS AND DOES NOT JUDGE (ivx-controller rules on it, s-fd30baf8): with yes by touch and no by voice at
// one moment there are two places that admit; how often L8's record names another option than the one her core
// answered the deed with, and how long the window showed it.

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

// standInWindow: the lines as ivx-hmi's window answers them, after experience/Choices.cpp (one choice open; the
// first pick admitted is the only one; a closed one does not come back) and ivx-plugin's five additions.
type standInWindow struct {
	out     io.Writer
	profile string
	policy  any
	viewed  bool
	open    *standInChoice
	marked  string
	closed  map[string]bool // "owner/id"
	painted int
	// fault, planted by a test of this driver: "comes back": a closed choice is taken again;
	// "twice": a choice that was picked stays open
	fault string
}

type standInChoice struct {
	id, owner string
	options   []string
	until     time.Time
}

func (s *standInWindow) say(name string, v any) {
	b, _ := json.Marshal(map[string]any{name: v})
	s.out.Write(append(b, '\n'))
}

func (s *standInWindow) face() {
	if s.open == nil || !s.viewed {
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
	if s.fault != "twice" {
		s.close()
	}
	s.say("admitted", map[string]any{"choice": choice, "option": option, "by": by})
	s.say("carried", map[string]any{"choice": choice, "option": option})
	if s.fault != "twice" {
		s.face()
	}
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
				case s.fault != "comes back" && (s.closed[owner+"/"+id] || s.open != nil && s.open.owner == owner && s.open.id == id):
					no("offered before")
				case s.open != nil && s.open.owner != owner:
					no("another choice is open")
				default:
					s.close()
					s.open = &standInChoice{id: id, owner: owner, options: options, until: time.Now().Add(time.Duration(ms) * time.Millisecond)}
					s.marked = options[0]
					s.say("admitted_choice", map[string]any{"choice": id})
					s.face()
				}
			case "said":
				s.choose(str("choice"), str("option"), "voice")
			case "touch":
				option, painted := str("option"), false
				if s.open != nil && s.viewed {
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
				} else {
					s.choose(s.open.id, s.marked, "dial")
				}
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
	questions, once, admittedOnce, same, differ, coreRefused int
	shown                                                    []time.Duration // how long the window showed another option than her core's
}

func (c t15tally) String() string {
	longest := time.Duration(0)
	for _, d := range c.shown {
		longest = max(longest, d)
	}
	s := fmt.Sprintf("%d questions: the deed answered once in %d, L8 admitted one pick in %d, L8's option her core's in %d, ANOTHER in %d, her core refused the pick L8 carried in %d",
		c.questions, c.once, c.admittedOnce, c.same, c.differ, c.coreRefused)
	if c.differ > 0 {
		s += fmt.Sprintf("; the window showed the other one up to %v", longest.Round(time.Millisecond))
	}
	return s
}

func TestEXP_T15TheOneRunHerCoreAndL8(t *testing.T) { expT15OneRun(t, "") }

// THE DRIVER'S OWN CONTROL: with a fault planted in the stand-in (a choice that was picked stays open) the run fails.
func TestEXP_T15TheOneRunFindsAChoiceAdmittedTwice(t *testing.T) {
	if os.Getenv("T15_PLANTED") == "" {
		t.Skip("T15_PLANTED is not set: a run that must FAIL (the stand-in admits a second pick of one choice)")
	}
	expT15OneRun(t, "twice")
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
	// it); one that closes is told to the window at once (by voice: the pick, then the close), unless the test holds
	// that back to write the lines itself (manual).
	var manual atomic.Bool
	opened, closedCards := make(chan *panelv1.AskedCard, 64), make(chan *panelv1.AskedCard, 64)
	choiceOf := func(a *panelv1.AskedCard) string { return a.GetCard() + "/" + a.GetGeneration() }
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
				if a.GetBy() == "said" {
					w.send(map[string]any{"said": map[string]any{"choice": choiceOf(a), "option": a.GetChosen()}}, map[string]any{"closed": map[string]any{"choice": choiceOf(a)}})
				} else {
					w.send(map[string]any{"closed": map[string]any{"choice": choiceOf(a)}})
				}
			}
			closedCards <- a
		}
	}()

	// THE WINDOW TO HER PANEL: what L8 carries (its Chosen callback) after a pick by touch or by the dial is her
	// panel's choice_answer, with the card's three words. A pick by voice came from her: nothing goes back.
	var mu sync.Mutex
	cardOf := map[string]*panelv1.AskedCard{} // by choice
	carried := map[string][]error{}           // by choice: what her panel answered each pick L8 carried
	go func() {
		at, by := 0, map[string]string{}
		for ctx.Err() == nil {
			lines := w.since(at)
			at += len(lines)
			for _, l := range lines {
				switch l.name {
				case "admitted":
					by[l.s("choice")] = strings.ToLower(l.s("by"))
				case "carried":
					if by[l.s("choice")] == "voice" {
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
					mu.Lock()
					carried[l.s("choice")] = append(carried[l.s("choice")], err)
					mu.Unlock()
				}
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
		w.send(map[string]any{"decide": map[string]any{"choice": q.choice, "owner": "nina", "options": q.options, "for_ms": 120000}})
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
	closedLine := func(q question) map[string]any { return map[string]any{"closed": map[string]any{"choice": q.choice}} }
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
	// outcome: what became of one question on both sides, once everything sent is answered. → her core's option
	// and how it was given, L8's admitted picks, and whether the two name the same option.
	outcome := func(q question, b *panelv1.AskedCard, tally *t15tally, mustAgree bool) (same bool) {
		t.Helper()
		w.settled()
		time.Sleep(150 * time.Millisecond) // a pick L8 carried is at her panel and answered
		mu.Lock()
		got := append([]string(nil), answers[q.id]...)
		back := append([]error(nil), carried[q.choice]...)
		mu.Unlock()
		var admitted, refused []l8line
		var shownFrom, shownTo time.Time
		for _, l := range w.since(q.from) {
			switch {
			case l.name == "admitted" && l.s("choice") == q.choice:
				admitted = append(admitted, l)
				shownFrom = l.at
			case l.name == "refused" && (l.s("choice") == q.choice || l.s("choice") == ""):
				refused = append(refused, l)
			case l.name == "face" && !shownFrom.IsZero() && shownTo.IsZero() && l.s("choice") != q.choice:
				shownTo = l.at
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
		if len(admitted) == 1 {
			tally.admittedOnce++
		} else {
			t.Errorf("%s: L8 admitted %d picks of the one choice: %v (refused: %v)", q.id, len(admitted), raws(admitted), raws(refused))
			return false
		}
		for _, err := range back {
			if err != nil {
				tally.coreRefused++
			}
		}
		same = admitted[0].s("option") == b.GetChosen()
		if same {
			tally.same++
		} else {
			tally.differ++
			if shownTo.IsZero() {
				shownTo = time.Now()
			}
			tally.shown = append(tally.shown, shownTo.Sub(shownFrom))
			line := fmt.Sprintf("%s: L8's record says %q by %s; her core answered the deed %q, %s (her panel answered the pick L8 carried: %v)",
				q.id, admitted[0].s("option"), admitted[0].s("by"), b.GetChosen(), b.GetBy(), back)
			if mustAgree {
				t.Error(line)
			} else {
				t.Log("COUNTED, not judged: " + line)
			}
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
			if l.name == "admitted" || l.name == "carried" {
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
	w.send(touch(yes))
	if b := closing(q); b.GetChosen() != yes || b.GetBy() != "tapped" {
		t.Errorf("a touch: her card closed with %q %q, want %q tapped", b.GetChosen(), b.GetBy(), yes)
	} else if !outcome(q, b, &alone, true) {
		t.Error("a touch: the two sides do not name the same option")
	}
	after(q, yes)
	// b. THE DIAL, turned to an option and pressed: the first, and one that is not the first
	for i, option := range []string{yes, no} {
		q = ask(fmt.Sprintf("dial-%d", i+1))
		w.send(dial(q, option)...)
		if b := closing(q); b.GetChosen() != option || b.GetBy() != "tapped" {
			t.Errorf("the dial to %q: her card closed with %q %q", option, b.GetChosen(), b.GetBy())
		} else {
			outcome(q, b, &alone, true)
			if l := w.wait("the dial's pick", q.from, func(l l8line) bool { return l.name == "admitted" && l.s("choice") == q.choice }); strings.ToLower(l.s("by")) != "dial" {
				t.Errorf("the dial's pick was admitted as by %q", l.s("by"))
			}
		}
		after(q, option)
	}
	// c. BY VOICE: the spoken answer goes to her core; what she closes is told to L8 as a pick by voice
	for i, spoken := range []string{"yes", "no"} {
		q = ask(fmt.Sprintf("voice-%d", i+1))
		if !car.K.ConfirmFrom(core.ViaRoom, spoken) {
			t.Fatalf("a spoken %s was not taken as the answer", spoken)
		}
		if b := closing(q); b.GetBy() != "said" {
			t.Errorf("a spoken %s: her card closed with %q %q", spoken, b.GetChosen(), b.GetBy())
		} else {
			outcome(q, b, &alone, true)
			if l := w.wait("the voice's pick", q.from, func(l l8line) bool { return l.name == "admitted" && l.s("choice") == q.choice }); strings.ToLower(l.s("by")) != "voice" || l.s("option") != b.GetChosen() {
				t.Errorf("a spoken %s was admitted by L8 as %s", spoken, l.raw)
			}
			after(q, b.GetChosen())
		}
	}
	t.Logf("a, b, c (one way at a time): %v", alone)

	// d. TOUCH OR DIAL, AND VOICE, AT ONE MOMENT: the same option, and yes against no, ten times each. The voice goes
	// to her core and the touch to the window, as in a car; each side tells the other what it took.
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
			outcome(q, closing(q), &moment, spoken == "yes")
		}
	}
	t.Logf("d (voice and touch or dial at one moment, ten times the same option, ten times yes against no): %v", moment)

	// e. THE TWO LINES IN ONE WRITE, each way round, ten times each (ivx-plugin's order of them): her core has taken
	// the spoken answer; its pick by voice and a touch reach the window together.
	manual.Store(true)
	for _, order := range []string{"said first", "touch first"} {
		for i := 0; i < 10; i++ {
			spoken := []string{"yes", "no"}[i%2]
			q = ask(fmt.Sprintf("written-%s-%d", strings.Fields(order)[0], i))
			if !car.K.ConfirmFrom(core.ViaRoom, spoken) {
				t.Fatalf("%s: a spoken %s was not taken", q.id, spoken)
			}
			b := closing(q)
			if order == "said first" {
				w.send(said(q, b.GetChosen()), touch(yes), closedLine(q))
			} else {
				w.send(touch(yes), said(q, b.GetChosen()), closedLine(q))
			}
			outcome(q, b, &written, spoken == "yes")
		}
	}
	manual.Store(false)
	t.Logf("e (her pick by voice and a touch in one write, ten times each way round, half of them yes against no): %v", written)

	// A close that comes after the pick finds the choice closed by that pick: the window says so ("not the open
	// choice", tests/dial/README.md) and that is counted. Any other line it could not follow fails the run.
	late := 0
	for _, l := range w.since(0) {
		switch {
		case l.name != "ignored" || strings.Contains(l.raw, "sync"):
		case l.s("line") == "closed" && l.s("reason") == "not the open choice":
			late++
		default:
			t.Errorf("the window ignored a line of the driver: %s", l.raw)
		}
	}
	t.Logf("COUNTED: %d closes found their choice closed already, by its pick (of %d questions)", late, alone.questions+moment.questions+written.questions)
	if all := alone.differ + moment.differ + written.differ; all > 0 {
		t.Logf("COUNTED: in %d of %d questions L8's record names another option than the one her core answered the deed with (two places admit; which is the car's truth is not this test's to say)", all, alone.questions+moment.questions+written.questions)
	}
}

func raws(ls []l8line) (out []string) {
	for _, l := range ls {
		out = append(out, l.raw)
	}
	sort.Strings(out)
	return out
}
