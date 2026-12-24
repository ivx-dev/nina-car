package port

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"
	"github.com/nina-ai-dev/nina-core/core"
	nlog "github.com/nina-ai-dev/nina-core/log"
)

// A plugin with things: testthings/test-air, three zones of air with two settings each (README there). Which thing a
// deed is about: revisor's finding 5, ruled on s-9421bfa0 (steps/step5-zone.md, step5-zone-revisor.md).
const airRoot = "testthings"

// airNode answers the stand-in's calls. A setting asked for becomes `after` (ASKED: it waits for the car).
type airNode struct {
	mu    sync.Mutex
	zones []string
	set   map[string]string // zone: its set_phase
	fan   map[string]string
	power map[string]string
	prob  map[string]string
	after string
	calls []string
}

func newAir() *airNode {
	return &airNode{zones: []string{"driver", "passenger", "rear"}, set: map[string]string{}, fan: map[string]string{},
		power: map[string]string{"driver": "AIR_ON", "passenger": "AIR_ON", "rear": "AIR_OFF"}, prob: map[string]string{}, after: "AIR_ASKED"}
}

func (n *airNode) put(in map[string]string, zone, phase string) {
	n.mu.Lock()
	in[zone] = phase
	n.mu.Unlock()
}

func (n *airNode) made(prefix string) (c int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, x := range n.calls {
		if strings.HasPrefix(x, prefix) {
			c++
		}
	}
	return c
}

func (n *airNode) ask(_ context.Context, req, rep proto.Message) error {
	q := req.ProtoReflect()
	name := string(q.Descriptor().Name())
	zone := ""
	if f := q.Descriptor().Fields().ByName("zone"); f != nil {
		zone = q.Get(f).String()
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.calls = append(n.calls, name+" "+zone)
	m := rep.(*dynamicpb.Message)
	state := protoreflect.Message(m)
	switch name {
	case "AirSet":
		n.set[zone] = n.after
	case "AirFan":
		n.fan[zone] = n.after
	case "AirOff":
		n.power[zone] = "AIR_OFF"
	}
	if name != "AirNow" {
		r := m.Descriptor().Fields().ByName("reason")
		m.Set(r, valueOf(enumValue(r.Enum(), "PLUGIN_OK")))
		state = m.Mutable(m.Descriptor().Fields().ByName("state")).Message()
	}
	d := state.Descriptor().Fields().ByName("zones")
	l := state.Mutable(d).List()
	for _, z := range n.zones {
		el := l.NewElement().Message()
		fs := el.Descriptor().Fields()
		el.Set(fs.ByName("name"), protoreflect.ValueOfString(z))
		for f, v := range map[string]string{"set_phase": n.set[z], "fan_phase": n.fan[z], "power": n.power[z], "problem": n.prob[z]} {
			if v != "" {
				el.Set(fs.ByName(protoName(f)), valueOf(enumValue(fs.ByName(protoName(f)).Enum(), v)))
			}
		}
		l.Append(protoreflect.ValueOfMessage(el))
	}
	return nil
}

func airLife(t *testing.T, n *airNode) (*life, *herSide) {
	t.Helper()
	l, h, why := lifeWith(t, n.ask, &core.Seats{Roles: map[string]string{"": core.Owner}}, airRoot)
	if l == nil {
		t.Fatalf("the stand-in with things is not taken: %s", why)
	}
	return l, h
}

// freeAir: the stand-in with things, and beside it a judge that lets every deed on one of its things go on (the
// warden, answering "its own" for each). Its class is heating, which the car's rules say is judged before her
// director: with no judge loaded her host does none of its deeds (part (d) of the bar; TestWithNoJudgeTheAirIsShut),
// so what these tests are about, the port's handling of things, is behind a judge as it is in a car.
func freeAir(t *testing.T, n *airNode) (*life, *herSide) {
	t.Helper()
	l, h := airLife(t, n)
	w := &wardenSide{say: func(map[string]any) string { return `{"atoms":["own_thing"]}` }}
	loadWarden(t, l, w)
	return l, h
}

// laters: how her deeds that were only sent ended, in order: "status text".
func (h *herSide) laters() (out []string) {
	h.log.Read(context.Background(), 0, func(e nlog.Event) error {
		var d struct{ Status, Text string }
		if e.Kind == "package-carry-later" && json.Unmarshal(e.Data, &d) == nil {
			out = append(out, d.Status+" "+d.Text)
		}
		return nil
	}, "ontology")
	return out
}

func (h *herSide) ended(t *testing.T, n int, within time.Duration) []string {
	t.Helper()
	var got []string
	for end := time.Now().Add(within); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if got = h.laters(); len(got) >= n {
			break
		}
	}
	time.Sleep(60 * time.Millisecond) // and no more is on its way
	if got = h.laters(); len(got) != n {
		t.Fatalf("%d of her sent deeds ended, want %d: %q", len(got), n, got)
	}
	return got
}

