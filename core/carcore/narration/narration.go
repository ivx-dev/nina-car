// Package narration is "What I am doing and why" in the car (the owner, 24 December 2026: "what I am doing and why: we need this one. It's
// for debug traceability and accountability"): a plugin to IVI Core whose node is in her process (carcore, narrationcard.go), as her
// Timers card is. This package is the card without its node: her log's rows as steps. The model is system.nina_narration (ivx manifests/nina_narration.art, its one source).
//
// It is her trace as her log has it (stream ontology), and nothing else: a step for each call of a plugin's verb with
// how it ended, and for each thing her rules concluded with nobody's call, each with the rules that concluded it:
// the rule's own sentence, bound, and its name. No model tells it, and the card has no sentence of its own for a rule.
// Written for the car against her log's rows; no code of Nina Live's narration is in it.
//
//	fired                her director's rules for one question (nina-core core/director.go): the "why"
//	package-call         a verb of a plugin called for someone, and how it ended: takes the rules of its own question
//	package-judged       the package that was asked first whether the deed may go on: a "why" of its call
//	package-held         the person's yes or no to a deed she asked about first
//	package-carry-later  what became of a deed that was only sent
package narration

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"

	nlog "github.com/nina-ai-dev/nina-core/log"

	ivx "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/ivx_plugin"
	nr "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_narration"
)

// The model's bounds (package.art: max_count, max_size; the last byte is the C side's end).
const (
	Shown      = 12
	whys       = 4
	stepWho    = 23
	stepWhat   = 119
	stepEndWhy = 47
	whySays    = 199
	whyRule    = 95
)

// Kept: the steps she keeps for the card; older ones are in her log on disk, under their numbers.
// back: how many rows of her log she reads at her start for the steps before it.
// fold: how many steps back a call looks for the rules of its own question.
const (
	Kept = 240
	back = 8000
	fold = 16
)

// Card: the steps of her trace, the oldest first, and the state as it was last given, with its number. The
// number goes up when what a view would show of the newest steps changed, and only then.
type Card struct {
	Start string                    // this start of her process: the first field of its stamps
	Title func(rules string) string // an installed plugin's title by the name of its rules; "" not known

	mu    sync.Mutex
	steps []*nr.NarrationStep
	cause []string // beside steps: the cause of the question a step is the rules of, while a call may still take it
	seen  int64    // her log's number of the last row read
	rev   uint64
	last  *nr.NarrationState // the newest steps, without their stamp
	told  uint64
	live  map[int64]nlog.Event // rows as they were told, until they are read: on the disk a plugin's values are held
}

// Told: a row of her log as whoever follows it is told it. Read takes it in place of the one on the disk, where a
// plugin's values are held (carcore/discreet): the card says what a call was about, as before.
func (c *Card) Told(e nlog.Event) {
	if e.Stream != "ontology" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if e.Seq > c.seen {
		if c.live == nil {
			c.live = map[int64]nlog.Event{}
		}
		c.live[e.Seq] = e
	}
}

// traceRow: what the card reads of a row of her trace.
type traceRow struct {
	Cause string `json:"cause"`
	Rules []struct {
		Rule string `json:"rule"`
		Says string `json:"says"`
	} `json:"rules"`
	Plugin  string         `json:"plugin"`
	Verb    string         `json:"verb"`
	Role    string         `json:"role"`
	Frame   map[string]any `json:"frame"`
	Status  string         `json:"status"`
	Reason  string         `json:"reason"`
	Error   string         `json:"error"`
	Answer  string         `json:"answer"`
	Judge   string         `json:"judge"`
	Reports []string       `json:"reports"`
	Went    bool           `json:"went"`
	Why     string         `json:"why"`
}

