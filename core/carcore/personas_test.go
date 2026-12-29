package carcore

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/nina-ai-dev/fsttm-live/pkg/dialogue"
	"github.com/nina-ai-dev/nina-car/core/carcore/personapack"
	"github.com/nina-ai-dev/nina-car/core/carcore/port"
	"github.com/nina-ai-dev/nina-core/core"
	"github.com/nina-ai-dev/nina-core/personas"
)

// fakeDialogue records what the persona switch asks of her dialogue.
type fakeDialogue struct {
	system, voice string
	names, others []string
	logs          []map[string]any
	kinds         []string
	fail          error
	voiced        int // how often a voice alone was set
	wakes         []string
	noWake        string // a model that does not load
}

func (f *fakeDialogue) SetPersona(system string, names []string, voice string) error {
	if f.fail != nil {
		return f.fail
	}
	f.system, f.names = system, names
	if voice != "" { // as the dialogue does it (fsttm-live pkg/dialogue SetPersona): "" is the voice as it is
		f.voice = voice
	}
	return nil
}
func (f *fakeDialogue) SetVoiceName(voice string) error {
	if f.fail != nil {
		return f.fail
	}
	f.voice, f.voiced = voice, f.voiced+1
	return nil
}
func (f *fakeDialogue) SetOthers(names []string) { f.others = names }
func (f *fakeDialogue) SetWakeWord(model, label string, threshold float64) error {
	if model != "" && filepath.Base(model) == f.noWake {
		return errors.New("no model")
	}
	f.wakes = append(f.wakes, fmt.Sprintf("%s %s %v", filepath.Base(model), label, threshold))
	return nil
}
func (f *fakeDialogue) Log(kind string, m map[string]any) {
	f.kinds, f.logs = append(f.kinds, kind), append(f.logs, m)
}

// last: the last event of that kind.
func (f *fakeDialogue) last(kind string) map[string]any {
	for i := len(f.kinds) - 1; i >= 0; i-- {
		if f.kinds[i] == kind {
			return f.logs[i]
		}
	}
	return nil
}

// persona: a small persona as the car reads it (no wake word: withWake), under root; character may hold slots.
func persona(t *testing.T, root, name, said, voice, character string, attires bool) string {
	t.Helper()
	d := filepath.Join(root, "persona-"+name)
	faces := []string{"face"}
	man := "name: " + name + "\nsaid: " + said + "\nstands_in: true\nnames: [" + said + "]\nvoice: {default: " + voice +
		"}\ncharacter: persona.md\ntemperament: temperament.yaml\nface: face\n"
	if attires {
		faces = append(faces, "face-work")
		man += "attires: {weekend: face, work: face-work}\n"
	}
	for _, f := range faces {
		if err := os.MkdirAll(filepath.Join(d, f), 0o755); err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(d, f, "neutral.webp"), []byte("RIFF"), 0o644)
	}
	os.WriteFile(filepath.Join(d, "plugin.yaml"), []byte("name: persona-"+name+"\nkind: persona\nversion: 0.1.0\n"), 0o644)
	os.WriteFile(filepath.Join(d, "persona.yaml"), []byte(man), 0o644)
	os.WriteFile(filepath.Join(d, "persona.md"), []byte(character), 0o644)
	os.WriteFile(filepath.Join(d, "temperament.yaml"), []byte("moods: {}\n"), 0o644)
	return d
}

const elioMD = "# Elio\n\n{{premises.intro}}\n\nYou're covering for Nina today. {{premises.caring}} {{premises.practical}}\n"

func host(t *testing.T, d *fakeDialogue, as string, roots ...string) (*personaHost, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "persona.json")
	return newPersonaHost(d, func() string { return as }, "You are Nina, riding along in the car.", nil, path, personaRoots{given: roots}, "Kore"), path
}

