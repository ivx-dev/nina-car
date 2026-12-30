package carcore

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/metis-lang-dev/metis-runtime/pkg/metishome"
)

// HOW FAR HER RULES RUN ON (s-c1be9513, step C item 5; the owner, 30 Dec 2026: "we figure out that the inference goes
// only one step"). A member of a composition (testdata/runson: a fixture, not her knowledge) has a goal of three rule
// steps on its own state and an errand of three steps, each after the world's answer. Asked as her core asks it (a
// question, one beat; nina-core memberTold, loopTold), under the metis-runtime both the car and Live pin.
//
//   - In one beat the rules run to quiescence: the three steps of the goal, not one.
//   - Over beats, what a beat concluded is taken away after it, but for what its asker keeps (going) and, only
//     where the host turns keeping on (rules.keep) and the director declares it (keeps.yaml), its declared
//     predicates. The car's director declares its keeps since nina-narratives c5961da, and the car turns keeping
//     off: so in the car, as in Live as shipped (rules.keep off), an errand stops after its first step: the answer
//     finds nothing waiting. With rules.keep and the director's keeps.yaml, it runs its three steps over three beats.
func TestHowFarHerRulesRunOn(t *testing.T) {
	// the car's case is the car's (CAR_PERSONALITY, as CI has it): its director declares what it keeps, and the car
	// keeps nothing, for its core starts with rules.keep off
	if p := os.Getenv("CAR_PERSONALITY"); p != "" {
		b, err := os.ReadFile(filepath.Join(p, "domains", "director", "keeps.yaml"))
		if err != nil || !strings.Contains(string(b), "keeps:") || !strings.Contains(string(b), "pursuing") {
			t.Fatalf("the car's director declares no keeps: its case below is no longer the car's (%v)", err)
		}
		runningCar(t, startHome(t), []string{shipped(t, true)}, func(c *Car) {
			if c.K.Cfg.RulesKeep {
				t.Error("the car's core keeps her rules' conclusions between beats (rules.keep on): its case below is no longer the car's")
			}
		})
	}
	all := func(string) bool { return true }
	going := func(a string) bool { return strings.HasPrefix(a, "going(") } // what ontolink's gate keeps
	steps := func(out []string, mark string) (n int) {
		for _, a := range out {
			if strings.HasPrefix(a, mark) {
				n++
			}
		}
		return n
	}
	for _, c := range []struct {
		name        string
		keeps       bool   // the host's switch (nina-core Config.RulesKeep: Live's rules.keep; off in the car)
		declared    string // the director's keeps.yaml ("": none)
		overBeats   int    // the errand's steps over three beats
		heldBetween bool
	}{
		{name: "the car and Live as shipped (keeps.yaml, rules.keep off)", declared: "keeps: [out1, out2]\n", overBeats: 1},
		{name: "no keeps.yaml, no rules.keep", overBeats: 1},
		{name: "a host with the switch on, no keeps.yaml", keeps: true, overBeats: 1},
		{name: "Live with rules.keep and her keeps.yaml", keeps: true, declared: "keeps: [out1, out2]\n", overBeats: 3, heldBetween: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := runsOn(t, c.keeps, c.declared)
			out, err := s.Question(all, going, "aim(g)")
			if err != nil {
				t.Fatal(err)
			}
			if n := steps(out, "did"); n != 3 || !slices.Contains(out, "reached(g)") {
				t.Fatalf("one beat ran %d of the goal's 3 steps: %v", n, out)
			}
			ran := 0
			for i, atoms := range [][]string{{"errand(g)"}, {"answered(g)"}, {"answered(g)"}} {
				out, err := s.Question(all, going, atoms...)
				if err != nil {
					t.Fatal(err)
				}
				ran += steps(out, "ran")
				if held := s.DirectorHolds(); i == 0 && (len(held) > 0) != c.heldBetween {
					t.Errorf("held after the first beat: %v", held)
				}
			}
			if ran != c.overBeats {
				t.Errorf("the errand ran %d steps over three beats, want %d", ran, c.overBeats)
			}
		})
	}
}

// runsOn: the fixture's composition copied, with keeps.yaml if declared, opened as her core opens a composed one.
func runsOn(t *testing.T, keeps bool, declared string) *metishome.Service {
	t.Helper()
	root := filepath.Join(t.TempDir(), "runson")
	if out, err := exec.Command("cp", "-r", "testdata/runson", root).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if declared != "" {
		if err := os.WriteFile(filepath.Join(root, "domains", "director", "keeps.yaml"), []byte(declared), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s, err := metishome.Open(metishome.Options{Root: root, Composed: true, Packages: []string{"director"},
		Session: "runson", Records: "off", Keeps: keeps})
	if err != nil {
		t.Fatal(err)
	}
	return s
}
