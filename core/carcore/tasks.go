package carcore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

// The tasks of the account a car carries (the owner, 24 December 2026: "From agenda we have also task and her notes
// ... Everything should work, but backend."; ivx-controller's orders for her core: "the Google plugin's port
// (calendar, tasks)"): READ, for the Agenda's Tasks panel, and nothing else. As the calendar (calendar.go): her core
// asks Google itself with the sign-in Nina's setup wrote, the same file, opened by this program alone; nothing of it
// is said anywhere, and an error says the end asked, its status and one word of Google's own. No file, no refresh
// token, a sign-in that did not grant the tasks, or the person's kept choice of services without them: no task list
// is signed in, as before. A task's words are the account's owner's: they go to the page that asked and nowhere
// else: not to her log, not to her model. She adds no task and ticks none.

const (
	googleTasksURL = "https://tasks.googleapis.com/tasks/v1"
	tasksScope     = "https://www.googleapis.com/auth/tasks" // and what begins with it (.readonly)
	tasksService   = "tasks"                                 // its name in the person's kept choice
	tasksMostLists = 20                                      // lists of one read
	tasksMostRead  = 100                                     // open tasks of one list
	tasksWhat      = 240                                     // a title's most bytes (cut: never inside a letter)
)

// errNoTasks: nobody's task list is signed in here. Each case of it is a noTasks, which says why, for her log.
var errNoTasks = errors.New("no task list is signed in")

type noTasks string

func (e noTasks) Error() string        { return string(e) }
func (e noTasks) Is(target error) bool { return target == errNoTasks }

// taskList and taskItem: Google Tasks' shape as the Tasks panel takes it (Nina Live's own form, nina-panels.js:
// lists [{id, title}], items [{id, title, due, done}]; due a day, YYYY-MM-DD).
type taskList struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type taskItem struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Due   string `json:"due,omitempty"`
	Done  bool   `json:"done,omitempty"`
}

// tasksGrant: the sign-in for the tasks, or the noTasks that says why there is none.
func (g *googleCalendar) tasksGrant() (*grant, error) {
	k, why := g.grantOf(tasksScope, tasksService)
	switch why {
	case "":
		return k, nil
	case notGranted:
		return nil, noTasks("the sign-in did not grant the tasks")
	case notChosen:
		return nil, noTasks("the person's choice of services has no tasks")
	}
	return nil, noTasks(why)
}

// tasksSignedIn: a sign-in with the tasks is in the file now. Whether Google still takes it, a read says.
func (g *googleCalendar) tasksSignedIn() bool {
	_, err := g.tasksGrant()
	return err == nil
}

// tasks: the account's lists, and the open tasks of one of them: list by its id; "" or one the account has not: the
// first, and chosen says which was read. Each task under the one it belongs to, in Google's own order. errNoTasks
// when nobody is signed in; any other error: Google could not be asked or did not give them.
func (g *googleCalendar) tasks(ctx context.Context, list string) (lists []taskList, chosen string, items []taskItem, err error) {
	k, err := g.tasksGrant()
	if err != nil {
		return nil, "", nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, calendarWait)
	defer cancel()
	access, err := g.token(ctx, k)
	if err != nil {
		return nil, "", nil, err
	}
	const end = "google's tasks"
	ask := func(address string, into any) error {
		status, body, err := g.get(ctx, k, access, end, address)
		if err != nil {
			return err
		}
		var no struct{ Error struct{ Status string } }
		if status != http.StatusOK || json.Unmarshal(body, into) != nil {
			if status == http.StatusUnauthorized { // the access token is not taken: the next read asks for another
				g.mu.Lock()
				g.access = ""
				g.mu.Unlock()
			}
			_ = json.Unmarshal(body, &no)
			return fmt.Errorf("%s: %d %s", end, status, word(no.Error.Status))
		}
		return nil
	}
	var ls struct{ Items []taskList }
	q := url.Values{"maxResults": {fmt.Sprint(tasksMostLists)}, "fields": {"items(id,title)"}}
	if err := ask(g.tasksURL+"/users/@me/lists?"+q.Encode(), &ls); err != nil {
		return nil, "", nil, err
	}
	lists = []taskList{}
	for _, l := range ls.Items {
		if l.ID == "" {
			continue
		}
		if l.Title = cut(strings.TrimSpace(l.Title), tasksWhat); l.Title == "" {
			l.Title = "(No title)"
		}
		lists = append(lists, l)
		if l.ID == list {
			chosen = list
		}
	}
	items = []taskItem{}
	if len(lists) == 0 {
		return lists, "", items, nil
	}
	if chosen == "" {
		chosen = lists[0].ID
	}
	var ts struct {
		Items []struct {
			ID, Title, Due, Status, Parent, Position string
			Deleted, Hidden                          bool
		}
	}
	q = url.Values{"showCompleted": {"false"}, "maxResults": {fmt.Sprint(tasksMostRead)},
		"fields": {"items(id,title,due,status,parent,position,deleted,hidden)"}}
	if err := ask(g.tasksURL+"/lists/"+url.PathEscape(chosen)+"/tasks?"+q.Encode(), &ts); err != nil {
		return nil, "", nil, err
	}
	open := ts.Items[:0]
	place := map[string]string{} // a task's place in its list, for those under it
	for _, t := range ts.Items {
		if t.ID == "" || t.Deleted || t.Hidden || t.Status == "completed" {
			continue
		}
		open = append(open, t)
		if t.Parent == "" {
			place[t.ID] = t.Position
		}
	}
	key := func(i int) [2]string { // under its own task when that one is open; else by itself
		if p, ok := place[open[i].Parent]; ok && open[i].Parent != "" {
			return [2]string{p, "1" + open[i].Position}
		}
		return [2]string{open[i].Position, "0"}
	}
	sort.SliceStable(open, func(i, j int) bool {
		a, b := key(i), key(j)
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		return a[1] < b[1]
	})
	for _, t := range open {
		it := taskItem{ID: t.ID, Title: cut(strings.TrimSpace(t.Title), tasksWhat)}
		if it.Title == "" {
			it.Title = "(No title)"
		}
		if len(t.Due) >= 10 { // Google keeps a task's day as a time at midnight UTC: the day alone
			it.Due = t.Due[:10]
		}
		items = append(items, it)
	}
	return lists, chosen, items, nil
}
