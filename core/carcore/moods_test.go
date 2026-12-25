package carcore

// Her moods in the car (moods.go; ivx-controller's orders for her core: "her moods run in the car (her look,
// temperament, greeting)"). Off as a car ships; on with her temperament's file, as in Nina Live. The file here is
// made up for the test: two moods, the hour chooses neither.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	nlog "github.com/nina-ai-dev/nina-core/log"
)

// madeUpTemperament: a temperament in the form of Nina Live's catalog/persona.yaml, with two moods of its own.
const madeUpTemperament = `epoch: 2001-02-03
cycles:
  physical:     {period: 23, phase: 0}
  emotional:    {period: 28, phase: 0.8}
  intellectual: {period: 33, phase: 1.7}
  persona:      {period: 28, phase: 1.57}
  h1:           {period: 11.7, phase: 0.4}
  h2:           {period: 47.3, phase: 2.1}
moon: {new: "2000-01-06T18:14:00Z", period: 29.53059}
temperament:
  energy:        {physical: .5, emotional: .1, intellectual: .1, persona: .2, moon: 0, h1: .05, h2: .05}
  warmth:        {physical: .1, emotional: .4, intellectual: 0, persona: .3, moon: .1, h1: .05, h2: .05}
  curiosity:     {physical: .1, emotional: .1, intellectual: .5, persona: .1, moon: .1, h1: .05, h2: .05}
  playfulness:   {physical: .2, emotional: .3, intellectual: .1, persona: .2, moon: .1, h1: .05, h2: .05}
  introspection: {physical: -.2, emotional: -.1, intellectual: .3, persona: -.1, moon: -.1, h1: 0, h2: .1}
  sociability:   {physical: .2, emotional: .3, intellectual: .1, persona: .2, moon: .1, h1: .05, h2: .05}
moods:
  brisk:
    artwork: chalk
    ideal: {energy: .9, warmth: .5, curiosity: .6, playfulness: .6, introspection: .2, sociability: .8}
    prompt: MADE-UP-BRISK speak briskly.
  still:
    artwork: slate
    ideal: {energy: .1, warmth: .6, curiosity: .4, playfulness: .2, introspection: .9, sociability: .2}
    prompt: MADE-UP-STILL speak quietly.
weights: {temperament: .5, circadian: .4, activity: .1}
every: 15m
min_stay: 90m
advantage: 0.06
relative: true
`

func temperamentFile(t *testing.T, text string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "temperament.yaml")
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// moodsPage: her settings' page on her real panel, and what it reads and asks.
type moodsPage struct {
	t *testing.T
	p *settingsPage
}

type moodsState struct {
	Does  []string
	Facts struct{ Settings map[string]any }
}

func (m moodsPage) read() moodsState {
	m.t.Helper()
	var st moodsState
	status, body := m.p.answer(context.Background(), "/api/state", nil)
	if status != 200 || json.Unmarshal(body, &st) != nil {
		m.t.Fatalf("her state: %d %s", status, body)
	}
	return st
}

// settled: her state once ok holds of her settings (her core tells them a moment after an action is answered, and a
// few seconds after her start), or the last one read.
func (m moodsPage) settled(ok func(map[string]any) bool) (moodsState, bool) {
	m.t.Helper()
	var st moodsState
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if st = m.read(); st.Facts.Settings != nil && ok(st.Facts.Settings) {
			return st, true
		}
	}
	return st, false
}

func (m moodsPage) do(action, arg string) (uint32, string) {
	b, _ := json.Marshal(map[string]string{"action": action, "arg": arg})
	status, body := m.p.answer(context.Background(), "/api/do", b)
	return status, string(body)
}

// moodRows: her log's rows of a mood (stream persona): the mood's name and its look, in order.
func moodRows(t *testing.T, home string) [][2]string {
	t.Helper()
	L, err := nlog.Open(LogPath(home))
	if err != nil {
		t.Fatal(err)
	}
	defer L.Close()
	var out [][2]string
	L.Read(context.Background(), 0, func(e nlog.Event) error {
		out = append(out, [2]string{e.Kind, e.Key})
		return nil
	}, "persona")
	return out
}

