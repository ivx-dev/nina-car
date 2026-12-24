package port

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"
	core "github.com/nina-ai-dev/nina-core/core"
	nlog "github.com/nina-ai-dev/nina-core/log"
)

// wardenSide: the stand-in package that judges (testjudge/warden), as its host: the frames its readings tool was
// asked with, and what it answers.
type wardenSide struct {
	mu     sync.Mutex
	frames []map[string]any
	say    func(frame map[string]any) string
}

func (w *wardenSide) read(_ context.Context, _ string, args map[string]any) (string, error) {
	frame, _ := args["frame"].(map[string]any)
	w.mu.Lock()
	defer w.mu.Unlock()
	w.frames = append(w.frames, frame)
	if w.say != nil {
		return w.say(frame), nil
	}
	switch frame["thing"] {
	case "driver_air":
		return `{"atoms":["own_thing"]}`, nil
	case "rear_air":
		return `{"atoms":["others_thing"]}`, nil
	}
	return `{"atoms":["no_thing"]}`, nil
}

func (w *wardenSide) asked() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.frames)
}

// judgedAir: the stand-in with zones, and beside it in her core the package that judges its class.
func judgedAir(t *testing.T) (*life, *airNode, *wardenSide) {
	t.Helper()
	n := newAir()
	l, _ := airLife(t, n)
	w := &wardenSide{}
	loadWarden(t, l, w)
	return l, n, w
}

// loadWarden: the stand-in that judges, in her core, with w as its host.
func loadWarden(t *testing.T, l *life, w *wardenSide) {
	t.Helper()
	dir := filepath.Join("testjudge", "warden", "rules", "build")
	pkg := ontolink.Package{Name: "warden", Dir: dir, Image: filepath.Join(dir, "image")}
	sum, err := ontolink.Digest(pkg)
	if err != nil {
		t.Fatal(err)
	}
	pkg.SHA256 = sum
	if err := l.a.cfg.Core.LoadPackage(core.PluginPackage{Plugin: "warden", Pkg: pkg, Read: w.read}); err != nil {
		t.Fatalf("the stand-in that judges is not taken: %v", err)
	}
}

// A deed on one of a plugin's things, of a class that a package judges (nina-core judge.go; s-9421bfa0
// steps/step6-step.md): put to its judge before her director, with the judge's own word for the thing, and sent to
// the plugin only on the judge's word to go on.
func TestADeedOnAThingIsPutToItsJudge(t *testing.T) {
	l, n, w := judgedAir(t)
	st, text := air(l, "air_set", "driver", map[string]any{"celsius": 22})
	if st != "sent" || n.made("AirSet driver") != 1 || w.asked() != 1 || w.frames[0]["thing"] != "driver_air" || w.frames[0]["class"] != "heating" {
		t.Fatalf("its own zone: %s %q, %d calls, its judge asked %v", st, text, n.made("AirSet"), w.frames)
	}
	st, text = air(l, "air_set", "rear", map[string]any{"celsius": 22})
	if st != "refused" || text != "Not done: the rear is somebody else's to set. Ask whoever sits there." || n.made("AirSet rear") != 0 || w.asked() != 2 {
		t.Errorf("somebody else's zone: %s %q, %d calls", st, text, n.made("AirSet rear"))
	}
	// a zone the plugin has and its judge's table does not: no deed, and nobody asked
	st, text = air(l, "air_set", "passenger", map[string]any{"celsius": 22})
	if st != "refused" || !strings.Contains(text, "not one that its judge knows") || n.made("AirSet passenger") != 0 || w.asked() != 2 {
		t.Errorf("a zone without a row: %s %q, %d calls, its judge asked %d times", st, text, n.made("AirSet passenger"), w.asked())
	}
	// its judge taken away: shut
	if err := l.a.cfg.Core.UnloadPackage("warden"); err != nil {
		t.Fatal(err)
	}
	if st, text = air(l, "air_set", "driver", map[string]any{"celsius": 23}); st != "refused" || !strings.Contains(text, "is not there") || n.made("AirSet driver") != 1 {
		t.Errorf("its judge taken away: %s %q, %d calls", st, text, n.made("AirSet driver"))
	}
}

