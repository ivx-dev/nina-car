package carcore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	theia "github.com/perotheia/theia/go"
	"google.golang.org/protobuf/proto"

	nlog "github.com/nina-ai-dev/nina-core/log"
	"github.com/nina-ai-dev/nina-core/timers"

	"github.com/nina-ai-dev/nina-car/core/carcore/port"
	ivx "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/ivx_plugin"
	ag "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_agenda"
	np "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/nina_page"
)

// What is coming, in the car (the owner, 24 December 2026: "Calendar panel - is HTML rendering called from agenda
// icon. ... From agenda we have also task and her notes ... Everything should work, but backend."): Nina Live's
// Agenda as a plugin to IVI Core whose node is in her process, as her Timers card and her settings are. The model is
// system.nina_agenda (ivx manifests/nina_agenda.art, its one source): one list by time, and the page's two ports.
//
// Behind it: her timers, as Live lists them (those with a time still to come; a car's personality has no routines),
// and, where the car carries a sign-in that granted it, that account's calendar, READ (calendar.go): its events
// that have not ended stand in the list with her timers, and the Calendar panel's read is answered with the days it
// asks for. Where no calendar is signed in the node says so, as before: the account "not signed in", the list of
// her timers alone, the panel's read taken and answered with no items and one sentence, as Live answers where
// nothing keeps a calendar. Nothing keeps tasks in a car (her Google plugin is not ported): one sentence. No event
// is added from a car. Her notes are her memory's and their three actions are still Nina Live's application's:
// refused, and the page says they cannot be read in this car yet.

// The ledger's id of the card (ivx manifests/addresses.yaml, agenda), its name and version as IVI Core has it
// installed, and the model's bounds (max_count, max_size; the last byte is the C side's end).
const (
	agendaCardID      = 13
	agendaCardName    = "agenda"
	agendaCardVersion = "0.1.0"
	agendaShown       = 12
	agendaWhat        = 95
	// Live's own: how many days her calendar reads when the panel does not say, and at most (nina-live app/panels.go)
	calendarDays = 7
	calendarMost = 42
)

// What her panels are told where nothing is signed in (the page's own words for the same: ivx-hmi plugins/agenda).
const (
	noCalendarWords = "No calendar is signed in."
	calendarFailed  = "Your calendar could not be read just now." // Live's own words for it
	noAddWords      = "Events cannot be added in this car yet."
	noTasksWords    = "No task list is signed in."
	noNotesWords    = "Her notes cannot be read in this car yet."
)

// agendaCard: the state as it was last given and its number (it goes up when what a view would show changed, and
// only then), and the page's events numbered.
type agendaCard struct {
	start string
	now   func() time.Time
	log   func(kind string, data map[string]any)
	mu    sync.Mutex
	rev   uint64
	last  *ag.AgendaState // without its stamp
	told  uint64          // the number of the last state that was told
	n     uint64          // the number of the page's last event

	// The calendar the car carries (nil: none can be, as on a bench without her home): what was last read of it for
	// the list, and what the account is by that read.
	cal     *googleCalendar
	events  []calendarEvent
	account ag.AgendaAccount
	said    string              // what her log last said of the calendar: said again only when it changes
	tell    func(*np.PageEvent) // the page is told (serveAgenda)
	beside  func(func())        // a read for the panel runs beside its answer (nil: before it, a test's way)
}

// comingOf: what is coming as the card lists it: her timers that have a time still to come, the next first, those
// of one moment in the order of their numbers; the first twelve, and how many more. Nobody's calendar is in it.
func comingOf(items []timers.Item, now time.Time) *ag.AgendaState {
	return comingWith(items, nil, ag.AgendaAccount_AgendaAccount_AGENDA_NOT_SIGNED_IN, now)
}

