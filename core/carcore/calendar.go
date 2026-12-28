package carcore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// The calendar of the account a car carries (the owner, 24 December 2026: "whose account a shared car carries for
// calendar and tasks - its logged account"; and a real calendar in Agenda): READ, for what is coming and for the
// Calendar panel, and nothing else. Nina Live reads a calendar through its Google plugin, a module the car has not;
// here her core asks Google itself, with the sign-in that Nina's setup wrote:
//
//	HOME/.config/nina/google-token.json            {client_id, client_secret, refresh_token, scopes, quota_project, ...}
//	HOME/.config/nina/google-token-services.json   {"services": [...]}: what the person chose of it, when kept
//
// The file is the person's sign-in: it is opened by this program alone and nothing of it is said anywhere: not in
// her log, not in an event, not in the words of an error (an error says the end asked, its status and one word of
// Google's own, letters only). No file, no refresh token in it, or a sign-in that did not grant the calendar: no
// calendar is signed in, as before; and none where the person's kept choice of services has no calendar in it,
// whatever Google granted. She adds no event, reads no tasks, and her model is told nothing of it.

const (
	googleTokenURL    = "https://oauth2.googleapis.com/token"
	googleCalendarURL = "https://www.googleapis.com/calendar/v3"
	calendarScope     = "https://www.googleapis.com/auth/calendar" // and what begins with it (.events, .readonly)
	calendarWait      = 15 * time.Second                           // one read, both of Google's ends
	calendarEvery     = 5 * time.Minute                            // what is coming is read anew
	calendarMostRead  = 250                                        // events of one read: a month's
	calendarMostBytes = 2 << 20
)

// errNoCalendar: nobody's calendar is signed in here. Each case of it is a noCalendar, which says why, for her log.
var errNoCalendar = errors.New("no calendar is signed in")

type noCalendar string

func (e noCalendar) Error() string        { return string(e) }
func (e noCalendar) Is(target error) bool { return target == errNoCalendar }

const (
	noSignInFile  = noCalendar("no sign-in file")
	noSignIn      = noCalendar("the file is no sign-in")
	notGranted    = noCalendar("the sign-in did not grant the calendar")
	notChosen     = noCalendar("the person's choice of services has no calendar")
	chosenService = "calendar" // its name in that choice
)

// calendarEvent: one event as Google dates it: from Start to End; all day: from the first day's midnight to the
// midnight after its last, in her zone.
type calendarEvent struct {
	Start, End   time.Time
	AllDay       bool
	Title, Where string
}

// googleCalendar: the primary calendar of the sign-in in file. Its ends are Google's; a test names its own.
type googleCalendar struct {
	file     string
	tokenURL string
	apiURL   string
	tasksURL string // the account's tasks (tasks.go)
	client   *http.Client
	now      func() time.Time
	wait     func(failures int) time.Duration // lookAfter, as the card's loop asks it (a test: its own, not to wait)
	changed  <-chan struct{}                  // the network changed (netWatch.Changed): read at once after a failure; nil: never

	mu     sync.Mutex
	access string    // the access token, kept while it lasts
	until  time.Time // and until when
	of     string    // the state of the file it was made from: a new sign-in asks anew
}

func newGoogleCalendar(file string) *googleCalendar {
	return &googleCalendar{file: file, tokenURL: googleTokenURL, apiURL: googleCalendarURL, tasksURL: googleTasksURL,
		client: &http.Client{Timeout: calendarWait}, now: time.Now, wait: lookAfter}
}

// grant: the sign-in as the file has it now.
type grant struct {
	ClientID     string   `json:"client_id"`
	ClientSecret string   `json:"client_secret"`
	RefreshToken string   `json:"refresh_token"`
	Scopes       []string `json:"scopes"`
	QuotaProject string   `json:"quota_project"`
	state        string
}

// grant reads the file: a noCalendar when there is none, when it is no sign-in, when the sign-in did not grant the
// calendar (a file that names no scopes at all is of an older setup: Google says), or when the person's choice,
// kept beside it, leaves the calendar out (no choice kept: the calendar is in, as in her setup).
func (g *googleCalendar) grant() (*grant, error) {
	k, why := g.grantOf(calendarScope, chosenService)
	if why != "" {
		return nil, why
	}
	return k, nil
}