// The owner chooses a stand-in: its character with the car's words in its slots and the car's rules under it, its
// names, its voice; the others' names are not its own; the choice is kept; who is here is published with its face.
func TestTheOwnerChoosesWhoIsHere(t *testing.T) {
	root := t.TempDir()
	persona(t, root, "elio", "Elio", "Enceladus", elioMD, true)
	persona(t, root, "juliette", "Juliette", "Laomedeia", "# Juliette\n\n{{premises.intro}}\n", false)
	d := &fakeDialogue{}
	h, path := host(t, d, core.Owner, root)
	h.start()
	if ok, err := h.Action("persona", "elio"); !ok || err != nil {
		t.Fatalf("persona elio: %v %v", ok, err)
	}
	if strings.Contains(d.system, "{{") || !strings.Contains(d.system, "You're covering for Nina") ||
		!strings.Contains(d.system, personapack.Slots["premises.intro"]) || !strings.Contains(d.system, "## In the car") {
		t.Fatalf("his system prompt:\n%s", d.system)
	}
	if strings.Join(d.names, ",") != "Elio" || d.voice != "Enceladus" {
		t.Fatalf("names %v voice %q", d.names, d.voice)
	}
	if o := strings.Join(d.others, ","); !strings.Contains(o, "Nina") || !strings.Contains(o, "Juliette") || strings.Contains(o, "Elio") {
		t.Fatalf("the others' names %q", o)
	}
	var k kept
	b, _ := os.ReadFile(path)
	if json.Unmarshal(b, &k); k.Active != "elio" || k.NinaVoice != "Kore" {
		t.Fatalf("kept %s", b)
	}
	here := ""
	for _, e := range d.last("personas")["personas"].([]map[string]any) {
		if e["here"] == true {
			here = e["name"].(string)
			if !strings.HasSuffix(e["face"].(string), filepath.Join("persona-elio", "face")) {
				t.Errorf("his face in the car %q (his first attire's)", e["face"])
			}
		}
	}
	if here != "elio" {
		t.Fatalf("published here: %q", here)
	}
	// back to Nina: her charter as it is, her own voice given back, nothing kept active
	if _, err := h.Action("persona", "nina"); err != nil {
		t.Fatal(err)
	}
	// (her charter, and what every system prompt of the car has after it: what she can do is her tools')
	if d.system != "You are Nina, riding along in the car.\n\n"+onlyHerTools+"\n\n"+notHersToSwitch+"\n" || d.voice != "Kore" || strings.Join(d.names, ",") != "Nina" {
		t.Fatalf("Nina back: system %q voice %q names %v", d.system, d.voice, d.names)
	}
	b, _ = os.ReadFile(path)
	if k = (kept{}); json.Unmarshal(b, &k) != nil || k.Active != "" || k.NinaVoice != "Kore" {
		t.Fatalf("kept after Nina's return %s", b)
	}
}

// Who is here is the owner's choice: any other standing is refused, and nothing changes (CONTROL: the owner may).
func TestOnlyTheOwnerChooses(t *testing.T) {
	root := t.TempDir()
	persona(t, root, "elio", "Elio", "Enceladus", elioMD, false)
	d := &fakeDialogue{}
	h, path := host(t, d, "guest", root)
	ok, err := h.Action("persona", "elio")
	if !ok || err == nil || !strings.Contains(err.Error(), "owner's choice") {
		t.Fatalf("a guest's choice: %v %v", ok, err)
	}
	if d.system != "" {
		t.Fatalf("a guest changed who is here: %q", d.system)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatalf("a guest's choice was kept")
	}
	if ok, _ := h.Action("type", "hello"); ok {
		t.Fatalf("another action taken as the switch's")
	}
}

// A character whose slot the car has no words for is refused by name, never spoken as braces; a persona not installed
// is refused; a kept choice that no longer loads falls back to Nina at her start, said in her log.
func TestWhatCannotStandInIsRefusedInWords(t *testing.T) {
	root := t.TempDir()
	persona(t, root, "silas", "Silas", "Algenib", "# Silas\n\n{{premises.office_hours}}\n", false)
	d := &fakeDialogue{}
	h, path := host(t, d, core.Owner, root)
	if _, err := h.Action("persona", "silas"); err == nil || !strings.Contains(err.Error(), "premises.office_hours") {
		t.Fatalf("an unknown slot: %v", err)
	}
	if d.system != "" {
		t.Fatalf("spoken with braces: %q", d.system)
	}
	if _, err := h.Action("persona", "teodor"); err == nil {
		t.Fatal("a persona not installed was taken")
	}
	os.WriteFile(path, []byte(`{"active":"teodor","nina_voice":"Kore"}`), 0o600)
	d2 := &fakeDialogue{}
	h2 := newPersonaHost(d2, func() string { return core.Owner }, "N", nil, path, personaRoots{given: []string{root}}, "")
	h2.start()
	if e := d2.last("persona_error"); e == nil || e["instead"] != "nina" {
		t.Fatalf("a kept choice that no longer loads: %v", d2.logs)
	}
	if h2.k.NinaVoice != "Kore" {
		t.Fatalf("her own voice kept from before: %q", h2.k.NinaVoice)
	}
}

// Her car rules for a stand-in are her charter's own after its first line (who she is), word for word: one set of
// rules, whoever is here.
func TestAStandInKeepsTheCarsRules(t *testing.T) {
	lines := strings.SplitN(strings.TrimSpace(string(defaultCharter)), "\n", 2)
	first := strings.SplitN(lines[0], ". ", 2)
	rules := strings.TrimSpace(first[1] + "\n" + lines[1])
	if !strings.Contains(standinCharter, rules) {
		t.Fatalf("standin.md's car rules are not the charter's:\ncharter: %q\nstandin: %q", rules, standinCharter)
	}
}

// Packages are found as given or inside a root, only folders with a plugin.yaml.
func TestPersonaFoldersAreFoundAsGivenOrInsideARoot(t *testing.T) {
	root := t.TempDir()
	one := persona(t, root, "elio", "Elio", "Enceladus", elioMD, false)
	os.MkdirAll(filepath.Join(root, "not-a-plugin"), 0o755)
	if got := personaDirs([]string{root}); len(got) != 1 || got[0] != one {
		t.Fatalf("inside a root: %v", got)
	}
	if got := personaDirs([]string{one, ""}); len(got) != 1 || got[0] != one {
		t.Fatalf("as given: %v", got)
	}
}

