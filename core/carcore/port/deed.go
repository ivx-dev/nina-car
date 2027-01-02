package port

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	theia "github.com/perotheia/theia/go"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"

	"github.com/nina-ai-dev/nina-core/core"
	"github.com/nina-ai-dev/nina-core/tasks"

	"github.com/perotheia/theia/go/limits"

	"github.com/nina-ai-dev/nina-car/core/carcore/discreet"
	"github.com/nina-ai-dev/nina-core/dialoguegate"
)

// stateWait bounds a look at a plugin's state: its handler only reads.
const stateWait = 500 * time.Millisecond

// life is one process of a plugin, from its attach until its address goes.
type life struct {
	a     *Agent
	inst  Installed
	pack  *Pack
	start string
	ask   func(ctx context.Context, req, rep proto.Message) error // the call to its node (a test puts its own)
	shut  func()

	wake  chan struct{}
	ctx   context.Context
	close context.CancelFunc

	mu    sync.Mutex
	over  bool
	looks uint64 // looks begun
	quiet uint64 // a look up to this one began before her last deed's answer: it says nothing of what goes on
	// open: its deeds that are only sent. A plugin that is one thing has one (key ""): it has one state, so the newest
	// deed is what that shows. A plugin with things has one for a thing and the fields its `ok` is read from: "warmer in
	// the back" and "cooler in front", or the back's temperature and its fan, stand side by side.
	open map[string]*pending
	// things: what each of its things is, by its key, as last declared to her link (Things.KindOf), by the state last
	// read; "": its package does not say, and it is not declared
	things map[string]string
	saying sync.Mutex // one state's things are declared at a time (declare)
}

// pending is a deed that was sent and is not settled.
type pending struct {
	tool  *Tool
	key   string // in life.open
	thing string // which thing it is about, "" the plugin as a whole
	later chan core.Carried
	after uint64 // only a look begun after the plugin's answer says anything about it
	due   bool   // its time is over: the next look decides
	timer *time.Timer
}

func newLife(a *Agent, i Installed, p *Pack, start string) *life {
	var at uint32
	if a.node != nil {
		at = a.node.Addr().Instance
	}
	ref := theia.NewRef(i.Name, theia.Addr{Type: pluginType, Instance: at + i.ID})
	limits.Set(p.limits) // Theia checks each message by them before it is sent
	l := &life{a: a, inst: i, pack: p, start: start, wake: make(chan struct{}, 1), shut: ref.Close,
		ask: func(ctx context.Context, req, rep proto.Message) error { return theia.CallInto(ctx, ref, req, rep) }}
	if a.ask != nil {
		l.ask = a.ask
	}
	l.ctx, l.close = context.WithCancel(context.Background())
	return l
}

// end: its process is gone. A call that is out ends now, and what was only sent is never known.
func (l *life) end() {
	l.mu.Lock()
	if l.over {
		l.mu.Unlock()
		return
	}
	l.over = true
	l.settleAll("", nil)
	l.mu.Unlock()
	l.close()
	l.shut()
}

func (l *life) key() string { return "plugin " + l.inst.Name }

