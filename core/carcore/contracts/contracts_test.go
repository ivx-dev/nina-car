package contracts

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const standing = `
family: car_standing
ports:
  standing_at:
    keys: [class, sphere]
    gives: "stands_at(class, sphere, stands)"
    family: [opened, closed, ajar, stands_unknown]
    order: [opened, ajar, stands_unknown, closed]
    unknown: stands_unknown
  standing_anew:
    keys: [class, sphere]
    gives: "stands_anew(class, sphere)"
    moved: standing_at
    unknown: withdrawn
  standing_check:
    keys: [class, sphere]
    gives: "stands_check(class, sphere)"
    looks: standing_at
    when: car_state/vehicle_mode
    unknown: withdrawn
spans: {rest_s: 20}
`

func write(t *testing.T, name, text string) string {
	t.Helper()
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, name), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestOneWordOfAFamilyAndNeverAnother(t *testing.T) {
	s, err := Read(write(t, "car_standing.yaml", standing))
	if err != nil {
		t.Fatal(err)
	}
	p, ok := s.Port("car_standing/standing_at")
	if !ok || !p.Whole() {
		t.Fatalf("%+v", p)
	}
	for _, c := range []struct {
		words []string
		want  string
	}{
		{[]string{"closed", "closed"}, "closed"},
		{[]string{"closed", "opened"}, "opened"},
		{[]string{"closed", "stands_unknown"}, "stands_unknown"}, // one is not heard of: not called closed
		{[]string{"stands_unknown", "ajar"}, "ajar"},
		{[]string{"closed", "broken"}, "stands_unknown"}, // no word of it
		{nil, "stands_unknown"},
	} {
		if got := p.One(c.words); got != c.want {
			t.Errorf("%v: %s, want %s", c.words, got, c.want)
		}
	}
	if a := p.Atom("door,here", "gone"); a != "stands_at(door,here,stands_unknown)" {
		t.Error(a)
	}
	e := s.Edges("car_standing/standing_at")
	if len(e) != 1 || e[0].Atom("door,here", "") != "stands_anew(door,here)" {
		t.Errorf("%+v", e)
	}
	l := s.Looks("car_standing/standing_at")
	if len(l) != 1 || l[0].When != "car_state/vehicle_mode" || l[0].Atom("door,here", "") != "stands_check(door,here)" {
		t.Errorf("%+v", l)
	}
	if s.Span("car_standing/rest_s").Seconds() != 20 {
		t.Error("its span")
	}
	if _, g, ok := s.Gives("stands_at"); !ok || !slices.Equal(g.Args, []string{"class", "sphere", "stands"}) {
		t.Errorf("%+v", g)
	}
}

func TestAContractSheCannotKeepToIsRefused(t *testing.T) {
	for what, c := range map[string][2]string{
		"none of its family":        {"unknown: stands_unknown", "unknown: who_knows"},
		"of its order is none":      {"order: [opened,", "order: [wide, opened,"},
		"is no reading with its":    {"moved: standing_at", "moved: standing"},
		"looks again at":            {"looks: standing_at", "looks: standing"},
		"and a moment":              {"when: car_state/vehicle_mode", "to: []"},
		"says it is \"car_stands\"": {"family: car_standing", "family: car_stands"},
		"is no word":                {"family: [opened,", "family: [\"Opened wide\", opened,"},
	} {
		if !strings.Contains(standing, c[0]) {
			t.Fatal(c[0])
		}
		_, err := Read(write(t, "car_standing.yaml", strings.Replace(standing, c[0], c[1], 1)))
		if err == nil || !strings.Contains(err.Error(), what) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if _, err := Read(t.TempDir()); err == nil {
		t.Error("a folder with no contract")
	}
}

// The contracts her rules' package installs are kept to, whole.
func TestTheContractsAsTheyAreInstalled(t *testing.T) {
	car := os.Getenv("CAR_PERSONALITY")
	if car == "" {
		t.Skip("CAR_PERSONALITY not set")
	}
	s, err := Read(filepath.Join(car, "domains", Dir))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.names) < 20 {
		t.Errorf("ports: %v", s.names)
	}
}

