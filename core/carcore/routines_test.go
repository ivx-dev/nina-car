package carcore

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"
	"github.com/nina-ai-dev/nina-core/core"
	"github.com/nina-ai-dev/nina-core/routines"
	"github.com/nina-ai-dev/nina-core/timers"

	"github.com/nina-ai-dev/nina-car/core/carcore/port"
	ag "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_agenda"
)

// carPlugins stands in for the installed plugins: Climate with one deed and a read, a radio, news, the screen, and one
// with everything that a routine may not do, its classes as the cabin's, the phone's and the navigation's rules have them.
type carPlugins struct {
	mu     sync.Mutex
	asked  []string
	away   string // what StepNow says
	answer string // the status of a deed: "" sent
}

var carTools = map[string]port.Step{
	"hvac_set":           {Title: "Climate", Rules: "hvac", Verb: "HVAC_SET", Thing: "zone"},
	"hvac_now":           {Title: "Climate", Read: true},
	"hvac_fan":           {Title: "Climate", Rules: "hvac", Verb: "HVAC_FAN", Thing: "zone"},
	"hvac_warmer":        {Title: "Climate", Rules: "hvac", Verb: "HVAC_WARMER", Thing: "zone"},
	"hvac_recirculation": {Title: "Climate", Rules: "hvac", Verb: "HVAC_RECIRCULATION", Thing: "zone"},
	"radio_stop":         {Title: "Radio", Rules: "radio", Verb: "RADIO_STOP"},
	"radio_play":         {Title: "Radio", Rules: "radio", Verb: "RADIO_PLAY"},
	"feeds_news":         {Title: "News", Read: true, About: "feed"},
	"weather_ahead":      {Title: "Weather", Read: true, About: "weather"},
	"screen_show":        {Title: "Screen", Rules: "screen", Verb: "SCREEN_SHOW"},
	"door_open":          {Title: "Cabin", Rules: "cabin", Verb: "DOOR_OPEN"},
	"window_open":        {Title: "Cabin", Rules: "cabin", Verb: "WINDOW_OPEN"},
	"message_send":       {Title: "Phone", Rules: "phone", Verb: "MESSAGE_SEND"},
	"unknown_deed":       {Title: "Unknown", Rules: "absent", Verb: "UNKNOWN"},
	"seat_warm":          {Title: "Cabin", Rules: "cabin", Verb: "SEAT_WARM"},
	"trunk_open":         {Title: "Cabin", Rules: "cabin", Verb: "TRUNK_OPEN"},
	"doors_unlock":       {Title: "Cabin", Rules: "cabin", Verb: "DOORS_UNLOCK"},
	"seat_move":          {Title: "Cabin", Rules: "cabin", Verb: "SEAT_MOVE"},
	"phone_call":         {Title: "Phone", Rules: "phone", Verb: "PHONE_CALL"},
	"phone_accept":       {Title: "Phone", Rules: "phone", Verb: "PHONE_ACCEPT"},
	"phone_unread":       {Title: "Phone", Read: true},
	"nav_go":             {Title: "Navigation", Rules: "nav", Verb: "NAV_GO"},
	"shop_buy":           {Title: "Shop", Rules: "shop", Verb: "SHOP_BUY"},
	"search_web":         {Title: "Search", Read: true, Asked: true, About: "statement"},
}

func carDeeds(rules, verb string) ([]core.PackageDeed, bool) {
	of := map[string][]core.PackageDeed{
		"HVAC_SET": {{Deed: "set", Class: "climate"}}, "RADIO_PLAY": {{Deed: "begin", Class: "music"}}, "SCREEN_SHOW": nil,
		"DOOR_OPEN": {{Deed: "open", Class: "door"}}, "WINDOW_OPEN": {{Deed: "open", Class: "window"}},
		"MESSAGE_SEND": {{Deed: "tell", Class: "person"}},
		"SEAT_WARM":    {{Deed: "set", Class: "seat_tempering"}}, "TRUNK_OPEN": {{Deed: "open", Class: "opening"}},
		"DOORS_UNLOCK": {{Deed: "release", Class: "lock"}}, "SEAT_MOVE": {{Deed: "set", Class: "climate"}, {Deed: "set", Class: "adjusting"}},
		"PHONE_CALL": {{Deed: "tell", Class: "person"}}, "PHONE_ACCEPT": nil, "NAV_GO": {{Deed: "begin", Class: "journey"}},
		"SHOP_BUY": {{Deed: "order", Class: "product"}},
	}
	d, known := of[verb]
	return d, known
}

