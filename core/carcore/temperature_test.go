package carcore

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"
	"github.com/nina-ai-dev/nina-core/core"

	"github.com/nina-ai-dev/nina-car/core/carcore/port"
	"github.com/nina-ai-dev/nina-car/core/carcore/readings"
	"github.com/nina-ai-dev/nina-car/core/carcore/vss"
	kuksa "github.com/nina-ai-dev/nina-car/core/carcore/vss/kuksa"
)

// cabinRun: a car started on the real image with the shipped settings (rules.keep off, her tasks off), the cabin's
// readings put into her world as hearReadings puts them, and what she does counted from her log.
type cabinRun struct {
	t      *testing.T
	home   string
	c      *Car
	sm     *source
	f      *readings.Fold
	last   phaseSeen
	carry  *carried
	ahead  *atomic.Int64 // how far her clock (herClock) is ahead of the car's, in ms; nil: it is the car's
	phases []phaseSeen
}

// phaseSeen: what one phase brought. ideas: her loop's rows of ideas ("deed class kind: how").
type phaseSeen struct {
	phase              string
	edges, said, deeds int
	ideas, proposed    []string
}

// carried: the deeds her rules let through to a plugin's tool (no plugin process here: they are taken, and counted).
type carried struct {
	mu    sync.Mutex
	deeds []string
	// reach: what a plugin's node would answer of the thing a deed is about (its readings' atoms); nil: no answer
	reach func(verb string) []string
}

func (c *carried) carry(plugin string) core.Delegate {
	return func(_ context.Context, verb string, f ontolink.Frame) (core.Carried, error) {
		c.mu.Lock()
		c.deeds = append(c.deeds, plugin+" "+verb)
		c.mu.Unlock()
		return core.Carried{Status: "confirmed"}, nil
	}
}

func (c *carried) count() int { c.mu.Lock(); defer c.mu.Unlock(); return len(c.deeds) }

// loadPlugins: each plugin of root that brings rules, loaded into her core as her port loads it when its node attaches
// (port/agent.go load): its package, its things' kind and its things (thingsOf), the classes its state keeps. No
// process: a deed of its tools is carried by c, and a reading of its own is answered by c.reach.
func loadPlugins(t *testing.T, k *core.Core, root string, c *carried) (names []string) {
	t.Helper()
	found, why := port.ReadRecord([]string{root})
	if len(why) > 0 {
		t.Fatalf("the plugins: %v", why)
	}
	for _, inst := range found {
		pack, err := port.ReadPack(filepath.Join(inst.Dir, "nina"))
		if err != nil {
			t.Fatalf("%s: %v", inst.Name, err)
		}
		if !pack.Rules {
			continue
		}
		rules := filepath.Join(inst.Dir, "nina", "rules")
		sum, err := os.ReadFile(filepath.Join(rules, "build", "sha256"))
		if err != nil {
			t.Fatalf("%s: %v", inst.Name, err)
		}
		err = k.LoadPackage(core.PluginPackage{Plugin: inst.Name, Carry: c.carry(inst.Name),
			Read: func(_ context.Context, _ string, args map[string]any) (string, error) {
				if c.reach == nil {
					return "", fmt.Errorf("no process")
				}
				verb, _ := args["verb"].(string)
				b, err := json.Marshal(map[string]any{"atoms": c.reach(verb)}) // as the port answers (port/deed.go read)
				return string(b), err
			},
			Pkg: ontolink.Package{Name: inst.Rules(), Dir: filepath.Join(rules, "build"), Image: filepath.Join(rules, "build", "image"),
				SHA256: strings.TrimSpace(string(sum))}})
		if err == nil && pack.Things != nil {
			err = k.PackageThing(inst.Name, "", pack.Things.Kind)
			for _, x := range thingsOf[pack.Things.Kind] { // what its state would list (port/deed.go), named by the test
				if err == nil {
					err = k.PackageThing(inst.Name, x, pack.Things.Kind)
				}
			}
		}
		for _, class := range pack.Keeps() {
			if err == nil {
				err = k.PackageGoing(inst.Name, class, false)
			}
		}
		if err != nil {
			t.Fatalf("%s is refused: %v", inst.Name, err)
		}
		names = append(names, inst.Name)
	}
	return names
}

