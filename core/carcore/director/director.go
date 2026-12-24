// Package director holds what nina-car's core accepts as her rules (s-3e1e6e3d step 3): a plugin whose image is built
// on the car's director, judged by the image's content, never by its name, a label or a target key alone. No fallback:
// a plugin that is not one is refused in words, by name, and with none accepted her core does not start.
//
// What the car's director is comes from nina-narratives, generated (Generate, nina-car-director-expect) from its own
// build of workspaces/car at the pinned commit, and embedded (expect.json):
//
//   - Units: every ontology unit the director includes, with its key (the compiler's, in the image's lock): the car's
//     six (policy/authority, policy/driving and policy/judging, each with its facts) among them. An image whose unit is missing or
//     has another key was built with another ontology than her core's, or on another director.
//   - Hidden: the rules the car's director hides from her ontology (its include's hiding list): the lock must hide
//     them and the director's program must not have them.
//   - Rules: the rules of the car's three units: the director's program must have each.
//
// This catches a wrong build or a wrong plugin. It is no protection against somebody who writes the image: the image's
// integrity is the platform's (the read-only image, later a signature).
package director

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed expect.json
var embedded []byte

// Expect is what the car's director is (expect.json).
type Expect struct {
	Narratives string            `json:"narratives"` // the nina-narratives commit it was generated from
	Image      string            `json:"image"`      // that commit's own car image (workspaces/car), for the record
	Units      map[string]string `json:"units"`      // ontology unit (as the lock names it) → its key
	Car        []string          `json:"car"`        // the car's own units among them (named in a refusal)
	Hidden     []string          `json:"hidden"`     // rules the director hides from her ontology
	Rules      []string          `json:"rules"`      // rules of the car's three units
}

// Embedded is the expectation nina-car was built with.
func Embedded() (Expect, error) {
	var e Expect
	if err := json.Unmarshal(embedded, &e); err != nil {
		return e, fmt.Errorf("the car's director expectation: %w", err)
	}
	if len(e.Units) == 0 || len(e.Hidden) == 0 || len(e.Rules) == 0 || len(e.Car) != 2*len(carUnits) {
		return e, fmt.Errorf("the car's director expectation is incomplete (regenerate it: nina-car-director-expect)")
	}
	return e, nil
}

// Found is an accepted plugin: its name, version, its catalog root (core.Config.Root: the folder holding domains/)
// and its image.
type Found struct {
	Name, Version, Root, Image, Hash string
}

// manifest: what the car reads of a plugin's plugin.yaml.
type manifest struct {
	Name    string   `yaml:"name"`
	Version string   `yaml:"version"`
	Kind    string   `yaml:"kind"`
	Targets []string `yaml:"targets"`
	Skill   struct {
		Composition string `yaml:"composition"`
	} `yaml:"skill"`
}

// Select is the one plugin of dirs whose image the car accepts; every other plugin that carries rules is refused, its
// reasons kept by name. More than one accepted, or none: an error (no fallback, no choice made silently).
func Select(e Expect, dirs []string) (Found, []string, error) {
	var ok []Found
	var refused []string
	for _, d := range dirs {
		f, why := Check(e, d)
		switch {
		case why == nil:
			ok = append(ok, f)
		case len(why) == 1 && why[0] == notRules:
		default: // by its name and where it is: two plugins may share a name (Live's and the car's are both personality)
			label := filepath.Base(d)
			if f.Name != "" && f.Name != label {
				label = f.Name + " at " + label
			}
			refused = append(refused, fmt.Sprintf("%s: %s", label, strings.Join(why, "; ")))
		}
	}
	switch len(ok) {
	case 1:
		return ok[0], refused, nil
	case 0:
		return Found{}, refused, fmt.Errorf("no plugin of her rules is built on the car's director, so she does not start (%s)",
			orNone(refused))
	}
	var names []string
	for _, f := range ok {
		names = append(names, f.Name)
	}
	return Found{}, refused, fmt.Errorf("more than one plugin of her rules is built on the car's director (%s): one only", strings.Join(names, ", "))
}

func orNone(xs []string) string {
	if len(xs) == 0 {
		return "none installed"
	}
	return strings.Join(xs, " | ")
}

const notRules = "carries no rules"