// grantOf reads the file for one of the account's services (the calendar, the tasks: tasks.go): the sign-in, or why
// there is none for it, in the calendar's own four words (noSignInFile, noSignIn, notGranted, notChosen): scope is
// what Google granted for it (and what begins with it), service its name in the person's kept choice.
func (g *googleCalendar) grantOf(scope, service string) (*grant, noCalendar) {
	st, err := os.Stat(g.file)
	if err != nil {
		return nil, noSignInFile
	}
	b, err := os.ReadFile(g.file)
	if err != nil {
		return nil, noSignInFile
	}
	var k grant
	if json.Unmarshal(b, &k) != nil || k.ClientID == "" || k.RefreshToken == "" {
		return nil, noSignIn
	}
	granted := len(k.Scopes) == 0
	for _, s := range k.Scopes {
		granted = granted || strings.HasPrefix(s, scope)
	}
	if !granted {
		return nil, notGranted
	}
	var choice struct {
		Services *[]string `json:"services"`
	}
	if b, err := os.ReadFile(strings.TrimSuffix(g.file, filepath.Ext(g.file)) + "-services.json"); err == nil &&
		json.Unmarshal(b, &choice) == nil && choice.Services != nil {
		chosen := false
		for _, s := range *choice.Services {
			chosen = chosen || s == service
		}
		if !chosen {
			return nil, notChosen
		}
	}
	k.state = fmt.Sprintf("%d/%d", st.ModTime().UnixNano(), st.Size())
	return &k, ""
}

// signedIn: a sign-in with the calendar is in the file now. Whether Google still takes it, a read says.
func (g *googleCalendar) signedIn() bool {
	_, err := g.grant()
	return err == nil
}

// word: one word of Google's own about a refusal, as it may be said: letters, digits and _ alone, at most 40.
func word(s string) string {
	out := []byte{}
	for i := 0; i < len(s) && len(out) < 40; i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' {
			out = append(out, c)
		}
	}
	return string(out)
}

// failed: why an end of Google's did not answer, without the address asked (a query is the person's days) and
// without anything Google or the network may have echoed.
func failed(end string, err error) error {
	var u *url.Error
	if errors.As(err, &u) {
		err = u.Err
	}
	why := "no answer"
	switch {
	case errors.Is(err, context.DeadlineExceeded) || os.IsTimeout(err):
		why = "no answer in time"
	case errors.Is(err, context.Canceled):
		why = "given up"
	}
	return fmt.Errorf("%s: %s", end, why)
}

// token: an access token for the sign-in, asked of Google when none is kept or the kept one ends within a minute.
func (g *googleCalendar) token(ctx context.Context, k *grant) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.access != "" && g.of == k.state && g.now().Before(g.until.Add(-time.Minute)) {
		return g.access, nil
	}
	g.access = ""
	form := url.Values{"client_id": {k.ClientID}, "refresh_token": {k.RefreshToken}, "grant_type": {"refresh_token"}}
	if k.ClientSecret != "" {
		form.Set("client_secret", k.ClientSecret)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", errors.New("google's token end: no such address")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := g.client.Do(req)
	if err != nil {
		return "", failed("google's token end", err)
	}
	defer res.Body.Close()
	var a struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		Error       string `json:"error"`
	}
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	if json.Unmarshal(b, &a) != nil || res.StatusCode != http.StatusOK || a.AccessToken == "" {
		return "", fmt.Errorf("google's token end: %d %s", res.StatusCode, word(a.Error))
	}
	if a.ExpiresIn <= 0 {
		a.ExpiresIn = 300
	}
	g.access, g.until, g.of = a.AccessToken, g.now().Add(time.Duration(a.ExpiresIn)*time.Second), k.state
	return g.access, nil
}

// get asks one of Google's ends (end: its name for an error's words) with the sign-in's access token: its status and
// what it said. The person's own project carries the call (Nina's setup made it), as Nina Live sends it; a project
// that may not carry it (just made, or no longer hers) is left out and the call asked again as the sign-in's own.
func (g *googleCalendar) get(ctx context.Context, k *grant, access, end, address string) (int, []byte, error) {
	ask := func(project string) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if err != nil {
			return 0, nil, errors.New(end + ": no such address")
		}
		req.Header.Set("Authorization", "Bearer "+access)
		if project != "" {
			req.Header.Set("x-goog-user-project", project)
		}
		res, err := g.client.Do(req)
		if err != nil {
			return 0, nil, failed(end, err)
		}
		defer res.Body.Close()
		b, err := io.ReadAll(io.LimitReader(res.Body, calendarMostBytes))
		if err != nil {
			return 0, nil, failed(end, err)
		}
		return res.StatusCode, b, nil
	}
	status, body, err := ask(k.QuotaProject)
	if err == nil && k.QuotaProject != "" && (status == http.StatusForbidden || status == http.StatusBadRequest) {
		status, body, err = ask("")
	}
	return status, body, err
}

