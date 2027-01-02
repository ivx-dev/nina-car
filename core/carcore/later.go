package carcore

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nina-ai-dev/nina-car/core/carcore/carstate"
	"github.com/nina-ai-dev/nina-car/core/carcore/port"
	"github.com/nina-ai-dev/nina-core/dialoguegate"
)

// later.go: A WISH FOR LATER ("open my window when we are there"). Its rules are nina-narratives ontology/policy/later (Volume III,
// V03-C09-S02): what was wished for later is an occasion to ask, never consent. When the time comes she asks once, on a road that
// lets her; what they say then is a request like any other, with every check of its own. It is over when it was asked, taken
// back or done meanwhile, or with the trip.
//
// Her rules know a wish as a deed on a class, with the kind of its occasion. It is kept here, with the person's words, the call that
// would do it and what is waited for, and told to them again together with its time: a car's director keeps nothing from one question
// to the next while rules.keep is off, and with it on, twice told is one wish. Nothing of the words, the call or a place is for a log.
//
// It lives as long as her process: a trip's wish is not carried over a start.

const (
	laterTool     = "later_keep"
	laterDropTool = "later_drop"
	laterNote     = "later" // the key of her note and of her silent context
	// laterMost: so many wishes wait at once.
	laterMost = 8
	// laterAgain: after the time has come and her rules let her say nothing (a busy road), they are told again.
	laterAgain = 4 * time.Second
	// tripOver: parked so long, the trip was another one.
	tripOver = 2 * time.Hour
)

// What a wish waits for.
const (
	whenParked  = "parked"
	whenMoving  = "driving"
	whenArrived = "arrived"
	whenPlace   = "place" // the car is at a place, wherever it is guiding to: Navigation says it (its tool navigation_near)
)

// its kinds as her rules have them (type occasion), and in words, after "when".
var (
	occasionOf = map[string]string{whenParked: "at_state", whenMoving: "at_state", whenArrived: "at_place", whenPlace: "at_place"}
	inWords    = map[string]string{whenParked: "the car is parked", whenMoving: "the car drives off", whenArrived: "you are where the navigation is guiding to"}
	comeTrue   = map[string]string{whenParked: "The car is parked now.", whenMoving: "The car is driving now.", whenArrived: "You have arrived."}
)

type laterWish struct {
	n           int // as her context counts it
	words       string
	when        string
	deed, class string
	tool        string
	args        map[string]any
	place       map[string]any // whenPlace: as Navigation is asked
	name        string         // and what it is called there
	kept        time.Time
	told        time.Time // that its time has come, last
}

func (w laterWish) atom(pred string) string {
	return fmt.Sprintf("%s(%s,%s,%s)", pred, w.deed, w.class, occasionOf[w.when])
}

// laters keeps the wishes and tells her rules of them.
type laters struct {
	tell func(atoms ...string) ([]string, error) // core.Tell
	// deedOf: what a call of a plugin's tool is to her rules (port.Agent.DeedOf)
	deedOf func(tool string, args map[string]any) (deed, class string, ok bool)
	car    func() string // carstate's word
	// arrived: whether guidance has ended at its destination; known false: nobody can tell
	arrived func(ctx context.Context) (is, known bool)
	// near: whether the car is at a place, in the words it was said with, and the place's name. ask: Navigation doesn't know which
	// place is meant, or cannot say: what she is to tell or ask.
	near func(ctx context.Context, place map[string]any) (there bool, name, ask string)
	// peace: since when somebody has asked to be left in peace (zero: nobody has). A wish from before waits until that is over; one
	// kept since is theirs, and is asked.
	peace func() time.Time
	ask   func(text string) error // her note: said once, when the moment is free
	know  func(line string)
	log   func(kind string, data map[string]any)
	now   func() time.Time

	promised *promised // what of their wishes for later was not kept (promised.go); nil: nobody looks

	mu     sync.Mutex
	wishes []*laterWish
	count  int
	parked time.Time // since when; zero: not parked
}

func (l *laters) row(what string, w *laterWish) {
	l.log("later", map[string]any{"what": what, "deed": w.deed, "class": w.class, "when": w.when})
}

// key: wishes of the same key wait for the same.
func (w laterWish) key() string { return w.when + "|" + w.name }