func air(l *life, tool, zone string, more map[string]any) (string, string) {
	args := map[string]any{}
	if zone != "" {
		args["zone"] = zone
	}
	for k, v := range more {
		args[k] = v
	}
	return l.a.Call(context.Background(), tool, args)
}

// Deeds on two things stand side by side, each settled against its own thing's part of the state. CONTROL of the
// test: with one open deed for the plugin the first ended as not known when the second was sent.
func TestDeedsOnTwoThingsStandSideBySide(t *testing.T) {
	n := newAir()
	l, h := freeAir(t, n)
	for _, zone := range []string{"rear", "driver"} {
		if st, text := air(l, "air_set", zone, map[string]any{"celsius": 22}); st != "sent" {
			t.Fatalf("%s: %s %q", zone, st, text)
		}
	}
	if got := h.ended(t, 0, 200*time.Millisecond); len(got) != 0 {
		t.Fatalf("ended with both only asked: %q", got)
	}
	n.put(n.set, "driver", "AIR_CONFIRMED") // the car reports the driver's; the rear's is still asked
	l.look()
	got := h.ended(t, 1, 2*time.Second)
	if !strings.HasPrefix(got[0], "confirmed ") || !strings.Contains(got[0], `"name":"driver"`) {
		t.Errorf("the driver's, confirmed by the driver's part of the state: %q", got)
	}
	n.put(n.set, "rear", "AIR_REFUSED")
	n.put(n.prob, "rear", "AIR_READ_ONLY")
	l.look()
	got = h.ended(t, 2, 2*time.Second)
	if !strings.HasPrefix(got[1], "failed ") || !strings.Contains(got[1], `"name":"rear"`) {
		t.Errorf("the rear's, failed by the rear's part: %q", got)
	}
	if a := h.aloud(); !strings.Contains(a, "AIR_READ_ONLY") || strings.Contains(a, "driver") {
		t.Errorf("what she is told to say is the rear's problem, and the rear's part alone: %q", a)
	}
	if n.made("AirSet") != 2 {
		t.Errorf("AirSet called %d times", n.made("AirSet"))
	}
}

// Two settings of one thing stand side by side too; a newer deed on the same setting of the same thing takes the
// older one's place, which ends as not known, never as failed.
func TestTheSameSettingOfTheSameThingIsDisplaced(t *testing.T) {
	n := newAir()
	l, h := freeAir(t, n)
	if st, text := air(l, "air_set", "rear", map[string]any{"celsius": 22}); st != "sent" {
		t.Fatal(st, text)
	}
	if st, text := air(l, "air_fan", "rear", map[string]any{"percent": 40}); st != "sent" {
		t.Fatal(st, text)
	}
	if got := h.ended(t, 0, 200*time.Millisecond); len(got) != 0 {
		t.Fatalf("the temperature and the fan of one zone: one ended the other: %q", got)
	}
	if st, text := air(l, "air_set", "rear", map[string]any{"celsius": 23}); st != "sent" { // the same setting again
		t.Fatal(st, text)
	}
	got := h.ended(t, 1, 2*time.Second)
	if !strings.HasPrefix(got[0], "unknown") || strings.Contains(got[0], "failed") {
		t.Errorf("the older deed on the rear's temperature: %q, want not known", got)
	}
	n.put(n.fan, "rear", "AIR_CONFIRMED")
	l.look()
	if got = h.ended(t, 2, 2*time.Second); !strings.HasPrefix(got[1], "confirmed ") {
		t.Errorf("CONTROL: the fan's deed was still open, and is confirmed: %q", got)
	}
}

