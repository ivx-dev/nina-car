package carcore

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/nina-ai-dev/nina-core/timers"
	"github.com/perotheia/theia/go/limits"

	ag "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_agenda"
)

// What is coming in a car with no calendar: her timers that have a time still to come, the next first (Live's own
// list: one that waits for an occasion, or whose time has passed, is not coming); the account says that nobody's
// calendar is here; words cut to the model's bound; the first twelve, and how many more.
func TestWhatIsComingInACarWithNoCalendar(t *testing.T) {
	now := at(1000)
	long := strings.Repeat("ä", 60) // 120 bytes
	st := comingOf([]timers.Item{
		{Number: 1, Text: "the eggs", At: at(1900)},
		{Number: 2, Text: "when home", When: "when you arrive"}, // no time: not coming
		{Number: 3, Text: long, At: at(1300)},
		{Number: 4, Text: "rang", At: at(900)}, // passed
		{Number: 5, Text: "wake", At: at(1300), When: "every day at 07:00"},
	}, now)
	var got []string
	for _, c := range st.Coming {
		got = append(got, fmt.Sprintf("%s/%s/%d", c.Kind, c.What, c.At))
	}
	timer := ag.AgendaKind_AgendaKind_AGENDA_TIMER.String()
	want := []string{timer + "/" + strings.Repeat("ä", 47) + "/1300", timer + "/wake/1300", timer + "/the eggs/1900"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("the list:\n got %v\nwant %v", got, want)
	}
	if st.Account != ag.AgendaAccount_AgendaAccount_AGENDA_NOT_SIGNED_IN {
		t.Errorf("the account: %v", st.Account)
	}
	if w := st.Coming[0].What; len(w) > agendaWhat || !utf8.ValidString(w) {
		t.Errorf("its words, cut: %d bytes, valid %v", len(w), utf8.ValidString(w))
	}
	if err := limits.Check(st); err != nil {
		t.Errorf("the state against the model's bounds: %v", err)
	}
	var many []timers.Item
	for i := 1; i <= 15; i++ {
		many = append(many, timers.Item{Number: i, At: at(int64(3000 - i))})
	}
	st = comingOf(many, now)
	if len(st.Coming) != 12 || st.More != 3 || st.Coming[0].At != 2985 {
		t.Errorf("fifteen: %d listed, %d more, the first at %d; want 12, 3, 2985", len(st.Coming), st.More, st.Coming[0].At)
	}
	if err := limits.Check(st); err != nil {
		t.Errorf("fifteen against the model's bounds: %v", err)
	}
	if st := comingOf(nil, now); len(st.Coming) != 0 || st.More != 0 || st.Account != ag.AgendaAccount_AgendaAccount_AGENDA_NOT_SIGNED_IN {
		t.Errorf("CONTROL: she keeps no timer: %v", st)
	}
}

// The state's number goes up when what a view would show changed, and only then; a state is told once.
func TestTheAgendasNumberCountsChanges(t *testing.T) {
	clock := at(1000)
	c := &agendaCard{start: "s1", now: func() time.Time { return clock }, log: func(string, map[string]any) {}}
	one := []timers.Item{{Number: 1, Text: "tea", At: at(1500)}}
	if st := c.state(one); st.Stamp.Revision != 1 || st.Stamp.Start != "s1" || len(st.Coming) != 1 {
		t.Fatalf("the first state: %v", st)
	}
	if st := c.state(one); st.Stamp.Revision != 1 {
		t.Errorf("read again, nothing changed: number %d", st.Stamp.Revision)
	}
	if st := c.news(one); st == nil || st.Stamp.Revision != 1 {
		t.Fatalf("never told, and there is no news: %v", st)
	}
	if st := c.news(one); st != nil {
		t.Errorf("told, nothing changed, and told again: %v", st)
	}
	two := append(one, timers.Item{Number: 2, Text: "call", At: at(1200)})
	if st := c.news(two); st == nil || st.Stamp.Revision != 2 || st.Coming[0].What != "call" {
		t.Errorf("a timer more: %v", st)
	}
	clock = at(1300) // one has rung and is gone from what is coming, her list the same
	if st := c.news(two); st == nil || st.Stamp.Revision != 3 || len(st.Coming) != 1 {
		t.Errorf("one's time has passed: %v", st)
	}
}