// With no thing said, the port no longer refuses a deed of a judged class by itself: what judges it may name the
// thing, and the plugin is asked with that one. Named by nobody, nothing is sent: the port's own check stands behind
// the step. And a class nobody judges is refused at once, as before (TestAThingThePluginDoesNotHave).
func TestAThingItsJudgeNames(t *testing.T) {
	l, n, w := judgedAir(t)
	if !l.a.cfg.Core.PackageJudged(l.inst.Rules(), "AIR_SET", map[string]any{"celsius": 22}) {
		t.Skip("her link makes no deed of a set with no zone named (a verb over kinds of thing): nothing for a judge to name")
	}
	answer := `{"atoms":["own_thing"],"values":{"item":"rear_air"}}`
	w.say = func(map[string]any) string { return answer }
	st, text := air(l, "air_set", "", map[string]any{"celsius": 22})
	if st != "sent" || n.made("AirSet rear") != 1 || n.made("AirSet") != 1 {
		t.Fatalf("a zone its judge named: %s %q, calls %v", st, text, n.calls)
	}
	if f := w.frames[0]; f["thing"] != nil {
		t.Errorf("no zone was said, and its judge was asked with %v", f["thing"])
	}
	// what does not fit is refused before anybody is asked, with or without a thing
	asked := w.asked()
	if st, text = air(l, "air_set", "", map[string]any{"celsius": "warm"}); st != "error" || w.asked() != asked {
		t.Errorf("a call that does not fit, no zone said: %s %q, its judge asked %d more times", st, text, w.asked()-asked)
	}
	// named by nobody: its judge lets it go on and names none
	answer = `{"atoms":["own_thing"]}`
	st, text = air(l, "air_set", "", map[string]any{"celsius": 22})
	if st == "sent" || st == "done" || n.made("AirSet") != 1 || !strings.Contains(text, "none was said") {
		t.Errorf("no zone said and none named: %s %q, calls %v", st, text, n.calls)
	}
	// a zone its judge names that the plugin does not have now
	n.mu.Lock()
	n.zones = []string{"driver", "passenger"}
	n.mu.Unlock()
	answer = `{"atoms":["own_thing"],"values":{"item":"rear_air"}}`
	st, text = air(l, "air_set", "", map[string]any{"celsius": 22})
	if st == "sent" || st == "done" || n.made("AirSet") != 1 || !strings.Contains(text, fmt.Sprintf("has no %q", "rear")) {
		t.Errorf("a zone its judge named and the plugin does not have: %s %q, calls %v", st, text, n.calls)
	}
}

// Part (d) of the bar, with the car's own director: its rules say that heating is judged before her director (the
// unit ontology/policy/judging, read by the runtime from the car's image), so with no judge loaded her host does no
// deed of the stand-in's, whichever of its things, and says that it is a fault here and not the person's. This is
// what a product is today: it has no judge. CONTROL: with a judge that lets it on, the same call is sent (every
// test of the stand-in's things, freeAir).
func TestWithNoJudgeTheAirIsShut(t *testing.T) {
	n := newAir()
	l, h := airLife(t, n)
	for _, zone := range []string{"driver", "rear", "passenger"} {
		st, text := air(l, "air_set", zone, map[string]any{"celsius": 22})
		if st != "refused" || !strings.Contains(text, "is not there") || !strings.Contains(text, "a fault here and nothing they asked wrongly") {
			t.Errorf("%s: %s %q", zone, st, text)
		}
	}
	if st, _ := air(l, "air_off", "driver", nil); st != "refused" {
		t.Errorf("ending it: %s", st)
	}
	if n.made("AirSet") != 0 || n.made("AirOff") != 0 {
		t.Fatalf("the stand-in was called: %d set, %d off", n.made("AirSet"), n.made("AirOff"))
	}
	var rows []map[string]any
	h.log.Read(context.Background(), 0, func(e nlog.Event) error {
		if e.Kind == "package-judged" {
			row := map[string]any{}
			json.Unmarshal(e.Data, &row)
			rows = append(rows, row)
		}
		return nil
	}, "ontology")
	if len(rows) != 4 {
		t.Fatalf("her log's rows: %v", rows)
	}
	for _, r := range rows {
		if r["why"] != "no_judge" || r["judge"] != core.NoJudge || r["class"] != "heating" || r["went"] != false {
			t.Errorf("her log's row: %v", r)
		}
	}
}
