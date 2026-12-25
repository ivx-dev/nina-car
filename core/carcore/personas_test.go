package carcore

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/nina-ai-dev/fsttm-live/pkg/dialogue"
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
}

func (f *fakeDialogue) SetPersona(system string, names []string, voice string) error {
	if f.fail != nil {
		return f.fail
	}
	f.system, f.names, f.voice = system, names, voice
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

// persona: a small persona package as the car installs it (no wake word), under root; character may hold slots.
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
	return newPersonaHost(d, func() string { return as }, "You are Nina, riding along in the car.", nil, path, roots, "Kore"), path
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
		!strings.Contains(d.system, carSlots["premises.intro"]) || !strings.Contains(d.system, "## In the car") {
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
	if d.system != "You are Nina, riding along in the car.\n\n"+onlyHerTools+"\n" || d.voice != "Kore" || strings.Join(d.names, ",") != "Nina" {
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
	h2 := newPersonaHost(d2, func() string { return core.Owner }, "N", nil, path, []string{root}, "")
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
	h2 := newPersonaHost(d2, func() string { return core.Owner }, "You are Nina, riding along in the car.", nil, path, []string{root}, "Kore")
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
	h2 := newPersonaHost(d2, func() string { return core.Owner }, "You are Nina.", nil, path, []string{root}, "")
	if h2.start(); face(d2) != "face-work" {
		t.Fatalf("after her start his face is %s", face(d2))
	}
	// CONTROL: a kept attire his package no longer has
	os.WriteFile(path, []byte(`{"choices":{"elio":{"attire":"gala"}}}`), 0o600)
	d3 := &fakeDialogue{}
	h3 := newPersonaHost(d3, func() string { return core.Owner }, "You are Nina.", nil, path, []string{root}, "")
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