// The image has one folder of plugins: the personas beside a plugin with a process. Her two readers each take their
// own from it and say nothing of the other's: the personas are no plugins of her port (no nina/), and the radio is
// nobody who could stand in.
func TestPersonasBesideAPluginInOneFolder(t *testing.T) {
	root := t.TempDir()
	persona(t, root, "elio", "Elio", "Enceladus", elioMD, false)
	if err := os.CopyFS(filepath.Join(root, "web-radio"), os.DirFS("port/testdata/web-radio")); err != nil {
		t.Fatal(err)
	}
	nina := &personas.Bundle{Manifest: personas.Manifest{Name: "nina", Said: "Nina", Names: []string{"Nina"}}}
	reg := personas.NewRegistry(nina, personaDirs([]string{root}))
	if _, err := reg.Get("elio"); err != nil || len(reg.Errors) != 0 {
		t.Fatalf("the persona: %v; said of the folder: %v", err, reg.Errors)
	}
	if _, err := reg.Get("web-radio"); err == nil {
		t.Fatal("the radio stands in for her")
	}
	found, why := port.ReadRecord([]string{root})
	if len(found) != 1 || found[0].Name != "web-radio" || len(why) != 0 {
		t.Fatalf("her port's plugins: %+v; said of the folder: %v", found, why)
	}
}

// published: the entry of one of them in the last personas event.
func published(t *testing.T, d *fakeDialogue, name string) map[string]any {
	t.Helper()
	for _, e := range d.last("personas")["personas"].([]map[string]any) {
		if e["name"] == name {
			return e
		}
	}
	t.Fatalf("%s is not published", name)
	return nil
}

func keptAt(t *testing.T, path string) kept {
	t.Helper()
	var k kept
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &k) != nil {
		t.Fatalf("kept: %v %s", err, b)
	}
	return k
}

// EACH ONE'S OWN VOICE (ivx-controller's orders for her core: "personas' voice, hold, attire"): the owner chooses a
// voice for a stand-in among her voice model's: it is kept for that one, spoken at once when that one is here and
// from the first word when it comes, and its own again when the choice is taken back. Nina's is her own voice, given
// back when she returns. CONTROLS: a voice her model does not have; nobody of that name; her dialogue refuses it
// (nothing kept); somebody who is not the owner.
func TestTheOwnerChoosesEachOnesVoice(t *testing.T) {
	root := t.TempDir()
	persona(t, root, "elio", "Elio", "Enceladus", elioMD, true)
	d := &fakeDialogue{}
	h, path := host(t, d, core.Owner, root)
	h.start()
	do := func(action, arg string) error {
		t.Helper()
		ok, err := h.Action(action, arg)
		if !ok {
			t.Fatalf("%s %q is not the switch's own", action, arg)
		}
		return err
	}
	// chosen while Nina is here: kept and published, and her dialogue hears nothing of it
	if err := do("persona_voice", "elio Puck"); err != nil {
		t.Fatal(err)
	}
	if d.voiced != 0 || keptAt(t, path).Choices["elio"].Voice != "Puck" || published(t, d, "elio")["chosen_voice"] != "Puck" {
		t.Fatalf("chosen for one who is not here: voiced %d, kept %+v, published %v", d.voiced, keptAt(t, path), published(t, d, "elio"))
	}
	if v := published(t, d, "elio")["voice"]; v != "Enceladus" {
		t.Errorf("his own voice is published as %v", v)
	}
	if err := do("persona", "elio"); err != nil || d.voice != "Puck" {
		t.Fatalf("he comes: %v, in the voice %q, want the chosen one", err, d.voice)
	}
	// chosen while he is here: at once
	if err := do("persona_voice", "elio Kore"); err != nil || d.voice != "Kore" || d.voiced != 1 {
		t.Fatalf("chosen while here: %v, voice %q, set %d times", err, d.voice, d.voiced)
	}
	// CONTROLS: nothing changes
	for arg, why := range map[string]string{"elio Nobody": "not one of her voice model's voices", "nobody Kore": "nobody"} {
		if err := do("persona_voice", arg); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("CONTROL %q: %v, want a refusal with %q", arg, err, why)
		}
	}
	d.fail = errors.New("no session")
	if err := do("persona_voice", "elio Leda"); err == nil {
		t.Error("CONTROL: her dialogue refused the voice and the choice was taken")
	}
	d.fail = nil
	if d.voice != "Kore" || d.voiced != 1 || keptAt(t, path).Choices["elio"].Voice != "Kore" || published(t, d, "elio")["chosen_voice"] != "Kore" {
		t.Fatalf("after the refusals: voice %q, set %d times, kept %+v", d.voice, d.voiced, keptAt(t, path))
	}
	// and the refused one waits nowhere: what she next keeps and tells still has the voice he speaks in
	if err := do("persona_attire", "elio work"); err != nil || keptAt(t, path).Choices["elio"].Voice != "Kore" || published(t, d, "elio")["chosen_voice"] != "Kore" {
		t.Fatalf("CONTROL: after a refused voice, the next thing kept: %v, kept %+v, published %v", err, keptAt(t, path), published(t, d, "elio"))
	}
	if err := do("persona_attire", "elio"); err != nil {
		t.Fatal(err)
	}
	// a new start of her: he is here in the chosen voice
	d2 := &fakeDialogue{}
	h2 := newPersonaHost(d2, func() string { return core.Owner }, "You are Nina, riding along in the car.", nil, path, personaRoots{given: []string{root}}, "Kore")
	if h2.start(); d2.voice != "Kore" || strings.Join(d2.names, ",") != "Elio" {
		t.Fatalf("after her start: voice %q names %v", d2.voice, d2.names)
	}
	// taken back (the card's own: a blank): his own voice, and nothing kept for him
	if err := do("persona_voice", "elio  "); err != nil || d.voice != "Enceladus" || d.voiced != 2 {
		t.Fatalf("taken back: %v, voice %q, set %d times", err, d.voice, d.voiced)
	}
	if k := keptAt(t, path); len(k.Choices) != 0 {
		t.Errorf("kept after the choice was taken back: %+v", k.Choices)
	}
	if _, chosen := published(t, d, "elio")["chosen_voice"]; chosen {
		t.Errorf("published as chosen after it was taken back: %v", published(t, d, "elio"))
	}
	// Nina's own: chosen while he is here it waits for her; she returns in it
	if err := do("persona_voice", "nina Leda"); err != nil || d.voiced != 2 {
		t.Fatalf("Nina's voice chosen while he is here: %v, set %d times", err, d.voiced)
	}
	if err := do("persona", "nina"); err != nil || d.voice != "Leda" || keptAt(t, path).NinaVoice != "Leda" || published(t, d, "nina")["chosen_voice"] != "Leda" {
		t.Fatalf("Nina back: %v, voice %q, kept %+v, published %v", err, d.voice, keptAt(t, path), published(t, d, "nina"))
	}
	if err := do("persona_voice", "nina Puck"); err != nil || d.voice != "Puck" || d.voiced != 3 {
		t.Fatalf("Nina's voice chosen while she is here: %v, voice %q, set %d times", err, d.voice, d.voiced)
	}
	// CONTROL: not the owner
	g, _ := host(t, &fakeDialogue{}, core.Guest, root)
	g.start()
	if ok, err := g.Action("persona_voice", "elio Puck"); !ok || err == nil || len(g.k.Choices) != 0 {
		t.Errorf("CONTROL: a guest chose his voice: %v %v %+v", ok, err, g.k.Choices)
	}
}