// in words, after "when", and once it is so.
func (w laterWish) waitsFor() string {
	if w.when == whenPlace {
		return "you are at " + w.name
	}
	return inWords[w.when]
}

func (w laterWish) isSo() string {
	if w.when == whenPlace {
		return "You are at " + w.name + " now."
	}
	return comeTrue[w.when]
}

// is: whether what w waits for holds now. Not known is not yet.
func (l *laters) is(ctx context.Context, w *laterWish) bool {
	switch w.when {
	case whenParked:
		return l.car() == carstate.Parked
	case whenMoving:
		return l.car() == carstate.Driving
	case whenArrived:
		is, known := l.arrived(ctx)
		return is && known
	case whenPlace:
		there, _, ask := l.near(ctx, w.place)
		return there && ask == ""
	}
	return false
}

// placeOf: the place a call names, as Navigation is asked; nil: none. What her model fills in empty names nothing.
func placeOf(args map[string]any) map[string]any {
	p := map[string]any{}
	for _, k := range []string{"place", "street", "number", "town", "choice"} {
		if v, ok := args[k]; ok && v != nil && v != "" && v != float64(0) {
			p[k] = v
		}
	}
	if p["place"] == nil && p["street"] == nil && p["town"] == nil {
		return nil
	}
	return p
}

// asks is what of her dialogue asking needs.
type asks interface {
	Do(action, arg string) error
	NoteKey(key, level, text string) error
}

// askAwake: a question of hers that nobody's turn brought (a wish whose time has come), under its key. That is long after the last word, and she sleeps by then: a note
// below urgent is dropped asleep (the stand of 1 January: the wish was lost without a word). She wakes as if called, asks, and
// hears the answer without her name. A question is no narration: her narration switched off doesn't hold it (+ask).
// On a goroutine of its own: waking waits for the dialogue's, which may be waiting for who calls this.
func askAwake(d asks, key, text string, failed func(error)) {
	go func() {
		err := d.Do("wake", "")
		if err == nil {
			err = d.NoteKey(key, "important+ask", text)
		}
		if err != nil {
			failed(err)
		}
	}()
}

// keep: her tool. What they wished for and it did not keep is followed up (promised.go).
func (l *laters) keep(ctx context.Context, args map[string]any) (string, string) {
	if l.promised != nil {
		return l.promised.keep(ctx, args)
	}
	how, text := l.take(ctx, args)
	if how == keptYes {
		return "ok", text
	}
	return "refused", text
}

