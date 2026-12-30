package port

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/nina-ai-dev/nina-core/core"
	nlog "github.com/nina-ai-dev/nina-core/log"

	"github.com/nina-ai-dev/nina-car/core/carcore/discreet"

	ivx "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/ivx_plugin"
)

func protoName(s string) protoreflect.Name { return protoreflect.Name(s) }
func valueOf(v protoreflect.EnumValueDescriptor) protoreflect.Value {
	return protoreflect.ValueOfEnum(v.Number())
}

// fakeNode answers in the radio's place, in this process: the wire has its own test (carcore, live).
type fakeNode struct {
	mu    sync.Mutex
	phase string
	prob  string
	calls []string
	play  func(ctx context.Context) error // what happens to a play before its answer
	after string                          // the phase right after a play
	deaf  bool                            // its state cannot be read
}

func (n *fakeNode) set(phase, prob string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.phase, n.prob = phase, prob
}

func (n *fakeNode) ask(ctx context.Context, req, rep proto.Message) error {
	name := string(req.ProtoReflect().Descriptor().Name())
	n.mu.Lock()
	n.calls = append(n.calls, name)
	play, deaf := n.play, n.deaf
	n.mu.Unlock()
	m := rep.(*dynamicpb.Message)
	put := func(m protoreflect.Message, f, v string) {
		if d := m.Descriptor().Fields().ByName(protoName(f)); v != "" {
			m.Set(d, valueOf(enumValue(d.Enum(), v)))
		}
	}
	switch name {
	case "RadioNow":
		if deaf {
			return errors.New("no answer")
		}
		n.mu.Lock()
		defer n.mu.Unlock()
		put(m, "phase", n.phase)
		put(m, "problem", n.prob)
		return nil
	case "RadioPlay":
		n.mu.Lock()
		n.phase, n.prob = n.after, ""
		n.mu.Unlock()
		if play != nil {
			if err := play(ctx); err != nil {
				return err
			}
		}
	case "RadioStop":
		n.set("RADIO_STOPPED", "")
	}
	put(m, "reason", "PLUGIN_OK")
	return nil
}

func (n *fakeNode) made(what string) (c int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, x := range n.calls {
		if x == what {
			c++
		}
	}
	return c
}

type herSide struct {
	mu         sync.Mutex
	said       []string
	knows      string
	sounds     []bool
	things     []string // her log's rows of things declared
	undeclared []string // a thing her link did not take
	k          *core.Core
	log        *nlog.Log
	keeper     *discreet.Keeper // what holds a plugin's values before her log
	path       string           // her log's file
	a          *Agent
}

// radioLife is the test plugin loaded into a core with the car's real director, its node a fake.
func radioLife(t *testing.T, n *fakeNode) (*life, *herSide) { return radioLifeWith(t, n, nil) }

// radioLifeWith: radioLife in a car that tells people apart by where they sit (seats; nil: as the car is today).
func radioLifeWith(t *testing.T, n *fakeNode, seats *core.Seats) (*life, *herSide) {
	t.Helper()
	l, h, why := radioLifeAt(t, n, seats, "")
	if l == nil {
		t.Fatal("not loaded: ", why)
	}
	return l, h
}

// radioLifeAt: radioLifeWith for the plugin in root ("": the test plugin, or the real radio's). No life: she did not
// take it, and why is what her log says.
func radioLifeAt(t *testing.T, n *fakeNode, seats *core.Seats, root string) (*life, *herSide, string) {
	t.Helper()
	if root == "" {
		root = "testdata"
		if r := os.Getenv("RADIO_ROOT"); r != "" { // the real radio's folder (radio.sh)
			root = r
		}
	}
	return lifeWith(t, n.ask, seats, root)
}

// lifeWith: the one plugin of root, loaded into her core with the car's director, its node answered by ask.
func lifeWith(t *testing.T, ask func(ctx context.Context, req, rep proto.Message) error, seats *core.Seats, root string) (*life, *herSide, string) {
	t.Helper()
	return lifeOn(t, ask, seats, root, discreet.Open)
}