// EACH ONE'S ATTIRE (the same order): the owner chooses among a stand-in's attires; her view is told the folder of
// that attire's frames, and it is kept. CONTROLS: an attire it does not have; one with no attires; Nina (her faces
// are her view's own); a kept attire the package no longer has (the one a car gets); somebody who is not the owner.
// His voice is not touched by it.
func TestTheOwnerChoosesAStandInsAttire(t *testing.T) {
	root := t.TempDir()
	persona(t, root, "elio", "Elio", "Enceladus", elioMD, true)
	persona(t, root, "juliette", "Juliette", "Laomedeia", "# Juliette\n\n{{premises.intro}}\n", false)
	d := &fakeDialogue{}
	h, path := host(t, d, core.Owner, root)
	h.start()
	face := func(d *fakeDialogue) string { return filepath.Base(published(t, d, "elio")["face"].(string)) }
	first := published(t, d, "elio")["attire"]
	if as := strings.Join(published(t, d, "elio")["attires"].([]string), ","); as != "weekend,work" || first != "weekend" || face(d) != "face" {
		t.Fatalf("before any choice: attires %s, wears %v, face %s", as, first, face(d))
	}
	if _, any := published(t, d, "juliette")["attires"]; any {
		t.Errorf("one without attires is published with some: %v", published(t, d, "juliette"))
	}
	if ok, err := h.Action("persona_attire", "elio Work"); !ok || err != nil {
		t.Fatalf("persona_attire elio work: %v %v", ok, err)
	}
	if face(d) != "face-work" || published(t, d, "elio")["attire"] != "work" || keptAt(t, path).Choices["elio"].Attire != "work" || d.voiced != 0 {
		t.Fatalf("chosen: face %s, wears %v, kept %+v, voice set %d times", face(d), published(t, d, "elio")["attire"], keptAt(t, path), d.voiced)
	}
	for arg, why := range map[string]string{"elio gala": "not one of Elio's attires", "juliette work": "not one of Juliette's attires",
		"nina work": "not one of Nina's attires", "nobody work": "nobody"} {
		if ok, err := h.Action("persona_attire", arg); !ok || err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("CONTROL %q: %v %v, want a refusal with %q", arg, ok, err, why)
		}
	}
	if face(d) != "face-work" || keptAt(t, path).Choices["elio"].Attire != "work" {
		t.Fatalf("after the refusals: face %s, kept %+v", face(d), keptAt(t, path))
	}
	// a new start of her: still the chosen attire
	d2 := &fakeDialogue{}
	h2 := newPersonaHost(d2, func() string { return core.Owner }, "You are Nina.", nil, path, personaRoots{given: []string{root}}, "")
	if h2.start(); face(d2) != "face-work" {
		t.Fatalf("after her start his face is %s", face(d2))
	}
	// CONTROL: a kept attire his package no longer has
	os.WriteFile(path, []byte(`{"choices":{"elio":{"attire":"gala"}}}`), 0o600)
	d3 := &fakeDialogue{}
	h3 := newPersonaHost(d3, func() string { return core.Owner }, "You are Nina.", nil, path, personaRoots{given: []string{root}}, "")
	if h3.start(); face(d3) != "face" || published(t, d3, "elio")["attire"] != "weekend" {
		t.Errorf("CONTROL: a kept attire he no longer has: face %s, wears %v", face(d3), published(t, d3, "elio")["attire"])
	}
	// taken back: the one a car gets
	if ok, err := h.Action("persona_attire", "elio"); !ok || err != nil || face(d) != "face" || len(keptAt(t, path).Choices) != 0 {
		t.Fatalf("taken back: %v %v, face %s, kept %+v", ok, err, face(d), keptAt(t, path))
	}
	g, _ := host(t, &fakeDialogue{}, core.Guest, root)
	g.start()
	if ok, err := g.Action("persona_attire", "elio work"); !ok || err == nil || len(g.k.Choices) != 0 {
		t.Errorf("CONTROL: a guest chose his attire: %v %v %+v", ok, err, g.k.Choices)
	}
}

