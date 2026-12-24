package carstate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	theia "github.com/perotheia/theia/go"
	smpb "github.com/perotheia/theia/go/msgs/system/services/sm"
	"golang.org/x/sys/unix"
)

// The platform's word is never read as more than it knows: of the states Theia's State Management has (its own
// generated list, so a state it gains is seen here), exactly three say how the car stands, and the machine's own are
// all unknown. Its words are its own: another case, a near word, her values and another source are unknown.
func TestTheMachinesLifecycleSaysNothingOfTheCar(t *testing.T) {
	want := map[string]string{"PARKED": Parked, "READY": Started, "DRIVING": Driving}
	said := map[string]int{}
	for n, full := range smpb.SmState_name {
		name := strings.TrimPrefix(full, "SmState_")
		if _, has := machine[name]; !has {
			t.Errorf("State Management's state %s (%d) has no row in the table", name, n)
		}
		w := want[name]
		if w == "" {
			w = StateUnknown
		}
		if got := From(SourceSM, name); got != w {
			t.Errorf("%s: %s, want %s", name, got, w)
		}
		said[From(SourceSM, name)]++
	}
	if len(machine) != len(smpb.SmState_name) {
		t.Errorf("the table has %d rows, State Management %d states", len(machine), len(smpb.SmState_name))
	}
	if said[Parked] != 1 || said[Started] != 1 || said[Driving] != 1 || said[StateUnknown] != len(smpb.SmState_name)-3 {
		t.Errorf("what its states say of the car: %v", said)
	}
	for _, word := range []string{"parked", "Parked", "PARK", "ready", "STARTED", "VEHICLE_PARKED", "VEHICLE_DRIVING", "DRIVING ", "", "6", "SmState_PARKED", StateUnknown} {
		if got := From(SourceSM, word); got != StateUnknown {
			t.Errorf("it says %q: %s, want unknown", word, got)
		}
	}
	// CONTROL: its own three words from a source nobody named, or another, are unknown
	for _, source := range []string{"", "fixture", "bench", "SM"} {
		for word := range want {
			if got := From(source, word); got != StateUnknown {
				t.Errorf("source %q says %s: %s, want unknown", source, word, got)
			}
		}
	}
}

// told: what a watch was told changed, as lines "state/word/why/moved".
type told struct {
	mu    sync.Mutex
	lines []string
}

func (c *told) changed(state, word, why string, moved bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lines = append(c.lines, fmt.Sprintf("%s/%s/%s/%v", state, word, why, moved))
}

func (c *told) take() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := strings.Join(c.lines, " | ")
	c.lines = nil
	return out
}

// Her rules read the source's last word while it is valid, and unknown otherwise: before the first answer, when
// nobody has answered for longer than a word is valid, with a word that says nothing of the car, and with a word
// stamped after now. A word's age is the age of her own last good answer. What changed is told once; whether only the
// reason changed is told apart from the value, so that her log can say "unknown because DEGRADED" and "unknown
// because nobody answers" and her rules are asked again only when the value moved.
func TestTheWatchReadsAValidWordAndNothingElse(t *testing.T) {
	const silent, nothing = "nobody answers", "its word says nothing of how the car stands"
	now := time.Unix(1000, 0)
	word, fail := "", errors.New("no such node")
	var c told
	w := &Watch{Now: func() time.Time { return now }, Changed: c.changed,
		Ask: func(context.Context) (string, error) { return word, fail }}
	step := func(what string, pass time.Duration, say string, wantState, wantTold string) {
		t.Helper()
		now = now.Add(pass)
		word, fail = say, nil
		if say == "-" {
			word, fail = "", errors.New("no answer")
		}
		w.Poll(context.Background())
		if got := c.take(); got != wantTold || w.State() != wantState {
			t.Errorf("%s: state %s, told %q; want %s, %q", what, w.State(), got, wantState, wantTold)
		}
	}
	if w.State() != StateUnknown {
		t.Errorf("before anything answered: %s", w.State())
	}
	step("her start, nobody answers", 0, "-", StateUnknown, "state_unknown//"+silent+"/false")
	step("still nobody", Every, "-", StateUnknown, "")
	step("parked", Every, "PARKED", Parked, "parked/PARKED//true")
	step("the same again", Every, "PARKED", Parked, "")
	step("ready", Every, "READY", Started, "started/READY//true")
	step("driving", Every, "DRIVING", Driving, "driving/DRIVING//true")
	step("the machine runs, the car not known", Every, "RUNNING", StateUnknown, "state_unknown/RUNNING/"+nothing+"/true")
	step("a component is missing", Every, "DEGRADED", StateUnknown, "state_unknown/DEGRADED/"+nothing+"/false")
	step("a state her build does not know", Every, "9", StateUnknown, "state_unknown/9/"+nothing+"/false")
	step("parked again", Every, "PARKED", Parked, "parked/PARKED//true")
	// no answer for less than a word is valid: its last word stands
	step("one question lost", Every, "-", Parked, "")
	step("three lost", 2*Every, "-", Parked, "")
	step("lost for longer than a word is valid", Valid, "-", StateUnknown, "state_unknown//"+silent+"/true")
	step("it is back", Every, "DRIVING", Driving, "driving/DRIVING//true")
	// with nobody answering, her rules read by her own clock alone
	word, fail = "", errors.New("no answer")
	now = now.Add(Valid)
	if w.State() != Driving {
		t.Errorf("CONTROL: a word exactly as old as it is valid: %s", w.State())
	}
	now = now.Add(time.Millisecond)
	if w.State() != StateUnknown {
		t.Errorf("a word older than it is valid: %s", w.State())
	}
	now = now.Add(-time.Hour) // her clock was set back: the word is stamped after now
	if w.State() != StateUnknown {
		t.Errorf("a word stamped after now: %s", w.State())
	}
}

