package carcore

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nina-ai-dev/nina-car/core/carcore/carstate"
	"github.com/nina-ai-dev/nina-car/core/carcore/faults"
)

// carfaults.go: WHAT THE CAR REPORTS AS WRONG WITH ITSELF. Package faults makes the contract's atoms (nina-narratives
// interfaces/car/car_faults.yaml) of the diagnostics plugin's state; here they are told to her rules (ontology/policy/faults),
// and what those conclude is said: what, when and how often are theirs. She says the plugin's own title and advice, and no
// code. The screen and the history are the plugin's, and need no word of hers.
//
// What was told, what waits and what was left for this drive is kept by her director (rules.keep): none of it is kept here.

const (
	faultPlugin  = "diagnostics"         // whose state is read
	faultExplain = "diagnostics_explain" // its tool for one code in full
	faultNote    = "faults"              // her notes' maker, and the head of their keys
	// faultsAgain: with a report open and nothing changed, her rules are asked again: what holds a calm word back may be
	// more than the road and how the car stands.
	faultsAgain = 30 * time.Second
	// faultTries: a look over the open reports that her rules failed at is asked again so often: the next one says the same.
	// faultHolds: what changed comes once, and may be "stop": it is told again for ten minutes of looks before it is given up.
	faultTries = 3
	faultHolds = 600
)

// faultBeats: how often the plugin's state is looked at. (A variable for her tests alone: theirs are their own.)
var faultBeats = time.Second

// carFaults tells her rules of the car's reports and says what they conclude.
type carFaults struct {
	c *faults.Contract
	w *faults.World
	// state: the plugin's (port.Agent.StateOf); an error: nobody is heard
	state func(ctx context.Context) ([]byte, error)
	// explain: one code in the plugin's words ("" not known, or no answer)
	explain func(ctx context.Context, code string) (title, advice string)
	tell    func(atoms ...string) ([]string, error) // core.Tell
	// asks: a person's turn asks: core.TellAsked, which adds who asks and where they spoke from
	asks func(ctx context.Context, atoms ...string) ([]string, error)
	car  func() string                        // carstate's word
	road func() string                        // the road's atom as each question has it; "": nobody reads it
	say  func(level, key, text, words string) // a note of hers
	log  func(kind string, data map[string]any)
	now  func() time.Time

	telling sync.Mutex // one question and what comes of it at a time
	owed    [][]string // beats not told yet: the first failed
	tries   int
	seen    string // how the car and the road were at the last settlement
	settled time.Time
	deaf    bool // the plugin's state was not read at the last look

	mu     sync.Mutex          // what is below, and w
	codes  map[string]string   // the codes reported now, each with its system
	groups map[string][]string // a group's members, as her rules concluded them last
	said   []faultWord         // concluded, and not let go yet
}

// faultWord: what her rules concluded is to be said, and of which system (gone: of each, a space between them).
type faultWord struct{ what, of, kind, drive string }

// beat: the plugin's state is looked at once, what changed is told, and with it every open report is looked over.
func (f *carFaults) beat(ctx context.Context) {
	var s *faults.State
	b, err := f.state(ctx)
	if err == nil {
		s, err = faults.Decode(b, f.c)
	}
	now, car := f.now(), f.car()
	f.mu.Lock()
	if s != nil {
		f.codes = map[string]string{}
		for _, x := range s.Faults {
			f.codes[x.Code] = x.System
		}
	}
	begins := f.w.Drive(car == carstate.Parked, car != carstate.StateUnknown, now)
	before := f.w.Open()
	edges := f.w.Step(s, now)
	open := f.w.Open()
	f.mu.Unlock()
	if deaf := err != nil; deaf != f.deaf { // never the error's words
		f.deaf = deaf
		f.log("faults", map[string]any{"what": "heard", "is": !deaf})
	}
	f.telling.Lock()
	defer f.telling.Unlock()
	how := car + " " + f.road()
	if begins { // a beat of its own, before what changed on this drive
		f.owed = append(f.owed, append([]string{"fault_start"}, checks(before)...))
	}
	// When the car or the road changes she is asked with no report open too: her rules may still hold a word of one that is over
	// ("that is gone"), which waits for a calm road and for a question to go out with.
	if len(edges) > 0 || len(f.owed) == 0 && (how != f.seen || len(open) > 0 && now.Sub(f.settled) >= faultsAgain) {
		f.owed = append(f.owed, append(edges, checks(open)...))
	}
	if len(edges) > 0 || begins {
		f.log("faults", map[string]any{"what": "changed", "begins": begins, "told": edges, "open": open, "codes": f.codesOf(open)})
	}
	f.seen = how
	for len(f.owed) > 0 {
		out, err := f.ask(f.owed[0]...)
		if err != nil {
			most := faultTries
			if slices.ContainsFunc(f.owed[0], func(a string) bool { return !strings.HasPrefix(a, "fault_check(") }) {
				most = faultHolds
			}
			if f.tries++; f.tries == faultTries || f.tries == most {
				f.log("faults", map[string]any{"what": "not told", "atoms": f.owed[0], "err": err.Error(), "given_up": f.tries == most})
			}
			if f.tries < most {
				return // the next beat
			}
		}
		f.owed, f.tries, f.settled = f.owed[1:], 0, now
		f.conclude(ctx, out...)
	}
}

