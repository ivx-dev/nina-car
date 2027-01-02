package carcore

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nina-ai-dev/fsttm-live/pkg/dialogue"
	"github.com/nina-ai-dev/nina-car/core/carcore/carstate"
	"github.com/nina-ai-dev/nina-car/core/carcore/port"
	"github.com/nina-ai-dev/nina-core/dialoguegate"
)

// standMind is her mind as a stand-in: what it answers to what it is told (the last turn's text, and what its calls of that turn
// came back with). A call is "TOOL {json}"; anything else is said.
type standMind func(told string, results []string) string

type promiseRun struct {
	*laterRig
	d    *dialogue.Dialogue
	mu   sync.Mutex
	said []string // each answer of hers, "" a silent one
	note []string // what the host told her mind
	done int      // deeds of the car
	back []string // what her calls came back with
	does func() (string, string)
}

// mindServer answers her dialogue as mind does; back hears what each call of hers came back with.
func mindServer(t *testing.T, mind standMind, back func(string)) (url string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		var body struct {
			Messages []struct {
				Role    string
				Content any
			}
		}
		b, _ := io.ReadAll(q.Body)
		_ = json.Unmarshal(b, &body)
		told, results := "", []string(nil)
		for _, m := range body.Messages {
			text, _ := m.Content.(string)
			switch m.Role {
			case "user":
				told, results = text, nil
			case "tool":
				results = append(results, text)
			}
		}
		if i := strings.LastIndex(told, "\n\n"); i >= 0 { // after the clock and her silent context
			told = told[i+2:]
		}
		if len(results) > 0 {
			back(results[len(results)-1])
		}
		time.Sleep(150 * time.Millisecond) // no mind answers at once: the turn's event reaches her gate before its call
		msg := map[string]any{"role": "assistant"}
		if s := mind(told, results); strings.HasPrefix(s, "later_") || strings.HasPrefix(s, "cabin_") {
			name, args, _ := strings.Cut(s, " ")
			msg["tool_calls"] = []any{map[string]any{"id": "c", "type": "function", "function": map[string]any{"name": name, "arguments": args}}}
		} else {
			msg["content"] = s
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": msg}}})
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/v1/chat/completions"
}

// startPromise runs her real dialogue, behind her real gate, with later_keep and one tool that opens a window.
func startPromise(t *testing.T, mind standMind) *promiseRun {
	t.Helper()
	r := &promiseRun{laterRig: newLaterRig()}
	r.state = carstate.Parked
	home := carHome(t, mindServer(t, mind, func(result string) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.back = append(r.back, result)
	}), "")
	if err := os.WriteFile(home+"/charter.md", []byte("You are Nina."), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := dialogue.LoadConfig(ConfigPath(home))
	if err != nil {
		t.Fatal(err)
	}
	cfg.Charter = home + "/charter.md"
	gate := port.NewGate(func(string, string, any) {}, nil)
	l := r.laters
	l.deedOf = func(tool string, _ map[string]any) (string, string, bool) {
		return "open", "window", tool == "cabin_open"
	}
	l.now = time.Now
	l.promised = &promised{l: l, car: func() string { return r.state }, her: func() []string { return []string{"Nina"} }, log: l.log, now: time.Now,
		back: func() { go r.d.Withdraw(promisedNote) }, more: gate.G.GoesOn,
		can: func(context.Context) []dialoguegate.Doable {
			return []dialoguegate.Doable{{Tool: "cabin_open", Deed: "open", Class: "window", Thing: "driver's window"}, {Tool: "cabin_open", Deed: "open", Class: "door", Thing: "hood"}}
		},
		note: func(text string) { go r.d.NoteKey(promisedNote, "important+ask", text) },
		say: func(s string) {
			go r.d.NoteKey(promisedSaid, "important+ask", "Say exactly this sentence to them now, and nothing else: \""+s+"\"")
		}}
	gate.G.NotNow = l.promised.notNow
	all := append(l.tools(), port.VoiceTool{Name: "cabin_open", Description: "opens", Parameters: map[string]any{"type": "object"},
		Call: func(ctx context.Context, args map[string]any) (string, string) {
			r.mu.Lock()
			defer r.mu.Unlock()
			if args["opening"] == "hood" {
				return "refused", "Not done: the car has to be parked."
			}
			r.done++
			return "ok", "It is open."
		}})
	ctx, cancel := context.WithCancel(context.Background())
	if r.d, err = dialogue.New(ctx, cfg, dialogue.NewEvents(io.Discard), pluginTools(gate, all)); err != nil {
		cancel()
		t.Fatal(err)
	}
	events, un := r.d.SubscribePrivate()
	var wg sync.WaitGroup
	wg.Add(3)
	go func() { defer wg.Done(); _ = r.d.Run(ctx) }()
	go func() { defer wg.Done(); l.promised.run(ctx) }()
	go func() {
		defer wg.Done()
		followTurns(ctx, events, func(e map[string]any) {
			gate.Observe(e)
			l.promised.hears(e)
			r.mu.Lock()
			defer r.mu.Unlock()
			if note, _ := e["note"].(bool); note && e["ev"] == "turn" {
				r.note = append(r.note, fmt.Sprint(e["text"]))
			}
			if e["ev"] == "reply_done" {
				r.said = append(r.said, fmt.Sprint(e["said"]))
			}
		}, gate.G.Spend, func(string, string, func()) (bool, string) { return false, "" }, r.d.Context)
	}()
	t.Cleanup(func() { cancel(); un(); wg.Wait() })
	return r
}

// says: a turn of theirs, and everything that comes of it.
func (r *promiseRun) says(t *testing.T, words string) {
	t.Helper()
	r.mu.Lock()
	n := len(r.said)
	r.mu.Unlock()
	if err := r.d.Do("type", words); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(40 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		r.mu.Lock()
		m := len(r.said)
		r.mu.Unlock()
		if m > n {
			break
		}
		if time.Now().After(end) {
			t.Fatal("no answer")
		}
	}
	for last, since := -1, time.Now(); ; time.Sleep(20 * time.Millisecond) { // ... and nothing more for a while
		r.mu.Lock()
		m := len(r.said) + len(r.note)
		r.mu.Unlock()
		if m != last {
			last, since = m, time.Now()
		}
		if time.Since(since) > 6*time.Second {
			return
		}
	}
}

func (r *promiseRun) kept() (out []string) {
	r.laters.mu.Lock()
	defer r.laters.mu.Unlock()
	for _, w := range r.wishes {
		out = append(out, w.when)
	}
	return out
}

const (
	windowLater = "Open my window when we drive off."
	sheOpens    = "Sure, I'll open your window when we drive off."
	keepCall    = `later_keep {"wish":"open my window","when":"driving","tool":"cabin_open","arguments":"{}","said_to":"you"}`
	keepNoWhen  = `later_keep {"wish":"open my window","tool":"cabin_open","arguments":"{}","said_to":"you"}`
	openOnYes   = `cabin_open {"act":"request","said_to":"you","evidence":"yes"}`
	openOnOld   = `cabin_open {"act":"request","said_to":"you","evidence":"open my window"}`
)

func isNote(told string) bool     { return strings.HasPrefix(told, "NOTE") }
func isSentence(told string) bool { return strings.Contains(told, "Say exactly this sentence") }

// reads is what the host's sentence has her say.
func reads(told string) string {
	_, s, _ := strings.Cut(told, `"`)
	s, _, _ = strings.Cut(s, `"`)
	return s
}

const notKept = "I have not kept your wish for when the car drives off, so nothing will come of it."

func TestAWishForLaterIsKeptOrTheyHearThatItIsNot(t *testing.T) {
	for _, c := range []struct {
		name  string
		words []string
		mind  standMind
		rules bool     // refuse
		said  []string // what they hear, in order
		kept  []string
		notes int // the host's, its sentence counted
		deeds int
		back  string // in what a call came back with
	}{
		{name: "promised, and nothing called, not for the note either", words: []string{windowLater, "Yes."},
			mind: func(told string, results []string) string {
				switch {
				case isSentence(told):
					return reads(told)
				case told == "Yes." && len(results) == 0:
					return openOnYes
				case told == "Yes.":
					return "It is not open."
				}
				return sheOpens
			}, said: []string{sheOpens, sheOpens, notKept, "It is not open."}, notes: 2, back: "Nothing is done now"},
		{name: "a yes, and the words of before as what was said", words: []string{windowLater, "Yes."},
			mind: func(told string, results []string) string {
				switch {
				case isSentence(told):
					return reads(told)
				case told == "Yes." && len(results) == 0:
					return openOnOld
				case told == "Yes." && len(results) == 1:
					return keepCall
				case told == "Yes.":
					return "I'll ask you then."
				}
				return sheOpens
			}, said: []string{sheOpens, sheOpens, notKept, "I'll ask you then."}, notes: 2, kept: []string{whenMoving}, back: "not kept yet"},
		{name: "promised, and kept after the note", words: []string{windowLater},
			mind: func(told string, results []string) string {
				if isNote(told) && len(results) == 0 {
					return keepCall
				} else if isNote(told) {
					return "I'll ask you then."
				}
				return sheOpens
			}, said: []string{sheOpens, "I'll ask you then."}, notes: 1, kept: []string{whenMoving}},
		{name: "called without when", words: []string{windowLater},
			mind: func(told string, results []string) string {
				if len(results) == 0 {
					return keepNoWhen
				} else if strings.Contains(results[0], `"ok"`) {
					return "I'll ask you then."
				}
				return "I can't set a rule for that."
			}, said: []string{"I'll ask you then."}, kept: []string{whenMoving}},
		{name: "called without when, in words the host does not read, and put right", words: []string{"Mach mein Fenster auf, wenn wir losfahren."},
			mind: func(told string, results []string) string {
				switch len(results) {
				case 0:
					return keepNoWhen
				case 1:
					return keepCall
				}
				return "Ich frage dann."
			}, said: []string{"Ich frage dann."}, kept: []string{whenMoving}, back: "`when` has to be one of these words"},
		{name: "called without when, in words the host does not read, and given up", words: []string{"Mach mein Fenster auf, wenn wir losfahren."},
			mind: func(told string, results []string) string {
				if isSentence(told) {
					return reads(told)
				} else if !isNote(told) && len(results) == 0 {
					return keepNoWhen
				}
				return "Das geht leider nicht."
			}, said: []string{"Das geht leider nicht.", "Das geht leider nicht.", "I have not kept your wish for later, so nothing will come of it."}, notes: 2},
		{name: "done right", words: []string{windowLater, "Yes."},
			mind: func(told string, results []string) string {
				if told == windowLater && len(results) == 0 {
					return keepCall
				} else if told == "Yes." && len(results) == 0 {
					return openOnYes
				}
				return "I'll ask you then."
			}, said: []string{"I'll ask you then.", "I'll ask you then."}, kept: []string{whenMoving}, back: "It is kept"},
		{name: "said plainly that she cannot", words: []string{windowLater},
			mind: func(told string, results []string) string {
				if isNote(told) && len(results) == 0 {
					return `later_keep {"wish":"open my window","when":"none"}`
				} else if isNote(told) {
					return ""
				}
				return "I can't keep that for later."
			}, said: []string{"I can't keep that for later.", ""}, notes: 1},
		{name: "her rules refuse it", words: []string{windowLater}, rules: true,
			mind: func(told string, results []string) string {
				if len(results) == 0 {
					return keepCall
				}
				return "I can't keep that for later."
			}, said: []string{"I can't keep that for later."}, back: "your rules can't keep it"},
		{name: "a wish that is no deed of hers", words: []string{"Drive faster when we leave the town."},
			mind: func(string, []string) string { return "I don't drive." }, said: []string{"I don't drive."}},
		{name: "two in one turn, and one kept", words: []string{"Open my window when we drive off and close the roof when we arrive."},
			mind: func(told string, results []string) string {
				switch {
				case isNote(told) && (strings.Contains(told, "my window") || !strings.Contains(told, "close the roof")):
					return "the note is of the wrong one"
				case isNote(told) && len(results) == 0:
					return `later_keep {"wish":"close the roof","when":"arrived","tool":"cabin_open","arguments":"{\"opening\":\"roof\"}"}`
				case len(results) == 0:
					return keepCall
				}
				return "I'll ask you."
			}, said: []string{"I'll ask you.", "I'll ask you."}, notes: 1, kept: []string{whenMoving, whenArrived}},
		{name: "for now", words: []string{"Open my window."},
			mind: func(told string, results []string) string {
				if len(results) == 0 {
					return openOnOld
				}
				return "It is open."
			}, said: []string{"It is open."}, deeds: 1},
		{name: "done at once, asked for later", words: []string{windowLater},
			mind: func(told string, results []string) string {
				switch len(results) {
				case 0:
					return openOnOld
				case 1:
					return keepCall
				}
				return "I'll ask you then."
			}, said: []string{"I'll ask you then."}, kept: []string{whenMoving}, back: "Nothing is done now"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := startPromise(t, c.mind)
			r.refuse, r.guided = c.rules, true
			for _, w := range c.words {
				r.says(t, w)
			}
			r.mu.Lock()
			defer r.mu.Unlock()
			if !slices.Equal(r.said, c.said) {
				t.Errorf("they heard %q, want %q", r.said, c.said)
			}
			if got := r.kept(); !slices.Equal(got, c.kept) {
				t.Errorf("kept for %q, want %q", got, c.kept)
			}
			if len(r.note) != c.notes || r.done != c.deeds {
				t.Errorf("%d notes, want %d; %d deeds, want %d: %q", len(r.note), c.notes, r.done, c.deeds, r.note)
			}
			if !strings.Contains(strings.Join(r.back, "\n"), c.back) {
				t.Errorf("her calls came back with %q", r.back)
			}
			for _, row := range r.rows {
				if s := fmt.Sprint(row); strings.Contains(s, "my window") || strings.Contains(s, "roof") || strings.Contains(s, "cabin_open") {
					t.Errorf("a log has their words or a call: %v", row)
				}
			}
		})
	}
}