// read: the events of the primary calendar that touch [from, to), each occurrence of a repeated one by itself, by
// their starts; all-day ones dated in loc. errNoCalendar when nobody is signed in; any other error: Google could
// not be asked or did not give them.
func (g *googleCalendar) read(ctx context.Context, from, to time.Time, loc *time.Location) ([]calendarEvent, error) {
	k, err := g.grant()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, calendarWait)
	defer cancel()
	access, err := g.token(ctx, k)
	if err != nil {
		return nil, err
	}
	q := url.Values{"singleEvents": {"true"}, "orderBy": {"startTime"}, "maxResults": {fmt.Sprint(calendarMostRead)},
		"timeMin": {from.Format(time.RFC3339)}, "timeMax": {to.Format(time.RFC3339)},
		"fields": {"items(status,summary,location,start,end)"}}
	status, body, err := g.get(ctx, k, access, "google's calendar", g.apiURL+"/calendars/primary/events?"+q.Encode())
	if err != nil {
		return nil, err
	}
	var a struct {
		Items []struct {
			Status, Summary, Location string
			Start, End                struct{ Date, DateTime string }
		}
		Error struct{ Status string }
	}
	if json.Unmarshal(body, &a) != nil || status != http.StatusOK {
		if status == http.StatusUnauthorized { // the access token is not taken: the next read asks for another
			g.mu.Lock()
			g.access = ""
			g.mu.Unlock()
		}
		return nil, fmt.Errorf("google's calendar: %d %s", status, word(a.Error.Status))
	}
	out := []calendarEvent{}
	for _, it := range a.Items {
		if it.Status == "cancelled" {
			continue
		}
		e := calendarEvent{Title: strings.TrimSpace(it.Summary), Where: strings.TrimSpace(it.Location)}
		if e.Title == "" {
			e.Title = "(No title)" // Google's own word for one
		}
		if it.Start.Date != "" {
			s, err := time.ParseInLocation("2006-01-02", it.Start.Date, loc)
			if err != nil {
				continue
			}
			t, err := time.ParseInLocation("2006-01-02", it.End.Date, loc)
			if err != nil || !t.After(s) {
				t = s.AddDate(0, 0, 1)
			}
			e.Start, e.End, e.AllDay = s, t, true
		} else {
			s, err := time.Parse(time.RFC3339, it.Start.DateTime)
			if err != nil {
				continue
			}
			t, err := time.Parse(time.RFC3339, it.End.DateTime)
			if err != nil || t.Before(s) {
				t = s
			}
			e.Start, e.End = s.In(loc), t.In(loc)
		}
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
	return out, nil
}

// lookAfter: how long until the calendar is read again for the list: every calendarEvery; after Google was not
// reached (a car that started before its network, a tunnel) as her other services try again (retryWait: 1 s doubling
// to 60 s, with jitter; the owner, 28 December 2026: "it doesnt see and doesnt retry services"), and at once when the
// network changes (the card's loop: googleCalendar.changed).
func lookAfter(failures int) time.Duration {
	if failures <= 0 {
		return calendarEvery
	}
	return retryWait(failures)
}

// calendarDay: one event on one day as the Calendar panel takes it (Nina Live's own form, nina-calendar.js): the
// day in her zone, from and to on that day, or all day.
type calendarDay struct {
	Date   string `json:"date"`
	Time   string `json:"time,omitempty"`
	End    string `json:"end,omitempty"`
	AllDay bool   `json:"all_day,omitempty"`
	Title  string `json:"title"`
	Where  string `json:"where,omitempty"`
}

// calendarDaysOf: the events on the n days from first (a midnight of her zone), as the panel lists them: an event on
// each day it covers: one that began on an earlier day from 00:00, one that goes on past the day to 24:00, one of
// several whole days on each of them; a day's all-day events first, then by their starts.
func calendarDaysOf(evs []calendarEvent, first time.Time, n int) []calendarDay {
	loc := first.Location()
	last := first.AddDate(0, 0, n)
	day := func(t time.Time) time.Time {
		t = t.In(loc)
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
	}
	out := []calendarDay{}
	for _, e := range evs {
		s, t := e.Start.In(loc), e.End.In(loc)
		for d := day(s); d.Before(t) || d.Equal(day(s)); d = d.AddDate(0, 0, 1) {
			if d.Before(first) || !d.Before(last) {
				continue
			}
			c := calendarDay{Date: d.Format("2006-01-02"), Title: e.Title, Where: e.Where}
			if e.AllDay {
				c.AllDay = true
			} else {
				c.Time, c.End = "00:00", "24:00"
				if d.Equal(day(s)) {
					c.Time = s.Format("15:04")
				}
				if d.Equal(day(t)) {
					c.End = t.Format("15:04")
				}
			}
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Date != b.Date {
			return a.Date < b.Date
		}
		if a.AllDay != b.AllDay {
			return a.AllDay
		}
		return a.Time < b.Time
	})
	return out
}