// call: a tool of her voice. What does not fit its request goes back before anybody is asked.
func (l *life) call(ctx context.Context, t *Tool, args map[string]any) (status, text string) {
	if t == nil {
		return "refused", "Not done: the plugin was updated and does not have this any more. Say so."
	}
	thing, fits := "", args
	if t.Thing != nil && !t.Read { // which thing: one the plugin has now, or nobody is asked (revisor, cabin-deeds 3)
		thing = l.pack.ThingOf(t, args)
		s, err := l.state(ctx)
		if err != nil {
			return "failed", fmt.Sprintf("Not done: %s did not answer. Say so.", l.inst.Title)
		}
		l.declare(s) // her link knows what it is before it is asked about it
		if el := l.pack.Element(s, thing); el != nil {
			if l.pack.Things.KindOf(el) == "" {
				return "refused", "Not done: " + noKind(l.inst.Title, thing) + " Say that you can't do this one."
			}
		} else {
			keys := l.pack.ThingKeys(s)
			has := strings.Join(keys, ", ")
			switch {
			case len(keys) == 0:
				// It answered and lists nothing (a car's climate whose vehicle broker is away): there is nothing to
				// choose from, so she is not told to ask which is meant.
				return "refused", nothingToActOn(l.inst.Title)
			case thing != "":
				return "refused", fmt.Sprintf("Not done: %s has no %q. It has: %s. Say so, or ask which is meant; do not choose one.", l.inst.Title, thing, has)
			case len(keys) > 0 && l.a.cfg.Core.PackageJudged(l.inst.Rules(), verbOf(l.pack, t), args):
				// None was said, and a deed like this is judged before her director is asked (nina-core judge.go):
				// what judges it may name the thing, or ask whose is meant in its own words. So nobody is refused
				// here; the call (carry) refuses a deed that still has no thing the plugin has. Whether the rest of
				// the call fits is checked with one of its things in the thing's place.
				fits = maps.Clone(args)
				fits[string(t.Thing.Name())] = keys[0]
			default:
				return "refused", fmt.Sprintf("Not done: this needs %q, which of %s's it is about, and none was said. It has: %s. "+
					"Ask the person which is meant; do not choose one.", t.Thing.Name(), l.inst.Title, has)
			}
		}
	}
	req, err := l.pack.Request(t, fits)
	if err != nil {
		return "error", fmt.Sprintf("Not done, the call does not fit: %v.", err)
	}
	if !t.Read {
		card, ok := l.card(asker(ctx))
		if !ok {
			return "refused", fmt.Sprintf("Not done: the rules of %s are not loaded. Say so.", l.inst.Title)
		}
		with := map[string]any{"intent": verbOf(l.pack, t)}
		for k, v := range args {
			if k != "intent" && k != "device" {
				with[k] = v
			}
		}
		if thing != "" {
			with["device"] = thing // her link's word for which of a plugin's things (ontolink: the frame's device)
		}
		return card.Call(ctx, with)
	}
	rep := dynamicpb.NewMessage(t.Op.Reply)
	// a read is a row in her log too, as a deed's call is (revisor, s-9421bfa0 step 4, finding 1): what was asked
	// with no rules asked is then on record, whoever marked it a read
	began := time.Now()
	err = l.answer(ctx, t, req, rep)
	// The transport can have filled the reply before it learns of a
	// restart. A departed process cannot speak for its replacement.
	if l.ctx.Err() != nil {
		proto.Reset(rep)
		err = errors.New("its process is gone")
	}
	l.a.log("read", map[string]any{"plugin": l.inst.Name, "tool": t.Name, "class": t.About, "request": l.message(req.ProtoReflect()), "answer": l.message(rep), "error": says(err), "ms": time.Since(began).Milliseconds()})
	switch {
	case errors.Is(err, errNotThere):
		return "failed", fmt.Sprintf("%s did not have the answer in time. Say so.", l.inst.Title)
	case err != nil:
		return "failed", fmt.Sprintf("%s did not answer. Say so.", l.inst.Title)
	}
	return "ok", l.pack.Words(rep)
}

// againEvery: between two calls of a read whose answer is not there yet.
const againEvery = 250 * time.Millisecond

var errNotThere = errors.New("the answer was not there in time")

