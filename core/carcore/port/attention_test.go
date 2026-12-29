package port

import (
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
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// screenSet: the car's screen, as far as an attention goes (ivx-hmi plugins/screen). method: its operation, "" an older
// one without it.
func screenSet(pkg, method string) *descriptorpb.FileDescriptorSet {
	field := func(n string, i int32, t descriptorpb.FieldDescriptorProto_Type) *descriptorpb.FieldDescriptorProto {
		return &descriptorpb.FieldDescriptorProto{Name: &n, Number: &i, Type: &t, Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum()}
	}
	text, whole := descriptorpb.FieldDescriptorProto_TYPE_STRING, descriptorpb.FieldDescriptorProto_TYPE_UINT32
	f := &descriptorpb.FileDescriptorProto{Name: proto.String("screen.proto"), Package: proto.String(pkg), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("ScreenAttend"), Field: []*descriptorpb.FieldDescriptorProto{field("app", 1, text), field("view", 2, text), field("cause", 3, text), field("spoken_ms", 4, whole)}},
			{Name: proto.String("ScreenAnswer")}}}
	if method != "" {
		f.Service = []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("ScreenControl"), Method: []*descriptorpb.MethodDescriptorProto{
			{Name: &method, InputType: proto.String("." + pkg + ".ScreenAttend"), OutputType: proto.String("." + pkg + ".ScreenAnswer")}}}}
	}
	return &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{f}}
}

func attendIn(t *testing.T, set *descriptorpb.FileDescriptorSet) Op {
	t.Helper()
	files, err := protodesc.NewFiles(set)
	if err != nil {
		t.Fatal(err)
	}
	return attendOf(set, func(n protoreflect.FullName) protoreflect.MessageDescriptor {
		d, _ := files.FindDescriptorByName(n)
		m, _ := d.(protoreflect.MessageDescriptor)
		return m
	})
}

// fakeScreen stands beside the plugin in her record, and keeps what it is told.
type fakeScreen struct {
	mu    sync.Mutex
	told  []string // plugin, node, tool
	ago   []uint64
	first time.Duration // how long the first answer takes
	fails bool
}

func (s *fakeScreen) ask(_ context.Context, req, _ proto.Message) error {
	m := req.ProtoReflect()
	get := func(n string) protoreflect.Value { return m.Get(m.Descriptor().Fields().ByName(protoName(n))) }
	s.mu.Lock()
	wait := s.first
	s.first = 0
	s.mu.Unlock()
	time.Sleep(wait)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.told = append(s.told, fmt.Sprintf("%s|%s|%s", get("app"), get("view"), get("cause")))
	s.ago = append(s.ago, get("spoken_ms").Uint())
	if s.fails {
		return errors.New("no answer")
	}
	return nil
}

func (s *fakeScreen) all() []string { s.mu.Lock(); defer s.mu.Unlock(); return slices.Clone(s.told) }

// withScreen: the test radio, and a screen that takes an attention. what: the radio's `attention:`.
func withScreen(t *testing.T, n *fakeNode, what Attention) (*life, *fakeScreen, *lines) {
	t.Helper()
	l, _ := radioLife(t, n)
	s, out := &fakeScreen{}, &lines{}
	l.inst.Attention = what
	l.a.calls = slog.New(slog.NewTextHandler(out, nil))
	to := newLife(l.a, Installed{ID: 18, Name: "screen"}, &Pack{Attend: attendIn(t, screenSet("system_screen", "Attend"))}, "1")
	to.ask = s.ask
	t.Cleanup(to.end)
	l.a.mu.Lock()
	l.a.plugins[18] = &plugin{a: l.a, inst: to.inst, pack: to.pack, live: to}
	l.a.mu.Unlock()
	return l, s, out
}

// settledAttention waits for every attention that was begun.
func settledAttention(t *testing.T, a *Agent) {
	t.Helper()
	a.mu.Lock()
	last := a.attended
	a.mu.Unlock()
	if last == nil {
		return
	}
	select {
	case <-last:
	case <-time.After(5 * time.Second):
		t.Fatal("an attention does not end")
	}
}

func stays(out *lines) (n int) { return strings.Count(out.String(), "attention stays") }