func checks(open []string) (out []string) {
	for _, s := range open {
		out = append(out, "fault_check("+s+")")
	}
	return out
}

func (f *carFaults) codesOf(systems []string) (out []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, s := range systems {
		code, _ := f.w.Of(s)
		out = append(out, code)
	}
	return out
}

// ask: one question of the faults' own, with how the car stands. The road comes with every question, where her world
// reads it; where nothing does, it is not known, which her rules have a word for. telling is held.
func (f *carFaults) ask(atoms ...string) ([]string, error) { return f.tell(f.stands(atoms...)...) }

func (f *carFaults) stands(atoms ...string) []string {
	atoms = append(slices.Clone(atoms), "car("+f.car()+")")
	if f.road() == "" {
		atoms = append(atoms, "road(road_unknown)")
	}
	return atoms
}

// turn: a person's words about a system's report, ATOM (car_turn: they ask about it, or leave it for this drive). Whose
// word counts is her rules'. What they let her say now is the answer, and is said nowhere else; what waits is said later.
func (f *carFaults) turn(ctx context.Context, system, atom string) (string, error) {
	f.telling.Lock()
	defer f.telling.Unlock()
	f.mu.Lock()
	open := slices.Contains(f.w.Open(), system)
	f.mu.Unlock()
	switch {
	case f.deaf:
		return "What the car reports cannot be read now. Say so, and nothing else about it.", nil
	case !open:
		return "The car reports nothing of that now. That is not a word that all is well.", nil
	}
	out, err := f.asks(ctx, f.stands(append([]string{atom}, checks([]string{system})...)...)...)
	if err != nil {
		f.log("faults", map[string]any{"what": "not told", "atoms": []string{atom}, "err": err.Error()})
		return "", err
	}
	if out == nil { // busy: told late, and what they say to it then comes by concluded
		return turnLate, nil
	}
	say, _ := f.let(out...)
	var text []string
	for _, w := range say {
		t, _ := f.words(ctx, w)
		text = append(text, t)
		f.log("faults", map[string]any{"what": "answered", "word": w.what, "of": w.of, "kind": w.kind, "drive": w.drive})
	}
	return strings.Join(text, " "), nil
}

// done: a tool of the car was called and answered. Asked for one code in full, the person has the answer from the plugin
// itself: her rules hear that they asked, so the same is no news later, and their own answer is not said beside it.
func (f *carFaults) done(tool string, args map[string]any) {
	code, _ := args["code"].(string)
	if tool != faultExplain || code == "" {
		return
	}
	f.mu.Lock()
	system := f.codes[code]
	for _, s := range f.w.Open() {
		if c, _ := f.w.Of(s); c == code {
			system = s
		}
	}
	open := system != "" && slices.Contains(f.w.Open(), system)
	f.mu.Unlock()
	if !open {
		return
	}
	f.telling.Lock()
	defer f.telling.Unlock()
	out, err := f.ask("fault_ask("+system+")", "fault_check("+system+")")
	if err != nil {
		f.log("faults", map[string]any{"what": "not told", "atoms": []string{"fault_ask(" + system + ")"}, "err": err.Error()})
		return
	}
	f.conclude(context.Background(), slices.DeleteFunc(out, func(a string) bool {
		p, x := faultAtom(a)
		return p == "fault_bundle" || p == "fault_says" && len(x) == 3 && x[0] == system
	})...)
}

// faultAtom: an atom's name and its arguments.
func faultAtom(a string) (string, []string) {
	name, in, _ := strings.Cut(strings.ReplaceAll(a, " ", ""), "(")
	return name, strings.Split(strings.TrimSuffix(in, ")"), ",")
}

