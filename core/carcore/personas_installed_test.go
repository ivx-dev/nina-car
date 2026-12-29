package carcore

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nina-ai-dev/nina-car/core/carcore/personapack"
	"github.com/nina-ai-dev/nina-core/core"
)

// installs lays a person's package under root as the marketplace has it: personapack.Check takes it.
func installs(t *testing.T, root, name, said, voice string) string {
	t.Helper()
	d := filepath.Join(root, "persona-"+name)
	w := func(p, s string) {
		p = filepath.Join(d, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w("plugin.yaml", "name: persona-"+name+"\nid: 7\nkind: persona\nversion: 0.1.0\ncategory: persons\ndescription: Made up.\ntargets: [ivx]\nprovides: {persona: "+name+"}\n")
	w("persona.yaml", "name: "+name+"\nsaid: "+said+"\nstands_in: true\nnames: ["+said+"]\nvoice: {default: "+voice+"}\ncharacter: persona.md\n"+
		"temperament: temperament.yaml\nface: face\nwake: wake/wake.yaml\ncredit: made up\n")
	w("persona.md", "# "+said+"\n\n{{premises.intro}}\n")
	w("temperament.yaml", "moods: {}\n")
	w("CREDIT.md", "made up\n")
	w("face/neutral.webp", "RIFF....WEBP")
	w("wake/wake.yaml", "model: "+name+".onnx\nthreshold: 0.5\n")
	w("wake/"+name+".onnx", "x")
	return d
}

func inCar(d *fakeDialogue, path string, roots ...string) *personaHost {
	h := newPersonaHost(d, func() string { return core.Owner }, "You are Nina.", nil, path, personaRoots{installed: roots}, "Kore")
	h.start()
	return h
}

// whoIs: who is published as here, who can be, and who is waited for.
func whoIs(d *fakeDialogue) (here, can, waits string) {
	e := d.last("personas")
	var all []string
	for _, p := range e["personas"].([]map[string]any) {
		all = append(all, p["name"].(string))
		if p["here"] == true {
			here += p["name"].(string)
		}
	}
	waits, _ = e["waits_for"].(string)
	return here, strings.Join(all, ","), waits
}

func expects(t *testing.T, d *fakeDialogue, when, here, can, waits string) {
	t.Helper()
	if h, c, w := whoIs(d); h != here || c != can || w != waits {
		t.Fatalf("%s: here %q, can be here %q, waited for %q; want %q, %q, %q", when, h, c, w, here, can, waits)
	}
}

// Installed while she runs, a person can be chosen; removed, the one who is here gives way to Nina, wholly and in her own
// voice, and the choice stays: installed again, that one is here again. Nobody who is here is touched by another's coming.
func TestAPersonIsInstalledAndRemovedWhileSheRuns(t *testing.T) {
	root, path, d := t.TempDir(), filepath.Join(t.TempDir(), "persona.json"), &fakeDialogue{}
	h := inCar(d, path, root)
	again := func() { h.again(h.roots.look()) }
	expects(t, d, "with none installed", "nina", "nina", "")
	installs(t, root, "elio", "Elio", "Enceladus")
	again()
	expects(t, d, "installed", "nina", "nina,elio", "")
	if d.system != "" || strings.Join(d.others, ",") != "Elio" {
		t.Fatalf("Nina is touched by it: %q; the others' names %v", d.system, d.others)
	}
	if _, err := h.Action("persona", "elio"); err != nil {
		t.Fatal(err)
	}
	expects(t, d, "chosen", "elio", "nina,elio", "")
	wakes := len(d.wakes)
	installs(t, root, "juliette", "Juliette", "Laomedeia")
	again()
	expects(t, d, "another installed", "elio", "nina,elio,juliette", "")
	if len(d.wakes) != wakes || strings.Join(d.others, ",") != "Nina,Juliette" {
		t.Fatalf("who is here is put here anew: %v; the others' names %v", d.wakes, d.others)
	}

	os.RemoveAll(filepath.Join(root, "persona-elio"))
	again()
	expects(t, d, "removed", "nina", "nina,juliette", "elio")
	if !strings.HasPrefix(d.system, "You are Nina.") || strings.Join(d.names, ",") != "Nina" || d.voice != "Kore" || d.wakes[len(d.wakes)-1] != ".  0" {
		t.Fatalf("Nina is not wholly here: %q %v %q %v", d.system, d.names, d.voice, d.wakes)
	}
	if keptAt(t, path).Active != "elio" {
		t.Fatalf("the choice is not kept: %+v", keptAt(t, path))
	}
	d2 := &fakeDialogue{} // and over a new start of her
	h2 := inCar(d2, path, root)
	expects(t, d2, "started without the one chosen", "nina", "nina,juliette", "elio")
	installs(t, root, "elio", "Elio", "Enceladus")
	h2.again(h2.roots.look())
	expects(t, d2, "installed again", "elio", "nina,elio,juliette", "")
	if d2.voice != "Enceladus" || strings.Join(d2.names, ",") != "Elio" {
		t.Fatalf("he is back as %v in %q", d2.names, d2.voice)
	}
	os.RemoveAll(filepath.Join(root, "persona-elio"))
	h2.again(h2.roots.look())
	if _, err := h2.Action("persona", "nina"); err != nil { // Nina chosen: nobody is waited for
		t.Fatal(err)
	}
	expects(t, d2, "Nina chosen", "nina", "nina,juliette", "")
}

// Switched off, the one who is here gives way to Nina and nobody can choose that one; the choice stays, and switched on
// again that one is here again: all of it at the looks of follow, within two of them.
func TestAPersonIsSwitchedOffAndOn(t *testing.T) {
	root, path, d := t.TempDir(), filepath.Join(t.TempDir(), "persona.json"), &fakeDialogue{}
	installs(t, root, "elio", "Elio", "Enceladus")
	installs(t, root, "juliette", "Juliette", "Laomedeia")
	off := ""
	h := newPersonaHost(d, func() string { return core.Owner }, "You are Nina.", nil, path,
		personaRoots{installed: []string{root}, off: func(name string) bool { return name == off }}, "Kore")
	h.start()
	if _, err := h.Action("persona", "elio"); err != nil {
		t.Fatal(err)
	}
	var last map[string]string
	twice := func() { last = h.lookAgain(h.lookAgain(last)) }
	twice()
	off = "persona-juliette"
	twice()
	expects(t, d, "another is off", "elio", "nina,elio", "")
	off = "persona-elio"
	twice()
	expects(t, d, "off", "nina", "nina,juliette", "elio")
	if d.voice != "Kore" || keptAt(t, path).Active != "elio" {
		t.Fatalf("Nina speaks as %q, and the choice is %q", d.voice, keptAt(t, path).Active)
	}
	if _, err := h.Action("persona", "elio"); err == nil {
		t.Error("one who is off is chosen")
	}
	expects(t, d, "asked for while off", "nina", "nina,juliette", "elio")
	off = ""
	twice()
	expects(t, d, "on again", "elio", "nina,elio,juliette", "")
	if d.voice != "Enceladus" {
		t.Fatalf("on again he speaks as %q", d.voice)
	}
}

// An update of the one who is here comes at once: the character and the wake word as they are now. Broken by it: Nina, until
// a good one comes.
func TestAnUpdateOfWhoIsHereComesAtOnce(t *testing.T) {
	root, d := t.TempDir(), &fakeDialogue{}
	dir := installs(t, root, "elio", "Elio", "Enceladus")
	h := inCar(d, filepath.Join(t.TempDir(), "persona.json"), root)
	if _, err := h.Action("persona", "elio"); err != nil {
		t.Fatal(err)
	}
	md := filepath.Join(dir, "persona.md")
	os.WriteFile(md, []byte("# Elio, the second\n"), 0o644)
	h.again(h.roots.look())
	expects(t, d, "updated", "elio", "nina,elio", "")
	if !strings.Contains(d.system, "Elio, the second") || len(d.wakes) != 2 {
		t.Fatalf("not as he is now: %q %v", d.system, d.wakes)
	}
	os.WriteFile(md, []byte("{{premises.moon}}"), 0o644)
	h.again(h.roots.look())
	expects(t, d, "broken", "nina", "nina", "elio")
	os.WriteFile(md, []byte("# Elio, the third\n"), 0o644)
	h.again(h.roots.look())
	expects(t, d, "mended", "elio", "nina,elio", "")
}

// Her dialogue refuses him halfway: whoever was here is wholly here again.
func TestAChoiceRefusedHalfwayLeavesWhoWasHere(t *testing.T) {
	root := t.TempDir()
	installs(t, root, "elio", "Elio", "Enceladus")
	d := &fakeDialogue{}
	h := inCar(d, filepath.Join(t.TempDir(), "persona.json"), root)
	h.d = &halfway{fakeDialogue: d, voice: "Enceladus"}
	if _, err := h.Action("persona", "elio"); err == nil {
		t.Fatal("taken")
	}
	h.publish()
	expects(t, d, "refused", "nina", "nina,elio", "")
	if strings.Join(d.names, ",") != "Nina" || !strings.HasPrefix(d.system, "You are Nina.") {
		t.Fatalf("Nina speaks as %v: %q", d.names, d.system)
	}
}

// halfway: a dialogue that takes a character and refuses its voice.
type halfway struct {
	*fakeDialogue
	voice string
}

func (f *halfway) SetPersona(system string, names []string, voice string) error {
	f.fakeDialogue.SetPersona(system, names, "")
	if voice == f.voice {
		return errors.New("no voice")
	}
	return nil
}

// Two of one name: the first is taken: those given, the image's, the installed, by the folder's name in each. A broken one
// is left out, said once, and holds nobody back.
func TestOneNameIsOnePersonAndABrokenOneIsLeftOut(t *testing.T) {
	image, added, given := t.TempDir(), t.TempDir(), t.TempDir()
	first := installs(t, image, "elio", "Elio", "Enceladus")
	installs(t, added, "elio", "Elio", "Puck")
	installs(t, added, "eliotwo", "Elio", "Puck")      // another name, and called the same
	installs(t, added, "notnina", "Nina", "Puck")      // nobody is called what she is
	installs(t, added, "juliette", "Juliette", "Kore") // CONTROL
	installs(t, added, "mute", "Mute", "Nobody")
	os.Chmod(filepath.Join(installs(t, added, "runs", "Runs", "Kore"), "persona.md"), 0o755)
	if err := os.Symlink(first, filepath.Join(added, "persona-link")); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(filepath.Join(added, "web-radio"), os.DirFS("port/testdata/web-radio")); err != nil {
		t.Fatal(err)
	}
	d := &fakeDialogue{}
	h := inCar(d, filepath.Join(t.TempDir(), "persona.json"), image, added)
	expects(t, d, "at her start", "nina", "nina,elio,juliette", "")
	if b, _ := h.reg.Get("elio"); b.Dir != first {
		t.Errorf("elio is %s, not the image's", b.Dir)
	}
	said := func() (n int, all string) {
		for i, k := range d.kinds {
			if k == "persona_error" {
				n++
				all += d.logs[i]["err"].(string) + "\n"
			}
		}
		return n, all
	}
	n, all := said()
	for _, want := range []string{"persona-elio: the name elio is taken: " + first, "persona-eliotwo: the name Elio is taken", "persona-notnina: ", "\"Nobody\" is not one of her voice model's",
		"persona-runs: persona.md: a file that can be run", "persona-link: .: not a plain file"} {
		if !strings.Contains(all, want) {
			t.Errorf("not said: %q in\n%s", want, all)
		}
	}
	if n != 6 {
		t.Errorf("said %d times, not 6:\n%s", n, all)
	}
	installs(t, added, "silas", "Silas", "Algenib")
	if h.again(h.roots.look()); true {
		if now, _ := said(); now != n {
			t.Errorf("said again: %d times", now)
		}
	}
	d2 := &fakeDialogue{} // those that -personas names go before
	persona(t, given, "elio", "Elio", "Enceladus", elioMD, false)
	h2 := newPersonaHost(d2, h.asksAs, "You are Nina.", nil, h.path, personaRoots{given: []string{given}, installed: []string{image, added}}, "")
	if b, _ := h2.reg.Get("elio"); b == nil || filepath.Dir(b.Dir) != given {
		t.Errorf("elio is %+v, not the given one", b)
	}
}

// seen: a fakeDialogue that another goroutine asks.
type seen struct {
	mu sync.Mutex
	fakeDialogue
}

func (s *seen) Log(kind string, m map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fakeDialogue.Log(kind, m)
}

// A folder that is still being laid is not read; one that is there is found by itself.
func TestAFolderIsReadWhenItIsLaidWhole(t *testing.T) {
	root, d := t.TempDir(), &seen{}
	h := newPersonaHost(d, func() string { return core.Owner }, "You are Nina.", nil, filepath.Join(t.TempDir(), "persona.json"), personaRoots{installed: []string{root}}, "Kore")
	h.start()
	whole, laid := installs(t, t.TempDir(), "elio", "Elio", "Enceladus"), filepath.Join(root, "persona-elio")
	last := h.lookAgain(nil)
	for _, f := range []string{"plugin.yaml", "persona.yaml", "persona.md", "temperament.yaml", "CREDIT.md", "face/neutral.webp", "wake/wake.yaml", "wake/elio.onnx"} {
		b, err := os.ReadFile(filepath.Join(whole, f))
		if err != nil {
			t.Fatal(err)
		}
		os.MkdirAll(filepath.Dir(filepath.Join(laid, f)), 0o755)
		os.WriteFile(filepath.Join(laid, f), b, 0o644)
		last = h.lookAgain(last)
	}
	if e := d.last("persona_error"); e != nil {
		t.Fatalf("read while it was laid: %v", e)
	}
	expects(t, &d.fakeDialogue, "just laid", "nina", "nina", "")
	ctx, stop := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() { h.follow(ctx, 10*time.Millisecond); close(ended) }()
	defer func() { stop(); <-ended }()
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		d.mu.Lock()
		_, can, _ := whoIs(&d.fakeDialogue)
		d.mu.Unlock()
		if can == "nina,elio" {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("not found: %s", can)
		}
	}
}

// The settings page is told whose face it is and who is waited for.
func TestThePageIsToldWhoIsWaitedFor(t *testing.T) {
	root, path, d := t.TempDir(), filepath.Join(t.TempDir(), "persona.json"), &fakeDialogue{}
	installs(t, root, "elio", "Elio", "Enceladus")
	os.WriteFile(path, []byte(`{"active":"teodor"}`), 0o600)
	inCar(d, path, root)
	car, _ := json.Marshal(d.last("personas"))
	live, err := personasAsLive(car)
	if err != nil || !strings.Contains(string(live), `"waits_for":"teodor"`) || !strings.Contains(string(live), `"credit":"made up"`) || !strings.Contains(string(live), `"active":"nina"`) ||
		!strings.Contains(string(live), `"picture":"/-/face/elio/face"`) || strings.Contains(string(live), root) {
		t.Fatalf("%v: %s", err, live)
	}
}

// Every person of nina-plugins, made into its package, is one of the car's as it is installed.
func TestEveryPersonaOfNinaLiveIsOneOfTheCarsAsInstalled(t *testing.T) {
	src := os.Getenv("NINA_PLUGINS")
	if src == "" {
		t.Skip("NINA_PLUGINS (a nina-plugins checkout) not set")
	}
	if _, err := exec.LookPath("cwebp"); err != nil {
		t.Skip("no cwebp here (the package webp)")
	}
	all, _ := filepath.Glob(filepath.Join(src, "personas", "persona-*"))
	root := t.TempDir()
	for i, dir := range all {
		if _, err := personapack.Make(dir, filepath.Join(root, filepath.Base(dir)), uint32(7+i), "Made for a test."); err != nil {
			t.Fatal(err)
		}
	}
	d := &fakeDialogue{}
	h := inCar(d, filepath.Join(t.TempDir(), "persona.json"), root)
	if e := d.last("persona_error"); e != nil || len(all) == 0 || len(h.reg.List()) != 1+len(all) {
		t.Fatalf("%d of %d: %v", len(h.reg.List())-1, len(all), e)
	}
	for _, b := range h.reg.List()[1:] {
		if _, err := h.Action("persona", b.Name); err != nil || d.last("persona_error") != nil {
			t.Errorf("%s: %v %v", b.Name, err, d.last("persona_error"))
		}
	}
}