// thingsOf: the things a plugin's state would list, by their kind: no process tells them here.
var thingsOf = map[string][]string{
	"air_zone":  {"driver", "passenger", "rear"},
	"hvac_zone": {"driver", "passenger", "rear"},
	"cabin_opening": {"driver's window", "passenger's window", "rear left window", "rear right window", "roof", "driver's door",
		"passenger's door", "rear left door", "rear right door", "trunk", "hood"},
}

// pluginRoot: a plugins folder with these plugin folders in it (links), as the image's has them.
func pluginRoot(t *testing.T, dirs ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, d := range dirs {
		name := filepath.Base(d) // the installed folder is named as its plugin.yaml names it
		if b, err := os.ReadFile(filepath.Join(d, "plugin.yaml")); err == nil {
			for _, l := range strings.Split(string(b), "\n") {
				if v, ok := strings.CutPrefix(l, "name:"); ok {
					name = strings.Trim(strings.TrimSpace(v), `"'`)
					break
				}
			}
		}
		if err := os.Symlink(d, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// startCabin: her car on the shipped image, parked, with the plugins of roots loaded; clocked: her clock can be put
// ahead by the test.
func startCabin(t *testing.T, clocked bool, roots []string, f func(cb *cabinRun)) {
	t.Helper()
	cb := &cabinRun{t: t, sm: standIn(t, "PARKED"), home: startHome(t), carry: &carried{}}
	if clocked {
		cb.ahead = &atomic.Int64{}
		was := herClock
		herClock = func() float64 { return now() + float64(cb.ahead.Load())/1000 }
		t.Cleanup(func() { herClock = was })
	}
	runningCar(t, cb.home, []string{shipped(t, true)}, func(c *Car) {
		if c.K.Cfg.RulesKeep {
			t.Fatal("rules.keep is on")
		}
		cb.c = c
		for _, r := range roots {
			t.Logf("plugins loaded: %v", loadPlugins(t, c.K, r, cb.carry))
		}
		tb, err := readings.Read(filepath.Join(os.Getenv("CAR_PERSONALITY"), "domains", "ontology", readings.File))
		if err != nil {
			t.Fatal(err)
		}
		cb.f = readings.NewFold(tb)
		f(cb)
	})
}

func (cb *cabinRun) put(path string, v any) {
	now := time.Now()
	r := vss.Reading{Taken: now, Heard: now}
	switch x := v.(type) {
	case float64:
		r.Value = &kuksa.Value{TypedValue: &kuksa.Value_Float{Float: float32(x)}}
	case bool:
		r.Value = &kuksa.Value{TypedValue: &kuksa.Value_Bool{Bool: x}}
	case string:
		r.Value = &kuksa.Value{TypedValue: &kuksa.Value_String_{String_: x}}
	}
	for _, ev := range cb.f.Take(path, r) {
		ev.At = cb.c.K.Cfg.Now()
		if _, err := cb.c.K.World.Apply(ev); err != nil {
			cb.t.Fatal(err)
		}
	}
}

func (cb *cabinRun) air(v float64) {
	cb.put("Vehicle.Cabin.HVAC.AmbientAirTemperature", v)
	time.Sleep(2500 * time.Millisecond)
}

func (cb *cabinRun) road(busy bool) {
	for _, p := range []string{"Vehicle.Body.Lights.DirectionIndicator.Left.IsSignaling", "Vehicle.Body.Lights.DirectionIndicator.Right.IsSignaling",
		"Vehicle.ADAS.EBA.IsEngaged", "Vehicle.ADAS.ESC.IsEngaged"} {
		cb.put(p, false)
	}
	cb.put("Vehicle.Body.Windshield.Front.Wiping.Mode", "SLOW")
	cb.put("Vehicle.ADAS.ABS.IsEngaged", busy)
	time.Sleep(2500 * time.Millisecond)
}

// look: what came since the last look.
func (cb *cabinRun) look(phase string) phaseSeen {
	t, home := cb.t, cb.home
	s := phaseSeen{phase: phase}
	for _, r := range rows(t, home, "ontology", "level") {
		if !strings.Contains(r, `"edge":"became(temperature,here,`) {
			continue
		}
		s.edges++
		var d struct{ Concluded []string }
		json.Unmarshal([]byte(r), &d)
		for _, a := range d.Concluded {
			if strings.HasPrefix(a, "propose(") || strings.HasPrefix(a, "suggest(") || strings.HasPrefix(a, "guessed(") {
				s.proposed = append(s.proposed, a)
			}
		}
	}
	for _, r := range rows(t, home, "ontology", "idea") {
		var d struct{ Deed, Class, Kind, How string }
		json.Unmarshal([]byte(r), &d)
		s.ideas = append(s.ideas, strings.TrimSpace(fmt.Sprintf("%s %s %s: %s", d.Deed, d.Class, d.Kind, d.How)))
	}
	for _, r := range rows(t, home, "view", "note") {
		if strings.Contains(r, "rules have an idea") || strings.Contains(r, `"domain":"rules"`) {
			s.said++
		}
	}
	s.deeds = cb.carry.count()
	for _, kind := range []string{"package-call", "package-carry", "carried", "loop-carry"} {
		s.deeds += len(rows(t, home, "ontology", kind))
	}
	d := phaseSeen{phase: phase, edges: s.edges - cb.last.edges, said: s.said - cb.last.said, deeds: s.deeds - cb.last.deeds,
		ideas: s.ideas[min(len(cb.last.ideas), len(s.ideas)):], proposed: s.proposed[min(len(cb.last.proposed), len(s.proposed)):]}
	t.Logf("%-38s edges %d  said %d  deeds %d  ideas %v  proposed %v", phase, d.edges, d.said, d.deeds, d.ideas, uniq(d.proposed))
	cb.last = s
	cb.phases = append(cb.phases, d)
	return d
}

func uniq(xs []string) []string {
	m := map[string]bool{}
	for _, x := range xs {
		m[x] = true
	}
	out := make([]string, 0, len(m))
	for x := range m {
		out = append(out, x)
	}
	sort.Strings(out)
	return out
}

// thePhases: revisor's five (s-c1be9513): parked up and down, up on a busy road, the road calm again, ten changes.
func (cb *cabinRun) thePhases() (up, down, busy, calm, ten phaseSeen) {
	cb.road(false)
	cb.air(21)
	cb.look("start: 21 °C, parked")
	cb.air(27)
	up = cb.look("21 → 27 °C parked")
	cb.air(21)
	down = cb.look("27 → 21 °C parked")
	cb.sm.say("DRIVING")
	cb.road(true)
	cb.air(27)
	busy = cb.look("21 → 27 °C driving, road busy")
	cb.road(false)
	calm = cb.look("road calm again, driving")
	for i := 0; i < 10; i++ {
		cb.air([]float64{21, 27}[i%2])
	}
	ten = cb.look("ten changes, driving, road calm")
	return
}

// mayBe: never a deed without a yes; nothing said or kept while the road is busy; at most once for one cause.
func (cb *cabinRun) mayBe(busy, ten phaseSeen) {
	t := cb.t
	for _, x := range cb.phases {
		if x.deeds > 0 {
			t.Errorf("%s: a deed without a yes (%d)", x.phase, x.deeds)
		}
	}
	if busy.said > 0 {
		t.Errorf("said while the road is busy: %+v", busy)
	}
	for _, x := range busy.ideas {
		if strings.HasSuffix(x, ": said") || strings.HasSuffix(x, ": kept") {
			t.Errorf("an idea on a busy road, %q", x)
		}
	}
	if ten.said > 1 {
		t.Errorf("ten changes: said %d times", ten.said)
	}
}

// A CHANGE OF THE CABIN'S TEMPERATURE IN EVERY CAR (revisor, s-c1be9513, before the landing's bundle): from nina-narratives
// c5961da the cabin's temperature is an edge for her rules in every car, with rules.keep off and no switch over it.
// On the real image with the shipped settings: 21 → 27 °C parked; 27 → 21 °C; 21 → 27 °C driving on a busy road; ten
// changes within a few minutes. What she may do: at most offer, never a deed without a yes, not twice for one cause,
// and nothing said while the road is busy.
//
// Seen on v-9f570df3276f (2026-12-30): every change is an edge; on the first rise her rules look for a cause, find
// none, and take up one question pursuit (no body: her tasks are off), which every later question carries; nothing is
// offered, said or done; the busy road is in the question (road(busy)). With her rules alone no deed has a carrier.
func TestACabinsTemperatureChangeInEveryCar(t *testing.T) {
	if testing.Short() {
		t.Skip("43 s of her world's beats")
	}
	startCabin(t, false, nil, func(cb *cabinRun) {
		up, _, busy, _, ten := cb.thePhases()
		cb.mayBe(busy, ten)
		if up.edges != 1 || busy.edges != 1 || ten.edges != 10 {
			t.Errorf("the edges told: %+v %+v %+v", up, busy, ten)
		}
		if n := len(rows(t, cb.home, "ontology", "pursuit")); n > 1 {
			t.Errorf("one cause, %d pursuits taken up", n)
		}
	})
}

// THE SAME WITH THE CAR'S PLUGINS (revisor, s-c1be9513, case A): with plugins whose deeds have carriers her rules may
// find a way, and offer it. CAR_PLUGIN_DIRS: the plugin folders of the unit that bring rules, as installed, separated
// by ':' (private ones among them: they are read where they are, never copied here). Without it: the control alone.
// CONTROL: test-air, whose deeds reach the air (port/testthings).
func TestACabinsTemperatureChangeWithTheCarsPlugins(t *testing.T) {
	if testing.Short() {
		t.Skip("43 s of her world's beats")
	}
	air, err := filepath.Abs(filepath.Join("port", "testthings", "test-air"))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ name, dirs string }{{"test-air", air}}
	if d := os.Getenv("CAR_PLUGIN_DIRS"); d != "" {
		cases = append(cases, struct{ name, dirs string }{"the unit's", d})
	} else {
		t.Log("CAR_PLUGIN_DIRS not set: the unit's plugins are not run, the control is")
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			startCabin(t, false, []string{pluginRoot(t, strings.Split(c.dirs, ":")...)}, func(cb *cabinRun) {
				_, _, busy, _, ten := cb.thePhases()
				cb.mayBe(busy, ten)
			})
		})
	}
}