// answer asks once; and where the answer says "not there yet" (Again) the same again, until it is there, its time is over,
// the person's turn is cut (ctx: a stop word, a barge-in), or the plugin's process is gone. Each call of her voice has a
// goroutine of its own (fsttm-live dispatch), and nothing is locked here: whoever waits is this call alone.
func (l *life) answer(ctx context.Context, t *Tool, req proto.Message, rep *dynamicpb.Message) error {
	if t.Again == nil {
		one, cancel := context.WithTimeout(ctx, t.Deadline)
		defer cancel()
		return l.ask(one, req, rep)
	}
	all, cancel := context.WithTimeoutCause(ctx, t.Again.Within, errNotThere)
	defer cancel()
	for {
		proto.Reset(rep)
		one, cancel := context.WithTimeout(all, t.Deadline)
		err := l.ask(one, req, rep)
		cancel()
		if all.Err() != nil && (err != nil || t.Again.While.of(rep)) {
			return context.Cause(all)
		}
		if err != nil || !t.Again.While.of(rep) {
			return err
		}
		select {
		case <-all.Done():
			return context.Cause(all)
		case <-l.ctx.Done():
			return errors.New("its process is gone")
		case <-time.After(againEvery):
		}
	}
}

func (l *life) card(from string) (tasks.Tool, bool) {
	for _, t := range l.a.cfg.Core.PackageTools(from) {
		if t.Domain == l.inst.Rules() {
			return t, true
		}
	}
	return tasks.Tool{}, false
}

func verbOf(p *Pack, t *Tool) string {
	for v, x := range p.Verbs {
		if x == t {
			return v
		}
	}
	return ""
}

// carry is the delegate of its rules (core.Delegate): one call of the plugin's node, never made again.
func (l *life) carry(ctx context.Context, verb string, f ontolink.Frame) (core.Carried, error) {
	t := l.pack.Verbs[verb]
	if t == nil {
		return core.Carried{Status: "failed", Text: saysNoDeed}, nil
	}
	args := map[string]any{}
	for k, v := range f {
		args[k] = v
	}
	if t.Thing != nil {
		// Behind the step and her director: the deed's thing is the one in her link's word for it ("device"), which
		// is the call's own when one was said, and the one its judge named when none was. And the plugin must have it
		// now, whoever named it and however long ago (a held deed's yes): or nothing is sent.
		name := string(t.Thing.Name())
		if l.pack.ThingOf(t, args) == "" && f["device"] != "" {
			args[name] = f["device"]
		}
		thing := l.pack.ThingOf(t, args)
		s, err := l.state(ctx)
		if err != nil {
			return core.Carried{Status: "failed", Text: l.inst.Title + " did not answer, and nothing was asked of it."}, nil
		}
		if el := l.pack.Element(s, thing); el != nil {
			if l.pack.Things.KindOf(el) == "" {
				return core.Carried{Status: "failed", Text: noKind(l.inst.Title, thing)}, nil
			}
		} else {
			has := strings.Join(l.pack.ThingKeys(s), ", ")
			if has == "" {
				return core.Carried{Status: "failed", Text: nothingToActOn(l.inst.Title)}, nil
			}
			if thing == "" {
				return core.Carried{Status: "failed", Text: fmt.Sprintf("this needs %q, which of %s's it is about, and none was said. It has: %s. "+
					"Ask the person which is meant; do not choose one.", name, l.inst.Title, has)}, nil
			}
			return core.Carried{Status: "failed", Text: fmt.Sprintf("%s has no %q. It has: %s.", l.inst.Title, thing, has)}, nil
		}
	}
	req, err := l.pack.Request(t, args)
	if err != nil {
		return core.Carried{Status: "failed", Text: err.Error()}, nil // nothing was sent
	}
	thing := l.pack.ThingOf(t, args)
	rep := dynamicpb.NewMessage(t.Op.Reply)
	ctx, cancel := context.WithTimeout(ctx, t.Deadline)
	defer cancel()
	began := time.Now()
	err = l.ask(ctx, req, rep)
	l.a.log("call", map[string]any{"plugin": l.inst.Name, "tool": t.Name, "request": l.message(req.ProtoReflect()), "answer": l.message(rep), "error": says(err), "ms": time.Since(began).Milliseconds()})
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) && t.Sent != nil { // it runs, and may have taken it: its state will tell
			return core.Carried{Later: l.wait(t, thing)}, err
		}
		return core.Carried{}, err
	}
	reason := t.Op.Reply.Fields().ByName("reason")
	switch {
	case enumName(reason.Enum(), rep.Get(reason).Enum()) != reasonOK:
		return core.Carried{Status: "failed", Text: l.pack.Words(rep)}, nil
	case t.Sent == nil:
		l.mu.Lock()
		// displaced by a newer deed: what became of it is not known. Never "failed": it may have happened. A deed
		// with no `sent` does not say which setting it touched: of a plugin with things, the open ones of its thing
		l.settleAll(thing, nil)
		l.quiet = l.looks
		l.mu.Unlock()
		l.look()
		l.attend(t, args)
		return core.Carried{Status: "confirmed", Text: l.pack.Words(rep)}, nil
	}
	l.attend(t, args)
	return core.Carried{Status: "sent", Text: l.pack.Words(rep), Later: l.wait(t, thing)}, nil
}

