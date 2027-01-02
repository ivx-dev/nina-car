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
	"github.com/nina-ai-dev/nina-core/routines"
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
// Behind it: her timers, as Live lists them (those with a time still to come), today's runs of her routines that are on,
// and, where the car carries a sign-in that granted it, that account's calendar, READ (calendar.go): its events
// that have not ended stand in the list with her timers, and the Calendar panel's read is answered with the days it
// asks for. Where no calendar is signed in the node says so, as before: the account "not signed in", the list of
// her timers alone, the panel's read taken and answered with no items and one sentence, as Live answers where
// nothing keeps a calendar. The account's tasks likewise, READ (tasks.go): the Tasks panel's read is answered with
// the account's lists and the open tasks of the one it asks for; where no task list is signed in, one sentence. No
// event and no task is added from a car, and none is ticked. Her notes are her memory's and their three actions are still Nina Live's application's:
// refused, and the page says they cannot be read in this car yet.

// The ledger's id of the card (ivx manifests/addresses.yaml, agenda), its name and version as IVI Core has it
// installed, and the model's bounds (max_count, max_size; the last byte is the C side's end).
const (
	agendaCardID      = 13
	agendaCardName    = "agenda"
	agendaCardVersion = "0.1.2"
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
	tasksFailed     = "The task list does not answer." // the page's own words for it (ivx-hmi plugins/agenda)
	noTaskChange    = "Tasks cannot be added or ticked in this car yet."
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

	routines func() []routines.Item // her routines (nil: she keeps none)
}

// comingOf: what is coming as the card lists it: her timers that have a time still to come, the next first, those
// of one moment in the order of their numbers; the first twelve, and how many more. Nobody's calendar is in it.
func comingOf(items []timers.Item, now time.Time) *ag.AgendaState {
	return comingWith(items, nil, ag.AgendaAccount_AgendaAccount_AGENDA_NOT_SIGNED_IN, now)
}

