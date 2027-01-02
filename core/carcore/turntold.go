package carcore

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/nina-ai-dev/nina-car/core/carcore/contracts"
	"github.com/nina-ai-dev/nina-car/core/carcore/port"
)

// What a person's words tell her rules that is no deed (her world's contract car_turn): how a thing of the car stands, a
// question about what it reports. Her voice has one tool for all of it; its choices, their words and the atom that comes
// of them are the contract's, so a port added there is hers to tell with nothing changed here. A word that is not the
// contract's, or a thing that her world does not read, is refused and nothing is told.
//
// What her rules conclude for a person to hear is said in the rule's own sentence: as the answer, in the turn that
// brought it; else when moment lets a word of its weight go (word_due, word_goes; word_back once the road is calm).

const turnNote = "told" // her notes' maker, and the head of their keys

// how each weight is said as a note of hers; any other weight as her own talk is.
var turnLevel = map[string]string{"grave": "urgent", "guidance": "urgent"}

type turnTold struct {
	c   *contracts.Turn
	set *contracts.Set
	ask func(ctx context.Context, atoms ...string) ([]string, error) // core.TellAsked
	due func(atoms ...string) ([]string, error)                      // core.Tell
	// reads: does her world read this key (its words, with commas between) for that port?
	reads func(port, key string) bool
	// through: who asks about the words of another contract, by its name, and what the answer is (the car's faults)
	through  map[string]func(ctx context.Context, key, atom string) (string, error)
	note     func(level, key, text string)
	question func(key, text string) // a question of hers: she listens for the answer
	back     func(atom string)      // a word is given back: for who else waits
	stop     func() error           // her voice stops, in the middle of what she says
	log      func(kind string, data map[string]any)

	one sync.Mutex // one turn's telling at a time

	mu      sync.Mutex
	turn    *[]string             // the turn being told: the sentences that answer it; nil: none
	waits   string                // ... and the sentence of a word that waits
	waiting map[string][]turnWord // by weight: concluded, and not let go yet
	queue   []turnEvent
	wake    chan struct{}
	broke   bool // her talk was broken off, and is not offered back yet
	offers  bool // ... and it is to be offered back, after what else is to be said
}

// turnWord: something for a person to hear: what was concluded (its name), and the sentence.
type turnWord struct{ of, sentence string }

// turnEvent: what her rules concluded outside a turn: a word of a weight, or that the weight is let go.
type turnEvent struct {
	weight string
	word   *turnWord
	back   bool
	stop   bool // her own talk is broken off
}

func newTurnTold(set *contracts.Set) *turnTold {
	c := set.Turn()
	if c == nil {
		return nil
	}
	return &turnTold{c: c, set: set, waiting: map[string][]turnWord{}, wake: make(chan struct{}, 1)}
}

// concluded: what a rule made, and its sentence (core.Config.Concluded). Her director is held: it is only noted down.
func (t *turnTold) concluded(made []string, sentence string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, a := range made {
		name, args := faultAtom(a)
		weight, says := t.c.Says[name]
		switch {
		case says && sentence != "" && t.turn != nil:
			if !slices.Contains(*t.turn, sentence) {
				*t.turn = append(*t.turn, sentence)
			}
		case says && sentence != "":
			t.queue = append(t.queue, turnEvent{weight: weight, word: &turnWord{name, sentence}})
		case name == "word_waits" && t.turn != nil:
			t.waits = sentence
		case name == "break_off":
			t.queue = append(t.queue, turnEvent{stop: true})
		case name == "word_goes", name == "word_back":
			t.queue = append(t.queue, turnEvent{weight: args[0], back: name == "word_back"})
		}
	}
	if len(t.queue) > 0 {
		select {
		case t.wake <- struct{}{}:
		default:
		}
	}
}

// A queued STOP belonged to the previous utterance. A new request also
// supersedes the offer, while a warning still leaves it owed.
func (t *turnTold) began(e map[string]any) {
	if t == nil || e["ev"] != "turn" {
		return
	}
	text, _ := e["text"].(string)
	if strings.TrimSpace(text) == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.queue = slices.DeleteFunc(t.queue, func(ev turnEvent) bool { return ev.stop })
	if note, _ := e["note"].(bool); !note {
		t.broke, t.offers = false, false
	}
}

// run says what was concluded outside a turn. What a word's own telling concludes comes by concluded again.
func (t *turnTold) run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.wake:
			t.beat()
		}
	}
}

func (t *turnTold) beat() {
	for {
		t.mu.Lock()
		if len(t.queue) == 0 { // what broke her talk off is said before her talk is offered back
			offers := t.offers
			t.offers = false
			t.mu.Unlock()
			if offers {
				t.note("important", turnNote+" go on", goOn)
			}
			return
		}
		ev := t.queue[0]
		t.queue = t.queue[1:]
		if ev.stop {
			t.broke, t.offers = true, false
			t.mu.Unlock()
			if err := t.stop(); err != nil {
				t.log("turn_told", map[string]any{"what": "not broken off", "err": err.Error()})
			}
			continue
		}
		if ev.word == nil {
			if ev.back && ev.weight == "talk" && t.broke {
				t.broke, t.offers = false, true
			}
			gone := t.waiting[ev.weight]
			delete(t.waiting, ev.weight)
			t.mu.Unlock()
			for _, w := range gone {
				t.say(ev.weight, w)
			}
			if ev.back {
				t.back("word_back(" + ev.weight + ")")
			}
			continue
		}
		if !slices.Contains(t.waiting[ev.weight], *ev.word) {
			t.waiting[ev.weight] = append(t.waiting[ev.weight], *ev.word)
		}
		t.mu.Unlock()
		if _, err := t.due("word_due(" + ev.weight + ")"); err != nil {
			t.log("turn_told", map[string]any{"what": "not told", "weight": ev.weight, "err": err.Error()})
		}
	}
}