func (p *carPlugins) StepOf(tool string) (port.Step, bool) { s, ok := carTools[tool]; return s, ok }
func (p *carPlugins) TitleOf(app string) string {
	return map[string]string{"web-radio": "Radio", "weather": "Weather"}[app]
}
func (p *carPlugins) StepNow(tool string, _ map[string]any) string {
	if _, ok := carTools[tool]; !ok {
		return "Not done: nothing installed in this car has " + tool
	}
	return p.away
}
func (p *carPlugins) DoStep(_ context.Context, tool string, args map[string]any, _ time.Duration, may func() string) (string, string) {
	if no := may(); no != "" {
		return "refused", no
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.asked = append(p.asked, fmt.Sprint(tool, args))
	switch {
	case p.answer != "":
		return p.answer, "it did not"
	case carTools[tool].Read:
		return "ok", `{"first":"a bridge is open again"}`
	}
	return "sent", "asked for"
}

func (p *carPlugins) did() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return strings.Join(p.asked, "|")
}

// EACH KIND OF STEP, by nobody's word of that moment: climate, the radio, a page, the news, the weather, what is coming
// and a reminder; and none of the rest, a class nobody thought of and a deed over two kinds of which one is not allowed
// among them.
func TestWhichStepsARoutineMayHoldInACar(t *testing.T) {
	r := &routineSteps{agent: &carPlugins{}, deeds: carDeeds, tell: unwatchedRules, log: func(string, map[string]any) {}, own: map[string]port.VoiceTool{agendaToolName: {Name: agendaToolName}}}
	for _, tool := range []string{"hvac_set", "radio_play", "screen_show", "feeds_news", "weather_ahead", agendaToolName} {
		if no := r.may(tool, map[string]any{}); no != "" {
			t.Errorf("%s is refused: %s", tool, no)
		}
	}
	for _, tool := range []string{"seat_warm", "window_open", "door_open", "message_send", "unknown_deed", "trunk_open", "doors_unlock", "seat_move", "phone_call", "phone_accept", "phone_unread", "nav_go", "shop_buy", "search_web", "hvac_now", "home_music", "home_scenes"} {
		if no := r.may(tool, map[string]any{"intent": "X"}); !strings.Contains(no, "is not for a routine in the car") {
			t.Errorf("%s is allowed, or refused without a word: %q", tool, no)
		}
	}
	if no := r.may("home_timers", map[string]any{"intent": "SET", "minutes": 5.0, "subject": "the keys"}); no != "" {
		t.Errorf("a reminder: %s", no)
	}
	if no := r.may("home_timers", map[string]any{"intent": "REMIND", "occasion": "leaving"}); no != "In the car I can remind you at a time." {
		t.Errorf("a reminder by an occasion, which the car has not: %q", no)
	}
}

// unwatchedRules stands in for her rules (ontology/policy/unwatched): TestWhatARoutineMayHoldIsHerRules asks the real ones.
func unwatchedRules(atoms ...string) ([]string, error) {
	out := []string{}
	for _, a := range atoms {
		way, class, _ := strings.Cut(strings.TrimSuffix(strings.TrimPrefix(a, "step_of("), ")"), ",")
		if class == "product" {
			return nil, fmt.Errorf("%s is no class of hers", class)
		}
		fits := "step_barred("
		if slices.Contains(unwatchedBefore[way], class) {
			fits = "step_fits("
		}
		out = append(out, fits+way+","+class+")")
	}
	return out, nil
}

// unwatchedBefore: what this host allowed by two lists of its own, before her rules were asked (until 2 January 2027).
var unwatchedBefore = map[string][]string{
	stepDone: {"climate", "heating", "cooling", "demisting", "recirculating", "music"},
	stepRead: {"feed", "weather"},
}