// comingWith: the same list with a calendar's events in it: those that have not ended (one going on now stands
// first, with its own start), by their starts; at one moment an event before a timer. The account is what the last
// read of the calendar made it. rs: her routines; of those the ones that run today still, by their time, as Live has them.
func comingWith(items []timers.Item, evs []calendarEvent, account ag.AgendaAccount, now time.Time, rs ...routines.Item) *ag.AgendaState {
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
	for _, r := range rs {
		y, m, d := now.Date()
		if r.On && r.Next.After(now) && r.Next.Before(time.Date(y, m, d+1, 0, 0, 0, 0, now.Location())) {
			all = append(all, &ag.Coming{Kind: ag.AgendaKind_AgendaKind_AGENDA_ROUTINE, What: cut(r.Name, agendaWhat), At: uint64(r.Next.Unix())})
		}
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
	var rs []routines.Item
	if c.routines != nil {
		rs = c.routines()
	}
	now := comingWith(items, c.events, c.account, c.now(), rs...)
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
	default: // her tasks: Live's "tasks" {list, lists: [{id, title}], items: [{id, title, due, done}], error}
		said := func(list string, lists []taskList, items []taskItem, why string) map[string]any {
			e := map[string]any{"ev": "tasks", "list": list, "lists": lists, "items": items}
			if why != "" {
				e["error"] = why
			}
			for b, _ := json.Marshal(e); len(b) > pageBodyMost-2000 && len(items) > 0; b, _ = json.Marshal(e) {
				items = items[:len(items)-1] // a page's event has a bound: the last ones are left out
				e["items"], e["more"] = items, true
			}
			return e
		}
		if c.cal == nil || !c.cal.tasksSignedIn() {
			e = said(q.List, []taskList{}, []taskItem{}, noTasksWords)
			break
		}
		if a.Action != "tasks_read" { // the person's own touch, and still not a car's: nothing is changed, and it is said
			c.log("page_refused", map[string]any{"plugin": agendaCardName, "path": route, "action": a.Action})
			status, out := refusal(404, noTaskChange)
			return status, out, nil
		}
		read := func() { // from Google: the panel waits for the event, not for the answer
			ctx, cancel := context.WithTimeout(context.Background(), calendarWait)
			defer cancel()
			lists, chosen, items, err := c.cal.tasks(ctx, q.List)
			e := said(chosen, lists, items, "")
			switch {
			case errors.Is(err, errNoTasks):
				e = said(q.List, []taskList{}, []taskItem{}, noTasksWords)
			case err != nil:
				c.log("agenda_tasks", map[string]any{"read": "panel", "error": err.Error()})
				e = said(q.List, []taskList{}, []taskItem{}, tasksFailed)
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
// the page's calls, and tells the whole list after each event of her timers or routines that changed it. Before the agent runs.
// items: her timers (nil: she keeps none); rs: her routines (nil: none); events: her log's, from now on.
//
// With door (a desktop's Nina Qt, no IVI Core: a is nil) the same card is answered and told at her pages' own door
// (pagedoor.go), its list as the page's state; with both, both.
//
// cal: the calendar the car carries (nil: none): read for the list when she starts and every calendarEvery (sooner
// after Google was not reached: lookAfter), and for the page's Calendar panel when it asks.
func serveAgenda(ctx context.Context, a *port.Agent, door *pageDoor, items func() []timers.Item, events <-chan nlog.Event, now func() time.Time,
	log func(kind string, data map[string]any), cal *googleCalendar, rs func() []routines.Item) port.VoiceTool {
	if items == nil {
		items = func() []timers.Item { return nil }
	}
	c := &agendaCard{start: doorStart(), now: now, log: log, cal: cal, beside: func(f func()) { go f() }, routines: rs}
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
		waiting:
			for {
				select {
				case <-ctx.Done():
					again.Stop()
					return nil
				case <-again.C:
					break waiting
				case <-cal.changed: // the network changed: Google read now if it was not reached, else on time
					if failures > 0 {
						again.Stop()
						break waiting
					}
				}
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
				if e.Stream == routines.Owner { // her world has the routine's next time a moment after it is kept
					time.AfterFunc(routineSettles, func() {
						select {
						case looked <- struct{}{}:
						default:
						}
					})
					continue
				}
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
		return c.tool(items)
	}
	go loop(ctx)
	go looks(ctx)
	return c.tool(items)
}

// Her tool for what is coming (ivx-image, 25 December 2026: asked "What is on my agenda?" she said "Nothing in the
// car gives me access to your agenda. I can display it", while Home showed the calendar: her model had no tool and
// no line for it). It reads THE LIST THE CARD SHOWS, as the card has it now, and nothing more: her timers with a
// time still to come and the account's events that have not ended, the next first, at most twelve and how many
// more; and what the calendar's account is, in words. So what she says and what the card shows are one list. It
// reads only: no event is added or changed from a car. Times are the car's clock's, written out, so that her model
// reckons none. Her log's row says how many were read and what the account is, never an event's words.
const agendaToolName = "agenda_coming"

// agendaOnlyShown: what she is told where the Agenda is served and she has no tool for it (Options.AgendaByVoice off: a
// car as it ships). Without it her model said what its other words teach it for a thing no tool does ("Nothing in
// the car gives me access to your agenda. I can display it", ivx-image, 25 December 2026), which reads as a
// refusal while Home shows the calendar. It goes with the installed plugins' parts, after them, and only where
// there are any (her tools for the screen are a plugin's). NOT COUNTED YET with her real model.
const agendaOnlyShown = "# What is coming\n\nThe car's Agenda (the calendar, what is coming) is on its screen, and you cannot read it yet. " +
	"Asked what is on the agenda or the calendar, or what is coming: bring the agenda onto the screen with your tool for the screen, " +
	"and say in a few words that you cannot read it out in the car yet and that it is on the screen now. Do not say that nothing gives " +
	"you access to it, and name nothing that is in it. The timers set with you are yours to list as before."

// agendaOnScreen: the installed plugins' parts, with that line where the Agenda is served here and she has no tool
// for it.
func agendaOnScreen(parts func() string, served, byVoice bool) func() string {
	if !served || byVoice {
		return parts
	}
	return func() string {
		if p := parts(); p != "" {
			return strings.TrimRight(p, "\n") + "\n\n" + agendaOnlyShown
		}
		return ""
	}
}

// What her model is told of the calendar's account with the list.
const (
	calendarSignedIn    = "signed in"
	calendarNotSignedIn = "No calendar is signed in in this car: only her timers are in the list."
	calendarUnreachable = "The calendar does not answer just now: its events in the list may be old."
)

// routineSettles: her core sets a kept routine's time after it wrote that it is kept.
const routineSettles = 300 * time.Millisecond

func (c *agendaCard) tool(items func() []timers.Item) port.VoiceTool {
	return port.VoiceTool{Name: agendaToolName, Read: true,
		Description: "What is coming for the person: the timers and alarms set with you that have a time still to come, today's routines and, where " +
			"a calendar is signed in in this car, its events of the next seven days, the next first, as the Agenda card shows " +
			"them. Each has its kind (event, timer, routine), what it is, and when it begins and ends by the car's clock; `calendar` " +
			"says whether a calendar is signed in or does not answer; `more` is how many more are coming than are listed. " +
			"Use it whenever you are asked what is on the agenda or the calendar, what is coming, or whether something is " +
			"planned. Say only what it lists. It only reads: no event can be added or changed from this car.",
		Parameters: map[string]any{"type": "object", "properties": map[string]any{}},
		Call: func(context.Context, map[string]any) (string, string) {
			st, now := c.state(items()), c.now()
			words := map[ag.AgendaAccount]string{ag.AgendaAccount_AgendaAccount_AGENDA_SIGNED_IN: calendarSignedIn,
				ag.AgendaAccount_AgendaAccount_AGENDA_UNREACHABLE: calendarUnreachable}[st.GetAccount()]
			if words == "" {
				words = calendarNotSignedIn
			}
			kind := map[ag.AgendaKind]string{ag.AgendaKind_AgendaKind_AGENDA_EVENT: "event", ag.AgendaKind_AgendaKind_AGENDA_TIMER: "timer",
				ag.AgendaKind_AgendaKind_AGENDA_ROUTINE: "routine"}
			at := func(unix uint64) string {
				return time.Unix(int64(unix), 0).In(now.Location()).Format("Monday 2 January 2006, 15:04")
			}
			coming := []map[string]any{}
			for _, e := range st.GetComing() {
				one := map[string]any{"kind": kind[e.GetKind()], "what": e.GetWhat()}
				switch {
				case e.GetAllDay(): // from its first day's midnight to the midnight after its last
					first, last := time.Unix(int64(e.GetAt()), 0).In(now.Location()), time.Unix(int64(e.GetEnd()), 0).In(now.Location()).AddDate(0, 0, -1)
					one["all_day"] = first.Format("Monday 2 January 2006")
					if last.After(first) {
						one["to"] = last.Format("Monday 2 January 2006")
					}
				case e.GetEnd() > e.GetAt():
					one["begins"], one["ends"] = at(e.GetAt()), at(e.GetEnd())
				default:
					one["at"] = at(e.GetAt())
				}
				coming = append(coming, one)
			}
			c.log("agenda_read", map[string]any{"coming": len(coming), "more": st.GetMore(), "calendar": strings.SplitN(words, ":", 2)[0]})
			b, _ := json.Marshal(map[string]any{"now": now.Format("Monday 2 January 2006, 15:04"), "calendar": words,
				"coming": coming, "more": st.GetMore()})
			return "ok", string(b)
		}}
}
