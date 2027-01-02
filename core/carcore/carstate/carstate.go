// Package carstate is how her host reads the car's state: the one table that binds the state as its source says it
// to the four values her rules read (her director's driving unit, nina-narratives ontology/policy/driving, and the
// cabin's car family), and the watch that asks the source.
//
// The source is the State Management service of the vehicle platform (theia system/services/sm). Its own word is
// passed through From, and her rules are told the result. No other place maps a source's state, and no rule knows a
// source's word. (The table came from nina-car-plugin's carstate, word for word: her host needs it here.)
//
// Unknown is never parked: a state the table does not have, a stale one and none at all are StateUnknown, which
// her rules treat as driving.
package carstate

import (
	"context"
	"strings"
	"sync"
	"time"

	theia "github.com/perotheia/theia/go"
	smpb "github.com/perotheia/theia/go/msgs/system/services/sm"
)

// The four values her rules read, exactly one at a time (nina-core core/car.go has the same four).
const (
	Parked       = "parked"
	Started      = "started" // occupied, not moving, ready to drive
	Driving      = "driving"
	StateUnknown = "state_unknown"
)

// SourceSM names the one source her host reads: State Management of the vehicle platform. It is written to her log
// with every state taken. (A bench's or an emulator's stand-in would be another name; this build reads none.)
const SourceSM = "sm"

// sm's state (SmState, theia system/services/sm/package.art, read by StateMgmtCtl.GetState), by name. Three of its
// states say how the car stands. The six of the machine's lifecycle do not: RUNNING is "the machine runs and the
// vehicle's state is not known", and DEGRADED says a component is missing, not that the car stands. Every one of
// those is unknown, and unknown is treated as driving.
var machine = map[string]string{
	"OFF":      StateUnknown,
	"STARTING": StateUnknown,
	"RUNNING":  StateUnknown,
	"DEGRADED": StateUnknown,
	"UPDATE":   StateUnknown,
	"SHUTDOWN": StateUnknown,
	"PARKED":   Parked,  // standing and secured
	"READY":    Started, // started: ready to drive, standing
	"DRIVING":  Driving, // moving, or able to move at once
}

// From: the value her rules read for a word of the named source. A source that is not named is no source.
func From(source, word string) string {
	if source == SourceSM {
		if s, ok := machine[word]; ok {
			return s
		}
	}
	return StateUnknown
}

// How the source is asked (ruled on s-6cc9d47a, 24 December; Theia's State Management as theia read it there).
//
// Her rules read the state at the moment her core needs it: State asks then, with a short wait, unless the source was
// asked less than Fresh ago, answered or not (a judging reads the state each time: behind a source that is gone it
// waits once, not at every read). Besides that the source is asked every Every, only to notice a change while a question
// is held (its broadcast has no first value and is not repeated, so it is asked: IVI Core asks at the same pace,
// ivx-hmi ivi-core/node/CarWatch.cc).
//
// A word's age is the age of HER last good answer, by her own clock: the source's own stamp is the time of its last
// change, on a clock of its own, and says nothing of how old the observation is. A word stands for Valid: one
// question lost does not take a card off her screens. How fresh the source's own knowledge is, is the source's
// matter: State Management says RUNNING by itself 3 s after its last observation. So a source of State Management's
// that died is read as unknown after at most those 3 s and one question of hers; State Management itself gone, after
// Valid.
const (
	Every = 500 * time.Millisecond
	Fresh = 2 * Every
	// Valid is the car's map's number (car_state.valid_ms, nina-car-plugin world/car.map.yaml). Her host does not
	// read the map yet (it comes with the seats): until then this is its one place in her host.
	Valid = 2000 * time.Millisecond
	// needWait: how long her core waits for the source when it needs the state now
	needWait = 300 * time.Millisecond
)

// Watch asks the source and keeps its last word. State is what her rules read now; Changed is told each time what
// her log should say of the car's state is something else.
type Watch struct {
	// Ask: the source's own word now. An error: nobody answered. It ends with its context.
	Ask func(ctx context.Context) (word string, err error)
	Now func() time.Time // nil: the clock
	// Changed: the value her rules read (state), the source's own word it comes from ("" none in time), and why it
	// is unknown when it is ("" it is not); moved: the value changed, and not only the reason. Called from Poll.
	Changed func(state, word, why string, moved bool)

	asking sync.Mutex // one question at a time
	mu     sync.Mutex
	word   string
	at     time.Time // her last good answer, by her clock
	asked  time.Time // her last question's end, answered or not
	told   [3]string // state, word, why as last told
}

func (w *Watch) now() time.Time {
	if w.Now != nil {
		return w.Now()
	}
	return time.Now()
}

