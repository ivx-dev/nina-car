// Package personapack is a person's package for the car (PACKAGE.md): somebody who can stand in for Nina, as files alone.
// Make writes one from a persona plugin's folder (nina-plugins personas/persona-NAME); Check says whether a folder is one:
// where it is made, and in the car, of what is installed there (carcore/personas.go).
package personapack

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/nina-ai-dev/nina-core/personas"
)

// Files: the package's own files at its top. Beside them it has its faces, one folder per attire with personas.Frames, and
// its wake word: wake/wake.yaml and the model that it names.
var (
	Files = []string{"plugin.yaml", "persona.yaml", "persona.md", "temperament.yaml", "ontology.yaml", "CREDIT.md", small}
	// MaxBytes: the package whole, at most (a persona of three attires is under 2 MB today)
	MaxBytes int64 = 8 << 20
)

const (
	mostFiles = 64
	small     = "avatar.webp" // one that is no good is IVI Core's to leave out, and stops nobody
	mostAbout = 199           // bytes of a description that the marketplace's page takes (ivx manifests/ivi_core.art)
)

// Slots: the words a persona's character leaves to where it is ({{premises.intro}}…), the car's own. One not here refuses
// the persona with its name (a new slot is noticed, never spoken as braces).
var Slots = map[string]string{
	"premises.intro":     "You're riding along in the car with the people in it.",
	"premises.caring":    "Their attention belongs to the road: keep what you say short, and never ask the driver to read.",
	"premises.practical": "You read the car's state; you never control the car itself.",
}

var slot = regexp.MustCompile(`\{\{\s*([^{}]*?)\s*\}\}`)

// Fill puts the car's words into a character's slots.
func Fill(b *personas.Bundle) (string, error) {
	var missing []string
	out := slot.ReplaceAllStringFunc(b.CharacterMD, func(m string) string {
		name := slot.FindStringSubmatch(m)[1]
		w, ok := Slots[name]
		if !ok {
			missing = append(missing, name)
		}
		return w
	})
	if len(missing) > 0 {
		return "", fmt.Errorf("%s's character leaves %s to where it is, and the car has no words for it", b.Said, strings.Join(missing, ", "))
	}
	if strings.Contains(out, "{{") {
		return "", fmt.Errorf("%s's character has braces that are no slot", b.Said)
	}
	return out, nil
}

// Check reads the folder dir as a person's package of the car. What is not plain files of the kinds above, too much, able
// to run or not true to its manifest is refused.
func Check(dir string) (*personas.Bundle, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	plugin := filepath.Base(dir)
	no := func(err error) (*personas.Bundle, error) { return nil, fmt.Errorf("%s: %w", plugin, err) }
	names, err := plain(dir, true) // before anything of it is read
	if err != nil {
		return no(err)
	}
	b, err := personas.Load(dir)
	if err != nil {
		return no(err)
	}
	if !b.StandsIn {
		return no(errors.New("not a stand-in (Nina's own is the car's, not a package)"))
	}
	if err := itsOwn(b, names); err != nil {
		return no(err)
	}
	if err := manifest(b, plugin); err != nil {
		return no(err)
	}
	for _, n := range b.Names {
		if strings.EqualFold(strings.TrimSpace(n), "nina") {
			return no(errors.New("persona.yaml: Nina's name is hers"))
		}
	}
	if b.Credit == "" || !slices.Contains(names, "CREDIT.md") {
		return no(errors.New("no credit: persona.yaml's line and CREDIT.md with the terms"))
	}
	for _, n := range names {
		if strings.HasSuffix(n, ".webp") && n != small && !webp(filepath.Join(dir, n)) {
			return no(fmt.Errorf("%s: not a WebP picture", n))
		}
	}
	if _, err := Fill(b); err != nil {
		return no(err)
	}
	return b, nil
}

// plain: the files under dir, by their names from there. Refused: what is no plain file or folder, more than a package may
// have, and, with asLaid, a file that can be run.
func plain(dir string, asLaid bool) (names []string, err error) {
	var bytes int64
	err = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		r := rel(dir, p)
		i, err := d.Info()
		if err != nil {
			return err
		}
		if !i.Mode().IsRegular() {
			return fmt.Errorf("%s: not a plain file", r)
		}
		if asLaid && i.Mode()&0o111 != 0 {
			return fmt.Errorf("%s: a file that can be run", r)
		}
		if bytes += i.Size(); bytes > MaxBytes {
			return fmt.Errorf("past %d bytes", MaxBytes)
		}
		if names = append(names, r); len(names) > mostFiles {
			return fmt.Errorf("past %d files", mostFiles)
		}
		return nil
	})
	return names, err
}

