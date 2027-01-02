package carcore

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nina-ai-dev/fsttm-live/pkg/dialogue"
	"github.com/nina-ai-dev/nina-car/core/carcore/carstate"
	"github.com/nina-ai-dev/nina-core/dialoguegate"
)

// promised.go: A WISH FOR LATER IS KEPT, OR THEY HEAR THAT IT IS NOT. Her mind may say "Sure, I'll open it when we drive off" and
// call nothing (a small model did, 2 of 18 runs, 2 January 2027), or call later_keep without its `when` and give up. Nothing would
// ever happen then, and nobody would know.
//
// So the host looks at the end of her answer whether each wish for later in the person's words (nina-core dialoguegate LaterReader)
// was taken by later_keep. Of her own words nothing is read. One that was not:
//
//	1. her mind gets ONE note of it: keep it with the tool, or call the tool with when "none" and say that it is not kept;
//	2. no call comes of that: the host's own sentence says that it is not kept. That is the end of it.
//
// The host keeps nothing by itself: which tool and which window a wish means is not read from words without doubt. Where her mind
// named both and left out the `when` alone, the words' occasion is put in, and later_keep's own path decides as ever.
//
// A deed asked for now that no call went out for is met by the same note (asked.go).
//
// Until such a wish is over, a yes is a yes to it, and no deed now (notNow).

const (
	promisedNote = "later not kept"       // the key of the note to her mind
	promisedSaid = "later not kept, said" // and of the host's sentence
	// promisedSettle: after her answer, until it is taken for the whole of it: a tool's silent answer is followed by another one
	promisedSettle = 500 * time.Millisecond
	// promisedAsked: she asked something back: their answer may be what the wish needs. So long it waits for one.
	promisedAsked = 15 * time.Second
	// promisedLost: a note that no turn was made of
	promisedLost = 30 * time.Second
	// promisedOver: so long after it, nothing they say is about that wish any more
	promisedOver = 2 * time.Minute
)

// whenNone: later_keep's word for a wish that is not kept, so that she has a call for that too.
const whenNone = "none"

// carOccasions: how the occasions of later.go are said. The more particular first: "come to a stop" is no place.
var carOccasions = dialoguegate.NewLaterReader(
	dialoguegate.Occasion{Kind: whenParked, Does: `(?:park|stop)(?:s|ped|ed|ping|ing)?|parked|comes? to a (?:stop|halt|standstill)|stand(?:s|ing)? still|pull(?:s|ed)? (?:over|up)`,
		Said: `(?:when|once|after) (?:parked|parking|stopped)`},
	dialoguegate.Occasion{Kind: whenMoving, Does: `(?:drive|drives|driving)(?: off| away)?|(?:set|sets|setting|head|heading) off|(?:start|starts|started|begin|begins) ` +
		`(?:driving|moving|to drive|to move|rolling)|(?:get|gets|getting) (?:going|moving|under way|underway)|(?:moving|rolling|on our way|on the way|on the move)|` +
		`(?:pull|pulls|pulling) (?:away|out|off)|leav(?:e|es|ing)|depart(?:s|ing)?`, Said: `(?:when|once) (?:driving|moving)`},
	dialoguegate.Occasion{Kind: whenArrived, Does: `arriv(?:e|es|ed|ing)|(?:get|gets|got) there|there|reach(?:ed)? (?:the|our|my) destination|at (?:the|our|my) destination`,
		Said: `(?:on|upon|at) arrival`},
	dialoguegate.Occasion{Kind: whenPlace, Does: `(?:get|gets|got|come|comes) to|get|reach|reaches|reached|(?:arrive|arrives|arrived) (?:at|in)|at|in|near`, Place: true})

// how it ended for a call of later_keep.
type keeping int

const (
	keptNot   keeping = iota // not kept, and the same call put right may be
	keptYes                  // kept
	keptNow                  // what it waits for is so now: nothing is for later
	keptAsks                 // not kept yet: she has to ask them something
	keptNever                // it cannot be kept, and the call's answer has her say so
)

// promise: one wish for later of theirs in this conversation.
type promise struct {
	dialoguegate.Later
	turn        int // whose words it is in
	at          time.Time
	tool, class string // as a call named them
	how         keeping
	told        bool      // the host's sentence was given
	noted       bool      // her mind had its note
	due         time.Time // when it is looked at again; zero: not now
	yes         bool      // nothing else was spoken of since: a yes is about it
}

// settled: there is nothing more to say about it.
func (p *promise) settled() bool { return p.told || p.how == keptYes || p.how == keptNever }