// A deed that its plugin took brings the plugin's page, with nothing said of it by the plugin and nothing done for it by
// her model: in both ways a deed is taken, asked for and to be seen (sent), and done at once.
func TestADeedBringsItsPluginsPage(t *testing.T) {
	l, s, out := withScreen(t, &fakeNode{phase: "RADIO_STOPPED", after: "RADIO_PLAYING"}, Attention{})
	l.a.Heard(map[string]any{"ev": "turn", "text": "play it", "after_end_ms": int64(700)})
	st, text := playIt(l)
	if st != "sent" || strings.Contains(text, "screen") {
		t.Fatal(st, text)
	}
	settledAttention(t, l.a)
	if got := s.all(); !slices.Equal(got, []string{l.inst.Name + "||radio_play"}) {
		t.Fatalf("%q", got)
	}
	if ago := s.ago[0]; ago < 700 || ago > 5000 {
		t.Errorf("said %d ms ago, and it was 700 and what the deed took", ago)
	}
	if st, text := l.a.Call(context.Background(), "radio_stop", map[string]any{}); st != "done" {
		t.Fatal(st, text)
	}
	settledAttention(t, l.a)
	if got := s.all(); len(got) != 2 || got[1] != l.inst.Name+"||radio_stop" {
		t.Errorf("%q", got)
	}
	if stays(out) != 0 { // the screen's own log has these
		t.Error(out.String())
	}
}

// A read, a deed her rules refuse, one that does not fit, and one the plugin says no to: the screen hears of none.
func TestAReadAndARefusedDeedBringNothing(t *testing.T) {
	n := &fakeNode{phase: "RADIO_STOPPED", after: "RADIO_STARTING"}
	l, s, _ := withScreen(t, n, Attention{})
	call := func(tool string, args map[string]any, want string) {
		t.Helper()
		if st, text := l.a.Call(context.Background(), tool, args); st != want {
			t.Fatalf("%s: %s %q", tool, st, text)
		}
	}
	call("radio_now", map[string]any{}, "ok")
	call("radio_stop", map[string]any{}, "refused") // it does not play
	call("radio_play", map[string]any{}, "error")   // no station
	n.mu.Lock()
	n.play = func(context.Context) error { return errors.New("it ended") }
	n.mu.Unlock()
	if st, _ := playIt(l); st == "sent" || st == "done" {
		t.Fatal(st)
	}
	settledAttention(t, l.a)
	if got := s.all(); len(got) != 0 {
		t.Errorf("%q", got)
	}
}

// What the plugin says of its deeds: this one nothing, that one a node. And of two in a turn the order stays, though the
// screen takes its time with the first: the last one is what is seen.
func TestThePluginSaysWhatADeedBrings(t *testing.T) {
	var y struct{ Attention Attention }
	parse(t, "attention: {radio_play: none, radio_stop: stations/now}", &y)
	l, s, out := withScreen(t, &fakeNode{phase: "RADIO_STOPPED", after: "RADIO_PLAYING"}, y.Attention)
	playIt(l)
	settledAttention(t, l.a)
	if got := s.all(); len(got) != 0 || stays(out) != 1 || !strings.Contains(out.String(), "tool=radio_play") {
		t.Fatalf("%q\n%s", got, out)
	}
	l.a.Call(context.Background(), "radio_stop", map[string]any{})
	settledAttention(t, l.a)
	if got := s.all(); !slices.Equal(got, []string{l.inst.Name + "|stations/now|radio_stop"}) {
		t.Fatalf("%q", got)
	}

	l, s, _ = withScreen(t, &fakeNode{phase: "RADIO_STOPPED", after: "RADIO_PLAYING"}, Attention{})
	s.first = 200 * time.Millisecond
	began := time.Now()
	playIt(l)
	l.a.Call(context.Background(), "radio_stop", map[string]any{})
	if took := time.Since(began); took > 180*time.Millisecond {
		t.Errorf("a deed waited for the screen: %v", took)
	}
	settledAttention(t, l.a)
	if got := s.all(); !slices.Equal(got, []string{l.inst.Name + "||radio_play", l.inst.Name + "||radio_stop"}) {
		t.Errorf("%q", got)
	}
}