// THE PAGE'S CARD READS EACH ONE'S CHOICES in Nina Live's form (ivx-hmi plugins/settings: list[].voice, alternative,
// chosen_voice, attires, attire; voices; active), and shows the rows of what she does here: a voice and an attire,
// NOT a held mood (no stand-in's temperament runs in a car: a switch that does nothing is not offered).
func TestThePagesCardReadsEachOnesChoices(t *testing.T) {
	root := t.TempDir()
	persona(t, root, "elio", "Elio", "Enceladus", elioMD, true)
	d := &fakeDialogue{}
	h, _ := host(t, d, core.Owner, root)
	h.k.NinaVoice = ""
	h.start()
	for _, a := range []string{"persona elio", "persona_voice elio Puck", "persona_attire elio work"} {
		action, arg, _ := strings.Cut(a, " ")
		if _, err := h.Action(action, arg); err != nil {
			t.Fatalf("%s: %v", a, err)
		}
	}
	car, err := json.Marshal(d.last("personas"))
	if err != nil {
		t.Fatal(err)
	}
	live, err := personasAsLive(car)
	if err != nil {
		t.Fatal(err)
	}
	var e struct {
		List []struct {
			Name, Voice, Attire string
			Chosen              string `json:"chosen_voice"`
			Attires             []string
			Moods               []string
		}
		Active string
		Voices []string
	}
	if err := json.Unmarshal(live, &e); err != nil || len(e.List) != 2 {
		t.Fatalf("%v: %s", err, live)
	}
	nina, elio := e.List[0], e.List[1]
	if elio.Name != "elio" || elio.Voice != "Enceladus" || elio.Chosen != "Puck" || elio.Attire != "work" || strings.Join(elio.Attires, ",") != "weekend,work" {
		t.Errorf("his line for the card: %+v", elio)
	}
	if nina.Name != "nina" || nina.Voice != "default" || nina.Chosen != "" {
		t.Errorf("Nina's line for the card (no voice chosen: her voice model's own): %+v", nina)
	}
	if e.Active != "elio" || len(e.Voices) != len(dialogue.LiveVoices) || !sort.StringsAreSorted(e.Voices) {
		t.Errorf("active %q, voices %v", e.Active, e.Voices)
	}
	if strings.Contains(string(live), "moods") || strings.Contains(string(live), `"hold"`) {
		t.Errorf("the card is given moods to hold: %s", live)
	}
	names := strings.Join(does(false), ",")
	for _, want := range []string{"persona", "persona_voice", "persona_attire"} {
		if !strings.Contains(","+names+",", ","+want+",") {
			t.Errorf("she does not say that she takes %s here: %s", want, names)
		}
	}
	if strings.Contains(names, "persona_hold") {
		t.Errorf("CONTROL: she says she holds a persona's mood: %s", names)
	}
	if ok, _ := h.Action("persona_hold", "elio calm"); ok {
		t.Error("CONTROL: persona_hold is taken by the switch")
	}
}

// fakeMoods records what the persona switch asks of her core's temperaments.
type fakeMoods struct {
	calls []string
	held  map[string]string
	fail  error // of StandIn for a stand-in
}

func (f *fakeMoods) StandIn(name, path string) error {
	f.calls = append(f.calls, "stand "+name)
	if name != "" && f.fail != nil {
		return f.fail
	}
	return nil
}
func (f *fakeMoods) HoldMood(name, mood string) error {
	f.calls = append(f.calls, "hold "+name+"="+mood)
	if f.held == nil {
		f.held = map[string]string{}
	}
	f.held[name] = mood
	return nil
}
func (f *fakeMoods) HeldMood(name string) string { return f.held[name] }

// since: the calls after the first n, and how many there are now.
func (f *fakeMoods) since(n int) (string, int) { return strings.Join(f.calls[n:], ", "), len(f.calls) }

