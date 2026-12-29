package personapack

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nina-ai-dev/nina-core/personas"
)

// plugin: a persona plugin's folder as nina-plugins has one: two attires, a wake word.
func plugin(t *testing.T) string {
	t.Helper()
	d := filepath.Join(t.TempDir(), "persona-elio")
	w := func(p, s string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(d, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(d, p), []byte(s), 0o644)
	}
	w("plugin.yaml", "name: persona-elio\ntitle: Elio\nversion: 0.2.2\nkind: persona\ncategory: persons\ntargets: [host, android]   # where\nprovides: {persona: elio}\n")
	w("persona.yaml", "name: elio\nsaid: Elio\nstands_in: true\nnames: [Elio]\nvoice: {default: Enceladus}\n"+
		"character: persona.md\ntemperament: temperament.yaml\nface: face\nattires: {weekend: face, work: face-work}\nwake: wake/wake.yaml\ncredit: made up\n")
	w("persona.md", "# Elio\n\n{{premises.intro}}\n")
	w("temperament.yaml", "moods: {}\n")
	w("ontology.yaml", "provides: {persona: [agent]}\n")
	w("CREDIT.md", "credit\n")
	w("avatar.webp", "RIFF....WEBP") // its own, so that none is made
	for _, f := range []string{"face", "face-work"} {
		for _, fr := range personas.Frames {
			w(f+"/"+fr+".webp", "RIFF....WEBP"+fr)
		}
	}
	w("wake/wake.yaml", "model: elio.onnx\n")
	w("wake/elio.onnx", strings.Repeat("x", 4000))
	return d
}

const about = "Elio stands in for Nina. Face made up; wake word CC BY-NC-SA 4.0."

// packed: that plugin's package for the car.
func packed(t *testing.T) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "persona-elio")
	if _, err := Make(plugin(t), dst, 7, about); err != nil {
		t.Fatal(err)
	}
	return dst
}

