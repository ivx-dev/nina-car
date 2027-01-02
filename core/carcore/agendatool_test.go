package carcore

// Her tool for what is coming (agendacard.go). The calendar's events here are made up (calendar_test.go's week).

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nina-ai-dev/nina-core/timers"
)

type agendaRead struct {
	Now      string
	Calendar string
	More     int
	Coming   []map[string]any
}

func readAgenda(t *testing.T, c *agendaCard, items func() []timers.Item) agendaRead {
	t.Helper()
	tool := c.tool(items)
	if tool.Name != "agenda_coming" || !tool.Read || tool.Parameters["type"] != "object" || !strings.Contains(tool.Description, "only reads") {
		t.Fatalf("her tool: %q read %v %v", tool.Name, tool.Read, tool.Parameters)
	}
	status, text := tool.Call(context.Background(), nil)
	var r agendaRead
	if status != "ok" || json.Unmarshal([]byte(text), &r) != nil {
		t.Fatalf("her tool's answer: %s %s", status, text)
	}
	return r
}

// WHAT SHE IS TOLD IS COMING IS THE LIST THE CARD SHOWS: the same things in the same order (the account's events
// that have not ended and her timers still to come), each with its kind, what it is and its times written out by
// the car's clock; a day-long event by its days; the calendar's account in words. Her log's row has how many, never
// an event's words. When Google does not answer the list stays and she is told that it may be old.
func TestWhatSheIsToldIsComingIsTheListTheCardShows(t *testing.T) {
	g := newGoogle(t)
	g.events = func(string) (int, string) { return 200, weekItems }
	cal, _ := signIn(t, g, calScope, madeProject)
	now := time.Date(2026, 12, 22, 14, 0, 0, 0, cet)
	var logged []string
	c := &agendaCard{start: "s1", now: func() time.Time { return now }, cal: cal,
		log: func(kind string, d map[string]any) {
			b, _ := json.Marshal(d)
			logged = append(logged, kind+" "+string(b))
		}}
	items := func() []timers.Item {
		return []timers.Item{{Number: 1, Text: "the oven", At: time.Date(2026, 12, 22, 18, 0, 0, 0, cet)},
			{Number: 2, Text: "over already", At: now.Add(-time.Minute)}}
	}
	c.look(context.Background())
	r := readAgenda(t, c, items)
	var card struct {
		Coming []struct{ Kind, What string }
	}
	if err := json.Unmarshal(agendaPage(c.state(items())), &card); err != nil || len(card.Coming) != 4 {
		t.Fatalf("the card's list: %v %+v", err, card)
	}
	if len(r.Coming) != len(card.Coming) {
		t.Fatalf("she is told %d things, the card shows %d: %+v", len(r.Coming), len(card.Coming), r.Coming)
	}
	for i, e := range card.Coming {
		if r.Coming[i]["what"] != e.What || r.Coming[i]["kind"] != e.Kind {
			t.Errorf("thing %d: she is told %v, the card shows %+v", i, r.Coming[i], e)
		}
	}
	want := []string{
		`map[all_day:Tuesday 22 December 2026 kind:event to:Wednesday 23 December 2026 what:Fair]`,
		`map[at:Tuesday 22 December 2026, 18:00 kind:timer what:the oven]`,
		`map[begins:Wednesday 23 December 2026, 22:30 ends:Thursday 24 December 2026, 06:10 kind:event what:Night train]`,
	}
	for i, w := range want {
		if got := fmt.Sprint(r.Coming[i]); got != w {
			t.Errorf("thing %d as she is told it:\n got %s\nwant %s", i, got, w)
		}
	}
	if r.Coming[3]["begins"] != "Friday 25 December 2026, 10:00" || r.Coming[3]["ends"] != "Friday 25 December 2026, 11:00" {
		t.Errorf("the last: %v", r.Coming[3])
	}
	if r.Now != "Tuesday 22 December 2026, 14:00" || r.Calendar != "signed in" || r.More != 0 {
		t.Errorf("now %q, the calendar %q, more %d", r.Now, r.Calendar, r.More)
	}
	rows := strings.Join(logged, "\n")
	if !strings.Contains(rows, `agenda_read {"calendar":"signed in","coming":4,"more":0}`) {
		t.Errorf("her log's row of the read:\n%s", rows)
	}
	for _, words := range []string{"Night train", "Fair", "the oven", "Platform"} {
		if strings.Contains(rows, words) {
			t.Errorf("her log has an event's words (%q):\n%s", words, rows)
		}
	}

	// Google does not answer: the list stays, and she is told that it may be old
	g.events = func(string) (int, string) { return 503, `{"error":{"message":"backend error"}}` }
	c.look(context.Background())
	r = readAgenda(t, c, items)
	if r.Calendar != calendarUnreachable || len(r.Coming) != 4 || r.Coming[0]["what"] != "Fair" {
		t.Errorf("Google not answering: the calendar %q, %d things", r.Calendar, len(r.Coming))
	}
}