// Check judges one plugin folder: nil reasons when the car accepts it.
func Check(e Expect, dir string) (Found, []string) {
	var m manifest
	b, err := os.ReadFile(filepath.Join(dir, "plugin.yaml"))
	if err != nil {
		return Found{}, []string{"no plugin.yaml"}
	}
	if err := yaml.Unmarshal(b, &m); err != nil {
		return Found{}, []string{"plugin.yaml: " + err.Error()}
	}
	if m.Skill.Composition == "" {
		return Found{}, []string{notRules}
	}
	f := Found{Name: m.Name, Version: m.Version}
	var why []string
	if !slices.Contains(m.Targets, "ivx") {
		why = append(why, fmt.Sprintf("not for the car (targets %v)", m.Targets))
	}
	comp := filepath.Join(dir, filepath.FromSlash(m.Skill.Composition))
	domains := filepath.Dir(comp)
	f.Root = filepath.Dir(domains)
	if filepath.Base(domains) != "domains" {
		return f, append(why, "its composition is not in a domains folder: "+m.Skill.Composition)
	}
	img, hash, err := golden(domains)
	if err != nil {
		return f, append(why, err.Error())
	}
	f.Image, f.Hash = img, hash
	why = append(why, judge(e, img)...)
	if len(why) > 0 {
		return f, why
	}
	return f, nil
}

var hashLine = regexp.MustCompile(`^([0-9a-f]{12})\b`)

// golden: the image its image.golden names (the first line that is a hash), built and shipped in domains/build.
func golden(domains string) (string, string, error) {
	b, err := os.ReadFile(filepath.Join(domains, "image.golden"))
	if err != nil {
		return "", "", fmt.Errorf("no image.golden")
	}
	for _, l := range strings.Split(string(b), "\n") {
		if m := hashLine.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
			hits, _ := filepath.Glob(filepath.Join(domains, "build", "*.image.v-"+m[1]))
			if len(hits) != 1 {
				return "", m[1], fmt.Errorf("its image v-%s is not shipped built", m[1])
			}
			return hits[0], m[1], nil
		}
	}
	return "", "", fmt.Errorf("image.golden names no image")
}

type lock struct {
	Members map[string]struct {
		Includes []struct {
			Name   string   `json:"name"`
			Key    string   `json:"key"`
			Hiding []string `json:"hiding"`
		} `json:"includes"`
	} `json:"members"`
}

// judge: what is wrong with an image's director against the car's, as sentences.
func judge(e Expect, img string) []string {
	var l lock
	b, err := os.ReadFile(filepath.Join(img, "image.lock"))
	if err != nil {
		return []string{"its image has no lock"}
	}
	if err := json.Unmarshal(b, &l); err != nil {
		return []string{"its image's lock: " + err.Error()}
	}
	d, ok := l.Members["director"]
	if !ok {
		return []string{"its image has no director"}
	}
	keys, hiding := map[string]string{}, map[string]bool{}
	for _, in := range d.Includes {
		keys[in.Name] = in.Key
		for _, h := range in.Hiding {
			hiding[h] = true
		}
	}
	var why []string
	var lacking, other []string
	for _, u := range e.Car {
		if keys[u] == "" {
			lacking = append(lacking, u)
		}
	}
	if len(lacking) > 0 {
		why = append(why, "its director is not the car's: it includes none of "+strings.Join(lacking, ", "))
	}
	for u, k := range e.Units {
		if keys[u] != "" && keys[u] != k {
			other = append(other, u)
		} else if keys[u] == "" && !slices.Contains(lacking, u) {
			other = append(other, u+" (missing)")
		}
	}
	if len(other) > 0 {
		sort.Strings(other)
		if len(other) > 4 {
			other = append(other[:4], fmt.Sprintf("and %d more", len(other)-4))
		}
		why = append(why, "it was built with another ontology than her core's: "+strings.Join(other, ", "))
	}
	var shown []string
	for _, h := range e.Hidden {
		if !hiding[h] {
			shown = append(shown, h)
		}
	}
	if len(shown) > 0 {
		why = append(why, "its director does not hide "+strings.Join(shown, ", "))
	}
	rules, err := ruleNames(filepath.Join(img, "members", "director", "sidecar.json"))
	if err != nil {
		return append(why, err.Error())
	}
	var miss, kept []string
	for _, r := range e.Rules {
		if !rules[r] {
			miss = append(miss, r)
		}
	}
	for _, h := range e.Hidden {
		if rules[h] {
			kept = append(kept, h)
		}
	}
	if len(miss) > 0 {
		why = append(why, "its director lacks the car's rules: "+strings.Join(miss, " "))
	}
	if len(kept) > 0 {
		why = append(why, "its director has rules the car's hides: "+strings.Join(kept, " "))
	}
	return why
}