func (t *turnTold) say(weight string, w turnWord) {
	// its name alone, and no thing and no sentence: her log is no record of who said what of which door
	t.log("turn_told", map[string]any{"what": "said", "of": w.of, "weight": weight})
	key := turnNote + " " + w.of
	if weight == "question" {
		t.question(key, "Your rules want this asked: \""+w.sentence+"\" Ask it now in one short question, and nothing else.")
		return
	}
	level := turnLevel[weight]
	if level == "" {
		level = "important"
	}
	t.note(level, key, "Your rules say: \""+w.sentence+"\" Tell them so now in one short sentence. Add nothing of your own, and call nothing for it.")
}

// goOn: what was broken off, for the road or for a grave word, is offered back, once.
const goOn = "You stopped in the middle of what you were telling them, because something else needed their attention. It is calm again. " +
	"Ask in one short sentence whether you shall go on. Do not go on by yourself."

const (
	turnNothing = "It was passed on, and your rules conclude nothing from it: change nothing, promise nothing."
	turnLate    = "It was passed on; your rules are busy, and what they say to it is told when they have said it. Promise nothing."
	turnFailed  = "It was not passed on: your rules did not answer. Say that you cannot take it in just now."
)

// told is her voice's tool.
func (t *turnTold) told(ctx context.Context, args map[string]any) (status, text string) {
	what, _ := args["what"].(string)
	i := slices.IndexFunc(t.c.Ports, func(p contracts.Port) bool { return short(p) == what })
	if i < 0 {
		return "refused", "Nothing was passed on: `what` is one of " + strings.Join(t.whats(), ", ") + "."
	}
	p := t.c.Ports[i]
	var key []string
	for _, k := range p.Keys {
		w, _ := args[k].(string)
		if !slices.ContainsFunc(p.Words[k], func(x contracts.Word) bool { return x.Word == w }) {
			return "refused", fmt.Sprintf("Nothing was passed on: for %s, `%s` is one of %s. If they said none of these, pass on nothing.", what, k, words(p, k, false))
		}
		key = append(key, w)
	}
	if p.Of != "" && !t.reads(p.Of, strings.Join(key[:len(key)-1], ",")) {
		return "refused", "Nothing was passed on: this car has no such thing there, or nothing in it knows of it. Do not say how it stands."
	}
	atoms := []string{p.Atom(strings.Join(key, ","), "")}
	for _, n := range p.With { // nothing measures it: its unknown, as the contract has it
		with, _ := t.set.Port(n)
		atoms = append(atoms, with.Atom(strings.Join(key, ","), ""))
	}
	t.one.Lock()
	defer t.one.Unlock()
	t.mu.Lock()
	t.turn, t.waits = &[]string{}, ""
	t.mu.Unlock()
	answer, out, err := "", []string(nil), error(nil)
	if through := t.through[p.From[p.Keys[0]]]; through != nil {
		answer, err = through(ctx, key[0], atoms[0])
		out = []string{}
	} else {
		out, err = t.ask(ctx, atoms...)
	}
	t.mu.Lock()
	said, waits := *t.turn, t.waits
	t.turn = nil
	t.mu.Unlock()
	// which port, and whether she had an answer: not what was said of what
	t.log("turn_told", map[string]any{"what": what, "answered": answer != "" || len(said) > 0, "waits": waits != "", "failed": err != nil})
	switch {
	case err != nil:
		return "failed", turnFailed
	case answer != "":
		said = append([]string{answer}, said...)
	case len(said) == 0 && waits != "":
		said = []string{waits}
	case len(said) == 0 && out == nil:
		return "done", turnLate
	case len(said) == 0:
		return "done", turnNothing
	}
	if answer == "" {
		return "done", "Your rules answer: \"" + strings.Join(said, " ") + "\" Say that in your words, and add nothing to it."
	}
	return "done", strings.Join(said, " ")
}

func short(p contracts.Port) string { return p.Name[strings.Index(p.Name, "/")+1:] }

func (t *turnTold) whats() (out []string) {
	for _, p := range t.c.Ports {
		out = append(out, short(p))
	}
	return out
}

// words: a key's words for her model, each with what it is.
func words(p contracts.Port, key string, full bool) string {
	var out []string
	for _, w := range p.Words[key] {
		if full && w.Is != "" {
			out = append(out, w.Word+" ("+w.Is+")")
		} else {
			out = append(out, w.Word)
		}
	}
	return strings.Join(out, ", ")
}

func (t *turnTold) tool() port.VoiceTool {
	about := "Ask the car's rule engine what follows from what the person's words tell about the car itself; nothing is done or changed by it. Call it whenever one of these was said, and say what it answers:"
	every := map[string][]string{} // a key's words over the ports
	props := map[string]any{"what": map[string]any{"type": "string", "enum": t.whats(), "description": "which of them was said"}}
	for _, p := range t.c.Ports {
		about += "\n- " + short(p) + ": " + p.Means
		for _, k := range p.Keys {
			about += " " + k + ": " + words(p, k, true) + "."
			for _, w := range p.Words[k] {
				if !slices.Contains(every[k], w.Word) {
					every[k] = append(every[k], w.Word)
				}
			}
		}
	}
	for _, k := range slices.Sorted(maps.Keys(every)) {
		slices.Sort(every[k])
		props[k] = map[string]any{"type": "string", "enum": every[k], "description": "for those that have it, as said above"}
	}
	return port.VoiceTool{Name: t.c.Tool, Read: true, Told: true, Description: about,
		Parameters: map[string]any{"type": "object", "properties": props, "required": []string{"what"}}, Call: t.told}
}
