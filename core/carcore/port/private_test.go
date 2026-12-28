package port

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/nina-ai-dev/fsttm-live/pkg/dialogue"
	"github.com/nina-ai-dev/nina-core/core"
	"github.com/nina-ai-dev/nina-core/dialoguegate"
	nlog "github.com/nina-ai-dev/nina-core/log"

	"github.com/nina-ai-dev/nina-car/core/carcore/discreet"
)

// Invented people and numbers. Each stands in one place of the traffic alone, so that a leak says where it came from.
var privates = map[string]string{
	"asked of a deed":               "Ann Example +1-555-0101",
	"in a deed's answer":            "Bob Sample +1-555-0102",
	"in a refusing answer":          "Cleo Muster +1-555-0103",
	"in an error of the call":       "Dora Mock +1-555-0104",
	"in a read's answer":            "Emil Dummy +1-555-0105",
	"in the plugin's state":         "Fay Specimen +1-555-0106",
	"in a call that does not fit":   "Gus Placeholder +1-555-0107",
	"under a name no message has":   "Hal Nobody +1-555-0108",
	"in the person's quoted words":  "Ida Quoted +1-555-0109",
	"in a deed asked about first":   "Jon Doubted +1-555-0110",
	"in a deed the rules refuse":    "Kim Refused +1-555-0111",
	"in a state after a sent deed":  "Lou Later +1-555-0112",
	"in a deed the turn only names": "Max Asked +1-555-0113",
}

// bookNode answers in the plugin's place, with somebody's name in every text it has.
type bookNode struct {
	mu    sync.Mutex
	phase string
	prob  string
	name  string
	next  string // what the next play does: "", "refuse", "error"
}

func (n *bookNode) ask(_ context.Context, req, rep proto.Message) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	m := protoreflect.Message(rep.(*dynamicpb.Message))
	text := func(m protoreflect.Message, f, v string) {
		m.Set(m.Descriptor().Fields().ByName(protoName(f)), protoreflect.ValueOfString(v))
	}
	enum := func(m protoreflect.Message, f, v string) {
		d := m.Descriptor().Fields().ByName(protoName(f))
		m.Set(d, valueOf(enumValue(d.Enum(), v)))
	}
	state := func(m protoreflect.Message) {
		enum(m, "phase", n.phase)
		if n.prob != "" {
			enum(m, "problem", n.prob)
			text(m, "problem_station", n.name)
		}
		text(m, "name", n.name)
	}
	switch string(req.ProtoReflect().Descriptor().Name()) {
	case "RadioNow":
		state(m)
	case "RadioList":
		l := m.Mutable(m.Descriptor().Fields().ByName("stations")).List()
		el := l.NewElement().Message()
		text(el, "name", privates["in a read's answer"])
		el.Set(el.Descriptor().Fields().ByName("aside"), protoreflect.ValueOfBool(true))
		l.Append(protoreflect.ValueOfMessage(el))
	case "RadioPlay":
		if n.next == "error" {
			return fmt.Errorf("call web-radio: %q: %w", privates["in an error of the call"], context.DeadlineExceeded)
		}
		in := m.Mutable(m.Descriptor().Fields().ByName("state")).Message()
		if n.next == "refuse" {
			enum(m, "reason", "PLUGIN_REFUSED")
			enum(m, "problem", "RADIO_NO_SUCH_STATION")
			enum(in, "phase", "RADIO_STOPPED")
			text(in, "problem_station", privates["in a refusing answer"])
			return nil
		}
		enum(m, "reason", "PLUGIN_OK")
		enum(in, "phase", "RADIO_STARTING")
		text(in, "name", privates["in a deed's answer"])
		n.phase, n.prob = "RADIO_STARTING", ""
	case "RadioStop":
		return errors.New("never asked: its rules refuse it")
	}
	return nil
}

func (n *bookNode) is(phase, prob, name string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.phase, n.prob, n.name = phase, prob, name
}