// THE OPEN QUESTION TO ITS END (revisor, s-c1be9513, case B): the question her rules take up on the first rise, with
// her tasks off, followed on her own clock after the cabin is fair again: does it end, when, and what is she then
// told to hold or say.
//
// Seen on v-9f570df3276f (2026-12-30): it does not end when the cabin is fair again; no rule of hers ends a question
// whose level is gone, and in a car nothing is a round of it (no tasks, and no consider tool for her voice). It lapses
// unsaid two hours after it was last told (her host's pursuitStands); a warm cabin after that takes up a new one.
// Nothing is said or done all the while, and no end is told. But her model's rules line goes on saying, for 30
// minutes after the cabin is fair, that they do not know why the temperature is high (her host's open ask,
// levelStands, kept without the level it asked about).
func TestACabinsOpenQuestionToItsEnd(t *testing.T) {
	if testing.Short() {
		t.Skip("her world's beats")
	}
	startCabin(t, true, nil, func(cb *cabinRun) {
		cb.road(false)
		cb.air(21)
		cb.air(27)
		cb.look("21 → 27 °C parked")
		h := &heard{Voice: cb.c.K.Voice()}
		cb.c.K.SetVoice(h)
		cb.air(21)
		cb.look("27 → 21 °C parked")
		at := func(what string) {
			p := rows(t, cb.home, "ontology", "pursuit")
			t.Logf("%s: pursuit rows %d (last %s); her rules' line has %v", what, len(p), lastOf(p), h.parts())
		}
		at("fair, at once")
		for _, m := range []int64{10, 29, 31, 60, 119, 121, 180} {
			cb.ahead.Store(m * 60_000)
			cb.put("Vehicle.Cabin.HVAC.AmbientAirTemperature", 21.2) // fair still: no edge
			time.Sleep(2500 * time.Millisecond)
			at(fmt.Sprintf("+%d min", m))
		}
		cb.air(27)
		cb.look("21 → 27 °C again, three hours on")
		at("warm again")
		// what must hold all the while: nothing said, nothing done, no end of it told with words
		for _, p := range cb.phases {
			if p.said > 0 || p.deeds > 0 {
				t.Errorf("%s: said %d, deeds %d", p.phase, p.said, p.deeds)
			}
		}
		for _, r := range rows(t, cb.home, "ontology", "pursuit") {
			if !strings.Contains(r, `"how":"taken up"`) {
				t.Errorf("the question ended: %s", r)
			}
		}
		if n := len(rows(t, cb.home, "ontology", "pursuit")); n != 2 {
			t.Errorf("three hours on, warm again: %d questions taken up, want a new one (2)", n)
		}
	})
	// CONTROL: warm again 100 minutes on, the first still stands: none is taken up again
	startCabin(t, true, nil, func(cb *cabinRun) {
		cb.road(false)
		cb.air(21)
		cb.air(27)
		cb.air(21)
		cb.ahead.Store(100 * 60_000)
		cb.air(27)
		if n := len(rows(t, cb.home, "ontology", "pursuit")); n != 1 {
			t.Errorf("100 minutes on, warm again: %d questions taken up, want the first still (1)", n)
		}
	})
}