// concluded: what one of the questions concluded late, when her rules were busy at the asking: all its atoms in one line, a
// space between them (core.Config.Late; what other questions concluded late comes here too).
func (f *carFaults) concluded(atoms string) {
	f.conclude(context.Background(), strings.Fields(atoms)...)
}

// conclude: what one question concluded. A word is said when moment lets it go (word_goes), at once or when it is given back
// on a calm road (word_back); until then it waits.
func (f *carFaults) conclude(ctx context.Context, out ...string) {
	say, grave := f.let(out...)
	for _, w := range say {
		f.speak(ctx, w, grave)
	}
}

// let: the words that are let go by what was concluded, and whether as a grave one.
func (f *carFaults) let(out ...string) (say []faultWord, grave bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	// Earlier words wait for talk specifically. A new grave word can pass them.
	held := f.said
	f.said = nil
	talk, grave := f.take(out...)
	current := f.said
	f.said = held
	for _, a := range out {
		p, x := faultAtom(a)
		if p == "fault_closed" && len(x) == 1 {
			f.said = slices.DeleteFunc(f.said, func(w faultWord) bool { return w.of == x[0] })
		}
	}
	for _, w := range current {
		f.said = slices.DeleteFunc(f.said, func(old faultWord) bool { return old.of == w.of })
	}
	if grave && !talk {
		return together(current), true
	}
	f.said = append(f.said, current...)
	if talk {
		say, f.said = together(f.said), nil
	}
	return say, grave
}

// together: what is gone, in one word, where the first of it stood: several notes at once are told by their titles alone,
// and the title of a fault that is over sounds like a fault.
func together(said []faultWord) (out []faultWord) {
	at := -1
	for _, w := range said {
		switch {
		case w.what != "gone":
			out = append(out, w)
		case at < 0:
			at, out = len(out), append(out, w)
		default:
			out[at].of += " " + w.of
		}
	}
	return out
}

// take: the words among what was concluded, kept until they are let go, and whether moment lets one go now, a grave one. mu is
// held.
func (f *carFaults) take(out ...string) (goes, grave bool) {
	for _, a := range out {
		switch p, x := faultAtom(a); {
		case p == "word_goes", p == "word_back":
			goes, grave = goes || x[0] == "talk", grave || x[0] == "grave"
		case p == "fault_member" && len(x) == 2:
			if f.groups == nil {
				f.groups = map[string][]string{}
			}
			if !slices.Contains(f.groups[x[0]], x[1]) {
				f.groups[x[0]] = append(f.groups[x[0]], x[1])
			}
		case p == "fault_says" && len(x) == 3:
			f.wait(faultWord{what: "says", of: x[0], kind: x[1], drive: x[2]})
		case p == "fault_bundle" && len(x) == 2:
			f.wait(faultWord{what: "bundle", of: x[0], drive: x[1]})
		case p == "fault_gone" && len(x) == 1:
			f.wait(faultWord{what: "gone", of: x[0]})
		}
	}
	return goes, grave
}

// wait: a newer word about the same takes the older one's place. mu is held.
func (f *carFaults) wait(w faultWord) {
	f.said = append(slices.DeleteFunc(f.said, func(o faultWord) bool { return o.of == w.of }), w)
}

// what a report means for the drive, where the plugin has no advice of its own, in the words its own prompt has for her.
// Driving on is never called safe: nothing is said of it.
var faultDrive = map[string]string{"stop": "Stop where it is safe, and do not drive on.",
	"carefully": "Drive on carefully and have it looked at soon.", "unknown": "I cannot say whether you may drive on."}

// how each telling begins: for the person to read, and what it is, for her model.
var faultKind = map[string]struct{ words, about string }{
	"first_warning": {"The car reports: ", "The car has just reported a fault of its own."},
	faultBack:       {"The car reports again: ", "A fault that had gone on this drive is back."},
	"worse":         {"More serious now: ", "A fault they know of has become more serious."},
	"reminder":      {"Still reported by the car: ", "They know this fault from before, and the car still reports it: remind them."},
	"answer":        {"The car reports: ", "They asked about this fault."},
}

// faultBack: the telling of a fault that was gone.
const faultBack = "back_again"

// wholly: what is said in the car's own sentence and not in hers: that it is over, or back, is in its first words, and a
// title alone says neither.
func wholly(words string) string {
	return "Say this to them now, whole and from its first word: \"" + words + "\" Add nothing to it, and call nothing for it."
}

