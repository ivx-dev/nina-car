package port

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/nina-ai-dev/nina-core/core"
)

const someIntents = `intents:
  page: list
  subjects:
    list: {class: feed, words: the news}
    story: {class: statement, words: a story, read: a_b, by: c, address: d.e}
  actions:
    - {id: read, of: [list, story], label: Read, deed: tell, say: Read it., may: [x], needs: [y]}
`

// plugin.yaml's intents are taken whole or not at all, and a fault in them takes nothing else from the plugin. The
// faults are IVI Core's and the schema's too (ivx-hmi tests/protocol/schema_check.cpp has the same table).
func TestIntentsAreTakenWholeOrNotAtAll(t *testing.T) {
	read := func(old, new string) Installed {
		t.Helper()
		if !strings.Contains(someIntents, old) {
			t.Fatalf("the test's own: no %q", old)
		}
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "plugin.yaml"), []byte("name: feeds\nid: 6\nversion: 0.3.0\ntargets: [ivx]\nview: {title: News}\n"+strings.Replace(someIntents, old, new, 1)), 0o644)
		i, err := ReadPlugin(dir)
		if err != nil || i.Name != "feeds" {
			t.Fatalf("%q: the plugin itself is refused: %v", new, err)
		}
		return i
	}
	for _, good := range [][2]string{{"", ""}, {"  page: list\n", ""}, {"needs: [y]", "needs: []"}} {
		if i := read(good[0], good[1]); i.Intents == nil || i.IntentsFault != "" {
			t.Errorf("CONTROL: %q: %s", good[1], i.IntentsFault)
		}
	}
	long := strings.Repeat("a", 121)
	for _, bad := range [][2]string{{"page: list", "page: story"}, {"page: list", "page: none"}, {"page: list", "more: a"}, {"class: feed", "class: Feed"}, {"class: feed, ", ""},
		{"words: the news", "words: \"a\\nb\""}, {"words: the news", "words: " + long[:61]}, {"words: the news", "words: the news, typed: 201"}, {", by: c", ""},
		{"read: a_b, by: c, ", ""}, {"address: d.e", "address: d..e"}, {"address: d.e", "typed: 5"}, {"address: d.e", "other: 5"}, {"id: read", "id: Read"},
		{"of: [list, story]", "of: []"}, {"of: [list, story]", "of: [none]"}, {"label: Read", "label: " + long[:25]}, {"say: Read it.", "say: /note a"},
		{"say: Read it.", "say: " + long}, {"may: [x]", "may: [x y]"}, {"needs: [y]", "why: [a]"}, {"needs: [y]", "needs: [a, b, c, d, e, f, g, h, i]"},
		{"needs: [y]}", "needs: [y]}\n    - {id: read, of: [list], label: M, deed: tell, say: M}"}} {
		if i := read(bad[0], bad[1]); i.Intents != nil || i.IntentsFault == "" {
			t.Errorf("%q was taken", bad[1])
		}
	}
}

