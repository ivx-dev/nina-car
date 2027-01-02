package carcore

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/nina-ai-dev/nina-core/core"
	"github.com/nina-ai-dev/nina-core/routines"

	"github.com/nina-ai-dev/nina-car/core/carcore/port"
)

// Her routines in the car (the owner, 29 December 2026: "Routines Nina plugin, we missed it completely"): Nina Live's, by
// voice and with the person's yes (nina-core's package routines and its host, nina-narratives devices/routines). What a
// car makes different is here:
//
//   - a step is a tool of an installed plugin, or her own timers. It is asked of her director and the plugin's rules as a
//     standing one: nobody speaks at its moment.
//   - which steps a routine may hold: what does no harm with nobody watching. Which classes those are, her rules say
//     (nina-narratives ontology/policy/unwatched). The rest is refused when it is asked for, and again at its moment.
//   - a car is off most of the day. A moment that passed meanwhile starts its routine only within routineLate of it, and
//     she says so once when she keeps one.

// routineLate: the drive that begins ten minutes late still finds the cabin heated; the evening's does not.
const routineLate = 30 * time.Minute

// stepWait: how long a step waits for its plugin to attach. She may have started with the car a moment ago.
// stepTime: how long its call may take then, with a read that is asked until its answer is there.
const (
	stepWait = time.Minute
	stepTime = 45 * time.Second
)

// stepAsk: how long her rules are waited for while they are busy (her first beats after a start), stepAgain: how often
// they are asked meanwhile.
const (
	stepAsk   = 10 * time.Second
	stepAgain = time.Second
)

// What a step is to her rules (policy/unwatched step_of, step_fits): a deed carried out on a class, or a class read out.
const (
	stepDone = "carried_out"
	stepRead = "read_out"
)

// screenRules: the car's screen. To show a page is no deed of hers, so it has no class.
const screenRules = "screen"

const (
	stepNot = "%s is not for a routine in the car: I do it only when somebody asks for it at that moment. By myself I can set " +
		"the climate, play or stop the radio, read the news, the weather or what is coming, show a page, and set a reminder."
	stepUntold        = "I cannot tell just now whether a routine may do that. Ask me again in a moment."
	routineRunsOnlyOn = "Say once, in a few words, that it runs only while the car is on: if the car is off at its time, it is not done that day."
)

// routineSteps is what a step of a routine is in the car.
type routineSteps struct {
	k     *core.Core
	agent stepper // the installed plugins; nil: none
	deeds func(rules, verb string) (deeds []core.PackageDeed, known bool)
	own   map[string]port.VoiceTool               // her process's own tools that only read (what is coming), as her voice has them
	tell  func(atoms ...string) ([]string, error) // her rules are asked (core.Tell)
	home  func(o routines.Origin, card string, args map[string]any) (status, text string)
	say   func(key, text string)
	log   func(kind string, data map[string]any)
	wait  time.Duration
	mu    sync.Mutex
	said  map[string]stepSaid // what her rules said of a step, by way and class
}

// stepper is what a step needs of the installed plugins (port.Agent).
type stepper interface {
	StepOf(tool string) (port.Step, bool)
	TitleOf(app string) string
	StepNow(tool string, args map[string]any) string
	DoStep(ctx context.Context, tool string, args map[string]any, wait time.Duration, may func() string) (status, text string)
}

// carRoutines makes the car's of her core's routines. Before her beat runs.
func carRoutines(k *core.Core, agent *port.Agent, own []port.VoiceTool, say func(key, text string),
	log func(kind string, data map[string]any)) *routineSteps {
	r := &routineSteps{k: k, deeds: k.PackageDeeds, tell: k.Tell, own: map[string]port.VoiceTool{}, home: k.Routines.Call, say: say, log: log, wait: stepWait}
	if agent != nil {
		r.agent = agent
	}
	for _, t := range own {
		if t.Name == agendaToolName {
			r.own[t.Name] = t
		}
	}
	k.Routines.Late = routineLate.Seconds()
	k.Routines.Card = r.has
	k.Routines.May = r.may
	k.Routines.Call = r.do
	return r
}

func (r *routineSteps) step(tool string) (port.Step, bool) {
	if r.agent == nil {
		return port.Step{}, false
	}
	return r.agent.StepOf(tool)
}

func (r *routineSteps) has(tool string) bool {
	_, own := r.own[tool]
	_, plugin := r.step(tool)
	return own || plugin || tool == "home_timers"
}