// lifeOn: lifeWith on her log as open opens it.
func lifeOn(t *testing.T, ask func(ctx context.Context, req, rep proto.Message) error, seats *core.Seats, root string,
	open func(path string, k *discreet.Keeper) (*nlog.Log, error)) (*life, *herSide, string) {
	t.Helper()
	car := os.Getenv("CAR_PERSONALITY")
	if car == "" {
		t.Skip("CAR_PERSONALITY not set")
	}
	images, _ := filepath.Glob(filepath.Join(car, "domains/build/car.image.v-*"))
	if len(images) != 1 {
		t.Fatalf("the car's image: %v", images)
	}
	keeper := &discreet.Keeper{} // her log as the car opens it
	path := filepath.Join(t.TempDir(), "log.db")
	L, err := open(path, keeper)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { L.Close() })
	k, err := core.Open(context.Background(), core.Config{Log: L, NoHome: true, Root: t.TempDir(), Temperament: "-", Seats: seats})
	if err != nil {
		t.Fatal(err)
	}
	if err := k.OpenDirector(core.DirectorConfig{Image: images[0], Ontology: filepath.Join(car, "domains/ontology")}); err != nil {
		t.Fatal(err)
	}
	h := &herSide{k: k, log: L, keeper: keeper, path: path}
	why := ""
	a := &Agent{ask: ask, work: make(chan func(), 16), plugins: map[uint32]*plugin{}, byTool: map[string]*plugin{}, loud: map[string]bool{}, cfg: Config{Core: k,
		Sounds: func(on bool) { h.mu.Lock(); h.sounds = append(h.sounds, on); h.mu.Unlock() },
		Log: func(kind string, d map[string]any) {
			L.Append(0, "sys", kind, "", "", d, 1)
			if kind == "plugin_refused" {
				why = fmt.Sprint(d["why"])
			}
			if e := fmt.Sprint(d["error"]); kind == "plugin_state" && strings.Contains(e, "a thing not declared") {
				h.mu.Lock()
				h.undeclared = append(h.undeclared, e)
				h.mu.Unlock()
			}
			if kind == "plugin_things" {
				h.mu.Lock()
				h.things = append(h.things, strings.TrimSuffix(fmt.Sprint(d["kind"], " ", d["things"], " ", d["twice"]), " []"))
				h.mu.Unlock()
			}
		},
		Say:  func(_, s string) { h.mu.Lock(); h.said = append(h.said, s); h.mu.Unlock() },
		Know: func(_, s string) { h.mu.Lock(); h.knows = s; h.mu.Unlock() }}}
	h.a = a
	keeper.Ask(a)
	found, not := ReadRecord([]string{root})
	if len(found) != 1 {
		t.Fatal(root, not)
	}
	p, err := a.know(found[0])
	if err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	p.up, p.cur = true, "1"
	a.load(p)
	a.mu.Unlock()
	(<-a.work)() // as her node's worker does it
	if p.live == nil {
		return nil, h, why
	}
	t.Cleanup(p.live.end)
	return p.live, h, ""
}

func (h *herSide) settled(t *testing.T, within time.Duration) string {
	t.Helper()
	for end := time.Now().Add(within); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		out := ""
		h.log.Read(context.Background(), 0, func(e nlog.Event) error {
			if e.Kind == "package-carry-later" {
				out = string(e.Data)
			}
			return nil
		}, "ontology")
		if out != "" {
			return out
		}
	}
	return ""
}

func (h *herSide) aloud() string { h.mu.Lock(); defer h.mu.Unlock(); return strings.Join(h.said, "\n") }

func playIt(l *life) (string, string) {
	return l.a.Call(context.Background(), "radio_play", map[string]any{"station": "Radio Paradise"})
}