type promised struct {
	l    *laters
	car  func() string
	her  func() []string // her names
	note func(text string)
	say  func(sentence string)
	back func()                                      // the note is taken back
	can  func(context.Context) []dialoguegate.Doable // what her tools can do just now (asked.go); nil: not looked at
	more func(note string) bool                      // their turn goes on with this note (dialoguegate GoesOn)
	log  func(kind string, data map[string]any)
	now  func() time.Time

	mu     sync.Mutex
	all    []*promise
	turn   int // their turns so far
	busy   bool
	words  string // the note's, and the host's sentence, while their turns have not come
	says   string
	mine   bool       // the turn that goes on is of the note
	latest *askedTurn // theirs, not looked at yet for a deed asked for now
}

// isNow: what the car does already is not for later.
func (u *promised) isNow(kind string) bool {
	return kind == whenParked && u.car() == carstate.Parked || kind == whenMoving && u.car() == carstate.Driving
}

// hears: an event of her dialogue.
func (u *promised) hears(e map[string]any) {
	u.mu.Lock()
	defer u.mu.Unlock()
	text, _ := e["text"].(string)
	said, _ := e["said"].(string)
	switch e["ev"] {
	case "turn":
		u.busy, u.mine = true, false
		note, _ := e["note"].(bool)
		if note {
			u.latest = nil // something else is said now
		}
		switch {
		case note && u.words != "" && strings.Contains(text, u.words):
			u.mine = true
		case note && u.says != "" && strings.Contains(text, u.says):
		case note: // something else is spoken of: it may be the question about one that was kept
			for _, p := range u.all {
				p.yes = false
			}
		case strings.TrimSpace(text) != "": // (without words it is the same turn going on)
			u.theirs(text)
		}
	case "reply_done":
		u.busy = false
		u.over(said)
		u.answered(said, u.mine)
		u.mine = false
	case "tool":
		u.calls(e)
		// a routine of it is another way of keeping it
		if e["name"] == routinesTool && routineMade(e) {
			for _, p := range u.all {
				if p.turn == u.turn {
					p.how, p.tool = keptYes, routinesTool
				}
			}
		}
	case "cut": // in the middle of her words: theirs come, or it was no word
		u.busy, u.mine, u.latest = false, false, nil
		u.wait(promisedAsked)
	}
}

// routinesTool: her routines: what is asked of them is for later by itself.
const routinesTool = "home_routines"

// routineMade: a call of them that went through (it may wait for a yes of theirs) and made or changed one.
func routineMade(e map[string]any) bool {
	args, _ := e["args"].(map[string]any)
	result, _ := e["result"].(map[string]any)
	switch strings.ToUpper(fmt.Sprint(args["intent"])) {
	case "PROPOSE", "KEEP", "CHANGE":
		return result["status"] != nil && result["status"] != "refused" && result["status"] != "error"
	}
	return false
}

// theirs: a turn of theirs. The lock is held.
func (u *promised) theirs(words string) {
	u.turn++
	u.latest = &askedTurn{words: words}
	now, yes := u.now(), dialoguegate.Assents(words)
	var stay []*promise
	for _, p := range u.all {
		p.yes, p.due = p.yes && yes, time.Time{}
		if p.how == keptAsks { // they answer
			p.how = keptNot
		}
		if p.how != keptNow && now.Sub(p.at) < promisedOver && !(p.settled() && !p.yes) {
			stay = append(stay, p)
		}
	}
	u.all = stay
	var names []string
	if u.her != nil {
		names = u.her()
	}
	for _, w := range carOccasions.Read(words, names...) {
		if u.isNow(w.Kind) {
			continue
		}
		u.drop(func(p *promise) bool {
			return p.turn < u.turn && p.Kind == w.Kind && dialoguegate.SaidIn(p.Wish, w.Wish)
		}) // said again
		u.all = append(u.all, &promise{Later: w, turn: u.turn, at: now, yes: true})
	}
}

func (u *promised) drop(gone func(*promise) bool) {
	var stay []*promise
	for _, p := range u.all {
		if !gone(p) {
			stay = append(stay, p)
		}
	}
	u.all = stay
}

// wait: what is not settled is looked at after d.
func (u *promised) wait(d time.Duration) {
	for _, p := range u.all {
		if !p.settled() && p.how != keptNow {
			p.due = u.now().Add(d)
		}
	}
}

