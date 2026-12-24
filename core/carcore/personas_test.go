package carcore

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
}

func (f *fakeDialogue) SetPersona(system string, names []string, voice string) error {
	if f.fail != nil {
		return f.fail
	}
	f.system, f.names, f.voice = system, names, voice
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