// How a deed that was only sent ends: by what the plugin's state is, read when the plugin says it changed, and once
// more when its time is over.
func TestASentDeedIsSettledByTheState(t *testing.T) {
	for _, c := range []struct {
		name        string
		phase, prob string // the state that comes, "" none
		deaf        bool
		event       bool
		within      time.Duration
		want        string
		aloud       string // what she is told to say, "" nothing
	}{
		{"heard, and told", "RADIO_PLAYING", "", false, true, time.Second, `"status":"confirmed"`, ""},
		{"heard, the event lost", "RADIO_PLAYING", "", false, false, 5 * time.Second, `"status":"confirmed"`, ""},
		{"no sound", "RADIO_STOPPED", "RADIO_STATION_NO_SOUND", false, true, time.Second, `"status":"failed"`, "did not come about: {\"phase\":\"RADIO_STOPPED\",\"problem\":\"RADIO_STATION_NO_SOUND\""},
		// sent, then failed, and the plugin names no reason: she is owed a sentence all the same, and guesses at none
		{"refused, no problem named", "RADIO_STOPPED", "", false, true, time.Second, `"status":"failed"`, "gives no reason: {\"phase\":\"RADIO_STOPPED\""},
		// its time over, and nobody was told (revisor's finding 9): she says once what is true, and it is no failure
		{"still starting", "RADIO_STARTING", "", false, true, 5 * time.Second, `"status":"unknown"`, "has not happened yet. It is still under way and may happen by itself: {\"phase\":\"RADIO_STARTING\""},
		{"its state cannot be read", "", "", true, false, 5 * time.Second, `"status":"unknown"`, "whether it happened is not known, it does not answer"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			n := &fakeNode{phase: "RADIO_STOPPED", after: "RADIO_STARTING"}
			l, h := radioLife(t, n)
			began := time.Now()
			if st, text := playIt(l); st != "sent" || !strings.Contains(text, "Do not say that it is done") {
				t.Fatalf("%s %q", st, text)
			}
			// the look right after the answer: nothing is settled by "starting". Read over 150 ms: a window of 1 ns read
			// nothing and could not fail (revisor, finding 10d)
			if s := h.settled(t, 150*time.Millisecond); s != "" {
				t.Fatalf("settled by the state of the start: %s", s)
			}
			n.set(c.phase, c.prob)
			n.mu.Lock()
			n.deaf = c.deaf
			n.mu.Unlock()
			if c.event {
				l.look()
			}
			got, took := h.settled(t, c.within), time.Since(began)
			if !strings.Contains(got, c.want) {
				t.Errorf("%q after %v, want %s", got, took, c.want)
			}
			if !c.event && took < 2900*time.Millisecond {
				t.Errorf("settled after %v with no event: by what?", took)
			}
			time.Sleep(50 * time.Millisecond) // what she is told to say comes after the settling
			if a := h.aloud(); (a != "") != (c.aloud != "") || !strings.Contains(a, c.aloud) || strings.Count(a, "\n") != 0 {
				t.Errorf("aloud: %q, want %q, once", a, c.aloud)
			}
			if n.made("RadioPlay") != 1 {
				t.Errorf("called %d times", n.made("RadioPlay"))
			}
		})
	}
}

// The state of the station before must not settle the new play: only a look begun after the answer counts.
func TestAnOldStateSettlesNothing(t *testing.T) {
	n := &fakeNode{phase: "RADIO_PLAYING", after: "RADIO_PLAYING"}
	l, _ := radioLife(t, n)
	tool := l.pack.byName["radio_play"]
	later := l.wait(tool, "")
	playing := dynamicpb.NewMessage(l.pack.State.Reply)
	f := l.pack.State.Reply.Fields().ByName("phase")
	playing.Set(f, valueOf(enumValue(f.Enum(), "RADIO_PLAYING")))
	// the deed's pending read and replaced in one hold, whether or not it is still open: its follower may settle it
	// before (its answer window is 3 s here; ci on a loaded machine, 30 Dec 2026, took longer between two holds, the
	// test met nil with the lock held, and its cleanup's end waited for that lock ten minutes)
	l.mu.Lock()
	old := l.looks
	if d := l.open[""]; d != nil {
		old = d.after
		d.timer.Stop()
	}
	mine := &pending{tool: tool, later: make(chan core.Carried, 1), after: old + 1000, timer: time.NewTimer(time.Hour)}
	l.open[""] = mine
	l.mu.Unlock()
	l.took(old+1000, playing, nil)
	l.mu.Lock()
	if l.open[""] == nil {
		t.Error("settled by a look begun before the answer")
	}
	l.mu.Unlock()
	l.took(old+1001, playing, nil) // CONTROL
	l.mu.Lock()
	if l.open[""] != nil {
		t.Error("CONTROL: not settled by a look begun after it")
	}
	l.mu.Unlock()
	mine.timer.Stop()
	_ = later
}