// HER RULES ALLOW WHAT THE HOST'S LISTS DID, AND NOTHING ELSE: every class she has, both ways; and every tool of every
// plugin of CAR_PLUGIN_DIRS (installed packages), by what its own rules say that it does. With -v, the table.
func TestWhatARoutineMayHoldIsHerRules(t *testing.T) {
	rules := faultRules(t)
	stateRun(t, rules, startHome(t), func(cb *cabinRun) {
		b, err := os.ReadFile(filepath.Join(rules, "domains", "ontology", "port", "her.rows"))
		if err != nil {
			t.Fatal(err)
		}
		classes := strings.Fields("braking cable_lock seat_adjusting lamps") // a car's own, which that file has not
		for _, m := range regexp.MustCompile(`(?m)^T (?:class|ported) \S+ (?:closed )?(.*)$`).FindAllStringSubmatch(string(b), -1) {
			classes = append(classes, strings.Fields(m[1])...)
		}
		if len(classes) < 100 {
			t.Fatalf("her classes: %v", classes)
		}
		// a class that no port reaches is not compiled into an image: no plugin can bring a deed on it, and her rules say
		// nothing of it, which is a no (recirculating: the climate's switches are deeds on climate)
		dirs, _ := filepath.Glob(filepath.Join(rules, "domains", "build", "car.image.v-*", "members", "director"))
		if len(dirs) != 1 {
			t.Fatalf("her director: %v", dirs)
		}
		dropped, err := ontolink.PrunedOf(dirs[0])
		if err != nil || len(dropped) == 0 {
			t.Fatalf("the classes her image dropped: %v %v", dropped, err)
		}
		r := cb.c.steps
		if r == nil {
			t.Fatal("she keeps no routines in the car")
		}
		for _, way := range []string{stepDone, stepRead} {
			for _, c := range classes {
				before := slices.Contains(unwatchedBefore[way], c) && !slices.Contains(dropped, c)
				if now := r.fits(way, "no", c) == ""; now != before {
					t.Errorf("%s %s: %v, and it was %v", way, c, now, before)
				}
			}
		}
		if no := r.fits(stepDone, "no", "product"); no != "no" {
			t.Errorf("a class that is none of hers: %q", no)
		}
		packages := os.Getenv("CAR_PLUGIN_DIRS")
		if packages == "" {
			return
		}
		root := pluginRoot(t, strings.Split(packages, ":")...)
		loadPlugins(t, cb.c.K, root, &carried{})
		r.agent = port.New(port.Config{Plugins: []string{root}, Core: cb.c.K})
		found, _ := port.ReadRecord([]string{root})
		asked := 0
		for _, inst := range found {
			pack, err := port.ReadPack(filepath.Join(inst.Dir, "nina"))
			if err != nil {
				t.Fatal(err)
			}
			for _, tool := range pack.Tools {
				s, _ := r.step(tool.Name)
				what, before := "read "+s.About, s.Read && !s.Asked && slices.Contains(unwatchedBefore[stepRead], s.About)
				if !s.Read {
					deeds, known := r.deeds(s.Rules, s.Verb)
					before = known && (len(deeds) > 0 || s.Rules == screenRules) &&
						!slices.ContainsFunc(deeds, func(d core.PackageDeed) bool { return !slices.Contains(unwatchedBefore[stepDone], d.Class) })
					what = fmt.Sprint(deeds)
				}
				now := r.may(tool.Name, nil) == ""
				asked++
				t.Logf("| %s | %s | %v | %v |", tool.Name, what, before, now)
				if now != before {
					t.Errorf("%s (%s): %v, and it was %v", tool.Name, what, now, before)
				}
			}
		}
		if asked < 30 {
			t.Errorf("only %d tools were asked about", asked)
		}
	})
}

func proposed(steps string, more map[string]any) map[string]any {
	a := map[string]any{"intent": "PROPOSE", "name": "morning heating", "at": "07:30", "every": "weekdays", "steps": steps}
	for k, v := range more {
		a[k] = v
	}
	return a
}

const heatIt = `[{"card":"hvac_set","zone":"driver","celsius":22},{"card":"hvac_set","zone":"passenger","celsius":22}]`

