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