// Nobody to tell, or no answer: the deed is what it was, and her log has one line; where no screen is installed, none.
func TestWithoutAScreenThatTakesItTheDeedIsTheSame(t *testing.T) {
	l, s, out := withScreen(t, &fakeNode{phase: "RADIO_STOPPED", after: "RADIO_STARTING"}, Attention{})
	s.fails = true
	if st, _ := playIt(l); st != "sent" {
		t.Fatal(st)
	}
	settledAttention(t, l.a)
	if stays(out) != 1 || !strings.Contains(out.String(), "did not answer") {
		t.Error(out.String())
	}
	l.a.mu.Lock()
	l.a.plugins[18].live = nil
	l.a.mu.Unlock()
	if st, _ := playIt(l); st != "sent" {
		t.Fatal(st)
	}
	defer func() {
		l.a.mu.Lock()
		delete(l.a.plugins, 18)
		l.a.mu.Unlock()
		if st, _ := playIt(l); st != "sent" || stays(out) != 2 {
			t.Error(st, out.String())
		}
	}()
	if stays(out) != 2 || !strings.Contains(out.String(), "the screen is not there just now") {
		t.Error(out.String())
	}
}

func parse(t *testing.T, text string, to any) {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "plugin.yaml")
	if err := os.WriteFile(file, []byte("name: x\nid: 1\n"+text+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	i, err := readInstalled(file)
	if err != nil {
		t.Fatal(err)
	}
	*(to.(*struct{ Attention Attention })) = struct{ Attention Attention }{i.Attention}
}

func TestAttentionInAPluginYaml(t *testing.T) {
	p := &Pack{byName: map[string]*Tool{"a": {Name: "a"}, "b": {Name: "b"}, "reads": {Name: "reads", Read: true}}}
	for _, c := range []struct {
		text   string
		args   map[string]any
		node   string
		none   bool
		faults int
	}{
		{"version: 1", nil, "", false, 0}, // it says nothing: its page
		{"attention: none", nil, "", true, 0},
		{"attention: {a: none}", nil, "", true, 0},
		{"attention: {b: none}", nil, "", false, 0},
		{"attention: {a: doors}", nil, "doors", false, 0},
		{"attention: {a: {seat: {driver: seats/driver, passenger: seats/passenger}}}", map[string]any{"seat": "passenger"}, "seats/passenger", false, 0},
		{"attention: {a: {seat: {driver: seats/driver}}}", map[string]any{"seat": "rear"}, "", false, 0}, // no node for it: its page
		// a fault is said, and the deed brings the page: never a reason to refuse the plugin
		{"attention: nothing", nil, "", false, 1},
		{"attention: [a, b]", nil, "", false, 1},
		{"attention: {a: [doors]}", nil, "", false, 1},
		{"attention: {a: doors, gone: doors, reads: doors}", nil, "doors", false, 2},
	} {
		var y struct{ Attention Attention }
		parse(t, c.text, &y)
		node, none := y.Attention.of("a", c.args)
		if none && node == attendsNone {
			t.Errorf("%s: the word is no node", c.text)
		}
		if f := y.Attention.faults(p); node != c.node || none != c.none || len(f) != c.faults {
			t.Errorf("%s: %q %v %q", c.text, node, none, f)
		}
	}
}

// Whose interface takes it is found by its messages: the screen's alone, and an older screen has none.
func TestTheScreenIsFoundByItsInterface(t *testing.T) {
	for _, c := range []struct {
		pkg, method string
		want        bool
	}{{"system_screen", "Attend", true}, {"system_screen", "", false}, {"system_other", "Attend", false}} {
		if op := attendIn(t, screenSet(c.pkg, c.method)); (op.Request != nil && op.Reply != nil) != c.want {
			t.Errorf("%s %q: %v", c.pkg, c.method, op)
		}
	}
}

// When the person spoke: the end of their words, not the event's time; a note of hers is nobody's word.
func TestWhenThePersonSpoke(t *testing.T) {
	a := &Agent{}
	ago := func() time.Duration { return time.Since(a.spoke).Round(100 * time.Millisecond) }
	a.Heard(map[string]any{"ev": "turn", "note": true})
	a.Heard(map[string]any{"ev": "heard", "after_end_ms": int64(5)})
	if !a.spoke.IsZero() {
		t.Fatal("nobody spoke")
	}
	a.Heard(map[string]any{"ev": "turn", "after_end_ms": int64(1500)})
	if ago() != 1500*time.Millisecond {
		t.Error(ago())
	}
	a.Heard(map[string]any{"ev": "turn", "after_end_ms": int64(9e15)}) // no end of speech was kept
	if ago() != time.Minute {
		t.Error(ago())
	}
}
