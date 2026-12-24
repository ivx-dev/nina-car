package director

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// plugin writes a plugin folder whose shipped image's director is as the edits make it, starting from the car's
// (every expected unit and key, the hiding list, the car's rules); kind of what an installed plugin is.
func plugin(t *testing.T, e Expect, name string, targets string, edit func(includes *[]map[string]any, rules *[]string)) string {
	t.Helper()
	d := filepath.Join(t.TempDir(), name)
	img := filepath.Join(d, "domains", "build", "car.image.v-0123456789ab")
	os.MkdirAll(filepath.Join(img, "members", "director"), 0o755)
	os.WriteFile(filepath.Join(d, "plugin.yaml"), []byte("name: "+name+"\nversion: 0.1.0\nkind: knowledge\ntargets: "+targets+
		"\nskill:\n  composition: domains/composition.yaml\n"), 0o644)
	os.WriteFile(filepath.Join(d, "domains", "composition.yaml"), []byte("specialists: []\n"), 0o644)
	os.WriteFile(filepath.Join(d, "domains", "image.golden"), []byte("# a comment\n0123456789ab built here\n"), 0o644)
	var includes []map[string]any
	for u, k := range e.Units {
		in := map[string]any{"name": u, "key": k}
		if u == "ontology/ontology.llp" {
			in["hiding"] = e.Hidden
		}
		includes = append(includes, in)
	}
	rules := append([]string{"some_rule_of_hers"}, e.Rules...)
	if edit != nil {
		edit(&includes, &rules)
	}
	lock, _ := json.Marshal(map[string]any{"members": map[string]any{"director": map[string]any{"includes": includes}}})
	os.WriteFile(filepath.Join(img, "image.lock"), lock, 0o644)
	var rs []any
	for i, r := range rules {
		if i%2 == 0 {
			rs = append(rs, map[string]any{"name": r})
		} else {
			rs = append(rs, r)
		}
	}
	side, _ := json.Marshal(map[string]any{"rules": rs})
	os.WriteFile(filepath.Join(img, "members", "director", "sidecar.json"), side, 0o644)
	return d
}