// may is why a routine may not hold that step, for the person ("" it may, or it cannot be told yet: its plugin is not
// installed, or not there, which the call itself says).
func (r *routineSteps) may(tool string, args map[string]any) string {
	verb, _ := args["intent"].(string)
	if no := notYetInACar[tool][strings.ToUpper(strings.TrimSpace(verb))]; no != "" {
		return no
	}
	if tool == "home_timers" || r.own[tool].Name != "" {
		return ""
	}
	if strings.HasPrefix(tool, "home_") {
		return fmt.Sprintf(stepNot, "That")
	}
	s, installed := r.step(tool)
	if !installed {
		return ""
	}
	not := fmt.Sprintf(stepNot, "That, with "+s.Title+",")
	if s.Read {
		if s.Asked || s.About == "" {
			return not
		}
		return r.fits(stepRead, not, s.About)
	}
	deeds, known := r.deeds(s.Rules, s.Verb)
	if !known {
		return not // no proof that every deed is allowed
	}
	if len(deeds) == 0 && s.Rules != screenRules {
		return not
	}
	var classes []string
	for _, d := range deeds {
		if !slices.Contains(classes, d.Class) {
			classes = append(classes, d.Class)
		}
	}
	return r.fits(stepDone, not, classes...)
}

// fits is what her rules say of a step that is that, for each of CLASSES: "" it may be; NOT when one is none for it, and
// when her rules have no word for it (a class that is not hers, rules from before they were asked this).
//
// It is a word about a class and about no moment, so each is asked once in a run. That is needed, too: a routine that is
// proposed is read a second time in the middle of her rules' own beat, when they can be asked nothing.
func (r *routineSteps) fits(way, not string, classes ...string) string {
	for _, c := range classes {
		said, err := r.fit(way, c)
		switch {
		case err != nil:
			r.log("routine_not", map[string]any{"step": way, "of": c, "err": err.Error()})
			return not
		case said == stepUnsaid:
			return stepUntold
		case said == stepBarred:
			return not
		}
	}
	return ""
}

// stepSaid: what her rules say of a class; nothing while they are busy.
type stepSaid int

const (
	stepUnsaid stepSaid = iota
	stepFits
	stepBarred
)

func (r *routineSteps) fit(way, class string) (stepSaid, error) {
	key := way + "," + class
	r.mu.Lock()
	said := r.said[key]
	r.mu.Unlock()
	if said != stepUnsaid {
		return said, nil
	}
	type answer struct {
		said stepSaid
		err  error
	}
	got := make(chan answer, 1)
	until := time.Now().Add(stepAsk)
	go func() { // given up after stepAsk, whatever holds her rules
		for ; time.Now().Before(until); time.Sleep(stepAgain) {
			out, err := r.tell("step_of(" + key + ")")
			if err != nil || out != nil {
				a := answer{err: err, said: stepBarred}
				if slices.Contains(out, "step_fits("+key+")") {
					a.said = stepFits
				} else if err == nil && !slices.Contains(out, "step_barred("+key+")") {
					a.err = fmt.Errorf("her rules say nothing of a step: %v", out)
				}
				got <- a
				return
			}
		}
	}()
	select {
	case a := <-got:
		if a.err == nil {
			r.mu.Lock()
			if r.said == nil {
				r.said = map[string]stepSaid{}
			}
			r.said[key] = a.said
			r.mu.Unlock()
		}
		return a.said, a.err
	case <-time.After(stepAsk):
		return stepUnsaid, nil
	}
}

// do is a step at its moment. Its plugin says "sent" or "ok" where a home's card says "done".
func (r *routineSteps) do(o routines.Origin, tool string, args map[string]any) (status, text string) {
	if strings.HasPrefix(tool, "home_") {
		return r.home(o, tool, args)
	}
	ctx, cancel := context.WithTimeout(context.Background(), r.wait+stepTime)
	defer cancel()
	r.k.Log.Append(r.k.Cfg.Now(), routines.Owner, "call", o.Routine, "", map[string]any{"origin": o, "tool": tool}, 1)
	title, read := "", true
	if t, ok := r.own[tool]; ok {
		title = "What is coming"
		status, text = t.Call(ctx, args)
	} else if r.agent == nil {
		return "refused", "Not done: this car has no plugins."
	} else {
		status, text = r.agent.DoStep(ctx, tool, args, r.wait, func() string { return r.may(tool, args) })
		s, _ := r.step(tool)
		title, read = s.Title, s.Read
	}
	if !slices.Contains([]string{"ok", "sent", "done", "confirmed"}, status) {
		return status, text
	}
	if read {
		r.say("routine "+o.Routine, fmt.Sprintf("The time of the person's routine “%s” has come, and it asks for this to be read to them now. "+
			"%s answered: %s. Tell them in a few sentences.", o.Name, title, text))
	}
	return "done", text
}

// ask is her routines' tool as her voice has it. A routine whose step cannot be asked now is not read back, and the
// person hears why; the first yes to one that has a time is answered with what a car cannot promise.
func (r *routineSteps) ask(call func(context.Context, map[string]any) (string, string)) func(context.Context, map[string]any) (string, string) {
	return func(ctx context.Context, args map[string]any) (string, string) {
		verb, _ := args["intent"].(string)
		switch strings.ToUpper(strings.TrimSpace(verb)) {
		case "PROPOSE", "CHANGE":
			if no := r.now(args["steps"]); no != "" {
				return "refused", no
			}
		case "KEEP":
			d, fresh := r.k.Routines.Draft()
			if slices.ContainsFunc(r.k.Routines.Defs(), func(kept routines.Def) bool { return kept.ID == d.ID }) {
				fresh = false // a change of one she keeps: it was said then
			}
			status, text := call(ctx, args)
			if _, still := r.k.Routines.Draft(); fresh && !still && d.When.Key == "" && status == "done" {
				text = strings.TrimSpace(text + " " + routineRunsOnlyOn)
			}
			return status, text
		}
		return call(ctx, args)
	}
}