const turn = `
family: car_turn
tool: told_of_it
says: {unsure_of: question}
ports:
  road: {keys: [], gives: "road(road_state)", family: [calm, busy, road_unknown], unknown: road_unknown}
  road_busy: {keys: [], gives: "went_busy", moved: road, to: [busy], unknown: withdrawn}
  lamps: {keys: [class], gives: "condition_of(class, condition)", family: [sound, defect, condition_unknown], several: alike, unknown: condition_unknown}
  fits: {keys: [class], gives: "room_at(class, fit)", family: [fits, fit_unknown], unknown: fit_unknown}
  asked: {keys: [class], gives: "fit_asked(class)", unknown: withdrawn, means: "they ask", with: [car_turn/fits], words: {class: {place: "a bay", stop: ""}}}
  lamp: {keys: [condition], gives: "said(condition)", unknown: withdrawn, means: "they say", words: {condition: car_turn/lamps}}
`

// WHAT A TURN TELLS is the contract's: its tool, each key's words, those of another contract's family too. An edge may be
// of some words alone, and several things may have a word only where they all have it.
func TestWhatATurnTells(t *testing.T) {
	// the two that are no person's words have no `means`: they are refused in a turn's contract, so they stand in another
	cut := strings.Index(turn, "  asked:")
	head := strings.Index(turn, "  road:")
	d := t.TempDir()
	other := "family: car_other\nports:\n" + turn[head:cut]
	d2 := strings.NewReplacer("car_turn/fits", "car_other/fits", "car_turn/lamps", "car_other/lamps")
	if err := os.WriteFile(filepath.Join(d, "car_turn.yaml"), []byte(d2.Replace(turn[:head]+turn[cut:])), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "car_other.yaml"), []byte(other), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Read(d)
	if err != nil {
		t.Fatal(err)
	}
	c := s.Turn()
	if c == nil || c.Tool != "told_of_it" || c.Says["unsure_of"] != "question" || len(c.Ports) != 2 {
		t.Fatalf("%+v", c)
	}
	asked, lamp := c.Ports[0], c.Ports[1]
	if !slices.Equal(asked.Words["class"], []Word{{"place", "a bay"}, {"stop", ""}}) || asked.From["class"] != "" {
		t.Errorf("%+v", asked)
	}
	if len(lamp.Words["condition"]) != 3 || lamp.From["condition"] != "car_other" {
		t.Errorf("%+v", lamp)
	}
	e := s.Edges("car_other/road")
	if len(e) != 1 || e[0].Atom("", "") != "went_busy" {
		t.Fatalf("%+v", e)
	}
	for _, x := range []struct {
		was, is string
		want    bool
	}{{"calm", "busy", true}, {"busy", "calm", false}, {"busy", "busy", false}, {"", "busy", false}} {
		if got := e[0].Becomes(x.was, x.is); got != x.want {
			t.Errorf("%q to %q: %v", x.was, x.is, got)
		}
	}
	lamps, _ := s.Port("car_other/lamps")
	for want, words := range map[string][][]string{"sound": {{"sound", "sound"}}, "defect": {{"defect"}}, "condition_unknown": {{"sound", "defect"}, {"sound", "condition_unknown"}, nil}} {
		for _, w := range words {
			if got := lamps.One(w); got != want || !lamps.Whole() {
				t.Errorf("%v: %s, want %s", w, got, want)
			}
		}
	}
	if r, _ := s.Port("car_other/road"); r.Atom("", "busy") != "road(busy)" {
		t.Error(r.Atom("", "busy"))
	}
	for what, c := range map[string][2]string{
		"no words for condition":    {"words: {condition: car_other/lamps}", "words: {condition: car_other/none}"},
		"is no reading of its keys": {"with: [car_other/fits]", "with: [car_other/road]"},
		"and what it means":         {"means: \"they ask\", ", ""},
		"\"A bay\" is no word":      {"{place:", "{\"A bay\": x, place:"},
	} {
		b, _ := os.ReadFile(filepath.Join(d, "car_turn.yaml"))
		if !strings.Contains(string(b), c[0]) {
			t.Fatal(c[0])
		}
		bad := write(t, "car_turn.yaml", strings.Replace(string(b), c[0], c[1], 1))
		if err := os.WriteFile(filepath.Join(bad, "car_other.yaml"), []byte(other), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Read(bad); err == nil || !strings.Contains(err.Error(), what) {
			t.Errorf("%s: %v", what, err)
		}
	}
}