func listed(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// AS A CAR SHIPS, her moods do not run: her settings have no looks to choose from, her page's list of what she does
// has neither action, both are refused to the page in words, and nothing of a mood is in her log.
func TestAsACarShipsHerMoodsDoNotRun(t *testing.T) {
	home := startHome(t)
	runningWith(t, Options{Home: home}, func(c *Car) {
		m := moodsPage{t, &settingsPage{start: "s1", call: c.D.PanelCall, log: func(string, map[string]any) {}}}
		st, ok := m.settled(func(s map[string]any) bool { return s["dnd"] != nil })
		if !ok {
			t.Fatalf("her settings never came: %+v", st)
		}
		for _, part := range []string{"personas", "weights", "min_stay", "advantage"} {
			if _, there := st.Facts.Settings[part]; there {
				t.Errorf("her settings have %q though her moods do not run: %v", part, st.Facts.Settings[part])
			}
		}
		if listed(st.Does, "look") || listed(st.Does, "temperament") || listed(st.Does, "greet") {
			t.Errorf("what she does from the page: %v", st.Does)
		}
		for _, action := range []string{"look", "temperament", "greet"} {
			if status, body := m.do(action, "auto"); status != 404 || !strings.Contains(body, "not in the car yet") {
				t.Errorf("%s from the page: %d %s", action, status, body)
			}
		}
	})
	if r := moodRows(t, home); len(r) != 0 {
		t.Errorf("rows of a mood in her log: %v", r)
	}
	if r := rows(t, home, "sys", "moods"); len(r) != 0 {
		t.Errorf("a row about her moods though no file was given: %v", r)
	}
}

// WITH HER TEMPERAMENT'S FILE her moods run as in Nina Live: one of the file's moods is hers within her first beats
// (her log's row, and her panel's event "persona" with its look); her settings carry the looks to choose from and
// the temperament's numbers; a look pinned from the page is hers at once and kept across her start; auto gives the
// choice back; the temperament's numbers set from the page stand in her settings; a look she has not is refused.
func TestWithHerTemperamentsFileHerMoodsRunInTheCar(t *testing.T) {
	home, file := startHome(t), temperamentFile(t, madeUpTemperament)
	look := map[string]string{"brisk": "chalk", "still": "slate"}
	first := ""
	runningWith(t, Options{Home: home, Temperament: file}, func(c *Car) {
		evs, done := c.D.Subscribe()
		defer done()
		m := moodsPage{t, &settingsPage{start: "s1", call: c.D.PanelCall, log: func(string, map[string]any) {}, moods: true}}
		st, ok := m.settled(func(s map[string]any) bool { return s["personas"] != nil })
		if !ok {
			t.Fatalf("her settings have no looks to choose from: %+v", st.Facts.Settings)
		}
		var looks []string
		for _, v := range st.Facts.Settings["personas"].([]any) {
			looks = append(looks, v.(string))
		}
		sort.Strings(looks)
		if strings.Join(looks, " ") != "chalk:brisk slate:still" {
			t.Errorf("the looks her settings offer: %v", looks)
		}
		if w, _ := st.Facts.Settings["weights"].([]any); len(w) != 3 || w[0] != 0.5 || w[1] != 0.4 || w[2] != 0.1 {
			t.Errorf("her temperament's weights: %v", st.Facts.Settings["weights"])
		}
		if st.Facts.Settings["min_stay"] != "1h30m0s" || st.Facts.Settings["advantage"] != 0.06 {
			t.Errorf("how long a mood holds, how clearly a new one wins: %v %v", st.Facts.Settings["min_stay"], st.Facts.Settings["advantage"])
		}
		if !listed(st.Does, "look") || !listed(st.Does, "temperament") || !listed(st.Does, "greet") {
			t.Errorf("what she does from the page: %v", st.Does)
		}
		// the mood she is in: her log's row (one of the file's two, with its look)
		var mood [][2]string
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end) && len(mood) == 0; time.Sleep(100 * time.Millisecond) {
			mood = moodRows(t, home)
		}
		if len(mood) != 1 {
			t.Fatalf("her mood in her log: %v", mood)
		}
		if first = mood[0][0]; look[first] == "" || mood[0][1] != look[first] {
			t.Fatalf("her mood's row names neither of the file's moods with its look: %v", mood[0])
		}
		other := "brisk"
		if first == "brisk" {
			other = "still"
		}
		// a look pinned from the page: her panel's event says it, her settings keep it
		if status, body := m.do("look", look[other]); status != 200 {
			t.Fatalf("her look pinned: %d %s", status, body)
		}
		told := false
		for end := time.After(10 * time.Second); !told; {
			select {
			case e := <-evs:
				if e["ev"] == "persona" && e["artwork"] == look[other] && e["mood"] == other && e["override"] == other { // override: the mood that is pinned
					told = true
				}
			case <-end:
				t.Fatalf("no event of her panel with the pinned look %s", look[other])
			}
		}
		if st, ok := m.settled(func(s map[string]any) bool { return s["persona"] == look[other] }); !ok {
			t.Errorf("her settings after the look was pinned: %v", st.Facts.Settings["persona"])
		}
		// a look she has not
		if status, body := m.do("look", "velvet"); status == 200 || !strings.Contains(body, "velvet") {
			t.Errorf("a look she has not: %d %s", status, body)
		}
		// the temperament's numbers from the page
		if status, body := m.do("temperament", `{"weights":[0.2,0.7,0.1],"min_stay":"45m","advantage":0.1}`); status != 200 {
			t.Fatalf("her temperament set: %d %s", status, body)
		}
		if st, ok := m.settled(func(s map[string]any) bool { return s["min_stay"] == "45m0s" }); !ok || st.Facts.Settings["advantage"] != 0.1 ||
			len(st.Facts.Settings["weights"].([]any)) != 3 || st.Facts.Settings["weights"].([]any)[1] != 0.7 {
			t.Errorf("her temperament after the page set it: %v %v %v", st.Facts.Settings["weights"], st.Facts.Settings["min_stay"], st.Facts.Settings["advantage"])
		}
		if status, body := m.do("temperament", `{"weights":[1,2]}`); status == 200 {
			t.Errorf("two weights taken: %d %s", status, body)
		}
	})
	if r := rows(t, home, "sys", "moods"); len(r) != 1 || !strings.Contains(r[0], `"on":true`) || !strings.Contains(r[0], `"moods":2`) {
		t.Errorf("her log on her moods: %v", r)
	}
	// started again: the pinned look and the numbers are still hers
	runningWith(t, Options{Home: home, Temperament: file}, func(c *Car) {
		m := moodsPage{t, &settingsPage{start: "s2", call: c.D.PanelCall, log: func(string, map[string]any) {}, moods: true}}
		other := look["brisk"]
		if first == "brisk" {
			other = look["still"]
		}
		st, ok := m.settled(func(s map[string]any) bool { return s["persona"] == other && s["min_stay"] == "45m0s" })
		if !ok {
			t.Errorf("after her start: look %v, a mood holds %v", st.Facts.Settings["persona"], st.Facts.Settings["min_stay"])
		}
		// auto: the choice is her temperament's again
		if status, body := m.do("look", "auto"); status != 200 {
			t.Fatalf("her look back to auto: %d %s", status, body)
		}
		if st, ok := m.settled(func(s map[string]any) bool { return s["persona"] == "auto" }); !ok {
			t.Errorf("her settings after auto: %v", st.Facts.Settings["persona"])
		}
	})
}