// Look is one look at the car's state: the value her rules read, where it is from, and how old her last good answer
// of the source is by her clock (Never: none yet).
type Look struct {
	State  string
	Source string
	Word   string // the source's own word ("" none in time)
	Why    string // why it is unknown, when it is
	Age    time.Duration
}

// Never is the age of an answer that never came.
const Never = time.Duration(-1)

// State: the value her rules read now (Look's).
func (w *Watch) State() string { return w.Look().State }

// Seen: the value of the source's last word, without asking and without waiting for anybody: unknown once that word is
// older than Valid, as with Look. Her rules are told it with every deed, asked while her director is held. Run asks
// every Every, so the word is as a rule no older than that.
func (w *Watch) Seen() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	s, _, _ := w.read()
	return s
}

// Look: the value her rules read now. If the source was not asked within Fresh, it is asked first, with a short
// wait. Then: its last word while that is valid; a word older than Valid, one stamped after now and none at all are
// unknown.
func (w *Watch) Look() Look {
	if !w.fresh() {
		w.asking.Lock()
		if !w.fresh() { // nobody asked meanwhile
			ctx, cancel := context.WithTimeout(context.Background(), needWait)
			w.ask(ctx)
			cancel()
		}
		w.asking.Unlock()
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	l := Look{Source: SourceSM, Age: Never}
	l.State, l.Word, l.Why = w.read()
	if !w.at.IsZero() {
		l.Age = w.now().Sub(w.at)
	}
	return l
}

// fresh: the source was asked within Fresh, whatever came of it.
func (w *Watch) fresh() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	age := w.now().Sub(w.asked)
	return age >= 0 && age <= Fresh
}

// ask asks once, keeps a good answer, and remembers that it asked.
func (w *Watch) ask(ctx context.Context) {
	word, err := w.Ask(ctx)
	w.mu.Lock()
	defer w.mu.Unlock()
	w.asked = w.now()
	if err == nil {
		w.word, w.at = word, w.asked
	}
}

// read: the value, the word it comes from and why it is unknown. Under mu.
func (w *Watch) read() (state, word, why string) {
	age := w.now().Sub(w.at)
	if age > Valid || age < 0 { // no answer yet: its time is the zero time, older than any
		return StateUnknown, "", "nobody answers"
	}
	if s := From(SourceSM, w.word); s != StateUnknown {
		return s, w.word, ""
	}
	return StateUnknown, w.word, "its word says nothing of how the car stands"
}

// Poll asks once and tells what changed since it last told.
func (w *Watch) Poll(ctx context.Context) {
	w.asking.Lock()
	w.ask(ctx)
	w.asking.Unlock()
	w.mu.Lock()
	state, said, why := w.read()
	now := [3]string{state, said, why}
	was := w.told
	if now == was {
		w.mu.Unlock()
		return
	}
	w.told = now
	w.mu.Unlock()
	if was[0] == "" {
		was[0] = StateUnknown // before the first answer her rules read unknown
	}
	if w.Changed != nil {
		w.Changed(state, said, why, state != was[0])
	}
}

// Run asks at her start and then every Every, until ctx ends. A source that comes back is asked again by the same
// pace: there is no connection to keep.
func (w *Watch) Run(ctx context.Context) error {
	t := time.NewTicker(Every)
	defer t.Stop()
	for {
		w.Poll(ctx)
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

// The ledger's address of Theia's State Management (theia system/services/sm; ivx-hmi ivi-core/node/CarWatch.cc
// asks the same), and how long its answer is waited for.
const (
	smType = 0x8001000D
	smWait = 700 * time.Millisecond
)

// AskSM is Ask for Theia's State Management: StateMgmtCtl.GetState, its state passed on by its own name ("PARKED",
// "DEGRADED"; a number her build does not know, as that number). Its address is the ledger's, moved as every node of
// a second stack on one host is (theia.Peer).
//
// GetState is the ONE operation of that interface she calls. It also has RequestMode (update, shutdown): nothing of
// hers ever sends it, and this package's test holds that no file of her host names its message.
func AskSM() func(ctx context.Context) (string, error) {
	return askAt(theia.Peer("sm_daemon", theia.Addr{Type: smType}))
}

func askAt(ref *theia.Ref) func(ctx context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		c, cancel := context.WithTimeout(ctx, smWait) // nobody there: no other sign than this deadline
		defer cancel()
		st, err := theia.Call[*smpb.SmStateMsg](c, ref, &smpb.SmEmpty{})
		if err != nil {
			return "", err
		}
		return strings.TrimPrefix(st.GetState().String(), "SmState_"), nil
	}
}