// A ROUTINE IN A CAR, with her real rules: read back and not kept before the yes; kept, with what she cannot promise said
// once; listed; changed to another time by the same two turns; off; on by a press; run now, its steps asked of the plugin;
// there after a restart; forgotten. A step that opens is refused in one plain sentence, and nothing of it is read back.
func TestInACarARoutineIsKeptRunAndOutlivesARestart(t *testing.T) {
	home, rules, plugins := startHome(t), []string{faultRules(t)}, &carPlugins{}
	with := func(f func(c *Car, ask func(args map[string]any) (string, string))) {
		runningCar(t, home, rules, func(c *Car) {
			if c.steps == nil || c.K.Routines == nil {
				t.Fatal("she keeps no routines in the car")
			}
			c.steps.agent, c.steps.deeds = plugins, carDeeds
			tool := voiceTools(nil, c.K, c.steps, nil).Funcs["home_routines"]
			f(c, func(args map[string]any) (string, string) {
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer cancel()
				out := tool(ctx, args)
				if testing.Verbose() {
					fmt.Printf("--- %v\n    %v: %v\n", args, out["status"], out["text"])
				}
				return fmt.Sprint(out["status"]), fmt.Sprint(out["text"])
			})
		})
	}
	with(func(c *Car, ask func(map[string]any) (string, string)) {
		if c.K.Routines.Late != 1800 {
			t.Errorf("a moment is let go after %v s", c.K.Routines.Late)
		}
		if it := c.K.Routines.Items(); len(it) != 0 {
			t.Errorf("routines nobody made: %+v", it)
		}
		st, text := ask(proposed(heatIt, nil))
		if st != "done" || !strings.Contains(text, "at 07:30, weekdays") || !strings.Contains(text, "22") || len(c.K.Routines.Items()) != 0 {
			t.Fatalf("proposed: %s %q, kept %v", st, text, c.K.Routines.Items())
		}
		if st, text = ask(map[string]any{"intent": "KEEP"}); st != "done" || !strings.Contains(text, "only while the car is on") {
			t.Errorf("the yes: %s %q", st, text)
		}
		it := c.steps.items()
		if len(it) != 1 || !it[0].On || it[0].When != "at 07:30, weekdays" || it[0].Text != "Climate: driver 22 °C, passenger 22 °C" {
			t.Fatalf("kept: %+v", it)
		}
		if st, text = ask(map[string]any{"intent": "LIST"}); st != "done" || !strings.Contains(text, "morning heating") {
			t.Errorf("which routines: %s %q", st, text)
		}
		change := proposed(heatIt, map[string]any{"intent": "CHANGE", "at": "07:00"})
		if st, text = ask(change); st != "done" || !strings.Contains(text, "at 07:00") || c.K.Routines.Items()[0].When != "at 07:30, weekdays" {
			t.Errorf("changed before the yes: %s %q %+v", st, text, c.K.Routines.Items())
		}
		if st, text = ask(map[string]any{"intent": "KEEP"}); st != "done" || c.K.Routines.Items()[0].When != "at 07:00, weekdays" ||
			strings.Contains(text, "only while the car is on") {
			t.Errorf("changed to seven: %s %q %+v", st, text, c.K.Routines.Items())
		}
		if st, text = ask(map[string]any{"intent": "OFF", "name": "morning heating"}); st != "done" || c.K.Routines.Items()[0].On {
			t.Errorf("off: %s %q", st, text)
		}
		if _, err := c.K.RoutineButton("on morning_heating"); err != nil || !c.K.Routines.Items()[0].On {
			t.Errorf("on by a press: %v %+v", err, c.K.Routines.Items())
		}
		if st, text = ask(map[string]any{"intent": "KEEP", "name": "morning heating"}); strings.Contains(text, "only while the car is on") {
			t.Errorf("said a second time: %s %q", st, text)
		}
		for steps, want := range map[string]string{
			`[{"card":"trunk_open"}]`: "is not for a routine in the car",
			`[{"card":"hvac_set","zone":"driver","celsius":22},{"card":"doors_unlock"}]`: "is not for a routine in the car",
			`[{"card":"sauna_on"}]`: "nothing installed in this car has sauna_on",
		} {
			st, text := ask(proposed(steps, map[string]any{"name": "another"}))
			if _, draft := c.K.Routines.Draft(); st != "refused" || !strings.Contains(text, want) || draft || strings.Contains(text, "names something that is not here") {
				t.Errorf("%s: %s %q, read back %v", steps, st, text, draft)
			}
		}
		if len(c.K.Routines.Items()) != 1 {
			t.Errorf("after the refusals: %+v", c.K.Routines.Items())
		}
	})
	with(func(c *Car, ask func(map[string]any) (string, string)) {
		if it := c.K.Routines.Items(); len(it) != 1 || !it[0].On || it[0].When != "at 07:00, weekdays" || it[0].Next.IsZero() {
			t.Fatalf("after a restart: %+v", it)
		}
		if st, text := ask(map[string]any{"intent": "RUN", "name": "morning heating"}); st != "done" {
			t.Errorf("run now: %s %q", st, text)
		}
		for end := time.Now().Add(10 * time.Second); strings.Count(plugins.did(), "hvac_set") < 2 && time.Now().Before(end); {
			time.Sleep(50 * time.Millisecond)
		}
		if got := plugins.did(); got != "hvac_setmap[celsius:22 zone:driver]|hvac_setmap[celsius:22 zone:passenger]" {
			t.Errorf("what the run asked of the plugins: %s", got)
		}
		time.Sleep(1500 * time.Millisecond) // her beat ends the run
		if st, text := ask(map[string]any{"intent": "FORGET", "name": "morning heating"}); st != "done" || len(c.K.Routines.Items()) != 0 {
			t.Errorf("forgotten: %s %q %+v", st, text, c.K.Routines.Items())
		}
	})
	if r := rows(t, home, "routines", "ended"); len(r) != 1 || !strings.Contains(r[0], "finished") {
		t.Errorf("how the run ended: %v", r)
	}
}

