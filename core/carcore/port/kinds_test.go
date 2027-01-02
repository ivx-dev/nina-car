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

	"github.com/nina-ai-dev/nina-core/core"
	nlog "github.com/nina-ai-dev/nina-core/log"
)

// A plugin with things of several kinds: testkinds/test-room, a lamp, a fan and a heater, one tool that begins and one that
// ends them (README there). What each is, things: kinds: says, by the plugin's own field or by the key.
const roomRoot = "testkinds"

// fieldTable is what the stand-in's tools.yaml says; keyTable the same as a plugin says it whose element does not tell.
const fieldTable = "kinds: {by: sort, of: {room_lamp: [RoomSort_ROOM_LAMP], room_fan: [RoomSort_ROOM_FAN]}}"
const keyTable = "kinds: {of: {room_lamp: [reading lamp], room_fan: [fan]}}"

type roomNode struct {
	mu    sync.Mutex
	sorts map[string]string // thing: its sort
	calls []string
}

func (n *roomNode) ask(_ context.Context, req, rep proto.Message) error {
	q := req.ProtoReflect()
	n.mu.Lock()
	defer n.mu.Unlock()
	m := rep.(*dynamicpb.Message)
	state := protoreflect.Message(m)
	if f := q.Descriptor().Fields().ByName("what"); f != nil {
		n.calls = append(n.calls, string(q.Descriptor().Name())+" "+q.Get(f).String())
		r := m.Descriptor().Fields().ByName("reason")
		m.Set(r, valueOf(enumValue(r.Enum(), "PLUGIN_OK")))
		state = m.Mutable(m.Descriptor().Fields().ByName("state")).Message()
	}
	l := state.Mutable(state.Descriptor().Fields().ByName("things")).List()
	for _, name := range []string{"reading lamp", "fan", "heater"} {
		el := l.NewElement().Message()
		fs := el.Descriptor().Fields()
		el.Set(fs.ByName("name"), protoreflect.ValueOfString(name))
		el.Set(fs.ByName("sort"), valueOf(enumValue(fs.ByName("sort").Enum(), n.sorts[name])))
		l.Append(protoreflect.ValueOfMessage(el))
	}
	return nil
}

func (n *roomNode) made() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Clone(n.calls)
}