// says: an error as her log has it: a message that did not fit quotes the value (discreet.Error).
func says(err error) string {
	if err == nil {
		return ""
	}
	return discreet.Error(err.Error())
}

// wait keeps a deed until the plugin's state settles it. One look follows at once: the state may have changed between
// the plugin's answer and now, and its event would have come too early.
func (l *life) wait(t *Tool, thing string) <-chan core.Carried {
	later := make(chan core.Carried, 1)
	key := ""
	if t.Thing != nil { // a thing, and the fields its ok is read from: the setting
		var fields []string
		for f := range t.Sent.OK {
			fields = append(fields, string(f.Name()))
		}
		slices.Sort(fields)
		key = thing + "\x00" + strings.Join(fields, ",")
	}
	l.mu.Lock()
	// displaced by a newer deed on the same setting: what became of it is not known. Never "failed": it may have
	// happened (revisor, s-9421bfa0 step 4, finding 5: it was told her director as failed, "another deed took its
	// place", and with a plugin of two things, the cabin's two zones, the first had happened)
	l.settle(l.open[key], nil)
	if l.over {
		close(later)
		l.mu.Unlock()
		return later
	}
	l.quiet = l.looks
	d := &pending{tool: t, key: key, thing: thing, later: later, after: l.looks}
	d.timer = time.AfterFunc(t.Sent.Within, func() {
		l.mu.Lock()
		d.due = true
		l.mu.Unlock()
		l.look()
	})
	if l.open == nil {
		l.open = map[string]*pending{}
	}
	l.open[key] = d
	l.mu.Unlock()
	l.look()
	return later
}

// settle ends an open deed, with mu held: c nil, it is never known.
func (l *life) settle(d *pending, c *core.Carried) {
	if d == nil || l.open[d.key] != d {
		return
	}
	delete(l.open, d.key)
	d.timer.Stop()
	if c != nil {
		d.later <- *c
	}
	close(d.later)
}

// settleAll ends the open deeds as c, with mu held: of a plugin with things those about thing, else all ("" at its
// end: all).
func (l *life) settleAll(thing string, c *core.Carried) {
	for _, d := range l.open {
		if thing == "" || d.thing == thing {
			l.settle(d, c)
		}
	}
}

