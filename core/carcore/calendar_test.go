package carcore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nina-ai-dev/nina-core/timers"
	"github.com/perotheia/theia/go/limits"

	ag "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_agenda"
	np "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_page"
)

// A sign-in made up for these tests: none of its words is anybody's.
const (
	madeClient  = "client-MADEUP-1"
	madeSecret  = "secret-MADEUP-2"
	madeRefresh = "refresh-MADEUP-3"
	madeAccess  = "access-MADEUP-4"
	madeProject = "project-madeup-5"
)

var madeWords = []string{madeClient, madeSecret, madeRefresh, madeAccess, madeProject}

// google: a stand-in for Google's two ends, which counts what it is asked and keeps the last of each.
type google struct {
	srv      *httptest.Server
	mu       sync.Mutex
	tokens   int
	reads    int
	form     url.Values  // of the last token asked
	query    url.Values  // of the last read
	header   http.Header // of the last read
	projects []string    // x-goog-user-project of each read, "" when none
	token    func() (int, string)
	events   func(project string) (int, string)
	// her tasks (tasks_test.go): what its two ends answer, how often they were asked, and the last asked of each
	lists      func() (int, string)
	tasks      func(list string) (int, string)
	taskReads  int
	tasksQuery url.Values
	tasksHead  http.Header
}

func newGoogle(t *testing.T) *google {
	g := &google{}
	g.token = func() (int, string) { return 200, `{"access_token":"` + madeAccess + `","expires_in":3600}` }
	g.events = func(string) (int, string) { return 200, `{"items":[]}` }
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		g.mu.Lock()
		g.tokens++
		g.form = r.PostForm
		f := g.token
		g.mu.Unlock()
		status, body := f()
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	})
	mux.HandleFunc("/calendar/v3/calendars/primary/events", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		g.reads++
		g.query, g.header = r.URL.Query(), r.Header.Clone()
		g.projects = append(g.projects, r.Header.Get("x-goog-user-project"))
		f := g.events
		g.mu.Unlock()
		status, body := f(r.Header.Get("x-goog-user-project"))
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	})
	g.lists = func() (int, string) { return 200, `{"items":[]}` }
	g.tasks = func(string) (int, string) { return 200, `{"items":[]}` }
	mux.HandleFunc("/tasks/v1/users/@me/lists", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		g.taskReads++
		g.tasksHead = r.Header.Clone()
		f := g.lists
		g.mu.Unlock()
		status, body := f()
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	})
	mux.HandleFunc("/tasks/v1/lists/{list}/tasks", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		g.taskReads++
		g.tasksQuery, g.tasksHead = r.URL.Query(), r.Header.Clone()
		f := g.tasks
		g.mu.Unlock()
		status, body := f(r.PathValue("list"))
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	})
	g.srv = httptest.NewServer(mux)
	t.Cleanup(g.srv.Close)
	return g
}

func (g *google) asked() (tokens, reads int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.tokens, g.reads
}

// signIn writes a sign-in file as Nina's setup writes it, with these scopes (nil: the field is not there) and this
// project ("": none), and gives the calendar that reads it at the stand-in.
func signIn(t *testing.T, g *google, scopes []string, project string) (*googleCalendar, string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "google-token.json")
	writeSignIn(t, file, scopes, project)
	cal := newGoogleCalendar(file)
	cal.tokenURL, cal.apiURL, cal.tasksURL = g.srv.URL+"/token", g.srv.URL+"/calendar/v3", g.srv.URL+"/tasks/v1"
	return cal, file
}