// Take reads one row of her log into the steps. → whether a step was added.
func (c *Card) Take(e nlog.Event) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e.Seq <= c.seen {
		return false
	}
	c.seen = e.Seq
	if e.Stream != "ontology" {
		return false
	}
	var d traceRow
	if json.Unmarshal(e.Data, &d) != nil {
		return false
	}
	st := &nr.NarrationStep{Number: uint64(e.Seq), At: uint64(e.At)}
	var why []*nr.NarrationWhy
	more, cause := uint32(0), ""
	switch e.Kind {
	case "fired":
		for _, r := range d.Rules {
			why = append(why, &nr.NarrationWhy{Says: cut(shown(r.Says), whySays), Rule: cut(shown(r.Rule), whyRule)})
		}
		if len(why) == 0 {
			return false
		}
		st.Who, st.What = causeWords(d.Cause)
		st.End, cause = nr.NarrationEnd_NarrationEnd_NARRATION_NOTED, d.Cause
	case "package-judged":
		if d.Judge == "" || d.Cause == "" { // the check at the call (no judge's word): the call's own row ends with it
			return false
		}
		st.Who, st.What = d.Role, c.deed(d.Plugin, d.Verb)+": its judge is asked first"
		st.End, cause = nr.NarrationEnd_NarrationEnd_NARRATION_NOTED, d.Cause
		why = []*nr.NarrationWhy{{Says: cut(shown(judgedWords(d)), whySays), Rule: cut("judge "+d.Judge, whyRule)}}
	case "package-call":
		st.Who, st.What = d.Role, c.deed(d.Plugin, d.Verb)+frameWords(d.Frame)
		st.End, st.EndWhy = endOf(d.Status, d.Reason, d.Error)
		why, more = c.takeRules(d.Cause)
	case "package-held":
		st.What = c.deed(d.Plugin, d.Verb) + ": the person said yes"
		st.End, st.EndWhy = endOf(d.Status, d.Reason, d.Error)
		if d.Answer == "no" {
			st.What = c.deed(d.Plugin, d.Verb) + ": the person said no"
			st.End, st.EndWhy = nr.NarrationEnd_NarrationEnd_NARRATION_LEFT, "no"
		}
	case "package-carry-later":
		st.What = c.deed(d.Plugin, d.Verb) + ": what became of it"
		st.End, st.EndWhy = endOf(d.Status, "", d.Error)
	default:
		return false
	}
	st.What, st.EndWhy = shown(st.What), shown(st.EndWhy)
	if len(why) > whys {
		more += uint32(len(why) - whys)
		why = why[:whys]
	}
	st.Who, st.What, st.EndWhy = cut(st.Who, stepWho), cut(st.What, stepWhat), cut(st.EndWhy, stepEndWhy)
	st.Why, st.More = why, more
	c.steps, c.cause = append(c.steps, st), append(c.cause, cause)
	if n := len(c.steps) - Kept; n > 0 {
		c.steps, c.cause = append([]*nr.NarrationStep(nil), c.steps[n:]...), append([]string(nil), c.cause[n:]...)
	}
	return true
}

// takeRules: the rules of a call's own question, out of the steps they stood in until now (her log writes a
// question's rules before the row of its call): the last steps with the call's cause, in their order, back to the
// call before it of the same cause. Those steps are gone from the list: they are the call's "why". Under mu.
func (c *Card) takeRules(cause string) (why []*nr.NarrationWhy, more uint32) {
	if cause == "" {
		return nil, 0
	}
	var keepS []*nr.NarrationStep
	var keepC []string
	from := max(0, len(c.steps)-fold)
	keepS, keepC = append(keepS, c.steps[:from]...), append(keepC, c.cause[:from]...)
	for i := from; i < len(c.steps); i++ {
		if c.cause[i] != cause {
			keepS, keepC = append(keepS, c.steps[i]), append(keepC, c.cause[i])
			continue
		}
		why = append(why, c.steps[i].Why...)
		more += c.steps[i].More
	}
	c.steps, c.cause = keepS, keepC
	return why, more
}

// heldMark: what stands on the disk in place of a value that is held (carcore/discreet).
var heldMark = regexp.MustCompile(`\[held(?: \d+)?\]`)

// shown: words as a person reads them: no mark of a held value, "…" where one stood within a sentence.
func shown(s string) string {
	if !heldMark.MatchString(s) {
		return s
	}
	s = strings.TrimSpace(heldMark.ReplaceAllString(s, "…"))
	return strings.TrimSpace(strings.Trim(s, "… "))
}

// deed: a plugin's verb as the card names it: the plugin's title as a person reads it, and the verb in small letters
// without the plugin's own name before it (NAVIGATION_GO is "Navigation: go").
func (c *Card) deed(plugin, verb string) string {
	t := ""
	if c.Title != nil {
		t = c.Title(plugin)
	}
	if t == "" {
		t = plugin
	}
	words := strings.Fields(strings.ToLower(strings.ReplaceAll(verb, "_", " ")))
	named := strings.Fields(strings.ToLower(t + " " + strings.ReplaceAll(plugin, "_", " ")))
	for len(words) > 1 && (slices.Contains(named, words[0]) || slices.Contains(named, words[0]+"s")) {
		words = words[1:]
	}
	return t + ": " + strings.Join(words, " ")
}

// causeWords: a question's cause as her link wrote it, as whose it was and what: "owner: begin on a music (ticket 1)"
// is the owner's; "the world" is nobody's.
func causeWords(cause string) (who, what string) {
	if i := strings.Index(cause, ": "); i > 0 && !strings.Contains(cause[:i], " ") {
		return cause[:i], cause[i+2:]
	}
	return "", cause
}

