// Package personapack makes a persona package for the car from a persona plugin's folder (nina-plugins personas/
// persona-NAME): data only, its wake word left out (a model is not data; without it only a hand wakes the persona: PACKAGE.md), and
// nothing that is not one of the files below. The marketplace's first data package (s-8e88dea6 step 2, a proposal for
// s-95a9fc30): see PACKAGE.md beside this file.
package personapack

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/nina-ai-dev/nina-core/personas"
)

// Files: the package's own files at its top; Frames (nina-core personas.Frames) are its faces' files, one folder per
// attire; Dropped: what a persona plugin has that a car package leaves out.
var (
	Files   = []string{"plugin.yaml", "persona.yaml", "persona.md", "temperament.yaml", "ontology.yaml", "CREDIT.md"}
	Dropped = []string{"wake"}
	// MaxBytes: the package whole, at most (a persona of three attires is under 2 MB today)
	MaxBytes int64 = 8 << 20
)

// Made: what Make wrote.
type Made struct {
	Name, Version string
	Faces         []string // its faces' folders, as named in persona.yaml
	Bytes         int64
	Left          []string // what was left out, by name
}

// Make writes the car package of the persona plugin at src into dst (which must not exist), with id, its number in
// IVX's ledger (manifests/addresses.yaml: every plugin of the car has one, and IVX's gate refuses a manifest without).
// It refuses a file it does not know, a face without its neutral frame, a manifest that does not load, no id, and a
// package past MaxBytes; on a refusal dst is removed.
func Make(src, dst string, id uint32) (Made, error) {
	var m Made
	if id == 0 {
		return m, errors.New("no id: the persona's number in IVX's ledger")
	}
	b, err := personas.Load(src)
	if err != nil {
		return m, err
	}
	if !b.StandsIn {
		return m, fmt.Errorf("%s: not a stand-in (Nina's own is the car's, not a package)", src)
	}
	faces := map[string]bool{}
	for _, a := range b.Attires {
		faces[rel(src, a.Dir)] = true
	}
	if b.FaceDir != "" {
		faces[rel(src, b.FaceDir)] = true
	}
	if len(faces) == 0 {
		return m, fmt.Errorf("%s: no face", b.Plugin)
	}
	frames := map[string]bool{}
	for _, f := range personas.Frames {
		frames[f+".webp"] = true
	}
	top := map[string]bool{}
	for _, f := range Files {
		top[f] = true
	}
	dropped := map[string]bool{}
	for _, f := range Dropped {
		dropped[f] = true
	}
	var copyList []string
	err = filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		r := rel(src, p)
		switch {
		case r == ".":
			return nil
		case d.IsDir() && dropped[r]:
			m.Left = append(m.Left, r+"/")
			return filepath.SkipDir
		case d.IsDir() && faces[r]:
			return nil
		case d.IsDir():
			return fmt.Errorf("%s: a folder a car package does not hold", r)
		case d.Type()&os.ModeSymlink != 0 || !d.Type().IsRegular():
			return fmt.Errorf("%s: not a plain file", r)
		case top[r], faces[filepath.Dir(r)] && frames[filepath.Base(r)]:
			copyList = append(copyList, r)
			return nil
		}
		return fmt.Errorf("%s: a file a car package does not hold", r)
	})
	if err != nil {
		return m, fmt.Errorf("%s: %w", b.Plugin, err)
	}
	for f := range faces {
		if _, err := os.Stat(filepath.Join(src, f, "neutral.webp")); err != nil {
			return m, fmt.Errorf("%s: face %s has no neutral frame", b.Plugin, f)
		}
		m.Faces = append(m.Faces, f)
	}
	sort.Strings(m.Faces)
	if _, err := os.Stat(dst); err == nil {
		return m, fmt.Errorf("%s exists", dst)
	}
	fail := func(e error) (Made, error) { os.RemoveAll(dst); return m, e }
	for _, r := range copyList {
		n, err := copyFile(filepath.Join(src, r), filepath.Join(dst, r))
		if err != nil {
			return fail(err)
		}
		if m.Bytes += n; m.Bytes > MaxBytes {
			return fail(fmt.Errorf("%s: past %d bytes", b.Plugin, MaxBytes))
		}
	}
	if err := carManifest(filepath.Join(dst, "plugin.yaml"), id); err != nil {
		return fail(err)
	}
	if err := withoutWake(filepath.Join(dst, "persona.yaml")); err != nil {
		return fail(err)
	}
	if _, err := personas.Load(dst); err != nil { // what was written loads as the persona it was
		return fail(fmt.Errorf("the package does not load: %w", err))
	}
	m.Name, m.Version = b.Plugin, b.Version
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

// carManifest: the plugin's manifest for the car: its id in IVX's ledger after its name (one a persona plugin brought
// is replaced: the ledger is the car's), its targets the car's (ivx) and no other, a data package (no module, no view,
// no system part).
func carManifest(path string, id uint32) error {
	var doc yaml.Node
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := yaml.Unmarshal(b, &doc); err != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return errors.New("plugin.yaml: not a map")
	}
	top := doc.Content[0]
	num := func() []*yaml.Node {
		return []*yaml.Node{{Kind: yaml.ScalarNode, Value: "id"}, {Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.FormatUint(uint64(id), 10),
			LineComment: "its number in IVX's ledger (manifests/addresses.yaml)"}}
	}
	named := false
	for i := 0; i+1 < len(top.Content); i += 2 {
		if top.Content[i].Value == "id" { // the plugin's own: not the car's
			top.Content = append(top.Content[:i], top.Content[i+2:]...)
			i -= 2
		}
	}
	for i := 0; i+1 < len(top.Content); i += 2 {
		if top.Content[i].Value == "name" {
			top.Content = append(top.Content[:i+2], append(num(), top.Content[i+2:]...)...)
			named = true
			break
		}
	}
	if !named {
		return errors.New("plugin.yaml: no name")
	}
	for i := 0; i+1 < len(top.Content); i += 2 {
		switch top.Content[i].Value {
		case "module", "view", "system", "process":
			return fmt.Errorf("plugin.yaml: %s in a data package", top.Content[i].Value)
		case "targets":
			top.Content[i+1] = &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle,
				Content: []*yaml.Node{{Kind: yaml.ScalarNode, Value: "ivx"}}}
			top.Content[i+1].LineComment = "the car's (a data package: no module, no view, no system part)"
		}
	}
	out, err := yaml.Marshal(&doc)
	if err != nil {
		return err
	}
	return os.WriteFile(path, out, 0o644)
}

// withoutWake: persona.yaml without its wake key (the folder is not in the package).
func withoutWake(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var keep []string
	for _, l := range strings.SplitAfter(string(b), "\n") {
		if strings.HasPrefix(l, "wake:") {
			continue
		}
		keep = append(keep, l)
	}
	return os.WriteFile(path, []byte(strings.Join(keep, "")), 0o644)
}