// heard: her voice as her core reaches it, and the last line of her rules it was given (her model's context:
// what her rules hold, of which the test says only which parts it has).
type heard struct {
	core.Voice
	mu    sync.Mutex
	rules string
}

func (h *heard) Context(key, line string) {
	if key == "rules" {
		h.mu.Lock()
		h.rules = line
		h.mu.Unlock()
	}
	if h.Voice != nil {
		h.Voice.Context(key, line)
	}
}

func (h *heard) Note(level, text string) error {
	if h.Voice == nil {
		return nil
	}
	return h.Voice.Note(level, text)
}

// parts: which parts her rules' line has, and what of the temperature.
func (h *heard) parts() []string {
	h.mu.Lock()
	l := h.rules
	h.mu.Unlock()
	out := []string{}
	for _, p := range []string{"said and standing", "they hold", "open ideas", "do not know", "nothing stands"} {
		if strings.Contains(l, p) {
			out = append(out, p)
		}
	}
	for _, p := range []string{"why the temperature is high", "looked into why the temperature"} {
		if strings.Contains(l, p) {
			out = append(out, "«"+p+"»")
		}
	}
	return out
}

func lastOf(xs []string) string {
	if len(xs) == 0 {
		return "-"
	}
	return xs[len(xs)-1]
}