// Its rules read the state now, and what they refuse is not called; and the person is told why in the plugin's own
// words, the sentence of its rule that refused ("The radio is not playing."), not that its rules "did not take it".
// CONTROL: while it sounds, stop is called once.
func TestWhatItsRulesRefuseIsNotCalled(t *testing.T) {
	n := &fakeNode{phase: "RADIO_STOPPED"}
	l, _ := radioLife(t, n)
	stop := func() (string, string) { return l.a.Call(context.Background(), "radio_stop", nil) }
	if st, text := stop(); st != "refused" || n.made("RadioStop") != 0 || text != "Not done: The radio is not playing. Say so; do not try another way." {
		t.Fatalf("%s %q, %d calls", st, text, n.made("RadioStop"))
	}
	n.mu.Lock()
	n.deaf = true
	n.mu.Unlock()
	if st, _ := stop(); st != "refused" || n.made("RadioStop") != 0 { // no readings: nothing is let through
		t.Fatalf("with no readings: %s, %d calls", st, n.made("RadioStop"))
	}
	n.mu.Lock()
	n.deaf, n.phase = false, "RADIO_PLAYING"
	n.mu.Unlock()
	if st, text := stop(); st != "done" || n.made("RadioStop") != 1 {
		t.Fatalf("CONTROL: %s %q, %d calls", st, text, n.made("RadioStop"))
	}
}

// Its process ends while a call is out, and while a deed is only sent: neither is known, the call is not made again,
// and from then on its tools say that it is not running.
// While the radio sounds her name comes first (carcore: program), also when its process goes while it does.
func TestSheIsToldThatItSounds(t *testing.T) {
	n := &fakeNode{phase: "RADIO_STOPPED", after: "RADIO_STARTING"}
	l, h := radioLife(t, n)
	told := func(want ...bool) {
		t.Helper()
		for end := time.Now().Add(2 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			select {
			case f := <-l.a.work:
				f()
			default:
			}
			h.mu.Lock()
			got := slices.Clone(h.sounds)
			h.mu.Unlock()
			if slices.Equal(got, want) {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("told %v, want %v", got, want)
			}
		}
	}
	playIt(l)
	time.Sleep(100 * time.Millisecond)
	told() // it starts, and nothing is heard yet: readings.yaml's sounds names the state, no atom's name does
	n.set("RADIO_PLAYING", "")
	l.look()
	told(true)
	l.look()
	time.Sleep(100 * time.Millisecond)
	told(true) // once
	n.set("RADIO_STOPPED", "")
	l.look()
	told(true, false)
	n.set("RADIO_PLAYING", "")
	l.look()
	told(true, false, true)
	l.a.mu.Lock()
	l.a.addr(l.a.plugins[1], false)
	l.a.mu.Unlock()
	told(true, false, true, false)
}

func TestItEndsWithSomethingOpen(t *testing.T) {
	n := &fakeNode{phase: "RADIO_STOPPED", after: "RADIO_STARTING"}
	l, h := radioLife(t, n)
	if st, _ := playIt(l); st != "sent" {
		t.Fatal(st)
	}
	l.a.mu.Lock()
	l.a.addr(l.a.plugins[1], false)
	l.a.mu.Unlock()
	if st, text := playIt(l); st != "refused" || !strings.Contains(text, "not running") {
		t.Errorf("%s %q", st, text)
	}
	if s := h.settled(t, time.Second); !strings.Contains(s, `"status":"unknown"`) {
		t.Errorf("%q", s)
	}
	for len(l.a.work) > 0 { // that it sounded, and its rules taken away
		(<-l.a.work)()
	}
	if len(h.k.PackageTools(core.FromVoice)) != 1 {
		t.Error("its card should stay and say that it is off")
	}
	if _, on := h.k.PackageOn(h.k.PackageTools(core.FromVoice)[0].Name); on {
		t.Error("its rules are still loaded")
	}
	if n.made("RadioPlay") != 1 || h.aloud() != "" {
		t.Errorf("%d calls, aloud %q", n.made("RadioPlay"), h.aloud())
	}

	broken := &fakeNode{phase: "RADIO_STOPPED", after: "RADIO_STARTING", play: func(context.Context) error { return errors.New("peer disconnected") }}
	l, _ = radioLife(t, broken)
	if st, text := playIt(l); st != "unknown" || broken.made("RadioPlay") != 1 {
		t.Errorf("the connection broke: %s %q, %d calls", st, text, broken.made("RadioPlay"))
	}
}