// frameWords: what a call was about, in the order of its keys: " (celsius 22, zone driver)"; "" nothing. The thing
// her link was told (device) is left out when another key says the same. With a value held, nothing: the rest of an
// address without its street says little, and a mark of what is held is no word for a person.
func frameWords(f map[string]any) string {
	keys := make([]string, 0, len(f))
	for k := range f {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		v := strings.TrimSpace(fmt.Sprint(f[k]))
		if v == "" || f[k] == nil {
			continue
		}
		if heldMark.MatchString(v) {
			return ""
		}
		if k == "device" {
			same := false
			for o, ov := range f {
				same = same || (o != k && strings.TrimSpace(fmt.Sprint(ov)) == v)
			}
			if same {
				continue
			}
		}
		parts = append(parts, k+" "+v)
	}
	if len(parts) == 0 {
		return ""
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

// endOf: how a call ended, from her log's status of it, and her log's own word for why (its reason, or the error).
func endOf(status, reason, err string) (nr.NarrationEnd, string) {
	why := reason
	if why == "" {
		why = err
	}
	switch status {
	case "confirmed", "done":
		return nr.NarrationEnd_NarrationEnd_NARRATION_DONE, why
	case "sent":
		return nr.NarrationEnd_NarrationEnd_NARRATION_SENT, why
	case "doubted":
		return nr.NarrationEnd_NarrationEnd_NARRATION_ASKS, why
	case "declined", "refused":
		return nr.NarrationEnd_NarrationEnd_NARRATION_LEFT, why
	case "failed", "unknown", "dropped", "error":
		if why == "" {
			why = status
		}
		return nr.NarrationEnd_NarrationEnd_NARRATION_FAILED, why
	case "":
		if err != "" {
			return nr.NarrationEnd_NarrationEnd_NARRATION_FAILED, why
		}
	}
	if why == "" {
		why = status
	}
	return nr.NarrationEnd_NarrationEnd_NARRATION_END_UNKNOWN, why
}

// judgedWords: what the package said that was asked first, in her log's own words.
func judgedWords(d traceRow) string {
	switch {
	case d.Went:
		return "Asked first, " + d.Judge + " said: go on."
	case len(d.Reports) > 0:
		return "Asked first, " + d.Judge + " said: " + strings.Join(d.Reports, ", ") + "."
	}
	return "Asked first, " + d.Judge + " gave no word to go on (" + d.Why + ")."
}

// page: twelve steps, the newest first: those with a smaller number than before (0: the newest), and the number to
// ask the ones before them by. Under mu.
func (c *Card) page(before uint64) *nr.NarrationState {
	st := &nr.NarrationState{}
	i := len(c.steps) - 1
	for before != 0 && i >= 0 && c.steps[i].Number >= before {
		i--
	}
	for ; i >= 0 && len(st.Steps) < Shown; i-- {
		st.Steps = append(st.Steps, proto.Clone(c.steps[i]).(*nr.NarrationStep))
	}
	if i >= 0 && len(st.Steps) > 0 {
		st.Earlier = st.Steps[len(st.Steps)-1].Number
	}
	return st
}

// State: the newest steps as the card's state, with its stamp.
func (c *Card) State() *nr.NarrationState {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stateLocked()
}

func (c *Card) stateLocked() *nr.NarrationState {
	now := c.page(0)
	if c.last == nil || !proto.Equal(c.last, now) {
		c.rev++
		c.last = now
	}
	out := proto.Clone(c.last).(*nr.NarrationState)
	out.Stamp = &ivx.PluginStamp{Start: c.Start, Revision: c.rev}
	return out
}

// Earlier: the steps before the one of this number, with the stamp of the state as it is now.
func (c *Card) Earlier(before uint64) *nr.NarrationState {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.stateLocked()
	if before == 0 {
		return now
	}
	out := c.page(before)
	out.Stamp = now.Stamp
	return out
}

// News: the state to tell, or nil when the last one told is still what there is.
func (c *Card) News() *nr.NarrationState {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := c.stateLocked()
	if c.told == c.rev {
		return nil
	}
	c.told = c.rev
	return st
}

// Read takes the rows of her trace she has not read yet from her log. → whether a step was added. At her start it
// goes back back rows: the card has the steps from before her restart.
func (c *Card) Read(ctx context.Context, L *nlog.Log) (changed bool, err error) {
	c.mu.Lock()
	from := c.seen
	if from == 0 {
		from = max(0, L.Last()-back)
	}
	c.mu.Unlock()
	err = L.Read(ctx, from, func(e nlog.Event) error {
		c.mu.Lock()
		if live, is := c.live[e.Seq]; is {
			delete(c.live, e.Seq)
			e = live
		}
		c.mu.Unlock()
		changed = c.Take(e) || changed
		return nil
	}, "ontology")
	return changed, err
}

// cut: s in at most n bytes, never in the middle of a letter.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