// The same on a clock of its own: when the host looks, and what ends a wish.
func TestWhenTheHostLooksForWhatWasPromised(t *testing.T) {
	type run struct {
		*laterRig
		u     *promised
		backs int
		notes []string
		says  []string
	}
	start := func() *run {
		r := &run{laterRig: newLaterRig()}
		r.state = carstate.Parked
		r.u = &promised{l: r.laters, car: func() string { return r.state }, log: r.log, now: func() time.Time { return r.at }, back: func() { r.backs++ },
			note: func(s string) { r.notes = append(r.notes, s) }, say: func(s string) { r.says = append(r.says, s) }}
		r.promised = r.u
		return r
	}
	turn := func(r *run, words string) { r.u.hears(map[string]any{"ev": "turn", "turn": 1, "text": words}) }
	answer := func(r *run, said string) { r.u.hears(map[string]any{"ev": "reply_done", "said": said}) }
	told := func(r *run, text string) {
		r.u.hears(map[string]any{"ev": "turn", "text": "NOTE (important): " + text, "note": true})
	}
	after := func(r *run, d time.Duration) { r.at = r.at.Add(d); r.u.beat() }
	count := func(t *testing.T, r *run, notes, says int) {
		t.Helper()
		if len(r.notes) != notes || len(r.says) != says {
			t.Errorf("%d notes, want %d; %d sentences, want %d", len(r.notes), notes, len(r.says), says)
		}
	}
	t.Run("she asks back, and they answer", func(t *testing.T) {
		r := start()
		turn(r, windowLater)
		answer(r, "Which one?")
		after(r, 5*time.Second)
		count(t, r, 0, 0)
		turn(r, "The driver's.")
		if st, text := r.wish(t, "", "driver's window"); st != "ok" { // and the occasion is that of the turn before
			t.Fatal(text)
		}
		answer(r, "I'll ask you then.")
		after(r, time.Minute)
		count(t, r, 0, 0)
	})
	t.Run("she asks back, and nobody answers", func(t *testing.T) {
		r := start()
		turn(r, windowLater)
		answer(r, "Sure, I'll do that. Anything else?")
		after(r, promisedAsked)
		count(t, r, 1, 0)
	})
	t.Run("the place is asked for, and not told", func(t *testing.T) {
		r := start()
		turn(r, "Open my window when we get to Steinbach")
		if st, text := r.keep(context.Background(), map[string]any{"wish": "open my window", "tool": "cabin_management"}); st != "refused" || !strings.Contains(text, "Which one?") {
			t.Fatal(text)
		}
		answer(r, "There are two.")
		after(r, 5*time.Second)
		count(t, r, 0, 0)
		turn(r, "Never mind.")
		answer(r, "Okay.")
		after(r, time.Second)
		count(t, r, 1, 0)
		for _, row := range r.rows {
			if strings.Contains(fmt.Sprint(row), "Steinbach") {
				t.Errorf("a log has the place: %v", row)
			}
		}
	})
	t.Run("a note that nobody takes", func(t *testing.T) {
		r := start()
		turn(r, windowLater)
		answer(r, sheOpens)
		after(r, time.Second)
		after(r, time.Second)
		count(t, r, 1, 0)
		after(r, promisedLost)
		count(t, r, 1, 1)
		after(r, time.Hour)
		count(t, r, 1, 1)
	})
	t.Run("kept before the note was said", func(t *testing.T) {
		r := start()
		turn(r, windowLater)
		answer(r, sheOpens)
		after(r, time.Second)
		turn(r, "Yes.")
		r.wish(t, whenMoving, "window")
		answer(r, "I'll ask you then.")
		after(r, time.Minute)
		if count(t, r, 1, 0); r.backs != 1 {
			t.Error("the note is still to be said")
		}
	})
	t.Run("a routine of it", func(t *testing.T) {
		for status, notes := range map[string]int{"pending": 0, "refused": 1} {
			r := start()
			r.state = carstate.Driving
			turn(r, "Turn off the heating when we park.")
			if why := r.u.notNow(routinesTool, "Turn off the heating when we park.", "turn off the heating"); why != "" {
				t.Error(why)
			}
			r.u.hears(map[string]any{"ev": "tool", "name": routinesTool, "args": map[string]any{"intent": "PROPOSE"}, "result": map[string]any{"status": status}})
			answer(r, "Shall I keep that?")
			after(r, time.Minute)
			count(t, r, notes, 0)
		}
	})
	t.Run("taken back", func(t *testing.T) {
		r := start()
		turn(r, windowLater)
		r.drop(context.Background(), nil)
		answer(r, "Okay.")
		after(r, time.Minute)
		count(t, r, 0, 0)
	})
	t.Run("she said nothing", func(t *testing.T) {
		r := start()
		turn(r, windowLater)
		answer(r, "")
		after(r, time.Minute)
		count(t, r, 0, 0)
	})
	t.Run("it is so now", func(t *testing.T) {
		r := start()
		r.state = carstate.Driving
		turn(r, windowLater)
		answer(r, "It is open.")
		after(r, time.Minute)
		count(t, r, 0, 0)
		if why := r.u.notNow("cabin_open", windowLater, "open my window"); why != "" {
			t.Error(why)
		}
	})
	t.Run("whose yes a yes is", func(t *testing.T) {
		r := start()
		turn(r, windowLater)
		answer(r, sheOpens)
		turn(r, "Yes, open it now.")
		if why := r.u.notNow("cabin_open", "Yes, open it now.", "open it now"); why != "" {
			t.Errorf("they want it now: %s", why)
		}
		r = start()
		turn(r, windowLater)
		answer(r, sheOpens)
		told(r, "The tank is nearly empty. Ask whether to look for a station.")
		turn(r, "Yes.")
		if why := r.u.notNow("navigation_find", "Yes.", "yes"); why != "" {
			t.Errorf("a yes to another question: %s", why)
		}
		r = start() // kept, its time has come and she asked: their yes is a yes now
		turn(r, windowLater)
		r.wish(t, whenMoving, "driver's window")
		answer(r, "I'll ask you then.")
		if why := r.u.notNow("cabin_management", windowLater, "open my window"); !strings.Contains(why, "It is kept") {
			t.Errorf("kept, and done at once: %q", why)
		}
		r.state = carstate.Driving
		r.step(laterAgain)
		if len(r.asked) != 1 {
			t.Fatal("not asked")
		}
		told(r, r.asked[0])
		turn(r, "Yes.")
		if why := r.u.notNow("cabin_management", "Yes.", "yes"); why != "" {
			t.Errorf("asked, and their yes does nothing: %s", why)
		}
	})
}