func (l *laters) take(ctx context.Context, args map[string]any) (keeping, string) {
	w := &laterWish{}
	w.words, _ = args["wish"].(string)
	w.when, _ = args["when"].(string)
	w.tool, _ = args["tool"].(string)
	w.words, w.tool = strings.TrimSpace(w.words), strings.TrimSpace(w.tool)
	if w.when == whenNone {
		return keptNever, "Nothing is kept, and nothing will happen later. Tell them so in a few plain words if they have not heard it from you, and give no reason."
	}
	if occasionOf[w.when] == "" {
		return keptNot, dialoguegate.Repair("Not kept: `when` has to be one of these words: \"" + whenParked + "\" (the car is parked), \"" + whenMoving + "\" (it drives off), \"" +
			whenArrived + "\" (they arrive), \"" + whenPlace + "\" (a place they named, with its name in `place`). Is it none of them, \"" + whenNone + "\". Keep everything else as it was")
	}
	if with, _ := args["arguments"].(string); strings.TrimSpace(with) != "" {
		if err := json.Unmarshal([]byte(with), &w.args); err != nil {
			return keptNot, "Not kept: `arguments` is not a JSON object. Call again with it as one."
		}
		w.args = port.Plain(w.args)
	}
	if w.words == "" || w.tool == "" {
		return keptNot, "Not kept: give the wish in their words and the tool that would do it."
	}
	var ok bool
	if w.deed, w.class, ok = l.deedOf(w.tool, w.args); !ok {
		return keptNever, "Not kept: " + w.tool + " with these arguments is nothing the car can be asked to do. Keep only what one of your car tools does; else say that you can't keep it."
	}
	if w.when == whenArrived {
		if _, known := l.arrived(ctx); !known {
			if placeOf(args) == nil {
				return keptAsks, "Not kept: nothing is being guided to, so you would not notice the arrival. If they named a place, call again with when \"place\" and its " +
					"name in `place`. If they did not, say so, and ask where they are going."
			}
			w.when = whenPlace // no guidance, and a place was named: that one
		}
	}
	if w.when == whenPlace {
		if w.place = placeOf(args); w.place == nil {
			return keptAsks, "Not kept: which place? Give it in `place`, or an address in its parts."
		}
		var ask string
		if _, w.name, ask = l.near(ctx, w.place); ask != "" {
			return keptAsks, "Not kept yet. " + ask
		}
	}
	if l.is(ctx, w) {
		return keptNow, "That is now: " + w.waitsFor() + ". Nothing is kept. If they asked for it in what they said just now, do it with " + w.tool +
			". If you are asking them about an earlier wish, call nothing: ask, and wait for their answer."
	}
	l.mu.Lock()
	for _, x := range l.wishes {
		if x.key() == w.key() && x.tool == w.tool && reflect.DeepEqual(x.args, w.args) {
			l.mu.Unlock()
			return keptYes, "You have kept that already. Say so in a few words."
		}
	}
	if len(l.wishes) >= laterMost {
		l.mu.Unlock()
		return keptNever, "Not kept: so many wishes wait already. Say so, and ask which one may go."
	}
	l.mu.Unlock()
	if _, err := l.tell(w.atom("later_wish")); err != nil {
		l.log("later", map[string]any{"what": "refused", "deed": w.deed, "class": w.class, "when": w.when, "err": err.Error()})
		return keptNever, "Not kept: your rules can't keep it. Say that you can't remember this for later."
	}
	l.mu.Lock()
	l.count++
	w.n, w.kept = l.count, l.now()
	l.wishes = append(l.wishes, w)
	l.mu.Unlock()
	l.row("kept", w)
	l.tellHer()
	return keptYes, "Kept: when " + w.waitsFor() + " you ask them once whether they still want it. Nothing has been done now. Say in a few words that you will ask then."
}

// drop: her tool: a wish taken back. Its number, or 0: all of them.
func (l *laters) drop(_ context.Context, args map[string]any) (string, string) {
	if l.promised != nil {
		l.promised.dropped()
	}
	n := 0
	switch v := args["number"].(type) {
	case float64:
		n = int(v)
	case int:
		n = v
	}
	gone := l.remove("withdrawn", "later_withdrawn", func(w *laterWish) bool { return n == 0 || w.n == n })
	if gone == 0 {
		return "refused", "There is no such wish waiting. Say so."
	}
	return "ok", "It is gone: you won't ask about it. Say so in a few words."
}

// remove takes the wishes out that are over, and tells her rules pred(deed,class) once for each deed on a class. That may take from
// them another wish for the same: no matter, a wish is told with its time (beat).
func (l *laters) remove(what, pred string, over func(*laterWish) bool) int {
	l.mu.Lock()
	var gone, stay []*laterWish
	for _, w := range l.wishes {
		if over(w) {
			gone = append(gone, w)
		} else {
			stay = append(stay, w)
		}
	}
	l.wishes = stay
	l.mu.Unlock()
	if len(gone) == 0 {
		return 0
	}
	told := map[string]bool{}
	for _, w := range gone {
		l.row(what, w)
		if a := fmt.Sprintf("%s(%s,%s)", pred, w.deed, w.class); !told[a] {
			told[a] = true
			if _, err := l.tell(a); err != nil {
				l.log("later", map[string]any{"what": "not told", "deed": w.deed, "class": w.class, "err": err.Error()})
			}
		}
	}
	l.tellHer()
	return len(gone)
}

// done: a tool of the car was called and it went through: a wish for the very same has nothing left to ask.
func (l *laters) done(tool string, args map[string]any) {
	l.mu.Lock()
	some := len(l.wishes) > 0
	l.mu.Unlock()
	if some {
		plain := port.Plain(args)
		l.remove("done", "later_done", func(w *laterWish) bool { return w.tool == tool && reflect.DeepEqual(port.Plain(w.args), plain) })
	}
}