func writeSignIn(t *testing.T, file string, scopes []string, project string) {
	t.Helper()
	k := map[string]any{"client_id": madeClient, "client_secret": madeSecret, "refresh_token": madeRefresh, "account": "nobody@example.com"}
	if scopes != nil {
		k["scopes"] = scopes
	}
	if project != "" {
		k["quota_project"] = project
	}
	b, _ := json.Marshal(k)
	if err := os.WriteFile(file, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func hasMade(s string) string {
	for _, w := range madeWords {
		if strings.Contains(s, w) {
			return w
		}
	}
	return ""
}

var (
	cet      = time.FixedZone("CET", 3600)
	calScope = []string{"openid", "https://www.googleapis.com/auth/calendar.events"}
	// What Google gives of a week: a meeting, an event of two whole days, one that was cancelled, one without a
	// title, and one from an evening over midnight; not in the order of their starts.
	weekItems = `{"items":[
	 {"status":"confirmed","summary":"Night train","location":"Platform 4","start":{"dateTime":"2026-12-23T22:30:00+01:00"},"end":{"dateTime":"2026-12-24T06:10:00+01:00"}},
	 {"status":"confirmed","summary":" Dentist ","start":{"dateTime":"2026-12-22T08:30:00Z"},"end":{"dateTime":"2026-12-22T09:15:00Z"}},
	 {"status":"confirmed","summary":"Fair","start":{"date":"2026-12-22"},"end":{"date":"2026-12-24"}},
	 {"status":"cancelled","summary":"Gone","start":{"dateTime":"2026-12-22T12:00:00+01:00"},"end":{"dateTime":"2026-12-22T13:00:00+01:00"}},
	 {"status":"confirmed","start":{"dateTime":"2026-12-25T10:00:00+01:00"},"end":{"dateTime":"2026-12-25T11:00:00+01:00"}}]}`
)

// THE CAR'S CALENDAR IS READ WITH ITS SIGN-IN: an access token is asked with the file's client and refresh token,
// the primary calendar's events with that token, on the person's project, for the days asked and each occurrence by
// itself. What comes back is dated in her zone, by its starts, without what was cancelled. The access token is kept
// while it lasts: asked again when it ends, and when the file is another sign-in.
func TestTheCarsCalendarIsReadWithItsSignIn(t *testing.T) {
	g := newGoogle(t)
	g.events = func(string) (int, string) { return 200, weekItems }
	cal, file := signIn(t, g, calScope, madeProject)
	clock := time.Date(2026, 12, 21, 9, 0, 0, 0, cet)
	cal.now = func() time.Time { return clock }
	from, to := time.Date(2026, 12, 21, 0, 0, 0, 0, cet), time.Date(2026, 12, 28, 0, 0, 0, 0, cet)
	evs, err := cal.read(context.Background(), from, to, cet)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range evs {
		got = append(got, fmt.Sprintf("%s|%s|%s|%v|%s", e.Title, e.Start.Format("2006-01-02T15:04Z07:00"), e.End.Format("2006-01-02T15:04Z07:00"), e.AllDay, e.Where))
	}
	want := []string{
		"Fair|2026-12-22T00:00+01:00|2026-12-24T00:00+01:00|true|",
		"Dentist|2026-12-22T09:30+01:00|2026-12-22T10:15+01:00|false|",
		"Night train|2026-12-23T22:30+01:00|2026-12-24T06:10+01:00|false|Platform 4",
		"(No title)|2026-12-25T10:00+01:00|2026-12-25T11:00+01:00|false|",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the events:\n got %s\nwant %s", strings.Join(got, "\n     "), strings.Join(want, "\n     "))
	}
	if f := g.form; f.Get("client_id") != madeClient || f.Get("client_secret") != madeSecret || f.Get("refresh_token") != madeRefresh || f.Get("grant_type") != "refresh_token" {
		t.Errorf("the access token was asked with %v", f)
	}
	if a := g.header.Get("Authorization"); a != "Bearer "+madeAccess {
		t.Errorf("the events were asked as %q", a)
	}
	if p := g.header.Get("x-goog-user-project"); p != madeProject {
		t.Errorf("the project that carries the call: %q", p)
	}
	q := g.query
	if q.Get("singleEvents") != "true" || q.Get("orderBy") != "startTime" || q.Get("timeMin") != "2026-12-21T00:00:00+01:00" || q.Get("timeMax") != "2026-12-28T00:00:00+01:00" {
		t.Errorf("the days asked of Google: %v", q)
	}
	if _, err := cal.read(context.Background(), from, to, cet); err != nil {
		t.Fatal(err)
	}
	if tokens, reads := g.asked(); tokens != 1 || reads != 2 {
		t.Errorf("two reads within the hour: %d tokens asked, %d reads; want 1 and 2", tokens, reads)
	}
	clock = clock.Add(59*time.Minute + 30*time.Second) // it ends within the minute: another
	if _, err := cal.read(context.Background(), from, to, cet); err != nil {
		t.Fatal(err)
	}
	if tokens, _ := g.asked(); tokens != 2 {
		t.Errorf("a read when the token is about to end: %d tokens asked, want 2", tokens)
	}
	if _, err := cal.read(context.Background(), from, to, cet); err != nil {
		t.Fatal(err)
	}
	if tokens, _ := g.asked(); tokens != 2 {
		t.Errorf("CONTROL: the next read with the new token: %d tokens asked, want 2", tokens)
	}
	writeSignIn(t, file, append(calScope, "https://www.googleapis.com/auth/tasks"), madeProject) // signed in again
	if _, err := cal.read(context.Background(), from, to, cet); err != nil {
		t.Fatal(err)
	}
	if tokens, _ := g.asked(); tokens != 3 {
		t.Errorf("a read after another sign-in: %d tokens asked, want 3", tokens)
	}
}

// A PROJECT THAT CANNOT CARRY THE CALL IS LEFT OUT: Google refuses the person's project (just made, or no longer
// hers): the same read once more without it. CONTROL: refused without it too: the read fails, and says so in one
// word of Google's. A sign-in that names no project is asked without one from the first.
func TestAProjectThatCannotCarryTheCallIsLeftOut(t *testing.T) {
	g := newGoogle(t)
	g.events = func(project string) (int, string) {
		if project != "" {
			return 403, `{"error":{"code":403,"status":"PERMISSION_DENIED","message":"project ` + project + ` is not usable"}}`
		}
		return 200, weekItems
	}
	cal, _ := signIn(t, g, calScope, madeProject)
	from := time.Date(2026, 12, 21, 0, 0, 0, 0, cet)
	evs, err := cal.read(context.Background(), from, from.AddDate(0, 0, 7), cet)
	if err != nil || len(evs) != 4 {
		t.Fatalf("the read: %d events, %v", len(evs), err)
	}
	if strings.Join(g.projects, ",") != madeProject+"," {
		t.Errorf("asked with the project, then without: %q", g.projects)
	}
	g.mu.Lock()
	g.projects = nil
	g.events = func(string) (int, string) {
		return 403, `{"error":{"code":403,"status":"PERMISSION_DENIED","message":"no"}}`
	}
	g.mu.Unlock()
	if _, err := cal.read(context.Background(), from, from.AddDate(0, 0, 7), cet); err == nil || err.Error() != "google's calendar: 403 PERMISSION_DENIED" {
		t.Errorf("CONTROL: refused either way: %v", err)
	}
	if len(g.projects) != 2 {
		t.Errorf("CONTROL: asked %d times, want twice and no more", len(g.projects))
	}
	g2 := newGoogle(t)
	bare, _ := signIn(t, g2, calScope, "")
	if _, err := bare.read(context.Background(), from, from.AddDate(0, 0, 7), cet); err != nil || strings.Join(g2.projects, ",") != "" || len(g2.projects) != 1 {
		t.Errorf("a sign-in without a project: %v, asked as %q", err, g2.projects)
	}
}

// NO SIGN-IN, NO CALENDAR, AND GOOGLE IS NOT ASKED: no file; a file that is no sign-in; one without a refresh
// token; one whose grant has no calendar in it; one whose person chose other services and not the calendar: each
// says which it is. CONTROL: a grant with the calendar to read only, a file of an older setup that names no scopes,
// and a sign-in with no choice kept, are asked.
func TestWithoutASignInThatGrantsItThereIsNoCalendar(t *testing.T) {
	g := newGoogle(t)
	from := time.Date(2026, 12, 21, 0, 0, 0, 0, cet)
	read := func(cal *googleCalendar) error {
		_, err := cal.read(context.Background(), from, from.AddDate(0, 0, 7), cet)
		return err
	}
	cal, file := signIn(t, g, []string{"openid", "https://www.googleapis.com/auth/tasks"}, madeProject)
	if err := read(cal); !errors.Is(err, errNoCalendar) || err != notGranted || cal.signedIn() {
		t.Errorf("a grant with tasks alone: %v, signed in %v", err, cal.signedIn())
	}
	os.WriteFile(file, []byte(`{"client_id":"`+madeClient+`","scopes":["https://www.googleapis.com/auth/calendar"]}`), 0o600)
	if err := read(cal); !errors.Is(err, errNoCalendar) || err != noSignIn {
		t.Errorf("no refresh token: %v", err)
	}
	os.WriteFile(file, []byte(`not a sign-in`), 0o600)
	if err := read(cal); !errors.Is(err, errNoCalendar) {
		t.Errorf("a file that is no sign-in: %v", err)
	}
	os.Remove(file)
	if err := read(cal); !errors.Is(err, errNoCalendar) || err != noSignInFile || cal.signedIn() {
		t.Errorf("no file: %v, signed in %v", err, cal.signedIn())
	}
	writeSignIn(t, file, calScope, madeProject) // granted, and the person chose tasks alone of it
	choice := strings.TrimSuffix(file, ".json") + "-services.json"
	os.WriteFile(choice, []byte(`{"services":["tasks"]}`), 0o600)
	if err := read(cal); err != notChosen || cal.signedIn() {
		t.Errorf("the person's choice without the calendar: %v, signed in %v", err, cal.signedIn())
	}
	os.WriteFile(choice, []byte(`{"services":[]}`), 0o600)
	if err := read(cal); err != notChosen {
		t.Errorf("the person's choice of nothing: %v", err)
	}
	if tokens, reads := g.asked(); tokens != 0 || reads != 0 {
		t.Errorf("Google was asked %d tokens and %d reads with nobody signed in", tokens, reads)
	}
	os.WriteFile(choice, []byte(`{"services":["tasks","calendar"]}`), 0o600)
	writeSignIn(t, file, []string{"https://www.googleapis.com/auth/calendar.readonly"}, "")
	if err := read(cal); err != nil || !cal.signedIn() {
		t.Errorf("CONTROL: a grant to read the calendar, and chosen: %v", err)
	}
	os.WriteFile(choice, []byte(`{}`), 0o600) // a file that keeps no choice: as none
	writeSignIn(t, file, nil, "")
	if err := read(cal); err != nil {
		t.Errorf("CONTROL: a sign-in that names no scopes: %v", err)
	}
	os.Remove(choice)
	if err := read(cal); err != nil {
		t.Errorf("CONTROL: no choice kept: %v", err)
	}
	if _, reads := g.asked(); reads != 3 {
		t.Errorf("CONTROL: %d reads, want 3", reads)
	}
}

// NOTHING OF THE SIGN-IN IS IN AN ERROR'S WORDS, whatever Google or the network echoes: the token end refusing
// with the refresh token in its description; the calendar failing with the access token in its body; an end that is
// not there (the address asked, with the person's days, is not said either).
func TestNothingOfTheSignInIsInAnErrorsWords(t *testing.T) {
	g := newGoogle(t)
	cal, _ := signIn(t, g, calScope, madeProject)
	from := time.Date(2026, 12, 21, 0, 0, 0, 0, cet)
	read := func() string {
		t.Helper()
		_, err := cal.read(context.Background(), from, from.AddDate(0, 0, 7), cet)
		if err == nil {
			t.Fatal("the read did not fail")
		}
		if w := hasMade(err.Error()); w != "" {
			t.Errorf("the error says %q of the sign-in: %s", w, err)
		}
		return err.Error()
	}
	g.token = func() (int, string) {
		return 400, `{"error":"invalid_grant","error_description":"Token ` + madeRefresh + ` of ` + madeClient + ` (` + madeSecret + `) has been expired or revoked."}`
	}
	if got := read(); got != "google's token end: 400 invalid_grant" {
		t.Errorf("the token end refusing: %q", got)
	}
	g.token = func() (int, string) { return 200, `{"access_token":"` + madeAccess + `","expires_in":3600}` }
	g.events = func(string) (int, string) {
		return 500, `<html>Bearer ` + madeAccess + ` on ` + madeProject + `</html>`
	}
	if got := read(); got != "google's calendar: 500 " {
		t.Errorf("the calendar failing: %q", got)
	}
	g.events = func(string) (int, string) { return 401, `{"error":{"status":"UNAUTHENTICATED"}}` }
	before, _ := g.asked()
	read()
	g.events = func(string) (int, string) { return 200, `{"items":[]}` }
	if _, err := cal.read(context.Background(), from, from.AddDate(0, 0, 7), cet); err != nil {
		t.Fatal(err)
	}
	if after, _ := g.asked(); after != before+1 {
		t.Errorf("after Google did not take the access token, the next read asked %d more, want 1", after-before)
	}
	g.srv.Close()
	cal.mu.Lock()
	cal.access = ""
	cal.mu.Unlock()
	got := read()
	if got != "google's token end: no answer" || strings.Contains(got, "127.0.0.1") || strings.Contains(got, "2026") {
		t.Errorf("an end that is not there: %q", got)
	}
}

// WHAT IS COMING WITH A CALENDAR: its events that have not ended stand with her timers, by their starts: one going
// on now first, with its own start and its end; at one moment the event before the timer; one of whole days as
// such; the account as the read made it; words cut to the model's bound; the first twelve of both, and how many
// more. CONTROL: an event that has ended is not coming.
func TestWhatIsComingWithACalendar(t *testing.T) {
	now := at(1000)
	long := strings.Repeat("ä", 60)
	evs := []calendarEvent{
		{Title: "over", Start: at(100), End: at(900)},
		{Title: "now on", Start: at(800), End: at(1500)},
		{Title: "same moment", Start: at(1300), End: at(1400)},
		{Title: long, Start: at(2000), End: at(2600)},
		{Title: "whole day", Start: at(0), End: at(86400), AllDay: true},
	}
	st := comingWith([]timers.Item{{Number: 1, Text: "the eggs", At: at(1300)}, {Number: 2, Text: "rang", At: at(900)}},
		evs, ag.AgendaAccount_AgendaAccount_AGENDA_SIGNED_IN, now)
	var got []string
	for _, c := range st.Coming {
		kind := "timer"
		if c.Kind == ag.AgendaKind_AgendaKind_AGENDA_EVENT {
			kind = "event"
		}
		got = append(got, fmt.Sprintf("%s/%s/%d/%d/%v", kind, c.What, c.At, c.End, c.AllDay))
	}
	want := []string{"event/whole day/0/86400/true", "event/now on/800/1500/false", "event/same moment/1300/1400/false",
		"timer/the eggs/1300/0/false", "event/" + strings.Repeat("ä", 47) + "/2000/2600/false"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("the list:\n got %v\nwant %v", got, want)
	}
	if st.Account != ag.AgendaAccount_AgendaAccount_AGENDA_SIGNED_IN || st.More != 0 {
		t.Errorf("the account %v, %d more", st.Account, st.More)
	}
	if err := limits.Check(st); err != nil {
		t.Errorf("the state against the model's bounds: %v", err)
	}
	var many []calendarEvent
	for i := 0; i < 10; i++ {
		many = append(many, calendarEvent{Title: fmt.Sprint("e", i), Start: at(int64(2000 + i)), End: at(int64(3000 + i))})
	}
	var ts []timers.Item
	for i := 1; i <= 5; i++ {
		ts = append(ts, timers.Item{Number: i, At: at(int64(1500 + i))})
	}
	st = comingWith(ts, many, ag.AgendaAccount_AgendaAccount_AGENDA_UNREACHABLE, now)
	if len(st.Coming) != 12 || st.More != 3 || st.Coming[0].Kind != ag.AgendaKind_AgendaKind_AGENDA_TIMER || st.Coming[11].What != "e6" ||
		st.Account != ag.AgendaAccount_AgendaAccount_AGENDA_UNREACHABLE {
		t.Errorf("fifteen of both: %d listed, %d more, first %v, last %q, account %v", len(st.Coming), st.More, st.Coming[0].Kind, st.Coming[11].What, st.Account)
	}
	if err := limits.Check(st); err != nil {
		t.Errorf("fifteen against the model's bounds: %v", err)
	}
}

// THE CALENDAR IS READ AGAIN SOONER AFTER GOOGLE WAS NOT REACHED: a car that starts before its network does not
// say 'unreachable' for minutes: as her other services (retryWait), 1 s after the first failure, then twice as long
// each time, never later than a minute (the owner, 28 December 2026). CONTROL: after a read that came, the usual.
func TestTheCalendarIsReadAgainSoonerAfterGoogleWasNotReached(t *testing.T) {
	was := retryJitter
	retryJitter = func() float64 { return 1 }
	t.Cleanup(func() { retryJitter = was })
	var got []string
	for n := 0; n <= 7; n++ {
		got = append(got, lookAfter(n).String())
	}
	if want := "5m0s 1s 2s 4s 8s 16s 32s 1m0s"; strings.Join(got, " ") != want {
		t.Errorf("after 0 to 7 failures in a row: %v, want %s", got, want)
	}
}

// panelCard: the Agenda's card with a calendar at the stand-in, its reads for the panel made before the answer, and
// what the page was told and her log said kept.
func panelCard(t *testing.T, cal *googleCalendar, now time.Time) (c *agendaCard, told *[]map[string]any, logged *[]string) {
	told, logged = &[]map[string]any{}, &[]string{}
	c = &agendaCard{start: "s1", now: func() time.Time { return now }, cal: cal,
		log: func(kind string, data map[string]any) {
			b, _ := json.Marshal(data)
			*logged = append(*logged, kind+" "+string(b))
		}}
	c.tell = func(e *np.PageEvent) {
		var m map[string]any
		if e.Plugin != agendaCardID || e.Start != "s1" || e.Name != "ev" || json.Unmarshal(e.Body, &m) != nil {
			t.Errorf("the page was told %v", e)
		}
		if err := limits.Check(e); err != nil {
			t.Errorf("the event against the model's bounds: %v", err)
		}
		m["#"] = e.Number
		*told = append(*told, m)
	}
	return c, told, logged
}

// THE CALENDAR PANEL IS ANSWERED WITH ITS DAYS: the read is taken at once and the panel is told the events of the
// days it asked, in Live's form: each event on each day it covers (from 00:00 where it began earlier, to 24:00 where
// it goes on), whole days as such and first in their day, nothing outside the days. Google failing: no events and
// Live's sentence, the reason in her log without a word of the sign-in. An event is not added from a car: refused,
// and Google is not asked. The sign-in gone: the sentence of no calendar, as before. Tasks: as before.
func TestTheCalendarPanelIsAnsweredWithItsDays(t *testing.T) {
	g := newGoogle(t)
	g.events = func(string) (int, string) { return 200, weekItems }
	cal, file := signIn(t, g, calScope, madeProject)
	c, told, logged := panelCard(t, cal, time.Date(2026, 12, 22, 14, 0, 0, 0, cet))
	do := func(action, arg string) (uint32, map[string]any, *np.PageEvent) {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"action": action, "arg": arg})
		status, out, e := c.answer("/api/do", body)
		var answer map[string]any
		if json.Unmarshal(out, &answer) != nil {
			t.Fatalf("%s: the answer is no JSON: %s", action, out)
		}
		return status, answer, e
	}
	status, answer, e := do("calendar_read", `{"from":"2026-12-22","days":3}`)
	if status != 200 || answer["ok"] != true || e != nil || len(*told) != 1 {
		t.Fatalf("the read: %d %v, an event with the answer %v, told %d", status, answer, e, len(*told))
	}
	ev := (*told)[0]
	if ev["ev"] != "calendar" || ev["from"] != "2026-12-22" || ev["days"] != 3.0 || ev["zone"] != "CET" || ev["error"] != nil || ev["#"] != uint64(1) {
		t.Errorf("the calendar's event: %v", ev)
	}
	var got []string
	for _, x := range ev["events"].([]any) {
		d := x.(map[string]any)
		got = append(got, fmt.Sprintf("%v %v-%v %v %v %v", d["date"], d["time"], d["end"], d["all_day"], d["title"], d["where"]))
	}
	want := []string{
		"2026-12-22 <nil>-<nil> true Fair <nil>",
		"2026-12-22 09:30-10:15 <nil> Dentist <nil>",
		"2026-12-23 <nil>-<nil> true Fair <nil>",
		"2026-12-23 22:30-24:00 <nil> Night train Platform 4",
		"2026-12-24 00:00-06:10 <nil> Night train Platform 4",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("its days:\n got %s\nwant %s", strings.Join(got, "\n     "), strings.Join(want, "\n     "))
	}
	if q := g.query; q.Get("timeMin") != "2026-12-22T00:00:00+01:00" || q.Get("timeMax") != "2026-12-25T00:00:00+01:00" {
		t.Errorf("the days asked of Google: %v %v", q.Get("timeMin"), q.Get("timeMax"))
	}
	if do("calendar_read", ""); (*told)[1]["from"] != "2026-12-22" || (*told)[1]["days"] != 7.0 || g.query.Get("timeMax") != "2026-12-29T00:00:00+01:00" {
		t.Errorf("with nothing asked: today and seven days: %v, to %v", (*told)[1], g.query.Get("timeMax"))
	}

	g.events = func(string) (int, string) {
		return 503, `{"error":{"status":"UNAVAILABLE","message":"` + madeAccess + `"}}`
	}
	do("calendar_read", "")
	if ev := (*told)[2]; ev["error"] != calendarFailed || len(ev["events"].([]any)) != 0 {
		t.Errorf("Google failing: the panel was told %v", ev)
	}
	if l := (*logged)[len(*logged)-1]; !strings.HasPrefix(l, "agenda_calendar ") || !strings.Contains(l, "503 UNAVAILABLE") || hasMade(l) != "" {
		t.Errorf("her log of it: %v", *logged)
	}
	g.events = func(string) (int, string) { return 200, weekItems }

	_, reads := g.asked()
	status, answer, e = do("calendar_add", `{"title":"Dentist","date":"2026-12-28","start":"10:00","end":"11:00"}`)
	if status != 404 || answer["error"] != noAddWords || e != nil || len(*told) != 3 {
		t.Errorf("an event added: %d %v %v, told %d", status, answer, e, len(*told))
	}
	if _, after := g.asked(); after != reads {
		t.Errorf("Google was asked when an event was added")
	}
	status, _, e = do("tasks_read", `{"list":"shopping"}`)
	if status != 200 || e == nil || !strings.Contains(string(e.Body), noTasksWords) {
		t.Errorf("CONTROL: her tasks, as before: %d %v", status, e)
	}

	os.Remove(file)
	status, _, e = do("calendar_read", "")
	if status != 200 || e == nil || !strings.Contains(string(e.Body), noCalendarWords) || len(*told) != 3 {
		t.Errorf("the sign-in gone: %d %v, told %d", status, e, len(*told))
	}
	if status, _, e := do("calendar_add", `{"title":"x","date":"2026-12-28"}`); status != 200 || e == nil || !strings.Contains(string(e.Body), noCalendarWords) {
		t.Errorf("an event added with nobody signed in, as before: %d %v", status, e)
	}
	for _, l := range *logged {
		if w := hasMade(l); w != "" {
			t.Errorf("her log says %q of the sign-in: %s", w, l)
		}
	}
}