// The third list: a state in which whether it happened cannot be seen (the car did not report it; a hand took the
// dial) ends the deed as not known, at once, and she is told to say that; it is neither failed nor left to run out.
func TestAStateThatCannotBeSeenEndsADeedAsNotKnown(t *testing.T) {
	n := newAir()
	l, h := freeAir(t, n)
	if st, text := air(l, "air_set", "rear", map[string]any{"celsius": 22}); st != "sent" {
		t.Fatal(st, text)
	}
	n.put(n.set, "rear", "AIR_NOT_SEEN")
	l.look()
	began := time.Now()
	got := h.ended(t, 1, 2*time.Second)
	if !strings.HasPrefix(got[0], "unknown whether it came about cannot be seen") || !strings.Contains(got[0], `"name":"rear"`) {
		t.Errorf("%q", got)
	}
	if time.Since(began) > 2*time.Second {
		t.Errorf("it waited for its time to run out (%v)", time.Since(began))
	}
	if a := h.aloud(); !strings.Contains(a, "whether it happened is not known") || strings.Contains(a, "did not come about") {
		t.Errorf("what she is told to say: %q", a)
	}
}

// A thing the plugin does not have, or none said: nothing is called; she is given the things it has, and told not
// to choose one. One it does not have is refused before anybody is asked. With none said, a deed of a judged class
// (the stand-in's is one, in a car) is put to its judge first, who may name the thing; named by nobody, the call
// refuses it with the same words, as a deed that did not work. The refusal at once for a class nobody judges:
// TestWithNoThingSaidADeedOfAClassNobodyJudgesIsRefusedAtOnce.
func TestAThingThePluginDoesNotHave(t *testing.T) {
	n := newAir()
	l, _ := freeAir(t, n)
	for _, c := range []struct{ zone, status, want string }{
		{"kitchen", "refused", `has no "kitchen". It has: driver, passenger, rear.`},
		{"", "failed", `which of Test Air's it is about, and none was said. It has: driver, passenger, rear.`},
	} {
		st, text := air(l, "air_set", c.zone, map[string]any{"celsius": 22})
		if st != c.status || !strings.Contains(text, c.want) || !strings.Contains(text, "do not choose one") {
			t.Errorf("zone %q: %s %q", c.zone, st, text)
		}
	}
	if n.made("AirSet") != 0 {
		t.Errorf("AirSet called %d times for a thing it does not have", n.made("AirSet"))
	}
	if st, text := air(l, "air_set", "rear", map[string]any{"celsius": 22}); st != "sent" || n.made("AirSet rear") != 1 {
		t.Errorf("CONTROL, a thing it has: %s %q, %d calls", st, text, n.made("AirSet rear"))
	}
}