// beat: whose time has come is told to her rules; they say whether she asks now (the road). The trip's end ends them all.
func (l *laters) beat(ctx context.Context) {
	l.mu.Lock()
	waits := slices.Clone(l.wishes)
	l.mu.Unlock()
	if len(waits) == 0 {
		l.mu.Lock()
		l.parked = time.Time{}
		l.mu.Unlock()
		return
	}
	now := l.now()
	if l.car() == carstate.Parked {
		l.mu.Lock()
		if l.parked.IsZero() {
			l.parked = now
		}
		over := now.Sub(l.parked) >= tripOver
		l.mu.Unlock()
		if over {
			l.end()
			return
		}
	} else {
		l.mu.Lock()
		l.parked = time.Time{}
		l.mu.Unlock()
	}
	holds := map[string]bool{}
	peace := l.peace()
	if !peace.IsZero() {
		waits = slices.DeleteFunc(slices.Clone(waits), func(w *laterWish) bool { return w.kept.Before(peace) })
	}
	for _, w := range waits {
		if _, asked := holds[w.key()]; !asked {
			holds[w.key()] = l.is(ctx, w)
		}
	}
	told := map[string]bool{}
	for _, w := range waits {
		if !holds[w.key()] { // not yet, or no more: it was parked, and drove on before she could ask
			l.mu.Lock()
			w.told = time.Time{}
			l.mu.Unlock()
			continue
		}
		l.mu.Lock()
		again := now.Sub(w.told) >= laterAgain
		if again {
			w.told = now
		}
		l.mu.Unlock()
		if a := w.atom("later_met"); again && !told[a] {
			told[a] = true
			out, err := l.tell(w.atom("later_wish"), a) // both: what she keeps between two questions may be nothing (rules.keep)
			if err != nil {
				l.log("later", map[string]any{"what": "not told", "deed": w.deed, "class": w.class, "err": err.Error()})
			}
			for _, x := range out {
				l.concluded(x)
			}
		}
	}
}

// end: the trip is over, and with it what was wished for on it.
func (l *laters) end() {
	l.mu.Lock()
	gone := l.wishes
	l.wishes, l.parked = nil, time.Time{}
	l.mu.Unlock()
	if _, err := l.tell("trip_ended"); err != nil {
		l.log("later", map[string]any{"what": "not told", "err": err.Error()})
	}
	for _, w := range gone {
		l.row("trip over", w)
	}
	l.tellHer()
}

// concluded: later_says(deed, class, still_wanted) among what her rules concluded, at once or late: she asks, once, about each
// wish of that deed on that class whose time had come. Anything else is not hers to hear here.
//
// Late it is all that one question concluded, in one line with a space between its atoms (core.Config.Late).
func (l *laters) concluded(atoms string) {
	for a := range strings.SplitSeq(strings.ReplaceAll(atoms, ") ", ")\n"), "\n") {
		l.says(a)
	}
}

func (l *laters) says(atom string) {
	in, ok := strings.CutPrefix(strings.ReplaceAll(atom, " ", ""), "later_says(")
	if !ok {
		return
	}
	parts := strings.Split(strings.TrimSuffix(in, ")"), ",")
	if len(parts) != 3 {
		return
	}
	l.mu.Lock()
	var asks, stay []*laterWish
	for _, w := range l.wishes {
		if w.deed == parts[0] && w.class == parts[1] && !w.told.IsZero() {
			asks = append(asks, w)
		} else {
			stay = append(stay, w)
		}
	}
	l.wishes = stay
	l.mu.Unlock()
	for _, w := range asks {
		with, err := json.Marshal(w.args)
		if err != nil || w.args == nil {
			with = []byte("{}")
		}
		err = l.ask(w.isSo() + " Earlier they wished for this, for now: \"" + w.words + "\". Ask them once, in a few words, whether they still want it. " +
			"Call nothing now: nothing is done before they answer. Only when their answer is a yes, call " + w.tool + " with " + string(with) +
			", act request, and as evidence the words of that answer (\"yes\"), never their earlier ones. On a no, or anything else, call nothing for it.")
		if err != nil {
			l.log("later", map[string]any{"what": "not asked", "deed": w.deed, "class": w.class, "err": err.Error()})
			continue
		}
		l.row("asked", w)
	}
	if len(asks) > 0 {
		l.tellHer()
	}
}

// tellHer: what waits, in her silent context, so that she can say it and take one back.
func (l *laters) tellHer() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.wishes) == 0 {
		l.know("")
		return
	}
	var b strings.Builder
	b.WriteString("What you keep for later (you will be told when its time has come; until then don't bring it up):")
	for _, w := range l.wishes {
		fmt.Fprintf(&b, "\n%d. \"%s\", when %s", w.n, w.words, w.waitsFor())
	}
	l.know(b.String())
}

