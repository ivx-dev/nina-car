package carcore

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/nina-ai-dev/nina-core/dialoguegate"
)

// asked.go: A DEED ASKED FOR NOW GOES TO HER RULES, WHATEVER HER MIND THINKS OF IT. Asked to open a window on the way, a small
// model said "I can't while the car is moving. When it stops, I'll open it" and called nothing, 11 times of 12 (2 January 2027):
// her rules were never asked, and what she promised nobody kept. It is the same fault as a wish for later that is not kept
// (promised.go), and is met at the same place, the end of her answer, with the same one note.
//
// What was asked for is read by nina-core's AskedNow: an order, whole, of a deed that a tool does just now and a thing it can do it
// to. Everything else is left as it was. She is told once; what comes of it then is hers and her rules'.

// askedWait: how long her plugins may take to say what can be done.
const askedWait = 2 * time.Second

// askedTurn: a turn of theirs, until it was looked at.
type askedTurn struct {
	words  string
	called []map[string]any // what she called in it
	due    time.Time
}

// calls: a call went out in this turn. The lock is held.
func (u *promised) calls(e map[string]any) {
	if u.latest != nil {
		u.latest.called = append(u.latest.called, e)
	}
}

// over: her answer to it is over. One that asks something back, or says nothing (it was not said to her), is left. The lock is held.
func (u *promised) over(said string) {
	switch {
	case u.latest == nil:
	case strings.TrimSpace(said) == "" || strings.ContainsAny(said, "?？؟"):
		u.latest = nil
	default:
		u.latest.due = u.now().Add(promisedSettle)
	}
}

// notCalled: what they asked for in the turn that is over and that no call went out for.
func (u *promised) notCalled(ctx context.Context) []dialoguegate.Order {
	u.mu.Lock()
	t := u.latest
	if t == nil || u.can == nil || u.busy || t.due.IsZero() || u.now().Before(t.due) {
		u.mu.Unlock()
		return nil
	}
	// Keep its identity while looking. A cut or a note can both begin and end
	// during can, without advancing the number of the person's turn.
	t.due = time.Time{}
	var names []string
	if u.her != nil {
		names = u.her()
	}
	for _, e := range t.called { // for later by her reading, or somebody's task: that is an answer to it
		if n := e["name"]; n == laterTool || n == routinesTool {
			u.latest = nil
			u.mu.Unlock()
			return nil
		}
	}
	if len(strings.Fields(t.words)) < 2 {
		u.latest = nil
		u.mu.Unlock()
		return nil // no order
	}
	u.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, askedWait)
	defer cancel()
	orders := dialoguegate.AskedNow(t.words, u.can(ctx), names...)
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.latest != t || u.busy { // they, or something else, spoke meanwhile
		return nil
	}
	u.latest = nil
	return slices.DeleteFunc(orders, func(o dialoguegate.Order) bool {
		return slices.ContainsFunc(t.called, func(e map[string]any) bool { return calledFor(e, o) })
	})
}

// calledFor: was this call for that order? By its tool, and the thing where it names one.
func calledFor(e map[string]any, o dialoguegate.Order) bool {
	args, _ := e["args"].(map[string]any)
	return slices.ContainsFunc(o.Of, func(d dialoguegate.Doable) bool {
		if e["name"] != d.Tool {
			return false
		}
		other := false // it names another thing of those the tool has
		for _, v := range args {
			if s, _ := v.(string); strings.EqualFold(s, d.Thing) {
				return true
			} else if s != "" && slices.ContainsFunc(o.All, func(x dialoguegate.Doable) bool { return strings.EqualFold(x.Thing, s) }) {
				other = true
			}
		}
		return !other
	})
}

// askedNote: the note of it ("" nothing).
func askedNote(orders []dialoguegate.Order) string {
	if len(orders) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("They just asked you for this, and you called nothing for it: nothing has happened and nothing will, whatever you said.")
	for _, o := range orders {
		fmt.Fprintf(&b, "\n- %q: %s", o.Words, o.Of[0].Tool)
	}
	b.WriteString("\nWhether it may be done is not for you to say, nor does an earlier answer of yours say it: the tool's answer decides. Call it now, before you " +
		"say anything, with their words as `evidence`. If they want it later, call " + laterTool + ". If you need to know one thing first, ask only that. " +
		"Then say in a few words what the answer says, and nothing else.")
	return b.String()
}