// At its moment a step is a standing call: a deed that its plugin took is done, though it says "sent"; a reading is said to
// the person; one that a routine may not do any more is not asked; and a plugin's no stays a no.
func TestAStepAtItsMoment(t *testing.T) {
	runningCar(t, startHome(t), []string{faultRules(t)}, func(c *Car) {
		plugins, said := &carPlugins{}, []string{}
		c.steps.agent, c.steps.deeds = plugins, carDeeds
		c.steps.say = func(key, text string) { said = append(said, key+": "+text) }
		o := routines.Origin{Routine: "evening_news", Name: "evening news", Run: "r1"}
		if st, _ := c.steps.do(o, "hvac_set", map[string]any{"zone": "driver", "celsius": 22}); st != "done" || len(said) != 0 {
			t.Errorf("a deed the plugin took: %s, said %v", st, said)
		}
		if st, _ := c.steps.do(o, "feeds_news", map[string]any{}); st != "done" || len(said) != 1 ||
			!strings.Contains(said[0], "a bridge is open again") || !strings.Contains(said[0], "evening news") {
			t.Errorf("the news: %s, said %v", st, said)
		}
		before := plugins.did()
		for _, tool := range []string{"door_open", "window_open", "trunk_open", "seat_move", "seat_warm", "message_send", "shop_buy", "unknown_deed"} {
			if st, text := c.steps.do(o, tool, nil); st != "refused" || plugins.did() != before {
				t.Errorf("%s: %s %q, asked %s", tool, st, text, plugins.did())
			}
		}
		plugins.answer = "failed"
		if st, _ := c.steps.do(o, "hvac_set", nil); st != "failed" {
			t.Errorf("a plugin that did not do it: %s", st)
		}
		if st, _ := c.steps.do(o, "home_timers", map[string]any{"intent": "SET", "minutes": 30.0, "subject": "the keys"}); st != "done" || len(c.K.Timers.Items()) != 1 {
			t.Errorf("a reminder: %s %+v", st, c.K.Timers.Items())
		}
	})
}

// A plugin that cannot be asked now is said when the routine is asked for, and nothing is read back.
func TestARoutineWhosePluginIsAwayIsNotReadBack(t *testing.T) {
	r := &routineSteps{agent: &carPlugins{away: "Not done: Climate is switched off in this car."}, deeds: carDeeds, tell: unwatchedRules, log: func(string, map[string]any) {}}
	called := 0
	ask := r.ask(func(context.Context, map[string]any) (string, string) { called++; return "done", "" })
	if st, text := ask(context.Background(), proposed(heatIt, nil)); st != "refused" || !strings.Contains(text, "switched off") || called != 0 {
		t.Errorf("Climate is off: %s %q, her rules asked %d times", st, text, called)
	}
	r.agent = &carPlugins{}
	if st, _ := ask(context.Background(), proposed(heatIt, nil)); st != "done" || called != 1 {
		t.Errorf("CONTROL, Climate is there: %s, asked %d times", st, called)
	}
	r.agent = nil
	if st, text := ask(context.Background(), proposed(heatIt, nil)); st != "refused" || !strings.Contains(text, "no plugins") {
		t.Errorf("a car without plugins: %s %q", st, text)
	}
}