// THE LIST FOLLOWS THE CALENDAR: a look that reads it: the account signed in and its events in the list, the list's
// number up by one; the same again: nothing new to tell. Google not reached: the account unreachable AND THE EVENTS
// STAY. The sign-in gone: not signed in, her timers alone. Her log says each of these once, not at each look, and
// nothing of the sign-in.
func TestTheListFollowsTheCalendar(t *testing.T) {
	g := newGoogle(t)
	g.events = func(string) (int, string) { return 200, weekItems }
	cal, file := signIn(t, g, calScope, madeProject)
	now := time.Date(2026, 12, 22, 14, 0, 0, 0, cet)
	c, _, logged := panelCard(t, cal, now)
	items := []timers.Item{{Number: 1, Text: "the eggs", At: now.Add(time.Hour)}}
	if st := c.news(items); st == nil || len(st.Coming) != 1 || st.Account != ag.AgendaAccount_AgendaAccount_AGENDA_NOT_SIGNED_IN || st.Stamp.Revision != 1 {
		t.Fatalf("before any look: %v", st)
	}
	c.look(context.Background())
	st := c.news(items)
	if st == nil || st.Account != ag.AgendaAccount_AgendaAccount_AGENDA_SIGNED_IN || st.Stamp.Revision != 2 {
		t.Fatalf("after a look: %v", st)
	}
	var got []string
	for _, x := range st.Coming {
		got = append(got, x.What)
	}
	// 14:00 on the 22nd: the dentist is over; the fair goes on; the eggs in an hour; then the train and the 25th
	if strings.Join(got, "|") != "Fair|the eggs|Night train|(No title)" {
		t.Errorf("what is coming: %v", got)
	}
	if q := g.query; q.Get("timeMin") != "2026-12-22T14:00:00+01:00" || q.Get("timeMax") != "2026-12-29T14:00:00+01:00" {
		t.Errorf("the list reads the week from now: %v %v", q.Get("timeMin"), q.Get("timeMax"))
	}
	c.look(context.Background())
	if st := c.news(items); st != nil {
		t.Errorf("the same calendar again: told %v", st)
	}
	g.events = func(string) (int, string) { return 500, `{}` }
	c.look(context.Background())
	c.look(context.Background())
	st = c.news(items)
	if st == nil || st.Account != ag.AgendaAccount_AgendaAccount_AGENDA_UNREACHABLE || len(st.Coming) != 4 || st.Stamp.Revision != 3 {
		t.Errorf("Google not reached: %v", st)
	}
	os.Remove(file)
	c.look(context.Background())
	st = c.news(items)
	if st == nil || st.Account != ag.AgendaAccount_AgendaAccount_AGENDA_NOT_SIGNED_IN || len(st.Coming) != 1 || st.Coming[0].What != "the eggs" {
		t.Errorf("the sign-in gone: %v", st)
	}
	var said []string
	for _, l := range *logged {
		if w := hasMade(l); w != "" {
			t.Errorf("her log says %q of the sign-in: %s", w, l)
		}
		var d map[string]any
		json.Unmarshal([]byte(strings.TrimPrefix(l, "agenda_calendar ")), &d)
		said = append(said, fmt.Sprintf("%v/%v", d["account"], d["events"]))
		if (d["account"] == "not signed in") != (d["why"] == string(noSignInFile)) || (d["account"] == "unreachable") != (d["error"] == "google's calendar: 500 ") {
			t.Errorf("her log's reason: %s", l)
		}
	}
	if strings.Join(said, " ") != "signed in/4 unreachable/4 not signed in/0" {
		t.Errorf("her log of the calendar, once for each change: %v", *logged)
	}
	(&agendaCard{now: func() time.Time { return now }}).look(context.Background()) // CONTROL: a car with no calendar: nothing is read
}