// comingWith: the same list with a calendar's events in it: those that have not ended (one going on now stands
// first, with its own start), by their starts; at one moment an event before a timer. The account is what the last
// read of the calendar made it.
func comingWith(items []timers.Item, evs []calendarEvent, account ag.AgendaAccount, now time.Time) *ag.AgendaState {
	var ts []timers.Item
	for _, it := range items {
		if it.At.After(now) {
			ts = append(ts, it)
		}
	}
	sort.SliceStable(ts, func(i, j int) bool {
		if !ts[i].At.Equal(ts[j].At) {
			return ts[i].At.Before(ts[j].At)
		}
		return ts[i].Number < ts[j].Number
	})
	var all []*ag.Coming
	for _, e := range evs {
		if !e.End.After(now) {
			continue
		}
		all = append(all, &ag.Coming{Kind: ag.AgendaKind_AgendaKind_AGENDA_EVENT, What: cut(e.Title, agendaWhat),
			At: uint64(e.Start.Unix()), End: uint64(e.End.Unix()), AllDay: e.AllDay})
	}
	for _, it := range ts {
		all = append(all, &ag.Coming{Kind: ag.AgendaKind_AgendaKind_AGENDA_TIMER, What: cut(it.Text, agendaWhat), At: uint64(it.At.Unix())})
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].At < all[j].At }) // stable: events were put first
	st := &ag.AgendaState{Account: account}
	for i, c := range all {
		if i == agendaShown {
			st.More = uint32(len(all) - agendaShown)
			break
		}
		st.Coming = append(st.Coming, c)
	}
	return st
}

// state: what is coming now, with its stamp; news: the same when it is not what was last told, else nil.
func (c *agendaCard) state(items []timers.Item) *ag.AgendaState {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stateLocked(items)
}

func (c *agendaCard) stateLocked(items []timers.Item) *ag.AgendaState {
	now := comingWith(items, c.events, c.account, c.now())
	if c.last == nil || !proto.Equal(c.last, now) {
		c.rev++
		c.last = now
	}
	out := proto.Clone(c.last).(*ag.AgendaState)
	out.Stamp = &ivx.PluginStamp{Start: c.start, Revision: c.rev}
	return out
}

func (c *agendaCard) news(items []timers.Item) *ag.AgendaState {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := c.stateLocked(items)
	if c.told == c.rev {
		return nil
	}
	c.told = c.rev
	return st
}

// answer: what one of the page's panels asked (her panel's /api/do: {action, arg}, arg a JSON text), answered: the
// answer, and the event the panel waits for, nil when there is none. Anything else is not in the car: 404 and why,
// in her panel's form.
func (c *agendaCard) answer(path string, body []byte) (uint32, []byte, *np.PageEvent) {
	route, _, _ := strings.Cut(path, "?")
	var a struct{ Action, Arg string }
	if route != "/api/do" || json.Unmarshal(body, &a) != nil || a.Action == "" {
		c.log("page_refused", map[string]any{"plugin": agendaCardName, "path": route})
		status, out := refusal(404, "not in the car")
		return status, out, nil
	}
	switch a.Action {
	case "calendar_read", "calendar_add", "tasks_read", "task_add", "task_done":
	case "notes_read", "note_add", "note_remove":
		c.log("page_refused", map[string]any{"plugin": agendaCardName, "path": route, "action": a.Action})
		status, out := refusal(404, noNotesWords)
		return status, out, nil
	default:
		c.log("page_refused", map[string]any{"plugin": agendaCardName, "path": route, "action": a.Action})
		status, out := refusal(404, fmt.Sprintf("not in the car yet (%s)", a.Action))
		return status, out, nil
	}
	var q struct {
		From string `json:"from"`
		Days int    `json:"days"`
		List string `json:"list"`
	}
	if strings.TrimSpace(a.Arg) != "" && json.Unmarshal([]byte(a.Arg), &q) != nil {
		status, out := refusal(400, a.Action+": its argument is no JSON")
		return status, out, nil
	}
	var e map[string]any
	switch a.Action {
	case "calendar_read", "calendar_add": // Live's "calendar" {from, days, zone, events, error}
		now := c.now()
		first, days := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()), calendarDays
		if q.From != "" {
			d, err := time.ParseInLocation("2006-01-02", q.From, now.Location())
			if err != nil {
				status, out := refusal(400, fmt.Sprintf("%s: from %q: YYYY-MM-DD", a.Action, q.From))
				return status, out, nil
			}
			first = d
		}
		if q.Days > 0 {
			days = min(q.Days, calendarMost)
		}
		said := func(events []calendarDay, why string) map[string]any {
			e := map[string]any{"ev": "calendar", "from": first.Format("2006-01-02"), "days": days, "zone": now.Location().String(), "events": events}
			if why != "" {
				e["error"] = why
			}
			return e
		}
		if c.cal == nil || !c.cal.signedIn() {
			e = said([]calendarDay{}, noCalendarWords)
			break
		}
		if a.Action == "calendar_add" { // the person's own touch, and still not a car's: nothing is added, and it is said
			c.log("page_refused", map[string]any{"plugin": agendaCardName, "path": route, "action": a.Action})
			status, out := refusal(404, noAddWords)
			return status, out, nil
		}
		read := func() { // the days asked for, from Google: the panel waits for the event, not for the answer
			ctx, cancel := context.WithTimeout(context.Background(), calendarWait)
			defer cancel()
			evs, err := c.cal.read(ctx, first, first.AddDate(0, 0, days), now.Location())
			e := said(calendarDaysOf(evs, first, days), "")
			switch {
			case errors.Is(err, errNoCalendar):
				e = said([]calendarDay{}, noCalendarWords)
			case err != nil:
				c.log("agenda_calendar", map[string]any{"read": "panel", "error": err.Error()})
				e = said([]calendarDay{}, calendarFailed)
			}
			if ev := c.event(e); c.tell != nil {
				c.tell(ev)
			}
		}
		if c.beside == nil {
			read()
		} else {
			c.beside(read)
		}
		return 200, []byte(`{"ok":true}`), nil
	default: // her tasks: Live's "tasks" {list, lists, items, error}
		e = map[string]any{"ev": "tasks", "list": q.List, "lists": []any{}, "items": []any{}, "error": noTasksWords}
	}
	return 200, []byte(`{"ok":true}`), c.event(e)
}