// elioTemperament: a stand-in's own temperament: the made-up one with two moods of his own (calm, bold).
var elioTemperament = strings.NewReplacer("brisk", "calm", "still", "bold").Replace(madeUpTemperament)

// WHERE HER MOODS RUN, A STAND-IN'S MOOD IS HELD (ivx-controller's orders for her core: "personas' voice, hold,
// attire"; claudia's nina-core core/standin.go): the owner holds one of a stand-in's own moods: kept for it, given to
// her core at once when it is here and when it comes; let go again. A stand-in's own temperament runs while it
// stands in, Nina's again when she is back. THE FENCE: Nina's hold is her look, her core's own: asked of her core
// whoever is here, never kept by the switch and never given again when she returns. CONTROLS: a mood that is not
// that one's; nobody of that name; a guest; a stand-in's temperament that does not load (he is here all the same,
// Nina's moods run); a car as it ships (no moods): the action is not the switch's own and no moods are told.
func TestWhereHerMoodsRunAStandInsMoodIsHeld(t *testing.T) {
	root := t.TempDir()
	dir := persona(t, root, "elio", "Elio", "Enceladus", elioMD, false)
	os.WriteFile(filepath.Join(dir, "temperament.yaml"), []byte(elioTemperament), 0o644)
	d, m := &fakeDialogue{}, &fakeMoods{}
	h, path := host(t, d, core.Owner, root)
	h.runMoods(m, temperamentFile(t, madeUpTemperament))
	h.start()
	do := func(action, arg string) error {
		t.Helper()
		ok, err := h.Action(action, arg)
		if !ok {
			t.Fatalf("%s %q is not the switch's own", action, arg)
		}
		return err
	}
	moods := func(name string) string {
		ms, _ := published(t, d, name)["moods"].([]string)
		return strings.Join(ms, ",")
	}
	if moods("nina") != "brisk,still" || moods("elio") != "bold,calm" || published(t, d, "elio")["hold"] != nil {
		t.Fatalf("the moods to hold one of: Nina's %q, his %q, held %v", moods("nina"), moods("elio"), published(t, d, "elio")["hold"])
	}
	// held for one who is not here: kept and told to her screens, her core hears of it when he comes
	_, n := m.since(0)
	if err := do("persona_hold", "elio calm"); err != nil {
		t.Fatal(err)
	}
	if got, _ := m.since(n); got != "" || keptAt(t, path).Choices["elio"].Hold != "calm" || published(t, d, "elio")["hold"] != "calm" {
		t.Fatalf("held for one who is not here: her core was asked %q, kept %+v, published %v", got, keptAt(t, path), published(t, d, "elio"))
	}
	if err := do("persona", "elio"); err != nil {
		t.Fatal(err)
	}
	got, n := m.since(n)
	if got != "stand elio, hold elio=calm" {
		t.Fatalf("he comes: her core was asked %q", got)
	}
	// while he is here: at once
	if err := do("persona_hold", "elio bold"); err != nil {
		t.Fatal(err)
	}
	if got, n = m.since(n); got != "hold elio=bold" || keptAt(t, path).Choices["elio"].Hold != "bold" {
		t.Fatalf("held while here: her core was asked %q, kept %+v", got, keptAt(t, path))
	}
	// the page's card reads each one's moods and the one held (ivx-hmi plugins/settings: p.moods, p.hold)
	if car, err := json.Marshal(d.last("personas")); err != nil {
		t.Fatal(err)
	} else if live, err := personasAsLive(car); err != nil || !strings.Contains(string(live), `"moods":["bold","calm"],"hold":"bold"`) ||
		!strings.Contains(string(live), `"moods":["brisk","still"]`) {
		t.Errorf("the card's lines: %v: %s", err, live)
	}
	// CONTROLS: nothing changes
	for arg, why := range map[string]string{"elio brisk": "not one of Elio's moods", "nina calm": "not one of Nina's moods", "nobody calm": "nobody"} {
		if err := do("persona_hold", arg); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("CONTROL %q: %v, want a refusal with %q", arg, err, why)
		}
	}
	if got, _ := m.since(n); got != "" || keptAt(t, path).Choices["elio"].Hold != "bold" {
		t.Fatalf("after the refusals: her core was asked %q, kept %+v", got, keptAt(t, path))
	}
	// THE FENCE: Nina's hold while he is here is her core's own (her look): asked of her core, kept by nobody here
	if err := do("persona_hold", "nina still"); err != nil {
		t.Fatal(err)
	}
	if got, n = m.since(n); got != "hold =still" || len(keptAt(t, path).Choices) != 1 || published(t, d, "nina")["hold"] != "still" {
		t.Fatalf("Nina's hold: her core was asked %q, kept %+v, published %v", got, keptAt(t, path), published(t, d, "nina"))
	}
	// she is back: her own temperament again, and her hold is NOT given again from here
	if err := do("persona", "nina"); err != nil {
		t.Fatal(err)
	}
	if got, n = m.since(n); got != "stand " {
		t.Fatalf("Nina back: her core was asked %q, want only that her own temperament runs", got)
	}
	// let go
	if err := do("persona_hold", "elio"); err != nil || len(keptAt(t, path).Choices) != 0 || published(t, d, "elio")["hold"] != nil {
		t.Fatalf("let go: %v, kept %+v, published %v", err, keptAt(t, path), published(t, d, "elio"))
	}
	if got, n = m.since(n); got != "" {
		t.Errorf("let go for one who is not here: her core was asked %q", got)
	}
	// CONTROL: his temperament does not load: he is here all the same, Nina's moods run, and her log says it
	m.fail = errors.New("no such file")
	if err := do("persona", "elio"); err != nil || strings.Join(d.names, ",") != "Elio" {
		t.Fatalf("CONTROL: he comes with a temperament that does not load: %v, names %v", err, d.names)
	}
	if got, _ := m.since(n); got != "stand elio, stand " || !strings.Contains(fmt.Sprint(d.last("persona_error")), "its temperament") {
		t.Errorf("CONTROL: a temperament that does not load: her core was asked %q, her log %v", got, d.last("persona_error"))
	}
	// CONTROL: a guest
	g, _ := host(t, &fakeDialogue{}, core.Guest, root)
	gm := &fakeMoods{}
	g.runMoods(gm, temperamentFile(t, madeUpTemperament))
	g.start()
	_, n = gm.since(0)
	if ok, err := g.Action("persona_hold", "elio calm"); !ok || err == nil || len(g.k.Choices) != 0 {
		t.Errorf("CONTROL: a guest held his mood: %v %v %+v", ok, err, g.k.Choices)
	}
	if got, _ := gm.since(n); got != "" {
		t.Errorf("CONTROL: a guest: her core was asked %q", got)
	}
	// CONTROL: a car as it ships
	d0 := &fakeDialogue{}
	h0, _ := host(t, d0, core.Owner, root)
	h0.start()
	if ok, _ := h0.Action("persona_hold", "elio calm"); ok || published(t, d0, "elio")["moods"] != nil || published(t, d0, "nina")["moods"] != nil {
		t.Errorf("CONTROL: where her moods do not run: taken %v, moods told %v", ok, published(t, d0, "elio"))
	}
	if strings.Contains(strings.Join(does(false), ","), "persona_hold") || !strings.Contains(strings.Join(does(true), ","), "persona_hold") {
		t.Errorf("what she says she does: without moods %v, with them %v", does(false), does(true))
	}
}