func ruleNames(path string) (map[string]bool, error) {
	var side struct {
		Rules []json.RawMessage `json:"rules"`
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("its director's program is not readable")
	}
	if err := json.Unmarshal(b, &side); err != nil {
		return nil, fmt.Errorf("its director's program: %v", err)
	}
	out := map[string]bool{}
	for _, r := range side.Rules {
		var name string
		if json.Unmarshal(r, &name) != nil {
			var o struct {
				Name string `json:"name"`
			}
			json.Unmarshal(r, &o)
			name = o.Name
		}
		if name != "" {
			out[name] = true
		}
	}
	return out, nil
}

var ruleDecl = regexp.MustCompile(`(?m)^\s*([a-z][a-z0-9_]*)\s*\[[a-z]+\]\s*:`)

// carUnits: the car's three units, each with its facts, as the director's lock names them. judging: her classes a
// deed of which is judged before her director (her host does none of them while nothing judges it; part (d) of the
// bar on the cabin's first deed).
var carUnits = []string{"policy/authority/", "policy/driving/", "policy/judging/"}

// Generate reads what the car's director is from nina-narratives (its three units' sources) and from its own build of
// workspaces/car (img: the built image's folder, built by metisc from that checkout).
func Generate(narratives, img, rev string) (Expect, error) {
	e := Expect{Narratives: rev, Image: strings.TrimPrefix(filepath.Ext(img), ".v-"), Units: map[string]string{}}
	if i := strings.LastIndex(filepath.Base(img), ".v-"); i >= 0 {
		e.Image = filepath.Base(img)[i+3:]
	}
	var l struct {
		Members map[string]struct {
			Includes []struct {
				Name, Path, Key string
				Hiding          []string
			} `json:"includes"`
		} `json:"members"`
	}
	b, err := os.ReadFile(filepath.Join(img, "image.lock"))
	if err != nil {
		return e, err
	}
	if err := json.Unmarshal(b, &l); err != nil {
		return e, err
	}
	d, ok := l.Members["director"]
	if !ok {
		return e, fmt.Errorf("%s: no director", img)
	}
	for _, in := range d.Includes {
		if in.Name == "ontology/ontology.llp" {
			e.Hidden = append(e.Hidden, in.Hiding...)
		}
		if in.Name == "ontology/ontology.llp" || strings.Contains(filepath.ToSlash(in.Path), "/ontology/") {
			e.Units[in.Name] = in.Key
			for _, c := range carUnits {
				if strings.Contains(in.Name, c) {
					e.Car = append(e.Car, in.Name)
				}
			}
		}
	}
	sort.Strings(e.Car)
	sort.Strings(e.Hidden)
	if len(e.Car) != 2*len(carUnits) {
		return e, fmt.Errorf("%s: the car's units in its director's lock are %v, not %d", img, e.Car, 2*len(carUnits))
	}
	if len(e.Hidden) == 0 {
		return e, fmt.Errorf("%s: its director hides nothing of her ontology: it is not the car's", img)
	}
	seen := map[string]bool{}
	for _, u := range []string{"ontology/policy/authority/authority.llp", "ontology/policy/driving/driving.llp", "ontology/policy/judging/judging.llp"} {
		src, err := os.ReadFile(filepath.Join(narratives, u))
		if err != nil {
			return e, err
		}
		names := ruleDecl.FindAllStringSubmatch(string(src), -1)
		if len(names) == 0 {
			return e, fmt.Errorf("no rule read from %s", u)
		}
		for _, n := range names {
			if !seen[n[1]] {
				seen[n[1]] = true
				e.Rules = append(e.Rules, n[1])
			}
		}
	}
	sort.Strings(e.Rules)
	if why := judge(e, img); len(why) > 0 { // its own build passes its own expectation
		return e, fmt.Errorf("%s fails what was read from it: %s", img, strings.Join(why, "; "))
	}
	return e, nil
}