// answered: her answer is over. Where she said nothing she promised nothing. The lock is held.
func (u *promised) answered(said string, mine bool) {
	if mine {
		u.words = ""
		u.back() // an answer without a word would have her asked again
	} else if strings.TrimSpace(said) == "" {
		return
	}
	u.wait(promisedSettle)
	asked := !mine && strings.ContainsAny(said, "?？؟")
	for _, p := range u.all {
		if !p.due.IsZero() && (asked || p.how == keptAsks) {
			p.due = u.now().Add(promisedAsked)
		}
	}
}

// beat: whose time has come: the note, and where it had that, the sentence.
func (u *promised) beat() {
	orders := u.notCalled(context.Background())
	u.mu.Lock()
	if u.busy {
		u.mu.Unlock()
		return
	}
	now := u.now()
	var ask, tell []*promise
	for _, p := range u.all {
		switch {
		case p.settled() || p.how == keptNow || p.due.IsZero() || now.Before(p.due):
		case p.noted:
			p.told, p.due = true, time.Time{}
			tell = append(tell, p)
		default:
			p.noted, p.due = true, now.Add(promisedLost)
			ask = append(ask, p)
		}
	}
	note, says := noteOf(ask), sentenceOf(tell)
	if now := askedNote(orders); now != "" {
		if now = strings.TrimSpace(note + "\n" + now); u.more(now) {
			note = now
		} else {
			orders = nil
		}
	}
	if note != "" {
		u.words = note
	}
	if says != "" {
		u.says, u.words = says, ""
	}
	u.mu.Unlock()
	for _, p := range ask {
		u.row("not kept", p)
	}
	for _, o := range orders {
		u.log("asked", map[string]any{"what": "not called", "class": o.Of[0].Class})
	}
	if note != "" {
		u.note(note)
	}
	for _, p := range tell {
		u.row("not kept, said", p)
	}
	if says != "" {
		u.back()
		u.say(says)
	}
}

// row: no word of theirs, no call and no place.
func (u *promised) row(what string, p *promise) {
	d := map[string]any{"what": what, "when": p.Kind}
	if !p.Sure {
		d["when"] = "not sure"
	}
	if p.class != "" {
		d["class"] = p.class
	}
	u.log("later", d)
}

// whenOf: the occasion, after "when". The place's name only to her mind (theirs).
func whenOf(p *promise, theirs bool) string {
	switch {
	case !p.Sure:
		return ""
	case p.Kind == whenPlace && theirs && p.Words != "":
		return fmt.Sprintf("the car is where they said (%q)", p.Words)
	case p.Kind == whenPlace:
		return "you get there"
	case p.Kind == whenArrived && !theirs:
		return "we arrive"
	}
	return inWords[p.Kind]
}

func noteOf(ps []*promise) string {
	if len(ps) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("Of what they just asked for, this is for later, and it is NOT kept, whatever you said: nothing will happen of it.")
	for _, p := range ps {
		if w := whenOf(p, true); w != "" {
			fmt.Fprintf(&b, "\n- %q, when %s", p.Wish, w)
			if p.Kind != whenPlace {
				fmt.Fprintf(&b, ": `when` is %q", p.Kind)
			}
		} else {
			fmt.Fprintf(&b, "\n- %q, for later", p.Wish)
			if p.Words != "" {
				fmt.Fprintf(&b, " (%q)", p.Words)
			}
		}
	}
	b.WriteString("\nCall " + laterTool + " for it now, before you say anything: with `wish`, `when`, the `tool` of yours that would do it and its `arguments`. " +
		"If you cannot do it or it cannot be kept, call " + laterTool + " all the same, with `when` \"" + whenNone + "\". Then say in a few words what its answer says, and nothing else.")
	return b.String()
}

func sentenceOf(ps []*promise) string {
	if len(ps) == 0 {
		return ""
	}
	said := map[string]bool{}
	var for_ []string
	for _, p := range ps {
		if w := whenOf(p, false); w != "" && !said[w] {
			said[w] = true
			for_ = append(for_, "when "+w)
		}
	}
	if len(for_) == 0 {
		return "I have not kept your wish for later, so nothing will come of it."
	}
	return "I have not kept your wish for " + strings.Join(for_, " and ") + ", so nothing will come of it."
}

// of: which wish of theirs a call is about: the one that its words are nearest to; of several alike, one not kept yet. // near: some
// of its words are. The lock is held.
func (u *promised) of(wish, when string) (best *promise, near bool) {
	most := -1
	for _, p := range u.all {
		n := 0
		for _, w := range strings.Fields(wish) {
			if dialoguegate.SaidIn(p.Wish, w) {
				n += 4
			}
		}
		if p.Kind == when {
			n += 2
		}
		if !p.settled() {
			n++
		}
		if n > most {
			best, most = p, n
		}
	}
	return best, most >= 4
}