// arrivedBy: the arrival, as Navigation says it (its tool navigation_now, read). Known only while it guides, or has arrived.
func arrivedBy(look func(ctx context.Context, tool string, args map[string]any) (status, text string)) func(context.Context) (is, known bool) {
	return func(ctx context.Context) (bool, bool) {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		status, text := look(ctx, "navigation_now", nil)
		if status != "ok" {
			return false, false
		}
		arrived := strings.Contains(text, "NAV_ARRIVED")
		return arrived, arrived || strings.Contains(text, "NAV_GUIDING")
	}
}

// nearBy: how the car stands to a place, as Navigation says it (its tool navigation_near, read).
func nearBy(look func(ctx context.Context, tool string, args map[string]any) (status, text string)) func(context.Context, map[string]any) (bool, string, string) {
	return func(ctx context.Context, place map[string]any) (bool, string, string) {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		status, text := look(ctx, "navigation_near", place)
		if status != "ok" {
			return false, "", "The navigation can't tell you now when a place is reached. Say so."
		}
		var is struct {
			Reason, Able, Say, Name, Where, Away string
			There                                bool
			Choices                              json.RawMessage
		}
		if err := json.Unmarshal([]byte(text), &is); err != nil {
			return false, "", "The navigation can't tell you now when a place is reached. Say so."
		}
		if is.Name == "" {
			ask := is.Say
			if len(is.Choices) > 0 {
				ask += " The choices: " + string(is.Choices) + ". Ask, then call again with the same words and `choice`."
			}
			if strings.TrimSpace(ask) == "" {
				ask = "That place was not found. Say so."
			}
			return false, "", ask
		}
		if is.Where != "" && is.Where != is.Name {
			is.Name += ", " + is.Where
		}
		return is.There, is.Name, ""
	}
}

func (l *laters) run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			l.beat(ctx)
		}
	}
}

func (l *laters) tools() []port.VoiceTool {
	return []port.VoiceTool{{Name: laterTool, Read: true,
		Description: "The person wants something of the car done LATER on this trip, not now: when the car is parked, when it drives off, on arrival, or when it " +
			"reaches a place (\"open my window when we're there\", \"when we stop, unlock the boot\", \"at the lake, open the roof\"). Nothing is done now, and nothing by itself " +
			"later: when the time comes you ask them whether they still want it. Not for a time of day or a number of minutes (a timer or the agenda has those), and not for " +
			"what they want now.",
		Parameters: map[string]any{"type": "object", "properties": map[string]any{
			"wish": map[string]any{"type": "string", "description": "what they want, in their own words, without the \"when\""},
			"when": map[string]any{"type": "string", "enum": []string{whenParked, whenMoving, whenArrived, whenPlace, whenNone},
				"description": "parked: the car is parked; driving: it drives off; place: they named where (a town, a lake, an address): give it here; arrived: they named no " +
					"place (\"when we're there\") and the navigation is guiding; none: it waits for something else, or you can't do it: nothing is kept, and you tell them so"},
			"place":     map[string]any{"type": "string", "description": "for place: a town, sight or shop as they said it, or a saved place's name"},
			"street":    map[string]any{"type": "string", "description": "for place, of an address: the street, without the number"},
			"number":    map[string]any{"type": "string", "description": "for place, of an address: the house number"},
			"town":      map[string]any{"type": "string", "description": "for place: the town it is in, if they said one"},
			"choice":    map[string]any{"type": "integer", "description": "for place: the number of the one they meant, after a question"},
			"tool":      map[string]any{"type": "string", "description": "the name of your own tool that would do it"},
			"arguments": map[string]any{"type": "string", "description": "that tool's arguments, as one JSON object"}},
			"required": []string{"wish", "when", "tool"}},
		Call: l.keep},
		{Name: laterDropTool, Read: true,
			Description: "The person takes back something you keep for later (\"forget the window\"). Your context has what you keep, with numbers.",
			Parameters: map[string]any{"type": "object", "properties": map[string]any{
				"number": map[string]any{"type": "integer", "description": "its number in your context; without it, all of them"}}},
			Call: l.drop}}
}