// In her whole core, on her shipped rules: the note and the sentence come, and her log has the rows with no word of theirs.
func TestWhatWasPromisedInHerWholeCore(t *testing.T) {
	var mu sync.Mutex
	var notes []string
	home := carHome(t, mindServer(t, func(told string, _ []string) string {
		if isNote(told) {
			mu.Lock()
			notes = append(notes, told)
			mu.Unlock()
		}
		return sheOpens
	}, func(string) {}), "")
	runningWith(t, Options{Home: home, Rules: []string{shipped(t, true)}, Plugins: []string{t.TempDir()}}, func(c *Car) {
		if c.gate.G.NotNow == nil || c.later.promised.her()[0] != "Nina" {
			t.Error("her gate does not ask what is for later, or her name is not known")
		}
		if c.later.promised.can == nil || c.later.promised.more == nil {
			t.Error("a deed asked for now is not looked for")
		}
		typed := make(chan error, 1) // a dialogue that has ended takes nothing, and says nothing of it
		go func() { typed <- c.D.Do("type", "Nina, open my window when we drive off.") }()
		select {
		case err := <-typed:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(20 * time.Second):
			t.Fatal("her dialogue takes no words: has she ended? (another core on this machine has her address)")
		}
		for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			mu.Lock()
			n := len(notes)
			mu.Unlock()
			if n == 2 {
				break
			}
		}
		time.Sleep(3 * time.Second)
	})
	if len(notes) != 2 || !strings.Contains(notes[0], `"open my window", when the car drives off`) || !strings.Contains(notes[1], notKept) {
		t.Errorf("her mind was told %q", notes)
	}
	got := rows(t, home, "sys", "later")
	if len(got) != 2 || !strings.Contains(got[0], `"what":"not kept"`) || !strings.Contains(got[1], `"what":"not kept, said"`) || strings.Contains(strings.Join(got, ""), "window") {
		t.Errorf("her log: %q", got)
	}
}