func edit(t *testing.T, file, old, new string) {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(b), old) {
		t.Fatalf("%s: %q is not in it (%v)", file, old, err)
	}
	if err := os.WriteFile(file, []byte(strings.Replace(string(b), old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A persona plugin becomes a car package: all its files, its wake word with them; in its manifest the car's id, target and
// description; what was written loads as the same persona.
func TestAPersonaPluginBecomesACarPackage(t *testing.T) {
	src, dst := plugin(t), filepath.Join(t.TempDir(), "persona-elio")
	m, err := Make(src, dst, 7, about)
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "persona-elio" || m.Version != "0.2.2" || strings.Join(m.Faces, ",") != "face,face-work" || !m.Wakes {
		t.Fatalf("made %+v", m)
	}
	man, _ := os.ReadFile(filepath.Join(dst, "plugin.yaml"))
	for _, want := range []string{"name: persona-elio\nid: 7 ", "\navatar: avatar.webp\ntargets: [ivx]\n", "\ndescription: \"" + about + "\"\n"} {
		if strings.Count(string(man), want) != 1 {
			t.Errorf("not once in its manifest: %q\n%s", want, man)
		}
	}
	if strings.Contains(string(man), "android") || strings.Count(string(man), "\nid:") != 1 {
		t.Errorf("its manifest:\n%s", man)
	}
	b, err := personas.Load(dst)
	if err != nil || b.Name != "elio" || b.WakeWord == nil || b.WakeWord.Model != filepath.Join(dst, "wake", "elio.onnx") || b.Voice.Default != "Enceladus" || len(b.Attires) != 2 {
		t.Fatalf("the package loads as %+v, %v", b, err)
	}
	if _, err := Make(src, dst, 7, about); err == nil || !strings.Contains(err.Error(), "exists") {
		t.Errorf("made over what is there: %v", err)
	}
}

// Its id is the ledger's: none is refused and leaves nothing; one the persona plugin brought is replaced, never kept beside.
func TestItsIdIsTheLedgers(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "persona-elio")
	if _, err := Make(plugin(t), dst, 0, about); err == nil || !strings.Contains(err.Error(), "no id") {
		t.Fatalf("no id: %v", err)
	}
	if _, err := os.Stat(dst); err == nil {
		t.Fatal("a refused package was left behind")
	}
	src := plugin(t)
	edit(t, filepath.Join(src, "plugin.yaml"), "name:", "id: 99\nname:")
	if _, err := Make(src, dst, 11, about); err != nil {
		t.Fatal(err)
	}
	out, _ := os.ReadFile(filepath.Join(dst, "plugin.yaml"))
	if !strings.Contains(string(out), "\nid: 11 ") || strings.Contains(string(out), "99") || strings.Count("\n"+string(out), "\nid:") != 1 {
		t.Fatalf("its manifest:\n%s", out)
	}
}

// What a person's package may not have is refused in words, one thing wrong at a time (CONTROL: the package as it is).
func TestWhatAPersonsPackageMayNotHaveIsRefused(t *testing.T) {
	if _, err := Check(packed(t)); err != nil {
		t.Fatalf("CONTROL: %v", err)
	}
	file := func(name, text string, mode os.FileMode) func(string) {
		return func(d string) {
			p := filepath.Join(d, name)
			os.MkdirAll(filepath.Dir(p), 0o755)
			os.WriteFile(p, []byte(text), 0o644)
			os.Chmod(p, mode)
		}
	}
	change := func(name, old, new string) func(string) {
		return func(d string) { edit(t, filepath.Join(d, name), old, new) }
	}
	line := func(name, text string) func(string) { return change(name, "name: ", text+"\nname: ") }
	for _, c := range []struct {
		why  string
		make func(d string)
	}{
		{"run.sh: a file a person's package does not hold", file("run.sh", "echo", 0o644)},
		{"persona.md: a file that can be run", func(d string) { os.Chmod(filepath.Join(d, "persona.md"), 0o755) }},
		{"face/x.png: a file", file("face/x.png", "", 0o644)},
		{"wake/other.onnx: a file", file("wake/other.onnx", "x", 0o644)},
		{"persona.md: not a plain file", func(d string) {
			os.Remove(filepath.Join(d, "persona.md"))
			os.Symlink("/etc/hostname", filepath.Join(d, "persona.md"))
		}},
		{"face: not a plain file", func(d string) {
			os.Rename(filepath.Join(d, "face"), d+"-face")
			os.Symlink(d+"-face", filepath.Join(d, "face"))
		}},
		{"leaves its folder", change("persona.yaml", "face: face\n", "face: ../persona-elio/../x\n")},
		{"in wake/", change("wake/wake.yaml", "elio.onnx", "../persona.md")},
		{"its wake word", func(d string) { os.Remove(filepath.Join(d, "wake/elio.onnx")) }},
		{"no neutral.webp", func(d string) { os.Remove(filepath.Join(d, "face-work/neutral.webp")) }},
		{"face/blink.webp: not a WebP", file("face/blink.webp", "GIF89a.......", 0o644)},
		{"premises.office_hours", file("persona.md", "{{premises.office_hours}}", 0o644)},
		{"some thing", file("persona.md", "{{some thing}}", 0o644)},
		{"braces that are no slot", file("persona.md", "{{ {a} }}", 0o644)},
		{"says she is Nina", file("persona.md", "I am Nina.", 0o644)},
		{"Nina's name is hers", change("persona.yaml", "names: [Elio]", "names: [Elio, nina]")},
		{"not a stand-in", change("persona.yaml", "stands_in: true", "stands_in: false")},
		{"no credit", change("persona.yaml", "credit: made up", "looks: x")},
		{"no credit", func(d string) { os.Remove(filepath.Join(d, "CREDIT.md")) }},
		{"module in a person's package", line("plugin.yaml", "module: {wasm: x.wasm}")},
		{"view in a person's package", line("plugin.yaml", "view: {qml: X}")},
		{"system in a person's package", line("plugin.yaml", "system: {memory_mb: 64}")},
		{"process in a person's package", line("plugin.yaml", "process: x")},
		{"are not those of elio", change("plugin.yaml", "{persona: elio}", "{persona: else}")},
		{"are not those of elio", change("plugin.yaml", "name: persona-elio", "name: persona-else")},
		{"no id", change("plugin.yaml", "id: 7", "id: 70000")},
		{"three numbers", change("plugin.yaml", "0.2.2", "0.2")},
		{"does not name ivx", change("plugin.yaml", "[ivx]", "[host]")},
		{"category: persons", change("plugin.yaml", "category: persons", "category: vehicle")},
		{"in 199 bytes", change("plugin.yaml", "stands in", strings.Repeat("stands in ", 20))},
		{"kind \"service\"", change("plugin.yaml", "kind: persona", "kind: service")},
	} {
		d := packed(t)
		c.make(d)
		if _, err := Check(d); err == nil || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: %v", c.why, err)
		}
	}
	d := filepath.Join(t.TempDir(), "persona-other") // its folder is another's
	if err := os.Rename(packed(t), d); err != nil {
		t.Fatal(err)
	}
	if _, err := Check(d); err == nil || !strings.Contains(err.Error(), "are not those of elio") {
		t.Errorf("in another's folder: %v", err)
	}
	d = packed(t)
	old := MaxBytes
	MaxBytes = 4000
	defer func() { MaxBytes = old }()
	if _, err := Check(d); err == nil || !strings.Contains(err.Error(), "past 4000 bytes") {
		t.Errorf("past its size: %v", err)
	}
}

// What is refused while it is made leaves nothing behind.
func TestARefusedPackageIsNotLeftBehind(t *testing.T) {
	src, dst := plugin(t), filepath.Join(t.TempDir(), "persona-elio")
	edit(t, filepath.Join(src, "persona.md"), "premises.intro", "premises.else")
	if _, err := Make(src, dst, 7, about); err == nil || !strings.Contains(err.Error(), "premises.else") {
		t.Errorf("an unknown slot: %v", err)
	}
	if _, err := Make(plugin(t), dst, 7, ""); err == nil || !strings.Contains(err.Error(), "description") {
		t.Errorf("no description: %v", err)
	}
	if _, err := os.Stat(dst); err == nil {
		t.Errorf("left at %s", dst)
	}
}

// Every listed persona as nina-plugins has it (NINA_PLUGINS: its checkout), each a car package that loads.
func TestTheListedPersonasPack(t *testing.T) {
	root := os.Getenv("NINA_PLUGINS")
	if root == "" {
		t.Skip("NINA_PLUGINS (a nina-plugins checkout) not set")
	}
	if _, err := exec.LookPath("cwebp"); err != nil {
		t.Skip("no cwebp here (the package webp)")
	}
	all, _ := filepath.Glob(filepath.Join(root, "personas", "persona-*"))
	if len(all) == 0 {
		t.Fatalf("none in %s", root)
	}
	for _, src := range all {
		n := filepath.Base(src)
		dst := filepath.Join(t.TempDir(), n)
		m, err := Make(src, dst, 7, about)
		if err != nil {
			t.Errorf("%s: %v", n, err)
			continue
		}
		if w, h, err := size(filepath.Join(dst, "avatar.webp")); err != nil || w != 128 || h != 128 {
			t.Errorf("%s: its small picture %d x %d, %v", n, w, h, err)
		}
		t.Logf("%s %s: %d bytes, faces %v, wakes by name %v", m.Name, m.Version, m.Bytes, m.Faces, m.Wakes)
	}
}