// written: every sink of a car's core after one of each: requests, answers, refusals, errors, a question before a deed
// and the yes to it, a deed that fails later. Her port, her dialogue gate, her core and the car's director are the
// real ones, and so are her log and her dialogue's events; the plugin's node is a stand-in. told: what her model and
// her voice were given.
func written(t *testing.T, open func(string, *discreet.Keeper) (*nlog.Log, error), values bool, wrap func(*discreet.Keeper, *os.File) *dialogue.Events) (sinks map[string]string, told string) {
	t.Helper()
	n := &bookNode{phase: "RADIO_STOPPED", name: privates["in the plugin's state"]}
	l, h, why := lifeOn(t, n.ask, &core.Seats{Roles: map[string]string{"": core.Owner}}, "testdata", open)
	if l == nil {
		t.Fatal(why)
	}
	a, k := l.a, l.a.cfg.Core
	a.cfg.LogValues = values
	var theia lines
	a.calls = slog.New(slog.NewTextHandler(&theia, nil))
	path := filepath.Join(t.TempDir(), "events.jsonl")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	events := wrap(h.keeper, file)
	say := a.cfg.Say
	a.cfg.Say = func(key, s string) { // her dialogue's row of a note, as it writes it
		events.Ev("note_queued", map[string]any{"level": "important", "text": s})
		events.Ev("turn", map[string]any{"turn": 99, "text": s, "note": true})
		say(key, s)
	}
	g := NewGate(func(kind, key string, d any) { h.log.Append(0, "gate", kind, key, "", d, 1) }, k.NoDeed)
	funcs := map[string]dialoguegate.ToolFunc{}
	for _, vt := range a.toolsOf(a.byTool["radio_play"]) {
		_, funcs[vt.Name] = g.Tool(vt)
	}
	var out strings.Builder
	turn := 0
	call := func(words, tool string, args map[string]any) map[string]any {
		turn++
		g.G.Observe(map[string]any{"ev": "turn", "turn": fmt.Sprint(turn), "text": words})
		r := funcs[tool](context.Background(), args)
		events.Ev("tool", map[string]any{"name": tool, "args": args, "result": r, "ms": 3}) // as her voice writes a call
		fmt.Fprintln(&out, r)
		return r
	}
	her := dialoguegate.AddressedHer
	play := func(who, act, evidence string) map[string]any {
		x := map[string]any{"station": privates[who], "act": act, dialoguegate.SaidTo: her}
		if evidence != "" {
			x["evidence"] = evidence
		}
		return call(evidence+".", "radio_play", x)
	}
	want := func(r map[string]any, status string) {
		t.Helper()
		if r["status"] != status {
			t.Fatalf("%v, want %s", r, status)
		}
	}
	want(call("", "radio_now", map[string]any{dialoguegate.SaidTo: her}), "ok")
	want(call("", "radio_stations", map[string]any{dialoguegate.SaidTo: her}), "ok")
	want(play("in a deed the turn only names", "question", "Who is "+privates["in the person's quoted words"]), "refused")
	want(play("asked of a deed", "request", "Play "+privates["in the person's quoted words"]), "sent")
	n.is("RADIO_STOPPED", "RADIO_STATION_NO_SOUND", privates["in a state after a sent deed"]) // it fails later
	l.look()
	for end := time.Now().Add(3 * time.Second); h.aloud() == "" && time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
	}
	if h.settled(t, 3*time.Second) == "" || h.aloud() == "" {
		t.Fatal("the sent deed did not end")
	}
	n.next = "refuse"
	want(play("asked of a deed", "request", "Play it now"), "failed")
	n.next = "error"
	want(play("asked of a deed", "request", "Play it again"), "unknown")
	n.next = ""
	want(play("in a deed asked about first", "request", ""), "refused")
	if answered, became := k.ConfirmSays(core.ViaRoom, "Yes."); !answered {
		t.Fatal("the yes was not taken")
	} else {
		fmt.Fprintln(&out, became)
	}
	n.is("RADIO_STOPPED", "", privates["in the plugin's state"])
	want(call("Stop "+privates["in a deed the rules refuse"], "radio_stop", map[string]any{"act": "request", dialoguegate.SaidTo: her,
		"evidence": "Stop " + privates["in a deed the rules refuse"]}), "refused")
	want(call("Play this", "radio_play", map[string]any{"act": "request", dialoguegate.SaidTo: her, "evidence": "Play this",
		"station": strings.Repeat(privates["in a call that does not fit"], 9)}), "error")
	want(call("Play that", "radio_play", map[string]any{"act": "request", dialoguegate.SaidTo: her, "evidence": "Play that",
		"who": privates["under a name no message has"]}), "error")
	time.Sleep(100 * time.Millisecond) // the rows that come by themselves
	h.mu.Lock()
	out.WriteString(strings.Join(h.said, "\n") + h.knows)
	h.mu.Unlock()

	sinks = map[string]string{"Theia's log": theia.String()}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sinks["her events' file"] = string(b)
	var rows strings.Builder
	h.log.Read(context.Background(), 0, func(e nlog.Event) error {
		fmt.Fprintf(&rows, "%s/%s %s %s\n", e.Stream, e.Kind, e.Key, e.Data)
		return nil
	})
	sinks["her log's rows"] = rows.String()
	files, _ := filepath.Glob(h.path + "*") // the file as it lies on the disk, and its write-ahead log
	var disk bytes.Buffer
	for _, f := range files {
		b, _ := os.ReadFile(f)
		disk.Write(b)
	}
	sinks["her log's files"] = disk.String()
	return sinks, out.String()
}