// event: one event for the page's panel, numbered.
func (c *agendaCard) event(e map[string]any) *np.PageEvent {
	b, _ := json.Marshal(e)
	c.mu.Lock()
	c.n++
	n := c.n
	c.mu.Unlock()
	return &np.PageEvent{Plugin: agendaCardID, Start: c.start, Number: n, Name: "ev", Body: b}
}

// look: the calendar read for the list: what is coming in the week from now. True when the list may have changed.
// Not signed in: no event and the account says so; Google not reached or refusing: the account "unreachable" and
// what was read before stays (an event does not leave the day because the network did). Her log says it when the
// account or the reason changes, never at each look: the account, how many events, and why there is no calendar or
// what failed; never an event's words (they are the account's owner's) and nothing of the sign-in.
func (c *agendaCard) look(ctx context.Context) {
	if c.cal == nil {
		return
	}
	now := c.now()
	evs, err := c.cal.read(ctx, now, now.AddDate(0, 0, calendarDays), now.Location())
	c.mu.Lock()
	defer c.mu.Unlock()
	said := ""
	switch {
	case err == nil:
		c.events, c.account, said = evs, ag.AgendaAccount_AgendaAccount_AGENDA_SIGNED_IN, "signed in"
	case errors.Is(err, errNoCalendar):
		c.events, c.account, said = nil, ag.AgendaAccount_AgendaAccount_AGENDA_NOT_SIGNED_IN, "not signed in: "+err.Error()
	default:
		c.account, said = ag.AgendaAccount_AgendaAccount_AGENDA_UNREACHABLE, "unreachable: "+err.Error()
	}
	if said != c.said {
		c.said = said
		d := map[string]any{"read": "list", "account": strings.SplitN(said, ":", 2)[0], "events": len(c.events)}
		switch {
		case errors.Is(err, errNoCalendar):
			d["why"] = err.Error()
		case err != nil:
			d["error"] = err.Error()
		}
		c.log("agenda_calendar", d)
	}
}

// agendaPage: the card's state as IVI Core gives it to the page (ivx-hmi plugins/agenda AgendaInView::map: the
// same keys and words), for her pages' own door, where no IVI Core maps it.
func agendaPage(st *ag.AgendaState) []byte {
	kind := map[ag.AgendaKind]string{ag.AgendaKind_AgendaKind_AGENDA_EVENT: "event", ag.AgendaKind_AgendaKind_AGENDA_TASK: "task",
		ag.AgendaKind_AgendaKind_AGENDA_TIMER: "timer", ag.AgendaKind_AgendaKind_AGENDA_ROUTINE: "routine"}
	account := map[ag.AgendaAccount]string{ag.AgendaAccount_AgendaAccount_AGENDA_SIGNED_IN: "signedIn",
		ag.AgendaAccount_AgendaAccount_AGENDA_UNREACHABLE: "unreachable"}
	coming := []map[string]any{}
	for _, c := range st.GetComing() {
		k := kind[c.GetKind()]
		if k == "" {
			k = "other"
		}
		coming = append(coming, map[string]any{"kind": k, "what": c.GetWhat(), "at": c.GetAt(), "end": c.GetEnd(), "allDay": c.GetAllDay()})
	}
	a := account[st.GetAccount()]
	if a == "" {
		a = "notSignedIn"
	}
	b, _ := json.Marshal(map[string]any{"coming": coming, "more": st.GetMore(), "account": a})
	return b
}