// PARKED, AND NOTHING CHANGES FOR TEN SECONDS: the state is still parked, so a question still comes as a card (the
// reviewer's case). Asked at its pace, every answer renews the word and nothing is told twice. And with nobody asking
// at a pace at all, her core's own read asks at the moment it needs the state: once, not again while that answer is
// fresh, and again when it is not. When that question is not answered, a valid word still stands.
func TestACarParkedForTenSecondsIsStillParked(t *testing.T) {
	now := time.Unix(5000, 0)
	asks, fail := 0, error(nil)
	var c told
	w := &Watch{Now: func() time.Time { return now }, Changed: c.changed,
		Ask: func(context.Context) (string, error) { asks++; return "PARKED", fail }}
	w.Poll(context.Background())
	for i := 0; i < 20; i++ { // ten seconds at its pace
		now = now.Add(Every)
		w.Poll(context.Background())
		if w.State() != Parked {
			t.Fatalf("after %v parked: %s", time.Duration(i+1)*Every, w.State())
		}
	}
	if got := c.take(); got != "parked/PARKED//true" || asks != 21 {
		t.Errorf("told %q with %d questions; want the one change, 21 questions (her core's reads ask nothing while the word is fresh)", got, asks)
	}
	// nobody asks at a pace: ten seconds later her core needs the state
	now, asks = now.Add(10*time.Second), 0
	if w.State() != Parked || asks != 1 {
		t.Errorf("ten seconds unasked, then needed: %s after %d questions; want parked after 1", w.State(), asks)
	}
	now = now.Add(Fresh)
	if w.State() != Parked || asks != 1 {
		t.Errorf("needed again while the answer is fresh: %s, %d questions; want 1", w.State(), asks)
	}
	now = now.Add(time.Millisecond)
	if w.State() != Parked || asks != 2 {
		t.Errorf("needed when it is fresh no more: %s, %d questions; want 2", w.State(), asks)
	}
	// the question at need is not answered: the word stands while valid; and A FAILED ASKING IS REMEMBERED: she does
	// not ask again within Fresh of it, so a judging behind a source that is gone waits once, not at every read
	fail = errors.New("no answer")
	now = now.Add(Valid)
	if w.State() != Parked || asks != 3 {
		t.Errorf("needed, nobody answers, the word still valid: %s, %d questions", w.State(), asks)
	}
	now = now.Add(time.Millisecond)
	if w.State() != StateUnknown || asks != 3 {
		t.Errorf("needed a millisecond after a question nobody answered, the word too old: %s, %d questions; want unknown, 3", w.State(), asks)
	}
	now = now.Add(Fresh - time.Millisecond)
	if w.State() != StateUnknown || asks != 3 {
		t.Errorf("needed within Fresh of the failed question: %s, %d questions; want 3", w.State(), asks)
	}
	now = now.Add(time.Millisecond)
	if w.State() != StateUnknown || asks != 4 {
		t.Errorf("needed after Fresh: %s, %d questions; want 4", w.State(), asks)
	}
	fail = nil // CONTROL: the source back is read at the next need after Fresh
	now = now.Add(Fresh + time.Millisecond)
	if w.State() != Parked || asks != 5 {
		t.Errorf("CONTROL: the source back: %s, %d questions; want parked, 5", w.State(), asks)
	}
}

// Her core's read gives the source a short wait and no more: a source that does not answer holds her for needWait.
func TestTheReadAtNeedWaitsShortly(t *testing.T) {
	w := &Watch{Ask: func(ctx context.Context) (string, error) { <-ctx.Done(); return "", ctx.Err() }}
	began := time.Now()
	if s := w.State(); s != StateUnknown {
		t.Errorf("nobody answers: %s", s)
	}
	if d := time.Since(began); d < needWait-20*time.Millisecond || d > needWait+400*time.Millisecond {
		t.Errorf("she waited %v, want about %v", d, needWait)
	}
	began = time.Now() // and the next read does not wait again behind the same silence
	if s, d := w.State(), time.Since(began); s != StateUnknown || d > 100*time.Millisecond {
		t.Errorf("the next read: %s after %v, want unknown at once", s, d)
	}
}