// variantOf: a plugins folder with a copy of a stand-in in it, one of its files changed.
func variantOf(t *testing.T, root, plugin, file, old, new string) string {
	t.Helper()
	to := t.TempDir()
	if out, err := exec.Command("cp", "-r", filepath.Join(root, plugin), to).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	f := filepath.Join(to, plugin, file)
	b, err := os.ReadFile(f)
	if err != nil || !strings.Contains(string(b), old) {
		t.Fatalf("%s has no %q (%v)", file, old, err)
	}
	if err := os.WriteFile(f, []byte(strings.Replace(string(b), old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	return to
}

func roomLife(t *testing.T, table string) (*life, *herSide, *roomNode) {
	t.Helper()
	n := &roomNode{sorts: map[string]string{"reading lamp": "ROOM_LAMP", "fan": "ROOM_FAN", "heater": "ROOM_HEATER"}}
	l, h, why := lifeWith(t, n.ask, &core.Seats{Roles: map[string]string{"": core.Owner}}, variantOf(t, roomRoot, "test-room", "nina/tools.yaml", fieldTable, table))
	if l == nil {
		t.Fatalf("the stand-in is not taken: %s", why)
	}
	return l, h, n
}

// judged: what her rules were asked, in order: "asked(deed,class)".
func (h *herSide) judged() (out []string) {
	h.log.Read(context.Background(), 0, func(e nlog.Event) error {
		var d struct{ To, What string }
		if e.Kind == "crossing" && json.Unmarshal(e.Data, &d) == nil && d.To == "director" && strings.HasPrefix(d.What, "asked(") {
			out = append(out, strings.Fields(d.What)[0])
		}
		return nil
	}, "ontology")
	return out
}

// kinds: what her log has of which thing is what, one line for each time it was said.
func (h *herSide) kinds() string {
	var out []string
	h.log.Read(context.Background(), 0, func(e nlog.Event) error {
		var d struct{ Kinds json.RawMessage }
		if e.Kind == "plugin_things" && json.Unmarshal(e.Data, &d) == nil {
			out = append(out, string(d.Kinds))
		}
		return nil
	}, "sys")
	return strings.Join(out, "\n")
}

// One verb over several kinds: her rules are asked about the class of the thing that was called, whichever way the
// package says what it is. A thing with no kind is not done, nor asked about; nor is one the plugin does not have.
func TestTheThingThatIsCalledDecidesTheClass(t *testing.T) {
	for how, table := range map[string]string{"by its own field": fieldTable, "by the key": keyTable} {
		t.Run(how, func(t *testing.T) {
			l, h, n := roomLife(t, table)
			on := func(what string) (string, string) {
				return l.a.Call(context.Background(), "room_on", map[string]any{"what": what})
			}
			for _, what := range []string{"reading lamp", "fan"} {
				if st, text := on(what); st != "done" {
					t.Errorf("%s: %s %q", what, st, text)
				}
			}
			for what, want := range map[string]string{"heater": `does not say what kind of thing "heater" is`, "everything": `has no "everything"`, "": "none was said"} {
				if st, text := on(what); st != "refused" || !strings.Contains(text, want) {
					t.Errorf("%q: %s %q", what, st, text)
				}
			}
			if got := n.made(); !slices.Equal(got, []string{"RoomOn reading lamp", "RoomOn fan"}) {
				t.Errorf("called: %q", got)
			}
			if got := h.judged(); !slices.Equal(got, []string{"asked(begin,lighting)", "asked(begin,airing)"}) {
				t.Errorf("her rules were asked about: %q", got)
			}
			// the same for what asks without doing (a wish for later, "it")
			for what, want := range map[string]string{"reading lamp": "begin lighting true", "fan": "begin airing true", "": "begin function true", "heater": "  false", "everything": "  false"} {
				args := map[string]any{"what": what}
				if what == "" {
					args = nil
				}
				if deed, class, ok := l.a.DeedOf("room_on", args); fmt.Sprint(deed, " ", class, " ", ok) != want {
					t.Errorf("DeedOf %q: %s %s %v, want %s", what, deed, class, ok, want)
				}
			}
			if got, want := h.kinds(), `{"":["heater"],"room_fan":["fan"],"room_lamp":["reading lamp"]}`; got != want { // once: the same things are not said again
				t.Errorf("her log has of what they are: %s, want %s", got, want)
			}
			if len(h.undeclared) > 0 {
				t.Errorf("her link did not take: %q", h.undeclared)
			}
		})
	}
}

// What a thing is may be learned later, and may be taken back: her link is told at the next state.
func TestAThingsKindIsLearnedFromTheState(t *testing.T) {
	l, _, n := roomLife(t, fieldTable)
	on := func() string {
		st, _ := l.a.Call(context.Background(), "room_on", map[string]any{"what": "fan"})
		_, class, _ := l.a.DeedOf("room_on", map[string]any{"what": "fan"})
		return st + " " + class
	}
	for _, c := range []struct{ sort, want string }{{"ROOM_SORT_UNKNOWN", "refused "}, {"ROOM_FAN", "done airing"}, {"ROOM_LAMP", "done lighting"}, {"ROOM_HEATER", "refused "}} {
		n.mu.Lock()
		n.sorts["fan"] = c.sort
		n.mu.Unlock()
		// a state that was asked for before the fan changed may still come in after: what is learned last is what stands
		got := on()
		for end := time.Now().Add(5 * time.Second); got != c.want && time.Now().Before(end); got = on() {
			time.Sleep(50 * time.Millisecond)
		}
		if got != c.want {
			t.Errorf("the fan as %s: %q, want %q", c.sort, got, c.want)
		}
	}
}

// Every verb of this plugin has one meaning, so her link asks nothing about what the thing is. A thing with no kind is
// refused all the same.
func TestAThingWithNoKindIsRefusedWhateverTheVerb(t *testing.T) {
	n := newAir()
	l, _, why := lifeWith(t, n.ask, &core.Seats{Roles: map[string]string{"": core.Owner}},
		variantOf(t, airRoot, "test-air", "nina/tools.yaml", "kind: air_zone}", "kinds: {of: {air_zone: [driver, passenger]}}}"))
	if l == nil {
		t.Fatal(why)
	}
	if st, text := air(l, "air_set", "rear", map[string]any{"celsius": 22}); st != "refused" || n.made("AirSet") != 0 {
		t.Errorf("the rear: %s %q, %d calls", st, text, n.made("AirSet"))
	}
	if c, err := l.carry(context.Background(), "AIR_SET", map[string]string{"device": "rear", "celsius": "22"}); err != nil || c.Status != "failed" || n.made("AirSet") != 0 {
		t.Errorf("the rear, named behind her rules: %+v %v", c, err)
	}
	if _, _, ok := l.a.DeedOf("air_set", map[string]any{"zone": "rear"}); ok {
		t.Error("the rear is a deed to her rules")
	}
	if st, text := air(l, "air_set", "driver", map[string]any{"celsius": 22}); st != "sent" {
		t.Errorf("CONTROL, the driver's: %s %q", st, text)
	}
}

// "it" in a call over several kinds: what is asked before them is the deed of the verb's general kind.
func TestItOverSeveralKinds(t *testing.T) {
	l, _, _ := roomLife(t, fieldTable)
	asked := ""
	l.a.cfg.Meant = func(deed string) (core.Entry, string) {
		asked = deed
		return core.Entry{Item: core.Item{Skill: l.inst.Name, ID: "fan"}}, ""
	}
	args, say := l.a.fillIt(l, l.pack.byName["room_on"], map[string]any{"what": core.It})
	if say != "" || asked != "begin" || args["what"] != "fan" {
		t.Errorf("asked %q, %v, %q", asked, args, say)
	}
}

// What things: kinds: may say, read from the package and at the load.
func TestWhatKindsMaySay(t *testing.T) {
	for _, c := range []struct{ name, table, want string }{
		{"a field it does not have", "kinds: {by: shape, of: {room_lamp: [a]}}", `things: kinds: by: RoomThing has no field "shape" that is one string or one enum`},
		{"a field that is a list", "kinds: {by: sorts, of: {room_lamp: [ROOM_LAMP]}}", `has no field "sorts" that is one string or one enum`},
		{"a field that is a yes or no", "kinds: {by: runs, of: {room_lamp: [a]}}", `has no field "runs" that is one string or one enum`},
		{"a text with no bound", "kinds: {by: made, of: {room_lamp: [a]}}", "things: kinds: by: made has no bound (max_size)"},
		{"no table", "kinds: {by: sort}", "things: kinds: of: says nothing"},
		{"a type with no value", "kinds: {by: sort, of: {room_lamp: []}}", "room_lamp: no value of sort is of it"},
		{"no name of a type", "kinds: {by: sort, of: {Lamp: [ROOM_LAMP]}}", `"Lamp" is no name of a type`},
		{"a value it does not have", "kinds: {by: sort, of: {room_lamp: [ROOM_CANDLE]}}", `room_lamp: sort has no value "ROOM_CANDLE"`},
		{"one value, two types", "kinds: {by: sort, of: {room_fan: [ROOM_LAMP], room_lamp: [RoomSort_ROOM_LAMP]}}", `"ROOM_LAMP" is a room_fan and a room_lamp: a thing is of one kind`},
		{"a key longer than a key can be", "kinds: {of: {room_lamp: [the lamp for reading]}}", `"the lamp for reading" is no value name can have`},
		{"a word she does not know", "kinds: {by: sort, from: 1, of: {room_lamp: [ROOM_LAMP]}}", "field from not found"},
	} {
		if _, err := ReadPack(filepath.Join(variantOf(t, roomRoot, "test-room", "nina/tools.yaml", fieldTable, c.table), "test-room", "nina")); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	if _, err := ReadPack(filepath.Join(variantOf(t, roomRoot, "test-room", "nina/tools.yaml", "  kind: room_device\n", "  kind: Device\n"), "test-room", "nina")); err == nil ||
		!strings.Contains(err.Error(), `things: kind: "Device" is no name of a type`) {
		t.Errorf("a general kind that is no name: %v", err)
	}
	// at the load, by her link: every type is one its port has
	at := func(old, new string) (*life, string) {
		n := &roomNode{sorts: map[string]string{"reading lamp": "ROOM_LAMP", "fan": "ROOM_FAN", "heater": "ROOM_HEATER"}}
		l, _, why := lifeWith(t, n.ask, &core.Seats{Roles: map[string]string{"": core.Owner}}, variantOf(t, roomRoot, "test-room", "nina/tools.yaml", old, new))
		return l, why
	}
	if l, why := at("room_fan: [", "room_vane: ["); l != nil || !strings.Contains(why, "nina/tools.yaml: things: kinds:") || !strings.Contains(why, "has no type room_vane in its port") {
		t.Errorf("a type its port does not have: taken %v, %q", l != nil, why)
	}
	// with no general kind: a deed that names no thing is none
	l, why := at("  kind: room_device\n", "")
	if l == nil {
		t.Fatalf("with no general kind: %s", why)
	}
	if _, _, ok := l.a.DeedOf("room_on", nil); ok {
		t.Error("with no general kind, a deed that names no thing is one to her rules")
	}
	if st, text := l.a.Call(context.Background(), "room_on", map[string]any{"what": "fan"}); st != "done" {
		t.Errorf("CONTROL: %s %q", st, text)
	}
}