// A thing on a page is asked of its plugin again by its id, by a tool that only reads; gone, not to be read now and not
// answered are three things. "it" in a call is what is before them by her rules, or a question, and never the word.
func TestAThingIsReadAgainByItsIdAndItIsFilled(t *testing.T) {
	reason, asked, fails := "PLUGIN_OK", "", false
	n := &fakeNode{phase: "RADIO_STOPPED"}
	l, _, why := lifeWith(t, func(ctx context.Context, req, rep proto.Message) error {
		m := req.ProtoReflect()
		if m.Descriptor().Name() != "RadioPlay" {
			return n.ask(ctx, req, rep)
		}
		if fails {
			return errors.New("no answer")
		}
		asked = m.Get(m.Descriptor().Fields().ByName("station")).String()
		r := rep.ProtoReflect()
		d := r.Descriptor().Fields().ByName("reason")
		r.Set(d, valueOf(enumValue(d.Enum(), reason)))
		return nil
	}, nil, filepath.Dir(changed(t, "", "", "")))
	if l == nil {
		t.Fatal(why)
	}
	l.pack.byName["radio_play"].Read = true // the test plugin has no read by an id: this deed of its stands in for one
	name := l.inst.Name
	station := Subject{Class: "station", Words: "a station", Read: "radio_play", By: "station"}
	read := func(s Subject, of string) error {
		_, _, err := l.a.ReadSubject(context.Background(), of, s, "a1")
		return err
	}
	if words, address, err := l.a.ReadSubject(context.Background(), name, station, "a1"); err != nil || address != "a1" || asked != "a1" || !strings.Contains(words, "PLUGIN_OK") {
		t.Fatalf("read again: %q %q %v, asked for %q", words, address, err, asked)
	}
	reason = "PLUGIN_NO_SUCH"
	if err := read(station, name); !errors.Is(err, core.ErrGone) {
		t.Errorf("a thing that is no more: %v", err)
	}
	reason = "PLUGIN_REFUSED"
	if err := read(station, name); err == nil || errors.Is(err, core.ErrGone) {
		t.Errorf("a plugin that cannot read it now: %v", err)
	}
	reason, fails = "PLUGIN_OK", true
	if err := read(station, name); err == nil || errors.Is(err, core.ErrGone) {
		t.Errorf("a plugin that does not answer: %v", err)
	}
	fails = false
	if err := read(Subject{Read: "radio_nothing", By: "station"}, name); err == nil {
		t.Error("a tool that is not there")
	}
	if err := read(station, "nobody"); err == nil {
		t.Error("a plugin that is not there")
	}

	before, ask := core.Entry{Item: core.Item{Skill: name, Class: "station", ID: "a7"}}, ""
	l.a.cfg.Meant = func(string) (core.Entry, string) { return before, ask }
	call := func(station string) (string, string) {
		asked = ""
		st, text := l.a.Call(context.Background(), "radio_play", map[string]any{"station": station})
		return st, text
	}
	if st, text := call("It"); st != "ok" || asked != "a7" {
		t.Errorf("\"it\": %s %s, asked for %q", st, text, asked)
	}
	if st, _ := call("a3"); st != "ok" || asked != "a3" {
		t.Errorf("CONTROL: a station by its id: %s, asked for %q", st, asked)
	}
	before.Item, before.Address = core.Item{Skill: "agenda", Class: "journey", ID: "e1"}, "the old mill"
	if st, _ := call("it"); st != "ok" || asked != "the old mill" {
		t.Errorf("another plugin's thing goes by its address: %s, asked for %q", st, asked)
	}
	ask = "Ask the person which one."
	if st, text := call("it"); st == "ok" || asked != "" || !strings.Contains(text, ask) {
		t.Errorf("nothing before them: %s %q, asked for %q", st, text, asked)
	}
}

// An action that needs another plugin's tool is lacking until that plugin is there, on and alive.
func TestAnActionThatNeedsAnotherPluginIsLackingWithoutIt(t *testing.T) {
	news := &plugin{inst: Installed{Name: "feeds", Intents: &Intents{Actions: []Action{{ID: "read"}, {ID: "go", Needs: []string{"navigation_go"}}}}}}
	way := &plugin{inst: Installed{Name: "navigation"}, live: &life{}}
	a := &Agent{plugins: map[uint32]*plugin{6: news, 9: way}, byTool: map[string]*plugin{}}
	if got := a.Lacks(); !slices.Equal(got, []string{"feeds.go"}) {
		t.Errorf("not installed: %v", got)
	}
	a.byTool["navigation_go"] = way
	if got := a.Lacks(); len(got) != 0 {
		t.Errorf("it is there: %v", got)
	}
	a.off = []string{"navigation"}
	if got := a.Lacks(); len(got) != 1 {
		t.Errorf("switched off: %v", got)
	}
	a.off, way.live = nil, nil
	if got := a.Lacks(); len(got) != 1 {
		t.Errorf("its process is gone: %v", got)
	}
}