// Nobody's name and number reaches a log or her events' file, whatever became of the call; and what finds a fault is
// still there. CONTROL: the same calls with nothing held between her and the disk are full of them.
func TestNoPrivateValueReachesALog(t *testing.T) {
	sinks, told := written(t, discreet.Open, false, func(k *discreet.Keeper, f *os.File) *dialogue.Events { return dialogue.NewEvents(k.Events(f)) })
	for sink, all := range sinks {
		for where, who := range privates {
			name, number, _ := strings.Cut(who, " +")
			for _, p := range []string{name, number, strings.Fields(name)[0] + " "} {
				if i := strings.Index(all, p); i >= 0 {
					t.Errorf("%s has what stood %s: …%q", sink, where, all[max(0, i-200):min(len(all), i+60)])
					break
				}
			}
		}
	}
	for _, where := range []string{"in a deed's answer", "in a refusing answer", "in a read's answer", "in the plugin's state", "in a state after a sent deed", "in a deed asked about first"} {
		if !strings.Contains(told, privates[where]) { // her model and her voice have it as before
			t.Errorf("she was not given what stood %s", where)
		}
	}
	for sink, useful := range map[string][]string{
		"Theia's log": {"plugin=web-radio", "tool=radio_play", "args=station", `\"station\":\"[held 23]\"`, "status=sent", "status=failed", "status=unknown", "ms="},
		"her log's rows": {
			`"tool":"radio_play"`, `"request":"{\"station\":\"[held 23]\"}"`, `\"reason\":\"PLUGIN_REFUSED\"`, `\"problem\":\"RADIO_NO_SUCH_STATION\"`,
			`"error":"context deadline exceeded [held `, `"ms":`, `\"aside\":true`, `\"phase\":\"RADIO_STARTING\"`,
			`ontology/package-call  {"because"`, `"frame":{"station":"[held 23]"}`, `"status":"doubted"`, `"reason":"left"`,
			`ontology/package-carry-later `, `\"problem\":\"RADIO_STATION_NO_SOUND\"`, `"verb":"RADIO_PLAY"`, `"evidence":"[held `, `"outcome":"committed"`},
		"her events' file": {`"name":"radio_play"`, `"station":"[held 23]"`, `"status":"sent"`, `"act":"request"`, `\"reason\":\"PLUGIN_REFUSED\"`, `"ms":3`, `"ev":"note_queued"`},
	} {
		for _, u := range useful {
			if !strings.Contains(sinks[sink], u) {
				t.Errorf("%s has no %s", sink, u)
			}
		}
	}
	if t.Failed() {
		for sink, all := range sinks {
			if sink != "her log's files" {
				t.Logf("== %s\n%s", sink, all)
			}
		}
	}

	plain, _ := written(t, func(path string, _ *discreet.Keeper) (*nlog.Log, error) { return nlog.Open(path) }, true,
		func(_ *discreet.Keeper, f *os.File) *dialogue.Events { return dialogue.NewEvents(f) })
	for sink, least := range map[string][]string{
		"Theia's log":      {"asked of a deed"},
		"her log's rows":   {"asked of a deed", "in a deed's answer", "in a refusing answer", "in a read's answer", "in the plugin's state", "in the person's quoted words", "in a deed asked about first", "in a state after a sent deed", "in a deed the turn only names"},
		"her log's files":  {"asked of a deed", "in a read's answer"},
		"her events' file": {"asked of a deed", "in a deed's answer", "in a refusing answer", "in a read's answer", "in a state after a sent deed", "in a call that does not fit", "under a name no message has"},
	} {
		for _, where := range least {
			if !strings.Contains(plain[sink], privates[where]) {
				t.Errorf("CONTROL: with nothing held, %s has not what stood %s", sink, where)
			}
		}
	}
}