// A newer deed takes the open one's place: the state is about the newer.
func TestANewerDeedTakesItsPlace(t *testing.T) {
	n := &fakeNode{phase: "RADIO_STOPPED", after: "RADIO_STARTING"}
	l, h := radioLife(t, n)
	playIt(l)
	if st, text := l.a.Call(context.Background(), "radio_stop", nil); st != "done" {
		t.Fatalf("%s %q", st, text)
	}
	// the play that the stop displaced is not known, and never told as failed: it may have happened
	if s := h.settled(t, time.Second); !strings.Contains(s, `"status":"unknown"`) || strings.Contains(s, "failed") || h.aloud() != "" {
		t.Errorf("%q, aloud %q", s, h.aloud())
	}
}

// Ended before the one after it attached, or after: the new process is the one loaded, whichever is heard first.
func TestARestartInEitherOrder(t *testing.T) {
	for _, attachFirst := range []bool{true, false} {
		a := &Agent{work: make(chan func(), 16), cfg: Config{Plugins: []string{"testdata"}, Log: func(string, map[string]any) {}},
			plugins: map[uint32]*plugin{}, byTool: map[string]*plugin{}}
		found, _ := ReadRecord([]string{"testdata"})
		p, err := a.know(found[0])
		if err != nil {
			t.Fatal(err)
		}
		m := attachOf(p, "1")
		addr := func(up bool) { a.mu.Lock(); a.addr(p, up); a.mu.Unlock() }
		addr(true)
		a.attach(m)
		if p.cur != "1" || len(a.work) != 1 {
			t.Fatalf("the first: %q, %d", p.cur, len(a.work))
		}
		a.attach(m) // the same process again: nothing is loaded anew
		if len(a.work) != 1 {
			t.Fatal("loaded twice")
		}
		m2 := attachOf(p, "2")
		if attachFirst {
			a.attach(m2)
			addr(false)
			addr(true)
		} else {
			addr(false)
			addr(true)
			a.attach(m2)
		}
		if p.cur != "2" || p.next != "" || len(a.work) != 3 { // load, unload, load
			t.Errorf("attach first %v: cur %q next %q, %d pieces of work", attachFirst, p.cur, p.next, len(a.work))
		}
	}
}

// A plugin she refuses says Attach again every 5 s for good: the same claim with the same answer is one row in her
// log, and another claim is another row (revisor's finding 10c).
func TestARefusedAttachSaidAgainIsOneRow(t *testing.T) {
	var rows []string
	a := &Agent{work: make(chan func(), 16), plugins: map[uint32]*plugin{}, byTool: map[string]*plugin{},
		cfg: Config{Plugins: []string{"testdata"}, Log: func(kind string, d map[string]any) {
			if kind == "plugin_attach" {
				rows = append(rows, fmt.Sprint(d["start"], " ", d["reason"]))
			}
		}}}
	m := &attachMsg{Plugin: 7, Name: "cabin", Start: "s1", Version: "0.1.0", Model: "0000000000000000"}
	for i := 0; i < 3; i++ {
		if rep, err := a.attach(m); err != nil || !strings.Contains(rep.Reason.String(), "NO_SUCH") {
			t.Fatalf("%v %v", rep, err)
		}
	}
	if len(rows) != 1 {
		t.Errorf("the same refused claim three times: %d rows: %v", len(rows), rows)
	}
	m.Start = "s2" // another process of it
	a.attach(m)
	a.attach(m)
	if len(rows) != 2 || !strings.HasPrefix(rows[1], "s2 ") {
		t.Errorf("CONTROL: another claim is another row: %v", rows)
	}
}