// What the page's three panels ask is answered as Nina Live answers with nothing signed in: a read of her calendar or
// her tasks is taken, and the event the panel waits for comes with no items and one sentence, numbered. Her notes are
// refused with the sentence. Anything else is not in the car.
func TestTheAgendasPanelsAreAnsweredWithNothingSignedIn(t *testing.T) {
	var refused []string
	c := &agendaCard{start: "s1", now: func() time.Time { return time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC) },
		log: func(kind string, d map[string]any) {
			refused = append(refused, fmt.Sprint(kind, " ", d["action"], d["path"]))
		}}
	do := func(action, arg string) (uint32, map[string]any, map[string]any, uint64) {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"action": action, "arg": arg})
		status, out, e := c.answer("/api/do", body)
		var answer, event map[string]any
		if json.Unmarshal(out, &answer) != nil {
			t.Fatalf("%s: the answer is no JSON: %s", action, out)
		}
		if e == nil {
			return status, answer, nil, 0
		}
		if e.Plugin != agendaCardID || e.Start != "s1" || e.Name != "ev" || json.Unmarshal(e.Body, &event) != nil {
			t.Fatalf("%s: the event: %v", action, e)
		}
		if err := limits.Check(e); err != nil {
			t.Errorf("%s: the event against the model's bounds: %v", action, err)
		}
		return status, answer, event, e.Number
	}
	status, answer, e, n := do("calendar_read", `{"from":"2026-12-21","days":7}`)
	if status != 200 || answer["ok"] != true || n != 1 {
		t.Fatalf("her calendar read: %d %v, event number %d", status, answer, n)
	}
	if e["ev"] != "calendar" || e["from"] != "2026-12-21" || e["days"] != 7.0 || e["error"] != noCalendarWords || e["zone"] != "UTC" {
		t.Errorf("the calendar's event: %v", e)
	}
	if ev, ok := e["events"].([]any); !ok || len(ev) != 0 {
		t.Errorf("its events are a list with nothing in it, not %v", e["events"])
	}
	if _, _, e, n := do("calendar_read", ""); e["from"] != "2026-12-24" || e["days"] != 7.0 || n != 2 {
		t.Errorf("with nothing asked: today and Live's seven days, the second event: %v, number %d", e, n)
	}
	if _, _, e, _ := do("calendar_read", `{"days":99}`); e["days"] != 42.0 {
		t.Errorf("more days than Live reads: %v", e["days"])
	}
	if status, answer, e, _ := do("calendar_read", `{"from":"tomorrow"}`); status != 400 || e != nil || answer["error"] == nil {
		t.Errorf("a day that is none: %d %v %v", status, answer, e)
	}
	if status, _, e, _ := do("calendar_add", `{"title":"Dentist","date":"2026-12-28"}`); status != 200 || e["error"] != noCalendarWords {
		t.Errorf("an event added with no calendar: %d %v", status, e)
	}
	status, _, e, _ = do("tasks_read", `{"list":"shopping"}`)
	if status != 200 || e["ev"] != "tasks" || e["list"] != "shopping" || e["error"] != noTasksWords {
		t.Errorf("her tasks read: %d %v", status, e)
	}
	for _, k := range []string{"lists", "items"} {
		if l, ok := e[k].([]any); !ok || len(l) != 0 {
			t.Errorf("her tasks' %s are a list with nothing in it, not %v", k, e[k])
		}
	}
	for _, a := range []string{"task_add", "task_done"} {
		if status, _, e, _ := do(a, `{"title":"milk","id":"1"}`); status != 200 || e["ev"] != "tasks" || e["error"] != noTasksWords {
			t.Errorf("%s with no task list: %d %v", a, status, e)
		}
	}
	before := len(refused)
	for _, a := range []string{"notes_read", "note_add", "note_remove"} {
		if status, answer, e, _ := do(a, `{"words":""}`); status != 404 || e != nil || answer["error"] != noNotesWords {
			t.Errorf("%s: %d %v %v", a, status, answer, e)
		}
	}
	if status, answer, e, _ := do("persona", "teodor"); status != 404 || e != nil || !strings.Contains(fmt.Sprint(answer["error"]), "not in the car yet (persona)") {
		t.Errorf("CONTROL: an action that is no panel's of the Agenda: %d %v %v", status, answer, e)
	}
	if len(refused)-before != 4 {
		t.Errorf("her log has %d refusals of these four, want 4: %v", len(refused)-before, refused)
	}
	if status, out, e := c.answer("/api/prefs", []byte(`{"action":"calendar_read","arg":""}`)); status != 404 || e != nil || !strings.Contains(string(out), "not in the car") {
		t.Errorf("CONTROL: another path: %d %s", status, out)
	}
	if status, out, e := c.answer("/api/do", []byte(`{"action":"calendar_read","arg":"{not json"}`)); status != 400 || e != nil {
		t.Errorf("an argument that is no JSON: %d %s", status, out)
	}
}