// A FILE THAT IS NOT THERE, OR DOES NOT HOLD: she starts all the same, her moods are off as a car ships, and her log
// says why.
func TestATemperamentFileThatDoesNotHoldLeavesHerMoodsOff(t *testing.T) {
	for name, file := range map[string]string{
		"not there":    filepath.Join(t.TempDir(), "none.yaml"),
		"no moods":     temperamentFile(t, strings.Split(madeUpTemperament, "moods:")[0]+"weights: {temperament: .5, circadian: .4, activity: .1}\n"),
		"not a file's": temperamentFile(t, "moods: [\n"),
	} {
		t.Run(name, func(t *testing.T) {
			home := startHome(t)
			runningWith(t, Options{Home: home, Temperament: file}, func(c *Car) {
				m := moodsPage{t, &settingsPage{start: "s1", call: c.D.PanelCall, log: func(string, map[string]any) {}}}
				st, ok := m.settled(func(s map[string]any) bool { return s["dnd"] != nil })
				if !ok || st.Facts.Settings["personas"] != nil {
					t.Errorf("her settings: came %v, looks %v", ok, st.Facts.Settings["personas"])
				}
				if handled, _ := c.D.OnAction("look", "auto"); handled {
					t.Error("her look taken from a screen though her moods are off")
				}
			})
			r := rows(t, home, "sys", "moods")
			if len(r) != 1 || !strings.Contains(r[0], `"on":false`) || !strings.Contains(r[0], `"why":"`) {
				t.Errorf("her log on her moods: %v", r)
			}
			if p := moodRows(t, home); len(p) != 0 {
				t.Errorf("rows of a mood in her log: %v", p)
			}
		})
	}
}