// Whoever follows her log inside her process has the row as it was given; the row on the disk is the held one, under
// the same number, also after her log's connection was closed for idleness and opened again.
func TestAFollowerOfHerLogHasTheValues(t *testing.T) {
	was := nlog.IdleClose
	nlog.IdleClose = 20 * time.Millisecond
	L, err := discreet.Open(filepath.Join(t.TempDir(), "it's a log.db"), &discreet.Keeper{})
	nlog.IdleClose = was
	if err != nil {
		t.Fatal(err)
	}
	defer L.Close()
	rows := L.Subscribe(4)
	for i := range 2 {
		time.Sleep(time.Duration(i) * 1500 * time.Millisecond)
		e, err := L.Append(1, "ontology", "package-call", "k", "c", map[string]any{"plugin": "p", "verb": "V", "frame": map[string]any{"who": "Ann Example"}, "status": "sent"}, 1)
		if err != nil {
			t.Fatal(err)
		}
		if live := <-rows; !strings.Contains(string(live.Data), "Ann Example") || live.Seq != e.Seq {
			t.Errorf("told %s", live.Data)
		}
		got, is, err := L.Latest(context.Background(), "ontology", "package-call")
		if err != nil || !is || got.Seq != e.Seq || got.Key != "k" || got.Cause != "c" ||
			string(got.Data) != `{"frame":{"who":"[held 11]"},"plugin":"p","status":"sent","verb":"V"}` {
			t.Errorf("on the disk: %+v %s %v", got, got.Data, err)
		}
	}
	if _, err := L.Append(1, "timers", "set", "", "", map[string]any{"label": "tea"}, 1); err != nil {
		t.Fatal(err)
	}
	if e, _, _ := L.Latest(context.Background(), "timers", "set"); string(e.Data) != `{"label":"tea"}` { // CONTROL: read back at her start
		t.Errorf("a row of her own state was changed: %s", e.Data)
	}
}

// Which values a log may have is by the declared type of the field; the pack's log.yaml says otherwise by name, and a
// field nobody declared is held.
func TestWhatALogMayHaveIsByTheDeclaredType(t *testing.T) {
	read := func(root, yaml string) (*Pack, error) {
		dir := t.TempDir()
		if err := os.CopyFS(dir, os.DirFS(root)); err != nil {
			t.Fatal(err)
		}
		if yaml != "" {
			if err := os.WriteFile(filepath.Join(dir, "log.yaml"), []byte(yaml), 0o600); err != nil {
				t.Fatal(err)
			}
		} else {
			os.Remove(filepath.Join(dir, "log.yaml"))
		}
		return ReadPack(dir)
	}
	const air = "testthings/test-air/nina"
	p, err := read(air, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		v    any
		want any
	}{
		{"zone", "rear", "[held 4]"},
		{"power", "AIR_ON", "AIR_ON"},
		{"power", "Ann Example", "[held 11]"}, // what her model wrote where an enum is wanted
		{"fan_percent", "40", "40"},
		{"set_celsius", "21.5", "[held 4]"}, // a fraction may be a place's
		{"act", "request", "request"},
		{"act", "Ann", "[held 3]"},
		{"nobody_declared", "Ann", "[held 3]"},
		{"nobody_declared", 5550101, discreet.Held},
		{"device", "rear", "[held 4]"},
		{"zone", "", ""},
	} {
		got := p.forLog("", asJSON(map[string]any{c.name: c.v}), false).(map[string]any)[c.name]
		if fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("%s %v is written %v, want %v", c.name, c.v, got, c.want)
		}
	}
	if p, err = read(air, "open: [name, zone, set_celsius]\nheld: [fan_percent, power]\n"); err != nil {
		t.Fatal(err)
	}
	got := fmt.Sprint(p.forLog("", asJSON(map[string]any{"zone": "rear", "device": "rear", "set_celsius": 21.5, "fan_percent": 40, "power": "AIR_ON"}), false))
	if got != "map[device:rear fan_percent:[held] power:[held 6] set_celsius:21.5 zone:rear]" {
		t.Error("with a log.yaml: ", got)
	}
	if v := p.forLog("fan_percent", "40", true); v != "[held 2]" { // a test unit writes values, and not these
		t.Errorf("held by log.yaml, on a test unit: %v", v)
	}
	for yaml, want := range map[string]string{
		"open: [nome]\n":                "no message of its tools has a field \"nome\"",
		"open: [zone]\nheld: [zone]\n":  "zone is both open and held",
		"public: [zone]\n":              "field public not found",
		"open: [zone]\nopen: [power]\n": "log.yaml",
	} {
		if _, err := read(air, yaml); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", yaml, err, want)
		}
	}
	// a plugin whose older pack is gone: nothing of it is known, all is held
	var none *Pack
	if got := fmt.Sprint(none.forLog("", asJSON(map[string]any{"power": "AIR_ON", "n": 4}), false)); got != "map[n:[held] power:[held 6]]" {
		t.Error("of a pack that is gone: ", got)
	}
	names := slices.Sorted(func(yield func(string) bool) {
		for n, f := range p.logs {
			if f.kind == 't' && !yield(n) {
				return
			}
		}
	})
	if len(names) == 0 {
		t.Error("CONTROL: the stand-in has no text at all")
	}
}