func expect(t *testing.T) Expect {
	t.Helper()
	e, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func refused(t *testing.T, e Expect, dir, want string) {
	t.Helper()
	_, why := Check(e, dir)
	if why == nil || !strings.Contains(strings.Join(why, "; "), want) {
		t.Errorf("%s: want %q, got %v", filepath.Base(dir), want, why)
	}
}

// The embedded expectation is the car's director as nina-narratives builds it: six car units, five hidden rules,
// eleven rules of the three units (as built_on.py read them on the same commit).
func TestTheEmbeddedExpectationIsTheCarsDirector(t *testing.T) {
	e := expect(t)
	if len(e.Car) != 6 || len(e.Hidden) != 5 || len(e.Rules) != 11 || e.Units["ontology/ontology.llp"] == "" {
		t.Fatalf("expect.json: car %v hidden %v rules %d units %d", e.Car, e.Hidden, len(e.Rules), len(e.Units))
	}
}

// An image built on the car's director is accepted, with its root (the folder holding domains/) and its image.
func TestTheCarsImageIsAccepted(t *testing.T) {
	e := expect(t)
	d := plugin(t, e, "personality", "[ivx]", nil)
	f, why := Check(e, d)
	if why != nil || f.Name != "personality" || f.Root != d || f.Hash != "0123456789ab" {
		t.Fatalf("accepted %+v, %v", f, why)
	}
}

// Each way of not being built on the car's director is refused, in words (CONTROL: the car's, above).
func TestWhatIsNotBuiltOnTheCarsDirectorIsRefused(t *testing.T) {
	e := expect(t)
	drop := func(name string) func(*[]map[string]any, *[]string) {
		return func(in *[]map[string]any, _ *[]string) {
			var keep []map[string]any
			for _, i := range *in {
				if !strings.Contains(i["name"].(string), name) {
					keep = append(keep, i)
				}
			}
			*in = keep
		}
	}
	// Live's director: no car unit, nothing hidden, the hidden rules in its program
	refused(t, e, plugin(t, e, "live-like", "[ivx]", func(in *[]map[string]any, rules *[]string) {
		drop("policy/authority/")(in, rules)
		drop("policy/driving/")(in, rules)
		for _, i := range *in {
			delete(i, "hiding")
		}
		*rules = append(*rules, e.Hidden...)
	}), "its director is not the car's")
	// the car's director as it was before it named the classes that need a judge (the image of 23 December): refused,
	// so that no car runs a director under which a cabin's deed is done unjudged
	refused(t, e, plugin(t, e, "before-judging", "[ivx]", func(in *[]map[string]any, rules *[]string) {
		drop("policy/judging/")(in, rules)
		*rules = slices.DeleteFunc(*rules, func(r string) bool { return r == "unjudged" })
	}), "policy/judging")
	// the authority unit there, one of the five not hidden
	refused(t, e, plugin(t, e, "one-shown", "[ivx]", func(in *[]map[string]any, _ *[]string) {
		for _, i := range *in {
			if i["name"] == "ontology/ontology.llp" {
				i["hiding"] = e.Hidden[1:]
			}
		}
	}), "does not hide "+e.Hidden[0])
	refused(t, e, plugin(t, e, "one-kept", "[ivx]", func(_ *[]map[string]any, rules *[]string) {
		*rules = append(*rules, e.Hidden[2])
	}), "has rules the car's hides: "+e.Hidden[2])
	refused(t, e, plugin(t, e, "one-lacking", "[ivx]", func(_ *[]map[string]any, rules *[]string) {
		*rules = (*rules)[:len(*rules)-1]
	}), "lacks the car's rules")
	refused(t, e, plugin(t, e, "other-ontology", "[ivx]", func(in *[]map[string]any, _ *[]string) {
		for _, i := range *in {
			if i["name"] == "ontology/ontology.llp" {
				i["key"] = "0000"
			}
		}
	}), "another ontology than her core's: ontology/ontology.llp")
	refused(t, e, plugin(t, e, "home-only", "[host, android]", nil), "not for the car")
	noImage := plugin(t, e, "no-image", "[ivx]", nil)
	os.RemoveAll(filepath.Join(noImage, "domains", "build"))
	refused(t, e, noImage, "is not shipped built")
}

// One plugin accepted is chosen, others named; none or two: an error, and she does not start; a plugin with no rules
// (a persona) is no candidate and no refusal.
func TestOneImageOnlyAndNoFallback(t *testing.T) {
	e := expect(t)
	car := plugin(t, e, "personality", "[ivx]", nil)
	live := plugin(t, e, "personality-live", "[host]", nil)
	persona := filepath.Join(t.TempDir(), "persona-elio")
	os.MkdirAll(persona, 0o755)
	os.WriteFile(filepath.Join(persona, "plugin.yaml"), []byte("name: persona-elio\nkind: persona\n"), 0o644)
	f, refusedOnes, err := Select(e, []string{persona, live, car})
	if err != nil || f.Name != "personality" || len(refusedOnes) != 1 || !strings.HasPrefix(refusedOnes[0], "personality-live: ") {
		t.Fatalf("selected %+v refused %v err %v", f, refusedOnes, err)
	}
	if _, _, err := Select(e, []string{persona, live}); err == nil || !strings.Contains(err.Error(), "does not start") ||
		!strings.Contains(err.Error(), "personality-live") {
		t.Fatalf("none acceptable: %v", err)
	}
	if _, _, err := Select(e, nil); err == nil || !strings.Contains(err.Error(), "none installed") {
		t.Fatalf("nothing installed: %v", err)
	}
	if _, _, err := Select(e, []string{car, plugin(t, e, "personality-2", "[ivx]", nil)}); err == nil || !strings.Contains(err.Error(), "one only") {
		t.Fatalf("two acceptable: %v", err)
	}
}

// The real images (CAR_PERSONALITY: nina-car-personality-plugin checkout; LIVE_PERSONALITY: nina-personality-plugin):
// the car's accepted, Live's refused by name with the director's reasons.
func TestTheRealImages(t *testing.T) {
	e := expect(t)
	car, live := os.Getenv("CAR_PERSONALITY"), os.Getenv("LIVE_PERSONALITY")
	if car == "" && live == "" {
		t.Skip("CAR_PERSONALITY and LIVE_PERSONALITY not set")
	}
	if car != "" {
		if f, why := Check(e, car); why != nil {
			t.Errorf("the car's personality refused: %v", why)
		} else {
			t.Logf("accepted %s %s, image v-%s", f.Name, f.Version, f.Hash)
		}
	}
	if live != "" {
		_, why := Check(e, live)
		j := strings.Join(why, "; ")
		if !strings.Contains(j, "not for the car") || !strings.Contains(j, "its director is not the car's") {
			t.Errorf("Live's personality: %v", why)
		}
		t.Logf("refused: %s", j)
	}
}