// NINA'S OWN VOICE ACROSS A START WITH A STAND-IN HERE (claudia's look in her guest of ivx-hmi 2c6d464 / nina-car
// e5941dc): her voice is her voice model's own; the owner chooses Elio, her prefs now hold his voice; her core starts
// again (a car's every ignition), Elio still here; the owner chooses Nina: she speaks in her own, not in his.
// CONTROL: before anyone stood in, her voice is the one her prefs hold.
func TestNinaComesBackInHerOwnVoiceAfterAStartWithAStandInHere(t *testing.T) {
	root := t.TempDir()
	persona(t, root, "elio", "Elio", "Enceladus", elioMD, false)
	path := filepath.Join(t.TempDir(), "persona.json")
	open := func(d *fakeDialogue, prefsVoice string) *personaHost {
		h := newPersonaHost(d, func() string { return core.Owner }, "You are Nina, riding along in the car.", nil, path, personaRoots{given: []string{root}}, prefsVoice)
		h.start()
		return h
	}
	d := &fakeDialogue{}
	h := open(d, "") // her voice model's own
	if ok, err := h.Action("persona", "elio"); !ok || err != nil {
		t.Fatalf("persona elio: %v %v", ok, err)
	}
	if d.voice != "Enceladus" {
		t.Fatalf("Elio's voice %q", d.voice)
	}
	d2 := &fakeDialogue{}
	h2 := open(d2, d.voice) // started again: her prefs hold the voice of who was here, his
	if ok, err := h2.Action("persona", "nina"); !ok || err != nil {
		t.Fatalf("persona nina: %v %v", ok, err)
	}
	if d2.voice != "" {
		t.Errorf("Nina back after a start with Elio here speaks in %q, not her own", d2.voice)
	}

	path = filepath.Join(t.TempDir(), "persona.json") // and with no start between: Elio, then Nina, in her own voice
	d4 := &fakeDialogue{}
	h4 := open(d4, "")
	h4.Action("persona", "elio")
	if h4.Action("persona", "nina"); d4.voice != "" {
		t.Errorf("Nina back from Elio, no start between, speaks in %q, not her own", d4.voice)
	}

	path = filepath.Join(t.TempDir(), "persona.json") // CONTROL: nothing kept yet, her prefs' voice is hers
	d3 := &fakeDialogue{}
	h3 := open(d3, "Kore")
	h3.Action("persona", "elio")
	if h3.Action("persona", "nina"); d3.voice != "Kore" {
		t.Errorf("CONTROL: Nina's voice before anyone stood in %q, not her prefs' Kore", d3.voice)
	}
}