// The Agenda has today's runs of the routines that are on, each by its time among her timers.
func TestTodaysRoutinesAreInWhatIsComing(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.Local)
	st := comingWith([]timers.Item{{Number: 1, Text: "the eggs", At: now.Add(3 * time.Hour)}}, nil, 0, now,
		routines.Item{Name: "evening news", On: true, Next: now.Add(6 * time.Hour)},
		routines.Item{Name: "off", Next: now.Add(time.Hour)},
		routines.Item{Name: "on a change", On: true},
		routines.Item{Name: "tomorrow's", On: true, Next: now.Add(13 * time.Hour)},
		routines.Item{Name: "tea", On: true, Next: now.Add(2 * time.Hour)})
	var got []string
	for _, c := range st.Coming {
		got = append(got, fmt.Sprint(c.Kind, " ", c.What))
	}
	timer, routine := ag.AgendaKind_AgendaKind_AGENDA_TIMER, ag.AgendaKind_AgendaKind_AGENDA_ROUTINE
	if want := fmt.Sprint(routine, " tea|", timer, " the eggs|", routine, " evening news"); strings.Join(got, "|") != want {
		t.Errorf("what is coming: %v", got)
	}
	// and the card asks for them each time it looks: one kept meanwhile is there
	var kept []routines.Item
	c := &agendaCard{now: func() time.Time { return now }, routines: func() []routines.Item { return kept }}
	if st := c.state(nil); len(st.Coming) != 0 {
		t.Errorf("none kept: %v", st.Coming)
	}
	kept = []routines.Item{{Name: "tea", On: true, Next: now.Add(2 * time.Hour)}}
	if st := c.news(nil); st == nil || len(st.Coming) != 1 || st.Coming[0].What != "tea" {
		t.Errorf("one kept meanwhile: %v", st)
	}
}

// WHAT A ROUTINE DOES, as its page says it: a plugin's title once for its steps in a row; the thing first, a number with the
// unit its field is named by; set and play unsaid beside what is set and played; a read by its title; a page by the name of
// what it shows. What is not known keeps the tool's own words.
func TestWhatARoutineDoesInWords(t *testing.T) {
	r := &routineSteps{agent: &carPlugins{}, own: map[string]port.VoiceTool{}}
	st := func(card string, args ...any) routines.Step {
		m := map[string]any{}
		for i := 0; i < len(args); i += 2 {
			m[args[i].(string)] = args[i+1]
		}
		return routines.Step{Card: card, Args: m}
	}
	for _, c := range []struct {
		want  string
		steps []routines.Step
	}{
		{"Climate: driver 22 °C, passenger 22 °C", []routines.Step{st("hvac_set", "zone", "driver", "celsius", 22.0), st("hvac_set", "zone", "passenger", "celsius", 22.0)}},
		{"Climate: driver 21.5 °C, then Radio: jazz, then News", []routines.Step{st("hvac_set", "zone", "driver", "celsius", 21.5), st("radio_play", "station", "jazz"), st("feeds_news")}},
		{"Radio: night train, then Climate: driver 20 °C, then Radio: soul", []routines.Step{st("radio_play", "station", "night-train"), st("hvac_set", "zone", "driver", "celsius", 20.0), st("radio_play", "station", "soul")}},
		{"Climate: driver fan 40 %, cabin recirculation on, cabin recirculation off", []routines.Step{st("hvac_fan", "zone", "driver", "percent", 40.0),
			st("hvac_recirculation", "zone", "cabin", "on", true), st("hvac_recirculation", "zone", "cabin", "on", "false")}},
		{"Radio: stop", []routines.Step{st("radio_stop")}},
		{"News: bridges, then Weather", []routines.Step{st("feeds_news", "words", "bridges"), st("weather_ahead")}},
		{"shows Weather, then shows Radio, then shows Calendar", []routines.Step{st("screen_show", "app", "weather"), st("screen_show", "app", "web-radio"), st("screen_show", "app", "calendar")}},
		{"Cabin: warm 2 level driver", []routines.Step{st("seat_warm", "seat", "driver", "level", 2.0)}}, // no thing, no unit: as it is
		{"Agenda: what is coming, then Climate: driver warmer", []routines.Step{st(agendaToolName), st("hvac_warmer", "zone", "driver")}},
	} {
		if got := r.words(routines.Def{Steps: c.steps}); got != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
}