// oneKind: all that is not settled waits for the same. The lock is held.
func (u *promised) oneKind() bool {
	kind := ""
	for _, p := range u.all {
		if !p.settled() && p.how != keptNow {
			if kind != "" && kind != p.Kind {
				return false
			}
			kind = p.Kind
		}
	}
	return true
}

// keep is later_keep, as her mind calls it.
func (u *promised) keep(ctx context.Context, args map[string]any) (status, text string) {
	str := func(k string) string { s, _ := args[k].(string); return strings.TrimSpace(s) }
	u.mu.Lock()
	p, near := u.of(str("wish"), str("when"))
	if p == nil && dialogue.ToolTurnWords(ctx) != "" { // her reading alone, in whatever language they spoke
		p = &promise{Later: dialoguegate.Later{Wish: str("wish"), Kind: whenOfCall(args), Sure: whenOfCall(args) != ""}, turn: u.turn, at: u.now(), yes: true}
		u.all = append(u.all, p)
	}
	if when := str("when"); p != nil && p.Sure && (near || u.oneKind()) && occasionOf[when] == "" && str("tool") != "" {
		args = maps.Clone(args)
		args["when"] = p.Kind
		if p.Kind == whenPlace && placeOf(args) == nil {
			args["place"] = p.Place
		}
	}
	u.mu.Unlock()
	how, text := u.l.take(ctx, args)
	class := ""
	if tool := str("tool"); tool != "" {
		var with map[string]any
		_ = json.Unmarshal([]byte(str("arguments")), &with)
		_, class, _ = u.l.deedOf(tool, with)
	}
	if p != nil {
		u.mu.Lock()
		if p.how != keptYes || how == keptYes {
			p.how, p.tool, p.class = how, str("tool"), class
		}
		if u.words != "" && !u.mine && !slices.ContainsFunc(u.all, func(p *promise) bool { return p.noted && !p.settled() }) {
			u.words = "" // kept before the note was said: it is wrong now
			u.back()
		}
		u.mu.Unlock()
	}
	if how == keptYes {
		return "ok", text
	}
	return "refused", text
}

// whenOfCall: the occasion a call names ("": none there is).
func whenOfCall(args map[string]any) string {
	when, _ := args["when"].(string)
	if when = strings.TrimSpace(when); occasionOf[when] == "" {
		return ""
	}
	return when
}

// dropped: they took back what was for later.
func (u *promised) dropped() {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.all = nil
}

// notNow is the gate's question before a deed (dialoguegate Gate.NotNow): these words of theirs asked for it later, or say yes to
// that. → what the call is told; "": nothing is against it.
func (u *promised) notNow(tool, words, evidence string) string {
	u.mu.Lock()
	defer u.mu.Unlock()
	now := u.now()
	for _, p := range u.all {
		if tool == routinesTool || p.how == keptNow || p.tool != "" && p.tool != tool || now.Sub(p.at) >= promisedOver {
			continue
		}
		quoted := strings.TrimSpace(evidence) != "" && p.Quoted(evidence)
		switch {
		case p.turn == u.turn && (quoted || strings.TrimSpace(evidence) == ""):
		case p.turn != u.turn && p.yes && dialoguegate.Assents(words):
		case p.turn != u.turn && quoted && !dialoguegate.SaidIn(words, evidence):
		default:
			continue
		}
		when := "later"
		if w := whenOf(p, false); w != "" {
			when = "later, when " + w
		}
		if p.how == keptNever {
			return "Nothing is done now: they want this " + when + ", and that can't be kept. Say so. If they want it now, they have to say so in words."
		}
		if p.how == keptYes {
			return "Nothing is done now: they want this " + when + ". It is kept, and you ask them then. If they want it now, they have to say so."
		}
		return "Nothing is done now: they want this " + when + ", and it is not kept yet. Call " + laterTool + " for it, with `wish`, `when`, `tool` and " +
			"`arguments`, before you say anything. If they want it now, they have to say so in words: ask them. If this call is for something " +
			"else they said, make it again with those words as evidence."
	}
	return ""
}

func (u *promised) run(ctx context.Context) {
	t := time.NewTicker(200 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			u.beat()
		}
	}
}

// names: of who is here.
func (h *personaHost) names() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if b, err := h.reg.Get(h.now); err == nil {
		return b.Names
	}
	return nil
}