// WITH NO CALENDAR SIGNED IN she is told so, and her timers alone; of more than the card lists, the first twelve
// and how many more. With nothing coming: an empty list, not a missing one.
func TestWithNoCalendarSheIsToldSoAndHerTimersAlone(t *testing.T) {
	now := time.Date(2026, 12, 22, 14, 0, 0, 0, cet)
	c := &agendaCard{start: "s1", now: func() time.Time { return now }, log: func(string, map[string]any) {}}
	r := readAgenda(t, c, func() []timers.Item { return nil })
	if r.Calendar != calendarNotSignedIn || r.Coming == nil || len(r.Coming) != 0 || r.More != 0 {
		t.Errorf("nothing coming, no calendar: %+v", r)
	}
	var many []timers.Item
	for i := range agendaShown + 2 {
		many = append(many, timers.Item{Number: i + 1, Text: fmt.Sprintf("timer %d", i+1), At: now.Add(time.Duration(i+1) * time.Hour)})
	}
	r = readAgenda(t, c, func() []timers.Item { return many })
	if len(r.Coming) != agendaShown || r.More != 2 || r.Coming[0]["what"] != "timer 1" || r.Coming[0]["at"] != "Tuesday 22 December 2026, 15:00" ||
		r.Calendar != calendarNotSignedIn {
		t.Errorf("fourteen timers: %d listed, %d more, first %v, the calendar %q", len(r.Coming), r.More, r.Coming[0], r.Calendar)
	}
}

// HER VOICE HAS THE TOOL WHERE THE AGENDA IS SERVED in her process (here: at her pages' own door) AND THE OPTION
// SAYS SO, with her other tools, and its call reads the running car's list. AS A CAR SHIPS (the option off) the
// Agenda is served and she has no such tool: the titles of the account's events go to her model only on the
// owner's word. CONTROL: where the Agenda is not served, there is none either way.
func TestHerVoiceHasTheToolWhereTheAgendaIsServedAndTheOptionSaysSo(t *testing.T) {
	home := startHome(t)
	d, err := os.MkdirTemp("/tmp", "nca")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(d)
	runningWith(t, Options{Home: home, Pages: "unix:" + filepath.Join(d, "pages.sock"), AgendaByVoice: true}, func(c *Car) {
		call := voiceTools(nil, c.K, nil, nil, c.own...).Funcs[agendaToolName]
		if call == nil {
			t.Fatalf("her voice has no %s: her own tools %d", agendaToolName, len(c.own))
		}
		got := call(context.Background(), map[string]any{})
		var r agendaRead
		text, _ := got["text"].(string)
		if got["status"] != "ok" || json.Unmarshal([]byte(text), &r) != nil || r.Calendar != calendarNotSignedIn || r.Coming == nil {
			t.Errorf("her tool's answer in a running car: %v", got)
		}
	})
	if r := rows(t, home, "sys", "agenda_read"); len(r) != 1 {
		t.Errorf("her log's rows of the read: %v", r)
	}
	if r := rows(t, home, "sys", "agenda_by_voice"); len(r) != 1 || r[0] != `{"on":true}` {
		t.Errorf("her log on the option: %v", r)
	}
	shipped := startHome(t)
	runningWith(t, Options{Home: shipped, Pages: "unix:" + filepath.Join(d, "pages2.sock")}, func(c *Car) { // as a car ships
		if c.pages == nil {
			t.Fatal("the Agenda is not served: this case shows nothing")
		}
		if len(c.own) != 0 || voiceTools(nil, c.K, nil, nil, c.own...).Funcs[agendaToolName] != nil {
			t.Errorf("as a car ships her voice has the tool: %d own", len(c.own))
		}
	})
	if r := rows(t, shipped, "sys", "agenda_by_voice"); len(r) != 1 || r[0] != `{"on":false}` {
		t.Errorf("her log on the option, as a car ships: %v", r)
	}
	runningWith(t, Options{Home: startHome(t), AgendaByVoice: true}, func(c *Car) { // CONTROL
		if len(c.own) != 0 || voiceTools(nil, c.K, nil, nil, c.own...).Funcs[agendaToolName] != nil {
			t.Errorf("CONTROL: no Agenda served, and her voice has the tool: %d own", len(c.own))
		}
	})
}

// WHERE SHE HAS NO TOOL FOR IT, her prompt says what to do when asked for the agenda: show it and say that she cannot
// read it out yet; never that nothing gives her access. It follows the installed plugins' parts, and where there
// are none (no tool for the screen either) nothing is added.
func TestWithoutTheToolHerPromptSaysToShowTheAgenda(t *testing.T) {
	got := agendaOnScreen(func() string { return "# The screen\n\nYou can bring the car's applications onto its screen.\n" }, true, false)()
	if !strings.HasPrefix(got, "# The screen\n\nYou can bring the car's applications onto its screen.\n\n# What is coming\n\n") {
		t.Errorf("her plugins' parts with the Agenda's:\n%s", got)
	}
	for _, words := range []string{"bring the agenda onto the screen", "cannot read it out in the car yet", "Do not say that nothing gives you access", "name nothing that is in it"} {
		if !strings.Contains(got, words) {
			t.Errorf("her prompt lacks %q:\n%s", words, got)
		}
	}
	if got := agendaOnScreen(func() string { return "" }, true, false)(); got != "" {
		t.Errorf("with no plugin's part: %q", got)
	}
	// CONTROLS: with her tool for it, and where the Agenda is not served: the parts as they are
	for _, c := range [][2]bool{{true, true}, {false, false}, {false, true}} {
		if got := agendaOnScreen(func() string { return "PARTS" }, c[0], c[1])(); got != "PARTS" {
			t.Errorf("CONTROL served %v, by voice %v: %q", c[0], c[1], got)
		}
	}
	whole := withPlugins("CHARTER", agendaOnScreen(func() string { return "PARTS" }, true, false))
	if !strings.Contains(whole, "PARTS\n\n# What is coming") || strings.Count(whole, "# What is coming") != 1 {
		t.Errorf("her whole prompt:\n%s", whole)
	}
}