// The model's word a node says covers its messages and their sizes (revisor's finding 10b): a node built with other
// sizes than the installed bounds.options does not attach. A node whose build still says the word of the messages
// alone is taken, and the row of its attach in her log says what that word does not cover.
func TestTheModelsWordCoversTheSizes(t *testing.T) {
	d := changed(t, "", "", "")
	why := ""
	a := &Agent{work: make(chan func(), 16), cfg: Config{Plugins: []string{filepath.Dir(d)}, Log: func(kind string, f map[string]any) {
		if kind == "plugin_attach" {
			why = fmt.Sprint(f["reason"], " ", f["why"])
		}
	}}, plugins: map[uint32]*plugin{}, byTool: map[string]*plugin{}}
	found, _ := ReadRecord([]string{filepath.Dir(d)})
	p, err := a.know(found[0])
	if err != nil {
		t.Fatal(err)
	}
	p.up = true
	built, bare := p.pack.Bound, p.pack.Model
	if len(built) != 16 || built == bare {
		t.Fatalf("the two words: %q, %q", built, bare)
	}
	say := func(model, start string) string {
		m := attachOf(p, start)
		m.Model = model
		r, err := a.attach(m)
		if r == nil { // judged right and its load asked for: no worker here decides it, so she gives no answer yet
			if err == nil || len(a.work) == 0 {
				t.Fatalf("no answer, %v, and %d loads asked for", err, len(a.work))
			}
			<-a.work
			a.mu.Lock()
			p.cur = "" // as before this process attached
			a.mu.Unlock()
			return "taken, its load asked for"
		}
		return r.Reason.String()
	}
	const taken = "taken, its load asked for"
	if r := say(built, "1"); r != taken || strings.Contains(why, "bounds.options") {
		t.Errorf("CONTROL, built with the installed files: %s, %q", r, why)
	}
	// from form 2 on a node says the word that covers the sizes, or does not attach
	if r := say(bare, "2"); !strings.HasSuffix(r, "OTHER_MODEL") {
		t.Errorf("the word of the messages alone, of a pack of form 2: %s, %q", r, why)
	}
	// a pack of the form before the line: its node's old word is taken, and her log says what it does not cover
	tools := filepath.Join(d, "nina/tools.yaml")
	was, err := os.ReadFile(tools)
	if err != nil || !strings.HasPrefix(string(was), "form: 2\n") {
		t.Fatalf("the test plugin says no form: %v", err)
	}
	if err := os.WriteFile(tools, []byte(strings.TrimPrefix(string(was), "form: 2\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := say(bare, "2"); r != taken || !strings.Contains(why, "does not cover bounds.options") {
		t.Errorf("the word of the messages alone, of a pack that says no form: %s, %q", r, why)
	}
	if err := os.WriteFile(tools, was, 0o644); err != nil {
		t.Fatal(err)
	}
	// the installed sizes change (an update of the plugin's folder); the node still says the word it was built with
	f := filepath.Join(d, "nina/bounds.options")
	b, err := os.ReadFile(f)
	if err != nil || !strings.Contains(string(b), "max_size:") {
		t.Fatalf("bounds.options: %v", err)
	}
	if err := os.WriteFile(f, []byte(strings.Replace(string(b), "max_size:", "max_size:1", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := say(built, "3"); !strings.HasSuffix(r, "OTHER_MODEL") || !strings.Contains(why, "installed: ") {
		t.Errorf("a node built with other sizes: %s, %q", r, why)
	}
}

// Who may not attach, and is told so.
func TestAnAttachThatIsRefused(t *testing.T) {
	a := &Agent{work: make(chan func(), 16), cfg: Config{Plugins: []string{"testdata"}, Log: func(string, map[string]any) {}},
		plugins: map[uint32]*plugin{}, byTool: map[string]*plugin{}}
	found, _ := ReadRecord([]string{"testdata"})
	p, _ := a.know(found[0])
	p.up = true
	said := map[string]string{} // each case's sentence is its own: a person can tell them apart
	for _, c := range []struct {
		name string
		to   func(m *attachMsg)
		want string
	}{
		{"unknown id", func(m *attachMsg) { m.Plugin = 7 }, "NO_SUCH"},
		{"another's name", func(m *attachMsg) { m.Name = "cabin" }, "NO_SUCH"},
		{"no start", func(m *attachMsg) { m.Start = "" }, "NO_SUCH"},
		{"other messages", func(m *attachMsg) { m.Model = "0000000000000000" }, "OTHER_MODEL"},
		{"CONTROL", func(*attachMsg) {}, "none yet"}, // judged right, its load asked for; no worker here decides it
	} {
		m := attachOf(p, "1")
		c.to(m)
		r, err := a.attach(m)
		if c.name == "CONTROL" {
			if r != nil || err == nil {
				t.Errorf("CONTROL: %v %v, want no answer while its load is not decided", r, err)
			}
		} else {
			if err != nil || !strings.HasSuffix(r.Reason.String(), c.want) {
				t.Fatalf("%s: %v %v", c.name, r, err)
			}
			// every no has one sentence for a person, its own, in words for a person in a car
			if r.Why == "" || len(r.Why) > 159 || !strings.HasSuffix(r.Why, ".") || said[r.Why] != "" || forAPerson(r.Why) != "" {
				t.Errorf("%s: its sentence %q (also said for %q; %s)", c.name, r.Why, said[r.Why], forAPerson(r.Why))
			}
			said[r.Why] = c.name
		}
		if loaded := len(a.work) > 0; loaded != (c.name == "CONTROL") {
			t.Errorf("%s: loaded %v", c.name, loaded)
		}
	}
}

// forAPerson: what in a sentence of hers for the Plugins card is no word for a person in a car ("" nothing): a
// file's name, a rule's or a field's name, a quoted word (ivx-controller, s-9421bfa0).
func forAPerson(s string) string {
	for _, bad := range []string{"_", "\"", "'", "`", "/", ".yaml", ".md", ".options", ".binpb", ".llp", "nina-", "{", "["} {
		if strings.Contains(s, bad) {
			return "it has " + bad
		}
	}
	return ""
}

type attachMsg = ivx.PluginAttach

func attachOf(p *plugin, start string) *attachMsg {
	return &attachMsg{Plugin: p.inst.ID, Name: p.inst.Name, Start: start, Version: p.inst.Version, Model: p.pack.Bound}
}

// readsOnly is the test plugin with its two reads alone: no deed, so no nina/rules and nothing read for rules.
func readsOnly(t *testing.T) string {
	t.Helper()
	d := changed(t, "", "", "")
	tools := filepath.Join(d, "nina", "tools.yaml")
	b, err := os.ReadFile(tools)
	if err != nil {
		t.Fatal(err)
	}
	head, _, _ := strings.Cut(string(b), "  - name: radio_play\n")
	_, reads, ok := strings.Cut(string(b), "  - name: radio_now\n")
	if !ok {
		t.Fatal("the test plugin has no radio_now")
	}
	if err := os.WriteFile(tools, []byte(head+"  - name: radio_now\n"+reads), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"nina/rules", "nina/readings.yaml"} {
		if err := os.RemoveAll(filepath.Join(d, f)); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

// A plugin whose tools all only read brings no rules: it is taken without nina/rules, nothing is loaded into her
// director (here she has none: loading would fail), its reads answer, and it goes without a package to take away.
// CONTROL: with one deed and no rules it is refused, by the deed's name; the whole test plugin is one with rules.
func TestAPluginThatOnlyReadsNeedsNoRules(t *testing.T) {
	if p := radioPack(t); !p.Rules || len(p.Verbs) == 0 {
		t.Fatalf("CONTROL: the test plugin's rules: %v, %d verbs", p.Rules, len(p.Verbs))
	}
	d := changed(t, "", "", "")
	os.RemoveAll(filepath.Join(d, "nina/rules"))
	if _, err := ReadPack(filepath.Join(d, "nina")); err == nil || !strings.Contains(err.Error(), "radio_play: by the model it is a deed, and its rules have no verb") {
		t.Fatalf("CONTROL: a deed without rules: %v", err)
	}
	d = readsOnly(t)
	pack, err := ReadPack(filepath.Join(d, "nina"))
	if err != nil || pack.Rules || len(pack.Tools) != 2 || len(pack.Verbs) != 0 {
		t.Fatalf("the pack: %+v, %v", pack, err)
	}
	if pre, err := pack.Prefix("radio"); err != nil || pre != "radio" {
		t.Errorf("its prefix: %q, %v", pre, err)
	}
	os.Mkdir(filepath.Join(d, "nina/rules"), 0o755) // the folder there and empty: then all of it is asked
	if _, err := ReadPack(filepath.Join(d, "nina")); err == nil || !strings.Contains(err.Error(), "intent.yaml") {
		t.Errorf("an empty nina/rules: %v", err)
	}
	os.Remove(filepath.Join(d, "nina/rules"))
	// what it is about: with no director nobody can say whether the word is a class of hers, and it is taken
	tools, err := os.ReadFile(filepath.Join(d, "nina/tools.yaml"))
	if err != nil || os.WriteFile(filepath.Join(d, "nina/tools.yaml"), append([]byte("about: music\n"), tools...), 0o644) != nil {
		t.Fatal(err)
	}

	n := &fakeNode{}
	n.set("RADIO_PLAYING", "")
	L, err := nlog.Open(filepath.Join(t.TempDir(), "log.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { L.Close() })
	k, err := core.Open(context.Background(), core.Config{Log: L, NoHome: true, Root: t.TempDir(), Temperament: "-"})
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var logged []string
	a := &Agent{ask: n.ask, work: make(chan func(), 16), plugins: map[uint32]*plugin{}, byTool: map[string]*plugin{}, loud: map[string]bool{}, cfg: Config{Core: k,
		Log: func(kind string, f map[string]any) {
			mu.Lock()
			logged = append(logged, fmt.Sprint(kind, " ", f["why"], f["error"]))
			mu.Unlock()
		},
		Say: func(_, _ string) {}}}
	found, why := ReadRecord([]string{filepath.Dir(d)})
	if len(found) != 1 {
		t.Fatal(why)
	}
	p, err := a.know(found[0])
	if err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	p.up, p.cur = true, "1"
	a.load(p)
	a.mu.Unlock()
	(<-a.work)()
	said := func() string { mu.Lock(); defer mu.Unlock(); return strings.Join(logged, "\n") }
	if p.live == nil {
		t.Fatalf("not loaded: %s", said()) // she has no director here: a package loaded would have been refused
	}
	if status, text := a.Call(context.Background(), "radio_now", nil); status != "ok" || !strings.Contains(text, "RADIO_PLAYING") {
		t.Errorf("its read: %s %q", status, text)
	}
	if s := said(); strings.Count(s, "plugin_read") != 1 { // a read that answered is a row in her log, as a deed's call is
		t.Errorf("the read is not one row in her log: %s", s)
	}
	a.mu.Lock()
	a.unload(p)
	a.mu.Unlock()
	for end := time.After(2 * time.Second); !strings.Contains(said(), "plugin_unloaded"); { // whatever else her worker has first
		select {
		case f := <-a.work:
			f()
		case <-end:
			t.Fatalf("never unloaded: %s", said())
		}
	}
	if s := said(); !strings.Contains(s, "plugin_unloaded <nil> <nil>") || strings.Contains(s, "plugin_refused") {
		t.Errorf("her log: %s", s)
	}
	if status, _ := a.Call(context.Background(), "radio_now", nil); status == "ok" {
		t.Error("gone, its read still answers")
	}
}

// Its rules mean what their lines say (revisor's finding 8): another station is asked of the radio only while it is
// on; with the radio off its rules refuse it, and nothing is called.
func TestAnotherStationOnlyWhileTheRadioIsOn(t *testing.T) {
	n := &fakeNode{phase: "RADIO_STOPPED", after: "RADIO_STARTING"}
	l, _ := radioLife(t, n)
	if st, text := l.a.Call(context.Background(), "radio_next", nil); st != "refused" || n.made("RadioNext") != 0 {
		t.Errorf("another station with the radio off: %s %q, %d calls", st, text, n.made("RadioNext"))
	}
	n.set("RADIO_PLAYING", "")
	if st, text := l.a.Call(context.Background(), "radio_next", nil); st != "sent" || n.made("RadioNext") != 1 {
		t.Errorf("CONTROL, with the radio on: %s %q, %d calls", st, text, n.made("RadioNext"))
	}
}