// itsOwn: each of names is one that the package of b has, and what it cannot do without is there.
func itsOwn(b *personas.Bundle, names []string) error {
	known := map[string]bool{}
	for _, f := range Files {
		known[f] = true
	}
	for _, f := range faces(b) {
		for _, frame := range personas.Frames {
			known[f+"/"+frame+".webp"] = true
		}
	}
	if len(faces(b)) == 0 {
		return errors.New("no face")
	}
	if b.Wake != "" {
		if b.Wake != "wake/wake.yaml" || b.WakeWord == nil {
			return errors.New("its wake word: wake/wake.yaml and the model that it names")
		}
		model := rel(b.Dir, b.WakeWord.Model)
		if filepath.Dir(model) != "wake" || filepath.Ext(model) != ".onnx" {
			return fmt.Errorf("its wake word's model %s: a .onnx file in wake/", model)
		}
		known[b.Wake], known[model] = true, true
	}
	for _, n := range names {
		if !known[n] {
			return fmt.Errorf("%s: a file a person's package does not hold", n)
		}
	}
	return nil
}

func faces(b *personas.Bundle) []string {
	var out []string
	for _, a := range b.Attires {
		out = append(out, rel(b.Dir, a.Dir))
	}
	if b.FaceDir != "" {
		out = append(out, rel(b.Dir, b.FaceDir))
	}
	sort.Strings(out)
	return slices.Compact(out)
}

var threeNumbers = regexp.MustCompile(`^[0-9]{1,6}\.[0-9]{1,6}\.[0-9]{1,6}$`)

// None of these is in a person's manifest: it has nothing that runs, shows, or has rules (as IVI Core has it, ivx-hmi ivi-core/Plugin.cpp).
var notAPersons = []string{"module", "view", "system", "process", "hosts", "settings", "skill", "served_by", "brings"}

// manifest: plugin.yaml of b is a person's in the car, and says of itself what persona.yaml and the folder's name say.
func manifest(b *personas.Bundle, folder string) error {
	raw, err := os.ReadFile(filepath.Join(b.Dir, "plugin.yaml"))
	if err != nil {
		return err
	}
	var all map[string]any
	if err := yaml.Unmarshal(raw, &all); err != nil {
		return fmt.Errorf("plugin.yaml: %w", err)
	}
	for _, k := range notAPersons {
		if _, there := all[k]; there {
			return fmt.Errorf("plugin.yaml: %s in a person's package, which is files alone", k)
		}
	}
	var m struct {
		ID          int
		Name        string
		Version     string
		Category    string
		Description string
		Targets     []string
		Provides    map[string]string
	}
	if err := yaml.Unmarshal(raw, &m); err != nil {
		return fmt.Errorf("plugin.yaml: %w", err)
	}
	branch, _, _ := strings.Cut(m.Category, "/")
	switch {
	case m.Name != "persona-"+b.Name || m.Name != folder || len(m.Provides) != 1 || m.Provides["persona"] != b.Name:
		return fmt.Errorf("plugin.yaml: its name, its folder's and provides.persona are not those of %s", b.Name)
	case m.ID < 1 || m.ID > 65535:
		return errors.New("plugin.yaml: no id: the persona's number in IVX's ledger")
	case !threeNumbers.MatchString(m.Version):
		return errors.New("plugin.yaml: version: three numbers, 0.1.0")
	case !slices.Contains(m.Targets, "ivx"):
		return errors.New("plugin.yaml: targets does not name ivx")
	case branch != "persons":
		return errors.New("plugin.yaml: category: persons")
	case strings.TrimSpace(m.Description) == "" || len(m.Description) > mostAbout:
		return fmt.Errorf("plugin.yaml: description: who it is, the credit and the terms, in %d bytes at most", mostAbout)
	}
	return nil
}

func webp(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 12)
	_, err = io.ReadFull(f, head)
	return err == nil && string(head[:4]) == "RIFF" && string(head[8:]) == "WEBP"
}

// Made: what Make wrote.
type Made struct {
	Name, Version string
	Faces         []string // its faces' folders, as named in persona.yaml
	Bytes         int64
	Wakes         bool // it has its wake word; without one only a hand wakes it
}

