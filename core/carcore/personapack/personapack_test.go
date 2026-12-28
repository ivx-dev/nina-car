package personapack

import (
	"os"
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
	w("plugin.yaml", "name: persona-elio\ntitle: Elio\nversion: 0.2.2\nkind: persona\ntargets: [host, android]   # where\nprovides: {persona: elio}\n")
	w("persona.yaml", "name: elio\nsaid: Elio\nstands_in: true\nnames: [Elio]\nvoice: {default: Enceladus}\n"+
		"character: persona.md\ntemperament: temperament.yaml\nface: face\nattires: {weekend: face, work: face-work}\nwake: wake/wake.yaml\n")
	w("persona.md", "# Elio\n\n{{premises.intro}}\n")
	w("temperament.yaml", "moods: {}\n")
	w("ontology.yaml", "provides: {persona: [agent]}\n")
	w("CREDIT.md", "credit\n")
	for _, f := range []string{"face", "face-work"} {
		for _, fr := range personas.Frames {
			w(f+"/"+fr+".webp", "RIFF"+fr)
		}
	}
	w("wake/wake.yaml", "model: elio.onnx\n")
	w("wake/elio.onnx", strings.Repeat("x", 4000))
	return d
}

// A persona plugin becomes a car package: its files and its faces, its wake word left out (folder and key), its targets
// the car's; what was written loads as the same persona.
func TestAPersonaPluginBecomesACarPackage(t *testing.T) {
	src := plugin(t)
	dst := filepath.Join(t.TempDir(), "persona-elio")
	m, err := Make(src, dst, 7)
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "persona-elio" || m.Version != "0.2.2" || strings.Join(m.Faces, ",") != "face,face-work" ||
		strings.Join(m.Left, ",") != "wake/" {
		t.Fatalf("made %+v", m)
	}
	if _, err := os.Stat(filepath.Join(dst, "wake")); err == nil {
		t.Fatal("the wake word is in the package")
	}
	man, _ := os.ReadFile(filepath.Join(dst, "plugin.yaml"))
	if !strings.Contains(string(man), "targets: [ivx]") || strings.Contains(string(man), "android") {
		t.Fatalf("its manifest:\n%s", man)
	}
	if !strings.Contains(string(man), "name: persona-elio\nid: 7 ") || strings.Count(string(man), "\nid:") != 1 {
		t.Fatalf("its id in the manifest:\n%s", man)
	}
	py, _ := os.ReadFile(filepath.Join(dst, "persona.yaml"))
	if strings.Contains(string(py), "wake") {
		t.Fatalf("persona.yaml keeps its wake key:\n%s", py)
	}
	b, err := personas.Load(dst)
	if err != nil || b.Name != "elio" || b.WakeWord != nil || b.Voice.Default != "Enceladus" || len(b.Attires) != 2 {
		t.Fatalf("the package loads as %+v, %v", b, err)
	}
}

// Its id is the ledger's: none is refused and leaves nothing; one the persona plugin brought is replaced, never kept beside.
func TestItsIdIsTheLedgers(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "persona-elio")
	if _, err := Make(plugin(t), dst, 0); err == nil || !strings.Contains(err.Error(), "no id") {
		t.Fatalf("no id: %v", err)
	}
	if _, err := os.Stat(dst); err == nil {
		t.Fatal("a refused package was left behind")
	}
	src := plugin(t)
	man := filepath.Join(src, "plugin.yaml")
	b, _ := os.ReadFile(man)
	if err := os.WriteFile(man, append([]byte("id: 99\n"), b...), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Make(src, dst, 11); err != nil {
		t.Fatal(err)
	}
	out, _ := os.ReadFile(filepath.Join(dst, "plugin.yaml"))
	if !strings.Contains(string(out), "\nid: 11 ") || strings.Contains(string(out), "99") || strings.Count("\n"+string(out), "\nid:") != 1 {
		t.Fatalf("its manifest:\n%s", out)
	}
}

// What is not data, or not one of its files, is refused, and nothing is left behind (CONTROL: the plugin as it is).
func TestWhatACarPackageDoesNotHoldIsRefused(t *testing.T) {
	cases := map[string]func(d string){
		"a file a car package does not hold":   func(d string) { os.WriteFile(filepath.Join(d, "run.sh"), []byte("#!"), 0o755) },
		"a folder a car package does not hold": func(d string) { os.MkdirAll(filepath.Join(d, "bin"), 0o755) },
		"a file a car package does not hold ":  func(d string) { os.WriteFile(filepath.Join(d, "face", "x.png"), nil, 0o644) },
		"neutral":                              func(d string) { os.Remove(filepath.Join(d, "face-work", "neutral.webp")) },
		"not a plain file":                     func(d string) { os.Symlink("/etc/hostname", filepath.Join(d, "CREDIT.md.link")) },
		"in a data package": func(d string) {
			os.WriteFile(filepath.Join(d, "plugin.yaml"), []byte("name: persona-elio\nkind: persona\nmodule: {wasm: x.wasm}\n"), 0o644)
		},
	}
	for want, edit := range cases {
		src := plugin(t)
		edit(src)
		dst := filepath.Join(t.TempDir(), "out")
		if _, err := Make(src, dst, 7); err == nil || !strings.Contains(err.Error(), strings.TrimSpace(want)) {
			t.Errorf("%s: %v", want, err)
		}
		if _, err := os.Stat(dst); err == nil {
			t.Errorf("%s: a refused package was left at %s", want, dst)
		}
	}
	old := MaxBytes
	MaxBytes = 10
	defer func() { MaxBytes = old }()
	if _, err := Make(plugin(t), filepath.Join(t.TempDir(), "big"), 7); err == nil || !strings.Contains(err.Error(), "past") {
		t.Errorf("past its size: %v", err)
	}
}

// Every listed persona as nina-plugins has it (NINA_PLUGINS: its checkout), each a car package that loads.
func TestTheListedPersonasPack(t *testing.T) {
	root := os.Getenv("NINA_PLUGINS")
	if root == "" {
		t.Skip("NINA_PLUGINS (a nina-plugins checkout) not set")
	}
	all, _ := filepath.Glob(filepath.Join(root, "personas", "persona-*"))
	if len(all) == 0 {
		t.Fatalf("none in %s", root)
	}
	for _, src := range all {
		n := filepath.Base(src)
		m, err := Make(src, filepath.Join(t.TempDir(), n), 7)
		if err != nil {
			t.Errorf("%s: %v", n, err)
			continue
		}
		t.Logf("%s %s: %d bytes, faces %v, left out %v", m.Name, m.Version, m.Bytes, m.Faces, m.Left)
	}
}