// serveAgenda adds the card's node to her process: it answers Now (the list, and that the page's panel is there) and
// the page's calls, and tells the whole list after each event of her timers that changed it. Before the agent runs.
// items: her timers (nil: she keeps none); events: her log's, from now on.
//
// With door (a desktop's Nina Qt, no IVI Core: a is nil) the same card is answered and told at her pages' own door
// (pagedoor.go), its list as the page's state; with both, both.
//
// cal: the calendar the car carries (nil: none): read for the list when she starts and every calendarEvery (sooner
// after Google was not reached: lookAfter), and for the page's Calendar panel when it asks.
func serveAgenda(ctx context.Context, a *port.Agent, door *pageDoor, items func() []timers.Item, events <-chan nlog.Event, now func() time.Time,
	log func(kind string, data map[string]any), cal *googleCalendar) {
	if items == nil {
		items = func() []timers.Item { return nil }
	}
	c := &agendaCard{start: doorStart(), now: now, log: log, cal: cal, beside: func(f func()) { go f() }}
	var node *theia.Node
	if a != nil {
		node = a.Serve(port.Served{ID: agendaCardID, Name: agendaCardName, Version: agendaCardVersion,
			Model: servedModel(ivx.File_system_ivx_plugin_ivx_plugin_proto, np.File_system_nina_page_nina_page_proto, ag.File_system_nina_agenda_nina_agenda_proto)})
		c.start = a.Start(agendaCardID)
	}
	var at *doorPage
	tell := func(e *np.PageEvent) {
		at.tell(e)
		if node == nil {
			return
		}
		if err := node.Broadcast(e); err != nil { // nobody was told: the panel asks again
			log("page_refused", map[string]any{"plugin": agendaCardName, "event": "ev", "error": err.Error()})
		}
	}
	c.tell = tell
	if door != nil {
		at = door.addState(agendaCardID, func(_ context.Context, path string, body []byte) (uint32, []byte) {
			status, out, e := c.answer(path, body)
			if e != nil {
				tell(e)
			}
			return status, out
		}, func() []byte { return agendaPage(c.state(items())) })
	}
	if node != nil {
		theia.OnCall(node, func(*ag.AgendaNow) (*ag.AgendaState, error) { return c.state(items()), nil })
		theia.OnCall(node, func(*np.PageNow) (*np.PageState, error) {
			return &np.PageState{Stamp: c.state(items()).Stamp, Plugin: agendaCardID}, nil
		})
		theia.OnCall(node, func(r *np.PageCall) (*np.PageAnswer, error) {
			status, body, e := c.answer(r.Path, r.Body)
			if e != nil {
				tell(e)
			}
			return &np.PageAnswer{Status: status, Body: body}, nil
		})
		port.Tells[*ag.AgendaState](a, node)
		port.Tells[*np.PageState](a, node)
		port.Tells[*np.PageEvent](a, node)
	}
	looked := make(chan struct{}, 1)
	looks := func(ctx context.Context) error { // the calendar, beside the list's own loop: Google may take its time
		if cal == nil {
			return nil
		}
		for failures := 0; ; {
			c.look(ctx)
			select {
			case looked <- struct{}{}:
			default:
			}
			c.mu.Lock()
			if c.account == ag.AgendaAccount_AgendaAccount_AGENDA_UNREACHABLE {
				failures++
			} else {
				failures = 0
			}
			c.mu.Unlock()
			again := time.NewTimer(cal.wait(failures))
			select {
			case <-ctx.Done():
				again.Stop()
				return nil
			case <-again.C:
			}
		}
	}
	loop := func(ctx context.Context) error {
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-looked:
			case e := <-events:
				if e.Stream != "timers" {
					continue
				}
			}
			st := c.news(items())
			if st == nil {
				continue
			}
			at.tellState(agendaPage(st))
			if node == nil {
				continue
			}
			d := map[string]any{"plugin": agendaCardName, "revision": st.Stamp.Revision, "coming": len(st.Coming), "more": st.More}
			if err := node.Broadcast(st); err != nil { // nobody was told: a view has it by its next read
				d["error"] = err.Error()
			}
			log("plugin_served_told", d)
		}
	}
	if a != nil {
		a.Go(agendaCardName+"_changes", loop)
		a.Go(agendaCardName+"_calendar", looks)
		return
	}
	go loop(ctx)
	go looks(ctx)
}