// avatar: the package's small picture in Settings and in the marketplace (ivx-hmi protocol/README.md): of the face, the head
// and the shoulders of a frame of 4:5 whose head stands in the middle (nina-qt FaceView). By libwebp's own cwebp.
func avatar(face, to string) error {
	w, h, err := size(face)
	if err != nil {
		return err
	}
	side := w * 7 / 8
	out, err := exec.Command("cwebp", "-quiet", "-m", "6", "-q", "80", "-metadata", "none", "-crop", strconv.Itoa((w-side)/2), strconv.Itoa(h/50),
		strconv.Itoa(side), strconv.Itoa(side), "-resize", "128", "128", face, "-o", to).CombinedOutput()
	if err != nil {
		return fmt.Errorf("its small picture, by cwebp (the package webp): %w %s", err, out)
	}
	if i, err := os.Stat(to); err != nil || i.Size() > 16<<10 {
		return fmt.Errorf("its small picture is past 16 KiB (%v)", err)
	}
	return os.Chmod(to, 0o644)
}

// size: a lossy WebP's, from its first frame's header.
func size(path string) (w, h int, err error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, 0, err
	}
	if len(b) < 30 || string(b[8:16]) != "WEBPVP8 " {
		return 0, 0, fmt.Errorf("%s: not a plain lossy WebP", filepath.Base(path))
	}
	return int(b[26]) | int(b[27]&0x3f)<<8, int(b[28]) | int(b[29]&0x3f)<<8, nil
}

// Make writes the car package of the persona plugin at src into dst (which must not exist, and is called persona-NAME), with
// id, its number in IVX's ledger (manifests/addresses.yaml), and about, its description, where src has none for the car.
// Its small picture is src's avatar.webp, else made of its face. What Check refuses is not left behind.
func Make(src, dst string, id uint32, about string) (Made, error) {
	var m Made
	names, err := plain(src, false)
	if err != nil {
		return m, err
	}
	b, err := personas.Load(src)
	if err != nil {
		return m, err
	}
	if err := itsOwn(b, names); err != nil {
		return m, fmt.Errorf("%s: %w", b.Plugin, err)
	}
	if _, err := os.Lstat(dst); err == nil {
		return m, fmt.Errorf("%s exists", dst)
	}
	fail := func(e error) (Made, error) { os.RemoveAll(dst); return Made{}, e }
	for _, r := range names {
		n, err := copyFile(filepath.Join(src, r), filepath.Join(dst, r))
		if err != nil {
			return fail(err)
		}
		m.Bytes += n
	}
	if err := carManifest(filepath.Join(dst, "plugin.yaml"), id, about); err != nil {
		return fail(err)
	}
	if !slices.Contains(names, small) {
		if err := avatar(filepath.Join(b.FaceDir, "neutral.webp"), filepath.Join(dst, small)); err != nil {
			return fail(err)
		}
	}
	if b, err = Check(dst); err != nil {
		return fail(err)
	}
	m.Name, m.Version, m.Faces, m.Wakes = b.Plugin, b.Version, faces(b), b.WakeWord != nil
	return m, nil
}

func rel(base, p string) string {
	r, err := filepath.Rel(base, p)
	if err != nil {
		return p
	}
	return filepath.ToSlash(r)
}

func copyFile(from, to string) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return 0, err
	}
	in, err := os.Open(from)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return n, err
}

// carManifest: the plugin's manifest for the car: its id in IVX's ledger after its name (one a persona plugin brought is
// replaced: the ledger is the car's), its target the car, and its description if one is given.
func carManifest(path string, id uint32, about string) error {
	var doc yaml.Node
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := yaml.Unmarshal(b, &doc); err != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return errors.New("plugin.yaml: not a map")
	}
	key := func(k string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Value: k} }
	own := []*yaml.Node{key("id"), {Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.FormatUint(uint64(id), 10),
		LineComment: "its number in IVX's ledger (manifests/addresses.yaml)"},
		key("avatar"), key(small), key("targets"), {Kind: yaml.SequenceNode, Style: yaml.FlowStyle, Content: []*yaml.Node{key("ivx")}}}
	if about != "" {
		own = append(own, key("description"), &yaml.Node{Kind: yaml.ScalarNode, Style: yaml.DoubleQuotedStyle, Value: about})
	}
	var out []*yaml.Node
	named := false
	for top, i := doc.Content[0].Content, 0; i+1 < len(top); i += 2 {
		switch k := top[i].Value; {
		case k == "id", k == "targets", k == "avatar", k == "description" && about != "":
			continue
		default:
			out = append(out, top[i], top[i+1])
			if k == "name" {
				out, named = append(out, own...), true
			}
		}
	}
	if !named {
		return errors.New("plugin.yaml: no name")
	}
	doc.Content[0].Content = out
	text, err := yaml.Marshal(&doc)
	if err != nil {
		return err
	}
	return os.WriteFile(path, text, 0o644)
}