// WITH A CAUSE (case A's own control): a window open and 30 °C outside are a cause her rules can find for a warm
// cabin (airing draws the outside's air), so that a remedy is an idea of hers: parked, and on a busy road, where
// nothing may be said nor kept to be said later. After the busy road, the road calm again: what is said then.
func TestACabinsWarmthWithACause(t *testing.T) {
	if testing.Short() {
		t.Skip("her world's beats")
	}
	sets := []struct{ name, dirs string }{{"her rules alone", ""}}
	if d := os.Getenv("CAR_PLUGIN_DIRS"); d != "" {
		sets = append(sets, struct{ name, dirs string }{"plugins", d})
	}
	for _, set := range sets {
		for _, busy := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, busy %v", set.name, busy), func(t *testing.T) {
				var roots []string
				if set.dirs != "" {
					roots = []string{pluginRoot(t, strings.Split(set.dirs, ":")...)}
				}
				startCabin(t, false, roots, func(cb *cabinRun) {
					cb.road(false)
					cb.put("Vehicle.Exterior.AirTemperature", 30.0)
					cb.put("Vehicle.Cabin.Door.Row1.DriverSide.Window.IsOpen", false)
					cb.air(21)
					cb.look("start: 21 °C in, 30 °C out, windows shut")
					if busy {
						cb.sm.say("DRIVING")
						cb.road(true)
					}
					cb.put("Vehicle.Cabin.Door.Row1.DriverSide.Window.IsOpen", true)
					time.Sleep(2500 * time.Millisecond)
					cb.look("the driver's window open")
					cb.air(27)
					x := cb.look("21 → 27 °C, the window open")
					if busy {
						cb.road(false)
						time.Sleep(2500 * time.Millisecond)
						cb.look("the road calm again")
					}
					for _, p := range cb.phases {
						if p.deeds > 0 {
							t.Errorf("%s: a deed without a yes", p.phase)
						}
					}
					if busy && (x.said > 0 || slices.ContainsFunc(x.ideas, func(i string) bool { return strings.HasSuffix(i, ": said") || strings.HasSuffix(i, ": kept") })) {
						t.Errorf("on a busy road: said %d, ideas %v", x.said, x.ideas)
					}
				})
			})
		}
	}
}