const faultUnexplained = "a fault that nobody here can explain"

// inFull: a system's report in the plugin's words: its gravest code's title and advice.
func (f *carFaults) inFull(ctx context.Context, system string) (title, advice string) {
	f.mu.Lock()
	code, title := f.w.Of(system)
	f.mu.Unlock()
	if code != "" {
		t, a := f.explain(ctx, code)
		if advice = a; title == "" {
			title = t
		}
	}
	if title == "" {
		title = faultUnexplained
	}
	return title, advice
}

// speak: a word of her rules, said as a note of hers.
func (f *carFaults) speak(ctx context.Context, w faultWord, grave bool) {
	level := "important+asleep" // her rules say that it is said now: asleep too, and she stays asleep
	if grave {
		level = "urgent"
	}
	text, words := f.words(ctx, w)
	f.say(level, faultNote+" "+w.of, text, words)
	f.log("faults", map[string]any{"what": "said", "word": w.what, "of": w.of, "kind": w.kind, "drive": w.drive})
}

// words: a word of her rules in the plugin's words, for her model and for the person to read. No code is in it: she has
// them from the plugin's tools when asked.
func (f *carFaults) words(ctx context.Context, w faultWord) (text, words string) {
	const how = " Tell them now in one or two short sentences, in your words: what it is, and what to do. Add no cause, no comfort and no code, and call nothing for it."
	switch w.what {
	case "gone":
		var titles []string
		for _, s := range strings.Fields(w.of) {
			title, _ := f.inFull(ctx, s)
			titles = append(titles, strings.TrimSuffix(title, "."))
		}
		words = "The car no longer reports this: "
		if len(titles) > 1 {
			words = "The car no longer reports these: "
		}
		words += sentence(strings.Join(titles, "; "))
		text = "A fault they were told of is over. " + wholly(words) + " It is not known whether anything was repaired: do not say so, and do not say that all is well."
	case "bundle":
		f.mu.Lock()
		open := f.w.Open()
		members := slices.Clone(f.groups[w.of])
		f.mu.Unlock()
		var titles []string
		for _, s := range members {
			if slices.Contains(open, s) {
				title, _ := f.inFull(ctx, s)
				titles = append(titles, title)
			}
		}
		all := strings.Join(titles, "; ")
		if all == "" {
			all = "several faults that count together"
		}
		words = "The car reports, together: " + sentence(all) + " " + faultDrive[w.drive]
		text = "The car reports faults that are more serious together than each is alone: \"" + all + "\". What to do: \"" + faultDrive[w.drive] + "\"" + how
	default:
		k, known := faultKind[w.kind]
		if !known {
			k = faultKind["first_warning"]
		}
		title, advice := f.inFull(ctx, w.of)
		if advice == "" {
			advice = faultDrive[w.drive]
		}
		words = strings.TrimSpace(k.words + sentence(title) + " " + advice)
		if w.kind == faultBack {
			return k.about + " " + wholly(words), words
		}
		text = k.about + " In the car's own words: \"" + title + "\"."
		if advice != "" {
			text += " What to do: \"" + advice + "\""
		} else {
			text += " It names nothing to do, and that is not a word that all is well."
		}
		text += how
	}
	return text, words
}

// sentence: words as a sentence that has its end.
func sentence(s string) string {
	if s == "" || strings.ContainsAny(s[len(s)-1:], ".!?") {
		return s
	}
	return s + "."
}

func (f *carFaults) run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			f.beat(ctx)
		}
	}
}

// explainBy: one code in the plugin's words, by its tool that reads.
func explainBy(look func(ctx context.Context, tool string, args map[string]any) (status, text string)) func(context.Context, string) (string, string) {
	return func(ctx context.Context, code string) (string, string) {
		ctx, cancel := context.WithTimeout(ctx, time.Second) // a warning does not wait longer for its wording
		defer cancel()
		status, text := look(ctx, faultExplain, map[string]any{"code": code})
		var is struct {
			Advice string
			Fault  struct{ Title string }
		}
		if status != "ok" || json.Unmarshal([]byte(text), &is) != nil {
			return "", ""
		}
		return is.Fault.Title, is.Advice
	}
}

// roadOf: the road's atom among her world's readings ("": none).
func roadOf(readings []string) string {
	for _, a := range readings {
		if strings.HasPrefix(a, "road(") {
			return a
		}
	}
	return ""
}