// now is why a step of those cannot be asked at present, as her model is told it ("" none, or her core says it: words
// that are no list of steps, a step that a routine may not hold).
func (r *routineSteps) now(steps any) string {
	s, _ := steps.(string)
	var all []map[string]any
	if json.Unmarshal([]byte(s), &all) != nil {
		return ""
	}
	for _, args := range all {
		tool, _ := args["card"].(string)
		if tool == "" || strings.HasPrefix(tool, "home_") || r.own[tool].Name != "" {
			continue
		}
		delete(args, "card")
		if r.may(tool, args) != "" {
			return ""
		}
		no := ""
		if r.agent == nil {
			no = "Not done: this car has no plugins. Say so."
		} else {
			no = r.agent.StepNow(tool, args)
		}
		if no != "" {
			r.log("routine_not", map[string]any{"tool": tool}) // what of it does not fit may quote the person's words
			return no
		}
	}
	return ""
}

// words is what a routine does, for her screen, as a person says it: a plugin by the name it has there, once for its
// steps in a row, then what is asked of it.
func (r *routineSteps) words(d routines.Def) string {
	var parts []string
	last := ""
	for _, st := range d.Steps {
		s, plugin := r.step(st.Card)
		what := ""
		switch {
		case st.Card == agendaToolName:
			parts, last = append(parts, "Agenda: what is coming"), ""
			continue
		case !plugin:
			one := routines.Plain(routines.Def{Steps: []routines.Step{st}})
			parts, last = append(parts, strings.ToUpper(one[:1])+one[1:]), ""
			continue
		case s.Rules == screenRules && st.Args["app"] != nil: // what is brought says it all, not that a screen does it
			parts, last = append(parts, "shows "+r.appTitle(fmt.Sprint(st.Args["app"]))), ""
			continue
		default:
			what = askedOf(st.Card, s, st.Args)
		}
		if len(parts) > 0 && last == s.Title && what != "" {
			parts[len(parts)-1] += ", " + what
			continue
		}
		last = s.Title
		if what == "" { // its news, its weather: read
			parts, last = append(parts, s.Title), ""
			continue
		}
		parts = append(parts, s.Title+": "+what)
	}
	return strings.Join(parts, ", then ")
}

// units: a field that its plugin names by its unit says it after the number.
var units = map[string]string{"celsius": " °C", "percent": " %"}

// slugged: a plugin's id for something ("radio-paradise"), which is read as its words.
var slugged = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)+$`)

// askedOf is what is asked of a plugin's tool, by its declaration: first the thing it is about (its thing:), then the
// tool's own word, unless a value says it (set, play) or it reads what its plugin is named for (about:), then the
// values; a value whose field names no unit has the field's name beside it.
func askedOf(tool string, s port.Step, args map[string]any) string {
	_, verb, _ := strings.Cut(tool, "_")
	var words, values []string
	for _, k := range slices.Sorted(maps.Keys(args)) {
		v := args[k]
		if on, is := v.(string); is && (on == "true" || on == "false") {
			v = on == "true"
		}
		name, text := strings.ReplaceAll(k, "_", " "), fmt.Sprint(v)
		unit, measured := units[k]
		switch b, yesno := v.(bool); {
		case k == s.Thing:
			words = append(words, text)
		case yesno && k == "on":
			values = append(values, map[bool]string{true: "on", false: "off"}[b])
		case yesno && b:
			values = append(values, name)
		case yesno:
			values = append(values, "not "+name)
		case measured:
			values = append(values, text+unit)
		default:
			if _, is := v.(string); !is {
				text += " " + name
			} else if slugged.MatchString(text) {
				text = strings.ReplaceAll(text, "-", " ")
			}
			values = append(values, text)
		}
	}
	if !(len(values) > 0 && (verb == "set" || verb == "play")) && !(s.Read && s.About != "") {
		words = append(words, strings.ReplaceAll(verb, "_", " "))
	}
	return strings.Join(append(words, values...), " ")
}

// appTitle: an application as the car's screen names it; one that brings nothing for her, or a view's word, by its own.
func (r *routineSteps) appTitle(app string) string {
	if r.agent != nil {
		if t := r.agent.TitleOf(app); t != "" {
			return t
		}
	}
	if app == "" {
		return "a page"
	}
	first, n := utf8.DecodeRuneInString(app)
	return string(unicode.ToUpper(first)) + strings.ReplaceAll(app[n:], "-", " ")
}