// unjudgedAir: the stand-in with things as a copy whose things are of a class nobody judges (music, where the
// stand-in's own is heating): the one row of its built rules that says the class, and the sum of what was built.
func unjudgedAir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if out, err := exec.Command("cp", "-r", filepath.Join(airRoot, "test-air"), root).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	build := filepath.Join(root, "test-air", "nina", "rules", "build")
	rows, err := os.ReadFile(filepath.Join(build, "port.rows"))
	const was, now = "h *air_zone heating\n", "h *air_zone music\n"
	if err != nil || strings.Count(string(rows), was) != 1 {
		t.Fatalf("the stand-in's rows do not say its class once (%v)", err)
	}
	if err := os.WriteFile(filepath.Join(build, "port.rows"), []byte(strings.Replace(string(rows), was, now, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	sum, err := ontolink.Digest(ontolink.Package{Name: "test_air", Dir: build, Image: filepath.Join(build, "image")})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(build, "sha256"), []byte(sum+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// A plugin with things of a class that nobody judges (music), in a car with no judge loaded: the bar shuts the
// classes her rules name and no other, so its deed on a thing goes on; and with no thing said the deed is refused at
// once, before anybody is asked and before the call ("refused", where a judged class is put to its judge and
// refused at the call as "failed": TestAThingThePluginDoesNotHave), with the things it has and "do not choose one".
func TestWithNoThingSaidADeedOfAClassNobodyJudgesIsRefusedAtOnce(t *testing.T) {
	n := newAir()
	l, h, why := lifeWith(t, n.ask, &core.Seats{Roles: map[string]string{"": core.Owner}}, unjudgedAir(t))
	if l == nil {
		t.Fatalf("the stand-in of a class nobody judges is not taken: %s", why)
	}
	st, text := air(l, "air_set", "", map[string]any{"celsius": 22})
	if st != "refused" || !strings.Contains(text, `which of Test Air's it is about, and none was said. It has: driver, passenger, rear.`) || !strings.Contains(text, "do not choose one") {
		t.Errorf("no thing said: %s %q", st, text)
	}
	if n.made("AirSet") != 0 {
		t.Errorf("AirSet called %d times with no thing said", n.made("AirSet"))
	}
	h.log.Read(context.Background(), 0, func(e nlog.Event) error {
		if e.Kind == "package-judged" {
			t.Errorf("a class nobody judges was put to a judge: %s", e.Data)
		}
		return nil
	}, "ontology")
	if st, text := air(l, "air_set", "rear", map[string]any{"celsius": 22}); st != "sent" || n.made("AirSet rear") != 1 {
		t.Errorf("CONTROL, a thing it has, no judge loaded: %s %q, %d calls", st, text, n.made("AirSet rear"))
	}
}

// Its rules read the thing the deed is about: the rear is off and the driver's is on, so "off" for the rear is refused
// by its rules and not called, and for the driver's it is done.
func TestItsRulesReadTheThingTheDeedIsAbout(t *testing.T) {
	n := newAir()
	l, _ := freeAir(t, n)
	if st, text := air(l, "air_off", "rear", nil); st != "refused" || n.made("AirOff") != 0 {
		t.Errorf("off for the rear, which is off: %s %q, %d calls", st, text, n.made("AirOff"))
	}
	if st, text := air(l, "air_off", "driver", nil); st != "done" || n.made("AirOff driver") != 1 {
		t.Errorf("CONTROL, off for the driver's, which is on: %s %q, %d calls", st, text, n.made("AirOff driver"))
	}
}

// What a pack with things must say, and what is refused when it is read.
func TestAPackWithThings(t *testing.T) {
	dir := filepath.Join(airRoot, "test-air")
	p, err := ReadPack(filepath.Join(dir, "nina"))
	if err != nil {
		t.Fatal(err)
	}
	if p.Things == nil || p.Things.Field.Name() != "zones" || p.Things.Key.Name() != "name" || p.Things.Kind != "air_zone" || p.byName["air_set"].Thing == nil ||
		p.byName["air_now"].Thing != nil || p.byName["air_set"].Sent.Unknown == nil {
		t.Fatalf("things %+v, air_set's thing %v", p.Things, p.byName["air_set"].Thing)
	}
	with := func(root, plugin, file, old, new string) error {
		d := filepath.Join(t.TempDir(), plugin)
		if out, err := exec.Command("cp", "-r", filepath.Join(root, plugin), d).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
		b, err := os.ReadFile(filepath.Join(d, file))
		if err != nil || !strings.Contains(string(b), old) {
			t.Fatalf("%s has no %q (%v)", file, old, err)
		}
		if err := os.WriteFile(filepath.Join(d, file), []byte(strings.Replace(string(b), old, new, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err = ReadPack(filepath.Join(d, "nina"))
		return err
	}
	const off = "    description: Turn the air of one zone off.\n    thing: zone\n"
	for _, c := range []struct{ name, file, old, new, want string }{
		{"a deed that names no thing", "nina/tools.yaml", off, "    description: Turn the air of one zone off.\n",
			"air_off: the plugin has things, and this deed does not say which of them it is about"},
		{"thing: on what only reads", "nina/tools.yaml", "    description: What the air of each zone is set to, and what became of the last request on it.\n",
			"    description: What the air of each zone is.\n    thing: zone\n", "air_now: it only reads: thing: is for a deed"},
		{"a field its request does not have", "nina/tools.yaml", off, "    description: Turn the air of one zone off.\n    thing: place\n",
			`air_off: thing: its request has no field "place"`},
		{"a field of another type", "nina/tools.yaml", "    description: Set the temperature of one zone, in degrees Celsius.\n    thing: zone\n",
			"    description: Set the temperature of one zone, in degrees Celsius.\n    thing: celsius\n", "air_set: thing: its request's celsius is not of the type and bound of the things' key name"},
		{"another bound than the key's", "nina/bounds.options", "system_test_air.AirOff.zone   max_size:16", "system_test_air.AirOff.zone   max_size:24",
			"air_off: thing: its request's zone is not of the type and bound of the things' key name"},
		{"things: no such field", "nina/tools.yaml", "things: {field: zones, key: name, kind: air_zone}", "things: {field: rooms, key: name, kind: air_zone}", `things: the state has no repeated message field "rooms"`},
		{"things: a key that is a number", "nina/tools.yaml", "things: {field: zones, key: name, kind: air_zone}", "things: {field: zones, key: set_celsius, kind: air_zone}",
			`things: AirZone has no field "set_celsius" that is one string or one enum`},
		{"things: no kind", "nina/tools.yaml", "things: {field: zones, key: name, kind: air_zone}", "things: {field: zones, key: name}",
			`things: kind: "" is no name of a type; say what each of them is by a type of the plugin's port.llp`},
		{"sent names a field the thing does not have", "nina/tools.yaml", "ok: {fan_phase: [AirPhase_AIR_CONFIRMED]}", "ok: {phase: [AirPhase_AIR_CONFIRMED]}",
			`air_fan: sent.ok: a thing (AirZone) has no enum field "phase"`},
		{"the third list with a value it does not have", "nina/tools.yaml", "unknown: {fan_phase: [AirPhase_AIR_NOT_SEEN]}", "unknown: {fan_phase: [AirPhase_AIR_LOST]}",
			`air_fan: sent.unknown: fan_phase has no value "AirPhase_AIR_LOST"`},
		{"a reading of a field the thing does not have", "nina/readings.yaml", "field: power", "field: stamp", `AIR_OFF: no such deed, or a thing (AirZone) has no enum field "stamp"`},
	} {
		if err := with(airRoot, "test-air", c.file, c.old, c.new); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	// a plugin that is one thing has no thing: to say
	if err := with("testdata", "web-radio", "nina/tools.yaml", "    description: Stop the radio.\n", "    description: Stop the radio.\n    thing: station\n"); err == nil ||
		!strings.Contains(err.Error(), "radio_stop: thing: station, and the plugin has no things") {
		t.Errorf("thing: in a plugin without things: %v", err)
	}
	if err := with(airRoot, "test-air", "nina/prompt.md", "three zones", "three zones "); err != nil {
		t.Errorf("CONTROL, the stand-in copied and read: %v", err)
	}
	_ = fmt.Sprint
	_ = slices.Contains[[]string]
}

// What a plugin that only reads says it is about is a class of hers, by her director's own table, when it is taken:
// a word she does not have is refused with the word; a class of hers is taken, and its read's row in her log names
// the class.
func TestWhatItIsAboutIsAClassOfHers(t *testing.T) {
	about := func(class string) (*life, *herSide, string) {
		d := readsOnly(t)
		f := filepath.Join(d, "nina", "tools.yaml")
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte("about: "+class+"\n"+string(b)), 0o644); err != nil {
			t.Fatal(err)
		}
		n := &fakeNode{}
		n.set("RADIO_PLAYING", "")
		return lifeWith(t, n.ask, &core.Seats{Roles: map[string]string{"": core.Owner}}, filepath.Dir(d))
	}
	if l, _, why := about("wether"); l != nil || !strings.Contains(why, "nina/tools.yaml: about: wether is no class of hers") {
		t.Errorf("a word she does not have: taken %v, %q", l != nil, why)
	}
	if l, _, why := about("begin"); l != nil || !strings.Contains(why, "about: begin is no class of hers") { // a deed of hers is no class
		t.Errorf("a deed's name: taken %v, %q", l != nil, why)
	}
	l, _, why := about("music")
	if l == nil {
		t.Fatalf("CONTROL, a class of hers: %s", why)
	}
	if status, text := l.a.Call(context.Background(), "radio_now", nil); status != "ok" {
		t.Fatalf("its read: %s %q", status, text)
	}
	if l.pack.byName["radio_now"].About != "music" {
		t.Errorf("the tool's class: %q", l.pack.byName["radio_now"].About)
	}
}

// What each of its things is, is said to her link by a type of its port: checked when the plugin is taken, declared
// when the state shows a thing, forgotten when the state has it no more.
func TestItsThingsAreDeclaredToHerLink(t *testing.T) {
	n := newAir()
	l, h := freeAir(t, n)
	l.look()
	rows := func() (out []string) {
		h.mu.Lock()
		defer h.mu.Unlock()
		return append(out, h.things...)
	}
	for end := time.Now().Add(2 * time.Second); len(rows()) == 0 && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
	}
	if got := rows(); len(got) != 1 || got[0] != "air_zone [driver passenger rear]" {
		t.Fatalf("declared: %q", got)
	}
	l.look() // the same things: nothing is said again
	time.Sleep(150 * time.Millisecond)
	if got := rows(); len(got) != 1 {
		t.Errorf("the same things declared again: %q", got)
	}
	n.mu.Lock()
	n.zones = []string{"driver", "rear", "trunk", "rear"}
	n.mu.Unlock()
	l.look()
	for end := time.Now().Add(2 * time.Second); len(rows()) < 2 && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
	}
	if got := rows(); len(got) != 2 || got[1] != "air_zone [driver rear trunk] [rear]" { // and one key twice is said
		t.Errorf("after the state changed its things: %q", got)
	}
	h.mu.Lock()
	if len(h.undeclared) != 0 {
		t.Errorf("her link did not take a thing: %q", h.undeclared)
	}
	h.mu.Unlock()
	// a kind its port does not have: refused when it is taken, by her link's word
	d := filepath.Join(t.TempDir(), "test-air")
	if out, err := exec.Command("cp", "-r", filepath.Join(airRoot, "test-air"), d).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	f := filepath.Join(d, "nina/tools.yaml")
	b, _ := os.ReadFile(f)
	if err := os.WriteFile(f, []byte(strings.Replace(string(b), "kind: air_zone", "kind: air_room", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if l, _, why := lifeWith(t, newAir().ask, &core.Seats{Roles: map[string]string{"": core.Owner}}, filepath.Dir(d)); l != nil ||
		!strings.Contains(why, "nina/tools.yaml: things: kind:") || !strings.Contains(why, "has no type air_room in its port") {
		t.Errorf("a kind its port does not have: taken %v, %q", l != nil, why)
	}
}

// The fourth list: somebody's own act came after her deed (a hand on the dial). It is a newer deed, a person's: hers
// ends as not known at once and NOTHING is said, as when her own newer deed takes its place. CONTROL: not seen by the
// car is not known too, and that she says.
func TestADeedOvertakenBySomebodysOwnActEndsWithNothingSaid(t *testing.T) {
	n := newAir()
	l, h := freeAir(t, n)
	if st, text := air(l, "air_set", "rear", map[string]any{"celsius": 22}); st != "sent" {
		t.Fatal(st, text)
	}
	n.put(n.set, "rear", "AIR_OVERTAKEN")
	l.look()
	got := h.ended(t, 1, 2*time.Second)
	if !strings.HasPrefix(got[0], "unknown overtaken by somebody's own act") || !strings.Contains(got[0], `"name":"rear"`) {
		t.Errorf("%q", got)
	}
	time.Sleep(100 * time.Millisecond)
	if a := h.aloud(); a != "" {
		t.Errorf("she is told to say %q; a person's own act needs no word of hers", a)
	}
	if st, text := air(l, "air_set", "driver", map[string]any{"celsius": 22}); st != "sent" {
		t.Fatal(st, text)
	}
	n.put(n.set, "driver", "AIR_NOT_SEEN")
	l.look()
	h.ended(t, 2, 2*time.Second)
	time.Sleep(100 * time.Millisecond)
	if a := h.aloud(); !strings.Contains(a, "whether it happened is not known") {
		t.Errorf("CONTROL, not seen by the car: %q", a)
	}
}

// The form a pack is written in: one of a newer form than she reads is refused in plain words before anything of it
// is read; one that says form 1 is refused for a key of form 2; one that says none is taken, and what it used of a
// later form is kept to be said; a key she does not know is refused whatever form is said.
func TestTheFormAPackIsWrittenIn(t *testing.T) {
	variant := func(old, new string) (*Pack, error) {
		d := filepath.Join(t.TempDir(), "test-air")
		if out, err := exec.Command("cp", "-r", filepath.Join(airRoot, "test-air"), d).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
		f := filepath.Join(d, "nina/tools.yaml")
		b, err := os.ReadFile(f)
		if err != nil || !strings.Contains(string(b), old) {
			t.Fatalf("tools.yaml has no %q (%v)", old, err)
		}
		if err := os.WriteFile(f, []byte(strings.Replace(string(b), old, new, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		return ReadPack(filepath.Join(d, "nina"))
	}
	if p, err := variant("form: 2\n", "form: 2\n"); err != nil || p.Form != 2 || len(p.Late) != 0 {
		t.Fatalf("CONTROL, the stand-in as it is: %+v, %v", p, err)
	}
	// a newer form, with a key she has never heard of: the refusal is of the form, and no yaml error
	if _, err := variant("form: 2\n", fmt.Sprintf("form: %d\nwhen_it_rains: {}\n", Form+1)); err == nil ||
		err.Error() != fmt.Sprintf("made for a newer Nina (form %d, she reads up to %d)", Form+1, Form) {
		t.Errorf("a newer form: %v", err)
	}
	if _, err := variant("form: 2\n", "form: 2\nwhen_it_rains: {}\n"); err == nil || !strings.Contains(err.Error(), "field when_it_rains not found") {
		t.Errorf("a key she does not know, in a form she reads: %v", err)
	}
	_, err := variant("form: 2\n", "form: 1\n")
	for _, want := range []string{"things is of form 2, and the pack says form 1", "air_set: thing is of form 2", "air_set: sent.unknown is of form 2", "air_set: sent.overtaken is of form 2"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("form 1 with what is of form 2: want %q in %v", want, err)
		}
	}
	if _, err := variant("form: 2\n", "form: 0\n"); err == nil || !strings.Contains(err.Error(), "form: 0 is no form") {
		t.Errorf("form 0: %v", err)
	}
	p, err := variant("form: 2\n", "")
	if err != nil || p.Form != 0 || !slices.Contains(p.Late, "things") || !slices.Contains(p.Late, "air_set: thing") || !slices.Contains(p.Late, "air_fan: sent.unknown") {
		t.Errorf("no form said: %v, form %d, late %q", err, p.Form, p.Late)
	}
}