// withWake gives a persona a wake word as nina-plugins has it.
func withWake(t *testing.T, dir, name string) {
	t.Helper()
	os.MkdirAll(filepath.Join(dir, "wake"), 0o755)
	os.WriteFile(filepath.Join(dir, "wake", "wake.yaml"), []byte("model: "+name+".onnx\nthreshold: 0.95\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "wake", name+".onnx"), []byte("x"), 0o644)
	f, err := os.OpenFile(filepath.Join(dir, "persona.yaml"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	f.WriteString("wake: wake/wake.yaml\n")
}

// Whoever is here is woken by its own name: in the car nothing else hears it. Nina again: her config's word; one with
// none, or whose does not load: hers too, and her log says so.
func TestWhoIsHereIsWokenByItsOwnName(t *testing.T) {
	root := t.TempDir()
	withWake(t, persona(t, root, "ada", "Ada", "Kore", "# Ada\n", false), "ada")
	withWake(t, persona(t, root, "bo", "Bo", "Puck", "# Bo\n", false), "bo")
	persona(t, root, "cy", "Cy", "Orus", "# Cy\n", false)
	d := &fakeDialogue{noWake: "bo.onnx"}
	h, _ := host(t, d, core.Owner, root)
	h.start()
	if len(d.wakes) != 0 {
		t.Errorf("at a start with Nina here her config's word is touched: %v", d.wakes)
	}
	for _, c := range []struct{ who, wake, said string }{
		{"ada", "ada.onnx ADA 0.95", ""}, {"nina", ".  0", ""}, {"ada", "ada.onnx ADA 0.95", ""},
		{"bo", ".  0", "its wake word: no model"}, {"ada", "ada.onnx ADA 0.95", ""}, {"cy", ".  0", "its wake word: none in its package"},
	} {
		d.kinds, d.logs = nil, nil
		if _, err := h.Action("persona", c.who); err != nil {
			t.Fatalf("%s: %v", c.who, err)
		}
		if got := append([]string{"nothing"}, d.wakes...)[len(d.wakes)]; got != c.wake {
			t.Errorf("%s is woken by %q, not %q", c.who, got, c.wake)
		}
		said, _ := d.last("persona_error")["err"].(string)
		if said != c.said {
			t.Errorf("%s: her log says %q, not %q", c.who, said, c.said)
		}
	}
	// kept across her starts: who was here is woken by its own name from the first moment
	h.Action("persona", "ada")
	d2 := &fakeDialogue{}
	h2 := newPersonaHost(d2, h.asksAs, "You are Nina.", nil, h.path, personaRoots{given: []string{root}}, "")
	h2.start()
	if strings.Join(d2.wakes, "|") != "ada.onnx ADA 0.95" {
		t.Errorf("after her start: %v", d2.wakes)
	}
}

// Every persona of Nina Live (NINA_PLUGINS: a nina-plugins checkout, its folder personas/ as it is) is one of the
// car's, by itself: found with no list of names, a character whose slots the car has words for, a voice her model has,
// its own wake word, a credit, and in every attire the six frames in the one shape her view's rule is made for (4:5,
// ivx-hmi nina-qt FaceView). One added there that the car cannot take fails here by name, before a car has it.
func TestEveryPersonaOfNinaLiveIsOneOfTheCars(t *testing.T) {
	root := os.Getenv("NINA_PLUGINS")
	if root == "" {
		t.Skip("NINA_PLUGINS (a nina-plugins checkout) not set")
	}
	root = filepath.Join(root, "personas")
	dirs, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	d := &fakeDialogue{}
	h, _ := host(t, d, core.Owner, root)
	for _, e := range h.why {
		t.Error(e)
	}
	all := h.reg.List()[1:]
	if len(all) == 0 || len(all) != len(dirs) {
		t.Fatalf("%d of the %d folders of %s", len(all), len(dirs), root)
	}
	for _, b := range all {
		if _, err := h.Action("persona", b.Name); err != nil {
			t.Errorf("%s: %v", b.Name, err)
			continue
		}
		if e := d.last("persona_error"); e != nil {
			t.Errorf("%s: %v", b.Name, e)
			d.kinds, d.logs = nil, nil
		}
		if !oneOf(dialogue.LiveVoices, d.voice) || b.Credit == "" {
			t.Errorf("%s: voice %q, credit %q", b.Name, d.voice, b.Credit)
		}
		for _, a := range append(b.AttireNames(), "") {
			for _, f := range personas.Frames {
				p, ok := b.FrameOf(a, f)
				if !ok {
					t.Errorf("%s %s: no frame %s", b.Name, a, f)
				} else if w, h, err := webpSize(p); err != nil || w*5-h*4 > 5 || h*4-w*5 > 5 {
					t.Errorf("%s %s %s: %dx%d, not 4:5 (%v)", b.Name, a, f, w, h, err)
				}
			}
		}
		t.Logf("%s %s: attires %v, woken by %s", b.Name, b.Version, b.AttireNames(), append([]string{"nothing"}, d.wakes...)[len(d.wakes)])
	}
}

// webpSize: a lossy WebP's size, from its first frame's header.
func webpSize(path string) (w, h int, err error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, 0, err
	}
	if len(b) < 30 || string(b[8:16]) != "WEBPVP8 " {
		return 0, 0, errors.New("not a plain lossy WebP")
	}
	return int(b[26]) | int(b[27]&0x3f)<<8, int(b[28]) | int(b[29]&0x3f)<<8, nil
}