// look has its state read soon; many asks become one.
func (l *life) look() {
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

// follow reads its state once, and again each time it may have changed.
func (l *life) follow() {
	l.look()
	for {
		select {
		case <-l.ctx.Done():
			return
		case <-l.wake:
		}
		l.mu.Lock()
		l.looks++
		n := l.looks
		l.mu.Unlock()
		s, err := l.state(l.ctx)
		if l.ctx.Err() != nil {
			return
		}
		l.took(n, s, err)
	}
}

func (l *life) state(ctx context.Context) (protoreflect.Message, error) {
	ctx, cancel := context.WithTimeout(ctx, stateWait)
	defer cancel()
	s := dynamicpb.NewMessage(l.pack.State.Reply)
	return s, l.ask(ctx, dynamicpb.NewMessage(l.pack.State.Request), s)
}

// goes: what its state says of the classes it keeps (readings.yaml's going), told to her core at each read: her
// director hears from it a begin or an end that it does not hold (the radio started or stopped on its screen), and
// nothing where it holds the same (her core keeps that). Its process gone: her core is told by the package's unloading.
func (l *life) goes(now map[string]bool) {
	for _, class := range l.pack.Keeps() {
		if err := l.a.cfg.Core.PackageGoing(l.inst.Name, class, now[class]); err != nil {
			l.a.log("going", map[string]any{"plugin": l.inst.Name, "class": class, "error": err.Error()})
		}
	}
}

// took: its state as look n read it (err: it could not be read). It becomes her silent line about the plugin, and
// settles the deed that is open.
func (l *life) took(n uint64, s protoreflect.Message, err error) {
	if err != nil {
		l.a.log("state", map[string]any{"plugin": l.inst.Name, "error": says(err)})
	} else {
		if l.a.cfg.Know != nil {
			l.a.cfg.Know(l.key(), l.inst.Title+" now: "+l.pack.Words(s))
		}
		l.a.sounds(l.inst.Name, l.pack.Sounds(s))
		l.declare(s)
		// A read that the follower began before her own deed's answer is older than the deed: handed over after it,
		// it would tell her director that the music she has just stopped began (revisor, s-9421bfa0 step 5). The
		// look that follows every deed says what is.
		l.mu.Lock()
		old := n <= l.quiet
		l.mu.Unlock()
		if !old {
			l.goes(l.pack.Going(s))
		}
	}
	l.mu.Lock()
	var said []func()
	for _, d := range l.open {
		if n <= d.after {
			continue
		}
		var part protoreflect.Message // what the deed is settled against: the state, or its thing in it
		if err == nil {
			part = l.pack.Part(d.tool, s, d.thing)
		}
		switch x := d.tool.Sent; {
		case err != nil && d.due:
			l.settle(d, nil)
			said = append(said, func() { l.sayOver(d.tool, false, saysNoAnswer) })
		case err != nil:
		case part == nil && d.due: // its thing is not in the state any more
			l.settle(d, nil)
			said = append(said, func() { l.sayOver(d.tool, false, fmt.Sprintf("it has no %q now", d.thing)) })
		case part == nil:
		case x.OK.of(part):
			l.settle(d, &core.Carried{Status: "confirmed", Text: l.pack.Words(part)})
		case x.Overtaken != nil && x.Overtaken.of(part):
			// somebody's own act came after hers (a hand on the dial, a stop on the screen): a newer deed, a person's.
			// Hers ends as not known and nothing is said, as when her own newer deed takes its place
			l.settle(d, &core.Carried{Status: "unknown", Verdict: core.VerdictOvertaken, Text: saysOvertaken + " " + l.pack.Words(part)})
		case x.Unknown != nil && x.Unknown.of(part):
			// the plugin itself says that it cannot be seen (the car did not report it in time): not known, never
			// failed, and she says once what is true. A hand on the dial is Overtaken, never listed here. Its verdict,
			// not_seen, is the car's: somebody watched and nothing changed. A value of 0 is the plugin's start (it
			// knows of no deed, started again): nobody watched, so no verdict, and the span keeps its end (revisor)
			verdict := core.VerdictNotSeen
			if x.Unknown.atStart(part) {
				verdict = ""
			}
			l.settle(d, &core.Carried{Status: "unknown", Verdict: verdict, Text: saysUnseen + " " + l.pack.Words(part)})
			said = append(said, func() { l.sayOver(d.tool, false, l.pack.Words(part)) })
		case !x.While.of(part):
			// what the person is owed for it is her core's to call (Late): with her wait (core.Config.SentWait) a
			// failure that comes within it is her answer already, and told here too it would be said twice
			why := x.Say != nil && part.Get(x.Say).Enum() != 0
			l.settle(d, &core.Carried{Status: "failed", Text: l.pack.Words(part), Late: func() { l.sayProblem(part, why) }})
		case d.due: // not a failure: a radio that waits for a phone call to end plays after it
			l.settle(d, &core.Carried{Status: "unknown", Text: saysUnderWay})
			said = append(said, func() { l.sayOver(d.tool, true, l.pack.Words(part)) })
		}
	}
	l.mu.Unlock()
	for _, say := range said {
		say()
	}
}

// declare says to her link what each of the plugin's things is, when the state's things differ from the last it said: a
// new one (or one that is something else now) by the kind tools.yaml says (Things.KindOf), one that is gone, or whose
// kind it does not say, forgotten (revisor's answer (1), s-9421bfa0 step 6). Only a verb over several kinds of thing
// reads it; it is declared all the same, one way.
func (l *life) declare(s protoreflect.Message) {
	if l.pack.Things == nil || !l.pack.Rules {
		return
	}
	keys := l.pack.ThingKeys(s)
	slices.Sort(keys)
	var twice []string // a key that two elements have: the first is the thing, and her log says that there is another
	for i := 1; i < len(keys); i++ {
		if keys[i] == keys[i-1] && !slices.Contains(twice, keys[i]) {
			twice = append(twice, keys[i])
		}
	}
	keys = slices.Compact(keys)
	now := make(map[string]string, len(keys))
	for _, k := range keys {
		now[k] = l.pack.Things.KindOf(l.pack.Element(s, k))
	}
	l.saying.Lock()
	defer l.saying.Unlock()
	l.mu.Lock()
	was := l.things
	l.things = now
	l.mu.Unlock()
	if maps.Equal(was, now) {
		return
	}
	for k := range was {
		if now[k] == "" {
			l.a.cfg.Core.PackageThing(l.inst.Name, k, "")
		}
	}
	for _, k := range keys {
		if now[k] != "" && was[k] != now[k] {
			if err := l.a.cfg.Core.PackageThing(l.inst.Name, k, now[k]); err != nil {
				l.a.log("state", map[string]any{"plugin": l.inst.Name, "error": "a thing not declared: " + says(err)})
			}
		}
	}
	row := map[string]any{"plugin": l.inst.Name, "kind": l.pack.Things.Kind, "things": l.keys(keys), "twice": l.keys(twice)}
	if l.pack.Things.Kinds != nil { // which are of which, and under "" the ones nothing is said of
		of := map[string][]string{}
		for _, k := range keys {
			of[now[k]] = append(of[now[k]], k)
		}
		kinds := map[string]any{}
		for kind, ks := range of {
			kinds[kind] = l.keys(ks)
		}
		row["kinds"] = kinds
	}
	l.a.log("things", row)
}

// noKind: why no deed is done on a thing whose kind the plugin's package does not say.
func noKind(title, thing string) string {
	return fmt.Sprintf("%s does not say what kind of thing %q is, so your rules can't judge it, and nothing was asked of it.", title, thing)
}

// sayOver: a deed's time is over and it is neither seen to have happened nor to have failed. The person who asked
// heard "it starts" and then nothing: she says once what is true (revisor, s-9421bfa0 step 4, finding 9;
// ivx-controller's ruling of 24 December). under: its state is one that may still lead to it (a radio paused by the
// car plays when the call is over); else its state could not be read. Both are a row in her log, and not the same one.
func (l *life) sayOver(t *Tool, under bool, what string) {
	l.a.log("over", map[string]any{"plugin": l.inst.Name, "tool": t.Name, "under_way": under, "state": l.pack.textForLog(what, l.a.cfg.LogValues)})
	if l.a.cfg.Say == nil {
		return
	}
	if under {
		l.a.cfg.Say(l.key(), fmt.Sprintf("What the person asked of %s has not happened yet. It is still under way and may happen by itself: %s. "+
			"Tell them so in a few words, with what it waits for if the state says it. Do not ask %s for it again.", l.inst.Title, what, l.inst.Title))
		return
	}
	l.a.cfg.Say(l.key(), fmt.Sprintf("What the person asked of %s: whether it happened is not known, %s. Tell them so in a few words. Do not ask %s for it again.",
		l.inst.Title, what, l.inst.Title))
}

// sayProblem: what a person asked for by voice was sent and then did not come about. The person heard "asked for, not
// yet seen" and is owed one sentence, whether or not the plugin names why (ivx-controller, 24 December, on revisor's
// read of the zone, (iii); it is finding 9's sibling). why: the tool's `say` field names a reason, and she gives it;
// else she says that it did not come about and that no reason is given, and makes none up. This is its one place.
func (l *life) sayProblem(s protoreflect.Message, why bool) {
	l.a.log("say", map[string]any{"plugin": l.inst.Name, "state": l.message(s), "why": why})
	if l.a.cfg.Say == nil {
		return
	}
	if why {
		l.a.cfg.Say(l.key(), fmt.Sprintf("What the person asked of %s did not come about: %s. Tell them so in a few words.", l.inst.Title, l.pack.Words(s)))
		return
	}
	l.a.cfg.Say(l.key(), fmt.Sprintf("What the person asked of %s did not come about, and %s gives no reason: %s. Tell them so in a few words; "+
		"do not guess at a reason.", l.inst.Title, l.inst.Title, l.pack.Words(s)))
}

// read is the readings of its rules (core.PluginPackage.Read), taken from its state now. No state, no readings: then
// its rules let nothing through that needs them.
func (l *life) read(ctx context.Context, _ string, args map[string]any) (string, error) {
	verb, _ := args["verb"].(string)
	s, err := l.state(ctx)
	if err != nil {
		return "", err
	}
	// a deed about a thing reads that thing: which, her core says with the frame (the request's field by its name)
	t := l.pack.Verbs[verb]
	frame, _ := args["frame"].(map[string]any)
	b, err := json.Marshal(map[string]any{"atoms": l.pack.Atoms(verb, l.pack.Part(t, s, l.pack.ThingOf(t, frame)))})
	return string(b), err
}

// nothingToActOn: what she is told when the plugin answered and lists none of its things.
func nothingToActOn(title string) string {
	return fmt.Sprintf("Not done: %s lists nothing to act on just now, so nothing was asked of it. Say so; do not ask which is meant.", title)
}

// DeedOf: what a call of a plugin's tool is to her rules, its deed and its class (false: no tool of a plugin that runs, one that
// only reads, or none of her rules' deeds). Nothing is done, and nobody is asked.
func (a *Agent) DeedOf(tool string, args map[string]any) (deed, class string, ok bool) {
	a.mu.Lock()
	p := a.byTool[tool]
	var l *life
	if p != nil && !slices.Contains(a.off, p.inst.Name) {
		l = p.live
	}
	a.mu.Unlock()
	if l == nil {
		return "", "", false
	}
	t := l.pack.byName[tool]
	if t == nil || t.Read || a.cfg.Core == nil {
		return "", "", false
	}
	return l.deedOf(t, args)
}

// deedOf: what a call of t is to her rules, by the thing it names (Pack.Frame). A plugin with things of several kinds: one
// it does not have, or whose kind it does not say, makes no deed of it.
func (l *life) deedOf(t *Tool, args map[string]any) (deed, class string, ok bool) {
	if thing := l.pack.ThingOf(t, args); thing != "" && l.pack.Things.Kinds != nil {
		l.mu.Lock()
		kind := l.things[thing]
		l.mu.Unlock()
		if kind == "" {
			return "", "", false
		}
	}
	return l.a.cfg.Core.PackageDeed(l.inst.Rules(), verbOf(l.pack, t), l.pack.Frame(t, args))
}

// Plain: a call's arguments without the words her core, her dialogue and its gate (gateArguments) put beside the plugin's own.
func Plain(args map[string]any) map[string]any {
	out := make(map[string]any, len(args))
	for k, v := range args {
		if !slices.Contains(hers, k) && k != dialoguegate.SaidTo && k != "also" {
			out[k] = v
		}
	}
	return out
}