// Of State Management's interface she calls GetState alone: its other operation asks the machine to update or shut
// down (RequestMode, message SmRequest), and nothing at run time would stop her. No file of her host names it.
func TestNothingOfHersAsksTheMachineForAMode(t *testing.T) {
	seen := 0
	err := filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		seen++
		for _, word := range []string{"SmRequest", "RequestMode", "ShutdownRequest", "UpdateRequest", "PowerOff"} {
			if strings.Contains(string(b), word) && !strings.HasSuffix(path, "carstate/carstate.go") {
				t.Errorf("%s names %s", path, word)
			}
		}
		return nil
	})
	if err != nil || seen < 20 {
		t.Fatalf("her host's files were not read: %d, %v", seen, err)
	}
	own, _ := os.ReadFile("carstate.go")
	if strings.Contains(string(own), "smpb.SmRequest") || strings.Count(string(own), "theia.Call[") != 1 || !strings.Contains(string(own), "theia.Call[*smpb.SmStateMsg](c, ref, &smpb.SmEmpty{})") {
		t.Error("the adapter's one call is not GetState alone")
	}
}

// Run asks at her start, at once, and goes on until its context ends.
func TestTheWatchAsksAtHerStart(t *testing.T) {
	var c told
	asked := make(chan struct{}, 64)
	w := &Watch{Changed: c.changed, Ask: func(context.Context) (string, error) { asked <- struct{}{}; return "PARKED", nil }}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()
	select {
	case <-asked:
	case <-time.After(200 * time.Millisecond):
		t.Fatal("not asked within 200 ms of her start")
	}
	select {
	case <-asked: // and again by its pace
	case <-time.After(2 * time.Second):
		t.Fatal("not asked a second time")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("it did not end with its context")
	}
	if got := c.take(); got != "parked/PARKED//true" || w.State() != Parked {
		t.Errorf("told %q, state %s", got, w.State())
	}
}

// With a real node at State Management's address: its state comes as its own name; a number her build has no name
// for comes as that number, and is unknown; with nobody there the question ends in time, with an error.
func TestStateManagementIsAskedOnTheWire(t *testing.T) {
	fd, err := unix.Socket(unix.AF_TIPC, unix.SOCK_RDM, 0)
	if err != nil {
		t.Skipf("no TIPC here (modprobe tipc): %v", err)
	}
	unix.Close(fd)
	base := 9100 + uint32(os.Getpid()%400)*20
	ask := askAt(theia.NewRef("sm_daemon", theia.Addr{Type: smType, Instance: base}))
	began := time.Now()
	if word, err := ask(context.Background()); err == nil || time.Since(began) > 3*smWait {
		t.Fatalf("nobody at its address: %q %v after %v, want an error within the wait", word, err, time.Since(began))
	}
	var mu sync.Mutex
	state := smpb.SmState_SmState_PARKED
	p := theia.NewProcess("sm_standin")
	n := p.Node("sm_daemon", theia.Addr{Type: smType, Instance: base})
	theia.OnCall(n, func(*smpb.SmEmpty) (*smpb.SmStateMsg, error) {
		mu.Lock()
		defer mu.Unlock()
		return &smpb.SmStateMsg{State: state}, nil
	})
	var modes atomic.Int32 // a mode asked of the machine: never hers
	theia.OnCall(n, func(*smpb.SmRequest) (*smpb.SmStateMsg, error) { modes.Add(1); return &smpb.SmStateMsg{}, nil })
	defer func() {
		if modes.Load() != 0 {
			t.Errorf("the machine was asked for a mode %d times", modes.Load())
		}
	}()
	up := make(chan bool)
	n.OnInit(func() error { close(up); return nil })
	done := make(chan int, 1)
	go func() { done <- p.Run() }()
	select {
	case <-up:
	case <-time.After(10 * time.Second):
		t.Fatal("the stand-in did not start")
	}
	defer func() { p.Stop(); <-done }()
	for _, c := range []struct {
		state      smpb.SmState
		word, want string
	}{
		{smpb.SmState_SmState_PARKED, "PARKED", Parked},
		{smpb.SmState_SmState_READY, "READY", Started},
		{smpb.SmState_SmState_DRIVING, "DRIVING", Driving},
		{smpb.SmState_SmState_DEGRADED, "DEGRADED", StateUnknown},
		{smpb.SmState(42), "42", StateUnknown},
	} {
		mu.Lock()
		state = c.state
		mu.Unlock()
		word, err := ask(context.Background())
		if err != nil || word != c.word || From(SourceSM, word) != c.want {
			t.Errorf("state %d: its word %q (%v) reads %s; want %q, %s", c.state, word, err, From(SourceSM, word), c.word, c.want)
		}
	}
	// the watch on the real question
	var c told
	w := &Watch{Ask: ask, Changed: c.changed}
	mu.Lock()
	state = smpb.SmState_SmState_READY
	mu.Unlock()
	w.Poll(context.Background())
	if got := c.take(); got != "started/READY//true" || w.State() != Started {
		t.Errorf("the watch on the wire: told %q, state %s", got, w.State())
	}
}
